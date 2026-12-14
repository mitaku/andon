package issue

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/dispatcher"
)

// 担当の端末は andon issue ask で from: gate の問いを出せない。出せると、andon issue submit が gate の問いとして数えずに越え
// （ADR-0083 決めたこと 7）、settle が作業中の課題の担当の問いを決めた文で閉じる（決めたこと 4）。出せた形でも、submit がその問いを
// 越えて review に入らなければよい（前の submit は今の head の gate の問いを数えて断った）。
func TestWorkerCannotAskAsGate(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("担当が gate を名乗る", "person")
	f.toReview(id, "package/gate.json", `[]`)
	f.round(id)
	if f.question(id, 1).From != "gate" {
		t.Fatal("前提: needs_human の問いが無い")
	}
	f.kanban("t7", f.worktree(id), "start", id)
	rec := filepath.Join(f.l.Library(id), "gate", f.head+".json")
	q := fmt.Sprintf(`{"kind":"users","question":"担当の問い","facts":["gate の記録 %s"],"options":[{"label":"A","pick":true},{"label":"B"}],"from":"gate"}`, rec)
	rc, _, errb := f.andon("t7", f.worktree(id), q, "ask", id, "-")
	if rc == 0 {
		rc, out, errb := f.andon("t7", f.worktree(id), "", "submit", id)
		if rc == 0 {
			t.Fatalf("担当が from: gate で出した問いを、submit が数えずに越えて review にした: %s", out)
		}
		if want := id + "#2（open）"; !strings.Contains(errb, want) {
			t.Fatalf("submit が担当の出した問いでない理由で断った: %s（want %s）", errb, want)
		}
		return
	}
	if want := "from: gate の問いを出せるのは dispatcher の端末だけ"; !strings.Contains(errb, want) {
		t.Fatalf("断る理由が違う: %s（want %s）", errb, want)
	}
	if f.exists(filepath.Join(f.l.Library(id), "questions", "2.json")) {
		t.Fatal("断ったのに問いを置いた")
	}
	// 断ったあと、gate の問いだけが残る課題の submit は今までどおり通る（ADR-0083 決めたこと 7）
	if rc, out, errb := f.andon("t7", f.worktree(id), "", "submit", id); rc != 0 {
		t.Fatalf("gate の問いだけが残る課題の submit が断った: %s %s", out, errb)
	}
}

// 変種: askFromGate と問いの読み手（contract.ParseQuestion）が from を同じに読む。書き方を変えて gate と読ませる入力でも、
// 読み手が gate と読むなら口が断る（エスケープ・重なったキー・空白）。
func TestAskFromGateVariants(t *testing.T) {
	base := `"kind":"users","question":"q","options":[{"label":"A","pick":true},{"label":"B"}]`
	for _, in := range []string{
		`{` + base + `,"from":"gate"}`,
		`{` + base + `,"from":"g\` + `u0061te"}`,
		`{` + base + `,"from":"issue","from":"gate"}`,
		`{ ` + base + ` , "from" : "gate" }`,
		`{` + base + `,"from":"Gate"}`,
		`{` + base + `,"from":"gate "}`,
	} {
		q, err := contract.ParseQuestion([]byte(in))
		gateRead := err == nil && q.From == "gate"
		refused := askFromGate([]byte(in), "t7") != nil
		if gateRead != refused {
			t.Errorf("%s: 読み手が gate と読む %v、口が断る %v", in, gateRead, refused)
		}
		if askFromGate([]byte(in), "dispatcher") != nil {
			t.Errorf("%s: dispatcher の端末を断った", in)
		}
	}
}

