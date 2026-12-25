package terminal

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"andon/internal/spawn"
)

// 偽の hc と kanban の CLI。打たれた引数は $LOG に1行ずつ。hc get は $FAKE_GET、hc templates は $FAKE_TPL を返す。
// hc label は $FAKE_LABEL_FAIL があれば落ちる。
const fakeHc = `#!/bin/sh
printf 'hc %s\n' "$*" >>"$LOG"
case $1 in
  get) echo "$FAKE_GET" ;;
  templates) echo "$FAKE_TPL" ;;
  label) [ -z "${FAKE_LABEL_FAIL:-}" ] || exit 1 ;;
  *) echo "unexpected hc $1" >&2; exit 9 ;;
esac
`

const fakeKanban = `#!/bin/sh
printf 'kanban %s\n' "$*" >>"$LOG"
[ "$1" = root ] && [ -n "${FAKE_ROOT:-}" ] && { echo "$FAKE_ROOT"; exit 0; }
exit 1
`

const fakeHarness = `#!/bin/sh
[ "$1" = --version ] || { echo "unexpected $(basename "$0") $*" >&2; exit 9; }
echo "$(basename "$0") 0.0.0-fake"
`

type fake struct {
	t              *testing.T
	dir, root, log string
	tty, claudeDir string
	execed         []string
	execErr        error
}

