# 画面の検査の場面の上限は、合計の時間でなく、最後に command が返ってからの待ちを測る

- 日付: 2026-12-24
- 出典: `tests/host/screen.mjs`・`tests/host/README.md`、負荷の下の時間切れが起きた PR https://github.com/mitaku/andon/pull/1172 ・ https://github.com/mitaku/andon/pull/1173 ・ https://github.com/mitaku/andon/pull/1180

`tests/host/screen.mjs` の `check` の上限（`SCREEN_CHECK_LIMIT_MS`、既定 10 秒）は、返らない待ちを FAIL にするためのものである。場面が打つ command が返るたびに、待ちを測り直す。本物の sh を何十回も通す場面は、負荷の下では、どの command も返っているのに合計が 10 秒を超えて落ちていた。

FIFO を読んで止まったかは、場面の 1 組が 3 秒を超えたかでなく、sh を時間切れ（5 秒）で止めたかで見る。

捨てた案:

- 上限を延ばす。返らない場面が落ちるまでの待ちが場面の数だけ延び、負荷が重ければまた超える。
- 場面の中の組を減らすか、場面を組ごとに分ける。減らすと見る形が減り、分けても 1 組の時間が負荷で延びる。
