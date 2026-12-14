package issue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/gate"
	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"

	"go.yaml.in/yaml/v3"
)

func TestAuthorized(t *testing.T) {
	auto := ledger.Settings{Review: "on", MustFix: "major", Reviewer: "codex-review", ReviewRounds: "2", Merge: "auto"}
	person := auto
	person.Merge = "person"
	minor := auto
	minor.MustFix = "minor"
	for _, c := range []struct {
		name                string
		before, now         ledger.Settings
		status              string
		trusted             bool
		gateMerge, nowMerge string
		tier                string
		held                bool
		want                bool
		why                 string
	}{
		{"変わっていない", auto, auto, "review", true, "B", "B", "B", false, true, ""},
		{"gate のあとに止められた（ADR-0056 決めたこと 9。A7）", auto, auto, "review", true, "B", "B", "B", true, false, "止めた（理由の課題 A-0009）"},
		{"merge: person に変わった", auto, person, "review", true, "B", "B", "B", false, false, "予約キー"},
		{"must_fix が変わった", auto, minor, "review", true, "B", "B", "B", false, false, "予約キー"},
		{"Chief of Staff でない者が書いた", auto, auto, "review", false, "B", "B", "B", false, false, "Chief of Staff"},
		{"review でなくなった", auto, auto, "doing", true, "B", "B", "B", false, false, "review でなくなった"},
		{"委譲を取り消した", auto, auto, "review", true, "B", "none", "B", false, false, "B → none"},
		{"委譲を広げた（判定とずれる）", auto, auto, "review", true, "A", "B", "A", false, false, "A → B"},
		{"委譲の外", auto, auto, "review", true, "A", "A", "B", false, false, "merge=A < tier B"},
	} {
		got, why := Authorized(c.before, c.now, c.status, c.trusted, c.gateMerge, c.nowMerge, c.tier, "A-0009", c.held)
		if got != c.want || !strings.Contains(why, c.why) {
			t.Errorf("%s: Authorized = %v %q, want %v（%q を含む）", c.name, got, why, c.want, c.why)
		}
	}
}

// ADR-0041 受け入れ条件 8: 名指しの grant で gate が approve したあとに、その grant を revoke すると、マージの直前の読み直しが断る。
// 読み直しは gate と同じ gate.Delegated で課題ごとの値を引く（名指しの値は C、取り消したあとは型 andon の B）。
func TestAuthorizedNamedGrantRevoked(t *testing.T) {
	auto := ledger.Settings{Review: "on", MustFix: "major", Reviewer: "codex-review", ReviewRounds: "2", Merge: "auto"}
	const named = `{"id":"d1","scope":"merge","value":"C","by":"owner","at":"2026-11-21","evidence":"x","issues":["A-0001"]`
	read := func(grant string) delegate.Result {
		f, err := delegate.Parse([]byte(`{"version":1,"project":"andon","preset":"andon","grants":[`+grant+`]}`), "andon")
		if err != nil {
			t.Fatal(err)
		}
		return delegate.FromFile(f, "2026-11-21")
	}
	rep := &contract.Report{}
	gateMerge, grant := gate.Delegated(read(named+`}`), "A-0001", rep)
	if gateMerge != "C" || grant != "d1" {
		t.Fatalf("gate のときの値: %s %q", gateMerge, grant)
	}
	if ok, why := Authorized(auto, auto, "review", true, gateMerge, gateMerge, "C", "", false); !ok {
		t.Fatalf("取り消す前に断った: %s", why)
	}
	nowMerge, _ := gate.Delegated(read(named+`,"revoked":{"at":"2026-11-21","by":"owner","reason":"やめる"}}`), "A-0001", rep)
	if ok, why := Authorized(auto, auto, "review", true, gateMerge, nowMerge, "C", "", false); ok || !strings.Contains(why, "C → B") {
		t.Errorf("取り消したあとの読み直し = %v %q, want 断る（C → B）", ok, why)
	}
	yes := true
	oneWay := &contract.Report{Risk: &contract.Risk{OneWay: &yes}}
	if m, _ := gate.Delegated(read(named+`}`), "A-0001", oneWay); m != "B" {
		t.Errorf("one_way の申告のある課題で名指しを読んだ: %s", m)
	}
}

func TestChecksStill(t *testing.T) {
	h1, h2 := strings.Repeat("a", 40), strings.Repeat("b", 40)
	ok := gate.GitHubChecks{State: "success", Names: []string{}}
	for _, c := range []struct {
		name     string
		now      string
		checks   gate.GitHubChecks
		optional bool
		want     bool
		why      string
	}{
		{"変わっていない", h1, ok, false, true, ""},
		{"gate のあとに push された", h2, ok, false, false, "head が gate のあとに動いた"},
		{"checks が走り直した", h1, gate.GitHubChecks{State: "pending", Names: []string{"test"}}, false, false, "pending: test"},
		{"checks が落ちた", h1, gate.GitHubChecks{State: "failure", Names: []string{"image"}}, false, false, "failure: image"},
		{"checks が消えた（要る）", h1, gate.GitHubChecks{State: "none"}, false, false, "none"},
		{"checks が無い（要らない repo）", h1, gate.GitHubChecks{State: "none"}, true, true, ""},
	} {
		got, why := ChecksStill(h1, c.now, c.checks, c.optional)
		if got != c.want || !strings.Contains(why, c.why) {
			t.Errorf("%s: ChecksStill = %v %q, want %v（%q を含む）", c.name, got, why, c.want, c.why)
		}
	}
}

