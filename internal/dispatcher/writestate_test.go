package dispatcher

import (
	"os"
	"path/filepath"
	"testing"
)

// dispatcher の控えは、決まった一時の名前（<path>.tmp）に前もって置かれた symlink を辿って、置き場の外を書き換えない。
func TestStateWritesSkipPlacedLinks(t *testing.T) {
	d := t.TempDir()
	t.Setenv("ANDON_WORKSPACE", d)
	t.Setenv("HOME", d)
	t.Setenv("XDG_STATE_HOME", filepath.Join(d, "state"))
	cpu := filepath.Join(d, "cpu")
	for _, c := range []struct {
		name, path string
		write      func() error
	}{
		{"控え", StatePath("demo"), func() error { return (&State{}).Save("demo") }},
		{"memory の記録", MemoryPath(), func() error { return Memory{}.Save() }},
		{"CPU の前の記録", filepath.Join(cpu, ".last.json"), func() error { return writeCPULast(cpu, cpuLast{}) }},
	} {
		victim := filepath.Join(t.TempDir(), "victim")
		if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(victim, c.path+".tmp"); err != nil {
			t.Fatal(err)
		}
		if err := c.write(); err != nil {
			t.Errorf("%s: 書けない: %v", c.name, err)
		}
		if b, _ := os.ReadFile(victim); string(b) != "keep" {
			t.Errorf("%s: symlink を辿って置き場の外を書き換えた: %q", c.name, b)
		}
		if fi, err := os.Lstat(c.path); err != nil || !fi.Mode().IsRegular() {
			t.Errorf("%s: 通常のファイルが無い: %v %v", c.name, fi, err)
		}
	}
}
