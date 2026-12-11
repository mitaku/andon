package trace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// codexReviewer は S-0001 のレビュアーを Codex にする。起動の記録は session を持たず（Codex は起動のときに session が決まらない）、
// 置き場の記録は testdata/codex-review.jsonl。この見本は、Codex v0.166.0 のレビュアーの本物の記録から、ターンの根の
// turn/start とその下の span、一時のスレッドのターン、ターンの外の根を、属性の形のまま写し、課題と時刻だけを替えたもの。
func codexReviewer(t *testing.T, f fixture) {
	t.Helper()
	rk := filepath.Join(f.root, "kanban", "issues", "S-0001-r1")
	put(t, filepath.Join(rk, "issue.yaml"),
		"id: S-0001-r1\ntitle: S-0001 のレビュー（1 回目）\nstatus: done\nparent: S-0001\nprofile: codex-review\ncreated: \"2026-11-01T01:40:00Z\"\n")
	put(t, filepath.Join(rk, "library", "launches.jsonl"),
		`{"at":"2026-11-01T01:41:00Z","role":"reviewer","launch":"start","issue":"S-0001-r1","profile":"codex-review","template":"codex-review","command":null,"terminal":"r1","session":null,"harness":{"name":"codex","version":"0.166.0"},"package":null}`+"\n")
	b, err := os.ReadFile(filepath.Join("testdata", "codex-review.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(f.otel, "issues", "S-0001-r1", "traces.jsonl"), string(b))
}

// Codex の turn/start が、木と表でプロンプト 1 つ分の区切りになる。一時のスレッドのターンとターンの外の根は、プロンプトの外に残る。
func TestTraceCodexTurnIsPrompt(t *testing.T) {
	f := newFixture(t, true)
	codexReviewer(t, f)
	// 担当の Claude Code の interaction の下に、interaction より後に終わる span（本物の記録でも起きる）を足す。interaction の終わりは延ばさない。
	// 置き場の最後の行は書く途中で切れた行なので、改行を前に置いて別の行にする
	tf := filepath.Join(f.otel, "issues", "S-0001", "traces.jsonl")
	b, err := os.ReadFile(tf)
	if err != nil {
		t.Fatal(err)
	}
	put(t, tf, string(b)+"\n"+line(t, "S-0001", "worker",
		spec{"c43ee97f7dd8f491fa3848a4438c5d81", "77777777777777ab", "549d37a123c5b63a", "claude_code.tool", sessA, "01:04:00", "01:06:00", map[string]any{"tool_name": "Agent"}}))
	out, errs, code := run(t, f, "S-0001", "--json")
	if code != 0 {
		t.Fatalf("終了コード %d: %s", code, errs)
	}
	tr := decode(t, out)
	rv := find(tr.Tree.Children, KindReview)
	if len(rv) != 1 || len(rv[0].Children) != 1 || rv[0].Children[0].Kind != KindLaunch {
		t.Fatalf("レビューの段の下にレビュアーの起動が無い: %+v", rv)
	}
	l := rv[0].Children[0]
	prompts := find(l.Children, KindInteraction)
	if len(prompts) != 1 {
		var got []string
		for _, c := range l.Children {
			got = append(got, c.Kind+":"+c.Name)
		}
		t.Fatalf("Codex の起動の下のプロンプトが 1 つでない（一時のスレッドのターンは外す）: %q", got)
	}
	p := prompts[0]
	if p.Name != "turn/start" || p.Attrs["turn.id"] != "01a23606-bb96-7980-b506-a9d5d05473ce" || p.Attrs["rpc.request_id"] != "6" {
		t.Errorf("プロンプトが打たれたプロンプトのターンでない: %s %v", p.Name, p.Attrs)
	}
	// 要求を受けた 20ms でなく、ターンの span の終わり（session_task.turn。5 分後）まで
	if !p.Start.Equal(at("01:42:00")) || p.End == nil || !p.End.Equal(at("01:47:00")) {
		t.Errorf("プロンプトの区間がターンの区間でない: %v〜%v", p.Start, p.End)
	}
	if p.Summary == nil || p.Summary.Spans != 6 {
		t.Errorf("プロンプトの下にターンの span が全部入っていない: %+v", p.Summary)
	}
	// トークンは session_task.turn の codex.turn.token_usage.*（入力 4861135 のうちキャッシュ読み 4272000、出力 50098）。
	// モデルの呼び出しには数えない。一時のスレッドのターンはトークンを持たないので、起動の数えもプロンプトと同じ
	codexTok := Tokens{Input: 589135, Output: 50098, CacheRead: 4272000}
	if p.Summary == nil || p.Summary.Tokens != codexTok || p.Summary.LLMRequests != 0 {
		t.Errorf("プロンプトの数えに Codex のターンのトークンが無い: %+v", p.Summary)
	}
	if l.Summary == nil || l.Summary.Tokens != codexTok {
		t.Errorf("起動の数えに Codex のターンのトークンが無い: %+v", l.Summary)
	}
	if kids := p.Children; len(kids) != 2 || kids[1].Name != "op.dispatch.turn_input" || len(kids[1].Children) != 1 || kids[1].Children[0].Name != "codex.turn_input" {
		t.Errorf("プロンプトの下の親子が送り手のままでない: %+v", kids)
	}
	var rest []string
	for _, c := range l.Children {
		if c.Kind != KindInteraction {
			rest = append(rest, c.Kind+":"+c.Name)
		}
	}
	if strings.Join(rest, "|") != "span:thread/start|span:session_loop|span:turn/start" {
		t.Errorf("プロンプトの外の根が違う: %q", rest)
	}
	// 担当の Claude Code の記録の扱いは変わらない
	ls := find(tr.Tree.Children, KindLaunch)
	if len(ls) != 2 || len(ls[0].Children) != 1 || ls[0].Children[0].Name != "claude_code.interaction" || !ls[0].Children[0].End.Equal(at("01:05:00")) {
		t.Errorf("Claude Code の interaction の扱いが変わった: %+v", ls)
	}

	table, errs, code := run(t, f, "S-0001")
	if code != 0 {
		t.Fatalf("終了コード %d: %s", code, errs)
	}
	if !strings.Contains(table, "2026-11-01 01:42:00  5m00s           プロンプト  span 6 個・トークン 入力 589135 出力 50098 キャッシュ読み 4272000 書き 0\n") {
		t.Errorf("表に Codex のプロンプトの行が無い:\n%s", table)
	}
	if !strings.Contains(table, "プロンプトの外の span の根 3 個（--json で見る）  span 5 個") {
		t.Errorf("表のプロンプトの外の根の数が違う:\n%s", table)
	}
	if !strings.Contains(table, "2026-11-01 01:01:00  4m00s         プロンプト 1  モデル") {
		t.Errorf("表の Claude Code のプロンプトの行が変わった:\n%s", table)
	}
}

// Codex のターンの途中（親の session_task.turn がまだ送られていない）か、端末が落ちて閉じなかったターン。
// 親の届いていない run_turn はプロンプトの外へ出さずにターンの根の下に入れ、プロンプトは閉じていない（続いている）とする。
func TestTraceCodexTurnOpen(t *testing.T) {
	// 抜く span: 打たれたプロンプトのターンの session_task.turn（ターンの途中で送られていない）と、turn/start の直下の op.dispatch.turn_input
	for _, drop := range []string{"d54390fb7740639a", "2a4459548b4b59d8"} {
		t.Run(drop, func(t *testing.T) { codexTurnOpen(t, drop) })
	}
}

func codexTurnOpen(t *testing.T, drop string) {
	f := newFixture(t, true)
	codexReviewer(t, f)
	tf := filepath.Join(f.otel, "issues", "S-0001-r1", "traces.jsonl")
	b, err := os.ReadFile(tf)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	ss := doc["resourceSpans"].([]any)[0].(map[string]any)["scopeSpans"].([]any)[0].(map[string]any)
	var kept []any
	dropped := 0
	for _, sp := range ss["spans"].([]any) {
		if sp.(map[string]any)["spanId"] == drop {
			dropped++
			continue
		}
		kept = append(kept, sp)
	}
	if dropped != 1 {
		t.Fatalf("見本に抜く span が無い: %d", dropped)
	}
	ss["spans"] = kept
	nb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	put(t, tf, string(nb)+"\n")
	out, errs, code := run(t, f, "S-0001", "--json")
	if code != 0 {
		t.Fatalf("終了コード %d: %s", code, errs)
	}
	l := find(decode(t, out).Tree.Children, KindReview)[0].Children[0]
	prompts := find(l.Children, KindInteraction)
	if len(prompts) != 1 {
		t.Fatalf("プロンプトが 1 つでない: %+v", l.Children)
	}
	p := prompts[0]
	if p.End != nil {
		t.Errorf("閉じていないターンのプロンプトに終わりがある: %v", p.End)
	}
	if p.Summary == nil || p.Summary.Spans != 5 {
		t.Errorf("親の届いていない run_turn がプロンプトの下に入っていない: %+v", p.Summary)
	}
	if n := len(l.Children); n != 4 {
		t.Errorf("プロンプトの外の根が増えた（run_turn が外に出た）: %d", n)
	}
	table, errs, code := run(t, f, "S-0001")
	if code != 0 {
		t.Fatalf("終了コード %d: %s", code, errs)
	}
	// session_task.turn を抜いた回はトークンも無い
	cell := "span 5 個・トークン 入力 589135 出力 50098 キャッシュ読み 4272000 書き 0"
	if drop == "d54390fb7740639a" {
		cell = "span 5 個"
	}
	if !strings.Contains(table, "2026-11-01 01:42:00  続いている      プロンプト  "+cell+"\n") || !strings.Contains(table, "プロンプトの外の span の根 3 個（--json で見る）  span 5 個") {
		t.Errorf("表で閉じていないターンが続いているにならない:\n%s", table)
	}
}

// Codex のターンのトークンは、入力からキャッシュの読みと書きを引いて分ける（internal/sessionlog の rollout と同じ）。
// 引いて負になる入力は 0 にし、属性の無いキーは 0 と読む。
func TestCodexTokens(t *testing.T) {
	const p = "codex.turn.token_usage."
	for _, c := range []struct {
		attrs map[string]any
		want  Tokens
	}{
		{map[string]any{p + "input_tokens": int64(100), p + "cached_input_tokens": int64(30), p + "cache_write_input_tokens": int64(20), p + "output_tokens": int64(7)},
			Tokens{Input: 50, Output: 7, CacheRead: 30, CacheWrite: 20}},
		{map[string]any{p + "input_tokens": int64(10), p + "cached_input_tokens": int64(30)}, Tokens{CacheRead: 30}},
		{map[string]any{p + "output_tokens": int64(5)}, Tokens{Output: 5}},
		// 負のキャッシュの読み書き（送り手の誤り）は 0 と読み、入力を増やさない
		{map[string]any{p + "input_tokens": int64(100), p + "cached_input_tokens": int64(-30), p + "cache_write_input_tokens": int64(-5), p + "output_tokens": int64(7)},
			Tokens{Input: 100, Output: 7}},
		{map[string]any{"input_tokens": int64(9), "output_tokens": int64(9)}, Tokens{}},
	} {
		if got := codexTokens(c.attrs); got != c.want {
			t.Errorf("codexTokens(%v) = %+v, want %+v", c.attrs, got, c.want)
		}
	}
}

// 表の数えの 1 行: モデルの呼び出しとツールを持たずトークンだけを持つ数え（Codex のターン）は、失敗があっても span とトークンの形で出す。
// トークンの無い数えと、モデルの呼び出しかツールのある数え（Claude Code）の形は変わらない。
func TestSummaryString(t *testing.T) {
	tok := Tokens{Input: 1, Output: 2, CacheRead: 3}
	for _, c := range []struct {
		s    Summary
		want string
	}{
		{Summary{Spans: 6, Tokens: tok}, "span 6 個・トークン 入力 1 出力 2 キャッシュ読み 3 書き 0"},
		{Summary{Spans: 6, Errors: 1, Tokens: tok}, "span 6 個・失敗 1・トークン 入力 1 出力 2 キャッシュ読み 3 書き 0"},
		{Summary{Spans: 6}, "span 6 個"},
		{Summary{Spans: 6, Errors: 2}, "モデル 0 回・ツール 0 回・失敗 2・トークン 入力 0 出力 0 キャッシュ読み 0 書き 0"},
		{Summary{Spans: 6, LLMRequests: 1, Tokens: tok}, "モデル 1 回・ツール 0 回・トークン 入力 1 出力 2 キャッシュ読み 3 書き 0"},
		{Summary{Spans: 6, Tools: 1, Errors: 1}, "モデル 0 回・ツール 1 回・失敗 1・トークン 入力 0 出力 0 キャッシュ読み 0 書き 0"},
	} {
		if got := c.s.String(); got != c.want {
			t.Errorf("%+v: %q（%q のはず）", c.s, got, c.want)
		}
	}
}
