package spawn

import (
	"fmt"
	"strings"
)

// CheckRemote は、開いた clone の remote のどれかが url の repo を指すかを確かめる。url を名指して fetch する前に打つ。
// OpenGitDir が見るのは置き場が repo の根であることだけで、置き場が別の repo の正しい clone に入れ替わると、その repo に object を取り、
// worktree を作る。origin だけでなくどの remote でもよいのは、fork を origin に、元の repo を upstream に置く clone を通すため。
// どちらの URL も git の設定の書き換え（insteadOf）と GitHubHTTPS を通した形で比べる。誤りの文に、URL の中の資格情報は出さない。
func (g *GitDir) CheckRemote(url string) error {
	eff, err := g.Output(GitHubHTTPS("ls-remote", "--get-url", url)...)
	if err != nil {
		return err
	}
	out, err := g.Output(GitHubHTTPS("remote", "-v")...)
	if err != nil {
		return err
	}
	want, has := remoteKey(eff), []string{}
	for _, ln := range strings.Split(out, "\n") {
		_, u, ok := strings.Cut(ln, "\t")
		u, _, fetch := strings.Cut(u, " (fetch)")
		if !ok || !fetch {
			continue
		}
		k := remoteKey(u)
		if k == want {
			return nil
		}
		has = append(has, k)
	}
	if len(has) == 0 {
		has = []string{"無し"}
	}
	return fmt.Errorf("%s は %s の clone でない（remote は %s）", g.path, want, strings.Join(has, "・"))
}

// remoteKey は remote の URL を、同じ repo か比べる形（<host>/<path>。手元の repo はパス）にする。scheme・資格情報・末尾の「/」と「.git」を落とし、
// GitHub は owner と名前の大文字と小文字を分けないので、github.com は小文字に揃える。
func remoteKey(url string) string {
	scheme, rest, ok := strings.Cut(url, "://")
	if !ok {
		rest = url
		// scp の形（<user>@<host>:<path>）。オーナーの git の設定が HTTPS を SSH に書き換えていると、書き換えたあとにこの形が残る
		if user, path, scp := strings.Cut(url, ":"); scp && strings.Contains(user, "@") && !strings.Contains(user, "/") {
			rest = strings.ToLower(user[strings.LastIndex(user, "@")+1:]) + "/" + strings.TrimLeft(path, "/")
		}
	} else if scheme != "file" {
		host, path, _ := strings.Cut(rest, "/")
		host = strings.ToLower(host[strings.LastIndex(host, "@")+1:])
		rest = host + "/" + path
	}
	rest = strings.TrimSuffix(strings.TrimRight(rest, "/"), ".git")
	if strings.HasPrefix(strings.ToLower(rest), "github.com/") {
		rest = strings.ToLower(rest)
	}
	return rest
}
