//go:build linux

package ledger

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// openLibraryFile（Linux）は、issues・課題のフォルダ・library を symlink を辿らずに 1 段ずつ前の段の fd から開いて
// 確かめ、確かめた library の fd から <name> を O_NOFOLLOW で開く。パスを解き直さないので、確かめたあとに途中の
// フォルダを外への symlink に替えても、kanban の外には書かない。
func openLibraryFile(kanban, id, name string, write bool) (*os.File, error) {
	issues := filepath.Join(kanban, "issues")
	folder := filepath.Join(issues, id)
	lib := filepath.Join(folder, "library")
	file := filepath.Join(lib, name)
	kfd, err := unix.Open(kanban, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: kanban, Err: err}
	}
	defer unix.Close(kfd) //nolint:errcheck // 辿るだけの fd で、閉じる誤りに打つ手が無い
	ifd, err := pinDir(kfd, "issues", issues)
	if err != nil {
		return nil, err
	}
	defer unix.Close(ifd) //nolint:errcheck // 辿るだけの fd で、閉じる誤りに打つ手が無い
	dfd, err := pinDir(ifd, id, folder)
	if err != nil {
		return nil, err
	}
	defer unix.Close(dfd) //nolint:errcheck // 辿るだけの fd で、閉じる誤りに打つ手が無い
	if write {
		// 在れば（symlink でも）EEXIST で、次の pinDir が symlink を断る
		if err := unix.Mkdirat(dfd, "library", 0o755); err != nil && !errors.Is(err, unix.EEXIST) {
			return nil, &fs.PathError{Op: "mkdir", Path: lib, Err: err}
		}
	}
	lfd, err := pinDir(dfd, "library", lib)
	if err != nil {
		return nil, err
	}
	defer unix.Close(lfd) //nolint:errcheck // 辿るだけの fd で、閉じる誤りに打つ手が無い
	beforeLibraryOpen(file)
	// O_NONBLOCK: FIFO を開いて止まらない（開いたあと通常のファイルでないと断る）
	flags := unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC
	if write {
		flags |= unix.O_RDWR | unix.O_APPEND | unix.O_CREAT
	} else {
		flags |= unix.O_RDONLY
	}
	fd, err := unix.Openat(lfd, name, flags, 0o644)
	if errors.Is(err, unix.ELOOP) {
		return nil, &fs.PathError{Op: "open", Path: file, Err: ErrLink}
	}
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: file, Err: err}
	}
	f := os.NewFile(uintptr(fd), file)
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		f.Close() //nolint:errcheck // 使わずに捨てるファイルで、閉じる誤りに打つ手が無い
		if err != nil {
			return nil, err
		}
		return nil, &fs.PathError{Op: "open", Path: file, Err: ErrNotFile}
	}
	return f, nil
}
