package delegate

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"andon/internal/contract"
	"andon/internal/ledger"
	"andon/internal/spawn"
)

// Project は projects/<slug>/project.json（docs/contract.md §11・ADR-0004 決めたこと 1）。オーナーだけが書く機械向けの事実。
// 委譲は delegation に今の delegation.json と同じ形で入る。
type Project struct {
	Version      int             `json:"version"`
	Project      ProjectInfo     `json:"project"`
	Repos        []string        `json:"repos"`
	References   []string        `json:"references,omitempty"`
	Delegation   json.RawMessage `json:"delegation,omitempty"`
	ChiefOfStaff *ChiefOfStaff   `json:"chief_of_staff,omitempty"`
	Signals      []Signal        `json:"signals,omitempty"`
	Digest       *Digest         `json:"digest,omitempty"`
	Otel         *Otel           `json:"otel,omitempty"`
	Tray         *Tray           `json:"tray,omitempty"`
	PRArtifacts  *bool           `json:"pr_artifacts,omitempty"` // false なら PR の Artifacts に書かない。無ければ書く（ADR-0085 決めたこと 3）。gate は読まない
}

// Tray は Cloudflare の tray へも送るというオーナーの選び（contract.md §11・ADR-0064 決めたこと 5・14）。書いてあることが、
// このプロジェクトの報告を Cloudflare へ送ってよいという毎回の go。読むのは andon file publish・andon digest send・andon tray status。
type Tray struct {
	Upload string `json:"upload"`
}

// Otel はハーネスのトレースとログの設定（contract.md §11・ADR-0060 決めたこと 11）。どのキーも任意で、無ければ送り、30 日と 10 GB で回す。
// 読むのは andon otel env（役の起動が受け口へ送るか）と、dispatcher の生の記録の片付け（寿命と上限）。
type Otel struct {
	Enabled *bool `json:"enabled,omitempty"`
	Days    *int  `json:"days,omitempty"`
	MaxGB   *int  `json:"max_gb,omitempty"`
}

// otel の値の上限（schema の検査器は maximum を知らないので command が確かめる。時間とバイトの数が溢れない大きさ）。
const (
	OtelMaxDays = 3650
	OtelMaxGB   = 1 << 20
)

// Digest はダイジェストをセルの外へ送る先（contract.md §11・ADR-0044 決めたこと 12）。書いてあることが、送ってよいというオーナーの go。
// 読むのは andon digest send と check。
type Digest struct {
	Destinations []DigestDestination `json:"destinations"`
}

type DigestDestination struct {
	Kind    string `json:"kind"`
	Channel string `json:"channel"`
}

type ProjectInfo struct {
	Title  string `json:"title"`
	Prefix string `json:"prefix"`
}

// ChiefOfStaff は Chief of Staff の設定値（読むのは Chief of Staff。無いキーは skill の既定）。triage_max_issues は
// andon triage apply、retro_every は dispatcher（件数のきっかけ）、idle_minutes は dispatcher（空きを見る間）も読む。
// reviewers はレビュアーの並び（先頭が既定、後ろが上限で止まったときの付け替え先。ADR-0070 決めたこと 6）で、
// レビュアーを選ぶ規則（ledger.ReviewerCandidates）の入力として command と dispatcher が Reviewers で読む。
// remote_control は Chief of Staff を Remote Control につなぐか（無ければつながない。ADR-0095 決めたこと 6）で、andon terminal remote が読む。
type ChiefOfStaff struct {
	Parallel        *int     `json:"parallel,omitempty"`
	ReviewWhen      []string `json:"review_when,omitempty"`
	Reviewers       []string `json:"reviewers,omitempty"`
	TriageMaxIssues *int     `json:"triage_max_issues,omitempty"`
	RetroEvery      *int     `json:"retro_every,omitempty"`
	IdleMinutes     *int     `json:"idle_minutes,omitempty"`
	RemoteControl   *bool    `json:"remote_control,omitempty"`
}

