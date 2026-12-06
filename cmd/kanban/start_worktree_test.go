package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// startRecord は kanban start が id に書いたもの: issue.yaml（created と updated を除く）と、log.jsonl のその id の最後の行（at を除く）。
func startRecord(t *testing.T, root, id string) string {
	t.Helper()
	y, err := os.ReadFile(taskFile(root, id))
	if err != nil {
		t.Fatal(err)
	}
	l, err := os.ReadFile(filepath.Join(root, "kanban", "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	row := ""
	for _, r := range strings.Split(strings.TrimSpace(string(l)), "\n") {
		if strings.Contains(r, `"id":"`+id+`"`) {
			row = r
		}
	}
	if row == "" {
		t.Fatalf("log.jsonl に %s の行が無い:\n%s", id, l)
	}
	stamp := regexp.MustCompile(`(?m)^(created|updated): .*$`)
	at := regexp.MustCompile(`"at":"[^"]*"`)
	return stamp.ReplaceAllString(string(y), "$1: -") + "\n" + at.ReplaceAllString(row, `"at":"-"`)
}

// TestStartWorktreeWritesWhatTheCheckoutWrites: kanban start --worktree <dir> を別の所で打っても、<dir> で打った
// kanban start と同じ値（status・agent・branch・worktree・repo と log の行）を書く。担当の branch の worktree と、
// レビュアーの detached worktree（worktree をまだ持たない課題）の両方で見る。
func TestStartWorktreeWritesWhatTheCheckoutWrites(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(base, "github.com", "example", "app")
	gitIn := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput(); err != nil {
			t.Skipf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn("init", "-q", "-b", "main")
	gitIn("commit", "-q", "--allow-empty", "-m", "x")
	work, detached := filepath.Join(base, "wt", "work"), filepath.Join(base, "wt", "review")
	gitIn("worktree", "add", "-q", "-b", "andon/W-0001-x", work)
	gitIn("worktree", "add", "-q", "--detach", detached, "HEAD")

	t.Setenv("HC_TERMINAL_ID", "t9")
	ledgers := map[string]string{}
	// 2 つの kanban の作成が秒をまたぐ形をいつも作る（created・updated・log の at が違っても、比べる値は同じ）
	clocks := map[string]string{"cwd": "2026-12-06T05:27:59Z", "flag": "2026-12-06T05:28:00Z"}
	for _, how := range []string{"cwd", "flag"} {
		t.Setenv("DECK_NOW", clocks[how])
		root := filepath.Join(base, how)
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("KANBAN_ROOT", root)
		kanban(t, root, "init", "--root", root, "--repo", "github.com/example/app")
		kanban(t, root, "add", "work")
		kanban(t, root, "add", "W-0001 のレビュー（1 回目）", "--parent", "W-0001", "--profile", "codex-review")
		for _, s := range []struct{ id, dir string }{{"W-0001", work}, {"W-0001-r1", detached}} {
			if how == "cwd" {
				kanban(t, s.dir, "start", s.id)
			} else {
				kanban(t, root, "start", s.id, "--worktree", s.dir)
			}
		}
		ledgers[how] = root
	}
	for _, id := range []string{"W-0001", "W-0001-r1"} {
		t.Setenv("KANBAN_ROOT", ledgers["cwd"])
		want := startRecord(t, ledgers["cwd"], id)
		got := startRecord(t, ledgers["flag"], id)
		if got != want {
			t.Errorf("%s: --worktree で書いた値が、worktree で打った start と違う:\n--worktree:\n%s\ncwd:\n%s", id, got, want)
		}
	}
	// 秒をまたぐ入力になっていること: 2 つの kanban の issue.yaml の created が違う
	for _, id := range []string{"W-0001", "W-0001-r1"} {
		for how, c := range clocks {
			if y, err := os.ReadFile(taskFile(ledgers[how], id)); err != nil || !strings.Contains(string(y), `created: "`+c+`"`) {
				t.Errorf("%s の %s の created が %s でない（秒をまたぐ入力になっていない）: %v\n%s", how, id, c, err, y)
			}
		}
	}
	// 比べる元が読めていること: 担当の課題は branch と worktree と repo を、レビュアーの課題は worktree を書いている
	w := startRecord(t, ledgers["flag"], "W-0001")
	// 変種: id で引く照合が、前方の同じ W-0001-r1 の行（後に書いた行）を W-0001 の行として拾わない
	for _, s := range []string{`"id":"W-0001"`, `"branch":"andon/W-0001-x"`, "branch: andon/W-0001-x", "worktree: " + work, "repo: github.com/example/app", "agent: t9", "status: doing"} {
		if !strings.Contains(w, s) {
			t.Errorf("W-0001 に %q が無い:\n%s", s, w)
		}
	}
	if r := startRecord(t, ledgers["flag"], "W-0001-r1"); !strings.Contains(r, "worktree: "+detached) || strings.Contains(r, "branch:") ||
		!strings.Contains(r, "repo: github.com/example/app") || !strings.Contains(r, `"id":"W-0001-r1"`) {
		t.Errorf("W-0001-r1 の worktree が detached worktree でない・branch を書いた・repo を書かない・log の行を読めていない:\n%s", r)
	}
}

// TestStartWorktreeRefusesWhatIsNotACheckout: --worktree が git の checkout でない・無い・空なら、何も書かずに断る。
func TestStartWorktreeRefusesWhatIsNotACheckout(t *testing.T) {
	root := newLedger(t)
	before, err := os.ReadFile(taskFile(root, "W-0001"))
	if err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(plain))
	for _, dir := range []string{plain, filepath.Join(plain, "gone"), ""} {
		msg := kanbanFails(t, root, "", "start", "W-0001", "--worktree="+dir)
		if !strings.Contains(msg, "--worktree") {
			t.Errorf("--worktree=%q を断る理由が --worktree を名指さない: %q", dir, msg)
		}
	}
	if after, _ := os.ReadFile(taskFile(root, "W-0001")); string(after) != string(before) {
		t.Fatalf("断ったのに書いた:\n%s", after)
	}
	// 検査が当たる場合があること: checkout なら通る
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Skipf("git: %v %s", err, out)
	}
	kanban(t, root, "start", "W-0001", "--worktree", repo)
}
