package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func configText(t *testing.T, root string) string {
	t.Helper()
	return readFile(t, filepath.Join(root, "kanban", "config.yaml"))
}

// kanban phase add / set / rm write config.yaml phases a row at a time, and keep a person's comments (ADR-0075 decision 14).
func TestPhaseAddSetRm(t *testing.T) {
	root := newLedger(t)
	file := filepath.Join(root, "kanban", "config.yaml")
	os.WriteFile(file, []byte("# by hand\n"+configText(t, root)), 0o644)

	if got := kanban(t, root, "phase", "add", "a", "t"); got != "phase a: t\n" {
		t.Errorf("phase add printed %q", got)
	}
	kanban(t, root, "phase", "add", "b", "Second")
	cfg := configText(t, root)
	if !strings.HasPrefix(cfg, "# by hand\n") || !strings.Contains(cfg, "phases:\n  - id: a\n    title: t\n  - id: b\n    title: Second\n") {
		t.Errorf("config.yaml after two adds:\n%s", cfg)
	}
	if msg := kanbanFails(t, root, "", "phase", "add", "a", "again"); !strings.Contains(msg, "phase a is already") {
		t.Errorf("a second add of a: %q", msg)
	}
	if configText(t, root) != cfg {
		t.Error("a refused add changed config.yaml")
	}

	kanban(t, root, "phase", "set", "a", "title=u")
	if cfg = configText(t, root); !strings.Contains(cfg, "phases:\n  - id: a\n    title: u\n  - id: b\n    title: Second\n") {
		t.Errorf("phase set a moved a row or didn't change the title:\n%s", cfg)
	}
	if msg := kanbanFails(t, root, "", "phase", "set", "nope", "title=x"); !strings.Contains(msg, "phase nope is not in config.yaml phases") {
		t.Errorf("phase set of an id that isn't there: %q", msg)
	}
	kanbanFails(t, root, "", "phase", "set", "a", "id=z")
	kanbanFails(t, root, "", "phase", "set", "a", "title=")
	kanbanFails(t, root, "", "phase", "add", "c", "")
	kanbanFails(t, root, "", "phase", "add", " c", "x")
	kanbanFails(t, root, "", "phase", "add", "c,d", "x")
	kanbanFails(t, root, "", "phase", "move", "a")
	if configText(t, root) != cfg {
		t.Error("a refused set or add changed config.yaml")
	}

	kanban(t, root, "phase", "rm", "b")
	if cfg = configText(t, root); strings.Contains(cfg, "id: b") || !strings.Contains(cfg, "  - id: a\n    title: u\n") {
		t.Errorf("phase rm b:\n%s", cfg)
	}
	if msg := kanbanFails(t, root, "", "phase", "rm", "b"); !strings.Contains(msg, "phase b is not in config.yaml phases") {
		t.Errorf("phase rm of an id that isn't there: %q", msg)
	}

	log := readFile(t, filepath.Join(root, "kanban", "log.jsonl"))
	for _, want := range []string{`"config":{"phases.a":"t"}`, `"config":{"phases.a":"u"}`, `"config":{"phases.b":null}`} {
		if !strings.Contains(log, want) {
			t.Errorf("log.jsonl has no %s:\n%s", want, log)
		}
	}
	if got := kanban(t, root, "phase", "add", "c", "Third", "--json"); got != "{\n  \"id\": \"c\",\n  \"title\": \"Third\"\n}\n" {
		t.Errorf("phase add --json printed %q", got)
	}
	if got := kanban(t, root, "phase", "rm", "c", "--json"); got != "{\n  \"id\": \"c\",\n  \"removed\": true\n}\n" {
		t.Errorf("phase rm --json printed %q", got)
	}
}

