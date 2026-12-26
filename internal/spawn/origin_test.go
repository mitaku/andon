package spawn

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// GitHubHTTPS を通した git は、github.com の SSH の URL（scp の形と ssh:// の形）を HTTPS で読み、ほかのホストの URL は変えない。
func TestGitHubHTTPS(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for url, want := range map[string]string{
		"git@github.com:example/app.git":       "https://github.com/example/app.git",
		"ssh://git@github.com/example/app.git": "https://github.com/example/app.git",
		"https://github.com/example/app":       "https://github.com/example/app",
		"git@example.com:example/app":          "git@example.com:example/app",
		"ssh://git@example.com/example/app":    "ssh://git@example.com/example/app",
	} {
		out, err := exec.Command("git", GitHubHTTPS("ls-remote", "--get-url", url)...).Output()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("%s を %q で読む（%v）, want %q", url, got, err, want)
		}
	}
}

// 利用者の git の設定に origin の URL（と pushurl）があっても、OriginCommand の ls-remote・fetch・push は clone の origin にだけ届く。
// 追跡の ref は今までどおり refs/remotes/origin/ に入り、clone の設定は変わらない。clone に origin が無ければ、利用者の origin に届かず断る。
func TestOriginCommandIgnoresUserOrigin(t *testing.T) {
	outer, g := gitDirFixture(t)
	commit := func(dir, msg string) string {
		g("-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", msg)
		return g("-C", dir, "rev-parse", "HEAD")
	}
	clone, origin, user := filepath.Join(outer, "clone"), filepath.Join(outer, "bare.git"), filepath.Join(t.TempDir(), "user.git")
	g("-C", clone, "remote", "set-url", "origin", origin)
	head := commit(clone, "mine")
	other := filepath.Join(t.TempDir(), "other")
	g("init", "-q", "-b", "main", other)
	commit(other, "利用者の別の repo")
	g("clone", "-q", "--bare", other, user)
	want, was := g("-C", origin, "rev-parse", "main"), g("-C", user, "for-each-ref")

	conf := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	g("config", "--global", "remote.origin.url", user)
	if got := g("-C", clone, "ls-remote", "origin", "refs/heads/main"); strings.HasPrefix(got, want) {
		t.Fatal("前提: 素の git が利用者の origin を読まない")
	}
	for _, pushurl := range []bool{false, true} {
		if pushurl {
			g("config", "--global", "remote.origin.pushurl", user)
		}
		local := g("-C", clone, "config", "--local", "--list")
		gd, err := OpenGitDir(clone)
		if err != nil {
			t.Fatal(err)
		}
		defer gd.Close()
		if out, err := gd.OriginOutput("ls-remote", "origin", "refs/heads/main"); err != nil || !strings.HasPrefix(out, want) {
			t.Errorf("ls-remote = %q %v", out, err)
		}
		if _, err := gd.OriginOutput("fetch", "-q", "origin"); err != nil || g("-C", clone, "rev-parse", "refs/remotes/origin/main") != want {
			t.Errorf("fetch: %v", err)
		}
		branch := map[bool]string{false: "refs/heads/a", true: "refs/heads/b"}[pushurl]
		if _, err := gd.OriginOutput("push", "origin", head+":"+branch); err != nil || g("-C", origin, "rev-parse", branch) != head {
			t.Errorf("push: %v", err)
		}
		if got := g("-C", clone, "rev-parse", strings.Replace(branch, "heads", "remotes/origin", 1)); got != head {
			t.Errorf("push のあとの追跡の ref = %s", got)
		}
		if u, err := gd.OriginURL(); err != nil || u != origin {
			t.Errorf("OriginURL = %q %v", u, err)
		}
		if got := g("-C", clone, "config", "--local", "--list"); got != local {
			t.Errorf("clone の設定が変わった:\n%s", got)
		}
	}
	// clone に origin が無い
	g("-C", clone, "config", "--local", "--unset", "remote.origin.url")
	gd, err := OpenGitDir(clone)
	if err != nil {
		t.Fatal(err)
	}
	defer gd.Close()
	for _, args := range [][]string{{"ls-remote", "origin"}, {"fetch", "-q", "origin"}, {"push", "origin", head + ":refs/heads/c"}} {
		if out, err := gd.OriginOutput(args...); err == nil {
			t.Errorf("origin の無い clone の %v が通った: %q", args, out)
		}
	}
	if u, err := gd.OriginURL(); err == nil {
		t.Errorf("origin の無い clone の OriginURL = %q", u)
	}
	if got := g("-C", user, "for-each-ref"); got != was {
		t.Errorf("利用者の repo に push した:\n%s", got)
	}
}

