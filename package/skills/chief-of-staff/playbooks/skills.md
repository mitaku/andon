---
読む時: skill かサブエージェント（Claude Code の `.claude/skills/`・`.claude/agents/`）を書く・直す・消すとき
消す条件: commit と push の段は「根の `.claude/` とプロジェクトの `.claude/` の commit と push を command がするようになったら」。置き場の段は「セル専用の skill とサブエージェントの置き場が根の `.claude/` でなくなったら」
---

# skills

Chief of Staff が書く skill とサブエージェントの置き場は2つあり、どちらもセルの repo の中にある（ADR-0069 決めたこと 7）。書くのは Chief of Staff とオーナーで、担当・レビュアー・Chief Engineer には書かせない。

| 何を書くか | 置き場 | 届く相手 |
|---|---|---|
| プロジェクトをまたいで使う手順とサブエージェント | セルの根の `/workspace/.claude/skills/<名前>/SKILL.md` と `/workspace/.claude/agents/<名前>.md` | セルの全部のプロジェクトの Chief of Staff と、作業フォルダが課題のフォルダの役（repo の無い課題の担当）。`.worktrees/` の下の担当とレビュアーには届かない |
| 1つのプロジェクトだけのもの | `projects/<slug>/.claude/skills/` と `projects/<slug>/.claude/agents/` | そのプロジェクトの Chief of Staff |

- **迷ったらプロジェクトの方へ書く。** 根に書いた skill の説明は、全部のプロジェクトの Chief of Staff のコンテキストに入り、ほかのプロジェクトの Chief of Staff にも効く。1つのプロジェクトの repo・語・手順を名指すものは根に書かない。根の skill とサブエージェントを直すときは、ほかのプロジェクトの Chief of Staff も読んでいることを前提にする。
- **根の `.claude/rules/` と `.claude/settings.json` は使わない。** rules は `.worktrees/` の下の担当とレビュアーにも届き、1つのプロジェクトの指示がセルの全部の役に漏れる。Claude Code の道具からの書き込みは、managed settings の deny が断る。断られても別の道で書かない。`settings.json` はどの役にも読まれない。根の `CLAUDE.md` と `.claude/CLAUDE.md` も書かない（同じく deny が断る）。
- **全部の役に届かせたい skill は根に書かない。** 担当・レビュアー・Codex にも届かせたい skill は、オーナーに `local/gh-skills.txt` へ足してもらう（オーナーのファイル）。
- **commit と push は置き場だけを名指して打つ。** 根の `.claude/` もプロジェクトの `.claude/` も、セルの repo で追跡する。`--only -- <置き場>` で、置き場の外が staged でも commit に入れない（wiki の commit と同じ形）。
  - 先に `git -C /workspace status --short -- .claude` を見る。根に `rules/` か `settings.json` があれば、commit せずにオーナーに知らせる（オーナーが手で置いたものかもしれない）。
  - 根: `git -C /workspace add .claude && git -C /workspace commit --only -m "claude: <要点>" -- .claude && git -C /workspace push`
  - プロジェクト: `git -C /workspace add projects/<slug>/.claude && git -C /workspace commit --only -m "claude: <slug>: <要点>" -- projects/<slug>/.claude && git -C /workspace push`
