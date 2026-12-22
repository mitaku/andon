package triage

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// 根拠の出来事の写し: Chief of Staff の手で済む頼み（観察の課題を切る・ルーチンの注を直す）と、オーナーの答えを待つ頼みが、
// 前の 3 回のトリアージで続けて keep になっている。
const (
	handObserve = "- Chief of Staff: 設計の観察の課題を見る日 2026-12-24 で切る"
	handRoutine = "- Chief of Staff: ルーチンの依頼書の 4 行目の注を直す"
	handWait    = "- 続きのテーマは、オーナーの答えを待つ"
	handIssue   = "次のトリアージ"    // closeKanban の T-0003（担当の無い todo）
	handPerson  = "オーナーが決める課題" // T-0004（オーナーの判断待ち）
)

type handCase struct {
	l      *ledger
	stderr *bytes.Buffer
	keys   map[string]string // 行の文 → key
}

// handKanban は、片付いた課題 T-0001 の報告の Next に 3 つの頼みを持ち、担当の無い課題とオーナーの判断待ちを 1 つずつ持ち、前の記録
// rounds 回がその全部を keep にした kanban を作る。
func handKanban(t *testing.T, rounds int) handCase {
	t.Helper()
	l, _ := closeKanban(t)
	var stderr bytes.Buffer
	l.stderr = &stderr
	lines := []string{handObserve, handRoutine, handWait}
	if _, err := l.kanban("## Report\n作業\n## Next\n"+strings.Join(lines, "\n")+"\n", "report", "T-0001"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.kanban("", "done", "T-0001"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.kanban("", "add", handPerson); err != nil {
		t.Fatal(err)
	}
	if _, err := l.kanban("", "set", "T-0004", "who=person"); err != nil {
		t.Fatal(err)
	}
	c := handCase{l: l, stderr: &stderr, keys: map[string]string{}}
	var kept []any
	for _, ln := range lines {
		c.keys[ln] = itemKey("sample-site", "T-0001", "next", ln)
		kept = append(kept, map[string]any{"key": c.keys[ln], "decision": "keep", "reason": "前の回"})
	}
	c.keys[handIssue] = itemKey("sample-site", "T-0003", "issue", handIssue)
	c.keys[handPerson] = itemKey("sample-site", "T-0004", "person", handPerson)
	for _, k := range []string{c.keys[handIssue], c.keys[handPerson]} {
		kept = append(kept, map[string]any{"key": k, "decision": "keep", "reason": "前の回"})
	}
	dir := filepath.Join(l.dir, "library", "triage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range rounds {
		day := time.Date(2026, 11, 1+i, 0, 0, 0, 0, time.UTC)
		b, _ := json.Marshal(map[string]any{"goal": "g", "collected": day.Format(time.RFC3339), "items": kept})
		if err := os.WriteFile(filepath.Join(dir, day.Format("2006-01-02")+"-T-0009.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

// apply は、行ごとの判定（key と reason は補う）を置いて runApply を打つ。
func (c handCase) apply(t *testing.T, dry bool, decisions map[string]map[string]any) (string, error) {
	t.Helper()
	var col, out bytes.Buffer
	if err := runCollect(c.l, 100, &col, nil); err != nil {
		t.Fatal(err)
	}
	var items []any
	for _, ln := range slices.Sorted(maps.Keys(decisions)) {
		if !strings.Contains(col.String(), c.keys[ln]) {
			t.Fatalf("collect が %s を出さない:\n%s", ln, col.String())
		}
		it := map[string]any{"key": c.keys[ln], "reason": "理由"}
		maps.Copy(it, decisions[ln])
		items = append(items, it)
	}
	dec, _ := json.Marshal(map[string]any{"goal": "g", "collected": "2026-12-06T00:00:00Z", "items": items})
	lib := filepath.Join(c.l.dir, "issues", "T-0002", "library")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"items.json": col.Bytes(), "decisions.json": dec} {
		if err := os.WriteFile(filepath.Join(lib, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c.stderr.Reset()
	err := runApply(c.l, "T-0002", 0, dry, time.Now(), &out)
	return out.String(), err
}

func (c handCase) recorded(t *testing.T) bool {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(c.l.dir, "library", "triage", "*-T-0002.*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(got) > 0
}

func keepHand(v any) map[string]any { return map[string]any{"decision": "keep", "cos_hand": v} }

// Chief of Staff の手で済む項目が続けて keep のまま残っていれば、apply はその全部を名指し、何も書かずに断る。待つだけの項目は
// 名指さない。済ませたか課題に切ったものを close に書き直せば当たる。
func TestApplyRefusesRepeatedHandWork(t *testing.T) {
	for _, rounds := range []int{1, 3} {
		c := handKanban(t, rounds)
		left := map[string]map[string]any{handObserve: keepHand(true), handRoutine: keepHand(true), handWait: keepHand(false)}
		_, err := c.apply(t, false, left)
		if err == nil || !strings.Contains(err.Error(), c.keys[handObserve]) || !strings.Contains(err.Error(), c.keys[handRoutine]) {
			t.Fatalf("前の %d 回が keep: 手で済む 2 項目を名指して断らない: %v", rounds, err)
		}
		if strings.Contains(err.Error(), c.keys[handWait]) {
			t.Errorf("待つだけの項目も名指した: %v", err)
		}
		if c.recorded(t) {
			t.Error("断ったのに記録を書いた")
		}

		// dry-run は断らず、cos_hands に手で済む 2 項目だけを出す
		out, err := c.apply(t, true, left)
		var plan struct {
			Hands []struct {
				Key     string `json:"key"`
				Kept    int    `json:"kept"`
				CosHand *bool  `json:"cos_hand"`
			} `json:"cos_hands"`
		}
		if err != nil || json.Unmarshal([]byte(out), &plan) != nil || len(plan.Hands) != 2 {
			t.Fatalf("dry-run の cos_hands が 2 項目でない（%v）: %s", err, out)
		}
		for _, h := range plan.Hands {
			if h.Key == c.keys[handWait] || h.Kept != rounds || h.CosHand == nil || !*h.CosHand {
				t.Errorf("cos_hands の行が違う: %+v", h)
			}
		}

		// 1 件だけ済ませても、残りを名指して断る
		done := map[string]any{"decision": "close", "closing": "done", "reason": "済み: T-0003 に切った"}
		_, err = c.apply(t, false, map[string]map[string]any{handObserve: done, handRoutine: keepHand(true)})
		if err == nil || strings.Contains(err.Error(), c.keys[handObserve]) || !strings.Contains(err.Error(), c.keys[handRoutine]) {
			t.Errorf("残った 1 項目だけを名指して断らない: %v", err)
		}
		if _, err := c.apply(t, false, map[string]map[string]any{handObserve: done, handRoutine: done, handWait: keepHand(false)}); err != nil || !c.recorded(t) {
			t.Errorf("済ませて書き直したのに当たらない: %v", err)
		}
		if c.stderr.Len() > 0 {
			t.Errorf("全部に cos_hand があるのに名指しの行が出た: %s", c.stderr)
		}
	}
}

// 前の形（cos_hand の無い keep）は断らずに当て、dry-run でも当てるときでも名指す。null も書いていないと読む。
func TestApplyNamesRepeatedKeepWithoutHand(t *testing.T) {
	c := handKanban(t, 2)
	old := map[string]map[string]any{handObserve: {"decision": "keep"}, handRoutine: keepHand(nil), handWait: keepHand(false)}
	for _, dry := range []bool{true, false} {
		out, err := c.apply(t, dry, old)
		if err != nil {
			t.Fatalf("前の形を断った（dry %v）: %v", dry, err)
		}
		got := c.stderr.String()
		if !strings.Contains(got, c.keys[handObserve]) || !strings.Contains(got, c.keys[handRoutine]) || strings.Contains(got, c.keys[handWait]) {
			t.Errorf("書いていない 2 項目だけを名指さない（dry %v）: %s", dry, got)
		}
		if dry && !strings.Contains(out, `"cos_hand": null`) {
			t.Errorf("dry-run の cos_hands に書いていない項目が無い: %s", out)
		}
	}
	if !c.recorded(t) {
		t.Error("前の形が当たらない")
	}
}

// もう課題である項目（issue・person）は、前の回も keep で、cos_hand が true でも無くても、起動の枠や答えを待つだけなので名指さない。
func TestApplyHandSkipsIssues(t *testing.T) {
	for _, v := range []map[string]any{keepHand(true), {"decision": "keep"}} {
		c := handKanban(t, 2)
		items := map[string]map[string]any{handIssue: v, handPerson: v, handWait: keepHand(false)}
		out, err := c.apply(t, true, items)
		if err != nil || strings.Contains(out, "cos_hands") || c.stderr.Len() > 0 {
			t.Errorf("もう課題である項目を名指した（%v）: %s%s", err, out, c.stderr)
		}
		if _, err := c.apply(t, false, items); err != nil || !c.recorded(t) {
			t.Errorf("もう課題である項目の keep を断った: %v", err)
		}
	}
}

// 初めて keep にする項目と、起動の上限で keep に落ちた項目には求めない。形の違う cos_hand は断る。
func TestApplyHandOnlyForRepeatedKeep(t *testing.T) {
	first := handKanban(t, 0)
	out, err := first.apply(t, true, map[string]map[string]any{handObserve: keepHand(true), handWait: {"decision": "keep"}})
	if err != nil || strings.Contains(out, "cos_hands") || first.stderr.Len() > 0 {
		t.Errorf("初めての keep を名指した（%v）: %s%s", err, out, first.stderr)
	}
	if _, err := first.apply(t, false, map[string]map[string]any{handObserve: keepHand(true)}); err != nil {
		t.Errorf("初めての keep を断った: %v", err)
	}

	c := handKanban(t, 2)
	fix := map[string]any{"decision": "fix", "issue": map[string]any{"title": "直す", "repo": "example.com/owner/sample-site",
		"profile": "claude", "review": "off", "brief": "直す"}}
	out, err = c.apply(t, true, map[string]map[string]any{handObserve: fix}) // 上限は 0
	if err != nil || !strings.Contains(out, "次回（起動する上限）") || strings.Contains(out, "cos_hands") || c.stderr.Len() > 0 {
		t.Errorf("上限で keep に落ちた項目を名指した（%v）: %s%s", err, out, c.stderr)
	}
	for _, v := range []any{"true", 1, []any{}} {
		if _, err := c.apply(t, true, map[string]map[string]any{handObserve: keepHand(v)}); err == nil || !strings.Contains(err.Error(), "cos_hand は true か false") {
			t.Errorf("cos_hand %v を断らない: %v", v, err)
		}
	}
}
