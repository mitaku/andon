package dispatcher

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/flock"
)

const ensureHc = `#!/usr/bin/env bash
d=$FAKE_HC
case $1 in
  get) n=$(( $(cat "$d/gets" 2>/dev/null || echo 0) + 1 )); echo $n > "$d/gets"
       [ ! -e "$d/slow" ] || sleep "$(cat "$d/slow")"
       [ ! -e "$d/term.$n" ] || mv "$d/term.$n" "$d/term"
       [ -e "$d/term" ] || { echo '{"error":{"kind":"not_found","message":"no terminal"}}' >&2; exit 3; }; cat "$d/term" ;;
  run|send|keep|kill) echo "$*" >>"$d/log"; exit 0 ;;
  rm) echo "$*" >>"$d/log"; rm -f "$d/term"; exit 0 ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

func newEnsure(t *testing.T) (d string, round func() (string, []string, error)) {
	return newEnsureWait(t, 0)
}

func newEnsureWait(t *testing.T, wait time.Duration) (d string, round func() (string, []string, error)) {
	t.Helper()
	d = t.TempDir()
	bin := filepath.Join(d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte(ensureHc), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_HC", d)
	hostName = func() (string, error) { return "TestPlant", nil }
	t.Cleanup(func() { hostName = os.Hostname })
	t.Setenv("XDG_STATE_HOME", filepath.Join(d, "state"))
	ensurePoll = 10 * time.Millisecond
	t.Cleanup(func() { ensurePoll = 500 * time.Millisecond })
	return d, func() (string, []string, error) {
		os.Remove(filepath.Join(d, "log"))
		os.Remove(filepath.Join(d, "gets"))
		did, err := Ensure("/opt/andon/bin/andon", "/srv/plant", wait)
		b, _ := os.ReadFile(filepath.Join(d, "log"))
		var calls []string
		if s := strings.TrimSpace(string(b)); s != "" {
			calls = strings.Split(s, "\n")
		}
		return did, calls, err
	}
}

func putTerm(t *testing.T, path, fg string) {
	t.Helper()
	putTermAt(t, path, fg, "andon-testplant-plant", "andon-testplant-dispatcher")
}

func putTermAt(t *testing.T, path, fg, space, tab string) {
	t.Helper()
	labels := `{"role":"dispatcher","herdr.space":"` + space + `","herdr.tab":"` + tab + `"}`
	if err := os.WriteFile(path, []byte(`{"address":"t1","state":"live","argv":["/bin/sh"],"labels":`+labels+`,"foreground":`+fg+`}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

const (
	fgDispatcher = `{"name":"andon","argv":["/opt/andon/bin/andon","dispatcher","run"]}`
	// 名前を変える前のバージョンが起動した dispatcher（ADR-0053 受け入れ条件 A13）
	fgOldDispatcher = `{"name":"andon","argv":["/opt/andon/bin/andon","dispatcher"]}`
	fgShell         = `{"name":"sh","argv":["/bin/sh"]}`
)

