package issue

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/gate"
)

const headA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const headB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func run(name string, status, conclusion string) gate.CheckItem {
	return gate.CheckItem{Typename: "CheckRun", Name: name, Status: status, Conclusion: conclusion}
}

// fakeWait は読みの並び views を順に返す（尽きたら最後を返し続ける）待ち。時計は sleep で進む。
func fakeWait(views []checksView, errs []error) (*checksWait, *int) {
	t := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	reads := 0
	w := &checksWait{
		head:   headA,
		now:    func() time.Time { return t },
		sleep:  func(d time.Duration) { t = t.Add(d) },
		appear: 90 * time.Second,
		every:  15 * time.Second,
		limit:  10 * time.Minute,
		tries:  3,
	}
	w.view = func() (checksView, error) {
		i := min(reads, len(views)-1)
		reads++
		if i < len(errs) && errs[i] != nil {
			return checksView{}, errs[i]
		}
		return views[i], nil
	}
	return w, &reads
}

func open(head string, items ...gate.CheckItem) checksView {
	return checksView{State: "OPEN", Head: head, Rollup: items}
}

func TestChecksWait(t *testing.T) {
	gateMark := gate.CheckItem{Typename: "StatusContext", Context: gate.GateContext, State: "PENDING"}
	cases := []struct {
		name  string
		views []checksView
		errs  []error
		code  int
		line  string
		reads int // 0 なら見ない
	}{
		{name: "PR を出した直後で checks がまだ出ない: 出揃って通るまで待つ",
			views: []checksView{open(headA), open(headA), open(headA, run("go", "QUEUED", "")),
				open(headA, run("go", "IN_PROGRESS", ""), run("tests", "QUEUED", "")),
				open(headA, run("go", "COMPLETED", "SUCCESS"), run("tests", "IN_PROGRESS", "")),
				open(headA, run("go", "COMPLETED", "SUCCESS"), run("tests", "COMPLETED", "SUCCESS"))},
			code: 0, line: "通った（go・tests）", reads: 7},
		{name: "checks の無い repo: 待っても出なければ checks が無い",
			views: []checksView{open(headA)}, code: exitChecksNone, line: "checks が無い", reads: 7},
		{name: "gate の印だけでは checks が無い（印は数えない）",
			views: []checksView{open(headA, gateMark)}, code: exitChecksNone, line: "checks が無い"},
		{name: "先に出た checks だけが通っても、待ち始めから 90 秒は通ったと言わない",
			views: []checksView{open(headA, run("go", "COMPLETED", "SUCCESS")), open(headA, run("go", "COMPLETED", "SUCCESS")),
				open(headA, run("go", "COMPLETED", "SUCCESS"), run("tests", "QUEUED", "")),
				open(headA, run("go", "COMPLETED", "SUCCESS"), run("tests", "COMPLETED", "FAILURE"))},
			code: 1, line: "落ちた（tests）"},
		{name: "落ちたは 90 秒を待たずにすぐ返す",
			views: []checksView{open(headA, run("go", "COMPLETED", "FAILURE"), run("tests", "IN_PROGRESS", ""))},
			code:  1, line: "落ちた（go）", reads: 1},
		{name: "結論の決まらない checks は通ったと言わない",
			views: []checksView{open(headA, run("go", "COMPLETED", "ACTION_REQUIRED"))}, code: 1, line: "通ったと言えない"},
		{name: "PR の head が HEAD に追いつくのを待ち、古い head の checks で返らない",
			views: []checksView{open(headB, run("go", "COMPLETED", "FAILURE")), open(headB, run("go", "COMPLETED", "FAILURE")),
				open(headA, run("go", "QUEUED", "")), open(headA, run("go", "COMPLETED", "SUCCESS"))},
			code: 0, line: "通った（go）"},
		{name: "PR の head が追いつかなければ読めないとして返す",
			views: []checksView{open(headB, run("go", "COMPLETED", "SUCCESS"))}, code: exitChecksUnread, line: "追いつかない"},
		{name: "PR の head が 89 秒遅れて追いついた直後に先の checks だけが通っても、追いついてから 90 秒は通ったと言わない",
			views: []checksView{open(headB), open(headB), open(headB), open(headB), open(headB), open(headB),
				open(headA, run("go", "COMPLETED", "SUCCESS")), open(headA, run("go", "COMPLETED", "SUCCESS"), run("tests", "QUEUED", "")),
				open(headA, run("go", "COMPLETED", "SUCCESS"), run("tests", "COMPLETED", "FAILURE"))},
			code: 1, line: "落ちた（tests）"},
		{name: "PR の head が遅れて追いついた直後に checks が無くても、追いついてから 90 秒は無いと言わない",
			views: []checksView{open(headB), open(headB), open(headB), open(headB), open(headB), open(headB),
				open(headA), open(headA), open(headA, run("go", "QUEUED", "")), open(headA, run("go", "COMPLETED", "SUCCESS"))},
			code: 0, line: "通った（go）", reads: 13},
		{name: "追いついたあとで head が離れて追いつき直したら、追いつき直してから 90 秒は通ったと言わない",
			views: []checksView{open(headA), open(headA), open(headA), open(headA), open(headA), open(headB),
				open(headA, run("go", "COMPLETED", "SUCCESS")), open(headA, run("go", "COMPLETED", "SUCCESS"), run("tests", "COMPLETED", "FAILURE"))},
			code: 1, line: "落ちた（tests）"},
		{name: "閉じた PR は待たない",
			views: []checksView{{State: "CLOSED", Head: headA}}, code: exitChecksUnread, line: "CLOSED", reads: 1},
		{name: "続けて読めないのが上限に届くまでは読み直す",
			views: []checksView{{}, {}, open(headA, run("go", "COMPLETED", "SUCCESS"))},
			errs:  []error{errors.New("x"), errors.New("y")}, code: 0, line: "通った"},
		{name: "続けて読めなければ読めないとして返す",
			views: []checksView{{}}, errs: []error{errors.New("x"), errors.New("y"), errors.New("z")}, code: exitChecksUnread, line: "3 回続けて", reads: 3},
		{name: "上限を過ぎたら終わっていない checks の名前を添えて返す",
			views: []checksView{open(headA, run("go", "COMPLETED", "SUCCESS"), run("tests", "IN_PROGRESS", ""))},
			code:  exitChecksTimeout, line: "まだ終わらない（tests）"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, reads := fakeWait(c.views, c.errs)
			code, line := w.run()
			if code != c.code || !strings.Contains(line, c.line) {
				t.Fatalf("got %d %q, want %d %q", code, line, c.code, c.line)
			}
			if c.reads != 0 && *reads != c.reads {
				t.Fatalf("読んだ回数 %d, want %d", *reads, c.reads)
			}
		})
	}
}

