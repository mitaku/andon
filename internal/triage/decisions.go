package triage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"andon/internal/fsglob"
	ledgercli "andon/internal/ledger"
	"andon/internal/signal"
	"andon/internal/task"
)

// obj は知らないキーもそのまま記録へ運ぶ。
type obj = map[string]any

func decode(b []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if d.More() {
		return nil, fail("JSON の後ろに余りがある")
	}
	return v, nil
}

type item obj

func (i item) str(k string) string { s, _ := i[k].(string); return s }
func (i item) key() string         { return i.str("key") }
func (i item) decision() string    { return i.str("decision") }

// keyPart は key を : で切った n 番目（1=出どころの id、2=kind）。
func (i item) keyPart(n int) string {
	p := strings.Split(i.key(), ":")
	if n < len(p) {
		return p[n]
	}
	return ""
}

func (i item) issue() obj { t, _ := i["issue"].(obj); return t }

func (i item) issueStr(k string) string { s, _ := i.issue()[k].(string); return s }

type record struct {
	path      string
	collected time.Time // その回の collect を打った時刻。読めなければゼロ
	items     []item
}

func (l *ledger) records() ([]record, error) {
	paths, err := fsglob.Glob(filepath.Join(l.dir, "library", "triage", "*.json"))
	if err != nil {
		return nil, fail("記録の置き場を一覧できない: %v", err)
	}
	var got []record
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fail("記録を読めない: %s", p)
		}
		v, err := decode(b)
		o, ok := v.(obj)
		if err != nil || !ok {
			return nil, fail("記録を読めない: %s", p)
		}
		raw, ok := o["items"].([]any)
		if !ok {
			return nil, fail("記録を読めない: %s", p)
		}
		r := record{path: p}
		// collected は担当が decisions.json に書いた文字列。時刻として読めない記録は、項目を伏せる理由にしない。
		if s, ok := o["collected"].(string); ok {
			if at, err := time.Parse(time.RFC3339, s); err == nil {
				r.collected = at
			}
		}
		for _, x := range raw {
			it, ok := x.(obj)
			if !ok {
				return nil, fail("記録を読めない: %s", p)
			}
			r.items = append(r.items, item(it))
		}
		got = append(got, r)
	}
	return got, nil
}

var (
	keyRe    = regexp.MustCompile(`^[a-z0-9_-]+:[A-Za-z0-9][A-Za-z0-9_-]*:(issue|person|next|waived|remember|agents|question|leftover|unreadable|memory|signal|gap):[a-f0-9]{40}$`)
	repoRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	tokenRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	commitRe = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

var (
	decisionNames = []string{"close", "fix", "bundle", "person", "keep"}
	// personKinds は person の判断の種類（灯りの 5 種。問いの JSON の kind から scope を除いたもの。ADR-0057 決めたこと 10）。
	personKinds = []string{"business", "users", "promise", "irreversible", "line"}
)

func nonempty(v any) bool {
	s, ok := v.(string)
	return ok && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsSpace(r) }) >= 0
}

// key は kanban の slug で始まらなければならない（ほかの kanban を指させない）。
func parseDecisions(b []byte, slug string) (obj, []item, bool) {
	v, err := decode(b)
	if err != nil {
		return nil, nil, false
	}
	data, ok := v.(obj)
	if !ok || !nonempty(data["goal"]) || !nonempty(data["collected"]) {
		return nil, nil, false
	}
	raw, ok := data["items"].([]any)
	if !ok {
		return nil, nil, false
	}
	items := make([]item, 0, len(raw))
	keys := map[string]bool{}
	bundleRepo := map[string]string{}
	for _, x := range raw {
		o, ok := x.(obj)
		if !ok {
			return nil, nil, false
		}
		it := item(o)
		k, ok := it["key"].(string)
		if !ok || keys[k] || !strings.HasPrefix(k, slug+":") || !keyRe.MatchString(k) {
			return nil, nil, false
		}
		keys[k] = true
		if !nonempty(it["reason"]) || strings.Contains(it.str("reason"), "\n") {
			return nil, nil, false
		}
		if c, present := it["commit"]; present && c != nil {
			if cs, ok := c.(string); !ok || !commitRe.MatchString(cs) {
				return nil, nil, false
			}
		}
		d, ok := it["decision"].(string)
		if !ok || !slices.Contains(decisionNames, d) {
			return nil, nil, false
		}
		switch d {
		case "fix", "bundle":
			t, ok := it["issue"].(obj)
			if !ok {
				return nil, nil, false
			}
			title, _ := t["title"].(string)
			repo, _ := t["repo"].(string)
			profile, _ := t["profile"].(string)
			review, _ := t["review"].(string)
			if !nonempty(t["title"]) || strings.HasPrefix(title, "-") || !repoRe.MatchString(repo) ||
				!tokenRe.MatchString(profile) || !nonempty(t["brief"]) || (review != "on" && review != "off") {
				return nil, nil, false
			}
			if d == "bundle" {
				if !nonempty(it["bundle"]) {
					return nil, nil, false
				}
				b := it.str("bundle")
				if r, seen := bundleRepo[b]; seen && r != repo {
					return nil, nil, false // 束ねるのは同じ repo だけ
				}
				bundleRepo[b] = repo
			}
		}
		items = append(items, it)
	}
	return data, items, true
}

