package issue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

const (
	ShowUsage = "usage: andon issue show <id>\n" +
		"予約キー（既定で埋めたもの）・report.json・レビューの照合を JSON で出す（読むだけ）。\n"
	ReportUsage = "usage: andon issue report <id> [--pr <url>] [--data <json>] < report.md\n" +
		"report.json を書き（commit は HEAD）、stdin の Markdown で kanban に報告する。\n" +
		"--data は report.json の任意のキー（pr・estimate・plan・waived・acceptance・risk・next・observation・remember・agents_md・gaps）の JSON object。\n" +
		"--pr を省くと前の report.json の pr を、--data に無いキーはどれも前の report.json から引き継ぐ（引き継いだキーを1行で出す。配列は空の配列で取り下げる）。\n" +
		"review_request は、HEAD が前の report.json の commit と同じ間だけ引き継ぐ（HEAD が進めば消える。頼み直しは review-request）。\n" +
		"review: off で pr がまだ無い課題は、手元の差分（commit 済みの HEAD まで）で gate がレビューを求めるかの見込みを1行出す（worker skill §4）。\n" +
		"pr がまだ無く、手元の差分が tests/ の下を除いて size_review_lines 以上なら、review の値によらず、1回目のレビューの前に反論の段が要ると1行出す。\n" +
		"pr がまだ無く、手元の差分が tests を除いて size_review_lines 以上で、変更の案内を渡していなければ、変更の案内を書く見込みを1行出す。\n" +
		"acceptance[] の evidence・text、waived[] の reason にセルの中の語があれば、PR の Artifacts ではその所を省くと1行出す（断らない）。\n"
	ReviewRequestUsage = "usage: andon issue review-request <id> [< report.md]\n" +
		"report.json に review_request を足して報告する（レビューを頼む。回数・前回の commit は command が数える）。\n" +
		"stdin を省くと前の報告の本文にレビュー依頼の行を足す。渡せば置き換える。\n" +
		"レビューが要るかは gate と同じ条件で決める: review: on か、PR の差分がレベル B・C（review: off でも）。\n" +
		"1回目は、報告の ## Report に反論の段の行（「反論: …。疑い N 件 …」。件数は数字）が無く、手元の差分（commit 済みの HEAD まで）が tests/ の下を除いて size_review_lines 以上か、数えられなければ断る（worker skill §4）。\n" +
		"前の回のレビューに Must fix 以上の critical・major が返った頼み直しは、「変種: <前の回の課題> の指摘のうち直した N 件。当てた変種 V 件（記録 R）」の行を求める。\n" +
		"当てた変種ごとに、前の回のレビューが見た commit の木で落ちた記録（andon issue record --expect fail。そのレビュアーの課題ができたあとに撮ったもの）を「記録 R」で指し、同じ command を今の HEAD の変更の無い木で通した記録も撮っておく。\n" +
		ruleRecordUsage
	ReadyUsage = "usage: andon issue submit <id>\n" +
		"HEAD・report.json・PR の head・レビューが揃えば kanban を review にする。\n" +
		"deliverable: candidates なら PR の代わりに candidates.json を確かめる。\n" +
		"レビューが要るかは gate と同じ条件で決める: review: on か、PR の差分がレベル B・C（review: off でも）。\n" +
		ruleRecordUsage
	RestackUsage = "usage: andon issue restack <id>\n" +
		"積んだ課題の前の課題が done になったら、自分の commit だけを既定の branch の先へ載せ替える（担当が doing の課題に打つ）。\n" +
		"移す先を restack_onto に控え、git rebase --onto <移す先> <stacked_base>、PR の向き先の付け替え、push、draft を外す、\n" +
		"stacked_on・stacked_base・restack_onto を消す、の順。積んでいない・前の課題がまだ done でない課題は何も変えずに 0。\n" +
		"衝突したら rebase の途中で止まり 1。解いて git rebase --continue のあと打ち直すと、rebase を打ち直さずに続きから進む。\n"
	AskUsage = "usage: andon issue ask <id> <question.json|->\n" +
		"       andon issue ask --new (--now | --later \"<理由>\" [--until <YYYY-MM-DD>]) [--parent <id>] [--after <id>,…] <question.json|->\n" +
		"問いの JSON を検査し、人向けの text を描いて kanban に問い、library/questions/<n>.json に置く。\n" +
		"--new はオーナーの課題を足し（タイトルは問いの文に「（オーナーの判断待ち）」、依頼書は問いの写し）、\n" +
		"who: person を書いて問いを置き、<id>#<n> を出す。--after を付けると課題は queued で作られ、その課題にも問いを置く。\n" +
		"--now（呼ぶ）か --later（置いておく。理由を later に、--until の日を later_until に書く）のどちらか 1 つを必ず付ける。\n" +
		"どちらも無い・両方ある・--until だけ・日付の形が違う・--later を Chief of Staff でない端末で打った、のどれでも何も足さない。\n" +
		"JSON の形が違うか kind が scope なら何も足さない。同じタイトルの片付いていない課題が問いを持たずにあれば、\n" +
		"足し直さずにその課題へ続きを置く（途中で落ちた回の打ち直し）。queued の課題に問いを置けるのはオーナーの課題（who: person）だけ。\n"
	CandidatesUsage = "usage: andon issue candidates <id> <candidates.json|->\n" +
		"候補の一覧を検査して library/candidates.json に書く（repo があれば commit は command が HEAD を書く）。\n"
	ChecksUsage = "usage: andon issue checks <id> [--timeout <分>]\n" +
		"report.json の pr の PR の checks が全部終わるまで待ち、結果を 1 行と終了コードで返す（読むだけ）。\n" +
		"PR の head が worktree の HEAD に追いつくまで待ち、その commit の checks を gate と同じに数える（andon/gate の印は数えない）。\n" +
		"PR の head が HEAD に追いついてから 90 秒は「通った」と「checks が無い」を言わない（push の直後は checks が出揃わない）。落ちたはすぐ返す。\n" +
		"--timeout は待つ上限の分（既定 60）。担当は hc run --bg（--no-notify を付けない）で裏に回し、hc が終わりを知らせたら読む。\n"
	RecordUsage = "usage: andon issue record <id> [--expect pass|fail] -- <command> [<arg>…]\n" +
		"worktree で command を走らせ、記録を library/runs/<n>.json・<n>.log に書く。\n" +
		"期待は既定で pass（終了コード 0）。fail は誤りを戻すと落ちることを示す記録。\n" +
		"期待と違っても記録は書いて終了コード 1。起動できなければ書かない。\n"
	FinishUsage = "usage: andon issue finish <id>\n" +
		"端末と worktree を片付け、origin に入った branch を消して done にする（MERGED を確かめてから打つ）。\n" +
		"受け取られていない問いがあれば何も消さずに止まる。\n" +
		"links に write_back: true の出所の issue があれば、結果を1コメント書く。\n"
	SettleUsage = "usage: andon issue settle <id>\n" +
		"review・doing の課題の PR をオーナーがマージしていたら、gate の問いを閉じて片付ける。\n" +
		"PR ごとに1分に1回 gh pr view。積む通知を JSON で出す。2回打っても同じ。\n"
	MergeUsage = "usage: andon issue merge <id>\n" +
		"review の課題に gate を回し、approve ＋ merge: auto ＋ 委譲の範囲内ならマージして片付ける。\n" +
		"review に入った行ごとに1回。fix は担当へ、needs_human は問い。積む通知を JSON で出す。\n"
	ImpactUsage = "usage: andon issue impact <id>\n" +
		"マージした PR と、同じ repo の動いている課題の重なり・衝突を JSON で出す（読むだけ）。\n"
	StartUsage = "usage: andon issue start <id> [--dry-run [--json]]\n" +
		"担当を起動する: worktree と branch を切り、hc run で起動し、kanban start で結ぶ（Chief of Staff が打つ）。\n" +
		"--dry-run は確かめだけ通し、hc を呼ばず何も作らずに、渡すもの（最初のメッセージ・依頼書・ラベル・端末の名前・\n" +
		"worktree・branch・プロファイル・確かめの結果）を出す。\n"
	ResumeUsage = "usage: andon issue resume <id> [--fresh] [--dry-run [--json]]\n" +
		"止まった担当・Chief Engineer を続きから起動する（doing で端末が無い・終わった・素のシェル）。\n" +
		"worktree が無ければ戻し、<profile>-resume の template でセッションの続きから起動する。\n" +
		"記録が無い・最初のメッセージが届かなければ kanban を変えずに終了コード 1。\n"
	SessionUsage = "usage: andon issue session\n" +
		"自分の端末（HC_TERMINAL_ID）のラベル session を出す（template の command・resume の行が読む）。\n"
	StopCheckUsage = "usage: andon issue stop-check [<id>] < フックの入力の JSON\n" +
		"担当・レビュアーの Stop フック: doing で報告も問いも無ければ止める（contract.md §9）。\n" +
		"id を省くと端末のラベル issue= から引く。担当でなければ何も出さない。\n"
	EditCheckUsage = "usage: andon issue edit-check [<id>] < フックの入力の JSON\n" +
		"担当・レビュアーの PreToolUse フック（Edit・Write・MultiEdit・NotebookEdit・Bash）: 裏で起動したサブエージェントの\n" +
		"結果が届く前に課題の worktree へ書こうとしたら断る（Bash は command の字面で書き込みを探す。contract.md §9）。\n" +
		"id を省くと端末のラベル issue= から引く。担当でなければ何も出さない。\n"
)

