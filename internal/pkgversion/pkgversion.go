// Package pkgversion は、パッケージの置き場（ANDON_HOME。既定 /opt/andon）がどの commit から来たかと、
// 中身がその commit と食い違うかを読む（ADR-0028 決めたこと 3・P0-1）。
//
// 印は2つ。どちらも置き場の直下にあり、中身には数えない:
//
//	version.json  焼いたときの印（image の build と image/apply-main.sh が andon package stamp で書く）。
//	              {"commit": <40桁か null>, "dirty": <焼いた checkout に commit していない変更があったか>, "digest": "sha256:…",
//	               "commit_time": <commit の時刻。UNIX 時刻の秒。焼く側が渡したときだけ>}
//	              commit_time は bin/bootstrap host-install が、別のセルの置いた手元の部品と新しい古いを比べるのに読む（ADR-0074 決めたこと 4）
//	applied.json  当て直しの記録（ADR-0027。image/apply-main.sh が書く）。あれば commit はこちらを読む
//
// digest は置き場の全部のファイル（記録の2つと python の __pycache__ を除く）の、パス・実行の印・中身の sha256 を
// パスの順に並べたものの sha256。ファイルごとのハッシュは残さない（ADR-0028 の捨てた案）。
package pkgversion

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const Usage = "usage: andon version\n" +
	"パッケージの置き場（ANDON_HOME。既定 /opt/andon）の commit と、中身がその commit と食い違うかを JSON で出す（読むだけ）。\n" +
	"  root     置き場\n" +
	"  commit   当て直しの記録（applied.json）があればその commit、無ければ焼いたときの commit。分からなければ null\n" +
	"  source   commit をどこから読んだか（applied・image・none）\n" +
	"  drift    中身が commit と食い違うか。true なら当時の文を git から復元できない。確かめられなければ null\n" +
	"  reasons  drift が true か null のときの理由\n" +
	"焼いたときの印は andon package stamp が書く。\n"

const StampUsage = "usage: andon package stamp <revision> [<commit time>]\n" +
	"焼くとき（image の build・image/apply-main.sh）だけ打つ。置き場（ANDON_HOME。既定 /opt/andon）の中身を数えて version.json を書く。\n" +
	"<revision> は 40 桁の commit（汚れた checkout なら末尾に -dirty）か unknown。\n" +
	"<commit time> はその commit の時刻（UNIX 時刻の秒）。渡せば version.json の commit_time に書く。\n"

func StampMain(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprint(stderr, StampUsage)
		return 2
	}
	var at *int64
	if len(args) == 2 {
		t, ok := parseCommitTime(args[1])
		if !ok {
			fmt.Fprintf(stderr, "✗ commit の時刻 %q は UNIX 時刻の秒（正の整数）でない\n", args[1])
			fmt.Fprint(stderr, StampUsage)
			return 2
		}
		at = &t
	}
	root := Home()
	if err := StampAt(root, args[0], at); err != nil {
		fmt.Fprintln(stderr, "✗", err)
		return 1
	}
	fmt.Fprintf(stdout, "%s/%s を書いた\n", root, stampFile)
	return 0
}

type Info struct {
	Root    string   `json:"root"`
	Commit  *string  `json:"commit"`
	Source  string   `json:"source"`
	Drift   *bool    `json:"drift"`
	Reasons []string `json:"reasons"`
}

type stamp struct {
	Commit     *string `json:"commit"`
	Dirty      bool    `json:"dirty"`
	Digest     string  `json:"digest"`
	CommitTime *int64  `json:"commit_time,omitempty"`
}

const (
	stampFile   = "version.json"
	appliedFile = "applied.json"
)

var (
	commitRe   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	revisionRe = regexp.MustCompile(`^([0-9a-f]{40})(-dirty)?$`)
	timeRe     = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
)

// parseCommitTime は commit の時刻（UNIX 時刻の秒。先頭の 0 と符号を持たない正の整数）を読む。
func parseCommitTime(s string) (int64, bool) {
	if !timeRe.MatchString(s) {
		return 0, false
	}
	t, err := strconv.ParseInt(s, 10, 64)
	return t, err == nil
}

// Home はパッケージの置き場（ANDON_HOME。無ければ /opt/andon）。
func Home() string {
	if h := os.Getenv("ANDON_HOME"); h != "" {
		return h
	}
	return "/opt/andon"
}

// Stamp は root の中身を数え、revision（40 桁の commit〈末尾に -dirty も可〉か unknown）と一緒に version.json を書く。
func Stamp(root, revision string) error { return StampAt(root, revision, nil) }

// StampAt は Stamp に、commit の時刻（UNIX 時刻の秒。nil なら書かない）を足して書く。
func StampAt(root, revision string, commitTime *int64) error {
	if commitTime != nil && *commitTime <= 0 {
		return fmt.Errorf("commit の時刻 %d は正でない", *commitTime)
	}
	s := stamp{CommitTime: commitTime}
	if revision != "unknown" {
		m := revisionRe.FindStringSubmatch(revision)
		if m == nil {
			return fmt.Errorf("revision %q は 40 桁の commit（末尾に -dirty も可）か unknown でない", revision)
		}
		c := m[1]
		s.Commit = &c
		s.Dirty = m[2] != ""
	}
	d, err := Digest(root)
	if err != nil {
		return err
	}
	s.Digest = d
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeStamp(root, append(b, '\n'))
}

