# 検証の地図の `wl-next-tidy` は、`report.json` の無いトリアージの担当を `report.md` の `## Next` だけで判定する

- 日付: 2026-12-31
- 出典: 週 1 回の点検の申告。[ADR-0071](../adr/0071-triage-skips-self-made-lines.md) 決めたこと 14（言及）と [ADR-0080](../adr/0080-verify-keeps-weekly-check-only.md) 決めたこと 4・6（言及）は変えない

`.claude/skills/verify-andon/features/worker-launch.md` の「報告の Next を読む」は、トリアージの担当に `report.json` が無ければ、`report.md` の `## Next` だけで判定する。`andon issue report` で返す担当の `report.json` が無いか読めないときは、今までどおり未確認にする。

理由は、トリアージの担当が skill triage のとおり `kanban report` で報告を返し、`report.json` を持たないことである。両方を読む形では、対象にトリアージの担当がいると、この細かい機能が必ず未確認になった。

捨てた案は、トリアージの返し方を `andon issue report` に変える形と、トリアージの担当を対象から外す形である。前者は手順の食い違いのためにトリアージの約束を変えることになる。後者は、トリアージの担当が片付けの行を書いた壊れを見落とす。
