package spawn

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sys/unix"
)

// 再開の合図（herdr-core 0.1.23 の OSC 7577。ADR-0082 決めたこと 3）。端末の中のプログラムが、端末を失ったあとに
// herdr-core がその端末の中身を起動し直す command を、端末へ書いておく。herdr-core は合図を、端末に渡した
// 環境変数 OSC7577_TOKEN で署名された列としてだけ受け取り、pid が端末の最初のプロセスかその子孫のときだけ覚える。
// 合図を組んで書くのはここだけにする（dispatcher と Chief of Staff の2つの口が同じ形の列を書く）。
//
// 列の形（herdr-core の crates/herdr-core/src/resume/protocol.rs）:
//
//	ESC ] 7577 ; pid=<pid>:time=<unix 秒>:argv=<b64>,<b64>,…:cwd=<b64>:mac=<sha256(本体 + ":" + token) の16進> BEL
//
// b64 は標準の base64（= を付ける）。herdr-core は時刻が自分の時計と 60 秒より離れた合図を捨てる。

// ResumeKeyEnv は herdr-core が端末に渡す署名の鍵の環境変数。
const ResumeKeyEnv = "OSC7577_TOKEN"

const (
	resumeOpen   = "\x1b]7577;"
	resumeLimit  = 8192 // 列（頭から終わりの BEL まで）の上限
	resumeMaxArg = 64   // command の語の上限
)

// ErrNoResumeToken は、環境変数 OSC7577_TOKEN が無い（herdr-core が 0.1.23 より古い・hc の端末の外）。
var ErrNoResumeToken = errors.New("OSC7577_TOKEN が無い（herdr-core が再開の合図を受けない）")

// ResumeSignal は再開の合図の列を組む。herdr-core が受け取らない形（語が多すぎる・command の頭が相対パス・
// 制御文字・作業フォルダが絶対パスでない・列が長すぎる）なら組まずにエラーを返す。
func ResumeSignal(token string, pid int, now time.Time, argv []string, cwd string) ([]byte, error) {
	switch {
	case token == "":
		return nil, ErrNoResumeToken
	case pid <= 0:
		return nil, fmt.Errorf("再開の合図の pid が不正: %d", pid)
	case len(argv) == 0 || len(argv) > resumeMaxArg:
		return nil, fmt.Errorf("再開の command の語は 1 から %d まで（%d 語）", resumeMaxArg, len(argv))
	case !resumeCommand(argv[0]):
		return nil, fmt.Errorf("再開の command の頭 %q は絶対パスか、区切りを含まない名前にする", argv[0])
	case cwd != "" && !filepath.IsAbs(cwd):
		return nil, fmt.Errorf("再開の作業フォルダ %q が絶対パスでない", cwd)
	}
	words := make([]string, len(argv))
	for i, a := range argv {
		if hasControl(a) {
			return nil, fmt.Errorf("再開の command の %d 語目に制御文字がある", i+1)
		}
		words[i] = base64.StdEncoding.EncodeToString([]byte(a))
	}
	body := fmt.Sprintf("pid=%d:time=%d:argv=%s", pid, now.Unix(), strings.Join(words, ","))
	if cwd != "" {
		if hasControl(cwd) {
			return nil, errors.New("再開の作業フォルダに制御文字がある")
		}
		body += ":cwd=" + base64.StdEncoding.EncodeToString([]byte(cwd))
	}
	body += ":mac=" + resumeMAC(body, token)
	frame := resumeOpen + body + "\a"
	if len(frame) > resumeLimit {
		return nil, fmt.Errorf("再開の合図が %d バイトで、上限の %d を超える", len(frame), resumeLimit)
	}
	return []byte(frame), nil
}

func resumeMAC(body, token string) string {
	sum := sha256.Sum256([]byte(body + ":" + token))
	return hex.EncodeToString(sum[:])
}

