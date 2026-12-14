package issue

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"andon/internal/boot"
	"andon/internal/chiefengineer"
	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/flock"
	"andon/internal/launch"
	"andon/internal/ledger"
	"andon/internal/spawn"
	"andon/internal/tools"
	stack "andon/internal/waiting"
)

const exitFirstMessageNotSent = 3

type notSent struct{ msg string }

func (n notSent) Error() string { return n.msg }

var profileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

type startPlan struct {
	DryRun       bool         `json:"dry_run"`
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Profile      string       `json:"profile"`
	Terminal     string       `json:"terminal"`
	Labels       []string     `json:"labels"`
	Cwd          string       `json:"cwd"`
	Repo         string       `json:"repo,omitempty"`
	Worktree     string       `json:"worktree,omitempty"`
	Branch       string       `json:"branch,omitempty"`
	Session      string       `json:"session,omitempty"`
	StackedOn    string       `json:"stacked_on,omitempty"`   // 積んで起動するとき: 前の課題（ADR-0067 決めたこと 5）
	StackedBase  string       `json:"stacked_base,omitempty"` // 積んで起動するとき: 分かれ目（前の課題の PR の head）
	StackBranch  string       `json:"stack_branch,omitempty"` // 積んで起動するとき: 前の課題の PR の branch
	FirstMessage string       `json:"first_message"`
	BriefPath    string       `json:"brief_path"`
	Brief        string       `json:"brief"`
	Checks       []startCheck `json:"checks"`
	Fill         []string     `json:"fill,omitempty"`
	repoDir      string
	settings     ledger.Issue
	command      *string
}

type startCheck struct {
	Name   string `json:"name"`
	Result string `json:"result"`
	Detail string `json:"detail"`
}

func (p *startPlan) check(name, result, format string, a ...any) {
	p.Checks = append(p.Checks, startCheck{Name: name, Result: result, Detail: fmt.Sprintf(format, a...)})
}

// start は kanban の課題に担当を起動する（仮設の yard task start を移したもの。docs/contract.md §8）:
// repo があれば（kanban の config.yaml の repos と、セルの repo の HEAD の project.json の repos の両方にあるときだけ）worktree と branch を切り、hc run でプロファイルを起動し、`kanban start` で doing にして agent をその端末にする。
// 打つのは Chief of Staff。起動できなかったら作った worktree と branch を戻す（やり直せるように）。
// 最初のメッセージが届かなかったとき（信頼の画面など）は、kanban は doing・agent はその端末のまま、送り直す hc send を案内して終了コード 3。
// dry は --dry-run: 確かめ（plan）だけを本番と同じ順・同じ理由で通し、hc を呼ばず、何も作らず kanban も書かずに、起動するときに渡すものを出す。
func (c *ctx) start(stdout, stderr io.Writer, dry, asJSON bool) error {
	p, err := c.plan(dry)
	c.tellReviewers(stderr)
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
	if err := c.fill(p); err != nil {
		return err
	}
	if err := c.writeSettingsCopy(p); err != nil {
		return fail("依頼書 %s の ## Settings の写しを書き直せない: %v。%s は todo のまま", p.BriefPath, err, id)
	}
	undo := func() {}
	if p.Repo != "" {
		var wt *spawn.Worktree
		set, unset := []string{}, []string{"branch=", "worktree="}
		if p.StackedOn != "" {
			wt, err = spawn.NewWorktreeOn(p.repoDir, c.l.Slug, id, p.Title, spawn.Onto{Branch: p.StackBranch, Commit: p.StackedBase})
			// 積んだ印は起動と同時に書く（queued のうちに書くと、kanban の待つ相手の数えが前の課題を外し、起動の前に todo へ動かす）
			set, unset = []string{"stacked_on=" + p.StackedOn, "stacked_base=" + p.StackedBase}, append(unset, "stacked_on=", "stacked_base=")
		} else {
			wt, err = spawn.NewWorktree(p.repoDir, c.l.Slug, id, p.Title)
		}
		if err != nil {
			return fail("%v", err)
		}
		if _, err := c.l.Run("", append([]string{"set", id, "branch=" + wt.Branch, "worktree=" + wt.Path}, set...)...); err != nil {
			wt.Remove()
			return err
		}
		undo = func() {
			wt.Remove()
			c.l.Run("", append([]string{"set", id}, unset...)...) //nolint:errcheck // 戻しは試すだけで、先の失敗を返す
		}
		p.Cwd, p.Branch, p.Worktree = wt.Path, wt.Branch, wt.Path
	}

	// 信頼の画面を出さない: boot のあとに追加した repo の根も、起動する前に足す（boot と同じ手。足りていれば何も書かない）
	if err := boot.TrustFromOS(io.Discard); err != nil {
		fmt.Fprintf(stderr, "andon issue: 信頼の設定を足せない（続ける。信頼の画面が出れば答える）: %v\n", err)
	}
	rec := launch.Gather(launch.Spec{Role: roleOf(p.Profile), Launch: launch.LaunchStart, Issue: id, Profile: p.Profile, Template: p.Profile,
		Command: p.command, Session: p.Session, Repo: p.Repo, RepoPath: p.Worktree, Brand: ledger.Brand(p.Profile)})
	// 宣言を満たす: worktree の mise.toml の道具を、hc run の前に入れる（ADR-0063 決めたこと 6・7。満たせなくても起動は続ける）
	tools.Warn(stderr, "andon issue", p.Worktree)
	run, err := spawn.Run(p.Terminal, p.Labels, p.Cwd, p.Profile, p.FirstMessage)
	if err != nil {
		undo()
		return fail("%v。作った worktree と branch を戻した。%s は todo のまま", err, id)
	}
	c.appendLaunch(stderr, rec, run.Address)

	// branch と worktree は作った worktree の checkout から書かせる（cwd に頼らない。dispatcher のレビュアーと同じ口）。
	// repo の無い課題は作った worktree が無いので旗を付けず、kanban の git が cwd の issues/<id> から上へ探さないようにする。
	// 探すと issues/<id> を含むセルの repo の branch と根を課題の branch・worktree に書く。担当が自分で打つ kanban start
	// （直しを受けて doing に戻すとき）は今も書くので、読み手は repo の無い課題の worktree を ledger.Issue.Worktree で読まない
	startArgs := []string{"start", id}
	env := []string{"KANBAN_ROOT=" + c.l.Root, "HC_TERMINAL_ID=" + run.Address}
	if p.Worktree != "" {
		startArgs = append(startArgs, "--worktree", p.Worktree)
	} else if ceiling, err := filepath.Abs(filepath.Dir(p.Cwd)); err == nil {
		env = append(env, "GIT_CEILING_DIRECTORIES="+ceiling)
	}
	if _, err := spawn.OutputIn(p.Cwd, env, "", "kanban", startArgs...); err != nil {
		return fail("kanban start %s に失敗: %v（端末 %s は起きている。kanban start は担当が打てばよい）", id, err, run.Address)
	}
	if p.Session != "" {
		if _, err := c.l.Run("", "set", id, "session="+p.Session); err != nil {
			return fail("kanban set %s session=%s に失敗: %v（端末 %s は起きている。resume するには kanban に session を手で書く）", id, p.Session, err, run.Address)
		}
	}
	place := id + " " + p.Title + " / " + id // オーナーに端末を指す言い方（ADR-0002 決めたこと 17・ADR-0003）
	if !run.First.Delivered() {
		return notSent{fmt.Sprintf("%s（%s）に最初のメッセージが届いていない: %s。kanban は doing・agent %s のまま（App では %s）。%s",
			run.Address, p.Terminal, run.Reason(), run.Address, place, spawn.ResendHint(run.Address, p.Profile, p.FirstMessage))}
	}
	fmt.Fprintf(stdout, "andon issue: %s を %s（%s・%s）で起動した。cwd %s", id, run.Address, p.Terminal, p.Profile, p.Cwd)
	if p.Branch != "" {
		fmt.Fprintf(stdout, " branch %s", p.Branch)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "andon issue: 次: 報告と問いは dispatcher が届ける（止まれば dispatcher が1回起動し直す）。流れは andon issue trace %s --project %s で見る\n", id, c.l.Slug)
	fmt.Fprintf(stdout, "andon issue: 出た場所 %s（%s）\n", place, run.Address)
	return nil
}