// ruleRecordUsage は review-request と submit の usage に足す、決定の記録の確かめの行（checkRuleRecord）。
const ruleRecordUsage = "決定の記録の置き場（" + ledger.DecisionsDir + "/）を持つ repo で、分かれ目からの差分が「決まり｜守らせるもの」の表に行を足すか変え、\n" +
	"置き場に記録のファイルを足していなければ断る。書き換えただけで決定でない行（誤字・言い換え）は、報告の ## Report の「決定の記録: 無し。<理由>」の行で通す。\n"

var errUsage = errors.New("使い方の誤り")

// noDecisionRe は、報告の「## Report」の節で、表の行を書き換えたが決定でない（誤字・言い換えだけ）と言う行（「決定の記録: 無し。<理由>」）。
// 字下げ・箇条の印・太字の印・全角のコロンの揺れは rebuttalRe と同じに受ける。「無し」のあとに区切りと理由の字が無い行（「決定の記録: 無し」だけ）と、
// 雛形の「<理由>」のままの行は読まない（checkRuleRecord）。
var noDecisionRe = regexp.MustCompile(`^ {0,3}(?:[-*+][ \t]+)?(?:\*\*)?決定の記録[ \t]*(?:\*\*)?[:：](?:\*\*)?[ \t]*無し(?:\*\*)?[ \t]*[。．.、,（(:：][ \t]*[^ \t)）]`)

