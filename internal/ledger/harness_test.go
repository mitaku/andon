package ledger

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"andon/internal/contract"
)

// ADR-0070 受け入れ条件 1（ADR-0070 決めたこと 3）: Brand は agy-review に agy を、codex-review に codex を、claude-review・sonnet・fable に claude を返す。
func TestBrand(t *testing.T) {
	for profile, want := range map[string]string{
		"agy-review": "agy", "codex-review": "codex", "claude-review": "claude", "sonnet": "claude", "fable": "claude",
		"agy": "agy", "codex": "codex", "claude": "claude", "claude-medium": "claude", "chief-of-staff": "claude", "": "claude",
	} {
		if got := Brand(profile); got != want {
			t.Errorf("Brand(%q) = %q, want %q", profile, got, want)
		}
	}
}

// ハーネスの表の決まり: ブランドとレビュアーは重ならず、レビュアーのプロファイルのブランドはその行のブランド、頭の空の行は最後に1つ。
// レビュアーの顔ぶれは contract の ReviewerProfiles（schema の enum と同じ）と同じ。
func TestHarnessTable(t *testing.T) {
	var brands, reviewers []string
	for i, h := range Harnesses {
		if slices.Contains(brands, h.Brand) || slices.Contains(reviewers, h.Reviewer) {
			t.Errorf("行 %d（%s）が重なる", i, h.Brand)
		}
		brands, reviewers = append(brands, h.Brand), append(reviewers, h.Reviewer)
		if Brand(h.Reviewer) != h.Brand {
			t.Errorf("%s のブランドが %s でない: %s", h.Reviewer, h.Brand, Brand(h.Reviewer))
		}
		if (h.Prefix == "") != (i == len(Harnesses)-1) {
			t.Errorf("頭の空の行が最後の1つでない: 行 %d（%s）", i, h.Brand)
		}
		if got, ok := HarnessNamed(h.Brand); !ok || got.Brand != h.Brand {
			t.Errorf("HarnessNamed(%q) = %+v, %v", h.Brand, got, ok)
		}
	}
	if _, ok := HarnessNamed("gemini"); ok {
		t.Error("知らないブランドを表の行として返した")
	}
	a, b := slices.Clone(ReviewerProfiles()), slices.Clone(contract.ReviewerProfiles)
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) {
		t.Errorf("表のレビュアー %q と contract.ReviewerProfiles %q が違う", a, b)
	}
	// トークンを数えるのは Claude と Codex だけ（agy は行を出さない。ADR-0070 決めたこと 18）。セッションの id を決めるのは Claude だけ
	// 続きから起動するとき会話の id を引く先は、Claude が kanban、Codex と agy はそれぞれの記録（ADR-0070 決めたこと 9・29）
	for profile, want := range map[string][3]any{"claude": {"claude", true, ResumeKanban}, "codex": {"codex", false, ResumeCodex},
		"agy-review": {"", false, ResumeAgy}} {
		if h := HarnessOf(profile); h.Tokens != want[0] || h.Session != want[1] || h.Resume != want[2] {
			t.Errorf("HarnessOf(%q) = %+v", profile, h)
		}
	}
}

// ADR-0070 受け入れ条件 3: 規則の値。Claude の担当では並びの順の先頭、Codex の担当では並びに依らず claude-review。
// reviewer を書いた課題では、並びに依らずその値。
func TestRuleReviewer(t *testing.T) {
	for _, c := range []struct {
		impl      string
		reviewers []string
		want      string
		cands     []string
	}{
		{"claude", []string{"agy-review"}, "agy-review", []string{"agy-review"}},
		{"claude", nil, "codex-review", []string{"codex-review"}},
		{"claude", []string{"codex-review", "agy-review"}, "codex-review", []string{"codex-review", "agy-review"}},
		{"claude", []string{"agy-review", "codex-review"}, "agy-review", []string{"agy-review", "codex-review"}},
		{"sonnet", []string{"agy-review"}, "agy-review", []string{"agy-review"}},
		{"codex", nil, "claude-review", []string{"claude-review"}},
		{"codex", []string{"agy-review"}, "claude-review", []string{"claude-review", "agy-review"}},
		{"codex", []string{"codex-review", "agy-review"}, "claude-review", []string{"claude-review", "agy-review"}},
		// 並びの読み口が断る値が来ても、知らない名前・担当と同じブランド・重なりは候補に入れない
		{"claude", []string{"claude-review", "gemini-review", "agy-review", "agy-review"}, "agy-review", []string{"agy-review"}},
	} {
		if got := RuleReviewer(c.impl, c.reviewers); got != c.want {
			t.Errorf("RuleReviewer(%q, %q) = %q, want %q", c.impl, c.reviewers, got, c.want)
		}
		if got := ReviewerCandidates(c.impl, c.reviewers); !slices.Equal(got, c.cands) {
			t.Errorf("ReviewerCandidates(%q, %q) = %q, want %q", c.impl, c.reviewers, got, c.cands)
		}
		task := Issue{"profile": c.impl, "review": "off"}
		if got := SettingsFor(task, c.reviewers).Reviewer; got != c.want {
			t.Errorf("SettingsFor(reviewer 無し, %q, %q).Reviewer = %q, want %q", c.impl, c.reviewers, got, c.want)
		}
	}
	for _, rs := range [][]string{nil, {"codex-review"}, {"codex-review", "agy-review"}} {
		if got := SettingsFor(Issue{"profile": "claude", "reviewer": "agy-review"}, rs).Reviewer; got != "agy-review" {
			t.Errorf("reviewer=agy-review の課題で並び %q のとき %q", rs, got)
		}
	}
	if got := SettingsOf(Issue{"profile": "claude", "reviewer": "gemini-review"}).Reviewer; got != "codex-review" {
		t.Errorf("知らない reviewer を既定に置き換えない: %q", got)
	}
}