func (c *ctx) plan(dry bool) (*startPlan, error) {
	tools := []string{"git", "hc"}
	if dry {
		tools = []string{"git"}
	}
	for _, cmd := range tools {
		if _, err := exec.LookPath(cmd); err != nil {
			return nil, fail("%s が無い", cmd)
		}
	}
	slug, id := c.l.Slug, c.id
	p := &startPlan{DryRun: dry, ID: id, Title: c.issue.Str("title")}
	if !spawn.SlugRe.MatchString(slug) {
		return nil, fail("slug が不正: '%s'（kanban の root のフォルダ名。英小文字・数字・_・-）", slug)
	}
	if err := allowed("start", id, c.issue.Str("status")); err != nil {
		return nil, err
	}
	p.check("status", "ok", "%s", c.issue.Str("status"))
	if err := c.waitDesign(p); err != nil {
		return nil, err
	}
	// queued の課題は、前の課題の PR の上に積めるときだけ起動する（ADR-0067 決めたこと 5。待つ相手が済めば kanban が todo へ動かす）
	if c.issue.Str("status") == "queued" {
		if err := c.stackOn(p); err != nil {
			return nil, err
		}
	} else if ok, err := c.startable(); err != nil {
		return nil, err
	} else if !ok {
		return nil, fail("%s は after（%s）が済んでいない。済んでから起動する", id, strings.Join(c.after(), ", "))
	} else if a := c.after(); len(a) > 0 {
		p.check("after", "ok", "済んでいる（%s）", strings.Join(a, ", "))
	} else {
		p.check("after", "ok", "after なし")
	}
	if wt, br := c.issue.Str("worktree"), c.issue.Str("branch"); wt != "" || br != "" {
		return nil, fail("%s は起動済み（worktree=%s branch=%s）。やり直すなら先に andon issue finish", id, wt, br)
	}
	if m := c.issue.Str("machine"); m != "" {
		return nil, fail("%s は machine=%s（別のマシンで起動する）。andon issue start はまだ扱わない。machine を消すか、オーナーが起動する", id, m)
	}
	p.Profile = c.issue.Str("profile")
	if p.Profile == "" {
		return nil, fail("%s に profile が無い（kanban set %s profile=<名前>）", id, id)
	}
	if !profileRe.MatchString(p.Profile) {
		return nil, fail("profile が不正: '%s'", p.Profile)
	}
	if parent := c.issue.Str("parent"); parent != "" && strings.HasSuffix(p.Profile, "-review") {
		return nil, fail("%s は %s のレビュアーの課題（profile %s）。起動するのは dispatcher だけで、andon issue start は打たない", id, parent, p.Profile)
	}
	p.BriefPath = filepath.Join(c.l.Dir, "issues", id, "brief.md")
	brief, err := os.ReadFile(p.BriefPath)
	if err != nil || len(brief) == 0 {
		return nil, fail("%s に依頼書（brief.md）が無い", id)
	}
	p.Brief = string(brief)
	p.check("brief", "ok", "%s（%d バイト）", p.BriefPath, len(brief))
	p.Terminal = strings.ToLower(slug + "-" + id)
	if dry {
		p.check("template", "skipped", "hc templates を呼ばない（プロファイル %s の template があるかは確かめていない）", p.Profile)
	} else {
		cmd, found, err := spawn.TemplateCommand(p.Profile)
		if err != nil {
			return nil, fail("%v", err)
		}
		p.command = &cmd
		if !found {
			return nil, fail("プロファイル %s の template が無い（hc templates で確かめる。作るのはオーナー）", p.Profile)
		}
	}
	if !spawn.NameRe.MatchString(p.Terminal) {
		return nil, fail("端末の名前 %s が hc の決まり（a-z 0-9 - _ で32字まで）に合わない", p.Terminal)
	}
	if dry {
		p.check("terminal", "skipped", "hc ls を呼ばない（端末 %s が動いていないかは確かめていない）", p.Terminal)
	} else if live, err := liveNames(); err != nil {
		return nil, err
	} else if live[p.Terminal] {
		return nil, fail("端末 %s がもう動いている（hc ls で確かめる）", p.Terminal)
	}

	p.Cwd = filepath.Join(c.l.Dir, "issues", id)
	if repo := c.issue.Str("repo"); repo != "" {
		repoDir, err := c.writableRepo(repo, p.check)
		if err != nil {
			return nil, err
		}
		p.Repo, p.repoDir = repo, repoDir
		p.Worktree, p.Branch = spawn.WorktreePath(repoDir, slug, id), spawn.BranchName(slug, id, p.Title)
		if dry {
			p.Cwd = p.Worktree
			p.check("worktree", "skipped", "worktree と branch は作らない（origin の branch・置き場が空いているかは確かめていない）")
		}
	}
	if err := c.requireSettingsFromChiefOfStaff(p); err != nil {
		return nil, err
	}
	c.copySettings(p)
	p.Labels = workLabels(slug, id, p.Title)
	// Claude 系はセッションの id を Andon が決めて渡し（template の command が端末のラベルから読む）、kanban の session に書く。
	// Codex 系は id を決める口が無いので、resume のときに記録から引く（ADR-0012 決めたこと 11）
	if ledger.HarnessOf(p.Profile).Session {
		p.Session = spawn.NewSession()
		p.Labels = append(p.Labels, spawn.SessionLabel+"="+p.Session)
	}
	p.FirstMessage = spawn.FirstMessage(slug, id, p.BriefPath)
	if p.StackedOn != "" {
		p.FirstMessage += spawn.Stacked(p.StackedOn, p.StackBranch, p.StackedBase)
	}
	// 指針の行（ADR-0012 決めたこと 2）と wiki の目録の行（ADR-0061 決めたこと 12）は担当だけ。Chief Engineer には、
	// andon design start と resume --fresh と同じく足さない
	if p.Profile != chiefengineer.Profile {
		p.FirstMessage += spawn.Guide() + spawn.Wiki()
	}
	return p, nil
}