// peekMarkdown は review-request の stdin を先に読み、続きの reviewRequest に渡す読み口と、確かめに使う報告の Markdown を返す。
// stdin が端末か空なら、前の報告（report.md の本文。レビュー依頼の行を除く）を確かめに使い、読み口は元のまま返す。
func (c *ctx) peekMarkdown(stdin io.Reader) (io.Reader, string, error) {
	if f, ok := stdin.(*os.File); ok && spawn.IsTerminal(f) {
		md := c.prevMarkdown()
		return stdin, md, nil
	}
	b, err := io.ReadAll(stdin)
	if err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(string(b)) != "" {
		return bytes.NewReader(b), string(b), nil
	}
	md := c.prevMarkdown()
	return bytes.NewReader(b), md, nil
}

// prevMarkdown は前の報告（report.md の本文。レビュー依頼の行を除く）。無い・空・読めない・「## Report」の見出しが無ければ空
// （確かめは「決定の記録: 無し」の行が無いと読み、厳しい向きに倒れる）。
func (c *ctx) prevMarkdown() string {
	md, err := c.reviewMarkdown(strings.NewReader(""))
	if err != nil {
		return ""
	}
	return md
}

// checkRuleRecord は、決定の記録の置き場を持つ repo で、分かれ目から HEAD までの差分が「決まり｜守らせるもの」の表
// （AGENTS.md と場面の文書）に行を足すか変えたのに、置き場に記録のファイルを足していなければ断る。作法の行を足す PR が記録を足さずに出され、
// レビューで返るか、記録の無いままマージされたため。review: off の課題にも、gate がレビューを求めない差分にも掛ける。
// 書き換えただけの行（表の行の数が増えていない）は、報告 md の「## Report」に noDecisionRe の行があれば通す。足した行は通さない。
// repo の無い課題・調べる課題・worktree の無い課題は見ない。git が読めなければ断る（読めない差分を記録が要らないと取り違えない）。
func (c *ctx) checkRuleRecord(md string) error {
	dir := c.issue.Path("worktree")
	if !c.hasRepo() || dir == "" || ledger.SettingsOf(c.issue).Deliverable == "candidates" {
		return nil
	}
	head, err := c.head()
	if err != nil {
		return err
	}
	_, stacked, _ := ledger.Stacked(c.l.Log(), c.issue, c.l.ChiefOfStaff())
	rc, has, err := ledger.RuleRecord(dir, stacked, head)
	if err != nil {
		return fail("決定の記録を足したかを確かめられない: %v", err)
	}
	if !has || rc.Recorded || rc.Added+rc.Changed == 0 {
		return nil
	}
	files := strings.Join(rc.Files, "・")
	if rc.Added > 0 {
		return fail("差分が「決まり｜守らせるもの」の表に行を %d 行足した（%s）のに、決定の記録の置き場（%s/）に記録のファイルを足していない。記録を 1 ファイル足して commit してから打ち直す（書き方は repo の文書）", rc.Added, files, ledger.DecisionsDir)
	}
	if slices.ContainsFunc(reportLines(md), func(ln string) bool { return noDecisionRe.MatchString(ln) && !strings.Contains(ln, "<理由>") }) {
		return nil
	}
	if strings.TrimSpace(md) == "" {
		files += "。前の報告が無いか読めない"
	}
	return fail("差分が「決まり｜守らせるもの」の表の行を %d 行書き換えた（%s）のに、決定の記録の置き場（%s/）に記録のファイルを足していない。記録を 1 ファイル足して commit してから打ち直す（書き方は repo の文書）。誤字や言い換えだけで決定を変えていないなら、報告の ## Report に「決定の記録: 無し。<理由>」の行を書いてから打ち直す", rc.Changed, files, ledger.DecisionsDir)
}

