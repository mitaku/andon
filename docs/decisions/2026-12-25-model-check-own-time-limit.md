# model/check は job の上限より短い自分の時間の上限を持ち、超えたら失敗で終わる

- 日付: 2026-12-25
- 出典: `.github/workflows/model.yml` の job `model` の `timeout-minutes: 30` と、`cancelled` を飛ばす dispatcher の CI の信号

- `model/check` は全体に上限を持つ。秒は環境変数 `MODEL_TIMEOUT` で、既定は 1680（28 分）。超えたら走っている検査を止め、理由の 1 行を出して終了コード 1 で終わる。job の上限に当たった run は `cancelled` になり、main の赤として届かないので、手前で失敗にする。
- job の `timeout-minutes` は 30 のまま変えない。workflow の step の上限にはしない。手元で打っても同じに落ち、走っている検査を `model/check` が自分で止められる形にする。
- `--draft` にも同じ上限を掛ける。これより長くかかる下書きを回すときは、`MODEL_TIMEOUT` を延ばす。
- 上限を測るのは本体を裏に回した親で、本体は自分のプロセスの組を持つ。本体の中で前で走るコマンドが返らなくても、組ごと止めるためである。
