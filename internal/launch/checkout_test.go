package launch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 起動の記録は、.git の消えた（空の）worktree の commit を、worktree を囲む外側の repo から読まず、空のまま残す。
func TestCheckoutStaysInWorktree(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	outer := t.TempDir()
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", outer, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	g("init", "-q", "-b", "main")
	g("commit", "-q", "--allow-empty", "-m", "a")
	if err := os.MkdirAll(filepath.Join(outer, "empty", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(outer, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("plain", filepath.Join(outer, "link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"plain", "empty", "link"} {
		if c := checkout(filepath.Join(outer, name)); c.Commit != nil || c.Dirty != nil {
			t.Errorf("%s: 外側の repo を読んだ: %v %v", name, *c.Commit, c.Dirty)
		}
	}
	if c := checkout(outer); c.Commit == nil || *c.Commit != g("rev-parse", "HEAD") || c.Dirty == nil || !*c.Dirty {
		t.Errorf("repo の根の記録 = %+v", c)
	}
}
