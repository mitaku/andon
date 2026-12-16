// Package create は andon project create [slug]: セルの repo に projects/<slug>/ を立てる（ADR-0004 決めたこと 1 の予約名）。
//
//	projects/<slug>/kanban/      kanban（`kanban init` で作る。prefix と repos を渡す）
//	projects/<slug>/project.json 下書き（version・project〈タイトル・接頭字〉・repos・repo があれば signals。delegation は無し＝無委譲）。commit しない
//	projects/<slug>/AGENTS.md    薄い地図の見出しだけ
//	repos の clone               ghq get（GHQ_ROOT の下に無いものだけ）
//
// 引数で足りないもの（slug・repos・prefix・タイトル）は、端末なら既定値を示して順に聞く。端末でなければ聞かない:
// slug が無ければ止まり、ほかは既定（repos は無し・prefix は slug の頭文字・タイトルは slug）。
// projects/<slug> が既にあれば何も変えずに止まる。役の端末（hc のラベル role= か issue=）では打てない。
// セルのほかのプロジェクトが同じ接頭字を使っていれば、何も作らずに止まる（ADR-0069 決めたこと 3）。
package create

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/dispatcher"
	"andon/internal/flock"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

const Usage = "usage: andon project create [slug] [--repo <host>/<owner>/<repo>]… [--prefix X] [--title <タイトル>]\n" +
	"オーナーがセルの repo（ANDON_WORKSPACE。既定 /workspace）で打つ。projects/<slug>/ に kanban（projects/<slug>/kanban/）・project.json の下書き・\n" +
	"AGENTS.md の雛形を作り、repo を ghq get で追加する（無いものだけ）。project.json と AGENTS.md は commit しない（オーナーが見て commit する）。\n" +
	"repo が 1 つ以上あれば、下書きの signals に main の CI の失敗を読む 1 行（github-ci・now）を入れる（要らなければ commit の前に消す）。\n" +
	"足りない引数は、端末なら既定値を示して順に聞く（repos は 1 行に 1 つ、空行で終わり）。端末でなければ聞かない:\n" +
	"slug が無ければ止まり、ほかは既定（repos 無し・prefix は slug の頭文字・タイトルは slug）。\n" +
	"slug は英小文字・数字・_・-（28字まで）。projects/<slug> が既にあれば何も変えずに止まる。役の端末（hc のラベル role= か issue=）では打てない。\n" +
	"セルのほかのプロジェクト（projects/*/kanban/config.yaml の prefix か projects/*/project.json の project.prefix）が同じ接頭字を使っていれば、\n" +
	"何も作らずに止まる（既定の接頭字が重なっても替えない。--prefix で別の接頭字を渡す。端末なら聞き直す）。相手のファイルが読めないときも止まる。\n" +
	"同時に打った andon project create は、確かめから書き終えるまでを1つずつ進める（後のものは1行出して待つ）。\n" +
	"kanban を作ったあと、dispatcher の置き場が kanban の数に合わなければ、見回りの終わりを待って起動し直す。\n"

const (
	exitFail  = 1
	exitUsage = 2
)

var (
	slugRe   = spawn.SlugRe // schema の project と同じ
	prefixRe = regexp.MustCompile(`^[A-Z][A-Z0-9]*$`)
)

var isTerminal = spawn.IsTerminal

// input は引数で渡されたもの（空は渡されていない。repos は hasRepo で見分ける）。
type input struct {
	slug    string
	repos   []string
	prefix  string
	title   string
	hasRepo bool
}

func parse(args []string) (*input, error) {
	in := &input{}
	for rest := args; len(rest) > 0; {
		switch a := rest[0]; a {
		case "--repo", "--prefix", "--title":
			if len(rest) < 2 {
				return nil, fmt.Errorf("%s に値が無い", a)
			}
			v := rest[1]
			switch a {
			case "--repo":
				in.repos, in.hasRepo = append(in.repos, v), true
			case "--prefix":
				in.prefix = v
			case "--title":
				in.title = v
			}
			rest = rest[2:]
		default:
			if strings.HasPrefix(a, "-") || in.slug != "" {
				return nil, fmt.Errorf("知らない引数: %s", a)
			}
			in.slug, rest = a, rest[1:]
		}
	}
	return in, nil
}

