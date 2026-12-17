package triage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// quietKanban は、偽の kanban（list と show を答える）と、課題ごとの報告を置いた ledger を作る。issues は kanban list --json の
// 1 件ずつの JSON、reports は課題の id から report.md の中身（空の文字列は報告を置かない）。
func quietKanban(t *testing.T, issues []string, reports map[string]string) *ledger {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", filepath.Join(dir, "nobin")) // hc を見つけない
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	listPath := filepath.Join(dir, "list.json")
	write(listPath, "["+strings.Join(issues, ",")+"]\n", 0o644)
	cli := filepath.Join(dir, "cli")
	// show は apply の確かめ（出どころの repo と問い）に答える。課題は repo も問いも持たない。
	write(cli, "#!/bin/sh\nif [ \"$1\" = show ]; then printf '{\"issue\": {\"id\": \"%s\"}}\\n' \"$2\"; exit 0; fi\n"+
		"while IFS= read -r ln; do printf '%s\\n' \"$ln\"; done < '"+listPath+"'\n", 0o755)
	for id, body := range reports {
		if body != "" {
			write(filepath.Join(dir, "kanban", "issues", id, "report.md"), body, 0o644)
		}
	}
	return &ledger{cli: cli, root: dir, slug: "demo", dir: filepath.Join(dir, "kanban"), now: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)}
}

func doneIssue(id, title string, extra string) string {
	return fmt.Sprintf(`{"id": %q, "title": %q, "status": "done", "created": "2026-12-01T00:00:00Z"%s}`, id, title, extra)
}

// texts は、課題 from から来た項目を「<kind> <text>」の並びにする。
func texts(items []Item, from string) []string {
	var got []string
	for _, it := range items {
		if it.From == from {
			got = append(got, it.Kind+" "+it.Text)
		}
	}
	slices.Sort(got)
	return got
}

