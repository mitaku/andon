package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"andon/internal/ledger"

	"go.yaml.in/yaml/v3"
)

var defaultColumns = []string{"todo", "queued", "doing", "review", "done"}

const lockWait = 10 * time.Second

type ledgerError struct{ msg string }

func (e ledgerError) Error() string { return e.msg }

func fail(format string, a ...any) error { return ledgerError{fmt.Sprintf(format, a...)} }

func clock() time.Time {
	if s := os.Getenv("DECK_NOW"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t
		}
	}
	return time.Now()
}

func checkClock() error {
	if s := os.Getenv("DECK_NOW"); s != "" {
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			return fail("DECK_NOW %q is not an RFC 3339 time", s)
		}
	}
	return nil
}

func now() string { return clock().UTC().Format(timeLayout) }

func who() string {
	if id := os.Getenv("HC_TERMINAL_ID"); id != "" {
		return "terminal:" + id
	}
	for _, k := range []string{"USER", "USERNAME"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return "unknown"
}

func git(cwd string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ledgerName is the ledger's folder in the project's root (docs/ledger.md, Layout).
const ledgerName = "kanban"

func ledgerDir(root string) string { return filepath.Join(root, ledgerName) }

func isLedger(root string) bool {
	c, err := ledger.ReadConfig(ledgerDir(root))
	return err == nil && c.IntVersion
}

// isInt: n is a YAML integer scalar (its resolved tag is !!int; a quoted "2" is a string).
func isInt(n *yaml.Node) bool {
	if isNull(n) || n.Kind != yaml.ScalarNode || n.ShortTag() != "!!int" {
		return false
	}
	_, err := strconv.Atoi(n.Value)
	return err == nil
}

func findUp(dir string) string {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if isLedger(d) {
			return d
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

func mainCheckout(cwd string) string {
	common := git(cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if common == "" {
		return ""
	}
	return filepath.Dir(filepath.FromSlash(common))
}

func validRepo(repo string) bool {
	parts := strings.Split(repo, "/")
	return len(parts) == 3 && !slices.Contains(parts, "")
}

// repoMatches: the checkout's path ends with /<host>/<owner>/<repo> (docs/ledger.md, repos).
func repoMatches(checkout, repo string) bool {
	if !validRepo(repo) {
		return false
	}
	c, r := filepath.ToSlash(checkout), repo
	if runtime.GOOS == "windows" {
		c, r = strings.ToLower(c), strings.ToLower(r)
	}
	return strings.HasSuffix(c, "/"+r)
}

func repoOf(repos []string, checkout string) string {
	if checkout == "" {
		return ""
	}
	for _, r := range repos {
		if repoMatches(checkout, r) {
			return r
		}
	}
	return ""
}

// projectsFor: the projects of the nearest projects/ at or above checkout whose repos list it. A project there that
// cannot be searched or read (a projects/ that cannot be listed, a folder or kanban/ that cannot be searched, a
// config.yaml that is not YAML, past the caps of ledger.CheckYAML or not a mapping) is an error, never left out: it may
// list this repository, and leaving it out would take a neighbour that lists it too for the only one and write there.
// Only what is plainly not there (no projects/, no kanban/config.yaml) is left out, as in projectsIn.
func projectsFor(checkout string) (string, []string, error) {
	for d := filepath.Clean(checkout); ; d = filepath.Dir(d) {
		dir := filepath.Join(d, "projects")
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return d, nil, fmt.Errorf("projects/ under %s cannot be listed (%s), and a project in it may list this repository", d, firstLine(err.Error()))
		}
		var found []string
		for _, e := range entries {
			root := filepath.Join(dir, e.Name())
			if st, err := os.Stat(root); err == nil && !st.IsDir() || errors.Is(err, fs.ErrNotExist) {
				continue
			}
			unread := func(err error) error {
				return fmt.Errorf("projects/%s/%s/config.yaml under %s cannot be read (%s), and it may list this repository", e.Name(), ledgerName, d, firstLine(err.Error()))
			}
			if _, err := os.Stat(filepath.Join(ledgerDir(root), "config.yaml")); errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return d, nil, unread(err)
			}
			cfg, err := ledger.ReadConfig(ledgerDir(root))
			if err != nil {
				return d, nil, unread(err)
			}
			if cfg.IntVersion && repoOf(cfg.Repos, checkout) != "" {
				found = append(found, root)
			}
		}
		if len(found) > 0 {
			return d, found, nil
		}
		if filepath.Dir(d) == d {
			return "", nil, nil
		}
	}
}

// findRoot: KANBAN_ROOT, else up from here, else the project whose repos match
// this worktree's main checkout (docs/ledger.md, Finding the root).
func findRoot(cwd string) (string, error) {
	if env := os.Getenv("KANBAN_ROOT"); env != "" {
		r, err := filepath.Abs(env)
		if err != nil {
			return "", fail("KANBAN_ROOT cannot be made absolute: %v", err)
		}
		if !exists(filepath.Join(ledgerDir(r), "config.yaml")) {
			return "", fail("KANBAN_ROOT has no kanban/: %s (run kanban init there)", r)
		}
		return r, nil
	}
	if r := findUp(cwd); r != "" {
		return r, nil
	}
	if checkout := mainCheckout(cwd); checkout != "" {
		at, found, err := projectsFor(checkout)
		if err != nil {
			return "", fail("%v (fix it, or set KANBAN_ROOT)", err)
		}
		switch len(found) {
		case 0:
		case 1:
			return found[0], nil
		default:
			names := make([]string, len(found))
			for i, f := range found {
				names[i] = "projects/" + filepath.Base(f)
			}
			return "", fail("this repository is in more than one project under %s: %s (set KANBAN_ROOT)", at, strings.Join(names, ", "))
		}
	}
	if at, found, err := onlyProject(cwd); err != nil {
		return "", fail("no ledger here, and %v (set KANBAN_ROOT, or work in one of the projects)", err)
	} else if len(found) == 1 {
		return found[0], nil
	} else if len(found) > 1 {
		names := make([]string, len(found))
		for i, f := range found {
			names[i] = "projects/" + filepath.Base(f)
		}
		return "", fail("no ledger here, and more than one project under %s: %s (set KANBAN_ROOT, or work in one of them)", at, strings.Join(names, ", "))
	}
	return "", fail("no ledger: no kanban/ here or above, no projects/*/kanban/ lists this repository, and no projects/ above holds one (run kanban init, or set KANBAN_ROOT)")
}

// onlyProject: the ledgers of projects/*/ in the nearest folder at or above dir that holds any
// (docs/ledger.md, Finding the root, the last step). One of them is the root.
func onlyProject(dir string) (string, []string, error) {
	// Like git, do not look at or above a folder in $GIT_CEILING_DIRECTORIES (the tests fence the cell off with it).
	ceiling := map[string]bool{}
	for _, c := range filepath.SplitList(os.Getenv("GIT_CEILING_DIRECTORIES")) {
		if c != "" {
			ceiling[filepath.Clean(c)] = true
			if r, err := filepath.EvalSymlinks(c); err == nil {
				ceiling[r] = true
			}
		}
	}
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	for d := filepath.Clean(dir); !ceiling[d]; d = filepath.Dir(d) {
		found, err := projectsIn(filepath.Join(d, "projects"))
		if err != nil || len(found) > 0 {
			return d, found, err
		}
		if filepath.Dir(d) == d {
			return "", nil, nil
		}
	}
	return "", nil, nil
}

// projectsIn: the projects of one projects/ folder. Anything that cannot be searched or read still names a
// project: leaving it out would take its neighbour for the only one and write there. Only a project that is
// plainly not there (no kanban/config.yaml) or a readable config.yaml without a version (a draft) is left out.
// A projects/ that cannot be listed is an error, never "no project".
func projectsIn(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot list %s: %w", dir, err)
	}
	var found []string
	for _, e := range entries {
		root := filepath.Join(dir, e.Name())
		if st, err := os.Stat(root); err == nil && !st.IsDir() || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if _, err := os.Stat(filepath.Join(ledgerDir(root), "config.yaml")); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if cfg, err := ledger.ReadConfig(ledgerDir(root)); err != nil || cfg.IntVersion {
			found = append(found, root)
		}
	}
	return found, nil
}

// writeAtomic writes a temporary file beside the target and renames it over the target
// (a rename replaces an existing file on Windows too).
func writeAtomic(file string, data []byte) error {
	if err := checkNoLink(file, true); err != nil {
		return err
	}
	tmp := tmpName(file)
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := renameRetrying(tmp, file, renameWait); err != nil {
		os.Remove(tmp) //nolint:errcheck // 先の失敗を返すので、片付けの失敗は見ない
		return fail("can't replace %s: %v", file, err)
	}
	return nil
}

func tmpName(file string) string {
	return fmt.Sprintf("%s.tmp-%d-%x", file, os.Getpid(), rand.Uint32())
}

var renameWait = time.Second

func renameRetrying(from, to string, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		err := os.Rename(from, to)
		if err == nil || !renameBusy(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(time.Duration(20+rand.IntN(30)) * time.Millisecond)
	}
}

func withLock(root string, wait time.Duration, fn func() error) error {
	return lockIn(ledgerDir(root), wait, fn)
}

func lockIn(dir string, wait time.Duration, fn func() error) error {
	path := filepath.Join(dir, ".lock")
	if fi, err := os.Lstat(path); err == nil && fi.IsDir() {
		return fail("%s is a folder (left by the old node kanban); remove it", path)
	}
	for _, p := range []string{path, filepath.Join(dir, "log.jsonl")} {
		if err := checkNoLink(p, true); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // lock のためだけに開いたファイルで、書かない
	deadline := time.Now().Add(wait)
	for {
		ok, err := tryLock(f)
		if err != nil {
			return err
		}
		if ok {
			break
		}
		if time.Now().After(deadline) {
			return fail("%s is held (another kanban is writing)", path)
		}
		time.Sleep(time.Duration(20+rand.IntN(30)) * time.Millisecond)
	}
	defer unlock(f) //nolint:errcheck // lock は Close でも外れる
	return fn()
}

// formatVersion is the ledger format kanban reads and writes (docs/ledger.md).
const formatVersion = 3

// errFormat2 is the one line every command stops with on a format 2 ledger (tasks/, task.yaml):
// there is no migration and nothing reads it (docs/ledger.md, Changes from version 2).
const errFormat2 = "config.yaml is format 2; move it by hand (docs/operate.md)"

type config struct {
	prefix   string
	columns  []string
	repos    []string
	timezone string
	stacks   *stacks // 積んだ課題の stacked_on の信じ方（waitingOn）。nil なら読まない
}

// stacks は、積んだ課題の stacked_on を信じるかの照合に要る log.jsonl の行と Chief of Staff の端末（ADR-0067 決めたこと 5）。
// 行は、stacked_on のある課題を初めて数えるときに1回だけ読む（ほとんどの課題には無いので、無ければ読まない）。
type stacks struct {
	dir    string
	cos    string
	loaded bool
	rows   []ledger.Row
}

// trustedOn は、課題 t の stacked_on が信じられれば前の課題の id を返す（ledger.Stacked。信じられなければ空）。
func (s *stacks) trustedOn(t *task) string {
	if s == nil || t.d.str("stacked_on") == "" {
		return ""
	}
	if !s.loaded {
		rows, err := (&ledger.Ledger{Dir: s.dir}).ReadLog()
		if err != nil {
			rows = nil // 読み切れない履歴の一部では信じない（行が無ければ ledger.Stacked は信じない）
		}
		s.rows, s.loaded = rows, true
	}
	issue := ledger.Issue{"id": t.id, "stacked_on": t.d.str("stacked_on"), "stacked_base": t.d.str("stacked_base")}
	on, _, _ := ledger.Stacked(s.rows, issue, s.cos)
	return on
}

func (c config) done() string { return c.columns[len(c.columns)-1] }

func (c config) hasColumn(s string) bool { return slices.Contains(c.columns, s) }

func readDoc(file string) (*doc, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return parseDoc(data)
}

func isFormat2(root string) bool {
	c, err := ledger.ReadConfig(ledgerDir(root))
	return err == nil && c.VersionIs(2)
}

func readConfig(root string) (config, error) {
	cfg, err := ledger.ReadConfig(ledgerDir(root))
	if err != nil {
		if errors.Is(err, ledger.ErrNotMapping) {
			return config{}, fail("config.yaml is not a mapping")
		}
		return config{}, err
	}
	switch {
	case !cfg.HasVersion:
		return config{}, fail("config.yaml has no version, so it is format 1; this kanban reads format %d only (docs/ledger.md: move the issues by hand)", formatVersion)
	case cfg.VersionIs(2):
		return config{}, fail(errFormat2)
	case !cfg.VersionIs(formatVersion):
		return config{}, fail("config.yaml is format version %s; this kanban reads format %d only", cfg.Version, formatVersion)
	}
	c := config{prefix: "W", columns: defaultColumns, repos: cfg.Repos, timezone: cfg.Timezone,
		stacks: &stacks{dir: ledgerDir(root), cos: cfg.ChiefOfStaff}}
	if cfg.HasPrefix {
		c.prefix = cfg.Prefix
	}
	if cfg.Columns != nil {
		c.columns = cfg.Columns
	}
	return c, nil
}

const issueFileName = "issue.yaml"

func issuesDir(root string) string   { return filepath.Join(ledgerDir(root), "issues") }
func taskDir(root, id string) string { return filepath.Join(issuesDir(root), id) }

func isReviewProfile(p string) bool { return strings.HasSuffix(p, "-review") }

func canonIDs(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = ledger.CanonID(id)
	}
	return out
}

func ids(root string) []string {
	entries, err := os.ReadDir(issuesDir(root))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return ledger.IDLess(out[i], out[j]) })
	return out
}

