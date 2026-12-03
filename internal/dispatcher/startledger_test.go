package dispatcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// TestStartLedgerNamesTheWorktree: レビュアーの課題の kanban start は、detached worktree を --worktree で渡す
// （kanban が cwd の checkout を読むことに頼らない）。worktree が分からなければ kanban を打たない。
func TestStartLedgerNamesTheWorktree(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(d, "rec")
	fake := "#!/usr/bin/env bash\nprintf '%s|%s|%s|%s\\n' \"$*\" \"$PWD\" \"$KANBAN_ROOT\" \"$HC_TERMINAL_ID\" >>" + rec + "\n"
	if err := os.WriteFile(filepath.Join(bin, "kanban"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root, wt := filepath.Join(d, "projects", "sample-site"), filepath.Join(d, "wt", "sample-site-s-7-r1")
	p := &project{l: ledger.At(root)}

	if err := p.startLedger("S-0007-r1", "t50", ""); err == nil {
		t.Fatal("worktree が空なのに通った")
	}
	if _, err := os.Stat(rec); err == nil {
		t.Fatal("worktree が空なのに kanban を打った")
	}
	if err := p.startLedger("S-0007-r1", "t50", wt); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(b)), "|")
	if len(got) != 4 {
		t.Fatalf("偽の kanban の記録の形が違う: %q", b)
	}
	if want := "start S-0007-r1 --worktree " + wt; got[0] != want {
		t.Errorf("kanban の引数 = %q、want %q", got[0], want)
	}
	if got[1] == wt {
		t.Errorf("kanban を worktree の中で打った（cwd に頼っている）: %q", got[1])
	}
	if got[2] != root || got[3] != "t50" {
		t.Errorf("KANBAN_ROOT・HC_TERMINAL_ID = %q・%q、want %q・t50", got[2], got[3], root)
	}
}
