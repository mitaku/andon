// Package chiefengineer は andon design start: オーナーと仕様・設計を対話する Chief Engineer を
// kanban の課題として起動する（docs/design.md §1.8）。
//
//	andon design start "<タイトル>" [--project <slug>]        repo は kanban の repos が1つならそれ
//	andon design start --repo <host/owner/repo> "<タイトル>"   kanban の repos が2つ以上（か無い）とき
//	andon design start --brief - "<タイトル>"                 経緯（オーナーの言葉の写し・読んだもの・決めたこと・出典）を stdin で渡す
//
// することは4つ: kanban に課題を足す（kanban add）・案件の repo に worktree と branch を切る
// （文書の PR をこの課題から出すため）・hc でプロファイル chief-engineer を起動する（hc run）・
// 課題を doing にして agent をその端末にする（kanban start）。
// 端末にはラベル herdr.space=andon-<slug>・herdr.tab=andon-<slug>-<課題 id> を付け、オーナーの Herdr App の指揮側の Space に
// 課題の tab として出す。hc attach は打たず、最後に出た場所を「<slug> / CE <id> <タイトル>」で出す（ADR-0002 決めたこと 8・14・17）。
// --brief - の文は依頼書の既定の行の下に続ける（Chief Engineer が最初に読むのは依頼書なので、送り直しが要っても残る）。
// Chief Engineer は1プロジェクトに同時に複数いてよい（ADR-0009 決めたこと 3）。ほかの Chief Engineer の端末には触らない
// （作り直しで戻った端末も片付けない。その課題は doing のまま残り、andon issue resume で続きから起動する。ADR-0012 決めたこと 12）。
//
// 置き場（andon issue start と同じ形。internal/spawn）:
//
//	worktree  <セルの repo>/.worktrees/<repo 名>/<slug>-<id>
//	branch    <slug>/<id>-<タイトルの英字の短い形>。origin/<既定の branch> から --no-track で切る
//	repo      $GHQ_ROOT（無ければ ghq root）/<host/owner/repo>
package chiefengineer

import (
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"andon/internal/boot"
	"andon/internal/launch"
	"andon/internal/ledger"
	"andon/internal/spawn"
	"andon/internal/tools"
)

const Usage = "usage: andon design start [--repo <host/owner/repo>] [--brief -] \"<タイトル>\"\n" +
	"--repo を省くと kanban の config.yaml の repos（1つのとき）。2つ以上なら --repo が要る。\n" +
	"kanban に課題を足し（プロファイル chief-engineer）、repo に worktree を切り、\n" +
	"hc で Chief Engineer を起動し、課題を doing にする。文書の PR はその課題から出る。\n" +
	"--brief - は stdin の文（経緯）を依頼書の既定の行の下に足す。\n" +
	"Chief Engineer は1プロジェクトに複数いてよい。ほかの Chief Engineer の端末には触らない（止まったものは andon issue resume）。\n"

// Profile は Chief Engineer のプロファイル（hc の template の名前）。
const Profile = ledger.ChiefEngineerProfile

const (
	exitFail  = 1
	exitUsage = 2
	exitFirst = 3 // 起きたが、最初のメッセージが届いていない
)

var (
	slugRe = spawn.SlugRe
	repoRe = spawn.RepoRe
	idRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	nameRe = spawn.NameRe
)

var output = spawn.Output

