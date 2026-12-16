package andon

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"andon/internal/fsglob"
)

// ADR-0001 決めたこと 4: 作業側の別マシンは image で立てるので、skill を andon のバイナリに go:embed しない（写しが 2 つになる）。
// テストでない Go のファイルの //go:embed が埋め込むファイルを全部引き、skill の置き場（パスの段に skills がある所）と
// SKILL.md が無いことを見る。埋め込むファイルが 1 つも引けない回は、何も見ていないので落とす。
func TestNoSkillsEmbedded(t *testing.T) {
	files, err := embeddedFiles(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"schema/report.schema.json", "process/states/issue.yaml", "internal/digest/digest.html.tmpl"} {
		if !slices.Contains(files, want) {
			t.Fatalf("埋め込むファイルに %s が無い（//go:embed の読みが何も見ていない）: %d 件", want, len(files))
		}
	}
	if got := skillFiles(files); len(got) > 0 {
		t.Errorf("skill を andon のバイナリに埋め込んでいる（ADR-0001 決めたこと 4。skill は image の /opt/andon で配る）: %v", got)
	}

	// 検査が当たる場合があること: skill の置き場を丸ごと・1 つのファイルを引用符で・下の package から埋め込む写しは落ちる
	for name, c := range map[string]struct{ src, at string }{
		"package を丸ごと":        {"//go:embed all:package\nvar P embed.FS\n", "embed.go"},
		"引用符の SKILL.md":       {"//go:embed \"package/skills/worker/SKILL.md\"\nvar S []byte\n", "embed.go"},
		"手引きだけ":               {"//go:embed package/skills/*/playbooks/*.md\nvar P embed.FS\n", "embed.go"},
		"下の package の skills": {"//go:embed skills\nvar P embed.FS\n", "internal/x/x.go"},
	} {
		root := t.TempDir()
		put := func(rel, body string) {
			p := filepath.Join(root, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		put("package/skills/worker/SKILL.md", "x")
		put("package/skills/worker/playbooks/a.md", "x")
		put("internal/x/skills/a.md", "x")
		put("schema/a.schema.json", "{}")
		put("x_test.go", "package andon\n\n//go:embed all:package\nvar T embed.FS\n") // テストは数えない
		put(c.at, "package andon\n\nimport \"embed\"\n\n//go:embed schema/*.schema.json\nvar Schemas embed.FS\n\n"+c.src)
		got, err := embeddedFiles(root)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(skillFiles(got)) == 0 {
			t.Errorf("%s: skill を埋め込む写しを通した（引いたファイル: %v）", name, got)
		}
	}
	// 当たらない場合: skill の無い埋め込みとテストの中の埋め込みだけなら通る
	root := t.TempDir()
	for rel, body := range map[string]string{
		"embed.go":                       "package andon\n\n//go:embed schema/*.schema.json\nvar Schemas embed.FS\n",
		"x_test.go":                      "package andon\n\n//go:embed all:package\nvar T embed.FS\n",
		"schema/a.schema.json":           "{}",
		"package/skills/worker/SKILL.md": "x",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := embeddedFiles(root); err != nil || len(skillFiles(got)) > 0 || !slices.Contains(got, "schema/a.schema.json") {
		t.Errorf("skill の無い埋め込みを断った: %v %v", got, err)
	}
}

var embedLine = regexp.MustCompile(`^//go:embed\s+(.+)$`)
var embedArg = regexp.MustCompile("\"[^\"]*\"|`[^`]*`|\\S+")

// embeddedFiles は root の下のテストでない Go のファイルの //go:embed が埋め込むファイルを、root からのパスで返す。
// go の道具が見ない置き場（. と _ で始まるフォルダ・testdata・別の go.mod の下）と node_modules は見ない。
// 読めないフォルダとファイルは誤りにする（無いと取り違えない）。
func embeddedFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if p != root && (strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") || n == "testdata" || n == "node_modules") {
				return filepath.SkipDir
			}
			if p != root {
				if _, err := os.Lstat(filepath.Join(p, "go.mod")); err == nil {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			m := embedLine.FindStringSubmatch(strings.TrimSpace(sc.Text()))
			if m == nil {
				continue
			}
			for _, a := range embedArg.FindAllString(m[1], -1) {
				a = strings.Trim(a, "\"`")
				a = strings.TrimPrefix(a, "all:")
				got, err := embedMatches(root, filepath.Join(filepath.Dir(p), a))
				if err != nil {
					return fmt.Errorf("%s の //go:embed %s: %w", p, a, err)
				}
				out = append(out, got...)
			}
		}
		return sc.Err()
	})
	slices.Sort(out)
	return slices.Compact(out), err
}

// embedMatches は pattern に当たるファイルを、フォルダなら下の全部を、root からのパスで返す。
func embedMatches(root, pattern string) ([]string, error) {
	ms, err := fsglob.Glob(pattern)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range ms {
		err := filepath.WalkDir(m, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				rel, err := filepath.Rel(root, p)
				if err != nil {
					return err
				}
				out = append(out, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// skillFiles は files のうち skill のもの（パスの段に skills がある・名前が SKILL.md）。
func skillFiles(files []string) []string {
	var out []string
	for _, f := range files {
		if slices.Contains(strings.Split(f, "/"), "skills") || filepath.Base(f) == "SKILL.md" {
			out = append(out, f)
		}
	}
	return out
}
