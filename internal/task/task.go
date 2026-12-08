// Package task は、オーナーの手作業を作る・束に行を足す・束を呼ぶ・束の行を済みにする（andon task。ADR-0074 決めたこと 11・12）。
// 手作業は、印 only_owner を持つオーナーの課題（who: person）である。束は、予約キー batch を持つ手作業で、置いておく行を 1 本にまとめる。
// 行の記録は束の課題の library/batch.jsonl に 1 行 1 件で足していき（docs/contract.md §31）、束の依頼書は記録から作り直す。
// andon triage apply の手作業も、ここの Create を通る。
package task

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"andon/internal/contract"
	"andon/internal/flock"
	"andon/internal/ledger"
)

// Rebuild は package が決める束の名前の 1 つ（次にセルを作り直したあと）。ほかの名前はプロジェクトが決めてよい。
const Rebuild = "rebuild"

// BatchRe は束の名前の形（英小文字と数字と -）。
var BatchRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// RecordFile は束の記録の置き場（束の課題の library/ の下）。
const RecordFile = "batch.jsonl"

// lockFile は、手作業を作る・束を書き換える間に持つ鍵（kanban のフォルダの直下。kanban の CLI の .lock と並ぶ）。
// 2 つの andon task create --batch が同時に置いてある束を探して、どちらも作ると、置いてある束が 2 本になる。
const lockFile = ".task.lock"

// Work は手作業 1 つ（andon task create の引数・トリアージの手作業の person）。
type Work struct {
	Text      string      // してほしいこと（1 行）。束でない手作業のタイトルにもなる
	OnlyOwner string      // オーナーにしかできない理由（1 行）
	From      string      // 出どころ（課題・PR・トリアージの key など。1 行）
	Key       string      // 出どころの鍵（束の行を 2 度足さない。省くと key() の既定）
	Steps     string      // 手順の正（operate.md の節・検証の地図の手作業の項・ADR の受け入れ条件）
	Check     string      // 済んだかの確かめ（読むだけの command と、済んだと読む出力。見えなければ「無し」）
	Due       string      // 期限の目安
	See       bool        // 束の行で「見る」（偽なら「する」）
	Batch     string      // 束の名前。空なら束でない手作業
	Mark      ledger.Mark // 束でない手作業の置いておく印（Later が空なら呼ぶ）
}

// oneLine は空でない 1 行か（トリアージの decisions.json の 1 行と同じく、改行だけを見る）。
func oneLine(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.Contains(s, "\n")
}

func optLine(s string) bool { return s == "" || oneLine(s) }

// Validate は Work の形を確かめる（kanban に手を入れる前）。束でない手作業は、置いておくなら呼び戻す日が要る（ADR-0074 決めたこと 13）。
func (w Work) Validate() error {
	switch {
	case !oneLine(w.Text):
		return errors.New("してほしいことは空でない 1 行にする")
	case strings.HasPrefix(w.Text, "-"):
		return errors.New("してほしいことを - で始めない（タイトルになる）")
	case !oneLine(w.OnlyOwner):
		return errors.New("オーナーにしかできない理由（--only-owner）は空でない 1 行にする")
	case !optLine(w.From) || !optLine(w.Key) || !optLine(w.Steps) || !optLine(w.Check) || !optLine(w.Due):
		return errors.New("出どころ・出どころの鍵・手順の正・確かめ・期限の目安は 1 行にする")
	}
	if w.Batch != "" {
		if !BatchRe.MatchString(w.Batch) {
			return fmt.Errorf("束の名前は英小文字と数字と - にする: %q", w.Batch)
		}
		if w.Mark.Later != "" || w.Mark.Until != "" {
			return errors.New("束の行に置いておく印は付けない（束が置いておく）")
		}
		// 束の行は記録（schema/batch.schema.json の line）に書くので、CR も断る。依頼書を書いてから記録で断られると、依頼書だけが進む
		for _, v := range []string{w.Text, w.OnlyOwner, w.From, w.Key, w.Steps, w.Check, w.Due} {
			if strings.ContainsRune(v, '\r') {
				return errors.New("束の行の文字列に CR を入れない（記録の 1 行に書けない）")
			}
		}
		return nil
	}
	if w.See {
		return errors.New("「見る」は束の行にだけ付ける")
	}
	if w.Mark.Later == "" && w.Mark.Until != "" {
		return errors.New("呼び戻す日は置いておくときだけ付ける")
	}
	if w.Mark.Later != "" {
		if !oneLine(w.Mark.Later) {
			return errors.New("置いておく理由は空でない 1 行にする")
		}
		if w.Mark.Until == "" {
			return errors.New("束でない手作業を置いておくなら、呼び戻す日（YYYY-MM-DD）が要る。日付の無い「置いておく」は束に足す")
		}
		if _, err := time.Parse("2006-01-02", w.Mark.Until); err != nil {
			return fmt.Errorf("呼び戻す日は YYYY-MM-DD にする: %q", w.Mark.Until)
		}
	}
	return nil
}

