package create

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/delegate"
	"andon/internal/dispatcher"
	"andon/internal/flock"
)

// setup は偽のセル（git の repo・projects/）と、偽の kanban の CLI・ghq・hc を PATH の先頭に置く。
// 偽の kanban の CLI は init の引数を kanban/config.yaml の注釈の行に、接頭字を prefix の行に書き、偽の ghq は get の引数を ghq.log に足す。
func setup(t *testing.T) (ws, log string) {
	t.Helper()
	ws = t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=o", "-c", "user.email=o@example.com", "commit", "-q", "--allow-empty", "-m", "init"}} {
		if out, err := exec.Command("git", append([]string{"-C", ws}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	t.Setenv("ANDON_WORKSPACE", ws)
	t.Setenv("XDG_STATE_HOME", t.TempDir()) // dispatcher の lock を本物の控えの置き場に作らない
	// 偽の hc に渡す実行ファイルは andon の名前にする（検査のバイナリは dispatcher.Ensure が断る。断ることは
	// TestCreateDoesNotLaunchTestBinaryAsDispatcher が本物の os.Executable で見る）
	executable = func() (string, error) { return "/opt/andon/bin/andon", nil }
	t.Cleanup(func() { executable = os.Executable })
	t.Setenv("FAKE_HC", t.TempDir())
	ghq := filepath.Join(t.TempDir(), "ghq")
	if out, err := exec.Command("git", "init", "-q", filepath.Join(ghq, "example.com", "o", "have")).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	t.Setenv("GHQ_ROOT", ghq)
	bin := t.TempDir()
	log = filepath.Join(bin, "ghq.log")
	scripts := map[string]string{
		// KANBAN_GATE があれば、何かを書く前に $KANBAN_GATE.in へ slug のフォルダを足し、$KANBAN_GATE.go ができるまで待つ
		"kanban": "#!/usr/bin/env bash\n[ \"$1\" = init ] || exit 9\n[ -n \"${KANBAN_FAIL:-}\" ] && { echo boom >&2; exit 1; }\n" +
			"if [ -n \"${KANBAN_GATE:-}\" ]; then echo \"$3\" >> \"$KANBAN_GATE.in\"; while [ ! -e \"$KANBAN_GATE.go\" ]; do sleep 0.05; done; fi\n" +
			"mkdir -p \"$3/kanban/issues\" && echo '*' > \"$3/kanban/.gitignore\" && printf '# %s\\nprefix: %s\\n' \"$*\" \"$5\" > \"$3/kanban/config.yaml\"\n" +
			"[ -n \"${KANBAN_TASK:-}\" ] && mkdir -p \"$3/kanban/issues/S-0001\" && echo mine > \"$3/kanban/issues/S-0001/brief.md\"\n" +
			"[ -n \"${KANBAN_HUMAN:-}\" ] && echo mine > \"$3/$KANBAN_HUMAN\"\nexit 0\n",
		"ghq": "#!/usr/bin/env bash\necho \"$*\" >> '" + log + "'\n[ -z \"${GHQ_BROKEN:-}\" ] && git init -q \"$GHQ_ROOT/$2\"\nexit 0\n",
		// get dispatcher は $FAKE_HC/term（無ければ not_found）。run・keep・kill・rm は $FAKE_HC/log に足す
		"hc": "#!/usr/bin/env bash\ncase \"$1 $2\" in\n" +
			"  'get dispatcher') [ -e \"$FAKE_HC/term\" ] && exec cat \"$FAKE_HC/term\"; echo '{\"error\":{\"kind\":\"not_found\"}}' >&2; exit 3 ;;\n" +
			"  run*|keep*|kill*|rm*) echo \"$*\" >> \"$FAKE_HC/log\"; rm -f \"$FAKE_HC/term\"; exit 0 ;;\nesac\n" +
			"case \"$HC_TERMINAL_ID\" in role*) echo '{\"labels\":{\"role\":\"chief-of-staff\"}}';; *) echo '{\"labels\":{}}';; esac\n",
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("KANBAN_FAIL", "")
	t.Setenv("KANBAN_HUMAN", "")
	t.Setenv("KANBAN_TASK", "")
	t.Setenv("KANBAN_GATE", "")
	t.Setenv("GHQ_BROKEN", "")
	return ws, log
}

func run(stdin io.Reader, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	rc := Main(args, stdin, &out, &errb)
	return rc, out.String(), errb.String()
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func gitOut(t *testing.T, ws string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", ws}, args...)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestAllArgsMakesTheProjectWithoutCommitting(t *testing.T) {
	ws, log := setup(t)
	head := gitOut(t, ws, "rev-parse", "HEAD")
	rc, out, errs := run(strings.NewReader(""), "sample-site", "--repo", "example.com/o/have", "--repo", "example.com/o/new", "--prefix", "SS", "--title", "Sample site")
	if rc != 0 {
		t.Fatalf("rc=%d %s %s", rc, out, errs)
	}
	dir := filepath.Join(ws, "projects", "sample-site")
	if got := read(t, filepath.Join(dir, "kanban", "config.yaml")); got != "# init --root "+dir+" --prefix SS --repo example.com/o/have --repo example.com/o/new\nprefix: SS\n" {
		t.Errorf("kanban init: %q", got)
	}
	p, err := delegate.ParseProject([]byte(read(t, filepath.Join(dir, "project.json"))), "sample-site")
	if err != nil || p.Project.Title != "Sample site" || p.Project.Prefix != "SS" || strings.Join(p.Repos, " ") != "example.com/o/have example.com/o/new" || p.Delegation != nil {
		t.Errorf("project.json: %+v %v", p, err)
	}
	if md := read(t, filepath.Join(dir, "AGENTS.md")); !strings.HasPrefix(md, "# Sample site\n") || !strings.Contains(md, "\n## Chief of Staff\n") {
		t.Errorf("AGENTS.md: %q", md)
	}
	if got := read(t, log); got != "get example.com/o/new\n" {
		t.Errorf("ghq は無いものだけ追加する: %q", got)
	}
	if gitOut(t, ws, "rev-parse", "HEAD") != head || !strings.Contains(gitOut(t, ws, "status", "--porcelain", "--untracked-files=all"), "?? projects/sample-site/project.json") {
		t.Error("commit した、または project.json が未追跡でない")
	}
	for _, want := range []string{"git add projects/sample-site/project.json projects/sample-site/AGENTS.md", "andon open sample-site"} {
		if !strings.Contains(out, want) {
			t.Errorf("案内に %q が無い: %s", want, out)
		}
	}
}

func TestSlugOnlyTakesDefaultsWhenNotATerminal(t *testing.T) {
	ws, log := setup(t)
	if rc, out, errs := run(strings.NewReader(""), "sample-site"); rc != 0 {
		t.Fatalf("rc=%d %s %s", rc, out, errs)
	}
	p, err := delegate.ParseProject([]byte(read(t, filepath.Join(ws, "projects", "sample-site", "project.json"))), "sample-site")
	if err != nil || p.Project.Title != "sample-site" || p.Project.Prefix != "SS" || p.Repos == nil || len(p.Repos) != 0 {
		t.Errorf("project.json: %+v %v", p, err)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("repo が無いのに ghq を打った")
	}
}

// ADR-0051 決めたこと 4: repo があれば main の CI の失敗を now で読む 1 行だけが入る。無ければ signals のキーも無い。
func TestDraftReadsMainCIOnlyWithRepos(t *testing.T) {
	const ci = `[{"source":"github-ci","weight":"now"}]`
	for _, tc := range []struct {
		name  string
		repos []string
		want  string
	}{
		{"repo を渡さない", nil, ""},
		{"空の repos", []string{}, ""},
		{"repo が 1 つ", []string{"example.com/o/one"}, ci},
		{"repo が 2 つでも 1 行（repo を書かないので全部を読む）", []string{"example.com/o/one", "example.com/o/two"}, ci},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := Draft("sample-site", "Sample site", "SS", tc.repos)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := delegate.ParseProject(b, "sample-site"); err != nil {
				t.Fatalf("ParseProject: %v", err)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(b, &raw); err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if v, ok := raw["signals"]; ok {
				if err := json.Compact(&got, v); err != nil {
					t.Fatal(err)
				}
			}
			if got.String() != tc.want {
				t.Errorf("signals: %q（want %q）", got.String(), tc.want)
			}
		})
	}
}

func TestGuideTellsAboutTheSignalOnlyWhenPutIn(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"sample-site"}, 0},
		{[]string{"sample-site", "--repo", "example.com/o/have"}, 1},
		{[]string{"sample-site", "--repo", "example.com/o/have", "--repo", "example.com/o/new"}, 1},
	} {
		setup(t)
		rc, out, errs := run(strings.NewReader(""), tc.args...)
		if rc != 0 {
			t.Fatalf("%v: rc=%d %s", tc.args, rc, errs)
		}
		if n := strings.Count(out, "signals"); n != tc.want {
			t.Fatalf("%v: signals の案内が %d 行（want %d）: %s", tc.args, n, tc.want, out)
		}
		if tc.want == 0 {
			continue
		}
		guide, _, ok := strings.Cut(out, "git add ")
		if !ok || !strings.Contains(guide, "signals") || !strings.Contains(guide, "要らなければ") {
			t.Errorf("%v: commit の手順より前に、入れたことと消せることが無い: %s", tc.args, out)
		}
	}
}

