package issue

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/ledger"
)

const CreateUsage = "usage: andon issue create \"<タイトル>\" [kanban add の旗…] [<key>=<value>…] [--reason <key>=<理由>]… [--dry-run] [--json]\n" +
	"担当の課題を足し、予約キーを書き、依頼書の ## Settings 欄を予約キーから書く（Chief of Staff が打つ）。\n" +
	"kanban add の旗: --repo <r>・--profile <p>・--parent <id>・--round <k>・--after <id,…>・--phase <id>・--status <s>・--brief <file|->。\n" +
	"予約キー: review・must_fix・reviewer・review_rounds・merge・deliverable・estimate・acceptance（値は contract.md §2）。\n" +
	"予約キーでないキーか知らない値があれば、何も足さずに終了コード 1。\n" +
	"--reason は既定から変えたキーの理由で、Settings 欄の行の ★ に続けて書く。\n" +
	"--repo の checkout で origin から取り直した既定の branch が検証の地図（.claude/skills/verify-andon/features/README.md）を持てば、担当の課題の依頼書の末尾に\n" +
	"「検証の地図:」の行（地図に細かい機能を足すことは範囲の中）を足す。決定の記録の置き場（docs/decisions/）を持てば、「決定の記録:」の行\n" +
	"（決定を足すか変える差分に記録を足すことは範囲の中）を足す。checkout が読めなければ理由を1行出して足さずに続ける。\n" +
	"--dry-run は何も書かずに、足す課題・書くキー・依頼書を出す。--json は出すものを JSON にする。\n" +
	"足したら id と、次に打つ andon issue start <id> を出す。\n"

// createFlags は kanban add に渡す、値を取る旗（kanban add の使い方のとおり）。
var createFlags = []string{"--repo", "--profile", "--parent", "--round", "--after", "--phase", "--status", "--brief"}

// keyWordRe は key=value の形の語（タイトルの書き忘れを見分ける）。
var keyWordRe = regexp.MustCompile(`^[a-z][a-z_]*=`)

// createKeys は andon issue create が受ける予約キー: 依頼書の ## Settings の行になるキー（playbooks/brief.md の表）。
// machine（まだ使えない）・hold・later などの印は受けない（ADR-0053 決めたこと 18。オーナーの課題の印は andon issue ask --new）。
var createKeys = []string{"review", "reviewer", "must_fix", "review_rounds", "merge", "deliverable", "acceptance", "estimate"}

type createPlan struct {
	DryRun    bool     `json:"dry_run,omitempty"`
	ID        string   `json:"id,omitempty"`
	Title     string   `json:"title"`
	Add       []string `json:"add"`  // kanban add に渡す引数
	Keys      []string `json:"keys"` // kanban set に渡す key=value
	BriefPath string   `json:"brief_path,omitempty"`
	Brief     string   `json:"brief"` // Settings 欄を書いたあとの依頼書（依頼書が無ければ空）
	Missing   []string `json:"missing"`
	Next      string   `json:"next"`
	slug      string   // 次の1手の --project に書くプロジェクト
	reviewers []string // プロジェクトのレビュアーの並び（reviewer の既定と印）
	filled    string   // command が規則の値で補った予約キー（渡していない。欄の照合では渡していないものとして扱う）
}

