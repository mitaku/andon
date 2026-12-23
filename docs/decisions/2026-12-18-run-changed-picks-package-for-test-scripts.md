# tests/ の下のシェルと台本を変えた PR で、tests/run --changed が tests/package.sh を選ぶ

- 日付: 2026-12-18
- 出典: [2026-12-17-no-new-letter-checks-guard.md](2026-12-17-no-new-letter-checks-guard.md) の `tests/package/67-no-new-letter-checks.sh` が、`tests/` の下の `*.sh` と台本を全部読む。`tests/package/` 以外の検査のファイルだけを変えた PR で手元の選びが `tests/package.sh` を選ばず、CI の全部の回だけで落ちていた（https://github.com/mitaku/andon/pull/1135 ）

決めたこと:

1. `tests/lib/scope.sh` は、`tests/` の下の `*.sh` と台本（`.py`・`.js`・`.mjs`・`.cjs`・`.ts`）を変えた（消した）PR で `tests/package.sh` を選ぶ。節 67 が読む範囲と同じにする。消した検査も字面の文の数が変わるので選ぶ。
2. `tests/README.md` など Markdown と、拡張子の無い `tests/adr-new` は節 67 が読まないので選ばない。`tests/ci.sh` が、選ぶパスと選ばないパスの両方を見る。
3. `--isolation` には足さない。`tests/package.sh` が実セルを読み書きする道を変える PR でないので、番兵で回し直す理由が無い。

捨てた案:

- 選ばない（節 67 は CI で落ちるので手元では見ない）。手元の `--changed` を通った PR が CI の全部の回で落ち、決まりに反する検査の追加が手元で見えない。
- `tests/package/` と `tests/lib/andon.sh` のほかの `tests/` を読む節が無いと見て選ばない。この見立ては節 67 を読み落としていた。

- 覆された: [2026-12-23-letter-checks-count-package-only.md](2026-12-23-letter-checks-count-package-only.md)（一部。決めたこと 1 の、tests の下の全部のシェルと台本で選ぶ所。節 67 が読む範囲だけで選ぶ）
