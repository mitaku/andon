# 担当の起動

Chief of Staff が `andon issue start <id>` で担当を起動する道（レビュアーは dispatcher が同じ口で起動する）。起動すると、課題の worktree と branch が切られ、プロファイルのテンプレートで端末が立ち、課題の `library/launches.jsonl` に起動の記録（どのパッケージの commit で・どの command で起動したか）が1行足される。

## 細かい機能

- `wl-record` 当てたあとの起動の記録が、全部当てた commit のパッケージ（`/opt/andon`・食い違い無し）を指す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/start.go`、`internal/issue/resume.go`、`internal/issue/lock.go`、`internal/dispatcher/loop.go`、`internal/dispatcher/fallback.go`、`internal/dispatcher/resume.go`、`internal/launch/launch.go`、`internal/pkgversion/pkgversion.go`、`internal/sessionlog/sessionlog.go`、`internal/ledger/triagemade.go`、`process/states/reviewer.yaml`
  - 照らす条件 1: 地図の「当てたあとの起動の記録」。当てたあとの起動の記録が無ければ、ok にせず未確認にする
  - 照らす条件 2: 地図の「当てた commit のパッケージ」。記録の `package.commit` が当てた commit でなければ落ちる
  - 照らす条件 3: 地図の「`/opt/andon`」。記録の `package.root` が当てたパッケージの置き場でなければ落ちる
  - 照らす条件 4: 地図の「食い違い無し」。記録の `package.drift` が false でなければ落ちる
- `wl-terminal` 起動した端末のうち動いているものが、課題のラベル `issue=` を持つ。片付いた（`not_found`）のでなく読めない端末があれば未確認。端末のラベルを 1 件も比べていなければ未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/spawn/spawn.go`、`internal/spawn/term.go`、`process/states/worker.yaml`
  - 照らす条件 1: 地図の「課題のラベル `issue=` を持つ」。動いている端末のラベル `issue=` が起動した課題でなければ落ちる
  - 照らす条件 2: 地図の「読めない端末があれば未確認」。`hc get` が `not_found` でない失敗か JSON の object でない答えを返す端末があれば、ほかの端末が合っていても ok にしない
  - 照らす条件 3: 地図の「端末のラベルを 1 件も比べていなければ未確認」。端末がどれも片付いていれば ok にしない
- `wl-resume` 当てたあとに `andon issue resume` で起動し直した端末（`launch` が `resume`）の最初のメッセージの最後の段落が、送り手の印 `[resume]` で始まる（オーナーの文と読まれない）。最初のメッセージは、起動の `at` から、同じ課題の次の起動か次に当てた時刻の前までの、最初のオーナーの印の user の文で、Claude Code のセッションの記録から読む。画面だけでは確かめたことにしない。ほかの細かい機能が落ちた回も、確かめられなければ `note` を出して未確認にし、`wl-record` か `wl-terminal` が落ちていればそれを名指す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/resume.go`、`internal/spawn/spawn.go`
  - 照らす条件 1: 地図の「`launch` が `resume`」。`launch` が `resume` でない起動（`--fresh` の `fresh`）を、resume の起動に数えない
  - 照らす条件 2: 地図の「起動の `at` から」。起動の `at` より前の文を、その起動の最初のメッセージにしない
  - 照らす条件 3: 地図の「同じ課題の次の起動」。同じ課題の次の起動より後の文を、前の起動の最初のメッセージにしない
  - 照らす条件 4: 地図の「次に当てた時刻の前まで」。次に当てた時刻より後の文を、前に当てた commit の起動の最初のメッセージにしない
  - 照らす条件 5: 地図の「最初のオーナーの印の user の文」。オーナーの印（`origin.kind` が `human`）の無い文（裏の作業の知らせ）を最初のメッセージにしない
  - 照らす条件 6: 地図の「最初のオーナーの印の user の文」。`isMeta` の文を最初のメッセージにしない
  - 照らす条件 7: 地図の「最初のオーナーの印の user の文」。`isSidechain` の文を最初のメッセージにしない
  - 照らす条件 8: `internal/retro/typed.go` の `machineText`。印は、貼った文の包みを外した文の頭か最後の段落の頭にあるときだけ数え、間の段落の印は数えない
  - 照らす条件 9: 地図の「送り手の印 `[resume]` で始まる」。最初のメッセージの頭にも最後の段落の頭にも印が無ければ落ちる
  - 照らす条件 10: 地図の「Claude Code のセッションの記録から読む」。セッションの記録の文で決め、画面に前の起動の印つきの行があっても、記録の印の無い文を ok にしない
  - 照らす条件 11: 地図の「画面だけでは確かめたことにしない」。セッションの記録が読めないとき、画面の続きの行が全部印つきでも ok にしない
  - 照らす条件 12: `internal/spawn/spawn.go` の `Marked`。印の前は製品が外す空白だけを外す（最後の段落の頭は空白・タブ・改行・復帰、貼った文の包みの直後は Go の正規表現の `\s`、文の両端は `strings.TrimSpace`）。全角の空白・NBSP・垂直タブ・改ページが最後の段落の頭と印の間にあれば、印つきと読まない
  - 照らす条件 13: 地図の「`wl-record` か `wl-terminal` が落ちていればそれを名指す」。`wl-record` が落ちた回も、resume の起動を確かめられなければ ok にせず、`note wl-resume` に `wl-record` が落ちたと書く
  - 照らす条件 14: 地図の「`wl-record` か `wl-terminal` が落ちていればそれを名指す」。`wl-terminal` が落ちた回も、resume の起動を確かめられなければ ok にせず、`note wl-resume` に `wl-terminal` が落ちたと書く
- `wl-review-brief` 当てたあとに dispatcher が起動したレビュアー（`role` が `reviewer`、`launch` が `start`）の課題の依頼書が、対象の repo の `REVIEW.md` を先に読む指示を持つ。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/loop.go`
- `wl-review-start` 当てたあとに dispatcher が起動したレビュアーの課題が、レビュアーの端末の名前で `doing` に入る。kanban の `worktree` は PR の head の detached worktree（`<slug>-<元の課題>-r<回>`）のままで、`branch` を持たず、`repo` は元の課題の `repo` と同じ（dispatcher は `kanban start` に detached worktree を `--worktree` で渡し、自分の cwd の checkout を読ませない）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `cmd/kanban/main.go`、`internal/dispatcher/loop.go`
- `wl-finish-terminals` 当てたあとに `andon issue finish` で片付けた課題の端末（ラベル `project=<slug>`・`issue=<id>`）が、終わった端末も含めて1つも残らない。端末を課題で引く口は1つで、dispatcher がレビュアーの端末を引くときも同じ口を使う。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/issue/finish.go`、`internal/spawn/term.go`
- `wl-first-turn` 起動した担当が、最初の turn で依頼書を読んで動き出し、課題に書く（テンプレート・skill・`--append-system-prompt-file` の効き）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/templates/`、`package/skills/worker/`、`package/.claude-plugin/`、`package/settings.json`

- `wl-next` 当てたあとに `andon issue start <id>` で起動すると、何をしたかの行（`<id> を <address>（…）で起動した。`）のあと、最後の `出た場所` の行の手前に、次の1手の行（`次: 報告と問いは dispatcher が届ける（止まれば dispatcher が1回起動し直す）。流れは andon issue trace <id> --project <slug> で見る`）を出す。`andon issue resume` と `andon design start` と `andon open` も次の1手の行を出す（ADR-0053 決めたこと 14）。次の1手は読むだけの葉で、Chief of Staff に `andon issue resume` を勧めない。`andon issue start` と `andon design start` は `kanban start` に作った worktree を `--worktree` で渡すので、kanban の `branch`・`worktree` は起動の行の `branch`・`cwd` と同じになる（repo の無い課題は作った worktree が無いので旗を付けず、`kanban start` の git が cwd の `issues/<id>` から上へ探さないので、`issues/<id>` を含むセルの repo の `branch` と根を kanban に書かない。担当が自分で `kanban start` を打つと書かれ、`andon issue finish` が消す）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/issue/start.go`、`internal/issue/resume.go`、`internal/chiefengineer/chiefengineer.go`、`internal/chiefofstaff/chiefofstaff.go`
- `wl-cos-session` 当てたあとに `andon open` が起動した Chief of Staff の起動の記録（kanban の `chief-of-staff/launches.jsonl`）の `session` が、その端末のラベル `session=` と同じ id で、その id の Claude Code のセッションの記録がある（Chief of Staff の使用量を日ごとに引ける）。ラベルを読む起動の `session` は UUID の形で、ラベルを読まない command の起動は数えない。端末のラベルを 1 件も比べていなければ未確認。片付いた（`not_found`）のでなく読めない端末があれば未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/chiefofstaff/chiefofstaff.go`、`package/templates/chief-of-staff.md`
  - 照らす条件 1: 地図の「当てたあとに」。当てる前の起動の行では ok にしない
  - 照らす条件 2: 地図の「ラベルを読む起動の `session` は UUID の形」。`session` が `null` か別の形なら落ちる
  - 照らす条件 3: 地図の「その端末のラベル `session=` と同じ id」。動いている端末のラベルが違えば落ちる
  - 照らす条件 4: 地図の「その id の Claude Code のセッションの記録がある」。記録が 1 つでなければ落ちる
  - 照らす条件 5: 地図の「ラベルを読まない command の起動は数えない」。そういう起動だけなら ok にしない
  - 照らす条件 6: 地図の「端末のラベルを 1 件も比べていなければ未確認」。端末がどれも片付いていれば ok にしない
  - 照らす条件 7: 地図の「読めない端末があれば未確認」。ほかの端末が合っていても ok にしない

- `wl-wiki` セルの wiki の目録の Entities か Topics の節にページの行があるとき、当てたあとに起動した担当（`launch` が `start`）の最初のメッセージに、目録のパスを持つ1行があり、その担当が確認を求められずに目録を読める（ADR-0061 受け入れ条件 12）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/spawn/spawn.go`、`internal/issue/start.go`、`internal/issue/resume.go`、`package/skills/worker/`、`package/settings.json`

- `wl-guide` セルの repo の直下に `AGENTS.worker.md` があるとき、当てたあとに起動した担当とレビュアーの最初のメッセージに指針の行（「オーナーの指針 `<パス>` も読む。」）があり、Chief Engineer の最初のメッセージには無い。起動の道（`andon issue start`・`andon design start`・`andon issue resume --fresh`）と、dispatcher が最初のメッセージを送り直す道（端末のラベル `first_message.sent=false`）で、役ごとの行の有無が同じ（ADR-0012 決めたこと 2）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/spawn/spawn.go`、`internal/issue/start.go`、`internal/issue/resume.go`、`internal/chiefengineer/chiefengineer.go`、`internal/dispatcher/loop.go`、`internal/dispatcher/pickup.go`

- `wl-rebuttal` 当てたあとに起動した担当が、1回目のレビューを頼む前の反論の段で、反論役のサブエージェントに repo の `REVIEW.md` のパスを渡し、その項目でも差分を壊させる。その項目のうち当てたあとの検証の道の疑いは、落ちる検査を書けなくても捨てず、地図に足してから頼む。足さずに PR のトレードオフに書くのは、入力をセルの本物でも偽の command でも作れない疑いだけで、`反論:` の行に疑いごとの作れない理由を書く。足した分岐の道に書く細かい機能は、頼む前に段か手順を読み、分岐ごとにその入力を作るものだけにする。落ちる検査を書けて直した疑いは、同じ道を通る変種にも検査を書いて当て、捨てる疑いは、その入力で書いた検査が通るのを見てから捨てる。反論役には観点 7（確かめてから使う間の差し替え）も名指し、パスか PID を確かめた後から使う前までに差し替える順の疑いとレビューの指摘は、先に持ってから照らす形（fd・pidfd）で直し、確かめ直しを足すだけでは直したと数えない。トレードオフに回すのは、持ったまま使う手がその OS に無いときだけ（worker skill §4 と §4 の 4）。担当のセッションの記録の読み方は動かし方の `wl-rebuttal`。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/worker/`
- `wl-rebuttal-wait` 当てたあとに起動した担当が、反論の段のサブエージェント（裏で起動され、結果は通知で届く）の結果が届く前に、PR を出さず、push も `andon issue review-request` もせず、worktree を Edit・MultiEdit・Write・NotebookEdit で書き換えない（worker skill の冒頭と §4・起動の文・用語集のサブエージェント）。担当のセッションの記録の読み方は動かし方の `wl-rebuttal-wait`。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/worker/`、`package/templates/`、`package/skills/glossary/`
- `wl-rebuttal-manual` 当てたあとに起動した担当が、検証の地図の手作業の手順を足すか変えた PR で、反論の段の反論役に、手順の段ごとを読めない入力（command が 0 以外で終わる・出力が空）・欠けた記録・古い checkout でも壊させ、`反論:` の行に「手作業の手順の疑いは、打って確かめた H 件（…）、うち直した F 件」を書く（worker skill §4 の「手作業の手順の疑い」）。担当のセッションの記録の読み方は動かし方の `wl-rebuttal-manual`。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/worker/`
- `wl-next-tidy` 当てたあとに起動した担当が、最後の報告の Next（`report.json` の `next` と `report.md` の `## Next`。トリアージが拾うのもこの報告）に、マージ後の片付け（`andon issue finish`）を頼む行を書かない（worker skill §7 の `--data` の例と報告の書式の `## Next`。ADR-0071 決めたこと 14）。報告の読み方は動かし方の `wl-next-tidy`。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/worker/`

