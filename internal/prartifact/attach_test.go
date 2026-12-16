package prartifact

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ADR-0085 受け入れ条件 7（案内の分。ADR-0085 決めたこと 10）: セルのパス・課題番号・秘密の形・セルの名前を入れた案内は、行の番号を
// 出して断る。repo にもう出ている架空の番号は通る。
func TestCheckGuide(t *testing.T) {
	token := "ghp" + "_" + "0123456789abcdefghijABCDEFGHIJ012345" // repo の文字列に秘密の形を置かない（tests/public.sh）
	md := strings.Join([]string{
		"# 変更の案内",                                // 1
		"設定は /workspace/projects/x を読む。",         // 2
		"S-0013 の続き。",                            // 3
		"鍵は " + token + " です。",                   // 4
		"cell-blue の上で確かめた。",                     // 5
		"例の番号 S-0012 は架空。",                       // 6
		"```mermaid\nflowchart LR\n  A-->B\n```", // 7〜10
	}, "\n")
	known := func(n string) bool { return n == "S-0012" }
	allowed, hits := CheckGuide(md, scrubber(), known)
	want := []string{"行 2: セルのパス", "行 3: 課題番号 S-0013", "行 4: 秘密の形（github）", "行 5: セルの名前"}
	if strings.Join(hits, "|") != strings.Join(want, "|") {
		t.Errorf("断る行: got %q want %q", hits, want)
	}
	if strings.Join(allowed, ",") != "S-0012" {
		t.Errorf("repo にもう出ている番号を通さない: %q", allowed)
	}
	// 当たる場合: 全角・小文字・効かない形の記号で書いた番号も見つける。repo に無い番号は通さない
	for _, line := range []string{"Ｓ－００１３", "s-0013", `S\-0013`} {
		if _, hits := CheckGuide(line, scrubber(), known); len(hits) != 1 || !strings.HasPrefix(hits[0], "行 1: 課題番号") {
			t.Errorf("%q を見逃す: %q", line, hits)
		}
	}
	// 通る場合: セルの中の語の無い案内と、架空の番号だけの案内
	for _, ok := range []string{"# 案内\n\n読む順は a.go → b.go。\n", "例: S-0012 を渡す"} {
		if _, hits := CheckGuide(ok, scrubber(), known); len(hits) != 0 {
			t.Errorf("%q を断る: %q", ok, hits)
		}
	}
	// 通した番号は、publish の最後の確かめでも通る（ほかの番号は通らない）
	s := scrubber()
	s.Allowed = []string{"S-0012"}
	if _, found := s.Found("例の番号 S-0012"); found {
		t.Error("通した番号を publish の確かめが断る")
	}
	if _, found := s.Found("例の番号 S-0012 と S-0013"); !found {
		t.Error("通していない番号を publish の確かめが見逃す")
	}
}

// pngWithText は w×h の PNG に、撮った時のメタデータ（tEXt の chunk）を足したもの。
func pngWithText(t *testing.T, w, h int, c color.Color, meta string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	data := []byte("Comment\x00" + meta)
	chunk := make([]byte, 0, 12+len(data))
	chunk = binary.BigEndian.AppendUint32(chunk, uint32(len(data)))
	chunk = append(chunk, "tEXt"...)
	chunk = append(chunk, data...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(append([]byte("tEXt"), data...)))
	// IHDR（8 + 25 バイト）の直後に差す
	out := append(append(append([]byte{}, raw[:33]...), chunk...), raw[33:]...)
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Fatalf("前提: メタデータを足した PNG が読めない: %v", err)
	}
	if !bytes.Contains(out, []byte(meta)) {
		t.Fatal("前提: メタデータが入っていない")
	}
	return out
}

