package retro_test

import (
	"testing"

	"andon/internal/launch"
	"andon/internal/ledger"
	"andon/internal/retro"
)

// TestRoleOf は、retro が起動の記録の役を launch.RoleOf と同じに決め、回を持つ番号だけをレビュアーに上げることを見る。
func TestRoleOf(t *testing.T) {
	for _, c := range []struct{ id, profile, want string }{
		{"A-0001", "claude-medium", launch.RoleWorker},
		{"A-0001", "codex-review", launch.RoleReviewer},
		{"A-0001", "chief-engineer", launch.RoleChiefEngineer},
		{"A-0001-r1", "claude-medium", launch.RoleReviewer},
		{"A-0001-r1", "codex-review", launch.RoleReviewer},
		{"A-0001-r1", "chief-engineer", launch.RoleChiefEngineer},
	} {
		if got := retro.RoleOf(c.id, c.profile); got != c.want {
			t.Errorf("roleOf(%s, %s) = %s, want %s", c.id, c.profile, got, c.want)
		}
		if _, _, round := ledger.SplitRound(c.id); !round {
			if got := launch.RoleOf(c.profile); got != c.want {
				t.Errorf("launch.RoleOf(%s) = %s, retro は %s", c.profile, got, c.want)
			}
		}
	}
}
