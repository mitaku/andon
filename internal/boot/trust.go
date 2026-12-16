package boot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"andon/internal/fsglob"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

// 信頼の画面をセルでは出さない（セル＝コンテナが信頼の境界。オーナーの決定 2026-11-06）。
// boot が、エージェントが起きる場所の根を Claude Code と Codex の両方で信頼済みにしておく。足りない所だけ足し、
// 今ある設定は触らない（2回目は何も書かない）。
//
// 根は「セルの repo」と「kanban に載った案件の repo（セルの projects/*/kanban/config.yaml の repos にあり、
// <GhqRoot>/<host>/<owner>/<repo> に clone されたもの）」だけ。ghq の下の repo を全部は信頼しない（kanban に載せるのは
// Chief of Staff とオーナーで、andon issue start が起動してよいのもその repo だけ）。担当・レビュアーの worktree は
// 置き場（<セルの repo>/.worktrees）ではなく元の repo の根で判定されるので、置き場は足さない（実測は docs/image.md）:
//   - Claude Code: git の外は cwd から親へ / まで遡る。git の中は repo の根で止まり、それより上の親は効かない。
//     worktree は元の repo の根の信頼が効く（worktree の置き場の親は効かない）。
//   - Codex: git の外では信頼の画面を出さない。git の中は repo の根で判定し、worktree は元の repo の根で判定する
//     （置き場の親は効かない。worktree そのものの根でも効く）。

// プロファイルが --add-dir で渡すフォルダは Claude Code だけで信頼済みにする（addDirs。Codex のプロファイルは --add-dir を
// 使わない）。足すのはそのフォルダだけで、親は足さない。

// Trust は根を Claude Code・Codex で信頼済みにする。agy の根は boot だけが足す（trustAgy。ADR-0070 決めたこと 14）。
// Trust はどのプロファイルの起動の直前にも打たれるので、ここで agy の設定に触ると、Codex と Claude の起動でも agy の設定を
// 書く（受け入れ条件 20 は触らないことを求める）。agy の信頼は親から子へ効かないので、根を足し直しても agy のレビュアーには
// 効かない。agy のレビュアーの作業フォルダは、起動する所が直前に足す（agy.Ready。決めたこと 28）。
func Trust(e Env) error {
	return errors.Join(trustClaude(e), trustCodex(e))
}

// TrustFromOS は環境変数の Env で Trust する。andon issue start・andon design start が起動する直前に打つ
// （boot のあとに ghq get で追加した repo の根も足すため。docs/operate.md の 7）。ログは log へ。
func TrustFromOS(log io.Writer) error {
	e := EnvFromOS(log)
	if e.Home == "" {
		return errors.New("HOME が無い")
	}
	return Trust(e)
}

func (e Env) trustRoots() []string {
	cands := []string{e.Workspace}
	ghq, err := filepath.EvalSymlinks(e.GhqRoot)
	if e.GhqRoot != "" && e.Workspace != "" && err == nil {
		// 一覧できなければ、プロジェクトの repo は信頼に足さない（足さないほうが狭い側）
		cfgs, err := fsglob.Glob(filepath.Join(e.Workspace, "projects", "*", "kanban", "config.yaml"))
		if err != nil {
			cfgs = nil
		}
		sort.Strings(cfgs)
		for _, cfg := range cfgs {
			for _, repo := range ledger.At(filepath.Dir(filepath.Dir(cfg))).Repos() {
				if !spawn.RepoRe.MatchString(repo) {
					continue
				}
				dir, err := filepath.EvalSymlinks(filepath.Join(ghq, repo))
				if err != nil || !strings.HasPrefix(dir, ghq+string(filepath.Separator)) {
					if err == nil {
						e.logf("信頼を足さない: %s が GHQ_ROOT の外（%s）を指す", repo, dir)
					}
					continue
				}
				if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
					cands = append(cands, dir)
				}
			}
		}
	}
	return realDirs(cands)
}

