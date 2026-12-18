package issue

import (
	"encoding/json"
	"runtime"

	"andon/internal/ledger/ledgertest"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitWT は fixture の worktree で git を打つ（作者は固定、ユーザーの設定は読まない）。
func (f *fixture) gitWT(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", f.wt}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.Output()
	if err != nil {
		f.t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// commitLines は今の HEAD を origin の既定の branch（origin/HEAD）にし、その先に files（パス → 行数）を足した commit を置く。
// noOrigin なら origin/HEAD を置かない（手元の差分を数えられない形）。HEAD・PR の head・報告の commit をその commit に合わせる。
func (f *fixture) commitLines(files map[string]int, noOrigin bool) {
	f.t.Helper()
	if !noOrigin {
		f.gitWT("update-ref", "refs/remotes/origin/main", "HEAD")
		f.gitWT("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	}
	for rel, n := range files {
		p := filepath.Join(f.wt, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			f.t.Fatal(err)
		}
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "line %d\n", i)
		}
		if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	f.gitWT("add", "-A")
	f.gitWT("commit", "-q", "-m", "mine")
	f.head = f.gitWT("rev-parse", "HEAD")
	f.prHead = f.head
	f.report = `{"commit": "` + f.head + `", "pr": "https://github.com/example/app/pull/7"}`
}

// 1回目の review-request は、手元の差分が線（size_review_lines。repo の package/gate.json では 500）に届かなければ、反論の段の行の
// 無い報告でも通る。線以上（線ちょうどを含む）なら、行数と線を添えて断り、report.json も報告も書かない。review が off で差分が
// レベル B の課題も同じ。tests の下だけの変更は 0 行と数える。手元の差分を数えられなければ、行が無ければ断り、行があれば通る
// （ADR-0088 決めたこと 2・3、受け入れ条件 1・2）。
func TestReviewRequestRebuttalByLines(t *testing.T) {
	for _, c := range []struct {
		name, review, prFile, stdin string
		files                       map[string]int
		noOrigin                    bool
		want                        string // 空なら通る
	}{
		{name: "on・499 行は行なしで通る", review: "on", prFile: "docs/a.md", files: map[string]int{"docs/a.md": 499}},
		{name: "on・500 行（線ちょうど）は断る", review: "on", prFile: "docs/a.md", files: map[string]int{"docs/a.md": 500}, want: "は 500 行で、線の 500 行以上"},
		{name: "on・501 行は断る", review: "on", prFile: "docs/a.md", files: map[string]int{"docs/a.md": 300, "internal/x.go": 201}, want: "は 501 行で、線の 500 行以上"},
		{name: "on・tests の下だけは 0 行で通る", review: "on", prFile: "docs/a.md", files: map[string]int{"tests/x.sh": 900}},
		{name: "on・tests を除いて 499 行なら通る", review: "on", prFile: "docs/a.md", files: map[string]int{"tests/x.sh": 900, "internal/x.go": 499}},
		{name: "off・レベル B・499 行は行なしで通る", review: "off", prFile: "internal/issue/start_test.go", files: map[string]int{"internal/x.go": 499}},
		{name: "off・レベル B・500 行は断る", review: "off", prFile: "internal/issue/start_test.go", files: map[string]int{"internal/x.go": 500}, want: "は 500 行で、線の 500 行以上"},
		{name: "on・数えられなければ断る", review: "on", prFile: "docs/a.md", files: map[string]int{"docs/a.md": 3}, noOrigin: true, want: "手元の差分の行数を数えられず、段が要らないと決められない"},
		{name: "on・数えられなくても行があれば通る", review: "on", prFile: "docs/a.md", files: map[string]int{"docs/a.md": 3}, noOrigin: true, stdin: rebutted},
		{name: "on・500 行でも行があれば通る", review: "on", prFile: "docs/a.md", files: map[string]int{"docs/a.md": 500}, stdin: rebutted},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.commitLines(c.files, c.noOrigin)
			f.task["review"] = c.review
			f.prFile = c.prFile
			f.writePRFiles()
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			f.write("kanban/log.jsonl", "")
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.write("kanban/issues/T-0001/report.md", "## Report\n直した。\n")
			f.write("prhead", f.prHead+"\n")
			stdin := c.stdin
			if stdin == "" {
				stdin = "## Report\n直した。\n"
			}
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(stdin), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.want == "" {
				if rc != 0 || reported != nil || !strings.Contains(string(report), `"round": 1`) {
					t.Fatalf("通るはずが: rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), report)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), "1回目のレビューは反論の段（worker skill §4）を通してから頼む") || !strings.Contains(errb.String(), c.want) {
				t.Fatalf("want rc 1 with %q, got rc=%d err=%q", c.want, rc, errb.String())
			}
			if strings.Count(strings.TrimSpace(errb.String()), "\n") != 0 {
				t.Fatalf("断る理由が1行でない: %q", errb.String())
			}
			if reported == nil || string(report) != f.report {
				t.Fatalf("断ったのに書いた: reported=%v report=%s", reported == nil, report)
			}
		})
	}
}

// PR の無い課題の andon issue report は、手元の差分が線以上なら、review の値によらず、反論の段が要ることを1行出す。線に届かなければ
// 出さない。PR を出したあと・gate の回らない課題では出さない（ADR-0088 決めたこと 4、受け入れ条件 3）。review が off の課題に出す
// 「gate はレビューを求める見込み」の行は、反論の段を言わない。
func TestReportTellsRebuttal(t *testing.T) {
	const tell = "1回目のレビューを頼む前に反論の段（worker skill §4。手順は /opt/andon/skills/worker/rebuttal.md）を通し"
	for _, c := range []struct {
		name, review string
		files        map[string]int
		pr           bool
		profile      string
		noOrigin     bool
		want         bool
	}{
		{name: "on・500 行は出す", review: "on", files: map[string]int{"internal/x.go": 500}, want: true},
		{name: "off・500 行は出す", review: "off", files: map[string]int{"internal/x.go": 500}, want: true},
		{name: "on・499 行は出さない", review: "on", files: map[string]int{"internal/x.go": 499}},
		{name: "off・499 行は出さない", review: "off", files: map[string]int{"internal/x.go": 499}},
		{name: "tests の下は数えない", review: "on", files: map[string]int{"tests/x.sh": 900}},
		{name: "PR を出したあとは出さない", review: "on", files: map[string]int{"internal/x.go": 500}, pr: true},
		{name: "レビュアーの課題には出さない", review: "on", files: map[string]int{"internal/x.go": 500}, profile: "codex-review"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.commitLines(c.files, c.noOrigin)
			f.task["repo"] = "github.com/example/app"
			f.task["review"] = c.review
			if c.profile != "" {
				f.task["profile"] = c.profile
				f.task["parent"] = "T-0009"
			}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			f.write("kanban/log.jsonl", "")
			args := []string{"report", "T-0001"}
			if c.pr {
				args = append(args, "--pr", "https://github.com/example/app/pull/7")
			}
			var out, errb bytes.Buffer
			if rc := Main(args, strings.NewReader("## Report\n"), &out, &errb); rc != 0 {
				t.Fatalf("報告を書けない: rc=%d err=%q", rc, errb.String())
			}
			if got := strings.Count(out.String(), tell); got != map[bool]int{true: 1, false: 0}[c.want] {
				t.Fatalf("反論の段の知らせが %d 行（want %v）: out=%q err=%q", got, c.want, out.String(), errb.String())
			}
			if c.want && !strings.Contains(out.String(), "は 500 行で 500 行以上") {
				t.Fatalf("知らせに行数と線が無い: %q", out.String())
			}
			if strings.Contains(out.String(), "gate はレビューを求める見込み。PR を出す前に反論の段") {
				t.Fatalf("review が off の見込みの行が反論の段を言う: %q", out.String())
			}
		})
	}
}

// 手元の差分を数えられない（origin/HEAD が無い）課題の報告は、書けたうえで、段が要るとみなす理由を stderr に1行出す。
func TestReportTellsRebuttalUncountable(t *testing.T) {
	f := newFixture(t)
	f.commitLines(map[string]int{"internal/x.go": 3}, true)
	f.task["repo"] = "github.com/example/app"
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	f.write("list.json", js([]any{f.task}))
	f.write("kanban/log.jsonl", "")
	var out, errb bytes.Buffer
	if rc := Main([]string{"report", "T-0001"}, strings.NewReader("## Report\n"), &out, &errb); rc != 0 {
		t.Fatalf("報告を書けない: rc=%d err=%q", rc, errb.String())
	}
	if !strings.Contains(errb.String(), "手元の差分の行数を数えられない（1回目のレビューの前に反論の段が要るとみなす") {
		t.Fatalf("数えられない理由が出ない: err=%q", errb.String())
	}
}

// 線は条件表の size_review_lines から読む（定数の 500 ではない）。積んだ課題は Chief of Staff が書いた分かれ目（stacked_base）から
// 数え、前の課題の変更を数えない（ADR-0088 決めたこと 3）。反論の段で出た疑い（線を定数にしても・分かれ目を無視しても通る）を守る。
func TestRebuttalLineFromTableAndStackedBase(t *testing.T) {
	for _, c := range []struct {
		name    string
		limit   int  // 0 なら repo の package/gate.json のまま
		stacked bool // 前の課題の 600 行の上に積む
		lines   int
		want    bool // 断るか
	}{
		{name: "条件表の線 100 で 150 行は断る", limit: 100, lines: 150, want: true},
		{name: "条件表の線 1000 で 600 行は通る", limit: 1000, lines: 600},
		{name: "積んだ課題は分かれ目からの 100 行で通る", stacked: true, lines: 100},
		{name: "積んだ課題でも分かれ目から 500 行なら断る", stacked: true, lines: 500, want: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			if c.limit > 0 {
				_, file, _, _ := runtime.Caller(0)
				b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "package", "gate.json"))
				if err != nil {
					t.Fatal(err)
				}
				var m map[string]any
				if err := json.Unmarshal(b, &m); err != nil {
					t.Fatal(err)
				}
				m["size_review_lines"] = c.limit
				home := t.TempDir()
				f.t.Setenv("ANDON_HOME", home)
				if err := os.WriteFile(filepath.Join(home, "gate.json"), []byte(js(m)), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			log := ""
			if c.stacked {
				f.commitLines(map[string]int{"internal/prev.go": 600}, false)
				f.task["stacked_on"] = "T-0009"
				f.task["stacked_base"] = f.head
				log = js(map[string]any{"at": "2026-11-20T00:00:00Z", "by": f.by, "id": "T-0001", "change": map[string]any{"stacked_on": "T-0009", "stacked_base": f.head}})
				f.gitWT("commit", "-q", "--allow-empty", "-m", "noop") // origin/HEAD を前の課題の手前に残したまま進める
				f.commitLines(map[string]int{"internal/x.go": c.lines}, true)
			} else {
				f.commitLines(map[string]int{"internal/x.go": c.lines}, false)
			}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			if log != "" {
				log = ledgertest.Log(t, log)
			}
			f.write("kanban/log.jsonl", log)
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.write("prhead", f.prHead+"\n")
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader("## Report\n直した。\n"), &out, &errb)
			refused := rc == 1 && strings.Contains(errb.String(), "1回目のレビューは反論の段（worker skill §4）を通してから頼む")
			if refused != c.want || (!c.want && rc != 0) {
				t.Fatalf("断る=%v を期待: rc=%d err=%q", c.want, rc, errb.String())
			}
			if c.want && c.limit > 0 && !strings.Contains(errb.String(), fmt.Sprintf("線の %d 行以上", c.limit)) {
				t.Fatalf("条件表の線を出さない: %q", errb.String())
			}
		})
	}
}
