package boot

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"andon/internal/agy"
)

const agyPkgSettings = `{"permissions": {"deny": ["command(gh pr merge)", "command(gh pr comment)", "command(pgrep -f)"]}}`

func agyLists(t *testing.T, home string) (trusted, deny []string, m map[string]any) {
	t.Helper()
	if err := json.Unmarshal([]byte(read(t, agy.SettingsPath(home))), &m); err != nil {
		t.Fatalf("agy の設定が JSON でない: %v", err)
	}
	for _, v := range m["trustedWorkspaces"].([]any) {
		trusted = append(trusted, v.(string))
	}
	if p, ok := m["permissions"].(map[string]any); ok {
		for _, v := range p["deny"].([]any) {
			deny = append(deny, v.(string))
		}
	}
	return trusted, deny, m
}

// ADR-0070 受け入れ条件 11（ADR-0070 決めたこと 13・14）: boot は agy の設定に deny の一覧と根の trustedWorkspaces を足し、前からあるほかのキーと
// ほかのフォルダと規則を残す。2 回走らせても同じ中身で、2 回目は書き換えない。
func TestGenerateAgySettings(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	put(t, filepath.Join(f.pkg, "agy-settings.json"), agyPkgSettings)
	put(t, agy.SettingsPath(f.home), `{"theme": "dark", "trustedWorkspaces": ["/owner/dir"], "permissions": {"deny": ["command(rm -rf)"], "allow": ["command(ls)"]}}`)
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	ws, _ := filepath.EvalSymlinks(f.ws)
	trusted, deny, m := agyLists(t, f.home)
	if !slices.Equal(trusted, []string{"/owner/dir", ws}) {
		t.Errorf("trustedWorkspaces: %v", trusted)
	}
	if !slices.Equal(deny, []string{"command(rm -rf)", "command(gh pr merge)", "command(gh pr comment)", "command(pgrep -f)"}) {
		t.Errorf("deny: %v", deny)
	}
	if m["theme"] != "dark" || m["permissions"].(map[string]any)["allow"] == nil {
		t.Errorf("ほかのキーを残していない: %v", m)
	}
	if !strings.Contains(f.log.String(), "agy の deny を足した") || !strings.Contains(f.log.String(), "信頼を足した（agy）: "+ws) {
		t.Errorf("足したことを出していない: %s", f.log.String())
	}
	before := snapshot(t, f.root)
	f.log.Reset()
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, f.root); after != before {
		t.Errorf("2 回目で変わった:\n--- 1 回目\n%s\n--- 2 回目\n%s", before, after)
	}
	if f.log.Len() != 0 {
		t.Errorf("2 回目に何か書いた: %s", f.log.String())
	}
}

// ADR-0070 受け入れ条件 20: 起動の直前の信頼（Trust）は、どのプロファイルの起動でも打たれるので agy の設定に触らない
// （Codex と Claude の起動で agy の設定を作らない・書き換えない。壊れた agy の設定で誤りを返さない）。
func TestTrustLeavesAgySettings(t *testing.T) {
	f := newFixture(t)
	if err := Trust(f.env()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agy.SettingsPath(f.home)); !os.IsNotExist(err) {
		t.Fatalf("Trust が agy の設定を作った: %v", err)
	}
	put(t, agy.SettingsPath(f.home), `{"trustedWorkspaces"`)
	if err := Trust(f.env()); err != nil {
		t.Fatalf("壊れた agy の設定で Trust が誤りを返した: %v", err)
	}
	if s := read(t, agy.SettingsPath(f.home)); s != `{"trustedWorkspaces"` {
		t.Errorf("Trust が agy の設定を書き換えた: %s", s)
	}
}