func TestRetryMerge(t *testing.T) {
	base := "gh pr merge: exit status 1 GraphQL: Base branch was modified. Review and try the merge again. (mergePullRequest)"
	for _, c := range []struct {
		name, failure string
		retries       int
		want          bool
	}{
		{"1回目", base, 0, true},
		{"上限の1つ手前", base, mergeRetries - 1, true},
		{"上限", base, mergeRetries, false},
		{"head が動いた", "gh pr merge: exit status 1 GraphQL: Head branch was modified. Review and try the merge again. (mergePullRequest)", 0, false},
		{"衝突", "gh pr merge: exit status 1 GraphQL: Pull Request is not mergeable (mergePullRequest)", 0, false},
		{"base が古い（ruleset）", "gh pr merge: exit status 1 GraphQL: Head branch is out of date (mergePullRequest)", 0, false},
		{"502", "gh pr merge: exit status 1 HTTP 502: Bad Gateway", 0, false},
		// ADR-0056 決めたこと 12（A7）: 必須の check で断られた（印を書いた直後の BLOCKED）も、3 回まで打ち直し、4 回目で問いにする
		{"必須の check で断られた 1 回目", "gh pr merge: exit status 1 X Pull request example/app#7 is not mergeable: the base branch policy prohibits the merge.", 0, true},
		{"必須の check で断られた 3 回目", "gh pr merge: exit status 1 X Pull request example/app#7 is not mergeable: the base branch policy prohibits the merge.", mergeRetries - 1, true},
		{"必須の check で断られた 4 回目", "gh pr merge: exit status 1 X Pull request example/app#7 is not mergeable: the base branch policy prohibits the merge.", mergeRetries, false},
		{"文が無い", "gh pr merge: exit status 1 ", 0, false},
	} {
		if got := RetryMerge(c.failure, c.retries); got != c.want {
			t.Errorf("%s: RetryMerge = %v, want %v", c.name, got, c.want)
		}
	}
}

// ADR-0056 A7（決めたこと 14 の細部）: gate が判定できなかったときの問いの先頭（推奨）は「原因を直して回し直す」。
func TestGateFailedQuestion(t *testing.T) {
	q := GateFailedQuestion("T-0001", "タイトル", "andon issue gate T-0001: 終了コード 3 x")
	if len(q.Options) != 2 || q.Options[0].Pick == nil || !*q.Options[0].Pick || !strings.Contains(q.Options[0].Label, "原因を直して") || !strings.Contains(q.Options[0].Label, "回し直す") {
		t.Errorf("先頭が原因を直して回し直すでない: %+v", q.Options)
	}
	if q.Options[1].Pick != nil || !strings.Contains(q.Options[1].Label, "オーナーが PR を読んで") {
		t.Errorf("2 つ目がオーナーが読むでない: %+v", q.Options[1])
	}
	if q.From != "gate" || q.Kind != "irreversible" || q.Facts[0] != "andon issue gate T-0001: 終了コード 3 x" {
		t.Errorf("問いの形: %+v", q)
	}
}

// gh pr merge が失敗したあと、gate の判定した head のまま MERGED ならオーナーが先にマージしたとして問いにしない。
// head が違う・MERGED でない・返事が読めないときは今までどおり問いにする（dispatcher.md §7.2 #5）。
func TestMergedBefore(t *testing.T) {
	head, other, merge := "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	for _, c := range []struct {
		name, view string
		want       bool
	}{
		{"同じ head で MERGED", `{"state":"MERGED","headRefOid":"` + head + `","mergeCommit":{"oid":"` + merge + `"}}`, true},
		{"違う head で MERGED", `{"state":"MERGED","headRefOid":"` + other + `","mergeCommit":{"oid":"` + merge + `"}}`, false},
		{"OPEN のまま", `{"state":"OPEN","headRefOid":"` + head + `","mergeCommit":null}`, false},
		{"CLOSED", `{"state":"CLOSED","headRefOid":"` + head + `","mergeCommit":null}`, false},
		{"マージの commit が無い", `{"state":"MERGED","headRefOid":"` + head + `","mergeCommit":null}`, false},
		{"head が無い", `{"state":"MERGED","mergeCommit":{"oid":"` + merge + `"}}`, false},
		{"読めない", `HTTP 502`, false},
	} {
		sha, ok := MergedBefore(c.view, head)
		if ok != c.want || (ok && sha != merge) {
			t.Errorf("%s: got (%q, %v), want ok=%v", c.name, sha, ok, c.want)
		}
	}
	if _, ok := MergedBefore(`{"state":"MERGED","headRefOid":"","mergeCommit":{"oid":"`+merge+`"}}`, ""); ok {
		t.Error("gate の head が空でも MERGED とした")
	}
}

