package chiefofstaff

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/flock"
	"andon/internal/spawn"
)

// 偽の kanban の CLI と hc を PATH の先頭に置く。打たれた引数は $LOG に1行ずつ。
// 振る舞いは環境変数で変える: FAKE_LS（hc ls）・FAKE_GET（hc get。FAKE_GET_<address> があればその address はそれ）・FAKE_TPL（hc templates）・FAKE_RUN（hc run）。
const fakeKanban = `#!/usr/bin/env bash
printf 'kanban %s | KANBAN_ROOT=%s\n' "$*" "${KANBAN_ROOT:-}" >>"$LOG"
case $1 in
  root) [ -n "${FAKE_ROOT:-}" ] && echo "$FAKE_ROOT" || { echo "no ledger" >&2; exit 1; } ;;
  config) sed -i "s/^chief_of_staff:.*/chief_of_staff: ${3#chief_of_staff=}/" "$KANBAN_ROOT/kanban/config.yaml" ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

const fakeHc = `#!/usr/bin/env bash
printf 'hc %s\n' "$*" >>"$LOG"
case $1 in
  ls) echo "$FAKE_LS" ;;
  get) n=$(( $(cat "$LOG.gets" 2>/dev/null || echo 0) + 1 )); echo $n > "$LOG.gets"
       s="FAKE_GET$n"; v="FAKE_GET_$2"  # FAKE_GET<n> があれば n 回目の get はそれ
       if [ -n "${!s:-}" ]; then echo "${!s}"; else echo "${!v:-$FAKE_GET}"; fi ;;
  keep|kill|rm) ;;
  templates) echo "$FAKE_TPL" ;;
  run) echo "$FAKE_RUN" ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

type fake struct {
	t         *testing.T
	root, log string
}

// 偽の claude・codex。起動の記録（launch.Gather）が打つ --version にだけバージョンを返す。検査が PATH の本物の harness を打たないように、
// newFake が一時の PATH の先頭に置く。--version のほかを打たれたら落ちる
const fakeHarness = `#!/bin/sh
[ "$1" = --version ] || { echo "unexpected $(basename "$0") $*" >&2; exit 9; }
echo "$(basename "$0") 0.0.0-fake"
`

func newFake(t *testing.T) *fake {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"kanban": fakeKanban, "hc": fakeHc, "claude": fakeHarness, "codex": fakeHarness} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := &fake{t: t, root: filepath.Join(dir, "projects", "sample-site"), log: filepath.Join(dir, "log")}
	if err := os.MkdirAll(filepath.Join(f.root, "kanban"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.setChiefOfStaff("t1")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LOG", f.log)
	t.Setenv("FAKE_ROOT", f.root)
	t.Setenv("KANBAN_ROOT", "")
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))      // <slug>.cos.lock を一時の置き場に。セルの本物に書かない
	t.Setenv("HOME", filepath.Join(dir, "home"))                 // template の本文（spawn.WithBody）を一時の HOME から読む。セルの本物を読まない
	t.Setenv("ANDON_WORKSPACE", filepath.Join(dir, "workspace")) // 起動の記録が読むセルの repo と memory の目録。セルの本物を読まない
	t.Setenv("CLAUDE_CONFIG_DIR", "")                            // 起動の記録が読む plugin の控えは一時の HOME の下。受け継いだ本物の置き場を読まない
	t.Setenv("CODEX_HOME", "")
	t.Setenv("ANDON_HOME", filepath.Join(dir, "package")) // 起動の記録の package 欄が読む置き場。セルの本物（/opt/andon）を読まない
	t.Setenv("FAKE_LS", `{"terminals":[]}`)
	t.Setenv("FAKE_GET", `{}`)
	t.Setenv("FAKE_TPL", `{"templates":[{"name":"claude"},{"name":"chief-of-staff"}]}`)
	t.Setenv("FAKE_RUN", `{"address":"t42","first_message":{"sent":true}}`)
	spawn.SettleWait = 50 * time.Millisecond
	t.Cleanup(func() { spawn.SettleWait = 5 * time.Second })
	return f
}

func (f *fake) setChiefOfStaff(addr string) {
	f.t.Helper()
	body := "version: 3\nprefix: S\ncolumns:\n  - todo\n  - done\nphases: []\nrepos: []\nchief_of_staff: " + addr + "\n"
	if err := os.WriteFile(filepath.Join(f.root, "kanban", "config.yaml"), []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fake) chief_of_staff() string {
	b, _ := os.ReadFile(filepath.Join(f.root, "kanban", "config.yaml"))
	for _, ln := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(ln, "chief_of_staff: "); ok {
			return v
		}
	}
	return ""
}

