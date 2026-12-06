package triage

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ledgercli "andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// closeKanban は、本物の kanban で、閉じる未担当の課題 T-0001 と、トリアージの課題 T-0002・T-0003 を持つ kanban を作る。
// 課題は repo を持たない（collect が main の commit を引かない）。
func closeKanban(t *testing.T) (*ledger, string) {
	t.Helper()
	f := ledgertest.NewFault(t)
	t.Setenv("HC_TERMINAL_ID", "t5")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte("#!/bin/sh\necho '{\"terminals\": []}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := filepath.Join(t.TempDir(), "sample-site")
	f.Kanban(root, "", nil, "init", "--root", root, "--prefix", "T")
	f.Kanban(root, "", nil, "config", "set", "chief_of_staff=t5")
	f.Kanban(root, "", nil, "add", "要らない課題")
	f.Kanban(root, "", nil, "add", "トリアージ")
	f.Kanban(root, "", nil, "add", "次のトリアージ")
	l := &ledger{cli: "kanban", root: root, slug: "sample-site", dir: filepath.Join(root, "kanban"), now: time.Now()}
	return l, itemKey("sample-site", "T-0001", "issue", "要らない課題")
}

// prepClose は、トリアージの課題 id に、今の collect の出力と、key を閉じる判定と、Chief of Staff の「閉じてよい」を置く。
func prepClose(t *testing.T, l *ledger, id, key, reason string) {
	t.Helper()
	var col bytes.Buffer
	if err := runCollect(l, 100, &col, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(col.String(), key) {
		t.Fatalf("collect が閉じる課題の key %s を出さない:\n%s", key, col.String())
	}
	dec, _ := json.Marshal(map[string]any{"goal": "未担当を減らす", "collected": "2026-12-06T00:00:00Z", "items": []any{
		map[string]any{"key": key, "decision": "close", "closing": "done", "reason": reason}}})
	ver, _ := json.Marshal(map[string]any{"verdicts": []any{
		map[string]any{"key": key, "verdict": "ok", "closing": "done", "reason": reason, "by": "terminal:t5", "at": "2026-12-06T00:00:00Z"}}})
	lib := filepath.Join(l.dir, "issues", id, "library")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"items.json": col.Bytes(), "decisions.json": dec, verdictFileName: ver} {
		if err := os.WriteFile(filepath.Join(lib, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func notedLines(t *testing.T, l *ledger, id string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(l.dir, "issues", id, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for ln := range strings.Lines(string(b)) {
		if strings.HasPrefix(ln, "不要（") {
			got = append(got, strings.TrimSpace(ln))
		}
	}
	return got
}

func issueStatus(t *testing.T, l *ledger, id string) string {
	t.Helper()
	issues, err := ledgercli.At(l.root).List()
	if err != nil {
		t.Fatal(err)
	}
	for _, is := range issues {
		if is.Str("id") == id {
			return is.Str("status")
		}
	}
	return ""
}

// 同じ kanban の2つの apply が同時に同じ課題を閉じても、「不要」の行は1つ。先の apply が記録を読んだあと、あとの apply を走らせる。
// あとの apply は kanban の鍵を待ち、先の apply が当て終えてから、閉じ終えた課題を閉じに来ずに断る。
func TestApplyCloseConcurrentNotedOnce(t *testing.T) {
	l, key := closeKanban(t)
	prepClose(t, l, "T-0002", key, "もう要らない")
	prepClose(t, l, "T-0003", key, "やはり要らない")
	waited := make(chan struct{}, 1)
	second := make(chan error, 1)
	var started atomic.Bool
	defer func(f func(*ledger), w func()) { afterInventory, applyWaiting = f, w }(afterInventory, applyWaiting)
	applyWaiting = func() { waited <- struct{}{} }
	afterInventory = func(*ledger) {
		if started.Swap(true) { // あとの apply の呼び出しは待たずに通す
			return
		}
		func() {
			go func() { second <- runApply(l, "T-0003", 100, false, time.Now(), io.Discard) }()
			select {
			case <-waited:
			case err := <-second:
				second <- err
				t.Error("あとの apply が、先の apply が当て終えるのを待たずに終えた")
			case <-time.After(30 * time.Second):
				t.Error("あとの apply が鍵を待たない")
			}
		}()
	}
	if err := runApply(l, "T-0002", 100, false, time.Now(), io.Discard); err != nil {
		t.Fatalf("先の apply が落ちた: %v", err)
	}
	// 断るのは当てる前の確かめ（課題が未担当の todo でない・key が今の未担当の項目でない）のどちらか
	if err := <-second; err == nil || (!strings.Contains(err.Error(), "close の対象が未担当の todo/queued でない") && !strings.Contains(err.Error(), "close 対象が現在の未担当項目でない")) {
		t.Errorf("あとの apply が、閉じ終えた課題を閉じに来たと断らない: %v", err)
	}
	if got := notedLines(t, l, "T-0001"); len(got) != 1 || issueStatus(t, l, "T-0001") != "done" {
		t.Errorf("同時に閉じた課題の「不要」の行が 1 つでないか、課題が done でない（%s）: %v", issueStatus(t, l, "T-0001"), got)
	}
}

// 同じ kanban の2つの apply が並んでも、別々の課題を閉じるなら、あとの apply は鍵を待ってから自分の課題を閉じる（鍵で断らない）。
func TestApplyCloseConcurrentOtherIssue(t *testing.T) {
	l, key := closeKanban(t)
	if _, err := l.kanban("", "add", "別の要らない課題"); err != nil {
		t.Fatal(err)
	}
	other := itemKey("sample-site", "T-0004", "issue", "別の要らない課題")
	prepClose(t, l, "T-0002", key, "もう要らない")
	prepClose(t, l, "T-0003", other, "これも要らない")
	waited := make(chan struct{}, 1)
	second := make(chan error, 1)
	var started atomic.Bool
	defer func(f func(*ledger), w func()) { afterInventory, applyWaiting = f, w }(afterInventory, applyWaiting)
	applyWaiting = func() { waited <- struct{}{} }
	afterInventory = func(*ledger) {
		if started.Swap(true) {
			return
		}
		go func() { second <- runApply(l, "T-0003", 100, false, time.Now(), io.Discard) }()
		select {
		case <-waited:
		case err := <-second:
			second <- err
			t.Error("あとの apply が、先の apply が当て終えるのを待たずに終えた")
		case <-time.After(30 * time.Second):
			t.Error("あとの apply が鍵を待たない")
		}
	}
	if err := runApply(l, "T-0002", 100, false, time.Now(), io.Discard); err != nil {
		t.Fatalf("先の apply が落ちた: %v", err)
	}
	if err := <-second; err != nil {
		t.Fatalf("鍵を待ったあとの apply が、別の課題を閉じずに落ちた: %v", err)
	}
	for _, id := range []string{"T-0001", "T-0004"} {
		if got := notedLines(t, l, id); len(got) != 1 || issueStatus(t, l, id) != "done" {
			t.Errorf("課題 %s の「不要」の行が 1 つでないか、done でない（%s）: %v", id, issueStatus(t, l, id), got)
		}
	}
}

// 止まった回のあと閉じ直した課題を、開き直して別の理由で閉じると、新しい「不要」の行も報告に残る（閉じ終えた課題の印は消す。残すと、
// 古い行を理由に新しい行を足さない）。閉じた key は記録で仕分け済みになるので、開き直した課題はタイトルを変えて新しい key で出る。
func TestApplyCloseAfterReopenNotesNewReason(t *testing.T) {
	l, key := closeKanban(t)
	// 止まった回: 報告に行を足し、印を残したまま、kanban done の前で止まった形
	stopped := item{"key": key, "decision": "close", "reason": "止まった回の理由"}
	if err := l.writeClosingMark("T-0009", "2026-12-01", stopped); err != nil {
		t.Fatal(err)
	}
	if _, err := l.kanban(closeNote("T-0009", "2026-12-01", stopped), "report", "T-0001", "--append"); err != nil {
		t.Fatal(err)
	}
	prepClose(t, l, "T-0002", key, "もう要らない")
	if err := runApply(l, "T-0002", 100, false, time.Now(), io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := notedLines(t, l, "T-0001"); len(got) != 1 || issueStatus(t, l, "T-0001") != "done" {
		t.Fatalf("閉じ直した課題の「不要」の行が 1 つでないか、課題が done でない: %v", got)
	}
	if ents, _ := os.ReadDir(closingDir(l)); len(ents) != 0 {
		t.Errorf("閉じ終えた課題の印が残る: %v", ents)
	}
	if _, err := l.kanban("", "set", "T-0001", "status=todo", "title=要らない課題（開き直し）"); err != nil {
		t.Fatal(err)
	}
	prepClose(t, l, "T-0003", itemKey("sample-site", "T-0001", "issue", "要らない課題（開き直し）"), "別の理由で要らない")
	if err := runApply(l, "T-0003", 100, false, time.Now(), io.Discard); err != nil {
		t.Fatal(err)
	}
	got := notedLines(t, l, "T-0001")
	if len(got) != 2 || !strings.Contains(got[1], "別の理由で要らない") {
		t.Errorf("開き直して別の理由で閉じた行が報告に残らない: %v", got)
	}
}

// 前のバージョンの apply は decisions.json の上の段のキーを記録に写した。上の段に closing_issue を持つ前の記録があっても、
// 記録と印を読めて、collect が続き、その値を止まった回の印と読まない（印は記録の外に置くので、記録の上の段のキーは読まない）。
// 変種: 値が文字列・null・数・形の崩れた object・印の形をした object（報告に在る行を指す）。
func TestOldRecordClosingIssueKeyIgnored(t *testing.T) {
	note := "不要（T-0008・2026-11-01）: 前の値\n"
	for _, v := range []string{`"metadata"`, `null`, `3`, `{"key": "x"}`, `{"key": "sample-site:T-0001:issue:` + strings.Repeat("0", 40) + `", "note": "` + strings.TrimSuffix(note, "\n") + `\n"}`} {
		l, key := closeKanban(t)
		p := filepath.Join(l.dir, "library", "triage", "2026-11-01-T-0008.json")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(`{"goal": "g", "closing_issue": `+v+`, "items": []}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := collectedKeys(t, l); !strings.Contains(strings.Join(got, " "), key) {
			t.Errorf("上の段に %s を持つ前の記録があると、collect が閉じる課題の key を出さない: %v", v, got)
		}
		if marks, err := l.closingMarks(); err != nil || len(marks) != 0 {
			t.Errorf("前の記録の上の段の %s を印と読む: %v %v", v, marks, err)
		}
		// 報告に同じ行が在っても、前の記録の値を理由に行を足さずに閉じない
		if _, err := l.kanban(note, "report", "T-0001"); err != nil {
			t.Fatal(err)
		}
		prepClose(t, l, "T-0002", key, "もう要らない")
		if err := runApply(l, "T-0002", 100, false, time.Now(), io.Discard); err != nil {
			t.Fatalf("上の段に %s を持つ前の記録があると apply が落ちる: %v", v, err)
		}
		if got := notedLines(t, l, "T-0001"); len(got) != 2 {
			t.Errorf("上の段に %s を持つ前の記録を印と読み、行を足さない: %v", v, got)
		}
	}
}

// 印の置き場の印が読めなければ（JSON でない・object でない・key が不正・行が空）、止まった回の行を照らせないので断る。
// 置き場が無ければ印は無く、.json でないファイルは読まない。
func TestClosingMarksRefuseBroken(t *testing.T) {
	good := `{"key": "sample-site:T-0001:issue:` + strings.Repeat("0", 40) + `", "note": "不要\n"}`
	for _, body := range []string{`{`, `"x"`, `{"key": "x", "note": "不要\n"}`, `{"key": "sample-site:T-0001:issue:` + strings.Repeat("0", 40) + `"}`} {
		dir := t.TempDir()
		l := &ledger{root: dir, slug: "sample-site", dir: filepath.Join(dir, "kanban")}
		if marks, err := l.closingMarks(); err != nil || len(marks) != 0 {
			t.Fatalf("置き場が無いのに印を読むか断る: %v %v", marks, err)
		}
		if err := os.MkdirAll(closingDir(l), 0o755); err != nil {
			t.Fatal(err)
		}
		for name, b := range map[string]string{"a.json": good, "notes.txt": "x", "b.json": body} {
			if err := os.WriteFile(filepath.Join(closingDir(l), name), []byte(b), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := l.closingMarks(); err == nil || !strings.Contains(err.Error(), "b.json") {
			t.Errorf("印 %s を断らない: %v", body, err)
		}
		if err := os.Remove(filepath.Join(closingDir(l), "b.json")); err != nil {
			t.Fatal(err)
		}
		if marks, err := l.closingMarks(); err != nil || len(marks["T-0001"]) != 1 {
			t.Errorf("読める印と .json でないファイルだけなら、印を 1 つ読む: %v %v", marks, err)
		}
	}
}
