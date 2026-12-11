package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// maxDepth is the cap kanban reads with, shared with the readers that read the kanban files directly.
const maxDepth = ledger.MaxDepth

// The caps kanban reads with stay what they were when ledger took them over from cmd/kanban.
func TestReadCapsUnchanged(t *testing.T) {
	if ledger.MaxDepth != 32 || ledger.MaxAliasGrowth != 64<<10 {
		t.Fatalf("MaxDepth = %d, MaxAliasGrowth = %d; want 32 and 64 KiB", ledger.MaxDepth, ledger.MaxAliasGrowth)
	}
}

// aliasBomb is a YAML document of a few hundred bytes whose aliases, opened, hold 9^levels scalars.
func aliasBomb(levels int) string {
	var b strings.Builder
	b.WriteString("title: bomb\nstatus: todo\nl0: &l0 [x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i <= levels; i++ {
		p := fmt.Sprintf("*l%d", i-1)
		fmt.Fprintf(&b, "l%d: &l%d [%s]\n", i, i, strings.Repeat(p+", ", 8)+p)
	}
	return b.String()
}

// runKanban runs kanban and returns its exit code, stdout and stderr.
func runKanban(root string, argv ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(argv, root, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

// listed is kanban list --json --all, by id.
func listed(t *testing.T, root string) map[string]map[string]any {
	t.Helper()
	code, out, errs := runKanban(root, "list", "--json", "--all")
	if code != 0 {
		t.Fatalf("kanban list --json --all: exit %d: %s", code, errs)
	}
	if len(out) > 64<<10 {
		t.Fatalf("kanban list --json --all wrote %d bytes", len(out))
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("kanban list --json --all: %v: %.200s", err, out)
	}
	byID := map[string]map[string]any{}
	for _, r := range rows {
		byID[fmt.Sprint(r["id"])] = r
	}
	return byID
}

// assertUnreadable checks that every reader takes issue id as unreadable for the reason want, and still reads W-0001.
func assertUnreadable(t *testing.T, root, id, want string) {
	t.Helper()
	rows := listed(t, root)
	if r := rows[id]; r == nil || !strings.Contains(fmt.Sprint(r["broken"]), want) || r["title"] != nil {
		t.Fatalf("list --json --all row %s = %v; want broken with %q and no title", id, r, want)
	}
	if r := rows["W-0001"]; r == nil || r["title"] != "First" || r["broken"] != nil {
		t.Fatalf("list --json --all row W-0001 = %v; want it read", r)
	}
	code, out, _ := runKanban(root, "list", "--all")
	if code != 0 || !strings.Contains(out, id+"  (unreadable: ") || !strings.Contains(out, want) {
		t.Fatalf("list --all: exit %d:\n%s", code, out)
	}
	code, out, _ = runKanban(root, "lint")
	if code != 1 || !strings.Contains(out, id+": ") || !strings.Contains(out, want) {
		t.Fatalf("lint: exit %d:\n%s", code, out)
	}
	for _, argv := range [][]string{{"show", id}, {"show", id, "--json"}} {
		if msg := kanbanFails(t, root, "", argv...); !strings.Contains(msg, want) {
			t.Fatalf("kanban %v: %q, want %q", argv, msg, want)
		}
	}
}

func TestTaskFileLinkIsNotRead(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "add", "Second")
	out := sentinelFile(t, "issue.yaml", "title: outside\nstatus: todo\n")
	os.Remove(taskFile(root, "W-0002"))
	symlink(t, out, taskFile(root, "W-0002"))
	assertUnreadable(t, root, "W-0002", "symbolic link")

	// A link that points nowhere is a link too, not a missing issue.
	os.Remove(taskFile(root, "W-0002"))
	symlink(t, filepath.Join(t.TempDir(), "gone.yaml"), taskFile(root, "W-0002"))
	assertUnreadable(t, root, "W-0002", "symbolic link")
}

func TestAliasesThatExpandTooFarAreUnreadable(t *testing.T) {
	for name, text := range map[string]string{
		"nested":   aliasBomb(6),
		"selfloop": "title: loop\nstatus: todo\nnotes: &a [*a]\n",
		"maploop":  "title: loop\nstatus: todo\nnotes: &a {x: *a}\n",
		// Few nodes, but deep: --json indents each line by its depth, so the output grows as depth squared.
		// Written within maxDepth, so it is the aliases that open it too far.
		"deep":    "title: deep\nstatus: todo\nd: &a " + strings.Repeat("[", 30) + "x" + strings.Repeat("]", 30) + "\nr: [" + strings.Repeat("*a, ", 69) + "*a]\n",
		"deepmap": "title: deep\nstatus: todo\nd: &a " + strings.Repeat("{k: ", 30) + "x" + strings.Repeat("}", 30) + "\nr: [" + strings.Repeat("*a, ", 69) + "*a]\n",
		// A small anchor named from deep down opens at that depth.
		"deepref": "title: deep\nstatus: todo\nd: &a [" + strings.Repeat("x, ", 19) + "x]\nr: " + strings.Repeat("[", 29) + strings.Repeat("*a, ", 69) + "*a" + strings.Repeat("]", 29) + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			if len(text) > 1100 {
				t.Fatalf("the document is %d bytes; it should be small", len(text))
			}
			root := newLedger(t)
			kanban(t, root, "add", "Second")
			os.WriteFile(taskFile(root, "W-0002"), []byte(text), 0o644)
			assertUnreadable(t, root, "W-0002", "aliases")
			kanbanFails(t, root, "", "set", "W-0002", "title=x")
			assertUnchanged(t, taskFile(root, "W-0002"), text)
		})
	}
}

