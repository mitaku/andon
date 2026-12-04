package ledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/contract"
	"andon/internal/ledger/ledgertest"
)

// Questions は、問いの置き場を読めない課題（kanban show --json の questionsBroken）を問い 0 件と読まず、課題と理由を言って断る。
// オーナーの課題を足す道（NewOwnerQuestion）も、同じタイトルの課題の問いを読めなければ、kanban に何も書かずに断る
// （0 件と読むと、その課題に印を書いてから kanban ask に断られ、途中で止まる）。
func TestQuestionsRefusesUnreadableQuestions(t *testing.T) {
	t.Setenv("PATH", ledgertest.Kanban(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HC_TERMINAL_ID", "t5")
	root := filepath.Join(t.TempDir(), "sample-site")
	l := At(root)
	run := func(t *testing.T, stdin string, args ...string) string {
		t.Helper()
		out, err := l.Run(stdin, args...)
		if err != nil {
			t.Fatalf("kanban %s: %v", strings.Join(args, " "), err)
		}
		return out
	}
	run(t, "", "init", "--root", root, "--prefix", "T")
	run(t, "", "config", "set", "chief_of_staff=t5")
	q, err := contract.ParseQuestion([]byte(`{"kind":"users","question":"どちらの画面にするか","options":[{"label":"一覧","pick":true},{"label":"表"}],"facts":["docs/a.md"],"from":"chief-of-staff"}`))
	if err != nil {
		t.Fatal(err)
	}

	// 読める問いの数は数える（断る確かめが、いつも断る形になっていないこと）
	ok := run(t, "", "add", "問いを持つ課題")
	run(t, "どちらにするか\n", "ask", ok, "-", "--kind", "users")
	if n, err := l.Questions(ok); err != nil || n != 1 {
		t.Fatalf("読める問いを 1 件と数えない: %d %v", n, err)
	}

	for _, c := range []struct {
		name, file, why string
	}{
		{"リストでない", "key: value\n", "is not a list"},
		{"YAML として読めない", "- [unclosed\n", "questions.yaml"},
		// kanban show --json は読めた問いを questions に出したまま、mapping でない要素を questionsBroken に名指す。読めた 1 件と数えない
		{"mapping でない要素がある", "- n: 1\n  text: どちらにするか\n  kind: users\n  status: open\n- just a string\n", "entry 2 is not a mapping"},
	} {
		t.Run(c.name, func(t *testing.T) {
			id := run(t, "", "add", "--", ownerTitle(q))
			if err := os.WriteFile(filepath.Join(l.Dir, "issues", id, "questions.yaml"), []byte(c.file), 0o644); err != nil {
				t.Fatal(err)
			}
			n, err := l.Questions(id)
			if err == nil {
				t.Fatalf("問いを読めない課題 %s を %d 件と数えた", id, n)
			}
			if !strings.Contains(err.Error(), "課題 "+id+" の問いを読めない") || !strings.Contains(err.Error(), c.why) {
				t.Errorf("断りが課題と理由を言わない: %v", err)
			}
			before, err := os.ReadFile(filepath.Join(l.Dir, "log.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			if newID, _, err := l.NewOwnerQuestion(q, "", nil, Mark{Later: "急がない"}); err == nil || newID != "" || !strings.Contains(err.Error(), "課題 "+id+" の問いを読めない") {
				t.Errorf("同じタイトルの課題 %s の問いを読めないのに、NewOwnerQuestion が断らない: %q %v", id, newID, err)
			}
			after, err := os.ReadFile(filepath.Join(l.Dir, "log.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Errorf("断った NewOwnerQuestion が kanban に書いた:\n%s", strings.TrimPrefix(string(after), string(before)))
			}
			// 次の場合の課題と取り違えないよう片付ける（読めない問いを持つので --force で閉じる）
			run(t, "", "done", id, "--force")
		})
	}
}
