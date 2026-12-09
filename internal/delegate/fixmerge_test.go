package delegate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ADR-0075 決めたこと 7: 直しの課題の merge の既定は、プロジェクト全体の委譲に merge があれば auto、無い・信じられなければ person。
func TestFixMerge(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	ws := t.TempDir()
	commit := func(email, body string) {
		t.Helper()
		os.MkdirAll(filepath.Join(ws, "projects", "sample-site"), 0o755)
		os.WriteFile(filepath.Join(ws, ProjectRel("sample-site")), []byte(body), 0o644)
		for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "p"}} {
			c := exec.Command("git", append([]string{"-C", ws}, args...)...)
			c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_COMMITTER_NAME=c", "GIT_COMMITTER_EMAIL=c@example.com",
				"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL="+email)
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
	}
	if out, err := exec.Command("git", "-C", ws, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	os.WriteFile(filepath.Join(ws, "andon.toml"), []byte(`owner = "owner@example.com"`+"\n"), 0o644)
	if got := FixMerge(ws, "sample-site"); got != "person" {
		t.Errorf("project.json が無いのに %q", got)
	}
	noneGrant := `{"id": "d1", "scope": "merge", "value": "none", "by": "owner", "at": "2026-11-05", "until": null, "evidence": "x", "revoked": null}`
	named := `{"id": "d2", "scope": "merge", "value": "B", "by": "owner", "at": "2026-11-06", "until": null, "evidence": "y", "revoked": null, "issues": ["S-0007"]}`
	for _, c := range []struct {
		name, email, body, want string
	}{
		{"delegation without merge", "owner@example.com", `{"version": 1, "project": {"title": "S", "prefix": "S"}, "repos": []}`, "person"},
		{"preset merge B", "owner@example.com", projectOf(`{"version": 1, "project": "sample-site", "preset": "work", "grants": []}`), "auto"},
		{"preset merge C", "owner@example.com", projectOf(`{"version": 1, "project": "sample-site", "preset": "hobby", "grants": []}`), "auto"},
		{"merge narrowed to none", "owner@example.com", projectOf(`{"version": 1, "project": "sample-site", "preset": "work", "grants": [` + noneGrant + `]}`), "person"},
		{"only a named grant", "owner@example.com", projectOf(`{"version": 1, "project": "sample-site", "preset": "work", "grants": [` + noneGrant + `, ` + named + `]}`), "person"},
		// none に絞った許しの変種: 期限が過ぎた・取り消した許しは効かず、preset の merge に戻る
		{"none grant expired", "owner@example.com", projectOf(`{"version": 1, "project": "sample-site", "preset": "work", "grants": [` +
			strings.Replace(noneGrant, `"until": null`, `"until": "2026-11-06"`, 1) + `]}`), "auto"},
		{"none grant revoked", "owner@example.com", projectOf(`{"version": 1, "project": "sample-site", "preset": "work", "grants": [` +
			strings.Replace(noneGrant, `"revoked": null`, `"revoked": {"at": "2026-11-06", "by": "owner", "reason": "戻す"}`, 1) + `]}`), "auto"},
		{"none grant over preset C", "owner@example.com", projectOf(`{"version": 1, "project": "sample-site", "preset": "hobby", "grants": [` + noneGrant + `]}`), "person"},
		{"not the owner", "agent@example.com", projectOf(`{"version": 1, "project": "sample-site", "preset": "work", "grants": []}`), "person"},
	} {
		commit(c.email, c.body)
		if got := FixMerge(ws, "sample-site"); got != c.want {
			t.Errorf("%s: FixMerge = %q, want %q", c.name, got, c.want)
		}
	}
}
