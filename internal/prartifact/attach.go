package prartifact

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // 撮った画像の形（PNG に書き直す）
	_ "image/jpeg" // 同上
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"andon/internal/contract"
	"andon/internal/flock"
	"andon/internal/ledger"
)

const AttachUsage = "usage: andon issue attach <id> --guide <file.md>\n" +
	"       andon issue attach <id> --screen <見出し> <前.png> <後.png>\n" +
	"       andon issue attach <id> --screen <見出し> --new <後.png>\n" +
	"PR の Artifacts に出す「変更の案内」（Markdown）と「画面の前後」の画像の組を受け取り、library/artifacts/ に置く（担当が doing の課題に打つ）。\n" +
	"andon issue publish が、gate が判定したあとに「検証」「レビュー」と一緒に出す。書いた時の worktree の HEAD を控え、\n" +
	"判定した head と同じなら commit に結び付け、違えば結び付けずに先頭の行に書いた時の commit を書く。\n" +
	"案内と見出しは外の人が読む文で書く。セルの中の語（秘密の形・セルのパス・課題番号・セルの名前）があれば、行の番号を出して断る。\n" +
	"課題番号は、repo の追跡しているファイルにもう出ている番号（架空の例の番号）なら通す。\n" +
	"--guide は渡すたびに置き換える。--screen は見出しごとに 1 組で、同じ見出しで渡すと置き換える。--new は前の無い新しい画面。\n" +
	"画像は PNG・JPEG・GIF を読んで PNG に書き直す（撮った時のメタデータは落ちる）。画像の中の文字は見られないので、架空のデータの画面を撮る。\n" +
	"画面の前後は、全部の組を script も外の URL も使わない 1 枚の HTML に組む。3,000,000 バイトを超えたら断る。\n" +
	"終了コード: 置いた 0・断った（セルの中の語・大きさ・読めない画像）1・課題が doing でない・worktree が無い・gate の回らない課題 3。\n"

// exitNotDoing は attach の終了コード 3（課題が doing でない・worktree が無い・gate の回らない課題）。
const exitNotDoing = 3

const (
	// NameGuide と NameScreens は担当が渡す Artifact の名前（ADR-0085 決めたこと 4）。
	NameGuide   = "変更の案内"
	NameScreens = "画面の前後"

	// ScreensLimit は「画面の前後」の HTML の上限（ADR-0085 決めたこと 9）。
	ScreensLimit = 3_000_000
	// guideLimit は案内の Markdown の上限。
	guideLimit = 1_000_000
	// imageLimit は渡す画像 1 枚のファイルの上限と、画素の数の上限（読み込みで大きな画像に詰まらない）。
	imageLimit  = 20_000_000
	pixelsLimit = 40_000_000
)

// Attached は library/artifacts/attached.json（schema/attached.schema.json）。
type Attached struct {
	Issue   string         `json:"issue"`
	Guide   *GuideRecord   `json:"guide,omitempty"`
	Screens []ScreenRecord `json:"screens"`
	Allowed []string       `json:"allowed"`
}

// GuideRecord は渡した案内。中身は files/<hex>.md。
type GuideRecord struct {
	Hash   string `json:"hash"`
	Commit string `json:"commit"`
	At     string `json:"at"`
}

// ScreenRecord は画面 1 つの前後。画像は files/<hex>.png。Before が空なら前の無い新しい画面。
type ScreenRecord struct {
	Title  string `json:"title"`
	Before string `json:"before,omitempty"`
	After  string `json:"after"`
	Commit string `json:"commit"`
	At     string `json:"at"`
}

// AttachedPath は課題の資料置き場 lib の attached.json。
func AttachedPath(lib string) string { return filepath.Join(lib, "artifacts", "attached.json") }

