package dispatcher

import (
	"path/filepath"
	"slices"
	"testing"

	"andon/internal/ledger"
)

// repo の無い課題の worktree は、担当が旗を付けずに打った kanban start が書いたセルの repo の根で、課題の worktree でない。
// 結果の記録のセッションを引く所（cwds）に足さない
func TestOutcomeCwdsNoRepoWorktree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "projects", "sample-site")
	p := &project{l: ledger.At(root)}
	if got := p.cwds("S-1", ledger.Issue{"id": "S-1", "worktree": "/workspace"}, nil); len(got) != 1 || slices.Contains(got, "/workspace") {
		t.Errorf("repo の無い課題の cwds にセルの repo の根を足した: %q", got)
	}
	if got := p.cwds("S-2", ledger.Issue{"id": "S-2", "repo": "github.com/example/sample-site", "worktree": "/w/a"}, nil); !slices.Contains(got, "/w/a") {
		t.Errorf("repo のある課題の cwds に worktree が無い: %q", got)
	}
}
