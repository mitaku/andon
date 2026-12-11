package measure

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"andon/internal/ledger"
)

// deep は ledger.MaxDepth 段の括弧に入れた値。mapping の値（深さ 2 以上）に置くと上限を超える。
var deep = strings.Repeat("[", ledger.MaxDepth) + "x" + strings.Repeat("]", ledger.MaxDepth)

// 上限より深い issue.yaml は、kanban の CLI と同じに読めないものとして飛ばした記録に出し、数えない。ほかの課題は今までどおり数える。
func TestTooDeepIssueIsUnreadable(t *testing.T) {
	root := fakeLedger(t)
	put(t, filepath.Join(root, "kanban/issues/S-0002/issue.yaml"), "id: S-0002\ntitle: two\nstatus: done\nprofile: deep-secret\ncreated: \"2026-11-02T00:00:00Z\"\nnotes: "+deep+"\n")
	res, err := Measure(opts(root))
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(res)
	if strings.Contains(string(js), "deep-secret") {
		t.Fatalf("深い issue.yaml の中身が出た: %s", js)
	}
	if why := skippedSources(res)["kanban/issues/S-0002/issue.yaml"]; why != "issue.yaml が YAML でない" {
		t.Errorf("飛ばした記録 = %q, want issue.yaml が YAML でない: %+v", why, res.Skipped)
	}
	var got []string
	for _, x := range res.Issues {
		got = append(got, x.Issue)
	}
	if s := strings.Join(got, ","); !strings.Contains(s, "S-0001") || strings.Contains(s, "S-0002") {
		t.Errorf("課題 = %s, want S-0001 だけを数え、S-0002 を数えない", s)
	}
}
