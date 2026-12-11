package spawn

import (
	"os"

	"golang.org/x/sys/unix"
)

// noCTTY は再開の合図を書く端末を開くとき、制御端末にしない旗。
const noCTTY = unix.O_NOCTTY

// IsTerminal は f が端末（TTY）か。文字デバイス（/dev/null・/dev/zero）は端末でない。
func IsTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}