func leaf(sub, usage string, args []string, stderr io.Writer, body func(id string, rest []string) error) int {
	if len(args) < 1 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	id, rest := ledger.CanonID(args[0]), args[1:]
	if !idRe.MatchString(id) {
		fmt.Fprintf(stderr, "andon issue %s: id が不正: %q\n", sub, id)
		return exitUsage
	}
	err := body(id, rest)
	if errors.Is(err, errUsage) {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	if ec := (exitCode{}); errors.As(err, &ec) {
		if ec.msg != "" {
			fmt.Fprintf(stderr, "andon issue %s: %s\n", sub, ec.msg)
		}
		return ec.code
	}
	if err != nil {
		fmt.Fprintf(stderr, "andon issue %s: %v\n", sub, err)
		if errors.As(err, new(notSent)) {
			return exitFirstMessageNotSent
		}
		if errors.As(err, new(notMerged)) {
			return exitNotMerged
		}
		return exitFail
	}
	return 0
}

// guard は定義（process/states/issue.yaml）に無い移り方を、何かを書く前に断る（ADR-0017 決めたこと 15）。
// start は自分の確かめの順の中で見る（start.go。--dry-run の確かめの一覧に載せる）。
func guard(sub string, f func(*ctx) error) func(*ctx) error {
	return func(c *ctx) error {
		if err := allowed(sub, c.id, c.issue.Str("status")); err != nil {
			return err
		}
		return f(c)
	}
}

func Show(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("show", ShowUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) > 0 {
			return errUsage
		}
		return withIssue(id, func(c *ctx) error { return c.show(stdout) })
	})
}

func Report(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return leaf("report", ReportUsage, args, stderr, func(id string, rest []string) error {
		var pr, data string
		for len(rest) > 0 {
			if len(rest) < 2 || (rest[0] != "--pr" && rest[0] != "--data") {
				return errUsage
			}
			if rest[0] == "--pr" {
				pr = rest[1]
			} else {
				data = rest[1]
			}
			rest = rest[2:]
		}
		return withIssue(id, guard("report", func(c *ctx) error { return c.report(stdin, stdout, stderr, pr, data) }))
	})
}

func ReviewRequest(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return leaf("review-request", ReviewRequestUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) > 0 {
			return errUsage
		}
		return withIssue(id, guard("review-request", func(c *ctx) error {
			in, md, err := c.peekMarkdown(stdin)
			if err != nil {
				return err
			}
			if err := c.checkRuleRecord(md); err != nil {
				return err
			}
			return c.reviewRequest(in, stdout, stderr)
		}))
	})
}

func Ready(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("submit", ReadyUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) > 0 {
			return errUsage
		}
		return withIssue(id, guard("submit", func(c *ctx) error {
			md := c.prevMarkdown()
			if err := c.checkRuleRecord(md); err != nil {
				return err
			}
			return c.ready(stdout)
		}))
	})
}

func Restack(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("restack", RestackUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) > 0 {
			return errUsage
		}
		return withIssue(id, func(c *ctx) error { return c.restack(stdout) })
	})
}

