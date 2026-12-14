package issue

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/dispatcher"
	"andon/internal/gate"
	"andon/internal/ledger"
)

// reservedPath は予約の控え（library/reserved.json。ADR-0068 決めたこと 13）。
func (c *ctx) reservedPath() string { return filepath.Join(c.l.Library(c.id), "reserved.json") }

// dropReservedNote は予約の控えを消す（無ければ何もしない）。
func (c *ctx) dropReservedNote(res *contract.Settle) {
	if err := os.Remove(c.reservedPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		res.Log = append(res.Log, fmt.Sprintf("%s の予約の控えを消せない（次の読みで消し直す）: %v", c.id, err))
	}
}

// writeReservedNote は予約の控えを、中身が変わったときだけ書く。
func (c *ctx) writeReservedNote(note contract.Reserved, res *contract.Settle) {
	if b, err := os.ReadFile(c.reservedPath()); err == nil {
		var old contract.Reserved
		if json.Unmarshal(b, &old) == nil && old == note {
			return
		}
	}
	if err := os.MkdirAll(filepath.Dir(c.reservedPath()), 0o755); err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の予約の控えを書けない: %v", c.id, err))
		return
	}
	if err := contract.WriteState(c.reservedPath(), note); err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の予約の控えを書けない: %v", c.id, err))
	}
}

// mergeRecord は dispatcher の merge の記録のうち、この課題が今 review に入っている回（log.jsonl で最後に review に入った行）の 1 件。
// 回が違う・記録が無い・読めなければ ok が偽。
func (c *ctx) mergeRecord(rows []ledger.Row) (contract.Merging, bool) {
	row := 0
	for i, r := range rows {
		if r.ID == c.id && r.Change["status"] == "review" {
			row = i + 1
		}
	}
	b, err := os.ReadFile(dispatcher.MergePath(c.l.Slug))
	rec := map[string]contract.Merging{}
	if row == 0 || err != nil || json.Unmarshal(b, &rec) != nil {
		return contract.Merging{}, false
	}
	w, ok := rec[c.id]
	return w, ok && w.Row == row
}

// reviewAt は課題が最後に review に入った時刻（log.jsonl の行。無ければ空）。
func reviewAt(rows []ledger.Row, id string) string {
	at := ""
	for _, r := range rows {
		if r.ID == id && r.Change["status"] == "review" {
			at = r.At
		}
	}
	return at
}

