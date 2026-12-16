package trace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"
)

// otelTUI は --open がセルに otel-tui が無いときに取るバージョン（aqua の標準の登録簿の名前）。
const otelTUI = "ymtdzzz/otel-tui@v0.7.6"

// standardRef は、セルの aqua の設定に標準の登録簿の ref が見つからないときの ref。
const standardRef = "v4.579.0"

// runViewer は閲覧器を前に出して走らせる。検査が差し替える。
var runViewer = func(c *exec.Cmd) error {
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

// open は --otlp の出力を一時のフォルダに書き、otel-tui で開き、閉じたら片付ける（ADR-0060 決めたこと 22。閲覧器は常設しない）。
// otel-tui は、aqua があれば決めたバージョン（otelTUI）を、andon のキャッシュの置き場に書いた aqua の設定で aqua exec して開く。
// セルとイメージの aqua.yaml には書かない。aqua が無いときだけ PATH の otel-tui を開く。
// 受け口（127.0.0.1:4318）とぶつけないよう、OTLP の口は 127.0.0.1 の空いたポートに限る。
func open(t *Trace, otlp map[string]any, stderr io.Writer) error {
	// Ctrl-C・端末を閉じた信号・SIGTERM で andon が先に落ちると片付けが走らないので、andon は受けて捨てる。
	// 無視（SIG_IGN）にすると子に引き継がれて閲覧器と aqua が信号で終われなくなるので、受け取る形にする（子では既定に戻る）。
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sig)
	dir, err := os.MkdirTemp("", "andon-trace-open-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(stderr, "andon issue trace: 一時のフォルダを消せない: %v\n", err)
		}
	}()
	file := filepath.Join(dir, t.Issue+".otlp.jsonl")
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	big, err := writeLines(f, otlp, lineLimit, readerLimit)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if big > 0 {
		fmt.Fprintf(stderr, "andon issue trace: 1 MiB を超える span %d 個は otel-tui が読まないので画面に出ない（--json で見る）\n", big)
	}
	var viewer func(args []string) *exec.Cmd
	if aqua, err := exec.LookPath("aqua"); err == nil {
		cfg, env, err := aquaConfig(aqua, stderr)
		if err != nil {
			return err
		}
		viewer = func(args []string) *exec.Cmd {
			c := exec.Command(aqua, append([]string{"-c", cfg, "exec", "--", "otel-tui"}, args...)...)
			c.Env = env
			return c
		}
	} else if bin, err := exec.LookPath("otel-tui"); err == nil {
		viewer = func(args []string) *exec.Cmd { return exec.Command(bin, args...) }
	} else {
		return errors.New("otel-tui も aqua も PATH に無い")
	}
	ports, err := freePorts(2)
	if err != nil {
		return fmt.Errorf("空いたポートが取れない: %v", err)
	}
	c := viewer([]string{"--from-json-file", file, "--host", "127.0.0.1",
		"--http", strconv.Itoa(ports[0]), "--grpc", strconv.Itoa(ports[1]), "--disable-internal-metrics"})
	fmt.Fprintf(stderr, "andon issue trace: %s を otel-tui で開く（127.0.0.1:%d。Ctrl-C で閉じると一時のファイルを消す）\n", t.Issue, ports[0])
	if err := runViewer(c); err != nil {
		return fmt.Errorf("otel-tui: %v", err)
	}
	return nil
}

// aquaConfig は、andon のキャッシュの置き場（<UserCacheDir>/andon/otel-tui）に otelTUI だけを入れる aqua の設定を書き、
// checksum が無ければ aqua update-checksum で取る。2 回目からは checksum を取りに行かない。設定が変わったら checksum を取り直す。
// 返す env は aqua に渡す環境（aquaEnv）。
func aquaConfig(aqua string, stderr io.Writer) (string, []string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", nil, fmt.Errorf("キャッシュの置き場が無い: %v", err)
	}
	dir := filepath.Join(base, "andon", "otel-tui")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, err
	}
	policies, err := aquaPolicies()
	if err != nil {
		return "", nil, err
	}
	env := aquaEnv(policies)
	ref, err := aquaRef(policies)
	if err != nil {
		return "", nil, err
	}
	cfg, sums := filepath.Join(dir, "aqua.yaml"), filepath.Join(dir, "aqua-checksums.json")
	body := "checksum:\n  enabled: true\n  require_checksum: true\n  supported_envs:\n    - all\n" +
		"registries:\n  - type: standard\n    ref: " + ref + "\npackages:\n  - name: " + otelTUI + "\n"
	if old, err := os.ReadFile(cfg); err != nil || string(old) != body {
		if err := os.Remove(sums); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", nil, err
		}
		tmp, err := os.CreateTemp(dir, "aqua.yaml.")
		if err != nil {
			return "", nil, err
		}
		_, werr := tmp.WriteString(body)
		if err := errors.Join(werr, tmp.Close()); err != nil {
			return "", nil, errors.Join(err, os.Remove(tmp.Name()))
		}
		if err := os.Rename(tmp.Name(), cfg); err != nil {
			return "", nil, errors.Join(err, os.Remove(tmp.Name()))
		}
	}
	if _, err := os.Stat(sums); err == nil {
		return cfg, env, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", nil, err
	}
	fmt.Fprintf(stderr, "andon issue trace: %s の checksum を取る（設定は %s。セルの aqua.yaml には書かない）\n", otelTUI, dir)
	c := exec.Command(aqua, "-c", cfg, "update-checksum")
	c.Env, c.Stdout, c.Stderr = env, stderr, stderr
	if err := c.Run(); err != nil {
		// 途中まで書いた checksum を残すと、次の回が取り直さない。
		return "", nil, errors.Join(fmt.Errorf("aqua update-checksum: %v", err), removeIfAny(sums))
	}
	return cfg, env, nil
}

