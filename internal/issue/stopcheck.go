package issue

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"andon/internal/chiefengineer"
	"andon/internal/contract"
	"andon/internal/dispatcher"
	"andon/internal/ledger"
)

const maxBlocks = 3

type stopState struct {
	Pass   int `json:"pass"`
	Blocks int `json:"blocks"`
}

// stopCheck は担当・レビュアーの Stop フック（contract.md §9）。kanban が doing で、前回の通過（無ければ doing に入った行）以後に
// 報告・review・問いのどれも log.jsonl に無く、待ち（waiting）でもなければ {"decision": "block"}。Chief Engineer の課題（profile chief-engineer）は止めない。id を省くと自分の端末のラベル issue= から引く。
// 担当の端末でない・kanban が読めないときは何も出さずに通す。終われば担当へ知らせる裏の仕事が動いている間も通す（background）。
func stopCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 || (len(args) == 1 && !idRe.MatchString(args[0])) {
		fmt.Fprint(stderr, StopCheckUsage)
		return exitUsage
	}
	var in struct {
		StopHookActive bool   `json:"stop_hook_active"`
		TranscriptPath string `json:"transcript_path"`
	}
	if b, err := io.ReadAll(stdin); err == nil && len(bytes.TrimSpace(b)) > 0 {
		json.Unmarshal(b, &in) //nolint:errcheck // 読めなければ stop_hook_active を false とみなす
	}
	id := ""
	if len(args) == 1 {
		id = ledger.CanonID(args[0])
	} else if id = ownIssue(); id == "" {
		return 0
	} else {
		// Chief of Staff の留守にも、core の起き直しでシェルに替わった dispatcher を戻す（ADR-0017 決めたこと 8 の (e)）
		dispatcher.EnsureFromHook("andon issue stop-check")
	}
	pass := func(why string) int {
		if why != "" {
			fmt.Fprintf(stderr, "andon issue stop-check: %s（通す）\n", why)
		}
		return 0
	}
	l, err := ledger.Open()
	if err != nil {
		return pass(err.Error())
	}
	t, err := l.Show(id)
	if err != nil {
		return pass(err.Error())
	}
	path := stopStatePath(l.Slug, id)
	var st stopState
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &st) //nolint:errcheck // 壊れた控えは空から数え直す
	}
	rows := l.Log()
	if st.Pass > len(rows) {
		st = stopState{}
	}
	save := func() error {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		b, err := json.Marshal(st)
		if err != nil {
			return err
		}
		return os.WriteFile(path, append(b, '\n'), 0o644)
	}
	if t.Str("status") != "doing" {
		return pass("")
	}
	// Chief Engineer の課題は止めない: オーナーと端末で対話している間、報告も問いも書かずにターンを終えるのが正常（ADR-0009 決めたこと 10）
	if t.Str("profile") == chiefengineer.Profile {
		return pass("")
	}
	base := st.Pass
	for i, r := range rows {
		if r.ID == id && r.Change["status"] == "doing" && i+1 > base {
			base = i + 1
		}
	}
	for _, r := range rows[base:] {
		if r.ID == id && returned(r.Change) {
			st = stopState{Pass: len(rows)}
			save() //nolint:errcheck // 通す側で、控えが書けなくても通すのは同じ
			return pass("")
		}
	}
	if waiting(l, rows, t) {
		st = stopState{Pass: len(rows)}
		save() //nolint:errcheck // 通す側で、控えが書けなくても通すのは同じ
		return pass("")
	}
	// 裏の仕事の終わりを待つだけのターンは止めない。控えは書かない（裏の仕事が終わって起きたあとは、今までどおり報告か問いを求める）
	if what := background(in.TranscriptPath); what != "" {
		return pass(id + " は裏の仕事（" + what + "）の終わりを待っている")
	}
	if !in.StopHookActive {
		st.Blocks = 0
	}
	st.Blocks++
	if st.Blocks > maxBlocks {
		st.Blocks = 0
		save() //nolint:errcheck // 通す側で、控えが書けなくても通すのは同じ
		return pass(fmt.Sprintf("%s は報告も問いも無いまま %d 回止めた", id, maxBlocks))
	}
	if err := save(); err != nil {
		return pass("控えが書けない: " + err.Error())
	}
	reason := fmt.Sprintf("%s は doing のまま、報告も問いも kanban に無い。報告（andon issue report。レビューを頼むなら review-request）か"+
		"問い（andon issue ask）を書いてから止まる。終わったなら andon issue submit まで。", id)
	b, _ := json.Marshal(map[string]string{"decision": "block", "reason": reason}) //nolint:errcheck // 文字列だけの map の JSON 化は誤りにならない
	fmt.Fprintln(stdout, string(b))
	return 0
}

