package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

// questionsOf reads the questions of W-0001.
func questionsOf(t *testing.T, root string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(taskDir(root, "W-0001"), "questions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	if err := yaml.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func questionLog(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, m := range logLines(t, root) {
		c, _ := m["change"].(map[string]any)
		if n, ok := c["question"]; ok {
			out = append(out, fmt.Sprintf("%s#%v %v", m["id"], n, c["status"]))
		}
	}
	return out
}

func kanbanIn(t *testing.T, cwd, stdin string, argv ...string) {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(argv, cwd, strings.NewReader(stdin), &out, &errb); code != 0 {
		t.Fatalf("kanban %v: exit %d: %s", argv, code, errb.String())
	}
}

// A scope question (ADR-0006: which candidates a fix task should fix) is kept with its kind, and lint takes it.
func TestAskKindScope(t *testing.T) {
	root := routineLedger(t)
	kanban(t, root, "add", "Fix a typo")
	if got := kanban(t, root, "ask", "W-0001", "Three typos, not one. Which to fix?", "--kind", "scope"); got != "W-0001#1\n" {
		t.Fatalf("ask: %q", got)
	}
	if q := questionsOf(t, root); len(q) != 1 || q[0]["kind"] != "scope" || q[0]["status"] != "open" {
		t.Fatalf("after ask: %v", q)
	}
	kanban(t, root, "lint")
}

func TestQuestionLifecycle(t *testing.T) {
	root := routineLedger(t)
	t.Setenv("HC_TERMINAL_ID", "t3")
	kanban(t, root, "add", "Export")
	if got := kanban(t, root, "ask", "W-0001", "CSV only, or CSV and Excel?", "--kind", "business"); got != "W-0001#1\n" {
		t.Fatalf("ask: %q", got)
	}
	kanbanFails(t, root, "", "ask", "W-0001", "x", "--kind", "money")
	kanbanFails(t, root, "", "ask", "W-0001", "  ")
	kanbanFails(t, root, "", "ask", "W-0009", "x")
	q := questionsOf(t, root)
	if len(q) != 1 || q[0]["n"] != 1 || q[0]["status"] != "open" || q[0]["kind"] != "business" || q[0]["asked"] != "2026-11-02T08:00:00Z" || q[0]["askedBy"] != "terminal:t3" {
		t.Fatalf("after ask: %v", q)
	}

	t.Setenv("DECK_NOW", "2026-11-02T11:00:00Z")
	if got := kanban(t, root, "questions"); !strings.HasPrefix(got, "W-0001#1") || !strings.Contains(got, "open") || !strings.Contains(got, "3h") || !strings.Contains(got, "Export") || !strings.Contains(got, "CSV only") {
		t.Fatalf("questions: %q", got)
	}
	kanbanFails(t, root, "", "received", "W-0001#1")
	t.Setenv("HC_TERMINAL_ID", "t2")
	kanbanIn(t, root, "CSV only for now.\n", "answer", "W-0001#1", "-")
	kanbanFails(t, root, "", "answer", "W-0001#1", "again")
	if got := kanban(t, root, "questions", "--open"); got != "(no questions)\n" {
		t.Fatalf("questions --open after answer: %q", got)
	}
	var listed []map[string]any
	json.Unmarshal([]byte(kanban(t, root, "questions", "--json")), &listed)
	if len(listed) != 1 || listed[0]["name"] != "W-0001#1" || listed[0]["status"] != "answered" || listed[0]["answer"] != "CSV only for now." || listed[0]["title"] != "Export" {
		t.Fatalf("questions --json: %v", listed)
	}
	t.Setenv("HC_TERMINAL_ID", "t3")
	kanban(t, root, "received", "W-0001#1")
	kanbanFails(t, root, "", "received", "W-0001#1")
	kanbanFails(t, root, "", "answer", "W-0001#1", "late")
	kanbanFails(t, root, "", "answer", "W-0001#2", "none")
	kanbanFails(t, root, "", "answer", "W-0001", "no number")
	if got := kanban(t, root, "questions"); got != "(no questions)\n" {
		t.Fatalf("questions after received: %q", got)
	}
	q1 := questionsOf(t, root)[0]
	if q1["status"] != "received" || q1["answered"] != "2026-11-02T11:00:00Z" || q1["answeredBy"] != "terminal:t2" || q1["received"] != "2026-11-02T11:00:00Z" {
		t.Fatalf("after received: %v", q1)
	}
	if got := questionLog(t, root); !slices.Equal(got, []string{"W-0001#1 open", "W-0001#1 answered", "W-0001#1 received"}) {
		t.Fatalf("log: %v", got)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "kanban", "log.jsonl")); bytes.Contains(data, []byte("CSV")) {
		t.Fatalf("the log has the text: %s", data)
	}
	if got := kanban(t, root, "show", "W-0001"); !strings.Contains(got, "questions: 0 open, 0 answered, 1 received") {
		t.Fatalf("show: %q", got)
	}
	var shown struct{ Questions []map[string]any }
	json.Unmarshal([]byte(kanban(t, root, "show", "W-0001", "--json")), &shown)
	if len(shown.Questions) != 1 || shown.Questions[0]["answer"] != "CSV only for now." {
		t.Fatalf("show --json: %v", shown)
	}
	kanban(t, root, "lint")
}

