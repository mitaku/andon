package dispatcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// prViewFn は、gh pr view の1種類の読みだけに答える一度きりの偽の gh の関数（internal/issue/prview_test.go に同じ写しがある）。
// --json の欄を字面で照らさない。欄と -q（--jq）の式と --repo を引数から読み、読みの種類を目印の欄で上から決める（tests/andon-dispatcher.sh の
// 偽の gh と同じ順。mergeCommit と statusCheckRollup は settle、mergeCommit と mergedAt は outcome、URL の mergeCommit は impact、ほかの
// mergeCommit は reread、commits は corrections、isDraft は gate、autoMergeRequest は view、baseRefOid は base、-q の読みは view、-q の無い
// headRefOid は poll、baseRefName は prev。手本は baseRefOid の読みを持たないので、base はここで足した）。置いた種類の読みにだけ、答えの元
// から求めた欄を jq で切って答える（元に無い欄は null）。読みに、ほかの読みの目印でない欄を足しても答えは変わらない。ほかの読みの目印の
// 欄を足した読み・--json の無い読み・pr view でない呼び出しは 99、読む PR（番号か URL と、あれば --repo）が違えば 1、答えの元が壊れて
// いれば 0 でない終了コードで落ちる。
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

// prViewGh は、prViewFn で1種類の読みだけに答える偽の gh の本文。pre は答える前に打つ行（呼び出しの記録・落とす印など）。
func prViewGh(pre, pr, kind, src string) string {
	return "#!/bin/sh\n" + pre + prViewFn + "pr_view " + shq(pr) + " " + shq(kind) + " " + shq(src) + " \"$@\"\n"
}

func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// 一度きりの偽の gh の pr view は、欄の並びと、ほかの読みの目印でない欄を足すことに依らずに、求めた欄だけを答え、-q の式を当てる。
// ほかの読みの目印の欄を足した読み（反論の段で本体を壊して素通りした settle・gate の形を含む）・--json の無い読み・知らない読み・
// pr view でない呼び出しは 99、読む PR が違えば 1、壊れた答えの元は 0 でない終了コードで落ちる。
func TestPRViewGhIgnoresFields(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq が無い")
	}
	const sha = "0123456789abcdef0123456789abcdef01234567"
	bin := t.TempDir()
	put := func(name, body string) string {
		p := filepath.Join(bin, name)
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	url := put("gh-url", prViewGh("", "https://github.com/example/app/pull/7", "base", `{"baseRefOid":"`+sha+`"}`))
	num := put("gh-num", prViewGh("", "7 example/app", "poll", `{"state":"OPEN","headRefOid":"`+sha+`"}`))
	broken := put("gh-broken", prViewGh("", "7 example/app", "poll", `{"state":`))
	quote := put("gh-quote", prViewGh("", "7 example/app", "view", `{"title":"it's"}`))
	run := func(gh, args string) (string, int) {
		out, err := exec.Command(gh, strings.Fields(args)...).Output()
		code := 0
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out)), code
	}
	for _, c := range []struct {
		gh, args, want string
		code           int
	}{
		{url, "pr view https://github.com/example/app/pull/7 --json baseRefOid -q .baseRefOid", sha, 0},
		{url, "pr view https://github.com/example/app/pull/7 --json url,baseRefOid,state --jq .baseRefOid", sha, 0},
		{url, "pr view https://github.com/example/app/pull/7 --json state,baseRefOid", `{"state":null,"baseRefOid":"` + sha + `"}`, 0},
		{url, "pr view https://github.com/example/app/pull/7 --json headRefOid,baseRefOid -q .baseRefOid", sha, 0},
		{url, "pr view https://github.com/example/app/pull/7 --json baseRefOid,mergeCommit,mergedAt,commits,statusCheckRollup -q .baseRefOid", "", 99},
		{url, "pr view https://github.com/example/app/pull/7 --json baseRefOid,mergeCommit -q .baseRefOid", "", 99},
		{url, "pr view https://github.com/example/app/pull/7 --json baseRefOid,commits -q .baseRefOid", "", 99},
		{url, "pr view https://github.com/example/app/pull/7 --json baseRefOid,isDraft -q .baseRefOid", "", 99},
		{url, "pr view https://github.com/example/app/pull/7 --json baseRefOid,autoMergeRequest -q .baseRefOid", "", 99},
		{url, "pr view https://github.com/example/app/pull/7 --json state -q .state", "", 99},
		{url, "pr view https://github.com/example/app/pull/7 -q .baseRefOid", "", 99},
		{url, "pr view https://github.com/example/app/pull/7 --json baseRefOidX -q .baseRefOidX", "", 99},
		{url, "pr diff https://github.com/example/app/pull/7 --json baseRefOid", "", 99},
		{url, "pr view https://github.com/example/app/pull/8 --json baseRefOid -q .baseRefOid", "", 1},
		{url, "pr view https://github.com/example/app/pull/7 --repo example/app --json baseRefOid -q .baseRefOid", "", 1},
		{num, "pr view 7 --repo example/app --json state,headRefOid", `{"state":"OPEN","headRefOid":"` + sha + `"}`, 0},
		{num, "pr view 7 --repo example/app --json headRefOid,url,state", `{"headRefOid":"` + sha + `","url":null,"state":"OPEN"}`, 0},
		{num, "pr view 7 --json state,headRefOid --repo example/app", `{"state":"OPEN","headRefOid":"` + sha + `"}`, 0},
		{num, "pr view 7 -R example/app --json headRefOid", `{"headRefOid":"` + sha + `"}`, 0},
		{num, "pr view 7 --repo example/app --json state,headRefOid,statusCheckRollup,autoMergeRequest,isDraft", "", 99},
		{num, "pr view 7 --repo example/app --json headRefOid,isDraft,state", "", 99},
		{num, "pr view 7 --repo example/app --json headRefOid,autoMergeRequest", "", 99},
		{num, "pr view 7 --repo example/app --json state,mergeCommit,headRefOid", "", 99},
		{num, "pr view 7 --repo example/app --json headRefOid,commits", "", 99},
		{num, "pr view 7 --repo example/app --json headRefOid,baseRefOid", "", 99},
		{num, "pr view 7 --repo example/app --json state,headRefOid -q .state", "", 99},
		{num, "pr view 7 --repo example/other --json state,headRefOid", "", 1},
		{num, "pr view 7 --json state,headRefOid", "", 1},
		{num, "pr view 9 --repo example/app --json state,headRefOid", "", 1},
		{broken, "pr view 7 --repo example/app --json state,headRefOid", "", 1},
		{quote, "pr view 7 --repo example/app --json title -q .title", "it's", 0},
		{quote, "pr view 7 --repo example/app --json title", `{"title":"it's"}`, 0},
	} {
		if got, code := run(c.gh, c.args); code != c.code || got != c.want {
			t.Errorf("%s %s: %q（終了コード %d。%q と %d のはず）", filepath.Base(c.gh), c.args, got, code, c.want, c.code)
		}
	}
}
