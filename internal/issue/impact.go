package issue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/gate"
	"andon/internal/ledger"
)

const exitNotMerged = 4

type notMerged struct{ state string }

func (n notMerged) Error() string { return "PR が MERGED でない（" + n.state + "）" }

func (c *ctx) impact(stdout io.Writer) error {
	repo := c.issue.Str("repo")
	if repo == "" {
		return fail("%s に repo が無い", c.id)
	}
	rep, err := c.previous()
	if err != nil {
		return err
	}
	if rep == nil || rep.PR == "" {
		return fail("%s の report.json に pr が無い", c.id)
	}
	var view struct {
		State       string `json:"state"`
		MergeCommit *struct {
			Oid string `json:"oid"`
		} `json:"mergeCommit"`
	}
	var errb bytes.Buffer
	cmd := exec.Command("gh", "pr", "view", rep.PR, "--json", "state,mergeCommit")
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil || json.Unmarshal(out, &view) != nil {
		return fail("PR を読めない: %s %s", rep.PR, strings.TrimSpace(errb.String()))
	}
	if view.State != "MERGED" {
		return notMerged{view.State}
	}
	if view.MergeCommit == nil || !contract.IsSHA(view.MergeCommit.Oid) {
		return fail("PR のマージの commit が読めない: %s", rep.PR)
	}
	sha := view.MergeCommit.Oid
	repoDir, err := repoDirOf(repo)
	if err != nil {
		return err
	}
	if _, err := git(repoDir, "fetch", "--quiet", "origin"); err != nil {
		return fail("origin を取り直せない: %v", err)
	}
	if _, err := git(repoDir, "cat-file", "-e", sha+"^{commit}"); err != nil {
		return fail("マージの commit %s が %s に無い", sha, repoDir)
	}
	owner, name, number, ok := contract.ParsePR(rep.PR)
	if !ok {
		return fail("report.json の pr が PR の URL でない: %s", rep.PR)
	}
	prFiles, err := gate.PRFiles(owner+"/"+name, number)
	if err != nil {
		return fail("PR のファイルの一覧が読めない: %s %v", rep.PR, err)
	}
	res := contract.Impact{Issue: c.id, PR: rep.PR, Sha: sha, Files: PRPaths(prFiles), Issues: []contract.ImpactIssue{}}
	table, _, err := gate.LoadTable(pkgHome(), delegate.Workspace())
	if err != nil {
		return fail("条件表が読めない: %v", err)
	}
	checks, err := mergedCheckPlaces(repoDir, repo, sha, prFiles)
	if err != nil {
		return err
	}
	// 仕組みが働く repo か（ADR-0068 決めたこと 5）。読めなければ働かない repo（false）。gh の上限のときは集めない（dispatcher が打ち直す）
	if res.ReserveUpdate, _, err = gate.RepoReserveUpdate(owner+"/"+name, table.Repos[repo].Merge); err != nil {
		return fail("ruleset が読めない（gh の上限）: %v", err)
	}
	tasks, err := c.l.List()
	if err != nil {
		return err
	}
	rows, cos := c.l.Log(), c.l.ChiefOfStaff()
	for _, t := range tasks {
		s := t.Str("status")
		if t.Str("id") == c.id || t.Str("repo") != repo || (s != "doing" && s != "review") || t.Str("branch") == "" ||
			(t.Str("parent") != "" && strings.HasSuffix(t.Str("profile"), "-review")) {
			continue
		}
		on, _, _ := ledger.Stacked(rows, t, cos) // 信じられる stacked_on だけを出す（担当が書いた値では積んだ課題にしない）
		res.Issues = append(res.Issues, c.impactOf(t, repoDir, sha, res.Files, checks, on))
	}
	_, err = stdout.Write(contract.Marshal(res))
	return err
}

