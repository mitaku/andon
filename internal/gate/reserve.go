package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"andon/internal/ledger"
)

// 予約の守りと列（ADR-0068 決めたこと 6・7・10・11）。「予約」は GitHub の auto-merge の予約、「列」は同じ repo で取り込みとマージを
// 1 本ずつ進める PR の並び。gate は緑の印を書く前に予約を外し（KeepReservation）、dispatcher（andon issue settle）は 1 分に 1 回の
// PR の読みで、生きていてはいけない予約を外し（ReserveAlive）、列の先頭の遅れた PR に既定の branch を取り込ませる（QueueNext）。

// ParseAutoMerge は gh pr view --json autoMergeRequest の欄を読む（純粋関数）。予約があれば reserved が真で、at は予約の時刻
// （enabledAt。無ければ空）。null なら予約は無い。欄が無い・形が違えば誤り（gh は予約が無いときも null で答えるので、欄の無い答えを
// 予約が無いと読むと、予約を外さずに緑の印を書き、片付けてしまう）。
func ParseAutoMerge(raw json.RawMessage) (at string, reserved bool, err error) {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "", false, errors.New("PR の予約（autoMergeRequest）が答えに無い")
	}
	if s == "null" {
		return "", false, nil
	}
	var v struct {
		EnabledAt string `json:"enabledAt"`
	}
	if json.Unmarshal(raw, &v) != nil || !strings.HasPrefix(s, "{") {
		return "", false, errors.New("PR の予約（autoMergeRequest）が読めない")
	}
	return v.EnabledAt, true, nil
}

// ReadReservation は PR（repo slug の number）に予約があるかを GitHub に聞く。
func ReadReservation(slug, number string) (at string, reserved bool, err error) {
	b, err := gh("pr", "view", number, "--repo", slug, "--json", "autoMergeRequest")
	if err != nil {
		return "", false, err
	}
	var v struct {
		AutoMergeRequest json.RawMessage `json:"autoMergeRequest"`
	}
	if json.Unmarshal(b, &v) != nil {
		return "", false, errors.New("gh pr view の返事が読めない（autoMergeRequest）")
	}
	return ParseAutoMerge(v.AutoMergeRequest)
}

// DisableReservation は PR の予約を外す（gh pr merge --disable-auto。ADR-0068 決めたこと 10・11）。
func DisableReservation(slug, number string) error {
	_, err := gh("pr", "merge", number, "--repo", slug, "--disable-auto")
	return err
}

// DropReservation は、PR に予約があれば外す。外したら真を返す。読めない・外せなければ誤り（呼び手は緑の印を書かない・片付けない）。
func DropReservation(slug, number string) (bool, error) {
	_, reserved, err := ReadReservation(slug, number)
	if err != nil || !reserved {
		return false, err
	}
	if err := DisableReservation(slug, number); err != nil {
		return false, err
	}
	return true, nil
}

// KeepReservation は、gate が緑の印（approve・needs_human）を書く前に、PR の予約を外さずに残すか（純粋関数。ADR-0068 決めたこと 10）。
// passed は、今の head か、取り込みの元の報告の commit を gate が前に判定した記録（無ければ nil）。残すのは、その記録が通した判定
// （approve か needs_human）で、記録のあとに課題が止められても doing に戻されてもいないときだけ。前に通した head の取り込みなら、
// オーナーは通した差分と問いを見たうえで予約している。記録や kanban の行の時刻が読めなければ外す（安全側）。
func KeepReservation(passed *Record, rows []ledger.Row, id string) bool {
	if passed == nil || (passed.Decision != "approve" && passed.Decision != "needs_human") {
		return false
	}
	at, err := time.Parse(time.RFC3339, passed.At)
	if err != nil {
		return false
	}
	for _, r := range rows {
		if r.ID != id || r.Change == nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, r.At)
		if err != nil {
			return false
		}
		if t.Before(at) {
			continue
		}
		if r.Change["status"] == "doing" {
			return false
		}
		if v, _ := r.Change["hold"].(string); v != "" {
			return false
		}
	}
	return true
}