func oneLine(v any) bool { return nonempty(v) && !strings.Contains(v.(string), "\n") }

// options の先頭が推奨案。形が違えば nil。
func (i item) options() []string {
	raw, ok := i["options"].([]any)
	if !ok {
		return nil
	}
	got := make([]string, 0, len(raw))
	for _, o := range raw {
		if !oneLine(o) {
			return nil
		}
		got = append(got, o.(string))
	}
	return got
}

// handWork は checkPersons を通ったあとに読む。
func (i item) handWork() bool { return i["only_owner"] != nil }

// mark は person の項目の置いておく印（ADR-0062 決めたこと 10）。later が false なら呼ぶ項目で、空の印を返す。
// checkPersons を通ったあとに読む。
func (i item) mark() ledgercli.Mark {
	s, _ := i["later"].(string)
	if s == "" {
		return ledgercli.Mark{}
	}
	return ledgercli.Mark{Later: s, Until: i.str("later_until")}
}

// unsure はトリアージが種類を決めきれなかった判断の person か（判定表の 10。ADR-0057 決めたこと 10）。
func (i item) unsure() bool { return i["unsure"] == true }

// checkPersons は person の項目が、判断（kind・question・options・reason）か手作業（only_owner・question・reason）の
// どちらか 1 つの形かを確かめる（ADR-0057 決めたこと 9）。どちらでもない項目があれば、kanban に手を入れる前に断る。
// 推奨案は options の先頭で、前の形の pick は受けない。unsure は判断にだけ付ける。
// 同じ question の判断を 2 つ置かない（あとの方は、同じタイトルのオーナーの課題が問いを持つので当てる途中で断られる）。
func checkPersons(items []item) error {
	questions := map[string]bool{}
	for _, it := range items {
		if it.decision() != "person" {
			continue
		}
		k := it.key()
		if !oneLine(it["question"]) || strings.HasPrefix(it.str("question"), "-") {
			return fail("person の question が 1 行でないか - で始まる: %s", k)
		}
		if _, ok := it["pick"]; ok {
			return fail("person に pick は使わない（推奨案は options の先頭に書く）: %s", k)
		}
		if u, ok := it["unsure"]; ok && u != nil {
			if _, isBool := u.(bool); !isBool {
				return fail("person の unsure は true か false: %s", k)
			}
		}
		kind, owner := it["kind"], it["only_owner"]
		if err := checkBatch(it, owner != nil); err != nil {
			return err
		}
		if it.batch() == "" {
			if err := checkLater(it); err != nil {
				return err
			}
			// 束でない手作業を置いておくなら、呼び戻す日が要る。日付の無い「置いておく」は束に足す（ADR-0074 決めたこと 13）
			if owner != nil && it.mark().Later != "" && it.str("later_until") == "" {
				return fail("束でない手作業の person を later で置いておくなら later_until が要る（日付の無い「置いておく」は batch で束に足す）: %s", k)
			}
		}
		switch {
		case kind != nil && owner != nil:
			return fail("person に kind と only_owner の両方がある（判断か手作業のどちらか 1 つ）: %s", k)
		case kind != nil:
			if ks, ok := kind.(string); !ok || !slices.Contains(personKinds, ks) {
				return fail("person の kind が %s でない: %s", strings.Join(personKinds, "・"), k)
			}
			if len(it.options()) < 2 {
				return fail("判断の person の options が 1 行の文字列 2 つ以上でない（先頭が推奨案）: %s", k)
			}
			if questions[it.str("question")] {
				return fail("判断の person の question が同じものが 2 つある（1 つにまとめる）: %s", k)
			}
			questions[it.str("question")] = true
		case owner != nil:
			if !oneLine(owner) {
				return fail("手作業の person の only_owner が 1 行でない: %s", k)
			}
			if it["options"] != nil || it.unsure() {
				return fail("手作業の person に options・unsure は付けない: %s", k)
			}
			// 当てるときと同じ形の確かめ（CR など）を当てる前にも通す。当てる途中で断ると、前の項目だけが当たり、記録済みで打ち直せない
			if err := it.taskWork().Validate(); err != nil {
				return fail("手作業の person の形が違う（%v）: %s", err, k)
			}
		default:
			return fail("person に kind も only_owner も無い（判断なら kind・options、手作業なら only_owner を書く）: %s", k)
		}
	}
	return nil
}

