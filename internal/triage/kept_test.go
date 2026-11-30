package triage

import (
	"encoding/json"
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
