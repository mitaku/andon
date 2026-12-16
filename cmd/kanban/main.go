// kanban changes the work ledger in kanban/ (docs/ledger.md; docs/design.md §3.5).
//
// Started as a copy of herdr-flightdeck's cmd/deck at tag deck-v0.4.0 on 2026-11-05 and licensed
// under Apache-2.0 from that day (docs/decisions.md §7, §12). Andon has changed it since (docs/ledger.md).
// One folder per issue (issues/<id>/issue.yaml, brief.md, report.md, library/),
// written under an OS file lock, atomically, and logged to log.jsonl.
// issue.yaml is edited as a YAML node tree, so a person's comments and key order stay.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"andon/internal/ledger"
)

const help = `kanban: a project's work ledger in kanban/ (format 3; one folder per issue)

  kanban init [--root dir] [--prefix W] [--repo host/owner/repo]…  make kanban/ (config.yaml, issues/)
  kanban add "title" [--repo r] [--profile p] [--parent id [--round k]] [--after id,…] [--phase id] [--status s] [--brief file|-]
  kanban list [--status s] [--repo r] [--all] [--json]
  kanban ready [--repo r] [--json]          todo/queued with nothing left to wait for (and no not_before ahead)
  kanban show <id> [--json]
  kanban start <id> [--force] [--repo r] [--worktree dir]
                                            doing; agent from $HC_TERMINAL_ID; branch and worktree from git
                                            in dir (the current checkout without --worktree)
  kanban set <id> key=value … [--force]     empty value removes the key; after/links take a,b;
                                            status=done checks and frees what done does;
                                            status=review checks what review does
                                            after= on a queued issue that then waits on nothing moves it to todo
  kanban review <id> | kanban done <id> [--force | --past <id>#<n>,…]  both refuse an issue with questions
                                            not received; --past moves past only the questions it names
                                            a reviewer's issue (parent, profile *-review) also needs a report.md
  kanban report <id> [--append] < file      write report.md
  kanban brief <id> < file                  rewrite brief.md (logged, unlike the brief kanban add writes in place)
  kanban ask <id> "<text>"|- [--kind k]     ask the person a question (k: business, users, promise, irreversible, line;
                                            scope asks the Chief of Staff which candidates to fix)
  kanban questions [--open] [--json]        open and answered questions, oldest first
  kanban answer <id>#<n> "<answer>"|- [--decided-by owner|chief-of-staff|machine]
                                            write the answer (open → answered); --decided-by marks who decided it
  kanban received <id>#<n>                  the agent has the answer (answered → received)
  kanban lint [--json]                      issues, questions, routines and config.yaml
  kanban tick [--json]                      add an issue for each routine whose schedule came due
  kanban routine list [--json]              routines: trigger, last and next time, issues not done
  kanban routine run <name>                 fire a routine now (open and paused still apply)
  kanban config set chief_of_staff=<address>   set config.yaml chief_of_staff (empty value removes it)
  kanban phase add <id> "<title>"           add a row at the end of config.yaml phases (refuses an id already there)
  kanban phase set <id> title="<title>"     change a phase's title; the order stays
  kanban phase rm <id>                      take a row away (refuses while any issue, done ones too, has that phase)
  kanban migrate [--root dir]               move a .flightdeck/ ledger to kanban/ (ids to <prefix>-0001; once; it stays format 2)
  kanban root                               print the ledger's root
  kanban --version                          print kanban's version

Ids are <prefix>-<n> with n of four digits (W-0001); W-1 is read as W-0001. A reviewer's issue
(--parent and a --profile ending in -review) is <parent>-r<k> for round k (W-0001-r1) and takes no number.
The root: $KANBAN_ROOT, else the nearest folder above with kanban/config.yaml, else the projects/<slug>/
whose config.yaml lists this worktree's repository in repos (looked for above its main checkout), else the
only projects/<slug>/ with a kanban in the nearest folder above that has any.
repo is filled in from the current checkout when it matches one of repos.
After --, every word is a word, not a flag: kanban add -- "--title that starts with --". --help prints this.
add and set refuse a phase that config.yaml phases has no row for; an empty value is no phase.
add, start, set, review, done, ask, answer, received, config set, phase and routine run also take --json
(what they wrote, as JSON).`

// version is set at build time (-ldflags "-X main.version=…"); a plain go build says dev.
var version = "dev"

var (
	listKeys  = map[string]bool{"after": true, "links": true}
	fixedKeys = map[string]bool{"id": true, "created": true}
	// logKeys are the change keys only kanban writes in log.jsonl (add, report, brief, the questions, done --force,
	// done freeing queued). kanban set refuses them, so every line it logs fits schema/ledger/log.v3.
	logKeys   = map[string]bool{"add": true, "report": true, "brief": true, "question": true, "forced": true, "freedBy": true}
	boolFlags = map[string]bool{"json": true, "append": true, "force": true, "all": true, "open": true, "help": true}
)

