# CPU の記録のコマンドの頭は、tests/run の 1 回を最初の検査の名前を付けずに 1 つの頭にする

- 日付: 2026-12-16
- 出典: セルの CPU の記録の 1 週間を数えた調べ。7 日のコマンドの頭の上位 4 番目（10.7%）が `bash tests/lib/run-tests.sh tests/adr-index.sh` で、`tests/adr-index.sh` の重さに見えたが、中身は `tests/run` の 1 回の全体だった。`docs/dispatcher.md` の CPU の記録の「書かないもの」。

CPU の記録の `args` は頭から 2 つまでを残す。`tests/run` は `bash tests/lib/run-tests.sh <検査>…` を exec するので、1 回の頭は最初の検査の名前を付けて記録され、回が待った子の検査の CPU もその頭に入っていた。

`args` に `tests/run` の 1 回の本体（パスを整えて、`lib` の下の `run-tests.sh` になる語）が来たら、その語までで止める。`tests/run` の回は、渡した検査に依らず `bash tests/lib/run-tests.sh` の 1 つの頭にまとまる。`tests/isolation` と CI が本体を直に打つ回も同じ頭になり、頭では `tests/run` の回と見分けない。子の検査（`bash tests/<名前>.sh`）の頭は今までどおり。前に書いた記録の頭は書き換えない。
