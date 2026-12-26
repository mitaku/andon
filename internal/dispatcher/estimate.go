package dispatcher

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

// 見込みとのズレ（docs/dispatcher.md §2.10。ADR-0014 決めたこと 5〜8・11 の 4）: doing の担当の課題の実働
// （ledger.Worked。待ちを除いた時間）が見込み（予約キー estimate の分）の 1・2・4 倍を超えたら、段ごとに1回だけ
// estimate を積む。届けるのは Chief of Staff だけで、担当には何も送らない（止めない・打たない）。

var estimateStages = []int{1, 2, 4}

// GoneAt は担当の端末の1回の死。At は見回りが Gone と見た時刻。From はセルごと止まった死の、止まる前に生きていた最後の時刻
// （無ければ 0 で、死の始まりは At）。
type GoneAt struct {
	Agent string `json:"agent"`
	At    int64  `json:"at"`
	From  int64  `json:"from,omitempty"`
}

func deads(gone []GoneAt) []ledger.Dead {
	var out []ledger.Dead
	for _, g := range gone {
		out = append(out, ledger.DeadAt(g.Agent, g.At, g.From))
	}
	return out
}

// sawGone は端末の死を控える（同じ端末の死は最初の1回）。セルごと止まった死（cellStopped）なら、始まりを止まる前の時刻にする。
// dispatcher が動いている間の死と、生きているのを見た控えの無い死の始まりは、見た時刻のまま。
func (p *project) sawGone(id, agent string, now time.Time) {
	g := GoneAt{Agent: agent, At: now.UnixMilli()}
	if alive := p.st.Alive[id+"|"+agent]; p.cellStopped(alive) {
		g.From = p.lastSign(agent, alive)
	}
	p.addGone(id, g)
}

// sawReplaced は、セルごと止まって死んだ端末のうち、見回りが Gone と見る前に課題の agent が替わった（オーナーか Chief of Staff が先に
// resume した）ものを控える。見た時刻は、替わった agent の行の時刻にする。log.jsonl を読み切れず替わった行が見つからない端末は、
// 生きているのを見た時刻を返し、次の巡でもう一度見る。
func (p *project) sawReplaced() map[string]int64 {
	again := map[string]int64{}
	for k, alive := range p.st.Alive {
		id, old, _ := strings.Cut(k, "|")
		if !p.cellStopped(alive) {
			continue
		}
		from, found := p.lastSign(old, alive), false
		for _, r := range p.rows {
			agent, ok := r.Change["agent"].(string)
			if r.ID != id || !ok || agent == "" || agent == old {
				continue
			}
			if at, err := time.Parse(time.RFC3339, r.At); err == nil && at.UnixMilli() >= from {
				p.addGone(id, GoneAt{Agent: old, At: at.UnixMilli(), From: from})
				found = true
				break
			}
		}
		if !found && p.rowsErr != nil && slices.ContainsFunc(p.tasks, func(t ledger.Issue) bool { return t.Str("id") == id && t.Str("status") == "doing" }) {
			again[k] = alive
		}
	}
	return again
}

func (p *project) addGone(id string, g GoneAt) {
	if !slices.ContainsFunc(p.st.Gone[id], func(x GoneAt) bool { return x.Agent == g.Agent }) {
		p.st.Gone[id] = append(p.st.Gone[id], g)
	}
}

// cellStopped は、生きているのを最後に見た時刻 alive が今の dispatcher のプロセスの始まりより前か。前なら、dispatcher も一緒に止まって
// いた（セルごとの停止）と読む（ADR-0014 決めたこと 13）。--once の回は毎回プロセスが始まるので、停止と読まない。
func (p *project) cellStopped(alive int64) bool {
	return !p.c.Once && alive > 0 && alive < p.c.Began.UnixMilli()
}

// lastSign は、止まる前に端末 agent が生きていた最後の時刻（ミリ秒）。生きているのを最後に見た時刻 alive、それを見た dispatcher が生きて
// いた最後の時刻（kanban を回せない巡の間の作業を死んでいたと数えない）、その端末が止まる前に log.jsonl に最後に書いた時刻の、
// いちばん遅いもの。alive を見たのが前の dispatcher でなければ（再開のあとに dispatcher がもう一度起動し直した）、前の dispatcher は
// 再開のあとのものなので、その時刻も、それが始まったあとの行（戻ったシェルで打たれたもの）も見ない。
func (p *project) lastSign(agent string, alive int64) int64 {
	stop := p.c.Began
	switch {
	case alive < p.c.Prev.UnixMilli():
		stop = p.c.Prev
	case p.c.Beat.Before(p.c.Began):
		alive = max(alive, p.c.Beat.UnixMilli())
	}
	for _, r := range p.rows {
		if r.By != "terminal:"+agent {
			continue
		}
		if at, err := time.Parse(time.RFC3339, r.At); err == nil && at.Before(stop) {
			alive = max(alive, at.UnixMilli())
		}
	}
	return alive
}

