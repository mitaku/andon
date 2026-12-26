package gate

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"andon/internal/spawn"
)

func TestParseNumstat(t *testing.T) {
	in := "3\t1\tdocs/a.md\x00-\t-\timg/b.png\x002\t0\t\x00old/c.go\x00new/c.go\x00"
	want := []File{{Path: "docs/a.md", Additions: 3, Deletions: 1}, {Path: "img/b.png"}, {Path: "new/c.go", PreviousPath: "old/c.go", Additions: 2}}
	got, err := ParseNumstat([]byte(in))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v %v, want %v", got, err, want)
	}
	if got, err := ParseNumstat(nil); err != nil || len(got) != 0 {
		t.Errorf("空: %v %v", got, err)
	}
	for _, bad := range []string{"x\t1\ta\x00", "1\t1\x00", "1\t1\t\x00old\x00"} {
		if _, err := ParseNumstat([]byte(bad)); err == nil {
			t.Errorf("%q を読めないと言わない", bad)
		}
	}
}

// worktree の .git が消えてフォルダだけが残っていれば、LocalDiff は外側の repo の差分を数えずに誤りを返す。分かれ目を名指す形も見る。
func TestLocalDiffStaysInWorktree(t *testing.T) {
	r := newCarryRepo(t)
	base := r.git(r.wt, "rev-parse", "refs/remotes/origin/main")
	plain := filepath.Join(r.wt, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"", base} {
		if files, _, err := LocalDiff(r.wt, from, r.report); err != nil || len(files) != 1 {
			t.Fatalf("前提: 外側の repo では差分を数えられる入力でない（base %q）: %+v %v", from, files, err)
		}
		if files, _, err := LocalDiff(plain, from, r.report); err == nil {
			t.Errorf("外側の repo の差分を数えた（base %q）: %+v", from, files)
		}
	}
}

// 浅い clone は途中の親を持たず、git は祖先の分かれ目も「祖先でない」と答える。LocalDiff は「祖先でない」と言わず、確かめられないと返す。
// 途中の親が在れば浅い clone でも数え、浅くない clone の祖先でない分かれ目は、今までどおり「祖先でない」と断る。
func TestLocalDiffShallowClone(t *testing.T) {
	r := newCarryRepo(t)
	base := r.git(r.wt, "rev-parse", "refs/remotes/origin/main")
	shallow, two := filepath.Join(t.TempDir(), "shallow"), filepath.Join(t.TempDir(), "two")
	r.git(r.wt, "clone", "-q", "--depth", "1", "--branch", "pr", "file://"+r.origin, shallow)
	r.git(shallow, "fetch", "-q", "--depth", "1", "origin", base)
	if _, _, err := LocalDiff(shallow, base, r.report); !errors.Is(err, spawn.ErrUnsure) || strings.Contains(err.Error(), "の祖先でない") || !strings.Contains(err.Error(), "浅い clone") {
		t.Errorf("浅い clone の祖先の分かれ目: %v", err)
	}
	// 積んでいない課題（分かれ目を既定の branch から引く）も、浅いことを理由に言う
	r.git(shallow, "update-ref", "refs/remotes/origin/main", base)
	r.git(shallow, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	if _, _, err := LocalDiff(shallow, "", r.report); !errors.Is(err, spawn.ErrUnsure) || !strings.Contains(err.Error(), "浅い clone") {
		t.Errorf("浅い clone の、積んでいない課題: %v", err)
	}
	r.git(r.wt, "clone", "-q", "--depth", "2", "--branch", "pr", "file://"+r.origin, two)
	if files, _, err := LocalDiff(two, base, r.report); err != nil || len(files) != 1 {
		t.Errorf("間の親の在る浅い clone: %+v %v", files, err)
	}
	if _, _, err := LocalDiff(r.wt, r.report, base); err == nil || errors.Is(err, spawn.ErrUnsure) || !strings.Contains(err.Error(), "の祖先でない") {
		t.Errorf("浅くない clone の祖先でない分かれ目: %v", err)
	}
}

// 積んだ課題の差分も、浅い clone では「祖先でない（stacked_base と PR が食い違う）」と言わず、確かめられないと返す（判定しないのは同じ）。
func TestStackedDiffShallowClone(t *testing.T) {
	_, head := outerRepo(t, "本物の clone")
	r := &carryRepo{t: t}
	clone := filepath.Join(os.Getenv("GHQ_ROOT"), "github.com", "example", "app")
	if _, _, err := StackedDiff("github.com/example/app", head, head); err != nil {
		t.Fatalf("前提: head を取れない: %v", err)
	}
	base := head
	head = r.git(clone, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit-tree", "-p", base, "-m", "next", base+"^{tree}")
	r.git(clone, "push", "-q", "https://github.com/example/app", head+":refs/heads/next")
	if _, _, err := StackedDiff("github.com/example/app", base, head); err != nil {
		t.Fatalf("前提: 浅くない clone で数えられない: %v", err)
	}
	if err := os.WriteFile(filepath.Join(clone, ".git", "shallow"), []byte(head+"\n"), 0o644); err != nil { // head から先の親を持たない浅い clone
		t.Fatal(err)
	}
	if _, _, err := StackedDiff("github.com/example/app", base, head); !errors.Is(err, spawn.ErrUnsure) || strings.Contains(err.Error(), "食い違う") {
		t.Errorf("浅い clone の祖先の分かれ目: %v", err)
	}
}
