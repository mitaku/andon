package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"andon/internal/contract"
)

// carryDepth は、取り込みの形の head を報告の commit までたどる merge commit の数の上限。
// 取り込みは予約のたびに 1 回で、上限を超える鎖は形に合わないものとして読む（今までどおり差し戻す）。
const carryDepth = 32

// FetchCarry は、取り込みの形を見る前に、PR の head と既定の branch を dir（担当の worktree）の git へ取ってくる（ADR-0068 決めたこと 8）。
// GitHub の側で作られた merge commit は、だれかが取ってくるまで手元に無い。取ってくるだけで、worktree のファイルと branch は動かさない
// （既定の branch は remote-tracking の refs/remotes/origin/<branch> に置く。レビューの照合の差分の起点もこれを読む）。
func FetchCarry(dir, head, defaultBranch string) error {
	if !contract.IsSHA(head) || defaultBranch == "" || strings.HasPrefix(defaultBranch, "-") || strings.ContainsAny(defaultBranch, " :") {
		return fmt.Errorf("取り込みの形を見るのに要る head（%q）か既定の branch（%q）が読めない", head, defaultBranch)
	}
	ref := "+refs/heads/" + defaultBranch + ":refs/remotes/origin/" + defaultBranch
	if out, err := exec.Command("git", "-C", dir, "fetch", "-q", "--no-tags", "origin", head, ref).CombinedOutput(); err != nil {
		return fmt.Errorf("取り込みの形を見る前の fetch に失敗（%s）: %s", dir, strings.TrimSpace(string(out)))
	}
	return nil
}

// CarryChain は、head が報告の commit report から取り込みの形でつながるか（ADR-0068 決めたこと 8）を、dir の git で読む。
// 取り込みの形の head は、次の 4 つを全部満たす merge commit である:
//   - 親が 2 つ
//   - 親の一方が、報告の commit か、そこから同じ形でつながる head
//   - もう一方が、既定の branch（refs/remotes/origin/<defaultBranch>）の commit
//   - 中身（tree）が、2 つの親を git が自動で合わせた結果（git merge-tree --write-tree）と同じ
//
// 4 つ目で、衝突を手で解いた merge と、合わせる時に中身を書き足した merge を外す。だれが取り込んでも（dispatcher・オーナーの
// 「Update branch」・担当の git merge）、形が合えば同じに扱う。合えば、head から報告の commit の手前までの鎖（head が先頭）を返す。
// 合わなければ nil。head が report と同じなら取り込んでいないので nil。git が読めない commit も合わないと読む。
func CarryChain(dir, head, report, defaultBranch string) []string {
	if !contract.IsSHA(head) || !contract.IsSHA(report) || head == report {
		return nil
	}
	git := func(args ...string) (string, bool) {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		return strings.TrimSpace(string(out)), err == nil
	}
	main := "refs/remotes/origin/" + defaultBranch
	onMain := func(c string) bool {
		_, ok := git("merge-base", "--is-ancestor", c, main)
		return ok
	}
	var chain []string
	for cur := head; len(chain) < carryDepth; {
		line, ok := git("rev-list", "--parents", "-n", "1", cur)
		f := strings.Fields(line)
		if !ok || len(f) != 3 || f[0] != cur {
			return nil
		}
		// 既定の branch の側の親と、PR の側の親を分ける（GitHub の取り込みは 1 番目が PR の側。逆の並びの merge も同じに読む）
		pr, base := f[1], f[2]
		switch {
		case onMain(base) && !onMain(pr):
		case onMain(pr) && !onMain(base):
			pr, base = base, pr
		default:
			return nil
		}
		tree, ok := git("rev-parse", cur+"^{tree}")
		if !ok {
			return nil
		}
		// merge-tree は衝突すると終了コード 1 で、1 行目に衝突を残した tree を出す。衝突した合わせは形に合わない
		merged, ok := git("merge-tree", "--write-tree", "--no-messages", pr, base)
		if !ok || strings.SplitN(merged, "\n", 2)[0] != tree {
			return nil
		}
		chain = append(chain, cur)
		if pr == report {
			return chain
		}
		cur = pr
	}
	return nil
}

// carriedDecision は、取り込みの鎖 chain の head（chain[0]）より前の head と報告の commit report を gate がこれまでに判定した記録のうち、
// 一番新しいものの判定と、その判定の元の head を返す（無ければ両方空）。lib は課題の資料置き場。元の head は、その記録が前の判定を
// 引き継いだもの（carried_from）ならその元、そうでなければ記録の head。gate の問いはこの head を指して開いている（判定が変わって
// 鎖の途中の head で問いを出したときは、その head）。
func carriedDecision(lib string, chain []string, report string) (decision, origin string) {
	at := ""
	for _, h := range append(append([]string{}, chain[1:]...), report) {
		b, err := os.ReadFile(filepath.Join(lib, "gate", h+".json"))
		var r Record
		if err != nil || json.Unmarshal(b, &r) != nil || r.Head != h || r.Decision == "" {
			continue
		}
		if r.At > at {
			decision, origin, at = r.Decision, h, r.At
			if contract.IsSHA(r.CarriedFrom) {
				origin = r.CarriedFrom
			}
		}
	}
	return decision, origin
}

// Carries は、取り込みの形の head で決めた判定 decision が、前の判定 before を引き継ぐか（純粋関数。ADR-0068 決めたこと 8）。
// 引き継ぐのは、前に approve か needs_human を決めていて、同じ判定を決め直したときだけ。違えば（委譲が変わってオーナー待ちになった・
// checks が落ちて差し戻した）、head が動いたときと同じに前の問いを閉じて新しい判定のとおりに進める。
func Carries(decision, before string) bool {
	return (decision == "approve" || decision == "needs_human") && decision == before
}

// seenSuffix は、取り込みの形の head を gate が初めて見た時刻の控えのファイルの名前の後ろ（gate/<head>.seen。中身は空で、時刻は mtime）。
// .json でないので、gate の記録を読む口（計測・振り返り・digest・outcome）は読まない。
const seenSuffix = ".seen"

// FirstSeen は、取り込みの形の head を gate が初めて見た時刻を返す（ADR-0068 決めたこと 8 の checks を待つ時計）。控えが無ければ、
// write が真なら now で控えを置いて now を返し、偽（--dry-run）なら now を返す。控えを置けなければ now を返す（待つ側に倒す）。
func FirstSeen(lib, head string, now time.Time, write bool) time.Time {
	path := filepath.Join(lib, "gate", head+seenSuffix)
	if st, err := os.Stat(path); err == nil {
		return st.ModTime()
	} else if !errors.Is(err, os.ErrNotExist) || !write {
		return now
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return now
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if st, err := os.Stat(path); err == nil {
			return st.ModTime()
		}
		return now
	}
	f.Close()                  //nolint:errcheck // 中身の無い控え。閉じられなくても mtime は残る
	os.Chtimes(path, now, now) //nolint:errcheck // 時刻を now に揃えるのは試すだけ（失敗しても作った時刻が残る）
	return now
}

// overdueSince は、since から limit 分を過ぎたか（純粋関数。ChecksOverdue の取り込みの形の head 版）。
func overdueSince(since, now time.Time, limit int) bool {
	return now.Sub(since) >= time.Duration(limit)*time.Minute
}
