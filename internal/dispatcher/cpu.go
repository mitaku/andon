package dispatcher

import (
	"andon/internal/contract"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// セルの CPU の使い方の記録（docs/dispatcher.md §2.16・§7.2 #33）。巡の終わりにセルで 1 回、前の記録から cpuEvery たっていれば、
// cgroup の cpu.stat と、前の記録からの間に CPU を使ったプロセスを CPUDir() の日ごとの jsonl に 1 行足す。記録するだけで、
// 上限も起動も変えない。読めない・書けないときはログに 1 行（同じ理由は繰り返さない）で、巡は止めない。
const (
	cpuEvery = 5 * time.Minute
	cpuKeep  = 14    // 日ごとのファイルを残す日数。1 週間分を読めるよう、2 週間残す
	cpuTop   = 10    // 1 行に書くプロセスの上位の数
	cpuCmds  = 30    // 1 行に書くコマンドの頭の数。ほかは "-" に足す
	cpuTick  = 10000 // /proc の時間の単位（USER_HZ。Linux では 100 で、1 tick が 10000 マイクロ秒）
)

// 検査が偽の置き場に差し替える
var (
	cpuProcRoot  = "/proc"
	cpuCgroupDir = "/sys/fs/cgroup"
)

// CPUDir は記録の置き場（セルに 1 つ。日ごとの YYYY-MM-DD.jsonl と .last.json）。ダイジェスト（internal/digest）も読む。
func CPUDir() string {
	return filepath.Join(filepath.Dir(filepath.Dir(StatePath("x"))), "cpu")
}

// cpuLast は前の記録（CPUDir()/.last.json）。差を出すための元で、プロセスは pid と起動の時刻の組で引く。
type cpuLast struct {
	At     time.Time          `json:"at"`
	Init   string             `json:"init"` // pid 1 の pid と起動の時刻。替わればコンテナが起き直した
	Usage  int64              `json:"usage_usec"`
	Cgroup map[string]int64   `json:"cgroup"`
	Procs  map[string]cpuSeen `json:"procs"`
	// Split はプロセスごとの Sys を持つ記録か。前の形の記録は Sys を持たず、差を出すと一生分の system になるので、割れを書かない
	Split bool `json:"split,omitempty"`
	// Processes は /proc/stat の processes（ホストの起動から生まれたプロセスの数）。読めなかった記録と前の形の記録は持たない
	Processes *int64 `json:"processes,omitempty"`
}

type cpuSeen struct {
	PPID  int   `json:"ppid"`
	Ticks int64 `json:"ticks"`         // utime+stime+cutime+cstime（自分と、待ち終えた子の分）
	Sys   int64 `json:"sys,omitempty"` // そのうち stime+cstime（カーネルの時間）
	// herdr-core hold（hc の端末の親）だけが持つ: 待ち終えた子の分（cutime+cstime）と、そのうち cstime。前の形の記録は持たない
	Kids    *int64 `json:"kids,omitempty"`
	KidsSys *int64 `json:"kids_sys,omitempty"`
	// hold の直の子（hc の端末）だけが持つ: 端末の頭と課題の印。終わったあとに、最後の記録から終わるまでの分を付け直す先（holdTails）
	Term  bool     `json:"term,omitempty"`
	Cmd   string   `json:"cmd,omitempty"`
	Args  []string `json:"args,omitempty"`
	Issue string   `json:"issue,omitempty"`
	// Recent は hold の直の子が、前の記録までの間に端末の木（自分と子孫）で使った tick。終わった端末へ割る重み。差の無い記録は持たない
	Recent *int64 `json:"recent,omitempty"`
}

// CPULine は記録の 1 行。cgroup は cpu.stat の累計（コンテナの起動から）、delta は前の行からの差。
// baseline は差を出す元が無い行（初めて・前の記録が読めない・コンテナが起き直した・pid 1 の stat が読めない）で、delta・issues・cmds・cmds_split・
// processes・top を持たない。
type CPULine struct {
	At         string              `json:"at"`
	Secs       int64               `json:"secs,omitempty"`
	Baseline   bool                `json:"baseline,omitempty"`
	LimitCPUs  float64             `json:"limit_cpus,omitempty"`
	Cgroup     map[string]int64    `json:"cgroup"`
	Delta      map[string]int64    `json:"delta,omitempty"`
	Issues     map[string]int64    `json:"issues,omitempty"`
	Cmds       map[string]int64    `json:"cmds,omitempty"`
	CmdsSplit  map[string]CPUSplit `json:"cmds_split,omitempty"`
	Processes  *int64              `json:"processes,omitempty"`
	Top        []CPUProc           `json:"top,omitempty"`
	Unassigned *int64              `json:"unassigned_usec,omitempty"`
}

// CPUSplit は cmds の 1 つの頭の、ユーザーの時間とカーネルの時間の割れ。和は cmds の値と同じ。
type CPUSplit struct {
	User   int64 `json:"user_usec"`
	System int64 `json:"system_usec"`
}

// CPUProc は間に CPU を使ったプロセス 1 つ。args は引数の頭（パスや短い語だけ。秘密になりうる形は書かない）。
type CPUProc struct {
	PID   int      `json:"pid"`
	PPID  int      `json:"ppid"`
	Cmd   string   `json:"cmd"`
	Args  []string `json:"args,omitempty"`
	Issue string   `json:"issue,omitempty"`
	Start string   `json:"start,omitempty"`
	Usec  int64    `json:"usec"`
}

type cpuProcInfo struct {
	pid, ppid int
	key       string
	comm      string // /proc/<pid>/stat の括弧の中の名前
	ticks     int64
	sys       int64 // ticks のうち stime+cstime
	kids      int64 // ticks のうち cutime+cstime（待ち終えた子の分）
	kidsSys   int64 // kids のうち cstime
	start     int64 // 起動の時刻（ホストの起動からの tick）
	zombie    bool  // 終わって親に待たれていない（state Z）。子はもう pid 1 に引き取られている
}

// cpu は巡の終わりの記録の段。失敗はログに 1 行で、巡は止めない。
func (c *Dispatcher) cpu(at time.Time) {
	defer func() {
		if r := recover(); r != nil {
			c.cpuLog(fmt.Sprintf("止まった: %v", r))
		}
	}()
	wrote, err := RecordCPU(CPUDir(), at)
	if err != nil {
		c.cpuLog(err.Error())
		return
	}
	if wrote {
		c.cpuLogged = ""
	}
}

func (c *Dispatcher) cpuLog(reason string) {
	if c.cpuLogged == reason {
		return
	}
	c.cpuLogged = reason
	c.logIn(time.Local, "セルの CPU の使い方を記録できない（巡は続ける。次の巡で記録し直す）: %s", reason)
}

// RecordCPU は前の記録から cpuEvery たっていれば 1 行足し、残す日数を過ぎたファイルを消す。足したら true。
func RecordCPU(dir string, at time.Time) (bool, error) {
	at = at.UTC()
	last, lastErr := readCPULast(dir)
	if lastErr == nil && last != nil && at.Sub(last.At) < cpuEvery && !at.Before(last.At) {
		return false, nil
	}
	stat, err := readCgroupStat(filepath.Join(cpuCgroupDir, "cpu.stat"))
	if err != nil {
		return false, err
	}
	procs, err := readProcs()
	if err != nil {
		return false, err
	}
	cpuAfterProcs()
	line := CPULine{At: at.Format(time.RFC3339), Cgroup: stat, LimitCPUs: readCPUMax(filepath.Join(cpuCgroupDir, "cpu.max"))}
	usage := stat["usage_usec"]
	init := ""
	for _, p := range procs {
		if p.pid == 1 {
			init = p.key
		}
	}
	// 累計が戻ったか pid 1 が替わったら、コンテナが起き直した（累計が前より大きくても、前の記録との差に意味が無い）。
	// pid 1 の stat が読めない回は、起き直したかを見分けられないので、前の記録も読めなかった回でも差を出さない
	issues := issueOf(procs)
	holds := holdsOf(procs)
	var recent map[int]int64
	if lastErr != nil || last == nil || usage < last.Usage || init == "" || last.Init != init || !at.After(last.At) {
		line.Baseline = true
	} else {
		recent = fillDelta(&line, last, procs, issues, holds, at)
	}
	forks, forksOK := readForks()
	// 前の記録の processes が負なら記録が壊れている（差が大きな数か溢れた数になる）ので、書かない
	if forksOK && !line.Baseline && last.Processes != nil && *last.Processes >= 0 && forks >= *last.Processes {
		n := forks - *last.Processes
		line.Processes = &n
	}
	next := cpuLast{At: at, Init: init, Usage: usage, Cgroup: stat, Procs: map[string]cpuSeen{}, Split: true}
	if forksOK {
		next.Processes = &forks
	}
	for _, p := range procs {
		seen := cpuSeen{PPID: p.ppid, Ticks: p.ticks, Sys: p.sys}
		if holds[p.pid] {
			kids, kidsSys := p.kids, p.kidsSys
			seen.Kids, seen.KidsSys = &kids, &kidsSys
		}
		if holds[p.ppid] {
			seen.Term = true
			seen.Cmd, seen.Args = cmdOf(p.pid, p.start)
			seen.Issue = issues[p.pid]
			if !line.Baseline {
				r := recent[p.pid]
				seen.Recent = &r
			}
		}
		next.Procs[p.key] = seen
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	// 先に前の記録を書き換えてから行を足す。間で落ちると行が 1 つ欠けるだけで、同じ間を 2 度数えない
	if err := writeCPULast(dir, next); err != nil {
		return false, err
	}
	b, err := json.Marshal(line)
	if err != nil {
		return false, err
	}
	f, err := os.OpenFile(filepath.Join(dir, at.Format("2006-01-02")+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return false, err
	}
	_, werr := f.Write(append(b, '\n'))
	cerr := f.Close()
	if werr != nil {
		return false, werr
	}
	if cerr != nil {
		return false, cerr
	}
	pruneCPU(dir, at)
	if lastErr != nil {
		return true, fmt.Errorf("前の記録が読めないので差を出さずに書いた: %v", lastErr)
	}
	if init == "" {
		// 読めない回が続くと全部の行が baseline になるので、ログに出して分かるようにする（同じ理由は繰り返さない）
		return true, errors.New("pid 1 の stat が読めないので差を出さずに書いた（コンテナが起き直したかを見分けられない）")
	}
	return true, nil
}

// fillDelta は前の記録からの差を行に書く。プロセスの分は attribute で分け、hold の直の子（hc の端末）が間に終わった分は
// holdTails で端末へ付け直す。cgroup の差からプロセスの分の和を引いた残りは unassigned_usec（近似の誤り。負にもなる）に書く。
// hold の直の子ごとに、間に端末の木（自分と子孫）が使った tick を返す（次の間に終わった端末へ割る重み）。
func fillDelta(line *CPULine, last *cpuLast, procs []cpuProcInfo, issues map[int]string, holds map[int]bool, at time.Time) map[int]int64 {
	line.Secs = int64(at.Sub(last.At).Round(time.Second) / time.Second)
	line.Delta = map[string]int64{}
	for k, v := range line.Cgroup {
		if p, ok := last.Cgroup[k]; ok {
			line.Delta[k] = v - p
		}
	}
	used := attribute(last.Procs, procs, false)
	var sys []int64
	if last.Split {
		sys = attribute(last.Procs, procs, true)
	}
	tails := holdTails(last.Procs, procs, holds, used, sys)
	recent := map[int]int64{}
	ppid := map[int]int{}
	for _, p := range procs {
		ppid[p.pid] = p.ppid
	}
	for i, p := range procs {
		if used[i] <= 0 {
			continue
		}
		cur := p.pid
		for depth := 0; depth < 64; depth++ {
			par, ok := ppid[cur]
			if !ok || par == cur {
				break
			}
			if holds[par] {
				recent[cur] += used[i]
				break
			}
			cur = par
		}
	}
	type unit struct {
		pid, ppid int
		cmd       string
		args      []string
		issue     string
		start     string
		used, sys int64
	}
	var units []unit
	for i, p := range procs {
		if used[i] <= 0 {
			continue
		}
		cmd, args := cmdOf(p.pid, p.start)
		u := unit{pid: p.pid, ppid: p.ppid, cmd: cmd, args: args, issue: issues[p.pid], start: p.startAt(), used: used[i]}
		if sys != nil {
			u.sys = sys[i]
		}
		units = append(units, u)
	}
	for _, t := range tails {
		if t.used <= 0 {
			continue
		}
		units = append(units, unit{pid: t.pid, ppid: t.ppid, cmd: t.seen.Cmd, args: t.seen.Args, issue: t.seen.Issue,
			start: cpuProcInfo{start: t.start}.startAt(), used: t.used, sys: t.sys})
	}
	split := map[string]CPUSplit{}
	line.Issues = map[string]int64{}
	cmds := map[string]int64{}
	var sum int64
	var top []CPUProc
	for _, u := range units {
		usec := u.used * cpuTick
		sum += usec
		key := u.issue
		if key == "" {
			key = "-"
		}
		line.Issues[key] += usec
		head := strings.TrimSpace(u.cmd + " " + strings.Join(u.args, " "))
		cmds[head] += usec
		if sys != nil {
			// カーネルの時間は全体の分を超えず、負にしない（引き残りの扱いが全体と別に効くため）
			s := min(max(u.sys, 0), u.used) * cpuTick
			sp := split[head]
			sp.User += usec - s
			sp.System += s
			split[head] = sp
		}
		top = append(top, CPUProc{PID: u.pid, PPID: u.ppid, Cmd: u.cmd, Args: u.args, Issue: u.issue, Usec: usec, Start: u.start})
	}
	sort.SliceStable(top, func(a, b int) bool {
		if top[a].Usec != top[b].Usec {
			return top[a].Usec > top[b].Usec
		}
		return top[a].PID < top[b].PID
	})
	if len(top) > cpuTop {
		top = top[:cpuTop]
	}
	line.Top = top
	line.Cmds = topCmds(cmds)
	if sys != nil {
		line.CmdsSplit = map[string]CPUSplit{}
		for head, sp := range split {
			if _, kept := line.Cmds[head]; !kept {
				head = "-" // topCmds が "-" に足した頭は、割れも "-" に足す
			}
			got := line.CmdsSplit[head]
			got.User += sp.User
			got.System += sp.System
			line.CmdsSplit[head] = got
		}
	}
	rest := line.Delta["usage_usec"] - sum
	line.Unassigned = &rest
	return recent
}

// topCmds はコマンドの頭ごとの和のうち、多い順に cpuCmds 個を残し、ほかを "-" に足す（間の中で終わった検査の時間は待った親の頭に入る）。
func topCmds(cmds map[string]int64) map[string]int64 {
	keys := make([]string, 0, len(cmds))
	for k := range cmds {
		if k != "-" {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(a, b int) bool {
		if cmds[keys[a]] != cmds[keys[b]] {
			return cmds[keys[a]] > cmds[keys[b]]
		}
		return keys[a] < keys[b]
	})
	out := map[string]int64{}
	for i, k := range keys {
		if i < cpuCmds {
			out[k] = cmds[k]
		} else {
			out["-"] += cmds[k]
		}
	}
	if v, ok := cmds["-"]; ok {
		out["-"] += v
	}
	return out
}

// attribute はプロセスごとに、前の記録からの間に使った tick を返す（procs と同じ並び）。自分と待ち終えた子の時間の増え
// （新しいプロセスは全部）から、間に消えたプロセスの前の記録の分を引く。消えたプロセスの時間は、刈り取った祖先の cutime・cstime に
// 移るので、引かないと 2 度数える。引く先は前の記録の親をたどった、今も生きている一番近い祖先で、たどれなければ刈り取り役の pid 1。
// 間に親が替わったプロセスは正しく分けられず、近似になる。祖先が刈り取る前に消えると、消えたプロセスの子は孤児になって pid 1 が
// 刈り取るので、時間は祖先でなく pid 1 の cutime に移る。そのとき祖先の増えより引く分が大きく、引き残りが出る。引き残りは、
// 消えた親を通ってたどり着いた分までを pid 1 で引く（祖先は 0 にする）。たどり着いた祖先が zombie なら、子は終わるときに
// pid 1 へ渡っているので、初めから pid 1 で引く。pid 1 でも引き切れずに負になったら 0 と数える（呼び手が飛ばす）。
// sys なら、stime+cstime（カーネルの時間）だけを同じ分け方で分ける。
func attribute(last map[string]cpuSeen, procs []cpuProcInfo, sys bool) []int64 {
	ticks := func(s cpuSeen) int64 {
		if sys {
			return s.Sys
		}
		return s.Ticks
	}
	now := map[string]bool{}
	byPID := map[int]int{}
	zombie := map[int]bool{}
	used := make([]int64, len(procs))
	for i, p := range procs {
		now[p.key] = true
		byPID[p.pid] = i
		zombie[p.pid] = p.zombie
		own := p.ticks
		if sys {
			own = p.sys
		}
		used[i] = own
		if prev, ok := last[p.key]; ok {
			used[i] = own - ticks(prev)
		}
	}
	gone := map[int]cpuSeen{}
	for k, prev := range last {
		if now[k] {
			continue
		}
		if pid, err := strconv.Atoi(strings.SplitN(k, ":", 2)[0]); err == nil {
			gone[pid] = prev
		}
	}
	orphan := make([]int64, len(procs)) // 消えた親を通ってたどり着いた分（孤児になって pid 1 が刈り取ったかもしれない分）
	for _, prev := range gone {
		pid := prev.PPID
		_, viaDead := gone[pid]
		viaDead = viaDead || zombie[pid]
		// 消えたプロセスの pid が別のプロセスに使い直されていても、消えた方として親をたどる
		for depth := 0; depth < 64; depth++ {
			g, ok := gone[pid]
			if !ok || g.PPID == pid {
				break
			}
			pid = g.PPID
		}
		i, ok := byPID[pid]
		// zombie の祖先は刈り取らない（終わるときに子を pid 1 へ渡した）ので、pid 1 で引く
		if _, dead := gone[pid]; dead || !ok || zombie[pid] {
			i, ok = byPID[1]
		}
		if ok {
			used[i] -= ticks(prev)
			if viaDead {
				orphan[i] += ticks(prev)
			}
		}
	}
	// 自分の tick は減らないので、負になるのは消えたプロセスの分を引いたときだけ。引き残りのうち、消えた親を通った分までを
	// pid 1 へ回す。直の子の分の引き残り（親が SIGCHLD を無視して、カーネルが刈り取った子など）は、どこへも移っていないので回さない
	if init, ok := byPID[1]; ok {
		for i := range used {
			if i == init || used[i] >= 0 {
				continue
			}
			used[init] -= min(-used[i], orphan[i])
			used[i] = 0
		}
	}
	return used
}

// cpuTail は、記録の間に終わった hold の直の子（hc の端末）の、最後の記録から終わるまでの分。
type cpuTail struct {
	pid, ppid int
	seen      cpuSeen
	start     int64
	used, sys int64
}

// holdTails は hold（hc の端末の親の herdr-core hold）の分のうち、待ち終えた子の時間の増え（cutime・cstime）を、間に消えた
// 直の子（前の記録で term の印を持つ端末）へ付け直す（used・sys の hold の分から引き、付け直した分を返す）。hc の端末は
// どれも hold の子なので、裏で回した検査が間に終わると、最後の記録から終わるまでの分が hold の cutime に入り、hold の頭に付いて
// 課題の印も落ちる。付け直す分は、attribute が出した hold の分から hold 自身の時間（utime・stime）の増えを除いたもの。
// 消えた端末が 1 つなら全部、複数なら前の間に端末の木が使った分（recent）で割る。recent を持たない端末がある・和が 0 なら
// 一生の分で、それも 0 なら等分。間に生まれて間に終わった端末は前の記録に無く見分けられないので、同じ間に終わった前の記録の
// 端末があればその分に混ざり、無ければ hold に残る。前の形の記録（hold が kids を持たない）・zombie の hold・付け直す分が
// 0 以下の hold は、今までどおり hold に付ける。
func holdTails(last map[string]cpuSeen, procs []cpuProcInfo, holds map[int]bool, used, sys []int64) []cpuTail {
	now := map[string]bool{}
	for _, p := range procs {
		now[p.key] = true
	}
	var out []cpuTail
	for i, p := range procs {
		prev, ok := last[p.key]
		if !holds[p.pid] || p.zombie || !ok || prev.Kids == nil {
			continue
		}
		type term struct {
			key       string
			pid       int
			start     int64
			seen      cpuSeen
			used, sys int64
		}
		var terms []term
		for k, g := range last {
			if now[k] || !g.Term || g.PPID != p.pid {
				continue
			}
			// 鍵が「pid:起動の時刻」の形でない（壊れた記録の）端末には付けない
			ps := strings.SplitN(k, ":", 2)
			pid, err1 := strconv.Atoi(ps[0])
			if err1 != nil || pid <= 0 || len(ps) != 2 {
				continue
			}
			start, err2 := strconv.ParseInt(ps[1], 10, 64)
			if err2 != nil {
				continue
			}
			terms = append(terms, term{key: k, pid: pid, start: start, seen: g})
		}
		if len(terms) == 0 {
			continue
		}
		// hold 自身の時間の増えを除く。壊れた記録で増えが負に出ても、hold の分より多くは付け直さない
		tail := min(used[i]-((p.ticks-p.kids)-(prev.Ticks-*prev.Kids)), used[i])
		if tail <= 0 {
			continue
		}
		var tailSys int64
		if sys != nil && prev.KidsSys != nil {
			tailSys = min(max(sys[i]-((p.sys-p.kidsSys)-(prev.Sys-*prev.KidsSys)), 0), tail, max(sys[i], 0))
		}
		sort.Slice(terms, func(a, b int) bool { return terms[a].key < terms[b].key })
		// 重みは前の間に端末の木が使った分。全部の端末が持っていて和が正のときだけで、ほかは一生の分、それも 0 なら等分
		weights := make([]float64, len(terms))
		var recentSum, lifeSum float64
		allRecent := true
		for _, tm := range terms {
			if tm.seen.Recent == nil {
				allRecent = false
			} else {
				recentSum += float64(max(*tm.seen.Recent, 0))
			}
			lifeSum += float64(max(tm.seen.Ticks, 0))
		}
		for j, tm := range terms {
			switch {
			case allRecent && recentSum > 0:
				weights[j] = float64(max(*tm.seen.Recent, 0)) / recentSum
			case lifeSum > 0:
				weights[j] = float64(max(tm.seen.Ticks, 0)) / lifeSum
			default:
				weights[j] = 1 / float64(len(terms))
			}
		}
		// 割った端数は、割り切れない分の大きい端末から 1 つずつ足す（和は付け直す分と同じ）
		frac := make([]float64, len(terms))
		var gave int64
		for j := range terms {
			x := float64(tail) * weights[j]
			terms[j].used = int64(x)
			frac[j] = x - float64(terms[j].used)
			gave += terms[j].used
		}
		order := make([]int, len(terms))
		for j := range order {
			order[j] = j
		}
		sort.SliceStable(order, func(a, b int) bool { return frac[order[a]] > frac[order[b]] })
		for n := 0; gave < tail; n++ {
			terms[order[n%len(order)]].used++
			gave++
		}
		// カーネルの時間は端末の分に比べて割り、端数はまだ端末の分に届いていない端末に足す（どの端末でも端末の分を超えない）
		var gaveSys int64
		for j := range terms {
			terms[j].sys = int64(float64(tailSys) * float64(terms[j].used) / float64(tail))
			gaveSys += terms[j].sys
		}
		for j := 0; gaveSys < tailSys && j < len(terms); j++ {
			add := min(terms[j].used-terms[j].sys, tailSys-gaveSys)
			terms[j].sys += add
			gaveSys += add
		}
		for _, tm := range terms {
			out = append(out, cpuTail{pid: tm.pid, ppid: p.pid, seen: tm.seen, start: tm.start, used: tm.used, sys: tm.sys})
		}
		used[i] -= tail
		if sys != nil {
			sys[i] -= tailSys
		}
	}
	return out
}

// holdsOf は herdr-core hold（hc の端末の親）の pid を返す。名前が herdr-core のプロセスだけ、引数の 1 つ目が hold かを見る。
func holdsOf(procs []cpuProcInfo) map[int]bool {
	out := map[int]bool{}
	for _, p := range procs {
		if p.comm != "herdr-core" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(cpuProcRoot, strconv.Itoa(p.pid), "cmdline"))
		cpuAfterRead(p.pid)
		if err != nil || !cpuSame(p.pid, p.start) {
			continue
		}
		argv := strings.Split(string(b), "\x00")
		if len(argv) > 1 && filepath.Base(argv[0]) == "herdr-core" && argv[1] == "hold" {
			out[p.pid] = true
		}
	}
	return out
}

// cpuAfterProcs は検査が、stat を読んだあと cmdline・cwd を読む前に、pid を別のプロセスに使い直させる継ぎ目。
// cpuAfterRead は、cmdline・comm・cwd を読んだあと cpuSame で照らす前に使い直させる継ぎ目
var (
	cpuAfterProcs = func() {}
	cpuAfterRead  = func(int) {}
)

// cpuSame は pid がいまも、stat を読んだときと同じ起動の時刻のプロセスか。cmdline・comm・cwd を読んだ「あと」に照らす。
// 同じ pid の起動の時刻（10 ms の tick）は使い直すたびに増えるか同じで、同じになるのは 10 ms の中で pid を一巡して
// 同じ番号を割り当てたときだけなので起きないと見る。そのため読んだあとの照らしで同じ時刻なら、stat を読んでから照らすまで
// プロセスは替わっておらず、読んだものはそのプロセスのものである（消えていれば stat が読めず false）。
func cpuSame(pid int, start int64) bool {
	b, err := os.ReadFile(filepath.Join(cpuProcRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	p, ok := parseProcStat(pid, b)
	return ok && p.start == start
}

var cpuBoot = func() (time.Time, error) {
	b, err := os.ReadFile(filepath.Join(cpuProcRoot, "stat"))
	if err != nil {
		return time.Time{}, err
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "btime "); ok {
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return time.Time{}, err
			}
			return time.Unix(n, 0).UTC(), nil
		}
	}
	return time.Time{}, errors.New("btime が無い")
}

// readForks は /proc/stat の processes（ホストの起動から生まれたプロセスの数）を読む。読めなければ false。
func readForks() (int64, bool) {
	b, err := os.ReadFile(filepath.Join(cpuProcRoot, "stat"))
	if err != nil {
		return 0, false
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "processes "); ok {
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return n, err == nil && n >= 0
		}
	}
	return 0, false
}

func (p cpuProcInfo) startAt() string {
	boot, err := cpuBoot()
	if err != nil {
		return ""
	}
	return boot.Add(time.Duration(p.start) * (time.Second / 100)).Format(time.RFC3339)
}

func readCgroupStat(path string) (map[string]int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	stat := map[string]int64{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) != 2 {
			continue
		}
		n, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			continue
		}
		stat[f[0]] = n
	}
	if _, ok := stat["usage_usec"]; !ok {
		return nil, errors.New(path + " に usage_usec が無い")
	}
	return stat, nil
}

