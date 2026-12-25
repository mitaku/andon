package spawn

import (
	"errors"
	"fmt"
	"os/exec"
	pathpkg "path"
	"strings"
)

// CheckRemote は、開いた clone の remote のどれかが url の repo を指すかを確かめる。url を名指して fetch する前に打つ。
// OpenGitDir が見るのは置き場が repo の根であることだけで、置き場が別の repo の正しい clone に入れ替わると、その repo に object を取り、
// worktree を作る。origin だけでなくどの remote でもよいのは、fork を origin に、元の repo を upstream に置く clone を通すため。
// 見るのはこの clone の設定に在る remote だけで、利用者の git の設定の remote は、同じ名前でも見ない。
// どちらの URL も git の設定の書き換え（insteadOf）と GitHubHTTPS を通した形で比べる。空の url は断る。誤りの文に、URL の中の資格情報は出さない。
func (g *GitDir) CheckRemote(url string) error {
	if strings.TrimSpace(url) == "" {
		return fmt.Errorf("%s の remote と照らす URL が空", g.path)
	}
	eff, err := g.Output(GitHubHTTPS("ls-remote", "--get-url", url)...)
	if err != nil {
		return err
	}
	urls, err := g.localRemotes()
	if err != nil {
		return err
	}
	want, has := remoteKey(eff), []string{}
	for _, raw := range urls {
		u, err := g.rewritten(raw)
		if err != nil {
			return err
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

// localRemotes は、この clone の設定（git config --local）に在る remote の URL を、remote ごとに 1 つ（git が fetch に使う、初めの
// 空でない値）、書かれた順に返す。git remote -v は利用者の git の設定の remote も混ぜ、同じ名前なら利用者の URL を先に出すので使わない。
func (g *GitDir) localRemotes() ([]string, error) {
	conf, err := g.Output("config", "--local", "--includes", "-z", "--get-regexp", `^remote\..*\.url$`)
	var ee *exec.ExitError
	if err != nil && (!errors.As(err, &ee) || ee.ExitCode() != 1) { // 1 は「無い」
		return nil, err
	}
	urls, seen := []string{}, map[string]bool{}
	for _, kv := range strings.Split(conf, "\x00") {
		name, u, _ := strings.Cut(kv, "\n")
		if u != "" && !seen[name] {
			seen[name] = true
			urls = append(urls, u)
		}
	}
	return urls, nil
}

// rewritten は、git の設定の書き換え（insteadOf）と GitHubHTTPS を通した URL を返す。URL を ls-remote --get-url の引数に渡すと、
// 同じ名前の remote が在るときはその remote の URL になるので、ここだけの名前の remote に入れて読む。値は環境で渡し、URL の中の資格情報を
// command の引数（ほかの process から見える）に出さない。
func (g *GitDir) rewritten(url string) (string, error) {
	const name, env = "andon-check-remote", "ANDON_CHECK_REMOTE_URL"
	c := g.Command(GitHubHTTPS("--config-env=remote."+name+".url="+env, "ls-remote", "--get-url", name)...)
	c.Env = append(c.Env, env+"="+url)
	b, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("%s の remote の URL を読めない: %w", g.path, err)
	}
	return strings.TrimSpace(string(b)), nil
}

// remoteKey は remote の URL を、同じ repo か比べる形（<host>/<path>。手元の repo はパス）にする。scheme・資格情報・既定のポート・
// 「?」の後ろ・重なった「/」・末尾の「/」と「.git」を落とす。GitHub は owner と名前の大文字と小文字を分けず、www. と ssh. の名前でも
// 同じ repo を返すので、github.com の小文字に揃える。ssh の設定が付けた別名のホストは、どこを指すか分からないので別の repo と読む。
func remoteKey(url string) string {
	scheme, rest, ok := strings.Cut(url, "://")
	if !ok {
		first, path, _ := strings.Cut(url, "/")
		if !strings.ContainsAny(first, "@:") { // 手元のパス
			return trimRepo(url)
		}
		// scp の形（[<user>@]<host>:<path>）
		host, head, _ := strings.Cut(first[strings.LastIndex(first, "@")+1:], ":")
		rest = host + "/" + head + "/" + path
	}
	if scheme == "file" && ok {
		return trimRepo(strings.TrimPrefix(rest, "localhost"))
	}
	rest, _, _ = strings.Cut(rest, "?")
	rest, _, _ = strings.Cut(rest, "#")
	host, path, _ := strings.Cut(rest, "/")
	host = strings.ToLower(host[strings.LastIndex(host, "@")+1:])
	if port, known := map[string]string{"https": ":443", "http": ":80", "ssh": ":22"}[scheme]; ok && known {
		host = strings.TrimSuffix(host, port)
	}
	switch host {
	case "www.github.com", "ssh.github.com", "ssh.github.com:443":
		host = "github.com"
	}
	key := trimRepo(host + "/" + path)
	if host == "github.com" {
		key = strings.ToLower(key)
	}
	return key
}

// trimRepo は、重なった「/」を 1 つにし、末尾の「/」と「.git」（手元の repo の .git のフォルダも）を落とす。
func trimRepo(p string) string {
	return strings.TrimSuffix(strings.TrimSuffix(pathpkg.Clean(p), "/.git"), ".git")
}
