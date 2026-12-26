package triage

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode"

	"andon/internal/contract"
	ledgercli "andon/internal/ledger"
	"andon/internal/signal"
	"andon/internal/spawn"
	"andon/internal/task"
)

// Item は集めた1項目。key は <slug>:<出どころの id>:<kind>:<本文の sha1>。
type Item struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	From string `json:"from"`
	Repo string `json:"repo"`
	// Commit は repo の最新の main（collect が取ってきたもの。Collected.Commits の写し）。担当はこれを読んで仕分け、
	// 判定に写す（ADR-0030 決めたこと 2）。repo の無い項目と、memory・signal の項目は持たない。
	Commit  string `json:"commit,omitempty"`
	Text    string `json:"text"`
	AgeDays int64  `json:"age_days"`
	// kind: signal の項目だけ: オーナーと担当が読む所と、text（出所のタイトル）が外の人の文であることの印。
	URL       string `json:"url,omitempty"`
	Untrusted bool   `json:"untrusted,omitempty"`
	// kind: gap の項目だけ: kanban の中の、同じ先を名指した別の課題の申告（ADR-0061 決めたこと 8）。
	// 担当はこれを読んで、同じ欠けの根拠が別々に 2 件あるか（決めたこと 7）を決める。
	Prior []PriorGap `json:"prior,omitempty"`
	// Kept は、前までの記録のうちこの key を keep にした回の数（無ければ欄が無い）。仕分けた key は二度と出ないので、
	// 出た項目の前の回は全部 keep で、1 以上なら今回も keep にすると続けて 2 回目以上になる。
	// 担当はこれで、続けて keep の項目を報告の Next の先頭に出す（triage skill §5）。
	Kept int `json:"kept,omitempty"`
	// File は kind: memory の項目だけ: 置き場のファイルの名前（from は名前を詰めるので、別のファイルが同じ from になりうる）。
	// apply はこれで、集めたあとにそのファイルが置き場から消えたかを照らす（ADR-0069 決めたこと 4）。
	File string `json:"file,omitempty"`
	path string // kind: memory の項目のファイル（apply が消す）
	// quiet は、集めに出さない行の印（ADR-0071 決めたこと 2・4・5・6、ADR-0087 決めたこと 2・6）。collect の出力と空きの線の数え
	// （unsorted）は印の付いた項目を落とし、apply の照合は落とさない（決めたこと 7）。出力には出さない。
	quiet bool
}

type PriorGap struct {
	Issue string `json:"issue"`
	Kind  string `json:"kind"`
	Text  string `json:"text"`
}

type ledgerIssue struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	Repo      string   `json:"repo"`
	Created   string   `json:"created"`
	Who       string   `json:"who"`
	Agent     string   `json:"agent"`
	Worktree  string   `json:"worktree"`
	Links     []string `json:"links"`
	NotBefore string   `json:"not_before"`
	Routine   string   `json:"routine"`
	Profile   string   `json:"profile"`
	Batch     string   `json:"batch"`
}

// personSuffix は、オーナーの判断待ちの課題のタイトルの古い末尾（バージョンを上げる前の kanban に残る）。
const personSuffix = "（人の判断待ち）"

// ownerSuffix は、skill が書くようになった新しい末尾（ADR-0036）。読む側は古い末尾と両方を受ける（決めたこと 6）。
const ownerSuffix = "（オーナーの判断待ち）"

func personTitle(title string) bool {
	return strings.HasSuffix(title, personSuffix) || strings.HasSuffix(title, ownerSuffix)
}

func itemKey(slug, from, kind, text string) string {
	sum := sha1.Sum([]byte(text))
	return slug + ":" + from + ":" + kind + ":" + hex.EncodeToString(sum[:])
}

func runCollect(l *ledger, limit int, stdout, stderr io.Writer) error {
	items, waiting, unread, err := l.survey()
	if err != nil {
		return err
	}
	if unread != nil && stderr != nil {
		fmt.Fprintf(stderr, "andon triage: 待つ相手の課題が動いたかを確かめられない（%v）。待つ相手を書いた項目も、20 時間で出す\n", unread)
	}
	if len(items) > limit {
		return limitError{limit: limit, total: len(items)}
	}
	repos, err := l.repos()
	if err != nil {
		return err
	}
	commits, err := latestMains(repos)
	if err != nil {
		return err
	}
	for i, it := range items {
		if carriesCommit(it.Kind) {
			items[i].Commit = commits[it.Repo]
		}
	}
	return writeJSON(stdout, Collected{Commits: commits, Items: items, Waiting: waiting})
}

