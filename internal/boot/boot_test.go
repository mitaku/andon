package boot

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/dispatcher"
)

type fixture struct {
	root, pkg, ws, home, claude, managed string
	log                                  bytes.Buffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	r := t.TempDir()
	f := &fixture{
		root:    r,
		pkg:     filepath.Join(r, "opt", "andon"),
		ws:      filepath.Join(r, "workspace"),
		home:    filepath.Join(r, "home"),
		managed: filepath.Join(r, "etc", "claude-code", "managed-settings.json"),
	}
	f.claude = filepath.Join(f.home, ".claude")
	for _, d := range []string{f.pkg, f.ws, f.home} {
		mustMkdir(t, d)
	}
	return f
}

func (f *fixture) env() Env {
	return Env{
		Package: f.pkg, Tools: filepath.Join(f.root, "opt", "andon-tools"), Workspace: f.ws, Home: f.home, ClaudeDir: f.claude,
		ManagedSettings: f.managed, Hostname: "example-plant",
		LookPath: func(string) (string, error) { return "", errors.New("無い") },
		Log:      &f.log,
	}
}

func mustMkdir(t *testing.T, d string) {
	t.Helper()
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, body string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func snapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		st, err := os.Lstat(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		switch {
		case st.Mode()&fs.ModeSymlink != 0:
			to, _ := os.Readlink(p)
			b.WriteString("L " + rel + " -> " + to + "\n")
		case st.IsDir():
			b.WriteString("D " + rel + "\n")
		default:
			c, _ := os.ReadFile(p)
			b.WriteString("F " + rel + " " + st.Mode().String() + " " + st.ModTime().Format(time.RFC3339Nano) + "\n" + string(c) + "\n")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func (f *fixture) fullPackage(t *testing.T) {
	put(t, filepath.Join(f.pkg, "settings.json"), `{"permissions":{"deny":["Bash(gh pr merge:*)"]},"hooks":{}}`)
	put(t, filepath.Join(f.pkg, "templates", "claude.md"), "---\nname: claude\ncommand: claude --plugin-dir /opt/andon\n---\nパッケージの claude。`/opt/andon/skills/worker/SKILL.md`\n")
	put(t, filepath.Join(f.pkg, "templates", "sonnet.md"), "---\nname: sonnet\n---\nパッケージの sonnet\n")
	put(t, filepath.Join(f.pkg, "templates", ".gitkeep"), "")
	put(t, filepath.Join(f.pkg, "environment.md"), "# セルの環境\n")
	put(t, filepath.Join(f.pkg, "writing.md"), "# 書き方\n用語集は `/opt/andon/skills/glossary/SKILL.md`\n")
	put(t, filepath.Join(f.pkg, "skills", "worker", "SKILL.md"), "worker\n")
	put(t, filepath.Join(f.pkg, "skills", "glossary", "SKILL.md"), "glossary\n")
	put(t, filepath.Join(f.pkg, "codex.rules"), "prefix_rule(pattern = [\"gh\", \"pr\", \"merge\"], decision = \"forbidden\")\n")
	put(t, filepath.Join(f.ws, "templates.local", "sonnet.md"), "---\nname: sonnet\n---\nセルの sonnet\n")
	put(t, filepath.Join(f.ws, "templates.local", "local-only.md"), "セルだけ\n")
	put(t, filepath.Join(f.ws, "AGENTS.local.md"), "# 案件の部分")
}

func TestGenerateWritesEverything(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal([]byte(read(t, f.managed)), &got); err != nil {
		t.Fatalf("managed settings が JSON でない: %v", err)
	}
	if deny := got["permissions"].(map[string]any)["deny"].([]any); len(deny) != 1 || deny[0] != "Bash(gh pr merge:*)" {
		t.Errorf("managed settings: %v", got)
	}

	tpl := filepath.Join(f.home, ".config", "herdr-core", "templates")
	for name, want := range map[string]string{
		"claude.md":     "パッケージの claude",
		"sonnet.md":     "セルの sonnet",
		"local-only.md": "セルだけ",
	} {
		if s := read(t, filepath.Join(tpl, name)); !strings.Contains(s, want) {
			t.Errorf("%s: %q に %q が無い", name, s, want)
		}
	}
	if _, err := os.Stat(filepath.Join(tpl, ".gitkeep")); err == nil {
		t.Error(".gitkeep をプロファイルにしている")
	}

	want := "@" + filepath.Join(f.pkg, "environment.md") + "\n@" + filepath.Join(f.pkg, "writing.md") + "\n@" + filepath.Join(f.ws, "AGENTS.local.md") + "\n"
	if s := read(t, filepath.Join(f.claude, "CLAUDE.md")); s != want {
		t.Errorf("CLAUDE.md = %q, want %q", s, want)
	}
	wantCodex := "# セルの環境\n\n# 書き方\n用語集は `" + filepath.Join(f.pkg, "skills", "glossary", "SKILL.md") + "`\n\n# 案件の部分\n"
	if s := read(t, filepath.Join(f.home, ".codex", "AGENTS.md")); s != wantCodex {
		t.Errorf("Codex の AGENTS.md = %q, want %q", s, wantCodex)
	}
	for _, name := range []string{"worker", "glossary"} {
		if to, err := os.Readlink(filepath.Join(f.home, ".agents", "skills", "andon-"+name)); err != nil || to != filepath.Join(f.pkg, "skills", name) {
			t.Errorf("skill %s: %q %v", name, to, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(f.claude, "skills")); err == nil {
		t.Error("<claude>/skills を作った（Claude Code は plugin で読む）")
	}
}

func TestGenerateIsIdempotent(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	first := snapshot(t, f.root)
	f.log.Reset()
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if second := snapshot(t, f.root); second != first {
		t.Errorf("2回目で変わった:\n--- 1回目\n%s\n--- 2回目\n%s", first, second)
	}
	if f.log.Len() != 0 {
		t.Errorf("2回目に何か書いた: %s", f.log.String())
	}
}

func TestGenerateWithEmptyPackage(t *testing.T) {
	f := newFixture(t)
	for _, d := range []string{"skills", "templates", "hooks", "host", "bin"} {
		put(t, filepath.Join(f.pkg, d, ".gitkeep"), "")
	}
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if s := read(t, f.managed); s != "{}\n" {
		t.Errorf("managed settings = %q", s)
	}
	if s := read(t, filepath.Join(f.claude, "CLAUDE.md")); strings.Count(s, "\n") != 3 {
		t.Errorf("CLAUDE.md = %q", s)
	}
	first := snapshot(t, f.root)
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if snapshot(t, f.root) != first {
		t.Error("空のパッケージで2回目に変わった")
	}
}

func TestReplacesLegacySymlinks(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	repo := filepath.Join(f.root, "old-repo")
	put(t, filepath.Join(repo, "AGENTS.md"), "仮設の環境メモ\n")
	put(t, filepath.Join(repo, "coordinator.md"), "仮設のプロファイル\n")
	mustMkdir(t, f.claude)
	if err := os.Symlink(filepath.Join(repo, "AGENTS.md"), filepath.Join(f.claude, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(f.home, ".config", "herdr-core", "templates")
	mustMkdir(t, tpl)
	if err := os.Symlink(filepath.Join(repo, "coordinator.md"), filepath.Join(tpl, "claude.md")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(tpl, "mine.md"), "オーナーが入れたもの\n")

	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(f.claude, "CLAUDE.md"), filepath.Join(tpl, "claude.md")} {
		if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() {
			t.Errorf("%s が実ファイルになっていない", p)
		}
	}
	if read(t, filepath.Join(repo, "AGENTS.md")) != "仮設の環境メモ\n" || read(t, filepath.Join(repo, "coordinator.md")) != "仮設のプロファイル\n" {
		t.Error("リンク先に書き込んだ")
	}
	if read(t, filepath.Join(tpl, "mine.md")) != "オーナーが入れたもの\n" {
		t.Error("パッケージに無いプロファイルに触った")
	}
}

func TestBrokenSettingsKeepsManaged(t *testing.T) {
	f := newFixture(t)
	put(t, f.managed, "{\"keep\": true}\n")
	put(t, filepath.Join(f.pkg, "settings.json"), "{壊れている")
	err := Generate(f.env())
	if err == nil || !strings.Contains(err.Error(), "managed settings") {
		t.Fatalf("err = %v", err)
	}
	if read(t, f.managed) != "{\"keep\": true}\n" {
		t.Error("壊れた settings.json で managed settings を書き換えた")
	}
	if _, err := os.Stat(filepath.Join(f.claude, "CLAUDE.md")); err != nil {
		t.Error("1つ失敗したら残りを止めた")
	}
}

func TestSkillLinks(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.pkg, "skills", "worker", "SKILL.md"), "worker\n")
	agents := filepath.Join(f.home, ".agents", "skills")
	old := filepath.Join(f.claude, "skills")
	for _, d := range []string{agents, old} {
		mustMkdir(t, d)
		for name, to := range map[string]string{
			"andon-gone": filepath.Join(f.pkg, "skills", "gone"),
			"my-skill":   filepath.Join(f.root, "my-skill"),
		} {
			if err := os.Symlink(to, filepath.Join(d, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Symlink(filepath.Join(f.pkg, "skills", "worker"), filepath.Join(old, "andon-worker")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(agents, "andon-real", "SKILL.md"), "実ディレクトリ\n")
	if err := os.Symlink(filepath.Join(f.root, "my-skill"), filepath.Join(agents, "andon-personal")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.root, "my-skill"), filepath.Join(old, "andon-personal")); err != nil {
		t.Fatal(err)
	}

	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(agents, "andon-gone"), filepath.Join(old, "andon-gone"), filepath.Join(old, "andon-worker")} {
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s が残っている", p)
		}
	}
	for _, p := range []string{filepath.Join(agents, "my-skill"), filepath.Join(old, "my-skill"), filepath.Join(agents, "andon-real", "SKILL.md"),
		filepath.Join(agents, "andon-personal"), filepath.Join(old, "andon-personal")} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("%s を外した（symlink でない・andon- でないものには触らない）", p)
		}
	}
	if to, err := os.Readlink(filepath.Join(agents, "andon-worker")); err != nil || to != filepath.Join(f.pkg, "skills", "worker") {
		t.Errorf("andon-worker → %q %v", to, err)
	}
}

func TestSkillLinkSameNameUserLinkIsKept(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.pkg, "skills", "worker", "SKILL.md"), "worker\n")
	agents := filepath.Join(f.home, ".agents", "skills")
	mustMkdir(t, agents)
	mine := filepath.Join(f.root, "my-worker")
	if err := os.Symlink(mine, filepath.Join(agents, "andon-worker")); err != nil {
		t.Fatal(err)
	}
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if to, _ := os.Readlink(filepath.Join(agents, "andon-worker")); to != mine {
		t.Errorf("利用者の andon-worker を張り替えた: → %q", to)
	}
	if !strings.Contains(f.log.String(), "触らない: "+filepath.Join(agents, "andon-worker")) {
		t.Errorf("ログに出していない: %s", f.log.String())
	}
}

func TestSkillLinkFollowsPackageChange(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.pkg, "skills", "worker", "SKILL.md"), "worker\n")
	agents := filepath.Join(f.home, ".agents", "skills")
	mustMkdir(t, agents)
	if err := os.Symlink(filepath.Join(DefaultPackage, "skills", "worker"), filepath.Join(agents, "andon-worker")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(DefaultPackage, "skills", "gone"), filepath.Join(agents, "andon-gone")); err != nil {
		t.Fatal(err)
	}
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if to, _ := os.Readlink(filepath.Join(agents, "andon-worker")); to != filepath.Join(f.pkg, "skills", "worker") {
		t.Errorf("andon-worker → %q", to)
	}
	if _, err := os.Lstat(filepath.Join(agents, "andon-gone")); err == nil {
		t.Error("andon-gone が残っている")
	}
}

