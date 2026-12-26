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
	"slices"
	"strings"

	"andon/internal/agy"
	"andon/internal/contract"
	"andon/internal/fsglob"
	"andon/internal/gate"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

// worktreeHomes は finish が受ける置き場の根: 今の置き場と旧の置き場（1 バージョンだけ。ADR-0012 決めたこと 6）。
func worktreeHomes() []string {
	return []string{spawn.WorktreeHome(), spawn.LegacyWorktreeHome()}
}

// finish は端末と worktree を片付け、マージ済みなら branch を消し、kanban を done にする（仮設の yard task finish を移したもの）。
// kanban の worktree と branch が、andon issue start がこの課題に作るもの（spawn.WorktreePath: <セルの repo>/.worktrees/<repo 名>/<slug>-<id> と
// <slug>/<id>[-…]）と合うときだけ片付ける。合わなければ端末にも触らずに止まる（kanban の書き違いで別の課題の作業物を消さない）。
// 旧の置き場（~/.herdr/worktrees/<repo 名>/…。ADR-0012 決めたこと 6 の前に起きた課題）の値も対として受ける。
// レビュアーの子課題（parent がこの課題で profile が *-review）と、dispatcher が作った detached worktree
// （<置き場>/<repo 名>/<slug>-<id>-r<回>）も片付ける。
// マージしたかは確かめない（確かめてから打つのは打つ側。dispatcher は MERGED を見てから打つ）。
func (c *ctx) finish(stdout io.Writer) error { return c.finishAfter(stdout, false) }

