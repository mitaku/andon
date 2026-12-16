package dispatcher

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"andon/internal/ledger"
	"andon/internal/prartifact"
)

// 子を起動する道は andon のバイナリだけを起動する（go test のバイナリを子に起動すると、検査を走らせ直してプロセスが増え続ける）。
// 名前が andon でない実行ファイルは打たない。
func TestSpawnPublishRefusesNonAndon(t *testing.T) {
	d := t.TempDir()
	mark := filepath.Join(d, "ran")
	bin := filepath.Join(d, "notandon")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ntouch "+mark+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	slot, err := os.Create(filepath.Join(d, "slot"))
	if err != nil {
		t.Fatal(err)
	}
	defer slot.Close()
	c := &Dispatcher{WS: d, Andon: bin, Log: io.Discard}
	c.spawnPublish(ledger.At(d), "S-0001", slot) // 返り値でなく、起動したかで見る
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(mark); err == nil {
		t.Errorf("andon でない実行ファイルを子に起動した")
	}
}

// dispatcher の標準エラーが管（パイプ）なら、切り離した子に渡さない。渡すと、出力を読み切る呼び手が子の終わりまで待つ。
func TestSpawnPublishDoesNotHoldPipe(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "andon")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nsleep 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	slot, err := os.Create(filepath.Join(d, "slot"))
	if err != nil {
		t.Fatal(err)
	}
	defer slot.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c := &Dispatcher{WS: d, Andon: bin, Log: w}
	c.spawnPublish(ledger.At(d), "S-0001", slot)
	w.Close()
	start := time.Now()
	done := make(chan struct{})
	go func() { io.Copy(io.Discard, r); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Errorf("子が管の書き口を持ち続け、呼び手が %s 待った", time.Since(start).Round(time.Second))
	}
}

// 出す課題の見分け（prartifact.Gated）は、gate を回す課題の見分け（gated）と同じ。片方だけ変えると、gate を回さない課題に
// 出すか、gate を回す課題に出さなくなる。
func TestPublishGatedMatchesGate(t *testing.T) {
	p := &project{}
	for _, iss := range []ledger.Issue{
		{"id": "S-0001", "repo": "github.com/example/app"},
		{"id": "S-0002"},
		{"id": "S-0003", "repo": "github.com/example/app", "parent": "S-0001", "profile": "codex-review"},
		{"id": "S-0004", "repo": "github.com/example/app", "profile": "codex-review"},
		{"id": "S-0005", "repo": "github.com/example/app", "profile": "chief-engineer"},
		{"id": "S-0006", "repo": "github.com/example/app", "deliverable": "candidates"},
		{"id": "S-0007", "repo": "github.com/example/app", "deliverable": "report"},
	} {
		if p.gated(iss) != prartifact.Gated(iss) {
			t.Errorf("%s: gate は %v、publish は %v", iss.Str("id"), p.gated(iss), prartifact.Gated(iss))
		}
	}
}
