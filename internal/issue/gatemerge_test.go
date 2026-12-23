package issue

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/dispatcher"
	"andon/internal/gate"
	"andon/internal/ledger"
	waitinglist "andon/internal/waiting"
)

// gate とマージの場面（tests/andon-dispatcher.sh の節 2・3・3b・4・4a・4b・4d-2・4h・9・9b・9c・9e・10 から移した。
// ADR-0034 決めたこと 12（言及））。土台は gateflow_test.go。

// route は merge が返した通知の行き先（dispatcher が積むか・記録だけか）。
func route(n contract.Notice, f dispatcher.Facts) dispatcher.Route {
	return dispatcher.RouteOf(dispatcher.Notification{Kind: n.Kind, Detail: n.Detail}, f)
}

func noticeOf(t *testing.T, res contract.Merge, kind string) contract.Notice {
	t.Helper()
	var got []contract.Notice
	for _, n := range res.Notify {
		if n.Kind == kind {
			got = append(got, n)
		}
	}
	if len(got) != 1 {
		t.Fatalf("通知 %s が 1 つでない: %+v", kind, res.Notify)
	}
	return got[0]
}

// gateSends は、担当 t7 に送った gate の文（[gate] <id>（ で始まるもの）。
func (f *gateflow) gateSends(id string) []string {
	var out []string
	for _, s := range f.sent() {
		if strings.HasPrefix(s, "t7\t[gate] "+id+"（") {
			out = append(out, strings.TrimPrefix(s, "t7\t"))
		}
	}
	return out
}

// 節 2: fix は理由を担当（issue.yaml の agent）へ hc send し、記録だけの通知にする。同じ review 入りでは二度回さない。
func TestGateFixSendsToWorker(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("説明を足す", "auto")
	f.toReview(id, "docs/a.md", `[{"severity":"major","file":"docs/a.md","line":1}]`)
	res := f.merge(id)
	sends := f.gateSends(id)
	if len(sends) != 1 || !strings.HasPrefix(sends[0], "[gate] "+id+"（説明を足す）: gate が fix を返した。理由: Must fix 以上が 1 件") {
		t.Fatalf("fix が担当に届いていない: %q", f.sent())
	}
	if f.exists(filepath.Join(f.gh, "merged")) || f.status(id) != "review" {
		t.Fatalf("fix なのにマージした・片付けた: %s", f.status(id))
	}
	n := noticeOf(t, res, "gate")
	if d, _ := n.Detail.(contract.GateDetail); d.Decision != "fix" || route(n, dispatcher.Facts{}) != dispatcher.Record {
		t.Fatalf("gate: fix を記録だけにしていない: %+v", n)
	}
	if again := f.merge(id); again.State != "skip" || len(again.Notify) != 0 || len(f.gateSends(id)) != 1 {
		t.Fatalf("同じ review 入りで二度 gate を回した: %+v %q", again, f.gateSends(id))
	}
}

// 節 3: needs_human は問い（from: gate・kind line）を kanban に出し、マージしない。レベル C は委譲 merge B の外。
// 2 回目のレビュアーの課題の id は <親>-r2 で、課題の通し番号を使わない。
// 節 3b: andon issue merge を2回打っても、同じ review 入りでは gate・問い・通知は1回だけ。記録が無くなっても、
// その review 入りのあとの gate の記録を引き継ぎ、問いも PR への書き込みも出し直さない（ADR-0017 受け入れ条件 7・ADR-0017 決めたこと 6）。
func TestGateNeedsHumanAsksOnce(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("説明を足す", "auto")
	f.toReview(id, "docs/a.md", `[{"severity":"major","file":"docs/a.md","line":1}]`)
	f.merge(id)
	f.kanban("t7", f.worktree(id), "start", id)
	f.toReview(id, "package/gate.json", `[]`)
	if rv := f.lastReviewer(id); rv != id+"-r2" {
		t.Fatalf("2 回目のレビュアーの課題の id が %s-r2 でない: %s", id, rv)
	}
	other := f.newIssue("次の課題", "auto")
	if want := "D-0002"; other != want {
		t.Fatalf("レビュアーの課題が通し番号を使った: 次の課題の id が %s（want %s）", other, want)
	}
	res := f.merge(id)
	q := f.question(id, 1)
	if q.From != "gate" || q.Kind != "line" || q.Options[0].Pick == nil || !*q.Options[0].Pick || !anyContains(q.Facts, "delegation: merge=B < tier C") {
		t.Fatalf("問いが無い・形が違う: %+v", q)
	}
	if out := f.kanban("", "", "questions"); !strings.Contains(out, id) {
		t.Fatalf("kanban に問いが無い: %s", out)
	}
	n := noticeOf(t, res, "asked")
	if d, _ := n.Detail.(contract.AskedDetail); d.N != 1 || d.Kind != "line" || route(n, dispatcher.Facts{}) != dispatcher.Deliver {
		t.Fatalf("通知 asked が無い・Chief of Staff に届けない: %+v", n)
	}
	if f.exists(filepath.Join(f.gh, "merged")) {
		t.Fatal("needs_human なのにマージした")
	}
	// 3b
	posted := f.count(filepath.Join(f.gh, "posted"), "status")
	if again := f.merge(id); again.State != "skip" || len(again.Notify) != 0 {
		t.Fatalf("2 回目の merge が何かをした: %+v", again)
	}
	if w := f.mergeRecord(id); w.Decision != "needs_human" || w.Row <= 0 {
		t.Fatalf("merge の記録に決めたことが無い: %+v", w)
	}
	if err := os.Remove(dispatcher.MergePath(f.l.Slug)); err != nil {
		t.Fatal(err)
	}
	if again := f.merge(id); again.State != "skip" || len(again.Notify) != 0 {
		t.Fatalf("記録が無くなったら、gate の記録を引き継がずに回し直した: %+v", again)
	}
	if w := f.mergeRecord(id); w.Decision != "needs_human" {
		t.Fatalf("gate の記録から決めたことを引き継いでいない: %+v", w)
	}
	if f.exists(filepath.Join(f.l.Library(id), "questions", "2.json")) || f.count(filepath.Join(f.gh, "posted"), "status") != posted {
		t.Fatal("2 回目の merge で問い・PR への書き込みを出し直した")
	}
}

