package issue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/dispatcher"
	"andon/internal/fsglob"
	"andon/internal/gate"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

// merge は andon issue merge: review の課題に gate を回し（review に入った log.jsonl の行ごとに1回）、approve ＋ merge: auto ＋
// 委譲の範囲内ならマージして片付ける。fix は理由を担当へ送り、needs_human は問い（from: gate）を出す（dispatcher.md §5 の P6a）。
// 積む通知は stdout の JSON で返す（積むのは dispatcher）。2回打っても同じ結果になるよう、行ごとに決めたことを自分の記録に持つ
// （ADR-0017 決めたこと 5・6）。記録は dispatcher も読む（approve のまま 10 分。dispatcher.md §3.2）。
func (c *ctx) merge(stdout, stderr io.Writer, now time.Time) error {
	path := dispatcher.MergePath(c.l.Slug)
	rec := map[string]contract.Merging{}
	fresh := false
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &rec); err != nil {
			return fail("merge の記録が読めない（%s）: %v", path, err)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		fresh = true
	} else {
		return err
	}
	if err := forgetOthers(c, rec, "review"); err != nil {
		return err
	}
	res := contract.Merge{Issue: c.id, State: "skip", Log: []string{}, Notify: []contract.Notice{}}
	w := c.mergeOne(rec[c.id], fresh, &res, stderr, now)
	if w == nil {
		delete(rec, c.id)
	} else {
		rec[c.id] = *w
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := contract.WriteState(path, rec); err != nil {
		return fail("merge の記録を書けない: %v", err)
	}
	_, err := stdout.Write(contract.Marshal(res))
	return err
}

func forgetOthers[T any](c *ctx, rec map[string]T, keep ...string) error {
	others := false
	for id := range rec {
		others = others || id != c.id
	}
	if !others {
		return nil
	}
	tasks, err := c.l.List()
	if err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, t := range tasks {
		kept[t.Str("id")] = slices.Contains(keep, t.Str("status"))
	}
	for id := range rec {
		if id != c.id && !kept[id] {
			delete(rec, id)
		}
	}
	return nil
}

func (c *ctx) mergeOne(w contract.Merging, fresh bool, res *contract.Merge, stderr io.Writer, now time.Time) *contract.Merging {
	if c.issue.Str("status") != "review" {
		return nil
	}
	rows, logErr := c.l.ReadLog()
	row := 0
	for i, r := range rows {
		if r.ID == c.id && r.Change["status"] == "review" {
			row = i + 1
		}
	}
	rep, err := c.previous()
	if row == 0 || err != nil || rep == nil {
		return nil
	}
	if rep.PR == "" {
		// 報告の課題（deliverable: report を書いた時点の Chief of Staff が書いた課題。検証・点検・マージ後のレビュー）は PR が無くてよい。
		// 報告の commit を見ずに gate を回さず、fix を送らず、merge の記録にも書かない（ADR-0066 決めたこと 7）。
		// PR の課題（照合の外れた report を含む）は、PR が無く、報告の commit が既定の branch に入っていて push するものが無いときだけ
		// 同じに回さない（直す課題が直さずに返した。PR #630）。自分の commit があるのに PR が無い課題は、これまでどおり gate が fix を返す。
		// どちらも返ったことは dispatcher の collect が通知 report で Chief of Staff に届ける
		if form, _ := c.l.Deliverable(c.issue); form == "report" || c.onDefaultBranch(rep.Commit) {
			return nil
		}
	}
	if reason, held, err := c.l.Hold(rows, logErr, c.issue); err != nil || held {
		if w.Row != row {
			w = contract.Merging{Row: row}
		}
		c.holdDecision(&w, reason, err, res)
		return &w
	}
	if w.Row == row && RegateWatched(w) {
		if reason, ok := c.heldAfterDecision(rows, row, w.Sha, w.Polled, now); ok {
			c.discardForHold(&w, reason, res)
		}
	}
	lost := false
	if w.Row != row {
		w = contract.Merging{Row: row}
		if fresh {
			if g := c.gatedSince(rep.Commit, rows[row-1].At); g != nil {
				_, held := c.heldAfterDecision(rows, row, g.Head, "", now)
				switch {
				case held && g.Decision != "fix":
				case g.Decision == "needs_human" && !c.gateAskedAbout(rows[row:], g):
					// 今の行で出たその head の gate の問いが無い needs_human は、前の review の行の判定（担当が同じ秒のうちに
					// 作業中へ戻して review へ戻した）と見分けられない。引き継ぐと次の巡で前の行の問いを閉じ（ADR-0083 決めたこと 8）、
					// needs_human のまま問いが無くなるので、引き継がずに gate から回し直す
				case g.Decision != "approve" || c.decidedApprove(rows, row, g):
					w.Sha, w.Decision = g.Head, g.Decision
					return &w
				default:
					w.Sha, lost = g.Head, true
				}
			}
		}
	}
	prev, prevDone := c.stackedPrevDone(rows)
	prevFails := 0
	if w.Decision != "" {
		if w.Merged == "" && contract.IsSHA(w.Sha) {
			c.closeStaleGateQuestions(w.Sha, res)
		}
		due := pollDue(w.Polled, now) // headMoved が聞けば Polled を今にするので、先に読む
		if !c.headMoved(&w, rep, res, now) && !c.guardLost(&w, rep, res, due, now) {
			// 前の PR 待ちのあと前の課題が done になったら、同じ head でも 1 回だけ gate を回し直す（ADR-0067 決めたこと 12・14）。
			// gate が、前の課題が main に入っていれば載せ替えを頼む直しを、マージされずに終わっていれば理由を替えた behind を決める
			if w.Decision != "behind" || !prevDone || w.Prev != "" {
				// gate が判定できずに needs_human にした記録は head を控えず（Sha が空）、headMoved が聞かないので Polled を進める役がいない。
				// 進めないと 1 分たったあと毎巡 merge を打つ。head も聞かない（回し直さない）ので、時刻だけ進める
				if due && w.Decision == "needs_human" && !contract.IsSHA(w.Sha) {
					w.Polled = now.UTC().Format("2006-01-02T15:04:05Z")
				}
				return &w
			}
			// 判定できないまま prevTries 回落ちて知らせたあとは、1 分に 1 回だけ回し直す（GitHub が戻れば載せ替えの直しが届く）
			if w.PrevFails >= prevTries && !due {
				return &w
			}
			// open でない PR（前の課題の branch へマージされた・閉じた）は回し直さない。片付けの道が Chief of Staff に知らせる
			// （担当に直しを送らない。決めたこと 15。モデルの回し直しも open の PR だけ）
			open, err := c.prOpen(rep)
			if err != nil {
				res.Log = append(res.Log, fmt.Sprintf("%s の前の課題 %s が done になったが、PR が open かを読めない（次の巡で聞き直す）: %v", c.id, prev, err))
				return &w
			}
			if !open {
				res.Log = append(res.Log, fmt.Sprintf("%s の前の課題 %s が done になったが、PR が open でないので gate を回し直さない（片付けの道に任せる）", c.id, prev))
				w.Prev = prev
				return &w
			}
			res.Log = append(res.Log, fmt.Sprintf("%s の前の課題 %s が done になった。前の PR 待ちの gate を回し直す", c.id, prev))
			prevFails = w.PrevFails
		}
		// 列で取り込みを待っていた approve（merge: auto）の approved は、head が動いても残す。列の順の時刻で、取り込んだ head の
		// 検査を待つ間も列に残る印（ADR-0068 決めたこと 7・9）。回し直した gate が approve でなければ下で消える
		w = contract.Merging{Row: row, Approved: w.Approved}
	}
	if prevDone {
		w.Prev = prev
	}
	if w.Wait != "" && c.stillWaiting(rows, rep.PR, w.Wait, now) {
		res.State = "wait"
		res.Log = append(res.Log, fmt.Sprintf("%s は GitHub の checks を待つ（gate は回さない）: head %s の checks がまだ揃っていない", c.id, short12(w.Wait)))
		return &w
	}
	w.Wait = ""
	if (w.Retries > 0 || lost) && c.mergedWhileRetrying(&w, rep, res, now) {
		return &w
	}
	var out, errb bytes.Buffer
	code, gerr := gate.Run([]string{c.id}, &out, &errb)
	if gate.RateLimited(gerr) {
		res.State = "rate-limited"
		return &w
	}
	var gr gateResult
	if (code != 0 && code != 1 && code != 4 && code != 5 && code != 6) || json.Unmarshal(out.Bytes(), &gr) != nil {
		w.Approved, w.Retries = "", 0
		why := fmt.Sprintf("andon issue gate %s: 終了コード %d %s", c.id, code, firstLine(errb.String()))
		res.Log = append(res.Log, fmt.Sprintf("%s の gate が判定できない: %s", c.id, why))
		// 積んだ課題では、判定できないときも前の PR 待ちに置く（オーナーに押せないマージの問いを出さない。ADR-0067 決めたこと 8）。
		// 記録は無いので、報告の commit を判定した head として控え、head が動けば回し直す
		if prev, _, ok := ledger.Stacked(rows, c.issue, c.l.ChiefOfStaff()); ok {
			w.Decision, res.State = "behind", "behind"
			if contract.IsSHA(rep.Commit) {
				w.Sha = rep.Commit
			}
			w.Polled = now.UTC().Format("2006-01-02T15:04:05Z")
			// 前の課題が done になってからの gate が落ちた（前の課題の PR を一時に読めないなど）: 印を立てずに次の巡で回し直す。
			// prevTries 回目に落ちたら 1 回だけ知らせ、そのあとも 1 分に 1 回回し直す（載せ替えの直しが黙って届かないままにしない）
			if w.Prev != "" {
				w.Prev, w.PrevFails = "", prevFails+1
				if w.PrevFails == prevTries {
					res.Notify = append(res.Notify, contract.Notice{Kind: "gate", Detail: contract.GateDetail{Decision: "behind",
						Reasons: []string{PrevUnreadReason(prev), "gate が判定できない: " + why}}})
				}
				return &w
			}
			res.Notify = append(res.Notify, contract.Notice{Kind: "gate",
				Detail: contract.GateDetail{Decision: "behind", Reasons: []string{gate.BehindReason(prev), "gate が判定できない: " + why}}})
			return &w
		}
		w.Decision, res.State = "needs_human", "needs_human"
		// 聞いた時刻を書く。書かないと dispatcher の MergeQuiet が静かと読まず、1 分たつと毎巡 merge を打つ
		w.Polled = now.UTC().Format("2006-01-02T15:04:05Z")
		c.askGate(res, GateFailedQuestion(c.id, c.issue.Str("title"), why))
		return &w
	}
	if gr.Decision == "wait" {
		res.State = "wait"
		res.Log = append(res.Log, fmt.Sprintf("%s の gate は GitHub の checks を待つ: %s", c.id, strings.Join(gr.Reasons, "／")))
		if contract.IsSHA(gr.Head) {
			w.Wait = gr.Head
		}
		return &w
	}
	record := ""
	if contract.IsSHA(gr.Head) {
		c.closeStaleGateQuestions(gr.Head, res)
		record = filepath.Join(c.l.Library(c.id), "gate", gr.Head+".json")
		res.Auto = gr.Decision == "approve" && c.autoMerge(rows, gr.Delegation.OK)
		if gr.CarriedFrom == "" {
			res.Notify = append(res.Notify, contract.Notice{Kind: "gate",
				Detail: contract.GateDetail{Decision: gr.Decision, Reasons: nonNil(gr.Reasons), Record: record}})
		} else {
			res.Log = append(res.Log, fmt.Sprintf("%s の gate は取り込みの形の head %s で前の判定（%s）を引き継いだ（報告の commit %s）。問いも知らせも足さない",
				c.id, short12(gr.Head), gr.Decision, short12(gr.CarriedFrom)))
		}
	}
	switch gr.Decision {
	case "approve":
		if res.Auto && w.Approved == "" {
			w.Approved = now.UTC().Format("2006-01-02T15:04:05Z")
		}
		switch c.approve(rep, gr, record, &w, res, stderr) {
		case approveRegate:
			w.Sha, res.State = gr.Head, "regate"
			return &w
		case approveQueued:
			// 遅れていて列で取り込みを待つ（ADR-0068 決めたこと 9）: approve を決めたことにして approved を残す。gate は回し直さず、
			// 取り込みで head が動いたら（1 分に 1 回聞く）回し直し、取り込んだ head を approve と判定し直してからマージする
			w.Sha, w.Decision, w.Retries = gr.Head, "approve", 0
			w.Polled = now.UTC().Format("2006-01-02T15:04:05Z")
			res.State = "queued"
			return &w
		}
	case "fix":
		c.sendFix(gr, record, res)
	case "behind":
		// 前の PR 待ち（ADR-0067 決めたこと 8）: マージもオーナーへの問いもしない。通知 gate（上で積んだ）が Chief of Staff に届き、
		// 枠が空いたことを知らせる。head が動くか止められたら、approve と同じに判定を捨てて回し直す（RegateWatched）
	default:
		if gr.CarriedFrom != "" && c.openGateQuestionAt(gr.CarriedFrom) {
			// 前の needs_human を引き継いだ: 問いは元の head を指したまま開いている（ADR-0068 決めたこと 8）
			break
		}
		// 引き継いだ判定でも、元の問いがもう閉じていれば（止めた・ruleset を戻したで閉じた）出し直す。出さないと、
		// needs_human のまま問いが 1 つも無く、オーナーにも Chief of Staff にも届かない
		kind := "irreversible"
		if gr.Tier == "C" {
			kind = "line"
		}
		facts := append([]string{}, gr.Reasons...)
		if rep.PR != "" {
			facts = append(facts, "PR "+rep.PR)
		}
		if record != "" {
			facts = append(facts, gate.RecordFact(record))
		}
		if c.fixedAfterCarry(gr.Head) {
			// 予約した PR が戻ってきた理由を、問いの行で読めるようにする（ADR-0068 決めたこと 12）
			facts = append([]string{CarryFixedFact}, facts...)
		}
		if n := c.askGate(res, contract.Question{
			Kind: kind, Question: fmt.Sprintf("%s（%s）の PR は gate がオーナーへ回した。マージするか", c.id, short(c.issue.Str("title"))),
			Facts: facts, Reason: "gate の決定式が needs_human を返した（委譲・レベル・オーナーが見る PR の事情）", From: "gate",
			Options: []contract.Option{{Label: "オーナーが PR を読んでマージする", Pick: ptr(true)}, {Label: "担当に直させる（理由を Chief of Staff が返す）"}}}); n > 0 {
			c.closeIfReturned(row, n, record, res)
		}
	}
	w.Sha, w.Decision, w.Approved, w.Retries = gr.Head, gr.Decision, "", 0
	w.Polled = now.UTC().Format("2006-01-02T15:04:05Z")
	res.State = gr.Decision
	if w.Merged != "" {
		res.State = "merged"
	}
	return &w
}