// kanban answer --decided-by writes decidedBy next to the answer, and show --json and questions --json carry it.
// Without the flag no key is written. A value that isn't one of the three, and a flag answer doesn't take
// (a misspelt --decided-by among them), are refused and write nothing (docs/adr/0049-owner-touches-by-kind.md,
// acceptance 1).
func TestAnswerDecidedBy(t *testing.T) {
	root := routineLedger(t)
	t.Setenv("HC_TERMINAL_ID", "t2")
	kanban(t, root, "add", "Export")
	for range 7 {
		kanban(t, root, "ask", "W-0001", "CSV only?", "--kind", "users")
	}
	qfile := filepath.Join(taskDir(root, "W-0001"), "questions.yaml")
	logFile := filepath.Join(root, "kanban", "log.jsonl")
	read := func(file string) string { b, _ := os.ReadFile(file); return string(b) }

	beforeQ, beforeLog := read(qfile), read(logFile)
	for _, argv := range [][]string{
		{"answer", "W-0001#1", "--decided-by", "person", "yes"},
		{"answer", "W-0001#1", "--decided-by", "Owner", "yes"},
		{"answer", "W-0001#1", "--decided-by=", "yes"},
		{"answer", "W-0001#1", "--decided_by", "owner", "yes"},
		{"answer", "W-0001#1", "--decidedBy", "owner", "yes"},
		{"answer", "W-0001#1", "--decided-by-owner", "x", "yes"},
		{"answer", "--force", "W-0001#1", "yes"},
		{"answer", "W-0001#1", "-decided-by", "owner", "yes"},
		{"answer", "W-0001#1", "yes", "-d", "owner"},
	} {
		msg := kanbanFails(t, root, "", argv...)
		if !strings.Contains(msg, "decided") && !strings.Contains(msg, "takes no --") && !strings.Contains(msg, "looks like a flag") {
			t.Errorf("%v: %q", argv, msg)
		}
	}
	if read(qfile) != beforeQ || read(logFile) != beforeLog {
		t.Fatalf("a refused answer wrote:\n%s\n%s", read(qfile), read(logFile))
	}

	kanban(t, root, "answer", "W-0001#1", "--decided-by", "owner", "CSV only")
	kanban(t, root, "answer", "--decided-by=chief-of-staff", "W-0001#2", "no longer needed")
	kanbanIn(t, root, "closed by gate\n", "answer", "W-0001#3", "-", "--decided-by", "machine")
	kanban(t, root, "answer", "W-0001#4", "no mark")
	kanban(t, root, "answer", "W-0001#5", "--decided-by", "owner", "--", "-d", "--starts with dashes")
	kanban(t, root, "answer", "--decided-by", "machine", "--", "W-0001#6", "-gate closed it")
	kanban(t, root, "answer", "W-0001#7", "-はい")
	want := map[int]string{1: "owner", 2: "chief-of-staff", 3: "machine", 4: "", 5: "owner", 6: "machine", 7: ""}
	for _, q := range questionsOf(t, root) {
		n := q["n"].(int)
		got, has := q["decidedBy"]
		if w := want[n]; (w == "") == has || (has && got != w) {
			t.Errorf("#%d decidedBy = %v (has %v), want %q", n, got, has, w)
		}
		if q["status"] != "answered" || q["answeredBy"] != "terminal:t2" {
			t.Errorf("#%d: %v", n, q)
		}
	}
	for i, a := range map[int]string{4: "-d --starts with dashes", 5: "-gate closed it", 6: "-はい"} {
		if q := questionsOf(t, root)[i]; q["answer"] != a {
			t.Errorf("#%d answer = %v, want %q", i+1, q["answer"], a)
		}
	}
	if strings.Contains(read(logFile), "decidedBy") {
		t.Errorf("the log has the mark (it has only the number and status): %s", read(logFile))
	}

	var shown struct{ Questions []map[string]any }
	json.Unmarshal([]byte(kanban(t, root, "show", "W-0001", "--json")), &shown)
	var listed []map[string]any
	json.Unmarshal([]byte(kanban(t, root, "questions", "--json")), &listed)
	for name, qs := range map[string][]map[string]any{"show --json": shown.Questions, "questions --json": listed} {
		if len(qs) != 7 || qs[0]["decidedBy"] != "owner" || qs[2]["decidedBy"] != "machine" {
			t.Errorf("%s: %v", name, qs)
		}
		if _, has := qs[3]["decidedBy"]; has {
			t.Errorf("%s: #4 has decidedBy: %v", name, qs[3])
		}
	}
	kanban(t, root, "ask", "W-0001", "another")
	var answered map[string]any
	json.Unmarshal([]byte(kanban(t, root, "answer", "W-0001#8", "--decided-by", "chief-of-staff", "--json", "ok")), &answered)
	if answered["decidedBy"] != "chief-of-staff" || answered["name"] != "W-0001#8" {
		t.Errorf("answer --json: %v", answered)
	}
	kanban(t, root, "lint")

	os.WriteFile(qfile, []byte(strings.Replace(read(qfile), "decidedBy: machine", "decidedBy: robot", 1)), 0o644)
	var out, errb bytes.Buffer
	if code := run([]string{"lint"}, root, strings.NewReader(""), &out, &errb); code != 1 || !strings.Contains(out.String(), `decidedBy "robot"`) {
		t.Errorf("lint: exit %d, %q %q", code, out.String(), errb.String())
	}
}

