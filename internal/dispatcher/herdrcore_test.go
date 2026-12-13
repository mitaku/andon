package dispatcher

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeCore は --version に line を返す（fail なら 1 で終わる）herdr-core の偽物を path に置く。
func fakeCore(t *testing.T, path, version string, fail bool) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "#!/bin/sh\necho 'hc " + version + "'\n"
	if fail {
		body = "#!/bin/sh\nexit 1\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func leftovers(t *testing.T, home string) []string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(filepath.Dir(HerdrCoreCopy(home)), ".herdr-core-*"))
	return m
}

// ADR-0082 決めたこと 15・受け入れ条件 12: 実ファイルなら写しの置き場に同じ中身を置く。--version が通らないものは置かない。symlink・無いときは何もしない。
func TestKeepHerdrCore(t *testing.T) {
	home := t.TempDir()
	src, dst := HerdrCoreBin(home), HerdrCoreCopy(home)

	// 無い
	if v, err := KeepHerdrCore(home); err != nil || v != "" {
		t.Fatalf("無いのに v=%q err=%v", v, err)
	}

	// symlink（boot が種へ繋いだもの）
	seed := filepath.Join(home, "seed", "herdr-core")
	fakeCore(t, seed, "0.1.17", false)
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(seed, src); err != nil {
		t.Fatal(err)
	}
	if v, err := KeepHerdrCore(home); err != nil || v != "" {
		t.Fatalf("symlink を写した v=%q err=%v", v, err)
	}
	if _, err := os.Lstat(dst); err == nil {
		t.Fatal("symlink のときに写しを置いた")
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}

	// --version が通らない実ファイルは置かない
	fakeCore(t, src, "", true)
	if v, err := KeepHerdrCore(home); err == nil || v != "" {
		t.Fatalf("--version が通らないのに v=%q err=%v", v, err)
	}
	if _, err := os.Lstat(dst); err == nil {
		t.Fatal("--version が通らないものを置いた")
	}
	if l := leftovers(t, home); len(l) != 0 {
		t.Fatalf("一時のファイルが残った: %v", l)
	}

	// 実ファイルは同じ中身で写す
	fakeCore(t, src, "0.1.23", false)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(src, old, old); err != nil {
		t.Fatal(err)
	}
	v, err := KeepHerdrCore(home)
	if err != nil || v != "0.1.23" {
		t.Fatalf("v=%q err=%v", v, err)
	}
	a, _ := os.ReadFile(src)
	b, _ := os.ReadFile(dst)
	if !bytes.Equal(a, b) {
		t.Fatalf("写しの中身が違う: %q", b)
	}
	if st, _ := os.Stat(dst); st.Mode().Perm()&0o100 == 0 {
		t.Fatalf("写しが実行できない: %v", st.Mode())
	}
	if got, ok := HerdrCoreVersion(dst); !ok || VersionString(got) != "0.1.23" {
		t.Fatalf("写しの --version %v %v", got, ok)
	}
	if st, _ := os.Stat(src); !st.ModTime().Equal(old) {
		t.Fatal("App のファイルの時刻を変えた")
	}

	// 大きさも時刻も同じなら写し直さない
	if v, err := KeepHerdrCore(home); err != nil || v != "" {
		t.Fatalf("同じなのに写し直した v=%q err=%v", v, err)
	}

	// App が差し替えたら写し直す（mv で置くので時刻が変わる）
	fakeCore(t, src, "0.1.24", false)
	if v, err := KeepHerdrCore(home); err != nil || v != "0.1.24" {
		t.Fatalf("差し替えを写さない v=%q err=%v", v, err)
	}

	// 差し替えたものの --version が通らなければ、前の写しを残す
	fakeCore(t, src, "", true)
	if _, err := KeepHerdrCore(home); err == nil {
		t.Fatal("--version が通らないのに断らない")
	}
	if got, ok := HerdrCoreVersion(dst); !ok || VersionString(got) != "0.1.24" {
		t.Fatalf("前の写しを壊した: %v %v", got, ok)
	}
	if l := leftovers(t, home); len(l) != 0 {
		t.Fatalf("一時のファイルが残った: %v", l)
	}
}

// 実ファイルでないもの（フォルダ・FIFO）は写さず、止まらない。
func TestKeepHerdrCoreNotRegular(t *testing.T) {
	home := t.TempDir()
	src := HerdrCoreBin(home)
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if v, err := KeepHerdrCore(home); err != nil || v != "" {
		t.Fatalf("フォルダ v=%q err=%v", v, err)
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(src, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if v, err := KeepHerdrCore(home); err != nil || v != "" {
			t.Errorf("FIFO v=%q err=%v", v, err)
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("FIFO で止まった")
	}
	if _, err := os.Lstat(HerdrCoreCopy(home)); err == nil {
		t.Fatal("実ファイルでないものを写した")
	}
}

// 見回りの頭で写し、写せない理由は 1 行だけ出す。Home が空（検査の Dispatcher）なら何もしない。
func TestPassKeepsHerdrCore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home) // 巡の終わりの CPU の記録も一時の置き場に書く
	t.Setenv("XDG_STATE_HOME", "")
	var log bytes.Buffer
	c := &Dispatcher{WS: t.TempDir(), Log: &log, Home: home, Now: time.Now}
	fakeCore(t, HerdrCoreBin(home), "", true)
	c.herdrCore()
	c.herdrCore()
	if n := strings.Count(log.String(), "herdr-core を写せない"); n != 1 {
		t.Fatalf("写せない理由が %d 行: %q", n, log.String())
	}
	fakeCore(t, HerdrCoreBin(home), "0.1.23", false)
	c.Pass("")
	if !strings.Contains(log.String(), "App が置いた 0.1.23 を") {
		t.Fatalf("写した行が無い: %q", log.String())
	}
	if _, ok := HerdrCoreVersion(HerdrCoreCopy(home)); !ok {
		t.Fatal("見回りが写さない")
	}

	empty := &Dispatcher{WS: t.TempDir(), Log: &log}
	empty.herdrCore() // Home が空なら HOME を読まない
}

func TestHerdrCoreNewer(t *testing.T) {
	for _, c := range []struct {
		a, b [3]int
		want bool
	}{
		{[3]int{0, 1, 23}, [3]int{0, 1, 17}, true},
		{[3]int{0, 1, 17}, [3]int{0, 1, 17}, false},
		{[3]int{0, 1, 9}, [3]int{0, 1, 17}, false},
		{[3]int{1, 0, 0}, [3]int{0, 9, 99}, true},
		{[3]int{0, 2, 0}, [3]int{0, 10, 0}, false},
	} {
		if got := HerdrCoreNewer(c.a, c.b); got != c.want {
			t.Errorf("%v > %v = %v", c.a, c.b, got)
		}
	}
}