func TestAgentsSkillsDirSymlinkStops(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.pkg, "skills", "worker", "SKILL.md"), "worker\n")
	repo := filepath.Join(f.root, "skills-repo")
	mustMkdir(t, repo)
	mustMkdir(t, filepath.Join(f.home, ".agents"))
	if err := os.Symlink(repo, filepath.Join(f.home, ".agents", "skills")); err != nil {
		t.Fatal(err)
	}
	if err := Generate(f.env()); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Errorf("~/.agents/skills が symlink なのに黙って通した: %v", err)
	}
	if ents, _ := os.ReadDir(repo); len(ents) != 0 {
		t.Error("リンク先の repo に書き込んだ")
	}
}

func TestOldClaudeSkillsDirSymlinkIsLeftAlone(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.pkg, "skills", "worker", "SKILL.md"), "worker\n")
	repo := filepath.Join(f.root, "skills-repo")
	mustMkdir(t, repo)
	if err := os.Symlink(filepath.Join(f.pkg, "skills", "worker"), filepath.Join(repo, "andon-worker")); err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, f.claude)
	if err := os.Symlink(repo, filepath.Join(f.claude, "skills")); err != nil {
		t.Fatal(err)
	}
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(repo, "andon-worker")); err != nil {
		t.Error("リンク先の repo の中を外した")
	}
	if _, err := os.Readlink(filepath.Join(f.home, ".agents", "skills", "andon-worker")); err != nil {
		t.Error("~/.agents/skills/andon-worker が無い")
	}
}