func (f *fake) calls() []string {
	b, _ := os.ReadFile(f.log)
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

func (f *fake) has(prefix string) bool {
	for _, c := range f.calls() {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func runMain() (int, string, string) {
	var out, errb bytes.Buffer
	rc := Start("", &out, &errb)
	return rc, out.String(), errb.String()
}

// 端末の様子: エージェント（hc の template は sh -c '… claude …' で起動し、agent は claude-code）と、作り直しで戻った端末（argv ごと素のシェル・agent 無し）
const (
	fgAgent = `"argv":["sh","-c","claude"],"status":{"app":"claude-code"},"foreground":{"name":"sh","argv":["sh","-c","claude"]}`
	fgShell = `"argv":["/bin/bash"],"status":null,"foreground":{"name":"bash","argv":["/bin/bash"]}`
)

// Chief of Staff はプロジェクトごとの指揮側の Space（herdr.space=andon-<slug>）に出る（ADR-0002 決めたこと 10）。
func TestStartsChiefOfStaff(t *testing.T) {
	f := newFake(t)
	rc, out, errs := runMain()
	if rc != 0 || errs != "" {
		t.Fatalf("rc=%d err=%q", rc, errs)
	}
	if !strings.Contains(out, "sample-site の Chief of Staff は t42（sample-site-cos・起動した）") {
		t.Errorf("out=%q", out)
	}
	// 最後に出た場所を「<Space 名> / <tab 名>」で出す（ADR-0002 決めたこと 14・17）。address は末尾に添えるだけ
	if !strings.HasSuffix(out, "andon open: 出た場所 sample-site / CoS（t42）\n") {
		t.Errorf("出た場所が最後に無い: out=%q", out)
	}
	// 出た場所の手前に次の1手の行（ADR-0053 決めたこと 14・受け入れ条件 A12）
	if !strings.HasSuffix(out, "andon open: 次: 出た場所の端末で Chief of Staff に話す。オーナー待ちは andon waiting list --project sample-site で出す\nandon open: 出た場所 sample-site / CoS（t42）\n") {
		t.Errorf("次の1手（andon waiting list）が出た場所の手前に無い: out=%q", out)
	}
	want := []string{
		"kanban root",
		"hc ls --json --label role=chief-of-staff --label project=sample-site",
		"hc templates --json",
		"hc run --json --bg --outlive-parent --no-notify --keep --name sample-site-cos --label role=chief-of-staff --label project=sample-site --label herdr.space=andon-sample-site --label herdr.tab=andon-sample-site-cos --cwd " + f.root + " chief-of-staff プロジェクト `sample-site` の Chief of Staff。",
		"kanban は `" + f.root + "/kanban`。",
		"kanban config set chief_of_staff=t42 | KANBAN_ROOT=" + f.root,
	}
	calls := f.calls()
	if len(calls) != len(want) {
		t.Fatalf("calls:\n%s", strings.Join(calls, "\n"))
	}
	for i := range want {
		if !strings.HasPrefix(calls[i], want[i]) {
			t.Errorf("call %d:\n got %q\nwant %q", i, calls[i], want[i])
		}
	}
	// skill はプロファイルの command が system prompt に足す（ADR-0001 決めたこと 3）
	if all := strings.Join(calls, "\n"); strings.Contains(all, "SKILL.md") || strings.Contains(all, "先に") {
		t.Errorf("最初のメッセージに「先に読む」の行が残る:\n%s", all)
	}
	if f.chief_of_staff() != "t42" {
		t.Errorf("chief_of_staff=%q", f.chief_of_staff())
	}
}

// 同時に2本打っても2人にしない: lock を持たれている間は数えずに待ち、外れたら数えて起動する（dispatcher.md §7.2 #10）
func TestWaitsForLock(t *testing.T) {
	f := newFake(t)
	unlock, err := flock.Lock(Lock("sample-site"))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int)
	go func() { rc, _, _ := runMain(); done <- rc }()
	time.Sleep(200 * time.Millisecond)
	if f.has("hc ls") {
		unlock()
		t.Fatalf("lock を持たれているのに数えた: %q", f.calls())
	}
	unlock()
	select {
	case rc := <-done:
		if rc != 0 || !f.has("hc run") {
			t.Fatalf("rc=%d calls=%q", rc, f.calls())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("lock が外れても終わらない")
	}
}

func TestUsesRunningOne(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
	t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+fgAgent+`,"labels":{"herdr.space":"andon-sample-site","herdr.tab":"andon-sample-site-cos"}}`)
	rc, out, errs := runMain()
	if rc != 0 || errs != "" || !strings.Contains(out, "t1（sample-site-cos・動いているものを使う）") || !strings.HasSuffix(out, "出た場所 sample-site / CoS（t1）\n") {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errs)
	}
	// 二重に起動しない。chief_of_staff が合っていれば書かない
	if f.has("hc run") || f.has("hc templates") || f.has("kanban config") {
		t.Errorf("calls=%q", f.calls())
	}
}

// その場の再開で戻った Chief of Staff（top-level の argv がシェル・ラベル resumed が hc get の pid と同じ・agent が Claude Code）は、
// 動いていると読んで使う。resumed が無いか pid と違う同じ形の端末は、確かめられないと言って止まる。前も素のシェルなら片付ける
// （ADR-0082 決めたこと 12・受け入れ条件 8）。
func TestResumedChiefOfStaff(t *testing.T) {
	const resumed = `"pid":4242,"argv":["/bin/bash"],"status":{"app":"claude-code"},"foreground":{"name":"claude","argv":["claude","--resume","x"]}`
	t.Run("使う", func(t *testing.T) {
		f := newFake(t)
		t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
		t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+resumed+`,"labels":{"resumed":"4242","herdr.space":"andon-sample-site","herdr.tab":"andon-sample-site-cos"}}`)
		rc, out, errs := runMain()
		if rc != 0 || errs != "" || !strings.Contains(out, "t1（sample-site-cos・動いているものを使う）") {
			t.Fatalf("rc=%d out=%q err=%q", rc, out, errs)
		}
		if f.has("hc run") || f.has("hc kill") || f.has("hc keep") {
			t.Errorf("その場で戻った端末を起動し直した: %q", f.calls())
		}
	})
	for name, labels := range map[string]string{
		"resumed が無い":       `{}`,
		"resumed が pid と違う": `{"resumed":"4241"}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
			t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+resumed+`,"labels":`+labels+`}`)
			rc, _, errs := runMain()
			if rc != exitFail || !strings.Contains(errs, "Claude Code が動いているか確かめられないので止まる") {
				t.Errorf("rc=%d err=%q", rc, errs)
			}
			if f.has("hc run") || f.has("hc kill") || f.has("hc keep") || f.has("kanban config") {
				t.Errorf("確かめられない端末に触った: %q", f.calls())
			}
		})
	}
	// レビュー 1 回目の指摘の入力: resumed が合い agent が Claude Code でも、前に出ているものが取れなければ使わない（変種: argv が空）
	for name, fg := range map[string]string{"前に出ているものが取れない": ``, "前に出ているものの argv が空": `,"foreground":{"name":"claude","argv":[]}`} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
			t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`","pid":4242,"argv":["/bin/bash"],"status":{"app":"claude-code"}`+fg+`,"labels":{"resumed":"4242"}}`)
			rc, out, errs := runMain()
			if rc != exitFail || strings.Contains(out, "動いているものを使う") {
				t.Errorf("rc=%d out=%q err=%q", rc, out, errs)
			}
			if f.has("hc run") || f.has("hc kill") || f.has("hc keep") || f.has("kanban config") {
				t.Errorf("確かめられない端末に触った: %q", f.calls())
			}
		})
	}
	// 再開の途中（agent の報告がまだ無い）は、hc kill を勧めずに待つよう言って止まる
	for name, term := range map[string]string{
		"resumed が合い agent がまだ無い": `"pid":4242,"argv":["/bin/bash"],"foreground":{"name":"claude","argv":["claude"]},"labels":{"resumed":"4242"}`,
		"前に再開の helper":            `"pid":4242,"argv":["/bin/bash"],"foreground":{"name":"herdr-core","argv":["/h/herdr-core","__resume","/s/r.json"]},"labels":{}`,
		"前に引数つきのシェル":              `"pid":4242,"argv":["/bin/bash"],"foreground":{"name":"bash","argv":["/bin/bash","-lic","x"]},"labels":{}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
			t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+term+`}`)
			rc, _, errs := runMain()
			if rc != exitFail || !strings.Contains(errs, "その場の再開の途中らしい") || strings.Contains(errs, "hc kill t1") {
				t.Errorf("rc=%d err=%q", rc, errs)
			}
			if f.has("hc run") || f.has("hc kill") || f.has("kanban config") {
				t.Errorf("再開の途中の端末に触った: %q", f.calls())
			}
		})
	}
	t.Run("前も素のシェルなら片付ける", func(t *testing.T) {
		f := newFake(t)
		t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
		t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`","pid":4242,"argv":["/bin/bash"],"status":{"app":"claude-code"},"foreground":{"name":"bash","argv":["/bin/bash"]},"labels":{"resumed":"4242"}}`)
		rc, _, errs := runMain()
		if rc != 0 || !f.has("hc kill t1") || !f.has("hc run") {
			t.Errorf("rc=%d err=%q calls=%q", rc, errs, f.calls())
		}
	})
}

