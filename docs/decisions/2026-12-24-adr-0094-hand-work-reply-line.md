# ADR-0094 の改め: 手作業を見せる返事も、10 行の線に揃える

- 日付: 2026-12-24
- 出典: ADR-0094（[adr/0094-tray-pages-and-digests-only.md](../adr/0094-tray-pages-and-digests-only.md)）決めたこと 7 の細部。実装の PR #1183 のあとに残った食い違い
- 覆す: [2026-12-23-adr-0094-tray-pages-and-digests-only.md](2026-12-23-adr-0094-tray-pages-and-digests-only.md) のうち、`package/skills/ask-one-by-one/SKILL.md` を変えないとした所（一部）

`package/skills/ask-one-by-one/SKILL.md` の「手作業を見せるとき」の、返事を 1 枚にして出す線を、3 行から、空行を除いて 10 行にする。ダイアログに添える物の 3 行の線は変えない。

理由: ADR-0094 決めたこと 7 が `ask-one-by-one` を変えないとした理由は、Chief Engineer のダイアログである。手作業を見せる行は Chief of Staff の返事の線で、10 行にした書き方の決まりと食い違っていた。
