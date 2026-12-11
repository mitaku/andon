package dispatcher

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// logProject は log.jsonl と ready を拾う段の検査の土台。kanban の CLI は偽物（ready だけ答える）で、log.jsonl は手で書く。
// Chief of Staff は t6、担当は t8。
type logProject struct {
	t     *testing.T
	p     *project
	log   *strings.Builder
	tools *scripted
	path  string
}

func newLogProject(t *testing.T) *logProject {
	t.Helper()
	tools := newScripted(t, "kanban")
	var log strings.Builder
	p := gluedProject(t, &log)
	f := &logProject{t: t, p: p, log: &log, tools: tools, path: filepath.Join(p.l.Dir, "log.jsonl")}
	tools.reply("kanban ready --json", "[]")
	return f
}

func (f *logProject) row(rows ...string) {
	f.t.Helper()
	for _, r := range rows {
		addRow(f.t, f.path, r)
	}
}

// pending はその課題とその kind の待ちを JSON の並びで返す（Detail だけ）。
func (f *logProject) pending(id, kind string) []string {
	f.t.Helper()
	var out []string
	for _, n := range f.p.st.Pending {
		if n.Issue == id && n.Kind == kind {
			out = append(out, asJSON(f.t, n.Detail))
		}
	}
	return out
}

func (f *logProject) save() {
	f.t.Helper()
	if err := f.p.st.Save(f.p.l.Slug); err != nil {
		f.t.Fatalf("積んだ通知が書く前の照合を通らない: %v", err)
	}
}

// 初めて見る kanban は、今の ready と log.jsonl の位置を控えるだけで、前からある行を通知にしない（dispatcher.md §2.2・§2.3）。
// 控えた位置より後に足された行は、次の巡で拾う。
func TestFirstSeenLedgerOnlyMarks(t *testing.T) {
	f := newLogProject(t)
	f.tools.reply("kanban ready --json", ledgertest.Ready(t, map[string]any{"id": "P-0001", "status": "todo", "title": "前からある課題"}))
	f.row(`{"at":"2026-11-21T00:00:00Z","by":"terminal:t6","id":"P-0001","change":{"title":"前からある課題","status":"todo"}}`,
		`{"at":"2026-11-21T00:00:01Z","by":"terminal:t8","id":"P-0001","change":{"report":"write"}}`)
	fi, err := os.Stat(f.path)
	if err != nil {
		t.Fatal(err)
	}
	f.p.readReady()
	f.p.readLog("t6")
	if len(f.p.st.Pending) != 0 {
		t.Fatalf("初めて見る kanban で積んだ: %+v", f.p.st.Pending)
	}
	if f.p.st.Ready == nil || strings.Join(*f.p.st.Ready, ",") != "P-0001" {
		t.Errorf("今の ready を控えていない: %v", f.p.st.Ready)
	}
	if pos := f.p.st.LogPos; pos == nil || *pos != fi.Size() || f.p.st.LogHead == "" {
		got := "無い"
		if pos != nil {
			got = fmt.Sprint(*pos)
		}
		t.Errorf("log.jsonl の位置（%d バイト）と先頭の行を控えていない: 位置 %s・先頭 %q", fi.Size(), got, f.p.st.LogHead)
	}
	f.save()
	f.row(`{"at":"2026-11-21T00:00:02Z","by":"terminal:t8","id":"P-0001","change":{"report":"append"}}`)
	f.p.readLog("t6")
	if got := f.pending("P-0001", "report"); len(got) != 1 || len(f.p.st.Pending) != 1 {
		t.Errorf("控えた位置より後の報告を 1 件だけ拾っていない（前からある行も拾った？）: %+v", f.p.st.Pending)
	}
}