func TestFixesChiefOfStaffAddress(t *testing.T) {
	f := newFake(t)
	f.setChiefOfStaff("t3") // 起き直す前の address
	t.Setenv("FAKE_LS", `{"terminals":[{"address":"t8"}]}`)
	t.Setenv("FAKE_GET", `{"address":"t8","name":"sample-site-cos","cwd":"`+f.root+`",`+fgAgent+`}`)
	if rc, _, errs := runMain(); rc != 0 || errs != "" {
		t.Fatalf("rc=%d err=%q", rc, errs)
	}
	if f.has("hc run") || f.chief_of_staff() != "t8" {
		t.Errorf("chief_of_staff=%q calls=%q", f.chief_of_staff(), f.calls())
	}
}

func TestTwoRunning(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"},{"address":"t2"}]}`)
	t.Setenv("FAKE_GET", `{"name":"sample-site-cos","cwd":"`+f.root+`",`+fgAgent+`}`)
	rc, _, errs := runMain()
	if rc != exitFail || !strings.Contains(errs, "Chief of Staff が 2 人いる: t1 t2") || f.has("hc run") || f.has("kanban config") {
		t.Errorf("rc=%d err=%q calls=%q", rc, errs, f.calls())
	}
}

func TestRunningOneDoesNotMatch(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_LS", `{"terminals":[{"address":"t9"}]}`)
	t.Setenv("FAKE_GET", `{"address":"t9","name":"sample-site-cos","cwd":"/elsewhere",`+fgAgent+`}`)
	rc, _, errs := runMain()
	if rc != exitFail || !strings.Contains(errs, "名前（sample-site-cos）か cwd（/elsewhere）が合わない") || f.has("kanban config") || f.chief_of_staff() != "t1" {
		t.Errorf("rc=%d err=%q calls=%q", rc, errs, f.calls())
	}
}

