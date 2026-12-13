package agy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// ADR-0070 決めたこと 27 の 2 行（package/templates/agy-review.md と字で同じ。internal/tools の検査が template と突き合わせる）。
const (
	wantCommand = "env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions"
	wantResume  = `s=$(andon issue session); env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions --conversation "$s"`
)

func TestCommandForm(t *testing.T) {
	if got := Command("gemini-4-neon", "high"); got != wantCommand {
		t.Errorf("Command:\n got %s\nwant %s", got, wantCommand)
	}
	if got := Resume("gemini-4-neon", "high"); got != wantResume {
		t.Errorf("Resume:\n got %s\nwant %s", got, wantResume)
	}
}

// ADR-0070 受け入れ条件 10（ADR-0070 決めたこと 4・27）: 起動の直前の照らしが断る行と通す行。起動行と続きから起動する行の両方で見る。
func TestCheckLines(t *testing.T) {
	for _, form := range []struct {
		name  string
		line  string
		check func(string) error
	}{{"agy-review", wantCommand, CheckCommand}, {"agy-review-resume", wantResume, CheckResume}} {
		l := form.line
		pass := []string{
			l,
			strings.Replace(l, "--model gemini-4-neon --effort high", "--model gemini-4-hydrogen --effort xhigh", 1),
			strings.Replace(l, "--effort high", "--effort low", 1),
			strings.Replace(l, "--effort high", "--effort medium", 1),
			strings.Replace(l, "gemini-4-neon", "gemini-4.1-carbon", 1),
		}
		for _, p := range pass {
			if err := form.check(p); err != nil {
				t.Errorf("%s: 通すはずの行を断った: %v", form.name, err)
			}
			if err := CheckTemplate(form.name, p); err != nil {
				t.Errorf("%s: CheckTemplate が通すはずの行を断った: %v", form.name, err)
			}
		}
		fail := map[string]string{
			"Claude のモデル":         strings.Replace(l, "gemini-4-neon", "claude-opus-5-5", 1),
			"--model が 2 つ":       strings.Replace(l, "--model gemini-4-neon", "--model gemini-4-neon --model claude-opus-5-5", 1),
			"--model が 2 つ（後ろ）":   strings.Replace(l, "--dangerously-skip-permissions", "--dangerously-skip-permissions --model claude-opus-5-5", 1),
			"; でつないだ 2 つ目":        strings.Replace(l, "--dangerously-skip-permissions", "--dangerously-skip-permissions; claude --dangerously-skip-permissions", 1),
			"&& でつないだ 2 つ目":       l + " && claude",
			"更新を止める変数が無い":         strings.Replace(l, "AGY_CLI_DISABLE_AUTO_UPDATE=true ", "", 1),
			"状態の報告の変数が無い":         strings.Replace(l, "AGY_CLI_OSC7501=on ", "", 1),
			"更新を止める変数の値が違う":       strings.Replace(l, "AGY_CLI_DISABLE_AUTO_UPDATE=true", "AGY_CLI_DISABLE_AUTO_UPDATE=false", 1),
			"Orchestrator のモデル":   strings.Replace(l, "gemini-4-neon", "gemini-pro-orchestrator-high", 1),
			"effort が外の値":         strings.Replace(l, "--effort high", "--effort max", 1),
			"effort が 2 つ":        strings.Replace(l, "--effort high", "--effort high --effort low", 1),
			"model に大文字":          strings.Replace(l, "gemini-4-neon", "gemini-4-Neon", 1),
			"model に空白":           strings.Replace(l, "gemini-4-neon", "gemini-4 neon", 1),
			"model に $()":         strings.Replace(l, "gemini-4-neon", "gemini-$(claude)", 1),
			"model が空":            strings.Replace(l, "gemini-4-neon", "", 1),
			"effort が無い":          strings.Replace(l, " --effort high", "", 1),
			"確認を飛ばす旗が無い":          strings.Replace(l, " --dangerously-skip-permissions", "", 1),
			"agy の代わりに別の command": strings.Replace(l, " agy ", " claude ", 1),
			"頭に別の command":        "claude; " + l,
			"tools env が無い":       strings.Replace(l, "$(andon tools env) ", "", 1),
			"末尾の空白":               l + " ",
			"注釈":                  l + " # x",
		}
		if form.name == "agy-review-resume" {
			fail["--conversation が無い"] = strings.TrimSuffix(l, ` --conversation "$s"`)
			fail["session を読まない"] = strings.TrimPrefix(l, "s=$(andon issue session); ")
		} else {
			fail["--conversation つき"] = l + ` --conversation "$s"`
		}
		for why, f := range fail {
			if f == l {
				t.Fatalf("%s: %s の写しが元の行と同じ（作り方を直す）", form.name, why)
			}
			err := form.check(f)
			if err == nil {
				t.Errorf("%s: %s の行を通した: %s", form.name, why, f)
				continue
			}
			if !strings.Contains(err.Error(), "決めた形でない") {
				t.Errorf("%s: %s の理由の文が違う: %v", form.name, why, err)
			}
			if CheckTemplate(form.name, f) == nil {
				t.Errorf("%s: CheckTemplate が %s の行を通した", form.name, why)
			}
		}
	}
	// 起動行の名前で続きから起動する行を照らすと断る（取り違えない）
	if CheckTemplate("agy-review", wantResume) == nil || CheckTemplate("agy-review-resume", wantCommand) == nil {
		t.Error("template の名前と行の形の取り違えを通した")
	}
}