func returned(c map[string]any) bool {
	if rep := c["report"]; rep == "write" || rep == "append" {
		return true
	}
	if c["status"] == "review" {
		return true
	}
	_, q := c["question"]
	return q && c["status"] == "open"
}

func waiting(l *ledger.Ledger, rows []ledger.Row, t ledger.Issue) bool {
	id := t.Str("id")
	open := map[any]bool{}
	for _, r := range rows {
		if q, ok := r.Change["question"]; ok && r.ID == id {
			open[q] = r.Change["status"] == "open"
		}
	}
	for _, o := range open {
		if o {
			return true
		}
	}
	rep, err := contract.ReadReport(filepath.Join(l.Library(id), "report.json"))
	if err != nil || rep.ReviewRequest == nil {
		return false
	}
	tasks, err := l.List()
	if err != nil {
		return false
	}
	return l.CheckReview(rows, tasks, t, rep.ReviewRequest.Commit, "", nil, nil).State != "current"
}

// background は、担当が起動して終われば担当へ知らせる裏の仕事のうち、まだ動いているものを1つ名指す（無ければ ""）。見るのは2つ:
//   - Claude Code のトランスクリプト（Stop の入力の transcript_path）: 裏で走らせた Bash（toolUseResult の backgroundTaskId）・
//     裏のサブエージェント（isAsync と agentId）・期限のある Monitor（taskId と timeoutMs）のうち、終わりの知らせ
//     （<task-notification> の <task-id>）がまだ無いもの
//   - hc の端末: 親が自分の端末で、終われば親へ知らせる（notify）もの。--no-notify の端末は担当へ知らせないので数えない。
//     起動から maxBackground を過ぎた端末と、status（プログラムが出す作業の状態）が working でない端末も数えない
//
// 自分の端末が作られる前に起動したもの（起き直す前のセッションのもの）は数えない。読めなければ無いとみなす（今までどおり止める）。
// 自分の端末の作られた時刻が読めなければ、トランスクリプトの起動は数えない。
func background(transcript string) string {
	self := os.Getenv("HC_TERMINAL_ID")
	// hc の外（HC_TERMINAL_ID が無い）では下限を置かない。hc の中で自分の端末の作られた時刻が読めなければ、
	// どの起動が今のセッションのものか分からないので、トランスクリプトの起動を待ちに数えない
	var since time.Time
	known := self == ""
	if self != "" {
		if t, err := hcTerminal(self); err == nil && t.CreatedMS > 0 {
			since, known = time.UnixMilli(t.CreatedMS), true
		}
	}
	if known {
		if what := backgroundTask(transcript, since, time.Now()); what != "" {
			return what
		}
	}
	if self == "" {
		return ""
	}
	out, err := exec.Command("hc", "ls", "--json").Output()
	if err != nil {
		return ""
	}
	var ls struct {
		Terminals []struct {
			Address string `json:"address"`
		} `json:"terminals"`
	}
	if json.Unmarshal(out, &ls) != nil {
		return ""
	}
	for _, c := range ls.Terminals {
		if c.Address == self {
			continue
		}
		// 終わらない端末（dev サーバなど）を際限なく待たないよう、裏の Bash と同じく起動から maxBackground まで数える
		// live のまま作業を終えた（status が idle・done・blocked・error の）端末も数えない。status を出さない command は動いている間 live
		if t, err := hcTerminal(c.Address); err == nil && t.Parent == self && t.Notify && t.State == "live" &&
			(t.Status == nil || t.Status.State == "working") && time.Since(time.UnixMilli(t.CreatedMS)) < maxBackground {
			return "hc の端末 " + c.Address
		}
	}
	return ""
}

