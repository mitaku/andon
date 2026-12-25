package dispatcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// worktree の .git が消えてフォルダだけが残っていれば、詰まりの兆しを外側の repo の commit と差分から数えない。
func TestSignsStaysInWorktree(t *testing.T) {
	outer, prev, _, wt := outerRepo(t)
	later := time.Now().Add(48 * time.Hour)
	if s := signs(outer, prev, 60, later); len(s) == 0 {
		t.Fatal("前提: 外側の repo では兆しが立つ")
	}
	inner := filepath.Join(outer, "wt")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if s := signs(inner, prev, 60, later); len(s) != 0 {
		t.Errorf("外側の repo の兆しを数えた: %v", s)
	}
	if s := signs(wt, prev, 60, later); len(s) == 0 {
		t.Error("正しい worktree で兆しを数えない")
	}
}