// choices は、予約キー k を書く kanban set の行に出す選択肢。reviewer は候補 candidates を選ぶ順に並べる（ADR-0070 決めたこと 7）。
func choices(k string, candidates []string) string {
	if k == "reviewer" && len(candidates) > 0 {
		return "<" + strings.Join(candidates, "|") + ">"
	}
	return settingChoices[k]
}

var (
	settingChoices = map[string]string{"review": "<on|off>", "must_fix": "<critical|major|minor|trivial>", "reviewer": "<" + strings.Join(ledger.ReviewerProfiles(), "|") + ">",
		"review_rounds": "<1 以上の数>", "merge": "<auto|person>", "estimate": "<small|medium|large>"}
	settingValue = map[string]func(ledger.Settings) string{
		"review": func(s ledger.Settings) string { return s.Review }, "must_fix": func(s ledger.Settings) string { return s.MustFix },
		"reviewer": func(s ledger.Settings) string { return s.Reviewer }, "review_rounds": func(s ledger.Settings) string { return s.ReviewRounds },
		"merge": func(s ledger.Settings) string { return s.Merge }, "estimate": func(s ledger.Settings) string { return s.Estimate }}
)

// requiredSettings は、課題を起動する前に確かめる予約キー（contract.md §2）を、確かめる順に返す。
// review と estimate はどの担当の課題にも要る。must_fix と merge は gate とマージが読むので、PR を出す課題
// （repo があって deliverable が candidates でない。dispatcher の gated と同じ）だけ。reviewer と review_rounds は
// レビュアーを起動するときに読むので、そのうえ review が off でないときだけ要る。review が off でも差分がレベル B・C なら
// dispatcher はレビュアーを起動し、値のある reviewer・review_rounds には照合を求める（dispatcher の trusted）ので、
// 値があれば確かめる（optional。無ければ求めない）。
func requiredSettings(t ledger.Issue) (keys []string, optional map[string]bool) {
	keys = []string{"review"}
	if t.Str("repo") != "" && ledger.SettingsOf(t).Deliverable != "candidates" {
		keys = append(keys, "must_fix", "reviewer", "review_rounds", "merge")
		if t.Str("review") == "off" {
			optional = map[string]bool{"reviewer": true, "review_rounds": true}
		}
	}
	return append(keys, "estimate"), optional
}

