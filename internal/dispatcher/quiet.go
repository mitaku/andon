package dispatcher

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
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

// quietRec は記録のファイルを最後に解いたときの印（inode・大きさ・mtime・ctime）と、課題ごとの行。
type quietRec struct {
	mark string
	rows map[string]json.RawMessage
}

// quietRecord は settle か merge の記録の課題 id の行を、判定のその時に読む（読むだけ。書き手は settle と merge）。巡の頭の写しで
// 決めると、巡の途中で手で打った merge・settle が書き換えた記録を見ない。ファイルの印が前に解いたときと同じなら解き直さず、
// 課題の行だけを解く（課題ごとに記録の全体を解くと、課題の数の 2 乗で増える）。無い・読めない記録は false（課題ごとの command を打つ）。
func (p *project) quietRecord(path, id string, v any) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	mark := fileMark(fi)
	r, ok := p.c.recs[path]
	if !ok || mark == "" || r.mark != mark {
		b, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		rows := map[string]json.RawMessage{}
		if json.Unmarshal(b, &rows) != nil {
			delete(p.c.recs, path)
			return false
		}
		if after, err := os.Stat(path); err != nil || fileMark(after) != mark {
			mark = "" // 読む間に書き換わった。次に読むときは解き直す
		}
		r = quietRec{mark: mark, rows: rows}
		if p.c.recs == nil {
			p.c.recs = map[string]quietRec{}
		}
		p.c.recs[path] = r
	}
	row, ok := r.rows[id]
	return ok && json.Unmarshal(row, v) == nil
}

// fileMark はファイルの印。inode と ctime を含めるので、同じ大きさ・同じ mtime に書き換わっても（rename で置き換えても）変わる。
// 読めなければ空（毎回解き直す）。
func fileMark(fi os.FileInfo) string {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d|%d|%d|%d.%d", st.Ino, fi.Size(), fi.ModTime().UnixNano(), st.Ctim.Sec, st.Ctim.Nsec)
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
	var w contract.Merging
	ok := p.quietRecord(MergePath(p.l.Slug), id, &w)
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
	var w contract.Settled
	ok := p.quietRecord(SettlePath(p.l.Slug), t.Str("id"), &w)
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

// busy は、端末 agent が hc ls で、片付けられない状態（working・blocked・error など、idle・done でない状態）を答えたか
// （closeReturned が hc get を打たずに飛ばす。ReviewerClosable が閉じるのは端末が無いか idle・done のときだけ）。hc ls は巡に 1 回だけ
// 打ち、端末の数によらない（レビュアーの課題の数だけ hc get を打たない）。idle・done・状態の無い（素のシェルに戻った端末は状態を
// 持たないので hc get が見分ける）・hc ls に無い・hc ls が読めない端末は false で、今までどおり hc get で確かめる。
func (p *project) busy(agent string) bool {
	if !p.lsDone {
		p.lsDone = true
		p.working = hcBusy()
	}
	return p.working[agent]
}

func hcBusy() map[string]bool {
	cmd := exec.Command("hc", "ls", "--json")
	cmd.Env = withoutTerminal()
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var ls struct {
		Terminals []struct {
			Address string `json:"address"`
			State   string `json:"state"`
			Status  string `json:"status"`
		} `json:"terminals"`
	}
	if json.Unmarshal(out, &ls) != nil {
		return nil
	}
	w := map[string]bool{}
	for _, t := range ls.Terminals {
		if t.State == "live" && t.Status != "" && t.Status != "idle" && t.Status != "done" {
			w[t.Address] = true
		}
	}
	return w
}
