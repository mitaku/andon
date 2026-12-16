//go:build linux

package issue

import (
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// reapSupported は、端末が残したプロセスを片付けるか（Linux だけ）。片付けない所では、起動した端末の印も控えない。
const reapSupported = true

// held は、pidfd で持ったプロセスと、持ったまま /proc から読んだ中身。
type held struct {
	pid int
	fd  int // pidfd
	uid uint32
	env map[string]string
	cwd string
	cmd string
}

// pidfdOpen は pidfd_open。検査が差し替え、使えない kernel を作る。
var pidfdOpen = unix.PidfdOpen

// procDir は /proc の置き場。検査が差し替える。
var procDir = "/proc"

// holdHook は、/proc を読んでから生きているかを照らす前に呼ぶ。検査が差し替え、読んだあとに pid を替える順を打つ。
var holdHook = func(int) {}

// hold は、pid を pidfd で先に持ってから /proc/<pid> を開いて読み、読んだあとに pidfd のプロセスが生きていることを照らす。
// 生きていれば、pid は pidfd を開いてから照らすまで同じプロセスのもので、読んだ中身はそのプロセスのもの。照らせなければ持たない。
func hold(pid int) (*held, bool) {
	pfd, err := pidfdOpen(pid, 0)
	if err != nil {
		return nil, false
	}
	h, ok := readHeld(pid, pfd)
	if !ok {
		unix.Close(pfd) //nolint:errcheck // 持つのをやめる fd で、閉じる誤りに打つ手が無い
		return nil, false
	}
	return h, true
}

func readHeld(pid, pfd int) (*held, bool) {
	dfd, err := unix.Open(procDir+"/"+strconv.Itoa(pid), unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, false
	}
	defer unix.Close(dfd) //nolint:errcheck // 辿るだけの fd で、閉じる誤りに打つ手が無い
	var st unix.Stat_t
	if unix.Fstat(dfd, &st) != nil {
		return nil, false
	}
	env, ok := readAt(dfd, "environ")
	if !ok {
		return nil, false
	}
	cmd, _ := readAt(dfd, "cmdline")
	buf := make([]byte, 4096)
	cwd := ""
	if n, err := unix.Readlinkat(dfd, "cwd", buf); err == nil {
		cwd = string(buf[:n])
	}
	holdHook(pid)
	if unix.PidfdSendSignal(pfd, 0, nil, 0) != nil {
		return nil, false
	}
	return &held{pid: pid, fd: pfd, uid: st.Uid, env: envOf(env), cwd: cwd, cmd: cmdOf(cmd)}, true
}

func readAt(dfd int, name string) ([]byte, bool) {
	fd, err := unix.Openat(dfd, name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, false
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close() //nolint:errcheck // 読むだけのファイルで、閉じる誤りに打つ手が無い
	b, err := io.ReadAll(f)
	return b, err == nil
}

// procEnv は pid の環境を、pid を持ってから読む。
func procEnv(pid int) (map[string]string, bool) {
	h, ok := hold(pid)
	if !ok {
		return nil, false
	}
	unix.Close(h.fd) //nolint:errcheck // 読み終えた fd で、閉じる誤りに打つ手が無い
	return h.env, true
}

// ancestors は、自分と祖先の pid（止めない）。
func ancestors() map[int]bool {
	skip := map[int]bool{1: true}
	for p := os.Getpid(); p > 1 && !skip[p]; {
		skip[p] = true
		b, err := os.ReadFile(procDir + "/" + strconv.Itoa(p) + "/stat")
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
	// pidfd を使えない kernel では hold がどの pid でも失敗し、黙って何も止めない。自分で先に確かめる
	if fd, err := pidfdOpen(os.Getpid(), 0); err != nil {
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
				failed = append(failed, proc{h.pid, h.cmd})
				unix.Close(h.fd) //nolint:errcheck // 止めないプロセスの fd で、閉じる誤りに打つ手が無い
			}
			return stopped, failed, left, ""
		}
		alive := signalAndWait(targets, unix.SIGTERM)
		alive = signalAndWait(alive, unix.SIGKILL)
		for _, h := range targets {
			if slices.Contains(alive, h) {
				failed = append(failed, proc{h.pid, h.cmd})
				// 止められなかったものは次の回で数え直さない
				skip[h.pid] = true
			} else {
				stopped = append(stopped, proc{h.pid, h.cmd})
			}
			unix.Close(h.fd) //nolint:errcheck // 止め終えたプロセスの fd で、閉じる誤りに打つ手が無い
		}
	}
}

// scanScopes は /proc を1回読み、止める先（HC_SCOPE と HC_TERMINAL_ID が want の組と合い、同じユーザーのもの。pidfd で持つ）と、
// 止めずに残す worktree のプロセスを返す。/proc を一覧できなければ ok が false。
func scanScopes(want map[string]map[string]bool, roots []string, skip map[int]bool) (targets []*held, left []proc, ok bool) {
	ents, err := os.ReadDir(procDir)
	if err != nil {
		return nil, nil, false
	}
	uid := uint32(os.Getuid())
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || skip[pid] {
			continue
		}
		h, ok := hold(pid)
		if !ok {
			continue
		}
		if addrs := want[h.env["HC_SCOPE"]]; h.uid == uid && h.env["HC_TERMINAL_ID"] != "" && addrs[h.env["HC_TERMINAL_ID"]] {
			targets = append(targets, h)
			continue
		}
		if h.uid == uid && within(h.cwd, roots) {
			left = append(left, proc{h.pid, h.cmd})
		}
		unix.Close(h.fd) //nolint:errcheck // 止めないプロセスの fd で、閉じる誤りに打つ手が無い
	}
	return targets, left, true
}

// signalAndWait は、持ったプロセスに pidfd で合図を送り、reapWait まで終わりを待って、まだ生きているものを返す。
func signalAndWait(hs []*held, sig unix.Signal) []*held {
	var alive []*held
	for _, h := range hs {
		if unix.PidfdSendSignal(h.fd, sig, nil, 0) == nil {
			alive = append(alive, h)
		}
	}
	deadline := time.Now().Add(reapWait)
	for len(alive) > 0 {
		fds := make([]unix.PollFd, len(alive))
		for i, h := range alive {
			fds[i] = unix.PollFd{Fd: int32(h.fd), Events: unix.POLLIN}
		}
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		if _, err := unix.Poll(fds, int(left.Milliseconds())+1); err != nil && err != unix.EINTR {
			break
		}
		var still []*held
		for i, h := range alive {
			if fds[i].Revents == 0 {
				still = append(still, h)
			}
		}
		alive = still
	}
	return alive
}