// PR が閉じていて課題が作業中なら、settle は PR を読む巡で gate の問いを決めた文で閉じる（ADR-0083 決めたこと 4。開いている PR と
// マージ済みの PR は tests/andon-dispatcher.sh の節 4l が見る）。PR が開いている間に作業中へ戻した課題も、閉じたあとの読みで閉じる。
func TestSettleClosesDoingGateQuestionOnClosedPR(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("PR を閉じて作業中に戻した課題", "person")
	f.toReview(id, "package/gate.json", `[]`)
	f.round(id)
	if f.question(id, 1).From != "gate" || f.open(id) != 1 {
		t.Fatal("前提: needs_human の問いが 1 つ開いていない")
	}
	f.kanban("t7", f.worktree(id), "start", id)
	f.write(filepath.Join(f.gh, "closed"), "")
	f.settleDue(id)
	if res := f.settle(id); res.State != "closed" {
		t.Fatalf("前提: settle が PR を閉じたと読まない: %+v", res)
	}
	if f.open(id) != 0 {
		t.Fatalf("閉じた PR の作業中の課題の gate の問いを閉じない: %+v", f.questions(id))
	}
	if qs := f.questions(id); len(qs) != 1 || qs[0].Answer != DoingGateAnswer {
		t.Fatalf("決めた文で閉じていない: %+v", qs)
	}
}

// merge の記録が無い回（初めて動く・記録が消えた）は、review に入った行と同じ秒の gate の記録を引き継ぐ。担当が head を変えずに
// 同じ秒のうちに作業中へ戻して review へ戻すと、その記録は前の review の行の needs_human で、問いも前の行で出ている。
// これを今の行の判定として引き継ぐと、次の巡で前の行の問いを閉じ（ADR-0083 決めたこと 8）、needs_human のまま問いが無くなる。
// 今の行で出たその head の gate の問いが無い needs_human は引き継がず、gate から回し直して今の行の問いを出す。
func TestFreshMergeRecordDoesNotInheritPrevRowNeedsHuman(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("同じ秒に戻した課題", "person")
	f.toReview(id, "package/gate.json", `[]`)
	f.round(id)
	if f.question(id, 1).From != "gate" || f.open(id) != 1 {
		t.Fatal("前提: needs_human の問いが 1 つ開いていない")
	}
	f.kanban("t7", f.worktree(id), "start", id)
	if rc, out, errb := f.andon("t7", f.worktree(id), "", "submit", id); rc != 0 {
		t.Fatalf("gate の問いだけが残る課題の submit が断った: %s %s", out, errb)
	}
	reviewAt := ""
	for _, r := range f.rows() {
		if r.ID == id && r.Change["status"] == "review" {
			reviewAt = r.At
		}
	}
	rp := filepath.Join(f.l.Library(id), "gate", f.head+".json")
	g := map[string]any{}
	if err := json.Unmarshal([]byte(f.read(rp)), &g); err != nil || reviewAt == "" {
		t.Fatalf("前提: gate の記録か review の行が読めない: %v %q", err, reviewAt)
	}
	g["at"] = reviewAt // 前の行の判定を、今の行に入った秒と同じ秒に書いた形
	b, _ := json.Marshal(g)
	f.write(rp, string(b)+"\n")
	if err := os.Remove(dispatcher.MergePath(f.l.Slug)); err != nil { // merge の記録が無い回
		t.Fatal(err)
	}
	f.round(id)
	f.round(id)
	qs := f.questions(id)
	if len(qs) != 2 || qs[0].Status != "received" || qs[1].Status != "open" || f.question(id, 2).From != "gate" {
		t.Fatalf("前の行の問いを閉じて今の行の問いを 1 つ出していない: %+v", qs)
	}
	if !strings.HasPrefix(qs[0].Answer, "担当が作業中に戻してからレビュー待ちに戻した。") {
		t.Fatalf("前の行の問いを決めた文で閉じていない: %q", qs[0].Answer)
	}
}