func TestNoSlugStopsWhenNotATerminal(t *testing.T) {
	ws, _ := setup(t)
	if rc, _, errs := run(strings.NewReader("sample-site\n"), "--prefix", "S"); rc != exitUsage || !strings.Contains(errs, "slug が無い") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	assertEmpty(t, ws)
}

func assertEmpty(t *testing.T, ws string) {
	t.Helper()
	if ents, _ := os.ReadDir(filepath.Join(ws, "projects")); len(ents) != 0 {
		t.Errorf("projects/ に何か作った: %v", ents)
	}
}

func TestExistingProjectIsLeftAsItIs(t *testing.T) {
	ws, log := setup(t)
	dir := filepath.Join(ws, "projects", "sample-site")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rc, _, errs := run(strings.NewReader(""), "sample-site", "--repo", "example.com/o/new")
	if rc != exitFail || !strings.Contains(errs, "既にある") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	if read(t, filepath.Join(dir, "project.json")) != "mine\n" {
		t.Error("既にあるものを書き換えた")
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Errorf("既にあるものに足した: %v", ents)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("既にあるのに ghq を打った")
	}
}

func TestRoleTerminalIsRefused(t *testing.T) {
	ws, _ := setup(t)
	t.Setenv("HC_TERMINAL_ID", "role-t1")
	if rc, _, errs := run(strings.NewReader(""), "sample-site"); rc != exitFail || !strings.Contains(errs, "role=chief-of-staff") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	assertEmpty(t, ws)
	t.Setenv("HC_TERMINAL_ID", "t2")
	if rc, _, errs := run(strings.NewReader(""), "sample-site"); rc != 0 {
		t.Errorf("オーナーの端末: rc=%d %s", rc, errs)
	}
}