// Collected は collect の出力。担当はこれをそのまま library/items.json に置き、apply が collect の記録として読む。
// commits は kanban の repo ごとの最新の main（項目の無い repo も。前回までの記録の key を見直すときに照らす）。
type Collected struct {
	Commits map[string]string `json:"commits"`
	Items   []Item            `json:"items"`
	// Waiting は、待つ相手の課題（wait_for）が動くまで items に出さない項目（古い順。無ければ欄が無い）。
	// 相手が長く動かないと項目が見えないまま残るので、担当はこの数といちばん古いものを報告に書く。
	Waiting []Waiting `json:"waiting,omitempty"`
}

// Waiting は、待つ相手の課題が動くまで伏せている項目。
type Waiting struct {
	Key     string `json:"key"`
	From    string `json:"from"`
	WaitFor string `json:"wait_for"`
	Since   string `json:"since"` // 最後に keep にした回の collected
	Days    int64  `json:"days"`  // since から今までの日数
}

func (l *ledger) repos() ([]string, error) {
	out, err := l.kanban("", "list", "--all", "--json")
	if err != nil {
		return nil, fail("kanban を読めない")
	}
	var issues []ledgerIssue
	if err := json.Unmarshal([]byte(out), &issues); err != nil {
		return nil, fail("kanban を読めない")
	}
	var got []string
	for _, t := range issues {
		if t.Repo != "" {
			got = append(got, t.Repo)
		}
	}
	sort.Strings(got)
	return slices.Compact(got), nil
}

// 1つでも取れなければ止まる（古い木で仕分けさせない。ADR-0030 決めたこと 5 の 6）。
// apply が中で集め直すときは打たない（取り直すと、担当が読んだ commit から動く）。
func latestMains(repos []string) (map[string]string, error) {
	commits := map[string]string{}
	for _, repo := range repos {
		c, err := latestMain(repo)
		if err != nil {
			return nil, fail("%s の最新の main を取れない（%v）。古い木で仕分けないよう止まる", repo, err)
		}
		commits[repo] = c
	}
	return commits, nil
}

func carriesCommit(kind string) bool { return kind != "memory" && kind != "signal" }

// 作業ツリーと手元の branch は動かさない（取り直すのは refs/remotes/origin/<既定の branch> だけ）。
func latestMain(repo string) (string, error) { return latestMainCtx(context.Background(), repo) }

// latestMainCtx は latestMain を ctx の期限で打つ（期限を過ぎると git を止めて誤りを返す）。
func latestMainCtx(ctx context.Context, repo string) (string, error) {
	dir, err := spawn.RepoPath(repo)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("checkout が無い: %s", dir)
	}
	gd, err := openClone(ctx, dir)
	if err != nil {
		return "", err
	}
	defer gd.Close() //nolint:errcheck // 読むだけで開いたフォルダ
	sym, err := gitAt(ctx, gd, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return "", err
	}
	def := ""
	for _, ln := range strings.Split(sym, "\n") {
		if f := strings.Fields(ln); len(f) == 3 && f[0] == "ref:" && f[2] == "HEAD" && strings.HasPrefix(f[1], "refs/heads/") {
			def = strings.TrimPrefix(f[1], "refs/heads/")
		}
	}
	if def == "" {
		return "", errors.New("origin の既定の branch が分からない")
	}
	ref := "refs/remotes/origin/" + def
	if _, err := gitAt(ctx, gd, "fetch", "-q", "origin", "+refs/heads/"+def+":"+ref); err != nil {
		return "", err
	}
	return gitAt(ctx, gd, "rev-parse", "--verify", "-q", ref+"^{commit}")
}

// openClone は clone の置き場 dir を確かめて開く（spawn.OpenGitDir）。git -C だけで打つと、dir が repo でないとき（作りかけの clone・
// repo でないフォルダを指す symlink・確かめたあとの差し替え）に、外側の repo の origin と木を clone のものとして読む。
func openClone(ctx context.Context, dir string) (*spawn.GitDir, error) {
	gd, err := spawn.OpenGitDirContext(ctx, dir)
	if err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("git rev-parse: 待つ長さを過ぎた（%v）", ctx.Err())
	}
	if err != nil {
		return nil, fmt.Errorf("checkout を git の repo として読めない（%v）", err)
	}
	return gd, nil
}

// gitIn は clone の置き場 dir を開いて git を 1 回打つ。続けて打つなら openClone で開いた 1 つを gitAt に渡す。
func gitIn(dir string, args ...string) (string, error) {
	return gitInCtx(context.Background(), dir, args...)
}

func gitInCtx(ctx context.Context, dir string, args ...string) (string, error) {
	gd, err := openClone(ctx, dir)
	if err != nil {
		return "", err
	}
	defer gd.Close() //nolint:errcheck // 読むだけで開いたフォルダ
	return gitAt(ctx, gd, args...)
}

