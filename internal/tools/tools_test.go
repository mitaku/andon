package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/tools/toolstest"
)

func TestInstallCallsMiseInRoot(t *testing.T) {
	f := toolstest.New(t, "")
	root := t.TempDir()
	toolstest.Manifest(t, root)
	installed, err := Install(root)
	if err != nil || installed {
		t.Fatalf("installed=%v err=%v", installed, err)
	}
	if got := f.Calls(); len(got) != 1 || got[0] != "mise install | cwd="+root {
		t.Errorf("calls = %q", got)
	}
	if line := Satisfy(root); line != "" {
		t.Errorf("入っているときに 1 行出した: %q", line)
	}
}

// 呼び手（役の端末）が別の worktree の MISE_SYSTEM_CONFIG_FILE を持っていても、mise install には入れる worktree の
// mise.toml を渡す（引き継いだ既定のまま打つと、別の worktree が名指す道具まで入れようとする）
func TestInstallOverridesInheritedSystemConfig(t *testing.T) {
	toolstest.New(t, "")
	envlog := filepath.Join(t.TempDir(), "env")
	t.Setenv("FAKE_MISE_ENVLOG", envlog)
	t.Setenv(EnvKey, filepath.Join(t.TempDir(), Manifest))
	root := t.TempDir()
	toolstest.Manifest(t, root)
	if _, err := Install(root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(envlog)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(b)), filepath.Join(root, Manifest); got != want {
		t.Errorf("mise install が受けた %s = %q、want %q", EnvKey, got, want)
	}
}

func TestInstallReportsInstalled(t *testing.T) {
	toolstest.New(t, "installed")
	root := t.TempDir()
	toolstest.Manifest(t, root)
	if installed, err := Install(root); err != nil || !installed {
		t.Fatalf("installed=%v err=%v", installed, err)
	}
	if line := Satisfy(root); !strings.Contains(line, "道具を入れた") {
		t.Errorf("入れたときの 1 行 = %q", line)
	}
}

func TestInstallSkipsWithoutManifest(t *testing.T) {
	f := toolstest.New(t, "")
	root := t.TempDir()
	// 根の直下でなければ見ない（下のフォルダの mise.toml・フォルダの mise.toml）
	os.MkdirAll(filepath.Join(root, "sub"), 0o755)
	toolstest.Manifest(t, filepath.Join(root, "sub"))
	os.Mkdir(filepath.Join(root, "mise.toml"), 0o755)
	for _, r := range []string{root, ""} {
		if installed, err := Install(r); err != nil || installed {
			t.Errorf("%q: installed=%v err=%v", r, installed, err)
		}
	}
	if got := f.Calls(); len(got) != 0 {
		t.Errorf("mise.toml が無いのに呼んだ: %q", got)
	}
	if env := EnvFor(root); env != nil {
		t.Errorf("EnvFor = %q", env)
	}
}

// mise.toml があるのに mise が PATH に無いときは、宣言を満たせない失敗として返す（起動の口は警告し、gate は判定しない）
func TestInstallFailsWithoutMise(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root := t.TempDir()
	toolstest.Manifest(t, root)
	if installed, err := Install(root); err == nil || installed || !strings.Contains(err.Error(), "mise が PATH に無い") {
		t.Fatalf("installed=%v err=%v", installed, err)
	}
	if line := Satisfy(root); !strings.Contains(line, "の道具を入れられない（起動は続ける）: mise が PATH に無い") {
		t.Errorf("警告の 1 行 = %q", line)
	}
}

func TestInstallFails(t *testing.T) {
	toolstest.New(t, "fail")
	root := t.TempDir()
	toolstest.Manifest(t, root)
	_, err := Install(root)
	if err == nil || !strings.Contains(err.Error(), "mise ERROR boom") {
		t.Fatalf("err = %v", err)
	}
	line := Satisfy(root)
	if !strings.Contains(line, "起動は続ける") || !strings.Contains(line, "cd "+root+" && mise install") {
		t.Errorf("警告 = %q", line)
	}
}

func TestInstallTimeoutLeavesMiseRunning(t *testing.T) {
	f := toolstest.New(t, "slow")
	toolstest.Short(t, &Limit, 200*time.Millisecond)
	root := t.TempDir()
	toolstest.Manifest(t, root)
	start := time.Now()
	_, err := Install(root)
	if err != ErrTimeout {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Errorf("上限で返らない: %v", d)
	}
	if f.Done() {
		t.Fatal("上限の前に偽の mise が終わっている（検査にならない）")
	}
	f.WaitDone(t)
}

func TestEnvFor(t *testing.T) {
	root := t.TempDir()
	toolstest.Manifest(t, root)
	if got := EnvFor(root); len(got) != 1 || got[0] != "MISE_SYSTEM_CONFIG_FILE="+filepath.Join(root, "mise.toml") {
		t.Errorf("EnvFor = %q", got)
	}
}

// 手放した mise install は、打った端末の印 HC_SCOPE を引き継がない（andon issue finish が端末の残したプロセスとして止めない）。
func TestInstallDropsTerminalScope(t *testing.T) {
	bin, envlog := t.TempDir(), filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte("#!/bin/sh\nenv >"+envlog+"\necho 'all tools are installed'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HC_SCOPE", "scope-of-terminal")
	t.Setenv("HC_TERMINAL_ID", "t9")
	root := t.TempDir()
	toolstest.Manifest(t, root)
	if _, err := Install(root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(envlog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "HC_SCOPE=") || !strings.Contains(string(b), "HC_TERMINAL_ID=t9") {
		t.Fatalf("mise install の環境:\n%s", b)
	}
}
