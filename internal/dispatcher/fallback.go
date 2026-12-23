package dispatcher

import (
	"errors"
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
	// 前の端末は、印を控えてから止め、消さずに残す（andon issue resume と同じ。hc の名前は live の端末の中で 1 つなので、止めれば同じ名前で
	// 起動できる）。finish が終わった端末として引き、控えた印で、その端末が残したプロセスを止める。印を控えられなくても付け替えは続ける:
	// 続けなければレビューが止まり、残るのは端末が切り離したプロセスだけで、課題のフォルダか worktree で動くものは finish が名前を出す
	if err := keepScope(agent); err != nil {
		p.logf("%s の前の端末 %s の印（HC_SCOPE）を控えられない（付け替えは続ける。%s が残したプロセスは finish で止めない）: %v", rev, agent, agent, err)
	}
	if _, _, err := run("", nil, "hc", "kill", agent); err != nil {
		p.logf("%s のレビュアー %s を止められない（起動し直さない）: %v", rev, agent, err)
		return false
	}
	why := fmt.Sprintf("%s → %s（使用量の上限で止まった。端末 %s）", from, to, agent)
	if _, err := p.l.Run("", "set", rev, "profile="+to, "fallback="+why); err != nil {
		p.logf("%s の profile を替えられない（端末 %s は止めた。次の見回りで finished として知らせる）: %v", rev, agent, err)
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

// keepScope は、止める前の端末 addr の印を、起動のときの控えに今の印を足してラベル scope に控える。印を 1 つも読めなければ理由を返す。
func keepScope(addr string) error {
	s, err := spawn.ReadScopes(addr, true)
	if err != nil {
		return err
	}
	if spawn.ScopeSupported && len(s.List) == 0 {
		return errors.New("控えからも pid の環境からも読めない")
	}
	return s.Label(addr)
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
