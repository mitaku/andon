package digest

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ADR-0044 決めたこと 20: Slack の呼び出しと HTML の組み立てに、新しいライブラリを足さない。Slack は標準の net/http で呼び、
// HTML は標準の html/template で組む。次を見る。
//   - digest のテストでないファイルが直に import するのは標準と andon の package だけ。text/template は使わない。
//   - digest のどれかのファイルが net/http と html/template を名前で import し、その名前で使う（_ で読むだけの形は数えない）。
//   - andon の package を辿って届く所に、Slack・HTML・テンプレートの名前の package（包む andon の package も）を置かない。
//     今ある golang.org/x/net/html（tray が報告の HTML を読むのに使う）だけは届いてよい。Slack と HTML に関係の無い外のライブラリは見ない。
//
// 外のライブラリの中身を、名前を変えた andon の package に写して使う形は、import の字面に出ないので見ない。
var digestHTMLLibs = []string{"golang.org/x/net/html", "golang.org/x/net/html/atom"}

// Slack・HTML・テンプレートの道具と読める import のパスの語
var slackOrHTML = regexp.MustCompile(`(?i)slack|html|templ|markup|markdown|goldmark|third_party|vendor`)

func TestDigestNoNewLibraries(t *testing.T) {
	got, err := digestLibProblems(readPkgFromDisk(filepath.Join("..", "..")))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Errorf("ダイジェストの Slack と HTML が新しいライブラリに頼る（ADR-0044 決めたこと 20）:\n%s", strings.Join(got, "\n"))
	}

	// 検査が当たる場合があること: 決定を破る写しはどれも落ちる
	const build = "package digest\nimport (\n\t\"html/template\"\n\t\"andon/internal/ledger\"\n)\nvar t = template.New(\"x\")\n"
	const slack = "package digest\nimport \"net/http\"\nvar c = http.Client{}\n"
	ok := map[string]map[string]string{
		"andon/internal/digest": {"build.go": build, "slack.go": slack},
		"andon/internal/ledger": {"ledger.go": "package ledger\nimport \"go.yaml.in/yaml/v3\"\n"},
	}
	run := func(pkg, file, src string) ([]string, error) {
		pkgs := map[string]map[string]string{}
		for k, v := range ok {
			pkgs[k] = map[string]string{}
			for f, s := range v {
				pkgs[k][f] = s
			}
		}
		if pkgs[pkg] == nil {
			pkgs[pkg] = map[string]string{}
		}
		if src == "" {
			delete(pkgs[pkg], file)
		} else {
			pkgs[pkg][file] = src
		}
		if pkg == "andon/internal/slackgo" || pkg == "andon/internal/third_party/slackgo" {
			pkgs["andon/internal/ledger"]["ledger.go"] = "package ledger\nimport \"" + pkg + "\"\n"
		}
		return digestLibProblems(fakePkgs(pkgs))
	}
	if p, err := run("andon/internal/digest", "build.go", build); err != nil || len(p) > 0 {
		t.Fatalf("揃った写しを断った: %v %v", p, err)
	}
	for name, c := range map[string]struct{ pkg, file, src, want string }{
		"Slack のライブラリを直に":            {"andon/internal/digest", "slack.go", "package digest\nimport (\n\t\"net/http\"\n\tslack \"github.com/slack-go/slack\"\n)\nvar c = http.Client{}\n", "github.com/slack-go/slack"},
		"包む package を挟む":             {"andon/internal/ledger", "ledger.go", "package ledger\nimport (\n\t\"go.yaml.in/yaml/v3\"\n\t\"github.com/slack-go/slack\"\n)\n", "github.com/slack-go/slack"},
		"HTML を text/template で":     {"andon/internal/digest", "build.go", "package digest\nimport (\n\t\"html/template\"\n\t\"text/template\"\n\t\"andon/internal/ledger\"\n)\n", "text/template"},
		"HTML を html/template で組まない": {"andon/internal/digest", "build.go", "package digest\nimport \"andon/internal/ledger\"\n", "html/template"},
		"Slack を net/http で呼ばない":     {"andon/internal/digest", "slack.go", "package digest\nimport \"bytes\"\n", "net/http"},
		"HTML のライブラリを足す":             {"andon/internal/digest", "render.go", "package digest\nimport \"github.com/a-h/templ\"\n", "github.com/a-h/templ"},
		// 反論の段で見つけた素通りの形
		"写したライブラリを andon の名前で":    {"andon/internal/third_party/slackgo", "slack.go", "package slackgo\nimport \"net/http\"\n", "third_party"},
		"包む package の名前で":         {"andon/internal/slackgo", "slack.go", "package slackgo\nimport \"net/http\"\n", "slackgo"},
		"html/template を _ で読むだけ": {"andon/internal/digest", "build.go", "package digest\nimport (\n\t_ \"html/template\"\n\t\"strings\"\n)\nvar b strings.Builder\n", "html/template"},
		"net/http を名前で使わない":       {"andon/internal/digest", "slack.go", "package digest\nimport \"net/http\"\n", "net/http"},
		"Markdown の道具を辿って":        {"andon/internal/ledger", "ledger.go", "package ledger\nimport \"github.com/yuin/goldmark\"\n", "goldmark"},
	} {
		p, err := run(c.pkg, c.file, c.src)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.Contains(strings.Join(p, "\n"), c.want) {
			t.Errorf("%s: 理由に %s が出ない（素通りした）: %v", name, c.want, p)
		}
	}
	// 当たらない場合: Slack と HTML に関係の無い外のライブラリを辿った先に足す・Slack のファイルの名前を変える
	if p, err := run("andon/internal/ledger", "ledger.go", "package ledger\nimport (\n\t\"go.yaml.in/yaml/v3\"\n\t\"github.com/BurntSushi/toml\"\n\t\"golang.org/x/sys/unix\"\n)\n"); err != nil || len(p) > 0 {
		t.Errorf("関係の無いライブラリを辿った先に足した写しを断った: %v %v", p, err)
	}
	renamed := map[string]map[string]string{"andon/internal/digest": {"build.go": build, "post.go": slack}, "andon/internal/ledger": ok["andon/internal/ledger"]}
	if p, err := digestLibProblems(fakePkgs(renamed)); err != nil || len(p) > 0 {
		t.Errorf("Slack のファイルの名前を変えた写しを断った: %v %v", p, err)
	}
	// 読めない package を空と取り違えない
	if _, err := digestLibProblems(func(string) (map[string]string, error) { return nil, errors.New("読めない") }); err == nil {
		t.Error("読めない package を誤りにしなかった")
	}
}

