package issue

import (
	"regexp"
	"strings"
	"testing"
)

// usageQuoted は usage の中の「…」で包んだ行の形。
var usageQuoted = regexp.MustCompile(`「([^」]*)」`)

// reviewRequestUsageProblems は、review-request の usage が command の判定と食い違う所を返す（空なら合っている）。usage が名指す
// 報告の行（反論）の形を、N を数字にして、command の読み手（hasRebuttal）に通す。行がいつ求められるか（1回目）も照らす。
func reviewRequestUsageProblems(usage string) []string {
	var out []string
	line := func(head string) (string, string) {
		for _, l := range strings.Split(usage, "\n") {
			for _, m := range usageQuoted.FindAllStringSubmatch(l, -1) {
				if strings.HasPrefix(m[1], head) {
					return l, m[1]
				}
			}
		}
		out = append(out, "usage に「"+head+"…」の行の形が無い")
		return "", ""
	}

	if l, shape := line("反論:"); l != "" {
		if !strings.HasPrefix(l, "1回目は、") {
			out = append(out, "反論の行を1回目に求めると言わない: "+l)
		}
		if md := "## Report\n" + strings.Replace(shape, " N 件", " 1 件", 1) + "\n"; !hasRebuttal(md) {
			out = append(out, "usage の反論の行の形を command が反論の行と読まない: "+shape)
		}
	}
	return out
}

// TestReviewRequestUsageNamesReportLines は、review-request の usage が、command が報告に求める行（反論）と
// それを求める時を、command の判定のとおりに言うことを見る。usage だけを読んで書いた行が断られることも、usage から行の説明が
// 抜けることも、ここで落ちる。
func TestReviewRequestUsageNamesReportLines(t *testing.T) {
	if p := reviewRequestUsageProblems(ReviewRequestUsage); len(p) > 0 {
		t.Errorf("review-request の usage が command の判定と食い違う:\n%s", strings.Join(p, "\n"))
	}
}

// TestReviewRequestUsageProblemsCatch は、reviewRequestUsageProblems が、崩した usage を見逃さないことを見る（検査の自己確認）。
func TestReviewRequestUsageProblemsCatch(t *testing.T) {
	for _, c := range []struct{ name, from, to string }{
		{"反論の行が無い", "反論の段の行（「反論: …。疑い N 件 …」。件数は数字）", "反論の段の行"},
		{"反論の行の件数が無い", "疑い N 件 …", "疑い …"},
		{"反論の行を1回目と言わない", "1回目は、報告の", "報告の"},
	} {
		if !strings.Contains(ReviewRequestUsage, c.from) {
			t.Fatalf("%s: usage に崩す元の %q が無い（崩し方を usage に合わせて直す）", c.name, c.from)
		}
		broken := strings.Replace(ReviewRequestUsage, c.from, c.to, 1)
		if p := reviewRequestUsageProblems(broken); len(p) == 0 {
			t.Errorf("%s: 崩した usage を見逃した:\n%s", c.name, broken)
		}
	}
}
