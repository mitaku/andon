//go:build !linux

package ledger

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// openIssueFile（Linux 以外）は、パスで開いて、開く前と後に親のフォルダと issue.yaml を確かめる。確かめる間にフォルダを
// 外へ替えて戻す競合は防がない（Andon のセルは Linux で、issuefile_linux.go が開く対象を確かめた親に固定する）。
func openIssueFile(kanban, name string) (*os.File, error) {
	dirs := []string{filepath.Join(kanban, "issues"), filepath.Join(kanban, "issues", name)}
	file := filepath.Join(dirs[1], "issue.yaml")
	// kanban の CLI は issue.yaml を rename で書くので、確かめてから開くまでの間に別のファイルへ替わることがある。
	// 替わっていたら最初から確かめ直す（symlink に替わっていれば、次の確かめが断る）
	for range 3 {
		f, err := openRegular(dirs, file)
		if !errors.Is(err, errReplaced) {
			return f, err
		}
	}
	return nil, &fs.PathError{Op: "read", Path: file, Err: errReplaced}
}

var errReplaced = errors.New("replaced while reading")

// noLinks は dirs のどれも symlink でないことを確かめ、それぞれの Lstat を返す。
func noLinks(dirs []string) ([]fs.FileInfo, error) {
	out := make([]fs.FileInfo, len(dirs))
	for i, p := range dirs {
		fi, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return nil, &fs.PathError{Op: "read", Path: p, Err: ErrLink}
		}
		out[i] = fi
	}
	return out, nil
}

// openRegular は file を、確かめた形のまま開けたときだけ返す。開いたものが Lstat した通常のファイルと同じで、
// 開いたあとも親のフォルダが確かめたときと同じ（symlink に替わっていない）なら読む。替わっていれば errReplaced。
// 途中のフォルダを外への symlink に替えて開かせても、開いたものは kanban の issue.yaml と別のファイルになるので読まない。
func openRegular(dirs []string, file string) (*os.File, error) {
	before, err := noLinks(dirs)
	if err != nil {
		return nil, err
	}
	beforeOpen(file)
	fi, err := os.Lstat(file)
	switch {
	case err != nil:
		return nil, err
	case fi.Mode()&fs.ModeSymlink != 0:
		return nil, &fs.PathError{Op: "read", Path: file, Err: ErrLink}
	case !fi.Mode().IsRegular():
		return nil, &fs.PathError{Op: "read", Path: file, Err: ErrNotFile}
	}
	f, err := os.Open(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, errReplaced // 確かめ直して、symlink に替わっていれば symlink と言う
	}
	afterOpen(file)
	if err := sameAsChecked(f, fi, dirs, before); err != nil {
		f.Close() //nolint:errcheck // 読まずに捨てるファイルで、閉じる誤りに打つ手が無い
		return nil, err
	}
	return f, nil
}

func sameAsChecked(f *os.File, fi fs.FileInfo, dirs []string, before []fs.FileInfo) error {
	if now, err := f.Stat(); err != nil {
		return err
	} else if !os.SameFile(fi, now) || !now.Mode().IsRegular() { // 消えたファイルの inode を別のものが使い回すと SameFile は通る
		return errReplaced
	}
	after, err := noLinks(dirs)
	if err != nil {
		return errReplaced
	}
	for i := range dirs {
		if !os.SameFile(before[i], after[i]) {
			return errReplaced
		}
	}
	return nil
}