// guardQueue は、開いている PR の 1 分に 1 回の読み（settle）に乗せる、予約の守りと列（ADR-0068 決めたこと 6・7・11・13）。
//  1. 予約があり、生きていてはいけなければ（gate.ReserveAlive）外す。
//  2. 生きている予約か、dispatcher が自分でマージする approve（merge の記録の approved）なら列に入れ、遅れと衝突を読む。
//  3. 同じ repo の列（settle の記録のほかの課題の Queue）と合わせて、今取り込みを打つ 1 本を決め（gate.QueueNext）、それがこの課題なら、
//     仕組みが働く repo で、既定の branch の先頭の必須の checks が落ちていなければ取り込みを打つ。
//  4. 予約があれば、予約の時刻と列で待っているものを予約の控えに書く。無ければ消す。
//
// GitHub に聞き足すのは、列に入っている間の遅れ（compare）と、この課題が取り込む番の時の ruleset と既定の branch の checks と取り込みだけ。
func (c *ctx) guardQueue(slug, number string, v prView, w *contract.Settled, others map[string]contract.Settled, res *contract.Settle, now time.Time) {
	prev := w.Queue
	w.Queue = nil
	rows, logErr := c.l.ReadLog()
	m, mok := c.mergeRecord(rows)
	decided := ""
	if mok && m.Sha == v.Head && c.decidedThisRound(v.Head, m.Decision) {
		decided = m.Decision
	}
	// dispatcher が自分でマージする approve（merge: auto）は、merge の記録の approved が立っている間、列に入る。decision を空にしたまま
	// マージに進む（打ち直しを待つ・regate）間も、遅れていて列で取り込みを待つ（decision は approve）間も、今の回の approve として読む。
	// 取り込みで head が動いてから gate が判定し直すまで（merge の記録の sha が今の head でない）は、列に残して取り込みの検査を待つ
	// （Ready でない。ほかの PR に取り込みを打たない。ADR-0068 決めたこと 7・9）
	autoQueued := mok && m.Approved != "" && m.Merged == ""
	autoApproved := autoQueued && m.Sha == v.Head && contract.IsSHA(m.Sha)
	if decided == "" && autoApproved {
		decided = "approve"
	}
	engineer := c.issue.Str("profile") == "chief-engineer"
	_, held, herr := c.l.Hold(rows, logErr, c.issue)
	held = held || herr != nil // 止めを読めなければ止めているものとして扱う（予約を残さない側）
	review := c.issue.Str("status") == "review"
	alive := false
	if v.Reserved {
		_, carrying := gate.SeenAt(c.l.Library(c.id), v.Head)
		f := gate.ReserveFacts{
			Status: c.issue.Str("status"), Engineer: engineer, Held: held, Decision: decided,
			Carrying:   decided == "" && carrying,
			Moved:      decided == "" && mok && m.Sha != v.Head && contract.IsSHA(m.Sha) && (m.Decision == "approve" || m.Decision == "needs_human"),
			ReservedAt: v.ReservedAt, ReviewAt: reviewAt(rows, c.id),
		}
		var why string
		if alive, why = gate.ReserveAlive(f); !alive {
			if err := gate.DisableReservation(slug, number); err != nil {
				res.Log = append(res.Log, fmt.Sprintf("%s の PR の予約を外せない（%s。次の読みで外し直す）: %v", c.id, why, err))
			} else {
				res.Log = append(res.Log, fmt.Sprintf("%s の PR の予約を外した（%s。ADR-0068 決めたこと 11）", c.id, why))
			}
		}
	}
	defer func() {
		if !alive {
			c.dropReservedNote(res)
			return
		}
		note := contract.Reserved{At: v.ReservedAt}
		if w.Queue != nil {
			note.Waiting = w.Queue.Waiting
		}
		c.writeReservedNote(note, res)
	}()
	q := contract.Queued{Head: v.Head, Conflict: v.Conflict}
	switch {
	case alive:
		q.Order, q.Reserved = v.ReservedAt, true
		q.Ready = engineer || decided == "approve" || decided == "needs_human"
	case review && !held && autoQueued:
		// dispatcher が自分でマージする approve の PR も列に入る（ADR-0068 決めたこと 7・9）
		q.Order, q.Ready = m.Approved, autoApproved
	default:
		return
	}
	if prev != nil && prev.Updated != "" {
		q.Updated, q.From = prev.Updated, prev.From
	}
	behind, err := gate.ReadBehind(slug, v.Head, v.Base)
	if err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の PR が既定の branch より遅れているかを読めない（次の読みで聞き直す）: %v", c.id, err))
		if prev != nil && prev.Head == v.Head {
			q.Behind = prev.Behind
		}
	} else {
		q.Behind = behind
	}
	table, _, terr := gate.LoadTable(pkgHome(), delegate.Workspace())
	limit, merge := 30, ""
	if terr == nil {
		if table.GitHubChecksWait != nil {
			limit = *table.GitHubChecksWait
		}
		merge = table.Repos[c.issue.Str("repo")].Merge
	}
	es := []gate.QueueEntry{entryOf(c.id, q)}
	mainFailing := false
	for id, s := range others {
		if id == c.id || s.Queue == nil || s.State != "" {
			continue
		}
		if o, n, _, ok := contract.ParsePR(s.PR); !ok || o+"/"+n != slug {
			continue
		}
		es = append(es, entryOf(id, *s.Queue))
		mainFailing = mainFailing || s.Queue.Main
	}
	// 仕組みが働く repo か（ADR-0068 決めたこと 4）。読めて働かない repo では、dispatcher が取り込みを打たないので、取り込みを打たず、
	// 列の待ちも出さない。同じ repo の列のどれかが rulesFresh の内に読んだ結果があれば使い回す（列の本数ぶん GitHub に聞かない）
	works, known := false, false
	if r, at, ok := freshRules(prev, others, slug, now); ok {
		works, known = r == "works", true
		q.Rules, q.RulesAt = r, at
	} else if rs, ok := c.readRules(slug, v.Base, merge, terr, res); ok {
		works, known = rs.Works, true
		q.Rules, q.RulesAt = rulesWord(rs.Works), now.UTC().Format(time.RFC3339)
	}
	if !known {
		// 条件表・既定の branch・ruleset が読めない（gh の上限・5xx・権限・404・形が違う）。働かない repo と決めない（一時の失敗で
		// 待ちを消すと、列の待ちで止めている approve の通知が届いてしまう。guardLost と同じ倒し方）。取り込みは打たず、前の読みの待ちを
		// そのまま残す。初めて列に見えた読みなら、働く repo として待ちを出す（次の読みで読み直す）
		if prev != nil {
			q.Waiting = prev.Waiting
		} else {
			_, waiting := gate.QueueNext(es, true, mainFailing, now, limit)
			q.Waiting = waiting[c.id]
		}
		w.Queue = &q
		return
	}
	// 列に初めて見えた読みでは打たない。巡は課題を 1 つずつ読むので、同じ巡でまだ読んでいない、順が前の PR を知らないまま打ちうる。
	// 1 分に 1 回の読みが 1 周すれば、同じ repo の列の全部を知ってから打てる（ADR-0068 決めたこと 7 の「順が一番前の 1 本」）
	next, _ := gate.QueueNext(es, works, false, now, limit)
	if next == c.id && prev != nil {
		// 打つ番の 1 本は、使い回さずに今の ruleset を読み直す（必須の check の名前も要る。前と同じく、打つ番の間だけ毎分 1 回）
		// 読めなければ打たない。待ちは使い回した結果のまま
		if rs, ok := c.readRules(slug, v.Base, merge, terr, res); ok {
			works = rs.Works
			q.Rules, q.RulesAt = rulesWord(rs.Works), now.UTC().Format(time.RFC3339)
			if works {
				unread := func() (string, error) { return c.unreadEarlier(slug, number, q.Order, others, rows) }
				mainFailing = c.updateFront(slug, number, v, &q, rs.Required, unread, res, now)
			}
		}
	}
	es[0] = entryOf(c.id, q)
	_, waiting := gate.QueueNext(es, works, mainFailing, now, limit)
	q.Waiting = waiting[c.id]
	w.Queue = &q
}