// log.jsonl の報告を前回の続きから拾い、Chief of Staff 自身の行は拾わず、同じ課題の同じ出来事は新しい1件に置き換える。
func TestReadLogReports(t *testing.T) {
	f := newLogProject(t)
	f.row(`{"at":"2026-11-21T00:00:00Z","by":"terminal:t6","id":"P-0002","change":{"title":"新しく引き取れる","status":"todo"}}`)
	f.p.readLog("t6")
	f.row(`{"at":"2026-11-21T00:01:00Z","by":"terminal:t8","id":"P-0002","change":{"status":"doing","agent":"t8"}}`,
		`{"at":"2026-11-21T00:01:01Z","by":"terminal:t8","id":"P-0002","change":{"report":"write"}}`,
		`{"at":"2026-11-21T00:01:02Z","by":"terminal:t6","id":"P-0004","change":{"report":"write"}}`)
	f.p.readLog("t6")
	want := `{"report":"` + filepath.Join(f.p.l.Dir, "issues", "P-0002", "report.md") + `"}`
	if got := f.pending("P-0002", "report"); len(got) != 1 || got[0] != want {
		t.Fatalf("担当の報告を拾わない・形が違う: %q（%s のはず）", got, want)
	}
	if got := f.pending("P-0004", "report"); len(got) != 0 {
		t.Errorf("Chief of Staff 自身の報告を拾った: %q", got)
	}
	f.save()
	const old = "2000-01-01T00:00:00Z"
	for i := range f.p.st.Pending {
		f.p.st.Pending[i].At = old
	}
	f.row(`{"at":"2026-11-21T00:02:00Z","by":"terminal:t8","id":"P-0002","change":{"report":"append"}}`)
	f.p.readLog("t6")
	var at []string
	for _, n := range f.p.st.Pending {
		if n.Issue == "P-0002" && n.Kind == "report" {
			at = append(at, n.At)
		}
	}
	if len(at) != 1 || at[0] == old {
		t.Errorf("同じ課題の同じ出来事を新しい1件に置き換えない: 時刻 %q", at)
	}
}

// log.jsonl の問いを問いの JSON から拾う（Chief of Staff の問いは拾わない）。JSON が kanban の行より遅れて置かれたら1回だけ待って拾い、
// JSON の無い問い（kanban の CLI を直に打った）は待ったあと飛ばしてログに1行残し、続きの行を読む。
func TestReadLogAsked(t *testing.T) {
	f := newLogProject(t)
	q := `{"kind":"business","question":"どちらの名前にする？","facts":["x"],"options":[{"label":"A","pick":true},{"label":"B"}]}`
	f.p.readLog("t6")
	writeLib(t, f.p, "P-0002", "questions/1.json", q)
	writeLib(t, f.p, "P-0004", "questions/1.json", q)
	f.row(`{"at":"2026-11-21T00:01:00Z","by":"terminal:t8","id":"P-0002","change":{"question":1,"status":"open"}}`,
		`{"at":"2026-11-21T00:01:01Z","by":"terminal:t6","id":"P-0004","change":{"question":1,"status":"open"}}`)
	f.p.readLog("t6")
	if got := f.pending("P-0002", "asked"); len(got) != 1 || got[0] != `{"kind":"business","n":1,"question":"どちらの名前にする？"}` {
		t.Fatalf("担当の問いを問いの JSON から拾わない: %q", got)
	}
	if got := f.pending("P-0004", "asked"); len(got) != 0 {
		t.Errorf("Chief of Staff 自身の問いを拾った: %q", got)
	}
	f.save()

	f.row(`{"at":"2026-11-21T00:02:00Z","by":"terminal:t8","id":"P-0002","change":{"question":2,"status":"open"}}`)
	f.p.readLog("t6")
	if got := f.pending("P-0002", "asked"); len(got) != 1 || f.p.st.LogHold == nil {
		t.Fatalf("問いの JSON が無い行で1回待たない: 待ち %q・hold %v", got, f.p.st.LogHold)
	}
	writeLib(t, f.p, "P-0002", "questions/2.json", q)
	f.p.readLog("t6")
	var ns []string
	for _, n := range f.p.st.Pending {
		if n.Issue == "P-0002" && n.Kind == "asked" {
			ns = append(ns, asJSON(t, jsonDetail(n.Detail)["n"]))
		}
	}
	if strings.Join(ns, ",") != "1,2" || f.p.st.LogHold != nil {
		t.Fatalf("遅れて置かれた問いの JSON を拾わない（2つ目の問いが1つ目を消した？）: n %q・hold %v", ns, f.p.st.LogHold)
	}
	f.save()

	f.p.st.Pending = []Notification{}
	f.row(`{"at":"2026-11-21T00:03:00Z","by":"terminal:t8","id":"P-0002","change":{"question":3,"status":"open"}}`,
		`{"at":"2026-11-21T00:03:01Z","by":"terminal:t8","id":"P-0002","change":{"report":"append"}}`)
	f.p.readLog("t6")
	f.p.readLog("t6")
	if got := f.pending("P-0002", "asked"); len(got) != 0 {
		t.Errorf("JSON の無い問いを知らせた: %q", got)
	}
	if got := f.pending("P-0002", "report"); len(got) != 1 || f.p.st.LogHold != nil {
		t.Errorf("JSON の無い問いで止まり続けた・あとの行を拾わない: 報告 %q・hold %v", got, f.p.st.LogHold)
	}
	if !strings.Contains(f.log.String(), "P-0002 の問い 3 の JSON が読めない") {
		t.Errorf("飛ばした問いがログに無い: %s", f.log.String())
	}
	f.save()
}

