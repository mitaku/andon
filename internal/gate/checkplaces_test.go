package gate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// checkPlaceCopies は root の下の Go のファイル（_test.go と .git・testdata・node_modules・vendor・入れ子の repo や worktree を除く）で、
// CheckPlaces の glob と同じ文字列の定数（文字列の足し算で組んだものも）が書かれた所を「ファイル:行」で返す。
func checkPlaceCopies(t *testing.T, root string) map[string][]string {
	t.Helper()
	hits := map[string][]string{}
	fset := token.NewFileSet()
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
		rel, _ := filepath.Rel(root, p)
		ast.Inspect(file, func(n ast.Node) bool {
			expr, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			s, ok := constString(expr)
			if !ok {
				return true
			}
			if slices.Contains(CheckPlaces, s) {
				hits[s] = append(hits[s], filepath.ToSlash(rel)+":"+strconv.Itoa(fset.Position(expr.Pos()).Line))
			}
			return false
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hits
}

// constString は文字列の定数と、その足し算だけでできた式の値を返す。
func constString(e ast.Expr) (string, bool) {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(v.Value)
		return s, err == nil
	case *ast.ParenExpr:
		return constString(v.X)
	case *ast.BinaryExpr:
		if v.Op != token.ADD {
			return "", false
		}
		x, ok := constString(v.X)
		if !ok {
			return "", false
		}
		y, ok := constString(v.Y)
		return x + y, ok
	}
	return "", false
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

// 写しの探し方の自己確認: 別のファイルの写しを、生の文字列・足し算・括弧の形でも見つけ、別の文字列・テスト・入れ子の worktree は数えない。
func TestCheckPlaceCopiesFindsCopies(t *testing.T) {
	root := t.TempDir()
	src := "package x\n\nvar a = []string{`tests/**`, \"tray/\" + (\"test/**\"), \"tray/package.json\", \"tests/*\"}\n"
	if err := os.MkdirAll(filepath.Join(root, "cmd", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cmd", "x", "x.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cmd", "x", "x_test.go"), []byte("package x\n\nvar b = \"tests/**\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, ".claude", "worktrees", "w")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, ".git"), []byte("gitdir: elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "y.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	hits := checkPlaceCopies(t, root)
	want := map[string][]string{"tests/**": {"cmd/x/x.go:3"}, "tray/test/**": {"cmd/x/x.go:3"}, "tray/package.json": {"cmd/x/x.go:3"}}
	if len(hits) != len(want) {
		t.Fatalf("見つけた写し %v, want %v", hits, want)
	}
	for g, w := range want {
		if !slices.Equal(hits[g], w) {
			t.Errorf("%q の写し %v, want %v", g, hits[g], w)
		}
	}
}
