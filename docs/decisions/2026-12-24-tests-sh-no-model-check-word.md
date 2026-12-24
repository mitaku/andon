# 検査のシェルにモデルの検査器の名前を書くと落ちることを、検査の書き方の表に書く

- 日付: 2026-12-24
- 出典: `workflow_test.go` の `TestWorkflowModelCheckOnlyInModelJob`

`tests/README.md` の「検査の書き方」の表に 1 行足す。`tests/` の直下と `tests/lib/` の `*.sh` と `tests/run` は、注釈であっても `model/check` と `tla-ts` の字があると落ちる。

理由: 検査は字が在るかだけを見るので、注釈で名指しただけでも落ちる。検査の見方は変えず、書く側が先に知るようにする。
