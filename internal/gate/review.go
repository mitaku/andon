package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/ledger"
)

// ReviewRequired は独立レビューが要るか。gate の L3 と、レビューを受ける側（andon issue review-request・ready・
// dispatcher のレビュアーの起動）は、この1つの関数で決める（条件を食い違わせない）。
// 差分がレベル B・C なら、課題の review が off でも要る。review は issue.yaml の予約キー（Chief of Staff が書く）で、
// ここでは書き換えない。off の課題にレビューを足すのは差分から機械が決めたレベルだけ。
func ReviewRequired(tier, review string) bool {
	return tier == "B" || tier == "C" || review == "on"
}

// NeedsReview は課題にレビューが要るかを、gate と同じ条件表・同じ分類で決める。
// review が on なら PR を読まずに要る。off なら PR の差分のレベル（受け入れ条件の manual と risk.one_way で上げる分を含む。
// review: on で上げる分は含まない）で決め、決めたレベルと理由を返す。on・off のどちらでもなければ要らない（呼ぶ側が断る）。
// 差分は今の PR のもので、呼ぶ側が PR の head（head）を確かめてから呼ぶ（gate は回すときに自分で読み直す）。
// 積んだ課題（l の Chief of Staff と rows で信じられる stacked_on・stacked_base がある）の差分は、gate と同じ規則（stackedFrom。
// PR が前の課題の branch に向いている間だけ分かれ目から）で数える（ADR-0067 決めたこと 9）。l は review が off のときだけ読む。
func NeedsReview(l *ledger.Ledger, rows []ledger.Row, t ledger.Issue, review string, rep *contract.Report, head string) (bool, Classified, error) {
	repo := t.Str("repo")
	switch review {
	case "on":
		return true, Classified{}, nil
	case "off":
	default:
		return false, Classified{}, nil
	}
	if rep == nil {
		return false, Classified{}, errors.New("report.json が無い")
	}
	owner, name, number, ok := contract.ParsePR(rep.PR)
	if !ok {
		return false, Classified{}, errors.New("report.json に pr が無い・形が違う")
	}
	table, _, err := LoadTable(andonHome(), delegate.Workspace())
	if err != nil {
		return false, Classified{}, err
	}
	slug := owner + "/" + name
	// 積んだ課題だけ PR の向き先を読む（積んでいない課題は今までどおり gh を余分に呼ばない）
	from := ""
	if _, _, ok := ledger.Stacked(rows, t, l.ChiefOfStaff()); ok {
		out, err := gh("pr", "view", number, "--repo", slug, "--json", "baseRefName")
		if err != nil {
			return false, Classified{}, err
		}
		var v struct {
			BaseRefName string `json:"baseRefName"`
		}
		if err := json.Unmarshal(out, &v); err != nil || v.BaseRefName == "" {
			return false, Classified{}, fmt.Errorf("PR の向き先が読めない: %v", err)
		}
		from = stackedFrom(l, rows, t, v.BaseRefName)
	}
	files, diff, err := prChanges(from, t, slug, number, head)
	if err != nil {
		return false, Classified{}, err
	}
	return classifyNeed(table, repo, files, diff, rep, review)
}

// classifyNeed は差分を条件表で分け、報告で上げる分を足して、レビューが要るかを決める（NeedsReview と NeedsReviewLocal が共有する）。
func classifyNeed(table *Table, repo string, files []File, diff []byte, rep *contract.Report, review string) (bool, Classified, error) {
	// 知らない repo は空の表で分ける（gate はその repo を needs_human に倒すが、レビューが要るかは同じ条件で決める）
	cl, err := table.Classify(table.Repos[repo], files, string(diff), false)
	if err != nil {
		return false, Classified{}, err
	}
	if rep != nil {
		cl, _ = FromReport(cl, rep)
	}
	return ReviewRequired(cl.Tier, review), cl, nil
}

// NeedsReviewLocal は、PR を出す前に、gate がレビューを求めるかを手元の差分で見込む（review が off の課題の担当が、
// PR を出す前にレビューが要ると知れるように。PR を出してから review-request に断られて初めて知ることが繰り返していた）。
// 条件表・分類・報告で上げる分は NeedsReview と同じで、差分だけが PR でなく worktree の HEAD まで（commit 済みのもの）になる。
// 起点は、積んだ課題なら信じられる stacked_base、ほかは origin の既定の branch との merge-base。見込みなので、PR を出したあとは
// NeedsReview（review-request・gate）が PR の差分で決め直す。review が off でなければ見込まない（false・空）。
func NeedsReviewLocal(l *ledger.Ledger, rows []ledger.Row, t ledger.Issue, review string, rep *contract.Report, head string) (bool, Classified, error) {
	if review != "off" {
		return false, Classified{}, nil
	}
	dir := t.Path("worktree")
	if dir == "" {
		return false, Classified{}, errors.New("issue.yaml に worktree が無い")
	}
	table, _, err := LoadTable(andonHome(), delegate.Workspace())
	if err != nil {
		return false, Classified{}, err
	}
	base := ""
	if _, b, ok := ledger.Stacked(rows, t, l.ChiefOfStaff()); ok {
		base = b
	}
	files, diff, err := LocalDiff(dir, base, head)
	if err != nil {
		return false, Classified{}, err
	}
	return classifyNeed(table, t.Str("repo"), files, diff, rep, review)
}

// LocalLines は、手元の差分（commit 済みの head まで。起点は NeedsReviewLocal と同じ）の行数を、gate と同じ数え方（test_paths を
// 除く）で数え、条件表の size_review_lines と一緒に返す。andon issue report が、PR がまだ無い間に「変更の案内を書く見込み」と
// 反論の段が要ることを出すのと、andon issue review-request が1回目に反論の段を求めるかを決めるのに使う（ADR-0085 決めたこと 8、
// ADR-0088 決めたこと 3・4）。size_review_lines が条件表に無ければ 500。
func LocalLines(l *ledger.Ledger, rows []ledger.Row, t ledger.Issue, head string) (lines, limit int, err error) {
	dir := t.Path("worktree")
	if dir == "" {
		return 0, 0, errors.New("issue.yaml に worktree が無い")
	}
	table, _, err := LoadTable(andonHome(), delegate.Workspace())
	if err != nil {
		return 0, 0, err
	}
	base := ""
	if _, b, ok := ledger.Stacked(rows, t, l.ChiefOfStaff()); ok {
		base = b
	}
	files, _, err := LocalDiff(dir, base, head)
	if err != nil {
		return 0, 0, err
	}
	limit = 500
	if table.SizeReviewLines != nil {
		limit = *table.SizeReviewLines
	}
	lines, _ = table.Lines(table.Repos[t.Str("repo")], files)
	return lines, limit, nil
}

func TierLine(cl Classified) string {
	reasons := cl.TierReasons
	more := ""
	if len(reasons) > 3 {
		more = fmt.Sprintf("ほか %d 件", len(reasons)-3)
		reasons = reasons[:3]
	}
	if more != "" {
		reasons = append(append([]string{}, reasons...), more)
	}
	if len(reasons) == 0 {
		return "レベル " + cl.Tier
	}
	return fmt.Sprintf("レベル %s（%s）", cl.Tier, strings.Join(reasons, "・"))
}
