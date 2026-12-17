package issue

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// unreadFixture は guardLost を、既定の branch と ruleset の答えを巡ごとに替えて打つための置き場（偽の gh と偽の kanban）。
type unreadFixture struct {
	t   *testing.T
	dir string
	cx  *ctx
	sha string
}

func newUnreadFixture(t *testing.T, decision string) *unreadFixture {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh が無い")
	}
	pkg, err := filepath.Abs(filepath.Join("..", "..", "package"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("ANDON_WORKSPACE", dir)
	t.Setenv("ANDON_HOME", pkg)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("FAKE", dir)
	sha := strings.Repeat("a", 40)
	gh := `#!/bin/sh
echo "gh $*" >> "$FAKE/calls"
answer() { v=$(cat "$FAKE/$1"); case "$v" in fail:*) echo "${v#fail:}" >&2; exit 1 ;; esac; printf '%s\n' "$v"; }
` + prViewFn + `case "$*" in
  "api repos/example/app --jq .default_branch") answer branch ;;
  "api repos/example/app/rules/branches/main?per_page=100") answer rules ;;
  "pr view "*) pr_view '7 example/app' poll '{"state":"OPEN","headRefOid":"` + sha + `"}' "$@" ;;
  *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
`
	kanban := `#!/bin/sh
echo "kanban $*" >> "$FAKE/calls"
case "$1" in
  questions) echo '[]' ;;
esac
`
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"gh": gh, "kanban": kanban} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	l := &ledger.Ledger{Root: dir, Slug: "demo", Dir: filepath.Join(dir, "kanban")}
	rec := filepath.Join(l.Library("T-0001"), "gate", sha+".json")
	if err := os.MkdirAll(filepath.Dir(rec), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"head":"` + sha + `","decision":"` + decision + `","reasons":["レベル C"],"reserve_update":true,"base_ahead":0}`
	if err := os.WriteFile(rec, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &unreadFixture{t: t, dir: dir, sha: sha,
		cx: &ctx{l: l, id: "T-0001", issue: ledger.Issue{"id": "T-0001", "repo": "github.com/example/app"}}}
	f.answer("main", unreadWorks)
	return f
}

const unreadWorks = `[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"tests"},{"context":"andon/gate"}]}}]`

// answer は、次の巡で偽の gh が返す既定の branch と ruleset を置く（fail:<文> は終了コード 1 でその文を出す）。
func (f *unreadFixture) answer(branch, rules string) {
	f.t.Helper()
	for name, v := range map[string]string{"branch": branch, "rules": rules} {
		if err := os.WriteFile(filepath.Join(f.dir, name), []byte(v), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
}

// poll は guardLost を now の巡として 1 回打ち、回し直すかと出力を返す。
func (f *unreadFixture) poll(w *contract.Merging, now time.Time) (bool, contract.Merge) {
	f.t.Helper()
	var res contract.Merge
	got := f.cx.guardLost(w, &contract.Report{PR: "https://github.com/example/app/pull/7"}, &res, true, now)
	if len(res.Notify) != 0 {
		f.t.Fatalf("merge が通知を積んだ（知らせるのは記録を読む dispatcher）: %+v", res.Notify)
	}
	return got, res
}

var unreadStart = time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)

func minute(i int) time.Time { return unreadStart.Add(time.Duration(i) * time.Minute) }

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// TestGuardLostUnreadCounts は、回し直しの守りが既定の branch か ruleset を続けて読めない巡を merge の記録に数え（続きの最初の巡の
// 時刻と最後の巡の理由も）、通知は積まないことを見る（守るのは approve だけ。ADR-0086 決めたこと 3）。読めない形を巡ごとに替えても数え続け、
// gh の上限の巡は数えも消しもせず、読めた巡で 3 つとも消え、次に読めない巡から新しい続きとして数え直す。
func TestGuardLostUnreadCounts(t *testing.T) {
	unread := []struct{ branch, rules, why string }{ // why は最後の巡の理由の頭
		{"fail:HTTP 404: Not Found", unreadWorks, "既定の branch が読めない: "},
		{"", unreadWorks, "既定の branch が読めない"},
		{"main", "fail:HTTP 403: Resource not accessible by integration", "ruleset が読めない: "},
		{"main", `{"message":"Not Found"}`, "ruleset の規則が読めない（配列でない）"},
		{"main", "fail:HTTP 502: Bad Gateway", "ruleset が読めない: "},
	}
	for _, decision := range []string{"approve"} {
		t.Run(decision, func(t *testing.T) {
			f := newUnreadFixture(t, decision)
			w := contract.Merging{Row: 3, Decision: decision, Sha: f.sha}
			if decision == "approve" {
				w.Approved = "2026-12-17T00:00:00Z"
			}
			for i := 1; i <= 12; i++ {
				u := unread[i%len(unread)]
				f.answer(u.branch, u.rules)
				if lost, res := f.poll(&w, minute(i)); lost {
					t.Fatalf("%d 巡目: 読めない巡で回し直した: %+v", i, res)
				}
				if w.RulesUnread != i || w.RulesUnreadSince != stamp(minute(1)) || !strings.HasPrefix(w.RulesUnreadWhy, u.why) {
					t.Fatalf("%d 巡目: 記録 = %d・%q・%q, want %d・%q・%q", i, w.RulesUnread, w.RulesUnreadSince, w.RulesUnreadWhy, i, stamp(minute(1)), u.why)
				}
			}
			// gh の上限の巡は数えも消しもしない
			before := w
			f.answer("fail:API rate limit exceeded", unreadWorks)
			if lost, res := f.poll(&w, minute(13)); lost || w != before || res.State != "rate-limited" {
				t.Fatalf("gh の上限の巡: lost=%v w=%+v（want %+v）res=%+v", lost, w, before, res)
			}
			// 読めて働く巡で 3 つとも消え、次に読めない巡から新しい続きとして数え直す
			f.answer("main", unreadWorks)
			if lost, _ := f.poll(&w, minute(14)); lost || w.RulesUnread != 0 || w.RulesUnreadSince != "" || w.RulesUnreadWhy != "" {
				t.Fatalf("読めた巡で消さない: lost=%v %+v", lost, w)
			}
			f.answer("main", "fail:HTTP 403: Resource not accessible by integration")
			f.poll(&w, minute(15))
			if w.RulesUnread != 1 || w.RulesUnreadSince != stamp(minute(15)) {
				t.Fatalf("新しい続きとして数え直さない: %+v", w)
			}
		})
	}
}

// TestGuardLostSkipsNeedsHuman は、仕組みが働く repo として決めた、オーナーのマージを待つ判定（needs_human と merge: person の
// approve）を回し直さないことを見る（ADR-0086 決めたこと 3。gate は古い base を差し戻しの理由にしないので、回し直しても同じ判定を
// 出し直すだけになる）。ruleset を戻した巡でも、
// 読めない巡でも、GitHub に聞かず、数えず、gate の問いを閉じない。
func TestGuardLostSkipsNeedsHuman(t *testing.T) {
	for name, rules := range map[string]string{"ruleset を戻した": `[]`, "ruleset が読めない": "fail:HTTP 403: Resource not accessible by integration"} {
		t.Run(name, func(t *testing.T) {
			f := newUnreadFixture(t, "needs_human")
			f.answer("main", rules)
			// オーナーのマージを待つ判定: needs_human と、merge: person の approve（merge の記録に approved が無い）
			for _, w := range []contract.Merging{{Row: 3, Decision: "needs_human", Sha: f.sha}, {Row: 3, Decision: "approve", Sha: f.sha}} {
				if lost, res := f.poll(&w, minute(1)); lost || w.RulesUnread != 0 || len(res.Log) != 0 {
					t.Fatalf("%s を回し直しの守りに数えた: lost=%v %+v %v", w.Decision, lost, w, res.Log)
				}
				if b, _ := os.ReadFile(filepath.Join(f.dir, "calls")); len(b) != 0 {
					t.Fatalf("%s で GitHub か kanban に聞いた: %s", w.Decision, b)
				}
			}
		})
	}
	// 自己確認: 同じ置き場で dispatcher が自分でマージする approve（approved あり）なら、戻した ruleset で回し直す
	f := newUnreadFixture(t, "approve")
	f.answer("main", `[]`)
	if lost, res := f.poll(&contract.Merging{Row: 3, Decision: "approve", Approved: "2026-12-17T00:00:00Z", Sha: f.sha}, minute(1)); !lost {
		t.Fatalf("approve を回し直さない（見たいものを見ていない）: %v", res.Log)
	}
}

// TestGuardLostUnreadSinceRepaired は、前の記録が数だけを持ち続きの最初の時刻を持たない（壊れた・手で直した）とき、今の巡から
// 新しい続きとして数え直すことを見る（時刻の無い続きは dispatcher が知らせないので、数だけが進んで知らせが出ないままにしない）。
func TestGuardLostUnreadSinceRepaired(t *testing.T) {
	f := newUnreadFixture(t, "approve")
	f.answer("main", "fail:HTTP 403: Resource not accessible by integration")
	w := contract.Merging{Row: 3, Decision: "approve", Approved: "2026-12-17T00:00:00Z", Sha: f.sha, RulesUnread: 9}
	f.poll(&w, minute(1))
	if w.RulesUnread != 1 || w.RulesUnreadSince != stamp(minute(1)) {
		t.Fatalf("時刻の無い続きを数え直さない: %+v", w)
	}
}

// TestGuardLostUnreadSkipsRateLimitedPass は、同じ巡で headMoved が gh の上限に当たった（res.State が rate-limited）とき、
// guardLost が GitHub に聞かず、読めない巡にも数えないことを見る。
func TestGuardLostUnreadSkipsRateLimitedPass(t *testing.T) {
	f := newUnreadFixture(t, "approve")
	f.answer("main", "fail:HTTP 403: Resource not accessible by integration")
	w := contract.Merging{Row: 3, Decision: "approve", Approved: "2026-12-17T00:00:00Z", Sha: f.sha, RulesUnread: 9, RulesUnreadSince: stamp(minute(0)), RulesUnreadWhy: "x"}
	before := w
	res := contract.Merge{State: "rate-limited"}
	if f.cx.guardLost(&w, &contract.Report{PR: "https://github.com/example/app/pull/7"}, &res, true, minute(9)) || w != before || len(res.Notify) != 0 {
		t.Fatalf("上限の巡で数えた・積んだ: %+v %+v", w, res)
	}
	if b, _ := os.ReadFile(filepath.Join(f.dir, "calls")); strings.Contains(string(b), "gh api") {
		t.Fatalf("上限の巡で GitHub に聞いた: %s", b)
	}
	if f.poll(&w, minute(10)); w.RulesUnread != 10 || w.RulesUnreadSince != stamp(minute(0)) {
		t.Fatalf("上限のあとの巡で続きから数えない: %+v", w)
	}
}

// TestGuardLostUnreadCountsTable は、条件表が読めない巡も、仕組みが働く repo かを確かめられない巡として数えることを見る
// （読めない間は回し直しの守りが止まっている）。GitHub には聞かない。
func TestGuardLostUnreadCountsTable(t *testing.T) {
	for name, body := range map[string]string{"gate.json が無い": "", "gate.json が JSON でない": "{"} {
		t.Run(name, func(t *testing.T) {
			f := newUnreadFixture(t, "approve")
			pkg := t.TempDir()
			if body != "" {
				if err := os.WriteFile(filepath.Join(pkg, "gate.json"), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("ANDON_HOME", pkg)
			w := contract.Merging{Row: 3, Decision: "approve", Approved: "2026-12-17T00:00:00Z", Sha: f.sha}
			for i := 1; i <= 3; i++ {
				if lost, _ := f.poll(&w, minute(i)); lost || w.RulesUnread != i || !strings.HasPrefix(w.RulesUnreadWhy, "条件表が読めない: ") {
					t.Fatalf("%d 巡目: lost=%v %+v", i, lost, w)
				}
			}
			if b, _ := os.ReadFile(filepath.Join(f.dir, "calls")); strings.Contains(string(b), "gh api") {
				t.Fatalf("条件表が読めないのに GitHub に聞いた: %s", b)
			}
		})
	}
}

// TestGuardLostUnreadGateRecord は、判定の gate の記録が無い・壊れている・別の head のときは、守る判定か分からないので
// 読めない巡に数えず、GitHub にも聞かないことを見る（守りの外の判定で知らせない）。
func TestGuardLostUnreadGateRecord(t *testing.T) {
	for name, body := range map[string]string{"無い": "", "壊れている": "{", "別の head": `{"head":"` + strings.Repeat("b", 40) + `","reserve_update":true}`} {
		t.Run(name, func(t *testing.T) {
			f := newUnreadFixture(t, "approve")
			f.answer("main", "fail:HTTP 403: Resource not accessible by integration")
			rec := filepath.Join(f.cx.l.Library("T-0001"), "gate", f.sha+".json")
			if body == "" {
				if err := os.Remove(rec); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(rec, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			w := contract.Merging{Row: 3, Decision: "approve", Approved: "2026-12-17T00:00:00Z", Sha: f.sha, RulesUnread: 9}
			if lost, _ := f.poll(&w, minute(1)); lost || w.RulesUnread != 9 {
				t.Fatalf("守る判定か分からないのに数えた: %+v", w)
			}
			if b, _ := os.ReadFile(filepath.Join(f.dir, "calls")); strings.Contains(string(b), "gh api") {
				t.Fatalf("守る判定か分からないのに GitHub に聞いた: %s", b)
			}
		})
	}
}

// TestGuardLostUnreadNotDue は、PR の head を聞く巡でない（due でない）巡は数えないことを見る。
func TestGuardLostUnreadNotDue(t *testing.T) {
	f := newUnreadFixture(t, "approve")
	f.answer("main", "fail:HTTP 403: Resource not accessible by integration")
	w := contract.Merging{Row: 3, Decision: "approve", Approved: "2026-12-17T00:00:00Z", Sha: f.sha, RulesUnread: 9}
	var res contract.Merge
	if f.cx.guardLost(&w, &contract.Report{PR: "https://github.com/example/app/pull/7"}, &res, false, minute(1)) || w.RulesUnread != 9 {
		t.Fatalf("due でない巡で数えた: %+v", w)
	}
}

// TestRulesUnreadSurvivesRecord は、数えた続きが merge の記録（<slug>.merge.json。巡ごとに別のプロセスが読み直し、dispatcher も
// 読む）に書かれ、読み直しても残ることを見る。残らなければ毎巡 1 から数え、知らせは一度も出ない。
func TestRulesUnreadSurvivesRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.merge.json")
	in := map[string]contract.Merging{"T-0001": {Row: 3, Decision: "approve", Approved: "2026-12-17T00:00:00Z", Sha: strings.Repeat("a", 40), RulesUnread: 7,
		RulesUnreadSince: stamp(minute(0)), RulesUnreadWhy: "ruleset が読めない: HTTP 403"}}
	if err := contract.WriteState(path, in); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]contract.Merging{}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out["T-0001"] != in["T-0001"] {
		t.Fatalf("読み直した記録が違う: %+v, want %+v（%s）", out["T-0001"], in["T-0001"], b)
	}
	for _, k := range []string{`"rules_unread"`, `"rules_unread_since"`, `"rules_unread_why"`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("記録に %s が無い: %s", k, b)
		}
	}
}
