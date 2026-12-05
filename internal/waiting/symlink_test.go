package waiting

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger/ledgertest"
)

// kanban の外を指す symlink の issue.yaml は読まず、中身を出力に出さない（cmd/kanban・internal/board と同じ）。
// 通常のファイルの課題は今までどおり出る。
func TestSymlinkIssueNotRead(t *testing.T) {
	f := newFake(t, 4)
	f.issue("S-0001", "todo", "who: person")
	outside := filepath.Join(t.TempDir(), "issue.yaml")
	if err := os.WriteFile(outside, []byte("id: S-0002\ntitle: 外の秘密\nstatus: todo\nwho: person\ncreated: \"2026-11-21T01:00:00Z\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.root, "kanban/issues/S-0002"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.root, "kanban/issues/S-0002/issue.yaml")); err != nil {
		t.Fatal(err)
	}
	f.write("kanban/log.jsonl", ledgertest.Log(f.t, f.log...))
	res, warn, err := Read(f.root, now)
	if err != nil {
		t.Fatal(err)
	}
	want(t, res, "S-0001=decision")
	out := string(contract.Marshal(res)) + strings.Join(warn, "\n") + Text(res)
	if strings.Contains(out, "外の秘密") {
		t.Fatalf("symlink の先の中身が出た:\n%s", out)
	}
	if !strings.Contains(out, "タイトル S-0001") {
		t.Fatalf("通常のファイルの課題が出ない:\n%s", out)
	}
	if !strings.Contains(strings.Join(warn, "\n"), "S-0002 の issue.yaml が読めない") {
		t.Errorf("warn = %v, want S-0002 を読めない課題として出す", warn)
	}
}