func anyContains(ss []string, sub string) bool {
	for _, s := range ss {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// 節 4: merge: person は approve でもマージせず、通知 gate を Chief of Staff に届けて止まる（オーナーがマージする）。
func TestGatePersonApproveStops(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("オーナーがマージする", "person")
	f.toReview(id, "docs/a.md", `[]`)
	res := f.merge(id)
	n := noticeOf(t, res, "gate")
	if d, _ := n.Detail.(contract.GateDetail); d.Decision != "approve" || res.Auto || route(n, dispatcher.Facts{AutoMerge: res.Auto}) != dispatcher.Deliver {
		t.Fatalf("通知 gate（approve）を Chief of Staff に届けない: %+v auto=%v", n, res.Auto)
	}
	if f.exists(filepath.Join(f.gh, "merged")) || f.merges() != 0 || f.status(id) != "review" {
		t.Fatal("merge: person なのにマージした")
	}
}

// questions は kanban show --json の問いの並び（n・status・answer）。
func (f *gateflow) questions(id string) []struct {
	N              int
	Status, Answer string
} {
	f.t.Helper()
	var v struct {
		Questions []struct {
			N      int    `json:"n"`
			Status string `json:"status"`
			Answer string `json:"answer"`
		} `json:"questions"`
	}
	if err := json.Unmarshal([]byte(f.kanban("", "", "show", id, "--json")), &v); err != nil {
		f.t.Fatal(err)
	}
	out := make([]struct {
		N              int
		Status, Answer string
	}, len(v.Questions))
	for i, q := range v.Questions {
		out[i].N, out[i].Status, out[i].Answer = q.N, q.Status, q.Answer
	}
	return out
}

// open は受け取られていない（received でない）問いの数。
func (f *gateflow) open(id string) int {
	n := 0
	for _, q := range f.questions(id) {
		if q.Status != "received" {
			n++
		}
	}
	return n
}

// polls は merge が PR の head を GitHub に聞いた回数（偽の gh の読みの種類 poll）。
func (f *gateflow) polls() int { return f.count(filepath.Join(f.gh, "reads"), "poll 7") }

// toGate は担当が commit・PR・レビュー（指摘なし）・submit まで進め、dispatcher の巡が gate を回した形にする。
func (f *gateflow) toGate(id, path string) contract.Merge {
	f.t.Helper()
	f.toReview(id, path, `[]`)
	return f.merge(id)
}

// mergeMain は GitHub の側で、別の PR を main に入れてから課題 id の PR の branch に main を取り込む（取り込みの形の head。
// 担当の worktree は取ってこない）。PR の事実の head を取り込んだ commit にし、それを返す。
func (f *gateflow) mergeMain(id string) string {
	f.t.Helper()
	up := filepath.Join(f.t.TempDir(), "upd")
	f.git("", "clone", "-q", f.origin, up)
	f.write(filepath.Join(up, "main-"+id+".md"), "m\n")
	f.git(up, "add", "-A")
	f.git(up, "commit", "-qm", "別の PR")
	f.git(up, "push", "-q", "origin", "HEAD:main")
	f.git(up, "checkout", "-q", "-b", "pr", "origin/demo/"+id)
	f.git(up, "merge", "-q", "--no-edit", "main")
	f.git(up, "push", "-q", "origin", "HEAD:demo/"+id)
	head := f.git(up, "rev-parse", "HEAD")
	v := f.view()
	v["headRefOid"] = head
	f.setView(v)
	f.head = head
	return head
}

// 節 4a（merge: person の approve）: 判定のあとに review のうちに PR の head が動いたら、1分に1回だけ聞いて気づき、今の head で
// gate を回し直す。report.json の commit と違うので fix を担当へ送り、fix のあとは聞かない（担当が submit し直す。dispatcher.md §5 の P6a）。
func TestGateRegatesWhenHeadMovesAfterApprove(t *testing.T) {
	f := newGateflow(t)
	pa := f.newIssue("approve のあとに push される", "person")
	f.toGate(pa, "docs/a.md")
	old := f.head
	if f.hv(pa) != "approve "+old {
		t.Fatalf("前提: gate が approve を決めていない: %s", f.hv(pa))
	}
	if !regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T`).MatchString(f.mergeRecord(pa).Polled) {
		t.Fatalf("決めたときに polled を書いていない: %+v", f.mergeRecord(pa))
	}
	f.work(pa, "docs/z.md")
	n := f.polls()
	if res := f.merge(pa); res.State != "skip" || len(res.Notify) != 0 {
		t.Fatalf("1分たたないうちに回し直した: %+v", res)
	}
	if f.polls() != n || f.hv(pa) != "approve "+old {
		t.Fatalf("1分たたないうちに PR の head を GitHub に聞いた: %d 回", f.polls()-n)
	}
	f.due(pa)
	res := f.merge(pa)
	if f.polls() != n+1 {
		t.Fatalf("PR の head を聞いた回数が1回でない: %d 回", f.polls()-n)
	}
	if !hasLog(res, pa+" の PR https://github.com/example/app/pull/7 の head が gate の判定（approve）のあとに動いた（"+old[:12]+" → "+f.head[:12]+"）。gate を回し直す") {
		t.Fatalf("回し直しをログに書いていない: %q", res.Log)
	}
	if f.hv(pa) != "fix "+f.head || f.gateRecord(pa, f.head) == nil {
		t.Fatalf("今の head で gate を回し直していない: %s", f.hv(pa))
	}
	if s := f.gateSends(pa); len(s) != 1 || !regexp.MustCompile(`: gate が fix を返した。理由: .*report.json の commit が PR の head と違う`).MatchString(s[0]) {
		t.Fatalf("回し直した gate の fix が担当に届いていない: %q", f.sent())
	}
	f.due(pa)
	n = f.polls()
	f.merge(pa)
	if f.polls() != n {
		t.Fatal("fix を決めたあとも PR の head を聞いた（担当が submit し直す）")
	}
}

// 節 4a（merge: auto の needs_human）: 判定のあとに PR の head が動いたら、前の head の gate の問いを閉じて回し直し、
// gate の見ていない head はマージしない。問いは head が動いたのを見た時でなく、gate が今の head で決めた時に閉じる。
func TestGateRegatesWhenHeadMovesAfterNeedsHuman(t *testing.T) {
	f := newGateflow(t)
	pn := f.newIssue("needs_human のあとに push される", "auto")
	f.toGate(pn, "package/gate.json")
	old := f.head
	if f.hv(pn) != "needs_human "+old || f.question(pn, 1).From != "gate" {
		t.Fatalf("前提: needs_human の問いが無い: %s", f.hv(pn))
	}
	f.work(pn, "docs/z.md")
	f.due(pn)
	f.merge(pn)
	if f.hv(pn) != "fix "+f.head {
		t.Fatalf("needs_human のあとに head が動いても回し直していない: %s", f.hv(pn))
	}
	if f.open(pn) != 0 {
		t.Fatalf("前の head の gate の問いが閉じていない: %+v", f.questions(pn))
	}
	if y := f.read(filepath.Join(f.l.Dir, "issues", pn, "questions.yaml")); !strings.Contains(y, "PR の head が動いた（"+old[:12]+" → "+f.head[:12]+"）。gate が今の head で決め直した") {
		t.Fatalf("gate の問いに head が動いたことを答えていない: %s", y)
	}
	if f.exists(filepath.Join(f.l.Library(pn), "questions", "2.json")) {
		t.Fatal("回し直した gate が fix なのに問いを出した")
	}
	if f.merges() != 0 || f.exists(filepath.Join(f.gh, "merged")) {
		t.Fatal("merge: auto の課題を gate の見ていない head でマージした")
	}
}

// 節 4a（rebase）: needs_human の問いが開いたまま、担当が doing に戻って新しい head を出した（review の外で head が動いた）。
// submit は前の head についての gate の問いを数えずに review にし（数えずに押し切った問いの番号を log.jsonl に残す）、gate が今の head で
// 決めたときにその問いを閉じる。閉じ損ねた前の head の問い（閉じる前にオーナーが答えた。古い語の事実の行）は、次の merge で答えを残して受け取る。
func TestGateClosesOldHeadQuestionAfterRebase(t *testing.T) {
	f := newGateflow(t)
	pb := f.newIssue("needs_human のあとに rebase する", "auto")
	f.toGate(pb, "package/gate.json")
	old := f.head
	if f.hv(pb) != "needs_human "+old || f.question(pb, 1).From != "gate" {
		t.Fatalf("前提: needs_human の問いが無い: %s", f.hv(pb))
	}
	f.kanban("t7", f.worktree(pb), "start", pb)
	f.toReview(pb, "package/gate.json", `[]`) // 前の head についての gate の問いが開いたまま submit が通る
	if f.status(pb) != "review" {
		t.Fatal("rebase のあとの submit が review にしていない")
	}
	f.merge(pb)
	if f.hv(pb) != "needs_human "+f.head {
		t.Fatalf("今の head で gate を回していない: %s", f.hv(pb))
	}
	qs := f.questions(pb)
	if len(qs) != 2 || qs[0].Status != "received" || qs[1].Status != "open" {
		t.Fatalf("前の head の問いを閉じ、今の head の問いを開いたままにしていない: %+v", qs)
	}
	if y := f.read(filepath.Join(f.l.Dir, "issues", pb, "questions.yaml")); !strings.Contains(y, "PR の head が動いた（"+old[:12]+" → "+f.head[:12]+"）。gate が今の head で決め直した") {
		t.Fatal("前の head の gate の問いに、閉じた理由を答えていない")
	}
	q2 := f.question(pb, 2)
	rec := filepath.Join(f.l.Library(pb), "gate", f.head+".json")
	if q2.From != "gate" || !anyFact(q2.Facts, func(s string) bool { return strings.HasPrefix(s, "gate の記録 ") && strings.HasSuffix(s, " "+rec) }) {
		t.Fatalf("今の head の gate の問いを出していない: %+v", q2)
	}
	forced := false
	for _, r := range f.rows() {
		if r.ID == pb && r.Change["status"] == "review" {
			b, _ := json.Marshal(r.Change["forced"])
			forced = string(b) == "[1]"
		}
	}
	if !forced {
		t.Fatal("submit が数えずに押し切った問いの番号を log.jsonl に残していない")
	}
	// 閉じ損ねた前の head の問い（事実の行は 2026-11-20 までの語。ADR-0040 決めたこと 7）
	f.kanban("dispatcher", "", "ask", pb, "マージするか", "--kind", "line")
	oldFact := "ゲートの記録 " + filepath.Join(f.l.Library(pb), "gate", old+".json") // 古い語を読む（ADR-0040 決めたこと 7）
	old3, _ := json.Marshal(contract.Question{Kind: "line", Question: "マージするか", Facts: []string{oldFact},
		Options: []contract.Option{{Label: "オーナーが PR を読んでマージする", Pick: ptr(true)}, {Label: "担当に直させる"}}, From: "gate"})
	f.write(filepath.Join(f.l.Library(pb), "questions", "3.json"), string(old3))
	f.kanban("t5", "", "answer", pb+"#3", "オーナーの答え")
	f.merge(pb)
	qs = f.questions(pb)
	if len(qs) != 3 || qs[2].Status != "received" || qs[2].Answer != "オーナーの答え" {
		t.Fatalf("閉じ損ねた前の head の問いを、次の merge で閉じ直していない: %+v", qs)
	}
	if qs[1].Status != "open" {
		t.Fatal("閉じ直すときに今の head の gate の問いまで閉じた")
	}
}

func anyFact(ss []string, ok func(string) bool) bool {
	for _, s := range ss {
		if ok(s) {
			return true
		}
	}
	return false
}

func (f *gateflow) rows() []ledger.Row {
	f.t.Helper()
	rows, err := f.l.ReadLog()
	if err != nil {
		f.t.Fatal(err)
	}
	return rows
}

// 節 4a（ADR-0068 受け入れ条件 6・7）: needs_human の問いが開いたまま、GitHub の側で PR の branch に main が取り込まれた。merge は
// head が動いたのに気づいて gate を回し直し、gate は前と同じ needs_human とレビューを引き継ぐ（記録に carried_from）。問いは閉じず、
// 新しい問いも通知 gate も PR へのコメントも足さず、判断待ちの一覧に行が残る。止めて外すと問いを出し直す（問いの無い needs_human に
// しない）。ふつうの commit は形に合わないので、前の問いを閉じて差し戻す。
func TestGateCarriesNeedsHumanOnMergedMain(t *testing.T) {
	f := newGateflow(t)
	pc := f.newIssue("needs_human のあとに main を取り込まれる", "auto")
	first := f.toGate(pc, "package/gate.json")
	old := f.head
	if f.hv(pc) != "needs_human "+old || f.question(pc, 1).From != "gate" {
		t.Fatalf("前提: needs_human の問いが無い: %s", f.hv(pc))
	}
	if n := noticeOf(t, first, "gate"); route(n, dispatcher.Facts{}) != dispatcher.Record {
		t.Fatalf("前提: needs_human の通知 gate が記録だけでない: %+v", n)
	}
	comments := f.count(filepath.Join(f.gh, "posted"), "comment")
	head := f.mergeMain(pc)
	f.due(pc)
	res := f.merge(pc)
	if f.hv(pc) != "needs_human "+head {
		t.Fatalf("取り込みの形の head で gate を回し直していない: %s", f.hv(pc))
	}
	rec := f.gateRecord(pc, head)
	if rv, _ := rec["review"].(map[string]any); rec["carried_from"] != old || rv["state"] != "current" {
		t.Fatalf("取り込みの形の head で前の判定とレビューを引き継いでいない: %v", rec)
	}
	if f.open(pc) != 1 || f.exists(filepath.Join(f.l.Library(pc), "questions", "2.json")) {
		t.Fatalf("取り込みの形の head で gate の問いを閉じた・出し直した: %+v", f.questions(pc))
	}
	if len(notices(res, "gate")) != 0 || len(notices(res, "asked")) != 0 {
		t.Fatalf("取り込みの形の head で通知を足した: %+v", res.Notify)
	}
	if f.count(filepath.Join(f.gh, "posted"), "comment") != comments {
		t.Fatal("取り込みの形の head で PR にコメントを書いた")
	}
	if !hasLog(res, pc+" の gate は取り込みの形の head "+head[:12]+" で前の判定（needs_human）を引き継いだ") {
		t.Fatalf("引き継いだことをログに書いていない: %q", res.Log)
	}
	if !f.waitingRow(pc, pc+"#1") {
		t.Fatal("判断待ちの一覧から行が消えた")
	}
	why := f.kanban("t5", "", "add", "取り込んだ課題を止めた理由", "--profile", "claude", "--repo", "github.com/example/app")
	if rc, _, errb := f.andon("t5", "", "", "hold", pc, why); rc != 0 {
		t.Fatalf("止める口が落ちた: %s", errb)
	}
	f.due(pc)
	f.merge(pc)
	if qs := f.questions(pc); qs[0].Status != "received" {
		t.Fatalf("止めたのに引き継いだ gate の問いを閉じない: %+v", qs)
	}
	if rc, _, errb := f.andon("t5", "", "", "unhold", pc); rc != 0 {
		t.Fatalf("外す口が落ちた: %s", errb)
	}
	f.due(pc)
	f.merge(pc)
	if f.hv(pc) != "needs_human "+head {
		t.Fatalf("外したあと同じ head で回し直していない: %s", f.hv(pc))
	}
	if f.open(pc) != 1 || f.question(pc, 2).From != "gate" {
		t.Fatalf("止めを外したあと、引き継いだ判定で gate の問いを出し直さない（問いの無い needs_human）: %+v", f.questions(pc))
	}
	if rec := f.gateRecord(pc, head); rec["carried_from"] != old {
		t.Fatalf("前提: 外したあとの gate が判定を引き継いでいない: %v", rec)
	}
	f.git(f.worktree(pc), "pull", "-q", "--ff-only", "origin", "demo/"+pc) // 担当が取り込みを受けてから足す
	f.work(pc, "docs/z.md")
	f.due(pc)
	f.merge(pc)
	if f.hv(pc) != "fix "+f.head || f.open(pc) != 0 {
		t.Fatalf("ふつうの commit で前の問いを閉じて差し戻していない: %s %+v", f.hv(pc), f.questions(pc))
	}
}

// waitingRow は、判断待ちの一覧（andon waiting list）に課題 id の問い q の行があるか。
func (f *gateflow) waitingRow(id, q string) bool {
	f.t.Helper()
	res, _, err := waitinglist.Read(f.root, time.Now())
	if err != nil {
		f.t.Fatalf("判断待ちの一覧が読めない: %v", err)
	}
	for _, it := range res.Items {
		if it.ID == id && it.Question == q {
			return true
		}
	}
	return false
}

// 節 4a（ADR-0068 受け入れ条件 9。ADR-0068 決めたこと 12）: 取り込んだ head で checks が落ちると、gate が差し戻し、担当へ届く文に git pull --ff-only の 1 文が
// 入る。担当が取り込みを受けて直したあとの gate の問いに、予約のあとに検査が落ちたことの 1 文が入る。
func TestGateFixOnMergedMainTellsPull(t *testing.T) {
	const fact = "予約のあと、main を取り込んだ検査が落ちたので担当が直した"
	f := newGateflow(t)
	pd := f.newIssue("取り込んだ head の検査が落ちる", "person")
	f.toGate(pd, "package/gate.json")
	if f.hv(pd) != "needs_human "+f.head || anyContains(f.question(pd, 1).Facts, fact) {
		t.Fatalf("前提: needs_human を決めていない・取り込みの無い課題の問いに予約のあとの 1 文がある: %s %+v", f.hv(pd), f.question(pd, 1))
	}
	head := f.mergeMain(pd)
	f.checks("COMPLETED", "FAILURE")
	f.due(pd)
	f.merge(pd)
	if f.hv(pd) != "fix "+head {
		t.Fatalf("取り込んだ head の checks が落ちても差し戻していない: %s", f.hv(pd))
	}
	if s := f.gateSends(pd); len(s) != 1 || !regexp.MustCompile(`: gate が fix を返した。.*直す前に git pull --ff-only で branch の先を受ける。`).MatchString(s[0]) {
		t.Fatalf("取り込んだ head の差し戻しの文に git pull --ff-only の 1 文が無い: %q", f.sent())
	}
	f.checks("COMPLETED", "SUCCESS")
	f.kanban("t7", f.worktree(pd), "start", pd)
	f.git(f.worktree(pd), "pull", "-q", "--ff-only", "origin", "demo/"+pd)
	f.toGate(pd, "package/gate.json")
	if f.hv(pd) != "needs_human "+f.head {
		t.Fatalf("直したあと needs_human を決めていない: %s", f.hv(pd))
	}
	last := f.questions(pd)
	if q := f.question(pd, last[len(last)-1].N); q.From != "gate" || len(q.Facts) == 0 || q.Facts[0] != fact {
		t.Fatalf("直したあとの gate の問いに予約のあとの 1 文が無い: %+v", q)
	}
}

// 節 4a（ADR-0068 受け入れ条件 3）: 仕組みが働く repo（ruleset が base の最新と印 andon/gate を求める）で gate が通した approve の
// review の課題は、オーナーが ruleset を戻して働かない repo に変わると、次の巡で同じ head のまま gate が回し直される（働かない repo
// では取り込みが打たれず、列で待つ approve は回し直さないと動かない）。回し直した gate は古い base を差し戻しの理由にしないので、
// main が検査の置き場を変えていても approve を返す（ADR-0086 決めたこと 3）。ruleset が今のままの間・読めない巡・PR が open でない
// 間と、回し直したあとは回し直さない。
func TestGateRegatesWhenRulesetDropped(t *testing.T) {
	f := newGateflow(t)
	f.write(filepath.Join(f.gh, "rules.json"), `[{"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": true,
  "required_status_checks": [{"context": "tests"}, {"context": "go"}, {"context": "andon/gate"}]}}]`)
	// dispatcher が自分でマージする課題で、PR が main より遅れている: approve は gh pr merge を打たずに列で取り込みを待つ
	// （merge の記録に approved を残す）。オーナーのマージを待つ判定（merge: person の approve・needs_human）は回し直さないので
	// （ADR-0086 決めたこと 3）、ここでは列で待つ approve を見る
	f.write(filepath.Join(f.gh, "compare.json"), `{"ahead_by":3,"files":[{"filename":"tests/x.sh","previous_filename":null}]}`)
	pr8 := f.newIssue("働く repo で古い base のまま通る", "auto")
	f.toGate(pr8, "docs/a.md")
	head := f.head
	if f.hv(pr8) != "approve "+head || f.mergeRecord(pr8).Approved == "" || f.merges() != 0 {
		t.Fatalf("前提: 働く repo で gate が approve を決めて列で待っていない: %s %+v merges=%d", f.hv(pr8), f.mergeRecord(pr8), f.merges())
	}
	if rec := f.gateRecord(pr8, head); rec["reserve_update"] != true {
		t.Fatalf("前提: 記録に reserve_update が無い: %v", rec)
	}
	if _, has := f.gateRecord(pr8, head)["base_ahead"]; has {
		t.Fatalf("記録に base_ahead を書いた（ADR-0086 決めたこと 3）: %v", f.gateRecord(pr8, head))
	}
	regated := func(res contract.Merge) bool {
		for _, l := range res.Log {
			if strings.HasPrefix(l, pr8+" の gate の判定") && strings.Contains(l, "gate を回し直す") {
				return true
			}
		}
		return false
	}
	f.due(pr8)
	if res := f.merge(pr8); f.hv(pr8) != "approve "+head || regated(res) {
		t.Fatalf("ruleset が今のままなのに回し直した: %s %q", f.hv(pr8), res.Log)
	}
	// 既定の branch か ruleset が読めない巡（権限・404・形が違う）は、働かない repo に変わったと読まず、回し直さない
	for _, c := range []struct{ name, file, body, why string }{
		{"branchfail", "branchfail", "HTTP 404: Not Found (https://api.github.com/repos/example/app)\n", "既定の branch が読めない: "},
		{"rulesfail", "rulesfail", "HTTP 403: Resource not accessible by integration\n", "ruleset が読めない: "},
		{"shape", "rules.json", `{"message":"Not Found"}`, "ruleset の規則が読めない（配列でない）"},
	} {
		keep := f.read(filepath.Join(f.gh, c.file))
		f.write(filepath.Join(f.gh, c.file), c.body)
		f.due(pr8)
		sent := len(f.sent())
		res := f.merge(pr8)
		if f.hv(pr8) != "approve "+head || len(f.sent()) != sent || regated(res) {
			t.Fatalf("読めない巡（%s）で gate を回し直した・担当に直しを送った: %s %q", c.name, f.hv(pr8), res.Log)
		}
		if !hasLog(res, pr8+" の仕組みが働く repo かを確かめられない（"+c.why) {
			t.Fatalf("読めない巡（%s）を聞き直すとログに書いていない: %q", c.name, res.Log)
		}
		if keep == "" {
			_ = os.Remove(filepath.Join(f.gh, c.file))
		} else {
			f.write(filepath.Join(f.gh, c.file), keep)
		}
	}
	if err := os.Remove(filepath.Join(f.gh, "rules.json")); err != nil { // オーナーが ruleset を戻した
		t.Fatal(err)
	}
	// PR が open でない（閉じた・マージされた）間は回し直さない（担当に直しを送らない。片付けの道に任せる）
	v := f.view()
	v["state"] = "CLOSED"
	f.setView(v)
	f.due(pr8)
	sent := len(f.sent())
	if res := f.merge(pr8); f.hv(pr8) != "approve "+head || len(f.sent()) != sent || regated(res) {
		t.Fatalf("閉じた PR の gate を回し直した・担当に直しを送った: %s %q", f.hv(pr8), res.Log)
	}
	v["state"] = "OPEN"
	f.setView(v)
	f.due(pr8)
	res := f.merge(pr8)
	if !hasLog(res, pr8+" の gate の判定（approve）は、仕組みが働く repo として列で取り込みを待つが、repo が働かない repo に変わった（ruleset が base の最新も印 andon/gate も求めていない）。gate を回し直す") {
		t.Fatalf("回し直しをログに書いていない: %q", res.Log)
	}
	if f.hv(pr8) != "approve "+head {
		t.Fatalf("働かない repo に変わって回し直した gate が approve でない: %s", f.hv(pr8))
	}
	rec := f.gateRecord(pr8, head)
	reasons, _ := rec["reasons"].([]any)
	if _, has := rec["reserve_update"]; has || len(reasons) != 0 {
		t.Fatalf("回し直した gate が、main で検査の置き場が動いた PR を通していない: %v", rec)
	}
	if s := f.gateSends(pr8); len(s) != 0 {
		t.Fatalf("回し直した gate が担当に直しを送った: %q", s)
	}
	// 働かない repo では列で待たず、dispatcher がマージする（回し直しはもうしない）
	f.due(pr8)
	if res := f.merge(pr8); f.merges() != 1 || regated(res) {
		t.Fatalf("回し直して働かない repo の approve を決めたあと、マージせずに回し直した: merges=%d %s %q", f.merges(), f.hv(pr8), res.Log)
	}
}

// settleNotices は settle の出力の kind の通知。
func settleNotices(res contract.Settle, kind string) []contract.Notice {
	var out []contract.Notice
	for _, n := range res.Notify {
		if n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

func mergedBy(t *testing.T, n []contract.Notice, pr, sha, by string) contract.Notice {
	t.Helper()
	if len(n) != 1 {
		t.Fatalf("通知 merged が 1 つでない: %+v", n)
	}
	if d, _ := n[0].Detail.(contract.MergedDetail); d.PR != pr || d.Sha != sha || d.By != by || d.Held != "" {
		t.Fatalf("通知 merged の中身が違う: %+v（want pr %s・sha %s・by %s）", n[0].Detail, pr, sha, by)
	}
	return n[0]
}

// 節 4b: オーナーが GitHub でマージした（merge: person・needs_human）。dispatcher の巡は review の課題の PR を1分に1回だけ見て、
// MERGED なら gate の問い（重なったものも）を「オーナーがマージした」と閉じ、片付け（finish）、通知 merged（by: person）を記録だけに
// する。Chief of Staff が留守でも拾う（ADR-0017 決めたこと 8）。片付けは kanban done の行を書き、dispatcher はその行から影響と手直しを
// 拾う（dispatcher がマージしたときと同じ道。TestDoneRowQueuesFollowUps）。dispatcher.md §2.7
func TestGatePersonMergeSettles(t *testing.T) {
	const pr = "https://github.com/example/app/pull/7"
	f := newGateflow(t)
	hm := f.newIssue("オーナーがマージする課題", "person")
	f.toReview(hm, "package/gate.json", `[]`)
	f.round(hm)
	if f.question(hm, 1).From != "gate" {
		t.Fatal("前提: needs_human の問いが無い")
	}
	if rc, _, errb := f.andon(dispatcher.Name, "", `{"kind":"irreversible","question":"重なった gate の問い","options":[{"label":"オーナーが見る","pick":true},{"label":"x"}],"from":"gate"}`, "ask", hm, "-"); rc != 0 {
		t.Fatalf("重なった gate の問いを出せない: %s", errb)
	}
	f.kanban("t5", "", "answer", hm+"#2", "オーナーが見る") // answered のまま（received でない）
	n := f.states()
	f.settleDue(hm)
	f.round(hm)
	f.round(hm)
	if f.states() != n+1 {
		t.Fatalf("1分たたないうちに同じ PR を GitHub に聞き直した: %d 回", f.states()-n)
	}
	if f.status(hm) != "review" {
		t.Fatal("OPEN の PR の課題を片付けた")
	}
	f.personMerges()
	f.write(filepath.Join(f.hc, "live"), strings.Replace(f.read(filepath.Join(f.hc, "live")), "t5 chief-of-staff\n", "", 1)) // Chief of Staff は留守
	f.settleDue(hm)
	_, set := f.round(hm)
	if f.status(hm) != "done" {
		t.Fatalf("留守の間にオーナーがマージしたのに片付けない: %+v", set)
	}
	if f.open(hm) != 0 {
		t.Fatalf("gate の問いが閉じていない: %+v", f.questions(hm))
	}
	if y := f.read(filepath.Join(f.l.Dir, "issues", hm, "questions.yaml")); !strings.Contains(y, "オーナーがマージした（"+pr+"）") {
		t.Fatalf("gate の問いに「オーナーがマージした」と記録していない: %s", y)
	}
	if n := mergedBy(t, settleNotices(set, "merged"), pr, f.head, "person"); route(n, dispatcher.Facts{Gated: true}) != dispatcher.Deliver {
		t.Fatalf("通知 merged（by: person）を届ける扱いにしていない: %+v", n)
	}
	if f.merges() != 0 {
		t.Fatal("オーナーがマージする課題に gh pr merge を打った")
	}
	if _, ok := f.settleRecord()[hm]; ok {
		t.Fatal("片付けたあとも settle の記録に残った")
	}
	done := false
	for _, r := range f.rows() {
		done = done || r.ID == hm && r.Change["status"] == "done"
	}
	if !done {
		t.Fatal("片付けが kanban の done の行を書いていない（dispatcher が影響と手直しを拾う元）")
	}
}

// 節 4d-2: merge: auto の課題を、dispatcher の gh pr merge の直前にオーナーが同じ head でマージした。gh pr merge は失敗するが、
// 読み直して MERGED・head が gate と同じなら問い（irreversible の誤報）を出さず、オーナーがマージしたときの道（§2.7）で片付ける。
// gate の記録の merged は書かない。
func TestGateOwnerMergedFirst(t *testing.T) {
	const pr = "https://github.com/example/app/pull/7"
	f := newGateflow(t)
	hm := f.newIssue("オーナーが先にマージする", "auto")
	f.toReview(hm, "docs/a.md", `[]`)
	f.write(filepath.Join(f.gh, "race"), "")
	n := f.states()
	m, set := f.round(hm)
	if f.merges() != 1 {
		t.Fatalf("前提: gh pr merge を打っていない: %d", f.merges())
	}
	if f.status(hm) != "done" {
		t.Fatalf("オーナーが先にマージしたのに片付けない: %+v %+v", m, set)
	}
	if hasLog(m, " をマージしない") || len(notices(m, "asked")) != 0 || len(settleNotices(set, "asked")) != 0 {
		t.Fatalf("オーナーが先にマージしただけで問いを出した: %q %+v", m.Log, m.Notify)
	}
	if rec := f.gateRecord(hm, f.head); rec["decision"] != "approve" || rec["merged"] == true {
		t.Fatalf("オーナーのマージなのに gate の記録に merged を書いた: %v", rec)
	}
	var merged []contract.Notice
	for _, n := range append(append([]contract.Notice{}, m.Notify...), set.Notify...) {
		if n.Kind == "merged" {
			merged = append(merged, n)
		}
	}
	if n := mergedBy(t, merged, pr, f.head, "person"); route(n, dispatcher.Facts{Gated: true}) != dispatcher.Deliver {
		t.Fatalf("通知 merged（by: person）を届ける扱いにしていない: %+v", n)
	}
	if f.mergeRecord(hm).Approved != "" {
		t.Fatalf("approve の待ちを残した: %+v", f.mergeRecord(hm))
	}
	if _, ok := f.settleRecord()[hm]; ok {
		t.Fatal("片付けたあとも settle の記録に残った")
	}
	if f.states() != n+2 {
		t.Fatalf("読み直しと片付けの読みのほかに同じ PR を聞いた: %d 回", f.states()-n)
	}
}

// 節 4h: Chief Engineer の課題（profile chief-engineer）の文書の PR をオーナーがマージした。gate は回さず（dispatcher は settle だけを
// 打つ）、review にいれば片付けて、通知 merged（by: person）を Chief of Staff に届ける。doing の間（オーナーと話している）は PR を
// 読むだけで片付けない（マージされたことは記録し、review に入ったら GitHub に聞き直さずに片付ける）。dispatcher.md §2.7・ADR-0056 決めたこと 6
func TestGateEngineerDocMergedByOwner(t *testing.T) {
	const pr = "https://github.com/example/app/pull/7"
	f := newGateflow(t)
	ce := f.kanban("t5", "", "add", "設計を文書にする", "--profile", "chief-engineer", "--repo", "github.com/example/app")
	f.git(f.app, "fetch", "-q", "origin")
	f.git(f.app, "worktree", "add", "-q", "-b", "demo/"+ce, f.worktree(ce), "origin/main")
	f.kanban("t5", "", "set", ce, "branch=demo/"+ce, "worktree="+f.worktree(ce)) // andon design start の代わり
	f.kanban("t7", f.worktree(ce), "start", ce)
	f.appendTo(filepath.Join(f.hc, "live"), "t7 "+ce+"\n")
	f.work(ce, "docs/adr/0001-design.md")
	f.worker(ce, "report", "--pr", pr)
	f.personMerges()
	n := f.states()
	set := f.settle(ce)
	if f.status(ce) != "doing" || len(settleNotices(set, "merged")) != 0 {
		t.Fatalf("doing の Chief Engineer の課題の PR を片付けた・知らせた: %+v", set)
	}
	if f.states() != n+1 || f.settleRecord()[ce].State != "MERGED" {
		t.Fatalf("doing の Chief Engineer の課題の PR を読まない・マージを記録しない: %+v", f.settleRecord()[ce])
	}
	f.kanban("t7", f.worktree(ce), "review", ce)
	set = f.settle(ce)
	if f.status(ce) != "done" {
		t.Fatalf("オーナーがマージした Chief Engineer の文書の PR を片付けない: %+v", set)
	}
	if f.exists(f.worktree(ce)) || strings.Contains(f.read(filepath.Join(f.hc, "live")), "t7 "+ce+"\n") {
		t.Fatal("Chief Engineer の課題を done にしたが worktree・端末が残った")
	}
	if n := mergedBy(t, settleNotices(set, "merged"), pr, f.head, "person"); route(n, dispatcher.Facts{Engineer: true}) != dispatcher.Deliver {
		t.Fatalf("通知 merged（by: person）を Chief of Staff に届けない: %+v", n)
	}
	if f.exists(filepath.Join(f.l.Library(ce), "gate")) || f.merges() != 0 {
		t.Fatal("Chief Engineer の課題に gate を回した・gh pr merge を打った")
	}
	if again := f.settle(ce); len(again.Notify) != 0 {
		t.Fatalf("片付けた Chief Engineer の課題をまた知らせた: %+v", again)
	}
}

// rest は、偽の gh に打った gate が読む REST（PR のファイル・差分・作者・既定の branch・compare）の数。
// 今の gate は compare を読まない（ADR-0086 決めたこと 3）。数えるのは、読み戻したら気づくため。
func (f *gateflow) rest() int {
	re := regexp.MustCompile(`^api --paginate --slurp repos/[^ ]+/pulls/[0-9]+/files$|^pr diff |^api user|^api repos/[^/ ]+/[^/ ]+ |^api repos/[^/ ]+/[^/ ]+/compare/`)
	n := 0
	for _, l := range f.lines(filepath.Join(f.gh, "calls")) {
		if re.MatchString(l) {
			n++
		}
	}
	return n
}

func (f *gateflow) clearCalls() { f.write(filepath.Join(f.gh, "calls"), "") }

func countLog(ms []contract.Merge, sub string) int {
	n := 0
	for _, m := range ms {
		for _, l := range m.Log {
			if strings.Contains(l, sub) {
				n++
			}
		}
	}
	return n
}

// postedStatuses は、偽の gh に書いた commit status（印 andon/gate）のうち head についての数。
func (f *gateflow) postedStatuses(head string) int {
	n := 0
	for _, l := range f.lines(filepath.Join(f.gh, "posted")) {
		if strings.HasPrefix(l, "status ") && strings.Contains(l, head) {
			n++
		}
	}
	return n
}

// 節 9: gate のあと Chief of Staff が merge: person に変えたら、gh pr merge を打たず、次の巡で gate から回し直す
// （approve でも person なので止まる）。
func TestGateStopsWhenMergeKeyChanges(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("予約キーが変わる", "auto")
	f.toReview(id, "docs/a.md", `[]`)
	f.write(filepath.Join(f.gh, "hook"), "cd "+f.root+" && HC_TERMINAL_ID=t5 kanban set "+id+" merge=person >/dev/null\n") // gate の最後の書き込みのあと
	m, _ := f.round(id)
	if f.merges() != 0 {
		t.Fatal("gate のあと merge: person に変えたのにマージした")
	}
	if !regexp.MustCompile(id + ` をいまはマージしない.*予約キーが gate のあとに変わった`).MatchString(strings.Join(m.Log, "\n")) {
		t.Fatalf("止めた理由がログに無い: %q", m.Log)
	}
	f.round(id)
	if f.merges() != 0 || f.status(id) != "review" {
		t.Fatal("回し直しでマージした")
	}
	if n := f.postedStatuses(f.head); n != 2 {
		t.Fatalf("gate を回し直していない: 印を書いた回数 %d", n)
	}
}

// 節 9b: GitHub の checks が走っている間は gate が wait。merge の記録に決めたことを書かず問いも出さず、同じ head の checks が
// 走っている間は gate を回さず（REST 0 回）、通ればマージする。
func TestGateWaitsForRunningChecks(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("CI を待つ", "auto")
	f.checks("IN_PROGRESS", "")
	f.toReview(id, "docs/a.md", `[]`)
	f.clearCalls()
	m1, _ := f.round(id)
	if n := f.rest(); n != 2 {
		t.Fatalf("gate の1回で読む REST が files・diff の2回でない: %d %q", n, f.lines(filepath.Join(f.gh, "calls")))
	}
	f.clearCalls()
	m2, _ := f.round(id)
	m3, _ := f.round(id)
	if f.rest() != 0 || f.count(filepath.Join(f.gh, "calls"), "api graphql ") == 0 {
		t.Fatalf("checks が走っている間の巡で REST を読んだ・checks を読んでいない: %q", f.lines(filepath.Join(f.gh, "calls")))
	}
	if f.merges() != 0 || f.status(id) != "review" {
		t.Fatal("checks が走っているのにマージした")
	}
	ms := []contract.Merge{m1, m2, m3}
	if countLog(ms, id+" の gate は GitHub の checks を待つ: GitHub の checks がまだ走っている: test") != 1 || countLog(ms, id+" は GitHub の checks を待つ（gate は回さない）") != 2 {
		t.Fatalf("wait のあと checks が走っている間も gate を回し直した: %q %q %q", m1.Log, m2.Log, m3.Log)
	}
	if f.exists(filepath.Join(f.l.Library(id), "questions")) || f.exists(filepath.Join(f.l.Library(id), "gate")) || f.mergeRecord(id).Decision != "" {
		t.Fatal("wait で問い・gate の記録・決めたことを書いた")
	}
	f.checks("COMPLETED", "SUCCESS")
	f.round(id)
	if f.merges() != 1 || f.status(id) != "done" {
		t.Fatal("checks が通ったのにマージしない")
	}
}

// 節 9c: GitHub の checks が1つも無い間も、review に入ってから github_checks_wait_minutes を過ぎるまでは gate を回さず（REST 0 回）、
// 過ぎたら gate が needs_human を返して問いになる。
func TestGateWaitsForMissingChecks(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("CI がまだ付かない", "auto")
	f.write(filepath.Join(f.gh, "rollup.json"), "[]\n")
	f.toReview(id, "docs/a.md", `[]`)
	f.clearCalls()
	m1, _ := f.round(id)
	if f.rest() != 2 || !hasLog(m1, id+" の gate は GitHub の checks を待つ: GitHub の checks がまだ1つも無い") {
		t.Fatalf("none の wait で gate を回していない: %q", m1.Log)
	}
	f.clearCalls()
	m2, _ := f.round(id)
	m3, _ := f.round(id)
	if f.rest() != 0 || countLog([]contract.Merge{m2, m3}, id+" は GitHub の checks を待つ（gate は回さない）") != 2 {
		t.Fatalf("checks が1つも無い間の巡で REST を読んだ: %q", f.lines(filepath.Join(f.gh, "calls")))
	}
	// review に入った時刻を昔にする（同じ長さの時刻なので、dispatcher が読んだ位置はずれない）
	log := filepath.Join(f.l.Dir, "log.jsonl")
	var out []string
	for _, line := range f.lines(log) {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		if c, _ := r["change"].(map[string]any); r["id"] == id && c["status"] == "review" {
			line = strings.Replace(line, `"at":"`+r["at"].(string)+`"`, `"at":"2020-01-01T00:00:00Z"`, 1)
		}
		out = append(out, line)
	}
	f.write(log, strings.Join(out, "\n")+"\n")
	f.round(id)
	if q := f.question(id, 1); q.From != "gate" || !anyContains(q.Facts, "1つも無いまま") {
		t.Fatalf("待ち時間を過ぎた none で gate の needs_human の問いが出ない: %+v", q)
	}
}

// 節 9e: rate limit でない gh の失敗で gate が落ちたら、needs_human の問いにする（gh の上限の待ちにしない。ADR-0056 A7: 印が無いと
// オーナーもマージできないので、先頭〈推奨〉は原因を直して回し直す）。gh の上限で落ちたら、問いにも merge の記録の決めたことにもせず、
// 上限の待ち（rate-limited）を返す。どちらも gate の誤りの型で見分ける（ADR-0034 決めたこと 9）。
func TestGateFailureKinds(t *testing.T) {
	for _, c := range []struct {
		name, fail string
		limited    bool
	}{
		{"上限でない gh の失敗", "HTTP 502: Bad Gateway\n", false},
		{"gh の上限", "GraphQL: API rate limit exceeded for user ID 1.\n", true},
		{"2 行目に出た secondary の上限", "HTTP 403\ngh: You have exceeded a secondary rate limit. Please wait a few minutes before you try again.\n", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newGateflow(t)
			id := f.newIssue("gh が落ちる", "auto")
			f.toReview(id, "docs/a.md", `[]`)
			f.write(filepath.Join(f.gh, "ghfail"), c.fail)
			m := f.merge(id)
			if c.limited {
				if m.State != "rate-limited" || len(m.Notify) != 0 || f.mergeRecord(id).Decision != "" || f.exists(filepath.Join(f.l.Library(id), "questions")) {
					t.Fatalf("gh の上限で、上限の待ちにせず問いか決めたことにした: %+v %+v", m, f.mergeRecord(id))
				}
				return
			}
			if m.State == "rate-limited" {
				t.Fatalf("上限でない失敗を上限の待ちにした: %+v", m)
			}
			q := f.question(id, 1)
			if q.From != "gate" || !strings.Contains(q.Question, "判定できなかった") {
				t.Fatalf("rate limit でない終了コード 3 が needs_human の問いにならない: %+v", q)
			}
			if len(q.Options) < 2 || q.Options[0].Pick == nil || !*q.Options[0].Pick || !strings.Contains(q.Options[0].Label, "原因を直してから回し直す") || !strings.Contains(q.Options[1].Label, "オーナーが PR を読んで") {
				t.Fatalf("gate が判定できない問いの先頭が原因を直して回し直すでない: %+v", q.Options)
			}
			// 判定できなかった道も polled を書く。書かないと dispatcher は静かと読まず、1 分たつと毎巡 merge を打つ
			w := f.mergeRecord(id)
			if w.Decision != "needs_human" || !regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T`).MatchString(w.Polled) {
				t.Fatalf("gate が判定できない道が polled を書いていない: %+v", w)
			}
			polled, err := time.Parse("2006-01-02T15:04:05Z", w.Polled)
			if err != nil {
				t.Fatal(err)
			}
			if !dispatcher.MergeQuiet(w, true, true, polled.Add(30*time.Second)) {
				t.Fatalf("1 分内なのに merge を打つ（静かと読まない）: %+v", w)
			}
			if dispatcher.MergeQuiet(w, true, true, polled.Add(dispatcher.PRPoll)) {
				t.Fatalf("1 分たったのに merge を打たない: %+v", w)
			}
			// 1 分たって merge を打ったあとも polled が進み、また 1 分は静かになる（進めないと以後毎巡打つ）
			f.due(id)
			f.merge(id)
			w2 := f.mergeRecord(id)
			p2, err := time.Parse("2006-01-02T15:04:05Z", w2.Polled)
			if err != nil || !p2.After(time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)) || !dispatcher.MergeQuiet(w2, true, true, p2.Add(30*time.Second)) {
				t.Fatalf("1 分たった merge が polled を進めない: %+v", w2)
			}
		})
	}
}

