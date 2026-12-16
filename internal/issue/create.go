package issue

import (
	"errors"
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

const CreateUsage = "usage: andon issue create \"<タイトル>\" [kanban add の旗…] [<key>=<value>…] [--reason <key>=<理由>]… [--signal <key> [--link <url>]…] [--dry-run] [--json]\n" +
	"担当の課題を足し、予約キーを書き、依頼書の ## Settings 欄を予約キーから書く（Chief of Staff が打つ）。\n" +
	"kanban add の旗: --repo <r>・--profile <p>・--parent <id>・--round <k>・--after <id,…>・--phase <id>・--status <s>・--brief <file|->。\n" +
	"予約キー: review・must_fix・reviewer・review_rounds・merge・deliverable・estimate・acceptance（値は contract.md §2）。\n" +
	"予約キーでないキーか知らない値があれば、何も足さずに終了コード 1。\n" +
	"--reason は既定から変えたキーの理由で、Settings 欄の行の ★ に続けて書く。\n" +
	"--signal は信号から切る課題の信号の key（signal の通知の detail の key）。信号の記録に無い key は断る。課題の links に信号の url と key と\n" +
	"--link の URL を書く。依頼書（--brief）が要り、依頼書に「再現:」の行（失敗を再現する command と、失敗を期待する記録）が無ければ断る。\n" +
	"--signal を渡さずに、依頼書が now の信号の url か key を指していれば断る（何も足さない）。\n" +
	"--repo の checkout で origin から取り直した既定の branch が決定の記録の置き場（docs/decisions/）を持てば、担当の課題の依頼書の末尾に\n" +
	"「決定の記録:」の行（決定を足すか変える差分に記録を足すことは範囲の中）を足す。checkout が読めなければ理由を1行出して足さずに続ける。\n" +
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
	Brief     string   `json:"brief"`           // Settings 欄を書いたあとの依頼書（依頼書が無ければ空）
	Links     []string `json:"links,omitempty"` // 課題の links に書く値（--signal の url・key と --link）
	Missing   []string `json:"missing"`
	Next      string   `json:"next"`
	slug      string   // 次の1手の --project に書くプロジェクト
	reviewers []string // プロジェクトのレビュアーの並び（reviewer の既定と印）
	filled    string   // command が規則の値で補った予約キー（渡していない。欄の照合では渡していないものとして扱う）
	signal    string   // --signal の key（信号から切る課題。空なら依頼書が信号を指していないかを見る）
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
	brief, sigKey := "", ""
	var extra []string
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
		case a == "--signal" && i+1 < len(args) && sigKey == "":
			if sigKey = strings.TrimSpace(args[i+1]); sigKey == "" || strings.ContainsAny(sigKey, ", \t\r\n") {
				return refuse(exitUsage, "--signal は空白とコンマを含まない信号の key にする: %q", args[i+1])
			}
			i++
		case a == "--link" && i+1 < len(args):
			if v := args[i+1]; !strings.HasPrefix(v, "https://") || strings.ContainsAny(v, ", \t\r\n") {
				return refuse(exitUsage, "--link は空白とコンマを含まない https:// の URL にする: %q", v)
			}
			extra = append(extra, args[i+1])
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
	if len(extra) > 0 && sigKey == "" {
		return refuse(exitUsage, "--link は --signal と一緒に渡す")
	}
	if sigKey != "" && brief == "" {
		return refuse(exitFail, "--signal の課題は依頼書（--brief）が要る（「再現:」の行を書く）。何も足していない")
	}
	l, err := ledger.Open()
	if err != nil {
		return refuse(exitFail, "%v", err)
	}
	var links []string
	if sigKey != "" {
		if links, err = signalLinks(l, sigKey, extra); err != nil {
			return refuse(exitFail, "%v", err)
		}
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
	p.filled, p.signal, p.Links = filled, sigKey, links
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
		if why := checkSignalBrief(l.Slug, p.signal, text, stderr); why != "" {
			return errors.New(why)
		}
		// 確かめた中身をそのまま足す。kanban add に --brief <ファイル> を渡すと、確かめたあとに書き換わったファイルを読み直す
		for i := 0; i+1 < len(p.Add) && p.Add[i] != "--"; i++ {
			if p.Add[i] == "--brief" {
				p.Add[i+1] = "-"
			}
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
		// 決定の記録の置き場を持つ repo の担当の課題は、記録を足すことが範囲の中だと依頼書に書く。守ることや依頼書が指した書く形に
		// 従った担当が記録を足さず、1回目のレビューで決定の記録が無いと返るか、反論の段で範囲の外と読んで捨てた
		switch with, err := ledger.DecisionsBrief(text, t.Str("repo"), t.Str("profile")); {
		case err != nil:
			fmt.Fprintln(stderr, ledger.DecisionsUnread("andon issue create", t.Str("repo"), "足した課題の brief.md の末尾", err))
		default:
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
	if set := p.setArgs(); len(set) > 0 {
		if _, err := l.Run("", append([]string{"set", p.ID}, set...)...); err != nil {
			return fmt.Errorf("%s を足したが予約キーを書けない: %v。create は打ち直さず（課題が2件になる）、Chief of Staff の端末で kanban set %s %s を打つ", p.ID, err, p.ID, strings.Join(set, " "))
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
		b, err := os.ReadFile(p.BriefPath)
		if err != nil {
			// 課題と予約キーはもう揃っている。打ち直して課題を2件にしないよう、断らずに言うだけ（start が起動の前に読み直す）
			fmt.Fprintf(stderr, "andon issue create: 依頼書 %s を読めない（続ける）: %v\n", p.BriefPath, err)
		}
		p.Brief = string(b)
	}
	p.next(t, hasBrief)
	return nil
}

// setArgs は kanban set に渡す key=value（予約キーと、信号から切る課題の links）。
func (p *createPlan) setArgs() []string {
	set := slices.Clone(p.Keys)
	if len(p.Links) > 0 {
		set = append(set, "links="+strings.Join(p.Links, ","))
	}
	return set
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
		if len(p.Links) > 0 {
			fmt.Fprintf(w, "andon issue create: 書く links: %s\n", strings.Join(p.Links, ","))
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
	if len(p.Links) > 0 {
		fmt.Fprintf(w, "。links に %s を書いた", strings.Join(p.Links, ","))
	}
	if p.BriefPath != "" && p.Brief != "" {
		fmt.Fprintf(w, "。依頼書 %s の ## Settings 欄を予約キーから書いた", p.BriefPath)
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "andon issue create: 次: %s\n", p.Next)
}

// decisionsDir・decisionsLine は、担当の課題を足す3つの道（andon issue create・andon triage apply・andon retro apply）が共有する
// ledger の文の別名（正は ledger.DecisionsLine）。
const (
	decisionsDir  = ledger.DecisionsDir
	decisionsLine = ledger.DecisionsLine
)