// gitAt は開いた置き場で git を打つ。SSH 鍵はセルに無いので、github.com の SSH の URL は HTTPS で読む。
func gitAt(ctx context.Context, gd *spawn.GitDir, args ...string) (string, error) {
	c := spawn.OriginCommand(func(a ...string) *exec.Cmd { return gd.CommandContext(ctx, a...) }, args...)
	c.Env = append(c.Env, "GIT_TERMINAL_PROMPT=0")
	if ctx.Done() != nil {
		// 期限のある呼び出しでは、git の子（remote helper など）も一緒に止める。git だけを止めると、子が標準出力か標準エラーの
		// pipe を持ち続けて読み取りが終わらない。プロセスグループごと止め、それでも閉じない pipe は WaitDelay で切る
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
		c.WaitDelay = time.Second
	}
	var errb strings.Builder
	c.Stderr = &errb
	out, err := c.Output()
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("git %s: 待つ長さを過ぎた（%v）", args[0], ctx.Err())
		}
		return "", fmt.Errorf("git %s: %v %s", args[0], err, msg)
	}
	return strings.TrimSpace(string(out)), nil
}

// 読むだけで、kanban にもリポジトリにも書かない（main を取り直すのは runCollect の latestMains）。
// survey は、出す項目と、待つ相手の課題が動くまで伏せた項目を返す。unread は、待つ相手が動いたかを確かめられなかった理由
// （読めたか、待つ相手を書いた項目が無ければ nil。集めは止めない）。
func (l *ledger) survey() (items []Item, waiting []Waiting, unread, err error) {
	records, err := l.records()
	if err != nil {
		return nil, nil, nil, err
	}
	signals, err := l.loadSignals()
	if err != nil {
		return nil, nil, nil, err
	}
	return l.listFrom(records, signals)
}

// 並びと上限は出す項目の数で決めるので、伏せる分を先に除いてから並べる。
func (l *ledger) listFrom(records []record, signals []signal.Record) (items []Item, waiting []Waiting, unread, err error) {
	items, err = l.collectFrom(records, signals)
	if err != nil {
		return nil, nil, nil, err
	}
	keeps := lastKeeps(records, l.now)
	waits, unread, err := l.loadWaits(keeps)
	if err != nil {
		return nil, nil, nil, err
	}
	items, waiting = withoutHeld(withoutQuiet(items), keeps, waits, l.now)
	return prioritize(withKept(items, records)), waiting, unread, nil
}

// withoutQuiet は、仕分けても何も変わらない行の項目を除く（ADR-0071 決めたこと 7）。除いた行の閉じた記録は作らない。
func withoutQuiet(items []Item) []Item {
	return slices.DeleteFunc(items, func(it Item) bool { return it.quiet })
}

// withKept は、前までの記録がその key を keep にした回の数を項目に書く。1つの記録は 1 回と数える。
// 時刻を読めない記録も数える（伏せるかとは別で、keep にしたことは変わらない）。
func withKept(items []Item, records []record) []Item {
	kept := map[string]int{}
	for _, r := range records {
		once := map[string]bool{}
		for _, it := range r.items {
			if k := it.key(); it.decision() == "keep" && !once[k] {
				once[k] = true
				kept[k]++
			}
		}
	}
	for i := range items {
		items[i].Kept = kept[items[i].Key]
	}
	return items
}

// lastKeep は、項目を最後に keep にした回の集めた時刻と、その判定が書いた待つ相手の課題（無ければ空）。
type lastKeep struct {
	at      time.Time
	waitFor string
}

// lastKeeps は、key ごとの最後の keep を返す。
// 時刻を読めない記録と、now より先の時刻の記録は数えない（書き誤りで項目がいつまでも消えないように）。
func lastKeeps(records []record, now time.Time) map[string]lastKeep {
	last := map[string]lastKeep{}
	for _, r := range records {
		if r.collected.IsZero() || r.collected.After(now) {
			continue
		}
		for _, it := range r.items {
			if k := it.key(); it.decision() == "keep" && r.collected.After(last[k].at) {
				last[k] = lastKeep{r.collected, it.waitFor()}
			}
		}
	}
	return last
}

// waits は、待つ相手の課題の今の状態と、最後に動いた時刻。
type waits struct {
	status map[string]string    // 課題の id → 状態（kanban にある課題だけ）
	moved  map[string]time.Time // 課題の id → kanban の履歴の最後の行の時刻
}

