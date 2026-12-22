package spawn

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// worktreeFixture は gitDirFixture の outer に origin を足し、worktree の置き場を一時に向ける。返すのは outer と main の commit。
func worktreeFixture(t *testing.T) (outer, tip string, g func(args ...string) string) {
	t.Helper()
	outer, g = gitDirFixture(t)
	g("-C", outer, "remote", "add", "origin", filepath.Join(outer, "bare.git"))
	t.Setenv("ANDON_WORKSPACE", t.TempDir())
	return outer, g("-C", outer, "rev-parse", "main"), g
}

// NewWorktree と NewWorktreeOn は、clone から worktree を切り、worktree の .git は clone の本物のパスを指す（開いたフォルダの
// /proc のパスを書かない）。置き場が repo でなければ、外側の repo に branch も worktree も作らずに誤りを返す。
func TestNewWorktreeStaysInClone(t *testing.T) {
	for _, onto := range []bool{false, true} {
		outer, tip, g := worktreeFixture(t)
		cut := func(dir, id string) (*Worktree, error) {
			if onto {
				return NewWorktreeOn(dir, "s", id, "", Onto{Branch: "main", Commit: tip})
			}
			return NewWorktree(dir, "s", id, "")
		}
		clone := filepath.Join(outer, "clone")
		w, err := cut(clone, "A-1")
		if err != nil {
			t.Fatalf("onto=%v: %v", onto, err)
		}
		if b, _ := os.ReadFile(filepath.Join(w.Path, ".git")); !strings.HasPrefix(string(b), "gitdir: "+filepath.Join(realPath(t, clone), ".git", "worktrees")+"/") {
			t.Errorf("onto=%v: worktree の .git が clone を指さない: %q", onto, b)
		}
		if got := g("-C", w.Path, "rev-parse", "HEAD"); got != tip {
			t.Errorf("onto=%v: worktree の HEAD %s, want %s", onto, got, tip)
		}
		w.Remove()
		if left := g("-C", clone, "branch", "--list", "s/*"); left != "" {
			t.Errorf("onto=%v: Remove のあとに branch が残った: %s", onto, left)
		}
		if _, err := os.Stat(w.Path); err == nil {
			t.Errorf("onto=%v: Remove のあとに worktree が残った", onto)
		}
		if _, err := cut(filepath.Join(outer, "plain"), "A-2"); err == nil {
			t.Errorf("onto=%v: repo でない置き場で worktree を切った", onto)
		}
		if made := g("-C", outer, "branch", "--list", "s/*"); made != "" {
			t.Errorf("onto=%v: 外側の repo に branch を作った: %s", onto, made)
		}
	}
}

// 切っている途中（最初の ls-remote の直前）に clone の .git が無くなっても、外側の repo に branch を作らない。
func TestNewWorktreePinsClone(t *testing.T) {
	outer, _, g := worktreeFixture(t)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	clone, bin := filepath.Join(outer, "clone"), t.TempDir()
	fake := "#!/bin/bash\nfor a in \"$@\"; do [ \"$a\" = ls-remote ] && [ -d " + clone + "/.git ] && mv " + clone + "/.git " + clone + "/moved; done\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+path)
	NewWorktree(clone, "s", "A-1", "")
	t.Setenv("PATH", path)
	if _, err := os.Stat(filepath.Join(clone, "moved")); err != nil {
		t.Fatalf("検査の前提: .git が差し替わっていない: %v", err)
	}
	if made := g("-C", outer, "branch", "--list", "s/*"); made != "" {
		t.Errorf("外側の repo に branch を作った: %s", made)
	}
}

// Remove は、置き場が repo でなくなっていれば、外側の repo の同じ名前の branch を消さない。
func TestRemoveSkipsOuterRepo(t *testing.T) {
	outer, _, g := worktreeFixture(t)
	g("-C", outer, "branch", "s/A-1")
	(&Worktree{RepoDir: filepath.Join(outer, "plain"), Path: filepath.Join(outer, "none"), Branch: "s/A-1"}).Remove()
	if g("-C", outer, "branch", "--list", "s/A-1") == "" {
		t.Error("外側の repo の branch を消した")
	}
}
