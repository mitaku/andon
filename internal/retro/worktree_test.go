package retro

import (
	"testing"

	"andon/internal/ledger"
)

// repo の無い課題の worktree は、担当が旗を付けずに打った kanban start が書いたセルの repo の根で、課題の worktree でない。
// 振り返りは、その根を cwd に持つセッションをこの課題のものと数えない
func TestTaskOfNoRepoWorktree(t *testing.T) {
	if got := taskOf("A-0001", ledger.Issue{"worktree": "/workspace"}).worktree; got != "" {
		t.Errorf("repo の無い課題の worktree を持つ: %q", got)
	}
	if got := taskOf("A-0001", ledger.Issue{"repo": "github.com/example/sample-site", "worktree": "/w/a"}).worktree; got != "/w/a" {
		t.Errorf("repo のある課題の worktree を持たない: %q", got)
	}
}
