# 裏のサブエージェントの結果を待つ間の書き込みを断るフックは、Bash の呼び出しも command の字面で見て、worktree の中へ書く形を断る

- 日付: 2026-12-17
- 出典: 振り返りの直し。反論役の結果を待つ間に、担当が Bash の道具（python の heredoc で文書の行をつなぎ直す・テストを足す）で worktree のファイルを書き換え、Edit・Write・MultiEdit・NotebookEdit だけを見るフックを通らずに、反論を通っていない書き込みが入ったことが 2 回あった（https://github.com/mitaku/andon/pull/1098 ・ https://github.com/mitaku/andon/pull/974 ）。worker skill の「Bash の中の書き込みは自分で守る」の文では止まらなかった。

`package/hooks/pre-tool-use` は、Bash の呼び出しを、`pgrep -f`・`pkill -f` の確かめのあと `andon issue edit-check` に渡す。`edit-check`（`internal/issue/editcheck.go`）は、Edit などと同じ待ちの判定（裏のサブエージェントの結果が届いていない・担当の課題で worktree がある・Chief Engineer でない）を先に通し、そのときだけ command の字面をシェルの字句として読み、worktree の中へ書く形を探す。見つかれば、Edit・Write と同じ理由の1行に書き方を足して断る。

- 見る形は、出力のリダイレクトの先・その場で書き換える command（`sed -i`・`perl -i`・`tee`・`cp`・`mv`・`rm`・`touch`・`mkdir`・`gofmt -w`・`patch`・`find -delete` など）・git の書く sub-command・`go generate` など・インラインのスクリプト（python・node・perl・ruby）の書く呼び出し・スクリプトのファイルへ置く heredoc の本文である。`bash -c`・`eval`・`$(…)`・`sudo`・`env`・`timeout`・`xargs`・`find -exec`・`hc run --` が走らせる command も同じに読む。
- 行き先が worktree の外（一時の置き場・kanban の `library/`・`/dev/null`）なら通す。`cd` は後ろの command の作業フォルダを変える。`$HOME`・`$PWD`・`~` と、`for` と単独の代入で置いた変数のほかの変数を含むパスは外と見る。インラインのスクリプトは、worktree の中を指す文字列があるか、作業フォルダが worktree の中で絶対パスの文字列が無いときに書き込みと見る。読むだけの `open('x')` の文字列は数えない。
- 待ちの判定を先にするので、待つサブエージェントが無い呼び出しは、トランスクリプトを読むだけで字句を読まずに通る。

引き受けたリスク:

- 字面で見るので、ファイルに置いたスクリプトを走らせるもの（`python3 x.py`・`make`・生成の command）と、変数に入れたパスへの書き込みは拾わない。skill は、断られなくても自分で守ると書いたままにする。
- 担当の Bash の呼び出しのたびに `andon` を起動してトランスクリプトを読む手間が足される。
- 作業フォルダが worktree の中で、書く呼び出しと絶対パスの無いインラインのスクリプトは、worktree の外へ書くものでも断る。待つ間だけのことで、絶対パスで書けば通る。

捨てた案: 待つ間は、読むだけと分かる command のほかの Bash を全部断る。待つ間に検査を回す（`go test`・`tests/run`）のも止まり、読むだけの一覧の漏れで担当が止まり続ける。

捨てた案: Bash の前後で worktree の状態（`git status`）を比べ、書き込みを後から見つける。PreToolUse では書く前に止められず、反論を通らない書き込みが残る。