// key は行を 2 度足さないための鍵。省けば、出どころがあれば「<出どころ>: <してほしいこと>」、無ければしてほしいことの文
// （出どころの違う同じ文の手作業を 1 行にまとめない）。
func (w Work) key() string {
	switch {
	case w.Key != "":
		return w.Key
	case w.From != "":
		return w.From + ": " + w.Text
	}
	return w.Text
}

// WritesMark は、Chief of Staff の端末でなければ打てない手作業か（置いておく印を書く。ADR-0074 決めたこと 12 の細部）。
// 束の行は、置いてある束が無ければ印を書いて作るので、いつも数える。
func (w Work) WritesMark() bool { return w.Batch != "" || w.Mark.Later != "" }

// Result は Create の結果。
type Result struct {
	ID    string // 足した課題か、行を足した束
	N     int    // 束の行の番号（束でなければ 0）
	Added bool   // 新しく足したか（偽なら、同じ鍵の行か同じ手作業がもうあった）
	Made  bool   // 束を新しく作ったか
}

// Brief は束でない手作業の依頼書（決めたこと 12 の型の順）。
func Brief(w Work) string {
	var b strings.Builder
	fmt.Fprintf(&b, "してほしいこと: %s\n", w.Text)
	fmt.Fprintf(&b, "オーナーにしかできない理由: %s\n", w.OnlyOwner)
	fmt.Fprintf(&b, "出どころ: %s\n", orNone(w.From))
	if w.Key != "" && w.Key != w.From {
		fmt.Fprintf(&b, "出どころの鍵: %s\n", w.Key)
	}
	fmt.Fprintf(&b, "期限の目安: %s\n", orNone(w.Due))
	fmt.Fprintf(&b, "手順の正: %s\n", orNone(w.Steps))
	fmt.Fprintf(&b, "済んだかの確かめ: %s\n", orNone(w.Check))
	b.WriteString("済んだら Chief of Staff に言う。\n")
	return b.String()
}

// orNone は空の欄を「無し」と書く。
func orNone(s string) string {
	if s == "" {
		return "無し"
	}
	return s
}

// Lock は kanban の手作業の鍵を取る（外れるまで待つ）。
func Lock(l *ledger.Ledger) (func(), error) {
	unlock, err := flock.Lock(filepath.Join(l.Dir, lockFile))
	if err != nil {
		return nil, fmt.Errorf("手作業の鍵を取れない: %v", err)
	}
	return unlock, nil
}

// Create は手作業を 1 つ作るか、束に 1 行足す。呼ぶ側が w.Validate と、印を書く手作業の端末の確かめを済ませておく。
// resume が真なら、束でない手作業は、同じタイトルの片付いていない課題があれば足し直さない（打ち直し）。トリアージの apply は
// 打ち直さない（記録で止まった所が分かる）ので偽で呼ぶ。
func Create(l *ledger.Ledger, w Work, now time.Time, resume bool) (Result, error) {
	unlock, err := Lock(l)
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	if w.Batch != "" {
		return addRow(l, w, now)
	}
	return addTask(l, w, resume)
}

