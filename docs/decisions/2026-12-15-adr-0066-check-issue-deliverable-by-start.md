# 点検のルーチンが足した課題の deliverable=report は、Chief of Staff が手で打たず、andon issue start が起動のときに書く

- 日付: 2026-12-15
- 出典: ADR-0066 決めたこと 4 の細部（2 つ目）の改め。点検のルーチンが足した課題を起動するとき、起動の口が成果の形を報告にする変更（https://github.com/mitaku/andon/pull/1031）

[ADR-0066](../adr/0066-deliverable-report.md) 決めたこと 4 の細部は、ルーチンが足した点検の課題に、Chief of Staff が起動の前に `kanban set <id> deliverable=report` を打つと書いていた。この手順をやめ、`andon issue start` が書く形に改めた。

決めたこと:

1. 点検の課題は、ルーチンが足した課題のうち、repo があり、タイトルが「点検: 」で始まる課題である（`internal/issue/start.go` の `checkIssue`）。
2. `andon issue start` は、点検の課題を Chief of Staff の端末で起動するとき、ほかの予約キーの既定と一緒に `deliverable=report` を書く。キーが無いときと、`report` なのに書いた時点の Chief of Staff が書いていない（gate と同じ `ledger.DeliverableOf` の照合が外れる）ときに書く。Chief of Staff が選んだ別の値（`pr` など）は変えない。
3. Chief of Staff でない端末から起動したときは書けないので、`pr` のまま起動せず、打つ `kanban set` の行を出して断る。
4. 書き手が Chief of Staff であることは変えない。書くのは Chief of Staff の端末で打つ `andon issue start` なので、ADR-0066 決めたこと 10 の照合も通る。

理由: 手で打つ手順は空きの通知の手引きにしか無かった。定時に撃たれた点検の課題はその手引きを通らずに起動され、`deliverable` が既定の `pr` のまま担当が働き、返し方を前の点検の記録から探すことが 2 回あった。

捨てた案:

- 手で打つ手順を、起動の前に読むほかの手引きにも写す。定時に撃たれた課題がどの手引きも通らずに起動される道が残る。
- kanban のルーチンの定義に予約キーを書けるようにする。ADR-0066 決めたこと 4 で捨てた案と同じで、kanban の形式を変える話になる。
