//go:build linux

package issue

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"andon/internal/spawn"
)

// ancestors は、自分と祖先の pid（止めない）。
func ancestors() map[int]bool {
	skip := map[int]bool{1: true}
	for p := os.Getpid(); p > 1 && !skip[p]; {
		skip[p] = true
		b, err := os.ReadFile(spawn.ProcDir + "/" + strconv.Itoa(p) + "/stat")
		if err != nil {
			break
		}
		// comm は括弧に包まれ、空白や括弧を含みうるので、最後の ")" のあとから読む（state ppid …）
		i := strings.LastIndexByte(string(b), ')')
		if i < 0 {
			break
		}
		f := strings.Fields(string(b[i+1:]))
		if len(f) < 2 {
			break
		}
		next, err := strconv.Atoi(f[1])
		if err != nil {
			break // 親の番号が読めなければ、そこで辿るのをやめる
		}
		p = next
	}
	return skip
}

// reapRounds は、止めたあと /proc を読み直す回数の上限。止めている間に同じ印で起き直したプロセス（再起動の輪が起動した
// 新しいサーバーなど）も止める。
const reapRounds = 5

// reapScopes は、HC_SCOPE と HC_TERMINAL_ID が scopes のどれかと合い、同じユーザーのプロセスを止める（TERM、待って KILL）。止めたあと /proc を
// 読み直し、同じ印のプロセスが無くなるまで reapRounds 回まで繰り返す。止めないプロセスのうち、cwd が roots の下のものは left に返す。
// pidfd を使えないか /proc を一覧できなければ、unread にわけを返す（何も無かったとは読まない）。
func reapScopes(scopes []termScope, roots []string) (stopped, failed, left []proc, unread string) {
	want := map[string]map[string]bool{} // HC_SCOPE → HC_TERMINAL_ID の並び（同じ印を2つの端末が控えても、どちらの番号も照らす）
	for _, s := range scopes {
		if s.scope != "" {
			if want[s.scope] == nil {
				want[s.scope] = map[string]bool{}
			}
			want[s.scope][s.addr] = true
		}
	}
	if len(want) == 0 && len(roots) == 0 {
		return nil, nil, nil, ""
	}
	// pidfd を使えない kernel では spawn.Hold がどの pid でも失敗し、黙って何も止めない。自分で先に確かめる
	if fd, err := spawn.PidfdOpen(os.Getpid(), 0); err != nil {
		return nil, nil, nil, "pidfd を開けない: " + err.Error()
	} else {
		unix.Close(fd) //nolint:errcheck // 確かめただけの fd で、閉じる誤りに打つ手が無い
	}
	skip := ancestors()
	for round := 0; ; round++ {
		targets, l, ok := scanScopes(want, roots, skip)
		if !ok {
			return stopped, failed, left, "/proc を一覧できない"
		}
		left = l
		if len(targets) == 0 {
			return stopped, failed, left, ""
		}
		if round == reapRounds {
			// 上限まで止めても同じ印のプロセスが起き直す: 止めずに名前を出す
			for _, h := range targets {
				failed = append(failed, proc{h.Pid, cmdOf(h.Cmd)})
				unix.Close(h.FD) //nolint:errcheck // 止めないプロセスの fd で、閉じる誤りに打つ手が無い
			}
			return stopped, failed, left, ""
		}
		alive := signalAndWait(targets, unix.SIGTERM)
		alive = signalAndWait(alive, unix.SIGKILL)
		for _, h := range targets {
			if slices.Contains(alive, h) {
				failed = append(failed, proc{h.Pid, cmdOf(h.Cmd)})
				// 止められなかったものは次の回で数え直さない
				skip[h.Pid] = true
			} else {
				stopped = append(stopped, proc{h.Pid, cmdOf(h.Cmd)})
			}
			unix.Close(h.FD) //nolint:errcheck // 止め終えたプロセスの fd で、閉じる誤りに打つ手が無い
		}
	}
}

// scanScopes は /proc を1回読み、止める先（HC_SCOPE と HC_TERMINAL_ID が want の組と合い、同じユーザーのもの。pidfd で持つ）と、
// 止めずに残す worktree のプロセスを返す。/proc を一覧できなければ ok が false。
func scanScopes(want map[string]map[string]bool, roots []string, skip map[int]bool) (targets []*spawn.Held, left []proc, ok bool) {
	ents, err := os.ReadDir(spawn.ProcDir)
	if err != nil {
		return nil, nil, false
	}
	uid := uint32(os.Getuid())
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || skip[pid] {
			continue
		}
		h, ok := spawn.Hold(pid)
		if !ok {
			continue
		}
		if addrs := want[h.Env["HC_SCOPE"]]; h.UID == uid && h.Env["HC_TERMINAL_ID"] != "" && addrs[h.Env["HC_TERMINAL_ID"]] {
			targets = append(targets, h)
			continue
		}
		if h.UID == uid && within(h.Cwd, roots) {
			left = append(left, proc{h.Pid, cmdOf(h.Cmd)})
		}
		unix.Close(h.FD) //nolint:errcheck // 止めないプロセスの fd で、閉じる誤りに打つ手が無い
	}
	return targets, left, true
}

// signalAndWait は、持ったプロセスに pidfd で合図を送り、reapWait まで終わりを待って、まだ生きているものを返す。
func signalAndWait(hs []*spawn.Held, sig unix.Signal) []*spawn.Held {
	var alive []*spawn.Held
	for _, h := range hs {
		if unix.PidfdSendSignal(h.FD, sig, nil, 0) == nil {
			alive = append(alive, h)
		}
	}
	deadline := time.Now().Add(reapWait)
	for len(alive) > 0 {
		fds := make([]unix.PollFd, len(alive))
		for i, h := range alive {
			fds[i] = unix.PollFd{Fd: int32(h.FD), Events: unix.POLLIN}
		}
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		if _, err := unix.Poll(fds, int(left.Milliseconds())+1); err != nil && err != unix.EINTR {
			break
		}
		var still []*spawn.Held
		for i, h := range alive {
			if fds[i].Revents == 0 {
				still = append(still, h)
			}
		}
		alive = still
	}
	return alive
}
