# 直した指摘を当て直して変種も見る決まりと、変種の行の断りを消す

- 日付: 2026-12-24
- 出典: `docs/adr/0086-lighter-sdlc.md` 決めたこと 7（減らす回の 3 回目）
- 覆す: [2026-12-06-rebuttal-seventh-viewpoint-check-then-use.md](2026-12-06-rebuttal-seventh-viewpoint-check-then-use.md) の、レビュアーが返した同じ種類の指摘も当て直しで同じ形に直すとした所（一部）。[2026-12-18-rebuttal-steps-in-own-file.md](2026-12-18-rebuttal-steps-in-own-file.md) の、反論の段を通す場合を 2 つとした所（一部）

`package/skills/worker/SKILL.md` §4 の、レビューの指摘を直したあとに当て直しと変種の記録を求める決まりと、`andon issue review-request` が報告の `変種:` の行と記録を求める断り（`internal/issue/issue.go`）を消す。残すのは、レビュアーが書いた起きる条件の入力が今の HEAD で前と同じ結果にならないことを、頼み直す前に確かめる 1 文である。1 回目に重い指摘（critical か major）が返ったあと、2 回目にも重い指摘が返った割合は、決まりの前が 161 本中 13 本（8.1%）、行だけを求めた 2026-12-02 からが 79 本中 7 本（8.9%）、記録も求めた 2026-12-12 からが 61 本中 5 本（8.2%）で、下がっていない。数えたのは、1 回目と 2 回目の `findings.json` が両方読め、課題の前からあったと申告した指摘を除いて、1 回目に重い指摘があった課題である（ADR-0086 の数とは数え方が違うので、次に比べるときはこの数え方を使う）。セッションの記録に残る断り 12 回は、行の書き忘れか記録の不足だった。反論の段（1 回目を頼む前）の中の変種の箇条は残す。`docs/adr/0088-less-self-work.md` 決めたこと 6 の、`package/skills/worker/rebuttal.md` を読む 2 つ目の場合は無くなり、500 行に届かない変更では、確かめてから使う間の差し替えの直し方を担当が読まない。この指摘が続けて返れば戻す線で見る。消した決まりは https://github.com/mitaku/andon/pull/749 と https://github.com/mitaku/andon/pull/762 と https://github.com/mitaku/andon/pull/994 が入れた。戻す線は ADR-0086 決めたこと 7 のとおりで、比べる元は上の割合（8% ほど）である。捨てた案: 文だけを消して断りを残す（担当が、手順の書かれていない行を求められて止まる）／1 文も残さない（直ったことを確かめずに頼み直す）。
