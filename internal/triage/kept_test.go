package triage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// collect は、前までの記録がその key を keep にした回の数を項目の kept に書く。担当はこれで、続けて keep の項目を
// 報告の Next の先頭に出す（triage skill §5）。
func TestCollectCountsEarlierKeeps(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	key := itemKey("demo", "T-1", "issue", "課題 1")
	rec := func(collected any, items ...map[string]any) map[string]any {
		raw := []any{}
		for _, it := range items {
			raw = append(raw, it)
		}
		return map[string]any{"collected": collected, "items": raw}
	}
	keep := map[string]any{"key": key, "decision": "keep"}
	otherKeep := map[string]any{"key": itemKey("demo", "T-2", "issue", "課題 2"), "decision": "keep"}

	for _, c := range []struct {
		name    string
		records []map[string]any
		kept    int // 課題 1 の kept
		other   int // 課題 2 の kept
	}{
		{"記録が無い", nil, 0, 0},
		{"前の回で keep", []map[string]any{rec(ago(30*time.Hour), keep)}, 1, 0},
		{"前の 2 回で keep", []map[string]any{rec(ago(200*time.Hour), keep), rec(ago(30*time.Hour), keep)}, 2, 0},
		{"ほかの key の keep は数えない", []map[string]any{rec(ago(30*time.Hour), otherKeep)}, 0, 1},
		{"その項目の無い回は数えない", []map[string]any{rec(ago(30*time.Hour), keep), rec(ago(25 * time.Hour))}, 1, 0},
		{"1 つの記録に同じ key が 2 つあっても 1 回", []map[string]any{rec(ago(30*time.Hour), keep, keep)}, 1, 0},
		{"時刻を読めない記録の keep も数える", []map[string]any{rec("今朝", keep)}, 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			items, err := collectItems(t, now, 2, DefaultLimit, c.records...)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]int{}
			for _, it := range items {
				got[it.Text] = it.Kept
			}
			if len(got) != 2 {
				t.Fatalf("2 件が出ない: %v", items)
			}
			if got["課題 1"] != c.kept || got["課題 2"] != c.other {
				t.Errorf("kept=%v、期待は 課題 1 が %d・課題 2 が %d", got, c.kept, c.other)
			}
		})
	}

	// あとの回で閉じた項目は、前の回で keep でも出ない（kept は出た項目にだけ付く）。
	closed := map[string]any{"key": key, "decision": "close"}
	items, err := collectItems(t, now, 2, DefaultLimit, rec(ago(30*time.Hour), keep), rec(ago(2*time.Hour), closed))
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Key == key {
			t.Errorf("閉じた項目が出た: %+v", it)
		}
	}

	// 0 回の項目は欄を持たない（前からの出力の形を変えない）。
	b, err := json.Marshal(Item{Key: key})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"kept"`) {
		t.Errorf("0 回でも kept の欄がある: %s", b)
	}
	if b, _ := json.Marshal(Item{Key: key, Kept: 1}); !strings.Contains(string(b), `"kept":1`) {
		t.Errorf("1 回の kept の欄が無い: %s", b)
	}
}

// 前のトリアージが Next の先頭に書いた「2 回続けて keep」の行は、次の回に next の項目として出る。その text は行頭の
// 「- 」を残したまま（skill §3 はそれを除いて見分ける）で、元の項目も自分の key で kept を持ってまた出る（skill §3 は
// 行を閉じて元の項目の仕分けに任せる）。
func TestCollectShowsRepeatedKeepLineAndItsOrigin(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	t.Setenv("PATH", filepath.Join(dir, "nobin"))
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	origin := "- Chief of Staff: memory の注意書きを wiki へ ingest する"
	key := itemKey("demo", "T-1", "next", origin)
	line := "- 2 回続けて keep（今回で 2 回目）: T-1 の wiki への ingest。Chief of Staff が ingest すれば済む（key: " + key + "）"
	created := now.Add(-48 * time.Hour).Format("2006-01-02T15:04:05Z")
	list := `[{"id": "T-1", "title": "担当の課題", "status": "done", "created": "` + created + `"},` +
		`{"id": "T-2", "title": "トリアージ", "status": "done", "created": "` + created + `"}]`
	write(filepath.Join(dir, "list.json"), list+"\n", 0o644)
	cli := filepath.Join(dir, "cli")
	write(cli, "#!/bin/sh\nwhile IFS= read -r ln; do printf '%s\\n' \"$ln\"; done < '"+filepath.Join(dir, "list.json")+"'\n", 0o755)
	write(filepath.Join(dir, "kanban", "issues", "T-1", "report.md"), "## Report\n作業\n## Next\n"+origin+"\n", 0o644)
	write(filepath.Join(dir, "kanban", "issues", "T-2", "report.md"), "## Report\n仕分けた\n## Next\n"+line+"\n", 0o644)
	rec, err := json.Marshal(map[string]any{"collected": now.Add(-30 * time.Hour).Format(time.RFC3339),
		"items": []any{map[string]any{"key": key, "decision": "keep"}}})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(dir, "kanban", "library", "triage", "2026-11-28-T-0.json"), string(rec), 0o644)

	l := &ledger{cli: cli, root: dir, slug: "demo", dir: filepath.Join(dir, "kanban"), now: now}
	items, err := l.collect()
	if err != nil {
		t.Fatal(err)
	}
	var gotOrigin, gotLine *Item
	for i := range items {
		switch items[i].Text {
		case origin:
			gotOrigin = &items[i]
		case line:
			gotLine = &items[i]
		}
	}
	if gotOrigin == nil || gotOrigin.Key != key || gotOrigin.Kept != 1 {
		t.Errorf("元の項目が key %s と kept 1 で出ない: %+v（%+v）", key, gotOrigin, items)
	}
	if gotLine == nil || gotLine.Kind != "next" || gotLine.Kept != 0 {
		t.Fatalf("「2 回続けて keep」の行が kept の無い next の項目として出ない: %+v（%+v）", gotLine, items)
	}
	// skill §3 の見分け方: text は「- 」で始まり、それを除くと「2 回続けて keep」で始まる。行の中に元の key がある
	if !strings.HasPrefix(gotLine.Text, "- ") || !strings.HasPrefix(strings.TrimPrefix(gotLine.Text, "- "), "2 回続けて keep") ||
		!strings.Contains(gotLine.Text, key) {
		t.Errorf("行の text が skill の見分け方に合わない: %q", gotLine.Text)
	}
}
