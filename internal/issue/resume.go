package issue

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"andon/internal/agy"
	"andon/internal/boot"
	"andon/internal/chiefengineer"
	"andon/internal/contract"
	"andon/internal/launch"
	"andon/internal/ledger"
	"andon/internal/spawn"
	"andon/internal/tools"
)

type resumePlan struct {
	DryRun       bool         `json:"dry_run"`
	Fresh        bool         `json:"fresh"`
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Profile      string       `json:"profile"`
	Template     string       `json:"template"`
	Terminal     string       `json:"terminal"`
	Agent        string       `json:"agent,omitempty"`
	AgentState   string       `json:"agent_state"`
	Labels       []string     `json:"labels"`
	Cwd          string       `json:"cwd"`
	Repo         string       `json:"repo,omitempty"`
	Worktree     string       `json:"worktree,omitempty"`
	Branch       string       `json:"branch,omitempty"`
	Commit       string       `json:"commit,omitempty"`
	Reviewer     bool         `json:"reviewer,omitempty"` // profile *-review の子課題（cwd issues/<rev>/。ADR-0012 決めたこと 8）
	Restore      string       `json:"restore,omitempty"`
	Session      string       `json:"session,omitempty"`
	FirstMessage string       `json:"first_message"`
	BriefPath    string       `json:"brief_path"`
	Checks       []startCheck `json:"checks"`
	repoDir      string
	command      *string
	agentLabels  map[string]string // 前の端末のラベル（控えた印 scope を見る）
}

func (p *resumePlan) check(name, result, format string, a ...any) {
	p.Checks = append(p.Checks, startCheck{Name: name, Result: result, Detail: fmt.Sprintf(format, a...)})
}

// ResumeMessage は resume で起動した端末への最初のメッセージ（ADR-0012 決めたこと 3）。
// ハーネスのセッションの続きに入り、セッションの最初の文でないので、オーナーの文を抜く処理が位置で外せない。
// 先頭に送り手の印 [resume]（spawn.Mark）を置き、印で外させる。
func ResumeMessage(slug, id string) string {
	return spawn.Mark(spawn.FromResume, fmt.Sprintf("課題 `%s/%s` の続き。セルが起き直した。worktree は同じ場所に戻した。`kanban list` と git で今の状態を確かめ、続きから。報告・問いは今までどおり。", slug, id))
}

// FreshMessage は --fresh で起動した端末への最初のメッセージ: start の2行に、前の担当の報告を読む1行（ADR-0012 決めたこと 7）。
// guide は指針の行（spawn.Guide()）。担当とレビュアーのときだけ渡す（Chief Engineer には空）。担当には wiki の目録の行（spawn.Wiki()）も続ける。
func FreshMessage(slug, id, brief, report, guide string) string {
	return spawn.FirstMessage(slug, id, brief) + guide + fmt.Sprintf("\n前の担当の会話は続けられなかった。前の担当の報告 `%s`（あれば）を読み、worktree と kanban の今の状態から続ける。", report)
}

// addWorktree は、無くなった worktree を clone から戻し、何で戻したか（branch か commit）を返す。
func (p *resumePlan) addWorktree() (string, error) {
	// clone の git は、確かめた置き場を開いたまま持って打つ（spawn.OpenGitDir）。置き場が差し替わっていれば、外側の repo に worktree を戻さない
	gd, err := spawn.OpenGitDir(p.repoDir)
	if err != nil {
		return "", fail("clone を確かめられない: %v。kanban は変えていない", err)
	}
	defer gd.Close()               //nolint:errcheck // 確かめに開いたフォルダ
	gitAt(gd, "worktree", "prune") //nolint:errcheck // prune は消えた worktree の印を掃くだけで、試すだけ
	mk := func(path string) error { return os.MkdirAll(filepath.Dir(path), 0o755) }
	if strings.HasPrefix(p.Worktree, spawn.WorktreeHome()+string(filepath.Separator)) {
		mk = spawn.MakeWorktreeDir
	}
	if err := mk(p.Worktree); err != nil {
		return "", fail("worktree の置き場を作れない: %v", err)
	}
	add, at := []string{"worktree", "add", "-q", p.Worktree, p.Branch}, "branch "+p.Branch
	if p.Reviewer {
		add, at = []string{"worktree", "add", "-q", "--detach", p.Worktree, p.Commit}, "commit "+p.Commit+"（detached）"
	}
	if _, err := gitAt(gd, add...); err != nil {
		return "", fail("worktree を戻せない: %v。kanban は変えていない", err)
	}
	return at, nil
}

