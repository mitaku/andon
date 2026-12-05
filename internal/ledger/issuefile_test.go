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

// kanban の CLI は issue.yaml を一時のファイルからの rename で書く。Lstat と Open の間に通常のファイルへ置き換わっても、
// symlink と取り違えずに新しい中身を読む。symlink に置き換わったら読まない。
func TestReadIssueFileReplaced(t *testing.T) {
	kanban := filepath.Join(t.TempDir(), "kanban")
	file := filepath.Join(kanban, "issues", "S-0001", "issue.yaml")
	outside := filepath.Join(t.TempDir(), "outside.yaml")
	for _, p := range []string{file, outside} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(outside, []byte("title: 外の中身\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { beforeOpen = func(string) {} })
	put := func(body string) {
		t.Helper()
		beforeOpen = func(string) {}
		_ = os.Remove(file) // 前の場面が置いた symlink を通して外へ書かない
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	put("title: 古い\n")
	n := 0
	beforeOpen = func(p string) {
		n++
		if n == 1 {
			tmp := p + ".tmp"
			if err := os.WriteFile(tmp, []byte("title: 新しい\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(tmp, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	if b, err := ReadIssueFile(kanban, "S-0001"); err != nil || string(b) != "title: 新しい\n" {
		t.Errorf("rename で置き換わった通常のファイル: %q %v（読み直さずに断った）", b, err)
	}

	put("title: 古い\n")
	beforeOpen = func(p string) {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, p); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := ReadIssueFile(kanban, "S-0001"); !errors.Is(err, ErrLink) || b != nil {
		t.Errorf("symlink に置き換わった: %q %v", b, err)
	}

	// 課題のフォルダ（か issues）が、外の issue.yaml を持つフォルダへの symlink に置き換わった: 読み直しでも外の中身を返さない
	outDir := filepath.Join(t.TempDir(), "outside-dir")
	if err := os.MkdirAll(filepath.Join(outDir, "S-0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "S-0001", "issue.yaml"), []byte("title: 外の中身\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, dir, target string
	}{
		{"課題のフォルダ", filepath.Dir(file), filepath.Join(outDir, "S-0001")},
		{"issues", filepath.Join(kanban, "issues"), outDir},
		// 変種: kanban の中のほかの課題のフォルダへの symlink（os.Root は通すが、symlink として断る）
		{"中のほかの課題への課題のフォルダ", filepath.Dir(file), filepath.Join(kanban, "issues", "S-0009")},
	} {
		if err := os.MkdirAll(filepath.Join(kanban, "issues", "S-0009"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(kanban, "issues", "S-0009", "issue.yaml"), []byte("title: 外の別の課題\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		put("title: 古い\n")
		moved := c.dir + ".moved"
		beforeOpen = func(string) {
			if err := os.Rename(c.dir, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(c.target, c.dir); err != nil {
				t.Fatal(err)
			}
			beforeOpen = func(string) {}
		}
		b, err := ReadIssueFile(kanban, "S-0001")
		if strings.Contains(string(b), "外の") || err == nil {
			t.Errorf("%sが外への symlink に置き換わった: %q %v", c.name, b, err)
		}
		if err := os.Remove(c.dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(moved, c.dir); err != nil {
			t.Fatal(err)
		}
	}

	// 変種: 課題のフォルダを kanban の外へ移し、そこへの symlink を置いた。開くファイルは確かめたものと同じ inode なので、
	// 開いたあとに親のフォルダを確かめ直すことでだけ断れる
	put("title: 古い\n")
	away := filepath.Join(t.TempDir(), "away")
	beforeOpen = func(string) {
		if err := os.Rename(filepath.Dir(file), away); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(away, filepath.Dir(file)); err != nil {
			t.Fatal(err)
		}
		beforeOpen = func(string) {}
	}
	if b, err := ReadIssueFile(kanban, "S-0001"); !errors.Is(err, ErrLink) || b != nil {
		t.Errorf("課題のフォルダが外へ移って symlink になった: %q %v", b, err)
	}
	if err := os.Remove(filepath.Dir(file)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(away, filepath.Dir(file)); err != nil {
		t.Fatal(err)
	}

	// 変種: フォルダに置き換わった（通常のファイルでないと断る）・消えた（無い課題と同じ）
	for _, c := range []struct {
		name string
		swap func(p string) error
		want error
	}{
		{"フォルダ", func(p string) error {
			if err := os.Remove(p); err != nil {
				return err
			}
			return os.Mkdir(p, 0o755)
		}, ErrNotFile},
		{"消えた", os.Remove, fs.ErrNotExist},
	} {
		put("title: 古い\n")
		beforeOpen = func(p string) {
			if err := c.swap(p); err != nil {
				t.Fatal(err)
			}
			beforeOpen = func(string) {}
		}
		if b, err := ReadIssueFile(kanban, "S-0001"); !errors.Is(err, c.want) || b != nil {
			t.Errorf("%sに置き換わった: %q %v, want %v", c.name, b, err, c.want)
		}
		_ = os.RemoveAll(file)
	}

	// 読むたびに別の通常のファイルへ置き換わり続ける: 際限なく読み直さず、symlink とも言わずに断る
	put("title: 古い\n")
	beforeOpen = func(p string) {
		tmp := p + ".tmp"
		if err := os.WriteFile(tmp, []byte("title: 次々\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, p); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := ReadIssueFile(kanban, "S-0001"); err == nil || errors.Is(err, ErrLink) || b != nil {
		t.Errorf("置き換わり続ける通常のファイル: %q %v", b, err)
	}
}
