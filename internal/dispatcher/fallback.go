package dispatcher

import (
	"fmt"

	"andon/internal/delegate"
	"andon/internal/launch"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

// レビュアーが使用量の上限で止まったときのフォールバック（dispatcher.md §2.8。decisions/2026-11-09-reviewer-allowance-fallback.md・
// ADR-0070 決めたこと 8）。

// Fallback は、担当のプロファイル impl の課題のレビュアー stopped が使用量の上限で止まったときの付け替え先。候補の順（並び reviewers と
// 担当のブランドで決まる。ledger.ReviewerCandidates）のうち stopped を除いた先頭で、無ければ false（Chief of Staff に知らせる）。
// stopped がレビュアーのプロファイルでなければ付け替えない。付け替えは 1 回だけで、もう付け替えたかは呼び手（fallback）が
// レビュアーの課題のキー fallback で見る。
func Fallback(impl, stopped string, reviewers []string) (string, bool) {
	if !ledger.IsReviewerProfile(stopped) {
		return "", false
	}
	return ledger.FallbackReviewer(impl, stopped, reviewers)
}

func (p *project) fallback(t ledger.Issue, agent string) bool {
	rev, from := t.Str("id"), t.Str("profile")
	var parent ledger.Issue
	for _, c := range p.tasks {
		if c.Str("id") == t.Str("parent") {
			parent = c
		}
	}
	if parent == nil {
		p.logf("%s のレビュアー %s が使用量の上限で止まった。元の課題 %s が kanban に無いので起動し直さない", rev, agent, t.Str("parent"))
		return false
	}
	// もう付け替えたかは、付け替えたときに profile と同じ 1 回の書き込みで書いたキー fallback が在るかで見る。並び・reviewer・
	// 担当の profile は途中で書き換えられるので、そこから導かない（並びの順を入れ替えた・reviewer を書き直した、で誤る）
	if t.Str("fallback") != "" {
		p.logf("%s のレビュアー %s（%s）が使用量の上限で止まった。もう付け替えた（%s）ので起動し直さない（知らせる）", rev, agent, from, t.Str("fallback"))
		return false
	}
	to, ok := Fallback(parent.Str("profile"), from, p.reviewers())
	if !ok {
		p.logf("%s のレビュアー %s（%s）が使用量の上限で止まった。担当（%s）と別ブランドのプロファイルが候補に残らないので起動し直さない（知らせる）", rev, agent, from, orNone(parent.Str("profile")))
		return false
	}
	for _, args := range [][]string{{"kill", agent}, {"rm", agent}} {
		if _, _, err := run("", nil, "hc", args...); err != nil {
			p.logf("%s のレビュアー %s を片付けられない（起動し直さない）: %v", rev, agent, err)
			return false
		}
	}
	why := fmt.Sprintf("%s → %s（使用量の上限で止まった。端末 %s）", from, to, agent)
	if _, err := p.l.Run("", "set", rev, "profile="+to, "fallback="+why); err != nil {
		p.logf("%s の profile を替えられない（端末 %s は片付けた。次の見回りで finished として知らせる）: %v", rev, agent, err)
		return false
	}
	started, session, err := p.runReviewer(parent, rev, t.Str("title"), to, launch.LaunchFallback, t.Str("worktree"))
	if err != nil {
		p.logf("%s のレビュアーを %s で起動できない（次の見回りで finished として知らせる）: %v", rev, to, err)
		return false
	}
	// session は新しい端末のもの（Codex 系は空にして消す。resume が記録から引く）
	if _, err := p.l.Run("", "set", rev, "agent="+started.Address, "session="+session); err != nil {
		for _, args := range [][]string{{"kill", started.Address}, {"rm", started.Address}} {
			if _, _, kerr := run("", nil, "hc", args...); kerr != nil {
				p.logf("%s の起動し直した端末 %s を片付けられない: %v", rev, started.Address, kerr)
			}
		}
		p.logf("%s の agent を %s にできない（起動した端末を片付けた。次の見回りで finished として知らせる）: %v", rev, started.Address, err)
		return false
	}
	if !started.First.Delivered() {
		if err := spawn.MarkUnsent(started.Address); err != nil {
			p.logf("%s（%s）に最初のメッセージが届いていない。ラベルを付けられない: %v", rev, started.Address, err)
		}
	}
	p.logf("%s のレビュアーを %s で起動し直した: %s", rev, started.Address, why)
	return true
}

// settings は課題 t の予約キー。reviewer が無い課題（review が off で差分がレベル B・C）だけ、プロジェクトの並びを読んで
// 規則の値にする（ADR-0070 決めたこと 7。andon issue review-request も同じ）。
func (p *project) settings(t ledger.Issue) ledger.Settings {
	if ledger.IsReviewerProfile(t.Str("reviewer")) {
		return ledger.SettingsOf(t)
	}
	return ledger.SettingsFor(t, p.reviewers())
}

// reviewers はプロジェクトのレビュアーの並び（delegate.Reviewers。ADR-0070 決めたこと 6）。巡ごとに 1 回だけ読む。
// 読めなければ既定の並びで、理由をログに 1 行出す。
func (p *project) reviewers() []string {
	if p.revs == nil {
		rs, err := delegate.Reviewers(p.c.WS, p.l.Slug)
		if err != nil {
			p.logf("%v", err)
		}
		p.revs = rs
	}
	return p.revs
}