// PrevUnreadReason は、前の課題が done になってからの gate が続けて判定できないときに Chief of Staff へ知らせる理由の 1 行目。
func PrevUnreadReason(prev string) string {
	return "前の課題 " + prev + " が done になったが、main に入ったかを gate が判定できない（1 分に 1 回回し直す）"
}

// pollDue は、Polled（PR を最後に聞いた時刻）から prPoll たったか。読めなければたったと読む。
func pollDue(polled string, now time.Time) bool {
	at, err := time.Parse("2006-01-02T15:04:05Z", polled)
	return err != nil || now.Sub(at) >= prPoll
}

// prOpen は、報告の PR が GitHub で open か。PR が名指せない（報告に pr が無い・形が違う）ときは open と読み、gate に任せる。
func (c *ctx) prOpen(rep *contract.Report) (bool, error) {
	owner, name, number, ok := contract.ParsePR(rep.PR)
	if !ok {
		return true, nil
	}
	state, _, err := prOpenHead(number, owner+"/"+name)
	return state == "OPEN", err
}

// prevTries は、前の課題が done になってからの gate の回し直しを、判定できないまま打ち直す回数の上限。
const prevTries = 3

// stackedPrevDone は、課題が積んだ課題（信じられる stacked_on がある）で、前の課題が kanban で done かを読む（ADR-0067 決めたこと 12）。
// 前の課題が読めなければ done でないと読む（gate が前の課題を読めずに誤りを返し、前の PR 待ちのまま置く）。
func (c *ctx) stackedPrevDone(rows []ledger.Row) (string, bool) {
	on, _, ok := ledger.Stacked(rows, c.issue, c.l.ChiefOfStaff())
	if !ok {
		return "", false
	}
	p, err := c.l.Show(on)
	return on, err == nil && p.Str("status") == "done"
}

// holdDecision は、Chief of Staff が止めている課題（予約キー hold）の回（ADR-0056 決めたこと 9）: gate を回さず、GitHub も読まない。
// gate が通したかオーナー待ちと判定したあと（dispatcher がマージしていない）に止められたら、PR の head が動いたときと同じに
// 判定を捨て、gate の問い（from: gate）を閉じる（止めている PR のマージをオーナーに頼まない）。外したら次の巡で gate から回し直す。
// 差し戻し（fix）は担当が直して ready し直すので捨てない。止めを読めなければ止めているものとして待つ。
func (c *ctx) holdDecision(w *contract.Merging, reason string, err error, res *contract.Merge) {
	res.State = "hold"
	if err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の止めを読めない（止めているものとして gate を回さない）: %v", c.id, err))
		return
	}
	c.discardForHold(w, reason, res)
}

