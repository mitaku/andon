package triage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/flock"
	ledgercli "andon/internal/ledger"
	"andon/internal/signal"
	"andon/internal/task"
)

func runApply(l *ledger, id string, maxIssues int, dry bool, now time.Time, stdout io.Writer) error {
	b, err := os.ReadFile(filepath.Join(l.dir, "issues", id, "library", "decisions.json"))
	if err != nil {
		return fail("decisions.json が無い: %s", id)
	}
	data, items, ok := parseDecisions(b, l.slug)
	if !ok {
		return fail("decisions.json が不正（key・理由・commit・issue・question を確認）")
	}
	if err := checkClosings(items); err != nil {
		return err
	}
	if err := checkPersons(items); err != nil {
		return err
	}
	if err := checkHands(items); err != nil {
		return err
	}
	if err := checkWaits(items); err != nil {
		return err
	}
	verdicts, err := readVerdicts(verdictPath(l, id))
	if err != nil {
		return err
	}
	// memory はセルの全部の kanban が共有する。2つの apply が同時に走ると、どちらも memory が在るうちに読んで同じ memory を当て、
	// 目録の書き直しもぶつかる。置き場の鍵を、memory を読む前から当て終えるまで持ち、あとの apply は先の apply が消した memory を
	// 消えたものとして飛ばす（skipGoneMemory）。dry-run は何も書かないので取らない
	// 同じ kanban の2つの apply が同時に同じ課題を閉じると、どちらも相手の印を読む前に報告へ「不要」の行を足す。kanban ごとの鍵を、
	// 記録を読む前から当て終えるまで持つ。あとの apply は先の apply の記録を読むので、閉じ終えた課題を閉じに来ない。dry-run は取らない
	if !dry {
		unlock, err := lockApply(l)
		if err != nil {
			return fail("トリアージの鍵を取れない: %v", err)
		}
		defer unlock()
	}
	if !dry && memoryPlace(l.memory) {
		unlock, err := lockMemory(l)
		if err != nil {
			return fail("memory の鍵を取れない: %v", err)
		}
		defer unlock()
	}
	collected, err := readCollected(filepath.Join(l.dir, "issues", id, "library", "items.json"))
	if err != nil {
		return err
	}
	// 記録に、集めに出ていた項目の数と未処理の数を残す（ADR-0071 決めたこと 12）。decisions.json に同じ名前の欄があっても、items.json から数え直した値で置き換える
	data["total"], data["unsorted"] = collectedCounts(collected)
	// 受けるのは、今回集めた key か、記録にある key（Chief of Staff が見直すとき）だけ。
	// 課題を閉じるのは今の未担当の候補だけ（古い記録に載っていたことを理由に閉じない）。
	// 記録と信号は1回だけ読み、集めるのと照らすのに同じものを使う。
	records, err := l.records()
	if err != nil {
		return fail("出どころを読めない")
	}
	signals, err := l.loadSignals()
	if err != nil {
		return fail("出どころを読めない")
	}
	inventory, err := l.collectFrom(records, signals)
	if err != nil {
		return fail("出どころを読めない")
	}
	afterInventory(l)
	current := map[string]string{}
	memoryPath := map[string]string{}
	for _, it := range inventory {
		current[it.Key] = it.Text
		if it.path != "" {
			memoryPath[it.Key] = it.path
		}
	}
	var historical []item
	for _, r := range records {
		historical = append(historical, r.items...)
	}
	// ほかの kanban のトリアージが、この collect のあとに仕分けて消した memory の判定は当てない（ADR-0069 決めたこと 4）。
	// 当てる前の確かめ（kanban show・同じタイトルの課題）にも入れない。飛ばした判定のために断らないため。
	items, skipped := skipGoneMemory(items, inventory, collected, memoryPlace(l.memory))
	if len(skipped) > 0 {
		data["memory_skipped"] = skipped
	}
	repos, past, err := l.preflight(id, items)
	if err != nil {
		return err
	}
	// 信号の項目は、collect のあと active でなくなった（CI が通った・issue が閉じた）ものも記録の信号と照らして受ける。
	for _, it := range items {
		_, inCurrent := current[it.key()]
		known := inCurrent || slices.ContainsFunc(historical, func(h item) bool { return h.key() == it.key() })
		if it.keyPart(2) == "signal" && !known {
			_, known = knownSignal(it.key(), signals, l.slug)
		}
		if !known || (it.closesIssue() && !inCurrent) {
			return fail("key が収集項目・記録に無い、または close 対象が現在の未担当項目でない")
		}
	}
	if err := checkCommits(items, collected.Commits, repos); err != nil {
		return err
	}
	// オーナーに見せる本文は出どころのもの。decisions.json の text は信じない。
	for _, it := range items {
		it["text"] = sourceText(it.key(), inventory, historical)
		if r, ok := knownSignal(it.key(), signals, l.slug); ok && it.keyPart(2) == "signal" {
			it["text"], it["url"], it["untrusted"] = r.Title, r.URL, true
		}
	}
	hands, unsaid := repeatedHands(items, records)
	items = capIssues(items, maxIssues)
	data["items"] = toAny(items)
	// 起動する課題の依頼の文が名指すパスを、collect が取った commit で確かめる。事実の行は依頼書に載せ、--dry-run にも出す
	l.facts = l.briefFacts(items, collected.Commits, memoryPath)

	date := now.Format("2006-01-02")
	base := filepath.Join(l.dir, "library", "triage", date+"-"+id)
	for _, ext := range []string{".json", ".md"} {
		if _, err := os.Lstat(base + ext); err == nil {
			return fail("このトリアージは記録済み")
		}
	}
	// 手で済むかを書いていない項目は断らずに名指す（前の形の decisions.json を止めない）。dry-run でも当てるときでも出す
	if len(unsaid) > 0 && l.stderr != nil {
		fmt.Fprintf(l.stderr, "andon triage: 2 回続けて keep で、Chief of Staff の手で済むか（cos_hand）を書いていない項目が %d 件ある（済むものは、済ませるか課題に切る）: %s\n",
			len(unsaid), handKeys(unsaid))
	}
	if dry {
		// Chief of Staff が読む判定（判断の閉じと、課題を閉じる判定）を別の表で出す。判定はまだ要らない。
		out := obj{}
		for k, v := range data {
			out[k] = v
		}
		out["review"] = reviewTable(items, verdicts, writer(l))
		if len(hands)+len(unsaid) > 0 {
			out["cos_hands"] = handTable(slices.Concat(hands, unsaid))
		}
		if len(l.facts) > 0 {
			out["brief_facts"] = factTable(items, l.facts)
		}
		return writeJSON(stdout, out)
	}
	// 2 回続けて次回に回り、Chief of Staff が手を動かせば済む項目が残っていれば、全部を名指して、何も書かずに断る。
	if len(hands) > 0 {
		return fail("2 回続けて keep で、Chief of Staff の手で済む項目が %d 件残っている（済ませるか課題に切り、担当に close へ書き直させる）: %s", len(hands), handKeys(hands))
	}
	// 判定の要る close の全部に Chief of Staff の「閉じてよい」が無ければ、kanban にも記録の置き場にも手を入れずに断る。
	if err := checkVerdicts(items, verdicts, writer(l)); err != nil {
		return err
	}
	// 置いておく印を信じるのは Chief of Staff の端末が書いたときだけ。ほかの端末の印は黙って書かず、何も書かずに断る（ADR-0062 決めたこと 10）。
	// 束に足す手作業も、置いてある束が無ければ印を書いて作るので、同じ確かめを通る（ADR-0074 決めたこと 12 の細部）。
	if i := slices.IndexFunc(items, func(it item) bool { return it.decision() == "person" && it.mark().Later != "" }); i >= 0 {
		cos := ledgercli.At(l.root).ChiefOfStaff()
		if me := os.Getenv("HC_TERMINAL_ID"); cos == "" || me != cos {
			return fail("later で置いておく印を書くのは Chief of Staff の端末だけ（config.yaml の chief_of_staff: %q・HC_TERMINAL_ID: %q）: %s", cos, me, items[i].key())
		}
	}
	if i := slices.IndexFunc(items, func(it item) bool { return it.decision() == "person" && it.batch() != "" }); i >= 0 {
		cos := ledgercli.At(l.root).ChiefOfStaff()
		if me := os.Getenv("HC_TERMINAL_ID"); cos == "" || me != cos {
			return fail("batch で束に足すのは Chief of Staff の端末だけ（束を作るときに置いておく印を書く。config.yaml の chief_of_staff: %q・HC_TERMINAL_ID: %q）: %s", cos, me, items[i].key())
		}
	}

	return l.applyItems(id, date, base, data, items, past, memoryPath, stdout)
}

