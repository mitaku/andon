# ADR-0041 の価値の仮説の C の割合を、行数の C と実行面の C を除いて数える

- 日付: 2026-12-08
- 出典: オーナーの決定 2026-12-08。ADR-0041（[adr/0041-delegation-cap-out-of-command.md](../adr/0041-delegation-cap-out-of-command.md)）の価値の仮説 5 の訂正の行

ADR-0041 の価値の仮説 5 が効いたかを見る「最後の判定が C の割合が 20% 以下」は、行数の C と実行面の C の課題を、分母と分子の両方から除いて数える。行数の C は、C の理由に `size_human_lines` を超えた行数を含む課題である。実行面の C は、C の理由に `path image/`・`path package/host/`・`path .github/workflows/` で始まる行を含む課題で、gate が B の理由として付ける `実行面 <パス>` は数えない。見る日の観察で、残った C の多くがこの 2 つで、ADR-0041 が下げようとした C ではないと分かったためである。ADR-0041 の決めたことは変えない。