// kanban phase rm refuses while an issue has the phase, a done one too, and names how many; an issue's phase must be in phases.
func TestPhaseOfIssues(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "phase", "add", "a", "t")

	if msg := kanbanFails(t, root, "", "add", "x", "--phase", "nope"); !strings.Contains(msg, "phase nope is not in config.yaml phases") {
		t.Errorf("add --phase nope: %q", msg)
	}
	if _, err := os.Stat(taskDir(root, "W-0002")); !os.IsNotExist(err) {
		t.Error("a refused add made an issue")
	}
	kanban(t, root, "add", "x", "--phase", "a")
	kanban(t, root, "add", "y", "--phase", "")
	if strings.Contains(readFile(t, taskFile(root, "W-0003")), "phase") {
		t.Error("add --phase '' wrote a phase")
	}

	before := readFile(t, taskFile(root, "W-0001"))
	if msg := kanbanFails(t, root, "", "set", "W-0001", "title=z", "phase=nope"); !strings.Contains(msg, "phase nope is not in config.yaml phases") {
		t.Errorf("set phase=nope: %q", msg)
	}
	if readFile(t, taskFile(root, "W-0001")) != before {
		t.Error("a refused set changed issue.yaml")
	}
	kanban(t, root, "set", "W-0001", "phase=a")
	kanban(t, root, "done", "W-0001")
	if msg := kanbanFails(t, root, "", "phase", "rm", "a"); !strings.Contains(msg, "phase a is the phase of 2 issues") {
		t.Errorf("phase rm a with two issues, one done: %q", msg)
	}
	kanban(t, root, "set", "W-0002", "phase=")
	if strings.Contains(readFile(t, taskFile(root, "W-0002")), "phase") {
		t.Error("set phase= kept the phase")
	}
	if msg := kanbanFails(t, root, "", "phase", "rm", "a"); !strings.Contains(msg, "phase a is the phase of 1 issue ") {
		t.Errorf("phase rm a with one done issue: %q", msg)
	}
	kanban(t, root, "set", "W-0001", "phase=")
	os.WriteFile(taskFile(root, "W-0003"), []byte("title: [broken\n"), 0o644)
	if msg := kanbanFails(t, root, "", "phase", "rm", "a"); !strings.Contains(msg, "issue W-0003 can't be read") {
		t.Errorf("phase rm with an unreadable issue: %q", msg)
	}
	os.WriteFile(taskFile(root, "W-0003"), []byte("title: y\nstatus: todo\n"), 0o644)
	kanban(t, root, "phase", "rm", "a")
}

// phases that isn't a list is refused; phases that isn't there is made.
func TestPhaseConfigShapes(t *testing.T) {
	root := newLedger(t)
	file := filepath.Join(root, "kanban", "config.yaml")
	cfg := configText(t, root)
	os.WriteFile(file, []byte(strings.Replace(cfg, "phases: []\n", "phases: a\n", 1)), 0o644)
	if msg := kanbanFails(t, root, "", "phase", "add", "a", "t"); !strings.Contains(msg, "phases is not a list") {
		t.Errorf("phase add with phases: a: %q", msg)
	}
	if msg := kanbanFails(t, root, "", "add", "x", "--phase", "a"); !strings.Contains(msg, "phases is not a list") {
		t.Errorf("add --phase with phases: a: %q", msg)
	}
	os.WriteFile(file, []byte(strings.Replace(cfg, "phases: []\n", "", 1)), 0o644)
	kanban(t, root, "phase", "add", "a", "t")
	if got := configText(t, root); !strings.Contains(got, "phases:\n  - id: a\n    title: t\n") {
		t.Errorf("phase add with no phases key:\n%s", got)
	}
}

// kanban phase rm takes away the row it names, not the last one, and keeps the others in order.
func TestPhaseRmKeepsTheOtherRows(t *testing.T) {
	root := newLedger(t)
	for _, id := range []string{"z", "a", "b"} {
		kanban(t, root, "phase", "add", id, "T"+id)
	}
	kanban(t, root, "phase", "rm", "a")
	if cfg := configText(t, root); !strings.Contains(cfg, "phases:\n  - id: z\n    title: Tz\n  - id: b\n    title: Tb\n") {
		t.Errorf("phase rm a of z, a, b:\n%s", cfg)
	}
	kanban(t, root, "phase", "rm", "z")
	if cfg := configText(t, root); !strings.Contains(cfg, "phases:\n  - id: b\n    title: Tb\n") || strings.Contains(cfg, "id: z") {
		t.Errorf("phase rm z of z, b:\n%s", cfg)
	}
}

