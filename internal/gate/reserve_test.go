package gate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"andon/internal/ledger"
)

func TestParseAutoMerge(t *testing.T) {
	for _, c := range []struct {
		raw      string
		at       string
		reserved bool
		bad      bool
	}{
		{"", "", false, true}, // 欄の無い答え: 予約が無いと読まない（gh は予約が無いときも null で答える）
		{"null", "", false, false},
		{`{"enabledAt": "2026-12-01T00:00:00Z", "mergeMethod": "SQUASH"}`, "2026-12-01T00:00:00Z", true, false},
		{`{}`, "", true, false},
		{`"x"`, "", false, true},
		{`[1]`, "", false, true},
	} {
		at, reserved, err := ParseAutoMerge(json.RawMessage(c.raw))
		if (err != nil) != c.bad || at != c.at || reserved != c.reserved {
			t.Errorf("ParseAutoMerge(%q) = %q, %v, %v", c.raw, at, reserved, err)
		}
	}
}

// TestReadReservationMissing は、gh pr view --json autoMergeRequest の答えに欄が無い（{}）とき、予約が無いと読まずに誤りを返し、
// DropReservation も外したとも無いとも言わずに誤りを返すこと（呼び手の gate は緑の印を書かず、finish は片付けない）。
func TestReadReservationMissing(t *testing.T) {
	bin := t.TempDir()
	for _, c := range []struct {
		out      string
		reserved bool
		bad      bool
	}{
		{`{}`, false, true},
		{`{"autoMergeRequest": null}`, false, false},
		{`{"autoMergeRequest": {"enabledAt": "2026-12-01T00:00:00Z"}}`, true, false},
	} {
		os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\ncase \"$*\" in *--disable-auto) exit 0 ;; esac\necho '"+c.out+"'\n"), 0o755)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		_, reserved, err := ReadReservation("example/app", "7")
		if reserved != c.reserved || (err != nil) != c.bad {
			t.Errorf("ReadReservation(%s) = %v, %v", c.out, reserved, err)
		}
		dropped, err := DropReservation("example/app", "7")
		if dropped != c.reserved || (err != nil) != c.bad {
			t.Errorf("DropReservation(%s) = %v, %v", c.out, dropped, err)
		}
	}
}

func row(id, at string, change map[string]any) ledger.Row {
	return ledger.Row{ID: id, At: at, Change: change}
}

// 受け入れ条件 10: 前に通した head（か取り込みの元）の判定し直しでは外さず、通したあとに止めたか doing に戻した課題では外す。
func TestKeepReservation(t *testing.T) {
	passed := &Record{Decision: "approve", At: "2026-12-01T01:00:00Z"}
	review := row("A-0001", "2026-12-01T00:30:00Z", map[string]any{"status": "review"})
	for _, c := range []struct {
		name   string
		passed *Record
		rows   []ledger.Row
		want   bool
	}{
		{"初めて通す head は外す", nil, []ledger.Row{review}, false},
		{"前に差し戻した head は外す", &Record{Decision: "fix", At: passed.At}, []ledger.Row{review}, false},
		{"前に通して何も無ければ残す", passed, []ledger.Row{review}, true},
		{"オーナー待ちで通した head も残す", &Record{Decision: "needs_human", At: passed.At}, []ledger.Row{review}, true},
		{"通す前の止めは数えない", passed, []ledger.Row{row("A-0001", "2026-12-01T00:40:00Z", map[string]any{"hold": "A-0009"}), review}, true},
		{"ほかの課題の止めは数えない", passed, []ledger.Row{review, row("A-0002", "2026-12-01T02:00:00Z", map[string]any{"hold": "A-0009"})}, true},
		{"通したあとに止めたら外す", passed, []ledger.Row{review, row("A-0001", "2026-12-01T02:00:00Z", map[string]any{"hold": "A-0009"})}, false},
		{"通したあとに doing に戻したら外す", passed, []ledger.Row{review, row("A-0001", "2026-12-01T02:00:00Z", map[string]any{"status": "doing"})}, false},
		{"同じ秒の doing も外す", passed, []ledger.Row{review, row("A-0001", passed.At, map[string]any{"status": "doing"})}, false},
		{"行の時刻が読めなければ外す", passed, []ledger.Row{row("A-0001", "x", map[string]any{"status": "review"})}, false},
		{"記録の時刻が読めなければ外す", &Record{Decision: "approve", At: "x"}, []ledger.Row{review}, false},
	} {
		if got := KeepReservation(c.passed, c.rows, "A-0001"); got != c.want {
			t.Errorf("%s: KeepReservation = %v, want %v", c.name, got, c.want)
		}
	}
}

