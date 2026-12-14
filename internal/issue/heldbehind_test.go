package issue

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/dispatcher"
	"andon/internal/gate"
	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

// heldBehindFixture は、本物の kanban の CLI で、前の課題 T-0001 の上に積んだ課題 T-0002（Chief of Staff の t5 が stacked_on と
// stacked_base を書いた）を review に入れる。条件表（gate.json）を置かないので、gate は終了コード 3 で判定できず、merge は積んだ課題として
// 記録の無い behind を決める。gh は答えない（PR の head は読めない巡として進む）。
type heldBehindFixture struct {
	t       *testing.T
	l       *ledger.Ledger
	planted string // gateRecord で置いた記録の中身（gate は書かないので、場面の終わりまで変わらない）
}

func newHeldBehindFixture(t *testing.T) *heldBehindFixture {
	t.Helper()
	const repo = "github.com/example/sample-site"
	bin := ledgertest.Kanban(t)
	fake := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(fake, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"gh": "#!/bin/sh\necho 'gh: offline' >&2\nexit 9\n",
		"hc": "#!/bin/sh\ncase $1 in ls) echo '{\"terminals\":[]}' ;; *) exit 9 ;; esac\n",
	} {
		if err := os.WriteFile(filepath.Join(fake, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", filepath.Join(t.TempDir(), "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	t.Setenv("ANDON_WORKSPACE", t.TempDir())
	t.Setenv("ANDON_HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("HC_TERMINAL_ID", "t5")
	root := filepath.Join(t.TempDir(), "sample-site")
	t.Setenv("KANBAN_ROOT", root)
	f := &heldBehindFixture{t: t, l: ledger.At(root)}
	f.at("09:00:00")
	f.run("init", "--root", root, "--prefix", "T", "--repo", repo)
	f.run("config", "set", "chief_of_staff=t5")
	f.run("add", "前の課題", "--repo", repo)
	f.run("add", "積んだ課題", "--repo", repo)
	f.run("set", "T-0002", "stacked_on=T-0001", "stacked_base="+strings.Repeat("b", 40), "worktree=", "branch=")
	rep, _ := json.Marshal(map[string]any{"commit": strings.Repeat("c", 40), "pr": "https://github.com/example/sample-site/pull/7"})
	if err := os.MkdirAll(f.l.Library("T-0002"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.l.Library("T-0002"), "report.json"), rep, 0o644); err != nil {
		t.Fatal(err)
	}
	f.run("start", "T-0002")
	f.run("review", "T-0002")
	return f
}

// at は、次に kanban の CLI が書く行の時刻（2026-11-20 の hh:mm:ss）。
func (f *heldBehindFixture) at(clock string) { f.t.Setenv("DECK_NOW", "2026-11-20T"+clock+"Z") }

func (f *heldBehindFixture) run(args ...string) {
	f.t.Helper()
	if out, err := f.l.Run("", args...); err != nil {
		f.t.Fatalf("kanban %v: %v %s", args, err, out)
	}
}

// gateRecord は、報告の commit の gate の記録として body を置く。
func (f *heldBehindFixture) gateRecord(body string) {
	f.t.Helper()
	p := filepath.Join(f.l.Library("T-0002"), "gate", strings.Repeat("c", 40)+".json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
	f.planted = body
}

// gateRecords は、gate の記録の置き場の中身（報告の commit の記録だけを読み、ほかのファイルがあれば名前を足す）。
func (f *heldBehindFixture) gateRecords() string {
	f.t.Helper()
	dir := filepath.Join(f.l.Library("T-0002"), "gate")
	es, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		f.t.Fatal(err)
	}
	out := ""
	for _, e := range es {
		if e.Name() != strings.Repeat("c", 40)+".json" {
			out += "+" + e.Name()
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			f.t.Fatal(err)
		}
		out = string(b) + out
	}
	return out
}

// holdAndUnhold は、Chief of Staff が clock に止め、同じ秒に外す（dispatcher は止めている間を見ない）。
func (f *heldBehindFixture) holdAndUnhold(clock string) {
	f.t.Helper()
	f.at(clock)
	f.run("set", "T-0002", "hold=T-0009")
	f.run("set", "T-0002", "hold=")
}

// round は、dispatcher の 1 巡と同じに andon issue merge を clock の時刻で打ち、出力と、gate を回したかを返す。
func (f *heldBehindFixture) round(clock string) (contract.Merge, bool) {
	f.t.Helper()
	is, err := f.l.Show("T-0002")
	if err != nil {
		f.t.Fatal(err)
	}
	c := &ctx{l: f.l, id: "T-0002", issue: is}
	var out, errb bytes.Buffer
	now, err := time.Parse(time.RFC3339, "2026-11-20T"+clock+"Z")
	if err != nil {
		f.t.Fatal(err)
	}
	if err := c.merge(&out, &errb, now); err != nil {
		f.t.Fatalf("merge: %v %s", err, errb.String())
	}
	var res contract.Merge
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		f.t.Fatalf("merge の出力が読めない: %v %s", err, out.String())
	}
	gated := false
	for _, s := range res.Log {
		gated = gated || strings.HasPrefix(s, "T-0002 の gate が判定できない: ")
	}
	return res, gated
}

// behinds は、出力が積んだ behind の通知（記録の無いもの）の数。
func behinds(res contract.Merge) int {
	n := 0
	for _, x := range res.Notify {
		if d, ok := x.Detail.(contract.GateDetail); ok && x.Kind == "gate" && d.Decision == "behind" && d.Record == "" {
			n++
		}
	}
	return n
}

// setPolled は、merge の記録の T-0002 の行の polled を書き換える（最初の巡が書いていなければ落ちる）。
func (f *heldBehindFixture) setPolled(v string) {
	f.t.Helper()
	w := f.mergeRecord()
	if w.Polled == "" {
		f.t.Fatal("最初の巡が polled を書いていない（この場面は何も見ていない）")
	}
	w.Polled = v
	b, _ := json.Marshal(map[string]contract.Merging{"T-0002": w})
	if err := os.WriteFile(dispatcher.MergePath(f.l.Slug), b, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// mergeRecord は、merge の記録の T-0002 の行。
func (f *heldBehindFixture) mergeRecord() contract.Merging {
	f.t.Helper()
	b, err := os.ReadFile(dispatcher.MergePath(f.l.Slug))
	if err != nil {
		f.t.Fatal(err)
	}
	rec := map[string]contract.Merging{}
	if err := json.Unmarshal(b, &rec); err != nil {
		f.t.Fatal(err)
	}
	return rec["T-0002"]
}

// 積んだ課題で gate が判定できずに決めた behind（gate の記録が無い）は、Chief of Staff が止めて外したあとの巡で決めたなら、
// 次の巡からは判定を捨てない（gate を回し直さず、behind を知らせ直さない）。判定のあとに止めて外した（dispatcher が止めている間を
// 見なかった）なら、今までどおり 1 回だけ判定を捨てて回し直す。判定の時刻は merge の記録の polled で読む。
func TestStackedBehindWithoutRecordAfterUnhold(t *testing.T) {
	type step struct {
		clock  string
		hold   string // 巡の前に止めて外す時刻（空なら止めない）
		gated  bool   // この巡で gate を回す
		notify int    // この巡で積む behind の通知
	}
	for _, c := range []struct {
		name  string
		prep  func(f *heldBehindFixture) // 最初の巡の前
		after func(f *heldBehindFixture) // 最初の巡の後
		steps []step
	}{
		{"止めて外したあとに決めた behind は回し直さない", func(f *heldBehindFixture) { f.holdAndUnhold("09:30:00") }, nil, []step{
			{"10:00:00", "", true, 1},
			{"10:00:10", "", false, 0},
			{"10:00:20", "", false, 0},
			{"10:01:30", "", false, 0}, // PR の head を聞く巡（gh は答えない）を越えても
			{"10:01:40", "", false, 0},
		}},
		// gate が同じ head（報告の commit）を前に判定した記録が残っていても（積む前の approve・GitHub が一時に読めずに落ちる前の判定）、
		// 記録の時刻は今の behind の判定の時刻でないので、merge の記録の polled より前の止めでは捨てない
		{"同じ head の前の判定の記録が残っていても回し直さない", func(f *heldBehindFixture) {
			f.gateRecord(`{"head":"` + strings.Repeat("c", 40) + `","at":"2026-11-20T09:10:00Z","decision":"approve","merged":false}`)
			f.holdAndUnhold("09:30:00")
		}, nil, []step{
			{"10:00:00", "", true, 1},
			{"10:00:10", "", false, 0},
			{"10:00:20", "", false, 0},
		}},
		{"同じ head の読めない記録が残っていても回し直さない", func(f *heldBehindFixture) {
			f.gateRecord(`{broken`)
			f.holdAndUnhold("09:30:00")
		}, nil, []step{
			{"10:00:00", "", true, 1},
			{"10:00:10", "", false, 0},
			{"10:00:20", "", false, 0},
		}},
		// 今より後の polled（時計が戻った・書き換えた）は読まない: 判定の時刻が読めないので 1 回だけ捨てて回し直す
		{"今より後の polled は読まずに 1 回だけ回し直す", func(f *heldBehindFixture) { f.holdAndUnhold("09:30:00") }, func(f *heldBehindFixture) {
			f.setPolled("2999-01-01T00:00:00Z")
		}, []step{
			{"10:00:00", "", true, 1},
			{"10:00:10", "", true, 1},
			{"10:00:20", "", false, 0},
		}},
		{"判定のあとに止めて外したら 1 回だけ回し直す", nil, nil, []step{
			{"10:00:00", "", true, 1},
			{"10:00:10", "10:00:05", true, 1},
			{"10:00:20", "", false, 0},
			{"10:00:30", "", false, 0},
		}},
		// 秒までの時刻では判定の後か前か分からないので、捨てる側に読む
		{"判定と同じ秒に止めて外したら 1 回だけ回し直す", nil, nil, []step{
			{"10:00:00", "", true, 1},
			{"10:00:10", "10:00:00", true, 1},
			{"10:00:20", "", false, 0},
		}},
		// 前のバージョンの merge の記録（polled が無い）は、判定の時刻を読めないので 1 回だけ捨てて回し直し、そのあとは polled で読む
		{"polled の無い記録は 1 回だけ回し直す", func(f *heldBehindFixture) { f.holdAndUnhold("09:30:00") }, func(f *heldBehindFixture) {
			f.setPolled("")
		}, []step{
			{"10:00:00", "", true, 1},
			{"10:00:10", "", true, 1},
			{"10:00:20", "", false, 0},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newHeldBehindFixture(t)
			if c.prep != nil {
				c.prep(f)
			}
			for i, s := range c.steps {
				if s.hold != "" {
					f.holdAndUnhold(s.hold)
				}
				res, gated := f.round(s.clock)
				state := "skip" // 決めた behind を持ったまま返す巡
				if s.gated {
					state = "behind"
				}
				if gated != s.gated || behinds(res) != s.notify || res.State != state {
					t.Fatalf("%d 巡目（%s）: gate を回した %v（want %v）・behind の通知 %d 件（want %d）・state %q（want %q）\nlog: %v",
						i+1, s.clock, gated, s.gated, behinds(res), s.notify, res.State, state, res.Log)
				}
				if w := f.mergeRecord(); w.Decision != "behind" || w.Sha != strings.Repeat("c", 40) {
					t.Fatalf("%d 巡目: merge の記録が報告の commit の behind でない: %+v", i+1, w)
				}
				if i == 0 && c.after != nil {
					c.after(f)
				}
			}
			if got := f.gateRecords(); got != f.planted {
				t.Fatalf("gate の記録が変わった（記録の無い behind の場面になっていない）: %q（置いたのは %q）", got, f.planted)
			}
		})
	}
}

// 印を揃える道（markFacts）は gate の記録の判定を印に使う。同じ head に前の判定の記録（approve・needs_human）が残り、止めて外したあと
// gate が判定できずに記録の無い behind を決めた巡では、記録は今の回の判定でないので、記録の判定から印を書かない。
// 止めを merge の記録の polled（今の回の判定の巡）と比べると止めより後に決めたと読み、古い記録の approve から緑に戻してしまう。
func TestMarkFactsIgnoresOldRecordAfterUnhold(t *testing.T) {
	for _, old := range []string{"approve", "needs_human"} {
		t.Run(old, func(t *testing.T) {
			f := newHeldBehindFixture(t)
			head := strings.Repeat("c", 40)
			f.gateRecord(`{"head":"` + head + `","at":"2026-11-20T09:10:00Z","decision":"` + old + `","reasons":[],"merged":false}`)
			f.holdAndUnhold("09:30:00")
			if _, gated := f.round("10:00:00"); !gated || f.mergeRecord().Decision != "behind" || f.mergeRecord().Polled == "" {
				t.Fatalf("前提: 記録の無い behind を決めた巡にならない: %+v", f.mergeRecord())
			}
			is, err := f.l.Show("T-0002")
			if err != nil {
				t.Fatal(err)
			}
			c := &ctx{l: f.l, id: "T-0002", issue: is}
			if c.decidedThisRound(head, old) {
				t.Errorf("止めより前の %s の記録を、今の回の判定として読んだ", old)
			}
			if got := c.markFacts(head, gate.Mark{}); got.Decision != "" {
				t.Errorf("止めより前の %s の記録の判定 %q を印に使う", old, got.Decision)
			}
		})
	}
}

// 積んだ課題で gate が判定できずに記録を書かずに behind を決めた回は、同じ head に前の回（review に入り直す前）の判定の記録
// （approve・needs_human・fix）が残っていても、その記録の判定から印を書かない。merge の記録の判定と記録の判定が違えば、記録は今の回の
// 判定でない。止めは挟まない（止めを挟む場面は TestMarkFactsIgnoresOldRecordAfterUnhold）。
func TestAlignMarkIgnoresOldRecordWhenGateFailed(t *testing.T) {
	for _, c := range []struct{ old, now string }{
		{"approve", "behind"},
		{"needs_human", "behind"},
		{"fix", "behind"},
	} {
		t.Run(c.old, func(t *testing.T) {
			f := newHeldBehindFixture(t)
			head := strings.Repeat("c", 40)
			f.gateRecord(`{"head":"` + head + `","at":"2026-11-20T08:50:00Z","decision":"` + c.old + `","reasons":["前の回の理由"],"merged":false}`)
			if res, gated := f.round("10:00:00"); !gated || f.mergeRecord().Decision != c.now || f.mergeRecord().Sha != head {
				t.Fatalf("前提: 記録の無い %s を決めた巡にならない: %+v\nlog: %v", c.now, f.mergeRecord(), res.Log)
			}
			if got := f.gateRecords(); got != f.planted {
				t.Fatalf("前提: gate が記録を書いた（記録の無い判定の場面でない）: %q", got)
			}
			// 印を書く gh api を控える偽の gh（ほかの呼び出しは答えない）
			fake := t.TempDir()
			calls := filepath.Join(fake, "calls")
			gh := "#!/bin/sh\nif [ \"$1\" = api ]; then echo \"$*\" >>" + calls + "; exit 0; fi\nexit 9\n"
			if err := os.WriteFile(filepath.Join(fake, "gh"), []byte(gh), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))
			is, err := f.l.Show("T-0002")
			if err != nil {
				t.Fatal(err)
			}
			cx := &ctx{l: f.l, id: "T-0002", issue: is}
			var res contract.Settle
			cx.alignMark("example/sample-site", "7", head, "main", gate.Mark{}, &res)
			b, err := os.ReadFile(calls)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if len(b) != 0 {
				t.Errorf("前の回の %s の記録から印を書いた: %s\nlog: %v", c.old, b, res.Log)
			}
			// 当たる場合があること: 記録の判定が merge の記録の判定と同じなら、記録から印を書く
			f.gateRecord(`{"head":"` + head + `","at":"2026-11-20T10:00:00Z","decision":"` + c.now + `","reasons":["今の回の理由"],"merged":false}`)
			cx.alignMark("example/sample-site", "7", head, "main", gate.Mark{}, &res)
			if b, err := os.ReadFile(calls); err != nil || !strings.Contains(string(b), "statuses/"+head) {
				t.Errorf("今の回の %s の記録から印を書かない: %q %v\nlog: %v", c.now, b, err, res.Log)
			}
		})
	}
}

// merge の記録の判定と gate の記録の判定が同じ head・今の review の行で一致すれば、記録から判定の印を書き、違えば書かない。
// 違う形には、積んでいない課題で、merge が今の回の approve の記録を引き継いでマージに進みかけ（head は控えた）、gate を回し直して
// 判定できずに決めた needs_human（記録は無い）も入る。記録の無い判定からは印を書かない（積んでいない課題の判定できない needs_human は
// ふだん head を控えず、印を書かないのと同じ）。
func TestMarkFactsNeedsMatchingDecision(t *testing.T) {
	head := strings.Repeat("c", 40)
	for _, c := range []struct {
		merge, record string
		want          string // 書く印の状態（空なら書かない）
	}{
		{"approve", "approve", "success"},
		{"needs_human", "needs_human", "success"},
		{"fix", "fix", "failure"},
		{"behind", "behind", "pending"},
		{"needs_human", "approve", ""},
		{"approve", "needs_human", ""},
		{"approve", "fix", ""},
		{"fix", "approve", ""},
	} {
		t.Run(c.merge+"・"+c.record, func(t *testing.T) {
			f := newHeldBehindFixture(t)
			if _, gated := f.round("10:00:00"); !gated {
				t.Fatal("前提: 最初の巡が gate を回さない")
			}
			w := f.mergeRecord()
			if w.Row == 0 || w.Sha != head {
				t.Fatalf("前提: merge の記録が今の行と head を持たない: %+v", w)
			}
			w.Decision = c.merge
			b, _ := json.Marshal(map[string]contract.Merging{"T-0002": w})
			if err := os.WriteFile(dispatcher.MergePath(f.l.Slug), b, 0o644); err != nil {
				t.Fatal(err)
			}
			f.gateRecord(`{"head":"` + head + `","at":"2026-11-20T10:00:00Z","decision":"` + c.record + `","reasons":["理由"],"merged":false}`)
			is, err := f.l.Show("T-0002")
			if err != nil {
				t.Fatal(err)
			}
			cx := &ctx{l: f.l, id: "T-0002", issue: is}
			m, ok := gate.WantMark(cx.markFacts(head, gate.Mark{}))
			if got := map[bool]string{true: m.State}[ok]; got != c.want {
				t.Errorf("merge の記録 %s・gate の記録 %s の印 %q（want %q）", c.merge, c.record, got, c.want)
			}
		})
	}
}
