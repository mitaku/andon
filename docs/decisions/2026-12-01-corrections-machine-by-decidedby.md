# オーナーの手直しの記録は、command が閉じた答えを印 `decidedBy: machine` で見分ける

- 日付: 2026-12-01
- 出典: [ADR-0049](../adr/0049-owner-touches-by-kind.md) の「やらないこと」（command の閉じた答えを見分ける方法を替えるのは別の約束）

dispatcher がオーナーの手直しの記録（`corrections.json`。[contract.md](../contract.md) §14）を書くとき、command が閉じた答えかどうかは、問いの印 `decidedBy` を先に見て決める。印が `machine` の答えは、gate の問いでもほかの問いでも拾わない。印が `owner`・`chief-of-staff` の答えは、文が command の答えの形に一致しても拾う。印が無いか 3 つの値のどれでもない答え（印を書く前の答えと、旗を知らない古い kanban が書いた答え）だけを、今までどおり答えの文の全体の一致で見分ける。手直しの記録の形と `schema/corrections.schema.json` は変えない。
