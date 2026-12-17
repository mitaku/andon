package gate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// clone の置き場が repo でなく、外側（GHQ_ROOT を囲む所）が repo の木のとき、runChecks と StackedDiff は外側の repo に
// PR の head を fetch せず、一時の worktree も作らず、誤りを返す。置き場が外側の repo の中の、repo でないフォルダを指す symlink の形も見る。
func TestGitSkipsOuterRepo(t *testing.T) {
	for _, shape := range []string{"repo でないフォルダ", "外側の repo の中を指す symlink"} {
		t.Run("runChecks/"+shape, func(t *testing.T) {
			outer, head := outerRepo(t, shape)
			if checks, err := runChecks("github.com/example/app", head, []string{"true"}); err == nil {
				t.Errorf("repo でない clone で検査を回した: %+v", checks)
			}
			outerUntouched(t, outer, head)
		})
		t.Run("StackedDiff/"+shape, func(t *testing.T) {
			outer, head := outerRepo(t, shape)
			if files, _, err := StackedDiff("github.com/example/app", head, head); err == nil {
				t.Errorf("repo でない clone で差分を数えた: %+v", files)
			}
			outerUntouched(t, outer, head)
		})
	}
}

// outerRepo は origin（bare）と、repo の木 outer を作り、GHQ_ROOT を outer の中に置く。clone の置き場は shape の形にする。
// https://github.com/example/app は一時の git の設定の insteadOf で origin へ向ける。返すのは outer と、origin にだけある commit。
func outerRepo(t *testing.T, shape string) (outer, head string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	origin, outer := filepath.Join(dir, "origin.git"), filepath.Join(dir, "outer")
	cfg := filepath.Join(dir, "gitconfig")
	os.WriteFile(cfg, []byte("[url \"file://"+origin+"\"]\n\tinsteadOf = https://github.com/example/app\n[user]\n\tname = t\n\temail = t@example.com\n"), 0o644)
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	g("init", "-q", "--bare", "-b", "main", origin)
	seed := filepath.Join(dir, "seed")
	g("init", "-q", "-b", "main", seed)
	g("-C", seed, "commit", "-q", "--allow-empty", "-m", "head")
	head = g("-C", seed, "rev-parse", "HEAD")
	g("-C", seed, "push", "-q", origin, "HEAD:main")
	g("init", "-q", "-b", "main", outer)
	g("-C", outer, "remote", "add", "origin", origin)
	g("-C", outer, "commit", "-q", "--allow-empty", "-m", "outer")
	ghq := filepath.Join(outer, "ghq")
	t.Setenv("GHQ_ROOT", ghq)
	clone := filepath.Join(ghq, "github.com", "example", "app")
	if err := os.MkdirAll(filepath.Dir(clone), 0o755); err != nil {
		t.Fatal(err)
	}
	switch shape {
	case "repo でないフォルダ":
		if err := os.Mkdir(clone, 0o755); err != nil {
			t.Fatal(err)
		}
	case "外側の repo の中を指す symlink":
		plain := filepath.Join(outer, "plain")
		if err := os.Mkdir(plain, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(plain, clone); err != nil {
			t.Fatal(err)
		}
	}
	return outer, head
}

// outerUntouched は、外側の repo に head の object が無く、worktree が増えていないことを確かめる。
func outerUntouched(t *testing.T, outer, head string) {
	t.Helper()
	if err := exec.Command("git", "-C", outer, "cat-file", "-e", head+"^{commit}").Run(); err == nil {
		t.Errorf("外側の repo に PR の head %s を fetch した", head)
	}
	out, err := exec.Command("git", "-C", outer, "worktree", "list", "--porcelain").Output()
	if err != nil {
		t.Fatalf("外側の repo の worktree が読めない: %v", err)
	}
	if n := strings.Count(string(out), "worktree "); n != 1 {
		t.Errorf("外側の repo に worktree を作った（%d 個）:\n%s", n, out)
	}
}