func resumeCommand(s string) bool {
	if filepath.IsAbs(s) {
		return true
	}
	return s != "" && !strings.HasPrefix(s, "-") && !strings.ContainsRune(s, '/') && s != "." && s != ".."
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}

// 書く先。検査が差し替える。
var (
	resumeTTY    = "/dev/tty"
	resumeStdout = os.Stdout
)

// ArmResume は、自分の端末へ再開の合図を書く。pid は戻す対象のプログラム（端末の最初のプロセスか、その子孫）、
// argv は端末を失ったあとに herdr-core が起動する command、cwd はその作業フォルダ。
// OSC7577_TOKEN が空なら 1 バイトも書かず ErrNoResumeToken を返す。書く先は制御端末（/dev/tty）で、開けなければ
// 標準出力が端末のときだけそこへ書く。どちらも無ければ書かずにエラーを返す。
// 呼ぶ側は、エラーでも自分の起動を止めない（合図が出なければ、今までどおり受け皿が戻す。ADR-0082 決めたこと 2）。
func ArmResume(pid int, argv []string, cwd string) error {
	sig, err := ResumeSignal(os.Getenv(ResumeKeyEnv), pid, time.Now(), argv, cwd)
	if err != nil {
		return err
	}
	if f, err := os.OpenFile(resumeTTY, os.O_WRONLY|unix.O_NOCTTY, 0); err == nil {
		_, werr := f.Write(sig)
		cerr := f.Close()
		if werr != nil {
			return fmt.Errorf("再開の合図を %s に書けない: %v", resumeTTY, werr)
		}
		return cerr
	}
	if resumeStdout == nil || !IsTerminal(resumeStdout) {
		return errors.New("再開の合図を書く端末が無い（制御端末も、端末の標準出力も無い）")
	}
	if _, err := resumeStdout.Write(sig); err != nil {
		return fmt.Errorf("再開の合図を標準出力に書けない: %v", err)
	}
	return nil
}

// ProcAge はプロセス pid が始まってからの時間（/proc/<pid>/stat の starttime と /proc/uptime から）。
// 読めなければエラー。
func ProcAge(pid int) (time.Duration, error) {
	if pid <= 0 {
		return 0, fmt.Errorf("pid が不正: %d", pid)
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, err
	}
	up, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	return procAge(string(stat), string(up))
}

// clockTicks は /proc の時刻の単位（USER_HZ。Linux の ABI で 100 に決まっている）。
const clockTicks = 100

func procAge(stat, uptime string) (time.Duration, error) {
	// comm（2 つ目の欄）は括弧の中に空白や括弧を含みうるので、最後の ')' のあとから数える
	at := strings.LastIndexByte(stat, ')')
	if at < 0 {
		return 0, errors.New("/proc/<pid>/stat の形が読めない")
	}
	fields := strings.Fields(stat[at+1:])
	// ')' のあとの欄は state（3 番目）から始まる。starttime は 22 番目
	if len(fields) < 20 {
		return 0, errors.New("/proc/<pid>/stat に starttime が無い")
	}
	start, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("/proc/<pid>/stat の starttime が読めない: %v", err)
	}
	up := strings.Fields(uptime)
	if len(up) == 0 {
		return 0, errors.New("/proc/uptime が読めない")
	}
	secs, err := strconv.ParseFloat(up[0], 64)
	if err != nil {
		return 0, fmt.Errorf("/proc/uptime が読めない: %v", err)
	}
	age := time.Duration(secs*float64(time.Second)) - time.Duration(start)*time.Second/clockTicks
	if age < 0 {
		age = 0
	}
	return age, nil
}

// SetResumeTTYForTest は合図を書く先を path に替え、戻す関数を返す（ほかの package の検査が使う）。
func SetResumeTTYForTest(path string) func() {
	old, oldOut := resumeTTY, resumeStdout
	resumeTTY, resumeStdout = path, nil
	return func() { resumeTTY, resumeStdout = old, oldOut }
}