// ReserveFacts は、PR に見つけた予約が生きていてよいかを決める事実（dispatcher が 1 分に 1 回の PR の読みで集める）。
type ReserveFacts struct {
	Status   string // 課題の status
	Engineer bool   // Chief Engineer の文書の PR（gate を通らない）
	Held     bool   // Chief of Staff が止めている（読めなければ止めているものとして渡す）
	// Decision は、課題が今 review に入っている回に、gate が今の head で決めた判定（無ければ空）
	Decision string
	// Carrying は、今の head を gate が取り込みの形と見た（gate/<head>.seen がある）が、まだ判定し直していないこと
	Carrying bool
	// Moved は、今の回に gate が前の head を通したあと head が動き、dispatcher がまだ今の head で gate を回していないこと
	// （回し直せば、取り込みの形なら判定を引き継ぎ、そうでなければ差し戻す）
	Moved      bool
	ReservedAt string // 予約の時刻（GitHub の enabledAt）
	ReviewAt   string // 課題が最後に review に入った時刻（kanban の記録）
}

// ReserveAlive は、PR の予約が生きていてよいか（純粋関数。ADR-0068 決めたこと 11）。生きていてよいのは、課題が review で、止めていず、
// gate が今の head か取り込みの元の head を通している間だけ。担当が直している課題・gate が差し戻した課題・止めている課題・判定のあとに
// 取り込みでない形で head が動いた課題（gate が回し直して差し戻す）は外す。Chief Engineer の文書の PR は gate を通らないので、review で、
// review に入った時刻より後に入った予約だけを生かす。外すときは why に理由の 1 行を返す。
func ReserveAlive(f ReserveFacts) (bool, string) {
	switch {
	case f.Status != "review":
		return false, fmt.Sprintf("課題が review でない（%s）", f.Status)
	case f.Held:
		return false, "Chief of Staff が止めている"
	case f.Engineer:
		r, err1 := time.Parse(time.RFC3339, f.ReservedAt)
		v, err2 := time.Parse(time.RFC3339, f.ReviewAt)
		if err1 != nil || err2 != nil || r.Before(v) {
			return false, "Chief Engineer の文書の PR が review に入る前の予約"
		}
		return true, ""
	case f.Decision == "approve" || f.Decision == "needs_human":
		return true, ""
	case f.Decision != "":
		return false, fmt.Sprintf("gate が今の head で %s を決めた", f.Decision)
	case f.Carrying:
		return true, ""
	case f.Moved:
		return true, ""
	}
	return false, "gate がまだ今の head を通していない"
}

// 列で待っているもの（予約の控えと dispatcher の通知が読む。ADR-0068 決めたこと 7・13）。
const (
	WaitOrder    = "order"    // 列で、順が前の PR を待っている
	WaitChecks   = "checks"   // 取り込んだ（か追いついている）head の検査と gate の判定を待っている
	WaitMain     = "main"     // 既定の branch の先頭の commit で必須の checks が落ちていて、取り込みを打たない
	WaitConflict = "conflict" // 衝突していて取り込めない（今と同じく Chief of Staff が担当に rebase を頼む）
)

// QueueEntry は列の 1 本（同じ repo の、予約が生きている PR か dispatcher が自分でマージする PR）。
type QueueEntry struct {
	ID       string
	Order    string // 列の順の時刻（予約の時刻か、dispatcher がマージする approve の時刻）
	Head     string // 今の head
	Behind   bool   // 既定の branch の先頭の commit が PR の head の祖先でない
	Conflict bool   // 衝突していて取り込めない
	Ready    bool   // 取り込みを打ってよい（gate が今の head を通している。Chief Engineer の文書の PR は予約が生きている）
	Updated  string // dispatcher が取り込みを打った時刻（無ければ空）
	From     string // 取り込みを打った時の head
}