func (c *ctx) requireSettingsFromChiefOfStaff(p *startPlan) error {
	if p.Profile == chiefengineer.Profile {
		p.check("settings", "ok", "Chief Engineer の課題は予約キーを見ない")
		return nil
	}
	rs := c.reviewerList()
	rows, s, cos := c.l.Log(), ledger.SettingsFor(c.issue, rs), c.l.ChiefOfStaff()
	candidates := ledger.ReviewerCandidates(p.Profile, rs)
	source, defaults, filled := c.defaultsForMachineAddedIssue(rows, p.Profile, cos, rs)
	keys, optional := requiredSettings(filled)
	var need, missing, untrusted, args []string
	for _, k := range keys {
		v := c.issue.Str(k)
		if v == "" && optional[k] {
			continue
		}
		need = append(need, k)
		switch {
		case v == "" && defaults[k] != "":
			p.Fill = append(p.Fill, k+"="+defaults[k])
		case v == "" || settingValue[k](s) != v:
			missing = append(missing, k)
			args = append(args, "'"+k+"="+choices(k, candidates)+"'")
		case k == "reviewer" && !slices.Contains(candidates, v) && ledger.Brand(v) != ledger.Brand(p.Profile):
			// 候補に無い別ブランドの値（並びに無いレビュアー）は断る（ADR-0070 決めたこと 7）。担当と同じブランドの値は断らない
			// （あとで担当の profile を替えた課題。gate がそのレビューを数えないだけ。決めたこと 7 の「やらないこと」）
			missing = append(missing, k+"（"+v+" が候補 "+strings.Join(candidates, "・")+" に無い）")
			args = append(args, "'"+k+"="+choices(k, candidates)+"'")
		case rewritable(k, v, defaults[k]) && !c.l.Trusted(rows, c.issue, k):
			p.Fill = append(p.Fill, k+"="+v)
		case !c.l.Trusted(rows, c.issue, k):
			untrusted = append(untrusted, k)
			args = append(args, k+"="+v)
		}
	}
	// 点検のルーチンが足した課題は、成果の形が report でないと PR の課題として起動する。キーが無いか、report なのに gate が
	// 信じない（書いた時点の Chief of Staff が書いていない。ledger.DeliverableOf）なら、Chief of Staff の端末では書き、ほかの端末では
	// 断る。既定と違う値（Chief of Staff が選んだ pr など）は変えない
	if ledger.FiredBy(rows, c.issue) != "" && checkIssue(c.issue) {
		v := c.issue.Str("deliverable")
		if v == "" || (v == "report" && ledger.DeliverableOf(rows, c.issue, cos) != "report") {
			switch {
			case defaults["deliverable"] != "":
				p.Fill = append(p.Fill, "deliverable=report")
			case v == "":
				missing = append(missing, "deliverable（点検の課題）")
				args = append(args, "deliverable=report")
			default:
				untrusted = append(untrusted, "deliverable")
				args = append(args, "deliverable=report")
			}
		}
	}
	if len(args) == 0 {
		if len(p.Fill) > 0 {
			p.check("settings", "ok", "揃っている（%s）。%s が足した課題なので、無いキー（と照合の外れた既定のキー）を既定で書く: %s", strings.Join(need, "・"), source, strings.Join(p.Fill, " "))
			return nil
		}
		p.check("settings", "ok", "揃っている（%s。最後に書いたのは Chief of Staff の端末 %s）", strings.Join(need, "・"), cos)
		return nil
	}
	msg := c.id + " の予約キーが揃っていないので起動しない（担当は予約キーを書けず、実装を終えてから review-request・ready・gate で止まる）。"
	if len(missing) > 0 {
		msg += "無い・知らない値: " + strings.Join(missing, "・") + "。"
	}
	if len(untrusted) > 0 {
		msg += fmt.Sprintf("最後に書いたのが今の Chief of Staff の端末（%s）でない: %s。", cos, strings.Join(untrusted, "・"))
	}
	msg += "Chief of Staff の端末で打つ"
	if len(missing) > 0 {
		msg += "（<…> は brief.md の表から値を選んで埋める）"
	}
	return fail("%s: kanban set %s %s", msg, c.id, strings.Join(args, " "))
}

// rewritable は、照合の外れた予約キーの値 v を、Chief of Staff の端末の書き込みとして書き直してよいかを返す。既定 def と同じ値は
// 書き直す。merge だけは、既定が委譲で auto になっても、書き直すのは person（オーナーのマージ）だけにする。Chief of Staff でない
// 端末が書いた auto を信じる値にせず、前のバージョンが書いた person は今までどおり断らずに書き直す（ADR-0075 決めたこと 7）
func rewritable(k, v, def string) bool {
	if k == "merge" && def != "" {
		return v == "person"
	}
	return v == def
}

// defaultsForMachineAddedIssue は、ルーチンかトリアージが足した課題を Chief of Staff の端末で起動するときに埋める既定と、
// 埋めたあとの課題を返す。ルーチンの課題は dispatcher が足すので Chief of Staff の書いた値を持てず、トリアージの課題は
// 予約キーを書く前に止まりうる。reviewers はプロジェクトのレビュアーの並び（reviewer の既定）。source は足したもの（どちらでもなければ空）。埋めないときは defaults が空で、filled は課題のまま。
func (c *ctx) defaultsForMachineAddedIssue(rows []ledger.Row, profile, cos string, reviewers []string) (source string, defaults map[string]string, filled ledger.Issue) {
	defaults, filled = map[string]string{}, c.issue
	made, triage := "off", false
	if r := ledger.FiredBy(rows, c.issue); r != "" {
		source = "ルーチン " + r
	} else if t, review := c.l.TriageMade(rows, c.issue); t != "" {
		source, made, triage = "トリアージ "+t, review, true
	}
	if source == "" || cos == "" || os.Getenv("HC_TERMINAL_ID") != cos {
		return source, defaults, filled
	}
	// merge は、トリアージの直しの課題なら apply と同じく委譲に合わせ、ルーチンの課題は person（ADR-0075 決めたこと 7）
	merge := "person"
	if triage {
		merge = delegate.FixMerge(delegate.Workspace(), c.l.Slug)
	}
	review := c.issue.Str("review")
	if review != "on" && review != "off" {
		review = made
	}
	filled = ledger.Issue{}
	for k, v := range c.issue {
		filled[k] = v
	}
	kvs := ledger.DefaultSettings(profile, review, merge, reviewers)
	if !triage && checkIssue(c.issue) {
		kvs = append(kvs, "deliverable=report")
	}
	for _, kv := range kvs {
		k, v, _ := strings.Cut(kv, "=")
		defaults[k] = v
		if c.issue.Str(k) == "" {
			filled[k] = v
		}
	}
	return source, defaults, filled
}

