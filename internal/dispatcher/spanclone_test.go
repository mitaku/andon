package dispatcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// outerRepo は、外側の repo（前の回の commit prev と、その子の head を持ち、head の detached worktree wt を切ってある）と、
// その中の repo でない置き場 plain・plain を指す symlink link を作る。GHQ_ROOT は外側の repo の中で、置き場は example/<名前>。
func outerRepo(t *testing.T) (outer, prev, head, wt string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outer, wt = filepath.Join(d, "outer"), filepath.Join(d, "wt")
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", outer, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.MkdirAll(filepath.Join(outer, "example", "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("plain", filepath.Join(outer, "example", "link")); err != nil {
		t.Fatal(err)
	}
	g("init", "-q", "-b", "main")
	g("commit", "-q", "--allow-empty", "-m", "a")
	prev = g("rev-parse", "HEAD")
	g("commit", "-q", "--allow-empty", "-m", "b")
	head = g("rev-parse", "HEAD")
	g("worktree", "add", "-q", "--detach", wt, head)
	t.Setenv("GHQ_ROOT", outer)
	return outer, prev, head, wt
}

// 再レビューの範囲は、clone の置き場が repo でない（外側の repo の中のフォルダ・それを指す symlink）とき、外側の repo を読んで
// 決めない。確かめられない（Unknown）とし、外側の repo に commit も取らない。
func TestReviewSpanStaysInClone(t *testing.T) {
	outer, prev, head, _ := outerRepo(t)
	// 外側の repo を辿れば「祖先」と答える入力であること
	if sp := reviewSpan(outer, "", "", prev, head, "", ""); sp != (span{}) {
		t.Fatalf("入力が外側の repo で祖先にならない: %+v", sp)
	}
	other := filepath.Join(t.TempDir(), "other")
	for _, args := range [][]string{{"init", "-q", other}, {"-C", other, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "far"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	out, err := exec.Command("git", "-C", other, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	far := strings.TrimSpace(string(out))
	for _, name := range []string{"plain", "link"} {
		dir := filepath.Join(outer, "example", name)
		// 確かめられないわけ（Why）を返す（呼び手がログに出す）
		if sp := reviewSpan(dir, "", "", prev, head, "", ""); !sp.Unknown || sp.Rebased || !strings.Contains(sp.Why, dir) {
			t.Errorf("%s: 外側の repo を読んで範囲を決めたか、わけが無い: %+v", name, sp)
		}
		if sp := reviewSpan(dir, other, "", far, head, "", ""); !sp.Unknown || sp.Rebased {
			t.Errorf("%s: 範囲 = %+v", name, sp)
		}
		if exec.Command("git", "-C", outer, "cat-file", "-e", far).Run() == nil {
			t.Fatalf("%s: 外側の repo に前の回の commit を取った", name)
		}
	}
}

// レビュアーの detached worktree の引き継ぎも、置き場が repo でないとき、外側の repo の worktree の一覧を読まない。
func TestDetachedAtStaysInClone(t *testing.T) {
	outer, _, head, wt := outerRepo(t)
	t.Setenv("GHQ_ROOT", filepath.Dir(outer))
	if ok, err := detachedAt("outer", wt, head); !ok || err != nil {
		t.Fatal("入力が外側の repo で detached worktree にならない")
	}
	t.Setenv("GHQ_ROOT", outer)
	for _, name := range []string{"plain", "link"} {
		if ok, err := detachedAt("example/"+name, wt, head); ok || err == nil {
			t.Errorf("%s: 外側の repo の worktree を引き継いだか、読めないわけを返さない: %v %v", name, ok, err)
		}
	}
}
