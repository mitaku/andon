package trace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// kanban の外を指す symlink の issue.yaml は読まず、中身を出力に出さない（cmd/kanban・internal/board と同じ）。
// 木の根の課題でも、レビュアーの課題を探して回る課題でも同じ。
func TestTraceSymlinkIssueNotRead(t *testing.T) {
	link := func(t *testing.T, target, file string) {
		t.Helper()
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, file); err != nil {
			t.Fatal(err)
		}
	}
	// レビュアーの課題はタイトルを木に出さず、issue.yaml の parent と profile で木に入るかが決まる。
	// symlink の先の parent と profile で、木にレビューの段を入れない。
	t.Run("レビュアーの課題", func(t *testing.T) {
		f := newFixture(t, false)
		js, _, code := run(t, f, "S-0001", "--json")
		if tr := decode(t, js); code != 0 || len(find(tr.Tree.Children, KindReview)) != 1 {
			t.Fatalf("symlink の無い木にレビューの段が 1 つ無い（検査の前提）: %s", js)
		}
		outside := filepath.Join(t.TempDir(), "issue.yaml")
		put(t, outside, "id: S-0001-r1\ntitle: 外の秘密\nstatus: done\nparent: S-0001\nprofile: claude-review\ncreated: \"2026-11-01T01:40:00Z\"\n")
		link(t, outside, filepath.Join(f.root, "kanban", "issues", "S-0001-r1", "issue.yaml"))
		js, errs, code := run(t, f, "S-0001", "--json")
		if code != 0 {
			t.Fatalf("終了コード %d: %s", code, errs)
		}
		tr := decode(t, js)
		if rv := find(tr.Tree.Children, KindReview); len(rv) != 0 || len(tr.Harness) != 1 || strings.Contains(js+errs, "外の秘密") {
			t.Fatalf("symlink の先の issue.yaml でレビューの段を木に入れた: %+v\n%s", rv, js)
		}
		if tr.Tree.Name != "返事の下書きボタン" {
			t.Errorf("通常のファイルの課題が根に出ない: %q", tr.Tree.Name)
		}
	})
	t.Run("根の課題", func(t *testing.T) {
		f := newFixture(t, false)
		outside := filepath.Join(t.TempDir(), "issue.yaml")
		put(t, outside, "id: S-0001\ntitle: 外の秘密\nstatus: done\nprofile: claude\ncreated: \"2026-11-01T00:50:00Z\"\n")
		link(t, outside, filepath.Join(f.root, "kanban", "issues", "S-0001", "issue.yaml"))
		out, errs, code := run(t, f, "S-0001", "--json")
		if code == 0 || strings.Contains(out+errs, "外の秘密") || !strings.Contains(errs, "S-0001 の issue.yaml が読めない") {
			t.Fatalf("終了コード %d で、読めない課題として断らない:\n%s\n%s", code, out, errs)
		}
	})
}
