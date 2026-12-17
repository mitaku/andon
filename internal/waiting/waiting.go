// Package waiting は andon waiting list: オーナー待ち（マージの依頼・判断・手作業）と並行の枠を数える（ADR-0042 決めたこと 8・9）。
// 読むだけで、何も書かない。kanban のファイル（config.yaml・issues/<id>/issue.yaml・questions.yaml・log.jsonl）と、
// 課題の library/（report.json・gate/<head>.json・questions/<n>.json・予約の控え reserved.json・結果の記録 outcome.json）と、
// 依頼書（brief.md）と、project.json の chief_of_staff.parallel を直に読む。
// GitHub は読まず、git も呼ばない。kanban の CLI は、数えるのには使わない（置き場が分からないときに入口が kanban root で根を聞くだけ）。
// 数える式はこの package だけが持つ（決めたこと 14）。
package waiting

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"andon/internal/contract"
	"andon/internal/delegate"
	"andon/internal/gate"
	"andon/internal/ledger"
)

// Version は出力の version（docs/contract.md §25・schema/waiting.schema.json）。
const Version = 1

// DefaultParallel は project.json に chief_of_staff.parallel が無いときの並行の上限（contract.md §11）。
const DefaultParallel = 2

type Result struct {
	Version int    `json:"version"`
	At      string `json:"at"`
	Project string `json:"project"`
	Slots   Slots  `json:"slots"`
	// Stackable は積める課題（前の課題の PR の branch の上で起動できる queued の課題）の並び。無ければ空の並び
	// （ADR-0067 決めたこと 6。記録の上での見込みで、本当に確かめるのは andon issue start）
	Stackable []Stack `json:"stackable"`
	Items     []Item  `json:"items"`
	// DesignWait は Chief Engineer の文書の PR が main に入るのを待つ課題（andon issue start が起動を断る課題。designWaits）の id。
	// 片付いていない課題だけ。出力（JSON）には出さない（dispatcher が空きの知らせから外すのに使う）
	DesignWait []string `json:"-"`
}

// Stack は積める課題 1 件: ID の課題を、On の課題の PR の branch の上で起動できる。
type Stack struct {
	ID string `json:"id"`
	On string `json:"on"`
}

// Slots は並行の枠（決めたこと 9・10。free の式は ADR-0065 決めたこと 4）。Behind は前の PR 待ちの課題の数で、
// working にも waiting にも数えない（ADR-0067 決めたこと 10）。Reserved はオーナーがマージを予約した課題の数で、
// 同じく working にも waiting にも数えない（ADR-0068 決めたこと 13）。
type Slots struct {
	Limit    int `json:"limit"`
	Working  int `json:"working"`
	Waiting  int `json:"waiting"`
	Behind   int `json:"behind"`
	Reserved int `json:"reserved"`
	Free     int `json:"free"`
}

type Item struct {
	Kind       string             `json:"kind"` // merge・decision・task
	ID         string             `json:"id"`
	Title      string             `json:"title"`
	Since      string             `json:"since"`
	Question   string             `json:"question,omitempty"` // <id>#<n>
	PR         string             `json:"pr,omitempty"`
	Reason     string             `json:"reason,omitempty"`
	Ask        *contract.Question `json:"ask,omitempty"`        // 判断の行の問いの JSON の写し
	Answerable *bool              `json:"answerable,omitempty"` // 判断の行だけ
	Steps      string             `json:"steps,omitempty"`      // 手作業の行だけ: 依頼書（brief.md）の本文
	Links      []string           `json:"links,omitempty"`      // 手作業の行だけ: 依頼書に出てくる http(s) の URL
	Holds      []string           `json:"holds"`
	// Call は行燈を灯すか（呼んでいる）。どの行にも出す（ADR-0062 決めたこと 4・6）。予約済みのマージの依頼は偽（ADR-0068 決めたこと 13）
	Call bool `json:"call"`
	// Later は信じる印 later の理由の 1 行。置いておける課題の行（マージの依頼を除く）にだけ出す
	Later string `json:"later,omitempty"`
	// LaterUntil は予約キー later_until の値（Later を出す行で、あれば）
	LaterUntil string `json:"later_until,omitempty"`
	// Reserved は予約済みの印（マージの依頼の行だけ。ADR-0068 決めたこと 13）。オーナーがマージを予約していて、
	// dispatcher が予約の控えを置いている
	Reserved *Reservation `json:"reserved,omitempty"`
}

