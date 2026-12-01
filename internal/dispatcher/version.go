package dispatcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"time"

	"andon/internal/spawn"
)

// versionLine は前のタグから main に入った変更（PR）の数の線（dispatcher.md §2.15。仮の数で、オーナーの好みで直す）。
// 線の倍（50・100・150 …）に達するたびに1回 version を積む。
const versionLine = 50

// versionEvery は repo を読み直す間（dispatcher.md §2.15）。数は PR がマージされたときにしか変わらず、読むたびに origin へ取りに行くので、巡ごとには読まない。
const versionEvery = 30 * time.Minute

// versionTimeout は git を1回打って待つ上限（dispatcher.md §2.15）。巡は控えの lock を持ったまま数えるので、
// origin が返らないときに巡ごと止めない（止まると drain が lock を取れず、通知が届かない）。検査が差し替える。
var versionTimeout = 2 * time.Minute

// VersionSeen は repo ごとの、前のタグからの変更を最後に数えた結果（控えの Version）。Told は知らせた段（線の倍の数）。
type VersionSeen struct {
	At    string `json:"at"`
	Tag   string `json:"tag"`
	Count int    `json:"count"`
	Told  int    `json:"told,omitempty"`
}

// version は前のタグからの変更の数の段（dispatcher.md §2.15）: kanban の config.yaml の repos ごとに、origin の既定の
// branch の first-parent の上で一番近いタグからの commit の数（squash でマージする repo では PR の数）を数え、
// 線の倍に達した段ごとに Chief of Staff へ version を1回積む。数えた結果と知らせた段は控えの Version（repo → 結果）に持ち、
// 新しいタグを打てば段を捨てて数え直す。タグの無い repo は数えず、控えにも書かない。数えられない repo はログに理由を書く。
// バージョンを上げるかはオーナーが決め、Chief of Staff が持ち出す（ここは届けるだけ）。
// 作業ツリー・手元の branch・手元のタグは動かさない（取り直すのは refs/remotes/origin/<既定の branch> だけで、タグは ls-remote で読む）。
func (p *project) version(now time.Time) {
	c := p.c
	if at, ok := c.versionAt[p.l.Slug]; ok && now.Sub(at) < versionEvery {
		return
	}
	if c.versionAt == nil {
		c.versionAt = map[string]time.Time{}
	}
	c.versionAt[p.l.Slug] = now
	cfg, err := p.l.Config()
	if err != nil {
		p.versionLog("", "config.yaml が読めない: "+err.Error())
		return
	}
	for _, repo := range cfg.Repos {
		tag, count, err := sinceTag(repo)
		if err != nil {
			p.versionLog(repo, err.Error())
			continue
		}
		p.versionLog(repo, "")
		if tag == "" {
			delete(p.st.Version, repo)
			continue
		}
		seen := VersionSeen{At: now.UTC().Format("2006-01-02T15:04:05Z"), Tag: tag, Count: count}
		if old, ok := p.st.Version[repo]; ok && old.Tag == tag {
			seen.Told = old.Told // 同じタグの間は知らせた段を持ち越す。新しいタグなら捨てて数え直す
		}
		stage := count / versionLine
		tell := stage > seen.Told
		if tell {
			seen.Told = stage
		}
		if p.st.Version == nil {
			p.st.Version = map[string]VersionSeen{}
		}
		p.st.Version[repo] = seen
		if tell {
			p.notify("", "version", map[string]any{"repo": repo, "tag": tag, "count": count, "line": versionLine})
		}
	}
	for repo := range p.st.Version {
		if !slices.Contains(cfg.Repos, repo) {
			delete(p.st.Version, repo) // repos から外した repo の結果は捨てる
		}
	}
}

// versionLog は数えられなかった理由をログに残す。同じ repo の同じ理由は1回だけ（読み直すたびに同じ行を書かない）。msg が空なら数えられたので忘れる。
func (p *project) versionLog(repo, msg string) {
	key := p.l.Slug + "|" + repo
	if p.c.versionLogged[key] == msg {
		return
	}
	if p.c.versionLogged == nil {
		p.c.versionLogged = map[string]string{}
	}
	p.c.versionLogged[key] = msg
	if msg != "" {
		p.logf("前のタグからの変更を数えられない（%s。同じ理由の間はこの1行だけ）: %s", repo, msg)
	}
}

// sinceTag は repo の origin の既定の branch で、first-parent の上の一番近いタグと、そこから先の commit の数を返す。
// origin にタグが無ければ ""。タグはあるのに first-parent の上に1つも見つからない（別の branch にだけ打つ・浅い clone）ときは誤り。
func sinceTag(repo string) (string, int, error) {
	dir, err := spawn.RepoPath(repo)
	if err != nil {
		return "", 0, err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", 0, fmt.Errorf("checkout が無い: %s", dir)
	}
	refs, err := versionGit(dir, "ls-remote", "--symref", "origin", "HEAD", "refs/tags/*")
	if err != nil {
		return "", 0, err
	}
	def := ""
	tags := map[string][]string{} // commit → タグの名前（注釈つきのタグは ^{} の行の commit）
	for _, ln := range strings.Split(refs, "\n") {
		f := strings.Fields(ln)
		switch {
		case len(f) == 3 && f[0] == "ref:" && f[2] == "HEAD" && strings.HasPrefix(f[1], "refs/heads/"):
			def = strings.TrimPrefix(f[1], "refs/heads/")
		case len(f) == 2 && strings.HasPrefix(f[1], "refs/tags/"):
			name := strings.TrimPrefix(f[1], "refs/tags/")
			if peeled, ok := strings.CutSuffix(name, "^{}"); ok {
				tags[f[0]] = append(tags[f[0]], peeled)
			} else {
				tags[f[0]] = append(tags[f[0]], name)
			}
		}
	}
	if def == "" {
		return "", 0, errors.New("origin の既定の branch が分からない")
	}
	if len(tags) == 0 {
		return "", 0, nil
	}
	ref := "refs/remotes/origin/" + def
	if _, err := versionGit(dir, "fetch", "-q", "--no-tags", "origin", "+refs/heads/"+def+":"+ref); err != nil {
		return "", 0, err
	}
	list, err := versionGit(dir, "rev-list", "--first-parent", ref)
	if err != nil {
		return "", 0, err
	}
	for i, sha := range strings.Fields(list) {
		if names := tags[sha]; len(names) > 0 {
			sort.Strings(names)
			return names[len(names)-1], i, nil
		}
	}
	if shallow, _ := versionGit(dir, "rev-parse", "--is-shallow-repository"); shallow == "true" {
		return "", 0, fmt.Errorf("checkout が浅い clone で、%s の first-parent の上にタグが届かない", def)
	}
	return "", 0, fmt.Errorf("origin にタグはあるが、%s の first-parent の上に1つも無い", def)
}

// SSH 鍵はセルに無いので、github.com の SSH の URL は HTTPS で読む（internal/triage の gitIn と同じ）。
// 待つのは versionTimeout まで。過ぎたら git を止め、子のプロセスが出力を握っていても少し待って諦める。
func versionGit(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), versionTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "url.https://github.com/.insteadOf=git@github.com:"}, args...)...)
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	c.WaitDelay = 5 * time.Second
	var errb strings.Builder
	c.Stderr = &errb
	out, err := c.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("git %s: %s 待っても返らない", args[0], versionTimeout)
	}
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		return "", fmt.Errorf("git %s: %v %s", args[0], err, msg)
	}
	return strings.TrimSpace(string(out)), nil
}
