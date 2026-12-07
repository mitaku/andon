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
	f, err := OpenIssueFile(kanban, name)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // 読むだけのファイルで、閉じる誤りに打つ手が無い
	return io.ReadAll(f)
}

// OpenIssueFile は ReadIssueFile と同じ守りで issues/<name>/issue.yaml を開き、読む前のファイルを返す（読む量を自分で
// 限る読み手のため）。返すのは開いたときに通常のファイルだったもので、閉じるのは呼び手。
func OpenIssueFile(kanban, name string) (*os.File, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return nil, &fs.PathError{Op: "read", Path: filepath.Join(kanban, "issues", name), Err: fs.ErrInvalid}
	}
	return openIssueFile(kanban, name)
}

// beforeOpen は親のフォルダを確かめたあと issue.yaml を探す前に、afterOpen は issue.yaml を開いたあと確かめ直す前に呼ぶ
// （検査がここでファイルやフォルダを置き換える）。
var (
	beforeOpen = func(string) {}
	afterOpen  = func(string) {}
)