func TestNoTemplate(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_TPL", `{"templates":[{"name":"claude"}]}`)
	rc, _, errs := runMain()
	if rc != exitFail || !strings.Contains(errs, "プロファイル chief-of-staff の template が無い") || f.has("hc run") {
		t.Errorf("rc=%d err=%q", rc, errs)
	}
}

func TestNoLedger(t *testing.T) {
	newFake(t)
	t.Setenv("FAKE_ROOT", "")
	if rc, _, errs := runMain(); rc != exitFail || !strings.Contains(errs, "kanban が見つからない") {
		t.Errorf("rc=%d err=%q", rc, errs)
	}
}

func TestFirstMessageNotSent(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_RUN", `{"address":"t42","first_message":{"sent":false,"reason":"trust prompt"}}`)
	// hc run は template の本文（役目の文）を課題の文の前に足して届ける。手で送る案内も同じ文にする
	tpl := filepath.Join(os.Getenv("HOME"), ".config", "herdr-core", "templates", "chief-of-staff.md")
	if err := os.MkdirAll(filepath.Dir(tpl), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tpl, []byte("---\nname: chief-of-staff\ndescription: d\ncommand: claude\n---\n役目の1文目。\n役目の2文目。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rc, _, errs := runMain()
	msg := "プロジェクト `sample-site` の Chief of Staff。\nkanban は `" + filepath.Join(f.root, "kanban") + "`。"
	if rc != exitFirst || !strings.Contains(errs, "t42（sample-site-cos）に最初のメッセージが届いていない: trust prompt") ||
		!strings.Contains(errs, "App の sample-site / CoS で答えてから、次を送る: hc send t42 '役目の1文目。\n役目の2文目。\n\n"+msg+"'\n") {
		t.Errorf("rc=%d err=%q", rc, errs)
	}
	// hc run に渡す課題の文は今までどおり（本文は hc が足す）
	if !f.has("hc run ") || strings.Contains(strings.Join(f.calls(), "\n"), "役目の1文目") {
		t.Errorf("calls=%q", f.calls())
	}
	// 起きた端末は kanban に載せる（起き直さずに画面に答えればよい）
	if f.chief_of_staff() != "t42" {
		t.Errorf("chief_of_staff=%q", f.chief_of_staff())
	}
}

func TestRunningOneWithoutLabels(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
	t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+fgAgent+`}`)
	rc, out, _ := runMain()
	// ラベルより前に起きた端末: 付け直さず、App の Space に無いと言う（嘘の場所を出さない）
	if rc != 0 || strings.Contains(out, "sample-site / CoS") || !strings.Contains(out, "出た場所 App の Space の外") || f.has("hc label") {
		t.Errorf("rc=%d out=%q calls=%q", rc, out, f.calls())
	}
}

func TestNeverAttaches(t *testing.T) {
	for _, run := range []string{`{"address":"t42","first_message":{"sent":true}}`, `{"address":"t42","first_message":{"sent":false,"reason":"trust prompt"}}`} {
		f := newFake(t)
		t.Setenv("FAKE_RUN", run)
		runMain()
		if f.has("hc attach") {
			t.Errorf("hc attach を打った: %q", f.calls())
		}
	}
}

func TestShellChiefOfStaffIsReplaced(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
	t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+fgShell+`}`)
	rc, out, errs := runMain()
	if rc != 0 || errs != "" || !strings.Contains(out, "t1 は Chief of Staff のラベルのまま中身がシェルに替わっていた") || !strings.Contains(out, "t42（sample-site-cos・起動した）") {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errs)
	}
	calls := strings.Join(f.calls(), "\n")
	if !strings.Contains(calls, "hc keep t1 --off\nhc kill t1\nhc rm t1\n") || !f.has("hc run") || f.has("hc send") || f.chief_of_staff() != "t42" {
		t.Errorf("chief_of_staff=%q calls:\n%s", f.chief_of_staff(), calls)
	}
}