// 設定を読めないとき・push に -u を渡したときは、打たずに断る。利用者の origin が無い push は origin の名前のまま打ち（hook に渡る）、
// 読み替えた名前は回ごとに変わらない。worktree の設定に在る origin も clone のものとして読む。
func TestOriginCommandRefusesAndKeepsName(t *testing.T) {
	outer, g := gitDirFixture(t)
	clone, origin := filepath.Join(outer, "clone"), filepath.Join(outer, "bare.git")
	g("-C", clone, "remote", "set-url", "origin", origin)
	conf := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	gd, err := OpenGitDir(clone)
	if err != nil {
		t.Fatal(err)
	}
	defer gd.Close()
	seen := filepath.Join(t.TempDir(), "seen")
	if err := os.WriteFile(filepath.Join(clone, ".git", "hooks", "pre-push"), []byte("#!/bin/sh\necho \"$1\" >> "+seen+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gd.OriginOutput("push", "origin", "HEAD:refs/heads/a"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(seen); err != nil || string(b) != "origin\n" {
		t.Errorf("hook に渡った remote の名前 = %q %v", b, err)
	}

	g("config", "--global", "remote.origin.url", filepath.Join(outer, "wt"))
	name := func() string { return strings.Join(OriginCommand(gd.Command, "fetch", "origin").Args, " ") }
	if a, b := name(), name(); a != b || !strings.Contains(a, "andon-origin-") || !strings.Contains(a, "followRemoteHEAD=never") {
		t.Errorf("読み替えた command: %q・%q", a, b)
	}
	for _, u := range []string{"-u", "--set-upstream"} {
		if out, err := gd.OriginOutput("push", u, "origin", "HEAD:refs/heads/u"); err == nil {
			t.Errorf("push %s が通った: %q", u, out)
		}
	}
	unread := func(args ...string) *exec.Cmd {
		if args[0] == "config" {
			return exec.Command("sh", "-c", "exit 3")
		}
		return gd.Command(args...)
	}
	for _, args := range [][]string{{"push", "origin", "HEAD:refs/heads/z"}, {"fetch", "origin"}, {"ls-remote", "origin"}} {
		if err := OriginCommand(unread, args...).Run(); err == nil || !strings.Contains(err.Error(), "読めない") {
			t.Errorf("設定を読めない %v: %v", args, err)
		}
	}
	if err := exec.Command("git", "-C", origin, "rev-parse", "--verify", "-q", "refs/heads/z").Run(); err == nil {
		t.Error("設定を読めないのに push した")
	}

	g("-C", clone, "config", "extensions.worktreeConfig", "true")
	g("-C", clone, "config", "--unset", "remote.origin.url")
	g("-C", clone, "config", "--worktree", "remote.origin.url", origin)
	if u, err := gd.OriginURL(); err != nil || u != origin {
		t.Errorf("worktree の設定の origin = %q %v", u, err)
	}
	if err := os.WriteFile(filepath.Join(clone, ".git", "config"), []byte("[core\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if u, err := gd.OriginURL(); err == nil || strings.Contains(err.Error(), errNoOrigin.Error()) {
		t.Errorf("壊れた設定の OriginURL = %q %v", u, err)
	}
}

// worktree を作るときの fetch と ls-remote も、利用者の origin に届かない（前の課題の branch の上に積む形を含む）。
func TestNewWorktreeIgnoresUserOrigin(t *testing.T) {
	outer, g := gitDirFixture(t)
	t.Setenv("ANDON_WORKSPACE", t.TempDir()) // worktree の置き場
	clone, origin := filepath.Join(outer, "clone"), filepath.Join(outer, "bare.git")
	g("-C", clone, "remote", "set-url", "origin", origin)
	head := g("-C", origin, "rev-parse", "main")
	g("-C", origin, "branch", "prev", "main")
	conf := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	g("config", "--global", "remote.origin.url", filepath.Join(outer, "no-such-repo"))
	if _, err := NewWorktree(clone, "sample", "S-0001", "a"); err != nil {
		t.Errorf("NewWorktree: %v", err)
	}
	if _, err := NewWorktreeOn(clone, "sample", "S-0002", "b", Onto{Branch: "prev", Commit: head}); err != nil {
		t.Errorf("NewWorktreeOn: %v", err)
	}
}
