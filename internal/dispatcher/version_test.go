package dispatcher

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// versionRepo は前のタグからの変更を数える偽の repo を作る。origin（bare）と、ghq の置き場の checkout。
// commits は checkout の外（origin の側）で積む（dispatcher が origin から取り直すことを見るため）。
type versionRepo struct {
	t      *testing.T
	work   string // origin へ push する作業の clone
	origin string
}

func (r versionRepo) git(dir string, args ...string) string {
	r.t.Helper()
	c := exec.Command("git", append([]string{"-C", dir}, args...)...)
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := c.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commits は origin の main に n 本の commit（squash でマージした PR の形）を積む。
func (r versionRepo) commits(n int) {
	r.t.Helper()
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "git -C %q -c user.name=t -c user.email=t@example.com commit -q --allow-empty -m 'change %d (#%d)' || exit 1\n", r.work, i, i)
	}
	if out, err := exec.Command("sh", "-c", b.String()).CombinedOutput(); err != nil {
		r.t.Fatalf("commit: %v %s", err, out)
	}
	r.git(r.work, "push", "-q", "origin", "HEAD:main")
}

func (r versionRepo) tag(name string) {
	r.t.Helper()
	r.git(r.work, "-c", "user.name=t", "-c", "user.email=t@example.com", "tag", "-a", name, "-m", name)
	r.git(r.work, "push", "-q", "origin", "refs/tags/"+name)
}

func newVersionRepo(t *testing.T, d, ghq, repo string) versionRepo {
	t.Helper()
	r := versionRepo{t: t, work: filepath.Join(d, "work-"+filepath.Base(repo)), origin: filepath.Join(d, "origin-"+filepath.Base(repo)+".git")}
	r.git(d, "init", "-q", "--bare", "-b", "main", r.origin)
	r.git(d, "clone", "-q", r.origin, r.work)
	r.git(r.work, "checkout", "-q", "-b", "main")
	r.commits(1)
	r.git(d, "clone", "-q", r.origin, filepath.Join(ghq, repo))
	return r
}

// 根拠の出来事: 前のタグ（v0.0.15）から main に 119 本の PR がたまるまで、誰もバージョンを上げるかを持ち出さなかった。
// dispatcher は前のタグからの変更の数を数え、線（50 本）の倍に達した段ごとに1回 version を Chief of Staff へ積む（dispatcher.md §2.15）。
// 数え直しは 30 分ごと。新しいタグを打てば数え直し、タグの無い repo は数えず、ログも書かない。
func TestVersionSinceTag(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"kanban": tickKanban, "hc": tickHc} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(d, "cos"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_KANBAN", d)
	t.Setenv("XDG_STATE_HOME", filepath.Join(d, "state"))
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	ghq := filepath.Join(d, "ghq")
	t.Setenv("GHQ_ROOT", ghq)
	ws := filepath.Join(d, "ws")
	t.Setenv("ANDON_WORKSPACE", ws)
	led := filepath.Join(ws, "projects", "sample-site", "kanban")
	if err := os.MkdirAll(led, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(led, "config.yaml"),
		[]byte("chief_of_staff: t1\nrepos:\n  - example.com/sample/site\n  - example.com/sample/notag\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	site := newVersionRepo(t, d, ghq, "example.com/sample/site")
	notag := newVersionRepo(t, d, ghq, "example.com/sample/notag")
	site.tag("v0.0.15")
	site.commits(119) // checkout を clone したあとに origin で積む
	notag.commits(80)

	versions := func() []Notification {
		t.Helper()
		st, _, err := LoadState("sample-site")
		if err != nil {
			t.Fatal(err)
		}
		var got []Notification
		for _, n := range st.Pending {
			if n.Kind == "version" {
				got = append(got, n)
			}
		}
		st.Pending = []Notification{}
		if err := st.Save("sample-site"); err != nil {
			t.Fatal(err)
		}
		return got
	}
	var logb bytes.Buffer
	pass := func() []Notification {
		t.Helper()
		(&Dispatcher{WS: ws, Log: &logb}).Pass("")
		return versions()
	}

	got := pass()
	if len(got) != 1 {
		t.Fatalf("前のタグから 119 本の巡で version が 1 通でない: %+v（ログ: %s）", got, logb.String())
	}
	n := got[0]
	if n.Issue != "" || n.Detail["repo"] != "example.com/sample/site" || n.Detail["tag"] != "v0.0.15" ||
		fmt.Sprint(n.Detail["count"]) != "119" || fmt.Sprint(n.Detail["line"]) != "50" {
		t.Errorf("version の形が違う: %+v", n)
	}
	if line := Render("sample-site", got); !strings.Contains(line, "version: example.com/sample/site は前のタグ v0.0.15 から 119 本の変更が入った（線は 50 本ごと）。バージョンを上げるかをオーナーに聞く") {
		t.Errorf("<news> の行が違う:\n%s", line)
	}
	if strings.Contains(logb.String(), "数えられない") {
		t.Errorf("タグの無い repo でログを書いた: %s", logb.String())
	}

	// 同じ段のまま数え直しても積み直さない。
	site.commits(30) // 149 本
	if got := pass(); len(got) != 0 {
		t.Errorf("同じ段（149 本）で version をもう一度積んだ: %+v", got)
	}
	// 30 分たたないうちは読み直さない（同じプロセス）。
	c := &Dispatcher{WS: ws, Log: &logb}
	c.Pass("")
	site.commits(1) // 150 本
	c.Pass("")
	if got := versions(); len(got) != 0 {
		t.Errorf("30 分たたないうちに読み直して積んだ: %+v", got)
	}
	// 次の段（150 本）で1回。
	if got := pass(); len(got) != 1 || fmt.Sprint(got[0].Detail["count"]) != "150" {
		t.Errorf("次の段（150 本）の version が 1 通でない: %+v", got)
	}
	// 新しいタグを打つと数え直す（0 本では積まない）。そこから線に達したら積む。
	site.tag("v0.0.16")
	if got := pass(); len(got) != 0 {
		t.Errorf("タグを打った直後に version を積んだ: %+v", got)
	}
	site.commits(50)
	if got := pass(); len(got) != 1 || got[0].Detail["tag"] != "v0.0.16" || fmt.Sprint(got[0].Detail["count"]) != "50" {
		t.Errorf("新しいタグから線（50 本）に達した version が 1 通でない: %+v", got)
	}
	st, _, err := LoadState("sample-site")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Version) != 1 || st.Version["example.com/sample/site|v0.0.16"] != 1 {
		t.Errorf("控えに前のタグの段が残る: %+v", st.Version)
	}

	// checkout が無い repo はログに理由を1行だけ書き、巡は止めない。
	if err := os.RemoveAll(filepath.Join(ghq, "example.com/sample/notag")); err != nil {
		t.Fatal(err)
	}
	logb.Reset()
	c = &Dispatcher{WS: ws, Log: &logb}
	c.Pass("")
	c.versionAt = nil
	c.Pass("")
	if k := strings.Count(logb.String(), "前のタグからの変更を数えられない"); k != 1 {
		t.Errorf("checkout が無い理由のログが 1 行でない（%d 行）: %s", k, logb.String())
	}
}
