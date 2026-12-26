package spawn

import (
	"crypto/rand"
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

// OriginCommand は、origin に届く git（fetch・ls-remote・push）の command を、clone の設定の origin だけに届く形で返す。
// git は同じ名前の remote の URL を設定の全部から集めるので、利用者の git の設定に remote.origin.url があると、fetch と ls-remote は
// 利用者の URL に届き、push は両方に届く。そのときだけ、clone の origin の設定（利用者の URL を除く）を写した、設定と重ならない名前の
// remote に origin を読み替える。値は環境で渡し、URL の中の資格情報を command の引数に出さない。追跡の ref は、写した fetch の設定で
// 今までどおり refs/remotes/origin/ に入る。push の -u は読み替えた名前を upstream に書くので渡さない。
// 利用者の URL が無いときと、origin を名指さない args は、そのまま GitHubHTTPS を通す。git は args を打つ command を組む関数
// （GitDir.Command か、WorktreeCommand に置き場を渡したもの）で、Env を持つ command を返すこと。
func OriginCommand(git func(args ...string) *exec.Cmd, args ...string) *exec.Cmd {
	at := slices.Index(args, "origin")
	if at < 0 || !slices.Contains([]string{"fetch", "ls-remote", "push"}, args[0]) {
		return git(GitHubHTTPS(args...)...)
	}
	// 読めない・origin が無いときは、そのまま打って git に言わせる
	conf, _ := git("config", "-z", "--show-scope", "--get-regexp", `^remote\.origin\.`).Output() //nolint:errcheck // 上のとおり
	name := "andon-origin-" + rand.Text()
	opts, env, users, has := []string{}, []string{}, false, false
	f := strings.Split(string(conf), "\x00") // <scope> NUL <key> LF <値> NUL … 。値の無いキーは LF も無い
	for i := 0; i+1 < len(f); i += 2 {
		key, value, valued := strings.Cut(f[i+1], "\n")
		key = strings.TrimPrefix(key, "remote.origin.")
		if url := key == "url" || key == "pushurl"; url && f[i] != "local" && f[i] != "worktree" {
			users = true
			continue
		}
		has = has || key == "url"
		if !valued {
			opts = append(opts, "-c", "remote."+name+"."+key)
			continue
		}
		k := fmt.Sprintf("ANDON_ORIGIN_%d", i/2)
		opts, env = append(opts, "--config-env=remote."+name+"."+key+"="+k), append(env, k+"="+value)
	}
	if !users {
		return git(GitHubHTTPS(args...)...)
	}
	args = slices.Clone(args)
	args[at] = name
	c := git(GitHubHTTPS(append(opts, args...)...)...)
	c.Env = append(c.Env, env...)
	if !has && c.Err == nil {
		c.Err = errNoOrigin
	}
	return c
}
