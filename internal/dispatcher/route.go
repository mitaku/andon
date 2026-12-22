package dispatcher

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"andon/internal/contract"
)

// Route は通知の扱い（ADR-0010 決めたこと 1。docs/dispatcher.md §3.2 の表）。
type Route int

const (
	Deliver Route = iota
	Record
	Wait
)

type Facts struct {
	Gated     bool
	Reviewer  bool
	AutoMerge bool
	Engineer  bool
}

// RouteOf は通知の扱いの表（ADR-0010 決めたこと 1・7・9）。表に無い kind は届ける（安全側）。
func RouteOf(n Notification, f Facts) Route {
	switch n.Kind {
	case "review-requested", "resumed":
		return Record
	case "review":
		if f.Gated {
			return Record
		}
		return Deliver // Chief Engineer の課題・調べる課題など、gate を回さない課題（ADR-0010 決めたこと 7）
	case "gate":
		d, _ := n.Detail.(contract.GateDetail)
		switch d.Decision {
		case "fix":
			if d.Unsent != "" || d.NoAgent {
				return Deliver
			}
			return Record
		case "needs_human":
			return Record
		case "approve":
			if f.AutoMerge {
				return Wait
			}
		}
		return Deliver
	case "merged":
		if d, _ := n.Detail.(contract.MergedDetail); d.Held != "" {
			return Deliver // 片付けていない（ADR-0010 決めたこと 7）
		}
		if d, _ := n.Detail.(contract.MergedDetail); d.By == "person" || f.Engineer {
			return Deliver // オーナーがマージした。届けないと Chief of Staff は済んだマージを頼み続ける（ADR-0010 決めたこと 9）
		}
		return Record
	case "report":
		if f.Reviewer {
			return Record
		}
	case "answered":
		return Deliver // オーナーがペインで答えた。Chief of Staff が担当へ渡す（ADR-0042 決めたこと 19）
	case "stalled", "blocked", "ready":
		if f.Engineer {
			return Record // オーナーと話していてオーナーの返事を待つのが普通・起動済み。Chief of Staff は答えられない（ADR-0010 決めたこと 1）
		}
	}
	return Deliver
}

// approveWait は記録だけにした approve（merge: auto）から、届けるまでの間（仮の値。ADR-0010 決めたこと 1）。
var approveWait = 10 * time.Minute

// MainFailingReason は、approve のまま待つ課題の通知に添える、列が止まっている理由（ADR-0068 決めたこと 7）。
const MainFailingReason = "既定の branch の先頭の commit で必須の checks が落ちていて、列が取り込みを打たずに止まっている"

// SettlePath は andon issue settle の記録（<slug>.settle.json。書き手は settle だけ。ADR-0017 決めたこと 5）。dispatcher は
// 列で順を待っているか（ADR-0068 決めたこと 7）を読むだけ。
func SettlePath(slug string) string {
	return strings.TrimSuffix(StatePath(slug), ".json") + ".settle.json"
}

// RecordedPath は記録だけの通知の置き場（控えの横。contract.md §1・§6）。
func RecordedPath(slug string) string {
	return strings.TrimSuffix(StatePath(slug), ".json") + ".recorded.jsonl"
}

func (p *project) facts(id string) Facts {
	for _, t := range p.tasks {
		if t.Str("id") == id {
			return Facts{Gated: p.gated(t), Reviewer: isReviewer(t), Engineer: isEngineer(t)}
		}
	}
	return Facts{}
}

func (p *project) put(n Notification, f Facts) {
	switch RouteOf(n, f) {
	case Deliver:
		p.st.Push(n)
	case Record, Wait:
		p.record(n)
	}
}

func (p *project) record(n Notification) {
	p.st.Unrecorded = append(p.st.Unrecorded, n)
	p.flush()
}

func (p *project) flush() {
	if len(p.st.Unrecorded) == 0 {
		return
	}
	lines := make([][]byte, len(p.st.Unrecorded))
	for i, n := range p.st.Unrecorded {
		b, err := contract.EncodeLine(contract.SchemaNotification, n)
		if err != nil {
			p.logf("記録だけの通知が schema に合わない（%d 件を書かずに控えに残す）: %v", len(p.st.Unrecorded), err)
			return
		}
		lines[i] = b
	}
	if err := appendLines(RecordedPath(p.l.Slug), lines); err != nil {
		p.logf("記録だけの通知を書けない（%d 件を控えに残し、次の見回りで書き直す）: %v", len(p.st.Unrecorded), err)
		return
	}
	p.st.Unrecorded = nil
}

var write = func(f *os.File, b []byte) (int, error) { return f.Write(b) }