func TestQuestionNumbersAreNotReused(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "ask", "W-0001", "one")
	kanban(t, root, "ask", "W-0001", "two")
	file := filepath.Join(taskDir(root, "W-0001"), "questions.yaml")
	os.WriteFile(file, []byte("# kept by hand\n- n: 1\n  text: one\n  status: open\n  asked: \"2026-11-02T08:00:00Z\"\n  mine: kept\n"), 0o644)
	if got := kanban(t, root, "ask", "W-0001", "three"); got != "W-0001#3\n" {
		t.Fatalf("after removing #2: %q", got)
	}
	os.WriteFile(file, []byte(""), 0o644)
	if got := kanban(t, root, "ask", "W-0001", "four"); got != "W-0001#4\n" {
		t.Fatalf("after emptying the file: %q", got)
	}
	kanban(t, root, "add", "Second")
	if got := kanban(t, root, "ask", "W-0002", "first of W-0002"); got != "W-0002#1\n" {
		t.Fatalf("W-0002: %q", got)
	}
	os.WriteFile(file, []byte("# kept by hand\n- n: 1\n  text: one\n  status: open\n  asked: \"2026-11-02T08:00:00Z\"\n  mine: kept\n"), 0o644)
	kanban(t, root, "answer", "W-0001#1", "yes")
	got, _ := os.ReadFile(file)
	if !strings.HasPrefix(string(got), "# kept by hand\n- n: 1\n") || !strings.Contains(string(got), "mine: kept\n  answer: yes\n") {
		t.Fatalf("file:\n%s", got)
	}
}