// taskWork は手作業の person を andon task create と同じ Work にする。出どころと出どころの鍵は項目の key。
func (i item) taskWork() task.Work {
	see, _ := i["see"].(bool)
	return task.Work{Text: i.str("question"), OnlyOwner: i.str("only_owner"), From: i.key(), Key: i.key(), Steps: i.str("steps"),
		Check: i.str("check"), Due: i.str("due"), See: see, Batch: i.batch(), Mark: i.mark()}
}

// batch は手作業の person の束の名前（無ければ空）。checkPersons を通ったあとに読む。
func (i item) batch() string { return i.str("batch") }

// handFields は手作業の person だけが持てる、束と依頼書の欄（ADR-0074 決めたこと 12）。see は束の行の「見る」。
var handFields = []string{"batch", "steps", "check", "due", "see"}

// checkBatch は手作業の欄（batch・steps・check・due・see）を確かめる。判断には付けない。束の行は置いてある束に足すので、
// later・later_until を付けない（束が置いておく）。see は束の行にだけ、bool で付ける。
func checkBatch(it item, hand bool) error {
	k := it.key()
	for _, f := range handFields {
		v, ok := it[f]
		if !ok || v == nil {
			continue
		}
		if !hand {
			return fail("person の %s は手作業（only_owner）にだけ付ける: %s", f, k)
		}
		if f == "see" {
			if _, isBool := v.(bool); !isBool {
				return fail("手作業の person の see は true か false: %s", k)
			}
			continue
		}
		if !oneLine(v) {
			return fail("手作業の person の %s が 1 行でない: %s", f, k)
		}
	}
	b, present := it["batch"]
	if !present || b == nil {
		if it["see"] == true {
			return fail("手作業の person の see は batch の行にだけ付ける: %s", k)
		}
		return nil
	}
	if !task.BatchRe.MatchString(it.batch()) {
		return fail("手作業の person の batch が英小文字と数字と - でない: %s", k)
	}
	for _, f := range []string{"later", "later_until"} {
		if _, ok := it[f]; ok {
			return fail("batch の手作業の person に %s は付けない（束が置いておく）: %s", f, k)
		}
	}
	return nil
}

// checkLater は person の項目が、呼ぶか置いておくかを言い切っているかを確かめる（ADR-0062 決めたこと 10）。
// later は置いておく理由の 1 行か、呼ぶことを言う false。later_until は later が理由のときだけ、YYYY-MM-DD で持てる。
func checkLater(it item) error {
	k := it.key()
	v, present := it["later"]
	switch {
	case !present:
		return fail("person に later が無い（置いておくなら理由の 1 行、呼ぶなら false を書く）: %s", k)
	case v == false:
		if u, ok := it["later_until"]; ok && u != nil {
			return fail("person の later_until は later が理由のときだけ付ける: %s", k)
		}
		return nil
	case !oneLine(v) || strings.Contains(v.(string), "\r"):
		return fail("person の later が理由の 1 行か false でない（true は使わない）: %s", k)
	case slices.Contains([]string{"true", "false", "null"}, strings.ToLower(strings.TrimSpace(v.(string)))):
		// 引用符で包んだ true・false・null を理由の 1 行として通すと、呼ぶつもりの判断が黙って置いてある行になる
		return fail("person の later が文字列の %q（呼ぶなら引用符の無い false、置いておくなら理由の 1 行を書く）: %s", v, k)
	}
	if u, ok := it["later_until"]; ok && u != nil {
		us, _ := u.(string)
		if _, err := time.Parse("2006-01-02", us); err != nil {
			return fail("person の later_until が YYYY-MM-DD でない: %s", k)
		}
	}
	return nil
}

