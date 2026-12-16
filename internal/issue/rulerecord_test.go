package issue

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ruleAgents は、決まり｜守らせるもの の表を持つ AGENTS.md（作法の行を足す前）。
const ruleAgents = "# AGENTS.md\n\n## 検査を回す\n\n| 決まり | 守らせるもの |\n|---|---|\n" +
	"| テストは `go test ./...` で回す。 | `.github/workflows/go.yml`。 |\n" +
	"| `tests/` の下の検査を足すときは、先に `tests/README.md` を読む。 | 無し。読んだかを見るものが無い。 |\n\n## 約束と文書\n\n本文。\n"

// rulePracticeRows は、作法の行を表に足して記録を足さなかった PR（決定の記録の置き場を持つ repo で、AGENTS.md の表の末尾に 4 行を足した）の行の形。
var rulePracticeRows = []string{
	"| `--json` の欄を字面で照らさない偽の `gh` の `pr view` は、置いた種類の読みにだけ答える。 | 一部だけ。偽の `gh` の自己確認が見る。 |",
	"| Go の regexp の判定を jq に写すときは、`\\s` を使わず、空白の字の組を明示する。 | 無し。書き方の決まりで、見るものが無い。 |",
	"| kanban の `library/` の直下のファイルに書く道は、`OpenLibraryFile` で開く。 | 一部だけ。`go test ./...` が見る。 |",
	"| セルの入口の `--dry-run rebuild` の後段は、偽の image か偽の docker の継ぎ目で確かめる。 | 一部だけ。`tests/andon-init.sh` が見る。 |",
}

func withRows(rows ...string) string {
	return strings.Replace(ruleAgents, "\n\n## 約束と文書", "\n"+strings.Join(rows, "\n")+"\n\n## 約束と文書", 1)
}

