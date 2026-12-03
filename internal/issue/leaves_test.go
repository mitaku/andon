package issue

import (
	"regexp"
	"strings"
	"testing"
)

// TestReviewRequestUsageNamesReportLines は、review-request の usage が、command が報告に求める行（反論・検証の道・変種）を
// 名指し、usage に書いた行の形（N・V を数字にしたもの）を command が実際にその行と読むことを見る。usage だけを読んで書いた行が
// 断られることも、usage から行の説明が抜けることも、ここで落ちる。
func TestReviewRequestUsageNamesReportLines(t *testing.T) {
	quoted := regexp.MustCompile(`「([^」]*)」`)
	shape := func(head string) string {
		t.Helper()
		for _, m := range quoted.FindAllStringSubmatch(ReviewRequestUsage, -1) {
			if strings.HasPrefix(m[1], head) {
				return strings.NewReplacer(" N 件", " 1 件", " V 件", " 1 件", "<前の回の課題>", "A-0001").Replace(m[1])
			}
		}
		t.Fatalf("usage に「%s…」の行の形が無い:\n%s", head, ReviewRequestUsage)
		return ""
	}

	rebuttal := shape("反論:")
	if !hasRebuttal("## Report\n" + rebuttal + "\n") {
		t.Errorf("usage の反論の行の形 %q を command が反論の行と読まない", rebuttal)
	}
	// 当たる場合: 件数を数字にしない（usage の形のまま）行は読まない
	if hasRebuttal("## Report\n反論: …。疑い N 件 …\n") {
		t.Error("件数が数字でない反論の行を読んだ（この検査が何も見ていない）")
	}

	paths := strings.Replace(shape("検証の道:"), " 1 件", " 0 件", 1)
	if p := pathsProblem("## Report\n"+paths+"\n", map[string]bool{}); p != "" {
		t.Errorf("usage の検証の道の行の形 %q を command が検証の道の行と読まない: %s", paths, p)
	}

	variant := shape("変種:")
	if m := variantRe.FindStringSubmatch(variant); m == nil || m[1] != "1" || m[2] != "1" {
		t.Errorf("usage の変種の行の形 %q を command が変種の行と読まない（%q）", variant, m)
	}
}
