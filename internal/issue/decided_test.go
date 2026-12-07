package issue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/gate"
	"andon/internal/ledger"
)

func TestHoldDiscardsDecision(t *testing.T) {
	const decided = "2026-11-20T10:00:00Z"
	for _, c := range []struct {
		name, held, decided string
		want                bool
	}{
		{"判定より前の止めは捨てない", "2026-11-20T09:59:59Z", decided, false},
		{"同じ秒の止めは後と読んで捨てる", decided, decided, true},
		{"判定より後の止めは捨てる", "2026-11-20T10:00:01Z", decided, true},
		{"gate の記録が読めなければ捨てる", "2026-11-20T09:00:00Z", "", true},
		{"止めの時刻が読めなければ捨てる", "yesterday", decided, true},
	} {
		if got := holdDiscardsDecision(c.held, c.decided); got != c.want {
			t.Errorf("%s: holdDiscardsDecision(%q, %q) = %v", c.name, c.held, c.decided, got)
		}
	}
}

func TestHeldAfterDecisionReadsGateRecord(t *testing.T) {
	root := t.TempDir()
	c := &ctx{l: ledger.At(root), id: "T-0001"}
	const sha = "0123456789abcdef0123456789abcdef01234567"
	now := time.Date(2026, 11, 20, 11, 0, 0, 0, time.UTC)
	rows := []ledger.Row{
		{At: "2026-11-20T09:00:00Z", ID: "T-0001", Change: map[string]any{"status": "review"}},
		{At: "2026-11-20T09:30:00Z", ID: "T-0001", Change: map[string]any{"hold": "T-0009"}},
	}
	if reason, held := c.heldAfterDecision(rows, 1, sha, "", now); !held || reason != "T-0009" {
		t.Errorf("gate の記録も polled も無いのに判定を捨てない: %q %v", reason, held)
	}
	// gate の記録が無ければ、merge の記録の polled を判定の時刻として読む
	if _, held := c.heldAfterDecision(rows, 1, sha, "2026-11-20T09:31:00Z", now); held {
		t.Error("gate の記録が無く、polled より前の止めで判定を捨てた")
	}
	if _, held := c.heldAfterDecision(rows, 1, sha, "2026-11-20T09:30:00Z", now); !held {
		t.Error("gate の記録が無く、polled と同じ秒の止めで判定を捨てない")
	}
	dir := filepath.Join(c.l.Library(c.id), "gate")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sha+".json"), []byte(`{"at":"2026-11-20T10:00:00Z"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, held := c.heldAfterDecision(rows, 1, sha, "", now); held {
		t.Error("判定より前の止めで判定を捨てた")
	}
	// gate の記録が読めれば、polled（記録の時刻より後に進む）ではなく記録の時刻で読む
	if _, held := c.heldAfterDecision(rows, 1, sha, "2026-11-20T09:00:00Z", now); held {
		t.Error("gate の記録の時刻より前の polled で読んだ")
	}
	// 記録が止めより前（同じ head の前の判定の記録が残る）でも、polled が止めより後なら捨てない
	if err := os.WriteFile(filepath.Join(dir, sha+".json"), []byte(`{"at":"2026-11-20T09:10:00Z"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, held := c.heldAfterDecision(rows, 1, sha, "2026-11-20T09:31:00Z", now); held {
		t.Error("止めより前の古い記録の時刻で読み、polled を見なかった")
	}
	if _, held := c.heldAfterDecision(rows, 1, sha, "2026-11-20T09:20:00Z", now); !held {
		t.Error("記録も polled も止めより前なのに捨てない")
	}
	// 今より後の polled（時計が戻った・書き換えた）は読まない
	if _, held := c.heldAfterDecision(rows, 1, sha, "2026-11-20T11:00:01Z", now); !held {
		t.Error("今より後の polled で読み、止めより前の古い記録の判定を捨てない")
	}
	if _, held := c.heldAfterDecision(rows, 1, sha, "2026-11-20T11:00:00Z", now); held {
		t.Error("今と同じ秒の polled を読まない")
	}
	if reason, held := c.heldAfterDecision(rows[:1], 1, sha, "", now); held || reason != "" {
		t.Errorf("止めが無いのに捨てた: %q", reason)
	}
}

func TestLater(t *testing.T) {
	const a, b = "2026-11-20T09:00:00Z", "2026-11-20T10:00:00Z"
	for _, c := range []struct{ x, y, want string }{
		{a, b, b}, {b, a, b}, {a, a, a}, {"", b, b}, {a, "", a}, {"yesterday", b, b}, {a, "yesterday", a}, {"", "", ""},
	} {
		if got := later(c.x, c.y); got != c.want {
			t.Errorf("later(%q, %q) = %q, want %q", c.x, c.y, got, c.want)
		}
	}
}

func TestGateAskedAbout(t *testing.T) {
	root := t.TempDir()
	c := &ctx{l: ledger.At(root), id: "T-0001"}
	const head, carried, other = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222", "3333333333333333333333333333333333333333"
	dir := filepath.Join(c.l.Library(c.id), "questions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	fact := func(h string) string {
		return `"gate の記録 ` + filepath.Join(c.l.Library(c.id), "gate", h+".json") + `"`
	}
	for n, body := range map[string]string{
		"1": `{"from":"gate","facts":[` + fact(head) + `]}`,
		"2": `{"from":"gate","facts":[` + fact(other) + `]}`,
		"3": `{"from":"issue","facts":[` + fact(head) + `]}`,
		"4": `{"from":"gate","facts":["PR https://github.com/example/app/pull/7"]}`,
		"5": `{"from":"gate","facts":[` + fact(carried) + `]}`,
		"6": `{broken`,
	} {
		if err := os.WriteFile(filepath.Join(dir, n+".json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opened := func(id string, n float64) ledger.Row {
		return ledger.Row{ID: id, Change: map[string]any{"question": n, "status": "open"}}
	}
	g := &gate.Record{Head: head, CarriedFrom: carried}
	for _, c2 := range []struct {
		name string
		rows []ledger.Row
		want bool
	}{
		{"同じ head の gate の問い", []ledger.Row{opened("T-0001", 1)}, true},
		{"違う head の gate の問い", []ledger.Row{opened("T-0001", 2)}, false},
		{"gate でない問い", []ledger.Row{opened("T-0001", 3)}, false},
		{"どの head か読めない gate の問い", []ledger.Row{opened("T-0001", 4)}, true},
		{"取り込みで引き継いだ元の head の問い", []ledger.Row{opened("T-0001", 5)}, true},
		{"読めない問い", []ledger.Row{opened("T-0001", 6)}, false},
		{"ほかの課題の問い", []ledger.Row{opened("T-0002", 1)}, false},
		{"開いた行でない", []ledger.Row{{ID: "T-0001", Change: map[string]any{"question": float64(1), "status": "received"}}}, false},
	} {
		if got := c.gateAskedAbout(c2.rows, g); got != c2.want {
			t.Errorf("%s: gateAskedAbout = %v", c2.name, got)
		}
	}
	if !strings.HasPrefix(fact(head), `"gate の記録 `) || gate.QuestionHead([]string{strings.Trim(fact(head), `"`)}) != head {
		t.Fatal("問いの facts の形が gate.QuestionHead の読む形でない（この検査は何も見ていない）")
	}
}
