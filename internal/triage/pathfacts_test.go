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
