//go:build linux

package ledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 親のフォルダを確かめたあと、外の issue.yaml を持つフォルダへの symlink に差し替え、issue.yaml を開いたあと確かめ直す前に
// 元へ戻す。パスで開き直す読み方では、開いたものも前後のフォルダも確かめに通り、外の中身を返す。
// Linux の読み口は確かめたフォルダの fd から開くので、外は開かない。
func TestReadIssueFileSwapAndRestore(t *testing.T) {
	kanban := filepath.Join(t.TempDir(), "kanban")
	file := filepath.Join(kanban, "issues", "S-0001", "issue.yaml")
	outDir := filepath.Join(t.TempDir(), "outside-dir")
	for p, body := range map[string]string{file: "title: 古い\n", filepath.Join(outDir, "S-0001", "issue.yaml"): "title: 外の中身\n"} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { beforeOpen, afterOpen = func(string) {}, func(string) {} })
	for _, c := range swaps(kanban, file, outDir, filepath.Join(t.TempDir(), "away")) {
		beforeOpen = func(string) {
			c.swap(t)
			beforeOpen = func(string) {}
		}
		afterOpen = func(string) {
			c.undo(t)
			afterOpen = func(string) {}
		}
		b, err := ReadIssueFile(kanban, "S-0001")
		if strings.Contains(string(b), "外の") || err != nil || string(b) != "title: 古い\n" {
			t.Errorf("%s・開いたあとに戻した: %q %v（確かめたフォルダの issue.yaml を読まない）", c.name, b, err)
		}
	}
}
