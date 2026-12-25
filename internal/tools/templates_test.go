package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"andon/internal/agy"
)

// launchLines はプロファイル（package/templates/*.md）の command と resume の行を "<ファイル>: <行>" で返す。
func launchLines(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "package", "templates", "*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("template が無い: %v", err)
	}
	var lines []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "command:") || strings.HasPrefix(l, "resume:") {
				lines = append(lines, filepath.Base(f)+": "+l)
			}
		}
	}
	return lines
}

// passesToolsEnv は行が andon tools env を、役のプログラムを起動する env に渡すか（andon otel env の隣。ADR-0063 決めたこと 10）。
// 注釈や別の command の env に書いても効かないので、env の語の並びの中にあることを見る。
func passesToolsEnv(l string) bool {
	return strings.Contains(l, "env $(andon otel env) $(andon tools env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 ENABLE_CLAUDEAI_MCP_SERVERS=false claude ") ||
		strings.Contains(l, "env $(andon otel env --codex-env) $(andon tools env) codex ") ||
		strings.Contains(l, "env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy ")
}

// 受け入れ条件 6: package/templates/ の 20 行（ADR-0063 の 17 行と、ADR-0070 の agy-review の 2 行と、ADR-0082 の Chief of Staff の resume の 1 行）が、
// どれも $(andon tools env) を env に渡している。
func TestTemplatesPassToolsEnv(t *testing.T) {
	lines := launchLines(t)
	if len(lines) != 20 {
		t.Errorf("command・resume の行が %d 行（ADR-0063 の 17 行と ADR-0070 の 2 行と ADR-0082 の 1 行で 20 行。足したなら同じ句を渡して数を直す）", len(lines))
	}
	for _, l := range lines {
		if !passesToolsEnv(l) {
			t.Errorf("andon tools env を env に渡していない: %s", l)
		}
	}
	// 検査が当たる場合があること: 渡さない行・env の外に書いた行を作ると落ちる
	for _, l := range lines {
		for _, broken := range []string{
			strings.Replace(l, " $(andon tools env)", "", 1),
			strings.Replace(l, " $(andon tools env)", "", 1) + " # $(andon tools env)",
		} {
			if passesToolsEnv(broken) {
				t.Errorf("渡さない行を通した: %s", broken)
			}
		}
	}
}

// claudeHead は Claude Code を起動する行の env の並び。ENABLE_CLAUDEAI_MCP_SERVERS=false は claude.ai のコネクタ
// （Gmail・Drive など。役は使わない）の道具の定義を要求から外す。外さないと最初の呼び出しの3割を占める。
const claudeHead = "env $(andon otel env) $(andon tools env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 ENABLE_CLAUDEAI_MCP_SERVERS=false claude "

// claudeLineRe は Claude Code を起動する行（launchLines の "<ファイル>: " つき）の形。頭は session を読んで claudeHead の env で
// claude を起動する1つの command に固定し（その前に置いてよいのは、Chief of Staff の再開の合図の句 andon terminal arm; だけ。ADR-0082 決めたこと 6）、claude の後ろは旗と値の字だけにする（注釈・区切り・引用符・展開を許さない）。
// カンマは --disallowedTools の値で道具の名前を区切る字で、shell には特別な意味が無い。
// 後ろの session の句（${s:+--session-id "$s"} か --resume "$s"）は dropsConnectors が先に外す。
var claudeLineRe = regexp.MustCompile(`^[a-z0-9-]+\.md: (command|resume): (andon terminal arm; )?s=\$\(andon issue session\); ` +
	regexp.QuoteMeta(claudeHead) + `[A-Za-z0-9 ,./_=:-]*$`)

// remoteArg は Chief of Staff の行だけが claude のすぐ後ろに置く、Remote Control につなぐ引数の置き換え（ADR-0095 決めたこと 7）。
const remoteArg = "$(andon terminal remote) "

// dropsConnectors は行が、役の claude を起動する env に ENABLE_CLAUDEAI_MCP_SERVERS=false を渡し、ほかで上書きしないか。
// 字面の部分一致では、注釈・前に置いた別の command・引用符の中に書いた行も通るので、行の全体を形に照らす。
// claude の設定（--settings の env）は環境変数を上書きしうるので、--settings を渡す行も通さない。
func dropsConnectors(l string) bool {
	code := strings.TrimSuffix(strings.TrimSuffix(l, ` ${s:+--session-id "$s"}`), ` --resume "$s"`)
	if strings.HasPrefix(l, "chief-of-staff.md: ") {
		code = strings.Replace(code, claudeHead+remoteArg, claudeHead, 1)
	}
	return claudeLineRe.MatchString(code) &&
		strings.Count(l, "ENABLE_CLAUDEAI_MCP_SERVERS") == 1 &&
		!strings.Contains(code, "--settings")
}

