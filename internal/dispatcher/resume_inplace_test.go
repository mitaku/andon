package dispatcher

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/spawn"
)

// ADR-0082 決めたこと 2・5・受け入れ条件 3: dispatcher の端末を確かめる側は、前に出ているものが引数つきのシェルか再開の helper で、
// 始まって 30 秒以内なら hc kill を打たない。30 秒を過ぎていれば片付けて起動し直す。引数の無いシェルは今までどおり片付ける。

const (
	fgResumeShell  = `{"name":"bash","pid":4242,"argv":["/bin/bash","-lic","exec \"$1\" __resume \"$2\" --first","/bin/bash","/h/herdr-core","/s/resume-1-ab.json"]}`
	fgResumeHelper = `{"name":"herdr-core","pid":4242,"argv":["/h/herdr-core","__resume","/s/resume-1-ab.json","--first"]}`
	fgBareShell    = `{"name":"bash","pid":4242,"argv":["/bin/bash"]}`
)

var respawnCalls = []string{"keep t1 --off", "kill t1", "rm t1", "run --bg --no-parent --no-notify --keep --name dispatcher --label role=dispatcher --label herdr.space=andon-testplant-plant --label herdr.tab=andon-testplant-dispatcher --cwd /srv/plant -- /opt/andon/bin/andon dispatcher run"}

// fakeAge は procAge を差し替える。pid ごとの年齢を返し、読んだ pid を控える。
func fakeAge(t *testing.T, age time.Duration, err error) *[]int {
	t.Helper()
	var read []int
	old := procAge
	procAge = func(pid int) (time.Duration, error) { read = append(read, pid); return age, err }
	t.Cleanup(func() { procAge = old })
	return &read
}

func TestEnsureLeavesResumeAlone(t *testing.T) {
	for _, fg := range []string{fgResumeShell, fgResumeHelper} {
		d, round := newEnsure(t)
		read := fakeAge(t, 5*time.Second, nil)
		putTerm(t, filepath.Join(d, "term"), fg)
		did, calls, err := round()
		if !errors.Is(err, ErrResuming) || did != "" || calls != nil {
			t.Fatalf("再開の途中（%s）を触った: %q %q %v", fg, did, calls, err)
		}
		if len(*read) != 1 || (*read)[0] != 4242 {
			t.Fatalf("前に出ているプロセスの pid で始まった時刻を読んでいない: %v", *read)
		}
	}
}

func TestEnsureDiscardsStaleResume(t *testing.T) {
	for _, fg := range []string{fgResumeShell, fgResumeHelper} {
		d, round := newEnsure(t)
		fakeAge(t, ResumeGrace, nil)
		putTerm(t, filepath.Join(d, "term"), fg)
		did, calls, err := round()
		if err != nil || !strings.Contains(did, "再開が止まっていた") || strings.Join(calls, "\n") != strings.Join(respawnCalls, "\n") {
			t.Fatalf("30 秒を過ぎた再開（%s）: %q %q %v", fg, did, calls, err)
		}
	}
}

func TestEnsureBareShellStillRestarts(t *testing.T) {
	d, round := newEnsure(t)
	read := fakeAge(t, time.Second, nil)
	putTerm(t, filepath.Join(d, "term"), fgBareShell)
	did, calls, err := round()
	if err != nil || !strings.Contains(did, "シェルに替わっていた") || strings.Join(calls, "\n") != strings.Join(respawnCalls, "\n") {
		t.Fatalf("引数の無いシェル: %q %q %v", did, calls, err)
	}
	if len(*read) != 0 {
		t.Fatalf("引数の無いシェルで始まった時刻を読んだ（待たずに片付ける）: %v", *read)
	}
}

func TestEnsureResumeAgeUnreadable(t *testing.T) {
	d, round := newEnsure(t)
	fakeAge(t, 0, errors.New("no such process"))
	putTerm(t, filepath.Join(d, "term"), fgResumeHelper)
	if did, calls, err := round(); !errors.Is(err, ErrUnsure) || did != "" || calls != nil {
		t.Fatalf("始まった時刻が読めないのに触った: %q %q %v", did, calls, err)
	}
}