// 節 10: gate のあとオーナーが委譲の merge を取り消したら、gh pr merge を打たず、回し直した gate の needs_human を問いにする。
func TestGateStopsWhenDelegationNarrowed(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("委譲が取り消される", "auto")
	f.toReview(id, "docs/a.md", `[]`)
	// オーナーが andon delegation narrow merge none を打った commit を先に作って外し、gate の最後の書き込みのあとに戻す
	t.Setenv("GIT_AUTHOR_NAME", "o")
	t.Setenv("GIT_AUTHOR_EMAIL", "owner@example.com")
	t.Chdir(f.root)
	var out, errb strings.Builder
	if rc := delegate.NarrowMain([]string{"merge", "none", "--evidence", "x"}, nil, &out, &errb); rc != 0 {
		t.Fatalf("委譲を狭められない: %s", errb.String())
	}
	t.Setenv("GIT_AUTHOR_NAME", "a")
	t.Setenv("GIT_AUTHOR_EMAIL", "agent@example.com")
	narrowed := f.git(f.plant, "rev-parse", "HEAD")
	f.git(f.plant, "reset", "-q", "--hard", "HEAD~1")
	f.write(filepath.Join(f.gh, "hook"), "git -C "+f.plant+" reset -q --hard "+narrowed+"\n")
	m, _ := f.round(id)
	if f.merges() != 0 {
		t.Fatal("gate のあと委譲を取り消したのにマージした")
	}
	if !regexp.MustCompile(id + ` をいまはマージしない.*委譲の merge が gate のあとに変わった（B → none）`).MatchString(strings.Join(m.Log, "\n")) {
		t.Fatalf("止めた理由がログに無い: %q", m.Log)
	}
	f.round(id)
	if q := f.question(id, 1); q.From != "gate" || !anyContains(q.Facts, "delegation: merge=none") {
		t.Fatalf("回し直した gate の needs_human が問いになっていない: %+v", q)
	}
	if f.merges() != 0 {
		t.Fatal("マージした")
	}
}

