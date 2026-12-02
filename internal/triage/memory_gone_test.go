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
	// kept の key は、collect の前に、この kanban の前の回の記録が keep にしたものとして置く（20 時間より前なので collect に出る）。
	setup := func(t *testing.T, kept ...string) (*ledger, string) {
		t.Helper()
		l := gapLedger(t, nil)
		l.memory = filepath.Join(t.TempDir(), "memory")
		if len(kept) > 0 {
			var items []any
			for _, k := range kept {
				items = append(items, map[string]any{"key": k, "decision": "keep", "reason": "待つ: T-0001"})
			}
			b, _ := json.Marshal(map[string]any{"goal": "前", "collected": "2026-11-01T00:00:00Z", "items": items})
			dir := filepath.Join(l.dir, "library", "triage")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "2026-11-01-T-0001.json"), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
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
		if recs, _ := filepath.Glob(filepath.Join(l.dir, "library", "triage", "*-"+id+".*")); len(recs) > 0 {
			t.Errorf("断ったのに記録を置いた: %v", recs)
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

	t.Run("前の回にこの kanban が keep にした memory も、消えていれば飛ばす", func(t *testing.T) {
		for _, dry := range []bool{true, false} {
			l, _ := setup(t, keyB)
			if err := os.Remove(filepath.Join(l.memory, "b.md")); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := runApply(l, id, 3, dry, l.now, &out); err != nil {
				t.Fatalf("dry-run %v: keep の記録のある消えた memory の判定で止まった（fix を当てようとした）: %v", dry, err)
			}
			var got record
			if dry {
				if err := json.Unmarshal(out.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
			} else {
				got, _ = readRecord(t, l)
			}
			if keys := recKeys(got); !slices.Equal(keys, []string{keyA}) || !slices.Equal(got.Skipped, []string{keyB}) {
				t.Errorf("dry-run %v: items %q・memory_skipped %q", dry, keys, got.Skipped)
			}
		}
	})

	// 変種: 課題を足さない close の判定も、keep の記録があれば前は黙って記録の項目に入った。
	t.Run("前の回にこの kanban が keep にした memory の close も、消えていれば飛ばす", func(t *testing.T) {
		l, lib := setup(t, keyA, keyB)
		dec, _ := json.Marshal(map[string]any{"goal": "g", "collected": "2026-11-24T00:00:00Z", "items": []any{
			map[string]any{"key": keyA, "decision": "close", "closing": "done", "reason": "済み"},
			map[string]any{"key": keyB, "decision": "close", "closing": "done", "reason": "済み"}}})
		if err := os.WriteFile(filepath.Join(lib, "decisions.json"), dec, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(l.memory, "b.md")); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := runApply(l, id, 3, false, l.now, &out); err != nil {
			t.Fatal(err)
		}
		got, _ := readRecord(t, l)
		if keys := recKeys(got); !slices.Equal(keys, []string{keyA}) || !slices.Equal(got.Skipped, []string{keyB}) {
			t.Errorf("items %q・memory_skipped %q", keys, got.Skipped)
		}
	})

	t.Run("memory の置き場が無いか読めなければ、飛ばさずに止まる", func(t *testing.T) {
		for _, place := range []string{"無い", "ファイル", "壊れた symlink"} {
			for _, dry := range []bool{true, false} {
				l, _ := setup(t)
				if err := os.RemoveAll(l.memory); err != nil {
					t.Fatal(err)
				}
				switch place {
				case "ファイル":
					if err := os.WriteFile(l.memory, []byte("x"), 0o644); err != nil {
						t.Fatal(err)
					}
				case "壊れた symlink":
					if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), l.memory); err != nil {
						t.Fatal(err)
					}
				}
				var out bytes.Buffer
				if err := runApply(l, id, 3, dry, l.now, &out); err == nil {
					t.Errorf("置き場が%s（dry-run %v）のに、memory の判定を全部飛ばして通った:\n%s", place, dry, out.String())
				}
				noRecord(t, l)
			}
		}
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

// ファイルの名前が違っても出どころ（from）が同じになる memory（`a b.md` と `a-b.md`）で、片方が消えたら、消えた方だけを飛ばし、
// 残った方を当てる。消えたかは collect の項目の file（置き場のファイルの名前）で照らす（A-0773 のレビュー 1 回目）。
// file を持たない前の collect の出力・from と合わない file・置き場の外を指す file は、飛ばさずに今までどおり止まる。
func TestApplySkipsGoneMemoryOfSameFrom(t *testing.T) {
	const id = "T-0900"
	bodies := map[string]string{"a b.md": "空白の名前の学び\n", "a-b.md": "ハイフンの名前の学び\n"}
	key := func(name string) string { return itemKey("demo", memoryFrom(name), "memory", bodies[name]) }
	// setup は 2 件を collect し、edit で items.json の項目を書き換えてから置き、2 件とも close と判定する。
	setup := func(t *testing.T, edit func(it map[string]any)) *ledger {
		t.Helper()
		l := gapLedger(t, nil)
		l.memory = filepath.Join(t.TempDir(), "memory")
		if err := os.MkdirAll(l.memory, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range bodies {
			if err := os.WriteFile(filepath.Join(l.memory, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var col bytes.Buffer
		if err := runCollect(l, 100, &col, nil); err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(col.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		items, _ := got["items"].([]any)
		if len(items) != 2 {
			t.Fatalf("collect の項目: %v", items)
		}
		for _, x := range items {
			if edit != nil {
				edit(x.(map[string]any))
			}
		}
		colb, _ := json.Marshal(got)
		dec, _ := json.Marshal(map[string]any{"goal": "g", "collected": "2026-11-24T00:00:00Z", "items": []any{
			map[string]any{"key": key("a b.md"), "decision": "close", "closing": "done", "reason": "済み"},
			map[string]any{"key": key("a-b.md"), "decision": "close", "closing": "done", "reason": "済み"}}})
		lib := filepath.Join(l.dir, "issues", id, "library")
		if err := os.MkdirAll(lib, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, b := range map[string][]byte{"items.json": colb, "decisions.json": dec} {
			if err := os.WriteFile(filepath.Join(lib, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return l
	}
	apply := func(t *testing.T, l *ledger) (map[string]any, error) {
		t.Helper()
		var out bytes.Buffer
		if err := runApply(l, id, 3, true, l.now, &out); err != nil {
			return nil, err
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got, nil
	}
	keysOf := func(got map[string]any) (items, skipped []string) {
		for _, x := range got["items"].([]any) {
			items = append(items, x.(map[string]any)["key"].(string))
		}
		for _, x := range asSlice(got["memory_skipped"]) {
			skipped = append(skipped, x.(string))
		}
		return items, skipped
	}
	for _, gone := range []string{"a b.md", "a-b.md"} {
		t.Run(gone+" が消えたら、それだけを飛ばす", func(t *testing.T) {
			l := setup(t, nil)
			if err := os.Remove(filepath.Join(l.memory, gone)); err != nil {
				t.Fatal(err)
			}
			got, err := apply(t, l)
			if err != nil {
				t.Fatalf("同じ出どころの別のファイルが残ると、消えた memory の判定で止まった: %v", err)
			}
			left := "a-b.md"
			if gone == left {
				left = "a b.md"
			}
			if items, skipped := keysOf(got); !slices.Equal(items, []string{key(left)}) || !slices.Equal(skipped, []string{key(gone)}) {
				t.Errorf("items %q・memory_skipped %q", items, skipped)
			}
		})
	}
	t.Run("片方が消え、もう片方が書き換わったら、止まる", func(t *testing.T) {
		l := setup(t, nil)
		if err := os.Remove(filepath.Join(l.memory, "a b.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(l.memory, "a-b.md"), []byte("書き換えた\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := apply(t, l); err == nil || !strings.Contains(err.Error(), "key が収集項目・記録に無い") {
			t.Fatalf("書き換わった memory の判定を断らない: %v", err)
		}
	})
	for name, edit := range map[string]func(map[string]any){
		"file の無い前の collect の出力": func(it map[string]any) { delete(it, "file") },
		"from と合わない file":        func(it map[string]any) { it["file"] = "other.md" },
		"置き場の外を指す file":          func(it map[string]any) { it["file"] = "../" + it["file"].(string) },
		"目録を指す file":             func(it map[string]any) { it["file"] = memoryIndex },
	} {
		t.Run(name+"では、消えても飛ばさずに止まる", func(t *testing.T) {
			l := setup(t, edit)
			if err := os.Remove(filepath.Join(l.memory, "a b.md")); err != nil {
				t.Fatal(err)
			}
			if _, err := apply(t, l); err == nil || !strings.Contains(err.Error(), "key が収集項目・記録に無い") {
				t.Fatalf("飛ばした: %v", err)
			}
		})
	}
}

func asSlice(v any) []any { s, _ := v.([]any); return s }