// --json indents each line by its depth, so a deep document grows as depth squared without any alias too.
// A document written deeper than maxDepth is unreadable, as one whose aliases open too far.
func TestTooDeepIsUnreadable(t *testing.T) {
	// d's value sits at depth 2 (document 0, mapping 1), so k brackets put x at depth 2+k.
	deep := func(open, close string, k int) string {
		return "title: deep\nstatus: todo\nd: " + strings.Repeat(open, k) + "x" + strings.Repeat(close, k) + "\n"
	}
	for name, text := range map[string]string{
		"one past":     deep("[", "]", maxDepth-1),
		"one past map": deep("{k: ", "}", maxDepth-1),
		"far":          deep("[", "]", 2000),
		// An alias doesn't hide what is written deep in its anchor.
		"anchor": "title: deep\nstatus: todo\nd: &a " + strings.Repeat("[", maxDepth) + "x" + strings.Repeat("]", maxDepth) + "\nr: *a\n",
	} {
		t.Run(name, func(t *testing.T) {
			// The deep one is the third issue: the second, read as before, stands beside it
			root := newLedger(t)
			kanban(t, root, "add", "Second")
			kanban(t, root, "add", "Third")
			os.WriteFile(taskFile(root, "W-0003"), []byte(text), 0o644)
			assertUnreadable(t, root, "W-0003", "deeper than")
			if r := listed(t, root)["W-0002"]; r == nil || r["title"] != "Second" || r["broken"] != nil {
				t.Fatalf("list --json --all row W-0002 = %v; want it read", r)
			}
			kanbanFails(t, root, "", "set", "W-0003", "title=x")
			assertUnchanged(t, taskFile(root, "W-0003"), text)
		})
	}
	// At maxDepth the document is read as before.
	for name, text := range map[string]string{
		"list": deep("[", "]", maxDepth-2),
		"map":  deep("{k: ", "}", maxDepth-2),
	} {
		t.Run("at the cap "+name, func(t *testing.T) {
			root := newLedger(t)
			kanban(t, root, "add", "Second")
			os.WriteFile(taskFile(root, "W-0002"), []byte(text), 0o644)
			if r := listed(t, root)["W-0002"]; r == nil || r["broken"] != nil || r["title"] != "deep" {
				t.Fatalf("list --json --all row W-0002 = %v", r)
			}
			kanban(t, root, "show", "W-0002", "--json")
			kanban(t, root, "set", "W-0002", "title=x")
		})
	}
}

