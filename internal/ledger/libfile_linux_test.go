//go:build linux

package ledger

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// libKanban は issues/S-0001/library/batch.jsonl を持つ一時の kanban と、外の記録を持つ外のフォルダを作る。
func libKanban(t *testing.T) (kanban, out string) {
	t.Helper()
	kanban = filepath.Join(t.TempDir(), "kanban")
	out = filepath.Join(t.TempDir(), "outside")
	for p, body := range map[string]string{
		filepath.Join(kanban, "issues", "S-0001", "library", "batch.jsonl"): "中の記録\n",
		filepath.Join(out, "library", "batch.jsonl"):                        "外の記録\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return kanban, out
}

func readOut(t *testing.T, out string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, "library", "batch.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// 途中の段（issues・課題のフォルダ・library）か記録が外への symlink なら、読むときも書くときも ErrLink で断り、外を読まず書かない。
func TestOpenLibraryFileRefusesLinks(t *testing.T) {
	cases := map[string]func(kanban, out string) (link, target string){
		"issues":  func(k, o string) (string, string) { return filepath.Join(k, "issues"), filepath.Join(o, "issues") },
		"課題のフォルダ": func(k, o string) (string, string) { return filepath.Join(k, "issues", "S-0001"), o },
		"library": func(k, o string) (string, string) {
			return filepath.Join(k, "issues", "S-0001", "library"), filepath.Join(o, "library")
		},
		"記録": func(k, o string) (string, string) {
			return filepath.Join(k, "issues", "S-0001", "library", "batch.jsonl"), filepath.Join(o, "library", "batch.jsonl")
		},
		"記録（外に無い）": func(k, o string) (string, string) {
			return filepath.Join(k, "issues", "S-0001", "library", "batch.jsonl"), filepath.Join(o, "library", "none.jsonl")
		},
	}
	for name, at := range cases {
		for _, write := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				kanban, out := libKanban(t)
				if err := os.MkdirAll(filepath.Join(out, "issues", "S-0001", "library"), 0o755); err != nil {
					t.Fatal(err)
				}
				link, target := at(kanban, out)
				if err := os.RemoveAll(link); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, link); err != nil {
					t.Fatal(err)
				}
				f, err := OpenLibraryFile(kanban, "S-0001", "batch.jsonl", write)
				if err == nil {
					f.Close()
				}
				if !errors.Is(err, ErrLink) {
					t.Errorf("write=%v: symlink を断らない: %v", write, err)
				}
				if got := readOut(t, out); got != "外の記録\n" {
					t.Errorf("write=%v: 外の記録を書き換えた: %q", write, got)
				}
				for _, p := range []string{filepath.Join(out, "library", "none.jsonl"), filepath.Join(out, "issues", "S-0001", "library", "batch.jsonl")} {
					if _, err := os.Lstat(p); err == nil {
						t.Errorf("write=%v: 外に記録を作った: %s", write, p)
					}
				}
			})
		}
	}
}

// library を確かめたあと開く前に、途中の段（課題のフォルダか library）を外への symlink に差し替えても、確かめた fd から
// 開くので外は読まず書かない（パスで開き直す形なら外の記録を読み、外に書く）。
func TestOpenLibraryFileSwapAfterCheck(t *testing.T) {
	t.Cleanup(func() { beforeLibraryOpen = func(string) {} })
	for _, part := range []string{"library", "課題のフォルダ"} {
		for _, write := range []bool{false, true} {
			t.Run(part, func(t *testing.T) {
				kanban, out := libKanban(t)
				dir := filepath.Join(kanban, "issues", "S-0001")
				target := out
				if part == "library" {
					dir, target = filepath.Join(dir, "library"), filepath.Join(out, "library")
				}
				away := dir + ".away"
				beforeLibraryOpen = func(string) {
					beforeLibraryOpen = func(string) {}
					if err := os.Rename(dir, away); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(target, dir); err != nil {
						t.Fatal(err)
					}
				}
				f, err := OpenLibraryFile(kanban, "S-0001", "batch.jsonl", write)
				if err != nil {
					t.Fatalf("write=%v: 開けない: %v", write, err)
				}
				defer f.Close()
				if write {
					if _, err := f.Write([]byte("足した行\n")); err != nil {
						t.Fatal(err)
					}
				} else if b, err := io.ReadAll(f); err != nil || string(b) != "中の記録\n" {
					t.Errorf("確かめた library の記録を読まない: %q %v", b, err)
				}
				if got := readOut(t, out); got != "外の記録\n" {
					t.Errorf("write=%v: 外の記録を書き換えた: %q", write, got)
				}
				// 使ったあとに元へ戻す: 確かめた fd に書いた行は、戻した kanban の中の記録にある
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(away, dir); err != nil {
					t.Fatal(err)
				}
				in, err := os.ReadFile(filepath.Join(kanban, "issues", "S-0001", "library", "batch.jsonl"))
				want := "中の記録\n"
				if write {
					want += "足した行\n"
				}
				if err != nil || string(in) != want || readOut(t, out) != "外の記録\n" {
					t.Errorf("write=%v: 戻したあとの中の記録 %q %v・外 %q", write, in, err, readOut(t, out))
				}
			})
		}
	}
}

// 無い記録は、読むときは fs.ErrNotExist、書くときは library ごと作る。記録が通常のファイルでなければ ErrNotFile。
func TestOpenLibraryFileMissingAndNotFile(t *testing.T) {
	kanban := filepath.Join(t.TempDir(), "kanban")
	if err := os.MkdirAll(filepath.Join(kanban, "issues", "S-0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenLibraryFile(kanban, "S-0001", "batch.jsonl", false); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("無い記録を無いと言わない: %v", err)
	}
	f, err := OpenLibraryFile(kanban, "S-0001", "batch.jsonl", true)
	if err != nil {
		t.Fatalf("書くときに library を作らない: %v", err)
	}
	f.Close()
	if err := os.Mkdir(filepath.Join(kanban, "issues", "S-0001", "library", "dir.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, write := range []bool{false, true} {
		if f, err := OpenLibraryFile(kanban, "S-0001", "dir.jsonl", write); err == nil {
			f.Close()
			t.Errorf("write=%v: フォルダを記録として開いた", write)
		}
	}
	for _, bad := range []string{"", ".", "..", "a/b"} {
		if _, err := OpenLibraryFile(kanban, bad, "batch.jsonl", false); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("課題の名前 %q を断らない: %v", bad, err)
		}
	}
}
