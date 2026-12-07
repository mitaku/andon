package triage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// トリアージの課題は、ルーチン triage が足した課題か、タイトルが「トリアージ」で始まり、repo を持たず、
// オーナーの課題でない課題（ADR-0071 決めたこと 3）。
func TestIsTriageIssue(t *testing.T) {
	for _, c := range []struct {
		name string
		f    IssueFields
		want bool
	}{
		{"ルーチンが足した課題", IssueFields{Routine: "triage", Title: "トリアージ"}, true},
		{"ルーチンが足した課題はタイトルによらない", IssueFields{Routine: "triage", Title: "仕分け"}, true},
		{"臨時のトリアージ", IssueFields{Title: "トリアージ: memory を減らす"}, true},
		{"オーナーの課題", IssueFields{Title: "トリアージの手順を変えるか（オーナーの判断待ち）", Who: "person"}, false},
		{"末尾の無いオーナーの課題", IssueFields{Title: "トリアージの手順を変えるか", Who: "person"}, false},
		{"who の無い古いオーナーの課題", IssueFields{Title: "トリアージの手順を変えるか（人の判断待ち）"}, false},
		{"who の無い新しい末尾のオーナーの課題", IssueFields{Title: "トリアージの手順を変えるか（オーナーの判断待ち）"}, false},
		{"直す課題", IssueFields{Title: "トリアージの集めを直す", Repo: "github.com/example/app"}, false},
		{"ほかのルーチン", IssueFields{Routine: "retro", Title: "振り返り"}, false},
		{"トリアージで始まらない", IssueFields{Title: "依頼書のトリアージ"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := IsTriageIssue(c.f); got != c.want {
				t.Errorf("IsTriageIssue(%+v) = %v（%v のはず）", c.f, got, c.want)
			}
		})
	}
}

// オーナーの課題から来る項目は、タイトルが「トリアージ」で始まり repo を持たなくても、今までどおり collect の items に出る
// （ADR-0071 受け入れ条件 2 の最後）。片付いていないオーナーの課題は person の項目に、片付いたオーナーの課題の報告の行は項目になる。
func TestCollectKeepsOwnerIssuesTitledTriage(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	t.Setenv("PATH", filepath.Join(dir, "nobin")) // hc を見つけない
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	open := "トリアージの手順を変えるか（オーナーの判断待ち）"
	list := fmt.Sprintf(`[{"id": "T-1", "title": %q, "status": "todo", "who": "person", "created": "2026-12-01T00:00:00Z"},`+
		`{"id": "T-2", "title": "トリアージの線を変えるか", "status": "done", "who": "person", "created": "2026-12-01T00:00:00Z"}]`, open)
	listPath := filepath.Join(dir, "list.json")
	write(listPath, list+"\n", 0o644)
	cli := filepath.Join(dir, "cli")
	write(cli, "#!/bin/sh\nwhile IFS= read -r ln; do printf '%s\\n' \"$ln\"; done < '"+listPath+"'\n", 0o755)
	write(filepath.Join(dir, "kanban", "issues", "T-2", "report.md"), "## Report\n決めた。\n## Next\n- 手順を直す課題を切る\n", 0o644)
	l := &ledger{cli: cli, root: dir, slug: "demo", dir: filepath.Join(dir, "kanban"), now: now}
	items, err := l.collect()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, it := range items {
		got[it.From+" "+it.Kind] = it.Text
	}
	if got["T-1 person"] != open {
		t.Errorf("片付いていないオーナーの課題が person の項目に出ない: %v", items)
	}
	found := false
	for k, text := range got {
		if strings.HasPrefix(k, "T-2 ") && strings.Contains(text, "手順を直す課題を切る") {
			found = true
		}
	}
	if !found {
		t.Errorf("片付いたオーナーの課題の報告の Next の行が項目に出ない: %v", items)
	}
}
