//go:build linux

package issue

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"andon/internal/spawn"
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
	server := startProc(t, root, []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=tw"}, "sleep", "300")
	stubborn := startProc(t, elsewhere, []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=tw"}, "sh", "-c", `trap "" TERM; exec sleep 301`)
	waitCmd(t, stubborn, "sleep 301")
	other := startProc(t, root, []string{"HC_SCOPE=" + scope + "-other"}, "sleep", "302")
	owner := startProc(t, root, []string{"HC_SCOPE="}, "sleep", "303")
	far := startProc(t, elsewhere, []string{"HC_SCOPE=" + scope + "-far"}, "sleep", "304")
	// 印は同じでも端末の番号が違う（控えたラベルを書き換えて、ほかの端末の印を名指した形）: 止めない
	forged := startProc(t, elsewhere, []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=tx"}, "sleep", "311")

	stopped, failed, left, _ := reapScopes([]termScope{{"t0", ""}, {"tw", scope}}, []string{root})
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
	if !alive(other) || !alive(owner) || !alive(far) || !alive(forged) {
		t.Fatal("ほかの端末かオーナーのプロセスを止めた")
	}
	if n := reapNote(stopped, failed, left, ""); !strings.Contains(n, "止めた: pid ") || !strings.Contains(n, "止めずに残した: pid ") || !strings.Contains(n, "sleep 302") {
		t.Fatalf("出力の文: %s", n)
	}
	// HC_SCOPE が読めない（端末が生きていなかった）ときは何も止めず、worktree で動くものの名前だけを返す
	stopped, _, left, _ = reapScopes([]termScope{{"tw", ""}}, []string{root})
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
	old, oldHook := reapWait, spawn.HoldHook
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait, spawn.HoldHook = old, oldHook })
	scope := testScope(t)
	root := t.TempDir()
	gone := startProc(t, root, []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=tw"}, "sleep", "305")
	stay := startProc(t, root, []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=tw"}, "sleep", "306")
	spawn.HoldHook = func(pid int) {
		if pid == gone.Process.Pid {
			gone.Process.Kill()
			for i := 0; i < 200 && alive(gone); i++ {
				time.Sleep(5 * time.Millisecond)
			}
		}
	}
	stopped, failed, _, _ := reapScopes([]termScope{{"tw", scope}}, nil)
	if slices.Contains(pids(stopped), gone.Process.Pid) || slices.Contains(pids(failed), gone.Process.Pid) {
		t.Fatalf("読んだあとに終わったプロセスを持った: %v %v", stopped, failed)
	}
	if !slices.Contains(pids(stopped), stay.Process.Pid) {
		t.Fatalf("端末のプロセスを止めていない: %v", stopped)
	}
}

// fakeHc は、置き場 d のファイルで答える偽の hc を PATH の先頭に置き、呼び出しの記録のパスを返す。ls は d/ls.json、
// get <a> は d/get-<a>.json（無ければ終了コード 3）、kill <a> は d/killfail-<a> があれば落ちる。label は d/labelfail-<a> があれば落ち、
// 無ければ d/label-<a> に書く。
func fakeHc(t *testing.T, d string) string {
	t.Helper()
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	hc := fmt.Sprintf(`#!/bin/sh
d=%q
printf '%%s\n' "$*" >>%q
case $1 in
  ls) cat "$d/ls.json" ;;
  get) cat "$d/get-$2.json" 2>/dev/null || exit 3 ;;
  label) [ ! -e "$d/labelfail-$2" ] || exit 1; printf '%%s\n' "$3" >>"$d/label-$2" ;;
  kill) [ ! -e "$d/killfail-$2" ] || exit 1 ;;
  rm) ;;
  *) exit 9 ;;
esac
`, d, log)
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte(hc), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// finish の端末の片付け: 生きている端末は、hc get の pid の環境から HC_SCOPE を読んでラベルに控え、hc kill のあと hc rm の前に、
// 端末が残したプロセスを止める。pid の環境の HC_TERMINAL_ID が端末と違えば HC_SCOPE を信じない。控えの無い終わった端末は何も止めない。
func TestRemoveTerminalsReapsDetachedProcesses(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	scope := testScope(t)
	root, d := t.TempDir(), t.TempDir()
	term := startProc(t, root, []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=t9"}, "sleep", "307")
	server := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=t9"}, "sleep", "308")
	// t8 の pid の環境は HC_TERMINAL_ID が違う（pid が別のプロセスに替わった形）。その HC_SCOPE のプロセスは止めない
	lie := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + scope + "-lie", "HC_TERMINAL_ID=t7"}, "sleep", "309")
	writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t9","state":"live"},{"address":"t8","state":"live"},{"address":"t6","state":"finished"}]}`)
	writeFile(t, filepath.Join(d, "get-t9.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, term.Process.Pid))
	writeFile(t, filepath.Join(d, "get-t8.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, lie.Process.Pid))
	writeFile(t, filepath.Join(d, "get-t6.json"), `{"state":"finished","pid":1,"labels":{}}`)
	log := fakeHc(t, d)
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
	want := "ls --all --json --label project=andon --label issue=A-0001\nget t9 --json\nget t8 --json\nget t6 --json\nlabel t9 scope=" + scope + "\nkill t9\nkill t8\nrm t9\nrm t8\nrm t6\n"
	if string(b) != want {
		t.Fatalf("hc の呼び出し:\n%s\nwant:\n%s", b, want)
	}
}

// 止めたあと消す前に落ちて打ち直したとき、終わった端末の印は前の finish が控えたラベルから読み、残ったプロセスを止める。
// hc kill が途中で落ちたら、止めた端末の印のプロセスだけを止めて誤りを返し、落ちた端末とその後ろの端末の program は止めない。
// 打ち直すと、落ちた端末の控えから読み直して止める。
func TestRemoveTerminalsAfterInterruptedFinish(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	s4, s3 := testScope(t)+"-t4", testScope(t)+"-t3"
	d := t.TempDir()
	prog4 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s4, "HC_TERMINAL_ID=t4"}, "sleep", "313")
	server4 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s4, "HC_TERMINAL_ID=t4"}, "sleep", "314")
	prog3 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s3, "HC_TERMINAL_ID=t3"}, "sleep", "315")
	server3 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s3, "HC_TERMINAL_ID=t3"}, "sleep", "316")
	writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t4","state":"live"},{"address":"t3","state":"live"}]}`)
	writeFile(t, filepath.Join(d, "get-t4.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, prog4.Process.Pid))
	writeFile(t, filepath.Join(d, "get-t3.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, prog3.Process.Pid))
	writeFile(t, filepath.Join(d, "killfail-t3"), "")
	fakeHc(t, d)
	note, err := removeTerminals("andon", "A-0001", nil)
	if err == nil || !strings.Contains(err.Error(), "hc kill t3 に失敗") {
		t.Fatalf("hc kill の失敗を返さない: %v", err)
	}
	if alive(prog4) || alive(server4) || !alive(prog3) || !alive(server3) {
		t.Fatalf("止めたものが違う: t4 %v/%v t3 %v/%v（%s）", alive(prog4), alive(server4), alive(prog3), alive(server3), note)
	}
	// 打ち直し: t3 は止まったあと（終わった端末）。印は前の回が控えたラベルから読む
	label, err := os.ReadFile(filepath.Join(d, "label-t3"))
	if err != nil || strings.TrimSpace(string(label)) != "scope="+s3 {
		t.Fatalf("t3 の印を控えていない: %q %v", label, err)
	}
	prog3.Process.Kill() // 端末を止めた形
	os.Remove(filepath.Join(d, "killfail-t3"))
	writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t3","state":"finished"}]}`)
	writeFile(t, filepath.Join(d, "get-t3.json"), fmt.Sprintf(`{"state":"finished","pid":%d,"labels":{"scope":%q}}`, prog3.Process.Pid, s3))
	if _, err := removeTerminals("andon", "A-0001", nil); err != nil {
		t.Fatal(err)
	}
	if alive(server3) {
		t.Fatal("打ち直しで、終わった端末の控えた印のプロセスを止めない")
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
		if err != nil || spawn.EnvOf(b)["HC_SCOPE"] != scope {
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
	loop := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=tw"}, "sh", "-c", `trap "" TERM; while :; do `+server+`; done`)
	// サーバーが TERM を既定に戻して sleep に替わるまで待つ（替わる前に止めると TERM を無視したまま KILL で止まり、起き直さない）
	ready := func() bool {
		for _, p := range scopeAlive(t, scope) {
			if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", p)); err == nil && cmdOf(b) == "sleep 310" {
				return true
			}
		}
		return false
	}
	for i := 0; i < 1000 && !ready(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !ready() {
		t.Fatalf("サーバーが sleep に替わらない（%v）", scopeAlive(t, scope))
	}
	stopped, failed, _, unread := reapScopes([]termScope{{"tw", scope}}, nil)
	if left := scopeAlive(t, scope); len(left) != 0 || unread != "" || len(failed) != 0 {
		t.Fatalf("同じ印のプロセスが残った: %v（止めた %v、止められなかった %v）", left, stopped, failed)
	}
	if !slices.Contains(pids(stopped), loop.Process.Pid) || len(stopped) < 3 {
		t.Fatalf("監督役と、起き直したサーバーを止めていない: %v", stopped)
	}
}

// /proc を一覧できないときは、何も無かったとは読まず unread を返し、出力にそう書く。
func TestReapScopesUnreadableProc(t *testing.T) {
	old := spawn.ProcDir
	spawn.ProcDir = filepath.Join(t.TempDir(), "none")
	t.Cleanup(func() { spawn.ProcDir = old })
	stopped, failed, left, unread := reapScopes([]termScope{{"tw", "x"}}, nil)
	if unread != "/proc を一覧できない" || len(stopped)+len(failed)+len(left) != 0 {
		t.Fatalf("unread=%q %v %v %v", unread, stopped, failed, left)
	}
	if n := reapNote(nil, nil, nil, unread); !strings.Contains(n, "端末が残したプロセスを確かめられなかった（/proc を一覧できない）") {
		t.Fatalf("出力の文: %s", n)
	}
}

// pidfd_open を使えない kernel（未対応・コンテナの制限で拒否）では、どの pid も持てずに黙って何も止めない。先に確かめ、
// 何も止めずに unread にわけを返す。
func TestReapScopesWithoutPidfd(t *testing.T) {
	old := spawn.PidfdOpen
	spawn.PidfdOpen = func(int, int) (int, error) { return -1, syscall.ENOSYS }
	t.Cleanup(func() { spawn.PidfdOpen = old })
	scope := testScope(t)
	p := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=tw"}, "sleep", "312")
	stopped, failed, _, unread := reapScopes([]termScope{{"tw", scope}}, nil)
	if !strings.HasPrefix(unread, "pidfd を開けない") || len(stopped)+len(failed) != 0 || !alive(p) {
		t.Fatalf("unread=%q %v %v", unread, stopped, failed)
	}
	if n := reapNote(nil, nil, nil, unread); !strings.Contains(n, "確かめられなかった（pidfd を開けない") {
		t.Fatalf("出力の文: %s", n)
	}
}

// 印をラベルに控えられなければ、どの端末も止めずに誤りを返す（止めたあと落ちると、打ち直しで印を読めないため）。
// 前の端末の控えが通っていても、後の端末の控えが落ちれば、前の端末も止めない。
func TestRemoveTerminalsRefusesWithoutLabel(t *testing.T) {
	s5, s6 := testScope(t)+"-t5", testScope(t)+"-t6"
	d := t.TempDir()
	prog5 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s5, "HC_TERMINAL_ID=t5"}, "sleep", "317")
	prog6 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s6, "HC_TERMINAL_ID=t6"}, "sleep", "318")
	server6 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s6, "HC_TERMINAL_ID=t6"}, "sleep", "319")
	writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t5","state":"live"},{"address":"t6","state":"live"}]}`)
	writeFile(t, filepath.Join(d, "get-t5.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, prog5.Process.Pid))
	writeFile(t, filepath.Join(d, "get-t6.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, prog6.Process.Pid))
	writeFile(t, filepath.Join(d, "labelfail-t6"), "")
	log := fakeHc(t, d)
	if _, err := removeTerminals("andon", "A-0001", nil); err == nil || !strings.Contains(err.Error(), "hc label t6 に失敗") {
		t.Fatalf("控えの失敗を返さない: %v", err)
	}
	b, _ := os.ReadFile(log)
	if strings.Contains(string(b), "kill ") || strings.Contains(string(b), "rm ") {
		t.Fatalf("控えられないのに端末を止めた:\n%s", b)
	}
	if !alive(prog5) || !alive(prog6) || !alive(server6) {
		t.Fatal("控えられないのにプロセスを止めた")
	}
}

// genHc は、起動し直しの検査の偽の hc: startHc に keep・kill・rm（打つだけ）を足す。
func genHc(t *testing.T, f *startFixture) {
	t.Helper()
	hc := strings.Replace(startHc, "case $1 in\n", "case $1 in\n  keep|kill|rm) ;;\n", 1)
	if err := os.WriteFile(filepath.Join(filepath.Dir(f.log), "bin", "hc"), []byte(hc), 0o755); err != nil {
		t.Fatal(err)
	}
}

// resumeFixture は、doing で端末 t50 を agent に持つ課題を、Claude のセッションの記録つきで用意する。起動し直すと t43 が起きる。
func resumeFixture(t *testing.T) *startFixture {
	t.Helper()
	f := newStart(t)
	sid := "11111111-2222-4333-8444-555555555555"
	cfg := filepath.Join(f.home, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	os.MkdirAll(filepath.Join(cfg, "projects", "x"), 0o755)
	os.WriteFile(filepath.Join(cfg, "projects", "x", sid+".jsonl"), nil, 0o644)
	genHc(t, f)
	t.Setenv("FAKE_TPL", `{"templates":[{"name":"claude"},{"name":"claude-resume","command":"claude --resume \"$s\""}]}`)
	t.Setenv("FAKE_RUN", `{"address":"t43","first_message":{"sent":true}}`)
	f.task = map[string]any{"id": "S-0007", "title": "Add the button", "status": "doing", "profile": "claude", "agent": "t50", "session": sid}
	os.WriteFile(filepath.Join(f.root, "show-S-0007.json"), []byte(js(map[string]any{"issue": f.task})), 0o644)
	return f
}

// removed は、端末 addr に hc rm を打ったか（旗の位置によらない）。
func removed(f *startFixture, addr string) bool {
	for _, c := range f.calls() {
		if w := strings.Fields(c); len(w) >= 2 && w[0] == "hc" && w[1] == "rm" && slices.Contains(w[2:], addr) {
			return true
		}
	}
	return false
}

func (f *startFixture) resume() (int, string, string) {
	f.t.Helper()
	var out, errb bytes.Buffer
	rc := Main([]string{"resume", "S-0007"}, strings.NewReader(""), &out, &errb)
	return rc, out.String(), errb.String()
}

// liveTerm は、端末 addr の hc get の返事を、pid の環境に印 scope と端末の番号 addr を持つプロセスで置く（端末の program の形）。
func liveTerm(t *testing.T, f *startFixture, addr, scope string, argv string) {
	t.Helper()
	prog := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + scope, "HC_TERMINAL_ID=" + addr}, "sleep", "320")
	writeFile(t, filepath.Join(f.root, "get-"+addr+".json"), fmt.Sprintf(`{"state":"live","pid":%d,"argv":%s,"foreground":{"argv":%s},"labels":{}}`, prog.Process.Pid, argv, argv))
}

// 依頼書の完了条件: andon issue resume で端末を替えても、前の端末を消さず、前の端末の印を控えに残す。起動した端末の印も
// ラベルに控える（次に替わったとき、finish が控えから読む）。
func TestResumeKeepsPreviousTerminalAndRecordsScope(t *testing.T) {
	t.Run("終わった前の端末は消さず、新しい端末の印を控える", func(t *testing.T) {
		f := resumeFixture(t)
		writeFile(t, filepath.Join(f.root, "get-t50.json"), `{"state":"finished","argv":["sh","-c","claude"],"labels":{"scope":"s50"}}`)
		s43 := testScope(t) + "-t43"
		liveTerm(t, f, "t43", s43, `["sh","-c","claude"]`)
		rc, out, errb := f.resume()
		if rc != 0 {
			t.Fatalf("rc=%d out=%q err=%q calls=%q", rc, out, errb, f.calls())
		}
		if removed(f, "t50") {
			t.Errorf("終わった前の端末を消した（finish が前の端末の印を読めない）: %q", f.calls())
		}
		if !f.has("hc label t43 scope=" + s43) {
			t.Errorf("起動した端末の印を控えない: %q", f.calls())
		}
		if strings.Contains(errb, "控えが無い") || strings.Contains(errb, "控えられない") {
			t.Errorf("控えがあるのに知らせた: %q", errb)
		}
	})
	t.Run("控えの無い終わった前の端末は、止められないと知らせる", func(t *testing.T) {
		f := resumeFixture(t)
		writeFile(t, filepath.Join(f.root, "get-t50.json"), `{"state":"finished","argv":["sh","-c","claude"],"labels":{}}`)
		rc, out, errb := f.resume()
		if rc != 0 {
			t.Fatalf("rc=%d out=%q err=%q", rc, out, errb)
		}
		if !strings.Contains(errb, "前の端末 t50 は印（HC_SCOPE）の控えが無い") {
			t.Errorf("控えが無いことを知らせない: %q", errb)
		}
		// 新しい端末の印を読めない（get t43 が not_found）: 起動は続け、控えられないと知らせる
		if !strings.Contains(errb, "端末の印を控えられない") || f.has("hc label t43") {
			t.Errorf("新しい端末の印を読めないのに控えたか、知らせない: %q %q", errb, f.calls())
		}
	})
	t.Run("素のシェルの前の端末は、印を控えてから止め、消さない", func(t *testing.T) {
		f := resumeFixture(t)
		s50 := testScope(t) + "-t50"
		liveTerm(t, f, "t50", s50, `["/bin/bash"]`)
		rc, out, errb := f.resume()
		if rc != 0 {
			t.Fatalf("rc=%d out=%q err=%q calls=%q", rc, out, errb, f.calls())
		}
		calls := f.calls()
		label, kill, run := slices.Index(calls, "hc label t50 scope="+s50), slices.Index(calls, "hc kill t50"), -1
		for i, c := range calls {
			if strings.HasPrefix(c, "hc run ") {
				run = i
			}
		}
		if label < 0 || kill < 0 || run < 0 || label >= kill || kill >= run || !f.has("hc keep t50 --off") {
			t.Errorf("印を控えて止めてから起動していない: %q", calls)
		}
		if removed(f, "t50") {
			t.Errorf("素のシェルの前の端末を消した: %q", calls)
		}
		if strings.Contains(errb, "控えが無い") {
			t.Errorf("控えたのに知らせた: %q", errb)
		}
	})
	t.Run("素のシェルの印を控えられなければ、止めずに起動しない", func(t *testing.T) {
		f := resumeFixture(t)
		liveTerm(t, f, "t50", testScope(t)+"-t50", `["/bin/bash"]`)
		t.Setenv("FAKE_LABEL_RC", "1")
		rc, _, errb := f.resume()
		if rc == 0 || !strings.Contains(errb, "端末の印を控えられないので、端末を止めない") {
			t.Fatalf("控えられないのに通った: rc=%d err=%q", rc, errb)
		}
		for _, c := range f.calls() {
			if strings.HasPrefix(c, "hc kill") || strings.HasPrefix(c, "hc run ") || strings.HasPrefix(c, "kanban set") {
				t.Errorf("控えられないのに止めたか起動したか kanban を変えた: %q", f.calls())
			}
		}
	})
}

// andon issue start も、起動した端末の印をラベルに控える。pid の環境の端末の番号が違えば控えない（読んだ印を信じない）。
func TestStartRecordsScope(t *testing.T) {
	f := newStart(t)
	genHc(t, f)
	s := testScope(t)
	liveTerm(t, f, "t42", s, `["sh","-c","claude"]`)
	if rc, out, errb := f.run(); rc != 0 {
		t.Fatalf("rc=%d out=%q err=%q calls=%q", rc, out, errb, f.calls())
	}
	if !f.has("hc label t42 scope=" + s) {
		t.Fatalf("起動した端末の印を控えない: %q", f.calls())
	}

	// 番号の合わない pid（端末 t42 の pid が、別の端末 t41 のプロセスに替わった形）
	if err := spawn.RecordScope("t41"); err == nil {
		t.Fatal("hc get の無い端末の印を控えた")
	}
	writeFile(t, filepath.Join(f.root, "get-t41.json"), readFileT(t, filepath.Join(f.root, "get-t42.json")))
	if err := spawn.RecordScope("t41"); err == nil || f.has("hc label t41") {
		t.Fatalf("pid の環境の端末の番号が違うのに控えた: %v %q", err, f.calls())
	}
}

func readFileT(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// 依頼書の完了条件: finish は、resume が替えた前の世代の端末（終わった端末。起動のときに控えた印を持つ）の印のプロセスも止め、
// 印が同じでも端末の番号が合わないプロセスは止めない。今の端末の印のプロセスも止める。
func TestRemoveTerminalsStopsPreviousGenerations(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	s50, s47, s43 := testScope(t)+"-t50", testScope(t)+"-t47", testScope(t)+"-t43"
	root, d := t.TempDir(), t.TempDir()
	server50 := startProc(t, root, []string{"HC_SCOPE=" + s50, "HC_TERMINAL_ID=t50"}, "sleep", "321")
	server47 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s47, "HC_TERMINAL_ID=t47"}, "sleep", "322")
	prog43 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s43, "HC_TERMINAL_ID=t43"}, "sleep", "323")
	// 前の世代の印を持つが、端末の番号が合わない（別の core の同じ印・控えを書き換えた形）: 止めず、worktree で動くので名前だけ出す
	forged := startProc(t, root, []string{"HC_SCOPE=" + s50, "HC_TERMINAL_ID=t99"}, "sleep", "324")
	// 番号は前の世代の端末と合うが、印が控えと違う（照らしを番号だけに緩めると止まる形）: 止めない
	otherScope := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s50 + "-other", "HC_TERMINAL_ID=t50"}, "sleep", "334")
	writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t50","state":"finished"},{"address":"t47","state":"finished"},{"address":"t43","state":"live"}]}`)
	writeFile(t, filepath.Join(d, "get-t50.json"), fmt.Sprintf(`{"state":"finished","pid":1,"labels":{"scope":%q}}`, s50))
	writeFile(t, filepath.Join(d, "get-t47.json"), fmt.Sprintf(`{"state":"finished","pid":1,"labels":{"scope":%q}}`, s47))
	writeFile(t, filepath.Join(d, "get-t43.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, prog43.Process.Pid))
	log := fakeHc(t, d)
	note, err := removeTerminals("andon", "A-0001", []string{root})
	if err != nil {
		t.Fatal(err)
	}
	if alive(server50) || alive(server47) || alive(prog43) {
		t.Fatalf("前の世代か今の端末のプロセスが生きている: t50 %v t47 %v t43 %v（%s）", alive(server50), alive(server47), alive(prog43), note)
	}
	if !alive(forged) || !alive(otherScope) {
		t.Fatalf("端末の番号か印が合わないプロセスを止めた: 番号違い %v 印違い %v", alive(forged), alive(otherScope))
	}
	if !strings.Contains(note, fmt.Sprintf("止めずに残した: pid %d（sleep 324）", forged.Process.Pid)) {
		t.Fatalf("出力の文: %s", note)
	}
	b, _ := os.ReadFile(log)
	for _, want := range []string{"rm t50", "rm t47", "rm t43"} {
		if !strings.Contains(string(b), want+"\n") {
			t.Fatalf("%s を打たない: %s", want, b)
		}
	}
}

// 反論の段: 起動のときに控えた印のある端末が、素のシェルに替わって印が変わっても（herdr-core の起き直しで端末が戻った形）、
// resume は起動のときの控えを上書きで捨てず、両方を控える。
func TestRetireShellKeepsLaunchScope(t *testing.T) {
	f := resumeFixture(t)
	orig, shell := testScope(t)+"-orig", testScope(t)+"-shell"
	prog := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + shell, "HC_TERMINAL_ID=t50"}, "sleep", "325")
	writeFile(t, filepath.Join(f.root, "get-t50.json"), fmt.Sprintf(`{"state":"live","pid":%d,"argv":["/bin/bash"],"foreground":{"argv":["/bin/bash"]},"labels":{"scope":%q}}`, prog.Process.Pid, orig))
	rc, out, errb := f.resume()
	if rc != 0 {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errb)
	}
	if !slices.Contains(f.calls(), "hc label t50 scope="+orig+" "+shell) {
		t.Fatalf("起動のときの控えと今の印の両方を控えない: %q", f.calls())
	}
}

