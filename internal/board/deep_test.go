package board

import (
	"bytes"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// 上限より深い issue.yaml の課題は、kanban の CLI と同じに broken で出て、中身を出さない（alias が無くても）。
// 上限ちょうどの課題は今までどおり読む。
func TestGuardTooDeep(t *testing.T) {
	f := newFake(t)
	f.issue("S-0001", "doing", fresh)
	nest := func(k int) string { return strings.Repeat("[", k) + marker + strings.Repeat("]", k) }
	// d の値は深さ 2（文書 0・mapping 1）なので、k 段の括弧の中の値は深さ 2+k にある。
	f.write("kanban/issues/S-0004/issue.yaml", "title: at the cap\nstatus: doing\nd: "+nest(ledger.MaxDepth-2)+"\n")
	f.write("kanban/issues/S-0005/issue.yaml", "title: deep\nstatus: doing\nd: "+nest(ledger.MaxDepth-1)+"\n")
	if b := brokenOf(t, f.root, "S-0005"); b != ledger.ErrTooDeep.Error() {
		t.Fatalf("broken = %q, want %q", b, ledger.ErrTooDeep)
	}
	out := boardJSON(t, f.root)
	if bytes.Count(out, []byte(marker)) != 1 {
		t.Fatalf("上限ちょうどの課題だけが中身を出すはず:\n%s", out)
	}
}