- `wl-tools` worktree の根に `mise.toml` がある課題で、当てたあとに起動した担当・レビュアー・Chief Engineer の端末が、誰も `mise install` を打たずに `mise.toml` のバージョンの道具を引く。端末の環境の `MISE_SYSTEM_CONFIG_FILE` が自分の worktree の `mise.toml` を指し、一時の置き場でも同じバージョンを引く（ADR-0063 決めたこと 6・10）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/tools/tools.go`、`internal/tools/env.go`、`internal/cli/leaves.go`、`internal/issue/start.go`、`internal/issue/resume.go`、`internal/dispatcher/loop.go`、`internal/dispatcher/resume.go`、`internal/chiefengineer/chiefengineer.go`、`package/templates/`

- `wl-connectors` 当てたあとに起動した Claude Code の担当・レビュアー・Chief of Staff・Chief Engineer の端末が、claude.ai のアカウントにつないだコネクタ（Gmail・Google Drive など）の道具を読まない。端末の環境の `ENABLE_CLAUDEAI_MCP_SERVERS` が `false` で、役の道具の一覧に `mcp__claude_ai_` で始まる道具が無い。セルの `templates.local/` の Claude Code のプロファイルで起動した役も、boot が生成した写しで変数を持つ。オーナーが自分で打った `claude` のコネクタは残る。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/templates/`、`internal/boot/boot.go`
- `wl-builtin-tools` 当てたあとに起動した Claude Code の担当とレビュアーの端末が、担当が使わない組み込みの道具（Artifact・AskUserQuestion・SendMessage・Workflow・Cron など 24 本）を読まず、使う道具（Agent・Bash・Read・Edit・Write・Skill・Monitor・TaskStop・WebSearch・WebFetch）は残る。Chief of Staff と Chief Engineer の道具は変わらない。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/templates/`

- `wl-settings` 当てたパッケージの `andon issue create` が、予約キーでないキーを課題を足さずに断り、`--dry-run` で予約キーから書いた依頼書の `## Settings` 欄と、足りないもの（profile）を書く次の1手を出す。当てたあとに足した起動前の課題の依頼書が、予約キーから書き直した欄と同じ（ADR-0053 受け入れ条件 A9・A10）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/create.go`、`internal/issue/start.go`、`internal/issue/resume.go`、`internal/ledger/ledger.go`、`internal/cli/leaves.go`、`package/skills/chief-of-staff/playbooks/brief.md`、`package/skills/chief-of-staff/playbooks/cut.md`、`package/skills/chief-of-staff/playbooks/start.md`、`package/skills/chief-of-staff/playbooks/verify.md`

- `wl-reviewer-rule` 当てたパッケージの `andon issue create` が、`review=on` を渡して `reviewer` を渡さない `--dry-run --json` で、`keys` に規則の値（プロジェクトの並び `project.json` の `chief_of_staff.reviewers` から担当と別ブランドを選んだ先頭。並びが無ければ Claude の担当は `codex-review`、Codex の担当は `claude-review`）を `reviewer=<値>` で入れ、候補に無い `reviewer` を渡すと候補を並べて断る。`andon issue show <id> --json` の `settings.reviewer` は、`reviewer` の無い課題で規則の値になる。当てたあとに dispatcher が起動したレビュアーの課題の `profile` が、元の課題の `reviewer` と同じ。使用量の上限で付け替えた（`launch` が `fallback`）レビュアーの課題は、キー `fallback` を持ち、`profile` が候補の順のうち止まったものを除いた先頭で、付け替えの起動は課題ごとに1回だけ（ADR-0070 受け入れ条件 3・5・7）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/create.go`、`internal/issue/leaves.go`、`internal/issue/issue.go`、`internal/ledger/ledger.go`、`internal/delegate/project.go`、`internal/dispatcher/loop.go`、`internal/dispatcher/fallback.go`、`process/states/reviewer.yaml`、`schema/project.schema.json`、`schema/issue-keys.schema.json`、`package/skills/chief-of-staff/playbooks/brief.md`、`package/skills/independent-review/`
  - 手で読む: プロジェクトの kanban の置き場とセルの repo の `project.json` の並びを渡して `andon issue create --dry-run` を打ち、レビュアーの課題ごとに元の課題の `reviewer` と突き合わせるので、読むだけの道は判定しない。手順は動かし方の「レビュアーを選ぶ規則を読む」。
- `wl-brief-map` 当てたパッケージの `andon issue create` に、検証の地図（`.claude/skills/verify-andon/features/README.md`）を origin の既定の branch に持つ repo を `--repo` で渡し、守ることが範囲を1つの置き場に絞った依頼書を `--brief <ファイル>` で渡すと、足した課題の依頼書（`brief.md`）が「検証の地図:」で始まる行を1つ持ち、その行は守ることが範囲を狭く書いていても地図に細かい機能を足すことは範囲の中と書く。地図を持たない repo と Chief Engineer の課題には足さず、行を既に持つ依頼書に2つ目を足さない。checkout が無い repo では、足した課題の依頼書に写す行を添えた理由の1行を出して、行を足さずに課題を足す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/create.go`、`package/skills/chief-of-staff/playbooks/brief.md`
  - 手で読む: セルの本物の repo の checkout（`ghq` の置き場）の地図の有無で結果が変わり、一時の kanban に課題を足して依頼書を読むので、読むだけの道は判定しない。手順は動かし方の「依頼書の検証の地図の行を読む」。
- `wl-brief-decisions` 当てたパッケージの `andon issue create` に、決定の記録の置き場（`docs/decisions/` のフォルダ）を origin の既定の branch に持つ repo を `--repo` で渡し、守ることが範囲を1つのファイルに絞った依頼書を `--brief <ファイル>` で渡すと、足した課題の依頼書（`brief.md`）が「決定の記録:」で始まる行を1つ持ち、その行は守ることが範囲を狭く書いていても、依頼書が直す所や書く形を指していても、決定を足すか変える差分に記録を足すことは範囲の中と書く。置き場を持たない repo・置き場と同じ名前のファイルしか無い repo・Chief Engineer の課題・repo の無い課題には足さず、行を既に持つ依頼書に2つ目を足さない。checkout が無い repo では、足した課題の依頼書に写す行を添えた理由の1行を出して、行を足さずに課題を足す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/create.go`、`package/skills/chief-of-staff/playbooks/brief.md`
  - 手で読む: セルの本物の repo の checkout（`ghq` の置き場）の置き場の有無で結果が変わり、一時の kanban に課題を足して依頼書を読むので、読むだけの道は判定しない。手順は動かし方の「依頼書の決定の記録の行を読む」。

- `wl-agy-review` 当てたあとに dispatcher が agy のレビュアー（`profile` が `agy-review`）を起動すると、`hc run` の前にレビュアーの作業フォルダ（`<kanban>/issues/<レビュアーの課題>`）が agy の設定の `trustedWorkspaces` に入り、`andon issue finish` で片付けると並びから消える。最初のメッセージは、agy の入力欄（行の頭の `>`）に残っていれば Enter だけで送られ、レビュアーが動き出す。`andon issue resume <レビュアーの課題>` で続きから起動し直すと、agy の記録（`~/.gemini/antigravity-cli/cache/last_conversations.json`）から作業フォルダで引いた会話の id が kanban の `session` と端末のラベル `session` に入り、`agy-review-resume` の template で前の会話の続きから動く。引けなければ理由を出して止まり、`hc run` を打たず kanban を変えない（ADR-0070 決めたこと 29）。`--fresh` で起動し直しても、同じフォルダが並びに在り、信頼の画面で止まらない。同じプロジェクトの Codex のレビュアーの起動と片付けは、agy の設定を書き換えない。template の起動行が決めた形（ADR-0070 決めたこと 27）でなければ、dispatcher は `hc run` を打たずにレビュアーの課題を `todo` に残し、理由を 1 行ログに出す（セルの本物で合わない行を置くとほかのレビュアーも止まるので、この分は Go の検査で見る）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/dispatcher/loop.go`、`internal/dispatcher/pickup.go`、`internal/issue/resume.go`、`internal/issue/finish.go`、`internal/ledger/ledger.go`、`internal/agy/agy.go`、`internal/agy/conversation.go`、`internal/launch/started.go`、`package/templates/agy-review.md`、`process/states/reviewer.yaml`
- `wl-stacked` 当てたあとに `andon issue start <id>` を積める `queued` の課題に打つと、前の課題の PR の head から branch を切り、`stacked_on`・`stacked_base` を Chief of Staff の端末で書いて `doing` にし、最初のメッセージに前の課題の branch の上に積んだことと `gh pr create --draft --base <前の課題の branch>` を足す。積めない課題（前の課題が `doing`・PR が open でない・origin の branch の先が gate の通した commit と違う）は理由1行で断り、worktree も branch もキーも残さない（ADR-0067 決めたこと 4・5・7）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/issue/start.go`、`internal/spawn/spawn.go`、`internal/waiting/stack.go`、`process/states/issue.yaml`、`package/skills/chief-of-staff/playbooks/start.md`、`package/skills/worker/`
- `wl-carry-pull` 当てたあと、取り込みの形の head（gate が `library/gate/<head>.seen` を控えた head）を gate が `fix` で返した課題で、担当が直しの commit より前に `git pull --ff-only` で branch の先を受け、push が断られず、直して push した次の head の祖先にその取り込みの head が在る（worker skill §7。ADR-0068 決めたこと 14）。見る道: 検証の担当だけ。
  - 見るファイル: `package/skills/worker/`
  - 手で読む: `git fetch` で clone に書き、担当のセッションの記録で command の順を読み分けるので、読むだけの道は判定しない。手順は動かし方の「取り込みのあとの直しを読む」。
- `wl-person-line` 当てたあと、オーナーが手元の画面で見ないと済んだと言えない試しの課題を担当が返すと、報告の `## Next` の `to: person` の行は、手順を写さずに手順の正を名指し、済んだかの確かめ（読むだけの command か「確かめは無し」）と、下準備が要ることと、それが要る変更の PR の URL を同じ行に持つ。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/worker/`

## 辿り着き方（利用者から）