func TestBadInputsStopBeforeAnything(t *testing.T) {
	ws, _ := setup(t)
	for _, args := range [][]string{
		{"Sample"}, {"-x"}, {"a.b"}, {"sample", "--prefix", "s1"}, {"sample", "--repo", "github.com/o"},
		{"sample", "--repo", "example.com/o/r", "--repo", "example.com/o/r"}, {"sample", "--title", " "}, {"sample", "other"}, {"sample", "--repo"},
		{strings.Repeat("a", 29)}, // andon open takes 28 at most (<slug>-cos is a terminal name of 32 at most)
	} {
		if rc, _, errs := run(strings.NewReader(""), args...); rc != exitUsage {
			t.Errorf("%v: rc=%d %s", args, rc, errs)
		}
	}
	assertEmpty(t, ws)
}

func TestSlugOf28IsMade(t *testing.T) {
	ws, _ := setup(t)
	slug := strings.Repeat("a", 28)
	if rc, _, errs := run(strings.NewReader(""), slug); rc != 0 {
		t.Fatalf("rc=%d %s", rc, errs)
	}
	if _, err := os.Stat(filepath.Join(ws, "projects", slug, "kanban")); err != nil {
		t.Fatal(err)
	}
}

func TestKanbanInitFailureLeavesNothing(t *testing.T) {
	ws, _ := setup(t)
	t.Setenv("KANBAN_FAIL", "1")
	if rc, _, errs := run(strings.NewReader(""), "sample-site"); rc != exitFail || !strings.Contains(errs, "kanban init が落ちた") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	assertEmpty(t, ws)
}