func TestShellChiefOfStaffNotCounted(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"},{"address":"t2"}]}`)
	t.Setenv("FAKE_GET_t1", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+fgShell+`}`)
	t.Setenv("FAKE_GET_t2", `{"address":"t2","name":"sample-site-cos","cwd":"`+f.root+`",`+fgAgent+`}`)
	rc, out, errs := runMain()
	if rc != 0 || errs != "" || !strings.Contains(out, "t2（sample-site-cos・動いているものを使う）") {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errs)
	}
	if !f.has("hc kill t1") || f.has("hc kill t2") || f.has("hc run") || f.chief_of_staff() != "t2" {
		t.Errorf("chief_of_staff=%q calls=%q", f.chief_of_staff(), f.calls())
	}
}

// 前に出ているものが取れないあいだは読み直し、上限まで取れなければ使わず・起動せず・片付けず止まる（動いているかを確かめられない）。
// どちらも時刻で決めない: 読み直しは2回目の答えで終わり（上限は届かない天井）、止まるほうは上限 0 で1回読んで終わる。
func TestChiefOfStaffForegroundUnknown(t *testing.T) {
	unknown := func(f *fake) string {
		return `{"address":"t1","name":"sample-site-cos","cwd":"` + f.root + `","argv":["/bin/bash"],"foreground":null}`
	}
	gets := func(f *fake) int {
		n := 0
		for _, c := range f.calls() {
			if strings.HasPrefix(c, "hc get t1") {
				n++
			}
		}
		return n
	}
	t.Run("読み直す", func(t *testing.T) {
		f := newFake(t)
		spawn.SettleWait = time.Minute
		t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
		t.Setenv("FAKE_GET1", unknown(f))
		t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+fgAgent+`}`)
		rc, out, errs := runMain()
		if rc != 0 || errs != "" || !strings.Contains(out, "t1（sample-site-cos・動いているものを使う）") || f.has("hc run") || f.has("hc kill") {
			t.Errorf("rc=%d out=%q err=%q calls=%q", rc, out, errs, f.calls())
		}
		if n := gets(f); n != 2 {
			t.Errorf("取れないあいだ読み直して、取れたら止めていない: hc get %d 回", n)
		}
	})
	t.Run("上限まで取れない", func(t *testing.T) {
		f := newFake(t)
		spawn.SettleWait = 0
		t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
		t.Setenv("FAKE_GET", unknown(f))
		rc, _, errs := runMain()
		if rc != exitFail || !strings.Contains(errs, "確かめられないので止まる") || f.has("hc run") || f.has("hc kill") || f.has("kanban config") {
			t.Errorf("rc=%d err=%q calls=%q", rc, errs, f.calls())
		}
		if n := gets(f); n != 1 {
			t.Errorf("上限 0 で読み直した: hc get %d 回", n)
		}
	})
}