func collectOK(t *testing.T, l *ledger) []Item {
	t.Helper()
	items, err := l.collect()
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// トリアージの課題の報告の Next の行と、「見送」を含む行と、それに続く箇条書きは、collect の items に出ない。
// For AGENTS.md: と申告は出る。タイトルが「トリアージ」で始まり repo を持つ課題とオーナーの課題の Next は出る
// （ADR-0071 決めたこと 2・受け入れ条件 1）。Remember の行と Report の節の見送りの行は、どの課題でも出ない（ADR-0087 決めたこと 2）。
func TestCollectSkipsTriageNextAndWaived(t *testing.T) {
	report := "## Report\n仕分けた。\n見送りは minor の 1 件:\n- tests/x.sh の書き方\n" +
		"## Next\n- Chief of Staff: andon triage apply を打つ\n- 2 回続けて keep（今回で 2 回目）: wiki へ ingest\n" +
		"## Remember\n- 学び\nFor AGENTS.md: 規則\n"
	gaps := gapReport(`{"kind": "missing", "where": "AGENTS.md", "text": "欠け"}`)
	l := quietKanban(t, []string{
		doneIssue("T-1", "トリアージ（既定のゴール）", `, "routine": "triage"`),
		doneIssue("T-2", "トリアージ: memory を減らす", ""),
		doneIssue("T-3", "トリアージの集めを直す", `, "repo": "github.com/example/app"`),
		doneIssue("T-4", "トリアージの線を変えるか", `, "who": "person"`),
	}, map[string]string{"T-1": report, "T-2": report, "T-3": report, "T-4": report})
	for _, id := range []string{"T-1", "T-2"} {
		lib := filepath.Join(l.dir, "issues", id, "library")
		if err := os.MkdirAll(lib, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lib, "report.json"), []byte(gaps), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	items := collectOK(t, l)
	kept := []string{"agents For AGENTS.md: 規則", "gap missing AGENTS.md: 欠け"}
	for _, id := range []string{"T-1", "T-2"} {
		if got := texts(items, id); !slices.Equal(got, kept) {
			t.Errorf("トリアージの課題 %s の項目:\n got  %q\n want %q", id, got, kept)
		}
	}
	all := []string{"agents For AGENTS.md: 規則", "next - 2 回続けて keep（今回で 2 回目）: wiki へ ingest",
		"next - Chief of Staff: andon triage apply を打つ"}
	for _, id := range []string{"T-3", "T-4"} {
		if got := texts(items, id); !slices.Equal(got, all) {
			t.Errorf("トリアージの課題でない %s の項目:\n got  %q\n want %q", id, got, all)
		}
	}
}

// レビュアーの子課題（id が周回の形・プロファイルが -review で終わる）の報告に見出しが無いときと、報告が無いときに、
// 「報告が読めない」の項目が出ない。担当の課題は出る。レビュアーの子課題の報告に見出しがあれば行が項目になる
// （ADR-0071 決めたこと 4・受け入れ条件 3）。
func TestCollectSkipsUnreadableReviewer(t *testing.T) {
	l := quietKanban(t, []string{
		doneIssue("T-1-r1", "T-1 のレビュー", ""),
		doneIssue("T-2", "T-1 のレビュー", `, "profile": "codex-review", "parent": "T-1"`),
		doneIssue("T-1-r2", "T-1 のレビュー", ""),
		doneIssue("T-3", "T-1 のレビュー", `, "profile": "agy-review"`),
		doneIssue("T-4", "担当の課題", `, "profile": "claude"`),
		doneIssue("T-5", "担当の課題", ""),
		doneIssue("T-6-r1", "T-6 のレビュー", ""),
	}, map[string]string{
		"T-1-r1": "見出しの無い報告\n",
		"T-2":    "見出しの無い報告\n",
		"T-4":    "見出しの無い報告\n",
		"T-6-r1": "Commit: abc\n## Report\n指摘\n## Next\n- 担当が直す\n",
	})
	items := collectOK(t, l)
	for _, id := range []string{"T-1-r1", "T-2", "T-1-r2", "T-3"} {
		if got := texts(items, id); len(got) != 0 {
			t.Errorf("レビュアーの子課題 %s の項目が出た: %q", id, got)
		}
	}
	for _, id := range []string{"T-4", "T-5"} {
		if got := texts(items, id); !slices.Equal(got, []string{"unreadable 報告が無い・読めない、または見出しが無い"}) {
			t.Errorf("担当の課題 %s の読めない報告が項目に出ない: %q", id, got)
		}
	}
	if got := texts(items, "T-6-r1"); !slices.Equal(got, []string{"next - 担当が直す"}) {
		t.Errorf("見出しのあるレビュアーの子課題の行が項目に出ない: %q", got)
	}
}

// レビュアーの子課題（id が周回の形・プロファイルが -review で終わる）の報告の For AGENTS.md: の行は、どの節にあっても
// agents の項目に出ない。担当の課題の報告の同じ行は、今までどおり出る。レビュアーの子課題のほかの行（Next）も今までどおり出る。
func TestCollectSkipsReviewerAgents(t *testing.T) {
	report := "## Report\n指摘: 担当の報告の For AGENTS.md: 作法の行 が古い\nFor AGENTS.md: 作法の行\n" +
		"## Next\n- 担当が直す\n## Remember\nFor AGENTS.md: 作法の行\n"
	l := quietKanban(t, []string{
		doneIssue("T-1-r1", "T-1 のレビュー", ""),
		doneIssue("T-2", "T-1 のレビュー", `, "profile": "codex-review", "parent": "T-1"`),
		doneIssue("T-3", "担当の課題", `, "profile": "claude"`),
		doneIssue("T-4", "T-1 のレビュー", `, "profile": "claude"`), // タイトルでは見分けない
	}, map[string]string{"T-1-r1": report, "T-2": report, "T-3": report, "T-4": report})
	items := collectOK(t, l)
	for _, id := range []string{"T-1-r1", "T-2"} {
		if got := texts(items, id); !slices.Equal(got, []string{"next - 担当が直す"}) {
			t.Errorf("レビュアーの子課題 %s の項目:\n got  %q\n want %q", id, got, []string{"next - 担当が直す"})
		}
	}
	want := []string{"agents For AGENTS.md: 作法の行", "agents 指摘: 担当の報告の For AGENTS.md: 作法の行 が古い", "next - 担当が直す"}
	for _, id := range []string{"T-3", "T-4"} {
		if got := texts(items, id); !slices.Equal(got, want) {
			t.Errorf("担当の課題 %s の項目:\n got  %q\n want %q", id, got, want)
		}
	}
}

// Report の節の見送りの行とそのすぐ下の箇条書きは、見送りが無いと書いた行も、別の形の「見送」を含む行も項目にならない
// （ADR-0087 決めたこと 2）。本文が「無し」だけの行も項目にならない。Next の節の見送りの行と、「無し」のあとに字が続く
// Next の行は出る（ADR-0071 決めたこと 5・6・受け入れ条件 4・5）。Remember の節の見送りの行は出ない。
func TestCollectSkipsWaivedAndNothingLines(t *testing.T) {
	quiet := []string{
		"レビュー: 1 回（codex-review）。指摘 0 件で、直したものも見送りも無い。",
		"レビュー: 1 回目。指摘 0 件。直した件数 0、見送り 0。",
		"- 見送りは無い。",
		"見送った指摘は 0 件。",
		"見送ったものはありません",
		"見送った件数は0件",
		"見送りなし",
		"見送りも無かった。",
		"見送り　は　なかった",
	}
	alsoQuiet := []string{
		"レビューは 2 回で、直した件数は 1 件、見送りは minor の 1 件。",
		"見送り: tests/x.sh:10 の書き方（trivial）。2 回目は指摘 0 件。",
		"見送りは無いが、1 件は次の課題へ見送った。",
		"見送り 05 件",
		"見送り 0.5 件分",
		"見送ったが直した",
		"見送られた指摘は無い",
	}
	var b strings.Builder
	b.WriteString("## Report\n")
	for i, s := range quiet {
		fmt.Fprintf(&b, "%s\n- 下の箇条 %d\n* 下の箇条 %d の 2\n\n", s, i, i)
	}
	for _, s := range alsoQuiet {
		b.WriteString(s + "\n- 下の箇条\n")
	}
	b.WriteString("## Next\n- 無し\n- 無し（ただし設定は残る）\n- 見送りは無い。残りは次の課題で直す\n")
	b.WriteString("## Remember\nなし。\n- 特に無し\n* 特になし。\n  特に無し  \n見送りは無い\n")
	b.WriteString("## オーナーに聞くこと\n- なし\n")
	l := quietKanban(t, []string{doneIssue("T-1", "担当の課題", "")}, map[string]string{"T-1": b.String()})
	got := texts(collectOK(t, l), "T-1")
	want := []string{"next - 無し（ただし設定は残る）", "waived - 見送りは無い。残りは次の課題で直す"}
	if !slices.Equal(got, want) {
		t.Errorf("項目:\n got  %q\n want %q", got, want)
	}
}

// 表の行（先頭の空白を除いて | で始まる行）は、「見送」か「For AGENTS.md:」を含んでも項目にならない。前のトリアージの報告の
// 要約表と、振り返りや調べる課題の表の行が、見送りと For AGENTS.md の項目に拾われていた。表の外の見送りの行とその下の箇条書き、
// 表の外の For AGENTS.md: の行は今までどおり出る。Next・オーナーに聞くことの節の表の行と、Remember の節の For AGENTS.md: の
// 表の行は、今までどおり出る。表の外の見送りの行と Remember の節のほかの行は、ADR-0087 決めたこと 2 から出ない。
func TestCollectSkipsTableRows(t *testing.T) {
	report := "## Report\n仕分けた。\n\n" +
		"| decision | 出どころ | 項目（短く） | 閉じ方 | 理由 |\n|---|---|---|---|---|\n" +
		"| close | A-0001 waived | 見送り: minor tests/x.sh:10 | wont-happen | 起きない |\n" +
		"| close | A-0002 agents | For AGENTS.md: 表の行の決まり | done | 済み |\n" +
		"  | close | A-0003 waived | 字下げした表の行の見送り | gone | 対象が無い |\n" +
		"| p4 | 古い base | design・gate（見送り） | drop |\n" +
		"- 表のすぐ下の箇条書き\n\n" +
		"見送り: minor tests/y.sh:3 の書き方\n- 見送りの下の箇条書き\n\n" +
		// 表の外で | を含む行と、| で終わる行は、表の行でない（| を含むかや末尾で見分けない）。
		"見送り: minor 1 件。jq の `a | b` を here-string で受ける\n" +
		"見送りの理由は末尾の字が |\n" +
		"For AGENTS.md: jq の `x | y` の決まり\n\n" +
		// 前の見送りの続きは、表の行で切れる（表の下の箇条書きは見送りにしない）。
		"見送り: 表の前の見送り\n| 表 | 見送り |\n- 表の下の箇条書き 2\n\n" +
		"## Next\n| 見送りの表 | Next の節 |\n| For AGENTS.md: Next の節の表 |\n" +
		"## オーナーに聞くこと\n| 見送りの表 | オーナーに聞くことの節 |\n" +
		"## Remember\n- 学び\n| 見送りの表 | Remember の節 |\n| For AGENTS.md: Remember の節の表 |\nFor AGENTS.md: 表の外の決まり\n"
	l := quietKanban(t, []string{
		doneIssue("T-1", "トリアージ", `, "routine": "triage"`),
		doneIssue("T-2", "振り返り（直近 7 日の記録から繰り返しを拾う）", ""),
	}, map[string]string{"T-1": report, "T-2": report})
	items := collectOK(t, l)
	// 2 つの課題に同じく出る行。トリアージの課題は、Next の節の見送りの行を前から出さない（ADR-0071 決めたこと 2）。
	// Next の節の For AGENTS.md: の行は出す。
	both := []string{"agents For AGENTS.md: 表の外の決まり", "agents For AGENTS.md: jq の `x | y` の決まり",
		"agents | For AGENTS.md: Next の節の表 |", "agents | For AGENTS.md: Remember の節の表 |",
		"waived | 見送りの表 | オーナーに聞くことの節 |"}
	want := map[string][]string{
		"T-1": both,
		"T-2": append(slices.Clone(both), "waived | 見送りの表 | Next の節 |"),
	}
	for id, w := range want {
		slices.Sort(w)
		if got := texts(items, id); !slices.Equal(got, w) {
			t.Errorf("%s の項目:\n got  %q\n want %q", id, got, w)
		}
	}
}

// 表の行は、種類と本文を変えずに印を付ける（key を変えない）。表の行は見送りの続きを始めず、前の見送りの続きも切る。
// 表のすぐ下の箇条書きは見送りにしない。Report の節の見送りの行とその続きにも印が付く（ADR-0087 決めたこと 2）。
func TestReportLinesMarksTableRows(t *testing.T) {
	body := "## Report\n| a | 見送り |\n- 下\n|For AGENTS.md: b|\n\t| c | 見送った |\n見送り: d\n- 下 2\n" +
		"見送り: e\n| f | 見送り |\n- 下 3\n見送り: g\n|For AGENTS.md: h|\n- 下 4\n"
	want := []reportLine{
		{"waived", "| a | 見送り |", true, false},
		{"agents", "|For AGENTS.md: b|", true, false},
		{"waived", "\t| c | 見送った |", true, false},
		{"waived", "見送り: d", true, false},
		{"waived", "- 下 2", true, false},
		{"waived", "見送り: e", true, false},
		{"waived", "| f | 見送り |", true, false},
		{"waived", "見送り: g", true, false},
		{"agents", "|For AGENTS.md: h|", true, false},
	}
	if got := noKeeps(reportLines([]byte(body))); !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// 空きの線の数え（Unsorted）は、collect が出さない行を数えない。除かれない項目が 49 件で、除く行が 10 件あるとき 49
// （ADR-0071 決めたこと 10・受け入れ条件 6）。
func TestUnsortedSkipsQuietLines(t *testing.T) {
	var issues []string
	for i := 1; i <= 49; i++ {
		issues = append(issues, fmt.Sprintf(`{"id": "T-%d", "title": "課題 %d", "status": "todo", "created": "2026-12-01T00:00:00Z"}`, i, i))
	}
	// 除く行は 16 件: トリアージの課題の Next 3 件と見送り 1 件、見送りが無いと書いた行とその下の箇条 2 件、
	// 本文が「無し」だけの行 2 件、レビュアーの子課題の読めない報告 2 件、見送りと For AGENTS.md: を含む表の行 2 件、
	// Report の節の見送りの行とその下の箇条 2 件、Remember の節の行 2 件（「見送」を含む行も。ADR-0087 決めたこと 2・6）。
	issues = append(issues,
		doneIssue("T-100", "トリアージ", `, "routine": "triage"`),
		doneIssue("T-101", "担当の課題", ""),
		doneIssue("T-101-r1", "T-101 のレビュー", ""),
		doneIssue("T-102", "T-101 のレビュー", `, "profile": "codex-review"`))
	l := quietKanban(t, issues, map[string]string{
		"T-100": "## Report\n見送り: a\n## Next\n- a\n- b\n- c\n",
		"T-101": "## Report\n見送りは無い。\n- 下の箇条\n| a | 見送り |\n| For AGENTS.md: b |\n\n見送り: minor 1 件\n- 見送りの下の箇条\n" +
			"## Next\n- 無し\n## Remember\nなし。\n- 学び\n見送った: r\n",
	})
	if got := len(collectOK(t, l)); got != 49 {
		t.Errorf("collect の項目 %d 件（49 のはず）", got)
	}
	n, err := l.unsorted()
	if err != nil {
		t.Fatal(err)
	}
	if n != 49 {
		t.Errorf("仕分けていない項目 %d 件（49 のはず）", n)
	}
	// 除く行は apply の照合には残る（決めたこと 7）。
	records, err := l.records()
	if err != nil {
		t.Fatal(err)
	}
	inv, err := l.collectFrom(records, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv) != 65 {
		t.Errorf("apply が照らす項目 %d 件（49 + 除く 16 = 65 のはず）", len(inv))
	}
}

// 除く行の key を持つ判定を、apply --dry-run は「key が収集項目・記録に無い」で断らない。key は直す前の collect が
// 出していた key と同じ（<slug>:<出どころ>:<kind>:<本文の sha1>。種類も本文も変えない）（ADR-0071 決めたこと 7・受け入れ条件 7）。
func TestApplyAcceptsQuietKeys(t *testing.T) {
	l := quietKanban(t, []string{
		doneIssue("T-1", "トリアージ", `, "routine": "triage"`),
		doneIssue("T-2", "担当の課題", ""),
		doneIssue("T-2-r1", "T-2 のレビュー", ""),
		doneIssue("T-3-r1", "T-3 のレビュー", ""),
		`{"id": "T-9", "title": "トリアージ", "status": "doing", "routine": "triage", "created": "2026-12-01T00:00:00Z"}`,
	}, map[string]string{
		"T-1": "## Report\n見送り: a\n## Next\n- 頼み\n",
		"T-2": "## Report\n見送りは無い。\n- 下の箇条\n| close | 見送り: 表 |\n| For AGENTS.md: 表 |\n\n見送り: minor 1 件\n- 見送りの下の箇条\n" +
			"## Next\n- 無し\n## Remember\n- 学び\n見送った: r\n",
		"T-3-r1": "## Report\nFor AGENTS.md: 担当の報告の写し\n",
	})
	// 直す前の collect が出していた key。種類と本文から、今と同じ形で組む。
	keys := []string{
		itemKey("demo", "T-1", "waived", "見送り: a"),
		itemKey("demo", "T-1", "next", "- 頼み"),
		itemKey("demo", "T-2", "waived", "見送りは無い。"),
		itemKey("demo", "T-2", "waived", "- 下の箇条"),
		itemKey("demo", "T-2", "waived", "| close | 見送り: 表 |"),
		itemKey("demo", "T-2", "agents", "| For AGENTS.md: 表 |"),
		itemKey("demo", "T-2", "next", "- 無し"),
		// ADR-0087 決めたこと 2 の行（受け入れ条件 3）。
		itemKey("demo", "T-2", "waived", "見送り: minor 1 件"),
		itemKey("demo", "T-2", "waived", "- 見送りの下の箇条"),
		itemKey("demo", "T-2", "remember", "- 学び"),
		itemKey("demo", "T-2", "waived", "見送った: r"),
		itemKey("demo", "T-2-r1", "unreadable", "報告が無い・読めない、または見出しが無い"),
		itemKey("demo", "T-3-r1", "agents", "For AGENTS.md: 担当の報告の写し"),
	}
	if got := collectOK(t, l); len(got) != 0 {
		t.Fatalf("除く行が collect に出た: %+v", got)
	}
	var old []Item
	var decs []any
	for _, k := range keys {
		parts := strings.SplitN(k, ":", 4)
		old = append(old, Item{Key: k, Kind: parts[2], From: parts[1]})
		decs = append(decs, map[string]any{"key": k, "decision": "close", "closing": "done", "reason": "済み: 確かめた"})
	}
	col, _ := json.Marshal(Collected{Commits: map[string]string{}, Items: old})
	dec, _ := json.Marshal(map[string]any{"goal": "未処理を減らす", "collected": "2026-12-06T00:00:00Z", "items": decs})
	lib := filepath.Join(l.dir, "issues", "T-9", "library")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"items.json": col, "decisions.json": dec} {
		if err := os.WriteFile(filepath.Join(lib, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := runApply(l, "T-9", 3, true, l.now, &out); err != nil {
		t.Fatalf("除く行の key の判定を apply --dry-run が断った: %v", err)
	}
	for _, k := range keys {
		if !strings.Contains(out.String(), k) {
			t.Errorf("dry-run の出力に key %s が無い:\n%s", k, out.String())
		}
	}
	// 当たる場合: 集めにも記録にも無い key は、同じ dry-run が断る（照合が何も見ていなくても通る検査にしない）。
	bad := itemKey("demo", "T-2", "next", "- 無い行")
	dec, _ = json.Marshal(map[string]any{"goal": "未処理を減らす", "collected": "2026-12-06T00:00:00Z",
		"items": []any{map[string]any{"key": bad, "decision": "close", "closing": "done", "reason": "済み"}}})
	if err := os.WriteFile(filepath.Join(lib, "decisions.json"), dec, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runApply(l, "T-9", 3, true, l.now, &out); err == nil || !strings.Contains(err.Error(), "key が収集項目・記録に無い") {
		t.Errorf("集めに無い key を apply --dry-run が断らない: %v", err)
	}
}

// reportLines は、除く行の種類と本文を変えずに印を付ける（key を変えない）。Next の節の見送りの行には付けない。
func TestReportLinesMarksQuiet(t *testing.T) {
	body := "## Report\n見送りは無い。\n- 下\n見送り: a\n- 下 2\n## Next\n- 無し\n見送りは無い\n"
	want := []reportLine{
		{"waived", "見送りは無い。", true, false},
		{"waived", "- 下", true, false},
		{"waived", "見送り: a", true, false},
		{"waived", "- 下 2", true, false},
		{"next", "- 無し", true, false},
		{"waived", "見送りは無い", false, false},
	}
	if got := noKeeps(reportLines([]byte(body))); !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// 担当・Chief Engineer・トリアージの課題の報告の Remember の節の行は、「見送」を含む行もその下の箇条書きも、collect の
// items に出ない。同じ節の For AGENTS.md: の行と、report.json の申告は出る。Report の節の見送りの行とその下の箇条書きは
// 出ず、Next とオーナーに聞くことの節の「見送」を含む行は、直す前と同じ種類と key で出る（ADR-0087 決めたこと 2・6、受け入れ条件 1・2）。
func TestCollectSkipsRememberAndWaived(t *testing.T) {
	report := "## Report\n作業\n見送り（minor）:\n- a の書き方\n* b の書き方\n\n" +
		"## Next\n- 頼み\n- 見送った c を別の課題に切る\n" +
		"## オーナーに聞くこと\n- 見送るか決めてほしい\n" +
		"## Remember\n- 学び\n- 見送った項目は次回に戻る:\n  - kanban の X は Y\n見送りは無い。\nFor AGENTS.md: 規則\n計画との差: 差なし\n"
	gaps := gapReport(`{"kind": "missing", "where": "AGENTS.md", "text": "欠け"}`)
	l := quietKanban(t, []string{
		doneIssue("T-1", "担当の課題", ""),
		doneIssue("T-2", "設計: X", `, "profile": "chief-engineer"`),
		doneIssue("T-3", "トリアージ", `, "routine": "triage"`),
	}, map[string]string{"T-1": report, "T-2": report, "T-3": report})
	for _, id := range []string{"T-1", "T-2", "T-3"} {
		lib := filepath.Join(l.dir, "issues", id, "library")
		if err := os.MkdirAll(lib, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lib, "report.json"), []byte(gaps), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	items := collectOK(t, l)
	// Next とオーナーに聞くことの節の行は、直す前と同じ種類と本文（key）で出る。
	worker := []string{"agents For AGENTS.md: 規則", "gap missing AGENTS.md: 欠け", "next - 頼み",
		"waived - 見送った c を別の課題に切る", "waived - 見送るか決めてほしい"}
	// トリアージの課題は、Next の節の行を前から出さない（ADR-0071 決めたこと 2）。
	triage := []string{"agents For AGENTS.md: 規則", "gap missing AGENTS.md: 欠け", "waived - 見送るか決めてほしい"}
	for id, want := range map[string][]string{"T-1": worker, "T-2": worker, "T-3": triage} {
		slices.Sort(want)
		if got := texts(items, id); !slices.Equal(got, want) {
			t.Errorf("%s の項目:\n got  %q\n want %q", id, got, want)
		}
	}
	for _, it := range items {
		if it.Kind == "waived" && it.Text == "- 見送った c を別の課題に切る" && it.Key != itemKey("demo", it.From, "waived", it.Text) {
			t.Errorf("Next の節の見送りの行の key が変わった: %s", it.Key)
		}
	}
}

// オーナーに聞くことの節（古い見出しも）は、見送りが無いと書いた行も、その下の箇条書きの問いも、今までどおり項目に出る
// （Next と Remember と同じく、同じ行や続きの行に次の頼みが書かれうる節）。トリアージの課題でも同じ。
func TestCollectKeepsQuestionSectionAfterNoWaived(t *testing.T) {
	report := "## Report\n作業\n## オーナーに聞くこと\n- 見送りは無い。\n- 設定 X を Y に変えてよいか\n## 人に聞くこと\n見送りなし\n- 古い見出しの問い\n"
	l := quietKanban(t, []string{doneIssue("T-1", "担当の課題", ""), doneIssue("T-2", "トリアージ", `, "routine": "triage"`)},
		map[string]string{"T-1": report, "T-2": report})
	want := []string{"waived - 古い見出しの問い", "waived - 設定 X を Y に変えてよいか", "waived - 見送りは無い。", "waived 見送りなし"}
	slices.Sort(want)
	for _, id := range []string{"T-1", "T-2"} {
		if got := texts(collectOK(t, l), id); !slices.Equal(got, want) {
			t.Errorf("%s のオーナーに聞くことの節:\n got  %q\n want %q", id, got, want)
		}
	}
}

// noKeeps は、行の keeps を落として比べる（keeps は TestReportLinesKeeps が見る）。
func noKeeps(ls []reportLine) []reportLine {
	for i := range ls {
		ls[i].keeps = false
	}
	return ls
}

// keeps は、Remember とオーナーに聞くこと（古い見出しも）の節の行だけに付く。
func TestReportLinesKeeps(t *testing.T) {
	body := "## Report\n見送り: a\n## Next\n- n\n## Remember\n- r\n見送り: b\n## オーナーに聞くこと\n- q\n## 人に聞くこと\n- q2\n"
	var got []string
	for _, ln := range reportLines([]byte(body)) {
		got = append(got, fmt.Sprintf("%s %v", ln.text, ln.keeps))
	}
	want := []string{"見送り: a false", "- n false", "- r true", "見送り: b true", "- q true", "- q2 true"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// 同じ本文の見送りの行が、印の付く節（Report）と付かない節（Next）の両方にあれば、印を付けずに 1 件出す
// （ADR-0087 決めたこと 6 の細部。同じ key が印の付く行と付かない行の両方から来たら、付けない）。
func TestCollectKeepsWaivedSharedWithNext(t *testing.T) {
	report := "## Report\n見送り: X\n## Next\n見送り: X\n"
	l := quietKanban(t, []string{doneIssue("T-1", "担当の課題", "")}, map[string]string{"T-1": report})
	if got, want := texts(collectOK(t, l), "T-1"), []string{"waived 見送り: X"}; !slices.Equal(got, want) {
		t.Errorf("項目:\n got  %q\n want %q", got, want)
	}
}

// 見出しの行末の空白（CRLF の \r も）と、オーナーに聞くことと Next の見出しの後ろに続く語は、見送りの行を出す節の
// 見分けを変えない。Next とオーナーに聞くことの節の見送りの行は出る。
func TestCollectWaivedSectionHeadingVariants(t *testing.T) {
	for name, report := range map[string]string{
		"CRLF の Next":      "## Report\r\n作業\r\n## Next\r\n見送り: X\r\n- 続き\r\n",
		"CRLF のオーナーに聞くこと":  "## Report\r\n作業\r\n## オーナーに聞くこと\r\n見送り: X\r\n- 続き\r\n",
		"行末に空白の Next":      "## Report\n作業\n## Next \n見送り: X\n- 続き\n",
		"行末に空白のオーナーに聞くこと":  "## Report\n作業\n## オーナーに聞くこと  \n見送り: X\n- 続き\n",
		"後ろに語が付くオーナーに聞くこと": "## Report\n作業\n## オーナーに聞くこと（答えを受けた）\n見送り: X\n- 続き\n",
		"後ろに語が付く古い見出し":     "## Report\n作業\n## 人に聞くこと（残り）\n見送り: X\n- 続き\n",
		"後ろに語が付く Next":     "## Report\n作業\n## Next（続き）\n見送り: X\n- 続き\n",
	} {
		t.Run(name, func(t *testing.T) {
			l := quietKanban(t, []string{doneIssue("T-1", "担当の課題", "")}, map[string]string{"T-1": report})
			var got []string
			for _, it := range collectOK(t, l) {
				if it.Kind == "waived" {
					got = append(got, strings.TrimSuffix(it.Text, "\r"))
				}
			}
			slices.Sort(got)
			if want := []string{"- 続き", "見送り: X"}; !slices.Equal(got, want) {
				t.Errorf("見送りの項目: got %q, want %q", got, want)
			}
		})
	}
}

// トリアージの課題でも、後ろに語が続くか行末に空白や \r のあるオーナーに聞くことの見出し（古い見出しも）の下の見送りの行と
// その続きは、直す前と同じ種類と key で出る（見送りを出す節の見分けと、トリアージの課題の見送りを落とさない節の見分けを揃える）。
func TestCollectTriageQuestionHeadingVariants(t *testing.T) {
	for name, heading := range map[string]string{
		"後ろに語が付く":      "## オーナーに聞くこと（答えを受けた）\n",
		"後ろに語が付く古い見出し": "## 人に聞くこと（残り）\n",
		"行末に空白":        "## オーナーに聞くこと  \n",
		"CRLF":         "## オーナーに聞くこと\r\n",
		"後ろに語が付き CRLF": "## オーナーに聞くこと（続き）\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			report := "## Report\n作業\n" + heading + "見送り: X\n- 続き\n"
			l := quietKanban(t, []string{doneIssue("T-1", "トリアージ", `, "routine": "triage"`)}, map[string]string{"T-1": report})
			var got []string
			for _, it := range collectOK(t, l) {
				if it.Kind != "waived" || it.Key != itemKey("demo", "T-1", "waived", it.Text) {
					t.Errorf("種類か key の違う項目: %+v", it)
				}
				got = append(got, it.Text)
			}
			slices.Sort(got)
			if want := []string{"- 続き", "見送り: X"}; !slices.Equal(got, want) {
				t.Errorf("項目: got %q, want %q", got, want)
			}
		})
	}
}
