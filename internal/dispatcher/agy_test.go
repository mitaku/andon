package dispatcher

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// agyTools は hc・kanban・gh の偽物。hc templates は $TEMPLATES を返し、hc run を受けた時点の agy の設定を $LOG.settings に写す。
const agyTools = `#!/usr/bin/env bash
tool=${0##*/}
printf '%s %s\n' "$tool" "$*" >>"$LOG"
case "$tool $1" in
  "gh pr") echo "$FAKE_HEAD" ;;
  "hc get") echo '{"labels":{}}' ;;
  "hc templates") cat "$TEMPLATES" ;;
  "hc run") cat "$HOME/.gemini/antigravity-cli/settings.json" >"$LOG.settings" 2>/dev/null || echo none >"$LOG.settings"
            echo '{"address":"t9","first_message":{"sent":true,"started":true}}' ;;
  "kanban set"|"kanban start") ;;
  *) echo "unexpected $tool $*" >&2; exit 9 ;;
esac
`

type agyLaunch struct {
	t    *testing.T
	log  string
	home string
	p    *project
	out  strings.Builder
}

// newAgyLaunch は、レビュアーの課題 D-0001-r1 を profile で起動する場面を作る。template の置き場の agy-review の行は line。
func newAgyLaunch(t *testing.T, profile, line string) *agyLaunch {
	t.Helper()
	const c = "1111111111111111111111111111111111111111"
	a := &agyLaunch{t: t}
	bin := t.TempDir()
	for _, n := range []string{"hc", "kanban", "gh"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte(agyTools), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// 起動の記録が <ハーネス> --version を聞く。本物は置き場に書くので、偽物で答える
	for _, n := range []string{"codex", "agy"} {
		os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\necho "+n+" 0.0.0\n"), 0o755)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	a.log = filepath.Join(t.TempDir(), "log")
	t.Setenv("LOG", a.log)
	t.Setenv("FAKE_HEAD", c)
	a.home = t.TempDir()
	t.Setenv("HOME", a.home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	// 起動の記録（launch.Gather）がセルの repo の memory の目録・状態の置き場・パッケージを読むので、どれも一時に向ける
	// （AGENTS.md の検査の切り離し。tests/isolation が番兵の memory/MEMORY.md を読んだことで見つけた）
	t.Setenv("ANDON_WORKSPACE", t.TempDir())
	t.Setenv("XDG_STATE_HOME", filepath.Join(a.home, ".local", "state"))
	t.Setenv("ANDON_HOME", t.TempDir())
	tpl := filepath.Join(t.TempDir(), "templates.json")
	b, _ := json.Marshal(map[string]any{"templates": []map[string]string{{"name": "agy-review", "command": line}, {"name": "codex-review", "command": "codex"}}})
	os.WriteFile(tpl, b, 0o644)
	t.Setenv("TEMPLATES", tpl)
	a.p = reviewProject(t, &a.out, ledger.Issue{"id": "D-0001-r1", "status": "todo", "profile": profile, "parent": "D-0001"})
	a.p.tasks[0]["reviewer"], a.p.tasks[0]["review_rounds"] = profile, "2"
	a.p.rows = append(a.p.rows, ledger.Row{ID: "D-0001", By: "terminal:t5", Change: map[string]any{"reviewer": profile, "review_rounds": "2"}})
	return a
}

func (a *agyLaunch) start() (string, bool) {
	const c = "1111111111111111111111111111111111111111"
	r := &Reviewer{Issue: "D-0001", Commit: c, Round: 1, Worktree: a.t.TempDir(), ReviewerIssue: "D-0001-r1"}
	rep := &contract.Report{PR: "https://github.com/example/app/pull/7", ReviewRequest: &contract.ReviewRequest{Round: 1, Limit: 2, Commit: c, Reviewer: a.p.tasks[0].Str("reviewer")}}
	return a.p.startVerified(a.p.tasks[0], rep, r)
}

func (a *agyLaunch) calls() string { b, _ := os.ReadFile(a.log); return string(b) }

func (a *agyLaunch) settingsPath() string {
	return filepath.Join(a.home, ".gemini", "antigravity-cli", "settings.json")
}

func (a *agyLaunch) cwd() string { return filepath.Join(a.p.l.Dir, "issues", "D-0001-r1") }

// ADR-0070 受け入れ条件 20（ADR-0070 決めたこと 28）: dispatcher が agy のレビュアーを起動するとき、hc run を打つ前に、作業フォルダを agy の設定の
// trustedWorkspaces に足す。前からあるほかのキーとフォルダは残る。
func TestAgyReviewerTrustedBeforeRun(t *testing.T) {
	a := newAgyLaunch(t, "agy-review", agyLine)
	if err := os.MkdirAll(filepath.Dir(a.settingsPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a.settingsPath(), []byte(`{"trustedWorkspaces": ["/owner"], "theme": "dark"}`), 0o600)
	if why, final := a.start(); why != "" {
		t.Fatalf("起動しない: %s（final=%v）", why, final)
	}
	calls := a.calls()
	if !strings.Contains(calls, "hc templates --json") || !strings.Contains(calls, "hc run ") {
		t.Fatalf("template を読んで hc run を打っていない: %s", calls)
	}
	if strings.Index(calls, "hc templates") > strings.Index(calls, "hc run ") {
		t.Fatalf("template を照らす前に hc run を打った: %s", calls)
	}
	at, _ := os.ReadFile(a.log + ".settings")
	var m map[string]any
	if err := json.Unmarshal(at, &m); err != nil {
		t.Fatalf("hc run の時点の設定が読めない: %s", at)
	}
	got, _ := json.Marshal(m["trustedWorkspaces"])
	if string(got) != `["/owner",`+strconv.Quote(a.cwd())+`]` || m["theme"] != "dark" {
		t.Fatalf("hc run の時点の設定: %s", at)
	}
}

// ADR-0070 受け入れ条件 10（ADR-0070 決めたこと 4・24・27）: 起動の直前の照らしは、決めた形でない行を断り、理由を知らせ、hc run を打たない。
// hc の置き場に残った前の回の template（boot は消さない）も、置き場の今の行を照らすので断る。
func TestAgyReviewerRefusesBadTemplate(t *testing.T) {
	for name, line := range map[string]string{
		"Claude のモデル":       strings.Replace(agyLine, "gemini-4-neon", "claude-opus-5-5", 1),
		"--model が 2 つ":     strings.Replace(agyLine, "--dangerously-skip-permissions", "--dangerously-skip-permissions --model claude-opus-5-5", 1),
		"; でつないだ 2 つ目":      agyLine + "; claude",
		"更新を止める変数が無い":       strings.Replace(agyLine, "AGY_CLI_DISABLE_AUTO_UPDATE=true ", "", 1),
		"状態の報告の変数が無い":       strings.Replace(agyLine, "AGY_CLI_OSC7501=on ", "", 1),
		"Orchestrator のモデル": strings.Replace(agyLine, "gemini-4-neon", "gemini-pro-orchestrator", 1),
		"effort が外の値":       strings.Replace(agyLine, "--effort high", "--effort max", 1),
		"model に大文字":        strings.Replace(agyLine, "gemini-4-neon", "Gemini-4-neon", 1),
		"model に空白":         strings.Replace(agyLine, "gemini-4-neon", "gemini-4 neon", 1),
		"前の回の keyring の葉の行": "env $(andon tools env) andon agy run --model gemini-4-neon --effort high --dangerously-skip-permissions",
	} {
		t.Run(name, func(t *testing.T) {
			a := newAgyLaunch(t, "agy-review", line)
			why, final := a.start()
			if strings.Contains(a.calls(), "hc run ") {
				t.Fatalf("合わない行で hc run を打った: %s", a.calls())
			}
			if final || !strings.Contains(why, "hc run を打たない（D-0001-r1 は todo のまま") || !strings.Contains(why, "決めた形でない") {
				t.Fatalf("理由が違う: %q（final=%v）", why, final)
			}
			if _, err := os.Stat(a.settingsPath()); err == nil {
				t.Fatal("合わない行で agy の設定を書いた")
			}
		})
	}
	// 通す行: --model gemini-4-hydrogen --effort xhigh に書き換えた行
	a := newAgyLaunch(t, "agy-review", strings.Replace(agyLine, "--model gemini-4-neon --effort high", "--model gemini-4-hydrogen --effort xhigh", 1))
	if why, _ := a.start(); why != "" || !strings.Contains(a.calls(), "hc run ") {
		t.Fatalf("Hydrogen の xhigh の行を断った: %q", why)
	}
	// template が無い: hc run を打たない
	a = newAgyLaunch(t, "agy-review", agyLine)
	os.WriteFile(os.Getenv("TEMPLATES"), []byte(`{"templates":[]}`), 0o644)
	if why, _ := a.start(); !strings.Contains(why, "template agy-review が無い") || strings.Contains(a.calls(), "hc run ") {
		t.Fatalf("template が無いのに起動した・理由が違う: %q", why)
	}
}

// ADR-0070 受け入れ条件 20: agy の設定が JSON として読めない・書けないときは、hc run を打たず、理由を知らせる。設定は書き換えない。
func TestAgyReviewerSettingsUnusable(t *testing.T) {
	a := newAgyLaunch(t, "agy-review", agyLine)
	if err := os.MkdirAll(filepath.Dir(a.settingsPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a.settingsPath(), []byte(`{"trustedWorkspaces": [`), 0o600)
	why, _ := a.start()
	if strings.Contains(a.calls(), "hc run ") || !strings.Contains(why, "信頼済みとして足せない") || !strings.Contains(why, "JSON として読めない") {
		t.Fatalf("読めない設定で起動した・理由が違う: %q", why)
	}
	if b, _ := os.ReadFile(a.settingsPath()); string(b) != `{"trustedWorkspaces": [` {
		t.Fatalf("読めない設定を書き換えた: %s", b)
	}
	if os.Getuid() == 0 {
		t.Skip("root は権限で書けなくならない")
	}
	a = newAgyLaunch(t, "agy-review", agyLine)
	dir := filepath.Dir(a.settingsPath())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a.settingsPath(), []byte(`{}`), 0o600)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	why, _ = a.start()
	if strings.Contains(a.calls(), "hc run ") || !strings.Contains(why, "書けない") {
		t.Fatalf("書けない設定で起動した・理由が違う: %q", why)
	}
}

// ADR-0070 受け入れ条件 20: Codex と Claude のレビュアーでは、agy の設定に触らない（置き場も作らない）。
func TestNonAgyReviewerLeavesAgySettings(t *testing.T) {
	for _, profile := range []string{"codex-review", "claude-review"} {
		a := newAgyLaunch(t, profile, agyLine)
		if profile == "claude-review" {
			a.p.tasks[0]["profile"] = "codex" // Claude のレビュアーは Codex の担当の課題に付く
		}
		why, _ := a.start()
		if why != "" || !strings.Contains(a.calls(), "hc run ") {
			t.Fatalf("%s を起動しない: %q", profile, why)
		}
		if _, err := os.Stat(filepath.Join(a.home, ".gemini")); err == nil {
			t.Errorf("%s で agy の設定に触った", profile)
		}
	}
}
