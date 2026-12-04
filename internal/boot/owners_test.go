package boot

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestHomeVolumesMatchCompose(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "package", "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range regexp.MustCompile(`(?m)^\s*-\s*[a-z-]+:/opt/andon-home/(\S+)\s*$`).FindAllStringSubmatch(string(b), -1) {
		got = append(got, m[1])
	}
	want := append([]string(nil), HomeVolumes...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("compose.yaml の volume %v と HomeVolumes %v が違う", got, want)
	}
}

// dockerfileHomeDirs は Dockerfile の RUN の文（行の続きをつないだもの）から、command の引数の "${HOME}/<相対>" を
// command ごとに集める（mkdir -p の引数・chmod 700 の引数）。注釈の行は読まない。
func dockerfileHomeDirs(dockerfile string) (made, private []string) {
	var joined strings.Builder
	for _, l := range strings.Split(dockerfile, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		if s, ok := strings.CutSuffix(l, "\\"); ok {
			joined.WriteString(s + " ")
			continue
		}
		joined.WriteString(l + "\n")
	}
	arg := regexp.MustCompile(`^"\$\{HOME\}/([^"]+)"$`)
	for _, stmt := range strings.Split(joined.String(), "\n") {
		for _, cmd := range regexp.MustCompile(`&&|;|^RUN `).Split(stmt, -1) {
			f := strings.Fields(cmd)
			var dst *[]string
			switch {
			case len(f) > 2 && f[0] == "mkdir" && f[1] == "-p":
				dst, f = &made, f[2:]
			case len(f) > 2 && f[0] == "chmod" && f[1] == "700":
				dst, f = &private, f[2:]
			default:
				continue
			}
			for _, a := range f {
				if m := arg.FindStringSubmatch(a); m != nil {
					*dst = append(*dst, m[1])
				}
			}
		}
	}
	return made, private
}

// missingVolumeDirs は、Dockerfile が先に作らない HomeVolumes の置き場と、0700 にしない置き場（private に挙げたもの）を返す。
// 置き場の下を作る mkdir（.local/share/claude/versions）は、置き場を作ったものに数える。
func missingVolumeDirs(dockerfile string, volumes, private []string) (notMade, notPrivate []string) {
	made, chmod := dockerfileHomeDirs(dockerfile)
	for _, v := range volumes {
		found := false
		for _, d := range made {
			if d == v || strings.HasPrefix(d, v+"/") {
				found = true
			}
		}
		if !found {
			notMade = append(notMade, v)
		}
	}
	for _, v := range private {
		found := false
		for _, d := range chmod {
			found = found || d == v
		}
		if !found {
			notPrivate = append(notPrivate, v)
		}
	}
	return notMade, notPrivate
}

// privateVolumes は、image が 0700 で作る volume の置き場（秘密を置く所）。
var privateVolumes = []string{".ssh", ".config/andon/signals", ".config/andon/digest", ".config/andon/tray", ".config/antigravity"}

// 無い場所に volume を重ねると root の持ち物になるので、image は HomeVolumes の置き場を全部先に andon の持ち物で作る。
// agy の ~/.config/antigravity は agy が作るときと同じ 0700（ADR-0070 決めたこと 25・受け入れ条件 16）。
func TestHomeVolumesMadeInDockerfile(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "image", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	notMade, notPrivate := missingVolumeDirs(string(b), HomeVolumes, privateVolumes)
	if len(notMade) > 0 {
		t.Errorf("image/Dockerfile が先に作らない volume の置き場: %v", notMade)
	}
	if len(notPrivate) > 0 {
		t.Errorf("image/Dockerfile が chmod 700 にしない置き場: %v", notPrivate)
	}
	for _, v := range []string{".gemini", ".config/antigravity"} {
		if !slices.Contains(HomeVolumes, v) {
			t.Errorf("HomeVolumes に agy の置き場 %s が無い", v)
		}
	}
}

// 検査が当たる場合: 置き場を消した段・注釈の中だけにある置き場・chmod 700 から外した置き場・別の chmod は、どれも見つけて返す。
func TestMissingVolumeDirsCatches(t *testing.T) {
	vols := []string{".gemini", ".config/antigravity", ".local/share/claude"}
	ok := "RUN mkdir -p \"${HOME}/.local/share/claude/versions\"\n" +
		"RUN mkdir -p \"${HOME}/.gemini\" \\\n      \"${HOME}/.config/antigravity\" \\\n && chmod 700 \"${HOME}/.config/antigravity\"\n"
	if a, b := missingVolumeDirs(ok, vols, []string{".config/antigravity"}); len(a)+len(b) > 0 {
		t.Fatalf("揃った段を断った: %v %v", a, b)
	}
	cases := []struct {
		name, dockerfile    string
		notMade, notPrivate string
	}{
		{"置き場を消した", strings.Replace(ok, `"${HOME}/.gemini" `, "", 1), ".gemini", ""},
		{"注釈の中だけ", strings.Replace(ok, `RUN mkdir -p "${HOME}/.gemini" \`, "# mkdir -p \"${HOME}/.gemini\"\nRUN mkdir -p \\", 1), ".gemini", ""},
		{"chmod から外した", strings.Replace(ok, `chmod 700 "${HOME}/.config/antigravity"`, `chmod 700 "${HOME}/.ssh"`, 1), "", ".config/antigravity"},
		{"chmod 755", strings.Replace(ok, "chmod 700", "chmod 755", 1), "", ".config/antigravity"},
		{"下の置き場だけ", strings.Replace(ok, "/.local/share/claude/versions", "/.local/share", 1), ".local/share/claude", ""},
	}
	for _, c := range cases {
		a, b := missingVolumeDirs(c.dockerfile, vols, []string{".config/antigravity"})
		if strings.Join(a, " ") != c.notMade || strings.Join(b, " ") != c.notPrivate {
			t.Errorf("%s: 作らない %v・700 でない %v（want %q・%q）", c.name, a, b, c.notMade, c.notPrivate)
		}
	}
}

func TestFixOwnersChownsOtherOwner(t *testing.T) {
	f := newFixture(t)
	for _, d := range []string{".ssh", ".config/gh"} {
		mustMkdir(t, filepath.Join(f.home, d))
	}
	calls := filepath.Join(f.root, "sudo-calls")
	sudo := filepath.Join(f.root, "bin", "sudo")
	put(t, sudo, "#!/bin/sh\necho \"$*\" >> '"+calls+"'\n")
	if err := os.Chmod(sudo, 0o755); err != nil {
		t.Fatal(err)
	}
	e := f.env()
	e.LookPath = func(string) (string, error) { return sudo, nil }
	e.Uid, e.Gid = os.Getuid()+1, os.Getgid()+1
	if err := fixOwners(e); err != nil {
		t.Fatal(err)
	}
	owner := strconv.Itoa(e.Uid) + ":" + strconv.Itoa(e.Gid)
	want := "-n chown -R " + owner + " " + filepath.Join(f.home, ".config/gh") + "\n" +
		"-n chown -R " + owner + " " + filepath.Join(f.home, ".ssh") + "\n"
	if got := read(t, calls); got != want {
		t.Errorf("sudo の呼び出し:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(f.log.String(), "置き場のオーナーを直した: "+filepath.Join(f.home, ".ssh")) {
		t.Errorf("ログ: %s", f.log.String())
	}

	os.Remove(calls)
	e.Uid, e.Gid = os.Getuid(), os.Getgid()
	if err := fixOwners(e); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Errorf("置き場のオーナーが同じなのに sudo を打った: %s", read(t, calls))
	}
}