// boot からの回（EnsureFromBoot）は、30 秒を過ぎるまで読み直す。その間に andon dispatcher run に替われば何もせず、
// 替わらなければ片付けて起動し直す。
func TestEnsureFromBootWaitsForResume(t *testing.T) {
	// 前に出ているプロセスの年齢は、時計でなく読んだ回で決める（n 回目の読みは ages の n 番目。尽きたら最後のもの）。
	// ResumeGrace は縮めないので、負荷で遅れる偽の hc の起動が期限を食わない
	boot := func(t *testing.T, ages ...time.Duration) (d string, reads *int) {
		d, _ = newEnsure(t)
		oldAge := procAge
		reads = new(int)
		procAge = func(int) (time.Duration, error) {
			age := ages[min(*reads, len(ages)-1)]
			*reads++
			return age, nil
		}
		t.Cleanup(func() { procAge = oldAge })
		return d, reads
	}
	run := func(d string) (string, []string, error) {
		did, err := EnsureFromBoot("/opt/andon/bin/andon", "/srv/plant", 0)
		b, _ := os.ReadFile(filepath.Join(d, "log"))
		var calls []string
		if s := strings.TrimSpace(string(b)); s != "" {
			calls = strings.Split(s, "\n")
		}
		return did, calls, err
	}

	// 3 回目の読みで andon dispatcher run に替わる → 何もしない
	t.Run("替わる", func(t *testing.T) {
		d, _ := boot(t, 0)
		putTerm(t, filepath.Join(d, "term"), fgResumeShell)
		putTerm(t, filepath.Join(d, "term.2"), fgResumeHelper)
		putTerm(t, filepath.Join(d, "term.3"), fgDispatcher)
		did, calls, err := run(d)
		if err != nil || did != "" || calls != nil {
			t.Fatalf("再開が済んだのに触った: %q %q %v", did, calls, err)
		}
	})
	// 替わらないまま 30 秒を過ぎる → 過ぎた読みで初めて片付けて起動し直す（30 秒の手前では読み直す）
	t.Run("止まる", func(t *testing.T) {
		d, reads := boot(t, 0, ResumeGrace-1, ResumeGrace)
		putTerm(t, filepath.Join(d, "term"), fgResumeHelper)
		did, calls, err := run(d)
		if err != nil || !strings.Contains(did, "再開が止まっていた") || strings.Join(calls, "\n") != strings.Join(respawnCalls, "\n") {
			t.Fatalf("止まった再開: %q %q %v", did, calls, err)
		}
		if *reads != 3 {
			t.Fatalf("30 秒を過ぎた 3 回目の読みで片付けていない（始まった時刻を %d 回読んだ）", *reads)
		}
		if b, _ := os.ReadFile(filepath.Join(d, "gets")); strings.TrimSpace(string(b)) != "3" {
			t.Fatalf("端末を 3 回読んでいない: %q", b)
		}
	})
	// 再開の途中に前に何も出ない間があっても、待ちの中なら読み直す
	t.Run("途中で取れない", func(t *testing.T) {
		d, _ := boot(t, 0)
		putTerm(t, filepath.Join(d, "term"), fgResumeShell)
		putTerm(t, filepath.Join(d, "term.2"), "null")
		putTerm(t, filepath.Join(d, "term.4"), fgDispatcher)
		did, calls, err := run(d)
		if err != nil || did != "" || calls != nil {
			t.Fatalf("途中で取れない間を挟んで済んだ再開: %q %q %v", did, calls, err)
		}
	})
}

