// Package issue は担当が打つ andon issue …（docs/contract.md §4・§5）。機械向けの約束（report.json・問いの JSON）を
// 書いて検査し、kanban の CLI（report・review・ask）を打つ。担当は JSON を手で書かず、一致の確認も command がする。
//
// 定義（process/states/issue.yaml）に無い移り方（今の status で打てないサブコマンド）は断る（transition.go）。
// 合わなければ終了コード 1 と理由1行。使い方の誤りは 2。start で最初のメッセージが届かなければ 3。impact で PR がまだ MERGED でなければ 4。
package issue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/flock"
	"andon/internal/gate"
	"andon/internal/ledger"
	"andon/internal/prartifact"
	"andon/internal/spawn"
	"andon/internal/tray"
)

const (
	exitFail  = 1
	exitUsage = 2
)

var idRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

type failure struct{ msg string }

func (f failure) Error() string { return f.msg }

func fail(format string, a ...any) error { return failure{fmt.Sprintf(format, a...)} }

type ctx struct {
	l     *ledger.Ledger
	id    string
	issue ledger.Issue
	// reviewers はプロジェクトのレビュアーの並び（reviewerList が 1 回だけ読む）。reviewersWhy は読めなかった理由（無ければ空）
	reviewers    []string
	reviewersWhy string
}

// reviewerList はプロジェクトのレビュアーの並び（delegate.Reviewers。ADR-0070 決めたこと 6）。project.json を読めなければ既定の並びで、
// 理由を reviewersWhy に控える（打った command が tellReviewers で 1 行出す）。
func (c *ctx) reviewerList() []string {
	if c.reviewers == nil {
		rs, err := delegate.Reviewers(delegate.Workspace(), c.l.Slug)
		c.reviewers = rs
		if err != nil {
			c.reviewersWhy = err.Error()
		}
	}
	return c.reviewers
}

// settings は課題の予約キー。reviewer が無い課題（review が off で差分がレベル B・C）だけ、プロジェクトの並びを読んで規則の値にする
// （ADR-0070 決めたこと 7。dispatcher も同じ並びで起動する）。読めなかった理由は、値を使う所で tellReviewers が出す。
func (c *ctx) settings() ledger.Settings {
	if ledger.IsReviewerProfile(c.issue.Str("reviewer")) {
		return ledger.SettingsOf(c.issue)
	}
	return ledger.SettingsFor(c.issue, c.reviewerList())
}

// tellReviewers は、並びを読めなかった理由があれば stderr に 1 行出す（1 回だけ）。
func (c *ctx) tellReviewers(stderr io.Writer) {
	if c.reviewersWhy != "" {
		fmt.Fprintf(stderr, "andon issue: %s\n", c.reviewersWhy)
		c.reviewersWhy = ""
	}
}

func withIssue(id string, f func(*ctx) error) error {
	l, err := ledger.Open()
	if err != nil {
		return err
	}
	t, err := l.Show(id)
	if err != nil {
		return err
	}
	return f(&ctx{l: l, id: id, issue: t})
}

func (c *ctx) reportPath() string { return filepath.Join(c.l.Library(c.id), "report.json") }

func (c *ctx) candidatesPath() string { return filepath.Join(c.l.Library(c.id), "candidates.json") }

func (c *ctx) hasRepo() bool { return c.issue.Str("repo") != "" }

func readInput(stdin io.Reader, src string) ([]byte, error) {
	if src == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(src)
}

func (c *ctx) head() (string, error) {
	dir := c.issue.Path("worktree")
	args := []string{"rev-parse", "HEAD"}
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	out, err := exec.Command("git", args...).Output()
	sha := strings.TrimSpace(string(out))
	if err != nil || !contract.IsSHA(sha) {
		return "", fail("HEAD が読めない（worktree: %s）", dir)
	}
	return sha, nil
}

// onDefaultBranch は commit が origin の既定の branch（refs/remotes/origin/HEAD）に既に入っているか。入っていれば、課題の
// branch には PR にする自分の commit が無い（PR を出さない課題: 検証・マージ後のレビュー）。worktree・commit・origin/HEAD が
// 無いなど確かめられないときは false（PR を出す課題として扱う）。
func (c *ctx) onDefaultBranch(commit string) bool {
	dir := c.issue.Path("worktree")
	if dir == "" || !contract.IsSHA(commit) {
		return false
	}
	_, err := git(dir, "merge-base", "--is-ancestor", commit, "refs/remotes/origin/HEAD")
	return err == nil
}

func prHead(pr string) (string, error) {
	var errb bytes.Buffer
	c := exec.Command("gh", "pr", "view", pr, "--json", "headRefOid", "-q", ".headRefOid")
	c.Stderr = &errb
	out, err := c.Output()
	sha := strings.TrimSpace(string(out))
	if err != nil || !contract.IsSHA(sha) {
		return "", fail("PR の head が読めない: %s %s", pr, strings.TrimSpace(errb.String()))
	}
	return sha, nil
}

// prBranch は PR の head の branch の名前。
func prBranch(pr string) (string, error) {
	var errb bytes.Buffer
	c := exec.Command("gh", "pr", "view", pr, "--json", "headRefName", "-q", ".headRefName")
	c.Stderr = &errb
	out, err := c.Output()
	name := strings.TrimSpace(string(out))
	if err != nil || name == "" {
		return "", fail("PR の branch が読めない: %s %s", pr, strings.TrimSpace(errb.String()))
	}
	return name, nil
}

// prHeadTries と prHeadWait は、PR の head が HEAD に追いつくのを待つ回数と間隔（検査は短くする）。
// push の直後は GitHub の PR の head が古いまま十数秒残ることがある。上限は (回数-1)×間隔 の 27 秒。
var (
	prHeadTries = 10
	prHeadWait  = 3 * time.Second
)

func (c *ctx) waitPRHead(pr, head string) (string, error) {
	for i := 1; ; i++ {
		ph, err := prHead(pr)
		if err != nil || ph == head || i >= prHeadTries || !c.maybePushed(head) {
			return ph, err
		}
		time.Sleep(prHeadWait)
	}
}

func (c *ctx) maybePushed(head string) bool {
	args := []string{"rev-parse", "--verify", "-q", "@{u}"}
	if dir := c.issue.Path("worktree"); dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	out, err := exec.Command("git", args...).Output()
	return err != nil || strings.TrimSpace(string(out)) == head
}

func (c *ctx) previous() (*contract.Report, error) {
	r, err := contract.ReadReport(c.reportPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fail("library/report.json の形が違う: %v", err)
	}
	return r, nil
}

func (c *ctx) show(stdout io.Writer) error {
	// reviewer の無い課題は並びから規則の値を出す。並びを読めない理由は出さない（show の出力を stderr ごと JSON として読む呼び手がある。
	// 理由は値を使う create・start・review-request が出す）
	out := map[string]any{"id": c.id, "status": c.issue.Str("status"), "settings": c.settings(), "report": nil}
	prev, err := c.previous()
	if err != nil {
		return err
	}
	if prev != nil {
		out["report"] = prev
	}
	if head, err := c.head(); err == nil {
		rows := c.l.Log()
		tasks, err := c.l.List()
		if err != nil {
			return err
		}
		var waived []contract.Waived
		if prev != nil {
			waived = prev.Waived
		}
		s := ledger.SettingsOf(c.issue)
		out["head"] = head
		out["review"] = c.l.CheckReview(rows, tasks, c.issue, head, s.MustFix, waived, nil)
	}
	_, err = stdout.Write(contract.Marshal(out))
	return err
}

func readMarkdown(stdin io.Reader) (string, error) {
	b, err := io.ReadAll(stdin)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(b)) == "" {
		return "", fail("人が読む報告（Markdown）を stdin で渡す")
	}
	if err := checkReportHeading(string(b)); err != nil {
		return "", err
	}
	return string(b), nil
}

// reportHeadingRe は人が読む報告の見出し「## Report」の行（worker skill §7 の書式。どの役の書式も持つ）。
var reportHeadingRe = regexp.MustCompile(`^##[ \t]+Report[ \t]*$`)

// fenceRe はコードフェンスの行（行頭の空白 3 つまでと、``` か ~~~ を 3 つ以上）。
var fenceRe = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")

