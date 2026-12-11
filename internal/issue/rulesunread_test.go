package issue

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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

// poll は guardLost を 1 巡打ち、回し直すかと出力を返す。
func (f *unreadFixture) poll(w *contract.Merging) (bool, contract.Merge) {
	f.t.Helper()
	var res contract.Merge
	got := f.cx.guardLost(w, &contract.Report{PR: "https://github.com/example/app/pull/7"}, &res, true)
	return got, res
}

func unreadNotices(t *testing.T, res contract.Merge) []contract.GateDetail {
	t.Helper()
	var out []contract.GateDetail
	for _, n := range res.Notify {
		d, ok := n.Detail.(contract.GateDetail)
		if n.Kind != "gate" || !ok {
			t.Fatalf("知らない通知を積んだ: %+v", n)
		}
		out = append(out, d)
	}
	return out
}

// TestGuardLostUnreadNotifiesOnce は、回し直しの守りが既定の branch か ruleset を続けて読めない巡を数え、rulesUnreadTries 回目に
// 1 回だけ通知 gate（ruleset_unread）を積むことを見る（approve でも needs_human でも）。読めない形を巡ごとに替えても数え続け、
// 上限を過ぎた巡では積まず、gh の上限の巡は数えも戻しもせず、読めた巡で 0 に戻って数え直す。
func TestGuardLostUnreadNotifiesOnce(t *testing.T) {
	unread := []struct{ branch, rules string }{
		{"fail:HTTP 404: Not Found", unreadWorks},
		{"", unreadWorks},
		{"main", "fail:HTTP 403: Resource not accessible by integration"},
		{"main", `{"message":"Not Found"}`},
		{"main", "fail:HTTP 502: Bad Gateway"},
	}
	for _, decision := range []string{"approve", "needs_human"} {
		t.Run(decision, func(t *testing.T) {
			f := newUnreadFixture(t, decision)
			w := contract.Merging{Row: 3, Decision: decision, Sha: f.sha, RulesUnread: 0}
			record := filepath.Join(f.cx.l.Library("T-0001"), "gate", f.sha+".json")
			for i := 1; i <= rulesUnreadTries+2; i++ {
				u := unread[i%len(unread)]
				f.answer(u.branch, u.rules)
				lost, res := f.poll(&w)
				if lost {
					t.Fatalf("%d 巡目: 読めない巡で回し直した: %+v", i, res)
				}
				if w.RulesUnread != i {
					t.Fatalf("%d 巡目: RulesUnread = %d, want %d", i, w.RulesUnread, i)
				}
				ds := unreadNotices(t, res)
				if i != rulesUnreadTries {
					if len(ds) != 0 {
						t.Fatalf("%d 巡目（上限 %d でない）で知らせた: %+v", i, rulesUnreadTries, ds)
					}
					continue
				}
				if len(ds) != 1 {
					t.Fatalf("%d 巡目（上限）で 1 回知らせていない: %+v", i, res.Notify)
				}
				d := ds[0]
				if !d.RulesetUnread || d.Decision != decision || d.Record != record || len(d.Reasons) != 2 ||
					!strings.HasPrefix(d.Reasons[0], RulesUnreadReason("")) || d.Reasons[1] != "レベル C" {
					t.Fatalf("知らせの形が違う: %+v", d)
				}
				if len(strings.TrimPrefix(d.Reasons[0], RulesUnreadReason(""))) == 0 {
					t.Fatalf("知らせの理由に読めない理由が無い: %q", d.Reasons[0])
				}
			}
			// gh の上限の巡は数えも戻しもしない
			before := w.RulesUnread
			f.answer("fail:API rate limit exceeded", unreadWorks)
			if lost, res := f.poll(&w); lost || w.RulesUnread != before || len(res.Notify) != 0 || res.State != "rate-limited" {
				t.Fatalf("gh の上限の巡: lost=%v RulesUnread=%d（want %d）res=%+v", lost, w.RulesUnread, before, res)
			}
			// 読めて働く巡で 0 に戻り、次に読めない巡から数え直す（もう一度上限に届けば、また 1 回知らせる）
			f.answer("main", unreadWorks)
			if lost, res := f.poll(&w); lost || w.RulesUnread != 0 || len(res.Notify) != 0 {
				t.Fatalf("読めた巡で数え直していない: lost=%v RulesUnread=%d res=%+v", lost, w.RulesUnread, res)
			}
			notified := 0
			for i := 1; i <= rulesUnreadTries; i++ {
				f.answer("main", "fail:HTTP 403: Resource not accessible by integration")
				_, res := f.poll(&w)
				notified += len(unreadNotices(t, res))
			}
			if w.RulesUnread != rulesUnreadTries || notified != 1 {
				t.Fatalf("数え直した続きで知らせが 1 回でない: RulesUnread=%d notified=%d", w.RulesUnread, notified)
			}
		})
	}
}

// TestGuardLostUnreadCountsOnlyGuarded は、回し直しの守りが ruleset を聞かない巡（due でない・記録に reserve_update が無い）では
// 読めない巡を数えないことを見る（守りが止まっていない判定で知らせない）。
func TestGuardLostUnreadCountsOnlyGuarded(t *testing.T) {
	f := newUnreadFixture(t, "approve")
	f.answer("main", "fail:HTTP 403: Resource not accessible by integration")
	w := contract.Merging{Row: 3, Decision: "approve", Sha: f.sha, RulesUnread: rulesUnreadTries - 1}
	var res contract.Merge
	if f.cx.guardLost(&w, &contract.Report{PR: "https://github.com/example/app/pull/7"}, &res, false) || w.RulesUnread != rulesUnreadTries-1 || len(res.Notify) != 0 {
		t.Fatalf("due でない巡で数えた: %+v %+v", w, res)
	}
	rec := filepath.Join(f.cx.l.Library("T-0001"), "gate", f.sha+".json")
	if err := os.WriteFile(rec, []byte(`{"head":"`+f.sha+`","decision":"approve","reasons":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if lost, res := f.poll(&w); lost || w.RulesUnread != rulesUnreadTries-1 || len(res.Notify) != 0 {
		t.Fatalf("reserve_update の無い判定で数えた: %+v %+v", w, res)
	}
}