// addDirs はプロファイルの command・resume の行が --add-dir で渡すフォルダ（実在するものを、symlink を解いた絶対パスで）。
// Claude Code は --add-dir のフォルダも信頼を確かめ、git の外のもの（/opt/andon の下の手引きなど）は起動のたびに
// 信頼の画面を出す（そこでの答えはそのセッションだけ）。読むのは boot が生成するのと同じ元のファイル
// （本文の /opt/andon は Package に置き換える）で、オーナーが hc に入れたプロファイルは読まない。
func (e Env) addDirs() []string {
	files, err := e.templateFiles()
	if err != nil {
		return nil
	}
	var cands []string
	for _, name := range sortedKeys(files) {
		b, err := os.ReadFile(files[name])
		if err == nil {
			b, err = Template(b, e.Package)
		}
		if err != nil {
			continue
		}
		for _, ln := range frontmatter(b) {
			cmd, ok := strings.CutPrefix(ln, "command: ")
			if !ok {
				if cmd, ok = strings.CutPrefix(ln, "resume: "); !ok {
					continue
				}
			}
			args := strings.Fields(cmd)
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "--add-dir" && filepath.IsAbs(args[i+1]) {
					cands = append(cands, args[i+1])
				}
			}
		}
	}
	return realDirs(cands)
}

func frontmatter(b []byte) []string {
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return nil
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			return lines[1:i]
		}
	}
	return nil
}

func realDirs(cands []string) []string {
	var roots []string
	seen := map[string]bool{}
	for _, c := range cands {
		if c == "" {
			continue
		}
		p, err := filepath.EvalSymlinks(c)
		if err != nil {
			continue
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() || seen[p] {
			continue
		}
		seen[p] = true
		roots = append(roots, p)
	}
	return roots
}

func (e Env) claudeJSON() string {
	if e.ClaudeDir != "" {
		return filepath.Join(e.ClaudeDir, ".claude.json")
	}
	return filepath.Join(e.Home, ".claude.json")
}

// trustClaude は .claude.json の projects["<根>"].hasTrustDialogAccepted を true にする。ほかのキー・値は
// そのまま残す（読んだ JSON の値を組み直さずに書き戻す）。無ければ作る（Claude Code は足りないキーを既定で補う）。
// JSON の object でなければ書かない。
//
// 動いている Claude Code も同じファイルを書くので、古い中身で上書きしないように: 足すものが無ければ書かない。
// 書く直前に読み直し、変わっていれば読み直した中身からやり直す（claudeTries 回で諦めてログに1行）。
// 読み直しから rename までの短い隙間に Claude Code が書いたものは負けうる（受け入れる。docs/decisions.md）。
func trustClaude(e Env) error {
	path := e.claudeJSON()
	roots := realDirs(append(e.trustRoots(), e.addDirs()...))
	for try := 0; try < claudeTries; try++ {
		b, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		out, added, skip := addClaudeTrust(b, roots)
		if skip != "" {
			return e.skipTrust("%s %s（書かない）", path, skip)
		}
		if len(added) == 0 {
			return nil
		}
		claudeRace(path)
		now, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if !bytes.Equal(now, b) {
			continue
		}
		if err := e.writeFile(path, out, modeOr(path, 0o600)); err != nil {
			return err
		}
		e.logf("信頼を足した（Claude Code）: %s", strings.Join(added, " "))
		if len(b) == 0 && e.ClaudeDir != "" {
			return e.symlink(path, filepath.Join(e.Home, ".claude.json"))
		}
		return nil
	}
	return e.skipTrust("%s が読むたびに書き換わる（%d 回。次の起動か andon issue start で足す）", path, claudeTries)
}

const claudeTries = 5

var claudeRace = func(string) {}

func addClaudeTrust(b []byte, roots []string) (out []byte, added []string, skip string) {
	top := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(b)) > 0 {
		if err := json.Unmarshal(b, &top); err != nil || top == nil {
			return nil, nil, "が JSON の object でない"
		}
	}
	projects := map[string]json.RawMessage{}
	if raw, ok := top["projects"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &projects); err != nil || projects == nil {
			return nil, nil, "の projects が object でない"
		}
	}
	for _, root := range roots {
		entry := map[string]json.RawMessage{}
		if raw, ok := projects[root]; ok && string(raw) != "null" {
			if err := json.Unmarshal(raw, &entry); err != nil || entry == nil {
				return nil, nil, fmt.Sprintf("の projects[%q] が object でない", root)
			}
		}
		if string(entry["hasTrustDialogAccepted"]) == "true" {
			continue
		}
		entry["hasTrustDialogAccepted"] = json.RawMessage("true")
		raw, err := marshal(entry, "")
		if err != nil {
			return nil, nil, err.Error()
		}
		projects[root] = raw
		added = append(added, root)
	}
	if len(added) == 0 {
		return nil, nil, ""
	}
	raw, err := marshal(projects, "")
	if err != nil {
		return nil, nil, err.Error()
	}
	top["projects"] = raw
	if out, err = marshal(top, "  "); err != nil {
		return nil, nil, err.Error()
	}
	return append(out, '\n'), added, ""
}