func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	repo, title, withBrief, ok := parseArgs(args)
	if !ok {
		fmt.Fprint(stderr, Usage)
		return exitUsage
	}
	extra := ""
	if withBrief {
		b, err := io.ReadAll(stdin)
		extra = strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
		if err != nil || extra == "" {
			fmt.Fprintf(stderr, "andon design start: --brief - の stdin が空（経緯を渡すか、--brief を省く）\n")
			return exitUsage
		}
	}
	die := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "andon design start: "+format+"\n", a...)
		return exitFail
	}

	if repo != "" && !repoRe.MatchString(repo) {
		fmt.Fprintf(stderr, "andon design start: repo が不正: '%s'（<host>/<owner>/<repo>）\n", repo)
		return exitUsage
	}
	cli := ledger.CLI
	if err := ledger.Check(); err != nil {
		return die("%v", err)
	}
	for _, c := range []string{"hc", "git"} {
		if _, err := exec.LookPath(c); err != nil {
			return die("%s が無い", c)
		}
	}

	root, err := output(nil, "", cli, "root")
	if err != nil || root == "" {
		return die("kanban が見つからない（--project <slug> で指す）")
	}
	slug := filepath.Base(root)
	if !slugRe.MatchString(slug) {
		return die("slug が不正: '%s'（kanban の root のフォルダ名。英小文字・数字・_・-）", slug)
	}
	if repo == "" {
		cfg, err := ledger.ReadConfig(filepath.Join(root, "kanban"))
		repos := cfg.Repos
		switch {
		case err != nil:
			fmt.Fprintf(stderr, "andon design start: kanban の config.yaml の repos が読めない。--repo <host/owner/repo> で渡す\n")
			return exitUsage
		case len(repos) != 1:
			fmt.Fprintf(stderr, "andon design start: kanban の repos が %d 個（%s）。--repo <host/owner/repo> で選ぶ\n", len(repos), strings.Join(repos, "・"))
			return exitUsage
		}
		repo = repos[0]
		if !repoRe.MatchString(repo) {
			return die("kanban の repos の値が不正: '%s'", repo)
		}
	}
	repoDir, err := spawn.RepoPath(repo)
	if err != nil {
		return die("%v", err)
	}
	// 置き場の git を確かめる（spawn.CheckClone）。git -C だけで確かめると、置き場が repo でないとき（作りかけの clone・repo でない
	// フォルダ）に外側の repo（GHQ_ROOT を囲む repo）を辿って在ると見る
	if err := spawn.CheckClone(repoDir); err != nil {
		return die("リポジトリが無い: %s（ghq get する。%v）", repoDir, err)
	}
	env := []string{"KANBAN_ROOT=" + root}

	command, found, err := spawn.TemplateCommand(Profile)
	if err != nil {
		return die("%v", err)
	}
	if !found {
		return die("プロファイル %s の template が無い（hc templates で確かめる。作るのはオーナー）", Profile)
	}

	brief := "# " + title + "\n\n" +
		"Chief Engineer の課題。オーナーと直接話して仕様・設計を詰め、文書にして Chief of Staff へ渡す。\n" +
		"タイトルはオーナーの1行。手順は skill chief-engineer。\n"
	if extra != "" {
		brief += "\n" + extra + "\n"
	}
	id, err := output(env, brief, cli, "add", title, "--repo", repo, "--profile", Profile, "--brief", "-")
	if err != nil || !idRe.MatchString(id) {
		return die("%s add に失敗: %v %q", cli, err, id)
	}

	name := strings.ToLower(slug + "-" + id)
	if !nameRe.MatchString(name) {
		return die("端末の名前 %s が hc の決まり（a-z 0-9 - _ で32字まで）に合わない。課題 %s は todo のまま残る", name, id)
	}
	wt, err := spawn.NewWorktree(repoDir, slug, id, title)
	if err != nil {
		return die("%v。課題 %s は todo のまま残る", err, id)
	}
	if _, err := output(env, "", cli, "set", id, "branch="+wt.Branch, "worktree="+wt.Path); err != nil {
		wt.Remove()
		return die("%s set %s branch/worktree に失敗: %v。課題 %s は todo のまま残る", cli, id, err, id)
	}
	undo := func() {
		wt.Remove()
		output(env, "", cli, "set", id, "branch=", "worktree=") //nolint:errcheck // 戻しは試すだけで、先の失敗を返す
	}
	cwd := wt.Path
	// skill chief-engineer はプロファイルの command（--append-system-prompt-file）が system prompt に足す
	msg := spawn.FirstMessage(slug, id, filepath.Join(root, "kanban", "issues", id, "brief.md"))

	// 信頼の画面を出さない: boot のあとに追加した repo の根も、起動する前に足す（boot と同じ手。足りていれば何も書かない）
	if err := boot.TrustFromOS(io.Discard); err != nil {
		fmt.Fprintf(stderr, "andon design start: 信頼の設定を足せない（続ける。信頼の画面が出れば答える）: %v\n", err)
	}
	// セッションの id は Andon が決めて渡し（template の command が端末のラベルから読む）、kanban の session に書く（ADR-0012 決めたこと 11）
	session := spawn.NewSession()
	labels := append(Labels(slug, id, title), spawn.SessionLabel+"="+session)
	rec := launch.Gather(launch.Spec{Role: launch.RoleChiefEngineer, Launch: launch.LaunchStart, Issue: id, Profile: Profile, Template: Profile,
		Command: &command, Session: session, Repo: repo, RepoPath: wt.Path, Brand: ledger.Brand(Profile)})
	// 宣言を満たす: worktree の mise.toml の道具を、hc run の前に入れる（ADR-0063 決めたこと 6・7。満たせなくても起動は続ける）
	tools.Warn(stderr, "andon design start", wt.Path)
	run, err := spawn.Run(name, labels, cwd, Profile, msg)
	if err != nil {
		undo()
		return die("%v。worktree と branch を戻した。課題 %s は todo のまま残る", err, id)
	}
	rec.Terminal = run.Address
	if err := launch.Append(launch.IssuePath(filepath.Join(root, "kanban"), id), rec); err != nil {
		fmt.Fprintf(stderr, "andon design start: 起動の記録を書けない（起動は続ける）: %v\n", err)
	}
	// 端末が finish の前に終わっても、finish がその端末が残したプロセスを止められるよう、印を控える（andon issue start と同じ）
	if err := spawn.RecordScope(run.Address); err != nil {
		fmt.Fprintf(stderr, "andon design start: %s\n", spawn.UnrecordedScope(err))
	}

	// branch と worktree は作った worktree の checkout から書かせる（cwd に頼らない。dispatcher のレビュアーと同じ口）
	if _, err := spawn.OutputIn(cwd, append(env, "HC_TERMINAL_ID="+run.Address), "", cli, "start", id, "--worktree", wt.Path); err != nil {
		return die("%s start %s に失敗: %v（端末 %s は起きている）", cli, id, err, run.Address)
	}
	if _, err := output(env, "", cli, "set", id, "session="+session); err != nil {
		return die("%s set %s session=%s に失敗: %v（端末 %s は起きている。resume するには kanban に session を手で書く）", cli, id, session, err, run.Address)
	}

	place := where(slug, id, title)
	if !run.First.Delivered() {
		// 手で送る行（ResendHint の最後）は shell にそのまま貼れるよう、文の最後に置く
		fmt.Fprintf(stderr, "andon design start: %s（%s）に最初のメッセージが届いていない: %s（App では %s）。%s\n",
			run.Address, name, run.Reason(), place, spawn.ResendHint(run.Address, Profile, msg))
		fmt.Fprintf(stdout, "andon design start: 出た場所 %s（%s）\n", place, run.Address)
		return exitFirst
	}
	fmt.Fprintf(stdout, "andon design start: %s（%s）を %s（%s）で起動した。cwd %s branch %s\n", id, title, run.Address, name, cwd, wt.Branch)
	fmt.Fprintf(stdout, "andon design start: 次: 出た場所の端末で Chief Engineer と話す。流れは andon issue trace %s --project %s で見る\n", id, slug)
	fmt.Fprintf(stdout, "andon design start: 出た場所 %s（%s）\n", place, run.Address)
	return 0
}