// DefaultPrefix は slug の - で区切った頭文字を英大文字にしたもの（英字で始まるまで頭を落とす。何も残らなければ P）。
func DefaultPrefix(slug string) string {
	var b strings.Builder
	for _, part := range strings.Split(slug, "-") {
		if part != "" {
			b.WriteRune(unicode.ToUpper(rune(part[0])))
		}
	}
	p := strings.TrimLeftFunc(b.String(), func(r rune) bool { return r < 'A' || r > 'Z' })
	if p == "" {
		return "P"
	}
	return p
}

func checkSlug(s string) error {
	if !slugRe.MatchString(s) || len(s) > spawn.MaxSlug {
		return fmt.Errorf("slug は英小文字・数字・_・-（英小文字か数字で始まる・%d字まで）: %q", spawn.MaxSlug, s)
	}
	return nil
}

func checkRepos(rs []string) error {
	for _, r := range rs {
		if !spawn.RepoRe.MatchString(r) {
			return fmt.Errorf("repo は <host>/<owner>/<repo>: %q", r)
		}
	}
	s := slices.Clone(rs)
	slices.Sort(s)
	if len(slices.Compact(s)) != len(rs) {
		return errors.New("同じ repo が2つある")
	}
	return nil
}

// taken は、セルのプロジェクトが使っている接頭字から、使っている slug への表（ADR-0069 決めたこと 3）。
type taken map[string][]string

// holders は接頭字 p を使っている projects/<slug> を並べる（無ければ空）。
func (t taken) holders(p string) string {
	var out []string
	for _, s := range t[p] {
		out = append(out, "projects/"+s)
	}
	return strings.Join(out, "・")
}

// errTaken は接頭字 p が重なったときの断りの1行（相手の slug と --prefix を出す）。
func (t taken) errTaken(p string) error {
	return fmt.Errorf("接頭字 %s は %s が使っている（課題の id が重なる）。何も作っていない。--prefix <別の接頭字> を付けて打ち直す", p, t.holders(p))
}

// readTaken は projects/*/kanban/config.yaml の prefix と projects/*/project.json の project.prefix を読む。
// prefix の行が無い config.yaml は kanban の既定の W と読む。project.json は commit の前の下書きも相手にするので、
// git の HEAD でなくディスクのファイルを読む。どちらかが在るのに読めなければ、そのファイルの名前を出して止める
// （重なりを確かめられないまま作らない）。ディレクトリでないもの・どちらのファイルも無いものは相手にしない。
func readTaken(projects string) (taken, error) {
	ents, err := os.ReadDir(projects)
	if err != nil {
		return nil, fmt.Errorf("%s が読めないので、接頭字の重なりを確かめられない。何も作っていない: %v", projects, err)
	}
	t := taken{}
	add := func(p, slug string) {
		if p != "" && !slices.Contains(t[p], slug) {
			t[p] = append(t[p], slug)
		}
	}
	unreadable := func(rel string, err error) error {
		return fmt.Errorf("projects/%s が読めないので、接頭字の重なりを確かめられない。何も作っていない（直すか退けてから打ち直す）: %v", rel, err)
	}
	for _, e := range ents {
		slug := e.Name()
		dir := filepath.Join(projects, slug)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		rel := filepath.Join(slug, "kanban", "config.yaml")
		if _, err := os.Lstat(filepath.Join(projects, rel)); err == nil {
			cfg, err := ledger.ReadConfig(filepath.Join(dir, "kanban"))
			if err != nil {
				return nil, unreadable(rel, err)
			}
			p := "W" // kanban の既定（prefix の行が無い config.yaml）
			if cfg.HasPrefix {
				p = cfg.Prefix
			}
			add(p, slug)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, unreadable(rel, err)
		}
		rel = filepath.Join(slug, "project.json")
		b, err := os.ReadFile(filepath.Join(projects, rel))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, unreadable(rel, err)
		}
		var pj struct {
			Project *struct {
				Prefix *string `json:"prefix"`
			} `json:"project"`
		}
		if err := json.Unmarshal(b, &pj); err != nil {
			return nil, unreadable(rel, err)
		}
		if pj.Project != nil && pj.Project.Prefix != nil {
			add(*pj.Project.Prefix, slug)
		}
	}
	return t, nil
}

type asker struct {
	r *bufio.Reader
	w io.Writer
}

