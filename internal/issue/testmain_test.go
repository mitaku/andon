package issue

import (
	"os"
	"testing"
)

// TestMain は、場面のテストが焼いた andon（reviewloop_test.go の builtAndon）の置き場を、全部のテストのあとに消す。
func TestMain(m *testing.M) {
	code := m.Run()
	if andonDir != "" {
		os.RemoveAll(andonDir)
	}
	os.Exit(code)
}
