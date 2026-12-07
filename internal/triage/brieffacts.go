package triage

import (
	"fmt"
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

// pathRunRe は、依頼の文からパスの候補を切り出す字の並び（: と # は行番号と節の印を切るために含める）。
var pathRunRe = regexp.MustCompile(`[A-Za-z0-9_.~$*?{}\[\]:@#/+-]+`)

// briefPaths は、依頼の文が名指すパスの形の語を、出た順に重ねずに返す。
// URL・絶対パス・ホームや変数や glob を含む語・/ を含まない語は、repo の中のパスとして照らせないので除く。
// 行番号（:12）と節の印（#…）と、末尾の /、.、/... は落とし、先頭の ./ も落とす。
func briefPaths(text string) []string {
	var got []string
	for _, tok := range pathRunRe.FindAllString(text, -1) {
		if strings.Contains(tok, "://") {
			continue
		}
		if i := strings.IndexAny(tok, ":#"); i >= 0 {
			tok = tok[:i]
		}
		if strings.ContainsAny(tok, "~$*?{}[]@") {
			continue
		}
		tok = strings.TrimSuffix(tok, "/...")
		tok = strings.TrimRight(tok, "/.")
		for strings.HasPrefix(tok, "./") {
			tok = tok[2:]
		}
		if !strings.Contains(tok, "/") || strings.HasPrefix(tok, "/") || slices.ContainsFunc(strings.Split(tok, "/"), func(s string) bool {
			return s == "" || s == "." || s == ".."
		}) {
			continue
		}
		if !slices.Contains(got, tok) {
			got = append(got, tok)
		}
	}
	return got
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
	return t, nil
}

// sourceTime は、出どころの項目が書かれた時刻と、その言い方と、出どころの課題自身の PR の番号（無ければ 0）を返す。
// kanban の課題の行は報告（report.md）を最後に書いた時刻、memory はファイルの時刻。時刻が無い出どころ（担当の無い
// 課題・オーナーの判断待ち・信号）は、ゼロの時刻を返し、あとの commit を照らさない。
func (l *ledger) sourceTime(it item, memoryPath map[string]string) (time.Time, string, int) {
	from := it.keyPart(1)
	switch it.keyPart(2) {
	case "signal", "issue", "person":
		return time.Time{}, "", 0
	case "memory":
		p := memoryPath[it.key()]
		if p == "" {
			return time.Time{}, "", 0
		}
		st, err := os.Stat(p)
		if err != nil {
			return time.Time{}, "", 0
		}
		at := st.ModTime().UTC()
		return at, fmt.Sprintf("出どころの memory %s（%s）", filepath.Base(p), at.Format(time.RFC3339)), 0
	}
	if !idRe.MatchString(from) {
		return time.Time{}, "", 0
	}
	st, err := os.Stat(filepath.Join(l.dir, "issues", from, "report.md"))
	if err != nil {
		return time.Time{}, "", 0
	}
	at := st.ModTime().UTC()
	pr := 0
	// 出どころの課題自身の PR は、報告のあとにマージされて名指したファイルを変えるのがふつうなので数えない
	if r, err := contract.ReadReport(filepath.Join(l.dir, "issues", from, "library", "report.json")); err == nil {
		if _, _, n, ok := contract.ParsePR(r.PR); ok {
			pr, _ = strconv.Atoi(n) // ParsePR が数字だけを切り出すので読めないことは無い
		}
	}
	return at, fmt.Sprintf("出どころ %s の報告（%s）", from, at.Format(time.RFC3339)), pr
}

// laterCommits は、commit から辿れる commit のうち、since より後に作られ、paths のどれかを変えたものを、パスごとに
// 「<短い hash> <日付> <タイトル>」の行で返す。タイトルの末尾が (#skipPR) の commit（出どころの課題自身の PR）は数えない。
func laterCommits(dir, commit string, since time.Time, skipPR int, paths []string) (map[string][]string, error) {
	args := append([]string{"log", "--no-renames", "--name-only", "--format=%x1e%H%x1f%cI%x1f%s",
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
		if skipPR > 0 && strings.HasSuffix(head[2], fmt.Sprintf("(#%d)", skipPR)) {
			continue
		}
		line := head[0][:min(8, len(head[0]))] + " " + at.Format("2006-01-02") + " " + head[2]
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
// 確かめられないとき（collect の記録にその repo の main が無い・checkout や commit を読めない）は、そのことを 1 行で書く。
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
			facts[it.key()] = []string{fmt.Sprintf("apply は依頼の文が名指すパスを確かめられなかった（%s）。着手の前に実物と照らす", why)}
		}
		if commit == "" {
			cant("collect の記録に " + repo + " の main が無い")
			continue
		}
		dir, err := spawn.RepoPath(repo)
		if err != nil {
			cant(err.Error())
			continue
		}
		tree, read := trees[repo]
		if !read {
			if why, bad := troubles[repo]; bad {
				cant(why)
				continue
			}
			if tree, err = readTree(dir, commit); err != nil {
				troubles[repo] = visible(err.Error())
				cant(troubles[repo])
				continue
			}
			trees[repo] = tree
		}
		var lines, present []string
		for _, p := range paths {
			switch {
			case tree.have[p]:
				present = append(present, p)
			case tree.top[strings.Split(p, "/")[0]]:
				lines = append(lines, "- 無い: "+p)
			default:
				var near []string
				for _, e := range tree.list {
					if strings.HasSuffix(e, "/"+p) {
						near = append(near, e)
					}
				}
				if len(near) > 0 {
					if len(near) > briefFactsShown {
						near = append(near[:briefFactsShown], fmt.Sprintf("ほか %d 件", len(near)-briefFactsShown))
					}
					lines = append(lines, "- 根からは無い: "+p+"（同じ名前で終わるパス: "+strings.Join(near, "、")+"）")
				}
			}
		}
		if at, label, pr := l.sourceTime(it, memoryPath); !at.IsZero() && len(present) > 0 {
			later, err := laterCommits(dir, commit, at, pr, present)
			if err != nil {
				cant(visible(err.Error()))
				continue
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
		}
		if len(lines) > 0 {
			head := fmt.Sprintf("apply が %s の既定の branch（%s）で確かめた、依頼の文が名指すパス（着手の前に実物と照らす）:", repo, commit[:min(12, len(commit))])
			facts[it.key()] = append([]string{head}, lines...)
		}
	}
	return facts
}