func (a *asker) line(prompt string) (string, error) {
	fmt.Fprint(a.w, prompt)
	s, err := a.r.ReadString('\n')
	if err != nil && (err != io.EOF || s == "") {
		return "", errors.New("入力が途中で終わった")
	}
	return strings.TrimSpace(s), nil
}

// ask は既定値 def を示して聞き、check を通るまで聞き直す。空の答えは def。
func (a *asker) ask(label, def string, check func(string) error) (string, error) {
	for {
		prompt := label + ": "
		if def != "" {
			prompt = fmt.Sprintf("%s [%s]: ", label, def)
		}
		s, err := a.line(prompt)
		if err != nil {
			return "", err
		}
		if s == "" {
			s = def
		}
		if err := check(s); err != nil {
			fmt.Fprintf(a.w, "  %v\n", err)
			continue
		}
		return s, nil
	}
}

func (a *asker) repos() ([]string, error) {
	fmt.Fprintln(a.w, "書いてよい repo（<host>/<owner>/<repo>。1 行に 1 つ、空行で終わり。無ければそのまま空行）:")
	var out []string
	for {
		s, err := a.line("  repo: ")
		if err != nil {
			return nil, err
		}
		if s == "" {
			return out, nil
		}
		if err := checkRepos(append(slices.Clone(out), s)); err != nil {
			fmt.Fprintf(a.w, "  %v\n", err)
			continue
		}
		out = append(out, s)
	}
}