// resume は止まった担当・Chief Engineer を、同じ worktree・branch・cwd でハーネスのセッションの続きから起動する（ADR-0012 決めたこと 3・7・9・11・13）。
// 起動できるのは doing で、端末（kanban の agent）が無い・終わっている・素のシェルの課題だけ。worktree が無ければ戻し（あれば触らない）、
// <profile>-resume の template（Claude 系は --resume <session>、Codex 系は resume <id>、agy は --conversation <id>）で起動する。--fresh は <profile> の template で新しいセッション。
// 記録が無い・最初のメッセージが届かないなら非 0 で止まり、kanban を変えない。届いたら kanban の agent（と session）を書く。
func (c *ctx) resume(stdout, stderr io.Writer, dry, asJSON, fresh bool) error {
	p, err := c.resumePlan(dry, fresh)
	if err != nil {
		return err
	}
	if dry {
		if asJSON {
			stdout.Write(contract.Marshal(p))
		} else {
			p.print(stdout)
		}
		return nil
	}
	id := c.id

	if p.Restore == "add" {
		at, err := p.addWorktree()
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "andon issue: worktree %s を %s で戻した\n", p.Worktree, at)
	}

	if err := boot.TrustFromOS(io.Discard); err != nil {
		fmt.Fprintf(stderr, "andon issue: 信頼の設定を足せない（続ける。信頼の画面が出れば答える）: %v\n", err)
	}
	now, err := c.l.Show(id)
	if err != nil {
		return err
	}
	if s, a := now.Str("status"), now.Str("agent"); s != "doing" || a != p.Agent {
		return fail("%s の kanban が変わった（status %s・agent %s）。起動していない", id, s, a)
	}
	// 依頼書の ## Settings の写しを、起き直す前に予約キーから書き直す（ADR-0053 決めたこと 19。Chief Engineer とレビュアーの課題は触らない）
	if !settingsKept(p.Profile) {
		if _, err := writeSettings(c.l.Dir, p.BriefPath, now, nil, c.reviewerList()); err != nil {
			return fail("依頼書 %s の ## Settings の写しを書き直せない: %v。kanban は変えていない", p.BriefPath, err)
		}
	}
	c.tellReviewers(stderr)
	// hc の名前は live の端末の中で1つなので、素のシェルの端末は起動する前に止める（中身はシェルだけで、失うものは無い）。
	// 印を控えてから止め、消さずに残す。finish が終わった端末として引き、前の端末が残したプロセスを止める（reap.go）
	prevScope := p.agentLabels[spawn.ScopeLabel]
	if p.AgentState == "bare_shell" {
		s, err := retireShell(p.Agent)
		if err != nil {
			return fail("素のシェルの端末 %s を止められない: %v。kanban は変えていない", p.Agent, err)
		}
		prevScope = cmp.Or(s, prevScope)
	}
	kind := launch.LaunchResume
	if fresh {
		kind = launch.LaunchFresh
	}
	rec := launch.Gather(launch.Spec{Role: roleOf(p.Profile), Launch: kind, Issue: id, Profile: p.Profile, Template: p.Template,
		Command: p.command, Session: p.Session, Repo: p.Repo, RepoPath: p.Worktree, Brand: ledger.Brand(p.Profile)})
	// 宣言を満たす: worktree の mise.toml の道具を、hc run の前に入れる（ADR-0063 決めたこと 6・7。満たせなくても起動は続ける）
	tools.Warn(stderr, "andon issue", p.Worktree)
	// agy のレビュアーは、起動の直前に template の行を照らし、作業フォルダを agy の信頼済みに足す（ADR-0070 決めたこと 4・28）
	if ledger.Brand(p.Profile) == agy.Brand {
		home, err := os.UserHomeDir()
		if err == nil {
			err = agy.Ready(home, p.Template, *p.command, p.Cwd)
		}
		if err != nil {
			return fail("%v。hc run を打っていない。kanban は変えていない", err)
		}
	}
	run, err := spawn.Run(p.Terminal, p.Labels, p.Cwd, p.Template, p.FirstMessage)
	if err != nil {
		return fail("%v。kanban は変えていない", err)
	}
	if !run.First.Delivered() {
		why := run.Reason()
		if err := spawn.Discard(run.Address); err != nil {
			return fail("%s（%s）に最初のメッセージが届かない: %s。起動した端末を片付けられない（%v）。kanban は変えていない", run.Address, p.Terminal, why, err)
		}
		return fail("%s（%s）に最初のメッセージが届かない: %s。起動した端末は片付けた。kanban は変えていない", run.Address, p.Terminal, why)
	}
	c.appendLaunch(stderr, rec, run.Address)
	if err := spawn.RecordScope(run.Address); err != nil {
		fmt.Fprintf(stderr, "andon issue: %s\n", spawn.UnrecordedScope(err))
	}
	set := []string{"set", id, "agent=" + run.Address}
	if p.Session != c.issue.Str("session") {
		set = append(set, "session="+p.Session)
	}
	if _, err := c.l.Run("", set...); err != nil {
		return fail("kanban %s に失敗: %v（端末 %s は起きている。kanban の agent を手で直す）", strings.Join(set, " "), err, run.Address)
	}
	// 終わった前の端末は消さずに残す。finish が終わった端末として引き、控えた印で、前の端末が残したプロセスを止める（reap.go）
	if p.Agent != "" && prevScope == "" {
		fmt.Fprintf(stderr, "andon issue: 前の端末 %s は印（HC_SCOPE）の控えが無い（控える前のバージョンで起動したか、印を読めなかったか、端末がもう無い）。%s が残したプロセスは finish で止めない（worktree で動くものは名前だけ出す）\n", p.Agent, p.Agent)
	}
	how := "続きから"
	if fresh {
		how = "新しいセッションで"
	}
	fmt.Fprintf(stdout, "andon issue: %s を %s（%s・%s）で%s起動した。cwd %s", id, run.Address, p.Terminal, p.Template, how, p.Cwd)
	if p.Session != "" {
		fmt.Fprintf(stdout, " session %s", p.Session)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "andon issue: 次: 報告と問いは dispatcher が届ける（止まれば dispatcher が1回起動し直す）。流れは andon issue trace %s --project %s で見る\n", id, c.l.Slug)
	return nil
}

