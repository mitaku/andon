package retro

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// kanban の外を指す symlink の issue.yaml は読まず、中身を出力に出さない（cmd/kanban・internal/board と同じ）。
// 飛ばした記録に出し、通常のファイルの課題は今までどおり束ねる。
func TestCollectSymlinkIssueNotRead(t *testing.T) {
	f := newFixture(t)
	outside := filepath.Join(t.TempDir(), "issue.yaml")
	write(t, outside, "id: A-0004\ntitle: 外の秘密\nstatus: done\nprofile: claude\n")
	file := filepath.Join(f.root, "kanban", "issues", "A-0004", "issue.yaml")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, file); err != nil {
		t.Fatal(err)
	}
	in, b := f.collect(t)
	if strings.Contains(string(b), "外の秘密") {
		t.Fatalf("symlink の先の中身が出た:\n%s", b)
	}
	if got := strings.Join(ids(in), " "); got != "A-0007 A-0001 A-0003" {
		t.Errorf("束ねた課題 = %q, want symlink の A-0004 だけを除く", got)
	}
	var hit bool
	for _, s := range in.Skipped {
		if strings.Contains(s.Source, "issues/A-0004/issue.yaml") {
			hit = true
		}
	}
	if !hit {
		t.Errorf("A-0004 を飛ばした記録が無い: %+v", in.Skipped)
	}
}