// fill は足りないものを聞く（端末のとき）か既定で埋める（端末でないとき）。聞いたら最後に確かめる。
// t はセルのプロジェクトが使っている接頭字。聞くときは重なる接頭字を受けずに聞き直し、重なる既定は示さない
// （ADR-0069 決めたこと 3）。聞かないときの重なりは Main が断る（既定を別の字に替えない）。
func fill(in *input, a *asker, t taken) error {
	checkPrefix := func(s string) error {
		if !prefixRe.MatchString(s) {
			return fmt.Errorf("prefix は英大文字で始まる英大文字・数字: %q", s)
		}
		return nil
	}
	checkTitle := func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("タイトルが空")
		}
		// タイトルは AGENTS.md の 1 行目の見出しになる（改行で本文を足させない）
		if strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return errors.New("タイトルに改行や制御文字がある（1 行で）")
		}
		return nil
	}
	asked := false
	var err error
	if in.slug == "" {
		if a == nil {
			return errors.New("slug が無い（端末でないので聞かない）。andon project create <slug> と打つ")
		}
		if in.slug, err = a.ask("slug（英小文字・数字・_・-・28字まで。projects/<slug> になる）", "", checkSlug); err != nil {
			return err
		}
		asked = true
	}
	if err := checkSlug(in.slug); err != nil {
		return err
	}
	if !in.hasRepo && a != nil {
		if in.repos, err = a.repos(); err != nil {
			return err
		}
		asked = true
	}
	if err := checkRepos(in.repos); err != nil {
		return err
	}
	if in.prefix == "" {
		in.prefix = DefaultPrefix(in.slug)
		if a != nil {
			def := in.prefix
			if len(t[def]) > 0 {
				def = ""
			}
			free := func(s string) error {
				if err := checkPrefix(s); err != nil {
					return err
				}
				if len(t[s]) > 0 {
					return fmt.Errorf("接頭字 %s は %s が使っている（課題の id が重なる）。別の接頭字にする", s, t.holders(s))
				}
				return nil
			}
			if in.prefix, err = a.ask("課題の id の接頭字（prefix）", def, free); err != nil {
				return err
			}
			asked = true
		}
	}
	if err := checkPrefix(in.prefix); err != nil {
		return err
	}
	if in.title == "" {
		in.title = in.slug
		if a != nil {
			if in.title, err = a.ask("タイトル（オーナーに見せる名前）", in.title, checkTitle); err != nil {
				return err
			}
			asked = true
		}
	}
	if err := checkTitle(in.title); err != nil {
		return err
	}
	if !asked {
		return nil
	}
	repos := "無し"
	if len(in.repos) > 0 {
		repos = strings.Join(in.repos, " ")
	}
	fmt.Fprintf(a.w, "\nprojects/%s/ を作る: タイトル %s・prefix %s・repos %s\n", in.slug, in.title, in.prefix, repos)
	ok, err := a.ask("作りますか（y/n）", "y", func(s string) error {
		if s != "y" && s != "n" {
			return errors.New("y か n")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if ok != "y" {
		return errCanceled
	}
	return nil
}

var errCanceled = errors.New("取り消した。何も作っていない")

// Draft は project.json の下書き（delegation は無し＝無委譲）。Andon が読むのと同じ検査を通したものだけを返す。
// repo があれば、main の CI の失敗を now で読む 1 行を signals に入れる（ADR-0051 決めたこと 4）。
// その行に repo は書かない（repos の全部を読む）。issue の出所は入れない。
func Draft(slug, title, prefix string, repos []string) ([]byte, error) {
	if repos == nil {
		repos = []string{}
	}
	p := delegate.Project{Version: 1, Project: delegate.ProjectInfo{Title: title, Prefix: prefix}, Repos: repos}
	if len(repos) > 0 {
		p.Signals = []delegate.Signal{{Source: "github-ci", Weight: "now"}}
	}
	b, err := contract.Encode(contract.SchemaProject, p)
	if err != nil {
		return nil, fmt.Errorf("project.json の下書きが schema に合わない: %v", err)
	}
	if _, err := delegate.ParseProject(b, slug); err != nil {
		return nil, fmt.Errorf("project.json の下書きが Andon の検査に通らない: %v", err)
	}
	return b, nil
}

// AgentsMD は AGENTS.md の雛形（薄い地図の見出しだけ。ADR-0004 決めたこと 1）。
func AgentsMD(title string) []byte {
	return []byte("# " + title + "\n\n" +
		"## 何のプロジェクトか\n\n" +
		"## どこに何があるか\n\n" +
		"## 毎回要る決まり\n\n" +
		"## Chief of Staff\n")
}

func isClone(path string) bool {
	top, err := spawn.Output(nil, "", "git", "-C", path, "rev-parse", "--show-toplevel")
	if err != nil {
		return false
	}
	a, err1 := filepath.EvalSymlinks(top)
	b, err2 := filepath.EvalSymlinks(path)
	return err1 == nil && err2 == nil && a == b
}

// fetch は repos のうち clone の無いものを ghq get で追加する。追加した repo を返す。
// 置き場に clone でないもの（空のディレクトリなど）があれば追加せずに止まる（issue start が使えない repo を project.json に載せない）。
// 追加したあとも clone になっていなければ止まる。
func fetch(repos []string, stderr io.Writer) ([]string, error) {
	if len(repos) == 0 {
		return nil, nil
	}
	root, err := spawn.GhqRoot()
	if err != nil {
		return nil, err
	}
	var got []string
	for _, r := range repos {
		path := filepath.Join(root, r)
		if _, err := os.Lstat(path); err == nil {
			if isClone(path) {
				continue
			}
			return got, fmt.Errorf("%s があるが git の clone でない（中身を確かめて退けるか、clone し直す）", path)
		}
		c := exec.Command("ghq", "get", r)
		c.Stdout, c.Stderr = stderr, stderr
		if err := c.Run(); err != nil {
			return got, fmt.Errorf("ghq get %s が落ちた: %v", r, err)
		}
		if !isClone(path) {
			return got, fmt.Errorf("ghq get %s のあとも %s が git の clone でない（GHQ_ROOT と ghq root が同じか確かめる）", r, path)
		}
		got = append(got, r)
	}
	return got, nil
}

// writeNew は path を新しく作って書く（あれば書かない。オーナーが先に置いたものを上書きしない）。
func writeNew(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close() //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		return err
	}
	return f.Close()
}

// quote は POSIX シェルの 1 語にする（案内のコマンドをそのまま貼れるように）。
func quote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%+=:,./_-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	in, err := parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "andon project create: %v\n%s", err, Usage)
		return exitUsage
	}
	if err := delegate.AgentTerminal("project.json を書くのはオーナーだけ。オーナーの端末で打つ"); err != nil {
		fmt.Fprintf(stderr, "andon project create: %v\n", err)
		return exitFail
	}
	ws := delegate.Workspace()
	projects := filepath.Join(ws, "projects")
	if st, err := os.Stat(projects); err != nil || !st.IsDir() {
		fmt.Fprintf(stderr, "andon project create: %s が無い（セルの repo で打つ。ANDON_WORKSPACE）\n", projects)
		return exitFail
	}
	var a *asker
	if f, ok := stdin.(*os.File); ok && isTerminal(f) {
		a = &asker{r: bufio.NewReader(stdin), w: stderr}
	}
	exists := func() bool {
		_, err := os.Lstat(filepath.Join(projects, in.slug))
		return err == nil
	}
	// 聞く前に分かるなら聞かずに止める
	if in.slug != "" && checkSlug(in.slug) == nil && exists() {
		fmt.Fprintf(stderr, "andon project create: projects/%s が既にある。何も変えていない（そのまま使うなら andon open %s）\n", in.slug, in.slug)
		return exitFail
	}
	// 接頭字の重なりは、聞く前と、何かを作る前（ghq get より前）に確かめる（ADR-0069 決めたこと 3）
	t, err := readTaken(projects)
	if err != nil {
		fmt.Fprintf(stderr, "andon project create: %v\n", err)
		return exitFail
	}
	if in.prefix != "" && len(t[in.prefix]) > 0 {
		fmt.Fprintf(stderr, "andon project create: %v\n", t.errTaken(in.prefix))
		return exitFail
	}
	if err := fill(in, a, t); errors.Is(err, errCanceled) {
		fmt.Fprintf(stderr, "andon project create: %v\n", err)
		return exitFail
	} else if err != nil {
		fmt.Fprintf(stderr, "andon project create: %v\n", err)
		return exitUsage
	}
	// 確かめから kanban と project.json を書き終えるまでを、ほかの andon project create と1つずつにする。
	// 同時に打った2つが、どちらも相手の接頭字を読む前に確かめを通って重ねないため（ADR-0069 決めたこと 3）
	unlock, err := lockCreate(stderr)
	if err != nil {
		fmt.Fprintf(stderr, "andon project create: %v。何も作っていない\n", err)
		return exitFail
	}
	rc := func() int {
		defer unlock()
		if exists() {
			fmt.Fprintf(stderr, "andon project create: projects/%s が既にある。何も変えていない（そのまま使うなら andon open %s）\n", in.slug, in.slug)
			return exitFail
		}
		// 聞いている間か鍵を待つ間にほかのプロジェクトができていても重ねない。端末でなく既定が重なったときもここで断る
		t, err := readTaken(projects)
		if err != nil {
			fmt.Fprintf(stderr, "andon project create: %v\n", err)
			return exitFail
		}
		if len(t[in.prefix]) > 0 {
			fmt.Fprintf(stderr, "andon project create: %v\n", t.errTaken(in.prefix))
			return exitFail
		}
		draft, err := Draft(in.slug, in.title, in.prefix, in.repos)
		if err != nil {
			fmt.Fprintf(stderr, "andon project create: %v\n", err)
			return exitFail
		}
		if err := create(ws, in, draft, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "andon project create: %v\n", err)
			return exitFail
		}
		return 0
	}()
	if rc != 0 {
		return rc
	}
	placeDispatcher(ws, stdout, stderr)
	return 0
}

