//go:build linux

package spawn

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// holdDir は dir を開いて持ち、git の -C に渡すパス（子の fd 3）と、開いたフォルダの本当のパスを返す。
func holdDir(dir string) (at, real string, held []*os.File, err error) {
	if dir == "" {
		return dir, "", nil, errNoWorktree
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return dir, "", nil, &os.PathError{Op: "open", Path: dir, Err: err}
	}
	f := os.NewFile(uintptr(fd), dir)
	if real, err = os.Readlink("/proc/self/fd/" + strconv.Itoa(fd)); err != nil {
		f.Close() //nolint:errcheck // 先の失敗を返す
		return dir, "", nil, err
	}
	return "/proc/self/fd/3", real, []*os.File{f}, nil
}
