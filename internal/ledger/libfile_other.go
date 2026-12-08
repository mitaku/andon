//go:build !linux

package ledger

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// openLibraryFile（Linux 以外）は、パスの各段を Lstat で確かめてから開く。確かめてから開くまでの間にフォルダを外へ
// 替える競合は防がない（openIssueFile と同じ。Andon のセルは Linux で、libfile_linux.go が確かめた fd から開く）。
func openLibraryFile(kanban, id, name string, write bool) (*os.File, error) {
	lib := filepath.Join(kanban, "issues", id, "library")
	file := filepath.Join(lib, name)
	if _, err := noLinks([]string{filepath.Join(kanban, "issues"), filepath.Join(kanban, "issues", id)}); err != nil {
		return nil, err
	}
	if write {
		if err := os.Mkdir(lib, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	if _, err := noLinks([]string{lib}); err != nil {
		return nil, err
	}
	beforeLibraryOpen(file)
	fi, err := os.Lstat(file)
	switch {
	case err == nil && fi.Mode()&fs.ModeSymlink != 0:
		return nil, &fs.PathError{Op: "open", Path: file, Err: ErrLink}
	case err == nil && !fi.Mode().IsRegular():
		return nil, &fs.PathError{Op: "open", Path: file, Err: ErrNotFile}
	case err != nil && !(write && errors.Is(err, fs.ErrNotExist)):
		return nil, err
	}
	if write {
		return os.OpenFile(file, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o644)
	}
	return os.Open(file)
}