func TestEnsureDispatcher(t *testing.T) {
	d, round := newEnsure(t)
	term := filepath.Join(d, "term")

	did, calls, err := round()
	if err != nil || did == "" || len(calls) != 1 || calls[0] != "run --bg --no-parent --no-notify --keep --name dispatcher --label role=dispatcher --label herdr.space=andon-testplant-plant --label herdr.tab=andon-testplant-dispatcher --cwd /srv/plant -- /opt/andon/bin/andon dispatcher run" {
		t.Fatalf("端末が無いとき: %q %q %v", did, calls, err)
	}

	for _, fg := range []string{fgDispatcher, fgOldDispatcher} {
		putTerm(t, term, fg)
		if did, calls, err := round(); err != nil || did != "" || calls != nil {
			t.Fatalf("動いているとき（%s）: %q %q %v", fg, did, calls, err)
		}
	}
	// 常駐でない形と、別の葉は dispatcher と読まず、シェルでもないので触らない
	for _, fg := range []string{`{"name":"andon","argv":["/opt/andon/bin/andon","dispatcher","run","--once"]}`, `{"name":"andon","argv":["/opt/andon/bin/andon","dispatcher","drain"]}`} {
		putTerm(t, term, fg)
		if did, calls, err := round(); err == nil || did != "" || calls != nil {
			t.Fatalf("dispatcher でないものが出ているとき（%s）: %q %q %v", fg, did, calls, err)
		}
	}

	putTerm(t, term, fgShell)
	did, calls, err = round()
	want := []string{"keep t1 --off", "kill t1", "rm t1", "run --bg --no-parent --no-notify --keep --name dispatcher --label role=dispatcher --label herdr.space=andon-testplant-plant --label herdr.tab=andon-testplant-dispatcher --cwd /srv/plant -- /opt/andon/bin/andon dispatcher run"}
	if err != nil || !strings.Contains(did, "起動し直した") || strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("中身がシェルのとき: %q %q %v", did, calls, err)
	}
	for _, c := range calls {
		if strings.HasPrefix(c, "send ") {
			t.Fatalf("シェルに打ち込んだ（打ちかけの文字に足してしまう）: %q", c)
		}
	}

	putTerm(t, term, "null")
	if did, calls, err := round(); !errors.Is(err, ErrUnsure) || did != "" || calls != nil {
		t.Fatalf("前に何も出ていないとき: %q %q %v", did, calls, err)
	}
	putTerm(t, term, `{"name":"vim","argv":["vim"]}`)
	if did, calls, err := round(); err == nil || did != "" || calls != nil {
		t.Fatalf("別のものが出ているとき: %q %q %v", did, calls, err)
	}

	if err := os.WriteFile(term, []byte(`{"state":"finished","foreground":null}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if did, calls, err := round(); err != nil || did == "" || len(calls) != 1 || !strings.HasPrefix(calls[0], "run ") {
		t.Fatalf("終わった端末: %q %q %v", did, calls, err)
	}
}

// untilRead は、n 回目の読みで終わる場面の待ちの上限。期限は最初の hc get の前から数えるので、短いと偽の hc の起動が遅い
// 負荷の下で読み直す前に過ぎる。読めたらすぐ終わるので、長くても検査は遅くならない。
const untilRead = time.Minute

func TestEnsureSettlesThenRestarts(t *testing.T) {
	d, round := newEnsureWait(t, untilRead)
	putTerm(t, filepath.Join(d, "term"), "null")
	putTerm(t, filepath.Join(d, "term.3"), `{"name":"bash","argv":["/bin/bash"]}`)
	did, calls, err := round()
	if err != nil || !strings.Contains(did, "起動し直した") || len(calls) != 4 || calls[0] != "keep t1 --off" || !strings.HasPrefix(calls[3], "run ") {
		t.Fatalf("取れてからシェルだったとき: %q %q %v", did, calls, err)
	}
}

func TestEnsureUnsureAfterWait(t *testing.T) {
	// 期限を過ぎる場面では読みの回数を見ない。hc が期限より遅ければ、読み直さずに終わるのが正しい
	unsure := func(t *testing.T, wait time.Duration, slow string) {
		d, round := newEnsureWait(t, wait)
		putTerm(t, filepath.Join(d, "term"), "null")
		if slow != "" {
			if err := os.WriteFile(filepath.Join(d, "slow"), []byte(slow), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		begin := time.Now()
		did, calls, err := round()
		if !errors.Is(err, ErrUnsure) || did != "" || calls != nil || !strings.Contains(err.Error(), "t1") {
			t.Fatalf("取れないまま: %q %q %v", did, calls, err)
		}
		if took := time.Since(begin); took < wait {
			t.Fatalf("待ちの上限 %v の前に決めた（%v）", wait, took)
		}
	}
	t.Run("取れないまま", func(t *testing.T) { unsure(t, 50*time.Millisecond, "") })
	t.Run("hc が待ちより遅い", func(t *testing.T) { unsure(t, 50*time.Millisecond, "0.1") })
	// 2 回目の読みで取れる。読み直さずに決めれば ErrUnsure になる
	t.Run("読み直す", func(t *testing.T) {
		d, round := newEnsureWait(t, untilRead)
		putTerm(t, filepath.Join(d, "term"), "null")
		putTerm(t, filepath.Join(d, "term.2"), fgDispatcher)
		if did, calls, err := round(); err != nil || did != "" || calls != nil {
			t.Fatalf("読み直していない: %q %q %v", did, calls, err)
		}
	})
}

func TestEnsureLocked(t *testing.T) {
	_, round := newEnsure(t)
	unlock, err := ensureLock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if did, calls, err := round(); !errors.Is(err, ErrBusy) || did != "" || calls != nil {
		t.Fatalf("lock の間に打った: %q %q %v", did, calls, err)
	}
}

func TestIsDispatcher(t *testing.T) {
	for argv, want := range map[string]bool{
		"/opt/andon/bin/andon dispatcher run": true,
		"andon dispatcher run":                true,
		"/opt/andon/bin/andon dispatcher":     true, // 名前を変える前の形（ADR-0053 決めたこと 9）
		"andon dispatcher":                    true,
		"andon dispatcher run --once":         false,
		"andon dispatcher --once":             false,
		"andon dispatcher run x":              false,
		"andon dispatcher drain":              false,
		"andon dispatcher runx":               false,
		"andon run":                           false,
		"/bin/andonx dispatcher run":          false,
		"/bin/sh":                             false,
		"andon gate":                          false,
	} {
		if got := IsDispatcher(strings.Fields(argv)); got != want {
			t.Errorf("%s: %v", argv, got)
		}
	}
}

func TestEnsureLockError(t *testing.T) {
	d, round := newEnsure(t)
	notDir := filepath.Join(d, "state-is-a-file")
	if err := os.WriteFile(notDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", notDir)
	did, calls, err := round()
	if err == nil || did != "" || calls != nil {
		t.Fatalf("lock の置き場が作れないのに黙った: %q %q %v", did, calls, err)
	}
}

// liveHc は hc ls --label を本物と同じに全部のラベルで絞る（端末ごとのラベルは $FAKE_HC/labels の「address project issue state turn」の行）。
// hc get は呼ばれれば log に残す（課題で引く口は ls だけで引く）。
const liveHc = `#!/usr/bin/env bash
echo "$*" >>"$FAKE_HC/log"
case $1 in
  ls) p= i=; for a in "$@"; do case $a in project=*) p=${a#project=};; issue=*) i=${a#issue=};; esac; done
      awk -v p="$p" -v i="$i" '$2 == p && $3 == i {printf "%s{\"address\":\"%s\",\"state\":\"%s\",\"turn\":%s}", (n++ ? "," : ""), $1, $4, $5}
        BEGIN {printf "{\"terminals\":["} END {print "]}"}' "$FAKE_HC/labels" ;;
  *) exit 9 ;;
