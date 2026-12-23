//go:build !linux

package spawn

// ScopeSupported は、端末が残したプロセスを andon issue finish が片付けるか（Linux だけ）。片付けない所では、起動した端末の印も控えない。
const ScopeSupported = false

// procEnv（Linux 以外）は環境を読まない。端末が残したプロセスの片付けは、pidfd を持つ Linux だけでする（Andon のセルは Linux）。
func procEnv(int) (map[string]string, bool) { return nil, false }