func TestHumanShellChiefOfStaffKept(t *testing.T) {
	for _, term := range []string{
		`"argv":["sh","-c","claude"],"status":null,"foreground":{"name":"bash","argv":["/bin/bash"]}`,
		`"argv":["/bin/bash"],"status":null,"foreground":{"name":"vim","argv":["vim","notes.md"]}`,
	} {
		f := newFake(t)
		t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
		t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+term+`}`)
		rc, _, errs := runMain()
		if rc != exitFail || !strings.Contains(errs, "Claude Code が動いているか確かめられないので止まる") {
			t.Errorf("%s: rc=%d err=%q", term, rc, errs)
		}
		if f.has("hc keep") || f.has("hc kill") || f.has("hc rm") || f.has("hc run") || f.has("kanban config") || f.chief_of_staff() != "t1" {
			t.Errorf("%s: オーナーの端末に触った・kanban を書いた: %q", term, f.calls())
		}
	}
}

func TestNonAgentChiefOfStaffNotUsed(t *testing.T) {
	for _, term := range []string{
		`"argv":["sh","-c","claude"],"status":null,"foreground":{"name":"vim","argv":["/usr/bin/vim"]}`,
		`"argv":["sh","-c","claude"],"status":{"app":"codex"},"foreground":{"name":"sh","argv":["sh","-c","claude"]}`,
	} {
		f := newFake(t)
		f.setChiefOfStaff("t3")
		t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
		t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+term+`}`)
		rc, out, errs := runMain()
		if rc != exitFail || strings.Contains(out, "動いているものを使う") || f.chief_of_staff() != "t3" || f.has("hc kill") || f.has("hc rm") || f.has("hc run") || f.has("kanban config") {
			t.Errorf("%s: rc=%d out=%q err=%q calls=%q", term, rc, out, errs, f.calls())
		}
	}
}

func TestChiefOfStaffAgentAppearsLater(t *testing.T) {
	f := newFake(t)
	spawn.SettleWait = time.Minute // 2回目の答えで終わる。上限は届かない天井（偽の hc の起動が遅くても、時刻で読み直しを打ち切らない）
	t.Setenv("FAKE_LS", `{"terminals":[{"address":"t1"}]}`)
	t.Setenv("FAKE_GET1", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`","argv":["sh","-c","claude"],"status":null,"foreground":{"name":"sh","argv":["sh","-c","claude"]}}`)
	t.Setenv("FAKE_GET", `{"address":"t1","name":"sample-site-cos","cwd":"`+f.root+`",`+fgAgent+`}`)
	rc, out, errs := runMain()
	if rc != 0 || errs != "" || !strings.Contains(out, "t1（sample-site-cos・動いているものを使う）") || f.has("hc run") || f.has("hc kill") {
		t.Errorf("rc=%d out=%q err=%q calls=%q", rc, out, errs, f.calls())
	}
}

// cosLaunch は kanban の chief-of-staff/launches.jsonl の行を読む（1行1件）。
func (f *fake) cosLaunch() []map[string]any {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.root, "kanban", "chief-of-staff", "launches.jsonl"))
	if err != nil {
		f.t.Fatal(err)
	}
	var recs []map[string]any
	for _, ln := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		var r map[string]any
		if err := json.Unmarshal([]byte(ln), &r); err != nil {
			f.t.Fatalf("起動の記録が読めない: %v: %q", err, ln)
		}
		recs = append(recs, r)
	}
	return recs
}

const cosCommand = `s=$(andon issue session); env CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 claude --model opus ${s:+--session-id \"$s\"}`

// template がラベル session を読むなら、Chief of Staff にもセッションの id を決めてラベルに載せ、起動の記録の session に書く
// （日ごとの使用量を Chief of Staff のセッションの記録から引けるように）
func TestChiefOfStaffSession(t *testing.T) {
	f := newFake(t)
	t.Setenv("FAKE_TPL", `{"templates":[{"name":"claude"},{"name":"chief-of-staff","command":"`+cosCommand+`"}]}`)
	if rc, _, errs := runMain(); rc != 0 || errs != "" {
		t.Fatalf("rc=%d err=%q", rc, errs)
	}
	var label string
	for _, c := range f.calls() {
		if strings.HasPrefix(c, "hc run ") {
			_, after, ok := strings.Cut(c, " --label session=")
			if !ok {
				t.Fatalf("hc run にラベル session が無い: %q", c)
			}
			label, _, _ = strings.Cut(after, " ")
		}
	}
	if !spawn.SessionRe.MatchString(label) {
		t.Fatalf("ラベル session の形が違う: %q", label)
	}
	recs := f.cosLaunch()
	if len(recs) != 1 || recs[0]["session"] != label || recs[0]["role"] != "chief-of-staff" || recs[0]["issue"] != nil || recs[0]["terminal"] != "t42" {
		t.Errorf("起動の記録の session がラベルと合わない: label=%q recs=%v", label, recs)
	}
	// 起動するたびに新しい id（同じ id を2つのセッションに使わない）
	f.setChiefOfStaff("t1")
	if rc, _, errs := runMain(); rc != 0 || errs != "" {
		t.Fatalf("2回目: rc=%d err=%q", rc, errs)
	}
	if recs := f.cosLaunch(); len(recs) != 2 || recs[1]["session"] == recs[0]["session"] || !spawn.SessionRe.MatchString(recs[1]["session"].(string)) {
		t.Errorf("2回目の起動の session: %v", recs)
	}
}

