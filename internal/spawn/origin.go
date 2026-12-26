package spawn

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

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

var errNoOrigin = errors.New("clone の設定に origin の URL が無い（利用者の git の設定の origin は使わない）")

// originEntry は git の設定の remote.origin.<key> の1件。user は、clone の設定（worktree の設定も）でない所に在るもの。
type originEntry struct {
	key, value   string
	valued, user bool
}

// originConf は、git の設定の全部から remote.origin.* を git が読む順に返す。無ければ空、読めなければ誤り。
func originConf(git func(args ...string) *exec.Cmd) ([]originEntry, error) {
	out, err := git("config", "-z", "--show-scope", "--get-regexp", `^remote\.origin\.`).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 { // 1 は「無い」
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("git の設定の origin を読めない: %w", err)
	}
	var es []originEntry
	f := strings.Split(string(out), "\x00") // <scope> NUL <key> LF <値> NUL … 。値の無いキーは LF も無い
	for i := 0; i+1 < len(f); i += 2 {
		k, v, valued := strings.Cut(f[i+1], "\n")
		es = append(es, originEntry{key: strings.TrimPrefix(k, "remote.origin."), value: v, valued: valued, user: f[i] != "local" && f[i] != "worktree"})
	}
	return es, nil
}

// OriginCommand は、origin に届く git（fetch・ls-remote・push）の command を、clone の設定の origin だけに届く形で返す。
// git は同じ名前の remote の URL を設定の全部から集めるので、利用者の git の設定に remote.origin.url があると、fetch と ls-remote は
// 利用者の URL に届き、push は両方に届く。origin を、clone の origin の設定（利用者の URL を除く）を写した仮の名前の remote に読み替える。
// 名前は設定の中身から決まる（利用者の設定の名前と重ならず、同じ誤りの文は回ごとに変わらない）。値は環境で渡し、URL の中の資格情報を
// command の引数に出さない。追跡の ref は、写した fetch の設定で今までどおり refs/remotes/origin/ に入る。
//
// push は、利用者の URL が無ければ origin のまま打つ（pre-push の hook に渡る remote の名前を変えない）。読み替えた名前が upstream に
// 残るので、push の -u は断る。clone に origin が無い・設定を読めないときは、打たずに誤りを返す。
// git は args を打つ command を組む関数（GitDir.Command か、WorktreeCommand に置き場を渡したもの）で、Env を持つ command を返すこと。
func OriginCommand(git func(args ...string) *exec.Cmd, args ...string) *exec.Cmd {
	at := slices.Index(args, "origin")
	if at < 0 || !slices.Contains([]string{"fetch", "ls-remote", "push"}, args[0]) {
		return git(GitHubHTTPS(args...)...)
	}
	refuse := func(err error) *exec.Cmd {
		c := git(GitHubHTTPS(args...)...)
		if c.Err == nil {
			c.Err = err
		}
		return c
	}
	es, err := originConf(git)
	if err != nil {
		return refuse(err)
	}
	name := fmt.Sprintf("andon-origin-%x", sha256.Sum256(fmt.Appendf(nil, "%#v", es)))[:32]
	// git 2.48 からの fetch が refs/remotes/<仮の名前>/HEAD を作るのを止める（前の git は読まない設定）
	opts, env, users, has := []string{"-c", "remote." + name + ".followRemoteHEAD=never"}, []string{}, false, false
	for i, e := range es {
		if e.user && (e.key == "url" || e.key == "pushurl") {
			users = true
			continue
		}
		has = has || e.key == "url"
		if !e.valued {
			opts = append(opts, "-c", "remote."+name+"."+e.key)
			continue
		}
		k := fmt.Sprintf("ANDON_ORIGIN_%d", i)
		opts, env = append(opts, "--config-env=remote."+name+"."+e.key+"="+k), append(env, k+"="+e.value)
	}
	switch {
	case !has:
		return refuse(errNoOrigin)
	case args[0] == "push" && (slices.Contains(args, "-u") || slices.Contains(args, "--set-upstream")):
		return refuse(errors.New("origin への push に -u は渡せない（読み替えた remote の名前が upstream に残る）"))
	case args[0] == "push" && !users:
		return git(GitHubHTTPS(args...)...)
	}
	args = slices.Clone(args)
	args[at] = name
	c := git(GitHubHTTPS(append(opts, args...)...)...)
	c.Env = append(c.Env, env...)
	return c
}
