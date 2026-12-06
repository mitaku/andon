# ADR-0068 に、ruleset が読めない巡では dispatcher が gate を回し直さないことを追記する

- 日付: 2026-12-06
- 出典: ADR-0068 決めたこと 4（[adr/0068-reserve-then-update.md](../adr/0068-reserve-then-update.md)）と、`internal/issue/merge.go` の `guardLost`、`internal/gate/ruleset.go` の `RepoReserve`

ADR-0068 決めたこと 4 は「ruleset が読めないときは、働かない repo として扱う」と書いた。dispatcher の回し直し（`guardLost`）もこの読み方で、読めない巡ごとに、仕組みが働く repo として通した判定を同じ head で回し直していた。読みが揺れると毎分回し直しうる。dispatcher の回し直しは、既定の branch か ruleset が読めない巡を働かない repo に変わったと読まず、回し直さずに次の巡で聞き直す形に改める。gate の判定と `andon issue impact` の事実は、読めないときを今までどおり働かない repo として扱う。ADR の本文は書き換えず、決めたこと 4 の下に日付つきで足す。
