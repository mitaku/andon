package spawn

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// GitHubHTTPS を通した git は、github.com の SSH の URL（scp の形と ssh:// の形）を HTTPS で読み、ほかのホストの URL は変えない。
func TestGitHubHTTPS(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for url, want := range map[string]string{
		"git@github.com:example/app.git":       "https://github.com/example/app.git",
		"ssh://git@github.com/example/app.git": "https://github.com/example/app.git",
		"https://github.com/example/app":       "https://github.com/example/app",
		"git@example.com:example/app":          "git@example.com:example/app",
		"ssh://git@example.com/example/app":    "ssh://git@example.com/example/app",
	} {
		out, err := exec.Command("git", GitHubHTTPS("ls-remote", "--get-url", url)...).Output()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("%s を %q で読む（%v）, want %q", url, got, err, want)
		}
	}
}
