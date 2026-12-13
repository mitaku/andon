package spawn

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// herdr-core 0.1.23 の crates/herdr-core/src/resume/protocol.rs の検査が載せている合図（署名の鍵 dummy-token-replace-me）。
// 同じ入力から同じ本体と署名を組めれば、herdr-core の決まりと合う（ADR-0082 決めたこと 3・受け入れ条件 1）。
const (
	vectorKey  = "dummy-token-replace-me"
	vectorTime = 1795543200
)

func TestResumeSignalMatchesHerdrCore(t *testing.T) {
	for _, c := range []struct {
		argv []string
		cwd  string
		body string
	}{
		{[]string{"lazygit"}, "/home/user/src/project",
			"pid=74877:time=1795543200:argv=bGF6eWdpdA==:cwd=L2hvbWUvdXNlci9zcmMvcHJvamVjdA==:mac=35cb909805c380336efd3689a125acc774a9dec8422a1d21492ebec06ca758e1"},
		{[]string{"nvim", "-S", "/home/user/.local/state/nvim/sessions/8f2c1d.vim"}, "",
			"pid=74877:time=1795543200:argv=bnZpbQ==,LVM=,L2hvbWUvdXNlci8ubG9jYWwvc3RhdGUvbnZpbS9zZXNzaW9ucy84ZjJjMWQudmlt:mac=9dbb99bfb856749a87563839d7ce9062818d78cf25909db93f309e0cd3b1909b"},
	} {
		got, err := ResumeSignal(vectorKey, 74877, time.Unix(vectorTime, 0), c.argv, c.cwd)
		if err != nil {
			t.Fatalf("%v: %v", c.argv, err)
		}
		if want := "\x1b]7577;" + c.body + "\a"; string(got) != want {
			t.Fatalf("%v の合図が herdr-core の見本と違う:\n got %q\nwant %q", c.argv, got, want)
		}
	}
	// 自分の確かめ: 鍵が違えば署名が変わる（見本と合うのは鍵を読んでいるから）
	other, err := ResumeSignal("other-token", 74877, time.Unix(vectorTime, 0), []string{"lazygit"}, "/home/user/src/project")
	if err != nil || bytes.Contains(other, []byte("35cb909805c380336efd3689a125acc774a9dec8422a1d21492ebec06ca758e1")) {
		t.Fatalf("鍵を替えても署名が同じ: %q %v", other, err)
	}
}

func TestResumeSignalRefuses(t *testing.T) {
	now := time.Unix(vectorTime, 0)
	many := make([]string, 65)
	for i := range many {
		many[i] = "a"
	}
	for name, c := range map[string]struct {
		token string
		pid   int
		argv  []string
		cwd   string
	}{
		"鍵が無い":         {"", 5, []string{"/opt/andon/bin/andon"}, "/workspace"},
		"pid が 0":      {"k", 0, []string{"/opt/andon/bin/andon"}, "/workspace"},
		"command が無い":  {"k", 5, nil, "/workspace"},
		"語が 65":        {"k", 5, many, "/workspace"},
		"頭が相対パス":       {"k", 5, []string{"./andon"}, "/workspace"},
		"頭が - で始まる":    {"k", 5, []string{"-a"}, "/workspace"},
		"制御文字":         {"k", 5, []string{"/opt/andon/bin/andon", "a\nb"}, "/workspace"},
		"作業フォルダが相対":    {"k", 5, []string{"/opt/andon/bin/andon"}, "workspace"},
		"列が 8192 を超える": {"k", 5, []string{"/opt/andon/bin/andon", strings.Repeat("a", 6200)}, "/workspace"},
	} {
		if sig, err := ResumeSignal(c.token, c.pid, now, c.argv, c.cwd); err == nil || sig != nil {
			t.Errorf("%s: 組んだ: %q", name, sig)
		}
	}
	// 自分の確かめ: 上限ちょうどの語の数と、上限の内の長さは組む
	if _, err := ResumeSignal("k", 5, now, many[:64], "/workspace"); err != nil {
		t.Fatalf("64 語を断った: %v", err)
	}
	if _, err := ResumeSignal("k", 5, now, []string{"/opt/andon/bin/andon", strings.Repeat("a", 5000)}, "/workspace"); err != nil {
		t.Fatalf("上限の内の長さを断った: %v", err)
	}
}

func TestArmResume(t *testing.T) {
	d := t.TempDir()
	tty := filepath.Join(d, "tty")
	oldTTY, oldOut := resumeTTY, resumeStdout
	t.Cleanup(func() { resumeTTY, resumeStdout = oldTTY, oldOut })
	resumeTTY = tty
	argv := []string{"/opt/andon/bin/andon", "dispatcher", "run"}

	// 鍵が空なら 1 バイトも書かない
	if err := os.WriteFile(tty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(ResumeKeyEnv, "")
	if err := ArmResume(42, argv, "/workspace"); !errors.Is(err, ErrNoResumeToken) {
		t.Fatalf("鍵が空のとき: %v", err)
	}
	if b, _ := os.ReadFile(tty); len(b) != 0 {
		t.Fatalf("鍵が空なのに書いた: %q", b)
	}

	t.Setenv(ResumeKeyEnv, vectorKey)
	if err := ArmResume(42, argv, "/workspace"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(tty)
	s := string(b)
	if !strings.HasPrefix(s, "\x1b]7577;pid=42:time=") || !strings.HasSuffix(s, "\a") ||
		!strings.Contains(s, ":argv=L29wdC9hbmRvbi9iaW4vYW5kb24=,ZGlzcGF0Y2hlcg==,cnVu:cwd=L3dvcmtzcGFjZQ==:mac=") {
		t.Fatalf("書いた列が違う: %q", s)
	}
	// 書いた列の署名が、本体と鍵から組み直したものと合う
	body := strings.TrimSuffix(strings.TrimPrefix(s, "\x1b]7577;"), "\a")
	at := strings.LastIndex(body, ":mac=")
	if at < 0 || body[at+5:] != resumeMAC(body[:at], vectorKey) {
		t.Fatalf("署名が合わない: %q", body)
	}

	// 制御端末も端末の標準出力も無ければ、書かずにエラー（呼ぶ側は起動を止めない）
	resumeTTY = filepath.Join(d, "no", "tty")
	resumeStdout = nil
	if err := ArmResume(42, argv, "/workspace"); err == nil {
		t.Fatal("書く端末が無いのにエラーにならない")
	}
}

func TestProcAge(t *testing.T) {
	// comm に空白と括弧を含む行も、最後の ')' から数える。starttime 5000 tick = 50 秒、uptime 80.5 秒 → 30.5 秒
	stat := "1234 (a) b (c)) S 1 1234 1234 0 -1 4194560 100 0 0 0 1 2 0 0 20 0 1 0 5000 1000 100 18446744073709551615"
	age, err := procAge(stat, "80.50 1000.00\n")
	if err != nil || age != 30500*time.Millisecond {
		t.Fatalf("procAge: %v %v", age, err)
	}
	for _, bad := range []string{"1234 a S", "1234 (a) S 1 2"} {
		if _, err := procAge(bad, "80.5 1"); err == nil {
			t.Fatalf("読めない stat を読んだ: %q", bad)
		}
	}
	if _, err := procAge(stat, ""); err == nil {
		t.Fatal("読めない uptime を読んだ")
	}
	// 本物の自分のプロセスは読める
	if a, err := ProcAge(os.Getpid()); err != nil || a < 0 {
		t.Fatalf("自分の ProcAge: %v %v", a, err)
	}
	if _, err := ProcAge(0); err == nil {
		t.Fatal("pid 0 を読んだ")
	}
}
