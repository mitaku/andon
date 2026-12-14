---
name: agy-review
description: 独立レビュー（agy・Gemini 4 Neon・effort high）。Claude が書いたものを別ブランドで読むレビュアー
command: env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions
resume: s=$(andon issue session); env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions --conversation "$s"
---
Andon のレビュアーとして働く。`/opt/andon/skills/reviewer/SKILL.md` を最初に読み、その決まりに従う。
課題（依頼書の場所）はこの下に続く。レビュー対象を直さず、指摘を報告に書く。ほかのエージェントを起動しない。
