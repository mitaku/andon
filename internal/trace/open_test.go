package trace

import (
	"bytes"
	"encoding/json"
	"errors"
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
	bin, out, tmp, cache string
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
	t.Setenv("FAKE_INT", "")
	t.Setenv("FAKE_SIG", "")
	// セルの本物の aqua の設定と、HOME の下のキャッシュを読まない。
	t.Setenv("AQUA_GLOBAL_CONFIG", "")
	t.Setenv("AQUA_POLICY_CONFIG", "")
	o.cache = filepath.Join(base, "cache")
	t.Setenv("XDG_CACHE_HOME", o.cache)
	// 前に出す閲覧器は、端末でなく検査の標準出力につなぐ。
	prev := runViewer
	runViewer = func(c *exec.Cmd) error { return c.Run() }
	t.Cleanup(func() { runViewer = prev })
	return o
}

// 偽の本体: 呼ばれた名前・引数・AQUA_GLOBAL_CONFIG の有無を書き、--from-json-file の中身と -c の設定を写す。
const fakeViewer = `#!/bin/sh
name=$(basename "$0")
{ echo "call $name"; for a in "$@"; do echo "$a"; done; echo "global=${AQUA_GLOBAL_CONFIG-unset}"
  echo "cwd=$(pwd -P)"
  echo "policy=${AQUA_POLICY_CONFIG-unset}"
  echo "sigign=$(sed -n 's/^SigIgn:[[:space:]]*//p' /proc/$$/status)"; } >>"$FAKE_OUT/args"
case " $* " in *" $FAKE_INT "*) [ -n "$FAKE_INT" ] && kill -"${FAKE_SIG:-INT}" $PPID && sleep 1 ;; esac
prev=
for a in "$@"; do
  [ "$prev" = --from-json-file ] && cp "$a" "$FAKE_OUT/otlp"
  [ "$prev" = -c ] && cp "$a" "$FAKE_OUT/aqua.yaml" && cfg=$a
  prev=$a
done
# 本物の update-checksum は設定の横に aqua-checksums.json を書く（落ちるときも途中まで書いてから落とす）。
case " $* " in *" update-checksum "*) echo '{"checksums":[' >"$(dirname "$cfg")/aqua-checksums.json" ;; esac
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
	left, err := os.ReadDir(o.tmp)
	if err != nil {
		t.Fatalf("一時の置き場が読めない: %v", err)
	}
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
	if !slices.Contains(args, "--disable-internal-metrics") {
		t.Errorf("otel-tui の内部の metrics の口を閉じない: %q", args)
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

// aqua が無いときだけ、PATH の otel-tui を直に開く。
func TestTraceOpenUsesOtelTUIOnPath(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "otel-tui")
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
	} else if !strings.Contains(errs, otelTUI+" の checksum を取る") {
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
		if a == "-c" && args[i+1] != filepath.Join(o.cache, "andon", "otel-tui", "aqua.yaml") {
			t.Errorf("aqua の設定が andon のキャッシュの置き場の外: %q", args[i+1])
		}
	}
	if calls != 2 || slices.Index(args, "update-checksum") < 0 || slices.Index(args, "update-checksum") > slices.Index(args, "exec") || after(args, "--") != "otel-tui" {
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
			if _, err := os.Stat(filepath.Join(o.cache, "andon", "otel-tui", "aqua-checksums.json")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("取れなかった checksum を残した: %v", err)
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
	if _, err := writeLines(&b, doc, limit, readerLimit); err != nil {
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

// 閲覧器と aqua は、Ctrl-C・端末を閉じた信号・SIGTERM を既定のまま受ける（andon が無視したまま引き継がせると、
// 端末を閉じても閲覧器が残り、取りに行く途中の Ctrl-C も効かない）。
func TestTraceOpenChildKeepsSignals(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "aqua")
	if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
		t.Fatalf("--open: %d %s", code, errs)
	}
	for _, a := range o.args(t) {
		if !strings.HasPrefix(a, "sigign=") {
			continue
		}
		m, err := strconv.ParseUint(strings.TrimPrefix(a, "sigign="), 16, 64)
		if err != nil {
			t.Fatalf("SigIgn が読めない: %q", a)
		}
		if m&(1<<0|1<<1|1<<14) != 0 {
			t.Errorf("子が SIGHUP・SIGINT・SIGTERM を無視したまま起動した: %s", a)
		}
	}
}

// 取りに行く途中（update-checksum）の Ctrl-C でも、andon は片付けてから終わる。
// 閲覧器を開いている間の信号（端末を閉じた・SIGTERM）でも同じ。
func TestTraceOpenInterruptWhileFetching(t *testing.T) {
	for _, at := range []string{"update-checksum", "exec"} {
		for _, sig := range []string{"INT", "TERM", "HUP"} {
			t.Run(at+"-"+sig, func(t *testing.T) {
				f := newFixture(t, true)
				o := newOpenFakes(t)
				o.put(t, "aqua")
				t.Setenv("FAKE_INT", at)
				t.Setenv("FAKE_SIG", sig)
				run(t, f, "S-0001", "--open")
				o.clean(t)
			})
		}
	}
}

// 2 回目からは checksum を取りに行かない（取ったものと checksum は andon のキャッシュの置き場に残る）。
func TestTraceOpenChecksumOnce(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "aqua")
	for range 2 {
		if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
			t.Fatalf("--open: %d %s", code, errs)
		}
	}
	args := o.args(t)
	if n := strings.Count(strings.Join(args, "\n"), "\nupdate-checksum\n"); n != 1 {
		t.Errorf("update-checksum を %d 回打った（1 回を待った）: %q", n, args)
	}
	if n := strings.Count(strings.Join(args, "\n"), "\nexec\n"); n != 2 {
		t.Errorf("exec を %d 回打った（2 回を待った）", n)
	}
	o.clean(t)
}

// 標準の登録簿の ref は policy が固定した値に合わせる（セルの aqua.yaml の古い ref を写さない）。
func TestTraceOpenRefFromPolicy(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "aqua")
	dir := t.TempDir()
	put(t, filepath.Join(dir, "local.yaml"), "registries:\n  - type: standard\n    ref: v4.579.0\npackages: []\n")
	put(t, filepath.Join(dir, "policy.yaml"), "registries:\n  - type: standard\n    ref: semver(\"= 4.600.0\")\npackages:\n  - registry: standard\n")
	t.Setenv("AQUA_GLOBAL_CONFIG", filepath.Join(dir, "local.yaml"))
	t.Setenv("AQUA_POLICY_CONFIG", filepath.Join(dir, "policy.yaml"))
	if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
		t.Fatalf("--open: %d %s", code, errs)
	}
	if b, _ := os.ReadFile(filepath.Join(o.out, "aqua.yaml")); !strings.Contains(string(b), "ref: v4.600.0") {
		t.Errorf("policy の ref に合わせない:\n%s", b)
	}
}

// policy の pin の書き方の変種と、読めない設定。範囲の pin はセルの設定の ref に回し、読めない設定は誤りにする。
func TestTraceOpenRefVariants(t *testing.T) {
	for _, c := range []struct{ name, policy, want string }{
		{"v つきの pin", "ref: semver(\"= v4.601.0\")", "ref: v4.601.0"},
		{"範囲の pin", "ref: semver(\">= 4.0.0\")", "ref: v4.579.0"},
		{"pin でない ref", "ref: v4.602.0", "ref: v4.602.0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, true)
			o := newOpenFakes(t)
			o.put(t, "aqua")
			dir := t.TempDir()
			put(t, filepath.Join(dir, "local.yaml"), "registries:\n  - type: standard\n    ref: v4.579.0\n")
			put(t, filepath.Join(dir, "policy.yaml"), "registries:\n  - type: standard\n    "+c.policy+"\n")
			t.Setenv("AQUA_GLOBAL_CONFIG", filepath.Join(dir, "local.yaml"))
			t.Setenv("AQUA_POLICY_CONFIG", filepath.Join(dir, "policy.yaml"))
			if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
				t.Fatalf("--open: %d %s", code, errs)
			}
			if b, _ := os.ReadFile(filepath.Join(o.out, "aqua.yaml")); !strings.Contains(string(b), c.want) {
				t.Errorf("%s を待った:\n%s", c.want, b)
			}
		})
	}
	for _, c := range []struct{ name, body string }{{"壊れた YAML", "registries: [\n"}, {"無いファイル", ""}} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, true)
			o := newOpenFakes(t)
			o.put(t, "aqua")
			p := filepath.Join(t.TempDir(), "policy.yaml")
			if c.body != "" {
				put(t, p, c.body)
			}
			t.Setenv("AQUA_POLICY_CONFIG", p)
			if _, errs, code := run(t, f, "S-0001", "--open"); code != 1 || !strings.Contains(errs, "が読めない") {
				t.Errorf("読めない aqua の設定を誤りにしない: %d %s", code, errs)
			}
			o.clean(t)
		})
	}
}

// 設定（ref）が変わったら checksum を取り直す。
func TestTraceOpenChecksumRefetchOnChange(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "aqua")
	cell := filepath.Join(t.TempDir(), "aqua.yaml")
	for _, ref := range []string{"v4.579.0", "v4.580.0"} {
		put(t, cell, "registries:\n  - type: standard\n    ref: "+ref+"\n")
		t.Setenv("AQUA_GLOBAL_CONFIG", cell)
		if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
			t.Fatalf("--open: %d %s", code, errs)
		}
	}
	if n := strings.Count(strings.Join(o.args(t), "\n"), "\nupdate-checksum\n"); n != 2 {
		t.Errorf("ref が変わっても checksum を取り直さない: %d 回", n)
	}
}

// PATH に別のバージョンの otel-tui があっても、aqua があれば決めたバージョンで開く（古い otel-tui は旗を知らない）。
func TestTraceOpenPrefersPinnedVersion(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "otel-tui")
	o.put(t, "aqua")
	if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
		t.Fatalf("--open: %d %s", code, errs)
	}
	if args := o.args(t); args[0] != "call aqua" || slices.Contains(args, "call otel-tui") {
		t.Errorf("aqua で決めたバージョンを開かない: %q", args)
	}
}

// 読み手の上限を超える span は 1 行で書くしかなく、otel-tui に出ないので、黙らずに数を返す。
// OTLP の形が思った形でなければ、空のファイルで開かずに誤りにする。
func TestTraceOpenOversizedAndMalformed(t *testing.T) {
	big := map[string]any{"spanId": "a", "name": strings.Repeat("x", 300)}
	doc := map[string]any{"resourceSpans": []any{map[string]any{"resource": map[string]any{},
		"scopeSpans": []any{map[string]any{"spans": []any{big, map[string]any{"spanId": "b"}}}}}}}
	var b bytes.Buffer
	n, err := writeLines(&b, doc, 100, 200)
	if err != nil || n != 1 {
		t.Errorf("上限を超えた span の数が %d・%v（1 を待った）", n, err)
	}
	for _, bad := range []map[string]any{
		{},
		{"resourceSpans": []map[string]any{{"scopeSpans": []any{}}}},
		{"resourceSpans": []any{map[string]any{"scopeSpans": []map[string]any{}}}},
		{"resourceSpans": []any{map[string]any{"scopeSpans": []any{map[string]any{"spans": []map[string]any{}}}}}},
	} {
		if _, err := writeLines(&b, bad, 100, 200); err == nil {
			t.Errorf("形の違う OTLP を誤りにしない: %v", bad)
		}
	}
	if lineLimit >= readerLimit {
		t.Errorf("1 行の目安 %d が読み手の上限 %d 以上", lineLimit, readerLimit)
	}
}

// openGitRepo は .git を持つフォルダと、その下の打った所（sub）を作り、そこへ移る。
func openGitRepo(t *testing.T) (root, sub string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub = filepath.Join(root, "a", "b")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	return root, sub
}

// aqua は打った所で走らせる（キャッシュや一時のフォルダで走らせない。root の policy を効かせるのは AQUA_POLICY_CONFIG で、TestTraceOpenRootPolicyReachesAqua が見る）。
func TestTraceOpenAquaRunsWhereCalled(t *testing.T) {
	f := newFixture(t, true)
	o := newOpenFakes(t)
	o.put(t, "aqua")
	root, sub := openGitRepo(t)
	put(t, filepath.Join(root, "aqua-policy.yaml"), "registries:\n  - type: standard\n    ref: semver(\"= 4.579.0\")\n")
	if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
		t.Fatalf("--open: %d %s", code, errs)
	}
	n := 0
	for _, a := range o.args(t) {
		if strings.HasPrefix(a, "cwd=") {
			n++
			if a != "cwd="+sub {
				t.Errorf("aqua を打った所（%s）でなく %s で走らせた", sub, a)
			}
		}
	}
	if n != 2 {
		t.Errorf("aqua を %d 回打った（2 回を待った）", n)
	}
}

// ref を決めるときも Git の root の policy（aqua-policy.yaml・.aqua/aqua-policy.yaml）を読む。
// policy の ref の範囲は、満たす ref（セルの設定の ref か standardRef）を選び、無ければ取りに行かずに止める。
func TestTraceOpenPolicyRanges(t *testing.T) {
	for _, c := range []struct {
		name, where, policy, global, want string
	}{
		{"root の pin", "aqua-policy.yaml", `semver("= 4.700.0")`, "", "ref: v4.700.0"},
		{".aqua の下の pin", ".aqua/aqua-policy.yaml", `semver("= 4.701.0")`, "", "ref: v4.701.0"},
		{"下限が既定より上", "env", `semver(">= 4.590.0")`, "", "止める"},
		{"上限が既定より下", "env", `semver(">= 4.0.0, < 4.500.0")`, "v4.579.0", "止める"},
		{"既定を除く下限", "env", `semver("> 4.579.0")`, "v4.579.0", "止める"},
		{"範囲をセルの ref が満たす", "env", `semver(">= 4.590.0")`, "v4.600.0", "ref: v4.600.0"},
		{"読めない範囲", "env", `semver("~4.5")`, "v4.579.0", "止める"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, true)
			o := newOpenFakes(t)
			o.put(t, "aqua")
			root, _ := openGitRepo(t)
			body := "registries:\n  - type: standard\n    ref: '" + c.policy + "'\n"
			if c.where == "env" {
				p := filepath.Join(t.TempDir(), "policy.yaml")
				put(t, p, body)
				t.Setenv("AQUA_POLICY_CONFIG", p)
			} else {
				put(t, filepath.Join(root, c.where), body)
			}
			if c.global != "" {
				g := filepath.Join(t.TempDir(), "aqua.yaml")
				put(t, g, "registries:\n  - type: standard\n    ref: "+c.global+"\n")
				t.Setenv("AQUA_GLOBAL_CONFIG", g)
			}
			_, errs, code := run(t, f, "S-0001", "--open")
			if c.want == "止める" {
				if code != 1 || !strings.Contains(errs, "policy") {
					t.Errorf("範囲を満たす ref が無いのに止めない: %d %s", code, errs)
				}
				if b, _ := os.ReadFile(filepath.Join(o.out, "args")); strings.Contains(string(b), "call aqua") {
					t.Errorf("範囲を満たす ref が無いのに aqua を打った")
				}
				o.clean(t)
				return
			}
			if code != 0 {
				t.Fatalf("--open: %d %s", code, errs)
			}
			if b, _ := os.ReadFile(filepath.Join(o.out, "aqua.yaml")); !strings.Contains(string(b), c.want) {
				t.Errorf("%s を待った:\n%s", c.want, b)
			}
		})
	}
}

// aqua は Git の root の policy を、渡した設定ファイル（キャッシュの置き場。repo の外）のフォルダから探すので、そのままでは効かない。
// AQUA_POLICY_CONFIG が空なら、打った所の Git の root の policy（aqua と同じ 4 つの名前を同じ順で）を AQUA_POLICY_CONFIG で渡す。
// AQUA_POLICY_CONFIG があれば足さない（aqua は policy のどれか 1 つが許せば通すので、足すと緩くなる）。
func TestTraceOpenRootPolicyReachesAqua(t *testing.T) {
	for _, c := range []struct {
		name, where  string
		gitFile, env bool
	}{
		{"aqua-policy.yaml", "aqua-policy.yaml", false, false},
		{".aqua-policy.yaml", ".aqua-policy.yaml", false, false},
		{"aqua の下", "aqua/aqua-policy.yaml", false, false},
		{".aqua の下", ".aqua/aqua-policy.yaml", false, false},
		{"worktree（.git がファイル）", "aqua-policy.yaml", true, false},
		{"AQUA_POLICY_CONFIG がある", "aqua-policy.yaml", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, true)
			o := newOpenFakes(t)
			o.put(t, "aqua")
			root, _ := openGitRepo(t)
			if c.gitFile {
				if err := os.Remove(filepath.Join(root, ".git")); err != nil {
					t.Fatal(err)
				}
				put(t, filepath.Join(root, ".git"), "gitdir: /elsewhere\n")
			}
			rootPolicy := filepath.Join(root, c.where)
			put(t, rootPolicy, "registries:\n  - type: standard\n    ref: semver(\"= 4.703.0\")\npackages: []\n")
			want, ref := rootPolicy, "ref: v4.703.0"
			if c.env {
				want = filepath.Join(t.TempDir(), "policy.yaml")
				put(t, want, "registries:\n  - type: standard\n    ref: semver(\"= 4.704.0\")\n")
				t.Setenv("AQUA_POLICY_CONFIG", want)
				ref = "ref: v4.704.0"
			}
			if _, errs, code := run(t, f, "S-0001", "--open"); code != 0 {
				t.Fatalf("--open: %d %s", code, errs)
			}
			n := 0
			for _, a := range o.args(t) {
				if strings.HasPrefix(a, "policy=") {
					n++
					if a != "policy="+want {
						t.Errorf("aqua に渡した policy が %s（%s を待った）", a, want)
					}
				}
			}
			if n != 2 {
				t.Errorf("aqua を %d 回打った（2 回を待った）", n)
			}
			if b, _ := os.ReadFile(filepath.Join(o.out, "aqua.yaml")); !strings.Contains(string(b), ref) {
				t.Errorf("%s を待った:\n%s", ref, b)
			}
		})
	}
}
