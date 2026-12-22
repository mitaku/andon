package triage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/spawn"
)

// 依頼の文が名指すパスを、collect が取った既定の branch の commit で確かめ、事実の行を依頼書に載せる。
// トリアージの fix が切った依頼書が、今の repo に無いパスを名指すか、出どころの項目のあとにもう直ったものを
// 直すよう頼むと、担当は着手してから依頼書と実物の差を確かめ直すことになる。apply は断らず（新しく足すファイルを
// 名指す依頼もある）、担当の起動の前に見えるよう、依頼書と --dry-run の出力に事実を書く。
// 見分けるのはパスの形の語だけで、節の見出しや関数の名前は見ない。

// briefFactsShown は、1 つのパスについて並べる出どころのあとの commit の数。
const briefFactsShown = 3

// prNumRe は、commit のタイトルから PR の番号を切り出す（末尾の (#<番号>) と、先頭の Merge pull request #<番号> ）。
var prNumRe = regexp.MustCompile(`\(#([0-9]+)\)$|^Merge pull request #([0-9]+) `)

// prNum は、commit のタイトルが指す PR の番号（無ければ空）。タイトルのほかの文は外の人の文なので、依頼書には番号だけを写す。
func prNum(subject string) string {
	m := prNumRe.FindStringSubmatch(subject)
	if m == nil {
		return ""
	}
	return m[1] + m[2]
}

// pathRunRe は、依頼の文からパスの候補を切り出す字の並び（: と # は行番号と節の印を切るために含める）。
var pathRunRe = regexp.MustCompile(`[A-Za-z0-9_.~$*?{}\[\]:@#/+-]+`)

// briefPaths は、依頼の文が名指すパスの形の語を、出た順に重ねずに返す。
// URL・絶対パス・ホームや変数や glob を含む語・/ を含まない語は、repo の中のパスとして照らせないので除く。
// 行番号（:12）と節の印（#…）と、末尾の /、.、/... は落とし、先頭の ./ も落とす。
func briefPaths(text string) []string {
	var got []string
	for _, tok := range pathRunRe.FindAllString(text, -1) {
		if p := repoPath(tok); p != "" && strings.Contains(p, "/") && !slices.Contains(got, p) {
			got = append(got, p)
		}
	}
	return got
}

// repoPath は、パスの形の語 1 つを repo の根からのパスに直す（照らせない語は空）。/ を含まない語（根の直下のファイル）も返す。
func repoPath(tok string) string {
	if strings.Contains(tok, "://") {
		return ""
	}
	if i := strings.IndexAny(tok, ":#"); i >= 0 {
		tok = tok[:i]
	}
	if strings.ContainsAny(tok, "~$*?{}[]@") {
		return ""
	}
	tok = strings.TrimSuffix(tok, "/...")
	tok = strings.TrimRight(tok, "/.")
	for strings.HasPrefix(tok, "./") {
		tok = tok[2:]
	}
	if strings.HasPrefix(tok, "/") || slices.ContainsFunc(strings.Split(tok, "/"), func(s string) bool {
		return s == "" || s == "." || s == ".."
	}) {
		return ""
	}
	return tok
}

// NamedPaths は、振り返りの直す先のように 1 つずつ名指したパス（names。根の直下のファイルも照らす）と、文（texts）が名指す
// パスの形の語を、出た順に重ねずに返す。names のうちパスの形で照らせない名前（空白・glob・. や .. の段を含むものなど）は、
// paths に入れず odd に返す（黙って落とさず、照らしていないと書くため）。
func NamedPaths(names []string, texts ...string) (paths, odd []string) {
	for _, n := range names {
		p := ""
		if pathRunRe.FindString(n) == n {
			p = repoPath(n)
		}
		switch {
		case p == "":
			if !slices.Contains(odd, n) {
				odd = append(odd, n)
			}
		case !slices.Contains(paths, p):
			paths = append(paths, p)
		}
	}
	for _, t := range texts {
		for _, p := range briefPaths(t) {
			if !slices.Contains(paths, p) {
				paths = append(paths, p)
			}
		}
	}
	return paths, odd
}

// repoTree は、ある commit の木のパス（ファイルとフォルダ）と、根の直下の名前。
type repoTree struct {
	have map[string]bool
	top  map[string]bool
	list []string
}

func readTree(dir, commit string) (repoTree, error) {
	out, err := gitIn(dir, "ls-tree", "-r", "-t", "--name-only", "-z", commit)
	if err != nil {
		return repoTree{}, err
	}
	return parseTree(out), nil
}