// 変種: 今の review の行で出た needs_human の問いがあれば、merge の記録が無い回も今までどおり引き継ぎ、問いを出し直さない。
func TestFreshMergeRecordInheritsSameRowNeedsHuman(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("記録が消えた課題", "person")
	f.toReview(id, "package/gate.json", `[]`)
	f.round(id)
	if f.question(id, 1).From != "gate" || f.open(id) != 1 {
		t.Fatal("前提: needs_human の問いが 1 つ開いていない")
	}
	if err := os.Remove(dispatcher.MergePath(f.l.Slug)); err != nil {
		t.Fatal(err)
	}
	f.round(id)
	f.round(id)
	if qs := f.questions(id); len(qs) != 1 || qs[0].Status != "open" {
		t.Fatalf("今の行の問いを閉じたか、出し直した: %+v", qs)
	}
}

// gate が判定してから問いを置くまでの間に、担当が作業中へ戻して review へ戻す（kanban の CLI は andon の課題の鍵を取らない）と、
// 前の review の行の判定の問いが、新しい review の行のあとに出る。新しい行の問いと読むと、gate が新しい行で決め直したとき閉じず、
// 同じ head の問いが 2 つ開くか、approve のとき問いが残ったままマージする。gate は問いを置いたあと履歴を読み直し、判定した行の
// あとに課題が review へ入り直していたら、その問いをすぐ閉じる（ADR-0083 決めたこと 3・8）。
func TestGateQuestionAskedAfterWorkerReturnedIsClosed(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("判定の間に戻した課題", "person")
	f.toReview(id, "package/gate.json", `[]`)
	f.write(filepath.Join(f.gh, "hook"), "cd "+f.worktree(id)+" && HC_TERMINAL_ID=t7 kanban start "+id+" >/dev/null && HC_TERMINAL_ID=t7 kanban review "+id+" >/dev/null\n")
	m, _ := f.round(id)
	if f.status(id) != "review" || f.question(id, 1).From != "gate" {
		t.Fatalf("前提: 判定の間に review へ戻っていないか、問いを出していない: %s %+v", f.status(id), m.Log)
	}
	if n := len(notices(m, "asked")); n != 0 {
		t.Fatalf("すぐ閉じた問いを Chief of Staff に知らせた: %d", n)
	}
	if qs := f.questions(id); len(qs) != 1 || qs[0].Status != "received" || !strings.HasPrefix(qs[0].Answer, "担当が作業中に戻してからレビュー待ちに戻した。") {
		t.Fatalf("前の行の判定の問いをすぐ閉じていない: %+v\nlog: %v", qs, m.Log)
	}
	f.round(id)
	f.round(id)
	if qs := f.questions(id); len(qs) != 2 || qs[1].Status != "open" || f.open(id) != 1 {
		t.Fatalf("新しい行で gate が決め直して問いを 1 つだけ出していない: %+v", qs)
	}
}

// 変種: 判定の間に作業中へ戻しただけ（review へは戻していない）なら、gate はすぐには閉じず、同じ巡の settle が作業中の課題の問いとして
// 決めた文で閉じる（ADR-0083 決めたこと 4）。
func TestGateQuestionAskedAfterWorkerStartedIsClosedBySettle(t *testing.T) {
	f := newGateflow(t)
	id := f.newIssue("判定の間に作業中へ戻した課題", "person")
	f.toReview(id, "package/gate.json", `[]`)
	f.write(filepath.Join(f.gh, "hook"), "cd "+f.worktree(id)+" && HC_TERMINAL_ID=t7 kanban start "+id+" >/dev/null\n")
	f.merge(id)
	if f.status(id) != "doing" || f.open(id) != 1 {
		t.Fatalf("前提: 作業中に戻って問いが 1 つ開いていない: %s %+v", f.status(id), f.questions(id))
	}
	f.settleDue(id)
	f.settle(id)
	if qs := f.questions(id); len(qs) != 1 || qs[0].Status != "received" || qs[0].Answer != DoingGateAnswer {
		t.Fatalf("settle が作業中の課題の問いを決めた文で閉じていない: %+v", qs)
	}
}
