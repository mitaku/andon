package issue

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/ledger/ledgertest"
)

// stop-check の判定（contract.md §9）。kanban の CLI は ready と同じ偽物。log は doing に入った行から始める。
// 控え（XDG_STATE_HOME）は同じテストの中で引き継ぐ。
func (f *fixture) stopCheck(log ...map[string]any) string {
	return f.stopCheckIn(`{"stop_hook_active":false}`, log...)
}

// stopCheckIn は Stop の入力を in にして回す。hc は読まない（HC_TERMINAL_ID を空にする）。hc を読ませるのは stopCheckHC。
func (f *fixture) stopCheckIn(in string, log ...map[string]any) string {
	f.t.Setenv("HC_TERMINAL_ID", "")
	return f.runStopCheck(in, log...)
}

func (f *fixture) runStopCheck(in string, log ...map[string]any) string {
	if !f.state {
		f.t.Setenv("XDG_STATE_HOME", f.t.TempDir())
		f.state = true
	}
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	list := []any{f.task}
	rows := []string{js(map[string]any{"at": "2026-11-20T00:00:00Z", "by": "terminal:t9", "id": "T-0001", "change": map[string]any{"status": "doing"}})}
	if f.reviewer != nil {
		list = append(list, f.reviewer)
		rows = append(rows, js(map[string]any{"at": "2026-11-20T00:00:00Z", "by": f.by, "id": "T-0002", "change": map[string]any{"add": "review"}}))
		if f.findings != "" {
			f.write("kanban/issues/T-0002/library/findings.json", `{"commit": "`+f.findings+`", "findings": []}`)
		}
	}
	for _, r := range log {
		rows = append(rows, js(r))
	}
	f.write("list.json", js(list))
	f.write("kanban/log.jsonl", ledgertest.Log(f.t, rows...))
	if f.report != "" {
		f.write("kanban/issues/T-0001/library/report.json", f.report)
	}
	var out, errb bytes.Buffer
	if rc := stopCheck([]string{"T-0001"}, strings.NewReader(in), &out, &errb); rc != 0 {
		f.t.Fatalf("rc=%d stderr=%s", rc, errb.String())
	}
	return out.String()
}

func blocked(out string) bool { return strings.Contains(out, `"decision":"block"`) }

func q(n int, status string) map[string]any {
	return map[string]any{"at": "2026-11-20T00:00:00Z", "by": "terminal:t9", "id": "T-0001", "change": map[string]any{"question": n, "status": status}}
}

func TestStopCheckBlocksDoingWithoutReport(t *testing.T) {
	f := newFixture(t)
	f.reviewer, f.report = nil, ""
	if !blocked(f.stopCheck()) {
		t.Fatal("doing で報告も問いも無いのに止めなかった")
	}
}

func TestStopCheckPassesReview(t *testing.T) {
	f := newFixture(t)
	f.task["status"] = "review"
	f.reviewer, f.report = nil, ""
	if out := f.stopCheck(); out != "" {
		t.Fatalf("status が review なのに止めた: %s", out)
	}
}

func TestStopCheckOpenQuestion(t *testing.T) {
	f := newFixture(t)
	f.reviewer, f.report = nil, ""
	if out := f.stopCheck(q(1, "open")); out != "" {
		t.Fatalf("問いを書いたターンを止めた: %s", out)
	}
	var out, errb bytes.Buffer
	stopCheck([]string{"T-0001"}, strings.NewReader(`{}`), &out, &errb)
	if out.String() != "" {
		t.Fatalf("問いが開いたまま待つターンを止めた: %s", out.String())
	}
	if !blocked(f.stopCheck(q(1, "open"), q(1, "answered"))) {
		t.Fatal("答えが届いたのに止めなかった")
	}
}