// parseTree は、git ls-tree -r -t --name-only -z の出力を木にする。
func parseTree(out string) repoTree {
	t := repoTree{have: map[string]bool{}, top: map[string]bool{}}
	for _, p := range strings.Split(out, "\x00") {
		if p == "" {
			continue
		}
		t.have[p] = true
		t.list = append(t.list, p)
		if !strings.Contains(p, "/") {
			t.top[p] = true
		}
	}
	return t
}

// check は、paths を木に照らし、無いパスの事実の行と、在るパスを返す。
func (t repoTree) check(paths []string) (lines, present []string) {
	for _, p := range paths {
		switch {
		case t.have[p]:
			present = append(present, p)
		case t.top[strings.Split(p, "/")[0]] || !strings.Contains(p, "/"):
			lines = append(lines, "- 無い: "+p)
		default:
			// 同じ名前で終わるパスは、数だけ書く。repo のファイルの名前は外の人が付けたもので（字が ASCII でも）、依頼書に写すと
			// 担当が指示として読むおそれがあるので、名前は写さない（探し方はトリアージの skill に書く）
			all := 0
			for _, e := range t.list {
				if strings.HasSuffix(e, "/"+p) {
					all++
				}
			}
			if all == 0 {
				lines = append(lines, "- 無い: "+p+"（根の直下に "+strings.Split(p, "/")[0]+" も無い）")
			} else {
				lines = append(lines, fmt.Sprintf("- 根からは無い: %s（同じ名前で終わるパスが %d 件ある）", p, all))
			}
		}
	}
	return lines, present
}

// sourceTime は、出どころの項目が書かれた時刻と、その言い方と、出どころの課題自身の PR の番号（無ければ 0）を返す。
// kanban の課題の行は報告（report.md）を最後に書いた時刻で、report.md が無く report.json だけがある出どころ（申告の項目）は
// report.json を書いた時刻、memory はファイルの時刻。時刻が無い出どころ（担当の無い課題・オーナーの判断待ち・信号・どちらの報告も
// 無い課題）は、ゼロの時刻を返し、あとの commit を照らさない。報告か report.json か memory が在るのに読めなければ誤りを返す
// （読めないことを「時刻が無い」「PR が無い」と読まない）。
func (l *ledger) sourceTime(it item, memoryPath map[string]string) (time.Time, string, int, error) {
	from := it.keyPart(1)
	switch it.keyPart(2) {
	case "signal", "issue", "person":
		return time.Time{}, "", 0, nil
	case "memory":
		p := memoryPath[it.key()]
		if p == "" {
			return time.Time{}, "", 0, nil
		}
		st, err := os.Stat(p)
		if err != nil {
			return time.Time{}, "", 0, fmt.Errorf("出どころの memory %s を読めない: %v", filepath.Base(p), err)
		}
		at := st.ModTime().UTC()
		return at, fmt.Sprintf("出どころの memory %s（%s）", filepath.Base(p), at.Format(time.RFC3339)), 0, nil
	}
	if !idRe.MatchString(from) {
		return time.Time{}, "", 0, nil
	}
	report, js := filepath.Join(l.dir, "issues", from, "report.md"), filepath.Join(l.dir, "issues", from, "library", "report.json")
	st, err := os.Stat(report)
	if errors.Is(err, fs.ErrNotExist) {
		st, err = os.Stat(js)
		if errors.Is(err, fs.ErrNotExist) {
			return time.Time{}, "", 0, nil
		}
	}
	if err != nil {
		return time.Time{}, "", 0, fmt.Errorf("出どころ %s の報告を読めない: %v", from, err)
	}
	at := st.ModTime().UTC()
	pr := 0
	// 出どころの課題自身の PR は、報告のあとにマージされて名指したファイルを変えるのがふつうなので数えない
	r, err := contract.ReadReport(js)
	switch {
	case err == nil:
		if _, _, n, ok := contract.ParsePR(r.PR); ok {
			pr, _ = strconv.Atoi(n) //nolint:errcheck // ParsePR が数字だけを切り出すので読めないことは無い
		}
	case !errors.Is(err, fs.ErrNotExist):
		return time.Time{}, "", 0, fmt.Errorf("出どころ %s の report.json を読めない（出どころ自身の PR を見分けられない）: %v", from, err)
	}
	return at, fmt.Sprintf("出どころ %s の報告（%s）", from, at.Format(time.RFC3339)), pr, nil
}

