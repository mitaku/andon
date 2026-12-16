package signal

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"andon/internal/delegate"
	"andon/internal/ledger"
)

// jsonDecode は出所の応答を読む（知らないキーは無視。出所の形は Andon の約束ではない）。
func jsonDecode(b []byte, v any) error { return json.Unmarshal(b, v) }

func CollectMain(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return run("collect", args, stdin, stdout, stderr)
}

func DeliveredMain(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return run("delivered", args, stdin, stdout, stderr)
}

func AuthMain(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return run("auth", args, stdin, stdout, stderr)
}

func run(cmd string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	usage := func() int {
		fmt.Fprint(stderr, map[string]string{"collect": CollectUsage, "delivered": DeliveredUsage, "auth": AuthUsage}[cmd])
		return 2
	}
	args = append([]string{cmd}, args...)
	switch args[0] {
	case "collect":
		given, due := "", false
		for rest := args[1:]; len(rest) > 0; {
			switch {
			case rest[0] == "--due" && !due:
				due, rest = true, rest[1:]
			case rest[0] == "--project" && len(rest) > 1 && given == "":
				given, rest = rest[1], rest[2:]
			default:
				return usage()
			}
		}
		ws := delegate.Workspace()
		slug, err := delegate.ProjectSlug(ws, given)
		if err != nil {
			fmt.Fprintf(stderr, "andon signal collect: %v\n", err)
			return 2
		}
		p, err := delegate.ReadProject(ws, slug)
		if errors.Is(err, delegate.ErrAbsent) {
			p, err = nil, nil
		}
		if err != nil {
			fmt.Fprintf(stderr, "andon signal collect: %v\n", err)
			return 1
		}
		failed, err := Collect(Options{Slug: slug, Project: p, Path: Path(slug), TokenDir: TokenDir(), Now: time.Now(), GH: RunGH, Due: due}, stdout)
		if err != nil {
			fmt.Fprintf(stderr, "andon signal collect: %v\n", err)
			return 1
		}
		if failed > 0 {
			return 1
		}
		return 0
	case "delivered":
		var rest []string
		given := ""
		for in := args[1:]; len(in) > 0; { // --project は動詞のあとならどこでも（ADR-0053 決めたこと 4）
			switch {
			case in[0] == "--project" && len(in) > 1 && given == "":
				given, in = in[1], in[2:]
			case in[0] == "--project":
				return usage()
			default:
				rest, in = append(rest, in[0]), in[1:]
			}
		}
		if len(rest) != 2 {
			return usage()
		}
		// 書くのは dispatcher だけ（dispatcher は HC_TERMINAL_ID=dispatcher で打つ。kanban の by と同じ見分け）。
		// 担当やほかの端末が打てば、届けていない now の信号が届かなくなるので断る（同じユーザーなので守りではなく、取り違えの止め）
		if "terminal:"+os.Getenv("HC_TERMINAL_ID") != ledger.DispatcherBy {
			fmt.Fprintln(stderr, "andon signal mark-delivered: 打つのは dispatcher だけ（HC_TERMINAL_ID=dispatcher）。記録は変えない")
			return 2
		}
		episode, err := strconv.Atoi(rest[1])
		if err != nil {
			return usage()
		}
		slug, err := delegate.ProjectSlug(delegate.Workspace(), given)
		if err != nil {
			fmt.Fprintf(stderr, "andon signal mark-delivered: %v\n", err)
			return 2
		}
		if _, err := Delivered(Path(slug), rest[0], episode); err != nil {
			fmt.Fprintf(stderr, "andon signal mark-delivered: %v\n", err)
			return 1
		}
		return 0
	case "auth":
		if len(args) != 2 {
			return usage()
		}
		if err := Auth(args[1], TokenDir(), stdin, stderr); err != nil {
			fmt.Fprintf(stderr, "andon signal auth: %v\n", err)
			return 2
		}
		return 0
	}
	return usage()
}

// Auth はトークンを1行読んで dir/<source>.token に mode 600 で置く（ADR-0011 決めたこと 10）。
// GitHub の出所は gh の資格情報を使うので置かない。
func Auth(source, dir string, stdin io.Reader, w io.Writer) error {
	switch {
	case strings.HasPrefix(source, "github-"):
		return errors.New("GitHub の出所は gh の資格情報をそのまま使う（gh auth login）。置くものは無い")
	case !slices.Contains(delegate.SignalSources, source):
		return fmt.Errorf("知らない出所: %q（sentry・linear・cloudflare）", source)
	}
	return PlaceToken(dir, source, source+" のトークン（読み取り専用の scope で作る。linear はコメントが書けるまで）", stdin, w)
}

// PlaceToken は prompt を出してトークンを1行読み、dir/<name>.token に mode 600 で置く（andon signal auth・andon digest auth）。
// 端末なら打った文字を出さない。トークンは誤りの文にも出さない。
func PlaceToken(dir, name, prompt string, stdin io.Reader, w io.Writer) error {
	fmt.Fprintf(w, "%s: ", prompt)
	restore := noEcho(stdin)
	tok, err := bufio.NewReader(stdin).ReadString('\n')
	restore()
	fmt.Fprintln(w)
	if err != nil && (!errors.Is(err, io.EOF) || tok == "") {
		return errors.New("トークンが読めない（標準入力に1行で渡す）")
	}
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.ContainsAny(tok, " \t\r\n") || ctrlRe.MatchString(tok) {
		return errors.New("トークンは空白も制御文字も無い1語")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, name+".token")
	tmp := path + ".tmp"
	_ = os.Remove(tmp) //nolint:errcheck // 前に残った写しを退けるだけ。消せなければ次の O_EXCL の作成が断る
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(tok + "\n"); err != nil {
		f.Close() //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	fmt.Fprintf(w, "置いた: %s（mode 600）\n", path)
	return nil
}
