package issue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// waitDesign は、parent・after に正規でない id（S-5）を手で書いた課題も、Chief Engineer の文書から切った課題として照らす。
// 片付いた列は config.yaml の columns の最後で読み、最後の列が done でない kanban でも、片付いてマージ済みの文書を待ち終える。
func TestWaitDesignCanonIDAndLastColumn(t *testing.T) {
	put := func(t *testing.T, path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const repo = "github.com/example/sample-site"
	for _, c := range []struct {
		name, columns, ceStatus, keys string
		merged                        bool
		wantFail                      string
	}{
		{"parent が正規でない id", "", "review", "parent: S-5", false, "parent が S-0005"},
		{"after が正規でない id", "", "review", "after: [S-1, S-05]", false, "after に S-0005 がある"},
		{"親の parent が正規でない id", "", "review", "parent: S-0004", false, "parent をたどると S-0005"},
		{"最後の列が closed で片付いてマージ済み", "columns: [todo, queued, doing, review, closed]\n", "closed", "parent: S-5", true, ""},
		{"最後の列が closed で done の字面の課題は片付いていない", "columns: [todo, queued, doing, review, done, closed]\n", "done", "parent: S-5", true, "文書の PR https://github.com/example/sample-site/pull/77 が main に入る前は起動しない"},
		{"既定の列で片付いてマージ済み", "", "done", "parent: S-5", true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "sample-site")
			k := filepath.Join(root, "kanban")
			put(t, filepath.Join(k, "config.yaml"), "version: 3\nprefix: S\n"+c.columns)
			put(t, filepath.Join(k, "issues", "S-0005", "issue.yaml"), "id: S-0005\ntitle: 文書\nstatus: "+c.ceStatus+"\nprofile: chief-engineer\nrepo: "+repo+"\nbranch: andon/S-0005-design\n")
			put(t, filepath.Join(k, "issues", "S-0005", "library", "report.json"), `{"pr": "https://github.com/example/sample-site/pull/77"}`)
			if c.merged {
				put(t, filepath.Join(k, "issues", "S-0005", "library", "outcome.json"), `{"result": "merged"}`)
			}
			put(t, filepath.Join(k, "issues", "S-0004", "issue.yaml"), "id: S-0004\ntitle: 子\nstatus: todo\nprofile: claude\nrepo: "+repo+"\nparent: S-5\n")
			raw := ledger.Issue{"id": "S-0002", "title": "切った課題", "status": "todo", "profile": "claude", "repo": repo}
			body := "id: S-0002\ntitle: 切った課題\nstatus: todo\nprofile: claude\nrepo: " + repo + "\n" + c.keys + "\n"
			put(t, filepath.Join(k, "issues", "S-0002", "issue.yaml"), body)
			if err := ledger.DecodeYAML([]byte(body), &raw); err != nil {
				t.Fatal(err)
			}
			cx := &ctx{l: ledger.At(root), id: "S-0002", issue: raw}
			err := cx.waitDesign(&startPlan{})
			switch {
			case c.wantFail == "" && err != nil:
				t.Fatalf("断った: %v", err)
			case c.wantFail != "" && (err == nil || !strings.Contains(err.Error(), c.wantFail)):
				t.Fatalf("%q で断るはず: %v", c.wantFail, err)
			}
		})
	}
}
