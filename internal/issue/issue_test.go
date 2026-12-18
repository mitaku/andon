package issue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/gate"
	"andon/internal/ledger/ledgertest"
	"andon/internal/tray/traytest"
)

const fakeDeck = `#!/bin/sh
case "$1" in
  root) echo "$FAKE_ROOT" ;;
  show) cat "$FAKE_ROOT/show-$2.json" ;;
  list) cat "$FAKE_ROOT/list.json" ;;
  questions) cat "$FAKE_ROOT/questions.json" 2>/dev/null || true ;;
  review) echo "$@" > "$FAKE_ROOT/reviewed-$2"; echo "$2 updated" ;;
  report) cat > "$FAKE_ROOT/reported-$2"; echo "$2 reported" ;;
  *) exit 9 ;;
esac
`

const fakeGH = `#!/bin/sh
case "$1 $2" in
  "api --paginate") cat "$FAKE_ROOT/prfiles"; exit 0 ;;
  "pr diff") cat "$FAKE_ROOT/prdiff" 2>/dev/null; exit 0 ;;
esac
echo x >> "$FAKE_ROOT/gh-calls"
n=$(cat "$FAKE_ROOT/prhead-lag" 2>/dev/null || echo 0)
if [ "$n" -gt 0 ]; then
  echo $((n - 1)) > "$FAKE_ROOT/prhead-lag"
  cat "$FAKE_ROOT/prhead-old"
  exit 0
fi
cat "$FAKE_ROOT/prhead"
`

type fixture struct {
	t         *testing.T
	root      string
	wt        string
	head      string
	task      map[string]any
	reviewer  map[string]any
	by        string
	report    string
	findings  string
	prHead    string
	prFile    string
	questions string
	state     bool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	for _, c := range []string{"git", "sh"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s が無い", c)
		}
	}
	dir := t.TempDir()
	f := &fixture{t: t, root: filepath.Join(dir, "proj"), wt: filepath.Join(dir, "wt"), by: "terminal:t5"}
	bin := filepath.Join(dir, "bin")
	for _, d := range []string{bin, filepath.Join(f.root, "kanban"), f.wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(bin, "kanban"), []byte(fakeDeck), 0o755)
	os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGH), 0o755)
	os.WriteFile(filepath.Join(f.root, "kanban", "config.yaml"), []byte("version: 3\nchief_of_staff: t5\n"), 0o644)
	git := func(args ...string) string {
		c := exec.Command("git", append([]string{"-C", f.wt}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		out, err := c.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "x")
	f.head = git("rev-parse", "HEAD")
	f.prHead = f.head
	f.task = map[string]any{"id": "T-0001", "status": "doing", "profile": "claude", "review": "on", "must_fix": "major", "reviewer": "codex-review", "worktree": f.wt}
	f.reviewer = map[string]any{"id": "T-0002", "parent": "T-0001", "status": "review", "profile": "codex-review", "updated": "2026-11-05T00:00:00Z"}
	f.report = `{"commit": "` + f.head + `", "pr": "https://github.com/example/app/pull/7"}`
	f.findings = f.head
	f.prFile = "docs/a.md"
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, file, _, _ := runtime.Caller(0)
	t.Setenv("ANDON_HOME", filepath.Join(filepath.Dir(file), "..", "..", "package"))
	t.Setenv("ANDON_WORKSPACE", filepath.Join(dir, "workspace"))
	t.Setenv("FAKE_ROOT", f.root)
	t.Setenv("KANBAN_ROOT", "")
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	wait := prHeadWait
	prHeadWait = time.Millisecond
	t.Cleanup(func() { prHeadWait = wait })
	return f
}

func (f *fixture) lagPRHead(n int, old string) {
	f.write("prhead-lag", fmt.Sprintf("%d\n", n))
	f.write("prhead-old", old+"\n")
}

func (f *fixture) ghCalls() int {
	b, _ := os.ReadFile(filepath.Join(f.root, "gh-calls"))
	return strings.Count(string(b), "\n")
}

// run は課題 T-0001 の記録 runs/<n>.json と出力を置く（andon issue record が書く形）。commit は記録を撮った木の commit。
func (f *fixture) run(n int, expect string, code int, commit, started string) {
	f.t.Helper()
	f.runOf(n, n, expect, code, commit, started, true)
}

// runOf は記録 n を、記録 of と同じ command（TestVariant<of> の検査）で置く。今の HEAD で通した記録（dirty は false）を置くのに使う。
func (f *fixture) runOf(n, of int, expect string, code int, commit, started string, dirty bool) {
	f.t.Helper()
	f.write(fmt.Sprintf("kanban/issues/T-0001/library/runs/%d.json", n), js(map[string]any{"id": n, "command": []string{"go", "test", "-run", fmt.Sprintf("TestVariant%d", of), "./..."},
		"expect": expect, "exit_code": code, "commit": commit, "dirty": dirty, "started_at": started, "finished_at": started,
		"output": fmt.Sprintf("runs/%d.log", n), "output_bytes": 0, "truncated": false}))
	f.write(fmt.Sprintf("kanban/issues/T-0001/library/runs/%d.log", n), "")
}

func (f *fixture) write(rel, s string) {
	p := filepath.Join(f.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

func (f *fixture) ready() (int, string, bool) {
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	list := []any{f.task}
	log := ""
	if f.reviewer != nil {
		list = append(list, f.reviewer)
		log = ledgertest.Log(f.t, js(map[string]any{"at": "2026-11-20T00:00:00Z", "by": f.by, "id": "T-0002", "change": map[string]any{"add": "review"}}))
		if f.findings != "" {
			f.write("kanban/issues/T-0002/library/findings.json", `{"commit": "`+f.findings+`", "findings": []}`)
		}
	}
	f.write("list.json", js(list))
	f.write("kanban/log.jsonl", log)
	if f.report != "" {
		f.write("kanban/issues/T-0001/library/report.json", f.report)
	}
	f.write("prhead", f.prHead+"\n")
	f.writePRFiles()
	if f.questions != "" {
		f.write("questions.json", f.questions)
	}
	var out, errb bytes.Buffer
	rc := Main([]string{"submit", "T-0001"}, strings.NewReader(""), &out, &errb)
	_, err := os.Stat(filepath.Join(f.root, "reviewed-T-0001"))
	return rc, errb.String(), err == nil
}

const other = "0000000000000000000000000000000000000001"

func (f *fixture) writePRFiles() {
	f.write("prfiles", js([][]any{{map[string]any{"filename": f.prFile, "additions": 3, "deletions": 0}}}))
}

func (f *fixture) gateQuestion(from, head string) {
	facts := []string{"delegation: merge=B < tier C", "PR https://github.com/example/app/pull/7"}
	if head != "" {
		facts = append(facts, gate.RecordFact(filepath.Join(f.root, "kanban/issues/T-0001/library/gate", head+".json")))
	}
	f.write("kanban/issues/T-0001/library/questions/1.json", js(map[string]any{"kind": "line", "question": "マージするか", "facts": facts,
		"options": []any{map[string]any{"label": "オーナーが PR を読んでマージする", "pick": true}, map[string]any{"label": "担当に直させる"}}, "from": from}))
	f.questions = `[{"id": "T-0001", "n": 1, "status": "open"}]`
}

func (f *fixture) runRow(n int, expect string, code int, commit string, dirty bool) {
	row := map[string]any{"id": "A1", "result": "pass", "evidence": "go test ./internal/issue/"}
	if n > 0 {
		row["run"] = n
	}
	f.report = strings.TrimSuffix(f.report, "}") + `, "acceptance": [` + js(row) + `]}`
	if expect == "" {
		return
	}
	lib := "kanban/issues/T-0001/library/runs/"
	f.write(lib+fmt.Sprintf("%d.json", n), js(map[string]any{"id": n, "command": []string{"go", "test", "./..."}, "expect": expect, "exit_code": code,
		"commit": commit, "dirty": dirty, "started_at": "2026-11-20T09:00:00Z", "finished_at": "2026-11-20T09:00:10Z",
		"output": fmt.Sprintf("runs/%d.log", n), "output_bytes": 3, "truncated": false}))
	f.write(lib+fmt.Sprintf("%d.log", n), "ok\n")
}

func TestReady(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*fixture)
		want string
	}{
		{"揃えば review にする", func(*fixture) {}, ""},
		{"report.json が無い", func(f *fixture) { f.report = "" }, "report.json が無い"},
		{"report.json に知らないキー", func(f *fixture) { f.report = strings.Replace(f.report, `"pr"`, `"x": 1, "pr"`, 1) }, "形が違う"},
		{"report.json の pr が null", func(f *fixture) { f.report = `{"commit": "` + f.head + `", "pr": null}` }, "形が違う"},
		{"report.json に pr が無い", func(f *fixture) { f.report = `{"commit": "` + f.head + `"}` }, "pr が無い"},
		{"HEAD 不一致", func(f *fixture) { f.report = strings.Replace(f.report, f.head, other, 1) }, "HEAD"},
		{"PR の head が違う", func(f *fixture) { f.prHead = other }, "PR の head"},
		{"レビューが古い commit（stale）", func(f *fixture) { f.findings = other }, "stale"},
		{"レビューが無い（missing）", func(f *fixture) { f.reviewer = nil }, "missing"},
		{"findings.json が無い", func(f *fixture) { f.findings = "" }, "missing"},
		{"Chief of Staff が足していないレビュー", func(f *fixture) { f.by = "terminal:t7" }, "数えない"},
		{"同じブランドのレビュアー", func(f *fixture) { f.reviewer["profile"] = "claude-review" }, "missing"},
		{"レビュー中（review でも done でもない）", func(f *fixture) { f.reviewer["status"] = "doing" }, "missing"},
		{"review: off で差分がレベル A ならレビューを見ない", func(f *fixture) { f.task["review"] = "off"; f.reviewer = nil }, ""},
		{"review: off でも差分がレベル B ならレビューを求める", func(f *fixture) {
			f.task["review"] = "off"
			f.reviewer = nil
			f.prFile = "internal/issue/start_test.go"
		}, "review は off だが、差分がレベル B（実行面 internal/issue/start_test.go・段 A 許可リスト外 internal/issue/start_test.go）なので gate はレビューを求める。andon issue review-request で頼む"},
		{"review: off で差分がレベル C ならレビューを求める", func(f *fixture) {
			f.task["review"] = "off"
			f.reviewer = nil
			f.prFile = "model/issue-map.txt"
		}, "差分がレベル C"},
		{"review: off で差分がレベル B でも、今の head のレビューがあれば通る", func(f *fixture) {
			f.task["review"] = "off"
			f.prFile = "internal/issue/start_test.go"
		}, ""},
		{"review が無ければ止まる", func(f *fixture) { delete(f.task, "review") }, "on/off でない"},
		{"開いた問いがあれば止まる", func(f *fixture) { f.questions = `[{"id": "T-0001", "n": 1, "status": "open"}]` }, "T-0001#1（open）"},
		{"答えを受けていない問いがあれば止まる", func(f *fixture) { f.questions = `[{"id": "T-0001", "n": 2, "status": "answered"}]` }, "T-0001#2（answered）"},
		{"questions.yaml が読めなければ止まる", func(f *fixture) { f.questions = `[{"id": "T-0001", "broken": "x"}]` }, "questions.yaml が読めない"},
		{"受け取った問いと、ほかの課題の問いは見ない", func(f *fixture) {
			f.questions = `[{"id": "T-0001", "n": 1, "status": "received"}, {"id": "T-0009", "n": 1, "status": "open"}]`
		}, ""},
		{"前の head についての gate の問いは数えない", func(f *fixture) { f.gateQuestion("gate", other) }, ""},
		{"前の head の gate の問いに答えがあっても数えない", func(f *fixture) {
			f.gateQuestion("gate", other)
			f.questions = `[{"id": "T-0001", "n": 1, "status": "answered"}]`
		}, ""},
		// ADR-0083 決めたこと 7: gate の問いは head に依らず数えない
		{"今の head についての gate の問いも数えない", func(f *fixture) { f.gateQuestion("gate", f.head) }, ""},
		{"今の head の gate の問いに答えがあっても数えない", func(f *fixture) {
			f.gateQuestion("gate", f.head)
			f.questions = `[{"id": "T-0001", "n": 1, "status": "answered"}]`
		}, ""},
		{"今の head の gate の問いのほかに担当の問いが開いていれば止まる", func(f *fixture) {
			f.gateQuestion("gate", f.head)
			f.questions = `[{"id": "T-0001", "n": 1, "status": "open"}, {"id": "T-0001", "n": 2, "status": "open"}]`
		}, "T-0001#2（open）"},
		{"gate が判定できずに出した問い（どの head か読めない）は数えない", func(f *fixture) { f.gateQuestion("gate", "") }, ""},
		{"gate が判定できずに出した問いに答えがあっても数えない", func(f *fixture) {
			f.gateQuestion("gate", "")
			f.questions = `[{"id": "T-0001", "n": 1, "status": "answered"}]`
		}, ""},
		{"gate の外の問いはどの head か読めなくても止まる", func(f *fixture) { f.gateQuestion("issue", "") }, "T-0001#1（open）"},
		{"問いの JSON が読めない問いは止まる", func(f *fixture) {
			f.gateQuestion("gate", "")
			f.write("kanban/issues/T-0001/library/questions/1.json", "{")
		}, "T-0001#1（open）"},
		{"gate の外の問いは記録の行があっても止まる", func(f *fixture) { f.gateQuestion("issue", other) }, "T-0001#1（open）"},
		{"前の head の gate の問いのほかに開いた問いがあれば止まる", func(f *fixture) {
			f.gateQuestion("gate", other)
			f.questions = `[{"id": "T-0001", "n": 1, "status": "open"}, {"id": "T-0001", "n": 2, "status": "open"}]`
		}, "T-0001#2（open）"},
		// ADR-0035 受け入れ条件 3: 記録を指す行だけ中身を見る
		{"記録を指さない行だけなら今までどおり通る", func(f *fixture) { f.runRow(0, "", 0, "", false) }, ""},
		{"指す記録が pass で通っていれば通る", func(f *fixture) { f.runRow(1, "pass", 0, f.head, false) }, ""},
		{"fail を期待する記録は変更のある木でよい", func(f *fixture) { f.runRow(1, "fail", 1, f.head, true) }, ""},
		{"記録の commit が HEAD より古くても断らない", func(f *fixture) { f.runRow(1, "pass", 0, other, false) }, ""},
		{"指す記録が無い", func(f *fixture) { f.runRow(3, "", 0, "", false) }, "受け入れ条件 A1 の記録 runs/3.json が無い"},
		{"記録の終了コードが期待と違う", func(f *fixture) { f.runRow(1, "pass", 2, f.head, false) }, "終了コード 2 が期待（pass）と違う"},
		{"pass を期待する記録が commit していない変更のある木", func(f *fixture) { f.runRow(1, "pass", 0, f.head, true) }, "commit していない変更のある木で撮った"},
		// ADR-0035 受け入れ条件 4: 課題が受け入れ条件の番号を持てば、その番号の行が報告に無いと断り、足りない番号を出す
		{"番号の行が報告にあれば通る", func(f *fixture) { f.task["acceptance"] = "A1"; f.runRow(0, "", 0, "", false) }, ""},
		{"番号の行が manual でも行があれば通る", func(f *fixture) {
			f.task["acceptance"] = "A1"
			f.report = strings.TrimSuffix(f.report, "}") + `, "acceptance": [{"id": "A1", "result": "manual", "evidence": "オーナーが見る"}]}`
		}, ""},
		{"報告に受け入れ条件の欄が無い", func(f *fixture) { f.task["acceptance"] = "A1,A4" }, "acceptance に無いので review にしない: A1・A4"},
		{"足りない番号だけを出す", func(f *fixture) { f.task["acceptance"] = "A1,A4,A13"; f.runRow(0, "", 0, "", false) }, "acceptance に無いので review にしない: A4・A13。"},
		{"数字だけの番号に A を付けた行で通る", func(f *fixture) { f.task["acceptance"] = "1"; f.runRow(0, "", 0, "", false) }, ""},
		{"A を付けた番号に数字だけの行で通る", func(f *fixture) {
			f.task["acceptance"] = "A4,13"
			f.report = strings.TrimSuffix(f.report, "}") + `, "acceptance": [{"id": "4", "result": "pass", "evidence": "go test"}, {"id": "A13", "result": "manual", "evidence": "オーナーが見る"}]}`
		}, ""},
		{"足りない番号は予約キーの綴りで出す", func(f *fixture) { f.task["acceptance"] = "1,4,13"; f.runRow(0, "", 0, "", false) }, "acceptance に無いので review にしない: 4・13。"},
		{"番号の綴りが違う行は数えない", func(f *fixture) { f.task["acceptance"] = "A01"; f.runRow(0, "", 0, "", false) }, ": A01。"},
		{"番号の形が違えば断る", func(f *fixture) { f.task["acceptance"] = "A1, A4" }, "acceptance の形が違う"},
		{"番号が文字列でなければ断る", func(f *fixture) { f.task["acceptance"] = []any{"A1"} }, "acceptance の形が違う"},
		{"調べる課題でも番号の行を求める", func(f *fixture) {
			f.task["deliverable"] = "candidates"
			f.task["review"] = "off"
			f.task["acceptance"] = "A2"
		}, "acceptance に無いので review にしない: A2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			c.mod(f)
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
		})
	}
}