// addTask は束でない手作業を足す: kanban add のあと、1 つの kanban set で who・only_owner と印を書く。
// resume なら、同じタイトルで依頼書もこの手作業の型と同じ、束でない片付いていない課題が who: person を持たなければ（add のあと set の前に止まった回）、その課題に
// set だけを打ち、持っていれば（でき上がった回）、何も書かずにその課題を返す。
func addTask(l *ledger.Ledger, w Work, resume bool) (Result, error) {
	var id string
	if resume {
		issues, err := l.List()
		if err != nil {
			return Result{}, err
		}
		brief := Brief(w)
		for _, t := range issues {
			if t.Str("title") != w.Text || t.Str("status") == "done" || t.Str("batch") != "" {
				continue
			}
			// 同じタイトルでも、依頼書がこの手作業の型でない課題（担当の課題・判断の課題）は、打ち直しの相手にしない
			if old, err := os.ReadFile(filepath.Join(l.Dir, "issues", t.Str("id"), "brief.md")); err != nil || string(old) != brief {
				continue
			}
			if t.Str("who") == "person" && t.Str("only_owner") != "" {
				return Result{ID: t.Str("id")}, nil
			}
			id = t.Str("id")
			break
		}
	}
	if id == "" {
		out, err := l.Run(Brief(w), "add", "--brief", "-", "--", w.Text)
		if err != nil {
			return Result{}, err
		}
		id = out
	}
	args := []string{"set", id, "who=person", "only_owner=" + w.OnlyOwner}
	if w.Mark.Later != "" {
		args = append(args, "later="+w.Mark.Later, "later_until="+w.Mark.Until)
	}
	if _, err := l.Run("", args...); err != nil {
		return Result{ID: id}, fmt.Errorf("課題 %s を足したが who: person と印を書けなかった（%w）", id, err)
	}
	return Result{ID: id, Added: true}, nil
}

// Title は束の課題のタイトル。
func Title(batch string) string { return "まとめて行う手作業（" + batch + "）" }

// batchOnlyOwner は束の課題の印 only_owner（行ごとの理由は依頼書と記録にある）。
const batchOnlyOwner = "束の行はどれもオーナーにしかできない（行ごとの理由は依頼書）"

// laterReason は束を置いておく理由（印 later）。rebuild はセルを作り直したあとに呼ぶ（ADR-0074 決めたこと 13）。
func laterReason(batch string) string {
	if batch == Rebuild {
		return "セルを作り直したあとにまとめて行う"
	}
	return "束 " + batch + " を呼ぶ時にまとめて行う"
}

// placed は、名前 batch の置いてある束（印 later を持つ片付いていない束）を返す。足す途中で止まった束（同じタイトルで片付いて
// いない、batch を持たない課題。kanban add のあと set の前に止まった回）も返し、half を真にする。置いてある束が 2 本あれば誤り。
// except の課題は数えない（呼んでいる束）。
func placed(issues []ledger.Issue, batch, except string) (id string, half bool, err error) {
	var got []string
	for _, t := range issues {
		if t.Str("status") == "done" || t.Str("id") == except {
			continue
		}
		switch {
		case t.Str("batch") == batch && t.Str("later") != "":
			got = append(got, t.Str("id"))
		case t.Str("batch") == "" && t.Str("title") == Title(batch) && t.Str("who") == "":
			if id == "" && len(got) == 0 {
				id, half = t.Str("id"), true
			}
		}
	}
	switch len(got) {
	case 0:
		return id, half, nil
	case 1:
		return got[0], false, nil
	}
	return "", false, fmt.Errorf("束 %s の置いてある束が 2 本以上ある（%s）。1 本を残し、ほかを呼ぶか閉じる", batch, strings.Join(got, "・"))
}

// ensurePlaced は置いてある束を返し、無ければ作る（kanban add のあと 1 つの kanban set で who・only_owner・batch・印を書く）。
func ensurePlaced(l *ledger.Ledger, batch, except string) (string, bool, error) {
	issues, err := l.List()
	if err != nil {
		return "", false, err
	}
	id, half, err := placed(issues, batch, except)
	if err != nil {
		return "", false, err
	}
	if id != "" && !half {
		return id, false, nil
	}
	if id == "" {
		if id, err = l.Run(render(batch, nil), "add", "--brief", "-", "--", Title(batch)); err != nil {
			return "", false, err
		}
	}
	if _, err := l.Run("", "set", id, "who=person", "only_owner="+batchOnlyOwner, "batch="+batch, "later="+laterReason(batch)); err != nil {
		return id, true, fmt.Errorf("束 %s を足したが印を書けなかった（%v）。同じ command を打ち直すと続きから書く", id, err)
	}
	return id, true, nil
}