// blobPath は中身のハッシュ hash（sha256:<hex>）のファイルの置き場。
func blobPath(lib, hash, ext string) string {
	return filepath.Join(lib, "artifacts", "files", strings.TrimPrefix(hash, "sha256:")+ext)
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ReadAttached は attached.json を読む。無ければ nil。読めなければ誤り（読めないものを無いと取り違えない）。
func ReadAttached(lib string) (*Attached, error) {
	b, err := os.ReadFile(AttachedPath(lib))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("attached.json が読めない: %v", err)
	}
	if err := contract.SchemaAttached.Check(b); err != nil {
		return nil, fmt.Errorf("attached.json の形が違う: %v", err)
	}
	var a Attached
	if err := json.Unmarshal(b, &a); err != nil {
		return nil, fmt.Errorf("attached.json が読めない: %v", err)
	}
	return &a, nil
}

// readBlob は置いたファイルを読み、中身がハッシュと合うかを確かめる（途中で書き換わった・壊れたものを出さない）。
func readBlob(lib, hash, ext string) ([]byte, error) {
	b, err := os.ReadFile(blobPath(lib, hash, ext))
	if err != nil {
		return nil, fmt.Errorf("置いたファイル %s が読めない: %v", filepath.Base(blobPath(lib, hash, ext)), err)
	}
	if hashOf(b) != hash {
		return nil, fmt.Errorf("置いたファイル %s の中身がハッシュと合わない", filepath.Base(blobPath(lib, hash, ext)))
	}
	return b, nil
}

// writeBlob は中身をハッシュの名前で置く（同じ中身なら置き直さない）。
func writeBlob(lib string, b []byte, ext string) (string, error) {
	h := hashOf(b)
	p := blobPath(lib, h, ext)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, b) {
		return h, nil
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return "", err
	}
	return h, os.Rename(tmp, p)
}