// loadWaits は、待つ相手を書いた keep があるときだけ、kanban の課題と履歴を読む。履歴を読み切れなければ、動いたかを言い切れないので
// 空の waits と理由を返す（どの項目も今までどおり時間で戻る）。
func (l *ledger) loadWaits(keeps map[string]lastKeep) (w waits, unread, err error) {
	named := false
	for _, k := range keeps {
		named = named || k.waitFor != ""
	}
	if !named {
		return waits{}, nil, nil
	}
	rows, err := ledgercli.At(l.root).ReadWholeLog()
	if err != nil {
		return waits{}, err, nil
	}
	out, err := l.kanban("", "list", "--all", "--json")
	if err != nil {
		return waits{}, nil, fail("kanban を読めない")
	}
	var issues []ledgerIssue
	if err := json.Unmarshal([]byte(out), &issues); err != nil {
		return waits{}, nil, fail("kanban を読めない")
	}
	w = waits{status: map[string]string{}, moved: map[string]time.Time{}}
	for _, t := range issues {
		w.status[ledgercli.CanonID(t.ID)] = t.Status
	}
	for _, r := range rows {
		if r.ID == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, r.At)
		if err != nil {
			at = l.now // 時刻を読めない行は、今動いたと読む（伏せすぎない側）
		}
		if at.After(w.moved[r.ID]) {
			w.moved[r.ID] = at
		}
	}
	return w, nil, nil
}

// holds は、最後の keep の待つ相手を理由に伏せ続けるか（wait）と、相手が動いたので時間を待たずに出すか（moved）を返す。
// どちらも false なら、今までどおり時間で伏せる: 待つ相手を書いていない・相手が kanban に無い・keep の前にもう done で、これから動かない。
func (w waits) holds(k lastKeep) (wait, moved bool) {
	status, found := w.status[k.waitFor]
	if k.waitFor == "" || !found {
		return false, false
	}
	// 履歴の時刻は秒までなので、keep と同じ秒の行も動いたと読む
	if !w.moved[k.waitFor].Before(k.at.Truncate(time.Second)) {
		return false, true
	}
	return status != "done", false
}

// withoutHeld は、最後に keep にした回の判定が待つ相手の課題を書いた項目を、その課題が動くまで除き、除いた項目を waiting に返す。
// ほかの項目は、その回の集めた時刻から項目の種類の伏せる時間（holdFor）たつまで除く
// （ADR-0047 決めたこと 19・ADR-0087 決めたこと 4）。待つ課題の行（person と issue）は、待つ相手によらず時間で伏せる。
func withoutHeld(items []Item, keeps map[string]lastKeep, w waits, now time.Time) (shown []Item, waiting []Waiting) {
	shown = slices.DeleteFunc(items, func(it Item) bool {
		k, ok := keeps[it.Key]
		if !ok {
			return false
		}
		if !waitingKind(it.Kind) {
			switch wait, moved := w.holds(k); {
			case wait:
				waiting = append(waiting, Waiting{Key: it.Key, From: it.From, WaitFor: k.waitFor,
					Since: k.at.UTC().Format(time.RFC3339), Days: int64(now.Sub(k.at) / (24 * time.Hour))})
				return true
			case moved:
				return false
			}
		}
		return now.Sub(k.at) < holdFor(it.Kind)
	})
	sort.SliceStable(waiting, func(i, j int) bool { return waiting[i].Since < waiting[j].Since })
	return shown, waiting
}