// 反論の段: finish は、生きている端末の起動のときの控えも読む。pid の環境の印が控えと違えば両方のプロセスを止め、両方を控える。
// pid の環境が読めない生きている端末も、控えの印のプロセスを止める。
func TestRemoveTerminalsUsesLaunchScopeOfLiveTerminal(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	orig, shell, s8 := testScope(t)+"-orig", testScope(t)+"-shell", testScope(t)+"-t8"
	d := t.TempDir()
	prog9 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + shell, "HC_TERMINAL_ID=t9"}, "sleep", "326")
	server9 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + orig, "HC_TERMINAL_ID=t9"}, "sleep", "327")
	child9 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + shell, "HC_TERMINAL_ID=t9"}, "sleep", "328")
	server8 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s8, "HC_TERMINAL_ID=t8"}, "sleep", "329")
	writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t9","state":"live"},{"address":"t8","state":"live"}]}`)
	writeFile(t, filepath.Join(d, "get-t9.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{"scope":%q}}`, prog9.Process.Pid, orig))
	writeFile(t, filepath.Join(d, "get-t8.json"), fmt.Sprintf(`{"state":"live","pid":1,"labels":{"scope":%q}}`, s8))
	log := fakeHc(t, d)
	note, err := removeTerminals("andon", "A-0001", nil)
	if err != nil {
		t.Fatal(err)
	}
	if alive(prog9) || alive(server9) || alive(child9) || alive(server8) {
		t.Fatalf("止めないものがある: prog9 %v server9 %v child9 %v server8 %v（%s）", alive(prog9), alive(server9), alive(child9), alive(server8), note)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "label t9 scope="+orig+" "+shell+"\n") || strings.Contains(string(b), "label t8 ") {
		t.Fatalf("控え方が違う: %s", b)
	}
}

// 反論の段: finish は、課題の端末の印を読めない（hc get が落ちる・返事が壊れている）とき、黙って空と読まず、読めなかったと
// 出力に書く。片付けは続け、ほかの端末は今までどおり止めて消す。
// hc get が「無い」と答えた端末は、読むものが無いので先へ進む。
func TestRemoveTerminalsStopsWhenScopeUnreadable(t *testing.T) {
	for _, c := range []struct{ name, get string }{{"落ちる", ""}, {"壊れている", "{"}, {"空の答え", "-"}, {"state が無い", `{"labels":{}}`}} {
		t.Run(c.name, func(t *testing.T) {
			d := t.TempDir()
			s := testScope(t)
			server := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s, "HC_TERMINAL_ID=t50"}, "sleep", "330")
			s43 := s + "-t43"
			prog43 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s43, "HC_TERMINAL_ID=t43"}, "sleep", "335")
			writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t50","state":"finished"},{"address":"t43","state":"live"}]}`)
			writeFile(t, filepath.Join(d, "get-t43.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, prog43.Process.Pid))
			switch c.get {
			case "":
			case "-":
				writeFile(t, filepath.Join(d, "get-t50.json"), "")
			default:
				writeFile(t, filepath.Join(d, "get-t50.json"), c.get)
			}
			log := fakeHc(t, d)
			note, err := removeTerminals("andon", "A-0001", nil)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(log)
			if !strings.Contains(string(b), "rm t43\n") || !alive(server) || alive(prog43) {
				t.Fatalf("読めない端末の印で止めたか、ほかの端末を片付けない: %s", b)
			}
			if !strings.Contains(note, "端末の印を読めなかった（hc get t50") {
				t.Fatalf("読めなかったと書かない: %s", note)
			}
		})
	}
	t.Run("無い", func(t *testing.T) {
		d := t.TempDir()
		writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t50","state":"finished"}]}`)
		fakeHc(t, d)
		bin := filepath.Join(t.TempDir(), "hc")
		// get が not_found を答える hc（ほかは偽の hc に回す）
		real, _ := exec.LookPath("hc")
		writeFile(t, bin, "#!/bin/sh\nif [ \"$1\" = get ]; then echo '{\"error\":{\"kind\":\"not_found\"}}' >&2; exit 3; fi\nexec "+real+" \"$@\"\n")
		os.Chmod(bin, 0o755)
		t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
		if _, err := removeTerminals("andon", "A-0001", nil); err != nil {
			t.Fatalf("無い端末で止まった: %v", err)
		}
	})
}