// rebuttalRe は反論の段の行（worker skill §7 の書式「反論: <サブエージェントで／自分で>。疑い N 件 …」）。
// 行頭の 3 字までの字下げ・箇条の印・太字の印、全角のコロン、疑いと件数のあいだの語（「は」「の major 以上は」など。同じ文の中の 20 字まで）の揺れは受ける。
// 件数を数字で書いていない行（雛形の「疑い N 件」のまま・「反論: 済み」）は、反論の段を通した行と読まない。
// 4 字以上の字下げかタブで始まる行は Markdown のコードブロックで、画面に反論の行として出ないので読まない。
var rebuttalRe = regexp.MustCompile(`^ {0,3}(?:[-*+][ \t]+)?(?:\*\*)?反論[ \t]*(?:\*\*)?[:：](?:\*\*)?.*疑い[^。]{0,20}?[0-9０-９]+[ \t]*件`)

// sectionRe は報告の節を閉じる見出しの行（「#」を 1〜2 個と空白か行の終わり）。「###」からは「## Report」の中の小見出しで、節を閉じない。
var sectionRe = regexp.MustCompile(`^ {0,3}#{1,2}([ \t]|$)`)

// reportLines は、報告の「## Report」の節（次の「#」か「##」の見出しまで。「###」からの小見出しの下を含む）の行を返す。
// コードフェンスの中の行は返さない（checkReportHeading と同じ読み方。閉じないフェンスは終わりまで続く）。
// HTML の注釈（<!-- から --> まで。行をまたいでよい）の中も画面に出ないので除く。フェンスの中の <!-- は字のままで、注釈を始めない
func reportLines(md string) []string {
	var out []string
	fence, in, comment := "", false, false
	for _, line := range strings.Split(md, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if fence == "" {
			line, comment = stripComments(line, comment)
		}
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence = m[1]
			case m[1][0] == fence[0] && len(m[1]) >= len(fence) && strings.TrimSpace(line[strings.Index(line, m[1])+len(m[1]):]) == "":
				fence = ""
			}
			continue
		}
		switch {
		case fence != "":
		case reportHeadingRe.MatchString(line):
			in = true
		case sectionRe.MatchString(line):
			in = false
		case in:
			out = append(out, line)
		}
	}
	return out
}

// hasRebuttal は、報告の「## Report」の節に反論の段の行があるかを見る（読み方は reportLines）。
func hasRebuttal(md string) bool {
	return slices.ContainsFunc(reportLines(md), rebuttalRe.MatchString)
}

// variantRe は、前の回の指摘を直したあとの変種の行（worker skill §7 の書式「変種: <前の回のレビューの課題> の指摘のうち直した N 件。
// 当てた変種 V 件 …」）。字下げ・箇条の印・太字の印・全角のコロンの揺れは rebuttalRe と同じに受ける。直した指摘の数と当てた変種の数を
// 数字で書いていない行（雛形の「直した N 件」のまま）は読まない。4 字以上の字下げかタブで始まる行はコードブロックで読まない。
var variantRe = regexp.MustCompile(`^ {0,3}(?:[-*+][ \t]+)?(?:\*\*)?変種[ \t]*(?:\*\*)?[:：](?:\*\*)?.*?直した[^。0-9０-９]{0,20}?([0-9０-９]+)[ \t]*件.*?変種[^。0-9０-９]{0,20}?([0-9０-９]+)[ \t]*件`)

// fullCount は半角か全角の数字の並びを、int に収まる数として読む。収まらなければ false（桁あふれで小さい数に読まない）。
// 変種の行の直した数と変種の数はこれで読む: 前の回の指摘の数（findings.json の配列）に上限は無いので、上限をかけない。
func fullCount(s string) (int, bool) {
	ascii := strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return r - ('０' - '0')
		}
		return r
	}, s)
	n, err := strconv.Atoi(ascii)
	return n, err == nil && n >= 0
}

// variantLine は、報告の「## Report」の節に、前の回のレビューの課題 review を名指す変種の行があるかを見る。
// 返すのは、名指す行があるか・当てた変種が直した指摘の数に届く行があるか・届かない行の直した数と変種の数と、件数が int に
// 収まらない行の件数の字（無ければ空）。件数は fullCount で読む: int の範囲を超える数を桁あふれで小さい数に読むと、
// 「直した 18446744073709551617 件。当てた変種 1 件」が直した 1 件と読まれて通るため。収まらない行は届くと数えない。
// 前の回より古い回の行（stdin なしで引き継いだ前の報告に残る行）は、別のレビューの課題を名指すので数えない。
// runs は、届く行が指す記録の番号の字（「記録 5・6」の 5 と 6。並びの順で、重なりも数の読めない字もそのまま）。
func variantLine(md, review string) (found, enough bool, fixed, variants int, big string, runs []string) {
	id := regexp.MustCompile(regexp.QuoteMeta(review) + `([^0-9]|$)`)
	for _, line := range reportLines(md) {
		m := variantRe.FindStringSubmatch(line)
		if m == nil || !id.MatchString(line) {
			continue
		}
		found = true
		f, okF := fullCount(m[1])
		v, okV := fullCount(m[2])
		if !okF || !okV {
			if big == "" {
				big = m[1]
				if okF {
					big = m[2]
				}
			}
			continue
		}
		fixed, variants = f, v
		if variants >= fixed {
			for _, m := range variantRunRe.FindAllStringSubmatch(line, -1) {
				if m[2] == "" {
					runs = append(runs, runNumRe.FindAllString(m[1], -1)...)
				}
			}
			return true, true, fixed, variants, "", runs
		}
	}
	return found, false, fixed, variants, big, nil
}

// variantRunRe は、変種の行が指す記録（「記録 5・6・7」「記録 5、記録 6」）。番号は半角か全角の数字で、・、, で並べてよい。
// 数のあとに「件」が続く字（「起動記録 0 件」）は記録の数で、番号でないので読まない（2 つ目の組が空でない）。
var variantRunRe = regexp.MustCompile(`記録[ \t]*([0-9０-９]+(?:[ \t]*[・、,，][ \t]*[0-9０-９]+)*)([ \t]*件)?`)

var runNumRe = regexp.MustCompile(`[0-9０-９]+`)

// passedAt は、課題の runs/ の記録のうち、commit head の commit していない変更の無い木で、pass を期待して 0 で終わったものの
// command の集まり（鍵は引数を NUL でつないだもの）。読めない記録は数えない。
func (c *ctx) passedAt(head string) map[string]bool {
	out := map[string]bool{}
	dir := filepath.Join(c.l.Library(c.id), "runs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		r, err := contract.ReadRun(filepath.Join(dir, e.Name()))
		if err != nil || r.Expect != "pass" || r.ExitCode != 0 || r.Commit != head || r.Dirty == nil || *r.Dirty {
			continue
		}
		if _, err := os.Stat(filepath.Join(c.l.Library(c.id), r.Output)); err != nil {
			continue
		}
		out[strings.Join(r.Command, "\x00")] = true
	}
	return out
}

// buildFailedRe は、go test がビルドかセットアップに失敗して落ちたときの行（「FAIL	<package> [build failed]」）。
var buildFailedRe = regexp.MustCompile(`(?m)^FAIL\t\S+ \[(?:build|setup) failed\]`)

