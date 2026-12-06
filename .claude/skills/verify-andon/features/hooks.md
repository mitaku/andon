# hook

Claude Code が managed settings から呼ぶ5本の hook（`/opt/andon/hooks/pre-tool-use`・`stop`・`stop-wait`・`stop-failure`・`user-prompt-submit`）。担当の Stop では、`doing` で報告も問いも無いまま止まろうとすると `{"decision":"block"}` で止める。Bash の呼び出しの前には、コマンドの位置にある `pgrep -f`・`pkill -f` を deny で止める。Chief of Staff では待ちの通知を届け、どちらでもない端末では何も出さずに通す。

## 細かい機能

- `hk-wired` managed settings の hook が `/opt/andon/hooks` の5本だけを指し（PreToolUse は matcher `Bash`）、5本とも実行できる。見る道: 検証の担当だけ。
  - 見るファイル: `package/hooks/`、`package/settings.json`、`internal/boot/boot.go`
- `hk-stop-block` 報告も問いも無い `doing` の担当の Stop が block と理由を返す。見る道: 検証の担当だけ。
  - 見るファイル: `package/hooks/stop`、`internal/issue/stopcheck.go`
- `hk-stop-bg` 終われば担当へ知らせる裏の仕事（裏の Bash・裏のサブエージェント・期限の中の Monitor・終われば知らせる hc の子の端末）の終わりを待つだけの担当の Stop は、報告が無くても何も出さずに通す。終わりの知らせが届いた裏の Bash・TaskStop で止めた裏の Bash・status のある知らせが届いた Monitor・自分の端末より前に起動した裏の Bash・`--no-notify` で起動した hc の子の端末・起動から2時間を過ぎた裏の Bash・期限を過ぎた Monitor・live のまま作業を終えた hc の子の端末・自分の端末の作られた時刻が読めないときの裏の Bash は待ちに数えず、block を返す。見る道: 検証の担当だけ。
  - 見るファイル: `package/hooks/stop`、`internal/issue/stopcheck.go`
  - 照らす条件 1: `internal/issue/stopcheck.go` の `launched`。終わりの知らせの無い裏の Bash（backgroundTaskId）を待ちに数える
  - 照らす条件 2: `internal/issue/stopcheck.go` の `launched`。終わりの知らせの無い裏のサブエージェント（isAsync と agentId）を待ちに数える
  - 照らす条件 3: `internal/issue/stopcheck.go` の `notified`。出来事の知らせ（status の無い知らせ）だけが届いた期限の中の Monitor を待ちに数える
  - 照らす条件 4: `internal/issue/stopcheck.go` の `background`。親が自分の端末で notify の生きている hc の子の端末を待ちに数える
  - 照らす条件 5: `internal/issue/stopcheck.go` の `notified`。終わりの知らせが届いた裏の Bash は待ちに数えない
  - 照らす条件 6: `internal/issue/stopcheck.go` の `stopped`。TaskStop で止めた裏の Bash は待ちに数えない
  - 照らす条件 7: `internal/issue/stopcheck.go` の `notified`。status のある知らせが届いた Monitor は待ちに数えない
  - 照らす条件 8: `internal/issue/stopcheck.go` の `launched`。自分の端末が作られる前に起動した裏の Bash は待ちに数えない
  - 照らす条件 9: `internal/issue/stopcheck.go` の `background`。--no-notify で起動した hc の子の端末は待ちに数えない
  - 照らす条件 10: `internal/issue/stopcheck.go` の `launched`。起動から maxBackground（2時間）を過ぎた裏の Bash は待ちに数えない
  - 照らす条件 11: `internal/issue/stopcheck.go` の `backgroundTask`。期限（timeoutMs）を過ぎた Monitor は待ちに数えない
  - 照らす条件 12: `internal/issue/stopcheck.go` の `background`。status が working でない（live のまま作業を終えた）hc の子の端末は待ちに数えない
  - 照らす条件 13: `internal/issue/stopcheck.go` の `background`。自分の端末の作られた時刻が読めなければ、トランスクリプトの起動を待ちに数えない
- `hk-stop-pass` 報告を書いた担当の Stop は何も出さずに通す。見る道: 検証の担当だけ。
  - 見るファイル: `package/hooks/stop`、`internal/issue/stopcheck.go`