type task struct {
	id     string
	d      *doc
	broken string
}

func (t *task) status() string  { return t.d.str("status") }
func (t *task) repo() string    { return t.d.str("repo") }
func (t *task) after() []string { return t.d.list("after") }

func readTask(root, id string) (*task, error) {
	dir, err := taskPath(root, id)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, issueFileName)
	// Lstat, not Stat: a link (one that points nowhere too) would read a file outside kanban/.
	switch fi, err := os.Lstat(file); {
	case os.IsNotExist(err):
		return nil, fail("no issue %s", id)
	case err != nil:
		return nil, err
	case !fi.Mode().IsRegular():
		return nil, fail("%s/%s is a symbolic link or not a file; kanban reads only inside kanban/", id, issueFileName)
	}
	d, err := readDoc(file)
	if err != nil {
		if err.Error() == "not a mapping" {
			return nil, fail("%s/%s is not a mapping", id, issueFileName)
		}
		return nil, err
	}
	return &task{id: id, d: d}, nil
}

func allTasks(root string) []*task {
	var out []*task
	for _, id := range ids(root) {
		t, err := readTask(root, id)
		if err != nil {
			t = &task{id: id, broken: firstLine(err.Error())}
		}
		out = append(out, t)
	}
	return out
}

func byID(tasks []*task) map[string]*task {
	m := map[string]*task{}
	for _, t := range tasks {
		m[t.id] = t
	}
	return m
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }

func writeTask(root string, t *task) error {
	dir, err := taskPath(root, t.id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if t.d.str("id") != t.id {
		t.d.setStr("id", t.id)
	}
	return writeAtomic(filepath.Join(dir, issueFileName), t.d.encode())
}

func (t *task) json() any {
	if t.broken != "" {
		o := &omap{}
		o.set("id", t.id)
		o.set("broken", t.broken)
		return o
	}
	o := value(t.d.m).(*omap)
	o.set("id", t.id)
	return o
}

func appendLog(root, id string, change *omap) error {
	entry := &omap{}
	entry.set("at", now())
	entry.set("by", who())
	entry.set("id", id)
	entry.set("change", change)
	return appendEntry(root, entry)
}

func appendEntry(root string, entry *omap) error {
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return appendFile(filepath.Join(ledgerDir(root), "log.jsonl"), append(line, '\n'))
}

// waitingOn は課題 t が待つ相手（after のうち、無い・読めない・done でない課題）。ただし、信じられる stacked_on が名指す課題は
// 数えない（前の課題の PR の上に積んで起動した課題は、前の課題がマージされる前でも doing に戻れる。ADR-0067 決めたこと 5。
// docs/ledger.md の Waiting）。after は書き換えない。
func waitingOn(t *task, all map[string]*task, cfg config) []string {
	out := []string{}
	stackedOn := cfg.stacks.trustedOn(t)
	for _, a := range t.after() {
		if stackedOn != "" && a == stackedOn {
			continue
		}
		if o := all[a]; o == nil || o.broken != "" || o.status() != cfg.done() {
			out = append(out, a)
		}
	}
	return out
}

func isReady(t *task, all map[string]*task, cfg config) bool {
	s := t.status()
	return (s == "todo" || s == "queued") && len(waitingOn(t, all, cfg)) == 0 && !notYet(t, cfg)
}

const notBeforeLayout = "2006-01-02"

func notYet(t *task, cfg config) bool {
	v := t.d.str("not_before")
	if v == "" {
		return false
	}
	day, err := time.Parse(notBeforeLayout, v)
	if err != nil {
		return false
	}
	loc, err := loadLocation(cfg)
	if err != nil {
		loc = time.UTC
	}
	return clock().In(loc).Format(notBeforeLayout) < day.Format(notBeforeLayout)
}

func tilde(p string) string {
	home, err := os.UserHomeDir()
	if p == "" || err != nil || home == "" {
		return p
	}
	rest, ok := strings.CutPrefix(p, home)
	if !ok || (rest != "" && !os.IsPathSeparator(rest[0])) {
		return p
	}
	return "~" + strings.ReplaceAll(rest, `\`, "/")
}

func splitList(v string) []string {
	out := []string{}
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

type omap struct {
	keys []string
	vals map[string]any
}

func (o *omap) set(k string, v any) {
	if o.vals == nil {
		o.vals = map[string]any{}
	}
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

func (o *omap) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		vb, err := marshal(o.vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

func pretty(v any) string {
	raw, err := marshal(v)
	if err != nil {
		panic(err)
	}
	var b bytes.Buffer
	if err := json.Indent(&b, raw, "", "  "); err != nil {
		panic(err)
	}
	return b.String()
}