// discardForHold は、approve か needs_human か behind を決めたあとに止められた判定を捨て、gate の問いを閉じる（ADR-0056 決めたこと 9）。
// 止めている間の巡（holdDecision）と、止めてから外すまでに dispatcher が一度も見なかった巡（heldAfterDecision）が呼ぶ。
func (c *ctx) discardForHold(w *contract.Merging, reason string, res *contract.Merge) {
	if !RegateWatched(*w) {
		return
	}
	why := fmt.Sprintf("Chief of Staff が PR を止めた（理由の課題 %s）。外したら gate が今の head で回し直す", reason)
	res.Log = append(res.Log, fmt.Sprintf("%s は gate の判定（%s）のあとに止められた。判定を捨てて gate の問いを閉じる: %s", c.id, w.Decision, why))
	c.closeGateQuestions(why, res)
	*w = contract.Merging{Row: w.Row}
}

// heldAfterDecision は、今の review の行のあとに書いた最後の止めが、sha の gate の判定を捨てる止めか。判定の時刻は、gate の記録の at と
// merge の記録の polled（判定を決めた巡の初めに書き、そのあとは PR の head を聞いた巡に進む）の遅いほうで読む。片方が無いか読めなければ
// もう片方で読む。積んだ課題で gate が判定できずに決めた behind は記録を書かないので、同じ head の記録が無いか、前の判定の記録が
// 残っている（at が今の判定より前）。記録だけで読むと、止めを外したあとに決めた behind も巡ごとに捨てて gate を回し直し、behind を
// 知らせ直す。polled は止めを読んだ巡より後に進まないので、遅いほうで読んでも、判定のあとに止めて外した巡を捨て漏らさない。
// now より後の polled（時計が戻った・書き換えた）は、止めを読んだ巡より後かもしれないので読まない。
func (c *ctx) heldAfterDecision(rows []ledger.Row, row int, sha, polled string, now time.Time) (string, bool) {
	reason, heldAt, ok := ledger.LastHoldSet(rows, c.id, row)
	if !ok {
		return "", false
	}
	if p, err := time.Parse(time.RFC3339, polled); err == nil && p.After(now) {
		polled = ""
	}
	return reason, holdDiscardsDecision(heldAt, later(c.gateDecidedAt(sha), polled))
}

// later は、RFC 3339 の2つの時刻のうち遅いほう。片方が読めなければもう片方を、両方読めなければ空を返す。
func later(a, b string) string {
	ta, ea := time.Parse(time.RFC3339, a)
	tb, eb := time.Parse(time.RFC3339, b)
	switch {
	case ea != nil && eb != nil:
		return ""
	case ea != nil:
		return b
	case eb != nil || !tb.After(ta):
		return a
	}
	return b
}

func (c *ctx) gateDecidedAt(sha string) string {
	b, err := os.ReadFile(filepath.Join(c.l.Library(c.id), "gate", sha+".json"))
	var g gate.Record
	if err != nil || json.Unmarshal(b, &g) != nil {
		return ""
	}
	return g.At
}

// holdDiscardsDecision は、heldAt に書いた止めが、decidedAt の gate の判定を捨てる止めか。gate は止めている間は判定しないので、
// 判定より前でない止めは判定を捨てる。同じ秒と、どちらかの時刻が読めないときは捨てる側に倒す（回し直すだけで済む）。
func holdDiscardsDecision(heldAt, decidedAt string) bool {
	decided, err1 := time.Parse(time.RFC3339, decidedAt)
	held, err2 := time.Parse(time.RFC3339, heldAt)
	if err1 != nil || err2 != nil {
		return true
	}
	return !held.Before(decided)
}

func (c *ctx) mergedWhileRetrying(w *contract.Merging, rep *contract.Report, res *contract.Merge, now time.Time) bool {
	owner, name, number, ok := contract.ParsePR(rep.PR)
	if !ok || "github.com/"+owner+"/"+name != c.issue.Str("repo") {
		return false
	}
	out, err := gh("pr", "view", number, "--repo", owner+"/"+name, "--json", "state,mergeCommit,headRefOid")
	if err != nil {
		return false
	}
	sha, ok := MergedBefore(out, w.Sha)
	if !ok {
		return false
	}
	res.Log = append(res.Log, fmt.Sprintf("%s の PR %s は打ち直しを待つ間に同じ head でマージされていた（%s）。gate を回さずオーナーのマージとして片付ける", c.id, rep.PR, short12(sha)))
	w.Decision, w.Approved, w.Retries, res.State = "approve", "", 0, "approve"
	w.Polled = now.UTC().Format("2006-01-02T15:04:05Z")
	return true
}

// headMoved は、gate が approve か needs_human を決めたあと（dispatcher がマージしていない）に、PR の head が判定した head から
// 動いたかを見る。GitHub に聞くのは課題ごとに1分に1回（gh pr view を1回。聞いた時刻は記録の polled）。動いていれば
// true を返す（呼び手が決めたことを捨て、gate を回し直す。dispatcher.md §5 の P6a）。前の head の gate の問いは、ここでは閉じず、
// gate が今の head で決めたときに閉じる（closeStaleGateQuestions）。取り込みの形の head で前の判定を引き継げば、問いは閉じずに残す
// （ADR-0068 決めたこと 8。形は gate が担当の worktree の git で見るので、ここでは分からない）。
// fix は担当が doing に戻って ready し直すので見ない。読めなければ次に聞く巡まで待つ（gh の上限なら rate-limited）。
func (c *ctx) headMoved(w *contract.Merging, rep *contract.Report, res *contract.Merge, now time.Time) bool {
	if !RegateWatched(*w) {
		return false
	}
	owner, name, number, ok := contract.ParsePR(rep.PR)
	if !ok || "github.com/"+owner+"/"+name != c.issue.Str("repo") {
		return false
	}
	if at, err := time.Parse("2006-01-02T15:04:05Z", w.Polled); err == nil && now.Sub(at) < prPoll {
		return false
	}
	w.Polled = now.UTC().Format("2006-01-02T15:04:05Z")
	state, head, err := prOpenHead(number, owner+"/"+name)
	if err != nil {
		if gate.RateLimited(err) {
			res.State = "rate-limited"
		}
		res.Log = append(res.Log, fmt.Sprintf("%s の PR の head が読めない（次に聞く巡で聞き直す）: %v", c.id, err))
		return false
	}
	if !HeadMoved(*w, state, head) {
		return false
	}
	res.Log = append(res.Log, fmt.Sprintf("%s の PR %s の head が gate の判定（%s）のあとに動いた（%s → %s）。gate を回し直す",
		c.id, rep.PR, w.Decision, short12(w.Sha), short12(head)))
	return true
}

