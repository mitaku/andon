package boot

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"andon/internal/dispatcher"
)

func TestStartSSHDNoKeysAndUnreadableKeys(t *testing.T) {
	f := newFixture(t)
	if err := startSSHD(f.env()); err != nil {
		t.Fatal(err)
	}
	if got := f.log.String(); !strings.Contains(got, "ssh は無効（使うなら .ssh/authorized_keys に公開鍵を置いて再起動）") {
		t.Errorf("鍵が無いとき: %q", got)
	}

	if os.Getuid() == 0 {
		t.Skip("root は mode 000 のファイルも読める")
	}
	keys := filepath.Join(f.ws, ".ssh", "authorized_keys")
	put(t, keys, "ssh-ed25519 AAAA example\n")
	if err := os.Chmod(keys, 0); err != nil {
		t.Fatal(err)
	}
	f.log.Reset()
	if err := startSSHD(f.env()); err != nil {
		t.Fatal(err)
	}
	got := f.log.String()
	if !strings.Contains(got, "ssh は無効（.ssh/authorized_keys があるが読めない: ") || !strings.Contains(got, keys) ||
		!strings.Contains(got, "permission denied") || strings.Contains(got, "公開鍵を置いて再起動") {
		t.Errorf("読めないとき: %q", got)
	}
}

func fakeGH(t *testing.T, f *fixture, statusRC int) (e Env, calls string) {
	t.Helper()
	calls = filepath.Join(f.root, "gh-calls")
	gh := filepath.Join(f.root, "gh")
	put(t, gh, "#!/bin/sh\necho \"$*\" >> "+calls+"\n[ \"$*\" = \"auth status\" ] && exit "+strconv.Itoa(statusRC)+"\nexit 0\n")
	if err := os.Chmod(gh, 0o755); err != nil {
		t.Fatal(err)
	}
	e = f.env()
	e.LookPath = func(n string) (string, error) {
		if n == "gh" {
			return gh, nil
		}
		return "", errors.New("無い")
	}
	return e, calls
}

