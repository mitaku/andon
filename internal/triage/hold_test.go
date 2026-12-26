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

// 次回に回した項目は、それを回したいちばん新しい記録の集めた時刻から、伏せる時間がたつまで collect に出ない
// （ADR-0047 決めたこと 19、受け入れ条件 12）。ここで見る種類 issue の項目は、伏せる時間が 7 日である
// （ADR-0087 決めたこと 4。種類ごとの時間は TestCollectHoldsByKind）。
func TestCollectHoldsKeptItems(t *testing.T) {
	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	key := itemKey("demo", "T-1", "issue", "課題 1")
	kept := func(collected any, decision string) map[string]any {
		return map[string]any{"collected": collected, "items": []any{map[string]any{"key": key, "decision": decision}}}
	}
	other := map[string]any{"collected": ago(time.Hour), "items": []any{}}

	for _, c := range []struct {
		name    string
		records []map[string]any // ファイルの名前の順
		shown   bool
	}{
		{"記録が無い", nil, true},
		{"集めた直後", []map[string]any{kept(ago(0), "keep")}, false},
		{"20 時間を超えても出ない", []map[string]any{kept(ago(30*time.Hour), "keep")}, false},
		{"7 日に 1 秒足りない", []map[string]any{kept(ago(waitHold-time.Second), "keep")}, false},
		{"7 日ちょうど", []map[string]any{kept(ago(waitHold), "keep")}, true},
		{"7 日を超えた", []map[string]any{kept(ago(8*24*time.Hour), "keep")}, true},
		{"新しい記録から数える", []map[string]any{kept(ago(8*24*time.Hour), "keep"), kept(ago(2*time.Hour), "keep")}, false},
		{"新しい記録は名前の順でなく時刻で選ぶ", []map[string]any{kept(ago(2*time.Hour), "keep"), kept(ago(8*24*time.Hour), "keep")}, false},
		{"あとの回の記録にその項目が無くても出さない", []map[string]any{kept(ago(2*time.Hour), "keep"), other}, false},
		{"時差つきの時刻", []map[string]any{kept(now.Add(-2*time.Hour).In(time.FixedZone("", 9*60*60)).Format(time.RFC3339), "keep")}, false},
		{"時刻を読めなければ出す", []map[string]any{kept("今朝", "keep")}, true},
		{"時刻が文字列でなければ出す", []map[string]any{kept(1, "keep")}, true},
		{"時刻の欄が無ければ出す", []map[string]any{kept(nil, "keep")}, true},
		{"先の時刻なら出す", []map[string]any{kept(ago(-time.Hour), "keep")}, true},
		{"閉じたものは 7 日たっても出ない", []map[string]any{kept(ago(8*24*time.Hour), "close")}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := collectTitles(t, now, 1, DefaultLimit, c.records...)
			if err != nil {
				t.Fatal(err)
			}
			if shown := slices.Contains(got, "課題 1"); shown != c.shown {
				t.Errorf("出た=%v、期待=%v（%v）", shown, c.shown, got)
			}
		})
	}

	// 次回に回した項目が 50 件あっても、上限に数えず、新しい項目の場所を取らない。
	var fifty []any
	for i := 1; i <= 50; i++ {
		fifty = append(fifty, map[string]any{"key": itemKey("demo", fmt.Sprintf("T-%d", i), "issue", fmt.Sprintf("課題 %d", i)), "decision": "keep"})
	}
	full := map[string]any{"collected": ago(time.Hour), "items": fifty}
	got, err := collectTitles(t, now, 51, DefaultLimit, full)
	if err != nil || !slices.Equal(got, []string{"課題 51"}) {
		t.Errorf("回した 50 件と新しい 1 件: got %v, %v", got, err)
	}
	if got, err := collectTitles(t, now.Add(waitHold-time.Hour), 51, 100, full); err != nil || len(got) != 51 {
		t.Errorf("集めてから 7 日たつと 51 件: got %d 件, %v", len(got), err)
	}
}

