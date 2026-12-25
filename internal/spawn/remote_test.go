package spawn

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// CheckRemote は、remote のどれかが url の repo を指せば通し、別の repo の clone と remote の無い repo は断る。
// 誤りの文に URL の中の資格情報を出さない。
func TestCheckRemote(t *testing.T) {
	const url = "https://github.com/example/app"
	for _, c := range []struct {
		name    string
		remotes []string // 名前と URL の組
		ok      bool
	}{
		{"同じ", []string{"origin", url}, true},
		{".git つき", []string{"origin", url + ".git"}, true},
		{"末尾の /", []string{"origin", url + "/"}, true},
		{"大文字", []string{"origin", "https://github.com/Example/App"}, true},
		{"資格情報つき", []string{"origin", "https://x:secret@github.com/example/app.git"}, true},
		{"scp の形の SSH", []string{"origin", "git@github.com:example/app.git"}, true},
		{"ssh:// の形", []string{"origin", "ssh://git@github.com/example/app"}, true},
		{"origin が fork で upstream が元の repo", []string{"origin", "https://github.com/me/app", "upstream", url}, true},
		{"既定のポート", []string{"origin", "https://github.com:443/example/app"}, true},
		{"ssh:// の既定のポート", []string{"origin", "ssh://git@github.com:22/example/app.git"}, true},
		{"443 番の SSH", []string{"origin", "ssh://git@ssh.github.com:443/example/app.git"}, true},
		{"www.", []string{"origin", "https://www.github.com/example/app"}, true},
		{"重なった /", []string{"origin", "https://github.com//example/app"}, true},
		{"ユーザー名の無い scp の形", []string{"origin", "github.com:example/app.git"}, true},
		{"token の問い合わせつき", []string{"origin", url + "?access_token=secret"}, true},
		{"別の repo の問い合わせつき", []string{"origin", "https://github.com/example/other?access_token=secret"}, false},
		{"scheme の無い資格情報つき", []string{"origin", "x:secret@github.com/example/other"}, false},
		{"別のポート", []string{"origin", "https://github.com:8443/example/app"}, false},
		{"ssh の別名のホスト", []string{"origin", "git@github-work:example/app.git"}, false},
		{"別の repo", []string{"origin", "https://x:secret@github.com/example/other"}, false},
		{"名前が前の部分だけ同じ", []string{"origin", url + "2"}, false},
		{"別のホスト", []string{"origin", "https://example.com/example/app"}, false},
		{"remote が無い", nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, g := gitDirFixture(t)
			dir := filepath.Join(t.TempDir(), "clone")
			g("init", "-q", dir)
			for i := 0; i < len(c.remotes); i += 2 {
				g("-C", dir, "remote", "add", c.remotes[i], c.remotes[i+1])
			}
			gd, err := OpenGitDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer gd.Close()
			err = gd.CheckRemote(url)
			if (err == nil) != c.ok {
				t.Errorf("CheckRemote = %v", err)
			}
			if err != nil && (strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "github.com/example/app の clone でない")) {
				t.Errorf("誤りの文: %v", err)
			}
		})
	}
}

// 手元の repo を指す remote は、git の設定の書き換え（insteadOf）を通した URL と比べる。
func TestCheckRemoteInsteadOf(t *testing.T) {
	outer, g := gitDirFixture(t)
	clone := filepath.Join(outer, "clone")
	gd, err := OpenGitDir(clone)
	if err != nil {
		t.Fatal(err)
	}
	defer gd.Close()
	const url = "https://github.com/example/app"
	if err := gd.CheckRemote(url); err == nil {
		t.Error("書き換えの無い clone を通した")
	}
	g("-C", clone, "config", "url.file://"+outer+".insteadOf", url)
	if err := gd.CheckRemote(url); err != nil {
		t.Error(err)
	}
	// HTTPS を SSH に書き換える設定があっても、HTTPS の remote と SSH の remote を同じ repo と読む
	g("-C", clone, "config", "--unset", "url.file://"+outer+".insteadOf")
	g("-C", clone, "config", "url.git@github.com:.insteadOf", "https://github.com/")
	for _, u := range []string{url, "git@github.com:example/app.git"} {
		g("-C", clone, "remote", "set-url", "origin", u)
		if err := gd.CheckRemote(url); err != nil {
			t.Errorf("remote %s: %v", u, err)
		}
	}
	// 手元のパスの別の書き方
	for _, u := range []string{outer + "/.git", "file://localhost" + outer, "file://" + outer + "/"} {
		g("-C", clone, "remote", "set-url", "origin", u)
		if err := gd.CheckRemote(outer); err != nil {
			t.Errorf("remote %s: %v", u, err)
		}
	}
	// 利用者の git の設定に在る remote では通さない
	g("-C", clone, "config", "--unset", "url.git@github.com:.insteadOf")
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	g("config", "--global", "remote.up.url", url)
	if !strings.Contains(g("-C", clone, "remote", "-v"), url) {
		t.Fatal("前提: 利用者の設定の remote が remote -v に出ない")
	}
	if err := gd.CheckRemote(url); err == nil {
		t.Error("利用者の設定の remote で、別の repo の clone を通した")
	}
	if err := gd.CheckRemote(""); err == nil {
		t.Error("空の URL を通した")
	}
	if exec.Command("git", "-C", clone, "remote", "get-url", "origin").Run() != nil {
		t.Error("clone の remote を変えた")
	}
}

