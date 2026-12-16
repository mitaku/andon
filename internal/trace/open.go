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
// otel-tui が PATH に無ければ、一時のフォルダに aqua の設定を書いて aqua exec で取る。セルとイメージの aqua.yaml には書かない。
// 受け口（127.0.0.1:4318）とぶつけないよう、OTLP の口は 127.0.0.1 の空いたポートに限る。
func open(t *Trace, otlp map[string]any, stderr io.Writer) error {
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
	if err := errors.Join(writeLines(f, otlp, lineLimit), f.Close()); err != nil {
		return err
	}
	ports, err := freePorts(2)
	if err != nil {
		return fmt.Errorf("空いたポートが取れない: %v", err)
	}
	args := []string{"--from-json-file", file, "--host", "127.0.0.1",
		"--http", strconv.Itoa(ports[0]), "--grpc", strconv.Itoa(ports[1]), "--disable-internal-metrics"}
	var c *exec.Cmd
	if bin, err := exec.LookPath("otel-tui"); err == nil {
		c = exec.Command(bin, args...)
	} else {
		aqua, err := exec.LookPath("aqua")
		if err != nil {
			return errors.New("otel-tui も aqua も PATH に無い")
		}
		cfg := filepath.Join(dir, "aqua.yaml")
		body := "checksum:\n  enabled: true\n  require_checksum: true\n  supported_envs:\n    - all\n" +
			"registries:\n  - type: standard\n    ref: " + aquaRef() + "\npackages:\n  - name: " + otelTUI + "\n"
		if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(stderr, "andon issue trace: otel-tui が無いので、一時の aqua の設定で %s を取る（セルの aqua.yaml には書かない）\n", otelTUI)
		env := aquaEnv()
		sum := exec.Command(aqua, "-c", cfg, "update-checksum")
		sum.Dir, sum.Env, sum.Stdout, sum.Stderr = dir, env, stderr, stderr
		if err := sum.Run(); err != nil {
			return fmt.Errorf("aqua update-checksum: %v", err)
		}
		c = exec.Command(aqua, append([]string{"-c", cfg, "exec", "--", "otel-tui"}, args...)...)
		c.Dir, c.Env = dir, env
	}
	fmt.Fprintf(stderr, "andon issue trace: %s を otel-tui で開く（127.0.0.1:%d。閉じると一時のファイルを消す）\n", t.Issue, ports[0])
	// 閲覧器の中の Ctrl-C や端末を閉じたときの信号で andon が先に落ちると片付けが走らないので、閲覧器が走る間は andon で受けない（閲覧器が受けて終わる）。
	signal.Ignore(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Reset(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	if err := runViewer(c); err != nil {
		return fmt.Errorf("otel-tui: %v", err)
	}
	return nil
}

// lineLimit は --open が書く 1 行の大きさの目安。otel-tui が読ませる Collector の otlp_json_file は、
// 1 行を 1 MiB（max_log_size の既定）までしか読まず、それを超える行のトレースは画面に出ない。
const lineLimit = 512 << 10

// writeLines は OTLP の resourceSpans を、resource と scope ごとに span を分けて、1 行が limit を超えないよう
// いくつもの行（どれも同じトレースの id）に書く。span 1 つで limit を超えるときだけ、その span を 1 行で書く。
func writeLines(w io.Writer, otlp map[string]any, limit int) error {
	rss, _ := otlp["resourceSpans"].([]any)
	for _, r := range rss {
		rs, _ := r.(map[string]any)
		sss, _ := rs["scopeSpans"].([]any)
		for _, x := range sss {
			ss, _ := x.(map[string]any)
			spans, _ := ss["spans"].([]any)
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
					return err
				}
				if len(part) > 0 && size+len(b) > limit {
					if err := line(part); err != nil {
						return err
					}
					part, size = nil, 0
				}
				part = append(part, sp)
				size += len(b) + 1
			}
			if len(part) > 0 {
				if err := line(part); err != nil {
					return err
				}
			}
		}
	}
	return nil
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

// aquaEnv は aqua に渡す環境。AQUA_GLOBAL_CONFIG を外し、一時の設定だけを読ませる（policy はそのまま効く）。
func aquaEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "AQUA_GLOBAL_CONFIG=") {
			env = append(env, e)
		}
	}
	return env
}

// aquaRef は、セルの aqua の設定（AQUA_GLOBAL_CONFIG の並び）にある標準の登録簿の ref。
// policy が ref を固定しているので、セルと同じ ref を使う。読めなければ standardRef。
func aquaRef() string {
	for _, p := range filepath.SplitList(os.Getenv("AQUA_GLOBAL_CONFIG")) {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var c struct {
			Registries []struct {
				Type string `yaml:"type"`
				Ref  string `yaml:"ref"`
			} `yaml:"registries"`
		}
		if yaml.Unmarshal(b, &c) != nil {
			continue
		}
		for _, r := range c.Registries {
			if r.Type == "standard" && r.Ref != "" {
				return r.Ref
			}
		}
	}
	return standardRef
}