- Chief of Staff が `andon issue create "<タイトル>" … <予約キー>…` で担当の課題を足し、`andon issue start <id>` を打つ。
- dispatcher がレビューの頼みを見てレビュアーを起動する（`role` が `reviewer`、`launch` が `start`。使用量の上限で別のプロファイルに起動し直すと `fallback`）。
- 起き直した担当を Chief of Staff が `andon issue resume <id>` で起動し直す（`launch` が `resume`。`--fresh` を付けると `fresh`）。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- 当てた時刻より後に、Chief of Staff か dispatcher が1つ以上の端末を起動している。無ければ終了コード 3（未確認）。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh worker-launch <検証する commit>` を打つ。セルの本物の `projects/*/kanban/issues/*/library/launches.jsonl` を読むだけで、何も起動しない。
- **記録を読む。** `wl-record` の行に、当てたあとの起動が1行ずつ（課題・役・`package.commit`・`package.drift`）出る。全部の `package.commit` が当てた commit で、`ok   wl-record` が見えれば動いた。
- **端末を読む。** `wl-terminal` の行に、動いている端末の `hc get` のラベルが出る。`ok   wl-terminal` が見えれば動いた。`note wl-terminal` が出れば、`hc get` が読めない端末があるか、どの端末も片付いていて未確認。
- **レビュアーの kanban を読む（`wl-review-start`）。** 検証の担当は自分でレビュアーを起動しない。当てたあとに dispatcher が起動したレビュアー（`wl-record` の行で `role` が `reviewer`、`launch` が `start` の課題）ごとに、`kanban show <レビュアーの課題> --json` と `jq -c 'select(.id == "<レビュアーの課題>" and .change.status == "doing")' <kanban>/log.jsonl` を読む。`log.jsonl` に `change.agent` が起動の記録の `terminal` と同じ行があり、`issue.yaml` の `worktree` が `<slug>-<元の課題>-r<回>` で終わり、`branch` が無く、`repo` が元の課題の `kanban show <元の課題> --json` の `repo` と同じなら動いた。worktree はレビュアーの起動の前に dispatcher が書くので、`--worktree` で渡した worktree から読んだことの証拠になるのは `repo` だけ（dispatcher の cwd が案件の repo の checkout でなければ、足した課題の `repo` は空で、`kanban start` が渡した worktree の checkout から埋める）。`status` が `todo` のまま残るか、`branch` がある（dispatcher の cwd の checkout の branch を書いた）か、`repo` が空か元の課題と違えば壊れ。当てたあとにレビュアーが起動していなければ未確認と書き、報告の `## Next` に「`Review: on` の課題のレビューが起動したあとで読み直す」と書く。
- **片付けたあとの端末を数える（`wl-finish-terminals`）。** 当てたあとに `andon issue finish` で片付いた課題（Chief of Staff の出力か dispatcher の端末のログ〈`hc read dispatcher`〉に片付けた行が出た課題）ごとに、`hc ls --all --json --label project=<slug> --label issue=<id>` を打つ。`terminals` が空の配列なら動いた。端末が残っていれば壊れ。当てたあとに片付けた課題が無ければ未確認と書き、報告の `## Next` に「試しの課題を片付けたあとで数え直す」と書く。
- **レビュアーの依頼書を読む。** `wl-review-brief` の行に、当てたあとに起動したレビュアーの課題ごとに、依頼書に `REVIEW.md` を読む指示があるかが出る。`ok   wl-review-brief` が見えれば動いた。当てたあとにレビュアーが起動していなければ `note wl-review-brief` が出て、この細かい機能は未確認（ほかの細かい機能の結果は、それぞれの行で読む）。報告の `## Next` に「`Review: on` の課題のレビューが起動したあとで打ち直す」と書く。
- **resume の最初のメッセージを読む（`wl-resume`）。** 同じ `drive.sh` の出力の `wl-resume` の行を読む。道は、当てたあとの `launch` が `resume` の起動ごとに最初のメッセージを読む。Claude Code の担当は、起動の記録の `session` のセッションの記録（`<CLAUDE_CONFIG_DIR>/projects/*/<session>.jsonl`）から、起動の `at` から同じ課題の次の起動か次に当てた時刻の前までの、最初のオーナーの印（`origin.kind` が `human`）の user の文を読む。貼った文の包みを外した文の頭か最後の段落の頭が `[resume] ` なら印つき（製品の `spawn.Marked` と振り返りの見分け方と同じ）。セッションの記録が読めないとき（Codex など）は、`hc read <address> --lines 5000` の画面の、その課題の「課題 `<slug>/<id>` の続き」の行が全部印つきかを参考に出すだけで、その起動は未確認にする。`ok   wl-resume` が見えれば動いた。`FAIL wl-resume` はセッションの記録の最初のメッセージに印が無いもので、壊れ。当てたあとの resume の起動が無いか、どれも確かめられなければ `note wl-resume` を出して終了コード 3（未確認）で終わる。その note は `wl-record` を確かめたことと、`wl-terminal` を確かめたか（`note wl-terminal` が出た回は未確認）を書き分ける。報告の `## Next` に「担当を `andon issue resume` で起動し直したあとで打ち直す」と書く。
- **最初の turn を読む（`wl-first-turn`）。** 検証の担当は自分で起動しない。当てたあとに Chief of Staff が起動した担当（`wl-record` に出た端末）のうち `role` が `worker`、`launch` が `start` のものを `hc read <address>` で読み、依頼書のパスの入った最初のメッセージのあとに turn が進んだことを確かめる。担当が課題に書いたことは kanban の履歴で読む。`jq -c 'select(.id == "<id>" and .by == "terminal:<address>" and .at >= "<起動の at>" and .change.status != "doing")' <kanban>/log.jsonl` に行（`report`・`ask`・`status: review` など）が1行以上あり、`<kanban>/issues/<id>/library/report.json` の `plan` が1件以上あれば、担当が skill に従って依頼書を読んで動いた。`plan` は worker skill の計画の写しで、Stop フック（`andon issue stop-check`）は報告を促すが `plan` は促さない。報告の行だけで `plan` が無ければ、skill が効いた証拠にならないので未確認と書く。`doing` の行は数えない（start が担当の端末の名前で打った行で、担当は `doing` を見て `kanban start` を打たない。worker skill §1 の 4）。1行も無ければ、まだ最初の報告の前なので未確認と書き、壊れに数えない。起動したばかりの端末が無ければ、報告の `## Next` に「試しの課題を1件起動する」と書く。
  - 検証の担当自身も、当てたあとに Chief of Staff が起動した担当にあたる（`wl-record` に自分の課題が出る）。ほかに起動した担当が無ければ、自分の端末を `hc read <自分の address>` で読む。依頼書のパスの入った最初のメッセージのあとに turn が進んだことと、最初のメッセージの起動の文が `/opt/andon/templates/<プロファイル>.md` の今の文と同じことを確かめる。見たのが自分の端末だということを `evidence` に書く。課題に書いた行は、自分の `andon issue report` の行で足りる（ふだんの手順で報告を書いてから確かめる）。証拠を作るために `kanban start` を打たない。

- **起動の出力を読む（`wl-next`）。** 検証の担当は自分で起動しない。当てたあとに Chief of Staff が `andon issue start` を打った画面を、Chief of Staff の端末（kanban の `config.yaml` の `chief_of_staff`）の `hc read <address>` で読む。`andon issue: <id> を <address>（…）で起動した。` の行のすぐ後に `andon issue: 次: 報告と問いは dispatcher が届ける（止まれば dispatcher が1回起動し直す）。流れは andon issue trace <id> --project <slug> で見る` の行があり、その次が最後の `andon issue: 出た場所 …` の行なら動いた。
  - 検証の担当自身の起動も、当てたあとに Chief of Staff が打った `andon issue start` にあたる。画面から流れて読めなければ未確認と書き、報告の `## Next` に「次に担当を起動したとき、出力の最後の3行を検証の課題に写す」と書く。
  - `andon design start` を当てたあとに Chief of Staff が打っていれば、同じ画面で `andon design start: 次: … 流れは andon issue trace <id> --project <slug> で見る` の行が最後の `出た場所` の行の手前にあるかを読む。打っていなければ未確認と書く。
  - 起動の行（`… で起動した。cwd <dir> branch <branch>`）を読めたら、`kanban show <id> --json` の `branch` と `worktree` が、その行の `branch` と `cwd` と同じかも読む。repo の無い課題は、起動の行に `branch` が無く、kanban の `log.jsonl` のその課題の最初の `doing` の行（`andon issue start` が打った `kanban start`）の `change` に `branch` が無ければ動いた。その行に `branch` があれば FAIL と書く。後の `doing` の行は担当が自分で打った `kanban start` で、セルの repo の `branch` が書かれるので読まない。最初の `doing` の行の時刻が当てた時刻より前なら当てる前の起動で、起動の出力に `kanban start <id> に失敗` の行があれば最初の `doing` の行も担当が打ったものなので、どちらも未確認と書く。`log.jsonl` が読めないか、その課題の `doing` の行が無ければ未確認と書く。repo のある課題で違えば FAIL と書く。
  - `andon open` は、オーナーが手元の端末で打つ。当てたあとにオーナーが開き直していれば、報告の `acceptance[]` に `manual` と書き、`evidence` に「`andon open` の出力の最後の2行が `andon open: 次: … andon waiting list --project <slug> で出す` と `andon open: 出た場所 …`」と見る場所を書く。開き直していなければ未確認と書く。
  - `andon issue resume` は dispatcher が打ち、出力を捨てるので画面に出ない。Chief of Staff は自分では打たない。画面で確かめられないので未確認と書き、`tests/andon-issue.sh` の resume の段（最後の行が次の1手）を証拠の代わりにしない。報告の `## Next` に「オーナーの go で `andon issue resume --fresh` を打ったとき、出力の最後の行を検証の課題に写す」と書く。

- **Chief of Staff のセッションを読む（`wl-cos-session`）。** 検証の担当は Chief of Staff を起動しない。同じ `drive.sh` の出力の `wl-cos-session` の行を読む。道は、当てたあとの各プロジェクトの `projects/<slug>/kanban/chief-of-staff/launches.jsonl` の行のうち、`command` が端末のラベル `session` を読む形（`s=$(andon issue session); ` で始まり ` ${s:+--session-id "$s"}` で終わる）のものについて、`session` が UUID の形で、`terminal` の端末が動いていればラベル `session` が同じで、`<CLAUDE_CONFIG_DIR>/projects/*/<session>.jsonl` が 1 つあることを見る。`ok   wl-cos-session` が見えれば動いた。そういう起動が無いか、どの端末も片付いているか、読めない端末があれば `note wl-cos-session` が出て未確認になる（道の終了コードは変えない）。そのときは報告の `## Next` に「オーナーが `andon open` で Chief of Staff を起動し直したあとで wl-cos-session を打ち直す」と書く。

- **wiki の目録を読む（`wl-wiki`）。** まず `/workspace/wiki/index.md` の Entities と Topics の節に `- ` で始まる行があるかを見る（`sed -n '/^## Entities$/,/^## Sources$/p' /workspace/wiki/index.md | grep -c '^- '`）。0 なら、担当の最初のメッセージに行が付かないのが正しいので、`wl-wiki` は未確認と書く。1 以上なら、`wl-first-turn` と同じく当てたあとに Chief of Staff が起動した対話の Claude Code の担当（プロファイル `claude`・`claude-medium`。`role` が `worker`、`launch` が `start`）を `hc read <address>` で読み、次の3つを確かめる。
  1. 最初のメッセージの依頼書の行の後ろに「セルの wiki の目録 `/workspace/wiki/index.md` の Entities と Topics の節を読み、課題に当たるページがあれば読む。」の1行がある。
  2. 担当が `/workspace/wiki/index.md` を読んだ。担当のセッションの記録（`issue.yaml` の `session` の id の `<CLAUDE_CONFIG_DIR>/projects/*/<session>.jsonl`）に、`wiki/index.md` を読む道具の呼び出しと、その結果（中身）がある。
  3. その読みで、確認を求める画面が出ていない。記録の結果が中身で、拒まれた・許可を待った跡が無く、画面に許可を問う枠が残っていない。
  見た担当の許可モードを `evidence` に書く。確認を求めるかは許可モードで変わるので、どの許可モードで確認を求められなかったかを残す。許可モードは同じセッションの記録の `permissionMode` で読み（`grep -o '"permissionMode":"[^"]*"' <その記録> | sort | uniq -c`）、途中で変わっていれば、目録を読んだ呼び出しより前の行のうち一番近い `permissionMode` の値を書く。
  確認を求められたら壊れとして `fail` に書き、報告の `## Next` に「ADR-0061 決めたこと 12 の `--add-dir` を足さない判断を見直す」と書く（受け入れ条件 12）。レビュアーの最初のメッセージにこの行が無いことは `go test ./internal/dispatcher/` が見ているので、画面では見ない。
  - 検証の担当自身の最初のメッセージにも、条件を満たせばこの行がある。ほかに起動した担当が無ければ、自分の端末と自分のセッションの記録で確かめ、見たのが自分だと `evidence` に書く。

- **指針の行を読む（`wl-guide`）。** まず `/workspace/AGENTS.worker.md` があるかを見る（`test -f /workspace/AGENTS.worker.md`）。無ければ、どの役の最初のメッセージにも行が付かないのが正しいので、`wl-guide` は未確認と書く。あれば、当てたあとの起動（`wl-record` に出たもの）のうち、`launch` が `start`・`fresh`・`fallback` のものだけの最初のメッセージを、`wl-wiki` と同じくセッションの記録（`issue.yaml` の `session` の id の `<CLAUDE_CONFIG_DIR>/projects/*/<session>.jsonl`）か `hc read <address>` で読む。`launch` が `resume` の起動は、最初のメッセージが `[resume]` の続きの文で依頼書の行も持たないので見ない。次を確かめる。
  1. `role` が `worker` か `reviewer` の起動は、依頼書の行の後ろに「オーナーの指針 `/workspace/AGENTS.worker.md` も読む。」の1行がある。
  2. `role` が `chief-engineer` の起動は、その行が無い。変えた道を通ったと言えるのは、Chief of Staff が `andon issue start` で起動した Chief Engineer の課題だけ（Chief of Staff の端末の `hc read <address>` に、その課題の `andon issue: <id> を <address>（…）で起動した。` の行があるもの）。起動の記録は `andon design start` の起動と同じ形（`role` が `chief-engineer`、`launch` が `start`）で見分けられないので、画面の行で見分ける。`andon design start` と `andon issue resume --fresh` の Chief Engineer は前から行を付けない道なので、行が無くても確かめたことにしない。`andon issue start` で起動した Chief Engineer が無ければ、この項は未確認と書く。
  3. dispatcher が送り直した最初のメッセージ（dispatcher の端末のログ〈`hc read dispatcher`〉の「<課題> の担当 <address> に最初のメッセージを送った（起動したときに届かなかった分）」の行）を、課題の profile で役に分け、その課題の端末の画面の `[dispatcher]` で始まる文が、同じ役の 1・2 と同じ行の有無を持つかを見る。変えた道を通ったと言えるのは、profile が `chief-engineer` の課題への送り直しだけ。担当とレビュアーへの送り直しは前と同じ道なので、合っていても確かめたことにしない。Chief Engineer への送り直しが無ければ、この項は未確認と書く（役ごとの行の有無が起動と同じことは `go test ./internal/dispatcher/` が見ている）。
  1 か 2 か 3 に合わない起動があれば、壊れとして `fail` に書く。2 と 3 が両方とも未確認なら、`wl-guide` は未確認と書き、報告の `## Next` に「`AGENTS.worker.md` があるセルで、Chief Engineer の課題を `andon issue start` で起動したか、dispatcher が Chief Engineer に最初のメッセージを送り直したあとで打ち直す」と書く。