// laterCommits は、commit から既定の branch を最初の親で辿り、since より後に既定の branch に入り、paths のどれかを変えた commit を、
// パスごとに「<短い hash> <日付>」（タイトルが PR を指せば「 #<番号>」を足す）の行で返す。タイトルは外の人の文なので写さない。merge commit は最初の親との差で読む（merge の方式の repo では、
// 枝の commit が出どころより前に作られても、既定の branch に入った merge commit の時刻で数える）。
// タイトルの末尾が (#skipPR) か、先頭が「Merge pull request #skipPR 」の commit（出どころの課題自身の PR）は数えない。
func laterCommits(dir, commit string, since time.Time, skipPR int, paths []string) (map[string][]string, error) {
	args := append([]string{"log", "--first-parent", "--diff-merges=first-parent", "--no-renames", "--name-only", "--format=%x1e%H%x1f%cI%x1f%s",
		"--since=" + since.UTC().Format(time.RFC3339), commit, "--"}, paths...)
	out, err := gitIn(dir, args...)
	if err != nil {
		return nil, err
	}
	got := map[string][]string{}
	for _, chunk := range strings.Split(out, "\x1e") {
		lines := strings.Split(strings.TrimSpace(chunk), "\n")
		head := strings.Split(lines[0], "\x1f")
		if len(head) != 3 {
			continue
		}
		at, err := time.Parse(time.RFC3339, head[1])
		if err != nil || !at.After(since) {
			continue
		}
		n := prNum(head[2])
		if skipPR > 0 && n == strconv.Itoa(skipPR) {
			continue
		}
		line := head[0][:min(8, len(head[0]))] + " " + at.Format("2006-01-02")
		if n != "" {
			line += " #" + n
		}
		for _, p := range paths {
			if slices.ContainsFunc(lines[1:], func(f string) bool { return f == p || strings.HasPrefix(f, p+"/") }) && !slices.Contains(got[p], line) {
				got[p] = append(got[p], line)
			}
		}
	}
	return got, nil
}

// briefFacts は、fix と bundle の項目ごとに、依頼の文が名指すパスを、collect が取った課題の repo の既定の branch の
// commit で確かめた事実の行を返す（無ければ key が無い）。行は依頼書と --dry-run の出力に載る。
// 確かめられないとき（collect の記録にその repo の main が無い・checkout や commit を読めない）は、そのことを 1 行で書く
// （理由の中のセルの絶対パスは hidePaths で伏せる）。
func (l *ledger) briefFacts(items []item, commits map[string]string, memoryPath map[string]string) map[string][]string {
	facts := map[string][]string{}
	trees := map[string]repoTree{}
	troubles := map[string]string{}
	for _, it := range items {
		if d := it.decision(); d != "fix" && d != "bundle" {
			continue
		}
		paths := briefPaths(it.issueStr("brief"))
		if len(paths) == 0 {
			continue
		}
		repo := it.issueStr("repo")
		commit := commits[repo]
		cant := func(why string) {
			facts[it.key()] = []string{cantCheck(why)}
		}
		if commit == "" {
			cant("collect の記録に " + repo + " の main が無い")
			continue
		}
		dir, err := spawn.RepoPath(repo)
		if err != nil {
			cant(hidePaths(err, "", repo))
			continue
		}
		tree, read := trees[repo]
		if !read {
			if why, bad := troubles[repo]; bad {
				cant(why)
				continue
			}
			if tree, err = readTree(dir, commit); err != nil {
				troubles[repo] = hidePaths(err, dir, repo)
				cant(troubles[repo])
				continue
			}
			trees[repo] = tree
		}
		lines, present := tree.check(paths)
		// 後の変更を確かめられないときは、そのことを 1 行で書き、ほかの事実の行は残す
		at, label, pr, err := l.sourceTime(it, memoryPath)
		var later map[string][]string
		if err == nil && !at.IsZero() && len(present) > 0 {
			later, err = laterCommits(dir, commit, at, pr, present)
		}
		if err != nil {
			lines = append(lines, "- 出どころより後の変更は確かめられなかった（"+hidePaths(err, dir, repo)+"）")
		}
		for _, p := range present {
			cs := later[p]
			if len(cs) == 0 {
				continue
			}
			if len(cs) > briefFactsShown {
				cs = append(cs[:briefFactsShown], fmt.Sprintf("ほか %d 件", len(cs)-briefFactsShown))
			}
			lines = append(lines, "- "+label+"より後に変わった: "+p+"（"+strings.Join(cs, "、")+"）")
		}
		if len(lines) > 0 {
			facts[it.key()] = append([]string{factsHead(repo, commit)}, lines...)
		}
	}
	return facts
}