// gate の中のどの gh の呼び出しが上限で落ちても、gate が誤り（終了コード 3）で終わるなら、返る誤りは上限の型を持つ（包む所で型を
// 落とさない）。gate が落ちた gh を判定の中で呑む（PR への書き込みの失敗など）回は、誤りを返さない。N 回目の gh を落とし、
// gh を落とさずに終わる回まで N を進める。上限でない失敗の文で落とした回は、型を持たない（ADR-0034 決めたこと 9）。
func TestGateRunKeepsRateLimitType(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("どこかの gh が上限で落ちる", "auto")
	f.toReview(id, "docs/a.md", `[]`)
	f.t.Chdir(f.root)
	failed := 0
	for n := 1; ; n++ {
		if n > 60 {
			t.Fatal("gate の gh の呼び出しが 60 を超えた（数え方が壊れている）")
		}
		_ = os.Remove(filepath.Join(f.gh, "limitn"))
		f.write(filepath.Join(f.gh, "limitat"), fmt.Sprint(n))
		var out, errb strings.Builder
		code, err := gate.Run([]string{id, "--dry-run"}, &out, &errb)
		calls, _ := strconv.Atoi(strings.TrimSpace(f.read(filepath.Join(f.gh, "limitn"))))
		if calls < n {
			break // n 回目まで gh を打たずに終わった
		}
		if code == 3 {
			failed++
			if !gate.RateLimited(err) {
				t.Fatalf("%d 回目の gh（%s）が上限で落ちたのに、gate の誤りが上限の型を持たない: %v", n, f.lines(filepath.Join(f.gh, "calls"))[len(f.lines(filepath.Join(f.gh, "calls")))-1], err)
			}
		} else if err != nil {
			t.Fatalf("%d 回目: 終了コード %d なのに誤りを返した: %v", n, code, err)
		}
	}
	t.Logf("gate の gh の呼び出しのうち、上限で落として gate が誤りで終わったのは %d 回", failed)
	if failed == 0 {
		t.Fatal("どの回も gate が上限で落ちなかった（確かめが何も見ていない）")
	}
	_ = os.Remove(filepath.Join(f.gh, "limitat"))
	f.write(filepath.Join(f.gh, "ghfail"), "HTTP 502: Bad Gateway\n")
	var out, errb strings.Builder
	if code, err := gate.Run([]string{id, "--dry-run"}, &out, &errb); code != 3 || err == nil || gate.RateLimited(err) {
		t.Fatalf("上限でない gh の失敗を上限の型にした: 終了コード %d %v", code, err)
	}
}

