# 積む起動の通しの検証の道は、dispatcher の切り替わりの時刻が無い回の gate の段を未確認と読む

- 日付: 2026-12-23
- 出典: `.claude/skills/verify-andon/scripts/journeys/stacked.sh`・`.claude/skills/verify-andon/features/stacked.md`、[2026-12-17-verify-cell-log-rows-and-ruleset-unread.md](2026-12-17-verify-cell-log-rows-and-ruleset-unread.md) の決めたこと 3

`.claude/skills/verify-andon/scripts/journeys/stacked.sh` は、検証する commit を当てた回の記録に `switched_at` が無ければ、dispatcher が書いた gate の記録と PR の印で決める段（`sk-behind`・`sk-restack`・`sk-handoff`）と、その後ろの `sk-github` を未確認にする。前のパッケージの dispatcher が書いた記録で ok も FAIL も出さないため。

`sk-launch` は今までどおり決める。見るのは Chief of Staff の端末が書いた kanban の行で、dispatcher の切り替わりに依らない。

捨てた案: 道の頭で `.claude/skills/verify-andon/scripts/cell.sh` の `need_switched` を打つ。道がそこで終わり、dispatcher に依らない `sk-launch` の FAIL まで出なくなる。
