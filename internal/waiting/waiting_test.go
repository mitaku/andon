package waiting

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"andon/internal/contract"
	"andon/internal/ledger/ledgertest"
)

// 偽の記録（ファイルを直に置く）と gate の記録を置いて、本物の Read を動かす（ADR-0042 受け入れ条件 1〜4・6）。

const (
	head = "1111111111111111111111111111111111111111" // 今の head
	old  = "2222222222222222222222222222222222222222" // 前の head
	pr   = "https://github.com/example/sample-site/pull/41"
)

var now = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)

type fake struct {
	t    *testing.T
	root string
	log  []string
}

func newFake(t *testing.T, parallel int) *fake {
	t.Helper()
	root := filepath.Join(t.TempDir(), "sample-site")
	f := &fake{t: t, root: root}
	f.write("kanban/config.yaml", "version: 3\nprefix: S\nchief_of_staff: t1\n")
	if parallel > 0 {
		f.write("project.json", fmt.Sprintf(`{"version": 1, "project": {"title": "Sample", "prefix": "S"}, "repos": [], "chief_of_staff": {"parallel": %d}}`, parallel))
	}
	return f
}

func (f *fake) write(rel, body string) {
	f.t.Helper()
	p := filepath.Join(f.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fake) issue(id, status string, keys ...string) {
	body := fmt.Sprintf("id: %s\ntitle: タイトル %s\nstatus: %s\ncreated: \"2026-11-21T01:00:00Z\"\n", id, id, status)
	for _, k := range keys {
		body += k + "\n"
	}
	f.write("kanban/issues/"+id+"/issue.yaml", body)
}

// question は questions.yaml に問いを置き、ask が空でなければ library/questions/<n>.json も置く。
func (f *fake) questions(id string, qs ...string) {
	f.write("kanban/issues/"+id+"/questions.yaml", strings.Join(qs, ""))
}

func q(n int, kind, status, asked string) string {
	return fmt.Sprintf("- n: %d\n  text: 問い\n  kind: %s\n  status: %s\n  asked: \"%s\"\n", n, kind, status, asked)
}

func (f *fake) ask(id string, n int, body string) {
	f.write(fmt.Sprintf("kanban/issues/%s/library/questions/%d.json", id, n), body)
}

// gateAsk は gate の問いの JSON（事実に gate の記録の行）。
func (f *fake) gateAsk(id string, n int, sha string) {
	record := filepath.Join(f.root, "kanban/issues", id, "library/gate", sha+".json")
	f.ask(id, n, fmt.Sprintf(`{"kind": "line", "question": "マージするか", "facts": ["delegation: merge=B < tier C", "gate の記録 %s"], "options": [{"label": "オーナーがマージする", "pick": true}, {"label": "直させる"}], "from": "gate"}`, record))
}

// report は課題 id の report.json を置く（commit は head）。
func (f *fake) report(id string) {
	f.write("kanban/issues/"+id+"/library/report.json", fmt.Sprintf(`{"commit": "%s", "pr": "%s"}`, head, pr))
}

func (f *fake) gate(id, sha, at, decision string, merged bool) {
	f.write(fmt.Sprintf("kanban/issues/%s/library/gate/%s.json", id, sha),
		fmt.Sprintf(`{"at": "%s", "id": "%s", "pr": "%s", "head": "%s", "tier": "C", "decision": "%s", "reasons": ["delegation: merge=B < tier C"], "merged": %t}`, at, id, pr, sha, decision, merged))
}

// row は log.jsonl に行を足す（kanban の CLI の書く形に通す）。
func (f *fake) row(at, by, id, change string) {
	f.log = append(f.log, fmt.Sprintf(`{"at":"%s","by":"%s","id":"%s","change":%s}`, at, by, id, change))
}

func (f *fake) read() Result {
	f.t.Helper()
	f.write("kanban/log.jsonl", ledgertest.Log(f.t, f.log...))
	res, _, err := Read(f.root, now)
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := contract.Encode(contract.SchemaWaiting, res); err != nil {
		f.t.Fatalf("出力が schema に合わない: %v\n%s", err, contract.Marshal(res))
	}
	return res
}

func kinds(r Result) []string {
	var out []string
	for _, it := range r.Items {
		name := it.ID
		if it.Question != "" {
			name = it.Question
		}
		out = append(out, name+"="+it.Kind)
	}
	slices.Sort(out)
	return out
}

func want(t *testing.T, r Result, exp ...string) {
	t.Helper()
	slices.Sort(exp)
	if got := kinds(r); !slices.Equal(got, exp) {
		t.Fatalf("items = %v, want %v", got, exp)
	}
}

// 受け入れ条件 1: 3 種の分け方と、入らないもの（7 つの場合）。
func TestKinds(t *testing.T) {
	f := newFake(t, 4)
	// 1. review にいて、今の head について gate の問いが開いた課題 → merge
	f.issue("S-0001", "review", "profile: claude")
	f.report("S-0001")
	f.questions("S-0001", q(1, "line", "open", "2026-11-21T04:00:00Z"))
	f.gateAsk("S-0001", 1, head)
	f.gate("S-0001", head, "2026-11-21T03:59:00Z", "needs_human", false)
	// 2. 灯りの種類の問いが開いた課題 → decision
	f.issue("S-0002", "doing", "profile: claude")
	f.questions("S-0002", q(1, "users", "open", "2026-11-21T05:00:00Z"))
	f.ask("S-0002", 1, `{"kind": "users", "question": "CSV だけにするか", "options": [{"label": "CSV だけ", "pick": true}, {"label": "Excel も"}], "from": "issue"}`)
	// 3. 起動できて問いの無い、印のあるオーナーの課題 → task
	f.issue("S-0003", "todo", "who: person", "only_owner: ホストで image を焼き直す")
	// 4. answered の問い → 入らない
	f.issue("S-0004", "doing", "profile: claude")
	f.questions("S-0004", q(1, "business", "answered", "2026-11-21T05:00:00Z"))
	// 5. scope の問い → 入らない
	f.issue("S-0005", "doing", "profile: claude")
	f.questions("S-0005", q(1, "scope", "open", "2026-11-21T05:00:00Z"))
	// 6. answered の問いを持つオーナーの課題 → 入らない
	f.issue("S-0006", "todo", "who: person")
	f.questions("S-0006", q(1, "business", "answered", "2026-11-21T05:00:00Z"))
	// 7. 前の課題を待つオーナーの課題 → 入らない（日付を待つ印のある課題も）
	f.issue("S-0007", "todo", "who: person", "after: [S-0002]")
	f.issue("S-0008", "todo", "who: person", "only_owner: 手元の App に置き直す", "not_before: \"2026-12-01\"")
	r := f.read()
	want(t, r, "S-0001#1=merge", "S-0002#1=decision", "S-0003=task")
	for _, it := range r.Items {
		switch it.Kind {
		case "merge":
			if it.PR != pr || it.Reason != "delegation: merge=B < tier C" || it.Since != "2026-11-21T04:00:00Z" {
				t.Errorf("merge の行 = %+v", it)
			}
		case "decision":
			if it.Ask == nil || it.Ask.Question != "CSV だけにするか" || it.Answerable == nil || !*it.Answerable {
				t.Errorf("decision の行 = %+v", it)
			}
		}
	}
}

const usersAsk = `{"kind": "users", "question": "CSV だけにするか", "options": [{"label": "CSV だけ", "pick": true}, {"label": "Excel も"}], "from": "chief-of-staff"}`

// unasked は問いの置かれていない判断の行の形を確かめる（ADR-0057 受け入れ条件 1）。
func unasked(t *testing.T, r Result, id string) {
	t.Helper()
	for _, it := range r.Items {
		if it.ID != id {
			continue
		}
		if it.Kind != "decision" || it.Question != "" || it.Ask != nil || it.Answerable == nil || *it.Answerable || it.Reason != unaskedReason {
			t.Errorf("%s の行 = %+v, want 問いの番号の無い decision で answerable false、理由つき", id, it)
		}
		return
	}
	t.Errorf("%s の行が無い", id)
}

// ADR-0057 受け入れ条件 1: 灯りの種類の問いも印 only_owner も無いオーナーの課題は、問いの番号の無い判断の行に出る。
// scope の問いと種類の無い問いだけを持つ課題も同じ（オーナーに届く問いでない）。
func TestOwnerIssueWithoutQuestionOrMark(t *testing.T) {
	f := newFake(t, 4)
	// 1. 問いも印も無い
	f.issue("S-0001", "todo", "who: person")
	// 2. scope の問いだけを持つ
	f.issue("S-0002", "todo", "who: person")
	f.questions("S-0002", q(1, "scope", "open", "2026-11-21T05:00:00Z"))
	// 3. 種類の無い問い（灯りの種類でない種類）だけを持つ
	f.issue("S-0003", "doing", "who: person")
	f.questions("S-0003", q(1, "判断がつかない", "open", "2026-11-21T05:00:00Z"))
	r := f.read()
	want(t, r, "S-0001=decision", "S-0002=decision", "S-0003=decision")
	for _, id := range []string{"S-0001", "S-0002", "S-0003"} {
		unasked(t, r, id)
	}
	if r.Slots.Waiting != 0 || r.Slots.Working != 0 {
		t.Errorf("slots = %+v, want オーナーの課題は枠に数えない", r.Slots)
	}
}

// ADR-0057 受け入れ条件 2: 印 only_owner を持つオーナーの課題は手作業（理由は印の値）。開いている問いがあれば問いの行だけ、
// 答えられてまだ受け取られていない問いがあればどの行にも出ない。who: person が無ければオーナーの課題でない。
func TestOwnerIssueWithMark(t *testing.T) {
	f := newFake(t, 4)
	// 1. 印だけ → task（値の 1 行目が理由）
	f.issue("S-0001", "todo", "who: person", "only_owner: \"ホストで image を焼き直す\\n2 行目は出さない\"")
	// 2. 印と開いている問い → 問いの判断の行だけ
	f.issue("S-0002", "todo", "who: person", "only_owner: 手元の App に置き直す")
	f.questions("S-0002", q(1, "users", "open", "2026-11-21T05:00:00Z"))
	f.ask("S-0002", 1, usersAsk)
	// 3. 印と答えられてまだ受け取られていない問い → 入らない
	f.issue("S-0003", "todo", "who: person", "only_owner: 決まりのファイルを書く")
	f.questions("S-0003", q(1, "users", "answered", "2026-11-21T05:00:00Z"))
	// 4. 印があって who: person が無い → 入らない
	f.issue("S-0004", "todo", "only_owner: オーナーの目で見る")
	r := f.read()
	want(t, r, "S-0001=task", "S-0002#1=decision")
	for _, it := range r.Items {
		if it.ID == "S-0001" && it.Reason != "ホストで image を焼き直す" {
			t.Errorf("手作業の理由 = %q, want 印の値の 1 行目", it.Reason)
		}
		if it.ID == "S-0002" && (it.Answerable == nil || !*it.Answerable) {
			t.Errorf("印のある課題の問いの行 = %+v, want answerable true", it)
		}
	}
}

// 手作業の行は、依頼書（brief.md）の本文を steps に、その中の http(s) の URL を links に運ぶ。依頼書が無い・空の課題も行は出し、
// steps と links を持たない。
const ownerBrief = `kind: users
手順: main の ruleset の必須の check に andon/gate を足す。repo の GitHub の設定で auto-merge を切る。
見ること: 次の担当の PR で、gate の判定の前はマージの欄が andon/gate を待つと出て押せないこと。

## 追記（手順を具体にする）
1. ruleset: https://github.com/example/sample-site/settings/rules/123 を開き、「Add checks」で ` + "`andon/gate`" + ` を足す。「Save changes」。
2. auto-merge: https://github.com/example/sample-site/settings の General で「Allow auto-merge」を外す。
   コマンドなら ` + "`gh api -X PATCH repos/example/sample-site -F allow_auto_merge=false`" + `。
3. 文にくっついた URL https://example.com/a。と、括弧の中の URL（https://example.com/b）と、<https://example.com/c> と、
   [リンク](https://example.com/d) と、もう一度 https://github.com/example/sample-site/settings。
終わった見え方: マージの欄が andon/gate を待つと出る。
`

func TestTaskSteps(t *testing.T) {
	f := newFake(t, 4)
	f.issue("S-0001", "todo", "who: person", "only_owner: repo の ruleset と auto-merge の設定を変えるのは、repo の管理者のオーナーにしかできない")
	f.write("kanban/issues/S-0001/brief.md", "\n"+strings.ReplaceAll(ownerBrief, "\n", "\r\n")+"\n\n")
	f.issue("S-0002", "todo", "who: person", "only_owner: 依頼書が無い")
	f.issue("S-0003", "todo", "who: person", "only_owner: 依頼書が空")
	f.write("kanban/issues/S-0003/brief.md", " \n\t\n")
	f.issue("S-0004", "todo", "who: person", "only_owner: URL の無い依頼書")
	f.write("kanban/issues/S-0004/brief.md", "ホストで image を焼き直す。\n")
	f.issue("S-0005", "todo", "who: person", "only_owner: 長い依頼書")
	f.write("kanban/issues/S-0005/brief.md", strings.Repeat("あ", maxSteps+10)+"\nhttps://example.com/tail\n")
	r := f.read()
	want(t, r, "S-0001=task", "S-0002=task", "S-0003=task", "S-0004=task", "S-0005=task")
	byID := map[string]Item{}
	for _, it := range r.Items {
		byID[it.ID] = it
	}
	if got := byID["S-0001"].Steps; got != strings.TrimSpace(ownerBrief) {
		t.Errorf("S-0001 の steps = %q, want 依頼書の本文（前後の空白を除き、改行は LF）", got)
	}
	wantLinks := []string{"https://github.com/example/sample-site/settings/rules/123", "https://github.com/example/sample-site/settings",
		"https://example.com/a", "https://example.com/b", "https://example.com/c", "https://example.com/d"}
	if got := byID["S-0001"].Links; !slices.Equal(got, wantLinks) {
		t.Errorf("S-0001 の links = %q, want %q", got, wantLinks)
	}
	for _, id := range []string{"S-0002", "S-0003"} {
		if it := byID[id]; it.Steps != "" || it.Links != nil || it.Reason == "" {
			t.Errorf("%s = %+v, want steps と links を持たず理由はある", id, it)
		}
	}
	if it := byID["S-0004"]; it.Steps != "ホストで image を焼き直す。" || it.Links != nil {
		t.Errorf("S-0004 = %+v, want 本文だけで links を持たない", it)
	}
	long := byID["S-0005"]
	if !strings.HasSuffix(long.Steps, stepsCut) || len([]rune(long.Steps)) != maxSteps+len([]rune(stepsCut)) {
		t.Errorf("長い依頼書の steps の長さ = %d, want 上限で切って印を付ける", len([]rune(long.Steps)))
	}
	if !slices.Equal(long.Links, []string{"https://example.com/tail"}) {
		t.Errorf("長い依頼書の links = %q, want 切った先の URL も拾う", long.Links)
	}
	// 手作業でない行は依頼書を運ばない
	f.issue("S-0006", "todo", "who: person")
	f.write("kanban/issues/S-0006/brief.md", ownerBrief)
	for _, it := range f.read().Items {
		if it.ID == "S-0006" && (it.Steps != "" || it.Links != nil) {
			t.Errorf("判断の行が依頼書を運んだ: %+v", it)
		}
	}
	out := Text(r)
	for _, s := range []string{"手作業 S-0001", "手順は依頼書にある（--json の steps）",
		"リンク: https://github.com/example/sample-site/settings/rules/123 https://github.com/example/sample-site/settings https://example.com/a"} {
		if !strings.Contains(out, s) {
			t.Errorf("人が読む行に %q が無い:\n%s", s, out)
		}
	}
}

// ADR-0057 受け入れ条件 3: 印の無いオーナーの課題の灯りの種類の問いが全部受け取られていれば、片付いていなくてもどの行にも出ない。
func TestOwnerIssueAllReceived(t *testing.T) {
	f := newFake(t, 4)
	f.issue("S-0001", "todo", "who: person")
	f.questions("S-0001", q(1, "business", "received", "2026-11-21T05:00:00Z"))
	want(t, f.read())
}

// ADR-0057 受け入れ条件 4: 前の課題を待つオーナーの課題は、問いが開いていても、問いも印も無くても出ない。前の課題が片付くと出る。
// not_before はオーナーの課題の判断の行を隠さず、印のある課題（手作業）だけを日付まで隠す。担当の課題の問いは after を見ない。
func TestOwnerIssueAfterAndNotBefore(t *testing.T) {
	setup := func(t *testing.T, prev string) *fake {
		f := newFake(t, 4)
		f.issue("S-0001", prev, "profile: claude")
		// 1. 前の課題を待ち、問いが開いている
		f.issue("S-0002", "queued", "who: person", "after: [S-0001]")
		f.questions("S-0002", q(1, "users", "open", "2026-11-21T05:00:00Z"))
		f.ask("S-0002", 1, usersAsk)
		// 2. 前の課題を待ち、問いも印も無い
		f.issue("S-0003", "queued", "who: person", "after: [S-0001]")
		// 3. 日付の前で、問いが開いている
		f.issue("S-0004", "todo", "who: person", "not_before: \"2026-12-01\"")
		f.questions("S-0004", q(1, "users", "open", "2026-11-21T05:00:00Z"))
		f.ask("S-0004", 1, usersAsk)
		// 4. 日付の前で、問いも印も無い
		f.issue("S-0005", "todo", "who: person", "not_before: \"2026-12-01\"")
		// 5. 日付の前で、印がある
		f.issue("S-0006", "todo", "who: person", "only_owner: 手元の App に置き直す", "not_before: \"2026-12-01\"")
		// 6. 前の課題を待つ担当の課題の開いている問い
		f.issue("S-0007", "doing", "profile: claude", "after: [S-0001]")
		f.questions("S-0007", q(1, "users", "open", "2026-11-21T05:00:00Z"))
		f.ask("S-0007", 1, usersAsk)
		return f
	}
	t.Run("前の課題が片付いていない", func(t *testing.T) {
		r := setup(t, "doing").read()
		want(t, r, "S-0004#1=decision", "S-0005=decision", "S-0007#1=decision")
		unasked(t, r, "S-0005")
	})
	t.Run("前の課題が片付いた", func(t *testing.T) {
		r := setup(t, "done").read()
		want(t, r, "S-0002#1=decision", "S-0003=decision", "S-0004#1=decision", "S-0005=decision", "S-0007#1=decision")
		unasked(t, r, "S-0003")
	})
	t.Run("doing の印のある課題は前の課題を待っていても手作業（手作業の行は今のまま）", func(t *testing.T) {
		f := setup(t, "doing")
		f.issue("S-0008", "doing", "who: person", "only_owner: ホストで image を焼き直す", "after: [S-0001]")
		want(t, f.read(), "S-0004#1=decision", "S-0005=decision", "S-0007#1=decision", "S-0008=task")
	})
	t.Run("日付を過ぎた印のある課題は手作業", func(t *testing.T) {
		f := setup(t, "done")
		f.issue("S-0006", "todo", "who: person", "only_owner: 手元の App に置き直す", "not_before: \"2026-11-21\"")
		want(t, f.read(), "S-0002#1=decision", "S-0003=decision", "S-0004#1=decision", "S-0005=decision", "S-0006=task", "S-0007#1=decision")
	})
}

// 受け入れ条件 2: マージの依頼は今の head について決め終えたものだけ（7 つの場合）。
func TestMerge(t *testing.T) {
	f := newFake(t, 4)
	at := func(id string) { f.row("2026-11-21T03:00:00Z", "terminal:t9", id, `{"status":"review"}`) }
	// 1. 今の head の approve で merge: person のまま review → merge
	f.issue("S-0001", "review", "profile: claude", "merge: person")
	f.report("S-0001")
	f.gate("S-0001", head, "2026-11-21T03:10:00Z", "approve", false)
	at("S-0001")
	// 2. merge: auto を Chief of Staff が書いた → 入らない（dispatcher が自動でマージする途中）
	f.issue("S-0002", "review", "profile: claude", "merge: auto")
	f.report("S-0002")
	f.gate("S-0002", head, "2026-11-21T03:10:00Z", "approve", false)
	f.row("2026-11-21T01:00:00Z", "terminal:t1", "S-0002", `{"merge":"auto"}`)
	at("S-0002")
	// 2'. merge: auto を Chief of Staff でない端末が書いた → merge
	f.issue("S-0003", "review", "profile: claude", "merge: auto")
	f.report("S-0003")
	f.gate("S-0003", head, "2026-11-21T03:10:00Z", "approve", false)
	f.row("2026-11-21T01:00:00Z", "terminal:t7", "S-0003", `{"merge":"auto"}`)
	at("S-0003")
	// 3. doing に戻った担当の課題でも、今の head の gate の問いが開いていて、gate の外の問いが受け取られていれば → merge
	// （ADR-0042 決めたこと 8 の 2026-12-11 の改め。オーナーが GitHub でマージすれば settle が片付ける）
	f.issue("S-0004", "doing", "profile: claude")
	f.report("S-0004")
	f.questions("S-0004", q(1, "line", "open", "2026-11-21T04:00:00Z"), q(2, "users", "received", "2026-11-21T04:00:00Z"))
	f.gateAsk("S-0004", 1, head)
	f.ask("S-0004", 2, usersAsk)
	// 4. 前の head の gate の問いしか無い review の課題 → 入らない
	f.issue("S-0005", "review", "profile: claude")
	f.report("S-0005")
	f.questions("S-0005", q(1, "line", "open", "2026-11-21T04:00:00Z"))
	f.gateAsk("S-0005", 1, old)
	at("S-0005")
	// 5. 前の head の approve の記録しか無い review の課題 → 入らない
	f.issue("S-0006", "review", "profile: claude", "merge: person")
	f.report("S-0006")
	f.gate("S-0006", old, "2026-11-21T03:10:00Z", "approve", false)
	at("S-0006")
	// 5'. 今の head の approve でも、今の review に入る前の記録 → 入らない
	f.issue("S-0007", "review", "profile: claude", "merge: person")
	f.report("S-0007")
	f.gate("S-0007", head, "2026-11-21T02:00:00Z", "approve", false)
	at("S-0007")
	// 6. gate の記録にマージ済みとある課題は、片付けに失敗した gate の問いがあっても入らない
	f.issue("S-0008", "review", "profile: claude", "merge: auto")
	f.report("S-0008")
	f.gate("S-0008", head, "2026-11-21T03:10:00Z", "approve", true)
	f.questions("S-0008", q(1, "irreversible", "open", "2026-11-21T04:00:00Z"))
	f.gateAsk("S-0008", 1, head)
	at("S-0008")
	// 7. review にいて報告に PR がある Chief Engineer の課題 → merge（枠には数えない）
	f.issue("S-0009", "review", "profile: chief-engineer")
	f.report("S-0009")
	at("S-0009")
	r := f.read()
	want(t, r, "S-0001=merge", "S-0003=merge", "S-0004#1=merge", "S-0009=merge")
	if r.Slots.Waiting != 3 || r.Slots.Working != 5 {
		t.Errorf("slots = %+v, want waiting 3（S-0001・S-0003・S-0004）, working 5", r.Slots)
	}
	for _, it := range r.Items {
		if it.ID == "S-0004" && (it.Question != "S-0004#1" || !it.Call || it.Since != "2026-11-21T04:00:00Z") {
			t.Errorf("S-0004 の行 = %+v, want 問い S-0004#1・呼ぶ・since は問いの asked", it)
		}
	}
}

// ADR-0042 決めたこと 8 の 2026-12-11 の改め: doing の課題をマージの依頼に数えるのは、担当の課題で、今の head の gate の問いが開いていて、
// gate の外の問いがどれも受け取られているときだけ。ほかの形は今までどおり数えない。
func TestMergeDoing(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *fake, id string)
		want  []string
		slots Slots
	}{
		{"gate の問いだけ → merge", func(f *fake, id string) {
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"))
			f.gateAsk(id, 1, head)
		}, []string{"S-0001#1=merge"}, Slots{Limit: 4, Waiting: 1, Free: 4}},
		{"事実に gate の記録の行が無い gate の問い（今の head の問いとして読む） → merge", func(f *fake, id string) {
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"))
			f.ask(id, 1, `{"kind": "line", "question": "マージするか", "facts": ["gate が判定できない"], "options": [{"label": "オーナーがマージする", "pick": true}, {"label": "直させる"}], "from": "gate"}`)
		}, []string{"S-0001#1=merge"}, Slots{Limit: 4, Waiting: 1, Free: 4}},
		{"担当の判断の問いが開いている → 判断の行だけ", func(f *fake, id string) {
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"), q(2, "users", "open", "2026-11-21T04:00:01Z"))
			f.gateAsk(id, 1, head)
			f.ask(id, 2, usersAsk)
		}, []string{"S-0001#2=decision"}, Slots{Limit: 4, Waiting: 1, Free: 4}},
		{"担当の問いに答えが出て、まだ受け取っていない → 数えない", func(f *fake, id string) {
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"), q(2, "users", "answered", "2026-11-21T04:00:01Z"))
			f.gateAsk(id, 1, head)
			f.ask(id, 2, usersAsk)
		}, nil, Slots{Limit: 4, Working: 1, Free: 3}},
		{"範囲の問いが開いている → 数えない", func(f *fake, id string) {
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"), q(2, "scope", "open", "2026-11-21T04:00:01Z"))
			f.gateAsk(id, 1, head)
			f.ask(id, 2, `{"kind": "scope", "question": "どれを直すか", "options": [{"label": "c1", "pick": true}, {"label": "c2"}], "from": "issue"}`)
		}, nil, Slots{Limit: 4, Working: 1, Free: 3}},
		{"問いの JSON が無い問いが開いている → その問いの判断の行だけ", func(f *fake, id string) {
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"), q(2, "line", "open", "2026-11-21T04:00:01Z"))
			f.gateAsk(id, 1, head)
		}, []string{"S-0001#2=decision"}, Slots{Limit: 4, Waiting: 1, Free: 4}},
		{"問いの JSON が無い問いに答えが出て、まだ受け取っていない → 数えない", func(f *fake, id string) {
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"), q(2, "line", "answered", "2026-11-21T04:00:01Z"))
			f.gateAsk(id, 1, head)
		}, nil, Slots{Limit: 4, Working: 1, Free: 3}},
		{"前の head の gate の問いだけ → 数えない", func(f *fake, id string) {
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"))
			f.gateAsk(id, 1, old)
		}, nil, Slots{Limit: 4, Working: 1, Free: 3}},
		{"gate の問いに答えが出ている → 数えない", func(f *fake, id string) {
			f.questions(id, q(1, "line", "answered", "2026-11-21T04:00:00Z"))
			f.gateAsk(id, 1, head)
		}, nil, Slots{Limit: 4, Working: 1, Free: 3}},
		{"今の head の approve の記録だけ（merge: person） → 数えない", func(f *fake, id string) {
			f.issue(id, "doing", "profile: claude", "merge: person")
			f.gate(id, head, "2026-11-21T03:10:00Z", "approve", false)
			f.row("2026-11-21T03:00:00Z", "terminal:t9", id, `{"status":"review"}`)
		}, nil, Slots{Limit: 4, Working: 1, Free: 3}},
		{"gate の記録にマージ済みとある → 数えない", func(f *fake, id string) {
			f.gate(id, head, "2026-11-21T03:10:00Z", "needs_human", true)
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"))
			f.gateAsk(id, 1, head)
		}, nil, Slots{Limit: 4, Working: 1, Free: 3}},
		{"Chief Engineer の課題 → 数えない", func(f *fake, id string) {
			f.issue(id, "doing", "profile: chief-engineer")
			f.questions(id, q(1, "line", "open", "2026-11-21T04:00:00Z"))
			f.gateAsk(id, 1, head)
		}, nil, Slots{Limit: 4, Free: 4}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t, 4)
			f.issue("S-0001", "doing", "profile: claude")
			f.report("S-0001")
			c.setup(f, "S-0001")
			r := f.read()
			want(t, r, c.want...)
			if r.Slots != c.slots {
				t.Errorf("slots = %+v, want %+v", r.Slots, c.slots)
			}
		})
	}
}

