# AGENTS.md に、起動の行の引数を変えるときの読み手と、andon の command を足すと変わるファイルを書く

- 日付: 2026-12-26
- 出典: `internal/chiefofstaff/chiefofstaff.go` の `ReadsSession`・`internal/tools/templates_test.go`・`tests/commands.sh`・`package/gate.json` の `tier_c_paths`

`AGENTS.md` の表に 2 つを足す。起動の行の引数を変えるときは、`internal/chiefofstaff/chiefofstaff.go` の `ReadsSession` と `internal/tools/templates_test.go` が template の行を字面で読むので、同じ PR で合わせる。`andon` の command を足すと `docs/commands.md` と `image/completions/andon` が変わり、`image/**` はオーナーがマージするパスになる。理由は、どちらも担当が直してから、検査が落ちるかレベル C になるかで初めて知ったことである。