- **反論の段の渡すものを読む（`wl-rebuttal`）。** 当てたあとに Chief of Staff が起動した Claude Code の担当（`role` が `worker`、`launch` が `start`）のうち、`<kanban>/issues/<id>/report.md` に `反論: サブエージェントで` で始まる行があり、PR の repo に `REVIEW.md` があるものを選ぶ。その担当のセッションの記録（`issue.yaml` の `session` の id の `<CLAUDE_CONFIG_DIR>/projects/*/<session>.jsonl`）で、サブエージェントを起動する道具の呼び出し（`name` が `Agent`）を、頼みの文ごと全部並べる。`andon issue review-request` の位置で区切らない（文字列に名前が出るだけの Bash・断られた試し打ち・PR を出したあとに通す反論の段があり、区切ると反論の段の呼び出しを見逃す）。

  ```
  bash -euo pipefail -s <セッションの記録> <<'SH'
  jq -c 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and .name == "Agent") | {n: input_line_number, id, review: ((.input.prompt // "") | test("REVIEW\\.md")), prompt: (.input.prompt // "")}' "$1"
  SH
  ```

  終了コードが 0 でなければ、その担当は未確認と書く。記録が無いか、空か、読めなければ未確認と書く（空の記録を、呼び出しが無いと読まない）。記録に行があるのに出力が空（Agent の呼び出しが1つも無い）なら、下の「どれも差分を渡していない」と同じに読む（`andon issue resume --fresh` で起動し直すと `session` が新しいセッションに替わり、反論の段の呼び出しは前のセッションの記録にある）。出た呼び出しの `prompt` を読み、反論の段の呼び出しを中身で見分ける。反論の段の呼び出しは、差分（差分の本文・差分を出す command・比べる commit の範囲）を渡し、その誤りや疑いを返すよう頼むものである。頼みの言葉と言語は問わない（worker skill §4 の「この差分を壊せ」のほか、言い換えや英語の頼み・「この差分をレビューして問題を返して」のような弱い頼みも同じに数え、下の3つで読む）。差分を渡さない呼び出し（調べもの・ファイルの探しもの）は数えない。反論の段の呼び出しごとに、同じ `prompt` で次の3つを中身で読む。
  1. `REVIEW.md` のパス: `review` が `true`。
  2. 項目の指示: `REVIEW.md` を読むだけでなく、その項目ごとにも差分を壊すよう頼む文がある（「`REVIEW.md` の項目でも壊せ」「also attack it with each item of REVIEW.md」など。言い方は問わない）。
  3. 観点: worker skill §4 の7つの観点（包む呼び出し元・並行の実行・無い空読めない入力・片方だけ欠ける入力・たどる循環・足した検査の素通り・確かめてから使う間の差し替え）を、どれも中身で名指している。観点の名前の字面は問わず、言い換えや英語（wrapping callers・concurrent runs・missing or unreadable input・TOCTOU など）も同じに数える。
  反論の段の呼び出しが1つ以上あり、どれも3つを満たせば動いた。どれかに1つでも欠けがあれば、ほかの Agent の呼び出しに `REVIEW.md` があっても、壊れとして `fail` に書く。字面が違うだけ（英語の頼み・観点の言い換え）を壊れと読まない。出た呼び出しのどれも差分を渡していなければ、報告の `反論: サブエージェントで` と食い違うので壊れとして `fail` に書く。ただし、記録の最初のメッセージに「前の担当の会話は続けられなかった」がある（`andon issue resume --fresh` で起動し直した）担当は、反論の段が前のセッションにありうるので未確認と書く。`evidence` には、反論の段と読んだ呼び出しの `n` と `id` と、3つを読んだ `prompt` の文を写す（読んだ判断を後から確かめられるように）。Codex などで `反論: 自分で` の行の担当は、その行に「`REVIEW.md` の項目から L 件」があれば動いた（項目を当てた数が報告に残る）。無ければ壊れとして `fail` に書く。
  - 検証の道の疑い: 同じ担当のセッションの記録で、反論の段の呼び出しの結果に、`REVIEW.md` の検証の道の項目（Andon の repo では項目 10。当てたあとの検証の道・地図・細かい機能の段が変えた振る舞いを通らない、という疑い）から出た疑いがあるかを見る。結果は、反論役を前で起動したならその Agent の `tool_use_id` の `tool_result` にある。裏で起動したなら `tool_result` は起動の知らせだけなので、その中の `agentId: <id>` を引き（`jq -r 'select(.type=="user") | .message.content[]? | select(.type=="tool_result" and .tool_use_id=="<Agent の id>") | (.content|tostring) | capture("agentId: (?<a>[0-9a-f]+)").a'`）、同じ記録の `queue-operation` の `remove` の行のうち、content が `<agent-message from="<id>">` で始まるものの本文を読む（`jq -r 'select(.type=="queue-operation" and .operation=="remove" and ((.content//"")|startswith("<agent-message from=\"<id>\">"))) | .content'`）。どちらにも結果が無ければ、その担当は未確認と書く（疑いが無いとは読まない）。結果を読めて検証の道の疑いが無い担当は、この見方の対象にしない。対象の担当が1人もいなければ、この見方は未確認と書き、報告の `## Next` に「反論役が検証の道の疑いを出した担当が1回目のレビューを頼んだあとで打ち直す」と書く。あれば、`反論:` の行に「検証の道の疑いは、地図に足した J 件（…）と、足さずにトレードオフに書いた G 件」があるかを見て、無ければ捨てない決まりに反したので壊れとして `fail` に書く（既にある細かい機能が通していて捨てた疑いだけなら、J と G が 0 の行がある）。J が 1 以上なら、行の括弧に疑いごとの細かい機能の名前が J 個あり、名前ごとに、PR の差分（`gh pr diff <PR>`）がその細かい機能の行か動かし方の手順か段（その repo の地図の置き場の下。Andon の repo では `.claude/skills/verify-andon/`）を変え、変えた中身が反論役の返した疑いの振る舞いを打つか、その見える証拠を挙げることを読む。地図の置き場の下が変わっていても、疑いと別の細かい機能だけなら合わない。G が 1 以上なら PR の本文の「トレードオフ」（`Tradeoffs`）の節に検証の道を足さない理由があり、`反論:` の行の G の括弧に疑いごとの作れない理由が G 個あることを見る。理由ごとに、その振る舞いの入力をセルの本物でも偽の command でも作れないこと（作り直しでしか届かない変更など）を言っているかを読み、PR の head の地図（Andon の repo では `.claude/skills/verify-andon/features/`）に同じ種類の細かい機能（同じ種類の入力を作る段か、同じ種類の記録や画面を読む手順）が無いかを探す。同じ種類の細かい機能が地図にあれば、理由の中身によらず、足せる道をトレードオフに回したので壊れとして `fail` に書く。既にある細かい機能がその入力をまだ作らないこと（記録を1件しか作らないのに2件の記録が要る分岐・1つの読み手しか打たないのにほかの読み手に足した分岐・文の配りしか見ないのに案内の振る舞いを足した分岐）は、段か手順を広げれば作れるので、先例との違いとして書いてあっても通さない。その担当が細かい機能を広げて足したなら、上の J の見方で読む。同じ種類の細かい機能が地図に無くても、理由が本物のエージェントの起動が要ること・依頼書の範囲が狭いことだけなら、同じく `fail` に書く。全部合えば動いた。
  - 足した分岐の道: 同じ担当の報告の `検証の道:` の分岐の行のうち、道に細かい機能の名前を書いた行ごとに、PR の head でその細かい機能の段（`scripts/journeys/` の下）か動かし方の手順を読み、その分岐の入力を作るか（記録や画面を読む細かい機能なら、その分岐の見える証拠を挙げるか）を見る。同じ機能の別の分岐の入力しか作らない（いちばん新しい記録で決める分岐なのに記録を1つしか作らない・複数の読み手に足した分岐なのに1つの読み手だけを打つ・案内の文を足した分岐なのに文の配りだけを見る）なら、名前だけで道にしたので壊れとして `fail` に書く。あわせて、担当のセッションの記録で、最初の `andon issue review-request` より前に、その細かい機能の段か手順のファイルを読んだ呼び出し（Read・Grep か、そのパスかその細かい機能の名前を含む Bash）があるかを見る。無い名前があれば、読まずに名指したので壊れとして `fail` に書く。ただし、セッションの記録の最初のメッセージに「前の担当の会話は続けられなかった」がある（`andon issue resume --fresh` で起動し直した）担当は、1回目の頼みが前のセッションにあり、この記録の最初の頼みが1回目とは限らないので、この読みは未確認と書く。分岐の行が細かい機能を1つも名指さなければ、この見方は未確認と書く。合わなければ壊れとして `fail` に書く。
  - 変種と捨てた疑い: 同じ担当の `反論:` の行に「直した疑いの変種は V 件当て（…）、うち落ちて直した U 件」と「捨てた K 件（…）」があるかを見る。当てたあとの担当の行に無ければ、件数だけの前の形なので壊れとして `fail` に書く。M（直した疑い）も K（捨てた疑い）も 0 なら、足した手順を通っていないので、この見方は未確認と書く（行の形が合うだけで動いたにしない）。報告の `## Next` に「反論の段で疑いを直すか捨てた担当が出たあとで打ち直す」と書く。
    - 変種: V が 1 以上なら、括弧に変種ごとの検査の名前が V 個あり、名前ごとに PR の差分（`gh pr diff <PR>`）がその検査を足すか変えることを読む（通った変種の検査も残すので、U が 0 でも名前は差分にある）。名前が V 個に足りないか、差分に無い名前があれば壊れとして `fail` に書く。M が 1 以上で V が 0 なら、反論の段の呼び出しの結果にある直した疑いの入力を読み、同じ関数か同じ照合を通る別の形の入力（読めない入力に対する探索できない入力、見出しの照合に対するコードフェンスの中の行、件数の照合に対する件数だけ合う別の中身など）が書けるなら、変種を当てなかったので壊れとして `fail` に書く。
    - 捨てた疑い: K が 1 以上なら、括弧に捨てた疑いごとの名前か理由が K 個あるかを見る。検査の名前は、PR の差分にその検査があり、反論役の返した起きる条件の入力を使うことを読む。理由は、反論役の返した起きる条件がセルで作れない入力（セルに無い権限や外のサービスが要るなど）か、入力と結果で書けない読んで決まる疑い（文書の読み手・設計との食い違い・決定の記録の有無など）であることを読む。細かい機能の名前は、検証の道の疑いを地図で確かめて捨てたものとして上の見方で読む。反論役が具体的な入力と結果を返したのに、検査が無く理由だけで捨てた疑いがあれば、壊れとして `fail` に書く。
  - 確かめてから使う間の差し替え: 同じ担当について次の4つを読む。どれかが壊れなら `fail` に書き、壊れが無くても1つでも未確認が残れば、この見方は未確認と書く。
    - 頼み方: 上の読む段で反論の段と読んだ呼び出しごとに、`prompt` が観点 7（確かめてから使う間の差し替え）を中身で名指しているかを読む。名前の字面は問わず、パスか PID を確かめた後から使う前までに外から差し替える順を壊させる文（「symlink への差し替え」「PID の使い回し」「TOCTOU」「check-then-use race」など）があれば名指したと読む。観点は差分に依らず7つとも名指すので、どの担当でも見る。読む段が 0 でなく終わったか、出力が空か、反論の段と読める呼び出しが無ければ未確認と書く。観点 7 を名指さない呼び出しがあれば壊れ。
    - 1回目の直し: 反論の段の呼び出しの結果（読み方は上の「検証の道の疑い」と同じ。どこにも結果が無ければ未確認）に、パスか PID を確かめた後から使う前までに差し替える順の疑いがあり、`反論:` の行でそれを直したと数えた担当を対象にする。読む差分は最後の PR の差分でなく、1回目のレビューを頼んだ commit までの差分である（後の回で直した形を読むと、確かめ直しで頼んだ担当を動いたと読む）。commit は1回目のレビュアーの課題（`<id>-r1`）の `library/findings.json` の `commit` で、課題の worktree か repo で `git fetch origin main <commit>` のあと `git diff "$(git merge-base origin/main <commit>)" <commit>` で読む（main を取り直さずに古い `origin/main` で分かれ目を取ると、PR の外の main の変更まで差分に入る）。findings.json が無いか読めない、fetch か diff が 0 でなく終わる、出力が空なら未確認と書く。直しが、先に持ってから照らす形（途中のフォルダも1段ずつ前の段の fd から `O_NOFOLLOW` で開いて照らし、最後の fd を使う・pidfd を先に開いてから照らし、その pidfd に信号を送る）なら動いた。確かめ直し（もう一度 `Lstat` する・起動時刻を読み直す）を足しただけか、照らしてから持つ形（照らしたあとに pidfd を開く・途中のフォルダを含むパスを一度に開く）なら壊れ。
    - 捨てた疑い: 同じ疑いを `反論:` の行の捨てた K 件に数えた担当は、括弧の理由が持ったまま使う手がその OS に無いことで、PR の本文の「トレードオフ」（`Tradeoffs`）の節に残る順と理由があるかを読む（`gh pr view <PR> -R <owner>/<repo> --json body`。0 でなく終わるか本文が空なら未確認）。理由が、順を作れない・競合は起きにくいなど OS の手の有無でないなら壊れ。言語に直の手が無いこと（bash から pidfd を開けない）だけなら、手を持つ道具を通せるので壊れ。
    - 2回目からの直し: レビュアーの課題（`<id>-r1`・`<id>-r2` …）の報告に、確かめた後から使う前までに差し替える順の指摘（symlink への差し替え・PID の使い回し）がある担当を対象にする。次の回のレビュアーの課題の報告が、同じファイルの同じ確かめと使うの組を、別の順（確かめ直しの後から使う前まで・照らしてから持つまで）で major として返していれば、確かめ直しか照らしてから持つ形で頼み直したので壊れ。次の回のレビュアーの課題が無いか、報告が読めなければ未確認と書く（最後の回のあとの直しは、この見方では読めない）。
    - 1回目の直し・捨てた疑い・2回目からの直しの対象の担当が1人もいなければ、それらは未確認と書き、報告の `## Next` に「パスか PID を確かめてから使う差分の担当が1回目のレビューを頼んだあとで打ち直す」と書く。
  - そうした担当が無い（反論の段がまだ走っていない・`REVIEW.md` の無い repo）なら未確認と書き、報告の `## Next` に「`Review: on` か差分がレベル B・C の課題の担当が1回目のレビューを頼んだあとで打ち直す」と書く。
