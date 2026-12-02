package gate

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// checkPlaceCopies は root の下の Go のファイル（_test.go と .git・testdata・node_modules・vendor・入れ子の repo や worktree を除く）で、
// 値が CheckPlaces の glob と同じ文字列になる定数の式が書かれた所を「ファイル:行」で返す。
// 値は型検査器で求めるので、文字列の足し算・定数の名前・ほかの package の定数を通して組んだ写しも見つける。
func checkPlaceCopies(t *testing.T, root string) map[string][]string {
	t.Helper()
	module := ""
	if b, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil {
		for _, ln := range strings.Split(string(b), "\n") {
			if m, ok := strings.CutPrefix(strings.TrimSpace(ln), "module "); ok {
				module = strings.TrimSpace(m)
				break
			}
		}
	}
	if module == "" {
		t.Fatalf("%s/go.mod の module が読めない", root)
	}
	fset := token.NewFileSet()
	pkgs := map[string][]*ast.File{} // repo からの相対のフォルダ → 1つの package のファイル
	rel := map[*ast.File]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if p != root && (name == ".git" || name == "testdata" || name == "node_modules" || name == "vendor") {
				return filepath.SkipDir
			}
			if _, err := os.Lstat(filepath.Join(p, ".git")); p != root && err == nil {
				return filepath.SkipDir // 入れ子の repo・worktree は別の木
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(root, p)
		r = filepath.ToSlash(r)
		dir := path.Dir(r)
		if prev := pkgs[dir]; len(prev) > 0 && prev[0].Name.Name != file.Name.Name {
			return nil // 同じフォルダの別の package（go:build ignore の台本など）は、名前の順で先のものだけを見る
		}
		pkgs[dir] = append(pkgs[dir], file)
		rel[file] = r
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	checked := map[string]*types.Package{}
	var imp importerFunc
	check := func(dir string) *types.Package {
		if p, ok := checked[dir]; ok {
			return p
		}
		importPath := module
		if dir != "." {
			importPath += "/" + dir
		}
		checked[dir] = types.NewPackage(importPath, pkgs[dir][0].Name.Name) // 循環の守り
		conf := types.Config{Importer: imp, Error: func(error) {}}
		p, _ := conf.Check(importPath, fset, pkgs[dir], info) // repo の外の package は空なので、誤りは捨てて定数だけを使う
		checked[dir] = p
		return p
	}
	imp = func(importPath string) (*types.Package, error) {
		if dir, ok := strings.CutPrefix(importPath, module+"/"); ok && len(pkgs[dir]) > 0 {
			return check(dir), nil
		}
		p := types.NewPackage(importPath, path.Base(importPath))
		p.MarkComplete()
		return p, nil
	}
	hits := map[string][]string{}
	for dir, files := range pkgs {
		check(dir)
		for _, file := range files {
			ast.Inspect(file, func(n ast.Node) bool {
				expr, ok := n.(ast.Expr)
				if !ok {
					return true
				}
				tv := info.Types[expr]
				if tv.Value == nil || tv.Value.Kind() != constant.String {
					return true
				}
				if s := constant.StringVal(tv.Value); slices.Contains(CheckPlaces, s) {
					hits[s] = append(hits[s], rel[file]+":"+strconv.Itoa(fset.Position(expr.Pos()).Line))
				}
				return false
			})
		}
	}
	for _, w := range hits {
		slices.Sort(w)
	}
	return hits
}

// 検査の置き場の glob は CheckPlaces だけに置く。ほかの command は CheckPlaceFiles・IsCheckPlace で読み、写しを持たない。
func TestCheckPlacesDefinedOnlyHere(t *testing.T) {
	hits := checkPlaceCopies(t, filepath.Join("..", ".."))
	for _, g := range CheckPlaces {
		where := hits[g]
		// 当たる場合があること: 定義そのものを1か所だけ見つける
		if len(where) != 1 || !strings.HasPrefix(where[0], "internal/gate/gate.go:") {
			t.Errorf("検査の置き場の glob %q の写しがある（定義は internal/gate/gate.go の CheckPlaces だけに置く）: %v", g, where)
		}
	}
}

// 写しの探し方の自己確認: 生の文字列・足し算・括弧・定数の名前・ほかの package の定数で組んだ写しを見つけ、
// 別の文字列・定数でない式・テスト・入れ子の worktree は数えない。
func TestCheckPlaceCopiesFindsCopies(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/x\n\ngo 1.22\n")
	write("cmd/x/x.go", `package x

import (
	"os"

	"example.com/x/internal/y"
)

const wf = ".github/" + "workflows/"

var a = []string{`+"`tests/**`"+`, "tray/" + ("test/**"), "tray/package.json", "tests/*"}

var b = wf + "**"

var c = y.Dir + "e2e.mjs"

var d = os.Getenv("X") + "tests/" + "*"
`)
	write("internal/y/y.go", "package y\n\nconst Dir = \"tray/scripts/\"\n")
	write("cmd/x/x_test.go", "package x\n\nvar e = \"tests/**\"\n")
	write(".claude/worktrees/w/.git", "gitdir: elsewhere\n")
	write(".claude/worktrees/w/y.go", "package w\n\nvar f = \"tests/**\"\n")
	hits := checkPlaceCopies(t, root)
	want := map[string][]string{
		"tests/**":             {"cmd/x/x.go:11"},
		"tray/test/**":         {"cmd/x/x.go:11"},
		"tray/package.json":    {"cmd/x/x.go:11"},
		".github/workflows/**": {"cmd/x/x.go:13"},
		"tray/scripts/e2e.mjs": {"cmd/x/x.go:15"},
	}
	if len(hits) != len(want) {
		t.Fatalf("見つけた写し %v, want %v", hits, want)
	}
	for g, w := range want {
		if !slices.Equal(hits[g], w) {
			t.Errorf("%q の写し %v, want %v", g, hits[g], w)
		}
	}
}