// personAdded は、トリアージの apply が person の課題を足す途中で止まった項目（pending。記録に足している印だけが残る）のうち、
// 課題を足したもの（束の手作業は、束に行を足したもの）の key を返す。足したかは、依頼書の「出どころ: 」の行の先頭の key で決める（手作業は addHandWork が、判断は
// andon issue ask --new と同じ関数が、出どころの key を先頭に書く）。タイトルと作った時刻では、同じタイトルの別の課題と見分けられない。
// 足していない key は collect が出し直す（課題の無いまま仕分け済みにしない）。読むのは印より後（秒で切り捨て）に作った課題の
// 依頼書だけで、依頼書が無い課題は飛ばし、在るのに読めなければ、足したかを決められないので誤りを返す。
func (l *ledger) personAdded(issues []ledgerIssue, pending []item) (map[string]bool, error) {
	var since time.Time
	for i, it := range pending {
		at, err := time.Parse(time.RFC3339, it.str("adding_at"))
		if err != nil {
			at = time.Time{} // 印の時刻を読めなければ、全部の課題を読む
		}
		if i == 0 || at.Before(since) {
			since = at
		}
	}
	since = since.Truncate(time.Second)
	added := map[string]bool{}
	// 束の行（batch の手作業）は、作った時刻によらず、束の課題の記録（library/batch.jsonl）の出どころの鍵で決める。前からある置いてある束に
	// 足した行は、印より前に作った課題に入る（ADR-0074 決めたこと 11）。記録を読めなければ、足したかを決められないので誤りを返す
	var batches []ledgercli.Issue
	for _, t := range issues {
		if t.Batch != "" {
			if !idRe.MatchString(t.ID) {
				return nil, fail("kanban の id が不正")
			}
			batches = append(batches, ledgercli.Issue{"id": t.ID, "batch": t.Batch})
		}
	}
	keys, err := task.Keys(ledgercli.At(l.root), batches)
	if err != nil {
		return nil, fail("%v（トリアージが足す途中で止まった person の項目を、束の行と照らせない）", err)
	}
	for k := range keys {
		added[k] = true
	}
	for _, t := range issues {
		if made, err := time.Parse(time.RFC3339, t.Created); err == nil && made.Before(since) {
			continue
		}
		// 束の依頼書は行を記録に足す前に書く（internal/task の addRow）ので、束の行を足したかは上の記録だけで決め、依頼書を読まない
		if t.Batch != "" {
			continue
		}
		if !idRe.MatchString(t.ID) {
			return nil, fail("kanban の id が不正")
		}
		b, err := os.ReadFile(filepath.Join(l.dir, "issues", t.ID, "brief.md"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, fail("課題 %s の依頼書を読めない（トリアージが足す途中で止まった person の項目を、課題と照らせない）", t.ID)
		}
		for _, ln := range splitLines(b) {
			if rest, ok := strings.CutPrefix(ln, "出どころ: "); ok {
				key, _, _ := strings.Cut(rest, " / ")
				added[strings.TrimSpace(key)] = true
			}
		}
	}
	return added, nil
}

// 伏せている keep（時間の内のものも、待つ相手が動いていないものも）も入る: apply はこれで key を照らすので、伏せた項目も key の名指しで見直して閉じられる。
func (l *ledger) collectFrom(records []record, signals []signal.Record) ([]Item, error) {
	out, err := l.kanban("", "list", "--all", "--json")
	if err != nil {
		return nil, fail("kanban を読めない")
	}
	var issues []ledgerIssue
	if err := json.Unmarshal([]byte(out), &issues); err != nil {
		return nil, fail("kanban を読めない")
	}
	seen := map[string]bool{}
	var pending []item // person の項目のうち、足している印だけが残って作った課題の無いもの
	for _, r := range records {
		for _, it := range r.items {
			// keep は次回に回しただけで、仕分けは済んでいない。
			if it.decision() == "keep" {
				continue
			}
			if adding, _ := it["adding"].(bool); adding && it.decision() == "person" && it.str("created_issue") == "" {
				pending = append(pending, it)
				continue
			}
			seen[it.key()] = true
		}
	}
	if len(pending) > 0 {
		added, err := l.personAdded(issues, pending)
		if err != nil {
			return nil, err
		}
		for _, it := range pending {
			if added[it.key()] {
				seen[it.key()] = true
			}
		}
	}
	terms, err := l.terminalIssues()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Created != issues[j].Created {
			return issues[i].Created < issues[j].Created
		}
		return issues[i].ID < issues[j].ID
	})

	gaps := l.reportGaps(issues)
	byKey := map[string]Item{}
	for _, t := range issues {
		if !idRe.MatchString(t.ID) {
			return nil, fail("kanban の id が不正")
		}
		age := ageDays(t.Created, l.now)
		// 同じ key が印の付く行と付かない行の両方から来たら、印を付けない（どちらかの行が中身を持つ）。
		emitAs := func(kind, text string, quiet bool) {
			k := itemKey(l.slug, t.ID, kind, text)
			if seen[k] {
				return
			}
			if it, dup := byKey[k]; !dup {
				byKey[k] = Item{Key: k, Kind: kind, From: t.ID, Repo: t.Repo, Text: text, AgeDays: age, quiet: quiet}
			} else if it.quiet && !quiet {
				it.quiet = false
				byKey[k] = it
			}
		}
		emit := func(kind, text string) { emitAs(kind, text, false) }
		person := t.Who == "person" || personTitle(t.Title)
		triageIssue := IsTriageIssue(IssueFields{Routine: t.Routine, Title: t.Title, Repo: t.Repo, Who: t.Who})
		// not_before が未来の課題は、見る日まで出さない（閉じられないように。ADR-0011 決めたこと 7）。
		if (t.Status == "todo" || t.Status == "queued") && !notYet(t.NotBefore, l.tz, l.now) {
			if person {
				emit("person", t.Title)
			} else if t.Agent == "" {
				emit("issue", t.Title)
			}
		}
		if t.Status == "done" && l.leftover(t, terms) {
			text := "片付け: " + t.ID
			if wt := expandHome(t.Worktree); wt != "" {
				text += " worktree=" + wt
			}
			emit("leftover", text)
		}
		if t.Status != "done" && t.Status != "review" {
			continue
		}
		// 申告は報告の JSON から拾う（種類と先を文から読み取らない。ADR-0061 決めたこと 6）。報告の文が読めなくても拾う。
		for _, g := range gaps[t.ID] {
			k := itemKey(l.slug, t.ID, "gap", gapText(g))
			if seen[k] {
				continue
			}
			if _, dup := byKey[k]; !dup {
				byKey[k] = Item{Key: k, Kind: "gap", From: t.ID, Repo: t.Repo, Text: gapText(g), AgeDays: age, Prior: priorGaps(gaps, t.ID, g.Where)}
			}
		}
		body, err := os.ReadFile(filepath.Join(l.dir, "issues", t.ID, "report.md"))
		if err != nil || !hasHeading(body) {
			// オーナーの課題は報告を書かないのがふつう。読む中身が無いので項目にしない（ADR-0030 決めたこと 5 の 2）。
			// レビュアーの子課題は、成果の行き先が担当の工程なので、印を付ける（ADR-0071 決めたこと 4）。
			if !person {
				emitAs("unreadable", "報告が無い・読めない、または見出しが無い", reviewerIssue(t))
			}
			continue
		}
		reviewer := reviewerIssue(t)
		for _, ln := range reportLines(body) {
			// トリアージの課題の報告の Next と見送りは、Chief of Staff が適用のターンに読む行（ADR-0071 決めたこと 2）。
			// レビュアーの子課題の For AGENTS.md: の行は、担当の報告や PR の文を写した語で、作法の行き先は担当の工程（ADR-0071 決めたこと 4 と同じ線）。
			quiet := ln.quiet || triageIssue && (ln.kind == "next" || ln.kind == "waived" && !ln.keeps) || reviewer && ln.kind == "agents"
			emitAs(ln.kind, ln.text, quiet)
		}
	}
	mem, err := l.memoryItems()
	if err != nil {
		return nil, err
	}
	sig := l.signalItems(issues, signals)
	for _, it := range append(mem, sig...) {
		if _, dup := byKey[it.Key]; !seen[it.Key] && !dup {
			byKey[it.Key] = it
		}
	}
	items := make([]Item, 0, len(byKey))
	for _, it := range byKey {
		items = append(items, it)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].AgeDays != items[j].AgeDays {
			return items[i].AgeDays > items[j].AgeDays
		}
		return items[i].Key < items[j].Key
	})
	return items, nil
}

