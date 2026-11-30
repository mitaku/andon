# 見込み「大」の目安を 120 分から 90 分に下げる

- 日付: 2026-11-30
- 出典: オーナーが 2026-11-30 に、今までの実働の記録で数え直して大の目安を下げると決めた。[ADR-0014](../adr/0014-issue-estimate.md) 決めたこと 12
- 覆す: [2026-11-10-adr-0014-issue-estimate.md](2026-11-10-adr-0014-issue-estimate.md)・[2026-11-11-estimate-worked-in-ledger.md](2026-11-11-estimate-worked-in-ledger.md)・[2026-11-13-estimate-sign.md](2026-11-13-estimate-sign.md) の大の分（120 分）だけ

予約キー `estimate` の段→分の大（`large`）を 120 分から 90 分にする（`internal/ledger` の `EstimateMinutes`）。小 30 分・中 60 分、通知の倍率（1・2・4 倍）、実働の数え方は変えない。dispatcher の `estimate` の通知の段と詰まりの兆し `no-commit`、`andon metrics show` の見込みの分は、同じ表を読むので大の課題では 90 分から数える。数えた値と決め方は ADR-0014 決めたこと 12 が正。