func (c *ctx) resumePlan(dry, fresh bool) (*resumePlan, error) {
	for _, cmd := range []string{"git", "hc"} {
		if _, err := exec.LookPath(cmd); err != nil {
			return nil, fail("%s が無い", cmd)
		}
	}
	slug, id := c.l.Slug, c.id
	p := &resumePlan{DryRun: dry, Fresh: fresh, ID: id, Title: c.issue.Str("title")}
	if !spawn.SlugRe.MatchString(slug) {
		return nil, fail("slug が不正: '%s'（kanban の root のフォルダ名。英小文字・数字・_・-）", slug)
	}
	if s := c.issue.Str("status"); s != "doing" {
		return nil, fail("%s は %s（起動し直せるのは doing だけ。todo なら andon issue start）", id, s)
	}
	p.check("status", "ok", "doing")
	if m := c.issue.Str("machine"); m != "" {
		return nil, fail("%s は machine=%s（別のマシンの端末）。andon issue resume はまだ扱わない", id, m)
	}
	p.Profile = c.issue.Str("profile")
	switch {
	case p.Profile == "":
		return nil, fail("%s に profile が無い", id)
	case !profileRe.MatchString(p.Profile):
		return nil, fail("profile が不正: '%s'", p.Profile)
	case strings.HasSuffix(p.Profile, "-review"):
		// レビュアー: 元の課題（parent）の子。detached worktree を依頼書の commit で戻し、cwd issues/<rev>/ で起動する（ADR-0012 決めたこと 8・13 の 5）
		if c.issue.Str("parent") == "" {
			return nil, fail("%s は profile %s だが parent が無い（dispatcher が起動したレビュアーでない）", id, p.Profile)
		}
		p.Reviewer = true
	}
	p.BriefPath = filepath.Join(c.l.Dir, "issues", id, "brief.md")
	if b, err := os.ReadFile(p.BriefPath); err != nil || len(b) == 0 {
		return nil, fail("%s に依頼書（brief.md）が無い", id)
	}
	p.Terminal = strings.ToLower(slug + "-" + id)
	if !spawn.NameRe.MatchString(p.Terminal) {
		return nil, fail("端末の名前 %s が hc の決まり（a-z 0-9 - _ で32字まで）に合わない", p.Terminal)
	}

	p.Agent, p.AgentState = c.issue.Str("agent"), "none"
	if p.Agent != "" {
		t, err := lookTerm(p.Agent)
		if err != nil {
			return nil, fail("%v", err)
		}
		if t.State == "live" {
			return nil, fail("端末 %s がもう動いている（%s。hc get %s で確かめる）", p.Agent, t.describe(), p.Agent)
		}
		p.AgentState, p.agentLabels = t.State, t.Labels
	}
	p.check("agent", "ok", "端末 %s は %s", or(p.Agent, "（無し）"), p.AgentState)
	live, err := liveTerms()
	if err != nil {
		return nil, err
	}
	if a, ok := live[p.Terminal]; ok && (a != p.Agent || p.AgentState != "bare_shell") {
		return nil, fail("端末 %s（%s）がもう動いている（hc ls で確かめる）", p.Terminal, a)
	}

	p.Cwd = filepath.Join(c.l.Dir, "issues", id)
	if repo := c.issue.Str("repo"); repo != "" {
		repoDir, err := c.writableRepo(repo, p.check)
		if err != nil {
			return nil, err
		}
		p.Repo, p.repoDir = repo, repoDir
		if p.Reviewer {
			if err := c.reviewerRestorePlan(p); err != nil {
				return nil, err
			}
		} else {
			if err := c.restorePlan(p); err != nil {
				return nil, err
			}
			p.Cwd = p.Worktree
		}
	}

	// 続きから起動する口はハーネスの表の Resume の列で決まる（ADR-0070 決めたこと 9）。口の無いブランドは、ほかのハーネスの
	// 記録を探しに行かず誤りにする
	h := ledger.HarnessOf(p.Profile)
	brand := h.Brand
	switch {
	case fresh:
		p.Template = p.Profile
		if h.Session {
			p.Session = spawn.NewSession()
		}
		p.check("session", "ok", "--fresh: 新しいセッション（前の会話は続けない）")
	case h.Resume == ledger.ResumeKanban:
		p.Template = p.Profile + "-resume"
		p.Session = c.issue.Str("session")
		if p.Session == "" {
			return nil, fail("%s の kanban に session が無い（セッションを記録する前に起きた課題）。続けられないので、オーナーの go で andon issue resume --fresh %s", id, id)
		}
		if !spawn.SessionRe.MatchString(p.Session) {
			return nil, fail("%s の kanban の session が UUID でない: '%s'", id, p.Session)
		}
		rec, ok, err := claudeRecord(p.Session)
		if err != nil {
			return nil, fail("セッション %s の記録の置き場を探せない: %v", p.Session, err)
		}
		if !ok {
			return nil, fail("セッション %s の記録が無い（%s）。続けられないので、オーナーの go で andon issue resume --fresh %s", p.Session, rec, id)
		}
		p.check("session", "ok", "記録 %s", rec)
	case h.Resume == ledger.ResumeAgy:
		// agy は起動のときに会話の id を決められないので、agy の記録から作業フォルダで引く（ADR-0070 決めたこと 29）
		p.Template = p.Profile + "-resume"
		since, _, err := launch.LastStarted(launch.IssuePath(c.l.Dir, id))
		if err != nil {
			return nil, fail("%s の起動の記録を読めない: %v。続けられないので、オーナーの go で andon issue resume --fresh %s", id, err, id)
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fail("HOME が分からない: %v", err)
		}
		s, err := agy.Conversation(home, p.Cwd, since)
		if err != nil {
			return nil, fail("%v。続けられないので、オーナーの go で andon issue resume --fresh %s", err, id)
		}
		p.Session = s
		p.check("session", "ok", "cwd %s の agy の会話 %s", p.Cwd, s)
	case h.Resume == ledger.ResumeCodex:
		p.Template = p.Profile + "-resume"
		s, n, err := codexRecord(p.Cwd)
		if err != nil {
			return nil, fail("Codex の記録を読めない: %v", err)
		}
		if s == "" {
			return nil, fail("cwd %s の Codex の記録が無い（%s の rollout-*.jsonl を %d 本見た）。続けられないので、オーナーの go で andon issue resume --fresh %s", p.Cwd, codexSessions(), n, id)
		}
		p.Session = s
		p.check("session", "ok", "cwd %s の最新の記録 %s", p.Cwd, s)
	default:
		return nil, fail("%s のプロファイル %s（ブランド %s）は続きから起動する口がまだ無い。続けられないので、オーナーの go で andon issue resume --fresh %s", id, p.Profile, brand, id)
	}
	if dry {
		p.check("template", "skipped", "hc templates を呼ばない（template %s があるかは確かめていない）", p.Template)
	} else if cmd, found, err := spawn.TemplateCommand(p.Template); err != nil {
		return nil, fail("%v", err)
	} else if p.command = &cmd; !found {
		return nil, fail("template %s が無い（andon boot が resume: の行から作る。templates.local のプロファイルに resume: が無ければ --fresh で起動する）", p.Template)
	}

	switch {
	case p.Profile == chiefengineer.Profile:
		p.Labels = chiefengineer.Labels(slug, id, p.Title)
	case p.Reviewer:
		p.Labels = ReviewerLabels(slug, id, p.Title, c.issue.Str("parent"))
	default:
		p.Labels = workLabels(slug, id, p.Title)
	}
	if p.Session != "" {
		p.Labels = append(p.Labels, spawn.SessionLabel+"="+p.Session)
	}
	if fresh {
		guide := spawn.Guide()
		switch {
		case p.Profile == chiefengineer.Profile:
			guide = ""
		case !p.Reviewer:
			guide += spawn.Wiki() // wiki の目録の行は担当だけ（ADR-0061 決めたこと 12）
		}
		p.FirstMessage = FreshMessage(slug, id, p.BriefPath, filepath.Join(c.l.Dir, "issues", id, "report.md"), guide)
	} else {
		p.FirstMessage = ResumeMessage(slug, id)
	}
	return p, nil
}

