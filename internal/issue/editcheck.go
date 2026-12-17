package issue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"andon/internal/chiefengineer"
	"andon/internal/fsglob"
	"andon/internal/ledger"
)

// editTools は edit-check が見る Claude Code の書く道具（contract.md §9）。Bash は command の字面で書き込みを探す（bashWrite）。
var editTools = map[string]bool{"Edit": true, "Write": true, "MultiEdit": true, "NotebookEdit": true}

// editCheck は担当・レビュアーの PreToolUse フック（matcher Edit|Write|MultiEdit|NotebookEdit。contract.md §9）。
// 裏で起動したサブエージェント（反論役など）の結果がまだ届いていない間に、課題の worktree の中のファイルへ書こうとしたら
// deny と理由の1行を返す。反論役は渡した差分と worktree を見ているので、待つ間の書き込みは反論を通らない（worker skill §4）。
// 待ちに数えるのは stop-check と同じ読み（pendingTasks）の裏のサブエージェントだけで、終わりの知らせ・TaskStop の結果のあるもの、
// 起動から maxBackground を過ぎたもの、自分の端末が作られる前に起動したものは数えない（落ちたサブエージェントで断り続けない）。
// Bash の道具は、command の字面から worktree の中へ書く形（bashWrite）を探し、見つけたときだけ同じに断る。
// 担当の端末でない・入力やトランスクリプトや kanban が読めない・worktree の外へ書く・ほかの道具なら何も出さずに通す。
func editCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 || (len(args) == 1 && !idRe.MatchString(args[0])) {
		fmt.Fprint(stderr, EditCheckUsage)
		return exitUsage
	}
	var in struct {
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
			Command      string `json:"command"`
		} `json:"tool_input"`
		TranscriptPath string `json:"transcript_path"`
		Cwd            string `json:"cwd"`
	}
	b, err := io.ReadAll(stdin)
	if err != nil || json.Unmarshal(b, &in) != nil {
		return 0
	}
	bash := in.ToolName == "Bash"
	if !editTools[in.ToolName] && !bash {
		return 0
	}
	target := in.ToolInput.FilePath
	if target == "" {
		target = in.ToolInput.NotebookPath
	}
	if bash {
		target = ""
		if strings.TrimSpace(in.ToolInput.Command) == "" {
			return 0
		}
	} else if target == "" {
		return 0
	}
	if !bash && !filepath.IsAbs(target) {
		if in.Cwd == "" {
			return 0
		}
		target = filepath.Join(in.Cwd, target)
	}
	now := time.Now()
	// 先にトランスクリプトだけを読む（hc も kanban も打たない）。待つサブエージェントが無い書き込みは、ここで通す
	var agents []bgLaunch
	for _, l := range pendingTasks(in.TranscriptPath, time.Time{}, now) {
		if l.agent {
			agents = append(agents, l)
		}
	}
	if len(agents) == 0 {
		return 0
	}
	id := ""
	if len(args) == 1 {
		id = ledger.CanonID(args[0])
	}
	// hc の中では、自分の端末が作られる前に起動したもの（起き直す前のセッションのもの）を数えない。
	// 端末の作られた時刻が読めなければ、どの起動が今のセッションのものか分からないので通す（stop-check と同じ）
	if self := os.Getenv("HC_TERMINAL_ID"); self != "" {
		t, err := hcTerminal(self)
		if err != nil || t.CreatedMS <= 0 {
			return 0
		}
		if id == "" {
			if !idRe.MatchString(t.Labels["issue"]) {
				return 0
			}
			id = t.Labels["issue"]
		}
		since := time.UnixMilli(t.CreatedMS)
		kept := agents[:0]
		for _, l := range agents {
			if !l.started.Before(since) {
				kept = append(kept, l)
			}
		}
		agents = kept
	}
	if id == "" || len(agents) == 0 {
		return 0
	}
	l, err := ledger.Open()
	if err != nil {
		return 0
	}
	t, err := l.Show(id)
	if err != nil {
		return 0
	}
	// Chief Engineer は読むだけのサブエージェントを裏に回し、待つ間も worktree の docs/ に文書を書く（stop-check と同じく外す）
	if t.Str("profile") == chiefengineer.Profile {
		return 0
	}
	wt := t.Worktree() // ~ は HOME に展開する。repo の無い課題（作業フォルダは kanban の issues/<id>）は守る worktree が無い
	if wt == "" || !filepath.IsAbs(wt) {
		return 0
	}
	how := ""
	if bash {
		cwd := in.Cwd
		if !filepath.IsAbs(cwd) {
			cwd = ""
		}
		how = bashWrite(in.ToolInput.Command, cwd, wt)
		if how == "" {
			return 0
		}
		how = "この Bash の呼び出しは " + oneLine(how) + " で worktree へ書く。"
	} else if !insideDir(wt, target) {
		return 0
	}
	reason := fmt.Sprintf("%s: 裏で起動したサブエージェント %s の結果がまだ届いていない。届くまで課題の worktree（%s）のファイルを書き換えない"+
		"（%s反論役は渡した差分と worktree を見ているので、待つ間の書き込みは反論を通らない。worker skill §4）。"+
		"結果が届いてから書く。読むだけの呼び出しと worktree の外への書き込みは通る。要らなくなったサブエージェントは TaskStop で止める。",
		id, agents[0].id, wt, how)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.Encode(map[string]any{"hookSpecificOutput": map[string]string{ //nolint:errcheck // 文字列だけの map は必ず書ける
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason}})
	stdout.Write(out.Bytes())
	return 0
}

// insideDir は target が dir の中（dir そのものを含む）か。どちらも symlink を辿って比べる。
// target がまだ無い（Write で新しく作る）ときは、在る一番深い親を辿って残りを継ぐ。行き先の無い symlink は行き先を辿る。
func insideDir(dir, target string) bool {
	d, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		d = filepath.Clean(dir)
	}
	rel, err := filepath.Rel(d, resolve(target))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func resolve(p string) string { return resolveN(p, 0) }

// maxLinks は行き先の無い symlink を辿る段の上限（輪で止まらなくならないように）。
const maxLinks = 40

