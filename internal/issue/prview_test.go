package issue

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// prViewFn は、gh pr view の1種類の読みだけに答える偽の gh の関数（internal/dispatcher/prview_test.go の写し。振る舞いの説明は
// そちら）。--json の欄を字面で照らさず、目印の欄を持つ読みにだけ、答えの元から求めた欄を jq で切って答える。
//
//	pr_view <読む PR> <目印の欄> <ほかの読みの目印の欄（空白で区切る。無ければ空）> <答えの元の JSON> "$@"
const prViewFn = `pr_view() {
  want=$1 mark=$2 other=$3 src=$4; shift 4
  [ "$1 $2" = "pr view" ] || { echo "unexpected gh $*" >&2; exit 99; }
  t=$3 r= f= q= p=
  for a; do case $p in --json) f=$a ;; -q|--jq) q=$a ;; --repo|-R) r=$a ;; esac; p=$a; done
  [ -z "$r" ] || t="$t $r"
  has() { case ",$f," in *",$1,"*) ;; *) return 1 ;; esac; }
  has "$mark" || { echo "unexpected gh $*" >&2; exit 99; }
  for o in $other; do ! has "$o" || { echo "unexpected gh $*" >&2; exit 99; }; done
  [ "$t" = "$want" ] || { echo "no answer for gh $*" >&2; exit 1; }
  o=$(printf '%s\n' "$src" | jq -c --arg f "$f" '. as $v | reduce ($f | split(","))[] as $k ({}; .[$k] = $v[$k])') || exit 1
  if [ -n "$q" ]; then printf '%s\n' "$o" | jq -r "$q"; else printf '%s\n' "$o"; fi
}
`

// 写しの prViewFn も、欄の並びと足した欄に依らずに求めた欄だけを答え、目印の欄の無い読み・ほかの読みの目印の欄を持つ読みは 99、
// 読む PR が違えば 1 で落ちる（TestGuardLostUnreadRuleset が置く形で打つ）。
func TestPRViewFnIgnoresFields(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq が無い")
	}
	const sha = "0123456789abcdef0123456789abcdef01234567"
	gh := filepath.Join(t.TempDir(), "gh")
	body := "#!/bin/sh\n" + prViewFn + `case "$*" in
  "pr view "*) pr_view '7 example/app' headRefOid mergeCommit '{"state":"OPEN","headRefOid":"` + sha + `"}' "$@" ;;
  *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
`
	if err := os.WriteFile(gh, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args, want string
		code       int
	}{
		{"pr view 7 --repo example/app --json state,headRefOid", `{"state":"OPEN","headRefOid":"` + sha + `"}`, 0},
		{"pr view 7 --repo example/app --json isDraft,headRefOid,state", `{"isDraft":null,"headRefOid":"` + sha + `","state":"OPEN"}`, 0},
		{"pr view 7 --json headRefOid --repo example/app -q .headRefOid", sha, 0},
		{"pr view 7 --repo example/app --json state", "", 99},
		{"pr view 7 --repo example/app --json state,mergeCommit,headRefOid", "", 99},
		{"pr view 7 --repo example/other --json state,headRefOid", "", 1},
		{"pr view 8 --repo example/app --json state,headRefOid", "", 1},
		{"pr list --repo example/app --json headRefOid", "", 99},
	} {
		out, err := exec.Command(gh, strings.Fields(c.args)...).Output()
		code := 0
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); code != c.code || got != c.want {
			t.Errorf("gh %s: %q（終了コード %d。%q と %d のはず）", c.args, got, code, c.want, c.code)
		}
	}
}