// 条件表の検査の前の mise install が GitHub の上限で落ちたら、gate の誤りは上限の型を持ち、merge は問いにせず上限の待ちにする
// （一時の上限でオーナーの判断待ちに止めない。前は gate の stderr の文で見分けていた形を、型で引き継ぐ）。上限でない mise install の
// 失敗は今までどおり gate の問いにする。
func TestGateToolInstallRateLimit(t *testing.T) {
	for _, c := range []struct {
		name, out string
		limited   bool
	}{
		{"mise install が上限で落ちる", "mise ERROR failed to install aqua:example/tool: GitHub API rate limit exceeded for 203.0.113.1", true},
		// 上限で見分けるのは失敗の行（ERROR の行）だけ。前の行の警告や組み立ての出力にだけ上限の語がある失敗は、本当の原因が別にあるので
		// 上限の待ちにせず問いにする（待ち続けて原因の行がオーナーに届かないことを避ける）
		{"上限の語が ERROR の行の前の警告にだけ出る", "mise WARN GitHub API rate limit exceeded, retrying\nmise ERROR failed to install aqua:example/tool: no such version", false},
		{"上限の語が組み立ての出力にだけ出る", "building with rate limiter enabled\nmise ERROR failed to install go:example/tool: exit status 2", false},
		{"ERROR の行が無く最後の行が上限を言う", "mise downloading\nGitHub API rate limit exceeded", true},
		{"大文字の secondary の上限", "mise ERROR You have exceeded a secondary Rate Limit", true},
		{"mise install が上限でなく落ちる", "mise ERROR failed to install aqua:example/tool: no such version", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newGateflow(t)
			f.write(filepath.Join(filepath.Dir(f.gh), "bin", "mise"), "#!/bin/sh\nprintf '%s\\n' '"+strings.ReplaceAll(c.out, "\n", "' '")+"'\nexit 1\n")
			if err := os.Chmod(filepath.Join(filepath.Dir(f.gh), "bin", "mise"), 0o755); err != nil {
				t.Fatal(err)
			}
			id := f.newIssue("道具を入れる PR", "auto")
			f.toReview(id, "mise.toml", `[]`)
			m := f.merge(id)
			if c.limited {
				if m.State != "rate-limited" || f.exists(filepath.Join(f.l.Library(id), "questions")) || f.mergeRecord(id).Decision != "" {
					t.Fatalf("mise install の上限を上限の待ちにせず、問いか決めたことにした: %+v %+v", m, f.mergeRecord(id))
				}
				return
			}
			if m.State == "rate-limited" {
				t.Fatalf("上限でない mise install の失敗を上限の待ちにした: %+v", m)
			}
			if q := f.question(id, 1); q.From != "gate" || !anyContains(q.Facts, "mise install") && !strings.Contains(q.Question, "判定できなかった") {
				t.Fatalf("上限でない mise install の失敗が gate の問いにならない: %+v", q)
			}
		})
	}
}