func resolveN(p string, n int) string {
	p = filepath.Clean(p)
	rest := ""
	for {
		r, err := filepath.EvalSymlinks(p)
		if err == nil {
			return filepath.Join(r, rest)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(p, rest)
		}
		// 行き先の無い symlink は、Write がリンクを辿って作るので、行き先から辿り直す
		if fi, e := os.Lstat(p); e == nil && fi.Mode()&fs.ModeSymlink != 0 && n < maxLinks {
			if to, e := os.Readlink(p); e == nil {
				if !filepath.IsAbs(to) {
					to = filepath.Join(filepath.Dir(p), to)
				}
				return resolveN(filepath.Join(to, rest), n+1)
			}
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(p, rest)
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
}

// ---- Bash の command の字面から、worktree の中へ書く形を探す ----
//
// 見る形（どれも行き先が worktree の中のときだけ書き込みに数える）:
//   - 出力のリダイレクト（> >> >| &> &>> >& <> と >(…)）の先
//   - その場で書き換える command: sed -i・perl -i・ruby -i・gofmt -w など、tee・cp・mv・rm・touch・mkdir・ln・install・rsync・
//     truncate・chmod・dd of=・patch、find -delete、git の書く sub-command（add・commit・checkout・reset・stash など）、go generate など
//   - インラインのスクリプト（python・node・perl・ruby の -c・-e・heredoc・ヒアストリング）で、書く呼び出し（open(…,'w')・.write(・
//     writeFileSync など）があり、worktree の中を指す文字列があるか、作業フォルダが worktree の中で絶対パスの文字列が無いもの
//   - ファイルへ置く heredoc の本文が、書く呼び出しと worktree の中を指す文字列を持つもの（置いたスクリプトを後で走らせる形）
//   - bash・sh の -c と heredoc、eval、$(…)・`…` の中身、sudo・env・timeout・xargs・find -exec・hc run -- などが走らせる command は、
//     同じ決まりで読み直す。xargs・find -exec の command のパスは、渡された一覧の代わりに作業フォルダ（find は探す起点）で見る
// cd は後ろの command の作業フォルダを変える。行き先が変数（cd "$d"）のあとは作業フォルダが分からないので、相対パスは外と見る。
// 変数は $HOME・$PWD と ~ だけを解き、ほかの変数を含むパス（"$TMPDIR/x"）は外と見る。
// 字面で見るので、ファイルに置いたスクリプトを走らせるもの（python3 x.py・make・生成の command）と、変数に入れたパスへの書き込みは拾わない。

// bashMaxDepth は入れ子（bash -c の中の $(…) など）を読み直す深さの上限。
const bashMaxDepth = 8

// bashWrite は command が worktree wt の中へ書く形を返す（見つからなければ ""）。cwd は呼び出しの作業フォルダ（分からなければ ""）。
func bashWrite(cmd, cwd, wt string) string {
	b := &bashReader{wt: wt, home: os.Getenv("HOME"), vars: map[string][]shWord{}, links: map[string]string{}}
	return b.script(cmd, cwd, 0)
}

type bashReader struct {
	wt, home string
	vars     map[string][]shWord // for の変数と、単独の代入（f=docs/a.md）で置いた値
	oldpwd   string              // 前の cd の前の作業フォルダ（$OLDPWD）
	dirs     []string            // pushd が積んだ作業フォルダ
	links    map[string]string   // 同じ呼び出しの中で ln -s が作る symlink（リンクのパス → 行き先）
	pipeSrc  []shWord            // 今の command へ | でつないだ前の command の語（xargs の一覧の出どころ）
}

type shWord struct {
	s   string // 引用符と \ を外した字面。展開（$x・$(…)）は字面のまま残す
	dyn bool   // 展開を含む
}

type shCmd struct {
	words  []shWord
	outs   []shWord // 出力のリダイレクトの先
	bodies []string // 標準入力に渡す heredoc とヒアストリングの本文
	pipeIn *shCmd   // | で標準入力をつないだ前の command
	open   bool     // サブシェルの始まり（(）の印。語を持たない
	close  bool     // サブシェルの終わり（)）の印
}

type shScript struct {
	cmds []*shCmd
	subs []string // $(…)・`…`・<(…)・>(…) の中身
}

// shParse はシェルの字句を読み、command の並びにする。読み切れない形（閉じない引用符）は、残りを語に入れて終える。
func shParse(src string) shScript {
	var sc shScript
	cur := &shCmd{}
	sc.cmds = append(sc.cmds, cur)
	newCmd := func() {
		cur = &shCmd{}
		sc.cmds = append(sc.cmds, cur)
	}
	type heredoc struct {
		delim  string
		strip  bool
		quoted bool // 区切りを引用符で囲んだ（本文を展開しない）
		cmd    *shCmd
	}
	var pending []heredoc
	var word strings.Builder
	has, dyn, quoted := false, false, false
	expect := "" // 次の語の行き先: out・heredoc・heredoc-・herestr・in
	endWord := func() {
		if !has {
			return
		}
		w := shWord{s: word.String(), dyn: dyn}
		q := quoted
		word.Reset()
		has, dyn, quoted = false, false, false
		switch expect {
		case "out":
			cur.outs = append(cur.outs, w)
		case "heredoc", "heredoc-":
			pending = append(pending, heredoc{w.s, expect == "heredoc-", q, cur})
		case "herestr":
			cur.bodies = append(cur.bodies, w.s)
		case "in":
		default:
			cur.words = append(cur.words, w)
		}
		expect = ""
	}
	n := len(src)
	// sub は src[i] から始まる $(…)・`…`・<(…)・>(…) を読み、中身を subs に、字面を語に入れて、閉じた直後の位置を返す
	sub := func(i int, open int) int {
		end := substEnd(src, i, open)
		inner := src[i+open : max(end-1, i+open)]
		if src[i] == '`' {
			inner = src[i+1 : max(end-1, i+1)]
		}
		sc.subs = append(sc.subs, inner)
		return end
	}
	dollar := func(i int) int {
		switch {
		case src[i] == '`':
			end := sub(i, 1)
			word.WriteString(src[i:end])
		case strings.HasPrefix(src[i:], "$(("): // 算術の展開は command でない
			end := substEnd(src, i, 2)
			word.WriteString(src[i:end])
			has, dyn = true, true
			return end
		case strings.HasPrefix(src[i:], "$("):
			end := sub(i, 2)
			word.WriteString(src[i:end])
			i = end
			has, dyn = true, true
			return i
		case strings.HasPrefix(src[i:], "${"):
			j := strings.IndexByte(src[i:], '}')
			if j < 0 {
				j = n - i - 1
			}
			word.WriteString(src[i : i+j+1])
			has, dyn = true, true
			return i + j + 1
		case strings.HasPrefix(src[i:], "$'"):
			j := i + 2
			for j < n && src[j] != '\'' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			word.WriteString(src[min(i+2, n):min(j, n)])
			has = true
			return min(j+1, n)
		default:
			j := i + 1
			switch {
			case j < n && (src[j] == '_' || src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z'):
				for j < n && isNameByte(src[j]) {
					j++
				}
			case j < n && strings.IndexByte("?#@*!$-0123456789", src[j]) >= 0:
				j++
			}
			word.WriteString(src[i:j])
			has = true
			if j > i+1 {
				dyn = true
			}
			return j
		}
		has, dyn = true, true
		return substEnd(src, i, 1)
	}
	readHeredocs := func(i int) int {
		for _, h := range pending {
			var body strings.Builder
			for i < n {
				j := strings.IndexByte(src[i:], '\n')
				line := src[i:]
				next := n
				if j >= 0 {
					line, next = src[i:i+j], i+j+1
				}
				i = next
				cmp := line
				if h.strip {
					cmp = strings.TrimLeft(cmp, "\t")
				}
				if cmp == h.delim {
					break
				}
				body.WriteString(line)
				body.WriteByte('\n')
			}
			h.cmd.bodies = append(h.cmd.bodies, body.String())
			if !h.quoted { // 引用符の無い区切りの本文は、$(…)・`…` を走らせる
				bs := body.String()
				for k := 0; k < len(bs); k++ {
					if bs[k] == '`' || strings.HasPrefix(bs[k:], "$(") && !strings.HasPrefix(bs[k:], "$((") {
						open := 2
						if bs[k] == '`' {
							open = 1
						}
						end := substEnd(bs, k, open)
						sc.subs = append(sc.subs, bs[k+open:max(end-1, k+open)])
						k = end - 1
					}
				}
			}
		}
		pending = nil
		return i
	}
	for i := 0; i < n; {
		c := src[i]
		switch {
		case c == '\\':
			if i+1 < n && src[i+1] != '\n' {
				word.WriteByte(src[i+1])
				has = true
			}
			i += 2
		case c == '\'':
			j := strings.IndexByte(src[i+1:], '\'')
			if j < 0 {
				j = n - i - 1
			}
			word.WriteString(src[i+1 : i+1+j])
			has, quoted = true, true
			i += j + 2
		case c == '"':
			has, quoted = true, true
			i++
			for i < n && src[i] != '"' {
				switch {
				case src[i] == '\\' && i+1 < n && strings.IndexByte("\"\\$`\n", src[i+1]) >= 0:
					if src[i+1] != '\n' {
						word.WriteByte(src[i+1])
					}
					i += 2
				case src[i] == '$' || src[i] == '`':
					i = dollar(i)
				default:
					word.WriteByte(src[i])
					i++
				}
			}
			i++
		case c == '$' || c == '`':
			i = dollar(i)
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
			i++
		case c == '\n':
			endWord()
			newCmd()
			i = readHeredocs(i + 1)
		case c == '#' && !has:
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				i = n
			} else {
				i += j
			}
		case (c == '<' || c == '>') && i+1 < n && src[i+1] == '(':
			endWord()
			i = sub(i, 2)
		case c == '(' && !has && (len(cur.words) == 0 || shKeywords[cur.words[len(cur.words)-1].s]) && strings.HasPrefix(src[i:], "(("): // (( … )) は算術で、> は比べ
			j := strings.Index(src[i+2:], "))")
			if j < 0 {
				i = n
			} else {
				i += j + 4
			}
		case c == '|' && (i+1 >= n || src[i+1] != '|'):
			endWord()
			prev := cur
			newCmd()
			cur.pipeIn = prev
			i++
			if i < n && src[i] == '&' {
				i++
			}
		case c == '(' || c == ')':
			endWord()
			newCmd()
			cur.open, cur.close = c == '(', c == ')'
			newCmd()
			i++
		case c == ';' || c == '|':
			endWord()
			newCmd()
			if i+1 < n && ((c == '|' && src[i+1] == '|') || (c == ';' && src[i+1] == ';')) {
				i++
			}
			i++
		case c == '&':
			endWord()
			switch {
			case strings.HasPrefix(src[i:], "&&"):
				newCmd()
				i += 2
			case strings.HasPrefix(src[i:], "&>>"):
				expect = "out"
				i += 3
			case strings.HasPrefix(src[i:], "&>"):
				expect = "out"
				i += 2
			default:
				newCmd()
				i++
			}
		case (c == '>' || c == '<') && len(cur.words) > 0 && cur.words[0].s == "[[": // [[ a > b ]] の > は比べ
			word.WriteByte(c)
			has = true
			i++
		case c == '>' || c == '<':
			if has && !quoted && !dyn && isDigits(word.String()) { // 2> のような fd の番号は語でない
				word.Reset()
				has = false
			} else {
				endWord()
			}
			rest := src[i:]
			switch {
			case strings.HasPrefix(rest, "<<<"):
				expect, i = "herestr", i+3
			case strings.HasPrefix(rest, "<<-"):
				expect, i = "heredoc-", i+3
			case strings.HasPrefix(rest, "<<"):
				expect, i = "heredoc", i+2
			case strings.HasPrefix(rest, "<>"):
				expect, i = "out", i+2
			case strings.HasPrefix(rest, ">&") || strings.HasPrefix(rest, "<&"):
				i += 2
				j := i
				for j < n && (src[j] >= '0' && src[j] <= '9' || src[j] == '-') {
					j++
				}
				switch {
				case j > i: // 2>&1・<&3 は fd の写しで、ファイルでない
					i = j
				case rest[0] == '<':
					expect = "in"
				default:
					expect = "out" // >&file は &> と同じ
				}
			case strings.HasPrefix(rest, ">>") || strings.HasPrefix(rest, ">|"):
				expect, i = "out", i+2
			case rest[0] == '>':
				expect, i = "out", i+1
			default:
				expect, i = "in", i+1
			}
		default:
			word.WriteByte(c)
			has = true
			i++
		}
	}
	endWord()
	readHeredocs(n)
	return sc
}

// substEnd は src[i] から始まる置き換え（open 字で開く。` は 1、$( と <( は 2）の、閉じた直後の位置。閉じなければ len(src)。
func substEnd(src string, i, open int) int {
	n := len(src)
	if src[i] == '`' {
		j := i + 1
		for j < n && src[j] != '`' {
			if src[j] == '\\' {
				j++
			}
			j++
		}
		return min(j+1, n)
	}
	depth, j, quote := 1, i+open, byte(0)
	for j < n && depth > 0 {
		c := src[j]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				j++
			} else if c == quote {
				quote = 0
			}
		case c == '\\':
			j++
		case c == '\'' || c == '"':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		}
		j++
	}
	return min(j, n)
}

func isNameByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// oneLine は理由の1行に入れる文の改行を空白にし、長ければ切る。
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 160 {
		s = string(r[:160]) + "…"
	}
	return s
}

func (b *bashReader) script(src, cwd string, depth int) string {
	if depth > bashMaxDepth {
		return ""
	}
	sc := shParse(src)
	start := cwd
	var stack []string // サブシェル（( … )）の中の cd は、閉じたあとに戻す
	for _, c := range sc.cmds {
		switch {
		case c.open:
			stack = append(stack, cwd)
			continue
		case c.close:
			if len(stack) > 0 {
				cwd = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if how := b.cmd(c, &cwd, depth); how != "" {
			return how
		}
	}
	for _, s := range sc.subs {
		if how := b.script(s, start, depth+1); how != "" {
			return how
		}
	}
	return ""
}

// path は語をパスに解く。解けない（ほかの変数を含む・作業フォルダが分からない相対パス）なら false。
func (b *bashReader) path(w shWord, cwd string) (string, bool) {
	s := w.s
	if s == "" {
		return "", false
	}
	if b.home != "" && (s == "~" || strings.HasPrefix(s, "~/")) {
		s = b.home + s[1:]
	}
	if w.dyn {
		for _, v := range []struct{ name, val string }{{"${HOME}", b.home}, {"$HOME", b.home}, {"${PWD}", cwd}, {"$PWD", cwd},
			{"${OLDPWD}", b.oldpwd}, {"$OLDPWD", b.oldpwd}} {
			if v.val != "" && strings.HasPrefix(s, v.name) && (len(s) == len(v.name) || !isNameByte(s[len(v.name)])) {
				s = v.val + s[len(v.name):]
				break
			}
		}
		if strings.ContainsAny(s, "$`") {
			return "", false
		}
	}
	if !filepath.IsAbs(s) {
		if cwd == "" {
			return "", false
		}
		s = filepath.Join(cwd, s)
	}
	return s, true
}

func (b *bashReader) inside(w shWord, cwd string) bool { return b.insideN(w, cwd, 0) }

// dir は作業フォルダを名指す語（cd・pushd・env -C・git -C・hc run --cwd・go -C の先）をパスに解く。
// 置いた値のある変数（dir=docs・for d in docs）は値で置き換えてから解く。値が複数なら最初の値で見る。
func (b *bashReader) dir(w shWord, cwd string) (string, bool) {
	for n := 0; w.dyn && n < bashMaxDepth; n++ {
		changed := false
		for name, vals := range b.vars {
			if len(vals) == 0 || vals[0].dyn || strings.ContainsAny(vals[0].s, "$`") {
				continue
			}
			for _, ref := range []string{"${" + name + "}", "$" + name} {
				i := strings.Index(w.s, ref)
				if i < 0 || (ref[1] != '{' && i+len(ref) < len(w.s) && isNameByte(w.s[i+len(ref)])) {
					continue
				}
				rest := w.s[:i] + vals[0].s + w.s[i+len(ref):]
				w = shWord{s: rest, dyn: strings.ContainsAny(rest, "$`")}
				changed = true
				break
			}
			if changed {
				break
			}
		}
		if !changed {
			break
		}
	}
	return b.path(w, cwd)
}

func (b *bashReader) insideN(w shWord, cwd string, n int) bool {
	if w.dyn && n < bashMaxDepth {
		// 置いた値のある変数（for f in docs/*.md・f=docs/a.md）は、値ごとに置き換えて見る。$ を含む値は置き換えない（輪にしない）
		for name, vals := range b.vars {
			for _, ref := range []string{"${" + name + "}", "$" + name} {
				i := strings.Index(w.s, ref)
				if i < 0 || (ref[1] != '{' && i+len(ref) < len(w.s) && isNameByte(w.s[i+len(ref)])) {
					continue
				}
				for _, v := range vals {
					if v.dyn || strings.ContainsAny(v.s, "$`") {
						continue
					}
					if b.insideN(shWord{s: w.s[:i] + v.s + w.s[i+len(ref):], dyn: strings.ContainsAny(w.s[:i]+w.s[i+len(ref):], "$`")}, cwd, n+1) {
						return true
					}
				}
			}
		}
	}
	p, ok := b.path(w, cwd)
	if !ok {
		// 解けない展開の前に置いたフォルダ（docs/$(…).md の docs）が worktree の中なら、その中へ書く
		if !w.dyn {
			return false
		}
		j := strings.IndexAny(w.s, "$`")
		if j < 0 {
			return false
		}
		pre := w.s[:j]
		k := strings.LastIndexByte(pre, '/')
		if k < 0 {
			return false
		}
		if p, ok = b.path(shWord{s: pre[:k+1]}, cwd); !ok {
			return false
		}
	}
	if strings.HasPrefix(p, "/dev/") {
		return false
	}
	for link, to := range b.links {
		if p == link || strings.HasPrefix(p, link+"/") {
			p = to + p[len(link):]
			break
		}
	}
	if insideDir(b.wt, p) {
		return true
	}
	// glob（* ? [）を含むパスは、当たるもので見る。まだ無いファイルは、在る親のフォルダで見る
	for d := p; strings.ContainsAny(d, "*?[") && d != "/" && d != "."; d = filepath.Dir(d) {
		ms, err := fsglob.Glob(d)
		if err != nil { // 一覧できないフォルダは、glob の前に置いた字のフォルダで見る（黙って外さない）
			pre := d[:strings.IndexAny(d, "*?[")]
			return insideDir(b.wt, filepath.Dir(pre+"x"))
		}
		if len(ms) > 0 {
			for _, m := range ms {
				if insideDir(b.wt, m) {
					return true
				}
			}
			return false
		}
	}
	return false
}

// firstInside は args のうち worktree の中を指す最初の語を返す。implicit（xargs・find -exec の command）で語が1つも無ければ作業フォルダで見る。
func (b *bashReader) firstInside(args []shWord, cwd string, implicit bool) (string, bool) {
	for _, a := range args {
		if b.inside(a, cwd) {
			return a.s, true
		}
	}
	if implicit && len(args) == 0 {
		// 一覧の出どころ（find <dir> … | xargs）にパスがあれば、そのパスで見る。無ければ（ls | xargs）作業フォルダで見る
		named := false
		for _, w := range b.pipeSrc {
			if w.s == "." || strings.Contains(w.s, "/") && !strings.HasPrefix(w.s, "-") {
				named = true
				if b.inside(w, cwd) {
					return "（" + w.s + " から渡された一覧）", true
				}
			}
		}
		if !named && b.inside(shWord{s: "."}, cwd) {
			return "（渡された一覧）", true
		}
	}
	return "", false
}

var shAssign = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\+?=`)

var shKeywords = map[string]bool{"if": true, "then": true, "do": true, "while": true, "until": true, "else": true, "elif": true,
	"!": true, "{": true, "}": true, "fi": true, "done": true, "[[": true, "coproc": true}

func (b *bashReader) cmd(c *shCmd, cwd *string, depth int) string {
	for _, o := range c.outs {
		if b.inside(o, *cwd) {
			return "リダイレクト（> " + o.s + "）"
		}
	}
	// スクリプトのファイルへ置く heredoc の本文（cat > x.py <<'EOF' … EOF）に、worktree の中へ書く形があれば数える
	for _, o := range c.outs {
		ext := filepath.Ext(o.s)
		for _, body := range c.bodies {
			how := ""
			switch ext {
			case ".sh", ".bash":
				how = b.script(body, *cwd, depth+1)
			case ".py", ".js", ".mjs", ".cjs", ".pl", ".rb", ".ts":
				how = b.code(body, *cwd, false)
			}
			if how != "" {
				return "ファイルに置くスクリプト（" + how + "）"
			}
		}
	}
	words := c.words
	if len(words) >= 3 && words[0].s == "for" && words[2].s == "in" {
		b.vars[words[1].s] = words[3:]
		return ""
	}
	if allAssign(words) { // 単独の代入（f=docs/a.md）は、後ろの command の変数を置く
		for _, w := range words {
			m := shAssign.FindString(w.s)
			b.vars[strings.TrimSuffix(strings.TrimSuffix(m, "="), "+")] = []shWord{{s: w.s[len(m):], dyn: w.dyn}}
		}
		return ""
	}
	for len(words) > 0 && (shKeywords[words[0].s] || shAssign.MatchString(words[0].s) || words[0].s == "function") {
		if words[0].s == "function" && len(words) > 1 { // function f { … }: 名前も command でない
			words = words[1:]
		}
		words = words[1:]
	}
	if len(words) == 0 {
		return ""
	}
	// 標準入力: 自分の heredoc とヒアストリングに、| でつないだ前の command の heredoc と echo・printf の引数を足す
	bodies := c.bodies
	b.pipeSrc = nil
	for p := c.pipeIn; p != nil; p = p.pipeIn {
		b.pipeSrc = append(b.pipeSrc, p.words...)
	}
	if p := c.pipeIn; p != nil {
		bodies = append(append([]string{}, bodies...), p.bodies...)
		if len(p.words) > 1 && (p.words[0].s == "echo" || p.words[0].s == "printf") {
			var parts []string
			for _, w := range nonOpts(p.words[1:]) {
				parts = append(parts, w.s)
			}
			bodies = append(bodies, strings.Join(parts, " "))
		}
	}
	return b.call(words, bodies, cwd, false, depth)
}

// allAssign は語が1つ以上あり、全部が代入（NAME=value）か。
func allAssign(words []shWord) bool {
	if len(words) == 0 {
		return false
	}
	for _, w := range words {
		if !shAssign.MatchString(w.s) {
			return false
		}
	}
	return true
}

// nonOpts は - で始まる語を除いた語を返す（-- のあとは全部）。valued は値を次の語にとる option。
func nonOpts(args []shWord, valued ...string) []shWord {
	var out []shWord
	for i := 0; i < len(args); i++ {
		a := args[i].s
		if a == "--" {
			return append(out, args[i+1:]...)
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			if slices.Contains(valued, a) {
				i++
			}
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// afterDashDash は -- の後ろの語を返す（無ければ nil）。
func afterDashDash(args []shWord) []shWord {
	for i, a := range args {
		if a.s == "--" {
			return args[i+1:]
		}
	}
	return nil
}

// skipOpts は頭の option（valued は値を次の語にとる）と、skipWords 個の語を飛ばした残りを返す。
func skipOpts(args []shWord, skipWords int, valued ...string) []shWord {
	i := 0
	for i < len(args) && strings.HasPrefix(args[i].s, "-") && args[i].s != "-" {
		if args[i].s == "--" {
			i++
			break
		}
		if slices.Contains(valued, args[i].s) {
			i++
		}
		i++
	}
	for ; skipWords > 0 && i < len(args); skipWords-- {
		i++
	}
	if i > len(args) {
		return nil
	}
	return args[i:]
}

// sedWriteRe は sed のスクリプトの w コマンド（/re/w <ファイル>・s/a/b/w <ファイル>・行頭の w <ファイル>）。
var sedWriteRe = regexp.MustCompile(`(?:^|[/;}\n])\s*w\s+([^\s;}]+)`)

var (
	gitWrites = map[string]bool{"add": true, "am": true, "apply": true, "checkout": true, "cherry-pick": true, "clean": true,
		"commit": true, "merge": true, "mv": true, "pull": true, "rebase": true, "reset": true, "restore": true, "revert": true,
		"rm": true, "stash": true, "switch": true, "checkout-index": true, "update-index": true, "read-tree": true}
	pathWriters = map[string]bool{"mv": true, "rm": true, "touch": true, "mkdir": true, "rmdir": true, "unlink": true,
		"shred": true, "truncate": true}
	modeWriters = map[string]bool{"chmod": true, "chown": true, "chgrp": true}
	destWriters = map[string]bool{"cp": true, "install": true, "ln": true, "rsync": true}
	interpRe    = regexp.MustCompile(`^(?:python[0-9.]*|node|nodejs|deno|bun|perl|ruby)$`)
	inPlaceRe   = regexp.MustCompile(`^-[A-Za-z0-9]*i`)
)

// call は words（頭が command の名前）が worktree の中へ書くかを見る。implicit は xargs・find -exec の command（パスが渡された一覧から来る）。
func (b *bashReader) call(words []shWord, bodies []string, cwd *string, implicit bool, depth int) string {
	if len(words) == 0 || depth > bashMaxDepth {
		return ""
	}
	name := filepath.Base(words[0].s)
	args := words[1:]
	again := func(rest []shWord) string { return b.call(rest, bodies, cwd, implicit, depth+1) }
	switch name {
	case "cd", "pushd", "popd":
		if implicit {
			return ""
		}
		rest := nonOpts(args)
		next := b.home
		switch {
		case name == "popd":
			next = ""
			if len(b.dirs) > 0 {
				next = b.dirs[len(b.dirs)-1]
				b.dirs = b.dirs[:len(b.dirs)-1]
			}
		case len(rest) == 0:
		case strings.Contains(rest[0].s, "git rev-parse --show-toplevel"): // repo の根: 作業フォルダが worktree の中なら worktree
			next = ""
			if *cwd != "" && b.inside(shWord{s: "."}, *cwd) {
				next = b.wt
			}
		case rest[0].s == "-":
			next = b.oldpwd
		default:
			p, ok := b.dir(rest[0], *cwd)
			if !ok {
				p = ""
			}
			next = p
		}
		if name == "pushd" {
			b.dirs = append(b.dirs, *cwd)
		}
		b.oldpwd, *cwd = *cwd, next
		return ""
	case "trap":
		if len(args) > 0 {
			return b.script(args[0].s, *cwd, depth+1)
		}
		return ""
	case ".", "source":
		if len(args) > 0 && (args[0].s == "/dev/stdin" || args[0].s == "-") {
			for _, body := range bodies {
				if how := b.script(body, *cwd, depth+1); how != "" {
					return how
				}
			}
		}
		return ""
	case "flock":
		rest := skipOpts(args, 1, "-w", "--timeout", "-E", "--conflict-exit-code")
		if len(rest) > 1 && (rest[0].s == "-c" || rest[0].s == "--command") {
			return b.script(rest[1].s, *cwd, depth+1)
		}
		return again(rest)
	case "setsid", "busybox", "chronic", "unbuffer":
		return again(skipOpts(args, 0))
	case "uv", "poetry", "pipenv", "npx", "pnpx", "bunx":
		rest := args
		if name != "npx" && name != "pnpx" && name != "bunx" {
			if len(rest) == 0 || rest[0].s != "run" {
				return ""
			}
			rest = rest[1:]
		}
		return again(skipOpts(rest, 0, "--with", "-p", "--package", "--python"))
	case "deno":
		if len(args) > 1 && args[0].s == "eval" {
			return b.interp("deno", append([]shWord{{s: "-e"}}, args[1:]...), bodies, *cwd, implicit)
		}
		return ""
	case "sudo":
		return again(skipOpts(args, 0, "-u", "-g", "-C", "-h", "-p", "-r", "-t", "-U"))
	case "env":
		rest := args
		for len(rest) > 0 {
			a := rest[0].s
			switch {
			case a == "-C" || a == "--chdir":
				if len(rest) > 1 {
					p, ok := b.dir(rest[1], *cwd)
					if !ok {
						p = ""
					}
					*cwd = p
					rest = rest[1:]
				}
			case a == "-S" || a == "--split-string":
				if len(rest) > 1 {
					return b.script(rest[1].s, *cwd, depth+1)
				}
			case a == "-u" || a == "--unset":
				rest = rest[1:]
			case strings.HasPrefix(a, "-") || shAssign.MatchString(a):
			default:
				return again(rest)
			}
			if len(rest) > 0 {
				rest = rest[1:]
			}
		}
		return ""
	case "command", "exec", "nohup", "builtin", "time", "stdbuf":
		return again(skipOpts(args, 0, "-a", "-f", "-o"))
	case "nice":
		return again(skipOpts(args, 0, "-n"))
	case "ionice":
		return again(skipOpts(args, 0, "-c", "-n", "-p"))
	case "timeout":
		return again(skipOpts(args, 1, "-s", "-k", "--signal", "--kill-after"))
	case "mise":
		if len(args) > 0 && (args[0].s == "exec" || args[0].s == "x") {
			return again(afterDashDash(args))
		}
		return ""
	case "hc":
		if len(args) > 0 && args[0].s == "run" {
			saved := *cwd
			defer func() { *cwd = saved }()
			rest := args[1:]
			for len(rest) > 0 && strings.HasPrefix(rest[0].s, "-") {
				a := rest[0].s
				rest = rest[1:]
				if a == "--" {
					break
				}
				switch a {
				case "--cwd":
					if len(rest) > 0 {
						if p, ok := b.dir(rest[0], *cwd); ok {
							*cwd = p
						}
					}
					fallthrough
				case "--name", "--on", "--label", "--parent", "--timeout":
					if len(rest) > 0 {
						rest = rest[1:]
					}
				}
			}
			return again(rest)
		}
		return ""
	case "xargs":
		rest := skipOpts(args, 0, "-I", "-i", "-n", "-P", "-d", "-L", "-E", "-e", "-s", "-a", "--arg-file", "--delimiter",
			"--max-args", "--max-procs", "--replace")
		return b.call(rest, nil, cwd, true, depth+1)
	case "find":
		return b.find(args, *cwd, depth)
	case "bash", "sh", "zsh", "dash", "ksh":
		stdin := false
		for i, a := range args {
			if a.s == "--" {
				break
			}
			if strings.HasPrefix(a.s, "-") && !strings.HasPrefix(a.s, "--") && strings.Contains(a.s, "c") && i+1 < len(args) {
				return b.script(args[i+1].s, *cwd, depth+1)
			}
			if strings.HasPrefix(a.s, "-") && !strings.HasPrefix(a.s, "--") && strings.Contains(a.s, "s") {
				stdin = true // bash -s: 引数は位置引数で、スクリプトは標準入力
			}
		}
		if rest := skipOpts(args, 0, "-o", "-O"); stdin || len(rest) == 0 || rest[0].s == "-" {
			for _, body := range bodies {
				if how := b.script(body, *cwd, depth+1); how != "" {
					return how
				}
			}
		}
		return ""
	case "eval":
		var parts []string
		for _, a := range args {
			parts = append(parts, a.s)
		}
		return b.script(strings.Join(parts, " "), *cwd, depth+1)
	case "sed", "gsed":
		inplace, script := false, false
		var files []shWord
		for i := 0; i < len(args); i++ {
			a := args[i].s
			switch {
			case a == "--":
				files = append(files, args[i+1:]...)
				i = len(args)
			case a == "-e" || a == "-f" || a == "--expression" || a == "--file" || a == "-l":
				script = script || a != "-l"
				i++
			case strings.HasPrefix(a, "--in-place"):
				inplace = true
			case strings.HasPrefix(a, "--expression=") || strings.HasPrefix(a, "--file="):
				script = true
			case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && len(a) > 1:
				if inPlaceRe.MatchString(a) {
					inplace = true
				}
				if strings.ContainsAny(a[1:], "ef") && !inPlaceRe.MatchString(a) {
					script = true
					i++
				}
			case strings.HasPrefix(a, "-"):
			default:
				if !script {
					script = true
					continue
				}
				files = append(files, args[i])
			}
		}
		if inplace {
			if p, ok := b.firstInside(files, *cwd, implicit); ok {
				return "sed -i（" + p + "）"
			}
		}
		for _, a := range args { // sed のスクリプトの w <ファイル>（s/a/b/w x も）
			for _, m := range sedWriteRe.FindAllStringSubmatch(a.s, -1) {
				if b.inside(shWord{s: m[1]}, *cwd) {
					return "sed の w（" + m[1] + "）"
				}
			}
		}
		return ""
	case "awk", "gawk":
		for i := 0; i+1 < len(args); i++ {
			if (args[i].s == "-i" || args[i].s == "--include") && args[i+1].s == "inplace" {
				rest := nonOpts(args, "-i", "--include", "-f", "-v", "-F")
				if len(rest) > 0 {
					rest = rest[1:] // 頭はプログラム
				}
				if p, ok := b.firstInside(rest, *cwd, implicit); ok {
					return "awk -i inplace（" + p + "）"
				}
			}
		}
		return ""
	case "tar", "bsdtar":
		extract := len(args) > 0 && !strings.HasPrefix(args[0].s, "-") && strings.Contains(args[0].s, "x")
		dir := shWord{s: "."}
		for i, a := range args {
			switch {
			case a.s == "--extract" || a.s == "--get" || strings.HasPrefix(a.s, "-") && !strings.HasPrefix(a.s, "--") && strings.Contains(a.s, "x"):
				extract = true
			case (a.s == "-C" || a.s == "--directory") && i+1 < len(args):
				dir = args[i+1]
			case strings.HasPrefix(a.s, "--directory="):
				dir = shWord{s: strings.TrimPrefix(a.s, "--directory="), dyn: a.dyn}
			}
		}
		if extract && b.inside(dir, *cwd) {
			return "tar の取り出し（" + dir.s + "）"
		}
		return ""
	case "unzip":
		dir := shWord{s: "."}
		for i, a := range args {
			if a.s == "-d" && i+1 < len(args) {
				dir = args[i+1]
			}
		}
		if slices.ContainsFunc(args, func(a shWord) bool { return a.s == "-l" || a.s == "-t" || a.s == "-p" }) {
			return ""
		}
		if b.inside(dir, *cwd) {
			return "unzip（" + dir.s + "）"
		}
		return ""
	case "curl", "wget":
		for i, a := range args {
			v := ""
			switch {
			case a.s == "--output" || a.s == "--output-document" || a.s == "-o" && name == "curl" || a.s == "-O" && name == "wget":
				if i+1 < len(args) {
					v = args[i+1].s
				}
			case strings.HasPrefix(a.s, "--output=") || strings.HasPrefix(a.s, "--output-document="):
				v = a.s[strings.IndexByte(a.s, '=')+1:]
			case strings.HasPrefix(a.s, "-") && !strings.HasPrefix(a.s, "--") && len(a.s) > 2:
				opt := "o"
				if name == "wget" {
					opt = "O"
				}
				if strings.HasSuffix(a.s, opt) && i+1 < len(args) {
					v = args[i+1].s
				}
			}
			if v != "" && v != "-" && b.inside(shWord{s: v}, *cwd) {
				return name + "（" + v + "）"
			}
		}
		return ""
	case "sponge", "ex", "vim", "vi", "nvim":
		if p, ok := b.firstInside(nonOpts(args, "-c", "-S", "-u"), *cwd, implicit); ok {
			return name + "（" + p + "）"
		}
		return ""
	case "split", "csplit":
		rest := nonOpts(args, "-l", "-b", "-n", "-a", "-C", "-f", "--prefix")
		if len(rest) > 1 && b.inside(rest[len(rest)-1], *cwd) {
			return name + "（" + rest[len(rest)-1].s + "）"
		}
		return ""
	case "shfmt", "prettier", "eslint", "black", "ruff", "rustfmt", "clang-format", "golangci-lint", "biome":
		w := slices.ContainsFunc(args, func(a shWord) bool {
			return a.s == "-w" || a.s == "--write" || a.s == "--fix" || a.s == "-i" && name == "clang-format" ||
				name == "black" || name == "rustfmt" || name == "ruff" && slices.ContainsFunc(args, func(x shWord) bool { return x.s == "format" })
		})
		if !w {
			return ""
		}
		rest := nonOpts(args)
		if len(rest) > 0 && (rest[0].s == "run" || rest[0].s == "format" || rest[0].s == "check") {
			rest = rest[1:]
		}
		if p, ok := b.firstInside(rest, *cwd, true); ok {
			return name + " で書き換え（" + p + "）"
		}
		return ""
	case "tee":
		if p, ok := b.firstInside(nonOpts(args), *cwd, false); ok {
			return "tee（" + p + "）"
		}
		return ""
	case "dd":
		for _, a := range args {
			if v, ok := strings.CutPrefix(a.s, "of="); ok && b.inside(shWord{s: v, dyn: a.dyn}, *cwd) {
				return "dd（" + a.s + "）"
			}
		}
		return ""
	case "gofmt", "goimports", "gofumpt":
		if slices.ContainsFunc(args, func(a shWord) bool { return a.s == "-w" || strings.HasPrefix(a.s, "-w=") }) {
			if p, ok := b.firstInside(nonOpts(args, "-r"), *cwd, implicit); ok {
				return name + " -w（" + p + "）"
			}
		}
		return ""
	case "patch":
		dir := shWord{s: "."}
		for i, a := range args {
			if a.s == "-d" && i+1 < len(args) {
				dir = args[i+1]
			}
		}
		if slices.ContainsFunc(args, func(a shWord) bool { return a.s == "--dry-run" }) {
			return ""
		}
		if b.inside(dir, *cwd) {
			return "patch"
		}
		return ""
	case "git":
		return b.git(args, *cwd)
	case "go":
		return b.goCmd(args, *cwd)
	}
	switch {
	case pathWriters[name]:
		if p, ok := b.firstInside(nonOpts(args, "-m", "-s", "--size", "--mode"), *cwd, implicit); ok {
			return name + "（" + p + "）"
		}
	case modeWriters[name]:
		rest := nonOpts(args, "--reference")
		if len(rest) > 0 {
			rest = rest[1:]
		}
		if p, ok := b.firstInside(rest, *cwd, implicit); ok {
			return name + "（" + p + "）"
		}
	case destWriters[name]:
		if name == "ln" && slices.ContainsFunc(args, func(a shWord) bool {
			return a.s == "--symbolic" || strings.HasPrefix(a.s, "-") && !strings.HasPrefix(a.s, "--") && strings.Contains(a.s, "s")
		}) {
			// 同じ呼び出しの後ろの書き込みは、作ったリンクを辿って見る
			if rest := nonOpts(args, "-S", "-t", "--suffix"); len(rest) >= 2 {
				if l, ok := b.path(rest[len(rest)-1], *cwd); ok {
					base := *cwd
					if strings.HasPrefix(rest[0].s, "/") || !filepath.IsAbs(rest[0].s) && base == "" {
						base = ""
					} else {
						base = filepath.Dir(l)
					}
					if to, ok := b.path(rest[0], base); ok {
						if fi, err := os.Stat(l); err == nil && fi.IsDir() && !slices.ContainsFunc(args, func(a shWord) bool {
							return a.s == "-n" || a.s == "--no-dereference" || strings.HasPrefix(a.s, "-") && !strings.HasPrefix(a.s, "--") && strings.Contains(a.s, "n")
						}) {
							l = filepath.Join(l, filepath.Base(to))
						}
						defer func() { b.links[filepath.Clean(l)] = filepath.Clean(to) }() // ln 自身の行き先は、リンクを辿らずに見る
					}
				}
			}
		}
		for i, a := range args {
			if (a.s == "-t" || a.s == "--target-directory") && i+1 < len(args) {
				if b.inside(args[i+1], *cwd) {
					return name + "（" + args[i+1].s + "）"
				}
				return ""
			}
			if v, ok := strings.CutPrefix(a.s, "--target-directory="); ok {
				if b.inside(shWord{s: v, dyn: a.dyn}, *cwd) {
					return name + "（" + v + "）"
				}
				return ""
			}
		}
		rest := nonOpts(args, "-S", "-m", "-o", "-g", "--suffix", "-e")
		if len(rest) == 0 {
			return ""
		}
		dest := rest[len(rest)-1:]
		if implicit && len(rest) == 1 && strings.Contains(rest[0].s, "{}") {
			dest = rest
		}
		if p, ok := b.firstInside(dest, *cwd, false); ok {
			return name + "（" + p + "）"
		}
	case interpRe.MatchString(name):
		return b.interp(name, args, bodies, *cwd, implicit)
	}
	return ""
}

// interp は python・node・perl・ruby の呼び出しを見る。perl・ruby の -i はその場で書き換える。
func (b *bashReader) interp(name string, args []shWord, bodies []string, cwd string, implicit bool) string {
	perlish := strings.HasPrefix(name, "perl") || name == "ruby"
	var code []string
	inplace, script := false, false
	var files []shWord
	for i := 0; i < len(args); i++ {
		a := args[i].s
		switch {
		case a == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case a == "-c" || a == "-e" || a == "-E" || a == "--eval" || a == "-p" && !perlish || a == "--print":
			if i+1 < len(args) {
				code = append(code, args[i+1].s)
			}
			script = true
			i++
		case strings.HasPrefix(a, "--eval="):
			code = append(code, strings.TrimPrefix(a, "--eval="))
			script = true
		case a == "-m" && !perlish:
			return "" // python -m <module>: 走らせるのはファイルのコード
		case !perlish && (a == "-X" || a == "-W" || a == "-r" || a == "--require" || a == "--import" || a == "--loader" ||
			a == "--experimental-loader" || a == "--input-type"):
			i++ // 値をとる option
		case perlish && strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && len(a) > 1:
			if inPlaceRe.MatchString(a) {
				inplace = true
			}
			if strings.HasSuffix(a, "e") || strings.HasSuffix(a, "E") {
				if i+1 < len(args) {
					code = append(code, args[i+1].s)
				}
				script = true
				i++
			}
		case a == "-":
			code = append(code, bodies...)
			script = true
		case strings.HasPrefix(a, "-"):
		default:
			if !script {
				return "" // ファイルに置いたスクリプトは読まない
			}
			files = append(files, args[i])
		}
	}
	if inplace {
		if p, ok := b.firstInside(files, cwd, implicit); ok {
			return name + " -i（" + p + "）"
		}
	}
	if !script {
		code = bodies // 引数の無い python3 <<'EOF' は標準入力のコードを走らせる
	}
	for _, c := range code {
		if how := b.codeArgs(c, cwd, true, files); how != "" {
			return name + " のスクリプト（" + how + "）"
		}
	}
	return ""
}

var (
	// codeModeRe は文字列の中身で決まる書き込み（open の書くモード・perl の open '>'・sed -i を並べた呼び出し・fileinput の inplace）
	codeModeRe = regexp.MustCompile(`open\([^)\n]*,\s*['"](?:[wax]|r\+)|mode\s*=\s*['"](?:[wax]|r\+)|\bopen\b[^\n;]*['"]\+?[>]` +
		`|['"](?:g?sed|perl)['"]\s*,\s*['"]-[A-Za-z0-9]*i|inplace\s*=\s*True|openSync\([^)\n]*,\s*['"][wa]`)
	// codeCallRe は書く呼び出しの名前。文字列の中身を消したコードで探す（print('rename') を数えない）
	codeCallRe = regexp.MustCompile(`\.write\(|write_(?:text|bytes)\(` +
		`|os\.(?:replace|rename|remove|unlink|makedirs|mkdir|truncate|system|popen)\(|shutil\.(?:copy|move|rmtree)|subprocess\.` +
		`|\.unlink\(|\.touch\(|\.mkdir\(|\.rename\(|\b(?:copy|move)\(` +
		`|writeFile|appendFile|createWriteStream|rmSync|unlinkSync|renameSync|mkdirSync|copyFile|truncateSync|writeSync|cpSync` +
		`|\$\^I\b|File\.(?:write|delete|rename)|FileUtils\.|\bunlink\b|\brename\b|Deno\.(?:write|remove|rename|copy)`)
	codeStdoutRe = regexp.MustCompile(`(?:sys|process)\.std(?:out|err)\.write\(|StringIO\(\)\.write\(`)
	codeLitRe    = regexp.MustCompile("(['\"`])([^'\"`\\n]{0,300})['\"`]")
	codeFileRe   = regexp.MustCompile(`^[\w.-]+\.[A-Za-z0-9]{1,8}$`)
	codeConcatL  = regexp.MustCompile(`\+\s*$`)
	codeConcatR  = regexp.MustCompile(`^\s*\+`)
)