func removeIfAny(p string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// lineLimit は --open が書く 1 行の大きさの目安。readerLimit は otel-tui が読ませる Collector の otlp_json_file が
// 読む 1 行の上限（max_log_size の既定 1 MiB）で、それを超える行のトレースは画面に出ない。
const (
	lineLimit   = 512 << 10
	readerLimit = 1 << 20
)

// writeLines は OTLP の resourceSpans を、resource と scope ごとに span を分けて、1 行が limit を超えないよう
// いくつもの行（どれも同じトレースの id）に書く。span 1 つで limit を超えるときだけ、その span を 1 行で書き、
// そのうち max を超えた span の数を返す。形が思った形でなければ誤りにする（空のファイルで開かない）。
func writeLines(w io.Writer, otlp map[string]any, limit, max int) (int, error) {
	bad := errors.New("OTLP の形が違う")
	rss, ok := otlp["resourceSpans"].([]any)
	if !ok {
		return 0, bad
	}
	big := 0
	for _, r := range rss {
		rs, ok := r.(map[string]any)
		if !ok {
			return 0, bad
		}
		sss, ok := rs["scopeSpans"].([]any)
		if !ok {
			return 0, bad
		}
		for _, x := range sss {
			ss, ok := x.(map[string]any)
			if !ok {
				return 0, bad
			}
			spans, ok := ss["spans"].([]any)
			if !ok {
				return 0, bad
			}
			line := func(part []any) error {
				s := map[string]any{"spans": part}
				if sc, ok := ss["scope"]; ok {
					s["scope"] = sc
				}
				o := map[string]any{"scopeSpans": []any{s}}
				if res, ok := rs["resource"]; ok {
					o["resource"] = res
				}
				return write(w, map[string]any{"resourceSpans": []any{o}}, false)
			}
			var part []any
			size := 0
			for _, sp := range spans {
				b, err := json.Marshal(sp)
				if err != nil {
					return 0, err
				}
				if len(b) > max {
					big++
				}
				if len(part) > 0 && size+len(b) > limit {
					if err := line(part); err != nil {
						return 0, err
					}
					part, size = nil, 0
				}
				part = append(part, sp)
				size += len(b) + 1
			}
			if len(part) > 0 {
				if err := line(part); err != nil {
					return 0, err
				}
			}
		}
	}
	return big, nil
}

// freePorts は 127.0.0.1 の空いたポートを n 個返す（同時に持ってから閉じるので同じ番号は返らない）。
func freePorts(n int) (ports []int, err error) {
	var ls []net.Listener
	defer func() {
		for _, l := range ls {
			err = errors.Join(err, l.Close())
		}
		if err != nil {
			ports = nil
		}
	}()
	for range n {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		ls = append(ls, l)
		ports = append(ports, l.Addr().(*net.TCPAddr).Port)
	}
	return ports, nil
}

// aquaEnv は aqua に渡す環境。AQUA_GLOBAL_CONFIG を外して andon の設定だけを読ませ、AQUA_POLICY_CONFIG を policies にする。
func aquaEnv(policies []string) []string {
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "AQUA_GLOBAL_CONFIG=") && !strings.HasPrefix(e, "AQUA_POLICY_CONFIG=") {
			env = append(env, e)
		}
	}
	if len(policies) > 0 {
		env = append(env, "AQUA_POLICY_CONFIG="+strings.Join(policies, string(filepath.ListSeparator)))
	}
	return env
}

// aquaPolicyNames は、aqua が Git の root で探す policy の名前（aqua の pkg/policy の configFileNames と同じ順）。
var aquaPolicyNames = []string{"aqua-policy.yaml", ".aqua-policy.yaml", filepath.Join("aqua", "aqua-policy.yaml"), filepath.Join(".aqua", "aqua-policy.yaml")}