func TestFewAliasesAreRead(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "add", "Second")
	os.WriteFile(taskFile(root, "W-0002"), []byte("title: &t Second\nstatus: todo\nnotes: [*t, *t]\n"+aliasBomb(2)[len("title: bomb\nstatus: todo\n"):]), 0o644)
	r := listed(t, root)["W-0002"]
	if r == nil || r["broken"] != nil || r["title"] != "Second" || fmt.Sprint(r["notes"]) != "[Second Second]" {
		t.Fatalf("list --json --all row W-0002 = %v", r)
	}
	kanban(t, root, "show", "W-0002", "--json")
	kanban(t, root, "lint")
}

func TestQuestionsWhoseAliasesExpandTooFarAreUnreadable(t *testing.T) {
	for name, notes := range map[string]string{
		"selfloop": "&a [*a]",
		"deep":     "&a " + strings.Repeat("[", 29) + "x" + strings.Repeat("]", 29) + "\n  more: [" + strings.Repeat("*a, ", 69) + "*a]",
	} {
		t.Run(name, func(t *testing.T) { questionsUnreadable(t, notes, "aliases") })
	}
}

// questions.yaml written deeper than maxDepth, with no alias, is unreadable too.
func TestQuestionsTooDeepAreUnreadable(t *testing.T) {
	// notes' value sits at depth 3 (document 0, list 1, mapping 2), so k brackets put x at depth 3+k.
	for name, k := range map[string]int{"one past": maxDepth - 2, "far": 2000} {
		t.Run(name, func(t *testing.T) {
			questionsUnreadable(t, strings.Repeat("[", k)+"x"+strings.Repeat("]", k), "deeper than")
		})
	}
}

func questionsUnreadable(t *testing.T, notes, want string) {
	root := newLedger(t)
	file := filepath.Join(taskDir(root, "W-0001"), "questions.yaml")
	text := "- n: 1\n  text: q\n  status: open\n  kind: users\n  asked: 2026-12-01T00:00:00Z\n  askedBy: t1\n  notes: " + notes + "\n"
	os.WriteFile(file, []byte(text), 0o644)
	code, out, errs := runKanban(root, "show", "W-0001", "--json")
	if code != 0 || len(out) > 64<<10 {
		t.Fatalf("show --json: exit %d, %d bytes: %s", code, len(out), errs)
	}
	var shown map[string]any
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatal(err)
	}
	if shown["questions"] != nil || !strings.Contains(fmt.Sprint(shown["questionsBroken"]), want) {
		t.Fatalf("show --json: questions %v, questionsBroken %v", shown["questions"], shown["questionsBroken"])
	}
	if msg := kanbanFails(t, root, "", "received", "W-0001#1"); !strings.Contains(msg, want) {
		t.Fatalf("received: %q", msg)
	}
	assertUnchanged(t, file, text)
}

func TestShowDoesNotReadThroughALink(t *testing.T) {
	for _, name := range []string{"brief.md", "report.md"} {
		t.Run(name, func(t *testing.T) {
			root := newLedger(t)
			file := filepath.Join(taskDir(root, "W-0001"), name)
			os.Remove(file)
			// A link to a file outside, and one that points nowhere (which ReadFile takes for no file).
			for _, target := range []string{sentinelFile(t, name, "outside\n"), filepath.Join(t.TempDir(), "gone.md")} {
				os.Remove(file)
				symlink(t, target, file)
				for _, argv := range [][]string{{"show", "W-0001"}, {"show", "W-0001", "--json"}} {
					if msg := kanbanFails(t, root, "", argv...); !strings.Contains(msg, "W-0001/"+name+" is a symbolic link") {
						t.Fatalf("kanban %v with %s -> %s: %q", argv, name, target, msg)
					}
				}
			}
		})
	}
	// A brief or report that isn't there is still shown as none.
	root := newLedger(t)
	os.Remove(filepath.Join(taskDir(root, "W-0001"), "brief.md"))
	var shown map[string]any
	if err := json.Unmarshal([]byte(kanban(t, root, "show", "W-0001", "--json")), &shown); err != nil || shown["brief"] != nil || shown["report"] != nil {
		t.Fatalf("show --json without brief and report: %v %v", shown, err)
	}
}
