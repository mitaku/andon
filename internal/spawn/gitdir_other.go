//go:build !linux

package spawn

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// repo（Linux 以外）は、確かめた git の置き場のパス。git には GIT_DIR で名指す。確かめたあとに置き場の .git を外側の repo への
// symlink に差し替える競合は防がない（Andon のセルは Linux で、gitdir_linux.go が開いたフォルダを渡す）。
type repo struct {
	gitDir string
}

// OpenGitDirContext（Linux 以外）は、名指した置き場を git が repo として読め、GIT_DIR を渡さずに git が見つける置き場と同じかを確かめる。
func OpenGitDirContext(ctx context.Context, dir string) (*GitDir, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	gd := abs
	if _, err := os.Lstat(filepath.Join(abs, ".git")); err == nil {
		gd = filepath.Join(abs, ".git")
	}
	g := &GitDir{path: abs, repo: repo{gitDir: gd}}
	named, err := discover(g.CommandContext(ctx, "rev-parse", "--absolute-git-dir"))
	if err != nil {
		return nil, fmt.Errorf("%s を git の repo として読めない: %v", dir, err)
	}
	c := exec.CommandContext(ctx, "git", "-C", abs, "rev-parse", "--absolute-git-dir")
	c.Env = gitEnv()
	found, err := discover(c)
	if err != nil {
		return nil, fmt.Errorf("%s を git の repo として読めない: %v", dir, err)
	}
	rn, err1 := filepath.EvalSymlinks(named)
	rf, err2 := filepath.EvalSymlinks(found)
	if err1 != nil || err2 != nil || rn != rf {
		return nil, fmt.Errorf("%s は git の repo の根でない（git が見つけた repo は %s）", dir, found)
	}
	return g, nil
}

// CommandContext は、確かめた置き場で git を打つ command（git -C <置き場> args…）を返す。
func (g *GitDir) CommandContext(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, "git", append([]string{"-C", g.path}, args...)...)
	c.Env = append(gitEnv(), "GIT_DIR="+g.gitDir)
	return c
}

// Close は何もしない（開いたものが無い）。
func (g *GitDir) Close() error { return nil }
