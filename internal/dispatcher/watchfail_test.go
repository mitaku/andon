package dispatcher

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// hc get の一時の失敗（not_found でない）は端末が無いことと分ける。finished を知らせず、取れない間は知らせた状態と
// 続けての回数を保ち、取れるようになっても同じ状態はもう一度知らせない（dispatcher.md §2.4）。
func TestWatchKeepsStateWhileGetFails(t *testing.T) {
	f := newRetry(t)
	f.term("t42", "blocked", "", 0, false)
	f.at(time.Minute, "")
	if k := f.kinds(); len(k) != 1 || k[0] != "S-7:blocked" {
		t.Fatalf("前提: blocked を知らせない: %q", k)
	}
	key := fmt.Sprintf("S-7|t42|blocked|%d", f.t0.UnixMilli())
	if !f.p.st.Sent[key] {
		t.Fatalf("前提: 知らせた状態を控えていない: %v", f.p.st.Sent)
	}
	f.p.st.Pending = []Notification{}
	kept := Resend{N: 2, At: f.t0.UnixMilli(), Cut: f.t0.UnixMilli()}
	f.p.st.Retry["S-7|t42"] = kept
	fail := filepath.Join(f.d, "t42.getfail")
	if err := os.WriteFile(fail, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.at(2*time.Minute, "")
	if k := f.kinds(); len(k) != 0 {
		t.Errorf("hc get の一時の失敗で何か知らせた（finished など）: %q", k)
	}
	if !f.p.st.Sent[key] {
		t.Errorf("取れない間に知らせた状態を忘れた: %v", f.p.st.Sent)
	}
	if r := f.p.st.Retry["S-7|t42"]; r != kept {
		t.Errorf("取れない間に続けての回数を忘れた: %+v", r)
	}
	if !strings.Contains(f.log.String(), "hc get t42 が失敗した（この回は前の状態を保つ）") {
		t.Errorf("一時の失敗がログに無い: %s", f.log.String())
	}
	if err := os.Remove(fail); err != nil {
		t.Fatal(err)
	}
	f.at(3*time.Minute, "")
	if k := f.kinds(); len(k) != 0 {
		t.Errorf("取れるようになったら同じ状態をもう一度知らせた: %q", k)
	}
}

// プロバイダのエラーで止まった担当に「続けて」を打てなかった試行も、回数と時刻に数える（打ち直しの間を空ける）。
// 4回とも届かなければ、打てた場合と同じく上限を超えたところで error を知らせる（dispatcher.md §2.4）。
func TestRetryCountsUnsentTries(t *testing.T) {
	f := newRetry(t)
	f.term("t42", "error", "", 0, false)
	f.screen("■ Selected model is at capacity. Please try a different model.\n")
	if err := os.WriteFile(filepath.Join(f.d, "t42.sendfail"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := f.at(0, ""); got != nil {
		t.Fatalf("見たその回に打った: %q", got)
	}
	at := time.Duration(0)
	for i, wait := range []time.Duration{1, 2, 4, 8} {
		at += wait * time.Minute
		if got := f.at(at-time.Second, ""); got != nil {
			t.Fatalf("%d 回目: 前の試行から %v 分たたないうちに打った: %q", i+1, wait, got)
		}
		if got := f.at(at, ""); len(got) != 1 || got[0] != resend {
			t.Fatalf("%d 回目: %v 分で打っていない: %q", i+1, wait, got)
		}
		if r := f.p.st.Retry["S-7|t42"]; r.N != i+1 || r.At != f.t0.Add(at).UnixMilli() {
			t.Fatalf("%d 回目: 届かなかった試行を回数と時刻に数えない: %+v", i+1, r)
		}
		if want := fmt.Sprintf("S-7 の担当 t42 に続きを打てなかった（%d 回目に数える）", i+1); !strings.Contains(f.log.String(), want) {
			t.Fatalf("%d 回目: 打てなかったことがログに無い: %s", i+1, f.log.String())
		}
		if got := f.at(at+5*time.Second, ""); got != nil {
			t.Fatalf("%d 回目: 届かなかった直後に打ち直した: %q", i+1, got)
		}
	}
	if len(f.p.st.Pending) != 0 {
		t.Fatalf("上限の前に知らせた: %q", f.kinds())
	}
	if got := f.at(at+8*time.Minute-time.Second, ""); got != nil || len(f.p.st.Pending) != 0 {
		t.Fatalf("4回目の試行から 8 分たたないうちに打った・知らせた: %q %q", got, f.kinds())
	}
	if got := f.at(at+8*time.Minute, ""); got != nil {
		t.Fatalf("上限を超えたのに打った: %q", got)
	}
	if k := f.kinds(); len(k) != 1 || k[0] != "S-7:error" {
		t.Fatalf("届かないまま上限を超えても error で知らせない: %q", k)
	}
}