// 種類が person と issue の項目（待つ課題の行）は、keep にした回の collected から 7 日たつまで出ず、たつと出る。
// next の項目は 20 時間たつと出る（ADR-0087 決めたこと 4、受け入れ条件 4）。
func TestCollectHoldsByKind(t *testing.T) {
	l := quietKanban(t, []string{
		`{"id": "T-1", "title": "設定を決める", "status": "todo", "who": "person", "created": "2026-12-01T00:00:00Z"}`,
		`{"id": "T-2", "title": "担当の無い課題", "status": "todo", "created": "2026-12-01T00:00:00Z"}`,
		doneIssue("T-3", "担当の課題", ""),
	}, map[string]string{"T-3": "## Report\n作業\n## Next\n- 頼み\n"})
	collected := l.now
	keys := map[string]string{
		"person": itemKey("demo", "T-1", "person", "設定を決める"),
		"issue":  itemKey("demo", "T-2", "issue", "担当の無い課題"),
		"next":   itemKey("demo", "T-3", "next", "- 頼み"),
	}
	var keeps []any
	for _, k := range keys {
		keeps = append(keeps, map[string]any{"key": k, "decision": "keep"})
	}
	b, err := json.Marshal(map[string]any{"collected": collected.Format(time.RFC3339), "items": keeps})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(l.dir, "library", "triage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-12-07-T-9.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		after time.Duration
		shown []string // 出る種類
	}{
		{"20 時間に 1 秒足りない", keepHold - time.Second, nil},
		{"20 時間ちょうど", keepHold, []string{"next"}},
		{"7 日に 1 秒足りない", waitHold - time.Second, []string{"next"}},
		{"7 日ちょうど", waitHold, []string{"issue", "next", "person"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l.now = collected.Add(c.after)
			var got []string
			for _, it := range collectOK(t, l) {
				if keys[it.Kind] != it.Key {
					t.Fatalf("知らない項目が出た: %+v", it)
				}
				got = append(got, it.Kind)
			}
			slices.Sort(got)
			if !slices.Equal(got, c.shown) {
				t.Errorf("出た種類 %v（%v のはず）", got, c.shown)
			}
		})
	}
}

