package dispatcher

import (
	"testing"
	"time"
)

// crashMidSend は「続けて」の回数を保存した直後（hc send を打ち始めた所）で dispatcher が落ちた形を作る。hc send は
// 後から届くかもしれない。控えを読み直した dispatcher を返す。
func crashMidSend(t *testing.T, f *retryFixture, at time.Duration) {
	t.Helper()
	rk := "S-7|t42"
	r := f.p.st.Retry[rk].Saw(Seen{Status: "error", StatusMs: f.t0.UnixMilli()}, f.t0.Add(at).UnixMilli())
	if _, ok := f.p.countResend(rk, r, f.t0.Add(at).UnixMilli()); !ok {
		t.Fatal("控えを書けない")
	}
	st, _, err := LoadState("sample-site")
	if err != nil {
		t.Fatal(err)
	}
	st.ensure()
	f.p.st = st
}

// 指摘の入力: 1 回目の「続けて」の hc send を打ち始めた所で落ちて再開した。先の hc send が後から届くかもしれないので、
// 同じ止まりには打ち直さない（二重に送らない）。届いていなければ、最後の間のあと error で知らせる。
func TestRetryCrashMidSend(t *testing.T) {
	f := newRetry(t)
	f.term("t42", "error", cutMsg, 0, false)
	f.at(0, "")
	crashMidSend(t, f, time.Minute)
	for _, m := range []time.Duration{3, 5, 8} {
		if got := f.at(m*time.Minute, ""); got != nil || len(f.p.st.Pending) != 0 {
			t.Fatalf("%v 分: 送っている最中に落ちた止まりへ打ち直した・知らせた: %q %q", m, got, f.kinds())
		}
	}
	f.at(9*time.Minute, "")
	if k := f.kinds(); len(k) != 1 || k[0] != "S-7:error" {
		t.Fatalf("届かないまま最後の間を過ぎても error で知らせない: %q", k)
	}
}

// 変種: 3 回目の「続けて」（前の 2 回は打てた）の hc send の最中に落ちた。次の間（8 分）が過ぎても同じ止まりには打ち直さない。
func TestRetryCrashMidThirdSend(t *testing.T) {
	f := newRetry(t)
	f.term("t42", "error", cutMsg, 0, false)
	f.at(0, "")
	f.at(time.Minute, "")
	f.at(3*time.Minute, "")
	if n := f.p.st.Retry["S-7|t42"].N; n != 2 {
		t.Fatalf("前の 2 回を打っていない: %d", n)
	}
	crashMidSend(t, f, 7*time.Minute)
	if got := f.at(15*time.Minute+time.Second, ""); got != nil {
		t.Fatalf("送っている最中に落ちた止まりへ、次の間（8 分）で打ち直した: %q", got)
	}
}

// 変種: 送っている最中に落ちたあと、先の hc send が届いて動き出し、また切られた（新しい止まり）。新しい止まりには
// 今までどおり間をあけて打つ（落ちた止まりの印を持ち越さない）。
func TestRetryCrashMidSendThenNewStop(t *testing.T) {
	f := newRetry(t)
	f.term("t42", "error", cutMsg, 0, false)
	f.at(0, "")
	crashMidSend(t, f, time.Minute)
	f.term("t42", "working", "", time.Minute+time.Second, false)
	f.at(2*time.Minute, "")
	f.term("t42", "error", cutMsg, 3*time.Minute, false)
	f.at(3*time.Minute, "")
	if got := f.at(5*time.Minute, ""); len(got) != 1 || got[0] != resend || len(f.p.st.Pending) != 0 {
		t.Fatalf("新しい止まりに間をあけて続けてを打たない: %q %q", got, f.kinds())
	}
}
