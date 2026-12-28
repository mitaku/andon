# ADR-0078: 製品の PR は検証の地図に道を足さず、当てたあとの検証の担当が足す形に戻す。担当 1 本を軽くし、決まりが積もらない歯止めを置く

- 日付: 2026-12-09
- 出典: ADR-0078（[adr/0078-worker-does-not-grow-verify-map.md](../adr/0078-worker-does-not-grow-verify-map.md)。Chief Engineer のテーマ。元は ADR-0075 決めたこと 5 の 5 と、オーナーの 2026-12-09 の入口と出口の答え）。ADR-0072（[adr/0072-rebuttal-doubts-not-filtered-by-severity.md](../adr/0072-rebuttal-doubts-not-filtered-by-severity.md)）決めたこと 4 の 1 か所を覆す
- 覆す: [2026-11-26-rebuttal-verify-path-doubt-kept.md](2026-11-26-rebuttal-verify-path-doubt-kept.md)（反論役の検証の道の疑いを捨てず、当たれば同じ PR で地図に足す決まりの全部）。ADR-0072 決めたこと 4 のうち、2026-11-26 の決定がそのまま全部の疑いに当たると書く所。[2026-11-22-worker-pre-review-rebuttal.md](2026-11-22-worker-pre-review-rebuttal.md) は変えない。
- 覆された: [2026-12-15-adr-0084-read-every-time-size-as-metric.md](2026-12-15-adr-0084-read-every-time-size-as-metric.md)（一部。決めたこと 15 の、3 つの文に字数の上限の検査を置き、上限を上げる変更はオーナーが見ること）
- 覆された: [2026-12-18-adr-0088-less-self-work.md](2026-12-18-adr-0088-less-self-work.md)（一部。反論の段を変えないこと）
- 覆された: [2026-12-28-adr-0086-prune-yomiyasu-to-digest-only.md](2026-12-28-adr-0086-prune-yomiyasu-to-digest-only.md)（一部。推敲を変えないとした所）

検証の地図に道を足すのは、当てたあとの検証の担当で、製品の PR ではない。2026-11-20 の決定（ADR-0035 決めたこと 5）に戻す。製品の PR に残すのは、機械が確かめる 2 つである。足したファイルを地図の見るファイルに載せることと、変えた見るファイルごとに、既にある細かい機能を commit の本文で名指すか、道が無いことを `Verify-gap:` の行で書くことである。製品の変更で既にある道の場面が落ちたら、製品の PR が落ちた所だけを合わせ直す。

worker skill の検証の道の 2 つの箇条と、報告の `検証の道:` の行と、レビュー依頼がその行を求める守りと、依頼書と手引きと `AGENTS.md` の、地図に足させる文を外す。`REVIEW.md` の項目 10 は、差分が道を足すか変えたときだけ見る項目にする。照らす条件の表を求めるのは、新しく足す細かい機能だけにする。

当てたあとの検証の課題は、Chief of Staff の手でなく、kanban のルーチンが切る。検証の担当は、見た範囲の commit から `Verify-gap:` の行を引き、利用者から見た機能の粒度で道を足す。直してよい範囲に `tests/verify-andon.sh` を入れる。

手元の `tests/run --changed` は、地図の側を変えていない回では、地図の形だけを回す。場面を PR の中で回すのは CI である。

決まりが積もらない歯止めを 3 つ置く。振り返りは、担当の工程に決まりを足す直しを出す前に、前の決定の捨てた案を照らし、覆す形ならオーナーへの問いにする。振り返りは毎回、担当 1 本の重さの数をプロファイルごとに読み、伸びていたら削るか弱める直しを出す。worker skill と `AGENTS.md` と `REVIEW.md` に字数の上限の検査を置き、上限を上げる変更はオーナーが見る。

`AGENTS.md` の表から、特定の種類のファイルを書くときだけ効く作法を、場面ごとの文書へ移す。レビュアーのプロファイルは、worker skill の全文を読まず、レビュアー用の skill だけを読む。反論の段と、報告の決まった欄と、推敲と、2 回目のレビューの effort は変えない。
