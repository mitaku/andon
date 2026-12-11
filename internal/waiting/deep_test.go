package waiting

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// deep は ledger.MaxDepth 段の括弧に入れた値。mapping の値（深さ 2 以上）に置くと上限を超える。
var deep = strings.Repeat("[", ledger.MaxDepth) + "x" + strings.Repeat("]", ledger.MaxDepth)

// 上限より深い issue.yaml・questions.yaml は、kanban の CLI と同じに読めないものとして数えない。ほかの課題は今までどおり数える。
func TestTooDeepIsUnreadable(t *testing.T) {
	f := newFake(t, 4)
	f.issue("S-0001", "todo", "who: person")
	f.issue("S-0002", "todo", "who: person", "notes: "+deep)
	f.issue("S-0003", "doing", "profile: claude")
	f.questions("S-0003", q(1, "users", "open", "2026-11-21T02:00:00Z")+"  notes: "+deep+"\n")
	f.write("kanban/log.jsonl", ledgertest.Log(f.t, f.log...))
	res, warn, err := Read(f.root, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(warn, "\n"); !strings.Contains(got, "S-0002 の issue.yaml が読めない") || !strings.Contains(got, "S-0003 の questions.yaml が読めない") {
		t.Fatalf("warn = %v, want 深い S-0002 の issue.yaml と S-0003 の questions.yaml を読めないものとして出す", warn)
	}
	if out := Text(res); strings.Contains(out, "タイトル S-0002") || !strings.Contains(out, "タイトル S-0001") {
		t.Fatalf("深い課題を数えたか、ふつうの課題を数えない:\n%s", out)
	}
}

// andon waiting answer も、深い questions.yaml を読めないものとして kanban を打たずに断る。
func TestAnswerTooDeepQuestions(t *testing.T) {
	f := newFake(t, 0)
	f.issue("S-0030", "doing", "profile: claude")
	f.questions("S-0030", q(1, "users", "open", "2026-11-21T02:00:00Z")+"  notes: "+deep+"\n")
	f.ask("S-0030", 1, `{"kind": "users", "question": "書き出しは CSV だけにするか", "options": [{"label": "CSV だけ", "pick": true}, {"label": "Excel も"}], "from": "issue"}`)
	calls := fakeKanban(t)
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("KANBAN_ROOT", f.root)
	var out, errb bytes.Buffer
	if code := Answer([]string{"S-0030#1", "--option", "1"}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "questions.yaml が読めない") {
		t.Fatalf("code %d, stdout %q, stderr %q; want questions.yaml が読めないで断る", code, out.String(), errb.String())
	}
	if b, _ := os.ReadFile(calls); len(b) > 0 {
		t.Fatalf("断ったのに kanban を打った: %q", b)
	}
}