- `hk-pre-deny` コマンドの位置にある `pgrep -f` の Bash の呼び出しに、PreToolUse が deny と理由を返す。見る道: 検証の担当だけ。
  - 見るファイル: `package/hooks/pre-tool-use`
- `hk-pre-pass` ふつうの Bash の呼び出しと、`'pgrep -f'` を引数の文字列に含むだけの呼び出しは、PreToolUse が何も出さずに通す。見る道: 検証の担当だけ。
  - 見るファイル: `package/hooks/pre-tool-use`
- `hk-old-news` 前のバージョンが書いた形の控え（detail を map で書いていたころの通知。schema の kind を全部持つ見本）を、当てた andon の Chief of Staff の Stop フックが kind ごとの型で読み、前のバージョンが描いたのと同じ `<news>` の文で届ける。例外は記録の無い gate（`behind`）の行で、前のバージョンが描いた「記録  nil 」を落とした文で届ける。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/drain.go`、`internal/dispatcher/news.go`、`internal/dispatcher/state.go`、`internal/contract/detail.go`、`package/hooks/stop`
  - 照らす条件 1: `internal/contract/detail.go` の `DecodeDetail`。前のバージョンが書いた detail を kind の型で読み、detail の JSON のまま描かない
  - 照らす条件 2: `internal/dispatcher/news.go` の `line`。kind ごとの文を、前のバージョンが描いた文と同じに描く
  - 照らす条件 3: `internal/dispatcher/drain.go` の `drain`。前の turn に渡して確かめられていない通知を、別の turn の Stop で届け直す
  - 照らす条件 4: `internal/dispatcher/drain.go` の `drain`。待ちの通知を UserPromptSubmit（`--context`）でも同じ文で届ける
- `hk-other-pass` ラベルの無い端末では5本とも何も出さずに 0 で通す。見る道: 検証の担当だけ。
  - 見るファイル: `package/hooks/`、`internal/dispatcher/drain.go`、`internal/dispatcher/wait.go`、`internal/dispatcher/rewake.go`、`internal/issue/stopcheck.go`
- `hk-cos-news` turn 中の通知が、Chief of Staff の Stop で続きの turn として届く。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/dispatcher/drain.go`、`package/hooks/stop`
- `hk-wait` 離席中に `stop-wait` が合図で Chief of Staff の新しいターンを始め、入力欄の書きかけが残る。見る道: オーナーが見る。
  - 見るファイル: `internal/dispatcher/wait.go`、`package/hooks/stop-wait`
- `hk-esc` 渡した turn を Esc で止めたら、次の turn で1回だけ届け直す。見る道: オーナーが見る。
  - 見るファイル: `internal/dispatcher/drain.go`、`package/hooks/user-prompt-submit`

## 辿り着き方（利用者から）