// ADR-0068 受け入れ条件 11・12（ADR-0068 決めたこと 11。前の PR 待ちの行は ADR-0068 決めたこと 15）: 生きていてはいけない予約の見分け。
func TestReserveAlive(t *testing.T) {
	for _, c := range []struct {
		name string
		f    ReserveFacts
		want bool
	}{
		{"doing に戻った課題は外す", ReserveFacts{Status: "doing", Decision: "approve"}, false},
		{"止めている課題は外す", ReserveFacts{Status: "review", Held: true, Decision: "approve"}, false},
		{"gate が差し戻した課題は外す", ReserveFacts{Status: "review", Decision: "fix"}, false},
		{"前の PR 待ちの課題は外す", ReserveFacts{Status: "review", Decision: "behind"}, false},
		{"判定の前は外す", ReserveFacts{Status: "review"}, false},
		{"approve は残す", ReserveFacts{Status: "review", Decision: "approve"}, true},
		{"オーナー待ちは残す", ReserveFacts{Status: "review", Decision: "needs_human"}, true},
		{"取り込みの形の判定し直しの間は残す", ReserveFacts{Status: "review", Carrying: true}, true},
		{"通したあと head が動き gate が回る前は残す", ReserveFacts{Status: "review", Moved: true}, true},
		{"判定が今の head で決まれば Moved より判定", ReserveFacts{Status: "review", Moved: true, Decision: "fix"}, false},
		{"文書の PR: review に入ったあとの予約は残す", ReserveFacts{Status: "review", Engineer: true, ReservedAt: "2026-12-01T02:00:00Z", ReviewAt: "2026-12-01T01:00:00Z"}, true},
		{"文書の PR: 同じ秒の予約は残す", ReserveFacts{Status: "review", Engineer: true, ReservedAt: "2026-12-01T01:00:00Z", ReviewAt: "2026-12-01T01:00:00Z"}, true},
		{"文書の PR: review に入る前の予約は外す", ReserveFacts{Status: "review", Engineer: true, ReservedAt: "2026-12-01T00:59:59Z", ReviewAt: "2026-12-01T01:00:00Z"}, false},
		{"文書の PR: doing の間は外す", ReserveFacts{Status: "doing", Engineer: true, ReservedAt: "2026-12-01T02:00:00Z", ReviewAt: "2026-12-01T01:00:00Z"}, false},
		{"文書の PR: 時刻が読めなければ外す", ReserveFacts{Status: "review", Engineer: true, ReviewAt: "2026-12-01T01:00:00Z"}, false},
	} {
		got, why := ReserveAlive(c.f)
		if got != c.want || (!got && why == "") {
			t.Errorf("%s: ReserveAlive = %v（%q）, want %v", c.name, got, why, c.want)
		}
	}
}