// variantRuns は、変種の行が指す記録のうち、変種が前の回のレビューの見た木で同じ誤りになったことを示すものを数える。
// 数えるのは、fail を期待して 1〜125 で終わり、前の回のレビューが見た commit（findings.json の commit）で撮り、前の回のレビュアーの
// 課題ができたあと（created より後）に始め、出力が残り、ビルドの失敗で落ちていない記録だけ。同じ番号と、前の記録と同じ command の
// 記録は1度だけ数える（変種は別の入力なので command も違う）。さらに、同じ command を今の HEAD（head）の commit していない
// 変更の無い木で通した記録（pass を期待して 0 で終わったもの）が runs/ に無ければ数えない。直しで結果が変わった command だけが、
// 指摘と同じ誤りの変種の証拠になる（false のように何でも落ちる command と、直しと関係なく落ちる検査は、今の HEAD でも通らない）。
// 数えない記録は理由を problems に返す。
// 直した担当が直しの形に寄せて選んだ変種は、前の回の木では誤りにならない（直す前から通る）か、直したあとの木でしか撮れないので数えない。
// 前の回のレビュアーの課題の created が読めなければ、時刻を確かめられないので1件も数えない（読めないものを制約なしと取り違えない）。
func (c *ctx) variantRuns(runs []string, last *lastReview, head string) (good int, problems []string) {
	since, err := time.Parse(time.RFC3339, last.created)
	if err != nil {
		return 0, []string{fmt.Sprintf("%s の created（「%s」）が読めないので、記録がそのあとに撮られたかを確かめられない", last.id, last.created)}
	}
	passed := c.passedAt(head)
	seen := map[int]bool{}
	commands := map[string]int{}
	for _, s := range runs {
		n, ok := fullCount(s)
		if !ok || n < 1 {
			problems = append(problems, fmt.Sprintf("記録 %s は番号として読めない", s))
			continue
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		r, err := contract.ReadRun(filepath.Join(c.l.Library(c.id), "runs", strconv.Itoa(n)+".json"))
		switch {
		case errors.Is(err, os.ErrNotExist):
			problems = append(problems, fmt.Sprintf("記録 %d が無い", n))
			continue
		case err != nil:
			problems = append(problems, fmt.Sprintf("記録 %d が読めない（%v）", n, err))
			continue
		case r.ID != n:
			problems = append(problems, fmt.Sprintf("記録 %d が読めない（id が %d）", n, r.ID))
			continue
		case r.Expect != "fail":
			problems = append(problems, fmt.Sprintf("記録 %d は fail を期待していない（%s）", n, r.Expect))
			continue
		case r.ExitCode == 0:
			problems = append(problems, fmt.Sprintf("記録 %d は落ちていない（終了コード %d）", n, r.ExitCode))
			continue
		case !r.Met():
			problems = append(problems, fmt.Sprintf("記録 %d は検査が動いていない終了コード %d で終わった（落ちたと数えない）", n, r.ExitCode))
			continue
		case r.Commit != last.findings.Commit:
			problems = append(problems, fmt.Sprintf("記録 %d は commit %.12s で撮った（%s が見た commit %.12s でない）", n, r.Commit, last.id, last.findings.Commit))
			continue
		}
		if at, err := time.Parse(time.RFC3339, r.StartedAt); err != nil || at.Before(since) {
			problems = append(problems, fmt.Sprintf("記録 %d は %s を頼む前に撮った（started_at %s）", n, last.id, r.StartedAt))
			continue
		}
		out, err := os.ReadFile(filepath.Join(c.l.Library(c.id), r.Output))
		if err != nil {
			problems = append(problems, fmt.Sprintf("記録 %d の出力 %s が無い", n, r.Output))
			continue
		}
		if buildFailedRe.Match(out) {
			problems = append(problems, fmt.Sprintf("記録 %d はビルドの失敗で落ちた（指摘と同じ誤りで落ちていない）", n))
			continue
		}
		key := strings.Join(r.Command, "\x00")
		if m, ok := commands[key]; ok {
			problems = append(problems, fmt.Sprintf("記録 %d は記録 %d と同じ command（変種ごとに別の入力の検査を撮る）", n, m))
			continue
		}
		commands[key] = n
		if !passed[key] {
			problems = append(problems, fmt.Sprintf("記録 %d と同じ command を今の HEAD %.12s の木（commit していない変更なし）で通した記録が無い（直しで通るようになった検査だけが変種の証拠になる）", n, head))
			continue
		}
		good++
	}
	return good, problems
}

// mustFixFindings は、レビューの指摘のうち、critical・major で、Must fix（must_fix）以上の重さのものの数。must_fix が読めなければ
// major 以上を数える。課題の前からあった問題（preexisting）と申告した指摘も数える: gate は足した行への申告を数えて fix を返すので、
// 申告だけで数えないと、gate が直せと言った major の変種を求めずに通す（直していなければ「直した 0 件」の行で足りる）
func mustFixFindings(f *contract.Findings, mustFix string) int {
	limit := ledger.SeverityRank("major")
	if r := ledger.SeverityRank(mustFix); r >= 0 && r < limit {
		limit = r
	}
	n := 0
	for _, x := range f.Findings {
		if r := ledger.SeverityRank(x.Severity); r >= 0 && r <= limit {
			n++
		}
	}
	return n
}

// stripComments は行から HTML の注釈の部分を除く。comment は前の行から注釈が続いているか。返すのは残りの行と、次の行へ注釈が続くか
func stripComments(line string, comment bool) (string, bool) {
	out := ""
	for {
		if comment {
			i := strings.Index(line, "-->")
			if i < 0 {
				return out, true
			}
			line, comment = line[i+3:], false
			continue
		}
		i := strings.Index(line, "<!--")
		if i < 0 {
			return out + line, false
		}
		out += line[:i]
		line, comment = line[i+4:], true
	}
}

// checkReportHeading は、見出し「## Report」の行を持たない Markdown を断る。前の報告を sed などで切り出して
// 書き直すと、本文が消えて PR の行だけが残ることがある。その報告で kanban の報告を置き換えると、人が読む本文が無くなる。
// コードフェンスの中の行は見出しでないので数えない（閉じないフェンスは終わりまで続く）
func checkReportHeading(md string) error {
	fence := ""
	for _, line := range strings.Split(md, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence = m[1]
			case m[1][0] == fence[0] && len(m[1]) >= len(fence) && strings.TrimSpace(line[strings.Index(line, m[1])+len(m[1]):]) == "":
				fence = ""
			}
			continue
		}
		if fence == "" && reportHeadingRe.MatchString(line) {
			return nil
		}
	}
	return fail("人が読む報告（Markdown）に見出し「## Report」の行が無い（コードフェンスの中は数えない）。本文が消えていないか確かめ、報告の全体を stdin で渡す（worker skill §7 の書式）")
}

func (c *ctx) write(r *contract.Report, md string, stdout, stderr io.Writer) error {
	if err := r.Check(); err != nil {
		return fail("report.json の形が違う: %v", err)
	}
	if err := os.MkdirAll(c.l.Library(c.id), 0o755); err != nil {
		return err
	}
	if err := contract.Write(c.reportPath(), contract.SchemaReport, r); err != nil {
		return err
	}
	out, err := c.l.Run(md, "report", c.id)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, out)
	fmt.Fprintf(stdout, "%s/library/report.json written\n", c.id)
	c.sendTray(md, stdout, stderr)
	return nil
}

// sendTray は人が読む報告を tray に送る（ADR-0064 決めたこと 12）。名前は課題ごとに1つで日付を付けず、出し直すと新しいバージョンになる。
// 届いた報告の URL は stdout に1行で出す（Cloudflare に届けばその URL、届かなければローカルの URL）。
// 送れなくても報告は成り立つ。理由は stderr に出し、files/ には写さない。
func (c *ctx) sendTray(md string, stdout, stderr io.Writer) {
	remote, err := tray.RemoteFor(delegate.Workspace(), c.l.Slug)
	if err != nil {
		fmt.Fprintf(stderr, "andon issue: Cloudflare の tray を選んだかを読めないので、ローカルの tray にだけ送る: %v\n", err)
		remote = nil
	}
	title := c.id
	if c.issue.Str("title") != "" {
		title += " " + c.issue.Str("title")
	}
	d := tray.Send(tray.Report{Project: c.l.Slug, Name: c.id, Title: title, Kind: tray.KindReport,
		ContentType: "text/markdown; charset=utf-8", Body: []byte(md)}, remote)
	if tray.Off() {
		return // 検査が切っている（知らせると、報告の出力を確かめる検査がずれる）
	}
	for _, w := range d.Warnings() {
		fmt.Fprintf(stderr, "andon issue: %s（報告は kanban に書いた）\n", w)
	}
	if u := d.URL(); u != "" {
		fmt.Fprintf(stdout, "tray に送った: %s\n", u)
	}
}