func TestReadyNamesOnlyStaleGateQuestions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*fixture)
		want string
	}{
		{"問いが無ければ名指さない", func(*fixture) {}, "review T-0001"},
		{"前の head の gate の問いだけを名指す", func(f *fixture) { f.gateQuestion("gate", other) }, "review T-0001 --past T-0001#1"},
		{"前の head の gate の問いがいくつあっても名指すのはそれだけ", func(f *fixture) {
			f.gateQuestion("gate", other)
			f.write("kanban/issues/T-0001/library/questions/3.json", js(map[string]any{"kind": "line", "question": "マージするか", "from": "gate",
				"facts":   []string{gate.RecordFact(filepath.Join(f.root, "kanban/issues/T-0001/library/gate", other+".json"))},
				"options": []any{map[string]any{"label": "オーナーが PR を読んでマージする", "pick": true}, map[string]any{"label": "担当に直させる"}}}))
			f.questions = `[{"id": "T-0001", "n": 1, "status": "open"}, {"id": "T-0001", "n": 2, "status": "received"}, {"id": "T-0001", "n": 3, "status": "answered"}]`
		}, "review T-0001 --past T-0001#1,T-0001#3"},
		{"gate が判定できずに出した問いも名指す", func(f *fixture) { f.gateQuestion("gate", "") }, "review T-0001 --past T-0001#1"},
		{"今の head の gate の問いも名指す（ADR-0083 決めたこと 7）", func(f *fixture) { f.gateQuestion("gate", f.head) }, "review T-0001 --past T-0001#1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			c.mod(f)
			if rc, errs, reviewed := f.ready(); rc != 0 || !reviewed {
				t.Fatalf("rc=%d reviewed=%v err=%q", rc, reviewed, errs)
			}
			b, _ := os.ReadFile(filepath.Join(f.root, "reviewed-T-0001"))
			if got := strings.TrimSpace(string(b)); got != c.want {
				t.Fatalf("kanban に %q、want %q", got, c.want)
			}
		})
	}
}

// review-request の守り（ADR-0032 決めたこと 8）: その課題のレビュアーの課題が動いている（todo・doing）間は、
// 見ている commit に関わらず頼み直さない。断ったときは report.json も報告も書かない。
func TestReviewRequestWhileReviewerRuns(t *testing.T) {
	cases := []struct {
		name   string
		status string
		brief  string
		want   string
	}{
		{"古い commit のレビュアーが doing", "doing", other, "レビュアー T-0001-r1 がまだ動いている（doing。commit " + other[:12] + " を見ている）"},
		{"古い commit のレビュアーが todo", "todo", other, "レビュアー T-0001-r1 がまだ動いている（todo。"},
		{"依頼書の読めないレビュアーが doing", "doing", "", "見ている commit は依頼書から読めない"},
		{"HEAD のレビュアーが doing", "doing", "HEAD", "のレビューはもう頼んである（T-0001-r1 が doing）"},
		{"古い commit のレビュアーが返した（結果なし）", "review", other, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			rev := map[string]any{"id": "T-0001-r1", "parent": "T-0001", "status": c.status, "profile": "codex-review", "updated": "2026-11-05T00:00:00Z"}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task, rev}))
			f.write("kanban/log.jsonl", "")
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.write("prhead", f.prHead+"\n")
			if c.brief != "" {
				sha := c.brief
				if sha == "HEAD" {
					sha = f.head
				}
				f.write("kanban/issues/T-0001-r1/brief.md", "対象: worktree `x`（detached）。commit "+sha+"。差分は gh pr diff。\n")
			}
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader("## Report\n"), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.want == "" {
				if rc != 0 || reported != nil || !strings.Contains(string(report), `"round": 2`) {
					t.Fatalf("rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), report)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) {
				t.Fatalf("want rc 1 with %q, got rc=%d err=%q", c.want, rc, errb.String())
			}
			if reported == nil || string(report) != f.report {
				t.Fatalf("断ったのに書いた: reported=%v report=%s", reported == nil, report)
			}
		})
	}
}

// rebutted は反論の段を通した報告（1回目の review-request が求める「反論:」の行を持つ）。
const rebutted = "## Report\n反論: 自分で。疑い 0 件。\n"

// 反論の段の行の読み方: 書式の揺れ（箇条・太字・全角のコロン・「疑いは」）は受け、件数を数字で書かない行・
// ## Report の節の外の行・コードフェンスの中の行は、段を通した行と読まない。
func TestHasRebuttal(t *testing.T) {
	for _, c := range []struct {
		md   string
		want bool
	}{
		{"## Report\n反論: サブエージェントで。疑い 3 件のうち、落ちる検査を書けて直した 1 件。\n", true},
		{"## Report\n直した。\n- 反論：自分で（起動を断られた）。疑い0件。\n## Next\n", true},
		{"## Report\n**反論:** サブエージェントで。疑いは 2 件。\n", true},
		{"## Report\n  反論: 自分で。疑い ２ 件。\n", true},
		{"## Report\n直した。\n", false},
		{"## Report\n反論: 済み。\n", false},
		{"## Report\n反論: <サブエージェントで／自分で>。疑い N 件\n", false},
		{"## Report\n直した。\n## Remember\n反論: 自分で。疑い 0 件。\n", false},
		{"反論: 自分で。疑い 0 件。\n## Report\n直した。\n", false},
		{"## Report\n```\n反論: 自分で。疑い 0 件。\n```\n", false},
		{"## Report\n```\n## Remember\n```\n反論: 自分で。疑い 0 件。\n", true},
		{"## Report\n前の段で反論: 自分で。疑い 0 件。\n", false},
		// ## Report の中の小見出し（### 以下）は節を閉じない。閉じるのは # と ## の見出しだけ
		{"## Report\n直した。\n### 確認\n反論: サブエージェントで。疑い 0 件。\n", true},
		{"## Report\n#### 細かい確認\n反論: 自分で。疑い 1 件。\n", true},
		{"## Report\n直した。\n# 別の文書\n反論: 自分で。疑い 0 件。\n", false},
		// 疑いと件数のあいだに重さの語を挟む書き方（文の中なら受ける）。件数が別の文にあれば受けない
		{"## Report\n反論: サブエージェントで。疑いは major 3 件と参考 2 件の計 5 件です。\n", true},
		{"## Report\n反論: 自分で。疑いの major 以上は 0 件。\n", true},
		{"## Report\n反論: 自分で。疑いは major 以上 0 件。\n", true},
		{"## Report\n反論: 自分で。疑いを書き出した。直した 2 件。\n", false},
		// 4字以上の字下げ（Markdown のコードブロック）と HTML の注釈の中の行は、画面に反論の行として出ないので数えない
		{"## Report\n\n    反論: 自分で。疑い 0 件。\n", false},
		{"## Report\n\t反論: 自分で。疑い 0 件。\n", false},
		{"## Report\n   反論: 自分で。疑い 0 件。\n", true},
		{"## Report\n<!--\n反論: 自分で。疑い 0 件。\n-->\n", false},
		{"## Report\n直した。<!-- 下書き\n反論: 自分で。疑い 0 件。\n-->\n", false},
		{"## Report\n<!-- 下書き -->\n反論: 自分で。疑い 0 件。\n", true},
		{"## Report\n<!--\n```\n-->\n反論: 自分で。疑い 0 件。\n", true},
	} {
		if got := hasRebuttal(c.md); got != c.want {
			t.Errorf("hasRebuttal(%q) = %v, want %v", c.md, got, c.want)
		}
	}
}

