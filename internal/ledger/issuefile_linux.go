//go:build linux

package ledger

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// openIssueFile（Linux）は、issues と課題のフォルダを symlink を辿らずに O_PATH で開いて symlink でないことをその fd で
// 確かめ、確かめたフォルダの fd から issue.yaml を O_NOFOLLOW で開く。パスを解き直さないので、確かめたあとに途中の
// フォルダを外への symlink に替えても（戻しても）、kanban の外は開かない。O_PATH は読みの権限の無い（実行の権限
// だけの）フォルダも通る。kanban の CLI が rename で issue.yaml を替えても、開いたときの古いか新しい中身を読む。
func openIssueFile(kanban, name string) (*os.File, error) {
	issues := filepath.Join(kanban, "issues")
	folder := filepath.Join(issues, name)
	file := filepath.Join(folder, "issue.yaml")
	kfd, err := unix.Open(kanban, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: kanban, Err: err}
	}
	defer unix.Close(kfd) //nolint:errcheck // 読むだけの fd で、閉じる誤りに打つ手が無い
	ifd, err := pinDir(kfd, "issues", issues)
	if err != nil {
		return nil, err
	}
	defer unix.Close(ifd) //nolint:errcheck // 読むだけの fd で、閉じる誤りに打つ手が無い
	dfd, err := pinDir(ifd, name, folder)
	if err != nil {
		return nil, err
	}
	defer unix.Close(dfd) //nolint:errcheck // 読むだけの fd で、閉じる誤りに打つ手が無い
	beforeOpen(file)
	// O_NONBLOCK: FIFO を開いて止まらない（開いたあと通常のファイルでないと断る）
	fd, err := unix.Openat(dfd, "issue.yaml", unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ELOOP) {
		return nil, &fs.PathError{Op: "read", Path: file, Err: ErrLink}
	}
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: file, Err: err}
	}
	f := os.NewFile(uintptr(fd), file)
	afterOpen(file)
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		f.Close() //nolint:errcheck // 読まずに捨てるファイルで、閉じる誤りに打つ手が無い
		if err != nil {
			return nil, err
		}
		return nil, &fs.PathError{Op: "read", Path: file, Err: ErrNotFile}
	}
	return f, nil
}

// pinDir は at の下の base を symlink を辿らずに O_PATH で開き、フォルダならその fd を返す。symlink なら ErrLink。
func pinDir(at int, base, path string) (int, error) {
	fd, err := unix.Openat(at, base, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		unix.Close(fd) //nolint:errcheck // 捨てる fd で、閉じる誤りに打つ手が無い
		return -1, &fs.PathError{Op: "stat", Path: path, Err: err}
	}
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		return fd, nil
	case unix.S_IFLNK:
		unix.Close(fd) //nolint:errcheck // 捨てる fd で、閉じる誤りに打つ手が無い
		return -1, &fs.PathError{Op: "read", Path: path, Err: ErrLink}
	default:
		unix.Close(fd) //nolint:errcheck // 捨てる fd で、閉じる誤りに打つ手が無い
		return -1, &fs.PathError{Op: "open", Path: path, Err: unix.ENOTDIR}
	}
}
