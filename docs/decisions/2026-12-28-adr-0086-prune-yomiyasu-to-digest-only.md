# 推敲の skill を通す決まりを、ダイジェストだけに絞る

- 日付: 2026-12-28
- 出典: `docs/adr/0086-lighter-sdlc.md` 決めたこと 7（減らす回の 4 回目）。オーナーの答え 2026-12-28（推奨案の「ダイジェストだけに絞る」を選んだ）
- 覆す: [2026-11-11-adr-0013-yomiyasu-trial-in-one-cell.md](2026-11-11-adr-0013-yomiyasu-trial-in-one-cell.md) の、通す文を 3 種類とした所（一部）。[2026-11-20-adr-0038-statechart-in-chief-engineer-design.md](2026-11-20-adr-0038-statechart-in-chief-engineer-design.md) の、推敲の決まりを `writing.md` に置いて全部の役に配るとした所（一部）。[2026-12-09-adr-0078-worker-does-not-grow-verify-map.md](2026-12-09-adr-0078-worker-does-not-grow-verify-map.md) の、推敲を変えないとした所（一部）

`package/writing.md` の「推敲」の節（依頼書・wiki のページ・課題の報告・ダイジェストを、書いたあとに skill yomiyasu で推敲する）を消し、ダイジェストを書く担当の `package/skills/digest/SKILL.md` にだけ 1 行で書く。依頼書・wiki のページ・報告は、`package/writing.md` の書き方の決まりだけに従う。2026-11-30 からの 4 週で推敲を通したのは、repo で働く担当の課題が 573 件中 49 件（9%）、ダイジェストの課題が 18 件中 17 件だった。通さなかった報告が読みにくかったかは確かめていない。yomiyasu は今までどおり全部のセルに入れる（`package/gh-skills.txt`）。節の文の字面を見ていた `tests/package/22-pstack-yomiyasu.sh` の確かめも消し、ダイジェストの 1 行を固定する検査は足さない（ADR-0086 決めたこと 9）。戻す線は ADR-0086 決めたこと 7 のとおり。捨てた案: 決まりを全部消す（ダイジェストでは守られている）／4 種類のまま残す（守られない決まりが、毎回読む文に残る）。