- 担当・レビュアー・Chief of Staff の Claude Code が turn を終えるたびに、Stop の2本が走る。
- オーナーが Chief of Staff に何かを送るたびに、`user-prompt-submit` が走る。
- プロバイダに切られて止まると、`stop-failure` が走る。
- 担当・レビュアー・Chief of Staff の Claude Code が Bash を呼ぶたびに、その前に `pre-tool-use` が走る。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- managed settings の置き場は既定の `/etc/claude-code/managed-settings.json`（`ANDON_MANAGED_SETTINGS` で変えられる）。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh hooks <検証する commit>` を打つ。
- **つながりを読む。** `hk-wired` の行に managed settings の5行（`PreToolUse /opt/andon/hooks/pre-tool-use`・`Stop /opt/andon/hooks/stop` など）と PreToolUse の matcher が出る。`ok   hk-wired` の2行が見えれば動いた。
- **止める。** 切り離した kanban の `doing` の課題を端末 `tw` のラベル `issue=` に結び、`/opt/andon/hooks/stop` に `{"stop_hook_active":false}` を渡す。出力が `{"decision":"block","reason":"…"}` で、`ok   hk-stop-block` が見えれば動いた。
- **裏の仕事を待つ間は通す。** 報告を書く前に、裏の仕事の起動の結果（裏の Bash・裏のサブエージェント・期限の中の Monitor）だけを持つトランスクリプトを `transcript_path` に渡して同じ hook を打つ。終われば知らせる hc の子の端末は、偽の hc の `ls` と `get` に出して打つ。どれも出力が空になる。終わりの知らせか TaskStop の結果を足したトランスクリプトと、自分の端末より前の起動・2時間を過ぎた起動・期限を過ぎた Monitor の起動だけのトランスクリプトと、`--no-notify` の子の端末と status が done の子の端末と、自分の端末の作られた時刻が無いときでは、出力が `{"decision":"block",…}` になる。`ok   hk-stop-bg` の13行が見えれば動いた。
- **通す。** `kanban report` のあとに同じ hook を打つ。出力が空で、`ok   hk-stop-pass` が見えれば動いた。
- **Bash の呼び出しを止める。** `/opt/andon/hooks/pre-tool-use` に、Claude Code と同じ形の `{"tool_name":"Bash","tool_input":{"command":"…"}}` を渡す。`pgrep -f` で待つループでは出力の `hookSpecificOutput.permissionDecision` が `deny` で、`ok   hk-pre-deny` が見えれば動いた。
- **Bash の呼び出しを通す。** 同じ hook に `git status` と `grep -n 'pgrep -f' AGENTS.md` を渡す。どちらも出力が空で終了コード 0、`ok   hk-pre-pass` が見えれば動いた。
- **前のバージョンの控えから届ける（`hk-old-news`）。** 検証する commit の `internal/dispatcher/testdata/old-notifications.jsonl`（前のバージョンが書いた形の通知）を切り離した控えの待ちに置き、偽の hc でラベル `role=chief-of-staff`・`project=sample-site` を持つ端末 `tco` から `/opt/andon/hooks/stop` を打つ。同じ見本を前の turn に渡して確かめられていない通知（控えの `hook.news`）に置いて別の turn の Stop で届け直す形と、待ちに置いて `/opt/andon/hooks/user-prompt-submit` で届ける形でも打つ。3つとも出力の `<news>` の通知の行が、同じ置き場の `old-notifications.txt`（前のバージョンが描いた文。記録の無い gate の `S-0003 gate: behind（…）` の行だけは「記録」を持たない）と全部同じで、`ok   hk-old-news` の3行が見えれば動いた。違えば差分が出る。見本の無い commit では `note hk-old-news` が出て未確認になる。
- **素通りする。** ラベルの無い端末 `tx` で5本を打つ。5本とも出力が空で終了コード 0、`ok   hk-other-pass` が見えれば動いた。
- **Chief of Staff に届く（`hk-cos-news`）。** 検証の担当は報告の `## Next` に「試しの課題を1件起動し、Chief of Staff の長めの turn の間に報告させる」と書く。起動したあと `hc read <Chief of Staff の address>` で、turn の終わりに次の turn が自動で始まり `<news>` を読んだことを確かめる。
- **待ち役と Esc（`hk-wait`・`hk-esc`）。** オーナーが見る。報告の `acceptance[]` に `manual` と書き、見る場所は `docs/operate.md` の「12. 実測する」の表。

## 変えたら動かすパス

- `package/hooks/`
- `internal/issue/stopcheck.go`
- `internal/dispatcher/drain.go`
- `internal/dispatcher/wait.go`
- `internal/dispatcher/rewake.go`
- `internal/dispatcher/news.go`
- `internal/dispatcher/state.go`
- `internal/contract/detail.go`
- `internal/boot/`
- `package/settings.json`

## 既に見ている検査

- `tests/andon-dispatcher.sh`（drain・wait・rewake を偽の端末で見る）
- `tests/package.sh`（hook のファイルと managed settings の timeout の突き合わせ。節 `tests/package/25-pgrep-full.sh` が PreToolUse の配線と deny・素通りを checkout の `package/hooks/pre-tool-use` で見る）
- `go test ./internal/issue/ ./internal/dispatcher/`

## 落とし穴

- hook は落ちても何も出さずに通す作り。出力が空なのは「通した」とも「落ちた」とも読める。`hk-stop-block` で block が出ることを先に確かめ、空の出力だけを証拠にしない。
- `stop-wait` は Chief of Staff の端末では通知が来るまで最長 2 時間待つ。`drive.sh` は Chief of Staff のラベルを持つ端末を作らず、`timeout 30` を付けて打つ。
- 本物の Chief of Staff の端末で hook を手で打たない。待ちの通知を本物の Chief of Staff から抜き取ってしまう。
- 検証の担当の Bash にも本物の PreToolUse が効く。`hk-pre-deny` の入力のように `pgrep -f` を含む文を、シェルの heredoc やスクリプトで道に書き込むと、その呼び出しごと deny される。道を直すときは Edit ツールで直す。
