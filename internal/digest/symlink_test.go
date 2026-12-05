package digest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/contract"
)

// kanban の外を指す symlink の issue.yaml は読まず、中身を入力に出さない（cmd/kanban・internal/board と同じ）。
// 通常のファイルの課題は今までどおり出る。
func TestCollectSymlinkIssueNotRead(t *testing.T) {
	f := newFake(t)
	f.merged("S-0001", 1, "2026-11-21T08:00:00Z", sha1, true)
	f.merged("S-0002", 2, "2026-11-21T09:00:00Z", sha2, false)
	outside := filepath.Join(t.TempDir(), "issue.yaml")
	if err := os.WriteFile(outside, []byte("id: S-0002\ntitle: 外の秘密\nstatus: done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.root, "kanban/issues/S-0002/issue.yaml")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, file); err != nil {
		t.Fatal(err)
	}
	in := f.collect("S-0100")
	out := string(contract.Marshal(in))
	if strings.Contains(out, "外の秘密") {
		t.Fatalf("symlink の先の中身が出た:\n%s", out)
	}
	if x := f.byID(in, "S-0001"); x == nil || x.Title != "タイトル S-0001" {
		t.Fatalf("通常のファイルの課題が出ない: %+v", x)
	}
	if !strings.Contains(out, "kanban/issues/S-0002/issue.yaml") {
		t.Errorf("S-0002 を飛ばした記録が無い:\n%s", out)
	}
}