// template がラベル session を読まない（前のバージョンの生成物・templates.local の上書き）なら、id を決めない。
// claude は別の id で始まるので、起動の記録に書くと別のセッションを指す。ラベルも付けず、session は null のまま
func TestChiefOfStaffSessionNotReadByTemplate(t *testing.T) {
	for _, cmd := range []string{
		"env CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 claude --model opus",
		"s=$(andon issue session); claude --model opus", // 読むが --session-id に渡さない
		"",
	} {
		f := newFake(t)
		t.Setenv("FAKE_TPL", `{"templates":[{"name":"chief-of-staff","command":"`+cmd+`"}]}`)
		if rc, _, errs := runMain(); rc != 0 || errs != "" {
			t.Fatalf("%q: rc=%d err=%q", cmd, rc, errs)
		}
		if f.has("hc run") && strings.Contains(strings.Join(f.calls(), "\n"), "--label session=") {
			t.Errorf("%q: ラベルを読まない template なのに session を付けた: %q", cmd, f.calls())
		}
		if recs := f.cosLaunch(); len(recs) != 1 || recs[0]["session"] != nil {
			t.Errorf("%q: 起動の記録の session が null でない: %v", cmd, recs)
		}
	}
}

// パッケージの template（package/templates/chief-of-staff.md）の command は、ラベル session を読んで --session-id に渡す
func TestPackageTemplateReadsSession(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "package", "templates", "chief-of-staff.md"))
	if err != nil {
		t.Fatal(err)
	}
	var command string
	for _, ln := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(ln, "command: "); ok {
			command = v
		}
	}
	if !ReadsSession(command) {
		t.Errorf("chief-of-staff の template の command がラベル session を読まない: %q", command)
	}
	// 起動行の頭で再開の合図を出す（ADR-0082 決めたこと 6）
	if !strings.HasPrefix(command, ArmHead) {
		t.Errorf("chief-of-staff の template の command の頭が %q でない: %q", ArmHead, command)
	}
	if ReadsSession("claude --model opus") {
		t.Error("ReadsSession が読まない command を読むと言う")
	}
}

