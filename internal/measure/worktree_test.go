package measure

import (
	"path/filepath"
	"slices"
	"testing"
)

// repo の無い課題の worktree は、担当が旗を付けずに打った kanban start が書いたセルの repo の根で、課題の worktree でない。
// 使用量の数えは、その根を課題の担当が起きうる所（cwds）に足さない（Codex の記録は cwd だけで引くので、根で動いたほかの
// セッションを課題に数えていた）
func TestIssuesNoRepoWorktree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sample-site")
	k := filepath.Join(root, "kanban")
	put(t, filepath.Join(k, "issues", "S-0001", "issue.yaml"), "id: S-0001\ntitle: a\nstatus: doing\nprofile: codex\nworktree: /workspace\nbranch: main\n")
	put(t, filepath.Join(k, "issues", "S-0002", "issue.yaml"), "id: S-0002\ntitle: b\nstatus: doing\nprofile: codex\nrepo: github.com/example/sample-site\nworktree: /w/sample-site-S-0002\n")
	r := &reader{root: root, dir: k}
	got := map[string][]string{}
	for _, t := range r.issues() {
		got[t.id] = t.cwds(k)
	}
	if c := got["S-0001"]; len(c) != 1 || slices.Contains(c, "/workspace") {
		t.Errorf("repo の無い課題の cwds にセルの repo の根を足した: %q", c)
	}
	if c := got["S-0002"]; !slices.Contains(c, "/w/sample-site-S-0002") {
		t.Errorf("repo のある課題の cwds に worktree が無い: %q", c)
	}
}