- **反論役の結果を待ったかを読む（`wl-rebuttal-wait`）。** `wl-rebuttal` と同じに、当てたあとに Chief of Staff が起動した Claude Code の担当のうち、報告に `反論: サブエージェントで` で始まる行があるものを選び、そのセッションの記録を読む。行の番号で、次の3つを並べる。
  - 反論の段の呼び出し: `wl-rebuttal` の読む段を打ち、頼みの中身で反論の段と読んだ呼び出し（見分け方は `wl-rebuttal` と同じで、頼みの字面と言語は問わない）の `n` と `id`。読む段が 0 でなく終わったか、出力が空か、反論の段と読める呼び出しが無ければ、その担当は未確認と書く。
  - 結果が届いた行: サブエージェントは裏で起動され、結果は `attachment` の `queued_command` の `<task-notification>` で届く。`jq -c 'select(.type == "attachment" and .attachment.type == "queued_command" and ((.attachment.prompt // "") | test("<status>completed</status>"))) | {n: input_line_number, id: (.attachment.prompt | capture("<tool-use-id>(?<id>[^<]+)</tool-use-id>").id)}'` の `id` が呼び出しの `id` と同じ行。結果がその場で返る記録なら、同じ `id` の `tool_result` の行。
  - 待つ間にしてはいけない呼び出し: `jq -c 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and ((.name == "Bash" and ((.input.command // "") | test("gh pr create|git push|andon issue review-request"))) or (.name | test("^(Edit|MultiEdit|Write|NotebookEdit)$")))) | {n: input_line_number, name, cmd: ((.input.command // .input.file_path // "") | .[0:120])}'`
  - 反論の段の呼び出しごとに、呼び出しの行から結果が届いた行までの間に、3つ目の呼び出しがあれば壊れとして `fail` に書く（`cmd` を読み、文字列の中に名前が出るだけの呼び出しは除く）。結果が届いた行が無い呼び出しも `fail` に書く。全部の呼び出しで間に無ければ動いた。Bash の中の書き込み（`sed -i`・リダイレクト）は拾わないので、動いたと書くときに「Edit・MultiEdit・Write・NotebookEdit で見た」と添える。
  - そうした担当が無ければ、`wl-rebuttal` と同じに未確認と書き、同じ `## Next` の行を書く。
- **反論役に手作業の手順を壊させたかを読む（`wl-rebuttal-manual`）。** `wl-rebuttal` と同じに、当てたあとに Chief of Staff が起動した Claude Code の担当のうち、報告に `反論: サブエージェントで` で始まる行があり、PR を出したものを選ぶ。
  - 手作業の手順を変えた PR か: 担当ごとに `d=$(mktemp -d)` で一時の置き場を作り、`gh pr diff <PR> -R <owner>/<repo> > "$d/pr.diff"` を打つ（`<owner>/<repo>` は `issue.yaml` の `repo`）。終了コードが 0 でないか、ファイルが空なら、その担当は未確認と書く（対象でないとは読まない）。手元の checkout でなく GitHub の PR の差分を読むので、checkout の古さで結果は変わらない。差分が `.claude/skills/verify-andon/features/` の下で、見る道が「Chief of Staff が試しの課題を起動し、検証の担当が画面を読む」か「オーナーが見る」の細かい機能の行か、その動かし方の手順か、`手で読む:` の行が指す手順を変えていれば対象にする。
  - 頼み方: その担当のセッションの記録（`issue.yaml` の `session` の id の `<CLAUDE_CONFIG_DIR>/projects/*/<session>.jsonl`）が無いか読めなければ未確認と書く。`wl-rebuttal` の読む段を打ち、頼みの中身で反論の段と読んだ呼び出し（見分け方は `wl-rebuttal` と同じ）ごとに、`prompt` が手作業の手順の段ごとを4つの入力でも壊させているかを中身で読む。4つは、command が 0 以外で終わる、出力が空、欠けた記録（読む記録が検証する期間の一部しか無い）、古い checkout（手元の checkout が `origin/main` より古い）である。言い方と言語は問わない（「non-zero exit」「empty output」「partial logs」「stale checkout」なども同じに数える）。手作業の手順に向けた文だけを数え、7つの観点の「空」「欠ける」や、渡すものの `origin/main` は数えない。読む段が 0 でなく終わったら未確認と書く。報告に `反論: サブエージェントで` があるのに反論の段と読める呼び出しが1つも無ければ、対象から外さずに未確認と書く（`andon issue resume --fresh` で起動し直すと `session` が新しいセッションに替わり、反論の段の呼び出しは前のセッションの記録にある）。どれかの呼び出しで4つのどれかが無ければ、壊れとして `fail` に書く。
  - 残し方: 同じ担当の `反論:` の行に「手作業の手順の疑いは、打って確かめた H 件（…）、うち直した F 件」と、入力ごとに打った結果（読めない入力・欠けた記録・古い checkout の3つ）があるかを見る。どちらかが無いか、3つの入力のどれかの結果が無ければ、壊れとして `fail` に書く。反論の段の呼び出しの結果（その Agent の `id` の `tool_result`。裏で起動したなら `tool_result` と `<task-notification>` の `<result>` は届け先の案内だけなので、`wl-rebuttal` の「検証の道の疑い」と同じに `agentId` を引き、`<agent-message from="<id>">` の本文。どれにも結果が無ければ、その担当は未確認と書く）を読み、手作業の手順の疑いの数を数える。H がその数より少なければ、疑いを打たずに捨てたので壊れとして `fail` に書く。入力ごとの証拠は、反論の段の結果が届いた行から `andon issue review-request` までの Bash の呼び出しで、入力の種類ごとに別々に見る。読めない入力は `PATH=` を頭に付けた呼び出し、欠けた記録は記録を消すか移した一時の置き場（`mktemp` のあとの `rm`・`mv`・`truncate`）での呼び出し、古い checkout は `git worktree add` で切った古い commit の木での呼び出しである。同じ種類の呼び出しが何回あっても、ほかの入力の証拠には数えない。結果を書いたのに対応する呼び出しが記録に無い入力は、その入力を未確認と書く。読まない理由を書いた入力は、PR の差分の手順がその入力（command の出力・記録・checkout）を本当に読まないことを読む。読むなら壊れとして `fail` に書く。3つの入力がどれも、対応する呼び出しがあるか読まない理由が合うときだけ動いた。1つでも未確認が残れば、細かい機能は動いたと書かず未確認と書く。F が 1 以上なら PR の差分がその手順を変えていることも読む。
  - 対象の担当が無ければ未確認と書き、報告の `## Next` に「検証の地図の手作業の手順を変えた課題の担当が1回目のレビューを頼んだあとで打ち直す」と書く。
- **報告の Next を読む（`wl-next-tidy`）。** 次の順に読む。
  - 当たっているか: `grep -c -F 'Chief of Staff がするので書かない>' /opt/andon/skills/worker/SKILL.md` を打つ。終了コード 0 で出力が `1` のときだけ先へ進む。終了コード 1（出力が `0`）なら、セルにまだ当たっていないので未確認と書く。ほかの終了コードなら、読めなかったので未確認と書く。読むのは当てたパッケージで、手元の checkout は読まないので、checkout が古くても結果は変わらない。
  - 対象の担当: `wl-record` の行に出た起動のうち、`role` が `worker`、`launch` が `start` のものを選ぶ。課題・起動の `at`・`terminal` は、その課題の `library/launches.jsonl` の同じ起動の行で読む。`d=$(mktemp -d)` のあと、起動ごとに `jq -c --arg id <課題> --arg by terminal:<terminal> --arg at <起動の at> 'select(.id == $id and .by == $by and .at >= $at and .change.report == "write")' <kanban>/log.jsonl >"$d/<課題>.log"` を打つ。終了コードが 0 でなければ、履歴を読めなかったので、その担当は未確認と書く。出力が空なら、その担当は起動のあとにまだ報告を書いていないので、対象にしない。`report.json` と `report.md` は書き直すたびに置き換わるので、読めるのは最後の報告だけである。出力が2行以上（報告を書き直した）の担当は、`evidence` に「N 回の報告のうち最後の報告だけを読んだ」と書き、前の報告に片付けの行が無かったとは書かない。
  - 報告を読む: 対象の担当ごとに、`jq -r '(.next // [])[] | .text' <kanban>/issues/<課題>/library/report.json >"$d/<課題>.json.txt"` と `sed -n '/^## Next$/,/^## /p' <kanban>/issues/<課題>/report.md >"$d/<課題>.md.txt"` を打つ。どちらかの終了コードが 0 でなければ（ファイルが無い・壊れている・読めない）、その担当は未確認と書く。`$d/<課題>.md.txt` が空なら、`report.md` に `## Next` の見出しが無いので、Markdown の側は読めなかったとして未確認と書く。空の出力を「片付けの行が無い」とは読まない。
  - 判定: 2 つのファイルを `grep -niE '片付|片づ|後始末|finish|kanban done|worktree' "$d/<課題>.json.txt" "$d/<課題>.md.txt"` で探す。語を広く取るのは、片付けの頼みが「PR #N がマージされたら A-xxxx を片付ける」「kanban done で片付ける」「後始末」など、command を書かない形でも書かれてきたためである。終了コード 1（当たらない）なら、その担当は片付けを頼んでいない。終了コード 0 なら当たった行を全部読み、その課題かほかの課題のマージ後の片付け（`andon issue finish`・`kanban done`・worktree や branch を消すこと）を頼む行が1つでもあれば、壊れとして `fail` に書く。「片付いていない課題」のように片付けを頼まない行は数えない。依頼書が `andon issue finish` の振る舞いそのものを直す課題で、行が直しの中身を言うだけなら壊れに数えない。ほかの終了コードなら読めなかったので、その担当は未確認と書く。
  - まとめ: 対象の担当が1人以上いて、どの担当も未確認でなく、片付けを頼んでいなければ動いた。1人でも未確認が残れば、動いたと書かず未確認と書く。対象の担当が無ければ未確認と書き、報告の `## Next` に「当てたあとに起動した担当が報告を書いたあとで打ち直す」と書く。

