package launch

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// LastStarted は起動の記録 path のうち、起動のしかたが続きからでない（resume でない）最後の行の at を返す
// （ADR-0070 決めたこと 29。続きから起動する会話が、その起動より後に動いたかを比べる）。記録が無いか、続きからでない
// 起動の行が無ければ ok は false。読めない・JSON でない行・at が時刻でない行があれば誤りを返す（古い時刻で比べない）。
func LastStarted(path string) (at time.Time, ok bool, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64*1024), len(b)+1)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var r struct {
			At     string `json:"at"`
			Launch string `json:"launch"`
		}
		if err := json.Unmarshal(line, &r); err != nil {
			return time.Time{}, false, fmt.Errorf("%s の %d 行目が JSON でない: %v", path, n, err)
		}
		if r.Launch == LaunchResume {
			continue
		}
		t, err := time.Parse(time.RFC3339, r.At)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("%s の %d 行目の at が時刻でない: %q", path, n, r.At)
		}
		at, ok = t, true
	}
	if err := sc.Err(); err != nil {
		return time.Time{}, false, err
	}
	return at, ok, nil
}