func appendLines(path string, lines [][]byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // 書き切ったかは下の f.Sync で見る
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	size := fi.Size()
	var all []byte
	for _, l := range lines {
		all = append(append(all, l...), '\n')
	}
	tail := make([]byte, min(size, int64(len(all))))
	if _, err := f.ReadAt(tail, size-int64(len(tail))); err != nil {
		return err
	}
	done := 0
	for k, n := len(lines), len(all); k > 0; k-- {
		if bytes.HasSuffix(tail, all[:n]) && lineStart(f, size-int64(n)) {
			done = n
			break
		}
		n -= len(lines[k-1]) + 1
	}
	buf := all[done:]
	if len(buf) == 0 {
		return nil
	}
	if _, err := write(f, buf); err != nil {
		if terr := f.Truncate(size); terr != nil {
			return fmt.Errorf("%v（書く前の大きさに戻せない: %v）", err, terr)
		}
		return err
	}
	return f.Sync()
}

func lineStart(f *os.File, off int64) bool {
	if off == 0 {
		return true
	}
	b := make([]byte, 1)
	_, err := f.ReadAt(b, off-1)
	return err == nil && b[0] == '\n'
}

// stuck は andon issue merge の記録のうち、merge: auto の approve でマージに進み始めて（approved）approveWait たっても
// 決まらない（マージ・問い・別の答えのどれも無い）課題を、通知 `gate` として1回だけ届ける（配る側が merge の記録を読む。ADR-0017 決めたこと 6）。
// 同じ approved と head では二度届けない（控えの Stuck。stuckKey）。approved は列で取り込みを待つ間、head が動いても残るので
// （ADR-0068 決めたこと 9）、取り込んだ head で止まればもう1回届ける。review にいない課題は見ない。
func (p *project) stuck(now time.Time) {
	p.flush()
	rec := map[string]contract.Merging{}
	if b, err := os.ReadFile(MergePath(p.l.Slug)); err == nil {
		if err := json.Unmarshal(b, &rec); err != nil {
			p.logf("andon issue merge の記録が読めない（approve のまま止まったかを見ない）: %v", err)
			return
		}
	}
	for id, at := range p.st.Stuck {
		if w := rec[id]; w.Approved != at && stuckKey(w) != at {
			delete(p.st.Stuck, id)
		}
	}
	queued := map[string]contract.Settled{}
	if b, err := os.ReadFile(SettlePath(p.l.Slug)); err == nil {
		json.Unmarshal(b, &queued) //nolint:errcheck // 読めなければ列を知らないものとして、今までどおり知らせる
	}
	for id, w := range rec {
		if sent := p.st.Stuck[id]; w.Approved == "" || sent == stuckKey(w) || sent == w.Approved || p.status(id) != "review" {
			continue
		}
		at, err := time.Parse("2006-01-02T15:04:05Z", w.Approved)
		if err == nil && now.Sub(at) < approveWait {
			continue
		}
		q := queued[id].Queue
		if q != nil && (q.Waiting == "order" || carrying(q, now)) {
			// 列で順を待っているだけか、dispatcher が取り込みを打って、取り込んだ head の検査を待っているだけ（ADR-0068 決めたこと 7・9）。
			// 検査が待つ上限を過ぎるか、順が来て止まれば、列の待ちが変わり、その時から知らせる
			continue
		}
		p.logf("%s は gate の approve のあと %d 分マージに進まない。Chief of Staff に知らせる", id, int(approveWait.Minutes()))
		record := filepath.Join(p.l.Library(id), "gate", w.Sha+".json")
		var g struct {
			Reasons []string `json:"reasons"`
		}
		if b, err := os.ReadFile(record); err == nil {
			json.Unmarshal(b, &g) //nolint:errcheck // 記録が読めなければ理由を空にして知らせる
		}
		if g.Reasons == nil {
			g.Reasons = []string{}
		}
		if q != nil && q.Waiting == "main" {
			g.Reasons = append(g.Reasons, MainFailingReason)
		}
		p.st.Push(Notification{At: w.Approved, Project: p.l.Slug, Issue: id, Kind: "gate",
			Detail: contract.GateDetail{Decision: "approve", Reasons: g.Reasons, Record: record}})
		p.st.Stuck[id] = stuckKey(w)
	}
}

// RulesUnreadTries は、回し直しの守り（internal/issue/merge.go の guardLost）が条件表・既定の branch・ruleset を続けて読めない
// 巡の数の上限（1 分に 1 回聞くので約 10 分）。merge の記録の rules_unread がこれに届いた続きごとに 1 回だけ、Chief of Staff へ
// 通知 gate（ruleset_unread）を届ける（rulesetUnread）。一時の失敗（5xx・接続の切れ）で知らせない数（ADR-0068 決めたこと 4 の
// 2026-12-12 の追記）。
const RulesUnreadTries = 10

// RulesUnreadReason は、続けて読めないときに Chief of Staff へ知らせる理由の 1 行目（why は最後の巡の読めない理由）。
func RulesUnreadReason(why string) string {
	return fmt.Sprintf("仕組みが働く repo かを %d 回続けて読めない: %s", RulesUnreadTries, why)
}

