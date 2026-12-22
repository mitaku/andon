package spawn

// githubSSH は、HTTPS に書き換える github.com の SSH の URL の頭（scp の形と ssh:// の形）。
var githubSSH = []string{"git@github.com:", "ssh://git@github.com/"}

// GitHubHTTPS は、github.com の SSH の URL を HTTPS に書き換える git の引数（-c の組）に args を続けたものを返す。サブコマンドの前に置く。
// セルに SSH 鍵は無いので、SSH の origin を読むには要る。書き換える形を足すときは githubSSH に足す。
func GitHubHTTPS(args ...string) []string {
	out := make([]string, 0, 2*len(githubSSH)+len(args))
	for _, from := range githubSSH {
		out = append(out, "-c", "url.https://github.com/.insteadOf="+from)
	}
	return append(out, args...)
}
