package retro

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestBeforeAfterSkipsCarried は ADR-0068 決めたこと 8: 取り込みの形の head で前の判定を引き継いだ記録（carried_from のある記録）を、
// andon retro collect の差し戻しの率に数えない。数えないのは印のある記録だけ。
func TestBeforeAfterSkipsCarried(t *testing.T) {
	root, _ := baKanban(t, 12, 10)
	gates := filepath.Join(root, "kanban", "issues", "A-0401", "library", "gate")
	write(t, filepath.Join(gates, strings.Repeat("b", 40)+".json"),
		`{"head":"`+strings.Repeat("b", 40)+`","at":"2026-01-01T00:00:00Z","tier":"B","decision":"fix","reasons":["x"],"merged":false,"carried_from":"`+strings.Repeat("a", 40)+`"}`)
	_, f := collectFix(t, root)
	if g := f.BeforeAfter.After.Numbers.Gate; g.Records != 10 || g.Fix != 0 {
		t.Errorf("引き継いだ記録を数えた: %+v want records 10・fix 0", g)
	}
	write(t, filepath.Join(gates, strings.Repeat("c", 40)+".json"),
		`{"head":"`+strings.Repeat("c", 40)+`","at":"2026-01-01T00:01:00Z","tier":"B","decision":"fix","reasons":["x"],"merged":false}`)
	_, f = collectFix(t, root)
	if g := f.BeforeAfter.After.Numbers.Gate; g.Records != 11 || g.Fix != 1 {
		t.Errorf("印の無い記録を数えない: %+v want records 11・fix 1", g)
	}
}