// ADR-0070 受け入れ条件 5: 並びが ["agy-review"] のプロジェクトでは、DefaultSettings が書く reviewer も agy-review。
// off のときは書かない。写しの印 ★ は規則の値からの違いに付く。
func TestDefaultSettingsReviewer(t *testing.T) {
	got := DefaultSettings("claude", "on", "person", []string{"agy-review"})
	if !slices.Contains(got, "reviewer=agy-review") {
		t.Errorf("DefaultSettings の reviewer が agy-review でない: %q", got)
	}
	if got := DefaultSettings("claude", "on", "person", nil); !slices.Contains(got, "reviewer=codex-review") {
		t.Errorf("並びが無いときの reviewer が codex-review でない: %q", got)
	}
	if got := DefaultSettings("codex", "on", "person", []string{"agy-review"}); !slices.Contains(got, "reviewer=claude-review") {
		t.Errorf("Codex の担当の reviewer が claude-review でない: %q", got)
	}
	if got := DefaultSettings("claude", "off", "person", []string{"agy-review"}); slices.ContainsFunc(got, func(kv string) bool { return strings.HasPrefix(kv, "reviewer=") }) {
		t.Errorf("off なのに reviewer を書いた: %q", got)
	}
	agy := []string{"agy-review"}
	if Marked(Issue{"profile": "claude"}, "reviewer", "agy-review", agy) || !Marked(Issue{"profile": "claude"}, "reviewer", "codex-review", agy) {
		t.Error("印 ★ が規則の値からの違いに付かない")
	}
	brief, _ := RewriteSettings("# x\n", Issue{"profile": "claude", "reviewer": "agy-review"}, nil, agy)
	if brief != "# x\n\n## Settings\n- Reviewer: agy-review\n" {
		t.Errorf("規則の値の行に印が付いた: %q", brief)
	}
}

// ADR-0070 受け入れ条件 2: Claude の担当の課題に、dispatcher が作った agy-review のレビュアーの課題があると、gate の照合はレビューに
// 数える。codex-review も数える。claude-review は数えない。照合は並びを読まない（引数に並びが無い）ので、並びに依らない。
func TestCheckReviewCountsOtherBrands(t *testing.T) {
	const head = "1111111111111111111111111111111111111111"
	for profile, counted := range map[string]bool{"agy-review": true, "codex-review": true, "claude-review": false} {
		l := At(t.TempDir())
		os.MkdirAll(l.Dir, 0o755)
		os.WriteFile(filepath.Join(l.Dir, "config.yaml"), []byte("version: 3\nchief_of_staff: t5\n"), 0o644)
		task := Issue{"id": "D-0001", "status": "doing", "profile": "claude"}
		tasks := []Issue{task, {"id": "D-0001-r1", "status": "review", "profile": profile, "parent": "D-0001", "updated": "2026-12-02T00:00:00Z"}}
		rows := []Row{{ID: "D-0001-r1", By: DispatcherBy, Change: map[string]any{"add": "x"}}}
		lib := l.Library("D-0001-r1")
		os.MkdirAll(lib, 0o755)
		if err := os.WriteFile(filepath.Join(lib, "findings.json"), []byte(`{"commit":"`+head+`","findings":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		r := l.CheckReview(rows, tasks, task, head, "major", nil, nil)
		if got := r.State == "current" && r.Issue == "D-0001-r1"; got != counted {
			t.Errorf("%s のレビュー: 数えたか = %v、want %v（%+v）", profile, got, counted, r)
		}
		// Codex の担当では、agy-review と claude-review を数え、codex-review を数えない
		task["profile"] = "codex"
		r = l.CheckReview(rows, tasks, task, head, "major", nil, nil)
		if got := r.State == "current"; got != (profile != "codex-review") {
			t.Errorf("Codex の担当の %s のレビュー: 数えたか = %v（%+v）", profile, got, r)
		}
	}
}