func (c *ctx) report(stdin io.Reader, stdout, stderr io.Writer, pr, data string) error {
	md, err := readMarkdown(stdin)
	if err != nil {
		return err
	}
	head := ""
	if c.hasRepo() {
		if head, err = c.head(); err != nil {
			return err
		}
	}
	r := &contract.Report{}
	given := map[string]bool{}
	if data != "" {
		if err := contract.Decode([]byte(data), r); err != nil {
			return fail("--data が読めない: %v", err)
		}
		if r.Commit != "" || r.ReviewRequest != nil {
			return fail("--data に commit・review_request は書かない（command が書く）")
		}
		var keys map[string]json.RawMessage
		if err := json.Unmarshal([]byte(data), &keys); err != nil {
			return fail("--data が読めない: %v", err)
		}
		for k := range keys {
			given[k] = true
		}
	}
	r.Commit = head
	if pr != "" {
		r.PR = pr
	}
	if r.PR != "" {
		given["pr"] = true
	}
	unlock, err := c.lockReport()
	if err != nil {
		return err
	}
	defer unlock()
	prev, err := c.previous()
	afterReportRead()
	if err != nil {
		// 前の報告が読めなければ引き継げない。黙って消さないよう、引き継ぐはずのキーを全部渡すまで断る（ADR-0061 決めたこと 2）。
		// observation は観察の課題のほかに空の形が無いので求めない
		var missing []string
		for _, k := range carriedKeys() {
			if !given[k] && k != "observation" {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			return fail("%v。前の report.json を引き継げないので、--pr か --data に %s も渡す（無いものは配列なら []、risk は {\"one_way\": false}）", err, strings.Join(missing, "・"))
		}
		fmt.Fprintln(stdout, "前の report.json が読めないので、何も引き継がずに書く")
	}
	if prev != nil {
		if carried := carryReport(r, prev, given); len(carried) > 0 {
			fmt.Fprintf(stdout, "前の report.json から引き継いだキー: %s（渡したキーは置き換える。配列は [] で取り下げる）\n", strings.Join(carried, "・"))
		}
		r.ReviewRequest = reviewRequestStillAtHead(prev, head)
	}
	if err := c.samePRRepo(r.PR); err != nil {
		return err
	}
	// pr は、PR の branch が課題の branch（issue.yaml の branch）と同じときだけ受ける。ほかの課題の PR を書くと、
	// gate がその PR に印とコメントを書き、settle がマージ済みと読んで片付け、結果と手直しの記録に混ざる。
	// 新しく書く pr が違えば断る。引き継ぐ pr（この直しより前に書かれたもの）が違えば、断ると担当に外す手が無いので、引き継がずに外す。
	// 引き継ぐ pr の branch が読めなければ、報告を書けなくしないよう引き継ぐ。branch の無い課題は照らせないので確かめない
	if branch := c.issue.Str("branch"); r.PR != "" && branch != "" {
		inherited := prev != nil && pr == "" && r.PR == prev.PR
		got, err := prBranch(r.PR)
		switch {
		case err != nil && inherited:
		case err != nil:
			return err
		case got != branch && inherited:
			fmt.Fprintf(stdout, "前の report.json の pr（%s）は PR の branch（%s）が課題の branch（%s）と違う。この課題の PR でないので引き継がない\n", r.PR, got, branch)
			r.PR = ""
		case got != branch:
			return fail("PR の branch（%s）が課題の branch（%s）と違う。この課題の PR でないので pr に書かない（PR を出さない課題なら --pr を付けない）: %s", got, branch, r.PR)
		}
	}
	if err := c.write(r, md, stdout, stderr); err != nil {
		return err
	}
	c.tellLocalNeed(r, head, stdout, stderr)
	c.tellRebuttal(r, head, stdout, stderr)
	c.tellArtifacts(r, head, stdout, stderr)
	return nil
}

// tellArtifacts は、報告を書いたあとに PR の Artifacts のことを 1 行ずつ知らせる（ADR-0085 決めたこと 8・10）。断らない。
// 1 つ目は、report.json のうち外へ出る文（acceptance[] の evidence と text・waived[] の reason）にセルの中の語があること
// （「検証」と「レビュー」ではその所を省いて出す）。2 つ目は、PR がまだ無い間に、手元の差分（commit 済みの HEAD まで。tests を
// 除く）が size_review_lines 以上で、変更の案内をまだ渡していないこと。gate の回らない課題では出さない。
// 見込めなくても報告は書けているので、理由を stderr に 1 行出す。
func (c *ctx) tellArtifacts(r *contract.Report, head string, stdout, stderr io.Writer) {
	if !c.hasRepo() || !prartifact.Gated(c.issue) {
		return
	}
	if s, err := prartifact.ScrubberFor(c.l, c.issue); err != nil {
		fmt.Fprintf(stderr, "andon issue: 外へ出る文にセルの中の語があるかを見られない: %v\n", err)
	} else {
		var where []string
		look := func(name, text string) {
			if s.Leaks(text) {
				where = append(where, name)
			}
		}
		for i, a := range r.Acceptance {
			look(fmt.Sprintf("acceptance[%d].evidence", i), a.Evidence)
			if a.Text != nil {
				look(fmt.Sprintf("acceptance[%d].text", i), *a.Text)
			}
		}
		for i, w := range r.Waived {
			look(fmt.Sprintf("waived[%d].reason", i), w.Reason)
		}
		if len(where) > 0 {
			fmt.Fprintf(stdout, "report.json の %s にセルの中の語（秘密の形・セルのパス・課題番号・セルの名前）がある。PR の Artifacts ではその所を省くか、省けない形（全角など）ならその Artifact を出さない（外の人が読む文に直す）\n", strings.Join(where, "・"))
		}
	}
	if r.PR != "" || head == "" || c.onDefaultBranch(head) {
		return
	}
	has, err := prartifact.HasGuide(c.l.Library(c.id))
	if err != nil {
		fmt.Fprintf(stderr, "andon issue: 変更の案内を渡したかを読めない: %v\n", err)
		return
	}
	if has {
		return
	}
	lines, limit, err := gate.LocalLines(c.l, c.l.Log(), c.issue, head)
	if err != nil {
		fmt.Fprintf(stderr, "andon issue: 手元の差分の行数を数えられない（変更の案内の見込みを出さない）: %v\n", err)
		return
	}
	if lines >= limit {
		fmt.Fprintf(stdout, "手元の差分（commit 済みの HEAD まで。tests を除く）は %d 行で %d 行以上なので、変更の案内を書く見込み。PR の Artifacts に出すよう andon issue attach %s --guide <file.md> で渡す\n", lines, limit, c.id)
	}
}

// rebuttalNeeded は、1回目のレビューの前に反論の段が要る理由を返す（要らなければ空）。手元の差分（commit 済みの head まで。積んだ
// 課題は分かれ目から。test_paths を除く）を gate と同じ数え方で数え、条件表の size_review_lines（無ければ 500）以上なら要る。
// 線ちょうどは要る側に入る。条件表か差分が読めなければ、要らないと決められないので要る（ADR-0088 決めたこと 2・3）。
func (c *ctx) rebuttalNeeded(head string) string {
	lines, limit, err := gate.LocalLines(c.l, c.l.Log(), c.issue, head)
	switch {
	case err != nil:
		return "手元の差分の行数を数えられず、段が要らないと決められない（" + oneLine(err.Error()) + "）"
	case lines >= limit:
		return fmt.Sprintf("手元の差分（commit 済みの HEAD まで。tests/ の下を除く）は %d 行で、線の %d 行以上", lines, limit)
	}
	return ""
}

// tellRebuttal は、PR をまだ出していない課題の報告のあとに、手元の差分が線（size_review_lines）以上なら、review の値によらず、
// 1回目のレビューを頼む前に反論の段が要ることを1行出す（ADR-0088 決めたこと 4）。線に届かなければ出さない。PR を出したあとは
// review-request が断りで知らせるので出さない。PR を出さない課題（候補の一覧・自分の commit が既定の branch に入っている課題）と
// repo の無い課題と、gate の回らない課題（レビュアー・Chief Engineer）も出さない。数えられなくても報告は書けているので断らず、理由を stderr に1行出す。
func (c *ctx) tellRebuttal(r *contract.Report, head string, stdout, stderr io.Writer) {
	if r.PR != "" || head == "" || !c.hasRepo() || !prartifact.Gated(c.issue) || c.onDefaultBranch(head) {
		return
	}
	lines, limit, err := gate.LocalLines(c.l, c.l.Log(), c.issue, head)
	switch {
	case err != nil:
		fmt.Fprintf(stderr, "andon issue: 手元の差分の行数を数えられない（1回目のレビューの前に反論の段が要るとみなす。worker skill §4）: %v\n", err)
	case lines >= limit:
		fmt.Fprintf(stdout, "手元の差分（commit 済みの HEAD まで。tests/ の下を除く）は %d 行で %d 行以上なので、1回目のレビューを頼む前に反論の段（worker skill §4。手順は /opt/andon/skills/worker/rebuttal.md）を通し、## Report に「反論:」の行を書く\n", lines, limit)
	}
}

// tellLocalNeed は、review が off で PR をまだ出していない課題の報告のあとに、手元の差分（commit 済みの HEAD まで）で gate が
// レビューを求めるかの見込みを1行出す（worker skill §4）。review が off の課題で差分がレベル B・C になり、担当が PR を出してから
// review-request に断られて初めてレビューが要ると知ることが繰り返していた。反論の段が要るかは、この行でなく tellRebuttal が出す。
// PR を出したあとは review-request が PR の差分で決めるので出さない。PR を出さない課題（候補の一覧・自分の commit が既定の branch に
// 入っている課題）と repo の無い課題も出さない。
// 見込めなくても報告は書けているので断らず、理由を stderr に1行出す。
func (c *ctx) tellLocalNeed(r *contract.Report, head string, stdout, stderr io.Writer) {
	s := c.settings()
	if s.Review != "off" || r.PR != "" || head == "" || !c.hasRepo() || s.Deliverable == "candidates" || c.onDefaultBranch(head) {
		return
	}
	need, cl, err := gate.NeedsReviewLocal(c.l, c.l.Log(), c.issue, s.Review, r, head)
	switch {
	case err != nil:
		fmt.Fprintf(stderr, "andon issue: 手元の差分のレベルを見込めない（PR を出したら andon issue review-request で確かめる）: %v\n", err)
	case need:
		fmt.Fprintf(stdout, "review は off だが、手元の差分（commit 済みの HEAD まで）は%sなので、gate はレビューを求める見込み（PR を出したら andon issue review-request で頼む）\n", gate.TierLine(cl))
	default:
		fmt.Fprintf(stdout, "review は off で、手元の差分（commit 済みの HEAD まで）は%s。gate はレビューを求めない見込み（PR を出したら andon issue review-request で確かめる）\n", gate.TierLine(cl))
	}
}

// lockReport は、同じ課題の report と review-request が前の report.json を読んでから書くまでを1つずつにする lock を取る。
// 並べて打つと、後に書いた側が読んだ古い報告で、先に書いた側のキーを上書きするため。lock はプロセスが落ちれば外れる
func (c *ctx) lockReport() (func(), error) {
	unlock, err := flock.Lock(c.reportPath() + ".lock")
	if err != nil {
		return nil, fail("report.json の lock が取れない: %v", err)
	}
	return unlock, nil
}

// afterReportRead は検査の継ぎ目。report と review-request が前の report.json を読んだ直後に呼ぶ（検査が、読んでから書くまでの間に
// ほかの打ち込みを割り込ませる）
var afterReportRead = func() {}

// carriedKeys は andon issue report が前の report.json から引き継ぐキー（report.json のキーのうち、command が書く commit・review_request を除く全部）。
// キーを足したら、ここに並べなくても引き継ぐ（足したキーを引き継ぎ忘れて、打ち直しで消さないため）。
func carriedKeys() []string {
	var keys []string
	t := reflect.TypeFor[contract.Report]()
	for i := range t.NumField() {
		if k := reportKey(t.Field(i)); k != "commit" && k != "review_request" {
			keys = append(keys, k)
		}
	}
	return keys
}

func reportKey(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}

// carryReport は --data（と --pr）で渡していないキーを前の報告から r に写し、写したキーを返す。
// 渡したキーは丸ごと置き換え、空の配列を渡したキーは取り下げる（引き継がない）。前の報告に無いキーは写さない。
func carryReport(r, prev *contract.Report, given map[string]bool) []string {
	rv, pv := reflect.ValueOf(r).Elem(), reflect.ValueOf(prev).Elem()
	var carried []string
	for _, k := range carriedKeys() {
		if given[k] {
			continue
		}
		for i := range rv.NumField() {
			if reportKey(rv.Type().Field(i)) != k || pv.Field(i).IsZero() {
				continue
			}
			rv.Field(i).Set(pv.Field(i))
			carried = append(carried, k)
		}
	}
	return carried
}

func reviewRequestStillAtHead(prev *contract.Report, head string) *contract.ReviewRequest {
	q := prev.ReviewRequest
	if q == nil || head == "" || prev.Commit != head || q.Commit != head {
		return nil
	}
	return q
}

// samePRRepo は pr が課題の repo（issue.yaml の repo）の PR かを確かめる（ADR-0034 決めたこと 11）。
// --pr・--data の pr・前の報告からの引き継ぎのどれで来た pr も、report.json に書く前にここを通る。
// dispatcher と gate は issue.yaml の repo の PR だけを見るので、違う repo の PR を書くと課題が片付かない。
// 形の違う pr は Check が断るので、ここでは repo だけを見る。
func (c *ctx) samePRRepo(pr string) error {
	owner, name, _, ok := contract.ParsePR(pr)
	if pr == "" || !ok {
		return nil
	}
	repo := c.issue.Str("repo")
	if repo == "" {
		return fail("repo の無い課題に PR は書かない: %s", pr)
	}
	if got := "github.com/" + owner + "/" + name; got != repo {
		return fail("pr の repo（%s）が課題の repo（%s）と違う: %s", got, repo, pr)
	}
	return nil
}

func (c *ctx) reviewRequest(stdin io.Reader, stdout, stderr io.Writer) error {
	// 前の報告（report.md・report.json）を読んでから書くまで lock を持つ。間に report が書くと、読んだ古い報告で上書きするため
	unlock, err := c.lockReport()
	if err != nil {
		return err
	}
	defer unlock()
	md, err := c.reviewMarkdown(stdin)
	if err != nil {
		return err
	}
	s := c.settings()
	if s.Review == "" {
		return fail("issue.yaml の review が on/off でない（%q）。レビューは頼めない（Chief of Staff に書いてもらう）", c.issue.Str("review"))
	}
	if c.issue.Str("review_rounds") != "" && c.issue.Str("review_rounds") != s.ReviewRounds {
		return fail("issue.yaml の review_rounds が 1 以上の数でない: %q", c.issue.Str("review_rounds"))
	}
	prev, err := c.previous()
	afterReportRead()
	if err != nil {
		return err
	}
	if prev == nil || prev.PR == "" {
		return fail("report.json に pr が無い。先に andon issue report <id> --pr <url> する")
	}
	head, err := c.head()
	if err != nil {
		return err
	}
	ph, err := c.waitPRHead(prev.PR, head)
	if err != nil {
		return err
	}
	if ph != head {
		return fail("PR の head（%s）が HEAD（%s）と違う。push してから頼む", ph[:12], head[:12])
	}
	need, cl, err := gate.NeedsReview(c.l, c.l.Log(), c.issue, s.Review, prev, head)
	if err != nil {
		return fail("差分のレベルを決められない（レビューが要るか分からない）: %v", err)
	}
	if !need {
		return fail("issue.yaml の review が off で、差分は%s。gate はレビューを求めないので頼めない。andon issue submit へ進む", gate.TierLine(cl))
	}
	round, previous, last, broken, err := c.rounds(head)
	if err != nil {
		return err
	}
	// gate がレビューを求める課題の1回目は、手元の差分が線（size_review_lines）以上なら、反論の段（worker skill §4）を通してから頼む。
	// review が off でも差分がレベル B・C なら同じに求める。線に届かない変更は段を通さずに頼める（ADR-0088 決めたこと 2・3）。
	// 数えられなければ、段が要らないと決められないので求める
	if round == 1 && !hasRebuttal(md) {
		if why := c.rebuttalNeeded(head); why != "" {
			return fail("1回目のレビューは反論の段（worker skill §4）を通してから頼む。%s。報告の ## Report に「反論: …。疑い N 件 …」の行（件数は数字。コードフェンスの中は数えない）が無い。段を通して andon issue report で行を書いてから打ち直す", why)
		}
	}
	// 前の回のレビューに Must fix 以上の critical・major が返ったあとの頼み直しは、直した指摘ごとに同じ照合を通る変種を当ててから頼む
	// （worker skill §4 の 4）。指摘の入力だけを塞いで頼み直し、同じ照合の別の入力が次の回でまた major になる周回が重なっていた。
	// 前の回に critical・major が無い頼み直し（rebase のあと・直すものの無い回のあと）は求めない
	if last != nil && mustFixFindings(last.findings, s.MustFix) > 0 {
		switch found, enough, fixed, variants, big, runs := variantLine(md, last.id); {
		case !found:
			return fail("前の回のレビュー %s に critical・major が返った。頼み直す前に、直した指摘ごとに同じ照合を通る変種を当てる（worker skill §4 の 4）。報告の ## Report に「変種: %s の指摘のうち直した N 件。当てた変種 V 件 …」の行（件数は数字。コードフェンスの中は数えない）が無い。変種を当てて andon issue report で行を書いてから打ち直す", last.id, last.id)
		case !enough && big != "":
			return fail("報告の「変種:」の行の件数 %s は多すぎる（数として読めない）。直した指摘の数と当てた変種の数を数え直し、andon issue report で行を書き直してから打ち直す", big)
		case !enough:
			return fail("報告の「変種:」の行の当てた変種（%d 件）が、%s の指摘のうち直した数（%d 件）より少ない。直した指摘ごとに変種を1件以上当て（worker skill §4 の 4）、andon issue report で行を書き直してから打ち直す", variants, last.id, fixed)
		default:
			// 当てた変種は、前の回のレビューが見た木で同じ誤りになることを記録で示す。行の数だけを見ると、直した担当が直しの形に
			// 寄せて選んだ変種（直す前から通る入力・直しの検査そのもの）でも行が書けて通り、同じ照合の別の形が次の回でまた
			// critical・major になっていた
			if good, problems := c.variantRuns(runs, last, head); good < variants {
				why := "行が記録を指していない"
				switch {
				case len(problems) > 0:
					why = strings.Join(problems, "・")
				case len(runs) > 0:
					why = "数えた記録が当てた変種に足りない"
				}
				return fail("報告の「変種:」の行の当てた変種（%d 件）のうち、%s が見た commit %.12s の木で落ちた記録は %d 件（%s）。変種ごとに、直す前のその木で検査を andon issue record %s --expect fail -- <command> で撮って行に「記録 <番号>」で書き、同じ command を今の HEAD で andon issue record %s -- <command> で通してから打ち直す（worker skill §4 の 4）", variants, last.id, last.findings.Commit, good, why, c.id, c.id)
			}
		}
	}
	limit, _ := strconv.Atoi(s.ReviewRounds) //nolint:errcheck // s は SettingsFor が照らした値で、ReviewRounds は 1 以上の数の文字列
	c.tellReviewers(stderr)                  // 規則の値を書くときだけ（断る道では値を使わない）
	// 在るのに読めない findings.json は、頼むときだけ名指す（断る道では1行の理由だけを出す）
	if len(broken) > 0 {
		fmt.Fprintf(stderr, "レビュアーの課題の library/findings.json が読めない: %s。回の前回と前の回のレビューに数えずに頼む（結果を残さずに返ったレビュアーと同じに扱い、dispatcher がレビュアーを起動し直す）\n", strings.Join(broken, "・"))
	}
	rr := &contract.ReviewRequest{Round: round, Limit: limit, Commit: head, Previous: previous, Reviewer: s.Reviewer, Extra: round > limit}
	r := *prev
	r.Commit, r.ReviewRequest = head, rr
	line := fmt.Sprintf("%d 回目／上限 %d", round, limit)
	if rr.Extra {
		line += "（追加）"
	}
	line += fmt.Sprintf("。commit %s。PR %s。Reviewer %s", head, prev.PR, s.Reviewer)
	if s.Review == "off" {
		line += "。review は off だが、差分が" + gate.TierLine(cl) + "なので gate はレビューを求める"
	}
	if previous != nil {
		line += fmt.Sprintf("。前回 %s（差分だけ）", *previous)
	}
	if len(broken) > 0 {
		ids := make([]string, len(broken))
		for i, x := range broken {
			ids[i], _, _ = strings.Cut(x, "（")
		}
		line += "。findings.json が読めない " + strings.Join(ids, "・") + " は数えない"
	}
	return c.write(&r, reviewHeader+line+"\n\n"+md, stdout, stderr)
}

const reviewHeader = "## レビュー依頼\n"

func (c *ctx) reviewMarkdown(stdin io.Reader) (string, error) {
	in := ""
	if f, ok := stdin.(*os.File); !ok || !spawn.IsTerminal(f) {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return "", err
		}
		in = string(b)
	}
	if strings.TrimSpace(in) != "" {
		if err := checkReportHeading(in); err != nil {
			return "", err
		}
		return in, nil
	}
	b, err := os.ReadFile(filepath.Join(c.l.Dir, "issues", c.id, "report.md"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	md := string(b)
	for strings.HasPrefix(md, reviewHeader) {
		i := strings.Index(md, "\n\n")
		if i < 0 {
			md = ""
			break
		}
		md = md[i+2:]
	}
	if strings.TrimSpace(md) == "" {
		return "", fail("stdin が空で、前の報告（report.md）も空。人が読む報告（Markdown）を stdin で渡す")
	}
	if err := checkReportHeading(md); err != nil {
		return "", err
	}
	return md, nil
}

var briefCommitRe = regexp.MustCompile(`commit ([0-9a-f]{40})。`)

// countedReviewers は、gate がレビューに数えるレビュアーの課題かを答える関数を返す（ledger の CheckReview と同じ条件）:
// status が review か done で、作ったのが dispatcher か Chief of Staff の端末（log.jsonl の最初の add の by）で、
// profile が実装と別ブランドの *-review。
func (c *ctx) countedReviewers() func(t ledger.Issue) bool {
	cos := c.l.ChiefOfStaff()
	creator := map[string]string{}
	for _, r := range c.l.Log() {
		if _, ok := r.Change["add"]; ok {
			if _, seen := creator[r.ID]; !seen {
				creator[r.ID] = r.By
			}
		}
	}
	brand := ledger.Brand(c.issue.Str("profile"))
	return func(t ledger.Issue) bool {
		st, p, by := t.Str("status"), t.Str("profile"), creator[t.Str("id")]
		return (st == "review" || st == "done") && (by == ledger.DispatcherBy || cos != "" && by == "terminal:"+cos) &&
			strings.HasSuffix(p, "-review") && ledger.Brand(p) != brand
	}
}

// lastReview は前の回のレビュー（rounds が前回の commit を読んだレビュアーの課題と、その findings.json）。
type lastReview struct {
	id       string
	findings *contract.Findings
	created  string // レビュアーの課題の created（変種の記録がこれより後に撮られたかを見る）
}

// rounds は今度の回と前回の commit と前の回のレビューを数える: レビュアーの子課題（profile が *-review）の findings.json の
// commit のうち違うものの数と、kanban にあるレビュアーの課題（<id>-rN）の最大の N の、大きいほう ＋ 1。
// レビュアーの課題は結果が古い commit を見ていても（stale）kanban に残るので、頼み直すたびに回は 1 つ進む。
// HEAD のレビューがもうあれば頼まない。照合が読むレビューの PR の差分が HEAD と同じ（衝突の無い rebase）でも頼まない（引き継ぐ）。
// その課題のレビュアーの課題がまだ動いていれば（todo・doing）、見ている commit に関わらず頼み直さない（ADR-0032 決めたこと 8）:
//   - HEAD を見ている: 頼み直すと回だけが進み、dispatcher は起動した commit を二度起動しないので、知らせなしに捨てる（担当がレビューの回を1回失う）。
//   - 古い commit を見ている: 頼み直すとレビュアーが 2 人走り、レビュアーは 1 人ずつの決まりを破る（モデルもレビュアーが同時に
//     2 人いない形で書かれている）。決めたときの照合は最後に終わったレビュアーだけを読んだので、古い commit のレビュアーが後に
//     終わると取り消しのほかに進めなかった（model/ の規則 R7 と見本 BrokenReviewTwice）。今の照合は回の番号の順に読む
//     （ledger.RoundLess。docs/decisions/2026-12-16-reviewers-by-round.md）ので、その行き止まりには入らない。
//
// 在るのに読めない findings.json の課題は回の前回と前の回のレビューに数えず、「<id>（<理由>）」の並びで返す（頼むときに名指す）。
func (c *ctx) rounds(head string) (int, *string, *lastReview, []string, error) {
	tasks, err := c.l.List()
	if err != nil {
		return 0, nil, nil, nil, err
	}
	seen := map[string]bool{}
	taken := 0
	var last *string
	var lastRev *lastReview
	lastRound, lastAt, revRound, revAt := -1, "", -1, ""
	counted := c.countedReviewers()
	var broken []string
	for _, t := range tasks {
		if t.Str("parent") != c.id || !strings.HasSuffix(t.Str("profile"), "-review") {
			continue
		}
		// n は回の番号（<id>-rN の N）。番号の無い課題は 0
		n := 0
		if _, k, ok := ledger.SplitRound(t.Str("id")); ok {
			n = k
		}
		if n > taken {
			taken = n
		}
		if st := t.Str("status"); st == "todo" || st == "doing" {
			b, err := os.ReadFile(filepath.Join(c.l.Dir, "issues", t.Str("id"), "brief.md"))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				// 読めない依頼書を「この commit を見ていない」と読むと、同じ commit のレビューを 2 つ頼む
				return 0, nil, nil, nil, fail("レビュアーの課題 %s の依頼書を読めない（どの commit を見ているか確かめられない）: %v", t.Str("id"), err)
			}
			if ledger.BriefReviews(string(b), head) {
				return 0, nil, nil, nil, fail("commit %s のレビューはもう頼んである（%s が %s）。回は進めない。結果が届くのを待つ", head[:12], t.Str("id"), st)
			}
			seeing := "見ている commit は依頼書から読めない"
			if m := briefCommitRe.FindSubmatch(b); m != nil {
				seeing = "commit " + string(m[1])[:12] + " を見ている"
			}
			return 0, nil, nil, nil, fail("レビュアー %s がまだ動いている（%s。%s）。動いている間は別の commit でも頼み直さない（レビュアーは 1 人ずつ）。結果が届いてから頼み直す", t.Str("id"), st, seeing)
		}
		fp := filepath.Join(c.l.Library(t.Str("id")), "findings.json")
		f, err := contract.ReadFindings(fp)
		if err != nil {
			// 読めない findings.json は回の前回と前の回のレビューに数えない。dispatcher も結果を残さずに返ったと数え、担当の頼み直しで
			// レビュアーを起動し直す（dispatcher の returnedEmpty）ので、頼み直しは断らない。在るのに読めない（形が違う・壊れている・
			// 読む権限が無い）findings.json は、黙って飛ばさず課題を名指す（前回の commit と前の回のレビューが一つ前の回になるため）。
			// 無い findings.json（置き場を誤った・書き忘れた）は今までどおり名指さない
			if _, lerr := os.Lstat(fp); !errors.Is(err, os.ErrNotExist) || !errors.Is(lerr, os.ErrNotExist) {
				broken = append(broken, fmt.Sprintf("%s（%v）", t.Str("id"), err))
			}
			continue
		}
		if f.Commit == head {
			return 0, nil, nil, nil, fail("commit %s のレビューはもうある（%s）。andon issue submit へ進む", head[:12], t.Str("id"))
		}
		seen[f.Commit] = true
		// 前回の commit と前の回のレビューは、回の番号で選び、番号が同じ（番号の無い課題どうし）なら updated で選ぶ。
		// updated は古いレビュアーの課題に kanban set を打っても進むので、updated だけで選ぶと前回が古い回にずれる
		at := t.Str("updated")
		if n > lastRound || (n == lastRound && at >= lastAt) {
			commit := f.Commit
			last, lastRound, lastAt = &commit, n, at
		}
		// 前の回のレビューは、gate がレビューに数えるレビュアーの課題（counted）から選ぶ。数えない子課題（担当が自分で足した・
		// 実装と同じブランド）の minor を前の回に選ぶと、gate が数える前の回の major の変種を求めずに通す
		if !counted(t) {
			continue
		}
		if n > revRound || (n == revRound && at >= revAt) {
			revRound, revAt = n, at
			lastRev = &lastReview{id: t.Str("id"), findings: f, created: t.Str("created")}
		}
	}
	// rebase で head が変わっても、照合が読むレビューと PR の差分（足した行と消した行）が同じなら、そのレビューを head に
	// 引き継ぐ（ledger.CheckReview）。頼むとレビュアーが同じ差分をもう一度見るので頼まない（decisions/2026-11-21-review-carry-ignores-context-lines.md）
	if rv := c.l.CheckReview(c.l.Log(), tasks, c.issue, head, "", nil, nil); rv.State == "current" {
		return 0, nil, nil, nil, fail("HEAD（%s）の PR の差分は、レビュー %s が見た commit %.12s と同じ（足した行と消した行が空白も含めて同じ）。そのレビューを引き継ぐので頼まない。andon issue report で書き直して andon issue submit へ進む", head[:12], rv.Issue, rv.Commit)
	}
	return max(len(seen), taken) + 1, last, lastRev, broken, nil
}

func (c *ctx) ready(stdout io.Writer) error {
	// 積んだままの課題の前の課題が done なら、載せ替えが先（ADR-0067 決めたこと 12）。前の課題がまだなら今のまま
	if on, _, ok := ledger.Stacked(c.l.Log(), c.issue, c.l.ChiefOfStaff()); ok {
		if p, err := c.l.Show(on); err == nil && p.Str("status") == "done" {
			return fail("前の課題 %s が done になった。先に andon issue restack %s で既定の branch の先へ載せ替えてから打ち直す", on, c.id)
		}
	}
	stale, cur, err := c.staleGateQuestions()
	if err != nil {
		return err
	}
	held, err := c.unreceived([]string{c.id}, stale)
	if err != nil {
		return err
	}
	if len(held) > 0 {
		return fail("受け取られていない問いがあるので review にしない: %s。答えを受けて問いを received にしてから打ち直す", strings.Join(held, "・"))
	}
	r, err := contract.ReadReport(c.reportPath())
	if errors.Is(err, os.ErrNotExist) {
		return fail("library/report.json が無い。andon issue report で書く")
	}
	if err != nil {
		return fail("library/report.json の形が違う: %v", err)
	}
	// 課題が受け入れ条件の番号を持てば、その番号の行が報告に無いと断る（ADR-0035 決めたこと 3）。番号を持たない課題は今のまま
	if err := checkAcceptanceRows(c.issue, r.Acceptance); err != nil {
		return err
	}
	// 受け入れ条件の行が記録を指すときだけ、その記録を確かめる（ADR-0035 決めたこと 2・11）。
	// 記録の commit が HEAD より古いのは断らない（gate が記録に出す）
	if problems, _ := contract.CheckRuns(c.l.Library(c.id), r.Acceptance, ""); len(problems) > 0 {
		return fail("受け入れ条件の行が指す記録が証拠にならないので review にしない: %s。andon issue record で撮り直し、andon issue report で書き直してから打ち直す", strings.Join(problems, "・"))
	}
	if ledger.SettingsOf(c.issue).Deliverable == "candidates" {
		// 照合（Chief of Staff が書いたか）は見ない: Chief of Staff が起き直したあと書き直す前でも PR を求めない。
		// review に入った調べる課題は gate を回さず Chief of Staff に届く（ADR-0006 決めたこと 17）
		return c.readyCandidates(r, stdout)
	}
	if r.PR == "" {
		// 報告の課題（deliverable: report を書いた時点の Chief of Staff が書いた課題）は PR が無くてよく、kanban review で返す。
		// ready は PR の無い課題を review にしない（ADR-0066 決めたこと 8）。照合の外れた report は PR の課題として PR を求め、外れた理由を添える
		form, why := c.l.Deliverable(c.issue)
		if form == "report" {
			return fail("deliverable: report の課題で PR が無いときは kanban review %s で返す", c.id)
		}
		if why != "" {
			return fail("report.json に pr が無い（andon issue report <id> --pr <url>）。%s", why)
		}
		return fail("report.json に pr が無い（andon issue report <id> --pr <url>）")
	}
	head, err := c.head()
	if err != nil {
		return err
	}
	if r.Commit != head {
		return fail("report.json の commit（%.12s）が HEAD（%s）と違う。andon issue report で書き直す", r.Commit, head[:12])
	}
	ph, err := c.waitPRHead(r.PR, head)
	if err != nil {
		return err
	}
	if ph != head {
		return fail("PR の head（%s）が HEAD（%s）と違う。push する", ph[:12], head[:12])
	}
	s := ledger.SettingsOf(c.issue)
	if s.Review == "" {
		return fail("issue.yaml の review が on/off でない（%q）。Chief of Staff に書いてもらう", c.issue.Str("review"))
	}
	need, cl, err := gate.NeedsReview(c.l, c.l.Log(), c.issue, s.Review, r, head)
	if err != nil {
		return fail("差分のレベルを決められない（gate がレビューを求めるか分からない）: %v", err)
	}
	if need {
		tasks, err := c.l.List()
		if err != nil {
			return err
		}
		rv := c.l.CheckReview(c.l.Log(), tasks, c.issue, head, s.MustFix, r.Waived, nil)
		switch {
		case rv.State == "current":
		case s.Review == "on":
			return fail("レビューが %s: %s", rv.State, rv.Reason)
		default:
			return fail("レビューが %s: %s。review は off だが、差分が%sなので gate はレビューを求める。andon issue review-request で頼む", rv.State, rv.Reason, gate.TierLine(cl))
		}
	}
	review := []string{"review", c.id}
	if len(stale) > 0 {
		review = append(review, "--past", strings.Join(slices.Sorted(maps.Keys(stale)), ","))
	}
	out, err := c.l.Run("", review...)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, out)
	for _, q := range slices.Sorted(maps.Keys(stale)) {
		switch h := stale[q]; {
		case h == "":
			fmt.Fprintf(stdout, "%s は gate が判定できずに出した問い（どの head の問いか読めない）なので数えない（gate が今の head で回ったときに閉じる）\n", q)
		case cur[q]:
			fmt.Fprintf(stdout, "%s は gate が今の head（%.12s）について出した問いだが、gate の問いは数えない（作業中に戻った課題の問いは dispatcher が閉じ、残っていれば gate がこの review の行で決めたときに閉じる）\n", q, h)
		default:
			fmt.Fprintf(stdout, "%s は gate が前の head（%.12s）について出した問いなので数えない（gate が今の head で回ったときに閉じる）\n", q, h)
		}
	}
	return nil
}