// ADR-0056 受け入れ条件 A8（決めたこと 11）: Chief of Staff が止めた課題は、マージの依頼の 3 つの形（gate の approve・gate の問い・
// Chief Engineer の文書の PR）のどれでもマージの依頼に出ず、理由の課題の行の holds に数え、枠ではオーナー待ちに数える。
// 理由の課題が行を持たなくなっても（オーナーが答えた）、外すまでオーナー待ちのまま、どの行にも出ない（ADR-0057 事実 19）。
func TestHeld(t *testing.T) {
	f := newFake(t, 4)
	at := func(id string) { f.row("2026-11-21T03:00:00Z", "terminal:t9", id, `{"status":"review"}`) }
	hold := func(id string) { f.row("2026-11-21T05:00:00Z", "terminal:t1", id, `{"hold":"S-0010"}`) }
	// gate の approve・merge: person
	f.issue("S-0001", "review", "profile: claude", "merge: person", "hold: S-0010")
	f.report("S-0001")
	f.gate("S-0001", head, "2026-11-21T03:10:00Z", "approve", false)
	at("S-0001")
	hold("S-0001")
	// gate の問い（needs_human）
	f.issue("S-0002", "review", "profile: claude", "hold: S-0010")
	f.report("S-0002")
	f.questions("S-0002", q(1, "line", "open", "2026-11-21T04:00:00Z"))
	f.gateAsk("S-0002", 1, head)
	at("S-0002")
	hold("S-0002")
	// Chief Engineer の文書の PR（枠には数えない）
	f.issue("S-0003", "review", "profile: chief-engineer", "hold: S-0010")
	f.report("S-0003")
	at("S-0003")
	hold("S-0003")
	// hold は空だが、最後に消したのが担当の端末（t7） → 止めているまま
	f.issue("S-0004", "review", "profile: claude", "merge: person", "agent: t7")
	f.report("S-0004")
	f.gate("S-0004", head, "2026-11-21T03:10:00Z", "approve", false)
	at("S-0004")
	hold("S-0004")
	f.row("2026-11-21T06:00:00Z", "terminal:t7", "S-0004", `{"hold":null}`)
	// S-0001 の後ろで待つ課題も理由の課題の holds に入る
	f.issue("S-0005", "todo", "profile: claude", "after: [S-0001]")
	// 止めていない同じ形の課題は今までどおりマージの依頼
	f.issue("S-0006", "review", "profile: claude", "merge: person")
	f.report("S-0006")
	f.gate("S-0006", head, "2026-11-21T03:10:00Z", "approve", false)
	at("S-0006")
	// 理由の課題: オーナーの課題の判断
	f.issue("S-0010", "todo", "who: person")
	f.questions("S-0010", q(1, "promise", "open", "2026-11-21T04:30:00Z"))
	r := f.read()
	want(t, r, "S-0006=merge", "S-0010#1=decision")
	for _, it := range r.Items {
		if it.ID == "S-0010" && !slices.Equal(it.Holds, []string{"S-0001", "S-0002", "S-0003", "S-0004", "S-0005"}) {
			t.Errorf("理由の課題の holds = %v, want 止めた 4 件と S-0001 の後ろの S-0005", it.Holds)
		}
	}
	if r.Slots != (Slots{Limit: 4, Working: 0, Waiting: 4, Free: 4}) {
		t.Errorf("slots = %+v, want waiting 4（止めた S-0001・S-0002・S-0004 と S-0006）", r.Slots)
	}
	// オーナーが答えた（受け取られるまで理由の課題も行を持たない）: 止めた課題はどの行にも出ず、外すまで waiting のまま
	f.questions("S-0010", q(1, "promise", "answered", "2026-11-21T04:30:00Z"))
	r = f.read()
	want(t, r, "S-0006=merge")
	if r.Slots.Waiting != 4 {
		t.Errorf("答えたあとの slots = %+v, want waiting 4", r.Slots)
	}
	// Chief of Staff が外した → マージの依頼に戻る
	f.row("2026-11-21T07:00:00Z", "terminal:t1", "S-0001", `{"hold":null}`)
	f.issue("S-0001", "review", "profile: claude", "merge: person")
	r = f.read()
	want(t, r, "S-0001=merge", "S-0006=merge")
}

