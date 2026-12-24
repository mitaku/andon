package triage

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// leftover は、消えた worktree の印が clone に残っていれば片付け残しと読む。clone の置き場が repo でない（外側の repo の中のフォルダ・
// それを指す symlink）ときは、外側の repo の worktree の一覧を課題のものと読まない。
func TestLeftoverStaysInClone(t *testing.T) {
	for shape, want := range map[string]bool{"clone": true, "clone を指す symlink": true, "repo でないフォルダ": false, "symlink": false} {
		t.Run(shape, func(t *testing.T) {
			d, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			outer, wt := filepath.Join(d, "outer"), filepath.Join(d, "wt")
			t.Setenv("GHQ_ROOT", outer)
			repo := filepath.Join(outer, "github.com", "example", "app")
			g := func(args ...string) {
				t.Helper()
				if out, err := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
			}
			g("init", "-q", outer)
			g("-C", outer, "commit", "-q", "--allow-empty", "-m", "a")
			if err := os.MkdirAll(filepath.Dir(repo), 0o755); err != nil {
				t.Fatal(err)
			}
			from := outer
			switch shape {
			case "clone":
				g("clone", "-q", outer, repo)
				from = repo
			case "clone を指す symlink":
				from = filepath.Join(d, "real")
				g("clone", "-q", outer, from)
				if err := os.Symlink(from, repo); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				plain := filepath.Join(outer, "plain")
				if err := os.Mkdir(plain, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(plain, repo); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.Mkdir(repo, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			g("-C", from, "worktree", "add", "-q", "--detach", wt)
			if err := os.RemoveAll(wt); err != nil {
				t.Fatal(err)
			}
			if got := (&ledger{}).leftover(ledgerIssue{ID: "T-0001", Repo: "github.com/example/app", Worktree: wt}, nil); got != want {
				t.Errorf("leftover = %v, want %v", got, want)
			}
		})
	}
}