// code はインラインのスクリプトが worktree の中へ書くかを見る（codeArgs の引数の無い形）。
func (b *bashReader) code(code, cwd string, fallback bool) string {
	return b.codeArgs(code, cwd, fallback, nil)
}

// codeArgs はインラインのスクリプトが worktree の中へ書くかを見る。書く呼び出しがあり、worktree の中を指す文字列か引数（args）があれば数える。
// fallback なら、作業フォルダが worktree の中で、パスの文字列と引数が全部 worktree の外の絶対パスと言えないもの（相対パスを組み立てて書く）も数える。
// 読むだけに使う文字列（open('x')）は数えない。足し合わせの片割れ（'docs' + '/a.md' の '/a.md'）は絶対パスに数えない。
func (b *bashReader) codeArgs(code, cwd string, fallback bool, args []shWord) string {
	c := codeStdoutRe.ReplaceAllString(code, "")
	m := codeModeRe.FindString(c)
	if m == "" {
		m = codeCallRe.FindString(codeLitRe.ReplaceAllString(c, "''"))
	}
	if m == "" {
		return ""
	}
	// os.system('…')・subprocess.run('…', shell=True) の文字列はシェルの command として読む
	if strings.Contains(m, "system") || strings.Contains(m, "popen") || strings.Contains(m, "subprocess") {
		for _, l := range codeLitRe.FindAllStringSubmatch(c, -1) {
			if how := b.script(l[2], cwd, 1); how != "" {
				return oneLine(m) + " の " + how
			}
		}
	}
	paths, outside := 0, true
	for _, ix := range codeLitRe.FindAllStringSubmatchIndex(c, -1) {
		s := c[ix[4]:ix[5]]
		if codeReadOnly(c[:ix[0]], c[ix[1]:]) {
			continue
		}
		if strings.Contains(s, "://") || !strings.Contains(s, "/") && !codeFileRe.MatchString(s) || strings.ContainsAny(s, " \t") {
			continue
		}
		if b.inside(shWord{s: s}, cwd) {
			return oneLine(m) + " で " + s
		}
		paths++
		fragment := codeConcatL.MatchString(c[:ix[0]]) || codeConcatR.MatchString(c[ix[1]:])
		if fragment || !strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "~") {
			outside = false
		}
	}
	for _, a := range args {
		if b.inside(a, cwd) {
			return oneLine(m) + " で " + a.s
		}
		paths++
		if p, ok := b.path(a, ""); !ok || !filepath.IsAbs(p) {
			outside = false
		}
	}
	if fallback && (paths == 0 || !outside) && cwd != "" && b.inside(shWord{s: "."}, cwd) {
		return oneLine(m) + " で作業フォルダの中"
	}
	return ""
}