// guardLost は、仕組みが働く repo として決めた、dispatcher が自分でマージする approve（記録に reserve_update。merge の記録に approved。
// 遅れていれば列で取り込みを待つ）のあとに、repo が働かない repo に変わったか（オーナーが ruleset を戻した。ADR-0068 決めたこと 5）。
// 変わっていれば gate の問いを閉じて true を返す（呼び手が決めたことを捨て、同じ head で gate を回し直す。働かない repo では取り込みが
// 打たれず、回し直さないと PR は動かない）。オーナーのマージを待つ判定（needs_human と merge: person の approve）は回し直さない:
// gate は古い base を差し戻しの理由にしないので、回し直しても同じ判定を出し直すだけになる（ADR-0086 決めたこと 3）。
// GitHub に聞くのは PR の head を聞くのと同じ 1 分に 1 回（due）だけ。既定の branch か ruleset が読めない（権限・404・形が違う）巡は、
// 働かない repo に変わったと読まず、回し直さずに次に聞く巡で聞き直す。続けて読めない巡（条件表が読めない巡も）を merge の記録に
// 数える（rulesUnread。読めたら消す）。知らせるのは記録を読む dispatcher（internal/dispatcher の rulesetUnread）。gh の上限のとき
// （同じ巡の headMoved が上限に当たったときも）と、PR が open でない（マージされた・閉じた）ときも回し直さず、上限の巡は数えない。
func (c *ctx) guardLost(w *contract.Merging, rep *contract.Report, res *contract.Merge, due bool, now time.Time) bool {
	if !due || w.Decision != "approve" || w.Approved == "" || w.Merged != "" || !contract.IsSHA(w.Sha) {
		return false
	}
	if res.State == "rate-limited" {
		// 同じ巡で PR の head を聞いて gh の上限に当たった（headMoved）。上限の間は GitHub に聞かず、読めない巡にも数えない
		return false
	}
	b, err := os.ReadFile(filepath.Join(c.l.Library(c.id), "gate", w.Sha+".json"))
	var g gate.Record
	if err != nil || json.Unmarshal(b, &g) != nil || g.Head != w.Sha || !ReserveGuarded(g) {
		return false
	}
	repo := c.issue.Str("repo")
	owner, name, _, ok := contract.ParsePR(rep.PR)
	if !ok || "github.com/"+owner+"/"+name != repo {
		return false
	}
	table, _, err := gate.LoadTable(pkgHome(), delegate.Workspace())
	if err != nil {
		c.rulesUnread(w, res, "条件表が読めない: "+firstLine(err.Error()), now)
		return false
	}
	rs, err := gate.RepoReserve(owner+"/"+name, table.Repos[repo].Merge)
	if err != nil {
		res.State = "rate-limited"
		res.Log = append(res.Log, fmt.Sprintf("%s の ruleset が読めない（次に聞く巡で聞き直す）: %v", c.id, err))
		return false
	}
	if !rs.Read {
		c.rulesUnread(w, res, rs.Why, now)
		return false
	}
	w.RulesUnread, w.RulesUnreadSince, w.RulesUnreadWhy = 0, "", ""
	if !RulesetLost(rs) {
		return false
	}
	why := rs.Why
	// open でない PR（オーナーがマージした・閉じた）は回し直さない。片付けの道（settle）に任せ、担当に直しを送らない
	// （headMoved と同じく、回し直すのは open の PR だけ）
	open, err := c.prOpen(rep)
	if err != nil {
		if gate.RateLimited(err) {
			res.State = "rate-limited"
		}
		res.Log = append(res.Log, fmt.Sprintf("%s の repo が仕組みの働かない repo に変わったが、PR が open かを読めない（次に聞く巡で聞き直す）: %v", c.id, err))
		return false
	}
	if !open {
		return false
	}
	res.Log = append(res.Log, fmt.Sprintf("%s の gate の判定（%s）は、仕組みが働く repo として列で取り込みを待つが、repo が働かない repo に変わった（%s）。gate を回し直す",
		c.id, w.Decision, why))
	c.closeGateQuestions(fmt.Sprintf("repo が仕組みの働かない repo に変わった（%s）。gate を回し直す", why), res)
	return true
}

// rulesUnread は、仕組みが働く repo かを確かめられない巡（条件表・既定の branch・ruleset が読めない。gh の上限を除く）を
// merge の記録に数える（続きの最初の巡の時刻と、最後の巡の理由も）。通知は積まない。記録を読む dispatcher が、数が
// dispatcher.RulesUnreadTries に届いた続きごとに 1 回だけ Chief of Staff へ届け、届けた印を自分の控えに持つ（merge が記録を
// 書いたあと dispatcher が通知を受け取る前に落ちても、次の巡で届く）。
func (c *ctx) rulesUnread(w *contract.Merging, res *contract.Merge, why string, now time.Time) {
	if w.RulesUnread == 0 || w.RulesUnreadSince == "" {
		w.RulesUnread, w.RulesUnreadSince = 0, now.UTC().Format("2006-01-02T15:04:05Z")
	}
	w.RulesUnread++
	w.RulesUnreadWhy = why
	res.Log = append(res.Log, fmt.Sprintf("%s の仕組みが働く repo かを確かめられない（%s。働かない repo に変わったと読まず、次に聞く巡で聞き直す。続けて %d 回目）", c.id, why, w.RulesUnread))
}

// RulesetLost は、GitHub から読んだ結果 rs から、repo が仕組みの働かない repo に変わったと読むか（純粋関数。guardLost）。
// 既定の branch と ruleset を読めて（Read）働かないときだけ真。読めない（権限・404・形が違う）巡は偽で、回し直さずに次に聞く巡で
// 聞き直す（読みが揺れるたびに同じ head で gate を回し直さない）。
func RulesetLost(rs gate.Reserve) bool {
	return rs.Read && !rs.Works
}

// ReserveGuarded は、gate の記録 g が、仕組みが働く repo として決めたものか（純粋関数）。repo が働かない repo に変わったら、
// この approve は回し直す（guardLost）。働かない repo では取り込みが打たれないので、列で待つ approve は回し直さないと動かない。
func ReserveGuarded(g gate.Record) bool {
	return g.ReserveUpdate
}

// RegateWatched は、決めたことのある merge の記録 w が、PR の head が動いたら gate を回し直す対象か（純粋関数）。
// approve か needs_human か behind（前の PR 待ち。ADR-0067 決めたこと 8）で、dispatcher がマージしておらず、判定した head が sha のとき。
func RegateWatched(w contract.Merging) bool {
	return (w.Decision == "approve" || w.Decision == "needs_human" || w.Decision == "behind") && w.Merged == "" && contract.IsSHA(w.Sha)
}

// HeadMoved は、聞いた PR の state と head が、gate の判定した head から動いた（まだ open の PR に push された）ことを示すか（純粋関数）。
// MERGED・CLOSED は見ない（オーナーのマージと閉じた PR は settle の道）。
func HeadMoved(w contract.Merging, state, head string) bool {
	return RegateWatched(w) && state == "OPEN" && contract.IsSHA(head) && head != w.Sha
}

func (c *ctx) closeGateQuestions(why string, res *contract.Merge) {
	gateQs, _, err := c.openQuestions()
	if err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の gate の問いを読めない: %v", c.id, err))
		return
	}
	for _, q := range gateQs {
		name := fmt.Sprintf("%s#%d", c.id, q.N)
		if err := c.closeQuestion(name, q.Status, why); err != nil {
			res.Log = append(res.Log, fmt.Sprintf("%s の gate の問い %s を閉じられない: %v", c.id, name, err))
		}
	}
}

// closeQuestion は問い name（一覧を読んだときの状態 status）を、open なら why と答えて受け取る。一覧を読んだあとに
// オーナーや Chief of Staff が答えていれば answer は断られるが、答えのある問いは受け取れるので、そのまま received に進む
// （オーナーの答えは上書きしない）。受け取れなければ誤りを返す（呼び手は次に打たれたときに閉じ直す）。
// 答えは command が事実を見て書くので、印は machine（ADR-0049 決めたこと 6）。
func (c *ctx) closeQuestion(name, status, why string) error {
	var answerErr error
	if status == "open" {
		_, answerErr = c.l.Run("", "answer", "--decided-by", "machine", "--", name, why)
	}
	if _, err := c.l.Run("", "received", name); err != nil {
		if answerErr != nil {
			return fmt.Errorf("%v（answer: %v）", err, answerErr)
		}
		return err
	}
	return nil
}