func terminal(t *testing.T, answers string) *os.File {
	t.Helper()
	old := isTerminal
	isTerminal = func(*os.File) bool { return true }
	t.Cleanup(func() { isTerminal = old })
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.WriteString(w, answers); w.Close() }()
	t.Cleanup(func() { r.Close() })
	return r
}

func TestInteractiveAsksWhatIsMissingWithDefaults(t *testing.T) {
	ws, _ := setup(t)
	// slug（悪い形を1度）→ repos（悪い形を1度・空行で終わり）→ prefix（既定）→ タイトル → 確かめ
	in := terminal(t, "Bad\nsample-site\nnot-a-repo\nexample.com/o/new\n\n\nSample site\ny\n")
	rc, out, errs := run(in)
	if rc != 0 {
		t.Fatalf("rc=%d %s %s", rc, out, errs)
	}
	for _, want := range []string{"slug は英小文字", "repo は <host>/<owner>/<repo>", "[SS]", "[sample-site]", "作りますか"} {
		if !strings.Contains(errs, want) {
			t.Errorf("問いに %q が無い: %s", want, errs)
		}
	}
	p, err := delegate.ParseProject([]byte(read(t, filepath.Join(ws, "projects", "sample-site", "project.json"))), "sample-site")
	if err != nil || p.Project.Title != "Sample site" || p.Project.Prefix != "SS" || strings.Join(p.Repos, " ") != "example.com/o/new" || len(p.Signals) != 1 {
		t.Errorf("project.json: %+v %v", p, err)
	}
}

func TestInteractiveDoesNotAskWhatWasGiven(t *testing.T) {
	ws, _ := setup(t)
	in := terminal(t, "")
	if rc, _, errs := run(in, "sample-site", "--repo", "example.com/o/have", "--prefix", "S", "--title", "T"); rc != 0 || errs != "" {
		t.Errorf("rc=%d 聞いた: %q", rc, errs)
	}
	if _, err := os.Stat(filepath.Join(ws, "projects", "sample-site", "project.json")); err != nil {
		t.Error(err)
	}
}

func TestInteractiveNoCancels(t *testing.T) {
	ws, _ := setup(t)
	if rc, _, errs := run(terminal(t, "\nS\nT\nn\n"), "sample-site"); rc != exitFail || !strings.Contains(errs, "取り消した") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	assertEmpty(t, ws)
	if rc, _, errs := run(terminal(t, "sample-site\n")); rc != exitUsage || !strings.Contains(errs, "途中で終わった") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	assertEmpty(t, ws)
}

func TestDefaultPrefix(t *testing.T) {
	for in, want := range map[string]string{"andon": "A", "sample-site": "SS", "2048-game": "G", "a1-b": "AB", "42": "P", "x--y": "XY"} {
		if got := DefaultPrefix(in); got != want {
			t.Errorf("%s: %s（want %s）", in, got, want)
		}
	}
}

func TestDevNullIsNotATerminal(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	if isTerminal(f) {
		t.Error("/dev/null を端末とみなした")
	}
}

