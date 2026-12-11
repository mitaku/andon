//go:build !linux

package issue

// procEnv（Linux 以外）は環境を読まない。端末が残したプロセスの片付けは、pidfd を持つ Linux だけでする（Andon のセルは Linux）。
func procEnv(int) (map[string]string, bool) { return nil, false }

// reapScopes（Linux 以外）は何も止めない。
func reapScopes([]termScope, []string) (stopped, failed, left []proc, unread string) {
	return nil, nil, nil, ""
}
