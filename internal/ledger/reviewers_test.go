package ledger

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"testing/quick"
)

// 性質: 照合（reviewers）が最後に読む子は、返した（review・done の）レビュアーのうち回の番号が一番大きいもの。
// 元の課題 1 つに、回ごとのレビュアーの子 2 つ（<id>-r1・<id>-r2）を持たせ、乱数で次の出来事を並べる。
//   - 子が見始める（doing）・返す（review）・返したあとに直しに戻る（doing。返し直し）
//   - 2 回目の子は、1 回目が返したあとにだけ作られる（担当が頼み直す）
//   - dispatcher が返した子を片付ける（review から done。どの回からでも）
//   - 元の課題の finish が done でない子を順に done にし、途中で落ちる（何人かだけ done のまま止まる）
//
// どの出来事も、kanban の CLI と同じく updated を今の時刻に書き換える（同じ秒も作る）。
func TestReviewersLastIsLatestRound(t *testing.T) {
	l := At(t.TempDir())
	if err := os.MkdirAll(l.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.Dir, "config.yaml"), []byte("version: 3\nchief_of_staff: t5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	parent := Issue{"id": "D-0001", "status": "doing", "profile": "claude"}
	ids := []string{"D-0001-r1", "D-0001-r2"}
	rows := []Row{{ID: ids[0], By: DispatcherBy, Change: map[string]any{"add": "x"}}, {ID: ids[1], By: DispatcherBy, Change: map[string]any{"add": "x"}}}
	reordered := 0 // updated の順の最後が、回の順の最後と違った場面の数（性質が穴を通ったか）
	prop := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		clock := 0
		stamp := func() string {
			clock += r.Intn(2) // 同じ秒の書き換えも作る
			return fmt.Sprintf("2026-12-16T00:%02d:%02dZ", clock/60, clock%60)
		}
		kids := map[string]Issue{}
		set := func(id, status string) {
			kids[id]["status"], kids[id]["updated"] = status, stamp()
		}
		kids[ids[0]] = Issue{"id": ids[0], "parent": "D-0001", "profile": "codex-review", "status": "todo", "updated": stamp()}
		check := func(step string) bool {
			var tasks []Issue
			for _, id := range ids {
				if k, ok := kids[id]; ok {
					tasks = append(tasks, k)
				}
			}
			r.Shuffle(len(tasks), func(i, j int) { tasks[i], tasks[j] = tasks[j], tasks[i] }) // 一覧の順に頼らない
			picked := l.Reviewers(rows, tasks, parent)
			want := ""
			for _, id := range ids {
				if s := kids[id].Str("status"); s == "review" || s == "done" {
					want = id
				}
			}
			got := ""
			if len(picked) > 0 {
				got = picked[len(picked)-1]
			}
			if got != want {
				t.Logf("seed %d・%s: 照合が読む子 %q（want %q）%v", seed, step, got, want, tasks)
				return false
			}
			if last := byUpdated(tasks); want != "" && last != want {
				reordered++
			}
			return true
		}
		for n := 0; n < 14; n++ {
			var acts []func() string
			for _, id := range ids {
				k, ok := kids[id]
				if !ok {
					continue
				}
				switch k.Str("status") {
				case "todo":
					acts = append(acts, func() string { set(id, "doing"); return id + " が見始める" })
				case "doing":
					acts = append(acts, func() string { set(id, "review"); return id + " が返す" })
				case "review":
					acts = append(acts,
						func() string { set(id, "doing"); return id + " が直しに戻る" },
						func() string { set(id, "done"); return id + " を dispatcher が片付ける" })
				}
			}
			if _, ok := kids[ids[1]]; !ok && kids[ids[0]].Str("status") != "todo" && kids[ids[0]].Str("status") != "doing" {
				acts = append(acts, func() string {
					kids[ids[1]] = Issue{"id": ids[1], "parent": "D-0001", "profile": "codex-review", "status": "todo", "updated": stamp()}
					return ids[1] + " を作る"
				})
			}
			acts = append(acts, func() string {
				order := append([]string(nil), ids...)
				r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
				stop := r.Intn(len(order) + 1) // finish がこの数だけ done にしたところで落ちる
				for _, id := range order[:stop] {
					if k, ok := kids[id]; ok && k.Str("status") != "done" {
						set(id, "done")
					}
				}
				return fmt.Sprintf("元の課題の finish が子を %d 個片付けて落ちる", stop)
			})
			if !check(acts[r.Intn(len(acts))]()) {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 400, Rand: rand.New(rand.NewSource(3))}); err != nil {
		t.Fatal(err)
	}
	if reordered == 0 {
		t.Fatal("前提: updated の順の最後が回の順の最後と違う場面を 1 つも作れていない（性質が穴を通っていない）")
	}
}

// byUpdated は、返した（review・done の）子を updated の順（同じなら id の順）に並べた最後（前のバージョンの照合が読んだ子）。
func byUpdated(tasks []Issue) string {
	var xs []Issue
	for _, x := range tasks {
		if s := x.Str("status"); s == "review" || s == "done" {
			xs = append(xs, x)
		}
	}
	if len(xs) == 0 {
		return ""
	}
	sort.SliceStable(xs, func(i, j int) bool {
		if a, b := xs[i].Str("updated"), xs[j].Str("updated"); a != b {
			return a < b
		}
		return IDLess(xs[i].Str("id"), xs[j].Str("id"))
	})
	return xs[len(xs)-1].Str("id")
}

// 回の id の並べ方: 回の番号の順（r10 は r9 の後）、番号の書き方が違っても同じ元の課題の回、回の id でない子は前。
func TestRoundLess(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"D-0001-r1", "D-0001-r2", true},
		{"D-0001-r2", "D-0001-r1", false},
		{"D-0001-r9", "D-0001-r10", true},
		{"D-1-r3", "D-0001-r2", false},
		{"D-0002", "D-0001-r1", true},  // 回の id でない子は前
		{"D-0001-r1", "D-0002", false}, //
		{"D-0003", "D-0002", false},
		{"E-0001-r5", "D-0001-r1", true}, // ほかの元の課題の回の id は回の id でない子と同じに扱う
	}
	for _, c := range cases {
		if got := RoundLess("D-0001", c.a, c.b); got != c.want {
			t.Errorf("RoundLess(%s, %s) = %v（want %v）", c.a, c.b, got, c.want)
		}
	}
}