// closeStaleGateQuestions は、gate が今の head（head）で判定を決めたとき（wait と判定できないときを除く）、その判定より前の gate の問いを閉じる:
// 前の head の問い、前の review の行で出た今の head の問い（ADR-0083 決めたこと 8）、前の review の行で出たどの head の問いか読めない問い。
// 今の review の行で出た今の head の問い（needs_human の問い・取り込みで引き継いだ問い）と、行で出た読めない問い（片付けの失敗の問いなど）は残す。
// dispatcher がマージした課題の finish も、数える前にこれで閉じ直す
func (c *ctx) closeStaleGateQuestions(head string, res *contract.Merge) {
	gateQs, _, err := c.openQuestions()
	if err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の gate の問いを読めない: %v", c.id, err))
		return
	}
	carried := carriedFrom(c.l.Library(c.id), head)
	record := filepath.Join(c.l.Library(c.id), "gate", head+".json")
	rows, logErr := c.l.ReadLog()
	for _, q := range gateQs {
		old := c.questionHead(q.N)
		name := fmt.Sprintf("%s#%d", c.id, q.N)
		if old == "" {
			// gate が判定できずに出した問い（どの head の問いか読めない）は、課題が今の review の行に入るより前に出たもの（前の review の
			// 行で出た問い）だけを閉じる。時刻は秒までしか無いので、kanban の履歴の行の順で見る。今の review の行のあとに出た問い
			// （同じ行の gate が判定できなかった問い・マージのあとの片付けの失敗の問いなど）と、履歴を読めない問いは残す
			if logErr != nil || !askedBeforeLastReview(rows, c.id, q.N, q.Asked) {
				continue
			}
			why := fmt.Sprintf("gate が判定できずに出した問い。gate が今の head（%s）で決め直した（記録 %s）", short12(head), record)
			if err := c.closeQuestion(name, q.Status, why); err != nil {
				res.Log = append(res.Log, fmt.Sprintf("%s の gate の問い %s を閉じられない（次に打たれたときに閉じ直す）: %v", c.id, name, err))
				continue
			}
			res.Log = append(res.Log, fmt.Sprintf("%s の gate が判定できずに出した問い %s を閉じた: %s", c.id, name, why))
			continue
		}
		if old == head || old == carried {
			// 今の head（か、今の head の記録が取り込みの形で引き継いだ元の head。ADR-0068 決めたこと 8）の問いは、同じ review の行で
			// 出たものを今の問いとして残す。前の review の行で出たもの（担当が作業中に戻し、dispatcher が閉じる前に head を変えずに戻した）は、
			// gate がこの行で決め直したので閉じる（ADR-0083 決めたこと 3・8）。閉じないと、同じ head のまま approve に変わったとき問いが
			// 残ったまま dispatcher がマージし、片付けが問いで断られる。履歴を読めない問いは残す
			if logErr != nil || !askedBeforeLastReview(rows, c.id, q.N, q.Asked) {
				continue
			}
			why := fmt.Sprintf("担当が作業中に戻してからレビュー待ちに戻した。gate が今の head（%s）で決め直した（記録 %s）", short12(head), record)
			if err := c.closeQuestion(name, q.Status, why); err != nil {
				res.Log = append(res.Log, fmt.Sprintf("%s の gate の問い %s を閉じられない（次に打たれたときに閉じ直す）: %v", c.id, name, err))
				continue
			}
			res.Log = append(res.Log, fmt.Sprintf("%s の前の review の行で出た gate の問い %s を閉じた: %s", c.id, name, why))
			continue
		}
		why := fmt.Sprintf("PR の head が動いた（%s → %s）。gate が今の head で決め直した（記録 %s）", short12(old), short12(head), record)
		if err := c.closeQuestion(name, q.Status, why); err != nil {
			res.Log = append(res.Log, fmt.Sprintf("%s の gate の問い %s を閉じられない（次に打たれたときに閉じ直す）: %v", c.id, name, err))
			continue
		}
		res.Log = append(res.Log, fmt.Sprintf("%s の前の head（%s）の gate の問い %s を閉じた: %s", c.id, short12(old), name, why))
	}
}

// askedBeforeLastReview は、課題 id の問い n が出た行（status open）が、kanban の履歴で課題が最後に review に入った行より前か。
// review に入った行が無ければ偽（閉じない側に倒す）。問いの出た行が読めない（壊れた行・消えた行）ときは、問いを出した時刻 at
// （questions.yaml の asked）が review に入った行の時刻より前の秒なら真とする。同じ秒か、どちらかの時刻が読めなければ偽
// （今の review の行で出た問いを閉じない側に倒す）。
func askedBeforeLastReview(rows []ledger.Row, id string, n int, at string) bool {
	asked, review := -1, -1
	for i, r := range rows {
		if ledger.CanonID(r.ID) != id {
			continue
		}
		if q, ok := r.Change["question"].(float64); ok && int(q) == n && r.Change["status"] == "open" {
			asked = i
		} else if _, ok := r.Change["question"]; !ok && r.Change["status"] == "review" {
			review = i
		}
	}
	if review < 0 {
		return false
	}
	if asked >= 0 {
		return asked < review
	}
	q, err1 := time.Parse(time.RFC3339, at)
	r, err2 := time.Parse(time.RFC3339, rows[review].At)
	return err1 == nil && err2 == nil && q.Truncate(time.Second).Before(r.Truncate(time.Second))
}

// mergedGateHead は、dispatcher がマージした head（gate の記録の merged が true のもの）。その記録が課題の gate の記録のうち
// 時刻のいちばん新しいもの（同じ時刻のほかの記録も、読めない記録も無い）のときだけ返す。マージのあとにほかの head を gate が
// 判定していれば、その head の問いを前の head の問いと読まないよう空を返す（閉じ直さない側に倒す）。
func (c *ctx) mergedGateHead() string {
	files, err := fsglob.Glob(filepath.Join(c.l.Library(c.id), "gate", "*.json"))
	if err != nil {
		return "" // 記録の置き場が読めないのは、読めない記録と同じに扱う
	}
	var newest []gate.Record
	for _, f := range files {
		b, err := os.ReadFile(f)
		var g gate.Record
		if err != nil || json.Unmarshal(b, &g) != nil || !contract.IsSHA(g.Head) || filepath.Base(f) != g.Head+".json" || g.At == "" {
			return ""
		}
		switch {
		case len(newest) == 0 || g.At > newest[0].At:
			newest = []gate.Record{g}
		case g.At == newest[0].At:
			newest = append(newest, g)
		}
	}
	if len(newest) != 1 || !newest[0].Merged {
		return ""
	}
	return newest[0].Head
}

// openGateQuestionAt は、head を指す gate の問い（from: gate）が受け取られずに開いているか。読めなければ偽（問いを出し直す側に倒す）。
func (c *ctx) openGateQuestionAt(head string) bool {
	gateQs, _, err := c.openQuestions()
	if err != nil {
		return false
	}
	for _, q := range gateQs {
		if c.questionHead(q.N) == head {
			return true
		}
	}
	return false
}

// carriedFrom は、課題の資料置き場 lib の gate の記録のうち head のものが、取り込みの形の head で前の判定を引き継いだときの判定の元の
// head（記録の carried_from。ADR-0068 決めたこと 8）。記録が無い・読めない・引き継いでいなければ空。
func carriedFrom(lib, head string) string {
	if !contract.IsSHA(head) {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(lib, "gate", head+".json"))
	var g gate.Record
	if err != nil || json.Unmarshal(b, &g) != nil || g.Head != head || !contract.IsSHA(g.CarriedFrom) {
		return ""
	}
	return g.CarriedFrom
}

func prOpenHead(number, slug string) (state, head string, err error) {
	out, err := gh("pr", "view", number, "--repo", slug, "--json", "state,headRefOid")
	if err != nil {
		return "", "", err
	}
	var v struct {
		State      string `json:"state"`
		HeadRefOid string `json:"headRefOid"`
	}
	if json.Unmarshal([]byte(out), &v) != nil {
		return "", "", fmt.Errorf("gh pr view の返事が読めない")
	}
	return v.State, v.HeadRefOid, nil
}

func (c *ctx) gatedSince(head, since string) *gate.Record {
	if !contract.IsSHA(head) {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(c.l.Library(c.id), "gate", head+".json"))
	var g gate.Record
	if err != nil || json.Unmarshal(b, &g) != nil || g.Decision == "" || g.At < since {
		return nil
	}
	return &g
}

// gateResult は andon issue gate の出力のうち merge が読むもの（記録 contract.md §7。信じられる PR が無いときは decision・reasons だけ）。
type gateResult struct {
	Decision string `json:"decision"`
	Restack  bool   `json:"restack"` // 載せ替えを頼む直し（ADR-0067 決めたこと 12）
	// CarriedFrom は、取り込みの形の head で前の判定を引き継いだときの判定の元の head（ADR-0068 決めたこと 8）。
	// 引き継いだら、gate の問いを閉じず出し直さず、Chief of Staff への知らせ（通知 gate）も足さない
	CarriedFrom string `json:"carried_from"`
	// ReserveUpdate は、gate が仕組みの働く repo として判定したか（ADR-0068 決めたこと 4）。働く repo では、遅れた PR を
	// GitHub がマージさせないので、dispatcher は列で取り込みを待ってからマージする（決めたこと 9）
	ReserveUpdate bool     `json:"reserve_update"`
	Reasons       []string `json:"reasons"`
	Head          string   `json:"head"`
	Tier          string   `json:"tier"`
	PR            string   `json:"pr"`
	Delegation    struct {
		Merge string `json:"merge"`
		OK    bool   `json:"ok"`
	} `json:"delegation"`
}

func (c *ctx) autoMerge(rows []ledger.Row, delegated bool) bool {
	return ledger.SettingsOf(c.issue).Merge == "auto" && c.l.Trusted(rows, c.issue, "merge") && delegated
}

// decidedApprove は、記録が消えたときに引き継ぐ gate の記録 g の approve を、決め終えた approve と読めるか。
// マージに進んでまだマージしていない approve は、マージの直前に regate を返した回と見分けられないので、row より後に
// その approve の gate の問いが出ているときだけ決め終えたと読む。
func (c *ctx) decidedApprove(rows []ledger.Row, row int, g *gate.Record) bool {
	return !c.approveAwaitsMerge(rows, g) || c.gateAskedAbout(rows[row:], g)
}

