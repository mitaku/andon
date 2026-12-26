package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/ledger"
	"andon/internal/spawn"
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
	return fetchOrigin(dir, head, "+refs/heads/"+defaultBranch+":refs/remotes/origin/"+defaultBranch)
}

// FetchBase は、既定の branch だけを dir の git へ取ってくる。FetchCarry が落ちたとき、origin に届くか（網の切れ目・ref の鍵の
// 取り合いでないか）を見分けるのに使う。届くのに head だけが取れないなら、head は origin に無い（取り込みの形ではない）。
func FetchBase(dir, defaultBranch string) error {
	if defaultBranch == "" || strings.HasPrefix(defaultBranch, "-") || strings.ContainsAny(defaultBranch, " :") {
		return fmt.Errorf("既定の branch（%q）が読めない", defaultBranch)
	}
	return fetchOrigin(dir, "+refs/heads/"+defaultBranch+":refs/remotes/origin/"+defaultBranch)
}

// fetchOrigin は、dir を確かめて開いた置き場（spawn.OpenGitDir）で origin から refs を取る。git -C だけで打つと、dir が repo でないとき
// （worktree の印が消えたフォルダなど）、外側の repo（セルの repo）に取り、外側の repo の remote-tracking を書き換える。
func fetchOrigin(dir string, refs ...string) error {
	gd, err := spawn.OpenGitDir(dir)
	if err != nil {
		return fmt.Errorf("取り込みの形を見る前の fetch に失敗: %v", err)
	}
	defer gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
	if out, err := spawn.OriginCommand(gd.Command, append([]string{"fetch", "-q", "--no-tags", "origin"}, refs...)...).CombinedOutput(); err != nil {
		return fmt.Errorf("取り込みの形を見る前の fetch に失敗（%s）: %v %s", dir, err, strings.TrimSpace(string(out)))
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
	gd, err := spawn.OpenGitDir(dir)
	if err != nil {
		return nil // git が読めない置き場は合わないと読む
	}
	defer gd.Close() //nolint:errcheck // 確かめに開いたフォルダ
	git := func(args ...string) (string, bool) {
		out, err := gd.Command(args...).Output()
		return strings.TrimSpace(string(out)), err == nil
	}
	main := "refs/remotes/origin/" + defaultBranch
	unsure := false
	onMain := func(c string) bool {
		yes, err := spawn.IsAncestor(gd.Command, c, main)
		if errors.Is(err, spawn.ErrUnsure) {
			// 浅い clone でも、main から c との分かれ目までに切れ目（grafted）が無ければ、「main に無い」と言い切れる
			if out, ok := git("--no-replace-objects", "log", "--format=%D", main, "^"+c); ok && !strings.Contains(out, "grafted") {
				err = nil
			}
		}
		unsure = unsure || err != nil
		return yes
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
		baseOn, prOn := onMain(base), onMain(pr)
		if unsure || baseOn == prOn {
			return nil
		}
		if prOn {
			pr, base = base, pr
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
// 一番新しいもの（無ければ nil）と、その判定の元の head を返す。lib は課題の資料置き場。元の head は、その記録が前の判定を
// 引き継いだもの（carried_from）ならその元、そうでなければ記録の head。gate の問いはこの head を指して開いている（判定が変わって
// 鎖の途中の head で問いを出したときは、その head）。
func carriedDecision(lib string, chain []string, report string) (before *Record, origin string) {
	for _, h := range append(append([]string{}, chain[1:]...), report) {
		b, err := os.ReadFile(filepath.Join(lib, "gate", h+".json"))
		var r Record
		if err != nil || json.Unmarshal(b, &r) != nil || r.Head != h || r.Decision == "" {
			continue
		}
		if before == nil || r.At > before.At {
			before, origin = &r, h
			if contract.IsSHA(r.CarriedFrom) {
				origin = r.CarriedFrom
			}
		}
	}
	return before, origin
}

// Carries は、取り込みの形の head で決めた判定 decision（理由 reasons）が、前の判定 before を引き継ぐか（ADR-0068 決めたこと 8）。
// 引き継ぐのは、前に approve か needs_human を決めていて、同じ判定を同じ理由で決め直したときだけ。判定が違えば（委譲が変わって
// オーナー待ちになった・checks が落ちて差し戻した）、needs_human でも理由が違えば（checks が来ないまま待ちを過ぎた・通すか決められない
// checks がある）、head が動いたときと同じに前の問いを閉じて新しい判定のとおりに進める（新しい理由をオーナーに聞く）。
func Carries(decision string, reasons []string, before *Record) bool {
	return before != nil && (decision == "approve" || decision == "needs_human") && decision == before.Decision &&
		slices.Equal(reasons, before.Reasons)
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

// SeenAt は、gate が取り込みの形の head を初めて見た時刻の控え（gate/<head>.seen）を読む（無ければ false）。
// dispatcher が checks を待つ巡で gate を回すかを決めるのに、gate と同じ時計を読む（ADR-0068 決めたこと 8）。
func SeenAt(lib, head string) (time.Time, bool) {
	if !contract.IsSHA(head) {
		return time.Time{}, false
	}
	st, err := os.Stat(filepath.Join(lib, "gate", head+seenSuffix))
	if err != nil {
		return time.Time{}, false
	}
	return st.ModTime(), true
}

// ChecksOverdueAt は、head の checks が 1 つも無いまま待ちの上限 limit 分を過ぎたか。review に入った時刻から数え（ChecksOverdue）、
// gate がその head を取り込みの形として初めて見た時刻の控え（SeenAt）があれば、そこからも過ぎたときだけ真（gate と dispatcher が同じ時計を読む）。
func ChecksOverdueAt(rows []ledger.Row, id, lib, head string, now time.Time, limit int) bool {
	o := ChecksOverdue(rows, id, now, limit)
	if seen, ok := SeenAt(lib, head); ok {
		o = o && overdueSince(seen, now, limit)
	}
	return o
}

// overdueSince は、since から limit 分を過ぎたか（純粋関数。ChecksOverdue の取り込みの形の head 版）。
func overdueSince(since, now time.Time, limit int) bool {
	return now.Sub(since) >= time.Duration(limit)*time.Minute
}
