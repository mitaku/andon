package triage

import (
	"os"
	"testing"
)

// TestMain は GHQ_ROOT を空の一時の置き場に向ける。apply は足す担当の課題の repo の clone（GHQ_ROOT の下。無ければ ghq root の下）で
// 決定の記録の置き場を読むので、向けないとセルの本物の clone で git fetch を打つ。clone を置く検査は自分で t.Setenv する。
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "triage-ghq")
	if err != nil {
		panic(err)
	}
	os.Setenv("GHQ_ROOT", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
