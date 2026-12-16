package dispatcher

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"andon/internal/ledger"
)

const pruneKanban = `#!/bin/sh
d=$FAKE_KANBAN
case $1 in
  tick) echo "(nothing due)" ;;
  list) cat "$d/list.json" ;;
  ready) echo '[]' ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

// 根拠の出来事: 控えの reviewers は 1,083 行（380 KB）で、そのうち 1,080 行は元の課題が done だった。控えは巡ごとに丸ごと
// 書き直すので、片付いた課題の行が書く量を増やし続けた。巡（Pass）は、元の課題が done の行を消して控えを書く。
// 元の課題が doing の行と、一覧に無い課題の行は残す（dispatcher.md §2.1.1 の 5h）。下の行は今の控えの行の形を写した。
func TestPassPrunesDoneReviewers(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"kanban": pruneKanban, "hc": tickHc} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"cos": "", "list.json": `[
  {"id": "A-0012", "status": "done", "profile": "claude"},
  {"id": "A-0012-r1", "status": "done", "parent": "A-0012", "profile": "codex-review"},
  {"id": "A-0013", "status": "doing", "profile": "claude"},
  {"id": "A-0014", "status": "review", "profile": "claude"}
]`} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_KANBAN", d)
	t.Setenv("XDG_STATE_HOME", filepath.Join(d, "state"))
	ws := filepath.Join(d, "ws")
	t.Setenv("ANDON_WORKSPACE", ws)
	led := filepath.Join(ws, "projects", "sample-site", "kanban")
	if err := os.MkdirAll(led, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(led, "config.yaml"), []byte("chief_of_staff: t6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const sha1, sha2, sha3 = "3f4cfbb6d12105c640a119df07e3517855ca48f6", "98f175bb014c968e310332d4cd6411d8089ac264", "6c4ac9170e381baff10dc9252b579b28f3899ab1"
	st, _, err := LoadState("sample-site")
	if err != nil {
		t.Fatal(err)
	}
	st.Reviewers = map[string]Reviewer{
		"A-0012@" + sha1: {Issue: "A-0012", Commit: sha1, Round: 1, ReviewerIssue: "A-0012-r1", Address: "t4ab", Started: true, Row: 412},
		"A-0012@" + sha2: {Issue: "A-0012", Commit: sha2, Round: 2, Skipped: "review_rounds（2）を超えた", OverLimit: 2, Row: 430},
		"A-0013@" + sha3: {Issue: "A-0013", Commit: sha3, Round: 1, ReviewerIssue: "A-0013-r1", Address: "t4ac", Started: true, Row: 501},
		"A-0014@" + sha3: {Issue: "A-0014", Commit: sha3, Round: 1, ReviewerIssue: "A-0014-r1", Started: true, Row: 502},
		"A-0009@" + sha1: {Issue: "A-0009", Commit: sha1, Round: 1, Failed: "fetch", Attempts: 1, Row: 3},
	}
	if err := st.Save("sample-site"); err != nil {
		t.Fatal(err)
	}
	var logb bytes.Buffer
	(&Dispatcher{WS: ws, Log: &logb}).Pass("")
	back, _, err := LoadState("sample-site")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for k := range back.Reviewers {
		got = append(got, k)
	}
	slices.Sort(got)
	want := []string{"A-0009@" + sha1, "A-0013@" + sha3, "A-0014@" + sha3}
	if !slices.Equal(got, want) {
		t.Fatalf("巡のあとの控えの reviewers = %q（want %q。元の課題が done の行だけを消す）\nlog:\n%s", got, want, logb.String())
	}
	if r := back.Reviewers["A-0013@"+sha3]; r.ReviewerIssue != "A-0013-r1" || !r.Started || r.Row != 501 {
		t.Errorf("残した行の中身が変わった: %+v", r)
	}
}

func TestPruneReviewers(t *testing.T) {
	rs := map[string]Reviewer{"S-1@a": {}, "S-1@b": {}, "S-2@a": {}, "S-3@a": {}}
	tasks := []ledger.Issue{{"id": "S-1", "status": "done"}, {"id": "S-2", "status": "doing"}}
	if n := PruneReviewers(rs, tasks); n != 2 {
		t.Errorf("消した数 = %d（want 2）", n)
	}
	if _, ok := rs["S-2@a"]; !ok || len(rs) != 2 {
		t.Errorf("残った行 = %v（want S-2@a・S-3@a）", rs)
	}
	if n := PruneReviewers(rs, nil); n != 0 || len(rs) != 2 {
		t.Errorf("課題の一覧が空の巡で行を消した: %v", rs)
	}
}
