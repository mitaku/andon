package issue

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// prViewFn は、gh pr view の1種類の読みだけに答える偽の gh の関数（internal/dispatcher/prview_test.go の写し。読みの種類の決め方と
// 振る舞いの説明はそちら。写しが同じことは TestPRViewFnIgnoresFields が見る）。--json の欄を字面で照らさず、読みの種類を目印の欄で
// 上から決め、置いた種類の読みにだけ、答えの元から求めた欄を jq で切って答える。
//
//	pr_view <読む PR> <読みの種類> <答えの元の JSON> "$@"
const prViewFn = `pr_view() {
  want=$1 kind=$2 src=$3; shift 3
  [ "$1 $2" = "pr view" ] || { echo "unexpected gh $*" >&2; exit 99; }
  t=$3 r= f= q= p=
  for a; do case $p in --json) f=$a ;; -q|--jq) q=$a ;; --repo|-R) r=$a ;; esac; p=$a; done
  [ -z "$r" ] || t="$t $r"
  case "$t" in https://*) u=1 ;; *) u= ;; esac
  has() { case ",$f," in *",$1,"*) ;; *) return 1 ;; esac; }
  k=
  if [ -z "$f" ]; then :
  elif has mergeCommit; then
    if has statusCheckRollup; then k=settle; elif has mergedAt; then k=outcome
    elif [ -n "$u" ]; then [ -n "$q" ] || k=impact
    else k=reread; fi
  elif has commits; then k=corrections
  elif has isDraft; then k=gate
  elif has autoMergeRequest; then k=view
  elif has baseRefOid; then k=base
  elif [ -n "$q" ]; then if has headRefOid || has headRefName || [ -z "$u" ]; then k=view; fi
  elif has headRefOid; then k=poll
  elif has baseRefName; then k=prev
  else k=view; fi
  [ -n "$k" ] && [ "$k" = "$kind" ] || { echo "unexpected gh $*" >&2; exit 99; }
  [ "$t" = "$want" ] || { echo "no answer for gh $*" >&2; exit 1; }
  o=$(printf '%s\n' "$src" | jq -c --arg f "$f" '. as $v | reduce ($f | split(","))[] as $k ({}; .[$k] = $v[$k])') || exit 1
  if [ -n "$q" ]; then printf '%s\n' "$o" | jq -r "$q"; else printf '%s\n' "$o"; fi
}
`

// 写しの prViewFn は internal/dispatcher の元と同じで、欄の並びと、ほかの読みの目印でない欄を足すことに依らずに求めた欄だけを答える。
// ほかの読みの目印の欄を足した読みは 99、読む PR が違えば 1 で落ちる（TestGuardLostUnreadRuleset が置く形で打つ）。
func TestPRViewFnIgnoresFields(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq が無い")
	}
	src, err := os.ReadFile(filepath.Join("..", "dispatcher", "prview_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "const prViewFn = `"+prViewFn+"`") {
		t.Error("prViewFn が internal/dispatcher/prview_test.go の元と違う")
	}
	const sha = "0123456789abcdef0123456789abcdef01234567"
	gh := filepath.Join(t.TempDir(), "gh")
	body := "#!/bin/sh\n" + prViewFn + `case "$*" in
  "pr view "*) pr_view '7 example/app' poll '{"state":"OPEN","headRefOid":"` + sha + `"}' "$@" ;;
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
		{"pr view 7 --repo example/app --json headRefOid,url,state", `{"headRefOid":"` + sha + `","url":null,"state":"OPEN"}`, 0},
		{"pr view 7 --json headRefOid --repo example/app", `{"headRefOid":"` + sha + `"}`, 0},
		{"pr view 7 --repo example/app --json state,headRefOid,statusCheckRollup,autoMergeRequest,isDraft", "", 99},
		{"pr view 7 --repo example/app --json isDraft,headRefOid,state", "", 99},
		{"pr view 7 --repo example/app --json state,mergeCommit,headRefOid", "", 99},
		{"pr view 7 --repo example/app --json state,headRefOid -q .headRefOid", "", 99},
		{"pr view 7 --repo example/app --json state", "", 99},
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
