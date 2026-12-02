// Package ghpr は gh pr list で repo のマージされた PR を読む。
package ghpr

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Limit は gh pr list に最初に渡す --limit。
const Limit = 1000

// Merged は gh pr list で repo（<owner>/<repo>）のマージされた PR を fields の欄で全部読み、gh の出力をそのまま返す。
// gh は新しい順に --limit 件で切るので、返った件数が --limit に届いたら、その外がまだあるとみて上限を倍にして読み直す。
// 出力が配列として読めなければ、そのまま返す（読めないことは呼び出し元が言う）。
func Merged(gh func(args ...string) ([]byte, error), repo, fields string) ([]byte, error) {
	for limit := Limit; ; limit *= 2 {
		b, err := gh("pr", "list", "--repo", repo, "--state", "merged", "--limit", strconv.Itoa(limit), "--json", fields)
		if err != nil {
			return nil, err
		}
		var l []json.RawMessage
		if json.Unmarshal(b, &l) != nil || len(l) < limit {
			return b, nil
		}
	}
}

// ContainsRef は本文 body に ref（owner/repo#n か PR の URL）が、続く数字なしで現れるか（#12 は #123 に当たらない）。
// retro と measure が revert の PR の本文から元の PR を探すのに使う。
func ContainsRef(body, ref string) bool {
	for i := 0; ; {
		j := strings.Index(body[i:], ref)
		if j < 0 {
			return false
		}
		k := i + j + len(ref)
		if k == len(body) || body[k] < '0' || body[k] > '9' {
			return true
		}
		i = k
	}
}
