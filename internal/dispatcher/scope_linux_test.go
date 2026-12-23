//go:build linux

package dispatcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// scopeTerm は、端末 addr の hc get の返事を、印 scope と端末の番号 envAddr を環境に持つプロセスの pid で置く（端末の program の形）。
// labels は端末のラベルの JSON。
func (f *retryFixture) scopeTerm(addr, envAddr, scope, status, msg, labels string) {
	f.t.Helper()
	c := exec.Command("sleep", "600")
	c.Env = append(os.Environ(), "HC_SCOPE="+scope, "HC_TERMINAL_ID="+envAddr)
	if err := c.Start(); err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() {
		c.Process.Kill()
		c.Wait()
	})
	j := fmt.Sprintf(`{"state":"live","pid":%d,"status":{"state":%q,"msg":%q},"status_ms":%d,"turn":1,"labels":%s,"argv":["claude"]}`,
		c.Process.Pid, status, msg, f.t0.UnixMilli(), labels)
	if err := os.WriteFile(filepath.Join(f.d, addr+".json"), []byte(j), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// 使用量の上限で付け替えるとき、前の端末は印を控えてから止め、消さない（finish が終わった端末として引き、控えた印で、その端末が
// 残したプロセスを止める）。起動した端末の印も控える。
func TestFallbackKeepsPreviousTerminal(t *testing.T) {
	f := newFallback(t, "codex")
	f.scopeTerm("t50", "t50", "s50-now", "error", allowanceMsg, `{"scope":"s50-start"}`)
	f.scopeTerm("t60", "t60", "s60", "idle", "", `{}`)
	got := f.at(0, "")
	label, kill := slices.Index(got, "label t50 scope=s50-start s50-now"), slices.Index(got, "kill t50")
	run := slices.IndexFunc(got, func(c string) bool { return strings.HasPrefix(c, "run ") })
	if label < 0 || kill < 0 || run < 0 || label >= kill || kill >= run {
		t.Fatalf("前の端末の印を控えて（起動のときの控えも残して）から止め、そのあと起動していない: %q", got)
	}
	if hasPrefix(got, "rm ") {
		t.Fatalf("前の端末を消した（finish が印を読めない）: %q", got)
	}
	if !slices.Contains(got, "label t60 scope=s60") {
		t.Fatalf("起動した端末の印を控えない: %q", got)
	}
	if !strings.HasPrefix(got[len(got)-1], "kanban set S-7-r1 agent=t60 ") || strings.Contains(f.log.String(), "控えられない") {
		t.Fatalf("付け替えが終わっていないか、控えたのに控えられないと出した: %q %s", got, f.log.String())
	}
}

// 前の端末の今の印を控えられないときは、付け替えを止めず、控えに無い印のプロセスは finish で止めないとログに出す。番号の違う印は
// 控えない。起動のときの控えが在れば finish はその印のプロセスを止めるので、「前の端末が残したプロセスは止めない」とは言い切らない。
func TestFallbackWithoutScopeGoesOn(t *testing.T) {
	for _, c := range []struct{ name, envAddr, labels, broken, body string }{
		{"番号が違い、控えも無い", "t51", `{}`, "", ""},
		{"番号が違い、起動のときの控えは在る", "t51", `{"scope":"s50-start"}`, "", ""},
		{"hc label が落ちる", "t50", `{"scope":"s50-start"}`, "t50.labelfail", ""},
		{"印を読む hc get が落ちる", "t50", `{"scope":"s50-start"}`, "t50.getfail-at", "2"}, // 1 回目は見回りの読み
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFallback(t, "codex")
			f.scopeTerm("t50", c.envAddr, "s50-now", "error", allowanceMsg, c.labels)
			f.scopeTerm("t60", "t60", "s60", "idle", "", `{}`)
			if c.broken != "" {
				if err := os.WriteFile(filepath.Join(f.d, c.broken), []byte(c.body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got := f.at(0, "")
			if hasPrefix(got, "rm ") || !slices.Contains(got, "kill t50") || !hasPrefix(got, "run ") || (c.broken != "t50.labelfail" && hasPrefix(got, "label t50 ")) {
				t.Fatalf("番号の違う印を控えたか、付け替えを止めた: %q", got)
			}
			if l := f.log.String(); !strings.Contains(l, "前の端末 t50 の今の印（HC_SCOPE）を控えられない") || !strings.Contains(l, "控えに無い印のプロセスは finish で止めない") {
				t.Fatalf("控えられないことをログに出さないか、言い方が違う: %s", l)
			}
		})
	}
}

// ふだんの付け替え: 控えの印が今の印と同じなら、控え直さず、控えられないとも出さない。
func TestFallbackScopeAlreadyRecorded(t *testing.T) {
	f := newFallback(t, "codex")
	f.scopeTerm("t50", "t50", "s50", "error", allowanceMsg, `{"scope":"s50"}`)
	f.scopeTerm("t60", "t60", "s60", "idle", "", `{}`)
	if got := f.at(0, ""); hasPrefix(got, "label t50 ") || hasPrefix(got, "rm ") || !slices.Contains(got, "kill t50") || !hasPrefix(got, "run ") {
		t.Fatalf("同じ印を控え直したか、付け替えない: %q", got)
	}
	if strings.Contains(f.log.String(), "控えられない") {
		t.Fatalf("控えてあるのに控えられないと出した: %s", f.log.String())
	}
}

// レビュアーの起動（runReviewer）は、起動した端末の印をラベル scope に控える。読めなければログに出し、起動は続ける。
func TestRunReviewerRecordsScope(t *testing.T) {
	f := newFallback(t, "claude")
	f.scopeTerm("t60", "t60", "s60", "idle", "", `{}`)
	if _, _, err := f.p.runReviewer(f.p.tasks[0], "S-7-r1", "タイトル", "codex-review", "start", ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(f.sent(), "\n"); !slices.Contains(got, "label t60 scope=s60") {
		t.Fatalf("起動した端末の印を控えない: %q", got)
	}
	os.Remove(filepath.Join(f.d, "t60.json"))
	if s, _, err := f.p.runReviewer(f.p.tasks[0], "S-7-r1", "タイトル", "codex-review", "start", ""); err != nil || s.Address != "t60" {
		t.Fatalf("印を読めないだけで起動を失敗にした: %+v %v", s, err)
	}
	if !strings.Contains(f.log.String(), "S-7-r1: 端末の印を控えられない") {
		t.Fatalf("控えられないことをログに出さない: %s", f.log.String())
	}
}