// checkPrefix は、点検のルーチン（ADR-0047 決めたこと 18 の check-isolation・check-verify）が足す課題のタイトルの頭。
const checkPrefix = "点検: "

// checkIssue は、ルーチンが足した課題 t が点検の課題か: repo があり、タイトルが「点検: 」で始まる。点検の課題は PR を出さずに
// 報告で返すので、andon issue start が Chief of Staff の端末で起動するとき deliverable=report を書く（ルーチンは予約キーを書けない。
// ADR-0066 決めたこと 4・事実 11）。
func checkIssue(t ledger.Issue) bool {
	return t.Str("repo") != "" && strings.HasPrefix(t.Str("title"), checkPrefix)
}

func (c *ctx) copySettings(p *startPlan) {
	if settingsKept(p.Profile) {
		return
	}
	t := ledger.Issue{}
	for k, v := range c.issue {
		t[k] = v
	}
	for _, kv := range p.Fill {
		k, v, _ := strings.Cut(kv, "=")
		t[k] = v
	}
	p.settings = t
	brief, changed := ledger.RewriteSettings(p.Brief, t, nil, c.reviewerList())
	if !changed {
		p.check("copy", "ok", "依頼書の ## Settings の写しは予約キーと合っている")
		return
	}
	p.Brief = brief
	p.check("copy", "ok", "依頼書の ## Settings の写しが予約キーと違うので、起動の前に予約キーから書き直す")
}

func (c *ctx) writeSettingsCopy(p *startPlan) error {
	if p.settings == nil {
		return nil
	}
	brief, err := writeSettings(c.l.Dir, p.BriefPath, p.settings, nil, c.reviewerList())
	if err != nil {
		return err
	}
	p.Brief = brief
	return nil
}

// settingsKept は、依頼書の ## Settings の写しを command が触らない課題か: 予約キーを置かない Chief Engineer の課題と
// レビュアーの課題（profile が -review で終わる。ADR-0053 決めたこと 19）。
func settingsKept(profile string) bool {
	return profile == chiefengineer.Profile || strings.HasSuffix(profile, "-review")
}

// writeSettings は kanban の CLI と同じ鍵（kanban/.lock）を取ってから依頼書 path を読み直し、## Settings の写しを
// 予約キー t から書き直す（確かめのあと書くまでの間に足された追記を消さない。変わらなければ書かない）。書いたあとの中身を返す。
// andon issue create・start・resume が打つ（ADR-0053 決めたこと 19）。reviewers はプロジェクトのレビュアーの並び（reviewer の既定と印）。
func writeSettings(kanbanDir, path string, t ledger.Issue, reasons map[string]string, reviewers []string) (string, error) {
	brief := ""
	err := withKanbanLock(kanbanDir, path, func(b lockedBrief) error {
		cur, err := b.read()
		if err != nil {
			return err
		}
		rewritten, changed := ledger.RewriteSettings(cur, t, reasons, reviewers)
		brief = rewritten
		if !changed {
			return nil
		}
		return b.replace(rewritten)
	})
	return brief, err
}

// lockedBrief は kanban の鍵の中で触れる依頼書。読む口と置き換える口だけを持つ。kanban の CLI は同じ鍵を取るので、
// 鍵の中で打つと待ち合って止まる。
type lockedBrief struct{ path string }

func (b lockedBrief) read() (string, error) {
	cur, err := os.ReadFile(b.path)
	return string(cur), err
}

func (b lockedBrief) replace(brief string) error { return writeAtomic(b.path, []byte(brief)) }

func withKanbanLock(kanbanDir, briefPath string, f func(lockedBrief) error) error {
	unlock, err := lockKanban(filepath.Join(kanbanDir, ".lock"), kanbanLockWait)
	if err != nil {
		return err
	}
	defer unlock()
	return f(lockedBrief{path: briefPath})
}

const kanbanLockWait = 10 * time.Second

func lockKanban(path string, wait time.Duration) (func(), error) {
	deadline := time.Now().Add(wait)
	for {
		unlock, err := flock.TryLock(path)
		switch {
		case err == nil:
			return unlock, nil
		case !errors.Is(err, flock.ErrBusy):
			return nil, err
		case time.Now().After(deadline):
			return nil, fmt.Errorf("kanban の鍵 %s を %s 待っても取れない", path, wait)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func writeAtomic(file string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), 0o644)); err != nil {
		os.Remove(tmp.Name()) //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		return err
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		os.Remove(tmp.Name()) //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		return err
	}
	return nil
}

func (c *ctx) fill(p *startPlan) error {
	if len(p.Fill) == 0 {
		return nil
	}
	_, err := c.l.Run("", append([]string{"set", c.id}, p.Fill...)...)
	return err
}