func TestSetupGitCredentialsLoggedIn(t *testing.T) {
	f := newFixture(t)
	e, calls := fakeGH(t, f, 0)
	for range 2 {
		if err := setupGitCredentials(e); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(calls)
	if want := "auth status\nauth setup-git\nauth status\nauth setup-git\n"; string(b) != want {
		t.Errorf("gh の呼び出し: %q", b)
	}
}

func TestSetupGitCredentialsNotLoggedIn(t *testing.T) {
	f := newFixture(t)
	e, calls := fakeGH(t, f, 1)
	if err := setupGitCredentials(e); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(calls)
	if string(b) != "auth status\n" {
		t.Errorf("未ログインで setup-git を打った: %q", b)
	}
	if !strings.Contains(f.log.String(), "gh はログインしていない") {
		t.Errorf("ログ: %q", f.log.String())
	}
}

func TestSetupGitCredentialsNoGH(t *testing.T) {
	f := newFixture(t)
	if err := setupGitCredentials(f.env()); err != nil || f.log.Len() != 0 {
		t.Errorf("gh が無いときは何もしない: %v %q", err, f.log.String())
	}
}

func TestStartDispatcherReportsLockError(t *testing.T) {
	f := newFixture(t)
	notDir := filepath.Join(f.root, "state-is-a-file")
	put(t, notDir, "")
	t.Setenv("XDG_STATE_HOME", notDir)
	e := f.env()
	e.LookPath = func(tool string) (string, error) {
		if tool == "hc" {
			return filepath.Join(f.root, "no-hc"), nil
		}
		return "", os.ErrNotExist
	}
	Start(e)
	got := f.log.String()
	if !strings.Contains(got, "dispatcher の準備に失敗") || strings.Contains(got, "すでに動いている") {
		t.Errorf("起動できなかったことが見えない: %q", got)
	}
}

const dispatcherHc = `#!/usr/bin/env bash
d=$FAKE_HC
case $1 in
  get) n=$(( $(cat "$d/gets" 2>/dev/null || echo 0) + 1 )); echo $n > "$d/gets"
       [ ! -e "$d/term.$n" ] || mv "$d/term.$n" "$d/term"
       [ -e "$d/term" ] || { echo '{"error":{"kind":"not_found"}}' >&2; exit 3; }; cat "$d/term" ;;
  keep|kill|run) echo "$*" >>"$d/log" ;;
  rm) echo "$*" >>"$d/log"; rm -f "$d/term" ;;
  *) exit 9 ;;
esac
`

func dispatcherFixture(t *testing.T) (*fixture, Env, string) {
	t.Helper()
	f := newFixture(t)
	d := filepath.Join(f.root, "hc")
	mustMkdir(t, filepath.Join(d, "bin"))
	hc := filepath.Join(d, "bin", "hc")
	put(t, hc, dispatcherHc)
	if err := os.Chmod(hc, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(d, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_HC", d)
	t.Setenv("XDG_STATE_HOME", filepath.Join(f.root, "state"))
	e := f.env()
	e.LookPath = func(n string) (string, error) {
		if n == "hc" {
			return hc, nil
		}
		return "", errors.New("無い")
	}
	return f, e, d
}

func term(fg string) string {
	return `{"address":"t1","state":"live","argv":["/bin/bash"],"foreground":` + fg + `}`
}

func TestStartDispatcherRestoredShell(t *testing.T) {
	f, e, d := dispatcherFixture(t)
	old := dispatcherWait
	dispatcherWait = 2 * time.Second
	t.Cleanup(func() { dispatcherWait = old })
	put(t, filepath.Join(d, "term"), term("null"))
	put(t, filepath.Join(d, "term.2"), term(`{"name":"bash","argv":["/bin/bash"]}`))
	if err := startDispatcher(e); err != nil {
		t.Fatal(err)
	}
	got := f.log.String()
	log, _ := os.ReadFile(filepath.Join(d, "log"))
	if strings.Contains(got, "すでに動いている") || !strings.Contains(got, "起動し直した") || !strings.Contains(string(log), "run ") {
		t.Errorf("log=%q hc=%q", got, log)
	}
}

func TestStartDispatcherUnsure(t *testing.T) {
	f, e, d := dispatcherFixture(t)
	old := dispatcherWait
	dispatcherWait = 100 * time.Millisecond
	t.Cleanup(func() { dispatcherWait = old })
	put(t, filepath.Join(d, "term"), term("null"))
	if err := startDispatcher(e); err != nil {
		t.Fatal(err)
	}
	got := f.log.String()
	if strings.Contains(got, "すでに動いている") || !strings.Contains(got, "確かめられなかった") || strings.Contains(got, "準備に失敗") {
		t.Errorf("log=%q", got)
	}
	if _, err := os.Stat(filepath.Join(d, "log")); err == nil {
		t.Error("確かめられないのに hc を打った")
	}
}

// boot は、前に出ているものが andon dispatcher run でも、名前を変える前の andon dispatcher でも、dispatcher が動いていると読む
// （ADR-0053 受け入れ条件 A13）。どちらでも端末を片付けず、起動もしない。
func TestStartDispatcherRunning(t *testing.T) {
	for _, argv := range []string{`"/opt/andon/bin/andon","dispatcher","run"`, `"/opt/andon/bin/andon","dispatcher"`} {
		f, e, d := dispatcherFixture(t)
		space, tab := dispatcher.Place(e.Workspace)
		put(t, filepath.Join(d, "term"), `{"address":"t1","state":"live","labels":{"herdr.space":"`+space+`","herdr.tab":"`+tab+`"},"foreground":{"name":"andon","argv":[`+argv+`]}}`)
		if err := startDispatcher(e); err != nil {
			t.Fatal(err)
		}
		if got := f.log.String(); !strings.Contains(got, "dispatcher はすでに動いている") {
			t.Errorf("[%s] log=%q", argv, got)
		}
		if _, err := os.Stat(filepath.Join(d, "log")); err == nil {
			t.Errorf("[%s] 動いている dispatcher に hc を打った", argv)
		}
	}
}

func TestStartDispatcherBusy(t *testing.T) {
	f, e, d := dispatcherFixture(t)
	put(t, filepath.Join(d, "term"), term("null"))
	lock := filepath.Join(filepath.Dir(dispatcher.StatePath("x")), ".terminal.lock")
	mustMkdir(t, filepath.Dir(lock))
	fh, err := os.OpenFile(lock, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	if err := syscall.Flock(int(fh.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := startDispatcher(e); err != nil {
		t.Fatal(err)
	}
	if got := f.log.String(); strings.Contains(got, "すでに動いている") || !strings.Contains(got, "ほかが確かめている") {
		t.Errorf("log=%q", got)
	}
}

const staleHc = `#!/usr/bin/env bash
d=$FAKE_HC
case $1 in
  get) [ -e "$d/$2.json" ] || { echo '{"error":{"kind":"not_found"}}' >&2; exit 3; }; cat "$d/$2.json" ;;
  keep|kill|rm) [ ! -e "$d/fail-$1" ] || { echo "$1 failed" >&2; exit 1; }; echo "$*" >>"$d/log" ;;
  run) echo "$*" >>"$d/log" ;;
  *) exit 9 ;;
esac
`

func TestDropStaleRoles(t *testing.T) {
	old := func(fg string) string {
		return `{"address":"t1","name":"courier","state":"live","argv":["/bin/bash"],"labels":{"role":"courier"},"foreground":` + fg + `}`
	}
	for _, c := range []struct {
		name, term string
		dropped    bool
		log        string
	}{
		{"前の係が動いている", old(`{"name":"andon","argv":["/opt/andon/bin/andon","courier"]}`), true, "前のバージョンの係の端末 t1（courier）を片付けた"},
		{"作り直しで戻ったシェル", old(`{"name":"bash","argv":["/bin/bash"]}`), true, "片付けた"},
		{"名前が courier でもラベルが違う", `{"address":"t1","name":"courier","state":"live","labels":{"role":"worker"},"foreground":{"name":"bash","argv":["/bin/bash"]}}`, false, ""},
		{"終わった端末", `{"address":"t1","name":"courier","state":"finished","labels":{"role":"courier"}}`, false, ""},
		{"端末が無い", "", false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, e, d := dispatcherFixture(t)
			put(t, filepath.Join(d, "bin", "hc"), staleHc)
			if c.term != "" {
				put(t, filepath.Join(d, "courier.json"), c.term)
			}
			if err := dropStaleRoles(e); err != nil {
				t.Fatal(err)
			}
			log, _ := os.ReadFile(filepath.Join(d, "log"))
			if want := map[bool]string{true: "keep t1 --off\nkill t1\nrm t1\n", false: ""}[c.dropped]; string(log) != want {
				t.Errorf("hc=%q want %q", log, want)
			}
			if got := f.log.String(); (c.log == "") != (got == "") || !strings.Contains(got, c.log) {
				t.Errorf("log=%q want %q", got, c.log)
			}
		})
	}
}

func TestStartSkipsDispatcherWhileOldRemains(t *testing.T) {
	oldWait, oldPoll := dispatcherWait, stalePoll
	dispatcherWait, stalePoll = 100*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { dispatcherWait, stalePoll = oldWait, oldPoll })
	old := func(fg string) string {
		return `{"address":"t1","name":"courier","state":"live","argv":["/bin/bash"],"labels":{"role":"courier"},"foreground":` + fg + `}`
	}
	running := old(`{"name":"andon","argv":["/opt/andon/bin/andon","courier"]}`)
	for _, c := range []struct {
		name, term, fail string
		started          bool
		log              string
	}{
		{"kill に失敗", running, "kill", false, "kill failed"},
		{"keep --off に失敗", running, "keep", false, "keep failed"},
		{"オーナーが中で何か動かしている", old(`{"name":"vim","argv":["vim"]}`), "", false, "前に出ているものが vim なので触らない"},
		{"前に出ているものが取れない", old("null"), "", false, "取れない なので触らない"},
		{"片付けた", running, "", true, "前のバージョンの係の端末 t1（courier）を片付けた"},
		{"前の係の端末が無い", "", "", true, "dispatcher を起動した"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, e, d := dispatcherFixture(t)
			put(t, filepath.Join(d, "bin", "hc"), staleHc)
			if c.term != "" {
				put(t, filepath.Join(d, "courier.json"), c.term)
			}
			if c.fail != "" {
				put(t, filepath.Join(d, "fail-"+c.fail), "")
			}
			Start(e)
			log, _ := os.ReadFile(filepath.Join(d, "log"))
			if got := strings.Contains(string(log), "run "); got != c.started {
				t.Errorf("dispatcher の hc run=%v want %v: %q", got, c.started, log)
			}
			got := f.log.String()
			if !strings.Contains(got, c.log) {
				t.Errorf("log=%q want %q", got, c.log)
			}
			if !c.started && !strings.Contains(got, "dispatcher は起動しない") {
				t.Errorf("起動しない理由が無い: %q", got)
			}
		})
	}
}

func TestDropStaleRolesRereadsForeground(t *testing.T) {
	oldWait, oldPoll := dispatcherWait, stalePoll
	dispatcherWait, stalePoll = 2*time.Second, 10*time.Millisecond
	t.Cleanup(func() { dispatcherWait, stalePoll = oldWait, oldPoll })
	f, e, d := dispatcherFixture(t)
	put(t, filepath.Join(d, "bin", "hc"), `#!/usr/bin/env bash
d=$FAKE_HC
case $1 in
  get) n=$(cat "$d/n" 2>/dev/null || echo 0); n=$((n+1)); echo $n >"$d/n"
       if [ $n -le 2 ]; then fg=null; else fg='{"name":"bash","argv":["/bin/bash"]}'; fi
       echo '{"address":"t1","name":"courier","state":"live","argv":["/bin/bash"],"labels":{"role":"courier"},"foreground":'"$fg"'}' ;;
  keep|kill|rm) echo "$*" >>"$d/log" ;;
  *) exit 9 ;;
esac
`)
	if err := dropStaleRoles(e); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(d, "log"))
	if string(log) != "keep t1 --off\nkill t1\nrm t1\n" {
		t.Errorf("hc=%q", log)
	}
	if !strings.Contains(f.log.String(), "片付けた") {
		t.Errorf("log=%q", f.log.String())
	}
}

// ADR-0082 決めたこと 5・受け入れ条件 3: boot は、dispatcher の端末の前に再開の途中のもの（引数つきのシェル・再開の helper）が出ていれば、
// 始まって 30 秒（ここでは縮めた長さ）を過ぎるまで読み直す。その間に andon dispatcher run に替われば何もせず、
// 替わらなければ片付けて起動し直す。始まった時刻は、前に出ているプロセス（ここでは本物の子）の /proc から読む。
func TestStartDispatcherWaitsForResume(t *testing.T) {
	// 前に出ている再開の helper の代わりに、場面ごとに本物の子を始める（始まった時刻は場面の頭）
	resuming := func(t *testing.T) string {
		child := exec.Command("sleep", "30")
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { child.Process.Kill(); child.Wait() })
		return `{"name":"herdr-core","pid":` + strconv.Itoa(child.Process.Pid) + `,"argv":["/h/herdr-core","__resume","/s/resume-1-ab.json","--first"]}`
	}
	old, oldWait := dispatcher.ResumeGrace, dispatcherWait
	dispatcherWait = 100 * time.Millisecond
	t.Cleanup(func() { dispatcher.ResumeGrace, dispatcherWait = old, oldWait })

	t.Run("替わる", func(t *testing.T) {
		dispatcher.ResumeGrace = 20 * time.Second // 期限に届かせない（負荷で遅れる偽の hc の起動に食われない長さ）
		f, e, d := dispatcherFixture(t)
		space, tab := dispatcher.Place(e.Workspace)
		put(t, filepath.Join(d, "term"), term(resuming(t)))
		put(t, filepath.Join(d, "term.2"), `{"address":"t1","state":"live","labels":{"herdr.space":"`+space+`","herdr.tab":"`+tab+`"},"foreground":{"name":"andon","argv":["/opt/andon/bin/andon","dispatcher","run"]}}`)
		if err := startDispatcher(e); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(d, "log")); err == nil {
			b, _ := os.ReadFile(filepath.Join(d, "log"))
			t.Fatalf("その場の再開が済んだのに hc を打った: %q", b)
		}
		if got := f.log.String(); !strings.Contains(got, "すでに動いている") {
			t.Errorf("log=%q", got)
		}
	})
	t.Run("止まる", func(t *testing.T) {
		dispatcher.ResumeGrace = 300 * time.Millisecond
		f, e, d := dispatcherFixture(t)
		begin := time.Now()
		put(t, filepath.Join(d, "term"), term(resuming(t)))
		if err := startDispatcher(e); err != nil {
			t.Fatal(err)
		}
		log, _ := os.ReadFile(filepath.Join(d, "log"))
		calls := strings.Split(strings.TrimSpace(string(log)), "\n")
		if len(calls) != 4 || calls[0] != "keep t1 --off" || calls[1] != "kill t1" || !strings.HasPrefix(calls[3], "run ") {
			t.Fatalf("止まった再開を片付けて起動し直さない: %q", log)
		}
		if time.Since(begin) < 200*time.Millisecond {
			t.Fatal("待たずに片付けた")
		}
		if got := f.log.String(); !strings.Contains(got, "再開が止まっていた") {
			t.Errorf("log=%q", got)
		}
	})
}