func (l *ledger) applyItems(id, date, base string, data obj, items []item, past map[string][]int, memoryPath map[string]string, stdout io.Writer) error {
	// 当てた決定を1つずつ記録する。途中で kanban の CLI が落ちても、どこまで当たったかが残り、黙って当て直されない。
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		return err
	}
	result := obj{}
	for k, v := range data {
		result[k] = v
	}
	// 前のトリアージが課題を閉じる途中で止まって残した印（閉じる課題の key と「不要」の行）。当てる前に読むので、この回の印は入らない
	stopped, err := l.closingMarks()
	if err != nil {
		return err
	}
	var done []item
	save := func() error {
		result["items"] = toAny(done)
		return os.WriteFile(base+".json", marshalJSON(result), 0o644)
	}
	if err := save(); err != nil {
		return err
	}
	for _, g := range applyGroups(items) {
		// 課題を足す決定（fix・bundle・person）は、足す前に「足している」印（adding）と印を残した時刻（adding_at）を記録に残す。kanban add が
		// 返ったあと記録の前で止まっても、andon issue start が印（タイトルと、Chief of Staff の端末が足した課題か。足した行が無ければ、
		// 課題が印より後に作られたか）からトリアージの課題と分かる（ledger.TriageMade。見るのは fix と bundle だけ）。
		// person も記録に key が残るので、課題を足したあとに止まっても、次の collect がその key を出し直さず、同じ key からオーナーの課題を
		// もう1つ足さない（手作業の person はタイトルの重なりも見ないので、出し直すと2つ目の課題になる）。足す前に止まった（落ちた・
		// プロセスが終わった）key は、依頼書の出どころにその key を持つ課題が無いので、collect が出し直す（personAdded）
		adding := g[0].decision() == "fix" || g[0].decision() == "bundle" || g[0].decision() == "person"
		if adding {
			at := time.Now().UTC().Format(time.RFC3339)
			for _, it := range g {
				it["adding"], it["adding_at"] = true, at
			}
			done = append(done, g...)
			if err := save(); err != nil {
				return err
			}
		}
		// 課題を閉じる決定は、報告に「不要」の行を足す前に、閉じる課題の key と足す行を印として残す。印は記録の外（closing/ の下の
		// 1件1ファイル）に置くので、記録の読み手（collect・ダイジェスト・andon issue start）は変わらず、collect は key を仕分け済みにしない。
		// 足したあと kanban done の前で止まると、課題は未担当の todo のまま残り、次の collect が同じ課題を出し直す。次の apply は、印の行が
		// もう出どころの課題の報告に在れば、足さずに kanban done だけを打つ（行が重ならない）。足す前に止まった印は、行が無いので足す
		closing := g[0].closesIssue()
		if closing {
			if err := l.writeClosingMark(id, date, g[0]); err != nil {
				return err
			}
		}
		newID, keys, err := l.applyGroup(id, date, g, past, stopped[g[0].keyPart(1)])
		if err != nil {
			return err
		}
		for _, it := range g {
			delete(it, "adding")
			delete(it, "adding_at")
			if newID != "" {
				it["created_issue"] = newID
			}
			if !adding {
				done = append(done, it)
			}
		}
		if err := save(); err != nil {
			return err
		}
		// 閉じ終えた課題の印は、この回のものも止まった回のものも消す（残すと、課題を開き直して別の理由で閉じたとき、古い行を理由に新しい行を足さない）
		if closing {
			if err := l.removeClosingMarks(id, date, stopped[g[0].keyPart(1)]); err != nil {
				return err
			}
		}
		// 予約キーは、足した課題を記録に残してから書く。ここで止まっても、andon issue start が記録から
		// トリアージの足した課題と分かり、無いキーを既定で書いて起動する（打ち直しは記録済みで断るので要らない）
		if len(keys) > 0 {
			if _, err := l.kanban("", append([]string{"set", newID}, keys...)...); err != nil {
				return err
			}
		}
		// 本文と理由を記録に残してから、仕分けの済んだ memory を消す（ADR-0020 決めたこと 5）。keep は残す。
		// 収集のあと書き換わったものは消さずに残し、理由を記録に書く（新しい中身は次のトリアージで拾う。A-0155）。
		kept := false
		for _, it := range g {
			if p := memoryPath[it.key()]; p != "" && it.decision() != "keep" {
				removed, err := removeMemory(p, it.key())
				if err != nil {
					return err
				}
				if !removed {
					it["memory_kept"] = memoryChanged
					kept = true
				}
			}
		}
		if kept {
			if err := save(); err != nil {
				return err
			}
		}
	}
	total, _ := result["total"].(int)
	unsorted, _ := result["unsorted"].(int)
	md := summary(l.slug, date, result["goal"], done, skippedKeys(data), total, unsorted)
	if err := os.WriteFile(base+".md", []byte(md), 0o644); err != nil {
		return err
	}
	_, err = io.WriteString(stdout, md)
	return err
}