// 受け入れ条件 3: holds は直接と後ろで待つ済んでいない課題。並びは holds の多い順、同じなら古い順。
func TestHoldsAndOrder(t *testing.T) {
	f := newFake(t, 4)
	f.issue("S-0001", "todo", "who: person")
	f.issue("S-0002", "todo", "after: [S-0001]")
	f.issue("S-0003", "todo", "after: [S-0002]")
	f.issue("S-0004", "done", "after: [S-0001]") // 済んだものは入れない
	f.issue("S-0005", "todo", "after: [S-0003, S-0001]")
	f.write("kanban/issues/S-0006/issue.yaml", "id: S-0006\ntitle: 古い\nstatus: todo\nwho: person\ncreated: \"2026-11-20T01:00:00Z\"\n")
	f.write("kanban/issues/S-0007/issue.yaml", "id: S-0007\ntitle: 新しい\nstatus: todo\nwho: person\ncreated: \"2026-11-21T09:00:00Z\"\n")
	f.issue("S-0008", "todo", "after: [S-0007]")
	f.write("kanban/issues/S-0009/issue.yaml", "id: S-0009\ntitle: 後ろ無しの古い\nstatus: todo\nwho: person\ncreated: \"2026-11-19T01:00:00Z\"\n")
	r := f.read()
	var order []string
	for _, it := range r.Items {
		order = append(order, it.ID)
	}
	if !slices.Equal(order, []string{"S-0001", "S-0007", "S-0009", "S-0006"}) {
		t.Fatalf("並び = %v, want S-0001（3件）, S-0007（1件）, S-0009（0件・古い）, S-0006（0件）", order)
	}
	if h := r.Items[0].Holds; !slices.Equal(h, []string{"S-0002", "S-0003", "S-0005"}) {
		t.Errorf("S-0001 の holds = %v, want [S-0002 S-0003 S-0005]", h)
	}
	if h := r.Items[3].Holds; h == nil || len(h) != 0 {
		t.Errorf("後ろの無い行の holds = %#v, want 空の並び", h)
	}
}