// rulesFresh は、列の読みが ruleset の読みを使い回す長さ。これより古ければ読み直す。repo が働く・働かないに変わっても、
// 表示と取り込みが追いつくのはこの長さの内（打つ番の 1 本は毎回読み直すので、働かない repo に変わったときは次の読みで打たない）。
var rulesFresh = 5 * time.Minute

func rulesWord(works bool) string {
	if works {
		return "works"
	}
	return "none"
}

// freshRules は、この課題の前の読み（prev）と、同じ repo の列のほかの課題の記録から、rulesFresh の内に ruleset を読めた一番新しい結果を
// 返す（純粋関数）。時刻が読めない・先の時刻・知らない値の記録は使わない。
func freshRules(prev *contract.Queued, others map[string]contract.Settled, slug string, now time.Time) (string, string, bool) {
	var best time.Time
	word, at := "", ""
	take := func(q *contract.Queued) {
		if q == nil || (q.Rules != "works" && q.Rules != "none") {
			return
		}
		t, err := time.Parse(time.RFC3339, q.RulesAt)
		if err != nil || t.After(now) || now.Sub(t) >= rulesFresh || !t.After(best) {
			return
		}
		best, word, at = t, q.Rules, q.RulesAt
	}
	take(prev)
	for _, s := range others {
		if s.State != "" {
			continue
		}
		if o, n, _, ok := contract.ParsePR(s.PR); !ok || o+"/"+n != slug {
			continue
		}
		take(s.Queue)
	}
	return word, at, word != ""
}

// readRules は既定の branch の ruleset を読む。読めなければ（条件表が読めない・gh の上限・5xx・権限・404・形が違う）理由をログに書いて偽を返す。
func (c *ctx) readRules(slug, base, merge string, terr error, res *contract.Settle) (gate.Reserve, bool) {
	if terr != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の列を決める前に条件表が読めない（次の読みで読み直す）: %v", c.id, terr))
		return gate.Reserve{}, false
	}
	r, err := gate.ReadReserve(slug, base, merge)
	if err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の列を決める前に ruleset が読めない（次の読みで読み直す）: %v", c.id, err))
		return gate.Reserve{}, false
	}
	if !r.Read {
		res.Log = append(res.Log, fmt.Sprintf("%s の列を決める前に、仕組みが働く repo かを確かめられない（%s。次の読みで読み直す）", c.id, r.Why))
		return gate.Reserve{}, false
	}
	return r, true
}

