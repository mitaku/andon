package dispatcher

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// scriptedBody の gh pr view は、--json の欄を字面で照らさない。欄と -q の式を引数から読み、読みの種類を目印の欄で
// 上から決め（mergeCommit と mergedAt は結果の記録 outcome、commits は手直し corrections、head の欄の -q は view。
// tests/andon-dispatcher.sh の偽の gh と同じ順）、読む PR と種類で view が置いた答えの元を引いて、求めた欄だけを jq で
// 切って答える（元に無い欄は null）。読みに欄を足しても答えは変わらない。知らない種類は 99 で落ち、置いていない答えは 1
const scriptedBody = `#!/bin/sh
d=$FAKE_TOOLS
tool=${0##*/}
echo "$tool $*" >>"$d/calls"
if [ "$tool $1 $2" = "gh pr view" ]; then
  f= q= p=
  for a; do case $p in --json) f=$a ;; -q|--jq) q=$a ;; esac; p=$a; done
  has() { case ",$f," in *",$1,"*) ;; *) return 1 ;; esac; }
  t=$3; [ "$4" != --repo ] || t="$3 $5"
  case "$t" in https://*) u=1 ;; *) u= ;; esac
  r=
  if has mergeCommit; then ! has mergedAt || r=outcome
  elif has commits; then r=corrections
  elif [ -n "$q" ]; then if has headRefOid || has headRefName || [ -z "$u" ]; then r=view; fi
  fi
  [ -n "$r" ] || { echo "unexpected gh $*" >&2; exit 99; }
  echo "$r $t" >>"$d/reads"
  k=$(printf 'gh pr view %s %s' "$r" "$t" | md5sum | cut -c1-32)
  [ -e "$d/$k.out" ] || exit 1
  o=$(jq -c --arg f "$f" '. as $v | reduce ($f | split(","))[] as $k ({}; .[$k] = $v[$k])' "$d/$k.out") || exit 1
  if [ -n "$q" ]; then printf '%s\n' "$o" | jq -r "$q"; else printf '%s\n' "$o"; fi
  exit
fi
k=$(printf '%s %s' "$tool" "$*" | md5sum | cut -c1-32)
[ -e "$d/$k.out" ] || exit 1
cat "$d/$k.out"
`

type scripted struct {
	t *testing.T
	d string
}