const memoryChanged = "収集のあと書き換わったので消さずに残した（次のトリアージで拾い直す）"

// memoryLock は、apply が memory を読む前から当て終えるまで持つ鍵（memory の置き場の直下。.md でないので項目にならない）。
const memoryLock = ".triage.lock"

// afterInventory は、apply が今の memory を読んだ直後に呼ぶ。検査が差し替えて、ほかの apply をこの間に走らせる。
var afterInventory = func(*ledger) {}

// applyLock は、同じ kanban の apply が当てる間に持つ鍵（kanban のフォルダの直下。kanban の CLI の .lock と並ぶ）。
// 記録の置き場には置かない（断った apply が置き場を作らないため）。
const applyLock = ".triage-apply.lock"

// applyWaiting は、同じ kanban のほかの apply が鍵を持っていて待つときに呼ぶ（待つ間を作る検査だけが差し替える）。
var applyWaiting = func() {}

// lockApply は kanban のトリアージの鍵を取る。ほかが持っていれば1行知らせて、外れるまで待つ。
func lockApply(l *ledger) (func(), error) {
	path := filepath.Join(l.dir, applyLock)
	unlock, err := flock.TryLock(path)
	if !errors.Is(err, flock.ErrBusy) {
		return unlock, err
	}
	if l.stderr != nil {
		fmt.Fprintln(l.stderr, "andon triage: 同じ kanban のほかの andon triage apply が当て終えるのを待つ（同じ課題を両方が閉じないため）")
	}
	applyWaiting()
	return flock.Lock(path)
}

// memoryWaiting は、ほかの apply が memory の鍵を持っていて待つときに呼ぶ（待つ間を作る検査だけが差し替える）。
var memoryWaiting = func() {}

// lockMemory は memory の置き場の鍵を取る。ほかが持っていれば1行知らせて、外れるまで待つ。
func lockMemory(l *ledger) (func(), error) {
	path := filepath.Join(l.memory, memoryLock)
	unlock, err := flock.TryLock(path)
	if !errors.Is(err, flock.ErrBusy) {
		return unlock, err
	}
	if l.stderr != nil {
		fmt.Fprintln(l.stderr, "andon triage: ほかの andon triage apply が memory を当て終えるのを待つ（同じ memory を両方が当てないため）")
	}
	memoryWaiting()
	return flock.Lock(path)
}

// memorySkipped は、飛ばした memory の判定の key の一覧を出す見出し（記録の memory_skipped と要約）。
const memorySkipped = "ほかのトリアージが先に仕分けた memory"

// skipGoneMemory は、当てる判定と、飛ばす判定の key に分ける（ADR-0069 決めたこと 4）。飛ばすのは次の全部に当たる判定:
// key が kind: memory で、この collect（library/items.json）が出した項目で、その項目の file（置き場のファイルの名前）が今の置き場に無い。
// collect は前の記録が keep 以外にした key を出さないので、この kanban の記録にある key でも keep にしただけで、仕分けは済んでいない。
// 同じファイルが在れば（collect のあと書き換わった）、飛ばさずに残し、key の照らしで今までどおり何も書かずに止まる。
// file を持たない（前の collect の出力）・key の from と合わない・置き場の直下の memory のファイルの名前でない項目は、照らせないので飛ばさない。
// 置き場そのものが無ければ（place が false）、消えたのが仕分けのためと言えないので、何も飛ばさない。
func skipGoneMemory(items []item, inventory []Item, collected Collected, place bool) ([]item, []string) {
	if !place {
		return items, nil
	}
	file := map[string]string{} // collect が出した memory の key → ファイルの名前
	for _, it := range collected.Items {
		if it.Kind == "memory" {
			file[it.Key] = it.File
		}
	}
	present := map[string]bool{} // 今の置き場にある memory のファイルの名前
	for _, it := range inventory {
		if it.Kind == "memory" {
			present[filepath.Base(it.path)] = true
		}
	}
	var kept []item
	var skipped []string
	for _, it := range items {
		k := it.key()
		if f := file[k]; it.keyPart(2) == "memory" && memoryName(f) && memoryFrom(f) == it.keyPart(1) && !present[f] {
			skipped = append(skipped, k)
			continue
		}
		kept = append(kept, it)
	}
	return kept, skipped
}