var (
	codeOpenBefore = regexp.MustCompile(`(?:\bopen|readFileSync|readFile|File\.read|IO\.read|File\.readlines)\(\s*$`)
	codeOpenRead   = regexp.MustCompile(`^\s*(?:\)|,\s*['"]r[bt]?['"]|,\s*encoding|,\s*['"]utf-?8['"])`)
	codePathBefore = regexp.MustCompile(`\bPath\(\s*$`)
	codePathRead   = regexp.MustCompile(`^\)\.(?:read_text|read_bytes|exists|is_file|is_dir|open\(\s*\))`)
)

// codeReadOnly は、前後の字面から、文字列が読むだけに使われるか（open('x')・open('x', 'r')・readFileSync('x', 'utf8')・
// Path('x').read_text()）。
func codeReadOnly(before, after string) bool {
	if codeOpenBefore.MatchString(before) {
		return codeOpenRead.MatchString(after)
	}
	return codePathBefore.MatchString(before) && codePathRead.MatchString(after)
}

// git は git の呼び出しが worktree の中を書き換えるかを見る（-C の先か作業フォルダが worktree の中で、書く sub-command）。
func (b *bashReader) git(args []shWord, cwd string) string {
	dir := cwd
	i := 0
	for i < len(args) {
		a := args[i].s
		switch {
		case a == "-C" && i+1 < len(args):
			p, ok := b.dir(args[i+1], dir)
			if !ok {
				p = ""
			}
			dir = p
			i += 2
			continue
		case a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace":
			i += 2
			continue
		case strings.HasPrefix(a, "--work-tree="):
			p, ok := b.dir(shWord{s: strings.TrimPrefix(a, "--work-tree="), dyn: args[i].dyn}, dir)
			if !ok {
				p = ""
			}
			dir = p
		case strings.HasPrefix(a, "-"):
		default:
			sub := args[i].s
			rest := args[i+1:]
			if slices.ContainsFunc(rest, func(w shWord) bool { return w.s == "--help" || w.s == "-h" }) {
				return ""
			}
			if sub == "format-patch" || sub == "worktree" && len(rest) > 0 && rest[0].s == "add" {
				for k, w := range rest {
					switch {
					case sub == "format-patch" && (w.s == "-o" || w.s == "--output-directory") && k+1 < len(rest):
						if b.inside(rest[k+1], dir) {
							return "git format-patch -o " + rest[k+1].s
						}
					case sub == "worktree" && k > 0 && !strings.HasPrefix(w.s, "-"):
						if b.inside(w, dir) {
							return "git worktree add " + w.s
						}
						return ""
					}
				}
				return ""
			}
			if !gitWrites[sub] {
				return ""
			}
			if sub == "add" && slices.ContainsFunc(rest, func(w shWord) bool { return w.s == "-n" || w.s == "--dry-run" }) {
				return ""
			}
			if sub == "stash" && len(rest) > 0 && (rest[0].s == "list" || rest[0].s == "show") {
				return ""
			}
			if sub == "apply" && slices.ContainsFunc(rest, func(w shWord) bool {
				return w.s == "--check" || w.s == "--stat" || w.s == "--numstat" || w.s == "--summary"
			}) && !slices.ContainsFunc(rest, func(w shWord) bool { return w.s == "--apply" }) {
				return ""
			}
			if dir != "" && b.inside(shWord{s: "."}, dir) {
				return "git " + sub
			}
			return ""
		}
		i++
	}
	return ""
}