// Claude Code を起動する 14 行（担当・レビュアー・Chief of Staff・Chief Engineer）が、どれも claude.ai のコネクタを外す。
func TestTemplatesDropClaudeAIConnectors(t *testing.T) {
	n := 0
	for _, l := range launchLines(t) {
		if !strings.Contains(l, " claude ") {
			continue
		}
		n++
		if !dropsConnectors(l) {
			t.Errorf("claude.ai のコネクタを外していない（ENABLE_CLAUDEAI_MCP_SERVERS=false を claude の env に渡す）: %s", l)
		}
		// 検査が当たる場合があること: 外した行・claude の引数に回した行・値を変えた行・注釈に書いた行は落ちる
		bare := strings.Replace(l, " ENABLE_CLAUDEAI_MCP_SERVERS=false", "", 1)
		for _, broken := range []string{
			bare,
			strings.Replace(bare, " claude ", " claude ENABLE_CLAUDEAI_MCP_SERVERS=false ", 1),
			strings.Replace(l, "ENABLE_CLAUDEAI_MCP_SERVERS=false", "ENABLE_CLAUDEAI_MCP_SERVERS=true", 1),
			bare + " # " + claudeHead,
			bare + "\t# " + claudeHead,     // タブの後ろの注釈
			bare + ";#" + claudeHead,       // ; の後ろの注釈
			bare + " '" + claudeHead + "'", // 引用符に入れて claude の引数にした
			// 前に置いた使い捨ての command だけが持ち、役の claude は持たない
			strings.Replace(bare, "; env ", "; "+claudeHead+"--version >/dev/null; env ", 1),
			// 後ろで claude の設定から上書きした
			strings.Replace(l, " claude ", ` claude --settings {"env":{"ENABLE_CLAUDEAI_MCP_SERVERS":"true"}} `, 1),
			// 同じ道の変種: && で並べた後ろの command・二重引用符・バッククォート・引用符の要らない --settings
			bare + " && " + claudeHead + "--version",
			bare + ` "` + claudeHead + `"`,
			bare + " `" + claudeHead + "`",
			strings.Replace(l, " claude ", " claude --settings=/tmp/env.json ", 1),
		} {
			if dropsConnectors(broken) {
				t.Errorf("外さない行を通した: %s", broken)
			}
		}
	}
	if n != 14 {
		t.Errorf("Claude Code を起動する行が %d 行（14 行のはず。足したなら同じ並びを渡して数を直す）", n)
	}
}

// placesRemote は、Chief of Staff の行なら claude のすぐ後ろに remoteArg を1つだけ持ち、ほかの行なら andon terminal remote に触れないか。
// 旗 --remote-control（別名 --rc）を直に書いた行（オーナーが選んでいなくてもつながる）は、どの行でも通さない。
func placesRemote(l string) bool {
	n := strings.Count(l, "terminal remote")
	if strings.Contains(l, "--remote-control") || regexp.MustCompile(` --rc\b`).MatchString(l) {
		return false
	}
	if strings.HasPrefix(l, "chief-of-staff.md: ") {
		return n == 1 && strings.Contains(l, claudeHead+remoteArg+"--")
	}
	return n == 0
}

