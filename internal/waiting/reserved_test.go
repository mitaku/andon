package waiting

import (
	"strings"
	"testing"
)

// ADR-0068 受け入れ条件 19（決めたこと 13）: 予約の控え（library/reserved.json）のある課題は、マージの依頼の行を残して予約済みと
// 待っているものを出し、slots.waiting にも slots.working にも数えず、slots.reserved に数える。予約済みの行は呼ばない（call: false。
// 決めたこと 13 の 2026-12-05 の追記）。控えが無い・空・壊れている・時刻が読めない課題の行は今までどおり呼ぶ。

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
		f.report(id)
		f.gate(id, head, "2026-11-21T03:10:00Z", "approve", false)
		at(id)
	}
	// 1. gate の問い（needs_human）にオーナーが予約した → 行は残り、予約済み・列で順を待っている
	f.issue("S-0001", "review", "profile: claude")
	f.report("S-0001")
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
	f.report("S-0005")
	f.reserved("S-0005", `{"at": "2026-11-21T05:00:00Z"}`)
	// 6. dispatcher が自分でマージする approve（予約していなければ行が無い）でも、控えがあれば行を出して予約済みに数える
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
	f.report("S-0009")
	at("S-0009")
	f.reserved("S-0009", `{"at": "2026-11-21T14:04:00+09:00", "waiting": "later"}`)
	// 10. 予約していない動いている課題
	f.issue("S-0011", "doing", "profile: claude")
	// 11. 取り込んだ head を gate がまだ判定していない（今の head の記録も問いも無い）→ 行を出して予約済み。待っているのは予約の時刻から
	f.issue("S-0012", "review", "profile: claude")
	f.report("S-0012")
	at("S-0012")
	f.reserved("S-0012", `{"at": "2026-11-21T05:05:00Z", "waiting": "checks"}`)
	// 12. マージ済みの gate の記録に残った控え → 行は出さず、予約済みにも数えない（前と同じく working）
	f.issue("S-0013", "review", "profile: claude")
	f.report("S-0013")
	f.gate("S-0013", head, "2026-11-21T03:10:00Z", "approve", true)
	at("S-0013")
	f.reserved("S-0013", `{"at": "2026-11-21T05:06:00Z"}`)
	// 13. 控えの無い、gate がまだ判定していない review の課題 → 行は出さない（今までどおり working）
	f.issue("S-0014", "review", "profile: claude")
	f.report("S-0014")
	at("S-0014")
	// 14. 空の控え → 予約済みにせず、オーナー待ち
	approve("S-0015", "merge: person")
	f.reserved("S-0015", ``)
	// 15. 予約のあとに gate の問いが出た（取り込んだ head で gate が判定できなかった。head を持たない問い）→ 予約済みのまま、呼ばない
	f.issue("S-0016", "review", "profile: claude")
	f.report("S-0016")
	at("S-0016")
	f.questions("S-0016", q(1, "irreversible", "open", "2026-11-21T06:00:00Z"))
	f.ask("S-0016", 1, `{"kind": "irreversible", "question": "gate が判定できなかった。どう進めるか", "facts": ["gh が落ちた"], "options": [{"label": "回し直す", "pick": true}, {"label": "オーナーがマージを決める"}], "from": "gate"}`)
	f.reserved("S-0016", `{"at": "2026-11-21T05:30:00Z", "waiting": "checks"}`)
	// 16. 問いを出した時刻が読めない gate の問い → 予約済みのまま、呼ばない
	f.issue("S-0017", "review", "profile: claude")
	f.report("S-0017")
	at("S-0017")
	f.questions("S-0017", q(1, "line", "open", "きのう"))
	f.gateAsk("S-0017", 1, head)
	f.reserved("S-0017", `{"at": "2026-11-21T05:30:00Z"}`)
	// 17. 予約と同じ時刻の問い → 予約済みのまま、呼ばない
	f.issue("S-0018", "review", "profile: claude")
	f.report("S-0018")
	at("S-0018")
	f.questions("S-0018", q(1, "line", "open", "2026-11-21T05:30:00Z"))
	f.gateAsk("S-0018", 1, head)
	f.reserved("S-0018", `{"at": "2026-11-21T05:30:00Z"}`)
	r := f.read()

	want(t, r, "S-0001#1=merge", "S-0002=merge", "S-0003=merge", "S-0004=merge", "S-0015=merge", "S-0007#1=decision",
		"S-0006=merge", "S-0007=merge", "S-0009=merge", "S-0012=merge", "S-0016#1=merge", "S-0017#1=merge", "S-0018#1=merge")
	if r.Slots != (Slots{Limit: 4, Working: 4, Waiting: 6, Reserved: 6, Free: 0}) {
		t.Fatalf("slots = %+v, want working 4（S-0005・S-0011・S-0013・S-0014）, waiting 6（S-0002・S-0003・S-0004・S-0007・S-0008・S-0015）, reserved 6（S-0001・S-0006・S-0012・S-0016・S-0017・S-0018）, free 0", r.Slots)
	}
	// 予約のあとに出た gate の問い（読めない時刻・同じ時刻を含む）の行も、予約が生きている間は予約済みで呼ばない（依頼書の完了条件。
	// 呼ぶ行に戻るのは、控えが無い・空・壊れている・時刻が読めない・review にいないときだけ）
	for id, wantCall := range map[string]bool{"S-0016": false, "S-0017": false, "S-0018": false} {
		if it := mergeOf(r, id); it == nil || it.Reserved == nil || it.Call != wantCall {
			t.Errorf("%s の行 = %+v, want 予約済みで call %v", id, it, wantCall)
		}
	}
	for id, w := range map[string]*Reservation{
		"S-0001": {At: "2026-11-21T05:00:00Z", Waiting: "order"},
		"S-0007": {At: "2026-11-21T05:02:00Z", Waiting: "main"},
		"S-0009": {At: "2026-11-21T05:04:00Z"},
		"S-0006": {At: "2026-11-21T05:01:00Z", Waiting: "checks"},
		"S-0012": {At: "2026-11-21T05:05:00Z", Waiting: "checks"},
	} {
		it := mergeOf(r, id)
		if it == nil || it.Reserved == nil || *it.Reserved != *w {
			t.Errorf("%s の行の予約済み = %+v, want %+v", id, it, w)
			continue
		}
		if it.Call {
			t.Errorf("%s の予約済みの行が呼んでいる（予約済みのマージの依頼は call: false）", id)
		}
	}
	if it := mergeOf(r, "S-0012"); it == nil || it.Since != "2026-11-21T05:05:00Z" {
		t.Errorf("gate がまだ判定していない予約済みの行の since が予約の時刻でない: %+v", it)
	}
	for _, id := range []string{"S-0002", "S-0003", "S-0004", "S-0015"} {
		if it := mergeOf(r, id); it == nil || it.Reserved != nil || !it.Call {
			t.Errorf("%s の行に予約済みの印がある・行が無い・呼んでいない: %+v", id, it)
		}
	}
	// 判断の問いの開いた予約済みの課題は、マージの行を呼ばなくても、判断の行は呼ぶ
	for _, it := range r.Items {
		if it.Question == "S-0007#1" && !it.Call {
			t.Errorf("予約済みの課題の判断の行が呼んでいない: %+v", it)
		}
	}

	out := Text(r)
	for _, s := range []string{
		"sample-site の枠: 上限 4、動いている 4、オーナー待ち 6、予約済み 6、空き 0",
		"マージの依頼 S-0001#1（タイトル S-0001）",
		"。予約済み（2026-11-21T05:00:00Z から）。列で順が前の PR を待っている",
		"。予約済み（2026-11-21T05:02:00Z から）。main の検査が落ちていて待っている",
		"。予約済み（2026-11-21T05:04:00Z から）。dispatcher の取り込みかマージを待っている",
		"呼んでいるもの 5 件（行燈を灯す）\n",
		"\n予約済み 8 件（行燈を灯さない。オーナーがマージを予約していて、手を待っていない）\nマージの依頼 S-0017#1（",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("人が読む出力に %q が無い:\n%s", s, out)
		}
	}
	// 予約済みの行は予約済みの見出しの下にだけ出て、置いてあるものの見出しは出ない
	if strings.Contains(out, "置いてあるもの") || strings.Index(out, "マージの依頼 S-0002（") > strings.Index(out, "\n予約済み 8 件") {
		t.Errorf("予約済みの行が予約済みの見出しの下に分かれていない:\n%s", out)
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

// 予約のあとに出た gate の問いの変種: 問いと予約の時刻の形や前後によらず、予約が生きている間の予約済みのマージの行は呼ばない。
func TestReservedGateQuestionStaysQuiet(t *testing.T) {
	f := newFake(t, 4)
	put := func(id, asked, reservedAt string) {
		f.issue(id, "review", "profile: claude")
		f.report(id)
		f.row("2026-11-21T03:00:00Z", "terminal:t9", id, `{"status":"review"}`)
		f.questions(id, q(1, "line", "open", asked))
		f.gateAsk(id, 1, head)
		f.reserved(id, `{"at": "`+reservedAt+`"}`)
	}
	put("S-0001", "2026-11-21T15:00:00+09:00", "2026-11-21T05:30:00Z") // 問いは 06:00Z。予約より後
	put("S-0002", "2026-11-21T05:00:00Z", "2026-11-21T14:30:00+09:00") // 予約は 05:30Z。問いが先
	put("S-0003", "2026-11-21T14:00:00+09:00", "2026-11-21T05:30:00Z") // 問いは 05:00Z。文字の並びでは予約より後に見える
	r := f.read()
	for id, wantCall := range map[string]bool{"S-0001": false, "S-0002": false, "S-0003": false} {
		if it := mergeOf(r, id); it == nil || it.Reserved == nil || it.Call != wantCall {
			t.Errorf("%s の行 = %+v, want 予約済みで call %v", id, it, wantCall)
		}
	}
}