func TestStopCheckReviewRequested(t *testing.T) {
	f := newFixture(t)
	f.report = `{"commit": "` + f.head + `", "pr": "https://github.com/example/app/pull/7", "review_request": {"round": 1, "limit": 2, "commit": "` + f.head + `", "previous": null, "reviewer": "codex-review", "extra": false}}`
	for name, set := range map[string]func(){
		"レビュアー無し":     func() { f.reviewer = nil },
		"findings 無し": func() { f.findings = "" },
		"古い commit":   func() { f.findings = other },
	} {
		f.reviewer = map[string]any{"id": "T-0002", "parent": "T-0001", "status": "review", "profile": "codex-review", "updated": "2026-11-05T00:00:00Z"}
		f.findings = f.head
		set()
		if out := f.stopCheck(); out != "" {
			t.Errorf("%s: レビュー待ちのターンを止めた: %s", name, out)
		}
	}
	f.reviewer = map[string]any{"id": "T-0002", "parent": "T-0001", "status": "review", "profile": "codex-review", "updated": "2026-11-05T00:00:00Z"}
	f.findings = f.head
	if !blocked(f.stopCheck()) {
		t.Fatal("レビューが届いたのに止めなかった")
	}
}

// Chief Engineer の課題（profile chief-engineer）は、報告も問いも無いターンでも止めない（ADR-0009 決めたこと 10）。ほかの profile は今のまま。
func TestStopCheckPassesChiefEngineer(t *testing.T) {
	f := newFixture(t)
	f.reviewer, f.report = nil, ""
	f.task["profile"] = "chief-engineer"
	for i := 0; i < 2; i++ {
		if out := f.stopCheck(); out != "" {
			t.Fatalf("Chief Engineer の課題を止めた（%d 回目）: %s", i+1, out)
		}
	}
	for _, p := range []string{"claude", "codex", "codex-review"} {
		f.task["profile"] = p
		if !blocked(f.stopCheck()) {
			t.Errorf("profile %s の doing の課題を止めなかった", p)
		}
	}
}

// 裏の仕事の終わりを待つだけのターン（contract.md §9）。トランスクリプトの行は Claude Code が書く形を写したもの
// （裏の Bash の起動・裏のサブエージェントの起動・知らせの待ち行列・知らせを渡した user の行）。
func bgBash(id, at string) map[string]any {
	return map[string]any{"type": "user", "timestamp": at, "isSidechain": false,
		"message":       map[string]any{"role": "user", "content": []any{map[string]any{"tool_use_id": "toolu_" + id, "type": "tool_result", "content": "Command running in background with ID: " + id + ". Output is being written to: /tmp/x/tasks/" + id + ".output"}}},
		"toolUseResult": map[string]any{"stdout": "", "stderr": "", "interrupted": false, "isImage": false, "noOutputExpected": false, "backgroundTaskId": id, "backgroundOutputPath": "/tmp/x/tasks/" + id + ".output"}}
}

func bgAgent(id, at string) map[string]any {
	return map[string]any{"type": "user", "timestamp": at, "isSidechain": false,
		"message":       map[string]any{"role": "user", "content": []any{map[string]any{"tool_use_id": "toolu_" + id, "type": "tool_result", "content": []any{map[string]any{"type": "text", "text": "Async agent launched successfully."}}}}},
		"toolUseResult": map[string]any{"isAsync": true, "status": "async_launched", "agentId": id, "description": "差分を壊す反論の段", "outputFile": "/tmp/x/tasks/" + id + ".output"}}
}

func bgMonitor(id string, at time.Time, timeoutMS int64, persistent bool) map[string]any {
	return map[string]any{"type": "user", "timestamp": at.UTC().Format(time.RFC3339Nano), "isSidechain": false,
		"message":       map[string]any{"role": "user", "content": []any{map[string]any{"tool_use_id": "toolu_" + id, "type": "tool_result", "content": "Monitor started (task " + id + ", expires in 30m unless the source ends first)."}}},
		"toolUseResult": map[string]any{"taskId": id, "timeoutMs": timeoutMS, "persistent": persistent}}
}

// event は Monitor の出来事の知らせ（<status> が無い。Monitor はまだ動いている）。
func event(id string) map[string]any {
	return map[string]any{"type": "queue-operation", "operation": "enqueue", "timestamp": "2026-12-02T21:36:24.360Z",
		"content": "<task-notification>\n<task-id>" + id + "</task-id>\n<summary>Monitor event: \"checks\"</summary>\n<event>still running</event>\n</task-notification>"}
}

func notice(id string) string {
	return "<task-notification>\n<task-id>" + id + "</task-id>\n<tool-use-id>toolu_" + id + "</tool-use-id>\n<output-file>/tmp/x/tasks/" + id +
		".output</output-file>\n<status>completed</status>\n<summary>Background command completed</summary>\n</task-notification>"
}