// Signal は外の信号の出所1つ（contract.md §11・ADR-0011 決めたこと 11）。読むのは andon signal collect。
type Signal struct {
	Source    string  `json:"source"`
	Repo      *string `json:"repo,omitempty"`
	Weight    string  `json:"weight"`
	Every     *int    `json:"every,omitempty"`
	Filter    *string `json:"filter,omitempty"`
	WriteBack *bool   `json:"write_back,omitempty"`
	Org       *string `json:"org,omitempty"`
	Project   *string `json:"project,omitempty"`
}

// SignalSources は signals[].source の値（schema/project.schema.json と schema/signal.schema.json の enum と同じ）。
var SignalSources = []string{"github-ci", "github-issues", "sentry", "linear", "cloudflare"}

var (
	channelRe = regexp.MustCompile(`^[CG][A-Z0-9]+$`)
	prefixRe  = regexp.MustCompile(`^[A-Z][A-Z0-9]*$`)
	urlRe     = regexp.MustCompile(`^https://[!-~]+$`)
	// trayUploadRe はアップロードの口のオリジン（https とホスト名だけ。パス・番号・利用者を書かない）
	trayUploadRe = regexp.MustCompile(`^https://([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]/?$`)
)

func ProjectRel(slug string) string { return filepath.Join("projects", slug, "project.json") }

// LegacyRel は移す前の委譲の置き場（読まない。無委譲の理由を言うためだけに見る）。
func LegacyRel(slug string) string { return filepath.Join("projects", slug, "delegation.json") }

// ParseProject は project.json を読み、schema と command の決まりで確かめる（delegation があればその中身も Parse で）。
func ParseProject(b []byte, slug string) (*Project, error) {
	// レビュアーの並びは schema より先に確かめ、断る理由を言う（schema の断りは enum の値を並べるだけで、重なりは見ない）
	if err := checkReviewers(b); err != nil {
		return nil, err
	}
	var p Project
	if err := contract.Decode(b, &p); err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	for _, k := range []string{"version", "project", "repos"} {
		if _, ok := raw[k]; !ok {
			return nil, fmt.Errorf("%s が無い", k)
		}
	}
	var info map[string]json.RawMessage
	if err := json.Unmarshal(raw["project"], &info); err != nil {
		return nil, fmt.Errorf("project が object でない: %v", err)
	}
	for _, k := range []string{"title", "prefix"} {
		if _, ok := info[k]; !ok {
			return nil, fmt.Errorf("project.%s が無い", k)
		}
	}
	switch {
	case p.Version != 1:
		return nil, fmt.Errorf("version が 1 でない: %d", p.Version)
	case p.Project.Title == "":
		return nil, errors.New("project.title が空")
	case !prefixRe.MatchString(p.Project.Prefix):
		return nil, fmt.Errorf("project.prefix が英大文字で始まる英大文字・数字でない: %q", p.Project.Prefix)
	}
	for _, r := range p.Repos {
		if !spawn.RepoRe.MatchString(r) {
			return nil, fmt.Errorf("repos の %q が <host>/<owner>/<repo> でない", r)
		}
	}
	if len(p.Repos) != len(uniq(p.Repos)) {
		return nil, errors.New("repos に同じ repo が2つある")
	}
	for _, r := range p.References {
		if !spawn.RepoRe.MatchString(r) && !urlRe.MatchString(r) {
			return nil, fmt.Errorf("references の %q が <host>/<owner>/<repo> でも https の URL でもない", r)
		}
	}
	if c := p.ChiefOfStaff; c != nil {
		if (c.Parallel != nil && *c.Parallel < 1) || (c.TriageMaxIssues != nil && *c.TriageMaxIssues < 1) || (c.RetroEvery != nil && *c.RetroEvery < 1) {
			return nil, errors.New("chief_of_staff の parallel・triage_max_issues・retro_every は 1 以上")
		}
		if c.IdleMinutes != nil && *c.IdleMinutes < 0 {
			return nil, errors.New("chief_of_staff.idle_minutes は 0 以上")
		}
		if slices.Contains(c.ReviewWhen, "") {
			return nil, errors.New("chief_of_staff.review_when に空の条件がある")
		}
	}
	if err := checkSignals(p.Signals, p.Repos, p.References); err != nil {
		return nil, err
	}
	if err := checkDigest(p.Digest); err != nil {
		return nil, err
	}
	if t := p.Tray; t != nil && !trayUploadRe.MatchString(t.Upload) {
		return nil, fmt.Errorf("tray.upload がアップロードの口のオリジン（https://<ホスト名>）でない: %q", t.Upload)
	}
	if o := p.Otel; o != nil {
		switch {
		case o.Days != nil && (*o.Days < 1 || *o.Days > OtelMaxDays):
			return nil, fmt.Errorf("otel.days は 1 以上 %d 以下", OtelMaxDays)
		case o.MaxGB != nil && (*o.MaxGB < 1 || *o.MaxGB > OtelMaxGB):
			return nil, fmt.Errorf("otel.max_gb は 1 以上 %d 以下", OtelMaxGB)
		}
	}
	if p.Delegation != nil {
		if _, err := Parse(p.Delegation, slug); err != nil {
			return nil, fmt.Errorf("delegation: %v", err)
		}
	}
	return &p, nil
}

