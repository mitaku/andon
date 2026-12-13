package issue

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"andon/internal/agy"
	"andon/internal/ledger"
)

// agyLine は ADR-0070 決めたこと 27 の agy-review の起動行。
const agyLine = "env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions"

// newAgyResume は、agy のレビュアーの課題 S-0007（端末の無い doing）を andon issue resume --fresh で起動し直す場面。
// template の置き場の agy-review の行は line。偽の hc run は、受けた時点の agy の設定を run-settings に写す。
func newAgyResume(t *testing.T, line string) *startFixture {
	t.Helper()
	f := newStart(t)
	bin := filepath.Join(filepath.Dir(f.log), "bin")
	os.WriteFile(filepath.Join(bin, "agy"), []byte(startHarness), 0o755)
	hc := strings.Replace(startHc, "  run) ", `  run) cat "$HOME/.gemini/antigravity-cli/settings.json" >"$FAKE_ROOT/run-settings" 2>/dev/null || echo none >"$FAKE_ROOT/run-settings"; `, 1)
	if hc == startHc {
		t.Fatal("偽の hc の run の行を書き換えられない（検査の前提が崩れた）")
	}
	os.WriteFile(filepath.Join(bin, "hc"), []byte(hc), 0o755)
	b, _ := json.Marshal(map[string]any{"templates": []map[string]string{{"name": "agy-review", "command": line}}})
	t.Setenv("FAKE_TPL", string(b))
	f.task = map[string]any{"id": "S-0007", "title": "S-0006 のレビュー（1 回目）", "status": "doing", "profile": "agy-review", "parent": "S-0006"}
	os.WriteFile(filepath.Join(f.root, "show-S-0007.json"), []byte(js(map[string]any{"issue": f.task})), 0o644)
	return f
}

func agySettings(home string) string { return agy.SettingsPath(home) }

// ADR-0070 受け入れ条件 20（ADR-0070 決めたこと 28）: andon issue resume（--fresh）が agy のレビュアーを起動するとき、hc run を打つ前に作業フォルダを
// agy の信頼済みに足す。前からあるほかのキーとフォルダは残る。
func TestResumeFreshAgyTrustsBeforeRun(t *testing.T) {
	f := newAgyResume(t, agyLine)
	os.MkdirAll(filepath.Dir(agySettings(f.home)), 0o700)
	os.WriteFile(agySettings(f.home), []byte(`{"trustedWorkspaces": ["/owner"], "theme": "dark"}`), 0o600)
	var out, errb bytes.Buffer
	if rc := Main([]string{"resume", "S-0007", "--fresh"}, strings.NewReader(""), &out, &errb); rc != 0 {
		t.Fatalf("rc=%d out=%q err=%q calls=%q", rc, out.String(), errb.String(), f.calls())
	}
	cwd := filepath.Join(f.root, "kanban", "issues", "S-0007")
	if args := strings.Join(f.runArgs(), " "); !strings.Contains(args, "--cwd "+cwd) || !strings.Contains(args, " agy-review ") {
		t.Fatalf("hc run の引数が違う（検査の前提が崩れた）: %q", args)
	}
	var m map[string]any
	at, _ := os.ReadFile(filepath.Join(f.root, "run-settings"))
	if err := json.Unmarshal(at, &m); err != nil {
		t.Fatalf("hc run の時点の設定が読めない: %s", at)
	}
	got, _ := m["trustedWorkspaces"].([]any)
	if len(got) < 2 || got[0] != "/owner" || !slices.Contains(got, any(cwd)) || m["theme"] != "dark" {
		t.Fatalf("hc run の時点で作業フォルダが信頼の並びに無い・ほかが消えた: %s", at)
	}
}