func (c *ctx) restorePlan(p *resumePlan) error {
	slug, id := c.l.Slug, c.id
	p.Worktree, p.Branch = c.issue.Path("worktree"), c.issue.Str("branch")
	if p.Worktree == "" || p.Branch == "" {
		return fail("%s の kanban に worktree か branch が無い（worktree=%s branch=%s）", id, p.Worktree, p.Branch)
	}
	ok := false
	for _, home := range worktreeHomes() {
		if p.Worktree == filepath.Join(home, filepath.Base(p.repoDir), slug+"-"+id) {
			ok = true
		}
	}
	if !ok {
		return fail("%s の worktree が置き場（%s）でない: %s", id, spawn.WorktreePath(p.repoDir, slug, id), p.Worktree)
	}
	if p.Branch != slug+"/"+id && !strings.HasPrefix(p.Branch, slug+"/"+id+"-") {
		return fail("%s の branch が %s/%s- で始まらない: %s", id, slug, id, p.Branch)
	}
	gd, err := spawn.OpenGitDir(p.repoDir)
	if err != nil {
		return fail("clone を確かめられない: %v", err)
	}
	defer gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
	fi, err := os.Lstat(p.Worktree)
	switch {
	case err == nil && fi.Mode()&os.ModeSymlink != 0:
		return fail("%s の worktree が symlink: %s", id, p.Worktree)
	case err == nil:
		if !Pair(gd, p.Worktree, "branch refs/heads/"+p.Branch) {
			return fail("%s は %s の worktree（branch %s）でない。触らない", p.Worktree, p.repoDir, p.Branch)
		}
		p.Restore = "keep"
		p.check("worktree", "ok", "%s はある（触らない）", p.Worktree)
	case os.IsNotExist(err):
		if _, err := gitAt(gd, "show-ref", "--verify", "--quiet", "refs/heads/"+p.Branch); err != nil {
			return fail("worktree %s が無く、branch %s も %s に無い（戻せない）", p.Worktree, p.Branch, p.repoDir)
		}
		p.Restore = "add"
		p.check("worktree", "ok", "%s が無い。git worktree add で branch %s から戻す", p.Worktree, p.Branch)
	default:
		return fail("worktree を読めない: %v", err)
	}
	return nil
}