// checkReviewers は project.json b の chief_of_staff.reviewers を確かめる（ADR-0070 決めたこと 6）。キーが無ければ通す。空の並び・
// 知らない名前・claude-review（Claude はどのセルにもあるので、並びに書かなくても候補に入る）・同じ名前の重なりは断る。schema は
// 重なりを除く3つを断る（検査器が重なりを見る書き方を知らない）。文字列の並びでない形は schema に任せる。
func checkReviewers(b []byte) error {
	var top struct {
		ChiefOfStaff map[string]json.RawMessage `json:"chief_of_staff"`
	}
	if json.Unmarshal(b, &top) != nil {
		return nil
	}
	v, ok := top.ChiefOfStaff["reviewers"]
	var rs []string
	if !ok || json.Unmarshal(v, &rs) != nil || rs == nil {
		return nil
	}
	allowed := slices.DeleteFunc(ledger.ReviewerProfiles(), func(p string) bool { return p == "claude-review" })
	if len(rs) == 0 {
		return fmt.Errorf("chief_of_staff.reviewers が空の並び（書くなら %s から 1 つ以上。既定の codex-review にするならキーごと消す）", strings.Join(allowed, "・"))
	}
	for i, r := range rs {
		switch {
		case r == "claude-review":
			return fmt.Errorf("chief_of_staff.reviewers[%d] に claude-review は書けない（Claude はどのセルにもあるので、並びに書かなくても候補に入る。書けるのは %s）", i, strings.Join(allowed, "・"))
		case !slices.Contains(allowed, r):
			return fmt.Errorf("chief_of_staff.reviewers[%d] の %q がレビュアーのプロファイルでない（書けるのは %s）", i, r, strings.Join(allowed, "・"))
		case slices.Contains(rs[:i], r):
			return fmt.Errorf("chief_of_staff.reviewers に %s が 2 つある", r)
		}
	}
	return nil
}

// checkSignals は signals の各出所を確かめる。repo は repos か references の中のものに限る（ADR-0011 決めたこと 11）。
func checkSignals(ss []Signal, repos, refs []string) error {
	for i, s := range ss {
		at := fmt.Sprintf("signals[%d]", i)
		switch {
		case !slices.Contains(SignalSources, s.Source):
			return fmt.Errorf("%s.source が知らない出所: %q", at, s.Source)
		case s.Weight != "now" && s.Weight != "later":
			return fmt.Errorf("%s.weight が now/later でない: %q", at, s.Weight)
		case s.Every != nil && *s.Every < 1:
			return fmt.Errorf("%s.every は 1 以上", at)
		case (s.Filter != nil && *s.Filter == "") || (s.Org != nil && *s.Org == "") || (s.Project != nil && *s.Project == ""):
			return fmt.Errorf("%s の filter・org・project が空", at)
		}
		if r := s.Repo; r != nil && (!spawn.RepoRe.MatchString(*r) || !slices.Contains(repos, *r) && !slices.Contains(refs, *r)) {
			return fmt.Errorf("%s.repo の %q が repos にも references にも無い", at, *r)
		}
	}
	return nil
}