// finishAfter は finish の本体。merged は、PR がマージされたと確かめてから片付ける道（settle の MERGED・dispatcher のマージ）で、
// 予約を確かめられなくても止まらない（ADR-0068 決めたこと 11）。
func (c *ctx) finishAfter(stdout io.Writer, merged bool) error {
	for _, cmd := range []string{"git", "hc"} {
		if _, err := exec.LookPath(cmd); err != nil {
			return fail("%s が無い", cmd)
		}
	}
	tasks, err := c.l.List()
	if err != nil {
		return err
	}
	ids := []string{c.id}
	for _, t := range tasks {
		if t.Str("parent") == c.id && strings.HasSuffix(t.Str("profile"), "-review") && t.Str("status") != "done" {
			ids = append(ids, t.Str("id"))
		}
	}
	slug, repo := c.l.Slug, c.issue.Str("repo")
	wt, branch := c.issue.Path("worktree"), c.issue.Str("branch")
	repoDir, cloneNote := "", ""
	var gd *spawn.GitDir
	if repo != "" {
		d, err := repoDirOf(repo)
		if err != nil {
			return err
		}
		repoDir = d
		// clone の git は、最初に確かめた置き場を開いたまま持って打つ（spawn.OpenGitDir）。git -C だけで打つと、置き場が repo でないとき
		// （途中で差し替わったときも）、外側の repo の branch と worktree の印を消す。clone を開けないのは、置き場が無いときと、
		// worktree も branch も無い課題（clone で片付けるものが無い）のときだけ許す（gd は nil で、git を打たない）
		var openErr error
		if gd, openErr = spawn.OpenGitDir(d); openErr == nil {
			defer gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
		} else {
			if _, err := os.Lstat(d); !errors.Is(err, os.ErrNotExist) && (wt != "" || branch != "") {
				return fail("%s の clone を確かめられないので片付けない（端末・worktree に触っていない）: %v", c.id, openErr)
			}
			if branch != "" {
				cloneNote = fmt.Sprintf(" clone の置き場 %s が無いので、branch %s が残っているかは見ていない", d, branch)
			}
		}
	}

	// dispatcher がマージした課題は、マージの巡で閉じられなかった前の head の gate の問いを、数える前に閉じ直す
	if head := c.mergedGateHead(); head != "" {
		var res contract.Merge
		c.closeStaleGateQuestions(head, &res)
		for _, l := range res.Log {
			fmt.Fprintln(stdout, "andon issue:", l)
		}
	}
	if err := c.closable(ids); err != nil {
		return err
	}

	if repo == "" && wt != "" {
		// 課題の置き場は repo の根でないので、上へ辿る git で読む
		top, err := exec.Command("git", "-C", filepath.Join(c.l.Dir, "issues", c.id), "rev-parse", "--show-toplevel").Output()
		if err == nil && strings.TrimSpace(string(top)) == wt {
			if _, err := c.l.Run("", "set", c.id, "worktree=", "branch="); err != nil {
				return err
			}
			wt, branch = "", ""
		}
	}
	own, detached := false, false
	if wt != "" {
		if repoDir == "" {
			return fail("%s に worktree があるが repo が無い", c.id)
		}
		if MainCheckout(gd, wt) {
			return fail("%s の worktree が repo の本体の checkout: %s（消さない。kanban の worktree・branch を確かめる）", c.id, wt)
		}
		want := ""
		for _, home := range worktreeHomes() {
			dir := filepath.Join(home, filepath.Base(repoDir))
			if p := c.issue.Str("parent"); p != "" && strings.HasSuffix(c.issue.Str("profile"), "-review") && branch == "" && reviewRound(wt, filepath.Join(dir, slug+"-"+p+"-r")) {
				want, detached = wt, true
				break
			}
			if p := filepath.Join(dir, slug+"-"+c.id); wt == p {
				want = p
				break
			}
		}
		if want == "" {
			want = spawn.WorktreePath(repoDir, slug, c.id)
		}
		if wt != want {
			return fail("%s の worktree が %s でない: %s", c.id, want, wt)
		}
		if fi, err := os.Lstat(wt); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			return fail("%s の worktree が symlink: %s", c.id, wt)
		}
	}
	if branch != "" {
		if repoDir == "" {
			return fail("%s に branch があるが repo が無い", c.id)
		}
		if branch != slug+"/"+c.id && !strings.HasPrefix(branch, slug+"/"+c.id+"-") {
			return fail("%s の branch が %s/%s- で始まらない: %s", c.id, slug, c.id, branch)
		}
	}
	if wt != "" {
		if _, err := os.Stat(wt); err == nil && detached {
			if !Pair(gd, wt, "detached") {
				return fail("%s は %s の detached worktree でない", wt, repoDir)
			}
			own = true
		} else if err == nil {
			if branch == "" {
				return fail("%s に worktree があるが branch が無い", c.id)
			}
			if !Pair(gd, wt, "branch refs/heads/"+branch) {
				return fail("%s は %s の worktree（branch %s）でない", wt, repoDir, branch)
			}
			own = true
			dirty, err := git(wt, "status", "--porcelain")
			if err != nil {
				return fail("worktree を読めない: %s", wt)
			}
			if dirty != "" {
				return fail("worktree に commit していない変更がある: %s", wt)
			}
		}
	}

	for _, t := range tasks {
		if t.Str("parent") != c.id || !strings.HasSuffix(t.Str("profile"), "-review") || t.Str("status") == "done" {
			continue
		}
		child := &ctx{l: c.l, id: t.Str("id"), issue: t}
		if err := child.finish(stdout); err != nil {
			return fail("レビュアーの課題 %s を片付けられない: %v", child.id, err)
		}
	}
	if repoDir != "" {
		var olds []string
		for _, home := range worktreeHomes() {
			m, err := fsglob.Glob(filepath.Join(home, filepath.Base(repoDir), slug+"-"+c.id+"-r*"))
			if err != nil {
				return fail("レビュアーの detached worktree の置き場を一覧できない: %v", err)
			}
			olds = append(olds, m...)
		}
		for _, p := range olds {
			if Pair(gd, p, "detached") && !MainCheckout(gd, p) {
				if _, err := gitAt(gd, "worktree", "remove", "--force", p); err != nil {
					return fail("レビュアーの detached worktree を消せない: %s", p)
				}
			}
		}
	}

	// マージせずにやめる課題の PR の予約を、何かを消す前に外す（ADR-0068 決めたこと 11。モデルの R24）。確かめられなければ止まり、
	// 片付けを途中まで進めない（done のあとは settle が PR を読まないので、残った予約で、やめた変更がマージされる）
	note, rerr := c.dropFinishedReservation()
	if rerr != nil {
		if !merged {
			return fail("%v。打ち直すか、外してから打つ", rerr)
		}
		note = fmt.Sprintf(" 予約を確かめられなかった（PR はマージ済み）: %v", rerr)
	}

	// 端末が残したプロセスを止める先の根: 課題の worktree（自分のものと確かめたときだけ）と課題のフォルダ
	roots := []string{filepath.Join(c.l.Dir, "issues", c.id)}
	if own {
		roots = append(roots, wt)
	}
	reaped, err := removeTerminals(slug, c.id, roots)
	if err != nil {
		return err
	}

	kept := cloneNote
	if repoDir != "" {
		if own {
			args := []string{"worktree", "remove", wt}
			if detached {
				args = []string{"worktree", "remove", "--force", wt}
			}
			if _, err := gitAt(gd, args...); err != nil {
				return fail("worktree を消せない: %s", wt)
			}
		}
		gitAt(gd, "worktree", "prune") //nolint:errcheck // prune は消えた worktree の印を掃くだけで、試すだけ
		if branch != "" {
			if _, err := gitAt(gd, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
				switch def := ledger.FetchDefaultBranchAt(gd); {
				case !own:
					kept = fmt.Sprintf(" branch %s は worktree と組で確かめられないので残した", branch)
				case def == "":
					kept = fmt.Sprintf(" branch %s は origin の既定の branch が分からないので残した", branch)
				default:
					if _, err := gitAt(gd, "merge-base", "--is-ancestor", "refs/heads/"+branch, "refs/remotes/origin/"+def); err == nil {
						kept = deleteBranch(gd, branch)
					} else if tip, why := c.mergedPRHead(gd, branch); tip != "" {
						// squash マージは branch の commit が main に入らない。MERGED の PR の head と先が同じなら作業は失われない。
						// 確かめた SHA を期待値にして消す（確かめたあとに branch が進んでいたら消えない）
						if branchCheckedOut(gd, branch) {
							kept = fmt.Sprintf(" branch %s はほかの worktree が使っているので残した", branch)
						} else if _, err := gitAt(gd, "update-ref", "-d", "refs/heads/"+branch, tip); err != nil {
							kept = fmt.Sprintf(" branch %s は確かめたあとに動いたので残した", branch)
						}
					} else {
						kept = fmt.Sprintf(" branch %s は origin/%s に入っていないので残した（%s）", branch, def, why)
					}
				}
			}
		}
	}
	kept += note + reaped
	// agy のレビュアーの作業フォルダを、agy の信頼の並びから除く（ADR-0070 決めたこと 28。並びが課題の数だけ伸びないように）。
	// 除けなくても片付けは止めない（残っても害は無い）
	if agyReviewer(c.issue) {
		home, err := os.UserHomeDir()
		if err == nil {
			_, err = agy.Untrust(home, agy.Workspaces(filepath.Join(c.l.Dir, "issues", c.id))...)
		}
		if err != nil {
			kept += fmt.Sprintf(" agy の信頼の並びから作業フォルダを除けなかった（片付けは続けた）: %v", err)
		}
	}
	if _, err := c.l.Run("", "done", c.id); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "andon issue: %s を片付けた（done）。%s\n", c.id, kept)
	return nil
}

