package issue

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// origin が github.com の SSH の URL の clone でも、origin に届く git（finish・impact の fetch、restack の ls-remote・push）を HTTPS で打つ。
// 偽の git は、HTTPS への書き換えを渡された呼び出しだけを手元の origin へ向け、ほかは SSH で落とす。
func TestGitSSHOrigin(t *testing.T) {
	for _, from := range []string{"git@github.com:", "ssh://git@github.com/"} {
		t.Run(from, func(t *testing.T) {
			d := t.TempDir()
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			real, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			g := func(args ...string) string {
				t.Helper()
				out, err := exec.Command(real, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
				return strings.TrimSpace(string(out))
			}
			origin, repo := filepath.Join(d, "origin"), filepath.Join(d, "repo")
			g("init", "-q", "-b", "main", origin)
			g("-C", origin, "commit", "-q", "--allow-empty", "-m", "a")
			g("clone", "-q", origin, repo)
			tip := g("-C", repo, "rev-parse", "HEAD")
			g("-C", origin, "commit", "-q", "--allow-empty", "-m", "b")
			head := g("-C", origin, "rev-parse", "HEAD")
			g("-C", repo, "remote", "set-url", "origin", from+"example/app")
			bin := filepath.Join(d, "bin")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			fake := "#!/bin/bash\nargs=()\nfor a in \"$@\"; do\n" +
				"  if [ \"$a\" = 'url.https://github.com/.insteadOf=" + from + "' ]; then a='url.file://" + origin + ".insteadOf=" + from + "example/app'; fi\n" +
				"  args+=(\"$a\")\ndone\nGIT_SSH_COMMAND=false exec " + real + " \"${args[@]}\"\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			if exec.Command("git", "-C", repo, "ls-remote", "origin").Run() == nil {
				t.Fatal("前提: 書き換えを渡さない git が origin に届いた")
			}
			if !AncestorOfMerged(openClone(t, repo), tip, head) {
				t.Error("finish: PR の head を取ってこられない")
			}
			if _, err := gitAt(openClone(t, repo), "fetch", "--quiet", "origin"); err != nil {
				t.Errorf("impact: %v", err)
			}
			if out, err := git(repo, "ls-remote", "--heads", "origin", "refs/heads/main"); err != nil || !strings.HasPrefix(out, head) {
				t.Errorf("restack の ls-remote: %q %v", out, err)
			}
			if note, err := pushHead(repo, "x", tip); err != nil || note != "" {
				t.Errorf("restack の push: %q %v", note, err)
			}
			if _, err := pushHead(repo, "x", head); err != nil {
				t.Errorf("restack の push（lease つき）: %v", err)
			}
			if got := g("-C", origin, "rev-parse", "refs/heads/x"); got != head {
				t.Errorf("push した先 %s, want %s", got, head)
			}
			if got := g("-C", repo, "remote", "get-url", "origin"); got != from+"example/app" {
				t.Errorf("clone の origin の URL を書き換えた: %s", got)
			}
			// 誤りの文は、頭に足した -c でなくサブコマンドを名乗る
			if _, err := git(repo, "rev-parse", "--verify", "nothing"); err == nil || !strings.HasPrefix(err.Error(), "git rev-parse: ") {
				t.Errorf("誤りの文: %v", err)
			}
		})
	}
}

// 利用者の git の設定に origin の URL があっても、載せ替えの ls-remote と push は clone の origin にだけ届き、利用者の repo に push しない。
func TestGitIgnoresUserOrigin(t *testing.T) {
	d := t.TempDir()
	conf := filepath.Join(d, "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin, user, repo := filepath.Join(d, "origin.git"), filepath.Join(d, "user.git"), filepath.Join(d, "repo")
	g("init", "-q", "--bare", "-b", "main", origin)
	g("init", "-q", "--bare", "-b", "main", user)
	g("clone", "-q", origin, repo)
	g("-C", repo, "commit", "-q", "--allow-empty", "-m", "a")
	head := g("-C", repo, "rev-parse", "HEAD")
	g("config", "--global", "remote.origin.url", user)
	if _, err := git(repo, "push", "origin", "HEAD:refs/heads/x"); err != nil {
		t.Errorf("push: %v", err)
	}
	if _, err := git(repo, "push", "--force-with-lease=refs/heads/x:"+head, "origin", "HEAD:refs/heads/x"); err != nil {
		t.Errorf("push（lease つき）: %v", err)
	}
	if out, err := git(repo, "ls-remote", "--heads", "origin", "refs/heads/x"); err != nil || !strings.HasPrefix(out, head) {
		t.Errorf("ls-remote: %q %v", out, err)
	}
	if got := g("-C", user, "for-each-ref"); got != "" {
		t.Errorf("利用者の repo に push した: %s", got)
	}
}

// pushHead は、origin に無い branch なら push して upstream を付け、clone の設定が鍵で書けなくても push を済ませて知らせる。
// 名指した commit を送るので、その commit を持たない別の repo に差し替わった worktree からは、何も送らない。
func TestPushHead(t *testing.T) {
	d := t.TempDir()
	conf := filepath.Join(d, "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin, user, repo, other := filepath.Join(d, "origin.git"), filepath.Join(d, "user.git"), filepath.Join(d, "repo"), filepath.Join(d, "other")
	g("init", "-q", "--bare", "-b", "main", origin)
	g("init", "-q", "--bare", "-b", "main", user)
	g("clone", "-q", origin, repo)
	g("-C", repo, "commit", "-q", "--allow-empty", "-m", "a")
	head := g("-C", repo, "rev-parse", "HEAD")
	g("config", "--global", "remote.origin.url", user)
	for _, b := range []string{"x", "locked"} {
		g("-C", repo, "checkout", "-q", "--no-track", "-b", b, head)
		lock := filepath.Join(repo, ".git", "config.lock")
		if b == "locked" {
			if err := os.WriteFile(lock, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		note, err := pushHead(repo, b, head)
		os.Remove(lock)
		if err != nil || (note != "") != (b == "locked") {
			t.Errorf("%s: %q %v", b, note, err)
		}
		if got := g("-C", origin, "rev-parse", "refs/heads/"+b); got != head {
			t.Errorf("%s: origin に %s", b, got)
		}
	}
	if got := g("-C", repo, "config", "branch.x.remote") + " " + g("-C", repo, "config", "branch.x.merge"); got != "origin refs/heads/x" {
		t.Errorf("upstream = %q", got)
	}
	g("clone", "-q", origin, other)
	g("-C", other, "remote", "set-url", "origin", origin)
	g("-C", other, "commit", "-q", "--allow-empty", "-m", "別の repo")
	was := g("-C", origin, "for-each-ref")
	if _, err := pushHead(other, "y", strings.Repeat("e", 40)); err == nil || g("-C", origin, "for-each-ref") != was {
		t.Errorf("手元に無い commit を名指した push: %v", err)
	}
	if got := g("-C", user, "for-each-ref"); got != "" {
		t.Errorf("利用者の repo に push した: %s", got)
	}
}
