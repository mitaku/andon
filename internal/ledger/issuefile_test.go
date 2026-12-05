package ledger

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadIssueFile(t *testing.T) {
	kanban := filepath.Join(t.TempDir(), "kanban")
	outside := filepath.Join(t.TempDir(), "outside.yaml")
	put := func(p, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, p string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
	}
	put(outside, "title: 外の中身\n")
	put(filepath.Join(kanban, "issues", "S-0001", "issue.yaml"), "title: ふつう\n")
	link(outside, filepath.Join(kanban, "issues", "S-0002", "issue.yaml"))
	link(filepath.Join(t.TempDir(), "none.yaml"), filepath.Join(kanban, "issues", "S-0003", "issue.yaml"))
	link(filepath.Dir(outside), filepath.Join(kanban, "issues", "S-0004"))
	put(filepath.Join(filepath.Dir(outside), "issue.yaml"), "title: 外のフォルダの中身\n")
	if err := os.MkdirAll(filepath.Join(kanban, "issues", "S-0005", "issue.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(kanban, "issues", "S-0006"), 0o755); err != nil {
		t.Fatal(err)
	}

	if b, err := ReadIssueFile(kanban, "S-0001"); err != nil || string(b) != "title: ふつう\n" {
		t.Fatalf("通常のファイル: %q %v", b, err)
	}
	for _, c := range []struct {
		name string
		want error
	}{
		{"S-0002", ErrLink},    // 外のファイルを指す symlink
		{"S-0003", ErrLink},    // 先の無い symlink（無い課題と読まない）
		{"S-0004", ErrLink},    // フォルダが外を指す symlink
		{"S-0005", ErrNotFile}, // issue.yaml がフォルダ
		{"S-0006", fs.ErrNotExist},
		{"..", fs.ErrInvalid},
		{"../kanban/issues/S-0001", fs.ErrInvalid},
		{"", fs.ErrInvalid},
	} {
		b, err := ReadIssueFile(kanban, c.name)
		if !errors.Is(err, c.want) || b != nil {
			t.Errorf("%q: %q %v, want %v", c.name, b, err, c.want)
		}
		var pe *fs.PathError
		if c.want != fs.ErrNotExist && (!errors.As(err, &pe) || pe.Err != c.want) {
			t.Errorf("%q: %v は Err が %v の *fs.PathError でない", c.name, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "外の") {
			t.Errorf("%q: 誤りに外の中身が出た: %v", c.name, err)
		}
	}

	// issues そのものが symlink なら、中の通常のファイルも読まない
	other := filepath.Join(t.TempDir(), "kanban")
	put(filepath.Join(kanban, "..", "real", "issues", "S-0001", "issue.yaml"), "title: 外の中身\n")
	link(filepath.Join(kanban, "..", "real", "issues"), filepath.Join(other, "issues"))
	if b, err := ReadIssueFile(other, "S-0001"); !errors.Is(err, ErrLink) || b != nil {
		t.Errorf("issues が symlink: %q %v", b, err)
	}
}
