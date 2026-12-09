package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// kanban phase add / set / rm write config.yaml phases, one row at a time (ADR-0075 decision 14).
// An issue's phase must name a row: kanban add --phase and kanban set phase= refuse an id that isn't there.

const phaseUsage = `usage: kanban phase add <id> "<title>" | kanban phase set <id> title="<title>" | kanban phase rm <id>`

// phaseSeq is config.yaml's phases: nil when the key is absent or null, an error when it isn't a list.
func phaseSeq(d *doc) (*yaml.Node, error) {
	n := d.get("phases")
	switch {
	case isNull(n):
		return nil, nil
	case n.Kind != yaml.SequenceNode:
		return nil, fail("config.yaml phases is not a list")
	}
	return n, nil
}

// phaseRow is the row of seq whose id is id, or nil.
func phaseRow(seq *yaml.Node, id string) *yaml.Node {
	if seq == nil {
		return nil
	}
	for _, r := range seq.Content {
		if r = resolveAlias(r); r.Kind == yaml.MappingNode && (&doc{m: r}).str("id") == id {
			return r
		}
	}
	return nil
}

func readConfigDoc(root string) (*doc, string, error) {
	file := filepath.Join(ledgerDir(root), "config.yaml")
	if err := checkNoLink(file, true); err != nil {
		return nil, "", err
	}
	d, err := readDoc(file)
	if err != nil {
		return nil, "", err
	}
	return d, file, nil
}

// checkPhase refuses a phase that config.yaml phases has no row for. An empty phase is no phase. Call it under the lock,
// so kanban phase rm can't take the row away in between.
func checkPhase(root, phase string) error {
	if phase == "" {
		return nil
	}
	d, _, err := readConfigDoc(root)
	if err != nil {
		return err
	}
	seq, err := phaseSeq(d)
	if err != nil {
		return err
	}
	if phaseRow(seq, phase) == nil {
		return fail("phase %s is not in config.yaml phases (kanban phase add %s \"<title>\" adds it)", phase, phase)
	}
	return nil
}

func cmdPhase(e env, a args) error {
	if len(a.rest) < 2 || a.rest[1] == "" {
		return fail(phaseUsage)
	}
	verb, id := a.rest[0], a.rest[1]
	var title string
	switch {
	case verb == "add" && len(a.rest) == 3:
		title = a.rest[2]
	case verb == "set" && len(a.rest) == 3:
		k, v, ok := strings.Cut(a.rest[2], "=")
		if !ok || k != "title" {
			return fail("kanban phase set changes title only: kanban phase set %s title=\"<title>\"", id)
		}
		title = v
	case verb == "rm" && len(a.rest) == 2:
	default:
		return fail(phaseUsage)
	}
	if verb != "rm" && strings.TrimSpace(title) == "" {
		return fail("a phase needs a title")
	}
	if verb == "add" && (strings.TrimSpace(id) != id || strings.ContainsAny(id, ",\n")) {
		return fail("phase id %q must have no spaces at either end, no comma and no line break", id)
	}
	err := withLock(e.root, lockWait, func() error {
		d, file, err := readConfigDoc(e.root)
		if err != nil {
			return err
		}
		seq, err := phaseSeq(d)
		if err != nil {
			return err
		}
		row := phaseRow(seq, id)
		switch verb {
		case "add":
			if row != nil {
				return fail("phase %s is already in config.yaml phases", id)
			}
			if seq == nil {
				seq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
				d.set("phases", seq)
			}
			if len(seq.Content) == 0 {
				seq.Style = 0 // phases: [] becomes a block list, a row per item
			}
			seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map",
				Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: "id"}, strNode(id), {Kind: yaml.ScalarNode, Value: "title"}, strNode(title)}})
		case "set":
			if row == nil {
				return fail("phase %s is not in config.yaml phases", id)
			}
			(&doc{m: row}).setStr("title", title)
		case "rm":
			if row == nil {
				return fail("phase %s is not in config.yaml phases", id)
			}
			// allTasks reads an unreadable issues/ as no issues; that would let rm take away a row issues still have.
			// Only an issues/ that is not there at all holds no issue: Lstat first, so a link whose target is gone
			// (ReadDir says "not exist" for it) is refused like any other issues/ kanban can't read.
			dir := issuesDir(e.root)
			if _, err := os.Lstat(dir); err == nil || !os.IsNotExist(err) {
				if _, err := os.ReadDir(dir); err != nil {
					return fail("kanban/issues can't be read (%s), so kanban can't tell whether an issue is in phase %s", err, id)
				}
			}
			n := 0
			for _, t := range allTasks(e.root) {
				if t.broken != "" {
					return fail("issue %s can't be read (%s), so kanban can't tell whether it is in phase %s", t.id, t.broken, id)
				}
				if t.d.str("phase") == id {
					n++
				}
			}
			if n > 0 {
				return fail("phase %s is the phase of %d %s (done ones count too); kanban phase rm takes away only a row no issue has", id, n, plural(n, "issue", "issues"))
			}
			for i, r := range seq.Content {
				if resolveAlias(r) == row {
					seq.Content = append(seq.Content[:i], seq.Content[i+1:]...)
					break
				}
			}
		}
		// An alias elsewhere may point at an anchor in what changed; written, config.yaml would no longer parse.
		out := d.encode()
		if _, err := parseDoc(out); err != nil {
			return fail("kanban phase %s %s would leave config.yaml unreadable (%s); an alias points into the row, so change it by hand", verb, id, firstLine(err.Error()))
		}
		if err := writeAtomic(file, out); err != nil {
			return err
		}
		change := &omap{}
		if verb == "rm" {
			change.set("phases."+id, nil)
		} else {
			change.set("phases."+id, title)
		}
		entry := &omap{}
		entry.set("at", now())
		entry.set("by", who())
		entry.set("config", change)
		return appendEntry(e.root, entry)
	})
	if err != nil {
		return err
	}
	shown := &omap{}
	shown.set("id", id)
	text := fmt.Sprintf("phase %s removed", id)
	if verb == "rm" {
		shown.set("removed", true)
	} else {
		shown.set("title", title)
		text = fmt.Sprintf("phase %s: %s", id, title)
	}
	e.out(a, shown, text)
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