// unreadEarlier は、同じ repo のほかの課題のうち、この課題（順 order）より先に列に入ったのに、入ったあとの読みがまだ無いものを 1 つ返す
// （無ければ空）。先に入ったとは、PR の予約の時刻（GitHub に聞き直す）か、dispatcher が自分でマージする approve の時刻（merge の記録の
// approved）が order より前のこと。入ったあとの読みとは、settle の記録の at（最後に PR を読んだ時刻）がその時刻より後のこと。
// 読んでいれば、その課題の列の項目（か、列に入らないと決めたこと）は記録にあり、gate.QueueNext が順を決めている。
func (c *ctx) unreadEarlier(slug, number, order string, others map[string]contract.Settled, rows []ledger.Row) (string, error) {
	mine, err := time.Parse(time.RFC3339, order)
	if err != nil {
		return "", fmt.Errorf("この課題の列の順の時刻 %q が読めない", order)
	}
	var reserved map[string]string
	merging := map[string]contract.Merging{}
	if b, err := os.ReadFile(dispatcher.MergePath(c.l.Slug)); err == nil {
		if json.Unmarshal(b, &merging) != nil {
			return "", errors.New("dispatcher の merge の記録が読めない")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, id := range slices.Sorted(maps.Keys(others)) {
		s := others[id]
		if id == c.id || s.State != "" {
			continue
		}
		o, n, pr, ok := contract.ParsePR(s.PR)
		if !ok || o+"/"+n != slug || pr == number {
			continue
		}
		var entered []string
		if reserved == nil {
			if reserved, err = gate.ReadReservations(slug); err != nil {
				return "", err
			}
		}
		if at, ok := reserved[pr]; ok {
			entered = append(entered, at)
		}
		if m, ok := merging[id]; ok && m.Approved != "" && m.Merged == "" && m.Row == lastReviewRow(rows, id) {
			entered = append(entered, m.Approved)
		}
		read, rerr := time.Parse("2006-01-02T15:04:05Z", s.At)
		for _, e := range entered {
			at, err := time.Parse(time.RFC3339, e)
			if err != nil || !at.Before(mine) {
				continue
			}
			if rerr != nil || !read.After(at) {
				return id, nil
			}
		}
	}
	return "", nil
}

// lastReviewRow は課題が最後に review に入った log.jsonl の行（1 から。無ければ 0）。mergeRecord と同じ数え方。
func lastReviewRow(rows []ledger.Row, id string) int {
	row := 0
	for i, r := range rows {
		if r.ID == id && r.Change["status"] == "review" {
			row = i + 1
		}
	}
	return row
}

func entryOf(id string, q contract.Queued) gate.QueueEntry {
	return gate.QueueEntry{ID: id, Order: q.Order, Head: q.Head, Behind: q.Behind, Conflict: q.Conflict, Ready: q.Ready, Updated: q.Updated, From: q.From}
}

// updateFront は、仕組みが働く repo（呼び手が ruleset を読んで決めた）の列の先頭として取り込みを打つ番の課題で、既定の branch の先頭の
// 必須の checks（required）を読み、落ちていなければ取り込みを打つ（ADR-0068 決めたこと 6・7）。必須の checks が落ちていれば真を返す（取り込まない）。
func (c *ctx) updateFront(slug, number string, v prView, q *contract.Queued, required []string, unread func() (string, error), res *contract.Settle, now time.Time) bool {
	failing, err := gate.MainFailing(slug, v.Base, required)
	if err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s に取り込みを打つ前に、既定の branch の先頭の checks が読めない（次の読みで読み直す）: %v", c.id, err))
		return false
	}
	if len(failing) > 0 {
		q.Main = true
		res.Log = append(res.Log, fmt.Sprintf("%s の PR は列の先頭だが、既定の branch の先頭で必須の checks が落ちている（%v）。取り込まずに待つ（ADR-0068 決めたこと 7）", c.id, failing))
		return true
	}
	// 課題ごとの読みの時刻はずれるので、先に予約した PR を、予約のあとにまだ読んでいないことがある。その PR を知らないまま打たない
	if id, err := unread(); err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s に取り込みを打つ前に、同じ repo の PR の予約が読めない（次の読みで読み直す）: %v", c.id, err))
		return false
	} else if id != "" {
		res.Log = append(res.Log, fmt.Sprintf("%s の PR より先に %s の PR が列に入ったが、まだ読んでいない。読んでから打つ（ADR-0068 決めたこと 7）", c.id, id))
		return false
	}
	if err := gate.UpdateBranch(slug, number, v.Head); err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の PR に既定の branch を取り込めない（次の読みで読み直す）: %v", c.id, err))
		return false
	}
	q.Updated, q.From = now.UTC().Format(time.RFC3339), v.Head
	res.Log = append(res.Log, fmt.Sprintf("%s の PR に既定の branch を取り込ませた（head %s。ADR-0068 決めたこと 6）", c.id, short12(v.Head)))
	return false
}
