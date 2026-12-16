// Package fsglob は filepath.Glob と同じ形でパスを一覧する。違いは、一覧できない・探せないフォルダ（権限の無いフォルダなど）を
// 黙って外さず、誤りとして返すこと。filepath.Glob は形の誤り（filepath.ErrBadPattern）しか返さず、読めないフォルダを
// 当たりの無いフォルダと同じに扱う。読めないものを無いと取り違えないため、テストの外では filepath.Glob でなくこちらを使う
// （.golangci.yml の forbidigo が filepath.Glob を断る）。
//
// 無いもの（fs.ErrNotExist と、途中がフォルダでない syscall.ENOTDIR）は今までどおり当たりなしで、誤りにしない。
package fsglob

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// Glob は pattern に当たるパスを filepath.Glob と同じ順で返す。一覧できないフォルダがあれば、そこまでの当たりは捨てて誤りを返す。
func Glob(pattern string) ([]string, error) {
	if _, err := filepath.Match(pattern, ""); err != nil {
		return nil, err
	}
	if !hasMeta(pattern) {
		if _, err := os.Lstat(pattern); err != nil {
			if absent(err) {
				return nil, nil
			}
			return nil, err
		}
		return []string{pattern}, nil
	}
	dir, file := filepath.Split(pattern)
	dir = cleanDir(dir)
	if !hasMeta(dir) {
		return glob(dir, file, nil)
	}
	if dir == pattern {
		return nil, filepath.ErrBadPattern
	}
	dirs, err := Glob(dir)
	if err != nil {
		return nil, err
	}
	var m []string
	for _, d := range dirs {
		if m, err = glob(d, file, m); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// glob は dir の中で pattern に当たる名前を matches に足す。dir が無いかフォルダでなければ足さずに返す。
func glob(dir, pattern string, matches []string) ([]string, error) {
	fi, err := os.Stat(dir)
	if err != nil {
		if absent(err) {
			return matches, nil
		}
		return nil, err
	}
	if !fi.IsDir() {
		return matches, nil
	}
	entries, err := readDir(dir)
	if err != nil {
		if absent(err) {
			return matches, nil // Stat のあとに消えた・替わった。はじめから無かったのと同じ
		}
		return nil, err
	}
	for _, e := range entries {
		ok, err := filepath.Match(pattern, e.Name())
		if err != nil {
			return nil, err
		}
		if ok {
			matches = append(matches, filepath.Join(dir, e.Name()))
		}
	}
	return matches, nil
}

// readDir は os.ReadDir。検査が、Stat のあとに消える・替わる順を打つための口。
var readDir = os.ReadDir

func absent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// cleanDir は filepath.Glob の cleanGlobPath と同じ: 空は "."、末尾の区切りは落とす（根は根のまま）。
func cleanDir(path string) string {
	switch path {
	case "":
		return "."
	case string(filepath.Separator):
		return path
	default:
		return path[:len(path)-1]
	}
}

func hasMeta(path string) bool {
	magic := `*?[`
	if runtime.GOOS != "windows" {
		magic = `*?[\`
	}
	return strings.ContainsAny(path, magic)
}