func Ask(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "--new" {
		return askNew(args[1:], stdin, stdout, stderr)
	}
	return leaf("ask", AskUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) != 1 {
			return errUsage
		}
		return withIssue(id, guard("ask", func(c *ctx) error {
			if err := c.askQueued(); err != nil {
				return err
			}
			b, err := readInput(stdin, rest[0])
			if err != nil {
				return err
			}
			if err := askFromGate(b, os.Getenv("HC_TERMINAL_ID")); err != nil {
				return err
			}
			return c.ask(bytes.NewReader(b), stdout, "-")
		}))
	})
}

func askNew(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var parent string
	var after []string
	var now, later, until bool
	var mark ledger.Mark
	for len(args) > 1 && strings.HasPrefix(args[0], "--") {
		switch args[0] {
		case "--parent", "--after", "--later", "--until":
			// 値を取る旗の値が旗の形なら、値を書き忘れた打ち方として断る（--later --now - を、理由「--now」の印として通さない）
			if strings.HasPrefix(args[1], "--") {
				return askNewRefuse(stderr, fmt.Sprintf("%s の値が無い（%s が続いた）", args[0], args[1]))
			}
		}
		switch args[0] {
		case "--parent":
			parent = ledger.CanonID(args[1])
		case "--after":
			for _, a := range strings.Split(args[1], ",") {
				after = append(after, ledger.CanonID(strings.TrimSpace(a)))
			}
		case "--now":
			if now {
				return askNewRefuse(stderr, "--now が 2 つある")
			}
			now = true
			args = args[1:]
			continue
		case "--later":
			if later {
				return askNewRefuse(stderr, "--later が 2 つある")
			}
			later, mark.Later = true, args[1]
		case "--until":
			if until {
				return askNewRefuse(stderr, "--until が 2 つある")
			}
			until, mark.Until = true, args[1]
		default:
			fmt.Fprint(stderr, AskUsage)
			return exitUsage
		}
		args = args[2:]
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "--") {
		fmt.Fprint(stderr, AskUsage)
		return exitUsage
	}
	switch {
	case until && !later:
		return askNewRefuse(stderr, "--until は --later と一緒のときだけ付ける")
	case now == later:
		return askNewRefuse(stderr, "呼ぶか置いておくかを言い切る: --now か --later \"<理由>\" のどちらか 1 つを付ける")
	case later && (strings.TrimSpace(mark.Later) == "" || strings.ContainsAny(mark.Later, "\r\n")):
		return askNewRefuse(stderr, "--later の理由は空でない 1 行にする")
	}
	if until {
		if _, err := time.Parse("2006-01-02", mark.Until); err != nil {
			return askNewRefuse(stderr, fmt.Sprintf("--until の日付は YYYY-MM-DD にする: %q", mark.Until))
		}
	}
	ids := slices.Clone(after)
	if parent != "" {
		ids = append(ids, parent)
	}
	for _, id := range ids {
		if !idRe.MatchString(id) {
			fmt.Fprintf(stderr, "andon issue ask: id が不正: %q\n", id)
			return exitUsage
		}
	}
	err := func() error {
		b, err := readInput(stdin, args[0])
		if err != nil {
			return err
		}
		q, err := contract.ParseQuestion(b)
		if err != nil {
			return fail("問いの JSON の形が違う: %v", err)
		}
		l, err := ledger.Open()
		if err != nil {
			return err
		}
		// 印を信じるのは Chief of Staff の端末が書いたときだけ。ほかの端末の印は黙って書かず、何も足さずに断る（ADR-0062 決めたこと 10）。
		if later {
			if cos, me := l.ChiefOfStaff(), os.Getenv("HC_TERMINAL_ID"); cos == "" || me != cos {
				return fail("--later で印を書くのは Chief of Staff の端末だけ（config.yaml の chief_of_staff: %q・HC_TERMINAL_ID: %q）。呼ぶなら --now", cos, me)
			}
		}
		_, out, err := l.NewOwnerQuestion(q, parent, after, mark)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, out)
		return nil
	}()
	if err != nil {
		fmt.Fprintf(stderr, "andon issue ask: %v\n", err)
		return exitFail
	}
	return 0
}

func askNewRefuse(stderr io.Writer, why string) int {
	fmt.Fprintf(stderr, "andon issue ask --new: %s\n", why)
	return exitUsage
}

func Candidates(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return leaf("candidates", CandidatesUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) != 1 {
			return errUsage
		}
		return withIssue(id, guard("candidates", func(c *ctx) error { return c.candidates(stdin, stdout, rest[0]) }))
	})
}

