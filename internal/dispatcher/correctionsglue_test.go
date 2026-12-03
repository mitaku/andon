package dispatcher

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"andon/internal/ledger"
	"andon/internal/ledger/ledgertest"
)

func gluedProject(t *testing.T, log *strings.Builder) *project {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	l := ledger.At(t.TempDir())
	l.Slug = "demo"
	os.MkdirAll(l.Dir, 0o755)
	os.WriteFile(filepath.Join(l.Dir, "config.yaml"), []byte("version: 3\nchief_of_staff: t5\nrepos: [github.com/example/app]\n"), 0o644)
	return &project{c: &Dispatcher{Log: log}, l: l, st: &State{Reviewers: map[string]Reviewer{}, Pending: []Notification{}}}
}

func writeLib(t *testing.T, p *project, id, name, body string) {
	t.Helper()
	path := filepath.Join(p.l.Library(id), name)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCorrectionsWritesOncePerDone(t *testing.T) {
	a, f := strings.Repeat("a", 40), strings.Repeat("f", 40)
	tools := newScripted(t, "kanban", "gh")
	var log strings.Builder
	p := gluedProject(t, &log)
	pr := `{"state":"MERGED","commits":[{"oid":"` + a + `","messageHeadline":"docs/a.md"}%s],` +
		`"comments":[{"author":{"login":"plant-bot"},"body":"andon gate: **approve**（commit x）","createdAt":"2026-11-09T00:00:00Z"}],"reviews":[]}`
	for _, c := range []struct{ id, n, extra string }{{"D-0001", "7", ""}, {"D-0002", "9", `,{"oid":"` + f + `","messageHeadline":"オーナーが直した"}`}} {
		writeLib(t, p, c.id, "report.json", `{"commit":"`+a+`","pr":"https://github.com/example/app/pull/`+c.n+`"}`)
		tools.reply("kanban show "+c.id+" --json", `{"issue":{"id":"`+c.id+`","status":"done","profile":"claude"},"questions":[]}`)
		tools.reply("gh pr view "+c.n+" --repo example/app --json state,commits,comments,reviews", strings.Replace(pr, "%s", c.extra, 1))
		tools.reply("gh api --paginate --slurp repos/example/app/pulls/"+c.n+"/comments", `[[]]`)
	}
	tools.reply("gh api repos/example/app/commits/"+f, `{"files":[{"filename":"docs/b.md"}]}`)
	tools.reply("kanban show D-0001-r1 --json", `{"issue":{"id":"D-0001-r1","status":"done","profile":"codex-review","parent":"D-0001"},"questions":[]}`)
	for _, id := range []string{"D-0001", "D-0001-r1", "D-0002"} {
		p.st.Corrections.Add(id)
	}
	p.corrections()
	if p.st.Corrections != nil {
		t.Errorf("書いた課題が控えに残った: %v", p.st.Corrections)
	}
	read := func(id string) map[string]any {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(p.l.Library(id), "corrections.json"))
		if err != nil {
			t.Fatalf("%s に corrections.json を書いていない: %v", id, err)
		}
		var v map[string]any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	empty := read("D-0001")
	if at, _ := empty["at"].(string); !regexp.MustCompile(`^[0-9-]{10}T[0-9:]{8}Z$`).MatchString(at) || asJSON(t, empty["corrections"]) != `[]` {
		t.Errorf("手直しの無い課題に時刻つきの空の配列を書いていない（gate のコメントを数えた？）: %v", empty)
	}
	if got, want := asJSON(t, read("D-0002")["corrections"]), `[{"comments":[],"human_commits":[{"files":["docs/b.md"],"headline":"オーナーが直した","sha":"`+f+`"}],"kind":"pr"}]`; got != want {
		t.Errorf("担当の最後の報告より後の commit が、gh で読んだファイルつきの pr になっていない:\n got %s\nwant %s", got, want)
	}
	if _, err := os.Stat(filepath.Join(p.l.Library("D-0001-r1"), "corrections.json")); err == nil {
		t.Error("レビュアーの課題に corrections.json を書いた")
	}
	if !strings.Contains(log.String(), "D-0001 のオーナーの手直しを 0 件 corrections.json に書いた") {
		t.Errorf("書いたことがログに無い: %s", log.String())
	}
	before, _ := os.ReadFile(filepath.Join(p.l.Library("D-0002"), "corrections.json"))
	tools.calls()
	p.st.Corrections.Add("D-0002")
	p.corrections()
	after, _ := os.ReadFile(filepath.Join(p.l.Library("D-0002"), "corrections.json"))
	if string(before) != string(after) || p.st.Corrections != nil {
		t.Errorf("同じ done を2度拾って書き直した・控えに残した: %s", after)
	}
	if got := tools.calls(); len(got) != 0 {
		t.Errorf("もう書いた課題で kanban・gh を打った: %q", got)
	}
}

// correctionsOf は課題の corrections.json の corrections を JSON で返す。無ければテストを落とす。
func correctionsOf(t *testing.T, p *project, id string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p.l.Library(id), "corrections.json"))
	if err != nil {
		t.Fatalf("%s に corrections.json を書いていない: %v", id, err)
	}
	var v struct {
		Corrections json.RawMessage `json:"corrections"`
	}
	var c bytes.Buffer
	if err := json.Unmarshal(b, &v); err != nil || json.Compact(&c, v.Corrections) != nil {
		t.Fatalf("%s の corrections.json が読めない: %s", id, b)
	}
	return c.String()
}