// ReviewerLabels はレビュアーの端末のラベル: 自分の課題と、元の課題の担当の Space・tab（dispatcher の runReviewer が担当の端末から写すのと同じ値。
// 担当の端末は andon issue start の workLabels で andon-<slug>-<元の id>）。
func ReviewerLabels(slug, id, title, parent string) []string {
	return []string{"project=" + slug, "issue=" + id, "title=" + title,
		"herdr.space=andon-" + slug + "-" + parent, "herdr.tab=andon-" + slug + "-" + parent}
}

var reviewCommitRe = regexp.MustCompile(`(?m)^対象: .*?commit ([0-9a-f]{40})。`)

// reviewerRestorePlan はレビュアーの detached worktree を戻す手を決める（ADR-0012 決めたこと 8・13 の 5）。
// 戻す commit は親の review_request.commit でなく、そのレビュアーの依頼書の commit（回がずれない）。パスは kanban の値をそのまま使うが、
// dispatcher がこの課題に作る置き場（今か旧の置き場の <repo 名>/<slug>-<rev>）でなければ止まる。
// あれば detached の worktree であることだけ確かめて触らない。cwd は issues/<rev>/（kanban の Dir の下。worktree ではない）。
func (c *ctx) reviewerRestorePlan(p *resumePlan) error {
	slug, id := c.l.Slug, c.id
	b, err := os.ReadFile(p.BriefPath)
	if err != nil {
		return fail("%s の依頼書を読めない: %v", id, err)
	}
	m := reviewCommitRe.FindSubmatch(b)
	if m == nil {
		return fail("%s の依頼書に対象の commit（「対象: … commit <40桁の sha>。」の行）が無い", id)
	}
	p.Commit = string(m[1])
	p.Worktree = c.issue.Path("worktree")
	if p.Worktree == "" {
		return fail("%s の kanban に worktree が無い", id)
	}
	ok := false
	for _, home := range worktreeHomes() {
		if p.Worktree == filepath.Join(home, filepath.Base(p.repoDir), slug+"-"+id) {
			ok = true
		}
	}
	if !ok {
		return fail("%s の worktree が置き場（%s）でない: %s", id, spawn.WorktreePath(p.repoDir, slug, id), p.Worktree)
	}
	gd, err := spawn.OpenGitDir(p.repoDir)
	if err != nil {
		return fail("clone を確かめられない: %v", err)
	}
	defer gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
	fi, err := os.Lstat(p.Worktree)
	switch {
	case err == nil && fi.Mode()&os.ModeSymlink != 0:
		return fail("%s の worktree が symlink: %s", id, p.Worktree)
	case err == nil:
		if !Pair(gd, p.Worktree, "detached") {
			return fail("%s は %s の detached の worktree でない。触らない", p.Worktree, p.repoDir)
		}
		p.Restore = "keep"
		p.check("worktree", "ok", "%s はある（触らない）", p.Worktree)
	case os.IsNotExist(err):
		if _, err := gitAt(gd, "cat-file", "-e", p.Commit+"^{commit}"); err != nil {
			return fail("worktree %s が無く、commit %s も %s に無い（戻せない）", p.Worktree, p.Commit, p.repoDir)
		}
		p.Restore = "add"
		p.check("worktree", "ok", "%s が無い。git worktree add --detach で commit %s から戻す", p.Worktree, p.Commit)
	default:
		return fail("worktree を読めない: %v", err)
	}
	return nil
}

