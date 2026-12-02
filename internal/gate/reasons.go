package gate

import (
	"fmt"
	"regexp"
	"strings"

	"andon/internal/contract"
)

// 記録の理由の文（Record.Reasons）と、PR のコメントと commit status に出す外向けの文の対を、この表に1か所で持つ。
// 記録の文を作る所（Decide と run）は表の値の Text で作り、外向けの文は表の値の正規表現で記録の文から読む。
// 正規表現は記録の文の書式（format）から作るので、記録の文を変えると読み方も一緒に変わる。
//
// 読むときは format だけを照らし、tail（後ろに続く文）は見ない（format の後ろが違う古い記録も読む）。tail が空なら
// 記録の文の全体を照らす。format と tail の %s・%d が可変の所で、format の可変の所が to に渡る m[1]・m[2]…になる。
type recordReason struct {
	format string
	tail   string
	rewrite
}

func newReason(format, tail string, to func(m []string) string) *recordReason {
	return withRe(&recordReason{format: format, tail: tail, rewrite: rewrite{to: to}}, "(.*)")
}

// withRe は format の %s を str の形で読み直す（%d は数として読む）。
func withRe(r *recordReason, str string) *recordReason {
	pat := strings.NewReplacer("%s", str, "%d", "([0-9]+)").Replace(regexp.QuoteMeta(r.format))
	if r.tail == "" {
		pat += "$"
	}
	r.re = regexp.MustCompile("^" + pat)
	return r
}

// Text は記録の文を作る。a は format と tail の可変の所に順に入る。
func (r *recordReason) Text(a ...any) string {
	return fmt.Sprintf(r.format+r.tail, a...)
}

// oldReason は今は作らない古い記録の文を読むだけの行（ADR-0040 決めたこと 7）。
func oldReason(re string, to func(m []string) string) *recordReason {
	return &recordReason{rewrite: rewrite{re: regexp.MustCompile(re), to: to}}
}

const restackTail = "既定ブランチへ rebase して checks を回し直す"