func TestTemplatesUsePackagePath(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	put(t, filepath.Join(f.ws, "templates.local", "mine.md"), "`/opt/andon/skills/worker/SKILL.md`\n")
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(f.home, ".config", "herdr-core", "templates")
	if s := read(t, filepath.Join(tpl, "claude.md")); strings.Contains(s, " /opt/andon") || strings.Contains(s, "`/opt/andon") ||
		!strings.Contains(s, "--plugin-dir "+f.pkg+"\n") || !strings.Contains(s, "`"+f.pkg+"/skills/worker/SKILL.md`") {
		t.Errorf("claude.md:\n%s", s)
	}
	if s := read(t, filepath.Join(tpl, "mine.md")); s != "`"+f.pkg+"/skills/worker/SKILL.md`\n" {
		t.Errorf("mine.md = %q", s)
	}

	in := []byte("--plugin-dir /opt/andon `/opt/andon/skills/worker/SKILL.md`")
	for pkg, want := range map[string]string{
		"/opt/andon":          string(in),
		"/opt/andon/":         string(in),
		"/src/andon/package/": "--plugin-dir /src/andon/package `/src/andon/package/skills/worker/SKILL.md`",
		"/src/andon/package":  "--plugin-dir /src/andon/package `/src/andon/package/skills/worker/SKILL.md`",
	} {
		if got, err := Template(in, pkg); err != nil || string(got) != want {
			t.Errorf("Template(%q) = %q %v, want %q", pkg, got, err, want)
		}
	}
	for in, want := range map[string]string{
		"--plugin-dir /opt/andon-snapshot":     "--plugin-dir /opt/andon-snapshot",
		"--plugin-dir /opt/andonx/skills":      "--plugin-dir /opt/andonx/skills",
		"/srv/opt/andon/skills":                "/srv/opt/andon/skills",
		"/opt/andon.bak":                       "/opt/andon.bak",
		"/opt/andon":                           "/p",
		"x=/opt/andon/skills\n'/opt/andon' ":   "x=/p/skills\n'/p' ",
		"--plugin-dir=/opt/andon,a:/opt/andon": "--plugin-dir=/p,a:/p",
	} {
		if got, err := Template([]byte(in), "/p"); err != nil || string(got) != want {
			t.Errorf("Template(%q) = %q %v, want %q", in, got, err, want)
		}
	}
	for _, pkg := range []string{"/tmp/andon checkout/package", "/tmp/a\tb", "/tmp/a'b", "/tmp/$x", "rel/package"} {
		if _, err := Template(in, pkg); err == nil {
			t.Errorf("Template(%q) がエラーにならない", pkg)
		}
	}
}

func TestTemplatesUnsafePackageStops(t *testing.T) {
	f := newFixture(t)
	f.pkg = filepath.Join(f.root, "andon checkout", "package")
	f.fullPackage(t)
	tpl := filepath.Join(f.home, ".config", "herdr-core", "templates")
	put(t, filepath.Join(tpl, "claude.md"), "前のプロファイル\n")
	err := Generate(f.env())
	if err == nil || !strings.Contains(err.Error(), "プロファイル") {
		t.Fatalf("err = %v", err)
	}
	if read(t, filepath.Join(tpl, "claude.md")) != "前のプロファイル\n" {
		t.Error("プロファイルを書き換えた")
	}
	if _, err := os.Stat(filepath.Join(tpl, "sonnet.md")); err == nil {
		t.Error("ほかのプロファイルを書いた")
	}
	if _, err := os.Stat(filepath.Join(f.claude, "CLAUDE.md")); err != nil {
		t.Error("1つ失敗したら残りを止めた")
	}
}

func TestClaudeLauncherAndRescue(t *testing.T) {
	f := newFixture(t)
	versions := filepath.Join(f.home, ".local", "share", "claude", "versions")
	for _, v := range []string{"1.9.3", "1.10.0", "1.10.0.tmp-download", "2.0"} {
		put(t, filepath.Join(versions, v), "bin")
	}
	put(t, filepath.Join(f.claude, "backups", ".claude.json.backup.1"), strings.Repeat("x", 2000))
	put(t, filepath.Join(f.claude, "backups", ".claude.json.backup.2"), "{}")
	if err := Generate(f.env()); err != nil {
		t.Fatal(err)
	}
	if to, _ := os.Readlink(filepath.Join(f.home, ".local", "bin", "claude")); to != filepath.Join(versions, "2.0") {
		t.Errorf("claude → %q", to)
	}
	cj := filepath.Join(f.claude, ".claude.json")
	if read(t, cj) != strings.Repeat("x", 2000) {
		t.Error(".claude.json をバックアップから戻していない")
	}
	if to, _ := os.Readlink(filepath.Join(f.home, ".claude.json")); to != cj {
		t.Errorf("~/.claude.json → %q", to)
	}
}

func TestVersionLess(t *testing.T) {
	for _, c := range [][2]string{{"1.9.3", "1.10.0"}, {"1.2", "1.2.1"}, {"0.9", "2.0"}} {
		if !versionLess(c[0], c[1]) || versionLess(c[1], c[0]) {
			t.Errorf("%s < %s が成り立たない", c[0], c[1])
		}
	}
}

