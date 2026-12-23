package andon

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// model/check の並べて回す枠を、偽の検査器で確かめる。bash 5.2 の wait -n -p は、負荷の下で、終わった子を返さずに 127 で帰り、
// 受ける変数を unset することがある。空振りしても検査の結果を落とさず、返らないままなら理由を出して落ちる。
// 偽の検査器は状態の図を書かないので、写し 3 本の結果を受けたあと、REACH の規則の確かめで落ちる。見るのは、そこまで進んだかである。
func TestModelCheckReapMissedWait(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	checker := write("checker", `#!/usr/bin/env bash
while [ $# -gt 0 ]; do case $1 in -config) c=$2; shift ;; -dump) d=$3; shift 2 ;; esac; shift; done
[ -z "${d:-}" ] || echo x >"$d"
case $c in IssueRules.cfg) k=states ;; IssueReserve.cfg) k=states-reserve ;; *) k=states-stacked ;; esac
echo "Model checking completed. No error has been found."
echo "$(awk -v k="$k" '$1 == k { print $2 }' "$EXPECTED") distinct states found"
`)
	// WAIT_MISS に並べた回目の wait -n -p を空振りさせる（all は全部）
	// localvar_unset: 本物の wait と同じく、呼んだ関数の局所の変数を unset の形で残す（無いと、外の前の値が見える）
	env := write("wait-miss", `shopt -s localvar_unset
wait_calls=0
wait() {
  [ "${1:-} ${2:-}" = '-n -p' ] || { builtin wait "$@"; return; }
  wait_calls=$((wait_calls + 1))
  case " $WAIT_MISS " in
    *" all "* | *" $wait_calls "*) echo miss >>"$WAIT_LOG"; unset "$3"; return 127 ;;
  esac
  builtin wait "$@"
}
`)
	expected, err := filepath.Abs("model/expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, miss string }{
		{"first", "1"},
		{"later", "3"},
		{"twice", "1 2"},
		{"never", "all"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			log := filepath.Join(dir, c.name+".log")
			cmd := exec.Command("bash", "model/check")
			cmd.Env = append(os.Environ(), "MODEL_CHECKER="+checker, "MODEL_JOBS=2", "EXPECTED="+expected,
				"BASH_ENV="+env, "WAIT_MISS="+c.miss, "WAIT_LOG="+log, "TMPDIR="+t.TempDir())
			b, err := cmd.CombinedOutput()
			out := string(b)
			if _, serr := os.Stat(log); serr != nil {
				t.Fatalf("前提が崩れた: wait -n -p を空振りさせていない: %s", out)
			}
			if err == nil {
				t.Fatalf("偽の検査器なのに通った: %s", out)
			}
			if c.miss == "all" {
				if !strings.Contains(out, "FAIL 並べて回した検査の終わりを受けられない") {
					t.Fatalf("wait -n が子を返さないままのとき、理由を出して落ちない: %s", out)
				}
				return
			}
			if n := strings.Count(out, "が控え（expected.txt）と同じ"); n != 3 || !strings.Contains(out, "FAIL モデルが規則 ") {
				t.Fatalf("wait -n が空振りすると、検査の結果を落とす（受けた写し %d 本）: %s", n, out)
			}
		})
	}
}
