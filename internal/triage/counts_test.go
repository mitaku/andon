package triage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// apply は記録に、担当が置いた items.json の項目の数（total）と、そのうち kept を持たない項目の数（unsorted）を書き、
// 要約の数の行の末尾にも同じ 2 つの数を出す（ADR-0071 決めたこと 12・受け入れ条件 8）。decisions.json に同じ名前の欄が
// あっても、items.json から数え直した値で置き換える。
func TestApplyRecordsCollectedCounts(t *testing.T) {
	l, key := closeKanban(t)
	var col bytes.Buffer
	if err := runCollect(l, 100, &col, nil); err != nil {
		t.Fatal(err)
	}
	var c Collected
	if err := json.Unmarshal(col.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(col.String(), key) {
		t.Fatalf("collect が key %s を出さない:\n%s", key, col.String())
	}
	// 前の回で次回に回した項目（kept を持つ）を 2 つ、回していない項目を 1 つ足す。数えるのは items.json の中身だけ
	c.Items = append(c.Items,
		Item{Key: itemKey("sample-site", "T-0091", "next", "前に回した 1"), Kind: "next", From: "T-0091", Text: "前に回した 1", Kept: 1},
		Item{Key: itemKey("sample-site", "T-0092", "next", "前に回した 2"), Kind: "next", From: "T-0092", Text: "前に回した 2", Kept: 3},
		Item{Key: itemKey("sample-site", "T-0093", "next", "回していない"), Kind: "next", From: "T-0093", Text: "回していない"})
	total, unsorted := len(c.Items), len(c.Items)-2
	items, _ := json.Marshal(c)
	dec, _ := json.Marshal(map[string]any{"goal": "未担当を減らす", "collected": "2026-12-06T00:00:00Z", "total": 999, "unsorted": "偽り",
		"items": []any{map[string]any{"key": key, "decision": "keep", "reason": "次回に見る"}}})
	lib := filepath.Join(l.dir, "issues", "T-0002", "library")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"items.json": items, "decisions.json": dec} {
		if err := os.WriteFile(filepath.Join(lib, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var dry bytes.Buffer
	if err := runApply(l, "T-0002", 3, true, time.Now(), &dry); err != nil {
		t.Fatal(err)
	}
	var plan map[string]any
	if err := json.Unmarshal(dry.Bytes(), &plan); err != nil || plan["total"] != float64(total) || plan["unsorted"] != float64(unsorted) {
		t.Errorf("dry-run の total・unsorted が %d・%d でない（%v）: %s", total, unsorted, err, dry.String())
	}
	var out bytes.Buffer
	now := time.Now()
	if err := runApply(l, "T-0002", 3, false, now, &out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(l.dir, "library", "triage", now.Format("2006-01-02")+"-T-0002.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	if rec["total"] != float64(total) || rec["unsorted"] != float64(unsorted) {
		t.Errorf("記録の total・unsorted が %d・%d でない: %s", total, unsorted, b)
	}
	if unsorted == total {
		t.Fatalf("検査の作りの誤り: total と unsorted が同じで、取り違えを見分けられない（%d）", total)
	}
	line := "閉じた 0 ・ 直す 0（うち束ね 0） ・ オーナーへ 0（判断 0・手作業 0・unsure 0） ・ 次回 1 ・ 読めない 0 ・ 集めに出ていた " + itoa(total) + " ・ 未処理 " + itoa(unsorted) + "\n"
	md, err := os.ReadFile(filepath.Join(l.dir, "library", "triage", now.Format("2006-01-02")+"-T-0002.md"))
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]string{"要約": string(md), "出力": out.String()} {
		if !strings.Contains(s, line) {
			t.Errorf("%sの数の行の末尾が %q でない:\n%s", name, line, s)
		}
	}
}

// 項目の無い items.json は、total も unsorted も 0 と書く（欄を落とさない）。
func TestCollectedCountsEmpty(t *testing.T) {
	if total, unsorted := collectedCounts(Collected{Commits: map[string]string{}}); total != 0 || unsorted != 0 {
		t.Errorf("項目が無いのに %d・%d", total, unsorted)
	}
	total, unsorted := collectedCounts(Collected{Items: []Item{{Kept: 1}, {}, {Kept: 2}, {}}})
	if total != 4 || unsorted != 2 {
		t.Errorf("4 件のうち kept の無い 2 件を数えない: %d・%d", total, unsorted)
	}
}

// total と unsorted の無い前の記録があっても、collect と空きの線の数えは通り、記録の keep を今までどおり読む
// （ADR-0071 決めたこと 12 の細部・受け入れ条件 8）。
func TestOldRecordWithoutCountsStillReads(t *testing.T) {
	l, key := closeKanban(t)
	dir := filepath.Join(l.dir, "library", "triage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old, _ := json.Marshal(map[string]any{"goal": "前の回", "collected": "2026-11-01T00:00:00Z",
		"items": []any{map[string]any{"key": key, "decision": "keep", "reason": "次回に見る"}}})
	if err := os.WriteFile(filepath.Join(dir, "2026-11-01-T-0009.json"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	var col bytes.Buffer
	if err := runCollect(l, 100, &col, nil); err != nil {
		t.Fatalf("前の記録があると collect が落ちる: %v", err)
	}
	var c Collected
	if err := json.Unmarshal(col.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range c.Items {
		if it.Key == key {
			found = true
			if it.Kept != 1 {
				t.Errorf("前の記録の keep を数えない: %+v", it)
			}
		}
	}
	if !found {
		t.Fatalf("前の記録が keep にした項目が出ない:\n%s", col.String())
	}
	n, err := l.unsorted()
	if err != nil {
		t.Fatalf("前の記録があると空きの線の数えが落ちる: %v", err)
	}
	if want := len(c.Items) - 1; n != want {
		t.Errorf("空きの線の数えが %d、期待は %d", n, want)
	}
	if total, unsorted := collectedCounts(c); total != len(c.Items) || unsorted != n {
		t.Errorf("collectedCounts（%d・%d）の unsorted が空きの線の数え %d と違う", total, unsorted, n)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }
