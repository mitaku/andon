package issue

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/dispatcher"
	"andon/internal/gate"
	"andon/internal/ledger"
)

// prPoll は同じ PR を GitHub に聞く間隔（dispatcher は doing・review の課題がある間は5秒ごとに打つので、gh の上限を食わない。dispatcher.md §2.7）。
const prPoll = time.Minute

// settleOn は settle が PR を見る課題の status（doing のうちにオーナーがマージした PR も片付ける。dispatcher.md §2.7）。
var settleOn = []string{"review", "doing"}

// settlePath は settle の記録（~/.local/state/andon/dispatcher/<slug>.settle.json。書き手は andon issue settle だけ。ADR-0017 決めたこと 5）。
func settlePath(slug string) string {
	return dispatcher.SettlePath(slug)
}

// settle は andon issue settle: review か doing の課題の PR をオーナーがマージしたかを見て、マージしていたら dispatcher がマージしたときと
// 同じ道（gate の問いを閉じて finish）で片付ける。マージはしない。積む通知は stdout の JSON で返す（積むのは dispatcher）。
// 2回打っても同じ結果になるよう、聞いた時刻・MERGED／CLOSED・知らせた理由を自分の記録に持つ（dispatcher.md §2.7）。
//
//	MERGED（gate の記録の merged が true）   → dispatcher がマージした。何もしない（approve の道が片付ける）
//	MERGED                                   → gate の問い（from: gate）を「オーナーがマージした」と閉じて finish、通知 merged（by: person）
//	MERGED で gate の外の問いが開いている     → 片付けずに通知 merged（held）。同じ理由では二度知らせない
//	CLOSED                                   → 片付けない。通知 closed を閉じるたびに1回。開き直されうるので聞き続ける
//	MERGED で base が既定の branch でない      → 片付けずに通知 merged（held）。main に入っていない（ADR-0067 決めたこと 15）
//
// doing の課題（担当が働いているうちにオーナーがマージした）も同じ道で片付ける。受け取られていない問い・commit していない変更が
// あれば片付けずに held で知らせる（finish の拒みを越えない）。
func (c *ctx) settle(stdout, stderr io.Writer, now time.Time) error {
	path := settlePath(c.l.Slug)
	rec := map[string]contract.Settled{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &rec); err != nil {
			return fail("settle の記録が読めない（%s）: %v", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := forgetOthers(c, rec, settleOn...); err != nil {
		return err
	}
	res := contract.Settle{Issue: c.id, State: "skip", Notify: []contract.Notice{}}
	w, err := c.settleOne(rec[c.id], rec, &res, stderr, now)
	if w == nil {
		delete(rec, c.id)
	} else {
		rec[c.id] = *w
	}
	if w == nil || w.State != "" {
		// 開いていない PR（マージされた・閉じた）と、見なくなった課題の予約の控えは消す（閉じると GitHub が予約を外す。A-0646 の実測）
		c.dropReservedNote(&res)
	}
	if err2 := os.MkdirAll(filepath.Dir(path), 0o755); err2 != nil {
		return err2
	}
	if err2 := contract.WriteState(path, rec); err2 != nil {
		return fail("settle の記録を書けない: %v", err2)
	}
	if err != nil {
		return err
	}
	_, err = stdout.Write(contract.Marshal(res))
	return err
}

func (c *ctx) settleOne(w contract.Settled, rec map[string]contract.Settled, res *contract.Settle, stderr io.Writer, now time.Time) (*contract.Settled, error) {
	if !slices.Contains(settleOn, c.issue.Str("status")) {
		return nil, nil
	}
	rep, err := c.previous()
	if err != nil || rep == nil || rep.PR == "" {
		return nil, err
	}
	owner, name, number, ok := contract.ParsePR(rep.PR)
	if !ok || "github.com/"+owner+"/"+name != c.issue.Str("repo") {
		return nil, nil
	}
	if w.PR != rep.PR || w.Commit != rep.Commit {
		w = contract.Settled{PR: rep.PR, Commit: rep.Commit}
	}
	// Chief Engineer の課題は、doing の間（オーナーと話している途中）は片付けず、閉じたことも知らせない。PR の印だけを揃え、
	// マージされていれば記録して、review に入ったときに片付ける（dispatcher.md §2.7・ADR-0056 決めたこと 6）
	engineerDoing := c.issue.Str("profile") == "chief-engineer" && c.issue.Str("status") == "doing"
	res.State = "watching"
	if w.State != "MERGED" {
		if w.State == "CLOSED" {
			res.State = "closed"
		}
		if at, err := time.Parse("2006-01-02T15:04:05Z", w.At); err == nil && now.Sub(at) < prPoll {
			return &w, nil
		}
		w.At = now.UTC().Format("2006-01-02T15:04:05Z")
		v, err := prState(number, owner+"/"+name)
		if err != nil {
			return &w, fail("%s の PR の状態が読めない（次に打ったとき聞き直す）: %v", c.id, err)
		}
		state, head, sha, mark := v.State, v.Head, v.Sha, v.Mark
		// この課題の PR でない（ほかの課題の PR か fork の PR が、この直しより前の report.json に入っていた）なら、マージされていても
		// この課題を片付けない（ほかの課題のマージを、この課題の結果と手直しの記録に混ぜない）。理由はログに1度だけ書き、見続ける
		if branch := c.issue.Str("branch"); branch != "" && state == "MERGED" && (v.Branch != branch || v.Cross) {
			why := fmt.Sprintf("%s の report.json の PR %s はこの課題の PR でない（PR の branch %s・課題の branch %s・fork %t）。マージされているが片付けない", c.id, rep.PR, v.Branch, branch, v.Cross)
			if w.Held != why {
				res.Log = append(res.Log, why)
				w.Held = why
			}
			return &w, nil
		}
		if state != "OPEN" {
			w.Queue = nil // 列にいるのは開いている PR だけ
		}
		switch state {
		case "MERGED":
			w.State, w.Head, w.Sha = state, head, sha
			// 既定の branch でない base（積んだ PR を前の課題の branch へ）へのマージは main に入っていない。片付けず、
			// 後ろの課題を起動できるようにしない（ADR-0067 決めたこと 15）。既定の branch が読めなければ次に打ったとき聞き直す
			def, err := defaultBranchOf(owner + "/" + name)
			if err != nil {
				w.State, w.Head, w.Sha = "", "", ""
				return &w, fail("%s の PR の向き先と比べる既定の branch が読めない（次に打ったとき聞き直す）: %v", c.id, err)
			}
			if v.Base != def {
				w.Base = v.Base
			}
			w.BaseOK = true
		case "CLOSED":
			if engineerDoing {
				break
			}
			if w.State != "CLOSED" {
				res.Notify = append(res.Notify, contract.Notice{Kind: "closed", Detail: contract.ClosedDetail{PR: rep.PR}})
			}
			w.State = state
			res.State = "closed"
		case "OPEN":
			w.State = ""
			res.State = "watching"
			c.alignMark(owner+"/"+name, head, v.Base, mark, res)
			c.guardQueue(owner+"/"+name, number, v, &w, rec, res, now)
		}
		// 作業中に戻った課題の gate の問いは、印を赤に揃えるのと同じ読みで閉じる（ADR-0083 決めたこと 3・4）。PR が閉じていても閉じる。
		// マージされた PR の問い（dispatcher がマージしたあとの片付けの失敗の問い）は閉じない
		if (state == "OPEN" || state == "CLOSED") && c.issue.Str("status") == "doing" {
			c.closeDoingGateQuestions(res)
		}
	}
	if w.State != "MERGED" || engineerDoing {
		return &w, nil
	}
	if !w.BaseOK {
		// 前のバージョンが MERGED と書いた記録は向き先を比べていない。片付ける前に 1 度だけ比べ直す（既定の branch でない base への
		// マージを片付けない。ADR-0067 決めたこと 15）。読めなければ 1 分おいて聞き直す
		if at, err := time.Parse("2006-01-02T15:04:05Z", w.At); err == nil && now.Sub(at) < prPoll {
			return &w, nil
		}
		w.At = now.UTC().Format("2006-01-02T15:04:05Z")
		v, err := prState(number, owner+"/"+name)
		if err != nil {
			return &w, fail("%s の PR の向き先が読めない（次に打ったとき聞き直す）: %v", c.id, err)
		}
		def, err := defaultBranchOf(owner + "/" + name)
		if err != nil {
			return &w, fail("%s の PR の向き先と比べる既定の branch が読めない（次に打ったとき聞き直す）: %v", c.id, err)
		}
		if v.Base != def {
			w.Base = v.Base
		}
		w.BaseOK = true
	}
	if w.Base != "" {
		why := fmt.Sprintf("PR が既定の branch でない base（%s）にマージされた。main に入っていないので片付けない（Chief of Staff が、前の課題の PR にまとめて進めるかを決め、入ったら andon issue finish で片付ける）", w.Base)
		res.State = "held"
		if why != w.Held {
			res.Notify = append(res.Notify, contract.Notice{Kind: "merged", Detail: contract.MergedDetail{PR: w.PR, Sha: w.Sha, By: "person", Held: why}})
			w.Held = why
		}
		return &w, nil
	}
	// dispatcher が自分でマージした PR は gate の記録の merged が true（dispatcher の控えは読まない。ADR-0017 決めたこと 5 の (d)）
	if mergedByGate(filepath.Join(c.l.Library(c.id), "gate", w.Head+".json")) {
		res.State = "auto"
		return &w, nil
	}
	if why := c.closeAndFinish(w.PR, stderr); why != "" {
		res.State = "held"
		if why != readOld(w.Held) {
			res.Notify = append(res.Notify, contract.Notice{Kind: "merged", Detail: contract.MergedDetail{PR: w.PR, Sha: w.Sha, By: "person", Held: why}})
			w.Held = why
		}
		return &w, nil
	}
	res.State = "finished"
	res.Notify = append(res.Notify, contract.Notice{Kind: "merged", Detail: contract.MergedDetail{PR: w.PR, Sha: w.Sha, By: "person"}})
	return nil, nil
}

// oldWords は、2026-11-20 までの文が使っていた語と、それに替えた語（ADR-0040 決めたこと 2〜4・7）。
// 記録に残した前の理由の文は古い語のことがあるので、読み替えてから今の理由と比べる。
var oldWords = [][2]string{{"台帳", "kanban"}, {"ゲート", "gate"}, {"版", "バージョン"}}

// keptBan は、読み替えない「版」の前の語（製品や文書の種類を言う形。ADR-0040 決めたこと 4）。
var keptBan = []string{"最新", "初", "英語", "更新", "出"}

func readOld(s string) string {
	for _, w := range oldWords {
		parts := strings.Split(s, w[0])
		if len(parts) == 1 {
			continue
		}
		var b strings.Builder
		b.WriteString(parts[0])
		for _, p := range parts[1:] {
			before := b.String()
			r, _ := utf8.DecodeLastRuneInString(before)
			switch {
			case w[1] == "バージョン" && (keepsBan(before) || r < utf8.RuneSelf && r != ' ' && before != ""):
				b.WriteString(w[0])
			case w[1][0] < utf8.RuneSelf:
				if before != "" && !separates(r) {
					b.WriteByte(' ')
				}
				b.WriteString(w[1])
				if n, _ := utf8.DecodeRuneInString(p); p != "" && !separates(n) {
					b.WriteByte(' ')
				}
			default:
				b.WriteString(w[1])
			}
			b.WriteString(p)
		}
		s = b.String()
	}
	return s
}

func keepsBan(s string) bool {
	return slices.ContainsFunc(keptBan, func(k string) bool { return strings.HasSuffix(s, k) })
}

func separates(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsPunct(r) || strings.ContainsRune("（）「」『』〈〉【】、。・：", r)
}

func (c *ctx) closeAndFinish(pr string, stderr io.Writer) string {
	gateQs, others, err := c.openQuestions()
	if err != nil {
		return err.Error()
	}
	if len(others) > 0 {
		return "gate の外の問いが開いている: " + strings.Join(others, "・")
	}
	for _, q := range gateQs {
		name := fmt.Sprintf("%s#%d", c.id, q.N)
		if err := c.closeQuestion(name, q.Status, "オーナーがマージした（"+pr+"）"); err != nil {
			return "gate の問い " + name + " を閉じられない: " + err.Error()
		}
	}
	return c.finishHoldingIssueLock(stderr)
}

// DoingGateAnswer は、作業中に戻った課題の gate の問いを dispatcher が閉じるときの答え（ADR-0083 決めたこと 5）。
// 印は machine。オーナーや Chief of Staff がもう答えていれば答えは書かず、受け取るだけにする（closeQuestion）
const DoingGateAnswer = "担当が作業中に戻した。レビュー待ちに戻ったら gate が今の head で決め直す"

// closeDoingGateQuestions は、doing の課題に残る受け取られていない gate の問い（from: gate）を閉じる（ADR-0083 決めたこと 4・5）。
// settle は課題の鍵の中で走る。閉じそこねたら Log に 1 行を返し、次の読み（1 分後）で閉じ直す。閉じたことも Log に 1 行で返す。
// 問いの控え（library/questions/<n>.json）が無い問いは、dispatcher の端末が出していれば gate の問いとして閉じる（gate が kanban に
// 問いを置いてから控えを書くまでの間に落ちた。ledger.Ask。gate の問いを出すのは dispatcher の端末の andon issue merge だけ）。
// ほかの控えの読めない問い（控えが壊れている・dispatcher の端末でない・履歴が読めない）は、gate の問いか見分けられないので閉じず、
// そのことを Log に 1 行で返して次の読みで見直す（黙って飛ばすと、担当の submit が断り続けても誰も気づかない）
func (c *ctx) closeDoingGateQuestions(res *contract.Settle) {
	gateQs, _, unread, err := c.classifyQuestions()
	if err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の gate の問いを読めない（次に聞いたとき閉じ直す）: %v", c.id, err))
		return
	}
	if len(unread) > 0 {
		rows, logErr := c.l.ReadLog()
		for _, u := range unread {
			name := fmt.Sprintf("%s#%d", c.id, u.q.N)
			if u.missing && logErr == nil && askedBy(rows, c.id, u.q.N) == ledger.DispatcherBy {
				gateQs = append(gateQs, u.q)
				continue
			}
			res.Log = append(res.Log, fmt.Sprintf("%s の控え（library/questions/%d.json）が読めず、gate の問いか見分けられないので閉じない（控えを直せば次の読みで見直す）", name, u.q.N))
		}
	}
	for _, q := range gateQs {
		name := fmt.Sprintf("%s#%d", c.id, q.N)
		if err := c.closeQuestion(name, q.Status, DoingGateAnswer); err != nil {
			res.Log = append(res.Log, fmt.Sprintf("%s の gate の問い %s を閉じられない（次に聞いたとき閉じ直す）: %v", c.id, name, err))
			continue
		}
		res.Log = append(res.Log, fmt.Sprintf("%s は作業中に戻ったので、gate の問い %s を閉じた（%s）", c.id, name, q.Status))
	}
}

type question struct {
	ID     string `json:"id"`
	N      int    `json:"n"`
	Status string `json:"status"`
	Asked  string `json:"asked"` // 問いを出した時刻（questions.yaml の asked。秒まで）
}

func (c *ctx) openQuestions() ([]question, []string, error) {
	gate, others, _, err := c.classifyQuestions()
	return gate, others, err
}

// unreadQuestion は、控え（library/questions/<n>.json）を読めない受け取られていない問い。missing は控えのファイルが無い。
type unreadQuestion struct {
	q       question
	missing bool
}

// classifyQuestions は課題の受け取られていない問いを、gate の問い（控えの from が gate）と、ほかの問いの名前に分ける。控えを読めない
// 問いはほかの問いに数え（gate の問いと言えない）、unread にも並べる。
func (c *ctx) classifyQuestions() ([]question, []string, []unreadQuestion, error) {
	out, err := c.l.Run("", "questions", "--json")
	if err != nil {
		return nil, nil, nil, err
	}
	var all []question
	if out != "" {
		if err := json.Unmarshal([]byte(out), &all); err != nil {
			return nil, nil, nil, fmt.Errorf("問いの一覧が読めない")
		}
	}
	var gate []question
	var others []string
	var unread []unreadQuestion
	for _, q := range all {
		if ledger.CanonID(q.ID) != c.id || q.Status == "received" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.l.Library(c.id), "questions", strconv.Itoa(q.N)+".json"))
		var v struct {
			From string `json:"from"`
		}
		switch {
		case err == nil && json.Unmarshal(b, &v) == nil:
			if v.From == "gate" {
				gate = append(gate, q)
				continue
			}
		default:
			unread = append(unread, unreadQuestion{q: q, missing: errors.Is(err, os.ErrNotExist)})
		}
		others = append(others, fmt.Sprintf("%s#%d", c.id, q.N))
	}
	sort.Strings(others)
	return gate, others, unread, nil
}

// askedBy は、課題 id の問い n を置いた行（status open）の書き手（log.jsonl の by）。行が無ければ空。
func askedBy(rows []ledger.Row, id string, n int) string {
	by := ""
	for _, r := range rows {
		if q, ok := r.Change["question"].(float64); ok && ledger.CanonID(r.ID) == id && int(q) == n && r.Change["status"] == "open" {
			by = r.By
		}
	}
	return by
}

// mergedByGate は gate の記録の merged が true か（dispatcher がマージした印。contract.md §7）。
func mergedByGate(record string) bool {
	b, err := os.ReadFile(record)
	var v struct {
		Merged bool `json:"merged"`
	}
	return err == nil && json.Unmarshal(b, &v) == nil && v.Merged
}

// alignMark は、開いている PR の head の印（commit status andon/gate）を、課題の今の状態に揃える（ADR-0056 決めたこと 5）。
// settle が PR を聞く 1 分に 1 回の読みに乗せ、GitHub に聞き足さない。書くのは揃っていないときだけ:
// review の課題は、その head を gate が判定した結果（gate の記録 library/gate/<head>.json）の印。判定の無い head（gate の前・wait・
// gate のあとに動いた head）には書かない。前のバージョンが書いた、オーナー待ちの赤い印もここで緑に直る。
// doing に戻った課題は、緑が残っていれば赤（作った側が直しています）。Chief Engineer の文書の PR は、review なら緑（gate を通らない。決めたこと 6）。
// ただし分かれ目より後に既定ブランチで検査の置き場が変わっていれば赤（決めたこと 19。この読みだけ compare を聞き足す）。
// 止めている課題（予約キー hold。決めたこと 7・10）は、渡している（緑が残っている・判定が通したかオーナー待ち）なら黄。
// kanban set で hold を直に書いたときと、andon issue hold が黄を書けなかったときは、ここで黄になる。
// gh pr view の statusCheckRollup は説明文を出さないので、今の印とは状態だけで比べる。書けなければ記録に残して次の読みで直す。
// settle は課題の lock の中で走るので、dispatcher の巡が回す同じ課題の gate（andon issue merge の中）とは重ならない。
// 手で打つ andon issue gate は gate の lock だけを取るので重なりうる（印は次に聞いたとき揃え直す。リンクは付かない）。
func (c *ctx) alignMark(slug, head, base string, have gate.Mark, res *contract.Settle) {
	if !contract.IsSHA(head) {
		return
	}
	f := c.markFacts(head, have)
	rows, logErr := c.l.ReadLog()
	reason, held, err := c.l.Hold(rows, logErr, c.issue)
	// 止めを読めなければ止めているものとして揃える（緑を残さない側。ADR-0056 決めたこと 9）
	f.Held = held || err != nil
	if f.Engineer && f.Status == "review" && !f.Held {
		var why string
		if f.StaleBase, f.BaseUnread, why = c.engineerStaleBase(slug, head, base); why != "" {
			// 読めなければ印を変えない（実装の PR の gate も、比べが読めなければ判定しない）。次の読みで聞き直す
			res.Log = append(res.Log, fmt.Sprintf("%s の文書の PR の base が古いかを読めない（印を変えない。次に聞いたとき読み直す）: %s", c.id, why))
			return
		}
	}
	m, ok := gate.WantMark(f)
	if !ok {
		return
	}
	if err := postMark(slug, head, m); err != nil {
		res.Log = append(res.Log, fmt.Sprintf("%s の PR の印を揃えられない（次に聞いたとき揃え直す）: %v", c.id, err))
		return
	}
	why := ""
	if f.Held {
		why = "。止めている（理由の課題 " + orNone(reason) + "）"
	}
	res.Log = append(res.Log, fmt.Sprintf("%s の PR の印を %s に揃えた（%s。前は %s%s）", c.id, m.State, m.Description, orNone(have.State), why))
}