func TestMainWithFakeHome(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	bin := filepath.Join(f.root, "bin")
	calls := filepath.Join(f.root, "hc-calls")
	space, tab := dispatcher.Place(f.ws)
	put(t, filepath.Join(bin, "hc"), "#!/bin/sh\nPATH=/usr/bin:/bin\necho \"$*\" >> '"+calls+"'\n"+
		"[ \"$1\" = ls ] && { echo '{\"terminals\":[]}'; exit 0; }\n"+
		"[ \"$1\" = get ] && { grep -q '^run ' '"+calls+"' || { echo '{\"error\":{\"kind\":\"not_found\"}}' >&2; exit 3; }; "+
		"echo '{\"address\":\"t1\",\"state\":\"live\",\"labels\":{\"herdr.space\":\""+space+"\",\"herdr.tab\":\""+tab+"\"},\"foreground\":{\"name\":\"andon\",\"argv\":[\""+filepath.Join(f.pkg, "bin", "andon")+"\",\"dispatcher\"]}}'; }\nexit 0\n")
	if err := os.Chmod(filepath.Join(bin, "hc"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", f.home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(f.home, ".local", "state"))
	t.Setenv("CLAUDE_CONFIG_DIR", f.claude)
	t.Setenv("ANDON_HOME", f.pkg)
	t.Setenv("ANDON_WORKSPACE", f.ws)
	t.Setenv("ANDON_MANAGED_SETTINGS", f.managed)

	for i := 1; i <= 2; i++ {
		var out, errb bytes.Buffer
		if rc := Main(nil, nil, &out, &errb); rc != 0 || errb.Len() != 0 || !strings.Contains(out.String(), "ready") {
			t.Fatalf("%d 回目: rc=%d out=%q err=%q", i, rc, out.String(), errb.String())
		}
	}
	got := read(t, calls)
	if strings.Count(got, "run ") != 1 {
		t.Errorf("dispatcher を起動した回数が1でない:\n%s", got)
	}
	for _, want := range []string{"--name dispatcher", "--label role=dispatcher", "--cwd " + f.ws, filepath.Join(f.pkg, "bin", "andon") + " dispatcher"} {
		if !strings.Contains(got, want) {
			t.Errorf("hc run に %q が無い:\n%s", want, got)
		}
	}
	if _, err := os.Stat(filepath.Join(f.claude, "CLAUDE.md")); err != nil {
		t.Error("偽の HOME に CLAUDE.md が無い")
	}
}

func TestMainRejectsArgs(t *testing.T) {
	var out, errb bytes.Buffer
	if rc := Main([]string{"x"}, nil, &out, &errb); rc != 2 || !strings.HasPrefix(errb.String(), "usage: andon boot") {
		t.Errorf("rc=%d err=%q", rc, errb.String())
	}
}

func TestHerdrCoreLink(t *testing.T) {
	f := newFixture(t)
	seed := filepath.Join(f.root, "aqua", "pkgs", "herdr-core")
	put(t, seed, "seed")
	aqua := filepath.Join(f.root, "bin", "aqua")
	put(t, aqua, "#!/bin/sh\necho "+seed+"\n")
	if err := os.Chmod(aqua, 0o755); err != nil {
		t.Fatal(err)
	}
	e := f.env()
	e.LookPath = func(n string) (string, error) {
		if n == "aqua" {
			return aqua, nil
		}
		return "", errors.New("無い")
	}
	bin := filepath.Join(f.home, ".local", "bin")
	core, hc := filepath.Join(bin, "herdr-core"), filepath.Join(bin, "hc")

	if err := linkHerdrCore(e); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.Readlink(core); got != seed {
		t.Fatalf("herdr-core → %q", got)
	}
	if got, _ := os.Readlink(hc); got != "herdr-core" {
		t.Fatalf("hc → %q", got)
	}

	if err := os.Remove(core); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.root, "old"), core); err != nil {
		t.Fatal(err)
	}
	if err := linkHerdrCore(e); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.Readlink(core); got != seed {
		t.Fatalf("herdr-core → %q（張り直していない）", got)
	}

	if err := os.Remove(core); err != nil {
		t.Fatal(err)
	}
	put(t, core, "from-app")
	if err := linkHerdrCore(e); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(core); string(b) != "from-app" {
		t.Fatalf("App の herdr-core を書き換えた: %q", b)
	}
	if got, _ := os.Readlink(hc); got != "herdr-core" {
		t.Fatalf("hc → %q", got)
	}

	if err := os.Remove(hc); err != nil {
		t.Fatal(err)
	}
	put(t, hc, "own-hc")
	if err := linkHerdrCore(e); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(hc); string(b) != "own-hc" {
		t.Fatalf("hc を書き換えた: %q", b)
	}
}

// resume: のあるプロファイルは、resume: を除いた <name>.md と、command がその行の <name>-resume.md になる（ADR-0012 決めたこと 13 の 1）。
// templates.local が同じ名前で勝てば、勝った側（resume: が無ければ -resume も無い）。<name>-resume.md が置いてあればそれが勝つ。
func TestGenerateResumeTemplates(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.pkg, "templates", "claude.md"), "---\nname: claude\ndescription: 担当\ncommand: claude --plugin-dir /opt/andon\nresume: claude --plugin-dir /opt/andon --resume \"$s\"\n---\n本文\n")
	put(t, filepath.Join(f.pkg, "templates", "codex.md"), "---\nname: codex\ndescription: Codex\ncommand: codex --no-daemon\nresume: codex --no-daemon resume \"$s\"\n---\n本文\n")
	put(t, filepath.Join(f.ws, "templates.local", "codex.md"), "---\nname: codex\ncommand: codex --no-daemon\n---\nセルの codex\n")
	put(t, filepath.Join(f.pkg, "templates", "fable.md"), "---\nname: fable\ncommand: claude\nresume: claude --continue\n---\n本文\n")
	put(t, filepath.Join(f.ws, "templates.local", "fable-resume.md"), "---\nname: fable-resume\ncommand: claude --resume x\n---\nセルの resume\n")
	if err := genTemplates(f.env()); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(f.home, ".config", "herdr-core", "templates")
	for name, want := range map[string]string{
		"claude.md":        "---\nname: claude\ndescription: 担当\ncommand: ENABLE_CLAUDEAI_MCP_SERVERS=false claude --plugin-dir " + f.pkg + "\n---\n本文\n",
		"claude-resume.md": "---\nname: claude-resume\ndescription: 担当（続きから）\ncommand: ENABLE_CLAUDEAI_MCP_SERVERS=false claude --plugin-dir " + f.pkg + " --resume \"$s\"\n---\n本文\n",
		"codex.md":         "---\nname: codex\ncommand: codex --no-daemon\n---\nセルの codex\n",
		"fable.md":         "---\nname: fable\ncommand: ENABLE_CLAUDEAI_MCP_SERVERS=false claude\n---\n本文\n",
		"fable-resume.md":  "---\nname: fable-resume\ncommand: ENABLE_CLAUDEAI_MCP_SERVERS=false claude --resume x\n---\nセルの resume\n",
	} {
		if s := read(t, filepath.Join(tpl, name)); s != want {
			t.Errorf("%s = %q\nwant %q", name, s, want)
		}
	}
	if _, err := os.Stat(filepath.Join(tpl, "codex-resume.md")); err == nil {
		t.Error("templates.local の codex（resume: 無し）が勝ったのに codex-resume.md を作った")
	}
}

