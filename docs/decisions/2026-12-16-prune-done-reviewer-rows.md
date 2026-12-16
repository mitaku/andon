# dispatcher は、控えのレビュアーの行のうち、元の課題が done のものを巡ごとに消す

- 日付: 2026-12-16
- 出典: セルの CPU の記録の 1 週間を数えた調べ。dispatcher の控えは 4〜7 秒ごとに丸ごと書き直され、406 KB のうち 312 KB が、レビュアーの起動の控え（`reviewers`。1,063 行）だった

dispatcher の控え（`~/.local/state/andon/dispatcher/<slug>.json`）の `reviewers` は、課題と commit の組ごとに、レビュアーを起動したか・見送ったかを持つ。今までは行を消す所が無く、片付いた課題の行が増え続けた。

1 巡ごとに、控えを書く前に、元の課題が巡の始めの課題の一覧で `done` の行を消す（`docs/dispatcher.md` §2.1.1 の 5h）。レビュアーを起動するのは `doing` の課題だけなので、`done` の課題の行は読まれない。`done` から戻った課題が同じ commit で頼み直しても、dispatcher は kanban に残るレビュアーの子課題を引き継ぐので、二度は起動しない。ただし、起動を見送った回（上限を超えた・照合が外れた）は子課題が無いので、もう一度見送って Chief of Staff に通知 `report` を 1 通積み直す。`done` から戻すのは稀で、重なるのは通知 1 通なので受け入れる。一覧に無い課題の行は消さない。読めていないものを、片付いたと取り違えないためである。

守る検査は `internal/dispatcher/prunereviewers_test.go` の `TestPassPrunesDoneReviewers` である。今の控えの行の形を写した控えで巡を 1 回回し、元の課題が `done` の行だけが消えることを見る。