// 利用者の git の設定に、clone と同じ名前の remote があっても、clone の設定の URL だけで決める。別の repo の clone を利用者の URL で
// 通さず、正しい clone を利用者の URL で断らない。空の URL は、空か「.」の remote が在っても断る。
func TestCheckRemoteIgnoresUserRemote(t *testing.T) {
	const url, other = "https://github.com/example/app", "https://x:secret@github.com/example/other"
	for _, c := range []struct {
		name        string
		local, user []string // origin の URL（書かれた順）
		url         string
		ok          bool
	}{
		{"別の repo の clone に、利用者の正しい URL", []string{other}, []string{url}, url, false},
		{"正しい clone に、利用者の別の URL", []string{url}, []string{other}, url, true},
		{"SSH の正しい clone に、利用者の別の URL", []string{"git@github.com:example/app.git"}, []string{other}, url, true},
		{"remote の無い clone に、利用者の正しい URL", nil, []string{url}, url, false},
		{"URL が 2 つなら、fetch に使う初めの 1 つ", []string{other, url}, nil, url, false},
		{"別の remote の名前と同じ URL", []string{"up"}, []string{url}, url, false},
		{"初めが空の URL", []string{"", url}, []string{other}, url, gitTakes(t, "", url) == url},
		{"間に空の URL", []string{other, "", url}, nil, url, gitTakes(t, other, "", url) == url},
		{"間に空の URL（逆）", []string{url, "", other}, nil, url, gitTakes(t, url, "", other) == url},
		{"空の URL", []string{"."}, nil, "", false},
		{"空白だけの URL", []string{"."}, nil, " ", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, g := gitDirFixture(t)
			dir := filepath.Join(t.TempDir(), "clone")
			g("init", "-q", dir)
			t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
			for _, u := range c.local {
				g("-C", dir, "config", "--add", "remote.origin.url", u)
			}
			for _, u := range c.user {
				g("config", "--global", "--add", "remote.origin.url", u)
				for _, name := range []string{"up", "andon-check-remote", url, "git@github.com:example/app.git"} { // 照らす URL を名前にした remote も
					g("config", "--global", "--add", "remote."+name+".url", u)
				}
			}
			gd, err := OpenGitDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer gd.Close()
			if err = gd.CheckRemote(c.url); (err == nil) != c.ok {
				t.Errorf("CheckRemote = %v", err)
			}
			if err != nil && strings.Contains(err.Error(), "secret") {
				t.Errorf("誤りの文に資格情報: %v", err)
			}
		})
	}
}

// gitTakes は、URL の並びを持つ remote から、手元の git が取る先の URL（空の値の扱いは git のバージョンで変わる）。
func gitTakes(t *testing.T, urls ...string) string {
	t.Helper()
	_, g := gitDirFixture(t)
	dir := filepath.Join(t.TempDir(), "oracle")
	g("init", "-q", dir)
	for _, u := range urls {
		g("-C", dir, "config", "--add", "remote.origin.url", u)
	}
	return g("-C", dir, "ls-remote", "--get-url", "origin")
}

// clone の設定が include で読むファイルに在る remote も、clone の remote に数える。
func TestCheckRemoteReadsIncludes(t *testing.T) {
	const url = "https://github.com/example/app"
	_, g := gitDirFixture(t)
	d := t.TempDir()
	dir, inc := filepath.Join(d, "clone"), filepath.Join(d, "inc")
	g("init", "-q", dir)
	g("config", "-f", inc, "remote.origin.url", url)
	g("-C", dir, "config", "include.path", inc)
	gd, err := OpenGitDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer gd.Close()
	if err := gd.CheckRemote(url); err != nil {
		t.Error(err)
	}
}
