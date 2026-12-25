package spawn

import (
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
// 自身は見て、親から上は見ない。symlink の dir は辿った先の親で止める（git は辿った先のパスで比べる）。環境は今の環境（受け継いだ
// GIT_DIR などは外す）で、Env に足すときは、返った Env に append する。dir が読めなければ、打つと誤りを返す command を返す。
func WorktreeCommand(dir string, args ...string) *exec.Cmd {
	c := exec.Command("git", append([]string{"-C", dir}, args...)...)
	parent, err := realParent(dir)
	if err != nil {
		c.Err = err
		return c
	}
	if old := os.Getenv("GIT_CEILING_DIRECTORIES"); old != "" {
		parent += string(os.PathListSeparator) + old
	}
	c.Env = append(gitEnv(), "GIT_CEILING_DIRECTORIES="+parent)
	return c
}

// realParent は dir の本当のパス（symlink を辿った絶対パス）の親。
func realParent(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("worktree の置き場が空")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(real)
	if strings.ContainsRune(parent, os.PathListSeparator) { // GIT_CEILING_DIRECTORIES の区切りと紛れ、辿るのを止められない
		return "", fmt.Errorf("worktree の置き場のパスに %q がある: %s", os.PathListSeparator, dir)
	}
	return parent, nil
}