func (c *ctx) closable(ids []string) error {
	held, err := c.unreceived(ids, nil)
	if err != nil {
		return err
	}
	if len(held) > 0 {
		return fail("%s は受け取られていない問いがあるので片付けない（端末・worktree に触っていない）: %s。問いを received にしてから打ち直す", c.id, strings.Join(held, "・"))
	}
	return nil
}

func (c *ctx) unreceived(ids []string, skip map[string]string) ([]string, error) {
	out, err := c.l.Run("", "questions", "--json")
	if err != nil {
		return nil, err
	}
	var all []struct {
		ID     string `json:"id"`
		N      int    `json:"n"`
		Status string `json:"status"`
		Broken string `json:"broken"`
	}
	if out != "" {
		if err := json.Unmarshal([]byte(out), &all); err != nil {
			return nil, fail("問いの一覧が読めない")
		}
	}
	var held []string
	for _, q := range all {
		id := ledger.CanonID(q.ID)
		if !slices.Contains(ids, id) {
			continue
		}
		switch {
		case q.Broken != "":
			held = append(held, fmt.Sprintf("%s（questions.yaml が読めない: %s）", id, q.Broken))
		case q.Status == "open" || q.Status == "answered":
			// skip は数えない問い（前の head の gate の問い。どの head か読めない問いは空の head で入る）
			if _, skipped := skip[fmt.Sprintf("%s#%d", id, q.N)]; !skipped {
				held = append(held, fmt.Sprintf("%s#%d（%s）", id, q.N, q.Status))
			}
		}
	}
	return held, nil
}

