package dispatcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"andon/internal/contract"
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
// branch の first-parent の上で一番近いタグを git で見つけ、そのタグの commit の時刻より後に既定の branch へマージされた PR の数を
// GitHub の検索で数え（マージの仕方〈squash・merge commit・rebase〉に依らず PR の数）、線の倍に達した段ごとに Chief of Staff へ version を1回積む。数えた結果と知らせた段は控えの Version（repo → 結果）に持ち、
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
	if until, err := time.Parse(time.RFC3339, p.st.GHReset); err == nil && now.Before(until) {
		return // gh の上限で止めている間は GitHub に聞かない（次の回に数える）
	}
	cfg, err := p.l.Config()
	if err != nil {
		p.versionLog("", "config.yaml が読めない: "+err.Error())
		return
	}
	for _, repo := range cfg.Repos {
		tag, at, def, err := sinceTag(repo)
		if err != nil {
			p.versionLog(repo, err.Error())
			continue
		}
		if tag == "" {
			p.versionLog(repo, "")
			delete(p.st.Version, repo)
			continue
		}
		count, err := mergedSince(repo, def, at)
		if err != nil {
			p.versionLog(repo, err.Error())
			continue
		}
		p.versionLog(repo, "")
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
			p.notify("", "version", contract.VersionDetail{Repo: repo, Tag: tag, Count: count, Line: versionLine})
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

// sinceTag は repo の origin の既定の branch で、first-parent の上の一番近いタグと、そのタグの commit の時刻（UTC）と、既定の branch の名前を返す。
// origin にタグが無ければ ""。タグはあるのに first-parent の上に1つも見つからない（別の branch にだけ打つ・浅い clone）ときは誤り。
// タグと既定の branch の先頭は同じ ls-remote の答えから読む（取り直しの間にタグが足されても、古いタグの一覧で新しい先頭を数えない）。
func sinceTag(repo string) (tag, at, def string, err error) {
	dir, err := spawn.RepoPath(repo)
	if err != nil {
		return "", "", "", err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", "", "", fmt.Errorf("checkout が無い: %s", dir)
	}
	if err := versionRepoRoot(dir); err != nil {
		return "", "", "", err
	}
	refs, err := versionGit(dir, "ls-remote", "--symref", "origin", "HEAD", "refs/tags/*")
	if err != nil {
		return "", "", "", err
	}
	head := ""
	tags := map[string][]string{} // commit → タグの名前（注釈つきのタグは ^{} の行の commit）
	for _, ln := range strings.Split(refs, "\n") {
		f := strings.Fields(ln)
		switch {
		case len(f) == 3 && f[0] == "ref:" && f[2] == "HEAD" && strings.HasPrefix(f[1], "refs/heads/"):
			def = strings.TrimPrefix(f[1], "refs/heads/")
		case len(f) == 2 && f[1] == "HEAD":
			head = f[0]
		case len(f) == 2 && strings.HasPrefix(f[1], "refs/tags/"):
			name := strings.TrimPrefix(f[1], "refs/tags/")
			if peeled, ok := strings.CutSuffix(name, "^{}"); ok {
				tags[f[0]] = append(tags[f[0]], peeled)
			} else {
				tags[f[0]] = append(tags[f[0]], name)
			}
		}
	}
	if def == "" || head == "" {
		return "", "", "", errors.New("origin の既定の branch が分からない")
	}
	if len(tags) == 0 {
		return "", "", "", nil
	}
	ref := "refs/remotes/origin/" + def
	if _, err := versionGit(dir, "fetch", "-q", "--no-tags", "origin", "+refs/heads/"+def+":"+ref); err != nil {
		return "", "", "", err
	}
	list, err := versionGit(dir, "rev-list", "--first-parent", head) // ls-remote で読んだ先頭まで（取り直したあとに進んだ分は数えない）
	if err != nil {
		return "", "", "", err
	}
	for _, sha := range strings.Fields(list) {
		if names := tags[sha]; len(names) > 0 {
			sort.Strings(names)
			when, err := versionGit(dir, "show", "-s", "--format=%ct", sha)
			if err != nil {
				return "", "", "", err
			}
			sec, err := strconv.ParseInt(when, 10, 64)
			if err != nil {
				return "", "", "", fmt.Errorf("タグの commit の時刻が読めない: %s", when)
			}
			return names[len(names)-1], time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05Z"), def, nil
		}
	}
	if shallow, err := versionGit(dir, "rev-parse", "--is-shallow-repository"); err == nil && shallow == "true" {
		return "", "", "", fmt.Errorf("checkout が浅い clone で、%s の first-parent の上にタグが届かない", def)
	}
	return "", "", "", fmt.Errorf("origin にタグはあるが、%s の first-parent の上に1つも無い", def)
}

// mergedSince は repo（host/owner/repo）の既定の branch へ、時刻 at より後にマージされた PR の数を GitHub の検索で数える。
// タグの commit はそのタグの前のマージなので数えない。待つのは versionTimeout まで。
func mergedSince(repo, def, at string) (int, error) {
	parts := strings.SplitN(repo, "/", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return 0, fmt.Errorf("repo が host/owner/repo の形でない: %s", repo)
	}
	q := fmt.Sprintf("repo:%s/%s is:pr is:merged base:%s merged:>%s", parts[1], parts[2], def, at)
	out, err := versionRun("gh", "api", "--hostname", parts[0], "-X", "GET", "search/issues", "-f", "q="+q, "-f", "per_page=1", "--jq", ".total_count")
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(out)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("gh の検索の答えが数でない: %q", out)
	}
	return n, nil
}