// ruleRepo は、fixture の worktree を origin（既定の branch が main の bare）を持つ repo にし、main に base を、課題の branch に change を
// 1 commit ずつ置く（値が空の文字列のファイルは消す）。HEAD・PR の head・報告の commit・レビューの commit を課題の branch の先に合わせる。
func (f *fixture) ruleRepo(base, change map[string]string) {
	f.t.Helper()
	origin := filepath.Join(f.t.TempDir(), "origin.git")
	git := func(args ...string) string {
		c := exec.Command("git", append([]string{"-C", f.wt}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		out, err := c.CombinedOutput()
		if err != nil {
			f.t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", origin).CombinedOutput(); err != nil {
		f.t.Fatalf("git init: %v %s", err, out)
	}
	put := func(files map[string]string) {
		for rel, s := range files {
			p := filepath.Join(f.wt, rel)
			if s == "" {
				git("rm", "-q", "--", rel)
				continue
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				f.t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
				f.t.Fatal(err)
			}
		}
		git("add", "-A")
	}
	git("remote", "add", "origin", origin)
	put(base)
	git("commit", "-q", "-m", "base")
	git("push", "-q", "origin", "HEAD:refs/heads/main")
	git("fetch", "-q", "origin")
	git("checkout", "-q", "-b", "work")
	put(change)
	git("commit", "-q", "--allow-empty", "-m", "change")
	f.head = git("rev-parse", "HEAD")
	f.prHead = f.head
	f.findings = f.head
	f.report = `{"commit": "` + f.head + `", "pr": "https://github.com/example/app/pull/7"}`
	f.task["repo"] = "github.com/example/app"
}

const ruleRecordFile = "# 作法の行を足す\n\n- 日付: 2026-12-17\n- 出典: 作業の振り返り\n\n決めたこと。\n"

// 決定の記録の置き場を持つ repo で、表に行を足すか変える差分が記録を足さずに返されると、submit が止まる。
func TestReadyRefusesRuleRowsWithoutRecord(t *testing.T) {
	base := map[string]string{"AGENTS.md": ruleAgents, "docs/decisions/2026-01-01-sample.md": ruleRecordFile,
		"tests/README.md": "# tests\n\n## 検査の書き方\n\n| 決まり | 守らせるもの |\n|---|---|\n| 偽の gh を使う。 | 無し。 |\n"}
	typo := strings.Replace(ruleAgents, "先に `tests/README.md` を読む。", "先に `tests/README.md` を読む", 1)
	for _, c := range []struct {
		name   string
		base   map[string]string
		change map[string]string
		report string
		want   string
	}{
		{"AGENTS.md の表に 4 行足して記録が無い", base, map[string]string{"AGENTS.md": withRows(rulePracticeRows...)}, "",
			"表に行を 4 行足した（AGENTS.md）のに、決定の記録の置き場（docs/decisions/）に記録のファイルを足していない"},
		{"場面の文書の表に 1 行足して記録が無い", base, map[string]string{"tests/README.md": base["tests/README.md"] + "| 受け皿のフォルダ名を書かない。 | 無し。 |\n"}, "",
			"表に行を 1 行足した（tests/README.md）"},
		{"行を足して記録も足せば通す", base, map[string]string{"AGENTS.md": withRows(rulePracticeRows...), "docs/decisions/2026-12-17-practice-rows.md": ruleRecordFile}, "", ""},
		{"足した行は「決定の記録: 無し」の行でも通さない", base, map[string]string{"AGENTS.md": withRows(rulePracticeRows[0])},
			"## Report\n決定の記録: 無し。誤字を直しただけ。\n", "表に行を 1 行足した"},
		{"行を書き換えて記録が無い", base, map[string]string{"AGENTS.md": typo}, "", "表の行を 1 行書き換えた（AGENTS.md"},
		{"書き換えただけなら「決定の記録: 無し。<理由>」の行で通す", base, map[string]string{"AGENTS.md": typo}, "## Report\n- **決定の記録**： 無し。句点を足しただけ。\n", ""},
		{"理由の無い「決定の記録: 無し」の行では通さない", base, map[string]string{"AGENTS.md": typo}, "## Report\n決定の記録: 無し\n", "書き換えた"},
		{"## Report の外の「決定の記録: 無し」の行では通さない", base, map[string]string{"AGENTS.md": typo}, "## Report\n直した。\n## Next\n決定の記録: 無し。誤字。\n", "書き換えた"},
		{"コードフェンスの中の「決定の記録: 無し」の行では通さない", base, map[string]string{"AGENTS.md": typo}, "## Report\n```\n決定の記録: 無し。誤字。\n```\n", "書き換えた"},
		{"行を並べ替えて消すだけなら止めない", base, map[string]string{"AGENTS.md": strings.Replace(ruleAgents, "| テストは `go test ./...` で回す。 | `.github/workflows/go.yml`。 |\n", "", 1)}, "", ""},
		{"決まり｜守らせるもの でない表に足しても止めない", base, map[string]string{"docs/a.md": "| する | しない |\n|---|---|\n| 書く | 消す |\n"}, "", ""},
		{"コードフェンスの中の表は止めない", base, map[string]string{"docs/a.md": "```\n| 決まり | 守らせるもの |\n|---|---|\n| 例 | 無し |\n```\n"}, "", ""},
		{"表の文書の名前を変えただけなら止めない", base, map[string]string{"AGENTS.md": "", "docs/AGENTS.md": ruleAgents}, "", ""},
		{"1 行消して別の決まりを 1 行足すと「決定の記録: 無し」の行でも通さない", base,
			map[string]string{"AGENTS.md": withRows(rulePracticeRows[0]), "tests/README.md": "# tests\n\n## 検査の書き方\n\n| 決まり | 守らせるもの |\n|---|---|\n"},
			"## Report\n決定の記録: 無し。言い換え。\n", "表に行を 1 行足した"},
		{"表の行を別の文書へ移しただけなら止めない", base,
			map[string]string{"AGENTS.md": strings.Replace(ruleAgents, "| テストは `go test ./...` で回す。 | `.github/workflows/go.yml`。 |\n", "", 1),
				"tests/README.md": base["tests/README.md"] + "| テストは `go test ./...` で回す。 | `.github/workflows/go.yml`。 |\n"}, "", ""},
		{"先頭の | の無い行を場面の文書の表に足しても止める", base, map[string]string{"tests/README.md": base["tests/README.md"] + "受け皿のフォルダ名を書かない。 | 無し。 |\n"}, "", "表に行を 1 行足した（tests/README.md）"},
		{"雛形のままの「決定の記録: 無し。<理由>」の行では通さない", base, map[string]string{"AGENTS.md": typo}, "## Report\n決定の記録: 無し。<理由>\n", "書き換えた"},
		{"前の報告が無ければ理由にそう書く", base, map[string]string{"AGENTS.md": typo}, "", "前の報告が無いか読めない"},
		{"置き場へ rename したファイルは記録に数えない", map[string]string{"AGENTS.md": ruleAgents, "docs/decisions/2026-01-01-sample.md": ruleRecordFile, "docs/note.md": ruleRecordFile},
			map[string]string{"AGENTS.md": withRows(rulePracticeRows[0]), "docs/note.md": "", "docs/decisions/2026-12-17-moved.md": ruleRecordFile}, "", "表に行を 1 行足した"},
		{"空の記録は数えない", base, map[string]string{"AGENTS.md": withRows(rulePracticeRows[0]), "docs/decisions/2026-12-17-empty.md": "\n"}, "", "表に行を 1 行足した"},
		{"置き場の下のフォルダの記録は数えない", base, map[string]string{"AGENTS.md": withRows(rulePracticeRows[0]), "docs/decisions/sub/2026-12-17-x.md": ruleRecordFile}, "", "表に行を 1 行足した"},
		{"置き場を消す PR も止める", base, map[string]string{"AGENTS.md": withRows(rulePracticeRows[0]), "docs/decisions/2026-01-01-sample.md": ""}, "", "表に行を 1 行足した"},
		{"決定の記録の置き場を持たない repo は止めない", map[string]string{"AGENTS.md": ruleAgents}, map[string]string{"AGENTS.md": withRows(rulePracticeRows...)}, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.ruleRepo(c.base, c.change)
			if c.report != "" {
				f.write("kanban/issues/T-0001/report.md", c.report)
			}
			rc, errs, reviewed := f.ready()
			if c.want == "" {
				if rc != 0 || !reviewed {
					t.Fatalf("rc=%d reviewed=%v err=%q", rc, reviewed, errs)
				}
				return
			}
			if rc != 1 || reviewed || !strings.Contains(errs, c.want) {
				t.Fatalf("want rc 1 with %q, got rc=%d reviewed=%v err=%q", c.want, rc, reviewed, errs)
			}
			if strings.Count(strings.TrimSpace(errs), "\n") != 0 {
				t.Fatalf("断る理由が1行でない: %q", errs)
			}
		})
	}
}

// origin に聞けず分かれ目が引けなければ、記録が要らないと取り違えずに断る。
func TestReadyRuleRecordUnreadable(t *testing.T) {
	f := newFixture(t)
	f.ruleRepo(map[string]string{"AGENTS.md": ruleAgents, "docs/decisions/2026-01-01-sample.md": ruleRecordFile}, map[string]string{"AGENTS.md": withRows(rulePracticeRows[0])})
	if out, err := exec.Command("git", "-C", f.wt, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing.git")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	rc, errs, reviewed := f.ready()
	if rc != 1 || reviewed || !strings.Contains(errs, "決定の記録を足したかを確かめられない") {
		t.Fatalf("rc=%d reviewed=%v err=%q", rc, reviewed, errs)
	}
}

// 置き場を持たない repo では origin に聞かない（origin の無い checkout の課題を止めない）。
func TestReadyRuleRecordNoDecisionsNoOrigin(t *testing.T) {
	g := newFixture(t)
	g.ruleRepo(map[string]string{"AGENTS.md": ruleAgents}, map[string]string{"AGENTS.md": withRows(rulePracticeRows[0])})
	if out, err := exec.Command("git", "-C", g.wt, "remote", "remove", "origin").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if rc, errs, reviewed := g.ready(); rc != 0 || !reviewed {
		t.Fatalf("置き場の無い repo: rc=%d reviewed=%v err=%q", rc, reviewed, errs)
	}
}

// review-request も、レビューを頼む前に同じ確かめで止まり、報告を書かない。stdin の報告の「決定の記録: 無し」の行も読む。
func TestReviewRequestRefusesRuleRowsWithoutRecord(t *testing.T) {
	base := map[string]string{"AGENTS.md": ruleAgents, "docs/decisions/2026-01-01-sample.md": ruleRecordFile}
	typo := strings.Replace(ruleAgents, "先に `tests/README.md` を読む。", "先に `tests/README.md` を読む", 1)
	for _, c := range []struct {
		name, agents, stdin, prev, want string
	}{
		{"足した行で記録が無い", withRows(rulePracticeRows...), "## Report\n反論: 自分で。疑い 0 件。\n", "", "表に行を 4 行足した"},
		{"書き換えて記録が無い", typo, "## Report\n反論: 自分で。疑い 0 件。\n", "", "表の行を 1 行書き換えた"},
		{"stdin の「決定の記録: 無し」の行で通す", typo, "## Report\n反論: 自分で。疑い 0 件。\n決定の記録: 無し。句点だけ。\n", "", ""},
		{"stdin が空なら前の報告の「決定の記録: 無し」の行で通す", typo, "", "## Report\n反論: 自分で。疑い 0 件。\n決定の記録: 無し。句点だけ。\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.ruleRepo(base, map[string]string{"AGENTS.md": c.agents})
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			f.write("kanban/log.jsonl", "")
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.write("prhead", f.prHead+"\n")
			f.writePRFiles()
			if c.prev != "" {
				f.write("kanban/issues/T-0001/report.md", c.prev)
			}
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(c.stdin), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			if c.want == "" {
				if rc != 0 || !strings.Contains(string(report), `"round": 1`) {
					t.Fatalf("rc=%d err=%q report=%s", rc, errb.String(), report)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) {
				t.Fatalf("want rc 1 with %q, got rc=%d err=%q", c.want, rc, errb.String())
			}
			if string(report) != f.report {
				t.Fatalf("断ったのに書いた: %s", report)
			}
		})
	}
}