func newScripted(t *testing.T, names ...string) *scripted {
	t.Helper()
	s := &scripted{t: t, d: t.TempDir()}
	bin := filepath.Join(s.d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(bin, n), []byte(scriptedBody), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TOOLS", s.d)
	return s
}

func (s *scripted) key(cmd string) string {
	sum := md5.Sum([]byte(cmd))
	return filepath.Join(s.d, hex.EncodeToString(sum[:]))
}

func (s *scripted) reply(cmd, out string) {
	s.t.Helper()
	if strings.HasPrefix(cmd, "gh pr view ") {
		s.t.Fatalf("gh pr view の答えは view で置く（欄の並びに依らずに答えるため）: %s", cmd)
	}
	if err := os.WriteFile(s.key(cmd)+".out", []byte(out), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// view は gh pr view の答えの元を、読む PR（「7 example/app」か URL）と読みの種類（outcome・corrections・view）で置く。
// 偽の gh は読みが求めた欄だけを元から切って答えるので、元には読みが使う欄を書く。
func (s *scripted) view(pr, kind, src string) {
	s.t.Helper()
	if err := os.WriteFile(s.key("gh pr view "+kind+" "+pr)+".out", []byte(src), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// reads は偽の gh が答えた pr view の読みを「種類 読む PR」で返し、記録を空にする（知らない読みは入らない）。
func (s *scripted) reads() []string {
	b, _ := os.ReadFile(filepath.Join(s.d, "reads"))
	os.Remove(filepath.Join(s.d, "reads"))
	if t := strings.TrimSpace(string(b)); t != "" {
		return strings.Split(t, "\n")
	}
	return nil
}

func (s *scripted) calls() []string {
	b, _ := os.ReadFile(filepath.Join(s.d, "calls"))
	os.Remove(filepath.Join(s.d, "calls"))
	if t := strings.TrimSpace(string(b)); t != "" {
		return strings.Split(t, "\n")
	}
	return nil
}

func hasCall(calls []string, prefix string) bool {
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

// 偽の gh の pr view は、欄の並びと足した欄に依らずに求めた欄だけを答え（元に無い欄は null）、-q の式を当てる。読みの種類は
// 目印の欄で上から決まり（mergeCommit を持つ読みは commits を足しても手直しにならない）、知らない読みは 99、置いていない答えは 1、
// 壊れた答えの元は 0 でない終了コードで落ちる。答えた読みだけが reads に残る。
func TestScriptedPRViewIgnoresFieldOrder(t *testing.T) {
	tools := newScripted(t, "gh")
	tools.view("7 example/app", "outcome", `{"state":"MERGED","mergeCommit":{"oid":"c"},"mergedAt":"2026-11-19T10:00:00Z"}`)
	tools.view("7 example/app", "corrections", `{"state":"MERGED","commits":[],"comments":[],"reviews":[]}`)
	tools.view("https://github.com/example/app/pull/7", "view", `{"headRefOid":"a"}`)
	tools.view("5 example/app", "outcome", `{"state":`)
	gh := func(args ...string) (string, int) {
		out, err := exec.Command("gh", args...).Output()
		code := 0
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out)), code
	}
	for _, c := range []struct{ args, want string }{
		{"7 --repo example/app --json state,mergeCommit,mergedAt", `{"state":"MERGED","mergeCommit":{"oid":"c"},"mergedAt":"2026-11-19T10:00:00Z"}`},
		{"7 --repo example/app --json mergedAt,url,state,mergeCommit", `{"mergedAt":"2026-11-19T10:00:00Z","url":null,"state":"MERGED","mergeCommit":{"oid":"c"}}`},
		{"7 --repo example/app --json mergeCommit,mergedAt -q .mergeCommit.oid", `c`},
		{"7 --repo example/app --json reviews,headRefOid,state,commits,comments", `{"reviews":[],"headRefOid":null,"state":"MERGED","commits":[],"comments":[]}`},
		{"https://github.com/example/app/pull/7 --json headRefOid,url -q .headRefOid", `a`},
	} {
		if got, code := gh(append([]string{"pr", "view"}, strings.Fields(c.args)...)...); code != 0 || got != c.want {
			t.Errorf("pr view %s: %q（終了コード %d。%q のはず）", c.args, got, code, c.want)
		}
	}
	if got := strings.Join(tools.reads(), "\n"); got != "outcome 7 example/app\noutcome 7 example/app\noutcome 7 example/app\ncorrections 7 example/app\nview https://github.com/example/app/pull/7" {
		t.Errorf("答えた読みの記録が違う:\n%s", got)
	}
	for _, c := range []struct {
		args string
		code int
	}{
		{"7 --repo example/app --json state,mergeCommit,commits", 99},
		{"7 --repo example/app --json mergedAt,state", 99},
		{"https://github.com/example/app/pull/7 --json state -q .state", 99},
		{"9 --repo example/app --json state,mergeCommit,mergedAt", 1},
		{"7 --repo example/other --json state,commits", 1},
		{"5 --repo example/app --json state,mergeCommit,mergedAt", 1},
	} {
		got, code := gh(append([]string{"pr", "view"}, strings.Fields(c.args)...)...)
		if code != c.code {
			t.Errorf("pr view %s: %q（終了コード %d。%d のはず）", c.args, got, code, c.code)
		}
	}
	if got := tools.reads(); strings.Join(got, "\n") != "outcome 9 example/app\ncorrections 7 example/other\noutcome 5 example/app" {
		t.Errorf("知らない読みを記録した・答えを探した読みを記録しない: %q", got)
	}
}