func Create(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	refuse := func(rc int, format string, a ...any) int {
		fmt.Fprintf(stderr, "andon issue create: "+format+"\n", a...)
		return rc
	}
	var title string
	var add, keys []string
	var dry, asJSON, haveTitle, words bool
	vals, reasons := map[string]string{}, map[string]string{}
	brief := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case words || !strings.HasPrefix(a, "-") || a == "-":
			if !haveTitle {
				// タイトルを書き忘れると最初の key=value がタイトルに吸われて課題が足される。= を含むタイトルは -- のあとに置く
				if !words && keyWordRe.MatchString(a) {
					return refuse(exitFail, "タイトルが無い（最初の語 %s が key=value の形）。= を含むタイトルなら -- のあとに置く。何も足していない", a)
				}
				title, haveTitle = a, true
				continue
			}
			k, v, ok := strings.Cut(a, "=")
			if !ok || k == "" {
				fmt.Fprint(stderr, CreateUsage)
				return exitUsage
			}
			if !slices.Contains(createKeys, k) {
				return refuse(exitFail, "%s は andon issue create が受ける予約キーでない（受けるのは %s）。何も足していない", k, strings.Join(createKeys, "・"))
			}
			if _, dup := vals[k]; dup {
				return refuse(exitFail, "%s が 2 つある。何も足していない", k)
			}
			vals[k] = v
			keys = append(keys, k+"="+v)
		case a == "--":
			words = true
		case a == "--dry-run" && !dry:
			dry = true
		case a == "--json" && !asJSON:
			asJSON = true
		case a == "--reason" && i+1 < len(args):
			k, why, ok := strings.Cut(args[i+1], "=")
			if !ok || strings.TrimSpace(why) == "" || strings.ContainsAny(why, "\r\n") {
				return refuse(exitUsage, "--reason は <key>=<理由> で、理由は空でない 1 行にする: %q", args[i+1])
			}
			if _, dup := reasons[k]; dup {
				return refuse(exitUsage, "--reason %s が 2 つある", k)
			}
			reasons[k] = why
			i++
		case slices.Contains(createFlags, a) && i+1 < len(args):
			if a == "--brief" {
				brief = args[i+1]
			}
			add = append(add, a, args[i+1])
			i++
		default:
			fmt.Fprint(stderr, CreateUsage)
			return exitUsage
		}
	}
	if !haveTitle || strings.TrimSpace(title) == "" {
		fmt.Fprint(stderr, CreateUsage)
		return exitUsage
	}
	// 予約キーは足す前に schema（issue-keys）で確かめる。知らない値があれば何も足さない（決めたこと 18）
	for _, kv := range keys {
		k, v, _ := strings.Cut(kv, "=")
		if _, err := contract.Encode(contract.SchemaIssueKeys, map[string]string{k: v}); err != nil {
			return refuse(exitFail, "%s は知らない値（%v）。何も足していない", kv, err)
		}
	}
	l, err := ledger.Open()
	if err != nil {
		return refuse(exitFail, "%v", err)
	}
	// reviewer はプロジェクトの並びと担当のブランドで決まる候補から選ぶ（ADR-0070 決めたこと 7）。読めなければ既定の並びで続け、理由を 1 行出す
	profile := profileArg(add)
	rs, rerr := delegate.Reviewers(delegate.Workspace(), l.Slug)
	filled := ""
	if _, ok := vals["reviewer"]; rerr != nil && !settingsKept(profile) && (ok || vals["review"] == "on") {
		// 並びを使う（reviewer を照らすか補う）ときだけ、読めなかった理由を出す
		fmt.Fprintf(stderr, "andon issue create: %v\n", rerr)
	}
	if !settingsKept(profile) {
		candidates := ledger.ReviewerCandidates(profile, rs)
		if v, ok := vals["reviewer"]; ok && !slices.Contains(candidates, v) {
			return refuse(exitFail, "reviewer=%s はこの課題のレビュアーの候補に無い（候補は選ぶ順に %s。project.json の chief_of_staff.reviewers と担当のブランドで決まる）。何も足していない", v, strings.Join(candidates, "・"))
		}
		if _, ok := vals["reviewer"]; !ok && vals["review"] == "on" {
			v := ledger.RuleReviewer(profile, rs)
			vals["reviewer"], filled = v, "reviewer"
			keys = append(keys, "reviewer="+v)
		}
	}
	for k := range reasons {
		v, ok := vals[k]
		switch {
		case !ok:
			return refuse(exitFail, "--reason %s のキーを渡していない。何も足していない", k)
		case !ledger.Marked(ledger.Issue{"profile": profile}, k, v, rs):
			return refuse(exitFail, "--reason %s: %s=%s は既定どおりなので、Settings 欄に印も理由も付かない。何も足していない", k, k, v)
		}
	}
	p := &createPlan{DryRun: dry, Title: title, Add: append(append([]string{"add"}, add...), "--", title), Keys: keys, reviewers: rs}
	p.filled = filled
	if err := p.run(l, stdin, stderr, brief, reasons); err != nil {
		return refuse(exitFail, "%v", err)
	}
	if asJSON {
		stdout.Write(contract.Marshal(p))
		return 0
	}
	p.print(stdout)
	return 0
}

// profileArg は kanban add に渡す --profile の値（無ければ空）。
func profileArg(add []string) string {
	for i := 0; i+1 < len(add) && add[i] != "--"; i++ {
		if add[i] == "--profile" {
			return add[i+1]
		}
	}
	return ""
}

