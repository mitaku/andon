package gate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRulesGh は、既定の branch と ruleset の規則を答える偽の gh を PATH の先頭に置く。
// branch・rules は答える中身で、"fail:<文>" なら <文> を stderr に出して終了コード 1 で落ちる。
func fakeRulesGh(t *testing.T, branch, rules string) {
	t.Helper()
	dir := t.TempDir()
	for name, v := range map[string]string{"branch": branch, "rules": rules} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
d=` + dir + `
answer() { v=$(cat "$d/$1"); case "$v" in fail:*) echo "${v#fail:}" >&2; exit 1 ;; esac; printf '%s\n' "$v"; }
case "$*" in
  "api repos/example/app --jq .default_branch") answer branch ;;
  "api repos/example/app/rules/branches/main?per_page=100") answer rules ;;
  *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// 読めない（権限・404・形が違う・規則が 1 ページの上限に届いた・既定の branch が読めない）ことと、読めて働かないことを分ける。
// dispatcher の回し直し（internal/issue/merge.go の guardLost）は Read が偽の巡を働かない repo と読まない。gate の判定と impact が読む
// RepoReserveUpdate・ReadReserveUpdate は、読めないときを今までどおり働かない repo（false・誤りなし）と返す。
func TestRepoReserveRead(t *testing.T) {
	works := `[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"tests"},{"context":"andon/gate"}]}}]`
	var many []string
	for range rulesPerPage {
		many = append(many, `{"type":"pull_request","parameters":{}}`)
	}
	cases := []struct {
		name, branch, rules, merge string
		works, read                bool
		why                        string // 理由の頭
	}{
		{"既定の branch が 404", "fail:HTTP 404: Not Found", works, "", false, false, "既定の branch が読めない: "},
		{"既定の branch が権限で読めない", "fail:HTTP 403: Resource not accessible by integration", works, "", false, false, "既定の branch が読めない: "},
		{"既定の branch が空", "", works, "", false, false, "既定の branch が読めない"},
		{"ruleset が 404", "main", "fail:HTTP 404: Not Found", "", false, false, "ruleset が読めない: "},
		{"ruleset が配列でない", "main", `{"message":"Not Found"}`, "", false, false, "ruleset の規則が読めない"},
		{"ruleset が null", "main", `null`, "", false, false, "ruleset の規則が読めない"},
		{"ruleset の規則が上限に届いた", "main", "[" + strings.Join(many, ",") + "]", "", false, false, "ruleset の規則が 100 件以上"},
		{"required_status_checks の parameters が読めない", "main", `[{"type":"required_status_checks","parameters":{}}]`, "", false, false, "ruleset の required_status_checks の規則が読めない"},
		{"ruleset が規則を持たない（戻した）", "main", `[]`, "", false, true, "ruleset が base の最新も印 andon/gate も求めていない"},
		{"印が必須でない", "main", `[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"tests"}]}}]`, "", false, true, "ruleset が印 andon/gate を必須にしていない"},
		{"マージの方式が rebase", "main", works, "rebase", false, true, "条件表のマージの方式が rebase"},
		{"働く", "main", works, "squash", true, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fakeRulesGh(t, c.branch, c.rules)
			r, err := RepoReserve("example/app", c.merge)
			if err != nil {
				t.Fatalf("RepoReserve が誤りを返した: %v", err)
			}
			if r.Works != c.works || r.Read != c.read || !strings.HasPrefix(r.Why, c.why) || (c.why == "" && r.Why != "") {
				t.Fatalf("RepoReserve = %+v、want works=%v read=%v why が %q で始まる", r, c.works, c.read, c.why)
			}
			w, why, err := RepoReserveUpdate("example/app", c.merge)
			if err != nil || w != c.works || why != r.Why {
				t.Fatalf("RepoReserveUpdate = %v, %q, %v、want %v, %q, nil", w, why, err, c.works, r.Why)
			}
		})
	}
}

// gh の上限（rate limit）だけは誤りを返す（呼び手は判定せず次の巡で読み直す）。既定の branch と ruleset のどちらの読みでも。
func TestRepoReserveRateLimited(t *testing.T) {
	for _, c := range []struct{ name, branch, rules string }{
		{"既定の branch", "fail:API rate limit exceeded for user", "[]"},
		{"ruleset", "main", "fail:HTTP 403: API rate limit exceeded"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fakeRulesGh(t, c.branch, c.rules)
			r, err := RepoReserve("example/app", "")
			if err == nil || !RateLimited(err) || r.Read || r.Works {
				t.Fatalf("RepoReserve = %+v, %v、want 上限の誤り", r, err)
			}
		})
	}
}

// gh の失敗が上限かは、gh を打った所（GHFailed）で gh の出力の全体から1回だけ決め、誤りの型に持つ。呼び手は誤りの文でなく
// 型で見分ける: 文に残した分（out）に上限の語が無くても上限と読み、包んだ（%w）誤りでも読み、文に上限の語があっても型が上限でなければ
// 上限と読まない（ADR-0034 決めたこと 9 の gate の落ち方）。
func TestGHFailedRateLimitByType(t *testing.T) {
	exit := errors.New("exit status 1")
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"上限", GHFailed("pr view", exit, "GraphQL: API rate limit exceeded for user ID 1.\n", "GraphQL: API rate limit exceeded for user ID 1."), true},
		{"2 行目の上限（文には 1 行目だけ残す）", GHFailed("pr view", exit, "HTTP 403\ngh: You have exceeded a secondary rate limit.\n", "HTTP 403"), true},
		{"包んだ上限", fmt.Errorf("積んだ課題の前の課題 T-0001 の PR が読めない: %w", GHFailed("pr view", exit, "API rate limit exceeded", "x")), true},
		{"上限でない gh の失敗", GHFailed("pr view", exit, "HTTP 502: Bad Gateway\n", "HTTP 502: Bad Gateway"), false},
		{"文にだけ上限の語がある誤り", errors.New("gh pr view: exit status 1 API rate limit exceeded"), false},
		{"誤りが無い", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := RateLimited(c.err); got != c.want {
				t.Fatalf("RateLimited(%v) = %v、want %v", c.err, got, c.want)
			}
		})
	}
	if got := GHFailed("pr view", exit, "boom\n", "boom").Error(); got != "gh pr view: exit status 1 boom" {
		t.Fatalf("GHFailed の文が前の形でない: %q", got)
	}
}