// prioritize は、上限の既定を超える日に memory と signal を先頭に寄せる（その中と残りは古い順のまま）。
// 担当は先頭から N 件だけ仕分けるので、古い順のままだと後ろに来る memory と signal がいつまでも仕分けられない。
func prioritize(items []Item) []Item {
	if len(items) > DefaultLimit {
		sort.SliceStable(items, func(i, j int) bool { return firstOverLimit(items[i].Kind) && !firstOverLimit(items[j].Kind) })
	}
	return items
}

// firstOverLimit は、項目が上限の既定を超える日に先頭に寄せる kind か。memory は仕分けるまで全部の役に載り続け、signal は外の不具合。
func firstOverLimit(kind string) bool { return kind == "memory" || kind == "signal" }

func ageDays(created string, now time.Time) int64 {
	const layout = "2006-01-02T15:04:05Z"
	t, err := time.Parse(layout, created)
	if err != nil || len(created) != len(layout) { // 小数の秒は読まない（仮設の jq と同じ）
		return 0
	}
	return max(int64(now.Sub(t)/(24*time.Hour)), 0)
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~") {
		return os.Getenv("HOME") + p[1:]
	}
	return p
}

func (l *ledger) terminalIssues() (map[string]bool, error) {
	got := map[string]bool{}
	if _, err := exec.LookPath("hc"); err != nil {
		return got, nil
	}
	out, err := exec.Command("hc", "ls", "--all", "--json", "--label", "project="+l.slug).Output()
	if err != nil {
		return nil, fail("端末一覧を読めない")
	}
	var v struct {
		Terminals []struct {
			Labels map[string]any `json:"labels"`
		} `json:"terminals"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fail("端末一覧を読めない")
	}
	for _, t := range v.Terminals {
		if s, ok := t.Labels["issue"].(string); ok {
			got[s] = true
		}
	}
	return got, nil
}

func (l *ledger) leftover(t ledgerIssue, terms map[string]bool) bool {
	wt := expandHome(t.Worktree)
	if wt != "" {
		if _, err := os.Stat(wt); err == nil {
			return true
		}
		if t.Repo != "" {
			root, err := spawn.GhqRoot()
			if err != nil {
				root = filepath.Join(os.Getenv("HOME"), ".ghq")
			}
			repo := filepath.Join(root, t.Repo)
			if st, err := os.Stat(repo); err == nil && st.IsDir() {
				// 置き場が正しい clone を指す symlink でも読む（読むだけなので、辿った先が repo の根ならよい）
				if real, err := filepath.EvalSymlinks(repo); err == nil {
					repo = real
				}
				out, err := gitIn(repo, "worktree", "list", "--porcelain")
				if err == nil {
					for _, ln := range strings.Split(out, "\n") {
						if ln == "worktree "+wt {
							return true
						}
					}
				}
			}
		}
	}
	return terms[t.ID]
}

// reviewerIssue は、レビュアーの子課題か（andon waiting と同じ線。id が周回の形か、プロファイルが -review で終わる）。
func reviewerIssue(t ledgerIssue) bool {
	_, _, round := ledgercli.SplitRound(t.ID)
	return round || strings.HasSuffix(t.Profile, "-review")
}

func hasHeading(body []byte) bool {
	for _, ln := range splitLines(body) {
		if strings.HasPrefix(ln, "## ") {
			return true
		}
	}
	return false
}

// splitLines は改行（\n）で切る。\r は行に残す（本文の sha1 が仮設と同じになるように）。
func splitLines(body []byte) []string {
	if len(body) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
}

// reportLine は報告の 1 行。quiet は、集めに出さない行の印（ADR-0071 決めたこと 5・6、ADR-0087 決めたこと 2。Item の quiet）。
type reportLine struct {
	kind, text string
	quiet      bool
	// keeps は、行がトリアージの課題の見送りの行を落とす決まりを当てない節（keepSection）にあるか。オーナーに聞くことの節では、
	// 問いの続きを見送りの続きとして落とさない（Remember の節の行は、どの課題でも印が付く。ADR-0087 決めたこと 2）。
	keeps bool
}

var (
	bulletRe = regexp.MustCompile(`^\s*[-*]`)
	// planDiffRe は Remember の節の「計画との差:」の行（worker skill の報告の書式で担当が必ず書く行。箇条書きでも）。
	planDiffRe = regexp.MustCompile(`^\s*(?:[-*]\s*)?計画との差:`)
)

// report.json が無い・読めない課題は申告が無いものとして読む（collect を止めない。報告の文の読めなさは unreadable が拾う）。
func (l *ledger) reportGaps(issues []ledgerIssue) map[string][]contract.Gap {
	got := map[string][]contract.Gap{}
	for _, t := range issues {
		r, err := contract.ReadReport(filepath.Join(l.dir, "issues", t.ID, "library", "report.json"))
		if err == nil && len(r.Gaps) > 0 {
			got[t.ID] = r.Gaps
		}
	}
	return got
}

// gapText は申告の項目の文: 「<種類> <先>: <本文>」と、直し方があれば「 直し方: <直し方>」。key はこの文の sha1。
func gapText(g contract.Gap) string {
	s := g.Kind + " " + g.Where + ": " + g.Text
	if g.Proposal != nil {
		s += " 直し方: " + *g.Proposal
	}
	return s
}

// gapWhere は申告の先を比べる形にする（前後の空白と先頭の ./ を除き、パスを整える）。先が言えない申告（unknown）は空で、どれとも同じにしない。
func gapWhere(w string) string {
	w = strings.TrimSpace(w)
	if w == "" || w == "unknown" {
		return ""
	}
	return path.Clean(strings.TrimPrefix(w, "./"))
}

func priorGaps(gaps map[string][]contract.Gap, id, where string) []PriorGap {
	w := gapWhere(where)
	if w == "" {
		return nil
	}
	var ids []string
	for other := range gaps {
		if other != id {
			ids = append(ids, other)
		}
	}
	sort.Strings(ids)
	var got []PriorGap
	for _, other := range ids {
		for _, g := range gaps[other] {
			if gapWhere(g.Where) == w {
				got = append(got, PriorGap{Issue: other, Kind: g.Kind, Text: g.Text})
			}
		}
	}
	return got
}

// waivedSection は、見送りの行を項目に出す節か（ADR-0087 決めたこと 2）。`## Next` とオーナーに聞くことの節（古い見出しも）だけで、
// ほかの節（`## Remember` も）の見送りの行とその続きの箇条書きには印を付ける。
func waivedSection(s string) bool { return nextSection(s) || questionSection(s) }

// nextSection と questionSection は、Next の節とオーナーに聞くことの節（古い見出しも。ADR-0036 決めたこと 6）の見出しか。
// 見出しの後ろに語が続いても同じ節と読む（「## オーナーに聞くこと（答えを受けた）」）。種類の決め方・見送りを出す節・
// トリアージの課題の見送りを落とさない節（keepSection）が、同じ見分けを使う。見出しの行末の空白は reportLines が落とす。
func nextSection(s string) bool { return strings.HasPrefix(s, "Next") }

func questionSection(s string) bool {
	return strings.HasPrefix(s, "人に聞くこと") || strings.HasPrefix(s, "オーナーに聞くこと")
}

// keepSection は、トリアージの課題の見送りの行を落とす決まりを当てない節か（同じ行や続きの行に次の問いが書かれうる
// オーナーに聞くことと、どの課題でも行に印を付ける Remember）。Next は、トリアージの課題では行ごと落とす
// （ADR-0071 決めたこと 2）ので、ここに入れない。表の行を表として扱わない節もこれと Next である。
func keepSection(s string) bool { return s == "Remember" || questionSection(s) }

// nothingWords は、それだけでは何も言わない行の本文（ADR-0071 決めたこと 6）。
var nothingWords = map[string]bool{"無し": true, "なし": true, "特に無し": true, "特になし": true}

// nothingLine は、行頭の箇条書きの印と前後の空白を除いた本文が「無し」だけ（句点が付いてもよい）の行か。
func nothingLine(ln string) bool {
	body := strings.TrimFunc(ln, unicode.IsSpace)
	if loc := bulletRe.FindStringIndex(body); loc != nil {
		body = strings.TrimFunc(body[loc[1]:], unicode.IsSpace)
	}
	return nothingWords[strings.TrimSuffix(body, "。")]
}

// tableRow は Markdown の表の行（先頭の空白を除いて | で始まる行）か。
func tableRow(ln string) bool { return strings.HasPrefix(strings.TrimLeft(ln, " \t"), "|") }

// Remember の節の「計画との差:」の行は拾わない（ADR-0030 決めたこと 5 の 2。振り返りと measure は別に読む）。
// Remember の節の行（「見送」を含む行も）と、`## Next`・オーナーに聞くことの節の外の見送りの行とその下の箇条書きと、
// 本文が「無し」だけの行は、種類と本文を変えずに印を付けて返す（key を変えない。ADR-0071 決めたこと 7・ADR-0087 決めたこと 2・6）。
// Remember の節の For AGENTS.md: の行には印を付けない。
// 同じ 3 つの節の外の表の行は、「見送」か「For AGENTS.md:」を含んでも、同じく種類と本文を変えずに印を付ける。表の行は見送りの続きを始めず、前の続きも切る。
func reportLines(body []byte) []reportLine {
	var got []reportLine
	section, waived, quietRun := "", false, false
	for _, ln := range splitLines(body) {
		if rest, ok := strings.CutPrefix(ln, "## "); ok {
			section, waived = strings.TrimRightFunc(rest, unicode.IsSpace), false // 行末の空白と CRLF の \r は見出しの名前に入れない
		}
		// 申告の節（## Gaps）は report.json の gaps の写しで、申告は JSON から拾う。行はどの種類の項目にもしない（ADR-0061 決めたこと 6）。
		if section == "Gaps" {
			continue
		}
		if strings.TrimFunc(ln, unicode.IsSpace) == "" || (section == "Remember" && planDiffRe.MatchString(ln)) {
			waived = false
			continue
		}
		kind, quiet := "", false
		// 表の行は、前のトリアージの報告の要約表や振り返りの表の写しで、見送りの行でも For AGENTS.md の行でもない。
		table := tableRow(ln) && !keepSection(section) && !nextSection(section)
		switch {
		case strings.Contains(ln, "For AGENTS.md:"):
			kind, quiet = "agents", table
			if table {
				waived = false // 表の行は前の見送りの続きを切る（表の下の箇条書きを見送りにしない）
			}
		case table && strings.Contains(ln, "見送"):
			kind, quiet, waived = "waived", true, false
		case strings.Contains(ln, "見送"):
			kind, waived = "waived", true
			quietRun = !waivedSection(section)
			quiet = quietRun
		case waived && bulletRe.MatchString(ln):
			kind, quiet = "waived", quietRun
		case !strings.HasPrefix(ln, "#"):
			waived = false
			switch {
			case nextSection(section):
				kind = "next"
			case section == "Remember":
				kind, quiet = "remember", true // 学びは振り返りと wiki が読む（ADR-0087 決めたこと 2）
			case questionSection(section): // 古い見出しも読む（ADR-0036 決めたこと 6）
				kind = "question"
			}
		}
		if kind != "" {
			got = append(got, reportLine{kind, ln, quiet || nothingLine(ln), keepSection(section)})
		}
	}
	return got
}