// 反論の段: 2つの端末の控えが同じ印になっても（控えを書き換えた形）、どちらの端末の番号のプロセスも止める。
func TestReapScopesSameScopeTwoTerminals(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	s := testScope(t)
	a := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s, "HC_TERMINAL_ID=t43"}, "sleep", "331")
	b := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s, "HC_TERMINAL_ID=t50"}, "sleep", "332")
	c := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s, "HC_TERMINAL_ID=t99"}, "sleep", "333")
	reapScopes([]termScope{{"t43", s}, {"t50", s}}, nil)
	if alive(a) || alive(b) || !alive(c) {
		t.Fatalf("止めたものが違う: t43 %v t50 %v t99 %v", alive(a), alive(b), alive(c))
	}
}

// 反論の段: kanban の agent の端末が hc に無い（前のバージョンの resume かオーナーが消した）ときも、その端末が残したプロセスは
// finish で止めないと知らせる。
func TestResumeWarnsWhenPreviousTerminalGone(t *testing.T) {
	f := resumeFixture(t)
	rc, out, errb := f.resume()
	if rc != 0 {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errb)
	}
	if !strings.Contains(errb, "前の端末 t50 は") {
		t.Fatalf("前の端末が無いことを知らせない: %q", errb)
	}
}

// 直した疑いの変種: 控えに今の印が既にあれば控え直さず、控えに印が2つあっても全部を止め、今の印を足して控え直す。
func TestRemoveTerminalsLabelVariants(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	a, b, c := testScope(t)+"-a", testScope(t)+"-b", testScope(t)+"-c"
	d := t.TempDir()
	prog9 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + a, "HC_TERMINAL_ID=t9"}, "sleep", "336")
	prog8 := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + c, "HC_TERMINAL_ID=t8"}, "sleep", "337")
	sa := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + a, "HC_TERMINAL_ID=t8"}, "sleep", "338")
	sb := startProc(t, t.TempDir(), []string{"HC_SCOPE=" + b, "HC_TERMINAL_ID=t8"}, "sleep", "339")
	writeFile(t, filepath.Join(d, "ls.json"), `{"terminals":[{"address":"t9","state":"live"},{"address":"t8","state":"live"}]}`)
	writeFile(t, filepath.Join(d, "get-t9.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{"scope":%q}}`, prog9.Process.Pid, a))
	writeFile(t, filepath.Join(d, "get-t8.json"), fmt.Sprintf(`{"state":"live","pid":%d,"labels":{"scope":%q}}`, prog8.Process.Pid, a+" "+b))
	log := fakeHc(t, d)
	if _, err := removeTerminals("andon", "A-0001", nil); err != nil {
		t.Fatal(err)
	}
	if alive(prog9) || alive(prog8) || alive(sa) || alive(sb) {
		t.Fatalf("止めないものがある: %v %v %v %v", alive(prog9), alive(prog8), alive(sa), alive(sb))
	}
	lb, _ := os.ReadFile(log)
	if strings.Contains(string(lb), "label t9 ") || !strings.Contains(string(lb), "label t8 scope="+a+" "+b+" "+c+"\n") {
		t.Fatalf("控え直し方が違う: %s", lb)
	}
}

// 直した疑いの変種: 3つの端末が同じ印を控えても、どの端末の番号のプロセスも止める。
func TestReapScopesSameScopeThreeTerminals(t *testing.T) {
	old := reapWait
	reapWait = 500 * time.Millisecond
	t.Cleanup(func() { reapWait = old })
	s := testScope(t)
	var ps []*exec.Cmd
	for i, a := range []string{"t41", "t42", "t43"} {
		ps = append(ps, startProc(t, t.TempDir(), []string{"HC_SCOPE=" + s, "HC_TERMINAL_ID=" + a}, "sleep", fmt.Sprint(340+i)))
	}
	reapScopes([]termScope{{"t41", s}, {"t42", s}, {"t43", s}}, nil)
	for i, p := range ps {
		if alive(p) {
			t.Fatalf("t4%d のプロセスを止めない", i+1)
		}
	}
}

// レビューの指摘: 素のシェルの前の端末で、控えも無く pid の環境から印も読めないときは、端末を止めず、起動もせず、kanban も
// 変えない（止めると、前の世代の端末が残したプロセスを finish で止める口が無くなる）。変種ごとに印の読めない形を置く。
func TestResumeRefusesBareShellWithoutScope(t *testing.T) {
	for _, c := range []struct {
		name string
		env  []string
		pid1 bool
	}{
		{name: "環境に印が無い", env: []string{"HC_SCOPE=", "HC_TERMINAL_ID=t50"}},
		{name: "番号が違う", env: []string{"HC_SCOPE=andon-test-bare-x", "HC_TERMINAL_ID=t51"}},
		{name: "pid が1", pid1: true},
		{name: "印に空白", env: []string{"HC_SCOPE=andon-test-bare x", "HC_TERMINAL_ID=t50"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := resumeFixture(t)
			pid := 1
			if !c.pid1 {
				pid = startProc(t, t.TempDir(), c.env, "sleep", "345").Process.Pid
			}
			writeFile(t, filepath.Join(f.root, "get-t50.json"), fmt.Sprintf(`{"state":"live","pid":%d,"argv":["/bin/bash"],"foreground":{"argv":["/bin/bash"]},"labels":{}}`, pid))
			rc, _, errb := f.resume()
			if rc == 0 || !strings.Contains(errb, "t50") {
				t.Fatalf("印を読めないのに起動した: rc=%d err=%q calls=%q", rc, errb, f.calls())
			}
			for _, call := range f.calls() {
				if strings.HasPrefix(call, "hc keep") || strings.HasPrefix(call, "hc kill") || strings.HasPrefix(call, "hc run ") || strings.HasPrefix(call, "kanban set") {
					t.Fatalf("印を読めないのに止めたか起動したか kanban を変えた: %q", f.calls())
				}
			}
		})
	}
}