// 待つ相手の課題を書いて（wait_for）keep にした項目は、相手が動くまで何日たっても出ず、動けば 20 時間を待たずに出る。相手を書いて
// いない項目と、相手が kanban に無い・keep の前にもう済んでいた・動いたかを読めない項目は、今までどおり 20 時間で戻る。
// 待つ課題の行（person）は、相手によらず 7 日で戻る。入力は、オーナーの答えを待つ頼みが毎日戻った出来事の写しである。
func TestCollectHoldsUntilWaitedIssueMoves(t *testing.T) {
	const line = "- 起動の順を変えるかは、オーナーの答えが出てから決める"
	kept := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	row := func(id string, at time.Time, change string) string {
		return fmt.Sprintf(`{"at": %q, "by": "terminal:t5", "id": %q, "change": %s}`, at.Format(time.RFC3339), id, change)
	}
	asked := row("T-0002", kept.Add(-24*time.Hour), `{"question": 1, "status": "open"}`)
	answered := func(at time.Time) string { return row("T-0002", at, `{"question": 1, "status": "answered"}`) }
	const day = 24 * time.Hour

	for _, c := range []struct {
		name    string
		waitFor any
		status  string // 待つ相手の今の状態。空なら kanban に無い
		log     []string
		after   time.Duration
		shown   bool
		waiting bool
	}{
		{"動いていない（20 時間ちょうど）", "T-0002", "todo", []string{asked}, keepHold, false, true},
		{"動いていない（20 日）", "T-0002", "todo", []string{asked}, 20 * day, false, true},
		{"0 の少ない書き方の id", "T-2", "todo", []string{asked}, 20 * day, false, true},
		{"ほかの課題だけが動いた", "T-0002", "todo", []string{asked, row("T-0003", kept.Add(time.Hour), `{"status": "done"}`)}, 20 * day, false, true},
		{"答えが出たら 20 時間を待たない", "T-0002", "todo", []string{asked, answered(kept.Add(time.Hour))}, 2 * time.Hour, true, false},
		{"keep と同じ秒に動いた", "T-0002", "todo", []string{asked, answered(kept)}, time.Hour, true, false},
		{"済んだ", "T-0002", "done", []string{asked, row("T-0002", kept.Add(time.Hour), `{"status": "done"}`)}, 2 * time.Hour, true, false},
		{"相手を書いていない（20 時間の内）", nil, "todo", []string{asked}, keepHold - time.Second, false, false},
		{"相手を書いていない（20 時間）", nil, "todo", []string{asked}, keepHold, true, false},
		{"相手が kanban に無い（20 時間の内）", "T-0002", "", []string{asked}, keepHold - time.Second, false, false},
		{"相手が kanban に無い（20 時間）", "T-0002", "", []string{asked}, keepHold, true, false},
		{"相手が keep の前に済んでいた", "T-0002", "done", []string{row("T-0002", kept.Add(-time.Hour), `{"status": "done"}`)}, keepHold, true, false},
		{"id の形でない", "オーナーの答え", "todo", []string{asked}, keepHold, true, false},
		{"履歴に読めない行がある", "T-0002", "todo", []string{asked, "{"}, keepHold, true, false},
		{"相手の行の時刻を読めない", "T-0002", "todo", []string{asked, `{"at": "?", "id": "T-0002", "change": {}}`}, time.Hour, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			issues := []string{
				doneIssue("T-0001", "担当の課題", ""),
				`{"id": "T-0004", "title": "決める", "status": "todo", "who": "person", "created": "2026-12-01T00:00:00Z"}`,
			}
			if c.status != "" {
				issues = append(issues, fmt.Sprintf(`{"id": "T-0002", "title": "積む起動を残すか", "status": %q, "agent": "t1", "created": "2026-12-01T00:00:00Z"}`, c.status))
			}
			l := quietKanban(t, issues, map[string]string{"T-0001": "## Report\n作業\n## Next\n" + line + "\n"})
			key := itemKey("demo", "T-0001", "next", line)
			next := map[string]any{"key": key, "decision": "keep", "reason": "待つ: T-0002"}
			if c.waitFor != nil {
				next["wait_for"] = c.waitFor
			}
			person := map[string]any{"key": itemKey("demo", "T-0004", "person", "決める"), "decision": "keep", "reason": "待つ", "wait_for": "T-0002"}
			b, err := json.Marshal(map[string]any{"collected": kept.Format(time.RFC3339), "items": []any{next, person}})
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(l.dir, "library", "triage")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for path, body := range map[string]string{
				filepath.Join(dir, "2026-12-07-T-0009.json"): string(b),
				filepath.Join(l.dir, "log.jsonl"):            strings.Join(c.log, "\n") + "\n",
			} {
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			l.now = kept.Add(c.after)
			var out, stderr bytes.Buffer
			if err := runCollect(l, DefaultLimit, &out, &stderr); err != nil {
				t.Fatal(err)
			}
			var got Collected
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			has := func(kind string) bool {
				return slices.ContainsFunc(got.Items, func(it Item) bool { return it.Kind == kind })
			}
			if has("next") != c.shown {
				t.Errorf("next が出た=%v、期待=%v", has("next"), c.shown)
			}
			if has("person") != (c.after >= waitHold) {
				t.Errorf("person が出た=%v（%v たった）", has("person"), c.after)
			}
			var want []Waiting
			if c.waiting {
				want = []Waiting{{Key: key, From: "T-0001", WaitFor: "T-0002", Since: "2026-12-07T00:00:00Z", Days: int64(c.after / day)}}
			}
			if !slices.Equal(got.Waiting, want) {
				t.Errorf("waiting = %+v（%+v のはず）", got.Waiting, want)
			}
			if bad := slices.Contains(c.log, "{"); (stderr.Len() > 0) != bad {
				t.Errorf("標準エラー: %q", stderr.String())
			}
		})
	}
}

// 効くのは最後の keep の wait_for だけ。前の回が相手を書いていても、最後の回が書いていなければ 20 時間で戻る。
func TestLastKeepDecidesTheWait(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	keep := func(ago time.Duration, waitFor any) record {
		return record{collected: now.Add(-ago), items: []item{{"key": "k", "decision": "keep", "wait_for": waitFor}}}
	}
	for _, rs := range [][]record{
		{keep(48*time.Hour, "T-2"), keep(24*time.Hour, nil)},
		{keep(24*time.Hour, nil), keep(48*time.Hour, "T-2")},
	} {
		if got := lastKeeps(rs, now)["k"]; got.waitFor != "" || !got.at.Equal(now.Add(-24*time.Hour)) {
			t.Errorf("最後の keep = %+v", got)
		}
	}
}

