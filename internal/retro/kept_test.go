package retro

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// keptIn は apply-main.sh の本文から、当て直しの記録の previous を切る件数（previous= の行の jq の .[:N]）を読む。
// 行が無いか、行が1つでなければ -1。
func keptIn(script string) int {
	m := regexp.MustCompile(`(?m)^\s*previous=\$\(jq .*\| \.\[:([0-9]+)\]'`).FindAllStringSubmatch(script, -1)
	if len(m) != 1 {
		return -1
	}
	n, _ := strconv.Atoi(m[0][1])
	return n
}

// TestAppliedKeptMatchesApplyMain は、appliedKept が image/apply-main.sh が previous に残す件数と同じことを見る。
// 件数をずらした写しと、行を消した写しで外れることも確かめる。
func TestAppliedKeptMatchesApplyMain(t *testing.T) {
	b, err := os.ReadFile("../../image/apply-main.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if got := keptIn(s); got != appliedKept {
		t.Fatalf("image/apply-main.sh が previous に残す件数は %d、appliedKept は %d", got, appliedKept)
	}
	shifted := regexp.MustCompile(`\| \.\[:([0-9]+)\]'`).ReplaceAllString(s, "| .[:1${1}]'")
	if got := keptIn(shifted); got == appliedKept || got < 0 {
		t.Errorf("件数をずらした写しで %d を読んだ（appliedKept は %d）", got, appliedKept)
	}
	gone := regexp.MustCompile(`(?m)^\s*previous=\$\(jq .*$`).ReplaceAllString(s, "")
	if got := keptIn(gone); got != -1 {
		t.Errorf("行を消した写しで %d を読んだ", got)
	}
}