// --timeout 1（60 秒）は出揃いの待ち（90 秒）より短い。待ちを上限で切るので、通った PR は上限を過ぎたでなく通ったで返る。
func TestChecksWaitShortLimit(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		view checksView
		code int
		line string
	}{
		{open(headA, run("go", "COMPLETED", "SUCCESS")), 0, "通った（go）"},
		{open(headA), exitChecksNone, "checks が無い"},
	} {
		w := newChecksWait(func() (checksView, error) { return c.view, nil }, headA, time.Minute,
			func() time.Time { return now }, func(d time.Duration) { now = now.Add(d) })
		if code, line := w.run(); code != c.code || !strings.Contains(line, c.line) {
			t.Fatalf("got %d %q, want %d %q", code, line, c.code, c.line)
		}
	}
}

func TestParseChecksArgs(t *testing.T) {
	if d, err := parseChecksArgs(nil); err != nil || d != time.Hour {
		t.Fatalf("既定: %v %v", d, err)
	}
	if d, err := parseChecksArgs([]string{"--timeout", "5"}); err != nil || d != 5*time.Minute {
		t.Fatalf("--timeout 5: %v %v", d, err)
	}
	for _, a := range [][]string{{"--timeout"}, {"--timeout", "0"}, {"--timeout", "5x"}, {"--timeout", "-1"}, {"x"}, {"--timeout", "5", "x"}} {
		if _, err := parseChecksArgs(a); !errors.Is(err, errUsage) {
			t.Fatalf("%q を断らない", a)
		}
	}
}

