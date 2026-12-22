# トリアージで 2 回続けて keep になった項目を、報告の Next の先頭に出す

- 日付: 2026-11-30
- 出典: オーナーの言葉（2026-11-30）「足して良い」。問いは「トリアージで 2 回続けて keep になった Chief of Staff の手作業を、Next で目立たせる決まりを skill に足すか」で、推奨案は「足す。2 回続けて keep の項目は報告の Next の先頭に出す」だった
- 覆された: [2026-12-22-triage-repeated-hand-work-stops-apply.md](2026-12-22-triage-repeated-hand-work-stops-apply.md)（一部。「変えないもの」のうち `decisions.json` と `apply` の形）

- `andon triage collect` の項目に `kept` を足す。前の記録がその `key` を `keep` にした回の数で、0 なら欄が無い。仕分けた `key` は二度と出ないので、`kept` のある項目は前の回も `keep` だった。
- トリアージの担当は、今回も `keep` にした項目を、報告の `## Next` の先頭に「2 回続けて keep（今回で N 回目）」の行で1件1行に並べる。Chief of Staff が手を動かせば済むものを先に、オーナーの答えやほかの課題を待つものを後にする。
- 理由: Chief of Staff の手作業（wiki への ingest・セルの設定の 1 行の直しなど）は済むまで `keep` で戻り、報告の中でほかの項目に埋もれて何度も戻っていた。
- 次の回のトリアージは、前の回の「2 回続けて keep」の行を `close`（`done`）にする。元の項目は自分の `key` でまた出るので、行を仕分け直す要は無い。
- 変えないもの: `keep` の判定（判定表）、`keep` の項目を 20 時間伏せること、`decisions.json` と `apply` の形、key の作り方。

## 追記（2026-12-14）

- 次の回で前の回の「2 回続けて keep」の行を閉じる段は要らなくなった。[ADR-0071](../adr/0071-triage-skips-self-made-lines.md) 決めたこと 2 で、トリアージの課題の報告の `## Next` の行は次の回の `next` の項目にならず、その行を仕分ける場が無いためである。skill `triage` の §3 から、その行を仕分ける箇条を外した。
- 報告の `## Next` の先頭に「2 回続けて keep」の行を出す決まりは残す。Chief of Staff が報告を受けたターンに読み、元の項目は自分の `key` で次の回にまた出る。
