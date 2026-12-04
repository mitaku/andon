package dispatcher

import (
	"testing"

	"andon/internal/contract"
)

// オーナーのマージの通知は「<id> merged: <PR>」で始まり、オーナーがマージしたと分かる文に描く（dispatcher.md §2.7）。
func TestHumanMergeLines(t *testing.T) {
	pr, sha := "https://github.com/example/app/pull/7", "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"
	for _, c := range []struct {
		kind   string
		detail contract.Detail
		want   string
	}{
		{"merged", contract.MergedDetail{PR: pr, Sha: sha}, "A-1 merged: " + pr + " をマージして片付けた（9c4e1b0d7a3f）"},
		{"merged", contract.MergedDetail{PR: pr, Sha: sha, By: "person"}, "A-1 merged: " + pr + " はオーナーがマージした（9c4e1b0d7a3f）。gate の問いを閉じて片付けた"},
		{"merged", contract.MergedDetail{PR: pr, Sha: sha, By: "person", Held: "gate の外の問いが開いている: A-1#1"},
			"A-1 merged: " + pr + " はオーナーがマージした（9c4e1b0d7a3f）が、片付けていない: gate の外の問いが開いている: A-1#1"},
		{"closed", contract.ClosedDetail{PR: pr}, "A-1 closed: " + pr + " はマージされずに閉じた。片付けていない"},
	} {
		if got := line(Notification{Issue: "A-1", Kind: c.kind, Detail: c.detail}); got != c.want {
			t.Errorf("%s %v:\n got %q\nwant %q", c.kind, c.detail, got, c.want)
		}
	}
}
