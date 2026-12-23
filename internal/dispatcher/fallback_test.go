package dispatcher

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"andon/internal/launch"
	"andon/internal/ledger"
)

const fallbackHc = `#!/usr/bin/env bash
d=$FAKE_HC
case $1 in
  get) n=$(( $(cat "$d/$2.gets" 2>/dev/null || echo 0) + 1 )); echo "$n" >"$d/$2.gets"
       [ "$(cat "$d/$2.getfail-at" 2>/dev/null)" != "$n" ] || { echo '{"error":{"kind":"internal"}}' >&2; exit 1; }  # n 回目だけ落ちる
       [ -e "$d/$2.json" ] || { echo '{"error":{"kind":"not_found"}}' >&2; exit 3; }; cat "$d/$2.json" ;;
  read) cat "$d/$2.screen" 2>/dev/null ;;
  send) printf 'send %s\n' "$2" >>"$d/log" ;;
  label) printf 'label %s\n' "${*:2}" >>"$d/log"; [ ! -e "$d/$2.labelfail" ] ;;
  kill|rm) printf '%s %s\n' "$1" "$2" >>"$d/log"; [ ! -e "$d/$2.$1fail" ] ;;
  run) printf 'run %s\n' "$*" >>"$d/log"; cat "$HOME/.gemini/antigravity-cli/settings.json" >"$d/run-settings" 2>/dev/null
       echo '{"address":"t60","first_message":{"sent":true,"started":true}}' ;;
  templates) cat "$d/templates.json" 2>/dev/null || echo '{"templates":[]}' ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

const fakeKanban = `#!/usr/bin/env bash
printf 'kanban %s\n' "$*" >>"$FAKE_HC/log"
case "$*" in *agent=*) [ -e "$FAKE_HC/set-agent-fails" ] && { echo 'lock busy' >&2; exit 1; } ;; esac
exit 0
`

// 実測の Claude Code の使用量の上限の文（pickup_test の ProviderError と同じ）。
const allowanceMsg = "You've hit your usage limit · resets 3pm"

func newFallback(t *testing.T, impl string) *retryFixture {
	t.Helper()
	f := newRetry(t)
	bin := filepath.Join(f.d, "bin")
	for name, body := range map[string]string{"hc": fallbackHc, "kanban": fakeKanban} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.p.tasks = []ledger.Issue{
		{"id": "S-7", "status": "review", "agent": "t42", "profile": impl},
		{"id": "S-7-r1", "parent": "S-7", "status": "doing", "agent": "t50", "profile": "codex-review", "title": "S-7 のレビュー（1 回目）"},
	}
	f.term("t50", "error", allowanceMsg, 0, false)
	f.p.c.WS = filepath.Join(f.d, "workspace") // project.json の無いセル（並びは既定の codex-review）。テストの cwd の repo を読まない
	return f
}

func TestFallbackRule(t *testing.T) {
	both := []string{"codex-review", "agy-review"}
	for _, c := range []struct {
		impl, reviewer string
		reviewers      []string
		want           string
		ok             bool
	}{
		{"claude", "codex-review", nil, "", false},
		{"sonnet", "codex-review", nil, "", false},
		{"codex", "codex-review", nil, "claude-review", true},
		{"codex", "claude-review", nil, "", false},
		{"claude", "claude-review", nil, "codex-review", true},
		{"codex", "reviewer", nil, "", false},
		// ADR-0070 受け入れ条件 6 の表（ADR-0070 決めたこと 8）
		{"claude", "codex-review", both, "agy-review", true},
		{"claude", "agy-review", both, "codex-review", true},
		{"claude", "agy-review", []string{"agy-review"}, "", false},
		{"codex", "claude-review", both, "agy-review", true},
		{"sonnet", "codex-review", []string{"agy-review", "codex-review"}, "agy-review", true},
	} {
		if got, ok := Fallback(c.impl, c.reviewer, c.reviewers); got != c.want || ok != c.ok {
			t.Errorf("Fallback(%q, %q, %q) = %q, %v; want %q, %v", c.impl, c.reviewer, c.reviewers, got, ok, c.want, c.ok)
		}
	}
	if v := Judge(Seen{Status: "error", Msg: allowanceMsg, StatusMs: 5}, ledger.HarnessOf("codex-review"), nil, Resend{}, 5); !v.Allowance || v.Kind != "error" || v.Retry {
		t.Errorf("使用量の上限の error: %+v", v)
	}
	if v := Judge(Seen{Status: "error", Msg: "Error: tool crashed", StatusMs: 5}, ledger.HarnessOf("codex-review"), nil, Resend{}, 5); v.Allowance {
		t.Errorf("ほかの error を使用量の上限とした: %+v", v)
	}
}

func TestFallbackKeepsBrand(t *testing.T) {
	f := newFallback(t, "claude")
	if got := f.at(0, ""); got != nil {
		t.Fatalf("起動し直そうとした: %q", got)
	}
	if k := f.kinds(); !slices.Equal(k, []string{"S-7-r1:error"}) {
		t.Fatalf("error を知らせていない: %q", k)
	}
	if !strings.Contains(f.log.String(), "別ブランドのプロファイルが候補に残らない") {
		t.Fatalf("ログに理由が無い: %s", f.log.String())
	}
}

func TestFallbackRestarts(t *testing.T) {
	f := newFallback(t, "codex")
	got := f.at(0, "")
	want := []string{"kill t50", "kanban set S-7-r1 profile=claude-review fallback=codex-review → claude-review（使用量の上限で止まった。端末 t50）"}
	if len(got) < 4 || !slices.Equal(got[:2], want) {
		t.Fatalf("起動し直しの手順が違う: %q", got)
	}
	if !strings.HasPrefix(got[2], "run run ") || !strings.Contains(got[2], "--name sample-site-s-7-r1") || !strings.Contains(got[2], "--label issue=S-7-r1") ||
		!strings.Contains(got[2], " claude-review 課題 `sample-site/S-7-r1`。") {
		t.Fatalf("hc run が違う: %q", got[2])
	}
	// Claude 系のレビュアーはセッションの id をラベル session で渡し、kanban の session に書く（andon issue resume が続きから起動する。ADR-0012 決めたこと 8・15）
	m := regexp.MustCompile(`--label session=([0-9a-f-]{36}) --cwd `).FindStringSubmatch(got[2])
	if m == nil {
		t.Fatalf("hc run に session のラベルが無い: %q", got[2])
	}
	if last := got[len(got)-1]; last != "kanban set S-7-r1 agent=t60 session="+m[1] {
		t.Fatalf("agent と session を替えていない: %q", last)
	}
	if len(f.p.st.Pending) != 0 {
		t.Fatalf("起動し直したのに知らせた: %q", f.kinds())
	}
	// 起動の記録（contract.md §18）: レビュアーの課題に launch fallback の1行
	b, err := os.ReadFile(launch.IssuePath(f.p.l.Dir, "S-7-r1"))
	if err != nil {
		t.Fatal(err)
	}
	var rec launch.Record
	if err := json.Unmarshal(b, &rec); err != nil || strings.Count(string(b), "\n") != 1 {
		t.Fatalf("起動の記録が1行の JSON でない: %q %v", b, err)
	}
	if rec.Role != launch.RoleReviewer || rec.Launch != launch.LaunchFallback || rec.Issue == nil || *rec.Issue != "S-7-r1" ||
		rec.Profile != "claude-review" || rec.Terminal != "t60" || rec.Session == nil || *rec.Session != m[1] {
		t.Fatalf("起動の記録: %s", b)
	}
}

func hasPrefix(calls []string, prefix string) bool {
	return slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, prefix) })
}

// 前の端末を止められなければ、起動し直さずに知らせる（kanban も変えない）。
func TestFallbackKillFails(t *testing.T) {
	f := newFallback(t, "codex")
	f.touch("t50.killfail")
	got := f.at(0, "")
	if !slices.Contains(got, "kill t50") || hasPrefix(got, "run ") || hasPrefix(got, "kanban set") {
		t.Fatalf("止められないのに起動し直した: %q", got)
	}
	if k := f.kinds(); !slices.Equal(k, []string{"S-7-r1:error"}) {
		t.Fatalf("知らせない: %q", k)
	}
}

// touch は、偽の hc の振る舞いを変える印のファイルを置く。
func (f *retryFixture) touch(name string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.d, name), nil, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func TestFallbackAgentNotRecorded(t *testing.T) {
	f := newFallback(t, "codex")
	if err := os.WriteFile(filepath.Join(f.d, "set-agent-fails"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got := f.at(0, "")
	// 起動した端末は止めるだけで消さない（印は起動のあとに控えてあり、finish が終わった端末として引いて、残したプロセスを止める）
	if n := len(got); n < 1 || got[n-1] != "kill t60" || hasPrefix(got, "rm ") {
		t.Fatalf("起動した端末を止めていないか、消した: %q", got)
	}
	if k := f.kinds(); !slices.Equal(k, []string{"S-7-r1:error"}) {
		t.Fatalf("起動し直せなかったのに知らせない: %q", k)
	}
}

// withReviewers は、オーナーが commit した project.json の並びを reviewers にしたセルの repo を作り、dispatcher に読ませる
// （ADR-0070 決めたこと 6）。reviewers が空なら chief_of_staff を書かない。
func (f *retryFixture) withReviewers(reviewers ...string) {
	f.t.Helper()
	ws := filepath.Join(f.d, "workspace")
	if err := os.MkdirAll(filepath.Join(ws, "projects", "sample-site"), 0o755); err != nil {
		f.t.Fatal(err)
	}
	git := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", ws}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=o", "GIT_AUTHOR_EMAIL=owner@example.com", "GIT_COMMITTER_NAME=o", "GIT_COMMITTER_EMAIL=owner@example.com")
		if out, err := c.CombinedOutput(); err != nil {
			f.t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if _, err := os.Stat(filepath.Join(ws, ".git")); err != nil {
		git("init", "-q")
	}
	cos := ""
	if len(reviewers) > 0 {
		b, _ := json.Marshal(reviewers)
		cos = `, "chief_of_staff": {"reviewers": ` + string(b) + `}`
	}
	os.WriteFile(filepath.Join(ws, "andon.toml"), []byte("owner = \"owner@example.com\"\n"), 0o644)
	os.WriteFile(filepath.Join(ws, "projects", "sample-site", "project.json"),
		[]byte(`{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": []`+cos+`}`), 0o644)
	git("add", "-A")
	git("commit", "-q", "--allow-empty", "-m", "project")
	f.p.c.WS = ws
	f.p.revs = nil // 巡ごとに読み直す
}