// 受け入れ条件 5・15: 列の先頭の決め方。
func TestQueueNext(t *testing.T) {
	now, _ := time.Parse(time.RFC3339, "2026-12-01T03:00:00Z")
	head := "1111111111111111111111111111111111111111"
	behind := func(id, order string) QueueEntry {
		return QueueEntry{ID: id, Order: order, Head: head, Behind: true, Ready: true}
	}
	for _, c := range []struct {
		name    string
		es      []QueueEntry
		main    bool
		next    string
		waiting map[string]string
	}{
		{"先に予約した 1 本だけに打つ", []QueueEntry{behind("B", "2026-12-01T02:10:00Z"), behind("A", "2026-12-01T02:00:00Z")}, false,
			"A", map[string]string{"A": WaitChecks, "B": WaitOrder}},
		{"同じ時刻は id の順", []QueueEntry{behind("B", "2026-12-01T02:00:00Z"), behind("A", "2026-12-01T02:00:00Z")}, false,
			"A", map[string]string{"A": WaitChecks, "B": WaitOrder}},
		{"取り込んだ 1 本の head が動く前は、だれにも打たない",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:00:00Z", Head: head, Behind: true, Ready: true, Updated: "2026-12-01T02:55:00Z", From: head}, behind("B", "2026-12-01T02:10:00Z")}, false,
			"", map[string]string{"A": WaitChecks, "B": WaitOrder}},
		{"取り込んだ 1 本の検査を gate が見る前は、だれにも打たない",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:00:00Z", Head: "2222222222222222222222222222222222222222", Updated: "2026-12-01T02:55:00Z", From: head}, behind("B", "2026-12-01T02:10:00Z")}, false,
			"", map[string]string{"A": WaitChecks, "B": WaitOrder}},
		{"取り込んだ 1 本が待つ上限を過ぎたら次へ",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:00:00Z", Head: "2222222222222222222222222222222222222222", Updated: "2026-12-01T02:30:00Z", From: head}, behind("B", "2026-12-01T02:10:00Z")}, false,
			"B", map[string]string{"A": "", "B": WaitChecks}},
		{"取り込んでも head が動かないまま上限を過ぎた 1 本は、列の後ろに回して打ち直す（ほかが先）",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:00:00Z", Head: head, Behind: true, Ready: true, Updated: "2026-12-01T02:30:00Z", From: head}, behind("B", "2026-12-01T02:10:00Z")}, false,
			"B", map[string]string{"A": WaitOrder, "B": WaitChecks}},
		{"取り込んでも head が動かないまま上限を過ぎた 1 本だけなら、もう 1 度打つ",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:00:00Z", Head: head, Behind: true, Ready: true, Updated: "2026-12-01T02:30:00Z", From: head}}, false,
			"A", map[string]string{"A": WaitChecks}},
		{"取り込んだあと上限を過ぎ、もう遅れていない 1 本は打ち直さない（次へ）",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:00:00Z", Head: head, Ready: true, Updated: "2026-12-01T02:30:00Z", From: head}, behind("B", "2026-12-01T02:10:00Z")}, false,
			"B", map[string]string{"A": "", "B": WaitChecks}},
		{"遅れていない先頭は検査の待ち（予約の時刻から数える）",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:50:00Z", Head: head, Ready: true}, behind("B", "2026-12-01T02:55:00Z")}, false,
			"", map[string]string{"A": WaitChecks, "B": WaitOrder}},
		{"衝突している先頭は飛ばす",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:00:00Z", Head: head, Behind: true, Ready: true, Conflict: true}, behind("B", "2026-12-01T02:10:00Z")}, false,
			"B", map[string]string{"A": WaitConflict, "B": WaitChecks}},
		{"main の検査が落ちている間は打たない", []QueueEntry{behind("A", "2026-12-01T02:00:00Z"), behind("B", "2026-12-01T02:10:00Z")}, true,
			"", map[string]string{"A": WaitMain, "B": WaitMain}},
		{"gate がまだ今の head を通していない PR には打たない（検査の待ち）",
			[]QueueEntry{{ID: "A", Order: "2026-12-01T02:59:00Z", Head: head, Behind: true}}, false,
			"", map[string]string{"A": WaitChecks}},
		{"空の列", nil, false, "", map[string]string{}},
	} {
		next, waiting := QueueNext(c.es, true, c.main, now, 30)
		if next != c.next || !reflect.DeepEqual(waiting, c.waiting) {
			t.Errorf("%s: QueueNext = %q %v, want %q %v", c.name, next, waiting, c.next, c.waiting)
		}
	}
}