// run は課題を足し（kanban add）、予約キーを書き（kanban set。書き手は打った端末）、依頼書の Settings 欄を書く。
// --dry-run なら何も書かず、足すはずの課題と、Settings 欄を書いたあとの依頼書を作るだけ。
// kanban add は旗の並べ方をそのまま受けるので、旗の確かめは kanban の CLI に任せる（--dry-run は確かめない）。
func (p *createPlan) run(l *ledger.Ledger, stdin io.Reader, stderr io.Writer, brief string, reasons map[string]string) error {
	var text string
	if brief != "" {
		b, err := readInput(stdin, brief)
		if err != nil {
			return err
		}
		text = string(b)
	}
	t := ledger.Issue{"profile": profileArg(p.Add)}
	for i := 0; i+1 < len(p.Add) && p.Add[i] != "--"; i++ {
		if p.Add[i] == "--repo" {
			t["repo"] = p.Add[i+1]
		}
	}
	for _, kv := range p.Keys {
		k, v, _ := strings.Cut(kv, "=")
		t[k] = v
	}
	if brief != "" {
		// 空の依頼書に欄だけを書くと、start の「依頼書が無い」の断りを素通りして中身の無い依頼書で起動してしまう
		if strings.TrimSpace(text) == "" {
			return fmt.Errorf("依頼書（--brief %s）が空。< brief.md の付け忘れでないか。何も足していない", brief)
		}
		// 欄にだけ書いた値（渡し忘れた予約キー）を、欄の書き直しで黙って捨てない。command が補った値は渡していないものとして照らす
		// （欄の Reviewer が規則の値と違えば、補った値で上書きせずに断る）
		given := maps.Clone(t)
		delete(given, p.filled)
		if d := ledger.SettingsDropped(text, given, p.reviewers); len(d) > 0 && !settingsKept(t.Str("profile")) {
			return fmt.Errorf("依頼書の ## Settings 欄に、渡していない予約キーの値がある（%s）。key=value で渡すか、欄から消す。何も足していない", strings.Join(d, "・"))
		}
	}
	if brief != "" && !settingsKept(t.Str("profile")) && t.Str("repo") != "" {
		// 検証の地図を持つ repo の担当の課題は、地図に細かい機能を足すことが範囲の中だと依頼書に書く。守ることが範囲を直す所だけに
		// 絞ると、地図の変更が範囲の外に読めて、担当が範囲を広げて止まるか、1回目のレビューで検証の道か範囲の指摘が返った。
		// 決定の記録の置き場を持つ repo も同じで、守ることや依頼書が指した書く形に従った担当が記録を足さず、1回目のレビューで
		// 決定の記録が無いと返るか、反論の段で範囲の外と読んで捨てた
		switch marks, err := repoMarks(t.Str("repo")); {
		case err != nil:
			fmt.Fprintf(stderr, "andon issue create: repo %s の検証の地図（%s）と決定の記録の置き場（%s）を読めない（続ける。依頼書に「検証の地図:」と「決定の記録:」の行を足していない。地図を持つ repo なら、足した課題の brief.md の末尾に次の行を写す: %s 記録の置き場を持つ repo なら、次の行も写す: %s）: %v\n", t.Str("repo"), verifyMapDir, decisionsDir, verifyMapLine, decisionsLine, err)
		default:
			with := text
			if marks.verifyMap {
				with = withBriefLine(with, verifyMapLine)
			}
			if marks.decisions {
				with = withBriefLine(with, decisionsLine)
			}
			if with != text {
				// kanban add は --brief <ファイル> ならそのファイルを読むので、行を足した依頼書を stdin で渡す（元のファイルは変えない）
				text = with
				for i := 0; i+1 < len(p.Add) && p.Add[i] != "--"; i++ {
					if p.Add[i] == "--brief" {
						p.Add[i+1] = "-"
					}
				}
			}
		}
	}
	p.slug = l.Slug
	if p.DryRun {
		if brief != "" && !settingsKept(t.Str("profile")) {
			text, _ = ledger.RewriteSettings(text, t, reasons, p.reviewers)
		}
		p.Brief, p.ID = text, "<id>"
		p.next(t, brief != "")
		p.ID = ""
		return nil
	}
	id, err := l.Run(text, p.Add...)
	if err != nil {
		return err
	}
	p.ID = ledger.CanonID(strings.TrimSpace(id))
	if len(p.Keys) > 0 {
		if _, err := l.Run("", append([]string{"set", p.ID}, p.Keys...)...); err != nil {
			return fmt.Errorf("%s を足したが予約キーを書けない: %v。create は打ち直さず（課題が2件になる）、Chief of Staff の端末で kanban set %s %s を打つ", p.ID, err, p.ID, strings.Join(p.Keys, " "))
		}
	}
	t, err = l.Show(p.ID)
	if err != nil {
		return fmt.Errorf("%s を足して予約キーを書いたが、課題を読み直せない: %v。create は打ち直さず（課題が2件になる）、andon issue start %s を打つ", p.ID, err, p.ID)
	}
	p.BriefPath = filepath.Join(l.Dir, "issues", p.ID, "brief.md")
	_, statErr := os.Stat(p.BriefPath)
	hasBrief := statErr == nil
	if hasBrief && !settingsKept(t.Str("profile")) {
		// 欄を書けなくても課題と予約キーは揃っている（start が起動の前に書く）。打ち直して課題を2件にしないよう、断らずに言うだけ
		if p.Brief, err = writeSettings(l.Dir, p.BriefPath, t, reasons, p.reviewers); err != nil {
			fmt.Fprintf(stderr, "andon issue create: 依頼書 %s の ## Settings 欄を書けない（続ける。andon issue start が起動の前に書く）: %v\n", p.BriefPath, err)
		}
	} else if hasBrief {
		b, _ := os.ReadFile(p.BriefPath)
		p.Brief = string(b)
	}
	p.next(t, hasBrief)
	return nil
}