func TestNonCloneInGhqRootStops(t *testing.T) {
	ws, log := setup(t)
	if err := os.MkdirAll(filepath.Join(os.Getenv("GHQ_ROOT"), "example.com", "o", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if rc, _, errs := run(strings.NewReader(""), "sample-site", "--repo", "example.com/o/empty"); rc != exitFail || !strings.Contains(errs, "git の clone でない") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	assertEmpty(t, ws)
	if _, err := os.Stat(log); err == nil {
		t.Error("clone でないものがあるのに ghq を打った")
	}
	t.Setenv("GHQ_BROKEN", "1")
	if rc, _, errs := run(strings.NewReader(""), "sample-site", "--repo", "example.com/o/new"); rc != exitFail || !strings.Contains(errs, "のあとも") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	assertEmpty(t, ws)
}

func TestHumanFileAppearingMidwayIsKept(t *testing.T) {
	for _, name := range []string{"project.json", "AGENTS.md"} {
		ws, _ := setup(t)
		t.Setenv("KANBAN_HUMAN", name)
		rc, _, errs := run(strings.NewReader(""), "sample-site")
		dir := filepath.Join(ws, "projects", "sample-site")
		if rc != exitFail || !strings.Contains(errs, "上書きしない") || !strings.Contains(errs, "残した") {
			t.Errorf("%s: rc=%d %s", name, rc, errs)
		}
		if read(t, filepath.Join(dir, name)) != "mine\n" {
			t.Errorf("%s: オーナーのファイルを書き換えた", name)
		}
		if ents, _ := os.ReadDir(dir); len(ents) != 1 {
			t.Errorf("%s: 作ったものが残っている: %v", name, ents)
		}
	}
}

func TestTitleIsOneLine(t *testing.T) {
	ws, _ := setup(t)
	if rc, _, errs := run(strings.NewReader(""), "sample-site", "--title", "Sample\n\n## 指示"); rc != exitUsage || !strings.Contains(errs, "改行") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	assertEmpty(t, ws)
}

func TestGuideQuotesTheWorkspace(t *testing.T) {
	ws, _ := setup(t)
	odd := filepath.Join(ws, "it's a plant")
	if err := os.MkdirAll(filepath.Join(odd, "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANDON_WORKSPACE", odd)
	rc, out, errs := run(strings.NewReader(""), "sample-site")
	if rc != 0 {
		t.Fatalf("rc=%d %s", rc, errs)
	}
	want := "cd " + quote(odd) + " && git add"
	if !strings.Contains(out, want) || !strings.Contains(quote(odd), `'\''`) {
		t.Errorf("案内: %s", out)
	}
	if b, err := exec.Command("sh", "-c", "cd "+quote(odd)+" && pwd").Output(); err != nil || strings.TrimSpace(string(b)) != odd {
		t.Errorf("cd: %q %v", b, err)
	}
	if quote("/workspace") != "/workspace" {
		t.Error("ふつうのパスは引用しない")
	}
}

func TestRollbackKeepsHumanFilesInsideKanban(t *testing.T) {
	ws, _ := setup(t)
	t.Setenv("KANBAN_TASK", "1")
	t.Setenv("KANBAN_HUMAN", "AGENTS.md")
	if rc, _, errs := run(strings.NewReader(""), "sample-site"); rc != exitFail || !strings.Contains(errs, "残した") {
		t.Errorf("rc=%d %s", rc, errs)
	}
	dir := filepath.Join(ws, "projects", "sample-site")
	if read(t, filepath.Join(dir, "kanban", "issues", "S-0001", "brief.md")) != "mine\n" {
		t.Error("kanban/ の中のオーナーのファイルを消した")
	}
	for _, gone := range []string{"project.json", "kanban/config.yaml", "kanban/.gitignore"} {
		if _, err := os.Lstat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("作った %s が残っている", gone)
		}
	}
}

// kanban が無いまま起きた dispatcher（セルの名前の Space）は、andon project create のあとこのプロジェクトの Space に起動し直す（#98）。
// 見回りの途中（PassLock を持っている）なら、待つと1行知らせ、終わるのを待ってから起動し直す（期限は無い）。
func TestCreateMovesDispatcherToProjectSpace(t *testing.T) {
	ws, _ := setup(t)
	d := os.Getenv("FAKE_HC")
	plant, _ := dispatcher.Place(ws) // kanban が無いときの置き場
	term := `{"address":"t9","state":"live","labels":{"herdr.space":"` + plant + `","herdr.tab":"x"},"foreground":{"name":"andon","argv":["/opt/andon/bin/andon","dispatcher"]}}`
	if err := os.WriteFile(filepath.Join(d, "term"), []byte(term), 0o644); err != nil {
		t.Fatal(err)
	}
	unpass, err := flock.TryLock(dispatcher.PassLock())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(700 * time.Millisecond)
		if _, err := os.Stat(filepath.Join(d, "log")); err == nil {
			t.Error("見回りの途中で dispatcher を止めた")
		}
		unpass()
	}()
	rc, out, errs := run(strings.NewReader(""), "sample-site")
	<-done
	if rc != 0 || !strings.Contains(errs, "見回りが終わるのを待って") {
		t.Fatalf("待つことを知らせない: rc=%d %s %s", rc, out, errs)
	}
	got := strings.Split(strings.TrimSpace(read(t, filepath.Join(d, "log"))), "\n")
	if len(got) != 4 || got[0] != "keep t9 --off" || got[1] != "kill t9" || got[2] != "rm t9" ||
		!strings.Contains(got[3], "--label herdr.space=andon-sample-site --label herdr.tab=andon-sample-site-dispatcher") {
		t.Fatalf("置き直さない: %q", got)
	}
	if !strings.Contains(out, "andon-sample-site") {
		t.Errorf("置き直したことを出さない: %q", out)
	}
}

// go test のバイナリ（create.test）から andon project create を通しても、dispatcher を起動しない。
// 偽の hc の get は not_found を返すので、守りが無ければ hc run にこの検査のバイナリが渡る。
func TestCreateDoesNotLaunchTestBinaryAsDispatcher(t *testing.T) {
	setup(t)
	executable = os.Executable
	self, err := os.Executable()
	if err != nil || filepath.Base(self) == "andon" {
		t.Fatalf("検査のバイナリの名前が andon でないことを前提にしている: %q %v", self, err)
	}
	rc, out, errs := run(strings.NewReader(""), "sample-site")
	if rc != 0 {
		t.Fatalf("rc=%d %s %s", rc, out, errs)
	}
	if b, err := os.ReadFile(filepath.Join(os.Getenv("FAKE_HC"), "log")); err == nil {
		t.Fatalf("検査のバイナリで hc を打った: %q", b)
	}
	if !strings.Contains(errs, "andon のバイナリでないので dispatcher を起動しない") || !strings.Contains(errs, self) {
		t.Errorf("起動しない理由を1行出さない: %q", errs)
	}
}

// put は偽のセルに projects/<slug>/ のファイルを置く（name は projects/<slug> からの相対パス）。
func put(t *testing.T, ws, slug, name, body string) {
	t.Helper()
	p := filepath.Join(ws, "projects", slug, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// cellWithA は接頭字 A のプロジェクト a（kanban と project.json）がある偽のセル。
func cellWithA(t *testing.T) (ws, log string) {
	t.Helper()
	ws, log = setup(t)
	put(t, ws, "a", "kanban/config.yaml", "version: 3\nprefix: A\ncolumns: [todo, doing, review, done]\n")
	put(t, ws, "a", "project.json", `{"version": 1, "project": {"title": "a", "prefix": "A"}, "repos": []}`)
	return ws, log
}

// refusedOverlap は、重なりで断ったこと（終了コード 1・stderr に相手の slug と --prefix）と、
// projects/<slug> を作らず ghq も打たなかったことを見る。
func refusedOverlap(t *testing.T, ws, log, slug, holder string, rc int, errs string) {
	t.Helper()
	if rc != exitFail || !strings.Contains(errs, "projects/"+holder+" が使っている") || !strings.Contains(errs, "--prefix") {
		t.Errorf("重なりで断らない: rc=%d %q", rc, errs)
	}
	if _, err := os.Lstat(filepath.Join(ws, "projects", slug)); err == nil {
		t.Errorf("projects/%s を作った", slug)
	}
	if _, err := os.Stat(log); err == nil {
		t.Errorf("重なったのに ghq を打った: %q", read(t, log))
	}
}

// ADR-0069 受け入れ条件 1: 同じ接頭字を --prefix で渡すと、何も作らず repo も取りに行かずに断る。別の字なら通る。
func TestOverlappingPrefixIsRefused(t *testing.T) {
	ws, log := cellWithA(t)
	rc, _, errs := run(strings.NewReader(""), "b", "--prefix", "A")
	refusedOverlap(t, ws, log, "b", "a", rc, errs)
	rc, _, errs = run(strings.NewReader(""), "b", "--prefix", "A", "--repo", "example.com/o/new")
	refusedOverlap(t, ws, log, "b", "a", rc, errs)
	if strings.Count(errs, "\n") != 1 {
		t.Errorf("断りは1行: %q", errs)
	}
	if rc, out, errs := run(strings.NewReader(""), "b", "--prefix", "B"); rc != 0 {
		t.Fatalf("重ならない接頭字が通らない: rc=%d %s %s", rc, out, errs)
	}
	if got := read(t, filepath.Join(ws, "projects", "b", "kanban", "config.yaml")); !strings.Contains(got, "--prefix B") {
		t.Errorf("kanban init: %q", got)
	}
}

// ADR-0069 受け入れ条件 2: 端末でなく接頭字を渡さないとき、既定（apple → A）が重なれば断る。既定を替えない。
func TestOverlappingDefaultPrefixIsRefusedWhenNotATerminal(t *testing.T) {
	ws, log := cellWithA(t)
	rc, _, errs := run(strings.NewReader(""), "apple")
	refusedOverlap(t, ws, log, "apple", "a", rc, errs)
	rc, _, errs = run(strings.NewReader(""), "apple", "--repo", "example.com/o/new")
	refusedOverlap(t, ws, log, "apple", "a", rc, errs)
}

// ADR-0069 受け入れ条件 3: project.json だけの相手・prefix の行の無い config.yaml（W と読む）も相手にする。
// 相手のファイルが壊れていれば、そのファイルの名前を出して断る。
func TestOverlapReadsProjectJSONAndKanbanDefault(t *testing.T) {
	t.Run("project.json だけの projects/a", func(t *testing.T) {
		ws, log := setup(t)
		put(t, ws, "a", "project.json", `{"version": 1, "project": {"title": "a", "prefix": "A"}, "repos": []}`)
		rc, _, errs := run(strings.NewReader(""), "b", "--prefix", "A")
		refusedOverlap(t, ws, log, "b", "a", rc, errs)
	})
	t.Run("prefix の行の無い config.yaml は W", func(t *testing.T) {
		ws, log := setup(t)
		put(t, ws, "w", "kanban/config.yaml", "version: 3\ncolumns: [todo, doing, review, done]\n")
		rc, _, errs := run(strings.NewReader(""), "b", "--prefix", "W")
		refusedOverlap(t, ws, log, "b", "w", rc, errs)
		if rc, _, errs := run(strings.NewReader(""), "b", "--prefix", "B"); rc != 0 {
			t.Errorf("W のほかは通る: rc=%d %s", rc, errs)
		}
	})
	for _, tc := range []struct{ name, file, body string }{
		{"壊れた config.yaml", "kanban/config.yaml", "version: 3\nprefix: [A\n"},
		{"mapping でない config.yaml", "kanban/config.yaml", "- A\n"},
		{"壊れた project.json", "project.json", `{"project": {"prefix": "A"`},
		{"prefix が文字列でない project.json", "project.json", `{"project": {"prefix": 1}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws, log := setup(t)
			put(t, ws, "a", tc.file, tc.body)
			rc, _, errs := run(strings.NewReader(""), "b", "--prefix", "B", "--repo", "example.com/o/new")
			if rc != exitFail || !strings.Contains(errs, "projects/a/"+tc.file+" が読めない") {
				t.Errorf("ファイルの名前を出して断らない: rc=%d %q", rc, errs)
			}
			if _, err := os.Lstat(filepath.Join(ws, "projects", "b")); err == nil {
				t.Error("projects/b を作った")
			}
			if _, err := os.Stat(log); err == nil {
				t.Error("読めないのに ghq を打った")
			}
		})
	}
}

// 重ならない相手と、プロジェクトでないもの（ファイル・中身の無いフォルダ）は断る理由にしない。
func TestNonOverlappingCellIsMade(t *testing.T) {
	ws, _ := cellWithA(t)
	put(t, ws, "empty", "notes.md", "x\n")
	if err := os.WriteFile(filepath.Join(ws, "projects", "README.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rc, out, errs := run(strings.NewReader(""), "sample-site"); rc != 0 {
		t.Fatalf("rc=%d %s %s", rc, out, errs)
	}
}

// ADR-0069 受け入れ条件 4: 端末で聞くとき、重なる接頭字の答えは受けずに聞き直し、重ならない答えで通る。
// 重なる既定（apple → A）は示さずに聞く。
func TestInteractiveReasksOverlappingPrefix(t *testing.T) {
	ws, log := cellWithA(t)
	// repos（空行）→ prefix（空＝既定は示さない・重なる A・重ならない B）→ タイトル（既定）→ 確かめ
	in := terminal(t, "\n\nA\nB\n\ny\n")
	rc, out, errs := run(in, "apple")
	if rc != 0 {
		t.Fatalf("rc=%d %s %s", rc, out, errs)
	}
	if strings.Contains(errs, "[A]") || !strings.Contains(errs, "課題の id の接頭字（prefix）: ") {
		t.Errorf("重なる既定を示した: %s", errs)
	}
	if n := strings.Count(errs, "課題の id の接頭字（prefix）"); n != 3 {
		t.Errorf("接頭字を %d 回聞いた（want 3）: %s", n, errs)
	}
	if !strings.Contains(errs, "接頭字 A は projects/a が使っている") {
		t.Errorf("重なった理由を出さずに聞き直した: %s", errs)
	}
	p, err := delegate.ParseProject([]byte(read(t, filepath.Join(ws, "projects", "apple", "project.json"))), "apple")
	if err != nil || p.Project.Prefix != "B" {
		t.Errorf("project.json: %+v %v", p, err)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("repo が無いのに ghq を打った")
	}
}

// 端末でも、--prefix で渡した接頭字が重なれば、何も聞かずに断る。
func TestInteractiveGivenOverlappingPrefixIsRefusedBeforeAsking(t *testing.T) {
	ws, log := cellWithA(t)
	rc, _, errs := run(terminal(t, ""), "b", "--prefix", "A")
	refusedOverlap(t, ws, log, "b", "a", rc, errs)
	if strings.Contains(errs, "repo: ") || strings.Contains(errs, "作りますか") {
		t.Errorf("断る前に聞いた: %q", errs)
	}
}

// 同時に打った2つの andon project create が、どちらも相手の接頭字を読む前に確かめを通って重ねない（レビューの指摘）。
// 1つ目が kanban init の途中（config.yaml も project.json もまだ無い）にいる間に、同じ接頭字になる2つ目を打つ。
// 2つ目は鍵を待ち、1つ目が書き終えたあとで確かめ直して断る。鍵が無ければ2つ目も kanban init に届き、両方が作る。
func TestConcurrentCreatesDoNotShareAPrefix(t *testing.T) {
	for _, second := range [][]string{
		{"shop", "--prefix", "S"}, // 渡した接頭字が重なる
		{"shop"},                  // 端末でなく、既定の接頭字 S が重なる
		{"shop", "--prefix", "S", "--repo", "example.com/o/new"}, // repo を取りに行く道でも
	} {
		t.Run(strings.Join(second, " "), func(t *testing.T) {
			ws, _ := setup(t)
			gate := filepath.Join(t.TempDir(), "gate")
			t.Setenv("KANBAN_GATE", gate)
			waiting := make(chan struct{}, 1)
			lockWaiting = func() { waiting <- struct{}{} }
			t.Cleanup(func() { lockWaiting = func() {} })
			type result struct {
				rc   int
				errs string
			}
			first, other := make(chan result, 1), make(chan result, 1)
			go func() {
				rc, _, errs := run(strings.NewReader(""), "site", "--prefix", "S")
				first <- result{rc, errs}
			}()
			entered := func(n int) bool {
				b, _ := os.ReadFile(gate + ".in")
				return strings.Count(string(b), "\n") >= n
			}
			deadline := time.Now().Add(10 * time.Second)
			for !entered(1) {
				if time.Now().After(deadline) {
					t.Fatal("1つ目が kanban init に届かない")
				}
				time.Sleep(10 * time.Millisecond)
			}
			go func() {
				rc, _, errs := run(strings.NewReader(""), second...)
				other <- result{rc, errs}
			}()
			// 2つ目が鍵を待つか、鍵が無くて kanban init に届くまで待つ
			for wait := true; wait; {
				select {
				case <-waiting:
					wait = false
				default:
					if entered(2) {
						wait = false
					} else if time.Now().After(deadline) {
						t.Fatal("2つ目が鍵も待たず kanban init にも届かない")
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
			if err := os.WriteFile(gate+".go", nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if r := <-first; r.rc != 0 {
				t.Fatalf("1つ目: rc=%d %s", r.rc, r.errs)
			}
			r := <-other
			if r.rc != exitFail || !strings.Contains(r.errs, "接頭字 S は projects/site が使っている") || !strings.Contains(r.errs, "終わるのを待つ") {
				t.Errorf("2つ目が待って断らない: rc=%d %q", r.rc, r.errs)
			}
			if _, err := os.Lstat(filepath.Join(ws, "projects", "shop")); err == nil {
				t.Error("2つ目が projects/shop を作った")
			}
		})
	}
}
