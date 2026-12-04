# ADR-0068 に、dispatcher が ruleset を読む回数の今の形を追記する（repo ごとにまとめず、要る課題がそれぞれ読む）

- 日付: 2026-12-04
- 出典: ADR-0068 決めたこと 4（[adr/0068-reserve-then-update.md](../adr/0068-reserve-then-update.md)）と、`internal/issue/merge.go` の `guardLost`、`internal/issue/reserve.go` の `updateFront`、`internal/issue/impact.go`

ADR-0068 決めたこと 4 の細部は「dispatcher は巡ごとに repo につき 1 回読む」と書いた。実装は読んだ値を課題の間で分け合わず、要る課題がそれぞれ読む。回し直しの見張りは、印（`reserve_update`）のある課題ごとに 1 分に 1 回読む。ADR の本文は書き換えず、決めたこと 4 の下に日付つきで実際の形を足す。読みを分け合う実装はしない。決めたことと、コードの動きは変えない。
