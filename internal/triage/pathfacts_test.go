package triage

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// origin が応答しない（ls-remote か fetch が返らない）repo では、待つ長さで切り、確かめられなかった理由の 1 行を返す。
// 切らないと、andon retro apply が flock を持ったまま止まる。
func TestPathFactsGiveUpOnSilentOrigin(t *testing.T) {
	// hold は返らない形。self は git 自身が止まる。ほかは git が子（remote helper の代わり）を残して止まり、子が pipe を持ち続ける
	// （both は標準出力と標準エラー、stdout・stderr は片方だけ）。期限で git を止めても、子が pipe を持つと出力の読み取りが終わらない
	holds := map[string]string{
		"self":   "exec sleep 30",
		"both":   "sleep 30 & wait",
		"stdout": "sleep 30 2>/dev/null & wait",
		"stderr": "sleep 30 >/dev/null & wait",
	}
	for _, stuck := range []string{"ls-remote", "fetch"} {
		for _, hold := range []string{"self", "both", "stdout", "stderr"} {
			t.Run(stuck+"-"+hold, func(t *testing.T) { silentOrigin(t, stuck, holds[hold]) })
		}
	}
}

func silentOrigin(t *testing.T, stuck, hold string) {
	ghq := t.TempDir()
	t.Setenv("GHQ_ROOT", ghq)
	t.Setenv("HOME", ghq)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git が無い")
	}
	// clone は origin（既定の branch が main の bare の repo）を持つ。stuck の subcommand だけが返らない
	origin, clone := filepath.Join(t.TempDir(), "o.git"), filepath.Join(ghq, "github.com/example/app")
	for _, args := range [][]string{{"init", "-q", "--bare", "-b", "main", origin}, {"init", "-q", clone}, {"-C", clone, "remote", "add", "origin", origin},
		{"-C", clone, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "a"}, {"-C", clone, "push", "-q", "origin", "HEAD:main"}} {
		if out, err := exec.Command(real, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	bin := t.TempDir()
	script := "#!/usr/bin/env bash\nfor a in \"$@\"; do [ \"$a\" = " + stuck + " ] && { " + hold + "; exit 1; }; done\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	defer func(w time.Duration) { pathFactsWait = w }(pathFactsWait)
	pathFactsWait = time.Second
	start := time.Now()
	got := PathFacts()("github.com/example/app", []string{"tests/a.sh"}, nil)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("応答しない origin を %v 待った", d)
	}
	if len(got) != 1 || !strings.Contains(got[0], "確かめられなかった") || !strings.Contains(got[0], "待つ長さを過ぎた") {
		t.Errorf("待つ長さを過ぎた理由の 1 行でない: %q", got)
	}
}

// clone の置き場が repo でないとき、latestMainCtx は外側の repo（GHQ_ROOT を囲む、origin を持つ repo）を辿らず、誤りを返す。
// 辿ると、外側の repo の既定の branch の commit を clone のものとして返してしまう。置き場が外側の repo の中を指す symlink の形と、
// 確かめたあと（ls-remote の直前）に clone の .git が消える形も見る。
func TestLatestMainSkipsOuterRepo(t *testing.T) {
	for _, shape := range []string{"repo でないフォルダ", "外側の repo の中を指す symlink", "確かめたあとに差し替わる"} {
		t.Run(shape, func(t *testing.T) { latestMainOuter(t, shape) })
	}
}

// clone を読めない（権限で入れない）とき、「repo でない」と取り違えず、git の理由を添えて返す。
func TestLatestMainKeepsGitReason(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root は権限で断られない")
	}
	ghq := t.TempDir()
	t.Setenv("GHQ_ROOT", ghq)
	t.Setenv("HOME", ghq)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	clone := filepath.Join(ghq, "github.com/example/app")
	if out, err := exec.Command("git", "init", "-q", clone).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if err := os.Chmod(clone, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(clone, 0o755) }) // t.TempDir が消せるよう戻す
	_, err := latestMain("github.com/example/app")
	if err == nil || !strings.Contains(err.Error(), "repo として読めない") || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("理由を添えていない: %v", err)
	}
}

