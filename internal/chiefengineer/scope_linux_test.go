//go:build linux

package chiefengineer

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// andon design start は、起動した端末の印 HC_SCOPE をラベル scope に控える（端末が finish の前に終わっても、finish が控えから印を読み、
// その端末が残したプロセスを止める）。pid の環境の端末の番号が違うか、控えられなければ、控えられないと出して起動は続ける。
func TestStartRecordsScope(t *testing.T) {
	for _, c := range []struct {
		name, addr, labelRC string
		recorded, warned    bool
	}{
		{"控える", "t42", "0", true, false},
		{"番号が違う", "t41", "0", false, true},
		{"hc label が落ちる", "t42", "1", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			prog := exec.Command("sleep", "600")
			prog.Env = append(os.Environ(), "HC_SCOPE=s42", "HC_TERMINAL_ID="+c.addr)
			if err := prog.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				prog.Process.Kill()
				prog.Wait()
			})
			t.Setenv("FAKE_GET", fmt.Sprintf(`{"state":"live","pid":%d,"labels":{}}`, prog.Process.Pid))
			t.Setenv("FAKE_LABEL_RC", c.labelRC)
			rc, _, errs := runMain("--repo", "github.com/example/sample-site", "Billing")
			if rc != 0 || !f.has("kanban start S-7 ") {
				t.Fatalf("起動を続けない: rc=%d err=%q calls=%q", rc, errs, f.calls())
			}
			if f.has("hc label t42 scope=s42") != c.recorded || strings.Contains(errs, "andon design start: 端末の印を控えられない") != c.warned {
				t.Fatalf("控え方か知らせ方が違う: err=%q calls=%q", errs, f.calls())
			}
		})
	}
}
