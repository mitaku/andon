package prartifact

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// 外へ出す前に省く規則（ADR-0085 決めたこと 10）を、規則の見ていない書き方で素通りさせない。Text が省くか、省けなくても
// Found が見つけて、その Artifact を出さない。どちらでもなければ、セルの中の語が外へ出る。
func TestScrubVariants(t *testing.T) {
	s := scrubber()
	s.Prefixes = append(s.Prefixes, "A")
	cases := []string{
		"file:///workspace/projects/x/kanban/notes.md",                        // URL の頭の / の続き
		"see //workspace/projects/x",                                          // / が 2 つ
		"/opt/andon-aqua/aqua.yaml",                                           // 根のあとに - が続く
		"見たのは /workspace。",                                                    // 根のあとに句点
		"name S-0012_run and x_S-0013",                                        // 下線でつないだ課題番号
		"s-0012 を見た",                                                          // 小文字の課題番号
		"Ｓ－００１２ を見た",                                                          // 全角の課題番号
		"記録は %2Fworkspace%2Fprojects%2Fx",                                     // URL エンコードしたパス
		"tok" + "en=ghp" + "\u2060" + "_0123456789abcdefghijABCDEFGHIJ012345", // 見えない字で割った秘密
		"pass" + "word=" + "\u00ad" + "hunter2hunter2hunter2",                 // soft hyphen で割った秘密
		"A-1274 を直した",                                                         // 同じセルのほかのプロジェクトの頭
	}
	for _, c := range cases {
		out, _ := s.Text(c)
		body := esc(out)
		if _, found := s.Found(body); found {
			continue // 出さない（省けなかったが、外へは出ない）
		}
		for _, leak := range []string{"workspace", "andon-aqua", "0012", "０１２", "0013", "hunter2", "abcdefghij", "1274"} {
			if strings.Contains(c, leak) && strings.Contains(out, leak) {
				t.Errorf("%q: 省かず、Found も見つけない: %q", c, out)
			}
		}
	}
}

// レビュアーの worktree（課題の worktree の名前に -r1 を足したもの）のパスを、課題の worktree の相対パスと取り違えて崩さない。
func TestScrubSiblingWorktree(t *testing.T) {
	s := scrubber()
	out, n := s.Text("/work/tree/sample-site-S-0012-r1/internal/x.go を読んだ")
	if strings.Contains(out, "-r1") || n == 0 || !strings.Contains(out, Omitted) {
		t.Errorf("兄弟の worktree のパスを省いた印なしに崩す: %q（%d）", out, n)
	}
	out, _ = s.Text("/work/tree/sample-site-S-0012/internal/x.go と /work/tree/sample-site-S-0012")
	if out != "internal/x.go と ." {
		t.Errorf("自分の worktree のパスを相対パスに直さない: %q", out)
	}
}

// セルの名前を省かないのは、repo の名前がセルの名前と同じときだけ（含むだけなら省く）。
func TestScrubCellInRepo(t *testing.T) {
	if s := NewScrubber("", nil, "web", "github.com/example/website"); s.Cell != "web" {
		t.Errorf("repo の名前がセルの名前を含むだけで、セルの名前を見なくなる")
	}
	if s := NewScrubber("", nil, "andon", "github.com/example/andon"); s.Cell != "" {
		t.Errorf("repo の名前と同じセルの名前を省く")
	}
}

// 証拠の文が別の記録（記録 12）を指すとき、行の run（記録 1）を足し忘れない。記録の commit が空なら、判定した commit と
// 同じとは書かない。
func TestVerificationRunRef(t *testing.T) {
	m := &Material{Head: headSHA,
		Acceptance: []contract.Acceptance{{ID: "1", Result: "pass", Evidence: "記録 12 を見た", Run: ptr(1)}},
		Runs:       []contract.Run{{ID: 1, Command: []string{"true"}, Expect: "pass", StartedAt: "2026-12-16T05:00:00Z"}},
	}
	body, _ := Verification(m, scrubber())
	if !strings.Contains(body, "記録 12 を見た（記録 1）") {
		t.Errorf("行の run を足さない:\n%s", body)
	}
	if !strings.Contains(body, "commit が記録に無い") {
		t.Errorf("commit の無い記録に注が無い:\n%s", body)
	}
}

// レビュアーの課題の並び: 作った時刻の無い課題が混ざっても、入力の順によらず同じ並び（作った時刻の順、無いものは後ろで id の順）。
func TestByCreatedTotal(t *testing.T) {
	tasks := []ledger.Issue{
		{"id": "S-0003", "created": "2026-12-16T03:00:00Z"},
		{"id": "S-0001"},
		{"id": "S-0002", "created": "2026-12-16T01:00:00Z"},
	}
	want := "S-0002,S-0003,S-0001"
	for _, in := range [][]string{{"S-0003", "S-0001", "S-0002"}, {"S-0001", "S-0002", "S-0003"}, {"S-0002", "S-0003", "S-0001"}} {
		if got := strings.Join(byCreated(in, tasks), ","); got != want {
			t.Errorf("%v → %s（want %s）", in, got, want)
		}
	}
}

// 判定より後に作ったレビュアーの回は、判定した commit の「レビュー」に入れない。
func TestRoundsBeforeGate(t *testing.T) {
	tasks := []ledger.Issue{
		{"id": "S-0002", "created": "2026-12-16T01:00:00Z"},
		{"id": "S-0003", "created": "2026-12-16T09:00:00Z"},
	}
	got := beforeGate([]string{"S-0002", "S-0003"}, tasks, "2026-12-16T05:00:00Z")
	if strings.Join(got, ",") != "S-0002" {
		t.Errorf("判定より後の回を入れる: %v", got)
	}
}

// 24 時間の線（dispatcher が拾う課題の時刻の線）。
func TestFresh(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for at, want := range map[string]bool{
		"2026-12-16T11:00:00Z": true, "2026-12-15T12:00:00Z": true, "2026-12-15T11:59:59Z": false, "": false, "2026-12-16": false,
	} {
		if Fresh(at, now) != want {
			t.Errorf("Fresh(%q) != %v", at, want)
		}
	}
}

// 作り終えた本文に残った語は、その Artifact を出さない印（Error）になる。
func TestBuildMarksLeft(t *testing.T) {
	s := scrubber()
	m := &Material{Head: headSHA, Acceptance: []contract.Acceptance{{ID: "1", Result: "pass", Evidence: "Ｓ－００１２ の検査"}}}
	bs := Build(m, s)
	if len(bs) != 1 || bs[0].Error == "" {
		t.Errorf("残った課題番号で出さない印が付かない: %+v", bs)
	}
}

// 同じセルのほかのプロジェクトの課題番号の頭も、省く頭に入れる（kanban の課題の置き場の名前から読む）。
func TestPrefixesAcrossProjects(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("ANDON_WORKSPACE", ws)
	t.Setenv("HOME", t.TempDir())
	for _, d := range []string{"projects/app/kanban/issues/S-0001", "projects/other/kanban/issues/Q-0007"} {
		if err := os.MkdirAll(filepath.Join(ws, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, err := prefixes(ledger.At(filepath.Join(ws, "projects/app/kanban")), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "Q") {
		t.Errorf("ほかのプロジェクトの頭が無い: %v", got)
	}
}