// TestOpenAt は ADR-0068 決めたこと 9: gh pr merge が断られたあと、読み直した PR が同じ head のまま開いているときだけ、遅れを読み直す。
func TestOpenAt(t *testing.T) {
	head, other := "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "1111111111111111111111111111111111111111"
	for _, c := range []struct {
		name, view, gate string
		want             bool
	}{
		{"同じ head で OPEN", `{"state":"OPEN","headRefOid":"` + head + `","mergeCommit":null}`, head, true},
		{"head が動いた", `{"state":"OPEN","headRefOid":"` + other + `","mergeCommit":null}`, head, false},
		{"MERGED", `{"state":"MERGED","headRefOid":"` + head + `","mergeCommit":{"oid":"` + other + `"}}`, head, false},
		{"CLOSED", `{"state":"CLOSED","headRefOid":"` + head + `","mergeCommit":null}`, head, false},
		{"head が無い", `{"state":"OPEN","mergeCommit":null}`, head, false},
		{"gate の head が空", `{"state":"OPEN","headRefOid":"","mergeCommit":null}`, "", false},
		{"読めない", `HTTP 502`, head, false},
	} {
		if got := OpenAt(c.view, c.gate); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// gate が approve か needs_human か behind を決めたあと、open の PR の head が判定した head から動いたときだけ回し直す。
// fix（担当が ready し直す）・dispatcher がマージした・オーナーがマージした・閉じた PR は回し直さない（dispatcher.md §5 の P6a）。
// 受け入れ条件 3 の前半: 回し直す判定は、仕組みが働く repo として古い base を見ずに決めたもの（記録に reserve_update）。
// 決めた時に既定ブランチが進んでいなくても回し直す（決めたあとに main が検査の置き場を変えていても、働く repo の間は rebase を頼まれない）。
// 働かない repo の判定は、古い base を見て通したので回し直さない。
func TestReserveGuarded(t *testing.T) {
	n := func(i int) *int { return &i }
	for _, c := range []struct {
		name string
		g    gate.Record
		want bool
	}{
		{"働く repo で既定ブランチが 3 commit 先", gate.Record{ReserveUpdate: true, BaseAhead: n(3)}, true},
		{"働く repo で既定ブランチが 1 commit 先", gate.Record{ReserveUpdate: true, BaseAhead: n(1)}, true},
		{"働く repo で既定ブランチが進んでいない（決めたあとに main が進みうる）", gate.Record{ReserveUpdate: true, BaseAhead: n(0)}, true},
		{"働かない repo（古い base を見て通した）", gate.Record{BaseAhead: n(3)}, false},
		{"働かない repo で既定ブランチが進んでいない", gate.Record{BaseAhead: n(0)}, false},
		{"前のバージョンの記録（どちらも無い）", gate.Record{}, false},
	} {
		if got := ReserveGuarded(c.g); got != c.want {
			t.Errorf("%s: ReserveGuarded = %v, want %v", c.name, got, c.want)
		}
	}
}

// guardLost は、既定の branch と ruleset を読めて働かない repo に変わったときだけ回し直す。読めない巡（権限・404・形が違う）は
// 働かない repo と読まず、回し直さない（gate.RepoReserve の Read が偽）。
func TestRulesetLost(t *testing.T) {
	for _, c := range []struct {
		name string
		rs   gate.Reserve
		want bool
	}{
		{"読めて働かない（オーナーが ruleset を戻した）", gate.Reserve{Read: true, Why: "ruleset が base の最新も印 andon/gate も求めていない"}, true},
		{"読めて働く", gate.Reserve{Read: true, Works: true}, false},
		{"ruleset が読めない", gate.Reserve{Why: "ruleset が読めない: HTTP 404"}, false},
		{"既定の branch が読めない", gate.Reserve{Why: "既定の branch が読めない"}, false},
	} {
		if got := RulesetLost(c.rs); got != c.want {
			t.Errorf("%s: RulesetLost = %v, want %v", c.name, got, c.want)
		}
	}
}

// guardLost を、偽の gh と偽の kanban で通す。既定の branch か ruleset が読めない巡（権限・404・形が違う）は、働かない repo に
// 変わったと読まず、gate の問いを閉じず、PR も聞かずに偽を返す（次に聞く巡で聞き直す）。読めて働かない repo に変わったときは、
// gate の問いを閉じて真を返す（同じ head で gate を回し直す）。読めて働くときは回し直さない。
func TestGuardLostUnreadRuleset(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh が無い")
	}
	pkg, err := filepath.Abs(filepath.Join("..", "..", "package"))
	if err != nil {
		t.Fatal(err)
	}
	works := `[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"tests"},{"context":"andon/gate"}]}}]`
	cases := []struct {
		name, branch, rules string
		lost                bool
		log                 string // ログに出る行の一部
	}{
		{"既定の branch が 404", "fail:HTTP 404: Not Found", works, false, "の仕組みが働く repo かを確かめられない（既定の branch が読めない: "},
		{"既定の branch が空", "", works, false, "の仕組みが働く repo かを確かめられない（既定の branch が読めない。"},
		{"ruleset が権限で読めない", "main", "fail:HTTP 403: Resource not accessible by integration", false, "の仕組みが働く repo かを確かめられない（ruleset が読めない: "},
		{"ruleset が配列でない", "main", `{"message":"Not Found"}`, false, "の仕組みが働く repo かを確かめられない（ruleset の規則が読めない（配列でない）"},
		{"読めて働く", "main", works, false, ""},
		{"読めて働かない repo に変わった", "main", `[]`, true, "repo が働かない repo に変わった（ruleset が base の最新も印 andon/gate も求めていない）。gate を回し直す"},
	}
	sha := strings.Repeat("a", 40)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			t.Setenv("ANDON_WORKSPACE", dir)
			t.Setenv("ANDON_HOME", pkg)
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			t.Setenv("CODEX_HOME", "")
			t.Setenv("FAKE", dir)
			for name, v := range map[string]string{"branch": c.branch, "rules": c.rules} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			gh := `#!/bin/sh
echo "gh $*" >> "$FAKE/calls"
answer() { v=$(cat "$FAKE/$1"); case "$v" in fail:*) echo "${v#fail:}" >&2; exit 1 ;; esac; printf '%s\n' "$v"; }
` + prViewFn + `case "$*" in
  "api repos/example/app --jq .default_branch") answer branch ;;
  "api repos/example/app/rules/branches/main?per_page=100") answer rules ;;
  "pr view "*) pr_view '7 example/app' poll '{"state":"OPEN","headRefOid":"` + sha + `"}' "$@" ;;
  *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
`
			kanban := `#!/bin/sh
echo "kanban $*" >> "$FAKE/calls"
case "$1" in
  questions) echo '[{"id":"T-0001","n":1,"status":"open"}]' ;;
esac
`
			bin := filepath.Join(dir, "bin")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, body := range map[string]string{"gh": gh, "kanban": kanban} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			l := &ledger.Ledger{Root: dir, Slug: "demo", Dir: filepath.Join(dir, "kanban")}
			lib := l.Library("T-0001")
			for p, v := range map[string]string{
				filepath.Join(lib, "gate", sha+".json"):   `{"head":"` + sha + `","decision":"approve","reserve_update":true,"base_ahead":0}`,
				filepath.Join(lib, "questions", "1.json"): `{"from":"gate"}`,
			} {
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(v), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cx := &ctx{l: l, id: "T-0001", issue: ledger.Issue{"id": "T-0001", "repo": "github.com/example/app"}}
			w := contract.Merging{Decision: "approve", Sha: sha}
			rep := &contract.Report{PR: "https://github.com/example/app/pull/7"}
			var res contract.Merge
			got := cx.guardLost(&w, rep, &res, true, time.Now())
			b, _ := os.ReadFile(filepath.Join(dir, "calls"))
			calls, log := string(b), strings.Join(res.Log, "\n")
			if got != c.lost {
				t.Fatalf("guardLost = %v, want %v。ログ: %s。呼び出し: %s", got, c.lost, log, calls)
			}
			if c.log != "" && !strings.Contains(log, c.log) {
				t.Fatalf("ログに %q が無い: %s", c.log, log)
			}
			closed := strings.Contains(calls, "kanban answer --decided-by machine -- T-0001#1 ")
			if closed != c.lost {
				t.Fatalf("gate の問いを閉じたか = %v, want %v。呼び出し: %s", closed, c.lost, calls)
			}
			if asked := strings.Contains(calls, "gh pr view"); asked != c.lost {
				t.Fatalf("PR を聞いたか = %v, want %v。呼び出し: %s", asked, c.lost, calls)
			}
			if res.State != "" {
				t.Fatalf("res.State = %q（上限でないのに rate-limited にした）", res.State)
			}
		})
	}
}