func latestMainOuter(t *testing.T, shape string) {
	outer := t.TempDir()
	t.Setenv("HOME", outer)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git が無い")
	}
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(real, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	origin, work := filepath.Join(outer, "o.git"), filepath.Join(outer, "work")
	run("init", "-q", "--bare", "-b", "main", origin)
	run("init", "-q", "-b", "main", work)
	run("-C", work, "remote", "add", "origin", origin)
	run("-C", work, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "a")
	run("-C", work, "push", "-q", "origin", "main")
	ghq := filepath.Join(work, "ghq")
	t.Setenv("GHQ_ROOT", ghq)
	clone := filepath.Join(ghq, "github.com/example/app")
	if err := os.MkdirAll(filepath.Dir(clone), 0o755); err != nil {
		t.Fatal(err)
	}
	switch shape {
	case "repo でないフォルダ":
		if err := os.Mkdir(clone, 0o755); err != nil {
			t.Fatal(err)
		}
	case "外側の repo の中を指す symlink":
		plain := filepath.Join(work, "plain")
		if err := os.Mkdir(plain, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(plain, clone); err != nil {
			t.Fatal(err)
		}
	case "確かめたあとに差し替わる":
		// clone は origin を持つ本物の repo。確かめ（rev-parse）のあと、ls-remote の直前に偽の git が clone の .git を消す
		run("init", "-q", clone)
		run("-C", clone, "remote", "add", "origin", origin)
		bin := t.TempDir()
		script := "#!/usr/bin/env bash\nfor a in \"$@\"; do [ \"$a\" = ls-remote ] && rm -rf " + clone + "/.git; done\nexec " + real + " \"$@\"\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	if got, err := latestMain("github.com/example/app"); err == nil {
		t.Errorf("repo でない clone で外側の repo を辿った: commit %q", got)
	}
	if shape == "確かめたあとに差し替わる" {
		return
	}
	// PathFacts も、外側の repo の木で照らさず、確かめられなかった理由の 1 行を返す（clone の置き場は書かない）
	lines := PathFacts()("github.com/example/app", []string{"tests/a.sh"}, nil)
	if len(lines) != 1 || !strings.Contains(lines[0], "確かめられなかった") || !strings.Contains(lines[0], "repo として読めない") || strings.Contains(lines[0], outer) {
		t.Errorf("理由の 1 行でない: %q", lines)
	}
}

// clone の .git が gitdir: のファイル（worktree・--separate-git-dir・submodule と同じ相対の gitdir）でも、GIT_DIR に渡した
// ファイルを git が辿り、latestMainCtx は origin の既定の branch の commit を読める。
func TestLatestMainReadsGitFile(t *testing.T) {
	for _, shape := range []string{"worktree", "separate-git-dir", "相対の gitdir"} {
		t.Run(shape, func(t *testing.T) {
			ghq, want := gitFileClone(t, shape, "github.com/example/app")
			t.Setenv("GHQ_ROOT", ghq)
			if got, err := latestMain("github.com/example/app"); err != nil || got != want {
				t.Errorf("gitdir: のファイルの clone を読めない: commit %q（期待 %q）, err %v", got, want, err)
			}
		})
	}
}

// GHQ_ROOT が相対パスでも clone を読め、所有者が違う clone は git の safe.directory の確かめで断る。
func TestLatestMainRelativeRootAndOwner(t *testing.T) {
	ghq, want := gitFileClone(t, "separate-git-dir", "github.com/example/app")
	t.Chdir(filepath.Dir(ghq))
	t.Setenv("GHQ_ROOT", filepath.Base(ghq))
	if got, err := latestMain("github.com/example/app"); err != nil || got != want {
		t.Errorf("相対の GHQ_ROOT で読めない: commit %q（期待 %q）, err %v", got, want, err)
	}
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
	if got, err := latestMain("github.com/example/app"); err == nil || !strings.Contains(err.Error(), "dubious ownership") {
		t.Errorf("所有者の違う clone を読んだ: commit %q, err %v", got, err)
	}
}

// gitFileClone は、.git が gitdir: のファイルである clone を GHQ_ROOT の下の name に作り、GHQ_ROOT と origin の main の commit を返す。
func gitFileClone(t *testing.T, shape, name string) (string, string) {
	t.Helper()
	d := t.TempDir()
	t.Setenv("HOME", d)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin, seed, ghq := filepath.Join(d, "o.git"), filepath.Join(d, "seed"), filepath.Join(d, "ghq")
	git("init", "-q", "--bare", "-b", "main", origin)
	git("init", "-q", "-b", "main", seed)
	git("-C", seed, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "a")
	git("-C", seed, "push", "-q", origin, "main")
	clone := filepath.Join(ghq, name)
	if err := os.MkdirAll(filepath.Dir(clone), 0o755); err != nil {
		t.Fatal(err)
	}
	switch shape {
	case "worktree":
		main := filepath.Join(d, "main")
		git("clone", "-q", origin, main)
		git("-C", main, "worktree", "add", "-q", "-b", "x", clone)
	case "separate-git-dir":
		git("clone", "-q", "--separate-git-dir="+filepath.Join(d, "sep.git"), origin, clone)
	case "相対の gitdir":
		// submodule の .git と同じく、gitdir: の先を .git のファイルの置き場からの相対で書く
		git("clone", "-q", "--separate-git-dir="+filepath.Join(filepath.Dir(clone), ".app.git"), origin, clone)
		if err := os.WriteFile(filepath.Join(clone, ".git"), []byte("gitdir: ../.app.git\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(clone, ".git")); err != nil || !strings.HasPrefix(string(b), "gitdir: ") {
		t.Fatalf("検査の前提: clone の .git が gitdir: のファイルでない: %q %v", b, err)
	}
	return ghq, git("-C", seed, "rev-parse", "HEAD")
}

// 利用者の git の設定に origin の URL があっても、latestMain は clone の origin の main を読む。
func TestLatestMainIgnoresUserOrigin(t *testing.T) {
	d := t.TempDir()
	t.Setenv("HOME", d)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(d, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin, clone := filepath.Join(d, "o"), filepath.Join(d, "ghq", "github.com/example/app")
	git("init", "-q", "-b", "main", origin)
	git("-C", origin, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "a")
	git("clone", "-q", origin, clone)
	git("config", "--global", "remote.origin.url", filepath.Join(d, "user.git"))
	t.Setenv("GHQ_ROOT", filepath.Join(d, "ghq"))
	if got, err := latestMain("github.com/example/app"); err != nil || got != git("-C", origin, "rev-parse", "HEAD") {
		t.Errorf("latestMain = %q %v", got, err)
	}
}
