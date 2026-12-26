package spawn

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// GitDir は、確かめた clone の置き場とその git の置き場を持ち、そこで git を打つ（OpenGitDir）。
//
// git -C <置き場> だけで打つと、置き場が repo でないとき（作りかけの clone・repo でないフォルダを指す symlink・確かめたあとの
// 差し替え）に git が上のフォルダを辿り、外側の repo（GHQ_ROOT を囲む repo）を clone のものとして読み、書く。
// GIT_CEILING_DIRECTORIES は symlink の置き場と確かめたあとの差し替えに効かないので使わない
// （担当の worktree で打つ git は WorktreeCommand で、本当のパスの親を渡して使う）。
// Linux では、確かめた 2 つのフォルダを開いたまま持ち、git には fd を渡す（gitdir_linux.go）。確かめたあとに置き場や .git を
// 差し替えても、git は開いたフォルダで動く。Linux 以外では、確かめたパスを GIT_DIR で名指す（gitdir_other.go）。
//
// 確かめるのは、git が GIT_DIR を渡さずに置き場から見つける git の置き場が、置き場そのもの（bare）か置き場の .git であること。
// GIT_DIR を渡すと git は所有者の確かめ（safe.directory）を飛ばすので、見つける側の git でその確かめを残す。
// git clone は GIT_DIR を写しの先に使うので、Command で clone を打たない。
type GitDir struct {
	path string
	repo
}

// Path は確かめた置き場（絶対パス）。
func (g *GitDir) Path() string { return g.path }

// Output は Command を打ち、stdout を返す（前後の空白を除く）。stderr は失敗のときだけ err に入れる。
func (g *GitDir) Output(args ...string) (string, error) { return output(g.Command(args...), args) }

// OriginOutput は、origin に届く呼び出しを clone の設定の origin にだけ届かせて（OriginCommand）、Output と同じに打つ。
func (g *GitDir) OriginOutput(args ...string) (string, error) {
	return output(OriginCommand(g.Command, args...), args)
}

func output(c *exec.Cmd, args []string) (string, error) {
	var errb bytes.Buffer
	c.Stderr = &errb
	b, err := c.Output()
	if err != nil {
		if s := strings.TrimSpace(errb.String()); s != "" {
			return "", fmt.Errorf("git %s: %w: %s", subcommand(args), err, firstLine(s))
		}
		return "", fmt.Errorf("git %s: %w", subcommand(args), err)
	}
	return strings.TrimSpace(string(b)), nil
}

// subcommand は args の頭の -c の組（GitHubHTTPS）を飛ばした git のサブコマンド。誤りの文に出す。
func subcommand(args []string) string {
	for len(args) > 2 && args[0] == "-c" {
		args = args[2:]
	}
	return args[0]
}

// Command は CommandContext を期限なしで打つ形。
func (g *GitDir) Command(args ...string) *exec.Cmd {
	return g.CommandContext(context.Background(), args...)
}

// OpenGitDir は OpenGitDirContext を期限なしで打つ形。
func OpenGitDir(dir string) (*GitDir, error) { return OpenGitDirContext(context.Background(), dir) }

// CheckClone は、dir が使える clone か（git の repo の根で、HEAD の commit が読めるか）を確かめる（課題と Chief Engineer の起動の前）。
// git init の直後で止まった作りかけの clone は、repo としては開けるが HEAD の commit が無い。
func CheckClone(dir string) error {
	gd, err := OpenGitDir(dir)
	if err != nil {
		return err
	}
	defer gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
	if _, err := gd.Output("rev-parse", "--verify", "HEAD^{commit}"); err != nil {
		return fmt.Errorf("HEAD の commit が読めない。commit の 1 つも無い作りかけの clone なら置き場を消して取り直し、branch があるなら消さずに HEAD を在る branch に向ける: %v", err)
	}
	return nil
}

// gitEnv は今の環境から、git の置き場を名指す値（受け継いだ GIT_DIR など）を外したもの。
func gitEnv() []string {
	env := []string{}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k != "GIT_DIR" && k != "GIT_WORK_TREE" && k != "GIT_COMMON_DIR" {
			env = append(env, kv)
		}
	}
	return env
}

// discover は、GIT_DIR を渡さずに git が cwd（-C の先）から見つける git の置き場の絶対パス。所有者の確かめもここで効く。
func discover(c *exec.Cmd) (string, error) {
	var errb bytes.Buffer
	c.Stderr = &errb
	b, err := c.Output()
	if err != nil {
		if s := strings.TrimSpace(errb.String()); s != "" {
			return "", fmt.Errorf("%w: %s", err, firstLine(s))
		}
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}