// Reservation は予約済みの行の印: 予約の時刻と、列で待っているもの（gate.WaitOrder・WaitChecks・WaitMain・WaitConflict。
// 待つ上限を過ぎたなど、控えに無ければ空）。
type Reservation struct {
	At      string `json:"at"`
	Waiting string `json:"waiting,omitempty"`
}

// lightKinds は判断に数える問いの種類（灯りの決断の種類。scope は Chief of Staff が答えるので入れない）。
var lightKinds = []string{"business", "users", "promise", "irreversible", "line"}

const timeLayout = "2006-01-02T15:04:05Z"

type issue struct {
	raw       ledger.Issue
	dir       string // issues/<id>/ の置き場（依頼書を読む）
	id        string
	title     string
	status    string
	profile   string
	who       string
	after     []string
	notBefore string
	created   string
	updated   string
	onlyOwner string // 手作業の印（予約キー only_owner の 1 行目。ADR-0057 決めたこと 3）
	later     string // 置いておく印（予約キー later の 1 行目。ADR-0062 決めたこと 3）
	until     string // 予約キー later_until（YYYY-MM-DD。前後の空白は落とさず、形の違う値として読む）
	untilBad  bool   // later_until が文字列でない（kanban を通さずに書いた引用符の無い日付など。日が来たものとして読む）
	questions []question
}

type question struct {
	N      int    `yaml:"n"`
	Kind   string `yaml:"kind"`
	Status string `yaml:"status"`
	Asked  string `yaml:"asked"`
}

func (t *issue) reviewer() bool {
	_, _, round := ledger.SplitRound(t.id)
	return round || strings.HasSuffix(t.profile, "-review")
}

// worker は並行の枠に数える担当の課題か（レビュアーの子課題・Chief Engineer の課題・オーナーの課題でない）。
func (t *issue) worker() bool {
	return !t.reviewer() && t.profile != "chief-engineer" && t.who != "person"
}

// Read は kanban の根 root（projects/<slug>/。kanban/ の親）を読み、now の時点のオーナー待ちと枠を返す。
// warn は読めなかったが数えるのを止めないもの（project.json が読めないなど）。
func Read(root string, now time.Time) (res Result, warn []string, err error) {
	k, warn, err := load(root)
	if err != nil {
		return Result{}, warn, err
	}
	limit, w := parallel(root)
	if w != "" {
		warn = append(warn, w)
	}
	res, w2 := count(k, limit, now)
	return res, append(warn, w2...), nil
}

// kanban は読んだ kanban（Read と StackOf が同じ読み方で読む）。
type kanban struct {
	l      *ledger.Ledger
	cfg    ledger.Config
	issues []*issue
	rows   []ledger.Row
	// broken は読めない issue.yaml が 1 つでもあったか。andon issue start はそのとき Chief Engineer の文書から切った課題かを
	// 決められずに起動を断るので、積める課題を出さない（designWaits）
	broken bool
}

func load(root string) (kanban, []string, error) {
	dir := filepath.Join(root, "kanban")
	cfg, err := ledger.ReadConfig(dir)
	if err != nil {
		return kanban{}, nil, fmt.Errorf("kanban が読めない（%s）: %v", filepath.Join(dir, "config.yaml"), err)
	}
	issues, broken, warn := readIssues(dir)
	l := ledger.At(root)
	rows, err := l.ReadLog()
	// 履歴が無い・読めないと、課題が review に入った時刻と merge の書き手が分からず、approve で止まった PR を動いている仕事に
	// 数えてしまう。課題が1つも無い kanban の、まだ無い log.jsonl だけは空の履歴として読む
	if err != nil && (!errors.Is(err, fs.ErrNotExist) || len(issues) > 0) {
		return kanban{}, warn, fmt.Errorf("kanban の履歴が読めない（%s）。枠を数えられない: %v", filepath.Join(dir, "log.jsonl"), err)
	}
	return kanban{l: l, cfg: cfg, issues: issues, rows: rows, broken: broken}, warn, nil
}

// parallel は project.json の chief_of_staff.parallel。無ければ DefaultParallel。読めない・形が違うときも DefaultParallel と理由
// （安全側。上限を広げない）。git を呼ばないため、作者の照合（delegate.ReadProject）は通さずファイルを読む。
func parallel(root string) (int, string) {
	path := filepath.Join(root, "project.json")
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultParallel, ""
	}
	if err != nil {
		return DefaultParallel, fmt.Sprintf("%s が読めない（上限は %d で数える）: %v", path, DefaultParallel, err)
	}
	p, err := delegate.ParseProject(b, filepath.Base(root))
	if err != nil {
		return DefaultParallel, fmt.Sprintf("%s の形が違う（上限は %d で数える）: %v", path, DefaultParallel, err)
	}
	if p.ChiefOfStaff == nil || p.ChiefOfStaff.Parallel == nil {
		return DefaultParallel, ""
	}
	return *p.ChiefOfStaff.Parallel, ""
}

