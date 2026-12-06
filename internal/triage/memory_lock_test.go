package triage

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"andon/internal/flock"
)

// memory はセルの全部の kanban が共有する。2つの kanban の apply が同時に走っても、同じ memory を両方が当てない。
// 先の apply が memory を読んでから当て終えるまで、あとの apply は memory の置き場の鍵を待ち、先の apply が消した
// memory を消えたものとして飛ばす（skipGoneMemory）。
func TestApplyWaitsForOtherApplyOnSharedMemory(t *testing.T) {
	const id = "T-0900"
	bodyA, bodyB := "a の学び（T-0001）\n", "b の学び（T-0002）\n"
	keyA := itemKey("demo", "a", "memory", bodyA)
	keyB := itemKey("demo", "b", "memory", bodyB)
	mem := filepath.Join(t.TempDir(), "memory")
	if err := os.MkdirAll(mem, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"a.md": bodyA, "b.md": bodyB, memoryIndex: "- [A](a.md) — a\n- [B](b.md) — b\n"} {
		if err := os.WriteFile(filepath.Join(mem, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// prepare は kanban を1つ作り、共有の memory を collect して、a を閉じる判定を置く（b は判定しない）
	prepare := func() *ledger {
		l := gapLedger(t, nil)
		l.memory = mem
		var col bytes.Buffer
		if err := runCollect(l, 100, &col, nil); err != nil {
			t.Fatal(err)
		}
		lib := filepath.Join(l.dir, "issues", id, "library")
		if err := os.MkdirAll(lib, 0o755); err != nil {
			t.Fatal(err)
		}
		dec, _ := json.Marshal(map[string]any{"goal": "g", "collected": "2026-11-24T00:00:00Z", "items": []any{
			map[string]any{"key": keyA, "decision": "close", "closing": "done", "reason": "済み: 元の項目 " + keyB + " の仕分けに任せた"},
		}})
		for name, b := range map[string][]byte{"items.json": col.Bytes(), "decisions.json": dec} {
			if err := os.WriteFile(filepath.Join(lib, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return l
	}
	first, second := prepare(), prepare()

	type record struct {
		Items []struct {
			Key string `json:"key"`
		} `json:"items"`
		Skipped []string `json:"memory_skipped"`
	}
	readRecord := func(l *ledger) record {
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
		return rec
	}

	// 先の apply が memory を読んだ直後に、あとの apply を走らせ、あとの apply が鍵を待つと言うか、終わるまで待つ
	secondDone := make(chan error, 1)
	secondWaits := make(chan struct{}, 1)
	var held, ranInside bool
	called := false
	t.Cleanup(func() { afterInventory, memoryWaiting = func(*ledger) {}, func() {} })
	memoryWaiting = func() { secondWaits <- struct{}{} }
	var waitNote bytes.Buffer
	second.stderr = &waitNote
	afterInventory = func(l *ledger) {
		if l != first || called {
			return
		}
		called = true
		unlock, err := flock.TryLock(filepath.Join(mem, memoryLock))
		if errors.Is(err, flock.ErrBusy) {
			held = true
		} else if err == nil {
			unlock()
		}
		go func() {
			var out bytes.Buffer
			secondDone <- runApply(second, id, 3, false, second.now, &out)
		}()
		select {
		case err := <-secondDone:
			ranInside = true
			secondDone <- err
		case <-secondWaits:
		}
	}
	var out bytes.Buffer
	if err := runApply(first, id, 3, false, first.now, &out); err != nil {
		t.Fatalf("先の apply: %v", err)
	}
	if err := <-secondDone; err != nil {
		t.Fatalf("あとの apply: %v", err)
	}
	if !called {
		t.Fatal("先の apply が memory を読んだ所を通らなかった")
	}
	if !held {
		t.Error("先の apply が memory を読んだとき、memory の置き場の鍵を持っていない")
	}
	if ranInside {
		t.Error("あとの apply が、先の apply が memory を当て終える前に終わった")
	}
	if want := "andon triage: ほかの andon triage apply が memory を当て終えるのを待つ（同じ memory を両方が当てないため）\n"; waitNote.String() != want {
		t.Errorf("あとの apply の待つ知らせ: %q want %q", waitNote.String(), want)
	}
	if rec := readRecord(first); len(rec.Items) != 1 || rec.Items[0].Key != keyA || len(rec.Skipped) != 0 {
		t.Errorf("先の apply の記録: %+v（a を当てたはず）", rec)
	}
	if rec := readRecord(second); len(rec.Items) != 0 || !slices.Equal(rec.Skipped, []string{keyA}) {
		t.Errorf("あとの apply の記録: %+v（先の apply が消した a を飛ばしたはず）", rec)
	}
	if _, err := os.Stat(filepath.Join(mem, "a.md")); !os.IsNotExist(err) {
		t.Errorf("当てた memory a が残った: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(mem, memoryIndex)); string(b) != "- [B](b.md) — b\n" {
		t.Errorf("目録: %q", b)
	}
	// 鍵のファイルは memory の項目にならない
	files, err := MemoryFiles(mem)
	if err != nil || len(files) != 1 || files[0].Name() != "b.md" {
		t.Errorf("memory のファイル: %v %v", files, err)
	}
}