func TestSplitResumeLeavesOthers(t *testing.T) {
	for _, in := range []string{"セルだけ\n", "---\nname: x\nresume: y\n", "---\nname: x\n---\nresume: y\n"} {
		if base, resume := SplitResume([]byte(in)); string(base) != in || resume != nil {
			t.Errorf("%q: base=%q resume=%q", in, base, resume)
		}
	}
}

// セルの templates.local の Claude Code の行にも、生成した写しで claude.ai のコネクタを外す変数が入る（セルのファイルは変えない）。
// 変数を名指した行・Codex の行・本文は変えず、入れると壊れる形（exec claude）は入れずに名前を返す。
func TestDropConnectors(t *testing.T) {
	const head = "s=$(andon issue session); env $(andon otel env) $(andon tools env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 "
	for _, c := range []struct{ in, want, skipped string }{
		// パッケージの形をセルに写して変数だけ落とした行（レビューで挙がった形）
		{head + "claude --model opus ${s:+--session-id \"$s\"}", head + ConnectorsEnv + " claude --model opus ${s:+--session-id \"$s\"}", ""},
		{"claude --model opus", ConnectorsEnv + " claude --model opus", ""},
		{"env claude", "env " + ConnectorsEnv + " claude", ""},
		{"/home/u/.local/bin/claude --resume x", ConnectorsEnv + " /home/u/.local/bin/claude --resume x", ""},
		{"cd /w && claude; claude -c", "cd /w && " + ConnectorsEnv + " claude; " + ConnectorsEnv + " claude -c", ""},
		{"s=1; claude", "s=1; " + ConnectorsEnv + " claude", ""},
		// 語ごと引用符で包んでも shell は claude を起動するので入れる
		{`"claude" --model opus`, ConnectorsEnv + ` "claude" --model opus`, ""},
		{`env A=1 '/home/u/.local/bin/claude' --resume "$s"`, `env A=1 ` + ConnectorsEnv + ` '/home/u/.local/bin/claude' --resume "$s"`, ""},
		// hc は frontmatter を YAML として読まず、値をそのまま shell に渡す。値ごとの引用符は1語になり claude を起動しないので変えない
		// 変えないが、claude の語があるので黙らずにログに出す
		{`"claude --model opus"`, `"claude --model opus"`, "command の行"},
		{`'claude --resume "$s"'`, `'claude --resume "$s"'`, "command の行"},
		{`nice claude --model opus`, `nice claude --model opus`, "command の行"},
		{`sh -c "claude --model opus"`, `sh -c "claude --model opus"`, "command の行"},
		// 入れられる所に入れ、入れられない所があればログにも出す
		{`claude -v; exec claude`, ConnectorsEnv + ` claude -v; exec claude`, "command の行"},
		// 名前の一部の claude は数えない
		{`codex --config /x/.claude/a --profile claude-review.md`, `codex --config /x/.claude/a --profile claude-review.md`, ""},
		// セルが決めた値は変えない
		{"env ENABLE_CLAUDEAI_MCP_SERVERS=true claude", "env ENABLE_CLAUDEAI_MCP_SERVERS=true claude", ""},
		{head + ConnectorsEnv + " claude --model opus", head + ConnectorsEnv + " claude --model opus", ""},
		// claude を起動しない行
		{"codex --no-daemon", "codex --no-daemon", ""},
		{"claudette --x", "claudette --x", ""},
		// 入れると壊れる形は入れない
		{"exec claude --model opus", "exec claude --model opus", "command の行"},
	} {
		for _, key := range []string{"command", "resume"} {
			in := "---\nname: x\n" + key + ": " + c.in + "\n---\n本文の claude\n"
			want := "---\nname: x\n" + key + ": " + c.want + "\n---\n本文の claude\n"
			got, skipped := DropConnectors([]byte(in))
			if string(got) != want {
				t.Errorf("%s: %q\n got %q\nwant %q", key, c.in, got, want)
			}
			wantSkip := strings.Replace(c.skipped, "command", key, 1)
			if strings.Join(skipped, ",") != wantSkip {
				t.Errorf("%s: %q の skipped = %v（want %q）", key, c.in, skipped, wantSkip)
			}
		}
	}
	// frontmatter の無いファイルは変えない
	if in := "command: claude\n"; string(must(DropConnectors([]byte(in)))) != in {
		t.Errorf("frontmatter の無いファイルを変えた")
	}
}

// templates.local に同じ名前の Claude Code のプロファイルを置いても、生成した写しの command と resume の両方に変数が入り、
// セルのファイルは変わらない。
func TestGenerateDropsConnectorsFromLocal(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.pkg, "templates", "claude.md"), "---\nname: claude\ncommand: env "+ConnectorsEnv+" claude\nresume: env "+ConnectorsEnv+" claude --resume \"$s\"\n---\n本文\n")
	local := "---\nname: claude\ncommand: s=$(andon issue session); env $(andon otel env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 claude --model opus\nresume: s=$(andon issue session); env CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 claude --resume \"$s\"\n---\nセルの claude\n"
	put(t, filepath.Join(f.ws, "templates.local", "claude.md"), local)
	if err := genTemplates(f.env()); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(f.home, ".config", "herdr-core", "templates")
	if s := read(t, filepath.Join(tpl, "claude.md")); !strings.Contains(s, "command: s=$(andon issue session); env $(andon otel env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 "+ConnectorsEnv+" claude --model opus\n") || !strings.Contains(s, "セルの claude") {
		t.Errorf("claude.md = %q", s)
	}
	if s := read(t, filepath.Join(tpl, "claude-resume.md")); !strings.Contains(s, "command: s=$(andon issue session); env CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 "+ConnectorsEnv+" claude --resume \"$s\"\n") {
		t.Errorf("claude-resume.md = %q", s)
	}
	if s := read(t, filepath.Join(f.ws, "templates.local", "claude.md")); s != local {
		t.Errorf("セルの templates.local を書き換えた: %q", s)
	}
}

func must(b []byte, _ []string) []byte { return b }

