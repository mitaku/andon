package gate

import (
	"strings"
	"testing"

	"andon/internal/ledger"
)

// rulesBody は rules/branches の応答（required_status_checks の規則 1 つ）。
func rulesBody(strict bool, checks ...string) string {
	var cs []string
	for _, c := range checks {
		cs = append(cs, `{"context": "`+c+`"}`)
	}
	s := "false"
	if strict {
		s = "true"
	}
	return `[{"type": "pull_request", "parameters": {"required_approving_review_count": 0}},
	  {"type": "required_status_checks", "ruleset_source_type": "Repository", "ruleset_id": 1,
	   "parameters": {"strict_required_status_checks_policy": ` + s + `, "required_status_checks": [` + strings.Join(cs, ",") + `]}}]`
}

// 受け入れ条件 1: 仕組みが働く repo では、PR の分かれ目より後に main で検査の置き場が変わっていても（PR 自身が置き場を変えて
// main が進んでいても、読み切れなくても）、古い base を理由にせず approve かオーナー待ちを決める。同じ事実で、働かない repo では差し戻す。
func TestReserveUpdateSkipsStaleBase(t *testing.T) {
	r, err := ParseRules([]byte(rulesBody(true, "tests", "go", GateContext)))
	if err != nil {
		t.Fatal(err)
	}
	works, why := ReserveUpdate(r, "squash")
	if !works || why != "" {
		t.Fatalf("base の最新と印を求める ruleset を働く repo と読まない: %v %q", works, why)
	}
	base := Facts{PROpen: true, RepoKnown: true, Tier: "B", MergeLevel: "B", ReviewRequired: true,
		Review: ledger.Review{State: "current"}, GitHubChecks: GitHubChecks{State: "success", Names: []string{"go", "tests"}},
		StaleBase: []string{"tests/verify-andon.sh"}, BaseAhead: 3}
	for name, m := range map[string]func(*Facts){
		"既定ブランチで置き場が変わった": func(*Facts) {},
		"読み切れない":          func(f *Facts) { f.StaleBase, f.BaseUnread = nil, true },
		"PR が置き場を変えた":     func(f *Facts) { f.StaleBase, f.OwnChecks = nil, []string{"tests/x.sh"} },
	} {
		f := base
		m(&f)
		if d, rs := Decide(f); d != "fix" || !strings.HasPrefix(rs[0], "base が古い: ") {
			t.Fatalf("%s: 働かない repo で古い base を差し戻さない: %s %v", name, d, rs)
		}
		f.ReserveUpdate = works
		if d, rs := Decide(f); d != "approve" {
			t.Fatalf("%s: 働く repo で古い base を理由にした: %s %v", name, d, rs)
		}
		f.MergeLevel = "A"
		if d, rs := Decide(f); d != "needs_human" || strings.HasPrefix(rs[0], "base が古い") {
			t.Fatalf("%s: 働く repo の委譲の外をオーナー待ちにしない: %s %v", name, d, rs)
		}
	}
	// 働く repo でも、ほかの差し戻しの理由はそのまま返す
	f := base
	f.ReserveUpdate, f.GitHubChecks = true, GitHubChecks{State: "failure", Names: []string{"tests"}}
	if d, rs := Decide(f); d != "fix" || !strings.HasPrefix(rs[0], "GitHub の checks が落ちた") {
		t.Fatalf("働く repo で落ちた checks を差し戻さない: %s %v", d, rs)
	}
}

// 受け入れ条件 2: ruleset が読めない・base の最新だけを求めて印が必須でない・印だけを必須にしている・マージの方式が rebase の repo は、
// 働かない repo と同じに決める（古い base を差し戻す）。
func TestReserveUpdateNotWorking(t *testing.T) {
	stale := Facts{PROpen: true, RepoKnown: true, Tier: "B", MergeLevel: "B", Review: ledger.Review{State: "current"},
		GitHubChecks: GitHubChecks{State: "success"}, StaleBase: []string{"tests/a.sh"}, BaseAhead: 1}
	for _, c := range []struct {
		name, body, merge, why string
	}{
		{"base の最新だけ", rulesBody(true, "tests", "go"), "squash", "印 andon/gate を必須にしていない"},
		{"印だけ", rulesBody(false, "tests", GateContext), "squash", "base の最新を求めていない"},
		{"どちらも無い", rulesBody(false, "tests"), "squash", "base の最新も印"},
		{"規則が無い", `[]`, "squash", "base の最新も印"},
		{"rebase", rulesBody(true, GateContext), "rebase", "rebase"},
		{"名前の似た check", rulesBody(true, "andon/gate-x", "Andon/Gate"), "merge", "印 andon/gate を必須にしていない"},
	} {
		r, err := ParseRules([]byte(c.body))
		if err != nil {
			t.Fatalf("%s: 読めない: %v", c.name, err)
		}
		works, why := ReserveUpdate(r, c.merge)
		if works || !strings.Contains(why, c.why) {
			t.Fatalf("%s: 働く repo と読んだ・理由が違う: %v %q", c.name, works, why)
		}
		f := stale
		f.ReserveUpdate = works
		if d, rs := Decide(f); d != "fix" || !strings.HasPrefix(rs[0], "base が古い: ") {
			t.Fatalf("%s: 古い base を差し戻さない: %s %v", c.name, d, rs)
		}
	}
	// 規則が別の ruleset に分かれていても、両方が効いていれば働く（GitHub は規則を重ねて効かせる）
	split := `[{"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": true, "required_status_checks": [{"context": "tests"}]}},
	  {"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": false, "required_status_checks": [{"context": "andon/gate"}]}}]`
	if r, err := ParseRules([]byte(split)); err != nil || !r.Strict || !r.GateRequired {
		t.Fatalf("2 つの ruleset に分かれた規則を読めない: %+v %v", r, err)
	}
	// 読めない応答は誤り（呼び手は働かない repo として扱う）
	var many strings.Builder
	many.WriteString("[")
	for i := range rulesPerPage {
		if i > 0 {
			many.WriteString(",")
		}
		many.WriteString(`{"type": "deletion"}`)
	}
	many.WriteString("]")
	for _, s := range []string{``, `{}`, `null`, `{"message": "Not Found"}`, many.String(),
		`[{"type": "required_status_checks"}]`,
		`[{"type": "required_status_checks", "parameters": {"required_status_checks": [{"context": "andon/gate"}]}}]`,
		`[{"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": true}}]`} {
		if _, err := ParseRules([]byte(s)); err == nil {
			t.Fatalf("読めない応答を読めたとした: %.80q", s)
		}
	}
}

func TestRateLimited(t *testing.T) {
	if !RateLimited(errString("gh api: exit status 1 API rate limit exceeded for user")) || RateLimited(errString("HTTP 404: Not Found")) || RateLimited(nil) {
		t.Fatal("上限の見分けが違う")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
