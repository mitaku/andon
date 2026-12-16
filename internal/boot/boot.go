// Package boot はセルの起動（docs/design.md §2.3・§3.1）。仮設の起動スクリプト3本を1本にしたもの。
//
// 毎起動、パッケージ（/opt/andon）からセルへ配布物を生成する。symlink の網は張らない:
//
//	<pkg>/settings.json                       → managed settings（/etc/claude-code/managed-settings.json）
//	<pkg>/templates/*.md ＋ <ws>/templates.local/*.md → ~/.config/herdr-core/templates/<name>.md（本文の /opt/andon は <pkg> に）
//	                                            frontmatter に resume: があれば <name>-resume.md も（command がその行。ADR-0012 決めたこと 13）
//	<pkg>/environment.md ＋ <pkg>/writing.md ＋ <ws>/AGENTS.local.md → <claude>/CLAUDE.md（@ の3行）・~/.codex/AGENTS.md
//	                                            （連結。writing.md の /opt/andon は <pkg> に）
//	<pkg>/codex.rules                         → ~/.codex/rules/andon.rules（＋ ~/.codex/config.toml に足りない承認・sandbox の既定だけ。記憶と利用の統計は常に止める）
//	<pkg>/skills/<name>/                      → ~/.agents/skills/andon-<name>（symlink。Codex など .agents/skills を読むハーネス向け）
//	<tools> に同梱の skill（playwright-cli）     → <claude>/skills/<name>・~/.agents/skills/<name>（symlink。extskills.go）
//	<ws>/andon.toml の owner                   → ~/.gitconfig の includeIf と ~/.config/andon/git/*.gitconfig（git の既定の作者。gitauthor.go）
//
// そのあと、Claude Code の起動リンクと .claude.json の救出、セルの repo と kanban に載った repo の根を Claude Code・Codex で
// 信頼済みにする（trust.go。足りない所だけ足す。Claude Code にはプロファイルが --add-dir で渡すフォルダも）、外の skill（gh skill。extskills.go）、portless・ローカルの tray・sshd・dispatcher の起動。
// 起動は道具が無ければ飛ばし、失敗しても続ける（セルは立ち上がりきることを優先する）。
// 生成は何度走らせても同じ結果になる（中身が同じなら書かない）。
package boot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"andon/internal/dispatcher"
	"andon/internal/flock"
	"andon/internal/fsglob"
)

const Usage = "usage: andon boot\n" +
	"パッケージ（ANDON_HOME。既定 /opt/andon）からセルへ配布物を生成し、portless・ローカルの tray・sshd・dispatcher を起動する。\n" +
	"毎起動、compose の command から打つ（andon boot; exec sleep infinity）。何度打っても同じ結果。\n" +
	"生成: managed settings・プロファイル（~/.config/herdr-core/templates）・CLAUDE.md の3行（environment.md・writing.md・AGENTS.local.md）・Codex の AGENTS.md（同じ3本の連結）・Codex の rules と承認・sandbox の既定・skill の symlink（~/.agents/skills。同梱の skill は <claude>/skills にも）・git の既定の作者（~/.gitconfig の includeIf。セルの repo は owner でない作者、案件の repo は andon.toml の owner）・jq と gh の起動リンク（~/.local/bin から aqua which の本物へ。aqua が無いか答えなければ置かない）。\n" +
	"外の skill: <pkg>/gh-skills.txt と <ws>/local/gh-skills.txt の一覧を、gh がログイン済みなら gh skill install で入れ、出所が一覧の repo と同じものを置き場ごとに gh skill update --all --dir で上げる（一覧の外の skill と、別の出所の同じ名前の skill は上げない。一覧が空なら打たない）。\n" +
	"信頼: セルの repo と kanban（projects/*/kanban/config.yaml の repos）に載った repo の根を .claude.json と ~/.codex/config.toml で信頼済みにする（足りない所だけ足す）。プロファイルの command・resume が --add-dir で渡すフォルダも .claude.json で信頼済みにする。\n" +
	"生成に失敗すると rc 1（起動は続ける）。起動の失敗は警告だけ。\n"

// DefaultPackage はパッケージの既定の置き場。プロファイルの本文はこのパスで書く。
const DefaultPackage = "/opt/andon"

type Env struct {
	Package         string
	Tools           string
	Workspace       string
	GhqRoot         string // 案件の repo の置き場（GHQ_ROOT）。空なら信頼の根に案件の repo を足さない
	Home            string
	ClaudeDir       string
	ManagedSettings string
	Hostname        string
	LookPath        func(string) (string, error)
	Self            string
	Log             io.Writer
	Uid, Gid        int
}