// memoryName は、置き場の直下の memory のファイルの名前になりうるか（目録と、フォルダを指す名前を除く）。
func memoryName(f string) bool {
	return f != "" && f == filepath.Base(f) && strings.HasSuffix(f, ".md") && f != memoryIndex
}

// memoryPlace は memory の置き場がフォルダとして在るか。
func memoryPlace(dir string) bool {
	st, err := os.Stat(dir)
	return dir != "" && err == nil && st.IsDir()
}

func skippedKeys(data obj) []string {
	s, _ := data["memory_skipped"].([]string)
	return s
}

func toAny(items []item) []any {
	got := make([]any, len(items))
	for i, it := range items {
		got[i] = obj(it)
	}
	return got
}

func sourceText(key string, inventory []Item, historical []item) any {
	for _, it := range inventory {
		if it.Key == key {
			return it.Text
		}
	}
	for _, h := range historical {
		if h.key() == key {
			if t, ok := h["text"]; ok && t != nil && t != false {
				return t
			}
			return key
		}
	}
	return key
}

// collectedCounts は、担当が置いた items.json の項目の数（total）と、そのうち kept を持たない項目の数（unsorted）を返す（ADR-0071 決めたこと 12）。
// kept を持たない項目は、前までの記録で次回に回していない項目で、空きのトリアージを撃つ線（Unsorted）が数えるものと同じ。
func collectedCounts(c Collected) (total, unsorted int) {
	for _, it := range c.Items {
		if it.Kept == 0 {
			unsorted++
		}
	}
	return len(c.Items), unsorted
}

// 前の形（項目の配列）と、commits の無いもの・形の合わない commit は断る（照らせない判定を通さない）。
func readCollected(path string) (Collected, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Collected{}, fail("library/items.json が無い（andon triage collect > library/items.json で collect の出力を置く）")
	}
	var got Collected
	// items の欄の無いものも断る。数えられないものを 0 件と記録に書かない（ADR-0071 決めたこと 12）。項目が 0 件の collect は null を出すので、null は通す
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &got); err != nil || got.Commits == nil || json.Unmarshal(b, &keys) != nil || keys["items"] == nil {
		return Collected{}, fail("library/items.json を読めない（今の andon triage collect の出力のまま置く）")
	}
	for repo, c := range got.Commits {
		if repo == "" || !commitRe.MatchString(c) {
			return Collected{}, fail("library/items.json の commits が不正: %s", repo)
		}
	}
	return got, nil
}

// checkCommits は判定の commit（担当が見た commit）を、collect の出したものと照らす（ADR-0030 決めたこと 2）。
// repo のある課題から出た項目（今回の項目も、前回までの記録の key の見直しも）は、その課題の repo（kanban の値）について
// collect が出した commit と同じでなければならない。commit を持たない項目（repo の無い課題・memory・signal）には書かない。
func checkCommits(items []item, commits, repos map[string]string) error {
	for _, it := range items {
		want := ""
		if repo := repos[it.keyPart(1)]; carriesCommit(it.keyPart(2)) && repo != "" {
			if want = commits[repo]; want == "" {
				return fail("見た commit を照らせない: %s（collect の記録に %s の main が無い。collect からやり直す）", it.key(), repo)
			}
		}
		if it.str("commit") != want {
			return fail("見た commit が collect の出したもの（library/items.json の commits）と違うか無い: %s", it.key())
		}
	}
	return nil
}

// memory と signal の項目は出どころが課題ではないので、kanban show で照らさない。
// 閉じる課題に、答えられてまだ受け取られていない問いがあれば断る。閉じるとオーナーの答えを捨てることになる（ADR-0057 決めたこと 9）。
// 越えるのはここで読んだ番号だけで、読んだあとに置かれた問いは kanban done が断る。
func (l *ledger) preflight(id string, items []item) (map[string]string, map[string][]int, error) {
	var sources []string
	for _, it := range items {
		if k := it.keyPart(2); k == "memory" || k == "signal" { // 出どころは課題でなく memory のファイル・信号の記録
			continue
		}
		sources = append(sources, it.keyPart(1))
	}
	slices.Sort(sources)
	repos := map[string]string{}
	past := map[string][]int{}
	for _, src := range slices.Compact(sources) {
		if src == id {
			return nil, nil, fail("自分自身は仕分けできない")
		}
		out, err := l.kanban("", "show", src, "--json")
		if err != nil {
			return nil, nil, fail("出どころが無い: %s", src)
		}
		var show struct {
			Issue     ledgerIssue `json:"issue"`
			Questions []struct {
				N      int    `json:"n"`
				Status string `json:"status"`
			} `json:"questions"`
			Broken string `json:"questionsBroken"`
		}
		if err := json.Unmarshal([]byte(out), &show); err != nil {
			return nil, nil, fail("出どころを読めない: %s", src)
		}
		repos[src] = show.Issue.Repo
		closes := slices.ContainsFunc(items, func(it item) bool {
			return it.keyPart(1) == src && it.closesIssue()
		})
		if !closes {
			continue
		}
		if (show.Issue.Status != "todo" && show.Issue.Status != "queued") || show.Issue.Agent != "" {
			return nil, nil, fail("close の対象が未担当の todo/queued でない: %s", src)
		}
		if show.Broken != "" { // kanban done も読めずに断るので、当てる途中で止まらないよう先に断る
			return nil, nil, fail("close の対象 %s の問いを読めない: %s", src, show.Broken)
		}
		for _, q := range show.Questions {
			switch q.Status {
			case "answered":
				return nil, nil, fail("close の対象 %s に、答えられてまだ受け取られていない問い %s#%d がある（閉じると答えを捨てる。Chief of Staff が受け取ってから仕分け直す）", src, src, q.N)
			case "open":
				past[src] = append(past[src], q.N)
			}
		}
	}
	if err := l.checkOwnerTitles(items); err != nil {
		return nil, nil, err
	}
	return repos, past, nil
}