// 読めない agy の設定は書き換えず、boot はほかの段を続けて誤りを返す。
func TestGenerateAgyUnreadableSettings(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	put(t, filepath.Join(f.pkg, "agy-settings.json"), agyPkgSettings)
	put(t, agy.SettingsPath(f.home), `{"trustedWorkspaces": [`)
	err := Generate(f.env())
	if err == nil || !strings.Contains(err.Error(), "JSON として読めない") {
		t.Fatalf("読めない設定で誤りを返さない: %v", err)
	}
	if s := read(t, agy.SettingsPath(f.home)); s != `{"trustedWorkspaces": [` {
		t.Errorf("読めない設定を書き換えた: %s", s)
	}
	if _, err := os.Stat(agy.AgentsPath(f.home)); err != nil {
		t.Errorf("ほかの段（agy の AGENTS.md）を続けていない: %v", err)
	}
}

// ADR-0070 受け入れ条件 11（ADR-0070 決めたこと 15・30）: boot は ~/.gemini/AGENTS.md を Codex の AGENTS.md と同じ連結で作る。24,000 バイトを超える入力でも
// 書いて、理由を 1 行出し、0 で終わる（ADR-0070 決めたこと 30）。
func TestGenerateAgyAgents(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, agy.AgentsPath(f.home)), read(t, filepath.Join(f.home, ".codex", "AGENTS.md")); got != want {
		t.Errorf("agy の AGENTS.md が Codex のものと違う:\n%s\n---\n%s", got, want)
	}
	if strings.Contains(f.log.String(), "上限") {
		t.Errorf("上限の内で理由を出した: %s", f.log.String())
	}

	f = newFixture(t)
	f.fullPackage(t)
	big := strings.Repeat("環境メモの行。\n", 1200) // 1 行 22 バイト。上限の 24,000 を超える
	put(t, filepath.Join(f.ws, "AGENTS.local.md"), big)
	if err := Generate(f.env()); err != nil {
		t.Fatalf("上限を超えると止まった: %v", err)
	}
	got := read(t, agy.AgentsPath(f.home))
	if len(got) <= agy.AgentsLimit || !strings.HasSuffix(got, big) {
		t.Errorf("上限を超える指示を全部書いていない（%d バイト）", len(got))
	}
	var lines []string
	for _, l := range strings.Split(f.log.String(), "\n") {
		if strings.Contains(l, "上限 24000 バイトを超える") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 1 || !strings.Contains(lines[0], agy.AgentsPath(f.home)) {
		t.Errorf("上限を超えたことを 1 行で出していない: %q", f.log.String())
	}
}

// ADR-0070 受け入れ条件 11: 合わない agy-review の template（セルの templates.local の上書きも）があると、理由を 1 行出す。
// 合う template では出さない。
func TestGenerateChecksAgyTemplate(t *testing.T) {
	good := "---\nname: agy-review\ncommand: " + agy.Command("gemini-4-neon", "high") + "\nresume: " + agy.Resume("gemini-4-neon", "high") + "\n---\n本文\n"
	f := newFixture(t)
	f.fullPackage(t)
	put(t, filepath.Join(f.pkg, "templates", "agy-review.md"), good)
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.log.String(), "決めた形でない") {
		t.Errorf("合う template で理由を出した: %s", f.log.String())
	}
	for name, bad := range map[string]string{
		"command": strings.Replace(good, "command: env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon",
			"command: env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model claude-opus-5-5", 1),
		"resume": strings.Replace(good, `--conversation "$s"`, `--conversation "$s"; claude`, 1),
	} {
		f := newFixture(t)
		f.fullPackage(t)
		put(t, filepath.Join(f.pkg, "templates", "agy-review.md"), good)
		local := filepath.Join(f.ws, "templates.local", "agy-review.md")
		put(t, local, bad)
		if err := Generate(f.env()); err != nil {
			t.Fatalf("%s: 合わない template で止まった: %v", name, err)
		}
		var hits []string
		for _, l := range strings.Split(f.log.String(), "\n") {
			if strings.Contains(l, "決めた形でない") {
				hits = append(hits, l)
			}
		}
		if len(hits) != 1 || !strings.Contains(hits[0], local+" の "+name+":") {
			t.Errorf("%s: 合わない template の理由を 1 行で出していない: %q", name, hits)
		}
	}
}
