//go:build linux

package issue

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startProc は、環境に env を足し、cwd で、自分のセッションに切り離して argv を起動する（担当の Bash が裏で起動した開発サーバーの形）。
// 検査の終わりに止める。
func startProc(t *testing.T, cwd string, env []string, argv ...string) *exec.Cmd {
	t.Helper()
	c := exec.Command(argv[0], argv[1:]...)
	c.Dir = cwd
	c.Env = append(os.Environ(), env...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	t.Cleanup(func() {
		c.Process.Kill()
		<-done
	})
	return c
}

// waitCmd は、pid の cmdline が prefix で始まるまで待つ（sh が trap を置いてから exec するのを待つ）。
func waitCmd(t *testing.T, c *exec.Cmd, prefix string) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", c.Process.Pid)); err == nil && strings.HasPrefix(cmdOf(b), prefix) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("pid %d が %s にならない", c.Process.Pid, prefix)
}

func alive(c *exec.Cmd) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", c.Process.Pid))
	if err != nil {
		return false
	}
	i := strings.LastIndexByte(string(b), ')')
	return i >= 0 && !strings.HasPrefix(strings.TrimSpace(string(b[i+1:])), "Z")
}

func pids(ps []proc) []int {
	var out []int
	for _, p := range ps {
		out = append(out, p.pid)
	}
	return out
}

func testScope(t *testing.T) string {
	return fmt.Sprintf("andon-test-%d-%s", os.Getpid(), strings.ReplaceAll(t.Name(), "/", "-"))
}

// 依頼書の完了条件: 課題の端末の HC_SCOPE を持つプロセスは止め（TERM を無視するものは KILL で）、ほかの端末のプロセスと
// オーナーのプロセス（HC_SCOPE が違うか無い）は、worktree を cwd にしていても止めない。worktree で動くものは名前だけ返す。
func TestReapScopesStopsOnlyTheTerminalsProcesses(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	scope := testScope(t)
	root, elsewhere := t.TempDir(), t.TempDir()
	server := startProc(t, root, []string{"HC_SCOPE=" + scope}, "sleep", "300")
	stubborn := startProc(t, elsewhere, []string{"HC_SCOPE=" + scope}, "sh", "-c", `trap "" TERM; exec sleep 301`)
	waitCmd(t, stubborn, "sleep 301")
	other := startProc(t, root, []string{"HC_SCOPE=" + scope + "-other"}, "sleep", "302")
	owner := startProc(t, root, []string{"HC_SCOPE="}, "sleep", "303")
	far := startProc(t, elsewhere, []string{"HC_SCOPE=" + scope + "-far"}, "sleep", "304")

	stopped, failed, left, _ := reapScopes([]string{"", scope}, []string{root})
	if got, want := pids(stopped), []int{server.Process.Pid, stubborn.Process.Pid}; !sameSet(got, want) {
		t.Fatalf("止めたプロセス %v、want %v", got, want)
	}
	if len(failed) != 0 {
		t.Fatalf("止められなかったプロセスがある: %v", failed)
	}
	if got, want := pids(left), []int{other.Process.Pid, owner.Process.Pid}; !sameSet(got, want) {
		t.Fatalf("残したプロセス %v、want %v", got, want)
	}
	if alive(server) || alive(stubborn) {
		t.Fatal("端末のプロセスが生きている")
	}
	if !alive(other) || !alive(owner) || !alive(far) {
		t.Fatal("ほかの端末かオーナーのプロセスを止めた")
	}
	if n := reapNote(stopped, failed, left, false); !strings.Contains(n, "止めた: pid ") || !strings.Contains(n, "止めずに残した: pid ") || !strings.Contains(n, "sleep 302") {
		t.Fatalf("出力の文: %s", n)
	}
	// HC_SCOPE が読めない（端末が生きていなかった）ときは何も止めず、worktree で動くものの名前だけを返す
	stopped, _, left, _ = reapScopes([]string{""}, []string{root})
	if len(stopped) != 0 || !sameSet(pids(left), []int{other.Process.Pid, owner.Process.Pid}) {
		t.Fatalf("HC_SCOPE が無いのに止めたか、残したものが違う: %v %v", stopped, left)
	}
	if !alive(other) || !alive(owner) {
		t.Fatal("HC_SCOPE が無いのに止めた")
	}
}

// 確かめてから使う間の差し替え: /proc を読んでから生きているかを照らすまでにプロセスが終わり pid が空くと、読んだ中身は
// 照らしたプロセスのものと言えない。そのプロセスは持たず、止めたとも止められなかったとも数えない。
func TestReapScopesDropsProcessThatEndsAfterRead(t *testing.T) {
	old, oldHook := reapWait, holdHook
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait, holdHook = old, oldHook })
	scope := testScope(t)
	root := t.TempDir()
	gone := startProc(t, root, []string{"HC_SCOPE=" + scope}, "sleep", "305")
	stay := startProc(t, root, []string{"HC_SCOPE=" + scope}, "sleep", "306")
	holdHook = func(pid int) {
		if pid == gone.Process.Pid {
			gone.Process.Kill()
			for i := 0; i < 200 && alive(gone); i++ {
				time.Sleep(5 * time.Millisecond)
			}
		}
	}
	stopped, failed, _, _ := reapScopes([]string{scope}, nil)
	if slices.Contains(pids(stopped), gone.Process.Pid) || slices.Contains(pids(failed), gone.Process.Pid) {
		t.Fatalf("読んだあとに終わったプロセスを持った: %v %v", stopped, failed)
	}
	if !slices.Contains(pids(stopped), stay.Process.Pid) {
		t.Fatalf("端末のプロセスを止めていない: %v", stopped)
	}
}

