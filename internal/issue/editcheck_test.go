package issue

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// edit-check の判定（contract.md §9）。kanban の CLI は ready と同じ偽物で、課題 T-0001 の worktree は f.wt。
// hc は読まない（HC_TERMINAL_ID を空にし、id を引数で渡す）。hc を読ませるのは editCheckHC。
func (f *fixture) editCheck(in string) string {
	f.t.Setenv("HC_TERMINAL_ID", "")
	return f.runEditCheck([]string{"T-0001"}, in)
}

func (f *fixture) runEditCheck(args []string, in string) string {
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	var out, errb bytes.Buffer
	if rc := editCheck(args, strings.NewReader(in), &out, &errb); rc != 0 {
		f.t.Fatalf("rc=%d stderr=%s", rc, errb.String())
	}
	return out.String()
}

// editCheckHC は自分の端末を t1（ラベル issue=T-0001、作られた時刻 created）にし、偽の hc で id を省いて回す。
func (f *fixture) editCheckHC(in string, created time.Time) string {
	dir := f.t.TempDir()
	self := map[string]any{"address": "t1", "state": "live", "created_ms": created.UnixMilli(), "labels": map[string]any{"issue": "T-0001", "project": "proj"}}
	os.WriteFile(filepath.Join(dir, "hc-t1.json"), []byte(js(self)), 0o644)
	os.WriteFile(filepath.Join(dir, "hc"), []byte(`#!/bin/sh
d=$(dirname "$0")
case $1 in
  get) cat "$d/hc-$2.json" 2>/dev/null || exit 3 ;;
  *) exit 99 ;;
esac
`), 0o755)
	f.t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	f.t.Setenv("HC_TERMINAL_ID", "t1")
	return f.runEditCheck(nil, in)
}

// editIn は書く道具の PreToolUse の入力を返す（トランスクリプトは lines を書いたもの）。
func (f *fixture) editIn(tool, path string, lines ...map[string]any) string {
	var in map[string]any
	json.Unmarshal([]byte(f.transcript(lines...)), &in)
	key := "file_path"
	if tool == "NotebookEdit" {
		key = "notebook_path"
	}
	return js(map[string]any{"hook_event_name": "PreToolUse", "tool_name": tool, "tool_input": map[string]any{key: path, "content": "x"},
		"transcript_path": in["transcript_path"], "cwd": f.wt})
}

func denied(out string) bool {
	var v map[string]map[string]string
	if json.Unmarshal([]byte(out), &v) != nil {
		return false
	}
	h := v["hookSpecificOutput"]
	return h["hookEventName"] == "PreToolUse" && h["permissionDecision"] == "deny" &&
		strings.Contains(h["permissionDecisionReason"], agentID) && !strings.Contains(h["permissionDecisionReason"], "\n")
}

// 根拠の形: 反論役を裏のサブエージェントで起動し、結果が届く前に同じ worktree のファイルを Edit・Write で書き換えた。
func TestEditCheckDeniesWhileSubagentPending(t *testing.T) {
	f := newFixture(t)
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	for _, tool := range []string{"Edit", "Write", "MultiEdit", "NotebookEdit"} {
		for name, path := range map[string]string{
			"worktree の中のファイル":       filepath.Join(f.wt, "internal", "a_test.go"),
			"まだ無いフォルダの新しいファイル":       filepath.Join(f.wt, "new", "dir", "b.go"),
			"worktree の中の相対パス":       "docs/a.md",
			"worktree を .. で出入りするパス": filepath.Join(f.wt, "x", "..", "c.md"),
		} {
			if out := f.editCheck(f.editIn(tool, path, bgAgent(at))); !denied(out) {
				t.Errorf("%s %s: 結果が届く前のサブエージェントがあるのに断らなかった: %q", tool, name, out)
			}
		}
	}
	// 片方だけ届いた（もう1つの反論役がまだ動いている）
	other := bgAgent(at)
	other["toolUseResult"].(map[string]any)["agentId"] = "a0000000000000001"
	if out := f.editCheck(f.editIn("Edit", filepath.Join(f.wt, "a.go"), other, bgAgent(at), delivered("a0000000000000001"))); !denied(out) {
		t.Errorf("1つ目の結果だけが届いたのに断らなかった: %q", out)
	}
	// symlink で worktree を指すパス
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(f.wt, link); err != nil {
		t.Fatal(err)
	}
	if out := f.editCheck(f.editIn("Write", filepath.Join(link, "d.md"), bgAgent(at))); !denied(out) {
		t.Errorf("symlink 越しに worktree へ書くのを断らなかった: %q", out)
	}
}