var (
	reasonNotReview  = newReason("kanban の課題が review でない（%s）", "", fixed("作業がまだ確認待ちになっていない"))
	reasonReportHead = newReason("report.json の commit が PR の head と違う", "（andon issue submit からやり直す）",
		fixed("作った側の報告が PR の最新の commit を指していない"))
	reasonPRNotOpen      = newReason("PR が open でない・draft", "", fixed("PR が開いていない、または draft"))
	reasonFilesUnread    = newReason("files の件数が changedFiles と合わない", "（一覧の上限・取得中の変更）", fixed("変更されたファイルの一覧を読み切れなかった"))
	reasonConflict       = newReason("conflict", "", fixed("既定ブランチと衝突している"))
	reasonBehind         = newReason("前の課題 %s の PR がまだ main に入っていない", "", fixed("この変更が載っている前の変更が、まだ既定ブランチに入っていない"))
	reasonRestack        = newReason("前の課題 %s が main に入った。", "andon issue restack で載せ替える", fixed("この変更が載っている前の変更が既定ブランチに入った。この変更を既定ブランチの先へ載せ替える"))
	reasonPrevGone       = newReason("前の課題 %s がマージされずに終わった", "", fixed("この変更が載っている前の変更が、マージされずに終わった"))
	reasonStackedBase    = newReason("積んだ PR の向き先が、前の課題 %s の branch でも既定ブランチでもない", "", fixed("PR の向き先が、この変更が載っている前の変更の branch でも既定ブランチでもない"))
	reasonStackedDraft   = newReason("積んだ PR が draft でない", "（前の課題 %s が main に入るまで draft で置く）", fixed("前の変更が既定ブランチに入るまで、この PR は draft で置く"))
	reasonBaseNotDefault = newReason("base が既定ブランチでない", "", fixed("PR の向き先が既定ブランチでない"))
	reasonAuthor         = newReason("作者がセルの gh アカウントでない", "", fixed("PR の作者が、andon gate を回しているアカウントでない"))
	reasonSettingsUnset  = newReason("issue.yaml の review・must_fix", "が無い・知らない値（Chief of Staff が kanban set する）",
		fixed("作業の設定（レビューの要否・直す指摘の重さ）を確かめられない"))
	reasonSettingsWriter = newReason("issue.yaml の review・must_fix", "を最後に書いたのが Chief of Staff（config.yaml の chief_of_staff）でない・記録と値が違う",
		fixed("作業の設定（レビューの要否・直す指摘の重さ）を確かめられない"))
	reasonRepoUnknown = newReason("条件表の repos にこの repo が無い", "（検査を回せない）", fixed("この repo の確かめ方が設定に無い（検査を回せない）"))
	reasonDelegation  = newReason("delegation: merge=%s < tier %s", "", fixed("自動でマージしてよい範囲を超える変更"))
	reasonStaleBase   = newReason("base が古い: PR の分かれ目より後に既定ブランチで検査の置き場が変わった（%s）。", restackTail, func(m []string) string {
		return "PR の元の既定ブランチが古く、その後に既定ブランチで検査が変わった（" + m[1] + "）。この PR の CI は今の検査を通っていないので、既定ブランチに rebase して CI を回し直す"
	})
	reasonOwnChecksBehind = newReason("base が古い: PR が検査の置き場を変えた（%s）のに、PR の分かれ目より後に既定ブランチが %d commit 進んだ。", restackTail, func(m []string) string {
		return "この PR は検査を変えた（" + m[1] + "）が、PR の元の既定ブランチより後に既定ブランチが " + m[2] + " commit 進んだ。この PR の CI はその変更を通っていないので、既定ブランチに rebase して CI を回し直す"
	})
	reasonStaleBaseUnread = newReason("base が古い: PR の分かれ目より後の既定ブランチの変更が多く", "、検査の置き場が変わったか読み切れない。"+restackTail,
		fixed("PR の元の既定ブランチが古く、その後の変更が多くて検査が変わったか確かめられない。既定ブランチに rebase して CI を回し直す"))
	reasonCheck         = newReason("check: %s", "", func(m []string) string { return "検査が落ちた: `" + m[1] + "`" })
	reasonChecksFailed  = newReason("GitHub の checks が落ちた: %s", "", func(m []string) string { return "CI が落ちた: " + m[1] })
	reasonChecksUnknown = newReason("GitHub の checks に通すか決められない状態がある: %s", "", func(m []string) string { return "CI に結果を判定できないものがある: " + m[1] })
	reasonReviewMissing = newReason("review missing: ", "%s", fixed("レビューがまだ無い"))
	reasonReviewStale   = newReason("review stale: ", "%s", fixed("レビューが最新の commit を見ていない"))
	reasonMustFixAgain  = newReason("Must fix 以上が %d 件、同じ head で2度目", "（担当は直さないと判断した）", func(m []string) string {
		return "直す重さの指摘が " + m[1] + " 件残っていて、作った側は直さないと判断した"
	})
	reasonMustFix     = newReason("Must fix 以上が %d 件", "", func(m []string) string { return "直す重さの指摘が " + m[1] + " 件残っている" })
	reasonWaivedHeavy = newReason("Must fix 以上を %d 件見送った", "（担当がレビュアーを覆した）", func(m []string) string {
		return "直す重さの指摘を " + m[1] + " 件見送った（レビューの判断を覆した）"
	})
	reasonAcceptanceFail = newReason("受け入れ条件の fail が %d 件", "", func(m []string) string { return "受け入れ条件のうち " + m[1] + " 件が通っていない" })
	// 記録の文は contract.CheckRuns が作る（書式は contract.RunName。後ろに無い・読めない・期待と違うの続きが付く）
	reasonRun = withRe(newReason(contract.RunName+" ", "%s", func(m []string) string {
		return "受け入れ条件 " + m[1] + " の証拠にした実行の記録が、無いか期待と合わない"
	}), "(.+)") // 受け入れ条件の番号が空の記録は読まない
	reasonScreen = newReason("screen_paths: %s に当たるが画面の証拠（添付）が無い", "", func(m []string) string {
		return "画面に触れる変更（" + m[1] + "）なのに、画面の写しの添付が無い"
	})
	reasonChecksPending = newReason("GitHub の checks がまだ走っている: %s", "", func(m []string) string { return "CI がまだ走っている: " + m[1] })
	reasonChecksOverdue = newReason("GitHub の checks が1つも無いまま %d 分過ぎた", "（条件表の github_checks: optional でない）", func(m []string) string { return "CI が 1 つも無いまま " + m[1] + " 分過ぎた" })
	reasonChecksNone    = newReason("GitHub の checks がまだ1つも無い", "", fixed("CI がまだ 1 つも無い"))
)

// reasonTable は記録の文を外向けの文に読む表。上から順に照らし、最初に当たった行で読む。
var reasonTable = []*recordReason{
	// 2026-11-20 までの記録の文（「台帳の…」）も同じに読む（ADR-0040 決めたこと 7）
	reasonNotReview,
	oldReason(`^台帳の課題が review でない（.*）$`, reasonNotReview.to), // 古い語を読む（ADR-0040 決めたこと 7）
	oldReason(`^PR の branch（(.*)）が issue\.yaml の branch と違う$`, func(m []string) string {
		return "PR の branch（" + m[1] + "）が、作業を始めたときの branch と違う"
	}),
	reasonReportHead, reasonPRNotOpen, reasonFilesUnread, reasonConflict,
	reasonBehind, reasonRestack, reasonPrevGone, reasonStackedBase, reasonStackedDraft,
	oldReason(`^fork の PR$`, fixed("fork からの PR")), // 2026-11 までの記録（今の gate は fork の PR に記録を書かない）
	reasonBaseNotDefault, reasonAuthor, reasonSettingsUnset, reasonSettingsWriter, reasonRepoUnknown, reasonDelegation,
	reasonStaleBase, reasonOwnChecksBehind, reasonStaleBaseUnread,
	reasonCheck, reasonChecksFailed, reasonChecksUnknown,
	reasonReviewMissing, reasonReviewStale, reasonMustFixAgain, reasonMustFix, reasonWaivedHeavy,
	reasonAcceptanceFail, reasonRun, reasonScreen,
	reasonChecksPending, reasonChecksOverdue, reasonChecksNone,
}

var reasonRewrites = func() []rewrite {
	out := make([]rewrite, len(reasonTable))
	for i, r := range reasonTable {
		out[i] = r.rewrite
	}
	return out
}()
