package digest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// stoppedOver は、CPU の記録の行の間がこれを超えて空いたら、セルか dispatcher が止まっていたと読む長さ（記録の周期 5 分の 3 回ぶん。ADR-0090 決めたこと 7）。
const stoppedOver = 15 * time.Minute

const cpuSource = "セルの CPU の記録"

// stoppedKind は 1 枚の行の種類。記録は dispatcher が書くので、空いた区間だけでは、セルごと止まったのか dispatcher だけが止まったのかを見分けられない。
const stoppedKind = "セルか dispatcher が止まっていた"

// Stop はセルか dispatcher が止まっていた区間（docs/dispatcher.md §2.16 の記録の、止まる前の最後の行から戻ったあとの最初の行まで）。
type Stop struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Minutes int    `json:"minutes"`
}

// stopped は期間に終わった（記録が戻った）区間を古い順に返す。終わりで切るので、前のダイジェストの前から続く区間も、始まりを切らずに
// どれか 1 枚だけに載る。記録が無い・読めないときは区間を出さず、skipped に 1 行足す。
func (c *collector) stopped(since, now time.Time) []Stop {
	out := []Stop{}
	if c.env.CPU == "" {
		return out
	}
	const none = "止まっていた区間を数えていない"
	ents, err := os.ReadDir(c.env.CPU)
	if errors.Is(err, fs.ErrNotExist) {
		c.skip(cpuSource, "記録の置き場が無い（%s）", none)
		return out
	}
	if err != nil {
		c.skip(cpuSource, "読めない（%s）: %v", none, err)
		return out
	}
	var rows []time.Time
	broken := 0
	for _, e := range ents {
		day, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if _, err := time.Parse("2006-01-02", day); !ok || err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.env.CPU, e.Name()))
		if err != nil {
			// 1 日ぶんが欠けると、動いていた日を止まっていた区間に数えるので、ほかの日も数えない
			c.skip(cpuSource, "%s が読めない（%s）: %v", e.Name(), none, err)
			return out
		}
		for _, line := range bytes.Split(b, []byte("\n")) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var row struct {
				At time.Time `json:"at"`
			}
			if json.Unmarshal(line, &row) != nil || row.At.IsZero() {
				broken++
				continue
			}
			if !row.At.After(now) {
				rows = append(rows, row.At.UTC())
			}
		}
	}
	if broken > 0 {
		// 電源が落ちると書きかけの行が残りうる。その止まりを隠さないよう、読めた行の間は数える
		c.skip(cpuSource, "読めない行が %d 行ある（読めた行の間で、止まっていた区間を数えた）", broken)
	}
	if len(rows) == 0 {
		c.skip(cpuSource, "読める行が無い（%s）", none)
		return out
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Before(rows[j]) })
	if rows[0].Sub(since) > stoppedOver {
		// 記録は 14 日で消えるので、それより長く止まると始まりの行が残らない
		c.skip(cpuSource, "%s より前の行が無い（その前に止まっていたかは分からない）", rows[0].Format(timeLayout))
	}
	if last := rows[len(rows)-1]; now.Sub(last) > stoppedOver {
		// 記録が書けていないか、セルが戻ってまだ 1 行も書かれていない。戻ったあとの行が書かれれば、次の 1 枚に区間が載る
		c.skip(cpuSource, "%s より後の行が無い（そのあとに止まっていたかは分からない）", last.Format(timeLayout))
	}
	for i := 1; i < len(rows); i++ {
		from, to := rows[i-1], rows[i]
		if to.After(since) && to.Sub(from) > stoppedOver {
			out = append(out, Stop{From: from.Format(timeLayout), To: to.Format(timeLayout), Minutes: int(to.Sub(from) / time.Minute)})
		}
	}
	return out
}

// stopLength は止まっていた長さ（1 時間に満たなければ分だけ）。
func stopLength(minutes int) string {
	if minutes < 60 {
		return fmt.Sprintf("%d 分", minutes)
	}
	return fmt.Sprintf("%d 時間 %d 分", minutes/60, minutes%60)
}
