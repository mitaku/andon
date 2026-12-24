# ADR-0055 の改め: ADR の番号の取り方を、Chief Engineer の skill にも書く

- 日付: 2026-12-24
- 出典: ADR-0055（[adr/0055-adr-prs-without-conflicts.md](../adr/0055-adr-prs-without-conflicts.md)）決めたこと 9。2026-12-23 の PR #1176 と PR #1177 の ADR が、どちらも 0092 を取り、片方を 0093 に付け直した
- 覆す: [2026-11-22-adr-0055-adr-prs-without-conflicts.md](2026-11-22-adr-0055-adr-prs-without-conflicts.md) の ADR のうち、Chief Engineer の skill は変えないとした所（一部）

`package/skills/chief-engineer/SKILL.md` の「文書を確定する前に」の段に、ADR の番号は main のほかに、動いている Chief Engineer の課題の branch と worktree の `docs/adr/` も見て取る、と足す。repo に番号を取る command があれば、それで取る。`docs/design.md` §1.8 にも同じことを足す。

理由: skill の段は main を取り直すことだけを書いていて、まだ main に入っていない ADR の番号を見落とし、番号が重なった。