// Labels は Chief Engineer の端末のラベル（andon issue resume も同じものを付ける）。指揮側の Space に課題の tab として出す。
func Labels(slug, id, title string) []string {
	return []string{"role=" + Profile, "project=" + slug, "issue=" + id, "title=" + title,
		"herdr.space=andon-" + slug, "herdr.tab=andon-" + slug + "-" + id}
}

// where はオーナーに端末を指す言い方「<Space 名> / <tab 名>」（ADR-0002 決めたこと 16・17）。名前は App の mod が付ける。
func where(slug, id, title string) string {
	return slug + " / CE " + id + " " + title
}

// parseArgs は --repo <r>（--repo=<r> も）・--brief -（--brief=- も。stdin のほかは受けない）とタイトル1つを受ける。
func parseArgs(args []string) (repo, title string, brief, ok bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case (a == "--brief" && i+1 < len(args) && args[i+1] == "-" || a == "--brief=-") && !brief:
			brief = true
			if a == "--brief" {
				i++
			}
		case a == "--repo" && i+1 < len(args) && repo == "":
			repo = args[i+1]
			i++
		case strings.HasPrefix(a, "--repo=") && repo == "":
			repo = strings.TrimPrefix(a, "--repo=")
		case strings.HasPrefix(a, "-") || title != "":
			return "", "", false, false
		default:
			title = strings.TrimSpace(a)
			if title == "" || strings.ContainsAny(a, "\r\n") {
				return "", "", false, false
			}
		}
	}
	return repo, title, brief, title != ""
}
