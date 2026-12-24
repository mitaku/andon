package issue

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	var out strings.Builder
	if err := p.c.finish(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "branch "+pinnedBranch+" が残っているかは見ていない") {
		t.Errorf("branch を見ていないと書かない: %s", out.String())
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
			if _, err := add.addWorktree(); err == nil {
				t.Error("確かめていない clone から戻した")
			}
			if _, err := os.Stat(p.wt); err == nil {
				t.Error("外側の repo の worktree を作った")
			}
			p.git("-C", p.outer, "worktree", "add", "-q", p.wt, pinnedBranch)
			refused("担当・worktree がある", p.c.restorePlan(plan()))
		})
	}
	// 対照: 正しい clone では戻す。計画のあとに置き場ごと、同じ名前の branch を持つ別の clone に入れ替わっても、確かめた clone から戻す
	p := newPinned(t)
	p.place("clone")
	p.git("-C", p.app, "branch", pinnedBranch)
	plan := &resumePlan{repoDir: p.app}
	if err := p.c.restorePlan(plan); err != nil || plan.Restore != "add" {
		t.Fatalf("正しい clone の計画: %v %q", err, plan.Restore)
	}
	defer plan.close()
	if err := os.Rename(p.app, p.app+"-checked"); err != nil {
		t.Fatal(err)
	}
	p.place("clone")
	p.git("-C", p.app, "branch", pinnedBranch)
	if _, err := plan.addWorktree(); err != nil || strings.Contains(p.git("-C", p.app, "worktree", "list"), p.wt) {
		t.Fatalf("入れ替わった clone から戻した: %v", err)
	}
	if !strings.Contains(p.git("-C", p.app+"-checked", "worktree", "list"), p.wt) || p.git("-C", p.wt, "symbolic-ref", "--short", "HEAD") != pinnedBranch {
		t.Error("確かめた clone から戻していない")
	}
}