const armHc = `#!/usr/bin/env bash
d=$FAKE_HC
case $1 in
  get) echo "$*" >>"$d/log"; cat "$d/self" ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

// ADR-0082 決めたこと 4・受け入れ条件 2: andon dispatcher run は、鍵を取ったあと、自分の端末のラベルが role=dispatcher のときだけ
// 合図を出す（Main は --once の回で armResume を呼ばない）。
func TestArmResume(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte(armHc), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_HC", d)
	t.Setenv("ANDON_WORKSPACE", "/srv/plant")
	tty := filepath.Join(d, "tty")
	restore := spawn.SetResumeTTYForTest(tty)
	t.Cleanup(restore)
	oldPid, oldHead := armPid, armHead
	armPid, armHead = func() int { return 77 }, func() string { return "/opt/andon/bin/andon" }
	t.Cleanup(func() { armPid, armHead = oldPid, oldHead })
	self := func(role string) {
		if err := os.WriteFile(filepath.Join(d, "self"), []byte(`{"state":"live","labels":{"role":"`+role+`"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(tty, nil, 0o644)
	}
	written := func() string { b, _ := os.ReadFile(tty); return string(b) }

	t.Setenv("HC_TERMINAL_ID", "t9")
	t.Setenv(spawn.ResumeKeyEnv, "tok")
	self("dispatcher")
	if !armResume("", io.Discard) {
		t.Fatal("role=dispatcher の端末で合図を出さない")
	}
	s := written()
	// command は /opt/andon/bin/andon dispatcher run、作業フォルダはセルの repo
	if !strings.HasPrefix(s, "\x1b]7577;pid=77:") || !strings.Contains(s, ":argv=L29wdC9hbmRvbi9iaW4vYW5kb24=,ZGlzcGF0Y2hlcg==,cnVu:cwd=L3Nydi9wbGFudA==:mac=") {
		t.Fatalf("合図の中身が違う: %q", s)
	}
	self("dispatcher")
	armResume("demo", io.Discard)
	if !strings.Contains(written(), ",cnVu,LS1wcm9qZWN0,ZGVtbw==:cwd=") {
		t.Fatalf("--project の回の command に --project が無い: %q", written())
	}

	for name, set := range map[string]func(){
		"ラベルが別の役":       func() { self("chief-of-staff") },
		"hc の端末の外":      func() { self("dispatcher"); t.Setenv("HC_TERMINAL_ID", "") },
		"鍵が無い（古い core）": func() { self("dispatcher"); t.Setenv(spawn.ResumeKeyEnv, "") },
	} {
		t.Setenv("HC_TERMINAL_ID", "t9")
		t.Setenv(spawn.ResumeKeyEnv, "tok")
		set()
		if armResume("", io.Discard) || written() != "" {
			t.Fatalf("%s: 合図を出した: %q", name, written())
		}
	}
}

// Main は鍵を取ったあと、--once でないときだけ armResume を呼ぶ（呼ぶ所を字面で照らす。Main は andon のバイナリでないと
// 鍵の前で終わるので、検査のバイナリでは通せない）。
func TestMainArmsAfterLockUnlessOnce(t *testing.T) {
	b, err := os.ReadFile("dispatcher.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	lock := strings.Index(s, "flock.TryLock(SingletonLock())")
	arm := strings.Index(s, "\tif !once {\n\t\tarmResume(only, stderr)\n\t}")
	pass := strings.Index(s, "c.Pass(only)")
	if lock < 0 || arm < 0 || pass < 0 || lock >= arm || arm >= pass || strings.Count(s, "armResume(") != 1 {
		t.Fatalf("Main が鍵のあと・見回りの前に、--once でないときだけ armResume を呼ばない（lock %d・arm %d・pass %d）", lock, arm, pass)
	}
}

// シェルを直に指す shebang の台本（名前は台本の名前）は、argv の頭がシェルでも再開の途中と読まず、今までどおり触らない
func TestEnsureLeavesShebangScriptAlone(t *testing.T) {
	d, round := newEnsure(t)
	read := fakeAge(t, time.Hour, nil)
	putTerm(t, filepath.Join(d, "term"), `{"name":"run","pid":4242,"argv":["/bin/bash","./tests/run"]}`)
	did, calls, err := round()
	if err == nil || errors.Is(err, ErrResuming) || did != "" || calls != nil || !strings.Contains(err.Error(), "触らない") {
		t.Fatalf("shebang の台本を片付けたか、再開の途中と読んだ: %q %q %v", did, calls, err)
	}
	if len(*read) != 0 {
		t.Fatalf("shebang の台本で始まった時刻を読んだ: %v", *read)
	}
}

// boot の読み直しは、再開のプロセスが入れ替わって若く読まれ続けても、ResumeGrace と wait の和で止まり、
// 触らずに ErrResuming を返す（いつまでも待たない）
func TestEnsureFromBootCapsResumeWait(t *testing.T) {
	d, _ := newEnsure(t)
	old, oldAge := ResumeGrace, procAge
	ResumeGrace = 200 * time.Millisecond
	procAge = func(int) (time.Duration, error) { return 0, nil }
	t.Cleanup(func() { ResumeGrace, procAge = old, oldAge })
	putTerm(t, filepath.Join(d, "term"), fgResumeHelper)
	begin := time.Now()
	did, err := EnsureFromBoot("/opt/andon/bin/andon", "/srv/plant", 100*time.Millisecond)
	took := time.Since(begin)
	if !errors.Is(err, ErrResuming) || did != "" || took < 300*time.Millisecond || took > 3*time.Second {
		t.Fatalf("上限で止まらない: %q %v（%v）", did, err, took)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "log")); len(b) != 0 {
		t.Fatalf("上限で止まったのに hc を打った: %q", b)
	}
}