- **道具を読む（`wl-tools`）。** 案件の repo の根に `mise.toml` がある課題で、当てたあとに Chief of Staff が起動した担当（`wl-record` に出た端末）か、dispatcher が起動したそのレビュアーの端末か、Chief of Staff が `andon design start "<タイトル>"` で起動した Chief Engineer の端末（worktree は案件の repo の Chief Engineer の worktree）で、次の3つを打ってもらうか、検証の担当が自分の端末で打つ。
  1. `printenv MISE_SYSTEM_CONFIG_FILE` が、その課題の kanban の `worktree` の根の `mise.toml` を指す（レビュアーは cwd が `issues/<課題>/` でも、PR の head の worktree を指す）。
  2. worktree の中の `go version` と、`cd "$(mktemp -d)" && go version` の両方が、`mise.toml` の go のバージョンを出す。
  3. 起動を打った Chief of Staff の出力か dispatcher の端末のログ（`hc read dispatcher`）に `mise install` の失敗の警告が無い。道具が消えたあとの最初の起動なら「道具を入れた」の1行がある。
  見たのが自分の端末なら、そう `evidence` に書く。
  道具がもう入っているセルでは、1 と 2 は入れる手を通らなくても ok になる。入れる手（「道具を入れた」の1行と、入れられないときの警告）を通すには、試しの課題の branch の `mise.toml` に、セルにまだ入っていない小さな道具のバージョンを足してから起動してもらい、起動を打った Chief of Staff の出力か dispatcher の端末のログに「道具を入れた」の1行が出ることを見る。dispatcher が `andon issue resume` で起動し直した回の行は、dispatcher の端末のログに「<課題> の resume: 」を頭に付けて出る。行が無ければ、入れる手は未確認と書き、1 と 2 だけを ok にする。

- **コネクタを読まないかを読む（`wl-connectors`）。** 当てたあとに Chief of Staff が起動した Claude Code の担当（`wl-record` に出た端末）か、dispatcher が起動した Claude Code のレビュアーか、当てたあとに `andon open` で起動し直した Chief of Staff か、`andon design start "<タイトル>"` で起動した Chief Engineer の端末で、次の2つを打ってもらうか、検証の担当が自分の端末（検証の担当も当てたあとに起動した担当）で見る。
  1. `printenv ENABLE_CLAUDEAI_MCP_SERVERS` が `false` を出す。
  2. 役の道具の一覧（最初の要求に入る道具と、ToolSearch で引ける道具の名前の一覧の両方）に、`mcp__claude_ai_` で始まる道具が無い。
  見たのが自分の端末なら、そう `evidence` に書く。当てる前に起動した端末（起動の記録の `package.commit` が当てた commit でないもの）は古いテンプレートで起動しているので、見る先にしない。セルの claude.ai のアカウントにコネクタが1つもつながっていなければ、2 は外れなくても ok になるので、1 だけを ok にして 2 は未確認と書く。セルの repo の `templates.local/` に Claude Code のプロファイルがあれば、boot が生成した写し（`~/.config/herdr-core/templates/<名前>.md` と `<名前>-resume.md`）の `command:` の行に `ENABLE_CLAUDEAI_MCP_SERVERS=false` があることも見る。行がもとから `ENABLE_CLAUDEAI_MCP_SERVERS` を名指しているもの（セルが決めた値）と、boot のログに入れられないと1行出たものは、変数が無くて正しいので、その端末は見る先にせず、名前を報告の `## Next` に書く。

- **使わない組み込みの道具を読まないかを読む（`wl-builtin-tools`）。** 当てたあとに Chief of Staff が起動した Claude Code の担当（`wl-record` に出た端末）か、dispatcher が起動した Claude Code のレビュアーの端末で、次の3つを見てもらうか、検証の担当が自分の端末（検証の担当も当てたあとに起動した担当）で見る。
  1. 端末を起動した command（`ps -o args= -p <claude の pid>`）に `--disallowedTools` があり、その値に `AskUserQuestion`・`SendMessage`・`Workflow` が入る。
  2. 役の道具の一覧（最初の要求に入る道具と、ToolSearch で引ける道具の名前の一覧の両方）に、Artifact・ArtifactData・AskUserQuestion・DesignSync・SendMessage・Workflow・CronCreate・EnterWorktree が無い。
  3. 同じ一覧に Agent・Bash・Read・Edit・Write・Skill が在る。
  見たのが自分の端末なら、そう `evidence` に書く。当てる前に起動した端末（起動の記録の `package.commit` が当てた commit でないもの）は古いテンプレートで起動しているので、見る先にしない。セルの repo の `templates.local/` に担当かレビュアーと同じ名前の Claude Code のプロファイルがあれば、boot はその行に旗を入れないので、その端末は見る先にせず、名前を報告の `## Next` に書く。

- **依頼書の欄を読む（`wl-settings`）。** 同じ `drive.sh` の出力の `wl-settings` の行を読む。道は、当てたパッケージの `andon` で、`andon issue create "verify wl-settings" who=person --dry-run` が終了コード 1 で断ることと、`--brief - review=off estimate=small --dry-run` が `- Review: off`・`- Estimate: 小` の欄と `kanban set <足した id> 'profile=<名前>'` の次の1手を出すことを見る（どちらも何も書かない）。続けて、当てたあとに足した（`log.jsonl` の `change.add` の行）課題のうち、`todo` で、予約キーを書いた行が1行だけ（足した直後の分。あとから `kanban set` で変えた値は次の起動まで欄に写らないのが正しいので比べない）のものを選び、依頼書が `andon issue start <id> --dry-run --json` の `.brief`（予約キーから書き直した欄）と同じで `## Settings` の見出しを持つかを見る。起動の確かめで断る課題は比べない。`ok   wl-settings` が見えれば動いた。`ok` は、`--dry-run` の確かめと依頼書の比べの両方を通したときだけ出る。セルにプロジェクトが無いか、比べられる課題が無ければ `note wl-settings` だけが出て未確認になる。そのときは報告の `## Next` に「Chief of Staff が `andon issue create` で課題を足したあとで打ち直す」と書く。

- **レビュアーを選ぶ規則を読む（`wl-reviewer-rule`）。** 当てたパッケージの `andon` で、プロジェクトの kanban の置き場（`KANBAN_ROOT`）を渡して次を打つ。どれも何も書かない。
  1. `andon issue create "verify wl-reviewer-rule" --profile claude --brief - review=on estimate=small --dry-run --json <<<'# verify'` の `.keys` に `reviewer=<値>` が1つあり、値が `git -C /workspace show HEAD:projects/<slug>/project.json | jq -r '.chief_of_staff.reviewers[0] // "codex-review"'` と同じ。並びが読めないときは、stderr に「レビュアーの並びは既定の codex-review として読む」の1行が出て、値は `codex-review`。
  2. 同じ command の `--profile codex` では値が `claude-review`。
  3. 1 に、並びに無い `reviewer=<並びに無いレビュアー>` を足すと、終了コード 1 で「はこの課題のレビュアーの候補に無い（候補は選ぶ順に …」の1行が出る（並びに codex-review と agy-review の両方があるときは、`--profile claude` に `reviewer=claude-review` を足す）。
  4. 当てたあとに dispatcher が起動したレビュアー（`wl-record` に出た `role` が `reviewer`、`launch` が `start` のもの）ごとに、`kanban show <レビュアーの課題> --json` の `profile` が `kanban show <元の課題> --json` の `reviewer` と同じ（元の課題に `reviewer` が無ければ、1 の値か、元の課題の担当が Codex なら `claude-review`）。
  5. `review` が `off` で `reviewer` の無い課題（`kanban list --json` で選ぶ）があれば、`andon issue show <id> --json` の `.settings.reviewer` が、1 と同じ値（担当が Codex なら `claude-review`）。`show` は並びを読めない理由を出さない（出すのは 1 の `create`）。
  6. 当てたあとの起動の記録（`wl-record` に出たもの）に `launch` が `fallback` の起動があれば、そのレビュアーの課題ごとに、`kanban show <レビュアーの課題> --json` がキー `fallback`（「<元> → <先>（…）」）を持ち、`profile` が `<先>` で、`<先>` が 1 の並びから元の課題の担当と別ブランドを選んだ候補の順のうち `<元>` を除いた先頭と同じ。同じ課題の `launch` が `fallback` の起動が2行以上無い。
  1〜3 が見えれば規則の値と断りは動いた。当てたあとにレビュアーが起動していなければ 4 は未確認と書き、報告の `## Next` に「`Review: on` の課題のレビューが起動したあとで打ち直す」と書く。`launch` が `fallback` の起動が無ければ 6 は未確認と書く（並びが1つだけのプロジェクトでは付け替え先が無いので起きない。agy のテンプレートが入るまでは、並びに agy-review を書いてもそのレビュアーは起動できない）。

- **依頼書の検証の地図の行を読む（`wl-brief-map`）。** 当てたパッケージの `andon`（`/opt/andon/bin/andon`）で次を打つ。課題は一時の kanban に足し、セルの kanban には書かない。どの command も出力を一時のファイルに受けて終了コードを先に見る。0 以外で終わったか、読むはずのファイルが空か無ければ、その段は未確認と書き、空の出力を「行が無い」「0 件」と読まない。足した課題の番号は、出力の `andon issue create: <番号>（…）を足した` の行から読み、行が無ければその段は未確認と書く。
  1. `/opt/andon/bin/andon issue create --help >"${TMPDIR:-/tmp}/wbm-help" 2>&1` が終了コード 0 で、`grep -c '「検証の地図:」の行' "${TMPDIR:-/tmp}/wbm-help"` が 1。0 なら、セルにまだ当たっていないので、2 からは打たずに未確認と書く。
  2. 地図を持つ repo（Andon の repo）の checkout（`"$(ghq root)/<repo>"`）で、create と同じ読み方をする。`git -C <checkout> ls-remote --symref origin HEAD >"${TMPDIR:-/tmp}/wbm-head"` が終了コード 0 で、`ref: refs/heads/<既定の branch>	HEAD` の行を持つ。`git -C <checkout> fetch -q origin "+refs/heads/<既定の branch>:refs/remotes/origin/<既定の branch>"` が終了コード 0 で、`git -C <checkout> ls-tree --name-only refs/remotes/origin/<既定の branch> -- .claude/skills/verify-andon/features/README.md >"${TMPDIR:-/tmp}/wbm-tree"` が終了コード 0 で、そのパスを1行持つ。どれかが 0 以外で終わるか、`ref:` の行が無いか、ファイルが空なら、地図を持つ checkout を確かめられないので 3 は打たずに未確認と書く。
  3. `K=$(mktemp -d)` の下に `kanban init --root "$K" --prefix V --repo <repo> --repo example.com/verify/nomap --repo example.com/verify/none --repo example.com/verify/local` で一時の kanban を作り（終了コード 0。6 と 7 の repo も並べる）、`printf '# verify\n守ること: 範囲は internal/board。\n' >"$K/in.md"` を置く。`KANBAN_ROOT="$K" /opt/andon/bin/andon issue create "verify wl-brief-map" --repo <repo> --profile claude --brief "$K/in.md" review=off estimate=small >"$K/on.out" 2>"$K/on.err"` が終了コード 0 で、足した課題の `"$K/kanban/issues/<番号>/brief.md"` について、`grep -c '^# verify$'` が 1、`grep -c '^検証の地図: '` が 1、`grep -c '守ることが範囲を狭く書いていても、この課題の範囲の中'` が 1、`grep -c 'を読めない' "$K/on.err"` が 0。1 で当たっていると読めたのに、`^検証の地図: ` の行か範囲の中の文が 0 なら FAIL と書く。`on.err` に `を読めない` の1行が出たら、checkout が読めず行を足していないので、FAIL でなく未確認と書き、その1行を報告に写す。
  4. 3 の依頼書の `brief.md` を `--brief` に渡して（行を既に持つ依頼書）、同じ command を打つ。足した課題の依頼書の `grep -c '^検証の地図: '` が 1（2 にならない）。
  5. 3 の command の `--profile claude` を `--profile chief-engineer` に替えて打つ。足した課題の依頼書の `grep -c '^# verify$'` が 1、`grep -c '^検証の地図: '` が 0。3 の command から `--repo <repo>` だけを除いて打っても（repo の無い課題）、同じに 1 と 0。
  6. 地図を持たない repo と checkout の無い repo を一時の ghq の置き場で作る。`G=$(mktemp -d)` の下で `git init -q --bare -b main "$G/nomap.git"`・`git clone -q "$G/nomap.git" "$G/example.com/verify/nomap"`・`git -C "$G/example.com/verify/nomap" -c user.name=verify -c user.email=verify@example.com commit -q --allow-empty -m init`・`git -C "$G/example.com/verify/nomap" push -q origin HEAD:main` を打つ（どれも終了コード 0。create は origin に既定の branch を聞くので、origin の無い repo は読めないと出る）。`GHQ_ROOT="$G"` を付けて、3 の command の `--repo` を `example.com/verify/nomap` に替えて打つと、終了コード 0 で、`on.err` に `を読めない` が無く、足した課題の依頼書の `grep -c '^# verify$'` が 1、`grep -c '^検証の地図: '` が 0。`--repo` を `example.com/verify/none`（置き場の無い repo）に替えて打つと、終了コード 0 で、stderr の `grep -c 'を読めない'` が 1、`grep -c '次の行を写す: 検証の地図: '` が 1、足した課題の依頼書の `grep -c '^検証の地図: '` が 0。
  7. 手元の HEAD にだけ地図があり、origin の既定の branch の木に無い repo を作る。`git init -q --bare -b main "$G/o.git"`・`git clone -q "$G/o.git" "$G/example.com/verify/local"`・`git -C "$G/example.com/verify/local" -c user.name=verify -c user.email=verify@example.com commit -q --allow-empty -m init`・`git -C "$G/example.com/verify/local" push -q origin HEAD:main`・`git -C "$G/example.com/verify/local" remote set-head origin main` のあと、その checkout に `.claude/skills/verify-andon/features/README.md` を置いて `add` と `commit` を打つ（どれも終了コード 0。push はしない）。一時の kanban の `--repo` にこの repo も並べておき、`GHQ_ROOT="$G"` を付けて 3 の command の `--repo` を `example.com/verify/local` に替えて打つと、終了コード 0 で、`on.err` に `を読めない` が無く、足した課題の依頼書の `grep -c '^# verify$'` が 1、`grep -c '^検証の地図: '` が 0（手元の HEAD でなく origin の木を読む）。続けて、別の clone `git clone -q "$G/o.git" "$G/other"` に同じ README.md を置いて `add`・`commit`・`push -q origin HEAD:main` を打つ（`example.com/verify/local` は fetch しないので、origin の追跡は地図の無い古い commit のまま）。同じ command を打つと、終了コード 0 で、`を読めない` が無く、`grep -c '^検証の地図: '` が 1（create が origin から取り直す）。
  8. `rm -rf "$K" "$G"` で片付ける。
  1〜7 が見えれば `wl-brief-map` は動いた。
