package ledger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// DecisionsDir は決定の記録の置き場（1件1ファイル）。この置き場を持つ repo の担当の課題の依頼書に、DecisionsLine を足す。
const DecisionsDir = "docs/decisions"

// DecisionsLine は、決定の記録の置き場を持つ repo の担当の課題の依頼書に足す行（playbooks/brief.md の欄の読み方の7つ目）。
// 担当の課題を足す3つの道（andon issue create・andon triage apply・andon retro apply）が、DecisionsBrief を通してこの1つの文を書く。
// 守ることが範囲を狭く書くか、依頼書が直す所や書く形（行末への追記など）を指すと、決定を変える差分に記録を足すことが範囲の外に読めた。
// 担当は依頼書に従って記録を足さず、1回目のレビューで決定の記録が無いと返るか、反論の段で範囲の外と読んで捨てた。
// 行に repo のファイルのパスや名前を書かない。マージのあとの影響（BriefRefs）は、マージした PR のファイルのパスか名前が依頼書に
// あると課題を「影響あり」に数えるので、ファイルの名前を書くと、それに触れたマージのたびに担当の課題を止めさせる。置き場の名前は
// 書くが、同じ名前のファイルは無い（TestBriefLinesReferNoFile が見る）。
const DecisionsLine = "決定の記録: この repo は決定の記録の置き場（" + DecisionsDir + "/）を持つ。" +
	"差分が決定（決まり・約束・設計の選択で、skill や手引きの文だけの決まりも含む）を足すか変えるなら、その記録を置き場に足すことは、" +
	"守ることが範囲を狭く書いていても、依頼書が直す所や書く形を指していても、この課題の範囲の中。書き方（覆すときの印も）は repo の文書に従う。" +
	"担当は範囲の問いを出さずに記録を足し、レビュアーは記録の追加を範囲の外と指さない。"

// DecisionsBrief は、担当の課題（profile が Chief Engineer でもレビュアーでもない課題）の依頼書 text に、repo が決定の記録の置き場を
// 持てば DecisionsLine を足して返す。repo が空か置き場を持たないか担当の課題でなければ text のまま。repo の checkout が読めなければ
// text のままと誤りを返す（呼び手は理由を1行出して足さずに続ける）。
func DecisionsBrief(text, repo, profile string) (string, error) {
	if repo == "" || SettingsKept(profile) {
		return text, nil
	}
	has, err := RepoHasDecisions(repo)
	if err != nil || !has {
		return text, err
	}
	return WithBriefLine(text, DecisionsLine), nil
}

// DecisionsUnread は、repo の決定の記録の置き場を読めなかったときに、呼び手（who）が出す1行（改行なし）。where は行を写す先
// （どの課題の依頼書のどこか。andon issue create は「足した課題の brief.md の末尾」）。
func DecisionsUnread(who, repo, where string, err error) string {
	return fmt.Sprintf("%s: repo %s の決定の記録の置き場（%s）を読めない（続ける。依頼書に「決定の記録:」の行を足していない。記録の置き場を持つ repo なら、%sに次の行を写す: %s）: %v", who, repo, DecisionsDir, where, DecisionsLine, err)
}

// ChiefEngineerProfile は Chief Engineer のプロファイル（chiefengineer.Profile の正）。
const ChiefEngineerProfile = "chief-engineer"

// SettingsKept は、依頼書の Settings 欄と担当向けの行を command が書かない課題（Chief Engineer とレビュアー）のプロファイルか。
func SettingsKept(profile string) bool {
	return profile == ChiefEngineerProfile || strings.HasSuffix(profile, "-review")
}

// decisionsWait は、RepoHasDecisions が origin に聞いて取り直し、木を読むのを待つ長さ。triage と retro の apply は kanban や振り返りの
// 鍵を持ったまま呼ぶので、origin が応答しないと鍵を持ったまま止まる。過ぎたら誤りを返す（呼び手は理由を1行出して続ける）。
var decisionsWait = 60 * time.Second