func estimated(rows []ledger.Row, t ledger.Issue, cos string) bool {
	return !isReviewer(t) && !isEngineer(t) && t.Str("who") != "person" && t.Str("agent") != cos &&
		!ledger.TakenByChiefOfStaff(rows, t.Str("id"), t.Str("agent"))
}

func (p *project) estimate(now time.Time, cos string) {
	keep := map[string]string{}
	for _, t := range p.tasks {
		id := t.Str("id")
		switch t.Str("status") {
		case "todo", "queued", "done", "":
			continue
		}
		v := p.l.Estimate(p.rows, t)
		keep[id] = v
		if t.Str("status") != "doing" || v == "" || !estimated(p.rows, t, cos) {
			continue
		}
		est := ledger.EstimateMinutes(v)
		worked := ledger.Worked(p.rows, p.tasks, id, cos, deads(p.st.Gone[id]), now)
		top := 0
		for _, s := range estimateStages {
			k := estimateKey(id, v, s)
			if worked <= time.Duration(est*s)*time.Minute || p.st.Estimate[k] {
				continue
			}
			p.st.Estimate[k] = true
			top = s
		}
		if top == 0 || p.first {
			continue
		}
		ratio := worked.Minutes() / float64(est)
		_, from, _ := ledger.Stacked(p.rows, t, cos)
		detail := contract.EstimateDetail{
			Estimate:        v,
			EstimateMinutes: est,
			WorkedMinutes:   int(worked.Minutes()),
			Ratio:           math.Round(ratio*100) / 100,
			Stage:           top,
			Sign:            signs(t.Worktree(), from, est, now),
		}
		p.notify(id, "estimate", detail)
	}
	for k := range p.st.Estimate {
		id, rest, _ := strings.Cut(k, "|estimate|")
		v, _, _ := strings.Cut(rest, "|")
		if cur, ok := keep[id]; !ok || cur != v {
			delete(p.st.Estimate, k)
		}
	}
	live := map[string]bool{}
	for _, t := range p.tasks {
		if s := t.Str("status"); s != "todo" && s != "queued" && s != "" {
			live[t.Str("id")] = true
		}
	}
	for id := range p.st.Gone {
		if !live[id] {
			delete(p.st.Gone, id)
		}
	}
}

func estimateKey(id, v string, stage int) string {
	return id + "|estimate|" + v + "|" + strconv.Itoa(stage)
}

// diffLimit は large-diff の線（テストを除いた変更の行数。worker skill §2 の横展開の既定の上限と同じで、tests/package/50-diff-limit.sh が突き合わせる）。
const diffLimit = 500

// signs は段の estimate に乗せる詰まりの兆し（ADR-0017 決めたこと 11）を、課題の worktree の git で数える。
// no-commit: worktree の HEAD の commit から見込みの分より長く経った。large-diff: origin/HEAD との merge-base から
// 作業ツリーまでの変更（追跡しているファイル。テストを除く）が diffLimit 行を超えた。worktree が無い・git で読めない兆しは数えない。
// from は積んだ課題の分かれ目（信じられる stacked_base）で、空でなければ merge-base の代わりにそこから数える（前の課題の変更を数えない。
// ADR-0067 決めたこと 9）。
func signs(wt, from string, est int, now time.Time) []string {
	if wt == "" {
		return nil
	}
	git := func(args ...string) (string, bool) {
		out, err := spawn.WorktreeCommand(wt, args...).Output() // .git の消えた worktree で、外側の repo を数えない
		return strings.TrimSpace(string(out)), err == nil
	}
	var s []string
	if out, ok := git("log", "-1", "--format=%ct"); ok {
		if ct, err := strconv.ParseInt(out, 10, 64); err == nil && now.Sub(time.Unix(ct, 0)) > time.Duration(est)*time.Minute {
			s = append(s, "no-commit")
		}
	}
	base, ok := from, from != ""
	if !ok {
		base, ok = git("merge-base", "HEAD", "origin/HEAD")
	}
	if ok {
		if out, ok := git("diff", "--numstat", "--no-renames", base); ok && changedLines(out) > diffLimit {
			s = append(s, "large-diff")
		}
	}
	return s
}

func changedLines(numstat string) int {
	n := 0
	for _, ln := range strings.Split(numstat, "\n") {
		f := strings.SplitN(ln, "\t", 3)
		if len(f) != 3 || isTestPath(f[2]) {
			continue
		}
		a, err1 := strconv.Atoi(f[0])
		d, err2 := strconv.Atoi(f[1])
		if err1 == nil && err2 == nil {
			n += a + d
		}
	}
	return n
}

func isTestPath(p string) bool {
	dirs := strings.Split(p, "/")
	for _, d := range dirs[:len(dirs)-1] {
		if d == "tests" {
			return true
		}
	}
	return strings.Contains(dirs[len(dirs)-1], "_test.")
}
