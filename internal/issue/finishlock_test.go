package issue

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/ledger"
)

const finishLockKanban = `#!/bin/sh
printf 'kanban %s\n' "$*" >>"$LOG"
case $1 in
  list) echo '[{"id":"T-0001","status":"review","title":"t"}]' ;;
  questions) echo '[]' ;;
  done) echo "$2 done" ;;
  *) echo "unexpected kanban $1" >&2; exit 9 ;;
esac
`

const finishLockHc = `#!/bin/sh
printf 'hc %s\n' "$*" >>"$LOG"
case $1 in
  ls) echo '{"terminals":[]}' ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

// 別プロセスの andon issue finish は、課題の鍵（lockIssues）を取ってから片付ける。偽の andon も同じ鍵を待ってから記録する。
const finishLockAndon = `#!/bin/sh
flock "$ISSUE_LOCK" true
printf 'andon %s\n' "$*" >>"$LOG"
`

// merge は課題の鍵を持ったまま、マージした課題を片付ける。片付けを別プロセスの andon issue finish にすると、その finish が
// 同じ鍵を待って止まる。鍵を持った状態で、片付けが時間内に done まで進み、andon を打たないことを見る。
func TestFinishHoldingIssueLockDoesNotWaitForItself(t *testing.T) {
	for _, c := range []string{"git", "sh", "flock"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s が無い", c)
		}
	}
	tmp := t.TempDir()
	bin, log := filepath.Join(tmp, "bin"), filepath.Join(tmp, "log")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"kanban": finishLockKanban, "hc": finishLockHc, "andon": finishLockAndon} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("ANDON_WORKSPACE", tmp)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("LOG", log)
	t.Setenv("ISSUE_LOCK", issueLockPath("x"))

	unlock, err := lockIssues("x")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	other := exec.Command("andon", "issue", "finish", "T-0001")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- other.Wait() }()
	select {
	case err := <-waited:
		t.Fatalf("課題の鍵を持つ間に、別プロセスの finish（偽の andon）が鍵を待たずに終わった（err=%v）。この検査は何も見ていない", err)
	case <-time.After(300 * time.Millisecond):
	}
	other.Process.Kill()
	<-waited
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	c := &ctx{l: &ledger.Ledger{Root: tmp, Slug: "x", Dir: filepath.Join(tmp, "kanban")}, id: "T-0001",
		issue: ledger.Issue{"id": "T-0001", "status": "review", "title": "t"}}
	var out bytes.Buffer
	done := make(chan string, 1)
	go func() { done <- c.finishHoldingIssueLock(&out) }()
	select {
	case why := <-done:
		if why != "" {
			t.Fatalf("片付けに失敗した: %s（出力 %q）", why, out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("課題の鍵を持ったまま片付けると止まった。片付けを別プロセスにすると、同じ鍵を待って止まる")
	}
	got := read(t, log)
	if !strings.Contains(got, "kanban done T-0001\n") {
		t.Errorf("kanban を done にしていない: %q", got)
	}
	if strings.Contains(got, "andon ") {
		t.Errorf("片付けに andon を打った（別プロセスの finish は課題の鍵を待って止まる）: %q", got)
	}
}

// merge と settle は課題の鍵を持ったまま、マージした課題を片付ける。片付けの道（approve・closeAndFinish）が
// finishHoldingIssueLock を通ることと、internal/issue のどこも andon を別プロセスで打たないことを、ソースで見る。
// 上のテストは finishHoldingIssueLock の中身を見て、これは呼び手を見る。
func TestMergedIssuesFinishThroughHeldLock(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	callers := map[string]bool{"approve": false, "closeAndFinish": false}
	parsed := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		parsed++
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "finishHoldingIssueLock" {
					if _, want := callers[fn.Name.Name]; want {
						callers[fn.Name.Name] = true
					}
				}
				if andonProcess(call) {
					t.Errorf("%s の %s が andon を別プロセスで打つ（課題の鍵を持つ merge・settle から打つと、同じ鍵を待って止まる）", name, fn.Name.Name)
				}
				return true
			})
		}
	}
	if parsed == 0 {
		t.Fatal("internal/issue のソースを1つも読めない（この検査は何も見ていない）")
	}
	for fn, ok := range callers {
		if !ok {
			t.Errorf("%s がマージした課題を finishHoldingIssueLock で片付けていない（課題の鍵を持ったまま同じプロセスで片付ける）", fn)
		}
	}
}

// andonProcess は call が andon を別プロセスで起動する形か: exec か spawn の関数に "andon" の文字列を渡す呼び出しと、os.Executable()。
func andonProcess(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	switch pkg.Name {
	case "os":
		return sel.Sel.Name == "Executable"
	case "exec", "spawn":
		for _, a := range call.Args {
			if v, ok := a.(*ast.BasicLit); ok && v.Kind == token.STRING && (v.Value == `"andon"` || v.Value == "`andon`") {
				return true
			}
		}
	}
	return false
}

func TestAndonProcess(t *testing.T) {
	for src, want := range map[string]bool{
		`exec.Command("andon", "issue", "finish", id)`:        true,
		`spawn.OutputIn(dir, nil, "", "andon", "issue", "x")`: true,
		"exec.Command(`andon`, \"issue\")":                    true,
		`os.Executable()`:                                     true,
		`exec.Command("kanban", "done", id)`:                  false,
		`fmt.Sprintf("andon issue %s", id)`:                   false,
		`filepath.Join(dir, "andon", "stop-check")`:           false,
	} {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := andonProcess(e.(*ast.CallExpr)); got != want {
			t.Errorf("andonProcess(%s) = %v, want %v", src, got, want)
		}
	}
}
