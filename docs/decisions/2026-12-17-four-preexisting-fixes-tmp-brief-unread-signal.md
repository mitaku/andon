# 約束の JSON の一時ファイル・読めないレビュアーの依頼書・読み切れないトークンの記録・done の課題の信号の links の扱いを決める

- 日付: 2026-12-17
- 出典: `internal/contract/schema.go` の `writeFile`、`internal/dispatcher/loop.go` の `Adopt`、`internal/measure/tokens.go` の `claudeUsage`、`internal/triage/signals.go` の `signalItems`、[contract.md](../contract.md) §15 の `andon triage collect` の行、[decisions/2026-11-12-measure-tokens.md](2026-11-12-measure-tokens.md)

前からあった 4 つの誤りを直すにあたり、次の 4 つを決める。

1. 約束の JSON を書く口（`contract.Write`・`contract.WriteState`）は、書く先のフォルダを1度だけ開いて持ち（`os.OpenRoot`）、そのフォルダに乱数の名前（`.tmp-<乱数>`）の一時ファイルを `O_EXCL` で作って書き、同じフォルダの中で書く先の名前に置き換える。一時の名前を `<path>.tmp` に決めて開くと、前もって置かれた symlink を辿って置き場の外を書き換えるか作った。フォルダをパスで引き直すと、作ってから置き換えるまでの間にフォルダを差し替えられる。書く先そのものが symlink のときは、置き換えで symlink の方を置き換え、指す先は書かない。書いたファイルの権限は、前と同じく 0644 から umask を引いたものにする（umask で絞ったプロセスの書いたファイルを、ほかの利用者が読めるようにしない）。
2. dispatcher がレビュアーを起動する前に、元の課題のレビュアーの子課題を引き継ぐか照らす段（`Adopt`）で、子課題の依頼書が読めず、引き継ぐ子課題もほかに無ければ、読めない子課題が同じ commit を見ているか決められないので、新しいレビュアーを起動せずに見送る。依頼書が無い（ファイルが無い）子課題は、`andon issue review-request` の守りと同じく、その commit を見ていないと読む（前の回の子課題の依頼書が消えただけで、ほかの commit のレビューが止まり続けないように）。見送りは起動しそこねた回（`Failed`）と同じ扱いで、次の見回りで読み直し、3 回続けば Chief of Staff へ `report` の通知を届ける。前は読めない依頼書を空と読み、新しいレビュアーを起動しに行ったので、同じ commit のレビュアーが二重に起動しえた。
3. `andon measure` のトークンの節は、Claude Code の記録に読み切れなかったファイルがある課題（`sessionlog` の `Unread`）の `usage` を `null`（未計測）にし、`unread: true` を足す。表は「読み切れない（未計測）」と出し、記録の無い課題の「記録なし」と分ける。読めた分だけの数を出すと、足りない数を数えたものと取り違える。[decisions/2026-11-12-measure-tokens.md](2026-11-12-measure-tokens.md) の「記録が無い課題は `usage: null`」に、読み切れなかった課題を足す。
4. `andon triage collect` の信号の項目は、done の課題の `links` を、信号を隠す根拠にしない。done の課題は前の出来事を片付けたもので、同じ `key` のまま `episodes` が増えた新しい出来事（同じ workflow がまた落ちた）を受けていない。done でない課題の `links` は今までどおり隠す。

捨てた案:

- 1 で、一時の名前を `<path>.tmp` のまま、開く前に `Lstat` で symlink を断る。`Lstat` から開くまでの間に symlink を置く順が残る。
- 2 で、読めない依頼書の子課題を飛ばして、引き継ぐ子課題が無ければ起動する。飛ばした子課題が同じ commit を見ていれば二重に起動する。
- 2 で、ファイルの無い依頼書も見送る。前の回の子課題の依頼書が消えると、その課題のレビューが以後ずっと起動しない。
- 3 で、`usage` を `null` にするだけで印を足さない。表と JSON の読み手が、読めなかった課題を記録の無い課題と取り違える。
- 4 で、done の課題の `links` が今の `episodes` の出来事を指すかを照らして隠す。課題の `links` には信号の `key` と `url` しか無く、どの出来事を受けたかは残っていない。
