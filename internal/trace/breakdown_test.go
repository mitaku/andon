package trace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func breakdownJSON(t *testing.T, b *Breakdown) string {
	t.Helper()
	out, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// 内訳は課題の置き場だけを数える。モデルの呼び出しは全部（サブエージェントのものも）、ツールの時間はほかのツールの下でない
// ものだけ、ツールの一覧は全部の深さで名前と最初の語ごとに、失敗は下の execution の失敗も数え、CI 待ちは重なりを1回にする。
func TestBreakdownCounts(t *testing.T) {
	dir := t.TempDir()
	const tr = "c43ee97f7dd8f491fa3848a4438c5d81"
	spans := []spec{
		{tr, "i1", "", "claude_code.interaction", sessA, "01:00:00", "01:10:00", nil},
		{tr, "l1", "i1", "claude_code.llm_request", sessA, "01:00:00", "01:00:10", map[string]any{"input_tokens": 2, "output_tokens": 50, "cache_read_tokens": 1000, "cache_creation_tokens": 100}},
		{tr, "l2", "i1", "claude_code.llm_request", sessA, "01:00:10", "01:00:15", map[string]any{"input_tokens": 1, "output_tokens": 5, "success": false}},
		// 本線の Bash 2 つ（go test は失敗した execution を下に持つ。checks を待つ 2 つは時間が重なる）
		{tr, "t1", "i1", "claude_code.tool", sessA, "01:01:00", "01:02:00", map[string]any{"tool_name": "Bash", "bash_argv0": "go", "full_command": "go test ./..."}},
		{tr, "e1", "t1", "claude_code.tool.execution", sessA, "01:01:00", "01:02:00", map[string]any{"success": false}},
		{tr, "b1", "t1", "claude_code.tool.blocked_on_user", sessA, "01:01:00", "01:01:03", nil},
		{tr, "t2", "i1", "claude_code.tool", sessA, "01:03:00", "01:05:00", map[string]any{"tool_name": "Bash", "full_command": "gh pr checks 12 --watch"}},
		{tr, "t3", "i1", "claude_code.tool", sessA, "01:04:00", "01:06:00", map[string]any{"tool_name": "Bash", "full_command": "cd x && gh run watch 5"}},
		// サブエージェント: Agent の下の execution の下に、サブエージェントのモデルの呼び出しとツール
		{tr, "a1", "i1", "claude_code.tool", sessA, "01:06:00", "01:09:00", map[string]any{"tool_name": "Agent"}},
		{tr, "ae", "a1", "claude_code.tool.execution", sessA, "01:06:00", "01:09:00", nil},
		{tr, "al", "ae", "claude_code.llm_request", sessA, "01:06:00", "01:06:20", map[string]any{"input_tokens": 3, "output_tokens": 7}},
		{tr, "at", "ae", "claude_code.tool", sessA, "01:07:00", "01:08:00", map[string]any{"tool_name": "Read"}},
	}
	put(t, filepath.Join(dir, "issues", "S-0001", "traces.jsonl"), line(t, "S-0001", "worker", spans...)+"{\"resourceSpans\": [\n")
	put(t, filepath.Join(dir, "issues", "S-0001-r1", "traces.jsonl"), line(t, "S-0001-r1", "reviewer",
		spec{tr, "x1", "", "claude_code.llm_request", sessR, "02:00:00", "02:00:01", map[string]any{"input_tokens": 999}}))
	b, err := BreakdownOf(dir, "S-0001", []string{sessA, sessB, ""}, "worker", "")
	if err != nil || b == nil {
		t.Fatalf("内訳: %v %v", b, err)
	}
	// ツールの並びは時間の長い順（同じ時間は名前、最初の語の順）
	want := `{"role":"worker","coverage":{"sessions":3,"traced":1},"interactions":1,"llm_ms":35000,"tool_ms":480000,"blocked_ms":3000,` +
		`"tokens":{"input":6,"output":62,"cache_read":1000,"cache_write":100},"errors":{"llm":1,"tool":1},` +
		`"tools":[{"name":"Agent","argv0":null,"count":1,"ms":180000,"errors":0},{"name":"Bash","argv0":"cd","count":1,"ms":120000,"errors":0},` +
		`{"name":"Bash","argv0":"gh","count":1,"ms":120000,"errors":0},{"name":"Bash","argv0":"go","count":1,"ms":60000,"errors":1},` +
		`{"name":"Read","argv0":null,"count":1,"ms":60000,"errors":0}],` +
		`"waits":{"question_ms":0,"review_ms":0,"ci_ms":180000,"gone_ms":0},"knowledge":{"index_reads":0,"pages":[]}}`
	if got := breakdownJSON(t, b); got != want {
		t.Errorf("内訳:\n got  %s\n want %s", got, want)
	}
	r, err := BreakdownOf(dir, "S-0001-r1", []string{sessR}, "", "")
	if err != nil || r == nil || r.Tokens.Input != 999 || r.Role == nil || *r.Role != "reviewer" || r.Coverage != (Coverage{1, 1}) {
		t.Errorf("レビュアーの課題の内訳（役は記録の andon.role から）: %s %v", breakdownJSON(t, r), err)
	}
}

// ツールの一覧は時間の長い順に 10 個まで。親子が輪になった span でも止まる。
func TestBreakdownTopToolsAndCycle(t *testing.T) {
	dir := t.TempDir()
	const tr = "c43ee97f7dd8f491fa3848a4438c5d81"
	var spans []spec
	for i := 0; i < 12; i++ {
		spans = append(spans, spec{tr, fmt.Sprintf("t%02d", i), "", "claude_code.tool", sessA, "01:00:00", fmt.Sprintf("01:%02d:00", i+1), map[string]any{"tool_name": fmt.Sprintf("T%02d", i)}})
	}
	spans = append(spans,
		spec{tr, "c1", "c2", "claude_code.tool", sessA, "02:00:00", "02:00:01", map[string]any{"tool_name": "Loop"}},
		spec{tr, "c2", "c1", "claude_code.llm_request", sessA, "02:00:00", "02:00:01", nil})
	put(t, filepath.Join(dir, "issues", "S-0001", "traces.jsonl"), line(t, "S-0001", "worker", spans...))
	b, err := BreakdownOf(dir, "S-0001", nil, "", "")
	if err != nil || b == nil {
		t.Fatalf("内訳: %v %v", b, err)
	}
	if len(b.Tools) != 10 || b.Tools[0].Name != "T11" || b.Tools[9].Name != "T02" {
		t.Errorf("上から 10 個でない: %s", breakdownJSON(t, b))
	}
	if b.Coverage != (Coverage{0, 0}) || b.Role == nil || *b.Role != "worker" {
		t.Errorf("起動の記録の無い課題: %s", breakdownJSON(t, b))
	}
}

// 記録が 1 行も無ければ null、ログだけでも内訳はある。Codex の conversation.id でもセッションに結ぶ。読めなければ誤り。
func TestBreakdownPresence(t *testing.T) {
	dir := t.TempDir()
	if b, err := BreakdownOf(dir, "S-0001", []string{sessA}, "worker", ""); b != nil || err != nil {
		t.Errorf("置き場の無い課題: %v %v", b, err)
	}
	put(t, filepath.Join(dir, "issues", "S-0001", "traces.jsonl"), "\n\n")
	if b, err := BreakdownOf(dir, "S-0001", []string{sessA}, "worker", ""); b != nil || err != nil {
		t.Errorf("空の行だけの記録: %v %v", b, err)
	}
	put(t, filepath.Join(dir, "issues", "S-0001", "logs.jsonl"), `{"resourceLogs":[]}`+"\n")
	b, err := BreakdownOf(dir, "S-0001", []string{sessA}, "worker", "")
	if err != nil || b == nil || b.Coverage != (Coverage{1, 0}) || b.Tools == nil {
		t.Errorf("ログだけの課題: %s %v", breakdownJSON(t, b), err)
	}
	const cx = "01a20eb5-67c7-7b22-a965-66c47ba0f6d9"
	s := spec{"c43ee97f7dd8f491fa3848a4438c5d81", "s1", "", "run_turn", "", "01:00:00", "01:00:01", map[string]any{"conversation.id": cx}}
	put(t, filepath.Join(dir, "issues", "S-0002", "traces.jsonl"), line(t, "S-0002", "reviewer", s))
	if b, err := BreakdownOf(dir, "S-0002", []string{cx}, "reviewer", ""); err != nil || b == nil || b.Coverage != (Coverage{1, 1}) {
		t.Errorf("Codex のセッション: %s %v", breakdownJSON(t, b), err)
	}
	if err := os.Chmod(filepath.Join(dir, "issues", "S-0001", "logs.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		if b, err := BreakdownOf(dir, "S-0001", []string{sessA}, "worker", ""); err == nil {
			t.Errorf("読めない記録で誤りにならない: %s", breakdownJSON(t, b))
		}
	}
}

// ADR-0061 決めたこと 16: 知識の読みは、Read の file_path と Bash の全文に出た wiki の置き場の下のパスを、ツールの記録ごとに数える。
// 目録はページと分け、wiki の外のファイル・log.md・raw/・別の置き場の wiki/ は数えない。1 つの Bash に同じページが 2 度出ても 1 回。
// サブエージェントのツールも数える。Claude Code の span が無い内訳（Codex）には知識の読みが無い。
func TestBreakdownKnowledge(t *testing.T) {
	dir := t.TempDir()
	const (
		tr   = "c43ee97f7dd8f491fa3848a4438c5d81"
		wiki = "/cell/wiki"
	)
	read := func(id, path string) spec {
		return spec{tr, id, "i1", "claude_code.tool", sessA, "01:00:00", "01:00:01", map[string]any{"tool_name": "Read", "file_path": path}}
	}
	bash := func(id, cmd string) spec {
		return spec{tr, id, "i1", "claude_code.tool", sessA, "01:00:00", "01:00:01", map[string]any{"tool_name": "Bash", "full_command": cmd}}
	}
	spans := []spec{
		{tr, "i1", "", "claude_code.interaction", sessA, "01:00:00", "01:10:00", nil},
		read("r1", "/cell/wiki/topics/tool-quirks.md"),
		read("r2", "/cell/wiki/topics/../topics/tool-quirks.md"),
		read("r3", "/cell/wiki/index.md"),
		read("r4", "/cell/wiki/log.md"),
		read("r5", "/cell/wiki/raw/A-0001/report.md"),
		read("r6", "/cell/repo/docs/design.md"),
		read("r7", "/cell/wikis/topics/x.md"),
		bash("b1", "sed -n '/^## Entities/,/^## Sources/p' /cell/wiki/index.md"),
		bash("b2", "cat /cell/wiki/entities/owner.md; grep -n x /cell/wiki/entities/owner.md /cell/wiki/overview.md"),
		bash("b3", "cat docs/wiki/topics/a.md /cell/wiki/topics/a.mdx /cell/wiki/topics/"),
		bash("b4", "cd /cell && cat wiki/sources/2026-11-21-x.md"),
		// サブエージェントの Read（Agent の下）
		{tr, "a1", "i1", "claude_code.tool", sessA, "01:02:00", "01:03:00", map[string]any{"tool_name": "Agent"}},
		{tr, "ae", "a1", "claude_code.tool.execution", sessA, "01:02:00", "01:03:00", nil},
		{tr, "ar", "ae", "claude_code.tool", sessA, "01:02:10", "01:02:11", map[string]any{"tool_name": "Read", "file_path": "/cell/wiki/entities/owner.md"}},
	}
	put(t, filepath.Join(dir, "issues", "S-0001", "traces.jsonl"), line(t, "S-0001", "worker", spans...))
	b, err := BreakdownOf(dir, "S-0001", []string{sessA}, "worker", wiki)
	if err != nil || b == nil || b.Knowledge == nil {
		t.Fatalf("内訳: %v %v", b, err)
	}
	got, err := json.Marshal(b.Knowledge)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"index_reads":2,"pages":[{"path":"entities/owner.md","reads":2},{"path":"topics/tool-quirks.md","reads":2},` +
		`{"path":"overview.md","reads":1},{"path":"sources/2026-11-21-x.md","reads":1}]}`
	if string(got) != want {
		t.Errorf("知識の読み:\n got  %s\n want %s", got, want)
	}
	// Codex の記録（claude_code. の span が無い）には知識の読みが無い
	put(t, filepath.Join(dir, "issues", "S-0002", "traces.jsonl"), line(t, "S-0002", "worker",
		spec{tr, "c1", "", "codex.tool", sessA, "01:00:00", "01:00:01", map[string]any{"tool_name": "Read", "file_path": "/cell/wiki/topics/a.md"}}))
	if c, err := BreakdownOf(dir, "S-0002", []string{sessA}, "worker", wiki); err != nil || c == nil || c.Knowledge != nil {
		t.Errorf("Claude Code の span が無い内訳に知識の読みがある: %s %v", breakdownJSON(t, c), err)
	}
}

// 依頼書の文から wiki のページを拾う。絶対パスと、語の切れ目から始まる wiki/ の相対パスを拾い、目録は分けて返す。
func TestWikiRefs(t *testing.T) {
	for _, c := range []struct {
		text  string
		pages string
		index bool
	}{
		{"`/cell/wiki/topics/a.md` と wiki/entities/owner.md（読む）", "entities/owner.md topics/a.md", false},
		{"目録 /cell/wiki/index.md だけ", "", true},
		{"docs/wiki/topics/a.md と /other/wiki/topics/b.md と wiki/log.md と wiki/raw/x.md", "", false},
		{"[x](wiki/topics/a.md)", "topics/a.md", false},
		{"「wiki/topics/b.md」を読む", "topics/b.md", false},
		{"/cell/wiki/topics/a.mdx と /cell/wiki/topics/.md", "", false},
		{"/cell/wiki/topics/a.md.bak と /cell/wiki/topics/a.md-old と /cell/wiki/topics/.hidden.md", "", false},
		// 日本語の名前のページ。名前の後ろに続く ASCII のパスの文字は別の名前、日本語の文字は文の続き
		{"wiki/topics/日本語.md と /cell/wiki/entities/オーナー.md（読む）", "entities/オーナー.md topics/日本語.md", false},
		{"「wiki/sources/\u30ab\u3099行.md」と /cell/wiki/topics/第2章.md と（wiki/topics/検査・手順.md）", "sources/\u30ab\u3099行.md topics/検査・手順.md topics/第2章.md", false},
		{"次はwiki/topics/a.mdとwiki/topics/日本語.mdを読む（wiki/topics/x）とwiki/topics/b.md", "topics/a.md topics/b.md topics/日本語.md", false},
		{"/cell/wiki/topics/日本語.md.bak と /cell/wiki/topics/日本語.mdx と /cell/wiki/topics/日本語.md-old", "", false},
		{"docs/wiki/topics/日本語.md と /cell/wiki/raw/日本語.md と /cell/wiki/topics/.日本語.md", "", false},
		// 名前の途中の .md の後ろが ASCII のパスの文字なら、名前はまだ続く
		{"wiki/sources/www.mdpi.com.md と /cell/wiki/topics/remark.mdx-plugins.md と /cell/wiki/topics/a.md.notes.md", "sources/www.mdpi.com.md topics/a.md.notes.md topics/remark.mdx-plugins.md", false},
		// 文の字に続く wiki/ は、前の名前に入れず、新しいパスの始まりに読む
		{"wiki/topics/設計とwiki/topics/a.md", "topics/a.md", false},
		{"/cell/wiki/topics/設計と/cell/wiki/topics/日本語.md", "topics/日本語.md", false},
		{"/cell/wiki/topics/x.md/y.md と wiki/sources/v1.md+v2.md", "sources/v1.md+v2.md topics/x.md/y.md", false},
		{"wiki/entities/オーナーと/cell/wiki/index.md", "", true},
		// 名前の途中の .md の後ろに日本語の文字が続いても、同じ名前の中に後ろの .md があればそこまで読む
		{"wiki/topics/日本語.md補足.md と /cell/wiki/sources/a.md版.md「x」", "sources/a.md版.md topics/日本語.md補足.md", false},
		{"wiki/topics/日本語.md補足.mdを読む。wiki/topics/b.mdを/cell/wiki/topics/c.md版", "topics/b.md topics/c.md topics/日本語.md補足.md", false},
	} {
		pages, index := WikiRefs(c.text, "/cell/wiki")
		if strings.Join(pages, " ") != c.pages || index != c.index {
			t.Errorf("%q: got %q %v, want %q %v", c.text, pages, index, c.pages, c.index)
		}
	}
}

// hc run --bg で裏に回した checks の端末を hc wait で待った時間も CI 待ちに数える。宛先は小さい順に、前の宛先に結んだ端末より
// 後に回した端末のうち、その宛先を初めて名指した所より前に回した一番早いものに結ぶ（--name の名前で待てばその端末）。
// 先に回した端末を後で待っても、2 つを 1 つの Bash で回しても、宛先の順で結ぶ。checks でない端末の待ち・変数で名指す待ち・
// --children の待ち・別のセッションの待ちは数えない。直に打つ checks の待ちと重なれば 1 回にする。
func TestBreakdownHcWaits(t *testing.T) {
	const sessP = "9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d"
	const sessN = "1c8f0e2a-5d3b-4e7a-9f6c-0b2d4e6a8c1f"
	dir := t.TempDir()
	const tr = "c43ee97f7dd8f491fa3848a4438c5d81"
	bash := func(id, sess, from, to, cmd string) spec {
		return spec{tr, id, "", "claude_code.tool", sess, from, to, map[string]any{"tool_name": "Bash", "full_command": cmd}}
	}
	spans := []spec{
		// dev サーバ（宛先 t43z。最後に片付ける）
		bash("l1", sessA, "01:00:00", "01:00:01", "hc run --json --bg --no-notify --name web -- bun dev"),
		// checks を裏に回し（この Bash も全文に gh pr checks があるので 1 秒は前から数える）、返った宛先で待つ
		bash("l2", sessA, "01:00:10", "01:00:11", "cd /x; hc run --json --bg --no-notify --name sample-site-s-0001-ck -- gh pr checks 12 --watch"),
		bash("w1", sessA, "01:00:12", "01:03:12", `for i in 1 2; do r=$(hc wait t440 --json); echo "$r" | grep -q exit && break; done`),
		bash("w2", sessA, "01:03:13", "01:05:13", "hc wait t440 --json"),
		bash("g1", sessA, "01:02:00", "01:04:00", "gh pr checks 12 --watch"),
		bash("r1", sessA, "01:05:20", "01:05:21", "hc read t440 | tail -25; hc rm t440"),
		// checks でない端末の待ち
		bash("l3", sessA, "01:06:00", "01:06:01", "hc run --json --bg --no-notify --name sample-site-s-0001-t -- tests/run --changed"),
		bash("w3", sessA, "01:06:02", "01:16:02", "hc wait t441 --json"),
		bash("w4", sessA, "01:16:10", "01:17:10", `r="$(hc wait "$a" --json)"`),
		bash("w5", sessA, "01:17:20", "01:18:20", "hc wait --children any"),
		// 名前で待つ
		bash("l4", sessA, "01:20:00", "01:20:01", "hc run --bg --rm --no-notify --name=sample-site-s-0001-ck2 -- gh run watch 5 --exit-status"),
		bash("w6", sessA, "01:20:02", "01:22:02", "hc wait sample-site-s-0001-ck2"),
		// 回したセッションと別のセッションの待ちは結ばない
		bash("l5", sessA, "01:25:00", "01:25:01", "hc run --json --bg --name sample-site-s-0001-ck3 -- gh pr checks 13 --watch"),
		bash("w7", sessB, "01:30:00", "01:31:00", "hc wait t443 --json"),
		bash("k1", sessA, "01:40:00", "01:40:01", "hc kill t43z; hc rm t43z"),
		// 行末の \ で続けて回した checks
		bash("l6", sessB, "01:41:00", "01:41:01", "hc run --json --bg --no-notify --name s-ck4 \\\n  -- gh pr checks 14 --watch | jq -r .address"),
		bash("w8", sessB, "01:41:02", "01:42:02", "hc wait t600 --json"),
		// 1 つの Bash で記録の端末と checks を回し、先に回した記録の端末（t500）を先に待つ
		bash("o1", sessR, "02:00:00", "02:00:01", `hc run --json --bg --name s-rec -- bash -c "andon issue record S-0001 -- go test ./..." | jq -r .address; hc run --json --bg --name s-ck -- gh pr checks 12 --watch | jq -r .address`),
		bash("o2", sessR, "02:00:02", "02:10:02", "hc wait t500 --json"),
		bash("o3", sessR, "02:10:03", "02:12:03", "hc rm t500; hc wait t501 --json"),
		// 記録の端末（t502）と checks（t503）を回し、後に回した checks を先に待つ
		bash("o4", sessR, "02:13:00", "02:13:01", "hc run --json --bg --name s-rec2 -- tests/run"),
		bash("o5", sessR, "02:13:02", "02:13:03", "hc run --json --bg --name s-ck2 -- gh run watch 9"),
		bash("o6", sessR, "02:13:04", "02:16:04", "hc wait t503 --json"),
		bash("o7", sessR, "02:16:05", "02:20:05", "hc wait t502 --json"),
		bash("o8", sessR, "02:20:10", "02:20:11", "hc rm t502; hc rm t503"),
		// 名前で待った checks でない端末のあとに回した checks を、宛先で待つ（名前で待った端末は宛先の候補にしない）
		bash("n0", sessP, "02:59:00", "02:59:01", "hc run --json --bg --name web2 -- bun dev"),
		bash("n1", sessP, "03:00:00", "03:00:01", "hc run --json --bg --name prep -- go test ./..."),
		bash("n2", sessP, "03:00:02", "03:05:02", "hc wait prep; hc rm prep; hc kill web2"),
		bash("n3", sessP, "03:06:00", "03:06:01", "hc run --json --bg --name checks -- gh pr checks 724 --watch"),
		bash("n4", sessP, "03:06:02", "03:08:02", "hc wait t9 --json"),
		// andon issue checks を裏に回し、hc wait を打たずに終わりの知らせを受けてから読む（worker skill §3 の 4）
		bash("c1", sessN, "04:00:00", "04:00:01", "hc run --json --bg --name s-0001-ck -- andon issue checks S-0001"),
		bash("c2", sessN, "04:20:00", "04:20:01", "hc read t700; hc rm t700"),
	}
	put(t, filepath.Join(dir, "issues", "S-0001", "traces.jsonl"), line(t, "S-0001", "worker", spans...))
	b, err := BreakdownOf(dir, "S-0001", []string{sessA, sessB, sessR, sessP, sessN}, "worker", "")
	if err != nil || b == nil {
		t.Fatalf("内訳: %v %v", b, err)
	}
	// 裏に回した checks の端末は、回した Bash の始まりから、その端末を初めて名指した Bash の始まりまでも数える。
	// sessA: l2 から w1 までと w1・g1・w2 を重なりを 1 回にした 01:00:10〜01:05:13 の 303 秒 + l4 から w6 の終わりまでの 122 秒 + l5 の 1 秒
	// sessB: l6 から w8 の終わりまでの 62 秒（w7 の t443 は sessB で回した端末より前に名指したので結ばない）
	// sessR: o1 から o3 の終わりまでの 723 秒（t501 を初めて名指すのは o3） + o5 から o6 の終わりまでの 182 秒
	// sessP: n3 から n4 の終わりまでの 122 秒
	// sessN: c1 から c2 の始まりまでの 1200 秒（hc wait を打たずに待った）
	if b.Waits.CIMs != 2715000 {
		t.Errorf("ci_ms = %d, want 2715000: %s", b.Waits.CIMs, breakdownJSON(t, b))
	}
}

// 全文の中の hc の名指しと hc run --bg の読み方。
func TestHcCommandParse(t *testing.T) {
	for cmd, want := range map[string]string{
		"hc wait t440 --json":                         "wait:t440",
		"hc wait --json --timeout 60 vps/t3":          "wait:vps/t3",
		"hc wait --output=ready web":                  "wait:web",
		"hc wait --output ready web; hc read 't9'":    "wait:web,read:t9",
		`x=$(hc wait t1)&&hc rm t2`:                   "wait:t1,rm:t2",
		"hc read --lines 40 t5 | tail; hc kill t6":    "read:t5,kill:t6",
		"hc wait --children any":                      "",
		`hc wait "$a"`:                                "",
		"echo hc waiting; ghc wait t1; hc send t2 hi": "",
		"hc wait": "",
	} {
		var got []string
		for _, u := range hcUses(cmd, 0) {
			got = append(got, u.verb+":"+u.target)
		}
		if g := strings.Join(got, ","); g != want {
			t.Errorf("hcUses(%q) = %q, want %q", cmd, g, want)
		}
	}
	for cmd, want := range map[string]string{
		"hc run --json --bg --no-notify --name a-ck -- gh pr checks 3 --watch": "a-ck::true",
		"hc run --bg --cwd /x --name=b bash -c 'gh run watch 5'":               "b::true",
		"hc run --json --bg --name f-ck -- andon issue checks S-1":             "f-ck::true",
		"hc run --bg --on vps --name c -- tests/run --changed":                 "c:vps:false",
		"hc run --name d -- gh pr checks 3 --watch":                            "",
		"hc run --bg --label k=v -- gh pr checks 3; hc run --bg --name e true": "::true,e::false",
	} {
		var got []string
		for _, l := range hcBgLaunches(cmd, 0) {
			got = append(got, fmt.Sprintf("%s:%s:%v", l.name, l.on, l.ci))
		}
		if g := strings.Join(got, ","); g != want {
			t.Errorf("hcBgLaunches(%q) = %q, want %q", cmd, g, want)
		}
	}
	// 宛先は 36 進の数の順（t3z < t40、桁の少ないものが先）で結ぶ
	launches := []hcLaunch{{name: "a", pos: hcPos{0, 0}}, {name: "b", ci: true, pos: hcPos{1, 0}}}
	got := hcBind(launches, map[string]hcPos{"t40": {2, 0}, "t3z": {3, 0}})
	if got["t3z"] || !got["t40"] {
		t.Errorf("hcBind の順: %v", got)
	}
	got = hcBind(launches, map[string]hcPos{"t10": {2, 0}, "tz": {3, 0}})
	if got["tz"] || !got["t10"] {
		t.Errorf("hcBind の桁: %v", got)
	}
}

// 内訳の interactions は、Codex の打たれたプロンプトのターン（根の turn/start）も数える。一時のスレッドのターン
// （rpc.request_id が temporary- で始まる）は外す。見本は Codex v0.166.0 のレビュアーの本物の記録の写し（testdata/codex-review.jsonl）。
// Codex の記録は知識の読みを内訳に入れない（Codex のツールの記録にはパスが載らない）。トークンはターンの span（session_task.turn）の
// codex.turn.token_usage.* を andon issue trace と同じに数える（TestBreakdownCodexTokens）。
func TestBreakdownCodexPrompts(t *testing.T) {
	dir := t.TempDir()
	b, err := os.ReadFile(filepath.Join("testdata", "codex-review.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "issues", "S-0001-r1", "traces.jsonl"), string(b))
	r, err := BreakdownOf(dir, "S-0001-r1", nil, "reviewer", "")
	if err != nil || r == nil {
		t.Fatalf("内訳: %v %v", r, err)
	}
	// 見本のターンの span は input 4861135・cached 4272000・output 50098
	want := Tokens{Input: 4861135 - 4272000, Output: 50098, CacheRead: 4272000}
	if r.Interactions != 1 || r.Tokens != want || r.Knowledge != nil || r.LLMMs != 0 || len(r.Tools) != 0 {
		t.Errorf("Codex の内訳（プロンプト 1 つ・トークン %+v・知識の読みは無し）: %s", want, breakdownJSON(t, r))
	}
	if got := treeTokens(t, filepath.Join(dir, "issues", "S-0001-r1", "traces.jsonl")); got != r.Tokens {
		t.Errorf("内訳のトークン %+v が andon issue trace の木の和 %+v と違う", r.Tokens, got)
	}

	// 数えは andon issue trace の木と同じ: trace ごとに、根（親が無いか、親が自分か、親が置き場に無い）の打たれた turn/start が 1 つでもあれば
	// プロンプト 1 つ（木は同じ trace の根を全部そのターンの下に入れる）。置き場の span の下の turn/start は根でない。
	// どの形でも、内訳の数と木のプロンプト（根の interaction の turn/start）の数が揃うことを見る
	const tA, tB, tC, tD = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccccccccccccccc", "dddddddddddddddddddddddddddddddd"
	rid := func(id string) map[string]any { return map[string]any{"rpc.request_id": id} }
	for _, c := range []struct {
		name  string
		spans []spec
		want  int
	}{
		{"別の trace の根（親が無い・親が置き場に無い・親が自分・rpc.request_id が無い）", []spec{
			{tA, "c1", "", "turn/start", "", "01:00:00", "01:00:01", rid("6")},
			{tB, "c2", "ffffffffffffffff", "turn/start", "", "01:01:00", "01:01:01", rid("7")},
			{tC, "c3", "c3", "turn/start", "", "01:02:00", "01:02:01", rid("8")},
			{tD, "c6", "", "turn/start", "", "01:05:00", "01:05:01", nil}}, 4},
		{"同じ trace の根 2 つ", []spec{
			{tA, "c1", "", "turn/start", "", "01:00:00", "01:00:01", rid("6")},
			{tA, "c2", "", "turn/start", "", "01:01:00", "01:01:01", rid("7")}}, 1},
		{"同じ trace の、親が置き場に無い根と親が無い根", []spec{
			{tA, "c1", "", "turn/start", "", "01:00:00", "01:00:01", rid("6")},
			{tA, "c2", "ffffffffffffffff", "turn/start", "", "01:01:00", "01:01:01", rid("7")}}, 1},
		{"置き場の span の下", []spec{
			{tA, "s1", "", "session_loop", "", "01:03:00", "01:03:01", nil},
			{tA, "c4", "s1", "turn/start", "", "01:03:00", "01:03:01", rid("9")}}, 0},
		{"一時のスレッドのターンと同じ trace", []spec{
			{tA, "c5", "", "turn/start", "", "01:04:00", "01:04:01", rid("temporary-structured-turn-3cd0ca93")},
			{tA, "c1", "", "turn/start", "", "01:00:00", "01:00:01", rid("6")}}, 1},
		{"一時のスレッドのターンだけ", []spec{
			{tA, "c5", "", "turn/start", "", "01:04:00", "01:04:01", rid("temporary-structured-turn-3cd0ca93")}}, 0},
		{"turn/start 同士の親子の輪（木は置き場の順で先の span を根にする）", []spec{
			{tA, "c1", "c2", "turn/start", "", "01:00:00", "01:00:01", rid("6")},
			{tA, "c2", "c1", "turn/start", "", "01:01:00", "01:01:01", rid("7")}}, 1},
		{"turn/start とほかの span の親子の輪で、turn/start が先", []spec{
			{tA, "c1", "s1", "turn/start", "", "01:00:00", "01:00:01", rid("6")},
			{tA, "s1", "c1", "session_loop", "", "01:01:00", "01:01:01", nil}}, 1},
		{"turn/start とほかの span の親子の輪で、ほかの span が先", []spec{
			{tA, "s1", "c1", "session_loop", "", "01:01:00", "01:01:01", nil},
			{tA, "c1", "s1", "turn/start", "", "01:00:00", "01:00:01", rid("6")}}, 0},
		{"根から届く輪の下", []spec{
			{tA, "s0", "", "session_loop", "", "01:00:00", "01:00:01", nil},
			{tA, "c1", "s0", "turn/start", "", "01:00:00", "01:00:01", rid("6")},
			{tA, "s1", "c1", "run_turn", "", "01:00:00", "01:00:01", nil}}, 0},
		{"同じ span の行 2 つ", []spec{
			{tA, "c1", "", "turn/start", "", "01:00:00", "01:00:01", rid("6")},
			{tA, "c1", "", "turn/start", "", "01:00:00", "01:00:01", rid("6")}}, 1},
	} {
		put(t, filepath.Join(dir, "issues", "S-0002", "traces.jsonl"), line(t, "S-0002", "reviewer", c.spans...))
		w, err := BreakdownOf(dir, "S-0002", nil, "reviewer", "")
		if err != nil || w == nil {
			t.Fatalf("%s: 内訳: %v %v", c.name, w, err)
		}
		rd := &reader{}
		sps, _ := rd.spans(filepath.Join(dir, "issues", "S-0002", "traces.jsonl"))
		prompts := 0
		for _, n := range tree(sps) {
			if n.Kind == KindInteraction && n.Name == "turn/start" {
				prompts++
			}
		}
		if w.Interactions != c.want || prompts != c.want {
			t.Errorf("%s: 内訳の interactions %d・木のプロンプト %d（%d のはず）", c.name, w.Interactions, prompts, c.want)
		}
	}
	// 時刻の読めない親の下の turn/start: 木は親を落として turn/start を根にするので、内訳もプロンプト 1 つに数える
	raw := line(t, "S-0002", "reviewer",
		spec{tA, "s1", "", "session_loop", "", "01:03:00", "01:03:01", nil},
		spec{tA, "c4", "s1", "turn/start", "", "01:03:00", "01:03:01", rid("9")})
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	for _, sp := range doc["resourceSpans"].([]any)[0].(map[string]any)["scopeSpans"].([]any)[0].(map[string]any)["spans"].([]any) {
		if m := sp.(map[string]any); m["spanId"] == "s1" {
			m["startTimeUnixNano"] = "x"
		}
	}
	nb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "issues", "S-0002", "traces.jsonl"), string(nb)+"\n")
	if w, err := BreakdownOf(dir, "S-0002", nil, "reviewer", ""); err != nil || w == nil || w.Interactions != 1 {
		t.Errorf("時刻の読めない親の下の turn/start を根に数えない: %s %v", breakdownJSON(t, w), err)
	}
	// Claude Code の interaction は今までどおり全部数える（根でないものも）
	put(t, filepath.Join(dir, "issues", "S-0003", "traces.jsonl"), line(t, "S-0003", "worker",
		spec{tA, "i1", "", "claude_code.interaction", sessA, "01:06:00", "01:07:00", nil},
		spec{tA, "i2", "i1", "claude_code.interaction", sessA, "01:06:00", "01:07:00", nil}))
	if w, err := BreakdownOf(dir, "S-0003", nil, "worker", ""); err != nil || w == nil || w.Interactions != 2 {
		t.Errorf("Claude Code の interaction の数えが変わった: %s %v", breakdownJSON(t, w), err)
	}
}

// treeTokens は andon issue trace の木（tree）の根のトークンの和。
func treeTokens(t *testing.T, path string) Tokens {
	t.Helper()
	rd := &reader{}
	sps, _ := rd.spans(path)
	var sum Tokens
	for _, n := range tree(sps) {
		if n.Summary != nil {
			sum.add(n.Summary.Tokens)
		}
	}
	return sum
}

// 内訳の tokens は、claude_code.llm_request に加えて Codex のターンの span（session_task.turn）の codex.turn.token_usage.* を数える。
// 4 つへの分け方は andon issue trace と同じ（codexTokens）。同じ span は 1 つ、一時のスレッドのターンも数え（トークンを使っている）、
// 時刻の読めない span は木と同じに落とす。負の値（送り手の誤り）は数えない。どの形でも、木の根のトークンの和と揃う（負の出力を除く）。
func TestBreakdownCodexTokens(t *testing.T) {
	dir := t.TempDir()
	const tA, tB = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const p = "codex.turn.token_usage."
	use := func(in, read, write, out int) map[string]any {
		return map[string]any{p + "input_tokens": in, p + "cached_input_tokens": read, p + "cache_write_input_tokens": write, p + "output_tokens": out}
	}
	turn := func(tr, id, parent string, a map[string]any) spec {
		return spec{tr, id, parent, "session_task.turn", "", "01:00:01", "01:00:09", a}
	}
	start := func(tr, id, rid string) spec {
		return spec{tr, id, "", "turn/start", "", "01:00:00", "01:00:01", map[string]any{"rpc.request_id": rid}}
	}
	path := filepath.Join(dir, "issues", "S-0003", "traces.jsonl")
	for _, c := range []struct {
		name   string
		spans  []spec
		want   Tokens
		noTree bool // 木は負の値を足すので比べない
	}{
		{"ターン 1 つ", []spec{start(tA, "c1", "6"), turn(tA, "s1", "c1", use(100, 30, 20, 7))},
			Tokens{Input: 50, Output: 7, CacheRead: 30, CacheWrite: 20}, false},
		{"別の trace のターン 2 つは足す", []spec{
			start(tA, "c1", "6"), turn(tA, "s1", "c1", use(100, 30, 0, 7)),
			start(tB, "c2", "7"), turn(tB, "s2", "c2", use(10, 0, 0, 1))},
			Tokens{Input: 80, Output: 8, CacheRead: 30}, false},
		{"同じ span の行 2 つは 1 つ", []spec{
			start(tA, "c1", "6"), turn(tA, "s1", "c1", use(100, 30, 0, 7)), turn(tA, "s1", "c1", use(100, 30, 0, 7))},
			Tokens{Input: 70, Output: 7, CacheRead: 30}, false},
		{"一時のスレッドのターンも数える", []spec{
			start(tA, "c1", "temporary-structured-turn-3cd0ca93"), turn(tA, "s1", "c1", use(9, 5, 0, 1))},
			Tokens{Input: 4, Output: 1, CacheRead: 5}, false},
		{"Claude Code の呼び出しと合わせる", []spec{
			{tA, "l1", "", "claude_code.llm_request", sessA, "01:00:00", "01:00:10", map[string]any{"input_tokens": 2, "output_tokens": 50, "cache_read_tokens": 1000, "cache_creation_tokens": 100}},
			start(tB, "c1", "6"), turn(tB, "s1", "c1", use(100, 30, 20, 7)),
			{tA, "l2", "", "claude_code.llm_request", sessA, "01:00:20", "01:00:23", map[string]any{"input_tokens": 1, "output_tokens": 5}}},
			Tokens{Input: 53, Output: 62, CacheRead: 1030, CacheWrite: 120}, false},
		{"負のキャッシュの読みは 0 と読み、入力を増やさない", []spec{start(tA, "c1", "6"), turn(tA, "s1", "c1", use(100, -30, 0, 7))},
			Tokens{Input: 100, Output: 7}, false},
		{"キャッシュが入力より多ければ入力は 0", []spec{start(tA, "c1", "6"), turn(tA, "s1", "c1", use(10, 30, 0, 7))},
			Tokens{Output: 7, CacheRead: 30}, false},
		{"負の出力は数えない", []spec{start(tA, "c1", "6"), turn(tA, "s1", "c1", use(100, 30, 0, -7))},
			Tokens{Input: 70, CacheRead: 30}, true},
		{"ターンの span でない名前のトークンの属性は数えない", []spec{start(tA, "c1", "6"),
			{tA, "s1", "c1", "session_task.review", "", "01:00:01", "01:00:09", use(100, 30, 0, 7)}},
			Tokens{}, false},
		{"トークンの属性の無いターン", []spec{start(tA, "c1", "6"), turn(tA, "s1", "c1", nil)}, Tokens{}, false},
	} {
		put(t, path, line(t, "S-0003", "worker", c.spans...))
		b, err := BreakdownOf(dir, "S-0003", nil, "worker", "")
		if err != nil || b == nil {
			t.Fatalf("%s: 内訳: %v %v", c.name, b, err)
		}
		if b.Tokens != c.want {
			t.Errorf("%s: 内訳のトークン %+v（%+v のはず）", c.name, b.Tokens, c.want)
		}
		// llm_ms は claude_code.llm_request の長さ（10 秒と 3 秒）だけを足し、Codex のターンの長さ（8 秒）は足さない
		var llm int64
		for _, sp := range c.spans {
			switch sp.id {
			case "l1":
				llm += 10000
			case "l2":
				llm += 3000
			}
		}
		if b.LLMMs != llm {
			t.Errorf("%s: 内訳の llm_ms %d（%d のはず）", c.name, b.LLMMs, llm)
		}
		if got := treeTokens(t, path); !c.noTree && got != b.Tokens {
			t.Errorf("%s: 内訳のトークン %+v が andon issue trace の木の和 %+v と違う", c.name, b.Tokens, got)
		}
	}

	// 時刻の読めないターンの span: 木は span を落とすので、内訳も数えない（読める span は数える）
	raw := line(t, "S-0003", "worker", start(tA, "c1", "6"), turn(tA, "s1", "c1", use(100, 30, 0, 7)), turn(tA, "s2", "c1", use(10, 0, 0, 1)))
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	for _, sp := range doc["resourceSpans"].([]any)[0].(map[string]any)["scopeSpans"].([]any)[0].(map[string]any)["spans"].([]any) {
		if m := sp.(map[string]any); m["spanId"] == "s1" {
			m["endTimeUnixNano"] = "x"
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	put(t, path, string(out)+"\n")
	b, err := BreakdownOf(dir, "S-0003", nil, "worker", "")
	if err != nil || b == nil {
		t.Fatalf("時刻の読めない span: 内訳: %v %v", b, err)
	}
	if want := (Tokens{Input: 10, Output: 1}); b.Tokens != want {
		t.Errorf("時刻の読めない span: 内訳のトークン %+v（%+v のはず）", b.Tokens, want)
	}
	if got := treeTokens(t, path); got != b.Tokens {
		t.Errorf("時刻の読めない span: 内訳のトークン %+v が andon issue trace の木の和 %+v と違う", b.Tokens, got)
	}
}

func TestCICommand(t *testing.T) {
	for cmd, want := range map[string]bool{
		"gh pr checks 12 --watch":                                   true,
		"gh run watch 3 --exit-status":                              true,
		"andon issue checks S-0001":                                 true,
		"hc run --bg --name s-0001-ck -- andon issue checks S-0001": true,
		"andon issue check S-0001":                                  false,
		"andon issue show S-0001":                                   false,
		"echo andon issue checksum":                                 false,
	} {
		if got := ciCommand.MatchString(cmd); got != want {
			t.Errorf("%q: %v, want %v", cmd, got, want)
		}
	}
}