// readCPUMax は cpu.max（「<quota> <period>」）からコア数の上限を出す。上限が無い（max）か読めなければ 0。
func readCPUMax(path string) float64 {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) != 2 {
		return 0
	}
	q, err1 := strconv.ParseFloat(f[0], 64)
	p, err2 := strconv.ParseFloat(f[1], 64)
	if err1 != nil || err2 != nil || p <= 0 {
		return 0
	}
	return q / p
}

func readProcs() ([]cpuProcInfo, error) {
	ents, err := os.ReadDir(cpuProcRoot)
	if err != nil {
		return nil, err
	}
	var procs []cpuProcInfo
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(cpuProcRoot, e.Name(), "stat"))
		if err != nil {
			continue // 読む間に消えた
		}
		p, ok := parseProcStat(pid, b)
		if ok {
			procs = append(procs, p)
		}
	}
	sort.Slice(procs, func(a, b int) bool { return procs[a].pid < procs[b].pid })
	return procs, nil
}

// parseProcStat は /proc/<pid>/stat を読む。名前は括弧の中で空白や括弧を含みうるので、最後の「)」の後ろから数える。
func parseProcStat(pid int, b []byte) (cpuProcInfo, bool) {
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return cpuProcInfo{}, false
	}
	f := strings.Fields(string(b[i+1:]))
	// f[0] は state（3 番目の欄）。ppid は 4、utime・stime・cutime・cstime は 14〜17、starttime は 22
	if len(f) < 20 {
		return cpuProcInfo{}, false
	}
	num := func(k int) int64 {
		n, _ := strconv.ParseInt(f[k], 10, 64) //nolint:errcheck // /proc の stat の欄は数。数でない欄は 0 と数える（CPU の記録は目安）
		return n
	}
	j := bytes.IndexByte(b, '(')
	comm := ""
	if j >= 0 && j < i {
		comm = string(b[j+1 : i])
	}
	p := cpuProcInfo{pid: pid, ppid: int(num(1)), comm: comm, ticks: num(11) + num(12) + num(13) + num(14), sys: num(12) + num(14),
		kids: num(13) + num(14), kidsSys: num(14), start: num(19), zombie: f[0] == "Z"}
	p.key = strconv.Itoa(pid) + ":" + strconv.FormatInt(p.start, 10)
	return p, true
}