// 照合（Reviewers）が RoundLess で並べる: 一覧の順に依らず、回の id でない昔の子を前に、回の id を回の番号の順に（r10 は r9 の後）。
func TestReviewersOrderByRound(t *testing.T) {
	l := At(t.TempDir())
	if err := os.MkdirAll(l.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.Dir, "config.yaml"), []byte("version: 3\nchief_of_staff: t5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	parent := Issue{"id": "D-0001", "status": "doing", "profile": "claude"}
	kid := func(id, updated string) Issue {
		return Issue{"id": id, "parent": "D-0001", "profile": "codex-review", "status": "done", "updated": updated}
	}
	tasks := []Issue{kid("D-0001-r10", "2026-12-16T00:00:01Z"), kid("D-0002", "2026-12-16T00:00:09Z"), kid("D-0001-r9", "2026-12-16T00:00:05Z"), kid("D-0001-r2", "2026-12-16T00:00:08Z")}
	var rows []Row
	for _, x := range tasks {
		rows = append(rows, Row{ID: x.Str("id"), By: DispatcherBy, Change: map[string]any{"add": "x"}})
	}
	want := []string{"D-0002", "D-0001-r2", "D-0001-r9", "D-0001-r10"}
	if got := l.Reviewers(rows, tasks, parent); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("Reviewers = %v（want %v）", got, want)
	}
}