// gate が判定（approve）を決めたあと、見回りの時刻を過ぎて PR の head を読み直す gh が落ちたとき。上限で落ちたら（上限の語が
// stderr の 2 行目に出ても）上限の待ちにし、上限でない失敗は待ちにしない。どちらも前の判定のまま先へ進まず（マージしない・
// 問いを出さない）、次に聞く巡で聞き直す。
func TestGatePollFailureKinds(t *testing.T) {
	for _, c := range []struct {
		name, fail string
		limited    bool
	}{
		{"2 行目の secondary の上限", "HTTP 403\ngh: You have exceeded a secondary rate limit.\n", true},
		{"1 行目の上限", "GraphQL: API rate limit exceeded for user ID 1.\n", true},
		{"上限でない失敗", "HTTP 502: Bad Gateway\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newGateflow(t)
			id := f.newIssue("判定のあとに読み直す", "person")
			f.toReview(id, "docs/a.md", `[]`)
			f.merge(id)
			if f.hv(id) != "approve "+f.head {
				t.Fatalf("前提: approve を決めていない: %s", f.hv(id))
			}
			f.write(filepath.Join(f.gh, "pollfail"), c.fail)
			f.due(id)
			m := f.merge(id)
			if f.exists(filepath.Join(f.gh, "pollfail")) {
				t.Fatal("前提: 判定のあとの head の読み直しを打っていない")
			}
			if limited := m.State == "rate-limited"; limited != c.limited {
				t.Fatalf("上限の待ちか（%v）が want %v と違う: %+v", limited, c.limited, m)
			}
			if !hasLog(m, id+" の PR の head が読めない（次に聞く巡で聞き直す）") {
				t.Fatalf("読めないことをログに書いていない: %q", m.Log)
			}
			if f.hv(id) != "approve "+f.head || f.merges() != 0 || f.exists(filepath.Join(f.l.Library(id), "questions")) {
				t.Fatalf("読み直しが落ちたのに判定を変えた・マージした・問いを出した: %s", f.hv(id))
			}
		})
	}
}