// readIssues は issues/*/issue.yaml と questions.yaml を読む。読めない課題は飛ばして理由を返し、broken を真にする。
func readIssues(dir string) (out []*issue, broken bool, warn []string) {
	ents, err := os.ReadDir(filepath.Join(dir, "issues"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, true, []string{fmt.Sprintf("%s が読めない: %v", filepath.Join(dir, "issues"), err)}
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		id := ledger.CanonID(e.Name())
		b, err := ledger.ReadIssueFile(dir, e.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var raw ledger.Issue
		if err != nil || ledger.DecodeYAML(b, &raw) != nil || raw == nil {
			warn = append(warn, fmt.Sprintf("%s の issue.yaml が読めない（数えない）", id))
			broken = true
			continue
		}
		raw["id"] = id
		t := &issue{raw: raw, dir: filepath.Join(dir, "issues", e.Name()), id: id, title: raw.Str("title"), status: raw.Str("status"), profile: raw.Str("profile"),
			who: raw.Str("who"), notBefore: raw.Str("not_before"), created: raw.Str("created"), updated: raw.Str("updated"),
			onlyOwner: firstLine(raw.Str("only_owner")), later: firstLine(raw.Str("later")), until: raw.Str("later_until")}
		if list, ok := raw["after"].([]any); ok {
			for _, a := range list {
				if s, ok := a.(string); ok && s != "" {
					t.after = append(t.after, ledger.CanonID(s))
				}
			}
		}
		if qb, err := os.ReadFile(filepath.Join(dir, "issues", e.Name(), "questions.yaml")); err == nil {
			if ledger.DecodeYAML(qb, &t.questions) != nil {
				warn = append(warn, fmt.Sprintf("%s の questions.yaml が読めない（問いを数えない）", id))
				t.questions = nil
			}
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return ledger.IDLess(out[i].id, out[j].id) })
	for _, t := range out {
		if v, ok := t.raw["later_until"]; ok && v != nil {
			_, isStr := v.(string)
			t.untilBad = !isStr
		}
	}
	return out, broken, warn
}

// count は枠と行と積める課題を数える。warn は数えるのを止めずに隠したものの理由（designWaits）。
func count(k kanban, limit int, now time.Time) (Result, []string) {
	l, cfg, issues, rows := k.l, k.cfg, k.issues, k.rows
	done := "done"
	if len(cfg.Columns) > 0 {
		done = cfg.Columns[len(cfg.Columns)-1]
	}
	byID := map[string]*issue{}
	for _, t := range issues {
		byID[t.id] = t
	}
	// 課題が最後に review に入った行の時刻（gate の記録はこのあとのものだけを見る。internal/issue の gatedSince と同じ引き方）
	reviewAt := map[string]string{}
	for _, r := range rows {
		if r.Change != nil && r.Change["status"] == "review" {
			reviewAt[r.ID] = r.At
		}
	}
	loc := time.UTC
	if cfg.Timezone != "" {
		if z, err := time.LoadLocation(cfg.Timezone); err == nil {
			loc = z
		}
	}
	// Chief of Staff が止めた課題（予約キー hold。ADR-0056 決めたこと 11）: マージの依頼に出さず、理由の課題の行の holds に数え、
	// 枠ではオーナー待ちに数える。理由の課題がもう行を持たない（オーナーが答えた）あとは、外すまでどの行にも出ない（ADR-0057 事実 19）
	raws := make([]ledger.Issue, len(issues))
	for i, t := range issues {
		raws[i] = t.raw
	}
	heldOn := map[string][]string{}
	items := []Item{}
	waiting := map[string]bool{}
	// 予約済みの課題（ADR-0068 決めたこと 13）: review にいて止められていず、dispatcher が予約の控えを置いている。マージの依頼の行は
	// 残して予約済みの印を付け、枠ではオーナー待ちにも動いている課題にも数えない
	reserved := map[string]bool{}
	for _, t := range issues {
		if t.status == done {
			continue
		}
		lib := l.Library(t.id)
		if reason, held := ledger.HoldOf(rows, raws, cfg.ChiefOfStaff, t.raw); held {
			heldOn[ledger.CanonID(reason)] = append(heldOn[ledger.CanonID(reason)], t.id)
			waiting[t.id] = true
		} else {
			// 予約済みに数えるのは行を出した課題だけ（マージ済みの gate の記録に残った控えは数えない）
			r := readReserved(t, lib)
			if it, ok := mergeItem(l, t, rows, reviewAt[t.id], lib, r); ok {
				items = append(items, it)
				reserved[t.id] = r != nil
				waiting[t.id] = waiting[t.id] || r == nil
			}
		}
		// 前の課題を待つオーナーの課題の判断は、まだオーナーの番でない（ADR-0057 決めたこと 5）。手作業の行は今のまま
		if t.who != "person" || !waitsOnPrev(t, byID, done) {
			for _, it := range decisionItems(t, lib) {
				items = append(items, it)
				waiting[t.id] = true
			}
			if it, ok := unaskedItem(t, lib); ok {
				items = append(items, it)
			}
		}
		if it, ok := taskItem(t, byID, done, now.In(loc)); ok {
			items = append(items, it)
		}
	}
	holds := holders(issues, heldOn, done)
	placeable := map[string]bool{}
	for _, t := range issues {
		placeable[t.id] = t.status != done && t.placeable(rows, cfg.ChiefOfStaff)
	}
	today := now.In(loc).Format("2006-01-02")
	for i := range items {
		it := &items[i]
		it.Holds = holds(it.ID)
		t := byID[it.ID]
		it.Call = call(*it, t, placeable, rows, cfg.ChiefOfStaff, today)
		if it.Kind != "merge" && placeable[it.ID] {
			it.Later, it.LaterUntil = t.later, t.until
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		// 呼んでいる行が先で、後ろで待つ課題の多い順、古い順。置いてある行は後で、古い順（ADR-0062 決めたこと 6）
		if a.Call != b.Call {
			return a.Call
		}
		if a.Call && len(a.Holds) != len(b.Holds) {
			return len(a.Holds) > len(b.Holds)
		}
		if a.Since != b.Since {
			return a.Since < b.Since
		}
		if a.ID != b.ID {
			return ledger.IDLess(a.ID, b.ID)
		}
		return a.Question < b.Question
	})
	s := Slots{Limit: limit}
	for _, t := range issues {
		if (t.status != "doing" && t.status != "review") || !t.worker() {
			continue
		}
		switch {
		case waiting[t.id]:
			s.Waiting++
		case reserved[t.id]:
			s.Reserved++
		case behind(t, reviewAt[t.id], l.Library(t.id), rows, cfg.ChiefOfStaff):
			s.Behind++
		default:
			s.Working++
		}
	}
	// 空きは上限から動いている課題の数を引いた数だけで決め、オーナー待ちの数では減らさない（ADR-0065 決めたこと 4）
	s.Free = max(s.Limit-s.Working, 0)
	sv := newStackView(k, now)
	var warn []string
	waits := designWaits(k, &warn)
	stackable := []Stack{}
	for _, t := range issues {
		if onto, why := sv.of(t); why == "" && !waits(t) {
			stackable = append(stackable, Stack{ID: t.id, On: onto.On})
		}
	}
	// 文書の PR を待つ課題（片付いていない、Chief Engineer の課題でない課題）。読めない issue.yaml があるときの waits は全部を
	// 待つ側に倒すが、それは文書を待つのでなく決められないだけなので数えない。理由の行は積める課題の見分けで足したものだけ出す
	var design []string
	var quiet []string
	if !k.broken {
		waitsQuiet := designWaits(k, &quiet)
		for _, t := range issues {
			reviewer := ledger.IsReviewerProfile(t.profile) && t.raw.Str("parent") != "" // start も見ない（waitDesign）
			if t.status != done && t.profile != "chief-engineer" && !reviewer && waitsQuiet(t) {
				design = append(design, t.id)
			}
		}
	}
	return Result{Version: Version, At: now.UTC().Format(timeLayout), Project: l.Slug, Slots: s, Stackable: stackable, Items: items, DesignWait: design}, warn
}

// placeable は置いておける課題か（ADR-0062 決めたこと 3）: オーナーの課題か、状態が todo か queued の課題で、
// 信じる印 later（その行の時点の Chief of Staff の端末が最後に書いた、空でない値）を持つ。状態が doing か review の、
// オーナーの課題でない課題（担当と Chief Engineer が動かしている課題と、マージの依頼）は、印があっても置いておけない。
func (t *issue) placeable(rows []ledger.Row, cos string) bool {
	return Placeable(t.raw, rows, cos)
}

// Placeable は課題 raw（issue.yaml。id を入れたもの）が置いておける課題か（placeable と同じ規則）。cos は config.yaml の
// chief_of_staff。andon metrics show が、問いが開いていた時間から置いておける課題の問いを外すのに使う（ADR-0062 決めたこと 9）。
func Placeable(raw ledger.Issue, rows []ledger.Row, cos string) bool {
	if st := raw.Str("status"); raw.Str("who") != "person" && st != "todo" && st != "queued" {
		return false
	}
	return firstLine(raw.Str("later")) != "" && ledger.TrustedThen(rows, raw, "later", cos)
}

// call は行が呼んでいるか（ADR-0062 決めたこと 4 の細部の 1〜6 を上から順に）。holds の相手は、相手の印と状態だけを読み、
// 相手の行の call を読まない。today は config.yaml の timezone（無ければ UTC）の今日。マージの依頼は、予約済み（reserved を持つ）なら
// 呼ばない（ADR-0068 決めたこと 13 の 2026-12-05 の追記）。行の gate の問いが予約のあとに出たものでも呼ばない（その問いは
// dispatcher の通知 asked で Chief of Staff に届く）。予約の控えが読めず予約済みにしなかった行は今までどおり呼ぶ。
func call(it Item, t *issue, placeable map[string]bool, rows []ledger.Row, cos, today string) bool {
	switch {
	case it.Kind == "merge":
		return it.Reserved == nil
	case it.Kind == "decision" && it.Question == "": // 問いも印 only_owner も無いオーナーの課題の行
		return true
	case t == nil || !placeable[it.ID]:
		return true
	}
	// 形の違う日付と、最後に書いた（消した）のがその時点の Chief of Staff でない日付は、日が来たものとして読む
	if t.untilBad {
		return true
	}
	if t.until != "" {
		day, err := time.Parse("2006-01-02", t.until)
		if err != nil || !ledger.TrustedThen(rows, t.raw, "later_until", cos) || day.Format("2006-01-02") <= today {
			return true
		}
	} else if last, byCoS := ledger.LastChangeThen(rows, t.raw, "later_until", cos); last != nil && !byCoS {
		return true
	}
	for _, h := range it.Holds {
		if !placeable[h] {
			return true
		}
	}
	return false
}

// mergeItem はマージの依頼（決めたこと 8）。課題が review にいて、次のどれか: 今の head について gate が出した問いが開いている／
// 今の head の gate の判定が approve で、merge: auto でないか、merge: auto を最後に書いたのが Chief of Staff でない／
// Chief Engineer の課題で、報告に PR がある。gate の記録にマージ済みとある課題は数えない。
//
// 予約の控えのある課題（reserved が nil でない）は、マージ済みでなければいつも行を出す（ADR-0068 受け入れ条件 19）。
// dispatcher が自分でマージする approve と、取り込んだ head を gate がまだ判定していない間も、予約した PR の行は残す。
func mergeItem(l *ledger.Ledger, t *issue, rows []ledger.Row, since, lib string, reserved *Reservation) (Item, bool) {
	if t.status != "review" {
		return Item{}, false
	}
	rep, _ := contract.ReadReport(filepath.Join(lib, "report.json")) //nolint:errcheck // 読めない報告は head と PR を空として、マージ待ちの行に PR を出さない
	head, pr := "", ""
	if rep != nil {
		head, pr = rep.Commit, rep.PR
	}
	rec := gateRecord(lib, head)
	if rec != nil && rec.Merged {
		return Item{}, false
	}
	it := Item{Kind: "merge", ID: t.id, Title: t.title, PR: pr, Reserved: reserved}
	for _, q := range t.questions {
		if q.Status != "open" {
			continue
		}
		ask := readAsk(lib, q.N)
		if ask == nil || ask.From != "gate" {
			continue
		}
		// どの head の問いか読めない問いは今の head の問いとして数える（前の head の問いだと言えないので、マージの依頼から外さない）
		if h := gate.QuestionHead(ask.Facts); h != "" && h != head {
			continue
		}
		it.Question, it.Since = fmt.Sprintf("%s#%d", t.id, q.N), firstOf(q.Asked, t.updated, t.created)
		it.Reason = ask.Question
		if rec != nil && len(rec.Reasons) > 0 {
			it.Reason = strings.Join(rec.Reasons, "／")
		}
		return it, true
	}
	if rec != nil && since != "" && rec.At >= since && rec.Decision == "approve" {
		s := ledger.SettingsOf(t.raw)
		switch {
		case s.Merge != "auto":
			it.Reason = "gate は approve。merge が auto でない（オーナーがマージする）"
		case !l.Trusted(rows, t.raw, "merge"):
			it.Reason = "gate は approve。merge: auto を最後に書いたのが Chief of Staff でない"
		case reserved == nil:
			return Item{}, false // dispatcher が自動でマージする途中
		default:
			it.Reason = "gate は approve。dispatcher が自動でマージする（予約済み）"
		}
		it.Since = firstOf(rec.At, t.updated, t.created)
		return it, true
	}
	if t.profile == "chief-engineer" && pr != "" {
		it.Reason = "Chief Engineer の文書の PR"
		it.Since = firstOf(since, t.updated, t.created)
		return it, true
	}
	if reserved != nil {
		it.Reason = "予約済み。今の head の gate の判定を待っている"
		it.Since = firstOf(reserved.At, since, t.updated, t.created)
		return it, true
	}
	return Item{}, false
}

// decisionItems は判断（ADR-0042 決めたこと 8）: 灯りの種類の問いが開いていて、出したのが gate でない。問い1件に1行。
// 前の課題を待つオーナーの課題は、呼ぶ前に外す（ADR-0057 決めたこと 5）。
func decisionItems(t *issue, lib string) []Item {
	var out []Item
	for _, q := range t.questions {
		if q.Status != "open" {
			continue
		}
		ask := readAsk(lib, q.N)
		if ask != nil && ask.From == "gate" {
			continue
		}
		kind := q.Kind
		if ask != nil {
			kind = ask.Kind // 写す問いの JSON の種類で決める（questions.yaml と食い違っても ask と行の種類を揃える）
		}
		if !slices.Contains(lightKinds, kind) {
			continue
		}
		it := Item{Kind: "decision", ID: t.id, Title: t.title, Since: firstOf(q.Asked, t.updated, t.created),
			Question: fmt.Sprintf("%s#%d", t.id, q.N), Ask: ask}
		answerable := ask != nil && len(ask.Options) > 0 && ask.Kind != "irreversible"
		it.Answerable = &answerable
		out = append(out, it)
	}
	return out
}

// questionKind は問いの種類。問いの JSON があればその種類で決める（questions.yaml と食い違っても行の種類と揃える）。
func questionKind(lib string, q question) string {
	if ask := readAsk(lib, q.N); ask != nil {
		return ask.Kind
	}
	return q.Kind
}

// owed はオーナーの課題が起動できるか動いているか（手作業と、問いの置かれていない判断を数える状態）。
func (t *issue) owed() bool {
	return t.who == "person" && (t.status == "todo" || t.status == "queued" || t.status == "doing")
}

// waitsOnPrev は after の相手に済んでいない課題（か kanban に無い課題）があるか。
func waitsOnPrev(t *issue, byID map[string]*issue, done string) bool {
	for _, a := range t.after {
		if o := byID[a]; o == nil || o.status != done {
			return true
		}
	}
	return false
}

// unaskedReason は問いの置かれていない判断の行の理由（直す 1 手。ADR-0057 決めたこと 4）。
const unaskedReason = "オーナーに聞く問いが置かれていない。判断なら問いを置き、オーナーにしかできない手作業なら印 only_owner を書く（Chief of Staff が直す）"

// unaskedItem は問いの置かれていない判断（ADR-0057 決めたこと 4）: オーナーの課題で、起動できるか動いていて、
// 灯りの種類の問いを1つも持たず（種類の無い問いと scope の問いはオーナーに届かないので数えない）、印 only_owner も無い。
// 問いの番号を持たず、ペインからは答えられない。日付（not_before）では隠さない（決めたこと 5）。
func unaskedItem(t *issue, lib string) (Item, bool) {
	if !t.owed() || t.onlyOwner != "" {
		return Item{}, false
	}
	for _, q := range t.questions {
		if slices.Contains(lightKinds, questionKind(lib, q)) {
			return Item{}, false
		}
	}
	answerable := false
	return Item{Kind: "decision", ID: t.id, Title: t.title, Since: firstOf(t.created, t.updated), Reason: unaskedReason,
		Answerable: &answerable}, true
}

// taskItem は手作業（ADR-0042 決めたこと 8・ADR-0057 決めたこと 2・3）: 印 only_owner を持つオーナーの課題で、起動できるか
// 動いていて、受け取られていない問いを持たない。起動できる前（todo・queued で前の課題か日付を待っている間）は出さない。理由は印の値。
func taskItem(t *issue, byID map[string]*issue, done string, now time.Time) (Item, bool) {
	if !t.owed() || t.onlyOwner == "" {
		return Item{}, false
	}
	for _, q := range t.questions {
		if q.Status == "open" || q.Status == "answered" {
			return Item{}, false
		}
	}
	if t.status != "doing" {
		if waitsOnPrev(t, byID, done) {
			return Item{}, false // 前の課題を待っている（まだオーナーの番でない）
		}
		if day, err := time.Parse("2006-01-02", t.notBefore); err == nil && now.Format("2006-01-02") < day.Format("2006-01-02") {
			return Item{}, false // 日付を待っている
		}
	}
	steps, links := brief(t.dir)
	return Item{Kind: "task", ID: t.id, Title: t.title, Since: firstOf(t.created, t.updated), Reason: t.onlyOwner,
		Steps: steps, Links: links}, true
}

// maxSteps は手作業の行に運ぶ依頼書の本文の上限（文字数）。超えた分は落として末尾に印を付ける（URL は全文から拾う）。
const maxSteps = 6000

const stepsCut = "\n…（続きは依頼書）"

// urlPattern は依頼書の中の http(s) の URL。印字できる ASCII の続きで、空白・全角の文字（日本語の文にくっついた URL）で切れる。
var urlPattern = regexp.MustCompile(`https?://[!-~]+`)

// brief は手作業の行に運ぶ依頼書（issues/<id>/brief.md）の本文と、その中の http(s) の URL（出てくる順、重ねない）。
// 依頼書が無い・読めない・空なら両方とも空（行はそのまま出す）。手順の部分を切り出さず、本文を運ぶ（依頼書の形は課題ごとに違う）。
func brief(dir string) (string, []string) {
	b, err := readBrief(filepath.Join(dir, "brief.md"))
	if err != nil || !utf8.Valid(b) {
		return "", nil
	}
	text := strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
	if text == "" {
		return "", nil
	}
	links := Links(text)
	if r := []rune(text); len(r) > maxSteps {
		text = strings.TrimSpace(string(r[:maxSteps])) + stepsCut
	}
	return text, links
}

// Links は文の中の http(s) の URL を、出てくる順に重ねずに返す（手作業の行の links と、andon task handoff の依頼書のリンク）。
func Links(text string) []string {
	var links []string
	for _, u := range urlPattern.FindAllString(text, -1) {
		// 山括弧・引用符・バッククォートで切り、文の終わりの句読点と、Markdown のリンクや括弧の閉じを落とす
		if i := strings.IndexAny(u, "<>\"'`"); i >= 0 {
			u = u[:i]
		}
		if i := strings.Index(u, "]("); i >= 0 {
			u = u[:i] // [URL](URL) の前の URL
		}
		u = strings.TrimRight(u, ".,;:!?()[]{}*_")
		if _, host, _ := strings.Cut(u, "://"); host != "" && !slices.Contains(links, u) {
			links = append(links, u)
		}
	}
	return links
}

// maxBriefBytes は依頼書を読む上限。超えた分は読まない（手作業の行に運ぶ本文は maxSteps 文字まで）。
const maxBriefBytes = 1 << 20

// readBrief は依頼書を読む。普通のファイルでなければ読まない。上限を超えた分は読まず、末尾で切れた文字を落とす。
func readBrief(path string) ([]byte, error) {
	fh, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close() //nolint:errcheck // 読むだけのファイル
	b, err := io.ReadAll(io.LimitReader(fh, maxBriefBytes))
	if err != nil {
		return nil, err
	}
	if len(b) == maxBriefBytes {
		for i := 0; i < utf8.UTFMax && len(b) > 0 && !utf8.Valid(b); i++ {
			b = b[:len(b)-1]
		}
	}
	return b, nil
}

// openRegular は path を開き、開いたものが普通のファイルのときだけ返す。開く前に見ると、見てから開くまでに FIFO へ
// 差し替えられたとき開くところで止まるので、待たずに開いてから、開いたものを見る。
func openRegular(path string) (*os.File, error) {
	fh, err := openNoWait(path)
	if err != nil {
		return nil, err
	}
	st, err := fh.Stat()
	if err == nil && !st.Mode().IsRegular() {
		err = fmt.Errorf("%s は普通のファイルでない", path)
	}
	if err != nil {
		fh.Close() //nolint:errcheck // 読まずに閉じる
		return nil, err
	}
	return fh, nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return strings.TrimSpace(s)
}

// holders は、課題の id から、それを after で待つ済んでいない課題と、それを理由に止めた課題 heldOn（直接と、その後ろで待つもの全部）を
// id の順で返す関数を作る。
func holders(issues []*issue, heldOn map[string][]string, done string) func(string) []string {
	waitsOn := map[string][]string{}
	for r, ids := range heldOn {
		waitsOn[r] = append(waitsOn[r], ids...)
	}
	for _, t := range issues {
		if t.status == done {
			continue
		}
		for _, a := range t.after {
			waitsOn[a] = append(waitsOn[a], t.id)
		}
	}
	return func(id string) []string {
		seen := map[string]bool{id: true}
		out := []string{}
		next := []string{id}
		for len(next) > 0 {
			cur := next[0]
			next = next[1:]
			for _, d := range waitsOn[cur] {
				if !seen[d] {
					seen[d] = true
					out = append(out, d)
					next = append(next, d)
				}
			}
		}
		sort.Slice(out, func(i, j int) bool { return ledger.IDLess(out[i], out[j]) })
		return out
	}
}

// behind は前の PR 待ちの課題か（ADR-0067 決めたこと 10）: review にいて、今の head（報告の commit で代える）に、今の review の回
// （課題が最後に review に入った時刻 since から）の gate の記録があり、判定が behind。担当は何もしていないので並行の枠に数えず、
// オーナーを待っているのは前の課題なのでオーナー待ちにも数えない。
// 予約キー stacked_on・stacked_base が信じられる積んだ課題（ledger.Stacked）は、今の回の gate の記録がまだ無いときも behind に数える。
// gate がまだ判定していないか、判定できなかった（前の課題が読めない。dispatcher は記録を書かずに前の PR 待ちに置く）かのどちらかで、
// 積んだ課題の gate は approve も needs_human も出さない。担当へ返す fix なら記録が書かれ、working に戻る。
func behind(t *issue, since, lib string, rows []ledger.Row, cos string) bool {
	if t.status != "review" || since == "" {
		return false
	}
	rep, _ := contract.ReadReport(filepath.Join(lib, "report.json")) //nolint:errcheck // 読めない報告の課題は、この待ちに数えない側（false）に倒す
	if rep == nil {
		return false
	}
	if rec := gateRecord(lib, rep.Commit); rec != nil && rec.At >= since {
		return rec.Decision == "behind"
	}
	_, _, stacked := ledger.Stacked(rows, t.raw, cos)
	return stacked
}

// readReserved は予約済みの印（ADR-0068 決めたこと 13）。課題が review にいて、dispatcher が置いた予約の控え
// （library/reserved.json。contract.Reserved）が読めるときだけ返す。控えは予約が生きている間だけ置かれ、review を出た課題の控えは
// dispatcher が止まっていて消されていない古いものなので読まない。控えが無い・読めない・予約の時刻が読めなければ nil で、
// 行は今までどおりオーナー待ちに数える（予約を見落とした側に倒し、待っているものを隠さない）。待っているものが知らない値なら空にする。
func readReserved(t *issue, lib string) *Reservation {
	if t.status != "review" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(lib, "reserved.json"))
	var note contract.Reserved
	if err != nil || json.Unmarshal(b, &note) != nil {
		return nil
	}
	at, err := time.Parse(time.RFC3339, note.At)
	if err != nil {
		return nil
	}
	r := &Reservation{At: at.UTC().Format(timeLayout)}
	switch note.Waiting {
	case gate.WaitOrder, gate.WaitChecks, gate.WaitMain, gate.WaitConflict:
		r.Waiting = note.Waiting
	}
	return r
}

// gateRecord は今の head の gate の記録（library/gate/<head>.json）。無い・読めなければ nil。
func gateRecord(lib, head string) *gate.Record {
	if !contract.IsSHA(head) {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(lib, "gate", head+".json"))
	var g gate.Record
	if err != nil || json.Unmarshal(b, &g) != nil || g.Decision == "" {
		return nil
	}
	return &g
}

// readAsk は問いの JSON（library/questions/<n>.json）。無い・形が違えば nil（問いの JSON を持たない問い）。
func readAsk(lib string, n int) *contract.Question {
	b, err := os.ReadFile(filepath.Join(lib, "questions", strconv.Itoa(n)+".json"))
	if err != nil {
		return nil
	}
	q, err := contract.ParseQuestion(b)
	if err != nil {
		return nil
	}
	return q
}

// firstOf は最初の空でない時刻（UTC の YYYY-MM-DDTHH:MM:SSZ）。どれも形が違えば 1970 年の頭。
func firstOf(vs ...string) string {
	for _, v := range vs {
		if _, err := time.Parse(timeLayout, v); err == nil {
			return v
		}
	}
	return "1970-01-01T00:00:00Z"
}
