# トリアージの依頼書に載せる「確かめられなかった」の理由に、セルの絶対パスを書かない

- 日付: 2026-12-22
- 出典: [contract.md](../contract.md) §15 の `andon triage apply`、`internal/triage/brieffacts.go` の `hidePaths`、PR #1157

`andon triage apply` が足す依頼書と `--dry-run` の `brief_facts` に載せる「確かめられなかった」の理由は、clone の置き場を「<repo> の clone」、ほかの絶対パス（kanban の報告・memory など）を「<パス>」と書く。`andon retro apply` の依頼書には前からこの決まりがあり、同じ関数 `hidePaths` で伏せる。理由の文のほかの部分は変えない。
