package trace

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// openFakes は偽の otel-tui・aqua を置く。どちらも引数を 1 行ずつ args に書き、渡された OTLP のファイルを otlp に写す。
type openFakes struct {
	bin, out, tmp string
}

func newOpenFakes(t *testing.T) openFakes {
	t.Helper()
	base := t.TempDir()
	o := openFakes{bin: filepath.Join(base, "bin"), out: filepath.Join(base, "out"), tmp: filepath.Join(base, "tmp")}
	for _, d := range []string{o.bin, o.out, o.tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", o.bin+":/usr/bin:/bin")
	t.Setenv("TMPDIR", o.tmp)
	t.Setenv("FAKE_OUT", o.out)
	t.Setenv("FAKE_FAIL", "")
	// 前に出す閲覧器は、端末でなく検査の標準出力につなぐ。
	prev := runViewer
	runViewer = func(c *exec.Cmd) error { return c.Run() }
	t.Cleanup(func() { runViewer = prev })
	return o
}

// 偽の本体: 呼ばれた名前・引数・AQUA_GLOBAL_CONFIG の有無を書き、--from-json-file の中身と -c の設定を写す。
const fakeViewer = `#!/bin/sh
name=$(basename "$0")
{ echo "call $name"; for a in "$@"; do echo "$a"; done; echo "global=${AQUA_GLOBAL_CONFIG-unset}"; } >>"$FAKE_OUT/args"
prev=
for a in "$@"; do
  [ "$prev" = --from-json-file ] && cp "$a" "$FAKE_OUT/otlp"
  [ "$prev" = -c ] && cp "$a" "$FAKE_OUT/aqua.yaml"
  prev=$a
done
case " $* " in *" $FAKE_FAIL "*) [ -n "$FAKE_FAIL" ] && exit 3 ;; esac
exit 0
`

func (o openFakes) put(t *testing.T, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(o.bin, name), []byte(fakeViewer), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (o openFakes) args(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(o.out, "args"))
	if err != nil {
		t.Fatalf("偽の閲覧器が呼ばれていない: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// 一時のフォルダが片付いていること（閲覧器を閉じたら OTLP のファイルも aqua の設定も残さない）。
func (o openFakes) clean(t *testing.T) {
	t.Helper()
	left, _ := os.ReadDir(o.tmp)
	if len(left) != 0 {
		t.Errorf("一時のフォルダが残った: %v", left)
	}
}

func after(args []string, flag string) string {
	if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}

// 受け口（4318・4317）とぶつけず、127.0.0.1 の空いたポートに限る。
func checkPorts(t *testing.T, args []string) {
	t.Helper()
	if after(args, "--host") != "127.0.0.1" {
		t.Errorf("--host が 127.0.0.1 でない: %q", args)
	}
	for _, f := range []string{"--http", "--grpc"} {
		p, err := strconv.Atoi(after(args, f))
		if err != nil || p <= 0 || p == 4318 || p == 4317 {
			t.Errorf("%s のポートが空いた番号でない: %q", f, after(args, f))
		}
	}
	if after(args, "--http") == after(args, "--grpc") {
		t.Errorf("--http と --grpc が同じポート: %q", args)
	}
}

func checkOTLP(t *testing.T, o openFakes) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(o.out, "otlp"))
	if err != nil {
		t.Fatalf("閲覧器に OTLP のファイルが渡っていない: %v", err)
	}
	if !strings.Contains(string(b), `"resourceSpans"`) || strings.Count(string(b), `"parentSpanId":""`) != 1 {
		t.Errorf("渡った OTLP が課題 1 本のトレースでない: %s", b)
	}
}

func TestTraceOpenUsesOtelTUIOnPath(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "otel-tui")
	o.put(t, "aqua")
	if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
		t.Fatalf("--open の終了コード %d: %s", code, errs)
	}
	args := o.args(t)
	if args[0] != "call otel-tui" || slices.Contains(args, "call aqua") {
		t.Errorf("PATH の otel-tui を直に開かない: %q", args)
	}
	checkPorts(t, args)
	checkOTLP(t, o)
	o.clean(t)
}