// addRow は、置いてある束に行を 1 つ足す（無ければ作る）。同じ鍵の行が片付いていない束で開いていれば足さず、依頼書だけを記録から作り直す。
// 依頼書は行を記録に足す前に、足したあとの記録から書く。依頼書のあと記録の前に止まっても、記録に鍵が無いので、打ち直し（トリアージなら
// 次の collect が key を出し直す）が同じ番号で行を足し、依頼書と揃う。記録に足したあと依頼書の前に止まる順は作らない（トリアージの
// 次の collect は、記録に鍵のある行を出し直さないので、依頼書が古いまま残る）。
func addRow(l *ledger.Ledger, w Work, now time.Time) (Result, error) {
	issues, err := l.List()
	if err != nil {
		return Result{}, err
	}
	if id, n, err := findKey(l, issues, w.key()); err != nil {
		return Result{}, err
	} else if id != "" {
		return Result{ID: id, N: n}, rewrite(l, id)
	}
	id, made, err := ensurePlaced(l, w.Batch, "")
	if err != nil {
		return Result{ID: id}, err
	}
	rows, err := Read(l, id)
	if err != nil {
		return Result{ID: id}, err
	}
	r := Row{Event: "add", N: next(rows), At: now.UTC().Format(time.RFC3339), Do: "do", Text: w.Text, OnlyOwner: w.OnlyOwner,
		From: w.From, Key: w.key(), Steps: w.Steps, Check: w.Check, Due: w.Due}
	if w.See {
		r.Do = "see"
	}
	if err := writeBrief(l, id, w.Batch, append(rows, r)); err != nil {
		return Result{ID: id}, err
	}
	if err := appendRow(l, id, r); err != nil {
		return Result{ID: id}, err
	}
	return Result{ID: id, N: r.N, Added: true, Made: made}, nil
}

// findKey は、鍵 key の開いている行を持つ片付いていない束を探す。持ち越した行は先の束で数える。
func findKey(l *ledger.Ledger, issues []ledger.Issue, key string) (string, int, error) {
	for _, t := range issues {
		if t.Str("batch") == "" || t.Str("status") == "done" {
			continue
		}
		rows, err := Read(l, t.Str("id"))
		if err != nil {
			return "", 0, err
		}
		// 開いている行だけを見る。済んだ行と片付いた束の行は、同じ手作業がまた要ることを止めない
		for _, line := range Lines(rows) {
			if line.Key == key && line.State == "open" {
				return t.Str("id"), line.N, nil
			}
		}
	}
	return "", 0, nil
}

// Row は束の記録の 1 行（docs/contract.md §31。schema/batch.schema.json）。
type Row struct {
	Event       string `json:"event"` // add・carry・close
	N           int    `json:"n"`
	At          string `json:"at"`
	Do          string `json:"do,omitempty"` // add: do（する）・see（見る）
	Text        string `json:"text,omitempty"`
	OnlyOwner   string `json:"only_owner,omitempty"`
	From        string `json:"from,omitempty"`
	Key         string `json:"key,omitempty"`
	Steps       string `json:"steps,omitempty"`
	Check       string `json:"check,omitempty"`
	Due         string `json:"due,omitempty"`
	CarriedFrom string `json:"carried_from,omitempty"` // add: 持ち越してきた元の行（<id>#<n>）
	To          string `json:"to,omitempty"`           // carry: 持ち越した先の束
	Result      string `json:"result,omitempty"`       // close: ok（よかった）・bad（おかしかった）
}

// RecordPath は束の記録の置き場。
func RecordPath(l *ledger.Ledger, id string) string {
	return filepath.Join(l.Library(id), RecordFile)
}

