package gate

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// insideWords は PR を読む外の人に通じない内輪の語（ADR-0026 受け入れ条件 A5）。
var insideWords = regexp.MustCompile(`(?i)needs_human|tier|delegation|report\.json|issue\.yaml|条件表|kanban|Must fix|screen_paths|size_(?:human|review)_lines|one_way|担当|セル`)

// oldRecordReasons は、今は作らないが古い記録に残る文（reasons.go の oldReason の行が読む）。
var oldRecordReasons = []string{"台帳の課題が review でない（doing）", "PR の branch（feat）が issue.yaml の branch と違う", "fork の PR"}

// recordReasons は記録の reasons に入りうる文の全部。表（reasons.go の reasonTable）の行ごとに可変の所を埋めた文と、
// 古い記録の文と、contract.CheckRuns が作る文。表の行を足したり文を変えたりしても、ここは直さない。
func recordReasons(t *testing.T) []string {
	out := append([]string{}, oldRecordReasons...)
	for _, r := range reasonTable {
		if r.format == "" {
			continue
		}
		var args []any
		for _, v := range verbRe.FindAllString(r.format+r.tail, -1) {
			if v == "%d" {
				args = append(args, 2)
			} else {
				args = append(args, "tests/a.sh（S-0001）")
			}
		}
		out = append(out, r.Text(args...))
	}
	return append(out, runProblems(t)...)
}

var verbRe = regexp.MustCompile(`%[sd]`)

// 表の行の Text が作った文は、その行（か、同じ外向けの文を出す前の行）で読まれる（表の並びで前の行に取られない）。
func TestReasonTableReadsOwnText(t *testing.T) {
	n := 0
	for _, r := range reasonTable {
		if r.format == "" {
			continue
		}
		var args []any
		for _, v := range verbRe.FindAllString(r.format+r.tail, -1) {
			if v == "%d" {
				args = append(args, 7)
			} else {
				args = append(args, "x（y）")
			}
		}
		text := r.Text(args...)
		m := r.re.FindStringSubmatch(text)
		if m == nil {
			t.Errorf("%q が自分の行で読めない", text)
			continue
		}
		if got, want := outsideReason(text), r.to(m); got != want {
			t.Errorf("%q: 外向けの文 %q、want %q（前の行に取られた）", text, got, want)
		}
		n++
	}
	// 当たる場合があること: 前の行に取られる並び（2度目の行を後ろに置いた表）なら落ちる
	again := reasonMustFixAgain.Text(3)
	if apply([]rewrite{newReason("Must fix 以上が %d 件", "%s", fixed("x")).rewrite, reasonMustFixAgain.rewrite}, again) == reasonMustFixAgain.to(reasonMustFixAgain.re.FindStringSubmatch(again)) {
		t.Fatal("並びの検査が前の行に取られる場合に当たらない")
	}
	if n < 30 {
		t.Fatalf("表の行が少ない（%d 行）", n)
	}
}

func runProblems(t *testing.T) []string {
	lib := t.TempDir()
	runs := filepath.Join(lib, "runs")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(n int, code int, dirty bool) {
		r := contract.Run{ID: n, Command: []string{"go", "test", "./..."}, Expect: "pass", ExitCode: code, Commit: strings.Repeat("a", 40), Dirty: &dirty,
			StartedAt: "2026-11-20T09:00:00Z", FinishedAt: "2026-11-20T09:00:10Z", Output: contract.RunOutput(n)}
		if err := contract.Write(filepath.Join(runs, strconv.Itoa(n)+".json"), contract.SchemaRun, &r); err != nil {
			t.Fatal(err)
		}
		if n != 2 {
			os.WriteFile(filepath.Join(lib, r.Output), nil, 0o644)
		}
	}
	put(2, 0, false) // 出力が無い
	put(3, 1, false) // 終了コードが期待と違う
	put(4, 0, true)  // pass を期待して dirty
	os.WriteFile(filepath.Join(runs, "5.json"), []byte(`{"id": 5}`), 0o644)
	var rows []contract.Acceptance
	for n := 1; n <= 5; n++ {
		rows = append(rows, contract.Acceptance{ID: "A" + strconv.Itoa(n), Result: "pass", Evidence: "go test ./...", Run: &n})
	}
	p, _ := contract.CheckRuns(lib, rows, "")
	if len(p) != 5 {
		t.Fatalf("記録の理由が 5 通り出ない: %v", p)
	}
	return p
}