func checkAcceptanceRows(t ledger.Issue, rows []contract.Acceptance) error {
	ids, ok := ledger.AcceptanceOf(t)
	if !ok {
		return fail("issue.yaml の acceptance の形が違う（%v）。受け入れ条件の番号をコンマで並べる（4,13）。Chief of Staff に書き直してもらう", t["acceptance"])
	}
	var missing []string
	for _, id := range ids {
		if !slices.ContainsFunc(rows, func(a contract.Acceptance) bool { return ledger.AcceptanceKey(a.ID) == ledger.AcceptanceKey(id) }) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return fail("課題が名指す受け入れ条件の行が report.json の acceptance に無いので review にしない: %s。行を足して andon issue report で書き直してから打ち直す", strings.Join(missing, "・"))
	}
	return nil
}

func (c *ctx) gateQuestionHeads() (map[string]string, error) {
	gateQs, _, err := c.openQuestions()
	if err != nil {
		return nil, err
	}
	heads := map[string]string{}
	for _, q := range gateQs {
		// どの head の問いか読めない問い（gate が判定できずに出した問い）は空の head で入れる
		heads[fmt.Sprintf("%s#%d", c.id, q.N)] = c.questionHead(q.N)
	}
	return heads, nil
}

func (c *ctx) questionHead(n int) string {
	b, err := os.ReadFile(filepath.Join(c.l.Library(c.id), "questions", strconv.Itoa(n)+".json"))
	var v struct {
		Facts []string `json:"facts"`
	}
	if err != nil || json.Unmarshal(b, &v) != nil {
		return ""
	}
	return gate.QuestionHead(v.Facts)
}