// ADR-0095 受け入れ条件 5: Chief of Staff の command と resume の 2 行だけが、claude のすぐ後ろに $(andon terminal remote) を持つ。
func TestOnlyChiefOfStaffTemplatePlacesRemote(t *testing.T) {
	n := 0
	for _, l := range launchLines(t) {
		if !placesRemote(l) {
			t.Errorf("$(andon terminal remote) の置き所が違う: %s", l)
		}
		if !strings.HasPrefix(l, "chief-of-staff.md: ") {
			// 検査が当たる場合があること: ほかの template に足した行は落ちる
			for _, arg := range []string{remoteArg, "--remote-control ", "--rc "} {
				if added := strings.Replace(l, " --", " "+arg+"--", 1); placesRemote(added) {
					t.Errorf("ほかの template に足した行を通した: %s", added)
				}
			}
			continue
		}
		n++
		bare := strings.Replace(l, remoteArg, "", 1)
		for _, broken := range []string{
			bare,
			strings.Replace(bare, " claude --model opus ", " claude --model opus "+remoteArg, 1),
			strings.Replace(l, remoteArg, remoteArg+remoteArg, 1),
			strings.Replace(l, remoteArg, "--remote-control ", 1),
			strings.Replace(l, remoteArg, remoteArg+"--remote-control x ", 1),
			strings.Replace(l, remoteArg, remoteArg+"--rc ", 1),
			strings.Replace(l, remoteArg, remoteArg+"--rc=x ", 1),
		} {
			if placesRemote(broken) {
				t.Errorf("置き所の違う行を通した: %s", broken)
			}
		}
	}
	if n != 2 {
		t.Errorf("chief-of-staff の行が %d 行（command と resume の 2 行のはず）", n)
	}
}

// workerSkill と reviewerSkill は、担当とレビュアーの Claude Code の行が system prompt に足す skill。どちらかの句を持つ行を担当とレビュアーの行と読む。
const (
	workerSkill   = "--append-system-prompt-file /opt/andon/skills/worker/SKILL.md"
	reviewerSkill = "--append-system-prompt-file /opt/andon/skills/reviewer/SKILL.md"
)

// roleSkill は行が system prompt に足す担当かレビュアーの skill の句を返す（どちらも無ければ空）。
func roleSkill(l string) string {
	for _, k := range []string{workerSkill, reviewerSkill} {
		if strings.Contains(l, " "+k+" ") {
			return k
		}
	}
	return ""
}

// unusedTools は担当とレビュアーが使わない組み込みの道具。--disallowedTools で外すと、道具の定義が要求ごとに入らなくなる
// （Claude Code 2.1.333 の対話の起動で 33 本・約 15.7 万バイトが 11 本・約 2.8 万バイトに減る）。
// 担当はオーナーに直接聞かず（AskUserQuestion）、ほかのセッションへ送らず（SendMessage・ListAgents・SendToProject）、
// 自分の worktree の外へ出ず（EnterWorktree）、予約や裏の起動を置かない（Cron・ScheduleWakeup・RemoteTrigger・Workflow）。
// EndConversation は --disallowedTools で外れないので載せない。
var unusedTools = []string{
	"Artifact", "ArtifactComments", "ArtifactData", "AskUserQuestion",
	"CronCreate", "CronDelete", "CronList", "DesignSync",
	"EnterPlanMode", "EnterWorktree", "ExitPlanMode", "ExitWorktree",
	"ListAgents", "McpTaskCheck", "NotebookEdit", "PushNotification",
	"RemoteTrigger", "ReportFindings", "ScheduleWakeup", "SendFeedback",
	"SendMessage", "SendToProject", "SendToProjectContext", "Workflow",
}

// keptTools は担当とレビュアーが使う道具で、外すと作業が止まる。worker skill が名指すもの（Agent・Bash・Read・Edit・Write・Skill）と、
// 担当が 2026-11 の 14 日に呼んだもの（Monitor・TaskStop・WebSearch・WebFetch）と、ほかを読み込む ToolSearch。
var keptTools = []string{"Agent", "Bash", "Edit", "Read", "Write", "Skill", "ToolSearch", "TaskStop", "Monitor", "WebFetch", "WebSearch"}