func (c *ctx) writableRepo(repo string, check func(name, result, format string, a ...any)) (string, error) {
	slug := c.l.Slug
	if !spawn.RepoRe.MatchString(repo) {
		return "", fail("repo が不正: '%s'（<host>/<owner>/<repo>）", repo)
	}
	if !slices.Contains(c.l.Repos(), repo) {
		return "", fail("repo %s が kanban の config.yaml の repos に無い（このプロジェクトの repo でない）", repo)
	}
	check("repos", "ok", "%s は kanban の config.yaml の repos にある", repo)
	ws := delegate.Workspace()
	proj, err := delegate.ReadProject(ws, slug)
	if errors.Is(err, delegate.ErrAbsent) {
		return "", fail("repo %s を書いてよいか分からない: セルの repo の HEAD に %s が無い（オーナーが書いて commit する）", repo, delegate.ProjectRel(slug))
	} else if err != nil {
		return "", fail("repo %s を書いてよいか分からない: %v", repo, err)
	}
	if !slices.Contains(proj.Repos, repo) {
		return "", fail("repo %s が %s の repos に無い（このプロジェクトが書いてよい repo でない）", repo, delegate.ProjectRel(slug))
	}
	check("delegation", "ok", "%s は %s の repos にある（書いてよい）", repo, delegate.ProjectRel(slug))
	repoDir, err := spawn.RepoPath(repo)
	if err != nil {
		return "", fail("%v", err)
	}
	if _, err := git(repoDir, "rev-parse", "--git-dir"); err != nil {
		return "", fail("リポジトリが無い: %s（ghq get する）", repoDir)
	}
	return repoDir, nil
}

func (p *startPlan) print(w io.Writer) {
	fmt.Fprintf(w, "andon issue: %s を起動する乾いた実行（hc を呼ばず、worktree・branch・端末・ラベルを作らず、kanban も書かない）\n", p.ID)
	row := func(k, v string) {
		if v != "" {
			fmt.Fprintf(w, "  %s: %s\n", k, v)
		}
	}
	row("タイトル", p.Title)
	row("プロファイル", p.Profile)
	row("端末の名前", p.Terminal)
	row("cwd", p.Cwd)
	row("repo", p.Repo)
	row("worktree", p.Worktree)
	row("branch", p.Branch)
	row("session", p.Session)
	if p.StackedOn != "" {
		row("積む", fmt.Sprintf("前の課題 %s の PR の branch %s の head %s の上", p.StackedOn, p.StackBranch, p.StackedBase))
	}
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
	fmt.Fprintf(w, "依頼書（%s）:\n", p.BriefPath)
	fmt.Fprint(w, p.Brief)
	if !strings.HasSuffix(p.Brief, "\n") {
		fmt.Fprintln(w)
	}
}

// workLabels は担当の端末のラベル。名前は a-z 0-9 - _ の32字までなので、オーナーに見せるタイトルはラベル title に載せる。
// herdr.space・herdr.tab でオーナーの Herdr App に課題ごとの Space（tab は担当の1つ）として出す（ADR-0003。id の作り方は ADR-0002 決めたこと 6）。
// 値は slug・id・タイトルだけで決まり、どのマシンで起動するかに依らない（別のマシンならその machine の Space に出る。前提 7）。
func workLabels(slug, id, title string) []string {
	return []string{"project=" + slug, "issue=" + id, "title=" + title,
		"herdr.space=andon-" + slug + "-" + id, "herdr.tab=andon-" + slug + "-" + id}
}

func liveNames() (map[string]bool, error) {
	out, err := spawn.Output(nil, "", "hc", "ls", "--json")
	if err != nil {
		return nil, fail("hc ls に失敗: %v", err)
	}
	var ls struct {
		Terminals []struct {
			Name string `json:"name"`
		} `json:"terminals"`
	}
	if err := json.Unmarshal([]byte(out), &ls); err != nil {
		return nil, fail("hc ls の返事が読めない")
	}
	names := map[string]bool{}
	for _, t := range ls.Terminals {
		names[t.Name] = true
	}
	return names, nil
}

// stackOn は queued の課題を積んで起動できるかを確かめ、できれば p に前の課題と分かれ目と branch を置く（ADR-0067 決めたこと 4・5）。
// 記録の上の条件は andon waiting list の stackable と同じ決まり（waiting.StackOf）で見て、そのうえで前の課題の PR を GitHub で読み、
// open で、今の head が gate の通した commit（前の課題の報告の commit）であることを確かめる。origin の branch の先は worktree を
// 切る直前に見る（spawn.NewWorktreeOn）。積めなければ理由を 1 行出して断る。
func (c *ctx) stackOn(p *startPlan) error {
	after := strings.Join(c.after(), ", ")
	onto, why, err := stack.StackOf(c.l.Root, c.id, time.Now())
	if err != nil {
		return fail("%s を積めるか確かめられない: %v", c.id, err)
	}
	if why != "" {
		return fail("%s は after（%s）が済んでいない。積んでも起動できない: %s", c.id, after, why)
	}
	// 積んだ印（stacked_on・stacked_base）は Chief of Staff の端末が書いたものだけを kanban が信じる（ledger.Stacked）。
	// ほかの端末や端末の外で書くと kanban start が前の課題を待つ相手に数えて落ち、起きた担当と半端な課題が残るので、作る前に断る
	if cos := c.l.ChiefOfStaff(); cos == "" || os.Getenv("HC_TERMINAL_ID") != cos {
		return fail("%s を積んで起動できるのは Chief of Staff の端末（%s）だけ（積んだ印は Chief of Staff の端末が書いたものだけを信じる）", c.id, cos)
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return fail("gh が無い（前の課題 %s の PR を確かめられない）", onto.On)
	}
	out, err := gh("pr", "view", onto.PR, "--json", "state,headRefOid,headRefName")
	var v struct {
		State       string `json:"state"`
		HeadRefOid  string `json:"headRefOid"`
		HeadRefName string `json:"headRefName"`
	}
	if err != nil || json.Unmarshal([]byte(out), &v) != nil {
		return fail("前の課題 %s の PR（%s）を読めない。積まない: %v", onto.On, onto.PR, err)
	}
	switch {
	case v.State != "OPEN":
		return fail("%s は after（%s）が済んでいない。積んでも起動できない: 前の課題 %s の PR が open でない（%s）", c.id, after, onto.On, v.State)
	case v.HeadRefOid != onto.Head:
		return fail("%s は after（%s）が済んでいない。積んでも起動できない: 前の課題 %s の PR の今の head（%s）が gate の通した commit（%s）と違う",
			c.id, after, onto.On, short12(v.HeadRefOid), short12(onto.Head))
	case v.HeadRefName == "":
		return fail("前の課題 %s の PR の branch が読めない。積まない", onto.On)
	}
	p.StackedOn, p.StackedBase, p.StackBranch = onto.On, onto.Head, v.HeadRefName
	p.check("after", "ok", "前の課題 %s が済んでいない。その PR の branch %s の head %s の上に積んで起動する", onto.On, v.HeadRefName, short12(onto.Head))
	return nil
}

