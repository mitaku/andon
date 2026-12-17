package measure

import (
	"path/filepath"
	"time"

	"andon/internal/ledger"
	"andon/internal/sessionlog"
)

// Tokens は課題1件のトークン数（docs/decisions/2026-11-12-measure-tokens.md）。
type Tokens struct {
	Issue  string      `json:"issue"`
	Source string      `json:"source"`           // 引いた記録: claude（Claude Code のセッション）か codex（Codex の rollout）
	Usage  *TokenUsage `json:"usage"`            // 記録が無いか、読み切れなかった記録があれば null（0 と分ける）
	Unread bool        `json:"unread,omitempty"` // 読み切れなかった記録がある（usage は null。記録が無いのとは分ける）
}

// TokenUsage は入力・出力・キャッシュの読み書き（ドルに直さない。数え方は sessionlog と同じ）。
type TokenUsage = sessionlog.Usage

// ClaudeDir は Claude Code の設定の置き場（CLAUDE_CONFIG_DIR。無ければ ~/.claude）。
func ClaudeDir() string { return sessionlog.ClaudeDir() }

// CodexSessions は Codex の記録の置き場（CODEX_HOME。無ければ ~/.codex）/sessions。
func CodexSessions() string { return sessionlog.CodexSessions() }

// tokens は期間に log.jsonl の行がある課題（id の順）のトークン数を、課題の記録の全体から数える。出所はハーネスの表
// （ledger.Harness の Tokens）で決まる。Claude は issue.yaml の session の記録（とそのサブエージェントの記録）、Codex は cwd が
// 課題の cwd の rollout 全部。出所の無いハーネス（agy）の課題は行を出さない（行が無いことが「記録なし」で、0 として数えない。
// ADR-0070 決めたこと 18）。
func (r *reader) tokens(o Options, ids []string, byID map[string]*issue, active map[string]bool) []Tokens {
	out := []Tokens{}
	var codex map[string][]string
	var codexUnread bool // どの課題のものか読めない rollout がある（Codex の課題は全部、未計測）
	for _, id := range ids {
		if !active[id] {
			continue
		}
		t := byID[id]
		x := Tokens{Issue: id, Source: ledger.HarnessOf(t.profile).Tokens}
		switch x.Source {
		case "codex":
			if codex == nil {
				codex, codexUnread = sessionlog.CodexByCwd(o.CodexSessions, r.skipped1)
			}
			var files []string
			for _, d := range t.cwds(r.dir) {
				files = append(files, codex[d]...)
			}
			// rollout ごとに最後の積み上がった数を足す。記録が無ければ nil。読み切れなかった rollout があれば nil と unread（未計測）
			x.Usage, x.Unread = sessionlog.Codex(files, r.skipped1)
			if codexUnread {
				x.Usage, x.Unread = nil, true
			}
		case "claude":
			x.Usage, x.Unread = r.claudeUsage(o.ClaudeDir, t.session)
		default:
			continue
		}
		out = append(out, x)
	}
	return out
}

// cwds は課題の担当が起きうる所: kanban の issues/<id>/（レビュアー・repo の無い課題）と worktree（repo のある担当）。
// どちらもその課題だけの場所なので、ほかの課題の記録は混ざらない。
func (t *issue) cwds(dir string) []string {
	if a, err := filepath.Abs(dir); err == nil {
		dir = a
	}
	out := []string{filepath.Join(dir, "issues", t.id)}
	if t.worktree != "" && filepath.Clean(t.worktree) != out[0] {
		out = append(out, filepath.Clean(t.worktree))
	}
	return out
}

// claudeUsage は Claude Code のセッションの記録のトークン（sessionlog.Claude）。記録が1つも無ければ nil。読み切れなかった
// 記録がある（Unread。読めた分だけの数は足りない）なら nil と unread（未計測。0 トークンとも、読めた分とも数えない）。
func (r *reader) claudeUsage(dir, session string) (*TokenUsage, bool) {
	l := sessionlog.Claude(dir, session, r.skipped1)
	switch {
	case l == nil:
		return nil, false
	case l.Unread:
		return nil, true
	}
	return &l.Usage, false
}

// skipped1 は sessionlog が読めなかった行を、measure の skipped に1件足す（sessionlog は理由を文で渡す）。
func (r *reader) skipped1(src string, line int, reason string) {
	r.skip(src, line, "%s", reason)
}

func active(rows []logRow, in func(time.Time) bool) map[string]bool {
	m := map[string]bool{}
	for _, row := range rows {
		if in(row.at) {
			m[row.id] = true
		}
	}
	return m
}
