// Package spawn はエージェントを起動する command（andon open・andon design start・andon issue start）が
// 共有するもの: コマンドを打つ・repo の置き場・worktree と branch を切る・hc の template を確かめる（起動行を読む）・hc run を打つ。
//
// 置き場（docs/contract.md §8）:
//
//	worktree  <セルの repo>/.worktrees/<repo 名>/<slug>-<id>（レビュアーは …-r<回>。置き場の根の .gitignore は *）
//	branch    <slug>/<id>-<タイトルの英字の短い形>。origin/<既定の branch> から --no-track で切る
//	repo      $GHQ_ROOT（無ければ ghq root）/<host/owner/repo>
package spawn

import (
	"andon/internal/fsglob"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	RepoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// NameRe は hc の端末の名前の決まり（a-z 0-9 - _ で32字まで）。
	NameRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	// SlugRe は kanban の root のフォルダ名（schema の project と同じ）。
	SlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
)

// MaxSlug は slug の長さの上限。Chief of Staff の端末の名前 <slug>-cos が NameRe の32字に収まる。
const MaxSlug = 32 - len("-cos")

// Output はコマンドを打ち、stdout を返す（前後の空白を除く）。stderr は失敗のときだけ err に入れる。
func Output(env []string, stdin, name string, args ...string) (string, error) {
	return OutputIn("", env, stdin, name, args...)
}

// OutputIn は dir で Output する。env は今の環境に足す（nil なら今の環境のまま）。
func OutputIn(dir string, env []string, stdin, name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	c.Dir = dir
	if env != nil {
		c.Env = append(os.Environ(), env...)
	}
	c.Stdin = strings.NewReader(stdin)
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

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// GhqRoot は案件の repo の置き場: $GHQ_ROOT、無ければ ghq root。どちらも無ければ誤り。
func GhqRoot() (string, error) {
	if root := os.Getenv("GHQ_ROOT"); root != "" {
		return root, nil
	}
	if out, err := Output(nil, "", "ghq", "root"); err == nil && out != "" {
		return out, nil
	}
	return "", errors.New("GHQ_ROOT が無く ghq root も読めない")
}

// RepoGitDir は、clone の置き場 dir の git の置き場を名指す環境変数 GIT_DIR（dir/.git が在ればそれ、無ければ dir。bare の repo）を返す。
// git -C dir に GIT_DIR を渡すと、git は上のフォルダを辿らない。渡さないと、dir が repo でないとき（作りかけの clone・repo でない
// フォルダを指す symlink・確かめたあとの差し替え）に、外側の repo（GHQ_ROOT を囲む repo）を clone のものとして読み、書く。
// GIT_CEILING_DIRECTORIES は symlink の置き場と確かめたあとの差し替えに効かないので使わない。
// 返す前に 2 つを確かめる。名指した置き場を git が repo として読めること。GIT_DIR を渡さずに git が dir から見つける置き場が、
// 名指した置き場と同じであること。後者で、GIT_DIR を渡すと git が飛ばす所有者の確かめ（safe.directory）を残す。
// dir が相対パスでも、git は -C で移ってから GIT_DIR を読むので、絶対パスに直して名指す。
// GIT_WORK_TREE は渡さないので、git は cwd（-C dir）を作業ツリーの根と見る。git clone は GIT_DIR を写しの先に使うので、clone には渡さない。
func RepoGitDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	gd := abs
	if _, err := os.Lstat(filepath.Join(abs, ".git")); err == nil {
		gd = filepath.Join(abs, ".git")
	}
	env := "GIT_DIR=" + gd
	named, err := revParseGitDir(abs, env)
	if err != nil {
		return "", fmt.Errorf("%s を git の repo として読めない: %v", dir, err)
	}
	found, err := revParseGitDir(abs, "")
	if err != nil {
		return "", fmt.Errorf("%s を git の repo として読めない: %v", dir, err)
	}
	if !samePath(named, found) {
		return "", fmt.Errorf("%s は git の repo の根でない（git が見つけた repo は %s）", dir, found)
	}
	return env, nil
}