// waitDesign は、文書の PR が main に入っていない Chief Engineer の課題から切った課題の起動を断る。done でない課題は
// 入っていないと読み、done の課題は PR があればマージされたかを確かめる（designMerged）。
// 切った課題と見るのは、その Chief Engineer の課題を parent（親をたどった先も）か after に持つ課題と、依頼書か links が
// その文書の PR（report.json の pr。<owner>/<repo>/pull/<番号>・<owner>/<repo>#<番号>、同じ repo なら #<番号>・PR <番号>・pull/<番号>）
// か文書の branch を指す課題。文書が main に入る前に起動すると、担当は ADR を PR の branch から読み、完了条件の決定の索引の行を
// 直せずに残す。積んで起動する道（stackOn）もここで止まる。Chief Engineer の課題と、parent のあるレビュアーの課題はここで見ない
// （レビュアーはこのあとの確かめが断る）。読めない issue.yaml と report.json は、空と取り違えずに断る。
func (c *ctx) waitDesign(p *startPlan) error {
	profile := c.issue.Str("profile")
	if profile == chiefengineer.Profile || ledger.IsReviewerProfile(profile) && c.issue.Str("parent") != "" {
		return nil
	}
	ces, parents, err := c.designIssues()
	if err != nil {
		return fail("%s の起動の前に、Chief Engineer の課題を読めない（文書の PR が main に入ったか確かめられない）: %v", c.id, err)
	}
	brief, _ := os.ReadFile(filepath.Join(c.l.Dir, "issues", c.id, "brief.md")) // 無ければこのあとの確かめが断る
	text := string(brief) + "\n" + strings.Join(strList(c.issue["links"]), "\n")
	repo, parent, after := c.issue.Str("repo"), c.issue.Str("parent"), c.after()
	var up []string // parent をたどった先（parent の parent から）。輪は一度見た所で切る
	for seen, q := map[string]bool{c.id: true, parent: true}, parents[parent]; q != "" && !seen[q]; q = parents[q] {
		seen[q] = true
		up = append(up, q)
	}
	for _, t := range ces {
		ce := t.Str("id")
		if ce == "" || ce == c.id {
			continue
		}
		done := t.Str("status") == "done"
		pr := ""
		r, rerr := contract.ReadReport(filepath.Join(c.l.Library(ce), "report.json"))
		if rerr == nil {
			pr = r.PR
		} else if errors.Is(rerr, fs.ErrNotExist) {
			rerr = nil
		} else if !done {
			return fail("%s の起動の前に、Chief Engineer の課題 %s の report.json が読めない（文書の PR を指すか確かめられない）: %v", c.id, ce, rerr)
		}
		why := ""
		switch {
		case parent == ce:
			why = "parent が " + ce
		case slices.Contains(up, ce):
			why = "parent をたどると " + ce + " に着く"
		case slices.Contains(after, ce):
			why = "after に " + ce + " がある"
		case pr != "" && mentionsPR(text, pr, sameRepo(repo, t.Str("repo"))):
			why = "依頼書か links が文書の PR " + pr + " を指す"
		case t.Str("branch") != "" && refers(text, t.Str("branch"), branchByte, branchByte):
			why = "依頼書か links が文書の branch " + t.Str("branch") + " を指す"
		default:
			continue
		}
		if done {
			// done は文書の PR が main に入った印にならない（マージせずに andon issue finish で片付けられる）。PR があればマージを確かめる
			if rerr != nil {
				return fail("%s の起動の前に、片付いた Chief Engineer の課題 %s の report.json が読めない（文書の PR がマージされたか確かめられない）: %v", c.id, ce, rerr)
			}
			if pr == "" {
				continue // 文書を書かずに返した Chief Engineer の課題。待つ文書が無い
			}
			merged, err := c.designMerged(ce, pr)
			if err != nil {
				return fail("%s の起動の前に、Chief Engineer の課題 %s の文書の PR %s がマージされたか確かめられない: %v", c.id, ce, pr, err)
			}
			if merged {
				continue
			}
			return fail("%s は Chief Engineer の課題 %s（%s）の文書から切った課題（%s）。%s は片付いたが、文書の PR %s はマージされていない。"+
				"PR の branch の ADR を読ませないため起動しない。文書をやめたなら、Chief of Staff がこの課題を片付けるか切り直す",
				c.id, ce, t.Str("title"), why, ce, pr)
		}
		if pr == "" {
			pr = "（まだ出ていない）"
		}
		return fail("%s は Chief Engineer の課題 %s（%s）の文書から切った課題（%s）。文書の PR %s が main に入る前は起動しない。"+
			"PR の branch の ADR を読ませないため。文書の PR がマージされ %s が done になってから起動する",
			c.id, ce, t.Str("title"), why, pr, ce)
	}
	p.check("design", "ok", "main に入っていない Chief Engineer の文書から切った課題でない")
	return nil
}

