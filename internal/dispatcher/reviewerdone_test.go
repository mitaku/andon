package dispatcher

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"andon/internal/ledger"
)

// 報告を返したレビュアーの片付け（dispatcher.md §2.18・§7.2 #35）。

func TestReturnedAt(t *testing.T) {
	at := "2026-12-11T10:34:00Z"
	want, _ := time.Parse(time.RFC3339, at)
	cases := []struct {
		name string
		rows []ledger.Row
		ok   bool
	}{
		{"最後が review", []ledger.Row{
			{At: "2026-12-11T10:18:00Z", ID: "S-1-r1", Change: map[string]any{"status": "doing"}},
			{At: at, ID: "S-1-r1", Change: map[string]any{"status": "review"}},
			{At: "2026-12-11T10:40:00Z", ID: "S-1-r1", Change: map[string]any{"report": "write"}},
			{At: "2026-12-11T10:41:00Z", ID: "S-1", Change: map[string]any{"status": "doing"}},
		}, true},
		{"返したあと doing に戻った", []ledger.Row{
			{At: at, ID: "S-1-r1", Change: map[string]any{"status": "review"}},
			{At: "2026-12-11T10:38:00Z", ID: "S-1-r1", Change: map[string]any{"status": "doing"}},
		}, false},
		{"status の行が無い", []ledger.Row{{At: at, ID: "S-1-r1", Change: map[string]any{"report": "write"}}}, false},
		{"時刻が読めない", []ledger.Row{{At: "昨日", ID: "S-1-r1", Change: map[string]any{"status": "review"}}}, false},
	}
	for _, c := range cases {
		got, ok := ReturnedAt(c.rows, "S-1-r1")
		if ok != c.ok || (ok && !got.Equal(want)) {
			t.Errorf("%s: ReturnedAt = %v, %v（want %v, %v）", c.name, got, ok, want, c.ok)
		}
	}
}

func TestReviewerClosable(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	long, short := now.Add(-reviewerLinger), now.Add(-reviewerLinger+time.Second)
	cases := []struct {
		name     string
		status   string
		returned time.Time
		ok       bool
		s        Seen
		want     bool
	}{
		{"返して間がたち idle", "review", long, true, Seen{Status: "idle"}, true},
		{"返して間がたち done", "review", long, true, Seen{Status: "done"}, true},
		{"返して間がたち端末が無い", "review", long, true, Seen{Gone: true}, true},
		{"返した直後", "review", short, true, Seen{Status: "idle"}, false},
		{"返したあとの hc send の途中", "review", long, true, Seen{Status: "working"}, false},
		{"止まっている", "review", long, true, Seen{Status: "blocked"}, false},
		{"エラーで止まった", "review", long, true, Seen{Status: "error"}, false},
		{"状態を報告しない", "review", long, true, Seen{}, false},
		{"まだ働いている", "doing", long, true, Seen{Status: "idle"}, false},
		{"返した時刻が読めない", "review", long, false, Seen{Status: "idle"}, false},
	}
	for _, c := range cases {
		if got := ReviewerClosable(c.status, c.returned, c.ok, c.s, now); got != c.want {
			t.Errorf("%s: ReviewerClosable = %v（want %v）", c.name, got, c.want)
		}
	}
}

const closeHc = `#!/usr/bin/env bash
d=$FAKE_HC
case $1 in
  get) echo "$2" >>"$d/hc-get"; [ -e "$d/$2.json" ] || { echo '{"error":{"kind":"not_found"}}' >&2; exit 3; }; cat "$d/$2.json" ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

const closeKanban = `#!/usr/bin/env bash
case $1 in
  list) cat "$FAKE_HC/list.json" ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

const closeAndon = `#!/usr/bin/env bash
d=$FAKE_HC
echo "$*" >>"$d/andon"
[ ! -e "$d/finish-rc" ] || { echo "lock を取れない" >&2; exit "$(cat "$d/finish-rc")"; }
echo "andon issue: $3 を片付けた（done）。"
`

