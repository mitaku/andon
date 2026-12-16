package dispatcher

import (
	"strings"
	"time"

	"andon/internal/ledger"
)

// 報告を返したレビュアーの片付け（docs/dispatcher.md §2.18・§7.2 #35。decisions/2026-12-16-close-returned-reviewer.md）。
// レビュアーは報告を返したあと（kanban review）も、端末を閉じないと元の課題の finish まで生きる。Codex の端末は待っている間も
// CPU を使う。レビュアーの課題は回ごとに別の子課題（<id>-r<回>）と別の端末なので、返したレビュアーの端末を次の回が使うことは無い。
// dispatcher は、返してから reviewerLinger たち、端末がターンを終えている（idle・done）か無いレビュアーの課題に
// andon issue finish を打つ。finish は端末を止めて消し、端末が残したプロセスを止め、detached の worktree を消して done にする。
// レビュアーの記録（issues/<rev>/ の報告と library/findings.json）は消さない。

// reviewerLinger は、レビュアーが返してから片付けるまでの間。返した直後にレビュアーが報告を直しに戻る（review から doing）ことが
// あるので（実例は返して 3 分半後）、すぐには閉じない。
const reviewerLinger = 10 * time.Minute

// ReturnedAt は、課題 id の status を最後に書いた行が review なら、その時刻を返す。行が無い・最後が review でない・時刻が
// 読めなければ false。
func ReturnedAt(rows []ledger.Row, id string) (time.Time, bool) {
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		if ledger.CanonID(r.ID) != ledger.CanonID(id) {
			continue
		}
		s, ok := r.Change["status"].(string)
		if !ok {
			continue
		}
		if s != "review" {
			return time.Time{}, false
		}
		at, err := time.Parse(time.RFC3339, r.At)
		return at, err == nil
	}
	return time.Time{}, false
}

// ReviewerClosable は、返したレビュアーを片付けてよいか。status は kanban の status、returned は ReturnedAt の時刻（ok は読めたか）、
// s は端末の様子。review に返して reviewerLinger がたち、端末が無いかターンを終えて入力を待っている（idle・done）ときだけ通す。
// 動いている（working）・止まっている（blocked・error）端末は、返したあとの hc send（元の課題の担当への知らせ）の途中か、
// オーナーが見る止まりなので閉じない。
func ReviewerClosable(status string, returned time.Time, ok bool, s Seen, now time.Time) bool {
	if status != "review" || !ok || now.Sub(returned) < reviewerLinger {
		return false
	}
	return s.Gone || s.Status == "idle" || s.Status == "done"
}

// closeReturned は、返したレビュアーの課題に andon issue finish を打つ（1 巡の 5h）。失敗はログに 1 行（同じ理由は繰り返さない）で、
// 次の巡で打ち直す。初めて見る kanban でも打つ（知らせを積まないので、流す過去が無い）。
func (p *project) closeReturned(now time.Time) {
	for _, t := range p.tasks {
		id, agent := t.Str("id"), t.Str("agent")
		if !isReviewer(t) || t.Str("status") != "review" || !idRe.MatchString(id) {
			continue
		}
		at, ok := ReturnedAt(p.rows, id)
		if !ok || now.Sub(at) < reviewerLinger {
			continue
		}
		s := Seen{Gone: true}
		if agent != "" {
			if !agentRe.MatchString(agent) {
				continue
			}
			var read bool
			if s, read = p.seen(agent); !read {
				continue
			}
		}
		if !ReviewerClosable(t.Str("status"), at, ok, s, now) || !LatestReturned(p.tasks, t) {
			continue
		}
		key := p.l.Slug + "|" + id
		out, _, err := p.andon("issue", "finish", id)
		if err != nil {
			why := clean(err, 300)
			if p.c.closeLogged == nil {
				p.c.closeLogged = map[string]string{}
			}
			if p.c.closeLogged[key] != why {
				p.c.closeLogged[key] = why
				p.logf("%s（%s のレビュアー）は返したが片付けられない（次の巡で打ち直す）: %s", id, t.Str("parent"), why)
			}
			continue
		}
		delete(p.c.closeLogged, key)
		p.logf("%s（%s のレビュアー）は報告を返して端末がターンを終えたので片付けた: %s", id, t.Str("parent"), clean(strings.TrimSpace(out), 300))
	}
}

// LatestReturned は、レビュアーの課題 t が、同じ元の課題の返したレビュアー（review・done）のうち最後に終わったものか。
// 照合（internal/ledger/ledger.go の reviewers）は返したレビュアーを updated の順（同じなら id の順）に並べて最後を読み、
// finish の kanban done は updated を今に書き換える。後の回が返したあとに前の回を片付けると、前の回の古いレビューが最後に
// 見えてしまう。最後のものだけを片付ければ、片付けても順は変わらない。最後でない前の回は、元の課題の finish で片付く。
func LatestReturned(tasks []ledger.Issue, t ledger.Issue) bool {
	for _, c := range tasks {
		if c.Str("parent") != t.Str("parent") || c.Str("id") == t.Str("id") || !isReviewer(c) {
			continue
		}
		if s := c.Str("status"); s != "review" && s != "done" {
			continue
		}
		if a, b := c.Str("updated"), t.Str("updated"); a > b || (a == b && ledger.IDLess(t.Str("id"), c.Str("id"))) {
			return false
		}
	}
	return true
}
