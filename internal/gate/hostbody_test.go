package gate

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// ADR-0048 決めたこと 9: セルの入口の本体は package/host/bootstrap に置き、その変更は既定の条件表でレベル C（オーナーがマージ）になる。
// 薄い入口 init/bin/bootstrap はレベル B のまま。本体の置き場と、本物の条件表で 2 つのパスを分けたときのレベルを見る。
func TestHostBodyTierC(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	if fi, err := os.Stat(filepath.Join(root, "package", "host", "bootstrap")); err != nil || fi.IsDir() {
		t.Errorf("本体 package/host/bootstrap が無い（ADR-0048 決めたこと 9）: %v", err)
	}
	tb := pkgTable(t)
	if got := hostBodyTierProblems(tb); len(got) > 0 {
		t.Errorf("本体と薄い入口のレベルが ADR-0048 決めたこと 9 と違う: %v", got)
	}

	// 検査が当たる場合があること: 条件表から package/host/** を外した写しと、入口を C に上げた写しは落ちる
	drop := *tb
	drop.TierCPaths = slices.DeleteFunc(slices.Clone(tb.TierCPaths), func(g string) bool { return g == "package/host/**" })
	if len(drop.TierCPaths) == len(tb.TierCPaths) {
		t.Fatal("条件表に package/host/** が無い（自己確認が何も外していない）")
	}
	if got := strings.Join(hostBodyTierProblems(&drop), "\n"); !strings.Contains(got, "package/host/bootstrap") {
		t.Errorf("package/host/** を外した条件表を通した: %q", got)
	}
	raise := *tb
	raise.TierCPaths = append(slices.Clone(tb.TierCPaths), "init/**")
	if got := strings.Join(hostBodyTierProblems(&raise), "\n"); !strings.Contains(got, "init/bin/bootstrap") {
		t.Errorf("薄い入口を C にした条件表を通した: %q", got)
	}
}

// hostBodyTierProblems は、本体の変更がレベル C でない・薄い入口の変更がレベル B でない理由を返す。
func hostBodyTierProblems(tb *Table) []string {
	var out []string
	for path, want := range map[string]string{"package/host/bootstrap": "C", "init/bin/bootstrap": "B"} {
		got, err := tb.Classify(RepoTable{}, []File{{Path: path, Additions: 1}}, "", false)
		if err != nil {
			out = append(out, path+": "+err.Error())
			continue
		}
		if got.Tier != want {
			out = append(out, path+" の変更がレベル "+got.Tier+"（"+want+" のはず）: "+strings.Join(got.TierReasons, "・"))
		}
	}
	slices.Sort(out)
	return out
}