type hcTerm struct {
	Labels    map[string]string `json:"labels"`
	Parent    string            `json:"parent"`
	Notify    bool              `json:"notify"`
	State     string            `json:"state"`
	CreatedMS int64             `json:"created_ms"`
	Status    *struct {
		State string `json:"state"`
	} `json:"status"`
}

// hcWait は hc get を待つ長さ。フック（edit-check の timeout は 10 秒）が hc の固まりで期限まで待たないよう切る。
var hcWait = 3 * time.Second

func hcTerminal(addr string) (hcTerm, error) {
	var t hcTerm
	ctx, cancel := context.WithTimeout(context.Background(), hcWait)
	defer cancel()
	c := exec.CommandContext(ctx, "hc", "get", addr, "--json")
	c.WaitDelay = time.Second // 子（sleep など）が出力の pipe を持ったままでも待ち切らない
	out, err := c.Output()
	if err != nil {
		return t, err
	}
	return t, json.Unmarshal(out, &t)
}

var (
	taskIDRe     = regexp.MustCompile(`<task-id>([^<\s]+)</task-id>`)
	taskStatusRe = regexp.MustCompile(`<status>[^<]+</status>`)
)

// maxBackground は裏の Bash・サブエージェント・hc の子の端末を待ちに数える長さ。知らせを取りこぼしても（Claude Code が落ちた・
// 知らせの形が変わった）、終わらない仕事（dev サーバなど）でも、この長さを過ぎれば今までどおり止める。
const maxBackground = 2 * time.Hour

// bgLaunch は裏で起動した Claude Code の仕事。until を過ぎたら終わったとみなす（Monitor は期限、ほかは maxBackground）。
type bgLaunch struct {
	id, kind string
	monitor  bool
	agent    bool      // 裏のサブエージェント（edit-check が待つのはこれだけ）
	started  time.Time // 起動の行の時刻（サブエージェントだけ書く）
	until    time.Time
}

// backgroundTask はトランスクリプトから、since より後に裏で起動して終わりの知らせがまだ無い Claude Code の仕事を1つ名指す。
func backgroundTask(path string, since, now time.Time) string {
	if p := pendingTasks(path, since, now); len(p) > 0 {
		return p[0].kind + " " + p[0].id
	}
	return ""
}

// pendingTasks はトランスクリプトから、since より後に裏で起動して終わりの知らせがまだ無い Claude Code の仕事を起動の順に返す。
// 知らせは、知らせの待ち行列に積んだ行（queue-operation）と、知らせを渡した user の行のどちらにあっても読む。
// 裏の Bash とサブエージェントは知らせが1つ来れば終わり。Monitor は出来事ごとにも知らせるので、<status> のある知らせが来れば終わり。
// TaskStop で止めた仕事には知らせが来ないので、TaskStop の結果（task_id）でも終わりと読む。どれも until を過ぎたら終わり。
// 読めなければ無いとみなす。
func pendingTasks(path string, since, now time.Time) []bgLaunch {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close() //nolint:errcheck // 読むだけのファイル
	var started []bgLaunch
	noticed, ended := map[string]bool{}, map[string]bool{}
	r := bufio.NewReader(f)
	for {
		b, err := r.ReadBytes('\n')
		// 起動・止め・知らせの結果には自由な文（プロンプト・command・出力）が入り、ほかの読み手の字を含むことがある。
		// 字で読み手を1つに絞らず、当たる読み手の全部に渡す（読み手は型と欄で行を見分ける）
		if len(b) > 0 {
			if bytes.Contains(b, []byte(`task-notification`)) {
				notified(b, noticed, ended)
			}
			if bytes.Contains(b, []byte(`"backgroundTaskId"`)) || bytes.Contains(b, []byte(`"isAsync"`)) || bytes.Contains(b, []byte(`"taskId"`)) {
				if l, ok := launched(b, since); ok {
					started = append(started, l)
				}
			}
			if bytes.Contains(b, []byte(`"task_id"`)) {
				if id := stopped(b); id != "" {
					ended[id] = true
				}
			}
		}
		if err != nil {
			break
		}
	}
	var pending []bgLaunch
	for _, l := range started {
		switch {
		case ended[l.id], !l.monitor && noticed[l.id], !now.Before(l.until):
			continue
		}
		pending = append(pending, l)
	}
	return pending
}