// kanban phase rm can't count the issues when issues/ or an issue's folder can't be read, so it refuses.
func TestPhaseRmRefusesWhatItCantRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a folder without the read bit")
	}
	for _, name := range []string{"issues", "issues/W-0002"} {
		t.Run(name, func(t *testing.T) {
			root := newLedger(t)
			kanban(t, root, "phase", "add", "a", "t")
			kanban(t, root, "add", "x", "--phase", "a")
			dir := filepath.Join(root, "kanban", name)
			os.Chmod(dir, 0o000)
			defer os.Chmod(dir, 0o755)
			before := configText(t, root)
			msg := kanbanFails(t, root, "", "phase", "rm", "a")
			if !strings.Contains(msg, "can't") {
				t.Errorf("phase rm a with %s unreadable: %q", name, msg)
			}
			if configText(t, root) != before {
				t.Errorf("phase rm a with %s unreadable changed config.yaml", name)
			}
		})
	}
}

// A write that would leave an alias without its anchor is refused, and config.yaml stays readable.
func TestPhaseKeepsConfigReadable(t *testing.T) {
	for name, c := range map[string]struct {
		phases, extra string
		argv          []string
	}{
		"rm an anchored row":           {"phases:\n  - &a {id: P1, title: one}\n  - {id: P2, title: two}\n", "note: *a\n", []string{"phase", "rm", "P1"}},
		"rm an anchored row in a list": {"phases: [&a {id: P1, title: one}, *a]\n", "", []string{"phase", "rm", "P1"}},
		"rm a row with an anchored id": {"phases:\n  - {id: &i P1, title: one}\n", "note: *i\n", []string{"phase", "rm", "P1"}},
		"set an anchored title":        {"phases:\n  - {id: P1, title: &t one}\n", "note: *t\n", []string{"phase", "set", "P1", "title=two"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := newLedger(t)
			file := filepath.Join(root, "kanban", "config.yaml")
			cfg := strings.Replace(configText(t, root), "phases: []\n", c.phases, 1) + c.extra
			os.WriteFile(file, []byte(cfg), 0o644)
			kanban(t, root, "list")
			kanbanFails(t, root, "", c.argv...)
			if configText(t, root) != cfg {
				t.Errorf("a refused write changed config.yaml:\n%s", configText(t, root))
			}
			kanban(t, root, "list")
		})
	}
}

// issues/ that is a file, not a folder, can't be counted either; issues/ that isn't there holds no issue.
func TestPhaseRmIssuesNotAFolder(t *testing.T) {
	root := newLedger(t)
	kanban(t, root, "phase", "add", "a", "t")
	dir := filepath.Join(root, "kanban", "issues")
	os.RemoveAll(dir)
	os.WriteFile(dir, []byte("x\n"), 0o644)
	if msg := kanbanFails(t, root, "", "phase", "rm", "a"); !strings.Contains(msg, "kanban/issues can't be read") {
		t.Errorf("phase rm a with issues/ a file: %q", msg)
	}
	os.Remove(dir)
	kanban(t, root, "phase", "rm", "a")
}

// issues/ that is a symbolic link whose target isn't there (or never resolves) is not "no issues":
// the target may come back holding issues in the phase.
func TestPhaseRmIssuesDanglingLink(t *testing.T) {
	for name, link := range map[string]func(dir string) string{
		"to nothing":           func(dir string) string { return filepath.Join(filepath.Dir(dir), "gone") },
		"to a link to nothing": func(dir string) string { mid := dir + ".mid"; os.Symlink(dir+".gone", mid); return mid },
		"to itself":            func(dir string) string { return dir },
	} {
		t.Run(name, func(t *testing.T) {
			root := newLedger(t)
			kanban(t, root, "phase", "add", "a", "t")
			dir := filepath.Join(root, "kanban", "issues")
			os.RemoveAll(dir)
			if err := os.Symlink(link(dir), dir); err != nil {
				t.Fatal(err)
			}
			before := configText(t, root)
			if msg := kanbanFails(t, root, "", "phase", "rm", "a"); !strings.Contains(msg, "kanban/issues can't be read") {
				t.Errorf("phase rm a with issues/ a link %s: %q", name, msg)
			}
			if configText(t, root) != before {
				t.Errorf("a refused rm changed config.yaml:\n%s", configText(t, root))
			}
		})
	}
}