func TestDoneStopsOnQuestions(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "ask", "W-0001", "one")
	kanban(t, root, "ask", "W-0001", "two")
	kanban(t, root, "answer", "W-0001#2", "yes")
	msg := kanbanFails(t, root, "", "done", "W-0001")
	if !strings.Contains(msg, "W-0001#1 (open)") || !strings.Contains(msg, "W-0001#2 (answered)") || !strings.Contains(msg, "--force") {
		t.Fatalf("done: %q", msg)
	}
	if s := readYAML(t, taskFile(root, "W-0001"))["status"]; s != "todo" {
		t.Fatalf("status after a refused done: %v", s)
	}
	kanban(t, root, "done", "W-0001", "--force")
	lines := logLines(t, root)
	last := lines[len(lines)-1]["change"].(map[string]any)
	if last["status"] != "done" || fmt.Sprint(last["forced"]) != "[1 2]" {
		t.Fatalf("log: %v", last)
	}
	kanban(t, root, "add", "Second")
	kanban(t, root, "ask", "W-0002", "one")
	kanban(t, root, "answer", "W-0002#1", "yes")
	kanban(t, root, "received", "W-0002#1")
	kanban(t, root, "done", "W-0002")
	lines = logLines(t, root)
	if c := lines[len(lines)-1]["change"].(map[string]any); c["forced"] != nil {
		t.Fatalf("forced without --force: %v", c)
	}
}

func TestQuestionsOldestFirstAcrossTasks(t *testing.T) {
	root := routineLedger(t)
	kanban(t, root, "add", "First")
	kanban(t, root, "add", "Second")
	for _, s := range []struct{ at, id string }{
		{"2026-11-02T09:00:00Z", "W-0002"}, {"2026-11-02T10:00:00Z", "W-0001"}, {"2026-11-02T11:00:00Z", "W-0002"}, {"2026-11-02T12:00:00Z", "W-0001"},
	} {
		t.Setenv("DECK_NOW", s.at)
		kanban(t, root, "ask", s.id, "asked at "+s.at)
	}
	kanban(t, root, "answer", "W-0001#1", "yes")
	var names []string
	for _, l := range strings.Split(strings.TrimSpace(kanban(t, root, "questions")), "\n") {
		names = append(names, strings.Fields(l)[0])
	}
	if want := []string{"W-0002#1", "W-0001#1", "W-0002#2", "W-0001#2"}; !slices.Equal(names, want) {
		t.Fatalf("questions: %v, want %v", names, want)
	}
	var open []map[string]any
	json.Unmarshal([]byte(kanban(t, root, "questions", "--open", "--json")), &open)
	if len(open) != 3 || open[0]["name"] != "W-0002#1" || open[1]["name"] != "W-0002#2" {
		t.Fatalf("--open --json: %v", open)
	}
}