// resume の git は、どの subcommand の直前に .git が外側の repo への symlink に替わっても、外側の repo を読まず、書かない。
func TestResumePinsClone(t *testing.T) {
	for _, at := range []string{"show-ref", "cat-file", "prune", "add"} {
		t.Run(at, func(t *testing.T) {
			p := newPinned(t)
			p.place("clone")
			brief := filepath.Join(p.d, "brief.md")
			// 課題の branch と commit は、外側の repo にだけ在る形（読めば「戻せる」と答える）と、clone にだけ在る形（読めば「無い」と答える）に分ける
			p.git("-C", p.app, "checkout", "-q", "-b", pinnedBranch)
			p.git("-C", p.app, "commit", "-q", "--allow-empty", "-m", "mine")
			mine := p.git("-C", p.app, "rev-parse", "HEAD")
			p.git("-C", p.app, "checkout", "-q", "main")
			if err := os.WriteFile(brief, []byte("対象: PR 7 の commit "+mine+"。\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if at == "prune" || at == "add" { // 書く手が外側へ辿ると通る形
				p.git("-C", p.outer, "branch", pinnedBranch)
			}
			gone := filepath.Join(p.d, "gone") // 外側の repo の、フォルダの消えた worktree の印（prune が辿ると掃く）
			p.git("-C", p.outer, "worktree", "add", "-q", "--detach", gone)
			if err := os.RemoveAll(gone); err != nil {
				t.Fatal(err)
			}
			p.swapAt(at)
			plan := &resumePlan{repoDir: p.app, BriefPath: brief}
			defer plan.close()
			restore := p.c.restorePlan
			if at == "cat-file" {
				restore, plan.Reviewer = p.c.reviewerRestorePlan, true
			}
			if err := restore(plan); err != nil || plan.Restore != "add" {
				t.Fatalf("計画: %v %q", err, plan.Restore)
			}
			if _, err := plan.addWorktree(); err != nil {
				t.Errorf("戻せない: %v", err)
			}
			moved := filepath.Join(p.d, "moved")
			if _, err := os.Stat(moved); err != nil {
				t.Fatal("差し替えが起きていない（検査が何も見ていない）")
			}
			if strings.Contains(p.git("-C", p.outer, "worktree", "list"), p.wt) {
				t.Error("外側の repo に worktree を作った")
			}
			if !strings.Contains(p.git("-C", p.outer, "worktree", "list"), gone) {
				t.Error("外側の repo の worktree の印を掃いた")
			}
			if !strings.Contains(p.git("--git-dir", moved, "worktree", "list"), p.wt) {
				t.Error("確かめた clone に worktree を作っていない")
			}
		})
	}
}

// impact の git は、どの subcommand の直前に .git が替わっても、外側の repo を取り直さず、確かめた clone で読む。
func TestImpactGitPinsClone(t *testing.T) {
	for _, at := range []string{"fetch", "cat-file", "rev-parse", "merge-base", "diff"} {
		t.Run(at, func(t *testing.T) {
			p := newPinned(t)
			p.place("clone")
			p.git("-C", p.app, "checkout", "-q", "-b", pinnedBranch)
			if err := os.WriteFile(filepath.Join(p.app, "mine.txt"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			p.git("-C", p.app, "add", "-A")
			p.git("-C", p.app, "commit", "-q", "-m", "mine") // clone にだけある commit
			p.git("-C", p.origin, "commit", "-q", "--allow-empty", "-m", "merged")
			sha := p.git("-C", p.origin, "rev-parse", "HEAD")
			gd := openClone(t, p.app)
			// impact の頭（取り直しとマージの commit の確かめ）
			head := func() {
				if _, err := gitAt(gd, "fetch", "--quiet", "origin"); err != nil {
					t.Error(err)
				}
			}
			if at == "fetch" || at == "cat-file" {
				p.script("gh", "#!/bin/sh\ncase \"$*\" in *mergeCommit*) echo '{\"state\":\"MERGED\",\"mergeCommit\":{\"oid\":\""+sha+"\"}}' ;; *) exit 1 ;; esac\n")
				if err := os.WriteFile(p.c.reportPath(), []byte(`{"commit": "`+p.tip+`", "pr": "https://github.com/example/app/pull/7"}`), 0o644); err != nil {
					t.Fatal(err)
				}
				p.swapAt(at)
				// PR のファイルの一覧（偽の gh は答えない）まで進めば、確かめた clone でマージの commit を読めている
				if err := p.c.impact(io.Discard); err == nil || !strings.Contains(err.Error(), "PR のファイルの一覧が読めない") {
					t.Errorf("確かめた clone で読んでいない: %v", err)
				}
			} else {
				head()
				p.swapAt(at)
				it := p.c.impactOf(ledger.Issue{"id": "T-0002", "status": "doing", "branch": pinnedBranch}, gd, sha, []string{"mine.txt"}, "")
				if it.Error != "" || len(it.Overlap) != 1 {
					t.Errorf("確かめた clone で読んでいない: %+v", it)
				}
			}
			if _, err := os.Stat(filepath.Join(p.d, "moved")); err != nil {
				t.Fatal("差し替えが起きていない（検査が何も見ていない）")
			}
			if p.has(p.outer, sha) {
				t.Error("外側の repo を取り直した")
			}
		})
	}
}

// squash でマージされた PR の branch を消す手（update-ref -d）と、前の回のレビュアーの worktree を消す手も、確かめた clone で打つ。
func TestFinishSquashPinsClone(t *testing.T) {
	for _, at := range []string{"list", "merge-base", "rev-parse", "update-ref", "remove"} {
		t.Run(at, func(t *testing.T) {
			p := newPinned(t)
			p.place("clone")
			p.git("-C", p.app, "worktree", "add", "-q", "-b", pinnedBranch, p.wt)
			p.git("-C", p.wt, "commit", "-q", "--allow-empty", "-m", "mine") // main に入っていない commit
			tip := p.git("-C", p.wt, "rev-parse", "HEAD")
			p.git("-C", p.outer, "fetch", "-q", p.app, tip) // 外側の repo も同じ branch を持つ（辿ると消せる形）
			p.git("-C", p.outer, "branch", pinnedBranch, tip)
			old := p.wt + "-r1"
			if at == "remove" {
				// 前の回のレビュアーの worktree（外側の repo のもの）。確かめた clone の一覧に無いので触らない。課題の worktree は無くなっている
				p.git("-C", p.app, "worktree", "remove", p.wt)
				p.git("-C", p.app, "worktree", "add", "-q", "--detach", old, tip)
			}
			p.script("gh", "#!/bin/sh\ncase \"$*\" in *headRefOid*) echo '{\"state\":\"MERGED\",\"headRefOid\":\""+tip+"\"}' ;; *) exit 1 ;; esac\n")
			if err := os.WriteFile(p.c.reportPath(), []byte(`{"commit": "`+tip+`", "pr": "https://github.com/example/app/pull/7"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			p.swapAt(at)
			err := p.c.finishAfter(io.Discard, true)
			moved := filepath.Join(p.d, "moved")
			if _, err := os.Stat(moved); err != nil {
				t.Fatal("差し替えが起きていない（検査が何も見ていない）")
			}
			if !p.has(p.outer, "refs/heads/"+pinnedBranch) {
				t.Error("外側の repo の branch を消した")
			}
			// worktree を消す前の差し替えでは、worktree の .git が指すパスが変わるので、git が断って止まってよい
			if err == nil && at != "remove" && exec.Command(p.real, "--git-dir", moved, "rev-parse", "--verify", "-q", "refs/heads/"+pinnedBranch).Run() == nil {
				t.Error("片付けたのに、確かめた clone の branch が残った")
			}
			if err != nil && (at == "merge-base" || at == "update-ref") {
				t.Errorf("finish: %v", err)
			}
		})
	}
}

// 片付けは、clone を確かめるまで kanban に書かない（前の head の gate の問いも閉じない）。
func TestFinishChecksCloneBeforeClosingQuestions(t *testing.T) {
	p := newPinned(t)
	p.place("repo でないフォルダ")
	dir := filepath.Join(p.c.l.Library(p.c.id), "gate")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, p.tip+".json"), []byte(`{"head": "`+p.tip+`", "at": "2026-01-01T00:00:00Z", "decision": "approve", "merged": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if p.c.mergedGateHead() != p.tip {
		t.Fatal("前提: マージした gate の記録と読まない")
	}
	if err := p.c.finish(io.Discard); err == nil {
		t.Error("repo でない clone で片付けた")
	}
	if b, _ := os.ReadFile(p.log); strings.Contains(string(b), "kanban questions") {
		t.Errorf("clone を確かめる前に gate の問いを閉じにいった:\n%s", b)
	}
}

// worktree も branch も無い課題（起動の前にやめた課題）は、clone が読めなくても片付ける。clone で片付けるものが無い。
func TestFinishNothingToClean(t *testing.T) {
	for _, shape := range brokenPlaces {
		t.Run(shape, func(t *testing.T) {
			p := newPinned(t)
			p.place(shape)
			delete(p.c.issue, "worktree")
			delete(p.c.issue, "branch")
			if err := p.c.finish(io.Discard); err != nil {
				t.Error(err)
			}
		})
	}
}

// レビュアーの課題の片付けで clone が別の repo の clone に入れ替わっていても、レビュアーの worktree がもう無ければ、その repo の
// branch も worktree も消さずに終える。
func TestFinishReviewerOtherClone(t *testing.T) {
	p := newPinned(t)
	p.place("clone")
	keep := filepath.Join(p.d, "keep")
	p.git("-C", p.app, "worktree", "add", "-q", "-b", pinnedBranch, keep)
	p.c.issue["profile"], p.c.issue["parent"], p.c.issue["worktree"] = "claude-review", "T-0000", spawn.WorktreePath(p.app, "x", "T-0000")+"-r1"
	delete(p.c.issue, "branch")
	if err := p.c.finish(io.Discard); err != nil {
		t.Error(err)
	}
	if !p.has(p.app, "refs/heads/"+pinnedBranch) || !strings.Contains(p.git("-C", p.app, "worktree", "list"), keep) {
		t.Error("入れ替わった clone の branch か worktree を消した")
	}
}

// main に入っていない branch は、入ったかを読む直前に .git が替わり、外側の repo では同じ名前の branch が main に入っていても、消さない。
func TestFinishKeepsUnmergedBranch(t *testing.T) {
	p := newPinned(t)
	p.place("clone")
	p.git("-C", p.app, "worktree", "add", "-q", "-b", pinnedBranch, p.wt)
	p.git("-C", p.wt, "commit", "-q", "--allow-empty", "-m", "mine")
	p.git("-C", p.outer, "branch", pinnedBranch) // main と同じ commit
	p.swapAt("merge-base")
	if err := p.c.finish(io.Discard); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(p.d, "moved")
	if exec.Command(p.real, "--git-dir", moved, "rev-parse", "--verify", "-q", "refs/heads/"+pinnedBranch).Run() != nil {
		t.Error("差し替えが起きていないか、main に入っていない branch を消した")
	}
}

// 担当の worktree の状態の読みは、継いだ fd を閉じて git を子に打つ clean filter（required）でも通る。worktree の読みは fd で名指さず
// git -C で打つ。
func TestFinishReadsWorktreeWithFilter(t *testing.T) {
	p := newPinned(t)
	p.place("clone")
	p.git("-C", p.app, "worktree", "add", "-q", "-b", pinnedBranch, p.wt)
	ran := filepath.Join(p.d, "ran")
	p.git("-C", p.app, "config", "filter.f.clean", "exec 3<&- 4<&-; touch '"+ran+"'; test \"$(git config --get core.bare)\" = false && cat")
	p.git("-C", p.app, "config", "filter.f.required", "true")
	for name, body := range map[string]string{".gitattributes": "a.txt filter=f\n", "a.txt": "a\n"} {
		if err := os.WriteFile(filepath.Join(p.wt, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p.git("-C", p.wt, "add", "-A")
	p.git("-C", p.wt, "commit", "-q", "-m", "filter")
	old := time.Unix(1, 0) // 時刻だけを変え、status に filter を通させる
	if err := os.Chtimes(filepath.Join(p.wt, "a.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ran); err != nil {
		t.Fatal(err)
	}
	if err := p.c.finish(io.Discard); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(ran); err != nil {
		t.Error("filter が走っていない（検査が何も見ていない）")
	}
}
