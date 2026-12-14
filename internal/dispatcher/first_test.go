package dispatcher

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/ledger"
	"andon/internal/spawn"
)

const firstHc = `#!/usr/bin/env bash
d=$FAKE_HC
case $1 in
  get)
    labels='{}'; [ -e "$d/unsent" ] && labels='{"first_message.sent":"false"}'
    fg=null; [ -e "$d/fg" ] && fg=$(cat "$d/fg")
    argv='["sh","-c","claude"]'; [ -e "$d/argv" ] && argv=$(cat "$d/argv")
    printf '{"state":"live","status":{"state":"%s"},"status_ms":%s,"turn":0,"labels":%s,"argv":%s,"foreground":%s}\n' "$(cat "$d/status" 2>/dev/null || echo idle)" "$(date +%s%3N)" "$labels" "$argv" "$fg" ;;
  send) printf 'send %s %s\n' "$2" "$(printf '%s' "$3" | tr '\n' '|')" >>"$d/log"
    [ -e "$d/send-hang" ] && exec sleep 30
    [ -e "$d/send-rc" ] && exit "$(cat "$d/send-rc")"; exit 0 ;;
  read) [ -e "$d/read-rc" ] && exit "$(cat "$d/read-rc")"
    if [ -e "$d/screen" ]; then cat "$d/screen"; else printf '────\n❯ \n────\n'; fi ;;
  keys) printf 'keys %s\n' "${*:2}" >>"$d/log"
    [ -e "$d/send-hang" ] && exec sleep 30
    [ -e "$d/send-rc" ] && exit "$(cat "$d/send-rc")"; exit 0 ;;
  label) printf 'label %s\n' "${*:2}" >>"$d/log"
    [ -e "$d/label-rc" ] && exit "$(cat "$d/label-rc")"; rm -f "$d/unsent" ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

type firstFixture struct {
	t   *testing.T
	d   string
	p   *project
	log bytes.Buffer
}

func newFirst(t *testing.T) *firstFixture {
	t.Helper()
	f := &firstFixture{t: t, d: t.TempDir()}
	bin := filepath.Join(f.d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte(firstHc), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_HC", f.d)
	t.Setenv("XDG_STATE_HOME", filepath.Join(f.d, "state"))
	t.Setenv("HOME", filepath.Join(f.d, "home"))
	t.Setenv("ANDON_WORKSPACE", filepath.Join(f.d, "ws"))
	t.Setenv("ANDON_HOME", filepath.Join(f.d, "package")) // 起動の記録の package 欄が読む置き場。セルの本物（/opt/andon）を読まない
	st := &State{Reviewers: map[string]Reviewer{}, Pending: []Notification{}}
	st.ensure()
	f.p = &project{c: &Dispatcher{Log: &f.log}, l: ledger.At(filepath.Join(f.d, "projects", "sample-site")), st: st,
		tasks: []ledger.Issue{{"id": "S-7", "status": "doing", "agent": "t42"}}}
	f.put("unsent", "")
	return f
}

func (f *firstFixture) put(name, body string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.d, name), []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *firstFixture) template(name, body string) {
	f.t.Helper()
	dir := filepath.Join(f.d, "home", ".config", "herdr-core", "templates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *firstFixture) rm(name string) { os.Remove(filepath.Join(f.d, name)) }

func (f *firstFixture) round() []string {
	f.t.Helper()
	f.rm("log")
	f.p.watch(time.Now(), "")
	b, _ := os.ReadFile(filepath.Join(f.d, "log"))
	if s := strings.TrimSpace(string(b)); s != "" {
		return strings.Split(s, "\n")
	}
	return nil
}

// 最初のメッセージの送り直し（ラベル first_message.sent）は、その場の再開を入れても変えない（ADR-0082 決めたこと 17）。
func TestFirstMessageResent(t *testing.T) {
	f := newFirst(t)
	brief := filepath.Join(f.d, "projects", "sample-site", "kanban", "issues", "S-7", "brief.md")
	send := "send t42 [dispatcher] 課題 `sample-site/S-7`。|依頼書は `" + brief + "`。"

	f.put("status", "blocked")
	if got := f.round(); got != nil {
		t.Fatalf("blocked なのに打った: %q", got)
	}
	f.put("status", "idle")
	f.put("send-rc", "1")
	if got := f.round(); len(got) != 1 || got[0] != send {
		t.Fatalf("1回目: %q", got)
	}
	if !strings.Contains(f.log.String(), "最初のメッセージを送れない（次の見回りで送り直す）") {
		t.Errorf("送れなかったことがログに無い: %s", f.log.String())
	}
	f.rm("send-rc")
	if got := f.round(); len(got) != 2 || got[0] != send || got[1] != "label t42 first_message.sent=" {
		t.Fatalf("2回目: %q", got)
	}
	if !strings.Contains(f.log.String(), "S-7 の担当 t42 に最初のメッセージを送った") {
		t.Errorf("送ったことがログに無い: %s", f.log.String())
	}
	if got := f.round(); got != nil {
		t.Fatalf("送ったあとにまた打った: %q", got)
	}
}

func TestFirstMessageResentWithBody(t *testing.T) {
	f := newFirst(t)
	f.template("claude", "---\nname: claude\ndescription: d\ncommand: claude\n---\n役目の1文目。\n役目の2文目。\n")
	f.p.tasks[0]["profile"] = "claude"
	brief := filepath.Join(f.d, "projects", "sample-site", "kanban", "issues", "S-7", "brief.md")
	want := "send t42 [dispatcher] 役目の1文目。|役目の2文目。||課題 `sample-site/S-7`。|依頼書は `" + brief + "`。"
	if got := f.round(); len(got) != 2 || got[0] != want || got[1] != "label t42 first_message.sent=" {
		t.Fatalf("本文つきで送っていない: %q", got)
	}

	f = newFirst(t)
	f.template("claude", "---\nname: claude\ndescription: d\ncommand: claude\n---\n役目の1文目。\n役目の2文目。\n")
	f.p.tasks[0]["profile"] = "claude"
	f.put("screen", "\n────\n❯ 役目の1文目。\n  役目の2文目。\n\n  課題 `sample-site/S-7`。\n────\n")
	if got := f.round(); len(got) != 2 || got[0] != "keys t42 enter" {
		t.Fatalf("残っている入力欄: %q", got)
	}
}

func TestFirstMessageNotTwice(t *testing.T) {
	f := newFirst(t)
	f.put("label-rc", "1")
	if got := f.round(); len(got) != 2 || !strings.HasPrefix(got[0], "send t42 ") {
		t.Fatalf("1回目: %q", got)
	}
	if !f.p.st.First["S-7|t42"] {
		t.Fatal("ラベルを外せなかったのに控えに送ったと持っていない")
	}
	if got := f.round(); len(got) != 1 || got[0] != "label t42 first_message.sent=" {
		t.Fatalf("2回目はラベルを外し直すだけのはず: %q", got)
	}
	f.rm("label-rc")
	if got := f.round(); len(got) != 1 || got[0] != "label t42 first_message.sent=" {
		t.Fatalf("3回目: %q", got)
	}
	if f.p.st.First["S-7|t42"] {
		t.Error("ラベルを外せたのに控えに残っている")
	}
	if got := f.round(); got != nil {
		t.Fatalf("片付いたあとに打った: %q", got)
	}
}

func TestFirstMessageSentByHand(t *testing.T) {
	f := newFirst(t)
	f.put("status", "working")
	if got := f.round(); len(got) != 1 || got[0] != "label t42 first_message.sent=" {
		t.Fatalf("動いている担当: %q", got)
	}
	f = newFirst(t)
	f.p.first = true
	if got := f.round(); got != nil {
		t.Fatalf("初めて見る kanban で打った: %q", got)
	}
	f = newFirst(t)
	f.rm("unsent")
	if got := f.round(); got != nil {
		t.Fatalf("ラベルの無い担当に打った: %q", got)
	}
}

func TestFirstMessageCrashBeforeUnlabel(t *testing.T) {
	f := newFirst(t)
	f.put("label-rc", "1")
	f.round()
	b, err := os.ReadFile(StatePath("sample-site"))
	if err != nil || !strings.Contains(string(b), `"S-7|t42": true`) {
		t.Fatalf("送る前に控えへ送りかけを保存していない: %v %s", err, b)
	}
	st, _, err := LoadState("sample-site")
	if err != nil {
		t.Fatal(err)
	}
	f.p.st = st
	f.rm("label-rc")
	if got := f.round(); len(got) != 1 || got[0] != "label t42 first_message.sent=" {
		t.Fatalf("再開後に送り直した: %q", got)
	}
}

func TestFirstMessageSendFailsThenCrash(t *testing.T) {
	f := newFirst(t)
	f.put("send-rc", "1")
	if got := f.round(); len(got) != 1 || !strings.HasPrefix(got[0], "send t42 ") {
		t.Fatalf("1回目: %q", got)
	}
	st, _, err := LoadState("sample-site")
	if err != nil {
		t.Fatal(err)
	}
	if st.First["S-7|t42"] {
		t.Fatal("送れなかったのに控えに送りかけが残っている")
	}
	f.p.st = st
	f.rm("send-rc")
	if got := f.round(); len(got) != 2 || !strings.HasPrefix(got[0], "send t42 ") || got[1] != "label t42 first_message.sent=" {
		t.Fatalf("再開後に送り直していない: %q", got)
	}
}

func TestFirstMessageReviewer(t *testing.T) {
	f := newFirst(t)
	f.p.tasks = []ledger.Issue{{"id": "S-8", "status": "doing", "agent": "t43", "parent": "S-7", "profile": "codex-review"}}
	brief := filepath.Join(f.d, "projects", "sample-site", "kanban", "issues", "S-8", "brief.md")
	send := "send t43 [dispatcher] 課題 `sample-site/S-8`。|依頼書は `" + brief + "`。|先に `" + filepath.Join(home(), "skills", "reviewer", "SKILL.md") + "` を読む。"
	if got := f.round(); len(got) != 2 || got[0] != send || got[1] != "label t43 first_message.sent=" {
		t.Fatalf("1回目: %q", got)
	}
	if !strings.Contains(f.log.String(), "S-8 の担当 t43 に最初のメッセージを送った") {
		t.Errorf("送ったことがログに無い: %s", f.log.String())
	}
	if got := f.round(); got != nil {
		t.Fatalf("送ったあとにまた打った: %q", got)
	}
}

func TestSeenBareShellIsGone(t *testing.T) {
	f := newFirst(t)
	f.put("argv", `["/bin/bash"]`)
	f.put("fg", `{"name":"bash","argv":["/bin/bash"]}`)
	if s, ok := f.p.seen("t42"); !ok || !s.Gone {
		t.Fatalf("中身がシェルの端末を生きているとみた: %+v %v", s, ok)
	}
	f.rm("argv")
	if s, ok := f.p.seen("t42"); !ok || s.Gone {
		t.Fatalf("top-level がエージェントの端末を終わったとみた: %+v %v", s, ok)
	}
	f.put("fg", `{"name":"sh","argv":["sh","-c","claude"]}`)
	if s, ok := f.p.seen("t42"); !ok || s.Gone {
		t.Fatalf("起動したエージェントを終わったとみた: %+v %v", s, ok)
	}
}

// 前に貼った最初のメッセージが入力欄に残っていれば、貼り直さず Enter だけ押す（ADR-0007 R6）。
func TestFirstMessageLeftInInput(t *testing.T) {
	f := newFirst(t)
	brief := filepath.Join(f.d, "projects", "sample-site", "kanban", "issues", "S-7", "brief.md")
	f.put("screen", "\n────\n❯ 課題 `sample-site/S-7`。\n  依頼書は `"+brief+"`。\n────\n  ? for shortcuts\n")
	if got := f.round(); len(got) != 2 || got[0] != "keys t42 enter" || got[1] != "label t42 first_message.sent=" {
		t.Fatalf("残っている入力欄: %q", got)
	}
	if !strings.Contains(f.log.String(), "Enter だけ押した") {
		t.Errorf("Enter だけ押したことがログに無い: %s", f.log.String())
	}
	if got := f.round(); got != nil {
		t.Fatalf("押したあとにまた打った: %q", got)
	}

	f = newFirst(t)
	brief = filepath.Join(f.d, "projects", "sample-site", "kanban", "issues", "S-7", "brief.md")
	f.put("screen", "\n────\n❯ [dispatcher] 課題 `sample-site/S-7`。\n  依頼書は `"+brief+"`。\n────\n")
	if got := f.round(); len(got) != 2 || got[0] != "keys t42 enter" {
		t.Fatalf("印つきで残っている入力欄: %q", got)
	}

	f = newFirst(t)
	f.put("screen", "────\n❯ Try \"fix lint errors\"\n────\n")
	if got := f.round(); len(got) != 2 || !strings.HasPrefix(got[0], "send t42 [dispatcher] 課題 ") {
		t.Fatalf("サジェストの入力欄: %q", got)
	}

	f = newFirst(t)
	f.put("screen", "❯ 課題 `sample-site/S-7`。\n\n⏺ 読む\n────\n❯ \n────\n")
	if got := f.round(); len(got) != 2 || !strings.HasPrefix(got[0], "send t42 [dispatcher] 課題 ") {
		t.Fatalf("入力欄が空: %q", got)
	}

	f = newFirst(t)
	f.p.tasks[0]["profile"] = "codex" // 入力欄の印はハーネスごと（Codex は ›。ADR-0070 決めたこと 16）
	f.put("screen", "› 課題 `sample-site/S-7`。\n  依頼書は `x`。\n")
	f.put("send-rc", "1")
	if got := f.round(); len(got) != 1 || got[0] != "keys t42 enter" {
		t.Fatalf("押せない: %q", got)
	}
	if f.p.st.First["S-7|t42"] {
		t.Error("押せなかったのに控えに送ったと持っている")
	}

	f = newFirst(t)
	f.put("read-rc", "1")
	if got := f.round(); got != nil {
		t.Fatalf("読めないのに打った: %q", got)
	}
	f.rm("read-rc")
	if got := f.round(); len(got) != 2 || !strings.HasPrefix(got[0], "send t42 ") {
		t.Fatalf("読めるようになったのに送らない: %q", got)
	}
}

func TestLeftInInput(t *testing.T) {
	first := "課題 `sample-site/S-7`。"
	claude, codex, agy := ledger.HarnessOf("claude"), ledger.HarnessOf("codex-review"), ledger.HarnessOf("agy-review")
	for _, c := range []struct {
		name, screen string
		h            ledger.Harness
		want         bool
	}{
		{"Claude Code の入力欄に残っている", "────\n❯ 課題 `sample-site/S-7`。\n  依頼書は `b`。\n────\n", claude, true},
		{"Codex の入力欄に残っている", "› 課題 `sample-site/S-7`。\n  依頼書は `b`。\n\n  ⏎ send\n", codex, true},
		{"空の入力欄", "────\n❯ \n────\n", claude, false},
		{"サジェスト", "────\n❯ Try \"refactor <filepath>\"\n────\n", claude, false},
		{"Codex のサジェスト", "› Improve documentation in @filename\n", codex, false},
		{"ほかの課題の文", "❯ 課題 `sample-site/S-70`。\n", claude, false},
		{"上に写しがあり入力欄は空", "❯ 課題 `sample-site/S-7`。\n⏺ ok\n❯ \n", claude, false},
		{"印の無い画面", "課題 `sample-site/S-7`。\n", claude, false},
		// agy 1.5.21 の画面（実測）: 入力欄は行の頭の >。空の入力欄には薄い字の案内が出る
		{"agy の入力欄に残っている", "──────\n> 課題 `sample-site/S-7`。\n  依頼書は `b`。\n──────\n? for shortcuts            Gemini 4 Neon · high\n", agy, true},
		{"agy の空の入力欄", "──────\n> Auto mode: edits & safe commands auto-approved (shift+tab to cycle)\n──────\n? for shortcuts\n", agy, false},
		{"agy の上に写しがあり入力欄は空", "> 課題 `sample-site/S-7`。\nok\n──────\n>\n──────\n? for shortcuts\n", agy, false},
		// 印はハーネスごと: ほかのハーネスの印の行は入力欄と読まない
		{"Claude Code の端末に Codex の印の行", "› 課題 `sample-site/S-7`。\n", claude, false},
		{"agy の端末に Claude Code の印の行", "❯ 課題 `sample-site/S-7`。\n", agy, false},
		{"印の無いハーネス", "❯ 課題 `sample-site/S-7`。\n", ledger.Harness{}, false},
	} {
		if got := LeftInInput(c.screen, first, c.h); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestReviewerFirstGuide(t *testing.T) {
	f := newFirst(t)
	ws := t.TempDir()
	t.Setenv("ANDON_WORKSPACE", ws)
	if m := f.p.reviewerFirst("S-8"); strings.Contains(m, spawn.GuideFile) {
		t.Errorf("ファイルが無いのに指している: %q", m)
	}
	os.WriteFile(filepath.Join(ws, spawn.GuideFile), []byte("x"), 0o644)
	if m := f.p.reviewerFirst("S-8"); !strings.Contains(m, filepath.Join(ws, spawn.GuideFile)) {
		t.Errorf("ファイルがあるのに指していない: %q", m)
	}
}

// dispatcher が送り直す最初のメッセージは、担当のときだけ、目録の Topics にページがあれば wiki の目録の行を持つ。
// レビュアーと Chief Engineer には、どちらのときも無い（ADR-0061 受け入れ条件 7）。
func TestFirstMessageResentWiki(t *testing.T) {
	for _, c := range []struct {
		name string
		task ledger.Issue
		want bool
	}{
		{"担当", ledger.Issue{"id": "S-7", "status": "doing", "agent": "t42", "profile": "claude"}, true},
		{"レビュアー", ledger.Issue{"id": "S-7", "status": "doing", "agent": "t42", "parent": "S-6", "profile": "codex-review"}, false},
		{"Chief Engineer", ledger.Issue{"id": "S-7", "status": "doing", "agent": "t42", "profile": "chief-engineer"}, false},
	} {
		for _, pages := range []bool{false, true} {
			f := newFirst(t)
			f.p.tasks = []ledger.Issue{c.task}
			ws := os.Getenv("ANDON_WORKSPACE")
			body := "# wiki\n\n## Entities\n\n## Topics\n\n## Sources\n\n- [sources/a.md](sources/a.md) — a\n"
			if pages {
				body = strings.Replace(body, "## Topics\n", "## Topics\n\n- [topics/a.md](topics/a.md) — a\n", 1)
			}
			os.MkdirAll(filepath.Join(ws, "wiki"), 0o755)
			os.WriteFile(filepath.Join(ws, spawn.WikiIndex), []byte(body), 0o644)
			got := f.round()
			if len(got) != 2 {
				t.Fatalf("%s: 送っていない: %q", c.name, got)
			}
			has := strings.Contains(got[0], filepath.Join(ws, spawn.WikiIndex))
			if has != (c.want && pages) {
				t.Errorf("%s（Topics にページ %v）: 目録の行 %v: %q", c.name, pages, has, got[0])
			}
		}
	}
}

// dispatcher が送り直す最初のメッセージは、起動のときと同じく、担当とレビュアーのときだけ、指針のファイルがあれば指針の行を持つ。
// Chief Engineer には、どちらのときも無い（andon design start・andon issue start・resume --fresh と揃える。ADR-0012 決めたこと 2）。
func TestFirstMessageResentGuide(t *testing.T) {
	for _, c := range []struct {
		name string
		task ledger.Issue
		want bool
	}{
		{"担当", ledger.Issue{"id": "S-7", "status": "doing", "agent": "t42", "profile": "claude"}, true},
		{"レビュアー", ledger.Issue{"id": "S-7", "status": "doing", "agent": "t42", "parent": "S-6", "profile": "codex-review"}, true},
		{"Chief Engineer", ledger.Issue{"id": "S-7", "status": "doing", "agent": "t42", "profile": "chief-engineer"}, false},
	} {
		for _, file := range []bool{false, true} {
			f := newFirst(t)
			f.p.tasks = []ledger.Issue{c.task}
			ws := os.Getenv("ANDON_WORKSPACE")
			guide := filepath.Join(ws, spawn.GuideFile)
			if file {
				os.MkdirAll(ws, 0o755)
				os.WriteFile(guide, []byte("x"), 0o644)
				if spawn.Guide() == "" {
					t.Fatalf("%s: 指針のファイルがあるのに、担当なら足す行が空（検査が何も見ていない）", c.name)
				}
			}
			got := f.round()
			if len(got) != 2 {
				t.Fatalf("%s: 送っていない: %q", c.name, got)
			}
			has := strings.Contains(got[0], guide)
			if has != (c.want && file) {
				t.Errorf("%s（指針のファイル %v）: 指針の行 %v: %q", c.name, file, has, got[0])
			}
		}
	}
}

// hc send が待ちの長さで返らない（オーナーの下書きを待ち切って打った直後に止めた。herdr-core 0.1.20 の draft_wait）。
// 打ったか分からないので、次の見回りで送り直さず、ラベルだけ外す（二重に送らない）。再開しても送り直さない。
// 入力欄に残った文へ Enter だけ押す hc keys が返らないときも同じ。
func TestFirstMessageSendTimesOut(t *testing.T) {
	for _, screen := range []string{"", "\n────\n❯ 課題 `sample-site/S-7`。\n────\n"} {
		f := newFirst(t)
		old := firstSendWait
		firstSendWait = func() time.Duration { return time.Second }
		t.Cleanup(func() { firstSendWait = old })
		if screen != "" {
			f.put("screen", screen)
		}
		f.put("send-hang", "")
		got := f.round()
		if len(got) != 1 || (!strings.HasPrefix(got[0], "send t42 ") && got[0] != "keys t42 enter") {
			t.Fatalf("1回目: %q", got)
		}
		if !f.p.st.First["S-7|t42"] {
			t.Fatal("返らなかった送りを、控えの送りかけから消した（次の見回りで二重に送る）")
		}
		if !strings.Contains(f.log.String(), "届いたか分からないので送り直さない") {
			t.Errorf("返らなかったことがログに無い: %s", f.log.String())
		}
		f.rm("send-hang")
		st, _, err := LoadState("sample-site")
		if err != nil || !st.First["S-7|t42"] {
			t.Fatalf("控えに送りかけが保存されていない: %v", err)
		}
		f.p.st = st
		if got := f.round(); len(got) != 1 || got[0] != "label t42 first_message.sent=" {
			t.Fatalf("2回目は送り直さずラベルを外すだけのはず: %q", got)
		}
		if got := f.round(); got != nil {
			t.Fatalf("片付いたあとに打った: %q", got)
		}
	}
}

// 最初のメッセージの送り直しの待ちは、hc の設定の draft_wait に余裕を足した長さ。draft_wait を長くした設定でも、
// 下書きの待ちの前に hc を止めない（止めると届かないまま送らない側に倒れる）。読めない設定は hc と同じく既定で待つ。
func TestFirstSendWaitFollowsDraftWait(t *testing.T) {
	for _, c := range []struct {
		name, config, env string
		want              time.Duration
	}{
		{"設定が無い", "", "", 2 * time.Minute},
		{"draft_wait を 180 秒", "draft_wait = 180\n", "", 4 * time.Minute},
		{"小数", "draft_wait = 0.5\n", "", time.Minute + 500*time.Millisecond},
		{"0 は待たない", "draft_wait = 0\n", "", time.Minute},
		{"負は 0", "draft_wait = -5\n", "", time.Minute},
		{"上限で頭を打つ", "draft_wait = 3600\n", "", 10 * time.Minute},
		{"nan は既定", "draft_wait = nan\n", "", 2 * time.Minute},
		{"inf は既定", "draft_wait = inf\n", "", 2 * time.Minute},
		{"大きすぎる値は既定", "draft_wait = 1e100\n", "", 2 * time.Minute},
		{"文字列は既定", "draft_wait = \"180\"\n", "", 2 * time.Minute},
		{"壊れた設定は既定", "draft_wait = = 3\n", "", 2 * time.Minute},
		{"ほかの設定だけ", "notes_quiet = 5\n", "", 2 * time.Minute},
		{"整数も読む", "notes = true\ndraft_wait = 30\n", "", 90 * time.Second},
		{"既定は HC_DRAFT_MS", "", "5000", time.Minute + 5*time.Second},
		{"設定は HC_DRAFT_MS に勝つ", "draft_wait = 30\n", "5000", 90 * time.Second},
		{"読めない HC_DRAFT_MS は 60 秒", "", "x", 2 * time.Minute},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", d)
			t.Setenv("HC_DRAFT_MS", c.env)
			if c.config != "" {
				if err := os.MkdirAll(filepath.Join(d, "herdr-core"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(d, "herdr-core", "config.toml"), []byte(c.config), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got := firstSendWait(); got != c.want {
				t.Errorf("firstSendWait() = %s, want %s", got, c.want)
			}
		})
	}
	// XDG_CONFIG_HOME が無ければ ~/.config を読む
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HC_DRAFT_MS", "")
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config", "herdr-core"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "herdr-core", "config.toml"), []byte("draft_wait = 180\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := firstSendWait(); got != 4*time.Minute {
		t.Errorf("~/.config の設定を読まない: %s", got)
	}
}