// goCmd は go の書く sub-command（generate・fmt・get・mod tidy など）を、作業フォルダが worktree の中のときに数える。
func (b *bashReader) goCmd(args []shWord, cwd string) string {
	dir := cwd
	var subs []string
	for i := 0; i < len(args); i++ {
		a := args[i].s
		if a == "-C" && i+1 < len(args) {
			p, ok := b.dir(args[i+1], dir)
			if !ok {
				p = ""
			}
			dir = p
			i++
			continue
		}
		if !strings.HasPrefix(a, "-") {
			subs = append(subs, a)
			if len(subs) == 2 {
				break
			}
		}
	}
	if len(subs) == 0 {
		return ""
	}
	w := false
	switch subs[0] {
	case "generate", "fmt", "get", "fix":
		w = true
	case "mod":
		w = len(subs) > 1 && (subs[1] == "tidy" || subs[1] == "edit" || subs[1] == "vendor" || subs[1] == "init")
	}
	if w && dir != "" && b.inside(shWord{s: "."}, dir) {
		return "go " + strings.Join(subs, " ")
	}
	return ""
}

// find は find の -delete と -exec・-execdir・-ok の command を見る。command のパスは探す起点で見る。
func (b *bashReader) find(args []shWord, cwd string, depth int) string {
	var starts []shWord
	i := 0
	for ; i < len(args); i++ {
		a := args[i].s
		if a == "-H" || a == "-L" || a == "-P" {
			continue
		}
		if strings.HasPrefix(a, "-") || a == "(" || a == "!" {
			break
		}
		starts = append(starts, args[i])
	}
	if len(starts) == 0 {
		starts = []shWord{{s: "."}}
	}
	for ; i < len(args); i++ {
		switch args[i].s {
		case "-delete":
			if p, ok := b.firstInside(starts, cwd, false); ok {
				return "find -delete（" + p + "）"
			}
		case "-exec", "-execdir", "-ok", "-okdir":
			j := i + 1
			for j < len(args) && args[j].s != ";" && args[j].s != "+" {
				j++
			}
			for _, s := range starts {
				p, ok := b.path(s, cwd)
				if !ok {
					continue
				}
				dir := p
				if how := b.call(args[i+1:j], nil, &dir, true, depth+1); how != "" {
					return "find -exec の " + how
				}
			}
			i = j
		}
	}
	return ""
}
