package prartifact

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"andon/internal/ledger/ledgertest"
)

// 手で打つ publish も、課題が review か done で、いちばん新しい gate の記録が approve か needs_human のときだけ出す
// （ADR-0085 決めたこと 5・contract.md §32 の「出す課題」）。手で越えてよいのは 24 時間の線と、出し終えた head の線だけ。
// --dry-run も同じ線で断る（出さない課題の本文を、出すものとして見せない）。
func TestManualPublishRefuses(t *testing.T) {
	cases := []struct {
		name, status, decision string
		want                   int
	}{
		{"doing-fix", "doing", "fix", exitNo},
		{"review-fix", "review", "fix", exitNo},
		{"review-wait", "review", "wait", exitNo},
		{"todo-approve", "todo", "approve", exitNo},
		{"done-behind", "done", "behind", exitNo},
		{"review-approve", "review", "approve", 0},
		{"done-needs-human-old", "done", "needs_human", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root, id := manualIssue(t, c.status)
			lib := filepath.Join(root, "kanban", "issues", id, "library")
			at := time.Now().UTC()
			if strings.HasSuffix(c.name, "-old") {
				at = at.Add(-48 * time.Hour) // 手で打てば 24 時間より前の判定でも出し直す
			}
			head := strings.Repeat("a", 40)
			writeJSON(t, filepath.Join(lib, "gate", head+".json"), map[string]any{
				"at": at.Format(time.RFC3339), "id": id, "pr": "https://github.com/example/app/pull/7", "head": head, "decision": c.decision, "reasons": []string{},
			})
			writeJSON(t, filepath.Join(lib, "report.json"), map[string]any{
				"commit": head, "pr": "https://github.com/example/app/pull/7",
				"acceptance": []map[string]any{{"id": "1", "result": "pass", "evidence": "go test ./..."}},
			})
			var out, errb bytes.Buffer
			if got := Main([]string{id, "--dry-run"}, nil, &out, &errb); got != c.want {
				t.Errorf("状態 %s・判定 %s の --dry-run が %d（want %d）: %s%s", c.status, c.decision, got, c.want, out.String(), errb.String())
			}
		})
	}
}

// manualIssue は一時の kanban（KANBAN_ROOT はプロジェクトの置き場 root）に、repo のある課題を状態 status で 1 つ作る。
func manualIssue(t *testing.T, status string) (string, string) {
	t.Helper()
	kb := ledgertest.Kanban(t)
	tmp := t.TempDir()
	root := filepath.Join(tmp, "projects", "demo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", kb+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("ANDON_WORKSPACE", tmp)
	t.Setenv("KANBAN_ROOT", root)
	t.Setenv("HC_TERMINAL_ID", "t5")
	run := func(args ...string) string {
		cmd := exec.Command("kanban", args...)
		cmd.Dir = root
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("kanban %v: %v: %s", args, err, b)
		}
		return strings.TrimSpace(string(b))
	}
	run("init", "--prefix", "S", "--repo", "github.com/example/app")
	run("config", "set", "chief_of_staff=t5")
	id := run("add", "出す課題", "--repo", "github.com/example/app")
	switch status {
	case "doing":
		run("start", id)
	case "review":
		run("start", id)
		run("review", id)
	case "done":
		run("start", id)
		run("review", id)
		run("done", id, "--force")
	}
	return root, id
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
