package gate

import (
	"fmt"
	"regexp"
	"strings"
)

// PR のコメントと commit status の説明文は、PR を読む外の人に向けた文（ADR-0026 決めたこと 9）。
// gate の記録（gate/<head>.json の reasons・tier_reasons）は kanban の読み手の文で、変えない。
// ここでは記録から外向けの文を作るだけで、記録の文を外へそのまま写さない。
// 頭の「andon gate: 」は動かさない（dispatcher がこの頭で gate のコメントを見分け、オーナーの手直しから除く）。

const CommentPrefix = "andon gate: "

func headline(decision string) string {
	switch decision {
	case "approve":
		return "確かめが通った変更です"
	case "fix":
		return "作った側が直してから出し直す変更です"
	case "needs_human":
		return "メンテナーの判断が要る変更です"
	case "behind":
		return "前の変更のマージを待っている変更です"
	}
	return "判定できなかった変更です"
}

func tierText(tier string) string {
	switch tier {
	case "A":
		return "自動の確かめだけで足りる変更"
	case "B":
		return "レビューが要る変更"
	case "C":
		return "メンテナーが見る変更"
	}
	return "区分の分からない変更"
}

// StatusDescription は commit status（andon/gate）の説明文。見出しに最初の理由を括弧で足す（ADR-0054 決めたこと 5。mark.go の describe）。
func StatusDescription(rec *Record) string {
	return describe(rec.Decision, rec.Reasons)
}

func CommentBody(rec *Record) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s**%s**（commit %s）\n\n", CommentPrefix, headline(rec.Decision), rec.Head)
	for i, r := range rec.Reasons {
		// 前の PR 待ちの 2 行目からは、積んでいる間は判定に使わず写したオーナーへ回す理由（ADR-0067 決めたこと 8）
		if rec.Decision == "behind" && i > 0 {
			fmt.Fprintf(&b, "- 前の変更が入ったあとに見ること: %s\n", outsideReason(r))
			continue
		}
		fmt.Fprintf(&b, "- 理由: %s\n", outsideReason(r))
	}
	tr := make([]string, len(rec.TierReasons))
	for i, r := range rec.TierReasons {
		tr[i] = outsideTierReason(r)
	}
	if len(tr) > 0 {
		fmt.Fprintf(&b, "- 変更の区分: %s（%s）。%d 行\n", tierText(rec.Tier), strings.Join(tr, "、"), rec.ChangedLines)
	} else {
		fmt.Fprintf(&b, "- 変更の区分: %s。%d 行\n", tierText(rec.Tier), rec.ChangedLines)
	}
	for _, c := range rec.Checks {
		fmt.Fprintf(&b, "- 検査 `%s`: %s\n", c.Cmd, map[bool]string{true: "通った", false: "落ちた"}[c.OK])
	}
	fmt.Fprintf(&b, "- CI: %s（%s 時点）\n", checksText(rec.GitHubChecks), rec.At)
	fmt.Fprintf(&b, "- レビュー: %s\n", reviewText(rec))
	if rec.Delegation.OK {
		b.WriteString("- 自動でマージしてよい範囲: 中\n")
	} else {
		b.WriteString("- 自動でマージしてよい範囲: 外（メンテナーがマージする）\n")
	}
	return b.String()
}

func checksText(g GitHubChecks) string {
	names := ""
	if len(g.Names) > 0 {
		names = "。" + strings.Join(g.Names, ", ")
	}
	switch g.State {
	case "success":
		return "通った" + names
	case "failure":
		return "落ちた" + names
	case "pending":
		return "実行中" + names
	case "none":
		return "無い"
	}
	return "結果を判定できないものがある" + names
}

func reviewText(rec *Record) string {
	r := rec.Review
	switch r.State {
	case "off":
		return "要らない"
	case "missing":
		return "まだ無い"
	case "stale":
		return "最新の commit を見ていない"
	}
	return fmt.Sprintf("済み（直す重さの指摘が残り %d 件・見送り %d 件）", r.MustFixOpen, r.Waived)
}

type rewrite struct {
	re *regexp.Regexp
	to func(m []string) string
}

func fixed(s string) func([]string) string { return func([]string) string { return s } }

var tierReasonRewrites = []rewrite{
	{regexp.MustCompile(`^path (.*)（tier_overrides）$`), func(m []string) string { return "この repo で個別に決めたファイル " + m[1] }},
	{regexp.MustCompile(`^path (.*)$`), func(m []string) string { return "メンテナーが見ると決めたファイル " + m[1] }},
	{regexp.MustCompile(`^実行面 (.*)$`), func(m []string) string { return "動きに関わるファイル " + m[1] }},
	{regexp.MustCompile(`^段 A 許可リスト外 (.*)$`), func(m []string) string { return "自動の確かめだけで足りるファイルの外 " + m[1] }},
	{regexp.MustCompile(`^追加行 (.*)` + regexp.QuoteMeta(NotGrown) + `$`), func(m []string) string {
		return "メンテナーが見ると決めた形の語がある行を書き換えた（`" + m[1] + "`。その語は増えていない）"
	}},
	{regexp.MustCompile(`^追加行 (.*)$`), func(m []string) string {
		return "メンテナーが見ると決めた形の行を足した（`" + m[1] + "`）"
	}},
	{regexp.MustCompile(`^([0-9]+) 行（size_(?:human|review)_lines ([0-9]+) 超）$`), func(m []string) string {
		return m[1] + " 行（" + m[2] + " 行を超える）"
	}},
	{regexp.MustCompile(`^review: on$`), fixed("レビューを入れると決めた作業")},
	{regexp.MustCompile(`^受け入れ条件の manual が ([0-9]+) 件`), func(m []string) string { return "メンテナーが確かめる受け入れ条件が " + m[1] + " 件" }},
	{regexp.MustCompile(`^` + regexp.QuoteMeta(OneWayReason) + `$`), fixed("戻せない変更だと作った側が申告した")},
}

// otherReason は表に無い記録の文の代わり（記録の文は内輪の語を含みうるので、外へそのまま出さない）。
const otherReason = "そのほかの理由"

func outsideReason(r string) string     { return apply(reasonRewrites, r) }
func outsideTierReason(r string) string { return apply(tierReasonRewrites, r) }

func apply(table []rewrite, r string) string {
	for _, w := range table {
		if m := w.re.FindStringSubmatch(r); m != nil {
			return w.to(m)
		}
	}
	return otherReason
}
