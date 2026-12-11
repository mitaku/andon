# ADR-0068 に、ruleset を続けて読めない回し直しを 10 回目に Chief of Staff へ知らせることを追記する

- 日付: 2026-12-12
- 出典: ADR-0068 決めたこと 4 の 2026-12-06 の追記（[adr/0068-reserve-then-update.md](../adr/0068-reserve-then-update.md)）と、`internal/issue/merge.go` の `guardLost`

2026-12-06 の追記で、dispatcher の回し直し（`guardLost`）は、既定の branch か ruleset が読めない巡を、働かない repo に変わったと読まなくなった。回し直さずに次の巡で聞き直すだけで、通知も問いも出さない。読めない状態が続くと、オーナーが ruleset を戻したときの回し直しが黙って止まったままになる。続けて読めない巡（条件表が読めない巡も）を merge が記録の `rules_unread` に数え、数が 10 に届いた続きごとに 1 回だけ、dispatcher が記録を読んで Chief of Staff に通知 `gate`（今の判定の `decision` に `ruleset_unread: true`）を届ける形に改める。届けた印は dispatcher の控えに持つ。読めた巡で数えを消し、gh の上限の巡は数えない。上限のあとも回し直さない。新しい通知の kind は足さない。ADR の本文は書き換えず、決めたこと 4 の下に日付つきで足す。