// 受け入れ条件 4: 枠の数え方（7 つの場合。free の式は ADR-0065 決めたこと 4）。
func TestSlots(t *testing.T) {
	waitingOn := func(f *fake, id string) {
		f.issue(id, "review", "profile: claude", "merge: person")
		f.report(id)
		f.gate(id, head, "2026-11-21T03:10:00Z", "approve", false)
		f.row("2026-11-21T03:00:00Z", "terminal:t9", id, `{"status":"review"}`)
	}
	t.Run("数えない課題とオーナー待ちの分け方", func(t *testing.T) {
		f := newFake(t, 4)
		f.issue("S-0001", "doing", "profile: claude")
		f.issue("S-0001-r1", "doing", "profile: codex-review", "parent: S-0001") // レビュアーの子課題
		f.issue("S-0002", "review", "profile: claude-review", "parent: S-0001")  // レビュアーの子課題（番号の形でない）
		f.issue("S-0003", "doing", "profile: chief-engineer")                    // Chief Engineer の課題
		f.issue("S-0004", "doing", "who: person")                                // オーナーの課題
		waitingOn(f, "S-0005")
		// 今の head の gate の問いが開いたまま doing に戻った課題は waiting（ADR-0042 決めたこと 8 の 2026-12-11 の改め）
		f.issue("S-0006", "doing", "profile: claude")
		f.report("S-0006")
		f.questions("S-0006", q(1, "line", "open", "2026-11-21T04:00:00Z"))
		f.gateAsk("S-0006", 1, head)
		r := f.read()
		if r.Slots != (Slots{Limit: 4, Working: 1, Waiting: 2, Free: 3}) {
			t.Fatalf("slots = %+v, want limit 4, working 1（S-0001）, waiting 2（S-0005・S-0006）, free 3", r.Slots)
		}
	})
	t.Run("判断の問いを出した担当は waiting", func(t *testing.T) {
		f := newFake(t, 3)
		f.issue("S-0001", "doing", "profile: claude")
		f.questions("S-0001", q(1, "promise", "open", "2026-11-21T04:00:00Z"))
		r := f.read()
		if r.Slots != (Slots{Limit: 3, Working: 0, Waiting: 1, Free: 3}) {
			t.Fatalf("slots = %+v", r.Slots)
		}
	})
	// ADR-0065 受け入れ条件 1: オーナー待ちが上限以上でも、空きは上限から動いている課題の数を引いた数
	t.Run("waiting が limit と同じでも free は limit から working を引いた数", func(t *testing.T) {
		f := newFake(t, 2)
		waitingOn(f, "S-0001")
		waitingOn(f, "S-0002")
		r := f.read()
		if r.Slots != (Slots{Limit: 2, Working: 0, Waiting: 2, Free: 2}) {
			t.Fatalf("slots = %+v, want free 2", r.Slots)
		}
	})
	t.Run("waiting が limit を超えても free は limit から working を引いた数", func(t *testing.T) {
		f := newFake(t, 2)
		waitingOn(f, "S-0001")
		waitingOn(f, "S-0002")
		waitingOn(f, "S-0003")
		f.issue("S-0004", "doing", "profile: claude")
		r := f.read()
		if r.Slots != (Slots{Limit: 2, Working: 1, Waiting: 3, Free: 1}) {
			t.Fatalf("slots = %+v, want free 1", r.Slots)
		}
	})
	t.Run("working が limit を超えても free は 0 より小さくならない", func(t *testing.T) {
		f := newFake(t, 2)
		for _, id := range []string{"S-0001", "S-0002", "S-0003"} {
			f.issue(id, "doing", "profile: claude")
		}
		r := f.read()
		if r.Slots != (Slots{Limit: 2, Working: 3, Waiting: 0, Free: 0}) {
			t.Fatalf("slots = %+v", r.Slots)
		}
	})
	t.Run("parallel が無ければ limit は 2", func(t *testing.T) {
		f := newFake(t, 0)
		f.issue("S-0001", "doing", "profile: claude")
		r := f.read()
		if r.Slots != (Slots{Limit: 2, Working: 1, Waiting: 0, Free: 1}) {
			t.Fatalf("slots = %+v", r.Slots)
		}
	})
	t.Run("project.json に chief_of_staff が無くても limit は 2", func(t *testing.T) {
		f := newFake(t, 0)
		f.write("project.json", `{"version": 1, "project": {"title": "Sample", "prefix": "S"}, "repos": []}`)
		r := f.read()
		if r.Slots.Limit != 2 {
			t.Fatalf("slots = %+v", r.Slots)
		}
	})
}