// 問いの答えが推奨案と違えば、kanban show の問いと問いの JSON から answer を1件書く。PR の無い課題では gh を打たない。
func TestCorrectionsGlueAnswer(t *testing.T) {
	tools := newScripted(t, "kanban", "gh")
	var log strings.Builder
	p := gluedProject(t, &log)
	writeLib(t, p, "D-0011", "questions/1.json",
		`{"kind":"users","question":"書き出しは CSV だけか","options":[{"label":"CSV だけ","pick":true},{"label":"CSV と Excel"}],"from":"issue"}`)
	tools.reply("kanban show D-0011 --json", `{"issue":{"id":"D-0011","status":"done","profile":"claude"},`+
		`"questions":[{"n":1,"status":"received","answer":"CSV と Excel"}]}`)
	p.st.Corrections.Add("D-0011")
	p.corrections()
	if got, want := correctionsOf(t, p, "D-0011"), `[{"kind":"answer","question":1,"decision_kind":"users","recommended":"CSV だけ","picked":"CSV と Excel"}]`; got != want {
		t.Errorf("推奨と違う答えが answer の1件になっていない:\n got %s\nwant %s", got, want)
	}
	if calls := tools.calls(); hasCall(calls, "gh ") {
		t.Errorf("PR の無い課題で gh を打った: %q", calls)
	}
}

// インラインのレビューコメントだけの PR でも pr を1件書く（Bot のコメントは数えない。空の配列にしない）。
func TestCorrectionsGlueInline(t *testing.T) {
	sha := strings.Repeat("a", 40)
	tools := newScripted(t, "kanban", "gh")
	var log strings.Builder
	p := gluedProject(t, &log)
	writeLib(t, p, "D-0012", "report.json", `{"commit":"`+sha+`","pr":"https://github.com/example/app/pull/7"}`)
	tools.reply("kanban show D-0012 --json", `{"issue":{"id":"D-0012","status":"done","profile":"claude"},"questions":[]}`)
	tools.reply("gh pr view 7 --repo example/app --json state,commits,comments,reviews",
		`{"state":"MERGED","commits":[{"oid":"`+sha+`","messageHeadline":"docs/a.md"}],"comments":[],"reviews":[]}`)
	tools.reply("gh api --paginate --slurp repos/example/app/pulls/7/comments",
		`[[{"user":{"login":"o","type":"User"},"body":"ここは kanban の語にする","created_at":"2026-11-09T01:00:00Z","path":"docs/a.md","line":1},`+
			`{"user":{"login":"ci","type":"Bot"},"body":"lint","created_at":"2026-11-09T01:01:00Z","path":"docs/a.md","line":1}]]`)
	p.st.Corrections.Add("D-0012")
	p.corrections()
	if got, want := correctionsOf(t, p, "D-0012"), `[{"kind":"pr","comments":[{"author":"o","at":"2026-11-09T01:00:00Z","body":"ここは kanban の語にする","file":"docs/a.md","line":1}],"human_commits":[]}]`; got != want {
		t.Errorf("インラインのレビューコメントが pr の1件になっていない:\n got %s\nwant %s", got, want)
	}
}

// Chief of Staff が書いた must_fix 以上の指摘を waive してマージした PR は override を1件書く（must_fix より軽い waived は書かない）。
func TestCorrectionsGlueOverride(t *testing.T) {
	sha := strings.Repeat("a", 40)
	tools := newScripted(t, "kanban", "gh")
	var log strings.Builder
	p := gluedProject(t, &log)
	writeFile(t, filepath.Join(p.l.Dir, "log.jsonl"), ledgertest.Log(t,
		`{"at":"2026-11-09T00:00:00Z","by":"terminal:t5","id":"D-0013","change":{"title":"例外を足す","status":"todo","review":"on","must_fix":"major","merge":"person"}}`))
	writeLib(t, p, "D-0013", "report.json", `{"commit":"`+sha+`","pr":"https://github.com/example/app/pull/7","waived":[`+
		`{"severity":"major","file":"docs/a.md","line":1,"reason":"オーナーがこのままでよいと言った"},`+
		`{"severity":"minor","file":"docs/a.md","line":2,"reason":"軽い"}]}`)
	tools.reply("kanban show D-0013 --json", `{"issue":{"id":"D-0013","status":"done","profile":"claude","must_fix":"major"},"questions":[]}`)
	tools.reply("gh pr view 7 --repo example/app --json state,commits,comments,reviews",
		`{"state":"MERGED","commits":[{"oid":"`+sha+`","messageHeadline":"docs/a.md"}],"comments":[],"reviews":[]}`)
	tools.reply("gh api --paginate --slurp repos/example/app/pulls/7/comments", `[[]]`)
	p.st.Corrections.Add("D-0013")
	p.corrections()
	if got, want := correctionsOf(t, p, "D-0013"), `[{"kind":"override","finding":{"severity":"major","file":"docs/a.md","line":1},"reason":"オーナーがこのままでよいと言った"}]`; got != want {
		t.Errorf("must_fix 以上の waived が override の1件になっていない:\n got %s\nwant %s", got, want)
	}
}