// engineerStaleBase は、Chief Engineer の文書の PR の分かれ目より後に、base で検査の置き場が変わったか（読み切れないか）。
// 実装の PR の gate の古い base（gate.go の StaleBase・BaseUnread と decide.go の stale）と同じ読み: 置き場は条件表の
// repo の行で決め、base の最新を求める ruleset が働く repo では見ない（遅れた PR のマージは GitHub が断る。ADR-0068 決めたこと 5）。
// 文書の PR は gate を通らないので、印を揃える読みのたびに聞く。読めなければ why に理由を返す。
func (c *ctx) engineerStaleBase(slug, head, base string) (files []string, unread bool, why string) {
	if base == "" {
		return nil, false, "PR の向き先が読めない"
	}
	table, _, err := gate.LoadTable(pkgHome(), delegate.Workspace())
	if err != nil {
		return nil, false, "条件表が読めない: " + err.Error()
	}
	rt := table.Repos[c.issue.Str("repo")]
	files, unread, err = gate.StaleBaseOf(slug, head, base, rt)
	if err != nil {
		return nil, false, err.Error()
	}
	if len(files) == 0 && !unread {
		return nil, false, ""
	}
	works, _, err := gate.ReadReserveUpdate(slug, base, rt.Merge)
	if err != nil {
		return nil, false, err.Error()
	}
	if works {
		return nil, false, ""
	}
	return files, unread, ""
}