// Read は束の記録を読む。無ければ空。読めない行があれば誤り（行を飛ばすと、足した行を足していないと読んで重ねる）。
// 課題のフォルダ・library・記録のどれかが symlink か、記録が通常のファイルでなければ読まずに誤り（kanban の外を読まない）。
func Read(l *ledger.Ledger, id string) ([]Row, error) {
	f, err := ledger.OpenLibraryFile(l.Dir, id, RecordFile, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("束 %s の記録を読めない: %v", id, err)
	}
	defer f.Close() //nolint:errcheck // 読むだけのファイルで、閉じる誤りに打つ手が無い
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("束 %s の記録を読めない: %v", id, err)
	}
	return Parse(b, id)
}

// Parse は束の記録の中身を読む。末尾の改行の無い行（足す途中で止まった行）は、形が合えば読む。
func Parse(b []byte, id string) ([]Row, error) {
	var rows []Row
	s := bufio.NewScanner(bytes.NewReader(b))
	s.Buffer(make([]byte, 64<<10), ledger.MaxLine)
	for i := 1; s.Scan(); i++ {
		line := s.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if err := contract.SchemaBatch.Check(line); err != nil {
			return nil, fmt.Errorf("束 %s の記録の %d 行目が形に合わない: %v", id, i, err)
		}
		var r Row
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, fmt.Errorf("束 %s の記録の %d 行目を読めない: %v", id, i, err)
		}
		rows = append(rows, r)
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("束 %s の記録を読めない: %v", id, err)
	}
	return rows, nil
}

// appendRow は記録に 1 行足す（書く前に schema と照らす）。前の行が改行で終わっていなければ（足す途中で止まった回）、改行を足してから書く。
// 書くのは ledger.OpenLibraryFile で開いた記録だけで、課題のフォルダ・library・記録のどれかが symlink なら書かずに誤り
// （kanban の外に書かない）。
func appendRow(l *ledger.Ledger, id string, r Row) error {
	b, err := contract.EncodeLine(contract.SchemaBatch, r)
	if err != nil {
		return err
	}
	f, err := ledger.OpenLibraryFile(l.Dir, id, RecordFile, true)
	if err != nil {
		return fmt.Errorf("束 %s の記録に書けない: %v", id, err)
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close() //nolint:errcheck // 先の失敗を返す
		return err
	}
	if fi.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, fi.Size()-1); err != nil {
			f.Close() //nolint:errcheck // 先の失敗を返す
			return err
		}
		if last[0] != '\n' {
			b = append([]byte("\n"), b...)
		}
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close() //nolint:errcheck // 先の失敗を返す
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close() //nolint:errcheck // 先の失敗を返す
		return err
	}
	return f.Close()
}

func next(rows []Row) int {
	n := 0
	for _, r := range rows {
		if r.Event == "add" && r.N > n {
			n = r.N
		}
	}
	return n + 1
}

// Line は束の行の今（足した行と、そのあとの持ち越し・済み）。
type Line struct {
	Row          // 足した行
	State string // open（開いている）・carried（持ち越した）・ok・bad（済んだ）
	To    string // 持ち越した先
}

// Lines は記録を行ごとの今にする（番号の順）。
func Lines(rows []Row) []Line {
	var got []Line
	at := map[int]int{}
	for _, r := range rows {
		switch r.Event {
		case "add":
			if _, ok := at[r.N]; ok {
				continue
			}
			at[r.N] = len(got)
			got = append(got, Line{Row: r, State: "open"})
		case "carry":
			if i, ok := at[r.N]; ok && got[i].State == "open" {
				got[i].State, got[i].To = "carried", r.To
			}
		case "close":
			if i, ok := at[r.N]; ok && got[i].State == "open" {
				got[i].State = r.Result
			}
		}
	}
	slices.SortFunc(got, func(a, b Line) int { return a.N - b.N })
	return got
}

// Open は開いている行の数。
func Open(lines []Line) int {
	n := 0
	for _, x := range lines {
		if x.State == "open" {
			n++
		}
	}
	return n
}

