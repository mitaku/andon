package trace

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 結果の記録の内訳 breakdown（docs/contract.md §19。ADR-0060 決めたこと 15）のうち、ハーネスの生の記録から数える部分。
// dispatcher が課題を片付けて outcome.json を書くとき、その課題の置き場（issues/<id>/）だけを読んで数える。
// レビュアーの課題の記録はレビュアーの課題の置き場にあるので、親の課題の内訳には入らない。
// 待ちのうち kanban の記録から数える分（問い・レビュー・端末が死んでいた間）は dispatcher が足す。

// topTools は内訳に残すツールの数（時間の長い順）。
const topTools = 10

// ciCommand は PR の checks を待つ command（Bash の全文 full_command に含まれれば、そのツールの時間を CI 待ちに数える）。
// andon issue checks は担当が checks の終わりを待つ口（worker skill §3 の 4）。
var ciCommand = regexp.MustCompile(`\b(?:gh\s+(?:pr\s+checks|run\s+watch)|andon\s+issue\s+checks)\b`)

// launchRoles は起動の記録の役（schema/launch.schema.json の role）。置き場の andon.role はこのどれかのときだけ使う。
var launchRoles = map[string]bool{"worker": true, "reviewer": true, "chief-engineer": true, "chief-of-staff": true}

// Breakdown は outcome.json の breakdown（schema/outcome.schema.json）。
type Breakdown struct {
	Role         *string        `json:"role"`
	Coverage     Coverage       `json:"coverage"`
	Interactions int            `json:"interactions"`
	LLMMs        int64          `json:"llm_ms"`
	ToolMs       int64          `json:"tool_ms"`
	BlockedMs    int64          `json:"blocked_ms"`
	Tokens       Tokens         `json:"tokens"`
	Errors       BreakdownError `json:"errors"`
	Tools        []ToolUse      `json:"tools"`
	Waits        BreakdownWaits `json:"waits"`
	// Knowledge は知識の読み（ADR-0061 決めたこと 16）。Claude Code の span（claude_code.）が 1 つも無い内訳には無い
	// （Codex の記録はツールの記録にパスが載らないので、0 回と分けて「記録なし」にする）。
	Knowledge *Knowledge `json:"knowledge,omitempty"`
}

// Coverage は起動の記録のセッションのうち、生の記録に span が 1 つでもあったものの数。
type Coverage struct {
	Sessions int `json:"sessions"`
	Traced   int `json:"traced"`
}

type BreakdownError struct {
	LLM  int `json:"llm"`
	Tool int `json:"tool"`
}

// ToolUse はツールの名前（Bash は最初の語も）ごとの数え。
type ToolUse struct {
	Name   string  `json:"name"`
	Argv0  *string `json:"argv0"`
	Count  int     `json:"count"`
	Ms     int64   `json:"ms"`
	Errors int     `json:"errors"`
}

// BreakdownWaits は待ちの内訳。CIMs だけをここで数え、ほかは dispatcher が kanban の記録から足す。
type BreakdownWaits struct {
	QuestionMs int64 `json:"question_ms"`
	ReviewMs   int64 `json:"review_ms"`
	CIMs       int64 `json:"ci_ms"`
	GoneMs     int64 `json:"gone_ms"`
}