// 葉を通して打つ: report.json の pr を gh pr view で読み、1 行と終了コードで返す。
func TestChecksLeaf(t *testing.T) {
	f := newFixture(t)
	f.task["repo"] = "github.com/example/app"
	gh, err := exec.LookPath("gh")
	if err != nil {
		t.Fatal(err)
	}
	// 偽の gh: pr view の引数を控え、答えの並び view-<n>.json を順に返す（尽きたら最後）
	os.WriteFile(gh, []byte(`#!/bin/sh
echo "$@" >> "$FAKE_ROOT/gh-args"
n=$(cat "$FAKE_ROOT/n" 2>/dev/null || echo 1)
[ -f "$FAKE_ROOT/view-$n.json" ] && echo $((n + 1)) > "$FAKE_ROOT/n" || n=$((n - 1))
cat "$FAKE_ROOT/view-$n.json"
`), 0o755)
	appear, every := checksAppear, checksEvery
	checksAppear, checksEvery = 40*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { checksAppear, checksEvery = appear, every })
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	f.write("kanban/issues/T-0001/library/report.json", f.report)
	leafRun := func(views ...string) (int, string, string) {
		os.Remove(filepath.Join(f.root, "n"))
		os.Remove(filepath.Join(f.root, "gh-args"))
		for i, v := range views {
			f.write("view-"+string(rune('1'+i))+".json", v)
		}
		os.Remove(filepath.Join(f.root, "view-"+string(rune('1'+len(views)))+".json"))
		var out, errb bytes.Buffer
		rc := Main([]string{"checks", "T-0001"}, strings.NewReader(""), &out, &errb)
		return rc, out.String(), errb.String()
	}
	none := js(map[string]any{"state": "OPEN", "headRefOid": f.head, "statusCheckRollup": []any{}})
	pass := js(map[string]any{"state": "OPEN", "headRefOid": f.head, "statusCheckRollup": []any{
		map[string]any{"__typename": "CheckRun", "name": "go", "status": "COMPLETED", "conclusion": "SUCCESS"}}})
	fail := js(map[string]any{"state": "OPEN", "headRefOid": f.head, "statusCheckRollup": []any{
		map[string]any{"__typename": "CheckRun", "name": "tests", "status": "COMPLETED", "conclusion": "FAILURE"}}})

	if rc, out, _ := leafRun(none, pass); rc != 0 || out != "T-0001 checks: 通った（go）。commit "+f.head[:12]+"\n" {
		t.Fatalf("通った: %d %q", rc, out)
	}
	if b, _ := os.ReadFile(filepath.Join(f.root, "gh-args")); !strings.HasPrefix(string(b), "pr view https://github.com/example/app/pull/7 --json state,headRefOid,statusCheckRollup\n") {
		t.Fatalf("gh の引数: %q", b)
	}
	if rc, out, _ := leafRun(fail); rc != 1 || !strings.Contains(out, "落ちた（tests）") {
		t.Fatalf("落ちた: %d %q", rc, out)
	}
	if rc, out, _ := leafRun(none); rc != exitChecksNone || !strings.Contains(out, "checks が無い") {
		t.Fatalf("checks が無い: %d %q", rc, out)
	}
	f.write("kanban/issues/T-0001/library/report.json", `{"commit": "`+f.head+`"}`)
	if rc, out, errs := leafRun(pass); rc != exitChecksUnread || out != "" || !strings.Contains(errs, "report.json に pr が無い") {
		t.Fatalf("pr が無い: %d %q %q", rc, out, errs)
	}
	// 課題そのものが読めない（kanban show が落ちる）誤りも、落ちたの 1 と取り違えない
	var unread bytes.Buffer
	if rc := Main([]string{"checks", "T-0009"}, strings.NewReader(""), &bytes.Buffer{}, &unread); rc != exitChecksUnread || !strings.HasPrefix(unread.String(), "andon issue checks: ") {
		t.Fatalf("読めない誤りを落ちたの 1 と取り違える: %d %q", rc, unread.String())
	}
	var errb bytes.Buffer
	if rc := Main([]string{"checks", "T-0001", "--timeout"}, strings.NewReader(""), &bytes.Buffer{}, &errb); rc != exitUsage {
		t.Fatalf("使い方の誤り: %d", rc)
	}
}