// レビューの指摘 1: boot が再開の途中を見たあと、待ちの期限まで前に何も出ないままなら、止まった再開として起動し直す。
// 変種: 前が helper のときと、引数つきのシェルのとき。最初から何も出ない端末は、今までどおり確かめられなかったで触らない
func TestEnsureFromBootRestartsWhenResumeVanishes(t *testing.T) {
	for _, fg := range []string{fgResumeHelper, fgResumeShell} {
		d, _ := newEnsure(t)
		// 期限までの残り 200ms は、再開の途中を読んだ時から数える（ResumeGrace は縮めない）。
		// 初めの読みの前に偽の hc の起動が負荷で遅れても、残りを食わない
		const left = 200 * time.Millisecond
		oldAge := procAge
		var seen time.Time
		procAge = func(int) (time.Duration, error) { seen = time.Now(); return ResumeGrace - left, nil }
		t.Cleanup(func() { procAge = oldAge })
		putTerm(t, filepath.Join(d, "term"), fg)
		putTerm(t, filepath.Join(d, "term.2"), "null")
		os.Remove(filepath.Join(d, "log"))
		did, err := EnsureFromBoot("/opt/andon/bin/andon", "/srv/plant", 50*time.Millisecond)
		b, _ := os.ReadFile(filepath.Join(d, "log"))
		if err != nil || !strings.Contains(did, "前に何も出ない") || strings.TrimSpace(string(b)) != strings.Join(respawnCalls, "\n") {
			t.Fatalf("再開の途中のあと何も出ない（%s）: %q %q %v", fg, did, b, err)
		}
		if time.Since(seen) < left {
			t.Fatalf("再開の期限を待たずに片付けた（%s）", fg)
		}
	}
	// 最初から何も出ない端末は、待っても今までどおり ErrUnsure で触らない
	d, _ := newEnsure(t)
	putTerm(t, filepath.Join(d, "term"), "null")
	os.Remove(filepath.Join(d, "log"))
	if did, err := EnsureFromBoot("/opt/andon/bin/andon", "/srv/plant", 50*time.Millisecond); !errors.Is(err, ErrUnsure) || did != "" {
		t.Fatalf("最初から何も出ない: %q %v", did, err)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "log")); len(b) != 0 {
		t.Fatalf("最初から何も出ない端末に hc を打った: %q", b)
	}
}

// レビューの指摘 2: 2 語目が __resume でも、argv の頭と名前が herdr-core（か hc）でなければ helper と読まず、触らない
func TestEnsureLeavesOtherResumeArgAlone(t *testing.T) {
	for _, fg := range []string{
		`{"name":"backup","pid":4242,"argv":["/opt/bin/backup","__resume","/tmp/job"]}`,
		`{"name":"herdr-core","pid":4242,"argv":["/opt/bin/backup","__resume","/tmp/job"]}`,
		`{"name":"backup","pid":4242,"argv":["/x/herdr-core","__resume","/tmp/job"]}`,
	} {
		d, round := newEnsure(t)
		read := fakeAge(t, time.Hour, nil)
		putTerm(t, filepath.Join(d, "term"), fg)
		did, calls, err := round()
		if err == nil || errors.Is(err, ErrResuming) || did != "" || calls != nil || !strings.Contains(err.Error(), "触らない") {
			t.Fatalf("別のプログラム（%s）を片付けたか、再開の途中と読んだ: %q %q %v", fg, did, calls, err)
		}
		if len(*read) != 0 {
			t.Fatalf("別のプログラム（%s）で始まった時刻を読んだ", fg)
		}
	}
}
