//go:build !unix

package ledger

import "os/exec"

// killGroupOnCancel は、プロセスグループの無い OS では git だけを止める（残った pipe は WaitDelay で切る）。
func killGroupOnCancel(*exec.Cmd) {}
