# hook

Claude Code が managed settings から呼ぶ hook（パッケージの `settings.json` の `hooks` が名指すもの。`/opt/andon/hooks/pre-tool-use`・`stop`・`stop-wait` など）。担当の Stop では、`doing` で報告も問いも無いまま止まろうとすると `{"decision":"block"}` で止める。Bash の呼び出しの前には、コマンドの位置にある `pgrep -f`・`pkill -f` を deny で止める。Chief of Staff では待ちの通知を届け、どちらでもない端末では何も出さずに通す。

## 細かい機能

- `hk-wired` managed settings の hook が、当てたパッケージの `settings.json` の hook と揃い（イベント・matcher・command の組に足りないものも余分なものも無く、`timeout`・`asyncRewake` などの欄と `disableAllHooks` も同じ）、managed settings が `disableAllHooks` で hook を止めておらず（無いか false）、指す command がどれも実行できる。本数と matcher は決め打ちしない。どちらかが Claude Code の hook の形でない（値が1つの object でない・matcher が文字列でない・type が command でない・command が空か改行やタブを含む）と FAIL にする。見る道: 検証の担当だけ。
- `hk-stop-block` 報告も問いも無い `doing` の担当の Stop が block と理由を返す。見る道: 検証の担当だけ。
- `hk-stop-bg` 終われば担当へ知らせる裏の仕事（裏の Bash・裏のサブエージェント・期限の中の Monitor・終われば知らせる hc の子の端末）の終わりを待つだけの担当の Stop は、報告が無くても何も出さずに通す。終わりの知らせが届いた裏の Bash・TaskStop で止めた裏の Bash・status のある知らせが届いた Monitor・自分の端末より前に起動した裏の Bash・`--no-notify` で起動した hc の子の端末・起動から2時間を過ぎた裏の Bash・期限を過ぎた Monitor・live のまま作業を終えた hc の子の端末・自分の端末の作られた時刻が読めないときの裏の Bash は待ちに数えず、block を返す。見る道: 検証の担当だけ。
- `hk-stop-pass` 報告を書いた担当の Stop は何も出さずに通す。見る道: 検証の担当だけ。
- `hk-pre-deny` コマンドの位置にある `pgrep -f` の Bash の呼び出しに、PreToolUse が deny と理由を返す。見る道: 検証の担当だけ。
- `hk-pre-pass` ふつうの Bash の呼び出しと、`'pgrep -f'` を引数の文字列に含むだけの呼び出しは、PreToolUse が何も出さずに通す。見る道: 検証の担当だけ。
- `hk-old-news` 前のバージョンが書いた形の控え（detail を map で書いていたころの通知。schema の kind を全部持つ見本）を、当てた andon の Chief of Staff の Stop フックが kind ごとの型で読み、前のバージョンが描いたのと同じ `<news>` の文で届ける。例外は記録の無い gate（`behind`）の行で、前のバージョンが描いた「記録  nil 」を落とした文で届ける。見る道: 検証の担当だけ。
- `hk-other-pass` ラベルの無い端末では、パッケージの `settings.json` が指す hook がどれも何も出さずに 0 で通す。見る道: 検証の担当だけ。
- `hk-cos-news` turn 中の通知が、Chief of Staff の Stop で続きの turn として届く。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
- `hk-wait` 離席中に `stop-wait` が合図で Chief of Staff の新しいターンを始め、入力欄の書きかけが残る。見る道: オーナーが見る。
- `hk-esc` 渡した turn を Esc で止めたら、次の turn で1回だけ届け直す。見る道: オーナーが見る。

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
- **つながりを読む。** `hk-wired` の行に managed settings の hook が、イベント・matcher・command の組で1行ずつ出る（`PreToolUse<TAB>Bash<TAB>/opt/andon/hooks/pre-tool-use` など。matcher の無い組は空の欄）。パッケージの `settings.json` と違えば、足りない組と余分な組が出る。組が揃っても欄が違えば、組の外の欄が違うと FAIL になる。`ok   hk-wired` の3行が見えれば動いた。
- **止める。** 切り離した kanban の `doing` の課題を端末 `tw` のラベル `issue=` に結び、`/opt/andon/hooks/stop` に `{"stop_hook_active":false}` を渡す。出力が `{"decision":"block","reason":"…"}` で、`ok   hk-stop-block` が見えれば動いた。
- **裏の仕事を待つ間は通す。** 報告を書く前に、裏の仕事の起動の結果（裏の Bash・裏のサブエージェント・期限の中の Monitor）だけを持つトランスクリプトを `transcript_path` に渡して同じ hook を打つ。終われば知らせる hc の子の端末は、偽の hc の `ls` と `get` に出して打つ。どれも出力が空になる。終わりの知らせか TaskStop の結果を足したトランスクリプトと、自分の端末より前の起動・2時間を過ぎた起動・期限を過ぎた Monitor の起動だけのトランスクリプトと、`--no-notify` の子の端末と status が done の子の端末と、自分の端末の作られた時刻が無いときでは、出力が `{"decision":"block",…}` になる。`ok   hk-stop-bg` の13行が見えれば動いた。
- **通す。** `kanban report` のあとに同じ hook を打つ。出力が空で、`ok   hk-stop-pass` が見えれば動いた。
- **Bash の呼び出しを止める。** `/opt/andon/hooks/pre-tool-use` に、Claude Code と同じ形の `{"tool_name":"Bash","tool_input":{"command":"…"}}` を渡す。`pgrep -f` で待つループでは出力の `hookSpecificOutput.permissionDecision` が `deny` で、`ok   hk-pre-deny` が見えれば動いた。
- **Bash の呼び出しを通す。** 同じ hook に `git status` と `grep -n 'pgrep -f' AGENTS.md` を渡す。どちらも出力が空で終了コード 0、`ok   hk-pre-pass` が見えれば動いた。
- **前のバージョンの控えから届ける（`hk-old-news`）。** 検証する commit の `internal/dispatcher/testdata/old-notifications.jsonl`（前のバージョンが書いた形の通知）を切り離した控えの待ちに置き、偽の hc でラベル `role=chief-of-staff`・`project=sample-site` を持つ端末 `tco` から `/opt/andon/hooks/stop` を打つ。同じ見本を前の turn に渡して確かめられていない通知（控えの `hook.news`）に置いて別の turn の Stop で届け直す形と、待ちに置いて `/opt/andon/hooks/user-prompt-submit` で届ける形でも打つ。3つとも出力の `<news>` の通知の行が、同じ置き場の `old-notifications.txt`（前のバージョンが描いた文。記録の無い gate の `S-0003 gate: behind（…）` の行だけは「記録」を持たない）と全部同じで、`ok   hk-old-news` の3行が見えれば動いた。違えば差分が出る。見本の無い commit では `note hk-old-news` が出て未確認になる。
- **素通りする。** ラベルの無い端末 `tx` で、パッケージの `settings.json` が指す hook を全部打つ。どれも出力が空で終了コード 0、`ok   hk-other-pass` が見えれば動いた。
- **Chief of Staff に届く（`hk-cos-news`）。** 検証の担当は報告の `## Next` に「試しの課題を1件起動し、Chief of Staff の長めの turn の間に報告させる」と書く。起動したあと `hc read <Chief of Staff の address>` で、turn の終わりに次の turn が自動で始まり `<news>` を読んだことを確かめる。
- **待ち役と Esc（`hk-wait`・`hk-esc`）。** オーナーが見る。報告の `acceptance[]` に `manual` と書き、見る場所は `docs/operate.md` の「12. 実測する」の表。

## 既に見ている検査

- `tests/andon-dispatcher.sh`（drain・wait・rewake を偽の端末で見る）
- `tests/package.sh`（hook のファイルと managed settings の timeout の突き合わせ。節 `tests/package/25-pgrep-full.sh` が PreToolUse の配線と deny・素通りを checkout の `package/hooks/pre-tool-use` で見る）
- `go test ./internal/issue/ ./internal/dispatcher/`

## 落とし穴

- hook は落ちても何も出さずに通す作り。出力が空なのは「通した」とも「落ちた」とも読める。`hk-stop-block` で block が出ることを先に確かめ、空の出力だけを証拠にしない。
- `stop-wait` は Chief of Staff の端末では通知が来るまで最長 2 時間待つ。`drive.sh` は Chief of Staff のラベルを持つ端末を作らず、`timeout 30` を付けて打つ。
- 本物の Chief of Staff の端末で hook を手で打たない。待ちの通知を本物の Chief of Staff から抜き取ってしまう。
- 検証の担当の Bash にも本物の PreToolUse が効く。`hk-pre-deny` の入力のように `pgrep -f` を含む文を、シェルの heredoc やスクリプトで道に書き込むと、その呼び出しごと deny される。道を直すときは Edit ツールで直す。