// aquaPolicies は andon の aqua の設定に効かせる policy のファイル。AQUA_POLICY_CONFIG があればそのまま使う。
// 無ければ、打った所の Git の root の policy（aquaPolicyNames の最初に在るもの）を使う。aqua は Git の root の policy を
// 渡した設定ファイルのフォルダから探すので、repo の外のキャッシュの設定には、渡さないと効かない。
// AQUA_POLICY_CONFIG があるときに root の policy を足さないのは、aqua が policy のどれか 1 つが許せば通すので、足すと緩くなるため。
func aquaPolicies() ([]string, error) {
	var env []string
	for _, p := range filepath.SplitList(os.Getenv("AQUA_POLICY_CONFIG")) {
		if p != "" {
			env = append(env, p)
		}
	}
	if len(env) > 0 {
		return env, nil
	}
	root := gitRoot()
	if root == "" {
		return nil, nil
	}
	for _, n := range aquaPolicyNames {
		p := filepath.Join(root, n)
		if _, err := os.Stat(p); err == nil {
			return []string{p}, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("aqua の policy %s が読めない: %v", p, err)
		}
	}
	return nil, nil
}

// aquaRef は標準の登録簿の ref。aqua に効かせる policy（aquaPolicies）が標準の登録簿の ref を決めていれば、それに合わせる。
// policy が ref をそのまま書くか semver("= X") ならその ref、範囲なら、セルの aqua の設定（AQUA_GLOBAL_CONFIG の並び）の ref と
// standardRef のうち範囲を満たす最初の ref。満たす ref が無いか範囲が読めなければ、取りに行かずに誤りにする。
// policy が無ければ、セルの設定の ref、それも無ければ standardRef。読めないファイルは誤りにする。
func aquaRef(policy []string) (string, error) {
	global, err := standardRefs(filepath.SplitList(os.Getenv("AQUA_GLOBAL_CONFIG")))
	if err != nil {
		return "", err
	}
	pins, err := standardRefs(policy)
	if err != nil {
		return "", err
	}
	candidates := append(global, standardRef)
	if len(pins) == 0 {
		return candidates[0], nil
	}
	pin := pins[0]
	expr, ok := strings.CutPrefix(pin, `semver("`)
	if !ok {
		return pin, nil
	}
	expr, ok = strings.CutSuffix(expr, `")`)
	if !ok {
		return "", fmt.Errorf("aqua の policy の ref %s が読めない", pin)
	}
	for _, c := range candidates {
		ok, err := satisfies(c, expr)
		if err != nil {
			return "", fmt.Errorf("aqua の policy の ref %s が読めない: %v", pin, err)
		}
		if ok {
			return c, nil
		}
	}
	if v, ok := strings.CutPrefix(strings.TrimSpace(expr), "="); ok && !strings.ContainsAny(v, ",<>=!") {
		return "v" + strings.TrimPrefix(strings.TrimSpace(v), "v"), nil
	}
	return "", fmt.Errorf("aqua の policy の ref %s を満たす ref が分からない（%s）。取りに行かない", pin, strings.Join(candidates, "・"))
}

// standardRefs は aqua の設定か policy のファイルの並びから、標準の登録簿の ref を順に集める。読めないファイルは誤りにする。
func standardRefs(files []string) ([]string, error) {
	var refs []string
	for _, p := range files {
		if p == "" {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("aqua の設定 %s が読めない: %v", p, err)
		}
		var c struct {
			Registries []struct {
				Type string `yaml:"type"`
				Ref  string `yaml:"ref"`
			} `yaml:"registries"`
		}
		if err := yaml.Unmarshal(b, &c); err != nil {
			return nil, fmt.Errorf("aqua の設定 %s が読めない: %v", p, err)
		}
		for _, r := range c.Registries {
			if r.Type == "standard" && r.Ref != "" {
				refs = append(refs, r.Ref)
			}
		}
	}
	return refs, nil
}

// gitRoot は打った所から上へ辿った、.git のある最初のフォルダ。無ければ空。
func gitRoot() string {
	d, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		up := filepath.Dir(d)
		if up == d {
			return ""
		}
		d = up
	}
}

// satisfies は ref（v1.2.3）が、コンマで区切った比べ（=・!=・>・>=・<・<=）を全部満たすか。ほかの書き方は誤りにする。
func satisfies(ref, expr string) (bool, error) {
	v, err := semverParts(ref)
	if err != nil {
		return false, err
	}
	for _, c := range strings.Split(expr, ",") {
		c = strings.TrimSpace(c)
		op := ""
		for _, o := range []string{">=", "<=", "!=", ">", "<", "="} {
			if strings.HasPrefix(c, o) {
				op = o
				break
			}
		}
		if op == "" {
			return false, fmt.Errorf("比べ %q が読めない", c)
		}
		w, err := semverParts(strings.TrimSpace(strings.TrimPrefix(c, op)))
		if err != nil {
			return false, err
		}
		d := slices.Compare(v, w)
		if !map[string]bool{">=": d >= 0, "<=": d <= 0, "!=": d != 0, ">": d > 0, "<": d < 0, "=": d == 0}[op] {
			return false, nil
		}
	}
	return true, nil
}

// semverParts は v1.2.3 か 1.2.3 を 3 つの数にする。
func semverParts(s string) ([]int, error) {
	f := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(f) != 3 {
		return nil, fmt.Errorf("バージョン %q が読めない", s)
	}
	out := make([]int, 3)
	for i, x := range f {
		n, err := strconv.Atoi(x)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("バージョン %q が読めない", s)
		}
		out[i] = n
	}
	return out, nil
}