// next は次に打つ1手（決めたこと 14）: andon issue start が求める予約キーが無ければそれを書く kanban set の行、
// 依頼書が無ければ書く場所、揃っていれば andon issue start <id>。
func (p *createPlan) next(t ledger.Issue, hasBrief bool) {
	keys, optional := requiredSettings(t)
	var args []string
	p.Missing = []string{}
	if t.Str("profile") == "" {
		// profile が無いと andon issue start が断る
		p.Missing = append(p.Missing, "profile")
		args = append(args, "'profile=<名前>'")
	}
	for _, k := range keys {
		if v := t.Str(k); v == "" && !optional[k] {
			p.Missing = append(p.Missing, k)
			args = append(args, "'"+k+"="+settingChoices[k]+"'")
		}
	}
	start := "andon issue start " + p.ID
	if p.slug != "" {
		start += " --project " + p.slug
	}
	switch {
	case len(args) > 0:
		p.Next = fmt.Sprintf("kanban set %s %s を打ってから %s", p.ID, strings.Join(args, " "), start)
	case !hasBrief:
		p.Next = fmt.Sprintf("依頼書 %s を書いてから %s", or(p.BriefPath, "brief.md"), start)
	default:
		p.Next = start
	}
}

func (p *createPlan) print(w io.Writer) {
	if p.DryRun {
		fmt.Fprintf(w, "andon issue create: 足すもの（--dry-run。何も書いていない）: kanban %s\n", strings.Join(p.Add, " "))
		if len(p.Keys) > 0 {
			fmt.Fprintf(w, "andon issue create: 書く予約キー: %s\n", strings.Join(p.Keys, " "))
		}
		if p.Brief != "" {
			fmt.Fprintf(w, "--- 依頼書（Settings 欄を書いたあと）\n%s", p.Brief)
			if !strings.HasSuffix(p.Brief, "\n") {
				fmt.Fprintln(w)
			}
		}
		fmt.Fprintf(w, "andon issue create: 次: %s\n", strings.ReplaceAll(p.Next, "<id>", "<足した id>"))
		return
	}
	fmt.Fprintf(w, "andon issue create: %s（%s）を足した", p.ID, p.Title)
	if len(p.Keys) > 0 {
		fmt.Fprintf(w, "。予約キー %s を書いた", strings.Join(p.Keys, " "))
	}
	if p.BriefPath != "" && p.Brief != "" {
		fmt.Fprintf(w, "。依頼書 %s の ## Settings 欄を予約キーから書いた", p.BriefPath)
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "andon issue create: 次: %s\n", p.Next)
}