func launched(b []byte, since time.Time) (bgLaunch, bool) {
	var l struct {
		Type        string          `json:"type"`
		Timestamp   time.Time       `json:"timestamp"`
		IsSidechain bool            `json:"isSidechain"`
		Result      json.RawMessage `json:"toolUseResult"`
	}
	if json.Unmarshal(b, &l) != nil || l.Type != "user" || l.IsSidechain || l.Timestamp.IsZero() || l.Timestamp.Before(since) {
		return bgLaunch{}, false
	}
	var r struct {
		BackgroundTaskID string `json:"backgroundTaskId"`
		IsAsync          bool   `json:"isAsync"`
		AgentID          string `json:"agentId"`
		TaskID           string `json:"taskId"`
		TimeoutMS        int64  `json:"timeoutMs"`
		Persistent       bool   `json:"persistent"`
	}
	if json.Unmarshal(l.Result, &r) != nil {
		return bgLaunch{}, false
	}
	switch {
	case r.BackgroundTaskID != "":
		return bgLaunch{id: r.BackgroundTaskID, kind: "裏の command", until: l.Timestamp.Add(maxBackground)}, true
	case r.IsAsync && r.AgentID != "":
		return bgLaunch{id: r.AgentID, kind: "サブエージェント", agent: true, started: l.Timestamp, until: l.Timestamp.Add(maxBackground)}, true
	case r.TaskID != "" && r.TimeoutMS > 0 && !r.Persistent:
		// 期限の無い（persistent）Monitor は終わらないことがあるので数えない
		return bgLaunch{id: r.TaskID, kind: "Monitor", monitor: true, until: l.Timestamp.Add(time.Duration(r.TimeoutMS) * time.Millisecond)}, true
	}
	return bgLaunch{}, false
}

// stopped は TaskStop の結果の行から、止めた仕事の id を返す（無ければ ""）。
func stopped(b []byte) string {
	var l struct {
		Type   string `json:"type"`
		Result struct {
			TaskID  string `json:"task_id"`
			Message string `json:"message"`
		} `json:"toolUseResult"`
	}
	if json.Unmarshal(b, &l) != nil || l.Type != "user" || !strings.Contains(l.Result.Message, "stopped") {
		return ""
	}
	return l.Result.TaskID
}

// notified は知らせの行の task-id を noticed に、<status> のある（仕事が終わった）知らせの task-id を ended に足す。
func notified(b []byte, noticed, ended map[string]bool) {
	var l struct {
		Type    string `json:"type"`
		Content any    `json:"content"`
		Message struct {
			Content any `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(b, &l) != nil {
		return
	}
	c := l.Content
	switch l.Type {
	case "queue-operation":
	case "user":
		c = l.Message.Content
	default:
		return
	}
	// 中身は文字列か、text の塊の並び（tool_result の塊は読まない。読んだファイルに知らせの形の文字があっても終わりと読まない）
	var texts []string
	switch v := c.(type) {
	case string:
		texts = []string{v}
	case []any:
		for _, e := range v {
			if m, ok := e.(map[string]any); ok && m["type"] == "text" {
				if t, ok := m["text"].(string); ok {
					texts = append(texts, t)
				}
			}
		}
	}
	for _, t := range texts {
		if !strings.HasPrefix(strings.TrimSpace(t), "<task-notification>") {
			continue
		}
		final := taskStatusRe.MatchString(t)
		for _, m := range taskIDRe.FindAllStringSubmatch(t, -1) {
			noticed[m[1]] = true
			ended[m[1]] = ended[m[1]] || final
		}
	}
}

func ownIssue() string {
	addr := os.Getenv("HC_TERMINAL_ID")
	if addr == "" {
		return ""
	}
	out, err := exec.Command("hc", "get", addr, "--json").Output()
	if err != nil {
		return ""
	}
	var t struct {
		Labels map[string]string `json:"labels"`
	}
	if json.Unmarshal(out, &t) != nil || !idRe.MatchString(t.Labels["issue"]) {
		return ""
	}
	return t.Labels["issue"]
}

func stopStatePath(slug, id string) string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".local", "state")
	}
	return filepath.Join(dir, "andon", "stop-check", strings.ReplaceAll(slug, "/", "_")+"-"+id+".json")
}
