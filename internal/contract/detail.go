package contract

import (
	"bytes"
	"encoding/json"
	"reflect"
)

// Detail は通知の detail（docs/contract.md §6。schema/notification.schema.json の $defs）を kind ごとの型で持つ。
// 作った直後と控え・出力の JSON から読み直したあとで同じ Go の型になるので、読む所は1つの型だけを受ける。
// 項目は JSON の名前の順に並べる（前の map[string]any と同じ順に書き出し、記録の JSON の形を変えない）。
type Detail interface{ notificationDetail() }

// ReportDetail は report（報告の置き場）。
type ReportDetail struct {
	Report string `json:"report"`
}

// ReviewDetail は review（PR のある報告）。
type ReviewDetail struct {
	PR     string `json:"pr"`
	Report string `json:"report"`
}

// AskedDetail は asked（担当か gate の問い）。
type AskedDetail struct {
	Kind     string `json:"kind"`
	N        int    `json:"n"`
	Question string `json:"question"`
}

// AnsweredDetail は answered（オーナーがペインで答えた問い）。
type AnsweredDetail struct {
	Answer string `json:"answer"`
	Kind   string `json:"kind"`
	N      int    `json:"n"`
}

// ReadyDetail は ready（起動を待つ課題）。
type ReadyDetail struct {
	Abandoned []string `json:"abandoned,omitempty"`
	Routine   string   `json:"routine,omitempty"`
	Title     string   `json:"title"`
	Unchecked []string `json:"unchecked,omitempty"`
}

// ReviewRequestedDetail は review-requested（レビュアーを起動した）。
type ReviewRequestedDetail struct {
	Reviewer      string `json:"reviewer"`
	ReviewerIssue string `json:"reviewer_issue"`
	Round         int    `json:"round"`
}

// GateDetail は gate（gate の判定）。Reasons は空でも配列で書く（schema の required）。
type GateDetail struct {
	Decision string   `json:"decision"`
	NoAgent  bool     `json:"no_agent,omitempty"`
	Reasons  []string `json:"reasons"`
	Record   string   `json:"record,omitempty"`
	Unsent   string   `json:"unsent,omitempty"`
	// RulesetUnread は、dispatcher が自分でマージする approve のあと、仕組みが働く repo かを続けて読めず、ruleset を戻したときの回し直しが
	// 止まっている（internal/issue/merge.go の guardLost）。真なら needs_human でも Chief of Staff に届ける
	RulesetUnread bool `json:"ruleset_unread,omitempty"`
}

// MergedDetail は merged（マージした・オーナーがマージした）。
type MergedDetail struct {
	By   string `json:"by,omitempty"`
	Held string `json:"held,omitempty"`
	PR   string `json:"pr"`
	Sha  string `json:"sha"`
}

// ClosedDetail は closed（マージされずに閉じた PR）。
type ClosedDetail struct {
	PR string `json:"pr"`
}

// HoldDetail は hold（止めた理由の課題が done になった）。
type HoldDetail struct {
	Reason string `json:"reason"`
}

// ImpactDetail は impact（マージの影響）。集められなかったときは PR と Error だけ、集めたときは Error 以外を書く。
// ReserveUpdate は前のバージョンの通知に無いので、無いことと false を分けて持つ。
type ImpactDetail struct {
	Error         string            `json:"error,omitempty"`
	Issues        []ImpactNoticeRow `json:"issues,omitempty"`
	PR            string            `json:"pr"`
	ReserveUpdate *bool             `json:"reserve_update,omitempty"`
	Sha           string            `json:"sha,omitempty"`
}

// ImpactNoticeRow は impact の issues の1行（影響を受けた課題）。ChecksMoved は、2026-12-17 までのバージョンが積んだ通知だけが持つ
// （今は書かない。ADR-0086 決めたこと 3）。控えに残った通知を読んで書き戻せるように欄を残し、無い（nil）ときは書かず、空の配列は [] と書く（omitzero）。
type ImpactNoticeRow struct {
	BriefRefs   []string `json:"brief_refs"`
	ChecksMoved []string `json:"checks_moved,omitzero"`
	Conflict    bool     `json:"conflict"`
	Error       string   `json:"error,omitempty"`
	Issue       string   `json:"issue"`
	Overlap     []string `json:"overlap"`
}

// CorrectionsDetail は corrections（オーナーの手直しを集められなかった）。
type CorrectionsDetail struct {
	Error string `json:"error"`
}

