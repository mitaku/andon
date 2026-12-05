package ledger

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// kanban のファイルを直に読む command（waiting・digest・measure・trace・retro）が issue.yaml を読む口。
// cmd/kanban の readTask と internal/board と同じに、kanban の外を読まない: issues・issues/<name>・issue.yaml の
// どれかが symlink か、issue.yaml が通常のファイルでなければ、中身を読まずに誤りを返す。

var (
	ErrLink    = errors.New("symbolic link")
	ErrNotFile = errors.New("not a regular file")
)

// ReadIssueFile は kanban（kanban/ のフォルダ）の issues/<name>/issue.yaml を読む。無ければ fs.ErrNotExist を包んだ誤り。
// symlink と通常でないファイルは *fs.PathError（Err は ErrLink か ErrNotFile）で断る。
func ReadIssueFile(kanban, name string) ([]byte, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return nil, &fs.PathError{Op: "read", Path: filepath.Join(kanban, "issues", name), Err: fs.ErrInvalid}
	}
	dirs := []string{filepath.Join(kanban, "issues"), filepath.Join(kanban, "issues", name)}
	file := filepath.Join(dirs[1], "issue.yaml")
	// kanban の CLI は issue.yaml を rename で書くので、確かめてから開くまでの間に別のファイルへ替わることがある。
	// 替わっていたら最初から確かめ直す（symlink に替わっていれば、次の確かめが断る）
	for range 3 {
		b, err := readRegular(dirs, file)
		if !errors.Is(err, errReplaced) {
			return b, err
		}
	}
	return nil, &fs.PathError{Op: "read", Path: file, Err: errReplaced}
}

var errReplaced = errors.New("replaced while reading")

// beforeOpen は確かめたあと開く前に呼ぶ（検査がここでファイルやフォルダを置き換える）。
var beforeOpen = func(string) {}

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

// readRegular は file を、確かめた形のまま開けたときだけ読む。開いたものが Lstat した通常のファイルと同じで、
// 開いたあとも親のフォルダが確かめたときと同じ（symlink に替わっていない）なら読む。替わっていれば errReplaced。
// 途中のフォルダを外への symlink に替えて開かせても、開いたものは kanban の issue.yaml と別のファイルになるので読まない。
func readRegular(dirs []string, file string) ([]byte, error) {
	before, err := noLinks(dirs)
	if err != nil {
		return nil, err
	}
	fi, err := os.Lstat(file)
	switch {
	case err != nil:
		return nil, err
	case fi.Mode()&fs.ModeSymlink != 0:
		return nil, &fs.PathError{Op: "read", Path: file, Err: ErrLink}
	case !fi.Mode().IsRegular():
		return nil, &fs.PathError{Op: "read", Path: file, Err: ErrNotFile}
	}
	beforeOpen(file)
	f, err := os.Open(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, errReplaced // 確かめ直して、symlink に替わっていれば symlink と言う
	}
	defer f.Close() //nolint:errcheck // 読むだけのファイルで、閉じる誤りに打つ手が無い
	if now, err := f.Stat(); err != nil {
		return nil, err
	} else if !os.SameFile(fi, now) || !now.Mode().IsRegular() { // 消えたファイルの inode を別のものが使い回すと SameFile は通る
		return nil, errReplaced
	}
	after, err := noLinks(dirs)
	if err != nil {
		return nil, errReplaced
	}
	for i := range dirs {
		if !os.SameFile(before[i], after[i]) {
			return nil, errReplaced
		}
	}
	return io.ReadAll(f)
}