func TestConcurrentAsksGetDifferentNumbers(t *testing.T) {
	root := newLedger(t)
	var wg sync.WaitGroup
	outs := make([]string, 10)
	codes := make([]int, 10)
	for i := range outs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out, errb bytes.Buffer
			codes[i] = run([]string{"ask", "W-0001", fmt.Sprintf("question %d", i)}, root, strings.NewReader(""), &out, &errb)
			outs[i] = strings.TrimSpace(out.String() + errb.String())
		}()
	}
	wg.Wait()
	slices.Sort(outs)
	if len(slices.Compact(slices.Clone(outs))) != 10 || slices.Contains(codes, 1) {
		t.Fatalf("asks: %v %v", codes, outs)
	}
	if q := questionsOf(t, root); len(q) != 10 {
		t.Fatalf("questions.yaml has %d", len(q))
	}
}

func TestLintQuestions(t *testing.T) {
	root := newLedger(t)
	os.WriteFile(filepath.Join(taskDir(root, "W-0001"), "questions.yaml"), []byte(`- n: 1
  text: fine
  status: open
  asked: "2026-11-02T08:00:00Z"
- n: 1
  text: twice
  status: open
  asked: "2026-11-02T08:00:00Z"
- n: two
  text: not a number
  status: open
  asked: "2026-11-02T08:00:00Z"
- n: 3
  status: maybe
  kind: money
  asked: yesterday
- n: 4
  text: received without an answer
  status: received
  asked: "2026-11-02T08:00:00Z"
  received: "2026-11-02T09:00:00Z"
- n: 5
  text: open with an answer
  status: open
  asked: "2026-11-02T08:00:00Z"
  answer: x
- just a string
`), 0o644)
	var out, errb bytes.Buffer
	if code := run([]string{"lint"}, root, strings.NewReader(""), &out, &errb); code != 1 {
		t.Fatalf("lint exit %d: %s", code, errb.String())
	}
	for _, p := range []string{
		"W-0001#1: n is used twice", "W-0001: questions.yaml entry 3: n is not a whole number", "W-0001#3: no text",
		`W-0001#3: status "maybe"`, `W-0001#3: kind "money"`, `W-0001#3: asked "yesterday" is not a UTC time`,
		"W-0001#4: received but no answer", "W-0001#4: received but no answered", "W-0001#5: open but has answer",
		"W-0001: questions.yaml entry 7 is not a mapping",
	} {
		if !strings.Contains(out.String(), p) {
			t.Errorf("lint lacks %q:\n%s", p, out.String())
		}
	}
	if strings.Contains(out.String(), "W-0001#1: no text") {
		t.Errorf("lint flagged a good question:\n%s", out.String())
	}
	kanbanFails(t, root, "", "ask", "W-0001", "more")
	os.WriteFile(filepath.Join(taskDir(root, "W-0001"), "questions.yaml"), []byte("n: 1\n"), 0o644)
	kanbanFails(t, root, "", "ask", "W-0001", "more")
	kanbanFails(t, root, "", "done", "W-0001")
}

func TestQuestionsLinkIsRefused(t *testing.T) {
	root := newLedger(t)
	out := sentinelFile(t, "questions.yaml", "- n: 1\n  text: outside\n  status: open\n")
	symlink(t, out, filepath.Join(taskDir(root, "W-0001"), "questions.yaml"))
	kanbanFails(t, root, "", "ask", "W-0001", "x")
	kanbanFails(t, root, "", "answer", "W-0001#1", "x")
	kanbanFails(t, root, "", "done", "W-0001")
	assertUnchanged(t, out, "- n: 1\n  text: outside\n  status: open\n")
	if got := kanban(t, root, "questions"); !strings.Contains(got, "unreadable") {
		t.Fatalf("questions: %q", got)
	}
}