// RepoHasDecisions は、repo の checkout（GHQ_ROOT の下）から origin に既定の branch を聞いて取り直し（FetchDefaultBranch と同じ）、
// その木が決定の記録の置き場を持つか。fetch していない checkout の古い追跡の木で「無い」と読まない。
// checkout が無い・origin に聞けない・取り直せない・木が読めない・decisionsWait を過ぎたら誤りを返す（読めない木を「無い」と取り違えない）。
// 誤りの文は clone の置き場（GHQ_ROOT の下の絶対パス）を「<repo> の clone」と書く（理由の1行は依頼書や報告に写りうる）。
func RepoHasDecisions(repo string) (bool, error) {
	dir, err := RepoDir(repo)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), decisionsWait)
	defer cancel()
	has, err := repoHasDecisions(ctx, dir)
	if err != nil {
		return false, errors.New(strings.ReplaceAll(err.Error(), dir, repo+" の clone"))
	}
	return has, nil
}

func repoHasDecisions(ctx context.Context, dir string) (bool, error) {
	def := fetchDefaultBranch(ctx, dir)
	if def == "" {
		if ctx.Err() != nil {
			return false, fmt.Errorf("%s で origin の既定の branch を聞いて取り直すのを待つ長さを過ぎた", dir)
		}
		return false, fmt.Errorf("%s で origin の既定の branch を聞いて取り直せない", dir)
	}
	// フォルダの名前で聞くと、ls-tree はフォルダの中でなくフォルダそのものの行（種類つき）を出す。種類で同じ名前のファイルと見分ける
	out, err := gitOut(ctx, dir, "ls-tree", "refs/remotes/origin/"+def, "--", DecisionsDir)
	if err != nil {
		return false, err
	}
	for _, ln := range strings.Split(out, "\n") {
		meta, name, ok := strings.Cut(ln, "\t")
		if !ok {
			continue
		}
		if f := strings.Fields(meta); len(f) == 3 && name == DecisionsDir && f[1] == "tree" {
			return true, nil
		}
	}
	return false, nil
}

// WithBriefLine は、依頼書の末尾に line を足す。同じ行が既にあれば足さない（打ち直しや写しで2行にしない）。
func WithBriefLine(text, line string) string {
	for _, ln := range strings.Split(text, "\n") {
		if strings.TrimRight(ln, " \t\r") == line {
			return text
		}
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + "\n" + line + "\n"
}

// RepoDir は repo（github.com/<owner>/<name>）の checkout の置き場（GHQ_ROOT の下。無ければ ghq root の下）。
func RepoDir(repo string) (string, error) {
	root := os.Getenv("GHQ_ROOT")
	if root == "" {
		out, err := exec.Command("ghq", "root").Output()
		if err != nil {
			return "", errors.New("GHQ_ROOT が無い")
		}
		root = strings.TrimSpace(string(out))
	}
	return filepath.Join(root, repo), nil
}

// FetchDefaultBranch は、checkout repoDir の origin に既定の branch を聞き、refs/remotes/origin/<branch> に取り直して名前を返す。
// 聞けない・取り直せなければ空。
func FetchDefaultBranch(repoDir string) string {
	return fetchDefaultBranch(context.Background(), repoDir)
}

func fetchDefaultBranch(ctx context.Context, repoDir string) string {
	sym, err := gitOut(ctx, repoDir, "-c", "url.https://github.com/.insteadOf=git@github.com:", "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return ""
	}
	for _, ln := range strings.Split(sym, "\n") {
		if f := strings.Fields(ln); len(f) == 3 && f[0] == "ref:" && f[2] == "HEAD" && strings.HasPrefix(f[1], "refs/heads/") {
			def := strings.TrimPrefix(f[1], "refs/heads/")
			if _, err := gitOut(ctx, repoDir, "fetch", "-q", "origin", "+refs/heads/"+def+":refs/remotes/origin/"+def); err != nil {
				return ""
			}
			return def
		}
	}
	return ""
}

// gitOut は checkout dir で git を打つ。git は資格情報を端末で聞かず（GIT_TERMINAL_PROMPT=0）、dir の上へ repo を探しに行かない
// （clone でないフォルダで、親の repo〈セルの repo など〉を照らさない）。期限のある ctx では git の子（remote helper）ごと止める。
func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CEILING_DIRECTORIES="+filepath.Dir(filepath.Clean(dir)))
	if ctx.Done() != nil {
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
		c.WaitDelay = time.Second
	}
	var errb bytes.Buffer
	c.Stderr = &errb
	out, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v %s", args[0], err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(string(out)), nil
}