type args struct {
	flags map[string]string
	all   map[string][]string
	rest  []string
	loose int
}

func (a args) has(k string) bool { _, ok := a.flags[k]; return ok }

func parseArgs(argv []string) (args, error) {
	a := args{flags: map[string]string{}, all: map[string][]string{}}
	for i := 0; i < len(argv); i++ {
		s := argv[i]
		if s == "--" {
			a.loose = len(a.rest)
			a.rest = append(a.rest, argv[i+1:]...)
			return a, nil
		}
		if !strings.HasPrefix(s, "--") {
			a.rest = append(a.rest, s)
			continue
		}
		k, v, ok := strings.Cut(s[2:], "=")
		switch {
		case ok:
		case boolFlags[k]:
			v = "true"
		case i+1 < len(argv):
			i++
			v = argv[i]
		default:
			return a, fail("--%s needs a value", k)
		}
		a.flags[k] = v
		a.all[k] = append(a.all[k], v)
	}
	a.loose = len(a.rest)
	return a, nil
}

type env struct {
	root, cwd string
	stdin     io.Reader
	stdout    io.Writer
}

func (e env) println(s string) { fmt.Fprintln(e.stdout, s) }

func (e env) out(a args, v any, text string) {
	if a.has("json") {
		e.println(pretty(v))
	} else {
		e.println(text)
	}
}

type command func(e env, a args) error

var commands map[string]command

func init() {
	commands = map[string]command{
		"init": cmdInit, "add": cmdAdd, "list": cmdList, "ready": cmdReady, "show": cmdShow,
		"start": cmdStart, "set": cmdSet, "review": cmdReview, "done": cmdDone, "report": cmdReport, "brief": cmdBrief,
		"lint": cmdLint, "tick": cmdTick, "routine": cmdRoutine, "config": cmdConfig, "phase": cmdPhase,
		"ask": cmdAsk, "questions": cmdQuestions, "answer": cmdAnswer, "received": cmdReceived, "migrate": cmdMigrate, "root": func(e env, _ args) error { e.println(e.root); return nil },
	}
}

var errLint = errors.New("lint found problems")

func run(argv []string, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	err := dispatch(argv, cwd, stdin, stdout)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errLint):
		return 1
	}
	fmt.Fprintf(stderr, "kanban: %s\n", firstLine(err.Error()))
	return 1
}

func dispatch(argv []string, cwd string, stdin io.Reader, stdout io.Writer) error {
	if len(argv) == 0 || argv[0] == "help" || argv[0] == "--help" || argv[0] == "-h" {
		fmt.Fprintln(stdout, help)
		return nil
	}
	if argv[0] == "--version" {
		fmt.Fprintln(stdout, "kanban "+version)
		return nil
	}
	cmd, ok := commands[argv[0]]
	if !ok {
		return fail("unknown command %s (kanban help)", argv[0])
	}
	a, err := parseArgs(argv[1:])
	if err != nil {
		return err
	}
	if a.has("help") {
		fmt.Fprintln(stdout, help)
		return nil
	}
	if err := checkClock(); err != nil {
		return err
	}
	e := env{cwd: cwd, stdin: stdin, stdout: stdout}
	if argv[0] != "init" && argv[0] != "migrate" {
		if e.root, err = findRoot(cwd); err != nil {
			return err
		}
		if argv[0] != "lint" {
			if _, err := readConfig(e.root); err != nil {
				return err
			}
		} else if isFormat2(e.root) {
			return fail(errFormat2)
		}
	}
	return cmd(e, a)
}

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "kanban: %s\n", err)
		os.Exit(1)
	}
	os.Exit(run(os.Args[1:], cwd, os.Stdin, os.Stdout, os.Stderr))
}

// initialGitignore keeps the whole ledger out of git (docs/ledger.md, .gitignore).
const initialGitignore = "*\n"

const initialConfig = `version: 3
prefix: %s
columns:
  - todo
  - queued
  - doing
  - review
  - done
phases: []
repos:%s
`