// 課題の印は作業フォルダから読む: 担当の worktree（.worktrees/<repo 名>/<slug>-<id>）と、課題の置き場（kanban/issues/<id>）。
// レビュアーが見る PR の head の worktree（<slug>-<id>-r<回>）とレビュアーの課題の置き場（kanban/issues/<id>-r<回>）は、
// 見られる課題の番号と回（<id>-r<回>。レビュアーの課題の id）にする。id の接頭字は andon project create が許す形
// （英大文字で始まる英大文字・数字。internal/create の prefixRe）と同じ。
var (
	cpuWorktree = regexp.MustCompile(`/\.worktrees/[^/]+/[^/]*-([A-Z][A-Z0-9]*-[0-9]+(-r[0-9]+)?)(/|$)`)
	cpuIssueDir = regexp.MustCompile(`/kanban/issues/([A-Z][A-Z0-9]*-[0-9]+(-r[0-9]+)?)(/|$)`)
)

func issueOfCwd(cwd string) string {
	if m := cpuWorktree.FindStringSubmatch(cwd); m != nil {
		return m[1]
	}
	if m := cpuIssueDir.FindStringSubmatch(cwd); m != nil {
		return m[1]
	}
	return ""
}

// issueOf は課題の印をプロセスごとに決める。自分の作業フォルダに無ければ親をたどる（循環と深さは 64 段で切る）。
func issueOf(procs []cpuProcInfo) map[int]string {
	ppid := map[int]int{}
	for _, p := range procs {
		ppid[p.pid] = p.ppid
	}
	start := map[int]int64{}
	for _, p := range procs {
		start[p.pid] = p.start
	}
	own := map[int]string{}
	got := map[int]bool{}
	cwdIssue := func(pid int) string {
		if !got[pid] {
			got[pid] = true
			// 読んだあとで stat と照らし、pid が別のプロセスに使い直されていれば、その作業フォルダを使わない（親をたどる）
			cwd, err := os.Readlink(filepath.Join(cpuProcRoot, strconv.Itoa(pid), "cwd"))
			cpuAfterRead(pid)
			if err == nil && cpuSame(pid, start[pid]) {
				own[pid] = issueOfCwd(cwd)
			}
		}
		return own[pid]
	}
	out := map[int]string{}
	for _, p := range procs {
		pid := p.pid
		for depth := 0; depth < 64 && pid > 0; depth++ {
			if is := cwdIssue(pid); is != "" {
				out[p.pid] = is
				break
			}
			next, ok := ppid[pid]
			if !ok || next == pid {
				break
			}
			pid = next
		}
	}
	return out
}