func (c *ctx) approveAwaitsMerge(rows []ledger.Row, g *gate.Record) bool {
	return !g.Merged && c.autoMerge(rows, g.Delegation.OK)
}

func (c *ctx) gateAskedAbout(rows []ledger.Row, g *gate.Record) bool {
	for _, r := range rows {
		n, ok := r.Change["question"].(float64)
		if r.ID != c.id || !ok || r.Change["status"] != "open" {
			continue
		}
		if head, fromGate := c.gateQuestionHead(int(n)); fromGate && questionAboutRecord(head, g) {
			return true
		}
	}
	return false
}

// gateQuestionHead は問い n が gate の出した問いか（読めなければ gate の問いでないと読む）と、どの head について出たか（読めなければ空）。
func (c *ctx) gateQuestionHead(n int) (string, bool) {
	b, err := os.ReadFile(filepath.Join(c.l.Library(c.id), "questions", strconv.Itoa(n)+".json"))
	var q struct {
		From  string   `json:"from"`
		Facts []string `json:"facts"`
	}
	if err != nil || json.Unmarshal(b, &q) != nil || q.From != "gate" {
		return "", false
	}
	return gate.QuestionHead(q.Facts), true
}

// questionAboutRecord は、head についての gate の問いが記録 g の問いか。どの head か読めない問いと、g が取り込みで引き継いだ元の head の問いも g の問いと読む。
func questionAboutRecord(head string, g *gate.Record) bool {
	return head == g.Head || head == "" || head == g.CarriedFrom
}

func (c *ctx) stillWaiting(rows []ledger.Row, pr, waited string, now time.Time) bool {
	owner, name, number, ok := contract.ParsePR(pr)
	if !ok {
		return false
	}
	head, checks, err := gate.ReadChecks(number, owner+"/"+name)
	if err != nil || head != waited {
		return false
	}
	switch checks.State {
	case "pending":
		return true
	case "none":
		table, _, err := gate.LoadTable(pkgHome(), delegate.Workspace())
		// 取り込みの形の head は、gate がその head を初めて見た時刻からも数える（gate と同じ時計。ADR-0068 決めたこと 8）
		return err == nil && !gate.ChecksOverdueAt(rows, c.id, c.l.Library(c.id), head, now.UTC(), *table.GitHubChecksWait)
	}
	return false
}

func (c *ctx) sendFix(gr gateResult, record string, res *contract.Merge) {
	agent := c.issue.Str("agent")
	if agent == "" {
		res.Log = append(res.Log, fmt.Sprintf("%s の gate が fix だが担当（agent）がいない（Chief of Staff に届ける）", c.id))
		c.markGate(res, func(d *contract.GateDetail) { d.NoAgent = true })
		return
	}
	msg := fmt.Sprintf("%s（%s）: gate が fix を返した。理由: %s。", c.id, short(c.issue.Str("title")), strings.Join(gr.Reasons, "／"))
	if record != "" {
		msg += "記録は " + record + "。"
	}
	if _, carried := gate.SeenAt(c.l.Library(c.id), gr.Head); carried && !gr.Restack {
		// 取り込みの形の head で差し戻した（ADR-0068 決めたこと 12・14）: 手元の branch は origin より取り込みの 1 commit 遅れている
		msg += "PR の branch には既定の branch を取り込んだ merge commit が載っている。直す前に git pull --ff-only で branch の先を受ける。"
	}
	if gr.Restack {
		// 載せ替えの直し（ADR-0067 決めたこと 12・13）: 検査やレビューより先に、自分の commit を既定の branch の先へ移す
		msg += "kanban start で doing に戻して andon issue restack で既定の branch の先へ載せ替え、検査を通して andon issue review-request（レビューが引き継がれないとき）か andon issue submit からやり直す。"
	} else {
		msg += "kanban start で doing に戻して直し、push して andon issue review-request（レビューが要るとき）か andon issue submit からやり直す。"
	}
	// 先頭に送り手の印を置く（端末の外から送るので hc の包みが付かない。spawn.Mark）
	if out, err := exec.Command("hc", "send", agent, spawn.Mark(spawn.FromGate, msg)).CombinedOutput(); err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の担当 %s に fix を送れない（Chief of Staff に届ける）: %v %s", c.id, agent, err, firstLine(string(out))))
		c.markGate(res, func(d *contract.GateDetail) { d.Unsent = agent })
	}
}

func (c *ctx) markGate(res *contract.Merge, mark func(*contract.GateDetail)) {
	for i := len(res.Notify) - 1; i >= 0; i-- {
		if res.Notify[i].Kind == "gate" {
			if d, ok := res.Notify[i].Detail.(contract.GateDetail); ok {
				mark(&d)
				res.Notify[i].Detail = d
			}
			return
		}
	}
	res.Notify = append(res.Notify, contract.Notice{Kind: "report", Detail: contract.ReportDetail{Report: filepath.Join(c.l.Dir, "issues", c.id, "report.md")}})
}

// approveNext は approve のあと、呼び手が merge の記録に何を書くか。
type approveNext int

const (
	approveDone   approveNext = iota // マージした・問いにした・dispatcher がマージしない（判定を記録に書く）
	approveRegate                    // いまはマージしない。次に打ったとき gate から回し直す
	approveQueued                    // 既定の branch より遅れている。列で取り込みを待つ（ADR-0068 決めたこと 9）
)