func TestTraceOpenFetchesWithTemporaryAqua(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "aqua")
	cell := filepath.Join(t.TempDir(), "aqua.yaml")
	put(t, cell, "registries:\n  - type: standard\n    ref: v9.9.9\npackages: []\n")
	t.Setenv("AQUA_GLOBAL_CONFIG", cell)
	if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
		t.Fatalf("--open の終了コード %d: %s", code, errs)
	} else if !strings.Contains(errs, "一時の aqua の設定で "+otelTUI) {
		t.Errorf("取りに行くことを出さない: %s", errs)
	}
	args := o.args(t)
	calls := 0
	for i, a := range args {
		if a == "call aqua" {
			calls++
			if args[i+1] != "-c" {
				t.Errorf("aqua に一時の設定を渡さない: %q", args)
			}
		}
		if strings.HasPrefix(a, "global=") && a != "global=unset" {
			t.Errorf("aqua に AQUA_GLOBAL_CONFIG が渡った: %q", a)
		}
		if a == after(args, "-c") && !strings.HasPrefix(a, o.tmp) {
			t.Errorf("aqua の設定が一時のフォルダの外: %q", a)
		}
	}
	if calls != 2 || !slices.Contains(args, "update-checksum") || after(args, "--") != "otel-tui" || !slices.Contains(args, "exec") {
		t.Errorf("update-checksum のあと aqua exec -- otel-tui を打たない: %q", args)
	}
	cfg, err := os.ReadFile(filepath.Join(o.out, "aqua.yaml"))
	if err != nil || !strings.Contains(string(cfg), "- name: "+otelTUI) || !strings.Contains(string(cfg), "ref: v9.9.9") ||
		!strings.Contains(string(cfg), "require_checksum: true") {
		t.Errorf("一時の aqua の設定が違う（セルの ref・checksum）: %v\n%s", err, cfg)
	}
	if b, _ := os.ReadFile(cell); !strings.Contains(string(b), "packages: []") {
		t.Errorf("セルの aqua.yaml を書き換えた: %s", b)
	}
	checkPorts(t, args)
	checkOTLP(t, o)
	o.clean(t)
}

func TestTraceOpenFailures(t *testing.T) {
	for _, c := range []struct {
		name, fail, want string
		fakes            []string
	}{
		{"道具が無い", "", "otel-tui も aqua も PATH に無い", nil},
		{"checksum が取れない", "update-checksum", "aqua update-checksum", []string{"aqua"}},
		{"閲覧器が落ちた", "--from-json-file", "otel-tui:", []string{"otel-tui"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, true)
			o := newOpenFakes(t)
			for _, n := range c.fakes {
				o.put(t, n)
			}
			t.Setenv("FAKE_FAIL", c.fail)
			if _, errs, code := run(t, f, "S-0001", "--open"); code != 1 || !strings.Contains(errs, c.want) {
				t.Errorf("終了コード %d・理由 %q（%q を待った）", code, errs, c.want)
			}
			o.clean(t)
		})
	}
}

func TestTraceOpenUsage(t *testing.T) {
	f := newFixture(t, false)
	for _, args := range [][]string{{"S-0001", "--open", "--otlp"}, {"S-0001", "--json", "--open"}} {
		if _, _, code := run(t, f, args...); code != 2 {
			t.Errorf("%q の終了コードが 2 でない: %d", args, code)
		}
	}
}

// otel-tui の読み手は 1 MiB を超える行を読まないので、--open は span を分けて、どの行も目安の大きさに収める。
// 分けても span は欠けず重ならず、どれも同じトレースで、親の無い span は課題の 1 つだけ。
func TestTraceOpenSplitsLines(t *testing.T) {
	f := newFixture(t, true)
	out, errs, code := run(t, f, "S-0001", "--otlp")
	if code != 0 {
		t.Fatalf("--otlp: %d %s", code, errs)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	want := strings.Count(out, `"spanId":`)
	const limit = 600
	var b bytes.Buffer
	if err := writeLines(&b, doc, limit); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("行に分けていない: %d 行", len(lines))
	}
	seen := map[string]bool{}
	roots, ids := 0, map[string]bool{}
	for _, l := range lines {
		var d struct {
			ResourceSpans []struct {
				Resource   map[string]any `json:"resource"`
				ScopeSpans []struct {
					Spans []struct {
						TraceID, SpanID, ParentSpanID string
						Name                          string `json:"name"`
					} `json:"spans"`
				} `json:"scopeSpans"`
			} `json:"resourceSpans"`
		}
		if err := json.Unmarshal([]byte(l), &d); err != nil {
			t.Fatalf("行が OTLP の JSON でない: %v\n%s", err, l)
		}
		n := 0
		for _, rs := range d.ResourceSpans {
			if rs.Resource == nil {
				t.Errorf("行に resource が無い: %s", l)
			}
			for _, ss := range rs.ScopeSpans {
				for _, sp := range ss.Spans {
					n++
					if seen[sp.SpanID] {
						t.Errorf("span %s が 2 回出た", sp.SpanID)
					}
					seen[sp.SpanID] = true
					ids[sp.TraceID] = true
					if sp.ParentSpanID == "" {
						roots++
					}
				}
			}
		}
		if n > 1 && len(l) > limit*3 {
			t.Errorf("span が 2 つ以上の行が目安を大きく超えた: %d バイト", len(l))
		}
	}
	if len(seen) != want || len(ids) != 1 || roots != 1 {
		t.Errorf("span %d 個（%d 個を待った）・トレース %d 本・根 %d 個", len(seen), want, len(ids), roots)
	}
}