// finish の端末の片付け: 生きている端末は、hc get の pid の環境から HC_SCOPE を読み、hc kill のあと hc rm の前に、
// 端末が残したプロセスを止める。pid の環境の HC_TERMINAL_ID が端末と違えば HC_SCOPE を信じない。
func TestRemoveTerminalsReapsDetachedProcesses(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	scope := testScope(t)
	root := t.TempDir()
	term := startProc(t, root, []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=t9"}, "sleep", "307")
	server := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=t9"}, "sleep", "308")
	// t8 の pid の環境は HC_TERMINAL_ID が違う（pid が別のプロセスに替わった形）。その HC_SCOPE のプロセスは止めない
	lie := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + scope + "-lie", "HC_TERMINAL_ID=t7"}, "sleep", "309")
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	hc := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >>%q
case $1 in
  ls) echo '{"terminals":[{"address":"t9","state":"live"},{"address":"t8","state":"live"},{"address":"t6","state":"finished"}]}' ;;
  get) case $2 in t9) echo '{"state":"live","pid":%d}' ;; t8) echo '{"state":"live","pid":%d}' ;; *) exit 3 ;; esac ;;
  kill|rm) ;;
  *) exit 9 ;;
esac
`, log, term.Process.Pid, lie.Process.Pid)
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte(hc), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	note, err := removeTerminals("andon", "A-0001", []string{root})
	if err != nil {
		t.Fatal(err)
	}
	if alive(term) || alive(server) || !alive(lie) {
		t.Fatalf("止めたものが違う: term %v server %v lie %v", alive(term), alive(server), alive(lie))
	}
	if !strings.Contains(note, fmt.Sprintf("pid %d（sleep 308）", server.Process.Pid)) {
		t.Fatalf("出力の文: %s", note)
	}
	b, _ := os.ReadFile(log)
	want := "ls --all --json --label project=andon --label issue=A-0001\nget t9 --json\nkill t9\nget t8 --json\nkill t8\nrm t9\nrm t8\nrm t6\n"
	if string(b) != want {
		t.Fatalf("hc の呼び出し:\n%s\nwant:\n%s", b, want)
	}
}

func sameSet(a, b []int) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// scopeAlive は、HC_SCOPE が scope の生きているプロセスの pid を返す。
func scopeAlive(t *testing.T, scope string) []int {
	t.Helper()
	ents, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, e := range ents {
		var pid int
		if _, err := fmt.Sscan(e.Name(), &pid); err != nil {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
		if err != nil || envOf(b)["HC_SCOPE"] != scope {
			continue
		}
		if st, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil {
			i := strings.LastIndexByte(string(st), ')')
			if i >= 0 && !strings.HasPrefix(strings.TrimSpace(string(st[i+1:])), "Z") {
				out = append(out, pid)
			}
		}
	}
	return out
}

// 再起動の輪（TERM を無視する監督役が、止まったサーバーを起動し直す形）: TERM でサーバーが止まり、KILL を待つ間に監督役が
// 新しいサーバーを起動しても、読み直して止める。同じ印のプロセスは1つも残らない。
func TestReapScopesStopsRespawnedProcess(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 が無い")
	}
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	scope := testScope(t)
	// サーバーは TERM を既定に戻してから sleep になる（監督役が無視する TERM を引き継がない）
	server := `python3 -c 'import signal,os; signal.signal(signal.SIGTERM, signal.SIG_DFL); os.execvp("sleep", ["sleep", "310"])'`
	loop := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + scope}, "sh", "-c", `trap "" TERM; while :; do `+server+`; done`)
	for i := 0; i < 400 && len(scopeAlive(t, scope)) < 2; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if n := len(scopeAlive(t, scope)); n < 2 {
		t.Fatalf("監督役とサーバーが起きない（%d 個）", n)
	}
	stopped, failed, _, unread := reapScopes([]string{scope}, nil)
	if left := scopeAlive(t, scope); len(left) != 0 || unread || len(failed) != 0 {
		t.Fatalf("同じ印のプロセスが残った: %v（止めた %v、止められなかった %v）", left, stopped, failed)
	}
	if !slices.Contains(pids(stopped), loop.Process.Pid) || len(stopped) < 3 {
		t.Fatalf("監督役と、起き直したサーバーを止めていない: %v", stopped)
	}
}

// /proc を一覧できないときは、何も無かったとは読まず unread を返し、出力にそう書く。
func TestReapScopesUnreadableProc(t *testing.T) {
	old := procDir
	procDir = filepath.Join(t.TempDir(), "none")
	t.Cleanup(func() { procDir = old })
	stopped, failed, left, unread := reapScopes([]string{"x"}, nil)
	if !unread || len(stopped)+len(failed)+len(left) != 0 {
		t.Fatalf("unread=%v %v %v %v", unread, stopped, failed, left)
	}
	if n := reapNote(nil, nil, nil, true); !strings.Contains(n, "/proc）を読めず") {
		t.Fatalf("出力の文: %s", n)
	}
}