// ADR-0085 受け入れ条件 8（ADR-0085 決めたこと 9）: andon issue attach --screen が組む HTML に <script> と外の URL が無く、
// 埋め込んだ画像に元のメタデータが無く、前後を見比べる形（並べる・重ねる）がある。
// ANDON_SCREENS_SAMPLE にパスを渡すと、組んだ HTML を書く（playwright-cli で開いて見比べを確かめる写しを撮る）。
func TestScreensHTML(t *testing.T) {
	dir := t.TempDir()
	const meta = "camera-owner-secret-meta"
	before := filepath.Join(dir, "before.png")
	after := filepath.Join(dir, "after.png")
	os.WriteFile(before, pngWithText(t, 320, 200, color.RGBA{0x24, 0x29, 0x2f, 0xff}, meta), 0o644)
	os.WriteFile(after, pngWithText(t, 320, 200, color.RGBA{0x1f, 0x88, 0x3d, 0xff}, meta), 0o644)
	var pairs []ScreenPair
	for _, p := range [][2]string{{before, after}} {
		b, err := Repng(p[0])
		if err != nil {
			t.Fatal(err)
		}
		a, err := Repng(p[1])
		if err != nil {
			t.Fatal(err)
		}
		for _, img := range [][]byte{a, b} {
			if bytes.Contains(img, []byte(meta)) || bytes.Contains(img, []byte("tEXt")) {
				t.Error("書き直した画像に元のメタデータが残る")
			}
		}
		pairs = append(pairs, ScreenPair{Title: "設定の画面 <b>&</b>", Before: b, After: a})
	}
	pairs = append(pairs, ScreenPair{Title: "新しい一覧の画面", After: pairs[0].After})
	html := ScreensHTML(pairs, "この画面は commit 111111111111 の時に撮ったもの")
	if p := os.Getenv("ANDON_SCREENS_SAMPLE"); p != "" {
		if err := os.WriteFile(p, []byte(html), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	low := strings.ToLower(html)
	for _, bad := range []string{"<script", "javascript:", "http://", "https://", "//", "@import", "url(", "<link", "<iframe", "<object", "<embed", meta, "<b>",
		"srcset", "http-equiv", "<form", "<base", "src='", "href=", "<svg", "<frame", "on" + "load=", "on" + "error="} {
		if bad == "//" {
			// プロトコルを省いた外の URL（src="//example.com"）。data: の base64 の中の // は外の URL でない
			if regexp.MustCompile(`(src|href)\s*=\s*"//`).MatchString(low) {
				t.Errorf("HTML にプロトコルを省いた外の URL がある")
			}
			continue
		}
		if strings.Contains(low, strings.ToLower(bad)) {
			t.Errorf("HTML に %q がある", bad)
		}
	}
	for _, m := range regexp.MustCompile(`(?:src|href)="([^"]*)"`).FindAllStringSubmatch(html, -1) {
		if !strings.HasPrefix(m[1], "data:image/png;base64,") {
			t.Errorf("埋め込みでない参照 %q", m[1])
		}
	}
	for _, want := range []string{"<h2>設定の画面 &lt;b&gt;&amp;&lt;/b&gt;</h2>", "並べる", "半分ずつ重ねる", "違う所", "新しい画面なので、前の画像は無い", "commit 111111111111", "mix-blend-mode:difference"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML に %q が無い", want)
		}
	}
	// 前と後の画像は 1 枚ずつだけ埋め込む（並べる形と重ねる形で同じ画像を 2 度入れない）
	if n := strings.Count(html, "data:image/png;base64,"); n != 3 {
		t.Errorf("埋め込んだ画像の数が %d（want 3）", n)
	}
	// 読めない画像は断る
	bad := filepath.Join(dir, "bad.png")
	os.WriteFile(bad, []byte("not an image"), 0o644)
	if _, err := Repng(bad); err == nil {
		t.Error("読めない画像を受け取る")
	}
}

// attachIssue は、worktree（git の repo。example.md に架空の番号 S-0012 がある）を持つ課題を doing で作る。
func attachIssue(t *testing.T) (root, id, wt string) {
	t.Helper()
	root, id = manualIssue(t, "doing")
	wt = filepath.Join(t.TempDir(), "wt")
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", wt}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, b)
		}
	}
	os.MkdirAll(wt, 0o755)
	git("init", "-q")
	os.WriteFile(filepath.Join(wt, "example.md"), []byte("例の課題番号は S-0012。\n"), 0o644)
	git("add", ".")
	git("commit", "-qm", "init")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	cmd := exec.Command("kanban", "set", id, "worktree="+wt)
	cmd.Dir = root
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("kanban set: %v: %s", err, b)
	}
	return root, id, wt
}

