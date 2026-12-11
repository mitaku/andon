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