// newFile は version.json を置き換える前の一時の名前。Digest は、書く途中と、途中で落ちて残ったこの名前を数えない。
// 毎回違う名前（contract.WriteFile）にすると、残ったものが中身に数えられて食い違いになる。
const newFile = stampFile + ".new"

// writeStamp は b を newFile に書いてから version.json に置き換える。名前が決まっているので、前もって置かれたもの（前の回の残り・symlink）を
// 消してから O_EXCL で作り、symlink の指す先を書かない。
func writeStamp(root string, b []byte) error {
	tmp := filepath.Join(root, newFile)
	if err := os.Remove(tmp); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(root, stampFile))
	}
	if err != nil {
		_ = os.Remove(tmp) //nolint:errcheck // 一時ファイルの片付け。返す誤りは書けなかった方
	}
	return err
}

// TrayDeps は Digest が数えない、ローカルの tray の依存の置き場（root からの相対。ADR-0064 決めたこと 26）。
const TrayDeps = "tray/node_modules"

// Digest は root の中身の digest（"sha256:<hex>"。TrayDeps の下は数えない）。
func Digest(root string) (string, error) {
	var lines []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			// tray の依存（約 190 MB）は数えない。andon version と役の起動の記録が毎回読む。依存は同じ置き場の bun.lock で決まる
			if d.Name() == "__pycache__" || rel == TrayDeps {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == stampFile || rel == appliedFile || rel == newFile {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			t, err := os.Readlink(p)
			if err != nil {
				return err
			}
			lines = append(lines, "l "+rel+"\x00"+t)
		case info.Mode().IsRegular():
			h, err := fileHash(p)
			if err != nil {
				return err
			}
			kind := "f"
			if info.Mode()&0o111 != 0 {
				kind = "x"
			}
			lines = append(lines, kind+" "+rel+"\x00"+h)
		default:
			lines = append(lines, "o "+rel)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(lines)
	h := sha256.New()
	for _, l := range lines {
		h.Write([]byte(l + "\n")) // hash.Hash の Write は失敗しない（errcheck も既定で見ない）
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

func fileHash(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // 読むだけのファイルで、閉じる失敗は読んだ中身に効かない
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Read は root の commit と食い違いを読む。読めないものは null と理由にし、エラーにしない。
func Read(root string) Info {
	info := Info{Root: root, Source: "none", Reasons: []string{}}
	reason := func(s string) { info.Reasons = append(info.Reasons, s) }

	var st *stamp
	if b, err := os.ReadFile(filepath.Join(root, stampFile)); err == nil {
		var s stamp
		if err := json.Unmarshal(b, &s); err != nil || !strings.HasPrefix(s.Digest, "sha256:") ||
			(s.Commit != nil && !commitRe.MatchString(*s.Commit)) {
			reason(stampFile + " が読めない（形が違う）")
		} else {
			st = &s
		}
	} else if !os.IsNotExist(err) {
		reason(stampFile + " が読めない: " + err.Error())
	}

	var appliedCommit *string
	if b, err := os.ReadFile(filepath.Join(root, appliedFile)); err == nil {
		var a struct {
			Commit string `json:"commit"`
		}
		if err := json.Unmarshal(b, &a); err != nil || !commitRe.MatchString(a.Commit) {
			reason(appliedFile + " が読めない（形が違う）")
		} else {
			appliedCommit = &a.Commit
		}
	} else if !os.IsNotExist(err) {
		reason(appliedFile + " が読めない: " + err.Error())
	}

	switch {
	case appliedCommit != nil:
		info.Commit, info.Source = appliedCommit, "applied"
	case st != nil:
		info.Commit, info.Source = st.Commit, "image"
	}

	if st == nil {
		if len(info.Reasons) == 0 {
			reason(stampFile + " が無い（焼いたときの印が無いので、中身を確かめられない）")
		}
		return info
	}
	drift := false
	if st.Commit == nil {
		drift = true
		reason("焼いた元の commit が分からない（unknown）")
	}
	if st.Dirty {
		drift = true
		reason("焼いた checkout に commit していない変更があった")
	}
	if appliedCommit != nil && (st.Commit == nil || *st.Commit != *appliedCommit) {
		drift = true
		reason(appliedFile + " の commit と " + stampFile + " の commit が違う")
	}
	d, err := Digest(root)
	switch {
	case err != nil:
		reason("中身を数えられない: " + err.Error())
		if !drift {
			info.Drift = nil
			return info
		}
	case d != st.Digest:
		drift = true
		reason("中身が焼いたときと違う（手で書き換えた・足した・消した）")
	}
	info.Drift = &drift
	return info
}

func Main(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	root := Home()
	switch {
	case len(args) == 0:
		b, err := json.MarshalIndent(Read(root), "", "  ")
		if err != nil {
			fmt.Fprintln(stderr, "✗", err)
			return 1
		}
		fmt.Fprintln(stdout, string(b))
		return 0
	}
	fmt.Fprint(stderr, Usage)
	return 2
}