func TestSetStatusDoneIsDone(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "add", "Next", "--after", "W-0001")
	kanban(t, root, "ask", "W-0001", "one")
	msg := kanbanFails(t, root, "", "set", "W-0001", "status=done")
	if !strings.Contains(msg, "W-0001#1 (open)") || !strings.Contains(msg, "--force") {
		t.Fatalf("set status=done: %q", msg)
	}
	if s := readYAML(t, taskFile(root, "W-0001"))["status"]; s != "todo" {
		t.Fatalf("status after a refused set: %v", s)
	}
	out := kanban(t, root, "set", "W-0001", "status=done", "--force")
	if !strings.Contains(out, "now ready: W-0002") {
		t.Fatalf("set status=done --force: %q", out)
	}
	lines := logLines(t, root)
	var forced, freed bool
	for _, l := range lines {
		c, _ := l["change"].(map[string]any)
		forced = forced || (l["id"] == "W-0001" && c["status"] == "done" && fmt.Sprint(c["forced"]) == "[1]")
		freed = freed || (l["id"] == "W-0002" && c["status"] == "todo" && c["freedBy"] == "W-0001")
	}
	if !forced || !freed {
		t.Fatalf("log: %v", lines)
	}
	if s := readYAML(t, taskFile(root, "W-0002"))["status"]; s != "todo" {
		t.Fatalf("W-0002: %v", s)
	}
}

func TestReviewStopsOnQuestions(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "set", "W-0001", "status=doing")
	kanban(t, root, "ask", "W-0001", "one")
	kanban(t, root, "ask", "W-0001", "two")
	kanban(t, root, "answer", "W-0001#2", "yes")
	for _, cmd := range [][]string{{"review", "W-0001"}, {"set", "W-0001", "status=review"}} {
		msg := kanbanFails(t, root, "", cmd...)
		if !strings.Contains(msg, "W-0001#1 (open)") || !strings.Contains(msg, "W-0001#2 (answered)") || !strings.Contains(msg, "--force to return it anyway") {
			t.Fatalf("%v: %q", cmd, msg)
		}
		if s := readYAML(t, taskFile(root, "W-0001"))["status"]; s != "doing" {
			t.Fatalf("status after a refused %v: %v", cmd, s)
		}
	}
	kanban(t, root, "review", "W-0001", "--force")
	lines := logLines(t, root)
	if last := lines[len(lines)-1]["change"].(map[string]any); last["status"] != "review" || fmt.Sprint(last["forced"]) != "[1 2]" {
		t.Fatalf("log: %v", last)
	}
	kanban(t, root, "review", "W-0001")
	if s := readYAML(t, taskFile(root, "W-0001"))["status"]; s != "review" {
		t.Fatalf("status: %v", s)
	}
	kanban(t, root, "add", "Second")
	kanban(t, root, "set", "W-0002", "status=doing")
	kanban(t, root, "ask", "W-0002", "one")
	kanban(t, root, "answer", "W-0002#1", "yes")
	kanban(t, root, "received", "W-0002#1")
	kanban(t, root, "review", "W-0002")
	lines = logLines(t, root)
	if c := lines[len(lines)-1]["change"].(map[string]any); c["status"] != "review" || c["forced"] != nil {
		t.Fatalf("log: %v", c)
	}
	kanban(t, root, "ask", "W-0002", "again")
	kanban(t, root, "set", "W-0002", "status=doing")
}

func TestPastMovesOnlyNamedQuestions(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "set", "W-0001", "status=doing")
	kanban(t, root, "ask", "W-0001", "the gate's, about an earlier head")
	kanban(t, root, "ask", "W-0001", "asked later")
	for _, cmd := range [][]string{
		{"review", "W-0001", "--past", "W-0001#1"},
		{"set", "W-0001", "status=review", "--past", "W-0001#1"},
		{"done", "W-0001", "--past", "W-1#1"},
	} {
		msg := kanbanFails(t, root, "", cmd...)
		if !strings.Contains(msg, "W-0001#2 (open)") || strings.Contains(msg, "W-0001#1") {
			t.Fatalf("%v: %q", cmd, msg)
		}
		if s := readYAML(t, taskFile(root, "W-0001"))["status"]; s != "doing" {
			t.Fatalf("status after a refused %v: %v", cmd, s)
		}
	}
	for _, bad := range []string{"W-0002#1", "W-0001", "W-0001#x", "W-0001#0"} {
		if msg := kanbanFails(t, root, "", "review", "W-0001", "--past", bad); !strings.Contains(msg, "--past") {
			t.Fatalf("--past %s: %q", bad, msg)
		}
	}
	kanban(t, root, "review", "W-0001", "--past", "W-0001#1,W-0001#9", "--past", "W-0001#2")
	lines := logLines(t, root)
	if last := lines[len(lines)-1]["change"].(map[string]any); last["status"] != "review" || fmt.Sprint(last["forced"]) != "[1 2]" {
		t.Fatalf("log: %v", last)
	}
}

