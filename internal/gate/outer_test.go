package gate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 所有者が違う形は、clone は本物の repo だが git が所有者の確かめ（safe.directory）で断る置き場で、GIT_DIR を渡しても通さない。
// clone の置き場が repo でなく、外側（GHQ_ROOT を囲む所）が repo の木のとき、runChecks と StackedDiff は外側の repo に
// PR の head を fetch せず、一時の worktree も作らず、誤りを返す。置き場が外側の repo の中の、repo でないフォルダを指す symlink の形も見る。
func TestGitSkipsOuterRepo(t *testing.T) {
	for _, shape := range []string{"repo でないフォルダ", "外側の repo の中を指す symlink", "所有者が違う"} {
		t.Run("runChecks/"+shape, func(t *testing.T) {
			outer, head := outerRepo(t, shape)
			if checks, err := runChecks("github.com/example/app", head, []string{"true"}); err == nil {
				t.Errorf("repo でない clone で検査を回した: %+v", checks)
			}
			outerUntouched(t, outer, head)
		})
		t.Run("StackedDiff/"+shape, func(t *testing.T) {
			outer, head := outerRepo(t, shape)
			if files, _, err := StackedDiff("github.com/example/app", head, head); err == nil {
				t.Errorf("repo でない clone で差分を数えた: %+v", files)
			}
			outerUntouched(t, outer, head)
		})
	}
}

// worktree add の前に clone の .git が消えても（確かめたあとの差し替え）、runChecks は外側の repo に worktree を作らない。
// 外側の repo は head を持つので、名指さずに辿ると worktree add が通ってしまう。
func TestChecksSwappedClone(t *testing.T) {
	outer, head := outerRepo(t, "worktree add の前に差し替わる")
	if checks, err := runChecks("github.com/example/app", head, []string{"true"}); err == nil {
		t.Errorf("差し替わった clone で検査を回した: %+v", checks)
	}
	out, err := exec.Command("git", "-C", outer, "worktree", "list", "--porcelain").Output()
	if err != nil || strings.Count(string(out), "worktree ") != 1 {
		t.Errorf("外側の repo に worktree を作った: %v\n%s", err, out)
	}
}

// 確かめたあとに clone の置き場が外側の repo へ差し替わっても（.git を外側の .git への symlink にする・clone の置き場ごと外側の
// repo の根への symlink にする）、runChecks と StackedDiff は確かめた置き場で git を打ち、外側の repo に object も worktree も作らない。
// 差し替えは、確かめのあと、名前の git の subcommand の直前に偽の git がする。worktree add の形は外側の repo にも head を置く。
func TestGitPinsCheckedClone(t *testing.T) {
	for _, c := range []struct {
		name, shape string
		stacked     bool
	}{
		{"runChecks/fetch で .git を外側への symlink に", swapGitLink + "fetch", true},
		{"runChecks/worktree add で .git を外側への symlink に", swapGitLink + "worktree", false},
		{"runChecks/fetch で clone を外側の根への symlink に", swapCloneLink + "fetch", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			outer, head := outerRepo(t, c.shape)
			// 検査の command は、一時の worktree の共通の git の置き場を書く（後の worktree remove が外側の worktree を消しても残る）
			log := filepath.Join(t.TempDir(), "common")
			runChecks("github.com/example/app", head, []string{"git rev-parse --path-format=absolute --git-common-dir >" + log}) // 見るのは外側の repo が変わらないことで、結果は見ない
			outerUntouchedBy(t, outer, head, strings.HasSuffix(c.shape, "fetch"))
			if b, err := os.ReadFile(log); err == nil && samePath(strings.TrimSpace(string(b)), filepath.Join(outer, ".git")) {
				t.Errorf("外側の repo の worktree で検査を回した")
			}
		})
		if c.stacked {
			t.Run(strings.Replace(c.name, "runChecks", "StackedDiff", 1), func(t *testing.T) {
				outer, head := outerRepo(t, c.shape)
				StackedDiff("github.com/example/app", head, head) // 見るのは外側の repo が変わらないことで、結果は見ない
				outerUntouchedBy(t, outer, head, true)
			})
		}
	}
}

const (
	swapGitLink   = "確かめたあと .git を外側の .git への symlink にする:"
	swapCloneLink = "確かめたあと clone を外側の根への symlink にする:"
)

// 正しい clone では、同じ仕掛け（insteadOf の fetch）で StackedDiff が head を取って差分を数える（上の検査の対照）。
func TestStackedDiffRealClone(t *testing.T) {
	_, head := outerRepo(t, "本物の clone")
	if _, _, err := StackedDiff("github.com/example/app", head, head); err != nil {
		t.Errorf("正しい clone で差分を数えられない: %v", err)
	}
}