func TestCloseReturned(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	root := filepath.Join(d, "projects", "sample-site")
	for _, dir := range []string{bin, root} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"hc": closeHc, "andon": closeAndon, "kanban": closeKanban} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_HC", d)
	put := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	term := func(addr, status string) {
		put(addr+".json", `{"state":"live","status":{"state":"`+status+`"},"status_ms":1,"turn":1,"labels":{},"argv":["codex"]}`)
	}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	ago := func(m int) string { return now.Add(-time.Duration(m) * time.Minute).Format(time.RFC3339) }
	rev := func(id, status, agent string) ledger.Issue {
		// 元の課題を回ごとに分ける（同じ元の課題の兄弟の順は TestLatestReturned が見る）
		return ledger.Issue{"id": id, "parent": "P-" + id, "profile": "codex-review", "status": status, "agent": agent}
	}
	var log bytes.Buffer
	p := &project{c: &Dispatcher{Log: &log, Andon: filepath.Join(bin, "andon")}, l: ledger.At(root), st: &State{}}
	p.tasks = []ledger.Issue{
		{"id": "S-1", "profile": "claude", "status": "review", "agent": "t1"},
		rev("S-1-r1", "review", "t11"),                                        // 返して 11 分、idle → 片付ける
		rev("S-1-r2", "review", "t12"),                                        // 返して 5 分 → 待つ
		rev("S-1-r3", "review", "t13"),                                        // 返して 11 分、working（担当への hc send の途中）→ 待つ
		rev("S-1-r4", "review", "t14"),                                        // 返して 11 分、端末が無い → 片付ける
		rev("S-1-r5", "doing", "t15"),                                         // まだ見ている
		rev("S-1-r6", "review", "t16"),                                        // 返したが doing に戻り、また返して 2 分 → 待つ
		{"id": "S-2", "profile": "claude", "status": "review", "agent": "t2"}, // 担当の課題は片付けない
		// 前の回を片付けないうちに後の回が返した: 前の回は片付けない（照合の順を変えない）。後の回は返して 5 分なので待つ
		{"id": "S-7-r1", "parent": "S-7", "profile": "codex-review", "status": "review", "agent": "t71", "updated": ago(20)},
		{"id": "S-7-r2", "parent": "S-7", "profile": "codex-review", "status": "review", "agent": "t72", "updated": ago(5)},
		rev("S-8-r1", "review", "t81"), // 写しは review だが、読み直すと doing に戻っている → 片付けない
		{"id": "S-9-r1", "parent": "S-9", "profile": "codex-review", "status": "review", "agent": "t91", "updated": ago(20)},
		{"id": "S-9-r2", "parent": "S-9", "profile": "codex-review", "status": "doing", "agent": "t92", "updated": ago(15)}, // 読み直すと返している
		rev("S-10-r1", "review", ""), // agent が書かれていない: 端末を確かめられないので片付けない
	}
	fresh := make([]ledger.Issue, 0, len(p.tasks))
	for _, x := range p.tasks {
		y := ledger.Issue{}
		for k, v := range x {
			y[k] = v
		}
		switch y.Str("id") {
		case "S-8-r1":
			y["status"] = "doing"
		case "S-9-r2":
			y["status"], y["updated"] = "review", ago(1)
		}
		fresh = append(fresh, y)
	}
	b, _ := json.Marshal(fresh)
	put("list.json", string(b))
	for _, a := range []string{"t1", "t11", "t12", "t15", "t16", "t2", "t71", "t72", "t81", "t91", "t92"} {
		term(a, "idle")
	}
	term("t13", "working")
	row := func(m int, id, status string) ledger.Row {
		return ledger.Row{At: ago(m), ID: id, Change: map[string]any{"status": status}}
	}
	p.rows = []ledger.Row{
		row(30, "S-1", "review"),
		row(11, "S-1-r1", "review"),
		row(5, "S-1-r2", "review"),
		row(11, "S-1-r3", "review"),
		row(11, "S-1-r4", "review"),
		row(11, "S-1-r6", "review"),
		row(9, "S-1-r6", "doing"),
		row(2, "S-1-r6", "review"),
		row(30, "S-2", "review"),
		row(20, "S-7-r1", "review"),
		row(5, "S-7-r2", "review"),
		row(11, "S-8-r1", "review"),
		row(11, "S-9-r1", "review"),
		row(11, "S-10-r1", "review"),
	}
	called := func() []string {
		t.Helper()
		b, _ := os.ReadFile(filepath.Join(d, "andon"))
		os.Remove(filepath.Join(d, "andon"))
		if s := strings.TrimSpace(string(b)); s != "" {
			return strings.Split(s, "\n")
		}
		return nil
	}

	p.closeReturned(now)
	if got, want := called(), []string{"issue finish S-1-r1", "issue finish S-1-r4"}; !slices.Equal(got, want) {
		t.Fatalf("打った andon = %q（want %q）\nlog:\n%s", got, want, log.String())
	}
	// 片付けない課題の端末を見に行かない（前の回で最後でない S-7-r1・agent の無い S-10-r1・返して間の無い S-1-r2）
	gets, _ := os.ReadFile(filepath.Join(d, "hc-get"))
	for _, a := range []string{"t12", "t71"} {
		if slices.Contains(strings.Fields(string(gets)), a) {
			t.Errorf("片付けない課題の端末 %s に hc get を打った: %q", a, gets)
		}
	}

	// log.jsonl を読み切れなかった巡は片付けない（最後の review の行を取りこぼして、返し直した時刻より前から数えうる）
	p.rowsErr = errors.New("読めない行を飛ばした")
	p.closeReturned(now)
	if got := called(); got != nil {
		t.Fatalf("log.jsonl を読み切れない巡で打った andon = %q", got)
	}
	p.rowsErr = nil

	// 読み直しの変種: 課題の一覧を読み直せない巡と、読み直すと元の課題の finish が先に片付けていた（done）巡は打たない
	list, _ := os.ReadFile(filepath.Join(d, "list.json"))
	put("list.json", "壊れた一覧")
	p.closeReturned(now)
	if got := called(); got != nil {
		t.Fatalf("課題の一覧を読み直せない巡で打った andon = %q", got)
	}
	put("list.json", strings.ReplaceAll(string(list), `"status":"review"`, `"status":"done"`))
	p.closeReturned(now)
	if got := called(); got != nil {
		t.Fatalf("読み直すと done の課題に打った andon = %q", got)
	}
	put("list.json", string(list))

	// 片付けられなければログに 1 行で、同じ理由は繰り返さない。次の巡で打ち直す
	put("finish-rc", "1")
	log.Reset()
	p.closeReturned(now)
	p.closeReturned(now)
	if got := called(); len(got) != 4 {
		t.Fatalf("2 巡で打った andon = %q（同じ 2 件を巡ごとに打ち直す）", got)
	}
	if n := strings.Count(log.String(), "片付けられない"); n != 2 {
		t.Fatalf("片付けられないログ = %d 行（want 課題ごとに 1 行）\n%s", n, log.String())
	}
}

