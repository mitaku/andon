package issue

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/ledger"
)

const finishLockKanban = `#!/bin/sh
printf 'kanban %s\n' "$*" >>"$LOG"
case $1 in
  list) echo '[{"id":"T-0001","status":"review","title":"t"}]' ;;
  questions) echo '[]' ;;
  done) echo "$2 done" ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

const finishLockHc = `#!/bin/sh
printf 'hc %s\n' "$*" >>"$LOG"
case $1 in
  ls) echo '{"terminals":[]}' ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

// 別プロセスの andon issue finish は、課題の鍵（lockIssues）を取ってから片付ける。偽の andon も同じ鍵を待ってから記録する。
const finishLockAndon = `#!/bin/sh
flock "$ISSUE_LOCK" true
printf 'andon %s\n' "$*" >>"$LOG"
`

// merge は課題の鍵を持ったまま、マージした課題を片付ける。片付けを別プロセスの andon issue finish にすると、その finish が
// 同じ鍵を待って止まる。鍵を持った状態で、片付けが時間内に done まで進み、andon を打たないことを見る。
func TestFinishHoldingIssueLockDoesNotWaitForItself(t *testing.T) {
	for _, c := range []string{"git", "sh", "flock"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s が無い", c)
		}
	}
	tmp := t.TempDir()
	bin, log := filepath.Join(tmp, "bin"), filepath.Join(tmp, "log")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"kanban": finishLockKanban, "hc": finishLockHc, "andon": finishLockAndon} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("ANDON_WORKSPACE", tmp)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("LOG", log)
	t.Setenv("ISSUE_LOCK", issueLockPath("x"))

	unlock, err := lockIssues("x")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	other := exec.Command("andon", "issue", "finish", "T-0001")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- other.Wait() }()
	select {
	case err := <-waited:
		t.Fatalf("課題の鍵を持つ間に、別プロセスの finish（偽の andon）が鍵を待たずに終わった（err=%v）。この検査は何も見ていない", err)
	case <-time.After(300 * time.Millisecond):
	}
	other.Process.Kill() //nolint:errcheck // 止まっていることを確かめたので片付けるだけ
	<-waited
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	c := &ctx{l: &ledger.Ledger{Root: tmp, Slug: "x", Dir: filepath.Join(tmp, "kanban")}, id: "T-0001",
		issue: ledger.Issue{"id": "T-0001", "status": "review", "title": "t"}}
	var out bytes.Buffer
	done := make(chan string, 1)
	go func() { done <- c.finishHoldingIssueLock(&out) }()
	select {
	case why := <-done:
		if why != "" {
			t.Fatalf("片付けに失敗した: %s（出力 %q）", why, out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("課題の鍵を持ったまま片付けると止まった。片付けを別プロセスにすると、同じ鍵を待って止まる")
	}
	got := read(t, log)
	if !strings.Contains(got, "kanban done T-0001\n") {
		t.Errorf("kanban を done にしていない: %q", got)
	}
	if strings.Contains(got, "andon ") {
		t.Errorf("片付けに andon を打った（別プロセスの finish は課題の鍵を待って止まる）: %q", got)
	}
}
