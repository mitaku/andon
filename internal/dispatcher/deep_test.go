package dispatcher

import (
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// deep は ledger.MaxDepth 段の括弧に入れた値。mapping の値（深さ 2 以上）に置くと上限を超える。
var deep = strings.Repeat("[", ledger.MaxDepth) + "x" + strings.Repeat("]", ledger.MaxDepth)

// 上限より深い questions.yaml は、kanban の CLI と同じに読めないものとして、ペインの答えを知らせずにログに出す
// （ほかの読めない questions.yaml と同じに、1 度目は読み直しを待ち、2 度目で飛ばす）。
func TestAnsweredTooDeepQuestions(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(d, "state"))
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HC_TERMINAL_ID", "")
	l := ledger.At(filepath.Join(d, "projects", "sample-site"))
	logPath := filepath.Join(l.Dir, "log.jsonl")
	writeFile(t, logPath, ledgertest.Log(t, `{"at":"2026-11-21T00:00:00Z","by":"terminal:t51","id":"S-0030","change":{"status":"doing"}}`))
	writeFile(t, filepath.Join(l.Library("S-0030"), "questions", "1.json"),
		`{"kind":"users","question":"書き出しは CSV だけにするか","options":[{"label":"CSV だけ","pick":true},{"label":"Excel も"}],"from":"issue"}`)
	writeFile(t, filepath.Join(l.Dir, "issues", "S-0030", "questions.yaml"),
		"- n: 1\n  text: 書き出しは CSV だけにするか\n  kind: users\n  status: answered\n  answer: CSV だけ\n  notes: "+deep+"\n")
	tasks := []ledger.Issue{{"id": "S-0030", "status": "doing", "agent": "t42", "profile": "claude", "repo": "github.com/example/sample-site"}}
	var log strings.Builder
	pass := func() {
		t.Helper()
		st, _, _ := LoadState(l.Slug)
		p := &project{c: &Dispatcher{Log: &log}, l: l, st: st, tasks: tasks}
		p.readLog("t51")
		if err := p.st.Save(l.Slug); err != nil {
			t.Fatal(err)
		}
	}
	pass()
	addRow(t, logPath, `{"at":"2026-11-21T00:01:00Z","by":"owner","id":"S-0030","change":{"question":1,"status":"answered"}}`)
	pass()
	pass()
	st, _, _ := LoadState(l.Slug)
	for _, n := range st.Pending {
		if n.Kind == "answered" {
			t.Fatalf("深い questions.yaml の答えを知らせた: %+v", n)
		}
	}
	if !strings.Contains(log.String(), "S-0030 の questions.yaml が読めない") {
		t.Fatalf("読めない questions.yaml のログが無い: %s", log.String())
	}
}