// QueueNext は、列のうち今取り込みを打つ 1 本（無ければ空）と、1 本ごとの待っているもの（純粋関数。ADR-0068 決めたこと 7）を返す。
// 順は Order の時刻、同じなら ID。列の中に取り込みの検査を待つ PR（遅れていない・gate がまだ今の head を通していない・取り込みを
// 打ったあと head がまだ動いていない）があれば、だれにも打たない。ただし、それが取り込み（無ければ列に入った時刻）から待つ上限 limit 分を
// 過ぎていれば待たずに次へ進む。衝突している PR は飛ばす。mainFailing（既定の branch の先頭の必須の checks が落ちている）の間は打たない。
// 打つのは、順が一番前の、遅れていて衝突していず Ready の 1 本。
// works が偽（仕組みが働かない repo）なら、dispatcher は取り込みを打たないので、だれにも打たず、列の待ち（order・checks・main）を出さない。
// ruleset が base の最新を求めない repo では、GitHub が遅れた PR も順を待たずにマージする。衝突（conflict）は取り込みと関わらずマージを
// 止めるので出す。
func QueueNext(es []QueueEntry, works, mainFailing bool, now time.Time, limit int) (string, map[string]string) {
	if !works {
		waiting := map[string]string{}
		for _, e := range es {
			waiting[e.ID] = ""
			if e.Conflict {
				waiting[e.ID] = WaitConflict
			}
		}
		return "", waiting
	}
	es = append([]QueueEntry{}, es...)
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].Order != es[j].Order {
			return es[i].Order < es[j].Order
		}
		return es[i].ID < es[j].ID
	})
	waiting := map[string]string{}
	busy := false
	var cands, again []QueueEntry
	for _, e := range es {
		switch {
		case e.Conflict:
			waiting[e.ID] = WaitConflict
		case !e.Behind || !e.Ready || (e.Updated != "" && e.From == e.Head):
			since := e.Updated
			if since == "" {
				since = e.Order
			}
			at, err := time.Parse(time.RFC3339, since)
			if err != nil || now.Sub(at) >= time.Duration(limit)*time.Minute {
				// 待つ上限を過ぎた。列を止めない。取り込みを打ったのに head が動かないまま過ぎた PR（GitHub の側の取り込みが失敗した）は、
				// 列の後ろに回して打ち直す。外すと、予約が生きたまま二度と取り込まれず、黙って止まり続ける
				if e.Behind && e.Ready && e.Updated != "" && e.From == e.Head {
					again = append(again, e)
					continue
				}
				waiting[e.ID] = ""
				continue
			}
			waiting[e.ID], busy = WaitChecks, true
		default:
			cands = append(cands, e)
		}
	}
	next := ""
	for _, e := range append(cands, again...) {
		switch {
		case busy:
			waiting[e.ID] = WaitOrder
		case mainFailing:
			waiting[e.ID] = WaitMain
		case next == "":
			next, waiting[e.ID] = e.ID, WaitChecks
		default:
			waiting[e.ID] = WaitOrder
		}
	}
	return next, waiting
}

// ReadBehind は、既定の branch base の先頭が PR の head の祖先でない（遅れている）かを GitHub の compare で読む。
// 分かれ目より後に base にだけある commit の数が 1 以上なら遅れている（ADR-0068 決めたこと 7）。
func ReadBehind(slug, head, base string) (bool, error) {
	b, err := gh("api", "repos/"+slug+"/compare/"+head+"..."+url.PathEscape(base), "--jq", "{ahead_by}")
	if err != nil {
		return false, err
	}
	var v struct {
		AheadBy *int `json:"ahead_by"`
	}
	if json.Unmarshal(b, &v) != nil || v.AheadBy == nil || *v.AheadBy < 0 {
		return false, errors.New("既定ブランチとの比べ（compare）が読めない")
	}
	return *v.AheadBy > 0, nil
}