// versionRepoRoot は、dir そのものが git の repo であることを確かめる。読めなければ git の理由の 1 行を添える。
func versionRepoRoot(dir string) error {
	if _, err := versionGit(dir, "rev-parse", "--git-dir"); err != nil {
		return fmt.Errorf("checkout を git の repo として読めない: %s（%v）", dir, err)
	}
	return nil
}

// versionGitDir は、clone の置き場 dir の git の置き場（dir/.git が在ればそれ、無ければ dir。bare の repo）を、環境変数の形で返す。
// GIT_DIR を渡すと git は上のフォルダを辿らない。渡さないと、dir が repo でないとき（作りかけの clone・repo でないフォルダを指す
// symlink・確かめたあとの差し替え）に、外側の repo（GHQ_ROOT を囲む repo）のタグと既定の branch を clone のものとして数える。
// internal/triage の cloneGitDir と同じ。打つのは作業ツリーを要らない git だけなので、GIT_WORK_TREE は渡さない。
func versionGitDir(dir string) string {
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
		return "GIT_DIR=" + filepath.Join(dir, ".git")
	}
	return "GIT_DIR=" + dir
}

// SSH 鍵はセルに無いので、github.com の SSH の URL は HTTPS で読む（internal/triage の gitIn と同じ）。
// 待つのは versionTimeout まで。過ぎたら git を止め、子のプロセスが出力を握っていても少し待って諦める。
func versionGit(dir string, args ...string) (string, error) {
	return versionRun("git", append([]string{"-C", dir, "-c", "url.https://github.com/.insteadOf=git@github.com:"}, args...)...)
}

func versionRun(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), versionTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if name == "git" {
		c.Env = append(c.Env, versionGitDir(args[1])) // -C <dir>
	}
	c.WaitDelay = 5 * time.Second
	var errb strings.Builder
	c.Stderr = &errb
	out, err := c.Output()
	sub := args[0]
	if name == "git" {
		sub = args[4] // -C <dir> -c <insteadOf> の後ろ
	}
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s %s: %s 待っても返らない", name, sub, versionTimeout)
	}
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		return "", fmt.Errorf("%s %s: %v %s", name, sub, err, msg)
	}
	return strings.TrimSpace(string(out)), nil
}