// herdrCoreFake は --version に「hc <v>」を返す（v が空なら 1 で終わる）herdr-core の偽物を置く。
func herdrCoreFake(t *testing.T, path, v string) {
	t.Helper()
	body := "#!/bin/sh\necho 'hc " + v + "'\n"
	if v == "" {
		body = "#!/bin/sh\nexit 1\n"
	}
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// 受け入れ条件 13: 写しが種より新しいときだけ写しへ繋ぎ、同じ・古い・無い・--version が通らないときは種へ繋ぐ。
// どの場合も写しを消さない（ADR-0082 決めたこと 14・16）。
func TestHerdrCoreLinkChoosesNewer(t *testing.T) {
	for _, c := range []struct {
		name, copyV string // copyV が "-" なら写しは無い、"" なら --version が通らない
		wantCopy    bool
	}{
		{"写しが新しい", "0.1.23", true},
		{"同じ", "0.1.17", false},
		{"写しが古い", "0.1.9", false},
		{"写しが無い", "-", false},
		{"写しの --version が通らない", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			seed := filepath.Join(f.root, "aqua", "pkgs", "herdr-core")
			herdrCoreFake(t, seed, "0.1.17")
			aqua := filepath.Join(f.root, "bin", "aqua")
			put(t, aqua, "#!/bin/sh\necho "+seed+"\n")
			if err := os.Chmod(aqua, 0o755); err != nil {
				t.Fatal(err)
			}
			e := f.env()
			e.LookPath = func(n string) (string, error) {
				if n == "aqua" {
					return aqua, nil
				}
				return "", errors.New("無い")
			}
			cp := dispatcher.HerdrCoreCopy(f.home)
			if c.copyV != "-" {
				herdrCoreFake(t, cp, c.copyV)
			}
			core := filepath.Join(f.home, ".local", "bin", "herdr-core")
			// 作り直したあとは image の種への symlink か無い。前の種へ繋いだ形から始める
			mustMkdir(t, filepath.Dir(core))
			if err := os.Symlink(seed, core); err != nil {
				t.Fatal(err)
			}
			if err := linkHerdrCore(e); err != nil {
				t.Fatal(err)
			}
			want := seed
			if c.wantCopy {
				want = cp
			}
			if got, _ := os.Readlink(core); got != want {
				t.Fatalf("herdr-core → %q（want %q）", got, want)
			}
			if _, err := os.Stat(cp); (err == nil) != (c.copyV != "-") {
				t.Fatalf("写しを消したか、symlink のときに写した: %v", err)
			}
			if !strings.Contains(f.log.String(), "herdr-core: 写し ") || !strings.Contains(f.log.String(), "種 0.1.17") {
				t.Fatalf("どちらへ繋いだかの行が無い: %q", f.log.String())
			}
			if c.wantCopy && !strings.Contains(f.log.String(), "前のバージョン（"+seed+"）のまま") {
				t.Fatalf("繋ぎ直したことを出さない: %q", f.log.String())
			}
		})
	}
}

// ADR-0082 決めたこと 15・受け入れ条件 12（boot の側）: 実ファイルなら触らずに写しの置き場に同じ中身を置く。--version が通らないものは置かない。
// symlink のときは写さない。
func TestHerdrCoreLinkKeepsAppCore(t *testing.T) {
	f := newFixture(t)
	e := f.env()
	core := filepath.Join(f.home, ".local", "bin", "herdr-core")
	cp := dispatcher.HerdrCoreCopy(f.home)

	herdrCoreFake(t, core, "")
	if err := linkHerdrCore(e); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(cp); err == nil {
		t.Fatal("--version が通らないものを置いた")
	}
	if !strings.Contains(f.log.String(), "herdr-core を写せない") {
		t.Fatalf("写せない理由を出さない: %q", f.log.String())
	}

	herdrCoreFake(t, core, "0.1.23")
	before, _ := os.ReadFile(core)
	if err := linkHerdrCore(e); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(cp); !bytes.Equal(got, before) {
		t.Fatalf("写しの中身が違う: %q", got)
	}
	if got, _ := os.ReadFile(core); !bytes.Equal(got, before) {
		t.Fatal("App のファイルを書き換えた")
	}
	if st, _ := os.Lstat(core); !st.Mode().IsRegular() {
		t.Fatal("App のファイルを symlink にした")
	}
}

// boot が symlink か無いと見てから繋ぎ直すまでに、App の Update HC が実ファイルを置いても、それを消さない。
// 差し替えは、置き換えに入る直前（chosen）と前のものを退けた直後（moved）の両方で打つ。前が symlink の場合と無い場合。
func TestHerdrCoreLinkKeepsAppCoreSwappedIn(t *testing.T) {
	for _, c := range []struct {
		name, stage string
		before      bool // 前に種への symlink があるか（無ければ無い）
	}{
		{"symlink・置き換えの直前", "chosen", true},
		{"symlink・退けた直後", "moved", true},
		{"無い・置き換えの直前", "chosen", false},
		{"無い・退けた直後", "moved", false},
		{"symlink・両方で置く（後のものを残す）", "both", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			seed := filepath.Join(f.root, "aqua", "pkgs", "herdr-core")
			herdrCoreFake(t, seed, "0.1.17")
			aqua := filepath.Join(f.root, "bin", "aqua")
			put(t, aqua, "#!/bin/sh\necho "+seed+"\n")
			if err := os.Chmod(aqua, 0o755); err != nil {
				t.Fatal(err)
			}
			e := f.env()
			e.LookPath = func(n string) (string, error) {
				if n == "aqua" {
					return aqua, nil
				}
				return "", errors.New("無い")
			}
			// 写しを新しくして、繋ぐ先を今の symlink と違うものにする（置き換えに入らせる）
			herdrCoreFake(t, dispatcher.HerdrCoreCopy(f.home), "0.1.23")
			bin := filepath.Join(f.home, ".local", "bin")
			core := filepath.Join(bin, "herdr-core")
			mustMkdir(t, bin)
			if c.before {
				if err := os.Symlink(seed, core); err != nil {
					t.Fatal(err)
				}
			}
			app := "#!/bin/sh\necho 'hc 0.1.30'\n"
			herdrCoreStep = func(stage string) {
				if stage != c.stage && c.stage != "both" {
					return
				}
				if c.stage == "both" && stage == "moved" {
					app = "#!/bin/sh\necho 'hc 0.1.31'\n"
				}
				// App の Update HC: 一時のファイルから mv で置く
				tmp := filepath.Join(bin, ".app-tmp")
				put(t, tmp, app)
				if err := os.Rename(tmp, core); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() { herdrCoreStep = func(string) {} })
			if err := linkHerdrCore(e); err != nil {
				t.Fatal(err)
			}
			st, err := os.Lstat(core)
			if err != nil || !st.Mode().IsRegular() {
				t.Fatalf("App が置いたものが実ファイルで残らない: %v %v", st, err)
			}
			if b, _ := os.ReadFile(core); string(b) != app {
				t.Fatalf("App が置いたものを書き換えた: %q", b)
			}
			left, _ := filepath.Glob(filepath.Join(bin, ".herdr-core.*"))
			if len(left) != 0 {
				t.Fatalf("一時の名前が残った: %v", left)
			}
		})
	}
}

