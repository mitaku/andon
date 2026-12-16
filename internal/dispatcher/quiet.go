package dispatcher

import (
	"encoding/json"
	"os"
	"strconv"
	"time"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// 課題ごとの子のプロセスを、答えが変わらない間は打たない（dispatcher.md §2.1.1 の 5a・5。decisions/2026-12-16-quiet-per-issue-commands.md）。
// 巡は動いている課題がある間 5 秒ごとに回る。andon issue settle と andon issue merge は GitHub に PR ごと 1 分に 1 回しか聞かないが、
// 打つたびに kanban の一覧と log.jsonl の全行を読むので、PR を持つ課題の数だけ巡の CPU が増えていた（課題 9 本で 0.67 コア）。
// 返したレビュアーの端末を見る hc get も、レビュアーの課題の数だけ巡ごとに打っていた。

// PRPoll は、同じ PR を GitHub に聞く間隔（andon issue settle・merge の prPoll）。dispatcher が打たない窓もこの長さで測る。
const PRPoll = time.Minute

// reviewerLook は、返したレビュアーの端末を見直す間隔（closeReturned）。片付けは reviewerLinger のあとなので、遅れはこの長さまで。
const reviewerLook = time.Minute

// quietRecords は巡の 3 の写しのあとに 1 回だけ読む settle と merge の記録（読むだけ。書き手は settle と merge）。
// 読めない記録は nil にして、その巡は課題ごとの command を今までどおり打つ。
func (p *project) quietRecords() {
	p.settled, p.merging = nil, nil
	if b, err := os.ReadFile(SettlePath(p.l.Slug)); err == nil {
		rec := map[string]contract.Settled{}
		if json.Unmarshal(b, &rec) == nil {
			p.settled = rec
		}
	}
	if b, err := os.ReadFile(MergePath(p.l.Slug)); err == nil {
		rec := map[string]contract.Merging{}
		if json.Unmarshal(b, &rec) == nil {
			p.merging = rec
		}
	}
}

// SettleQuiet は、andon issue settle を打っても GitHub に聞かずに何もせずに返る間か（settle.go の settleOne の早く返る条件と同じ）。
// 課題 repo の PR が記録 w と同じ PR・同じ commit で、マージを見ておらず（MERGED でない）、最後に聞いてから PRPoll たっていない。
// 前のバージョンが書いた記録（at が無い・読めない）と、記録の無い課題は打つ。
func SettleQuiet(w contract.Settled, ok bool, repo string, rep *contract.Report, now time.Time) bool {
	if !ok || rep == nil || rep.PR == "" || w.PR != rep.PR || w.Commit != rep.Commit || w.State == "MERGED" {
		return false
	}
	owner, name, _, parsed := contract.ParsePR(rep.PR)
	if !parsed || "github.com/"+owner+"/"+name != repo {
		return false
	}
	at, err := time.Parse("2006-01-02T15:04:05Z", w.At)
	return err == nil && now.Sub(at) < PRPoll
}

// MergeQuiet は、andon issue merge を打っても答えが変わらない間か。gate が判定を決めて（approve の列待ち・マージの打ち直し・
// checks 待ち・前の課題の done のあとの回し直しの途中を除く）、最後に PR の head を聞いてから PRPoll たっておらず、
// 前に merge を打った巡から log.jsonl が動いていない（mark が same）。決めたあとの merge が読むもの（止め・gate の問い・
// 前の課題の done・報告）は kanban の CLI が書くので log.jsonl に行が足され、時刻で読むもの（PR の head・ruleset）は 1 分に 1 回なので、
// この間は打っても記録も通知も変わらない。
func MergeQuiet(w contract.Merging, ok, same bool, now time.Time) bool {
	if !ok || !same || w.Decision == "" || w.Wait != "" || w.Retries > 0 || w.Approved != "" || w.Merged != "" || w.PrevFails > 0 {
		return false
	}
	at, err := time.Parse("2006-01-02T15:04:05Z", w.Polled)
	return err == nil && now.Sub(at) < PRPoll && !at.After(now)
}

// logMark は巡の 3 で読んだ log.jsonl の印（行の数と最後の行）。読み切れなかった巡は空（静かと読まない）。
func (p *project) logMark() string {
	if p.rowsErr != nil {
		return ""
	}
	n := len(p.rows)
	if n == 0 {
		return "0"
	}
	r := p.rows[n-1]
	return strconv.Itoa(n) + "|" + r.At + "|" + r.By + "|" + r.ID
}

func (p *project) quietKey(kind, id string) string { return p.l.Slug + "|" + kind + "|" + id }

// mergeQuiet は課題 id に andon issue merge を打たずに済むか。印は merge が通ったあとで mergeDone が控える。
func (p *project) mergeQuiet(id string, now time.Time) bool {
	mark := p.logMark()
	w, ok := p.merging[id]
	return mark != "" && MergeQuiet(w, ok, p.c.marks[p.quietKey("merge", id)] == mark, now)
}

// mergeDone は、課題 id の andon issue merge が通った（出力を読めた）巡の log.jsonl の印を控える（プロセスの中だけ）。
// 落ちた巡（鍵を取れない・出力が読めない・gh の上限で打たなかった）は控えず、次の巡で打ち直す。
func (p *project) mergeDone(id string) {
	if p.c.marks == nil {
		p.c.marks = map[string]string{}
	}
	p.c.marks[p.quietKey("merge", id)] = p.logMark()
}

// settleQuiet は課題 t に andon issue settle を打たずに済むか。
func (p *project) settleQuiet(t ledger.Issue, rep *contract.Report, now time.Time) bool {
	w, ok := p.settled[t.Str("id")]
	return SettleQuiet(w, ok, t.Str("repo"), rep, now)
}

// lookDue は、返したレビュアー agent の端末を見る時か。前に見てから reviewerLook たっていなければ見ない（プロセスの中だけ）。
func (p *project) lookDue(id, agent string, now time.Time) bool {
	key := p.quietKey("look", id) + "|" + agent
	if at, ok := p.c.looked[key]; ok && now.Sub(at) < reviewerLook && !at.After(now) {
		return false
	}
	if p.c.looked == nil {
		p.c.looked = map[string]time.Time{}
	}
	p.c.looked[key] = now
	return true
}

// forgetQuiet は、review にいなくなった課題の印を捨てる（印はプロセスの中だけで、課題が入れ替わっても増え続けないように）。
func (p *project) forgetQuiet() {
	live := map[string]bool{}
	for _, t := range p.tasks {
		if t.Str("status") == "review" {
			live[p.quietKey("merge", t.Str("id"))] = true
			live[p.quietKey("look", t.Str("id"))+"|"+t.Str("agent")] = true
		}
	}
	prefix := p.l.Slug + "|"
	for k := range p.c.marks {
		if len(k) > len(prefix) && k[:len(prefix)] == prefix && !live[k] {
			delete(p.c.marks, k)
		}
	}
	for k := range p.c.looked {
		if len(k) > len(prefix) && k[:len(prefix)] == prefix && !live[k] {
			delete(p.c.looked, k)
		}
	}
}