// ADR-0070 受け入れ条件 6（ADR-0070 決めたこと 8）: Claude の担当で codex-review が止まり、並びが [codex-review, agy-review] なら agy-review で起動し直す。
func TestFallbackToNextCandidate(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	f := newFallback(t, "claude")
	f.withReviewers("codex-review", "agy-review")
	f.agyTemplate(agyLine)
	got := f.at(0, "")
	want := []string{"kill t50", "kanban set S-7-r1 profile=agy-review fallback=codex-review → agy-review（使用量の上限で止まった。端末 t50）"}
	if len(got) < 4 || !slices.Equal(got[:2], want) {
		t.Fatalf("起動し直しの手順が違う: %q", got)
	}
	if !strings.HasPrefix(got[2], "run run ") || !strings.Contains(got[2], " agy-review 課題 `sample-site/S-7-r1`。") || strings.Contains(got[2], "--label session=") {
		t.Fatalf("hc run が違う（agy はセッションの id を決めない）: %q", got[2])
	}
	if last := got[len(got)-1]; last != "kanban set S-7-r1 agent=t60 session=" {
		t.Fatalf("agent と session を替えていない: %q", last)
	}
	if len(f.p.st.Pending) != 0 {
		t.Fatalf("起動し直したのに知らせた: %q", f.kinds())
	}
	// ADR-0070 受け入れ条件 20: 付け替えの起動も、hc run を打つ前にレビュアーの作業フォルダを agy の信頼済みに足す
	b, err := os.ReadFile(filepath.Join(f.d, "run-settings"))
	if err != nil || !strings.Contains(string(b), strconv.Quote(filepath.Join(f.p.l.Dir, "issues", "S-7-r1"))) {
		t.Fatalf("hc run の時点で作業フォルダが信頼の並びに無い: %s %v", b, err)
	}
}

