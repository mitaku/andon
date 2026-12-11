package andon

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const tagOnly = "github.event_name == 'push' && github.ref_type == 'tag'"

func writes(perm any) []string {
	switch p := perm.(type) {
	case string:
		if p == "write-all" {
			return []string{"write-all"}
		}
	case map[string]any:
		var w []string
		for _, k := range []string{"packages", "contents"} {
			if p[k] == "write" {
				w = append(w, k+": write")
			}
		}
		return w
	}
	return nil
}

// .github/workflows/ の全部の workflow で、PR と main の push で動く job（tag の条件でない job）の token に
// packages・contents の書き込みを持たせない（step の if は token の権限を狭めない）。job に permissions が無ければ
// workflow の top のものを継ぐので、それも見る。GHCR に書くのは tests.yml の release（tag でだけ動く）の1つだけ。
func TestWorkflowWritePermissionsOnlyOnTagJob(t *testing.T) {
	files, _ := filepath.Glob(".github/workflows/*.y*ml")
	if len(files) == 0 {
		t.Fatal(".github/workflows/ に workflow が無い")
	}
	pushers := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Permissions any `yaml:"permissions"`
			Jobs        map[string]struct {
				If          string `yaml:"if"`
				Permissions any    `yaml:"permissions"`
				Steps       []struct {
					Run string `yaml:"run"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if wf.Permissions == nil {
			t.Errorf("%s: workflow の top に permissions が無い（既定の token の権限に頼らない）", f)
		}
		for name, j := range wf.Jobs {
			perm := j.Permissions
			if perm == nil {
				perm = wf.Permissions
			}
			w := writes(perm)
			pushes := false
			for _, s := range j.Steps {
				if strings.Contains(s.Run, "docker push") || strings.Contains(s.Run, "docker login ghcr.io") {
					pushes = true
				}
			}
			tag := strings.TrimSpace(j.If) == tagOnly
			if (len(w) > 0 || pushes) && !tag {
				t.Errorf("%s の job %s は tag の push 以外でも動くのに %v（GHCR への push: %v）を持つ（if: %q）", f, name, w, pushes, j.If)
			}
			if pushes {
				pushers++
			}
		}
	}
	if pushers != 1 {
		t.Errorf("GHCR へ push する job が %d 個（tests.yml の release の1つだけのはず）", pushers)
	}
}

func TestWorkflowShellTestsRunOnceWithPrebuiltBinaries(t *testing.T) {
	files, _ := filepath.Glob(".github/workflows/*.y*ml")
	runners := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Jobs map[string]struct {
				Steps []struct {
					Run string `yaml:"run"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for name, j := range wf.Jobs {
			built := false
			for _, s := range j.Steps {
				if strings.Contains(s.Run, "ANDON_BIN=") && strings.Contains(s.Run, "KANBAN_BIN=") && strings.Contains(s.Run, "GITHUB_ENV") {
					built = true
				}
				if !strings.Contains(s.Run, "tests/lib/run-tests.sh") && !strings.Contains(s.Run, "tests/andon") && !strings.Contains(s.Run, "tests/kanban.sh") {
					continue
				}
				runners++
				if filepath.Base(f) != "tests.yml" {
					t.Errorf("%s の job %s が tests/*.sh を回す（tests.yml と二重になる）", f, name)
				}
				if !built {
					t.Errorf("%s の job %s が andon・kanban を焼いて ANDON_BIN・KANBAN_BIN に渡す前に tests/*.sh を回す", f, name)
				}
			}
		}
	}
	// tests.yml の tests と release の2つ（この検査が何も見ていなくても通るのを防ぐ）
	if runners != 2 {
		t.Errorf("tests/*.sh を回す step が %d 個（tests.yml の tests と release の2つのはず）", runners)
	}
}

// モデルの検査（model/check。外から取る npm の検査器 tla-ts を走らせる）は .github/workflows/model.yml の job model だけで打つ
// （ADR-0025 決めたこと 7）。その job は main の push では毎回、PR では検査の入力が変わったときだけ動き（ADR-0079 決めたこと 4。
// 条件は modelTriggerProblems）、秘密も token も参照せず、権限は contents: read だけ。
// ほかの job（tests・release・go）と tests/*.sh は、検査器を入れない・打たない（秘密と書き込みの権限がある所で外のコードを走らせない）。
func TestWorkflowModelCheckOnlyInModelJob(t *testing.T) {
	readOnly := func(perm any) bool {
		m, ok := perm.(map[string]any)
		return ok && len(m) == 1 && m["contents"] == "read"
	}
	checker := func(run string) bool {
		for _, w := range []string{"model/check", "tla-ts", "npm ", "npx "} {
			if strings.Contains(run, w) {
				return true
			}
		}
		return false
	}
	reads, roots := modelInputFiles(t), repoRoots(t)
	files, _ := filepath.Glob(".github/workflows/*.y*ml")
	found := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			On          map[string]any      `yaml:"on"`
			Permissions any                 `yaml:"permissions"`
			Jobs        map[string]modelJob `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for name, j := range wf.Jobs {
			runs := false
			for _, s := range j.Steps {
				runs = runs || checker(s.Run)
			}
			if !runs {
				continue
			}
			if filepath.Base(f) != "model.yml" || name != "model" {
				t.Errorf("%s の job %s がモデルの検査器を入れる・打つ（model.yml の job model だけのはず）", f, name)
				continue
			}
			found++
			if strings.Contains(string(b), "secrets.") || strings.Contains(string(b), "github.token") {
				t.Errorf("%s が秘密か token を参照する", f)
			}
			if !readOnly(wf.Permissions) || !readOnly(j.Permissions) {
				t.Errorf("%s の job %s の権限が contents: read だけでない（top %v・job %v）", f, name, wf.Permissions, j.Permissions)
			}
			for _, p := range modelTriggerProblems(wf.On, f, reads, roots) {
				t.Errorf("%s: %s", f, p)
			}
			outside, _ := modelOutsideReads(reads, roots)
			for _, p := range modelSymlinkProblems(".", outside) {
				t.Errorf("%s: %s", f, p)
			}
			for _, p := range modelJobProblems(j) {
				t.Errorf("%s の job %s: %s", f, name, p)
			}
		}
	}
	// model.yml の job model の1つ（この検査が何も見ていなくても通るのを防ぐ）
	if found != 1 {
		t.Errorf("モデルの検査器を打つ job が %d 個（model.yml の job model の1つだけのはず）", found)
	}
	scripts, _ := filepath.Glob("tests/*.sh")
	libs, _ := filepath.Glob("tests/lib/*.sh")
	if len(scripts) == 0 {
		t.Fatal("tests/*.sh が無い")
	}
	for _, f := range append(append(scripts, libs...), "tests/run") {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "model/check") || strings.Contains(string(b), "tla-ts") {
			t.Errorf("%s がモデルの検査器を打つ（tests と release の job で回ってしまう）", f)
		}
	}
}

type modelStep struct {
	If   any            `yaml:"if"`
	Run  string         `yaml:"run"`
	Uses string         `yaml:"uses"`
	With map[string]any `yaml:"with"`
}

type modelJob struct {
	If          any         `yaml:"if"`
	Needs       any         `yaml:"needs"`
	Permissions any         `yaml:"permissions"`
	Steps       []modelStep `yaml:"steps"`
}

// modelJobProblems は、job model が PR か main の push で回らなくなりうる形（job か step の if・先の job が飛ばされうる needs）と、
// 資格情報を残す checkout を並べる。
func modelJobProblems(j modelJob) []string {
	var probs []string
	if j.Needs != nil {
		probs = append(probs, fmt.Sprintf("needs を持つ（%v。先の job が飛ばされると、PR か main の push で回らなくなる）", j.Needs))
	}
	if j.If != nil {
		probs = append(probs, fmt.Sprintf("if を持つ（%v。PR か main の push で回らなくなりうる）", j.If))
	}
	for _, s := range j.Steps {
		if s.If != nil {
			probs = append(probs, fmt.Sprintf("step が if を持つ（%v。PR か main の push で回らなくなりうる）", s.If))
		}
		if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
			probs = append(probs, "checkout が persist-credentials: false でない")
		}
	}
	return probs
}

// modelPRPaths は、model.yml の pull_request が持つパスの条件（ADR-0079 決めたこと 4）。model/check の結果を決める入力の全部で、
// model/ の下と、model/check が model/ の外から読む repo のパスと、この workflow 自身である。
// model/check が model/ の外から読むパスを足したら、ここと model.yml の両方に足す（足さないと modelTriggerProblems が落とす）。
var modelPRPaths = []string{"model/**", "process/states/issue.yaml", ".github/workflows/model.yml"}

// modelInputFiles は、model/ の下の台本（model/check・*.mjs・package.json など、モデルと控えと説明でないファイル）を読む。
// 下のフォルダも読む。symlink は読まない（modelSymlinkProblems が落とす）。読まないのはモデル（*.tla）・設定（*.cfg）・控えと対応表（*.txt）・説明（*.md）・package-lock.json。
func modelInputFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	mjs := 0
	err := filepath.WalkDir("model", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return err // symlink は modelSymlinkProblems が見る
		}
		switch filepath.Ext(p) {
		case ".tla", ".cfg", ".txt", ".md":
			return nil
		case ".mjs":
			mjs++
		}
		if filepath.Base(p) == "package-lock.json" {
			return nil
		}
		files[filepath.ToSlash(p)] = mustRead(t, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files["model/check"] == "" || mjs == 0 {
		t.Fatalf("model/check か model/*.mjs が無い（読んだもの %v）", slices.Sorted(maps.Keys(files)))
	}
	return files
}

// repoRoots は、repo の根にある名前（.git を除く。フォルダは末尾に / を付ける）。model/ の台本が打った場所（CI では repo の根）からの相対パスで読むのを拾う。
func repoRoots(t *testing.T) []string {
	t.Helper()
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var roots []string
	for _, e := range ents {
		switch {
		case e.Name() == ".git":
		case e.IsDir():
			roots = append(roots, e.Name()+"/")
		default:
			roots = append(roots, e.Name())
		}
	}
	if !slices.Contains(roots, "process/") || !slices.Contains(roots, "model/") || !slices.Contains(roots, "mise.toml") {
		t.Fatalf("repo の根に process と model が無い（%v）", roots)
	}
	return roots
}

// parentRef は親のフォルダを指す「..」（直後が / か区切り）。JS の「...」（spread）は前後が「.」なので当たらない。
var parentRef = regexp.MustCompile(`(^|[^.])\.\.(/[^\s"'$` + "`" + `{}()<>;|&]*|[\s"'` + "`" + `);|&]|$)`)

// opaqueRef は、何を読むか字面で決められない書き方: git を打つ・$0 でない変数の dirname・${x%…} で上を引く・
// repo の根を引く・npm の file: と link: の依存。
var opaqueRef = regexp.MustCompile(`(^|[^A-Za-z0-9_-])git([^A-Za-z0-9_-]|$)|dirname\s+"?\$\{?[A-Za-z_]|\$\{[A-Za-z_][A-Za-z0-9_]*%%?/|show-toplevel|"(file|link):`)

// modelOutsideReads は、files（model/ の下の台本）が model/ の外で読む repo のパスを返す。拾うのは、「..」の先と、
// 打った場所からの相対パス（roots の名前で始まるパス。前が / や $ でないもの）。注釈の行（# か // で始まる）は読まない。
// 「..」の先がパスで書かれていない（「$here/..」だけ・変数を継ぐ・上の上）か、opaqueRef に当たるものは、
// 何を読むか決められないので unknown に返す。
func modelOutsideReads(files map[string]string, roots []string) (paths, unknown []string) {
	var dirs, plain []string
	for _, r := range roots {
		if d, ok := strings.CutSuffix(r, "/"); ok {
			dirs = append(dirs, regexp.QuoteMeta(d))
		} else {
			plain = append(plain, regexp.QuoteMeta(r))
		}
	}
	rootRef := regexp.MustCompile(`(^|[^A-Za-z0-9_./$-])((?:` + strings.Join(dirs, "|") + `)/[A-Za-z0-9_./*-]*)`)
	// 根のファイルをそのまま名指す形（cat mise.toml）。文の中の名前（「repo の mise.toml）」）は前後が区切りでないので当たらない
	rootFile := regexp.MustCompile(`(^|[\s"'=(<])((?:` + strings.Join(plain, "|") + `))([\s"');|&>]|$)`)
	for _, f := range slices.Sorted(maps.Keys(files)) {
		for i, line := range strings.Split(files[f], "\n") {
			at := fmt.Sprintf("%s:%d: %s", f, i+1, strings.TrimSpace(line))
			if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") {
				continue
			}
			if opaqueRef.MatchString(line) {
				unknown = append(unknown, at)
			}
			for _, m := range rootRef.FindAllStringSubmatch(line, -1) {
				paths = append(paths, m[2])
			}
			for _, m := range rootFile.FindAllStringSubmatch(line, -1) {
				paths = append(paths, m[2])
			}
			for _, m := range parentRef.FindAllStringSubmatchIndex(line, -1) {
				rest := line[m[4]:m[5]]
				p := strings.TrimPrefix(rest, "/")
				next := ""
				if m[5] < len(line) {
					next = line[m[5] : m[5]+1]
				}
				if !strings.HasPrefix(rest, "/") || p == "" || strings.HasPrefix(p, "..") || next == "$" || next == "{" || next == "`" {
					unknown = append(unknown, at)
					continue
				}
				paths = append(paths, p)
			}
		}
	}
	return paths, unknown
}

// modelSymlinkProblems は、root の下の model/ の symlink のうち model/ の外を指すもの（辿れないものも）と、
// model/check が model/ の外で読むパス（reads）の途中か終わりにある symlink を並べる。symlink の先だけを変えた PR は
// パスの条件に当たらず、model が回らない。
func modelSymlinkProblems(root string, reads []string) []string {
	var probs []string
	link := func(rel string) bool {
		fi, err := os.Lstat(filepath.Join(root, rel))
		return err == nil && fi.Mode()&os.ModeSymlink != 0
	}
	if link("model") {
		return []string{"model/ が symlink である（先を変えた PR で model が回らない）"}
	}
	base, err := filepath.EvalSymlinks(filepath.Join(root, "model"))
	if err != nil {
		return []string{fmt.Sprintf("model/ を辿れない（%v）", err)}
	}
	err = filepath.WalkDir(filepath.Join(root, "model"), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink == 0 {
			return nil
		}
		name, _ := filepath.Rel(root, p)
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			probs = append(probs, fmt.Sprintf("%s は辿れない symlink である（%v）", filepath.ToSlash(name), err))
			return nil
		}
		if rel, err := filepath.Rel(base, real); err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			probs = append(probs, fmt.Sprintf("%s は model/ の外 %s を指す symlink である（先だけを変えた PR で model が回らない）", filepath.ToSlash(name), real))
		}
		return nil
	})
	if err != nil {
		probs = append(probs, fmt.Sprintf("model/ を辿れない（%v）", err))
	}
	for _, r := range slices.Compact(slices.Sorted(slices.Values(reads))) {
		parts := strings.Split(strings.TrimSuffix(r, "/"), "/")
		for i := range parts {
			if pre := strings.Join(parts[:i+1], "/"); link(pre) {
				probs = append(probs, fmt.Sprintf("model/check が読む %s の途中か終わりの %s が symlink である（先だけを変えた PR で model が回らない）", r, pre))
				break
			}
		}
	}
	return probs
}

// pathCovered は、GitHub の paths の条件の1つ（「dir/**」か、そのままのパス）が p に当たるか。
func pathCovered(p string, patterns []string) bool {
	for _, pat := range patterns {
		if dir, ok := strings.CutSuffix(pat, "/**"); ok && strings.HasPrefix(p, dir+"/") || pat == p {
			return true
		}
	}
	return false
}

// modelTriggerProblems は、model.yml の on が ADR-0079 決めたこと 4 の形でないことを並べる。pull_request は paths だけを持ち、
// その値が modelPRPaths と同じ集合。push は branches: [main] だけ（パスの条件を持たない）。ほかの起動（schedule など）は持たない。
// files（model/check と台本）が model/ の外で読むパスは、全部が pull_request の paths に当たる。
func modelTriggerProblems(on map[string]any, workflow string, files map[string]string, roots []string) []string {
	var probs []string
	for k := range on {
		if k != "pull_request" && k != "push" {
			probs = append(probs, fmt.Sprintf("on に pull_request と push のほかの起動 %s がある", k))
		}
	}
	pr, ok := on["pull_request"].(map[string]any)
	var got []string
	if !ok {
		probs = append(probs, fmt.Sprintf("pull_request がパスの条件を持たない（%v）", on["pull_request"]))
	} else {
		for k := range pr {
			if k != "paths" {
				probs = append(probs, fmt.Sprintf("pull_request が paths のほかの条件 %s を持つ", k))
			}
		}
		list, _ := pr["paths"].([]any)
		for _, v := range list {
			s, _ := v.(string)
			got = append(got, s)
		}
		want := slices.Sorted(slices.Values(modelPRPaths))
		sorted := slices.Sorted(slices.Values(got))
		if !slices.Equal(sorted, want) {
			probs = append(probs, fmt.Sprintf("pull_request の paths が %v（%v だけのはず）", list, modelPRPaths))
		}
	}
	push, ok := on["push"].(map[string]any)
	branches, _ := push["branches"].([]any)
	if !ok || len(push) != 1 || len(branches) != 1 || branches[0] != "main" {
		probs = append(probs, fmt.Sprintf("push が main の branches だけでない（パスの条件を持たずに main で毎回回るはず。push: %v）", on["push"]))
	}
	if !pathCovered(filepath.ToSlash(workflow), got) {
		probs = append(probs, fmt.Sprintf("pull_request の paths が workflow 自身 %s を名指さない", workflow))
	}
	paths, unknown := modelOutsideReads(files, roots)
	for _, u := range unknown {
		probs = append(probs, fmt.Sprintf("model/ の外で何を読むか決められない（%s。パスをそのまま書く）", u))
	}
	if len(paths) == 0 && len(unknown) == 0 {
		probs = append(probs, "model/check が model/ の外で読むパスが1つも見つからない（process/states/issue.yaml を読むはず。探し方を直す）")
	}
	for _, p := range paths {
		if !pathCovered(p, got) {
			probs = append(probs, fmt.Sprintf("model/check が model/ の外で読む %s が pull_request の paths に無い（足さないと、それだけを変えた PR で model が回らない）", p))
		}
	}
	return probs
}

// modelTriggerProblems が誤りを落とすこと（検査が何も見ていなくても通るのを防ぐ）。
func TestWorkflowModelTriggerCatches(t *testing.T) {
	const wf = ".github/workflows/model.yml"
	paths := func(ps ...string) map[string]any {
		l := []any{}
		for _, p := range ps {
			l = append(l, p)
		}
		return map[string]any{"paths": l}
	}
	main := map[string]any{"branches": []any{"main"}}
	reads := map[string]string{
		"model/check": "# 注釈は読まない: cat internal/x.go \"$here/../docs/y.md\" git show\n" +
			`node "$here/conform.mjs" "$here/../process/states/issue.yaml" || fail "process/states/issue.yaml と食い違う（model/README.md）"` + "\n" +
			`here=$(cd "$(dirname "$0")" && pwd); cmd=x`,
		"model/a.mjs":        "// internal/issue/transition.go と同じ読み方\nconst [a, ...b] = [...c];",
		"model/package.json": `{"devDependencies": {"tla-ts": "1.0.0"}}`,
	}
	roots := []string{".github/", "cmd/", "docs/", "internal/", "model/", "process/", "vendor/", "mise.toml"}
	one := func(f, body string) map[string]string {
		return map[string]string{"model/check": `x "$here/../process/states/issue.yaml"`, f: body}
	}
	good := func() map[string]any {
		return map[string]any{"pull_request": paths(modelPRPaths...), "push": main}
	}
	if p := modelTriggerProblems(good(), wf, reads, roots); len(p) != 0 {
		t.Fatalf("正しい形を落とす: %v", p)
	}
	cases := map[string]struct {
		on    func() map[string]any
		reads map[string]string
		want  string
	}{
		"PR に条件が無い":      {func() map[string]any { o := good(); o["pull_request"] = nil; return o }, reads, "パスの条件を持たない"},
		"issue.yaml を外す": {func() map[string]any { o := good(); o["pull_request"] = paths("model/**", wf); return o }, reads, "process/states/issue.yaml が pull_request の paths に無い"},
		"workflow を外す": {func() map[string]any {
			o := good()
			o["pull_request"] = paths("model/**", "process/states/issue.yaml")
			return o
		}, reads, "workflow 自身"},
		"model を外す": {func() map[string]any {
			o := good()
			o["pull_request"] = paths("process/states/issue.yaml", wf)
			return o
		}, reads, "paths が"},
		"パスを足す": {func() map[string]any {
			o := good()
			o["pull_request"] = paths(append(slices.Clone(modelPRPaths), "docs/**")...)
			return o
		}, reads, "paths が"},
		"同じパスを重ねて1つ欠く": {func() map[string]any { o := good(); o["pull_request"] = paths("model/**", "model/**", wf); return o }, reads, "paths が"},
		"PR に branches を足す": {func() map[string]any {
			o := good()
			o["pull_request"].(map[string]any)["branches"] = []any{"main"}
			return o
		}, reads, "paths のほかの条件 branches"},
		"PR に paths-ignore": {func() map[string]any {
			o := good()
			o["pull_request"].(map[string]any)["paths-ignore"] = []any{"docs/**"}
			return o
		}, reads, "paths のほかの条件 paths-ignore"},
		"push にパスの条件": {func() map[string]any {
			o := good()
			o["push"] = map[string]any{"branches": []any{"main"}, "paths": []any{"model/**"}}
			return o
		}, reads, "push が main の branches だけでない"},
		"push が main でない": {func() map[string]any { o := good(); o["push"] = map[string]any{"branches": []any{"dev"}}; return o }, reads, "push が main の branches だけでない"},
		"push が無い":        {func() map[string]any { o := good(); delete(o, "push"); return o }, reads, "push が main の branches だけでない"},
		"ほかの起動":           {func() map[string]any { o := good(); o["schedule"] = []any{}; return o }, reads, "ほかの起動 schedule"},
		"外で読むパスが増える":      {good, map[string]string{"model/check": `cat "$here/../docs/x.md" "$here/../process/states/issue.yaml"`}, "docs/x.md が pull_request の paths に無い"},
		"台本が外を読む":         {good, map[string]string{"model/check": `x "$here/../process/states/issue.yaml"`, "model/a.mjs": `readFileSync(new URL("../internal/a.go", import.meta.url))`}, "internal/a.go が pull_request の paths に無い"},
		"根へ移って読む":         {good, map[string]string{"model/check": `cd "$here/.." && cat process/states/issue.yaml`}, "決められない"},
		"変数を継ぐ":           {good, map[string]string{"model/check": `cat "$here/../$f"`}, "決められない"},
		"変数を継ぐ（波括弧）":      {good, map[string]string{"model/check": `cat "$here/../${f}"`}, "決められない"},
		"上の上へ":            {good, map[string]string{"model/check": `cat "$here/../../x"`}, "決められない"},
		"根を引く":            {good, map[string]string{"model/check": `root=$(git rev-parse --show-toplevel); cat "$here/../process/states/issue.yaml"`}, "決められない"},
		"外を読まない":          {good, map[string]string{"model/check": `cat "$here/a"`}, "1つも見つからない"},
		"dirname で根を引く":   {good, one("model/check", `root=$(dirname "$here"); cat "$root/docs/x.md"`), "決められない"},
		"上を削って根を引く":       {good, one("model/check", `cat "${here%/*}/docs/x.md"`), "決められない"},
		"上を削って根を引く（%%）":   {good, one("model/check", `cat "${here%%/model}/docs/x.md"`), "決められない"},
		"下の台本が外を読む":       {good, one("model/lib/x.sh", `cat "$here/../docs/x.md"`), "docs/x.md が pull_request の paths に無い"},
		"打った所から読む":        {good, one("model/check", `cat docs/x.md`), "docs/x.md が pull_request の paths に無い"},
		"打った所から根のファイルを読む": {good, one("model/check", `v=$(cat mise.toml)`), "mise.toml が pull_request の paths に無い"},
		"git で読む":         {good, one("model/check", `git show HEAD:x.md`), "決められない"},
		"git -C で読む":      {good, one("model/x.mjs", `execSync("git -C .. ls-files")`), "決められない"},
		"npm の file: 依存":  {good, one("model/package.json", `{"dependencies": {"x": "file:vendor/x"}}`), "決められない"},
		"npm の link: 依存":  {good, one("model/package.json", `{"dependencies": {"x": "link:vendor/x"}}`), "決められない"},
	}
	for name, c := range cases {
		probs := modelTriggerProblems(c.on(), wf, c.reads, roots)
		if !slices.ContainsFunc(probs, func(p string) bool { return strings.Contains(p, c.want) }) {
			t.Errorf("%s: 「%s」で落ちない（%v）", name, c.want, probs)
		}
	}
	checkout := modelStep{Uses: "actions/checkout@x", With: map[string]any{"persist-credentials": false}}
	if p := modelJobProblems(modelJob{Steps: []modelStep{checkout, {Run: "model/check"}}}); len(p) != 0 {
		t.Fatalf("正しい job を落とす: %v", p)
	}
	jobs := map[string]struct {
		j    modelJob
		want string
	}{
		"needs":            {modelJob{Needs: "pre", Steps: []modelStep{checkout}}, "needs を持つ"},
		"needs の並び":        {modelJob{Needs: []any{"pre"}, Steps: []modelStep{checkout}}, "needs を持つ"},
		"job の if":         {modelJob{If: false, Steps: []modelStep{checkout}}, "if を持つ"},
		"step の if":        {modelJob{Steps: []modelStep{checkout, {If: "github.event_name == 'push'", Run: "model/check"}}}, "step が if を持つ"},
		"資格情報を残す checkout": {modelJob{Steps: []modelStep{{Uses: "actions/checkout@x"}}}, "persist-credentials"},
	}
	for name, c := range jobs {
		probs := modelJobProblems(c.j)
		if !slices.ContainsFunc(probs, func(p string) bool { return strings.Contains(p, c.want) }) {
			t.Errorf("%s: 「%s」で落ちない（%v）", name, c.want, probs)
		}
	}
}

// modelSymlinkProblems が、model/ の外を指す symlink と、外で読むパスの symlink を落とすこと。
func TestWorkflowModelSymlinkCatches(t *testing.T) {
	mk := func(t *testing.T) string {
		root := t.TempDir()
		for _, d := range []string{"model/lib", "docs", "process/states"} {
			if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, f := range []string{"model/check", "model/lib/a.sh", "docs/h.mjs", "process/states/issue.yaml", "process/states/real.yaml"} {
			if err := os.WriteFile(filepath.Join(root, f), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return root
	}
	ln := func(t *testing.T, root, target, name string) {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	reads := []string{"process/states/issue.yaml"}
	good := mk(t)
	ln(t, good, "check", "model/check2")
	ln(t, good, "../check", "model/lib/up")
	if p := modelSymlinkProblems(good, reads); len(p) != 0 {
		t.Fatalf("model/ の中を指す symlink を落とす: %v", p)
	}
	cases := map[string]struct {
		set  func(t *testing.T, root string)
		want string
	}{
		"外のファイルを指す": {func(t *testing.T, r string) { ln(t, r, "../docs/h.mjs", "model/h.mjs") }, "model/h.mjs は model/ の外"},
		"外のフォルダを指す": {func(t *testing.T, r string) { ln(t, r, "../../docs", "model/lib/docs") }, "model/lib/docs は model/ の外"},
		"中を経て外を指す": {func(t *testing.T, r string) {
			ln(t, r, "../docs/h.mjs", "model/out")
			ln(t, r, "out", "model/h.mjs")
		}, "model/h.mjs は model/ の外"},
		"絶対パスで外を指す": {func(t *testing.T, r string) { ln(t, r, filepath.Join(r, "docs/h.mjs"), "model/h.mjs") }, "model/h.mjs は model/ の外"},
		"辿れない":      {func(t *testing.T, r string) { ln(t, r, "nowhere", "model/h.mjs") }, "辿れない symlink"},
		"model が symlink": {func(t *testing.T, r string) {
			if err := os.Rename(filepath.Join(r, "model"), filepath.Join(r, "m2")); err != nil {
				t.Fatal(err)
			}
			ln(t, r, "m2", "model")
		}, "model/ が symlink"},
		"外で読むファイルが symlink": {func(t *testing.T, r string) {
			if err := os.Remove(filepath.Join(r, "process/states/issue.yaml")); err != nil {
				t.Fatal(err)
			}
			ln(t, r, "real.yaml", "process/states/issue.yaml")
		}, "process/states/issue.yaml が symlink"},
		"外で読むパスの途中が symlink": {func(t *testing.T, r string) {
			if err := os.Rename(filepath.Join(r, "process/states"), filepath.Join(r, "process/s2")); err != nil {
				t.Fatal(err)
			}
			ln(t, r, "s2", "process/states")
		}, "process/states が symlink"},
	}
	for name, c := range cases {
		root := mk(t)
		c.set(t, root)
		probs := modelSymlinkProblems(root, reads)
		if !slices.ContainsFunc(probs, func(p string) bool { return strings.Contains(p, c.want) }) {
			t.Errorf("%s: 「%s」で落ちない（%v）", name, c.want, probs)
		}
	}
}

func TestWorkflowAptMirrorOnlyInTestsJob(t *testing.T) {
	b, err := os.ReadFile(".github/workflows/tests.yml")
	if err != nil {
		t.Fatal(err)
	}
	type step struct {
		Run string            `yaml:"run"`
		Env map[string]string `yaml:"env"`
	}
	var wf struct {
		Env  map[string]string `yaml:"env"`
		Jobs map[string]struct {
			Env   map[string]string `yaml:"env"`
			Steps []step            `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	if _, ok := wf.Env["ANDON_APT_MIRROR"]; ok {
		t.Error("tests.yml の workflow の env に ANDON_APT_MIRROR がある（release の job にも効く）")
	}
	set := map[string]int{}
	for name, j := range wf.Jobs {
		if _, ok := j.Env["ANDON_APT_MIRROR"]; ok {
			t.Errorf("tests.yml の job %s の env に ANDON_APT_MIRROR がある（step の env に置く）", name)
		}
		for _, s := range j.Steps {
			if strings.Contains(s.Run, "ANDON_APT_MIRROR") {
				t.Errorf("tests.yml の job %s の run が ANDON_APT_MIRROR に触る", name)
			}
			if v, ok := s.Env["ANDON_APT_MIRROR"]; ok {
				set[name]++
				if !strings.Contains(s.Run, "tests/lib/run-tests.sh") {
					t.Errorf("tests.yml の job %s の、tests/*.sh を回さない step に ANDON_APT_MIRROR がある", name)
				}
				if v != "http://azure.archive.ubuntu.com/ubuntu/" {
					t.Errorf("tests.yml の job %s の ANDON_APT_MIRROR が %q（runner と同じ Azure の mirror のはず）", name, v)
				}
			}
		}
	}
	if _, ok := wf.Jobs["release"]; !ok {
		t.Fatal("tests.yml に job release が無い")
	}
	if set["release"] != 0 {
		t.Error("tests.yml の job release が ANDON_APT_MIRROR を置く（release の取得元は既定のまま）")
	}
	if set["tests"] != 1 {
		t.Errorf("tests.yml の job tests で ANDON_APT_MIRROR を置く step が %d 個（tests/*.sh を回す1つのはず）", set["tests"])
	}
}

// golangci-lint（ADR-0034 決めたこと 2・4・5（言及））は .github/workflows/go.yml の job go の1か所で回す。バージョンは mise.toml の golangci-lint の
// 1か所にだけ書き、action の version には mise.toml を読む step の出力を渡す。workflow にバージョンを書くと mise.toml とずれるので書かない。
func TestWorkflowGolangciLintVersionFromMise(t *testing.T) {
	mise, err := os.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	vers := regexp.MustCompile(`(?m)^golangci-lint = "([0-9]+\.[0-9]+\.[0-9]+)"$`).FindAllSubmatch(mise, -1)
	if len(vers) != 1 {
		t.Fatalf("mise.toml に golangci-lint のバージョンが %d 行（1行のはず）", len(vers))
	}
	ver := string(vers[0][1])
	output := regexp.MustCompile(`^\$\{\{ steps\.([A-Za-z0-9_-]+)\.outputs\.version \}\}$`)
	type step struct {
		ID   string         `yaml:"id"`
		Run  string         `yaml:"run"`
		Uses string         `yaml:"uses"`
		With map[string]any `yaml:"with"`
	}
	files, _ := filepath.Glob(".github/workflows/*.y*ml")
	found := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), ver) {
			t.Errorf("%s に golangci-lint のバージョン %s が書いてある（mise.toml から読む）", f, ver)
		}
		var wf struct {
			Jobs map[string]struct {
				Steps []step `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for name, j := range wf.Jobs {
			for i, s := range j.Steps {
				if !strings.HasPrefix(s.Uses, "golangci/golangci-lint-action@") {
					continue
				}
				found++
				if filepath.Base(f) != "go.yml" || name != "go" {
					t.Errorf("%s の job %s が golangci-lint を回す（go.yml の job go の1か所のはず）", f, name)
				}
				for _, k := range []string{"version-file", "install-mode"} {
					if _, ok := s.With[k]; ok {
						t.Errorf("%s の job %s の golangci-lint に %s がある（バージョンは mise.toml のバージョンで、既定の binary で入れる）", f, name, k)
					}
				}
				v, _ := s.With["version"].(string)
				m := output.FindStringSubmatch(v)
				if m == nil {
					t.Errorf("%s の job %s の golangci-lint の version が %q（mise.toml を読む step の出力 ${{ steps.<id>.outputs.version }} のはず）", f, name, v)
					continue
				}
				reads := false
				for _, p := range j.Steps[:i] {
					if p.ID == m[1] && strings.Contains(p.Run, "mise.toml") && strings.Contains(p.Run, "golangci-lint") {
						reads = true
					}
				}
				if !reads {
					t.Errorf("%s の job %s で、golangci-lint より前の step %s が mise.toml の golangci-lint を読まない", f, name, m[1])
				}
			}
		}
	}
	// go.yml の job go の1つ（この検査が何も見ていなくても通るのを防ぐ）
	if found != 1 {
		t.Errorf("golangci-lint を回す step が %d 個（go.yml の job go の1つのはず）", found)
	}
}

// tray の検査（tray/。外から取る npm の依存を Bun で入れて走らせる。ADR-0064 決めたこと 28・受け入れ条件 18）は
// .github/workflows/tray.yml の job tray だけで回す。job tray は秘密も token も読めず、権限は contents: read だけで、依存を lock から
// install のスクリプトなしで入れる。ほかの workflow（秘密や書き込みの権限を持つ job がある）と tests/ の下の検査は、Bun も tray の
// コードも走らせない。字面の部分一致では書き方を変えた入力が素通りするので、tray.yml は許す形の一覧で照らす（式・キー・uses・run の行）。
// tray.yml を変えたら、この一覧も同じ PR で直す。
func TestWorkflowTrayOnlyInTrayJob(t *testing.T) {
	wfs := map[string]string{}
	files, _ := filepath.Glob(".github/workflows/*.y*ml")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		wfs[f] = string(b)
	}
	tests, err := readTestFiles("tests")
	if err != nil {
		t.Fatal(err)
	}
	if len(tests) == 0 {
		t.Fatal("tests/ の下にファイルが無い")
	}
	if got := trayProblems(wfs, tests); len(got) > 0 {
		t.Errorf("job tray の守りが破れている:\n%s", strings.Join(got, "\n"))
	}

	// 検査が当たる場合があること: 落とすべき書き方ごとに本物のファイルを書き換え、理由が出ることを見る
	const tray, testsYML = ".github/workflows/tray.yml", ".github/workflows/tests.yml"
	extraJob := "\n  extra:\n    runs-on: ubuntu-24.04\n    steps:\n"
	bad := []struct {
		what, file, old, new, want string
	}{
		{"secrets を添字で読む", tray, "        run: bun run test\n", "        run: bun run test\n        env:\n          K: ${{ secrets['K'] }}\n", "式"},
		{"secrets を丸ごと読む", tray, "        run: bun run typecheck\n", "        run: bun run typecheck\n        env:\n          K: ${{ toJSON(secrets) }}\n", "式"},
		{"token を添字で読む", tray, "        run: bun run build\n", "        run: bun run build\n        env:\n          T: ${{ github['token'] }}\n", "式"},
		{"workflow の権限を広げる", tray, "permissions:\n  contents: read\njobs:", "permissions: write-all\njobs:", "権限"},
		{"job の権限を広げる", tray, "    permissions:\n      contents: read\n", "    permissions:\n      contents: write\n", "権限"},
		{"install のあとにスクリプトを許す", tray, "bun install --frozen-lockfile --ignore-scripts", "bun install --frozen-lockfile --ignore-scripts && bun pm trust --all", "run の行"},
		{"別の step で入れ直す", tray, "      - name: Typecheck\n", "      - run: bun i\n      - name: Typecheck\n", "run の行"},
		{"検査の step を止める", tray, "      - name: Typecheck\n", "      - name: Typecheck\n        if: false\n", "キー"},
		{"落ちても通す", tray, "      - name: Workers tests\n", "      - name: Workers tests\n        continue-on-error: true\n", "キー"},
		{"端から端の検査を外す", tray, `run: ANDON_BIN="$RUNNER_TEMP/andon" bun run e2e`, "run: echo e2e", "run の行"},
		{"セルの側を飛ばす", tray, `run: ANDON_BIN="$RUNNER_TEMP/andon" bun run e2e`, "run: bun run e2e", "run の行"},
		{"andon を焼かない", tray, `go build -trimpath -o "$RUNNER_TEMP/andon" ../cmd/andon`, "go version", "run の行"},
		{"checkout が資格情報を残す", tray, "persist-credentials: false", "persist-credentials: true", "persist-credentials"},
		// setup-go の cache は既定で保存する。キーは go.yml・tests.yml の setup-go と同じなので、外の依存のコードを動かす
		// この job が汚した Go の cache を、release の job が戻して焼く
		{"Go の cache を保存する", tray, "          cache: false\n", "", "cache"},
		{"Go の cache を true にする", tray, "          cache: false\n", "          cache: true\n", "cache"},
		{"job を container で走らせる", tray, "    timeout-minutes: 20\n", "    timeout-minutes: 20\n    container: node:26\n", "キー"},
		{"知らない action を使う", tray, "      - name: Typecheck\n", "      - uses: ./tray/ci\n      - name: Typecheck\n", "uses"},
		{"main の push で回さない", tray, "  push:\n    branches: [main]\n", "", "on"},
		{"ほかの workflow でローカルの action", testsYML, "", extraJob + "      - uses: ./tray/ci\n", "ほかの workflow"},
		{"ほかの workflow で tray に cd", testsYML, "", extraJob + "      - run: npm ci\n        working-directory: tray\n", "ほかの workflow"},
		{"ほかの workflow で docker の bun", testsYML, "", extraJob + "      - uses: docker://oven/bun:1.4.5\n", "ほかの workflow"},
		{"ほかの workflow で bunx", testsYML, "", extraJob + "      - run: bunx vitest run\n", "ほかの workflow"},
		{"tests の新しい検査が tray を走らせる", "tests/tray.sh", "", "#!/bin/bash\n(cd \"$root/tray\" && npm ci && node scripts/e2e.mjs)\n", "tests"},
		{"tests の置き場が bun を走らせる", "tests/package/99-x.sh", "", "bun run test\n", "tests"},
		{"振り分けの道具の行が tray を走らせる", "tests/ci.sh", "", "\n(cd tray && node scripts/e2e.mjs)\n", "tests"},
	}
	for _, c := range bad {
		w, ts := maps.Clone(wfs), maps.Clone(tests)
		m := w
		if strings.HasPrefix(c.file, "tests/") {
			m = ts
		}
		orig := m[c.file]
		if c.old == "" {
			m[c.file] = orig + c.new
		} else {
			if !strings.Contains(orig, c.old) {
				t.Errorf("%s: 書き換える元 %q が %s に無い（自己確認が何も見ていない）", c.what, c.old, c.file)
				continue
			}
			m[c.file] = strings.Replace(orig, c.old, c.new, 1)
		}
		got := strings.Join(trayProblems(w, ts), "\n")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: 理由に %q が出ない（素通りした）。出た理由: %q", c.what, c.want, got)
		}
		if strings.Contains(got, "読めない") {
			t.Errorf("%s: 書き換えた YAML が読めない（形の誤りで当たっただけ）: %s", c.what, got)
		}
	}
}

// readTestFiles: root（tests/）の下の検査と置き場のパスと中身。検査が走る間の一時の置き場（.task-tmp。job isolation は
// go のビルドの出力も置く）などの隠れた置き場と node_modules は、検査のコードではないので読まない（tests/words.sh と同じ）。
func readTestFiles(root string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(p)
		out[p] = string(b)
		return err
	})
	return out, err
}

// job isolation が tests/.task-tmp に置く生成物（go のビルドの出力）や node_modules に Bun と tray の字面があっても、
// job tray の検査は読まずに通る。tests/ の下の検査のファイルにあれば落ちる。
func TestReadTestFilesSkipsGenerated(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tests")
	put := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gen := "bun run tray\n"
	put(".task-tmp/go-build1/b001/_pkg_.a", gen)
	put("node_modules/x/index.js", gen)
	put("host/.cache/y", gen)
	put("ok.sh", "echo ok\n")
	got, err := readTestFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[filepath.Join(root, "ok.sh")] == "" {
		t.Fatalf("読んだファイル: %v（ok.sh の1つのはず）", slices.Collect(maps.Keys(got)))
	}
	wfs := map[string]string{".github/workflows/tray.yml": mustRead(t, ".github/workflows/tray.yml")}
	if p := trayProblems(wfs, got); len(p) > 0 {
		t.Errorf("生成物だけなのに落ちた: %v", p)
	}
	// 検査が当たる場合があること: 同じ字面を検査のファイルに置くと落ちる
	put("bad.sh", gen)
	got, err = readTestFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if p := trayProblems(wfs, got); len(p) == 0 {
		t.Error("検査のファイルに Bun と tray の字面を置いても通った")
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// trayProblems: job tray の守りが破れている理由を返す。wfs は workflow のパスと中身、tests は tests/ の下のファイルのパスと中身。
func trayProblems(wfs, tests map[string]string) []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	const trayFile = ".github/workflows/tray.yml"
	sha := regexp.MustCompile(`@[0-9a-f]{40}$`)
	exprRe := regexp.MustCompile(`\$\{\{(.*?)\}\}`)
	// ほかの workflow で、Bun・tray のコード・ローカルの action・docker の action を走らせる形
	other := regexp.MustCompile(`\bbunx?\b|\btray\b|playwright|docker://|uses:\s*["']?\./`)
	bunRe := regexp.MustCompile(`\bbunx?(\s|$|")`)
	trayRe := regexp.MustCompile(`\btray\b`)
	runs := regexp.MustCompile(`\bcd\b|\bnode\b|\bnpm\b|\bnpx\b|scripts/|node_modules`)

	src, ok := wfs[trayFile]
	if !ok {
		return []string{trayFile + " が無い"}
	}
	for f, text := range wfs {
		if f == trayFile {
			continue
		}
		for i, l := range strings.Split(text, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "#") {
				continue
			}
			if other.MatchString(l) {
				bad("ほかの workflow %s:%d が Bun か tray を走らせる: %s", f, i+1, strings.TrimSpace(l))
			}
		}
	}
	for f, text := range tests {
		for i, l := range strings.Split(text, "\n") {
			if bunRe.MatchString(l) {
				bad("tests の %s:%d が Bun を走らせる", f, i+1)
			}
			if !trayRe.MatchString(l) {
				continue
			}
			// tray を名指してよいのは、パスを振り分ける道具とその確かめと、番兵に控えを置く tests/isolation（ADR-0064 決めたこと 15（言及））と、
			// bin/bootstrap tray-deploy の打つものを --dry-run で見る tests/andon-init.sh（決めたこと 27）だけ。そこでも走らせる行は書かない
			switch f {
			case "tests/ci.sh", "tests/lib/scope.sh", "tests/lib/image-scope.sh", "tests/isolation", "tests/andon-init.sh":
				if runs.MatchString(l) {
					bad("tests の %s:%d が tray を走らせる", f, i+1)
				}
			default:
				bad("tests の %s:%d が tray を名指す（振り分けの道具の外）", f, i+1)
			}
		}
	}

	// tray.yml: 式は mise.toml から読んだバージョンだけ
	for _, m := range exprRe.FindAllStringSubmatch(src, -1) {
		switch strings.TrimSpace(m[1]) {
		case "steps.tools.outputs.bun", "steps.tools.outputs.node", "steps.tools.outputs.go":
		default:
			bad("tray.yml の式 %q は許していない（秘密や token を読める）", m[0])
		}
	}
	var wf map[string]any
	if err := yaml.Unmarshal([]byte(src), &wf); err != nil {
		return append(out, "tray.yml が読めない: "+err.Error())
	}
	keysIn := func(where string, m map[string]any, allow ...string) {
		for k := range m {
			if !slices.Contains(allow, k) {
				bad("tray.yml の%sのキー %s は許していない", where, k)
			}
		}
	}
	readOnly := func(perm any) bool {
		m, ok := perm.(map[string]any)
		return ok && len(m) == 1 && m["contents"] == "read"
	}
	keysIn(" workflow ", wf, "name", "on", "permissions", "jobs")
	if !readOnly(wf["permissions"]) {
		bad("tray.yml の workflow の権限が contents: read だけでない: %v", wf["permissions"])
	}
	on, _ := wf["on"].(map[string]any)
	push, _ := on["push"].(map[string]any)
	branches, _ := push["branches"].([]any)
	if pr, ok := on["pull_request"]; !ok || pr != nil || len(on) != 2 || len(branches) != 1 || branches[0] != "main" {
		bad("tray.yml の on が PR と main の push の2つでない: %v", wf["on"])
	}
	jobs, _ := wf["jobs"].(map[string]any)
	job, _ := jobs["tray"].(map[string]any)
	if len(jobs) != 1 || job == nil {
		return append(out, fmt.Sprintf("tray.yml の job が tray の1つでない: %d 個", len(jobs)))
	}
	keysIn(" job ", job, "runs-on", "timeout-minutes", "permissions", "defaults", "steps")
	if !readOnly(job["permissions"]) {
		bad("tray.yml の job tray の権限が contents: read だけでない: %v", job["permissions"])
	}
	// run の行は一覧のとおり。検査の行は1回ずつ要る
	allowLines := map[string]bool{
		"set -euo pipefail": true,
		`bun=$(sed -n 's/^bun = "\(.*\)"$/\1/p' ../mise.toml)`:                                             true,
		`node=$(sed -n 's/^node = "\(.*\)"$/\1/p' ../mise.toml)`:                                           true,
		`go=$(sed -n 's/^go = "\(.*\)"$/\1/p' ../mise.toml)`:                                               true,
		`[ -n "$bun" ] && [ -n "$node" ] || { echo "::error::mise.toml に bun か node のバージョンが無い"; exit 1; }`: true,
		`[ -n "$go" ] || { echo "::error::mise.toml に go のバージョンが無い"; exit 1; }`:                            true,
		`echo "go=$go" >>"$GITHUB_OUTPUT"`:                                                                 true,
		`echo "bun=$bun" >>"$GITHUB_OUTPUT"`:                                                               true,
		`echo "node=$node" >>"$GITHUB_OUTPUT"`:                                                             true,
		"bunx playwright install --with-deps chromium":                                                     true,
	}
	need := map[string]int{
		"bun install --frozen-lockfile --ignore-scripts": 0, "bun run typecheck": 0, "bun run test": 0,
		"bun run build": 0, `ANDON_BIN="$RUNNER_TEMP/andon" bun run e2e`: 0, "bun run browser": 0,
		// Cloudflare に出す設定を、トークン無しで wrangler に確かめさせる（ADR-0064 決めたこと 27）
		"bun run deploy-check": 0,
		// イメージの段 tray と image/apply-main.sh と同じ打ち方で組み、組み立ての道具が残らず画面を返すかを見る（ADR-0064 決めたこと 26）
		"bun run image-check": 0,
		// 端から端の検査の後半（セルの側）が打つ andon は、この checkout から焼く
		`go build -trimpath -o "$RUNNER_TEMP/andon" ../cmd/andon`: 0,
	}
	allowUses := map[string][]string{
		"actions/checkout@": {"persist-credentials"}, "oven-sh/setup-bun@": {"bun-version"}, "actions/setup-node@": {"node-version"},
		"actions/setup-go@": {"go-version", "cache"},
	}
	steps, _ := job["steps"].([]any)
	for i, x := range steps {
		s, _ := x.(map[string]any)
		keysIn(fmt.Sprintf(" step %d の", i+1), s, "name", "id", "uses", "with", "run")
		if u, ok := s["uses"].(string); ok {
			prefix := ""
			for p := range allowUses {
				if strings.HasPrefix(u, p) && sha.MatchString(u) {
					prefix = p
				}
			}
			if prefix == "" {
				bad("tray.yml の step %d の uses %s は許していない（4つの action を commit の SHA で）", i+1, u)
				continue
			}
			with, _ := s["with"].(map[string]any)
			keysIn(fmt.Sprintf(" step %d の with の", i+1), with, allowUses[prefix]...)
			if prefix == "actions/checkout@" && with["persist-credentials"] != false {
				bad("tray.yml の checkout が persist-credentials: false でない")
			}
			if prefix == "actions/setup-go@" && with["cache"] != false {
				bad("tray.yml の setup-go が cache: false でない（release の job が同じキーで Go の cache を戻す）")
			}
		}
		run, _ := s["run"].(string)
		for _, l := range strings.Split(run, "\n") {
			l = strings.TrimSpace(l)
			if l == "" || allowLines[l] {
				continue
			}
			if _, ok := need[l]; ok {
				need[l]++
				continue
			}
			bad("tray.yml の step %d の run の行 %q は許していない", i+1, l)
		}
	}
	for l, n := range need {
		if n != 1 {
			bad("tray.yml の run の行 %q が %d 回（1回のはず）", l, n)
		}
	}
	return out
}