// cmdOf はコマンドの名前（argv[0] の最後の名前。無ければ comm）と引数の頭を返す。引数は、頭から旗（- で始まる）か
// 値の組（= を含む）の手前までのうち、パスや短い語の形（argShape）を 2 つまで。旗が値を取るかは見分けられないので、
// 旗・値の組・それ以外の形に当たったら、そこで止める（秘密や環境変数の中身を書かない）。tests/run の 1 回
// （tests/lib/run-tests.sh）は、検査の名前を付けずにそこで止める（isRunTests）。start は stat で読んだ起動の時刻で、
// 読んだあとで pid が別のプロセスに使い直されていれば（cpuSame）、名前を付けない。
func cmdOf(pid int, start int64) (string, []string) {
	dir := filepath.Join(cpuProcRoot, strconv.Itoa(pid))
	b, err := os.ReadFile(filepath.Join(dir, "cmdline"))
	argv := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
	if err != nil || len(b) == 0 || argv[0] == "" {
		comm, err := os.ReadFile(filepath.Join(dir, "comm"))
		cpuAfterRead(pid)
		if err != nil || !cpuSame(pid, start) {
			return "", nil // 読む間に終わったプロセスには名前を付けない
		}
		return safeWord(strings.TrimSpace(string(comm))), nil
	}
	cpuAfterRead(pid)
	if !cpuSame(pid, start) {
		return "", nil
	}
	cmd := safeWord(filepath.Base(argv[0]))
	var args []string
	for _, a := range argv[1:] {
		if len(args) == 2 || strings.HasPrefix(a, "-") || strings.Contains(a, "=") || !argShape(a) {
			break
		}
		args = append(args, a)
		if isRunTests(a) {
			break
		}
	}
	return cmd, args
}