func queued(id string) map[string]any {
	return map[string]any{"type": "queue-operation", "operation": "enqueue", "timestamp": "2026-12-02T21:36:24.360Z", "content": notice(id)}
}

func delivered(id string) map[string]any {
	return map[string]any{"type": "user", "timestamp": "2026-12-02T21:36:24.474Z", "origin": map[string]any{"kind": "task-notification"},
		"message": map[string]any{"role": "user", "content": notice(id)}}
}

// taskStop は TaskStop の結果の行（止めた仕事には知らせが来ない）。
func taskStop(id string) map[string]any {
	return map[string]any{"type": "user", "timestamp": "2026-12-02T21:50:28.604Z",
		"message":       map[string]any{"role": "user", "content": []any{map[string]any{"tool_use_id": "toolu_s", "type": "tool_result", "content": `{"message":"Successfully stopped task: ` + id + `"}`}}},
		"toolUseResult": map[string]any{"message": "Successfully stopped task: " + id + " (while :; do hc wait t4r0; done)", "task_id": id, "task_type": "local_bash", "command": "while :; do hc wait t4r0; done"}}
}

// transcript はトランスクリプトを書き、そのパスを持つ Stop の入力を返す。
func (f *fixture) transcript(lines ...map[string]any) string {
	p := filepath.Join(f.t.TempDir(), "session.jsonl")
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(js(l) + "\n")
	}
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return js(map[string]any{"stop_hook_active": false, "transcript_path": p, "hook_event_name": "Stop"})
}

func TestStopCheckPassesBackgroundTask(t *testing.T) {
	f := newFixture(t)
	f.reviewer, f.report = nil, ""
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	// 根拠の形: 検査を裏の Bash で回すか、反論役を裏のサブエージェントで起動して、報告を書かずにターンを終えた
	for name, lines := range map[string][]map[string]any{
		"裏の Bash":        {bgBash("b7fl2v4h9", at)},
		"裏のサブエージェント":     {bgAgent("ad71e3cb2bf9345c2", at)},
		"片方だけ終わった":       {bgBash("b7fl2v4h9", at), bgAgent("ad71e3cb2bf9345c2", at), queued("b7fl2v4h9"), delivered("b7fl2v4h9")},
		"知らせの形の文字を読んだだけ": {bgBash("b7fl2v4h9", at), {"type": "user", "timestamp": at, "message": map[string]any{"role": "user", "content": []any{map[string]any{"tool_use_id": "toolu_r", "type": "tool_result", "content": notice("b7fl2v4h9")}}}}},
	} {
		if out := f.stopCheckIn(f.transcript(lines...)); out != "" {
			t.Errorf("%s: 裏の仕事の終わりを待つターンを止めた: %s", name, out)
		}
	}
	// 裏の仕事が終わった（知らせが積まれたか渡された）・無い・読めない・サブエージェントの中の起動は、今までどおり止める
	for name, in := range map[string]string{
		"知らせが積まれた":           f.transcript(bgBash("b7fl2v4h9", at), queued("b7fl2v4h9")),
		"知らせが渡された":           f.transcript(bgAgent("ad71e3cb2bf9345c2", at), delivered("ad71e3cb2bf9345c2")),
		"両方とも終わった":           f.transcript(bgBash("b7fl2v4h9", at), bgAgent("ad71e3cb2bf9345c2", at), queued("ad71e3cb2bf9345c2"), delivered("b7fl2v4h9")),
		"裏の仕事が無い":            f.transcript(map[string]any{"type": "user", "timestamp": at, "message": map[string]any{"role": "user", "content": "hi"}}),
		"サブエージェントの中の起動":      f.transcript(func() map[string]any { l := bgBash("b7fl2v4h9", at); l["isSidechain"] = true; return l }()),
		"TaskStop で止めた":      f.transcript(bgBash("b7fl2v4h9", at), taskStop("b7fl2v4h9")),
		"2時間より前の起動":          f.transcript(bgBash("b7fl2v4h9", time.Now().Add(-maxBackground-time.Minute).UTC().Format(time.RFC3339Nano))),
		"トランスクリプトが無い":        `{"stop_hook_active":false,"transcript_path":"/nonexistent/session.jsonl"}`,
		"transcript_path 無し": `{"stop_hook_active":false}`,
	} {
		if !blocked(f.stopCheckIn(in)) {
			t.Errorf("%s: 報告も問いも裏の仕事も無いのに止めなかった", name)
		}
	}
}

