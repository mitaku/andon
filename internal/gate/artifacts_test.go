package gate

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/ledger"
)

// ADR-0085 受け入れ条件 1（決めたこと 3・6・7）: PR の Artifacts のための任意の欄（findings.json の findings[].text と checked[]、
// report.json の acceptance[].text、project.json の pr_artifacts）は gate の判定に使わない。欄のある JSON と無い JSON を、gate が
// 読む口（レビューの照合・受け入れ条件と一方通行で上げるレベル・委譲）に同じ順で通し、照合の結果も判定も理由も同じになる。
// 欄が判定を変える（例えば text のある指摘を数えない・見送りに当てない・前の回の指摘に数えない）か、読み手が欄を知らずに
// JSON ごと断ると落ちる。
func TestArtifactFieldsKeepVerdict(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	// delegate.Read が打つ git にセルの本物の設定を読ませない
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	const head = "1111111111111111111111111111111111111111"
	const earlier = "2222222222222222222222222222222222222222"
	const id = "D-0001"
	minorA := []string{`{"severity": "minor", "file": "a.go", "line": 3}`,
		`{"severity": "minor", "file": "a.go", "line": 3, "text": "空の入力を渡すと、黙って先へ進む。"}`}
	majorB := []string{`{"severity": "major", "file": "b.go", "line": 9}`,
		`{"severity": "major", "file": "b.go", "line": 9, "text": "2 つを同時に打つと、片方の書き込みが消える。続きの読み手は古い値を読む。"}`}
	checked := `, "checked": ["前の回の指摘の入力を当て直し、結果が変わったことを確かめた。", "読めない入力で止まることを確かめた。"]`
	pass := []string{`{"id": "1", "result": "pass", "evidence": "go test ./internal/gate/"}`,
		`{"id": "1", "result": "pass", "evidence": "go test ./internal/gate/", "text": "欄のある JSON と無い JSON で判定が同じ。"}`}
	project := func(extra string) string {
		return `{"version": 1, "project": {"title": "Sample site", "prefix": "D"}, "repos": ["github.com/example/sample-site"]` + extra +
			`, "delegation": {"version": 1, "project": "sample-site", "preset": "work", "grants": [` +
			`{"id": "d1", "scope": "merge", "value": "B", "by": "owner", "at": "2026-11-06", "until": null, "evidence": "w"}]}}`
	}
	write := func(t *testing.T, path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	type outcome struct {
		review   ledger.Review
		tier     Classified
		count    AcceptanceCount
		merge    string
		decision string
		reasons  []string
	}
	// 1 回の入力。prev が nil でなければ、前の回のレビュアー（earlier を見た）を置き、今の回は 2 回目になる
	type input struct {
		mustFix     string
		prev, now   []string // 指摘
		extra       string   // findings.json の最後に足す（checked）
		accept      string
		proj        string
		waivedMinor bool
	}
	// gate が読む順に通す: findings.json → CheckReview、report.json → FromReport・Delegated、project.json → delegate.Read、最後に Decide
	run := func(t *testing.T, in input) outcome {
		t.Helper()
		l := ledger.At(t.TempDir())
		write(t, filepath.Join(l.Dir, "config.yaml"), "version: 3\nchief_of_staff: t5\n")
		task := ledger.Issue{"id": id, "status": "review", "profile": "claude"}
		tasks := []ledger.Issue{task}
		rows := []ledger.Row{}
		reviewer := func(n, commit string, findings []string) {
			rid := id + "-r" + n
			tasks = append(tasks, ledger.Issue{"id": rid, "status": "done", "profile": "codex-review", "parent": id})
			rows = append(rows, ledger.Row{ID: rid, By: ledger.DispatcherBy, Change: map[string]any{"add": "x"}})
			write(t, filepath.Join(l.Library(rid), "findings.json"),
				`{"commit": "`+commit+`", "findings": [`+strings.Join(findings, ", ")+`]`+in.extra+`}`)
		}
		if in.prev != nil {
			reviewer("1", earlier, in.prev)
			reviewer("2", head, in.now)
		} else {
			reviewer("1", head, in.now)
		}

		waived := ""
		if in.waivedMinor {
			waived = `"waived": [{"severity": "minor", "file": "a.go", "line": 3, "reason": "起きる条件がこの repo に無い"}],`
		}
		repPath := filepath.Join(t.TempDir(), "report.json")
		write(t, repPath, `{"commit": "`+head+`", "pr": "https://github.com/example/sample-site/pull/1", `+waived+`
		 "acceptance": [`+in.accept+`]}`)
		rep, err := contract.ReadReport(repPath)
		if err != nil {
			t.Fatalf("report.json を読めない（欄を知らずに断った）: %v", err)
		}

		ws := t.TempDir()
		write(t, filepath.Join(ws, "andon.toml"), `owner = "owner@example.com"`+"\n")
		write(t, filepath.Join(ws, delegate.ProjectRel("sample-site")), in.proj)
		for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-qm", "plant"}} {
			c := exec.Command("git", append([]string{"-C", ws}, args...)...)
			c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=o", "GIT_AUTHOR_EMAIL=owner@example.com", "GIT_COMMITTER_NAME=o", "GIT_COMMITTER_EMAIL=owner@example.com")
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		d := delegate.Read(ws, "sample-site", "2026-12-16")
		if !d.Trusted {
			t.Fatalf("project.json を信じない（欄を知らずに断った）: %s", d.Reason)
		}

		var o outcome
		o.review = l.CheckReview(rows, tasks, task, head, in.mustFix, rep.Waived, nil)
		o.tier, o.count = FromReport(Classified{Tier: "A", TierReasons: []string{}}, rep)
		o.merge, _ = Delegated(d, id, rep)
		f := Facts{PROpen: true, RepoKnown: true, Tier: o.tier.Tier, MergeLevel: o.merge, ReviewRequired: true,
			Checks: []Check{{"bash tests/*.sh", true}}, Review: o.review, AcceptanceFail: o.count.Fail,
			GitHubChecks: GitHubChecks{State: "success", Names: []string{}}, ChecksWait: 30}
		o.decision, o.reasons = Decide(f)
		return o
	}

	for _, c := range []struct {
		name      string
		mustFix   string
		prev, now [2][]string // [0] は欄の無い指摘、[1] は同じ指摘に text を足したもの。prev が空なら 1 回目
		accept    []string    // [0] は欄の無い受け入れ条件、[1] は同じ行に text を足したもの
		waived    bool
		want      string
		review    ledger.Review // 欄の無い JSON の照合の結果（場面が狙いの道を通ったことを見る）
	}{
		{"major が残れば fix", "major", [2][]string{}, [2][]string{{minorA[0], majorB[0]}, {minorA[1], majorB[1]}},
			pass, true, "fix", ledger.Review{State: "current", MustFixOpen: 1, Waived: 1}},
		{"must_fix に当たる minor を見送ると needs_human", "minor", [2][]string{}, [2][]string{{minorA[0]}, {minorA[1]}},
			pass, true, "needs_human", ledger.Review{State: "current", Waived: 1, WaivedHeavy: 1}},
		{"2 回目の新しい major は数えず approve", "major", [2][]string{{minorA[0]}, {minorA[1]}}, [2][]string{{minorA[0], majorB[0]}, {minorA[1], majorB[1]}},
			pass, false, "approve", ledger.Review{State: "current"}},
		{"2 回目でも前の回と同じファイルの major は fix", "major", [2][]string{{majorB[0]}, {majorB[1]}}, [2][]string{{majorB[0]}, {majorB[1]}},
			pass, false, "fix", ledger.Review{State: "current", MustFixOpen: 1}},
		{"受け入れ条件の fail は fix", "major", [2][]string{}, [2][]string{{minorA[0]}, {minorA[1]}},
			[]string{`{"id": "1", "result": "fail", "evidence": "go test ./internal/gate/"}`,
				`{"id": "1", "result": "fail", "evidence": "go test ./internal/gate/", "text": "欄のある JSON と無い JSON で判定が同じ。"}`},
			false, "fix", ledger.Review{State: "current"}},
		{"manual でレベルが 1 つ上がっても委譲の中なら approve", "major", [2][]string{}, [2][]string{{minorA[0]}, {minorA[1]}},
			[]string{`{"id": "11", "result": "manual", "evidence": "オーナーが見る"}, {"id": "12", "result": "manual", "evidence": "オーナーが見る"}`,
				`{"id": "11", "result": "manual", "evidence": "オーナーが見る", "text": "タブで崩れずに読める。"}, {"id": "12", "result": "manual", "evidence": "オーナーが見る", "text": "索引に残らない。"}`},
			false, "approve", ledger.Review{State: "current"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := func(annotated int, extra string, accept int, proj string) input {
				var prev []string
				if c.prev[0] != nil {
					prev = c.prev[annotated]
				}
				return input{mustFix: c.mustFix, prev: prev, now: c.now[annotated], extra: extra, accept: c.accept[accept], proj: proj, waivedMinor: c.waived}
			}
			base := run(t, in(0, "", 0, project("")))
			if base.decision != c.want {
				t.Fatalf("欄の無い JSON の判定 %s %v（want %s）", base.decision, base.reasons, c.want)
			}
			if r := base.review; r.State != c.review.State || r.MustFixOpen != c.review.MustFixOpen || r.Waived != c.review.Waived || r.WaivedHeavy != c.review.WaivedHeavy {
				t.Fatalf("欄の無い JSON の照合 %+v（want %+v）。場面が狙いの道を通っていない", r, c.review)
			}
			for _, v := range []struct {
				name string
				in   input
			}{
				{"findings[].text", in(1, "", 0, project(""))},
				{"checked[]", in(0, checked, 0, project(""))},
				{"acceptance[].text", in(0, "", 1, project(""))},
				{"pr_artifacts: false", in(0, "", 0, project(`, "pr_artifacts": false`))},
				{"pr_artifacts: true", in(0, "", 0, project(`, "pr_artifacts": true`))},
				{"全部", in(1, checked, 1, project(`, "pr_artifacts": false`))},
			} {
				got := run(t, v.in)
				if !reflect.DeepEqual(got, base) {
					t.Errorf("%s で判定が変わる:\n got  %+v\n want %+v", v.name, got, base)
				}
			}
		})
	}
}
