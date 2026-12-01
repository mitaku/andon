package waiting

import (
	"strings"
	"testing"
)

// ADR-0068 受け入れ条件 19（決めたこと 13）: 予約の控え（library/reserved.json）のある課題は、マージの依頼の行を残して予約済みと
// 待っているものを出し、slots.waiting にも slots.working にも数えず、slots.reserved に数える。

func (f *fake) reserved(id, body string) {
	f.write("kanban/issues/"+id+"/library/reserved.json", body)
}

func mergeOf(r Result, id string) *Item {
	for i := range r.Items {
		if r.Items[i].ID == id && r.Items[i].Kind == "merge" {
			return &r.Items[i]
		}
	}
	return nil
}

func TestReserved(t *testing.T) {
	f := newFake(t, 4)
	at := func(id string) { f.row("2026-11-21T03:00:00Z", "terminal:t9", id, `{"status":"review"}`) }
	approve := func(id string, keys ...string) {
		f.issue(id, "review", append([]string{"profile: claude"}, keys...)...)
		f.report(id, head)
		f.gate(id, head, "2026-11-21T03:10:00Z", "approve", false)
		at(id)
	}
	// 1. gate の問い（needs_human）にオーナーが予約した → 行は残り、予約済み・列で順を待っている
	f.issue("S-0001", "review", "profile: claude")
	f.report("S-0001", head)
	f.questions("S-0001", q(1, "line", "open", "2026-11-21T04:00:00Z"))
	f.gateAsk("S-0001", 1, head)
	f.gate("S-0001", head, "2026-11-21T03:59:00Z", "needs_human", false)
	at("S-0001")
	f.reserved("S-0001", `{"at": "2026-11-21T05:00:00Z", "waiting": "order"}`)
	// 2. 控えの無い approve（merge: person）→ 今までどおりオーナー待ち
	approve("S-0002", "merge: person")
	// 3. 時刻の読めない控え → 予約済みにせず、オーナー待ち
	approve("S-0003", "merge: person")
	f.reserved("S-0003", `{"at": "きのう", "waiting": "order"}`)
	// 4. 形の壊れた控え → 同じ
	approve("S-0004", "merge: person")
	f.reserved("S-0004", `{"at": `)
	// 5. doing に戻った課題に残った古い控え → working
	f.issue("S-0005", "doing", "profile: claude")
	f.report("S-0005", head)
	f.reserved("S-0005", `{"at": "2026-11-21T05:00:00Z"}`)
	// 6. dispatcher が自分でマージする approve（行が無い）でも、控えがあれば予約済みに数える
	approve("S-0006", "merge: auto")
	f.row("2026-11-21T01:00:00Z", "terminal:t1", "S-0006", `{"merge":"auto"}`)
	f.reserved("S-0006", `{"at": "2026-11-21T05:01:00Z", "waiting": "checks"}`)
	// 7. 控えがあっても、判断の問いが開いていればオーナー待ち（マージの行は予約済みの印を持つ）
	approve("S-0007", "merge: person")
	f.questions("S-0007", q(1, "users", "open", "2026-11-21T04:00:00Z"))
	f.reserved("S-0007", `{"at": "2026-11-21T05:02:00Z", "waiting": "main"}`)
	// 8. 止めた課題の控え → オーナー待ち（行は出ない）
	approve("S-0008", "merge: person", "hold: S-0010")
	f.row("2026-11-21T05:00:00Z", "terminal:t1", "S-0008", `{"hold":"S-0010"}`)
	f.reserved("S-0008", `{"at": "2026-11-21T05:03:00Z"}`)
	// 9. Chief Engineer の文書の PR（枠には数えない）。時差つきの時刻は UTC に直す。知らない待つものは落とす
	f.issue("S-0009", "review", "profile: chief-engineer")
	f.report("S-0009", head)
	at("S-0009")
	f.reserved("S-0009", `{"at": "2026-11-21T14:04:00+09:00", "waiting": "later"}`)
	// 10. 予約していない動いている課題
	f.issue("S-0011", "doing", "profile: claude")
	r := f.read()

	want(t, r, "S-0001#1=merge", "S-0002=merge", "S-0003=merge", "S-0004=merge", "S-0007=merge", "S-0007#1=decision", "S-0009=merge")
	if r.Slots != (Slots{Limit: 4, Working: 2, Waiting: 5, Reserved: 2, Free: 2}) {
		t.Fatalf("slots = %+v, want working 2（S-0005・S-0011）, waiting 5（S-0002・S-0003・S-0004・S-0007・S-0008）, reserved 2（S-0001・S-0006）, free 2", r.Slots)
	}
	for id, w := range map[string]*Reservation{
		"S-0001": {At: "2026-11-21T05:00:00Z", Waiting: "order"},
		"S-0007": {At: "2026-11-21T05:02:00Z", Waiting: "main"},
		"S-0009": {At: "2026-11-21T05:04:00Z"},
	} {
		it := mergeOf(r, id)
		if it == nil || it.Reserved == nil || *it.Reserved != *w {
			t.Errorf("%s の行の予約済み = %+v, want %+v", id, it, w)
			continue
		}
		if !it.Call {
			t.Errorf("%s の予約済みの行が呼んでいない（マージの依頼は call: true のまま）", id)
		}
	}
	for _, id := range []string{"S-0002", "S-0003", "S-0004"} {
		if it := mergeOf(r, id); it == nil || it.Reserved != nil {
			t.Errorf("%s の行に予約済みの印がある・行が無い: %+v", id, it)
		}
	}

	out := Text(r)
	for _, s := range []string{
		"sample-site の枠: 上限 4、動いている 2、オーナー待ち 5、予約済み 2、空き 2",
		"マージの依頼 S-0001#1（タイトル S-0001）",
		"。予約済み（2026-11-21T05:00:00Z から）。列で順が前の PR を待っている",
		"。予約済み（2026-11-21T05:02:00Z から）。main の検査が落ちていて待っている",
		"。予約済み（2026-11-21T05:04:00Z から）。dispatcher の取り込みかマージを待っている",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("人が読む出力に %q が無い:\n%s", s, out)
		}
	}
}

// 予約済みの課題が無ければ、人が読む枠の行に予約済みを書かない（前の PR 待ちと同じく、あるときだけ）。
func TestReservedTextOnlyWhenSome(t *testing.T) {
	f := newFake(t, 2)
	f.issue("S-0001", "doing", "profile: claude")
	if out := Text(f.read()); strings.Contains(out, "予約済み") {
		t.Fatalf("予約済みの無い kanban の出力に予約済みがある:\n%s", out)
	}
}
