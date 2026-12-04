package agy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// LastConversationsPath は、agy が起動したフォルダごとに最後の会話の id を控える JSON（事実 40。agy の内部の形で、
// 公式の文書に無い。agy 1.5.21 では {"<フォルダのパス>": "<会話の id>", ...}）。
func LastConversationsPath(home string) string {
	return filepath.Join(home, ".gemini", "antigravity-cli", "cache", "last_conversations.json")
}

// ConversationPath は会話の本体のファイル（id は UUID の形を確かめてから渡す）。
func ConversationPath(home, id string) string {
	return filepath.Join(home, ".gemini", "antigravity-cli", "conversations", id+".db")
}

// conversationRe は会話の id の形（小文字の UUID）。
var conversationRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Conversation は、作業フォルダ dir で最後に動いた agy の会話の id を、agy の記録から引く（ADR-0070 決めたこと 29）。
// 記録のキーが dir（か symlink を解いたパス）と字で同じものだけを見る（頭が当たるだけのキーは引かない）。次の全部が
// 成り立つときだけ id を返し、どれかが成り立たなければ理由を誤りで返す: id が UUID の形、会話の本体のファイルが在る、
// 本体のファイルの最後に変わった時刻が since より新しい（since が零なら、この確かめを飛ばす）。
// 読むのはキーと id と本体のファイルの時刻だけで、agy の記録には何も書かない。
func Conversation(home, dir string, since time.Time) (string, error) {
	file := LastConversationsPath(home)
	b, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("agy の記録 %s が無い", file)
	case err != nil:
		return "", fmt.Errorf("agy の記録 %s を読めない: %v", file, err)
	}
	var pairs map[string]json.RawMessage
	if err := json.Unmarshal(b, &pairs); err != nil {
		return "", fmt.Errorf("agy の記録 %s が JSON として読めない（フォルダから会話の id への object でない）: %v", file, err)
	}
	id, key := "", ""
	for _, d := range Workspaces(dir) {
		raw, ok := pairs[d]
		if !ok {
			continue
		}
		var v string
		if json.Unmarshal(raw, &v) != nil || !conversationRe.MatchString(v) {
			return "", fmt.Errorf("agy の記録 %s のキー %s の値が UUID の形でない: %s", file, d, raw)
		}
		if id != "" && v != id {
			return "", fmt.Errorf("agy の記録 %s のキー %s と %s が別の会話（%s と %s）を指す", file, key, d, id, v)
		}
		id, key = v, d
	}
	if id == "" {
		return "", fmt.Errorf("agy の記録 %s に作業フォルダ %s のキーが無い", file, dir)
	}
	body := ConversationPath(home, id)
	fi, err := os.Stat(body)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("agy の会話 %s の本体のファイル %s が無い", id, body)
	case err != nil:
		return "", fmt.Errorf("agy の会話 %s の本体のファイル %s を読めない: %v", id, body, err)
	case !fi.Mode().IsRegular():
		return "", fmt.Errorf("agy の会話 %s の本体 %s がファイルでない", id, body)
	}
	if !since.IsZero() && !fi.ModTime().After(since) {
		return "", fmt.Errorf("agy の会話 %s の本体のファイルが最後に変わった時刻 %s が、この課題の最後の続きからでない起動 %s より新しくない（その起動の会話の対がまだ書かれていない）",
			id, fi.ModTime().UTC().Format(time.RFC3339), since.UTC().Format(time.RFC3339))
	}
	return id, nil
}
