package task

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"andon/internal/ledger/ledgertest"
)

// 置いてある束の library か記録を kanban の外への symlink に替えても、束に行を足す create は外を作らず書き換えず、
// 断る（記録を読み書きする道が symlink を辿らない）。
func TestCreateBatchRefusesLinkedRecord(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, lib, out string) // lib は束の library、out は外のフォルダ
	}{
		{"記録が外の無いファイルへの symlink", func(t *testing.T, lib, out string) {
			mustRemove(t, filepath.Join(lib, RecordFile))
			mustLink(t, filepath.Join(out, RecordFile), filepath.Join(lib, RecordFile))
		}},
		{"記録が外の在るファイルへの symlink", func(t *testing.T, lib, out string) {
			b, err := os.ReadFile(filepath.Join(lib, RecordFile))
			if err != nil {
				t.Fatal(err)
			}
			mustWrite(t, filepath.Join(out, RecordFile), b)
			mustRemove(t, filepath.Join(lib, RecordFile))
			mustLink(t, filepath.Join(out, RecordFile), filepath.Join(lib, RecordFile))
		}},
		{"library が外のフォルダへの symlink", func(t *testing.T, lib, out string) {
			if err := os.RemoveAll(lib); err != nil {
				t.Fatal(err)
			}
			mustLink(t, out, lib)
		}},
		{"library が外の記録を持つフォルダへの symlink", func(t *testing.T, lib, out string) {
			b, err := os.ReadFile(filepath.Join(lib, RecordFile))
			if err != nil {
				t.Fatal(err)
			}
			mustWrite(t, filepath.Join(out, RecordFile), b)
			if err := os.RemoveAll(lib); err != nil {
				t.Fatal(err)
			}
			mustLink(t, out, lib)
		}},
		{"記録が FIFO", func(t *testing.T, lib, out string) {
			mustRemove(t, filepath.Join(lib, RecordFile))
			if err := syscall.Mkfifo(filepath.Join(lib, RecordFile), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := faultLedger(t, ledgertest.NewFault(t))
			a, err := Create(l, rowWork("部品を置き直して画面を見る", "k1"), at0, true)
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "outside")
			if err := os.MkdirAll(out, 0o755); err != nil {
				t.Fatal(err)
			}
			c.setup(t, l.Library(a.ID), out)
			before := snapshot(t, out)
			_, err = Create(l, rowWork("ボードの Done を見る", "k2"), at0, true)
			if err == nil || !strings.Contains(err.Error(), "束 "+a.ID+" の記録") {
				t.Errorf("断らない・別の理由で断った: %v", err)
			}
			if after := snapshot(t, out); after != before {
				t.Errorf("kanban の外を書き換えた: %q → %q", before, after)
			}
		})
	}
}

func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		body, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		b.WriteString(e.Name() + "=" + string(body) + "\n")
	}
	return b.String()
}

func mustRemove(t *testing.T, p string) {
	t.Helper()
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
}

func mustLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
