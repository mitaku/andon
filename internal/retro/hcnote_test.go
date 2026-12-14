package retro_test

import (
	"testing"

	"andon/internal/retro"
)

// hc が自分で打ち込む子の端末の知らせは、オーナーの文として集めない。知らせの後ろにオーナーの文が続けば残す。
func TestWrappedHcNote(t *testing.T) {
	for s, want := range map[string]bool{
		"<hc>t709 sample-pkg exited (exit 0). Read: hc read t709</hc>":                               true,
		"<hc>t72w sample-ck exited (exit 3). Last lines:\nA-0001 checks: x\nRead: hc read t72w</hc>": true,
		"<hc>t709 exited (exit 0). Read: hc read t709</hc>":                                          true,
		"<hc>t709 sample-pkg exited (signal 9). Read: hc read t709</hc>":                             true,
		"<hc>t9 x is blocked (permission). Read: hc read t9</hc>":                                    true,
		"<hc>vps/t3 build exited (exit 0). Read: hc read vps/t3</hc>":                                true,
		"<hc>t709 my build exited (exit 0). Read: hc read t709</hc>":                                 true,
		"<hc>t709\tsample-pkg exited (exit 0).</hc>":                                                 true,
		"<hc>t709  sample-pkg exited  (exit 0).</hc>":                                                true,
		"<HC>T709 sample-pkg exited (exit 0).</HC>":                                                  true,
		"<hc>\nt709 sample-pkg exited (exit 0).\n</hc>":                                              true,
		"<pasted_content id=\"1\">\n<pasted_content id=\"2\">\n<hc>t7 a exited (exit 0).</hc>":       true,
		"\ufeff<hc>t7 a exited (exit 0).</hc>":                                                       true,
		"<hc>t7 a exited (exit 0).</hc>\r\n":                                                         true,
		"<hc>t7 a exited (exit 0).</hc>\n<hc>t8 b exited (exit 1). Read: hc read t8</hc>":            true,
		"<pasted_content id=\"2\">\n<hc>t7 a exited (exit 1).</hc>\n</pasted_content id=\"2\">":      true,
		"<hc>t7 a exited (exit 0).</hc>\nそれと、そこは直して":                                                 false,
		"そこは直して\n<hc>t7 a exited (exit 0).</hc>":                                                     false,
		"<hc>t7 a exited (exit 0).</hc>\nそこは直して\n<hc>t8 b exited (exit 1).</hc>":                     false,
		"<hc>t9 x is blocked (permission).</hc>\n止まった理由を見て":                                          false,
		"<HC>T7 a exited (exit 0).</HC>\n直して":                                                        false,
		"<pasted_content id=\"1\">\n<pasted_content id=\"2\">\n<hc>t7 a exited (exit 0).</hc>\n直して":  false,
		"<hc>vps/t3 build exited (exit 0).</hc>\n<hc>t4 my build is blocked (x).</hc>":               true,
		"<hc> の包みは exited を見て外して":                                                                    false,
		"<hc>t7 a is blocked: read it, then answer with hc send</hc>":                                false,
		"":     false,
		"<hc>": false,
	} {
		if got := retro.WrappedText(s); got != want {
			t.Errorf("%q → %v", s, got)
		}
	}
}