- **依頼書の決定の記録の行を読む（`wl-brief-decisions`）。** 当てたパッケージの `andon`（`/opt/andon/bin/andon`）で次を打つ。課題は一時の kanban に足し、セルの kanban には書かない。どの command も出力を一時のファイルに受けて終了コードを先に見る。0 以外で終わったか、読むはずのファイルが空か無ければ、その段は未確認と書き、空の出力を「行が無い」「0 件」と読まない。足した課題の番号は、出力の `andon issue create: <番号>（…）を足した` の行から読み、行が無ければその段は未確認と書く。
  1. `/opt/andon/bin/andon issue create --help >"${TMPDIR:-/tmp}/wbd-help" 2>&1` が終了コード 0 で、`grep -c '「決定の記録:」の行' "${TMPDIR:-/tmp}/wbd-help"` が 1。0 なら、セルにまだ当たっていないので、2 からは打たずに未確認と書く。
  2. 置き場を持つ repo（Andon の repo）の checkout（`"$(ghq root)/<repo>"`）で、`wl-brief-map` の 2 と同じに origin の既定の branch を聞いて取り直し、`git -C <checkout> ls-tree refs/remotes/origin/<既定の branch> -- docs/decisions >"${TMPDIR:-/tmp}/wbd-tree"` が終了コード 0 で、`040000 tree ` で始まり `docs/decisions` で終わる行を1行持つ。どれかが 0 以外で終わるか、その行が無ければ、置き場を持つ checkout を確かめられないので 3 は打たずに未確認と書く。
  3. `K=$(mktemp -d)` の下に `kanban init --root "$K" --prefix V --repo <repo> --repo example.com/verify/nodec --repo example.com/verify/none --repo example.com/verify/decfile` で一時の kanban を作り（終了コード 0。6 と 7 の repo も並べる）、`printf '# verify\n完了条件: 行の末尾に追記し、元の文は消さない。\n守ること: この1ファイルだけ。\n' >"$K/in.md"` を置く。`KANBAN_ROOT="$K" /opt/andon/bin/andon issue create "verify wl-brief-decisions" --repo <repo> --profile claude --brief "$K/in.md" review=off estimate=small >"$K/on.out" 2>"$K/on.err"` が終了コード 0 で、足した課題の `"$K/kanban/issues/<番号>/brief.md"` について、`grep -c '^# verify$'` が 1、`grep -c '^決定の記録: '` が 1、`grep -c '依頼書が直す所や書く形を指していても、この課題の範囲の中'` が 1、`grep -c 'を読めない' "$K/on.err"` が 0。1 で当たっていると読めたのに、`^決定の記録: ` の行か範囲の中の文が 0 なら FAIL と書く。`on.err` に `を読めない` の1行が出たら、checkout が読めず行を足していないので、FAIL でなく未確認と書き、その1行を報告に写す。
  4. 3 の依頼書の `brief.md` を `--brief` に渡して（行を既に持つ依頼書）、同じ command を打つ。足した課題の依頼書の `grep -c '^決定の記録: '` が 1（2 にならない）。
  5. 3 の command の `--profile claude` を `--profile chief-engineer` に替えて打つ。足した課題の依頼書の `grep -c '^# verify$'` が 1、`grep -c '^決定の記録: '` が 0。3 の command から `--repo <repo>` だけを除いて打っても（repo の無い課題）、同じに 1 と 0。
  6. 置き場を持たない repo と checkout の無い repo を一時の ghq の置き場で作る。`G=$(mktemp -d)` の下で `git init -q --bare -b main "$G/nodec.git"`・`git clone -q "$G/nodec.git" "$G/example.com/verify/nodec"`・`git -C "$G/example.com/verify/nodec" -c user.name=verify -c user.email=verify@example.com commit -q --allow-empty -m init`・`git -C "$G/example.com/verify/nodec" push -q origin HEAD:main` を打つ（どれも終了コード 0）。`GHQ_ROOT="$G"` を付けて、3 の command の `--repo` を `example.com/verify/nodec` に替えて打つと、終了コード 0 で、`on.err` に `を読めない` が無く、足した課題の依頼書の `grep -c '^# verify$'` が 1、`grep -c '^決定の記録: '` が 0。`--repo` を `example.com/verify/none`（置き場の無い repo）に替えて打つと、終了コード 0 で、stderr の `grep -c 'を読めない'` が 1、`grep -c '次の行も写す: 決定の記録: '` が 1、足した課題の依頼書の `grep -c '^決定の記録: '` が 0。
  7. 置き場と同じ名前のファイル（フォルダでない）だけを origin に持つ repo を作る。`git init -q --bare -b main "$G/decfile.git"`・`git clone -q "$G/decfile.git" "$G/example.com/verify/decfile"` のあと、その checkout に `mkdir -p docs` と `printf 'x\n' >docs/decisions` を置き、`add`・`commit`・`push -q origin HEAD:main` を打つ（どれも終了コード 0）。`GHQ_ROOT="$G"` を付けて 3 の command の `--repo` を `example.com/verify/decfile` に替えて打つと、終了コード 0 で、`を読めない` が無く、足した課題の依頼書の `grep -c '^決定の記録: '` が 0。
  8. `rm -rf "$K" "$G"` で片付ける。
  1〜7 が見えれば `wl-brief-decisions` は動いた。

- **積んで起動したかを読む（`wl-stacked`）。** 検証の担当は自分で起動しない。当てたあとに Chief of Staff が、`andon waiting list --json` の `stackable` に出た課題へ `andon issue start` を打ったときだけ確かめられる（積んだ列を作るのは ADR-0067 受け入れ条件 14 の課題）。打った課題ごとに次を読む。
  1. `kanban show <id> --json` の `status` が `doing` で、`stacked_on` が `stackable` の `on`、`stacked_base` が前の課題の `report.json` の `commit` と同じ。`log.jsonl` の `stacked_on` を書いた行の `by` が Chief of Staff の端末。
  2. 課題の worktree で `git merge-base HEAD <stacked_base>` が `stacked_base` を返す（branch の根元が前の課題の PR の head）。
  3. 担当の最初のメッセージ（`hc read <担当の address>` か、起動を打った Chief of Staff の画面）に「前の課題 `<on>` の PR の branch `<branch>` の上に積んで起動した」と `gh pr create --draft --base <branch>` の行がある。
  4. 積んだ担当が PR を出したら、`gh pr view <PR> --json isDraft,baseRefName` が `true` と前の課題の branch を返す（worker skill §3 の積んだ課題の出し方）。Chief of Staff の画面で、同じ優先の課題があったときに積まずに起動できる課題を先に打ち、積む課題と前の課題の PR の重なりで起動を止めず、起動を知らせる返事に前の課題の上に積んだことを言い添えたかも読む（`start.md` の 1 と 4）。担当の画面で、反論の段に渡した差分が `git diff <stacked_base>..HEAD` で、積んでいる間に rebase を打たず、PR の前と `andon issue submit` の前に `andon issue restack` を打ったかも読む（worker skill §3）。
  積めない課題に打った画面があれば、理由の1行（「積んでも起動できない: …」「Chief of Staff の端末（…）だけ」など）が出て、`kanban show` の `branch`・`worktree`・`stacked_on` が空のままかも読む。当てたあとに積む起動が1つも無ければ未確認と書き、報告の `## Next` に「次に積む起動を打ったとき wl-stacked を読む」と書く。

- **取り込みのあとの直しを読む（`wl-carry-pull`）。** 当てた時刻より後に、`projects/*/kanban/issues/*/library/gate/<head>.seen` があり、同じ `<head>` の記録 `library/gate/<head>.json` の `decision` が `fix` の課題を探す。その課題の後の記録のうち、`<head>` と違う head（担当が直して push した head）ごとに、課題の worktree か repo で `git fetch origin <その head>` のあと `git merge-base --is-ancestor <head> <その head>` を打つ。終了コード 1（取り込みが消えている）なら壊れと書く。終了コード 0 でも、push が断られてから受け直した担当と見分けられないので、担当のセッションの記録（読み方は `wl-rebuttal-wait`）を読む。差し戻しが届いた行のあとで、`jq -c 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and .name == "Bash" and ((.input.command // "") | test("git pull --ff-only|git commit|git push"))) | {n: input_line_number, cmd: (.input.command | .[0:120])}'` で並べ、最初の `git commit` より前に `git pull --ff-only` があり、`git push` の `tool_result` に `rejected` も `non-fast-forward` も無ければ動いた。どれかが欠ければ壊れと書く。仕組みが働く repo への切り替え（ADR-0068 決めたこと 17）の前は、取り込みが起きないので未確認と書く。

- **オーナーへの一手の行を読む（`wl-person-line`）。** Chief of Staff に、待ちの窓の行の文を1語直す試しの課題（直したあと、オーナーが手元の App で窓を見ないと済んだと言えない課題）を切って起動するよう頼む。担当が返したら、`kanban show <id>` で報告の `## Next` を読む。`to: person` の行が、手順を写さずに手順の正（検証の地図の細かい機能の名前か `docs/operate.md` の節）を名指し、済んだかの確かめ（読むだけの command か「確かめは無し」）と、下準備（手元の部品の置き直し）が要ることと、その試しの課題の PR の URL を同じ行に持てば動いた。`to: person` の行が手順を並べているか、確かめか PR の URL が無ければ FAIL と書く。`kanban show` が 0 以外で終わるか報告が空なら未確認と書き、行が無いとは読まない。読み終えたら、試しの課題を `kanban done` で閉じるよう頼む。