// render は束の依頼書（開いている行だけを番号つきで並べる。ADR-0074 決めたこと 11）。
func render(batch string, lines []Line) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", Title(batch))
	fmt.Fprintf(&b, "置いておく手作業をまとめた束（%s）。行の正は library/%s で、この依頼書は andon task が記録から作り直す。\n\n", laterReason(batch), RecordFile)
	b.WriteString("開いている行:\n")
	open := 0
	for _, x := range lines {
		if x.State != "open" {
			continue
		}
		open++
		do := "する"
		if x.Do == "see" {
			do = "見る"
		}
		fmt.Fprintf(&b, "%d. [%s] %s\n", x.N, do, x.Text)
		fmt.Fprintf(&b, "   オーナーにしかできない理由: %s\n", x.OnlyOwner)
		fmt.Fprintf(&b, "   出どころ: %s\n", orNone(x.From))
		fmt.Fprintf(&b, "   期限の目安: %s\n", orNone(x.Due))
		fmt.Fprintf(&b, "   手順の正: %s\n", orNone(x.Steps))
		fmt.Fprintf(&b, "   済んだかの確かめ: %s\n", orNone(x.Check))
	}
	if open == 0 {
		b.WriteString("無し\n")
	}
	b.WriteString("\n済んだら Chief of Staff に、済んだ行とおかしかった行を番号で言う。\n")
	return b.String()
}

// rewrite は束の依頼書を記録から作り直す（kanban brief）。中身が同じなら書かない（履歴に行を足さない）。
func rewrite(l *ledger.Ledger, id string) error {
	t, err := l.Show(id)
	if err != nil {
		return err
	}
	rows, err := Read(l, id)
	if err != nil {
		return err
	}
	return writeBrief(l, id, t.Str("batch"), rows)
}

// writeBrief は束の依頼書を記録 rows から書く（kanban brief）。中身が同じなら書かない（履歴に行を足さない）。
func writeBrief(l *ledger.Ledger, id, batch string, rows []Row) error {
	body := render(batch, Lines(rows))
	if old, err := os.ReadFile(filepath.Join(l.Dir, "issues", id, "brief.md")); err == nil && string(old) == body {
		return nil
	}
	if _, err := l.Run(body, "brief", id); err != nil {
		return fmt.Errorf("束 %s の依頼書を書き直せなかった（%v）。同じ command を打ち直すと書き直す", id, err)
	}
	return nil
}

// batchOf は束の課題を読み、名前を返す（束でなければ誤り）。
func batchOf(l *ledger.Ledger, id string) (ledger.Issue, error) {
	t, err := l.Show(id)
	if err != nil {
		return nil, err
	}
	if t.Str("batch") == "" {
		return nil, fmt.Errorf("課題 %s は束でない（予約キー batch が無い）", id)
	}
	if t.Str("status") == "done" {
		return nil, fmt.Errorf("束 %s はもう片付いている", id)
	}
	return t, nil
}

// Numbers は「1,2,3」を番号の並びにする（重ねない）。
func Numbers(s string) ([]int, error) {
	var got []int
	for _, p := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 {
			return nil, fmt.Errorf("行の番号は 1 以上の数をコンマで並べる: %q", s)
		}
		if !slices.Contains(got, n) {
			got = append(got, n)
		}
	}
	return got, nil
}

