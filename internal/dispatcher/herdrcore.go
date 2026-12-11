package dispatcher

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// App が置いた herdr-core を、作り直しで消えない置き場へ写す（ADR-0082 決めたこと 15）。
// ~/.local/bin はコンテナ層で、作り直すと image の中身に戻る。~/.local/state は volume なので、写しは残る。
// 写すのは dispatcher の見回りの頭と boot。boot はセルを作り直したあと、写しと種のうち新しいほうへ繋ぐ（決めたこと 16）。

// HerdrCoreBin は App が置く herdr-core（~/.local/bin/herdr-core）。
func HerdrCoreBin(home string) string {
	return filepath.Join(home, ".local", "bin", "herdr-core")
}

// HerdrCoreCopy は写しの置き場（~/.local/state/andon/herdr-core/herdr-core）。
func HerdrCoreCopy(home string) string {
	return filepath.Join(home, ".local", "state", "andon", "herdr-core", "herdr-core")
}

// herdrCoreVersionWait は --version を待つ上限。止まった herdr-core で見回りを止めない。
var herdrCoreVersionWait = 10 * time.Second

var herdrCoreVersionRe = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// HerdrCoreVersion は path の --version を打ち、出力の最初の数字 3 つを返す。通らない・読めないなら ok は false。
func HerdrCoreVersion(path string) (v [3]int, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), herdrCoreVersionWait)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return v, false
	}
	m := herdrCoreVersionRe.FindSubmatch(out)
	if m == nil {
		return v, false
	}
	for i := range v {
		n, err := strconv.Atoi(string(m[i+1]))
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// HerdrCoreNewer は a が b より新しいか（数字 3 つを数として比べる）。
func HerdrCoreNewer(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// VersionString は数字 3 つを x.y.z にする。
func VersionString(v [3]int) string {
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}

// KeepHerdrCore は ~/.local/bin/herdr-core が実ファイルなら、写しの置き場へ同じ中身を置く。
// 無い・symlink・実ファイルでないなら何もしない。写しと大きさも更新の時刻も同じなら写さない。
// 開いた fd の中身を写すので、確かめてから読むまでに symlink へ差し替えられても、確かめたものだけを写す。
// 一時のファイルに書き、--version が通ることを確かめてから名前を替える。App のファイルには触らない。
// 写したら、写したもののバージョン（x.y.z）を返す。写さなかったら空。
func KeepHerdrCore(home string) (string, error) {
	return KeepHerdrCoreFrom(home, HerdrCoreBin(home))
}

// KeepHerdrCoreFrom は src（App が置いた herdr-core か、boot が繋ぎ直す途中で退けて残ったもの）を写しの置き場へ写す。形は KeepHerdrCore と同じ。
func KeepHerdrCoreFrom(home, src string) (string, error) {
	f, err := os.OpenFile(src, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ELOOP) {
			return "", nil // 無いか symlink（boot が種へ繋いだもの）
		}
		return "", fmt.Errorf("%s を開けない: %w", src, err)
	}
	defer f.Close() //nolint:errcheck // 読むだけで開いたファイル。閉じる失敗で写しは変わらない
	st, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("%s を読めない: %w", src, err)
	}
	if !st.Mode().IsRegular() {
		return "", nil
	}
	dst := HerdrCoreCopy(home)
	if cur, err := os.Stat(dst); err == nil && cur.Mode().IsRegular() && cur.Size() == st.Size() && cur.ModTime().Equal(st.ModTime()) {
		return "", nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".herdr-core-*")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	keep := false
	defer func() {
		if !keep {
			os.Remove(name) //nolint:errcheck // 一時のファイルの片付け。残っても次に写すときに困らない
		}
	}()
	n, err := io.Copy(tmp, f)
	if err == nil && n != st.Size() {
		err = fmt.Errorf("%s を写している間に大きさが変わった（%d → %d バイト）", src, st.Size(), n)
	}
	if err == nil {
		err = tmp.Chmod(0o755)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	v, ok := HerdrCoreVersion(name)
	if !ok {
		return "", fmt.Errorf("%s の --version が通らないので写さない", src)
	}
	// 次の見回りで写し直さないよう、更新の時刻を元に揃える
	if err := os.Chtimes(name, st.ModTime(), st.ModTime()); err != nil {
		return "", err
	}
	if err := os.Rename(name, dst); err != nil {
		return "", err
	}
	keep = true
	return VersionString(v), nil
}

// herdrCore は見回りの頭で App の herdr-core を写す。失敗しても見回りは止めず、ログに 1 行出す（同じ理由は続けて出さない）。
func (c *Dispatcher) herdrCore() {
	if c.Home == "" {
		return
	}
	v, err := KeepHerdrCore(c.Home)
	switch {
	case err != nil:
		if msg := "herdr-core を写せない: " + err.Error(); msg != c.herdrLogged {
			c.herdrLogged = msg
			c.logf("%s", msg)
		}
	case v != "":
		c.herdrLogged = ""
		c.logf("herdr-core: App が置いた %s を %s へ写した", v, HerdrCoreCopy(c.Home))
	}
}
