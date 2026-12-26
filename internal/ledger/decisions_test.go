package ledger

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/spawn"
)

func decisionsGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

// decisionsOrigin は、dir に origin（既定の branch が main の bare）を持つ clone を作り、origin の main に置き場を入れる。
func decisionsOrigin(t *testing.T, dir string) {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	decisionsGit(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	decisionsGit(t, tmp, "clone", "-q", origin, dir)
	if err := os.MkdirAll(filepath.Join(dir, DecisionsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, DecisionsDir, "2026-01-01-sample.md"), []byte("# sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	decisionsGit(t, dir, "add", ".")
	decisionsGit(t, dir, "commit", "-q", "-m", "記録")
	decisionsGit(t, dir, "push", "-q", "origin", "HEAD:main")
}

// origin が応答しないとき、置き場の照らしは decisionsWait で諦めて誤りを返す（triage と retro の apply は鍵を持ったまま呼ぶ）。
// git は資格情報を端末で聞かない。
func TestRepoHasDecisionsGivesUpOnSilentOrigin(t *testing.T) {
	ghq, bin, env := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "env")
	t.Setenv("GHQ_ROOT", ghq)
	decisionsOrigin(t, filepath.Join(ghq, "github.com/example/app"))
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	// 止まるのは origin に聞く呼び出しだけ（clone の置き場の確かめは origin に届かない）
	fake := "#!/bin/sh\nfor a in \"$@\"; do\n  if [ \"$a\" = ls-remote ]; then echo \"$GIT_TERMINAL_PROMPT\" >" + env + "; sleep 30; exit 1; fi\ndone\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	old := decisionsWait
	decisionsWait = time.Second
	t.Cleanup(func() { decisionsWait = old })
	start := time.Now()
	has, err := RepoHasDecisions("github.com/example/app")
	if took := time.Since(start); err == nil || has || took > 10*time.Second {
		t.Fatalf("応答しない origin: has=%v err=%v（%v）", has, err, took)
	}
	if b, _ := os.ReadFile(env); strings.TrimSpace(string(b)) != "0" {
		t.Errorf("git に GIT_TERMINAL_PROMPT=0 を渡さない: %q", b)
	}
}

// 読めない理由に、clone の置き場（GHQ_ROOT の下の絶対パス）を書かない。理由の1行は Chief of Staff が依頼書や報告に写しうる。
func TestRepoHasDecisionsHidesClonePath(t *testing.T) {
	ghq := filepath.Join(t.TempDir(), "secret-root")
	t.Setenv("GHQ_ROOT", ghq)
	_, err := RepoHasDecisions("github.com/example/none")
	if err == nil || strings.Contains(err.Error(), ghq) {
		t.Fatalf("clone の無い repo の理由: %v", err)
	}
}

// clone の置き場が git の repo でないフォルダなら、git が親の repo（セルの repo など）を探して照らすことはしない。
func TestRepoHasDecisionsDoesNotClimbToParentRepo(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "cell")
	decisionsOrigin(t, parent)
	ghq := filepath.Join(parent, ".ghq")
	t.Setenv("GHQ_ROOT", ghq)
	if err := os.MkdirAll(filepath.Join(ghq, "github.com/example/app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if has, err := RepoHasDecisions("github.com/example/app"); has || err == nil {
		t.Fatalf("clone でないフォルダで親の repo を照らした: has=%v err=%v", has, err)
	}
}

// 同じ clone の追跡の ref が鍵で取り直せないとき（並べて走る fetch）は、置き場が「無い」と読まず誤りを返す。
func TestRepoHasDecisionsLockedRef(t *testing.T) {
	ghq := t.TempDir()
	t.Setenv("GHQ_ROOT", ghq)
	dir := filepath.Join(ghq, "github.com/example/app")
	decisionsOrigin(t, dir)
	if has, err := RepoHasDecisions("github.com/example/app"); !has || err != nil {
		t.Fatalf("置き場を持つ repo: has=%v err=%v", has, err)
	}
	// origin を先へ進め、取り直しが追跡の ref を書く要がある形にする
	other := filepath.Join(t.TempDir(), "other")
	decisionsGit(t, ghq, "clone", "-q", filepath.Join(dir, ".git"), other)
	decisionsGit(t, other, "remote", "set-url", "origin", strings.TrimSpace(gitRemote(t, dir)))
	decisionsGit(t, other, "commit", "-q", "--allow-empty", "-m", "先へ")
	decisionsGit(t, other, "push", "-q", "origin", "HEAD:main")
	if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "remotes", "origin", "main.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if has, err := RepoHasDecisions("github.com/example/app"); has || err == nil {
		t.Fatalf("鍵で取り直せない ref: has=%v err=%v", has, err)
	}
}

// Chief Engineer とレビュアーの課題には、置き場を持つ repo でも行を足さない（3つの道で同じ）。
func TestDecisionsBriefSkipsNonWorkers(t *testing.T) {
	ghq := t.TempDir()
	t.Setenv("GHQ_ROOT", ghq)
	decisionsOrigin(t, filepath.Join(ghq, "github.com/example/app"))
	for profile, want := range map[string]int{"claude": 1, "": 1, "chief-engineer": 0, "codex-review": 0} {
		got, err := DecisionsBrief("x\n", "github.com/example/app", profile)
		if err != nil || strings.Count(got, DecisionsLine) != want {
			t.Errorf("profile %q: err=%v\n%s", profile, err, got)
		}
	}
}

func gitRemote(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// 「決まり｜守らせるもの」の表の行だけを、見出しと区切りを除いて読む。区切りの無い見出し・フェンスの中・ほかの表は読まない。
func TestRuleRows(t *testing.T) {
	for _, c := range []struct {
		name, md, want string
	}{
		{"CRLF と字下げと寄せの区切り", "| 決まり | 守らせるもの |\r\n|---|---|\r\n| a | b |\r\n| c | d |\r\n\r\n  |  決まり  |  守らせるもの  |\n| :--- | ---: |\n| k | l |\n", "a | b,c | d,k | l"},
		{"区切りの無い見出しは表でない", "| 決まり | 守らせるもの |\n本文\n| e | f |\n", ""},
		{"フェンスの中は読まない", "```\n| 決まり | 守らせるもの |\n|---|---|\n| g | h |\n```\n", ""},
		{"ほかの表は読まない", "| する | しない |\n|---|---|\n| i | j |\n", ""},
		{"先頭の | の無い行も表の行", "| 決まり | 守らせるもの |\n|---|---|\n| a | b |\nc | d |\ne | f\n\n後ろ\n", "a | b,c | d,e | f"},
		{"見出しと区切りの両端の | を省いた表", "決まり | 守らせるもの\n---|---\n| a | b |\n", "a | b"},
		{"末尾の | の無い見出しと区切り", "| 決まり | 守らせるもの\n|---|---\n| a | b |\n", "a | b"},
		{"見出しで表を閉じる", "| 決まり | 守らせるもの |\n|---|---|\n| a | b |\n## 次\n| c | d |\n", "a | b"},
		{"囲みにならない ``` の行の後ろも読む", "```x`y\n| 決まり | 守らせるもの |\n|---|---|\n| a | b |\n", "a | b"},
		{"列の中の空白の数はそろえる", "| 決まり | 守らせるもの |\n|---|---|\n|  a   x |\tb |\n", "a x | b"},
		{"\\| は列を分けない", "| 決まり | 守らせるもの |\n|---|---|\n| a \\| x | b |\n", `a \| x | b`},
	} {
		if got := strings.Join(RuleRows(c.md), ","); got != c.want {
			t.Errorf("%s: RuleRows = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRuleDiff(t *testing.T) {
	r := func(rows ...string) []string { return rows }
	for _, c := range []struct {
		name           string
		old, new       []string
		added, changed int
	}{
		{"足した", r("a | b"), r("a | b", "c | d", "e | f"), 2, 0},
		{"新しい文書の表", nil, r("a | b"), 1, 0},
		{"守らせるものを書き換えた", r("a | b"), r("a | b。"), 0, 1},
		{"決まりを書き換えた", r("a | b"), r("a。 | b"), 0, 1},
		{"書き換えて足した", r("a | b"), r("a。 | b", "c | d"), 1, 1},
		{"1 行消して別の決まりを 1 行足した", r("a | b", "c | d"), r("a | b", "e | f"), 1, 0},
		{"両方の列を書き換えたら足したと数える", r("a | b"), r("x | y"), 1, 0},
		{"並べ替えた・ほかの文書へ移した", r("a | b", "c | d"), r("c | d", "a | b"), 0, 0},
		{"消した", r("a | b", "c | d"), r("a | b"), 0, 0},
		{"同じ行を 2 つにした", r("a | b"), r("a | b", "a | b"), 1, 0},
		{"同じ行の 2 つを 1 つにして別の行を足した", r("a | b", "a | b"), r("a | b", "e | f"), 1, 0},
	} {
		if a, ch := RuleDiff(c.old, c.new); a != c.added || ch != c.changed {
			t.Errorf("%s: RuleDiff = %d, %d; want %d, %d", c.name, a, ch, c.added, c.changed)
		}
	}
}

// 箇条書き・字下げ・引用・番号で写した行も同じ行と読み、2 つ目を足さない。行の中ほどに文が続く行や、印のあとに空白の無い行は別の行。
func TestWithBriefLineSameLine(t *testing.T) {
	for _, c := range []struct {
		name, text string
		added      bool
	}{
		{"そのまま", "x\n" + DecisionsLine + "\n", false},
		{"行末の空白", "x\n" + DecisionsLine + " \t\r\n", false},
		{"箇条書き", "x\n- " + DecisionsLine + "\n", false},
		{"箇条書きの星", "x\n* " + DecisionsLine + "\n", false},
		{"箇条書きの足し算", "x\n+\t" + DecisionsLine + "\n", false},
		{"字下げ", "x\n    " + DecisionsLine + "\n", false},
		{"タブの字下げ", "x\n\t" + DecisionsLine + "\n", false},
		{"字下げした箇条書き", "x\n  - " + DecisionsLine + "\n", false},
		{"番号", "x\n1. " + DecisionsLine + "\n", false},
		{"番号の括弧", "x\n12) " + DecisionsLine + "\n", false},
		{"引用", "x\n> " + DecisionsLine + "\n", false},
		{"空白の無い引用", "x\n>" + DecisionsLine + "\n", false},
		{"引用の中の箇条書き", "x\n> - " + DecisionsLine + "\n", false},
		{"全角の字下げ", "x\n\u3000" + DecisionsLine + "\n", false},
		{"NBSP の字下げ", "x\n\u00a0" + DecisionsLine + "\n", false},
		{"行末の全角の空白", "x\n" + DecisionsLine + "\u3000\n", false},
		{"中黒の箇条", "x\n・" + DecisionsLine + "\n", false},
		{"中黒と空白の箇条", "x\n・\u0020" + DecisionsLine + "\n", false},
		{"チェックボックス", "x\n- [ ] " + DecisionsLine + "\n", false},
		{"済んだチェックボックス", "x\n- [x] " + DecisionsLine + "\n", false},
		{"全角の引用", "x\n＞ " + DecisionsLine + "\n", false},
		{"箇条の印のあとの全角の空白", "x\n-\u3000" + DecisionsLine + "\n", false},
		{"番号とチェックボックスの重なり", "x\n1. - [ ] " + DecisionsLine + "\n", false},
		{"中黒のあとの文", "x\n・注: " + DecisionsLine + "\n", true},
		{"無い", "x\n", true},
		{"後ろに文が続く", "x\n- " + DecisionsLine + "（写し）\n", true},
		{"前に文がある", "x\n注: " + DecisionsLine + "\n", true},
		{"空白の無い箇条書き", "x\n-" + DecisionsLine + "\n", true},
	} {
		got := WithBriefLine(c.text, DecisionsLine)
		if added := got != c.text; added != c.added {
			t.Errorf("%s: 足した=%v（want %v）\n%s", c.name, added, c.added, got)
		}
		if c.added && !strings.HasSuffix(got, "\n\n"+DecisionsLine+"\n") {
			t.Errorf("%s: 末尾に足していない\n%s", c.name, got)
		}
	}
}

// origin が github.com の SSH の URL（git@github.com: と ssh://git@github.com/）でも、既定の branch を聞くのと取り直すのを両方 HTTPS で打ち、取り直せる。
// セルには SSH 鍵が無い。偽の git は、HTTPS への書き換えを渡された呼び出しだけを手元の origin へ向け、ほかは SSH で落とす。
// 書き換えは定数の名前でなく字面で照らす（定数の誤字を素通りさせない）。
func TestFetchDefaultBranchSSHOrigin(t *testing.T) {
	for _, from := range []string{"git@github.com:", "ssh://git@github.com/"} {
		t.Run(from, func(t *testing.T) { fetchSSHOrigin(t, from) })
	}
}

func fetchSSHOrigin(t *testing.T, from string) {
	ghq := t.TempDir()
	t.Setenv("GHQ_ROOT", ghq)
	dir := filepath.Join(ghq, "github.com/example/app")
	decisionsOrigin(t, dir)
	origin := strings.TrimSpace(gitRemote(t, dir))
	decisionsGit(t, dir, "remote", "set-url", "origin", from+"example/app")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	fake := "#!/bin/bash\n" +
		"args=()\n" +
		"for a in \"$@\"; do\n" +
		"  if [ \"$a\" = 'url.https://github.com/.insteadOf=" + from + "' ]; then a='url.file://" + origin + ".insteadOf=" + from + "example/app'; fi\n" +
		"  args+=(\"$a\")\n" +
		"done\n" +
		"GIT_SSH_COMMAND=false exec " + real + " \"${args[@]}\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if def := FetchDefaultBranch(dir); def != "main" {
		t.Fatalf("SSH の origin で既定の branch を取り直せない: %q", def)
	}
	if has, err := RepoHasDecisions("github.com/example/app"); !has || err != nil {
		t.Fatalf("SSH の origin の置き場: has=%v err=%v", has, err)
	}
}

// 既定の branch の読みは、clone の置き場が repo でない（外側の repo の中のフォルダ・それを指す symlink）とき外側の repo を読まない。
// 開いた置き場で打つ形（FetchDefaultBranchAt）は、開いたあとに clone の .git が外側の repo への symlink に替わっても、開いた clone に取る。
func TestFetchDefaultBranchStaysInClone(t *testing.T) {
	outer := filepath.Join(t.TempDir(), "outer")
	decisionsOrigin(t, outer)
	origin := strings.TrimSpace(gitRemote(t, outer))
	plain, link, clone := filepath.Join(outer, "plain"), filepath.Join(outer, "link"), filepath.Join(outer, "clone")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(plain, link); err != nil {
		t.Fatal(err)
	}
	if def := FetchDefaultBranch(outer); def != "main" {
		t.Fatalf("前提: 外側の repo で読めない: %q", def)
	}
	for _, dir := range []string{plain, link} {
		if def := FetchDefaultBranch(dir); def != "" {
			t.Errorf("%s: 外側の repo の既定の branch を読んだ: %q", dir, def)
		}
	}
	decisionsGit(t, outer, "clone", "-q", origin, clone)
	gd, err := spawn.OpenGitDir(clone)
	if err != nil {
		t.Fatal(err)
	}
	defer gd.Close()
	const ref = "refs/remotes/origin/main"
	decisionsGit(t, clone, "update-ref", "-d", ref)
	decisionsGit(t, outer, "update-ref", "-d", ref)
	moved := filepath.Join(outer, "moved")
	if err := os.Rename(filepath.Join(clone, ".git"), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outer, ".git"), filepath.Join(clone, ".git")); err != nil {
		t.Fatal(err)
	}
	if def := FetchDefaultBranchAt(gd); def != "main" {
		t.Errorf("開いた clone で読めない: %q", def)
	}
	if exec.Command("git", "-C", outer, "rev-parse", "--verify", "-q", ref).Run() == nil {
		t.Error("外側の repo に取った")
	}
	if exec.Command("git", "--git-dir", moved, "rev-parse", "--verify", "-q", ref).Run() != nil {
		t.Error("開いた clone に取っていない")
	}
}

// 利用者の git の設定に origin の URL があっても、既定の branch は clone の origin に聞いて取り直す。
func TestFetchDefaultBranchIgnoresUserOrigin(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	decisionsOrigin(t, dir)
	rev := func(ref string) string {
		out, err := exec.Command("git", "-C", dir, "rev-parse", ref).Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	want := rev("HEAD")
	user := filepath.Join(t.TempDir(), "user")
	decisionsOrigin(t, user)
	decisionsGit(t, user, "commit", "-q", "--allow-empty", "-m", "別の repo")
	decisionsGit(t, user, "push", "-q", "origin", "HEAD:main", "HEAD:trunk")
	origin := strings.TrimSpace(gitRemote(t, user))
	decisionsGit(t, origin, "symbolic-ref", "HEAD", "refs/heads/trunk")
	conf := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(conf, []byte("[remote \"origin\"]\n\turl = "+origin+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if def := FetchDefaultBranch(dir); def != "main" {
		t.Errorf("既定の branch = %q, want main（clone の origin のもの）", def)
	}
	if got := rev("refs/remotes/origin/main"); got != want {
		t.Errorf("origin/main = %s, want %s", got, want)
	}
	// clone に origin が無ければ、打ち直しでなく、無いことを理由に言う
	decisionsGit(t, dir, "config", "--local", "--unset", "remote.origin.url")
	if _, err := ruleBase(context.Background(), dir, "HEAD"); err == nil || !strings.Contains(err.Error(), "origin の URL が無い") {
		t.Errorf("origin の無い clone の ruleBase: %v", err)
	}
}