func (c *ctx) approve(rep *contract.Report, gr gateResult, record string, w *contract.Merging, res *contract.Merge, stderr io.Writer) approveNext {
	if !res.Auto {
		return approveDone
	}
	logf := func(format string, a ...any) { res.Log = append(res.Log, c.id+" "+fmt.Sprintf(format, a...)) }
	stop := func(why string) {
		logf("をマージしない: %s", why)
		c.askGate(res, contract.Question{
			Kind: "irreversible", Question: fmt.Sprintf("%s（%s）は gate が approve したが、dispatcher がマージできなかった。オーナーがマージするか", c.id, short(c.issue.Str("title"))),
			Facts: []string{why, "PR " + rep.PR, gate.RecordFact(record)}, From: "gate",
			Options: []contract.Option{{Label: "オーナーが PR を読んでマージする", Pick: ptr(true)}, {Label: "Chief of Staff が原因を直してから回し直す"}}})
	}
	table, warn, err := gate.LoadTable(pkgHome(), delegate.Workspace())
	if err != nil {
		stop("条件表が読めない: " + err.Error())
		return approveDone
	}
	if warn != "" {
		res.Log = append(res.Log, warn)
	}
	repo := c.issue.Str("repo")
	method := table.Repos[repo].Merge
	if method == "" {
		stop(fmt.Sprintf("条件表の repos.%s.merge（マージの方式）が無い", repo))
		return approveDone
	}
	owner, name, number, ok := contract.ParsePR(gr.PR)
	switch {
	case !ok || !contract.IsSHA(gr.Head):
		stop("gate の記録の pr・head が読めない")
		return approveDone
	case gr.PR != rep.PR:
		stop(fmt.Sprintf("gate が判定した PR（%s）と report.json の pr（%s）が違う", gr.PR, rep.PR))
		return approveDone
	case "github.com/"+owner+"/"+name != repo:
		stop(fmt.Sprintf("gate が判定した PR の repo が issue.yaml の repo（%s）と違う", repo))
		return approveDone
	}
	slug := owner + "/" + name
	if ok, why := c.stillAuthorized(gr, rep); !ok {
		logf("をいまはマージしない（次に打ったとき gate から回し直す）: %s", why)
		return approveRegate
	}
	nowHead, checks, base, err := gate.ReadChecksBranch(number, slug)
	if err != nil {
		logf("をいまはマージしない（次に打ったとき gate から回し直す）: %v", err)
		return approveRegate
	}
	if ok, why := ChecksStill(gr.Head, nowHead, checks, table.Repos[repo].GitHubChecks == "optional"); !ok {
		logf("をいまはマージしない（次に打ったとき gate から回し直す）: %s", why)
		return approveRegate
	}
	// 仕組みが働く repo では、遅れた PR の gh pr merge を GitHub が断る。打たずに列で取り込みを待ち、取り込んだ head を gate が
	// 判定し直してからマージする（ADR-0068 決めたこと 9）。働くかは、いま回した gate の判定のとおりに読む
	if gr.ReserveUpdate {
		behind, err := gate.ReadBehind(slug, gr.Head, base)
		if err != nil {
			logf("をいまはマージしない（次に打ったとき gate から回し直す）: 既定の branch（%s）より遅れているかを読めない: %v", base, err)
			return approveRegate
		}
		if behind {
			logf("をいまはマージしない: PR が既定の branch（%s）より遅れている。列で取り込みを待ち、取り込んだ head を gate が判定し直してからマージする（ADR-0068 決めたこと 9）", base)
			return approveQueued
		}
	}
	if _, err := gh("pr", "merge", number, "--repo", slug, "--"+method, "--match-head-commit", gr.Head); err != nil {
		// オーナーが先にマージしていた（gate が判定した head のまま MERGED）なら誤報の問いを出さず、オーナーがマージしたときの道（§2.7）へ渡す。
		// 同じ巡の andon issue settle が片付ける。gate の記録の merged は書かない（dispatcher がマージした印）
		out, verr := ghReread("pr", "view", number, "--repo", slug, "--json", "state,mergeCommit,headRefOid")
		if sha, ok := MergedBefore(out, gr.Head); verr == nil && ok {
			logf("の PR %s は gh pr merge の前に同じ head でマージされていた（%s）。問いを出さずオーナーのマージとして片付ける", rep.PR, short12(sha))
			return approveDone
		}
		// 判定し直しと gh pr merge の間に既定の branch がまた動いた: 断りの文を読まずに、読み直した PR が同じ head のまま開いていて
		// 遅れていれば、問いにせず列に戻して取り込みからやり直す（ADR-0068 決めたこと 9）。読めなければ今までどおりに進む
		if verr == nil && gr.ReserveUpdate && OpenAt(out, gr.Head) {
			if behind, berr := gate.ReadBehind(slug, gr.Head, base); berr == nil && behind {
				logf("をいまはマージしない: gh pr merge が通らず、読み直した PR は既定の branch（%s）より遅れている。問いにせず、列で取り込みからやり直す（ADR-0068 決めたこと 9）: %v", base, err)
				return approveQueued
			}
		}
		if RetryMerge(err.Error(), w.Retries) {
			w.Retries++
			why := "base が動いて"
			if strings.Contains(err.Error(), policyProhibits) {
				why = "必須の check がまだ揃わず"
			}
			logf("をいまはマージしない（次に打ったとき gate から回し直して打ち直す。%d/%d 回）: %s gh pr merge が通らなかった: %v", w.Retries, mergeRetries, why, err)
			return approveRegate
		}
		stop("gh pr merge に失敗: " + err.Error())
		return approveDone
	}
	// gh pr merge は通った。読み直しの gh pr view が一時に落ちただけで問いにしない（ghReread が読み直す）。MERGED を確かめずに片付けない
	out, err := ghReread("pr", "view", number, "--repo", slug, "--json", "state,mergeCommit")
	var view struct {
		State       string `json:"state"`
		MergeCommit struct {
			Oid string `json:"oid"`
		} `json:"mergeCommit"`
	}
	if err != nil {
		stop(fmt.Sprintf("マージを打ったが PR を読み直せない（%d 回）: %v", ghRereads, err))
		return approveDone
	}
	if json.Unmarshal([]byte(out), &view) != nil || view.State != "MERGED" || !contract.IsSHA(view.MergeCommit.Oid) {
		stop(fmt.Sprintf("マージを打ったが PR が MERGED にならない（%s）", view.State))
		return approveDone
	}
	w.Merged = view.MergeCommit.Oid
	if err := markMerged(record); err != nil {
		logf("の gate の記録に merged を書けない: %v", err)
	}
	logf("の PR %s をマージした（%s）", rep.PR, short12(view.MergeCommit.Oid))
	if why := c.finishHoldingIssueLock(stderr); why != "" {
		c.askGate(res, contract.Question{
			Kind: "irreversible", Question: fmt.Sprintf("%s（%s）はマージしたが片付けに失敗した。Chief of Staff が片付けるか", c.id, short(c.issue.Str("title"))),
			Facts: []string{why, "PR " + rep.PR}, From: "gate",
			Options: []contract.Option{{Label: "Chief of Staff が理由を読んで andon issue finish する", Pick: ptr(true)}, {Label: "オーナーが片付ける"}}})
	}
	res.Notify = append(res.Notify, contract.Notice{Kind: "merged", Detail: contract.MergedDetail{PR: rep.PR, Sha: view.MergeCommit.Oid}})
	return approveDone
}

func (c *ctx) finishHoldingIssueLock(stderr io.Writer) string {
	if err := allowed("finish", c.id, c.issue.Str("status")); err != nil {
		return err.Error()
	}
	if err := c.finishAfter(stderr, true); err != nil {
		return err.Error()
	}
	c.writeBack(stderr) // done になってから。書けなくても finish は戻さない（ADR-0011 決めたこと 15）
	return ""
}

func (c *ctx) askGate(res *contract.Merge, q contract.Question) int {
	b, _ := json.Marshal(q) //nolint:errcheck // contract.Question は文字列・数・その並びだけの struct で、JSON 化は誤りにならない
	var out bytes.Buffer
	if err := c.ask(bytes.NewReader(b), &out, "-"); err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の問いを出せない: %v", c.id, err))
		return 0
	}
	m := askedRe.FindStringSubmatch(strings.TrimSpace(out.String()))
	if m == nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の問いの番号が読めない: %q", c.id, out.String()))
		return 0
	}
	var n int
	fmt.Sscan(m[1], &n) //nolint:errcheck // askedRe が 1 から始まる数字だけを取る
	res.Notify = append(res.Notify, contract.Notice{Kind: "asked", Detail: contract.AskedDetail{N: n, Kind: q.Kind, Question: q.Question}})
	return n
}

// closeIfReturned は、gate が判定した review の行（rows[row-1]）のあとに課題が review へ入り直してから、その判定の問い n が出て
// いれば（判定から問いを置くまでの間に、担当が作業中へ戻して review へ戻した。kanban の CLI は andon の課題の鍵を取らない）、
// 問いをすぐ閉じて通知 asked を取り下げる（ADR-0083 決めたこと 3・8）。閉じないと、問いは新しい行の問いに見え、gate が新しい行で
// 決め直したとき閉じずに同じ head の問いが 2 つ開くか、approve のとき問いが残ったままマージする。作業中のまま（review へ戻って
// いない）なら、settle が閉じる（決めたこと 4）。履歴を読めなければ残す。閉じられなければ次に gate が新しい行で決めたとき閉じる
func (c *ctx) closeIfReturned(row, n int, record string, res *contract.Merge) {
	rows, err := c.l.ReadLog()
	if err != nil || row < 1 || row > len(rows) {
		return
	}
	again := false
	for _, r := range rows[row:] {
		if ledger.CanonID(r.ID) != c.id {
			continue
		}
		q, isQ := r.Change["question"].(float64)
		if _, ok := r.Change["question"]; !ok && r.Change["status"] == "review" {
			again = true
		} else if isQ && int(q) == n && r.Change["status"] == "open" {
			break
		}
	}
	if !again {
		return
	}
	name := fmt.Sprintf("%s#%d", c.id, n)
	why := fmt.Sprintf("担当が作業中に戻してからレビュー待ちに戻した。前の review の行の判定の問いなので、gate が今の行で決め直す（記録 %s）", record)
	if err := c.closeQuestion(name, "open", why); err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の gate の問い %s を閉じられない（gate が今の行で決めたときに閉じる）: %v", c.id, name, err))
		return
	}
	res.Notify = slices.DeleteFunc(res.Notify, func(x contract.Notice) bool {
		d, ok := x.Detail.(contract.AskedDetail)
		return x.Kind == "asked" && ok && d.N == n
	})
	res.Log = append(res.Log, fmt.Sprintf("%s は gate の判定のあとに review へ入り直したので、前の行の判定の問い %s を閉じた: %s", c.id, name, why))
}

// stillAuthorized はマージの直前に課題と履歴と委譲を読み直し、gate のときの認可がまだ効いているか。
// 委譲の merge は、gate と同じに課題ごとの値（名指しの grant を含む。担当が one_way を申告していれば名指しを読まない）で読む。
// gate のあとに名指しが取り消されるか期限が切れれば、値が gate のときと違って断る（ADR-0041 決めたこと 6）。
func (c *ctx) stillAuthorized(gr gateResult, rep *contract.Report) (bool, string) {
	now, err := c.l.Show(c.id)
	if err != nil {
		return false, "課題を読み直せない: " + err.Error()
	}
	rows, logErr := c.l.ReadLog()
	trusted := c.l.Trusted(rows, now, "merge") && c.l.Trusted(rows, now, "review") && c.l.Trusted(rows, now, "must_fix")
	merge, _ := gate.Delegated(delegate.Read(delegate.Workspace(), c.l.Slug, time.Now().UTC().Format("2006-01-02")), c.id, rep)
	hold, held, err := c.l.Hold(rows, logErr, now)
	if err != nil {
		hold, held = "（読めない: "+err.Error()+"）", true
	}
	return Authorized(ledger.SettingsOf(c.issue), ledger.SettingsOf(now), now.Str("status"), trusted, gr.Delegation.Merge, merge, gr.Tier, hold, held)
}