// rulesetUnread は andon issue merge の記録のうち、仕組みが働く repo として決めた、dispatcher が自分でマージする approve のあと、回し直しの守りが
// RulesUnreadTries 回続けて読めなかった課題を、通知 gate（今の判定に ruleset_unread）として続きごとに 1 回だけ届ける（配る側が
// merge の記録を読む。stuck と同じ形）。届けた印は控えの RulesetUnread（課題 → unreadKey）に持ち、待ちの通知と一緒に保存するので、
// 保存の前に落ちれば次の巡で積み直し、保存したあとは二度積まない。merge の記録で続きが替われば（読めて消えた・新しい続き・
// head が動いた）印を捨てる。review にいない課題は見ない。
func (p *project) rulesetUnread(now time.Time) {
	rec := map[string]contract.Merging{}
	if b, err := os.ReadFile(MergePath(p.l.Slug)); err == nil {
		if err := json.Unmarshal(b, &rec); err != nil {
			p.logf("andon issue merge の記録が読めない（ruleset を続けて読めないかを見ない）: %v", err)
			return
		}
	}
	for id, key := range p.st.RulesetUnread {
		if unreadKey(rec[id]) != key {
			delete(p.st.RulesetUnread, id)
		}
	}
	for id, w := range rec {
		key := unreadKey(w)
		if key == "" || p.st.RulesetUnread[id] == key || p.status(id) != "review" {
			continue
		}
		p.logf("%s の仕組みが働く repo かを %d 回続けて読めない（%s から）。ruleset を戻したときの回し直しが止まっているので Chief of Staff に知らせる",
			id, w.RulesUnread, w.RulesUnreadSince)
		record := filepath.Join(p.l.Library(id), "gate", w.Sha+".json")
		var g struct {
			Reasons []string `json:"reasons"`
		}
		if b, err := os.ReadFile(record); err == nil {
			json.Unmarshal(b, &g) //nolint:errcheck // 記録が読めなければ判定の理由を足さずに知らせる
		}
		p.st.Push(Notification{At: now.UTC().Format("2006-01-02T15:04:05Z"), Project: p.l.Slug, Issue: id, Kind: "gate",
			Detail: contract.GateDetail{Decision: w.Decision, Reasons: append([]string{RulesUnreadReason(w.RulesUnreadWhy)}, g.Reasons...),
				Record: record, RulesetUnread: true}})
		p.st.RulesetUnread[id] = key
	}
}

// unreadKey は、merge の記録 w が知らせる続き（RulesUnreadTries に届いた、dispatcher が自分でマージする approve〈approved〉のまま
// 決まっていない判定の、読めない続き）なら、その続きの名前（判定した head と続きの最初の巡の時刻）を返す。知らせる続きでなければ空（純粋関数）。
func unreadKey(w contract.Merging) string {
	if w.RulesUnread < RulesUnreadTries || w.RulesUnreadSince == "" || w.Merged != "" || !contract.IsSHA(w.Sha) ||
		w.Decision != "approve" || w.Approved == "" {
		// 回し直しの守りが見るのは、dispatcher が自分でマージする approve だけ（ADR-0086 決めたこと 3）。前のバージョンが
		// needs_human や merge: person の approve に残した数は知らせない
		return ""
	}
	return w.Sha + " " + w.RulesUnreadSince
}

// stuckKey は控えの Stuck に書く、届けた approve の止まりの鍵（approved と head の組）。前のバージョンは approved だけを書いたので、
// 読むときはどちらとも比べる（前のバージョンで届けた止まりを、バージョンを上げたあとに届け直さない）。
func stuckKey(w contract.Merging) string {
	return w.Approved + " " + w.Sha
}

// carryWait は、取り込んで head が動いたあと、取り込んだ head の検査と gate の判定を待つ間の知らせの止めの上限。条件表の
// github_checks_wait_minutes の既定（列が取り込みの検査を待つ上限）と同じ。settle が PR を読めずに列の記録が古いまま残っても、
// これを過ぎれば知らせる（条件表が上限を長くしていても、知らせが早く届くほうに倒す）。
var carryWait = 30 * time.Minute

// carrying は、列の 1 本が dispatcher の取り込みのあとの検査を待っているだけか（ADR-0068 決めたこと 9。純粋関数）: 取り込んで head が
// 動き、gate がまだ取り込んだ head を通していない（Ready でない）まま carryWait の内か、取り込みを打ってまだ head が動かず approveWait の内。
// 取り込みに失敗し続ける（取り込んだ head を通したあとの checks）・上限を過ぎた・取り込みの時刻が読めない、は知らせる。
func carrying(q *contract.Queued, now time.Time) bool {
	if q.Waiting != "checks" || q.Updated == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339, q.Updated)
	if err != nil {
		return false
	}
	if q.From != q.Head {
		return !q.Ready && now.Sub(at) < carryWait
	}
	return now.Sub(at) < approveWait
}
