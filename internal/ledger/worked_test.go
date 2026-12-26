package ledger

import (
	"testing"
	"time"
)

// 段→分は small 30・medium 60・large 90 で、知らない値は 0（contract.md §2 の表。ADR-0014 決めたこと 3・12）。
func TestEstimateMinutes(t *testing.T) {
	for v, want := range map[string]int{"small": 30, "medium": 60, "large": 90, "": 0, "中": 0, "Medium": 0} {
		if got := EstimateMinutes(v); got != want {
			t.Errorf("EstimateMinutes(%q) = %d, want %d", v, got, want)
		}
	}
}

// 実働は doing の区間から、自分の問い・レビュー待ち・死んでいた区間を引いた分（ADR-0014 受け入れ条件 2。ADR-0014 決めたこと 5・11）。
func TestWorked(t *testing.T) {
	base := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	row := func(m int, by, id string, change map[string]any) Row {
		return Row{At: at(m).Format(time.RFC3339), By: "terminal:" + by, ID: id, Change: change}
	}
	st := func(m int, by, s string) Row { return row(m, by, "A-0001", map[string]any{"status": s}) }
	q := func(m int, by string, n float64, s string) Row {
		return row(m, by, "A-0001", map[string]any{"question": n, "status": s})
	}
	issues := []Issue{
		{"id": "A-0001", "profile": "claude"},
		{"id": "A-0001-r1", "parent": "A-0001", "profile": "codex-review"},
		{"id": "A-0002", "parent": "A-0001", "profile": "claude"},
	}
	cases := []struct {
		name string
		rows []Row
		gone []int
		now  int
		want int
	}{
		{"待ち無し", []Row{
			row(0, "cos", "A-0001", map[string]any{"add": "タイトル"}),
			st(5, "w", "doing"), st(45, "w", "review"),
		}, nil, 100, 40},
		{"doing のまま今まで", []Row{st(0, "w", "doing")}, nil, 25, 25},
		{"自分の問いが open のまま", []Row{
			st(0, "w", "doing"), q(10, "w", 1, "open"),
		}, nil, 50, 10},
		{"自分の問いが答えられて閉じた", []Row{
			st(0, "w", "doing"), q(10, "w", 1, "open"), q(30, "cos", 1, "answered"), q(30, "cos", 1, "received"),
			st(60, "w", "review"),
		}, nil, 100, 40},
		{"Chief of Staff の問いは待ちに数えない", []Row{
			st(0, "w", "doing"), q(10, "cos", 1, "open"), st(40, "w", "review"),
		}, nil, 100, 40},
		{"gate の問いが open のまま doing で働いた（A-0005 の形）", []Row{
			st(0, "w", "doing"), st(20, "w", "review"),
			q(21, "dispatcher", 1, "open"),
			st(60, "w", "doing"), st(90, "w", "review"),
			q(200, "cos", 1, "answered"),
		}, nil, 300, 50},
		{"レビュアーの子課題が add から review まで", []Row{
			st(0, "w", "doing"),
			row(20, "dispatcher", "A-0001-r1", map[string]any{"add": "A-0001 のレビュー（1 回目）"}),
			row(21, "r", "A-0001-r1", map[string]any{"status": "doing", "agent": "r"}),
			row(35, "r", "A-0001-r1", map[string]any{"status": "review"}),
			row(36, "dispatcher", "A-0002", map[string]any{"add": "別の子"}),
			row(37, "x", "A-0002", map[string]any{"status": "review"}),
			st(50, "w", "review"),
		}, nil, 100, 35},
		{"レビュアーの結果を待ったまま", []Row{
			st(0, "w", "doing"),
			row(20, "dispatcher", "A-0001-r1", map[string]any{"add": "A-0001 のレビュー（1 回目）"}),
		}, nil, 60, 20},
		{"死んでいた区間（Gone から resume の agent の行まで）", []Row{
			st(0, "w", "doing"),
			row(90, "cos", "A-0001", map[string]any{"agent": "w2"}),
			st(120, "w2", "review"),
		}, []int{30}, 200, 60},
		{"死んだまま", []Row{st(0, "w", "doing")}, []int{30}, 100, 30},
		{"待ちが重なっても1回だけ引く", []Row{
			st(0, "w", "doing"), q(10, "w", 1, "open"),
			row(20, "dispatcher", "A-0001-r1", map[string]any{"add": "A-0001 のレビュー（1 回目）"}),
			q(30, "cos", 1, "answered"),
			row(40, "r", "A-0001-r1", map[string]any{"status": "review"}),
			st(60, "w", "review"),
		}, nil, 100, 30},
		{"doing の行が2本（入りは最初の1本）", []Row{
			row(0, "cos", "A-0001", map[string]any{"status": "doing", "agent": "w"}),
			row(1, "w", "A-0001", map[string]any{"status": "doing", "agent": "w"}),
			st(30, "w", "review"),
		}, nil, 100, 30},
		{"done → todo → doing は数え直し", []Row{
			st(0, "w", "doing"), st(30, "w", "review"), st(40, "cos", "done"),
			st(100, "cos", "todo"), st(110, "w", "doing"), st(130, "w", "review"),
		}, nil, 200, 20},
		{"review → doing の直しは足す", []Row{
			st(0, "w", "doing"), st(30, "w", "review"), st(50, "w", "doing"), st(60, "w", "review"),
		}, nil, 200, 40},
	}
	for _, c := range cases {
		var gone []Dead
		for _, g := range c.gone {
			gone = append(gone, Dead{From: at(g), Seen: at(g)})
		}
		if got := Worked(c.rows, issues, "A-0001", "cos", gone, at(c.now)); got != time.Duration(c.want)*time.Minute {
			t.Errorf("%s: Worked = %v, want %dm", c.name, got, c.want)
		}
	}
}