// Authorized は、gate のときの事実（before・gateMerge）とマージ直前に読み直した事実（now・status・trusted・nowMerge・止め）から、
// dispatcher の道でマージしてよいかを決める（純粋関数）。どれか1つでも変わっていれば、いまはマージしない。
// 止めている（held。理由の課題 hold）ならマージしない（ADR-0056 決めたこと 9。gate のあとに kanban set で直に止められたとき）。
func Authorized(before, now ledger.Settings, status string, trusted bool, gateMerge, nowMerge, tier, hold string, held bool) (bool, string) {
	switch {
	case held:
		return false, fmt.Sprintf("Chief of Staff が PR を止めた（理由の課題 %s）", hold)
	case status != "review":
		return false, fmt.Sprintf("課題が review でなくなった（%s）", status)
	case now != before:
		return false, "issue.yaml の予約キーが gate のあとに変わった"
	case now.Merge != "auto" || !trusted:
		return false, "merge: auto でない、または予約キーを最後に書いたのが Chief of Staff でない"
	case nowMerge != gateMerge:
		return false, fmt.Sprintf("委譲の merge が gate のあとに変わった（%s → %s）", gateMerge, nowMerge)
	case !gate.Within(tier, nowMerge):
		return false, fmt.Sprintf("delegation: merge=%s < tier %s", nowMerge, tier)
	}
	return true, ""
}

// ChecksStill は、マージの直前に読み直した PR の head と GitHub の checks で、まだマージしてよいか（純粋関数）。
// head が gate の判定した head と違う（gate のあとに push された）か、checks が通す状態でなければマージしない。
func ChecksStill(gateHead, nowHead string, checks gate.GitHubChecks, optional bool) (bool, string) {
	switch {
	case nowHead != gateHead:
		return false, fmt.Sprintf("PR の head が gate のあとに動いた（%s → %s）", short12(gateHead), short12(nowHead))
	case !checks.Passed(optional):
		return false, fmt.Sprintf("GitHub の checks が gate のあとに変わった（%s: %s）", checks.State, strings.Join(checks.Names, ", "))
	}
	return true, ""
}

// baseModified は、ほかの PR のマージと重なって base が動いたときに gh pr merge が返す文。
// head が動いたときの文（Head branch was modified. …）や衝突の文には当たらない。
const baseModified = "Base branch was modified. Review and try the merge again"

// policyProhibits は、PR の mergeStateStatus が BLOCKED のとき gh pr merge が要求を送らずに返す文。
// 必須の check（andon/gate）を書いた直後は、GitHub の側の計算が追いつかず BLOCKED のままのことがある（ADR-0056 決めたこと 12）。
const policyProhibits = "the base branch policy prohibits the merge"

const mergeRetries = 3

// RetryMerge は、gh pr merge の失敗 failure を、次に打ったとき gate から照合し直して打ち直すか（純粋関数）。
// base が動いた失敗と、必須の check で断られた失敗（policyProhibits）だけで、打ち直した回数 retries が上限に届いていないときだけ。
// 回し直しでは、印は既に緑なので gate は書き直さない（ADR-0056 決めたこと 3・12）。
func RetryMerge(failure string, retries int) bool {
	return retries < mergeRetries && (strings.Contains(failure, baseModified) || strings.Contains(failure, policyProhibits))
}

// GateFailedQuestion は、gate が判定できなかった（終了コードが決まった値でない）ときにオーナーへ出す問い。
// 印が無いと必須の check でオーナーもマージできないので、先頭（推奨）は Chief of Staff が原因を直して回し直すこと（ADR-0056 決めたこと 14）。
func GateFailedQuestion(id, title, why string) contract.Question {
	return contract.Question{
		Kind: "irreversible", Question: fmt.Sprintf("%s（%s）の gate が判定できなかった。どう進めるか", id, short(title)),
		Facts: []string{why}, From: "gate",
		Options: []contract.Option{{Label: "Chief of Staff が原因を直してから回し直す", Pick: ptr(true)}, {Label: "オーナーが PR を読んでマージを決める"}}}
}

// MergedBefore は、gh pr merge が失敗したあとに読み直した PR（gh pr view --json state,mergeCommit,headRefOid の返事）が、
// gate の判定した head のまま、もうマージされていたか（純粋関数。dispatcher.md §7.2 #5）。そうならマージの commit を返す。
// MERGED でない・head が違う・返事が読めないときは false（今までどおり問いにする）。
func MergedBefore(view, gateHead string) (string, bool) {
	var v struct {
		State       string `json:"state"`
		HeadRefOid  string `json:"headRefOid"`
		MergeCommit *struct {
			Oid string `json:"oid"`
		} `json:"mergeCommit"`
	}
	if json.Unmarshal([]byte(view), &v) != nil || v.State != "MERGED" || !contract.IsSHA(gateHead) || v.HeadRefOid != gateHead ||
		v.MergeCommit == nil || !contract.IsSHA(v.MergeCommit.Oid) {
		return "", false
	}
	return v.MergeCommit.Oid, true
}

// OpenAt は、gh pr merge が失敗したあとに読み直した PR（gh pr view --json state,mergeCommit,headRefOid の返事）が、まだ開いていて
// head が gate の判定した head のままか（純粋関数）。そうなら、断られた理由を遅れで読み直す（ADR-0068 決めたこと 9）。
// 返事が読めない・閉じた・マージされた・head が動いたときは false（今までどおり打ち直すか問いにする）。
func OpenAt(view, gateHead string) bool {
	var v struct {
		State      string `json:"state"`
		HeadRefOid string `json:"headRefOid"`
	}
	return json.Unmarshal([]byte(view), &v) == nil && v.State == "OPEN" && contract.IsSHA(gateHead) && v.HeadRefOid == gateHead
}

// markMerged は gate の記録の merged を true にする（dispatcher の道でマージした印。settle が読む。contract.md §7）。
func markMerged(record string) error {
	b, err := os.ReadFile(record)
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	m["merged"] = true
	return contract.Write(record, contract.SchemaGate, m)
}

// ghRereads は、マージの前後に PR を読み直す gh pr view を、一時の失敗（502 など）で打ち直す回数の上限（初めの1回を含む）。
// 間は ghRereadWait。読めなければ最後の失敗を返し、呼び手は今までどおり問いにする（dispatcher.md §7.2 #5）。
const (
	ghRereads    = 3
	ghRereadWait = 2 * time.Second
)

// ghReread は gh を打ち、失敗したら ghRereadWait おいて ghRereads 回まで打ち直す（読むだけの gh pr view に使う）。
func ghReread(args ...string) (string, error) {
	out, err := gh(args...)
	for i := 1; i < ghRereads && err != nil; i++ {
		time.Sleep(ghRereadWait)
		out, err = gh(args...)
	}
	return out, err
}

func gh(args ...string) (string, error) {
	cmd := exec.Command("gh", args...)
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return string(out), gate.GHFailed(args[0]+" "+args[1], err, errb.String(), firstLine(errb.String()))
	}
	return string(out), nil
}

func pkgHome() string {
	if h := os.Getenv("ANDON_HOME"); h != "" {
		return h
	}
	return "/opt/andon"
}

func ptr[T any](v T) *T { return &v }

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func short12(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}

// CarryFixedFact は、取り込んだ head の検査が落ちて担当が直したあとの gate の問いに足す 1 文（ADR-0068 決めたこと 12）。
const CarryFixedFact = "予約のあと、main を取り込んだ検査が落ちたので担当が直した"

// fixedAfterCarry は、gate が最後に差し戻した（fix の）判定が、取り込みの形の head（gate/<head>.seen がある）についてのもので、
// 今の head がそれと違う（担当が直した）か。gate の記録が読めなければ偽。
func (c *ctx) fixedAfterCarry(head string) bool {
	lib := c.l.Library(c.id)
	paths, err := fsglob.Glob(filepath.Join(lib, "gate", "*.json"))
	if err != nil {
		return false
	}
	var last *gate.Record
	for _, p := range paths {
		b, err := os.ReadFile(p)
		var g gate.Record
		if err != nil || json.Unmarshal(b, &g) != nil || g.Decision != "fix" || !contract.IsSHA(g.Head) {
			continue
		}
		if last == nil || g.At > last.At {
			last = &g
		}
	}
	if last == nil || last.Head == head {
		return false
	}
	_, carried := gate.SeenAt(lib, last.Head)
	return carried
}