// checkOwnerTitles は、判断の person が足すオーナーの課題と同じタイトルの片付いていない課題が、問いを持つか問いを読めないかを見る。
// 持っていれば、andon issue ask --new と同じ関数は同じ問いを 2 つ足さないよう断るので、当てる途中で止まらないよう先に断る。
// 問いを持たない同じタイトルの課題は、その関数が足し直さずに問いを置くので通す。
func (l *ledger) checkOwnerTitles(items []item) error {
	titles := map[string]string{}
	for _, it := range items {
		if it.decision() == "person" && !it.handWork() {
			titles[it.str("question")+ownerSuffix] = it.key()
		}
	}
	if len(titles) == 0 {
		return nil
	}
	out, err := l.kanban("", "list", "--all", "--json")
	if err != nil {
		return fail("kanban を読めない")
	}
	var issues []ledgerIssue
	if err := json.Unmarshal([]byte(out), &issues); err != nil {
		return fail("kanban を読めない")
	}
	var lint []string
	for _, t := range issues {
		key, ok := titles[t.Title]
		if !ok || t.Status == "done" {
			continue
		}
		out, err := l.kanban("", "show", t.ID, "--json")
		if err != nil {
			return fail("課題を読めない: %s", t.ID)
		}
		var show struct {
			Questions []json.RawMessage `json:"questions"`
			Broken    string            `json:"questionsBroken"`
		}
		if err := json.Unmarshal([]byte(out), &show); err != nil {
			return fail("課題を読めない: %s", t.ID)
		}
		// 問いが読めないと questions は null になる。mapping でない要素があると、questions は読めた問いだけで、questionsBroken に
		// その要素が出る。どちらも問いが無いと読むと、その関数がこの課題に問いを置こうとして途中で止まる。
		if show.Broken != "" {
			return fail("同じ問いのオーナーの課題 %s の問いを読めない（%s。その課題の問いの置き場を直すか、question を変える）: %s", t.ID, show.Broken, key)
		}
		if len(show.Questions) > 0 {
			return fail("同じ問いのオーナーの課題 %s がもう問いを持っている（その課題を仕分けるか、question を変える）: %s", t.ID, key)
		}
		// 今の kanban show では、kanban lint が問いの要素に出す問題は、どれも上の questionsBroken か questions に現れるので、ここには
		// 届かない（TestCheckOwnerTitlesCoversLintEntryProblems）。届くのは、mapping でない要素を飛ばして questions を空で返し、
		// questionsBroken を出さない前のバージョンの kanban show と組んだときである。image/apply-main.sh は andon の置き場を
		// 入れ替えてから kanban を入れ替えるので、その間に新しい andon と前のバージョンの kanban が組む。その組でも、kanban ask が
		// 断る要素を問い 0 件と読まないよう、lint で見る。
		if lint == nil {
			if lint, err = l.lintProblems(); err != nil {
				return err
			}
		}
		if i := slices.IndexFunc(lint, func(p string) bool { return strings.HasPrefix(p, t.ID+": questions.yaml entry ") }); i >= 0 {
			return fail("同じ問いのオーナーの課題 %s の問いの要素を kanban ask が断る（%s。その課題の問いの置き場を直すか、question を変える）: %s", t.ID, lint[i], key)
		}
	}
	return nil
}

// lintProblems は kanban lint --json の problems を返す。lint は問題があると終了コード 1 で終わるので、出力が読めれば通す。
func (l *ledger) lintProblems() ([]string, error) {
	c := exec.Command(l.cli, "lint", "--json")
	c.Env = append(os.Environ(), "KANBAN_ROOT="+l.root)
	c.Stderr = os.Stderr
	out, _ := c.Output() //nolint:errcheck // 終了コード 1 でも出力を読む。読めなければ下で断る
	var v struct {
		Problems []string `json:"problems"`
	}
	if err := json.Unmarshal(out, &v); err != nil || v.Problems == nil {
		return nil, fail("kanban を読めない（kanban lint --json）")
	}
	return v.Problems, nil
}

// closeNote は、課題を閉じる決定が出どころの課題の報告に足す行。
func closeNote(id, date string, it item) string {
	return fmt.Sprintf("不要（%s・%s）: %s\n", id, date, it.str("reason"))
}

// closingDir は、課題を閉じる途中の印の置き場（記録の置き場の下のフォルダ。記録の読み手は置き場の直下の .json だけを読む）。
func closingDir(l *ledger) string { return filepath.Join(l.dir, "library", "triage", "closing") }

// closingMark は、課題を閉じる途中で止まったトリアージの印（置き場のファイルと、報告に足す「不要」の行）。
type closingMark struct {
	path, note string
}

func closingMarkPath(l *ledger, id, date string) string {
	return filepath.Join(closingDir(l), date+"-"+id+".json")
}

// writeClosingMark は、報告に「不要」の行を足す前に、閉じる課題の key と足す行を印に残す。
func (l *ledger) writeClosingMark(id, date string, it item) error {
	if err := os.MkdirAll(closingDir(l), 0o755); err != nil {
		return err
	}
	return os.WriteFile(closingMarkPath(l, id, date), marshalJSON(obj{"key": it.key(), "note": closeNote(id, date, it)}), 0o644)
}

// closingMarks は、置き場の印を出どころの課題の id ごとに返す。key でなく課題の id で引く（止まった回のあとで課題のタイトルが変わると、
// key も変わる）。置き場が無ければ印は無い。置き場か印を読めなければ、止まった回の行を照らせないので誤りを返す。
func (l *ledger) closingMarks() (map[string][]closingMark, error) {
	got := map[string][]closingMark{}
	ents, err := os.ReadDir(closingDir(l))
	if errors.Is(err, fs.ErrNotExist) {
		return got, nil
	} else if err != nil {
		return nil, fail("課題を閉じる途中の印の置き場を読めない: %v", err)
	}
	for _, e := range ents {
		p := filepath.Join(closingDir(l), e.Name())
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var v any
		b, err := os.ReadFile(p)
		if err == nil {
			v, err = decode(b)
		}
		o, ok := v.(obj)
		if err != nil || !ok || !e.Type().IsRegular() || !keyRe.MatchString(item(o).key()) || item(o).str("note") == "" {
			return nil, fail("課題を閉じる途中の印を読めない: %s", p)
		}
		src := item(o).keyPart(1)
		got[src] = append(got[src], closingMark{path: p, note: item(o).str("note")})
	}
	return got, nil
}