// 同じ元の課題の返したレビュアーのうち、最後に終わったもの（照合が読むもの）だけを片付ける。前の回を後から片付けると、
// kanban done が updated を書き換え、照合が前の回の古いレビューを最後と読む。
func TestLatestReturned(t *testing.T) {
	r := func(id, status, updated string) ledger.Issue {
		return ledger.Issue{"id": id, "parent": "S-1", "profile": "codex-review", "status": status, "updated": updated}
	}
	r1 := r("S-1-r1", "review", "2026-12-11T10:34:00Z")
	cases := []struct {
		name  string
		tasks []ledger.Issue
		want  bool
	}{
		{"ひとりだけ", []ledger.Issue{r1}, true},
		{"後の回が見ている", []ledger.Issue{r1, r("S-1-r2", "doing", "2026-12-11T10:50:00Z")}, true},
		{"後の回が返した", []ledger.Issue{r1, r("S-1-r2", "review", "2026-12-11T10:40:00Z")}, false},
		{"後の回を片付けた", []ledger.Issue{r1, r("S-1-r2", "done", "2026-12-11T10:50:00Z")}, false},
		{"前の回のほうが後に終わった", []ledger.Issue{r1, r("S-1-r0", "done", "2026-12-11T10:00:00Z")}, true},
		{"同じ時刻なら id の後", []ledger.Issue{r1, r("S-1-r2", "review", "2026-12-11T10:34:00Z")}, false},
		{"ほかの元の課題のレビュアー", []ledger.Issue{r1, {"id": "S-2-r1", "parent": "S-2", "profile": "codex-review", "status": "review", "updated": "2026-12-11T11:00:00Z"}}, true},
		{"前の回が返したまま残っている", []ledger.Issue{r1, r("S-1-r0", "review", "2026-12-11T10:00:00Z")}, false},
		{"照合に数えない同じブランドの後の子（守る側に倒す）", []ledger.Issue{r1, {"id": "S-1-r2", "parent": "S-1", "profile": "claude-review", "status": "review", "updated": "2026-12-11T10:40:00Z"}}, false},
		{"レビュアーでない子", []ledger.Issue{r1, {"id": "S-9", "parent": "S-1", "profile": "claude", "status": "review", "updated": "2026-12-11T11:00:00Z"}}, true},
	}
	for _, c := range cases {
		if got := LatestReturned(c.tasks, r1); got != c.want {
			t.Errorf("%s: LatestReturned = %v（want %v）", c.name, got, c.want)
		}
	}
}
