# dispatcher が並行の枠の数を 5 分ごとに記録に残す

- 日付: 2026-12-22
- 出典: [ADR-0079](../adr/0079-measured-waste-before-raising-parallel.md) 決めたこと 6 の数え直し（2026-12-17）。枠が 3 つ以上動いていた時間が、kanban の履歴からの近似で 43〜63% の幅でしか出せなかった

dispatcher は、プロジェクトを回した直後に、前の記録から 5 分たっていれば、並行の枠の数（`limit`・`working`・`waiting`・`behind`・`reserved`・`free`）を時刻つきで `~/.local/state/andon/dispatcher/<slug>.slots.jsonl` に 1 行足す。数え方は `andon waiting list` と同じ `internal/waiting` で、上限の値と起動の振る舞いは変えない。形と読み方は `docs/dispatcher.md` の §2.20 にある。

- 間は、並べて読む CPU の記録と同じ 5 分にする。
- 行は消さない。1 年で約 10 MB で、前の見直しの窓と比べるのに使う。
- 数えるのを止めずに飛ばしたもの（読めない `project.json` など）の理由は、行の `warn` に残す。既定の上限で数えた行を、本物の上限の行と取り違えないため。

捨てた案:

- 数が変わった時だけ書く。変わったかを見るには巡（5 秒ごと）のたびに kanban の全部の課題を読む要があり、2026-12-22 のセルでは 1 回に CPU を 0.5 秒ほど使う。変わらない間と dispatcher が止まっていた間の見分けもつかない。
- 空きを見る段（§2.13）の数えを使い回して書く。15 分に 1 回で、`idle_minutes` が 0 のときと Chief of Staff の留守の間は数えない。
- CPU の記録の行に足す。CPU の記録はセルに 1 つで、枠はプロジェクトごとにある。CPU の記録は 14 日で消える。
