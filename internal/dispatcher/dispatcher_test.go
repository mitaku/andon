package dispatcher

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger"
)

func TestRetry(t *testing.T) {
	for _, c := range []struct {
		name    string
		prev    Reviewer
		seen    bool
		limit   int
		row     int
		trusted bool
		redo    bool
		want    bool
	}{
		{"初めて", Reviewer{}, false, 2, 5, true, false, true},
		{"起動した（二重に起動しない）", Reviewer{Started: true, Row: 5}, true, 2, 5, true, false, false},
		{"起動した回を同じ commit で頼み直した（二重に起動しない）", Reviewer{Started: true, Row: 5}, true, 2, 9, true, false, false},
		{"起動しそこねた（続きから）", Reviewer{Failed: "fetch", ReviewerIssue: "D-2", Row: 5}, true, 2, 5, true, false, true},
		{"設定で起動しない", Reviewer{Skipped: "review が on でない", Row: 5}, true, 5, 5, true, false, false},
		{"起動しなかった回を同じ commit で頼み直した", Reviewer{Skipped: "review が on でない", Row: 5}, true, 5, 9, true, false, true},
		{"前のバージョンの控え（初めて見た kanban で控えただけ）", Reviewer{Skipped: "初めて見た kanban"}, true, 2, 5, true, false, true},
		{"上限を超えた・上限そのまま", Reviewer{Skipped: "追加の回", OverLimit: 1, Row: 5}, true, 1, 5, true, false, false},
		{"上限を超えた・上限が上がった", Reviewer{Skipped: "追加の回", OverLimit: 1, Row: 5}, true, 2, 5, true, false, true},
		{"照合で見送った・照合が外れたまま", Reviewer{Skipped: "最後に書いたのが Chief of Staff でない", Untrusted: true, Row: 5}, true, 2, 5, false, false, false},
		{"上限を超えた・照合が外れた（1回だけ拾い直し、照合の外れを控えて知らせる）", Reviewer{Skipped: "追加の回", OverLimit: 1, Row: 5}, true, 2, 5, false, false, true},
		{"上限を超えた・照合の外れを控えたあと照合が外れたまま（拾い直さない）", Reviewer{Skipped: "最後に書いたのが Chief of Staff でない", Untrusted: true, Row: 5}, true, 2, 5, false, false, false},
		{"照合で見送った・Chief of Staff が書き直して照合が戻った", Reviewer{Skipped: "最後に書いたのが Chief of Staff でない", Untrusted: true, Row: 5}, true, 2, 5, true, false, true},
		{"照合の外の理由で見送った（照合が合っていても拾い直さない）", Reviewer{Skipped: "report.json に pr が無い", Row: 5}, true, 2, 5, true, false, false},
		{"起動した回は照合が戻っても二重に起動しない", Reviewer{Started: true, Untrusted: true, Row: 5}, true, 2, 5, true, false, false},
		{"起動した回が結果を残さずに返った・まだ頼み直していない", Reviewer{Started: true, ReviewerIssue: "D-1-r1", Row: 5}, true, 2, 5, true, true, false},
		{"起動した回が結果を残さずに返った・同じ commit で頼み直した（起動し直す）", Reviewer{Started: true, ReviewerIssue: "D-1-r1", Row: 5}, true, 2, 9, true, true, true},
	} {
		var keys *ReviewKeys
		if c.trusted {
			keys = &ReviewKeys{review: "on", reviewer: "codex-review", rounds: c.limit}
		}
		if got := Retry(c.prev, c.seen, c.row, keys, c.redo); got != c.want {
			t.Errorf("%s: Retry = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAdopt(t *testing.T) {
	const c1, c2 = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	briefs := map[string]string{
		"D-2": "対象: worktree `x`（detached）。commit " + c1 + "。差分は",
		"D-3": "対象: worktree `y`（detached）。commit " + c2 + "。差分は",
	}
	brief := func(rev string) (string, error) {
		if rev == "D-3-unread" {
			return "", os.ErrPermission
		}
		return briefs[rev], nil
	}
	tasks := []ledger.Issue{
		{"id": "D-1", "status": "doing", "profile": "claude"},
		{"id": "D-2", "status": "done", "profile": "codex-review", "parent": "D-1", "agent": "t9"},
		{"id": "D-3", "status": "todo", "profile": "codex-review", "parent": "D-1"},
		{"id": "D-4", "status": "doing", "profile": "claude", "parent": "D-1"},
	}
	none := func(string) (string, int, bool) { return "", 0, false }
	kept := func(string) bool { return false }
	if _, ok, _ := Adopt(tasks, "D-1", "3333333333333333333333333333333333333333", 1, brief, none, kept); ok {
		t.Error("子課題の無い commit を引き継いだ（起動しに行かない）")
	}
	if r, ok, _ := Adopt(tasks, "D-1", c1, 1, brief, none, kept); !ok || !r.Started || r.ReviewerIssue != "D-2" || r.Address != "t9" {
		t.Errorf("受けた子課題: %+v %v（もう受けているはず）", r, ok)
	}
	if r, ok, _ := Adopt(tasks, "D-1", c2, 1, brief, none, kept); !ok || r.Started || r.ReviewerIssue != "D-3" || r.Address != "" {
		t.Errorf("todo で端末も無い子課題: %+v %v（起動するところから続けるはず）", r, ok)
	}
	asked := ""
	fresh := func(rev string) (string, int, bool) { asked = rev; return "t12", 0, true }
	if r, ok, _ := Adopt(tasks, "D-1", c2, 1, brief, fresh, kept); !ok || r.Started || r.Address != "t12" || asked != "D-3" {
		t.Errorf("todo で端末が live（まだ何も受けていない）: %+v %v %q（address を引き継ぎ、最初のメッセージから）", r, ok, asked)
	}
	busy := func(string) (string, int, bool) { return "t12", 2, true }
	if r, ok, _ := Adopt(tasks, "D-1", c2, 1, brief, busy, kept); !ok || !r.Started || r.Address != "t12" {
		t.Errorf("todo で端末が live（もう受けている）: %+v %v（二重に送らないはず）", r, ok)
	}
	if _, ok, _ := Adopt(tasks, "D-9", c1, 1, brief, none, kept); ok {
		t.Error("ほかの課題の子を引き継いだ")
	}
	// 子課題の依頼書が読めなければ、引き継がず誤りを返す（呼び手は起動しない）。ほかの課題の子と担当の子の依頼書は読まない
	unread := func(rev string) (string, error) {
		if rev == "D-3" {
			rev = "D-3-unread"
		}
		return brief(rev)
	}
	if r, ok, err := Adopt(tasks, "D-1", c2, 1, unread, none, kept); ok || err == nil || !strings.Contains(err.Error(), "D-3 の依頼書が読めない") {
		t.Errorf("読めない依頼書の子課題: %+v %v %v（引き継がず誤りを返すはず）", r, ok, err)
	}
	if _, ok, err := Adopt(tasks, "D-9", c2, 1, unread, none, kept); ok || err != nil {
		t.Errorf("ほかの課題の子の依頼書を読んだ: %v %v", ok, err)
	}
}

func TestAdoptSkipsReturnedEmpty(t *testing.T) {
	const c1 = "1111111111111111111111111111111111111111"
	brief := func(string) (string, error) {
		return "対象: worktree `x`（detached）。commit " + c1 + "。差分は", nil
	}
	none := func(string) (string, int, bool) { return "", 0, false }
	empty := func(rev string) bool { return rev == "D-1-r1" }
	tasks := []ledger.Issue{
		{"id": "D-1", "status": "doing", "profile": "claude"},
		{"id": "D-1-r1", "status": "done", "profile": "codex-review", "parent": "D-1", "agent": "t9"},
	}
	if r, ok, _ := Adopt(tasks, "D-1", c1, 2, brief, none, empty); ok {
		t.Errorf("結果を残さずに返った前の回の子課題を引き継いだ（起動し直さない）: %+v", r)
	}
	if r, ok, _ := Adopt(tasks, "D-1", c1, 1, brief, none, empty); !ok || !r.Started || r.ReviewerIssue != "D-1-r1" {
		t.Errorf("同じ回の review_request で子課題を引き継がない: %+v %v", r, ok)
	}
	tasks = append(tasks, ledger.Issue{"id": "D-1-r2", "status": "todo", "profile": "codex-review", "parent": "D-1"})
	if r, ok, _ := Adopt(tasks, "D-1", c1, 2, brief, none, empty); !ok || r.Started || r.ReviewerIssue != "D-1-r2" {
		t.Errorf("起動し直しかけた回の子課題（todo）を引き継がない: %+v %v", r, ok)
	}
}

func TestLastReport(t *testing.T) {
	rows := []ledger.Row{
		{ID: "D-1", Change: map[string]any{"report": "write"}},
		{ID: "D-2", Change: map[string]any{"report": "write"}},
		{ID: "D-1", Change: map[string]any{"status": "doing"}},
		{ID: "D-1", Change: map[string]any{"report": "write"}},
	}
	if got := lastReport(rows, "D-1"); got != 4 {
		t.Errorf("D-1: %d", got)
	}
	if got := lastReport(rows, "D-9"); got != 0 {
		t.Errorf("D-9: %d", got)
	}
}

func TestStatePushReplacesSameEvent(t *testing.T) {
	s := &State{Pending: []Notification{}}
	s.Push(Notification{Issue: "D-1", Kind: "gate", Detail: contract.GateDetail{Decision: "fix"}})
	s.Push(Notification{Issue: "D-2", Kind: "gate"})
	s.Push(Notification{Issue: "D-1", Kind: "review-requested"})
	s.Push(Notification{Issue: "D-1", Kind: "gate", Detail: contract.GateDetail{Decision: "approve"}})
	if len(s.Pending) != 3 {
		t.Fatalf("len = %d, want 3: %+v", len(s.Pending), s.Pending)
	}
	last := s.Pending[2]
	if last.Issue != "D-1" || last.Kind != "gate" || jsonDetail(last.Detail)["decision"] != "approve" {
		t.Errorf("同じ task と kind が新しい1件に置き換わっていない: %+v", s.Pending)
	}
}

func TestStateLoadSave(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	st, first, err := LoadState("demo")
	if err != nil || !first || st.Reviewers == nil || st.Pending == nil {
		t.Fatalf("初めて: first=%v err=%v st=%+v", first, err, st)
	}
	st.Reviewers["D-1@abc"] = Reviewer{Issue: "D-1", Commit: "abc", Failed: "fetch", Attempts: 1, ReviewerIssue: "D-2", Address: "t9"}
	if err := st.Save("demo"); err != nil {
		t.Fatal(err)
	}
	back, first, err := LoadState("demo")
	if err != nil || first {
		t.Fatalf("2回目: first=%v err=%v", first, err)
	}
	if r := back.Reviewers["D-1@abc"]; r.Failed != "fetch" || r.Attempts != 1 || r.Address != "t9" || r.Started {
		t.Errorf("控えが戻らない: %+v", r)
	}
	if _, err := os.Stat(StatePath("demo") + ".tmp"); err == nil {
		t.Error("書きかけの .tmp が残った")
	}
	os.WriteFile(StatePath("demo"), []byte("{"), 0o644)
	if _, _, err := LoadState("demo"); err == nil {
		t.Error("壊れた控えを読めたことにした")
	}
}

func TestReviewerBriefAddressesTheWorker(t *testing.T) {
	l := ledger.At(filepath.Join(t.TempDir(), "demo"))
	prev := strings.Repeat("a", 40)
	rep := &contract.Report{PR: "https://github.com/example/app/pull/7",
		ReviewRequest: &contract.ReviewRequest{Round: 2, Limit: 2, Commit: strings.Repeat("b", 40), Previous: &prev, Reviewer: "codex-review"}}
	task := ledger.Issue{"id": "D-1", "agent": "t7"}
	b := reviewerBrief(l, task, rep, Reviewer{Issue: "D-1", Round: 2, Worktree: "/w/demo-D-1-r2"}, span{}, "example/app", "7", "")
	for _, want := range []string{
		"hc send t7 ", "Chief of Staff・dispatcher へは送らない", "宛先はこの1つだけ",
		"`" + filepath.Join(l.Dir, "issues", "D-1-r2", "library", "findings.json") + "`",
		// 正しさは worker skill §2 の3つの観点を名指しする
		"2. 正しさ: 並行性・失敗の波及・境界・前のバージョンの形・落ちたあとの起き直し\n",
		"screen_paths", "画像の添付が無い",
		// repo の REVIEW.md の観点は、依頼書が指さないとレビュアーに届かない
		"対象の worktree の root に `REVIEW.md` があれば先に読み", "commit " + strings.Repeat("b", 40), "git diff " + prev + ".." + strings.Repeat("b", 40), "/w/demo-D-1-r2",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("依頼書に %q が無い:\n%s", want, b)
		}
	}
	if b2 := reviewerBrief(l, ledger.Issue{"id": "D-1"}, rep, Reviewer{Issue: "D-1", Round: 2}, span{}, "example/app", "7", ""); strings.Contains(b2, "hc send") || !strings.Contains(b2, "（まだ無い）") {
		t.Errorf("担当がいないのに宛先を書いた:\n%s", b2)
	}
}

// ADR-0085 決めたこと 7: レビュアーの依頼書は findings.json の任意の欄 text と checked を並べ、外の人が読む文で書かせる。
// contract.ReadFindings は空の text・空の checked・空の行を断る（gate はレビューが無いと読む）ので、依頼書は空を書かず欄ごと省くと言う。
func TestReviewerBriefAsksArtifactFields(t *testing.T) {
	l := ledger.At(filepath.Join(t.TempDir(), "demo"))
	rep := &contract.Report{PR: "https://github.com/example/app/pull/7",
		ReviewRequest: &contract.ReviewRequest{Round: 1, Limit: 2, Commit: strings.Repeat("b", 40), Reviewer: "codex-review"}}
	b := reviewerBrief(l, ledger.Issue{"id": "D-1", "agent": "t7"}, rep, Reviewer{Issue: "D-1", Round: 1, Worktree: "/w/demo-D-1-r1"}, span{}, "example/app", "7", "")
	for _, want := range []string{
		`"text": "<起きる条件と結果。1〜3 文>"`, `"checked": ["<この回に確かめたこと。1 行に 1 つ>"]`,
		"text と checked は任意で gate は読まず、PR の Artifacts の「レビュー」が外へ出すので、セルの外の人が読む文で書く",
		"空の文字列・空の並び・空の行は書かず、欄ごと省く",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("依頼書に %q が無い:\n%s", want, b)
		}
	}
	// 依頼書の例の空でない形は読めて、空の形は断られる（依頼書が空を書かせない理由）
	dir := t.TempDir()
	for _, c := range []struct {
		body string
		ok   bool
	}{
		{`{"commit":"` + strings.Repeat("b", 40) + `","findings":[{"severity":"major","file":"a.go","line":1,"text":"x"}],"checked":["y"]}`, true},
		{`{"commit":"` + strings.Repeat("b", 40) + `","findings":[],"checked":[]}`, false},
		{`{"commit":"` + strings.Repeat("b", 40) + `","findings":[{"severity":"major","file":"a.go","line":1,"text":""}]}`, false},
	} {
		p := filepath.Join(dir, "findings.json")
		os.WriteFile(p, []byte(c.body), 0o644)
		if _, err := contract.ReadFindings(p); (err == nil) != c.ok {
			t.Errorf("%s: 読めたか %v、期待 %v（%v）", c.body, err == nil, c.ok, err)
		}
	}
}

func TestFirstReviewBriefStartsAtMergeBase(t *testing.T) {
	pr, head := "https://github.com/example/app/pull/7", strings.Repeat("b", 40)
	rep := &contract.Report{PR: pr, ReviewRequest: &contract.ReviewRequest{Round: 1, Limit: 2, Commit: head, Reviewer: "codex-review"}}
	l := ledger.At(filepath.Join(t.TempDir(), "demo"))
	brief := func() string {
		return reviewerBrief(l, ledger.Issue{"id": "D-1", "agent": "t7"}, rep, Reviewer{Issue: "D-1", Round: 1, Worktree: "/w/demo-D-1-r1"}, span{}, "example/app", "7", "")
	}
	has := func(name, text, commit, pr string) {
		t.Helper()
		for _, want := range []string{
			"起点は merge-base: `git diff <baseRefOid>..." + commit + "`（点3つ",
			"main の先頭（baseRefOid）との2点の差分 `git diff <baseRefOid>.." + commit + "` は使わない",
			"指摘する file が PR の差分にあるかを `gh pr diff " + pr + " --name-only` で確かめる",
			// --name-only は rename の新しいパスしか出さない。元のパスの削除は PR のもの
			"`gh pr diff` の `rename from` のパスも PR の差分に数える",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s に %q が無い:\n%s", name, want, text)
			}
		}
	}
	first := brief()
	has("1回目の依頼書", first, head, pr)
	if !strings.Contains(first, "`gh pr view "+pr+" --json baseRefOid -q .baseRefOid`") {
		t.Errorf("1回目の依頼書に baseRefOid の取り方が無い:\n%s", first)
	}
	// 見るのはその節だけ（レビュアーは reviewer skill に従い、差分の読み方は §2 にある）
	for _, s := range []struct{ skill, from, to string }{
		{"independent-review", "\n## 4. ", "\n## 5. "},
		{"reviewer", "\n## 2. ", "\n## 3. "},
	} {
		body, err := os.ReadFile(filepath.Join("..", "..", "package", "skills", s.skill, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		_, section, found := strings.Cut(string(body), s.from)
		section, _, closed := strings.Cut(section, s.to)
		if !found || !closed {
			t.Fatalf("skill %s に節 %q〜%q が無い", s.skill, s.from, s.to)
		}
		has("skill "+s.skill, section, "<commit>", "<PR>")
	}

	prev := strings.Repeat("a", 40)
	rep.ReviewRequest.Round, rep.ReviewRequest.Previous = 2, &prev
	if b := brief(); strings.Contains(b, "<baseRefOid>") {
		t.Errorf("再レビューの依頼書に1回目の範囲を書いた:\n%s", b)
	}
}

func TestReviewSpanAcrossRebase(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	git := func(args ...string) string {
		t.Helper()
		out, _, err := run("", []string{"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@example.com", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@example.com"}, "git", append([]string{"-C", dir}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "main")
	write("pr.txt", "one\n")
	git("add", ".")
	git("commit", "-q", "-m", "base")
	oldBase := git("rev-parse", "HEAD")
	git("switch", "-q", "-c", "work")
	write("pr.txt", "one\ntwo\n")
	git("commit", "-q", "-am", "pr")
	prev := git("rev-parse", "HEAD")
	git("switch", "-q", "main")
	for i := range 5 {
		write(fmt.Sprintf("main%d.txt", i), "m\n")
	}
	git("add", ".")
	git("commit", "-q", "-m", "main moves")
	newBase := git("rev-parse", "HEAD")
	git("switch", "-q", "work")
	git("rebase", "-q", "main")
	write("pr.txt", "one\ntwo!\n")
	git("commit", "-q", "-am", "fix")
	head := git("rev-parse", "HEAD")
	if files := git("diff", "--name-only", prev+".."+head); !strings.Contains(files, "main0.txt") {
		t.Fatalf("入力が根拠の出来事を写していない（素の差分に main の変更が無い）: %s", files)
	}

	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	gh := prViewGh("echo \"$*\" >> "+calls+"\n[ -f "+filepath.Join(bin, "ghfail")+" ] && exit 1\n",
		"https://github.com/example/app/pull/7", "base", `{"baseRefOid":"`+newBase+`"}`)
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	pr, url := "https://github.com/example/app/pull/7", filepath.Join(root, "nowhere")
	git("remote", "add", "origin", url)
	l := ledger.At(filepath.Join(t.TempDir(), "demo"))
	brief := func(p, c string, sp span) string {
		rep := &contract.Report{PR: pr, ReviewRequest: &contract.ReviewRequest{Round: 2, Limit: 2, Commit: c, Previous: &p, Reviewer: "codex-review"}}
		return reviewerBrief(l, ledger.Issue{"id": "D-1", "agent": "t7"}, rep, Reviewer{Issue: "D-1", Round: 2, Worktree: "/w/demo-D-1-r2"}, sp, "example/app", "7", "")
	}

	sp := reviewSpan(dir, url, pr, prev, head, "", "")
	if sp != (span{Rebased: true, Old: oldBase, New: newBase}) {
		t.Fatalf("rebase をまたいだ範囲 = %+v（want Old %s New %s）", sp, oldBase, newBase)
	}
	b := brief(prev, head, sp)
	rd := "git range-diff " + oldBase + ".." + prev + " " + newBase + ".." + head
	if !strings.Contains(b, rd) || strings.Contains(b, "見るのは `git diff "+prev+".."+head+"`") {
		t.Errorf("rebase をまたいだ再レビューで PR 自身の差分どうしの違いを見せない（素の差分を見せた）:\n%s", b)
	}
	if !strings.Contains(b, "gh pr diff "+pr) {
		t.Errorf("直しの中身を前後ごと読む手順が無い:\n%s", b)
	}
	// 依頼書の手順どおりに読む: range-diff は main の commit を出さず、足した commit（`>`）は git show で読む
	out := git(strings.Fields(rd)[1:]...)
	added := regexp.MustCompile(`(?m)^-:\s+-+ > \d+:\s+([0-9a-f]+) `).FindAllStringSubmatch(out, -1)
	if strings.Contains(out, "main moves") || len(added) != 1 || !strings.Contains(b, "`git show <その commit>`") {
		t.Fatalf("依頼書の range-diff が main の commit を見せる・足した commit の読み方が無い:\n%s", out)
	}
	if fix := git("show", added[0][1]); strings.Contains(fix, "main0.txt") || !strings.Contains(fix, "+two!") {
		t.Errorf("足した commit が直しを見せない:\n%s", fix)
	}

	write("pr.txt", "one\ntwo!\nthree\n")
	git("commit", "-q", "-am", "fix2")
	next := git("rev-parse", "HEAD")
	os.Remove(calls)
	if sp := reviewSpan(dir, url, pr, head, next, "", ""); sp != (span{}) {
		t.Errorf("祖先の再レビューの範囲 = %+v", sp)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Error("祖先の再レビューで gh に PR の base を聞いた")
	}
	if b := brief(head, next, span{}); !strings.Contains(b, "見るのは `git diff "+head+".."+next+"` だけ") || strings.Contains(b, "range-diff") {
		t.Errorf("祖先の再レビューの依頼書:\n%s", b)
	}

	if err := os.WriteFile(filepath.Join(bin, "ghfail"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sp = reviewSpan(dir, url, pr, prev, head, "", "")
	if sp != (span{Rebased: true}) {
		t.Errorf("base が読めないときの範囲 = %+v", sp)
	}
	if b := brief(prev, head, sp); strings.Contains(b, "見るのは `git diff") || !strings.Contains(b, "`gh pr diff "+pr+"`") {
		t.Errorf("base が読めないときの依頼書:\n%s", b)
	}

	gone := strings.Repeat("c", 40)
	sp = reviewSpan(dir, url, pr, gone, head, "", "")
	if sp != (span{Unknown: true}) {
		t.Errorf("前の回の commit が無いときの範囲 = %+v", sp)
	}
	if b := brief(gone, head, sp); !strings.Contains(b, "git merge-base --is-ancestor "+gone+" "+head) || !strings.Contains(b, "`gh pr diff "+pr+"`") {
		t.Errorf("確かめられないときの依頼書:\n%s", b)
	}
}

// 担当の端末のラベル herdr.space・herdr.tab をレビュアーに写す（ADR-0002 決めたこと 5・12・受け入れ条件 3。Space も課題ごとで、レビュアーは同じ Space・tab に並ぶ: ADR-0003 決めたこと 2）。読めなければ付けない。
func TestWorkerPlace(t *testing.T) {
	bin := t.TempDir()
	hc := "#!/bin/sh\n[ \"$1 $3\" = 'get --json' ] || exit 9\ncase $2 in\n" +
		"  t7) echo '{\"address\":\"t7\",\"labels\":{\"task\":\"D-1\",\"herdr.space\":\"andon-demo-D-1\",\"herdr.tab\":\"andon-demo-D-1\",\"where\":\"x / y\"}}' ;;\n" +
		"  t8) echo '{\"address\":\"t8\",\"labels\":{\"task\":\"D-2\"}}' ;;\n" +
		"  t9) echo '{\"address\":\"t9\"' ;;\n" +
		"  *) echo '{\"error\":{\"kind\":\"not_found\"}}' >&2; exit 3 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte(hc), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, c := range []struct {
		agent string
		want  []string
	}{
		{"t7", []string{"herdr.space=andon-demo-D-1", "herdr.tab=andon-demo-D-1"}},
		{"t8", nil},
		{"t9", nil},
		{"t10", nil},
		{"", nil},
	} {
		if got := workerPlace(c.agent); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q want %q", c.agent, got, c.want)
		}
	}
}

func TestDetachedAt(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GHQ_ROOT", root)
	dir := filepath.Join(root, "github.com", "example", "app")
	git := func(args ...string) string {
		t.Helper()
		out, _, err := run("", []string{"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@example.com", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@example.com"}, "git", args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	git("init", "-q", dir)
	git("-C", dir, "commit", "-q", "--allow-empty", "-m", "a")
	c1 := git("-C", dir, "rev-parse", "HEAD")
	git("-C", dir, "commit", "-q", "--allow-empty", "-m", "b")
	wt := filepath.Join(root, "wt", "sample-D-1-r1")
	git("-C", dir, "worktree", "add", "-q", "--detach", wt, c1)
	if ok, err := detachedAt("github.com/example/app", wt, c1); !ok || err != nil {
		t.Error("その commit の detached worktree を引き継がない")
	}
	if ok, err := detachedAt("github.com/example/app", wt, git("-C", dir, "rev-parse", "HEAD")); ok || err != nil {
		t.Error("HEAD が違う worktree を引き継いだ")
	}
	plain := filepath.Join(root, "wt", "sample-D-1-r2")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if ok, err := detachedAt("github.com/example/app", plain, c1); ok || err != nil {
		t.Error("worktree でない置き場を引き継いだ")
	}
	link := filepath.Join(root, "wt", "sample-D-1-r3")
	if err := os.Symlink(wt, link); err != nil {
		t.Fatal(err)
	}
	if ok, err := detachedAt("github.com/example/app", link, c1); ok || err != nil {
		t.Error("symlink を引き継いだ")
	}
}

// startVerified は、reviewRequest と同じに予約キーを照合してから startReviewer を打つ（照合が外れたら起動せず、その理由と final）。
func (p *project) startVerified(t ledger.Issue, rep *contract.Report, r *Reviewer) (string, bool) {
	keys, why := p.verifyReviewKeys(t)
	if keys == nil {
		return why, true
	}
	return p.startReviewer(t, rep, r, *keys)
}

// TestVerifyReviewKeys は、照合を通った予約キーの型（ReviewKeys。ADR-0034 決めたこと 9 の型 2）を見る。Chief of Staff が最後に書いた
// 値だけが ReviewKeys になり、外れたら nil と見送る理由になる。照合の外れた課題では、reviewRequest は gh も hc も打たず、
// 照合で見送ったと控える（起動の段は ReviewKeys が無いと値を読めない）。
func TestVerifyReviewKeys(t *testing.T) {
	const c = "1111111111111111111111111111111111111111"
	for _, tc := range []struct {
		name string
		edit func(p *project)
		want *ReviewKeys
		why  string
	}{
		{"既定（reviewer・review_rounds が無い）", func(*project) {}, &ReviewKeys{review: "on", reviewer: "codex-review", rounds: 2}, ""},
		{"Chief of Staff が書いた reviewer・review_rounds", func(p *project) {
			p.tasks[0]["reviewer"], p.tasks[0]["review_rounds"] = "agy-review", "3"
			p.rows = append(p.rows, ledger.Row{ID: "D-0001", By: "terminal:t5", Change: map[string]any{"reviewer": "agy-review", "review_rounds": "3"}})
		}, &ReviewKeys{review: "on", reviewer: "agy-review", rounds: 3}, ""},
		{"担当が書いた review", func(p *project) {
			p.rows = append(p.rows, ledger.Row{ID: "D-0001", By: "terminal:t7", Change: map[string]any{"review": "on"}})
		}, nil, "issue.yaml の review が on/off でない、または最後に書いたのが Chief of Staff でない"},
		{"担当が書いた reviewer", func(p *project) {
			p.tasks[0]["reviewer"] = "agy-review"
			p.rows = append(p.rows, ledger.Row{ID: "D-0001", By: "terminal:t7", Change: map[string]any{"reviewer": "agy-review"}})
		}, nil, "issue.yaml の reviewer・review_rounds を最後に書いたのが Chief of Staff でない"},
		{"担当が上げた review_rounds", func(p *project) {
			p.tasks[0]["review_rounds"] = "5"
			p.rows = append(p.rows, ledger.Row{ID: "D-0001", By: "terminal:t7", Change: map[string]any{"review_rounds": "5"}})
		}, nil, "issue.yaml の reviewer・review_rounds を最後に書いたのが Chief of Staff でない"},
		{"Chief of Staff が起き直して端末が替わった", func(p *project) {
			os.WriteFile(filepath.Join(p.l.Dir, "config.yaml"), []byte("version: 3\nchief_of_staff: t6\nrepos: [github.com/example/app]\n"), 0o644)
		}, nil, "issue.yaml の review が on/off でない、または最後に書いたのが Chief of Staff でない"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tools := newScripted(t, "hc", "gh")
			var log strings.Builder
			p := reviewProject(t, &log)
			tc.edit(p)
			got, why := p.verifyReviewKeys(p.tasks[0])
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) || why != tc.why {
				t.Fatalf("verifyReviewKeys = %+v %q, want %+v %q", got, why, tc.want, tc.why)
			}
			if tc.want != nil {
				return
			}
			rep := &contract.Report{PR: "https://github.com/example/app/pull/7", ReviewRequest: &contract.ReviewRequest{Round: 1, Limit: 2, Commit: c, Reviewer: "codex-review"}}
			p.reviewRequest(p.tasks[0], rep)
			if r := p.st.Reviewers["D-0001@"+c]; r.Skipped != tc.why || !r.Untrusted || r.Started {
				t.Errorf("照合で見送った回を控えていない: %+v", r)
			}
			if got := tools.calls(); len(got) != 0 {
				t.Errorf("照合が外れたのに gh・hc を打った: %q", got)
			}
		})
	}
}

// TestAdoptUnreadableBriefOrder は、読めない依頼書の扱いの変種を見る。依頼書の無い（fs.ErrNotExist）子課題は、
// andon issue の review-request の守りと同じく「その commit を見ていない」と読み、ほかの commit の頼み直しを止めない。
// 読めない子課題が先に並んでいても、後ろに同じ commit を見ている子課題があれば、それを引き継ぐ。
func TestAdoptUnreadableBriefOrder(t *testing.T) {
	const c1, c2 = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	none := func(string) (string, int, bool) { return "", 0, false }
	kept := func(string) bool { return false }
	tasks := []ledger.Issue{
		{"id": "D-1", "status": "doing", "profile": "claude"},
		{"id": "D-1-r1", "status": "done", "profile": "codex-review", "parent": "D-1", "agent": "t8"},
		{"id": "D-1-r2", "status": "doing", "profile": "codex-review", "parent": "D-1", "agent": "t9"},
	}
	missing := func(rev string) (string, error) {
		if rev == "D-1-r1" {
			return "", fs.ErrNotExist
		}
		return "対象: worktree `x`（detached）。commit " + c1 + "。差分は", nil
	}
	if r, ok, err := Adopt(tasks, "D-1", c2, 3, missing, none, kept); ok || err != nil {
		t.Errorf("依頼書の無い前の子課題で、ほかの commit の頼み直しを止めた: %+v %v %v", r, ok, err)
	}
	denied := func(rev string) (string, error) {
		if rev == "D-1-r1" {
			return "", fs.ErrPermission
		}
		return missing(rev)
	}
	if r, ok, err := Adopt(tasks, "D-1", c1, 2, denied, none, kept); !ok || err != nil || r.ReviewerIssue != "D-1-r2" {
		t.Errorf("読めない子課題の後ろの、同じ commit を見ている子課題を引き継がない: %+v %v %v", r, ok, err)
	}
	if _, ok, err := Adopt(tasks, "D-1", c2, 3, denied, none, kept); ok || err == nil {
		t.Errorf("読めない子課題があって引き継ぐ子課題も無いのに、起動へ進めた: %v %v", ok, err)
	}
	// 同じ commit を見ている子課題が、読めない子課題より前に並ぶ順
	swapped := []ledger.Issue{tasks[0], tasks[2], tasks[1]}
	if r, ok, err := Adopt(swapped, "D-1", c1, 2, denied, none, kept); !ok || err != nil || r.ReviewerIssue != "D-1-r2" {
		t.Errorf("読めない子課題の前の、同じ commit を見ている子課題を引き継がない: %+v %v %v", r, ok, err)
	}
	// 子課題の置き場がファイル（ENOTDIR。無いとは読まない）
	notDir := func(rev string) (string, error) {
		if rev == "D-1-r1" {
			return "", syscall.ENOTDIR
		}
		return missing(rev)
	}
	if _, ok, err := Adopt(tasks, "D-1", c2, 3, notDir, none, kept); ok || err == nil {
		t.Errorf("置き場の壊れた子課題を、依頼書が無いと読んだ: %v %v", ok, err)
	}
}
