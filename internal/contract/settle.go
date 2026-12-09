package contract

// Settled は andon issue settle の記録の1件（~/.local/state/andon/dispatcher/<slug>.settle.json の「課題 → これ」。書き手は settle だけ）。
// State は空（見ている）・MERGED・CLOSED。MERGED と分かったら GitHub に聞き直さない。CLOSED は開き直されうるので聞き直す。
type Settled struct {
	PR     string `json:"pr"`
	Commit string `json:"commit,omitempty"`  // 見始めたときの report.json の commit（替われば見直す）
	At     string `json:"at,omitempty"`      // 最後に gh pr view を打った時刻
	State  string `json:"state,omitempty"`   // MERGED・CLOSED
	Head   string `json:"head,omitempty"`    // マージされた PR の head（gate の記録 library/gate/<head>.json を引く）
	Sha    string `json:"sha,omitempty"`     // マージの commit
	Held   string `json:"held,omitempty"`    // 片付けずに知らせた理由（同じ理由では二度知らせない）
	Base   string `json:"base,omitempty"`    // 既定の branch でない base にマージされたときの base（片付けない。ADR-0067 決めたこと 15）
	BaseOK bool   `json:"base_ok,omitempty"` // MERGED の PR の向き先を既定の branch と比べた。無い MERGED の記録（前のバージョンが書いた）は比べ直す
	// Queue は、開いている PR が列（ADR-0068 決めたこと 7）に入っている間の、最後の PR の読みで集めた事実。列は控えを持たず、
	// 同じ repo の課題のこの欄から巡のたびに組み直す。列に入っていなければ無い
	Queue *Queued `json:"queue,omitempty"`
}

// Queued は列の 1 本の事実（settle の記録の Queue。ADR-0068 決めたこと 7）。
type Queued struct {
	Order    string `json:"order"`              // 列の順の時刻（予約の時刻か、dispatcher がマージする approve の時刻）
	Reserved bool   `json:"reserved,omitempty"` // オーナーの予約で列に入った（でなければ dispatcher が自分でマージする PR）
	Head     string `json:"head"`               // 読んだ時の PR の head
	Behind   bool   `json:"behind,omitempty"`   // 既定の branch の先頭が head の祖先でない
	Conflict bool   `json:"conflict,omitempty"` // 衝突していて取り込めない
	Ready    bool   `json:"ready,omitempty"`    // 取り込みを打ってよい（gate が今の head を通している。Chief Engineer の文書の PR は予約が生きている）
	Updated  string `json:"updated,omitempty"`  // dispatcher が取り込みを打った時刻
	From     string `json:"from,omitempty"`     // 取り込みを打った時の head
	Main     bool   `json:"main,omitempty"`     // 列の先頭として既定の branch の先頭を読み、必須の checks が落ちていた
	Waiting  string `json:"waiting,omitempty"`  // 列で待っているもの（order・checks・main・conflict。待つ上限を過ぎたら空。仕組みが働かない repo では conflict のほかは空）
	// Rules と RulesAt は、同じ repo の列のどれかの読みが既定の branch の ruleset を読めた最後の結果（works・none）と時刻。
	// 同じ repo の列の読みは、これが新しい間は ruleset を読み直さずに使い回す（GitHub の呼び出しの上限を列の本数で食わない）
	Rules   string `json:"rules,omitempty"`
	RulesAt string `json:"rules_at,omitempty"`
}

// Reserved は予約の控え（issues/<id>/library/reserved.json。ADR-0068 決めたこと 13）。書くのは dispatcher（andon issue settle）だけで、
// 予約が生きている間だけ置き、無くなったら消す。
type Reserved struct {
	At      string `json:"at"`                // 予約の時刻（GitHub の enabledAt）
	Waiting string `json:"waiting,omitempty"` // 列で待っているもの（order・checks・main・conflict）
}

// Settle は andon issue settle の出力（docs/contract.md の「オーナーのマージの片付け」）。Notify を待ちに積むのは dispatcher。
// State は skip（見ない）・watching（まだ OPEN）・auto（dispatcher がマージした）・closed・held・finished。
// Log は dispatcher が自分のログに写す行（PR の印を揃えた・揃えられなかった。ADR-0056 決めたこと 5）。
type Settle struct {
	Issue  string   `json:"issue"`
	State  string   `json:"state"`
	Notify []Notice `json:"notify"`
	Log    []string `json:"log,omitempty"`
}

// Notice は Settle が返す通知の種類と detail（通知の形は docs/contract.md §6）。
type Notice struct {
	Kind   string `json:"kind"`
	Detail Detail `json:"detail"`
}