// boot が手放すセル全体の常駐（portless・tray）は、打った端末の印 HC_SCOPE を引き継がない（andon issue finish が止めない）。
func TestDetachDropsTerminalScope(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HC_SCOPE", "scope-of-terminal")
	t.Setenv("HC_TERMINAL_ID", "t9")
	for i, run := range []func(string, string) error{
		func(log, script string) error { return detach(log, "sh", "-c", script) },
		func(log, script string) error { _, err := detachWatched(log, "sh", "-c", script); return err },
	} {
		envlog := filepath.Join(dir, "env"+strconv.Itoa(i))
		if err := run(filepath.Join(dir, "log"+strconv.Itoa(i)), "env >"+envlog+".tmp && mv "+envlog+".tmp "+envlog); err != nil {
			t.Fatal(err)
		}
		var b []byte
		for j := 0; j < 400 && b == nil; j++ {
			if got, err := os.ReadFile(envlog); err == nil {
				b = got
			} else {
				time.Sleep(10 * time.Millisecond)
			}
		}
		if b == nil || strings.Contains(string(b), "HC_SCOPE=") || !strings.Contains(string(b), "HC_TERMINAL_ID=t9") {
			t.Fatalf("%d 番目の常駐の環境:\n%s", i, b)
		}
	}
}
