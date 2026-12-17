# ADR-0068 に、設定を戻したときに gate を回し直す対象の今の動きを追記する（記録の reserve_update で見分ける）

- 日付: 2026-12-04
- 出典: ADR-0068 決めたこと 5（[adr/0068-reserve-then-update.md](../adr/0068-reserve-then-update.md)）と、`internal/issue/merge.go` の `guardLost`
- 覆された（一部。`needs_human` と merge: person の `approve` も回し直すこと）: [2026-12-17-adr-0086-gate-drops-stale-base.md](2026-12-17-adr-0086-gate-drops-stale-base.md)

ADR-0068 決めたこと 5 の細部は、オーナーが ruleset を戻したときに回し直す対象を「`base_ahead` が 1 以上のまま通した `review` の課題」と書いた。実装は、gate の記録に `reserve_update` がある判定（仕組みが働く repo として古い base を見ずに `approve` か `needs_human` を決めたもの）を全部回し直す。`base_ahead` が 0 の判定も回し直す。働く repo の間は衝突の無い rebase を頼まないので、決めたあとに main が検査の置き場を変えても課題がそのまま残るからである。ADR の本文は書き換えず、決めたこと 5 の下に日付つきで実際の動きを足す。決めたことと、gate と dispatcher の動きと `docs/contract.md`・`docs/dispatcher.md` の記述は変えない（この 2 つはもう実装のとおりに書いてある）。

同じ日に、ADR-0068 の決定の索引の「まだ実装していない」の行を実装に合わせて直した。決めたこと 1〜7・10〜12・15 は実装があり「生きている」にした。決めたこと 16 の実測は 2026-11-30 に済んでいて「役目を終えた」にした。決めたこと 17 は main の ruleset がまだ切り替わっていないので「まだ実装していない」のままにした。
