# tests/host/

Herdr App の mod（`package/host/` の下）の画面を、偽の API で描かせて見る検査の置き場。入口は `tests/host.sh` で、画面の検査は `screen.mjs` にある。

## 画面の検査の書き方

mod の画面の検査を書くときの作法。`AGENTS.md` から移した（ADR-0078 決めたこと 16）。行は「決まり｜守らせるもの」の対で、`tests/agents-md.sh` が `AGENTS.md` と同じ形で見る。作法を足すときは、この表に行を足す。

| 決まり | 守らせるもの |
|---|---|
| mod の偽の API でフォーカスを移す検査は、refresh を呼ぶ前の窓（クリックが描き直しより先に届く）も別に検査する。refresh の後だけを見ると `this.where` が先に替わって隙間が隠れる。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` の `waitingPane` の偽の `exec` は、引数 `a[1]` で command を見分ける。書く口（`andon waiting answer`）の返事は `answer` の引数で渡すと、場合ごとに作り直せる。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` の偽の spawn で返らない promise を待つと、その場面は `check` の上限（`SCREEN_CHECK_LIMIT_MS`、既定 10 秒。最後に command が返ってからの待ち）で区切られ、「10 秒以内に終わらない」の FAIL になる。ほかの場面は走り続け、終了コードも 0 でなくなるので、FAIL の行と終了コードの両方を見る。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` で VM の中の配列を `assert.deepEqual` で比べると、中身が同じでも別の realm として落ちる。`fromMod` か JSON を通して比べる。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` で消した表示を見るときは、`byId` の 1 要素だけでなく、木全体の文字と色（`colors`・`border_color`）も見る。1 要素だけを見ると、子の要素や別の行に残った表示が素通りする。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| `tests/host/screen.mjs` の kanban-board の検査で表示を消したことを見るときは、id の要素（`byId`）だけでなく `textIn(draw())` で画面の全体の文を見る。id の無い要素に残った文は、id の要素だけを見ると素通りする。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| `tests/host/screen.mjs` で、返らない exec や見張り（`watchFolder`）を打つ mod を描かせる場面は、spawn した仕事を待つ `settle` を `Promise.race` で時間を区切って待つ。返らない promise を `Promise.all` などでそのまま待つと、その場面は `check` の上限（`SCREEN_CHECK_LIMIT_MS`、既定 10 秒）まで止まり、「10 秒以内に終わらない」の FAIL になる。描いた画面を見る前に落ちるので、見たい中身の誤りが分からない。手本は、`sweepCell` の `settle` と、kanban-board の見えない間の場面（見張りが次の変化まで返らない）の `settle` である。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` の `check` の上限は、場面の合計の時間でなく、最後に command（`spawnSync`）が返ってからの待ちを測る。場面の中の command は、`screen.mjs` の `spawnSync` で打つ（`node:child_process` を直に使うと、返っても待ちが測り直されず、負荷の下で落ちる）。返らないことがある command には `timeout` を付け、止まったかは、経った時間でなく時間切れで止めた印（`preview` が返す `stopped`）で見る。 | 一部だけ。`tests/host/screen.mjs` の「場面の上限」の場面。 |