// ADR-0070 受け入れ条件 10（ADR-0070 決めたこと 4・27）: andon issue resume（--fresh）も、合わない template の行では hc run を打たず、理由を出して止まり、
// kanban を変えない。agy の設定も書かない。
func TestResumeFreshAgyRefusesBadTemplate(t *testing.T) {
	for name, line := range map[string]string{
		"Claude のモデル":       strings.Replace(agyLine, "gemini-4-neon", "claude-sonnet-5-5", 1),
		"; でつないだ 2 つ目":      agyLine + "; claude",
		"Orchestrator のモデル": strings.Replace(agyLine, "gemini-4-neon", "gemini-pro-orchestrator-low", 1),
		"変数が無い":             strings.Replace(agyLine, "AGY_CLI_OSC7501=on ", "", 1),
		"更新を止める変数が無い":       strings.Replace(agyLine, "AGY_CLI_DISABLE_AUTO_UPDATE=true ", "", 1),
		"--model が 2 つ":     strings.Replace(agyLine, "--dangerously-skip-permissions", "--dangerously-skip-permissions --model claude-opus-5-5", 1),
		"effort が外の値":       strings.Replace(agyLine, "--effort high", "--effort max", 1),
		"model に大文字":        strings.Replace(agyLine, "gemini-4-neon", "Gemini-4-neon", 1),
		"model に空白":         strings.Replace(agyLine, "gemini-4-neon", "gemini-4 neon", 1),
	} {
		t.Run(name, func(t *testing.T) {
			f := newAgyResume(t, line)
			var out, errb bytes.Buffer
			rc := Main([]string{"resume", "S-0007", "--fresh"}, strings.NewReader(""), &out, &errb)
			if rc == 0 || f.has("hc run") {
				t.Fatalf("合わない行で起動した: rc=%d calls=%q", rc, f.calls())
			}
			if !strings.Contains(errb.String(), "決めた形でない") || !strings.Contains(errb.String(), "hc run を打っていない。kanban は変えていない") {
				t.Fatalf("理由の文が違う: %q", errb.String())
			}
			if f.has("kanban set") {
				t.Fatalf("kanban を変えた: %q", f.calls())
			}
			// 根（セルの repo）は起動の前の信頼（boot.Trust）が足すが、作業フォルダは足さない
			cwd := filepath.Join(f.root, "kanban", "issues", "S-0007")
			if b, _ := os.ReadFile(agySettings(f.home)); strings.Contains(string(b), strconv.Quote(cwd)) {
				t.Fatalf("合わない行で作業フォルダを信頼済みに足した: %s", b)
			}
		})
	}
	// 読めない設定: hc run を打たない
	f := newAgyResume(t, agyLine)
	os.MkdirAll(filepath.Dir(agySettings(f.home)), 0o700)
	os.WriteFile(agySettings(f.home), []byte(`{"permissions"`), 0o600)
	var out, errb bytes.Buffer
	if rc := Main([]string{"resume", "S-0007", "--fresh"}, strings.NewReader(""), &out, &errb); rc == 0 || f.has("hc run") ||
		!strings.Contains(errb.String(), "JSON として読めない") {
		t.Fatalf("読めない設定で起動した・理由が違う: rc=%d err=%q", rc, errb.String())
	}
}

