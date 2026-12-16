package andon

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"andon/internal/fsglob"
)

// ADR-0001 決めたこと 4: 作業側の別マシンは image で立てるので、skill を andon のバイナリに go:embed しない（写しが 2 つになる）。
// テストでない Go のファイルの //go:embed が埋め込むファイルを全部引き、次のどれも無いことを見る。
//   - skill の置き場（パスの段に skills がある所）のファイルと SKILL.md
//   - 名前を変えた skill の写し（中身が skill のファイルと同じもの・skill の description の文を含むもの。tar・tar.gz・zip の中も見る）
//   - skill の description の文を、テストでない Go のファイルが字面で持つこと（生成した定数に入れる形）
//
// 埋め込むファイルが 1 つも引けない回は、何も見ていないので落とす。
func TestNoSkillsEmbedded(t *testing.T) {
	files, err := allEmbeds(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"schema/report.schema.json", "process/states/issue.yaml", "internal/digest/digest.html.tmpl"} {
		if !slices.Contains(files, want) {
			t.Fatalf("埋め込むファイルに %s が無い（//go:embed の読みが何も見ていない）: %d 件", want, len(files))
		}
	}
	got, err := skillEmbedProblems(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Errorf("skill を andon のバイナリに埋め込んでいる（ADR-0001 決めたこと 4。skill は image の /opt/andon で配る）:\n%s", strings.Join(got, "\n"))
	}

	skill := "---\nname: worker\ndescription: 依頼書を読んで課題を受け持つ担当が最初に読む手順の束\n---\n# worker\n"
	plain := map[string]string{
		"package/skills/worker/SKILL.md":       skill,
		"package/skills/worker/playbooks/a.md": "手引き",
		"internal/x/skills/a.md":               "x",
		"schema/a.schema.json":                 "{}",
		"x_test.go":                            "package andon\n\n//go:embed all:package\nvar T embed.FS\n", // テストは数えない
		"embed.go":                             "package andon\n\nimport \"embed\"\n\n//go:embed schema/*.schema.json\nvar Schemas embed.FS\n",
	}
	// 検査が当たる場合があること: skill を埋め込む写しはどれも落ちる
	for name, c := range map[string]map[string]string{
		"package を丸ごと":             {"embed.go": plain["embed.go"] + "\n//go:embed all:package\nvar P embed.FS\n"},
		"引用符の SKILL.md":            {"embed.go": plain["embed.go"] + "\n//go:embed \"package/skills/worker/SKILL.md\"\nvar S []byte\n"},
		"手引きだけ":                    {"embed.go": plain["embed.go"] + "\n//go:embed package/skills/*/playbooks/*.md\nvar P embed.FS\n"},
		"下の package の skills":      {"internal/x/x.go": "package x\n\n//go:embed skills\nvar P embed.FS\n"},
		"_ で始まる置き場の package":       {"_gen/g/skills/a.md": "x", "_gen/g/g.go": "package g\n\n//go:embed skills\nvar P embed.FS\n"},
		"testdata の下の package":     {"internal/testdata/p/skills/a.md": "x", "internal/testdata/p/p.go": "package p\n\n//go:embed skills\nvar P embed.FS\n"},
		"node_modules の下の package": {"tray/node_modules/p/skills/a.md": "x", "tray/node_modules/p/p.go": "package p\n\n//go:embed skills\nvar P embed.FS\n"},
		"名前を変えた写し":                 {"internal/x/prompts/worker.md": skill, "internal/x/x.go": "package x\n\n//go:embed prompts\nvar P embed.FS\n"},
		"手を入れた写し":                  {"internal/x/roles/w.txt": "依頼書を読んで課題を受け持つ担当が最初に読む手順の束（改）\n", "internal/x/x.go": "package x\n\n//go:embed roles\nvar P embed.FS\n"},
		"tar.gz に包む":               {"internal/x/roles.tar.gz": tarGz(t, map[string]string{"w/SKILL.md": skill}), "internal/x/x.go": "package x\n\n//go:embed roles.tar.gz\nvar P []byte\n"},
		"名前を変えて zip に包む":           {"internal/x/roles.zip": zipped(t, map[string]string{"w/roles.md": skill}), "internal/x/x.go": "package x\n\n//go:embed roles.zip\nvar P []byte\n"},
		"Go の定数に入れる":               {"internal/x/gen.go": "package x\n\nconst Worker = `依頼書を読んで課題を受け持つ担当が最初に読む手順の束`\n"},
	} {
		root := t.TempDir()
		for rel, body := range plain {
			putFile(t, root, rel, body)
		}
		for rel, body := range c {
			putFile(t, root, rel, body)
		}
		got, err := skillEmbedProblems(root)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(got) == 0 {
			t.Errorf("%s: skill を埋め込む写しを通した", name)
		}
	}
	// 当たらない場合: skill の無い埋め込みとテストの中の埋め込みだけなら通る
	root := t.TempDir()
	for rel, body := range plain {
		putFile(t, root, rel, body)
	}
	if got, err := skillEmbedProblems(root); err != nil || len(got) > 0 {
		t.Errorf("skill の無い埋め込みを断った: %v %v", got, err)
	}
	// 読めない置き場を空と取り違えない（root で走らせて権限が効かないときは確かめられないので飛ばす）
	putFile(t, root, "internal/y/y.go", "package y\n")
	locked := filepath.Join(root, "internal", "y")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o755)
	if _, err := os.ReadDir(locked); err != nil {
		if _, err := skillEmbedProblems(root); err == nil {
			t.Error("読めない置き場を誤りにしなかった")
		}
	}
}

func putFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tarGz(t *testing.T, files map[string]string) string {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for n, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func zipped(t *testing.T, files map[string]string) string {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, body := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

var embedLine = regexp.MustCompile(`^//go:embed\s+(.+)$`)
var embedArg = regexp.MustCompile("\"[^\"]*\"|`[^`]*`|\\S+")
var skillDescription = regexp.MustCompile(`(?m)^description:\s*(.+)$`)

// allEmbeds は root の下のテストでない Go のファイルの //go:embed が埋め込むファイルを、root からのパスで返す。
func allEmbeds(root string) ([]string, error) {
	sources, err := goSources(root)
	if err != nil {
		return nil, err
	}
	var files []string
	for p, src := range sources {
		got, err := embedsOf(root, p, src)
		if err != nil {
			return nil, err
		}
		files = append(files, got...)
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

// skillEmbedProblems は root の下で skill をバイナリに入れている所を返す。
func skillEmbedProblems(root string) ([]string, error) {
	files, err := allEmbeds(root)
	if err != nil {
		return nil, err
	}
	sources, err := goSources(root)
	if err != nil {
		return nil, err
	}
	skills, err := skillTexts(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return nil, err
		}
		if why := skillIn(f, b, skills); why != "" {
			out = append(out, "埋め込む "+f+": "+why)
		}
	}
	for p, src := range sources {
		if why := skillText(src, skills); why != "" {
			out = append(out, "Go のファイル "+p+": "+why)
		}
	}
	slices.Sort(out)
	return out, nil
}

// skillIn は埋め込むファイル 1 つが skill を持つ理由（無ければ空）。tar・tar.gz・zip は中のファイルも見る。
func skillIn(name string, b []byte, skills skillSet) string {
	if slices.Contains(strings.Split(filepath.ToSlash(name), "/"), "skills") || filepath.Base(name) == "SKILL.md" {
		return "skill の置き場のファイル"
	}
	if why := skillText(string(b), skills); why != "" {
		return why
	}
	inner, err := archiveFiles(name, b)
	if err != nil {
		return "包みを開けない（中を見られない）: " + err.Error()
	}
	for n, body := range inner {
		if why := skillIn(n, body, skills); why != "" {
			return "包みの中の " + n + ": " + why
		}
	}
	return ""
}

// skillSet は skill のファイルの中身と、SKILL.md の description の頭の文。
type skillSet struct {
	bodies map[string]bool
	descs  []string
}

func skillText(s string, skills skillSet) string {
	if s != "" && skills.bodies[s] {
		return "skill のファイルと同じ中身"
	}
	for _, d := range skills.descs {
		if strings.Contains(s, d) {
			return "skill の description の文 " + d + " を持つ"
		}
	}
	return ""
}

// skillTexts は root の package/skills と .claude/skills の下のファイルの中身と、SKILL.md の description の頭 24 字を集める。
func skillTexts(root string) (skillSet, error) {
	set := skillSet{bodies: map[string]bool{}}
	for _, d := range []string{"package/skills", ".claude/skills"} {
		dir := filepath.Join(root, d)
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			set.bodies[string(b)] = true
			if e.Name() == "SKILL.md" {
				if m := skillDescription.FindStringSubmatch(string(b)); m != nil {
					r := []rune(strings.Trim(strings.TrimSpace(m[1]), `"'`))
					set.descs = append(set.descs, string(r[:min(len(r), 24)]))
				}
			}
			return nil
		})
		if err != nil {
			return set, err
		}
	}
	return set, nil
}

// archiveFiles は tar・tar.gz（tgz）・zip の中のファイル。それ以外の名前は空。
func archiveFiles(name string, b []byte) (map[string][]byte, error) {
	out := map[string][]byte{}
	n := strings.ToLower(name)
	switch {
	case strings.HasSuffix(n, ".zip"):
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			body, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
			out[f.Name] = body
		}
	case strings.HasSuffix(n, ".tar"), strings.HasSuffix(n, ".tar.gz"), strings.HasSuffix(n, ".tgz"):
		var r io.Reader = bytes.NewReader(b)
		if !strings.HasSuffix(n, ".tar") {
			gz, err := gzip.NewReader(r)
			if err != nil {
				return nil, err
			}
			r = gz
		}
		tr := tar.NewReader(r)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			body, err := io.ReadAll(tr)
			if err != nil {
				return nil, err
			}
			out[h.Name] = body
		}
	}
	return out, nil
}

// goSources は root の下のテストでない Go のファイル（root からのパスと中身）。import のパスにならない . で始まるフォルダだけを
// 飛ばす（_ で始まる置き場・testdata・node_modules の下の package も import できるので読む）。読めないフォルダとファイルは誤りにする。
func goSources(root string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	return out, err
}

// embedsOf は Go のファイル 1 つの //go:embed が埋め込むファイルを、root からのパスで返す。
func embedsOf(root, rel, src string) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(src))
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		m := embedLine.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil {
			continue
		}
		for _, a := range embedArg.FindAllString(m[1], -1) {
			a = strings.TrimPrefix(strings.Trim(a, "\"`"), "all:")
			got, err := embedMatches(root, filepath.Join(root, filepath.Dir(rel), a))
			if err != nil {
				return nil, fmt.Errorf("%s の //go:embed %s: %w", rel, a, err)
			}
			out = append(out, got...)
		}
	}
	return out, sc.Err()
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
