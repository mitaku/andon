// Package prartifact は andon issue publish: gate が判定した head について、PR の Artifacts（GitHub の public preview）に
// 「検証」と「レビュー」を作り、担当が andon issue attach で渡した「変更の案内」と「画面の前後」と一緒に出す
// （ADR-0085 決めたこと 2〜7・9〜12）。
//
// 材料は課題の library/ の記録（report.json の acceptance[] と waived[]・runs/・レビュアーの課題の findings.json）で、
// 外へ出す前にセルの中の語を省く（scrub.go）。送るのは gh api の PUT だけで、判定した head に結び付ける（commit_oid）。
// 何を出したかは library/artifacts/published.json（schema/published.schema.json）に書く。
// kanban の lock も dispatcher の控えの lock も取らず、課題ごとの自分の lock だけを取る。出せなくても判定・マージ・片付けは止めない
// （dispatcher は終わりを待たない。dispatcher.md §2.19）。
package prartifact

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/flock"
	"andon/internal/fsglob"
	"andon/internal/gate"
	"andon/internal/ledger"
)

const Usage = "usage: andon issue publish <id> [--dry-run | --due]\n" +
	"課題のいちばん新しい gate の記録の head について、PR の Artifacts に「検証」「レビュー」「変更の案内」「画面の前後」を出す（gh api の PUT）。\n" +
	"「検証」と「レビュー」の材料は report.json の acceptance[]・waived[]、library/runs/、レビュアーの課題の findings.json。検査の出力は載せない。\n" +
	"「変更の案内」と「画面の前後」は担当が andon issue attach で渡したもの。渡した時の commit が head と同じときだけ head に結び付け、\n" +
	"違えば結び付けずに先頭の行に渡した時の commit を書く。材料の無い Artifact は出さない。\n" +
	"外へ出す前にセルの中の語（秘密の形・セルのパス・課題番号・セルの名前）を省き、省いた所に印を残す。\n" +
	"何を出したかは library/artifacts/published.json に書く。全部で 20 秒を上限にし、過ぎたら残りを諦める。\n" +
	"dispatcher が判定のあとに別のプロセスで打つ。手で打てば、その head に出し直す（1 回と数える）。\n" +
	"--dry-run は何も書かず送らずに、作った本文を標準出力に出す。\n" +
	"--due は dispatcher が打つ形で、その head がまだ出す時（approve か needs_human・24 時間以内・3 回未満）でなければ何もせず 0。\n" +
	"同時に動く publish はセルで 1 つ（dispatcher から渡された lock か、自分で取る lock）。\n" +
	"終了コード: 出した・出すものが無い 0・出せなかった 1・gate の記録が無い・gate の回らない課題・出す課題でない 3・\n" +
	"pr_artifacts が false か project.json が読めない（出さない）4・ほかの publish が動いている 5。\n"

const (
	exitFail  = 1
	exitUsage = 2
	exitNo    = 3
	exitOff   = 4
	exitBusy  = 5
)

// Attempts は 1 つの head を打ち直す上限（ADR-0085 決めたこと 5）。
const Attempts = 3

// Timeout は 1 回の全部の上限。検査は ANDON_PUBLISH_TIMEOUT（秒）で短くする。
func Timeout() time.Duration {
	if s := os.Getenv("ANDON_PUBLISH_TIMEOUT"); s != "" {
		if n, err := strconv.ParseFloat(s, 64); err == nil && n > 0 {
			return time.Duration(n * float64(time.Second))
		}
	}
	return 20 * time.Second
}

// PublishedFile は library/artifacts/published.json（schema/published.schema.json）。
type PublishedFile struct {
	Issue string       `json:"issue"`
	Heads []HeadRecord `json:"heads"`
}

// HeadRecord は判定した head 1 つの、最後の回の結果。
type HeadRecord struct {
	Head      string           `json:"head"`
	At        string           `json:"at"`
	Attempts  int              `json:"attempts"`
	OK        bool             `json:"ok"`
	Error     string           `json:"error,omitempty"`
	Artifacts []ArtifactRecord `json:"artifacts"`
}

