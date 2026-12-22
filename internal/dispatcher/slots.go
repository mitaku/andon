package dispatcher

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"andon/internal/waiting"
)

// slotsEvery は並行の枠の数を記録する間（docs/dispatcher.md §2.20）。CPU の記録（cpuEvery）と並べて読めるよう、同じ長さにする。
const slotsEvery = 5 * time.Minute

// SlotsLine は並行の枠の記録の 1 行。枠の欄は andon waiting list --json の slots と同じ名前と数え方。
// Warn は数えるのを止めずに飛ばしたものの理由（読めない project.json・issue.yaml など）で、ある行の数は実際と違いうる。
type SlotsLine struct {
	At string `json:"at"`
	waiting.Slots
	Warn []string `json:"warn,omitempty"`
}

// SlotsPath は並行の枠の記録の置き場（控えの横。docs/dispatcher.md §2.20）。
func SlotsPath(slug string) string {
	return strings.TrimSuffix(StatePath(slug), ".json") + ".slots.jsonl"
}

// recordSlots は、このプロジェクトの前の記録から slotsEvery たっていれば、枠の数を 1 行足す（docs/dispatcher.md §2.20・§7.2 #37）。
// 記録するだけで、上限も起動も変えない。chief_of_staff の無い kanban は見回らないので記録もしない。
// 失敗はログに 1 行（同じ理由が続く間は 1 行）で、巡は止めない。
func (p *project) recordSlots(at time.Time) {
	if p.l.ChiefOfStaff() == "" {
		return
	}
	reason := ""
	if err := writeSlots(p.l.Root, SlotsPath(p.l.Slug), at.UTC()); err != nil {
		reason = fmt.Sprintf("並行の枠の数を記録できない（巡は続ける。次の巡で記録し直す）: %v", err)
	}
	p.idleOnce("slots-record", reason)
}

// writeSlots は path の最後の行の at から slotsEvery たっていれば、root の枠を数えて 1 行足す。
// 最後の行が読めないときと、その at が今より後（時計が戻った）のときは、待たずに足す。
func writeSlots(root, path string, at time.Time) error {
	last, whole, err := lastSlots(path)
	if err != nil {
		return err
	}
	if !at.Before(last) && at.Sub(last) < slotsEvery {
		return nil
	}
	res, warn, err := waiting.Read(root, at)
	if err != nil {
		return err
	}
	b, err := json.Marshal(SlotsLine{At: at.Format(time.RFC3339), Slots: res.Slots, Warn: warn})
	if err != nil {
		return err
	}
	lines := [][]byte{b}
	if !whole {
		lines = [][]byte{nil, b} // 書きかけで終わった行を改行で閉じ、次の行を巻き込ませない
	}
	return appendLines(path, lines)
}

// slotsTail は最後の行を探すために末尾から読む量。
const slotsTail = 64 << 10

// lastSlots は path の最後の行の at（ファイルが無い・行が読めないならゼロ値）と、末尾が改行で終わっているかを返す。
func lastSlots(path string) (at time.Time, whole bool, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, true, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	defer f.Close() //nolint:errcheck // 読むだけ
	fi, err := f.Stat()
	if err != nil {
		return time.Time{}, false, err
	}
	tail := make([]byte, min(fi.Size(), slotsTail))
	if _, err := f.ReadAt(tail, fi.Size()-int64(len(tail))); err != nil {
		return time.Time{}, false, err
	}
	if len(tail) == 0 {
		return time.Time{}, true, nil
	}
	whole = tail[len(tail)-1] == '\n'
	tail = bytes.TrimSuffix(tail, []byte("\n"))
	var l SlotsLine
	if json.Unmarshal(tail[bytes.LastIndexByte(tail, '\n')+1:], &l) != nil {
		return time.Time{}, whole, nil
	}
	at, err = time.Parse(time.RFC3339, l.At)
	if err != nil {
		return time.Time{}, whole, nil //nolint:nilerr // at の読めない行は、読めない行と同じに扱う
	}
	return at, whole, nil
}
