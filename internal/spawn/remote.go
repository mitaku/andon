package spawn

import (
	"crypto/rand"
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
	eff, err := g.effective(url)
	if err != nil {
		return err
	}
	remotes, err := g.localRemotes()
	if err != nil {
		return err
	}
	want, has := remoteKey(eff), []string{}
	for _, urls := range remotes {
		u, err := g.effective(urls...)
		if err != nil {
			return err
		}
		if u == "" {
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

// OriginURL は、clone の設定の origin から git が取る先の URL を返す。利用者の git の設定の origin は見ない（CheckRemote と同じ）。
func (g *GitDir) OriginURL() (string, error) {
	conf, err := g.Output("config", "--local", "--includes", "-z", "--get-all", "remote.origin.url")
	if err != nil {
		return "", errNoOrigin
	}
	u, err := g.effective(strings.Split(strings.TrimSuffix(conf, "\x00"), "\x00")...)
	if err == nil && u == "" {
		err = errNoOrigin
	}
	return u, err
}

// localRemotes は、この clone の設定（git config --local）に在る remote の URL の並び（書かれた順。空の値も）を、remote ごとに返す。
// git remote -v は利用者の git の設定の remote も混ぜ、同じ名前なら利用者の URL を先に出すので使わない。
func (g *GitDir) localRemotes() ([][]string, error) {
	conf, err := g.Output("config", "--local", "--includes", "-z", "--get-regexp", `^remote\..*\.url$`)
	var ee *exec.ExitError
	if err != nil && (!errors.As(err, &ee) || ee.ExitCode() != 1) { // 1 は「無い」
		return nil, err
	}
	remotes, at := [][]string{}, map[string]int{}
	for _, kv := range strings.Split(conf, "\x00") {
		name, u, ok := strings.Cut(kv, "\n")
		if !ok {
			continue // 終わりの空と、値の無いキー
		}
		i, seen := at[name]
		if !seen {
			i = len(remotes)
			at[name], remotes = i, append(remotes, nil)
		}
		remotes[i] = append(remotes[i], u)
	}
	return remotes, nil
}

// effective は、urls を URL に持つ remote から git が取る先の URL を返す（git の設定の書き換え insteadOf と GitHubHTTPS を通す）。
// どの値を使うか（初めの値・空の値の扱い）は git が決める。URL を ls-remote --get-url の引数に渡すと、同じ名前の remote が在るとき
// その remote の URL になるので、利用者の設定と重ならない、回ごとに変わる名前の remote に入れて読む。値は環境で渡し、URL の中の
// 資格情報を command の引数（ほかの process から見える）に出さない。
func (g *GitDir) effective(urls ...string) (string, error) {
	name := "andon-check-" + rand.Text()
	args, env := []string{}, []string{}
	for i, u := range urls {
		k := fmt.Sprintf("ANDON_CHECK_REMOTE_URL_%d", i)
		args = append(args, "--config-env=remote."+name+".url="+k)
		env = append(env, k+"="+u)
	}
	c := g.Command(GitHubHTTPS(append(args, "ls-remote", "--get-url", name)...)...)
	c.Env = append(c.Env, env...)
	b, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("%s の remote の URL を読めない: %w", g.path, err)
	}
	if u := strings.TrimSpace(string(b)); u != name { // 使える URL が無い remote は、名前がそのまま出る
		return u, nil
	}
	return "", nil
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
