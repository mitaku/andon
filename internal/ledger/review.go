package ledger

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"andon/internal/contract"
)

// Review は独立レビューの照合の結果（gate の記録の review と同じ形。contract.md §7）。
type Review struct {
	State       string `json:"state"`
	Issue       string `json:"issue,omitempty"`
	Commit      string `json:"commit,omitempty"`
	MustFixOpen int    `json:"must_fix_open"`
	Waived      int    `json:"waived"`
	WaivedHeavy int    `json:"-"` // must_fix 以上なのに waived にある指摘（担当がレビュアーを覆した。オーナーが判断する）
	Reason      string `json:"-"` // missing・stale の理由（人が読む1行）
}

// CheckReview は、課題 t の最新のレビュアーの findings.json が head を指すかを確かめ、
// must_fix 以上で waived に無い指摘を数える。must_fix が空なら数えない（読み手が安全側に倒す）。
// findings.json の commit が head と違っても、PR の差分が同じ（SamePatch。rebase で head が変わっても、PR が足した行と消した行が同じ）なら
// そのレビューを head に引き継いで current にする（decisions/2026-11-20-review-carry-same-patch.md・2026-11-21-review-carry-ignores-context-lines.md）。差分の起点が同じなら tree も同じときだけ引き継ぐ（2026-12-16-review-carry-same-base-compares-tree.md）。Commit は見た commit のまま。
// 数えない指摘が2つある（decisions/2026-11-09-review-preexisting.md・2026-11-09-review-later-rounds.md）:
//   - preexisting: true の指摘。ただし added（PR の差分で足した行。file → 行）に当たる場所なら数える
//     （課題で足した行が課題の前からあったはずはない。申告で gate を緩めない）。added が nil なら場所を確かめない（担当の command の下見）。
//   - 2回目以降（前の回のレビューがある）の critical でない指摘で、前の回の findings.json に同じ file の指摘が無いもの（新しい指摘）。
func (l *Ledger) CheckReview(rows []Row, tasks []Issue, t Issue, head, mustFix string, waived []contract.Waived, added map[string]map[int]bool) Review {
	r := Review{State: "missing", Waived: len(waived)}
	picked, others := l.reviewers(rows, tasks, t)
	if len(picked) == 0 {
		r.Reason = "レビューが無い（Chief of Staff にレビューを頼む）"
		if len(others) > 0 {
			r.Reason = fmt.Sprintf("子課題 %s はレビューに数えない（作成が Chief of Staff・dispatcher でない、または profile が実装と別ブランドの *-review でない）。Chief of Staff に頼み直す", strings.Join(others, ","))
		}
		return r
	}
	reviewer := picked[len(picked)-1]
	f, err := contract.ReadFindings(filepath.Join(l.Library(reviewer), "findings.json"))
	if err != nil {
		r.Reason = fmt.Sprintf("レビュー %s の library/findings.json が無い・形が違う（%v）", reviewer, err)
		return r
	}
	r.Issue, r.Commit = reviewer, f.Commit
	// 差分の起点: レビューが見た差分はレビュアーの課題に控えた review_base（dispatcher が書いた値だけ）から、今の head の差分は
	// 積んでいる間（信じられる stacked_base が在る間）は分かれ目から。どちらも無ければ既定の branch との merge-base から（ADR-0067 決めたこと 9）
	_, headBase, _ := Stacked(rows, t, l.ChiefOfStaff())
	if f.Commit != head && !SamePatchFrom(t.Path("worktree"), f.Commit, ReviewBase(rows, issueByID(tasks, reviewer)), head, headBase) {
		r.State = "stale"
		r.Reason = fmt.Sprintf("レビュー %s は commit %s を見た（head は %s）。頼み直す", reviewer, short(f.Commit), short(head))
		return r
	}
	r.State = "current"
	limit := SeverityRank(mustFix)
	if limit < 0 {
		return r
	}
	prev := l.previousFiles(picked[:len(picked)-1], f.Commit)
	for _, x := range f.Findings {
		if SeverityRank(x.Severity) > limit {
			continue
		}
		if x.Preexisting && (added == nil || x.Line == nil || !added[x.File][*x.Line]) {
			continue
		}
		if prev != nil && x.Severity != "critical" && !prev[x.File] {
			continue
		}
		if isWaived(x, waived) {
			r.WaivedHeavy++
		} else {
			r.MustFixOpen++
		}
	}
	return r
}

