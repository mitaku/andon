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
// 欄が判定を変える（例えば text のある指摘を数えない）か、読み手が欄を知らずに JSON ごと断ると落ちる。
func TestArtifactFieldsKeepVerdict(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	const head = "1111111111111111111111111111111111111111"
	const id = "D-0001"
	plain := []string{
		`{"severity": "minor", "file": "a.go", "line": 3}`,
		`{"severity": "major", "file": "b.go", "line": 9}`,
	}
	annotated := []string{
		`{"severity": "minor", "file": "a.go", "line": 3, "text": "空の入力を渡すと、黙って先へ進む。"}`,
		`{"severity": "major", "file": "b.go", "line": 9, "text": "2 つを同時に打つと、片方の書き込みが消える。続きの読み手は古い値を読む。"}`,
	}
	checked := `, "checked": ["前の回の指摘の入力を当て直し、結果が変わったことを確かめた。", "読めない入力で止まることを確かめた。"]`
	project := func(extra string) string {
		return `{"version": 1, "project": {"title": "Sample site", "prefix": "D"}, "repos": ["github.com/example/sample-site"]` + extra +
			`, "delegation": {"version": 1, "project": "sample-site", "preset": "work", "grants": [` +
			`{"id": "d1", "scope": "merge", "value": "B", "by": "owner", "at": "2026-11-06", "until": null, "evidence": "w"}]}}`
	}

	type outcome struct {
		review   ledger.Review
		tier     Classified
		count    AcceptanceCount
		merge    string
		decision string
		reasons  []string
	}
	// gate が読む順に通す: findings.json → CheckReview、report.json → FromReport・Delegated、project.json → delegate.Read、最後に Decide
	run := func(t *testing.T, findings []string, extra, accept, proj string) outcome {
		t.Helper()
		l := ledger.At(t.TempDir())
		os.MkdirAll(l.Dir, 0o755)
		os.WriteFile(filepath.Join(l.Dir, "config.yaml"), []byte("version: 3\nchief_of_staff: t5\n"), 0o644)
		task := ledger.Issue{"id": id, "status": "review", "profile": "claude"}
		rev := ledger.Issue{"id": id + "-r1", "status": "done", "profile": "codex-review", "parent": id}
		rows := []ledger.Row{{ID: id + "-r1", By: ledger.DispatcherBy, Change: map[string]any{"add": "x"}}}
		lib := l.Library(id + "-r1")
		os.MkdirAll(lib, 0o755)
		os.WriteFile(filepath.Join(lib, "findings.json"),
			[]byte(`{"commit": "`+head+`", "findings": [`+strings.Join(findings, ", ")+`]`+extra+`}`), 0o644)

		repPath := filepath.Join(t.TempDir(), "report.json")
		os.WriteFile(repPath, []byte(`{"commit": "`+head+`", "pr": "https://github.com/example/sample-site/pull/1",
		 "waived": [{"severity": "minor", "file": "a.go", "line": 3, "reason": "起きる条件がこの repo に無い"}],
		 "acceptance": [`+accept+`]}`), 0o644)
		rep, err := contract.ReadReport(repPath)
		if err != nil {
			t.Fatalf("report.json を読めない（欄を知らずに断った）: %v", err)
		}

		ws := t.TempDir()
		os.WriteFile(filepath.Join(ws, "andon.toml"), []byte(`owner = "owner@example.com"`+"\n"), 0o644)
		os.MkdirAll(filepath.Join(ws, "projects", "sample-site"), 0o755)
		os.WriteFile(filepath.Join(ws, delegate.ProjectRel("sample-site")), []byte(proj), 0o644)
		for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-qm", "plant"}} {
			c := exec.Command("git", append([]string{"-C", ws}, args...)...)
			c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=o", "GIT_AUTHOR_EMAIL=owner@example.com", "GIT_COMMITTER_NAME=o", "GIT_COMMITTER_EMAIL=owner@example.com")
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		d := delegate.Read(ws, "sample-site", "2026-12-16")
		if !d.Trusted {
			t.Fatalf("project.json を信じない（欄を知らずに断った）: %s", d.Reason)
		}

		var o outcome
		o.review = l.CheckReview(rows, []ledger.Issue{task, rev}, task, head, "major", rep.Waived, nil)
		o.tier, o.count = FromReport(Classified{Tier: "A", TierReasons: []string{}}, rep)
		o.merge, _ = Delegated(d, id, rep)
		f := Facts{PROpen: true, RepoKnown: true, Tier: o.tier.Tier, MergeLevel: o.merge, ReviewRequired: true,
			Checks: []Check{{"bash tests/*.sh", true}}, Review: o.review, AcceptanceFail: o.count.Fail,
			GitHubChecks: GitHubChecks{State: "success", Names: []string{}}, ChecksWait: 30}
		o.decision, o.reasons = Decide(f)
		return o
	}

	for _, c := range []struct {
		name             string
		plain, annotated []string // 欄の無い指摘と、同じ指摘に text を足したもの
		accept           []string // 欄の無い受け入れ条件と、同じ行に text を足したもの
		want             string
	}{
		{"major が残れば fix", plain, annotated,
			[]string{`{"id": "1", "result": "pass", "evidence": "go test ./internal/gate/"}`,
				`{"id": "1", "result": "pass", "evidence": "go test ./internal/gate/", "text": "欄のある JSON と無い JSON で判定が同じ。"}`}, "fix"},
		{"見送った minor だけなら approve", plain[:1], annotated[:1],
			[]string{`{"id": "1", "result": "pass", "evidence": "go test ./internal/gate/"}`,
				`{"id": "1", "result": "pass", "evidence": "go test ./internal/gate/", "text": "欄のある JSON と無い JSON で判定が同じ。"}`}, "approve"},
		{"受け入れ条件の fail は fix", plain[:1], annotated[:1],
			[]string{`{"id": "1", "result": "fail", "evidence": "go test ./internal/gate/"}`,
				`{"id": "1", "result": "fail", "evidence": "go test ./internal/gate/", "text": "欄のある JSON と無い JSON で判定が同じ。"}`}, "fix"},
		{"manual でレベルが 1 つ上がっても委譲の中なら approve", plain[:1], annotated[:1],
			[]string{`{"id": "11", "result": "manual", "evidence": "オーナーが見る"}, {"id": "12", "result": "manual", "evidence": "オーナーが見る"}`,
				`{"id": "11", "result": "manual", "evidence": "オーナーが見る", "text": "タブで崩れずに読める。"}, {"id": "12", "result": "manual", "evidence": "オーナーが見る", "text": "索引に残らない。"}`}, "approve"},
	} {
		t.Run(c.name, func(t *testing.T) {
			base := run(t, c.plain, "", c.accept[0], project(""))
			if base.decision != c.want {
				t.Fatalf("欄の無い JSON の判定 %s %v（want %s）", base.decision, base.reasons, c.want)
			}
			for _, v := range []struct {
				name           string
				findings       []string
				extra, a, proj string
			}{
				{"findings[].text", c.annotated, "", c.accept[0], project("")},
				{"checked[]", c.plain, checked, c.accept[0], project("")},
				{"acceptance[].text", c.plain, "", c.accept[1], project("")},
				{"pr_artifacts: false", c.plain, "", c.accept[0], project(`, "pr_artifacts": false`)},
				{"pr_artifacts: true", c.plain, "", c.accept[0], project(`, "pr_artifacts": true`)},
				{"全部", c.annotated, checked, c.accept[1], project(`, "pr_artifacts": false`)},
			} {
				got := run(t, v.findings, v.extra, v.a, v.proj)
				if !reflect.DeepEqual(got, base) {
					t.Errorf("%s で判定が変わる:\n got  %+v\n want %+v", v.name, got, base)
				}
			}
		})
	}
}