// factsHead は事実の行の頭の行。
func factsHead(repo, commit string) string {
	return fmt.Sprintf("apply が %s の既定の branch（%s）で確かめた、依頼の文が名指すパス（着手の前に実物と照らす）:", repo, short(commit))
}

// cantCheck は、名指すパスを確かめられなかったことを書く 1 行。
func cantCheck(why string) string {
	return fmt.Sprintf("apply は依頼の文が名指すパスを確かめられなかった（%s）。着手の前に実物と照らす", why)
}

// pathFactsWait は、PathFacts が 1 つの repo の既定の branch を取り直して木を読むのを待つ長さ。origin が応答しないと
// andon retro apply が flock を持ったまま止まるので切る（検査は短くする）。
var pathFactsWait = 60 * time.Second

// PathFacts は、repo の既定の branch を origin から取り直し（作業ツリーと手元の branch は動かさない）、その commit で paths を
// 確かめる関数を返す（andon retro apply が直す課題の依頼書に載せる。トリアージの briefFacts と同じ行）。関数は、無いパスの事実の
// 行と、照らせない名前（odd。NamedPaths が返すもの）ごとの行を頭の行つきで返し、名指したパスが全部在り odd も無ければ nil を返す。
// 既定の branch の commit を取れないか木を読めなければ、事実の行を足さず、理由の 1 行だけを返す（理由の中の clone の置き場は
// セルのパスなので「<repo> の clone」と書く）。同じ repo は 1 回だけ取り直す（返した関数が覚える）。出どころより後の変更は照らさない
// （振り返りのパターンは出どころの時刻を 1 つに持たない）。
func PathFacts() func(repo string, paths, odd []string) []string {
	seen := map[string]mainRead{}
	return func(repo string, paths, odd []string) []string {
		if repo == "" || len(paths)+len(odd) == 0 {
			return nil
		}
		r, ok := seen[repo]
		if !ok {
			r = readMain(repo)
			seen[repo] = r
		}
		if r.why != "" {
			return []string{cantCheck(r.why)}
		}
		lines, _ := r.tree.check(paths)
		for _, n := range odd {
			lines = append(lines, "- パスの形でないので照らしていない: "+visible(n))
		}
		if len(lines) == 0 {
			return nil
		}
		return append([]string{factsHead(repo, r.commit)}, lines...)
	}
}

// mainRead は、PathFacts が 1 つの repo について取り直した既定の branch の commit と木（取れなければ理由）。
type mainRead struct {
	commit string
	tree   repoTree
	why    string
}

// absPathRe は、誤りの文に出る絶対パス（git が見つけた置き場など）。パスの直後の : は文の区切りなので含めない。
var absPathRe = regexp.MustCompile(`(^|[\s（'"])/[^\s（）'"]*[^\s（）'":]`)

// hidePaths は、確かめられなかった理由の err を依頼書に載せる 1 行にする。依頼書にセルのパスを書かないために、repo の clone の
// 置き場 dir は「<repo> の clone」に、ほかの絶対パスは「<パス>」に置き換える。dir が分からなければ空で渡す。
func hidePaths(err error, dir, repo string) string {
	s := err.Error()
	if dir != "" {
		s = strings.ReplaceAll(s, dir, repo+" の clone")
	}
	return visible(absPathRe.ReplaceAllString(s, "${1}<パス>"))
}

// readMain は、repo の既定の branch を pathFactsWait の内で取り直し、その木を読む。
func readMain(repo string) mainRead {
	ctx, cancel := context.WithTimeout(context.Background(), pathFactsWait)
	defer cancel()
	dir, err := spawn.RepoPath(repo)
	if err != nil {
		return mainRead{why: hidePaths(err, "", repo)}
	}
	commit, err := latestMainCtx(ctx, repo)
	if err != nil {
		return mainRead{why: "既定の branch の commit を取れない: " + hidePaths(err, dir, repo)}
	}
	out, err := gitInCtx(ctx, dir, "ls-tree", "-r", "-t", "--name-only", "-z", commit)
	if err != nil {
		return mainRead{why: hidePaths(err, dir, repo)}
	}
	return mainRead{commit: commit, tree: parseTree(out)}
}

// short は、commit の先頭の 12 字。
func short(commit string) string { return commit[:min(12, len(commit))] }
