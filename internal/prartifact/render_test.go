package prartifact

import (
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger"
)

const (
	headSHA  = "1111111111111111111111111111111111111111"
	otherSHA = "2222222222222222222222222222222222222222"
	nextSHA  = "3333333333333333333333333333333333333333"
)

func ptr[T any](v T) *T { return &v }

func scrubber() *Scrubber {
	s := NewScrubber("/work/tree/sample-site-S-0012", []string{"S"}, "cell-blue", "github.com/example/sample-site")
	s.Roots = append(s.Roots, "/work")
	return s
}

// ADR-0085 受け入れ条件 6（ADR-0085 決めたこと 6）: 「検証」に検査の出力の文字が入らず、library/runs/2.log は記録 2 を指す形になり、
// 記録の commit が判定した head と違う行と、commit していない変更のある木で撮った行には、そのことが書いてある。
func TestVerification(t *testing.T) {
	const output = "--- FAIL: TestSecretOutput (0.00s) output-only-marker"
	m := &Material{
		Head: headSHA,
		Acceptance: []contract.Acceptance{
			{ID: "1", Result: "pass", Evidence: "go test ./internal/gate/ の出力 library/runs/2.log", Run: ptr(2), Text: ptr("欄のある JSON と無い JSON で判定が同じ。")},
			{ID: "2", Result: "manual", Evidence: "メンテナーが PR の画面で見る"},
			{ID: "3", Result: "fail", Evidence: "runs/3.json", Run: ptr(3)},
		},
		Runs: []contract.Run{
			{ID: 2, Command: []string{"go", "test", "./internal/gate/"}, Expect: "pass", ExitCode: 0, Commit: headSHA, StartedAt: "2026-12-16T05:00:00Z", Output: "runs/2.log"},
			{ID: 3, Command: []string{"bash", "tests/schema.sh"}, Expect: "fail", ExitCode: 1, Commit: otherSHA, Dirty: ptr(true), StartedAt: "2026-12-16T05:01:00Z", Output: "runs/3.log"},
		},
	}
	body, ok := Verification(m, scrubber())
	if !ok {
		t.Fatal("材料があるのに出さない")
	}
	for _, want := range []string{
		"# 検証", "`111111111111`", "欄のある JSON と無い JSON で判定が同じ。", "| 1 |", "通した", "メンテナーが見る", "通せない",
		"go test ./internal/gate/ の出力 記録 2",
		"| 記録 2 | <code>go test ./internal/gate/</code> | 0 | 通る見込み | `111111111111` |",
		"| 記録 3 |", "落ちる見込み", "判定した commit（111111111111）と違う commit で撮った", "commit していない変更のある作業ツリーで撮った",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("「検証」に %q が無い:\n%s", want, body)
		}
	}
	for _, bad := range []string{"runs/2.log", "runs/3.json", "library/", output, "output-only-marker"} {
		if strings.Contains(body, bad) {
			t.Errorf("「検証」に %q が残る:\n%s", bad, body)
		}
	}
	// 当たる場合: 記録の commit が head と同じ行には、違うと書かない
	if strings.Count(body, "と違う commit で撮った") != 1 {
		t.Errorf("head と同じ commit の行にも違うと書く:\n%s", body)
	}
	// fail を期待して command が見つからない（127）記録は、終了コードが見込みと違うと書く
	b127, _ := Verification(&Material{Head: headSHA, Runs: []contract.Run{{ID: 4, Command: []string{"bash", "-c", "no-such"}, Expect: "fail", ExitCode: 127, Commit: headSHA, StartedAt: "2026-12-16T05:02:00Z"}}}, scrubber())
	if !strings.Contains(b127, "終了コードが見込みと違う") {
		t.Errorf("127 の fail の記録を見込みどおりと書く:\n%s", b127)
	}
	// 受け入れ条件も記録も無ければ出さない
	if _, ok := Verification(&Material{Head: headSHA}, scrubber()); ok {
		t.Error("受け入れ条件も記録も無いのに出す")
	}
	// text が無ければ番号と証拠の文だけ
	b2, _ := Verification(&Material{Head: headSHA, Acceptance: []contract.Acceptance{{ID: "4", Result: "pass", Evidence: "x"}}}, scrubber())
	if !strings.Contains(b2, "| 4 | — | 通した | x |") {
		t.Errorf("text の無い行の形が違う:\n%s", b2)
	}
}