// 語が含まれるだけの command（引用・コメント・別の command の中）は、claude に --session-id が渡らないので読むと言わない
func TestReadsSessionOnlyThePackageShape(t *testing.T) {
	tail := ` ${s:+--session-id "$s"}`
	for _, c := range []struct {
		cmd  string
		want bool
	}{
		{`s=$(andon issue session); env $(andon otel env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 claude --model opus` + tail, true},
		{`echo 'andon issue session --session-id'; claude --model opus`, false},                       // レビューの指摘の入力
		{`echo 's=$(andon issue session); claude` + tail + `'`, false},                                // 全体が引用の中
		{`s=$(andon issue session); claude --model opus # ` + tail[1:], false},                        // 末尾がコメント
		{`s=$(andon issue session); echo claude; claude --model opus` + tail, false},                  // 2つ目の command
		{`s=$(andon issue session); claude --model opus && true` + tail, false},                       // 区切りのあと
		{`s=$(andon issue session); echo "claude --model opus` + tail + `"`, false},                   // 二重引用の中
		{`s=$(andon issue session); env CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 codex` + tail, false}, // claude を打たない
		{`s=$(andon issue session);  claude` + tail + ` --model opus`, false},                         // 末尾でない
		{`x=1; s=$(andon issue session); claude` + tail, false},                                       // 頭でない
		{`s=$(andon issue session); claude --model opus \` + "\n" + `  --x` + tail, false},            // 行の継ぎ
		// 実行ファイルの位置の語が claude でないもの（レビュー 2 回目の指摘の入力と変種）
		{`s=$(andon issue session); echo claude` + tail, false},
		{`s=$(andon issue session); true claude` + tail, false},
		{`s=$(andon issue session); env echo claude` + tail, false},
		{`s=$(andon issue session); env FOO=1 sh claude` + tail, false},
		{`s=$(andon issue session); env $(andon otel env) nice claude` + tail, false},
		{`s=$(andon issue session); $(andon otel env) claude` + tail, false}, // env の外の置き換えは実行ファイルになりうる
		{`s=$(andon issue session); env $(echo echo) claude` + tail, false},  // 知らない置き換え
		{`s=$(andon issue session); env $(andon otel env) claudex` + tail, false},
		// 置き換えの印そのものを書いたもの（レビュー 3 回目の指摘の入力と変種）
		{`s=$(andon issue session); env @subst@ claude --model opus` + tail, false},
		{"s=$(andon issue session); env \x00 claude --model opus" + tail, false},
		{"s=$(andon issue session); env $(andon otel env) \x00 claude" + tail, false},
		{`s=$(andon issue session); env $(andon otel env)claude` + tail, false}, // 置き換えと語がくっつく
		{`s=$(andon issue session); env $(andon otel env) $(andon tools env) claude` + tail, true},
		{`s=$(andon issue session); FOO=1 claude --model opus` + tail, true},
		{`s=$(andon issue session); claude --model opus` + tail, true},
		// 頭の再開の合図の句（ADR-0082 決めたこと 6）は1つだけ許す
		{`andon terminal arm; s=$(andon issue session); claude --model opus` + tail, true},
		{`andon terminal arm; andon terminal arm; s=$(andon issue session); claude --model opus` + tail, false},
		{`andon terminal arm;s=$(andon issue session); claude --model opus` + tail, false},
		{`andon terminal arm && s=$(andon issue session); claude --model opus` + tail, false},
		{`echo x; s=$(andon issue session); claude --model opus` + tail, false},
		// claude のすぐ後ろの Remote Control の引数（ADR-0095 決めたこと 7・受け入れ条件 5）は1つだけ許し、ほかの所とほかの置き換えは断る
		{`s=$(andon issue session); env $(andon otel env) claude $(andon terminal remote) --model opus` + tail, true},
		{`s=$(andon issue session); claude $(andon terminal remote)` + tail, true},
		{`s=$(andon issue session); claude $(andon terminal remote) $(andon terminal remote) --model opus` + tail, false},
		{`s=$(andon issue session); claude --model opus $(andon terminal remote)` + tail, false},
		{`s=$(andon issue session); claude --model $(andon terminal remote) opus` + tail, false},
		{`s=$(andon issue session); claude$(andon terminal remote) --model opus` + tail, false},
		{`s=$(andon issue session); claude $(andon terminal remote)--model opus` + tail, false},
		{`s=$(andon issue session); claude x$(andon terminal remote) --model opus` + tail, false},
		{`s=$(andon issue session); $(andon terminal remote) claude --model opus` + tail, false},
		{`s=$(andon issue session); env $(andon terminal remote) claude --model opus` + tail, false},
		{`s=$(andon issue session); echo claude $(andon terminal remote)` + tail, false},
		// claude の前の変数の値に置いたもの（レビューの指摘の入力と変種）。env に渡すと、出力が語で割れて別の command が走る
		{`s=$(andon issue session); FOO=$(andon terminal remote) claude --model opus` + tail, false},
		{`s=$(andon issue session); env FOO=$(andon terminal remote) claude --model opus` + tail, false},
		{`s=$(andon issue session); FOO=$(andon terminal remote) claude $(andon terminal remote) --model opus` + tail, false},
		{`s=$(andon issue session); env FOO=x$(andon terminal remote)y claude --model opus` + tail, false},
		{`s=$(andon issue session); env FOO=$(andon otel env) claude --model opus` + tail, false},
		{`s=$(andon issue session); FOO=$(andon tools env) claude --model opus` + tail, false},
		{`s=$(andon issue session); claude $(andon terminal arm) --model opus` + tail, false},
		{`s=$(andon issue session); claude $(andon  terminal remote) --model opus` + tail, false},
		{`s=$(andon issue session); claude $(andon otel env) --model opus` + tail, false},
		{`s=$(andon issue session); claude $(andon terminal remote) $(andon tools env)` + tail, false},
		{`s=$(andon issue session); claude "$(andon terminal remote)" --model opus` + tail, false},
		{"s=$(andon issue session); claude \x01 --model opus" + tail, false},
	} {
		if got := ReadsSession(c.cmd); got != c.want {
			t.Errorf("ReadsSession(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}
