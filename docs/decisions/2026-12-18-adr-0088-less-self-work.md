# ADR-0088: レビューの前の反論の段を大きい変更だけにし、毎回読む説明を減らす

- 日付: 2026-12-18
- 出典: ADR-0088（[adr/0088-less-self-work.md](../adr/0088-less-self-work.md)。Chief Engineer のテーマ。オーナーの 2026-12-17 の入口の答えと、2026-12-18 の出口の答え）
- 覆す: [2026-11-22-worker-pre-review-rebuttal.md](2026-11-22-worker-pre-review-rebuttal.md) のうち、レビューを受ける課題の全部で反論の段を通すこと（一部）。[2026-12-07-adr-0072-rebuttal-doubts-not-filtered-by-severity.md](2026-12-07-adr-0072-rebuttal-doubts-not-filtered-by-severity.md) のうち、反論の段の文を字面の検査で守ることと、レビューの頼みの照合を変えないこと（一部）。[2026-12-09-adr-0078-worker-does-not-grow-verify-map.md](2026-12-09-adr-0078-worker-does-not-grow-verify-map.md) のうち、反論の段を変えないこと（一部）。[2026-12-11-adr-0080-verify-keeps-weekly-check-only.md](2026-12-11-adr-0080-verify-keeps-weekly-check-only.md) のうち、手作業の手順の疑いの箇条を変えないこと（一部）

担当が 1 回目のレビューの前に自分の差分を壊させる反論の段は、変更が 500 行以上のときだけ通す。行数は手元の差分を gate と同じ数え方で数え、数えられなければ段を求める。線に届かない変更では、3 つの観点と、足した検査の素通りを、担当が自分で当てる。段の手順は、要るときだけ読む別のファイルに移す。手作業の手順の疑いの箇条と、段の文を丸ごと固定する検査は消す。

`AGENTS.md` の「守らせるもの」の列には、検査・command・hook・設定の名前と、短い理由だけを書く。検査が何を見て何を見ないかの説明は書かない。

減らす回は、消してよい文の 4 つの分け方で対象を選び、担当のモデルが替わっていたら skill と `AGENTS.md` を見直す。

独立レビュー・必須の検査・gate・オーナーがマージする線は変えない。
