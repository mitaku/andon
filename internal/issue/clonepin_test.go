package issue

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
	"andon/internal/spawn"
)

// openClone は、検査の clone を確かめて開く（検査の終わりに閉じる）。
func openClone(t *testing.T, dir string) *spawn.GitDir {
	t.Helper()
	gd, err := spawn.OpenGitDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { gd.Close() })
	return gd
}

// pinned は、clone の置き場が repo でなくなったときに、外側の repo に触らないかを見る検査の置き場。
// 外側の repo（outer）は、課題 T-0001 の branch と worktree を clone と同じ名前で持つ（git が外側へ辿ると、片付けも読みも通る形）。
type pinned struct {
	t                         *testing.T
	d, origin, outer, app, wt string
	real, log, tip            string
	c                         *ctx
}

const pinnedBranch = "x/T-0001"

func newPinned(t *testing.T) *pinned {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git が無い")
	}
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &pinned{t: t, d: d, real: real, origin: filepath.Join(d, "origin"), outer: filepath.Join(d, "outer"), log: filepath.Join(d, "log")}
	p.app = filepath.Join(p.outer, "github.com", "example", "app")
	bin := filepath.Join(d, "bin")
	for k, v := range map[string]string{"HOME": filepath.Join(d, "home"), "XDG_STATE_HOME": filepath.Join(d, "state"), "ANDON_WORKSPACE": d,
		"CLAUDE_CONFIG_DIR": "", "CODEX_HOME": "", "GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GHQ_ROOT": p.outer, "LOG": p.log,
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
		"PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH")} {
		t.Setenv(k, v)
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	p.script("kanban", finishLockKanban)
	p.script("hc", finishLockHc)
	p.git("init", "-q", "-b", "main", p.origin)
	p.git("-C", p.origin, "commit", "-q", "--allow-empty", "-m", "base")
	p.tip = p.git("-C", p.origin, "rev-parse", "HEAD")
	p.git("clone", "-q", p.origin, p.outer)
	p.wt = spawn.WorktreePath(p.app, "x", "T-0001")
	l := &ledger.Ledger{Root: d, Slug: "x", Dir: filepath.Join(d, "kanban")}
	p.c = &ctx{l: l, id: "T-0001", issue: ledger.Issue{"id": "T-0001", "status": "review", "repo": "github.com/example/app", "branch": pinnedBranch, "worktree": p.wt}}
	if err := os.MkdirAll(l.Library("T-0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p *pinned) script(name, body string) {
	p.t.Helper()
	if err := os.WriteFile(filepath.Join(p.d, "bin", name), []byte(body), 0o755); err != nil {
		p.t.Fatal(err)
	}
}

func (p *pinned) git(args ...string) string {
	p.t.Helper()
	out, err := exec.Command(p.real, args...).CombinedOutput()
	if err != nil {
		p.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// place は clone の置き場を shape の形にする。
func (p *pinned) place(shape string) {
	p.t.Helper()
	plain := filepath.Join(p.outer, "plain")
	err := os.MkdirAll(filepath.Dir(p.app), 0o755)
	if err == nil {
		err = os.MkdirAll(plain, 0o755)
	}
	switch {
	case err != nil:
	case shape == "clone":
		p.git("clone", "-q", p.origin, p.app)
	case shape == "symlink":
		err = os.Symlink(plain, p.app)
	default:
		err = os.Mkdir(p.app, 0o755)
	}
	if err != nil {
		p.t.Fatal(err)
	}
}

// swapAt は、git の引数に sub が出たところで、clone の .git を外側の repo の .git への symlink に差し替える偽の git を置く。
func (p *pinned) swapAt(sub string) {
	p.script("git", "#!/bin/sh\nfor a in \"$@\"; do\n  if [ \"$a\" = "+sub+" ] && [ ! -e '"+p.d+"/moved' ]; then mv '"+p.app+"/.git' '"+p.d+"/moved' && ln -s '"+p.outer+"/.git' '"+p.app+"/.git'; fi\ndone\nexec "+p.real+" \"$@\"\n")
}

func (p *pinned) has(dir, ref string) bool {
	return exec.Command(p.real, "-C", dir, "rev-parse", "--verify", "-q", ref+"^{commit}").Run() == nil
}

var brokenPlaces = []string{"repo でないフォルダ", "symlink"}

// finish は、clone の置き場が repo でなければ、外側の repo の branch と worktree を消さずに、端末にも kanban にも触る前に止まる。
func TestFinishStaysInClone(t *testing.T) {
	for _, shape := range brokenPlaces {
		t.Run(shape, func(t *testing.T) {
			p := newPinned(t)
			p.place(shape)
			p.git("-C", p.outer, "worktree", "add", "-q", "-b", pinnedBranch, p.wt)
			if err := p.c.finish(io.Discard); err == nil || !strings.Contains(err.Error(), "clone を確かめられない") {
				t.Errorf("repo でない clone で片付けた: %v", err)
			}
			if _, err := os.Stat(p.wt); err != nil || !p.has(p.outer, "refs/heads/"+pinnedBranch) {
				t.Errorf("外側の repo の worktree か branch を消した: %v", err)
			}
			if b, _ := os.ReadFile(p.log); strings.Contains(string(b), "kanban done") || strings.Contains(string(b), "hc ") {
				t.Errorf("片付けを途中まで進めた:\n%s", b)
			}
		})
	}
}

// 片付けの途中で clone の .git が外側の repo への symlink に替わっても、確かめた clone を片付け、外側の repo の branch を消さない。
func TestFinishPinsClone(t *testing.T) {
	for _, at := range []string{"remove", "prune", "show-ref", "ls-remote", "-D"} {
		t.Run(at, func(t *testing.T) {
			p := newPinned(t)
			p.place("clone")
			p.git("-C", p.app, "worktree", "add", "-q", "-b", pinnedBranch, p.wt)
			p.git("-C", p.outer, "branch", pinnedBranch)
			p.swapAt(at)
			if err := p.c.finish(io.Discard); err != nil && at != "remove" {
				// worktree の .git は clone のパスを指すので、remove の前の差し替えでは git が断ってよい
				t.Errorf("finish: %v", err)
			}
			moved := filepath.Join(p.d, "moved")
			if _, err := os.Stat(moved); err != nil {
				t.Fatal("差し替えが起きていない（検査が何も見ていない）")
			}
			if !p.has(p.outer, "refs/heads/"+pinnedBranch) {
				t.Error("外側の repo の branch を消した")
			}
			if at != "remove" && p.has(moved, "refs/heads/"+pinnedBranch) {
				t.Error("確かめた clone の branch が残った")
			}
		})
	}
}

// clone の置き場が無い課題は、worktree も無ければ今までどおり片付ける（clone で片付けるものが無い）。
func TestFinishWithoutClone(t *testing.T) {
	p := newPinned(t)
	if err := p.c.finish(io.Discard); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p.log); !strings.Contains(string(b), "kanban done T-0001") {
		t.Errorf("done にしていない:\n%s", b)
	}
}

// impact は、clone の置き場が repo でなければ、外側の repo を取り直さずに止まる。
func TestImpactStaysInClone(t *testing.T) {
	for _, shape := range brokenPlaces {
		t.Run(shape, func(t *testing.T) {
			p := newPinned(t)
			p.place(shape)
			p.git("-C", p.origin, "commit", "-q", "--allow-empty", "-m", "merged")
			sha := p.git("-C", p.origin, "rev-parse", "HEAD")
			p.script("gh", "#!/bin/sh\necho '{\"state\":\"MERGED\",\"mergeCommit\":{\"oid\":\""+sha+"\"}}'\n")
			if err := os.WriteFile(p.c.reportPath(), []byte(`{"commit": "`+p.tip+`", "pr": "https://github.com/example/app/pull/7"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := p.c.impact(io.Discard); err == nil || !strings.Contains(err.Error(), "clone を確かめられない") {
				t.Errorf("repo でない clone で影響を数えた: %v", err)
			}
			if p.has(p.outer, sha) {
				t.Error("外側の repo を取り直した")
			}
		})
	}
}

// mergeTree は、確かめたあとに clone の .git が外側の repo への symlink に替わっても、確かめた clone で合わせる。
// 課題の worktree が repo でないフォルダなら、外側の repo の変更を課題の変更に数えない。
func TestImpactPinsClone(t *testing.T) {
	p := newPinned(t)
	p.place("clone")
	p.git("-C", p.app, "checkout", "-q", "-b", pinnedBranch)
	p.git("-C", p.app, "commit", "-q", "--allow-empty", "-m", "mine") // clone にだけある commit
	head := p.git("-C", p.app, "rev-parse", "HEAD")
	p.git("-C", p.origin, "commit", "-q", "--allow-empty", "-m", "merged")
	sha := p.git("-C", p.origin, "rev-parse", "HEAD")
	p.git("-C", p.app, "fetch", "-q", "origin")
	gd := openClone(t, p.app)
	p.swapAt("merge-tree")
	if conflict, _, err := mergeTree(gd, head, sha); err != nil || conflict {
		t.Errorf("確かめた clone で合わせていない: %v %v", conflict, err)
	}
	if _, err := os.Stat(filepath.Join(p.d, "moved")); err != nil {
		t.Fatal("差し替えが起きていない（検査が何も見ていない）")
	}
	if p.has(p.outer, head) {
		t.Fatal("前提: 外側の repo が clone の commit を持つ")
	}

	plain := filepath.Join(p.outer, "plain")
	if err := os.WriteFile(filepath.Join(p.outer, "outer.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	it := p.c.impactOf(ledger.Issue{"id": "T-0002", "status": "doing", "branch": pinnedBranch, "worktree": plain}, gd, sha, []string{"outer.txt"}, "")
	if !strings.Contains(it.Error, "commit していない変更が読めない") {
		t.Errorf("repo でない worktree で外側の repo の変更を読んだ: %+v", it)
	}
}

// resume は、clone の置き場が repo でなければ、外側の repo の branch・commit で worktree を戻さず、外側の worktree を課題のものと読まない。
func TestResumeStaysInClone(t *testing.T) {
	for _, shape := range brokenPlaces {
		t.Run(shape, func(t *testing.T) {
			p := newPinned(t)
			p.place(shape)
			p.git("-C", p.outer, "branch", pinnedBranch)
			brief := filepath.Join(p.d, "brief.md")
			if err := os.WriteFile(brief, []byte("対象: PR 7 の commit "+p.tip+"。\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			plan := func() *resumePlan { return &resumePlan{repoDir: p.app, BriefPath: brief} }
			refused := func(what string, err error) {
				t.Helper()
				if err == nil || !strings.Contains(err.Error(), "clone を確かめられない") {
					t.Errorf("%s: repo でない clone で通した: %v", what, err)
				}
			}
			refused("担当・worktree が無い", p.c.restorePlan(plan()))
			refused("レビュアー・worktree が無い", p.c.reviewerRestorePlan(plan()))
			add := plan()
			add.Worktree, add.Branch = p.wt, pinnedBranch
			_, err := add.addWorktree()
			refused("戻す", err)
			if _, err := os.Stat(p.wt); err == nil {
				t.Error("外側の repo の worktree を作った")
			}
			p.git("-C", p.outer, "worktree", "add", "-q", p.wt, pinnedBranch)
			refused("担当・worktree がある", p.c.restorePlan(plan()))
		})
	}
	// 対照: 正しい clone では戻す
	p := newPinned(t)
	p.place("clone")
	p.git("-C", p.app, "branch", pinnedBranch)
	plan := &resumePlan{repoDir: p.app}
	if err := p.c.restorePlan(plan); err != nil || plan.Restore != "add" {
		t.Fatalf("正しい clone の計画: %v %q", err, plan.Restore)
	}
	if _, err := plan.addWorktree(); err != nil || p.git("-C", p.wt, "symbolic-ref", "--short", "HEAD") != pinnedBranch {
		t.Errorf("正しい clone で戻せない: %v", err)
	}
}
