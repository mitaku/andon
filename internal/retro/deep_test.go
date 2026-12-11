package retro

import (
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// deep は ledger.MaxDepth 段の括弧に入れた値。mapping の値（深さ 2 以上）に置くと上限を超える。
var deep = strings.Repeat("[", ledger.MaxDepth) + "x" + strings.Repeat("]", ledger.MaxDepth)

// 上限より深い issue.yaml・questions.yaml は、kanban の CLI と同じに読めないものとして飛ばした記録に出し、中身を出力に出さない。
func TestCollectTooDeepIsUnreadable(t *testing.T) {
	f := questionsFixture(t)
	is := func(id string) string { return filepath.Join(f.root, "kanban", "issues", id) }
	write(t, filepath.Join(is("A-0004"), "issue.yaml"), "id: A-0004\ntitle: 深い秘密\nstatus: done\nprofile: claude\nnotes: "+deep+"\n")
	write(t, filepath.Join(is("A-0005"), "questions.yaml"), "- n: 1\n  text: 問い\n  asked: \""+ago(1*day)+"\"\n  askedBy: terminal:t1\n  status: received\n  answer: 深い答え\n  notes: "+deep+"\n")
	in, b := f.collect(t)
	if strings.Contains(string(b), "深い秘密") || strings.Contains(string(b), "深い答え") {
		t.Fatalf("深い文書の中身が出た:\n%s", b)
	}
	if got := strings.Join(ids(in), " "); got != "A-0007 A-0001 A-0003" {
		t.Errorf("束ねた課題 = %q, want 深い A-0004 だけを除く", got)
	}
	if len(in.Questions) != 0 {
		t.Errorf("questions = %+v, want 深い A-0005 の問いを入れない", in.Questions)
	}
	for _, src := range []string{filepath.Join("A-0004", "issue.yaml"), filepath.Join("A-0005", "questions.yaml")} {
		hit := false
		for _, s := range in.Skipped {
			if strings.Contains(s.Source, src) {
				hit = true
			}
		}
		if !hit {
			t.Errorf("%s を飛ばした記録が無い: %+v", src, in.Skipped)
		}
	}
}