func (c *ctx) mergedPRHead(gd *spawn.GitDir, branch string) (string, string) {
	rep, err := c.previous()
	if err != nil || rep == nil || rep.PR == "" {
		return "", "report.json に pr が無い"
	}
	var view struct {
		State      string `json:"state"`
		HeadRefOid string `json:"headRefOid"`
	}
	out, err := exec.Command("gh", "pr", "view", rep.PR, "--json", "state,headRefOid").Output()
	if err != nil || json.Unmarshal(out, &view) != nil {
		return "", "PR を読めない"
	}
	if view.State != "MERGED" {
		return "", "PR が MERGED でない: " + view.State
	}
	tip, err := gitAt(gd, "rev-parse", "refs/heads/"+branch)
	if err != nil {
		return "", "branch の先を読めない"
	}
	if tip != view.HeadRefOid && !AncestorOfMerged(gd, tip, view.HeadRefOid) {
		return "", "PR の head のあとに commit が足されている"
	}
	return tip, ""
}

// AncestorOfMerged は、手元の branch の先 tip が、マージされた PR の head の祖先か（ADR-0068 決めたこと 8）。main を取り込んだあと
// 担当が branch の先を受けずに終わると、手元は PR の head より遅れるが、足された commit は無い。PR の head が手元に無ければ
// origin から取ってきてから見る（GitHub の側で作られた取り込みの commit）。取ってこられなければ祖先でないと読む（branch を残す）。
func AncestorOfMerged(gd *spawn.GitDir, tip, head string) bool {
	if !contract.IsSHA(tip) || !contract.IsSHA(head) {
		return false
	}
	if _, err := gitAt(gd, "cat-file", "-e", head+"^{commit}"); err != nil {
		if _, err := gitAt(gd, "fetch", "-q", "--no-tags", "origin", head); err != nil {
			return false
		}
	}
	_, err := gitAt(gd, "merge-base", "--is-ancestor", tip, head)
	return err == nil
}

// branchCheckedOut は branch をどれかの worktree が checkout しているか（git branch -D の保護と同じ。update-ref -d には無い）。
// 一覧が読めなければ使われているものとして扱う。
func branchCheckedOut(gd *spawn.GitDir, branch string) bool {
	out, err := gitAt(gd, "worktree", "list", "--porcelain")
	if err != nil {
		return true
	}
	for _, l := range strings.Split(out, "\n") {
		if l == "branch refs/heads/"+branch {
			return true
		}
	}
	return false
}

// MainCheckout は path が repo の本体の checkout（git worktree list の先頭）か。clone の gd と path の両方から見る
// （path が gd とは別の repo の本体のこともある）。シンボリックリンクは解いて比べる。
func MainCheckout(gd *spawn.GitDir, path string) bool {
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	want := real(path)
	list := []string{"worktree", "list", "--porcelain"}
	for _, read := range []func() (string, error){
		func() (string, error) { return gitAt(gd, list...) },
		func() (string, error) { return gitIn(want, list...) },
	} {
		out, err := read()
		if err != nil {
			continue
		}
		first, _, _ := strings.Cut(out, "\n")
		if m, ok := strings.CutPrefix(first, "worktree "); ok && real(m) == want {
			return true
		}
	}
	return false
}

