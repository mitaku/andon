package contract

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// buildFailedRe は、go test がビルドかセットアップに失敗して落ちたときの行（「FAIL	<package> [build failed]」か「[setup failed]」）。
var buildFailedRe = regexp.MustCompile(`(?m)^FAIL\t\S+ \[(?:build|setup) failed\]`)

// BuildFailed は、出力に go test のビルドかセットアップの失敗の行があるか（contract.md §24）。
// fail を期待する記録がこの行を持てば、狙った検査でなくビルドで落ちたので、期待どおりと数えない。
// 1 回に複数のパッケージを走らせ、1 つがビルドで、別の 1 つが狙った検査で落ちた出力も、期待どおりと数えない
// （どのパッケージが狙いかは出力から分からないので、狙いのパッケージだけを走らせて撮り直す）。Go 以外の道具のビルドの失敗は見分けない。
func BuildFailed(out []byte) bool { return buildFailedRe.Match(out) }

// StaleRun は、報告の受け入れ条件の行が指す記録のうち、head と違う commit で撮ったもの（gate の記録の acceptance.stale_runs）。
type StaleRun struct {
	ID     string `json:"id"`     // 受け入れ条件の行の id
	Run    int    `json:"run"`    // 記録の番号
	Commit string `json:"commit"` // 記録の commit
}

// CheckRuns は、report.json の acceptance[] の行のうち記録（library/runs/<n>.json）を指すものを確かめる
// （contract.md §24。ADR-0035 決めたこと 2・11）。library は課題の library/。
// 断る理由（problems）は4通り: 記録が無い・読めない（出力のファイルが無いのも含む）／終了コードが記録の期待と違う／
// fail を期待する記録が go test のビルドかセットアップの失敗で落ちた（BuildFailed）／
// pass を期待する記録が commit していない変更のある木で撮られている。fail を期待する記録は変更があってよい（決めたこと 8）。
// head が空でなければ、記録の commit が head と違う行を stale に返す（断る理由にはしない。gate が記録に出す）。
// 記録を指さない行（CI の検査の名前・添付の URL・manual）は見ない。
// RunName は CheckRuns の断る理由の頭の書式（受け入れ条件の番号と記録の番号）。gate が記録の理由を外向けの文に読むときにも使う。
const RunName = "受け入れ条件 %s の記録 runs/%d.json"

func CheckRuns(library string, acceptance []Acceptance, head string) (problems []string, stale []StaleRun) {
	for _, a := range acceptance {
		if a.Run == nil {
			continue
		}
		n := *a.Run
		name := fmt.Sprintf(RunName, a.ID, n)
		r, err := ReadRun(filepath.Join(library, "runs", strconv.Itoa(n)+".json"))
		switch {
		case errors.Is(err, os.ErrNotExist):
			problems = append(problems, name+" が無い")
			continue
		case err != nil:
			problems = append(problems, fmt.Sprintf("%s が読めない: %v", name, err))
			continue
		case r.ID != n:
			problems = append(problems, fmt.Sprintf("%s が読めない: id が %d", name, r.ID))
			continue
		}
		out, err := os.ReadFile(filepath.Join(library, r.Output))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s の出力 %s が無い", name, r.Output))
		}
		switch {
		case !r.Met():
			problems = append(problems, fmt.Sprintf("%s の終了コード %d が期待（%s）と違う", name, r.ExitCode, r.Expect))
		case r.Expect == "fail" && BuildFailed(out):
			problems = append(problems, name+" は go test のビルドかセットアップの失敗で落ちた（狙った検査で落ちていない。直して撮り直す）")
		}
		if r.Expect == "pass" && r.Dirty != nil && *r.Dirty {
			problems = append(problems, name+" は commit していない変更のある木で撮った（pass を期待する記録は commit してから撮り直す）")
		}
		if head != "" && r.Commit != "" && r.Commit != head {
			stale = append(stale, StaleRun{ID: a.ID, Run: n, Commit: r.Commit})
		}
	}
	return problems, stale
}