// impactOf は1つの課題の事実を集める。checks はマージで変わった検査の置き場（mergedCheckPlaces）。
func (c *ctx) impactOf(t ledger.Issue, repoDir, sha string, merged, checks []string, stackedOn string) contract.ImpactIssue {
	id := t.Str("id")
	it := contract.ImpactIssue{Issue: id, Title: t.Str("title"), Status: t.Str("status"), Agent: t.Str("agent"), Branch: t.Str("branch"),
		ConflictFiles: []string{}, Overlap: []string{}, BriefRefs: []string{}, ChecksMoved: []string{}}
	if r, err := contract.ReadReport(filepath.Join(c.l.Library(id), "report.json")); err == nil {
		it.PR = r.PR
	}
	it.StackedOn = stackedOn

	if b, err := os.ReadFile(filepath.Join(c.l.Dir, "issues", id, "brief.md")); err == nil {
		it.BriefRefs = BriefRefs(string(b), merged)
	}
	head, err := git(repoDir, "rev-parse", "--verify", "--quiet", "refs/heads/"+it.Branch+"^{commit}")
	if err != nil || !contract.IsSHA(head) {
		it.Error = "branch " + it.Branch + " が読めない"
		return it
	}
	it.Head = head
	if _, err := git(repoDir, "merge-base", "--is-ancestor", sha, head); err == nil {
		it.Contains = true
		return it
	}
	// branch がマージの commit を含まない: マージで変わった検査の置き場は、この branch の checks に入っていない
	it.ChecksMoved = append([]string{}, checks...)
	base, err := git(repoDir, "merge-base", head, sha)
	if err != nil {
		it.Error = "マージの commit との merge-base が無い"
		return it
	}
	changed, err := git(repoDir, "diff", "--name-only", "--no-renames", base, head)
	if err != nil {
		it.Error = "branch の差分が読めない"
		return it
	}
	files := lines(changed)
	if wt := t.Path("worktree"); wt != "" {
		if _, err := os.Stat(wt); err != nil && !errors.Is(err, os.ErrNotExist) {
			it.Error = "worktree を確かめられない: " + wt
			return it
		} else if err == nil {
			dirty, err1 := git(wt, "diff", "--name-only", "--no-renames", "HEAD")
			untracked, err2 := git(wt, "ls-files", "--others", "--exclude-standard")
			if err1 != nil || err2 != nil {
				it.Error = "worktree の commit していない変更が読めない: " + wt
				return it
			}
			files = append(files, lines(dirty)...)
			files = append(files, lines(untracked)...)
		}
	}
	it.Overlap = Intersect(merged, files)
	conflict, cf, err := mergeTree(repoDir, head, sha)
	if err != nil {
		it.Error = err.Error()
		return it
	}
	it.Conflict, it.ConflictFiles = conflict, cf
	return it
}

func mergeTree(repoDir, head, sha string) (bool, []string, error) {
	cmd := exec.Command("git", "-C", repoDir, "merge-tree", "--write-tree", "--name-only", "--no-messages", head, sha)
	out, err := cmd.Output()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return false, []string{}, nil
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		ls := lines(string(out))
		if len(ls) > 0 {
			ls = ls[1:] // 1行目は木の oid
		}
		sort.Strings(ls)
		return true, Intersect(ls, ls), nil
	}
	return false, nil, fmt.Errorf("git merge-tree に失敗")
}

// mergedCheckPlaces は、マージで変わったファイルのうち検査の置き場に当たるものを返す（判定は gate.CheckPlaceFiles だけ。
// 条件表の strip_prefix を外し、rename の元も見る）。ファイルは REST の PR の一覧（全ページ。gate.PRFiles）に、マージの commit と
// その1番目の親の差分（rename の両側）を足す。gh pr view の files は 100 件で切れ、rename の元を持たないので使わない。
func mergedCheckPlaces(repoDir, repo, sha string, prFiles []gate.File) ([]string, error) {
	table, _, err := gate.LoadTable(pkgHome(), delegate.Workspace())
	if err != nil {
		return nil, fail("条件表が読めない: %v", err)
	}
	diff, err := git(repoDir, "diff", "--name-only", "--no-renames", sha+"^1", sha)
	if err != nil {
		return nil, fail("マージの commit %s の差分が読めない: %v", sha, err)
	}
	files := append([]gate.File{}, prFiles...)
	for _, f := range lines(diff) {
		files = append(files, gate.File{Path: f})
	}
	return gate.CheckPlaceFiles(table.Repos[repo], files), nil
}

// PRPaths は、PR のファイルの一覧（REST の全ページ。gate.PRFiles）の path と rename の元を、並べて重ねずに返す。
// gh pr view の files は 100 件で切れ、rename の元を持たないので使わない。rename の元を入れるのは、課題の branch の差分
// （--no-renames）が元の path で出るのと、依頼書が元の path を指すのとを、files[] から作る overlap・brief_refs が拾うため。
func PRPaths(files []gate.File) []string {
	out := []string{}
	for _, f := range files {
		for _, p := range []string{f.Path, f.PreviousPath} {
			if p != "" {
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return Intersect(out, out)
}

// BriefRefs は、files のうち依頼書の文に path そのものか、名前（base name）が出てくるものを返す（並びは files の順）。
func BriefRefs(brief string, files []string) []string {
	out := []string{}
	for _, f := range files {
		if strings.Contains(brief, f) || strings.Contains(brief, filepath.Base(f)) {
			out = append(out, f)
		}
	}
	return out
}

// Intersect は a と b の両方にあるものを、a の順に重ねずに返す。
func Intersect(a, b []string) []string {
	in := map[string]bool{}
	for _, x := range b {
		in[x] = true
	}
	out, seen := []string{}, map[string]bool{}
	for _, x := range a {
		if in[x] && !seen[x] {
			out = append(out, x)
			seen[x] = true
		}
	}
	return out
}

func lines(s string) []string {
	out := []string{}
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func repoDirOf(repo string) (string, error) {
	root := os.Getenv("GHQ_ROOT")
	if root == "" {
		out, err := exec.Command("ghq", "root").Output()
		if err != nil {
			return "", fail("GHQ_ROOT が無い")
		}
		root = strings.TrimSpace(string(out))
	}
	return filepath.Join(root, repo), nil
}