// SignalDetail は signal（信号の記録の写し）。
type SignalDetail struct {
	Key     string `json:"key"`
	Release string `json:"release,omitempty"`
	Source  string `json:"source"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Weight  string `json:"weight"`
}

// TerminalDetail は blocked・error・finished・stalled（担当の端末の様子）。
type TerminalDetail struct {
	Agent    string `json:"agent"`
	StatusMs int64  `json:"status_ms"`
}

// ResumedDetail は resumed（resume して起動し直した）。
type ResumedDetail struct {
	Agent string `json:"agent"`
	From  string `json:"from"`
}

// EstimateDetail は estimate（実働が見込みの段を超えた）。
type EstimateDetail struct {
	Estimate        string   `json:"estimate"`
	EstimateMinutes int      `json:"estimate_minutes"`
	Ratio           float64  `json:"ratio"`
	Sign            []string `json:"sign,omitempty"`
	Stage           int      `json:"stage"`
	WorkedMinutes   int      `json:"worked_minutes"`
}

// MemoryDetail は memory（memory が線を超えた）。
type MemoryDetail struct {
	Count int `json:"count"`
	Line  int `json:"line"`
}

// IdleDetail は idle（枠が空いたまま）。Fired と Unstarted は空でも配列で書く（schema の required）。
type IdleDetail struct {
	Fired     []string `json:"fired"`
	Free      int      `json:"free"`
	Lint      int      `json:"lint"`
	Unstarted []string `json:"unstarted"`
}

// VersionDetail は version（前のタグからのマージが線を超えた）。
type VersionDetail struct {
	Count int    `json:"count"`
	Line  int    `json:"line"`
	Repo  string `json:"repo"`
	Tag   string `json:"tag"`
}

// RawDetail は kind の型に読めない detail（知らない kind・型の合わない値）。読んだ JSON をそのまま持ち、そのまま書き戻す。
type RawDetail json.RawMessage

func (r RawDetail) MarshalJSON() ([]byte, error) { return json.RawMessage(r).MarshalJSON() }
func (r RawDetail) String() string               { return string(r) }

func (ReportDetail) notificationDetail()          {}
func (ReviewDetail) notificationDetail()          {}
func (AskedDetail) notificationDetail()           {}
func (AnsweredDetail) notificationDetail()        {}
func (ReadyDetail) notificationDetail()           {}
func (ReviewRequestedDetail) notificationDetail() {}
func (GateDetail) notificationDetail()            {}
func (MergedDetail) notificationDetail()          {}
func (ClosedDetail) notificationDetail()          {}
func (HoldDetail) notificationDetail()            {}
func (ImpactDetail) notificationDetail()          {}
func (CorrectionsDetail) notificationDetail()     {}
func (SignalDetail) notificationDetail()          {}
func (TerminalDetail) notificationDetail()        {}
func (ResumedDetail) notificationDetail()         {}
func (EstimateDetail) notificationDetail()        {}
func (MemoryDetail) notificationDetail()          {}
func (IdleDetail) notificationDetail()            {}
func (VersionDetail) notificationDetail()         {}
func (RawDetail) notificationDetail()             {}

// DecodeDetail は kind の型で detail を読む。無い・null なら nil（前と同じく null と書き戻す）。
// 知らない kind と、型に読めない値（知らない項目・型の違う値）は RawDetail にして、読んだ JSON を落とさない
// （控えを読めなくして待ちの通知を失うより、書く前の schema の照らしに任せる）。
func DecodeDetail(kind string, raw json.RawMessage) Detail {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	var d Detail
	switch kind {
	case "report":
		d = decodeAs[ReportDetail](raw)
	case "review":
		d = decodeAs[ReviewDetail](raw)
	case "asked":
		d = decodeAs[AskedDetail](raw)
	case "answered":
		d = decodeAs[AnsweredDetail](raw)
	case "ready":
		d = decodeAs[ReadyDetail](raw)
	case "review-requested":
		d = decodeAs[ReviewRequestedDetail](raw)
	case "gate":
		d = decodeAs[GateDetail](raw)
	case "merged":
		d = decodeAs[MergedDetail](raw)
	case "closed":
		d = decodeAs[ClosedDetail](raw)
	case "hold":
		d = decodeAs[HoldDetail](raw)
	case "impact":
		d = decodeAs[ImpactDetail](raw)
	case "corrections":
		d = decodeAs[CorrectionsDetail](raw)
	case "signal":
		d = decodeAs[SignalDetail](raw)
	case "blocked", "error", "finished", "stalled":
		d = decodeAs[TerminalDetail](raw)
	case "resumed":
		d = decodeAs[ResumedDetail](raw)
	case "estimate":
		d = decodeAs[EstimateDetail](raw)
	case "memory":
		d = decodeAs[MemoryDetail](raw)
	case "idle":
		d = decodeAs[IdleDetail](raw)
	case "version":
		d = decodeAs[VersionDetail](raw)
	}
	if d == nil {
		return RawDetail(append([]byte(nil), raw...))
	}
	return d
}

// decodeAs は raw を T で読み、書き戻した JSON が raw と同じ値のときだけ T を返す（無い項目を足す・空の項目を落とす読み方をしない）。
func decodeAs[T Detail](raw json.RawMessage) Detail {
	var v T
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&v) != nil || dec.More() {
		return nil
	}
	back, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var a, b any
	if json.Unmarshal(raw, &a) != nil || json.Unmarshal(back, &b) != nil || !reflect.DeepEqual(a, b) {
		return nil
	}
	return v
}

// UnmarshalJSON は detail を kind の型で読む（DecodeDetail）。
func (n *Notice) UnmarshalJSON(b []byte) error {
	var v struct {
		Kind   string          `json:"kind"`
		Detail json.RawMessage `json:"detail"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	n.Kind, n.Detail = v.Kind, DecodeDetail(v.Kind, v.Detail)
	return nil
}