// ADR-0085 受け入れ条件 6（ADR-0085 決めたこと 7）: 「レビュー」は、次の回で同じファイルの指摘が無くなった指摘に「次の回では指摘が無い」と書き、
// 「直した」とは書かない。見送りは理由を書く。text の無い指摘は重さとファイルと行だけ。
func TestReview(t *testing.T) {
	m := &Material{
		Head: nextSHA,
		Rounds: []Round{
			{Commit: otherSHA, Findings: []contract.Finding{
				{Severity: "major", File: "a.go", Line: ptr(3), Text: ptr("空の入力を渡すと、黙って先へ進む。")},
				{Severity: "minor", File: "b.go", Line: ptr(9)},
				{Severity: "minor", File: "c.go", Line: ptr(1)},
			}},
			{Commit: nextSHA, Findings: []contract.Finding{{Severity: "minor", File: "b.go", Line: ptr(12)}}, Checked: []string{"前の回の a.go の指摘の入力を当て直し、止まることを確かめた。"}},
		},
		Waived: []contract.Waived{{Severity: "minor", File: "c.go", Line: ptr(1), Reason: "直すと呼び出し元が増えるので見送る"}},
	}
	body, ok := Review(m, scrubber())
	if !ok {
		t.Fatal("レビューがあるのに出さない")
	}
	for _, want := range []string{
		"# レビュー", "（2 回）", "## 1 回目（commit `222222222222`）", "## 2 回目（commit `333333333333`）",
		"| major | a.go:3 | 空の入力を渡すと、黙って先へ進む。 | 次の回（`333333333333`）では指摘が無い |",
		"| minor | b.go:9 | — | 次の回（`333333333333`）にも同じファイルの指摘がある |",
		"| minor | c.go:1 | — | 見送り: 直すと呼び出し元が増えるので見送る |",
		"- 前の回の a.go の指摘の入力を当て直し、止まることを確かめた。",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("「レビュー」に %q が無い:\n%s", want, body)
		}
	}
	if strings.Contains(body, "直した") {
		t.Errorf("「レビュー」が直したと書く:\n%s", body)
	}
	if _, ok := Review(&Material{Head: headSHA}, scrubber()); ok {
		t.Error("レビューが無いのに出す")
	}
	b2, _ := Review(&Material{Head: headSHA, Rounds: []Round{{Commit: headSHA}}}, scrubber())
	if !strings.Contains(b2, "指摘は無い。") {
		t.Errorf("指摘の無い回の形が違う:\n%s", b2)
	}
}

