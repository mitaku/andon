package spawn

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// WorktreeCommand は、担当の worktree dir で git を打つ command（git -C <dir> args…）を返す。dir の .git が消えて（空・壊れたも）
// フォルダだけが残っていても、git は上のフォルダを辿らず「repo でない」で落ちる。辿ると、worktree の置き場を囲む repo（セルの repo）を
// worktree のものとして読み、書く。
//
// OpenGitDir の形（開いた fd を GIT_DIR で名指す）にしないのは、worktree で打つ status・diff が clean filter を子に走らせ、fd を閉じる
// filter の中の git が GIT_DIR を開けずに落ちるため。代わりに dir の本当のパスの親を GIT_CEILING_DIRECTORIES に足す。git は打った所
// 自身は見て、親から上は見ない。symlink の dir は辿った先の親で止める（git は辿った先のパスで比べる）。
//
// Linux では dir を開いてから本当のパスを読み、git の打つ所（-C）だけを開いた fd で名指すので、確かめたあとに dir が差し替わっても、
// 開いたフォルダで打つ（worktreegit_linux.go）。git は始めに 1 回移るだけなので、子が fd を閉じても困らない。開いたフォルダは command を
// 捨てたときに閉じる（os.File の後始末）。環境は今の環境（受け継いだ GIT_DIR などは外す）で、Env に足すときは、返った Env に append する。
// dir が読めなければ、打つと誤りを返す command を返す。
func WorktreeCommand(dir string, args ...string) *exec.Cmd {
	at, real, held, err := holdDir(dir)
	c := exec.Command("git", append([]string{"-C", at}, args...)...)
	parent := filepath.Dir(real)
	switch {
	case err != nil:
	case strings.ContainsRune(parent, os.PathListSeparator): // GIT_CEILING_DIRECTORIES の区切りと紛れ、辿るのを止められない
		err = fmt.Errorf("worktree の置き場のパスに %q がある: %s", os.PathListSeparator, dir)
	}
	if err != nil {
		c.Err = err
		return c
	}
	if old := os.Getenv("GIT_CEILING_DIRECTORIES"); old != "" {
		parent += string(os.PathListSeparator) + old
	}
	c.Env = append(gitEnv(), "GIT_CEILING_DIRECTORIES="+parent)
	c.ExtraFiles = held
	return c
}

var errNoWorktree = errors.New("worktree の置き場が空")