// 閉じ方（decisions.json の close の closing。ADR-0030 決めたこと 5 の 1）。
// 根拠の閉じはどの種類の項目にも使える。判断の閉じは、使える項目の種類が決まっている。
var (
	evidenceClosings = []string{"done", "gone", "wiki", "delegated"}
	judgmentClosings = map[string][]string{
		"wont-happen":    {"waived"},     // 起きない: 見送りの項目だけ
		"one-off":        {"memory"},     // その場限り: auto memory だけ
		"not-applicable": {"memory"},     // 当てはまらない: auto memory だけ
		"read":           {"unreadable"}, // 読んだ: 拾うものなし: 読めない報告だけ
		// 1 件目: 根拠が 1 件の、Andon の skill とパッケージの直し（申告と、Next の行と memory。ADR-0061 決めたこと 8・ADR-0062 決めたこと 13）
		"first": {"gap", "memory", "next"},
		// remember（## Remember の行）は判断の閉じのどれにも入れない。collect が項目に出さない（ADR-0087 決めたこと 2）ので、
		// 判定が来るのは前の回の key の見直しだけで、根拠の閉じか close でない判定で受ける。
	}
)

func (i item) closing() string { return i.str("closing") }

// closesIssue は kanban の課題そのもの（担当の無い課題・オーナーの判断待ち）を閉じる判定か。
func (i item) closesIssue() bool {
	k := i.keyPart(2)
	return i.decision() == "close" && (k == "issue" || k == "person")
}

// judged は判断の閉じか（担当の判断だけで閉じる）。
func (i item) judged() bool {
	_, ok := judgmentClosings[i.closing()]
	return i.decision() == "close" && ok
}

// closesRemember は ## Remember の行の項目を閉じる判定か。判断の閉じは使えないので根拠の閉じで来るが、前は判断の閉じで
// Chief of Staff が 1 件ずつ読んでいたので、読む手を残す（ADR-0087 決めたこと 2）。
func (i item) closesRemember() bool { return i.decision() == "close" && i.keyPart(2) == "remember" }

// needsVerdict は Chief of Staff の判定が無ければ当てない close か（判断の閉じと、課題を閉じる判定と、Remember の行を閉じる判定。決めたこと 1・6）。
func (i item) needsVerdict() bool { return i.judged() || i.closesIssue() || i.closesRemember() }

// 欄の無い close・知らない値・組み合わせに合わない close を断る。close でない判定の closing は値だけ確かめる。
func checkClosings(items []item) error {
	for _, it := range items {
		c, present := it["closing"]
		if !present || c == nil {
			if it.decision() == "close" {
				return fail("close に閉じ方（closing）が無い: %s", it.key())
			}
			continue
		}
		cs, _ := c.(string)
		kinds, judged := judgmentClosings[cs]
		if !judged && !slices.Contains(evidenceClosings, cs) {
			return fail("閉じ方（closing）が不正: %s（%v か %v）", it.key(), evidenceClosings, judgmentNames())
		}
		if it.decision() == "close" && judged && !slices.Contains(kinds, it.keyPart(2)) {
			hint := ""
			if it.keyPart(2) == "remember" {
				hint = "。remember は根拠の閉じ（done など）で書き直す"
			}
			return fail("閉じ方 %s は %s の項目に使えない（使えるのは %s%s）: %s", cs, it.keyPart(2), strings.Join(kinds, "・"), hint, it.key())
		}
	}
	return nil
}

// cosHand は keep の項目が、Chief of Staff が手を動かせば済むものか。書いていなければ said が false（前の形の decisions.json）。
// checkHands を通ったあとに読む。
func (i item) cosHand() (hand, said bool) {
	hand, said = i["cos_hand"].(bool)
	return hand, said
}

// checkHands は cos_hand の形だけを確かめる。欄の無い項目は断らない（前の形で書いた進行中のトリアージを止めない）。
func checkHands(items []item) error {
	for _, it := range items {
		if v, ok := it["cos_hand"]; ok && v != nil {
			if _, isBool := v.(bool); !isBool {
				return fail("cos_hand は true か false: %s", it.key())
			}
		}
	}
	return nil
}

// waitFor は keep の項目が待つ相手の課題の id（wait_for。kanban の形に揃える）。書いていないか、id の形でなければ空。
func (i item) waitFor() string {
	if s := i.str("wait_for"); idRe.MatchString(s) {
		return ledgercli.CanonID(s)
	}
	return ""
}

