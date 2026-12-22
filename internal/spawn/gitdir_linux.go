//go:build linux

package spawn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// repo（Linux）は、確かめた clone の置き場と git の置き場の fd。git には子の fd 3（git の置き場）と 4（置き場）として渡し、
// GIT_DIR=/proc/self/fd/3 と -C /proc/self/fd/4 で名指す。git は開いたフォルダを指すので、パスの差し替えを辿らない。
type repo struct {
	clone, git *os.File
}

// OpenGitDirContext は、dir を確かめて開いたまま持つ。使い終えたら Close する。確かめの git は ctx の期限で止める。置き場は親のフォルダから O_NOFOLLOW で開く
// （置き場が symlink なら断る）。git が置き場から見つける git の置き場を開き、それが置き場の .git（symlink でないフォルダ）か
// 置き場そのもの（bare）と同じフォルダか、置き場の .git が gitdir: のファイルであることを、開いた fd で確かめる。
func OpenGitDirContext(ctx context.Context, dir string) (*GitDir, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	notRepo := func(err error) error { return fmt.Errorf("%s を git の repo として読めない: %v", dir, err) }
	parent, err := os.Open(filepath.Dir(abs))
	if err != nil {
		return nil, notRepo(err)
	}
	cfd, err := unix.Openat(int(parent.Fd()), filepath.Base(abs), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	parent.Close() //nolint:errcheck // 読むだけで開いたフォルダ
	if err != nil {
		return nil, notRepo(err)
	}
	g := &GitDir{path: abs, repo: repo{clone: os.NewFile(uintptr(cfd), abs)}}
	if err := g.pin(ctx, dir); err != nil {
		g.Close() //nolint:errcheck // 先の失敗を返す
		return nil, err
	}
	return g, nil
}

func (g *GitDir) pin(ctx context.Context, dir string) error {
	c := exec.CommandContext(ctx, "git", "-C", "/proc/self/fd/3", "rev-parse", "--absolute-git-dir")
	c.WaitDelay = time.Second
	c.Env, c.ExtraFiles = gitEnv(), []*os.File{g.clone}
	found, err := discover(c)
	if err != nil {
		return fmt.Errorf("%s を git の repo として読めない: %v", dir, err)
	}
	gfd, err := unix.Open(found, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("%s の git の置き場 %s を開けない: %v", dir, found, err)
	}
	g.git = os.NewFile(uintptr(gfd), found)
	var gst, cst, dot unix.Stat_t
	if err := unix.Fstat(gfd, &gst); err != nil {
		return err
	}
	if err := unix.Fstat(int(g.clone.Fd()), &cst); err != nil {
		return err
	}
	same := func(a, b *unix.Stat_t) bool { return a.Dev == b.Dev && a.Ino == b.Ino }
	err = unix.Fstatat(int(g.clone.Fd()), ".git", &dot, unix.AT_SYMLINK_NOFOLLOW)
	switch {
	case errors.Is(err, unix.ENOENT):
		if !same(&gst, &cst) {
			return fmt.Errorf("%s は git の repo の根でない（git が見つけた repo は %s）", dir, found)
		}
	case err != nil:
		return fmt.Errorf("%s の .git を読めない: %v", dir, err)
	case dot.Mode&unix.S_IFMT == unix.S_IFDIR:
		if !same(&gst, &dot) {
			return fmt.Errorf("%s の .git は git が見つけた repo（%s）と違う", dir, found)
		}
	case dot.Mode&unix.S_IFMT == unix.S_IFREG:
		// gitdir: のファイル（worktree・--separate-git-dir）。git は置き場のこのファイルを読んで found を見つけた
	default:
		return fmt.Errorf("%s の .git がフォルダでも gitdir: のファイルでもない（symlink など）", dir)
	}
	named := g.CommandContext(ctx, "rev-parse", "--git-dir")
	named.WaitDelay = time.Second
	if _, err := discover(named); err != nil {
		return fmt.Errorf("%s を git の repo として読めない: %v", dir, err)
	}
	return nil
}

// CommandContext は、確かめた置き場で git を打つ command（git -C <置き場> args…）を返す。環境は今の環境（受け継いだ GIT_DIR などは外す）。
// Env に足すときは、返った Env に append する。
func (g *GitDir) CommandContext(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, "git", append([]string{"-C", "/proc/self/fd/4"}, args...)...)
	c.Env = append(gitEnv(), "GIT_DIR=/proc/self/fd/3")
	c.ExtraFiles = []*os.File{g.git, g.clone}
	return c
}

// Close は開いたフォルダを閉じる。
func (g *GitDir) Close() error {
	var errs []error
	for _, f := range []*os.File{g.git, g.clone} {
		if f != nil {
			errs = append(errs, f.Close())
		}
	}
	return errors.Join(errs...)
}