func (c *ctx) markFacts(head string, have gate.Mark) gate.MarkFacts {
	f := gate.MarkFacts{Status: c.issue.Str("status"), Engineer: c.issue.Str("profile") == "chief-engineer", Have: have, HaveDescUnknown: true}
	if b, err := os.ReadFile(filepath.Join(c.l.Library(c.id), "gate", head+".json")); err == nil {
		var g gate.Record
		if json.Unmarshal(b, &g) == nil && g.Head == head && c.decidedThisRound(head, g.Decision) {
			f.Decision, f.Reasons = g.Decision, g.Reasons
		}
	}
	return f
}

// decidedThisRound は、課題が今 review に入っている行（log.jsonl で最後に review に入った行）について、dispatcher の
// merge の記録がこの head の gate の判定 decision（gate の記録の判定）を持つか。同じ head のまま doing から review に入り直し、今の回の gate がまだ
// 決めていない（wait・落ちた）とき、前の回の判定から印を書き戻さないため（ADR-0056 決めたこと 3 の「判定の前」）。
// 時刻で比べないのは、gate が review に入ったのと同じ秒に判定を書くことがあり、秒までの時刻では前の回と見分けられないから。
// merge の記録が無い・読めない・行が違う・判定が空（決めたあとに head が動いて捨てた）・判定が gate の記録の判定と違うか、
// 判定のあとに止めを書いた行があれば持たない（印を書かない）。判定が違うのは、積んだ課題で gate が判定できずに記録を書かずに
// behind を決めた回で、gate の記録は同じ head の前の回の判定のまま残っている（その判定から緑や赤を書き戻さない）。
func (c *ctx) decidedThisRound(head, decision string) bool {
	row := 0
	rows := c.l.Log()
	for i, r := range rows {
		if r.ID == c.id && r.Change["status"] == "review" {
			row = i + 1
		}
	}
	b, err := os.ReadFile(dispatcher.MergePath(c.l.Slug))
	rec := map[string]contract.Merging{}
	if row == 0 || err != nil || json.Unmarshal(b, &rec) != nil {
		return false
	}
	w, ok := rec[c.id]
	if !ok || w.Row != row || w.Decision == "" || w.Decision != decision || w.Sha != head {
		return false
	}
	// 判定のあとに止めて、dispatcher が見る前に外した: その判定は merge が捨てて回し直すので、印に使わない（ADR-0056 決めたこと 9）
	// 印に使うのは gate の記録の判定なので、止めとは記録の時刻だけで比べる（merge の記録の polled を渡さない）。同じ head に前の判定の
	// 記録が残り、今の回は gate が判定できずに記録の無い behind を決めたとき、polled で読むと古い記録の判定から印を書いてしまう
	_, heldAfter := c.heldAfterDecision(rows, row, head, "", time.Now())
	return !heldAfter
}

