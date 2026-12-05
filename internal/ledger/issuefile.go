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
	issues := filepath.Join(kanban, "issues")
	folder := filepath.Join(issues, name)
	file := filepath.Join(folder, "issue.yaml")
	for _, p := range []string{issues, folder} {
		fi, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return nil, &fs.PathError{Op: "read", Path: p, Err: ErrLink}
		}
	}
	// kanban の CLI は issue.yaml を rename で書くので、Lstat と Open の間に別のファイルへ替わることがある。
	// 替わっていたら Lstat から読み直す（symlink に替わっていれば次の Lstat が断る）
	for range 3 {
		b, err := readRegular(file)
		if !errors.Is(err, errReplaced) {
			return b, err
		}
	}
	return nil, &fs.PathError{Op: "read", Path: file, Err: errReplaced}
}

var errReplaced = errors.New("replaced while reading")

// beforeOpen は Lstat と Open の間に呼ぶ（検査がここでファイルを置き換える）。
var beforeOpen = func(string) {}

func readRegular(file string) ([]byte, error) {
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
		return nil, err
	}
	defer f.Close() //nolint:errcheck // 読むだけのファイルで、閉じる誤りに打つ手が無い
	if now, err := f.Stat(); err != nil {
		return nil, err
	} else if !os.SameFile(fi, now) || !now.Mode().IsRegular() { // 消えたファイルの inode を別のものが使い回すと SameFile は通る
		return nil, errReplaced
	}
	return io.ReadAll(f)
}
