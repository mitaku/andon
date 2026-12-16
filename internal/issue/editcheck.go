package issue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"andon/internal/chiefengineer"
	"andon/internal/ledger"
)

// editTools は edit-check が見る Claude Code の書く道具（contract.md §9）。Bash の中の書き込みは見ない。
var editTools = map[string]bool{"Edit": true, "Write": true, "MultiEdit": true, "NotebookEdit": true}

// editCheck は担当・レビュアーの PreToolUse フック（matcher Edit|Write|MultiEdit|NotebookEdit。contract.md §9）。
// 裏で起動したサブエージェント（反論役など）の結果がまだ届いていない間に、課題の worktree の中のファイルへ書こうとしたら
// deny と理由の1行を返す。反論役は渡した差分と worktree を見ているので、待つ間の書き込みは反論を通らない（worker skill §4）。
// 待ちに数えるのは stop-check と同じ読み（pendingTasks）の裏のサブエージェントだけで、終わりの知らせ・TaskStop の結果のあるもの、
// 起動から maxBackground を過ぎたもの、自分の端末が作られる前に起動したものは数えない（落ちたサブエージェントで断り続けない）。
// 担当の端末でない・入力やトランスクリプトや kanban が読めない・worktree の外へ書く・Bash などほかの道具なら何も出さずに通す。
func editCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 || (len(args) == 1 && !idRe.MatchString(args[0])) {
		fmt.Fprint(stderr, EditCheckUsage)
		return exitUsage
	}
	var in struct {
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
		} `json:"tool_input"`
		TranscriptPath string `json:"transcript_path"`
		Cwd            string `json:"cwd"`
	}
	b, err := io.ReadAll(stdin)
	if err != nil || json.Unmarshal(b, &in) != nil || !editTools[in.ToolName] {
		return 0
	}
	target := in.ToolInput.FilePath
	if target == "" {
		target = in.ToolInput.NotebookPath
	}
	if target == "" {
		return 0
	}
	if !filepath.IsAbs(target) {
		if in.Cwd == "" {
			return 0
		}
		target = filepath.Join(in.Cwd, target)
	}
	now := time.Now()
	// 先にトランスクリプトだけを読む（hc も kanban も打たない）。待つサブエージェントが無い書き込みは、ここで通す
	var agents []bgLaunch
	for _, l := range pendingTasks(in.TranscriptPath, time.Time{}, now) {
		if l.agent {
			agents = append(agents, l)
		}
	}
	if len(agents) == 0 {
		return 0
	}
	id := ""
	if len(args) == 1 {
		id = ledger.CanonID(args[0])
	}
	// hc の中では、自分の端末が作られる前に起動したもの（起き直す前のセッションのもの）を数えない。
	// 端末の作られた時刻が読めなければ、どの起動が今のセッションのものか分からないので通す（stop-check と同じ）
	if self := os.Getenv("HC_TERMINAL_ID"); self != "" {
		t, err := hcTerminal(self)
		if err != nil || t.CreatedMS <= 0 {
			return 0
		}
		if id == "" {
			if !idRe.MatchString(t.Labels["issue"]) {
				return 0
			}
			id = t.Labels["issue"]
		}
		since := time.UnixMilli(t.CreatedMS)
		kept := agents[:0]
		for _, l := range agents {
			if !l.started.Before(since) {
				kept = append(kept, l)
			}
		}
		agents = kept
	}
	if id == "" || len(agents) == 0 {
		return 0
	}
	l, err := ledger.Open()
	if err != nil {
		return 0
	}
	t, err := l.Show(id)
	if err != nil {
		return 0
	}
	// Chief Engineer は読むだけのサブエージェントを裏に回し、待つ間も worktree の docs/ に文書を書く（stop-check と同じく外す）
	if t.Str("profile") == chiefengineer.Profile {
		return 0
	}
	wt := t.Worktree() // ~ は HOME に展開する。repo の無い課題（作業フォルダは kanban の issues/<id>）は守る worktree が無い
	if wt == "" || !filepath.IsAbs(wt) || !insideDir(wt, target) {
		return 0
	}
	reason := fmt.Sprintf("%s: 裏で起動したサブエージェント %s の結果がまだ届いていない。届くまで課題の worktree（%s）のファイルを書き換えない"+
		"（反論役は渡した差分と worktree を見ているので、待つ間の書き込みは反論を通らない。worker skill §4）。"+
		"結果が届いてから書く。要らなくなったサブエージェントは TaskStop で止める。", id, agents[0].id, wt)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.Encode(map[string]any{"hookSpecificOutput": map[string]string{ //nolint:errcheck // 文字列だけの map は必ず書ける
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason}})
	stdout.Write(out.Bytes())
	return 0
}

// insideDir は target が dir の中（dir そのものを含む）か。どちらも symlink を辿って比べる。
// target がまだ無い（Write で新しく作る）ときは、在る一番深い親を辿って残りを継ぐ。行き先の無い symlink は行き先を辿る。
func insideDir(dir, target string) bool {
	d, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		d = filepath.Clean(dir)
	}
	rel, err := filepath.Rel(d, resolve(target))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func resolve(p string) string { return resolveN(p, 0) }

// maxLinks は行き先の無い symlink を辿る段の上限（輪で止まらなくならないように）。
const maxLinks = 40

func resolveN(p string, n int) string {
	p = filepath.Clean(p)
	rest := ""
	for {
		r, err := filepath.EvalSymlinks(p)
		if err == nil {
			return filepath.Join(r, rest)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(p, rest)
		}
		// 行き先の無い symlink は、Write がリンクを辿って作るので、行き先から辿り直す
		if fi, e := os.Lstat(p); e == nil && fi.Mode()&fs.ModeSymlink != 0 && n < maxLinks {
			if to, e := os.Readlink(p); e == nil {
				if !filepath.IsAbs(to) {
					to = filepath.Join(filepath.Dir(p), to)
				}
				return resolveN(filepath.Join(to, rest), n+1)
			}
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(p, rest)
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
}
