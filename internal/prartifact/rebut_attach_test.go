package prartifact

import (
	"bytes"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ADR-0085 決めたこと 10: 案内の Markdown が外で同じに見える書き方（HTML の文字参照・注釈で割る・強調やコードで割る・
// Mermaid の文字参照・ハイフンの替え字・結合の字・似た形の字・数学用の数字）でセルの中の語を書いても、書いた時に断る。
func TestGuideBypassVariants(t *testing.T) {
	none := func(string) bool { return false }
	for _, in := range []string{
		"S&#45;0013", "S&#x2D;0013", "&#47;workspace/projects/x", "[x](&#x2F;workspace/y)", "cell&#45;blue",
		"S-<!---->0013", "/work<!-- x -->space/x", "S-**0013**", "/work*space*/x", "`S-`0013", "S-~~0~~013",
		`A["S#45;0013"]`,
		"S‐0013", "S‑0013", "S−0013", "S﹣0013", "S–0013",
		"S-0͏013", "S-0️013", "Sㅤ-0013",
		"Ѕ-0013", "Сell-blue", "S-\U0001D7CE\U0001D7CE\U0001D7CF\U0001D7D1",
		// 変種: 大文字の X の文字参照・名前の文字参照・改行をまたぐ注釈・小文字のキリル文字・数学用の太字の S・文字参照の s
		"S&#X2D;0013", "S&hyphen;0013", "S-<!--\n-->0013", "c\u0435ll-blue", "\U0001D412-0013", "/work&#115;pace/x",
	} {
		if _, hits := CheckGuide(in, scrubber(), none); len(hits) == 0 {
			t.Errorf("%q を見逃す", in)
		}
	}
	// 通る場合: ふつうの強調・コード・文字参照・ハイフンは断らない
	for _, ok := range []string{"**大事**な所は `a.go` の &amp; の扱い", "前後 — 2 つ", "A-->B の図"} {
		if _, hits := CheckGuide(ok, scrubber(), none); len(hits) != 0 {
			t.Errorf("%q を断る: %q", ok, hits)
		}
	}
}

// 担当が渡した付け足し（案内・画面）の中身が壊れていても、「検証」と「レビュー」は巻き込まず、付け足しだけを出さない印にする。
func TestBuildAttachedBrokenKeepsOthers(t *testing.T) {
	lib := t.TempDir()
	gh, _ := writeBlob(lib, []byte("# 案内\n"), ".md")
	a := &Attached{Issue: "S-1", Guide: &GuideRecord{Hash: gh, Commit: headSHA, At: "2026-12-16T00:00:00Z"},
		Screens: []ScreenRecord{{Title: "画面", After: "sha256:" + strings.Repeat("0", 64), Commit: headSHA, At: "2026-12-16T00:00:00Z"}}}
	os.WriteFile(blobPath(lib, gh, ".md"), []byte("書き換えた"), 0o644)
	bodies := BuildAttached(lib, a, headSHA, scrubber())
	if len(bodies) != 2 || bodies[0].Error == "" || bodies[1].Error == "" {
		t.Errorf("壊れた付け足しを出さない印にしない: %+v", bodies)
	}
}

// 案内と画像に、終わらないファイル（/dev/zero）や大きさの言えないファイルを渡しても、読み続けずに断る。
func TestAttachRefusesNonRegular(t *testing.T) {
	_, id, _ := attachIssue(t)
	dir := t.TempDir()
	small := filepath.Join(dir, "small.png")
	os.WriteFile(small, pngWithText(t, 4, 4, color.White, "m"), 0o644)
	fifo := filepath.Join(dir, "fifo")
	if err := exec.Command("mkfifo", fifo).Run(); err != nil {
		t.Fatal(err)
	}
	// 変種: 書き手の無い FIFO（開くと待つ）・ディレクトリ・後の画像の側
	for _, args := range [][]string{{"--guide", "/dev/zero"}, {"--screen", "x", "/dev/zero", small}, {"--guide", fifo}, {"--guide", dir}, {"--screen", "x", "--new", fifo}} {
		done := make(chan int, 1)
		go func() {
			var out bytes.Buffer
			done <- AttachMain(append([]string{id}, args...), nil, &out, &out)
		}()
		select {
		case rc := <-done:
			if rc != exitFail {
				t.Errorf("%q を断らない: rc=%d", args, rc)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%q を読み続けて返らない", args)
		}
	}
}

// 架空の番号を通すのは、既定の branch（origin の既定の branch との分かれ目）にもう出ている番号だけ。担当の branch に
// commit した写しでは通らない。大文字と小文字は区別する（repo の s-0013 で S-0013 を通さない）。
func TestInRepoUsesBase(t *testing.T) {
	root, id, wt := attachIssue(t)
	_ = root
	gitIn(t, wt, "checkout", "-q", "-b", "work")
	os.WriteFile(filepath.Join(wt, "copy.md"), []byte("本物の番号 S-0099 と s-0013\n"), 0o644)
	gitIn(t, wt, "add", ".")
	gitIn(t, wt, "commit", "-qm", "copy")
	guide := filepath.Join(t.TempDir(), "g.md")
	for _, n := range []string{"S-0099", "S-0013"} {
		os.WriteFile(guide, []byte("番号 "+n+"\n"), 0o644)
		var out bytes.Buffer
		if rc := AttachMain([]string{id, "--guide", guide}, nil, &out, &out); rc != exitFail {
			t.Errorf("branch に commit した写しの %s を通す: rc=%d %s", n, rc, out.String())
		}
	}
	os.WriteFile(guide, []byte("例の番号 S-0012\n"), 0o644)
	var out bytes.Buffer
	if rc := AttachMain([]string{id, "--guide", guide}, nil, &out, &out); rc != 0 {
		t.Errorf("既定の branch にある架空の番号を断る: rc=%d %s", rc, out.String())
	}
}

// commit していない変更のある worktree では受け取らない（撮った画面と案内が、控える commit について言えるものでなくなる。決めたこと 11）。
func TestAttachRefusesDirty(t *testing.T) {
	_, id, wt := attachIssue(t)
	guide := filepath.Join(t.TempDir(), "g.md")
	os.WriteFile(guide, []byte("# 案内\n"), 0o644)
	// 変種: 書き換えただけ・add しただけ（index にだけある変更）
	for i, stage := range []bool{false, true} {
		os.WriteFile(filepath.Join(wt, "example.md"), []byte(fmt.Sprintf("書き換えた %d\n", i)), 0o644)
		if stage {
			gitIn(t, wt, "add", "example.md")
		}
		var out bytes.Buffer
		if rc := AttachMain([]string{id, "--guide", guide}, nil, &out, &out); rc != exitFail || !strings.Contains(out.String(), "commit していない") {
			t.Errorf("commit していない変更（add=%v）のある worktree で受け取る: rc=%d %s", stage, rc, out.String())
		}
	}
	// 通る場合: 追跡していない新しいファイル（撮った画像を置いた）だけなら受け取る
	gitIn(t, wt, "reset", "-q")
	gitIn(t, wt, "checkout", "-q", "--", ".")
	os.WriteFile(filepath.Join(wt, "shot.png"), []byte("x"), 0o644)
	var out bytes.Buffer
	if rc := AttachMain([]string{id, "--guide", guide}, nil, &out, &out); rc != 0 {
		t.Errorf("追跡していないファイルだけの worktree で断る: rc=%d %s", rc, out.String())
	}
}

// 空に見える案内（BOM だけ・HTML の注釈だけ）は空として断る。
func TestAttachRefusesEmptyLike(t *testing.T) {
	_, id, _ := attachIssue(t)
	guide := filepath.Join(t.TempDir(), "g.md")
	for _, body := range []string{"\uFEFF\n", "<!-- 下書き -->\n\n", "\uFEFF<!--a-->\n<!--\nb\n-->\n \t\n"} {
		os.WriteFile(guide, []byte(body), 0o644)
		var out bytes.Buffer
		if rc := AttachMain([]string{id, "--guide", guide}, nil, &out, &out); rc != exitFail {
			t.Errorf("空に見える案内 %q を受け取る: rc=%d", body, rc)
		}
	}
}

// 渡した時に数える大きさは、出す時の注記（違う commit を並べる）のいちばん長い形で数える。
func TestScreensNoteWorstCase(t *testing.T) {
	var recs []ScreenRecord
	for i := range 30 {
		recs = append(recs, ScreenRecord{Title: "x", Commit: strings.Repeat(string(rune('a'+i%6)), 39) + string(rune('0'+i%10))})
	}
	if worst, real := screensNote(recs, ""), screensNote(recs, headSHA); len(worst) < len(real) {
		t.Errorf("渡した時の注記（%d バイト）が出す時（%d バイト）より短い", len(worst), len(real))
	}
}

// report の知らせは、publish が出さないと決める形（全角・URL エンコード）も知らせる。
func TestLeaks(t *testing.T) {
	s := scrubber()
	for _, in := range []string{"Ｓ－００１３ の出力", "%2Fworkspace%2Fx", "/workspace/x"} {
		if !s.Leaks(in) {
			t.Errorf("%q を知らせない", in)
		}
	}
	if s.Leaks("go test ./internal/x の出力") {
		t.Error("セルの中の語の無い文を知らせる")
	}
}

// 種類の無い Body を送っても、type を空で送らない。
func TestPutDefaultType(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\ncat > "+filepath.Join(dir, "body")+"\n"), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := put(t.Context(), "o", "r", "1", NameGuide, "", "x", ""); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "body"))
	if !strings.Contains(string(b), `"type":"generic"`) || strings.Contains(string(b), "commit_oid") {
		t.Errorf("送った本文: %s", b)
	}
}

// 出し終えた head でも、そのあとに担当が案内か画面を渡し直していれば、出し直す（同じ head のまま判定し直した回）。
func TestStaleAfterReattach(t *testing.T) {
	h := &HeadRecord{Head: headSHA, At: "2026-12-16T05:00:00Z", Attempts: 1, OK: true}
	a := &Attached{Guide: &GuideRecord{At: "2026-12-16T06:00:00Z"}}
	if !stale(h, a) {
		t.Error("出したあとに渡し直した案内を出し直さない")
	}
	a.Guide.At = "2026-12-16T04:00:00Z"
	if stale(h, a) || stale(h, nil) || stale(nil, a) {
		t.Error("渡し直していないのに出し直す")
	}
}

// 中身のファイルを置くときに、一時の名前に置かれた symlink を辿って、指す先を書き換えない。
func TestWriteBlobTmpSymlink(t *testing.T) {
	lib := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim")
	os.WriteFile(victim, []byte("元"), 0o644)
	b := []byte("中身")
	p := blobPath(lib, hashOf(b), ".md")
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.Symlink(victim, p+".tmp"); err != nil {
		t.Fatal(err)
	}
	if _, err := writeBlob(lib, b, ".md"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(victim); string(got) != "元" {
		t.Errorf("一時の名前の symlink を辿って書き換えた: %q", got)
	}
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("置いたファイルがふつうのファイルでない: %v", err)
	}
}

// 画面ごとに、撮った commit が判定した head と違えば、その画面の所にも書く（どの画面が古いかが分かる）。
func TestScreensPerSectionNote(t *testing.T) {
	lib := t.TempDir()
	ih, _ := writeBlob(lib, pngWithText(t, 4, 4, color.Black, "m"), ".png")
	a := &Attached{Screens: []ScreenRecord{{Title: "新しい", After: ih, Commit: headSHA}, {Title: "古い", After: ih, Commit: otherSHA}}}
	bodies := BuildAttached(lib, a, headSHA, scrubber())
	if len(bodies) != 1 {
		t.Fatal(len(bodies))
	}
	h := bodies[0].Body
	i, j := strings.Index(h, "<h2>古い</h2>"), strings.Index(h, "<h2>新しい</h2>")
	if i < 0 || !strings.Contains(h[i:], "commit "+short(otherSHA)+" の時に撮った") || strings.Contains(h[j:i], "の時に撮った") {
		t.Errorf("古い画面の所に撮った commit を書かない:\n%s", withoutData(h))
	}
}

func withoutData(h string) string {
	for {
		i := strings.Index(h, "base64,")
		if i < 0 {
			return h
		}
		j := strings.IndexByte(h[i:], '"')
		h = h[:i] + h[i+j:]
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, b)
	}
}
