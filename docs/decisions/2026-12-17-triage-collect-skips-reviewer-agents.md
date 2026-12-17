# andon triage collect は、レビュアーの子課題の報告の For AGENTS.md: の行を項目にしない

- 日付: 2026-12-17
- 出典: トリアージの直し。レビュアーの子課題の報告が、担当の報告の `For AGENTS.md:` の行を指摘の文に写し、トリアージがそれを `agents` の項目として拾った。[ADR-0071](../adr/0071-triage-skips-self-made-lines.md) 決めたこと 4（レビュアーの子課題の読めない報告を項目にしない）と同じ線。

`andon triage collect` は、レビュアーの子課題（id が周回の形 `<親>-r<n>` か、`profile` が `-review` で終わる課題。`andon waiting` と同じ見分け）の `report.md` の `For AGENTS.md:` を含む行を、どの節にあっても項目にしない。レビュアーは `findings.json` と報告を書き、作法を `AGENTS.md` に足す行き先は担当の工程（担当の報告の `For AGENTS.md:`）である。レビュアーの報告に出る `For AGENTS.md:` は、担当の報告や PR の文を写した語である。

ほかの除く行と同じく、行には印を付けるだけで、項目の `key` と `kind` は変えない。`andon triage apply` は、前に集めた `items.json` がこれらの行の `key` を持っていても断らない。担当の課題の報告の同じ行と、レビュアーの子課題の報告のほかの行（`## Next` など）は、今までどおり項目にする。レビュアーの子課題の `## Next` の行でも、`For AGENTS.md:` を含む行は項目にしない（種類を `agents` と決めてから印を付けるので、`next` にも回らない）。

捨てた案: レビュアーの子課題の報告の行を全部項目にしない。レビュアーの報告の `## Next` には、担当でなく Chief of Staff がする次の一手が書かれうる。
