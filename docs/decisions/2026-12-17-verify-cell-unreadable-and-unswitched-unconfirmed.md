# 検証の地図の本物の記録を読む道は、読めない行と switched_at の無い回を未確認に倒す

- 日付: 2026-12-17
- 出典: 検証の地図 `.claude/skills/verify-andon/features/README.md` の「本物の記録を読む」と `.claude/skills/verify-andon/features/otel.md` の `ot-breakdown-codex` と落とし穴

検証の地図の本物の記録を読む道（`.claude/skills/verify-andon/scripts/cell.sh` を読む道）について、3 つを決める。

1. `since` と `dsince` は記録を 1 行ずつ読む。JSON の object として読めない行があっても、その後ろの行を読む。読めない行があった回は、そのあとの ok を note に替え、道の終了コード 0 を 3（未確認）にする。読めない行は時刻で絞れないので、間の出来事を数え落としているかもしれない。空の行は読めない行に数えない。NUL を含むファイルと先の無い symlink も読めないものに数える。
2. 検証する commit を当てた回の記録に `switched_at` が無いとき、`cell.sh` は dispatcher の記録を読む間の下の端を今までどおり当てた時刻に戻し、その印 `d_nosw` を立てる。結果の記録を前のパッケージの dispatcher が書いたか見分ける段（`.claude/skills/verify-andon/scripts/journeys/otel.sh` の `ot-breakdown`・`ot-breakdown-codex`・`ot-knowledge`・`ot-ciwait`）は、その回を端が決まらないと扱って未確認にする。
3. `ot-breakdown-codex` は、当てたあとに Codex で起動し、打たれたプロンプトのターンを持つ課題のうち、当てた dispatcher が書いた結果の記録を持つ最初の課題を読む。`ot-trace-codex` が選んだ最初の課題だけを読むと、その課題の結果の記録を前の dispatcher が書いていたとき、結果の記録は書き直されないので、以後ずっと未確認のままになる。

捨てた案:

- 読めない行で道を止める。後ろの段がどれも行を出さなくなり、どの段が読めない記録に当たったかが分からなくなる。
- `switched_at` が無い回は、`dsince` を読むすべての道で間を空にする。gate や通知の道の読み方まで変わり、この変更の範囲を超える。その道の扱いは別に決める。
- 読めない行の前後の読めた行の時刻がどちらも間の外なら、その行も間の外と読んで数えない。記録は時刻の順に書かれるとは限らず（並べて書く書き手がある）、前後の行で間の外と決められない。そのため、当てる前の古い記録に壊れた行が 1 行あると、その記録を読む道は直すまで未確認のままになる。
