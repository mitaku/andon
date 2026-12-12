package dispatcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Chief of Staff の端末が live でも、top-level の argv も前に出ているものも引数の無いシェルなら留守と読む。
// 前に Claude Code が出ている端末と、どちらとも言えない端末（再開の途中など）は、いると読む（ADR-0082 決めたこと 13・受け入れ条件 11）。
func TestCosDownBareShell(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte("#!/bin/sh\n[ \"$1\" = get ] || exit 9\necho \"$FAKE_GET\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, c := range []struct {
		name, get string
		away      bool
	}{
		{"素のシェルに戻った", `{"state":"live","argv":["/bin/bash"],"foreground":{"name":"bash","argv":["/bin/bash"]}}`, true},
		{"Claude Code が動いている", `{"state":"live","argv":["sh","-c","claude"],"status":{"app":"claude-code"},"foreground":{"name":"claude","argv":["claude"]}}`, false},
		{"その場で戻った", `{"state":"live","pid":7,"labels":{"resumed":"7"},"argv":["/bin/bash"],"status":{"app":"claude-code"},"foreground":{"name":"claude","argv":["claude","--resume","x"]}}`, false},
		{"再開の途中", `{"state":"live","argv":["/bin/bash"],"foreground":{"name":"bash","argv":["/bin/bash","-lic","exec \"$1\" __resume \"$2\" --first"]}}`, false},
		{"前に出ているものが取れない", `{"state":"live","argv":["/bin/bash"]}`, false},
		{"前に Claude Code・top-level がシェル（resumed なし）", `{"state":"live","argv":["/bin/bash"],"status":{"app":"claude-code"},"foreground":{"name":"claude","argv":["claude"]}}`, false},
		{"live でない", `{"state":"finished","argv":["sh","-c","claude"]}`, true},
		// 形の違う欄（status が文字列）でも、live ならいると読む（確かめられないとも読まない）
		{"status が文字列", `{"state":"live","status":"idle"}`, false},
		{"status が文字列で素のシェル", `{"state":"live","status":"idle","argv":["/bin/bash"],"foreground":{"argv":["/bin/bash"]}}`, false},
	} {
		t.Setenv("FAKE_GET", c.get)
		reason, unsure := cosDown("t42")
		if unsure != "" {
			t.Errorf("%s: 確かめられないと読んだ: %s", c.name, unsure)
		}
		if got := reason != ""; got != c.away {
			t.Errorf("%s: 留守=%v（%v のはず）: %q", c.name, got, c.away, reason)
		}
		if c.away && !strings.Contains(reason, "t42") {
			t.Errorf("%s: 理由に端末が無い: %q", c.name, reason)
		}
	}
}
