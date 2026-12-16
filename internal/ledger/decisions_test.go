package ledger

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func decisionsGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

// decisionsOrigin は、dir に origin（既定の branch が main の bare）を持つ clone を作り、origin の main に置き場を入れる。
func decisionsOrigin(t *testing.T, dir string) {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	decisionsGit(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	decisionsGit(t, tmp, "clone", "-q", origin, dir)
	if err := os.MkdirAll(filepath.Join(dir, DecisionsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, DecisionsDir, "2026-01-01-sample.md"), []byte("# sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	decisionsGit(t, dir, "add", ".")
	decisionsGit(t, dir, "commit", "-q", "-m", "記録")
	decisionsGit(t, dir, "push", "-q", "origin", "HEAD:main")
}

// origin が応答しないとき、置き場の照らしは decisionsWait で諦めて誤りを返す（triage と retro の apply は鍵を持ったまま呼ぶ）。
// git は資格情報を端末で聞かない。
func TestRepoHasDecisionsGivesUpOnSilentOrigin(t *testing.T) {
	ghq, bin, env := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "env")
	t.Setenv("GHQ_ROOT", ghq)
	os.MkdirAll(filepath.Join(ghq, "github.com/example/app"), 0o755)
	fake := "#!/bin/sh\necho \"$GIT_TERMINAL_PROMPT\" >" + env + "\nsleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	old := decisionsWait
	decisionsWait = time.Second
	t.Cleanup(func() { decisionsWait = old })
	start := time.Now()
	has, err := RepoHasDecisions("github.com/example/app")
	if took := time.Since(start); err == nil || has || took > 10*time.Second {
		t.Fatalf("応答しない origin: has=%v err=%v（%v）", has, err, took)
	}
	if b, _ := os.ReadFile(env); strings.TrimSpace(string(b)) != "0" {
		t.Errorf("git に GIT_TERMINAL_PROMPT=0 を渡さない: %q", b)
	}
}

// 読めない理由に、clone の置き場（GHQ_ROOT の下の絶対パス）を書かない。理由の1行は Chief of Staff が依頼書や報告に写しうる。
func TestRepoHasDecisionsHidesClonePath(t *testing.T) {
	ghq := filepath.Join(t.TempDir(), "secret-root")
	t.Setenv("GHQ_ROOT", ghq)
	_, err := RepoHasDecisions("github.com/example/none")
	if err == nil || strings.Contains(err.Error(), ghq) {
		t.Fatalf("clone の無い repo の理由: %v", err)
	}
}

// clone の置き場が git の repo でないフォルダなら、git が親の repo（セルの repo など）を探して照らすことはしない。
func TestRepoHasDecisionsDoesNotClimbToParentRepo(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "cell")
	decisionsOrigin(t, parent)
	ghq := filepath.Join(parent, ".ghq")
	t.Setenv("GHQ_ROOT", ghq)
	if err := os.MkdirAll(filepath.Join(ghq, "github.com/example/app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if has, err := RepoHasDecisions("github.com/example/app"); has || err == nil {
		t.Fatalf("clone でないフォルダで親の repo を照らした: has=%v err=%v", has, err)
	}
}

// 同じ clone の追跡の ref が鍵で取り直せないとき（並べて走る fetch）は、置き場が「無い」と読まず誤りを返す。
func TestRepoHasDecisionsLockedRef(t *testing.T) {
	ghq := t.TempDir()
	t.Setenv("GHQ_ROOT", ghq)
	dir := filepath.Join(ghq, "github.com/example/app")
	decisionsOrigin(t, dir)
	if has, err := RepoHasDecisions("github.com/example/app"); !has || err != nil {
		t.Fatalf("置き場を持つ repo: has=%v err=%v", has, err)
	}
	// origin を先へ進め、取り直しが追跡の ref を書く要がある形にする
	other := filepath.Join(t.TempDir(), "other")
	decisionsGit(t, ghq, "clone", "-q", filepath.Join(dir, ".git"), other)
	decisionsGit(t, other, "remote", "set-url", "origin", strings.TrimSpace(gitRemote(t, dir)))
	decisionsGit(t, other, "commit", "-q", "--allow-empty", "-m", "先へ")
	decisionsGit(t, other, "push", "-q", "origin", "HEAD:main")
	if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "remotes", "origin", "main.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if has, err := RepoHasDecisions("github.com/example/app"); has || err == nil {
		t.Fatalf("鍵で取り直せない ref: has=%v err=%v", has, err)
	}
}

// Chief Engineer とレビュアーの課題には、置き場を持つ repo でも行を足さない（3つの道で同じ）。
func TestDecisionsBriefSkipsNonWorkers(t *testing.T) {
	ghq := t.TempDir()
	t.Setenv("GHQ_ROOT", ghq)
	decisionsOrigin(t, filepath.Join(ghq, "github.com/example/app"))
	for profile, want := range map[string]int{"claude": 1, "": 1, "chief-engineer": 0, "codex-review": 0} {
		got, err := DecisionsBrief("x\n", "github.com/example/app", profile)
		if err != nil || strings.Count(got, DecisionsLine) != want {
			t.Errorf("profile %q: err=%v\n%s", profile, err, got)
		}
	}
}

func gitRemote(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// 「決まり｜守らせるもの」の表の行だけを、見出しと区切りを除いて読む。区切りの無い見出し・フェンスの中・ほかの表は読まない。
func TestRuleRows(t *testing.T) {
	md := "| 決まり | 守らせるもの |\r\n|---|---|\r\n| a | b |\r\n| c | d |\r\n\r\n" +
		"| 決まり | 守らせるもの |\n本文\n| e | f |\n" +
		"```\n| 決まり | 守らせるもの |\n|---|---|\n| g | h |\n```\n" +
		"| する | しない |\n|---|---|\n| i | j |\n" +
		"  |  決まり  |  守らせるもの  |\n| :--- | ---: |\n| k | l |\n"
	got := strings.Join(RuleRows(md), ",")
	if got != "| a | b |,| c | d |,| k | l |" {
		t.Fatalf("RuleRows = %q", got)
	}
}

func TestRuleDiff(t *testing.T) {
	tbl := func(rows ...string) string {
		return "| 決まり | 守らせるもの |\n|---|---|\n" + strings.Join(rows, "\n") + "\n"
	}
	for _, c := range []struct {
		name           string
		old, new       string
		added, changed int
	}{
		{"足した", tbl("| a | b |"), tbl("| a | b |", "| c | d |", "| e | f |"), 2, 0},
		{"新しい文書の表", "", tbl("| a | b |"), 1, 0},
		{"書き換えた", tbl("| a | b |"), tbl("| a。 | b |"), 0, 1},
		{"書き換えて足した", tbl("| a | b |"), tbl("| a。 | b |", "| c | d |"), 1, 1},
		{"並べ替えた", tbl("| a | b |", "| c | d |"), tbl("| c | d |", "| a | b |"), 0, 0},
		{"消した", tbl("| a | b |", "| c | d |"), tbl("| a | b |"), 0, 0},
		{"同じ行を 2 つにした", tbl("| a | b |"), tbl("| a | b |", "| a | b |"), 1, 0},
	} {
		if a, ch := RuleDiff(c.old, c.new); a != c.added || ch != c.changed {
			t.Errorf("%s: RuleDiff = %d, %d; want %d, %d", c.name, a, ch, c.added, c.changed)
		}
	}
}
