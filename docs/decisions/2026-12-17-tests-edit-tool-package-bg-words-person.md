# 検査のファイルは Edit ツールで直し、tests/package.sh は最初から裏で回し、検査の例の文に役を指す「人」を書かない

- 日付: 2026-12-17
- 出典: 振り返りの直し。担当の作業の記録の学びから、同じ詰まりが 4 回出た（検査のファイルの書き換えがフックに断られた・`tests/package.sh` が Bash の時間切れで裏に回った・Go の検査の文字列が `tests/words.sh` に当たった）。

作法の表に 3 行を足す。

- `tests/` の下の検査のシェルは Edit ツールで直す（`tests/README.md` の「検査の書き方」）。`.claude/hooks/test-shell-edit` が、Bash の `sed -i`・`perl -i`・リダイレクト・`tee` と、heredoc か `-c` で渡した python・node・perl の書き込みを断る。Go の検査ファイル（`*_test.go`）はフックの的でないが、python の heredoc の中に `tests/<名前>.sh` の文字列が1つあれば断られるので、これも Edit ツールで直す。
- `tests/package.sh` は1本だけでも2分を超える（手元で 134 秒）ので、最初から `hc run --json --bg` で裏に回して結果をファイルに残す（`AGENTS.md` の「検査を回す」。`tests/run --changed` を裏で回す行の次）。
- `tests/words.sh` の役を指す「人」の段は `internal/`・`cmd/`・`tests/` も見るので、Go の検査の文字列と注釈も拾う。検査の例の文で数を言うときは「個」「件」などの語にし、役を言うときは役の名前で書く（`tests/README.md` の「検査の書き方」）。

捨てた案: `tests/package.sh` の行を、`tests/run --changed` を裏で回す行に文として足す。あの行の「守らせるもの」はフック `.claude/hooks/tests-run-edit` で、`tests/package.sh` を裏で回すことは何も守らないので、別の行にした。