// log.jsonl の review を report.json の pr つきで拾い（PR が無ければ report）、Chief of Staff の review は拾わない。
func TestReadLogReview(t *testing.T) {
	f := newLogProject(t)
	f.p.tasks = []ledger.Issue{
		{"id": "P-0002", "status": "review", "agent": "t8"},
		{"id": "P-0005", "status": "review", "agent": "t8"},
		{"id": "P-0006", "status": "review"},
	}
	f.p.readLog("t6")
	writeLib(t, f.p, "P-0002", "report.json", `{"commit":"9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08","pr":"https://github.com/example/app/pull/7"}`)
	f.row(`{"at":"2026-11-21T00:01:00Z","by":"terminal:t8","id":"P-0002","change":{"status":"review"}}`,
		`{"at":"2026-11-21T00:01:01Z","by":"terminal:t8","id":"P-0005","change":{"status":"review"}}`,
		`{"at":"2026-11-21T00:01:02Z","by":"terminal:t6","id":"P-0006","change":{"status":"review"}}`)
	f.p.readLog("t6")
	rep := func(id string) string { return filepath.Join(f.p.l.Dir, "issues", id, "report.md") }
	if got, want := f.pending("P-0002", "review"), `{"pr":"https://github.com/example/app/pull/7","report":"`+rep("P-0002")+`"}`; len(got) != 1 || got[0] != want {
		t.Errorf("review を report.json の pr つきで拾わない: %q（%s のはず）", got, want)
	}
	if got, want := f.pending("P-0005", "report"), `{"report":"`+rep("P-0005")+`"}`; len(got) != 1 || got[0] != want || len(f.pending("P-0005", "review")) != 0 {
		t.Errorf("PR の無い review を report で知らせない: %+v", f.p.st.Pending)
	}
	for _, n := range f.p.st.Pending {
		if n.Issue == "P-0006" {
			t.Errorf("Chief of Staff 自身の review を拾った: %+v", n)
		}
	}
	f.save()
}

// done の行は、誰が書いたか（dispatcher のマージ・オーナーのマージを見た settle・Chief of Staff の finish）に依らず、影響・手直し・結果の
// 記録の控えに積む（tests/andon-dispatcher.sh の節 4b から移した: オーナーのマージのあとも、dispatcher がマージしたときと同じ道で拾う）。
func TestDoneRowQueuesFollowUps(t *testing.T) {
	for _, by := range []string{ledger.DispatcherBy, "terminal:t5", "terminal:t7"} {
		t.Run(by, func(t *testing.T) {
			var log strings.Builder
			p := gluedProject(t, &log)
			row := strings.Replace(statusRow("D-0004", "2026-11-19T00:50:00Z", "done"), `"by":"terminal:t7"`, `"by":"`+by+`"`, 1)
			if !p.logRow([]byte(row), ledger.DispatcherBy, 0) {
				t.Fatal("logRow が done の行で止まった")
			}
			for name, q := range map[string]Tries{"impact": p.st.Impact, "corrections": p.st.Corrections, "outcomes": p.st.Outcomes} {
				if _, ok := q["D-0004"]; !ok {
					t.Errorf("done の行（by %s）を %s の控えに積んでいない: %v", by, name, q)
				}
			}
		})
	}
}
