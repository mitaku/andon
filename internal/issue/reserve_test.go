package issue

import (
	"testing"
	"time"

	"andon/internal/contract"
)

// 列の読みは、同じ repo の列のどれかが rulesFresh の内に読んだ ruleset の結果を使い回す。古い・先の時刻・読めない時刻・知らない値・
// ほかの repo・片付いた課題の記録は使わない。
func TestFreshRules(t *testing.T) {
	now, _ := time.Parse(time.RFC3339, "2026-12-10T10:00:00Z")
	at := func(d time.Duration) string { return now.Add(d).UTC().Format(time.RFC3339) }
	pr := func(repo string) string { return "https://github.com/" + repo + "/pull/1" }
	q := func(rules, rulesAt string) *contract.Queued { return &contract.Queued{Rules: rules, RulesAt: rulesAt} }
	for _, c := range []struct {
		name   string
		prev   *contract.Queued
		others map[string]contract.Settled
		word   string
		ok     bool
	}{
		{"記録が無ければ読み直す", nil, nil, "", false},
		{"自分の前の読みを使う", q("none", at(-time.Minute)), nil, "none", true},
		{"同じ repo のほかの課題の読みを使う", nil,
			map[string]contract.Settled{"A-1": {PR: pr("example/app"), Queue: q("works", at(-2 * time.Minute))}}, "works", true},
		{"一番新しい読みを使う", q("works", at(-4 * time.Minute)),
			map[string]contract.Settled{"A-1": {PR: pr("example/app"), Queue: q("none", at(-time.Minute))}}, "none", true},
		{"古い読みは使わない", q("none", at(-rulesFresh)), nil, "", false},
		{"先の時刻は使わない", q("none", at(time.Minute)), nil, "", false},
		{"読めない時刻は使わない", q("none", "yesterday"), nil, "", false},
		{"知らない値は使わない", q("maybe", at(-time.Minute)), nil, "", false},
		{"ほかの repo の読みは使わない", nil,
			map[string]contract.Settled{"A-1": {PR: pr("example/other"), Queue: q("none", at(-time.Minute))}}, "", false},
		{"片付いた課題の読みは使わない", nil,
			map[string]contract.Settled{"A-1": {PR: pr("example/app"), State: "MERGED", Queue: q("none", at(-time.Minute))}}, "", false},
		{"列にいない課題は飛ばす", nil,
			map[string]contract.Settled{"A-1": {PR: pr("example/app")}}, "", false},
	} {
		word, _, ok := freshRules(c.prev, c.others, "example/app", now)
		if word != c.word || ok != c.ok {
			t.Errorf("%s: freshRules = %q %v, want %q %v", c.name, word, ok, c.word, c.ok)
		}
	}
}