// BreakdownOf は、ハーネスの記録のプロジェクトの置き場 dir の、課題 id の生の記録（traces.jsonl・logs.jsonl）を内訳にまとめる。
// sessions は起動の記録のセッション（outcome.json の sessions[] と同じ並び。id の決まらないものは ""）、role は起動の記録の役
// （無ければ ""。そのときは記録の resource 属性 andon.role が起動の記録の役のどれかなら、それを使う）。
// 生の記録が 1 行も無ければ nil（breakdown は null）。ファイルがあるのに読めなければ誤り。JSON として読めない行は飛ばす。
// 同じ span（traceId と spanId が同じ）は 1 つに数える。dispatcher の見回りの中で読むので、数えに使う属性だけを持って読む
// （Codex のレビュアーの記録は 1 本で数十 MB になる）。wiki はセルの wiki の置き場（WikiDir。知識の読みを数える）。
func BreakdownOf(dir, id string, sessions []string, role, wiki string) (*Breakdown, error) {
	r := &reader{o: Options{Otel: dir}}
	base := filepath.Join(dir, "issues", id)
	nlogs := 0
	if r.lines(filepath.Join(base, "logs.jsonl"), func(int, []byte) { nlogs++ }) == fileUnreadable {
		return nil, fmt.Errorf("ハーネスの記録 %s が読めない", r.skipped[len(r.skipped)-1].File)
	}
	var (
		spans    []*span
		seen     = map[string]bool{} // 数える span（trace/span の id）
		sessSeen = map[string]bool{} // span が運んだセッションの id
		resRole  string
		ntraces  int
		all      []turnNode // 置き場の span の全部（Codex のプロンプトの根を andon issue trace の木と同じに決める）
		allSeen  = map[string]bool{}
		codexTok Tokens // Codex のターンの span（session_task.turn）のトークン
	)
	st := r.lines(filepath.Join(base, "traces.jsonl"), func(n int, b []byte) {
		ntraces++
		var line lightLine
		if json.Unmarshal(b, &line) != nil {
			return
		}
		for _, rs := range line.ResourceSpans {
			res := rs.Resource.attrs()
			if s, _ := res["andon.role"].(string); resRole == "" && launchRoles[s] {
				resRole = s
			}
			for _, ss := range rs.ScopeSpans {
				for _, x := range ss.Spans {
					attrs := attrsLight(x.Attributes)
					if _, ok := attrs["session.id"]; !ok {
						if v, ok := res["session.id"]; ok {
							attrs["session.id"] = v
						}
					}
					for _, k := range sessionKeys {
						if v, ok := attrs[k].(string); ok && v != "" {
							sessSeen[v] = true
						}
					}
					if x.TraceID == "" || x.SpanID == "" {
						continue
					}
					start, ok1 := lightNanos(x.Start)
					end, ok2 := lightNanos(x.End)
					// andon issue trace の木は時刻の読めない span を落とす（parseSpan）。親子の表も同じに落とす
					if key := x.TraceID + "/" + x.SpanID; ok1 && ok2 && !allSeen[key] {
						allSeen[key] = true
						n := turnNode{key: key, trace: x.TraceID, prompt: x.Name == codexTurn && codexPrompt(&span{attrs: attrs})}
						if x.Parent != "" && x.Parent != x.SpanID {
							n.parent = x.TraceID + "/" + x.Parent
						}
						all = append(all, n)
						if x.Name == codexTurnTask {
							t := codexTokens(attrs)
							add(&codexTok.Input, t.Input)
							add(&codexTok.Output, t.Output)
							add(&codexTok.CacheRead, t.CacheRead)
							add(&codexTok.CacheWrite, t.CacheWrite)
						}
					}
					if !strings.HasPrefix(x.Name, "claude_code.") {
						continue
					}
					if !ok1 || !ok2 || seen[x.TraceID+"/"+x.SpanID] {
						continue
					}
					seen[x.TraceID+"/"+x.SpanID] = true
					code, _ := lightInt(x.Status.Code)
					spans = append(spans, &span{trace: x.TraceID, id: x.SpanID, parent: x.Parent, name: x.Name,
						start: start, end: end, attrs: attrs, status: int(code)})
				}
			}
		}
	})
	if st == fileUnreadable {
		return nil, fmt.Errorf("ハーネスの記録 %s が読めない", r.skipped[len(r.skipped)-1].File)
	}
	if nlogs == 0 && ntraces == 0 {
		return nil, nil
	}
	b := count(spans)
	b.Interactions += codexPrompts(all)
	add(&b.Tokens.Input, codexTok.Input)
	add(&b.Tokens.Output, codexTok.Output)
	add(&b.Tokens.CacheRead, codexTok.CacheRead)
	add(&b.Tokens.CacheWrite, codexTok.CacheWrite)
	if len(spans) > 0 {
		b.Knowledge = knowledge(spans, wiki)
	}
	b.Coverage.Sessions = len(sessions)
	for _, s := range sessions {
		if s != "" && sessSeen[s] {
			b.Coverage.Traced++
		}
	}
	if role == "" {
		role = resRole
	}
	if role != "" {
		b.Role = &role
	}
	return b, nil
}