// isRunTests は tests/run の 1 回の本体（tests/lib/run-tests.sh）か。その後ろの引数は並べる検査の名前で、1 回の頭に
// 最初の検査の名前を付けると、回の全体（待った子の検査の CPU を含む）がその検査の重さに見えるので、ここで止める。
// パスは整えてから見る（tests//lib・tests/lib/../lib・tests/ の中から打った lib/run-tests.sh も同じ本体）。
func isRunTests(a string) bool {
	c := filepath.Clean(a)
	return filepath.Base(c) == "run-tests.sh" && filepath.Base(filepath.Dir(c)) == "lib"
}

var cpuArgChars = regexp.MustCompile(`^[A-Za-z0-9._/+-]+$`)

// argShape は書いてよい引数の形: 英数字と ._/+- だけで 80 字まで。20 字からは、/ か . で始まるか、最後の名前に . を含む
// （ファイルのパス）ものだけ。鍵のような長い語は / を含んでも書かない。
func argShape(a string) bool {
	if len(a) > 80 || !cpuArgChars.MatchString(a) {
		return false
	}
	return len(a) < 20 || strings.HasPrefix(a, "/") || strings.HasPrefix(a, ".") || strings.Contains(filepath.Base(a), ".")
}

// safeWord はコマンドの名前を 40 字までの、英数字と ._+- と空白だけの形にする（ほかの字は _ に替える）。
func safeWord(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= 40 {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune("._+- ", r):
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

func readCPULast(dir string) (*cpuLast, error) {
	b, err := os.ReadFile(filepath.Join(dir, ".last.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var l cpuLast
	if err := json.Unmarshal(b, &l); err != nil || l.At.IsZero() || l.Cgroup == nil {
		return nil, errors.New(filepath.Join(dir, ".last.json") + " の形が読めない")
	}
	return &l, nil
}

func writeCPULast(dir string, l cpuLast) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return contract.WriteFile(filepath.Join(dir, ".last.json"), b)
}

// pruneCPU は日の名前（YYYY-MM-DD.jsonl）が cpuKeep 日より前のファイルを消す。ほかの名前のファイルには触らない。
func pruneCPU(dir string, at time.Time) {
	cut := at.AddDate(0, 0, -cpuKeep).Format("2006-01-02")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		day, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if !ok || e.IsDir() {
			continue
		}
		if _, err := time.Parse("2006-01-02", day); err != nil {
			continue
		}
		if day < cut {
			_ = os.Remove(filepath.Join(dir, e.Name())) //nolint:errcheck // 消せなければ次の記録で消し直す
		}
	}
}
