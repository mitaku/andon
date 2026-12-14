//go:build unix

package ledger

import (
	"os/exec"
	"syscall"
)

// killGroupOnCancel は、期限を過ぎた git を子（remote helper など）ごと止める。git だけを止めると、子が標準出力か標準エラーの
// pipe を持ち続けて読み取りが終わらない。
func killGroupOnCancel(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
}