// 前の boot が繋ぎ直す途中（App の実ファイルを退けた直後）で落ちても、次の boot が App の実ファイルを失わない。
func TestHerdrCoreLinkRecoversStranded(t *testing.T) {
	for _, c := range []struct {
		name     string
		core     string // 次の boot が見る herdr-core: none か seed
		stranded string // 退けた名前に残ったもの: app（0.1.30）か broken（--version が通らない）か link（symlink）
		wantCore string // app（実ファイルが戻る）か copy か seed
		wantLeft bool   // 退けた名前が残るか
	}{
		{"無い・App の実ファイルが残った", "none", "app", "app", false},
		{"種への symlink・App の実ファイルが残った", "seed", "app", "copy", false},
		{"種への symlink・読めない実ファイルが残った", "seed", "broken", "seed", true},
		{"無い・symlink が残った", "none", "link", "seed", false},
		{"戻したあと消す前に落ちた（同じ実ファイルが 2 つの名前）", "applink", "app", "app", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			seed := filepath.Join(f.root, "aqua", "pkgs", "herdr-core")
			herdrCoreFake(t, seed, "0.1.17")
			aqua := filepath.Join(f.root, "bin", "aqua")
			put(t, aqua, "#!/bin/sh\necho "+seed+"\n")
			if err := os.Chmod(aqua, 0o755); err != nil {
				t.Fatal(err)
			}
			e := f.env()
			e.LookPath = func(n string) (string, error) {
				if n == "aqua" {
					return aqua, nil
				}
				return "", errors.New("無い")
			}
			bin := filepath.Join(f.home, ".local", "bin")
			core := filepath.Join(bin, "herdr-core")
			cp := dispatcher.HerdrCoreCopy(f.home)
			mustMkdir(t, bin)
			if c.core == "seed" {
				if err := os.Symlink(seed, core); err != nil {
					t.Fatal(err)
				}
			}
			left := filepath.Join(bin, ".herdr-core.old.4242")
			switch c.stranded {
			case "app":
				herdrCoreFake(t, left, "0.1.30")
				if c.core == "applink" {
					if err := os.Link(left, core); err != nil {
						t.Fatal(err)
					}
				}
			case "broken":
				herdrCoreFake(t, left, "")
			case "link":
				if err := os.Symlink(seed, left); err != nil {
					t.Fatal(err)
				}
			}
			if err := linkHerdrCore(e); err != nil {
				t.Fatal(err)
			}
			switch c.wantCore {
			case "app":
				st, err := os.Lstat(core)
				if err != nil || !st.Mode().IsRegular() {
					t.Fatalf("App の実ファイルが戻らない: %v %v", st, err)
				}
				if v, ok := dispatcher.HerdrCoreVersion(core); !ok || dispatcher.VersionString(v) != "0.1.30" {
					t.Fatalf("戻ったものが違う: %v", v)
				}
				if v, ok := dispatcher.HerdrCoreVersion(cp); !ok || dispatcher.VersionString(v) != "0.1.30" {
					t.Fatalf("戻した実ファイルを写さない: %v %v", v, ok)
				}
			case "copy":
				if got, _ := os.Readlink(core); got != cp {
					t.Fatalf("herdr-core → %q（写しへ繋がない）", got)
				}
				if v, ok := dispatcher.HerdrCoreVersion(cp); !ok || dispatcher.VersionString(v) != "0.1.30" {
					t.Fatalf("残った実ファイルを写さない: %v %v", v, ok)
				}
			case "seed":
				if got, _ := os.Readlink(core); got != seed {
					t.Fatalf("herdr-core → %q（種へ繋がない）", got)
				}
			}
			if _, err := os.Lstat(left); (err == nil) != c.wantLeft {
				t.Fatalf("退けた名前が残るか: %v（want %v）", err == nil, c.wantLeft)
			}
		})
	}
}