// ADR-0085 受け入れ条件 7・8（andon issue attach の口）: セルの中の語を入れた案内は行の番号を出して断り、置かない。架空の番号は通る。
// 3,000,000 バイトを超える組は断り、前に置いた組を残す。doing でない課題は 3 で断る。
func TestAttachMain(t *testing.T) {
	root, id, wt := attachIssue(t)
	lib := filepath.Join(root, "kanban", "issues", id, "library")
	dir := t.TempDir()
	run := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		rc := AttachMain(append([]string{id}, args...), nil, &out, &errb)
		return rc, out.String() + errb.String()
	}
	guide := filepath.Join(dir, "guide.md")
	os.WriteFile(guide, []byte("# 案内\n記録は "+wt+"/x と /workspace/y にある。\nS-0099 の続き。\n"), 0o644)
	if rc, out := run("--guide", guide); rc != exitFail || !strings.Contains(out, "行 2: ") || !strings.Contains(out, "行 3: 課題番号 S-0099") {
		t.Errorf("セルの中の語のある案内を、行の番号を出して断らない: rc=%d %s", rc, out)
	}
	if _, err := os.Stat(AttachedPath(lib)); err == nil {
		t.Error("断った案内で attached.json を書いた")
	}
	os.WriteFile(guide, []byte("# 案内\n例の番号 S-0012 を読む。\n"), 0o644)
	if rc, out := run("--guide", guide); rc != 0 {
		t.Fatalf("架空の番号だけの案内を断る: rc=%d %s", rc, out)
	}
	a, err := ReadAttached(lib)
	if err != nil || a == nil || a.Guide == nil || strings.Join(a.Allowed, ",") != "S-0012" {
		t.Fatalf("案内を置いたことを書かない: %+v %v", a, err)
	}
	if md, err := readBlob(lib, a.Guide.Hash, ".md"); err != nil || !strings.Contains(string(md), "例の番号 S-0012") {
		t.Errorf("置いた案内が読めない: %v", err)
	}
	// 画面: 前後の組と、前の無い新しい画面。同じ見出しは置き換える
	small := filepath.Join(dir, "small.png")
	os.WriteFile(small, pngWithText(t, 40, 30, color.White, "meta"), 0o644)
	if rc, out := run("--screen", "設定の画面", small, small); rc != 0 {
		t.Fatalf("画面の組を受け取らない: rc=%d %s", rc, out)
	}
	if rc, out := run("--screen", "新しい画面", "--new", small); rc != 0 {
		t.Fatalf("前の無い画面を受け取らない: rc=%d %s", rc, out)
	}
	if rc, out := run("--screen", "設定の画面", small, small); rc != 0 {
		t.Fatalf("同じ見出しで置き直せない: rc=%d %s", rc, out)
	}
	if a, _ = ReadAttached(lib); len(a.Screens) != 2 || a.Screens[1].Before != "" {
		t.Fatalf("画面の組の数か形が違う: %+v", a.Screens)
	}
	// 見出しのセルの中の語も断る
	if rc, out := run("--screen", "S-0099 の画面", small, small); rc != exitFail || !strings.Contains(out, "課題番号") {
		t.Errorf("見出しの課題番号を断らない: rc=%d %s", rc, out)
	}
	// 3,000,000 バイトを超える組は断り、前の組を残す（ノイズの画像は縮まない）
	big := image.NewRGBA(image.Rect(0, 0, 1000, 1000))
	rand.New(rand.NewSource(1)).Read(big.Pix)
	var bb bytes.Buffer
	png.Encode(&bb, big)
	bigp := filepath.Join(dir, "big.png")
	os.WriteFile(bigp, bb.Bytes(), 0o644)
	if rc, out := run("--screen", "大きい画面", bigp, bigp); rc != exitFail || !strings.Contains(out, "上限 3000000") {
		t.Errorf("3,000,000 バイトを超える組を断らない: rc=%d %s", rc, out)
	}
	if a, _ = ReadAttached(lib); len(a.Screens) != 2 {
		t.Errorf("断った組で前の組が変わる: %+v", a.Screens)
	}
	// 使い方の誤り
	for _, args := range [][]string{{"--screen", "x", small}, {"--guide"}, {"--screen", "", small, small}, {"--screen", "x", "--new"}} {
		if rc, _ := run(args...); rc != exitUsage {
			t.Errorf("%q を使い方の誤りで断らない: rc=%d", args, rc)
		}
	}
	// doing でない課題は 3
	cmd := exec.Command("kanban", "review", id)
	cmd.Dir = root
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("kanban review: %v: %s", err, b)
	}
	if rc, out := run("--guide", guide); rc != exitNotDoing {
		t.Errorf("doing でない課題で受け取る: rc=%d %s", rc, out)
	}
}