// 受け入れ条件 6: 課題 500 件の kanban で 1 秒以内に返る。GitHub も git も呼ばない（偽の gh・git を PATH に置き、呼ばれたら印を残す）。
func TestFastAndOffline(t *testing.T) {
	f := newFake(t, 4)
	for i := 1; i <= 500; i++ {
		id := fmt.Sprintf("S-%04d", i)
		switch i % 5 {
		case 0:
			f.issue(id, "done")
		case 1:
			f.issue(id, "review", "profile: claude", "merge: person", fmt.Sprintf("after: [S-%04d]", max(i-1, 1)))
			f.report(id)
			f.gate(id, head, "2026-11-21T03:10:00Z", "approve", false)
			f.row("2026-11-21T03:00:00Z", "terminal:t9", id, `{"status":"review"}`)
		case 2:
			f.issue(id, "doing", "profile: claude")
			f.questions(id, q(1, "users", "open", "2026-11-21T04:00:00Z"))
		case 3:
			f.issue(id, "todo", "who: person")
		default:
			f.issue(id, "todo", fmt.Sprintf("after: [S-%04d]", i-1))
		}
	}
	f.write("kanban/log.jsonl", ledgertest.Log(t, f.log...))
	bin := t.TempDir()
	mark := filepath.Join(t.TempDir(), "called")
	for _, name := range []string{"gh", "git"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho \"$0 $*\" >>"+mark+"\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("KANBAN_ROOT", f.root)
	var out, errb bytes.Buffer
	start := time.Now()
	code := Main([]string{"--json"}, nil, &out, &errb)
	took := time.Since(start)
	if code != 0 {
		t.Fatalf("andon waiting list --json: 終了コード %d %s", code, errb.String())
	}
	if took > time.Second {
		t.Errorf("課題 500 件で %v かかった（1 秒以内）", took)
	}
	if b, err := os.ReadFile(mark); err == nil {
		t.Errorf("gh か git を呼んだ:\n%s", b)
	}
	var r Result
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || len(r.Items) != 300 {
		t.Fatalf("items = %d（%v）, want 300（merge 100・decision 100・task 100）", len(r.Items), err)
	}
	t.Logf("課題 500 件を %v で数えた", took)
}

// 人が読む出力は枠の行と、行ごとの種類・課題・後ろで待つ数を出す。
func TestText(t *testing.T) {
	f := newFake(t, 4)
	f.issue("S-0001", "todo", "who: person", "only_owner: ホストで image を焼き直す")
	f.issue("S-0002", "todo", "after: [S-0001]")
	f.issue("S-0003", "todo", "who: person")
	out := Text(f.read())
	for _, s := range []string{"sample-site の枠: 上限 4、動いている 0、オーナー待ち 0、空き 4", "手作業 S-0001（タイトル S-0001）", "後ろで 1 件が待つ（S-0002）",
		"理由: ホストで image を焼き直す",
		"判断 S-0003（タイトル S-0003）。2026-11-21T01:00:00Z から。理由: オーナーに聞く問いが置かれていない",
		`直す: 判断なら andon issue ask S-0003 -、手作業なら kanban set S-0003 only_owner="<理由>"`} {
		if !strings.Contains(out, s) {
			t.Errorf("出力に %q が無い:\n%s", s, out)
		}
	}
}

// 履歴（log.jsonl）が無い・読めないと、approve で止まった PR を動いている仕事に数えてしまうので、数えずに誤りを返す。
// 課題の無い kanban の、まだ無い log.jsonl は空の履歴として読む。
func TestLogUnreadable(t *testing.T) {
	setup := func(t *testing.T) *fake {
		f := newFake(t, 4)
		f.issue("S-0001", "review", "profile: claude", "merge: person")
		f.report("S-0001")
		f.gate("S-0001", head, "2026-11-21T03:10:00Z", "approve", false)
		return f
	}
	t.Run("無い", func(t *testing.T) {
		f := setup(t)
		if _, _, err := Read(f.root, now); err == nil || !strings.Contains(err.Error(), "kanban の履歴が読めない") {
			t.Fatalf("log.jsonl が無いのに err = %v", err)
		}
	})
	t.Run("読めない", func(t *testing.T) {
		f := setup(t)
		if err := os.MkdirAll(filepath.Join(f.root, "kanban", "log.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Read(f.root, now); err == nil || !strings.Contains(err.Error(), "kanban の履歴が読めない") {
			t.Fatalf("log.jsonl が読めないのに err = %v", err)
		}
	})
	t.Run("同じ課題で履歴があれば merge に数える", func(t *testing.T) {
		f := setup(t)
		f.row("2026-11-21T03:00:00Z", "terminal:t9", "S-0001", `{"status":"review"}`)
		want(t, f.read(), "S-0001=merge")
	})
	t.Run("課題の無い kanban は履歴が無くても数える", func(t *testing.T) {
		f := newFake(t, 4)
		r, _, err := Read(f.root, now)
		if err != nil || len(r.Items) != 0 || r.Slots.Free != 4 {
			t.Fatalf("Read = %+v, %v", r, err)
		}
	})
}

// fakeKanban は kanban の CLI の代わりに、受けた引数と KANBAN_ROOT を1行ずつ calls に書く偽を PATH に置き、calls のパスを返す。
func fakeKanban(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	body := "#!/bin/sh\nprintf '%s|' \"$KANBAN_ROOT\" \"$@\" >>\"" + calls + "\"\necho >>\"" + calls + "\"\n"
	if err := os.WriteFile(filepath.Join(bin, "kanban"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return calls
}

// andon waiting answer は、開いている判断の問いに選んだ選択肢の label を kanban answer で書き、
// gate の問い・irreversible・答え済み・選択肢の外の番号・問いの JSON の無い問い・端末の中を断る（ADR-0042 受け入れ条件 14）。
func TestAnswer(t *testing.T) {
	f := newFake(t, 0)
	f.issue("S-0030", "doing", "profile: claude")
	f.questions("S-0030",
		q(1, "users", "open", "2026-11-21T02:00:00Z"),
		q(2, "line", "open", "2026-11-21T02:00:00Z"),
		q(3, "irreversible", "open", "2026-11-21T02:00:00Z"),
		q(4, "users", "answered", "2026-11-21T02:00:00Z"),
		q(5, "business", "open", "2026-11-21T02:00:00Z"))
	f.ask("S-0030", 1, `{"kind": "users", "question": "書き出しは CSV だけにするか", "options": [{"label": "CSV だけ", "pick": true}, {"label": "Excel も"}], "from": "issue"}`)
	f.gateAsk("S-0030", 2, head)
	f.ask("S-0030", 3, `{"kind": "irreversible", "question": "本番の表を消すか", "options": [{"label": "消す", "pick": true}, {"label": "残す"}], "from": "issue"}`)
	f.ask("S-0030", 4, `{"kind": "users", "question": "もう答えた", "options": [{"label": "はい", "pick": true}, {"label": "いいえ"}], "from": "issue"}`)
	// 問い 5 は問いの JSON を持たない
	qpath := filepath.Join(f.root, "kanban/issues/S-0030/questions.yaml")
	before, err := os.ReadFile(qpath)
	if err != nil {
		t.Fatal(err)
	}
	calls := fakeKanban(t)
	run := func(term string, args ...string) (int, string, string) {
		t.Setenv("HC_TERMINAL_ID", term)
		t.Setenv("KANBAN_ROOT", f.root)
		var out, errb bytes.Buffer
		code := Answer(args, &out, &errb)
		return code, out.String(), errb.String()
	}

	for _, c := range []struct {
		name, term, ref, option, want string
	}{
		{"gate の問い", "", "S-0030#2", "1", "gate の問い"},
		{"irreversible の問い", "", "S-0030#3", "1", "irreversible"},
		{"答え済みの問い", "", "S-0030#4", "1", "開いていない（answered）"},
		{"選択肢の外の番号", "", "S-0030#1", "3", "1 から 2"},
		{"問いの JSON が無い問い", "", "S-0030#5", "1", "問いの JSON"},
		{"端末の中", "t7", "S-0030#1", "1", "端末の中（t7）"},
	} {
		code, out, errs := run(c.term, c.ref, "--option", c.option)
		if code != 1 || out != "" || !strings.Contains(errs, c.want) {
			t.Errorf("%s: code %d, stdout %q, stderr %q（1 と %q を含む理由で断るはず）", c.name, code, out, errs, c.want)
		}
		if b, _ := os.ReadFile(calls); len(b) > 0 {
			t.Fatalf("%s: 断ったのに kanban を打った: %q", c.name, b)
		}
		if after, _ := os.ReadFile(qpath); !bytes.Equal(after, before) {
			t.Fatalf("%s: 断ったのに questions.yaml が変わった", c.name)
		}
	}
	if code, _, errs := run("", "S-0030#1"); code != 2 || !strings.Contains(errs, "--option") {
		t.Errorf("--option の無い呼び出し: code %d, stderr %q（使い方で 2 のはず）", code, errs)
	}

	code, out, errs := run("", "S-30#1", "--option", "1")
	if code != 0 || !strings.Contains(out, "S-0030#1 に「CSV だけ」と答えた") {
		t.Fatalf("開いている判断の問い: code %d, stdout %q, stderr %q", code, out, errs)
	}
	b, _ := os.ReadFile(calls)
	if got, want := strings.TrimSpace(string(b)), f.root+"|answer|--decided-by|owner|--|S-0030#1|CSV だけ|"; got != want {
		t.Errorf("kanban の呼び出し = %q, want %q（書くのは kanban answer だけで、答えは選んだ選択肢の label、印は owner）", got, want)
	}
}

// andon waiting answer が本物の kanban の CLI で書いた答えに、decidedBy: owner が付く。選択肢の label が -- で始まっても、
// 旗に読まれずに答えになる（ADR-0049 受け入れ条件 2）。
func TestAnswerMarksOwner(t *testing.T) {
	f := newFake(t, 0)
	f.issue("S-0031", "doing", "profile: claude")
	f.questions("S-0031", q(1, "users", "open", "2026-11-21T02:00:00Z"), q(2, "business", "open", "2026-11-21T02:00:00Z"))
	f.ask("S-0031", 1, `{"kind": "users", "question": "書き出しは CSV だけにするか", "options": [{"label": "CSV だけ", "pick": true}, {"label": "Excel も"}], "from": "issue"}`)
	f.ask("S-0031", 2, `{"kind": "business", "question": "旗の形の案", "options": [{"label": "--force で進める", "pick": true}, {"label": "止める"}], "from": "issue"}`)
	t.Setenv("PATH", ledgertest.Kanban(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("KANBAN_ROOT", f.root)
	for _, ref := range []string{"S-0031#1", "S-0031#2"} {
		var out, errb bytes.Buffer
		if code := Answer([]string{ref, "--option", "1"}, &out, &errb); code != 0 {
			t.Fatalf("%s: code %d, stdout %q, stderr %q", ref, code, out.String(), errb.String())
		}
	}
	b, err := os.ReadFile(filepath.Join(f.root, "kanban/issues/S-0031/questions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"answer: CSV だけ", "answer: --force で進める", "status: answered"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("questions.yaml に %q が無い:\n%s", want, b)
		}
	}
	if got := strings.Count(string(b), "decidedBy: owner"); got != 2 {
		t.Errorf("decidedBy: owner が %d 件（2 件のはず）:\n%s", got, b)
	}
}

// ADR-0067 決めたこと 4・6・受け入れ条件 7 の後半: 積める課題（queued の担当の課題で、待つ相手がちょうど 1 つ残り、その前の課題が
// 同じ repo の担当の課題で review にいて、止められておらず、今の head に今の review の回の gate の記録があり、判定が approve・
// needs_human・behind で、not_before の日が来ている）を stackable に出す。条件を 1 つずつ欠いた課題は出さず、StackOf が理由を返す。
func TestStackable(t *testing.T) {
	const repo = "repo: github.com/example/sample-site"
	prev := func(f *fake, id, decision, gateAt string, keys ...string) {
		f.issue(id, "review", append([]string{"profile: claude", "merge: person", repo}, keys...)...)
		f.report(id)
		f.gate(id, head, gateAt, decision, false)
		f.row("2026-11-21T03:00:00Z", "terminal:t9", id, `{"status":"review"}`)
	}
	next := func(f *fake, id string, keys ...string) {
		f.issue(id, "queued", append([]string{"profile: claude", repo}, keys...)...)
	}
	cases := []struct {
		name string
		set  func(f *fake)
		why  string // 空なら積める
	}{
		{"approve の上に積める", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z")
			next(f, "S-0002", "after: [S-0001]")
		}, ""},
		{"needs_human の上に積める", func(f *fake) {
			prev(f, "S-0001", "needs_human", "2026-11-21T03:10:00Z")
			next(f, "S-0002", "after: [S-0001]")
		}, ""},
		{"behind の上に積める（3 つ目）", func(f *fake) {
			prev(f, "S-0001", "behind", "2026-11-21T03:10:00Z")
			next(f, "S-0002", "after: [S-0001]")
		}, ""},
		{"済んだ相手は数えない", func(f *fake) {
			f.issue("S-0009", "done")
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z")
			next(f, "S-0002", "after: [S-0009, S-0001]")
		}, ""},
		{"待つ相手が 2 つ残る", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z")
			f.issue("S-0003", "doing", "profile: claude", repo)
			next(f, "S-0002", "after: [S-0001, S-0003]")
		}, "待つ相手が 2 つ残る"},
		{"前の課題が doing", func(f *fake) {
			f.issue("S-0001", "doing", "profile: claude", repo)
			next(f, "S-0002", "after: [S-0001]")
		}, "前の課題 S-0001 が review でない（doing）"},
		{"前の課題が止められている", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z", "hold: S-0010")
			f.row("2026-11-21T05:00:00Z", "terminal:t1", "S-0001", `{"hold":"S-0010"}`)
			next(f, "S-0002", "after: [S-0001]")
		}, "前の課題 S-0001 が止められている"},
		{"今の回の gate の記録が無い（前の回の記録だけ）", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T02:00:00Z")
			next(f, "S-0002", "after: [S-0001]")
		}, "今の review の回の gate の記録が無い"},
		{"gate の判定が fix", func(f *fake) { prev(f, "S-0001", "fix", "2026-11-21T03:10:00Z"); next(f, "S-0002", "after: [S-0001]") }, "判定が fix"},
		{"dispatcher がもうマージした", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z")
			f.gate("S-0001", head, "2026-11-21T03:10:00Z", "approve", true)
			next(f, "S-0002", "after: [S-0001]")
		}, "もうマージした"},
		{"repo が違う", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z")
			f.issue("S-0002", "queued", "profile: claude", "repo: github.com/example/other", "after: [S-0001]")
		}, "repo（github.com/example/sample-site）が S-0002 の repo（github.com/example/other）と違う"},
		{"not_before の日が来ていない", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z")
			next(f, "S-0002", "after: [S-0001]", "not_before: \"2026-11-22\"")
		}, "not_before（2026-11-22）がまだ来ていない"},
		{"前の課題が Chief Engineer の課題", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z")
			f.issue("S-0001", "review", "profile: chief-engineer", repo)
			next(f, "S-0002", "after: [S-0001]")
		}, "担当の課題でない"},
		{"todo の課題は積まない", func(f *fake) {
			prev(f, "S-0001", "approve", "2026-11-21T03:10:00Z")
			f.issue("S-0002", "todo", "profile: claude", repo, "after: [S-0001]")
		}, "積めるのは queued の課題だけ"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t, 2)
			c.set(f)
			r := f.read()
			onto, why, err := StackOf(f.root, "S-0002", now)
			if err != nil {
				t.Fatal(err)
			}
			if c.why == "" {
				if !slices.Equal(r.Stackable, []Stack{{ID: "S-0002", On: "S-0001"}}) || why != "" || onto != (Onto{On: "S-0001", PR: pr, Head: head}) {
					t.Fatalf("積めない: stackable %v・理由 %q・%+v", r.Stackable, why, onto)
				}
				return
			}
			if len(r.Stackable) != 0 || !strings.Contains(why, c.why) {
				t.Fatalf("stackable %v・理由 %q（%q を含むはず）", r.Stackable, why, c.why)
			}
		})
	}
	f := newFake(t, 2)
	if r := f.read(); r.Stackable == nil || len(r.Stackable) != 0 {
		t.Errorf("積める課題が無いときに空の並びでない: %#v", r.Stackable)
	}
}
