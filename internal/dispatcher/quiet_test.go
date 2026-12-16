package dispatcher

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// quietKanban は一覧を list.json から返す偽の kanban。
const quietKanban = `#!/bin/sh
d=$FAKE_KANBAN
echo "kanban $*" >> "$d/calls"
case $1 in
  tick) echo "(nothing due)" ;;
  list) cat "$d/list.json" ;;
  ready) echo '[]' ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

// quietHc は Chief of Staff（t6）を idle、ほかの端末（返したレビュアー）を working と答える偽の hc。
const quietHc = `#!/bin/sh
d=$FAKE_KANBAN
echo "hc $*" >> "$d/calls"
[ "$1" = ls ] && { [ -e "$d/ls" ] && cat "$d/ls" && exit 0; exit 1; }
[ "$1" = get ] && [ "$2" = t6 ] && { echo '{"state":"live","status":{"state":"idle"},"labels":{}}'; exit 0; }
[ "$1" = get ] && { echo '{"state":"live","status":{"state":"working"},"labels":{}}'; exit 0; }
exit 0
`

// quietAndon は andon issue merge と settle に「何もしない」を返す偽の andon。
const quietAndon = `#!/bin/sh
d=$FAKE_KANBAN
echo "andon $*" >> "$d/calls"
[ "$2" = merge ] && [ -e "$d/slow" ] && sleep "$(cat "$d/slow")"
[ "$2" = merge ] && [ "$3" = S-0001 ] && [ -e "$d/hook" ] && cp "$d/hook" "$MERGE_RECORD"
[ "$2" = merge ] && [ "$3" = S-0001 ] && [ -e "$d/settlehook" ] && cp "$d/settlehook" "$SETTLE_RECORD"
[ "$2" = merge ] && [ -e "$d/mergefail" ] && { echo "lock を取れない" >&2; exit 1; }
[ "$2" = merge ] && [ -e "$d/mergegarbage" ] && { echo "読めない出力"; exit 0; }
echo '{"issue":"'"$3"'","state":"skip","auto":false,"log":[],"notify":[]}'
`

type quietCell struct {
	t    *testing.T
	d    string
	led  string
	c    *Dispatcher
	logb *bytes.Buffer
	n    int
}

// newQuietCell は、PR を持つ review の課題を n 本（merge: person の needs_human でオーナーのマージ待ち）と、そのレビュアーの課題を
// n 本（報告を返して 1 時間たち、端末は working のまま）置いた kanban を作る。merge と settle の記録は、どちらも今 PR を聞いた形。
func newQuietCell(t *testing.T, n int) *quietCell {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"kanban": quietKanban, "hc": quietHc, "andon": quietAndon} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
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
	var list []map[string]string
	var rows bytes.Buffer
	back := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	merging, settled := map[string]contract.Merging{}, map[string]contract.Settled{}
	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	for i := 1; i <= n; i++ {
		id, rev := fmt.Sprintf("S-%04d", i), fmt.Sprintf("S-%04d-r1", i)
		pr, sha := fmt.Sprintf("https://github.com/example/app/pull/%d", i), fmt.Sprintf("%040x", i)
		list = append(list,
			map[string]string{"id": id, "status": "review", "profile": "claude", "repo": "github.com/example/app", "agent": fmt.Sprintf("t8%02d", i)},
			map[string]string{"id": rev, "status": "review", "profile": "codex-review", "parent": id, "repo": "github.com/example/app", "agent": fmt.Sprintf("t9%02d", i)})
		fmt.Fprintf(&rows, `{"at":%q,"by":"terminal:t8%02d","id":%q,"change":{"status":"review"}}`+"\n", back, i, id)
		fmt.Fprintf(&rows, `{"at":%q,"by":"terminal:t9%02d","id":%q,"change":{"status":"review"}}`+"\n", back, i, rev)
		lib := filepath.Join(led, "issues", id, "library")
		if err := os.MkdirAll(lib, 0o755); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]any{"commit": sha, "pr": pr})
		if err := os.WriteFile(filepath.Join(lib, "report.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		merging[id] = contract.Merging{Row: 2*i - 1, Sha: sha, Decision: "needs_human", Polled: now}
		settled[id] = contract.Settled{PR: pr, Commit: sha, At: now}
	}
	c := &quietCell{t: t, d: d, led: led, logb: &bytes.Buffer{}, n: n}
	c.write(filepath.Join(d, "list.json"), list)
	if err := os.WriteFile(filepath.Join(led, "log.jsonl"), rows.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(MergePath("sample-site")), 0o755); err != nil {
		t.Fatal(err)
	}
	c.write(MergePath("sample-site"), merging)
	c.write(SettlePath("sample-site"), settled)
	c.c = &Dispatcher{WS: ws, Log: c.logb, Andon: filepath.Join(bin, "andon")}
	return c
}

func (c *quietCell) write(path string, v any) {
	c.t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		c.t.Fatal(err)
	}
}

// pass は 1 巡を回し、その巡に打った merge・settle・レビュアーの端末の hc get の数を返す。
func (c *quietCell) pass() (merge, settle, look int) {
	c.t.Helper()
	calls := filepath.Join(c.d, "calls")
	if err := os.Remove(calls); err != nil && !os.IsNotExist(err) {
		c.t.Fatal(err)
	}
	c.c.Pass("")
	b, err := os.ReadFile(calls)
	if err != nil && !os.IsNotExist(err) {
		c.t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(l, "andon issue merge "):
			merge++
		case strings.HasPrefix(l, "andon issue settle "):
			settle++
		case strings.HasPrefix(l, "hc get t9"):
			look++
		}
	}
	return merge, settle, look
}

// age は merge と settle の記録の PR を聞いた時刻を d だけ昔にする（窓が過ぎた形）。
func (c *quietCell) age(d time.Duration) {
	c.t.Helper()
	at := time.Now().UTC().Add(-d).Format("2006-01-02T15:04:05Z")
	merging, settled := map[string]contract.Merging{}, map[string]contract.Settled{}
	for _, x := range []struct {
		path string
		v    any
	}{{MergePath("sample-site"), &merging}, {SettlePath("sample-site"), &settled}} {
		b, err := os.ReadFile(x.path)
		if err != nil {
			c.t.Fatal(err)
		}
		if err := json.Unmarshal(b, x.v); err != nil {
			c.t.Fatal(err)
		}
	}
	for id, w := range merging {
		w.Polled = at
		merging[id] = w
	}
	for id, w := range settled {
		w.At = at
		settled[id] = w
	}
	c.write(MergePath("sample-site"), merging)
	c.write(SettlePath("sample-site"), settled)
}

// 根拠の出来事: dispatcher の CPU は、review に残る課題の数につれて 0.13 コアから 0.67 コアまで増えた（12-13 は日の CPU の 45%）。
// 巡は 5 秒ごとで、PR を持つ課題ごとに andon issue merge と settle を、返したレビュアーごとに hc get を、毎巡打っていた。
// merge と settle は GitHub に 1 分に 1 回しか聞かないのに、打つたびに kanban の一覧と log.jsonl の全行を読む。
// 直したあとは、打っても答えが変わらない間（merge は判定を決めたあと log.jsonl が動かず PR を聞いてから 1 分の間、settle は
// 記録の PR と commit が同じで聞いてから 1 分の間）は打たず、レビュアーの端末は 1 分に 1 回だけ見る（dispatcher.md §2.1.1 の 5a・5）。
// 課題の数が同じ巡を続けて回し、2 巡目からは課題の数によらず 0 回になることと、log.jsonl が動くか 1 分たてばまた打つことを見る。
func TestPassQuietPerIssue(t *testing.T) {
	const n = 6
	c := newQuietCell(t, n)
	// 1 巡目: merge は前に打った印が無いので打つ。settle は記録の at が今なので打たない。レビュアーの端末は初めてなので見る
	if m, s, l := c.pass(); m != n || s != 0 || l != n {
		t.Fatalf("1 巡目に打った数 = merge %d・settle %d・hc get %d（want %d・0・%d）\nlog:\n%s", m, s, l, n, n, c.logb.String())
	}
	// 2 巡目: 何も動いていないので、課題の数によらず 0 回
	for i := 0; i < 2; i++ {
		if m, s, l := c.pass(); m != 0 || s != 0 || l != 0 {
			t.Fatalf("動きの無い巡に打った数 = merge %d・settle %d・hc get %d（want 0・0・0。前は巡ごとに %d・%d・%d）", m, s, l, n, n, n)
		}
	}
	// log.jsonl が動いたら（止め・問い・報告は kanban の CLI が書く）、merge を打ち直す。settle は記録の窓の中なので打たない
	f, err := os.OpenFile(filepath.Join(c.led, "log.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(f, `{"at":%q,"by":"terminal:t6","id":"S-0001","change":{"hold":"S-0099"}}`+"\n", time.Now().UTC().Format(time.RFC3339))
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if m, s, _ := c.pass(); m != n || s != 0 {
		t.Fatalf("log.jsonl が動いた巡に打った数 = merge %d・settle %d（want %d・0）", m, s, n)
	}
	if m, _, _ := c.pass(); m != 0 {
		t.Fatalf("log.jsonl が止まった次の巡に merge を %d 回打った（want 0）", m)
	}
	// 1 分たてば、merge と settle は GitHub に聞くので打つ
	c.age(2 * time.Minute)
	if m, s, _ := c.pass(); m != n || s != n {
		t.Fatalf("PR を聞いてから 1 分たった巡に打った数 = merge %d・settle %d（want %d・%d）", m, s, n, n)
	}
}

// 変種: 記録が読めない（壊れた JSON・無い）巡は、打たずに済むと決めず、今までどおり課題ごとに打つ。
func TestPassQuietUnreadableRecords(t *testing.T) {
	const n = 3
	for _, name := range []string{"broken", "missing"} {
		t.Run(name, func(t *testing.T) {
			c := newQuietCell(t, n)
			for _, p := range []string{MergePath("sample-site"), SettlePath("sample-site")} {
				var err error
				if name == "broken" {
					err = os.WriteFile(p, []byte("{"), 0o644)
				} else {
					err = os.Remove(p)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i < 2; i++ {
				if m, s, _ := c.pass(); m != n || s != n {
					t.Fatalf("%d 巡目に打った数 = merge %d・settle %d（want %d・%d）", i+1, m, s, n, n)
				}
			}
		})
	}
}

func TestSettleQuiet(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	const pr, repo = "https://github.com/example/app/pull/7", "github.com/example/app"
	rep := &contract.Report{PR: pr, Commit: "c1"}
	w := contract.Settled{PR: pr, Commit: "c1", At: "2026-12-16T11:59:30Z"}
	if !SettleQuiet(w, true, repo, rep, now) {
		t.Fatal("同じ PR と commit を 30 秒前に聞いた課題を打つ")
	}
	for name, c := range map[string]struct {
		w    contract.Settled
		ok   bool
		repo string
		rep  *contract.Report
	}{
		"記録が無い":           {w, false, repo, rep},
		"報告が無い":           {w, true, repo, nil},
		"報告に PR が無い":      {w, true, repo, &contract.Report{Commit: "c1"}},
		"PR が替わった":        {w, true, repo, &contract.Report{PR: pr[:len(pr)-1] + "8", Commit: "c1"}},
		"commit が替わった":    {w, true, repo, &contract.Report{PR: pr, Commit: "c2"}},
		"マージを見た":          {contract.Settled{PR: pr, Commit: "c1", At: w.At, State: "MERGED"}, true, repo, rep},
		"1 分たった":          {contract.Settled{PR: pr, Commit: "c1", At: "2026-12-16T11:59:00Z"}, true, repo, rep},
		"at が無い":          {contract.Settled{PR: pr, Commit: "c1"}, true, repo, rep},
		"at が読めない":        {contract.Settled{PR: pr, Commit: "c1", At: "2026-12-16 11:59:30"}, true, repo, rep},
		"課題の repo と違う PR": {w, true, "github.com/example/other", rep},
		"PR が読めない":        {contract.Settled{PR: "x", Commit: "c1", At: w.At}, true, repo, &contract.Report{PR: "x", Commit: "c1"}},
	} {
		if SettleQuiet(c.w, c.ok, c.repo, c.rep, now) {
			t.Errorf("%s: 打たずに済むと決めた", name)
		}
	}
	// 閉じた PR（CLOSED）は窓の中では settle も聞かない
	if !SettleQuiet(contract.Settled{PR: pr, Commit: "c1", At: w.At, State: "CLOSED"}, true, repo, rep, now) {
		t.Error("閉じた PR を窓の中で打つ")
	}
}

func TestMergeQuiet(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	w := contract.Merging{Row: 4, Sha: "s", Decision: "needs_human", Polled: "2026-12-16T11:59:30Z"}
	for _, d := range []string{"needs_human", "behind", "fix", "approve"} {
		x := w
		x.Decision = d
		if !MergeQuiet(x, true, true, now) {
			t.Errorf("%s を決めて 30 秒の課題を打つ", d)
		}
	}
	for name, c := range map[string]struct {
		w        contract.Merging
		ok, same bool
	}{
		"記録が無い":           {w, false, true},
		"log.jsonl が動いた":  {w, true, false},
		"判定が無い":           {contract.Merging{Row: 4, Polled: w.Polled}, true, true},
		"checks を待つ":      {contract.Merging{Row: 4, Decision: "needs_human", Wait: "s", Polled: w.Polled}, true, true},
		"マージを打ち直している":     {contract.Merging{Row: 4, Decision: "approve", Retries: 1, Polled: w.Polled}, true, true},
		"approve で列を待つ":   {contract.Merging{Row: 4, Decision: "approve", Approved: w.Polled, Polled: w.Polled}, true, true},
		"マージした":           {contract.Merging{Row: 4, Decision: "approve", Merged: "m", Polled: w.Polled}, true, true},
		"前の課題の回し直しが落ちている": {contract.Merging{Row: 4, Decision: "behind", PrevFails: 1, Polled: w.Polled}, true, true},
		"1 分たった":          {contract.Merging{Row: 4, Decision: "needs_human", Polled: "2026-12-16T11:59:00Z"}, true, true},
		"polled が無い":      {contract.Merging{Row: 4, Decision: "needs_human"}, true, true},
		"polled が先の時刻":    {contract.Merging{Row: 4, Decision: "needs_human", Polled: "2026-12-16T12:00:30Z"}, true, true},
	} {
		if MergeQuiet(c.w, c.ok, c.same, now) {
			t.Errorf("%s: 打たずに済むと決めた", name)
		}
	}
}

// 返したレビュアーの端末は reviewerLook（1 分）に 1 回だけ見る。前は返したレビュアーごとに巡ごとに hc get を打っていた（レビュアーの
// 課題の数につれて巡が重くなる）。端末が working のままのレビュアーを、同じ時刻・30 秒後・61 秒後の巡で見て、見る巡を数える。
// 見る巡でターンを終えていれば片付ける。review から外れたレビュアーの印は巡の終わりに捨てる。
func TestCloseReturnedLooksOncePerMinute(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	root := filepath.Join(d, "projects", "sample-site")
	for _, dir := range []string{bin, root} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"hc": closeHc, "andon": closeAndon, "kanban": closeKanban} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_HC", d)
	put := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	term := func(status string) {
		put("t11.json", `{"state":"live","status":{"state":"`+status+`"},"status_ms":1,"turn":1,"labels":{},"argv":["codex"]}`)
	}
	gets := func() int {
		t.Helper()
		b, _ := os.ReadFile(filepath.Join(d, "hc-get"))
		os.Remove(filepath.Join(d, "hc-get"))
		return strings.Count(string(b), "t11\n")
	}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	rev := map[string]any{"id": "S-1-r1", "parent": "S-1", "profile": "codex-review", "status": "review", "agent": "t11"}
	b, _ := json.Marshal([]any{rev})
	put("list.json", string(b))
	var log bytes.Buffer
	p := &project{c: &Dispatcher{Log: &log, Andon: filepath.Join(bin, "andon")}, l: ledger.At(root), st: &State{}}
	p.tasks = []ledger.Issue{rev}
	p.rows = []ledger.Row{{At: now.Add(-11 * time.Minute).Format(time.RFC3339), ID: "S-1-r1", Change: map[string]any{"status": "review"}}}
	term("working")
	for _, c := range []struct {
		after time.Duration
		want  int
	}{{0, 1}, {0, 0}, {30 * time.Second, 0}, {61 * time.Second, 1}, {90 * time.Second, 0}} {
		p.closeReturned(now.Add(c.after))
		if got := gets(); got != c.want {
			t.Fatalf("%v 後の巡で端末を見た数 = %d（want %d。見るのは 1 分に 1 回）", c.after, got, c.want)
		}
	}
	// 見る巡でターンを終えていれば片付ける
	term("idle")
	p.closeReturned(now.Add(2*time.Minute + time.Second))
	if a, _ := os.ReadFile(filepath.Join(d, "andon")); strings.TrimSpace(string(a)) != "issue finish S-1-r1" {
		t.Fatalf("見る巡でターンを終えたレビュアーを片付けない: %q\nlog:\n%s", a, log.String())
	}
	// review から外れたレビュアーの印は捨てる
	p.tasks[0] = ledger.Issue{"id": "S-1-r1", "parent": "S-1", "profile": "codex-review", "status": "done", "agent": "t11"}
	p.forgetQuiet()
	if len(p.c.looked) != 0 {
		t.Fatalf("done のレビュアーの印が残った: %v", p.c.looked)
	}
}

// 変種: merge が落ちた巡（鍵を取れない・出力が読めない）は、打った印を控えない。log.jsonl が動いた巡に merge が落ちても、次の巡で
// 打ち直す（止めや問いを、PR を聞く 1 分を待たずに読む）。
func TestPassQuietRetriesFailedMerge(t *testing.T) {
	const n = 3
	c := newQuietCell(t, n)
	if m, _, _ := c.pass(); m != n {
		t.Fatalf("前提: 1 巡目に merge を %d 回打った（want %d）", m, n)
	}
	f, err := os.OpenFile(filepath.Join(c.led, "log.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(f, `{"at":%q,"by":"terminal:t6","id":"S-0001","change":{"hold":"S-0099"}}`+"\n", time.Now().UTC().Format(time.RFC3339))
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.d, "mergefail"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := c.pass(); m != n {
		t.Fatalf("前提: log.jsonl が動いた巡に merge を %d 回打った（want %d）", m, n)
	}
	if err := os.Remove(filepath.Join(c.d, "mergefail")); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := c.pass(); m != n {
		t.Fatalf("merge が落ちた次の巡に merge を %d 回打った（want %d。落ちた巡は打った印にしない）", m, n)
	}
	if m, _, _ := c.pass(); m != 0 {
		t.Fatalf("merge が通った次の巡に merge を %d 回打った（want 0）", m)
	}
}

// 変種: 1 分の窓は課題ごとに、判定するその時の時刻で測る。前の工程（gate を回す merge）が長くかかった巡でも、巡の頭の時刻で
// 測って、もう 1 分たった settle を打たずに済ませない。
func TestPassQuietMeasuresNowPerIssue(t *testing.T) {
	c := newQuietCell(t, 1)
	c.age(58 * time.Second)
	if err := os.WriteFile(filepath.Join(c.d, "slow"), []byte("3"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, s, _ := c.pass(); m != 1 || s != 1 {
		t.Fatalf("merge に 3 秒かかった巡に打った数 = merge %d・settle %d（want 1・1。settle の記録は判定の時に 61 秒前）", m, s)
	}
}

// 変種: merge が終了コード 0 でも出力を JSON として読めない巡も、打った印を控えない。
func TestPassQuietRetriesUnreadableMerge(t *testing.T) {
	const n = 2
	c := newQuietCell(t, n)
	if err := os.WriteFile(filepath.Join(c.d, "mergegarbage"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := c.pass(); m != n {
		t.Fatalf("前提: 1 巡目に merge を %d 回打った（want %d）", m, n)
	}
	if err := os.Remove(filepath.Join(c.d, "mergegarbage")); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := c.pass(); m != n {
		t.Fatalf("出力の読めない merge の次の巡に merge を %d 回打った（want %d）", m, n)
	}
}

// 変種: 前の課題の merge が長くかかった巡で、後ろの課題の merge の窓も判定の時の時刻で測る。1 本目は判定が無いので毎巡打つ。
func TestPassQuietMeasuresMergeNowPerIssue(t *testing.T) {
	c := newQuietCell(t, 2)
	if m, _, _ := c.pass(); m != 2 {
		t.Fatalf("前提: 1 巡目に merge を %d 回打った（want 2）", m)
	}
	c.age(58 * time.Second)
	rec := map[string]contract.Merging{}
	b, err := os.ReadFile(MergePath("sample-site"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	w := rec["S-0001"]
	w.Decision = ""
	rec["S-0001"] = w
	c.write(MergePath("sample-site"), rec)
	if err := os.WriteFile(filepath.Join(c.d, "slow"), []byte("3"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := c.pass(); m != 2 {
		t.Fatalf("前の課題の merge に 3 秒かかった巡に merge を %d 回打った（want 2。2 本目は判定の時に 61 秒前に聞いた）", m)
	}
}

// 変種: 巡の途中で別のプロセス（手で打った andon issue merge）が merge の記録を書き換えたら、後ろの課題は書き換えたあとの記録で
// 決める。1 本目の merge の間に、2 本目の行を「approve でマージに進み始めた」に書き換え、2 本目を打つことを見る。
func TestPassQuietReadsRecordsPerIssue(t *testing.T) {
	c := newQuietCell(t, 2)
	t.Setenv("MERGE_RECORD", MergePath("sample-site"))
	if m, _, _ := c.pass(); m != 2 {
		t.Fatalf("前提: 1 巡目に merge を %d 回打った（want 2）", m)
	}
	rec := map[string]contract.Merging{}
	b, err := os.ReadFile(MergePath("sample-site"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	w := rec["S-0001"]
	w.Decision = "" // 1 本目は毎巡打つ
	rec["S-0001"] = w
	c.write(MergePath("sample-site"), rec)
	w2 := rec["S-0002"]
	w2.Decision, w2.Approved = "approve", w2.Polled
	rec["S-0002"] = w2
	c.write(filepath.Join(c.d, "hook"), rec)
	if m, _, _ := c.pass(); m != 2 {
		t.Fatalf("巡の途中で 2 本目の記録が approve に書き換わった巡に merge を %d 回打った（want 2）", m)
	}
}

// 変種: settle の記録も判定のその時に読む。1 本目の merge の間に、2 本目の settle の行を 2 分前に聞いた形に書き換え、2 本目の
// settle を打つことを見る。
func TestPassQuietReadsSettleRecordPerIssue(t *testing.T) {
	c := newQuietCell(t, 2)
	t.Setenv("SETTLE_RECORD", SettlePath("sample-site"))
	rec := map[string]contract.Settled{}
	b, err := os.ReadFile(SettlePath("sample-site"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	w := rec["S-0002"]
	w.At = time.Now().UTC().Add(-2 * time.Minute).Format("2006-01-02T15:04:05Z")
	rec["S-0002"] = w
	c.write(filepath.Join(c.d, "settlehook"), rec)
	if m, s, _ := c.pass(); m != 2 || s != 1 {
		t.Fatalf("巡の途中で 2 本目の settle の記録が 2 分前に書き換わった巡に打った数 = merge %d・settle %d（want 2・1）", m, s)
	}
}

// called は、直前の巡に打った command のうち prefix で始まる行の数。
func (c *quietCell) called(prefix string) int {
	c.t.Helper()
	b, err := os.ReadFile(filepath.Join(c.d, "calls"))
	if err != nil && !os.IsNotExist(err) {
		c.t.Fatal(err)
	}
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

// lsAnswer は偽の hc ls に、返したレビュアーの端末（t901…）を status で、ほかを答えないように書く。skip の端末は書かない。
func (c *quietCell) lsAnswer(status map[int]string, skip map[int]bool) {
	c.t.Helper()
	type term struct {
		Address string `json:"address"`
		State   string `json:"state"`
		Status  string `json:"status,omitempty"`
	}
	var ts []term
	for i := 1; i <= c.n; i++ {
		if skip[i] {
			continue
		}
		st, ok := status[i]
		if !ok {
			st = "working"
		}
		ts = append(ts, term{Address: fmt.Sprintf("t9%02d", i), State: "live", Status: st})
	}
	c.write(filepath.Join(c.d, "ls"), map[string]any{"terminals": ts, "hidden_finished": 0})
}

// 返したレビュアーの端末は、巡に 1 回の hc ls で working を読めたら hc get を打たない。レビュアーの数を倍にしても、
// 端末を見る巡に打つ hc の数は hc ls の 1 回のまま（レビュアーの数に比例しない）。
func TestCloseReturnedListsOncePerPass(t *testing.T) {
	for _, n := range []int{6, 12} {
		c := newQuietCell(t, n)
		c.lsAnswer(nil, nil)
		if _, _, look := c.pass(); look != 0 {
			t.Fatalf("n=%d: hc ls が working と答えたレビュアーに hc get を %d 回打った（want 0）", n, look)
		}
		if ls := c.called("hc ls"); ls != 1 {
			t.Fatalf("n=%d: 端末を見る巡に hc ls を %d 回打った（want 1）", n, ls)
		}
		c.c.looked = nil
		if c.pass(); c.called("hc ls") != 1 || c.called("hc get t9") != 0 {
			t.Fatalf("n=%d: 2 回目の端末を見る巡に hc ls %d 回・hc get %d 回（want 1・0）", n, c.called("hc ls"), c.called("hc get t9"))
		}
		if c.pass(); c.called("hc ls") != 0 {
			t.Fatalf("n=%d: 端末を見ない巡（1 分の中）に hc ls を %d 回打った（want 0）", n, c.called("hc ls"))
		}
	}
}

// 変種: hc ls が片付けられない状態を答えない端末（idle・状態の無い素のシェル・hc ls に無い）と、hc ls が読めない巡は、今までどおり
// hc get で確かめる（片付けられる端末を取りこぼさない）。
func TestCloseReturnedFallsBackToGet(t *testing.T) {
	c := newQuietCell(t, 4)
	c.lsAnswer(map[int]string{1: "idle", 2: ""}, map[int]bool{3: true})
	if _, _, look := c.pass(); look != 3 {
		t.Fatalf("idle・状態の無い・hc ls に無い端末に hc get を %d 回打った（want 3）", look)
	}
	if err := os.WriteFile(filepath.Join(c.d, "ls"), []byte("読めない"), 0o644); err != nil {
		t.Fatal(err)
	}
	c.c.looked = nil
	if _, _, look := c.pass(); look != 4 {
		t.Fatalf("hc ls の出力が読めない巡に hc get を %d 回打った（want 4）", look)
	}
	if err := os.Remove(filepath.Join(c.d, "ls")); err != nil {
		t.Fatal(err)
	}
	c.c.looked = nil
	if _, _, look := c.pass(); look != 4 {
		t.Fatalf("hc ls が落ちた巡に hc get を %d 回打った（want 4）", look)
	}
}

// opens は f を回して、そのあいだに path が開かれた回数を inotify で数える（dispatcher の中の読みも子のプロセスの読みも数える）。
// inotify は読まれていない同じ事象が続くと 1 件にまとめるので、閉じる事象も見て、開くと閉じるを交互に並べる。
func opens(t *testing.T, path string, f func()) int {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Skipf("inotify を使えない: %v", err)
	}
	defer syscall.Close(fd)
	if _, err := syscall.InotifyAddWatch(fd, path, syscall.IN_OPEN|syscall.IN_CLOSE); err != nil {
		t.Fatal(err)
	}
	f()
	n := 0
	buf := make([]byte, 64*1024)
	for {
		k, err := syscall.Read(fd, buf)
		if err != nil || k <= 0 {
			return n
		}
		for off := 0; off+syscall.SizeofInotifyEvent <= k; {
			ev := (*syscall.InotifyEvent)(unsafe.Pointer(&buf[off]))
			if ev.Mask&syscall.IN_OPEN != 0 {
				n++
			}
			off += syscall.SizeofInotifyEvent + int(ev.Len)
		}
	}
}

// settle と merge の記録は、ファイルが変わらない間は巡ごとにも課題ごとにも開き直さない。課題の数を倍にしても、記録を開く回数は
// 増えない（課題ごとに記録の全体を読み直すと、課題の数の 2 乗で増える）。
func TestQuietRecordsReadOnce(t *testing.T) {
	got := map[int][2]int{}
	for _, n := range []int{6, 12} {
		c := newQuietCell(t, n)
		c.pass()
		got[n] = [2]int{
			opens(t, MergePath("sample-site"), func() { c.pass() }),
			opens(t, SettlePath("sample-site"), func() { c.pass() }),
		}
	}
	if got[12] != got[6] {
		t.Fatalf("記録の変わらない巡に merge・settle の記録を開いた回数が課題の数で増えた: 6 本 %v・12 本 %v", got[6], got[12])
	}
}

// 変種: 中身の大きさも mtime も同じに書き換わった記録（ctime だけが動く）と、rename で置き換わった記録は読み直す。読み直さないと、
// 巡の途中で手で打った merge が同じ大きさに書き換えた判定を見落とす。
func TestQuietRecordsRereadOnRewrite(t *testing.T) {
	c := newQuietCell(t, 2)
	c.pass()
	path := MergePath("sample-site")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rewrite := func() {
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, fi.ModTime(), fi.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	base := opens(t, path, func() { c.pass() })
	if n := opens(t, path, func() { rewrite(); c.pass() }); n < base+2 {
		t.Fatalf("同じ大きさ・同じ mtime に書き換わった記録を、書き換えのあとの巡に %d 回開いた（want 書き換えない巡の %d 回より多い）", n-1, base)
	}
	rename := func() {
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(tmp, fi.ModTime(), fi.ModTime()); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, path); err != nil {
			t.Fatal(err)
		}
	}
	rename()
	if n := opens(t, path, func() { c.pass() }); n < base+1 {
		t.Fatalf("rename で置き換わった記録を %d 回開いた（want 書き換えない巡の %d 回より多い）", n, base)
	}
}

// 変種: hc ls が blocked・error など、片付けられない状態を答えた端末にも、レビュアーの数によらず hc get を打たない。
func TestCloseReturnedSkipsBlockedAndError(t *testing.T) {
	for _, st := range []string{"blocked", "error", "stalled"} {
		t.Run(st, func(t *testing.T) { skipsBusy(t, st) })
	}
}

func skipsBusy(t *testing.T, st string) {
	{
		for _, n := range []int{6, 12} {
			c := newQuietCell(t, n)
			all := map[int]string{}
			for i := 1; i <= n; i++ {
				all[i] = st
			}
			c.lsAnswer(all, nil)
			for k := 0; k < 3; k++ {
				c.c.looked = nil
				if _, _, look := c.pass(); look != 0 {
					t.Fatalf("%s・n=%d: hc ls が %s と答えたレビュアーに hc get を %d 回打った（want 0）", st, n, st, look)
				}
			}
		}
	}
}