// staleGateQuestions は、andon issue submit が数えない問い: 受け取られていない gate の問い（from: gate）の全部を、問いの名前から
// その問いが指す head（どの head の問いか読めなければ空）への map で返す。gate の問いは head に依らず数えない（ADR-0083 決めたこと 7）。
// gate の判定と問いは課題が今いる review の行のもので、doing に戻った課題の問いは dispatcher が閉じる（決めたこと 3・4）。閉じる前に
// review へ戻っても、gate がその行で決めたときに前の行の問いを閉じる（決めたこと 8。merge の closeStaleGateQuestions）。
// cur は、今の head について出た問い（今の head の記録が取り込みの形で前の判定を引き継いでいれば、その元の head の問いも。ADR-0068
// 決めたこと 8）で、出力の文を分けるためだけに使う。担当や Chief of Staff が出した問いは今までどおり数える（unreceived）
func (c *ctx) staleGateQuestions() (map[string]string, map[string]bool, error) {
	heads, err := c.gateQuestionHeads()
	if err != nil || len(heads) == 0 {
		return nil, nil, err
	}
	head, err := c.head()
	if err != nil {
		return nil, nil, err
	}
	carried := carriedFrom(c.l.Library(c.id), head)
	cur := map[string]bool{}
	for q, h := range heads {
		cur[q] = h != "" && (h == head || (carried != "" && h == carried))
	}
	return heads, cur, nil
}