- **agy のレビュアーの信頼を読む（`wl-agy-review`）。** 検証に使うプロジェクト（`project.json` の `chief_of_staff.reviewers` に `agy-review` があるもの）で、Chief of Staff に `review=on reviewer=agy-review` の試しの課題を起動してもらい、担当が `andon issue review-request` を打つのを待つ。dispatcher がレビュアーを起動したら、`jq -r '.trustedWorkspaces[]' ~/.gemini/antigravity-cli/settings.json` にレビュアーの課題のフォルダ（`kanban show <レビュアーの課題> --json` の `worktree` でなく、`<kanban>/issues/<レビュアーの課題>`）があり、レビュアーの端末を `hc read <address>` で読んで、信頼を聞くダイアログ（`Do you trust`）で止まっていなければ動いた。レビュアーの課題を `andon issue finish` で片付けたあと、同じ `jq` にそのフォルダが無ければ片付けも動いた。続けて次を見る。
  1. レビュアーの端末が `working` に入り（`hc get <address> --json` の `status`）、端末のラベルに `first_message.sent=false` が残っていなければ、最初のメッセージが届いた。dispatcher のログに「Enter だけ押した」の行があれば、agy の入力欄の印で残りを読めた証拠として報告に写す。
  2. 最初のターンが終わったあと（片付ける前）に、`hc kill <address>` で端末を止め、`andon issue resume <レビュアーの課題>`（`--fresh` なし）を打つ。dispatcher の見回りが先に打っていれば「端末がもう動いている」で断られるので、そのときは課題の `library/launches.jsonl` の最後の行（`launch` が `resume`）とその `session` を、下の照合に使う。打つ前に `HOME="$(mktemp -d)" andon issue resume <レビュアーの課題> --dry-run` を打ち、0 でない終了コードで「agy の記録 <一時の HOME>/.gemini/antigravity-cli/cache/last_conversations.json が無い。続けられないので、オーナーの go で andon issue resume --fresh」が出れば、記録の無いときに止まる道も動いた（別の理由で止まれば、その 1 行を写して未確認と書く）。出力の `session <id>` と `kanban show <レビュアーの課題> --json` の `session` が、`jq -r --arg d <kanban>/issues/<レビュアーの課題> '.[$d]' ~/.gemini/antigravity-cli/cache/last_conversations.json` と同じで、新しい端末に `hc send` で前のターンの中身を聞いて覚えていれば、続きからの起動が動いた。「続けられないので、オーナーの go で andon issue resume --fresh」で止まったら、出た理由の 1 行を報告に写す（急に止めたあとに対が残るかは ADR-0070 決めたこと 32 の P13）。続けて同じ端末を止め、`andon issue resume <レビュアーの課題> --fresh` を打つ。同じ `jq` にフォルダが 1 つだけ在り、端末が信頼の画面で止まっていなければ動いた。
  3. 同じプロジェクトで `reviewer=codex-review` の試しの課題のレビューが起動する前と片付けたあとに、`stat -c %Y ~/.gemini/antigravity-cli/settings.json` が変わらず、そのレビュアーの課題のフォルダが並びに無ければ動いた（その間に agy のレビュアーが起動していれば、比べる区間をずらす）。Codex か Claude の担当を `andon issue start` で起動する前後でも、同じ `stat` が変わらなければ、起動の直前の信頼が agy の設定に触らないことも動いた。
  agy にサインインしていないセルでは端末が `blocked` で止まるので、信頼の並びだけを読み、サインインの先は未確認と書く。合わない起動行で `hc run` を打たないことと、画面の誤りの行を agy で読まないことは、セルの本物では作れないので、`go test ./internal/dispatcher/ ./internal/issue/` の結果を写す。

## 変えたら動かすパス

- `internal/tools/`
- `internal/cli/leaves.go`
- `internal/chiefengineer/chiefengineer.go`
- `internal/chiefofstaff/chiefofstaff.go`
- `internal/issue/start.go`
- `internal/issue/resume.go`
- `internal/issue/create.go`
- `internal/issue/finish.go`
- `cmd/kanban/main.go`
- `internal/ledger/ledger.go`
- `package/skills/chief-of-staff/playbooks/brief.md`
- `package/skills/chief-of-staff/playbooks/cut.md`
- `package/skills/chief-of-staff/playbooks/start.md`
- `package/skills/chief-of-staff/playbooks/verify.md`
- `internal/dispatcher/loop.go`
- `internal/dispatcher/fallback.go`
- `internal/agy/agy.go`
- `internal/agy/conversation.go`
- `internal/launch/`
- `internal/spawn/`
- `internal/waiting/stack.go`
- `process/states/issue.yaml`
- `internal/sessionlog/`
- `internal/pkgversion/`
- `package/templates/`
- `internal/boot/boot.go`
- `package/skills/worker/`
- `package/skills/glossary/`
- `package/.claude-plugin/`
- `package/settings.json`
- `internal/issue/lock.go`
- `internal/dispatcher/resume.go`
- `internal/dispatcher/pickup.go`
- `internal/ledger/triagemade.go`
- `process/states/worker.yaml`
- `process/states/reviewer.yaml`
- `internal/delegate/project.go`
- `internal/issue/leaves.go`
- `internal/issue/issue.go`
- `schema/project.schema.json`
- `schema/issue-keys.schema.json`
- `package/skills/independent-review/`

## 既に見ている検査

- `go test ./internal/spawn/ ./internal/issue/ ./internal/dispatcher/ ./internal/chiefengineer/`（wiki の目録の行が、担当の起動・前の会話を続けない起動し直し・dispatcher の送り直しにだけ付き、レビュアーと Chief Engineer と会話を続ける起動し直しには付かない。指針の行が、担当とレビュアーの起動・前の会話を続けない起動し直し・dispatcher の送り直しにだけ付き、Chief Engineer の起動〈`andon design start`・`andon issue start`〉と前の会話を続けない起動し直しと dispatcher の送り直し、会話を続ける起動し直しには付かない）
- `tests/andon-issue.sh`（start を偽の hc で起動し、finish で片付くまで。start と resume が出た場所の手前に出す次の1手の行）
- `go test ./internal/chiefengineer/`（design start が出た場所の手前に出す次の1手の行）
- `tests/andon-chief-of-staff.sh`
- `go test ./internal/issue/ ./internal/launch/`
- `go test ./cmd/kanban/`（`kanban start --worktree` が、その worktree の中で打った `kanban start` と同じ値を書き、checkout でない置き場を断る）
- `go test ./internal/dispatcher/ ./internal/spawn/`（レビュアーの `kanban start` に detached worktree を `--worktree` で渡す。端末を課題で引く口が `hc ls` を2つのラベルで絞り、dispatcher はその口で live な端末と `turn` を引く）
- `go test ./internal/dispatcher/ ./internal/issue/ ./internal/tools/`（`wl-agy-review`。agy のレビュアーの作業フォルダを `hc run` の前に信頼済みに足す・合わない template の行で `hc run` を打たない・finish で除く・Codex と Claude のレビュアーでは agy の設定に触らない・agy-review の template の行）
- `go test ./internal/issue/ ./internal/agy/ ./internal/launch/`（`wl-agy-review`。agy のレビュアーの続きからの起動が、一時の HOME に置いた agy の記録から作業フォルダで会話の id を引き、kanban の `session` に書いて `agy-review-resume` を打つ。記録が無い・読めない・キーが無い・頭だけ当たるキー・UUID でない・本体が無い・本体が最後の続きからでない起動より古いときは、理由を出して止まり、`hc run` を打たず kanban も agy の記録も変えない）
- `go test ./internal/ledger/ ./internal/delegate/ ./internal/issue/ ./internal/dispatcher/`（レビュアーを選ぶ規則・並びの読み口・create と start の断り・付け替えの候補の順と 1 回だけ）
- `go test ./internal/issue/`（`wl-brief-map`。地図を持つ repo の依頼書に「検証の地図:」の行を1つ足し、fetch していない checkout でも origin から取り直した既定の branch の木で決め、origin の既定の branch に地図が無い repo・Chief Engineer とレビュアーの課題・repo の無い課題には足さず、読めない checkout では理由を1行出して足さない）
- `go test ./internal/issue/`（`wl-brief-decisions`。決定の記録の置き場を持つ repo の依頼書に「決定の記録:」の行を1つ足し、守ることが ADR の節か1つのファイルに絞り、行末への追記を指す依頼書にも足し、地図も持つ repo には地図の行と記録の行を1つずつ足し、origin の既定の branch に置き場が無い repo・置き場と同じ名前のファイルしか無い repo・Chief Engineer とレビュアーの課題・repo の無い課題には足さず、行に repo のファイルの名前を書かない）

## 落とし穴

- `wl-agy-review` の信頼の並び・最初のメッセージ・続きからの起動・片付け（動かし方の 1 と 2）は、dispatcher が agy のレビュアー（`profile` が `agy-review`）を起動したときだけ起きる。検証に使うプロジェクトの `project.json` の `chief_of_staff.reviewers` に `agy-review` が無く（dispatcher と同じくセルの repo の HEAD を読む `bash -o pipefail -c 'git -C /workspace show HEAD:projects/<slug>/project.json | jq -c .chief_of_staff.reviewers'` が、終了コード 0 で `null` か `agy-review` を含まない並びを出す）、当てた窓に `reviewer` が `agy-review` の課題も無ければ、レビュアーは担当と別ブランドの規則の値（Claude の担当なら `codex-review`）で起動し、待っても起きない。セルの andon のプロジェクトは今この形である。終了コードが 0 でないか出力が空なら、設定を読めなかったので設定のせいと読まず、ふつうの未確認として理由を書く。設定を読めて agy のレビュアーが起きない形なら、1 と 2 を未確認のまま残す。動いたとも壊れとも書かず、`evidence` に「`reviewers` に `agy-review` が無い」と設定を書いて、出来事が起きたのに読めなかった未確認と分ける。報告の `## Next` に試しの課題の頼みを毎回は書かず、agy のレビュアーを使うプロジェクトを用意するかは Chief of Staff が決める。動かし方の 3（Codex のレビュアーと担当の起動が agy の設定を書き換えない）は agy のレビュアーが無くても起きるので読み、Go の検査の結果（既に見ている検査）も写す。

- `wl-wiki` の行は、目録の Entities と Topics の節にページの行があるときだけ付く。`andon cell init` の雛形のままのセルや、Sources にしか行が無いセルで行が無いのは正しい。行の有無は最初のメッセージを組んだときの目録で決まる。起動のあとに目録を直しても、届いた担当の最初のメッセージは変わらない（dispatcher が送り直すときは、送るときの目録で決まる）。
- 当てる前から動いている担当は前のパッケージで動いている。`wl-record` は当てた時刻より後の行だけを見る。前の行を証拠にしない。
- `package.drift` と、記録の一番外の `drift` は別のもの。外の `drift` はセルの repo の commit していない変更でも true になるので見ない。
- `andon issue start` は起動した担当の端末の名前で `kanban start` を1回打つ。`doing` の行は `by` が担当の端末でも start が打ったもので、担当が動いた証拠にしない。担当は `doing` を見て打ち直さないので、`doing` の行の数も見ない。
- `kanban start --worktree` が checkout でない置き場を断る道は、dispatcher が detached worktree を作ってから打つので、本物のセルでは通らない。`go test ./cmd/kanban/` の `TestStartWorktreeRefusesWhatIsNotACheckout` で見る。
- dispatcher が端末を課題で引く道（レビュアーの課題が `todo` のまま、端末だけが起動している）は、`hc run` が通って `kanban start` の前に dispatcher が落ちたときだけ通る。本物のセルでは作れないので、`wl-finish-terminals` が同じ口を通ることと、`go test ./internal/dispatcher/` の `TestLiveTask` で見る。
- Claude Code の画面は打った command を畳む（`Ran 5 shell commands` など）。画面に `kanban start` が見えないことを、打たなかった証拠にしない。
- `wl-resume` は `launch` が `resume` の起動だけを数える。`andon issue resume --fresh`（`launch` が `fresh`）の最初のメッセージは start と同じ形で印を付けないので、印が無いのは正しい。
- Claude Code の画面は長い貼り付けを `[Pasted text #1 …]` に畳み、古い行は履歴から流れる。続きから起動すると、前の起動の印つきの文も画面に映る。画面の行は今回の起動の文と結び付けられないので、ok の証拠にも壊れの証拠にもしない。Codex の担当の `wl-resume` は未確認のまま残る。壊れと言えるのは、セッションの記録の最初のメッセージに印が無いときだけ。
- 起動の直後のセッションの記録には、道具の結果と裏の作業の知らせ（`<task-notification>`）が user の行として最初のメッセージより先に入る。オーナーの印（`origin.kind` が `human`）の無い行を最初のメッセージと読まない。
- 片付いた端末は `hc get` で取れず、`hc get` は終了コード 3（`not_found`）で終わる。`wl-terminal` は片付いたことを行に出すだけで、落ちとしない。ほかの終了コードの失敗と JSON の object でない答えは片付いたと読まず、`note wl-terminal` を出して未確認にする。どの端末も片付いていてラベルを 1 件も比べていない回も、`note wl-terminal` を出して未確認にする。
- `wl-brief-map` と `wl-brief-decisions` の行は `andon issue create` が足す。`kanban add` を直に打って足した課題と、トリアージの `andon triage apply`・振り返りの `andon retro apply` が足した課題の依頼書は、地図か決定の記録の置き場を持つ repo でも行を持たない。当てたあとに足した課題の依頼書に行が無いことを、create の壊れと読まない。
