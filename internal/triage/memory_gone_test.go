package triage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// プロジェクトが複数あるセルでは、どの kanban のトリアージもセルの memory の全件を拾う。先に当てた kanban が memory を消すと、
// あとの kanban の apply は、集めたあとに置き場から消えた memory の判定を飛ばして残りを当てる（ADR-0069 決めたこと 4・受け入れ条件 5）。
// 消えずに中身が書き換わった memory は、今までどおり何も書かずに止まる（受け入れ条件 6）。
// 偽の kanban の CLI は list と show のほかを打たれると落ちるので、飛ばした fix が課題を足そうとすれば apply が落ちる。
func TestApplySkipsMemoryGoneAfterCollect(t *testing.T) {
	const id = "T-0900"
	bodyA, bodyB := "a の学び（T-0001）\n", "b の学び（T-0002）\n"
	index := "- [A](a.md) — a\n- [B](b.md) — b\n"
	keyA := itemKey("demo", "a", "memory", bodyA)
	keyB := itemKey("demo", "b", "memory", bodyB)
	// setup は memory を 2 件置いて collect し、collect の出力を items.json に置き、a は閉じ（理由に b の key を引く）、b は fix と判定する。
	setup := func(t *testing.T) (*ledger, string) {
		t.Helper()
		l := gapLedger(t, nil)
		l.memory = filepath.Join(t.TempDir(), "memory")
		for name, body := range map[string]string{"a.md": bodyA, "b.md": bodyB, memoryIndex: index} {
			if err := os.MkdirAll(l.memory, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(l.memory, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var col bytes.Buffer
		if err := runCollect(l, 100, &col, nil); err != nil {
			t.Fatal(err)
		}
		var got Collected
		if err := json.Unmarshal(col.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, it := range got.Items {
			keys = append(keys, it.Key)
		}
		slices.Sort(keys)
		if want := []string{keyA, keyB}; !slices.Equal(keys, want) {
			t.Fatalf("collect の項目: %q want %q", keys, want)
		}
		lib := filepath.Join(l.dir, "issues", id, "library")
		if err := os.MkdirAll(lib, 0o755); err != nil {
			t.Fatal(err)
		}
		dec, _ := json.Marshal(map[string]any{"goal": "g", "collected": "2026-11-24T00:00:00Z", "items": []any{
			map[string]any{"key": keyA, "decision": "close", "closing": "done", "reason": "済み: 元の項目 " + keyB + " の仕分けに任せた"},
			map[string]any{"key": keyB, "decision": "fix", "reason": "直せる",
				"issue": map[string]any{"title": "b を直す", "repo": "example.invalid/me/app", "profile": "claude", "review": "off", "brief": "b の学び"}},
		}})
		for name, b := range map[string][]byte{"items.json": col.Bytes(), "decisions.json": dec} {
			if err := os.WriteFile(filepath.Join(lib, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return l, lib
	}
	type record struct {
		Items []struct {
			Key  string `json:"key"`
			Text string `json:"text"`
		} `json:"items"`
		Skipped []string `json:"memory_skipped"`
	}
	readRecord := func(t *testing.T, l *ledger) (record, string) {
		t.Helper()
		recs, _ := filepath.Glob(filepath.Join(l.dir, "library", "triage", "*-"+id+".json"))
		if len(recs) != 1 {
			t.Fatalf("記録: %v", recs)
		}
		b, err := os.ReadFile(recs[0])
		if err != nil {
			t.Fatal(err)
		}
		var rec record
		if err := json.Unmarshal(b, &rec); err != nil {
			t.Fatal(err)
		}
		md, err := os.ReadFile(strings.TrimSuffix(recs[0], ".json") + ".md")
		if err != nil {
			t.Fatal(err)
		}
		return rec, string(md)
	}
	recKeys := func(rec record) []string {
		var got []string
		for _, it := range rec.Items {
			got = append(got, it.Key)
		}
		return got
	}
	noRecord := func(t *testing.T, l *ledger) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(l.dir, "library", "triage")); err == nil {
			t.Error("断ったのに記録の置き場を作った")
		}
	}
	exists := func(t *testing.T, l *ledger, name string) bool {
		t.Helper()
		_, err := os.Stat(filepath.Join(l.memory, name))
		return err == nil
	}

	t.Run("1 件消えたら、残った 1 件を当てて消え、消えた 1 件を記録に残す", func(t *testing.T) {
		l, _ := setup(t)
		if err := os.Remove(filepath.Join(l.memory, "b.md")); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := runApply(l, id, 3, false, l.now, &out); err != nil {
			t.Fatalf("消えた memory の判定で止まった: %v", err)
		}
		if exists(t, l, "a.md") {
			t.Error("当てた memory a のファイルが残った")
		}
		if b, _ := os.ReadFile(filepath.Join(l.memory, memoryIndex)); string(b) != "- [B](b.md) — b\n" {
			t.Errorf("目録: %q", b)
		}
		rec, md := readRecord(t, l)
		if got := recKeys(rec); !slices.Equal(got, []string{keyA}) {
			t.Errorf("記録の項目: %q want %q（飛ばした判定は項目に入れない）", got, []string{keyA})
		}
		if rec.Items[0].Text != bodyA {
			t.Errorf("当てた memory の本文: %q", rec.Items[0].Text)
		}
		if !slices.Equal(rec.Skipped, []string{keyB}) {
			t.Errorf("記録の memory_skipped: %q want %q", rec.Skipped, []string{keyB})
		}
		if !strings.Contains(md, "## "+memorySkipped+"\n") || !strings.Contains(md, keyB) || out.String() != md {
			t.Errorf("要約に飛ばした key が無い:\n%s", md)
		}
		if strings.Contains(md, "b を直す") {
			t.Errorf("飛ばした fix が要約の直すに出た:\n%s", md)
		}
	})

	t.Run("dry-run も飛ばし、飛ばした key を出す", func(t *testing.T) {
		l, _ := setup(t)
		if err := os.Remove(filepath.Join(l.memory, "b.md")); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := runApply(l, id, 3, true, l.now, &out); err != nil {
			t.Fatalf("dry-run が消えた memory の判定で止まった: %v", err)
		}
		var got record
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if keys := recKeys(got); !slices.Equal(keys, []string{keyA}) || !slices.Equal(got.Skipped, []string{keyB}) {
			t.Errorf("dry-run の items: %q・memory_skipped: %q", keys, got.Skipped)
		}
		if !exists(t, l, "a.md") {
			t.Error("dry-run が memory を消した")
		}
		noRecord(t, l)
	})

	t.Run("2 件とも消えても通る", func(t *testing.T) {
		for _, dry := range []bool{true, false} {
			l, _ := setup(t)
			for _, name := range []string{"a.md", "b.md"} {
				if err := os.Remove(filepath.Join(l.memory, name)); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			if err := runApply(l, id, 3, dry, l.now, &out); err != nil {
				t.Fatalf("dry-run %v: 2 件とも消えた memory の判定で止まった: %v", dry, err)
			}
			want := []string{keyA, keyB}
			var got record
			if dry {
				if err := json.Unmarshal(out.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
			} else {
				got, _ = readRecord(t, l)
			}
			if len(got.Items) != 0 || !slices.Equal(got.Skipped, want) {
				t.Errorf("dry-run %v: items %q・memory_skipped %q want %q", dry, recKeys(got), got.Skipped, want)
			}
		}
	})

	t.Run("消えずに書き換わったら、今までどおり何も書かずに止まる", func(t *testing.T) {
		for _, dry := range []bool{true, false} {
			l, _ := setup(t)
			if err := os.WriteFile(filepath.Join(l.memory, "b.md"), []byte(bodyB+"足した学び\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err := runApply(l, id, 3, dry, l.now, &out)
			if err == nil || !strings.Contains(err.Error(), "key が収集項目・記録に無い") {
				t.Fatalf("dry-run %v: 書き換わった memory の判定を断らない: %v", dry, err)
			}
			if !exists(t, l, "a.md") || !exists(t, l, "b.md") {
				t.Errorf("dry-run %v: 断ったのに memory を消した", dry)
			}
			if b, _ := os.ReadFile(filepath.Join(l.memory, memoryIndex)); string(b) != index {
				t.Errorf("dry-run %v: 断ったのに目録を書き換えた: %q", dry, b)
			}
			noRecord(t, l)
		}
	})

	t.Run("消えたあと同じ名前で別の中身が置かれたら、止まる", func(t *testing.T) {
		l, _ := setup(t)
		if err := os.Remove(filepath.Join(l.memory, "b.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(l.memory, "b.md"), []byte("新しい b の学び\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := runApply(l, id, 3, false, l.now, &out); err == nil || !strings.Contains(err.Error(), "key が収集項目・記録に無い") {
			t.Fatalf("同じ出どころの memory が在るのに飛ばした: %v", err)
		}
		noRecord(t, l)
	})

	t.Run("collect の出していない memory の key は、置き場に無くても飛ばさずに止まる", func(t *testing.T) {
		l, lib := setup(t)
		other := itemKey("demo", "c", "memory", "c の学び\n")
		dec, _ := json.Marshal(map[string]any{"goal": "g", "collected": "2026-11-24T00:00:00Z", "items": []any{
			map[string]any{"key": other, "decision": "close", "closing": "done", "reason": "済み"}}})
		if err := os.WriteFile(filepath.Join(lib, "decisions.json"), dec, 0o644); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := runApply(l, id, 3, false, l.now, &out); err == nil || !strings.Contains(err.Error(), "key が収集項目・記録に無い") {
			t.Fatalf("collect の出していない key を飛ばした: %v", err)
		}
		noRecord(t, l)
	})
}
