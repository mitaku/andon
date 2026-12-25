package andon

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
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

// model/check は自分の時間の上限（MODEL_TIMEOUT の秒）を持つ。超えたら理由の 1 行を出して落ち、始めた検査器を残さない。
// 外から止めたとき（TERM）も同じく残さない。偽の検査器は返らず、自分の PID を書く。
func TestModelCheckTimeLimit(t *testing.T) {
	dir := t.TempDir()
	checker := filepath.Join(dir, "checker")
	body := `#!/usr/bin/env bash
[ -z "${IGNORE_TERM:-}" ] || trap '' TERM
echo $$ >>"$PIDS"
while :; do sleep 1; done
`
	if err := os.WriteFile(checker, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	const reason = "FAIL model/check が時間の上限（"
	for _, c := range []struct {
		name  string
		args  []string
		limit string // 全部の検査は、並べて回す前に next.mjs の確かめがあるので長めにする
		env   []string
		term  bool // 検査器が走り出したら、model/check に TERM を送る
	}{
		{name: "all", limit: "20"},
		{name: "draft", args: []string{"--draft", "model"}, limit: "3"},
		{name: "ignores-term", limit: "20", env: []string{"IGNORE_TERM=1"}},
		{name: "draft-ignores-term", args: []string{"--draft", "model"}, limit: "3", env: []string{"IGNORE_TERM=1"}},
		{name: "term", limit: "300", term: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pids := filepath.Join(dir, c.name+".pids")
			tmp := t.TempDir()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "bash", append([]string{"model/check"}, c.args...)...)
			cmd.Env = append(append(os.Environ(), "MODEL_CHECKER="+checker, "MODEL_JOBS=2", "MODEL_TIMEOUT="+c.limit,
				"PIDS="+pids, "TMPDIR="+tmp), c.env...)
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			cmd.WaitDelay = 10 * time.Second
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if c.term {
				for ctx.Err() == nil {
					if b, _ := os.ReadFile(pids); len(b) > 0 {
						break
					}
					time.Sleep(100 * time.Millisecond)
				}
				if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			err := cmd.Wait()
			b, rerr := os.ReadFile(pids)
			if rerr != nil {
				t.Fatalf("前提が崩れた: 検査器が走り出していない: %s", out.String())
			}
			for _, f := range strings.Fields(string(b)) {
				// 止まって親の受けを待つだけのプロセス（状態 Z）は、残ったと数えない
				stat, serr := os.ReadFile("/proc/" + f + "/stat")
				if serr == nil && !strings.Contains(string(stat), ") Z ") {
					t.Errorf("検査器（PID %s）が残っている: %s", f, out.String())
					if pid, aerr := strconv.Atoi(f); aerr == nil {
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
				}
			}
			if left, _ := os.ReadDir(tmp); len(left) != 0 {
				t.Errorf("一時の場所が残っている: %v", left)
			}
			var exit *exec.ExitError
			want := 1
			if c.term {
				want = 143
			}
			if !errors.As(err, &exit) || exit.ExitCode() != want {
				t.Fatalf("終了コードが %d でない（%v）: %s", want, err, out.String())
			}
			if n := strings.Count(out.String(), reason); (c.term && n != 0) || (!c.term && n != 1) {
				t.Fatalf("時間の上限の理由の行が %d 本: %s", n, out.String())
			}
		})
	}
}

// model/check の上限の既定は、job の timeout-minutes より 2 分以上短い。job の上限が先に来ると run が cancelled になり、
// main の赤として届かない。2 分は checkout などの前後の step の分である。
func TestModelCheckDefaultLimitUnderJobTimeout(t *testing.T) {
	number := func(path, pattern string) int {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(pattern).FindAllSubmatch(b, -1)
		if len(m) != 1 {
			t.Fatalf("%s に %s の行が %d 本（1 本のはず）", path, pattern, len(m))
		}
		n, err := strconv.Atoi(string(m[0][1]))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	limit := number("model/check", `(?m)^  limit=\$\{MODEL_TIMEOUT:-([0123456789]+)\}$`)
	job := number(".github/workflows/model.yml", `(?m)^    timeout-minutes: ([0123456789]+)$`) * 60
	if limit > job-120 {
		t.Fatalf("model/check の上限の既定 %d 秒が、job の上限 %d 秒より 2 分以上短くない", limit, job)
	}
}