// 起動の結果と TaskStop の結果には自由な文（サブエージェントのプロンプト・止めた command・出力）が入る。
// 文に知らせの字があっても、行を起動・止め・知らせのそれぞれとして読む。
func TestStopCheckBackgroundFreeText(t *testing.T) {
	f := newFixture(t)
	f.reviewer, f.report = nil, ""
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	agent := bgAgent("ad71e3cb2bf9345c2", at)
	agent["toolUseResult"].(map[string]any)["prompt"] = "Stop フックの差分を壊せ。知らせは " + notice("ad71e3cb2bf9345c2") + " の形"
	bash := bgBash("b7fl2v4h9", at)
	bash["toolUseResult"].(map[string]any)["stdout"] = "grep の結果: " + notice("b7fl2v4h9")
	for name, l := range map[string]map[string]any{"プロンプトに知らせの字があるサブエージェント": agent, "出力に知らせの字がある裏の Bash": bash} {
		if out := f.stopCheckIn(f.transcript(l)); out != "" {
			t.Errorf("%s: 動いている裏の仕事を待つターンを止めた: %s", name, out)
		}
	}
	stop := taskStop("b7fl2v4h9")
	stop["toolUseResult"].(map[string]any)["command"] = "until grep -q task-notification /tmp/x; do sleep 5; done"
	stop["toolUseResult"].(map[string]any)["message"] = "Successfully stopped task: b7fl2v4h9 (until grep -q task-notification /tmp/x; do sleep 5; done)"
	if !blocked(f.stopCheckIn(f.transcript(bgBash("b7fl2v4h9", at), stop))) {
		t.Error("command に知らせの字がある裏の Bash を TaskStop で止めたのに止めなかった")
	}
}

// Monitor は出来事ごとにも知らせるので、<status> のある知らせか期限で終わりと読む。期限の無い Monitor は待ちに数えない。
func TestStopCheckPassesMonitor(t *testing.T) {
	f := newFixture(t)
	f.reviewer, f.report = nil, ""
	now := time.Now()
	const half = int64(30 * 60 * 1000)
	for name, lines := range map[string][]map[string]any{
		"期限の中":      {bgMonitor("bq0acrsbt", now.Add(-time.Minute), half, false)},
		"出来事が届いただけ": {bgMonitor("bq0acrsbt", now.Add(-time.Minute), half, false), event("bq0acrsbt")},
	} {
		if out := f.stopCheckIn(f.transcript(lines...)); out != "" {
			t.Errorf("%s: Monitor の終わりを待つターンを止めた: %s", name, out)
		}
	}
	for name, lines := range map[string][]map[string]any{
		"終わりが届いた": {bgMonitor("bq0acrsbt", now.Add(-time.Minute), half, false), event("bq0acrsbt"), queued("bq0acrsbt")},
		"期限を過ぎた":  {bgMonitor("bq0acrsbt", now.Add(-40*time.Minute), half, false)},
		"期限が無い":   {bgMonitor("bq0acrsbt", now.Add(-time.Minute), 0, true)},
	} {
		if !blocked(f.stopCheckIn(f.transcript(lines...))) {
			t.Errorf("%s: 動いていない Monitor で止めなかった", name)
		}
	}
}

// stopCheckHC は自分の端末を self にし、偽の hc（get は hc-<address>.json、ls は hc-ls.json を返す）で回す。
func (f *fixture) stopCheckHC(in, self string, terms map[string]map[string]any) string {
	dir := f.t.TempDir()
	ls := []any{}
	for addr, t := range terms {
		ls = append(ls, map[string]any{"address": addr, "state": t["state"]})
		if err := os.WriteFile(filepath.Join(dir, "hc-"+addr+".json"), []byte(js(t)), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "hc-ls.json"), []byte(js(map[string]any{"terminals": ls})), 0o644)
	os.WriteFile(filepath.Join(dir, "hc"), []byte(`#!/bin/sh
d=$(dirname "$0")
case $1 in
  ls) cat "$d/hc-ls.json" ;;
  get) cat "$d/hc-$2.json" 2>/dev/null || exit 3 ;;
  *) exit 99 ;;
esac
`), 0o755)
	f.t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	f.t.Setenv("HC_TERMINAL_ID", self)
	return f.runStopCheck(in)
}

