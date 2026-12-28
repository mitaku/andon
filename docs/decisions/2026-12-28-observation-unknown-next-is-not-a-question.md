# 記録か件数が足りずに「分からない」の観察は、担当もトリアージも問いの元を作らない

- 日付: 2026-12-28
- 出典: PR #1204 の残りの直し。[2026-12-27-observation-unknown-closes-without-asking.md](2026-12-27-observation-unknown-closes-without-asking.md) と [ADR-0011](../adr/0011-signals-and-value-loop.md) 決めたこと 13（言及）は変えない

観察の課題の担当は、記録か件数の不足で結果が「分からない」になったとき、閉じるか数え直すかを聞く行を報告の `## Next` にもオーナーに聞くことの節にも書かない。そう聞く `## Next` の行がすでにあれば、トリアージは問いにせず、`close`・`closing: done` にする。当たった・外れたの扱いは変えない。手順の正は `package/skills/worker/SKILL.md` の「観察の課題のとき」と `package/skills/triage/SKILL.md` の §3 である。

理由は、Chief of Staff が問いを置かないと決めたあとも、報告の行がトリアージの項目になって同じ問いが出る道が残っていたことである。

捨てた案は、Chief of Staff の手引きだけで止める今までの形である。