// checkDigest は digest の送り先を確かめる。kind は今は slack だけで、kind ごとに1件（bot を招くチャンネルは1つ。ADR-0044 決めたこと 12）。
func checkDigest(d *Digest) error {
	if d == nil {
		return nil
	}
	if d.Destinations == nil {
		return errors.New("digest.destinations が無い（送らないなら空の配列）")
	}
	for i, x := range d.Destinations {
		at := fmt.Sprintf("digest.destinations[%d]", i)
		switch {
		case x.Kind != "slack":
			return fmt.Errorf("%s.kind が知らない送り先: %q（slack）", at, x.Kind)
		case !channelRe.MatchString(x.Channel):
			return fmt.Errorf("%s.channel がチャンネルの ID（C か G で始まる英大文字と数字）でない: %q", at, x.Channel)
		case slices.ContainsFunc(d.Destinations[:i], func(y DigestDestination) bool { return y.Kind == x.Kind }):
			return fmt.Errorf("%s: %s の送り先が2つある（1つにする）", at, x.Kind)
		}
	}
	return nil
}

func uniq(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return slices.Compact(out)
}

// ReadProject はセルの repo の HEAD の project.json を、author 照合（OwnerFile）を通して読む。
// 無ければ ErrAbsent。信じられない・形が違うものは誤り（読み手は安全側に倒す: 無委譲・repo 無し）。
func ReadProject(ws, slug string) (*Project, error) {
	b, err := OwnerFile(ws, ProjectRel(slug))
	if err != nil {
		return nil, err
	}
	p, err := ParseProject(b, slug)
	if err != nil {
		return nil, fmt.Errorf("%s の形が違う: %v", ProjectRel(slug), err)
	}
	return p, nil
}

// Reviewers はプロジェクト slug のレビュアーの並び（chief_of_staff.reviewers。ADR-0070 決めたこと 6）を、ReadProject を通して読む。
// キーが無ければ ledger.DefaultReviewers。project.json を読めない（HEAD に無い・オーナーの commit でない・形が違う）ときも
// ledger.DefaultReviewers を返し、読めない理由を誤りで返す（読み手は止まらず、理由を 1 行出す）。
func Reviewers(ws, slug string) ([]string, error) {
	def := slices.Clone(ledger.DefaultReviewers)
	p, err := ReadProject(ws, slug)
	switch {
	case errors.Is(err, ErrAbsent):
		return def, fmt.Errorf("レビュアーの並びは既定の %s として読む（%s が%v）", strings.Join(ledger.DefaultReviewers, "・"), ProjectRel(slug), err)
	case err != nil:
		return def, fmt.Errorf("レビュアーの並びは既定の %s として読む（%v）", strings.Join(ledger.DefaultReviewers, "・"), err)
	case p.ChiefOfStaff == nil || p.ChiefOfStaff.Reviewers == nil:
		return def, nil
	}
	return p.ChiefOfStaff.Reviewers, nil
}

// ConfirmProjectAbsent は project.json がセルの repo の HEAD に無いと確かめる。言い切れなければ誤り。
// ReadProject の ErrAbsent は git の失敗（repo・HEAD を読めない）も含むので、無いことと読めないことを分ける読み手（andon digest）が使う。
func ConfirmProjectAbsent(ws, slug string) error {
	out, err := git(ws, "ls-tree", "--full-tree", "--name-only", "HEAD", "--", ProjectRel(slug))
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "" {
		return fmt.Errorf("%s は HEAD にあるが読めない", ProjectRel(slug))
	}
	return nil
}
