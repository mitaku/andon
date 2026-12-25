package prartifact

import (
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// attached.json の allowed（渡した時に通した番号）は、publish の時に既定の branch でもう一度確かめる。書き換えた控えで、
// repo に出ていない課題番号を Artifact に通さない（ADR-0085 決めたこと 10）。publish の dry-run も送る時も同じ BuildAttached を通る。
func TestBuildAttachedRechecksAllowed(t *testing.T) {
	_, _, wt := attachIssue(t)
	lib := t.TempDir()
	png := pngWithText(t, 4, 3, color.White, "")
	shot, err := writeBlob(lib, png, ".png")
	if err != nil {
		t.Fatal(err)
	}
	head := revParse(t, wt)
	guide := func(body string) *GuideRecord {
		h, err := writeBlob(lib, []byte(body), ".md")
		if err != nil {
			t.Fatal(err)
		}
		return &GuideRecord{Hash: h, Commit: head, At: "2026-12-16T00:00:00Z"}
	}
	screen := func(title string) []ScreenRecord {
		return []ScreenRecord{{Title: title, After: shot, Commit: head, At: "2026-12-16T00:00:00Z"}}
	}
	sc := func(worktree string) *Scrubber { return NewScrubber(worktree, []string{"S"}, "", "") }

	// 既定の branch には無いが、担当の branch に commit した番号
	os.WriteFile(filepath.Join(wt, "branch.md"), []byte("S-0097 の写し\n"), 0o644)
	gitIn(t, wt, "add", ".")
	gitIn(t, wt, "commit", "-qm", "branch")
	branchHead := revParse(t, wt)

	for _, c := range []struct {
		name string
		a    *Attached
		wt   string
		head string
	}{
		{"guide_unknown", &Attached{Guide: guide("S-0099 の続き\n"), Allowed: []string{"S-0099"}}, wt, head},
		{"title_unknown", &Attached{Screens: screen("S-0098 の画面"), Allowed: []string{"S-0098"}}, wt, head},
		{"branch_only", &Attached{Guide: guide("S-0097 の続き\n"), Allowed: []string{"S-0097"}}, wt, branchHead},
		{"no_worktree", &Attached{Guide: guide("S-0012 の続き\n"), Allowed: []string{"S-0012"}}, filepath.Join(t.TempDir(), "gone"), head},
	} {
		// guide_unknown・title_unknown は repo に無い番号を allowed に書いた控え、branch_only は担当の branch にだけある番号、
		// no_worktree は worktree が無く確かめられない
		t.Run(c.name, func(t *testing.T) {
			bodies := BuildAttached(lib, c.a, c.head, sc(c.wt))
			if len(bodies) != 1 || bodies[0].Error == "" {
				t.Errorf("番号の残る Artifact を出す: %+v", errs(bodies))
			}
		})
	}
	// 通る場合: 既定の branch にもう出ている架空の番号
	t.Run("known", func(t *testing.T) {
		ok := BuildAttached(lib, &Attached{Guide: guide("例の番号 S-0012 を読む\n"), Allowed: []string{"S-0012"}}, head, sc(wt))
		if len(ok) != 1 || ok[0].Error != "" {
			t.Errorf("repo にもう出ている番号の案内を出さない: %+v", errs(ok))
		}
	})
}

func revParse(t *testing.T, wt string) string {
	t.Helper()
	b, err := exec.Command("git", "-C", wt, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func errs(bodies []Body) []string {
	var out []string
	for _, b := range bodies {
		out = append(out, b.Name+": "+b.Error)
	}
	return out
}

// worktree の .git が消えてフォルダだけが残っていれば、外側の repo に出ている番号でも、出ていないと読む（断る側に倒す）。
func TestInRepoStaysInWorktree(t *testing.T) {
	outer := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitIn(t, outer, "init", "-q", "-b", "main")
	plain := filepath.Join(outer, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{outer, plain} { // git grep は打った所の下だけを見る
		if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("S-0012 の例\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, outer, "add", ".")
	gitIn(t, outer, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "base")
	gitIn(t, outer, "update-ref", "refs/remotes/origin/HEAD", "HEAD")
	if !inRepo(outer)("S-0012") {
		t.Fatal("前提: 外側の repo では出ていると読む入力でない")
	}
	if head, err := gitOut(plain, "rev-parse", "HEAD"); err == nil {
		t.Errorf("外側の repo の HEAD を読んだ: %s", head)
	}
	if inRepo(plain)("S-0012") {
		t.Error("外側の repo に出ている番号を、出ていると読んだ")
	}
	// 分かれ目を引いたあとに .git が消えた順でも、外側の repo を探さない
	// （外側の repo の commit にも、同じ置き場の下に番号のあるファイルを入れておく。無いと、辿っても見つからず何も見ない）
	wt := filepath.Join(outer, "wt")
	if err := os.Mkdir(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "a.md"), []byte("S-0012 の例\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, outer, "add", "wt")
	gitIn(t, outer, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "wt")
	gitIn(t, outer, "update-ref", "refs/remotes/origin/HEAD", "HEAD")
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	gitIn(t, outer, "worktree", "add", "-q", "-b", "w", wt)
	known := inRepo(wt)
	if !known("S-0012") {
		t.Fatal("前提: 正しい worktree では出ていると読む入力でない")
	}
	gitIn(t, outer, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "later")
	if err := os.Remove(filepath.Join(wt, ".git")); err != nil {
		t.Fatal(err)
	}
	if known("S-0012") {
		t.Error("分かれ目を引いたあとに .git が消えた worktree で、外側の repo を探した")
	}
}
