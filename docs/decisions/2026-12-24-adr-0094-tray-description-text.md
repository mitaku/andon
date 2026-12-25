# ADR-0094 の改め: schema と tray の説明の文から、担当の報告を送る前提を消す

- 日付: 2026-12-24
- 出典: ADR-0094（[adr/0094-tray-pages-and-digests-only.md](../adr/0094-tray-pages-and-digests-only.md)）決めたこと 2。実装の PR #1183 のあとに残った古い説明
- 覆す: [2026-12-23-adr-0094-tray-pages-and-digests-only.md](2026-12-23-adr-0094-tray-pages-and-digests-only.md) の ADR のうち、`schema/` も tray の側も変えないとした所（一部）

`schema/project.schema.json` の `tray` の説明の読み手の並びから `andon issue report` を外し、`tray/README.md` の冒頭の並びから担当の報告を外す。

理由: どちらも説明の文だけで、約束の形とコードと画面は変えない。残すと、今の動きと違うことを読み手に伝える。
