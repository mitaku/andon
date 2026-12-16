package issue

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// createKanban は andon issue create が打つ kanban の CLI の偽物（root・add・set・show・list）。add は S-0008 を返す。
const createKanban = `#!/usr/bin/env bash
printf 'kanban %s\n' "$*" >>"$LOG"
case $1 in
  root) echo "$FAKE_ROOT" ;;
  add) cat >/dev/null; echo S-0008 ;;
  set) echo "$2 updated" ;;
  show) cat "$FAKE_ROOT/show-$2.json" ;;
  list) cat "$FAKE_ROOT/list.json" 2>/dev/null || echo '[]' ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

func newCreate(t *testing.T) *startFixture {
	t.Helper()
	f := newStart(t)
	if err := os.WriteFile(filepath.Join(f.plant, "bin", "kanban"), []byte(createKanban), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(f.root, "show-S-0008.json"), []byte(js(map[string]any{"issue": map[string]any{"id": "S-0008", "status": "todo"}})), 0o644)
	return f
}

func (f *startFixture) create(args ...string) (int, string, string) {
	f.t.Helper()
	os.Remove(f.log)
	var out, errb bytes.Buffer
	rc := Create(args, strings.NewReader("# x\n"), &out, &errb)
	return rc, out.String(), errb.String()
}

func (f *startFixture) logged() string {
	b, _ := os.ReadFile(f.log)
	return string(b)
}

// ADR-0070 受け入れ条件 5: 並びが ["agy-review"] のプロジェクトで、andon issue create に review=on を渡して reviewer を渡さないと、
// 課題に reviewer=agy-review が書かれる。reviewer=codex-review を渡すと、候補を並べた文を出して断り、課題を足さない。
func TestCreateWritesRuleReviewer(t *testing.T) {
	f := newCreate(t)
	f.project(`{"version":1,"project":{"title":"Sample site","prefix":"S"},"repos":["github.com/example/sample-site"],"chief_of_staff":{"reviewers":["agy-review"]}}`, "owner@example.com")

	rc, out, errs := f.create("Add the button", "--repo", "github.com/example/sample-site", "--profile", "claude", "review=on", "estimate=small")
	if rc != 0 || errs != "" {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errs)
	}
	if !strings.Contains(f.logged(), "kanban set S-0008 review=on estimate=small reviewer=agy-review\n") {
		t.Fatalf("規則の値 agy-review を書かない: %s", f.logged())
	}

	rc, out, errs = f.create("Add the button", "--repo", "github.com/example/sample-site", "--profile", "claude", "review=on", "reviewer=codex-review", "estimate=small")
	want := "andon issue create: reviewer=codex-review はこの課題のレビュアーの候補に無い（候補は選ぶ順に agy-review。project.json の chief_of_staff.reviewers と担当のブランドで決まる）。何も足していない\n"
	if rc != exitFail || out != "" || errs != want {
		t.Fatalf("候補に無い reviewer: rc=%d out=%q err=%q", rc, out, errs)
	}
	if strings.Contains(f.logged(), "kanban add") || strings.Contains(f.logged(), "kanban set") {
		t.Fatalf("断ったのに課題を足した: %s", f.logged())
	}

	// 候補にある値は、規則の値でなくてもそのまま書く（Codex の担当の候補は claude-review が先で、そのあとに並び）
	rc, _, errs = f.create("Add the button", "--profile", "codex", "review=on", "reviewer=agy-review", "estimate=small")
	if rc != 0 || errs != "" || !strings.Contains(f.logged(), "kanban set S-0008 review=on reviewer=agy-review estimate=small\n") {
		t.Fatalf("候補にある値を書かない: rc=%d err=%q %s", rc, errs, f.logged())
	}
	// --dry-run も規則の値を書く key=value に入れる（何も足さない）
	rc, out, errs = f.create("Add the button", "--profile", "claude", "review=on", "estimate=small", "--dry-run", "--json")
	var plan struct{ Keys []string }
	if rc != 0 || json.Unmarshal([]byte(out), &plan) != nil || strings.Join(plan.Keys, " ") != "review=on estimate=small reviewer=agy-review" {
		t.Fatalf("--dry-run: rc=%d out=%q err=%q", rc, out, errs)
	}
	if strings.Contains(f.logged(), "kanban add") {
		t.Fatalf("--dry-run なのに足した: %s", f.logged())
	}
}

// 並びが無いプロジェクトでは今と同じく codex-review（Codex の担当は claude-review）。review が off なら reviewer を書かない。
// Chief Engineer とレビュアーの課題には書かない。project.json が読めなければ既定の並びで続け、理由を 1 行出す。
func TestCreateRuleReviewerDefaults(t *testing.T) {
	f := newCreate(t)
	for _, c := range []struct {
		args []string
		want string // kanban set の行
	}{
		{[]string{"--profile", "claude", "review=on"}, "kanban set S-0008 review=on reviewer=codex-review\n"},
		{[]string{"--profile", "codex", "review=on"}, "kanban set S-0008 review=on reviewer=claude-review\n"},
		{[]string{"--profile", "claude", "review=off"}, "kanban set S-0008 review=off\n"},
		{[]string{"--profile", "chief-engineer", "review=on"}, "kanban set S-0008 review=on\n"},
		{[]string{"--profile", "claude", "review=on", "reviewer=claude-review"}, ""},
	} {
		rc, _, errs := f.create(append([]string{"Add the button"}, c.args...)...)
		switch {
		case c.want == "" && (rc != exitFail || !strings.Contains(errs, "reviewer=claude-review はこの課題のレビュアーの候補に無い（候補は選ぶ順に codex-review。")):
			t.Errorf("%q: 担当と同じブランドの reviewer を断らない: rc=%d err=%q", c.args, rc, errs)
		case c.want != "" && (rc != 0 || !strings.Contains(f.logged(), c.want)):
			t.Errorf("%q: rc=%d err=%q 書いたもの %s", c.args, rc, errs, f.logged())
		}
	}
	// project.json が壊れている（空の並び）: 既定の並びで書き、理由を 1 行出す
	f.project(`{"version":1,"project":{"title":"Sample site","prefix":"S"},"repos":[],"chief_of_staff":{"reviewers":[]}}`, "owner@example.com")
	rc, _, errs := f.create("Add the button", "--profile", "claude", "review=on")
	if rc != 0 || !strings.Contains(f.logged(), "reviewer=codex-review\n") ||
		errs != "andon issue create: レビュアーの並びは既定の codex-review として読む（projects/sample-site/project.json の形が違う: chief_of_staff.reviewers が空の並び（書くなら codex-review・agy-review から 1 つ以上。既定の codex-review にするならキーごと消す））\n" {
		t.Fatalf("読めない並び: rc=%d err=%q %s", rc, errs, f.logged())
	}
	// 並びを使わない課題（review が off で reviewer も渡さない・Chief Engineer）では、読めない理由を出さない
	for _, args := range [][]string{{"--profile", "claude", "review=off"}, {"--profile", "chief-engineer", "review=on"}} {
		if rc, _, errs := f.create(append([]string{"Add the button"}, args...)...); rc != 0 || errs != "" {
			t.Errorf("%q: 並びを使わないのに理由を出した: rc=%d err=%q", args, rc, errs)
		}
	}
}

// 依頼書の欄にだけ書いた Reviewer（key=value で渡していない）は、規則の値で補って黙って上書きせず、ほかの予約キーと同じく断る。
// 欄の値が規則の値と同じなら、渡し忘れでないので通す。
func TestCreateRefusesReviewerOnlyInBrief(t *testing.T) {
	f := newCreate(t)
	f.project(`{"version":1,"project":{"title":"Sample site","prefix":"S"},"repos":["github.com/example/sample-site"],"chief_of_staff":{"reviewers":["codex-review","agy-review"]}}`, "owner@example.com")
	for _, c := range []struct {
		profile, line, want string // want が空なら通る
		dry                 bool
	}{
		{"claude", "- Reviewer: agy-review ★", "依頼書の ## Settings 欄に、渡していない予約キーの値がある（- Reviewer: agy-review ★）", false},
		{"claude", "- Reviewer: agy-review", "依頼書の ## Settings 欄に、渡していない予約キーの値がある（- Reviewer: agy-review）", false},
		{"claude", "- Reviewer: agy-review", "依頼書の ## Settings 欄に、渡していない予約キーの値がある（- Reviewer: agy-review）", true},
		{"codex", "- Reviewer: agy-review", "依頼書の ## Settings 欄に、渡していない予約キーの値がある（- Reviewer: agy-review）", false},
		{"claude", "- Reviewer: codex-review", "", false},
	} {
		var out, errb bytes.Buffer
		os.Remove(f.log)
		args := []string{"Add the button", "--profile", c.profile, "--brief", "-", "review=on"}
		if c.dry {
			args = append(args, "--dry-run")
		}
		rc := Create(args, strings.NewReader("# x\n\n## Settings\n"+c.line+"\n"), &out, &errb)
		switch {
		case c.want != "" && (rc != exitFail || !strings.Contains(errb.String(), c.want) || strings.Contains(f.logged(), "kanban add")):
			t.Errorf("%s %q dry=%v: 欄にだけ書いた値を断らない: rc=%d err=%q %s", c.profile, c.line, c.dry, rc, errb.String(), f.logged())
		case c.want == "" && (rc != 0 || !strings.Contains(f.logged(), "reviewer=codex-review\n")):
			t.Errorf("%q: 規則の値と同じ欄で断った: rc=%d err=%q %s", c.line, rc, errb.String(), f.logged())
		}
	}
}