func (l *Ledger) previousFiles(earlier []string, commit string) map[string]bool {
	for i := len(earlier) - 1; i >= 0; i-- {
		f, err := contract.ReadFindings(filepath.Join(l.Library(earlier[i]), "findings.json"))
		if err != nil || f.Commit == commit {
			continue
		}
		files := map[string]bool{}
		for _, x := range f.Findings {
			files[x.File] = true
		}
		return files
	}
	return nil
}

// SamePatch は、課題の worktree dir の git で、commit a と b の PR の差分が同じか。
// PR の差分は、その commit と origin/HEAD（既定の branch）の merge-base から commit までの diff とする。
// 比べるのは、ファイルごとの見出しと、消した行の並びと、足した行の並びで、空白も含めて比べる（prDiff）。
// 足した行と消した行には、git が hunk の見出しに出す囲みの行（関数の宣言の行など）を添えて比べる。
// 前後のコンテキストの行・hunk の行番号・index の行は比べない。コンテキストの行は main の側の文で、main が近くの行を変えた
// rebase や、衝突を解いた rebase でも、PR が足した行と消した行が同じ囲みの中で同じなら同じ差分とみなす。
// 足した行を別の関数へ移したときは囲みの行が変わるので同じと言わない（decisions/2026-11-21-review-carry-ignores-context-lines.md）。
// git patch-id は空白の違いを無視するので使わない（文字列の中の空白だけが変わった差分を同じと見て、見ていない変更のレビューを引き継ぐ）。
// worktree が無い・commit が無い・origin/HEAD が引けない・差分が空のときは同じと言わない（引き継がずに頼み直す側に倒す）。
func SamePatch(dir, a, b string) bool {
	return SamePatchFrom(dir, a, "", b, "")
}

// SamePatchFrom は SamePatch と同じ比べを、それぞれの差分の起点を名指して行う（ADR-0067 決めたこと 9）。起点 aBase・bBase が空なら
// 既定の branch との merge-base から数え、空でなければその commit から数える（積んだ課題の分かれ目と、レビュアーの課題に控えた
// review_base）。名指した起点が commit の祖先でなければ同じと言わない（キーと commit が食い違う。頼み直す側に倒す）。
// 2 つの起点が同じ commit なら、差分の比べに加えて commit の tree も比べ、tree が違えば同じと言わない。起点が同じなら main の側の行は
// 変わらないので、足した行の位置（囲みより細かい置き場）まで比べても、近くの行を変えた main で頼み直すことは無い
// （decisions/2026-12-16-review-carry-same-base-compares-tree.md）。起点が違うとき（rebase）は今までどおり差分だけを比べる。
func SamePatchFrom(dir, a, aBase, b, bBase string) bool {
	if dir == "" || a == "" || b == "" {
		return false
	}
	ba, ok := prBase(dir, a, aBase)
	if !ok {
		return false
	}
	bb, ok := prBase(dir, b, bBase)
	if !ok {
		return false
	}
	pa, ok := prDiff(dir, a, ba)
	if !ok {
		return false
	}
	pb, ok := prDiff(dir, b, bb)
	if !ok || !bytes.Equal(pa, pb) {
		return false
	}
	if ba != bb {
		return true
	}
	ta, ok := revGit(dir, "rev-parse", "--verify", "--quiet", a+"^{tree}")
	if !ok {
		return false
	}
	tb, ok := revGit(dir, "rev-parse", "--verify", "--quiet", b+"^{tree}")
	return ok && ta != "" && ta == tb
}

func revGit(dir string, args ...string) (string, bool) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err == nil
}

// prBase は commit の PR の差分の起点を、commit の id（40 桁）にして返す。from が空なら既定の branch との merge-base、
// 空でなければ from（commit の祖先のときだけ）。
func prBase(dir, commit, from string) (string, bool) {
	if from == "" {
		base, ok := revGit(dir, "merge-base", commit+"^{commit}", "refs/remotes/origin/HEAD")
		return base, ok && base != ""
	}
	if _, ok := revGit(dir, "merge-base", "--is-ancestor", from+"^{commit}", commit+"^{commit}"); !ok {
		return "", false
	}
	base, ok := revGit(dir, "rev-parse", "--verify", "--quiet", from+"^{commit}")
	return base, ok && base != ""
}

func issueByID(tasks []Issue, id string) Issue {
	for _, c := range tasks {
		if CanonID(c.Str("id")) == CanonID(id) {
			return c
		}
	}
	return Issue{"id": id}
}