// outerRepo は origin（bare）と、repo の木 outer を作り、GHQ_ROOT を outer の中に置く。clone の置き場は shape の形にする。
// https://github.com/example/app は一時の git の設定の insteadOf で origin へ向ける。返すのは outer と、origin にだけある commit。
func outerRepo(t *testing.T, shape string) (outer, head string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が無い")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	origin, outer := filepath.Join(dir, "origin.git"), filepath.Join(dir, "outer")
	cfg := filepath.Join(dir, "gitconfig")
	writeFile(t, cfg, "[url \"file://"+origin+"\"]\n\tinsteadOf = https://github.com/example/app\n[user]\n\tname = t\n\temail = t@example.com\n"+
		"[safe]\n\tdirectory = "+origin+"\n") // 所有者が違う形で、断るのを clone だけにする（origin は fetch の元として読ませる）
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	g := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	g("init", "-q", "--bare", "-b", "main", origin)
	seed := filepath.Join(dir, "seed")
	g("init", "-q", "-b", "main", seed)
	g("-C", seed, "commit", "-q", "--allow-empty", "-m", "head")
	head = g("-C", seed, "rev-parse", "HEAD")
	g("-C", seed, "push", "-q", origin, "HEAD:main")
	g("init", "-q", "-b", "main", outer)
	g("-C", outer, "remote", "add", "origin", origin)
	g("-C", outer, "commit", "-q", "--allow-empty", "-m", "outer")
	ghq := filepath.Join(outer, "ghq")
	t.Setenv("GHQ_ROOT", ghq)
	clone := filepath.Join(ghq, "github.com", "example", "app")
	if err := os.MkdirAll(filepath.Dir(clone), 0o755); err != nil {
		t.Fatal(err)
	}
	switch shape {
	case "repo でないフォルダ":
		if err := os.Mkdir(clone, 0o755); err != nil {
			t.Fatal(err)
		}
	case "所有者が違う", "本物の clone", "worktree add の前に差し替わる":
		g("clone", "-q", origin, clone)
		if shape == "所有者が違う" {
			t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
		}
		if shape == "worktree add の前に差し替わる" {
			// 外側の repo にも head を置き、確かめと fetch のあと、worktree add の直前に偽の git が clone の .git を消す
			g("-C", outer, "fetch", "-q", origin, "main")
			bin := t.TempDir()
			real, _ := exec.LookPath("git")
			script := "#!/usr/bin/env bash\n[ \"$3\" = worktree ] && [ \"$4\" = add ] && rm -rf " + clone + "/.git\nexec " + real + " \"$@\"\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		}
	case swapGitLink + "fetch", swapGitLink + "worktree", swapCloneLink + "fetch":
		g("clone", "-q", origin, clone)
		kind, sub, _ := strings.Cut(shape, ":")
		action := "mv " + clone + "/.git " + clone + "/.git-moved && ln -s " + outer + "/.git " + clone + "/.git"
		if kind+":" == swapCloneLink {
			action = "mv " + clone + " " + clone + "-moved && ln -s " + outer + " " + clone
		}
		if sub == "worktree" {
			g("-C", outer, "fetch", "-q", origin, "main") // 外側の repo にも head を置く（辿ると worktree add が通る）
		}
		bin, mark := t.TempDir(), filepath.Join(dir, "swapped")
		real, _ := exec.LookPath("git")
		script := "#!/usr/bin/env bash\nfor a in \"$@\"; do if [ \"$a\" = " + sub + " ] && [ ! -e " + mark + " ]; then touch " + mark + "; " + action +
			"; fi; done\nexec " + real + " \"$@\"\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Cleanup(func() {
			if _, err := os.Stat(mark); err != nil {
				t.Errorf("検査の前提: 偽の git が %s で差し替えなかった", sub)
			}
		})
	case "別の repo の clone":
		other := filepath.Join(dir, "other")
		g("init", "-q", "-b", "main", other)
		g("-C", other, "commit", "-q", "--allow-empty", "-m", "other")
		g("clone", "-q", other, clone)
	case "外側の repo の中を指す symlink":
		plain := filepath.Join(outer, "plain")
		if err := os.Mkdir(plain, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(plain, clone); err != nil {
			t.Fatal(err)
		}
	}
	return outer, head
}

// outerUntouched は、外側の repo に head の object が無く、worktree が増えていないことを確かめる。
func outerUntouched(t *testing.T, outer, head string) {
	t.Helper()
	outerUntouchedBy(t, outer, head, true)
}

// outerUntouchedBy は outerUntouched で、object は object が真のときだけ見る（外側の repo に前から head を置く形は見ない）。
func outerUntouchedBy(t *testing.T, outer, head string, object bool) {
	t.Helper()
	// 見る側の git は、所有者が違う形の環境の値を外して打つ（外すと、外側の repo の中身が読める）
	look := func(args ...string) *exec.Cmd {
		c := exec.Command("git", append([]string{"-C", outer}, args...)...)
		c.Env = append(os.Environ(), "GIT_TEST_ASSUME_DIFFERENT_OWNER=0")
		return c
	}
	if err := look("cat-file", "-e", "HEAD").Run(); err != nil {
		t.Fatalf("外側の repo が読めない: %v", err)
	}
	if err := look("cat-file", "-e", head+"^{commit}").Run(); object && err == nil {
		t.Errorf("外側の repo に PR の head %s を fetch した", head)
	}
	out, err := look("worktree", "list", "--porcelain").Output()
	if err != nil {
		t.Fatalf("外側の repo の worktree が読めない: %v", err)
	}
	if n := strings.Count(string(out), "worktree "); n != 1 {
		t.Errorf("外側の repo に worktree を作った（%d 個）:\n%s", n, out)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func samePath(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

// clone の置き場が別の repo の正しい clone に入れ替わっていれば、runChecks と StackedDiff は、その repo に head を取らず誤りを返す。
func TestGitRefusesOtherRepo(t *testing.T) {
	for name, run := range map[string]func(head string) error{
		"runChecks": func(head string) error {
			_, err := runChecks("github.com/example/app", head, []string{"true"})
			return err
		},
		"StackedDiff": func(head string) error { _, _, err := StackedDiff("github.com/example/app", head, head); return err },
	} {
		t.Run(name, func(t *testing.T) {
			_, head := outerRepo(t, "別の repo の clone")
			clone := filepath.Join(os.Getenv("GHQ_ROOT"), "github.com", "example", "app")
			if err := run(head); err == nil || !strings.Contains(err.Error(), "の clone でない") {
				t.Errorf("別の repo の clone で打った: %v", err)
			}
			if exec.Command("git", "-C", clone, "cat-file", "-e", head).Run() == nil {
				t.Error("別の repo の clone に head を取った")
			}
		})
	}
}
