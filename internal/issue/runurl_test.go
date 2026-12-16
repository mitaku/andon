package issue

import (
	"strings"
	"testing"
)

// 同じ repo に active な CI の信号があっても、信号でない課題の依頼書が過去の run の URL を書いただけなら、今までどおり足す。
// 断るのは、信号の今の url か key を指す依頼書だけ。
func TestCreateNonSignalRunURL(t *testing.T) {
	f := newCreate(t)
	writeSignals(t)
	for _, c := range []struct{ name, brief string }{
		{"run", "# 揺れを調べる\n証拠: https://github.com/example/sample-site/actions/runs/99\n"},
		{"job", "# 揺れを調べる\n証拠: https://github.com/example/sample-site/actions/runs/99/job/3\n"},
		{"paren", "# 揺れを調べる\n証拠（https://github.com/example/sample-site/actions/runs/7）\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rc, _, errs := f.createBrief(c.brief, "Investigate flaky CI", "--profile", "claude", "review=off")
			if rc != 0 || errs != "" || !strings.Contains(f.logged(), "kanban add") || strings.Contains(f.logged(), "links=") {
				t.Errorf("rc=%d err=%q %s", rc, errs, f.logged())
			}
		})
	}
}
