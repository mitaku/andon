# AGENTS.md に、review への守りで直す検査の場面・volume の照合が落ちる形・adr-index.sh を裏で回すことを書く

- 日付: 2026-12-17
- 出典: 報告の無いレビュアーの課題を review に入れない変更 https://github.com/mitaku/andon/pull/1057 で検査の場面がまとめて断られたこと、`internal/boot/owners_test.go` の `TestHomeVolumesMatchCompose` の照合、`tests/adr-index.sh` を前で打つと時間切れで裏に回されたこと

`AGENTS.md` の「決まり｜守らせるもの」の表について、3 つを決める。

1. kanban の review への移り（`kanban review`・`kanban set status=review`）に、レビュアーの課題に効く守りを足したら、レビュアーの課題を返す検査の場面が、守りの求めるものを置いてから返すかを見て、同じ PR で直す。場面は `internal/issue/reviewloop_test.go` の `reviewBy` と `internal/issue/gateflow_test.go` の `review` の 2 つの helper と、`tests/andon-dispatcher.sh`・`tests/andon-gate.sh`・`tests/andon-issue.sh` である。担当の課題にも効く守りなら、`kanban review` を打つほかの場面（`tests/andon-impact.sh` など）も探す。レビュアーの課題を報告なしで review に入れない守りを足したとき、これらの場面が報告を置かずにレビュアーの課題を返していて、まとめて断られた。
2. `package/compose.yaml` の HOME の下の volume の行の「守らせるもの」に、`internal/boot/owners_test.go` の `TestHomeVolumesMatchCompose` が拾っても落ちる形を書く。`:ro` などの印を付けた行と、置き場の末尾にスラッシュを付けた行は、拾ったうえで置き場を別の字として比べるので、正しく足しても落ちる。照合の正規表現は `volumes:` の下かを見ないので、外のリストの行も同じ形なら拾う。
3. `tests/adr-index.sh` を引数なしで回すと 1 本だけでも 2 分ほどかかるので、`tests/package.sh` と同じ手順で最初から裏で回す。前で打つと Claude Code の Bash の既定の時間切れ（2 分）で裏に回され、結果を読みに戻る手間が増えた。`--pending` と `--find` はすぐ返るので、前で打ってよい。

捨てた案:

- 1 を `tests/README.md` の「検査の書き方」の表に書く。この決まりは検査の書き方でなく、kanban の CLI の守りを変える PR が同じ PR で直す所の一覧なので、`review-request` の守りの行と並べて `AGENTS.md` に置く。
- 2 で照合の正規表現を広げ、`:ro` と末尾のスラッシュを読み替える。今の compose にその形の行は無く、照合を変えるのはこの記録の範囲を超える。
