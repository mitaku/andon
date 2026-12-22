package spawn

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitDirFixture は repo の木 outer と、その中の clone・bare・worktree・repo でないフォルダ・それを指す symlink を作る。
func gitDirFixture(t *testing.T) (outer string, g func(args ...string) string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	d := t.TempDir()
	t.Setenv("HOME", d)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	g = func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	outer = filepath.Join(d, "outer")
	g("init", "-q", "-b", "main", outer)
	g("-C", outer, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "a")
	g("clone", "-q", outer, filepath.Join(outer, "clone"))
	g("clone", "-q", "--bare", outer, filepath.Join(outer, "bare.git"))
	g("-C", filepath.Join(outer, "clone"), "worktree", "add", "-q", "-b", "x", filepath.Join(outer, "wt"))
	for _, err := range []error{os.Mkdir(filepath.Join(outer, "plain"), 0o755), os.Symlink(filepath.Join(outer, "plain"), filepath.Join(outer, "link")),
		os.Symlink(filepath.Join(outer, "clone"), filepath.Join(outer, "clonelink"))} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return outer, g
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// OpenGitDir は、置き場が repo の根なら、ふつうの clone・相対パス・.git が gitfile の worktree・bare の repo を開き、Command は
// その git の置き場で打つ。置き場が repo でない（外側の repo の中のフォルダ・それを指す symlink・無い）か、置き場が symlink か、
// 所有者が違う（git の safe.directory の確かめ）なら、誤りを返す。
func TestOpenGitDir(t *testing.T) {
	outer, g := gitDirFixture(t)
	clone, bare, wt := filepath.Join(outer, "clone"), filepath.Join(outer, "bare.git"), filepath.Join(outer, "wt")
	wtGit := g("-C", wt, "rev-parse", "--absolute-git-dir")
	for _, c := range []struct {
		name, dir, want string
	}{
		{"ふつうの clone", clone, filepath.Join(clone, ".git")},
		{"bare", bare, bare},
		{"gitfile の worktree", wt, wtGit},
		{"repo でないフォルダ", filepath.Join(outer, "plain"), ""},
		{"外側の repo の中を指す symlink", filepath.Join(outer, "link"), ""},
		{"clone を指す symlink", filepath.Join(outer, "clonelink"), ""},
		{"無い置き場", filepath.Join(outer, "none"), ""},
	} {
		gd, err := OpenGitDir(c.dir)
		if c.want == "" {
			if err == nil {
				got, _ := gd.Output("rev-parse", "--absolute-git-dir")
				gd.Close()
				t.Errorf("%s: 開いた（git の置き場 %s）", c.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		got, err := gd.Output("rev-parse", "--absolute-git-dir")
		gd.Close()
		if err != nil || realPath(t, got) != realPath(t, c.want) {
			t.Errorf("%s: git の置き場 %q %v, want %q", c.name, got, err, c.want)
		}
	}
	// 相対パスの変種
	t.Chdir(outer)
	for _, rel := range []string{"clone", "./clone", "clone/", "../outer/clone"} {
		gd, err := OpenGitDir(rel)
		if err != nil {
			t.Errorf("相対パス %s: %v", rel, err)
			continue
		}
		got, err := gd.Output("rev-parse", "--absolute-git-dir")
		gd.Close()
		if err != nil || realPath(t, got) != realPath(t, filepath.Join(clone, ".git")) {
			t.Errorf("相対パス %s: %q %v", rel, got, err)
		}
	}
	// 所有者が違う置き場は、GIT_DIR を渡すと git が確かめを飛ばすので、OpenGitDir が確かめを残す。変種: clone・bare・worktree
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
	for _, dir := range []string{clone, bare, wt} {
		if gd, err := OpenGitDir(dir); err == nil || !strings.Contains(err.Error(), "dubious ownership") {
			if gd != nil {
				gd.Close()
			}
			t.Errorf("所有者の違う置き場 %s を通した: %v", dir, err)
		}
	}
}

// 開いたあとに置き場が外側の repo へ差し替わっても（.git を外側の .git への symlink にする・.git を消す・置き場ごと外側の根への
// symlink にする・gitfile を外側の .git を指す形に書き換える）、Command は開いた置き場の git で打ち、外側の repo を読み書きしない。
func TestGitDirPinsAfterSwap(t *testing.T) {
	for _, swap := range []string{".git を外側の .git への symlink に", ".git を消す", "置き場を外側の根への symlink に", "worktree の gitfile を外側に向ける"} {
		t.Run(swap, func(t *testing.T) {
			outer, g := gitDirFixture(t)
			clone := filepath.Join(outer, "clone")
			dir := clone
			if swap == "worktree の gitfile を外側に向ける" {
				dir = filepath.Join(outer, "wt")
			}
			want := realPath(t, g("-C", dir, "rev-parse", "--absolute-git-dir"))
			gd, err := OpenGitDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer gd.Close()
			var errs []error
			switch swap {
			case ".git を外側の .git への symlink に":
				errs = append(errs, os.Rename(filepath.Join(clone, ".git"), filepath.Join(clone, ".git-moved")), os.Symlink(filepath.Join(outer, ".git"), filepath.Join(clone, ".git")))
				want = filepath.Join(realPath(t, clone), ".git-moved")
			case ".git を消す":
				errs = append(errs, os.Rename(filepath.Join(clone, ".git"), filepath.Join(outer, "away")))
				want = filepath.Join(realPath(t, outer), "away")
			case "置き場を外側の根への symlink に":
				errs = append(errs, os.Rename(clone, clone+"-moved"), os.Symlink(outer, clone))
				want = filepath.Join(realPath(t, outer), "clone-moved", ".git")
			case "worktree の gitfile を外側に向ける":
				errs = append(errs, os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: "+filepath.Join(outer, ".git")+"\n"), 0o644))
			}
			for _, err := range errs {
				if err != nil {
					t.Fatal(err)
				}
			}
			got, err := gd.Output("rev-parse", "--absolute-git-dir")
			if err != nil || got != want {
				t.Errorf("差し替えたあとの git の置き場 %q %v, want %q", got, err, want)
			}
			if top, err := gd.Output("remote", "get-url", "origin"); err != nil || realPath(t, top) != realPath(t, outer) {
				t.Errorf("差し替えたあとの origin %q %v（clone の origin は %s）", top, err, outer)
			}
		})
	}
}

// CheckClone は、commit の無い作りかけの clone と、HEAD が無い branch を指す clone を断る。中身のある clone を消させないよう、
// 消す案内は commit の無い clone に限る。
func TestCheckClone(t *testing.T) {
	outer, g := gitDirFixture(t)
	clone, fresh := filepath.Join(outer, "clone"), filepath.Join(outer, "fresh")
	if err := CheckClone(clone); err != nil {
		t.Errorf("ふつうの clone を断った: %v", err)
	}
	g("init", "-q", fresh)
	g("-C", clone, "symbolic-ref", "HEAD", "refs/heads/gone")
	for _, dir := range []string{fresh, clone} {
		if err := CheckClone(dir); err == nil || !strings.Contains(err.Error(), "branch があるなら消さずに") {
			t.Errorf("%s: %v", dir, err)
		}
	}
}