func (p *resumePlan) print(w io.Writer) {
	fmt.Fprintf(w, "andon issue: %s を起動し直す乾いた実行（hc run を打たず、worktree・端末を作らず kanban も書かない）\n", p.ID)
	row := func(k, v string) {
		if v != "" {
			fmt.Fprintf(w, "  %s: %s\n", k, v)
		}
	}
	row("タイトル", p.Title)
	row("プロファイル", p.Profile)
	row("template", p.Template)
	row("端末の名前", p.Terminal)
	row("止まった端末", strings.TrimSpace(p.Agent+" "+p.AgentState))
	row("cwd", p.Cwd)
	row("repo", p.Repo)
	row("worktree", strings.TrimSpace(p.Worktree+" "+map[string]string{"add": "（戻す）", "keep": "（ある）"}[p.Restore]))
	row("branch", p.Branch)
	row("commit", p.Commit)
	row("session", p.Session)
	fmt.Fprintln(w, "ラベル:")
	for _, l := range p.Labels {
		fmt.Fprintf(w, "  %s\n", l)
	}
	fmt.Fprintln(w, "起動する前の確かめ:")
	for _, ch := range p.Checks {
		fmt.Fprintf(w, "  %-7s %-10s %s\n", ch.Result, ch.Name, ch.Detail)
	}
	fmt.Fprintln(w, "最初のメッセージ（hc run に渡す文）:")
	fmt.Fprintln(w, p.FirstMessage)
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

type seenTerm struct {
	State      string            `json:"state"`
	Argv       []string          `json:"argv"`
	Labels     map[string]string `json:"labels"`
	Foreground *struct {
		Argv []string `json:"argv"`
	} `json:"foreground"`
}

func (t *seenTerm) describe() string {
	fg := "取れない"
	if t.Foreground != nil {
		fg = strings.Join(t.Foreground.Argv, " ")
	}
	return "argv " + strings.Join(t.Argv, " ") + "・前に " + fg
}

func lookTerm(addr string) (*seenTerm, error) {
	cmd := exec.Command("hc", "get", addr, "--json")
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		var e struct {
			Error struct {
				Kind string `json:"kind"`
			} `json:"error"`
		}
		if json.Unmarshal(bytes.TrimSpace(errb.Bytes()), &e) == nil && e.Error.Kind == "not_found" {
			return &seenTerm{State: "not_found"}, nil
		}
		return nil, fmt.Errorf("hc get %s に失敗: %v %s", addr, err, strings.TrimSpace(errb.String()))
	}
	var t seenTerm
	if err := json.Unmarshal(out, &t); err != nil || t.State == "" {
		return nil, fmt.Errorf("hc get %s の返事が読めない", addr)
	}
	switch {
	case t.State != "live":
		t.State = "finished"
	case spawn.BareShell(t.Argv) && t.Foreground != nil && spawn.BareShell(t.Foreground.Argv):
		t.State = "bare_shell"
	}
	return &t, nil
}