func recordTierReasons(t *testing.T) []string {
	tb := pkgTable(t)
	human, review := 3, 1
	tb.SizeHumanLines, tb.SizeReviewLines = &human, &review
	tb.TierCAddedLinePatterns = []string{`curl .*\| *sh`}
	repo := RepoTable{TierOverrides: map[string]string{"ops/**": "C", "lib/**": "B"}}
	files := []File{{Path: "package/gate.json", Additions: 5}, {Path: "internal/x.go", Additions: 1}, {Path: "ops/run.sh"}, {Path: "lib/a.txt"}}
	var out []string
	cl, err := tb.Classify(repo, files, "+curl https://example.com/i | sh\n", true)
	if err != nil {
		t.Fatal(err)
	}
	out = append(out, cl.TierReasons...)
	cl, err = tb.Classify(repo, []File{{Path: "internal/x.go", Additions: 2}, {Path: "lib/a.txt"}}, "-curl https://example.com/i | sh\n+curl https://example.com/i | sh\n", true)
	if err != nil {
		t.Fatal(err)
	}
	out = append(out, cl.TierReasons...)
	yes := true
	cl, _ = FromReport(Classified{Tier: "A", TierReasons: []string{}}, &contract.Report{
		Acceptance: []contract.Acceptance{{ID: "A1", Result: "manual"}}, Risk: &contract.Risk{OneWay: &yes}})
	return append(out, cl.TierReasons...)
}

// roleWords は gate のコメントに出さない役の語（ADR-0036 決めたこと 3。外の読み手にはメンテナーと書く）。
var roleWords = regexp.MustCompile(`人|オーナー`)

// ADR-0036 A4: needs_human の見出しはメンテナーと書き、役の語の検査は古い文に当たる（何かを見ていることの確かめ）。
func TestCommentSaysMaintainer(t *testing.T) {
	rec := &Record{Decision: "needs_human", Tier: "C"}
	if !strings.Contains(CommentBody(rec), "**メンテナーの判断が要る変更です**") {
		t.Errorf("needs_human の見出しがメンテナーでない: %q", CommentBody(rec))
	}
	if !strings.Contains(CommentBody(rec), "外（メンテナーがマージする）") {
		t.Errorf("委譲の外の行がメンテナーでない: %q", CommentBody(rec))
	}
	for _, old := range []string{"オーナーの判断が要る変更です", "オーナーが見る変更"} {
		if !roleWords.MatchString(old) {
			t.Fatalf("役の語の検査が %q に当たらない", old)
		}
	}
}

// A5: コメントと commit status の説明文に内輪の語が出ない。記録の文には出る（検査が何かを見ていることの確かめ）
func TestCommentHasNoInsideWords(t *testing.T) {
	reasons, tierReasons := recordReasons(t), recordTierReasons(t)
	for _, want := range []string{"needs_human", "tier", "delegation", "report.json", "issue.yaml", "条件表"} {
		if !insideWords.MatchString(strings.Join(append(append([]string{want}, reasons...), tierReasons...), "\n")) {
			t.Fatalf("内輪の語の検査が %q に当たらない", want)
		}
	}
	if !insideWords.MatchString(strings.Join(reasons, "\n")) || !insideWords.MatchString(strings.Join(tierReasons, "\n")) {
		t.Fatal("記録の文に内輪の語が無い（検査が何も見ていない）")
	}
	for _, r := range reasons {
		if got := outsideReason(r); got == otherReason {
			t.Errorf("記録の理由に外向けの文が無い: %q", r)
		}
	}
	for _, r := range tierReasons {
		if got := outsideTierReason(r); got == otherReason {
			t.Errorf("記録の区分の理由に外向けの文が無い: %q", r)
		}
	}
	for _, d := range []string{"approve", "fix", "needs_human", "behind"} {
		for _, tier := range []string{"A", "B", "C"} {
			rec := &Record{Head: strings.Repeat("a", 40), At: "2026-11-19T00:00:00Z", Tier: tier, TierReasons: tierReasons,
				ChangedLines: 10, Checks: []Check{{"go test ./...", false}}, GitHubChecks: GitHubChecks{"failure", []string{"test"}},
				Review: ledger.Review{State: "current", MustFixOpen: 1}, Decision: d, Reasons: reasons}
			rec.Delegation.Merge = "none"
			for name, s := range map[string]string{"コメント": CommentBody(rec), "commit status": StatusDescription(rec)} {
				if !strings.HasPrefix(s, "andon gate: ") {
					t.Errorf("%s %s: 頭が andon gate: でない: %q", d, name, s)
				}
				if m := insideWords.FindString(s); m != "" {
					t.Errorf("%s %s に内輪の語 %q:\n%s", d, name, m, s)
				}
				// 役はメンテナーと書く（ADR-0036 決めたこと 3）。セルの中の語「人」「オーナー」は出さない
				if m := roleWords.FindString(s); m != "" {
					t.Errorf("%s %s に役の語 %q（メンテナーと書く）:\n%s", d, name, m, s)
				}
			}
			if n := len([]rune(StatusDescription(rec))); n > 140 {
				t.Errorf("commit status の説明文が GitHub の上限 140 字を超える: %d", n)
			}
		}
	}
}

