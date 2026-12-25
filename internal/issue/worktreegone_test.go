package issue

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// goneWorktree は、課題の worktree の置き場を外側の repo の中に置き、.git の無いフォルダだけにする。外側の repo には、読めば影響に
// 数えられる、commit していない変更（tracked.txt・new.txt）を置く。
func goneWorktree(t *testing.T) (p *pinned, wt string) {
	t.Helper()
	p = newPinned(t)
	p.place("clone")
	write := func(body string, names ...string) {
		t.Helper()
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(p.outer, n), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("a\n", "tracked.txt")
	p.git("-C", p.outer, "add", "tracked.txt")
	p.git("-C", p.outer, "commit", "-q", "-m", "outer")
	wt = filepath.Join(p.outer, "wt")
	if err := os.Mkdir(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	write("b\n", "tracked.txt", "wt/new.txt")
	p.c.issue["worktree"] = wt
	return p, wt
}

// worktree の .git が消えてフォルダだけが残っていれば、課題の HEAD・push したか・既定の branch に入ったか・commit していない変更は、
// 外側の repo から読まない。
func TestHeadStaysInWorktree(t *testing.T) {
	p, wt := goneWorktree(t)
	outer := p.git("-C", wt, "rev-parse", "HEAD") // 前提: 上へ辿れば外側の repo の HEAD が読める
	if head, err := p.c.head(); err == nil {
		t.Errorf("外側の repo の HEAD を読んだ: %s（外側 %s）", head, outer)
	}
	p.git("-C", wt, "merge-base", "--is-ancestor", p.tip, "refs/remotes/origin/HEAD")
	if p.c.onDefaultBranch(p.tip) {
		t.Error("外側の repo の既定の branch で、入っていると読んだ")
	}
	p.git("-C", p.outer, "branch", "-q", "--set-upstream-to", "origin/main")
	if up := p.git("-C", wt, "rev-parse", "@{u}"); up == outer || !p.c.maybePushed(outer) {
		t.Errorf("外側の repo の upstream（%s）で、push していないと読んだ", up)
	}
	if p.git("-C", wt, "status", "--porcelain") == "" {
		t.Fatal("前提: 外側の repo に commit していない変更が無い")
	}
	if dirty, err := worktreeDirty(wt); err == nil {
		t.Errorf("外側の repo の変更を読んだ: %v", dirty)
	}
	// 対照: 正しい worktree では読める
	good := filepath.Join(p.d, "good")
	p.git("-C", p.app, "worktree", "add", "-q", "-b", pinnedBranch, good)
	p.c.issue["worktree"] = good
	if head, err := p.c.head(); err != nil || head != p.tip {
		t.Errorf("正しい worktree の HEAD = %q %v", head, err)
	}
}

// 影響の読みは、.git の消えた worktree の commit していない変更を外側の repo から数えず、読めないと書く。
func TestImpactStaysInWorktree(t *testing.T) {
	p, wt := goneWorktree(t)
	p.git("-C", p.app, "branch", pinnedBranch)
	p.git("-C", p.origin, "commit", "-q", "--allow-empty", "-m", "merged")
	sha := p.git("-C", p.origin, "rev-parse", "HEAD")
	p.git("-C", p.app, "fetch", "-q", "origin")
	files := []string{"tracked.txt", "new.txt"}
	read := func(dir string) (string, []string) {
		it := p.c.impactOf(ledger.Issue{"id": "T-0002", "status": "doing", "branch": pinnedBranch, "worktree": dir}, openClone(t, p.app), sha, files, "")
		return it.Error, it.Overlap
	}
	if msg, overlap := read(p.outer); msg != "" || len(overlap) == 0 {
		t.Fatalf("前提: 外側の repo では重なりが出る入力でない: %q %v", msg, overlap)
	}
	if msg, overlap := read(wt); !strings.Contains(msg, "commit していない変更が読めない") || len(overlap) != 0 {
		t.Errorf("外側の repo の変更を数えた: %q %v", msg, overlap)
	}
}

// repo の無い課題の片付けは、課題の置き場から上へ辿って、kanban start が書いたセルの repo の根を見分け、控えだけを消す。
func TestFinishRepolessClearsCellRoot(t *testing.T) {
	p := newPinned(t)
	p.git("init", "-q", p.d)
	p.c.issue["repo"], p.c.issue["worktree"], p.c.issue["branch"] = "", p.d, "main"
	if err := p.c.finish(io.Discard); err != nil && strings.Contains(err.Error(), "repo が無い") {
		t.Errorf("セルの repo の根を課題の worktree と読んだ: %v", err)
	}
	log, err := os.ReadFile(p.log)
	if err != nil || !strings.Contains(string(log), "worktree= branch=") {
		t.Errorf("控えを消していない: %v\n%s", err, log)
	}
}
