# 検証の道は kanban の履歴を 1 行ずつ読み、dispatcher の切り替わりの時刻が無い回と読めない ruleset と読めない結果の記録の時刻を未確認と読む

- 日付: 2026-12-17
- 出典: 検証の地図の直しの課題の報告に残った次の一手 6 件。`.claude/skills/verify-andon/scripts/cell.sh`・`.claude/skills/verify-andon/scripts/breakdown.sh`・`.claude/skills/verify-andon/features/gate.md`・`.claude/skills/verify-andon/features/boot.md`、[2026-12-17-verify-cell-unreadable-and-unswitched-unconfirmed.md](2026-12-17-verify-cell-unreadable-and-unswitched-unconfirmed.md)、[2026-12-17-verify-map-premise-by-commit-and-resume-tab.md](2026-12-17-verify-map-premise-by-commit-and-resume-tab.md) の決めたこと 3

決めたこと:

1. 道の `step` の出力（`step.out`）から JSON を jq で読む所は、全部の道で `.claude/skills/verify-andon/scripts/common.sh` の `step_json` を通す（measure・waiting・triage・hooks の道も切り出してから読む）。`step.out` を課題の置き場の `items.json` に写す所も、切り出した文書を写す。
2. セルの本物の記録を読む道は、kanban の履歴（`log.jsonl`）を時刻で絞らずに読むときも、`.claude/skills/verify-andon/scripts/cell.sh` の `cell_rows` で 1 行ずつ読む。`row` は読めた行だけを 1 から数える（kanban の `Log` と同じ数え方）。読めない行は `since` と同じに控え、そのあとの ok を note に替え、道を未確認で終える。`jq -n '[inputs]'`・`jq -s` で丸ごと読むと、壊れた行 1 行でその kanban の記録がまるごと空になるため。
3. dispatcher が書いた記録を `dsince` で読む道（gate・dispatcher-news）は、検証する commit を当てた回の記録に `switched_at` が無ければ、dispatcher の記録を読まずに未確認で終える（`cell.sh` の `need_switched`。それまでに FAIL があれば 1）。前のパッケージが書いた記録で ok も FAIL も出さないため。
4. ot-breakdown は、結果の記録の `at` を、秒までの UTC の Z の形で、date で読み直して同じ字に戻るとき（`cell.sh` の `zreal`。otel.sh から移した）だけ、間の端と字の順で比べる。形だけ合う時刻や英字の値は、間の外と読む。
5. 地図の ruleset を読む台本は、gate（`internal/gate/ruleset.go` の `ReadReserve`・`ParseRules`）と同じに、規則を `per_page=100` で 1 ページ読み、読めない（権限・404・5xx・JSON の配列でない・規則の形が違う・100 件以上）ときは「未確認（理由）」を出して終了コード 3 で終わる。`tests/verify-andon.sh` の 8 が、台本を地図から切り出して偽の gh で打つ。
6. Windows の App で端末を WSL で動かし、WSL の interop が PATH の警告（`UtilTranslatePathList`）を出す環境で、Files パネルのリンクを開いたときに誤りの文が出ないかは、オーナーが見る手作業の手順にする。手順の正は `.claude/skills/verify-andon/features/boot.md` の `bt-files-plus` の段。警告が出ない環境と interop が動かない環境は未確認と読む。

捨てた案:

- `dsince` の中で `switched_at` の無い回を読めない記録として控える。dispatcher の記録で FAIL を出したときは道が 1 で終わり、前のパッケージの記録で FAIL を出すことを防げない。
- ruleset の台本を今のまま残し、gate と同じに読むかを見る検査も置かない。100 件以上の規則と読めない応答を「働かない」と読み、gate が働く repo と読んだ記録を壊れと書きうる。