// 待ちの内訳は種類ごとに doing の区間の中だけを数え、種類の間の重なりはそれぞれに数える。実働は Worked と同じ。
func TestWorkedWaits(t *testing.T) {
	base := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	row := func(m int, by, id string, change map[string]any) Row {
		return Row{At: at(m).Format(time.RFC3339), By: "terminal:" + by, ID: id, Change: change}
	}
	st := func(m int, s string) Row { return row(m, "w", "A-0001", map[string]any{"status": s}) }
	q := func(m int, by string, s string) Row {
		return row(m, by, "A-0001", map[string]any{"question": 1.0, "status": s})
	}
	issues := []Issue{{"id": "A-0001", "profile": "claude"}, {"id": "A-0001-r1", "parent": "A-0001", "profile": "codex-review"}}
	rows := []Row{
		st(0, "doing"), q(10, "w", "open"),
		row(20, "dispatcher", "A-0001-r1", map[string]any{"add": "A-0001 のレビュー（1 回目）"}),
		q(30, "cos", "answered"),
		row(40, "r", "A-0001-r1", map[string]any{"status": "review"}),
		st(60, "review"), // 70 分に死んだ区間は次の agent の行（130 分）までで、doing の外の 70〜100 分は数えない
		st(100, "doing"),
		row(130, "cos", "A-0001", map[string]any{"agent": "w2"}),
		st(150, "review"),
	}
	gone := []Dead{{From: at(70), Seen: at(70)}, {From: at(110), Seen: at(110)}}
	worked, w := WorkedWaits(rows, issues, "A-0001", "cos", gone, at(200))
	if want := Worked(rows, issues, "A-0001", "cos", gone, at(200)); worked != want {
		t.Errorf("WorkedWaits の実働 %v が Worked %v と違う", worked, want)
	}
	if worked != 50*time.Minute {
		t.Errorf("実働 = %v, want 50m", worked)
	}
	if w.Question != 20*time.Minute || w.Review != 20*time.Minute || w.Gone != 30*time.Minute {
		t.Errorf("待ちの内訳 = %+v, want 問い 20m・レビュー 20m・死んでいた 30m", w)
	}
}

// セルごと止まった死は、止まる前に生きていた最後の時刻から、再開のあとの起動し直しまでを引く。止まる前の自分の agent の行（始まりと
// 同じ時刻の kanban start など）では閉じない。始まりの無い控え（ふだんの死・前のバージョン）は、見た時刻から引く。
func TestWorkedAcrossCellStop(t *testing.T) {
	base := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	row := func(m int, by string, change map[string]any) Row {
		return Row{At: at(m).Format(time.RFC3339), By: "terminal:" + by, ID: "A-0001", Change: change}
	}
	rows := []Row{
		row(0, "w", map[string]any{"status": "doing", "agent": "w"}),
		row(10, "w", map[string]any{"status": "doing", "agent": "w"}),
		row(4332, "dispatcher", map[string]any{"agent": "w2"}), // 3 日止まったあとの起動し直し
		row(4352, "w2", map[string]any{"status": "review"}),
	}
	ms := func(m int) int64 { return at(m).UnixMilli() }
	for _, c := range []struct {
		name     string
		dead     Dead
		worked   int
		deadMins int
	}{
		{"セルごと止まった", DeadAt("w", ms(4331), ms(10)), 30, 4322},
		{"始まりの無い控え", DeadAt("w", ms(4331), 0), 4351, 1},
		{"始まりが見た時刻より後の控え", DeadAt("w", ms(4331), ms(4340)), 4351, 1},
		{"見た時刻と同じ秒に起動し直した", DeadAt("w", ms(4332)+900, 0), 4352, 0},
		{"見た時刻と同じ秒に起動し直した（始まりつき）", DeadAt("w", ms(4332)+900, ms(10)), 30, 4322},
		{"自分の agent の行と同じ秒に死んだ", DeadAt("w", ms(10)+500, 0), 30, 4322},
	} {
		worked, w := WorkedWaits(rows, nil, "A-0001", "cos", []Dead{c.dead}, at(5000))
		if worked.Round(time.Minute) != time.Duration(c.worked)*time.Minute || w.Gone.Round(time.Minute) != time.Duration(c.deadMins)*time.Minute {
			t.Errorf("%s: 実働 %v・死んでいた %v, want %dm・%dm", c.name, worked, w.Gone, c.worked, c.deadMins)
		}
	}
}