func cmdInit(e env, a args) error {
	root := a.flags["root"]
	if root == "" {
		root = os.Getenv("KANBAN_ROOT")
	}
	if root == "" {
		root = e.cwd
	}
	repos := " []"
	if rs := a.all["repo"]; len(rs) > 0 {
		repos = ""
		for _, r := range rs {
			if !validRepo(r) {
				return fail("--repo %q must be host/owner/repo", r)
			}
			repos += "\n  - " + strNodeText(r)
		}
	}
	prefix := a.flags["prefix"]
	if prefix == "" {
		prefix = "W"
	}
	if err := checkSegment("prefix", prefix); err != nil {
		return err
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	dir := ledgerDir(root)
	file := filepath.Join(dir, "config.yaml")
	already := exists(file)
	if already {
		if _, err := readConfig(root); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(issuesDir(root), 0o755); err != nil {
		return err
	}
	// The ledger stays out of git (ADR-0005, 5).
	if ignore := filepath.Join(dir, ".gitignore"); !exists(ignore) {
		if err := writeAtomic(ignore, []byte(initialGitignore)); err != nil {
			return err
		}
	}
	if already {
		e.println("already a ledger: " + dir)
		return nil
	}
	if err := writeAtomic(file, fmt.Appendf(nil, initialConfig, strNodeText(prefix), repos)); err != nil {
		return err
	}
	e.println("created " + dir)
	return nil
}

func strNodeText(s string) string {
	d := newDoc()
	d.setStr("x", s)
	return strings.TrimSuffix(strings.TrimPrefix(string(d.encode()), "x: "), "\n")
}

func readInput(e env, name string) (string, error) {
	if name == "-" {
		b, err := io.ReadAll(e.stdin)
		return string(b), err
	}
	b, err := os.ReadFile(name)
	return string(b), err
}

func cmdAdd(e env, a args) error {
	title := strings.TrimSpace(strings.Join(a.rest, " "))
	if title == "" {
		return fail(`usage: kanban add "title" [--repo r] [--profile p] [--parent id [--round k]] [--after id,…] [--phase id] [--status s] [--brief file|-]`)
	}
	cfg, err := readConfig(e.root)
	if err != nil {
		return err
	}
	if err := checkSegment("prefix in config.yaml", cfg.prefix); err != nil {
		return err
	}
	repo, err := taskRepo(e, a, cfg)
	if err != nil {
		return err
	}
	var brief *string
	if a.has("brief") {
		b, err := readInput(e, a.flags["brief"])
		if err != nil {
			return err
		}
		brief = &b
	}
	var t *task
	err = withLock(e.root, lockWait, func() error {
		tasks := allTasks(e.root)
		all := byID(tasks)
		var after []string
		if a.has("after") {
			after = canonIDs(splitList(a.flags["after"]))
		}
		parent := ledger.CanonID(a.flags["parent"])
		for _, ref := range append([]string{parent}, after...) {
			if ref != "" && all[ref] == nil {
				return fail("no issue %s", ref)
			}
		}
		id, err := reviewerID(a, parent, all)
		if err != nil {
			return err
		}
		status := a.flags["status"]
		if !a.has("status") {
			status = cfg.columns[0]
			if len(waitingOn(&task{d: listDoc("after", after)}, all, cfg)) > 0 {
				status = "queued"
			}
		}
		if !cfg.hasColumn(status) {
			return fail("status must be one of %s", strings.Join(cfg.columns, ", "))
		}
		if err := checkPhase(e.root, a.flags["phase"]); err != nil {
			return err
		}
		fields := map[string]string{"repo": repo, "parent": parent, "phase": a.flags["phase"], "profile": a.flags["profile"]}
		if t, err = newTask(e.root, cfg, id, title, fields, after, status, brief); err != nil {
			return err
		}
		change := &omap{}
		change.set("add", title)
		return appendLog(e.root, t.id, change)
	})
	if err != nil {
		return err
	}
	e.out(a, t.json(), t.id)
	return nil
}

func listDoc(key string, items []string) *doc {
	d := newDoc()
	d.setList(key, items)
	return d
}

func reviewerID(a args, parent string, all map[string]*task) (string, error) {
	if parent == "" || !isReviewProfile(a.flags["profile"]) {
		if a.has("round") {
			return "", fail("--round is for a reviewer's issue: --parent id and a --profile ending in -review")
		}
		return "", nil
	}
	k := 1
	if a.has("round") {
		n, err := strconv.Atoi(a.flags["round"])
		if err != nil || n < 1 {
			return "", fail("--round must be a whole number, 1 or more")
		}
		k = n
	} else {
		for _, x := range all {
			if x.broken != "" {
				return "", fail("issue %s can't be read (%s); fix it, or give --round", x.id, x.broken)
			}
			if x.d.str("parent") == parent && isReviewProfile(x.d.str("profile")) {
				k++
			}
		}
		for all[ledger.RoundID(parent, k)] != nil {
			k++
		}
	}
	id := ledger.RoundID(parent, k)
	if all[id] != nil {
		return "", fail("issue %s is already there (round %d of %s)", id, k, parent)
	}
	return id, checkSegment("id", id)
}

func newTask(root string, cfg config, id, title string, fields map[string]string, after []string, status string, brief *string) (*task, error) {
	if id == "" {
		re := regexp.MustCompile(`^` + regexp.QuoteMeta(cfg.prefix) + `-(\d+)$`)
		n := 0
		for _, x := range allTasks(root) {
			if re.MatchString(x.id) {
				n = max(n, ledger.NumberOf(x.id))
			}
		}
		id = ledger.FormatID(cfg.prefix, n+1)
	}
	if exists(taskDir(root, id)) {
		return nil, fail("issue %s is already there", id)
	}
	at := now()
	t := &task{id: id, d: newDoc()}
	t.d.setStr("id", t.id)
	t.d.setStr("title", title)
	t.d.setStr("status", status)
	for k, v := range fields {
		if v != "" {
			t.d.setStr(k, v)
		}
	}
	t.d.setList("after", after)
	t.d.setStr("created", at)
	t.d.setStr("updated", at)
	if err := writeTask(root, t); err != nil {
		return nil, err
	}
	if brief != nil {
		if err := writeAtomic(filepath.Join(taskDir(root, t.id), "brief.md"), []byte(*brief)); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func taskRepo(e env, a args, cfg config) (string, error) {
	if a.has("repo") {
		r := a.flags["repo"]
		if !validRepo(r) {
			return "", fail("--repo %q must be host/owner/repo", r)
		}
		if !slices.Contains(cfg.repos, r) {
			return "", fail("repo %s is not in config.yaml repos", r)
		}
		return r, nil
	}
	return repoOf(cfg.repos, mainCheckout(e.cwd)), nil
}

func repoName(r string) string { return r[strings.LastIndex(r, "/")+1:] }

func padEnd(s string, n int) string {
	if c := utf8.RuneCountInString(s); c < n {
		return s + strings.Repeat(" ", n-c)
	}
	return s
}

func line(t *task, cfg config, all map[string]*task) string {
	if t.broken != "" {
		return fmt.Sprintf("%s  (unreadable: %s)", t.id, t.broken)
	}
	wait, agent := "", ""
	if w := waitingOn(t, all, cfg); len(w) > 0 {
		wait = "  [after " + strings.Join(w, ", ") + "]"
	}
	if s := t.d.str("agent"); s != "" {
		agent = "  @" + s
	}
	parts := []string{padEnd(t.id, 6), padEnd(t.status(), 7), padEnd(repoName(t.repo()), 10), t.d.str("title"), wait, agent}
	return strings.TrimRight(strings.Join(parts, " "), " \t")
}

func render(e env, a args, shown []*task, cfg config, all map[string]*task, none string) {
	values := make([]any, 0, len(shown))
	lines := make([]string, 0, len(shown))
	for _, t := range shown {
		values = append(values, t.json())
		lines = append(lines, line(t, cfg, all))
	}
	text := strings.Join(lines, "\n")
	if text == "" {
		text = none
	}
	e.out(a, values, text)
}

func cmdList(e env, a args) error {
	cfg, err := readConfig(e.root)
	if err != nil {
		return err
	}
	tasks := allTasks(e.root)
	all := byID(tasks)
	var shown []*task
	for _, t := range tasks {
		st := ""
		if t.broken == "" {
			st = t.status()
		}
		if a.has("status") && st != a.flags["status"] {
			continue
		}
		if a.has("repo") && (t.broken != "" || t.repo() != a.flags["repo"]) {
			continue
		}
		if !a.has("all") && !a.has("status") && t.broken == "" && st == cfg.done() {
			continue
		}
		shown = append(shown, t)
	}
	render(e, a, shown, cfg, all, "(nothing)")
	return nil
}

func cmdReady(e env, a args) error {
	cfg, err := readConfig(e.root)
	if err != nil {
		return err
	}
	tasks := allTasks(e.root)
	all := byID(tasks)
	var shown []*task
	for _, t := range tasks {
		if t.broken == "" && isReady(t, all, cfg) && (!a.has("repo") || t.repo() == a.flags["repo"]) {
			shown = append(shown, t)
		}
	}
	render(e, a, shown, cfg, all, "(nothing ready)")
	return nil
}

func need(a args, usage string) (string, error) {
	if len(a.rest) == 0 || a.rest[0] == "" {
		return "", fail("usage: %s", usage)
	}
	return ledger.CanonID(a.rest[0]), nil
}

func cmdShow(e env, a args) error {
	id, err := need(a, "kanban show <id>")
	if err != nil {
		return err
	}
	t, err := readTask(e.root, id)
	if err != nil {
		return err
	}
	read := func(name string) (any, error) {
		file := filepath.Join(taskDir(e.root, id), name)
		// Lstat, not Stat: a link would show a file outside kanban/ as the issue's own.
		if fi, err := os.Lstat(file); err == nil && !fi.Mode().IsRegular() {
			return nil, fail("%s/%s is a symbolic link or not a file; kanban reads only inside kanban/", id, name)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, nil
		}
		return string(b), nil
	}
	brief, err := read("brief.md")
	if err != nil {
		return err
	}
	report, err := read("report.md")
	if err != nil {
		return err
	}
	o := &omap{}
	o.set("issue", t.json())
	o.set("brief", brief)
	o.set("report", report)
	q, qerr := readQuestions(e.root, id)
	if qerr == nil {
		all := []any{}
		for _, d := range q.items {
			if d != nil {
				all = append(all, value(d.m))
			}
		}
		o.set("questions", all)
		// An entry that is not a mapping makes kanban ask and received refuse the file, so showing the mappings
		// alone would read as all the questions. The mappings stay for callers that only count them; the reason
		// tells a caller about to place a question that it cannot (kanban lint names every entry).
		if why := q.notMapping(); why != "" {
			o.set("questionsBroken", why)
		}
	} else {
		o.set("questions", nil)
		o.set("questionsBroken", firstLine(qerr.Error()))
	}
	if t.d.str("id") != id {
		t.d.setStr("id", id)
	}
	parts := []string{strings.TrimRight(string(t.d.encode()), "\n \t")}
	head := func(s string) string {
		l := strings.Split(s, "\n")
		return strings.Join(l[:min(40, len(l))], "\n")
	}
	if s, ok := brief.(string); ok && s != "" {
		parts = append(parts, "\n--- brief.md\n"+head(s))
	}
	if s, ok := report.(string); ok && s != "" {
		parts = append(parts, "\n--- report.md\n"+head(s))
	}
	if qerr != nil {
		parts = append(parts, "\n--- questions: unreadable ("+firstLine(qerr.Error())+")")
	} else if len(q.items) > 0 {
		c := questionCounts(q)
		line := fmt.Sprintf("\n--- questions: %d open, %d answered, %d received", c["open"], c["answered"], c["received"])
		if why := q.notMapping(); why != "" {
			line += "; unreadable (" + why + ")"
		}
		parts = append(parts, line)
	}
	e.out(a, o, strings.Join(parts, "\n"))
	return nil
}

func cmdStart(e env, a args) error {
	id, err := need(a, "kanban start <id>")
	if err != nil {
		return err
	}
	cfg, err := readConfig(e.root)
	if err != nil {
		return err
	}
	if a.has("worktree") {
		if e.cwd, err = startWorktree(e.cwd, a.flags["worktree"]); err != nil {
			return err
		}
	}
	repo, err := taskRepo(e, a, cfg)
	if err != nil {
		return err
	}
	var t *task
	f, err := withEvents(e, cfg, func(f *firing) error {
		all := byID(allTasks(e.root))
		if t, err = readTask(e.root, id); err != nil {
			return err
		}
		was := t.status()
		if w := waitingOn(t, all, cfg); len(w) > 0 && !a.has("force") {
			return fail("%s waits for %s (--force to start anyway)", id, strings.Join(w, ", "))
		}
		var branch, top string
		if t.d.str("parent") == "" || !isReviewProfile(t.d.str("profile")) || t.d.str("worktree") == "" {
			branch = git(e.cwd, "rev-parse", "--abbrev-ref", "HEAD")
			top = git(e.cwd, "rev-parse", "--show-toplevel")
		}
		t.d.setStr("status", "doing")
		t.d.setStr("updated", now())
		if agent := os.Getenv("HC_TERMINAL_ID"); agent != "" {
			t.d.setStr("agent", agent)
		}
		if branch != "" && branch != "HEAD" {
			t.d.setStr("branch", branch)
		}
		if top != "" {
			t.d.setStr("worktree", tilde(filepath.FromSlash(top)))
		}
		if repo != "" && (a.has("repo") || isNull(t.d.get("repo"))) {
			t.d.setStr("repo", repo)
		}
		if err := writeTask(e.root, t); err != nil {
			return err
		}
		change := &omap{}
		change.set("status", "doing")
		for _, k := range []string{"agent", "branch"} {
			if v := t.d.str(k); v != "" {
				change.set(k, v)
			}
		}
		if err := appendLog(e.root, id, change); err != nil {
			return err
		}
		if was != "doing" {
			return f.entered(t, "doing")
		}
		return nil
	})
	if err != nil {
		return err
	}
	text := id + " doing"
	if s := t.d.str("agent"); s != "" {
		text += " @" + s
	}
	if s := t.d.str("branch"); s != "" {
		text += " on " + s
	}
	e.out(a, t.json(), text)
	printFired(e, a, f)
	return nil
}

// startWorktree is the checkout kanban start reads with --worktree dir: branch, worktree and repo come from
// git in dir instead of the current folder. dir must be a git checkout; a relative dir is from cwd.
func startWorktree(cwd, dir string) (string, error) {
	if dir == "" {
		return "", fail("--worktree needs a folder")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(cwd, dir)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || git(dir, "rev-parse", "--show-toplevel") == "" {
		return "", fail("--worktree %s is not a git checkout", dir)
	}
	return dir, nil
}

func cmdSet(e env, a args) error {
	if len(a.rest) < 2 || a.rest[0] == "" {
		return fail("usage: kanban set <id> key=value …  (empty value removes the key)")
	}
	id, pairs := ledger.CanonID(a.rest[0]), a.rest[1:]
	past, err := pastOf(a, id)
	if err != nil {
		return err
	}
	cfg, err := readConfig(e.root)
	if err != nil {
		return err
	}
	var t *task
	var freed []string
	f, err := withEvents(e, cfg, func(f *firing) error {
		if t, err = readTask(e.root, id); err != nil {
			return err
		}
		was := t.status()
		change := &omap{}
		for _, pair := range pairs {
			k, v, _ := strings.Cut(pair, "=")
			if !strings.Contains(pair, "=") || k == "" {
				return fail("not key=value: %s", pair)
			}
			if fixedKeys[k] {
				return fail("%s can't be changed", k)
			}
			if logKeys[k] {
				return fail("%s is a log.jsonl key that kanban writes itself; kanban set can't write it", k)
			}
			if k == "status" && !cfg.hasColumn(v) {
				return fail("status must be one of %s", strings.Join(cfg.columns, ", "))
			}
			if k == "phase" {
				if err := checkPhase(e.root, v); err != nil {
					return err
				}
			}
			switch {
			case v == "":
				t.d.del(k)
				change.set(k, nil)
			case listKeys[k]:
				items := splitList(v)
				if k == "after" {
					items = canonIDs(items)
				}
				t.d.setList(k, items)
				change.set(k, items)
			default:
				if k == "parent" {
					v = ledger.CanonID(v)
				}
				t.d.setStr(k, v)
				change.set(k, v)
			}
		}
		_, moved := change.vals["status"]
		if _, rewired := change.vals["after"]; rewired && !moved && was == "queued" && len(waitingOn(t, byID(allTasks(e.root)), cfg)) == 0 {
			t.d.setStr("status", cfg.columns[0])
			change.set("status", cfg.columns[0])
			moved = true
			if !notYet(t, cfg) {
				freed = []string{id}
			}
		}
		done := moved && t.status() == cfg.done()
		if done || (moved && t.status() == "review" && was != "review") {
			verb := "close"
			if !done {
				verb = "return it"
			}
			forced, err := closing(e.root, id, a.has("force"), past, verb)
			if err != nil {
				return err
			}
			if len(forced) > 0 {
				change.set("forced", forced)
			}
			if !done && !a.has("force") {
				if err := reviewerReported(e.root, id, t); err != nil {
					return err
				}
			}
		}
		t.d.setStr("updated", now())
		if err := writeTask(e.root, t); err != nil {
			return err
		}
		if err := appendLog(e.root, id, change); err != nil {
			return err
		}
		if moved && t.status() != was && t.status() != "" {
			if err := f.entered(t, t.status()); err != nil {
				return err
			}
		}
		if !done {
			return nil
		}
		freed, err = freeWaiting(e.root, cfg, f, id)
		return err
	})
	if err != nil {
		return err
	}
	e.out(a, t.json(), id+" updated"+nowReady(freed))
	printFired(e, a, f)
	return nil
}

func cmdReview(e env, a args) error {
	id, err := need(a, "kanban review <id>")
	if err != nil {
		return err
	}
	return cmdSet(e, args{flags: a.flags, all: a.all, rest: []string{id, "status=review"}})
}

func cmdDone(e env, a args) error {
	id, err := need(a, "kanban done <id>")
	if err != nil {
		return err
	}
	past, err := pastOf(a, id)
	if err != nil {
		return err
	}
	cfg, err := readConfig(e.root)
	if err != nil {
		return err
	}
	var freed []string
	f, err := withEvents(e, cfg, func(f *firing) error {
		t, err := readTask(e.root, id)
		if err != nil {
			return err
		}
		was := t.status()
		forced, err := closing(e.root, id, a.has("force"), past, "close")
		if err != nil {
			return err
		}
		t.d.setStr("status", cfg.done())
		t.d.setStr("updated", now())
		if err := writeTask(e.root, t); err != nil {
			return err
		}
		change := &omap{}
		change.set("status", cfg.done())
		if len(forced) > 0 {
			change.set("forced", forced)
		}
		if err := appendLog(e.root, id, change); err != nil {
			return err
		}
		if was != cfg.done() {
			if err := f.entered(t, cfg.done()); err != nil {
				return err
			}
		}
		freed, err = freeWaiting(e.root, cfg, f, id)
		return err
	})
	if err != nil {
		return err
	}
	o := &omap{}
	o.set("id", id)
	o.set("ready", freed)
	e.out(a, o, id+" done"+nowReady(freed))
	printFired(e, a, f)
	return nil
}

// reviewerReported keeps a reviewer's issue (a parent and a profile ending in -review) out of review while its
// report.md is missing or blank: a reviewer whose kanban report was refused for an empty stdin and who then ran kanban
// review anyway would otherwise hand back findings nobody can read. --force moves it anyway. Other issues may go to
// review without a report.
func reviewerReported(root, id string, t *task) error {
	if t.d.str("parent") == "" || !isReviewProfile(t.d.str("profile")) {
		return nil
	}
	dir, err := taskPath(root, id)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil && !os.IsNotExist(err) {
		return fail("report.md of %s can't be read (%s); fix it, or --force to return it anyway", id, firstLine(err.Error()))
	}
	if strings.TrimSpace(string(b)) == "" {
		return fail("reviewer's issue %s has no report: write it first (kanban report %s < file), or --force to return it anyway", id, id)
	}
	return nil
}

// closing is what an issue must pass to move to done (kanban done, set status=done) or into review
// (kanban review, set status=review): a question not received keeps it where it is (docs/ledger.md,
// Questions). force moves it anyway; past moves it past only the questions it names, so a question
// asked after the caller looked still keeps it (the check runs under the ledger's lock, as kanban ask
// does). The numbers it moved past come back, for the log. verb names the move in the refusal
// ("close", "return it").
func closing(root, id string, force bool, past map[int]bool, verb string) ([]int, error) {
	q, err := readQuestions(root, id)
	if err != nil {
		if force {
			return nil, nil
		}
		return nil, fail("%s (--force to %s anyway)", firstLine(err.Error()), verb)
	}
	nums, names := notReceived(q)
	if force {
		return nums, nil
	}
	var moved []int
	var held []string
	for i, n := range nums {
		if past[n] {
			moved = append(moved, n)
		} else {
			held = append(held, names[i])
		}
	}
	if len(held) > 0 {
		return nil, fail("%s has questions not received: %s (--force to %s anyway)", id, strings.Join(held, ", "), verb)
	}
	return moved, nil
}

func pastOf(a args, id string) (map[int]bool, error) {
	past := map[int]bool{}
	for _, v := range a.all["past"] {
		for _, ref := range splitList(v) {
			qid, ns, ok := strings.Cut(ref, "#")
			n, err := strconv.Atoi(ns)
			if !ok || err != nil || n < 1 {
				return nil, fail("--past takes <id>#<n>,…: %s", ref)
			}
			if ledger.CanonID(qid) != id {
				return nil, fail("--past names %s, a question of another issue than %s", ref, id)
			}
			past[n] = true
		}
	}
	return past, nil
}

func freeWaiting(root string, cfg config, f *firing, id string) ([]string, error) {
	freed := []string{}
	tasks := allTasks(root)
	all := byID(tasks)
	for _, o := range tasks {
		if o.broken != "" || o.status() != "queued" || !slices.Contains(o.after(), id) || len(waitingOn(o, all, cfg)) > 0 {
			continue
		}
		o.d.setStr("status", cfg.columns[0])
		o.d.setStr("updated", now())
		if err := writeTask(root, o); err != nil {
			return nil, err
		}
		change := &omap{}
		change.set("status", cfg.columns[0])
		change.set("freedBy", id)
		if err := appendLog(root, o.id, change); err != nil {
			return nil, err
		}
		if err := f.entered(o, cfg.columns[0]); err != nil {
			return nil, err
		}
		if !notYet(o, cfg) {
			freed = append(freed, o.id)
		}
	}
	return freed, nil
}

func nowReady(freed []string) string {
	if len(freed) == 0 {
		return ""
	}
	return "; now ready: " + strings.Join(freed, ", ")
}

func cmdReport(e env, a args) error {
	id, err := need(a, "kanban report <id> [--append] < file")
	if err != nil {
		return err
	}
	if _, err := readTask(e.root, id); err != nil {
		return err
	}
	text, err := readInput(e, "-")
	if err != nil {
		return err
	}
	// An empty report reached review with its findings unread: the stdin was left unredirected or the heredoc lost
	// its body. Refuse it before report.md or log.jsonl change, so the issue can't move on with nothing to read.
	if strings.TrimSpace(text) == "" {
		return fail("report for %s is empty: pass the report's text on stdin (kanban report %s < file)", id, id)
	}
	appending := a.has("append")
	err = withLock(e.root, lockWait, func() error {
		dir, err := taskPath(e.root, id)
		if err != nil {
			return err
		}
		file := filepath.Join(dir, "report.md")
		if err := checkNoLink(file, true); err != nil {
			return err
		}
		if appending && exists(file) {
			if !strings.HasPrefix(text, "\n") {
				text = "\n" + text
			}
			if err := appendFile(file, []byte(text)); err != nil {
				return err
			}
		} else if err := writeAtomic(file, []byte(text)); err != nil {
			return err
		}
		change := &omap{}
		change.set("report", map[bool]string{true: "append", false: "write"}[appending])
		return appendLog(e.root, id, change)
	})
	if err != nil {
		return err
	}
	e.println(fmt.Sprintf("%s/report.md %s", id, map[bool]string{true: "appended", false: "written"}[appending]))
	return nil
}

// cmdBrief rewrites brief.md with stdin and logs {"brief": "write"}. An issue's brief is otherwise only written by
// kanban add, so a rewrite that went around kanban left no line in log.jsonl.
func cmdBrief(e env, a args) error {
	id, err := need(a, "kanban brief <id> < file")
	if err != nil {
		return err
	}
	if _, err := readTask(e.root, id); err != nil {
		return err
	}
	text, err := readInput(e, "-")
	if err != nil {
		return err
	}
	err = withLock(e.root, lockWait, func() error {
		dir, err := taskPath(e.root, id)
		if err != nil {
			return err
		}
		file := filepath.Join(dir, "brief.md")
		if err := checkNoLink(file, true); err != nil {
			return err
		}
		if err := writeAtomic(file, []byte(text)); err != nil {
			return err
		}
		change := &omap{}
		change.set("brief", "write")
		return appendLog(e.root, id, change)
	})
	if err != nil {
		return err
	}
	e.println(id + "/brief.md written")
	return nil
}

func cmdLint(e env, a args) error {
	problems := []string{}
	cfg, err := readConfig(e.root)
	cfgRead := err == nil
	if err != nil {
		problems = append(problems, "config.yaml: "+firstLine(err.Error()))
		cfg = config{prefix: "W", columns: defaultColumns}
	} else if err := checkSegment("prefix", cfg.prefix); err != nil {
		problems = append(problems, "config.yaml: "+err.Error())
	}
	for _, r := range cfg.repos {
		if !validRepo(r) {
			problems = append(problems, fmt.Sprintf("config.yaml: repos entry %q is not host/owner/repo", r))
		}
	}
	tasks := allTasks(e.root)
	all := byID(tasks)
	for _, t := range tasks {
		if t.broken != "" {
			problems = append(problems, fmt.Sprintf("%s: %s", t.id, t.broken))
			continue
		}
		if own := t.d.get("id"); !isNull(own) && own.Value != t.id {
			problems = append(problems, fmt.Sprintf("%s: id says %s", t.id, own.Value))
		}
		if t.d.str("title") == "" {
			problems = append(problems, t.id+": no title")
		}
		if !cfg.hasColumn(t.status()) {
			problems = append(problems, fmt.Sprintf("%s: status %q is not a column", t.id, t.status()))
		}
		for _, x := range t.after() {
			if all[x] == nil {
				problems = append(problems, fmt.Sprintf("%s: after %s, which doesn't exist", t.id, x))
			}
		}
		if p := t.d.str("parent"); p != "" && all[p] == nil {
			problems = append(problems, fmt.Sprintf("%s: parent %s, which doesn't exist", t.id, p))
		}
		if v := t.d.str("not_before"); v != "" {
			if _, err := time.Parse(notBeforeLayout, v); err != nil {
				problems = append(problems, fmt.Sprintf("%s: not_before %q is not a date (YYYY-MM-DD)", t.id, v))
			}
		}
		if c := ledger.CanonID(t.id); c != t.id {
			problems = append(problems, fmt.Sprintf("%s: not written as an id is (%s), so kanban reads it as another issue", t.id, c))
		}
		if base, _, ok := ledger.SplitRound(t.id); ok {
			if p := t.d.str("parent"); p != base {
				problems = append(problems, fmt.Sprintf("%s: a reviewer's id, but parent is %q, not %s", t.id, p, base))
			}
			if !isReviewProfile(t.d.str("profile")) {
				problems = append(problems, fmt.Sprintf("%s: a reviewer's id, but profile %q doesn't end in -review", t.id, t.d.str("profile")))
			}
		}
		if r := t.repo(); r != "" && cfgRead && !slices.Contains(cfg.repos, r) {
			problems = append(problems, fmt.Sprintf("%s: repo %s is not in config.yaml repos", t.id, r))
		}
	}
	problems = append(problems, lintQuestions(e.root)...)
	problems = append(problems, lintRoutines(e.root, cfg, cfgRead)...)
	o := &omap{}
	o.set("ok", len(problems) == 0)
	o.set("problems", problems)
	text := fmt.Sprintf("ok (%d issues)", len(tasks))
	if len(problems) > 0 {
		text = strings.Join(problems, "\n")
	}
	e.out(a, o, text)
	if len(problems) > 0 {
		return errLint
	}
	return nil
}

func cmdConfig(e env, a args) error {
	const usage = "usage: kanban config set chief_of_staff=<address>  (empty value removes it)"
	if len(a.rest) != 2 || a.rest[0] != "set" || !strings.Contains(a.rest[1], "=") {
		return fail(usage)
	}
	k, v, _ := strings.Cut(a.rest[1], "=")
	if k != "chief_of_staff" {
		return fail("kanban config set changes chief_of_staff only, not %q", k)
	}
	file := filepath.Join(ledgerDir(e.root), "config.yaml")
	err := withLock(e.root, lockWait, func() error {
		if err := checkNoLink(file, true); err != nil {
			return err
		}
		if _, err := readConfig(e.root); err != nil {
			return err
		}
		d, err := readDoc(file)
		if err != nil {
			return err
		}
		change := &omap{}
		if v == "" {
			d.del(k)
			change.set(k, nil)
		} else {
			d.setStr(k, v)
			change.set(k, v)
		}
		if err := writeAtomic(file, d.encode()); err != nil {
			return err
		}
		entry := &omap{}
		entry.set("at", now())
		entry.set("by", who())
		entry.set("config", change)
		return appendEntry(e.root, entry)
	})
	if err != nil {
		return err
	}
	var shown any
	text := "chief_of_staff removed"
	if v != "" {
		shown, text = v, "chief_of_staff: "+v
	}
	e.out(a, map[string]any{k: shown}, text)
	return nil
}