// createLock は、セルの andon project create を1つずつにする鍵のファイル（dispatcher の控えと同じ state の置き場。
// セルの repo に鍵のファイルを残さない）。
func createLock() string {
	return filepath.Join(filepath.Dir(filepath.Dir(dispatcher.StatePath("x"))), "project-create.lock")
}

// lockWaiting は、ほかの andon project create が鍵を持っていて待つときに呼ぶ（待つ間を作る検査だけが差し替える）。
var lockWaiting = func() {}

// lockCreate は鍵を取る。ほかが持っていれば1行知らせて、外れるまで待つ。
func lockCreate(stderr io.Writer) (func(), error) {
	unlock, err := flock.TryLock(createLock())
	if !errors.Is(err, flock.ErrBusy) {
		return unlock, err
	}
	fmt.Fprintln(stderr, "andon project create: ほかの andon project create が終わるのを待つ（接頭字の重なりを確かめ直すため）")
	lockWaiting()
	return flock.Lock(createLock())
}

// executable は自分の実行ファイルのパス。置き直す道を通す検査だけが andon の名前のパスに差し替える。
var executable = os.Executable

// placeDispatcher は kanban を足したあと dispatcher の置き場を今の kanban の数に合わせる（dispatcher.Ensure。#98）。
// 合わせられなくても kanban はできているので止めない（次の Chief of Staff のフックか boot が合わせる）。
// dispatcher.EnsureAfterCreate は andon のバイナリでなければ起動しない（go test のバイナリを渡しても dispatcher.ErrNotAndon）。
func placeDispatcher(ws string, stdout, stderr io.Writer) {
	self, err := executable()
	if err == nil {
		var did string
		waiting := func() {
			fmt.Fprintln(stderr, "andon project create: dispatcher の見回りが終わるのを待ってから置き場を合わせる（Ctrl-C で抜けてよい。kanban はできている。次の Chief of Staff のフックか boot が合わせる）")
		}
		if did, err = dispatcher.EnsureAfterCreate(self, ws, 5*time.Second, waiting); err == nil && did != "" {
			fmt.Fprintf(stdout, "%s\n", did)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "andon project create: dispatcher の置き場を確かめられなかった（次の Chief of Staff のフックか boot で合わせる）: %v\n", err)
	}
}