// readyCandidates は調べる課題（deliverable: candidates。ADR-0006 決めたこと 7）の ready: PR とレビューの代わりに、
// candidates.json が在って形が合い、repo があれば report.json と candidates.json の commit が HEAD と同じことを確かめる。
func (c *ctx) readyCandidates(r *contract.Report, stdout io.Writer) error {
	cs, err := contract.ReadCandidates(c.candidatesPath())
	if errors.Is(err, os.ErrNotExist) {
		return fail("deliverable が candidates なのに library/candidates.json が無い。andon issue candidates で書く")
	}
	if err != nil {
		return fail("library/candidates.json の形が違う: %v", err)
	}
	if c.hasRepo() {
		head, err := c.head()
		if err != nil {
			return err
		}
		if r.Commit != head {
			return fail("report.json の commit（%.12s）が HEAD（%s）と違う。andon issue report で書き直す", r.Commit, head[:12])
		}
		if cs.Commit != head {
			return fail("candidates.json の commit（%.12s）が HEAD（%s）と違う。andon issue candidates で書き直す", cs.Commit, head[:12])
		}
	}
	out, err := c.l.Run("", "review", c.id)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, out)
	return nil
}

// candidates は候補の一覧（contract.md §12）を検査して library/candidates.json に置く。commit は command が書く
// （repo があれば HEAD、無ければ書かない）。kanban には書かない（報告と問いが候補を指す）。
func (c *ctx) candidates(stdin io.Reader, stdout io.Writer, src string) error {
	b, err := readInput(stdin, src)
	if err != nil {
		return err
	}
	if me, agent := os.Getenv("HC_TERMINAL_ID"), c.issue.Str("agent"); me == "" || me != agent {
		return fail("%s の担当（agent: %q）の端末でない（HC_TERMINAL_ID: %q）。候補の一覧は自分の課題にだけ書く", c.id, agent, me)
	}
	cs, err := contract.ParseCandidates(b)
	if err != nil {
		return fail("候補の一覧の JSON の形が違う: %v", err)
	}
	if cs.Commit != "" {
		return fail("候補の一覧に commit は書かない（command が書く）")
	}
	if c.hasRepo() {
		if cs.Commit, err = c.head(); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(c.l.Library(c.id), 0o755); err != nil {
		return err
	}
	if err := contract.Write(c.candidatesPath(), contract.SchemaCandidates, cs); err != nil {
		return err
	}
	in := 0
	for _, x := range cs.Candidates {
		if *x.InScope {
			in++
		}
	}
	fmt.Fprintf(stdout, "%s/library/candidates.json written（候補 %d 件、範囲の中 %d 件）\n", c.id, len(cs.Candidates), in)
	return nil
}

var askedRe = regexp.MustCompile(`#([1-9][0-9]*)$`)

func (c *ctx) ask(stdin io.Reader, stdout io.Writer, src string) error {
	b, err := readInput(stdin, src)
	if err != nil {
		return err
	}
	q, err := contract.ParseQuestion(b)
	if err != nil {
		return fail("問いの JSON の形が違う: %v", err)
	}
	out, err := c.put(q)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, out)
	return nil
}

func (c *ctx) put(q *contract.Question) (string, error) { return c.l.Ask(c.id, q) }

// askQueued は queued の課題に問いを置けるかを確かめる。置けるのはオーナーの課題（who: person）だけで、
// 担当の課題は前の課題を待つ間は問いを出さない（ADR-0057 決めたこと 7）。
func (c *ctx) askQueued() error {
	if c.issue.Str("status") == "queued" && c.issue.Str("who") != "person" {
		return fail("%s は queued（queued の課題に問いを置けるのはオーナーの課題〈who: person〉だけ。process/states/issue.yaml）", c.id)
	}
	return nil
}
