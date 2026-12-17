package spawn

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// RepoGitDir は clone の置き場の git を名指す GIT_DIR を返す。置き場が repo の根なら、ふつうの clone・相対パス・.git が gitfile の
// worktree・bare の repo で返す。置き場が repo でない（外側の repo の中のフォルダ・外側の repo の中を指す symlink）か、持ち主が
// 違う（git の safe.directory の確かめ）なら、誤りを返す。
func TestRepoGitDir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	d := t.TempDir()
	t.Setenv("HOME", d)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	g := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	outer := filepath.Join(d, "outer")
	g("init", "-q", "-b", "main", outer)
	g("-C", outer, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "a")
	clone, bare, wt, plain, link := filepath.Join(outer, "clone"), filepath.Join(outer, "bare.git"), filepath.Join(outer, "wt"),
		filepath.Join(outer, "plain"), filepath.Join(outer, "link")
	g("clone", "-q", outer, clone)
	g("clone", "-q", "--bare", outer, bare)
	g("-C", clone, "worktree", "add", "-q", "-b", "x", wt)
	for _, err := range []error{os.Mkdir(plain, 0o755), os.Symlink(plain, link)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, dir, want string
	}{
		{"ふつうの clone", clone, "GIT_DIR=" + filepath.Join(clone, ".git")},
		{"bare", bare, "GIT_DIR=" + bare},
		{"gitfile の worktree", wt, "GIT_DIR=" + filepath.Join(wt, ".git")},
		{"repo でないフォルダ", plain, ""},
		{"外側の repo の中を指す symlink", link, ""},
		{"無い置き場", filepath.Join(outer, "none"), ""},
	} {
		got, err := RepoGitDir(c.dir)
		if c.want == "" && err == nil {
			t.Errorf("%s: 外側の repo を辿った: %q", c.name, got)
		} else if c.want != "" && (err != nil || got != c.want) {
			t.Errorf("%s: got %q %v, want %q", c.name, got, err, c.want)
		}
	}
	// 相対パスでも、-C で移ったあとの GIT_DIR が置き場を指す
	t.Chdir(outer)
	for _, rel := range []string{"./clone", "clone/", "../outer/clone"} { // 相対パスの変種
		if got, err := RepoGitDir(rel); err != nil || got != "GIT_DIR="+filepath.Join(clone, ".git") {
			t.Errorf("相対パス %s: got %q %v", rel, got, err)
		}
	}
	if got, err := RepoGitDir("clone"); err != nil || got != "GIT_DIR="+filepath.Join(clone, ".git") {
		t.Errorf("相対パス: got %q %v", got, err)
	} else if out, err := exec.Command("git", "-C", "clone", "rev-parse", "--absolute-git-dir").Output(); err != nil {
		t.Errorf("相対パスの置き場を git が読めない: %v", err)
	} else {
		c := exec.Command("git", "-C", "clone", "rev-parse", "--absolute-git-dir")
		c.Env = append(os.Environ(), got)
		named, err := c.Output()
		if err != nil || string(named) != string(out) {
			t.Errorf("返した GIT_DIR で -C の置き場を読めない: %q %v（want %q）", named, err, out)
		}
	}
	// 持ち主が違う置き場は、GIT_DIR を渡すと git が確かめを飛ばすので、RepoGitDir が確かめを残す
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
	for _, dir := range []string{clone, bare, wt} { // 持ち主の違いの変種: ふつうの clone・bare・gitfile の worktree
		if got, err := RepoGitDir(dir); err == nil || !strings.Contains(err.Error(), "dubious ownership") {
			t.Errorf("持ち主の違う置き場 %s を通した: %q %v", dir, got, err)
		}
	}
}