// jq と gh は ~/.local/bin から aqua which の本物へ張る（ADR-0079 決めたこと 3・受け入れ条件 1・2）。
func TestAquaToolLinks(t *testing.T) {
	f := newFixture(t)
	pkgs := filepath.Join(f.root, "aqua", "pkgs")
	jq, gh := filepath.Join(pkgs, "jq-1.8", "jq"), filepath.Join(pkgs, "gh-2.1", "gh")
	for _, p := range []string{jq, gh} {
		put(t, p, "#!/bin/sh\n")
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// 偽の aqua: which <道具> は $root/answers/<道具> を出す。$root/fail/<道具> があれば 1 で落ちる。ほかの引数は 2
	answers, fails := filepath.Join(f.root, "answers"), filepath.Join(f.root, "fail")
	mustMkdir(t, answers)
	mustMkdir(t, fails)
	answer := func(tool, body string) { put(t, filepath.Join(answers, tool), body) }
	answer("jq", jq+"\n")
	answer("gh", gh+"\n")
	aqua := filepath.Join(f.root, "bin", "aqua")
	put(t, aqua, "#!/bin/sh\n[ \"$1\" = which ] || exit 2\n[ -e '"+fails+"'/\"$2\" ] && { echo 落ちた >&2; exit 1; }\ncat '"+answers+"'/\"$2\"\n")
	if err := os.Chmod(aqua, 0o755); err != nil {
		t.Fatal(err)
	}
	e := f.env()
	e.LookPath = func(n string) (string, error) {
		if n == "aqua" {
			return aqua, nil
		}
		return "", errors.New("無い")
	}
	bin := filepath.Join(f.home, ".local", "bin")
	ljq, lgh := filepath.Join(bin, "jq"), filepath.Join(bin, "gh")
	link := func(l string) string {
		t.Helper()
		to, err := os.Readlink(l)
		if err != nil {
			return "<symlink でない: " + err.Error() + ">"
		}
		return to
	}
	run := func(e Env) {
		t.Helper()
		if err := linkAquaTools(e); err != nil {
			t.Fatal(err)
		}
	}

	// 1: 無い所に張る。2 回目は同じまま
	run(e)
	if link(ljq) != jq || link(lgh) != gh {
		t.Fatalf("jq → %s・gh → %s", link(ljq), link(lgh))
	}
	run(e)
	if link(ljq) != jq || link(lgh) != gh {
		t.Fatalf("2 回目で変わった: jq → %s・gh → %s", link(ljq), link(lgh))
	}

	// 1: 前の回のリンクが別のパス（古いバージョン）を指していれば張り直す
	old := filepath.Join(pkgs, "jq-1.7", "jq")
	put(t, old, "#!/bin/sh\n")
	if err := os.Remove(ljq); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(old, ljq); err != nil {
		t.Fatal(err)
	}
	run(e)
	if link(ljq) != jq {
		t.Fatalf("古いリンクを張り直していない: jq → %s", link(ljq))
	}

	// 2: aqua が PATH に無いときは置かない。張ってあるリンクはそのまま（先が在る）
	for _, l := range []string{ljq, lgh} {
		if err := os.Remove(l); err != nil {
			t.Fatal(err)
		}
	}
	noAqua := f.env()
	run(noAqua)
	for _, l := range []string{ljq, lgh} {
		if _, err := os.Lstat(l); err == nil {
			t.Fatalf("aqua が無いのに %s を置いた", l)
		}
	}

	// 2: aqua which が落ちる・空・相対パス・2 行・実行できないファイル・無いパスを返すときは置かない
	notExec := filepath.Join(pkgs, "plain")
	put(t, notExec, "x")
	for name, set := range map[string]func(){
		"落ちる":             func() { put(t, filepath.Join(fails, "jq"), "") },
		"空":               func() { answer("jq", "\n") },
		"相対パス":            func() { answer("jq", "pkgs/jq\n") },
		"2 行":             func() { answer("jq", jq+"\n"+gh+"\n") },
		"実行できないファイル":      func() { answer("jq", notExec+"\n") },
		"無いパス":            func() { answer("jq", filepath.Join(pkgs, "none")+"\n") },
		"ディレクトリ":          func() { answer("jq", pkgs+"\n") },
		"~/.local/bin 自身": func() { answer("jq", ljq+"\n") },
	} {
		t.Run(name, func(t *testing.T) {
			_ = os.Remove(ljq)
			_ = os.Remove(filepath.Join(fails, "jq"))
			set()
			defer func() { answer("jq", jq+"\n"); _ = os.Remove(filepath.Join(fails, "jq")) }()
			if err := linkAquaTools(e); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(ljq); err == nil {
				t.Fatalf("aqua which が使えない答え（%s）なのに jq を置いた: → %s", name, link(ljq))
			}
			if link(lgh) != gh {
				t.Fatalf("jq の失敗で gh を止めた: gh → %s", link(lgh))
			}
		})
	}

	// 2: aqua which が答えず、前の回のリンクの先が無くなっていれば外す（壊れたリンクが aqua の proxy より先に当たらない）
	gone := filepath.Join(pkgs, "jq-0.1", "jq")
	if err := os.Symlink(gone, ljq); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(fails, "jq"), "")
	run(e)
	if _, err := os.Lstat(ljq); err == nil {
		t.Fatalf("先の無いリンクを残した: jq → %s", link(ljq))
	}
	// 先が在る前の回のリンクも、aqua which が使える答えを返さなければ外す。セルの aqua.yaml でバージョンを上げると、
	// aqua which はまだ入っていない新しいバージョンのパスを答える。古いリンクを残すと aqua の proxy が呼ばれず、新しいバージョンが入らない
	for name, set := range map[string]func(){
		"入っていない新しいバージョン": func() { answer("jq", filepath.Join(pkgs, "jq-9.9", "jq")+"\n") },
		"落ちる":        func() { put(t, filepath.Join(fails, "jq"), "") },
		"空":          func() { answer("jq", "\n") },
		"実行できないファイル": func() { answer("jq", notExec+"\n") },
	} {
		_ = os.Remove(ljq)
		if err := os.Symlink(old, ljq); err != nil {
			t.Fatal(err)
		}
		set()
		run(e)
		if _, err := os.Lstat(ljq); err == nil {
			t.Fatalf("aqua which が使える答えを返さない（%s）のに、前の回のリンクを残した: jq → %s", name, link(ljq))
		}
		answer("jq", jq+"\n")
		_ = os.Remove(filepath.Join(fails, "jq"))
	}
	// aqua が無いときは、張ってあるリンクに触らない（aqua の proxy も無いので、外すと道具が見つからなくなる）
	if err := os.Symlink(old, ljq); err != nil {
		t.Fatal(err)
	}
	run(noAqua)
	if link(ljq) != old {
		t.Fatalf("aqua が無いのに、張ってあるリンクを変えた: jq → %s", link(ljq))
	}

	// 2: symlink でない実ファイルは書き換えない
	if err := os.Remove(ljq); err != nil {
		t.Fatal(err)
	}
	put(t, ljq, "own-jq")
	run(e)
	if b, _ := os.ReadFile(ljq); string(b) != "own-jq" {
		t.Fatalf("実ファイルの jq を書き換えた: %q", b)
	}
	if link(lgh) != gh {
		t.Fatalf("gh → %s", link(lgh))
	}
}

// boot の段の並びに jq と gh のリンクが入り、aqua が無くても Generate を落とさない（受け入れ条件 2 の「ほかの段を止めずに」）。
func TestGenerateLinksAquaTools(t *testing.T) {
	f := newFixture(t)
	f.fullPackage(t)
	if err := Generate(f.env()); err != nil {
		t.Fatalf("aqua が無いのに Generate が落ちた: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(f.home, ".local", "bin", "jq")); err == nil {
		t.Fatal("aqua が無いのに jq を置いた")
	}
	jq := filepath.Join(f.root, "pkgs", "jq")
	put(t, jq, "#!/bin/sh\n")
	if err := os.Chmod(jq, 0o755); err != nil {
		t.Fatal(err)
	}
	aqua := filepath.Join(f.root, "bin", "aqua")
	put(t, aqua, "#!/bin/sh\n[ \"$1 $2\" = 'which jq' ] && echo '"+jq+"' && exit 0\nexit 1\n")
	if err := os.Chmod(aqua, 0o755); err != nil {
		t.Fatal(err)
	}
	e := f.env()
	e.LookPath = func(n string) (string, error) {
		if n == "aqua" {
			return aqua, nil
		}
		return "", errors.New("無い")
	}
	// herdr-core の aqua which は落ちて Generate はそれを返すが、jq のリンクは置かれる
	_ = Generate(e)
	if to, _ := os.Readlink(filepath.Join(f.home, ".local", "bin", "jq")); to != jq {
		t.Fatalf("Generate が jq を張っていない: → %q", to)
	}
	if _, err := os.Lstat(filepath.Join(f.home, ".local", "bin", "gh")); err == nil {
		t.Fatal("aqua which gh が落ちたのに gh を置いた")
	}
}
