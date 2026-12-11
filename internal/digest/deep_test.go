package digest

import (
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// deep は ledger.MaxDepth 段の括弧に入れた値。mapping の値（深さ 2 以上）に置くと上限を超える。
var deep = strings.Repeat("[", ledger.MaxDepth) + "x" + strings.Repeat("]", ledger.MaxDepth)

// 上限より深い issue.yaml・questions.yaml は、kanban の CLI と同じに読めないものとして飛ばした記録に出し、
// 中身を入力に出さない。ふつうの課題は今までどおり出る。
func TestCollectTooDeepIsUnreadable(t *testing.T) {
	f := newFake(t)
	f.merged("S-0001", 1, "2026-11-21T08:00:00Z", sha1, true)
	f.merged("S-0002", 2, "2026-11-21T09:00:00Z", sha2, false)
	f.write("kanban/issues/S-0002/issue.yaml", "id: S-0002\ntitle: 深い秘密\nstatus: done\nnotes: "+deep+"\n")
	f.issue("S-0040", "doing")
	f.write("kanban/issues/S-0040/questions.yaml", "- n: 1\n  text: どれを直すか\n  kind: scope\n  status: received\n  answer: 深い答え\n  answered: \"2026-11-21T08:00:00Z\"\n  answeredBy: terminal:t1\n  notes: "+deep+"\n")
	in := f.collect("S-0100")
	out := string(contract.Marshal(in))
	for _, s := range []string{"深い秘密", "深い答え"} {
		if strings.Contains(out, s) {
			t.Errorf("深い文書の中身 %q が入力に出た", s)
		}
	}
	if x := f.byID(in, "S-0001"); x == nil || x.Title != "タイトル S-0001" {
		t.Fatalf("ふつうの課題が出ない: %+v", x)
	}
	for _, src := range []string{"kanban/issues/S-0002/issue.yaml", "kanban/issues/S-0040/questions.yaml"} {
		if !hasSkip(in, src, "") {
			t.Errorf("%s を飛ばした記録が無い: %+v", src, in.Skipped)
		}
	}
}

// 上限より深いルーチンの定義と、開くと上限を超えて膨らむ alias を持つルーチンの定義は、kanban の CLI（readDoc）と同じに
// 読めないものとして飛ばした記録に出し、タイトルを入力に出さない。上限ちょうどの定義は今までどおり出る。
func TestCollectRoutineOverCapIsUnreadable(t *testing.T) {
	f := newFake(t)
	f.issue("S-0040", "doing")
	at := strings.Repeat("[", ledger.MaxDepth-2) + "x" + strings.Repeat("]", ledger.MaxDepth-2)
	big := "\"" + strings.Repeat("0", 20000) + "\""
	f.write("kanban/routines/at-cap.yaml", "title: ちょうどのルーチン\nschedule: \"0 6 * * *\"\nd: "+at+"\n")
	f.write("kanban/routines/deep.yaml", "title: 深いルーチン\nschedule: \"0 6 * * *\"\nd: "+deep+"\n")
	f.write("kanban/routines/bomb.yaml", "title: 膨らむルーチン\nschedule: \"0 6 * * *\"\ns: &s "+big+"\nr: [*s, *s, *s, *s]\n")
	in := f.collect("S-0100")
	out := string(contract.Marshal(in))
	for _, s := range []string{"深いルーチン", "膨らむルーチン"} {
		if strings.Contains(out, s) {
			t.Errorf("上限を超えるルーチンのタイトル %q が入力に出た", s)
		}
	}
	for _, src := range []string{"kanban/routines/deep.yaml", "kanban/routines/bomb.yaml"} {
		if !hasSkip(in, src, "読めない") {
			t.Errorf("%s を飛ばした記録が無い: %+v", src, in.Skipped)
		}
	}
	if len(in.Next.Routines) != 1 || in.Next.Routines[0].Title != "ちょうどのルーチン" {
		t.Fatalf("上限ちょうどのルーチンだけが出るはず: %+v", in.Next.Routines)
	}
}