// sessionKeys は span がセッションの id を運ぶ属性（Claude Code は session.id、Codex は conversation.id）。
var sessionKeys = []string{"session.id", "gen_ai.conversation.id", "conversation.id"}

// keptAttrs は内訳の数えに使う属性（ほかは持たない）。
var keptAttrs = map[string]bool{
	"session.id": true, "gen_ai.conversation.id": true, "conversation.id": true, "andon.role": true, "rpc.request_id": true,
	"tool_name": true, "gen_ai.tool.name": true, "bash_argv0": true, "full_command": true, "success": true, "file_path": true,
	"input_tokens": true, "output_tokens": true, "cache_read_tokens": true, "cache_creation_tokens": true,
	"codex.turn.token_usage.input_tokens": true, "codex.turn.token_usage.cached_input_tokens": true,
	"codex.turn.token_usage.cache_write_input_tokens": true, "codex.turn.token_usage.output_tokens": true,
}

// lightLine は置き場の traces.jsonl の 1 行のうち、内訳に使う所。
type lightLine struct {
	ResourceSpans []struct {
		Resource   lightAttrs `json:"resource"`
		ScopeSpans []struct {
			Spans []struct {
				TraceID    string          `json:"traceId"`
				SpanID     string          `json:"spanId"`
				Parent     string          `json:"parentSpanId"`
				Name       string          `json:"name"`
				Start      json.RawMessage `json:"startTimeUnixNano"`
				End        json.RawMessage `json:"endTimeUnixNano"`
				Attributes []lightAttr     `json:"attributes"`
				Status     struct {
					Code json.RawMessage `json:"code"`
				} `json:"status"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type lightAttrs struct {
	Attributes []lightAttr `json:"attributes"`
}

func (a lightAttrs) attrs() map[string]any { return attrsLight(a.Attributes) }

type lightAttr struct {
	Key   string `json:"key"`
	Value struct {
		String *string         `json:"stringValue"`
		Int    json.RawMessage `json:"intValue"`
		Bool   *bool           `json:"boolValue"`
	} `json:"value"`
}

// attrsLight は属性の並びのうち keptAttrs のものを、文字列・int64・真偽値の値で返す。
func attrsLight(list []lightAttr) map[string]any {
	out := map[string]any{}
	for _, a := range list {
		if !keptAttrs[a.Key] {
			continue
		}
		switch {
		case a.Value.String != nil:
			out[a.Key] = *a.Value.String
		case a.Value.Bool != nil:
			out[a.Key] = *a.Value.Bool
		case len(a.Value.Int) > 0:
			if n, ok := lightInt(a.Value.Int); ok {
				out[a.Key] = n
			}
		}
	}
	return out
}

// lightInt は OTLP の JSON の 64 ビットの整数（文字列か数）を読む。
func lightInt(raw json.RawMessage) (int64, bool) {
	s := strings.Trim(string(raw), `"`)
	if s == "" || s == "null" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

func lightNanos(raw json.RawMessage) (time.Time, bool) {
	n, ok := lightInt(raw)
	if !ok || n <= 0 {
		return time.Time{}, false
	}
	return time.Unix(0, n).UTC(), true
}

// turnNode は置き場の span 1 つの親子だけ（Codex のプロンプトの根を決める）。parent は親の trace/span の id（無いか自分なら ""）。
type turnNode struct {
	key, trace, parent string
	prompt             bool // 打たれたプロンプトのターンの turn/start（codexPrompt）
}

// codexPrompts は Codex の打たれたプロンプトの数。andon issue trace の木（tree）と同じに根を決める: 親が無いか親が置き場に無い span を
// 根にし、根から届かない span（親子の輪）は置き場の順に 1 つずつ根にする。根の打たれた turn/start を trace ごとに 1 つに数える
// （tree は同じ trace の根をそのターンの下に入れ、プロンプト 1 つ分にする）。
func codexPrompts(nodes []turnNode) int {
	idx := make(map[string]int, len(nodes))
	for i, n := range nodes {
		idx[n.key] = i
	}
	children := map[int][]int{}
	var roots []int
	for i, n := range nodes {
		if p, ok := idx[n.parent]; ok && n.parent != "" && p != i {
			children[p] = append(children[p], i)
			continue
		}
		roots = append(roots, i)
	}
	reached := make([]bool, len(nodes))
	mark := func(i int) {
		stack := []int{i}
		for len(stack) > 0 {
			j := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if reached[j] {
				continue
			}
			reached[j] = true
			stack = append(stack, children[j]...)
		}
	}
	for _, r := range roots {
		mark(r)
	}
	for i := range nodes {
		if !reached[i] {
			roots = append(roots, i)
			mark(i)
		}
	}
	traces := map[string]bool{}
	for _, r := range roots {
		if nodes[r].prompt {
			traces[nodes[r].trace] = true
		}
	}
	return len(traces)
}

// count は span を数える。サブエージェントの span は親のセッションの span の下に入るので、同じ課題の数に入る。
//   - interactions: claude_code.interaction の数（プロンプトの数）。Codex の打たれたプロンプトの数（codexPrompts）は BreakdownOf が足す。
//   - llm_ms・tokens・errors.llm: claude_code.llm_request の全部（サブエージェントのものも）。Codex のターンの span（session_task.turn）の
//     トークン（codexTokens）は BreakdownOf が tokens に足す。
//   - tool_ms: ほかのツールの下でない claude_code.tool の時間の合計（サブエージェントを走らせるツールの時間は、その中を含む）。
//   - tools・errors.tool: claude_code.tool の全部。失敗は span の success が false か status が ERROR、または下の
//     claude_code.tool.execution がそうであるもの。
//   - blocked_ms: claude_code.tool.blocked_on_user の時間の合計（権限の確かめを待った時間）。
//   - waits.ci_ms: Bash の全文が PR の checks を待つ command のツールと、hc run --bg で裏に回した checks の端末を
//     hc wait で待ったツールと、その端末を回してから初めて名指すまで（hcWaits）の時間を、重なりを1回にして合わせたもの。
func count(spans []*span) *Breakdown {
	b := &Breakdown{Tools: []ToolUse{}}
	byID := map[string]*span{}
	for _, sp := range spans {
		byID[sp.trace+"/"+sp.id] = sp
	}
	underTool := map[*span]bool{}
	var nested func(sp *span, depth int) bool
	nested = func(sp *span, depth int) bool {
		if v, ok := underTool[sp]; ok {
			return v
		}
		underTool[sp] = false // 輪になった親子（送り手の誤り）で止まる
		p := byID[sp.trace+"/"+sp.parent]
		v := false
		if p != nil && p != sp && sp.parent != "" && depth < len(spans) {
			v = p.name == "claude_code.tool" || nested(p, depth+1)
		}
		underTool[sp] = v
		return v
	}
	failedExec := map[*span]bool{}
	for _, sp := range spans {
		if sp.name == "claude_code.tool.execution" && failed(sp) {
			if p := byID[sp.trace+"/"+sp.parent]; p != nil {
				failedExec[p] = true
			}
		}
	}
	type key struct{ name, argv0 string }
	tools := map[key]*ToolUse{}
	var ci []interval
	for _, sp := range spans {
		d := ms(sp)
		switch sp.name {
		case "claude_code.interaction":
			b.Interactions++
		case "claude_code.llm_request":
			b.LLMMs += d
			add(&b.Tokens.Input, intAttr(sp.attrs, "input_tokens"))
			add(&b.Tokens.Output, intAttr(sp.attrs, "output_tokens"))
			add(&b.Tokens.CacheRead, intAttr(sp.attrs, "cache_read_tokens"))
			add(&b.Tokens.CacheWrite, intAttr(sp.attrs, "cache_creation_tokens"))
			if failed(sp) {
				b.Errors.LLM++
			}
		case "claude_code.tool.blocked_on_user":
			b.BlockedMs += d
		case "claude_code.tool":
			if !nested(sp, 0) {
				b.ToolMs += d
			}
			bad := failed(sp) || failedExec[sp]
			if bad {
				b.Errors.Tool++
			}
			name, argv0 := toolName(sp)
			k := key{name, ""}
			if argv0 != nil {
				k.argv0 = *argv0
			}
			t := tools[k]
			if t == nil {
				t = &ToolUse{Name: name, Argv0: argv0}
				tools[k] = t
			}
			t.Count++
			t.Ms += d
			if bad {
				t.Errors++
			}
			if cmd, _ := sp.attrs["full_command"].(string); ciCommand.MatchString(cmd) {
				ci = append(ci, interval{sp.start, sp.end})
			}
		}
	}
	for _, t := range tools {
		b.Tools = append(b.Tools, *t)
	}
	sort.Slice(b.Tools, func(i, j int) bool {
		x, y := b.Tools[i], b.Tools[j]
		if x.Ms != y.Ms {
			return x.Ms > y.Ms
		}
		if x.Name != y.Name {
			return x.Name < y.Name
		}
		return argv(x) < argv(y)
	})
	if len(b.Tools) > topTools {
		b.Tools = b.Tools[:topTools]
	}
	b.Waits.CIMs = covered(append(ci, hcWaits(spans)...))
	return b
}

// hcRun・hcTarget は Bash の全文の中の hc run と、端末を名指す hc wait・get・read・rm・kill（後ろの引数は、次の区切り
// 〈; & | ) 改行〉の前まで）。
var (
	hcRun    = regexp.MustCompile("(?:^|[\\s;&|(`])hc\\s+run\\b([^;&|()`\\n]*)")
	hcTarget = regexp.MustCompile("(?:^|[\\s;&|(`])hc\\s+(wait|get|read|rm|kill)\\b([^;&|()`\\n]*)")
	// hcAddr は hc の宛先（t7・vps/t7）。t の後ろは hc が端末を作るたびに 1 つ進める 36 進の数。
	hcAddr = regexp.MustCompile(`^(?:([^/\s]+)/)?t([0-9a-z]+)$`)
)

// hcRunValues・hcTargetValues は値を取る旗（hc run --help・hc wait --help・hc read --help）。
var (
	hcRunValues    = map[string]bool{"--name": true, "--cwd": true, "--on": true, "--label": true, "--parent": true, "--timeout": true}
	hcTargetValues = map[string]bool{"--children": true, "--output": true, "--timeout": true, "--lines": true}
)

// hcLaunch は hc run --bg で裏に回した端末 1 つ。
type hcLaunch struct {
	name, on string
	ci       bool // 回した command が PR の checks を待つ
	pos      hcPos
}

// hcUse は hc wait・get・read・rm・kill が端末を名指した所 1 つ。
type hcUse struct {
	verb, target string
	pos          hcPos
}

// hcPos は全文の中の位置（セッションの中の Bash の順と、全文の中の文字の位置）。
type hcPos struct{ span, off int }

func (a hcPos) before(b hcPos) bool { return a.span < b.span || (a.span == b.span && a.off < b.off) }

// hcWaits は、hc run --bg で裏に回した checks の端末を hc wait で待った Bash のツールの区間と、その端末を回した Bash の始まりから
// 初めて名指した Bash の始まりまでの区間（hc wait を打たずに終わりの知らせで待つ形の待ち）。
// 記録にはツールの出力が無く、hc run が返した宛先（t7 など）は読めない。そこでセッションごとに、hc が宛先を端末を作った順に
// 進めることを使って結ぶ。hc wait・get・read・rm・kill が名指した宛先を機械ごとに小さい順に並べ、宛先ごとに、前の宛先に結んだ
// 端末より後に回した端末のうち、その宛先を初めて名指した所より前に回した一番早いものに結ぶ（担当は回した端末を待つか hc rm・
// hc kill で片付けるので、回した端末の宛先はどれも記録に出る）。--name の名前で名指せば、その名前の端末と読み、その端末は
// 宛先を結ぶ候補から外す。
// 変数（$a）で名指すものは宛先が読めないので結ばない。
func hcWaits(spans []*span) []interval {
	bySess := map[string][]*span{}
	var order []string
	for _, sp := range spans {
		if sp.name != "claude_code.tool" {
			continue
		}
		if cmd, _ := sp.attrs["full_command"].(string); !strings.Contains(cmd, "hc") {
			continue
		}
		s, _ := sp.attrs["session.id"].(string)
		if _, ok := bySess[s]; !ok {
			order = append(order, s)
		}
		bySess[s] = append(bySess[s], sp)
	}
	var out []interval
	for _, s := range order {
		list := bySess[s]
		sort.SliceStable(list, func(i, j int) bool { return list[i].start.Before(list[j].start) })
		var (
			launches []hcLaunch
			uses     [][]hcUse // Bash ごと
			first    = map[string]hcPos{}
			named    = map[string]hcLaunch{} // --name の名前 → 回した端末
		)
		for i, sp := range list {
			cmd, _ := sp.attrs["full_command"].(string)
			cmd = strings.ReplaceAll(cmd, "\\\n", " ") // 行末の \ で続けた行は 1 行に読む
			u := hcUses(cmd, i)
			uses = append(uses, u)
			for _, x := range u {
				if _, ok := first[x.target]; !ok {
					first[x.target] = x.pos
				}
			}
			for _, l := range hcBgLaunches(cmd, i) {
				launches = append(launches, l)
				if l.name != "" {
					named[l.name] = l
				}
			}
		}
		// 名前で名指した端末は名前で結んだので、宛先を結ぶ候補から外す（残すと、あとの宛先がその端末に結ばれてずれる）
		var cand []hcLaunch
		for _, l := range launches {
			if _, ok := first[l.name]; l.name == "" || !ok {
				cand = append(cand, l)
			}
		}
		bound := hcBindLaunch(cand, first)
		for k, l := range named {
			bound[k] = l
		}
		ci := map[string]bool{}
		for t, l := range bound {
			ci[t] = l.ci
			// 裏に回した checks の端末は、回してから初めて名指すまで（終わりの知らせを受けて hc read・rm で読む・片付けるまで）も
			// CI 待ちに数える。hc wait を打たずに知らせで待つ担当（worker skill §3 の 4）の待ちは、ツールの時間に出ない
			if p, ok := first[t]; ok && l.ci && l.pos.before(p) && list[l.pos.span].start.Before(list[p.span].start) {
				out = append(out, interval{list[l.pos.span].start, list[p.span].start})
			}
		}
		for i, sp := range list {
			for _, x := range uses[i] {
				if x.verb == "wait" && ci[x.target] {
					out = append(out, interval{sp.start, sp.end})
					break
				}
			}
		}
	}
	return out
}

// hcBind は宛先（first は宛先を初めて名指した所）を回した端末に結び、宛先 → checks の端末か を返す。
func hcBind(launches []hcLaunch, first map[string]hcPos) map[string]bool {
	out := map[string]bool{}
	for t, l := range hcBindLaunch(launches, first) {
		out[t] = l.ci
	}
	return out
}

// hcBindLaunch は hcBind と同じに結び、宛先 → 結んだ端末 を返す。
func hcBindLaunch(launches []hcLaunch, first map[string]hcPos) map[string]hcLaunch {
	type addr struct {
		target, on, num string
		pos             hcPos
	}
	byOn := map[string][]addr{}
	for t, p := range first {
		if m := hcAddr.FindStringSubmatch(t); m != nil {
			byOn[m[1]] = append(byOn[m[1]], addr{t, m[1], m[2], p})
		}
	}
	out := map[string]hcLaunch{}
	for on, list := range byOn {
		sort.Slice(list, func(i, j int) bool { // 36 進の数の小さい順（桁の少ない順、同じ桁なら字の順）
			if len(list[i].num) != len(list[j].num) {
				return len(list[i].num) < len(list[j].num)
			}
			return list[i].num < list[j].num
		})
		j := 0
		for _, a := range list {
			for k := j; k < len(launches); k++ {
				if l := launches[k]; l.on == on && l.pos.before(a.pos) {
					out[a.target] = l
					j = k + 1
					break
				}
			}
		}
	}
	return out
}

// hcUses は全文の中の hc wait・get・read・rm・kill が名指す端末（宛先か名前）。--children で待つものと、変数や command で
// 名指すものは除く。
func hcUses(cmd string, span int) []hcUse {
	var out []hcUse
	for _, m := range hcTarget.FindAllStringSubmatchIndex(cmd, -1) {
		verb := cmd[m[2]:m[3]]
		f := strings.Fields(cmd[m[4]:m[5]])
		for i := 0; i < len(f); i++ {
			a := f[i]
			if strings.HasPrefix(a, "-") {
				if hcTargetValues[a] {
					i++
				}
				if a == "--children" || strings.HasPrefix(a, "--children=") {
					break
				}
				continue
			}
			if t := strings.Trim(a, `"'`); t != "" && !strings.ContainsAny(t, "$`\"'") {
				out = append(out, hcUse{verb, t, hcPos{span, m[2]}})
			}
			break
		}
	}
	return out
}

// hcBgLaunches は全文の中の hc run --bg（旗の後ろが回す command）。
func hcBgLaunches(cmd string, span int) []hcLaunch {
	var out []hcLaunch
	for _, m := range hcRun.FindAllStringSubmatchIndex(cmd, -1) {
		f := strings.Fields(cmd[m[2]:m[3]])
		l := hcLaunch{pos: hcPos{span, m[2]}}
		bg := false
		i := 0
		for ; i < len(f) && strings.HasPrefix(f[i], "-"); i++ {
			a := f[i]
			if a == "--" {
				i++
				break
			}
			v := ""
			if hcRunValues[a] && i+1 < len(f) {
				v = strings.Trim(f[i+1], `"'`)
			}
			switch {
			case a == "--bg":
				bg = true
			case a == "--name":
				l.name = v
			case a == "--on":
				l.on = v
			case strings.HasPrefix(a, "--name="):
				l.name = strings.Trim(strings.TrimPrefix(a, "--name="), `"'`)
			case strings.HasPrefix(a, "--on="):
				l.on = strings.Trim(strings.TrimPrefix(a, "--on="), `"'`)
			}
			if hcRunValues[a] {
				i++
			}
		}
		if !bg {
			continue
		}
		if i < len(f) {
			l.ci = ciCommand.MatchString(strings.Join(f[i:], " "))
		}
		out = append(out, l)
	}
	return out
}

func argv(t ToolUse) string {
	if t.Argv0 == nil {
		return ""
	}
	return "\x00" + *t.Argv0 // nil を "" の argv0 より前にする
}

// add は送り手の数を足す。負の値（送り手の誤り）は数えに入れず、和は int64 の上限で止める（内訳は schema の 0 以上を守る）。
func add(sum *int64, v int64) {
	if v <= 0 {
		return
	}
	if *sum > math.MaxInt64-v {
		*sum = math.MaxInt64
		return
	}
	*sum += v
}

// toolName はツールの名前と、Bash なら最初の語（bash_argv0、無ければ full_command の最初の語）。
func toolName(sp *span) (string, *string) {
	name, _ := sp.attrs["tool_name"].(string)
	if name == "" {
		name, _ = sp.attrs["gen_ai.tool.name"].(string)
	}
	if name == "" {
		name = "unknown"
	}
	if name != "Bash" {
		return name, nil
	}
	a, _ := sp.attrs["bash_argv0"].(string)
	if a == "" {
		cmd, _ := sp.attrs["full_command"].(string)
		if f := strings.Fields(cmd); len(f) > 0 {
			a = f[0]
		}
	}
	if a == "" {
		return name, nil
	}
	return name, &a
}

func failed(sp *span) bool {
	ok, has := sp.attrs["success"].(bool)
	return (has && !ok) || sp.status == 2
}

// ms は span の長さ（ミリ秒。終わりが始まりより前なら 0）。
func ms(sp *span) int64 {
	if d := sp.end.Sub(sp.start); d > 0 {
		return d.Milliseconds()
	}
	return 0
}

type interval struct{ from, to time.Time }

// covered は区間を重なりを1回にして合わせた長さ（ミリ秒）。
func covered(in []interval) int64 {
	sort.Slice(in, func(i, j int) bool { return in[i].from.Before(in[j].from) })
	var total time.Duration
	var cur *interval
	for i := range in {
		x := in[i]
		if !x.to.After(x.from) {
			continue
		}
		if cur != nil && !x.from.After(cur.to) {
			if x.to.After(cur.to) {
				cur.to = x.to
			}
			continue
		}
		if cur != nil {
			total += cur.to.Sub(cur.from)
		}
		c := x
		cur = &c
	}
	if cur != nil {
		total += cur.to.Sub(cur.from)
	}
	return total.Milliseconds()
}
