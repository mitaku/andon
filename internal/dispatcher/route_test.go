package dispatcher

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// 扱いの表は ADR-0010 決めたこと 1・7・9 と同じ。
func TestRouteOf(t *testing.T) {
	g := func(d string) contract.Detail { return contract.GateDetail{Decision: d} }
	for _, c := range []struct {
		name string
		kind string
		d    contract.Detail
		f    Facts
		want Route
	}{
		{"review-requested", "review-requested", nil, Facts{}, Record},
		{"担当の review（gate を回す）", "review", nil, Facts{Gated: true}, Record},
		{"Chief Engineer・調べる課題の review（gate を回さない）", "review", nil, Facts{}, Deliver},
		{"gate fix", "gate", g("fix"), Facts{}, Record},
		{"gate fix（担当に送れなかった）", "gate", contract.GateDetail{Decision: "fix", Unsent: "t7"}, Facts{}, Deliver},
		{"gate fix（unsent が空）", "gate", contract.GateDetail{Decision: "fix", Unsent: ""}, Facts{}, Record},
		{"gate fix（担当がいない）", "gate", contract.GateDetail{Decision: "fix", NoAgent: true}, Facts{}, Deliver},
		{"gate needs_human", "gate", g("needs_human"), Facts{}, Record},
		{"gate approve（マージしない）", "gate", g("approve"), Facts{}, Deliver},
		{"gate approve（merge: auto）", "gate", g("approve"), Facts{AutoMerge: true}, Wait},
		{"merged（dispatcher がマージした）", "merged", contract.MergedDetail{PR: "x"}, Facts{Gated: true}, Record},
		{"merged（オーナー・片付けた）", "merged", contract.MergedDetail{By: "person"}, Facts{Gated: true}, Deliver},
		{"merged（片付けていない）", "merged", contract.MergedDetail{By: "person", Held: "x"}, Facts{}, Deliver},
		{"merged（Chief Engineer の文書をオーナーがマージした）", "merged", contract.MergedDetail{By: "person"}, Facts{Engineer: true}, Deliver},
		{"担当の report", "report", nil, Facts{}, Deliver},
		{"レビュアーの report", "report", nil, Facts{Reviewer: true}, Record},
		{"ready", "ready", nil, Facts{}, Deliver},
		{"asked", "asked", nil, Facts{}, Deliver},
		{"answered（オーナーがペインで答えた）", "answered", nil, Facts{}, Deliver},
		{"impact", "impact", nil, Facts{}, Deliver},
		{"closed", "closed", nil, Facts{}, Deliver},
		{"corrections", "corrections", nil, Facts{}, Deliver},
		{"signal", "signal", nil, Facts{}, Deliver},
		{"blocked", "blocked", nil, Facts{}, Deliver},
		{"error", "error", nil, Facts{}, Deliver},
		{"finished", "finished", nil, Facts{}, Deliver},
		{"stalled", "stalled", nil, Facts{}, Deliver},
		{"Chief Engineer の stalled", "stalled", nil, Facts{Engineer: true}, Record},
		{"Chief Engineer の blocked", "blocked", nil, Facts{Engineer: true}, Record},
		{"Chief Engineer の ready", "ready", nil, Facts{Engineer: true}, Record},
		{"Chief Engineer の error", "error", nil, Facts{Engineer: true}, Deliver},
		{"Chief Engineer の finished", "finished", nil, Facts{Engineer: true}, Deliver},
		{"Chief Engineer の review（文書の PR）", "review", nil, Facts{Engineer: true}, Deliver},
		{"Chief Engineer の report", "report", nil, Facts{Engineer: true}, Deliver},
		{"Chief Engineer の asked", "asked", nil, Facts{Engineer: true}, Deliver},
	} {
		if got := RouteOf(Notification{Kind: c.kind, Detail: c.d}, c.f); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func routeProject(t *testing.T) *project {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	l := ledger.At(t.TempDir())
	l.Slug = "demo"
	os.MkdirAll(l.Dir, 0o755)
	os.WriteFile(filepath.Join(l.Dir, "config.yaml"), []byte("version: 3\nchief_of_staff: t5\n"), 0o644)
	st, _, err := LoadState("demo")
	if err != nil {
		t.Fatal(err)
	}
	return &project{c: &Dispatcher{Log: os.Stderr}, l: l, st: st, tasks: []ledger.Issue{
		{"id": "D-0001", "status": "review", "profile": "claude", "repo": "github.com/example/app"},
		{"id": "D-0002", "status": "review", "profile": "chief-engineer", "repo": "github.com/example/app"},
		{"id": "D-0001-r1", "status": "review", "profile": "codex-review", "parent": "D-0001"},
		{"id": "D-0003", "status": "review", "profile": "claude", "repo": "github.com/example/app"},
	}}
}

func recorded(t *testing.T) []Notification {
	f, err := os.Open(RecordedPath("demo"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []Notification
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var n Notification
		if err := json.Unmarshal(sc.Bytes(), &n); err != nil {
			t.Fatalf("記録の行が通知の JSON でない: %q", sc.Text())
		}
		out = append(out, n)
	}
	return out
}

func TestRecordOnly(t *testing.T) {
	p := routeProject(t)
	p.notify("D-0001", "review-requested", contract.ReviewRequestedDetail{Round: 1, Reviewer: "codex-review", ReviewerIssue: "D-0001-r1"})
	p.notify("D-0001", "gate", contract.GateDetail{Decision: "fix", Reasons: []string{"x"}, Record: "/r.json"})
	p.notify("D-0001", "merged", contract.MergedDetail{PR: "https://github.com/example/app/pull/7", Sha: "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"})
	p.notify("D-0001-r1", "report", contract.ReportDetail{Report: "/x/report.md"})
	p.notify("D-0001", "review", contract.ReviewDetail{Report: "/x/report.md", PR: "https://github.com/example/app/pull/7"})
	if len(p.st.Pending) != 0 {
		t.Fatalf("記録だけの通知を積んだ: %+v", p.st.Pending)
	}
	got := recorded(t)
	if len(got) != 5 || got[0].Kind != "review-requested" || got[1].Kind != "gate" || got[2].Kind != "merged" || got[3].Kind != "report" || got[4].Kind != "review" {
		t.Fatalf("記録が1行ずつでない: %+v", got)
	}
	if filepath.Base(RecordedPath("demo")) != "demo.recorded.jsonl" || filepath.Dir(RecordedPath("demo")) != filepath.Dir(StatePath("demo")) {
		t.Fatalf("置き場が控えの横でない: %s", RecordedPath("demo"))
	}
	p.notify("D-0002", "review", contract.ReviewDetail{Report: "/x/report.md", PR: "https://github.com/example/app/pull/8"})
	p.notify("D-0003", "report", contract.ReportDetail{Report: "/x/report.md"})
	if len(p.st.Pending) != 2 || p.st.Pending[0].Issue != "D-0002" || p.st.Pending[1].Kind != "report" {
		t.Fatalf("届ける通知を積まない: %+v", p.st.Pending)
	}
	if len(recorded(t)) != 5 {
		t.Fatal("届けた通知を記録に書いた")
	}
}

func TestEngineerRecordOnly(t *testing.T) {
	p := routeProject(t)
	at := contract.TerminalDetail{Agent: "t9", StatusMs: 1}
	p.notify("D-0002", "stalled", at)
	p.notify("D-0002", "blocked", at)
	p.notify("D-0002", "ready", contract.ReadyDetail{Title: "設計"})
	if len(p.st.Pending) != 0 {
		t.Fatalf("Chief Engineer の止まり・ready を積んだ: %+v", p.st.Pending)
	}
	if got := recorded(t); len(got) != 3 || got[0].Kind != "stalled" || got[1].Kind != "blocked" || got[2].Kind != "ready" {
		t.Fatalf("記録が1行ずつでない: %+v", got)
	}
	p.notify("D-0002", "error", at)
	p.notify("D-0002", "finished", at)
	p.notify("D-0003", "stalled", at)
	p.notify("D-0003", "blocked", at)
	p.notify("D-0003", "ready", contract.ReadyDetail{Title: "x"})
	if len(p.st.Pending) != 5 {
		t.Fatalf("届ける通知を積まない: %+v", p.st.Pending)
	}
}

func TestApproveStuck(t *testing.T) {
	p := routeProject(t)
	p.tasks = append(p.tasks, ledger.Issue{"id": "D-0004", "status": "done", "profile": "claude", "repo": "github.com/example/app"})
	head := "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"
	at := "2026-11-14T00:00:00Z"
	writeMerge := func(rec map[string]contract.Merging) {
		if err := os.MkdirAll(filepath.Dir(MergePath("demo")), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := contract.WriteState(MergePath("demo"), rec); err != nil {
			t.Fatal(err)
		}
	}
	gateRecord := filepath.Join(p.l.Library("D-0001"), "gate", head+".json")
	os.MkdirAll(filepath.Dir(gateRecord), 0o755)
	os.WriteFile(gateRecord, []byte(`{"decision":"approve","reasons":["L0"]}`), 0o644)
	writeMerge(map[string]contract.Merging{
		"D-0001": {Row: 3, Sha: head, Approved: at},
		"D-0003": {Row: 5, Sha: head, Decision: "approve", Merged: head},
		"D-0004": {Row: 7, Sha: head, Approved: at},
	})
	p.put(Notification{At: at, Project: "demo", Issue: "D-0001", Kind: "gate", Detail: contract.GateDetail{Decision: "approve", Reasons: []string{}, Record: gateRecord}}, Facts{Gated: true, AutoMerge: true})
	if len(p.st.Pending) != 0 || len(recorded(t)) != 1 {
		t.Fatalf("merge: auto の approve を記録だけにしない: pending %+v", p.st.Pending)
	}
	start, _ := time.Parse("2006-01-02T15:04:05Z", at)
	p.stuck(start.Add(approveWait - time.Second))
	if len(p.st.Pending) != 0 {
		t.Fatalf("%s の前に届けた: %+v", approveWait, p.st.Pending)
	}
	p.stuck(start.Add(approveWait))
	want := Notification{At: at, Project: "demo", Issue: "D-0001", Kind: "gate", Detail: contract.GateDetail{Decision: "approve", Reasons: []string{"L0"}, Record: gateRecord}}
	if len(p.st.Pending) != 1 || !reflect.DeepEqual(p.st.Pending[0], want) {
		t.Fatalf("approve のまま止まったのを1回だけ届けない（決まった・review にいない課題も届けた）:\n got %+v\nwant %+v", p.st.Pending, want)
	}
	p.st.Pending = nil
	p.stuck(start.Add(2 * approveWait))
	if len(p.st.Pending) != 0 {
		t.Fatalf("2回目を届けた: %+v", p.st.Pending)
	}
	later := "2026-11-14T01:00:00Z"
	writeMerge(map[string]contract.Merging{"D-0001": {Row: 9, Sha: head, Approved: later}})
	p.stuck(start.Add(time.Hour + approveWait))
	if len(p.st.Pending) != 1 || p.st.Pending[0].At != later {
		t.Fatalf("新しい approve のまま止まったのを届けない: %+v", p.st.Pending)
	}
	p.st.Pending = nil
	p.put(Notification{At: at, Project: "demo", Issue: "D-0003", Kind: "gate", Detail: contract.GateDetail{Decision: "approve", Reasons: []string{}, Record: gateRecord}}, Facts{Gated: true})
	if len(p.st.Pending) != 1 || p.st.Pending[0].Issue != "D-0003" {
		t.Fatalf("merge: person の approve をすぐ届けない: %+v", p.st.Pending)
	}
}

// TestApproveStuckInQueue は ADR-0068 受け入れ条件 16: approve のまま 10 分たった課題でも、列で順を待っている間（settle の記録の
// queue.waiting が order）は通知を積まない。既定の branch の先頭の必須の checks が落ちて列が止まっているときは、その理由を添えて積む。
func TestApproveStuckInQueue(t *testing.T) {
	p := routeProject(t)
	head := "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"
	at := "2026-11-14T00:00:00Z"
	os.MkdirAll(filepath.Dir(MergePath("demo")), 0o755)
	if err := contract.WriteState(MergePath("demo"), map[string]contract.Merging{"D-0001": {Row: 3, Sha: head, Approved: at}}); err != nil {
		t.Fatal(err)
	}
	settle := func(waiting string) {
		t.Helper()
		if err := contract.WriteState(SettlePath("demo"), map[string]contract.Settled{"D-0001": {PR: "https://github.com/example/app/pull/7", Queue: &contract.Queued{Order: at, Head: head, Waiting: waiting}}}); err != nil {
			t.Fatal(err)
		}
	}
	start, _ := time.Parse("2006-01-02T15:04:05Z", at)
	settle("order")
	p.stuck(start.Add(approveWait))
	if len(p.st.Pending) != 0 {
		t.Fatalf("列で順を待っている課題を届けた: %+v", p.st.Pending)
	}
	// ADR-0068 決めたこと 9: dispatcher が取り込みを打って、取り込んだ head の検査を待っている間だけ積まない。取り込みに失敗し続ける・
	// 取り込んだ head を gate が通したあと・head が動かないまま approveWait を過ぎたときは届ける
	old := "0" + head[1:]
	now := start.Add(approveWait)
	for _, c := range []struct {
		name string
		q    contract.Queued
		want int
	}{
		{"取り込んで head が動き、gate がまだ通していない", contract.Queued{Waiting: "checks", Updated: "2026-11-14T00:05:00Z", From: old}, 0},
		{"取り込みを打ったばかりで head がまだ動かない", contract.Queued{Waiting: "checks", Updated: "2026-11-14T00:09:00Z", From: head, Ready: true}, 0},
		{"取り込みを打たずに checks で止まった", contract.Queued{Waiting: "checks"}, 1},
		{"取り込んだ head を通したあと、次の取り込みが失敗し続ける", contract.Queued{Waiting: "checks", Updated: "2026-11-14T00:01:00Z", From: old, Ready: true}, 1},
		{"取り込みを打って head が動かないまま approveWait を過ぎた", contract.Queued{Waiting: "checks", Updated: "2026-11-13T23:59:00Z", From: head, Ready: true}, 1},
		{"取り込みの時刻が読めない", contract.Queued{Waiting: "checks", Updated: "x", From: head, Ready: true}, 1},
		{"取り込んで head が動いたが、待つ上限を過ぎても判定が来ない（PR を読めず列の記録が古いまま）", contract.Queued{Waiting: "checks", Updated: "2026-11-13T23:39:00Z", From: old}, 1},
		{"取り込んで head が動いたあとの時刻が読めない", contract.Queued{Waiting: "checks", Updated: "x", From: old}, 1},
	} {
		p.st.Pending, p.st.Stuck = nil, map[string]string{}
		q := c.q
		q.Order, q.Head = at, head
		if err := contract.WriteState(SettlePath("demo"), map[string]contract.Settled{"D-0001": {PR: "https://github.com/example/app/pull/7", Queue: &q}}); err != nil {
			t.Fatal(err)
		}
		p.stuck(now)
		if len(p.st.Pending) != c.want {
			t.Errorf("%s: 届けた数が %d（want %d）", c.name, len(p.st.Pending), c.want)
		}
	}
	p.st.Pending, p.st.Stuck = nil, map[string]string{}
	settle("main")
	p.stuck(start.Add(approveWait + time.Minute))
	if len(p.st.Pending) != 1 {
		t.Fatalf("main の検査で止まった列の課題を届けない: %+v", p.st.Pending)
	}
	if r := p.st.Pending[0].Detail.(contract.GateDetail).Reasons; len(r) == 0 || r[len(r)-1] != MainFailingReason {
		t.Fatalf("main の検査で止まった理由を添えない: %+v", p.st.Pending[0].Detail)
	}
	// 否定の確かめが当たる場合: 列の事実が無い（列に入っていない）課題は今までどおり届ける
	p.st.Pending, p.st.Stuck = nil, map[string]string{}
	os.Remove(SettlePath("demo"))
	p.stuck(start.Add(approveWait))
	if len(p.st.Pending) != 1 {
		t.Fatalf("列の事実が無い課題を届けない: %+v", p.st.Pending)
	}
}

// TestApproveStuckPerHead は ADR-0068 決めたこと 9: approved は列で取り込みを待つ間 head が動いても残るので、控えの Stuck は approved と
// head の組で控え、取り込んだ head で止まればもう 1 回届ける。前のバージョンが approved だけで控えた止まりは届け直さない。
func TestApproveStuckPerHead(t *testing.T) {
	p := routeProject(t)
	head, next := "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "1111111111111111111111111111111111111111"
	at := "2026-11-14T00:00:00Z"
	start, _ := time.Parse("2006-01-02T15:04:05Z", at)
	os.MkdirAll(filepath.Dir(MergePath("demo")), 0o755)
	write := func(sha string) {
		t.Helper()
		if err := contract.WriteState(MergePath("demo"), map[string]contract.Merging{"D-0001": {Row: 3, Sha: sha, Approved: at}}); err != nil {
			t.Fatal(err)
		}
	}
	write(head)
	p.stuck(start.Add(approveWait))
	p.stuck(start.Add(approveWait + time.Minute))
	if len(p.st.Pending) != 1 {
		t.Fatalf("同じ approved と head で届けた数が 1 でない: %d", len(p.st.Pending))
	}
	p.st.Pending = nil // 届けた（同じ課題の通知 gate は待ちで置き換わるので、届けたものとして空にして数える）
	write(next)
	p.stuck(start.Add(approveWait + 2*time.Minute))
	if len(p.st.Pending) != 1 || p.st.Stuck["D-0001"] != at+" "+next {
		t.Fatalf("取り込んだ head で止まったのを届けない: %+v %+v", p.st.Pending, p.st.Stuck)
	}
	// 前のバージョンの控え（approved だけ）は、同じ approved の止まりを届けたものとして読む
	p.st.Pending, p.st.Stuck = nil, map[string]string{"D-0001": at}
	p.stuck(start.Add(approveWait + 3*time.Minute))
	if len(p.st.Pending) != 0 || p.st.Stuck["D-0001"] != at {
		t.Fatalf("前のバージョンの控えの止まりを届け直した・控えを捨てた: %+v %+v", p.st.Pending, p.st.Stuck)
	}
}

func TestRecordRetry(t *testing.T) {
	p := routeProject(t)
	path := RecordedPath("demo")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	p.notify("D-0001", "gate", contract.GateDetail{Decision: "fix", Reasons: []string{"x"}, Record: "/r.json"})
	if len(p.st.Pending) != 0 || len(p.st.Unrecorded) != 1 {
		t.Fatalf("書けなかった記録を控えに残さない: pending %+v unrecorded %+v", p.st.Pending, p.st.Unrecorded)
	}
	if err := p.st.Save("demo"); err != nil {
		t.Fatal(err)
	}
	st, _, err := LoadState("demo")
	if err != nil || len(st.Unrecorded) != 1 {
		t.Fatalf("控えを読み直すと残っていない: %+v %v", st.Unrecorded, err)
	}
	p.st = st
	os.Remove(path)
	p.stuck(time.Now())
	got := recorded(t)
	if len(got) != 1 || got[0].Kind != "gate" || len(p.st.Unrecorded) != 0 {
		t.Fatalf("書けるようになったのに1行だけ書かない: %+v unrecorded %+v", got, p.st.Unrecorded)
	}
	p.stuck(time.Now())
	if len(recorded(t)) != 1 {
		t.Fatal("同じ記録を二度書いた")
	}
}

func TestAppendLinesPartial(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.recorded.jsonl")
	a, b, c := []byte(`{"n":1}`), []byte(`{"n":2}`), []byte(`{"n":3}`)
	if err := appendLines(path, [][]byte{a}); err != nil {
		t.Fatal(err)
	}
	defer func(w func(*os.File, []byte) (int, error)) { write = w }(write)
	write = func(f *os.File, p []byte) (int, error) {
		n, _ := f.Write(p[:len(p)/2])
		return n, os.ErrDeadlineExceeded
	}
	if err := appendLines(path, [][]byte{b, c}); err == nil {
		t.Fatal("一部だけ書いた失敗を返さない")
	}
	if got, _ := os.ReadFile(path); string(got) != "{\"n\":1}\n" {
		t.Fatalf("半端な行を残した: %q", got)
	}
	write = func(f *os.File, p []byte) (int, error) { return f.Write(p) }
	for i := 0; i < 2; i++ {
		if err := appendLines(path, [][]byte{b, c}); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != "{\"n\":1}\n{\"n\":2}\n{\"n\":3}\n" {
		t.Fatalf("書き直しで二重に書いた・順が違う: %q", got)
	}
	if err := appendLines(path, [][]byte{c, []byte(`{"n":4}`)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "{\"n\":1}\n{\"n\":2}\n{\"n\":3}\n{\"n\":4}\n" {
		t.Fatalf("書けていた行を飛ばさない: %q", got)
	}
	os.WriteFile(path, []byte("{\"m\":0,\"n\":5}\n"), 0o644)
	if err := appendLines(path, [][]byte{[]byte(`"n":5}`)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "{\"m\":0,\"n\":5}\n\"n\":5}\n" {
		t.Fatalf("行の途中の一致で飛ばした: %q", got)
	}
}

func TestLineGateUnsent(t *testing.T) {
	d := contract.GateDetail{Decision: "fix", Reasons: []string{"Must fix 以上が 1 件"}, Record: "/r.json"}
	if got := line(Notification{Issue: "D-0001", Kind: "gate", Detail: d}); got != "D-0001 gate: fix（Must fix 以上が 1 件） 記録 /r.json" {
		t.Fatalf("送れた fix の行が変わった: %q", got)
	}
	d.Unsent = "t7"
	if got := line(Notification{Issue: "D-0001", Kind: "gate", Detail: d}); got != "D-0001 gate: fix（Must fix 以上が 1 件） 記録 /r.json。担当 t7 に送れなかった（端末が無い）" {
		t.Fatalf("送れなかった担当を書かない: %q", got)
	}
}

func TestLineGateNoAgent(t *testing.T) {
	d := contract.GateDetail{Decision: "fix", Reasons: []string{"Must fix 以上が 1 件"}, Record: "/r.json", NoAgent: true}
	if got := line(Notification{Issue: "D-0001", Kind: "gate", Detail: d}); got != "D-0001 gate: fix（Must fix 以上が 1 件） 記録 /r.json。担当（agent）がいないので送っていない" {
		t.Fatalf("担当がいないことを書かない: %q", got)
	}
}

func TestLineGateRulesetUnread(t *testing.T) {
	d := contract.GateDetail{Decision: "needs_human", Reasons: []string{"仕組みが働く repo かを 10 回続けて読めない: x"}, Record: "/r.json", RulesetUnread: true}
	if got := line(Notification{Issue: "D-0001", Kind: "gate", Detail: d}); got != "D-0001 gate: needs_human（仕組みが働く repo かを 10 回続けて読めない: x） 記録 /r.json。仕組みが働く repo かを続けて読めず、ruleset を戻したときの回し直しが止まっている" {
		t.Fatalf("回し直しが止まっていることを書かない: %q", got)
	}
}

// 記録の無い gate（behind）は「記録」を描かない。記録のある gate の文は変えない（TestLineGateUnsent・TestLineGateNoAgent）。
func TestLineGateNoRecord(t *testing.T) {
	d := contract.GateDetail{Decision: "behind", Reasons: []string{"前の課題 D-0000 の PR がまだ main に入っていない"}}
	if got := line(Notification{Issue: "D-0001", Kind: "gate", Detail: d}); got != "D-0001 gate: behind（前の課題 D-0000 の PR がまだ main に入っていない）" {
		t.Fatalf("記録の無い gate の行: %q", got)
	}
	d.Reasons = nil
	if got := line(Notification{Issue: "D-0001", Kind: "gate", Detail: d}); got != "D-0001 gate: behind" {
		t.Fatalf("理由も記録も無い gate の行: %q", got)
	}
	d.Unsent = "t7"
	if got := line(Notification{Issue: "D-0001", Kind: "gate", Detail: d}); got != "D-0001 gate: behind。担当 t7 に送れなかった（端末が無い）" {
		t.Fatalf("記録の無い gate の、送れなかった担当の行: %q", got)
	}
}

func TestMergeDeliversUnsentFix(t *testing.T) {
	for _, c := range []struct {
		name, mark, log string
		deliver         bool
	}{
		{"送れた fix", ``, ``, false},
		{"担当の端末が無くて送れない", `,"unsent":"t7"`, `D-0001 の担当 t7 に fix を送れない（Chief of Staff に届ける）`, true},
		{"担当（agent）がいない", `,"no_agent":true`, `D-0001 の gate が fix だが担当（agent）がいない（Chief of Staff に届ける）`, true},
	} {
		p := routeProject(t)
		var log strings.Builder
		p.c.Log = &log
		andon := filepath.Join(t.TempDir(), "andon")
		out := `{"issue":"D-0001","state":"gated","auto":false,"log":["` + c.log + `"],"notify":[{"kind":"gate","detail":{"decision":"fix","reasons":["Must fix 以上が 1 件"],"record":"/r.json"` + c.mark + `}}]}`
		os.WriteFile(andon, []byte("#!/bin/sh\n[ \"$*\" = 'issue merge D-0001' ] || exit 9\ncat <<'EOF'\n"+out+"\nEOF\n"), 0o755)
		p.c.Andon = andon
		p.merge(p.tasks[0])
		pending := len(p.st.Pending) == 1 && p.st.Pending[0].Kind == "gate" && jsonDetail(p.st.Pending[0].Detail)["record"] == "/r.json"
		rec := recorded(t)
		if c.deliver && (!pending || len(rec) != 0) || !c.deliver && (len(p.st.Pending) != 0 || len(rec) != 1) {
			t.Errorf("%s: 待ち %+v、記録 %+v", c.name, p.st.Pending, rec)
		}
		if err := p.st.Save(p.l.Slug); err != nil {
			t.Errorf("%s: 積んだ通知が書く前の照合を通らない: %v", c.name, err)
		}
		if c.log != "" && !strings.Contains(log.String(), c.log) {
			t.Errorf("%s: merge のログの行を写さない: %s", c.name, log.String())
		}
	}
}

// TestPushKeepsRulesetUnread は、ruleset を続けて読めない知らせ（ruleset_unread）と、同じ課題のほかの通知 gate（approve のまま
// 10 分など）が、待ちの上でどちらの順に積んでも置き換え合わないことを見る（どちらも 1 回しか積まないので、消えると出し直されない）。
// 同じ種類どうしは今までどおり新しい 1 件に置き換わる。
func TestPushKeepsRulesetUnread(t *testing.T) {
	stuck := Notification{At: "2026-12-12T00:00:00Z", Project: "demo", Issue: "D-0001", Kind: "gate",
		Detail: contract.GateDetail{Decision: "approve", Reasons: []string{MainFailingReason}, Record: "/r.json"}}
	unread := Notification{At: "2026-12-12T00:01:00Z", Project: "demo", Issue: "D-0001", Kind: "gate",
		Detail: contract.GateDetail{Decision: "approve", Reasons: []string{"仕組みが働く repo かを 10 回続けて読めない: x"}, Record: "/r.json", RulesetUnread: true}}
	for _, order := range [][]Notification{{stuck, unread}, {unread, stuck}} {
		var s State
		s.Push(order[0])
		s.Push(order[1])
		if len(s.Pending) != 2 {
			t.Fatalf("同じ課題の通知 gate の 2 つが置き換え合った: %+v", s.Pending)
		}
		s.Push(order[1])
		s.Push(order[0])
		if len(s.Pending) != 2 {
			t.Fatalf("同じ種類の通知 gate が新しい 1 件に置き換わらない: %+v", s.Pending)
		}
	}
}

// TestRulesetUnreadNotifiesOnce は、merge の記録で回し直しの守りが RulesUnreadTries 回続けて読めなかった課題（dispatcher が
// 自分でマージする approve）を、dispatcher が通知 gate（ruleset_unread）として続きごとに 1 回だけ届けることを見る。届けた印は控えに
// 保存され、保存の前に落ちた（控えを読み直すと印が無い）なら次の巡で積み直し、保存したあとは積まない。続きが替われば
// （新しい続き・読めて消えた）もう 1 回届ける。上限の前・決まった・review にいない課題・前のバージョンの記録・オーナーのマージを待つ判定は届けない。
func TestRulesetUnreadNotifiesOnce(t *testing.T) {
	p := routeProject(t)
	p.tasks = append(p.tasks, ledger.Issue{"id": "D-0004", "status": "done", "profile": "claude", "repo": "github.com/example/app"})
	head := "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"
	since := "2026-12-12T00:00:00Z"
	writeMerge := func(rec map[string]contract.Merging) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(MergePath("demo")), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := contract.WriteState(MergePath("demo"), rec); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"D-0001", "D-0003"} {
		g := filepath.Join(p.l.Library(id), "gate", head+".json")
		os.MkdirAll(filepath.Dir(g), 0o755)
		os.WriteFile(g, []byte(`{"decision":"x","reasons":["レベル C"]}`), 0o644)
	}
	unread := func(decision string, n int, since string) contract.Merging {
		approved := ""
		if decision == "approve" {
			approved = "2026-12-17T00:00:00Z"
		}
		return contract.Merging{Row: 3, Sha: head, Decision: decision, Approved: approved, RulesUnread: n, RulesUnreadSince: since, RulesUnreadWhy: "ruleset が読めない: HTTP 403"}
	}
	now, _ := time.Parse(time.RFC3339, "2026-12-12T00:10:00Z")
	rec := map[string]contract.Merging{
		"D-0001": unread("approve", RulesUnreadTries-1, since),
		"D-0003": unread("approve", RulesUnreadTries, since),
		"D-0004": unread("approve", RulesUnreadTries, since),                                                                // review にいない
		"D-0002": {Row: 3, Sha: head, Decision: "approve", Approved: "2026-12-17T00:00:00Z", RulesUnread: RulesUnreadTries}, // 続きの始まりが無い（前の形）
	}
	writeMerge(rec)
	p.rulesetUnread(now)
	if len(p.st.Pending) != 1 || p.st.Pending[0].Issue != "D-0003" {
		t.Fatalf("上限に届いた review の課題だけを届けない: %+v", p.st.Pending)
	}
	want := contract.GateDetail{Decision: "approve", Reasons: []string{RulesUnreadReason("ruleset が読めない: HTTP 403"), "レベル C"},
		Record: filepath.Join(p.l.Library("D-0003"), "gate", head+".json"), RulesetUnread: true}
	if d, _ := p.st.Pending[0].Detail.(contract.GateDetail); !reflect.DeepEqual(d, want) || p.st.Pending[0].Kind != "gate" {
		t.Fatalf("知らせの形が違う:\n got %+v\nwant %+v", p.st.Pending[0], want)
	}
	// 保存の前に落ちた: 控えを読み直すと印も待ちも無いので、次の巡で積み直す
	p.st, _, _ = LoadState("demo")
	p.st.ensure()
	p.rulesetUnread(now)
	if len(p.st.Pending) != 1 {
		t.Fatalf("保存の前に落ちたあとの巡で積み直さない: %+v", p.st.Pending)
	}
	// 保存したあとは、同じ続きで積まない（数が増えても）
	if err := p.st.Save("demo"); err != nil {
		t.Fatal(err)
	}
	p.st, _, _ = LoadState("demo")
	p.st.ensure()
	p.st.Pending = nil
	rec["D-0003"] = unread("approve", RulesUnreadTries+3, since)
	rec["D-0001"] = unread("approve", RulesUnreadTries+2, since) // dispatcher が 10 を見ないまま進んだ（止まっていた）
	writeMerge(rec)
	p.rulesetUnread(now)
	if len(p.st.Pending) != 1 || p.st.Pending[0].Issue != "D-0001" {
		t.Fatalf("届けた続きを二度積んだ・新しく上限に届いた課題を積まない: %+v", p.st.Pending)
	}
	// 読めて消えたあと、新しい続きが上限に届けば、もう 1 回届ける
	p.st.Pending = nil
	delete(rec, "D-0001")
	rec["D-0003"] = contract.Merging{Row: 3, Sha: head, Decision: "approve", Approved: "2026-12-17T00:00:00Z"}
	writeMerge(rec)
	p.rulesetUnread(now)
	if len(p.st.Pending) != 0 || len(p.st.RulesetUnread) != 0 {
		t.Fatalf("続きが消えたのに積んだ・印を捨てない: %+v %+v", p.st.Pending, p.st.RulesetUnread)
	}
	rec["D-0003"] = unread("approve", RulesUnreadTries, "2026-12-12T01:00:00Z")
	writeMerge(rec)
	p.rulesetUnread(now)
	if len(p.st.Pending) != 1 || p.st.Pending[0].Issue != "D-0003" {
		t.Fatalf("新しい続きで届け直さない: %+v", p.st.Pending)
	}
	// 決まった（dispatcher がマージした）・fix の判定は届けない
	p.st.Pending, p.st.RulesetUnread = nil, map[string]string{}
	m := unread("approve", RulesUnreadTries, since)
	m.Merged = head
	f := unread("fix", RulesUnreadTries, since)
	writeMerge(map[string]contract.Merging{"D-0001": m, "D-0003": f})
	p.rulesetUnread(now)
	if len(p.st.Pending) != 0 {
		t.Fatalf("決まった・fix の判定で届けた: %+v", p.st.Pending)
	}
	// オーナーのマージを待つ判定（needs_human・merge: person の approve〈approved が無い〉）は、前のバージョンが数を残していても
	// 届けない（回し直しの守りが見るのは dispatcher が自分でマージする approve だけ。ADR-0086 決めたこと 3）
	h := unread("approve", RulesUnreadTries, since)
	h.Decision = "needs_human"
	person := unread("approve", RulesUnreadTries, since)
	person.Approved = ""
	writeMerge(map[string]contract.Merging{"D-0001": h, "D-0003": person})
	p.rulesetUnread(now)
	if len(p.st.Pending) != 0 {
		t.Fatalf("オーナーのマージを待つ判定で届けた: %+v", p.st.Pending)
	}
}
