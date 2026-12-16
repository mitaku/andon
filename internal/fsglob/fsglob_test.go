package fsglob

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

func tree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, p := range []string{
		"projects/a/kanban/config.yaml",
		"projects/b/kanban/config.yaml",
		"projects/c/README.md",
		"projects/file",
		"top.md",
		"z.md",
	} {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// filepath.Glob と同じ当たりを同じ順で返す（読めないフォルダが無いとき）。
func TestSameAsFilepathGlob(t *testing.T) {
	root := tree(t)
	for _, pat := range []string{
		"projects/*/kanban/config.yaml",
		"*.md",
		"projects/*",
		"projects/file/*",
		"projects/a/kanban/config.yaml",
		"missing/*/x",
		"missing",
		"projects/[ab]/kanban/*",
	} {
		pat = filepath.Join(root, pat)
		want, err := filepath.Glob(pat)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Glob(pat)
		if err != nil {
			t.Fatalf("%s: %v", pat, err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", pat, got, want)
		}
	}
}

func TestBadPattern(t *testing.T) {
	if _, err := Glob("[" + t.TempDir()); !errors.Is(err, filepath.ErrBadPattern) {
		t.Fatalf("err = %v", err)
	}
}

// 一覧できないフォルダと、探せないフォルダ（途中のフォルダの x が無い）は、filepath.Glob が黙って外すが、Glob は誤りで返す。
func TestUnreadableIsError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root は権限で断られない")
	}
	for _, c := range []struct {
		name string
		mode os.FileMode
		pat  string
	}{
		{"一覧できない", 0o311, "projects/*/kanban/config.yaml"},
		{"探せない", 0o600, "projects/*/kanban/config.yaml"},
		{"メタの無い形で探せない", 0o600, "projects/b/kanban/config.yaml"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := tree(t)
			dir := filepath.Join(root, "projects", "b")
			if c.name == "一覧できない" {
				dir = filepath.Join(root, "projects")
			}
			if err := os.Chmod(dir, c.mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			pat := filepath.Join(root, c.pat)
			old, err := filepath.Glob(pat)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Glob(pat)
			if err == nil {
				t.Fatalf("誤りが返らない: %v（filepath.Glob は %v）", got, old)
			}
			if got != nil {
				t.Errorf("誤りと一緒に当たりを返した: %v", got)
			}
		})
	}
}

// Stat のあと ReadDir の前にフォルダが消えた（ほかのプロセスが片付けた）ときは、はじめから無かったのと同じく当たりなし。
// フォルダでないものに替わったときも同じ。読めないものだけを誤りにする。
func TestVanishedBetweenStatAndReadDir(t *testing.T) {
	root := tree(t)
	for _, c := range []struct {
		name string
		err  error
	}{
		{"消えた", &os.PathError{Op: "open", Path: "x", Err: syscall.ENOENT}},
		{"フォルダでなくなった", &os.PathError{Op: "open", Path: "x", Err: syscall.ENOTDIR}},
	} {
		t.Run(c.name, func(t *testing.T) {
			gone := filepath.Join(root, "projects", "b")
			readDir = func(dir string) ([]os.DirEntry, error) {
				if dir == gone {
					return nil, c.err
				}
				return os.ReadDir(dir)
			}
			t.Cleanup(func() { readDir = os.ReadDir })
			got, err := Glob(filepath.Join(root, "projects", "*", "kanban", "config.yaml"))
			if err != nil {
				t.Fatalf("誤りになった: %v", err)
			}
			if want := []string{filepath.Join(root, "projects", "a", "kanban", "config.yaml")}; !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
	// 読めない（権限）誤りは今までどおり誤り
	readDir = func(dir string) ([]os.DirEntry, error) {
		return nil, &os.PathError{Op: "open", Path: dir, Err: syscall.EACCES}
	}
	t.Cleanup(func() { readDir = os.ReadDir })
	if _, err := Glob(filepath.Join(root, "projects", "*")); err == nil {
		t.Error("権限の誤りが当たりなしになった")
	}
}