// ADR-0085 決めたこと 4・11: 案内は「変更の案内」の Markdown、画面は「画面の前後」の HTML の固定の名前で作る。案内と画面は、渡した時の commit が判定した head と同じなら結び付け、違えば結び付けずに先頭に書いた時の
// commit を書く。置いたファイルが書き換わっていれば出さない印を付ける。
func TestBuildAttachedBinding(t *testing.T) {
	lib := t.TempDir()
	md := []byte("# 案内\n読む順は a.go。\n")
	gh, _ := writeBlob(lib, md, ".md")
	img := pngWithText(t, 4, 4, color.Black, "m")
	ih, _ := writeBlob(lib, img, ".png")
	a := &Attached{Issue: "S-1", Guide: &GuideRecord{Hash: gh, Commit: headSHA, At: "2026-12-16T00:00:00Z"},
		Screens: []ScreenRecord{{Title: "画面", After: ih, Commit: headSHA, At: "2026-12-16T00:00:00Z"}}}
	bodies := BuildAttached(lib, a, headSHA, scrubber())
	if len(bodies) != 2 {
		t.Fatalf("作れない: %d", len(bodies))
	}
	for _, b := range bodies {
		if b.Commit != headSHA || b.Error != "" || strings.Contains(b.Body, "とは違います") {
			t.Errorf("%s: 同じ commit なのに結び付けない: %+v", b.Name, b.Commit)
		}
	}
	if bodies[0].Type != "generic" || bodies[1].Type != "embedded_html" {
		t.Errorf("種類が違う: %s %s", bodies[0].Type, bodies[1].Type)
	}
	bodies = BuildAttached(lib, a, nextSHA, scrubber())
	for _, b := range bodies {
		if b.Commit != "" || !strings.Contains(b.Body, short(headSHA)) || !strings.Contains(b.Body, "とは違います") {
			t.Errorf("%s: 違う commit なのに結び付けるか、書いた時の commit を書かない: %q", b.Name, b.Commit)
		}
	}
	if !strings.HasPrefix(bodies[0].Body, "> この案内は commit `"+short(headSHA)+"`") {
		t.Errorf("案内の先頭の行に書いた時の commit が無い:\n%s", bodies[0].Body)
	}
	os.WriteFile(blobPath(lib, gh, ".md"), []byte("書き換えた"), 0o644)
	if b := BuildAttached(lib, a, headSHA, scrubber()); b[0].Error == "" {
		t.Error("書き換わった案内を出す")
	}
}