// revParseGitDir は dir で git rev-parse --absolute-git-dir を打つ。受け継いだ git の置き場の環境の値は外し、env が空でなければ足す。
func revParseGitDir(dir, env string) (string, error) {
	c := exec.Command("git", "-C", dir, "rev-parse", "--absolute-git-dir")
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k != "GIT_DIR" && k != "GIT_WORK_TREE" && k != "GIT_COMMON_DIR" {
			c.Env = append(c.Env, kv)
		}
	}
	if env != "" {
		c.Env = append(c.Env, env)
	}
	var errb bytes.Buffer
	c.Stderr = &errb
	out, err := c.Output()
	if err != nil {
		if s := strings.TrimSpace(errb.String()); s != "" {
			return "", fmt.Errorf("%w: %s", err, firstLine(s))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func samePath(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

func RepoPath(repo string) (string, error) {
	root, err := GhqRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, repo), nil
}

// TemplateCommand は hc の template name の command（hc templates --json。起動の記録の起動行）と、その template があるか。
func TemplateCommand(name string) (command string, found bool, err error) {
	out, err := Output(nil, "", "hc", "templates", "--json")
	if err != nil {
		return "", false, fmt.Errorf("hc templates に失敗: %v", err)
	}
	var tpls struct {
		Templates []struct {
			Name    string `json:"name"`
			Command string `json:"command"`
		} `json:"templates"`
	}
	if err := json.Unmarshal([]byte(out), &tpls); err != nil {
		return "", false, fmt.Errorf("hc templates の返事が読めない: %v", err)
	}
	for _, t := range tpls.Templates {
		if t.Name == name {
			return t.Command, true, nil
		}
	}
	return "", false, nil
}

type Started struct {
	Address string `json:"address"`
	First   First  `json:"first_message"`
}

// First は hc run の first_message。Started は送ったあと数秒で working になったか
// （null は状態を報告しない program で、誰にも分からない。hc 0.1.17 の terminal.send）。
type First struct {
	Sent    bool   `json:"sent"`
	Started *bool  `json:"started"`
	Reason  string `json:"reason"`
}

// Delivered は最初のメッセージが届いたか: 送れて、動き出さなかった（started=false）のでもない。
// 送れても動き出さなければ、起動の途中で入力を捨てられたとみる（Codex 0.166.0。dispatcher.md §5）。
func (f First) Delivered() bool {
	return f.Sent && (f.Started == nil || *f.Started)
}

// Reason は最初のメッセージが届かなかった理由（無ければ「理由なし」）。
func (s *Started) Reason() string {
	switch {
	case s.First.Sent && !s.First.Delivered():
		return "送ったが動き出さなかった（起動の途中で入力を捨てられたとみる）"
	case s.First.Reason == "":
		return "理由なし"
	}
	return s.First.Reason
}

// FirstLabel は最初のメッセージが届かなかった端末に付けるラベルの名前。値は "false"。
// dispatcher が見回りで拾い、端末が入力を受けられるようになったら最初のメッセージを送って外す（contract.md §8・dispatcher.md §5）。
const FirstLabel = "first_message.sent"

// FirstMessage は担当（andon issue start）と Chief Engineer（andon design start）の最初のメッセージ（課題の2行）。
// skill はプロファイルの command が system prompt に足すので、ここには書かない（ADR-0001 決定 3）。
// dispatcher が送り直すときも同じ文を組む。brief は依頼書の絶対パス。
func FirstMessage(slug, id, brief string) string {
	return fmt.Sprintf("課題 `%s/%s`。\n依頼書は `%s`。", slug, id, brief)
}

// Stacked は積んで起動した課題の最初のメッセージに足す 1 行（先頭の改行つき。ADR-0067 決めたこと 5・7）: 前の課題の PR の
// branch の上で起動したことと、PR を draft で前の課題の branch へ向けて出すこと。
func Stacked(on, branch, base string) string {
	return fmt.Sprintf("\n前の課題 `%s` の PR の branch `%s`（commit %s）の上に積んで起動した。PR は `gh pr create --draft --base %s` で出し、前の課題が main に入るまで rebase しない（載せ替えは `andon issue restack`）。",
		on, branch, short(base), branch)
}

// GuideFile はオーナーが書く担当・レビュアー向けの指針のファイル名（セルの repo の直下。ADR-0012 決めたこと 2）。中身は Andon が書かない。
const GuideFile = "AGENTS.worker.md"

// Guide は指針のファイルがあるときだけ、最初のメッセージに足す1行（先頭の改行つき）を返す。無ければ空。
// 置き場はセルの repo（ANDON_WORKSPACE。既定 /workspace）。Claude・Codex の両方に明示で指す。
func Guide() string {
	ws := os.Getenv("ANDON_WORKSPACE")
	if ws == "" {
		ws = "/workspace"
	}
	p := filepath.Join(ws, GuideFile)
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return ""
	}
	return fmt.Sprintf("\nオーナーの指針 `%s` も読む。", p)
}

// WikiIndex はセルの wiki の目録（セルの repo の wiki/index.md。ADR-0016）。
const WikiIndex = "wiki/index.md"

// Wiki は担当の最初のメッセージに足す、wiki の目録を引く1行（先頭の改行つき）を返す（ADR-0061 決めたこと 11・12）。
// 目録の Entities か Topics の節にページの行（"- " で始まる行）が1つ以上あるときだけ返し、無ければ空。
// andon cell init の雛形は節だけの目録を作るので、目録が在るかでは分けない。足すのは担当だけで、レビュアーと Chief Engineer には足さない。
func Wiki() string {
	ws := os.Getenv("ANDON_WORKSPACE")
	if ws == "" {
		ws = "/workspace"
	}
	p := filepath.Join(ws, WikiIndex)
	b, err := os.ReadFile(p)
	if err != nil || !wikiHasPages(string(b)) {
		return ""
	}
	return fmt.Sprintf("\nセルの wiki の目録 `%s` の Entities と Topics の節を読み、課題に当たるページがあれば読む。", p)
}

func wikiHasPages(index string) bool {
	in := false
	for _, l := range strings.Split(index, "\n") {
		l = strings.TrimRight(l, " \t\r")
		if h, ok := strings.CutPrefix(l, "## "); ok {
			h = strings.TrimSpace(h)
			in = h == "Entities" || h == "Topics"
			continue
		}
		if in && strings.HasPrefix(l, "- ") {
			return true
		}
	}
	return false
}

// SessionLabel は担当・Chief Engineer の端末に付けるラベルの名前。値はハーネスのセッションの id（kanban の session と同じ）。
// hc の template は呼び手の環境変数を渡さないので、template の command・resume の行が andon issue session で読む（ADR-0012 決めたこと 14）。
const SessionLabel = "session"

// SessionRe はセッションの id（小文字の UUID。Claude Code の --session-id・Codex の記録の id）。
var SessionRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// NewSession は Claude Code の --session-id に渡す新しい id（UUID v4）。
func NewSession() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ClaudeRecord は Claude Code のセッションの記録（<claude>/projects/*/<id>.jsonl）があるか。中身は読まない（ADR-0012 決めたこと 11）。
// <claude> は CLAUDE_CONFIG_DIR、無ければ ~/.claude。無ければ探した形を返す。置き場を一覧できなければ誤り（無いと読まない）。
func ClaudeRecord(id string) (string, bool, error) {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".claude")
	}
	pat := filepath.Join(dir, "projects", "*", id+".jsonl")
	m, err := fsglob.Glob(pat)
	if err != nil {
		return pat, false, err
	}
	if len(m) > 0 {
		return m[0], true, nil
	}
	return pat, false, nil
}

// MarkUnsent は端末に FirstLabel=false を付ける（dispatcher に送り直しを預ける）。
func MarkUnsent(addr string) error {
	_, err := Output(nil, "", "hc", "label", addr, FirstLabel+"=false")
	return err
}

// TemplatesDir は hc の template（プロファイル）の置き場。boot が ~/.config/herdr-core/templates に生成する。
func TemplatesDir() string {
	return filepath.Join(os.Getenv("HOME"), ".config", "herdr-core", "templates")
}

// WithBody は hc run <template> <msg> が端末に届ける最初のメッセージと同じ文を返す: template の本文（frontmatter の後ろ）、空行、msg。
// hc send は本文を足さないので、届かなかった最初のメッセージを hc send で送り直す文（オーナーへの案内・dispatcher の送り直し）はこれで組む。
// template が読めない・本文が空なら msg だけ。
func WithBody(template, msg string) string {
	b, err := os.ReadFile(filepath.Join(TemplatesDir(), template+".md"))
	if err != nil {
		return msg
	}
	body := string(b)
	if rest, ok := strings.CutPrefix(body, "---\n"); ok {
		if _, after, found := strings.Cut(rest, "\n---\n"); found {
			body = after
		}
	}
	if body = strings.TrimSpace(body); body == "" {
		return msg
	}
	return body + "\n\n" + msg
}

// 機械の送り手の名前。dispatcher と gate（andon issue merge の差し戻し）は端末の外から hc send するので、文に hc の包み
// （<hc from=…>）が付かず、受け手のセッションログではオーナーが打った文と同じ印（origin.kind: human）になる。
// andon issue resume の最初のメッセージ（resume）も同じで、ハーネスのセッションの続きに入るので、セッションの最初の文として位置で外せない。
// そこで担当・レビュアーへ送る文の先頭に、送り手の名前を角括弧で1つ置く（Mark）。オーナーの文を抜く処理はこの印で外す（Marked）。
const (
	FromDispatcher = "dispatcher"
	FromGate       = "gate"
	FromResume     = "resume"
)

var machineFrom = []string{FromDispatcher, FromGate, FromResume}

// Mark は msg の先頭に送り手 from の印（"[<from>] "）を置いた文。文の中身は変えない。
func Mark(from, msg string) string {
	return "[" + from + "] " + msg
}

// Marked は s が機械の送り手の印（Mark）で始まる文か。先頭の空白は見ない。
func Marked(s string) bool {
	s = strings.TrimLeft(s, " \t\r\n")
	for _, f := range machineFrom {
		if strings.HasPrefix(s, "["+f+"] ") {
			return true
		}
	}
	return false
}

// SendCommand は届かなかった最初のメッセージを手で送る行（hc send <addr> '<本文つきの文>'）。オーナーがそのまま shell に貼れるよう、
// 文は POSIX シェルの単引用符で包む（本文の `…` や $ を展開させず、改行は改行のまま渡す）。msg は hc run に渡した課題の文。
func SendCommand(addr, template, msg string) string {
	return "hc send " + addr + " '" + strings.ReplaceAll(WithBody(template, msg), "'", `'\''`) + "'"
}

// ResendHint は最初のメッセージが届かなかった端末 addr に FirstLabel を付け、オーナーか Chief of Staff への案内を返す。
// 送り直しは dispatcher に預ける（画面が入力を受けられるようになれば次の見回りで送る）。付けられなければ手で送る案内だけにする。
// 手で送る行は SendCommand（template の本文つき）で、案内の最後に置く。
func ResendHint(addr, template, msg string) string {
	if err := MarkUnsent(addr); err != nil {
		return fmt.Sprintf("ラベル %s を付けられず（%v）、dispatcher は送り直さない。hc read %s で画面を読み、答えてから手で送る: %s", FirstLabel, err, addr, SendCommand(addr, template, msg))
	}
	return "dispatcher が見回りで送り直す（画面が入力を受けられるようになれば。信頼の画面などは App のその tab で答える）。急ぐときだけ手で: " + SendCommand(addr, template, msg)
}

// Run は hc run --json --bg --outlive-parent --no-notify で template を起動する（contract.md §8 の起動のしかた）。
// --no-notify: 止まった・終わったは dispatcher が hc から拾う。labels は "k=v" の並び。
func Run(name string, labels []string, cwd, template, msg string) (*Started, error) {
	return run(false, name, labels, cwd, template, msg)
}

// RunKeep は Run に --keep を付ける（herdr-core が端末を失ったあとに戻す端末。Chief of Staff。ADR-0082 決めたこと 12）。
func RunKeep(name string, labels []string, cwd, template, msg string) (*Started, error) {
	return run(true, name, labels, cwd, template, msg)
}

func run(keep bool, name string, labels []string, cwd, template, msg string) (*Started, error) {
	args := []string{"run", "--json", "--bg", "--outlive-parent", "--no-notify"}
	if keep {
		args = append(args, "--keep")
	}
	args = append(args, "--name", name)
	for _, l := range labels {
		args = append(args, "--label", l)
	}
	args = append(args, "--cwd", cwd, template, msg)
	out, err := Output(nil, "", "hc", args...)
	if err != nil {
		return nil, fmt.Errorf("hc run に失敗: %v", err)
	}
	var s Started
	if err := json.Unmarshal([]byte(out), &s); err != nil || s.Address == "" {
		return nil, fmt.Errorf("hc run の返事に address が無い: %s", out)
	}
	return &s, nil
}

type Worktree struct{ RepoDir, Path, Branch string }

// NewWorktree は origin の既定の branch の最新から、upstream の無い branch と worktree を切る。
func NewWorktree(repoDir, slug, id, title string) (*Worktree, error) {
	return newWorktree(repoDir, slug, id, title, nil)
}

// Onto は積んで起動するときの切り口: 前の課題の PR の branch と、gate が通したその head の commit（ADR-0067 決めたこと 5）。
type Onto struct{ Branch, Commit string }

// NewWorktreeOn は、前の課題の PR の branch（onto.Branch）を origin から取り直し、その先が onto.Commit のときだけ、
// その commit から upstream の無い branch と worktree を切る（積んで起動する。ADR-0067 決めたこと 5）。
// 先が違えば（前の課題の PR が gate の通したあとに動いた）、何も作らずに理由を返す。
func NewWorktreeOn(repoDir, slug, id, title string, onto Onto) (*Worktree, error) {
	return newWorktree(repoDir, slug, id, title, &onto)
}

// short は commit の頭 12 字（短い値はそのまま）。
func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func newWorktree(repoDir, slug, id, title string, onto *Onto) (*Worktree, error) {
	g := func(args ...string) (string, error) {
		return Output(nil, "", "git", append([]string{"-c", "url.https://github.com/.insteadOf=git@github.com:", "-C", repoDir}, args...)...)
	}
	start := ""
	if onto != nil {
		ref := "refs/remotes/origin/" + onto.Branch
		if _, err := g("check-ref-format", "--branch", onto.Branch); err != nil || strings.HasPrefix(onto.Branch, "-") {
			return nil, fmt.Errorf("前の課題の branch 名が不正: %s", onto.Branch)
		}
		if _, err := g("fetch", "-q", "origin", "+refs/heads/"+onto.Branch+":"+ref); err != nil {
			return nil, fmt.Errorf("前の課題の branch origin/%s を fetch できない（%s）", onto.Branch, repoDir)
		}
		tip, err := g("rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if err != nil || strings.TrimSpace(tip) != onto.Commit {
			return nil, fmt.Errorf("前の課題の branch origin/%s の先（%s）が gate の通した commit（%s）と違う。起動しない", onto.Branch, short(strings.TrimSpace(tip)), short(onto.Commit))
		}
		start = onto.Commit
	}
	sym, err := g("ls-remote", "--symref", "origin", "HEAD")
	def := ""
	for _, ln := range strings.Split(sym, "\n") {
		if f := strings.Fields(ln); len(f) == 3 && f[0] == "ref:" && f[2] == "HEAD" && strings.HasPrefix(f[1], "refs/heads/") {
			def = strings.TrimPrefix(f[1], "refs/heads/")
		}
	}
	if err != nil || def == "" {
		return nil, defaultBranchError(repoDir, err)
	}
	if _, err := g("fetch", "-q", "origin", "+refs/heads/"+def+":refs/remotes/origin/"+def); err != nil {
		return nil, fmt.Errorf("origin/%s を fetch できない（%s）", def, repoDir)
	}
	branch := BranchName(slug, id, title)
	if _, err := g("check-ref-format", "--branch", branch); err != nil {
		return nil, fmt.Errorf("branch 名が不正: %s", branch)
	}
	if _, err := g("show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return nil, fmt.Errorf("branch %s がもうある", branch)
	}
	// origin にだけある同名の branch（clone が fetch していないもの）も見る。担当の push がぶつからないように
	if out, err := g("ls-remote", "--heads", "origin", "refs/heads/"+branch); err != nil {
		return nil, fmt.Errorf("origin の branch を確かめられない（%s）", repoDir)
	} else if out != "" {
		return nil, fmt.Errorf("branch %s が origin にもうある", branch)
	}
	path := WorktreePath(repoDir, slug, id)
	if _, err := os.Lstat(path); err == nil {
		return nil, fmt.Errorf("worktree の置き場がもうある: %s", path)
	}
	if err := MakeWorktreeDir(path); err != nil {
		return nil, err
	}
	if start == "" {
		start = "refs/remotes/origin/" + def
	}
	if _, err := g("worktree", "add", "-q", "--no-track", "-b", branch, path, start); err != nil {
		return nil, fmt.Errorf("worktree を作れない: %s", path)
	}
	return &Worktree{RepoDir: repoDir, Path: path, Branch: branch}, nil
}

// authFailure は git の stderr が認証の失敗らしいとき真（credential helper が未設定・token が無効・権限が無い）。
var authFailure = regexp.MustCompile(`(?i)could not read (username|password)|authentication failed|terminal prompts disabled|permission denied|invalid credentials|repository not found|returned error: 40[13]`)

// defaultBranchError は origin の既定の branch を引けなかった失敗の文。git の stderr（Output が err に入れた1行）を添え、
// 認証が原因らしいときは gh auth status・gh auth setup-git を案内する（セルで gh auth setup-git が未実行のとき、原因が文言に出ない）。
func defaultBranchError(repoDir string, cause error) error {
	msg := fmt.Sprintf("origin の既定の branch が分からない（%s）", repoDir)
	if cause != nil {
		msg += ": " + cause.Error()
	}
	if cause != nil && authFailure.MatchString(cause.Error()) {
		msg += "。認証が原因らしい: gh auth status でログインを確かめ、gh auth setup-git で git の資格情報を gh にする（boot が起動のたびに打つ。gh auth login のあと andon boot を打ち直してもよい）"
	}
	return errors.New(msg)
}

// BranchName は担当の branch の名前: <slug>/<id>-<タイトルの英字の短い形>（タイトルに英字が無ければ <slug>/<id>）。
func BranchName(slug, id, title string) string {
	branch := slug + "/" + id
	if short := ShortTitle(title); short != "" {
		branch += "-" + short
	}
	return branch
}

// WorktreeHome は worktree の置き場の根: <セルの repo>/.worktrees（ANDON_WORKSPACE。既定 /workspace。ADR-0012 決めたこと 6）。
// セルの repo は delegate.Workspace と同じ決まりで引く（delegate が spawn を読むので、ここでは環境変数を直に読む）。
func WorktreeHome() string {
	ws := os.Getenv("ANDON_WORKSPACE")
	if ws == "" {
		ws = "/workspace"
	}
	return filepath.Join(ws, ".worktrees")
}

// LegacyWorktreeHome は旧の置き場の根 ~/.herdr/worktrees（andon issue finish が片付けるときだけ受ける）。
func LegacyWorktreeHome() string {
	return filepath.Join(os.Getenv("HOME"), ".herdr", "worktrees")
}

// WorktreePath は <置き場の根>/<repo 名>/<slug>-<id>（andon issue finish が片付ける置き場と同じ）。
func WorktreePath(repoDir, slug, id string) string {
	return filepath.Join(WorktreeHome(), filepath.Base(repoDir), slug+"-"+id)
}

// ReviewerWorktreePath はレビュアーの detached worktree: <置き場の根>/<repo 名>/<slug>-<id>-r<回>。
func ReviewerWorktreePath(repoDir, slug, id string, round int) string {
	return fmt.Sprintf("%s-r%d", WorktreePath(repoDir, slug, id), round)
}

// MakeWorktreeDir は worktree path の親を作り、置き場の根に .gitignore（*）が無ければ書く
// （セルの repo の git status に出さない。セルの追跡される .gitignore は触らない）。
func MakeWorktreeDir(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	ignore := filepath.Join(WorktreeHome(), ".gitignore")
	if _, err := os.Lstat(ignore); err == nil {
		return nil
	}
	return os.WriteFile(ignore, []byte("*\n"), 0o644)
}

// Remove は NewWorktree が作ったものを戻す（起動できなかったとき。やり直せるように）。
func (w *Worktree) Remove() {
	Output(nil, "", "git", "-C", w.RepoDir, "worktree", "remove", "--force", w.Path) //nolint:errcheck // 戻しは試すだけで、先の失敗を返す
	Output(nil, "", "git", "-C", w.RepoDir, "branch", "-D", w.Branch)                //nolint:errcheck // 戻しは試すだけで、先の失敗を返す
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// ShortTitle はタイトルの英字の短い形: ASCII の英数字以外を - にして小文字・30字まで（日本語だけのタイトルなら空）。
func ShortTitle(title string) string {
	s := strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if len(s) > 30 {
		s = strings.TrimRight(s[:30], "-")
	}
	return s
}
