//go:build linux

package spawn

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// scopeHc は、get に body を答え、label を記録する偽の hc を PATH の先頭に置き、記録を読む関数を返す。hang の command は返らない。
func scopeHc(t *testing.T, body, hang string) func() string {
	t.Helper()
	d := t.TempDir()
	hc := fmt.Sprintf("#!/bin/sh\n[ \"$1\" != '%s' ] || exec sleep 30\ncase $1 in get) cat '%s/get' ;; label) echo \"$*\" >>'%s/log' ;; *) exit 9 ;; esac\n", hang, d, d)
	for name, b := range map[string]string{"hc": hc, "get": body} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(b), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", d+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() string {
		b, err := os.ReadFile(filepath.Join(d, "log"))
		if err != nil {
			return ""
		}
		return string(b)
	}
}

func scopeProg(t *testing.T, addr, scope string) int {
	t.Helper()
	c := exec.Command("sleep", "600")
	c.Env = append(os.Environ(), "HC_SCOPE="+scope, "HC_TERMINAL_ID="+addr)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.Process.Kill()
		c.Wait()
	})
	return c.Process.Pid
}

// RecordScope は、今の印がもう控えてあれば何もせずに通り、控えがあっても今の印を読めなければ理由を返す。
func TestRecordScope(t *testing.T) {
	pid, other := scopeProg(t, "t1", "s1"), scopeProg(t, "t2", "s2")
	for _, c := range []struct {
		name, get, label string
		ok               bool
	}{
		{"控えが無い", fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, pid), "label t1 scope=s1\n", true},
		{"もう控えてある", fmt.Sprintf(`{"state":"live","pid":%d,"labels":{"scope":"s1"}}`, pid), "", true},
		{"前の印に足す", fmt.Sprintf(`{"state":"live","pid":%d,"labels":{"scope":"s0"}}`, pid), "label t1 scope=s0 s1\n", true},
		{"控えは在るが、今の印の番号が違う", fmt.Sprintf(`{"state":"live","pid":%d,"labels":{"scope":"s0"}}`, other), "", false},
		{"控えは在るが、pid が無い", `{"state":"live","labels":{"scope":"s0"}}`, "", false},
		{"控えの在る終わった端末", `{"state":"finished","labels":{"scope":"s0"}}`, "", true},
		{"控えの無い終わった端末", `{"state":"finished","labels":{}}`, "", false},
		{"返事が壊れている", `{`, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			log := scopeHc(t, c.get, "")
			if err := RecordScope("t1"); (err == nil) != c.ok || log() != c.label {
				t.Fatalf("err=%v label=%q", err, log())
			}
		})
	}
}

// hc が返らなくても、期限で止めて理由を返す（dispatcher の見回りを止めない）。
func TestRecordScopeTimesOut(t *testing.T) {
	old := ScopeWait
	ScopeWait = 300 * time.Millisecond
	t.Cleanup(func() { ScopeWait = old })
	pid := scopeProg(t, "t1", "s1")
	for _, hang := range []string{"get", "label"} {
		scopeHc(t, fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, pid), hang)
		start := time.Now()
		if err := RecordScope("t1"); err == nil || !strings.Contains(err.Error(), "hc "+hang) || time.Since(start) > 10*time.Second {
			t.Errorf("hc %s が返らないとき: err=%v %v", hang, err, time.Since(start))
		}
	}
}
