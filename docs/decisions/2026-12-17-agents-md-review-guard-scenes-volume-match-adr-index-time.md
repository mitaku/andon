# AGENTS.md に、review への守りで直す検査の場面・volume の照合が落ちる形・adr-index.sh を裏で回すことを書く

- 日付: 2026-12-17
- 出典: `AGENTS.md` の「検査を回す」と「約束と文書」の表

`AGENTS.md` の「決まり｜守らせるもの」の表について、3 つを決める。

1. kanban の review への移り（`kanban review`・`kanban set status=review`）に守りを足したら、レビュアーの課題を返す検査の場面が、守りの求めるものを置いてから返すかを見て、同じ PR で直す。場面は `internal/issue/reviewloop_test.go` の `reviewBy` と `internal/issue/gateflow_test.go` の `review` の 2 つの helper と、`tests/andon-dispatcher.sh`・`tests/andon-gate.sh`・`tests/andon-issue.sh` である。レビュアーの課題を報告なしで review に入れない守りを足したとき、これらの場面が報告を置かずにレビュアーの課題を返していて、まとめて断られた。
2. `package/compose.yaml` の HOME の下の volume の行の「守らせるもの」に、`internal/boot/owners_test.go` の `TestHomeVolumesMatchCompose` が拾っても落ちる形を書く。読み出しの印（`:ro`）を付けた行と、置き場の末尾にスラッシュを付けた行は、拾ったうえで置き場を別の字として比べるので、正しく足しても落ちる。照合の正規表現は `volumes:` の下かを見ないので、外のリストの行も同じ形なら拾う。
3. `tests/adr-index.sh` は 1 本だけ回しても 2 分ほどかかるので、`tests/package.sh` と同じ手順で最初から裏で回す。前で打つと Claude Code の Bash の既定の時間切れ（2 分）で裏に回され、結果を読みに戻る手間が増えた。

捨てた案:

- 1 を `tests/README.md` の「検査の書き方」の表に書く。この決まりは検査の書き方でなく、kanban の CLI の守りを変える PR が同じ PR で直す所の一覧なので、`review-request` の守りの行と並べて `AGENTS.md` に置く。
- 2 で照合の正規表現を広げ、`:ro` と末尾のスラッシュを読み替える。今の compose にその形の行は無く、照合を変えるのはこの記録の範囲を超える。