var hunkRe = regexp.MustCompile(`^@@ -[0-9]+(?:,[0-9]+)? \+[0-9]+(?:,[0-9]+)? @@ ?(.*)$`)

// prDiff は commit の PR の差分を、比べる形に直したもの。差分はコンテキストを 0 行で取り（-U0。hunk を繋げる設定も 0 に
// 固定する）、ファイルごとに、見出し（index の行を除く）・消した行の並び・足した行の並びに分ける。消した行と足した行は、
// それぞれ hunk の見出しの囲みの行を添える。「\ No newline at end of file」の行は直前の行に付ける。消した行と足した行を
// 分けて並べるので、main が PR の変えた行の間に行を足して hunk が割れても同じになる。差分はバイナリの中身も含める
// （--binary。含めないと中身の違うバイナリが同じに見える）。rename は git の設定に依らず見ない（--no-renames）。
// base は prBase が返した起点の commit。
func prDiff(dir, commit, base string) ([]byte, bool) {
	diff, err := exec.Command("git", "-C", dir, "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--binary", "--full-index",
		"-U0", "--inter-hunk-context=0", base, commit).Output()
	if err != nil || len(bytes.TrimSpace(diff)) == 0 {
		return nil, false
	}
	var out, head, removed, added bytes.Buffer
	flush := func() {
		out.Write(head.Bytes())
		out.WriteString("\x00removed\n")
		out.Write(removed.Bytes())
		out.WriteString("\x00added\n")
		out.Write(added.Bytes())
		head.Reset()
		removed.Reset()
		added.Reset()
	}
	inHunk, started := false, false
	var scope []byte
	var last *bytes.Buffer
	for _, ln := range bytes.SplitAfter(diff, []byte("\n")) {
		if len(ln) == 0 {
			continue
		}
		switch {
		case bytes.HasPrefix(ln, []byte("diff --git ")):
			if started {
				flush()
			}
			started, inHunk, last = true, false, nil
			head.Write(ln)
		case !inHunk && bytes.HasPrefix(ln, []byte("index ")):
		case hunkRe.Match(bytes.TrimSuffix(ln, []byte("\n"))):
			inHunk, last = true, nil
			scope = hunkRe.FindSubmatch(bytes.TrimSuffix(ln, []byte("\n")))[1]
		case inHunk && (ln[0] == '-' || ln[0] == '+'):
			last = &added
			if ln[0] == '-' {
				last = &removed
			}
			fmt.Fprintf(last, "%q ", scope)
			last.Write(ln)
		case inHunk && ln[0] == '\\' && last != nil:
			last.Write(ln)
		default:
			head.Write(ln)
		}
	}
	flush()
	return out.Bytes(), true
}

func isWaived(x contract.Finding, waived []contract.Waived) bool {
	for _, w := range waived {
		if w.Severity == x.Severity && w.File == x.File && w.Line != nil && x.Line != nil && *w.Line == *x.Line {
			return true
		}
	}
	return false
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// RebasedMark は、レビュアーの依頼書の「再レビュー:」の段で、前の回の commit が今の commit の祖先でない（rebase をまたいだ）と言う句。
// dispatcher の reReviewRange が書き、andon retro collect がレビューの回の理由（BriefReReview）に読む。
const RebasedMark = "これは今の commit の祖先でない（rebase をまたいだ）"

var reReviewRe = regexp.MustCompile(`再レビュー: 前の回の commit ([0-9a-f]{40})。`)

// BriefReReview は、レビュアーの依頼書 brief が再レビューなら前の回の commit を、そうでなければ空を返す。rebased は、
// 前の回の commit が今の commit の祖先でない（rebase をまたいだ）と依頼書に書いてあるか。
func BriefReReview(brief string) (prev string, rebased bool) {
	m := reReviewRe.FindStringSubmatch(brief)
	if m == nil {
		return "", false
	}
	return m[1], strings.Contains(brief, RebasedMark)
}

// BriefReviews は、レビュアーの依頼書 brief（dispatcher の reviewerBrief が書く）が commit を見るよう頼んでいるか。
// 依頼書は「commit <sha>。」の形で commit を書く。dispatcher の Adopt と andon issue review-request が同じ読み方をする。
func BriefReviews(brief, commit string) bool {
	return commit != "" && strings.Contains(brief, "commit "+commit+"。")
}