// dropsUnusedTools は担当とレビュアーの行が、claude の旗の --disallowedTools 1つで unusedTools をちょうど外し、
// 使う道具を外さないか。値の後ろは次の旗か行の終わりで、ほかの語を値として飲ませない。
// 道具の一覧を絞る旗（--tools）と、ほかの名前の同じ旗（--disallowed-tools）は通さない。
func dropsUnusedTools(l string) error {
	if !dropsConnectors(l) {
		return fmt.Errorf("行の形が claude の起動の形でない")
	}
	code := strings.TrimSuffix(strings.TrimSuffix(l, ` ${s:+--session-id "$s"}`), ` --resume "$s"`)
	args := strings.Fields(code[strings.Index(code, claudeHead)+len(claudeHead):])
	at := -1
	for i, a := range args {
		name, _, _ := strings.Cut(a, "=")
		switch name {
		case "--disallowedTools":
			if at >= 0 || strings.Contains(a, "=") {
				return fmt.Errorf("--disallowedTools が1つの値の旗でない")
			}
			at = i
		case "--disallowed-tools", "--tools":
			return fmt.Errorf("%s で道具を変えている", name)
		}
	}
	if at < 0 || at+1 >= len(args) {
		return fmt.Errorf("--disallowedTools が無い")
	}
	if at+2 < len(args) && !strings.HasPrefix(args[at+2], "--") {
		return fmt.Errorf("--disallowedTools の値の後ろに旗でない語 %q がある", args[at+2])
	}
	got := strings.Split(args[at+1], ",")
	seen := map[string]bool{}
	for _, n := range got {
		if seen[n] {
			return fmt.Errorf("%s を2度外している", n)
		}
		seen[n] = true
	}
	for _, k := range keptTools {
		if seen[k] {
			return fmt.Errorf("使う道具 %s を外している", k)
		}
	}
	for _, u := range unusedTools {
		if !seen[u] {
			return fmt.Errorf("使わない道具 %s を外していない", u)
		}
	}
	if len(got) != len(unusedTools) {
		return fmt.Errorf("外す道具が %d 本（%d 本のはず）", len(got), len(unusedTools))
	}
	return nil
}

// 担当とレビュアーの Claude Code の 10 行が、どれも使わない組み込みの道具を外し、使う道具を残す。
// Chief of Staff と Chief Engineer の行は見ない（使う道具が違う）。
func TestWorkerTemplatesDropUnusedTools(t *testing.T) {
	n := 0
	for _, l := range launchLines(t) {
		skill := roleSkill(l)
		if !strings.Contains(l, " claude ") || skill == "" {
			continue
		}
		n++
		if err := dropsUnusedTools(l); err != nil {
			t.Errorf("使わない道具の外し方が違う（%v）: %s", err, l)
		}
		// 検査が当たる場合があること: 外さない・1本足りない・使う道具も外す・2度目の旗で使う道具を外す・別名の旗・
		// 一覧を絞る旗・値の後ろに語を置く・= で書いた旗・同じ道具を2度書いて数を合わせた行は落ちる
		list := strings.Join(unusedTools, ",")
		flag := " --disallowedTools " + list + " "
		for _, broken := range []string{
			strings.Replace(l, flag, " ", 1),
			strings.Replace(l, list, strings.TrimSuffix(list, ",Workflow"), 1),
			strings.Replace(l, list, list+",Agent", 1),
			strings.Replace(l, list, "Bash,"+list, 1),
			strings.Replace(l, " "+skill, " --disallowedTools Read "+skill, 1),
			strings.Replace(l, " "+skill, " --disallowed-tools Read "+skill, 1),
			strings.Replace(l, " "+skill, " --tools Bash "+skill, 1),
			strings.Replace(l, flag, " --disallowedTools "+list+" Read ", 1),
			strings.Replace(l, flag, " --disallowedTools="+list+" ", 1),
			strings.Replace(l, list, strings.Replace(list, "Workflow", "Artifact", 1), 1),
		} {
			if broken == l {
				t.Fatalf("壊した写しが元と同じ（置き換えが当たっていない）: %s", l)
			}
			if dropsUnusedTools(broken) == nil {
				t.Errorf("外し方の違う行を通した: %s", broken)
			}
		}
	}
	if n != 10 {
		t.Errorf("担当とレビュアーの Claude Code の行が %d 行（10 行のはず。足したなら同じ旗を渡して数を直す）", n)
	}
}

// ADR-0070 決めたこと 27 の 2 行（ADR の文から写した字。template と照らしの両方をこの字に当てる）。
const (
	agyCommand = "env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions"
	agyResume  = `s=$(andon issue session); env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions --conversation "$s"`
)