// kanban show does not skip a questions.yaml entry that is not a mapping in silence: it names the entry in
// questionsBroken (and "unreadable" in the text), as kanban ask and kanban received refuse that file. The questions
// that are mappings are still shown, so a caller that only counts them reads what it read before.
func TestShowReportsANonMappingQuestionEntry(t *testing.T) {
	good := "- n: 1\n  text: q\n  status: open\n  kind: users\n  asked: \"2026-12-01T00:00:00Z\"\n  askedBy: t1\n"
	for name, c := range map[string]struct {
		text  string
		entry int
		shown int
	}{
		"string":            {"- x\n", 1, 0},
		"list":              {"- [a]\n", 1, 0},
		"null":              {"- ~\n", 1, 0},
		"empty":             {"-\n", 1, 0},
		"after a question":  {good + "- just a string\n", 2, 1},
		"before a question": {"- just a string\n" + good, 1, 1},
		"alias to scalar":   {good + "- &s x\n- *s\n", 2, 1},
	} {
		t.Run(name, func(t *testing.T) {
			root := newLedger(t)
			file := filepath.Join(taskDir(root, "W-0001"), "questions.yaml")
			put(t, file, c.text)
			code, out, errs := runKanban(root, "show", "W-0001", "--json")
			if code != 0 {
				t.Fatalf("show --json: exit %d: %s", code, errs)
			}
			var shown map[string]any
			if err := json.Unmarshal([]byte(out), &shown); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("W-0001/questions.yaml entry %d is not a mapping", c.entry)
			qs, ok := shown["questions"].([]any)
			if !ok || len(qs) != c.shown || shown["questionsBroken"] != want {
				t.Fatalf("show --json: questions %v, questionsBroken %q, want %d questions and %q", shown["questions"], shown["questionsBroken"], c.shown, want)
			}
			line := fmt.Sprintf("--- questions: %d open, 0 answered, 0 received; unreadable (%s)", c.shown, want)
			if text := kanban(t, root, "show", "W-0001"); !slices.Contains(strings.Split(text, "\n"), line) {
				t.Fatalf("show: no unreadable line:\n%s", text)
			}
			assertUnchanged(t, file, c.text)
		})
	}
	// A mapping reached through an alias is a question, and an entry without n is shown (kanban lint reports it).
	for name, c := range map[string]struct {
		text string
		n    int
	}{
		"alias to mapping": {"- &q {n: 1, text: q, status: open}\n- *q\n", 2},
		"no n":             {"- {text: q}\n", 1},
	} {
		t.Run(name, func(t *testing.T) {
			root := newLedger(t)
			put(t, filepath.Join(taskDir(root, "W-0001"), "questions.yaml"), c.text)
			code, out, errs := runKanban(root, "show", "W-0001", "--json")
			if code != 0 {
				t.Fatalf("show --json: exit %d: %s", code, errs)
			}
			var shown map[string]any
			if err := json.Unmarshal([]byte(out), &shown); err != nil {
				t.Fatal(err)
			}
			if qs, ok := shown["questions"].([]any); !ok || len(qs) != c.n || shown["questionsBroken"] != nil {
				t.Fatalf("show --json: questions %v, questionsBroken %v", shown["questions"], shown["questionsBroken"])
			}
		})
	}
}