func newFake(t *testing.T, labels string) *fake {
	t.Helper()
	d := t.TempDir()
	f := &fake{t: t, dir: d, root: filepath.Join(d, "projects", "sample-site"), log: filepath.Join(d, "log"), tty: filepath.Join(d, "tty"), claudeDir: filepath.Join(d, "claude")}
	bin := filepath.Join(d, "bin")
	for _, p := range []string{bin, filepath.Join(f.root, "kanban"), filepath.Join(d, "home", ".config", "herdr-core", "templates")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"hc": fakeHc, "kanban": fakeKanban, "claude": fakeHarness, "codex": fakeHarness} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(f.tty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LOG", f.log)
	t.Setenv("FAKE_ROOT", f.root)
	t.Setenv("FAKE_GET", `{"address":"t9","state":"live","pid":4242,"labels":`+labels+`}`)
	t.Setenv("FAKE_TPL", `{"templates":[{"name":"chief-of-staff","command":"andon terminal arm; s=$(andon issue session); claude --model opus ${s:+--session-id \"$s\"}"},`+
		`{"name":"chief-of-staff-resume","command":"s=$(andon issue session); claude --model opus --resume \"$s\""}]}`)
	t.Setenv("FAKE_LABEL_FAIL", "")
	t.Setenv("HC_TERMINAL_ID", "t9")
	t.Setenv(spawn.ResumeKeyEnv, "tok")
	t.Setenv("KANBAN_ROOT", "")
	t.Setenv("HOME", filepath.Join(d, "home"))
	t.Setenv("ANDON_WORKSPACE", filepath.Join(d, "workspace"))
	t.Setenv("ANDON_HOME", filepath.Join(d, "package"))
	t.Setenv("CLAUDE_CONFIG_DIR", f.claudeDir)
	t.Setenv("CODEX_HOME", "")
	t.Chdir(f.root)
	t.Cleanup(spawn.SetResumeTTYForTest(f.tty))
	oldExec, oldPpid, oldSelf := execFn, ppid, selfID
	execFn = func(path string, argv []string, _ []string) error {
		f.execed = append([]string{path}, argv...)
		if f.execErr != nil {
			return f.execErr
		}
		return errors.New("exec した（検査の偽物）")
	}
	// 親（Arm が使う）と自分（Resume が使う）の pid を別の値にして、取り違えを見分ける
	ppid = func() int { return 1111 }
	selfID = func() int { return 4242 }
	t.Cleanup(func() { execFn, ppid, selfID = oldExec, oldPpid, oldSelf })
	return f
}

func (f *fake) calls() []string {
	b, _ := os.ReadFile(f.log)
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

func (f *fake) has(prefix string) bool {
	for _, c := range f.calls() {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

var sigRe = regexp.MustCompile(`^\x1b]7577;pid=(\d+):time=\d+:argv=([^:]*):cwd=([^:]*):mac=[0-9a-f]{64}\a$`)

// signal は書かれた合図の pid と command と作業フォルダ（書かれていなければ ok は false）。
func (f *fake) signal() (pid string, argv []string, cwd string, ok bool) {
	b, _ := os.ReadFile(f.tty)
	m := sigRe.FindSubmatch(b)
	if m == nil {
		return "", nil, "", false
	}
	for _, w := range strings.Split(string(m[2]), ",") {
		v, _ := base64.StdEncoding.DecodeString(w)
		argv = append(argv, string(v))
	}
	c, _ := base64.StdEncoding.DecodeString(string(m[3]))
	return string(m[1]), argv, string(c), true
}

func (f *fake) record(id string) {
	p := filepath.Join(f.claudeDir, "projects", "-sample", id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{}\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fake) launches() []map[string]any {
	file, err := os.Open(filepath.Join(f.root, "kanban", "chief-of-staff", "launches.jsonl"))
	if err != nil {
		return nil
	}
	defer file.Close()
	var out []map[string]any
	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var m map[string]any
		if json.Unmarshal(sc.Bytes(), &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

// 受け入れ条件 5: andon terminal arm は role=chief-of-staff の端末でだけ、親の pid で合図を出す。ほかでは何も書かず 0。
func TestArm(t *testing.T) {
	t.Run("Chief of Staff", func(t *testing.T) {
		f := newFake(t, `{"role":"chief-of-staff"}`)
		var out, errb bytes.Buffer
		if rc := Arm(nil, nil, &out, &errb); rc != 0 || out.Len() != 0 || errb.Len() != 0 {
			t.Fatalf("rc=%d out=%q err=%q", rc, out.String(), errb.String())
		}
		pid, argv, cwd, ok := f.signal()
		if !ok || pid != "1111" || len(argv) != 3 || !filepath.IsAbs(argv[0]) || argv[1] != "terminal" || argv[2] != "resume" || cwd != f.root {
			t.Errorf("合図: ok=%v pid=%s argv=%q cwd=%s", ok, pid, argv, cwd)
		}
	})
	for name, set := range map[string]func(){
		"ほかの役の端末":     func() { t.Setenv("FAKE_GET", `{"address":"t9","labels":{"role":"dispatcher"}}`) },
		"ラベルの無い端末":    func() { t.Setenv("FAKE_GET", `{"address":"t9","labels":{}}`) },
		"鍵の無い端末":      func() { t.Setenv(spawn.ResumeKeyEnv, "") },
		"hc の端末の外":    func() { t.Setenv("HC_TERMINAL_ID", "") },
		"hc get が壊れた": func() { t.Setenv("FAKE_GET", `not json`) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, `{"role":"chief-of-staff"}`)
			set()
			var out bytes.Buffer
			if rc := Arm(nil, nil, &out, &bytes.Buffer{}); rc != 0 || out.Len() != 0 {
				t.Errorf("rc=%d out=%q", rc, out.String())
			}
			if b, _ := os.ReadFile(f.tty); len(b) != 0 {
				t.Errorf("合図を書いた: %q", b)
			}
		})
	}
	t.Run("書けない端末でも 0", func(t *testing.T) {
		newFake(t, `{"role":"chief-of-staff"}`)
		t.Cleanup(spawn.SetResumeTTYForTest(filepath.Join(t.TempDir(), "無い", "tty")))
		var errb bytes.Buffer
		if rc := Arm(nil, nil, &bytes.Buffer{}, &errb); rc != 0 || !strings.Contains(errb.String(), "再開の合図を出せなかった") {
			t.Errorf("rc=%d err=%q", rc, errb.String())
		}
	})
}

// 受け入れ条件 6: セッションの記録があれば chief-of-staff-resume の行で、続きから起動する。
// 守る決定: ADR-0082 決めたこと 7・8・10（今の template の行で、前の会話の続きから、再開の文を起動の引数で渡す）。
func TestResumeContinues(t *testing.T) {
	const id = "11111111-2222-4333-8444-555555555555"
	f := newFake(t, `{"role":"chief-of-staff","session":"`+id+`"}`)
	f.record(id)
	var errb bytes.Buffer
	rc := Resume(nil, nil, &bytes.Buffer{}, &errb)
	if rc != 1 || !strings.Contains(errb.String(), "exec した（検査の偽物）") {
		t.Fatalf("rc=%d err=%q", rc, errb.String())
	}
	want := []string{"/bin/sh", "sh", "-c", `s=$(andon issue session); claude --model opus --resume "$s" "$1"`, "sh", ResumeText}
	if strings.Join(f.execed, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("exec:\n got %q\nwant %q", f.execed, want)
	}
	if !strings.HasPrefix(ResumeText, "[resume] ") {
		t.Errorf("再開の文が [resume] で始まらない: %q", ResumeText)
	}
	if f.has("hc label t9 session=") {
		t.Errorf("続きからなのにラベル session を書き直した: %q", f.calls())
	}
	if !f.has("hc label t9 resumed=4242") {
		t.Errorf("ラベル resumed に自分の pid を書いていない: %q", f.calls())
	}
	if pid, argv, _, ok := f.signal(); !ok || pid != "4242" || strings.Join(argv[1:], " ") != "terminal resume" {
		t.Errorf("合図を出し直していない: %v %s %q", ok, pid, argv)
	}
	ls := f.launches()
	if len(ls) != 1 || ls[0]["launch"] != "resume" || ls[0]["terminal"] != "t9" || ls[0]["template"] != "chief-of-staff-resume" || ls[0]["session"] != id || ls[0]["role"] != "chief-of-staff" {
		t.Errorf("起動の記録: %v", ls)
	}
}

// 受け入れ条件 6: 記録が無ければ新しい id をラベルに書き、chief-of-staff の行で、template の本文と andon open の2行を前に付けて起動する。
func TestResumeFresh(t *testing.T) {
	for name, labels := range map[string]string{
		"記録が無い":        `{"role":"chief-of-staff","session":"11111111-2222-4333-8444-555555555555"}`,
		"session が無い":  `{"role":"chief-of-staff"}`,
		"session が壊れた": `{"role":"chief-of-staff","session":"*"}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, labels)
			f.record("other") // 別の記録が、壊れた id の glob に当たっても続きからにしない
			if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), ".config", "herdr-core", "templates", "chief-of-staff.md"),
				[]byte("---\nname: chief-of-staff\n---\nChief of Staff として働く。\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			Resume(nil, nil, &bytes.Buffer{}, &bytes.Buffer{})
			var session string
			for _, c := range f.calls() {
				if v, ok := strings.CutPrefix(c, "hc label t9 session="); ok {
					session = v
				}
			}
			if !spawn.SessionRe.MatchString(session) || session == "11111111-2222-4333-8444-555555555555" {
				t.Fatalf("新しい id をラベルに書いていない: %q", f.calls())
			}
			if len(f.execed) != 6 || f.execed[3] != `andon terminal arm; s=$(andon issue session); claude --model opus ${s:+--session-id "$s"} "$1"` {
				t.Fatalf("exec: %q", f.execed)
			}
			text := f.execed[5]
			wantHead := "Chief of Staff として働く。\n\nプロジェクト `sample-site` の Chief of Staff。\nkanban は `" + filepath.Join(f.root, "kanban") + "`。\n\n" + ResumeText
			if text != wantHead {
				t.Errorf("文:\n got %q\nwant %q", text, wantHead)
			}
			ls := f.launches()
			if len(ls) != 1 || ls[0]["launch"] != "fresh" || ls[0]["terminal"] != "t9" || ls[0]["template"] != "chief-of-staff" || ls[0]["session"] != session {
				t.Errorf("起動の記録: %v", ls)
			}
			if !f.has("hc label t9 resumed=4242") {
				t.Errorf("ラベル resumed: %q", f.calls())
			}
		})
	}
}

// Chief of Staff の端末でなければ、何も書かず起動もせず 1。ラベルを書けなければ起動せず 1。
func TestResumeRefuses(t *testing.T) {
	for name, set := range map[string]func(f *fake){
		"ほかの役":         func(*fake) { t.Setenv("FAKE_GET", `{"address":"t9","pid":4242,"labels":{"role":"dispatcher"}}`) },
		"hc の端末の外":     func(*fake) { t.Setenv("HC_TERMINAL_ID", "") },
		"kanban が無い":   func(*fake) { t.Setenv("FAKE_ROOT", "") },
		"template が無い": func(*fake) { t.Setenv("FAKE_TPL", `{"templates":[]}`) },
		"ラベルを書けない":     func(*fake) { t.Setenv("FAKE_LABEL_FAIL", "1") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, `{"role":"chief-of-staff"}`)
			set(f)
			if rc := Resume(nil, nil, &bytes.Buffer{}, &bytes.Buffer{}); rc != 1 {
				t.Errorf("rc=%d", rc)
			}
			if f.execed != nil {
				t.Errorf("起動した: %q", f.execed)
			}
		})
	}
}

// template chief-of-staff-resume が無い（resume: の無い上書き）なら、新しい会話で起動する。
func TestResumeWithoutResumeTemplate(t *testing.T) {
	const id = "11111111-2222-4333-8444-555555555555"
	f := newFake(t, `{"role":"chief-of-staff","session":"`+id+`"}`)
	f.record(id)
	t.Setenv("FAKE_TPL", `{"templates":[{"name":"chief-of-staff","command":"claude"}]}`)
	var errb bytes.Buffer
	Resume(nil, nil, &bytes.Buffer{}, &errb)
	if len(f.execed) != 6 || f.execed[3] != `claude "$1"` || !strings.Contains(errb.String(), "新しい会話で起動する") {
		t.Errorf("exec=%q err=%q", f.execed, errb.String())
	}
	if ls := f.launches(); len(ls) != 1 || ls[0]["launch"] != "fresh" {
		t.Errorf("起動の記録: %v", ls)
	}
}

// 受け入れ条件 10: SessionStart のフックの葉は、Chief of Staff の端末でだけ、入力の session_id をラベル session に書く。
func TestSession(t *testing.T) {
	const id = "11111111-2222-4333-8444-555555555555"
	in := `{"session_id":"` + id + `","hook_event_name":"SessionStart","source":"clear"}`
	for _, c := range []struct {
		name, labels, stdin string
		write               bool
	}{
		{"Chief of Staff", `{"role":"chief-of-staff","session":"aaaaaaaa-2222-4333-8444-555555555555"}`, in, true},
		{"ラベルが無い Chief of Staff", `{"role":"chief-of-staff"}`, in, true},
		{"同じ id", `{"role":"chief-of-staff","session":"` + id + `"}`, in, false},
		{"担当の端末", `{"project":"sample-site","issue":"S-0001","session":"aaaaaaaa-2222-4333-8444-555555555555"}`, in, false},
		{"dispatcher", `{"role":"dispatcher"}`, in, false},
		{"壊れた入力", `{"role":"chief-of-staff"}`, `not json`, false},
		{"UUID でない id", `{"role":"chief-of-staff"}`, `{"session_id":"x; rm"}`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t, c.labels)
			var out bytes.Buffer
			if rc := Session(nil, strings.NewReader(c.stdin), &out, &bytes.Buffer{}); rc != 0 || out.Len() != 0 {
				t.Errorf("rc=%d out=%q", rc, out.String())
			}
			if got := f.has("hc label"); got != c.write {
				t.Errorf("hc label を打った=%v（%v のはず）: %q", got, c.write, f.calls())
			}
			if c.write && !f.has("hc label t9 session="+id) {
				t.Errorf("ラベルの値: %q", f.calls())
			}
		})
	}
	t.Run("hc の端末の外", func(t *testing.T) {
		f := newFake(t, `{"role":"chief-of-staff"}`)
		t.Setenv("HC_TERMINAL_ID", "")
		Session(nil, strings.NewReader(in), &bytes.Buffer{}, &bytes.Buffer{})
		if f.has("hc") {
			t.Errorf("hc を打った: %q", f.calls())
		}
	})
}

// commitProject は一時のセルの repo に projects/sample-site/project.json を author の commit で置く（オーナーは owner@example.com）。
func (f *fake) commitProject(author, body string) {
	f.t.Helper()
	ws := os.Getenv("ANDON_WORKSPACE")
	p := filepath.Join(ws, "projects", "sample-site", "project.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	for path, text := range map[string]string{filepath.Join(ws, "andon.toml"): "owner = \"owner@example.com\"\n", p: body} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-qm", "p"}} {
		c := exec.Command("git", append([]string{"-C", ws}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL="+author, "GIT_COMMITTER_NAME=c", "GIT_COMMITTER_EMAIL=c@example.com")
		if out, err := c.CombinedOutput(); err != nil {
			f.t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}

const (
	remoteOwner = "owner@example.com"
	remoteCos   = `{"role":"chief-of-staff","project":"sample-site"}`
)

// remoteProject は chief_of_staff の中身 cos を持つ project.json。
func remoteProject(cos string) string {
	return `{"version":1,"project":{"title":"S","prefix":"S"},"repos":[],"chief_of_staff":{` + cos + `}}`
}

func setHost(t *testing.T, name string, err error) {
	old := host
	host = func() (string, error) { return name, err }
	t.Cleanup(func() { host = old })
}

// ADR-0095 受け入れ条件 1: オーナーが選んだプロジェクトの Chief of Staff の端末では、--remote-control <セルの名前>-<slug>-cos の 1 行だけを出す。
// 名前は小文字・数字・-・_ だけに直し、頭の - は落とす（どの名前でも付く）。
func TestRemotePrintsTheArgument(t *testing.T) {
	for _, c := range []struct {
		cell string
		err  error
		want string
	}{
		{"cell", nil, "cell-sample-site-cos"},
		{"My.Cell_2", nil, "my-cell_2-sample-site-cos"},
		{"a b$(x)*セル", nil, "a-b--x-----sample-site-cos"},
		{".cell", nil, "cell-sample-site-cos"},
		{"", errors.New("読めない"), "sample-site-cos"},
	} {
		t.Run(c.cell, func(t *testing.T) {
			f := newFake(t, remoteCos)
			f.commitProject(remoteOwner, remoteProject(`"remote_control":true`))
			setHost(t, c.cell, c.err)
			var out, errb bytes.Buffer
			if rc := Remote(nil, nil, &out, &errb); rc != 0 || out.String() != "--remote-control "+c.want+"\n" {
				t.Errorf("rc=%d out=%q err=%q（名前 %s のはず）", rc, out.String(), errb.String(), c.want)
			}
		})
	}
}

// ADR-0095 受け入れ条件 2: 選んでいない・Chief of Staff でない・読めない・オーナーの commit でないときは、標準出力に何も出さず終了コード 0。
// 読めないときだけ、標準エラーに理由を 1 行出す。
func TestRemotePrintsNothing(t *testing.T) {
	on := remoteProject(`"remote_control":true`)
	for _, c := range []struct {
		name, labels, author, body string // body が空なら project.json を置かない
		why                        string // 標準エラーの理由（空なら何も出さない）
	}{
		{"キーが無い", remoteCos, remoteOwner, remoteProject(`"parallel":2`), ""},
		{"chief_of_staff が無い", remoteCos, remoteOwner, `{"version":1,"project":{"title":"S","prefix":"S"},"repos":[]}`, ""},
		{"キーが偽", remoteCos, remoteOwner, remoteProject(`"remote_control":false`), ""},
		{"担当の端末", `{"project":"sample-site","issue":"S-0001"}`, remoteOwner, on, ""},
		{"Chief Engineer の端末", `{"role":"chief-engineer","project":"sample-site"}`, remoteOwner, on, ""},
		{"ラベル project が無い", `{"role":"chief-of-staff"}`, remoteOwner, on, "ラベル project"},
		{"ラベル project の形が違う", `{"role":"chief-of-staff","project":"../sample-site"}`, remoteOwner, on, "ラベル project"},
		{"オーナーの commit でない", remoteCos, "agent@example.com", on, "owner でない"},
		{"project.json が無い", remoteCos, "", "", "project.json が読めない"},
		{"キーが真偽でない", remoteCos, remoteOwner, remoteProject(`"remote_control":"true"`), "project.json が読めない"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t, c.labels)
			if c.body != "" {
				f.commitProject(c.author, c.body)
			}
			setHost(t, "cell", nil)
			wantNothing(t, c.why)
		})
	}
	t.Run("commit していない", func(t *testing.T) {
		f := newFake(t, remoteCos)
		f.commitProject(remoteOwner, remoteProject(`"remote_control":false`))
		if err := os.WriteFile(filepath.Join(os.Getenv("ANDON_WORKSPACE"), "projects", "sample-site", "project.json"), []byte(on), 0o644); err != nil {
			t.Fatal(err)
		}
		wantNothing(t, "")
	})
	t.Run("端末のラベルが引けない", func(t *testing.T) {
		f := newFake(t, remoteCos)
		f.commitProject(remoteOwner, on)
		t.Setenv("FAKE_GET", "not json")
		wantNothing(t, "返事が読めない")
	})
	t.Run("hc の端末の外", func(t *testing.T) {
		f := newFake(t, remoteCos)
		f.commitProject(remoteOwner, on)
		t.Setenv("HC_TERMINAL_ID", "")
		wantNothing(t, "HC_TERMINAL_ID")
	})
}

func wantNothing(t *testing.T, why string) {
	t.Helper()
	var out, errb bytes.Buffer
	if rc := Remote(nil, nil, &out, &errb); rc != 0 || out.Len() != 0 {
		t.Errorf("rc=%d out=%q（何も出さず 0 のはず）", rc, out.String())
	}
	got := errb.String()
	if why == "" && got != "" || why != "" && (!strings.Contains(got, why) || strings.Count(got, "\n") != 1) {
		t.Errorf("標準エラー %q（理由 %q の 1 行のはず）", got, why)
	}
}
