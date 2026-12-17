# fail を期待する記録は、終了コード 1〜125 だけを期待どおりと数える

- 日付: 2026-12-17
- 出典: `docs/contract.md` §24 の `andon issue record` と記録の確かめ（`internal/contract/contract.go` の `Run.Met`）

`andon issue record --expect fail` の記録が期待に合うのは、終了コードが 1〜125 のときだけとする。検査が動いていない終了コード、つまり command が見つからない 127・実行できない 126・signal で止まった `-1`・shell が子の signal を写す 128 以上は、fail を期待しても期待どおりと数えない。`pass` の数え方（終了コード 0 だけ）は変えない。

この判定は `Run.Met` が1か所で持ち、記録を読む口（`andon issue record` の終了コード・`andon issue submit` と gate の `CheckRuns`・`andon issue review-request` の変種の記録・PR の Artifacts の「検証」の注記）はどれもこれを使う。

前は 0 以外を全部期待どおりと数えていた。そのため `bash -c '<打ち間違えた command>'` のように検査が走らずに終わった記録も、「誤りを戻すと検査が落ちる」証拠として通っていた。

捨てた案:

- 外すのを 126・127・`-1` だけにする。shell を通した command は、子が signal で止まると 128＋signal の番号で終わる。これも検査が落ちたことを示さないので、128 以上も外した。
- 外す終了コードを command ごとに選べる旗を足す。今の記録の使い方に、128 以上で落ちる検査を証拠にする場面が無く、旗は要らない。