// ADR-0070 受け入れ条件 10: 付け替え先の agy-review の template が決めた形でなければ、hc run を打たずに知らせる。
func TestFallbackToAgyRefusesBadTemplate(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	f := newFallback(t, "claude")
	f.withReviewers("codex-review", "agy-review")
	f.agyTemplate(strings.Replace(agyLine, "gemini-4-neon", "claude-opus-5-5", 1))
	got := f.at(0, "")
	for _, l := range got {
		if strings.HasPrefix(l, "run ") {
			t.Fatalf("合わない template で hc run を打った: %q", got)
		}
	}
	if k := f.kinds(); !slices.Equal(k, []string{"S-7-r1:error"}) {
		t.Fatalf("起動できなかったのに知らせない: %q", k)
	}
	if !strings.Contains(f.log.String(), "決めた形でない") {
		t.Fatalf("ログに理由が無い: %s", f.log.String())
	}
	if _, err := os.Stat(filepath.Join(f.d, "home", ".gemini", "antigravity-cli", "settings.json")); err == nil {
		t.Fatal("合わない template で agy の設定を書いた")
	}
}

// agyLine は ADR-0070 決めたこと 27 の agy-review の起動行。
const agyLine = "env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions"

// agyTemplate は偽の hc の template の置き場に、agy-review の起動行 line を置く。
func (f *retryFixture) agyTemplate(line string) {
	f.t.Helper()
	b, _ := json.Marshal(map[string]any{"templates": []map[string]string{{"name": "agy-review", "command": line}}})
	if err := os.WriteFile(filepath.Join(f.d, "templates.json"), b, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// ADR-0070 受け入れ条件 7（ADR-0070 決めたこと 8）: 付け替えたあとのレビュアーがもう一度上限で止まると、付け替えずに知らせる。レビュアーが動いている間に
// 並びの順を入れ替えても 1 回目の付け替えは起き、付け替えたあとに元の課題の reviewer を書き直しても 2 回目は起きない。
func TestFallbackOnlyOnce(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	t.Run("並びの順を入れ替えても 1 回目は起きる", func(t *testing.T) {
		f := newFallback(t, "claude")
		f.p.tasks[0]["reviewer"] = "codex-review"
		f.withReviewers("agy-review", "codex-review") // 起動したときは [codex-review, agy-review] だった
		got := f.at(0, "")
		if len(got) < 2 || got[1] != "kanban set S-7-r1 profile=agy-review fallback=codex-review → agy-review（使用量の上限で止まった。端末 t50）" {
			t.Fatalf("1 回目の付け替えが起きない: %q", got)
		}
	})
	for name, parentReviewer := range map[string]string{"付け替えたあと reviewer を書き直した": "agy-review", "reviewer はそのまま": "codex-review"} {
		t.Run(name, func(t *testing.T) {
			f := newFallback(t, "claude")
			f.withReviewers("codex-review", "agy-review")
			f.p.tasks[0]["reviewer"] = parentReviewer
			f.p.tasks[1]["profile"] = "agy-review"
			f.p.tasks[1]["fallback"] = "codex-review → agy-review（使用量の上限で止まった。端末 t49）"
			if got := f.at(0, ""); got != nil {
				t.Fatalf("2 回目の付け替えをした: %q", got)
			}
			if k := f.kinds(); !slices.Equal(k, []string{"S-7-r1:error"}) {
				t.Fatalf("知らせない: %q", k)
			}
			if !strings.Contains(f.log.String(), "もう付け替えた（codex-review → agy-review") {
				t.Fatalf("ログに理由が無い: %s", f.log.String())
			}
		})
	}
	// 照合が効いていること: キー fallback が無ければ、同じ場面で付け替える
	f := newFallback(t, "claude")
	f.withReviewers("codex-review", "agy-review")
	f.p.tasks[1]["profile"] = "agy-review"
	if got := f.at(0, ""); len(got) < 2 || !strings.HasPrefix(got[1], "kanban set S-7-r1 profile=codex-review fallback=agy-review → codex-review") {
		t.Fatalf("キーの無いレビュアーを付け替えない: %q", got)
	}
}