// pkgReader は import のパスの package のテストでない Go のファイル（名前と中身）を返す。
type pkgReader func(importPath string) (map[string]string, error)

func fakePkgs(m map[string]map[string]string) pkgReader {
	return func(p string) (map[string]string, error) {
		files, ok := m[p]
		if !ok {
			return nil, fmt.Errorf("%s が無い", p)
		}
		return files, nil
	}
}

func readPkgFromDisk(root string) pkgReader {
	return func(p string) (map[string]string, error) {
		dir := root // andon は repo の根の package
		if p != "andon" {
			dir = filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(p, "andon/")))
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		out := map[string]string{}
		for _, e := range ents {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, n))
			if err != nil {
				return nil, err
			}
			out[n] = string(b)
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("%s に Go のファイルが無い", dir)
		}
		return out, nil
	}
}

func isStd(p string) bool { return !strings.Contains(strings.SplitN(p, "/", 2)[0], ".") }

func isAndon(p string) bool { return p == "andon" || strings.HasPrefix(p, "andon/") }

// goImport は 1 つの import（パスと、ファイルの中で使う名前。_ と . はそのまま）。
type goImport struct{ path, name string }

// digestLibProblems は ADR-0044 決めたこと 20 を破る所を返す。
func digestLibProblems(read pkgReader) ([]string, error) {
	type file struct {
		src     string
		imports []goImport
	}
	parse := func(p string) (map[string]file, error) {
		files, err := read(p)
		if err != nil {
			return nil, err
		}
		out := map[string]file{}
		for name, src := range files {
			f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %w", p, name, err)
			}
			fl := file{src: src}
			for _, im := range f.Imports {
				s, err := strconv.Unquote(im.Path.Value)
				if err != nil {
					return nil, err
				}
				n := s[strings.LastIndex(s, "/")+1:]
				if im.Name != nil {
					n = im.Name.Name
				}
				fl.imports = append(fl.imports, goImport{s, n})
			}
			out[name] = fl
		}
		return out, nil
	}
	const start = "andon/internal/digest"
	var bad []string
	direct, err := parse(start)
	if err != nil {
		return nil, err
	}
	// used: 標準の path を、どれかのファイルが名前で import し、その名前で使うか
	used := func(path string) bool {
		for _, f := range direct {
			for _, im := range f.imports {
				if im.path == path && im.name != "_" && (im.name == "." || strings.Contains(f.src, im.name+".")) {
					return true
				}
			}
		}
		return false
	}
	for name, f := range direct {
		for _, im := range f.imports {
			if !isStd(im.path) && !isAndon(im.path) {
				bad = append(bad, fmt.Sprintf("internal/digest/%s が外のライブラリ %s を直に import する", name, im.path))
			}
			if im.path == "text/template" {
				bad = append(bad, fmt.Sprintf("internal/digest/%s が text/template を import する（HTML は html/template で組む）", name))
			}
		}
	}
	if !used("html/template") {
		bad = append(bad, "internal/digest が html/template を名前で import して使わない（HTML は html/template で組む）")
	}
	if !used("net/http") {
		bad = append(bad, "internal/digest が net/http を名前で import して使わない（Slack は標準の HTTP で呼ぶ）")
	}
	// andon の package を辿って、Slack・HTML・テンプレートの名前の package に届かないかを見る
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		files, err := parse(p)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			for _, im := range f.imports {
				s := im.path
				switch {
				case isAndon(s):
					if seen[s] {
						continue
					}
					seen[s] = true
					queue = append(queue, s)
					if slackOrHTML.MatchString(s) {
						bad = append(bad, fmt.Sprintf("digest から %s を辿って、Slack・HTML の道具と読める名前の andon の package %s に届く", p, s))
					}
				case !isStd(s) && slackOrHTML.MatchString(s) && !slices.Contains(digestHTMLLibs, s):
					bad = append(bad, fmt.Sprintf("digest から %s を辿って、Slack・HTML の新しいライブラリ %s に届く", p, s))
				}
			}
		}
	}
	sort.Strings(bad)
	return compact(bad), nil
}

func compact(s []string) []string {
	var out []string
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}