func create(ws string, in *input, draft []byte, stdout, stderr io.Writer) error {
	// repo を先に追加する（落ちたら projects/<slug> は作らない）
	got, err := fetch(in.repos, stderr)
	for _, r := range got {
		fmt.Fprintf(stdout, "追加した: %s（ghq get）\n", r)
	}
	if err != nil {
		return fmt.Errorf("%v。projects/%s は作っていない", err, in.slug)
	}
	rel := filepath.Join("projects", in.slug)
	dir := filepath.Join(ws, rel)
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	// ここから先で落ちたら、この command が作ったものだけを退ける。途中でオーナーが置いたものは残す
	// （projects/<slug> は空になったときだけ消す）。
	// 退けるときは os.Remove だけ（再帰で消さない）。ディレクトリは空のときだけ消えるので、中にオーナーが置いたものは残る。
	var made []string
	undo := func(err error) error {
		for i := len(made) - 1; i >= 0; i-- {
			_ = os.Remove(made[i]) //nolint:errcheck // 消せなかったものは、次の dir の Remove が「残した」と知らせる
		}
		if os.Remove(dir) != nil {
			return fmt.Errorf("%v。作ったものは退けたが、projects/%s にほかのものがあるので残した", err, in.slug)
		}
		return fmt.Errorf("%v。projects/%s は退けた", err, in.slug)
	}
	kdir := filepath.Join(dir, "kanban")
	if _, err := os.Lstat(kdir); err == nil {
		return undo(fmt.Errorf("%s が作る前に現れた", kdir))
	}
	kargs := []string{"init", "--root", dir, "--prefix", in.prefix}
	for _, r := range in.repos {
		kargs = append(kargs, "--repo", r)
	}
	_, kerr := spawn.OutputIn(dir, nil, "", "kanban", kargs...)
	// kanban init が作るもの（ディレクトリは先に。退けるときは逆の順）
	made = append(made, kdir, filepath.Join(kdir, "issues"), filepath.Join(kdir, ".gitignore"), filepath.Join(kdir, "config.yaml"))
	if kerr != nil {
		return undo(fmt.Errorf("kanban init が落ちた: %v", kerr))
	}
	for _, f := range []struct {
		name string
		b    []byte
	}{{"project.json", draft}, {"AGENTS.md", AgentsMD(in.title)}} {
		path := filepath.Join(dir, f.name)
		if err := writeNew(path, f.b); err != nil {
			if os.IsExist(err) {
				err = fmt.Errorf("%s が作る前に現れた（上書きしない）", path)
			}
			return undo(err)
		}
		made = append(made, path)
	}
	fmt.Fprintf(stdout, "作った: %s/（kanban/・project.json・AGENTS.md）\n", rel)
	if len(in.repos) > 0 {
		fmt.Fprintf(stdout, "project.json に、main の CI の失敗をすぐ Chief of Staff に知らせる signals を入れた。要らなければ commit の前に消す\n")
	}
	fmt.Fprintf(stdout, "project.json と AGENTS.md はオーナーのファイルで、commit していない。中身を見て、andon.toml の owner の email で commit する:\n")
	fmt.Fprintf(stdout, "  cd %s && git add %s/project.json %s/AGENTS.md && git commit -m %s\n", quote(ws), rel, rel, rel)
	fmt.Fprintf(stdout, "確かめる: andon delegation show --project %s（無委譲と出る）\n", in.slug)
	fmt.Fprintf(stdout, "Chief of Staff を起動する: andon open %s\n", in.slug)
	return nil
}