// Call は束の置いておく印を外して呼ぶ行にし、carry の行を置いてある束へ持ち越す（足した日時と出どころの鍵は変えない）。
// 順は、印を外す → 置いてある束を探すか作る → 持ち越す行を先の束に足す → 元の束に持ち越しを記録する → 依頼書を作り直す。
// どこで止まっても打ち直せば揃う（呼んである束も打ち直せる。持ち越し済みの行は飛ばす）。持ち越した先の束を返す（無ければ空）。
func Call(l *ledger.Ledger, id string, carry []int, now time.Time) (string, error) {
	unlock, err := Lock(l)
	if err != nil {
		return "", err
	}
	defer unlock()
	t, err := batchOf(l, id)
	if err != nil {
		return "", err
	}
	rows, err := Read(l, id)
	if err != nil {
		return "", err
	}
	lines := Lines(rows)
	var moving []Line
	var done []string
	for _, n := range carry {
		i := slices.IndexFunc(lines, func(x Line) bool { return x.N == n })
		switch {
		case i < 0:
			return "", fmt.Errorf("束 %s に行 %d が無い", id, n)
		case lines[i].State == "carried":
			done = append(done, lines[i].To) // 打ち直し: もう持ち越した。先の束の依頼書は作り直す
			continue
		case lines[i].State != "open":
			return "", fmt.Errorf("束 %s の行 %d はもう済んでいる", id, n)
		}
		moving = append(moving, lines[i])
	}
	if t.Str("later") != "" || t.Str("later_until") != "" {
		if _, err := l.Run("", "set", id, "later=", "later_until="); err != nil {
			return "", err
		}
	}
	if len(moving) == 0 {
		to := ""
		for _, d := range slices.Compact(slices.Sorted(slices.Values(done))) {
			if err := rewrite(l, d); err != nil {
				return d, err
			}
			to = d
		}
		return to, rewrite(l, id)
	}
	to, _, err := ensurePlaced(l, t.Str("batch"), id)
	if err != nil {
		return to, err
	}
	have, err := Read(l, to)
	if err != nil {
		return to, err
	}
	for _, x := range moving {
		from := fmt.Sprintf("%s#%d", id, x.N)
		if !slices.ContainsFunc(have, func(r Row) bool { return r.Event == "add" && r.CarriedFrom == from }) {
			r := x.Row
			r.N, r.CarriedFrom = next(have), from
			if err := appendRow(l, to, r); err != nil {
				return to, err
			}
			have = append(have, r)
		}
		if err := appendRow(l, id, Row{Event: "carry", N: x.N, At: now.UTC().Format(time.RFC3339), To: to}); err != nil {
			return to, err
		}
	}
	if err := rewrite(l, to); err != nil {
		return to, err
	}
	return to, rewrite(l, id)
}

// Close は束の行を済みにする（bad はおかしかった行）。済んだ行は打ち直しで飛ばす。開いている行の数を返す。課題は閉じない
// （閉じるのは Chief of Staff の kanban done）。
func Close(l *ledger.Ledger, id string, ok, bad []int, now time.Time) (int, error) {
	unlock, err := Lock(l)
	if err != nil {
		return 0, err
	}
	defer unlock()
	if _, err := batchOf(l, id); err != nil {
		return 0, err
	}
	rows, err := Read(l, id)
	if err != nil {
		return 0, err
	}
	lines := Lines(rows)
	result := map[int]string{}
	var order []int
	for _, n := range ok {
		result[n] = "ok"
		order = append(order, n)
	}
	for _, n := range bad {
		if _, seen := result[n]; !seen {
			order = append(order, n)
		}
		result[n] = "bad"
	}
	var closing []int
	for _, n := range order {
		i := slices.IndexFunc(lines, func(x Line) bool { return x.N == n })
		switch {
		case i < 0:
			return 0, fmt.Errorf("束 %s に行 %d が無い", id, n)
		case lines[i].State == "carried":
			return 0, fmt.Errorf("束 %s の行 %d は %s へ持ち越した（済みにするなら先の束で）", id, n, lines[i].To)
		case lines[i].State == "open":
			closing = append(closing, n)
		}
	}
	at := now.UTC().Format(time.RFC3339)
	for _, n := range closing {
		if err := appendRow(l, id, Row{Event: "close", N: n, At: at, Result: result[n]}); err != nil {
			return 0, err
		}
	}
	if err := rewrite(l, id); err != nil {
		return 0, err
	}
	rows, err = Read(l, id)
	if err != nil {
		return 0, err
	}
	return Open(Lines(rows)), nil
}

// Keys は、束の記録の全部の足した行の出どころの鍵（トリアージの collect が、足す途中で止まった手作業の person を照らす）。
// 束の課題（予約キー batch を持つ課題）の記録だけを読む。読めなければ誤り。
func Keys(l *ledger.Ledger, issues []ledger.Issue) (map[string]bool, error) {
	got := map[string]bool{}
	for _, t := range issues {
		if t.Str("batch") == "" {
			continue
		}
		rows, err := Read(l, t.Str("id"))
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Event == "add" && r.Key != "" {
				got[r.Key] = true
			}
		}
	}
	return got, nil
}