// ArtifactRecord は Artifact 1 つの結果。
type ArtifactRecord struct {
	Name  string `json:"name"`
	Hash  string `json:"hash"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// PublishedPath は課題の資料置き場 lib の published.json。
func PublishedPath(lib string) string { return filepath.Join(lib, "artifacts", "published.json") }

// ReadPublished は published.json を読む。無ければ空。読めなければ誤り。
func ReadPublished(lib, id string) (*PublishedFile, error) {
	b, err := os.ReadFile(PublishedPath(lib))
	if errors.Is(err, os.ErrNotExist) {
		return &PublishedFile{Issue: id, Heads: []HeadRecord{}}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := contract.SchemaPublished.Check(b); err != nil {
		return nil, fmt.Errorf("published.json の形が違う: %v", err)
	}
	var p PublishedFile
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("published.json が読めない: %v", err)
	}
	return &p, nil
}

// Find は head の記録。無ければ nil。
func (p *PublishedFile) Find(head string) *HeadRecord {
	for i := range p.Heads {
		if p.Heads[i].Head == head {
			return &p.Heads[i]
		}
	}
	return nil
}

// Gated は、課題が gate を通る課題か（dispatcher の gated と同じ: 案件 repo の担当の PR の課題。レビュアー・Chief Engineer・
// repo の無い課題・調べる課題は gate を回さないので出さない。ADR-0085 決めたこと 5）。
func Gated(t ledger.Issue) bool {
	reviewer := t.Str("parent") != "" && strings.HasSuffix(t.Str("profile"), "-review")
	return !reviewer && t.Str("profile") != "chief-engineer" && t.Str("repo") != "" && ledger.SettingsOf(t).Deliverable != "candidates"
}

// Check は、dispatcher が出す課題か（ADR-0085 決めたこと 5）: review か done の gate を通る課題で、いちばん新しい gate の記録が
// approve か needs_human、24 時間以内のもので、その head を出し終えた記録が無く、打ち直しが上限に達していない。
// head は判定した head。gate の記録か published.json が読めなければ、出さずに problem に理由を返す（無いと取り違えない）。
func Check(l *ledger.Ledger, t ledger.Issue, now time.Time) (due bool, head, problem string) {
	if s := t.Str("status"); (s != "review" && s != "done") || !Gated(t) {
		return false, "", ""
	}
	lib := l.Library(t.Str("id"))
	g, err := LatestGate(lib)
	if err != nil {
		return false, "", oneLine(err.Error())
	}
	if g == nil || !Published(g.Decision) || !Fresh(g.At, now) {
		return false, "", ""
	}
	p, err := ReadPublished(lib, t.Str("id"))
	if err != nil {
		return false, g.Head, oneLine(err.Error())
	}
	a, err := ReadAttached(lib)
	if err != nil {
		a = nil // 読めない控えは publish が出せなかった印にする。拾うかは published.json で決める
	}
	h := p.Find(g.Head)
	return h == nil || (!h.OK && h.Attempts < Attempts) || stale(h, a), g.Head, ""
}

// dueNow は、dispatcher が渡した課題を、自分の lock の中で見直す（拾ってから起動するまでに判定が動いていれば出さない）。
// a は担当が渡した付け足し（出し終えた head でも、そのあとに渡し直していれば出し直す）。
func dueNow(t ledger.Issue, g *gate.Record, h *HeadRecord, a *Attached) bool {
	if s := t.Str("status"); s != "review" && s != "done" {
		return false
	}
	return Published(g.Decision) && Fresh(g.At, time.Now()) && (h == nil || (!h.OK && h.Attempts < Attempts) || stale(h, a))
}

// slot はセルで 1 つの lock を取る。無い置き場は作る。
func slot() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(SlotPath()), 0o755); err != nil {
		return nil, err
	}
	return flock.TryLock(SlotPath())
}

// Enabled は、プロジェクトの PR に Artifact を書くか（ADR-0085 決めたこと 3）: project.json を読めて、pr_artifacts が false でない。
func Enabled(ws, slug string) (bool, string) {
	p, err := delegate.ReadProject(ws, slug)
	if err != nil {
		return false, "project.json が読めない（" + oneLine(err.Error()) + "）"
	}
	if p.PRArtifacts != nil && !*p.PRArtifacts {
		return false, "project.json の pr_artifacts が false"
	}
	return true, ""
}

var issueIDRe = regexp.MustCompile(`^([A-Z][A-Z0-9]*)-[0-9]+$`)

// SlotEnv は、dispatcher がセルで 1 つの lock（SlotPath）を取ったまま fd 3 で渡したことを子に知らせる環境変数。
const SlotEnv = "ANDON_PUBLISH_SLOT"

// SlotPath は、andon issue publish がセルで 1 つだけ動くための lock のパス（dispatcher の控えの置き場。ADR-0085 決めたこと 5）。
func SlotPath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".local", "state")
	}
	return filepath.Join(dir, "andon", "dispatcher", ".publish.lock")
}

func Main(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 || len(args) > 2 || (len(args) == 2 && args[1] != "--dry-run" && args[1] != "--due") || strings.HasPrefix(args[0], "-") {
		fmt.Fprint(stderr, Usage)
		return exitUsage
	}
	id := ledger.CanonID(args[0])
	dry, due := len(args) == 2 && args[1] == "--dry-run", len(args) == 2 && args[1] == "--due"
	say := func(code int, format string, a ...any) int {
		fmt.Fprintf(stderr, "andon issue publish: %s: "+format+"\n", append([]any{id}, a...)...)
		return code
	}
	if !dry {
		// 全部の上限: gh の PUT は ctx で止まるが、kanban の CLI と project.json を読む git には ctx が無い。返らなければ止めて、
		// セルで 1 つの lock を持ったまま居座らない（打った回は数えられないが、dispatcher も起動の回数を数える）
		stop := time.AfterFunc(Timeout()+2*time.Second, func() {
			say(exitFail, "全部で %s の上限を過ぎたので止めた", Timeout())
			os.Exit(exitFail)
		})
		defer stop.Stop()
		if os.Getenv(SlotEnv) == "3" {
			syscall.CloseOnExec(3) // 渡された lock を、この先で起動する git・kanban・gh に受け継がせない
		} else {
			release, err := slot()
			if errors.Is(err, flock.ErrBusy) {
				return say(exitBusy, "ほかの andon issue publish が動いている（セルで 1 つ）")
			}
			if err != nil {
				return say(exitFail, "%v", err)
			}
			defer release()
		}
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
		return say(exitNo, "gate が回らない課題（レビュアー・Chief Engineer・repo の無い課題・調べる課題）には出さない")
	}
	lib := l.Library(id)
	g, err := LatestGate(lib)
	if err != nil {
		return say(exitFail, "%v", err)
	}
	if g == nil {
		return say(exitNo, "gate の記録が無いので出さない")
	}
	// 手で打つ回も、出す課題の線（review か done で、いちばん新しい判定が approve か needs_human）は越えない。
	// 手で越えてよいのは 24 時間の線と、出し終えた head の線だけ（contract.md §32）
	// （--due の回は lock の中の見直し dueNow が同じ線を見て、当たらなければ 0 で終わる）
	if s := t.Str("status"); !due && s != "review" && s != "done" {
		return say(exitNo, "課題が %s なので出さない（出すのは review か done の課題）", s)
	}
	if !due && !Published(g.Decision) {
		return say(exitNo, "いちばん新しい判定が %s なので出さない（出すのは approve か needs_human）", g.Decision)
	}
	if !dry {
		if ok, why := Enabled(delegate.Workspace(), l.Slug); !ok {
			return say(exitOff, "%s ので出さない", why)
		}
	}
	bodies, berr := build(l, t, lib, g)
	pr := g.PR // 送り先は判定した PR（report.json の pr があとで書き換わっても、判定していない PR へ出さない）
	if dry {
		if berr != nil {
			return say(exitFail, "%v", berr)
		}
		for _, b := range bodies {
			bound := b.Commit
			if bound == "" {
				bound = "結び付けない"
			}
			fmt.Fprintf(stdout, "<!-- %s（%s・commit %s）", b.Name, b.Type, bound)
			if b.Error != "" {
				fmt.Fprintf(stdout, " 出さない: %s", b.Error)
			}
			fmt.Fprintf(stdout, " -->\n%s\n", b.Body)
		}
		return 0
	}
	unlock, err := flock.TryLock(filepath.Join(lib, "artifacts", ".publish.lock"))
	if errors.Is(err, flock.ErrBusy) {
		return say(exitBusy, "同じ課題の andon issue publish が動いている")
	}
	if err != nil {
		return say(exitFail, "%v", err)
	}
	defer unlock()
	pub, err := ReadPublished(lib, id)
	if err != nil {
		return say(exitFail, "%v（直すか消してから打ち直す）", err)
	}
	h := pub.Find(g.Head)
	att, _ := ReadAttached(lib)
	if due && !dueNow(t, g, h, att) {
		fmt.Fprintf(stdout, "出す時でない: commit %s\n", short(g.Head))
		return 0
	}
	if h == nil {
		pub.Heads = append(pub.Heads, HeadRecord{Head: g.Head})
		h = &pub.Heads[len(pub.Heads)-1]
	}
	// 材料が読めない回も 1 回と数えて書く（読めないまま、dispatcher が巡ごとに打ち直し続けない）
	h.Attempts++
	h.Error, h.Artifacts = "", []ArtifactRecord{}
	if berr != nil {
		h.Error = oneLine(berr.Error())
		bodies = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout())
	defer cancel()
	owner, repo, n, ok := contract.ParsePR(pr)
	if !ok && len(bodies) > 0 {
		h.Error = "gate の記録の pr が PR の URL でない"
	}
	for _, b := range bodies {
		a := ArtifactRecord{Name: b.Name, Hash: b.Hash, Error: b.Error}
		switch {
		case a.Error != "":
		case h.Error != "":
			a.Error = h.Error
		case ctx.Err() != nil:
			a.Error = fmt.Sprintf("全部で %s の上限を過ぎたので諦めた", Timeout())
		default:
			if err := put(ctx, owner, repo, n, b.Name, b.Type, b.Body, b.Commit); err != nil {
				a.Error = oneLine(err.Error())
			} else {
				a.OK = true
			}
		}
		h.Artifacts = append(h.Artifacts, a)
	}
	h.OK = h.Error == ""
	var failed []string
	for _, a := range h.Artifacts {
		if !a.OK {
			h.OK = false
			failed = append(failed, a.Name+": "+a.Error)
		}
	}
	h.At = time.Now().UTC().Format("2006-01-02T15:04:05Z")
	if h.Error != "" && len(h.Artifacts) > 0 {
		h.Error = "" // 理由は Artifact ごとの行に書いた
	}
	if err := os.MkdirAll(filepath.Dir(PublishedPath(lib)), 0o755); err != nil {
		return say(exitFail, "%v", err)
	}
	if err := contract.Write(PublishedPath(lib), contract.SchemaPublished, pub); err != nil {
		return say(exitFail, "published.json を書けない: %v", err)
	}
	if !h.OK {
		if len(failed) == 0 {
			failed = append(failed, h.Error)
		}
		return say(exitFail, "commit %s の Artifact を出せない（%d 回目）: %s", short(g.Head), h.Attempts, strings.Join(failed, "・"))
	}
	names := make([]string, 0, len(h.Artifacts))
	for _, a := range h.Artifacts {
		names = append(names, a.Name)
	}
	if len(names) == 0 {
		fmt.Fprintf(stdout, "出すものが無い（受け入れ条件も記録もレビューも無い）: commit %s\n", short(g.Head))
		return 0
	}
	fmt.Fprintf(stdout, "出した: %s（commit %s）\n", strings.Join(names, "・"), short(g.Head))
	return 0
}

// build は課題 t の材料を読み、判定（gate の記録 g）の head の「検証」と「レビュー」を返す。
func build(l *ledger.Ledger, t ledger.Issue, lib string, g *gate.Record) ([]Body, error) {
	rep, err := contract.ReadReport(filepath.Join(lib, "report.json"))
	if err != nil {
		return nil, fmt.Errorf("report.json が読めない: %v", err)
	}
	tasks, err := l.List()
	if err != nil {
		return nil, err
	}
	// 履歴が読めないと、レビュアーの課題を選べず「レビュー」を黙って落とす。読めないものを無いと取り違えない
	rows, err := l.ReadLog()
	if err != nil {
		return nil, fmt.Errorf("kanban の履歴が読めない: %v", err)
	}
	m, err := Load(l, rows, tasks, t, g.Head, g.At, rep)
	if err != nil {
		return nil, err
	}
	pre, err := prefixes(l, tasks)
	if err != nil {
		return nil, err
	}
	host, err := hostname()
	if err != nil {
		return nil, err
	}
	s := NewScrubber(t.Worktree(), pre, host, t.Str("repo"))
	out := Build(m, s)
	// 担当が渡した付け足しの控えが読めなくても、「検証」と「レビュー」は巻き込まず、付け足しの 2 つを出さない印にする
	a, err := ReadAttached(lib)
	if err != nil {
		return append(out, broken(NameGuide, err), broken(NameScreens, err)), nil
	}
	return append(out, BuildAttached(lib, a, g.Head, s)...), nil
}

// Body は作った Artifact 1 つ。Error が空でなければ出さない（セルの中の語が残った）。
// Type は Artifact の種類（generic は Markdown、embedded_html は HTML）。Commit は結び付ける commit（空なら結び付けない）。
type Body struct {
	Name, Body, Hash, Error string
	Type, Commit            string
}

// Build は材料から「検証」と「レビュー」を作る。材料の無いものは返さない。作り終えた本文を同じ規則にもう一度当て、
// 残っていればその Artifact を出さない印（Error）を付ける（ADR-0085 決めたこと 10）。
func Build(m *Material, s *Scrubber) []Body {
	var out []Body
	for _, f := range []struct {
		name string
		make func(*Material, *Scrubber) (string, bool)
	}{{NameVerification, Verification}, {NameReview, Review}} {
		body, ok := f.make(m, s)
		if !ok {
			continue
		}
		sum := sha256.Sum256([]byte(body))
		b := Body{Name: f.name, Body: body, Hash: "sha256:" + hex.EncodeToString(sum[:]), Type: "generic", Commit: m.Head}
		if what, found := s.Found(body); found {
			b.Error = "作った本文にセルの中の語（" + what + "）が残ったので出さない"
		}
		out = append(out, b)
	}
	return out
}

// put は gh api の PUT で Artifact を 1 つ書く（ADR-0085 決めたこと 12）。本文は標準入力で渡す（引数だと 128 KiB で断られる）。
// commit が空なら commit_oid を送らない（結び付けない。決めたこと 11）。
func put(ctx context.Context, owner, repo, n, name, typ, body, commit string) error {
	if typ == "" {
		typ = "generic"
	}
	v := map[string]string{"type": typ, "body": body}
	if commit != "" {
		v["commit_oid"] = commit
	}
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("repos/%s/%s/pulls/%s/artifacts/%s", owner, repo, n, url.PathEscape(name))
	cmd := exec.CommandContext(ctx, "gh", "api", "-X", "PUT", path, "--input", "-")
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stdout = io.Discard
	var errb bytes.Buffer
	cmd.Stderr = &errb
	// 時間切れでは gh の子まで止める（gh が残した子が出力の管を持ったまま返らないことがある）
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("全部で %s の上限を過ぎたので諦めた", Timeout())
		}
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("gh api の PUT が通らない: %s", oneLine(msg))
	}
	return nil
}

func oneLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return "理由が分からない"
	}
	return s
}

// prefixes は課題番号の頭: プロジェクトの頭と、kanban の課題の id の頭と、同じセルのほかのプロジェクトの課題の頭の全部。
// ほかのプロジェクトの課題の置き場を一覧できなければ誤り（頭を取りこぼすと、その課題番号が消されずに外へ出る）。
func prefixes(l *ledger.Ledger, tasks []ledger.Issue) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if p, err := delegate.ReadProject(delegate.Workspace(), l.Slug); err == nil {
		add(p.Project.Prefix)
	}
	for _, t := range tasks {
		if m := issueIDRe.FindStringSubmatch(t.Str("id")); m != nil {
			add(m[1])
		}
	}
	// 同じセルのほかのプロジェクトの課題番号も、セルの中の語（課題の置き場の名前から読む）
	dirs, err := fsglob.Glob(filepath.Join(delegate.Workspace(), "projects", "*", "kanban", "issues", "*"))
	if err != nil {
		return nil, fmt.Errorf("セルの課題の置き場を一覧できない（課題番号の頭を集められない）: %v", err)
	}
	for _, d := range dirs {
		if m := issueIDRe.FindStringSubmatch(filepath.Base(d)); m != nil {
			add(m[1])
		}
	}
	return out, nil
}

// hostname はセルの名前（消す語）。取れなければ誤り（空のまま消すと、セルの名前が外へ出る）。
func hostname() (string, error) {
	h, err := os.Hostname()
	if err != nil {
		return "", fmt.Errorf("セルの名前（ホスト名）が分からない: %v", err)
	}
	return h, nil
}
