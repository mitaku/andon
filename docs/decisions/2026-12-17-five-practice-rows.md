# 検査の守りの書き方・自己確認のヘルパー・kanban の YAML の読み方・決定の記録のパス・道の出力の読み方の作法を、表に 1 行ずつ足す

- 日付: 2026-12-17
- 出典: 作業の振り返りで拾った学び 5 件。`AGENTS.md`・`tests/README.md` の「検査の書き方」・`.claude/skills/verify-andon/SKILL.md` の 6 の表

これまでの作業で同じ回り道が起きた作法を、既にある「決まり｜守らせるもの」の表に 1 件 1 行で足す。どれも守る検査は無く、守らせるものは「無し」と書く。

決めたこと:

1. `tests/README.md` の「検査の書き方」の表: 道を呼んだあとの検査の守りを、awk で関数の中身をたどって字面で読む形に書かない。道を呼ぶ所で呼んだことを控え、実行の中でその控えを見る形にする。
2. `tests/README.md` の「検査の書き方」の表: `tests/package/` の自己確認のヘルパーは、中身を見る前に引数の数と渡されたファイルの有無を確かめる。手本は `tests/package/36-worker-start-text.sh` の `m`。
3. `AGENTS.md` の表: kanban の YAML を kanban の CLI を通さずに直に読む読み手を足すときは、`internal/ledger/yamlcap.go` の `ledger.DecodeYAML`（`yaml.Node` で読むなら `ledger.CheckYAML`）で読み、kanban の CLI と同じ上限を掛ける。
4. `AGENTS.md` の表: `docs/decisions/` の決定の記録は 1 件ずつ単独で読まれるので、記録の中のパスは repo の根からのパスで書く。
5. `.claude/skills/verify-andon/SKILL.md` の 6 の表: 道の `step`（`.claude/skills/verify-andon/scripts/common.sh`）は標準エラーを `step.out` に混ぜるので、警告を標準エラーに出す command の JSON を jq で読むときは、JSON の部分だけを切り出してから読む。

捨てた案:

- 決まりごとに検査を足す。どれも書き方の作法で、守っているかを機械で見分ける形が無い。