func EnvFromOS(log io.Writer) Env {
	host, _ := os.Hostname()    //nolint:errcheck // 取れなければ空で、portless の名前が崩れるだけ。コンテナのホスト名は取れる
	home, _ := os.UserHomeDir() //nolint:errcheck // 取れなければ空で、呼び手（Main・TrustFromOS）が「HOME が無い」で止める
	self, _ := os.Executable()  //nolint:errcheck // 取れなければ空で、otel.IsAndon が偽になり、自分を子に起動しない側に倒れる
	return Env{
		Package:         getenv("ANDON_HOME", DefaultPackage),
		Tools:           getenv("ANDON_TOOLS", DefaultTools),
		Workspace:       getenv("ANDON_WORKSPACE", "/workspace"),
		GhqRoot:         os.Getenv("GHQ_ROOT"),
		Home:            home,
		ClaudeDir:       os.Getenv("CLAUDE_CONFIG_DIR"),
		ManagedSettings: getenv("ANDON_MANAGED_SETTINGS", "/etc/claude-code/managed-settings.json"),
		Hostname:        host,
		LookPath:        exec.LookPath,
		Self:            self,
		Log:             log,
		Uid:             os.Getuid(),
		Gid:             os.Getgid(),
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func Main(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprint(stderr, Usage)
		return 2
	}
	env := EnvFromOS(stdout)
	if env.Home == "" {
		fmt.Fprintln(stderr, "andon boot: HOME が無い")
		return 1
	}
	if err := fixOwners(env); err != nil {
		env.logf("volume のオーナーの修正に失敗（続行する）: %v", err)
	}
	// boot は1つずつ（G6 を塞いだ。dispatcher.md §7.2 #13・#14）。後の方は待ってから、同じ内容は書き直さずに通る
	unlock, err := flock.Lock(env.lockPath())
	if err != nil {
		fmt.Fprintf(stderr, "andon boot: %v\n", err)
		return 1
	}
	defer unlock()
	if err := Generate(env); err != nil {
		fmt.Fprintf(stderr, "andon boot: %v\n", err)
		Start(env)
		return 1
	}
	Start(env)
	fmt.Fprintln(stdout, "[andon boot] ready")
	return 0
}

func (e Env) claudeDir() string {
	if e.ClaudeDir != "" {
		return e.ClaudeDir
	}
	return filepath.Join(e.Home, ".claude")
}

func (e Env) logf(format string, a ...any) {
	if e.Log != nil {
		fmt.Fprintf(e.Log, "[andon boot] "+format+"\n", a...)
	}
}

// Generate はパッケージから配布物を生成する。1つ失敗しても残りは続け、失敗をまとめて返す。
func Generate(e Env) error {
	var errs []error
	for _, step := range []struct {
		name string
		run  func(Env) error
	}{
		{"managed settings", genManagedSettings},
		{"プロファイル", genTemplates},
		{"CLAUDE.md", genClaudeMD},
		{"Codex の AGENTS.md", genCodexAgents},
		{"Codex の設定", genCodexConfig},
		{"Codex の rules", genCodexRules},
		{"skill", genSkills},
		{"git の作者", genGitAuthor},
		{"Claude Code の起動リンク", linkClaude},
		{"herdr-core の起動リンク", linkHerdrCore},
		{"jq と gh の起動リンク", linkAquaTools},
		{".claude.json", rescueClaudeJSON},
		{"信頼（Claude Code）", trustClaude},
		{"信頼（Codex）", trustCodex},
		{"agy の AGENTS.md", genAgyAgents},
		{"agy の deny", genAgyDeny},
		{"信頼（agy）", trustAgy},
		{"agy の template", checkAgyTemplate},
	} {
		if err := step.run(e); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", step.name, err))
		}
	}
	return errors.Join(errs...)
}