// designMerged は片付いた Chief Engineer の課題 ce の文書の PR pr がマージされたか。dispatcher が書く結果の記録
// （library/outcome.json の result。contract.md §19）を先に読み、無ければ GitHub で PR の状態を読む。
func (c *ctx) designMerged(ce, pr string) (bool, error) {
	b, err := os.ReadFile(filepath.Join(c.l.Library(ce), "outcome.json"))
	if err == nil {
		var o struct {
			Result string `json:"result"`
		}
		if json.Unmarshal(b, &o) != nil || o.Result == "" {
			return false, fmt.Errorf("outcome.json が読めない")
		}
		return o.Result == "merged", nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	out, err := gh("pr", "view", pr, "--json", "state", "-q", ".state")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "MERGED", nil
}

// designIssues は kanban の課題を issue.yaml から直に読み（andon waiting と同じ読み方。kanban の CLI の list は全部の課題を
// 出して重い）、Chief Engineer の課題（profile chief-engineer）と、課題ごとの parent を返す。issues の置き場が無ければ空。
// 読めない issue.yaml は Chief Engineer の課題か・誰の親かが分からないので断る。
func (c *ctx) designIssues() ([]ledger.Issue, map[string]string, error) {
	ents, err := os.ReadDir(filepath.Join(c.l.Dir, "issues"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	var ces []ledger.Issue
	parents := map[string]string{}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		b, err := ledger.ReadIssueFile(c.l.Dir, e.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var t ledger.Issue
		if err != nil || ledger.DecodeYAML(b, &t) != nil || t == nil {
			return nil, nil, fmt.Errorf("%s の issue.yaml が読めない", e.Name())
		}
		id := ledger.CanonID(e.Name())
		parents[id] = t.Str("parent")
		if t.Str("profile") == chiefengineer.Profile {
			t["id"] = id
			ces = append(ces, t)
		}
	}
	return ces, parents, nil
}

// sameRepo は 2 つの repo（host/owner/repo）が同じか。大文字と小文字は区別しない。片方でも空なら違う。
func sameRepo(a, b string) bool { return a != "" && strings.EqualFold(a, b) }

// mentionsPR は text が PR（https://<host>/<owner>/<repo>/pull/<n>）を指すか。大文字と小文字は区別しない。
// どの repo からも <owner>/<repo>/pull/<n>（URL の scheme や host の有無を問わない）と <owner>/<repo>#<n> で指せる。
// same（同じ repo の課題）なら #<n>・PR <n>・pull/<n> でも指せる。番号の後ろに英数字が続く所（#956abc）と、
// 前に英数字か & が付く #<n>（&#956;）は指していない。
func mentionsPR(text, url string, same bool) bool {
	owner, repo, n, ok := contract.ParsePR(url)
	if !ok {
		return false
	}
	text, or := strings.ToLower(text), strings.ToLower(owner+"/"+repo)
	if refers(text, or+"/pull/"+n, alnum, alnum) || refers(text, or+"#"+n, alnum, alnum) {
		return true
	}
	if !same {
		return false
	}
	hashPrev := func(b byte) bool { return alnum(b) || b == '&' }
	return refers(text, "#"+n, hashPrev, alnum) || refers(text, "pr "+n, alnum, alnum) || refers(text, "pr"+n, alnum, alnum) ||
		refers(text, "pull/"+n, alnum, alnum)
}

func alnum(b byte) bool { return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// branchByte は branch の名前を続ける字（英数字・-・_・/）。前後にこの字が付く所は別の branch。
func branchByte(b byte) bool { return alnum(b) || b == '-' || b == '_' || b == '/' }

// refers は text に s が、前の字が prev に当たらず、後ろの字が next に当たらない所で現れるか。
func refers(text, s string, prev, next func(byte) bool) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], s)
		if j < 0 {
			return false
		}
		at, end := i+j, i+j+len(s)
		if (at == 0 || !prev(text[at-1])) && (end == len(text) || !next(text[end])) {
			return true
		}
		i = at + 1
	}
}

func strList(v any) []string {
	switch v := v.(type) {
	case string:
		return strings.Split(v, ",")
	case []any:
		var out []string
		for _, a := range v {
			if s, ok := a.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func (c *ctx) startable() (bool, error) {
	out, err := c.l.Run("", "ready", "--json")
	if err != nil {
		return false, err
	}
	var ts []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(out), &ts); err != nil {
		return false, fail("kanban ready の返事が読めない")
	}
	for _, t := range ts {
		if t.ID == c.id {
			return true, nil
		}
	}
	return false, nil
}

func (c *ctx) after() []string {
	var out []string
	switch v := c.issue["after"].(type) {
	case []any:
		for _, a := range v {
			if s, ok := a.(string); ok {
				out = append(out, s)
			}
		}
	case string:
		out = append(out, v)
	}
	return out
}

func roleOf(profile string) string {
	if profile == chiefengineer.Profile {
		return launch.RoleChiefEngineer
	}
	return launch.RoleOf(profile)
}

// appendLaunch は起動できた端末 addr の起動の記録（contract.md §18）を課題の library/launches.jsonl に1行足す。
// 書けなくても起動は戻さない（端末はもう起きている）。stderr に1行出す。
func (c *ctx) appendLaunch(stderr io.Writer, rec launch.Record, addr string) {
	rec.Terminal = addr
	if err := launch.Append(launch.IssuePath(c.l.Dir, c.id), rec); err != nil {
		fmt.Fprintf(stderr, "andon issue: 起動の記録を書けない（起動は続ける）: %v\n", err)
	}
}
