package issue

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/gate"
	"andon/internal/ledger"
)

func TestBriefRefs(t *testing.T) {
	brief := "入力（正）: docs/dispatcher.md の §7 と ADR-0006。skill は chief-of-staff/SKILL.md"
	files := []string{"docs/dispatcher.md", "package/skills/chief-of-staff/SKILL.md", "package/skills/worker/SKILL.md", "internal/issue/issue.go"}
	want := []string{"docs/dispatcher.md", "package/skills/chief-of-staff/SKILL.md", "package/skills/worker/SKILL.md"}
	if got := BriefRefs(brief, files); !reflect.DeepEqual(got, want) {
		t.Errorf("BriefRefs = %v, want %v", got, want)
	}
	if got := BriefRefs("", files); len(got) != 0 || got == nil {
		t.Errorf("空の依頼書で %v", got)
	}
}

// TestPRPaths は、files[] が PR の一覧の path と rename の元の両方を、並べて重ねずに持つことを見る。
func TestPRPaths(t *testing.T) {
	for _, x := range []struct {
		name string
		in   []gate.File
		want []string
	}{
		{"空", nil, []string{}},
		{"rename の元も入れる", []gate.File{{Path: "b.md"}, {Path: "new.md", PreviousPath: "old.md"}}, []string{"b.md", "new.md", "old.md"}},
		{"rename の元が別の行の path と同じなら1つ", []gate.File{{Path: "a.md"}, {Path: "c.md", PreviousPath: "a.md"}}, []string{"a.md", "c.md"}},
		{"元と先が同じなら1つ", []gate.File{{Path: "a.md", PreviousPath: "a.md"}}, []string{"a.md"}},
	} {
		if got := PRPaths(x.in); got == nil || !reflect.DeepEqual(got, x.want) {
			t.Errorf("%s: PRPaths = %v, want %v", x.name, got, x.want)
		}
	}
}

func TestIntersect(t *testing.T) {
	got := Intersect([]string{"b", "a", "b", "c"}, []string{"c", "b", "x"})
	if !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Errorf("Intersect = %v", got)
	}
}

// TestImpactChecksMoved は、検査の置き場だけを変えた PR のマージで、それを含まない review・doing の課題を影響ありにせず、
// 出力に checks_moved を書かないことを本物の git で見る（ADR-0086 決めたこと 3。gate は古い base を差し戻しの理由にしない）。
func TestImpactChecksMoved(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("ANDON_WORKSPACE", tmp)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "a")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "a@example.com")
	}
	repo := filepath.Join(tmp, "repo")
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, body string) {
		p := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "init", "-q", "-b", "main", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}

	write("tests/x.sh", "a\n")
	write("doc.md", "a\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "old")
	write("mine.md", "old\n")
	run("add", "-A")
	run("commit", "-q", "-m", "old")
	run("checkout", "-q", "main")
	write("tests/x.sh", "b\n")
	write(".github/workflows/go.yml", "b\n")
	run("add", "-A")
	run("commit", "-q", "-m", "検査の置き場だけを変える")
	sha := run("rev-parse", "HEAD")
	run("checkout", "-q", "--detach")

	c := &ctx{l: &ledger.Ledger{Dir: filepath.Join(tmp, "kanban")}}
	merged := []string{"tests/x.sh", ".github/workflows/go.yml"}
	for _, status := range []string{"review", "doing"} {
		it := c.impactOf(ledger.Issue{"id": "A-2", "title": "A-2", "status": status, "branch": "old"}, openClone(t, repo), sha, merged, "")
		if it.Error != "" || it.Contains || it.Conflict || len(it.Overlap) != 0 || len(it.BriefRefs) != 0 {
			t.Fatalf("%s の課題の事実が違う（見たいものを見ていない）: %+v", status, it)
		}
		if it.Affected("") {
			t.Errorf("%s の課題が、検査の置き場だけを変えたマージで影響ありになった: %+v", status, it)
		}
		var m map[string]any
		if err := json.Unmarshal(contract.Marshal(it), &m); err != nil || m["issue"] != "A-2" {
			t.Fatalf("出力が読めない: %v %v", m, err)
		}
		if _, ok := m["checks_moved"]; ok {
			t.Errorf("出力に checks_moved がある: %v", m)
		}
	}
}