func (e Env) writeFile(path string, data []byte, mode fs.FileMode) error {
	if st, err := os.Lstat(path); err == nil {
		if st.Mode().IsRegular() {
			if cur, err := os.ReadFile(path); err == nil && bytes.Equal(cur, data) {
				return nil
			}
		} else if err := os.Remove(path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".andon-boot-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // 一時ファイルの片付けは試すだけ
	if _, err := tmp.Write(data); err != nil {
		tmp.Close() //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	e.logf("生成: %s", path)
	return nil
}

func (e Env) generate(path string, data []byte, mode fs.FileMode) error {
	state := e.loadState()
	if st, err := os.Lstat(path); err == nil && st.Mode().IsRegular() {
		cur, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(cur, data) && state[path] != sum(cur) {
			bak := path + ".bak"
			if _, err := os.Lstat(bak); err == nil {
				bak += "." + time.Now().Format("20060102-150405")
			}
			if err := os.Rename(path, bak); err != nil {
				return err
			}
			e.logf("退避: %s → %s（boot が書いたものでないため）", path, bak)
		}
	}
	if err := e.writeFile(path, data, mode); err != nil {
		return err
	}
	if state[path] == sum(data) {
		return nil
	}
	state[path] = sum(data)
	b, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return e.writeFile(e.statePath(), append(b, '\n'), 0o644)
}

func (e Env) statePath() string {
	return filepath.Join(e.Home, ".local", "state", "andon", "boot.json")
}

func (e Env) lockPath() string {
	return filepath.Join(filepath.Dir(e.statePath()), "boot.lock")
}

func (e Env) loadState() map[string]string {
	state := map[string]string{}
	if b, err := os.ReadFile(e.statePath()); err == nil {
		if json.Unmarshal(b, &state) != nil || state == nil {
			state = map[string]string{}
		}
	}
	return state
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func genManagedSettings(e Env) error {
	src := filepath.Join(e.Package, "settings.json")
	settings := map[string]any{}
	if b, err := os.ReadFile(src); err == nil {
		if err := json.Unmarshal(b, &settings); err != nil || settings == nil {
			return fmt.Errorf("%s が JSON のオブジェクトでない（書かずに残す）: %v", src, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if cur, err := os.ReadFile(e.ManagedSettings); err == nil && bytes.Equal(cur, data) {
		return nil
	}
	err = e.writeFile(e.ManagedSettings, data, 0o644)
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		return err
	}
	return e.sudoInstall(e.ManagedSettings, data)
}

func (e Env) sudoInstall(dst string, data []byte) error {
	sudo, err := e.LookPath("sudo")
	if err != nil {
		return fmt.Errorf("%s に書けず sudo も無い", dst)
	}
	tmp, err := os.CreateTemp("", "andon-boot-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // 一時ファイルの片付けは試すだけ
	if _, err := tmp.Write(data); err != nil {
		tmp.Close() //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if out, err := exec.Command(sudo, "-n", "install", "-D", "-m", "0644", tmp.Name(), dst).CombinedOutput(); err != nil {
		return fmt.Errorf("sudo install %s: %v: %s", dst, err, bytes.TrimSpace(out))
	}
	e.logf("生成: %s（sudo）", dst)
	return nil
}

// genTemplates はプロファイルの本文の /opt/andon をパッケージの置き場（ANDON_HOME）に置き換える（checkout の plugin と skill で起動できるように。ADR-0001 決定 5）。
func genTemplates(e Env) error {
	if _, err := Template(nil, e.Package); err != nil {
		return err
	}
	files, err := e.templateFiles()
	if err != nil {
		return err
	}
	dst := filepath.Join(e.Home, ".config", "herdr-core", "templates")
	var errs []error
	for _, name := range sortedKeys(files) {
		b, err := os.ReadFile(files[name])
		if err == nil {
			b, err = Template(b, e.Package)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		b, skipped := DropConnectors(b)
		for _, l := range skipped {
			e.logf("%s の %s: claude の語の前に %s を入れられない形なので入れなかった。その行で claude を起動するなら claude.ai のコネクタを読むので、変数をプロファイルに写す", files[name], l, ConnectorsEnv)
		}
		base, resume := SplitResume(b)
		errs = append(errs, e.generate(filepath.Join(dst, name), base, 0o644))
		if rn := strings.TrimSuffix(name, ".md") + "-resume.md"; resume != nil && files[rn] == "" {
			errs = append(errs, e.generate(filepath.Join(dst, rn), resume, 0o644))
		}
	}
	return errors.Join(errs...)
}

func (e Env) templateFiles() (map[string]string, error) {
	files := map[string]string{}
	for _, dir := range []string{
		filepath.Join(e.Package, "templates"),
		filepath.Join(e.Workspace, "templates.local"),
	} {
		matches, err := fsglob.Glob(filepath.Join(dir, "*.md"))
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			files[filepath.Base(m)] = m
		}
	}
	return files, nil
}

// ConnectorsEnv は役の Claude Code に claude.ai のコネクタ（Gmail・Google Drive など。役は使わない）を読ませない
// 環境変数。読ませると、コネクタの道具の定義が要求のたびに入る。
const ConnectorsEnv = "ENABLE_CLAUDEAI_MCP_SERVERS=false"

// claudeWord は command の中の claude を起動する語（パスつきでもよい。語ごと引用符で包んだ "claude" と '/x/claude' も）。
// 前は行の頭か空白、後ろは空白・行の終わり・; & |。
// hc はプロファイルの frontmatter を YAML として読まず、行の command: の後ろをそのまま shell に渡す。
// command: "claude --model opus" は引用符ごと1語になって claude を起動しないので、この語に当たらなくてよい。
var claudeWord = regexp.MustCompile(`(^|\s)((?:"(?:[^\s;&|"]*/)?claude"|'(?:[^\s;&|']*/)?claude'|(?:[^\s;&|"']*/)?claude))(\s|$|[;&|])`)

// claudeAny は値の中の claude の語の全部（引用符やほかの字に挟まれていても）。名前の一部（claude-review.md・.claude・
// CLAUDE_CODE）は数えない。claudeWord に当たらないものは、入れられない形としてログに出す。
var claudeAny = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.-])claude(?:[^A-Za-z0-9_.-]|$)`)

// assignWord は env か shell に渡す NAME=値 の1語。
var assignWord = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=\S*$`)

// DropConnectors はプロファイルの frontmatter の command:・resume: の行で、claude を起動する語の直前に ConnectorsEnv を入れる。
// パッケージの行は持っているので変わらず、セルの templates.local の行（パッケージの行の代わりに使われる）にも届く。
// 行が ENABLE_CLAUDEAI_MCP_SERVERS をもう名指していれば、セルが決めた値として変えない。
// 直前の語が、行の頭・env・NAME=値・置き換えの閉じ（$(andon otel env) など）・; && || | のどれかのときだけ入れる
// （NAME=値 は env の引数としても shell の前置きとしても効く）。exec claude のように入れると壊れる形は入れず、行を skipped に返す。
func DropConnectors(b []byte) (out []byte, skipped []string) {
	lines := strings.SplitAfter(string(b), "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r\n") != "---" {
		return b, nil
	}
	for i := 1; i < len(lines); i++ {
		ln := strings.TrimRight(lines[i], "\r\n")
		if ln == "---" {
			break
		}
		var key string
		switch {
		case strings.HasPrefix(ln, "command: "):
			key = "command: "
		case strings.HasPrefix(ln, "resume: "):
			key = "resume: "
		default:
			continue
		}
		v := ln[len(key):]
		if strings.Contains(v, "ENABLE_CLAUDEAI_MCP_SERVERS") {
			continue
		}
		ms := claudeWord.FindAllStringSubmatchIndex(v, -1)
		// claude の語が、入れられる位置に当たった数より多くあれば（値ごと引用符で包んだ行・exec claude など）、
		// 黙って残さずに skipped に返す。書き方によらず、入れるかログに出すかのどちらかになる
		bad := len(claudeAny.FindAllStringIndex(v, -1)) > len(ms)
		if len(ms) == 0 {
			if bad {
				skipped = append(skipped, strings.TrimSuffix(key, ": ")+" の行")
			}
			continue
		}
		nv, last := "", 0
		for _, m := range ms {
			at := m[4] // claude の語の頭
			fs := strings.Fields(v[:at])
			if len(fs) > 0 && !startsCommand(fs[len(fs)-1]) {
				bad = true
				continue
			}
			nv += v[last:at] + ConnectorsEnv + " "
			last = at
		}
		nv += v[last:]
		if bad {
			skipped = append(skipped, strings.TrimSuffix(key, ": ")+" の行")
		}
		lines[i] = key + nv + lines[i][len(ln):]
	}
	return []byte(strings.Join(lines, "")), skipped
}

// startsCommand は、この語の直後に NAME=値 を置けば claude の環境に効くか。
func startsCommand(w string) bool {
	switch {
	case w == "env", assignWord.MatchString(w), strings.HasSuffix(w, ")"):
		return true
	case strings.HasSuffix(w, ";"), w == "&&", w == "||", w == "|":
		return true
	}
	return false
}

// SplitResume はプロファイルの frontmatter の resume: の行を分ける（ADR-0012 決めたこと 13 の 1）。
// base は resume: の行を除いたプロファイル（hc に知らないキーを渡さない）。resume は止まった端末を続きから起動する
// <name>-resume のプロファイル: name は <name>-resume、command は resume: の値、description に「（続きから）」、本文は同じ。
// resume: が無い・frontmatter が無い（--- で始まらない・閉じない）なら b をそのまま返し、resume は nil。
func SplitResume(b []byte) (base, resume []byte) {
	lines := strings.SplitAfter(string(b), "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r\n") != "---" {
		return b, nil
	}
	end, at := -1, -1
	for i := 1; i < len(lines); i++ {
		ln := strings.TrimRight(lines[i], "\r\n")
		if ln == "---" {
			end = i
			break
		}
		if strings.HasPrefix(ln, "resume: ") && at < 0 {
			at = i
		}
	}
	if end < 0 || at < 0 {
		return b, nil
	}
	cmd := strings.TrimSpace(strings.TrimPrefix(strings.TrimRight(lines[at], "\r\n"), "resume: "))
	var bs, rs strings.Builder
	for i, ln := range lines {
		if i == at {
			continue
		}
		bs.WriteString(ln)
		if i > 0 && i < end {
			k := strings.TrimRight(ln, "\r\n")
			switch {
			case strings.HasPrefix(k, "name: "):
				ln = k + "-resume\n"
			case strings.HasPrefix(k, "command: "):
				ln = "command: " + cmd + "\n"
			case strings.HasPrefix(k, "description: "):
				ln = k + "（続きから）\n"
			}
		}
		rs.WriteString(ln)
	}
	return []byte(bs.String()), []byte(rs.String())
}

var safePath = regexp.MustCompile(`^/[A-Za-z0-9._/@+:,=-]*$`)

// Template はプロファイルの本文の /opt/andon を pkg に置き換える。pkg が既定なら何もしない。
// 置き換えるのはパスの要素の境界にあるものだけ（前が「/」でもパスの文字でもなく、後ろが「/」かパスの文字でない）。
// /opt/andon-snapshot や /x/opt/andon は変えない。pkg が絶対パスでないか、空白など command で割れる文字を含めばエラー
// （quote を作り込まない）。
func Template(b []byte, pkg string) ([]byte, error) {
	pkg = filepath.Clean(pkg)
	if pkg == DefaultPackage {
		return b, nil
	}
	if !safePath.MatchString(pkg) {
		return nil, fmt.Errorf("ANDON_HOME %q は絶対パスでないか、command で割れる文字を含む（使えるのは英数字と ._/@+:,=-）。プロファイルを書かずに残す", pkg)
	}
	old := []byte(DefaultPackage)
	var out []byte
	for {
		i := bytes.Index(b, old)
		if i < 0 {
			return append(out, b...), nil
		}
		end := i + len(old)
		before := i == 0 || !isPathByte(b[i-1]) && b[i-1] != '/'
		after := end == len(b) || b[end] == '/' || !isPathByte(b[end])
		out = append(out, b[:i]...)
		if before && after {
			out = append(out, pkg...)
		} else {
			out = append(out, old...)
		}
		b = b[end:]
	}
}

func isPathByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("._@+-", c) >= 0 || c >= 0x80
}

func ClaudeMD(pkg, ws string) string {
	return "@" + filepath.Join(pkg, "environment.md") + "\n@" + filepath.Join(pkg, "writing.md") + "\n@" + filepath.Join(ws, "AGENTS.local.md") + "\n"
}

func genClaudeMD(e Env) error {
	return e.generate(filepath.Join(e.claudeDir(), "CLAUDE.md"), []byte(ClaudeMD(e.Package, e.Workspace)), 0o644)
}

// genCodexAgents は Codex の AGENTS.md を連結で生成する（Codex は @ で読まない）。
func genCodexAgents(e Env) error {
	b, err := e.agentsText()
	if err != nil {
		return err
	}
	return e.generate(filepath.Join(e.Home, ".codex", "AGENTS.md"), b, 0o644)
}

// agentsText は @ で読まないハーネス（Codex・agy）のユーザーの指示: 環境メモと書き方とセルの指針の連結。無いものは飛ばす。
// writing.md の中の /opt/andon（用語集のパス）はパッケージの置き場に置き換える（ADR-0013 決めたこと 15）。
func (e Env) agentsText() ([]byte, error) {
	var parts [][]byte
	writing := filepath.Join(e.Package, "writing.md")
	for _, p := range []string{filepath.Join(e.Package, "environment.md"), writing, filepath.Join(e.Workspace, "AGENTS.local.md")} {
		b, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		if p == writing {
			if b, err = Template(b, e.Package); err != nil {
				return nil, err
			}
		}
		if len(b) > 0 && b[len(b)-1] != '\n' {
			b = append(b, '\n')
		}
		parts = append(parts, b)
	}
	return bytes.Join(parts, []byte("\n")), nil
}

// genSkills は ~/.agents/skills/andon-<name> → <pkg>/skills/<name> を張る（Codex など .agents/skills を読むハーネス向け。
// Claude Code は plugin として --plugin-dir で読む。ADR-0001 決定 2）。
// 同梱の skill（備品の置き場の下を指す symlink）は両方の置き場に張る（genBundledSkills。ADR-0018 決めたこと 5）。
func genSkills(e Env) error {
	dir := filepath.Join(e.Home, ".agents", "skills")
	if isSymlink(dir) {
		return fmt.Errorf("%s が symlink（仮設の形）。外してから打ち直す", dir)
	}
	want := map[string]string{}
	entries, err := os.ReadDir(filepath.Join(e.Package, "skills"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, ent := range entries {
		if ent.IsDir() {
			want["andon-"+ent.Name()] = filepath.Join(e.Package, "skills", ent.Name())
		}
	}
	errs := []error{e.unlinkAndon(dir, want)}
	for _, name := range sortedKeys(want) {
		link := filepath.Join(dir, name)
		if _, err := os.Lstat(link); err == nil && !e.ownedLink(link) {
			e.logf("触らない: %s（boot が張ったリンクでない）", link)
			continue
		}
		errs = append(errs, e.symlink(want[name], link))
	}
	errs = append(errs, e.genBundledSkills(dir))
	if old := filepath.Join(e.claudeDir(), "skills"); isSymlink(old) {
		e.logf("%s が symlink（仮設の形）なので andon-* と同梱の skill に触らない", old)
	} else {
		errs = append(errs, e.unlinkAndon(old, nil), e.genBundledSkills(old))
	}
	return errors.Join(errs...)
}

func (e Env) ownedLink(link string) bool {
	to, err := os.Readlink(link)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(to) {
		to = filepath.Join(filepath.Dir(link), to)
	}
	parent := filepath.Dir(filepath.Clean(to))
	for _, pkg := range []string{e.Package, DefaultPackage} {
		if parent == filepath.Join(filepath.Clean(pkg), "skills") {
			return true
		}
	}
	return false
}

func (e Env) unlinkAndon(dir string, keep map[string]string) error {
	have, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	var errs []error
	for _, ent := range have {
		if _, ok := keep[ent.Name()]; ok || !strings.HasPrefix(ent.Name(), "andon-") {
			continue
		}
		p := filepath.Join(dir, ent.Name())
		if !e.ownedLink(p) {
			e.logf("触らない: %s（boot が張ったリンクでない）", p)
			continue
		}
		if err := os.Remove(p); err != nil {
			errs = append(errs, err)
			continue
		}
		e.logf("外した: %s", p)
	}
	return errors.Join(errs...)
}

func isSymlink(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&fs.ModeSymlink != 0
}

func (e Env) symlink(target, link string) error {
	if cur, err := os.Readlink(link); err == nil {
		if cur == target {
			return nil
		}
		if err := os.Remove(link); err != nil {
			return err
		}
	} else if _, err := os.Lstat(link); err == nil {
		// 壊れた symlink は Stat が誤りを返すので、実ディレクトリでないとして消して張り直す
		if st, err := os.Stat(link); err == nil && st.IsDir() {
			return fmt.Errorf("%s が実ディレクトリなので張らない", link)
		}
		if err := os.Remove(link); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	if err := os.Symlink(target, link); err != nil {
		return err
	}
	e.logf("リンク: %s → %s", link, target)
	return nil
}

var versionRe = regexp.MustCompile(`^[0-9]+(\.[0-9]+)+$`)

// linkClaude は ~/.local/bin/claude を volume の中の最新版へ張り直す（自己更新でバージョンが増え、
// ~/.local/bin はコンテナ層なので作り直すと古い種を指したままになる）。バージョンが無ければ何もしない。
func linkClaude(e Env) error {
	dir := filepath.Join(e.Home, ".local", "share", "claude", "versions")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	newest := ""
	for _, ent := range entries {
		if versionRe.MatchString(ent.Name()) && (newest == "" || versionLess(newest, ent.Name())) {
			newest = ent.Name()
		}
	}
	if newest == "" {
		return nil
	}
	return e.symlink(filepath.Join(dir, newest), filepath.Join(e.Home, ".local", "bin", "claude"))
}

// linkHerdrCore は herdr-core（hc）を ~/.local/bin に揃える。正は ~/.local/bin/herdr-core で、Herdr App が
// Add Machine・Update HC でここに置き、差し替える（バージョンは App が決める）。
// 実ファイルは App の持ち物なので触らず、作り直しで消えない置き場（~/.local/state/andon/herdr-core/herdr-core）へ写す。
// 無いか symlink なら（作り直したあと）、写しと image の種（aqua）の --version を比べ、写しが新しいときだけ写しへ、
// そうでなければ種へ繋ぐ。写しは消さない（ADR-0082 決めたこと 14〜16）。
// hc は無いときだけ herdr-core への相対 symlink にする（差し替えに付いていく）。
// ~/.local/bin は PATH で aqua より先なので、dispatcher を起動する hc も、それが起動する core も同じ herdr-core になる。
func linkHerdrCore(e Env) error {
	bin := filepath.Join(e.Home, ".local", "bin")
	core := filepath.Join(bin, "herdr-core")
	recoverHerdrCore(e, core)
	if st, err := os.Lstat(core); err != nil || st.Mode()&fs.ModeSymlink != 0 {
		aqua, ok := e.has("aqua")
		if !ok {
			return nil
		}
		out, err := exec.Command(aqua, "which", "herdr-core").Output()
		if err != nil {
			return fmt.Errorf("aqua which herdr-core: %v", err)
		}
		seed := strings.TrimSpace(string(out))
		if seed == "" || seed == core {
			return nil
		}
		target, line := chooseHerdrCore(e.Home, seed)
		// core が無いか symlink でなければ、動いている前のバージョンは無い
		if prev, err := os.Readlink(core); err == nil && prev != "" && prev != target {
			line += "。動いている herdr-core は、次に起動し直すまで前のバージョン（" + prev + "）のまま"
		}
		e.logf("%s", line)
		if err := replaceHerdrCoreLink(e, core, target); err != nil {
			return err
		}
	} else if st.Mode().IsRegular() {
		// 写せなくても boot は止めない（dispatcher の見回りが次に写し直す）。理由を 1 行出す
		if v, err := dispatcher.KeepHerdrCore(e.Home); err != nil {
			e.logf("herdr-core を写せない: %v", err)
		} else if v != "" {
			e.logf("herdr-core: App が置いた %s を %s へ写した", v, dispatcher.HerdrCoreCopy(e.Home))
		}
	}
	if _, err := os.Stat(filepath.Join(bin, "hc")); err != nil {
		return e.symlink("herdr-core", filepath.Join(bin, "hc"))
	}
	return nil
}

// recoverHerdrCore は、前の boot が繋ぎ直す途中で落ちて残した名前（.herdr-core.old.<pid>・.herdr-core.new.<pid>）を片付ける。
// 退けた名前に実ファイルが残っていれば、App がその間に置いたもの。core が無ければ上書きしない link(2) で元へ戻し、
// core が在れば写しの置き場へ写してから消す（写しが種より新しければ、このあと写しへ繋ぐ）。写せなければ消さずに残す。
// symlink の残りは消す。
func recoverHerdrCore(e Env, core string) {
	// 一覧できなければ残りを見つけられないので、何も触らない（次の boot が拾い直す）
	olds, err1 := fsglob.Glob(filepath.Join(filepath.Dir(core), ".herdr-core.old.*"))
	news, err2 := fsglob.Glob(filepath.Join(filepath.Dir(core), ".herdr-core.new.*"))
	if err1 != nil || err2 != nil {
		return
	}
	left := append(olds, news...)
	for _, p := range left {
		st, err := os.Lstat(p)
		if err != nil {
			continue
		}
		if !st.Mode().IsRegular() {
			if st.Mode()&fs.ModeSymlink != 0 {
				os.Remove(p) //nolint:errcheck // 前の回の symlink の残り。消せなくても次の回が消す
			}
			continue
		}
		if err := os.Link(p, core); err == nil {
			os.Remove(p) //nolint:errcheck // 元へ戻した。退けた名前は要らない
			e.logf("herdr-core: 前の boot が退けたまま落ちた %s を %s へ戻した", p, core)
			continue
		}
		if _, err := dispatcher.KeepHerdrCoreFrom(e.Home, p); err != nil {
			e.logf("herdr-core: 前の boot が退けたまま落ちた %s を写せないので残す: %v", p, err)
			continue
		}
		os.Remove(p) //nolint:errcheck // 写しの置き場へ写した
		e.logf("herdr-core: 前の boot が退けたまま落ちた %s を写しの置き場へ写した", p)
	}
}

// herdrCoreStep は検査が差し替えを打つ口。"chosen" は繋ぐ先を決めて置き換えに入る直前、"moved" は前のものを退けた直後。
var herdrCoreStep = func(string) {}

// replaceHerdrCoreLink は core を target への symlink に置き換える。Lstat で symlink か無いと見てから置き換えるまでに、
// App の Update HC が実ファイルを置くことがある。確かめ直しでは間が残るので、前のものを自分の名前へ rename で退けて持ち、
// 持ったものが symlink（か無い）なときだけ、新しい symlink を link(2) で置く（置き場に何か在れば EEXIST で断られ、上書きしない）。
// 退けたものが実ファイルなら、link(2) で元の名前へ戻して繋がない（その間に App がまた置いていれば、そちらを残す）。
func replaceHerdrCoreLink(e Env, core, target string) error {
	if cur, err := os.Readlink(core); err == nil && cur == target {
		return nil
	}
	herdrCoreStep("chosen")
	dir := filepath.Dir(core)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	pid := strconv.Itoa(os.Getpid())
	old := filepath.Join(dir, ".herdr-core.old."+pid)
	os.Remove(old) //nolint:errcheck // 前に落ちた回の残り。無ければ何もしない
	moved := false
	if err := os.Rename(core, old); err == nil {
		moved = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	herdrCoreStep("moved")
	if moved {
		st, err := os.Lstat(old)
		if err != nil {
			return err
		}
		if st.Mode()&fs.ModeSymlink == 0 {
			// 退ける前に App が置いたもの。元へ戻し、繋がない
			if st.IsDir() {
				err = os.Rename(old, core)
			} else if err = os.Link(old, core); err == nil || errors.Is(err, fs.ErrExist) {
				err = os.Remove(old)
			}
			if err != nil {
				return fmt.Errorf("退けた %s を戻せない（%s に在る）: %w", core, old, err)
			}
			e.logf("herdr-core: 繋ぎ直す間に App が %s を置いたので、繋がずに残す", core)
			return nil
		}
	}
	tmp := filepath.Join(dir, ".herdr-core.new."+pid)
	os.Remove(tmp) //nolint:errcheck // 前に落ちた回の残り
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	defer os.Remove(tmp) //nolint:errcheck // 置いたあとの片付け
	if err := os.Link(tmp, core); err != nil {
		if errors.Is(err, fs.ErrExist) {
			if moved {
				os.Remove(old) //nolint:errcheck // 前の symlink は要らない
			}
			e.logf("herdr-core: 繋ぎ直す間に App が %s を置いたので、繋がずに残す", core)
			return nil
		}
		if moved && os.Link(old, core) == nil {
			os.Remove(old) //nolint:errcheck // 置けなかったので前の symlink を戻した（上書きしない link(2)）。戻せなくても次の boot が繋ぐ
		}
		return err
	}
	if moved {
		os.Remove(old) //nolint:errcheck // 前の symlink の片付け
	}
	e.logf("リンク: %s → %s", core, target)
	return nil
}

// chooseHerdrCore は写しと種のうち繋ぐ先と、どちらへ繋いだかと 2 つのバージョンの 1 行を返す。
// 写しが無い・--version が通らない・出力が読めないとき（種も同じ）は種。写しは種より新しいときだけ。
func chooseHerdrCore(home, seed string) (string, string) {
	cp := dispatcher.HerdrCoreCopy(home)
	sv, sok := dispatcher.HerdrCoreVersion(seed)
	seedStr := "読めない"
	if sok {
		seedStr = dispatcher.VersionString(sv)
	}
	copyStr := "無い"
	cv, cok := [3]int{}, false
	if st, err := os.Stat(cp); err == nil && st.Mode().IsRegular() {
		cv, cok = dispatcher.HerdrCoreVersion(cp)
		copyStr = "読めない"
		if cok {
			copyStr = dispatcher.VersionString(cv)
		}
	}
	if sok && cok && dispatcher.HerdrCoreNewer(cv, sv) {
		return cp, fmt.Sprintf("herdr-core: 写し %s が種 %s より新しいので写しへ繋ぐ", copyStr, seedStr)
	}
	return seed, fmt.Sprintf("herdr-core: 写し %s・種 %s なので種へ繋ぐ", copyStr, seedStr)
}

// aquaDirect は、aqua の proxy を通さず ~/.local/bin から本物を呼ばせる道具。足すときは、呼ばれる回数を数えてから足す
// （ADR-0079 決めたこと 3。proxy を通すと 1 回が数十ミリ秒重く、jq と gh は検査とフックが何百回も呼ぶ）。
var aquaDirect = []string{"jq", "gh"}

// linkAquaTools は aquaDirect の道具ごとに、~/.local/bin/<道具> を aqua が入れた本物（aqua which の答え）へ張り直す。
// ~/.local/bin は PATH で aqua より先なので、張ると aqua の proxy を通らない。aqua が無いときは何も変えない。
// aqua which が答えない・答えが実行できるファイルでない（aqua.yaml で上げた、まだ入っていないバージョンなど）ときは、
// リンクを置かずに先へ進み、前の回に張った symlink を外す（道具は aqua 越しに動き、proxy が新しいバージョンを入れ、次の boot で張る。
// 残すと PATH で aqua より先に古いか壊れたリンクが当たり続ける）。symlink でない実ファイルは、置いた人の持ち物なので触らない。
func linkAquaTools(e Env) error {
	bin := filepath.Join(e.Home, ".local", "bin")
	aqua, hasAqua := e.has("aqua")
	var errs []error
	for _, tool := range aquaDirect {
		link := filepath.Join(bin, tool)
		st, err := os.Lstat(link)
		if err == nil && st.Mode()&fs.ModeSymlink == 0 {
			e.logf("触らない: %s（symlink でない）", link)
			continue
		}
		if !hasAqua {
			continue // linkHerdrCore と同じく黙る（boot を打ち直しても何も書かない）
		}
		target, why := e.aquaWhich(aqua, tool, link)
		if target == "" {
			e.logf("%s のリンクを置かない（aqua 越しのまま）: %s", tool, why)
			if err == nil {
				if rerr := os.Remove(link); rerr != nil {
					errs = append(errs, rerr)
				} else {
					e.logf("外した: %s（aqua の proxy に任せる）", link)
				}
			}
			continue
		}
		if err := e.symlink(target, link); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// aquaWhich は aqua which <tool> の答えを返す。使えない答えなら空と理由を返す。
func (e Env) aquaWhich(aqua, tool, link string) (string, string) {
	cmd := exec.Command(aqua, "which", tool)
	cmd.Dir = "/" // 打った所の aqua.yaml でなく、セル全体の設定（AQUA_GLOBAL_CONFIG）の答えにする
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Sprintf("aqua which %s が落ちた: %v", tool, err)
	}
	p := strings.TrimSpace(string(out))
	switch {
	case p == "":
		return "", fmt.Sprintf("aqua which %s が空", tool)
	case strings.ContainsAny(p, "\n\r") || !filepath.IsAbs(p):
		return "", fmt.Sprintf("aqua which %s の答えが絶対パス 1 つでない: %q", tool, p)
	case filepath.Clean(p) == link:
		return "", fmt.Sprintf("aqua which %s が %s 自身を指す", tool, link)
	}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0o111 == 0 {
		return "", fmt.Sprintf("aqua which %s の答え %s が実行できるファイルでない", tool, p)
	}
	return p, ""
}

func versionLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if x, y := versionPart(as[i]), versionPart(bs[i]); x != y {
			return x < y
		}
	}
	return len(as) < len(bs)
}

// versionPart はバージョンの 1 段の数。数でない段（-rc1 などの付いた段）は 0 と比べる（並べるだけで、読めないバージョンを落とさない）。
func versionPart(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// rescueClaudeJSON は CLAUDE_CONFIG_DIR を使うとき、<claude>/.claude.json（ログイン・信頼・installMethod）を守る。
// 無いか空なら ~/.claude.json（実ファイル）か、バックアップの最新（1KB 超）から戻す。
// あれば ~/.claude.json に読み取り用の symlink を張る（既定の場所を見る道具向け）。
func rescueClaudeJSON(e Env) error {
	if e.ClaudeDir == "" {
		return nil // Claude Code が ~/.claude.json を直に使う
	}
	cj := filepath.Join(e.ClaudeDir, ".claude.json")
	legacy := filepath.Join(e.Home, ".claude.json")
	if st, err := os.Stat(cj); err != nil || st.Size() == 0 {
		src := ""
		if st, err := os.Lstat(legacy); err == nil && st.Mode().IsRegular() {
			src = legacy
		} else {
			src = newestBackup(filepath.Join(e.ClaudeDir, "backups"))
		}
		if src != "" {
			b, err := os.ReadFile(src)
			if err != nil {
				return err
			}
			if err := e.writeFile(cj, b, 0o600); err != nil {
				return err
			}
			e.logf(".claude.json を %s から戻した", src)
		}
	}
	if _, err := os.Stat(cj); err != nil {
		return nil
	}
	return e.symlink(cj, legacy)
}

func newestBackup(dir string) string {
	matches, err := fsglob.Glob(filepath.Join(dir, ".claude.json.backup.*"))
	if err != nil {
		return "" // 控えを探せないのは、控えが無いときと同じく戻さない
	}
	best, bestT := "", int64(0)
	for _, m := range matches {
		st, err := os.Stat(m)
		if err != nil || st.Size() <= 1024 {
			continue
		}
		if t := st.ModTime().UnixNano(); best == "" || t > bestT {
			best, bestT = m, t
		}
	}
	return best
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
