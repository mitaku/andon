package contract

// Merging は andon issue merge の記録の1件（~/.local/state/andon/dispatcher/<slug>.merge.json の「課題 → これ」。書き手は merge だけ）。
// review に入った log.jsonl の行ごとに、gate を1回回して決めたこと（Decision）とマージ（Merged）を持つ。
// Decision が空なら、その行の gate はまだ決まっていない（checks を待つ・マージの直前に読み直して回し直す・base が動いたマージを打ち直す）。
type Merging struct {
	Row      int    `json:"row"`                // review に入った log.jsonl の行（1 から）
	Sha      string `json:"sha,omitempty"`      // gate が判定した head
	Decision string `json:"decision,omitempty"` // approve・fix・needs_human・behind（前の PR 待ち。ADR-0067 決めたこと 8）
	Merged   string `json:"merged,omitempty"`   // dispatcher の道でマージした commit
	Wait     string `json:"wait,omitempty"`     // gate が wait を返した head（その head の checks が揃うまで gate を回さない）
	Approved string `json:"approved,omitempty"` // merge: auto の approve でマージに進み始めた時刻（決まったら消す。10 分たてば dispatcher が届ける）
	Retries  int    `json:"retries,omitempty"`  // base が動いて通らなかったマージを打ち直した回数（決まったら消す）
	Polled   string `json:"polled,omitempty"`   // approve・needs_human・behind を決めたあと、PR の head を最後に読んだ時刻（1分に1回だけ聞く。動いていれば gate を回し直す）
	// Prev は、積んだ課題の前の課題が done になってから gate を回した印（前の課題の id。ADR-0067 決めたこと 12・14）。
	// behind のあと前の課題が done になったら 1 回だけ回し直す（同じ head では二度回さない・二度知らせない）。head が動けば消える
	Prev string `json:"prev,omitempty"`
	// PrevFails は、前の課題が done になってからの回し直しで gate が判定できなかった回数（3 回までは知らせずに次の巡で回し直す）
	PrevFails int `json:"prev_fails,omitempty"`
	// RulesUnread は、仕組みが働く repo として決めた、dispatcher が自分でマージする approve のあと、回し直しの守り（guardLost）が条件表・既定の
	// branch・ruleset を続けて読めなかった巡の数。RulesUnreadSince はその続きの最初の巡の時刻、RulesUnreadWhy は最後の巡の
	// 読めない理由。読めたら 3 つとも消す。dispatcher が読み、数が dispatcher.RulesUnreadTries に届いた続きごとに 1 回だけ
	// Chief of Staff へ知らせる（届けた印は dispatcher の控えに持つ。ADR-0068 決めたこと 4 の 2026-12-12 の追記）
	RulesUnread      int    `json:"rules_unread,omitempty"`
	RulesUnreadSince string `json:"rules_unread_since,omitempty"`
	RulesUnreadWhy   string `json:"rules_unread_why,omitempty"`
}

// Merge は andon issue merge の出力（docs/contract.md の「gate のあとのマージと片付け」）。Notify を待ちに積むのは dispatcher。
// State は skip（回さない）・wait（checks を待つ）・rate-limited（gh の上限）・regate（読み直して変わった・base が動いてマージが通らなかった。次に回し直す）・
// approve・fix・needs_human・behind（前の PR 待ち。ADR-0067 決めたこと 8）・merged・hold（Chief of Staff が止めている。gate を回さない。ADR-0056 決めたこと 9）。
type Merge struct {
	Issue  string   `json:"issue"`
	State  string   `json:"state"`
	Auto   bool     `json:"auto"` // 通知 gate の approve のあと、マージに進む（記録だけにして merged か asked を待つ）
	Log    []string `json:"log"`  // dispatcher のログに書く行
	Notify []Notice `json:"notify"`
}