func (e Env) skipTrust(format string, a ...any) error {
	e.logf("信頼を足さない: "+format, a...)
	return nil
}

func marshal(v any, indent string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent != "" {
		enc.SetIndent("", indent)
	}
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func modeOr(path string, def fs.FileMode) fs.FileMode {
	if st, err := os.Stat(path); err == nil {
		return st.Mode().Perm()
	}
	return def
}

var (
	codexProjectRe = regexp.MustCompile(`^\s*\[\s*projects\s*\.\s*("((?:[^"\\]|\\.)*)"|'([^']*)')\s*\]\s*(#.*)?$`)
	codexTableRe   = regexp.MustCompile(`^\s*\[`)
	codexOtherRe   = regexp.MustCompile(`^\s*(\[\s*projects\s*\]|projects\s*(=|\.))`)
)

// codexLineKind は、信頼を足すために config.toml の1行をどう読んだか。TOML を全部は読まず、
// 見出しと projects に触れる行だけを見分ける（書く場所を決めるため。値は codexTrusted が TOML として読む）。
type codexLineKind int

const (
	// codexPlainLine は表の見出しでも projects のキーでもない行（キーと値・空行・注釈）。
	codexPlainLine codexLineKind = iota
	// codexProjectHeader は [projects."<根>"] か [projects.'<根>'] の見出し。key に根を持つ。
	codexProjectHeader
	// codexProjectHeaderBadEscape は [projects."…"] の見出しで、\" と \\ のほかの escape を含むもの（根を読めない）。
	codexProjectHeaderBadEscape
	// codexProjectsTable は [projects] の見出し（この形の projects は読めない）。
	codexProjectsTable
	// codexProjectsKey は projects = … か projects.<x> = … の行。表の外（ファイルの頭）にあるときだけ projects の形で、読めない。
	codexProjectsKey
	// codexOtherHeader はほかの表の見出し。
	codexOtherHeader
)

type codexLine struct {
	kind codexLineKind
	key  string // codexProjectHeader の根
}

// readCodexLine は config.toml の1行を読む。複数行の文字列の中の行は呼び手が除く。
func readCodexLine(ln string) codexLine {
	if m := codexProjectRe.FindStringSubmatch(ln); m != nil {
		if !strings.HasPrefix(m[1], `"`) {
			return codexLine{kind: codexProjectHeader, key: m[3]}
		}
		key, ok := unescapeTOML(m[2])
		if !ok {
			return codexLine{kind: codexProjectHeaderBadEscape}
		}
		return codexLine{kind: codexProjectHeader, key: key}
	}
	table := codexTableRe.MatchString(ln)
	switch {
	case codexOtherRe.MatchString(ln) && table:
		return codexLine{kind: codexProjectsTable}
	case codexOtherRe.MatchString(ln):
		return codexLine{kind: codexProjectsKey}
	case table:
		return codexLine{kind: codexOtherHeader}
	}
	return codexLine{kind: codexPlainLine}
}

// codexProjectHeaders は [projects."<根>"] の見出しの行の番号を根ごとに返す（同じ根が2度あれば最初の行）。
// 読めない行があれば、その行と理由を返す（そのときは書かない）。
func codexProjectHeaders(lines []string) (at map[string]int, bad, why string) {
	inString := multilineStringLines(lines)
	at = map[string]int{}
	top := true
	for i, ln := range lines {
		if inString[i] {
			continue
		}
		switch l := readCodexLine(ln); l.kind {
		case codexProjectHeader:
			top = false
			if _, dup := at[l.key]; !dup {
				at[l.key] = i
			}
		case codexProjectHeaderBadEscape:
			return nil, ln, "の見出しの escape が読めない"
		case codexProjectsTable:
			return nil, ln, "の projects がこの形で読めない"
		case codexProjectsKey:
			if top {
				return nil, ln, "の projects がこの形で読めない"
			}
		case codexOtherHeader:
			top = false
		}
	}
	return at, "", ""
}

func trustCodex(e Env) error {
	path := filepath.Join(e.Home, ".codex", "config.toml")
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	trusted, err := codexTrusted(text)
	if err != nil {
		return e.skipTrust("%s が TOML として読めない（書かない）: %v", path, err)
	}
	lines := strings.Split(text, "\n")
	if text == "" {
		lines = nil
	}
	headers, bad, why := codexProjectHeaders(lines)
	if why != "" {
		return e.skipTrust("%s %s（書かない）: %s", path, why, strings.TrimSpace(bad))
	}
	var added []string
	insert := map[int]bool{}
	var tail []string
	for _, root := range e.trustRoots() {
		at, ok := headers[root]
		switch {
		case ok && trusted[root]:
			continue
		case ok:
			insert[at] = true
		default:
			tail = append(tail, "", fmt.Sprintf("[projects.%s]", quoteTOML(root)), `trust_level = "trusted"`)
		}
		added = append(added, root)
	}
	if len(added) == 0 {
		return nil
	}
	var out []string
	for i, ln := range lines {
		out = append(out, ln)
		if insert[i] {
			out = append(out, `trust_level = "trusted"`)
		}
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 && len(tail) > 0 {
		tail = tail[1:]
	}
	out = append(out, tail...)
	data := strings.Join(out, "\n") + "\n"
	after, err := codexTrusted(data)
	for _, root := range added {
		if _, ok := after[root]; err != nil || !ok {
			return e.skipTrust("%s に足した %s の trust_level が読み直すと見えない（書かない）", path, root)
		}
	}
	if err := e.writeFile(path, []byte(data), modeOr(path, 0o600)); err != nil {
		return err
	}
	e.logf("信頼を足した（Codex）: %s", strings.Join(added, " "))
	return nil
}

func quoteTOML(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func unescapeTOML(s string) (string, bool) {
	if strings.Contains(strings.NewReplacer(`\"`, "", `\\`, "").Replace(s), `\`) {
		return "", false
	}
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(s), true
}

func codexTrusted(text string) (map[string]bool, error) {
	var cfg struct {
		Projects map[string]map[string]any `toml:"projects"`
	}
	if _, err := toml.Decode(strings.TrimPrefix(text, "\ufeff"), &cfg); err != nil {
		return nil, err
	}
	got := map[string]bool{}
	for root, p := range cfg.Projects {
		if _, ok := p["trust_level"]; ok {
			got[root] = true
		}
	}
	return got, nil
}

func multilineStringLines(lines []string) []bool {
	in := make([]bool, len(lines))
	delim := ""
	for i, ln := range lines {
		in[i] = delim != ""
		for rest := ln; ; {
			if delim != "" {
				j := strings.Index(rest, delim)
				if j < 0 {
					break
				}
				rest, delim = rest[j+3:], ""
				continue
			}
			j, d := strings.Index(rest, `"""`), `"""`
			if k := strings.Index(rest, "'''"); k >= 0 && (j < 0 || k < j) {
				j, d = k, "'''"
			}
			if j < 0 {
				break
			}
			rest, delim = rest[j+3:], d
		}
	}
	return in
}
