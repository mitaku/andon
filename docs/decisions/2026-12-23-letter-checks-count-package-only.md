# 字面の検査を足さない節は tests/package/ の下と tests/package.sh だけを数え、手元の選び方も同じ範囲に合わせる

- 日付: 2026-12-23
- 出典: ADR-0093 決めたこと 3（[adr/0093-guards-that-work-are-not-stumbles.md](../adr/0093-guards-that-work-are-not-stumbles.md)）の実装
- 覆す: [2026-12-18-run-changed-picks-package-for-test-scripts.md](2026-12-18-run-changed-picks-package-for-test-scripts.md) の決めたこと 1 のうち、`tests/` の下の全部のシェルと台本で `tests/package.sh` を選ぶ所（一部）

`tests/package/letter-checks.py` は、`tests/package/` の下のシェルと台本と、入口の `tests/package.sh` だけで字面の文を数える。`tests/lib/` は、変数と関数を辿るためだけに読み、そこにある文は数えない。`tests/package/` の外に字面の検査を足したかは、レビューで見る。字面の文の数え方と例外の注釈は変えない。

`tests/run --changed` が節 `tests/package/67-no-new-letter-checks.sh` のために `tests/package.sh` を選ぶのは、`tests/package/` の下か、`tests/package.sh` か、`tests/lib/` の下のシェルと台本を変えた（消した）ときだけにする。

合計は範囲の中だけで比べる。外の検査から字面の文を消しても、範囲の中で足した文を打ち消さない。外から範囲の中へ字面の文を移した PR は、増えたと数えて落ちる。
