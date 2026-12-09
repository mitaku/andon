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