// ADR-0070 受け入れ条件 9（ADR-0070 決めたこと 5・12・24・27）: package/templates/agy-review.md の起動行と続きから起動する行が、決めたこと 27 の 2 行と字で同じ。
// 起動の直前の照らし（agy.CheckCommand・CheckResume）も、この 2 行を通す。
func TestAgyReviewTemplateLines(t *testing.T) {
	var got []string
	for _, l := range launchLines(t) {
		if rest, ok := strings.CutPrefix(l, "agy-review.md: "); ok {
			got = append(got, rest)
		}
	}
	want := []string{"command: " + agyCommand, "resume: " + agyResume}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("agy-review.md の行が決めたこと 27 と違う:\n got %q\nwant %q", got, want)
	}
	if err := agy.CheckCommand(agyCommand); err != nil {
		t.Errorf("照らしが template の起動行を断る: %v", err)
	}
	if err := agy.CheckResume(agyResume); err != nil {
		t.Errorf("照らしが template の続きから起動する行を断る: %v", err)
	}
	// 検査が当たる場合があること: 1 字でも違う行は、字の比較と照らしの両方に当たる
	for _, broken := range []string{strings.Replace(agyCommand, "high", "max", 1), strings.Replace(agyCommand, " AGY_CLI_OSC7501=on", "", 1)} {
		if broken == got[0][len("command: "):] || agy.CheckCommand(broken) == nil {
			t.Errorf("違う行を通した: %s", broken)
		}
	}
}

// readsReviewerSkill はレビュアーのプロファイルの template の全文が、worker skill の SKILL.md を読ませる行を持たず、
// reviewer skill の SKILL.md を読ませる行を持つか（ADR-0078 決めたこと 17）。Claude Code の template は command と resume の両方で
// system prompt に足し、Codex と agy の template は本文で最初に読ませる。
func readsReviewerSkill(name, text string) error {
	// パスの書き方（../ を挟む）や名前（skill worker）を変えても worker skill を読ませないよう、語 worker を持たないことで見る
	if strings.Contains(strings.ToLower(text), "worker") {
		return fmt.Errorf("%s が worker skill を名指す", name)
	}
	head, body, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
	if !ok {
		return fmt.Errorf("%s の frontmatter が閉じていない", name)
	}
	if strings.Contains(head, " claude ") {
		for _, key := range []string{"command: ", "resume: "} {
			found := false
			for _, l := range strings.Split(head, "\n") {
				if strings.HasPrefix(l, key) && strings.Contains(l+" ", " "+reviewerSkill+" ") {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("%s の %s行が reviewer skill を system prompt に足さない", name, key)
			}
		}
		return nil
	}
	if !strings.Contains(body, "`/opt/andon/skills/reviewer/SKILL.md` を最初に読み") {
		return fmt.Errorf("%s の本文が reviewer skill を最初に読ませない", name)
	}
	return nil
}

// ADR-0078 受け入れ条件 12: レビュアーの 3 つのプロファイルの template が、worker skill の SKILL.md を読ませる行を持たず、
// レビュアー用の skill を読ませる行を持つ。
func TestReviewerTemplatesReadReviewerSkill(t *testing.T) {
	for _, name := range []string{"codex-review.md", "agy-review.md", "claude-review.md"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "package", "templates", name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		if err := readsReviewerSkill(name, text); err != nil {
			t.Error(err)
		}
		// 検査が当たる場合があること: worker skill を指す形に戻した写し・reviewer skill の行を消した写し・
		// worker skill の行を足した写しは落ちる
		broken := []string{
			strings.ReplaceAll(text, "skills/reviewer/SKILL.md", "skills/worker/SKILL.md"),
			strings.ReplaceAll(strings.ReplaceAll(text, " "+reviewerSkill, ""), "`/opt/andon/skills/reviewer/SKILL.md` を最初に読み、", ""),
			text + "`/opt/andon/skills/worker/SKILL.md` も読む。\n",
			text + "skill worker の §4 にも従う。\n",
			text + "次に Worker の決まりも読む。\n",
		}
		if strings.Contains(text, " claude ") {
			// resume の行だけ戻した写し
			head, _, _ := strings.Cut(text, "\nresume: ")
			rest := strings.TrimPrefix(text, head)
			broken = append(broken, head+strings.Replace(rest, " "+reviewerSkill, "", 1))
			// 前の形のパスを ../ で書いて足した写し
			broken = append(broken, strings.Replace(text, " "+reviewerSkill, " "+reviewerSkill+" --append-system-prompt-file /opt/andon/skills/reviewer/../worker/SKILL.md", 1))
		}
		for i, c := range broken {
			if c == text {
				t.Fatalf("%s の写し %d が元と同じ（置き換えが当たっていない）", name, i)
			}
			if readsReviewerSkill(name, c) == nil {
				t.Errorf("%s の写し %d を通した", name, i)
			}
		}
	}
}
