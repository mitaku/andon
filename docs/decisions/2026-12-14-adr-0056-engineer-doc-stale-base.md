# ADR-0056 決めたこと 19: Chief Engineer の文書の PR も、分かれ目より後に既定ブランチで検査の置き場が変わったら赤にする

- 日付: 2026-12-14
- 出典: ADR-0056（[adr/0056-gate-required-before-merge.md](../adr/0056-gate-required-before-merge.md)）決めたこと 19。決めたこと 6 に足す改め
- 覆された: [2026-12-16-adr-0086-lighter-sdlc.md](2026-12-16-adr-0086-lighter-sdlc.md)

Chief Engineer の文書の PR の印（`andon/gate`）は、`review` に入ったときの緑のまま、既定ブランチが動いても書き直さなかった。dispatcher は、印を揃える読みのたびに、実装の PR の gate が「base が古い」で差し戻すのと同じ読みで文書の PR の古い base を見て、PR の分かれ目より後に既定ブランチで検査の置き場が変わっていれば、差し戻しと同じ文の赤を書く。rebase して head が動けば、新しい head に緑を書く。base の最新を求める ruleset が働く repo では見ない。比べが読めなければ印を変えない。

理由は、実装の PR の扱いと揃えるためである。文書の PR が 2 日前の緑のままマージされ、その間に既定ブランチへ入った索引の検査で main が赤くなったことがある。
