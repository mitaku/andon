package tools

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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
		strings.Contains(l, "env $(andon otel env --codex-env) $(andon tools env) codex ")
}

// 受け入れ条件 6: package/templates/ の 17 行が、どれも $(andon tools env) を env に渡している。
func TestTemplatesPassToolsEnv(t *testing.T) {
	lines := launchLines(t)
	if len(lines) != 17 {
		t.Errorf("command・resume の行が %d 行（ADR-0063 は 17 行。足したなら同じ句を渡して数を直す）", len(lines))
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
// claude を起動する1つの command に固定し、claude の後ろは旗と値の字だけにする（注釈・区切り・引用符・展開を許さない）。
// 後ろの session の句（${s:+--session-id "$s"} か --resume "$s"）は dropsConnectors が先に外す。
var claudeLineRe = regexp.MustCompile(`^[a-z0-9-]+\.md: (command|resume): s=\$\(andon issue session\); ` +
	regexp.QuoteMeta(claudeHead) + `[A-Za-z0-9 ./_=:-]*$`)

// dropsConnectors は行が、役の claude を起動する env に ENABLE_CLAUDEAI_MCP_SERVERS=false を渡し、ほかで上書きしないか。
// 字面の部分一致では、注釈・前に置いた別の command・引用符の中に書いた行も通るので、行の全体を形に照らす。
// claude の設定（--settings の env）は環境変数を上書きしうるので、--settings を渡す行も通さない。
func dropsConnectors(l string) bool {
	code := strings.TrimSuffix(strings.TrimSuffix(l, ` ${s:+--session-id "$s"}`), ` --resume "$s"`)
	return claudeLineRe.MatchString(code) &&
		strings.Count(l, "ENABLE_CLAUDEAI_MCP_SERVERS") == 1 &&
		!strings.Contains(code, "--settings")
}

// Claude Code を起動する 13 行（担当・レビュアー・Chief of Staff・Chief Engineer）が、どれも claude.ai のコネクタを外す。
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
	if n != 13 {
		t.Errorf("Claude Code を起動する行が %d 行（13 行のはず。足したなら同じ並びを渡して数を直す）", n)
	}
}