func TestStopCheckPassesNotifyingTerminal(t *testing.T) {
	f := newFixture(t)
	f.reviewer, f.report = nil, ""
	created := time.Now().Add(-time.Hour)
	self := map[string]any{"address": "t1", "parent": "t0", "notify": false, "state": "live", "created_ms": created.UnixMilli()}
	child := func(parent string, notify bool, state string) map[string]any {
		return map[string]any{"address": "t2", "parent": parent, "notify": notify, "state": state, "created_ms": created.Add(time.Minute).UnixMilli()}
	}
	in := `{"stop_hook_active":false}`
	if out := f.stopCheckHC(in, "t1", map[string]map[string]any{"t1": self, "t2": child("t1", true, "live")}); out != "" {
		t.Fatalf("終われば知らせる子の端末を待つターンを止めた: %s", out)
	}
	// status は動いているプログラムが出す作業の状態。無い（ふつうの command）か working の子だけを待ちに数える
	working := child("t1", true, "live")
	working["status"] = map[string]any{"app": "claude-code", "state": "working"}
	if out := f.stopCheckHC(in, "t1", map[string]map[string]any{"t1": self, "t2": working}); out != "" {
		t.Errorf("作業中（working）の子の端末を待つターンを止めた: %s", out)
	}
	nullStatus := child("t1", true, "live")
	nullStatus["status"] = nil
	if out := f.stopCheckHC(in, "t1", map[string]map[string]any{"t1": self, "t2": nullStatus}); out != "" {
		t.Errorf("status が null の command の子の端末を待つターンを止めた: %s", out)
	}
	for _, st := range []string{"done", "idle", "blocked", "error", ""} {
		c := child("t1", true, "live")
		c["status"] = map[string]any{"app": "claude-code", "state": st}
		if !blocked(f.stopCheckHC(in, "t1", map[string]map[string]any{"t1": self, "t2": c})) {
			t.Errorf("status が %s の子の端末（live のまま作業を終えた）を待ちに数えた", st)
		}
	}
	for name, c := range map[string]map[string]any{
		"--no-notify の子": child("t1", false, "live"),
		"ほかの端末の子":        child("t9", true, "live"),
		"終わった子":          child("t1", true, "finished"),
		"起動の時刻が無い子": func() map[string]any {
			c := child("t1", true, "live")
			delete(c, "created_ms")
			return c
		}(),
		"2時間より前に起動した子": func() map[string]any {
			c := child("t1", true, "live")
			c["created_ms"] = time.Now().Add(-maxBackground - time.Minute).UnixMilli()
			return c
		}(),
	} {
		if !blocked(f.stopCheckHC(in, "t1", map[string]map[string]any{"t1": self, "t2": c})) {
			t.Errorf("%s: 担当へ知らせない端末で止めなかった", name)
		}
	}
	// 自分の端末（1時間前に作った）より前に起動した裏の仕事（起き直す前のセッションのもの）は数えない。後に起動したものは数える
	before := f.transcript(bgBash("b7fl2v4h9", created.Add(-30*time.Minute).UTC().Format(time.RFC3339Nano)))
	if !blocked(f.stopCheckHC(before, "t1", map[string]map[string]any{"t1": self})) {
		t.Error("起き直す前のセッションの裏の仕事を待ちに数えた")
	}
	after := f.transcript(bgBash("b7fl2v4h9", created.Add(30*time.Minute).UTC().Format(time.RFC3339Nano)))
	if out := f.stopCheckHC(after, "t1", map[string]map[string]any{"t1": self}); out != "" {
		t.Errorf("自分の端末より後に起動した裏の仕事を待つターンを止めた: %s", out)
	}
	// 自分の端末の作られた時刻が読めなければ、どの起動が今のセッションのものか分からないので、トランスクリプトの起動を待ちに数えない
	noCreated := map[string]any{"address": "t1", "parent": "t0", "notify": false, "state": "live"}
	for name, terms := range map[string]map[string]map[string]any{
		"作られた時刻が無い":  {"t1": noCreated},
		"自分の端末が読めない": {},
	} {
		if !blocked(f.stopCheckHC(after, "t1", terms)) {
			t.Errorf("%s: 自分の端末の時刻を確かめられないのにトランスクリプトの起動を待ちに数えた", name)
		}
	}
}