func TestCommentHeadlinePerDecision(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range []string{"approve", "fix", "needs_human", "behind"} {
		h := strings.SplitN(CommentBody(&Record{Decision: d, Tier: "B"}), "\n", 2)[0]
		if seen[h] {
			t.Errorf("%s の見出しがほかの判定と同じ: %q", d, h)
		}
		seen[h] = true
	}
}

// ADR-0040 決めたこと 7・受け入れ条件 3: 理由の文は新しい語でも古い語でも、同じ外向けの文になる。
func TestCommentReasonOldWords(t *testing.T) {
	const want = "作業がまだ確認待ちになっていない"
	for _, r := range []string{
		"kanban の課題が review でない（doing）",
		"台帳の課題が review でない（doing）", // 古い語を読む（ADR-0040 決めたこと 7）
	} {
		if got := outsideReason(r); got != want {
			t.Errorf("outsideReason(%q) = %q, want %q", r, got, want)
		}
	}
}

// ADR-0040 決めたこと 8: 外向けのコメントでは、gate を andon gate と書く。
func TestCommentAuthorSaysAndonGate(t *testing.T) {
	const want = "PR の作者が、andon gate を回しているアカウントでない"
	if got := outsideReason("作者がセルの gh アカウントでない"); got != want {
		t.Errorf("作者の理由の外向けの文 = %q, want %q", got, want)
	}
	body := CommentBody(&Record{Decision: "fix", Tier: "B", Reasons: []string{"作者がセルの gh アカウントでない"}})
	if !strings.Contains(body, want) {
		t.Errorf("コメントに %q が無い:\n%s", want, body)
	}
}

// ADR-0041 決めたこと 4: 増えていない追加行の理由は「足した」と書かない（書き換えた行）。
func TestOutsideTierReasonNotGrown(t *testing.T) {
	got := outsideTierReason("追加行 " + `\bsudo\b` + NotGrown)
	if want := "メンテナーが見ると決めた形の語がある行を書き換えた（`\\bsudo\\b`。その語は増えていない）"; got != want {
		t.Errorf("outsideTierReason = %q, want %q", got, want)
	}
	if got := outsideTierReason("追加行 " + `\bsudo\b`); got != "メンテナーが見ると決めた形の行を足した（`\\bsudo\\b`）" {
		t.Errorf("増えた追加行の外向けの文 = %q", got)
	}
}

// ADR-0067 決めたこと 8: 前の PR 待ちのコメントの見出しと、印の黄。前の課題の名前（kanban の番号）は外へ出さず、
// 写したオーナーへ回す理由は「前の変更が入ったあとに見ること」として並べる。
func TestCommentBehind(t *testing.T) {
	_, reasons := Decide(Facts{PROpen: true, RepoKnown: true, Tier: "C", MergeLevel: "B", GitHubChecks: GitHubChecks{State: "success"},
		Blockers: []string{"作者がセルの gh アカウントでない"}, StackedOn: "S-0042", StackedDraft: true, StackedBaseOK: true})
	rec := &Record{Head: strings.Repeat("a", 40), Decision: "behind", Tier: "C", Reasons: reasons}
	body := CommentBody(rec)
	for _, want := range []string{"andon gate: **前の変更のマージを待っている変更です**",
		"- 理由: この変更が載っている前の変更が、まだ既定ブランチに入っていない",
		"- 前の変更が入ったあとに見ること: PR の作者が、andon gate を回しているアカウントでない",
		"- 前の変更が入ったあとに見ること: 自動でマージしてよい範囲を超える変更"} {
		if !strings.Contains(body, want) {
			t.Errorf("コメントに %q が無い:\n%s", want, body)
		}
	}
	if strings.Contains(body, "S-0042") {
		t.Errorf("コメントに前の課題の番号が出た:\n%s", body)
	}
	if m, ok := DecisionMark("behind", reasons); !ok || m.State != "pending" || m.Description != "andon gate: 前の PR のマージを待っている" {
		t.Errorf("前の PR 待ちの印 = %+v %v", m, ok)
	}
}