esac
`

func TestLiveTask(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte(liveHc), 0o755); err != nil {
		t.Fatal(err)
	}
	labels := "t20 other-site D-3 live 3\nt22 sample-site D-3 finished 5\nt21 sample-site D-3 live 0\nt23 sample-site D-4 live 7\n"
	if err := os.WriteFile(filepath.Join(d, "labels"), []byte(labels), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_HC", d)
	t.Setenv("HC_TERMINAL_ID", "t1")
	hostName = func() (string, error) { return "TestPlant", nil }
	t.Cleanup(func() { hostName = os.Hostname })
	addr, turn, ok := liveIssue("sample-site", "D-3")
	if !ok || addr != "t21" || turn != 0 {
		t.Fatalf("別のプロジェクトの端末・終わった端末を引いた・自分の端末を引かない: %q %d %v", addr, turn, ok)
	}
	if addr, turn, ok := liveIssue("other-site", "D-3"); !ok || addr != "t20" || turn != 3 {
		t.Fatalf("other-site の D-3 の端末と turn を引かない: %q %d %v", addr, turn, ok)
	}
	b, _ := os.ReadFile(filepath.Join(d, "log"))
	if got := strings.TrimSpace(string(b)); got != "ls --json --label project=sample-site --label issue=D-3\nls --json --label project=other-site --label issue=D-3" {
		t.Errorf("hc ls を project と issue で絞る1回だけで引いていない: %q", got)
	}
	if _, _, ok := liveIssue("third-site", "D-3"); ok {
		t.Error("ラベルの合わない端末を引いた")
	}
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte("#!/bin/sh\necho 'not json'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := liveIssue("sample-site", "D-3"); ok {
		t.Error("hc ls の返事が読めないのに端末を引いた")
	}
}

func TestEnsureMovesToPlace(t *testing.T) {
	d, _ := newEnsure(t)
	ws := t.TempDir()
	putTermAt(t, filepath.Join(d, "term"), fgDispatcher, "andon-testplant-plant", "andon-testplant-dispatcher")
	cfg := filepath.Join(ws, "projects", "sample-site", "kanban", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	round := func() (string, string, error) {
		os.Remove(filepath.Join(d, "log"))
		did, err := Ensure("/opt/andon/bin/andon", ws, 0)
		b, _ := os.ReadFile(filepath.Join(d, "log"))
		return did, strings.TrimSpace(string(b)), err
	}

	if did, calls, err := round(); !errors.Is(err, ErrOldDispatcher) || did != "" || calls != "" {
		t.Fatalf("前のバージョンの dispatcher を止めた・黙った: %q %q %v", did, calls, err)
	}

	unpass, err := flock.TryLock(PassLock())
	if err != nil {
		t.Fatal(err)
	}
	if did, calls, err := round(); err != nil || did != "" || calls != "" {
		t.Fatalf("見回りの途中で止めた: %q %q %v", did, calls, err)
	}
	unpass()

	did, calls, err := round()
	want := "keep t1 --off\nkill t1\nrm t1\nrun --bg --no-parent --no-notify --keep --name dispatcher --label role=dispatcher --label herdr.space=andon-sample-site --label herdr.tab=andon-sample-site-dispatcher --cwd " + ws + " -- /opt/andon/bin/andon dispatcher run"
	if err != nil || !strings.Contains(did, "andon-sample-site") || calls != want {
		t.Fatalf("置き場が違うとき: %q\n%s\n%v", did, calls, err)
	}
	if u, err := flock.TryLock(PassLock()); err != nil {
		t.Fatalf("起動し直したあとも PassLock を持っている: %v", err)
	} else {
		u()
	}

	putTermAt(t, filepath.Join(d, "term"), fgDispatcher, "andon-sample-site", "andon-sample-site-dispatcher")
	if did, calls, err := round(); err != nil || did != "" || calls != "" {
		t.Fatalf("合っているのに打った: %q %q %v", did, calls, err)
	}
}

func TestPlace(t *testing.T) {
	hostName = func() (string, error) { return "Sample_Plant.local", nil }
	t.Cleanup(func() { hostName = os.Hostname })
	ws := t.TempDir()
	ledger := func(slug string) {
		dir := filepath.Join(ws, "projects", slug, "kanban")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "config.yaml"), nil, 0o644)
	}
	check := func(label, wantSpace, wantTab string) {
		t.Helper()
		if sp, tb := Place(ws); sp != wantSpace || tb != wantTab {
			t.Errorf("%s: %q %q", label, sp, tb)
		}
	}
	check("kanban なし", "andon-sample-plant-local-plant", "andon-sample-plant-local-dispatcher")
	ledger("alpha")
	check("kanban 1つ", "andon-alpha", "andon-alpha-dispatcher")
	ledger("beta")
	check("kanban 2つ", "andon-sample-plant-local-plant", "andon-sample-plant-local-dispatcher")
}

// go test のバイナリ（dispatcher.test）からフックの EnsureFromHook を通しても、hc を打たず、理由を1行出す。
// 偽の hc の get は not_found を返すので、守りが無ければ hc run にこの検査のバイナリが渡る。
func TestEnsureFromHookDoesNotLaunchTestBinary(t *testing.T) {
	d, _ := newEnsure(t)
	t.Setenv("ANDON_WORKSPACE", t.TempDir())
	self, err := os.Executable()
	if err != nil || filepath.Base(self) == "andon" {
		t.Fatalf("検査のバイナリの名前が andon でないことを前提にしている: %q %v", self, err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = w
	EnsureFromHook("andon issue stop-check")
	os.Stderr = orig
	w.Close()
	b, _ := io.ReadAll(r)
	if log, err := os.ReadFile(filepath.Join(d, "log")); err == nil {
		t.Fatalf("検査のバイナリで hc を打った: %q", log)
	}
	if _, err := os.Stat(filepath.Join(d, "gets")); err == nil {
		t.Error("andon のバイナリでないのに hc get を打った")
	}
	if got := string(b); got != "andon issue stop-check: "+ErrNotAndon.Error()+"（"+self+"）\n" {
		t.Errorf("起動しない理由を1行出さない: %q", got)
	}
}

// Ensure は andon の名前でない実行ファイルを、端末が無くても起動しない（ErrNotAndon）。
func TestEnsureRefusesNonAndonBinary(t *testing.T) {
	d, _ := newEnsure(t)
	for _, bin := range []string{"/tmp/go-build1/b001/dispatcher.test", "/opt/andon/bin/andon-old", ""} {
		did, err := Ensure(bin, "/srv/plant", 0)
		if did != "" || !errors.Is(err, ErrNotAndon) {
			t.Errorf("%q: did=%q err=%v", bin, did, err)
		}
	}
	if log, err := os.ReadFile(filepath.Join(d, "log")); err == nil {
		t.Fatalf("andon でない実行ファイルで hc を打った: %q", log)
	}
}

// andon dispatcher run も、自分が andon のバイナリでなければ見回らない（見回りは自分を子に起動する）。
func TestMainRefusesNonAndonBinary(t *testing.T) {
	d, _ := newEnsure(t)
	t.Setenv("ANDON_WORKSPACE", t.TempDir())
	for _, c := range []string{"gh", "kanban"} {
		if err := os.WriteFile(filepath.Join(d, "bin", c), []byte("#!/bin/sh\necho \"$0 $*\" >>\"$FAKE_HC/log\"\nexit 9\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.Executable()
	if err != nil || filepath.Base(self) == "andon" {
		t.Fatalf("検査のバイナリの名前が andon でないことを前提にしている: %q %v", self, err)
	}
	var out, errb strings.Builder
	rc := Main([]string{"--once"}, strings.NewReader(""), &out, &errb)
	if rc != exitFail || errb.String() != "andon dispatcher: "+self+" は andon のバイナリでないので動かない（見回りは自分を子に起動する）\n" {
		t.Errorf("rc=%d stderr=%q", rc, errb.String())
	}
	if log, err := os.ReadFile(filepath.Join(d, "log")); err == nil {
		t.Errorf("andon でないのに見回った: %q", log)
	}
	if _, err := os.Stat(SingletonLock()); err == nil {
		t.Error("andon でないのに dispatcher の lock を取った")
	}
}

// kanban の置き場を一覧できない間は、置き場が今のラベルと合わないと決めず、dispatcher を起動し直さない
// （分からないのを「2 つ以上」と読むと、一覧できるようになったときにもう一度起動し直す）。
func TestEnsureKeepsPlaceWhenUnlistable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root は権限で断られない")
	}
	d, _ := newEnsure(t)
	ws := t.TempDir()
	putTermAt(t, filepath.Join(d, "term"), fgDispatcher, "andon-sample-site", "andon-sample-site-dispatcher")
	cfg := filepath.Join(ws, "projects", "sample-site", "kanban", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(ws, "projects", "other")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	did, err := Ensure("/opt/andon/bin/andon", ws, 0)
	b, _ := os.ReadFile(filepath.Join(d, "log"))
	if err != nil || did != "" || strings.TrimSpace(string(b)) != "" {
		t.Fatalf("一覧できないのに打った: %q %q %v", did, b, err)
	}
}