func liveTerms() (map[string]string, error) {
	out, err := spawn.Output(nil, "", "hc", "ls", "--json")
	if err != nil {
		return nil, fail("hc ls に失敗: %v", err)
	}
	var ls struct {
		Terminals []struct {
			Address string `json:"address"`
			Name    string `json:"name"`
		} `json:"terminals"`
	}
	if err := json.Unmarshal([]byte(out), &ls); err != nil {
		return nil, fail("hc ls の返事が読めない")
	}
	m := map[string]string{}
	for _, t := range ls.Terminals {
		m[t.Name] = t.Address
	}
	return m, nil
}

// claudeRecord は Claude Code のセッションの記録があるか（spawn.ClaudeRecord）。
func claudeRecord(id string) (string, bool, error) { return spawn.ClaudeRecord(id) }

func codexSessions() string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		home = filepath.Join(os.Getenv("HOME"), ".codex")
	}
	return filepath.Join(home, "sessions")
}

// codexRecord は Codex の記録（sessions/**/rollout-*.jsonl）の先頭行（session_meta）の cwd と id だけを読み、
// cwd が同じもののうち最新（timestamp）の id を返す（ADR-0012 決めたこと 11）。n は見た記録の数。無ければ空。
func codexRecord(cwd string) (id string, n int, err error) {
	want := map[string]bool{filepath.Clean(cwd): true}
	if r, err := filepath.EvalSymlinks(cwd); err == nil {
		want[r] = true
	}
	type hit struct{ at, id string }
	var hits []hit
	root := codexSessions()
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if path == root && os.IsNotExist(err) {
				return filepath.SkipAll
			}
			return err
		}
		if d.IsDir() || !strings.HasPrefix(d.Name(), "rollout-") || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		n++
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		line, _ := bufio.NewReader(f).ReadBytes('\n') //nolint:errcheck // 先頭行を読み切れなければ JSON が読めず、この記録を候補から外す（書きかけの最新なら、一つ前の記録を選ぶ）
		f.Close()                                     //nolint:errcheck // 読むだけのファイルで、閉じる失敗は読んだ中身に効かない
		var meta struct {
			Type    string `json:"type"`
			Payload struct {
				ID        string `json:"id"`
				Cwd       string `json:"cwd"`
				Timestamp string `json:"timestamp"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &meta) != nil || meta.Type != "session_meta" || !spawn.SessionRe.MatchString(meta.Payload.ID) {
			return nil
		}
		if want[filepath.Clean(meta.Payload.Cwd)] {
			hits = append(hits, hit{meta.Payload.Timestamp, meta.Payload.ID})
		}
		return nil
	})
	if err != nil {
		return "", n, err
	}
	if len(hits) == 0 {
		return "", n, nil
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].at < hits[j].at })
	return hits[len(hits)-1].id, n, nil
}
