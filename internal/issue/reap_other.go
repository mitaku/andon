//go:build !linux

package issue

// reapScopes（Linux 以外）は何も止めない。
func reapScopes([]termScope, []string) (stopped, failed, left []proc, unread string) {
	return nil, nil, nil, ""
}