// AttachMain は andon issue attach。
func AttachMain(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 3 || strings.HasPrefix(args[0], "-") {
		fmt.Fprint(stderr, AttachUsage)
		return exitUsage
	}
	id := ledger.CanonID(args[0])
	var guide, title, before, after string
	switch {
	case args[1] == "--guide" && len(args) == 3 && args[2] != "":
		guide = args[2]
	case args[1] == "--screen" && len(args) == 5 && args[2] != "" && args[3] == "--new" && args[4] != "":
		title, after = args[2], args[4]
	case args[1] == "--screen" && len(args) == 5 && args[2] != "" && args[3] != "" && args[4] != "" && !strings.HasPrefix(args[3], "-"):
		title, before, after = args[2], args[3], args[4]
	default:
		fmt.Fprint(stderr, AttachUsage)
		return exitUsage
	}
	say := func(code int, format string, a ...any) int {
		fmt.Fprintf(stderr, "andon issue attach: %s: "+format+"\n", append([]any{id}, a...)...)
		return code
	}
	l, err := ledger.Open()
	if err != nil {
		return say(exitFail, "%v", err)
	}
	t, err := l.Show(id)
	if err != nil {
		return say(exitFail, "%v", err)
	}
	if !Gated(t) {
		return say(exitNotDoing, "gate が回らない課題（レビュアー・Chief Engineer・repo の無い課題・調べる課題）は PR の Artifacts を出さない")
	}
	if s := t.Str("status"); s != "doing" {
		return say(exitNotDoing, "課題が %s なので受け取らない（渡すのは doing の間。gate が判定した head に出す）", s)
	}
	wt := t.Worktree()
	if wt == "" {
		return say(exitNotDoing, "issue.yaml に worktree が無い")
	}
	head, err := gitOut(wt, "rev-parse", "HEAD")
	if err != nil || !contract.IsSHA(head) {
		return say(exitFail, "worktree の HEAD が読めない: %v", err)
	}
	tasks, err := l.List()
	if err != nil {
		return say(exitFail, "%v", err)
	}
	s := NewScrubber(wt, prefixes(l, tasks), hostname(), t.Str("repo"))
	lib := l.Library(id)
	if err := os.MkdirAll(filepath.Join(lib, "artifacts"), 0o755); err != nil {
		return say(exitFail, "%v", err)
	}
	unlock, err := flock.Lock(filepath.Join(lib, "artifacts", ".attach.lock"))
	if err != nil {
		return say(exitFail, "%v", err)
	}
	defer unlock()
	a, err := ReadAttached(lib)
	if err != nil {
		return say(exitFail, "%v（直すか消してから打ち直す）", err)
	}
	if a == nil {
		a = &Attached{Issue: id, Screens: []ScreenRecord{}, Allowed: []string{}}
	}
	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	if guide != "" {
		b, err := os.ReadFile(guide)
		if err != nil {
			return say(exitFail, "案内が読めない: %v", err)
		}
		if len(bytes.TrimSpace(b)) == 0 {
			return say(exitFail, "案内が空")
		}
		if len(b) > guideLimit {
			return say(exitFail, "案内が %d バイトある（上限 %d）。短くしてから渡す", len(b), guideLimit)
		}
		allowed, hits := CheckGuide(string(b), s, inRepo(wt, guide))
		if len(hits) > 0 {
			return say(exitFail, "案内にセルの中の語がある。外の人が読む文に直してから渡す:\n  %s", strings.Join(hits, "\n  "))
		}
		h, err := writeBlob(lib, b, ".md")
		if err != nil {
			return say(exitFail, "%v", err)
		}
		a.Guide = &GuideRecord{Hash: h, Commit: head, At: now}
		a.Allowed = merge(a.Allowed, allowed)
	} else {
		allowed, hits := CheckGuide(title, s, inRepo(wt, ""))
		if strings.ContainsAny(title, "\r\n") {
			hits = append(hits, "見出しは 1 行で書く")
		}
		if len(hits) > 0 {
			return say(exitFail, "見出しにセルの中の語がある。外の人が読む文に直してから渡す:\n  %s", strings.Join(hits, "\n  "))
		}
		rec := ScreenRecord{Title: title, Commit: head, At: now}
		var imgs [2][]byte
		for i, p := range []string{before, after} {
			if p == "" {
				continue
			}
			b, err := Repng(p)
			if err != nil {
				return say(exitFail, "%v", err)
			}
			imgs[i] = b
		}
		next := *a
		next.Screens = slices.Clone(a.Screens)
		next.Allowed = merge(a.Allowed, allowed)
		rec.After = hashOf(imgs[1])
		if imgs[0] != nil {
			rec.Before = hashOf(imgs[0])
		}
		replaced := false
		for i := range next.Screens {
			if next.Screens[i].Title == title {
				next.Screens[i], replaced = rec, true
			}
		}
		if !replaced {
			next.Screens = append(next.Screens, rec)
		}
		// 大きさは、出す時の形（先頭に commit の行が付く形）で数える。置いた画像と今の画像で組む
		images := map[string][]byte{rec.After: imgs[1]}
		if imgs[0] != nil {
			images[rec.Before] = imgs[0]
		}
		var pairs []ScreenPair
		for _, r := range next.Screens {
			p := ScreenPair{Title: r.Title}
			for _, x := range []struct {
				hash string
				to   *[]byte
			}{{r.Before, &p.Before}, {r.After, &p.After}} {
				if x.hash == "" {
					continue
				}
				if b, ok := images[x.hash]; ok {
					*x.to = b
					continue
				}
				b, err := readBlob(lib, x.hash, ".png")
				if err != nil {
					return say(exitFail, "%v", err)
				}
				*x.to = b
			}
			pairs = append(pairs, p)
		}
		html := ScreensHTML(pairs, strings.Repeat("x", 300))
		if len(html) > ScreensLimit {
			return say(exitFail, "画面の前後の HTML が %d バイトになる（上限 %d）。組を減らすか画像を小さくしてから渡す", len(html), ScreensLimit)
		}
		for _, b := range imgs {
			if b == nil {
				continue
			}
			if _, err := writeBlob(lib, b, ".png"); err != nil {
				return say(exitFail, "%v", err)
			}
		}
		*a = next
	}
	if err := contract.Write(AttachedPath(lib), contract.SchemaAttached, a); err != nil {
		return say(exitFail, "attached.json を書けない: %v", err)
	}
	if guide != "" {
		fmt.Fprintf(stdout, "変更の案内を置いた（commit %s）。gate が判定したあと、andon issue publish が出す\n", short(head))
	} else {
		fmt.Fprintf(stdout, "画面の前後「%s」を置いた（%d 組。commit %s）。gate が判定したあと、andon issue publish が出す\n", title, len(a.Screens), short(head))
	}
	return 0
}

