package ledger

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// OpenLibraryFile は kanban（kanban/ のフォルダ）の issues/<id>/library/<name> を、kanban の外を開かずに開く。
// issues・issues/<id>・library・<name> のどれかが symlink なら *fs.PathError（Err は ErrLink）、<name> が通常の
// ファイルでなければ ErrNotFile で断る。write が偽なら読むだけで開き、無ければ fs.ErrNotExist を包んだ誤り。
// write が真なら library を無ければ作り、<name> を読み書きと末尾への追記（無ければ作る）で開く。閉じるのは呼び手。
func OpenLibraryFile(kanban, id, name string, write bool) (*os.File, error) {
	for _, s := range []string{id, name} {
		if s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\\\x00") {
			return nil, &fs.PathError{Op: "open", Path: filepath.Join(kanban, "issues", id, "library", name), Err: fs.ErrInvalid}
		}
	}
	return openLibraryFile(kanban, id, name, write)
}

// beforeLibraryOpen は library を確かめたあと <name> を開く前に呼ぶ（検査がここでフォルダを置き換える）。
var beforeLibraryOpen = func(string) {}
