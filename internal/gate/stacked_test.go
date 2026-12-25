package gate

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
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