// ReadReservations は repo slug の開いている PR の予約を 1 回で読み、PR の番号から予約の時刻（enabledAt）への表を返す。予約の無い
// PR は表に入らない。答えの行に予約の欄が無ければ誤り（ParseAutoMerge）。取り込みを打つ直前に、まだ読んでいない、先に予約した
// PR が無いかを照らす（ADR-0068 決めたこと 7 の「順が一番前の 1 本」）。
func ReadReservations(slug string) (map[string]string, error) {
	b, err := gh("pr", "list", "--repo", slug, "--state", "open", "--limit", "200", "--json", "number,autoMergeRequest")
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Number    *int            `json:"number"`
		AutoMerge json.RawMessage `json:"autoMergeRequest"`
	}
	if json.Unmarshal(b, &rows) != nil {
		return nil, errors.New("gh pr list の返事が読めない（number,autoMergeRequest）")
	}
	out := map[string]string{}
	for _, r := range rows {
		if r.Number == nil {
			return nil, errors.New("gh pr list の返事の行に PR の番号が無い")
		}
		at, reserved, err := ParseAutoMerge(r.AutoMerge)
		if err != nil {
			return nil, err
		}
		if reserved {
			out[strconv.Itoa(*r.Number)] = at
		}
	}
	return out, nil
}

// UpdateBranch は、PR の branch に既定の branch の先を merge で取り込ませる（ADR-0068 決めたこと 6）。expected_head_sha に今の head を
// 渡すので、head が動いていれば GitHub が断る（呼び手は何もせず、次の読みで読み直す）。dispatcher は担当の branch に git で書かない。
func UpdateBranch(slug, number, head string) error {
	_, err := gh("api", "-X", "PUT", "repos/"+slug+"/pulls/"+number+"/update-branch", "-f", "expected_head_sha="+head)
	return err
}

// MainFailing は、既定の branch base の先頭の commit で、必須の checks（required。印 andon/gate を除く）のうち落ちているものの名前を返す。
// 読むのは check runs と commit status の 2 つ。同じ check の実行が複数あれば最新の 1 つで決める（Latest）。
func MainFailing(slug, base string, required []string) ([]string, error) {
	ref := url.PathEscape(base)
	runs, err := gh("api", "repos/"+slug+"/commits/"+ref+"/check-runs?per_page=100", "--jq", "{check_runs: [.check_runs[] | {id, name, status, conclusion}]}")
	if err != nil {
		return nil, err
	}
	stats, err := gh("api", "repos/"+slug+"/commits/"+ref+"/status", "--jq", "{statuses: [.statuses[] | {context, state, created_at}]}")
	if err != nil {
		return nil, err
	}
	return ParseMainChecks(runs, stats, required)
}

// ParseMainChecks は MainFailing の 2 つの応答を読む（純粋関数）。形が違えば誤り。
func ParseMainChecks(runs, stats []byte, required []string) ([]string, error) {
	var r struct {
		CheckRuns *[]struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	var s struct {
		Statuses *[]struct {
			Context   string `json:"context"`
			State     string `json:"state"`
			CreatedAt string `json:"created_at"`
		} `json:"statuses"`
	}
	if json.Unmarshal(runs, &r) != nil || r.CheckRuns == nil || json.Unmarshal(stats, &s) != nil || s.Statuses == nil {
		return nil, errors.New("既定の branch の先頭の checks が読めない")
	}
	var items []CheckItem
	for _, c := range *r.CheckRuns {
		items = append(items, CheckItem{Typename: "CheckRun", Name: c.Name, Status: c.Status, Conclusion: c.Conclusion, DatabaseID: c.ID})
	}
	for _, c := range *s.Statuses {
		items = append(items, CheckItem{Typename: "StatusContext", Context: c.Context, State: c.State, CreatedAt: c.CreatedAt})
	}
	failing := []string{}
	for _, it := range Latest(items) {
		name := it.Name
		if it.Typename == "StatusContext" {
			name = it.Context
		}
		if name == GateContext || it.state() != "failure" {
			continue
		}
		for _, want := range required {
			if want == name {
				failing = append(failing, name)
				break
			}
		}
	}
	sort.Strings(failing)
	return failing, nil
}
