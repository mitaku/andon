package spawn

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// 差し替えの親（git replace）でなく書いてある親をたどり、途中の親が壊れて読めなければ「祖先でない」と言い切らない。
func TestIsAncestorReplacedOrBroken(t *testing.T) {
	outer, g := gitDirFixture(t)
	git := func(args ...string) *exec.Cmd { return exec.Command("git", append([]string{"-C", outer}, args...)...) }
	var c []string
	for range 3 {
		g("-C", outer, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x")
		c = append(c, g("-C", outer, "rev-parse", "HEAD"))
	}
	g("-C", outer, "-c", "user.name=t", "-c", "user.email=t@example.com", "replace", "--graft", c[2])
	if yes, err := IsAncestor(git, c[0], c[2]); !yes || err != nil {
		t.Errorf("差し替えた親: %v %v", yes, err)
	}
	if yes, err := IsAncestor(git, c[2], c[0]); yes || err != nil {
		t.Errorf("祖先でない: %v %v", yes, err)
	}
	if err := os.Remove(filepath.Join(outer, ".git", "objects", c[1][:2], c[1][2:])); err != nil {
		t.Fatal(err)
	}
	if yes, err := IsAncestor(git, c[0], c[2]); yes || !errors.Is(err, ErrUnsure) {
		t.Errorf("途中の親が壊れている: %v %v", yes, err)
	}
}