// 結果が届いたあと・サブエージェントが無い・worktree の外・ほかの道具・読めない入力は今までどおり通す。
func TestEditCheckPasses(t *testing.T) {
	f := newFixture(t)
	at := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	in := filepath.Join(f.wt, "a.go")
	outside := filepath.Join(filepath.Dir(f.wt), "wt-other", "a.go")
	for name, s := range map[string]string{
		"結果が渡された":                 f.editIn("Edit", in, bgAgent(at), delivered(agentID)),
		"結果が積まれた":                 f.editIn("Edit", in, bgAgent(at), queued(agentID)),
		"TaskStop で止めた":           f.editIn("Edit", in, bgAgent(at), taskStop(agentID)),
		"2時間より前の起動":               f.editIn("Edit", in, bgAgent(time.Now().Add(-maxBackground-time.Minute).UTC().Format(time.RFC3339Nano))),
		"裏のサブエージェントが無い":           f.editIn("Edit", in),
		"裏の Bash だけ":              f.editIn("Edit", in, bgBash(at)),
		"サブエージェントの中の起動":           f.editIn("Edit", in, func() map[string]any { l := bgAgent(at); l["isSidechain"] = true; return l }()),
		"worktree の外":             f.editIn("Edit", outside, bgAgent(at)),
		"名前が worktree で始まる隣のフォルダ": f.editIn("Write", f.wt+"-x/a.go", bgAgent(at)),
		"kanban の library":        f.editIn("Write", filepath.Join(f.root, "kanban", "issues", "T-0001", "library", "journal.md"), bgAgent(at)),
		"Bash の道具":                strings.Replace(f.editIn("Edit", in, bgAgent(at)), `"Edit"`, `"Bash"`, 1),
		"Read の道具":                strings.Replace(f.editIn("Edit", in, bgAgent(at)), `"Edit"`, `"Read"`, 1),
		"トランスクリプトが無い":             js(map[string]any{"tool_name": "Edit", "tool_input": map[string]any{"file_path": in}, "transcript_path": "/nonexistent/s.jsonl"}),
		"壊れた入力":                   "not json",
		"空の入力":                    "",
	} {
		if out := f.editCheck(s); out != "" {
			t.Errorf("%s: 通すはずの書き込みを断った: %s", name, out)
		}
	}
	// 課題の worktree が読めない（kanban に無い）
	f.task["worktree"] = ""
	if out := f.editCheck(f.editIn("Edit", in, bgAgent(at))); out != "" {
		t.Errorf("worktree の無い課題で断った: %s", out)
	}
}

// hc の中では、自分の端末が作られる前に起動したサブエージェント（起き直す前のセッションのもの）を数えない。
// 端末のラベル issue= から課題を引く。端末が読めなければ通す。
func TestEditCheckOwnTerminal(t *testing.T) {
	f := newFixture(t)
	created := time.Now().Add(-time.Hour)
	in := filepath.Join(f.wt, "a.go")
	after := bgAgent(created.Add(time.Minute).UTC().Format(time.RFC3339Nano))
	before := bgAgent(created.Add(-time.Minute).UTC().Format(time.RFC3339Nano))
	if out := f.editCheckHC(f.editIn("Edit", in, after), created); !denied(out) {
		t.Errorf("端末のあとに起動したサブエージェントの結果を待つ間の書き込みを断らなかった: %q", out)
	}
	if out := f.editCheckHC(f.editIn("Edit", in, before), created); out != "" {
		t.Errorf("端末より前に起動したサブエージェント（起き直す前）で断った: %s", out)
	}
	if out := f.editCheckHC(f.editIn("Edit", in, after), time.UnixMilli(0)); out != "" {
		t.Errorf("端末の作られた時刻が読めないのに断った: %s", out)
	}
	f.t.Setenv("HC_TERMINAL_ID", "t9") // 偽の hc に無い端末
	if out := f.runEditCheck(nil, f.editIn("Edit", in, after)); out != "" {
		t.Errorf("端末が読めないのに断った: %s", out)
	}
}
