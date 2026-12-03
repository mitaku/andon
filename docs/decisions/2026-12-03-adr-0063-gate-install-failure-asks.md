# ADR-0063 に、gate が道具を入れられなかった回の今の動きを追記する（打ち直さず、gate の問いになる）

- 日付: 2026-12-03
- 出典: ADR-0063 決めたこと 8（[adr/0063-language-tools-on-volume.md](../adr/0063-language-tools-on-volume.md)）と、`internal/issue/merge.go`

ADR-0063 は「gate が判定せずに返すと dispatcher が打ち直す」と書いたが、実際はふつうの課題で `needs_human` と kind が `irreversible` の gate の問いになり、積んだ課題で `behind` になる。ADR の本文は書き換えず、決めたこと 8 の下に日付つきで実際の動きを足す。決めたこと（満たせなければ gate は判定しない）と、gate の動きと `process/` は変えない。