// checkWaits は wait_for を確かめる。書いた項目は相手が動くまで集めに出ないので、伏せてはいけない項目に付いていれば断る。
// 相手の課題が kanban にあるかは見ない（無ければ collect が今までどおり時間で戻す）。
// checkHands を通ったあと、capIssues が fix を keep に落とす前に呼ぶ（落ちた直しが伏せられないように）。
func checkWaits(items []item) error {
	for _, it := range items {
		v, ok := it["wait_for"]
		if !ok || v == nil {
			continue
		}
		k := it.key()
		if hand, _ := it.cosHand(); hand {
			return fail("cos_hand が true の項目に wait_for は付けない（Chief of Staff の手で済むものを伏せない）: %s", k)
		}
		switch {
		case it.waitFor() == "":
			return fail("wait_for が課題の id 1 つでない: %s", k)
		case it.decision() != "keep":
			return fail("wait_for は keep にだけ付ける: %s", k)
		case waitingKind(it.keyPart(2)):
			return fail("種類が %s の項目に wait_for は付けない（7 日伏せる）: %s", it.keyPart(2), k)
		}
	}
	return nil
}

// repeatedKeep は、前の回も次回に回し、今回も担当が keep にした項目。kept は前の記録が keep にした回の数。
type repeatedKeep struct {
	item
	kept int
}

// repeatedHands は、2 回続けて keep の項目のうち、Chief of Staff の手で済むと書いたもの（hands）と、手で済むかを書いていないもの
// （unsaid）を返す。待つだけの項目（cos_hand が false）はどちらにも入らない。
// 種類が issue・person の項目は、もう kanban の課題なので数えない（起動の枠が空くまで apply を止めない）。起動の上限で keep に落ちた項目を数えないよう、
// capIssues の前の判定を渡す。
func repeatedHands(items []item, records []record) (hands, unsaid []repeatedKeep) {
	var keeps []item
	var counted []Item
	for _, it := range items {
		if k := it.keyPart(2); it.decision() == "keep" && k != "issue" && k != "person" {
			keeps = append(keeps, it)
			counted = append(counted, Item{Key: it.key()})
		}
	}
	for i, c := range withKept(counted, records) {
		if c.Kept == 0 {
			continue
		}
		r := repeatedKeep{item: keeps[i], kept: c.Kept}
		switch hand, said := r.cosHand(); {
		case !said:
			unsaid = append(unsaid, r)
		case hand:
			hands = append(hands, r)
		}
	}
	return hands, unsaid
}

// handTable は --dry-run の出力の cos_hands の行。cos_hand は書いていなければ null。Chief of Staff が 1 件ずつ読むので、信号の本文
// （外の人の文）は囲いに入れ、untrusted の印を付ける。記録から消えた信号は項目に印が無いので、key の種類でも見る。
func handTable(rs []repeatedKeep) []any {
	got := []any{}
	for _, r := range rs {
		row := obj{"key": r.key(), "from": r.keyPart(1), "text": r.item["text"], "reason": r.item["reason"],
			"kept": r.kept, "cos_hand": r.item["cos_hand"]}
		if r.item["untrusted"] == true || r.keyPart(2) == "signal" {
			row["text"], row["untrusted"] = signal.Untrusted(r.str("text")), true
		}
		got = append(got, row)
	}
	return got
}

func handKeys(rs []repeatedKeep) string {
	keys := make([]string, len(rs))
	for i, r := range rs {
		keys[i] = r.key()
	}
	return strings.Join(keys, "・")
}

func judgmentNames() []string {
	var got []string
	for k := range judgmentClosings {
		got = append(got, k)
	}
	slices.Sort(got)
	return got
}

// capIssues は起動する課題（fix と、bundle の束）を入力の順に max まで数え、超えたものを keep にする。
func capIssues(items []item, max int) []item {
	got := make([]item, 0, len(items))
	var groups []string
	for _, it := range items {
		d := it.decision()
		if d != "fix" && d != "bundle" {
			got = append(got, it)
			continue
		}
		g := "fix:" + it.key()
		if d == "bundle" {
			g = "bundle:" + it.str("bundle")
		}
		switch {
		case slices.Contains(groups, g):
			got = append(got, it)
		case len(groups) < max:
			groups = append(groups, g)
			got = append(got, it)
		default:
			c := item{}
			for k, v := range it {
				c[k] = v
			}
			c["decision"] = "keep"
			c["reason"] = "次回（起動する上限）: " + it.str("reason")
			got = append(got, c)
		}
	}
	return got
}

// applyGroups は kanban に当てる単位。bundle は名前ごとに1つ、ほかは1件ずつ。最初の1件の順に並べる。
func applyGroups(items []item) [][]item {
	var groups [][]item
	index := map[string]int{}
	for _, it := range items {
		if it.decision() == "bundle" {
			name := it.str("bundle")
			if i, ok := index[name]; ok {
				groups[i] = append(groups[i], it)
				continue
			}
			index[name] = len(groups)
		}
		groups = append(groups, []item{it})
	}
	return groups
}