func orNone(s string) string {
	if s == "" {
		return "無し"
	}
	return s
}

// prView は settle が読む PR の状態。Branch と Cross は、report.json の PR がこの課題の PR かを照らす（PR の branch・fork から出ているか）
// Reserved・ReservedAt は PR の予約（auto-merge）、Conflict は衝突していること（ADR-0068 決めたこと 7・11。同じ読みに欄を足し、呼び出しは増やさない）
type prView struct {
	State, Head, Sha, Branch, Base string
	Cross                          bool
	Mark                           gate.Mark
	Reserved, Conflict             bool
	ReservedAt                     string
}

func prState(number, slug string) (prView, error) {
	cmd := exec.Command("gh", "pr", "view", number, "--repo", slug, "--json", "state,mergeCommit,headRefOid,statusCheckRollup,headRefName,isCrossRepository,baseRefName,autoMergeRequest,mergeable")
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return prView{}, fmt.Errorf("gh pr view: %v %s", err, firstLine(errb.String()))
	}
	var view struct {
		State       string `json:"state"`
		HeadRefOid  string `json:"headRefOid"`
		HeadRefName string `json:"headRefName"`
		BaseRefName string `json:"baseRefName"`
		Cross       bool   `json:"isCrossRepository"`
		MergeCommit *struct {
			Oid string `json:"oid"`
		} `json:"mergeCommit"`
		Rollup    []gate.CheckItem `json:"statusCheckRollup"`
		AutoMerge json.RawMessage  `json:"autoMergeRequest"`
		Mergeable string           `json:"mergeable"`
	}
	if json.Unmarshal(out, &view) != nil {
		return prView{}, fmt.Errorf("gh pr view の返事が読めない")
	}
	at, reserved, err := gate.ParseAutoMerge(view.AutoMerge)
	if err != nil && view.State == "OPEN" {
		return prView{}, err // 開いている PR の予約を読めなければ、予約を守れない。次の読みで聞き直す
	}
	v := prView{State: view.State, Branch: view.HeadRefName, Base: view.BaseRefName, Cross: view.Cross,
		Reserved: reserved, ReservedAt: at, Conflict: view.Mergeable == "CONFLICTING"}
	switch view.State {
	case "MERGED":
		if view.MergeCommit == nil || !contract.IsSHA(view.MergeCommit.Oid) {
			return prView{}, fmt.Errorf("MERGED だがマージの commit が読めない")
		}
		v.Head, v.Sha = view.HeadRefOid, view.MergeCommit.Oid
		return v, nil
	case "OPEN":
		v.Head, v.Mark = view.HeadRefOid, gate.GateMark(view.Rollup)
		return v, nil
	case "CLOSED":
		return v, nil
	}
	return prView{}, fmt.Errorf("PR の state が知らない値: %q", view.State)
}

// defaultBranchOf は repo（owner/name）の既定の branch の名前を GitHub に聞く（settle がマージされた PR の base と比べる。
// MERGED と分かった 1 回だけ聞く）。
func defaultBranchOf(slug string) (string, error) {
	cmd := exec.Command("gh", "repo", "view", slug, "--json", "defaultBranchRef", "-q", ".defaultBranchRef.name")
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	name := strings.TrimSpace(string(out))
	if err != nil || name == "" {
		return "", fmt.Errorf("gh repo view: %v %s", err, firstLine(errb.String()))
	}
	return name, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
