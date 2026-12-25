package spawn

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// WorktreeCommand は、worktree の .git が消えた（空のフォルダになった・symlink の先が repo でない）とき、worktree を囲む外側の repo を
// 読まずに落ちる。正しい worktree・repo の根・それを指す symlink・相対パスでは、その repo で打つ。
func TestWorktreeCommandStaysInWorktree(t *testing.T) {
	outer, g := gitDirFixture(t)
	wt := filepath.Join(outer, "wt") // clone の worktree。外側の repo の木の中に在る
	g("-C", wt, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "mine")
	mine, base := g("-C", wt, "rev-parse", "HEAD"), g("-C", outer, "rev-parse", "HEAD")
	if err := os.Symlink(wt, filepath.Join(outer, "wtlink")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"empty/.git", "clone/sub"} { // repo の根でないフォルダも断る（OpenGitDir と同じ）
		if err := os.MkdirAll(filepath.Join(outer, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(outer)
	head := func(dir string) (string, error) {
		out, err := WorktreeCommand(dir, "rev-parse", "HEAD").Output()
		return strings.TrimSpace(string(out)), err
	}
	check := func(dirs map[string]string) {
		t.Helper()
		for dir, want := range dirs {
			if got, err := head(dir); got != want || (err == nil) != (want != "") {
				t.Errorf("%q: HEAD = %q %v, want %q", dir, got, err, want)
			}
		}
	}
	for _, dir := range []string{"plain", "link", "empty"} {
		if g("-C", dir, "rev-parse", "HEAD") != base {
			t.Fatalf("前提: %s から外側の repo に届かない", dir)
		}
	}
	good := map[string]string{wt: mine, "wt": mine, "wt/": mine, "wtlink": mine, outer: base,
		"clone/sub": "", "plain": "", "link": "", "empty": "", filepath.Join(outer, "plain"): "", "none": "", "": ""}
	check(good)
	// 受け継いだ GIT_CEILING_DIRECTORIES は残し、GIT_DIR は外す
	t.Setenv("GIT_CEILING_DIRECTORIES", "/nowhere")
	t.Setenv("GIT_DIR", filepath.Join(outer, ".git"))
	check(good)
	if env := strings.Join(WorktreeCommand(wt).Env, "\n"); !strings.Contains(env, "GIT_CEILING_DIRECTORIES="+realPath(t, outer)+":/nowhere") {
		t.Errorf("受け継いだ GIT_CEILING_DIRECTORIES を落とした:\n%s", env)
	}
	os.Unsetenv("GIT_DIR")
	if err := os.Remove(filepath.Join(wt, ".git")); err != nil {
		t.Fatal(err)
	}
	check(map[string]string{wt: "", "wtlink": ""})
}

// 継いだ fd を閉じて git を子に打つ clean filter の在る worktree でも、status と diff を読める（fd を GIT_DIR で名指すと落ちる）。
func TestWorktreeCommandWithFilter(t *testing.T) {
	outer, g := gitDirFixture(t)
	wt, ran := filepath.Join(outer, "wt"), filepath.Join(t.TempDir(), "ran")
	g("-C", wt, "config", "filter.f.clean", "exec 3<&- 4<&-; touch '"+ran+"'; test \"$(git config --get core.bare)\" = false && cat")
	g("-C", wt, "config", "filter.f.required", "true")
	for name, body := range map[string]string{".gitattributes": "a.txt filter=f\n", "a.txt": "a\n"} {
		if err := os.WriteFile(filepath.Join(wt, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g("-C", wt, "add", "-A")
	g("-C", wt, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "filter")
	if err := os.WriteFile(filepath.Join(wt, "a.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"status", "--porcelain"}, {"diff", "--name-only", "HEAD"}} {
		if err := os.Remove(ran); err != nil {
			t.Fatal(err)
		}
		if out, err := WorktreeCommand(wt, args...).Output(); err != nil || !strings.Contains(string(out), "a.txt") {
			t.Errorf("git %v = %q %v", args, out, err)
		}
		if _, err := os.Stat(ran); err != nil {
			t.Errorf("git %v: filter が走っていない（検査が何も見ていない）", args)
		}
	}
}

// 親のパスに GIT_CEILING_DIRECTORIES の区切りがあると、辿るのを止められないので、打たずに断る。
func TestWorktreeCommandRefusesListSeparator(t *testing.T) {
	outer, g := gitDirFixture(t)
	dir := filepath.Join(outer, "a"+string(os.PathListSeparator)+"b", "wt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	g("-C", dir, "rev-parse", "HEAD") // 前提: 外側の repo に届く
	if out, err := WorktreeCommand(dir, "rev-parse", "HEAD").Output(); err == nil {
		t.Errorf("外側の repo を読んだ: %s", out)
	}
}

// command を組んだあとに worktree の名前が差し替わっても、開いたフォルダで打ち、外側の repo を読まない。変種: 外側の repo の中の
// repo でないフォルダ・外側の repo の根への symlink、別のフォルダとの入れ替え、差し替えて打ったあとに元へ戻す順。
func TestWorktreeCommandHoldsFolder(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("開いたフォルダを渡すのは Linux だけ")
	}
	for _, to := range []string{"plain", ".", "入れ替え"} {
		outer, g := gitDirFixture(t)
		wt, moved := filepath.Join(t.TempDir(), "wt"), filepath.Join(outer, "..", "moved")
		g("-C", filepath.Join(outer, "clone"), "worktree", "add", "-q", "-b", "y", wt)
		g("-C", wt, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "mine")
		mine := g("-C", wt, "rev-parse", "HEAD")
		before := WorktreeCommand(wt, "rev-parse", "HEAD")
		gone := WorktreeCommand(filepath.Join(outer, "plain"), "rev-parse", "HEAD")
		err := os.Rename(wt, moved)
		if err == nil && to == "入れ替え" {
			err = os.Rename(filepath.Join(outer, "plain"), wt)
		} else if err == nil {
			err = os.Symlink(filepath.Join(outer, to), wt)
		}
		if err != nil {
			t.Fatal(err)
		}
		if out, err := before.Output(); err != nil || strings.TrimSpace(string(out)) != mine {
			t.Errorf("%s: 開いた worktree で打っていない: %q %v", to, out, err)
		}
		if to != "入れ替え" {
			if out, err := gone.Output(); err == nil {
				t.Errorf("%s: repo でないフォルダで外側の repo を読んだ: %s", to, out)
			}
		}
	}
}

// symlink のあとの「..」は、git と同じに、辿った先の親と読む（字面で消すと、止める所がずれて外側の repo を読む）。
func TestWorktreeCommandDotDot(t *testing.T) {
	outer, _ := gitDirFixture(t)
	d := filepath.Dir(outer)
	for _, dir := range []string{filepath.Join(d, "gone"), filepath.Join(outer, "x", "gone"), filepath.Join(outer, "x", "real")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(outer, "x", "real"), filepath.Join(d, "l")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(d)
	for _, dir := range []string{d + "/l/../gone", "l/../gone", "./l/../gone/."} {
		if out, err := WorktreeCommand(dir, "rev-parse", "HEAD").Output(); err == nil {
			t.Errorf("%s: 外側の repo を読んだ: %s", dir, out)
		}
	}
}

// git が子に走らせる command（hook・filter）の中の git は、worktree でも、ほかの repo の根でも打てる。
func TestWorktreeCommandChildGit(t *testing.T) {
	outer, g := gitDirFixture(t)
	wt := filepath.Join(outer, "wt")
	for _, dir := range []string{wt, outer, filepath.Join(outer, "clone")} {
		out, err := WorktreeCommand(wt, "-c", "alias.x=!git -C '"+dir+"' rev-parse HEAD", "x").Output()
		if err != nil || strings.TrimSpace(string(out)) != g("-C", dir, "rev-parse", "HEAD") {
			t.Errorf("%s: %q %v", dir, out, err)
		}
	}
}