// gate がレビューを求める課題の1回目は、報告に反論の段の行が無く、手元の差分が線以上か数えられなければ断り、report.json も報告も書かない。
// この fixture の worktree は origin/HEAD を持たないので、ここは数えられない道で断る。線で分ける道は TestReviewRequestRebuttalByLines が見る。
// 根拠の出来事: review が off で差分がレベル B・C の課題が、依頼書にレビューの行が無いまま段を飛ばして頼んでいた。
// 2回目からは求めない（TestReviewRequestWhileReviewerRuns・TestReviewRequestAfterSamePatchRebase が行なしで頼む）。
func TestReviewRequestNeedsRebuttalFirst(t *testing.T) {
	for _, c := range []struct {
		name, review, file, stdin, prev, want string
	}{
		{"review: off・レベル B・stdin に行が無い", "off", "internal/issue/start_test.go", "## Report\n直した。\n", "", "反論の段（worker skill §4）を通してから頼む"},
		{"review: off・レベル C・前の報告に行が無い", "off", "model/issue-map.txt", "", "## Report\n直した。\n", "反論の段（worker skill §4）を通してから頼む"},
		{"review: on・行が雛形のまま", "on", "docs/a.md", "## Report\n反論: <自分で>。疑い N 件\n", "", "反論の段（worker skill §4）を通してから頼む"},
		{"review: off・レベル A は行が無くても「頼めない」で断る", "off", "docs/a.md", "## Report\n", "", "gate はレビューを求めないので頼めない"},
		{"review: off・レベル B・前の報告に行がある", "off", "internal/issue/start_test.go", "", "## Report\n直した。\n反論: 自分で。疑い 1 件のうち直した 1 件。\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.task["review"] = c.review
			f.prFile = c.file
			f.writePRFiles()
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			f.write("kanban/log.jsonl", "")
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			// 変種の記録: 1・2 は r2 が見た commit、3 は r1 が見た commit で、どちらも直す前の木で落ちた
			f.run(1, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.run(2, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.run(3, "fail", 1, "0000000000000000000000000000000000000002", "2026-11-05T01:00:00Z")
			// 同じ command を、今の HEAD の木で通した記録（直しで落ちなくなったことを示す）
			for _, n := range []int{1, 2, 3} {
				f.runOf(10+n, n, "pass", 0, f.head, "2026-11-06T02:00:00Z", false)
			}
			f.write("prhead", f.prHead+"\n")
			if c.prev != "" {
				f.write("kanban/issues/T-0001/report.md", c.prev)
			}
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(c.stdin), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.want == "" {
				if rc != 0 || reported != nil || !strings.Contains(string(report), `"round": 1`) {
					t.Fatalf("rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), report)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) {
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

// mapDir は検証の地図（細かい機能の一覧）の置き場。地図を持つ repo の課題の検査が、この置き場に地図を置く。
const mapDir = ".claude/skills/verify-andon/features"

// commitMap は fixture の worktree に検証の地図（README.md と、細かい機能 rr-a・rr-b を持つ機能のファイル）を commit し、
// HEAD・PR の head・報告の commit をその commit に合わせる。
func (f *fixture) commitMap() {
	f.t.Helper()
	dir := filepath.Join(f.wt, mapDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 地図\n\n## 動かす前の決まり\n- `rr-z` 目次の行は細かい機能でない。\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "x.md"), []byte("# x\n\n## 細かい機能\n\n- `rr-a` 一つ目。\n  - 見るファイル: `internal/a.go`\n- `rr-b` 二つ目。\n\n## 変えたら動かすパス\n\n- `internal/`\n"), 0o644)
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "map"}} {
		c := exec.Command("git", append([]string{"-C", f.wt}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := c.CombinedOutput(); err != nil {
			f.t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	out, err := exec.Command("git", "-C", f.wt, "rev-parse", "HEAD").Output()
	if err != nil {
		f.t.Fatal(err)
	}
	f.head = strings.TrimSpace(string(out))
	f.prHead = f.head
	f.report = `{"commit": "` + f.head + `", "pr": "https://github.com/example/app/pull/7"}`
}

// 検証の地図を持つ repo の1回目の review-request は、報告に「検証の道:」の行を求めない（ADR-0080 決めたこと 10）。反論の段の行の無い
// 報告は、地図を持つ repo でも地図の無い repo でも、今までどおり断って report.json も報告も書かない（worktree に origin/HEAD が無く、
// 手元の差分を数えられない道で断る）。
func TestReviewRequestMapNeedsNoPaths(t *testing.T) {
	for _, c := range []struct {
		name, stdin, prev, want string
		noMap                   bool
	}{
		{"地図あり・反論の行だけ", rebutted, "", "", false},
		{"地図あり・前の報告に反論の行だけ", "", rebutted, "", false},
		{"地図なし・反論の行だけ", rebutted, "", "", true},
		{"地図あり・反論の行が無い", "## Report\n直した。\n", "", "1回目のレビューは反論の段（worker skill §4）を通してから頼む", false},
		{"地図あり・前の報告に反論の行が無い", "", "## Report\n直した。\n", "1回目のレビューは反論の段（worker skill §4）を通してから頼む", false},
		{"地図なし・反論の行が無い", "## Report\n直した。\n", "", "1回目のレビューは反論の段（worker skill §4）を通してから頼む", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			if !c.noMap {
				f.commitMap()
			}
			f.writePRFiles()
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			f.write("kanban/log.jsonl", "")
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			// 変種の記録: 1・2 は r2 が見た commit、3 は r1 が見た commit で、どちらも直す前の木で落ちた
			f.run(1, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.run(2, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.run(3, "fail", 1, "0000000000000000000000000000000000000002", "2026-11-05T01:00:00Z")
			// 同じ command を、今の HEAD の木で通した記録（直しで落ちなくなったことを示す）
			for _, n := range []int{1, 2, 3} {
				f.runOf(10+n, n, "pass", 0, f.head, "2026-11-06T02:00:00Z", false)
			}
			f.write("prhead", f.prHead+"\n")
			if c.prev != "" {
				f.write("kanban/issues/T-0001/report.md", c.prev)
			}
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(c.stdin), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.want == "" {
				if rc != 0 || reported != nil || !strings.Contains(string(report), `"round": 1`) {
					t.Fatalf("rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), report)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) {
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

// addedBy は、課題 ids を by が足したことを記す log.jsonl の行（gate がレビューに数えるかを、作った端末で決める）。
func addedBy(t *testing.T, by string, ids ...string) string {
	var lines []string
	for _, id := range ids {
		lines = append(lines, js(map[string]any{"at": "2026-11-04T00:00:00Z", "by": by, "id": id, "change": map[string]any{"add": "review"}}))
	}
	return ledgertest.Log(t, lines...)
}

// 変種の行の読み方: 前の回のレビューの課題を名指し、直した指摘の数と当てた変種の数を数字で書いた行だけを読む。
// 書式の揺れ（箇条・太字・全角のコロンと数字）は受け、節の外・コードフェンスの中・別のレビューの課題を名指す行は読まない。
func TestVariantLine(t *testing.T) {
	for _, c := range []struct {
		md            string
		found, enough bool
	}{
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 3 件（TestA・TestB・TestC）、うち落ちて直した 1 件。\n", true, true},
		{"## Report\n- **変種:** T-0001-r1 の指摘のうち直した ２ 件。当てた変種 ２ 件。\n", true, true},
		{"## Report\n変種：T-0001-r1 の指摘のうち直した 0 件。当てた変種 0 件（指摘は誤りと読んだ）。\n", true, true},
		{"## Report\n### 確認\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 1 件。\n", true, true},
		// 当てた変種が直した指摘の数に届かない
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 3 件。当てた変種 1 件。\n", true, false},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 0 件。\n", true, false},
		// 雛形のまま・数を書かない・変種の数が無い
		{"## Report\n変種: <前の回のレビューの課題> の指摘のうち直した N 件。当てた変種 V 件\n", false, false},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した N 件。当てた変種 V 件\n", false, false},
		{"## Report\n変種: T-0001-r1 の指摘は直した 1 件。\n", false, false},
		{"## Report\n変種: T-0001-r1 済み。\n", false, false},
		// 別のレビューの課題（前の回より古い回・番号の続く課題）を名指す行
		{"## Report\n変種: T-0001-r0 の指摘のうち直した 1 件。当てた変種 2 件。\n", false, false},
		{"## Report\n変種: T-0001-r12 の指摘のうち直した 1 件。当てた変種 2 件。\n", false, false},
		{"## Report\n変種: 指摘のうち直した 1 件。当てた変種 2 件。\n", false, false},
		// 節の外・コードフェンス・字下げのコードブロック・HTML の注釈の中
		{"## Report\n直した。\n## Remember\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 2 件。\n", false, false},
		{"## Report\n```\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 2 件。\n```\n", false, false},
		{"## Report\n\n    変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 2 件。\n", false, false},
		{"## Report\n<!--\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 2 件。\n-->\n", false, false},
		// 足りない行と足りる行が並べば、足りる行を読む
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 2 件。当てた変種 1 件。\n変種: T-0001-r1 の指摘のうち直した 2 件。当てた変種 4 件。\n", true, true},
		// 数は int に収まる数として読む。int の範囲を超える数を桁あふれで小さい数に読んで通さない（2^64+1 は 1 に読まれていた）
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 18446744073709551617 件。当てた変種 1 件。\n", true, false},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 18446744073709551617 件。\n", true, false},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した １８４４６７４４０７３７０９５５１６１７ 件。当てた変種 １ 件。\n", true, false},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 9223372036854775808 件。当てた変種 9223372036854775808 件。\n", true, false},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 1８446744073709551617 件。当てた変種 1 件。\n", true, false},
		// 前の回の指摘の数に上限は無い。足した分岐の上限（200）はかけない
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 201 件。当てた変種 201 件。\n", true, true},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した ２０１ 件。当てた変種 ２０１ 件。\n", true, true},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 201 件。当てた変種 200 件。\n", true, false},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 9223372036854775807 件。当てた変種 9223372036854775807 件。\n", true, true},
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 0001 件。当てた変種 00000000000000000000001 件。\n", true, true},
		// 収まらない行と足りる行が並べば、足りる行を読む
		{"## Report\n変種: T-0001-r1 の指摘のうち直した 18446744073709551617 件。当てた変種 1 件。\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 1 件。\n", true, true},
	} {
		found, enough, _, _, _, _ := variantLine(c.md, "T-0001-r1")
		if found != c.found || enough != c.enough {
			t.Errorf("variantLine(%q) = %v, %v, want %v, %v", c.md, found, enough, c.found, c.enough)
		}
	}
}

// 前の回のレビューに Must fix 以上の critical・major が返ったあとの頼み直しは、報告に変種の行が無ければ断り、report.json も報告も書かない。
// 根拠の出来事: 指摘の入力だけを塞いで頼み直し、同じ照合の別の入力が次の回でまた major になる周回が重なった（1件は3回続いた）。
// 前の回に critical・major が無い頼み直しには行を求めない。
func TestReviewRequestNeedsVariantsAfterMajor(t *testing.T) {
	major := `{"severity": "major", "file": "internal/a.go", "line": 3}`
	const ok = "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（記録 1・2。TestA・TestB）、うち落ちて直した 0 件。\n"
	for _, c := range []struct {
		name, mustFix, findings, stdin, prev, want string
	}{
		{"前の回に major・行が無い（根拠の出来事）", "major", major, "## Report\n直した。\n", "", "前の回のレビュー T-0001-r2 に critical・major が返った"},
		{"前の回に critical・前の報告に行が無い", "major", `{"severity": "critical", "file": "a.go", "line": 1}`, "", "## Report\n直した。\n", "前の回のレビュー T-0001-r2 に critical・major が返った"},
		{"前の回に major・行が古い回を名指す", "major", major, "", "## Report\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 2 件。\n", "前の回のレビュー T-0001-r2 に critical・major が返った"},
		{"前の回に major・行がコードフェンスの中", "major", major, "## Report\n```\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件。\n```\n", "", "前の回のレビュー T-0001-r2 に critical・major が返った"},
		{"前の回に major・変種が直した数に届かない", "major", major + "," + major, "## Report\n変種: T-0001-r2 の指摘のうち直した 2 件。当てた変種 1 件。\n", "", "当てた変種（1 件）が、T-0001-r2 の指摘のうち直した数（2 件）より少ない"},
		// 桁あふれで直した 1 件と読まれて通っていた入力（2^64+1）。int に収まらない数は読まずに断る
		{"前の回に major・直した数が int に収まらない", "major", major, "## Report\n変種: T-0001-r2 の指摘のうち直した 18446744073709551617 件。当てた変種 1 件。\n", "", "報告の「変種:」の行の件数 18446744073709551617 は多すぎる（数として読めない）"},
		{"前の回に major・変種の数が int に収まらない", "major", major, "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 18446744073709551617 件。\n", "", "報告の「変種:」の行の件数 18446744073709551617 は多すぎる（数として読めない）"},
		// 前の回の指摘の数に上限は無いので、201 件を直して変種を 201 件当てた行は件数では断らない（足した分岐の上限 200 をかけない）。
		// 記録の数で断り、理由が当てた変種を 201 件と読んだことを示す
		{"前の回に major・直した数が 201 件", "major", major, "## Report\n変種: T-0001-r2 の指摘のうち直した 201 件。当てた変種 201 件（記録 1・2）。\n", "", "当てた変種（201 件）のうち、T-0001-r2 が見た commit 000000000000 の木で落ちた記録は 2 件"},
		{"前の回に major・行がある", "major", major, ok, "", ""},
		{"前の回に major・前の報告に行がある", "major", major, "", ok, ""},
		{"前の回に minor だけ", "major", `{"severity": "minor", "file": "a.go", "line": 1}`, "## Report\n直した。\n", "", ""},
		{"前の回に指摘が無い（rebase のあとの頼み直し）", "major", "", "## Report\n", "", ""},
		// 課題の前からあったと申告した major も数える（gate は足した行への申告を数えて fix を返す）。直していなければ「直した 0 件」で足りる
		{"前の回の major は課題の前からあったと申告", "major", `{"severity": "major", "file": "a.go", "line": 1, "preexisting": true}`, "## Report\n", "", "前の回のレビュー T-0001-r2 に critical・major が返った"},
		{"前の回の申告した major を直していない", "major", `{"severity": "major", "file": "a.go", "line": 1, "preexisting": true}`, "## Report\n変種: T-0001-r2 の指摘のうち直した 0 件。当てた変種 0 件。\n", "", ""},
		{"Must fix が critical で前の回は major", "critical", major, "## Report\n", "", ""},
		{"Must fix が minor で前の回は minor だけ", "minor", `{"severity": "minor", "file": "a.go", "line": 1}`, "## Report\n", "", ""},
		// 前の回は回の番号で選ぶ。古い回（r1）に kanban set が打たれて updated が新しくなっても、前の回は r2 のまま
		{"古い回の updated が新しい・行が古い回を名指す", "major", major, "## Report\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 2 件。\n", "", "前の回のレビュー T-0001-r2 に critical・major が返った"},
		{"古い回の updated が新しい・行が前の回を名指す", "major", major, ok, "", ""},
		// gate がレビューに数えない子課題（担当の端末が足した・実装と同じブランド）は前の回に選ばない。r1 の major の変種を求める
		{"数えない r2（担当が足した）に minor・行が無い", "major", `{"severity": "minor", "file": "a.go", "line": 1}`, "## Report\n", "", "前の回のレビュー T-0001-r1 に critical・major が返った"},
		{"数えない r2（同じブランド）に minor・行が無い", "major", `{"severity": "minor", "file": "a.go", "line": 1}`, "## Report\n", "", "前の回のレビュー T-0001-r1 に critical・major が返った"},
		{"数えない r2（足した記録が無い）に minor・行が無い", "major", `{"severity": "minor", "file": "a.go", "line": 1}`, "## Report\n", "", "前の回のレビュー T-0001-r1 に critical・major が返った"},
		{"数えない r2（担当が足した）・行が r1 を名指す", "major", `{"severity": "minor", "file": "a.go", "line": 1}`, "## Report\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 1 件（記録 3）。\n", "", ""},
		// r1 の変種の記録は r1 が見た commit で撮る。r2 が見た commit の記録では数えない
		{"数えない r2（担当が足した）・行が r1 を名指し r2 の commit の記録を指す", "major", `{"severity": "minor", "file": "a.go", "line": 1}`, "## Report\n変種: T-0001-r1 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", "", "記録 1 は commit 000000000000 で撮った（T-0001-r1 が見た commit 000000000000 でない）"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.task["must_fix"] = c.mustFix
			r1 := map[string]any{"id": "T-0001-r1", "parent": "T-0001", "status": "review", "profile": "codex-review", "created": "2026-11-04T12:00:00Z", "updated": "2026-11-05T00:00:00Z"}
			if strings.HasPrefix(c.name, "古い回の updated が新しい") {
				r1["updated"] = "2026-11-07T00:00:00Z"
			}
			r2 := map[string]any{"id": "T-0001-r2", "parent": "T-0001", "status": "review", "profile": "codex-review", "created": "2026-11-05T12:00:00Z", "updated": "2026-11-06T00:00:00Z"}
			r2By := "terminal:t5"
			switch {
			case strings.HasPrefix(c.name, "数えない r2（担当が足した）"):
				r2By = "terminal:t7"
			case strings.HasPrefix(c.name, "数えない r2（同じブランド）"):
				r2["profile"] = "claude-review"
			}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task, r1, r2}))
			log := addedBy(t, "terminal:t5", "T-0001-r1")
			if !strings.HasPrefix(c.name, "数えない r2（足した記録が無い）") {
				log += addedBy(t, r2By, "T-0001-r2")
			}
			f.write("kanban/log.jsonl", log)
			f.write("kanban/issues/T-0001-r1/library/findings.json", `{"commit": "0000000000000000000000000000000000000002", "findings": [`+major+`]}`)
			f.write("kanban/issues/T-0001-r2/library/findings.json", `{"commit": "`+other+`", "findings": [`+c.findings+`]}`)
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			// 変種の記録: 1・2 は r2 が見た commit、3 は r1 が見た commit で、どちらも直す前の木で落ちた
			f.run(1, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.run(2, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.run(3, "fail", 1, "0000000000000000000000000000000000000002", "2026-11-05T01:00:00Z")
			// 同じ command を、今の HEAD の木で通した記録（直しで落ちなくなったことを示す）
			for _, n := range []int{1, 2, 3} {
				f.runOf(10+n, n, "pass", 0, f.head, "2026-11-06T02:00:00Z", false)
			}
			f.write("prhead", f.prHead+"\n")
			if c.prev != "" {
				f.write("kanban/issues/T-0001/report.md", c.prev)
			}
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(c.stdin), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.want == "" {
				if rc != 0 || reported != nil || !strings.Contains(string(report), `"round": 3`) {
					t.Fatalf("rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), report)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) {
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

// 前の回に critical・major が返ったあとの頼み直しは、当てた変種ごとに、前の回のレビューが見た commit の木で落ちた記録（fail を期待し、
// 前の回のレビュアーの課題ができたあとに撮ったもの）を「変種:」の行が指さなければ断り、report.json も報告も書かない。
// 根拠の出来事は2つ。どちらも行の数は足りていて通り、次の回で同じ照合の別の形が critical か major で返った:
//   - 直しが字の種類で外の文を絞り、変種も直しが絞る字の種類（空白・日本語を含む名前）で選んだ。直す前の木でも写さない名前が
//     変種に入り、直す前の木で写る字の種類（ASCII だけの名前）は当てなかった。行は検査の名前だけを並べ、記録を指していない
//   - 変種が直しの足した判定そのもので、直しを戻した木（直したあとの commit）で落ちることだけを見ていた
//
// 記録は、変種を前の回のレビューが見た木に当てたことを示す。直しの形に寄せた変種は、その木で落ちないか、その木では撮れない。
func TestReviewRequestVariantRuns(t *testing.T) {
	const seen = other // 前の回のレビューが見た commit
	major := `{"severity": "major", "file": "internal/a.go", "line": 3}`
	type run struct {
		n             int
		expect        string
		code          int
		commit, start string
	}
	good := func(n int) run { return run{n, "fail", 1, seen, "2026-11-06T01:00:00Z"} }
	for _, c := range []struct {
		name, stdin string
		runs        []run
		want        string
	}{
		// 根拠の出来事 1 を写した行（検査の名前だけを並べ、記録を指さない）
		{"根拠: 直しの字の種類に寄せた変種を検査の名前で並べた", "## Report\n変種: T-0001-r2 の指摘のうち直した 2 件。当てた変種 8 件（TestCopyOutsideText のタイトルだけの commit・番号で終わる commit・merge commit のタイトル・同じ名前で終わるパスに外の人の名前が混ざる回・外の人の名前だけの回、TestNameMissingTopLevel のファイル・フォルダ・深いパスの3つ）、うち落ちて直した 7 件（外の人の名前だけの回は直しのあとに書いた）。\n",
			nil, "当てた変種（8 件）のうち、T-0001-r2 が見た commit 000000000000 の木で落ちた記録は 0 件（行が記録を指していない）"},
		// 根拠の出来事 2 を写した行（直しの判定を、直しを戻した木で見た）。記録を指しても、直したあとの commit で撮った記録は数えない
		{"根拠: 直しの判定を直しを戻した木で見た", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（起動記録 0 件の note を集計で見る判定、数える記録が無いときの note の行頭を見る判定）、うち落ちて直した 0 件（どちらも直しを戻した木では落ち、今の HEAD では通る）。\n",
			nil, "落ちた記録は 0 件（行が記録を指していない）"},
		{"根拠: 直しを戻した木の記録を指す", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（記録 4・5。直しを戻した木では落ちる）。\n",
			[]run{{4, "fail", 1, "@head", "2026-11-06T01:00:00Z"}, {5, "fail", 1, "@head", "2026-11-06T01:00:00Z"}}, "記録 4 は commit "},
		// 変種ごとの記録が前の回の木で落ちていれば頼める（半角・全角の番号、・、, の並べ方、記録を2か所に分けた書き方）
		{"前の回の木で落ちた記録を変種ごとに指す", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（記録 1・2。TestA・TestB）。\n", []run{good(1), good(2)}, ""},
		{"全角の番号と読点", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（記録 １、２）。\n", []run{good(1), good(2)}, ""},
		{"記録を分けて書く", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（TestA は記録 1, TestB は記録 2）。\n", []run{good(1), good(2)}, ""},
		{"直した 0 件・変種 0 件は記録を求めない", "## Report\n変種: T-0001-r2 の指摘のうち直した 0 件。当てた変種 0 件（指摘は誤りと読んだ）。\n", nil, ""},
		// 数えない記録
		{"同じ記録を2つの変種に数える", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（記録 1・1）。\n", []run{good(1)}, "落ちた記録は 1 件（数えた記録が当てた変種に足りない）"},
		{"一つの記録で2つの変種を撮る", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（記録 1）。\n", []run{good(1)}, "落ちた記録は 1 件"},
		{"記録が無い", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 9）。\n", nil, "記録 9 が無い"},
		{"記録が pass を期待する", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{{1, "pass", 0, seen, "2026-11-06T01:00:00Z"}}, "記録 1 は fail を期待していない（pass）"},
		// 直す前の木で落ちない変種（直す前から通る入力）は、fail を期待しても終了コード 0 で、数えない
		{"直す前の木で落ちない変種", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{{1, "fail", 0, seen, "2026-11-06T01:00:00Z"}}, "記録 1 は落ちていない（終了コード 0）"},
		// command が見つからない（127）・signal で止まった（-1）記録は、検査が動いていないので落ちたと数えない
		{"command が見つからずに 127", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{{1, "fail", 127, seen, "2026-11-06T01:00:00Z"}}, "記録 1 は検査が動いていない終了コード 127 で終わった"},
		{"signal で止まった", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{{1, "fail", -1, seen, "2026-11-06T01:00:00Z"}}, "記録 1 は検査が動いていない終了コード -1 で終わった"},
		{"前の回より古い回の木で撮った", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{{1, "fail", 1, "0000000000000000000000000000000000000002", "2026-11-06T01:00:00Z"}}, "記録 1 は commit 000000000000 で撮った（T-0001-r2 が見た commit 000000000000 でない）"},
		// 前の回を頼む前に、見られる commit で撮った記録（1回目の受け入れ条件の記録など）は、変種の記録に数えない
		{"前の回のレビュアーができる前に撮った", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{{1, "fail", 1, seen, "2026-11-05T11:59:59Z"}}, "記録 1 は T-0001-r2 を頼む前に撮った（started_at 2026-11-05T11:59:59Z）"},
		{"番号が int に収まらない", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 18446744073709551617）。\n", nil, "記録 18446744073709551617 は番号として読めない"},
		{"番号が 0", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 0）。\n", nil, "記録 0 は番号として読めない"},
		// 反論の段で見つけた素通り: 同じ command の記録を2つ撮れば変種2件に数えていた（変種は別の入力なので command も違う）
		{"同じ command の記録を2つの変種に数える", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 2 件（記録 1・2）。\n", []run{good(1), good(2)}, "記録 2 は記録 1 と同じ command"},
		// 出力の無い記録は証拠にならない（受け入れ条件の記録と同じ）
		{"記録の出力が無い", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 の出力 runs/1.log が無い"},
		// ビルドの失敗で落ちた記録は、指摘と同じ誤りで落ちていない（直しが足した名前を呼ぶ検査を前の回の木に置くと、どれも落ちる）
		{"ビルドの失敗で落ちた", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 はビルドの失敗で落ちた"},
		// 前の回のレビュアーの課題の created が読めないとき、時刻を見ずに数えない（読めないものを制約なしと取り違えない）
		{"前の回のレビュアーの created が読めない", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "T-0001-r2 の created（「昨日」）が読めない"},
		// 記録の id が番号と違う写しは数えない
		{"記録の id が番号と違う", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 が読めない（id が 7）"},
		// レビューの指摘: 指摘と関係なく落ちる記録（false など）も数えていた。前の回の木で落ちた記録と同じ command を、今の HEAD の
		// commit していない変更の無い木で通した記録が無ければ数えない（直しで結果が変わった command だけが、同じ誤りの変種の証拠になる）
		{"変種の記録がfalse", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 と同じ command を今の HEAD"},
		{"直しと関係なく落ちる検査", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 と同じ command を今の HEAD"},
		{"今のHEADの通った記録がdirty", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 と同じ command を今の HEAD"},
		{"今のHEADの通った記録が古いcommit", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 と同じ command を今の HEAD"},
		{"今のHEADの通った記録のcommandが違う", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 と同じ command を今の HEAD"},
		// 直した疑いの変種: 同じ command が離れた番号にある・出力がフォルダ・セットアップの失敗・created が空
		{"離れた番号の記録が同じ command", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 3 件（記録 1・2・3）。\n", []run{good(1), good(2), good(3)}, "記録 3 は記録 1 と同じ command"},
		{"記録の出力がフォルダ", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 の出力 runs/1.log が無い"},
		{"セットアップの失敗で落ちた", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "記録 1 はビルドの失敗で落ちた"},
		{"前の回のレビュアーの created が空", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{good(1)}, "T-0001-r2 の created（「」）が読めない"},
		// 前の回のレビュアーができたあと、返す（updated）より前に撮った記録は数える（比べるのは created）
		{"レビュアーができたあと返す前に撮った", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", []run{{1, "fail", 1, seen, "2026-11-05T18:00:00Z"}}, ""},
		// 数える記録が変種の数に届けば、ほかの記録が数えられなくても頼める
		{"数えない記録が混ざっても届く", "## Report\n変種: T-0001-r2 の指摘のうち直した 1 件。当てた変種 1 件（記録 1・9）。\n", []run{good(1)}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			r1 := map[string]any{"id": "T-0001-r1", "parent": "T-0001", "status": "review", "profile": "codex-review", "created": "2026-11-04T12:00:00Z", "updated": "2026-11-05T00:00:00Z"}
			r2 := map[string]any{"id": "T-0001-r2", "parent": "T-0001", "status": "review", "profile": "codex-review", "created": "2026-11-05T12:00:00Z", "updated": "2026-11-06T00:00:00Z"}
			switch c.name {
			case "前の回のレビュアーの created が読めない":
				r2["created"] = "昨日"
			case "前の回のレビュアーの created が空":
				delete(r2, "created")
			}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task, r1, r2}))
			f.write("kanban/log.jsonl", addedBy(t, "terminal:t5", "T-0001-r1", "T-0001-r2"))
			f.write("kanban/issues/T-0001-r1/library/findings.json", `{"commit": "0000000000000000000000000000000000000002", "findings": [`+major+`]}`)
			f.write("kanban/issues/T-0001-r2/library/findings.json", `{"commit": "`+seen+`", "findings": [`+major+`]}`)
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			for _, r := range c.runs {
				commit := r.commit
				if commit == "@head" {
					commit = f.head
				}
				f.run(r.n, r.expect, r.code, commit, r.start)
				// 前の回の木で落ちた記録には、同じ command を今の HEAD の木で通した記録を添える（添え方を崩す場面は下で書き直す）
				if r.expect == "fail" && r.code != 0 && commit == seen {
					f.runOf(100+r.n, r.n, "pass", 0, f.head, "2026-11-06T02:00:00Z", false)
				}
			}
			lib := "kanban/issues/T-0001/library/runs/"
			switch c.name {
			case "変種の記録がfalse":
				// 指摘と関係なく落ちる command（false）は、今の HEAD でも通らない
				f.runOf(101, 1, "fail", 1, f.head, "2026-11-06T02:00:00Z", false)
				for _, n := range []int{1, 101} {
					b, _ := os.ReadFile(filepath.Join(f.root, lib+fmt.Sprintf("%d.json", n)))
					f.write(lib+fmt.Sprintf("%d.json", n), strings.Replace(string(b), `["go","test","-run","TestVariant1","./..."]`, `["false"]`, 1))
				}
			case "直しと関係なく落ちる検査":
				// 前の回の木でも今の HEAD でも落ちる検査（直しで結果が変わらない）
				f.runOf(101, 1, "fail", 1, f.head, "2026-11-06T02:00:00Z", false)
			case "今のHEADの通った記録がdirty":
				f.runOf(101, 1, "pass", 0, f.head, "2026-11-06T02:00:00Z", true)
			case "今のHEADの通った記録が古いcommit":
				f.runOf(101, 1, "pass", 0, "0000000000000000000000000000000000000009", "2026-11-06T02:00:00Z", false)
			case "今のHEADの通った記録のcommandが違う":
				f.runOf(101, 7, "pass", 0, f.head, "2026-11-06T02:00:00Z", false)
			case "同じ command の記録を2つの変種に数える":
				b, _ := os.ReadFile(filepath.Join(f.root, lib+"1.json"))
				f.write(lib+"2.json", strings.Replace(strings.Replace(string(b), `"id":1,`, `"id":2,`, 1), `runs/1.log`, `runs/2.log`, 1))
			case "離れた番号の記録が同じ command":
				b, _ := os.ReadFile(filepath.Join(f.root, lib+"1.json"))
				f.write(lib+"3.json", strings.Replace(strings.Replace(string(b), `"id":1,`, `"id":3,`, 1), `runs/1.log`, `runs/3.log`, 1))
			case "記録の出力が無い":
				os.Remove(filepath.Join(f.root, lib+"1.log"))
			case "記録の出力がフォルダ":
				os.Remove(filepath.Join(f.root, lib+"1.log"))
				os.Mkdir(filepath.Join(f.root, lib+"1.log"), 0o755)
			case "セットアップの失敗で落ちた":
				f.write(lib+"1.log", "FAIL\tandon/internal/issue [setup failed]\n")
			case "ビルドの失敗で落ちた":
				f.write(lib+"1.log", "# andon/internal/issue [andon/internal/issue.test]\ninternal/issue/x_test.go:3:2: undefined: fixedName\nFAIL\tandon/internal/issue [build failed]\n")
			case "記録の id が番号と違う":
				b, _ := os.ReadFile(filepath.Join(f.root, lib+"1.json"))
				f.write(lib+"1.json", strings.Replace(strings.Replace(string(b), `"id":1,`, `"id":7,`, 1), `runs/1.log`, `runs/7.log`, 1))
			}
			f.write("prhead", f.prHead+"\n")
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(c.stdin), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.want == "" {
				if rc != 0 || reported != nil || !strings.Contains(string(report), `"round": 3`) {
					t.Fatalf("rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), report)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) {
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

// 回の番号の無いレビュアーの課題（<id>-rN でない id）どうしは、updated の新しいほうを前の回に選ぶ（直した選び方の変種）。
func TestReviewRequestVariantsPlainReviewerIDs(t *testing.T) {
	major := `{"severity": "major", "file": "internal/a.go", "line": 3}`
	for _, c := range []struct{ name, stdin, want string }{
		{"古いほうを名指す", "## Report\n変種: T-0002 の指摘のうち直した 1 件。当てた変種 1 件。\n", "前の回のレビュー T-0003 に critical・major が返った"},
		{"新しいほうを名指す", "## Report\n変種: T-0003 の指摘のうち直した 1 件。当てた変種 1 件（記録 1）。\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			a := map[string]any{"id": "T-0002", "parent": "T-0001", "status": "review", "profile": "codex-review", "created": "2026-11-04T12:00:00Z", "updated": "2026-11-05T00:00:00Z"}
			b := map[string]any{"id": "T-0003", "parent": "T-0001", "status": "review", "profile": "codex-review", "created": "2026-11-05T12:00:00Z", "updated": "2026-11-06T00:00:00Z"}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task, b, a}))
			f.write("kanban/log.jsonl", addedBy(t, "terminal:t5", "T-0002", "T-0003"))
			f.write("kanban/issues/T-0002/library/findings.json", `{"commit": "0000000000000000000000000000000000000002", "findings": [`+major+`]}`)
			f.write("kanban/issues/T-0003/library/findings.json", `{"commit": "`+other+`", "findings": [`+major+`]}`)
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.run(1, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.runOf(11, 1, "pass", 0, f.head, "2026-11-06T02:00:00Z", false)
			f.write("prhead", f.prHead+"\n")
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(c.stdin), &out, &errb)
			if c.want == "" {
				if rc != 0 {
					t.Fatalf("rc=%d err=%q", rc, errb.String())
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) {
				t.Fatalf("want rc 1 with %q, got rc=%d err=%q", c.want, rc, errb.String())
			}
		})
	}
}

// review_request.previous（前回の commit）は、回の番号（<id>-rN の N）の大きいレビュアーの課題の commit を選び、
// 番号が同じ（番号の無い課題どうし）なら updated の新しいほうを選ぶ。updated は古い回に kanban set を打っても進むので、
// updated だけで選ぶと前回が古い回の commit にずれる。どの子課題を選ぶ元に入れるかは変えない（gate が数えない子課題も入る）。
func TestReviewRequestPreviousByRound(t *testing.T) {
	const c1, c2, c3 = "0000000000000000000000000000000000000002", "0000000000000000000000000000000000000003", other
	type rev struct{ id, updated, commit, by string }
	for _, c := range []struct {
		name string
		revs []rev
		want string
	}{
		{"古い回の updated が新しい", []rev{{"T-0001-r1", "2026-11-07T00:00:00Z", c1, "terminal:t5"}, {"T-0001-r2", "2026-11-06T00:00:00Z", c2, "terminal:t5"}}, c2},
		{"回の順と updated の順が同じ", []rev{{"T-0001-r1", "2026-11-05T00:00:00Z", c1, "terminal:t5"}, {"T-0001-r2", "2026-11-06T00:00:00Z", c2, "terminal:t5"}}, c2},
		{"3回のうち真ん中の updated が一番新しい", []rev{{"T-0001-r1", "2026-11-05T00:00:00Z", c1, "terminal:t5"}, {"T-0001-r2", "2026-11-09T00:00:00Z", c2, "terminal:t5"}, {"T-0001-r3", "2026-11-06T00:00:00Z", c3, "terminal:t5"}}, c3},
		// 回の番号は数で比べる（字で比べると r10 が r9 より前になる）
		{"2 桁の回は 1 桁の回より後", []rev{{"T-0001-r9", "2026-11-07T00:00:00Z", c1, "terminal:t5"}, {"T-0001-r10", "2026-11-06T00:00:00Z", c2, "terminal:t5"}}, c2},
		{"番号の無い課題どうしは updated の新しいほう", []rev{{"T-0003", "2026-11-06T00:00:00Z", c2, "terminal:t5"}, {"T-0002", "2026-11-07T00:00:00Z", c1, "terminal:t5"}}, c1},
		{"番号の無い課題より番号のある回", []rev{{"T-0001-r1", "2026-11-05T00:00:00Z", c2, "terminal:t5"}, {"T-0002", "2026-11-07T00:00:00Z", c1, "terminal:t5"}}, c2},
		{"gate が数えない回も選ぶ元に入る", []rev{{"T-0001-r1", "2026-11-07T00:00:00Z", c1, "terminal:t5"}, {"T-0001-r2", "2026-11-06T00:00:00Z", c2, "terminal:t7"}}, c2},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			list := []any{f.task}
			log := ""
			for _, r := range c.revs {
				list = append(list, map[string]any{"id": r.id, "parent": "T-0001", "status": "review", "profile": "codex-review", "updated": r.updated})
				log += addedBy(t, r.by, r.id)
				f.write("kanban/issues/"+r.id+"/library/findings.json", `{"commit": "`+r.commit+`", "findings": []}`)
			}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js(list))
			f.write("kanban/log.jsonl", log)
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.write("prhead", f.prHead+"\n")
			var out, errb bytes.Buffer
			if rc := Main([]string{"review-request", "T-0001"}, strings.NewReader("## Report\n"), &out, &errb); rc != 0 {
				t.Fatalf("rc=%d err=%q", rc, errb.String())
			}
			b, err := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			if err != nil {
				t.Fatal(err)
			}
			var r struct {
				ReviewRequest *struct {
					Round    int     `json:"round"`
					Previous *string `json:"previous"`
				} `json:"review_request"`
			}
			if err := json.Unmarshal(b, &r); err != nil || r.ReviewRequest == nil || r.ReviewRequest.Previous == nil {
				t.Fatalf("report.json の review_request.previous を読めない: err=%v report=%s", err, b)
			}
			if got := *r.ReviewRequest.Previous; got != c.want {
				t.Fatalf("previous = %s, want %s", got, c.want)
			}
		})
	}
}

// 在るのに読めないレビュアーの findings.json（壊れた JSON・形が違う・フォルダ・行き先の無い symlink・読む権限が無い）は、
// 黙って飛ばさず、課題の id と理由を stderr に名指し、報告の ## レビュー依頼 の行にも書いて頼む（回の前回と前の回のレビューには数えない）。
// 頼み直しは断らない: dispatcher は読めない findings.json を結果を残さずに返ったと数え、担当の頼み直しでレビュアーを起動し直す。
// 無い findings.json（結果を残さずに返ったレビュアー）は今までどおり名指さずに飛ばす。
// 動いているレビュアー・HEAD のレビューがもうある、で断るときは理由の1行だけを出し、読めない課題を名指さない。
func TestReviewRequestNamesUnreadableFindings(t *testing.T) {
	const c1, c2 = "0000000000000000000000000000000000000002", other
	ok := func(commit string) string { return `{"commit": "` + commit + `", "findings": []}` }
	for _, c := range []struct {
		name, r1, r2, r2status, refuse, named, why, previous string
	}{
		{"前の回が壊れた JSON", ok(c1), `{"commit": "` + c2 + `", "findings": [`, "review", "", "T-0001-r2", "", c1},
		{"前の回の commit が40桁でない", ok(c1), `{"commit": "abc", "findings": []}`, "review", "", "T-0001-r2", "T-0001-r2（commit が40桁・小文字でない）", c1},
		{"前の回の findings が無いキー", ok(c1), `{"commit": "` + c2 + `"}`, "review", "", "T-0001-r2", "T-0001-r2（findings が無い）", c1},
		{"前の回に知らないキー", ok(c1), `{"commit": "` + c2 + `", "findings": [], "note": "x"}`, "review", "", "T-0001-r2", "", c1},
		{"前の回の指摘の line が 0", ok(c1), `{"commit": "` + c2 + `", "findings": [{"severity": "major", "file": "a.go", "line": 0}]}`, "review", "", "T-0001-r2", "", c1},
		{"前の回が空のファイル", ok(c1), "", "review", "", "T-0001-r2", "", c1},
		{"前の回の findings.json がフォルダ", ok(c1), "<dir>", "review", "", "T-0001-r2", "", c1},
		{"前の回の findings.json が行き先の無い symlink", ok(c1), "<dangling>", "review", "", "T-0001-r2", "", c1},
		{"前の回の findings.json を読む権限が無い", ok(c1), "<noperm>", "review", "", "T-0001-r2", "", c1},
		{"古い回が壊れた JSON", "{", ok(c2), "review", "", "T-0001-r1", "", c2},
		{"2つとも読めない", "{", "{", "done", "", "T-0001-r1・T-0001-r2", "", ""},
		// 読めない findings.json に依らない断りは、理由の1行だけを出す
		{"動いているレビュアーの断り", "{", "<none>", "doing", "レビュアー T-0001-r2 がまだ動いている", "", "", ""},
		{"HEAD のレビューがもうあるの断り", "{", "<head>", "review", "のレビューはもうある（T-0001-r2）", "", "", ""},
		// 今までどおり名指さずに頼める
		{"前の回の findings.json が無い（結果を残さずに返った）", ok(c1), "<none>", "review", "", "", "", c1},
		{"前の回のフォルダごと無い", ok(c1), "<nolib>", "review", "", "", "", c1},
		{"2つとも読める", ok(c1), ok(c2), "review", "", "", "", c2},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			r1 := map[string]any{"id": "T-0001-r1", "parent": "T-0001", "status": "done", "profile": "codex-review", "updated": "2026-11-05T00:00:00Z"}
			r2 := map[string]any{"id": "T-0001-r2", "parent": "T-0001", "status": c.r2status, "profile": "codex-review", "updated": "2026-11-06T00:00:00Z"}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task, r1, r2}))
			f.write("kanban/log.jsonl", addedBy(t, "terminal:t5", "T-0001-r1", "T-0001-r2"))
			f.write("kanban/issues/T-0001-r1/library/findings.json", c.r1)
			lib := filepath.Join(f.root, "kanban/issues/T-0001-r2/library")
			fp := filepath.Join(lib, "findings.json")
			switch c.r2 {
			case "<none>":
				f.write("kanban/issues/T-0001-r2/brief.md", "x\n")
				if err := os.MkdirAll(lib, 0o755); err != nil {
					t.Fatal(err)
				}
			case "<nolib>":
			case "<head>":
				f.write("kanban/issues/T-0001-r2/library/findings.json", ok(f.head))
			case "<dir>":
				if err := os.MkdirAll(fp, 0o755); err != nil {
					t.Fatal(err)
				}
			case "<dangling>":
				if err := os.MkdirAll(lib, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(lib, "missing.json"), fp); err != nil {
					t.Fatal(err)
				}
			case "<noperm>":
				if os.Geteuid() == 0 {
					t.Skip("root は読む権限が無くても読める")
				}
				f.write("kanban/issues/T-0001-r2/library/findings.json", ok(c2))
				if err := os.Chmod(fp, 0o000); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(fp, 0o644) })
			default:
				f.write("kanban/issues/T-0001-r2/library/findings.json", c.r2)
			}
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.write("prhead", f.prHead+"\n")
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader("## Report\n"), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			md, _ := os.ReadFile(filepath.Join(f.root, "reported-T-0001"))
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.refuse != "" {
				if rc != 1 || !strings.Contains(errb.String(), c.refuse) || strings.Contains(errb.String(), "findings.json が読めない") {
					t.Fatalf("want rc 1 with %q only, got rc=%d err=%q", c.refuse, rc, errb.String())
				}
				if reported == nil || string(report) != f.report {
					t.Fatalf("断ったのに書いた: reported=%v report=%s", reported == nil, report)
				}
				return
			}
			var r struct {
				ReviewRequest *struct {
					Round    int     `json:"round"`
					Previous *string `json:"previous"`
				} `json:"review_request"`
			}
			if rc != 0 || reported != nil || json.Unmarshal(report, &r) != nil || r.ReviewRequest == nil {
				t.Fatalf("rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), report)
			}
			prev := ""
			if r.ReviewRequest.Previous != nil {
				prev = *r.ReviewRequest.Previous
			}
			if r.ReviewRequest.Round != 3 || prev != c.previous {
				t.Fatalf("round=%d previous=%q, want 3 と %q", r.ReviewRequest.Round, prev, c.previous)
			}
			if c.named == "" {
				if strings.Contains(errb.String(), "findings.json が読めない") || strings.Contains(string(md), "findings.json が読めない") {
					t.Fatalf("読めない findings.json が無いのに名指した: err=%q md=%q", errb.String(), md)
				}
				return
			}
			first, _, _ := strings.Cut(c.named, "・")
			if !strings.Contains(errb.String(), "レビュアーの課題の library/findings.json が読めない: "+first+"（") {
				t.Fatalf("stderr が読めない findings.json の課題 %s を名指さない: %q", first, errb.String())
			}
			for _, id := range strings.Split(c.named, "・") {
				if !strings.Contains(errb.String(), id+"（") {
					t.Fatalf("stderr が読めない findings.json の課題 %s を名指さない: %q", id, errb.String())
				}
			}
			if c.why != "" && !strings.Contains(errb.String(), c.why) {
				t.Fatalf("stderr が理由 %q を書かない: %q", c.why, errb.String())
			}
			if !strings.Contains(string(md), "。findings.json が読めない "+c.named+" は数えない") {
				t.Fatalf("## レビュー依頼 の行が読めない課題 %s を名指さない: %q", c.named, md)
			}
		})
	}
}

func TestReviewRequestFollowsGateTier(t *testing.T) {
	cases := []struct {
		name   string
		review any
		file   string
		want   string
	}{
		{"review: off でも差分がレベル B なら頼める", "off", "internal/issue/start_test.go", ""},
		{"review: off でも差分がレベル C なら頼める", "off", "model/issue-map.txt", ""},
		{"review: off で差分がレベル A なら断る", "off", "docs/a.md", "issue.yaml の review が off で、差分はレベル A。gate はレビューを求めないので頼めない"},
		{"review: on なら差分がレベル A でも頼める", "on", "docs/a.md", ""},
		{"review が無ければ断る", nil, "internal/issue/start_test.go", "review が on/off でない"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			if c.review == nil {
				delete(f.task, "review")
			} else {
				f.task["review"] = c.review
			}
			f.prFile = c.file
			f.writePRFiles()
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			f.write("kanban/log.jsonl", "")
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.write("prhead", f.prHead+"\n")
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(rebutted), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			if c.want == "" {
				if rc != 0 || !strings.Contains(string(report), `"round": 1`) {
					t.Fatalf("rc=%d err=%q report=%s", rc, errb.String(), report)
				}
				md, _ := os.ReadFile(filepath.Join(f.root, "reported-T-0001"))
				if c.review == "off" && !strings.Contains(string(md), "review は off だが、差分がレベル ") {
					t.Fatalf("レビュー依頼の行に review: off で頼んだ理由が無い: %s", md)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) || string(report) != f.report {
				t.Fatalf("want rc 1 with %q, got rc=%d err=%q report=%s", c.want, rc, errb.String(), report)
			}
		})
	}
}

// report の守り（ADR-0034 決めたこと 11・受け入れ条件 9）: 課題の repo と違う repo の PR は、--pr・--data の pr・
// 前の報告からの引き継ぎのどれで渡しても断り、report.json も報告も書かない。
func TestReportRefusesOtherRepoPR(t *testing.T) {
	const mine, theirs = "https://github.com/example/app/pull/7", "https://github.com/example/other/pull/7"
	cases := []struct {
		name string
		repo string
		prev string
		args []string
		want string
	}{
		{"--pr で違う repo", "github.com/example/app", mine, []string{"--pr", theirs}, "pr の repo（github.com/example/other）が課題の repo（github.com/example/app）と違う"},
		{"--data の pr で違う repo", "github.com/example/app", mine, []string{"--data", `{"pr": "` + theirs + `"}`}, "pr の repo（github.com/example/other）が課題の repo（github.com/example/app）と違う"},
		{"前の報告から違う repo を引き継ぐ", "github.com/example/app", theirs, nil, "pr の repo（github.com/example/other）が課題の repo（github.com/example/app）と違う"},
		{"owner が違う", "github.com/example/app", mine, []string{"--pr", "https://github.com/other/app/pull/7"}, "と違う"},
		{"repo の無い課題に PR", "", "", []string{"--pr", mine}, "repo の無い課題に PR は書かない"},
		{"--pr で同じ repo", "github.com/example/app", "", []string{"--pr", mine}, ""},
		{"--data の pr で同じ repo", "github.com/example/app", "", []string{"--data", `{"pr": "` + mine + `"}`}, ""},
		{"前の報告から同じ repo を引き継ぐ", "github.com/example/app", mine, nil, ""},
		{"repo の無い課題で PR なし", "", "", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			if c.repo != "" {
				f.task["repo"] = c.repo
			}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			prev := `{"commit": "` + f.head + `"}`
			if c.prev != "" {
				prev = `{"commit": "` + f.head + `", "pr": "` + c.prev + `"}`
			}
			if c.repo == "" {
				prev = `{}`
			}
			rp := filepath.Join(f.root, "kanban/issues/T-0001/library/report.json")
			f.write("kanban/issues/T-0001/library/report.json", prev)
			var out, errb bytes.Buffer
			rc := Main(append([]string{"report", "T-0001"}, c.args...), strings.NewReader("## Report\n"), &out, &errb)
			got, _ := os.ReadFile(rp)
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.want == "" {
				if rc != 0 || reported != nil || (c.repo != "" && !strings.Contains(string(got), mine)) {
					t.Fatalf("rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), got)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) || strings.Count(strings.TrimSpace(errb.String()), "\n") != 0 {
				t.Fatalf("want rc 1 with one line %q, got rc=%d err=%q", c.want, rc, errb.String())
			}
			if reported == nil || string(got) != prev {
				t.Fatalf("断ったのに書いた: reported=%v report=%s", reported == nil, got)
			}
		})
	}
}

// report は人が読む報告（Markdown）に見出し「## Report」の行が無ければ断り、report.json も kanban の報告も
// 書かない。前の報告を sed で切り出して書き直し、本文が消えて PR の行だけが残った報告で置き換えたことがあった。
func TestReportRefusesMarkdownWithoutReportHeading(t *testing.T) {
	const pr = "PR: https://github.com/example/app/pull/7\n"
	for _, c := range []struct {
		name string
		md   string
		ok   bool
	}{
		{"本文が消えて PR の行だけが残った", pr, false},
		{"見出しの無い本文", pr + "直した。\n## Next\n- x\n", false},
		{"見出しが違う（### Report）", "### Report\n直した。\n", false},
		{"見出しが違う（## Reports）", "## Reports\n直した。\n", false},
		{"見出しが行の途中", "直した。## Report\n", false},
		{"見出しがコードフェンスの中だけ", pr + "```\n## Report\n```\n", false},
		{"見出しが ~~~ のフェンスの中だけ", pr + "~~~md\n## Report\n~~~\n", false},
		{"見出しが閉じないフェンスの中", pr + "```\n## Report\n直した。\n", false},
		{"短い閉じではフェンスが閉じない", pr + "````\n```\n## Report\n````\n", false},
		{"フェンスのあとに見出し", pr + "```\nx\n```\n## Report\n直した。\n", true},
		{"違う文字ではフェンスが閉じない", pr + "```\n~~~\n```\n## Report\n", true},
		{"PR の行のあとに見出し", pr + "## Report\n直した。\n## Next\n- x\n", true},
		{"見出しだけ", "## Report\n", true},
		{"CRLF の見出し", "## Report\r\n直した。\r\n", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.task["repo"] = "github.com/example/app"
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			rp := filepath.Join(f.root, "kanban/issues/T-0001/library/report.json")
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			var out, errb bytes.Buffer
			rc := Main([]string{"report", "T-0001"}, strings.NewReader(c.md), &out, &errb)
			got, _ := os.ReadFile(rp)
			md, mdErr := os.ReadFile(filepath.Join(f.root, "reported-T-0001"))
			if c.ok {
				if rc != 0 || mdErr != nil || string(md) != c.md {
					t.Fatalf("rc=%d err=%q reported=%q", rc, errb.String(), md)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), "見出し「## Report」の行が無い") || strings.Count(strings.TrimSpace(errb.String()), "\n") != 0 {
				t.Fatalf("want rc 1 with one line, got rc=%d err=%q", rc, errb.String())
			}
			if mdErr == nil || string(got) != f.report {
				t.Fatalf("断ったのに書いた: reported=%v report=%s", mdErr == nil, got)
			}
		})
	}
}

// report の引き継ぎ（ADR-0061 決めたこと 2・受け入れ条件 2）: 知識の欠けの申告 gaps は、--data に無ければ前の
// report.json から引き継ぐ（途中の報告に書いた申告が、最後の書き直しで消えない）。空の配列を渡すと取り下げになり、
// 次の打ち直しでも空のまま。--data に gaps があれば丸ごと置き換える。
func TestReportCarriesGaps(t *testing.T) {
	f := newFixture(t)
	f.task["repo"] = "github.com/example/app"
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	rp := filepath.Join(f.root, "kanban/issues/T-0001/library/report.json")
	report := func(args ...string) *contract.Report {
		t.Helper()
		var out, errb bytes.Buffer
		if rc := Main(append([]string{"report", "T-0001"}, args...), strings.NewReader("## Report\n"), &out, &errb); rc != 0 {
			t.Fatalf("report %v: rc=%d err=%q", args, rc, errb.String())
		}
		r, err := contract.ReadReport(rp)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	two := `{"gaps": [{"kind": "wrong", "where": "AGENTS.md", "text": "一覧が 1 つ違う", "proposal": "合わせる"},` +
		` {"kind": "missing", "where": "docs/operate.md", "text": "順が書いていない"}]}`
	if r := report("--data", two); len(r.Gaps) != 2 {
		t.Fatalf("gaps を書けない: %+v", r.Gaps)
	}
	r := report("--data", `{"remember": ["書き直した"]}`)
	if len(r.Gaps) != 2 || r.Gaps[0].Kind != "wrong" || r.Gaps[0].Proposal == nil || *r.Gaps[0].Proposal != "合わせる" || r.Gaps[1].Where != "docs/operate.md" {
		t.Fatalf("--data に gaps が無いのに前の gaps が残らない: %+v", r.Gaps)
	}
	if r := report(); len(r.Gaps) != 2 {
		t.Fatalf("--data 無しの打ち直しで前の gaps が残らない: %+v", r.Gaps)
	}
	if r := report("--data", `{"gaps": [{"kind": "hard_to_find", "where": "wiki/topics/tool-quirks.md", "text": "遅れて見つけた"}]}`); len(r.Gaps) != 1 || r.Gaps[0].Kind != "hard_to_find" {
		t.Fatalf("--data の gaps で置き換わらない: %+v", r.Gaps)
	}
	if r := report("--data", `{"gaps": []}`); len(r.Gaps) != 0 {
		t.Fatalf("空の配列で取り下げられない: %+v", r.Gaps)
	}
	if b, _ := os.ReadFile(rp); strings.Contains(string(b), "gaps") {
		t.Fatalf("取り下げたのに report.json に gaps が残る: %s", b)
	}
	if r := report(); len(r.Gaps) != 0 {
		t.Fatalf("取り下げたあとの打ち直しで gaps が戻る: %+v", r.Gaps)
	}
	var out, errb bytes.Buffer
	if rc := Main([]string{"report", "T-0001", "--data", `{"gaps": [{"kind": "stale", "where": "AGENTS.md", "text": "x"}]}`}, strings.NewReader("## Report\n"), &out, &errb); rc != 1 || !strings.Contains(errb.String(), "gaps") {
		t.Fatalf("知らない kind を断らない: rc=%d err=%q", rc, errb.String())
	}
	// 前の report.json が壊れていて gaps を引き継げないときは、ほかのキーを渡しても黙って越えない
	// （越えると途中の報告に書いた申告が消える）。gaps も渡せば書ける。
	f.write("kanban/issues/T-0001/library/report.json", "{")
	all := `"pr": "https://github.com/example/app/pull/7", "estimate": {"size": "large", "reason": "x"}, "plan": [{"id": "p1", "text": "x", "done": false}],` +
		` "waived": [], "acceptance": [], "risk": {"one_way": false}, "next": [], "remember": [], "agents_md": []`
	out.Reset()
	errb.Reset()
	if rc := Main([]string{"report", "T-0001", "--data", "{" + all + "}"}, strings.NewReader("## Report\n"), &out, &errb); rc != 1 || !strings.Contains(errb.String(), "に gaps も渡す") {
		t.Fatalf("壊れた前の報告を gaps 無しで越えた: rc=%d err=%q", rc, errb.String())
	}
	if r := report("--data", "{"+all+`, "gaps": []}`); len(r.Gaps) != 0 || r.PR == "" {
		t.Fatalf("gaps も渡したのに書けない: %+v", r)
	}
}

// report の引き継ぎ: --data に無いキーは、どれも前の report.json から引き継ぐ。--pr だけか一部のキーだけの --data で
// 打ち直して、前に書いた next・remember・acceptance・waived が黙って消えた出来事を写す。渡したキーは丸ごと置き換え、
// 配列は空の配列で取り下げる（gaps と同じ形）。引き継いだキーは1行で出す。
func TestReportCarriesEveryKey(t *testing.T) {
	f := newFixture(t)
	f.task["repo"] = "github.com/example/app"
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	rp := filepath.Join(f.root, "kanban/issues/T-0001/library/report.json")
	report := func(args ...string) (*contract.Report, string) {
		t.Helper()
		var out, errb bytes.Buffer
		if rc := Main(append([]string{"report", "T-0001"}, args...), strings.NewReader("## Report\n"), &out, &errb); rc != 0 {
			t.Fatalf("report %v: rc=%d err=%q", args, rc, errb.String())
		}
		r, err := contract.ReadReport(rp)
		if err != nil {
			t.Fatal(err)
		}
		return r, out.String()
	}
	full := `{"waived": [{"severity": "minor", "file": "a.go", "line": 3, "reason": "起きる条件が無い"}],` +
		` "acceptance": [{"id": "1", "result": "pass", "evidence": "go test ./..."}],` +
		` "risk": {"one_way": true, "impact": ["列を消す"]},` +
		` "next": [{"to": "chief-of-staff", "text": "マージ後に片付ける"}],` +
		` "observation": {"hypothesis": "h", "result": "unknown", "evidence": []},` +
		` "remember": ["学び"], "agents_md": ["作法"]}`
	if r, _ := report("--data", full); len(r.Next) != 1 || len(r.Acceptance) != 1 {
		t.Fatalf("--data を書けない: %+v", r)
	}
	kept := func(what string, r *contract.Report) {
		t.Helper()
		if len(r.Waived) != 1 || len(r.Acceptance) != 1 || r.Risk == nil || r.Risk.OneWay == nil || !*r.Risk.OneWay || len(r.Next) != 1 ||
			r.Observation == nil || len(r.Remember) != 1 || len(r.AgentsMD) != 1 {
			t.Fatalf("%s で前のキーが消えた: %+v", what, r)
		}
	}
	// --pr だけで打ち直した出来事（--data を省く）
	r, out := report("--pr", "https://github.com/example/app/pull/7")
	kept("--pr だけの打ち直し", r)
	if r.PR != "https://github.com/example/app/pull/7" {
		t.Fatalf("--pr を書かない: %q", r.PR)
	}
	if !strings.Contains(out, "前の report.json から引き継いだキー: waived・acceptance・risk・next・observation・remember・agents_md") {
		t.Fatalf("引き継いだキーを出さない: %q", out)
	}
	// 一部のキーだけの --data で打ち直した出来事（plan だけを渡す）
	r, _ = report("--data", `{"plan": [{"id": "p1", "text": "x", "done": true}]}`)
	kept("plan だけの --data", r)
	if len(r.Plan) != 1 || r.PR == "" {
		t.Fatalf("plan を書かないか pr を引き継がない: %+v", r)
	}
	// 渡したキーは丸ごと置き換える
	if r, _ := report("--data", `{"next": [{"to": "issue", "text": "a"}, {"to": "person", "text": "b"}]}`); len(r.Next) != 2 || r.Next[0].To != "issue" || len(r.Remember) != 1 {
		t.Fatalf("--data の next で置き換わらないか、ほかが消えた: %+v", r)
	}
	// 空の配列で取り下げ、次の打ち直しでも空のまま
	r, _ = report("--data", `{"next": [], "acceptance": [], "waived": [], "remember": [], "agents_md": [], "plan": []}`)
	if len(r.Next)+len(r.Acceptance)+len(r.Waived)+len(r.Remember)+len(r.AgentsMD)+len(r.Plan) != 0 || r.Risk == nil {
		t.Fatalf("空の配列で取り下げられないか、渡していない risk が消えた: %+v", r)
	}
	r, out = report()
	if len(r.Next)+len(r.Acceptance)+len(r.Waived)+len(r.Remember)+len(r.AgentsMD)+len(r.Plan) != 0 {
		t.Fatalf("取り下げたあとの打ち直しでキーが戻る: %+v", r)
	}
	if !strings.Contains(out, "引き継いだキー: pr・risk・observation（") {
		t.Fatalf("取り下げたキーを引き継いだと出すか、引き継いだキーを出さない: %q", out)
	}
	// 前の report.json が壊れていれば、引き継げないキーを --data に全部渡すまで黙って越えない
	f.write("kanban/issues/T-0001/library/report.json", "{")
	var outb, errb bytes.Buffer
	if rc := Main([]string{"report", "T-0001", "--pr", "https://github.com/example/app/pull/7"}, strings.NewReader("## Report\n"), &outb, &errb); rc != 1 ||
		!strings.Contains(errb.String(), "next") || !strings.Contains(errb.String(), "acceptance") {
		t.Fatalf("壊れた前の報告を --pr だけで越えたか、渡すキーを名指さない: rc=%d err=%q", rc, errb.String())
	}
	all := `{"estimate": {"size": "large", "reason": "x"}, "plan": [], "waived": [], "acceptance": [], "risk": {"one_way": false},` +
		` "next": [], "remember": [], "agents_md": [], "gaps": []}`
	if r, out := report("--pr", "https://github.com/example/app/pull/7", "--data", all); r.PR == "" || !strings.Contains(out, "読めない") {
		t.Fatalf("全部を渡しても書けないか、引き継がなかったことを出さない: %+v %q", r, out)
	}
}

// interleave は2つの打ち込みを並べて走らせ、先に前の report.json を読んだ側を、もう一方が読むまで（lock で読めなければ時間切れまで）
// 書かずに待たせる。lock が無ければ、両方が同じ前の報告を読んでから書く
func interleave(t *testing.T, a, b func() (int, string)) {
	t.Helper()
	var mu sync.Mutex
	reads := 0
	second := make(chan struct{})
	old := afterReportRead
	afterReportRead = func() {
		mu.Lock()
		reads++
		n := reads
		mu.Unlock()
		switch n {
		case 1:
			select {
			case <-second:
			case <-time.After(500 * time.Millisecond):
			}
		case 2:
			close(second)
		}
	}
	t.Cleanup(func() { afterReportRead = old })
	var wg sync.WaitGroup
	for _, run := range []func() (int, string){a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rc, errs := run(); rc != 0 {
				t.Errorf("rc=%d err=%q", rc, errs)
			}
		}()
	}
	wg.Wait()
}

// report と review-request を同じ課題で並べて打っても、後に書いた側が読んだ古い報告で、先に書いた側のキーを上書きしない
// （読んでから書くまでを課題ごとの lock で1つずつにする）
func TestReportConcurrentKeepsBothWrites(t *testing.T) {
	run := func(args ...string) func() (int, string) {
		return func() (int, string) {
			var out, errb bytes.Buffer
			rc := Main(args, strings.NewReader("## Report\n反論: 自分で。疑い 0 件。\n"), &out, &errb)
			return rc, errb.String()
		}
	}
	for _, c := range []struct {
		name string
		a, b []string
		want func(r *contract.Report) bool
	}{
		{"next と remember を別々に渡す", []string{"report", "T-0001", "--data", `{"next": [{"to": "issue", "text": "新しい課題"}]}`},
			[]string{"report", "T-0001", "--data", `{"remember": ["新しい学び"]}`},
			func(r *contract.Report) bool {
				return len(r.Next) == 1 && r.Next[0].Text == "新しい課題" && len(r.Remember) == 1 && r.Remember[0] == "新しい学び"
			}},
		{"--pr だけと next を渡す", []string{"report", "T-0001", "--pr", "https://github.com/example/app/pull/7"},
			[]string{"report", "T-0001", "--data", `{"next": [{"to": "issue", "text": "新しい課題"}]}`},
			func(r *contract.Report) bool {
				return len(r.Next) == 1 && r.Next[0].Text == "新しい課題" && r.PR != ""
			}},
		{"review-request と next を渡す", []string{"review-request", "T-0001"},
			[]string{"report", "T-0001", "--data", `{"next": [{"to": "issue", "text": "新しい課題"}]}`},
			func(r *contract.Report) bool { return len(r.Next) == 1 && r.Next[0].Text == "新しい課題" }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.task["repo"] = "github.com/example/app"
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			f.write("kanban/log.jsonl", "")
			f.write("prhead", f.prHead+"\n")
			rp := filepath.Join(f.root, "kanban/issues/T-0001/library/report.json")
			var out, errb bytes.Buffer
			if rc := Main([]string{"report", "T-0001", "--pr", "https://github.com/example/app/pull/7", "--data",
				`{"next": [{"to": "person", "text": "前の次"}], "remember": ["前の学び"]}`}, strings.NewReader("## Report\n"), &out, &errb); rc != 0 {
				t.Fatalf("前の報告を書けない: rc=%d err=%q", rc, errb.String())
			}
			interleave(t, run(c.a...), run(c.b...))
			r, err := contract.ReadReport(rp)
			if err != nil {
				t.Fatal(err)
			}
			if !c.want(r) {
				t.Fatalf("先に書いた側のキーが、後に書いた側の古い報告で上書きされた: %+v", r)
			}
		})
	}
}

func (f *fixture) rebaseWorktree(conflict bool) string {
	f.t.Helper()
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
	put := func(name, body string) {
		if err := os.WriteFile(filepath.Join(f.wt, name), []byte(body), 0o644); err != nil {
			f.t.Fatal(err)
		}
		git("add", name)
	}
	git("branch", "-M", "main")
	put("a.txt", "a\n")
	put("c.txt", "c\n")
	git("commit", "-q", "-m", "base")
	git("checkout", "-q", "-b", "topic")
	put("a.txt", "a\nA\n")
	git("commit", "-q", "-m", "topic")
	x := git("rev-parse", "HEAD")
	git("checkout", "-q", "main")
	if conflict {
		put("a.txt", "a\nM\n")
	} else {
		put("c.txt", "c\nC\n")
	}
	git("commit", "-q", "-m", "main moves")
	git("update-ref", "refs/remotes/origin/main", "main")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	git("checkout", "-q", "topic")
	if conflict {
		git("reset", "-q", "--hard", "origin/main")
		put("a.txt", "a\nM\nA2\n")
		git("commit", "-q", "-m", "topic")
	} else {
		git("rebase", "-q", "origin/main")
	}
	y := git("rev-parse", "HEAD")
	f.head, f.prHead, f.findings = y, y, x
	f.report = `{"commit": "` + y + `", "pr": "https://github.com/example/app/pull/7"}`
	return x
}

func TestReadyCarriesReviewOverSamePatchRebase(t *testing.T) {
	for _, c := range []struct {
		name     string
		conflict bool
		want     string
	}{
		{"衝突の無い rebase", false, ""},
		{"衝突を解いて差分が変わった rebase", true, "stale"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.rebaseWorktree(c.conflict)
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
		})
	}
}

func TestReviewRequestAfterSamePatchRebase(t *testing.T) {
	for _, c := range []struct {
		name     string
		conflict bool
		want     string
	}{
		{"衝突の無い rebase", false, "そのレビューを引き継ぐので頼まない"},
		{"衝突を解いて差分が変わった rebase", true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			x := f.rebaseWorktree(c.conflict)
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task, f.reviewer}))
			f.write("kanban/log.jsonl", ledgertest.Log(t, js(map[string]any{"at": "2026-11-20T00:00:00Z", "by": f.by, "id": "T-0002", "change": map[string]any{"add": "review"}})))
			f.write("kanban/issues/T-0002/library/findings.json", `{"commit": "`+x+`", "findings": []}`)
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			f.write("prhead", f.prHead+"\n")
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader("## Report\n"), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			_, reported := os.Stat(filepath.Join(f.root, "reported-T-0001"))
			if c.want == "" {
				if rc != 0 || reported != nil || !strings.Contains(string(report), `"round": 2`) {
					t.Fatalf("rc=%d reported=%v err=%q report=%s", rc, reported == nil, errb.String(), report)
				}
				return
			}
			if rc != 1 || !strings.Contains(errb.String(), c.want) {
				t.Fatalf("want rc 1 with %q, got rc=%d err=%q", c.want, rc, errb.String())
			}
			if reported == nil || string(report) != f.report {
				t.Fatalf("断ったのに書いた: reported=%v report=%s", reported == nil, report)
			}
		})
	}
}

func TestReviewRequestKeepsPreviousReport(t *testing.T) {
	const body = "PR: https://github.com/example/app/pull/7\n## Report\n直した。\n反論: 自分で。疑い 0 件。\n## Next\n- マージ後に andon issue finish T-0001\n## Remember\n- 前の報告の学び\n"
	const oldHeader = "## レビュー依頼\n1 回目／上限 2。commit " + other + "。PR https://github.com/example/app/pull/7。Reviewer codex-review\n\n"
	for _, c := range []struct {
		name  string
		prev  string
		stdin string
		want  []string
		not   []string
		fail  string
	}{
		{"stdin が空なら前の報告を残す", body, "", []string{"## レビュー依頼\n1 回目", body}, nil, ""},
		{"前のレビュー依頼の段は重ねない", oldHeader + body, "", []string{body}, []string{other}, ""},
		{"stdin があれば置き換える", body, "## Report\n新しい報告\n反論: 自分で。疑い 0 件。\n", []string{"## Report\n新しい報告\n"}, []string{"## Next"}, ""},
		{"stdin も前の報告も空なら断る", "", " \n", nil, nil, "前の報告（report.md）も空"},
		{"stdin に見出し「## Report」の行が無ければ断る", body, "PR: https://github.com/example/app/pull/7\n", nil, nil, "見出し「## Report」の行が無い"},
		{"前の報告に見出し「## Report」の行が無ければ断る", "PR: https://github.com/example/app/pull/7\n", "", nil, nil, "見出し「## Report」の行が無い"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			f.write("kanban/log.jsonl", "")
			f.write("kanban/issues/T-0001/library/report.json", f.report)
			// 変種の記録: 1・2 は r2 が見た commit、3 は r1 が見た commit で、どちらも直す前の木で落ちた
			f.run(1, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.run(2, "fail", 1, other, "2026-11-06T01:00:00Z")
			f.run(3, "fail", 1, "0000000000000000000000000000000000000002", "2026-11-05T01:00:00Z")
			// 同じ command を、今の HEAD の木で通した記録（直しで落ちなくなったことを示す）
			for _, n := range []int{1, 2, 3} {
				f.runOf(10+n, n, "pass", 0, f.head, "2026-11-06T02:00:00Z", false)
			}
			f.write("prhead", f.prHead+"\n")
			if c.prev != "" {
				f.write("kanban/issues/T-0001/report.md", c.prev)
			}
			var out, errb bytes.Buffer
			rc := Main([]string{"review-request", "T-0001"}, strings.NewReader(c.stdin), &out, &errb)
			report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
			md, mdErr := os.ReadFile(filepath.Join(f.root, "reported-T-0001"))
			if c.fail != "" {
				if rc != 1 || !strings.Contains(errb.String(), c.fail) || mdErr == nil || string(report) != f.report {
					t.Fatalf("want rc 1 with %q, got rc=%d err=%q reported=%v report=%s", c.fail, rc, errb.String(), mdErr == nil, report)
				}
				return
			}
			if rc != 0 || !strings.Contains(string(report), `"round": 1`) {
				t.Fatalf("rc=%d err=%q report=%s", rc, errb.String(), report)
			}
			if !strings.HasPrefix(string(md), "## レビュー依頼\n1 回目／上限 ") || strings.Count(string(md), "## レビュー依頼") != 1 {
				t.Fatalf("レビュー依頼の段が先頭に1つでない: %s", md)
			}
			for _, w := range c.want {
				if !strings.Contains(string(md), w) {
					t.Fatalf("報告に %q が無い: %s", w, md)
				}
			}
			for _, w := range c.not {
				if strings.Contains(string(md), w) {
					t.Fatalf("報告に %q が残る: %s", w, md)
				}
			}
		})
	}
}

func TestCarriedReviewRequest(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	rr := &contract.ReviewRequest{Round: 1, Limit: 2, Commit: a, Reviewer: "codex-review"}
	for _, tc := range []struct {
		name string
		prev *contract.Report
		head string
		want bool
	}{
		{"HEAD が同じ", &contract.Report{Commit: a, ReviewRequest: rr}, a, true},
		{"HEAD が進んだ", &contract.Report{Commit: a, ReviewRequest: rr}, b, false},
		{"前の報告が依頼と違う commit", &contract.Report{Commit: b, ReviewRequest: rr}, b, false},
		{"依頼が無い", &contract.Report{Commit: a}, a, false},
		{"repo の無い課題", &contract.Report{ReviewRequest: rr}, "", false},
	} {
		if got := reviewRequestStillAtHead(tc.prev, tc.head); (got != nil) != tc.want {
			t.Errorf("%s: 引き継いだ %v、want %v", tc.name, got != nil, tc.want)
		}
	}
}

func TestWaitPRHead(t *testing.T) {
	upstream := func(f *fixture, pushed bool) {
		bare := filepath.Join(filepath.Dir(f.wt), "remote.git")
		git := func(dir string, args ...string) string {
			c := exec.Command("git", append([]string{"-C", dir}, args...)...)
			c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
				"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
			out, err := c.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
			return strings.TrimSpace(string(out))
		}
		git(filepath.Dir(f.wt), "init", "-q", "--bare", bare)
		git(f.wt, "remote", "add", "origin", bare)
		git(f.wt, "push", "-q", "-u", "origin", "HEAD:refs/heads/b")
		if !pushed {
			git(f.wt, "commit", "-q", "--allow-empty", "-m", "y")
			old := f.head
			f.head = git(f.wt, "rev-parse", "HEAD")
			f.report = strings.Replace(f.report, old, f.head, 1)
		}
	}
	cases := []struct {
		name    string
		mod     func(*fixture)
		request bool
		want    string
		calls   int
	}{
		{"ready は追いつくのを待って通る", func(f *fixture) { f.lagPRHead(2, other) }, false, "", 3},
		{"review-request は追いつくのを待って頼む", func(f *fixture) { f.lagPRHead(2, other) }, true, "", 3},
		{"upstream が HEAD と同じなら待つ", func(f *fixture) { upstream(f, true); f.lagPRHead(2, other) }, false, "", 3},
		{"上限まで読んでも違えば断る", func(f *fixture) { f.prHead = other }, false, "PR の head", prHeadTries},
		{"review-request も上限まで読んでも違えば断る", func(f *fixture) { f.prHead = other }, true, "PR の head", prHeadTries},
		{"push していなければ待たずに断る", func(f *fixture) { old := f.head; upstream(f, false); f.prHead = old }, false, "PR の head", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.task["review"] = "off"
			f.reviewer = nil
			c.mod(f)
			var rc int
			var errs string
			if c.request {
				f.task["review"] = "on"
				f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
				f.write("list.json", js([]any{f.task}))
				f.write("kanban/log.jsonl", "")
				f.write("kanban/issues/T-0001/library/report.json", f.report)
				f.write("prhead", f.prHead+"\n")
				var out, errb bytes.Buffer
				rc = Main([]string{"review-request", "T-0001"}, strings.NewReader(rebutted), &out, &errb)
				errs = errb.String()
				if c.want == "" {
					report, _ := os.ReadFile(filepath.Join(f.root, "kanban/issues/T-0001/library/report.json"))
					if !strings.Contains(string(report), `"round": 1`) {
						t.Fatalf("頼んでいない: %s", report)
					}
				}
			} else {
				rc, errs, _ = f.ready()
			}
			if c.want == "" && rc != 0 {
				t.Fatalf("rc=%d err=%q", rc, errs)
			}
			if c.want != "" && (rc != 1 || !strings.Contains(errs, c.want)) {
				t.Fatalf("want rc 1 with %q, got rc=%d err=%q", c.want, rc, errs)
			}
			if got := f.ghCalls(); got != c.calls {
				t.Fatalf("gh を %d 回呼んだ、want %d", got, c.calls)
			}
		})
	}
}

// ADR-0064 受け入れ条件 5（ADR-0064 決めたこと 12）: report と review-request は、kanban に書いたあと人が読む報告を tray に送る。名前は課題ごとに1つで、
// 出し直すと新しいバージョン。タイトルは課題番号とタイトル。届かなくても報告は成り立ち、理由は stderr に出す。files/ には写さない。
func TestReportSendsToTray(t *testing.T) {
	f := newFixture(t)
	f.task["title"] = "返事の下書きボタン"
	f.task["repo"] = "github.com/example/app"
	f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
	f.write("list.json", js([]any{f.task}))
	f.write("kanban/log.jsonl", "")
	f.write("kanban/issues/T-0001/library/report.json", f.report)
	f.write("prhead", f.prHead+"\n")
	loc, cf := traytest.New(t), traytest.New(t)
	traytest.Local(t, loc)
	traytest.Remote(t, cf, "proj", "tray_key000000000000")
	var stdout string
	run := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		rc := Main(args, strings.NewReader("## Report\n直した。\n反論: 自分で。疑い 0 件。\n"), &out, &errb)
		stdout = out.String()
		return rc, errb.String()
	}
	// 届いた報告の URL を stdout に1行で出す。Cloudflare に届けばその URL
	sent := func(u string) string { return "tray に送った: " + u + "/r/proj%2FT-0001\n" }
	if rc, e := run("report", "T-0001"); rc != 0 || e != "" {
		t.Fatalf("report: rc=%d err=%q", rc, e)
	}
	if !strings.HasSuffix(stdout, sent(cf.Origin)) || strings.Contains(stdout, loc.Origin) {
		t.Errorf("report の stdout に Cloudflare の tray の URL が無い: %q", stdout)
	}
	if rc, e := run("review-request", "T-0001"); rc != 0 || e != "" {
		t.Fatalf("review-request: rc=%d err=%q", rc, e)
	}
	if !strings.HasSuffix(stdout, sent(cf.Origin)) {
		t.Errorf("review-request の stdout に tray の URL が無い: %q", stdout)
	}
	got := loc.Received()
	if len(got) != 2 {
		t.Fatalf("ローカルの tray に %d 件（2 件のはず）", len(got))
	}
	for _, g := range got {
		if g.Project != "proj" || g.Name != "T-0001" || g.Title != "T-0001 返事の下書きボタン" || g.Kind != "report" || g.Type != "text/markdown; charset=utf-8" {
			t.Errorf("送った物: %+v", g)
		}
	}
	if string(got[0].Body) != "## Report\n直した。\n反論: 自分で。疑い 0 件。\n" || !strings.HasPrefix(string(got[1].Body), "## レビュー依頼") {
		t.Errorf("本文: %q / %q", got[0].Body, got[1].Body)
	}
	if md, _ := os.ReadFile(filepath.Join(f.root, "reported-T-0001")); string(md) != string(got[1].Body) {
		t.Errorf("kanban に書いた報告と tray に送った本文が違う: %q", md)
	}
	if len(cf.Received()) != 2 || !strings.Contains(cf.Last(t).Auth, "tray_key") {
		t.Errorf("Cloudflare の tray: %+v", cf.Received())
	}
	// Cloudflare に届かなければ、ローカルの tray の URL を出す
	cf.Fail(503)
	if rc, e := run("report", "T-0001"); rc != 0 || !strings.Contains(e, "Cloudflare の tray に送れない") {
		t.Fatalf("Cloudflare に届かないとき: rc=%d err=%q", rc, e)
	}
	if !strings.HasSuffix(stdout, sent(loc.Origin)) {
		t.Errorf("Cloudflare に届かないときの stdout にローカルの tray の URL が無い: %q", stdout)
	}
	// 届かなくても報告は成り立つ（終了コード 0、理由は stderr、files/ に写さない）。URL の行は出さない
	traytest.Local(t, nil)
	rc, e := run("report", "T-0001")
	if rc != 0 || !strings.Contains(e, "ローカルの tray に送れない") || !strings.Contains(e, "Cloudflare の tray に送れない") {
		t.Fatalf("届かないとき: rc=%d err=%q", rc, e)
	}
	if strings.Contains(stdout, "tray に送った") {
		t.Errorf("届かないのに URL の行を出した: %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("ANDON_WORKSPACE"), "files")); err == nil {
		t.Error("files/ に写した")
	}
}

// andon issue show: reviewer の無い課題の settings.reviewer は規則の値で、並びを読めない（project.json が HEAD に無い）ときは
// 既定の codex-review を出す。show の出力を stderr ごと JSON として読む呼び手（tests/commands.sh）があるので、理由は出さない。
func TestShowRuleReviewer(t *testing.T) {
	f := newFixture(t)
	show := func() (int, string, string) {
		f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
		f.write("list.json", js([]any{f.task}))
		f.write("kanban/log.jsonl", "")
		var out, errb bytes.Buffer
		rc := Main([]string{"show", "T-0001"}, strings.NewReader(""), &out, &errb)
		return rc, out.String(), errb.String()
	}
	delete(f.task, "reviewer")
	rc, out, errs := show()
	var got struct{ Settings struct{ Reviewer string } }
	if rc != 0 || json.Unmarshal([]byte(out), &got) != nil || got.Settings.Reviewer != "codex-review" || errs != "" {
		t.Fatalf("reviewer の無い課題: rc=%d out=%q err=%q", rc, out, errs)
	}
	f.task["reviewer"] = "codex-review"
	if rc, _, errs := show(); rc != 0 || errs != "" {
		t.Fatalf("reviewer のある課題: rc=%d err=%q", rc, errs)
	}
}

// review が off で PR をまだ出していない課題の報告は、手元の差分（commit 済みの HEAD まで）で gate がレビューを求めるかの
// 見込みを1行出す。根拠の出来事は、review が off の課題で差分がレベル B・C になり、担当が PR を出してから review-request に
// 断られて初めてレビューが要ると知ったこと（PR の前に知る出力が無かった）。反論の段が要るかは TestReportTellsRebuttal が見る。
func TestReportTellsLocalReviewNeed(t *testing.T) {
	const need, noNeed = "gate はレビューを求める見込み（PR を出したら", "gate はレビューを求めない見込み"
	cases := []struct {
		name      string
		review    string
		file      string // HEAD に commit するファイル（空なら commit しない）
		dirty     string // commit せずに置くファイル
		pr        bool
		stacked   bool // 積んだ課題（stacked_base を分かれ目にする）
		noOrigin  bool
		onDefault bool // 自分の commit が既定の branch に入っている
		deliv     string
		data      string // --data（報告で上げる分）
		want      string
		wantErr   string
	}{
		{name: "off でレベル B の Go", review: "off", file: "internal/x.go", want: need},
		{name: "off でレベル C の skill", review: "off", file: "package/skills/worker/SKILL.md", want: need},
		{name: "off でレベル A の docs", review: "off", file: "docs/a.md", want: noNeed},
		{name: "off で docs でも risk.one_way なら上げる", review: "off", file: "docs/a.md", data: `{"risk": {"one_way": true, "impact": ["本番のデータ"]}}`, want: need},
		{name: "off で docs でも受け入れ条件の manual なら上げる", review: "off", file: "docs/a.md", data: `{"acceptance": [{"id": "1", "result": "manual", "evidence": "オーナーが画面で見る"}]}`, want: need},
		{name: "off で commit していない Go は数えない", review: "off", file: "docs/a.md", dirty: "internal/y.go", want: noNeed},
		{name: "積んだ課題は分かれ目から数える", review: "off", file: "docs/a.md", stacked: true, want: noNeed},
		{name: "off でも PR を出したあとは出さない", review: "off", file: "internal/x.go", pr: true},
		{name: "on は出さない", review: "on", file: "internal/x.go"},
		{name: "候補の一覧の課題は出さない", review: "off", file: "internal/x.go", deliv: "candidates"},
		{name: "自分の commit が無い課題は出さない", review: "off", file: "internal/x.go", onDefault: true},
		{name: "origin/HEAD が無ければ理由を出して報告は書く", review: "off", file: "internal/x.go", noOrigin: true, wantErr: "手元の差分のレベルを見込めない"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			git := func(args ...string) string {
				cmd := exec.Command("git", append([]string{"-C", f.wt}, args...)...)
				cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
					"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
				out, err := cmd.Output()
				if err != nil {
					t.Fatalf("git %v: %v", args, err)
				}
				return strings.TrimSpace(string(out))
			}
			put := func(rel string) {
				p := filepath.Join(f.wt, rel)
				os.MkdirAll(filepath.Dir(p), 0o755)
				if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// main の先（origin/HEAD）に Go を置き、分かれ目より前の変更は数えないことも見る
			put("internal/base.go")
			git("add", "-A")
			git("commit", "-q", "-m", "base")
			if !c.noOrigin {
				git("update-ref", "refs/remotes/origin/main", "HEAD")
				git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
			}
			if c.stacked {
				// 前の課題の Go の commit の上に積む。分かれ目（stacked_base）より前の Go は数えない
				put("internal/prev.go")
				git("add", "-A")
				git("commit", "-q", "-m", "prev")
				f.task["stacked_on"] = "T-0009"
				f.task["stacked_base"] = git("rev-parse", "HEAD")
			}
			put(c.file)
			git("add", "-A")
			git("commit", "-q", "-m", "mine")
			if c.onDefault {
				git("update-ref", "refs/remotes/origin/main", "HEAD")
			}
			if c.dirty != "" {
				put(c.dirty)
			}
			f.task["repo"] = "github.com/example/app"
			f.task["review"] = c.review
			if c.deliv != "" {
				f.task["deliverable"] = c.deliv
			}
			f.write("show-T-0001.json", js(map[string]any{"issue": f.task}))
			f.write("list.json", js([]any{f.task}))
			log := ""
			if c.stacked {
				log = ledgertest.Log(t, js(map[string]any{"at": "2026-11-20T00:00:00Z", "by": f.by, "id": "T-0001", "change": map[string]any{"stacked_on": "T-0009", "stacked_base": f.task["stacked_base"]}}))
			}
			f.write("kanban/log.jsonl", log)
			args := []string{"report", "T-0001"}
			if c.data != "" {
				args = append(args, "--data", c.data)
			}
			if c.pr {
				args = append(args, "--pr", "https://github.com/example/app/pull/7")
			}
			var out, errb bytes.Buffer
			rc := Main(args, strings.NewReader("## Report\n"), &out, &errb)
			if rc != 0 {
				t.Fatalf("報告を書けない: rc=%d err=%q", rc, errb.String())
			}
			if _, err := os.Stat(filepath.Join(f.root, "reported-T-0001")); err != nil {
				t.Fatalf("報告を kanban に書いていない: %v", err)
			}
			got := out.String() + errb.String()
			for _, w := range []string{need, noNeed} {
				if w != c.want && strings.Contains(got, w) {
					t.Fatalf("出すべきでない見込み %q を出した: %q", w, got)
				}
			}
			switch {
			case c.want != "":
				if !strings.Contains(out.String(), c.want) {
					t.Fatalf("見込み %q が出ない: out=%q err=%q", c.want, out.String(), errb.String())
				}
				if c.want == need && !strings.Contains(out.String(), "レベル ") {
					t.Fatalf("見込みの行にレベルが無い: %q", out.String())
				}
			case c.wantErr != "":
				if !strings.Contains(errb.String(), c.wantErr) {
					t.Fatalf("理由 %q が出ない: err=%q", c.wantErr, errb.String())
				}
			default:
				if strings.Contains(got, "手元の差分") {
					t.Fatalf("見込みを出した: %q", got)
				}
			}
		})
	}
}
