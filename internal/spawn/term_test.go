package spawn

import (
	"strings"
	"testing"
)

func TestBareShell(t *testing.T) {
	for argv, want := range map[string]bool{
		"/bin/bash":            true,
		"bash":                 true,
		"-zsh":                 true,
		"/bin/sh":              true,
		"sh -c claude":         false, // エージェントの起動（hc の template）
		"bash /srv/news":       false, // スクリプトを回している
		"claude":               false,
		"/opt/andon/bin/andon": false,
	} {
		if got := BareShell(strings.Fields(argv)); got != want {
			t.Errorf("%s: %v", argv, got)
		}
	}
	if BareShell(nil) {
		t.Error("空を シェルとみた")
	}
}

func TestResuming(t *testing.T) {
	// herdr-core 0.1.23 の resume_shell が組む形（first は exec で helper に替わる。そうでなければ helper を子に回す）
	for _, c := range []struct {
		name string
		argv []string
	}{
		{"bash", []string{"/bin/bash", "-lic", `exec "$1" __resume "$2" --first`, "/bin/bash", "/opt/andon-home/.local/bin/herdr-core", "/s/resume-1-ab.json"}},
		{"bash", []string{"bash", "-ic", `"$1" __resume "$2"; exec "$0" -i`, "bash", "/h/herdr-core", "/s/r.json"}},
		{"sh", []string{"/bin/sh", "-c", `exec "$1" __resume "$2" --first`, "sh", "/h/herdr-core", "/s/r.json"}},
		{"herdr-core", []string{"/opt/andon-home/.local/bin/herdr-core", "__resume", "/s/resume-1-ab.json", "--first"}},
		{"herdr-core", []string{"/h/herdr-core", "__resume", "/s/r.json"}},
		{"hc", []string{"/opt/andon-home/.local/bin/hc", "__resume", "/s/r.json", "--first"}},
	} {
		if !Resuming(c.name, c.argv) {
			t.Errorf("再開の途中と読まない: %s %q", c.name, c.argv)
		}
	}
	for _, c := range []struct {
		name string
		argv []string
	}{
		{"", nil},
		{"bash", []string{"/bin/bash"}},
		{"bash", []string{"-bash"}},
		{"andon", []string{"/opt/andon/bin/andon", "dispatcher", "run"}},
		{"vim", []string{"vim", "x"}},
		{"herdr-core", []string{"/h/herdr-core", "__resume"}},
		// シェルを直に指す shebang の台本（#!/bin/bash の ./tests/run）。argv の頭はシェルでも、名前は台本の名前
		{"run", []string{"/bin/bash", "./tests/run"}},
		{"deploy", []string{"/bin/sh", "/srv/deploy", "--now"}},
		// 2 語目が __resume のほかのプログラム（argv の頭か名前が herdr-core でない）
		{"backup", []string{"/opt/bin/backup", "__resume", "/tmp/job"}},
		{"herdr-core", []string{"/opt/bin/backup", "__resume", "/tmp/job"}},
		{"backup", []string{"/x/herdr-core", "__resume", "/tmp/job"}},
		// 名前が取れないときも、シェルの起動の指定と読まない
		{"", []string{"/bin/bash", "-lic", "x"}},
	} {
		if Resuming(c.name, c.argv) {
			t.Errorf("再開の途中と読んだ: %s %q", c.name, c.argv)
		}
	}
}

func TestKind(t *testing.T) {
	fg := func(argv ...string) *struct {
		Argv []string `json:"argv"`
		Name string   `json:"name"`
	} {
		return &struct {
			Argv []string `json:"argv"`
			Name string   `json:"name"`
		}{Argv: argv}
	}
	claude := &struct {
		App string `json:"app"`
	}{App: AgentApp}
	agentCmd := []string{"sh", "-c", "claude"}
	for name, c := range map[string]struct {
		term Term
		want Kind
	}{
		"戻った端末（argv ごとシェル・前もシェル）":                {Term{Argv: []string{"/bin/bash"}, Foreground: fg("/bin/bash")}, Restored},
		"戻った端末でオーナーが何か動かしている":                    {Term{Argv: []string{"/bin/bash"}, Foreground: fg("vim")}, Unsure},
		"戻った端末で前に出ているものが取れない":                    {Term{Argv: []string{"/bin/bash"}}, Unsure},
		"Claude Code が動いている":                     {Term{Argv: agentCmd, Status: claude, Foreground: fg(agentCmd...)}, Running},
		"エージェントの command で前にシェル（オーナーが中で使う）":      {Term{Argv: agentCmd, Foreground: fg("/bin/bash")}, Unsure},
		"エージェントの command で agent の情報が無い":         {Term{Argv: agentCmd, Foreground: fg("/usr/bin/vim")}, Unsure},
		"argv がシェルなのに agent が claude-code（古い報告）": {Term{Argv: []string{"/bin/bash"}, Status: claude, Foreground: fg("vim")}, Unsure},
		// その場の再開で戻った Chief of Staff（ADR-0082 決めたこと 12）。ラベル resumed の値が最初のプロセスの pid と同じ
		"その場で戻った端末（resumed が pid と同じ・agent が claude-code）": {Term{Pid: 77, Labels: map[string]string{ResumedLabel: "77"}, Argv: []string{"/bin/bash"}, Status: claude, Foreground: fg("claude", "--resume", "x")}, Running},
		"その場で戻った端末で、resumed が pid と違う":                     {Term{Pid: 78, Labels: map[string]string{ResumedLabel: "77"}, Argv: []string{"/bin/bash"}, Status: claude, Foreground: fg("claude")}, Unsure},
		"その場で戻った端末で、resumed が無い":                           {Term{Pid: 77, Argv: []string{"/bin/bash"}, Status: claude, Foreground: fg("claude")}, Unsure},
		"その場で戻った端末で、pid が読めない（0）":                          {Term{Labels: map[string]string{ResumedLabel: "0"}, Argv: []string{"/bin/bash"}, Status: claude, Foreground: fg("claude")}, Unsure},
		"その場で戻った端末で、agent の報告がまだ無い":                        {Term{Pid: 77, Labels: map[string]string{ResumedLabel: "77"}, Argv: []string{"/bin/bash"}, Foreground: fg("claude")}, Unsure},
		// 前に出ているものが取れない（レビュー 1 回目の指摘の入力）と、その変種（argv が空）
		"その場で戻った端末で、前に出ているものが取れない":     {Term{Pid: 77, Labels: map[string]string{ResumedLabel: "77"}, Argv: []string{"/bin/bash"}, Status: claude}, Unsure},
		"その場で戻った端末で、前に出ているものの argv が空": {Term{Pid: 77, Labels: map[string]string{ResumedLabel: "77"}, Argv: []string{"/bin/bash"}, Status: claude, Foreground: fg()}, Unsure},
		"その場で戻ったあと素のシェルに落ちた（ラベルが残る）":   {Term{Pid: 77, Labels: map[string]string{ResumedLabel: "77"}, Argv: []string{"/bin/bash"}, Status: claude, Foreground: fg("/bin/bash")}, Restored},
	} {
		if got := c.term.Kind(); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
