package prartifact

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/gate"
	"andon/internal/ledger"
)

// Material は「検証」と「レビュー」の材料（ADR-0085 決めたこと 6・7）。どれも課題の library/ の記録で、セルの中の文を含みうる。
type Material struct {
	Head       string                // 判定した head（いちばん新しい gate の記録の head）
	Acceptance []contract.Acceptance // report.json の acceptance[]
	Waived     []contract.Waived     // report.json の waived[]
	Runs       []contract.Run        // library/runs/<n>.json の全部（番号の順）
	Rounds     []Round               // 独立レビューの回（古い順）
}

// Round はレビューの 1 回（レビュアーの課題の findings.json）。
type Round struct {
	Commit     string
	Findings   []contract.Finding
	Checked    []string
	Unreadable bool // findings.json が無い・読めない（回は数え、中身は言わない）
}

// LatestGate は課題の資料置き場 lib の gate の記録（gate/<head>.json）のうち、いちばん新しいもの（at の順。同じなら head の順）。
// 記録が無ければ nil。読めない記録があれば誤り（読めないものを無いと取り違えない）。
func LatestGate(lib string) (*gate.Record, error) {
	entries, err := os.ReadDir(filepath.Join(lib, "gate"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gate の記録の置き場が読めない: %v", err)
	}
	var latest *gate.Record
	for _, e := range entries {
		if ok, _ := filepath.Match("*.json", e.Name()); !ok || e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(lib, "gate", e.Name()))
		if err != nil {
			return nil, fmt.Errorf("gate の記録 %s が読めない: %v", e.Name(), err)
		}
		var r gate.Record
		if err := json.Unmarshal(b, &r); err != nil || !contract.IsSHA(r.Head) || r.Decision == "" || r.At == "" {
			return nil, fmt.Errorf("gate の記録 %s が読めない", e.Name())
		}
		if latest == nil || r.At > latest.At || (r.At == latest.At && r.Head > latest.Head) {
			latest = &r
		}
	}
	return latest, nil
}

// Published は判定がこの command で出す判定か（approve・needs_human。差し戻し・待ちは出さない。ADR-0085 決めたこと 5）。
func Published(decision string) bool { return decision == "approve" || decision == "needs_human" }

// Fresh は gate の記録の時刻 at が now から 24 時間以内か（入れた日に過去の PR へ出さない。ADR-0085 決めたこと 5）。読めなければ false。
func Fresh(at string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339, at)
	return err == nil && now.Sub(t) <= 24*time.Hour
}

// Load は課題 t の材料を読む。head と at は判定した head と判定の時刻、rows・tasks はレビュアーの課題を選ぶための kanban の履歴と一覧。
func Load(l *ledger.Ledger, rows []ledger.Row, tasks []ledger.Issue, t ledger.Issue, head, at string, rep *contract.Report) (*Material, error) {
	lib := l.Library(t.Str("id"))
	m := &Material{Head: head}
	if rep != nil {
		m.Acceptance, m.Waived = rep.Acceptance, rep.Waived
	}
	runs, err := readRuns(filepath.Join(lib, "runs"))
	if err != nil {
		return nil, err
	}
	m.Runs = runs
	for _, rv := range byCreated(beforeGate(l.Reviewers(rows, tasks, t), tasks, at), tasks) {
		f, err := contract.ReadFindings(filepath.Join(l.Library(rv), "findings.json"))
		if err != nil {
			// 返したのに findings.json が無い・読めない回は、黙って落とさず、読めない回として数える
			m.Rounds = append(m.Rounds, Round{Unreadable: true})
			continue
		}
		m.Rounds = append(m.Rounds, Round{Commit: f.Commit, Findings: f.Findings, Checked: f.Checked})
	}
	return m, nil
}

func readRuns(dir string) ([]contract.Run, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("記録の置き場が読めない: %v", err)
	}
	var out []contract.Run
	for _, e := range entries {
		n, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		if _, err := strconv.Atoi(n); err != nil {
			continue
		}
		r, err := contract.ReadRun(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("記録 %s が読めない: %v", e.Name(), err)
		}
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// byCreated はレビュアーの課題を作った順に並べる（Reviewers は updated の順で、返したレビュアーを片付けると updated が
// 書き換わり、前の回が後ろへ回る。dispatcher.md §2.18）。作った時刻の無い課題は後ろ。同じなら id の順。
func byCreated(ids []string, tasks []ledger.Issue) []string {
	created := createdOf(tasks)
	out := append([]string{}, ids...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := created[ledger.CanonID(out[i])], created[ledger.CanonID(out[j])]
		if (a == "") != (b == "") {
			return b == ""
		}
		if a != b {
			return a < b
		}
		return ledger.IDLess(out[i], out[j])
	})
	return out
}

// beforeGate は、判定（gate の記録の時刻 at）より前に作ったレビュアーの課題だけを残す。判定より後の回は、判定した commit の
// 「レビュー」に入れない（手で古い head に出し直すときに混ざる）。作った時刻か at が読めない課題は残す。
func beforeGate(ids []string, tasks []ledger.Issue, at string) []string {
	g, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return ids
	}
	created := createdOf(tasks)
	var out []string
	for _, id := range ids {
		if c, err := time.Parse(time.RFC3339, created[ledger.CanonID(id)]); err == nil && c.After(g) {
			continue
		}
		out = append(out, id)
	}
	return out
}

func createdOf(tasks []ledger.Issue) map[string]string {
	m := map[string]string{}
	for _, t := range tasks {
		m[ledger.CanonID(t.Str("id"))] = t.Str("created")
	}
	return m
}