func Checks(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("checks", ChecksUsage, args, stderr, func(id string, rest []string) error {
		limit, err := parseChecksArgs(rest)
		if err != nil {
			return err
		}
		err = withIssue(id, func(c *ctx) error { return c.checks(stdout, limit) })
		if ec := (exitCode{}); err != nil && !errors.As(err, &ec) {
			return exitCode{exitChecksUnread, err.Error()} // 課題が読めないなども 1（落ちた）と取り違えない
		}
		return err
	})
}

func Record(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("record", RecordUsage, args, stderr, func(id string, rest []string) error {
		expect := "pass"
		if len(rest) >= 2 && rest[0] == "--expect" {
			expect, rest = rest[1], rest[2:]
		}
		if (expect != "pass" && expect != "fail") || len(rest) < 2 || rest[0] != "--" {
			return errUsage
		}
		argv := rest[1:]
		if slices.Contains(argv, "") {
			return errUsage
		}
		return withIssue(id, guard("record", func(c *ctx) error { return c.record(stdout, expect, argv) }))
	})
}

func Finish(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("finish", FinishUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) > 0 {
			return errUsage
		}
		return withLockedIssue(id, guard("finish", func(c *ctx) error {
			if err := c.finish(stdout); err != nil {
				return err
			}
			c.writeBack(stdout) // done になってから。書けなくても finish は戻さない（ADR-0011 決めたこと 15）
			return nil
		}))
	})
}

func Settle(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("settle", SettleUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) > 0 {
			return errUsage
		}
		return withLockedIssue(id, func(c *ctx) error { return c.settle(stdout, stderr, time.Now()) })
	})
}

func Merge(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("merge", MergeUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) > 0 {
			return errUsage
		}
		return withLockedIssue(id, func(c *ctx) error { return c.merge(stdout, stderr, time.Now()) })
	})
}

func Impact(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("impact", ImpactUsage, args, stderr, func(id string, rest []string) error {
		if len(rest) > 0 {
			return errUsage
		}
		return withIssue(id, func(c *ctx) error { return c.impact(stdout) })
	})
}

func Start(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("start", StartUsage, args, stderr, func(id string, rest []string) error {
		var dry, asJSON bool
		for _, a := range rest {
			switch {
			case a == "--dry-run" && !dry:
				dry = true
			case a == "--json" && !asJSON:
				asJSON = true
			default:
				return errUsage
			}
		}
		if asJSON && !dry {
			return errUsage
		}
		with := withLockedIssue
		if dry {
			with = withIssue
		}
		return with(id, func(c *ctx) error { return c.start(stdout, stderr, dry, asJSON) })
	})
}

func Resume(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return leaf("resume", ResumeUsage, args, stderr, func(id string, rest []string) error {
		var dry, asJSON, fresh bool
		for _, a := range rest {
			switch {
			case a == "--dry-run" && !dry:
				dry = true
			case a == "--json" && !asJSON:
				asJSON = true
			case a == "--fresh" && !fresh:
				fresh = true
			default:
				return errUsage
			}
		}
		if asJSON && !dry {
			return errUsage
		}
		with := withLockedIssue
		if dry {
			with = withIssue
		}
		return with(id, func(c *ctx) error { return c.resume(stdout, stderr, dry, asJSON, fresh) })
	})
}

func Session(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprint(stderr, SessionUsage)
		return exitUsage
	}
	return session(stdout, stderr)
}

func StopCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return stopCheck(args, stdin, stdout, stderr)
}

func EditCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return editCheck(args, stdin, stdout, stderr)
}

// askFromGate は、andon issue ask の口で from: gate の問いを出せるのを dispatcher の端末だけにする。gate の問いは
// andon issue submit が数えず（ADR-0083 決めたこと 7）、settle が作業中の課題で閉じる（決めたこと 4）ので、担当が名乗れると
// 自分の問いを越えて review に入れる。gate が出す問い（andon issue merge の askGate）はこの口を通らない。読めない JSON は ask が断る。
func askFromGate(b []byte, me string) error {
	var q struct {
		From string `json:"from"`
	}
	if json.Unmarshal(b, &q) != nil || q.From != "gate" || "terminal:"+me == ledger.DispatcherBy {
		return nil
	}
	return fail("from: gate の問いを出せるのは dispatcher の端末だけ（HC_TERMINAL_ID: %q）。担当は from に自分の役を書く", me)
}
