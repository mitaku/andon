package measure

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// kanban の外を指す symlink の issue.yaml は読まず、中身を出力に出さない（cmd/kanban・internal/board と同じ）。
// 飛ばした記録に出し、通常のファイルの課題は今までどおり数える。
func TestSymlinkIssueNotRead(t *testing.T) {
	base, err := Measure(opts(fakeLedger(t)))
	if err != nil {
		t.Fatal(err)
	}
	root := fakeLedger(t)
	k := filepath.Join(root, "kanban")
	outside := filepath.Join(t.TempDir(), "issue.yaml")
	put(t, outside, "id: S-0002\ntitle: two\nstatus: done\nprofile: outside-secret\ncreated: \"2026-11-02T00:00:00Z\"\n")
	file := filepath.Join(k, "issues/S-0002/issue.yaml")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, file); err != nil {
		t.Fatal(err)
	}
	res, err := Measure(opts(root))
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(res)
	if strings.Contains(string(js), "outside-secret") {
		t.Fatalf("symlink の先の中身が出た: %s", js)
	}
	if why := skippedSources(res)["kanban/issues/S-0002/issue.yaml"]; why != "読めない（symbolic link）" {
		t.Errorf("飛ばした記録 = %q, want 読めない（symbolic link）: %+v", why, res.Skipped)
	}
	ids := func(r *Result) (out []string) {
		for _, x := range r.Issues {
			out = append(out, x.Issue)
		}
		return out
	}
	if got := strings.Join(ids(base), ","); !strings.Contains(got, "S-0001") || !strings.Contains(got, "S-0002") {
		t.Fatalf("symlink の無い課題 = %s, want S-0001 と S-0002 を含む（検査の前提）", got)
	}
	if got := strings.Join(ids(res), ","); !strings.Contains(got, "S-0001") || strings.Contains(got, "S-0002") {
		t.Errorf("課題 = %s, want S-0001 だけを数え、S-0002 を数えない", got)
	}
}
