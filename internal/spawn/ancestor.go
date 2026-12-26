package spawn

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrUnsure は、git が「祖先でない」と答えたが、そう言い切れない（浅い clone・浅いかを読めない・途中の親を読めない）ことを表す。
var ErrUnsure = errors.New("祖先でないと言い切れない")

// IsAncestor は commit a が b の祖先か（同じ commit も含む）を確かめる。浅い clone は途中の親を持たず、git は祖先の commit も「祖先でない」と
// 答えるので、浅くないと確かめたときだけ「祖先でない」（false・nil）と読み、ほかは ErrUnsure を返す。祖先と出たときは、浅い clone でも信じる。
// a か b が手元に無い・git を打てないときは、ErrUnsure でない誤りを返す。git は args を打つ command を組む関数。
func IsAncestor(git func(args ...string) *exec.Cmd, a, b string) (bool, error) {
	ask := func() (bool, error) {
		// 差し替えの親（git replace）でなく、commit に書いてある親をたどる
		c := git("--no-replace-objects", "merge-base", "--is-ancestor", a+"^{commit}", b+"^{commit}")
		c.Env = append(c.Environ(), "LC_ALL=C")
		out, err := c.CombinedOutput()
		var ee *exec.ExitError
		switch {
		case err == nil:
			return true, nil
		case errors.As(err, &ee) && strings.Contains("\n"+string(out), "\nerror: "):
			// 途中の親が壊れていて読めない。git 2.43 は「祖先でない」と同じ 1 で、新しい git は 128 で終わる
			return false, fmt.Errorf("%w（%s）", ErrUnsure, firstLine(strings.TrimSpace(string(out))))
		case errors.As(err, &ee) && ee.ExitCode() == 1:
			return false, nil
		}
		return false, fmt.Errorf("git merge-base: %w %s", err, firstLine(strings.TrimSpace(string(out))))
	}
	if yes, err := ask(); yes || err != nil {
		return yes, err
	}
	if err := Shallow(git); err != nil {
		return false, err
	}
	// 答えてから浅いかを読むまでの間に親が揃った（ほかの process の --unshallow）なら、前の答えは浅いときのもの
	return ask()
}

// Shallow は、浅い clone か、浅いかを読めないとき、そのわけ（ErrUnsure）を返す。浅くなければ nil。
func Shallow(git func(args ...string) *exec.Cmd) error {
	switch out, err := git("rev-parse", "--is-shallow-repository").Output(); {
	case err != nil:
		return fmt.Errorf("%w（浅い clone かを読めない: %v）", ErrUnsure, err)
	case strings.TrimSpace(string(out)) != "false":
		return fmt.Errorf("%w（浅い clone で、途中の親が手元に無いことがある）", ErrUnsure)
	}
	return nil
}
