//go:build !linux

package spawn

import (
	"os"
	"path/filepath"
)

// holdDir（Linux 以外）は、dir の本当のパス（symlink を辿った絶対パス）を返す。確かめたあとの差し替えは防がない（Andon のセルは Linux）。
func holdDir(dir string) (at, real string, held []*os.File, err error) {
	if dir == "" {
		return dir, "", nil, errNoWorktree
	}
	if real, err = filepath.EvalSymlinks(dir); err == nil {
		real, err = filepath.Abs(real)
	}
	return real, real, nil, err
}
