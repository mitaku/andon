package trace

import (
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// deep は ledger.MaxDepth 段の括弧に入れた値。mapping の値（深さ 2 以上）に置くと上限を超える。
var deep = strings.Repeat("[", ledger.MaxDepth) + "x" + strings.Repeat("]", ledger.MaxDepth)

// 上限より深い issue.yaml・questions.yaml は、kanban の CLI と同じに読めないものとして扱う。
// 木の根の課題でも、レビュアーの課題を探して回る課題でも、問いの段でも同じ。
func TestTraceTooDeepIsUnreadable(t *testing.T) {
	t.Run("レビュアーの課題", func(t *testing.T) {
		f := newFixture(t, false)
		put(t, filepath.Join(f.root, "kanban", "issues", "S-0001-r1", "issue.yaml"),
			"id: S-0001-r1\ntitle: 深い秘密\nstatus: done\nparent: S-0001\nprofile: claude-review\ncreated: \"2026-11-01T01:40:00Z\"\nnotes: "+deep+"\n")
		js, errs, code := run(t, f, "S-0001", "--json")
		if code != 0 {
			t.Fatalf("終了コード %d: %s", code, errs)
		}
		tr := decode(t, js)
		if rv := find(tr.Tree.Children, KindReview); len(rv) != 0 || strings.Contains(js+errs, "深い秘密") {
			t.Fatalf("深い issue.yaml でレビューの段を木に入れた: %+v\n%s", rv, js)
		}
		if tr.Tree.Name != "返事の下書きボタン" {
			t.Errorf("ふつうの課題が根に出ない: %q", tr.Tree.Name)
		}
	})
	t.Run("根の課題", func(t *testing.T) {
		f := newFixture(t, false)
		put(t, filepath.Join(f.root, "kanban", "issues", "S-0001", "issue.yaml"),
			"id: S-0001\ntitle: 深い秘密\nstatus: done\nprofile: claude\ncreated: \"2026-11-01T00:50:00Z\"\nnotes: "+deep+"\n")
		out, errs, code := run(t, f, "S-0001", "--json")
		if code == 0 || strings.Contains(out+errs, "深い秘密") || !strings.Contains(errs, "S-0001 の issue.yaml が読めない") {
			t.Fatalf("終了コード %d で、読めない課題として断らない:\n%s\n%s", code, out, errs)
		}
	})
	t.Run("問い", func(t *testing.T) {
		f := newFixture(t, false)
		put(t, filepath.Join(f.root, "kanban", "issues", "S-0001", "questions.yaml"),
			"- n: 1\n  text: マージするか\n  kind: line\n  asked: \"2026-11-01T02:31:00Z\"\n  answered: \"2026-11-01T02:45:00Z\"\n  status: received\n  decidedBy: owner\n  notes: "+deep+"\n")
		js, errs, code := run(t, f, "S-0001", "--json")
		if code != 0 {
			t.Fatalf("終了コード %d: %s", code, errs)
		}
		tr := decode(t, js)
		if q := find(tr.Tree.Children, KindQuestion); len(q) != 0 {
			t.Fatalf("深い questions.yaml の問いを段にした: %+v", q)
		}
		hit := false
		for _, s := range tr.Skipped {
			if strings.HasSuffix(s.File, "S-0001/questions.yaml") {
				hit = true
			}
		}
		if !hit {
			t.Errorf("深い questions.yaml を飛ばした記録に出さない: %+v", tr.Skipped)
		}
	})
}
