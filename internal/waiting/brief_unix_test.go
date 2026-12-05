//go:build unix

package waiting

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 依頼書が普通のファイルでない（FIFO・装置を指す symlink）と、読むと止まるか際限なく読む。andon waiting list と dispatcher を止めないよう、
// 普通のファイルでない依頼書は読まずに行だけを出す。大きすぎる依頼書は頭だけを読む。
func TestTaskBriefNotRegular(t *testing.T) {
	f := newFake(t, 4)
	f.issue("S-0001", "todo", "who: person", "only_owner: FIFO の依頼書")
	if err := os.MkdirAll(filepath.Join(f.root, "kanban/issues/S-0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(f.root, "kanban/issues/S-0001/brief.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.issue("S-0002", "todo", "who: person", "only_owner: 装置を指す依頼書")
	if err := os.Symlink("/dev/zero", filepath.Join(f.root, "kanban/issues/S-0002/brief.md")); err != nil {
		t.Fatal(err)
	}
	f.issue("S-0003", "todo", "who: person", "only_owner: 大きすぎる依頼書")
	f.write("kanban/issues/S-0003/brief.md", "https://example.com/head "+strings.Repeat("あ", maxBriefBytes))
	done := make(chan Result, 1)
	go func() { done <- f.read() }()
	select {
	case r := <-done:
		want(t, r, "S-0001=task", "S-0002=task", "S-0003=task")
		for _, it := range r.Items {
			switch it.ID {
			case "S-0001", "S-0002":
				if it.Steps != "" || it.Links != nil {
					t.Errorf("%s = %+v, want 普通のファイルでない依頼書は読まない", it.ID, it)
				}
			case "S-0003":
				if !strings.HasSuffix(it.Steps, stepsCut) || len(it.Links) != 1 {
					t.Errorf("大きすぎる依頼書 = steps %d 文字・links %q, want 頭だけを読んで切る", len([]rune(it.Steps)), it.Links)
				}
			}
		}
	case <-time.After(10 * time.Second):
		t.Fatal("普通のファイルでない依頼書を読んで止まった")
	}
}

// 開く口そのものが、FIFO を書き手を待たずに開いて断る。見てから開くまでの差し替えは TestOpenRegularSwapped が見る。
func TestOpenRegularFIFO(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "brief.md")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(dir, "plain.md")
	if err := os.WriteFile(plain, []byte("手順\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		fh, err := openRegular(fifo)
		if err == nil {
			fh.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("FIFO を普通のファイルとして開いた")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("FIFO を開くところで止まった")
	}
	// 同じ口が普通のファイルは開いて読める
	b, err := readBrief(plain)
	if err != nil || string(b) != "手順\n" {
		t.Fatalf("普通のファイルを読めない: %q %v", b, err)
	}
}

// 普通のファイルと見たあとに FIFO へ差し替えられても止まらない。依頼書のパスの先を普通のファイルと FIFO の間で差し替え続けながら
// 開き続ける。開いてから開いたものを見る今の形は止まらない。開く前に os.Stat で見てから os.Open する形は、見てから開くまでに
// FIFO へ差し替わった回に、書き手を待って開くところで止まる。
func TestOpenRegularSwapped(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.md")
	if err := os.WriteFile(plain, []byte("手順\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "brief.md")
	if err := os.Symlink(plain, link); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	swapped := make(chan error, 1)
	go func() {
		next := filepath.Join(dir, "next")
		for i := 0; ; i++ {
			select {
			case <-stop:
				swapped <- nil
				return
			default:
			}
			to := plain
			if i%2 == 1 {
				to = fifo
			}
			os.Remove(next) //nolint:errcheck // 前の回の残り。無くてよい
			if err := os.Symlink(to, next); err != nil {
				swapped <- err
				return
			}
			if err := os.Rename(next, link); err != nil { // 差し替えは一度に起きる（開く側は先が無い回を見ない）
				swapped <- err
				return
			}
		}
	}()
	type result struct{ opened, refused int }
	done := make(chan result, 1)
	go func() {
		var r result
		for end := time.Now().Add(time.Second); time.Now().Before(end); {
			fh, err := openRegular(link)
			if err != nil {
				r.refused++
				continue
			}
			b, _ := io.ReadAll(fh)
			fh.Close()
			if string(b) != "手順\n" {
				t.Errorf("普通のファイルとして返したものの中身 = %q", b)
			}
			r.opened++
		}
		done <- r
	}()
	select {
	case r := <-done:
		close(stop)
		if err := <-swapped; err != nil {
			t.Fatal(err)
		}
		// 差し替えが開く口の両方の道を通したこと（どちらかが 0 なら、差し替えの競合を何も見ていない）
		if r.opened == 0 || r.refused == 0 {
			t.Fatalf("開いた %d 回・断った %d 回。差し替えが両方の道を通していない", r.opened, r.refused)
		}
	case <-time.After(10 * time.Second):
		close(stop)
		// 止まった開く口を、書き手として開いて放す
		if w, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close()
		}
		t.Fatal("普通のファイルと見たあとに FIFO へ差し替わった依頼書を開くところで止まった")
	}
}
