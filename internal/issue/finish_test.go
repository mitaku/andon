package issue

import (
	"os"
	"strings"

	"andon/internal/ledger"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMainCheckout(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	tmp := t.TempDir()
	repo, wt, other := filepath.Join(tmp, "repo"), filepath.Join(tmp, "wt-r1"), filepath.Join(tmp, "plant")
	for _, args := range [][]string{
		{"init", "-q", repo},
		{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "base"},
		{"-C", repo, "worktree", "add", "-q", "--detach", wt},
		{"init", "-q", other},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	for _, c := range []struct {
		path string
		want bool
	}{
		{repo, true},
		{wt, false},
		{other, true},
		{filepath.Join(tmp, "x"), false},
	} {
		if got := MainCheckout(openClone(t, repo), c.path); got != c.want {
			t.Errorf("MainCheckout(%s) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestReviewRound(t *testing.T) {
	p := "/w/.worktrees/app/demo-D-0001-r"
	for wt, want := range map[string]bool{
		p + "1":                            true,
		p + "12":                           true,
		p:                                  false,
		p + "1x":                           false,
		"/w/.worktrees/app/demo-D-0001":    false,
		"/w/.worktrees/app/demo-D-0010-r1": false,
	} {
		if got := reviewRound(wt, p); got != want {
			t.Errorf("reviewRound(%s) = %v, want %v", wt, got, want)
		}
	}
}

func TestMergedPRHead(t *testing.T) {
	for _, c := range []string{"git", "sh"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s が無い", c)
		}
	}
	tmp := t.TempDir()
	repo, bin := filepath.Join(tmp, "repo"), filepath.Join(tmp, "bin")
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	os.MkdirAll(bin, 0o755)
	os.MkdirAll(filepath.Join(tmp, "kanban", "issues", "T-0001", "library"), 0o755)
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	run("commit", "-q", "--allow-empty", "-m", "base")
	run("branch", "x/T-0001")
	tip := run("rev-parse", "refs/heads/x/T-0001")
	os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\n[ ! -f \"$FAKE\"/fail ] || exit 1\ncat \"$FAKE\"/view\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE", tmp)
	l := &ledger.Ledger{Root: tmp, Slug: "x", Dir: filepath.Join(tmp, "kanban")}
	c := &ctx{l: l, id: "T-0001"}
	report := func(s string) { os.WriteFile(c.reportPath(), []byte(s), 0o644) }
	view := func(state, head string) {
		os.WriteFile(filepath.Join(tmp, "view"), []byte(`{"state":"`+state+`","headRefOid":"`+head+`"}`), 0o644)
	}
	report(`{"commit": "` + tip + `", "pr": "https://github.com/example/app/pull/7"}`)

	view("MERGED", tip)
	if got, why := c.mergedPRHead(openClone(t, repo), "x/T-0001"); got != tip {
		t.Errorf("MERGED で head が先と同じなのに消せない: %s", why)
	}
	view("OPEN", tip)
	if got, why := c.mergedPRHead(openClone(t, repo), "x/T-0001"); got != "" || !strings.Contains(why, "MERGED でない") {
		t.Errorf("OPEN の PR の branch を消そうとした: %q %q", got, why)
	}
	view("MERGED", tip)
	run("commit", "-q", "--allow-empty", "-m", "after the PR")
	run("checkout", "-q", "-B", "x/T-0001")
	if got, why := c.mergedPRHead(openClone(t, repo), "x/T-0001"); got != "" || !strings.Contains(why, "commit が足されている") {
		t.Errorf("PR のあとに commit が足された branch を消そうとした: %q %q", got, why)
	}
	os.WriteFile(filepath.Join(tmp, "fail"), nil, 0o644)
	if got, _ := c.mergedPRHead(openClone(t, repo), "x/T-0001"); got != "" {
		t.Error("PR が読めないのに消そうとした")
	}
}

func TestCompareAndDeleteBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	repo := filepath.Join(t.TempDir(), "repo")
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	run("commit", "-q", "--allow-empty", "-m", "base")
	run("branch", "b")
	old := run("rev-parse", "refs/heads/b")
	run("checkout", "-q", "-B", "b")
	run("commit", "-q", "--allow-empty", "-m", "later")
	run("checkout", "-q", "--detach")
	if _, err := git(repo, "update-ref", "-d", "refs/heads/b", old); err == nil {
		t.Error("進んだ branch を消した")
	}
	if _, err := git(repo, "rev-parse", "--verify", "refs/heads/b"); err != nil {
		t.Error("進んだ branch が無くなった")
	}
}

func TestBranchCheckedOut(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	tmp := t.TempDir()
	repo, wt := filepath.Join(tmp, "repo"), filepath.Join(tmp, "wt")
	for _, args := range [][]string{
		{"init", "-q", repo},
		{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "base"},
		{"-C", repo, "branch", "topic"},
		{"-C", repo, "worktree", "add", "-q", wt, "topic"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if !branchCheckedOut(openClone(t, repo), "topic") {
		t.Error("worktree が使っている branch を使用中と見ない")
	}
	if branchCheckedOut(openClone(t, repo), "other") {
		t.Error("誰も使っていない branch を使用中と見た")
	}
	if out, err := exec.Command("git", "-C", repo, "worktree", "remove", wt).CombinedOutput(); err != nil {
		t.Fatalf("worktree remove: %v %s", err, out)
	}
	if branchCheckedOut(openClone(t, repo), "topic") {
		t.Error("worktree を消したあとも使用中と見た")
	}
}

func TestDeleteBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	tmp := t.TempDir()
	repo, wt := filepath.Join(tmp, "repo"), filepath.Join(tmp, "wt")
	for _, args := range [][]string{
		{"init", "-q", repo},
		{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "base"},
		{"-C", repo, "branch", "used"},
		{"-C", repo, "branch", "free"},
		{"-C", repo, "worktree", "add", "-q", wt, "used"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if kept := deleteBranch(openClone(t, repo), "free"); kept != "" {
		t.Errorf("消せる branch で理由を返した: %q", kept)
	}
	if _, err := git(repo, "rev-parse", "--verify", "refs/heads/free"); err == nil {
		t.Error("消せる branch が残った")
	}
	kept := deleteBranch(openClone(t, repo), "used")
	if !strings.Contains(kept, "branch used は消せなかったので残した") {
		t.Errorf("消せなかった branch で理由を返さない: %q", kept)
	}
	if _, err := git(repo, "rev-parse", "--verify", "refs/heads/used"); err != nil {
		t.Error("消せなかった branch が無くなった")
	}
}

// ADR-0068 受け入れ条件 17: main を取り込んだ PR がマージされたあと、手元の branch が取り込みの前の head に止まっていても
// （足された commit が無く、PR の head の祖先なら）片付ける。取り込みの commit は GitHub の側にしか無いので、origin から取ってきて見る。
func TestMergedPRHeadBehind(t *testing.T) {
	for _, c := range []string{"git", "sh"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s が無い", c)
		}
	}
	tmp := t.TempDir()
	origin, repo, other, bin := filepath.Join(tmp, "origin.git"), filepath.Join(tmp, "repo"), filepath.Join(tmp, "other"), filepath.Join(tmp, "bin")
	g := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	g(tmp, "init", "-q", "--bare", "-b", "main", origin)
	g(tmp, "clone", "-q", origin, repo)
	g(repo, "commit", "-q", "--allow-empty", "-m", "base")
	g(repo, "push", "-q", "origin", "HEAD:main")
	g(repo, "checkout", "-q", "-b", "x/T-0001")
	g(repo, "commit", "-q", "--allow-empty", "-m", "pr")
	tip := g(repo, "rev-parse", "HEAD")
	g(repo, "push", "-q", "origin", "HEAD:x/T-0001")
	g(repo, "checkout", "-q", "--detach")
	// GitHub の側: main が進み、「Update branch」で PR の branch に main を取り込む（手元の clone は取ってこない）
	g(tmp, "clone", "-q", origin, other)
	g(other, "commit", "-q", "--allow-empty", "-m", "another PR")
	g(other, "push", "-q", "origin", "HEAD:main")
	g(other, "checkout", "-q", "-b", "pr", "origin/x/T-0001")
	g(other, "merge", "-q", "--no-edit", "main")
	merged := g(other, "rev-parse", "HEAD")
	g(other, "push", "-q", "origin", "HEAD:x/T-0001")
	if exec.Command("git", "-C", repo, "cat-file", "-e", merged+"^{commit}").Run() == nil {
		t.Fatal("前提: 取り込みの commit が手元にある")
	}

	os.MkdirAll(bin, 0o755)
	os.MkdirAll(filepath.Join(tmp, "kanban", "issues", "T-0001", "library"), 0o755)
	os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\ncat \"$FAKE\"/view\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE", tmp)
	l := &ledger.Ledger{Root: tmp, Slug: "x", Dir: filepath.Join(tmp, "kanban")}
	c := &ctx{l: l, id: "T-0001"}
	os.WriteFile(c.reportPath(), []byte(`{"commit": "`+tip+`", "pr": "https://github.com/example/app/pull/7"}`), 0o644)
	os.WriteFile(filepath.Join(tmp, "view"), []byte(`{"state":"MERGED","headRefOid":"`+merged+`"}`), 0o644)

	if got, why := c.mergedPRHead(openClone(t, repo), "x/T-0001"); got != tip {
		t.Fatalf("取り込みの前の head に止まった branch を片付けない: %q %q", got, why)
	}
	// 手元で commit を足した branch は、PR の head の祖先でないので残す
	g(repo, "checkout", "-q", "x/T-0001")
	g(repo, "commit", "-q", "--allow-empty", "-m", "after")
	g(repo, "checkout", "-q", "--detach")
	if got, why := c.mergedPRHead(openClone(t, repo), "x/T-0001"); got != "" || !strings.Contains(why, "commit が足されている") {
		t.Fatalf("PR の head の祖先でない branch を消そうとした: %q %q", got, why)
	}
	// PR の head が origin からも取ってこられなければ、祖先と読まない
	if AncestorOfMerged(openClone(t, repo), tip, strings.Repeat("e", 40)) {
		t.Fatal("取ってこられない head の祖先と読んだ")
	}
	if AncestorOfMerged(openClone(t, repo), "x", merged) {
		t.Fatal("sha でない先を祖先と読んだ")
	}
}
