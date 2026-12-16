package digest

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ADR-0044 決めたこと 20: Slack の呼び出しと HTML の組み立てに、新しいライブラリを足さない。Slack は標準の net/http で呼び、
// HTML は標準の html/template で組む。digest のテストでないファイルが直に import するのは標準と andon の package だけで、
// andon の package を辿って届く外のライブラリは今の並び（digestLibs）から増えない。包む package を挟んでも辿って見る。
var digestLibs = []string{
	"github.com/BurntSushi/toml",
	"github.com/google/jsonschema-go/jsonschema",
	"go.yaml.in/yaml/v3",
	"golang.org/x/net/html",
	"golang.org/x/net/html/atom",
	"golang.org/x/sys/unix",
}

func TestDigestNoNewLibraries(t *testing.T) {
	got, err := digestLibProblems(readPkgFromDisk(filepath.Join("..", "..")))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Errorf("ダイジェストの Slack と HTML が新しいライブラリに頼る（ADR-0044 決めたこと 20）:\n%s", strings.Join(got, "\n"))
	}

	// 検査が当たる場合があること: 決定を破る写しはどれも落ちる
	ok := map[string]map[string]string{
		"andon/internal/digest": {
			"build.go": "package digest\nimport (\n\t\"html/template\"\n\t\"andon/internal/ledger\"\n)\n",
			"slack.go": "package digest\nimport \"net/http\"\n",
		},
		"andon/internal/ledger": {"ledger.go": "package ledger\nimport \"go.yaml.in/yaml/v3\"\n"},
	}
	if p, err := digestLibProblems(fakePkgs(ok)); err != nil || len(p) > 0 {
		t.Fatalf("揃った写しを断った: %v %v", p, err)
	}
	for name, c := range map[string]struct{ pkg, file, src, want string }{
		"Slack のライブラリを直に":            {"andon/internal/digest", "slack.go", "package digest\nimport (\n\t\"net/http\"\n\tslack \"github.com/slack-go/slack\"\n)\n", "github.com/slack-go/slack"},
		"包む package を挟む":             {"andon/internal/ledger", "ledger.go", "package ledger\nimport (\n\t\"go.yaml.in/yaml/v3\"\n\t\"github.com/slack-go/slack\"\n)\n", "github.com/slack-go/slack"},
		"HTML を text/template で":     {"andon/internal/digest", "build.go", "package digest\nimport (\n\t\"html/template\"\n\t\"text/template\"\n\t\"andon/internal/ledger\"\n)\n", "text/template"},
		"HTML を html/template で組まない": {"andon/internal/digest", "build.go", "package digest\nimport \"andon/internal/ledger\"\n", "html/template"},
		"Slack を net/http で呼ばない":     {"andon/internal/digest", "slack.go", "package digest\nimport \"bytes\"\n", "net/http"},
		"HTML のライブラリを足す":             {"andon/internal/digest", "render.go", "package digest\nimport \"github.com/a-h/templ\"\n", "github.com/a-h/templ"},
	} {
		pkgs := map[string]map[string]string{}
		for k, v := range ok {
			pkgs[k] = map[string]string{}
			for f, s := range v {
				pkgs[k][f] = s
			}
		}
		pkgs[c.pkg][c.file] = c.src
		p, err := digestLibProblems(fakePkgs(pkgs))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.Contains(strings.Join(p, "\n"), c.want) {
			t.Errorf("%s: 理由に %s が出ない（素通りした）: %v", name, c.want, p)
		}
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

// digestLibProblems は ADR-0044 決めたこと 20 を破る所を返す。
func digestLibProblems(read pkgReader) ([]string, error) {
	imports := func(p string) (map[string][]string, error) { // ファイルごとの import
		files, err := read(p)
		if err != nil {
			return nil, err
		}
		out := map[string][]string{}
		for name, src := range files {
			f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %w", p, name, err)
			}
			for _, im := range f.Imports {
				s, err := strconv.Unquote(im.Path.Value)
				if err != nil {
					return nil, err
				}
				out[name] = append(out[name], s)
			}
		}
		return out, nil
	}
	const start = "andon/internal/digest"
	var bad []string
	direct, err := imports(start)
	if err != nil {
		return nil, err
	}
	for name, ims := range direct {
		for _, s := range ims {
			if !isStd(s) && !isAndon(s) {
				bad = append(bad, fmt.Sprintf("internal/digest/%s が外のライブラリ %s を直に import する", name, s))
			}
			if s == "text/template" {
				bad = append(bad, fmt.Sprintf("internal/digest/%s が text/template を import する（HTML は html/template で組む）", name))
			}
		}
	}
	if !slices.Contains(direct["build.go"], "html/template") {
		bad = append(bad, "internal/digest/build.go が html/template を import しない（HTML は html/template で組む）")
	}
	if !slices.Contains(direct["slack.go"], "net/http") {
		bad = append(bad, "internal/digest/slack.go が net/http を import しない（Slack は標準の HTTP で呼ぶ）")
	}
	// andon の package を辿って、届く外のライブラリを集める
	seen := map[string]bool{start: true}
	queue := []string{start}
	libs := map[string]string{} // 外のライブラリ → それを import した andon の package
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		ims, err := imports(p)
		if err != nil {
			return nil, err
		}
		for _, list := range ims {
			for _, s := range list {
				switch {
				case isAndon(s):
					if !seen[s] {
						seen[s] = true
						queue = append(queue, s)
					}
				case !isStd(s):
					libs[s] = p
				}
			}
		}
	}
	var keys []string
	for s := range libs {
		if !slices.Contains(digestLibs, s) {
			keys = append(keys, s)
		}
	}
	sort.Strings(keys)
	for _, s := range keys {
		bad = append(bad, fmt.Sprintf("digest から %s を辿って新しいライブラリ %s に届く（Slack か HTML のためなら決定に反する。ほかの用なら digestLibs に足す）", libs[s], s))
	}
	sort.Strings(bad)
	return bad, nil
}