func reviewRound(wt, prefix string) bool {
	n, ok := strings.CutPrefix(wt, prefix)
	if !ok || n == "" {
		return false
	}
	for _, r := range n {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Pair は path が clone の gd の worktree の一覧にあり、同じ項目に line（"branch refs/heads/…" か "detached"）があるか。
func Pair(gd *spawn.GitDir, path, line string) bool {
	out, err := gitAt(gd, "worktree", "list", "--porcelain")
	if err != nil {
		return false
	}
	for _, item := range strings.Split(out, "\n\n") {
		lines := strings.Split(item, "\n")
		w, b := false, false
		for _, l := range lines {
			w = w || l == "worktree "+path
			b = b || l == line
		}
		if w && b {
			return true
		}
	}
	return false
}

// removeTerminals は課題の端末を止めて消す。端末を止める前に全部の端末の HC_SCOPE を読み（生きている端末は pid の環境から
// 読んでラベルに控え、控えられなければ止めずに戻る。終わった端末は、起動のときか前の finish が控えたラベルから読む。resume が替えた前の世代の端末も、終わった端末として引く）、止めたあと消す前に、端末が残したプロセス
// （切り離した開発サーバーなど）を止める（reap.go）。hc kill が途中で落ちても、読めた印のプロセスは止めてから戻る。
// 止めたあと落ちて打ち直したときは、終わった端末のラベルから印を読み直す。印を読めない端末は、読めなかったと出力に書く。返すのは片付けの出力に足す文。
func removeTerminals(slug, id string, roots []string) (string, error) {
	terms, err := spawn.IssueTerminals(slug, id, true)
	if err != nil {
		return "", fail("%v", err)
	}
	// どの端末も止める前に全部の端末の印を読む。読めない端末（hc get が落ちる・返事が読めない）は、空と読まずに出力に書き、
	// 片付けは続ける（課題は done になり、残しても打ち直す者がいない）
	read := make([]spawn.Scopes, len(terms))
	var unreadNote []string
	for i, t := range terms {
		r, err := spawn.ReadScopes(t.Address, t.State == "live")
		if err != nil {
			unreadNote = append(unreadNote, err.Error())
		}
		read[i] = r
	}
	// 生きている端末の印は、どの端末も止める前にラベルに控える。控えられなければ止めずに戻る（止めたあと落ちると、
	// 打ち直しで終わった端末の印を読めず、端末が残したプロセスを止められない）
	for i, t := range terms {
		if t.State == "live" {
			if err := read[i].Label(t.Address); err != nil {
				return "", fail("hc label %s に失敗（端末の印を控えられないので、端末を止めずに戻る）", t.Address)
			}
		}
	}
	// 止める先は、止めた端末と、もう生きていない端末の印だけ（hc kill が落ちた端末とその後ろの端末の program は止めない）
	var scopes []termScope
	var killErr error
	for i, t := range terms {
		if t.State == "live" {
			if err := exec.Command("hc", "kill", t.Address).Run(); err != nil {
				killErr = fail("hc kill %s に失敗", t.Address)
				break
			}
		}
		for _, sc := range read[i].List {
			scopes = append(scopes, termScope{t.Address, sc})
		}
	}
	note := reapNote(reapScopes(scopes, roots))
	if len(unreadNote) > 0 {
		note += " 端末の印を読めなかった（" + strings.Join(unreadNote, "、") + "）。その端末が残したプロセスは止めていない。"
	}
	if killErr != nil {
		return note, killErr
	}
	for _, t := range terms {
		if err := exec.Command("hc", "rm", t.Address).Run(); err != nil {
			return note, fail("hc rm %s に失敗", t.Address)
		}
	}
	return note, nil
}

func defaultBranch(repoDir string) string { return ledger.FetchDefaultBranch(repoDir) }

func deleteBranch(gd *spawn.GitDir, branch string) string {
	if _, err := gitAt(gd, "branch", "-D", branch); err != nil {
		return fmt.Sprintf(" branch %s は消せなかったので残した（%v）", branch, err)
	}
	return ""
}

// git は担当の worktree dir で git を打ち、stdout を返す（前後の空白を除く）。dir の .git が消えていれば、外側の repo を読まずに誤りを返す
// （spawn.WorktreeCommand）。clone の置き場で打つなら、確かめて開いた gitAt で打つ。origin に届く呼び出し（fetch・ls-remote・push）が SSH の origin の clone でも
// 通るように、どの呼び出しにも github.com の SSH の URL の書き換えを渡す（セルに SSH 鍵は無い）。
func git(dir string, args ...string) (string, error) {
	c := spawn.OriginCommand(func(a ...string) *exec.Cmd { return spawn.WorktreeCommand(dir, a...) }, args...)
	var errb bytes.Buffer
	c.Stderr = &errb
	out, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v %s", args[0], err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// gitAt は、確かめて開いた置き場 gd で git を打ち、stdout を返す（前後の空白を除く）。書き換えは git と同じ。gd が nil（clone の
// 置き場が無い）なら、打たずに誤りを返す。
func gitAt(gd *spawn.GitDir, args ...string) (string, error) {
	if gd == nil {
		return "", errors.New("clone の置き場が無い")
	}
	return gd.OriginOutput(args...)
}

// gitIn は、置き場 dir（worktree など）を確かめて開き、git を 1 回打つ。dir が repo でなければ、外側の repo を読まずに誤りを返す。
func gitIn(dir string, args ...string) (string, error) {
	gd, err := spawn.OpenGitDir(dir)
	if err != nil {
		return "", err
	}
	defer gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
	return gitAt(gd, args...)
}

// dropFinishedReservation は、片付ける課題の PR に予約が残っていれば外し、予約の控えを消す（ADR-0068 決めたこと 11）。マージせずに
// やめた課題の PR に予約が残ると、片付けたあとは dispatcher がその PR を読まないので、外す機会が無い。マージされた PR には予約が無いので、
// 読むだけで外さない。読めない・外せなくても片付けは止めず、手で外す文を片付けの行に添える。
func (c *ctx) dropFinishedReservation() (string, error) {
	note := ""
	if err := os.Remove(c.reservedPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		note = fmt.Sprintf(" 予約の控え %s を消せなかった（%v）", c.reservedPath(), err)
	}
	rep, err := c.previous()
	if err != nil || rep == nil || rep.PR == "" {
		return note, nil
	}
	owner, name, number, ok := contract.ParsePR(rep.PR)
	if !ok || "github.com/"+owner+"/"+name != c.issue.Str("repo") {
		return note, nil
	}
	dropped, err := gate.DropReservation(owner+"/"+name, number)
	switch {
	case err != nil:
		return note, fmt.Errorf("PR %s の予約を確かめられない（残っていれば gh pr merge %s --repo %s/%s --disable-auto で外す）: %s", rep.PR, number, owner, name, firstLine(err.Error()))
	case dropped:
		return note + fmt.Sprintf(" PR %s の予約を外した", rep.PR), nil
	}
	return note, nil
}

// agyReviewer は、課題がレビュアーの課題で、agy で起動したことがあるか。今の profile が agy のものか、使用量の上限で
// 付け替えた課題（キー fallback。値は「<元の profile> → <先の profile>（…）」）の元の profile が agy のもの。付け替えたあとの
// profile だけを見ると、agy で起動して信頼の並びに足したフォルダを除き漏らす。
func agyReviewer(t ledger.Issue) bool {
	if !strings.HasSuffix(t.Str("profile"), "-review") {
		return false
	}
	if ledger.Brand(t.Str("profile")) == agy.Brand {
		return true
	}
	from, _, ok := strings.Cut(t.Str("fallback"), " ")
	return ok && ledger.Brand(from) == agy.Brand
}