// verifyMapLine は、検証の地図を持つ repo の担当の課題の依頼書に andon issue create が足す行（playbooks/brief.md の欄の読み方の6つ目）。
// 行に repo のファイルのパスや名前を書かない（地図の置き場の名前も、symlink と補完のファイルの名前に当たる）。マージのあとの影響（BriefRefs）は、マージした PR のファイルのパスか名前が依頼書に
// あると課題を「影響あり」に数えるので、地図の道や検査の名前を書くと、それに触れたマージのたびに担当の課題を止めさせる。
const verifyMapLine = "検証の地図: この repo は検証の地図（検証の skill の、細かい機能と見る道の置き場）を持つ。変えた振る舞いを打つ細かい機能を地図に足すか直すこと" +
	"（見るファイル・照らす条件の表・道の台本・当たる場合の検査・「地図が覆わないもの」の行）は、" +
	"守ることが範囲を狭く書いていても、この課題の範囲の中。担当は範囲の問いを出さずに地図を足し、レビュアーは地図の変更を範囲の外と指さない。"

// decisionsDir は決定の記録の置き場（1件1ファイル）。この置き場を持つ repo の担当の課題に、andon issue create が decisionsLine を足す。
const decisionsDir = "docs/decisions"

// decisionsLine は、決定の記録の置き場を持つ repo の担当の課題の依頼書に andon issue create が足す行（playbooks/brief.md の欄の読み方の7つ目）。
// 守ることが範囲を狭く書くか、依頼書が直す所や書く形（行末への追記など）を指すと、決定を変える差分に記録を足すことが範囲の外に読めた。
// 担当は依頼書に従って記録を足さず、1回目のレビューで決定の記録が無いと返るか、反論の段で範囲の外と読んで捨てた。
// verifyMapLine と同じく、行に repo のファイルの名前を書かない（マージのあとの影響の照らし BriefRefs に当たる）。置き場の名前は書くが、
// 同じ名前のファイルは無い（TestBriefLinesReferNoFile が見る）。
const decisionsLine = "決定の記録: この repo は決定の記録の置き場（" + decisionsDir + "/）を持つ。" +
	"差分が決定（決まり・約束・設計の選択で、skill や手引きの文だけの決まりも含む）を足すか変えるなら、その記録を置き場に足すことは、" +
	"守ることが範囲を狭く書いていても、依頼書が直す所や書く形を指していても、この課題の範囲の中。書き方（覆すときの印も）は repo の文書に従う。" +
	"担当は範囲の問いを出さずに記録を足し、レビュアーは記録の追加を範囲の外と指さない。"

// briefMarks は、依頼書に行を足すかを決める、repo の origin の既定の branch の木の印。
type briefMarks struct {
	verifyMap bool // 検証の地図（verifyMapDir の README.md）を持つ
	decisions bool // 決定の記録の置き場（decisionsDir のフォルダ）を持つ
}

// repoMarks は、repo の checkout（GHQ_ROOT の下）から origin に既定の branch を聞いて取り直し（finish と同じ defaultBranch）、
// その木が検証の地図と決定の記録の置き場を持つか。fetch していない checkout の古い追跡の木で「無い」と読まない。
// checkout が無い・origin に聞けない・取り直せない・木が読めなければ誤りを返す（読めない木を「無い」と取り違えない）。
func repoMarks(repo string) (briefMarks, error) {
	dir, err := repoDirOf(repo)
	if err != nil {
		return briefMarks{}, err
	}
	def := defaultBranch(dir)
	if def == "" {
		return briefMarks{}, fmt.Errorf("%s で origin の既定の branch を聞いて取り直せない", dir)
	}
	mapPath := verifyMapDir + "/README.md"
	// フォルダの名前で聞くと、ls-tree はフォルダの中でなくフォルダそのものの行（種類つき）を出す。種類で同じ名前のファイルと見分ける
	out, err := git(dir, "ls-tree", "refs/remotes/origin/"+def, "--", mapPath, decisionsDir)
	if err != nil {
		return briefMarks{}, err
	}
	var m briefMarks
	for _, ln := range strings.Split(out, "\n") {
		meta, name, ok := strings.Cut(ln, "\t")
		if !ok {
			continue
		}
		f := strings.Fields(meta)
		if len(f) != 3 {
			continue
		}
		switch {
		case name == mapPath && f[1] == "blob":
			m.verifyMap = true
		case name == decisionsDir && f[1] == "tree":
			m.decisions = true
		}
	}
	return m, nil
}

// withBriefLine は、依頼書の末尾に line を足す。同じ行が既にあれば足さない（打ち直しや写しで2行にしない）。
func withBriefLine(text, line string) string {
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