// removeClosingMarks は、課題を閉じ終えたあと、この回の印と、同じ課題について止まった回の印を消す。
func (l *ledger) removeClosingMarks(id, date string, stopped []closingMark) error {
	paths := []string{closingMarkPath(l, id, date)}
	for _, m := range stopped {
		paths = append(paths, m.path)
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fail("閉じ終えた課題の印を消せない: %s", p)
		}
	}
	return nil
}

// noted は、出どころの課題 src の報告に、止まった回が足した行（印 stopped の行）のどれかがもう在るか。kanban report --append は、報告が在れば
// 行の前に改行を足して末尾に足し、無ければ行だけを書く。報告が無ければ在らない。読めなければ、足したかを決められないので誤りを返す。
func (l *ledger) noted(src string, stopped []closingMark) (bool, error) {
	if len(stopped) == 0 {
		return false, nil
	}
	b, err := os.ReadFile(filepath.Join(l.dir, "issues", src, "report.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fail("課題 %s の報告を読めない（前のトリアージが閉じる途中で止まった「不要」の行を照らせない）", src)
	}
	body := string(b)
	return slices.ContainsFunc(stopped, func(m closingMark) bool {
		return strings.HasPrefix(body, m.note) || strings.Contains(body, "\n"+m.note)
	}), nil
}

func (l *ledger) applyGroup(id, date string, g []item, past map[string][]int, stopped []closingMark) (string, []string, error) {
	first := g[0]
	switch first.decision() {
	case "close":
		if first.closesIssue() {
			src := first.keyPart(1)
			already, err := l.noted(src, stopped)
			if err != nil {
				return "", nil, err
			}
			if !already {
				if _, err := l.kanban(closeNote(id, date, first), "report", src, "--append"); err != nil {
					return "", nil, err
				}
			}
			args := []string{"done", src}
			if ns := past[src]; len(ns) > 0 {
				refs := make([]string, len(ns))
				for i, n := range ns {
					refs[i] = fmt.Sprintf("%s#%d", src, n)
				}
				args = append(args, "--past", strings.Join(refs, ","))
			}
			if _, err := l.kanban("", args...); err != nil {
				return "", nil, err
			}
		}
	case "fix", "bundle":
		// 予約キーは呼び手が記録のあとに書く（打つのは Chief of Staff の端末なので、andon issue start と gate の履歴の照合が通る）。
		// 値は束の review と既定（ledger.DefaultSettings。merge は委譲に合わせる。ADR-0075 決めたこと 7）。依頼書の Settings はその写し
		profile := first.issueStr("profile")
		if groupReview(g) == "on" {
			l.tellReviewers()
		}
		merge := l.fixMerge
		if merge == "" {
			merge = "person"
		}
		keys := ledgercli.DefaultSettings(profile, groupReview(g), merge, l.reviewers)
		// 依頼書は andon issue create と同じに、repo が決定の記録の置き場を持てば「決定の記録:」の行を Settings の前に足す
		body, unread := ledgercli.DecisionsBrief(groupBody(g, l.facts), first.issueStr("repo"), profile)
		newID, err := l.kanban(body+"\n"+ledgercli.SettingsCopy(keys, profile, l.reviewers), "add", first.issueStr("title"), "--repo", first.issueStr("repo"), "--profile", profile, "--brief", "-")
		if err != nil {
			return "", nil, err
		}
		if unread != nil && l.stderr != nil {
			// 置き場を読めなければ、andon issue create と同じ理由の1行を、足した課題と写す先を添えて出し、足さずに続ける
			fmt.Fprintln(l.stderr, ledgercli.DecisionsUnread("andon triage", first.issueStr("repo"), "足した課題 "+newID+" の brief.md の ## Settings の前", unread))
		}
		return newID, keys, nil
	case "person":
		var newID string
		var err error
		if first.handWork() {
			newID, err = l.addHandWork(first)
		} else {
			newID, err = l.addDecision(first)
		}
		return newID, nil, err
	}
	return "", nil, nil
}

func groupReview(g []item) string {
	for _, it := range g {
		if it.issueStr("review") == "on" {
			return "on"
		}
	}
	return "off"
}

// personQuestion は判断の person から、オーナーの課題に置く問い（contract.md §5）を作る。出し手は apply を打つ Chief of Staff、
// 事実の先頭は出どころの key。種類を決めきれなかった項目は、そのことと理由を事実に 1 行足す（ADR-0057 決めたこと 9・10）。
func personQuestion(it item) *contract.Question {
	q := &contract.Question{Kind: it.str("kind"), Question: it.str("question"), Facts: []string{it.key()}, Reason: it.str("reason"), From: "chief-of-staff"}
	if it.unsure() {
		q.Facts = append(q.Facts, unsureFact+it.str("reason"))
	}
	for i, label := range it.options() {
		o := contract.Option{Label: label}
		if i == 0 {
			pick := true
			o.Pick = &pick
		}
		q.Options = append(q.Options, o)
	}
	return q
}

const unsureFact = "トリアージは種類を決めきれなかった: "

// addDecision は判断の person を、andon issue ask --new と同じ関数でオーナーの課題と問いにして置く（ADR-0057 決めたこと 7・9）。
// 置いておく項目は、同じ関数が印 later と later_until を問いの前に書く（ADR-0062 決めたこと 10）。
func (l *ledger) addDecision(it item) (string, error) {
	newID, _, err := ledgercli.At(l.root).NewOwnerQuestion(personQuestion(it), "", nil, it.mark())
	if err != nil && newID != "" {
		// トリアージの apply は打ち直せない（記録が先に置かれる）。残った課題は問いを持たないので、印 later があっても andon waiting list が判断に数えて灯す。
		return "", fail("%v（トリアージの apply は打ち直さず、andon issue ask %s - で問いを置く）", err, newID)
	}
	return newID, err
}

// addHandWork は手作業の person を、andon task create と同じ関数で、印 only_owner を持つオーナーの課題にするか、束に 1 行足す
// （ADR-0057 決めたこと 8・9、ADR-0074 決めたこと 11・12）。依頼書は決めたこと 12 の型で、出どころと出どころの鍵は項目の key。
// 束でない項目のタイトルは question のままで「（オーナーの判断待ち）」を付けない。置いておく項目は、同じ kanban set で印 later と
// later_until も書く（ADR-0062 決めたこと 10）。束の行は、同じ鍵の行が片付いていない束で開いていれば足さない（止まったあとの次のトリアージで重ならない）。
func (l *ledger) addHandWork(it item) (string, error) {
	w := it.taskWork()
	if err := w.Validate(); err != nil {
		return "", fail("手作業の person の形が違う（%v）: %s", err, it.key())
	}
	r, err := task.Create(ledgercli.At(l.root), w, time.Now(), false)
	if err == nil {
		return r.ID, nil
	}
	if w.Batch != "" || r.ID == "" {
		// 束の行は、足す途中で止まっても、次の collect が束の記録の鍵で照らし、足していない key だけを出し直す（personAdded）
		return "", err
	}
	// トリアージの apply は打ち直せない（記録が先に置かれる）。足した課題は who: person を持たないので、印は手で書き直す。
	args := []string{"set", r.ID, "who=person", "only_owner=" + w.OnlyOwner}
	if m := w.Mark; m.Later != "" {
		args = append(args, "later="+m.Later, "later_until="+m.Until)
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = shellArg(a)
	}
	return "", fail("%s（課題 %s は足した。トリアージの apply は打ち直さず、kanban %s を打ち直して who: person と印を書く）", visible(errors.Unwrap(err).Error()), r.ID, strings.Join(quoted, " "))
}

// shellArg は案内に出す command の引数を、そのまま貼って打てる形にする（空白や記号を含めば単引用符で包む）。
// 制御文字（CR など）を含めば、貼ると端末が Enter や改行に読むので、$'…' の中に \r・\xHH で書く。
func shellArg(s string) string {
	if strings.ContainsFunc(s, isControl) {
		var b strings.Builder
		b.WriteString("$'")
		for _, r := range s {
			switch {
			case r == '\\' || r == '\'':
				b.WriteString(`\` + string(r))
			case isControl(r):
				b.WriteString(controlEscape(r))
			default:
				b.WriteRune(r)
			}
		}
		return b.String() + "'"
	}
	if s != "" && !strings.ContainsAny(s, " '\"\\$`;&|<>()*?[]{}~#!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }

func controlEscape(r rune) string {
	switch r {
	case '\r':
		return `\r`
	case '\n':
		return `\n`
	case '\t':
		return `\t`
	}
	return fmt.Sprintf(`\x%02x`, r)
}

// visible は誤りの文の制御文字を \r・\xHH の形にする（値の CR を端末にそのまま出さない）。
func visible(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isControl(r) {
			b.WriteString(controlEscape(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// groupBrief は fix と bundle の依頼書を組む。束ねた項目は同じ brief を写していることが多いので、同じ brief は1回だけ書く。
// facts は依頼の文が名指すパスを確かめた事実の行（briefFacts）で、あれば守ることの下に、重ねずに置く。
// Settings は issue.yaml に書く予約キー（keys。key=value の並び）の人が読む写しで、andon issue create と同じに既定から変えた行に ★ を付ける
// （profile は課題のプロファイル、reviewers はプロジェクトのレビュアーの並びで、reviewer の既定を決める）。
func groupBrief(g []item, keys []string, profile string, reviewers []string, facts map[string][]string) string {
	return groupBody(g, facts) + "\n" + ledgercli.SettingsCopy(keys, profile, reviewers)
}

// groupBody は groupBrief の Settings より前の本文。
func groupBody(g []item, facts map[string][]string) string {
	var briefs, refs, lines []string
	recorded := false
	for _, it := range g {
		// 依頼から写した「決定の記録:」の行は、束の依頼ごとに残さず、本文の末尾（Settings の前）に1つだけ置く
		b, had := dropBriefLine(it.issueStr("brief"), ledgercli.DecisionsLine)
		recorded = recorded || had
		if !slices.Contains(briefs, b) {
			briefs = append(briefs, b)
		}
		refs = append(refs, it.key())
		for _, ln := range facts[it.key()] {
			if !slices.Contains(lines, ln) {
				lines = append(lines, ln)
			}
		}
	}
	checked := ""
	if len(lines) > 0 {
		checked = strings.Join(lines, "\n") + "\n"
	}
	body := "解決すべき問題:\n" + strings.Join(briefs, "\n\n") +
		"\nなぜ: トリアージ " + strings.Join(refs, ", ") +
		"\n完了条件: 上記の依頼を満たす。\n守ること: 依頼の範囲内で作業する。\n" + checked
	if recorded {
		body = ledgercli.WithBriefLine(body, ledgercli.DecisionsLine)
	}
	return body
}

// dropBriefLine は text から line と同じ行（ledgercli.SameBriefLine。箇条書きや字下げで写した行も）を除き、除いたかを返す。
func dropBriefLine(text, line string) (string, bool) {
	var kept []string
	had := false
	for _, ln := range strings.Split(text, "\n") {
		if ledgercli.SameBriefLine(ln, line) {
			had = true
			continue
		}
		kept = append(kept, ln)
	}
	return strings.Join(kept, "\n"), had
}

// factTable は --dry-run の出力の brief_facts。事実の行を持つ起動する項目を、判定の順に key と行の組で並べる。
func factTable(items []item, facts map[string][]string) []any {
	var got []any
	for _, it := range items {
		if lines, ok := facts[it.key()]; ok {
			got = append(got, obj{"key": it.key(), "facts": lines})
		}
	}
	return got
}

// orDefault は jq の `v // d`（null と false なら d）。
func orDefault(v any, d string) string {
	if v == nil || v == false {
		return d
	}
	return cell(v)
}

func cell(v any) string {
	s, ok := v.(string)
	if !ok {
		s = strings.TrimSpace(string(marshalJSON(v)))
	}
	s = strings.ReplaceAll(s, "|", "&#124;")
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

func row(cells ...any) string {
	parts := make([]string, len(cells))
	for i, c := range cells {
		parts[i] = cell(c)
	}
	return "| " + strings.Join(parts, " | ") + " |\n"
}

// summary は人が読む要約。数の行の末尾に、集めに出ていた項目の数（total）と未処理の数（unsorted）を出す（ADR-0071 決めたこと 12）。
func summary(slug, date string, goal any, items []item, skipped []string, total, unsorted int) string {
	count := func(f func(item) bool) int {
		n := 0
		for _, it := range items {
			if f(it) {
				n++
			}
		}
		return n
	}
	created := func(decisions ...string) int {
		seen := map[string]bool{}
		for _, it := range items {
			if slices.Contains(decisions, it.decision()) {
				seen[cell(it["created_issue"])] = true
			}
		}
		return len(seen)
	}
	is := func(d string) func(item) bool { return func(it item) bool { return it.decision() == d } }
	text := func(it item) any {
		if t, ok := it["text"]; ok && t != nil && t != false {
			if s, ok := t.(string); ok && it["untrusted"] == true {
				return signal.Untrusted(s)
			}
			return t
		}
		return it.key()
	}

	var b strings.Builder
	person := is("person")
	hand := func(it item) bool { return person(it) && it.handWork() }
	unsure := func(it item) bool { return person(it) && it.unsure() }
	// 種類を決めきれなかった判断が 3 件を超えたら、オーナーに回す線を見直す知らせを先頭に出す（ADR-0057 決めたこと 10）。
	if count(unsure) > 3 {
		b.WriteString("線引きを見直す\n")
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "# トリアージ %s %s（ゴール: %s）\n", slug, date, cell(goal))
	fmt.Fprintf(&b, "閉じた %d ・ 直す %d（うち束ね %d） ・ オーナーへ %d（判断 %d・手作業 %d・unsure %d） ・ 次回 %d ・ 読めない %d ・ 集めに出ていた %d ・ 未処理 %d\n",
		count(is("close")), created("fix", "bundle"), created("bundle"),
		count(person), count(person)-count(hand), count(hand), count(unsure), count(is("keep")),
		count(func(it item) bool { return it.keyPart(2) == "unreadable" }), total, unsorted)
	// 閉じたものは、Chief of Staff が読んだもの（判断の閉じと、課題を閉じる判定）を先に、根拠の閉じを後に出す（ADR-0030 決めたこと 5 の 5）。
	b.WriteString("\n## 閉じた（判断の閉じと課題の閉じ。Chief of Staff が読んだ）\n| 出どころ | 項目 | 閉じ方 | 理由 |\n|---|---|---|---|\n")
	for _, it := range items {
		if it.needsVerdict() {
			b.WriteString(row(it.key(), text(it), it["closing"], it["reason"]))
		}
	}
	b.WriteString("\n## 閉じた（根拠の閉じ）\n| 出どころ | 項目 | 閉じ方 | 理由 |\n|---|---|---|---|\n")
	for _, it := range items {
		if it.decision() == "close" && !it.needsVerdict() {
			b.WriteString(row(it.key(), text(it), orDefault(it["closing"], "なし"), it["reason"]))
		}
	}
	b.WriteString("\n## 直す（起動した課題）\n| 課題 | タイトル | 出どころ | Review |\n|---|---|---|---|\n")
	for _, it := range items {
		if d := it.decision(); d == "fix" || d == "bundle" {
			b.WriteString(row(it["created_issue"], it.issue()["title"], it.key(), it.issue()["review"]))
		}
	}
	b.WriteString("\n## オーナーへ（オーナーの課題）\n| 課題 | 問い | 種類 | 推奨案（手作業は理由） |\n|---|---|---|---|\n")
	for _, it := range items {
		switch {
		case hand(it):
			b.WriteString(row(it["created_issue"], it["question"], "手作業", it["only_owner"]))
		case person(it):
			kind, pick := it.str("kind"), ""
			if it.unsure() {
				kind += "（unsure）"
			}
			if o := it.options(); len(o) > 0 {
				pick = o[0]
			}
			b.WriteString(row(it["created_issue"], it["question"], kind, pick))
		}
	}
	b.WriteString("\n## 次回に回した（keep）\n| 出どころ | 項目 | 待つもの |\n|---|---|---|\n")
	for _, it := range items {
		if it.decision() == "keep" {
			b.WriteString(row(it.key(), text(it), it["reason"]))
		}
	}
	var overturned []item
	for _, it := range items {
		if it["overturned"] != nil {
			overturned = append(overturned, it)
		}
	}
	if len(overturned) > 0 {
		b.WriteString("\n## Chief of Staff が覆した close（担当が行き先を書き直した）\n| 出どころ | 項目 | 覆した close（閉じ方: 理由） | 書き直した行き先 |\n|---|---|---|---|\n")
		for _, it := range overturned {
			o, _ := it["overturned"].(obj)
			b.WriteString(row(it.key(), text(it), cell(o["closing"])+": "+cell(o["reason"]), it.decision()))
		}
	}
	var kept []string
	for _, it := range items {
		if it["memory_kept"] != nil {
			kept = append(kept, it.key())
		}
	}
	if len(kept) > 0 {
		b.WriteString("\n## 消さずに残した memory\n" + memoryChanged + ": " + strings.Join(kept, ", ") + "\n")
	}
	if len(skipped) > 0 {
		b.WriteString("\n## " + memorySkipped + "\n飛ばした（課題を足さず、閉じず、記録の項目にも入れない）: " + strings.Join(skipped, ", ") + "\n")
	}
	return b.String()
}
