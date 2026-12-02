---
読む時: skill かサブエージェント（Claude Code の `.claude/skills/`・`.claude/agents/`）を書く・直す・消すとき
消す条件: commit と push の段は「根の `.claude/` とプロジェクトの `.claude/` の commit と push を command がするようになったら」。置き場の段は「セル専用の skill とサブエージェントの置き場が根の `.claude/` でなくなったら」
---

# skills

Chief of Staff が書く skill とサブエージェントの置き場は2つあり、どちらもセルの repo の中にある（ADR-0069 決めたこと 7）。書くのは Chief of Staff とオーナーで、担当・レビュアー・Chief Engineer には書かせない。

| 何を書くか | 置き場 | 届く相手 |
|---|---|---|
| プロジェクトをまたいで使う手順とサブエージェント | セルの repo の根の `.claude/skills/<名前>/SKILL.md` と `.claude/agents/<名前>.md` | セルの全部のプロジェクトの Chief of Staff と、作業フォルダが課題のフォルダの役（repo の無い課題の担当）。`.worktrees/` の下の担当とレビュアーには届かない |
| 1つのプロジェクトだけのもの | `projects/<slug>/.claude/skills/` と `projects/<slug>/.claude/agents/` | そのプロジェクトの Chief of Staff |

- **迷ったらプロジェクトの方へ書く。** 根に書いた skill の説明は、全部のプロジェクトの Chief of Staff のコンテキストに入り、ほかのプロジェクトの Chief of Staff にも効く。1つのプロジェクトの repo・語・手順を名指すものは根に書かない。根の skill とサブエージェントを直すときは、ほかのプロジェクトの Chief of Staff も読んでいることを前提にする。
- **根の `.claude/rules/` と `.claude/settings.json` は使わない。** rules は `.worktrees/` の下の担当とレビュアーにも届き、1つのプロジェクトの指示がセルの全部の役に漏れる。Claude Code の道具からの書き込みは、managed settings の deny が断る。断られても別の道で書かない。`settings.json` はどの役にも読まれない。根の `CLAUDE.md` と `.claude/CLAUDE.md` も書かない（同じく deny が断る）。
- **全部の役に届かせたい skill は根に書かない。** 担当・レビュアー・Codex にも届かせたい skill は、オーナーに `local/gh-skills.txt` へ足してもらう（オーナーのファイル）。
- **commit と push は skills と agents だけを名指して打つ。** 根の `.claude/` もプロジェクトの `.claude/` も、セルの repo で追跡する。commit してよいのは `skills/` と `agents/` だけで、`.claude/` を丸ごと名指さない（`settings.local.json`・`CLAUDE.md`・`rules/` を巻き込む）。`--only -- <置き場>` で、置き場の外が staged でも commit に入れない（wiki の commit と同じ形）。
  - 先に `git -C /workspace status --short --untracked-files=all -- .claude projects/<slug>/.claude` を見る（`--untracked-files=all` が無いと、初めての `.claude/` は1行に畳まれて中が見えない）。`skills/` と `agents/` の外のファイルは commit に入れない。根の `rules/` か `settings.json` があれば、オーナーに知らせる（オーナーが手で置いたものかもしれない）。
  - 根: `git -C /workspace add -- .claude/skills .claude/agents && git -C /workspace commit --only -m "claude: <要点>" -- .claude/skills .claude/agents && git -C /workspace push`
  - プロジェクト: `git -C /workspace add -- projects/<slug>/.claude/skills projects/<slug>/.claude/agents && git -C /workspace commit --only -m "claude: <slug>: <要点>" -- projects/<slug>/.claude/skills projects/<slug>/.claude/agents && git -C /workspace push`
  - 名指すのは在る置き場だけ。`agents/` が無ければ `skills/` だけを名指す（無い置き場を名指すと git が pathspec の誤りで断る）。