func readSettings(t *testing.T, home string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(SettingsPath(home))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("書いた設定が JSON でない: %v\n%s", err, b)
	}
	return m
}

func strs(v any) []string {
	var out []string
	if a, ok := v.([]any); ok {
		for _, x := range a {
			s, _ := x.(string)
			out = append(out, s)
		}
	}
	return out
}

func writeSettings(t *testing.T, home, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(SettingsPath(home)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(SettingsPath(home), []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
}

// ADR-0070 受け入れ条件 11・20: 足すときも除くときも、ほかのキーとほかのフォルダを残す。もう在るものでは書き換えない。
func TestTrustKeepsOthers(t *testing.T) {
	home := t.TempDir()
	writeSettings(t, home, `{"trustedWorkspaces": ["/owner/dir"], "theme": "dark", "big": 12345678901234567890, "permissions": {"allow": ["command(ls)"], "deny": ["command(rm -rf)"]}}`)
	added, err := Trust(home, "/w/issues/A-0001-r1")
	if err != nil || !slices.Equal(added, []string{"/w/issues/A-0001-r1"}) {
		t.Fatalf("Trust: %v %v", added, err)
	}
	m := readSettings(t, home)
	if got := strs(m["trustedWorkspaces"]); !slices.Equal(got, []string{"/owner/dir", "/w/issues/A-0001-r1"}) {
		t.Errorf("trustedWorkspaces: %v", got)
	}
	b, _ := os.ReadFile(SettingsPath(home))
	if m["theme"] != "dark" || !strings.Contains(string(b), "12345678901234567890") {
		t.Errorf("ほかのキーが変わった: %s", b)
	}
	perm, _ := m["permissions"].(map[string]any)
	if !slices.Equal(strs(perm["allow"]), []string{"command(ls)"}) || !slices.Equal(strs(perm["deny"]), []string{"command(rm -rf)"}) {
		t.Errorf("permissions が変わった: %v", perm)
	}
	if st, _ := os.Stat(SettingsPath(home)); st.Mode().Perm() != 0o640 {
		t.Errorf("前の権限を残していない: %v", st.Mode())
	}
	// もう在るフォルダ: 書き換えない（ファイルを替えない）
	before, _ := os.Stat(SettingsPath(home))
	time.Sleep(10 * time.Millisecond)
	if added, err := Trust(home, "/w/issues/A-0001-r1", "/owner/dir"); err != nil || added != nil {
		t.Fatalf("もう在るフォルダを足した: %v %v", added, err)
	}
	after, _ := os.Stat(SettingsPath(home))
	if !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
		t.Error("もう在るフォルダで設定を書き換えた")
	}
	// 除く: そのフォルダだけを除き、ほかは残す
	removed, err := Untrust(home, "/w/issues/A-0001-r1")
	if err != nil || !slices.Equal(removed, []string{"/w/issues/A-0001-r1"}) {
		t.Fatalf("Untrust: %v %v", removed, err)
	}
	m = readSettings(t, home)
	if got := strs(m["trustedWorkspaces"]); !slices.Equal(got, []string{"/owner/dir"}) || m["theme"] != "dark" {
		t.Errorf("除いたあと: %v %v", got, m)
	}
	if removed, err := Untrust(home, "/w/issues/A-0001-r1"); err != nil || removed != nil {
		t.Errorf("無いフォルダを除いた: %v %v", removed, err)
	}
}

func TestDenyKeepsOthers(t *testing.T) {
	home := t.TempDir()
	// ファイルが無い: 作る
	added, err := Deny(home, "command(gh pr merge)", "command(pgrep -f)")
	if err != nil || len(added) != 2 {
		t.Fatalf("Deny: %v %v", added, err)
	}
	if st, _ := os.Stat(SettingsPath(home)); st.Mode().Perm() != 0o600 {
		t.Errorf("新しい設定の権限: %v", st.Mode())
	}
	writeSettings(t, home, `{"permissions": {"deny": ["command(rm -rf)", "command(gh pr merge)"], "ask": ["command(curl)"]}, "trustedWorkspaces": ["/a"]}`)
	added, err = Deny(home, "command(gh pr merge)", "command(pgrep -f)")
	if err != nil || !slices.Equal(added, []string{"command(pgrep -f)"}) {
		t.Fatalf("Deny: %v %v", added, err)
	}
	m := readSettings(t, home)
	perm, _ := m["permissions"].(map[string]any)
	if got := strs(perm["deny"]); !slices.Equal(got, []string{"command(rm -rf)", "command(gh pr merge)", "command(pgrep -f)"}) {
		t.Errorf("deny: %v", got)
	}
	if !slices.Equal(strs(perm["ask"]), []string{"command(curl)"}) || !slices.Equal(strs(m["trustedWorkspaces"]), []string{"/a"}) {
		t.Errorf("ほかのキーが変わった: %v", m)
	}
}

// 読めない設定は書き戻さずに誤りにする（壊さない）。書けない置き場も誤りにする。
func TestSettingsUnreadable(t *testing.T) {
	trust := func(home string) error { _, err := Trust(home, "/x"); return err }
	untrust := func(home string) error { _, err := Untrust(home, "/a"); return err }
	deny := func(home string) error { _, err := Deny(home, "command(gh pr merge)"); return err }
	for _, c := range []struct {
		name, body string
		op         func(string) error
	}{
		{"JSON でない（足す）", `{"trustedWorkspaces": [`, trust},
		{"JSON でない（除く）", `{"trustedWorkspaces": ["/a"`, untrust},
		{"JSON でない（deny）", `{"permissions": {`, deny},
		{"object でない", `["/a"]`, trust},
		{"null", `null`, trust},
		{"並びでない", `{"trustedWorkspaces": "/a"}`, trust},
		{"並びでない（除く）", `{"trustedWorkspaces": "/a"}`, untrust},
		{"文字列の並びでない", `{"trustedWorkspaces": ["/a", 1]}`, trust},
		{"permissions が object でない", `{"permissions": []}`, deny},
		{"deny が文字列の並びでない", `{"permissions": {"deny": [true]}}`, deny},
		{"後ろに余り", `{} {}`, trust},
	} {
		home := t.TempDir()
		writeSettings(t, home, c.body)
		if err := c.op(home); err == nil {
			t.Errorf("%s: 読めない設定で通った", c.name)
		}
		if b, _ := os.ReadFile(SettingsPath(home)); string(b) != c.body {
			t.Errorf("%s: 読めない設定を書き換えた: %s", c.name, b)
		}
	}
	// 空のファイルは空の object として読む
	home := t.TempDir()
	writeSettings(t, home, "\n")
	if _, err := Trust(home, "/x"); err != nil {
		t.Errorf("空の設定を読めない: %v", err)
	}
	if os.Getuid() == 0 {
		t.Skip("root は権限で書けなくならない")
	}
	home = t.TempDir()
	writeSettings(t, home, `{}`)
	dir := filepath.Dir(SettingsPath(home))
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	if _, err := Trust(home, "/x"); err == nil || !strings.Contains(err.Error(), "書けない") {
		t.Errorf("書けない置き場で誤りにならない: %v", err)
	}
}

// ADR-0070 受け入れ条件 20: フォルダを足す起動と、根と deny を足す boot を同時に走らせても、全部が残る。
func TestConcurrentEdits(t *testing.T) {
	home := t.TempDir()
	writeSettings(t, home, `{"theme": "dark"}`)
	var wg sync.WaitGroup
	var want []string
	for i := range 20 {
		d := fmt.Sprintf("/w/issues/A-%04d-r1", i)
		want = append(want, d)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Trust(home, d); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := Deny(home, "command(gh pr merge)"); err != nil {
			t.Error(err)
		}
	}()
	wg.Wait()
	m := readSettings(t, home)
	got := strs(m["trustedWorkspaces"])
	slices.Sort(got)
	if !slices.Equal(got, want) || m["theme"] != "dark" {
		t.Errorf("同時に足したフォルダが残らない: %v", got)
	}
	perm, _ := m["permissions"].(map[string]any)
	if !slices.Equal(strs(perm["deny"]), []string{"command(gh pr merge)"}) {
		t.Errorf("同時に足した deny が残らない: %v", perm)
	}
}

func TestReadyChecksBeforeTrust(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	if err := Ready(home, "agy-review", strings.Replace(wantCommand, "gemini-4-neon", "claude-opus-5-5", 1), dir); err == nil {
		t.Fatal("合わない行で Ready が通った")
	}
	if _, err := os.Stat(SettingsPath(home)); err == nil {
		t.Error("合わない行で設定を書いた")
	}
	if err := Ready(home, "agy-review", wantCommand, dir); err != nil {
		t.Fatal(err)
	}
	if got := strs(readSettings(t, home)["trustedWorkspaces"]); !slices.Contains(got, dir) {
		t.Errorf("作業フォルダを足していない: %v", got)
	}
	// symlink を通したフォルダは、解いたパスも書く
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if got := Workspaces(link); !slices.Equal(got, []string{link, dir}) {
		t.Errorf("Workspaces(%s) = %v", link, got)
	}
}
