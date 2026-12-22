package dispatcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// addReviewerWorktree は、clone から PR の head の detached worktree を切る。clone の置き場が repo でない（外側の repo の中のフォルダ・
// それを指す symlink）か、確かめたあと git の fetch・worktree の直前に .git が無くなるか外側の .git への symlink に替わっても、
// 外側の repo に head を取らず、worktree も作らない。
func TestAddReviewerWorktreeStaysInClone(t *testing.T) {
	for _, shape := range []string{"clone", "repo でないフォルダ", "symlink", "fetch の前に消す", "worktree の前に消す", "fetch の前に差し替える", "worktree の前に差し替える"} {
		t.Run(shape, func(t *testing.T) {
			d := t.TempDir()
			t.Setenv("ANDON_WORKSPACE", filepath.Join(d, "ws"))
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			real, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			g := func(args ...string) string {
				t.Helper()
				out, err := exec.Command(real, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
				return strings.TrimSpace(string(out))
			}
			origin, outer := filepath.Join(d, "origin"), filepath.Join(d, "outer")
			g("init", "-q", "-b", "main", origin)
			g("-C", origin, "commit", "-q", "--allow-empty", "-m", "a")
			g("clone", "-q", origin, outer)
			clone, dir := filepath.Join(outer, "clone"), filepath.Join(outer, "clone")
			g("clone", "-q", origin, clone)
			g("-C", origin, "commit", "-q", "--allow-empty", "-m", "head")
			head := g("-C", origin, "rev-parse", "HEAD")
			plain := filepath.Join(outer, "plain")
			if err := os.Mkdir(plain, 0o755); err != nil {
				t.Fatal(err)
			}
			switch at, how, swap := strings.Cut(shape, " の前に"); {
			case shape == "repo でないフォルダ":
				dir = plain
			case shape == "symlink":
				dir = filepath.Join(outer, "link")
				if err := os.Symlink(plain, dir); err != nil {
					t.Fatal(err)
				}
			case swap:
				if at == "worktree" { // 外側の repo も head を持つ（辿ると worktree add が通ってしまう形にする）
					g("-C", outer, "fetch", "-q", origin, head)
				}
				link := ""
				if how == "差し替える" {
					link = " && ln -s '" + outer + "/.git' '" + clone + "/.git'"
				}
				bin := filepath.Join(d, "bin")
				fake := "#!/bin/sh\nfor a in \"$@\"; do\n  if [ \"$a\" = " + at + " ] && [ ! -e '" + d + "/moved' ]; then mv '" + clone + "/.git' '" + d + "/moved'" + link + "; fi\ndone\nexec " + real + " \"$@\"\n"
				if err := os.Mkdir(bin, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			wt := filepath.Join(d, "ws", ".worktrees", "clone", "demo-D-1-r1")
			err = addReviewerWorktree(dir, origin, wt, head)
			if shape == "clone" {
				if err != nil {
					t.Fatal(err)
				}
				if got := g("-C", wt, "rev-parse", "HEAD"); got != head {
					t.Errorf("worktree の HEAD %s, want %s", got, head)
				}
			}
			if (shape == "repo でないフォルダ" || shape == "symlink") && err == nil {
				t.Error("repo でない置き場で worktree を切った")
			}
			if out := g("-C", outer, "worktree", "list", "--porcelain"); strings.Count(out, "worktree ") != 1 {
				t.Errorf("外側の repo に worktree を作った:\n%s", out)
			}
			if !strings.HasPrefix(shape, "worktree") && exec.Command(real, "-C", outer, "cat-file", "-e", head).Run() == nil {
				t.Error("外側の repo に head を取った")
			}
			if _, err := os.Stat(filepath.Join(d, "moved")); strings.Contains(shape, "の前に") && err != nil {
				t.Error("差し替えが起きていない（検査が何も見ていない）")
			}
		})
	}
}
