package agy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	convA = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	convB = "11111111-2222-4333-8444-555555555555"
)

func putRecord(t *testing.T, home, body string) {
	t.Helper()
	p := LastConversationsPath(home)
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func putConversation(t *testing.T, home, id string, at time.Time) {
	t.Helper()
	p := ConversationPath(home, id)
	os.MkdirAll(filepath.Dir(p), 0o700)
	os.WriteFile(p, nil, 0o600)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

// ADR-0070 決めたこと 29: 作業フォルダが symlink を通るとき、そのままのパスか解いたパスのキーの id を引く。2 つのキーが
// 別の会話を指せば、どちらとも決めずに止まる。since が零なら時刻を比べない。
func TestConversationWorkspaces(t *testing.T) {
	tmp := t.TempDir()
	home, real := filepath.Join(tmp, "home"), filepath.Join(tmp, "real", "S-0007")
	os.MkdirAll(real, 0o755)
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(filepath.Join(tmp, "real"), link); err != nil {
		t.Skip(err)
	}
	dir := filepath.Join(link, "S-0007")
	old := time.Now().Add(-time.Hour)
	putConversation(t, home, convA, old)
	putConversation(t, home, convB, old)

	putRecord(t, home, `{"`+real+`": "`+convA+`"}`)
	if id, err := Conversation(home, dir, time.Time{}); id != convA || err != nil {
		t.Fatalf("解いたパスのキーを引かない・since が零で時刻を比べた: %q %v", id, err)
	}
	putRecord(t, home, `{"`+dir+`": "`+convA+`", "`+real+`": "`+convA+`"}`)
	if id, err := Conversation(home, dir, old.Add(-time.Minute)); id != convA || err != nil {
		t.Fatalf("2 つのキーが同じ会話: %q %v", id, err)
	}
	putRecord(t, home, `{"`+dir+`": "`+convA+`", "`+real+`": "`+convB+`"}`)
	if id, err := Conversation(home, dir, time.Time{}); id != "" || err == nil || !strings.Contains(err.Error(), "別の会話") {
		t.Fatalf("2 つのキーが別の会話を指すのに引いた: %q %v", id, err)
	}
	// 本体がフォルダ: ファイルでないので止まる
	putRecord(t, home, `{"`+dir+`": "`+convB+`"}`)
	os.Remove(ConversationPath(home, convB))
	os.MkdirAll(ConversationPath(home, convB), 0o700)
	if id, err := Conversation(home, dir, time.Time{}); id != "" || err == nil || !strings.Contains(err.Error(), "ファイルでない") {
		t.Fatalf("本体がフォルダなのに引いた: %q %v", id, err)
	}
}
