# この repo の Claude Code の Bash のフックが、2 分を超えうる検査を前で走らせる呼び出しを断る

- 日付: 2026-12-18
- 出典: 振り返りが拾った繰り返し。2 分を超える検査を Claude Code の Bash の前で打ち、時間切れかほかの回の鍵待ちで裏に回されて結果を読みに戻ったか、待ちのループが止まらなかったことが 5 件の作業で起きた（https://github.com/mitaku/andon/pull/1125 ・ https://github.com/mitaku/andon/pull/1118 ・ https://github.com/mitaku/andon/pull/1059 ・ https://github.com/mitaku/andon/pull/1041 ・ https://github.com/mitaku/andon/pull/1019 の作業）

決めたこと:

1. `.claude/hooks/test-shell-edit`（`.claude/settings.json` が Claude Code の PreToolUse の Bash で呼ぶフック）が、2 分を超えうる検査を Bash の前で走らせる呼び出しを、走らせる前に、裏で回す手順（`hc run --json --bg` で回して `hc read`・`hc rm` で読む、か Bash の `run_in_background`）を名指す理由の1行で断る。前は `AGENTS.md` の `tests/package.sh` と `tests/adr-index.sh` を裏で回す行が文だけの決まり（守らせるものが「無し。」）で、行の無い検査（`tests/verify-andon.sh`・`tests/host.sh` を `tests/run` で回した回）でも同じことが起きた。
2. 断る的は、`tests/run` と `tests/isolation`（渡す検査によらない。`tests/run` はほかの回の鍵を待つので、軽い検査を渡しても待ちが 2 分を超える。`tests/isolation` は repo を写して全部を回し、option を読まない）と、CI の並べた回で 1 分以上かかった `tests/` の直下の検査（フックの `SLOW_SH`）である。軽い検査（`bash tests/words.sh` など）を直に打つ呼び出しは通し、1 回の確かめに裏で回す手を足さない。
3. 通す形は、Bash の `run_in_background`・`&` で裏に回したリスト（同じ呼び出しの後ろで `wait` するか `until`・`while` の待ちを回すものを除く）・`hc run` の引数・`bash -n`・`command -v`・`tests/run` の `--changed` 以外の option（`--help` も）・`tests/adr-index.sh` の `--pending`・`--find`・`--list`・`--write-list` である。Bash の `timeout` を延ばした呼び出しも断る（鍵を待つ長さは読めない）。断る形と通す形は `tests/shell-edit-hook.sh` が見る。フックはコマンドの字面だけを見るので、変数で組んだパス・glob・ファイルに置いた台本の中・パイプで台本を渡す形・別に写した台本・根の外の clone や worktree の検査・一覧に無いラッパーは見ない。Codex には効かない。
4. `AGENTS.md` の「検査を1本だけ回すときは `tests/run tests/<名前>.sh` と渡す」の決まりは変えない。Claude Code の Bash では、その形も前で打つと鍵を待ちうるので断られ、裏で回すか、数秒で終わる検査は `bash tests/<名前>.sh </dev/null` で直に打つ。
5. [2026-12-17-tests-edit-tool-package-bg-words-person.md](2026-12-17-tests-edit-tool-package-bg-words-person.md) が決めた `tests/package.sh` を `hc run --json --bg` で裏に回す手順は覆さず、フックが守らせる形に広げる（Bash の `run_in_background` でも通す）。

捨てた案:

- `tests/` の下の検査を全部、前で打てなくする。数秒で終わる検査まで裏で回して読んで片付ける 2〜3 手が毎回掛かる。
- 別のフックのファイルを足す。同じ Bash の PreToolUse を見るフックがシェルの字句を読む部品をもう持っており、写すと2つが別々に古くなる。
- 検査ごとに `AGENTS.md` に文の行を足し続ける。行の無い検査で同じことが起き、文では走らせる前に止まらない。