// wait_for は、伏せてよい keep にだけ付く。Chief of Staff の手で済むもの・keep でない判定（起動の上限で keep に落ちる直しも）・
// 待つ課題の行に付いていれば断る。
func TestCheckWaits(t *testing.T) {
	key := func(kind string) string { return itemKey("demo", "T-1", kind, "x") }
	for _, c := range []struct {
		name string
		it   item
		want string // 断る理由の一部。空なら通る
	}{
		{"無い", item{"key": key("next"), "decision": "keep"}, ""},
		{"null", item{"key": key("next"), "decision": "fix", "wait_for": nil}, ""},
		{"待つだけの頼み", item{"key": key("next"), "decision": "keep", "cos_hand": false, "wait_for": "A-1205"}, ""},
		{"空", item{"key": key("next"), "decision": "keep", "wait_for": ""}, "id 1 つでない"},
		{"2 つ", item{"key": key("next"), "decision": "keep", "wait_for": "A-1205 A-1257"}, "id 1 つでない"},
		{"問いの番号", item{"key": key("next"), "decision": "keep", "wait_for": "A-1205#1"}, "id 1 つでない"},
		{"並び", item{"key": key("next"), "decision": "keep", "wait_for": []any{"A-1205"}}, "id 1 つでない"},
		{"手で済む", item{"key": key("next"), "decision": "keep", "cos_hand": true, "wait_for": "A-1205"}, "cos_hand"},
		{"直し", item{"key": key("next"), "decision": "fix", "wait_for": "A-1205"}, "keep にだけ"},
		{"person の行", item{"key": key("person"), "decision": "keep", "wait_for": "A-1205"}, "種類が person"},
		{"issue の行", item{"key": key("issue"), "decision": "keep", "wait_for": "A-1205"}, "種類が issue"},
	} {
		err := checkWaits([]item{c.it})
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v（%q のはず）", c.name, err, c.want)
		}
	}
}

// collect は survey の出す項目だけを返す。
func (l *ledger) collect() ([]Item, error) {
	items, _, _, err := l.survey()
	return items, err
}

func collectTitles(t *testing.T, now time.Time, n, limit int, records ...map[string]any) ([]string, error) {
	t.Helper()
	items, err := collectItems(t, now, n, limit, records...)
	if err != nil {
		return nil, err
	}
	var titles []string
	for _, it := range items {
		titles = append(titles, it.Text)
	}
	return titles, nil
}

func collectItems(t *testing.T, now time.Time, n, limit int, records ...map[string]any) ([]Item, error) {
	t.Helper()
	dir := t.TempDir()
	// hc を見つけない（端末一覧をセルの本物から読まない）。
	t.Setenv("PATH", filepath.Join(dir, "nobin"))
	var list []string
	for i := 1; i <= n; i++ {
		list = append(list, fmt.Sprintf(`{"id": "T-%d", "title": "課題 %d", "status": "todo", "created": "%s"}`,
			i, i, now.Add(-time.Duration(400-i)*24*time.Hour).Format("2006-01-02T15:04:05Z")))
	}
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
	write(listPath, "["+strings.Join(list, ",")+"]\n", 0o644)
	cli := filepath.Join(dir, "cli")
	write(cli, "#!/bin/sh\nwhile IFS= read -r ln; do printf '%s\\n' \"$ln\"; done < '"+listPath+"'\n", 0o755)
	for i, r := range records {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(dir, "kanban", "library", "triage", fmt.Sprintf("2026-11-22-T-%03d.json", 900+i)), string(b), 0o644)
	}
	l := &ledger{cli: cli, root: dir, slug: "demo", dir: filepath.Join(dir, "kanban"), now: now}
	var out bytes.Buffer
	if err := runCollect(l, limit, &out, nil); err != nil {
		return nil, err
	}
	var got Collected
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		return nil, err
	}
	return got.Items, nil
}
