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

// clone の置き場が別の repo の正しい clone に入れ替わっていれば、再レビューの範囲の読みもレビュアーの worktree を切る手も、その repo に
// commit を取らない。範囲はわけを添えて「確かめられない」か、base を空のまま返し、worktree は作らない。
func TestReviewerGitRefusesOtherRepo(t *testing.T) {
	other, prev, head, _ := outerRepo(t) // 別の repo の clone に当たる（prev・head は持つ）
	d := t.TempDir()
	t.Setenv("ANDON_WORKSPACE", filepath.Join(d, "ws"))
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin := filepath.Join(d, "origin")
	g("init", "-q", "-b", "main", origin)
	g("-C", origin, "commit", "-q", "--allow-empty", "-m", "far")
	far := g("-C", origin, "rev-parse", "HEAD")
	g("-C", other, "remote", "add", "origin", filepath.Join(d, "other-origin"))
	g("-C", other, "checkout", "-q", "--orphan", "side")
	g("-C", other, "commit", "-q", "--allow-empty", "-m", "side")
	side := g("-C", other, "rev-parse", "HEAD")

	bin := filepath.Join(d, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\necho "+far+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	fetched := func() bool { return exec.Command("git", "-C", other, "cat-file", "-e", far).Run() == nil }

	if sp := reviewSpan(other, origin, "", far, head, "", ""); !sp.Unknown || !strings.Contains(sp.Why, "の clone でない") || fetched() {
		t.Errorf("前の回の commit: 範囲 = %+v、取った = %v", sp, fetched())
	}
	if sp := reviewSpan(other, origin, "", side, head, "", ""); !sp.Rebased || sp.Old != "" || !strings.Contains(sp.Why, "の clone でない") || fetched() {
		t.Errorf("PR の base: 範囲 = %+v、取った = %v", sp, fetched())
	}
	wt := filepath.Join(d, "ws", ".worktrees", "app", "demo-D-1-r1")
	if err := addReviewerWorktree(other, origin, wt, far); err == nil || !strings.Contains(err.Error(), "の clone でない") || fetched() {
		t.Errorf("worktree: %v、取った = %v", err, fetched())
	}
	if _, err := os.Stat(wt); err == nil {
		t.Error("別の repo の clone から worktree を切った")
	}
	// 手元に在る commit どうしの祖先の関係は、取らずに読める
	if sp := reviewSpan(other, origin, "", prev, head, "", ""); sp != (span{}) {
		t.Errorf("手元の commit の範囲 = %+v", sp)
	}
	// 対照: 同じ clone でも、remote が url を指せば取る
	g("-C", other, "remote", "set-url", "origin", origin)
	if sp := reviewSpan(other, origin, "", far, head, "", ""); !sp.Rebased || !fetched() {
		t.Errorf("正しい clone で取らない: %+v", sp)
	}
}

// 浅い clone は途中の親を持たず、git は祖先の commit も「祖先でない」と答える。再レビューの範囲は、rebase をまたいだと言わず
// 「確かめられない」にする。途中の親が在れば、浅い clone でも祖先と読む。
func TestReviewSpanShallowClone(t *testing.T) {
	outer, prev, head, _ := outerRepo(t)
	d := t.TempDir()
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	bin := filepath.Join(d, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\necho "+prev+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	url, dir := "file://"+outer, filepath.Join(d, "shallow")
	g("clone", "-q", "--depth", "1", url, dir)
	g("-C", dir, "fetch", "-q", "--depth", "1", "origin", prev)
	if exec.Command("git", "-C", dir, "merge-base", "--is-ancestor", prev, head).Run() == nil {
		t.Fatal("前提: 浅い clone が祖先と答えた")
	}
	sp := reviewSpan(dir, url, "", prev, head, "", "")
	if !sp.Unknown || sp.Rebased || !strings.Contains(sp.Why, "浅い clone") {
		t.Errorf("浅い clone の範囲 = %+v", sp)
	}
	if b := reReviewRange(prev, head, "`gh pr diff`", sp); strings.Contains(b, "これは今の commit の祖先でない") || !strings.Contains(b, "浅い clone") {
		t.Errorf("浅い clone の依頼書の段:\n%s", b)
	}
	// 起点を 2 つとも名指せても、祖先かは分からないまま
	if sp := reviewSpan(dir, url, "", prev, head, prev, prev); !sp.Unknown || sp.Rebased {
		t.Errorf("起点を名指した浅い clone の範囲 = %+v", sp)
	}
	// 対照: 浅いままでも、間の親が在れば祖先。親が揃えば、祖先でない commit は rebase をまたいだと読む
	g("-C", outer, "commit", "-q", "--allow-empty", "-m", "c")
	next := g("-C", outer, "rev-parse", "HEAD")
	g("clone", "-q", "--depth", "2", url, filepath.Join(d, "two"))
	if sp := reviewSpan(filepath.Join(d, "two"), url, "", head, next, "", ""); sp != (span{}) {
		t.Errorf("間の親の在る浅い clone の範囲 = %+v", sp)
	}
	g("-C", dir, "fetch", "-q", "--unshallow", "origin")
	if sp := reviewSpan(dir, url, "", head, prev, "", ""); !sp.Rebased || sp.Unknown {
		t.Errorf("親の揃った clone の範囲 = %+v", sp)
	}
}

// 浅いかを読めなければ「祖先でない」と言わない。答えと浅いかの読みの間に親が揃えば、祖先と読み直す。merge-base まで親の揃った浅い
// clone でも、rebase をまたいだとは言い切らない。
func TestReviewSpanShallowUnsure(t *testing.T) {
	outer, prev, head, _ := outerRepo(t)
	d := t.TempDir()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(real, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	url, dir, bin := "file://"+outer, filepath.Join(d, "shallow"), filepath.Join(d, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// at は、浅いかを読む git の直前に do を打つ偽の git を置く
	at := func(do string) {
		body := "#!/bin/sh\ncase \"$*\" in *--is-shallow-repository*) " + do + " ;; esac\nexec " + real + " \"$@\"\n"
		for name, b := range map[string]string{"git": body, "gh": "#!/bin/sh\nexit 1\n"} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte(b), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	g("clone", "-q", "--depth", "1", url, dir)
	g("-C", dir, "fetch", "-q", "--depth", "1", "origin", prev)
	at("exit 1")
	if sp := reviewSpan(dir, url, "", prev, head, "", ""); !sp.Unknown || sp.Rebased || sp.Why == "" {
		t.Errorf("浅いかを読めないときの範囲 = %+v", sp)
	}
	at("env -u GIT_DIR " + real + " -C " + dir + " fetch -q --unshallow origin")
	if sp := reviewSpan(dir, url, "", prev, head, "", ""); sp != (span{}) {
		t.Errorf("間に親が揃ったときの範囲 = %+v", sp)
	}
	if g("-C", dir, "rev-parse", "--is-shallow-repository") != "false" {
		t.Fatal("前提: 親が揃っていない")
	}
	if sp := reviewSpan(dir, url, "", head, prev, "", ""); !sp.Rebased || sp.Unknown {
		t.Errorf("祖先でない commit の範囲 = %+v", sp)
	}
	// 本当に rebase をまたいだ浅い clone（分かれ目までは在る）
	at(":")
	g("-C", outer, "commit", "-q", "--allow-empty", "-m", "c")
	old := g("-C", outer, "rev-parse", "HEAD")
	g("-C", outer, "commit", "-q", "--allow-empty", "--amend", "-m", "c2")
	now := g("-C", outer, "rev-parse", "HEAD")
	two := filepath.Join(d, "two")
	g("clone", "-q", "--depth", "2", url, two)
	g("-C", two, "fetch", "-q", "--depth", "2", "origin", old)
	if sp := reviewSpan(two, url, "", old, now, "", ""); !sp.Unknown || sp.Rebased {
		t.Errorf("分かれ目までの浅い clone の範囲 = %+v", sp)
	}
}