// 仕組みが働かない repo（ruleset が base の最新を求めない）では、GitHub が順を待たずにマージするので、列の待ちを出さず、だれにも打たない。
// 衝突だけは働かない repo でもマージを止めるので出す。同じ列を働く repo で渡すと、今までどおり先頭に打って順の待ちを出す。
func TestQueueNextWithoutUpdate(t *testing.T) {
	now, _ := time.Parse(time.RFC3339, "2026-12-01T03:00:00Z")
	head := "1111111111111111111111111111111111111111"
	es := []QueueEntry{
		{ID: "A", Order: "2026-12-01T02:00:00Z", Head: head, Behind: true, Ready: true},
		{ID: "B", Order: "2026-12-01T02:10:00Z", Head: head, Behind: true, Ready: true},
		{ID: "C", Order: "2026-12-01T02:50:00Z", Head: head, Ready: true},
		{ID: "D", Order: "2026-12-01T02:30:00Z", Head: head, Behind: true, Ready: true, Conflict: true},
		{ID: "E", Order: "2026-12-01T02:40:00Z", Head: "2222222222222222222222222222222222222222", Updated: "2026-12-01T02:55:00Z", From: head},
	}
	for _, c := range []struct {
		name    string
		works   bool
		main    bool
		next    string
		waiting map[string]string
	}{
		{"働かない repo は待ちを出さず打たない", false, false, "",
			map[string]string{"A": "", "B": "", "C": "", "D": WaitConflict, "E": ""}},
		{"働かない repo は main の検査が落ちていても main の待ちを出さない", false, true, "",
			map[string]string{"A": "", "B": "", "C": "", "D": WaitConflict, "E": ""}},
		{"働く repo は今までどおり", true, false, "",
			map[string]string{"A": WaitOrder, "B": WaitOrder, "C": WaitChecks, "D": WaitConflict, "E": WaitChecks}},
		{"働く repo で main の検査が落ちている", true, true, "",
			map[string]string{"A": WaitOrder, "B": WaitOrder, "C": WaitChecks, "D": WaitConflict, "E": WaitChecks}},
	} {
		next, waiting := QueueNext(es, c.works, c.main, now, 30)
		if next != c.next || !reflect.DeepEqual(waiting, c.waiting) {
			t.Errorf("%s: QueueNext = %q %v, want %q %v", c.name, next, waiting, c.next, c.waiting)
		}
	}
	// 検査中の PR が無い働く repo では先頭に打つ（働かない repo との違いが打つかどうかにも出る）
	es2 := es[:2]
	if next, waiting := QueueNext(es2, true, false, now, 30); next != "A" || waiting["A"] != WaitChecks || waiting["B"] != WaitOrder {
		t.Errorf("働く repo: QueueNext = %q %v, want A に打ち B は順の待ち", next, waiting)
	}
	if next, waiting := QueueNext(es2, false, false, now, 30); next != "" || waiting["A"] != "" || waiting["B"] != "" {
		t.Errorf("働かない repo: QueueNext = %q %v, want だれにも打たず待ちなし", next, waiting)
	}
}

// 受け入れ条件 14: 既定の branch の先頭の必須の checks の読み。
func TestParseMainChecks(t *testing.T) {
	runs := `{"check_runs": [
	  {"id": 1, "name": "go", "status": "completed", "conclusion": "failure"},
	  {"id": 2, "name": "go", "status": "completed", "conclusion": "success"},
	  {"id": 3, "name": "tests", "status": "completed", "conclusion": "failure"},
	  {"id": 4, "name": "isolation", "status": "completed", "conclusion": "failure"},
	  {"id": 5, "name": "lint", "status": "in_progress", "conclusion": null}]}`
	stats := `{"statuses": [
	  {"context": "ci/legacy", "state": "success", "created_at": "2026-12-01T02:00:00Z"},
	  {"context": "ci/legacy", "state": "failure", "created_at": "2026-12-01T01:00:00Z"},
	  {"context": "andon/gate", "state": "failure", "created_at": "2026-12-01T02:00:00Z"}]}`
	got, err := ParseMainChecks([]byte(runs), []byte(stats), []string{"go", "tests", "lint", "ci/legacy", "andon/gate"})
	if err != nil || !reflect.DeepEqual(got, []string{"tests"}) {
		t.Fatalf("ParseMainChecks = %v, %v, want [tests]（go は最新が通り、isolation は必須でなく、lint は走っている途中、ci/legacy は新しい方が通り、印は数えない）", got, err)
	}
	got, err = ParseMainChecks([]byte(runs), []byte(`{"statuses": [{"context": "ci/legacy", "state": "error", "created_at": "2026-12-01T03:00:00Z"}]}`), []string{"ci/legacy"})
	if err != nil || !reflect.DeepEqual(got, []string{"ci/legacy"}) {
		t.Fatalf("commit status の error を落ちたと読まない: %v, %v", got, err)
	}
	for _, bad := range [][2]string{{`{}`, `{"statuses": []}`}, {`{"check_runs": []}`, `{}`}, {`x`, `{"statuses": []}`}} {
		if _, err := ParseMainChecks([]byte(bad[0]), []byte(bad[1]), nil); err == nil {
			t.Errorf("形の違う応答 %q %q を誤りにしない", bad[0], bad[1])
		}
	}
}

func TestParseRulesRequired(t *testing.T) {
	b := []byte(`[{"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": true,
	  "required_status_checks": [{"context": "go"}, {"context": "andon/gate"}]}}]`)
	r, err := ParseRules(b)
	if err != nil || !reflect.DeepEqual(r.Required, []string{"go", "andon/gate"}) {
		t.Fatalf("ParseRules の Required = %v, %v", r.Required, err)
	}
}
