package digest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// checkout の置き場が repo でなく、外側（GHQ_ROOT を囲む所）が origin を持つ repo のとき、repoDecisions は外側の repo の
// origin を checkout のものとして読まず、remote get-url で誤りを返す。読むと、外側の repo の origin の決定の行を集める道へ進む。
// 置き場が外側の repo の中の、repo でないフォルダを指す symlink の形も見る。
func TestDecisionsSkipOuterRepo(t *testing.T) {
	for _, shape := range []string{"repo でないフォルダ", "外側の repo の中を指す symlink"} {
		t.Run(shape, func(t *testing.T) {
			g := newGitRepo(t, map[string]string{"docs/a.md": "## 決めたこと\n1. **外側。**（Chief Engineer が決めた）\n"})
			outer := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(g.local)))) // <base>/ghq/github.com/example/sample-site の <base>
			g.git(outer, "init", "-q", "-b", "main")
			g.git(outer, "remote", "add", "origin", g.origin)
			if err := os.RemoveAll(g.local); err != nil {
				t.Fatal(err)
			}
			switch shape {
			case "repo でないフォルダ":
				if err := os.Mkdir(g.local, 0o755); err != nil {
					t.Fatal(err)
				}
			case "外側の repo の中を指す symlink":
				plain := filepath.Join(outer, "plain")
				if err := os.Mkdir(plain, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(plain, g.local); err != nil {
					t.Fatal(err)
				}
			}
			got, _, err := repoDecisions(docRepo, "", time.Time{}, now.AddDate(1, 0, 0))
			if err == nil || !strings.HasPrefix(err.Error(), "git remote:") || strings.Contains(err.Error(), g.origin) {
				t.Errorf("repo でない checkout で外側の repo の origin を読んだ: %+v %v", got, err)
			}
		})
	}
}
