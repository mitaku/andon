package dispatcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"andon/internal/contract"
)

func q(kind, from string, labels ...string) *contract.Question {
	t := true
	opts := []contract.Option{{Label: labels[0], Pick: &t}}
	for _, l := range labels[1:] {
		opts = append(opts, contract.Option{Label: l})
	}
	return &contract.Question{Kind: kind, Question: "x", Options: opts, From: from}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCorrections(t *testing.T) {
	sha := func(c byte) string { return strings.Repeat(string(c), 40) }
	line := 3
	pr := func(state string, oids ...string) *PRView {
		v := &PRView{State: state}
		for _, o := range oids {
			v.Commits = append(v.Commits, struct {
				Oid             string `json:"oid"`
				MessageHeadline string `json:"messageHeadline"`
			}{o, "msg " + o[:1]})
		}
		return v
	}
	cases := []struct {
		name  string
		qs    []QA
		rep   *contract.Report
		must  string
		pr    *PRView
		human []HumanCommit
		want  string
	}{
		{"手直しが無い（推奨どおりの答え・gate のコメントだけ・軽い waived）",
			[]QA{{N: 1, Status: "received", Answer: " CSV だけ \n", Q: q("users", "issue", "CSV だけ", "CSV と Excel")}},
			&contract.Report{Waived: []contract.Waived{{Severity: "minor", File: "a.go", Line: &line, Reason: "r"}}}, "major",
			func() *PRView {
				v := pr("MERGED", sha('a'))
				v.Comments = append(v.Comments, struct {
					Author struct {
						Login string `json:"login"`
					} `json:"author"`
					Body      string `json:"body"`
					CreatedAt string `json:"createdAt"`
				}{Body: "andon gate: **approve**（commit x）"})
				return v
			}(), nil, `[]`},
		{"推奨と違う答え → answer",
			[]QA{{N: 2, Status: "answered", Answer: "CSV と Excel", Q: q("users", "issue", "CSV だけ", "CSV と Excel")}},
			nil, "", nil, nil,
			`[{"kind":"answer","question":2,"decision_kind":"users","recommended":"CSV だけ","picked":"CSV と Excel"}]`},
		{"gate の問いへの答え → override（推奨どおりでも）・scope は数えない・答えの無い問いと JSON の無い問いも数えない",
			[]QA{{N: 1, Status: "received", Answer: "オーナーが PR を読んでマージする", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 2, Status: "received", Answer: "c2 だけ", Q: q("scope", "issue", "c1 と c2", "c2 だけ")},
				{N: 3, Status: "open", Q: q("users", "issue", "A", "B")},
				{N: 4, Status: "received", Answer: "B"}},
			nil, "", nil, nil,
			`[{"kind":"override","question":1,"recommended":"オーナーが PR を読んでマージする","answer":"オーナーが PR を読んでマージする"}]`},
		{"機械が閉じた gate の問い（settle のマージの答え・head が動いて gate を回し直すときの答え2種）は数えない・オーナーの答えは推奨と違っても同じでも数える",
			[]QA{{N: 1, Status: "received", Answer: "PR の head が動いた（9818f9fa1df4 → 1ed1e1eb3bea）。gate が今の head で決め直した（記録 /k/issues/S-0001/library/gate/" + sha('1') + ".json）", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 2, Status: "received", Answer: "オーナーがマージした（https://github.com/example/sample-site/pull/438）", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 3, Status: "received", Answer: "PR の head が gate のあとに動いた（9818f9fa1df4 → 1ed1e1eb3bea）。gate が今の head で回し直す", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 4, Status: "received", Answer: "直させる", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 5, Status: "received", Answer: "オーナーがマージした（PR は読んだ）。でも次からは直させる", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")}},
			nil, "", nil, nil,
			`[{"kind":"override","question":4,"recommended":"オーナーが PR を読んでマージする","answer":"直させる"},` +
				`{"kind":"override","question":5,"recommended":"オーナーが PR を読んでマージする","answer":"オーナーがマージした（PR は読んだ）。でも次からは直させる"}]`},
		// ADR-0083 決めたこと 5・8 の答え。印 machine の答えも、印を外した同じ文も数えない。オーナーの答えは数える
		{"作業中に戻った課題の gate の問いを機械が閉じた答えは、印があっても無くても数えない",
			[]QA{{N: 1, Status: "received", Answer: "担当が作業中に戻した。レビュー待ちに戻ったら gate が今の head で決め直す", DecidedBy: "machine", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 2, Status: "received", Answer: "担当が作業中に戻した。レビュー待ちに戻ったら gate が今の head で決め直す", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 3, Status: "received", Answer: "担当が作業中に戻してからレビュー待ちに戻した。gate が今の head（9818f9fa1df4）で決め直した（記録 /k/issues/S-0001/library/gate/" + sha('9') + ".json）", DecidedBy: "machine", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 4, Status: "received", Answer: "担当が作業中に戻してからレビュー待ちに戻した。gate が今の head（9818f9fa1df4）で決め直した（記録 /k/issues/S-0001/library/gate/" + sha('9') + ".json）", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")},
				{N: 5, Status: "received", Answer: "直させる", DecidedBy: "owner", Q: q("line", "gate", "オーナーが PR を読んでマージする", "直させる")}},
			nil, "", nil, nil,
			`[{"kind":"override","question":5,"recommended":"オーナーが PR を読んでマージする","answer":"直させる"}]`},
		{"オーナーの commit がある PR → pr",
			nil, &contract.Report{Commit: sha('a')}, "major", pr("MERGED", sha('a'), sha('b')),
			[]HumanCommit{{Sha: sha('b'), Headline: "msg b", Files: []string{"docs/a.md"}}},
			`[{"kind":"pr","comments":[],"human_commits":[{"sha":"` + sha('b') + `","headline":"msg b","files":["docs/a.md"]}]}]`},
		{"オーナーが waive した指摘（must_fix 以上・マージ済み）→ override",
			nil, &contract.Report{Waived: []contract.Waived{{Severity: "major", File: "a.go", Line: &line, Reason: "オーナーが許した"}}}, "major", pr("MERGED"), nil,
			`[{"kind":"override","finding":{"severity":"major","file":"a.go","line":3},"reason":"オーナーが許した"}]`},
		// コメントを拾う規則は変えない（ADR-0058 決めたこと 3）
		{"インラインのレビューコメントとレビューの本文 → pr（Bot のものと gate のインラインコメントは数えない）",
			nil, &contract.Report{Commit: sha('a')}, "major",
			func() *PRView {
				v := pr("MERGED", sha('a'))
				v.Reviews = append(v.Reviews, struct {
					Author struct {
						Login string `json:"login"`
					} `json:"author"`
					Body        string `json:"body"`
					SubmittedAt string `json:"submittedAt"`
				}{Body: "全体に語を揃える", SubmittedAt: "2026-11-09T01:00:00Z"}, struct {
					Author struct {
						Login string `json:"login"`
					} `json:"author"`
					Body        string `json:"body"`
					SubmittedAt string `json:"submittedAt"`
				}{Body: ""})
				var human, bot InlineComment
				human.User.Login, human.Body, human.CreatedAt, human.Path, human.OriginalLine = "o", "ここは kanban の語", "2026-11-09T02:00:00Z", "docs/a.md", &line
				bot.User.Login, bot.User.Type, bot.Body = "ci", "Bot", "lint"
				var gate InlineComment
				gate.User.Login, gate.User.Type, gate.Body = "o", "User", "andon gate: **fix**"
				v.Inline = []InlineComment{human, bot, gate}
				return v
			}(), nil,
			`[{"kind":"pr","comments":[{"author":"?","at":"2026-11-09T01:00:00Z","body":"全体に語を揃える"},{"author":"o","at":"2026-11-09T02:00:00Z","body":"ここは kanban の語","file":"docs/a.md","line":3}],"human_commits":[]}]`},
		{"マージしていない PR の waived は数えない",
			nil, &contract.Report{Waived: []contract.Waived{{Severity: "major", File: "a.go", Line: &line, Reason: "r"}}}, "major", pr("CLOSED"), nil, `[]`},
		{"must_fix が無ければ waived は全部数える（多めに拾う）",
			nil, &contract.Report{Waived: []contract.Waived{{Severity: "trivial", File: "a.go", Line: &line, Reason: "r"}}}, "", pr("MERGED"), nil,
			`[{"kind":"override","finding":{"severity":"trivial","file":"a.go","line":3},"reason":"r"}]`},
	}
	for _, c := range cases {
		if got := asJSON(t, Corrections(c.qs, c.rep, c.must, c.pr, c.human)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

func TestHumanCommits(t *testing.T) {
	a, b, c := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	v := &PRView{}
	for _, o := range []string{a, b, c} {
		v.Commits = append(v.Commits, struct {
			Oid             string `json:"oid"`
			MessageHeadline string `json:"messageHeadline"`
		}{o, o[:1]})
	}
	if got := HumanCommits(a, v); len(got) != 2 || got[0].Sha != b || got[1].Sha != c || got[0].Files == nil {
		t.Errorf("a の後は b・c: %v", got)
	}
	if got := HumanCommits(c, v); len(got) != 0 {
		t.Errorf("最後の commit が報告ならオーナーの commit は無い: %v", got)
	}
	if got := HumanCommits(strings.Repeat("d", 40), v); got != nil {
		t.Errorf("報告の commit が PR に無ければ数えない: %v", got)
	}
	if got := HumanCommits("", v); got != nil {
		t.Errorf("報告の commit が無ければ数えない: %v", got)
	}
}

func TestCorrectionsLine(t *testing.T) {
	got := line(Notification{Issue: "A-1", Kind: "corrections", Detail: contract.CorrectionsDetail{Error: "2 回打って失敗: HTTP 502"}})
	want := "A-1 corrections: オーナーの手直しを集められなかった（2 回打って失敗: HTTP 502）。corrections.json は書いていない"
	if got != want {
		t.Errorf("line =\n %s\nwant\n %s", got, want)
	}
}

func TestMachineGateAnswersMatchWriters(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "issue", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	files, err := filepath.Glob(filepath.Join("..", "issue", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]int{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src := read(filepath.Base(f))
		calls["closeQuestion"] += strings.Count(src, "c.closeQuestion(")
		calls["closeGateQuestions"] += strings.Count(src, "c.closeGateQuestions(")
		calls["answer"] += strings.Count(src, `"answer", `)
		// その1つは印 machine を付けて書く（ADR-0049 決めたこと 6）。印を外すと、この答えは印の無い答えに数えられる
		calls["answer machine"] += strings.Count(src, `"answer", "--decided-by", "machine", "--", `)
	}
	if want := map[string]int{"closeQuestion": 7, "closeGateQuestions": 2, "answer": 1, "answer machine": 1}; fmt.Sprint(calls) != fmt.Sprint(want) {
		t.Errorf("gate の問いを閉じる書き手の数か印が変わった: %v（前は %v）。足した書き手の答えを machineGateAnswers に足し、印は machine で書く", calls, want)
	}
	sha := strings.Repeat("1", 40)
	m := regexp.MustCompile(`closeQuestion\(name, q\.Status, "([^"]*)"\+pr\+"([^"]*)"\)`).FindStringSubmatch(read("settle.go"))
	if m == nil {
		t.Fatal("settle.go に gate の問いをマージで閉じる答えが見つからない")
	}
	merged := m[1] + "https://github.com/example/sample-site/pull/7" + m[2]
	f := regexp.MustCompile(`why := fmt\.Sprintf\("(PR の head が動いた[^"]*)",`).FindStringSubmatch(read("merge.go"))
	if f == nil {
		t.Fatal("merge.go に前の head の gate の問いを閉じる答えが見つからない")
	}
	regated := fmt.Sprintf(f[1], sha[:12], strings.Repeat("2", 12), "/k/issues/S-0001/library/gate/"+sha+".json")
	u := regexp.MustCompile(`why := fmt\.Sprintf\("(gate が判定できずに出した問い[^"]*)",`).FindStringSubmatch(read("merge.go"))
	if u == nil {
		t.Fatal("merge.go に gate が判定できずに出した問いを閉じる答えが見つからない")
	}
	unjudged := fmt.Sprintf(u[1], sha[:12], "/k/issues/S-0001/library/gate/"+sha+".json")
	// head が動いて gate を回し直す前に閉じた答えは、前のバージョンの headMoved が書いた（今は書かない。ADR-0068 決めたこと 8）。
	// 前のバージョンが書いた答えを読めることを見る
	moved := fmt.Sprintf("PR の head が gate のあとに動いた（%s → %s）。gate が今の head で回し直す", sha[:12], strings.Repeat("2", 12))
	if strings.Contains(read("merge.go"), "動いた（%s → %s）。gate が今の head で回し直す") {
		t.Error("merge.go が head の動きで gate の問いを閉じる答えをまた書いている（取り込みの形の head では閉じない。ADR-0068 決めたこと 8）")
	}
	h := regexp.MustCompile(`why := fmt\.Sprintf\("(Chief of Staff が PR を止めた[^"]*)",`).FindStringSubmatch(read("merge.go"))
	if h == nil {
		t.Fatal("merge.go に止めたときに gate の問いを閉じる答えが見つからない")
	}
	held := fmt.Sprintf(h[1], "S-0002")
	r := regexp.MustCompile(`c\.closeGateQuestions\(fmt\.Sprintf\("(repo が仕組みの働かない repo に変わった[^"]*)",`).FindStringSubmatch(read("merge.go"))
	if r == nil {
		t.Fatal("merge.go に repo が働かない repo に変わって gate の問いを閉じる答えが見つからない")
	}
	lost := fmt.Sprintf(r[1], "ruleset が base の最新も印 andon/gate も求めていない")
	// 作業中に戻った課題の gate の問いを settle が閉じた答え（ADR-0083 決めたこと 5）
	d := regexp.MustCompile(`const DoingGateAnswer = "([^"]*)"`).FindStringSubmatch(read("settle.go"))
	if d == nil || !strings.Contains(read("settle.go"), "c.closeQuestion(name, q.Status, DoingGateAnswer)") {
		t.Fatal("settle.go に作業中に戻った課題の gate の問いを閉じる答えが見つからない")
	}
	doing := d[1]
	// gate が新しい review の行で決めたとき、前の行で出た今の head の問いを閉じた答え（ADR-0083 決めたこと 8）
	rr := regexp.MustCompile(`why := fmt\.Sprintf\("(担当が作業中に戻してからレビュー待ちに戻した。gate が今の head[^"]*)",`).FindStringSubmatch(read("merge.go"))
	if rr == nil {
		t.Fatal("merge.go に前の review の行で出た今の head の gate の問いを閉じる答えが見つからない")
	}
	returned := fmt.Sprintf(rr[1], sha[:12], "/k/issues/S-0001/library/gate/"+sha+".json")
	// gate の判定から問いを置くまでの間に担当が review へ戻し、前の行の判定の問いをすぐ閉じた答え（ADR-0083 決めたこと 3・8）
	ra := regexp.MustCompile(`why := fmt\.Sprintf\("(担当が作業中に戻してからレビュー待ちに戻した。前の[^"]*)",`).FindStringSubmatch(read("merge.go"))
	if ra == nil {
		t.Fatal("merge.go に判定の間に review へ戻した課題の gate の問いを閉じる答えが見つからない")
	}
	raced := fmt.Sprintf(ra[1], "/k/issues/S-0001/library/gate/"+sha+".json")
	for _, a := range []string{merged, regated, unjudged, moved, held, lost, doing, returned, raced} {
		if !machineGateAnswer(a) {
			t.Errorf("機械が閉じた答えを見分けない: %q", a)
		}
	}
	for _, a := range []string{"オーナーが PR を読んでマージする", "担当に直させる（理由を Chief of Staff が返す）", merged + "。でも次からは直させる", "PR の head が動いた（前のはだめ）", "gate が判定できずに出した問い。でもマージする", "Chief of Staff が PR を止めた（理由の課題 S-0002）", doing + "。でもマージする", "担当が作業中に戻してからレビュー待ちに戻した。でもマージする", raced + "。でもマージする"} {
		if machineGateAnswer(a) {
			t.Errorf("オーナーの答えを機械の答えと見分けた: %q", a)
		}
	}
}
