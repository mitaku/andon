package ledger

import (
	"andon/internal/spawn"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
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

// briefMarkRe は、行頭の字下げ（半角・全角の空白・NBSP・タブ）と Markdown の印（引用の「>」「＞」・箇条の「-」「*」「+」と
// チェックボックス・中黒の「・」・番号の「1.」「1)」）。印は重なっていてもよい。
var briefMarkRe = regexp.MustCompile(`^[ \t\x{3000}\x{00a0}]*(?:(?:[>＞・][ \t\x{3000}\x{00a0}]*|(?:[-*+](?:[ \t]+\[[ xX]\])?|[0-9]{1,9}[.)])(?:[ \t\x{3000}\x{00a0}]+|$)))*`)

// briefLineKey は、依頼書の行を同じ行か比べる形にする。行頭の字下げと印（briefMarkRe）と、行末の空白（全角の空白・NBSP・CR も）を落とす。
func briefLineKey(ln string) string {
	return strings.TrimRight(briefMarkRe.ReplaceAllString(ln, ""), " \t\r\u3000\u00a0")
}

// SameBriefLine は、依頼書の行 ln が line と同じ行か。Chief of Staff が行を箇条書きや字下げや引用で写しても同じ行と読む
// （briefLineKey で比べる）。WithBriefLine と、束の依頼書から写しの行を除く triage の道が同じ比べ方を使う。
func SameBriefLine(ln, line string) bool {
	return briefLineKey(ln) == briefLineKey(line)
}

// WithBriefLine は、依頼書の末尾に line を足す。同じ行（SameBriefLine。箇条書きや字下げで写した行も）が既にあれば
// 足さない（打ち直しや写しで2行にしない）。
func WithBriefLine(text, line string) string {
	for _, ln := range strings.Split(text, "\n") {
		if SameBriefLine(ln, line) {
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

// FetchDefaultBranchAt は FetchDefaultBranch を、確かめて開いた置き場 gd で打つ形（続けてほかの git も打つ呼び手が使う）。
func FetchDefaultBranchAt(gd *spawn.GitDir) string {
	return defaultBranchBy(func(args ...string) (string, error) { return gitAt(context.Background(), gd, args...) })
}

func fetchDefaultBranch(ctx context.Context, repoDir string) string {
	return defaultBranchBy(func(args ...string) (string, error) { return gitOut(ctx, repoDir, args...) })
}

func defaultBranchBy(git func(args ...string) (string, error)) string {
	sym, err := git("ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return ""
	}
	for _, ln := range strings.Split(sym, "\n") {
		if f := strings.Fields(ln); len(f) == 3 && f[0] == "ref:" && f[2] == "HEAD" && strings.HasPrefix(f[1], "refs/heads/") {
			def := strings.TrimPrefix(f[1], "refs/heads/")
			if _, err := git("fetch", "-q", "origin", "+refs/heads/"+def+":refs/remotes/origin/"+def); err != nil {
				return ""
			}
			return def
		}
	}
	return ""
}

// gitOut は checkout dir を確かめて開き（spawn.OpenGitDir）、git を 1 回打つ。clone でないフォルダや、それを指す symlink では、親の repo
// （セルの repo など）を照らさずに誤りを返す。
func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	gd, err := spawn.OpenGitDirContext(ctx, dir)
	if err != nil {
		return "", err
	}
	defer gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
	return gitAt(ctx, gd, args...)
}

// gitAt は開いた置き場で git を打つ。git は資格情報を端末で聞かない（GIT_TERMINAL_PROMPT=0）。期限のある ctx では git の子（remote helper）ごと止める。
// SSH 鍵はセルに無いので、github.com の SSH の URL は HTTPS で読む。origin に届く呼び出し（ls-remote と fetch）の片方だけを
// 書き換えると SSH の origin で残りが落ちるので、internal/triage の gitInCtx と同じに全部の呼び出しを書き換える。
func gitAt(ctx context.Context, gd *spawn.GitDir, args ...string) (string, error) {
	c := spawn.OriginCommand(func(a ...string) *exec.Cmd { return gd.CommandContext(ctx, a...) }, args...)
	c.Env = append(c.Env, "GIT_TERMINAL_PROMPT=0")
	if ctx.Done() != nil {
		killGroupOnCancel(c)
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

// ruleSepRe は表の見出しの下の区切りの行（GFM の区切りの行。両端の「|」は省いてよいが、列の間の「|」は要る）。
var ruleSepRe = regexp.MustCompile(`^ {0,3}\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)+\|?[ \t]*$`)

// ruleFenceRe はコードフェンスの行（行頭の空白 3 つまでと、``` か ~~~ を 3 つ以上）。フェンスの中の表は書き方の例で、作法の行でない。
var ruleFenceRe = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")

// ruleBlockRe は表を閉じる、別のかたまりの始まりの行（見出し・引用・箇条・字下げ 4 つからのコード）。
var ruleBlockRe = regexp.MustCompile(`^(?: {0,3}(?:#{1,6}(?:[ \t]|$)|>|[-*+][ \t])|    |\t)`)

var ruleSpaceRe = regexp.MustCompile(`[ \t]+`)

// ruleCells は表の行の列（両端の「|」を落とし、「\|」でない「|」で分け、列ごとに前後の空白を落として中の空白を 1 つに詰めたもの）。
func ruleCells(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.ReplaceAll(t, `\|`, "\x00")
	t = strings.TrimSuffix(strings.TrimPrefix(t, "|"), "|")
	cells := strings.Split(t, "|")
	for i, c := range cells {
		cells[i] = ruleSpaceRe.ReplaceAllString(strings.TrimSpace(strings.ReplaceAll(c, "\x00", `\|`)), " ")
	}
	return cells
}

// ruleHeader は「決まり｜守らせるもの」の表（AGENTS.md と場面の文書〈tests/README.md など〉が持つ、作法を1行1件で並べる表）の見出しの行か。
func ruleHeader(line string) bool {
	c := ruleCells(line)
	return strings.Contains(line, "|") && len(c) == 2 && c[0] == "決まり" && c[1] == "守らせるもの"
}

// RuleRows は、Markdown の文 md の「決まり｜守らせるもの」の表の行（見出しと区切りを除く）を、文の順に返す。行は ruleCells の列を
// 「 | 」でつないだ形にそろえる（列の中の空白の数だけの違いを、書き換えと数えない）。表は見出しの行の次が区切りの行のときだけ表と読み、
// 空の行か別のかたまりの始まり（見出し・引用・箇条・コードフェンス）で閉じる（GFM と同じに、先頭に「|」の無い行も表の行と読む）。
// コードフェンスの中は読まない。
func RuleRows(md string) []string {
	var rows []string
	lines := strings.Split(md, "\n")
	fence, in := "", false
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSuffix(lines[i], "\r")
		if m := ruleFenceRe.FindStringSubmatch(line); m != nil && (m[1][0] != '`' || !strings.Contains(m[2], "`")) {
			switch {
			case fence == "":
				fence = m[1]
			case m[1][0] == fence[0] && len(m[1]) >= len(fence) && strings.TrimSpace(m[2]) == "":
				fence = ""
			}
			in = false
			continue
		}
		if fence != "" {
			continue
		}
		switch {
		case in && strings.TrimSpace(line) != "" && !ruleBlockRe.MatchString(line):
			rows = append(rows, strings.Join(ruleCells(line), " | "))
		case ruleHeader(line) && i+1 < len(lines) && ruleSepRe.MatchString(strings.TrimSuffix(lines[i+1], "\r")):
			in = true
			i++
		default:
			in = false
		}
	}
	return rows
}

// RuleDiff は、変える前の表の行 before と変えたあとの行 after（RuleRows の形。ファイルをまたいで集めたもの）を比べる（純粋関数）。
// 前に同じ行の無い行のうち、消えた前の行と「決まり」か「守らせるもの」の列が同じ行（1 つの消えた行に 1 つだけ組む）を changed
// （前の行を書き換えた。決まりを変えたか、誤字や言い換えだけか）、組めない行を added（新しい決まり）と数える。
// 並べ替え・ほかの文書への移しと、消しただけの行は数えない。
func RuleDiff(before, after []string) (added, changed int) {
	left := map[string]int{}
	for _, r := range before {
		left[r]++
	}
	var touched []string
	for _, r := range after {
		if left[r] > 0 {
			left[r]--
			continue
		}
		touched = append(touched, r)
	}
	var gone [][]string
	for _, r := range before {
		if left[r] > 0 {
			left[r]--
			gone = append(gone, strings.Split(r, " | "))
		}
	}
	for _, r := range touched {
		c := strings.Split(r, " | ")
		paired := false
		for i, g := range gone {
			if len(g) > 0 && len(c) > 0 && (g[0] == c[0] || (len(g) > 1 && len(c) > 1 && g[1] == c[1])) {
				gone[i], paired = nil, true
				break
			}
		}
		if paired {
			changed++
		} else {
			added++
		}
	}
	return added, changed
}

// RuleChange は、分かれ目から head までの差分が「決まり｜守らせるもの」の表に足した・変えた行と、決定の記録を足したか。
type RuleChange struct {
	Files    []string // 表の行を足すか変えた Markdown のファイル（repo の根からのパス。差分の順）
	Added    int      // 足した行（RuleDiff の added）
	Changed  int      // 書き換えた行（RuleDiff の changed）
	Recorded bool     // 決定の記録の置き場（DecisionsDir）の直下に、空でない .md のファイルを足した（rename で入れたものは数えない）
}

// ruleBase は、origin に既定の branch を聞いて取り直し（古い追跡の木で引かない）、head との merge-base を返す。
func ruleBase(ctx context.Context, dir, head string) (string, error) {
	gd, err := spawn.OpenGitDirContext(ctx, dir)
	if err != nil {
		return "", err
	}
	_, err = gd.OriginURL()
	gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
	if err != nil {
		return "", err
	}
	def := fetchDefaultBranch(ctx, dir)
	if def == "" {
		return "", errors.New("origin の既定の branch を聞いて取り直せない（origin に届かないか、同じ clone の fetch と重なった。重なりなら打ち直すと通る）")
	}
	base, err := gitOut(ctx, dir, "merge-base", head+"^{commit}", "refs/remotes/origin/"+def)
	if err != nil {
		return "", fmt.Errorf("origin の既定の branch との分かれ目が引けない: %v", err)
	}
	return base, nil
}

// recordFileRe は決定の記録の置き場の直下の .md のファイルのパス。
var recordFileRe = regexp.MustCompile(`^` + regexp.QuoteMeta(DecisionsDir) + `/[^/]+\.md$`)

// treeHasDecisions は、rev の木が決定の記録の置き場をフォルダとして持つか。rev が無ければ false。
func treeHasDecisions(ctx context.Context, dir, rev string) (bool, error) {
	out, err := gitOut(ctx, dir, "ls-tree", rev, "--", DecisionsDir)
	if err != nil {
		return false, err
	}
	for _, ln := range strings.Split(out, "\n") {
		if meta, name, ok := strings.Cut(ln, "\t"); ok && name == DecisionsDir {
			if f := strings.Fields(meta); len(f) == 3 && f[1] == "tree" {
				return true, nil
			}
		}
	}
	return false, nil
}

// RuleRecord は、課題の worktree dir の head の木か分かれ目の木が決定の記録の置き場を持つ（has）なら、分かれ目から head までの差分を読み、「決まり｜守らせるもの」の表に足した・変えた行と、
// 置き場に記録を足したかを返す。どちらも置き場を持たなければ has は false（PR が置き場を消しても素通りさせない）。
// 分かれ目は、積んだ課題（stacked が空でない）は stacked、ほかは ruleBase。head の木が置き場を持たず分かれ目が引けなければ has は false。読むのは置き場（DecisionsDir）と docs/adr/ の外の .md のファイル（AGENTS.md と場面の文書）で、行はファイルを
// またいで比べる（文書の間で行を移しただけなら数えない）。origin に聞けない・取り直せない・git が読めなければ誤りを返す
// （黙って差分を空と読まない）。
func RuleRecord(dir, stacked, head string) (rc RuleChange, has bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), decisionsWait)
	defer cancel()
	if has, err = treeHasDecisions(ctx, dir, head+"^{commit}"); err != nil {
		return rc, false, err
	}
	base, berr := stacked, error(nil)
	if base == "" {
		base, berr = ruleBase(ctx, dir, head)
	}
	if !has {
		// head の木に置き場が無い: 分かれ目の木が持っていれば（PR が置き場を消した）確かめる。分かれ目が引けなければ持たないと読む
		// （置き場を持たない repo の課題を、origin に届かないことで止めない）
		if berr != nil {
			return rc, false, nil
		}
		if has, err = treeHasDecisions(ctx, dir, base+"^{commit}"); err != nil || !has {
			return rc, false, err
		}
	}
	if berr != nil {
		return rc, true, berr
	}
	st, err := gitOut(ctx, dir, "diff", "--no-ext-diff", "--no-textconv", "--name-status", "-z", "--find-renames", base, head)
	if err != nil {
		return rc, true, err
	}
	skip := func(p string) bool {
		return strings.HasPrefix(p, DecisionsDir+"/") || strings.HasPrefix(p, "docs/adr/") || !strings.HasSuffix(p, ".md")
	}
	show := func(rev, p string) (string, error) {
		if p == "" || skip(p) {
			return "", nil
		}
		return gitOut(ctx, dir, "show", rev+":"+p)
	}
	var before, after []string
	parts := strings.Split(st, "\x00")
	for i := 0; i < len(parts); i++ {
		code := parts[i]
		if code == "" {
			continue
		}
		n := 1
		if code[0] == 'R' || code[0] == 'C' {
			n = 2
		}
		if i+n >= len(parts) {
			return rc, true, errors.New("分かれ目からの差分（git diff --name-status）が読めない")
		}
		var from, to string
		switch code[0] {
		case 'R':
			from, to = parts[i+1], parts[i+2]
		case 'C', 'A':
			to = parts[i+n]
		case 'D':
			from = parts[i+1]
		default:
			from, to = parts[i+1], parts[i+1]
		}
		i += n
		if code[0] == 'A' && recordFileRe.MatchString(to) {
			meta, e1 := gitOut(ctx, dir, "ls-tree", head+"^{commit}", "--", to)
			body, e2 := gitOut(ctx, dir, "show", head+":"+to)
			if f := strings.Fields(meta); e1 == nil && e2 == nil && len(f) >= 1 && f[0] == "100644" && body != "" {
				rc.Recorded = true
			}
		}
		old, err := show(base, from)
		if err != nil {
			return rc, true, err
		}
		cur, err := show(head, to)
		if err != nil {
			return rc, true, err
		}
		o, c := RuleRows(old), RuleRows(cur)
		before, after = append(before, o...), append(after, c...)
		if a, ch := RuleDiff(o, c); a+ch > 0 {
			rc.Files = append(rc.Files, to)
		}
	}
	rc.Added, rc.Changed = RuleDiff(before, after)
	if rc.Added+rc.Changed == 0 {
		rc.Files = nil
	}
	return rc, true, nil
}