func TestHeadMoved(t *testing.T) {
	h1, h2 := strings.Repeat("a", 40), strings.Repeat("b", 40)
	m := func(decision, merged string) contract.Merging {
		return contract.Merging{Row: 3, Sha: h1, Decision: decision, Merged: merged}
	}
	for _, c := range []struct {
		name        string
		w           contract.Merging
		state, head string
		want        bool
	}{
		{"approve のあとに push された", m("approve", ""), "OPEN", h2, true},
		{"needs_human のあとに push された", m("needs_human", ""), "OPEN", h2, true},
		{"前の PR 待ち（behind）のあとに push された（ADR-0067 決めたこと 8）", m("behind", ""), "OPEN", h2, true},
		{"head が同じ", m("approve", ""), "OPEN", h1, false},
		{"前の PR 待ちで head が同じ", m("behind", ""), "OPEN", h1, false},
		{"fix は担当が ready し直す", m("fix", ""), "OPEN", h2, false},
		{"dispatcher がマージした", m("approve", strings.Repeat("c", 40)), "OPEN", h2, false},
		{"オーナーが別の head でマージした（settle の道）", m("needs_human", ""), "MERGED", h2, false},
		{"閉じた PR", m("approve", ""), "CLOSED", h2, false},
		{"head が読めない", m("approve", ""), "OPEN", "", false},
		{"判定した head が無い（決めていない）", contract.Merging{Row: 3, Decision: "needs_human"}, "OPEN", h2, false},
	} {
		if got := HeadMoved(c.w, c.state, c.head); got != c.want {
			t.Errorf("%s: HeadMoved = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCloseQuestionAfterAnswer(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh が無い")
	}
	dir := t.TempDir()
	fake := "#!/bin/sh\necho \"$*\" >> \"$FAKE/calls\"\ncase \"$1\" in\n" +
		"  answer) [ ! -f \"$FAKE/answered\" ] || { echo 'not open' >&2; exit 1; } ;;\n" +
		"  received) [ ! -f \"$FAKE/fail\" ] || { echo 'not answered' >&2; exit 1; } ;;\nesac\n"
	os.WriteFile(filepath.Join(dir, "kanban"), []byte(fake), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE", dir)
	c := &ctx{l: &ledger.Ledger{Root: dir, Slug: "x", Dir: dir}, id: "T-0001"}
	calls := func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "calls"))
		os.Remove(filepath.Join(dir, "calls"))
		return string(b)
	}

	if err := c.closeQuestion("T-0001#1", "open", "head が動いた"); err != nil || calls() != "answer --decided-by machine -- T-0001#1 head が動いた\nreceived T-0001#1\n" {
		t.Fatalf("open の問いを答えて受け取っていない: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "answered"), nil, 0o644)
	if err := c.closeQuestion("T-0001#1", "open", "head が動いた"); err != nil || !strings.HasSuffix(calls(), "received T-0001#1\n") {
		t.Fatalf("一覧のあとに答えられた問いを受け取っていない: %v", err)
	}
	if err := c.closeQuestion("T-0001#2", "answered", "head が動いた"); err != nil || calls() != "received T-0001#2\n" {
		t.Fatalf("答えのある問いに答えを書いた・受け取っていない: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "fail"), nil, 0o644)
	if err := c.closeQuestion("T-0001#1", "open", "head が動いた"); err == nil || !strings.Contains(err.Error(), "answer:") {
		t.Fatalf("受け取れないのに誤りを返していない: %v", err)
	}
}

// settle と merge が閉じた gate の問いの答えに、本物の kanban の CLI で decidedBy: machine が付く（ADR-0049 受け入れ条件 3）。
// gate の問いに答えを書くのは closeQuestion だけで、settle も merge もそれを呼ぶ（書き手の数は dispatcher の
// TestMachineGateAnswersMatchWriters が見る）。gate の外の問いと、オーナーが先に答えた gate の問いには触らない。
func TestGateAnswersMarkedMachine(t *testing.T) {
	bin := ledgertest.Kanban(t)
	root := filepath.Join(t.TempDir(), "sample-site")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("KANBAN_ROOT", root)
	t.Setenv("HC_TERMINAL_ID", "")
	l := &ledger.Ledger{Root: root, Slug: "sample-site", Dir: filepath.Join(root, "kanban")}
	run := func(args ...string) {
		t.Helper()
		if _, err := l.Run("", args...); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "--root", root, "--prefix", "T", "--repo", "github.com/example/sample-site")
	run("add", "タイトル", "--repo", "github.com/example/sample-site")
	for range 4 {
		run("ask", "T-0001", "マージするか", "--kind", "line")
	}
	lib := l.Library("T-0001")
	for n, from := range map[int]string{1: "gate", 2: "gate", 3: "issue", 4: "gate"} {
		p := filepath.Join(lib, "questions", fmt.Sprint(n)+".json")
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(`{"from": "`+from+`"}`), 0o644)
	}
	run("answer", "--decided-by", "owner", "T-0001#4", "担当に直させる")

	c := &ctx{l: l, id: "T-0001"}
	var res contract.Merge
	c.closeGateQuestions("PR の head が gate のあとに動いた（aaaa → bbbb）。gate が今の head で回し直す", &res)
	if len(res.Log) != 0 {
		t.Fatalf("log: %v", res.Log)
	}
	b, err := os.ReadFile(filepath.Join(l.Dir, "issues", "T-0001", "questions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var qs []map[string]any
	if err := yaml.Unmarshal(b, &qs); err != nil {
		t.Fatal(err)
	}
	want := map[int][2]string{
		1: {"received", "machine"}, 2: {"received", "machine"}, 3: {"open", ""}, 4: {"received", "owner"},
	}
	for _, q := range qs {
		n := q["n"].(int)
		got := [2]string{fmt.Sprint(q["status"]), ""}
		if v, ok := q["decidedBy"]; ok {
			got[1] = fmt.Sprint(v)
		}
		if got != want[n] {
			t.Errorf("#%d: status, decidedBy = %v, want %v\n%s", n, got, want[n], b)
		}
	}
}

// staleGateFixture は、本物の kanban の CLI で課題 T-0001 を作って doing にし、gate の記録（head・時刻・merged）を置く。
// kanban の時計（DECK_NOW）は止め、問い・review の行・gate の記録を全部同じ秒に置く（前後は kanban の履歴の行の順でしか分からない）。
// ask は次の番号の問いを出し、from と、事実の gate の記録の行が指す head（空なら行を書かない）を問いの JSON に書く。
type staleGateFixture struct {
	t   *testing.T
	l   *ledger.Ledger
	lib string
	n   int
}

const staleGateNow = "2026-11-01T00:10:00Z"

func newStaleGateFixture(t *testing.T) *staleGateFixture {
	t.Helper()
	bin := ledgertest.Kanban(t)
	root := filepath.Join(t.TempDir(), "sample-site")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("KANBAN_ROOT", root)
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("DECK_NOW", staleGateNow)
	l := &ledger.Ledger{Root: root, Slug: "sample-site", Dir: filepath.Join(root, "kanban")}
	f := &staleGateFixture{t: t, l: l}
	f.run("init", "--root", root, "--prefix", "T")
	f.run("add", "タイトル")
	f.run("start", "T-0001")
	f.run("set", "T-0001", "worktree=", "branch=") // start は打った所の checkout を書く
	f.lib = l.Library("T-0001")
	return f
}

func (f *staleGateFixture) run(args ...string) {
	f.t.Helper()
	if _, err := f.l.Run("", args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *staleGateFixture) record(head, at string, merged bool) {
	f.t.Helper()
	p := filepath.Join(f.lib, "gate", head+".json")
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.Marshal(map[string]any{"head": head, "at": at, "decision": "approve", "merged": merged})
	if err := os.WriteFile(p, b, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *staleGateFixture) ask(from, head string) {
	f.t.Helper()
	f.run("ask", "T-0001", "マージするか", "--kind", "line")
	f.n++
	facts := []string{"PR https://github.com/example/sample-site/pull/7"}
	if head != "" {
		facts = append(facts, gate.RecordFact(filepath.Join(f.lib, "gate", head+".json")))
	}
	p := filepath.Join(f.lib, "questions", fmt.Sprint(f.n)+".json")
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.Marshal(map[string]any{"from": from, "facts": facts})
	if err := os.WriteFile(p, b, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// review は、それまでに出た問いを全部越えて課題を review に入れる（担当の submit の形）。
func (f *staleGateFixture) review() {
	f.t.Helper()
	var past []string
	for n := 1; n <= f.n; n++ {
		past = append(past, fmt.Sprintf("T-0001#%d", n))
	}
	args := []string{"review", "T-0001"}
	if len(past) > 0 {
		args = append(args, "--past", strings.Join(past, ","))
	}
	f.run(args...)
}

// answers は問いの番号ごとの答え。
func (f *staleGateFixture) answers() map[int]string {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.l.Dir, "issues", "T-0001", "questions.yaml"))
	if err != nil {
		f.t.Fatal(err)
	}
	var qs []map[string]any
	if err := yaml.Unmarshal(b, &qs); err != nil {
		f.t.Fatal(err)
	}
	got := map[int]string{}
	for _, q := range qs {
		if a, ok := q["answer"]; ok {
			got[q["n"].(int)] = fmt.Sprint(a)
		}
	}
	return got
}

// statuses は問いの番号ごとの status と decidedBy。
func (f *staleGateFixture) statuses() map[int][2]string {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.l.Dir, "issues", "T-0001", "questions.yaml"))
	if err != nil {
		f.t.Fatal(err)
	}
	var qs []map[string]any
	if err := yaml.Unmarshal(b, &qs); err != nil {
		f.t.Fatal(err)
	}
	got := map[int][2]string{}
	for _, q := range qs {
		s := [2]string{fmt.Sprint(q["status"]), ""}
		if v, ok := q["decidedBy"]; ok {
			s[1] = fmt.Sprint(v)
		}
		got[q["n"].(int)] = s
	}
	return got
}

// gate が判定できずに出した問い（事実に gate の記録の行が無く、どの head の問いか読めない）も、課題が今の review の行に入るより前に
// 出たもの（前の review の行の問い）は、merge が前の head の問いと同じに閉じる。今の head の問いと、今の review の行のあとに出た問いと、
// gate の外の問いは残す。問い・review の行・gate の記録は全部同じ秒で、前後は kanban の履歴の行の順で決まる。
func TestCloseStaleGateQuestionsClosesHeadlessAskedBefore(t *testing.T) {
	f := newStaleGateFixture(t)
	head, old := strings.Repeat("b", 40), strings.Repeat("a", 40)
	f.ask("gate", "")   // 1: 前の review の行で gate が判定できずに出した問い
	f.ask("gate", old)  // 2: 前の head の問い
	f.ask("issue", "")  // 3: gate の外の問い
	f.review()          // 担当が越えて今の review の行に入る
	f.ask("gate", head) // 4: 今の head の問い
	f.ask("gate", "")   // 5: 今の review の行のあとに gate が判定できずに出した問い
	f.record(head, staleGateNow, false)
	// ほかの課題の同じ番号の問いが今の review の行のあとに出ても、課題 T-0001 の問いの出た行と取り違えない
	f.run("add", "ほかの課題")
	f.run("ask", "T-0002", "マージするか", "--kind", "line")

	c := &ctx{l: f.l, id: "T-0001"}
	var res contract.Merge
	c.closeStaleGateQuestions(head, &res)
	want := map[int][2]string{
		1: {"received", "machine"}, 2: {"received", "machine"}, 3: {"open", ""}, 4: {"open", ""}, 5: {"open", ""},
	}
	if got := f.statuses(); !maps.Equal(got, want) {
		t.Fatalf("status, decidedBy = %v, want %v\nlog: %v", got, want, res.Log)
	}
	if !slices.ContainsFunc(res.Log, func(s string) bool {
		return strings.Contains(s, "gate が判定できずに出した問い T-0001#1 を閉じた")
	}) {
		t.Errorf("判定できずに出した問いを閉じたログが無い: %v", res.Log)
	}
	// 課題がまだ review に入っていない（履歴に review の行が無い）なら、どの head の問いか読めない問いは閉じない
	g := newStaleGateFixture(t)
	g.ask("gate", "")
	g.record(head, staleGateNow, false)
	c = &ctx{l: g.l, id: "T-0001"}
	c.closeStaleGateQuestions(head, &res)
	if got := g.statuses(); got[1] != [2]string{"open", ""} {
		t.Fatalf("review の行が無いのに閉じた: %v", got)
	}
}

// gate が新しい review の行で決めたとき、前の行で出た今の head の問い（担当が作業中に戻し、dispatcher が閉じる前に head を変えずに
// review へ戻した）も閉じる（ADR-0083 決めたこと 8）。答えは決めた文で印は machine、オーナーが答えていれば答えは書かず受け取るだけ。
// 今の行で出た今の head の問い（needs_human の問い）は残す。履歴に review の行が無ければ閉じない。
func TestCloseStaleGateQuestionsClosesSameHeadAskedBefore(t *testing.T) {
	f := newStaleGateFixture(t)
	head := strings.Repeat("b", 40)
	f.ask("gate", head) // 1: 前の review の行で出た今の head の問い（open）
	f.ask("gate", head) // 2: 同じ形で、オーナーが答えた問い
	f.run("answer", "--decided-by", "owner", "T-0001#2", "担当に直させる")
	f.review()          // 担当が head を変えずに review へ戻る（submit は gate の問いを数えない）
	f.ask("gate", head) // 3: 今の review の行で gate が出した問い
	f.record(head, staleGateNow, false)

	c := &ctx{l: f.l, id: "T-0001"}
	var res contract.Merge
	c.closeStaleGateQuestions(head, &res)
	want := map[int][2]string{1: {"received", "machine"}, 2: {"received", "owner"}, 3: {"open", ""}}
	if got := f.statuses(); !maps.Equal(got, want) {
		t.Fatalf("status, decidedBy = %v, want %v\nlog: %v", got, want, res.Log)
	}
	answers := f.answers()
	record := filepath.Join(f.lib, "gate", head+".json")
	if a, w := answers[1], "担当が作業中に戻してからレビュー待ちに戻した。gate が今の head（"+head[:12]+"）で決め直した（記録 "+record+"）"; a != w {
		t.Errorf("#1 の答え %q, want %q", a, w)
	}
	if answers[2] != "担当に直させる" {
		t.Errorf("オーナーの答えを上書きした: %q", answers[2])
	}
	if !slices.ContainsFunc(res.Log, func(s string) bool {
		return strings.Contains(s, "前の review の行で出た gate の問い T-0001#1 を閉じた")
	}) {
		t.Errorf("閉じたログが無い: %v", res.Log)
	}
	// 課題がまだ review に入っていなければ（履歴に review の行が無い）、今の head の問いは閉じない
	g := newStaleGateFixture(t)
	g.ask("gate", head)
	g.record(head, staleGateNow, false)
	c = &ctx{l: g.l, id: "T-0001"}
	c.closeStaleGateQuestions(head, &res)
	if got := g.statuses(); got[1] != [2]string{"open", ""} {
		t.Fatalf("review の行が無いのに閉じた: %v", got)
	}
}

// 作業中に戻った課題の gate の問いを settle が閉じる（ADR-0083 決めたこと 4・5）: open の問いは決めた文と印 machine で受け取り、
// 答えのある問いは答えと印を変えずに受け取る。gate の外の問いと受け取った問いには触らない。
func TestCloseDoingGateQuestions(t *testing.T) {
	f := newStaleGateFixture(t)
	head := strings.Repeat("b", 40)
	f.ask("gate", head) // 1: open
	f.ask("gate", "")   // 2: gate が判定できずに出した問い
	f.ask("gate", head) // 3: オーナーが答えた
	f.run("answer", "--decided-by", "owner", "T-0001#3", "担当に直させる")
	f.ask("issue", "") // 4: 担当の問い
	c := &ctx{l: f.l, id: "T-0001"}
	var res contract.Settle
	c.closeDoingGateQuestions(&res)
	want := map[int][2]string{1: {"received", "machine"}, 2: {"received", "machine"}, 3: {"received", "owner"}, 4: {"open", ""}}
	if got := f.statuses(); !maps.Equal(got, want) {
		t.Fatalf("status, decidedBy = %v, want %v\nlog: %v", got, want, res.Log)
	}
	answers := f.answers()
	if answers[1] != DoingGateAnswer || answers[2] != DoingGateAnswer || answers[3] != "担当に直させる" {
		t.Fatalf("答え: %v", answers)
	}
	if len(res.Log) != 3 {
		t.Errorf("閉じたログは問いごとに 1 行: %v", res.Log)
	}
}

// approve の巡で前の head の gate の問いを閉じるのに一時に失敗し、同じ巡で dispatcher がマージしたあとの片付け: finish は、
// dispatcher がマージした head（gate の記録の merged）より前に出た gate の問いを数える前に閉じ直し、片付ける。
// マージした head の問いと、マージのあとに出た問いは今までどおり数えて断る。dispatcher がマージしていなければ閉じ直さない。
func TestFinishClosesStaleGateQuestionsAfterDispatcherMerge(t *testing.T) {
	for _, c := range []string{"git", "sh"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s が無い", c)
		}
	}
	head, old := strings.Repeat("b", 40), strings.Repeat("a", 40)
	for _, c := range []struct {
		name   string
		merged bool
		extra  func(*staleGateFixture)
		want   string // 空なら片付く
	}{
		{"前の head の問いと判定できずに出した問いは閉じ直して片付ける", true, func(*staleGateFixture) {}, ""},
		{"マージした head の問いは数えて断る", true, func(f *staleGateFixture) { f.ask("gate", head) }, "T-0001#3（open）"},
		{"マージのあとに出た gate の問いは数えて断る", true, func(f *staleGateFixture) { f.ask("gate", "") }, "T-0001#3（open）"},
		{"dispatcher がマージしていなければ閉じ直さない", false, func(*staleGateFixture) {}, "T-0001#1（open）"},
		// マージのあとに gate がほかの head を判定していれば（Chief of Staff が doing に戻して担当が出し直した）、その head の問いを閉じない
		{"マージした記録より新しい記録があれば閉じ直さない", true, func(f *staleGateFixture) {
			h2 := strings.Repeat("c", 40)
			f.record(h2, "2026-11-01T00:30:00Z", false)
			f.ask("gate", h2)
		}, "T-0001#3（open）"},
		{"マージした記録と同じ時刻の記録があれば閉じ直さない", true, func(f *staleGateFixture) {
			f.record(strings.Repeat("c", 40), staleGateNow, false)
		}, "T-0001#1（open）"},
		{"読めない gate の記録があれば閉じ直さない", true, func(f *staleGateFixture) {
			os.WriteFile(filepath.Join(f.lib, "gate", strings.Repeat("c", 40)+".json"), []byte("{"), 0o644)
		}, "T-0001#1（open）"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newStaleGateFixture(t)
			bin := filepath.Join(t.TempDir(), "bin")
			os.MkdirAll(bin, 0o755)
			os.WriteFile(filepath.Join(bin, "hc"), []byte("#!/bin/sh\ncase $1 in ls) echo '{\"terminals\":[]}' ;; *) exit 9 ;; esac\n"), 0o755)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("HOME", filepath.Join(t.TempDir(), "home"))
			t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
			t.Setenv("ANDON_WORKSPACE", t.TempDir())
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			t.Setenv("CODEX_HOME", "")
			f.ask("gate", old) // 1: 前の head の問い
			f.ask("gate", "")  // 2: 前の review の行で gate が判定できずに出した問い
			f.review()
			f.record(head, staleGateNow, c.merged)
			c.extra(f) // 今の review の行のあと（同じ秒）に出る問いと記録
			t2, err := f.l.Show("T-0001")
			if err != nil {
				t.Fatal(err)
			}
			cx := &ctx{l: f.l, id: "T-0001", issue: t2}
			var out bytes.Buffer
			err = cx.finishAfter(&out, true)
			got := f.statuses()
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("断る理由が %q でない: %v（出力 %q）", c.want, err, out.String())
				}
				if got[1] != [2]string{"open", ""} && c.name != "マージした head の問いは数えて断る" && c.name != "マージのあとに出た gate の問いは数えて断る" {
					t.Fatalf("閉じ直してはいけないのに閉じた: %v", got)
				}
				if got[3][0] == "received" {
					t.Fatalf("今の head かマージのあとの問いを閉じた: %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("片付けない: %v（出力 %q）", err, out.String())
			}
			if got[1] != [2]string{"received", "machine"} || got[2] != [2]string{"received", "machine"} {
				t.Fatalf("前の head の問いと判定できずに出した問いを閉じ直していない: %v", got)
			}
			if s, _ := f.l.Show("T-0001"); s.Str("status") != "done" {
				t.Fatalf("done にしていない: %v", s.Str("status"))
			}
		})
	}
}

// 問いの出た行が kanban の履歴から読めない（壊れた行・消えた行）とき、gate が新しい review の行で決めたら、問いの出た時刻
// （questions.yaml の asked）が review に入った行の時刻より前の秒なら前の行の問いとして閉じる（ADR-0083 決めたこと 8）。
// 閉じないと、同じ head のまま approve に変わったとき問いが残ったまま dispatcher がマージし、片付けが問いで断られる。
// 同じ秒なら前か後か言えないので残す（今の行で出た問いを閉じない側に倒す）。
func TestCloseStaleGateQuestionsAskRowUnreadable(t *testing.T) {
	head := strings.Repeat("b", 40)
	cases := []struct {
		name     string
		head     string // 問い 1 の事実の gate の記録が指す head（空は gate が判定できずに出した問い）
		reviewAt string // review に入った行の時刻（問い 1 は staleGateNow に出る）
		breakRow int    // 履歴の行を壊す問いの番号
		drop     bool   // 壊す代わりに行を消す
		want1    string // 問い 1 の status
		want2    string // 問い 2（今の review の行で出た問い）の status
	}{
		{"前の秒に出た今の head の問いの行が壊れている", head, "2026-11-01T00:11:00Z", 1, false, "received", "open"},
		{"前の秒に出た今の head の問いの行が消えている", head, "2026-11-01T00:11:00Z", 1, true, "received", "open"},
		{"前の秒に出た判定できずに出した問いの行が壊れている", "", "2026-11-01T00:11:00Z", 1, false, "received", "open"},
		{"同じ秒に出た問いの行が壊れていれば残す", head, staleGateNow, 1, false, "open", "open"},
		{"今の行で出た問いの行が壊れていても残す", head, "2026-11-01T00:11:00Z", 2, false, "received", "open"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newStaleGateFixture(t)
			f.ask("gate", tc.head) // 1: 前の review の行で出た問い
			t.Setenv("DECK_NOW", tc.reviewAt)
			f.review()
			f.ask("gate", head) // 2: 今の review の行で gate が出した問い
			f.record(head, tc.reviewAt, false)
			p := filepath.Join(f.l.Dir, "log.jsonl")
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			hit := 0
			for _, line := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
				var r ledger.Row
				if json.Unmarshal([]byte(line), &r) == nil && ledger.CanonID(r.ID) == "T-0001" && r.Change["status"] == "open" {
					if q, ok := r.Change["question"].(float64); ok && int(q) == tc.breakRow {
						hit++
						if tc.drop {
							continue
						}
						line = `{"at": "` + line[:20]
					}
				}
				out = append(out, line)
			}
			if hit != 1 {
				t.Fatalf("前提: 問い %d の出た行が履歴に 1 つでない: %d", tc.breakRow, hit)
			}
			if err := os.WriteFile(p, []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			c := &ctx{l: f.l, id: "T-0001"}
			var res contract.Merge
			c.closeStaleGateQuestions(head, &res)
			got := f.statuses()
			if got[1][0] != tc.want1 || got[2][0] != tc.want2 {
				t.Fatalf("status = %v, want 1 %s・2 %s\nlog: %v", got, tc.want1, tc.want2, res.Log)
			}
		})
	}
}

// 問いの控え（library/questions/<n>.json）が無いか壊れていると、gate の問いか見分けられない。gate が kanban に問いを置いてから控えを
// 書くまでの間に落ちると、控えの無い問いが残る（ledger.Ask）。settle は、控えの無い問いのうち dispatcher の端末が出した問い（gate の
// 問いを出すのは dispatcher の端末の andon issue merge だけ）を gate の問いとして閉じ、ほかの読めない問いは閉じられないことを Log に
// 書いて、次の読みで見直す（控えを直せば閉じる）。黙って飛ばさない（ADR-0083 決めたこと 4）。
func TestCloseDoingGateQuestionsUnreadableCopy(t *testing.T) {
	cases := []struct {
		name  string
		by    string                                 // 問いを置いた端末
		copy  func(t *testing.T, p string, l string) // 控えのパス p と log.jsonl のパス l を受けて、読めない形にする
		close bool                                   // gate の問いとして閉じる
	}{
		{"dispatcher が置いて控えを書く前に落ちた", "dispatcher", func(*testing.T, string, string) {}, true},
		{"担当が置いた控えの無い問い", "t7", func(*testing.T, string, string) {}, false},
		{"控えが壊れている", "dispatcher", func(t *testing.T, p, _ string) { writeCopy(t, p, "{broken") }, false},
		{"控えが空", "dispatcher", func(t *testing.T, p, _ string) { writeCopy(t, p, "") }, false},
		{"控えを読む権限が無い", "dispatcher", func(t *testing.T, p, _ string) {
			writeCopy(t, p, `{"from": "gate"}`)
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadFile(p); err == nil {
				t.Skip("権限の無いファイルを読めてしまう（root で走っている）")
			}
		}, false},
		{"控えが無く履歴も読めない", "dispatcher", func(t *testing.T, _, l string) {
			if err := os.Rename(l, l+".away"); err != nil {
				t.Fatal(err)
			}
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newStaleGateFixture(t)
			t.Setenv("HC_TERMINAL_ID", tc.by)
			f.run("ask", "T-0001", "マージするか", "--kind", "line")
			t.Setenv("HC_TERMINAL_ID", "")
			p := filepath.Join(f.lib, "questions", "1.json")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			l := filepath.Join(f.l.Dir, "log.jsonl")
			tc.copy(t, p, l)
			c := &ctx{l: f.l, id: "T-0001"}
			var res contract.Settle
			c.closeDoingGateQuestions(&res)
			if _, err := os.Stat(l + ".away"); err == nil {
				if err := os.Rename(l+".away", l); err != nil {
					t.Fatal(err)
				}
			}
			got := f.statuses()[1]
			logged := slices.ContainsFunc(res.Log, func(s string) bool {
				return strings.Contains(s, "T-0001#1 の控え") && strings.Contains(s, "次の読みで見直す")
			})
			switch {
			case tc.close && (got != [2]string{"received", "machine"} || f.answers()[1] != DoingGateAnswer):
				t.Fatalf("gate の問いとして決めた文で閉じていない: %v %q\nlog: %v", got, f.answers()[1], res.Log)
			case !tc.close && (got[0] != "open" || !logged):
				t.Fatalf("見分けられない問いを閉じたか、Log に書かない: %v\nlog: %v", got, res.Log)
			}
		})
	}
	// 控えを直せば、次の読みで gate の問いとして閉じる
	t.Run("控えを直した次の読み", func(t *testing.T) {
		f := newStaleGateFixture(t)
		f.ask("gate", strings.Repeat("b", 40))
		p := filepath.Join(f.lib, "questions", "1.json")
		good, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		writeCopy(t, p, "{broken")
		c := &ctx{l: f.l, id: "T-0001"}
		var res contract.Settle
		c.closeDoingGateQuestions(&res)
		if f.statuses()[1][0] != "open" || !slices.ContainsFunc(res.Log, func(s string) bool { return strings.Contains(s, "次の読みで見直す") }) {
			t.Fatalf("壊れた控えの問いを閉じたか、Log に書かない: %v\nlog: %v", f.statuses(), res.Log)
		}
		writeCopy(t, p, string(good))
		res = contract.Settle{}
		c.closeDoingGateQuestions(&res)
		if got := f.statuses()[1]; got != [2]string{"received", "machine"} {
			t.Fatalf("控えを直したあと閉じていない: %v\nlog: %v", got, res.Log)
		}
	})
}

func writeCopy(t *testing.T, p, body string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
