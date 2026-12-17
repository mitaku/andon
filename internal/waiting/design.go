package waiting

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"andon/internal/contract"
	"andon/internal/ledger"
)

// designWaits は、課題が Chief Engineer の文書の PR が main に入るのを待っているか（andon issue start の waitDesign が起動を
// 断る課題か）を返す関数を作る。andon waiting list は、そう見た課題を積める課題（stackable）に出さない。
// 切った課題かは start と同じ ledger.DesignCut で決める。GitHub は読まないので、決められないときは待っている側に倒す（積めると出さない）:
// 読めない issue.yaml がある（start は全部の起動を断る）・Chief Engineer の課題の report.json か課題の依頼書が読めない・依頼書が
// 読む上限を超える・片付いた Chief Engineer の課題の文書の PR が、結果の記録（library/outcome.json）でマージ済みと読めない。
// 最後のものは、片付けたあとにマージされていれば start は起動する。積めると出さないだけで、Chief of Staff が start を打てば確かめる。
// 読めないもので隠したときは、warn に理由を足す（積める課題が無いのと見分けるため。読めない issue.yaml は readIssues が出す）。
func designWaits(k kanban, warn *[]string) func(*issue) bool { return designWaitsBy(k, warn, false) }

// designCut は、片付いていない Chief Engineer の課題の文書から切ったと決まる課題か（文書の PR を待っている課題）。
// designWaits と違い、決められないとき（読めない issue.yaml・report.json・依頼書、片付いた Chief Engineer の課題の文書の PR が
// マージ済みと読めない）は待っていない側に倒す。dispatcher の空きの知らせから外す課題（Result の DesignWait）に使う: 外す側に
// 倒すと、決められないだけの課題が知らせから黙って消える。理由の行は足さない。
func designCut(k kanban) func(*issue) bool {
	var quiet []string
	return designWaitsBy(k, &quiet, true)
}

func designWaitsBy(k kanban, warn *[]string, sure bool) func(*issue) bool {
	if sure && k.broken {
		return func(*issue) bool { return false }
	}
	if k.broken {
		return func(*issue) bool { return true }
	}
	parents := map[string]string{}
	var ces []*issue
	for _, t := range k.issues {
		parents[t.id] = t.raw.Str("parent")
		if t.profile == "chief-engineer" {
			ces = append(ces, t)
		}
	}
	if len(ces) == 0 {
		return func(*issue) bool { return false }
	}
	docs := make([]ledger.DesignDoc, 0, len(ces))
	for _, ce := range ces {
		pr := ""
		if r, err := contract.ReadReport(filepath.Join(k.l.Library(ce.id), "report.json")); err == nil {
			pr = r.PR
		} else if !errors.Is(err, fs.ErrNotExist) {
			// start は読めない report.json を空と取り違えずに、どの課題の起動も断る（積める課題は Chief Engineer の課題でない）
			*warn = append(*warn, fmt.Sprintf("Chief Engineer の課題 %s の report.json が読めない（文書の PR を待つか決められないので、積める課題を出さない）: %v", ce.id, err))
			return func(*issue) bool { return !sure }
		}
		docs = append(docs, ledger.DesignDoc{ID: ce.id, Repo: ce.raw.Str("repo"), Branch: ce.raw.Str("branch"), PR: pr})
	}
	return func(t *issue) bool {
		brief, ok := designBrief(t.dir)
		if !ok {
			*warn = append(*warn, fmt.Sprintf("%s の依頼書が読めない（Chief Engineer の文書の PR を待つか決められないので、積める課題に出さない）", t.id))
			return !sure
		}
		for i, d := range docs {
			if ledger.DesignCut(t.id, t.raw, brief, parents, d) == "" {
				continue
			}
			if ces[i].status != k.cfg.Done() {
				return true
			}
			if !sure && d.PR != "" && !outcomeMerged(k.l.Library(d.ID)) {
				return true
			}
		}
		return false
	}
}

// designBrief は課題の依頼書（issues/<id>/brief.md）の本文。無ければ空で ok。読めない・普通のファイルでない・読む上限を超えるなら
// ok が偽（文書の PR を指すか決められない）。
func designBrief(dir string) (string, bool) {
	fh, err := openRegular(filepath.Join(dir, "brief.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", true
	} else if err != nil {
		return "", false
	}
	defer fh.Close() //nolint:errcheck // 読むだけのファイル
	b, err := io.ReadAll(io.LimitReader(fh, maxBriefBytes+1))
	if err != nil || len(b) > maxBriefBytes {
		return "", false
	}
	return string(b), true
}

// outcomeMerged は片付いた課題の結果の記録（library/outcome.json。contract.md §19）が merged か。andon issue start の
// designMerged が GitHub を読まずに読み終える場合と同じ。
func outcomeMerged(lib string) bool {
	b, err := os.ReadFile(filepath.Join(lib, "outcome.json"))
	if err != nil {
		return false
	}
	var o struct {
		Result string `json:"result"`
	}
	return json.Unmarshal(b, &o) == nil && o.Result == "merged"
}