func merge(a, b []string) []string {
	out := slices.Clone(a)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	slices.Sort(out)
	return out
}

func gitOut(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

// inRepo は、課題番号 n が worktree の HEAD の追跡しているファイルにもう出ているかを返す関数を作る（ADR-0085 決めたこと 10 の細部:
// 検査の例に架空の番号を使う repo がある）。案内のファイル self が worktree の中にあれば、そのファイルは数えない
// （案内を commit しても、案内に書いた番号が通るようにはしない）。git が読めなければ、出ていないと読む（断る側に倒す）。
func inRepo(wt, self string) func(n string) bool {
	exclude := ""
	if self != "" {
		if abs, err := filepath.Abs(self); err == nil {
			if rel, err := filepath.Rel(wt, abs); err == nil && !strings.HasPrefix(rel, "..") {
				exclude = ":(exclude,literal)" + filepath.ToSlash(rel)
			}
		}
	}
	return func(n string) bool {
		pat := `(^|[^A-Za-z0-9])` + regexp.QuoteMeta(n) + `($|[^0-9])`
		args := []string{"-C", wt, "grep", "-q", "-I", "-i", "-E", "-e", pat, "HEAD", "--", "."}
		if exclude != "" {
			args = append(args, exclude)
		}
		return exec.Command("git", args...).Run() == nil
	}
}

// CheckGuide は担当が書いた文 md（案内か見出し）を行ごとに見て、セルの中の語のある行を「行 N: 何」の形で返す
// （ADR-0085 決めたこと 10: 案内は書いた時に見つけて断る）。課題番号は、known が真を返すもの（repo にもう出ている番号）なら通し、
// 通した番号を allowed に返す（publish が出す前にもう一度当てるときに通す）。行をまたぐ秘密の形も見るよう、全体にも当てる。
func CheckGuide(md string, s *Scrubber, known func(string) bool) (allowed, hits []string) {
	if !utf8.ValidString(md) {
		return nil, []string{"UTF-8 でない"}
	}
	for _, n := range s.Numbers(md) {
		if known(n) {
			allowed = append(allowed, n)
		}
	}
	slices.Sort(allowed)
	allowed = slices.Compact(allowed)
	c := *s
	c.Allowed = allowed
	for i, line := range strings.Split(md, "\n") {
		if what, found := c.Found(line); found {
			hits = append(hits, fmt.Sprintf("行 %d: %s", i+1, what))
		}
	}
	if len(hits) == 0 {
		if what, found := c.Found(md); found {
			hits = append(hits, "行をまたいで: "+what)
		}
	}
	return allowed, hits
}

// Repng は画像のファイルを読み、PNG に書き直した中身を返す（撮った時のメタデータを落とす。ADR-0085 決めたこと 9）。
func Repng(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("画像が読めない: %v", err)
	}
	if st.Size() > imageLimit {
		return nil, fmt.Errorf("画像 %s が %d バイトある（上限 %d）", filepath.Base(path), st.Size(), imageLimit)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("画像が読めない: %v", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("画像 %s が PNG・JPEG・GIF として読めない: %v", filepath.Base(path), err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > pixelsLimit {
		return nil, fmt.Errorf("画像 %s の大きさ %dx%d は受け取れない", filepath.Base(path), cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("画像 %s が読めない: %v", filepath.Base(path), err)
	}
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, img); err != nil {
		return nil, fmt.Errorf("画像 %s を PNG に書き直せない: %v", filepath.Base(path), err)
	}
	return out.Bytes(), nil
}

// BuildAttached は担当が渡した「変更の案内」と「画面の前後」を、判定した head の Artifact にする（ADR-0085 決めたこと 4・9・11）。
// 渡した時の commit が全部 head と同じなら head に結び付け、違えば結び付けずに、先頭の行に渡した時の commit を書く。
// 作り終えた本文を、渡した時に通した番号のほかは同じ規則にもう一度当て、残っていれば出さない印（Error）を付ける（決めたこと 10）。
// a が nil か、渡したものが無ければ何も返さない。置いたファイルが読めなければ誤り。
func BuildAttached(lib string, a *Attached, head string, s *Scrubber) ([]Body, error) {
	if a == nil {
		return nil, nil
	}
	c := *s
	c.Allowed = a.Allowed
	var out []Body
	if a.Guide != nil {
		md, err := readBlob(lib, a.Guide.Hash, ".md")
		if err != nil {
			return nil, err
		}
		body, commit := string(md), head
		if a.Guide.Commit != head {
			commit = ""
			body = fmt.Sprintf("> この案内は commit `%s` の時に書いたもので、判定した commit `%s` とは違います。\n\n", short(a.Guide.Commit), short(head)) + body
		}
		b := Body{Name: NameGuide, Body: body, Hash: hashOf([]byte(body)), Type: "generic", Commit: commit}
		if what, found := c.Found(body); found {
			b.Error = "作った本文にセルの中の語（" + what + "）が残ったので出さない"
		}
		out = append(out, b)
	}
	if len(a.Screens) > 0 {
		var pairs []ScreenPair
		var others []string
		for _, r := range a.Screens {
			p := ScreenPair{Title: r.Title}
			var err error
			if r.Before != "" {
				if p.Before, err = readBlob(lib, r.Before, ".png"); err != nil {
					return nil, err
				}
			}
			if p.After, err = readBlob(lib, r.After, ".png"); err != nil {
				return nil, err
			}
			pairs = append(pairs, p)
			if r.Commit != head && !slices.Contains(others, short(r.Commit)) {
				others = append(others, short(r.Commit))
			}
		}
		commit, note := head, ""
		if len(others) > 0 {
			commit = ""
			note = fmt.Sprintf("この画面は commit %s の時に撮ったもので、判定した commit %s とは違います。", strings.Join(others, "・"), short(head))
		}
		body := ScreensHTML(pairs, note)
		b := Body{Name: NameScreens, Body: body, Hash: hashOf([]byte(body)), Type: "embedded_html", Commit: commit}
		// 担当や command が書いた文（見出しと注記）だけを当てる。HTML の骨組みと埋め込んだ画像は command が作った固定の形で、
		// セルの名前が CSS の名前と同じ語でも読み違えない
		words := []string{note}
		for _, p := range pairs {
			words = append(words, p.Title)
		}
		switch what, found := c.Found(strings.Join(words, "\n")); {
		case found:
			b.Error = "作った本文にセルの中の語（" + what + "）が残ったので出さない"
		case len(body) > ScreensLimit:
			b.Error = fmt.Sprintf("HTML が %d バイトある（上限 %d）ので出さない", len(body), ScreensLimit)
		}
		out = append(out, b)
	}
	return out, nil
}

// ScrubberFor は課題 t の外へ出す文を見る Scrubber（publish と attach と同じもの）。andon issue report が、report.json の
// 外へ出る文にセルの中の語があるかを知らせるのに使う（ADR-0085 決めたこと 10）。
func ScrubberFor(l *ledger.Ledger, t ledger.Issue) (*Scrubber, error) {
	tasks, err := l.List()
	if err != nil {
		return nil, err
	}
	return NewScrubber(t.Worktree(), prefixes(l, tasks), hostname(), t.Str("repo")), nil
}

// HasGuide は課題の資料置き場 lib に、担当が渡した変更の案内があるか。attached.json が読めなければ誤り。
func HasGuide(lib string) (bool, error) {
	a, err := ReadAttached(lib)
	if err != nil {
		return false, err
	}
	return a != nil && a.Guide != nil, nil
}

// Leaks は、外へ出す文 t にセルの中の語があるか。
func (s *Scrubber) Leaks(t string) bool {
	_, n := s.Text(t)
	return n > 0
}

func stale(h *HeadRecord, a *Attached) bool { return false }

func screensNote(recs []ScreenRecord, head string) string {
	var others []string
	for _, r := range recs {
		if r.Commit != head && !slices.Contains(others, short(r.Commit)) {
			others = append(others, short(r.Commit))
		}
	}
	if len(others) == 0 {
		return ""
	}
	return fmt.Sprintf("この画面は commit %s の時に撮ったもので、判定した commit %s とは違います。", strings.Join(others, "・"), short(head))
}