const agyFinishKanban = `#!/bin/sh
printf 'kanban %s\n' "$*" >>"$LOG"
case $1 in
  list) echo '[]' ;;
  questions) echo '[]' ;;
  done) echo "$2 done" ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

// finishReviewer は、レビュアーの課題 T-0001-r1 を片付ける場面（偽の kanban と hc・一時の HOME）を作り、HOME と課題のフォルダを返す。
func finishReviewer(t *testing.T) (home, dir string) {
	t.Helper()
	tmp := t.TempDir()
	bin, log := filepath.Join(tmp, "bin"), filepath.Join(tmp, "log")
	os.MkdirAll(bin, 0o755)
	for name, body := range map[string]string{"kanban": agyFinishKanban, "hc": finishLockHc} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	home = filepath.Join(tmp, "home")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("ANDON_WORKSPACE", tmp)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("LOG", log)
	l := &ledger.Ledger{Root: tmp, Slug: "x", Dir: filepath.Join(tmp, "kanban")}
	dir = filepath.Join(l.Dir, "issues", "T-0001-r1")
	os.MkdirAll(dir, 0o755)
	return home, dir
}

// runFinish は profile のレビュアーの課題 T-0001-r1 を finish で片付け、出力を返す。done にしなければ落ちる。
// fallback は使用量の上限で付け替えた記録（キー fallback の値。空なら付け替えていない）。
func runFinish(t *testing.T, dir, profile string, fallback ...string) string {
	t.Helper()
	l := &ledger.Ledger{Root: filepath.Dir(filepath.Dir(filepath.Dir(dir))), Slug: "x", Dir: filepath.Dir(filepath.Dir(dir))}
	c := &ctx{l: l, id: "T-0001-r1", issue: ledger.Issue{"id": "T-0001-r1", "status": "review", "title": "t", "profile": profile, "parent": "T-0001"}}
	if len(fallback) > 0 {
		c.issue["fallback"] = fallback[0]
	}
	var out bytes.Buffer
	if err := c.finish(&out); err != nil {
		t.Fatalf("片付けに失敗した: %v（出力 %q）", err, out.String())
	}
	if !strings.Contains(read(t, os.Getenv("LOG")), "kanban done T-0001-r1\n") {
		t.Fatalf("kanban を done にしていない: %q", read(t, os.Getenv("LOG")))
	}
	return out.String()
}

// ADR-0070 受け入れ条件 20: andon issue finish は、agy のレビュアーの課題のフォルダを信頼の並びから除き、ほかのフォルダは残す。
// 除けないときも片付けは終わる。Codex のレビュアーでは agy の設定に触らない。
func TestFinishAgyReviewerUntrusts(t *testing.T) {
	home, dir := finishReviewer(t)
	other := filepath.Join(filepath.Dir(dir), "T-0002-r1")
	if _, err := agy.Trust(home, "/owner", dir, other); err != nil {
		t.Fatal(err)
	}
	runFinish(t, dir, "agy-review")
	b, _ := os.ReadFile(agySettings(home))
	var m map[string]any
	json.Unmarshal(b, &m)
	got, _ := m["trustedWorkspaces"].([]any)
	if len(got) != 2 || got[0] != "/owner" || got[1] != other {
		t.Fatalf("finish のあとの信頼の並び: %s", b)
	}

	// 除けない（読めない設定）: 片付けは終わり、理由を出す。設定は書き換えない
	home, dir = finishReviewer(t)
	os.MkdirAll(filepath.Dir(agySettings(home)), 0o700)
	os.WriteFile(agySettings(home), []byte(`{"trustedWorkspaces"`), 0o600)
	if out := runFinish(t, dir, "agy-review"); !strings.Contains(out, "agy の信頼の並びから作業フォルダを除けなかった（片付けは続けた）") {
		t.Fatalf("除けなかったことを出さない: %q", out)
	}
	if b, _ := os.ReadFile(agySettings(home)); string(b) != `{"trustedWorkspaces"` {
		t.Fatalf("読めない設定を書き換えた: %s", b)
	}

	// agy で起動し、使用量の上限で Codex に付け替えたレビュアー: 今の profile は codex-review でも、agy で起動したときに
	// 足したフォルダを除く
	home, dir = finishReviewer(t)
	if _, err := agy.Trust(home, "/owner", dir); err != nil {
		t.Fatal(err)
	}
	runFinish(t, dir, "codex-review", "agy-review → codex-review（使用量の上限で止まった。端末 t9）")
	b, _ = os.ReadFile(agySettings(home))
	m = nil
	json.Unmarshal(b, &m)
	if got, _ := m["trustedWorkspaces"].([]any); len(got) != 1 || got[0] != "/owner" {
		t.Fatalf("agy から付け替えたレビュアーの片付けのあとの信頼の並び: %s", b)
	}

	// Codex のレビュアー（Claude から付け替えたものも）: agy の設定に触らない
	home, dir = finishReviewer(t)
	if _, err := agy.Trust(home, dir); err != nil {
		t.Fatal(err)
	}
	before0, _ := os.Stat(agySettings(home))
	time.Sleep(10 * time.Millisecond)
	runFinish(t, dir, "codex-review", "claude-review → codex-review（使用量の上限で止まった。端末 t9）")
	if after, _ := os.Stat(agySettings(home)); !after.ModTime().Equal(before0.ModTime()) {
		t.Fatal("Claude から付け替えた Codex のレビュアーの片付けで agy の設定を書き換えた")
	}
	home, dir = finishReviewer(t)
	if _, err := agy.Trust(home, dir); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(agySettings(home))
	time.Sleep(10 * time.Millisecond)
	runFinish(t, dir, "codex-review")
	after, _ := os.Stat(agySettings(home))
	if !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("Codex のレビュアーの片付けで agy の設定を書き換えた")
	}
}