// ADR-0085 受け入れ条件 7（ADR-0085 決めたこと 10。「検証」と「レビュー」の分）: セルのパス・課題番号・秘密の形・セルの名前を入れた材料で作った
// 「検証」と「レビュー」に、どれも残らず、省いた印がある。worktree のパスは repo の中の相対パスになる。Markdown と HTML の記号と @ は効かない。
func TestScrubbed(t *testing.T) {
	token := "ghp" + "_" + "0123456789abcdefghijABCDEFGHIJ012345" // repo の文字列に秘密の形を置かない（tests/public.sh）
	dirty := []string{
		"/workspace/projects/sample-site/kanban/issues/S-0012/library/runs/2.log",
		"S-0012",
		token,
		"cell-blue",
		"/tmp/andon-check.xyz/out.txt",
	}
	m := &Material{
		Head: headSHA,
		Acceptance: []contract.Acceptance{{ID: "1", Result: "pass", Run: ptr(1),
			Evidence: "S-0012 の検査を cell-blue で打った。token=" + token + " を /workspace/projects/sample-site/kanban/issues/S-0012/library/runs/2.log に",
			Text:     ptr("課題 S-0012 の <b>条件</b> @maintainer [link](https://example.com)")}},
		Runs: []contract.Run{{ID: 1, Command: []string{"bash", "-c", "go test ./... > /tmp/andon-check.xyz/out.txt", "/work/tree/sample-site-S-0012/internal/x"}, Expect: "pass", Commit: headSHA, StartedAt: "2026-12-16T05:00:00Z"}},
		Rounds: []Round{{Commit: headSHA,
			Findings: []contract.Finding{{Severity: "major", File: "a.go", Line: ptr(1), Text: ptr("S-0013 と同じく /opt/andon-home/.config/x を読む。cell-blue の上で起きる。")}},
			Checked:  []string{"Bearer abcdefghijklmnopqrstuvwxyz0123456789 で S-0011 を確かめた"}}},
		Waived: []contract.Waived{{Severity: "major", File: "a.go", Line: ptr(1), Reason: "S-0014 で直す"}},
	}
	s := scrubber()
	for _, b := range Build(m, s) {
		if b.Error != "" {
			t.Errorf("%s: 省いたあとにまだ残ると判定した: %s\n%s", b.Name, b.Error, b.Body)
		}
		for _, d := range append(dirty, "S-0011", "S-0013", "S-0014", "abcdefghijklmnopqrstuvwxyz0123456789", "/opt/andon-home", "/work/tree", "<b>", "@maintainer", "[link]") {
			if strings.Contains(b.Body, d) {
				t.Errorf("%s に %q が残る:\n%s", b.Name, d, b.Body)
			}
		}
		if !strings.Contains(b.Body, Omitted) {
			t.Errorf("%s に省いた印が無い:\n%s", b.Name, b.Body)
		}
	}
	v, _ := Verification(m, s)
	for _, want := range []string{"internal/x", "外では打ち直せない", "&lt;b&gt;", "@" + zwsp + "maintainer", `\[link\]`} {
		if !strings.Contains(v, want) {
			t.Errorf("「検証」に %q が無い:\n%s", want, v)
		}
	}
	// 当たる場合: 省かずに作った本文は、作り終えたあとの確かめに当たって出さない
	raw := Body{Name: NameVerification, Body: "記録は /workspace/x と S-0012 と " + token}
	if what, found := s.Found(raw.Body); !found {
		t.Error("当たる場合: セルの中の語を残した本文が確かめを通る")
	} else if what == "" {
		t.Error("何が残ったかを言わない")
	}
	// 効かない形にした記号の形でも、確かめは当たる（\ を足した課題番号・&lt; で包んだパス）
	for _, probe := range []string{`S\-0012`, "&lt;/tmp/x&gt;", `\_/workspace/a`} {
		if _, found := s.Found(probe); !found {
			t.Errorf("記号を効かない形にした %q を確かめが見逃す", probe)
		}
	}
	// セルの名前が repo の名前に含まれるとき（Andon を開発するセル）は、もう外に出ている語として残す
	own := NewScrubber("", []string{"A"}, "andon", "github.com/example/andon")
	if got, _ := own.Text("bash tests/andon-issue.sh"); got != "bash tests/andon-issue.sh" {
		t.Errorf("repo の名前と同じセルの名前を省く: %q", got)
	}
	if got, _ := s.Text("ssh cell-blue.local"); strings.Contains(got, "cell-blue") {
		t.Errorf("セルの名前を省かない: %q", got)
	}
}

// 返したレビュアーを片付けると updated が書き換わるので、「レビュー」の回は作った順に並べる。findings.json の読めない回は、
// 黙って落とさず読めない回として数え、前の回の扱いに次の回のことを書かない。
func TestRoundsOrderAndUnreadable(t *testing.T) {
	tasks := []ledger.Issue{
		{"id": "S-0020", "created": "2026-12-16T02:00:00Z", "updated": "2026-12-16T09:00:00Z"},
		{"id": "S-0021", "created": "2026-12-16T03:00:00Z", "updated": "2026-12-16T04:00:00Z"},
		{"id": "S-0009", "created": "2026-12-16T03:00:00Z"},
	}
	if got := byCreated([]string{"S-0021", "S-0020", "S-0009"}, tasks); strings.Join(got, ",") != "S-0020,S-0009,S-0021" {
		t.Errorf("作った順（同じなら id の順）に並ばない: %v", got)
	}
	m := &Material{Head: headSHA, Rounds: []Round{
		{Commit: otherSHA, Findings: []contract.Finding{{Severity: "major", File: "a.go", Line: ptr(1)}}},
		{Unreadable: true},
	}}
	body, ok := Review(m, scrubber())
	if !ok || !strings.Contains(body, "## 2 回目\n\nこの回の指摘の記録は読めない。") || !strings.Contains(body, "| major | a.go:1 | — | — |") {
		t.Errorf("読めない回の形が違うか、前の回に次の回のことを書く:\n%s", body)
	}
}
