package dispatcher

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"andon/internal/contract"
)

const impactTries = 3

// impacts は done になった課題（控えの Impact）ごとに andon issue impact を1回だけ打ち、影響のある課題があれば
// 通知 impact を積む（dispatcher.md §2.5）。判断（影響なし・rebase を頼む・止めて向きを確かめる）は Chief of Staff。
// PR の無い課題・MERGED でない PR（やめた課題）は打つ前か終了コード 4 で飛ばす。
func (p *project) impacts() {
	p.st.Impact.Each(p.impact)
}

func (p *project) impact(id string) bool {
	for _, t := range p.tasks {
		if t.Str("id") == id && (isReviewer(t) || isEngineer(t) || t.Str("repo") == "") {
			return true
		}
	}
	rep, err := contract.ReadReport(filepath.Join(p.l.Library(id), "report.json"))
	if err != nil || rep.PR == "" {
		return true
	}
	gaveUp := func(why string) bool {
		p.logf("%s の影響を集められない（諦めて Chief of Staff に知らせる。andon issue impact %s で読める）: %s", id, id, why)
		p.notify(id, "impact", contract.ImpactDetail{PR: rep.PR, Error: clean(why, 200)})
		return true
	}
	out, code, err := p.andon("issue", "impact", id)
	switch {
	case code == 4:
		p.logf("%s の PR はマージされていないので影響を見ない（マージせずにやめた課題）", id)
		return true
	case err != nil:
		if p.st.Impact.Fail(id, impactTries) {
			return gaveUp(fmt.Sprintf("%d 回打って失敗: %v", impactTries, err))
		}
		p.logf("%s の影響を集められない（次の見回りで打ち直す）: %v", id, err)
		return false
	}
	var res contract.Impact
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return gaveUp("andon issue impact の出力が読めない: " + err.Error())
	}
	detail, ok := ImpactDetail(res)
	if !ok {
		p.logf("%s のマージ（%s）は動いている課題 %d 件のどれとも重ならない", id, short12(res.Sha), len(res.Issues))
		return true
	}
	p.notify(id, "impact", detail)
	return true
}

// ImpactDetail は影響を受けた課題だけを detail の行にする。1件も無ければ ok が false。
func ImpactDetail(res contract.Impact) (contract.ImpactDetail, bool) {
	var rows []contract.ImpactNoticeRow
	for _, t := range res.Issues {
		if !t.Affected(res.Issue) {
			continue
		}
		rows = append(rows, contract.ImpactNoticeRow{Issue: t.Issue, Conflict: t.Conflict, Overlap: cap20(t.Overlap), BriefRefs: cap20(t.BriefRefs),
			ChecksMoved: cap20(t.ChecksMoved), Error: t.Error})
	}
	if len(rows) == 0 {
		return contract.ImpactDetail{}, false
	}
	reserve := res.ReserveUpdate
	return contract.ImpactDetail{PR: res.PR, Sha: res.Sha, Issues: rows, ReserveUpdate: &reserve}, true
}

func cap20(s []string) []string {
	if s == nil {
		return []string{}
	}
	if len(s) > 20 {
		return s[:20]
	}
	return s
}
