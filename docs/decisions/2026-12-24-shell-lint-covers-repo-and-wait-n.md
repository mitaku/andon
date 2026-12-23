# シェルの書き方の検査は repo の全部のシェルを見て、空振りを受けない wait -n を落とす

- 日付: 2026-12-24
- 出典: `tests/run` の runner を直した https://github.com/mitaku/andon/pull/1172 と、同じ誤りが `model/check` に書かれてレビューで止まった https://github.com/mitaku/andon/pull/1184

- bash 5.2 の `wait -n` は、負荷の下で、終わりを返していない子がいるのに 127 で帰り、`-p` の変数を置かないことがある。その子は次の `wait -n` が返す。これを子の終わりか終了コードとして受け取るシェルを、`tests/shell-lint.sh` の規則 `wait-n` が落とす。
- 通す形は 2 つだけにする。1 つは、ループの中の `wait -n -p pid` の直後で `"${pid:-}"` が空かを見て、空なら打ち直す形（手本は `tests/lib/run-tests.sh` の `reap`）。もう 1 つは、`while` の条件が `jobs` で走っている数を読み直し、本体が `wait -n || true` だけの形（手本は `tests/schema.sh`）。ほかの形で害が無い行は、その行の注釈に「# shell-lint: ok」と理由を書いて外す。誤りの形を並べて探すと、並べていない書き方を素通りするので、通す形のほうを決めた。
- `tests/shell-lint.sh` が見る範囲を、`tests/` と検証の道の下から、repo の全部のシェルに広げる。2 度目の誤りは、`tests/` の外にあって CI が回す `model/check` に書かれた。範囲を規則ごとに分けず、前からある 3 つの規則（`eq-glob`・`digit`・`awk-v`）も同じ範囲を見る。
- 1 行の文字列の中の `wait -n`（`bash -c '…'` や `eval`）は、文の中の語と見分けられないので見ない。
