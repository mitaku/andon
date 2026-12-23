//go:build linux

package spawn

import (
	"io"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// ScopeSupported は、端末が残したプロセスを andon issue finish が片付けるか（Linux だけ）。片付けない所では、起動した端末の印も控えない。
const ScopeSupported = true

// Held は、pidfd で持ったプロセスと、持ったまま /proc から読んだ中身。
type Held struct {
	Pid int
	FD  int // pidfd
	UID uint32
	Env map[string]string
	Cwd string
	Cmd []byte // /proc/<pid>/cmdline の中身のまま
}

// PidfdOpen は pidfd_open。検査が差し替え、使えない kernel を作る。
var PidfdOpen = unix.PidfdOpen

// ProcDir は /proc の置き場。検査が差し替える。
var ProcDir = "/proc"

// HoldHook は、/proc を読んでから生きているかを照らす前に呼ぶ。検査が差し替え、読んだあとに pid を替える順を打つ。
var HoldHook = func(int) {}

// Hold は、pid を pidfd で先に持ってから /proc/<pid> を開いて読み、読んだあとに pidfd のプロセスが生きていることを照らす。
// 生きていれば、pid は pidfd を開いてから照らすまで同じプロセスのもので、読んだ中身はそのプロセスのもの。照らせなければ持たない。
func Hold(pid int) (*Held, bool) {
	pfd, err := PidfdOpen(pid, 0)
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

func readHeld(pid, pfd int) (*Held, bool) {
	dfd, err := unix.Open(ProcDir+"/"+strconv.Itoa(pid), unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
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
	HoldHook(pid)
	if unix.PidfdSendSignal(pfd, 0, nil, 0) != nil {
		return nil, false
	}
	return &Held{Pid: pid, FD: pfd, UID: st.Uid, Env: EnvOf(env), Cwd: cwd, Cmd: cmd}, true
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
	h, ok := Hold(pid)
	if !ok {
		return nil, false
	}
	unix.Close(h.FD) //nolint:errcheck // 読み終えた fd で、閉じる誤りに打つ手が無い
	return h.Env, true
}
