# ADR-0070: レビュアーのハーネスをセルごとに選べるようにし、agy（Gemini）のレビュアーを足す（仕様・設計。2026-12-02）

- 状態: **決定（2026-12-02）**。agy をセルの本物で測った結果で、決めたこと 22〜32 を下から足した（2026-12-02 と 2026-12-04。オーナーは範囲〈決めたこと 22〉と、測っていない点を先に測らないこと〈決めたこと 32〉を選び、2026-12-04 に、足した全体を「決めた」と言った）。オーナーは 2026-12-02 に範囲（決めたこと 1）と認証の形（決めたこと 2）とモデルと effort（決めたこと 5）を選び、同じ日に全体を「決めた」と言った。前の決定を改める 3 件（決めたこと 7・8・20）と価値の仮説は、最後の確かめで通した。
- 主題: 独立レビューのレビュアーを、Codex に固定せず、Claude 以外のハーネスからプロジェクトごとに選べるようにする。最初の 1 つとして、Google の Antigravity CLI（`agy`）で動かす Gemini のレビュアーを足す。Codex も agy も、セルに必須にしない。
- 語は [design.md](../design.md) §0.1。独立レビューの手順は skill `independent-review`、約束は [contract.md](../contract.md) §2。
- この文書の語: **ハーネス**は、モデルを端末で動かす CLI のこと（Claude Code・Codex・agy）。**ブランド**は、gate が「実装と別か」を照らす単位で、コードの `ledger.Brand` が返す名前のこと。**並び**は、決めたこと 6 で足す `project.json` の `chief_of_staff.reviewers` のこと。

## 決定の索引

| # | 何を決めたか | 今の正 | 守るもの | 今 |
|---|---|---|---|---|
| 1 | 範囲はレビュアーだけ。プロジェクトごとに選び、Codex も agy も必須にしない | この ADR | 記録 | 生きている |
| 2 | agy の認証は Google アカウントのサインインだけにする | `docs/operate.md` | 文 | 生きている（資格情報の置き場は、決めたこと 23 が改めた） |
| 3 | 3 つ目のブランドは `agy`、プロファイルは `agy-review` にする | `internal/ledger/ledger.go`・`package/templates/agy-review.md` | 検査 | 生きている |
| 4 | agy のレビュアーは Gemini のモデルに固定し、起動の直前に起動行を照らす | `internal/agy/agy.go` | 検査 | 生きている（照らす形は、決めたこと 27 が改めた） |
| 5 | `agy-review` のモデルは Gemini 4 Neon、effort は上から 2 番目（`high`）にする | `package/templates/agy-review.md` | 検査 | 生きている |
| 6 | 既定のレビュアーは `project.json` の並びで決める | `internal/delegate/project.go`・`schema/project.schema.json` | 検査 | 生きている |
| 7 | レビュアーの選び方を 1 つの規則にし、課題を足す command がその値を書く | `internal/ledger/ledger.go`・`internal/issue/create.go`・`internal/issue/start.go` | 検査 | 生きている |
| 8 | 上限で止まったレビュアーの付け替え先を、候補の順から選ぶ。付け替えは 1 回だけ | `internal/dispatcher/fallback.go`・`docs/dispatcher.md` | 検査 | 生きている |
| 9 | ハーネスごとの違いを、コードの 1 つの表に集める | `internal/ledger/ledger.go` | 検査 | 生きている（ブランド・頭・レビュアー・セッションの id・続きからの起動で会話の id を引く先・トークンの出所・skill の置き場・入力欄の印・誤りの行の印の列） |
| 10 | agy は image に入れ、バージョンと checksum を固定し、自動更新を止める | `image/aqua/aqua.yaml`・`image/aqua/aqua-checksums.json`・`image/Dockerfile` | 検査 | 生きている（変数の渡し方と大きさの数は、決めたこと 24・26 が改めた） |
| 11 | セルに keyring を 1 つ用意し、agy は葉 `andon agy run` を通して起動する | この ADR | — | 覆された → この ADR の 23（keyring は 23、葉は 24、置き場と道具は 25） |
| 12 | `agy-review` の起動行の形を決める | `package/templates/agy-review.md` | 検査 | 生きている（行の形は、決めたこと 27 が改めた） |
| 13 | agy にも同じ安全の網を引き、検査が 3 か所を突き合わせる | `package/agy-settings.json`・`tests/package/04-gate-settings.sh` | 検査 | 生きている |
| 14 | 信頼の確認画面は、boot が前もって信頼済みにして出さない | `internal/boot/agy.go` | 検査 | 生きている（boot は根を足す。根は子に効かないので、作業フォルダは決めたこと 28 のとおり起動の直前に足す） |
| 15 | 指示は boot が agy の置き場に作り、skill は起動の文で読ませる | `internal/boot/agy.go`・`package/templates/agy-review.md` | 検査 | 生きている（上限を超えたときの扱いは、決めたこと 30 が改めた） |
| 16 | 見張りの流れは変えず、画面の文の見分けにハーネスを渡す | `internal/dispatcher/pickup.go`・`internal/ledger/ledger.go` | 検査 | 生きている |
| 17 | agy のレビュアーも続きから起動し、会話の id はフォルダから引く | `internal/issue/resume.go` | 検査 | 生きている（引く先は、決めたこと 29 が改めた） |
| 18 | agy のトークンとトレースは、最初のバージョンでは取らない | `internal/ledger/ledger.go` | 検査 | 生きている |
| 19 | 約束の値に `agy-review` と `agy` を足す | `schema/issue-keys.schema.json`・`schema/launch.schema.json`・`docs/contract.md` | 検査 | 生きている |
| 20 | README・運用の文書・skill の文を、選べる形に書き直す | `README.ja.md`・`docs/operate.md`・`docs/image.md`・`docs/dispatcher.md` | 文 | 生きている（skill の選び方の文・dispatcher.md §2.8・reviewer.yaml は切る案 1 で、README・運用の文書・image.md・design.md §2.7・dispatcher.md §2.3 と §2.4 は切る案 4 で直した。直す文の一部は決めたこと 31 が改め、葉は決めたこと 24 がやめた） |
| 21 | 実装の前にセルの本物で測り、通らなければこのテーマに戻す | この ADR | — | 役目を終えた（2026-12-02 に測り終えた。結果は「測って分かった事実」、決め直しは決めたこと 22〜32） |
| 22 | 測った結果で崩れた所だけを直し、範囲と名前と規則と価値の仮説は変えない | この ADR | 記録 | 生きている |
| 23 | 認証の形は変えず、資格情報は agy が置くファイルのままにして、keyring を用意しない | `package/compose.yaml` | まだ無い | 生きている |
| 24 | 葉は作らず、agy に渡す変数は起動行に書き、自動更新を止める変数は image にも置く | `package/templates/agy-review.md`・`image/Dockerfile`・`image/sshd_config.d/andon.conf` | 検査 | 生きている |
| 25 | agy の 2 つの置き場を volume にし、D-Bus と keyring の道具は image に入れない | `package/compose.yaml`・`internal/boot/owners.go`・`image/Dockerfile` | 検査 | 生きている |
| 26 | image に入れる agy は、測った 1.5.21 に固定する | `image/aqua/aqua.yaml` | 検査 | 生きている（バージョンを上げるときに測り直すものの一覧は、image.md に書く。決めたこと 31） |
| 27 | 起動行を測った値で決め、Orchestrator のモデルは起動の直前の照らしで断る | `internal/agy/agy.go`・`package/templates/agy-review.md` | 検査 | 生きている |
| 28 | 信頼の確認画面は、起動する直前にそのフォルダ自身を信頼済みに足して出さない | `internal/agy/agy.go`・`internal/dispatcher/loop.go`・`internal/issue/resume.go`・`internal/issue/finish.go`・`internal/boot/agy.go`・`internal/boot/trust.go` | 検査 | 生きている（agy の根を足すのは boot だけで、起動の直前には足さない。Claude Code と Codex の信頼を起動の直前に足す internal/boot/trust.go の Trust は、agy の設定に触らない） |
| 29 | agy の会話の id は、起動し直すときに agy の記録からフォルダで引く | `internal/agy/conversation.go`・`internal/issue/resume.go` | 検査 | 生きている |
| 30 | boot は、agy の指示のファイルが上限を超えても止まらず、理由を 1 行出す | `internal/boot/agy.go` | 検査 | 生きている |
| 31 | 運用の文書と image の文書と skill の直しを、測った結果に合わせる | `docs/operate.md`・`docs/image.md`・`package/skills/worker/SKILL.md` | 文 | 生きている |
| 32 | 測っていない 6 点は、先に測る課題を挟まず、マージしたあとの検証でまとめて見る | この ADR | 記録 | まだ実装していない |

## 問題（オーナーの言葉で。言い直しの段落）

オーナーの発言は 2026-12-02 の「codexのレビュアーをagy(gemini)にもできるようにしたいと考えています」である。入口の確かめで、オーナーは次のように言い足した。「多くはClaudeCodeに依存しているがレビュアーは別のメジャーなモデル、ハーネスに対応できるようにしたい。Codexを使わないような環境もあるのでセルによってはClaude+Agy、Claude+Codexなどそういう組み合わせが生まれうる（つまり環境にCodex、Agyを必須にしない）」。

言い直すと、こうなる。担当は Claude Code が主のままでよい。Claude が書いた PR を「実装と別ブランド」として読めるレビュアーは、いま Codex の 1 つだけで、既定のレビュアーはコードで Codex に固定されている。これを、Claude 以外のメジャーなモデルとハーネスから、セルごとに選べるようにしたい。Codex を使わないセルでは agy のレビュアーだけでラインが回り、agy を使わないセルでは今のまま Codex だけで回る。

モデル: 調べなかった（課題の状態の定義も、状態を動かす command の順も、自動で動く部品の順も変えない。変えるのは、レビュアーのプロファイルの選び方と、上限で止まったときの付け替え先である。`model/IssueLife.tla` は、プロファイルもブランドも付け替えも写していない。`fallback`・`brand`・`profile` の語で探して 0 件だった。あとから足した決めたこと 22〜32 も、状態を動かす流れを変えない。変えるのは、agy の資格情報の置き場と、信頼を足す時と、会話の id を引く先である）

## 読んで分かった事実（2026-12-02。main `7b03bf10` と、Andon を開発しているセルと、agy の公式の文書で確かめた）

**Andon の側**

1. ブランドの判定は 2 択である。`internal/ledger/ledger.go` の `Brand` は、プロファイルの名前が `codex` で始まれば `codex` を、ほかは全部 `claude` を返す。今のまま agy のプロファイルを足すと Claude と同じブランドになり、gate はそのレビューを数えない。
2. gate と `andon issue submit` がレビューに数えるのは、名前が `-review` で終わり、担当とブランドが違い、Chief of Staff か dispatcher が作ったレビュアーの課題だけである（contract.md §2。`internal/ledger/ledger.go` と `internal/issue/issue.go`）。同じブランドのレビュアーは、起動は止められず、数えられないだけである。
3. レビュアーの値は `codex-review` と `claude-review` の 2 つに固定されている。固定している所は、schema の `enum` が 3 か所（`schema/issue-keys.schema.json`・`schema/report.schema.json`・`schema/notification.schema.json`）、`ledger.SettingsOf`（知らない値は黙って既定に置き換える）、`internal/contract/contract.go`、`internal/issue/start.go` の選択肢の文である。値を字で持つ Go の本体のコードは 8 行ある。
4. 既定のレビュアーは、担当が Claude なら `codex-review`、Codex なら `claude-review` で、コードに書いてある。プロジェクトやセルの設定で変える口は無い。
5. ハーネスの名前の `enum` は 2 か所にある（`schema/launch.schema.json` の `harness.name` と `schema/outcome.schema.json` の `sessions[].harness`）。`tests/schema.sh` は、`gemini` を知らない名前として落とすことを検査している。
6. Codex かどうかで分かれるコードは広い。`Brand` の呼び出しは 17 行、`== "claude"` で分ける所は 10 行ある。2 択を前提にした所が 3 つある。`internal/issue/resume.go` は Claude でなければ Codex のセッションの記録を読む。`internal/measure/tokens.go` は Codex でなければ Claude の数え方で数える。`internal/launch/launch.go` は Claude でなければ Codex の skill の置き場を見る。Codex の語を含む Go の本体は 30 ファイル、163 行である。
7. 上限で止まったレビュアーの付け替えは、`codex-review` と `claude-review` の対で決まる（`internal/dispatcher/fallback.go`。[2026-11-09 の決定の記録](../decisions/2026-11-09-reviewer-allowance-fallback.md)）。担当が Claude で `codex-review` が止まると、もう一方は担当と同じブランドなので付け替えず、Chief of Staff に知らせる。記録は「3つ目のブランドのレビューのプロファイルができれば、数える組のまま逃げられる」と書いている。
8. Andon を開発しているセルのレビュアーの課題は 686 件で、全部 `codex-review` だった（2026-12-02 に課題の `profile` を数えた。動いている kanban なので、数えた時刻で増える）。`claude-review` は 0 件である。
9. 3 つ目のブランドを禁じた決定も、レビュアーを 2 つに限ると決めた文も無い。[ADR-0001](0001-skills-distribution.md) は、ハーネスを足すことを「別のテーマ」としていた。design.md §1.10 は、新しいプロファイルを作るのはオーナーとしている。
10. レビュアーは 1 人ずつである（[ADR-0032](0032-shorten-time-to-merge.md) 決めたこと 8）。課題の一生のモデルも、レビュアーが同時に 2 人いない形で書かれている。
11. プロファイルは `package/templates/` の 9 ファイルで、boot が続きから起動する形を分けて hc の template の置き場に書く。boot は置き場のファイルを書くだけで消さず、置き場は volume に残る。hc は template の起動行をシェルにそのまま渡す。オーナーは `templates.local/` で上書きできる（[ADR-0005](0005-cell-repo.md)）。`internal/tools/templates_test.go` は起動行の数と頭の形を固定している。
12. 役の端末は hc の template で起動し、最初のメッセージは hc が端末に貼り付けて送る。レビュアーの端末の作業フォルダは、kanban のレビュアーの課題の置き場（`issues/<レビュアーの課題>/`）で、セルの repo の中にある。端末の状態は、プログラムが OSC 7501 で報告したものを hc が持つ。dispatcher の見張りは、この状態と、画面の最後の行の文で動く（`internal/dispatcher/pickup.go`。入力欄の印は Claude が `❯`、Codex が `›`）。
13. 安全の網はハーネスごとに引いてある。Claude Code は `package/settings.json` の deny とフック、Codex は `package/codex.rules` で、`gh pr merge`・`gh pr comment`・`gh pr review`・`pgrep -f`・`pkill -f` を断る。`tests/package/04-gate-settings.sh` が 2 か所を突き合わせる。Codex は承認を求めず、sandbox なしで動く。
14. boot は Codex のために、設定・rules・信頼・`~/.codex/AGENTS.md`（環境メモと書き方とセルの指針をつないだもの）を用意する。信頼済みにする根は、セルの repo と、kanban に載った repo の根だけである。資格情報と設定は volume `codex` に残る。
15. README は、要るものに「自分の Claude Code と Codex のアカウント」を挙げている（[ADR-0046](0046-readme-for-first-time-readers.md) 決めたこと 5。Chief Engineer が決めた）。
16. セルには D-Bus も keyring の道具も入っていない（`dbus-daemon`・`gnome-keyring-daemon`・`secret-tool` を探して無かった）。`~/.gemini` も keyring の置き場も、volume に無い。
17. `project.json` の schema は、知らないキーを断る。前のバージョンの andon は、`chief_of_staff` に知らないキーがあると `project.json` の全体を読めず、委譲が無いものとして動く。
18. 止まった役を続きから起動する決まりは [ADR-0012](0012-resume-and-worktree-home.md) にある。続けられないときは止まってオーナーの go を待ち（決めたこと 7）、レビュアーも同じ口の対象である（決めたこと 8）。Codex は起動のときに会話の id を決められないので、起動し直すときに作業フォルダから記録を引く（決めたこと 11）。
19. 課題を起動する前に、`andon issue start` は予約キーを確かめる。`review` が `off` でなければ `reviewer` が要る（[2026-11-22 の決定の記録](../decisions/2026-11-22-issue-start-refuses-unset-settings.md)）。command が足す課題の既定は `ledger.DefaultSettings` が書き、`review` が `on` のときだけ `reviewer` を書く（[2026-11-23 の決定の記録](../decisions/2026-11-23-commands-write-default-settings.md)）。

**agy の側**（公式の文書 `antigravity.google/docs` と、GitHub の `google-antigravity/antigravity-cli`）

20. agy は Google の端末のコーディングエージェントで、個人向けには Gemini CLI の後継である。ソースは公開されていない。最新は 1.5.21（2026-12-01）で、直近 10 日に 8 回の release があった。
21. GitHub の release に、OS と arch ごとの tar.gz が付いている（Linux は x64・arm64 と、それぞれの musl）。aqua の標準の registry に `google-antigravity/antigravity-cli` がある。公式の install script は最新だけを入れ、バージョンを指定する口が無い。agy は動いている間に自分を更新する。`AGY_CLI_DISABLE_AUTO_UPDATE=true` で止められる。
22. 認証は、Google アカウントのサインインか、Gemini API のキーである。ブラウザの無い所では、agy が URL を出し、別のマシンのブラウザで開いて出たコードを端末に貼る。資格情報は OS の keyring に入る。Linux では D-Bus の Secret Service で、ファイルへの逃げ道は文書に無い。D-Bus の無い所では `secret keyring is locked` の誤りになる。（測った結果と違った。セルでは keyring を使わない。事実 31）
23. プランで使えるモデルが違う。無料と Plus は Gemini 4 Hydrogen だけで、枠は週ごとである。Pro 以上は Gemini 4 Neon と Carbon が使え、枠は 5 時間ごとと週ごとである。既定は Neon である。Pro 以上では Claude Opus 5.5 と Claude Sonnet 5.5 も選べる。モデルは `--model`、推論の強さは `--effort`（`low`・`medium`・`high`・`xhigh`。既定は `medium`）で渡す。
24. 権限は、設定ファイル `~/.gemini/antigravity-cli/settings.json` の `permissions` に `allow`・`ask`・`deny` を書く。command は語ごとの前方一致か正規表現で照らす。順は deny が一番強く、文書は「Deny rules in your permissions block an action in every mode」と書いている。`--dangerously-skip-permissions` は、確認を全部自動で通す。
25. 初めてのフォルダでは、信頼するかを聞く画面が出る。信頼したフォルダは設定の `trustedWorkspaces` に入る。前もって書けば出ないか、親のフォルダを書けば子に効くかは、文書に無い。（測った。事実 35）
26. 指示のファイルは `AGENTS.md` を読む。ユーザーの置き場は `~/.gemini/AGENTS.md` である。1 ファイルは 24,000 バイトまでである。Andon の repo の `AGENTS.md` は 52,891 バイトある。環境メモと書き方とセルの指針をつないだものは 11,275 バイトである。
27. 会話は起動したフォルダごとに持ち、`--conversation <id>` か `--continue` で続きから起動する。起動のときに id を指定する口は無い。会話の一覧は `agy conversations list` で引ける。出力は表で、機械が読む形の出力と、フォルダで絞られるかは文書に無い。`--continue` を会話の無いフォルダで打ったときの挙動も文書に無い。（測った。事実 40）
28. agy は 1.4.0（2026-10-16）から、端末の状態を OSC 7501 で報告する。端末が対応を答えないときは `AGY_CLI_OSC7501=on` で出させる。開いている不具合の報告が 3 件ある。裏の仕事が残っていると `working` のままになる、終わったターンのあとに `blocked` を出す、裏のサブエージェントが動いているのに `done` を出す、の 3 つである。
29. OpenTelemetry の出力は、設定にも環境変数にも無い。対話なしの `agy -p` は、結果の JSON にトークンの数を入れる。
30. 利用のデータを製品の改善に使う設定（Enable Telemetry）は、設定ファイルでなく Google アカウントの側にある。（書き方が足りなかった。項は agy の設定の画面に在る。事実 44）

**測って分かった事実**（2026-12-02。agy 1.5.21 を、Andon を開発しているセルに一時に入れて測った。hc の端末で 8 回起動し、対話なしで 8 回打った。公式の文書は同じ日に読み直した）

31. 資格情報は、セルでは keyring に入らない。サインインのあと、トークンは `~/.gemini/antigravity-cli/antigravity-oauth-token`（権限 0600）に置かれ、keyring の置き場は空のままだった。agy のログは、ファイルに置く理由を 3 通り書いた。コンテナを検出した、WSL を検出した、D-Bus のセッションが無い、の 3 つである。D-Bus と keyring のデーモンを動かしていても、止めても、渡さなくても、別の端末から `agy models` が通った。agy は `~/.config/antigravity/` にも小さいファイルを 1 つ置く（`credential-user-scope`。17 バイト。フォルダの権限は 0700。中身は読んでいない）。ログは、同じフォルダの `plugin-secrets.json` も秘密の置き場と書いている。`~/.gemini` も `~/.config/antigravity` も、volume に無い。対話の起動は、どれも D-Bus のアドレスを渡した状態で測った。D-Bus を渡さずに測ったのは `agy models` だけである。
32. 端末の状態は `idle`、`working`、`done` の順に動いた。ターンが終わると `done` になり、返事の 1 行目が付く。次の入力で `idle` に戻る。Claude Code の端末も、ターンの終わりに `done` を出している。サインインの前は `blocked`（種類は `auth`）、信頼の確認画面は `blocked`（種類は `permission`）だった。
33. 待っている agy に `hc send` で送った 12 行の文は、1 つの入力として届き、すぐ `working` になった。template と最初のメッセージを渡して起動する道（dispatcher が使う道）は、測っていない。
34. `--dangerously-skip-permissions` を付けると、作業フォルダの外の worktree の読み、`andon`、`gh pr diff`、`git`、`hc send` が確認なしで通った。設定の deny に書いた 5 つの command は、引数が付いても断られた。`bash -c "…"` で包むと通った。決めたこと 13 が引き受けた限界のとおりである。
35. 信頼は、親のフォルダから子に効かない。`trustedWorkspaces` にセルの repo の根を書いても、その中の新しいフォルダで確認画面が出た。`--dangerously-skip-permissions` を付けても出た。そのフォルダ自身を書くと出なかった。
36. 入力欄の印は、行の頭の `>` である。待っている間の最後の行は `? for shortcuts` で始まる。動いている間の最後の行は、測った課題の報告が `esc to cancel` と書いているが、画面の控えは残っていない。知らないモデルを渡すと、断らずに警告を出して、既定の Gemini 4 Neon（High）で動く。警告の文は、設定で足すモデル（custom model）にも触れている。無い会話の id を `--conversation` に渡すと、警告を 1 行出して、新しい会話で黙って動く。使用量の上限の文は、出せなかったので控えていない。
37. モデルの id は、`gemini-4-neon-high` のように effort まで含む。`--model gemini-4-neon --effort high` も同じモデルで通った。`--effort` の値は、通るのを測ったのは `high` だけである。`max` を渡したときの誤りの文が、使える値を `low`・`medium`・`high`・`xhigh` と並べた。モデルごとに使える effort は違う（一覧では、Carbon に `xhigh` が無い）。一覧には、Gemini 4 の 3 つのモデルのほかに、`gemini-pro-orchestrator` で始まる id が 3 つと、Claude のモデルの id が 6 つある。枠が尽きたあとに別のモデルへ替わる設定は無かった。
38. レビューを 1 回通した。14 行の変更の PR を、`codex-review` と同じ形の依頼書で読ませ、worker skill の §6 の形の `findings.json` と報告を書いて、担当へ `hc send` で知らせる所まで通った。およそ 7 分かかった。Gemini の枠は、5 時間の分が 97.86% から 92.51% へ、週の分が 98.71% から 97.38% へ減った。プランは Google AI Pro、モデルは Neon、effort は `high` である。このセルの Codex のレビュアーの課題は、2026-11-19 から 14 日で 690 件、2026-11-25 からの 7 日で 212 件だった。
39. 52,891 バイトの `AGENTS.md` のある worktree で、起動は止まらなかった。agy は、24,000 バイトの手前の行の区切り（このファイルでは 23,961 バイト）で切り、切った印を付けた。agy は `~/.agents/skills` を読む。Andon の skill 8 つと、外から入れた skill 2 つが見えた。ユーザーの置き場の `~/.gemini/AGENTS.md` を agy が読むことは、公式の文書に在る（事実 26）が、測っていない。
40. `agy conversations list` は、フォルダで絞らずに全部の会話を出す。出力は表だけで、旗は `--limit` と `--sort` の 2 つである。`--conversation <id>` での続きからの起動は通った。`--continue` は、会話のあるフォルダではそのフォルダの最新の会話を続け、会話の無いフォルダでは黙って新しい会話で始まった。会話とフォルダの対は、agy の置き場の 2 か所に在る。
    - `~/.gemini/antigravity-cli/cache/last_conversations.json` は、起動したフォルダのパスから、そのフォルダの最後の会話の id を引く JSON である。測りで使った 5 つのフォルダが、全部正しい id と対になっていた。
    - `~/.gemini/antigravity-cli/conversation_summaries.db` は SQLite のファイルで、表 `conversation_summaries` の 1 行が 1 つの会話である。列 `conversation_id` が会話の id、列 `workspace_uris` が `file://<起動したフォルダ>` の並び（JSON）である。測りで作った 6 つの会話は、全部がこの表で起動したフォルダと対になっていた。列 `last_modified_time` は、あとから数秒前の値に書き戻されることがあった。読み取り専用で開いても、SQLite は横のファイル（`-shm`）を書く。
    - 会話の本体は `~/.gemini/antigravity-cli/conversations/<id>.db` に在る。
    - 対話なし（`-p`）で作った会話は、どちらの記録でも対話の会話と見分けられない。
    - 対がいつ書かれるか（会話の始まりか、ターンの終わりか、agy が終わるときか）と、agy を急に止めたあとに対が残るかは、測っていない。
    - 入力の履歴（`history.jsonl`）は、会話の最初の入力に会話の id を持たない。agy が打つ command には、環境変数 `ANTIGRAVITY_CONVERSATION_ID` が渡る。
    - レビューを 1 回通した会話は、本体が 3.3 MB、作業の置き場（`brain/<id>/`）が 2.3 MB だった。同じセルの Codex の記録は、690 本で 890 MB（1 本およそ 1.3 MB）である。
41. `AGY_CLI_DISABLE_AUTO_UPDATE=true` があると、3 回起動してもバージョンは変わらなかった。無いと、対話の起動からおよそ 20 秒で、バイナリが同じフォルダの中で 1.5.22 に置き換わった。置き換えは、そのフォルダに書けることが前提である。image の aqua の置き場は役のユーザーの持ち物なので、書ける。image の中で置き換わるかと、変数なしの `agy --version` で更新が走るかは、測っていない。
42. agy のバイナリは、展開後 284 MB（283,603,680 バイト）である。配っている tar.gz は 105 MB である。同じセルで、Codex の置き場は 541 MB、Claude Code の 1 つのバージョン（2.1.334）は 417 MB だった。
43. release の tag は `v` が付かない（`1.5.21`）。aqua の registry は、`agy` の名前でリンクを置く。測った日に 1.5.22 が出た。
44. 公式の文書で確かめ直したこと。Enable Telemetry の項は agy の設定の画面（`/config`）に在る。設定ファイルにキーは無く、値はアカウントと一緒に保存される。フックには `SessionStart` があり、入力の JSON に会話の id が入る。置き場は `~/.gemini/config/hooks.json` である。フックが失敗したときの挙動は文書に無い。その回だけの設定を渡す旗 `--settings` は help に在り、文書には無い。`ANTIGRAVITY_CONVERSATION_ID` は文書に無い。資格情報をファイルに置くことも、事実 40 の 2 つの記録の形も、文書に無い。フックと `--settings` は、セルの本物では測っていない。
45. `andon` の Go の依存は 5 つで、SQLite を読むものは無い。image に `sqlite3` の command は無い。image には Python（3.14.10）が在り、標準の `sqlite3` で事実 40 の表を読めた。`andon` は今、実行のときに Python を呼んでいない。`andon` の言語を Go にしたオーナーの決定（design.md §6 問い 24）は、Python を「ランタイムが増える」で捨てている。
46. Andon の側で、改めに関わること（main `f9cdea1a`。名前と規則の変更が入ったあと）。レビュアーを `hc run` で起動する所は 2 つである。dispatcher の `runReviewer`（最初の起動と、上限で止まったときの付け替えが呼ぶ）と、`andon issue resume` である。`andon issue start` は、親の在るレビュアーの課題を断る。信頼を足す今の関数（`boot.Trust`）は、`andon boot` のほかに、`andon issue start`・`andon issue resume`・`andon design start` が起動のたびに呼ぶ。`andon boot` は、役が動いている間にも走る（`image/apply-main.sh`）。boot は dispatcher を import している。compose の volume の一覧は、`internal/boot/owners.go` の `HomeVolumes` と Dockerfile と揃える決まりで、Go の検査が突き合わせる（[ADR-0064](0064-tray.md)）。image の環境変数は、ssh のセッションには sshd の `SetEnv` で渡していて、`tests/sshd-env.sh` が Dockerfile の `ENV` と突き合わせる。起動の記録は、起動のたびに `<ハーネス> --version` を呼び手の環境で打つ（`internal/launch/launch.go`）。起動の記録の 1 行は、起動の時刻（`at`）と起動のしかた（`launch`）を持つ。

## 前提（同意済み。番号）

1. 置き換えではなく、足す。Codex のレビュアーは残る。
2. 既にある仕組みはそのまま使う。レビュアーの起動、依頼書、指摘の返し方、gate の数え方、レビュアーは 1 人ずつという決まりは変えない。
3. agy のレビュアーは Gemini のモデルに固定する。agy は Claude のモデルも選べるので、固定しないと「実装と別ブランド」が崩れる。
4. Codex も agy も必須にしない。セルによって、Claude と Codex、Claude と agy、その両方、の組み合わせになる。前のセルは、何もしなければ今のまま Codex で回る。
5. 担当は Claude Code が主のままである。

## 決めたこと（番号・日付・誰が決めたか・理由・捨てた案。あとから覆したら上書きせず下に足す）

1. **2026-12-02 範囲はレビュアーだけにする。レビュアーはプロジェクトごとに選び、Codex も agy も必須にしない。**（オーナーが決めた。Chief Engineer の推奨も同じだった）
   入るものは 4 つである。Gemini に固定した agy のレビュアー。プロジェクトごとの既定のレビュアーの設定。Codex にサインインしていないセルでもラインが回ること。上限で止まったときの付け替え先を、そのプロジェクトで使える別ブランドに広げること。
   理由: オーナーが要るのは、Claude が書いたものを別のモデルが読む網を、Codex の有無に縛られずに張れることである。担当は Claude Code のままでよい（前提 5）。
   捨てた案:
   - **agy を担当にも使えるようにする**: 担当のセッションの記録の読み方、トークンの計測、止まったときの起動し直しを agy 用に作ることになり、規模がおよそ倍になる。オーナーの要る所でない。
   - **設定だけで任意のハーネスを足せる仕組みを作る**: 安全の網と見張りの文は、ハーネスごとに本物で測らないと作れない。設定だけで足したハーネスは、網が弱いまま動く。4 つ目は、決めたこと 9 の表に 1 行を足す小さな PR で足す。

2. **2026-12-02 agy の認証は、Google アカウントのサインインだけにする。**（オーナーが決めた。Chief Engineer の推奨も同じだった）
   Gemini API のキーは、このテーマの範囲に入れない。
   理由: Claude Code と Codex と同じ形になり、プランの枠で動いて、従量の請求が出ない。資格情報は道具が自分の置き場に持ち、Andon は秘密をファイルに書かない今の決まりのままでいられる。
   引き受けるもの: 資格情報が OS の keyring に入るので、セルに keyring を用意する（決めたこと 11）。セルで動くかは測る（決めたこと 21）。動かなければ、結果を持ってオーナーに聞き直す。
   捨てた案: **API キーだけにする**、**両方をセルごとに選ぶ**。前者は、レビューの回数に応じて請求が増え、キーの置き場を決め直すことになる。後者は、両方の設計と実測が要る。

3. **2026-12-02 3 つ目のブランドの名前は `agy`、レビュアーのプロファイルは `agy-review` にする。**（Chief Engineer が決めた）
   `ledger.Brand` は、名前が `agy` で始まるプロファイルに `agy` を返す。起動の記録のハーネスの名前も `agy` である。
   理由: ブランドの名前は、今もハーネスの実行ファイルの名前（`claude`・`codex`）で、起動の記録はその名前でバージョンを聞いている。モデルの会社の名前にすると、名前と実行ファイルの対応を別に持つことになる。
   捨てた案: **`gemini` にする**。agy が動かすモデルを Gemini に固定する（決めたこと 4）ので意味は合うが、実行ファイルの名前と食い違う。`tests/schema.sh` が知らない名前の例に `gemini` を使っているので、その検査もそのまま残せる。

4. **2026-12-02 agy のレビュアーは Gemini のモデルに固定し、起動の直前に起動行を照らす。**（Chief Engineer が決めた。前提 3）
   dispatcher と `andon issue resume` は、agy のレビュアーを起動する直前に、hc の template の起動行を読み、行の全体を決めたこと 12 の形に照らす。合わなければ起動せず、template が無いときと同じ道で理由を知らせる。boot は同じ関数で照らし、合わなければ理由を 1 行出す。
   照らす形は行の全体である。起動行と、続きから起動する行のそれぞれを、決めたこと 12 の形と字で比べる。違ってよいのは、`--model` の値と `--effort` の値だけである。`--model` の値は `gemini` で始まり、英字の小文字・数字・`-`・`.` だけでできている。`--effort` の値は、agy が受ける 4 つのどれかである。ほかの字が 1 つでも違えば合わない。
   理由: agy は Pro 以上で Claude のモデルを選べる（事実 23）。gate はプロファイルの名前でブランドを決めるので、`templates.local/` の上書きで Claude のモデルを渡すと、Claude が Claude を読んだレビューが別ブランドとして数えられる。boot は hc の置き場のファイルを消さず、置き場は volume に残る（事実 11）ので、boot で書くのを止めるだけでは、前の回の template がそのまま使われる。起動の直前に、実際に走る行を照らせば、置き場に何が残っていても止まる。hc は行をシェルに渡すので、`--model` があるかだけを見る照らし方は、行をつないだ形で抜けられる。
   捨てた案: **boot が template を書かずに止める**（上の理由で止まらない）。**警告だけ出す**（気づかれないまま、安全の網が抜ける）。**`--model` の有無だけを見る**。
   引き受けるもの:
   - 起動したあとに端末で `/model` を打って替えることは防がない。レビュアーの端末に打つ役はいない。
   - `codex-review` と `claude-review` の起動行は、今と同じく照らさない。オーナーが `templates.local/` でほかのハーネスを起動する行に書き換えれば、gate は名前で別ブランドに数える。前からある穴で、このテーマでは塞がない。`templates.local/**` の変更は、今もオーナーがマージする。
   - 起動行の形は狭い。オーナーが変えられるのは、Gemini のモデルと effort だけである。ほかの引数を足すには、形を PR で広げる。

5. **2026-12-02 `agy-review` のモデルは Gemini 4 Neon、effort は上から 2 番目（`high`）にする。**（オーナーが決めた。Chief Engineer の推奨は、一番上の `xhigh` だった）
   理由: Neon は agy の既定で、選べる Gemini のうちコンテキストが一番大きい（512K）。effort を上げるとプランの枠が早く減る。どれだけ減るかは文書に無い。オーナーは、選択肢のうち「Neon の 1 つ下」（枠は長持ちするが、見落としを拾う力は下がる）を選んだ。
   引き受けるもの: Neon は Pro 以上のプランで使える（事実 23）。無料か Plus のアカウントのセルでは、オーナーが `templates.local/` で Hydrogen に書き換える。`codex-review` は一番強い effort（`max`）で動かしているので、agy のレビュアーの網は、それより 1 段粗くなる。枠の減り方は決めたこと 21 で測り、セルごとに `templates.local/` で effort を上げられる。
   捨てた案: **Neon の `xhigh`**（網は一番細かいが、枠が一番早く減る）。**Hydrogen**（どのプランでも動くが、一番小さいモデルである）。**測ってから決める**。

6. **2026-12-02 既定のレビュアーは、`project.json` の `chief_of_staff.reviewers` で決める。**（範囲はオーナーが決めた。形は Chief Engineer が決めた）
   値は、レビュアーのプロファイルの名前の並びである。先頭が既定で、後ろは上限で止まったときの付け替え先になる。キーが無ければ `["codex-review"]` として読む。
   理由: レビューを入れる条件（`review_when`）は、もう `project.json` にプロジェクトごとに書いてある。オーナーが書いて commit するファイルで、読む口もある。キーが無いときを今の値にすれば、前のセルは何も変わらない（前提 4）。
   細部:
   - 入れてよい値は、`claude-review` を除くレビュアーのプロファイルである。Claude はどのセルにもあるので、並びに書かなくても候補に入る（決めたこと 7）。
   - 空の並び、知らない名前、`claude-review`、同じ名前の重なりは、`project.json` を読む口が断る。schema は、重なりを除く 3 つを断る（schema の検査器は重なりを見る書き方を知らない）。
   - 読むのは、オーナーが commit した `project.json` である（`delegate.ReadProject`）。壊れている、オーナーの commit でない、commit していない、のどれかで読めないときは、キーが無いときと同じに `["codex-review"]` として読み、理由を 1 行出す。
   - gate の別ブランドの照合は、並びを読まない。並びが書き換えられても、同じブランドのレビューが数えられることは無い。
   捨てた案:
   - **セルに 1 つの設定ファイルに書く**: サインインはセルごとだが、セルに 1 つの設定の置き場が今は無い。プロジェクトが複数あるセルでは、同じ並びをそれぞれの `project.json` に書く。
   - **サインインしているハーネスを boot が見つけて、自動で選ぶ**: どれが選ばれたかがオーナーに見えない。サインインが切れた日に、黙ってレビュアーが替わる。
   - **既定を 1 つの値で持ち、付け替え先を別のキーにする**: 並びが 1 つあれば、両方が決まる。

7. **2026-12-02 レビュアーの選び方を 1 つの規則にし、課題を足す command がその値を書く。**（Chief Engineer が決めた。2026-11-23 の決定の記録の、既定の `reviewer` の値を改める。改めることは、オーナーが 2026-12-02 の最後の確かめで通した）
   候補の順は、担当のブランドで決まる。担当が Claude のときは、並びの順である。担当が Claude でないときは、`claude-review` が先で、そのあとに並びの順である。どちらも、担当と同じブランドの候補は除く。規則の値は、この順の先頭である。
   - 課題の予約キー `reviewer` に値があれば、今と同じくそれを使う。
   - 無ければ（`review` が `off` の課題）、読むときに規則の値を使う。
   - `ledger.DefaultSettings` は、`review` が `on` のとき、規則の値を書く。
   - `andon issue create` は、`review=on` を渡して `reviewer` を渡さなければ、規則の値を書く。`reviewer` を渡したときは、その値が候補に無ければ、候補を並べて断る。
   - `andon issue start` は、今と同じく、`review` が `off` でなければ `reviewer` を求める。無いときに出す選択肢を、候補の順に並べる。値が候補に無いときも、候補を並べて断る。
   理由: 予約キー `reviewer` が要るという今の決まり（事実 19）は変えない。変えるのは、既定の値を 2 択のコードでなく並びから引く所である。Chief of Staff は今、課題ごとに `reviewer=codex-review` を書いている。既定がプロジェクトごとになると、毎回 `project.json` を読んで書き写すことになり、写し間違いが起きる。command が書けば、写し間違いが無い。候補に無い値を断れば、Codex の無いセルで `codex-review` を書いた課題が、起動の前に止まる。
   引き受けるもの: 値は課題を足したときに決まる。並びをあとで書き換えても、もう足した課題の `reviewer` は変わらない。書き換えたあとは、Chief of Staff が動いている課題の `reviewer` を書き直す。運用の文書に書く。
   捨てた案:
   - **`reviewer` を任意にし、いつも読むときに並びから決める**: 2026-11-22 の決定の記録（`review` が `off` でなければ `reviewer` を求める）を覆すことになる。前のバージョンが `reviewer=codex-review` を書いた課題が、既定と食い違う値として起動の前の確かめに落ちる。
   - **Chief of Staff が `project.json` を読んで書く**。**既定を出す葉を足す**。
   やらないこと: 担当と同じブランドの `reviewer` を、起動のときに断ること。候補は担当と同じブランドを除くので、`andon issue create` と `andon issue start` を通る課題では起きない。あとで担当の `profile` を替えた課題では、今と同じく gate が数えないだけである。

8. **2026-12-02 上限で止まったレビュアーの付け替え先を、候補の順から選ぶ。付け替えは 1 回だけのままにする。**（Chief Engineer が決めた。2026-11-09 の決定の記録の、対で決める所を改める。改めることは、オーナーが 2026-12-02 の最後の確かめで通した）
   付け替え先は、決めたこと 7 の候補の順のうち、止まったプロファイルを除いた先頭である。無ければ、今と同じく Chief of Staff に知らせる。
   付け替えたあとのレビュアーがまた上限で止まったら、付け替えずに知らせる。もう付け替えたかは、レビュアーの課題のキー `fallback` に値が在るかで見る。dispatcher は今も、付け替えるときに `profile` と同じ 1 回の書き込みでこのキーを書いていて、書けなければ付け替えない。読むのは値が在るかだけで、値の文は読まない。2026-11-09 の決定の記録は、このキーを機械は読まないと書いている。そこを「在るかだけを dispatcher が読む」に改める。
   理由: 2026-11-09 の決定の考え方（別ブランドが保てるときだけ逃げる。同じブランドへは逃げない。逃げたことは kanban に残す。予約キー `reviewer` は書き換えない）は、そのまま残す。変えるのは、逃げ先を 2 つの対でなく候補の順から選ぶ所だけである。Codex と agy の両方を並びに書いたセルでは、片方の枠が尽きてもレビューが止まらない。
   もう付け替えたかを、動く値（並び・`reviewer`・担当の `profile`）から導くと、途中で書き換えられたときに誤る。並びの順を入れ替えた直後は、付け替えていないのに付け替え済みと読む。付け替えたあとに `reviewer` を書き直すと、2 回目の付け替えをする。付け替えたときに書いたキーは、並びや `reviewer` を書き換えても変わらない。
   引き受けるもの: レビュアーの課題のキー `fallback` を誰かが手で消すと、もう 1 回付け替える。害は付け替えが 1 回増えることで、別ブランドの照合は破れない。
   捨てた案: **候補の全部を順に試す**（2 つとも尽きることは稀で、そのときはオーナーに知らせるほうが早い）。**認証が切れたときも付け替える**（サインインしていないレビュアーを並びに書いた誤りが、黙って隠れる）。**レビュアーの課題の `profile` が規則の値と違うかで見る**（上の理由で誤る）。

9. **2026-12-02 ハーネスごとの違いを、コードの 1 つの表に集める。**（Chief Engineer が決めた）
   表は `internal/ledger` に置く。1 行は、ブランドの名前、プロファイルの名前の頭、セッションの id を起動のときに決めるか、続きからの起動で会話の id をどこから引くか、トークンの出所、画面の文の見分け（決めたこと 16）である。`Brand` はこの表から引く。2 択を前提にした 3 つの分岐（事実 6）は、ブランドごとの分岐に書き直し、知らないブランドは誤りにする。
   理由: 今は、3 つ目を足すと黙って Codex の道を通る所がある。agy のレビュアーが Codex のセッションの記録を探しに行く。表にしておけば、4 つ目は 1 行と、その行が指す用意（決めたこと 12〜17）で足せる。
   捨てた案: **分岐を 1 つずつ 3 択に直す**（次の 1 つで同じ洗い出しをもう一度することになる）。

10. **2026-12-02 agy は image に入れる。バージョンと checksum を固定し、自動更新を止める。**（Chief Engineer が決めた）
    `image/aqua/aqua.yaml` に `google-antigravity/antigravity-cli` をバージョンつきで足し、checksum を `image/aqua/aqua-checksums.json` に持つ。Codex と同じ入れ方である。agy を起動する葉（決めたこと 11）が `AGY_CLI_DISABLE_AUTO_UPDATE=true` を渡す。
    理由: 見張りの文と安全の網は、測ったバージョンでしか確かでない（Codex も 0.166.0 で測って固定している）。agy は 10 日に 8 回の release があり、放っておくと自分を更新する（事実 20・21）。image に固定すれば、どのセルも測ったバージョンで動く。
    引き受けるもの:
    - agy を使わないセルの image にも、およそ 100 MB のバイナリが入る。Codex も、使わないセルの image に入ったままにする。「必須にしない」は、サインインと設定を求めないことである。
    - オーナーが葉を通さずに `agy` を直に打つと、agy が自分を更新しうる。起動の記録にハーネスのバージョンが残るので、ずれは記録で分かる。更新が image のバイナリを書き換えるかは測る（決めたこと 21）。
    捨てた案: **公式の install script で入れる**（最新しか入らず、固定できない）。**使うセルだけがセルの `local/aqua.yaml` に足す**（image は軽くなるが、セルごとにバージョンがずれ、測っていないバージョンで動く）。

11. **2026-12-02 セルに keyring を 1 つ用意し、agy は葉 `andon agy run` を通して起動する。**（Chief Engineer が決めた。決めたこと 2 の帰結。keyring の仕組みは決めたこと 21 で測って確かめる）
    求める形は 4 つである。役の端末とオーナーのシェルから、同じ keyring が見える。セルを作り直しても、サインインが残る。agy を使わないセルでは、何も動かない。keyring を用意できないときは、agy を起動しない。
    葉 `andon agy run [agy の引数…]` を足す。打つと、D-Bus と keyring のデーモンが動いていなければ起動し、`DBUS_SESSION_BUS_ADDRESS`・`AGY_CLI_DISABLE_AUTO_UPDATE=true`・`AGY_CLI_OSC7501=on` を足して、agy に入れ替わる。何度打っても、同時に打っても、デーモンは 1 つしか起動しない。用意に失敗したら、agy を起動せず、理由を出して 0 でない終了コードで終わる。`agy-review` の起動行と、オーナーのサインインが、この葉を通す。
    細部（測る前の案。測った結果で、同じ形を満たす別の仕組みに替えてよい）:
    - image に D-Bus と、Secret Service を出す keyring のデーモンを apt で入れる。
    - keyring の置き場と `~/.gemini` を、`package/compose.yaml` の volume にする。
    理由: agy の資格情報は keyring にしか入らない（事実 22）。起動行の中の `$(…)` は、失敗してもシェルが先へ進む。keyring の用意を `$(…)` で渡す形にすると、失敗したとき、サインインの画面を出した agy が端末に残り、最初のメッセージがその画面に貼り付けられる。葉が agy に入れ替わる形なら、失敗は端末が終わることで分かり、dispatcher が今の道で知らせる。agy に渡す環境変数も 1 か所に集まり、オーナーが打つ command は `andon agy run` の 1 つになる。
    捨てた案: **`$(andon keyring env)` を起動行に書く**（上の理由）。**boot がどのセルでも起動する**（使わないセルでも動く）。**keyring を使わず、起動のたびにサインインする**（オーナーの手が毎回要る）。
    引き受けるもの: keyring のファイルは volume の上にあり、セルに入れる者は読める。Claude Code と Codex の資格情報のファイルと同じ扱いである。

12. **2026-12-02 `agy-review` の起動行の形を決める。**（Chief Engineer が決めた。値は決めたこと 21 で測って確かめる）
    `package/templates/agy-review.md` を足す。起動行と、続きから起動する行は、次の形である。
    ```
    env $(andon tools env) andon agy run --model <Gemini 4 Neon の id> --effort high --dangerously-skip-permissions
    s=$(andon issue session); env $(andon tools env) andon agy run --model <Gemini 4 Neon の id> --effort high --dangerously-skip-permissions --conversation "$s"
    ```
    本文は `codex-review` と同じで、worker skill を絶対パスで読ませ、その §6 に従わせる。
    理由: Codex のレビュアーも、承認を求めず sandbox なしで動かし、断るものを rules で引いている。agy でも同じ姿勢にする。確認を待つ画面が出ると、レビュアーは誰にも答えられずに止まる。
    捨てた案: **`--mode auto`**（sandbox が要る。業務のアカウントでは使えない）。**確認を求める既定のまま、許すものを `allow` に並べる**（並べ漏れた command で止まる）。

13. **2026-12-02 agy にも同じ安全の網を引き、検査が 3 か所を突き合わせる。**（Chief Engineer が決めた）
    断る command の一覧を `package/agy-settings.json` に持つ。中身は、Claude Code の deny と Codex の rules が断るものと同じである（`gh pr merge`・`gh pr comment`・`gh pr review`・`pgrep -f`・`pkill -f`）。boot は、この一覧を `~/.gemini/antigravity-cli/settings.json` の `permissions.deny` に足す。オーナーが書いたほかのキーは残す。
    `tests/package/04-gate-settings.sh` を、Claude Code・Codex・agy の 3 か所が同じ command の組を断ることを見る形に広げる。`package/gate.json` の `tier_c_paths` に `package/agy-settings.json` と `**/.gemini/**` を足す。
    理由: マージはオーナーか dispatcher がする。PR の会話欄には、どの役も書かない（[ADR-0058](0058-agents-stay-out-of-pr-conversation.md)）。この 2 つは、ハーネスが増えても同じに守る。
    引き受けるもの: 断れるのは command の頭の形だけである。Codex の rules と同じ限界である。agy のフックで引数まで見ることはしない。守る場所が増えるうえ、フックが落ちたときの挙動が文書に無い。

14. **2026-12-02 信頼の確認画面は、boot が前もって信頼済みにして出さない。**（Chief Engineer が決めた。効くかは決めたこと 21 で測る）
    boot は、Codex で信頼済みにしているのと同じ根（セルの repo と、kanban に載った repo の根）を、agy の設定の `trustedWorkspaces` に足す。
    理由: レビュアーの端末の作業フォルダは、セルの repo の中の、回ごとに新しいフォルダである（事実 12）。確認画面が出ると、毎回オーナーの手が要る。
    根を書いても子のフォルダに効かないときは、dispatcher が起動の直前にそのフォルダを足す形にする。どちらでも出るときは、実装を切らずにこのテーマに戻す（決めたこと 21）。

15. **2026-12-02 指示は boot が agy の置き場に作り、skill は起動の文で読ませる。**（Chief Engineer が決めた）
    boot は、環境メモと書き方とセルの指針をつないで `~/.gemini/AGENTS.md` を作る。Codex の `~/.codex/AGENTS.md` と同じ作り方である。24,000 バイトを超えたら、boot が理由を出して止める。
    skill は、レビュアーの最初のメッセージと template の本文が、worker skill のパスを名指して読ませる。今と同じである。agy の skill の置き場には何も置かない。
    理由: レビュアーが要るのは、依頼書と、worker skill の §6 と、環境の決まりである。依頼書は dispatcher が書き、差分の読み方も結果の返し方も入っている。
    引き受けるもの: Andon の repo の `AGENTS.md` は 52,891 バイトで、agy の 1 ファイルの上限を超える（事実 26）。agy がこれをどう扱うかは測る。読まれなくても、レビュアーは repo に書かないので、検査の回し方の決まりは要らない。

16. **2026-12-02 見張りの流れは変えず、画面の文の見分けにハーネスを渡す。**（Chief Engineer が決めた）
    端末の状態は、agy が OSC 7501 で報告したものを hc が持つ（事実 28）。何を見て何を知らせるかという dispatcher の見張りの流れは変えない。画面の文で見る関数（最後の行の切り出し、入力欄の印、使用量の上限・認証・プロバイダの障害の文）は、今はプロファイルを受けない。ハーネスを受ける形に直し、ハーネスごとの値を決めたこと 9 の表に持って、agy の値を測って足す。[dispatcher.md](../dispatcher.md) §2.4 の表に agy の列を足す。
    理由: 対話の端末のままなら、送り直し・止まったときの知らせ・上限の付け替えが、今の流れのまま効く。
    引き受けるもの: agy の状態の報告には開いている不具合がある（事実 28）。レビュアーはサブエージェントも裏の仕事も起動しない決まりなので、3 件のうち 2 件には当たらない見込みである。当たるかは測る。

17. **2026-12-02 agy のレビュアーも続きから起動し、会話の id は起動し直すときにフォルダから引く。**（Chief Engineer が決めた）
    `andon issue resume` は、agy のレビュアーの作業フォルダで agy の会話の一覧（`agy conversations list`）を引き、最新の会話の id で、続きから起動する行を打つ。会話が無ければ、今と同じく理由を出して止まり、オーナーの go で最初から起動し直す。
    理由: ADR-0012 決めたこと 7・8（続けられないときは止まる。レビュアーも同じ口の対象）を変えない。agy は起動のときに会話の id を決められない（事実 27）が、会話は起動したフォルダごとに持つ。一覧の出力は表で、フォルダで絞られるかは文書に無いので、測って読み方を決める（決めたこと 21 の P10）。レビュアーの作業フォルダは課題ごとに別なので、フォルダから引けば取り違えない。Codex も同じ形で引いている（事実 18）。
    捨てた案: **agy のレビュアーだけ、黙って最初から起動し直す**（ADR-0012 が捨てた形で、コンテキストを捨てたことに誰も気づかない）。**`agy --continue` で続ける**（会話が無いときの挙動が文書に無く、会話が在るかを先に確かめられない）。
    戻る条件: 会話の一覧を機械で引けないときは、ADR-0012 決めたこと 8 の例外をオーナーに聞く（決めたこと 21）。

18. **2026-12-02 agy のトークンとトレースは、最初のバージョンでは取らない。**（Chief Engineer が決めた）
    起動の記録のハーネスの名前に `agy` を足す。トークンの出所（`schema/measure.schema.json` の `source`）には足さず、agy の課題にはトークンの行を出さない。行が無いことが「記録なし」で、0 として数えない。
    理由: agy は OpenTelemetry を出さない（事実 29）。対話の会話の記録の形は公開されていない。レビュアーの枠はプランの中で、従量の請求が出ない。
    やらないこと: 会話の記録を読んでトークンを数えること。要るようになったら別のテーマにする。

19. **2026-12-02 約束の値に `agy-review` と `agy` を足す。**（Chief Engineer が決めた）
    レビュアーの `enum` の 3 か所に `agy-review` を、ハーネスの名前の `enum` の 2 か所に `agy` を足す。`schema/project.schema.json` に `chief_of_staff.reviewers` を足す。contract.md §2 の `reviewer` の行と、「起動の前の確かめ」「課題を足すとき」「command が足す担当の課題」の 3 つの項を、3 つの値と決めたこと 7 の規則に書き直す。
    前のバージョンの andon は、`chief_of_staff.reviewers` のキーがあるだけで `project.json` を読めない（事実 17）。セルを前のバージョンに戻すときは、キーごと消して commit し、動いている agy のレビュアーの課題を片付けてから戻す。CHANGELOG の「上げるときにすること」に書く。

20. **2026-12-02 README・運用の文書・skill の文を、選べる形に書き直す。**（Chief Engineer が決めた。ADR-0046 決めたこと 5 の、要るものの文を改める。改めることは、オーナーが 2026-12-02 の最後の確かめで通した）
    - README の要るものは、「自分の Claude Code のアカウント。独立レビューには、Codex か Google のアカウントのどちらか」にする。`README.md` と `README.ja.md` の両方を直す。
    - [operate.md](../operate.md) §6 に、次を足す。agy のサインインの手順（`andon agy run` を打ち、出た URL を手元のブラウザで開き、コードを貼る）。`project.json` の並びの書き方と、commit が要ること。並びを書き換えたあとに、動いている課題の `reviewer` を書き直すこと。Google アカウントの側で、利用のデータの設定を確かめること（事実 30）。
    - skill `independent-review` §2 を、決めたこと 7 の規則に書き直す。worker skill・Chief of Staff の手引き（`brief.md`・`cut.md`）・用語集の、プロファイルを 2 つと書いた所を直す。Chief of Staff は、既定と違うレビュアーに読ませたい課題にだけ `reviewer` を渡す。
    - design.md §2.7 のハーネスの行、[image.md](../image.md)、[dispatcher.md](../dispatcher.md) の §2.3 の表と §2.8、`process/states/reviewer.yaml` の付け替えの行と、そこから作り直す `docs/process/` を直す。
    - 葉 `andon agy run` を `internal/cli/leaves.go` の表に載せ、`docs/commands.md` と補完を作り直し、検証の地図に足す。
    - [ADR-0050](0050-external-compute.md) は提案のままで、「Gemini を動かすハーネスは Andon に無い」と書いている。その行に、この ADR を指す注を足す。

21. **2026-12-02 実装の前にセルの本物で測り、通らなければこのテーマに戻す。**（Chief Engineer が決めた）
    image と agy の受け入れ（決めたこと 10〜17）を切る前に、調べる課題で次を測る。agy と keyring の道具は、セルに一時に入れて測る（agy は aqua の一時の設定で、D-Bus と keyring は apt で。セルを作り直すと消える）。オーナーの手が 1 回要る（Google のサインイン）。
    | # | 測ること | 通る条件 |
    |---|---|---|
    | P1 | keyring | オーナーがサインインしたあと、hc の別の端末から `agy models` が通る。keyring のデーモンを止めて起動し直したあとも通る。keyring のファイルの置き場を控える |
    | P2 | 状態の報告 | hc の端末で起動した agy の状態が、`hc get` に `idle`・`working` で出る。レビューを 1 回通したあと `idle` に戻る |
    | P3 | 最初のメッセージ | hc が貼り付けた複数行の文が、1 つの入力として届き、動き出す |
    | P4 | 権限 | 確認なしで、作業フォルダの外（PR の head の worktree）を読め、`andon`・`gh pr diff`・`git`・`hc send` が通る。deny に書いた command は、引数が付いても断られる |
    | P5 | 信頼 | `trustedWorkspaces` にセルの repo の根を前もって書くと、その中の新しいフォルダで確認画面が出ない。出るなら、そのフォルダ自身を書けば出ないかを見る |
    | P6 | 画面の文 | 入力欄の印と、誤りの最後の行の形を控える。認証が無いときに、端末の状態が何になり、文がどこに出るかを控える。使用量の上限は、出せたら同じに控える |
    | P7 | モデル | `agy models` の一覧と、`--model`・`--effort` に渡す値を控える。Gemini のモデルの id が `gemini` で始まる。オーナーのプランで Neon の `high` が通る。枠が尽きたときに別のモデルへ自分で替わる設定が無いことを、設定の一覧で見る |
    | P8 | レビューの通し | worker skill の §6 を読み、指摘を書き、`andon issue submit` まで通る。かかった時間と、枠の減り方を控える |
    | P9 | 指示と skill | 24,000 バイトを超える `AGENTS.md` のある repo で、起動が止まらない。`~/.agents/skills` を読むかを控える |
    | P10 | 会話の一覧 | レビュアーの作業フォルダで `agy conversations list` を打つと、そのフォルダの会話の id が機械で読める形で出る。その id を `--conversation` に渡すと続きから起動する。会話の無いフォルダでは空になる |
    | P11 | 更新 | 葉が渡す変数があると、何度起動しても `agy --version` が変わらない。変数が無いときに、バイナリが書き換わるかを控える |
    P1・P2・P3・P4・P5・P7・P10 のどれかが通らなければ、image と agy の受け入れを切らず、結果を持ってこのテーマに戻す。P1 が通らないときは、認証の形（決めたこと 2）をオーナーに聞き直す。P10 が通らないときは、ADR-0012 決めたこと 8 の例外をオーナーに聞く。P6 の使用量の上限の文が取れなければ、今の正規表現（`usage limit`・`quota` など）のままにし、初めて起きた回の画面を控えて直す。
    理由: keyring・信頼・貼り付け・会話の一覧は、文書に答えが無い（事実 22・25・27）。ここが通らないと、決めたこと 11〜17 の形が変わる。名前と規則（決めたこと 3・6〜9・19）は agy の動きに依らないので、測る前に進められる。

22. **2026-12-02 測った結果で崩れた所だけを直す。範囲と、名前と規則と、価値の仮説は変えない。**（オーナーが決めた。Chief Engineer の推奨も同じだった）
    決めたこと 21 の 11 項目を測った。P5（信頼）と P10（会話の一覧）が通らず、P1（keyring）は通ったが前提が違っていた。直すのは、信頼の確認画面、会話の id の引き方、資格情報の置き場と image、事実の誤り 2 件（事実 22・30）、バイナリの大きさの数である。加えて、通った項目で分かった値に合わせる改めが 2 件ある（決めたこと 27 の Orchestrator と、決めたこと 30）。範囲（決めたこと 1）と、名前と規則（決めたこと 3・6〜9・19）と、価値の仮説は変えない。
    理由: 3 か所とも、測った事実（事実 31・35・40）で形が決まる。名前と規則は agy の動きに依らないので、測った結果で崩れていない。
    入口では、もう一度測る課題を挟まないことにも、オーナーの同意があった。反論のあとで測っていない点が見つかったが、オーナーは挟まないことを選び直した（決めたこと 32）。
    捨てた案:
    - **公式の文書に在る別の口を先に測って、そちらで作る**: その回だけの設定を渡す旗と、セッションの始まりのフックである（事実 44）。通れば、設定ファイルへの書き込みと、agy の記録の読みが要らなくなる。どちらも測っていない。測ってある形で足りる。
    - **agy のレビュアーは続きから起動しないことにする**: 作るものは減るが、[ADR-0012](0012-resume-and-worktree-home.md) 決めたこと 8 の例外になる。続きから起動できる（決めたこと 29）ので、例外は要らない。

23. **2026-12-02 認証の形は変えない。資格情報は agy が自分で置くファイルのままにし、セルに keyring を用意しない。**（Chief Engineer が決めた。決めたこと 2 の「引き受けるもの」と、決めたこと 11 の keyring を改める。認証の形をオーナーに聞き直さないことは、オーナーが 2026-12-02 の入口の確かめで同意した）
    認証は、Google アカウントのサインインだけのままである（決めたこと 2）。資格情報は、agy がセルで自分の置き場のファイルに置く（事実 31）。Andon はそのファイルを読まず、書かず、写さない。
    理由: 決めたこと 2 の理由は、そのまま成り立つ。資格情報は道具が自分の置き場に持ち、Andon は秘密をファイルに書かない。keyring は、agy がセルで使わないので、用意しても何にも使われない。決めたこと 21 は、P1 が通らないときに認証の形を聞き直すとしていた。P1 は通っていて、変わるのは置き場だけである。
    引き受けるもの: トークンのファイルは volume の上にあり、セルに入れる者は読める。Claude Code と Codex の資格情報のファイルと同じ扱いである。決めたこと 11 が keyring のファイルについて引き受けていたものと、変わらない。agy がファイルに置くことは公式の文書に無い（事実 44）。agy のバージョンを上げるときは、サインインが別の端末から見えることを測り直す。
    捨てた案: **keyring を用意して、agy に keyring を使わせる**。agy はコンテナを検出するとファイルに置くので、使わせる口が無い。

24. **2026-12-02 葉 `andon agy run` は作らない。agy に渡す変数は起動行に書き、自動更新を止める変数は image にも置く。**（Chief Engineer が決めた。決めたこと 11 の葉を覆し、決めたこと 10 の変数の渡し方を改める）
    `agy-review` の起動行は、`env` で 2 つの変数（`AGY_CLI_DISABLE_AUTO_UPDATE=true` と `AGY_CLI_OSC7501=on`）を渡して、`agy` を直に起動する（決めたこと 27）。Claude Code の起動行が、変数を行の中で渡しているのと同じ形である。
    image は、`AGY_CLI_DISABLE_AUTO_UPDATE=true` を、Dockerfile の `ENV` と、sshd の `SetEnv` の両方に置く。image のほかの環境変数と同じ置き方である（事実 46）。オーナーは、葉を通さずに `agy` を打ってサインインする。
    理由: 葉の仕事は、keyring のデーモンを 1 つだけ起動することと、用意に失敗したら agy を起動しないことだった。keyring が要らなくなり（決めたこと 23）、残るのは変数を 2 つ渡すことだけである。起動行は、起動の直前に行の全体を照らす（決めたこと 4）ので、変数が落ちた行では起動しない。葉を作らなければ、葉の表、command の一覧、補完、検証の地図に足すものが無くなる。
    自動更新を止める変数を image にも置く理由は 2 つある。オーナーが直に打つ `agy` で、バイナリが置き換わる（事実 41）。Andon も、起動の記録を書くたびに、起動行の外で `agy --version` を打つ（事実 46）。置き換わると、そのあとのレビュアーが、測っていないバージョンで動く。
    引き受けるもの: 変数を外して `agy` を打てば、更新は走る。起動の記録にハーネスのバージョンが残るので、ずれは記録で分かる。セルを作り直せば、image のバージョンに戻る。
    捨てた案: **葉を残して、変数を渡すだけにする**（1 行で済むことに、葉と検査と文書が要る）。**`andon tools env` に agy の変数を出させる**（この葉は全部のプロファイルが使い、端末の課題の道具の設定を出すものである）。

25. **2026-12-02 agy の 2 つの置き場を volume にする。D-Bus と keyring の道具は image に入れない。**（Chief Engineer が決めた。決めたこと 11 の細部を覆す）
    `package/compose.yaml` に、`~/.gemini` と `~/.config/antigravity` の volume を足す。volume の一覧を持つ 3 か所（compose、`internal/boot/owners.go` の `HomeVolumes`、Dockerfile の置き場を先に作る段）を揃える。`~/.config/antigravity` は、agy が作るときと同じ権限 0700 で作る。
    理由: セルを作り直しても、サインインと、会話の記録（決めたこと 29 が読む）と、設定が残る。Claude Code の `~/.claude` と Codex の `~/.codex` を volume にしているのと同じである。`~/.config/antigravity` は、agy がサインインのときにファイルを置く所で、秘密の置き場でもある（事実 31）。サインインに要るかは分かっていない。両方を volume にすれば、どちらでも残る。作り直したあとにサインインが残ることは、受け入れ条件 18 で見る。
    引き受けるもの: 会話の記録が volume に溜まる。レビュー 1 回で、およそ 5.6 MB だった（事実 40）。Codex の記録は 1 本およそ 1.3 MB なので、1 回あたりは Codex の 4 倍ほどである。掃除はしない（やらないこと）。

26. **2026-12-02 image に入れる agy は、測った 1.5.21 に固定する。**（Chief Engineer が決めた。決めたこと 10 の数を直す）
    `image/aqua/aqua.yaml` に `google-antigravity/antigravity-cli@1.5.21` を足す。tag に `v` は付かない（事実 43）。
    決めたこと 10 の「およそ 100 MB」は、配っている tar.gz の大きさだった。image に入るのは、展開後の 284 MB である。image に入れることは変えない。
    理由: 見張りの文と安全の網と、決めたこと 29 が読む記録の形は、測ったバージョンでしか確かでない。大きさは、image にもう入っている Codex（541 MB）と Claude Code（417 MB）より小さい（事実 42）。D-Bus と keyring の道具は、入れずに済む。
    バージョンを上げるときに測り直すもの: サインインが別の端末から見えること（事実 31）。信頼の確認画面が出ないこと（決めたこと 28）。会話の id が記録から引けること（決めたこと 29）。入力欄の印と最後の行の文（事実 36）。deny が効くこと（事実 34）。受け入れ条件 18 と同じ形で、セルの本物で見る。この一覧は image.md に書く（決めたこと 31）。
    捨てた案: **使うセルだけがセルの設定で入れる**（決めたこと 10 が捨てた理由のまま。セルごとにバージョンがずれる）。**初めて打ったときに aqua に入れさせる**（image は軽くなるが、レビュアーの端末で初めて打たれたときに、105 MB を取りに行く間に最初のメッセージが貼り付けられる）。

27. **2026-12-02 `agy-review` の起動行を、測った値で決める。Orchestrator のモデルは、起動の直前の照らしで断る。**（Chief Engineer が決めた。決めたこと 12 の行の形と、決めたこと 4 の照らす形を改める）
    起動行と、続きから起動する行は、次の形である。
    ```
    env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions
    s=$(andon issue session); env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions --conversation "$s"
    ```
    起動の直前の照らし（決めたこと 4）は、この 2 行と字で比べる。違ってよいのは、`--model` の値と `--effort` の値だけである。`--model` の値は、決めたこと 4 のとおり、`gemini` で始まり、英字の小文字・数字・`-`・`.` だけでできている。加えて、`gemini-pro-orchestrator` では始まらない。`--effort` の値は、`low`・`medium`・`high`・`xhigh` のどれかである。
    理由: モデルの id と effort の `high` は、測って通ったものである（事実 37）。`gemini-pro-orchestrator` で始まる 3 つは、ほかのエージェントを動かすモデルである。レビュアーはほかのエージェントを起動しない決まりで、agy の状態の報告には、裏のエージェントが動いているのに `done` を出す不具合が開いている（事実 28）。動かす先のモデルが Gemini に限られるかも、分かっていない。
    引き受けるもの:
    - 知らないモデルの id を渡すと、agy は断らずに既定の Gemini 4 Neon で動く（事実 36）。`gemini` で始まる書き間違いは、Gemini のままなので別ブランドは崩れない。動いたモデルが起動行と違うことは、画面でしか分からない。
    - モデルと effort の組が agy に在るかは、照らさない（事実 37）。無い組を書くと、agy が誤りを出して端末が終わり、今の見張りが知らせる。
    - agy の設定に、`gemini` で始まる名前のモデルを足して別の会社のモデルを指させることは、防がない。オーナーが `templates.local/` を書き換える穴（決めたこと 4 の引き受けるもの）と同じ扱いである。
    - この行の形（D-Bus を渡さず、template から最初のメッセージつきで起動する）での対話の起動は、測っていない（事実 31・33）。マージしたあとの検証で見る（決めたこと 32）。

28. **2026-12-02 信頼の確認画面は、レビュアーを起動する直前に、そのフォルダ自身を信頼済みに足して出さない。**（Chief Engineer が決めた。決めたこと 14 を改める）
    agy のレビュアーを `hc run` で起動する 2 つの所（dispatcher の `runReviewer` と `andon issue resume`。事実 46）は、`hc run` を打つ前に、レビュアーの作業フォルダを agy の設定の `trustedWorkspaces` に足す。足す関数は 1 つにし、どちらも同じ関数を呼ぶ。
    - `andon issue finish` は、agy のレビュアーの課題を片付けるときに、そのフォルダを並びから除く。除けなくても、片付けは止めない。
    - 根（セルの repo と、kanban に載った repo の根）は、決めたこと 14 のとおり足す。足す時は、Claude Code と Codex の信頼を足す時と同じである（boot と、起動の直前）。
    - agy の設定を書く所（deny を足す boot、根を足す所、フォルダを足す所、除く所）は、どれも同じ鍵を取り、一時のファイルに書いてから名前を替える。ほかのキーと、ほかのフォルダは残す。変わらないときは書かない。
    - 設定を読めないか書けないときは、`hc run` を打たず、起動に失敗したときと同じ道で理由を知らせる。
    - 足す関数は、dispatcher から呼べる所に置く。boot は dispatcher を import しているので、`internal/boot` には置けない（事実 46）。
    理由: 信頼は、親のフォルダから子に効かない（事実 35）。レビュアーの作業フォルダは、回ごとに新しい。フォルダ自身を書けば出ないことは測ってある。決めたこと 14 は、この形を「根を書いても効かないとき」の形として先に決めていた。片付けで除くのは、並びが課題の数だけ伸び続けないようにするためである。このセルでは、レビュアーの課題が 7 日で 212 件できる（事実 38）。
    引き受けるもの: 設定のファイルは agy も書く（オーナーが確認画面で信頼したときなど）。動いている agy が古い中身で書き戻すと、あとから足したフォルダが消えることがある。消えても、起動のたびに足し直す。それでも確認画面が出たときは、端末が `blocked` になり、今の見張りが Chief of Staff に知らせる（事実 32）。片付けで除きそこねたフォルダは、並びに残る。害は無い。
    捨てた案:
    - **その回だけの設定を渡す旗で、起動行から渡す**: 設定のファイルに書かずに済む。旗は公式の文書に無く、測っていない。旗で渡した設定が、ファイルの deny を置き換えないかも分かっていない（事実 44）。
    - **boot が、課題の置き場の下のフォルダを並びから除く**: boot は役が動いている間にも走り、信頼を足す関数は起動のたびにも呼ばれる（事実 46）。動いているレビュアーのフォルダを除くことになる。
    - **レビュアーの作業フォルダを、信頼済みの 1 つのフォルダにまとめる**: 作業フォルダが課題ごとに別であることに、続きからの起動（決めたこと 29）と端末のラベルが依っている。

29. **2026-12-02 agy の会話の id は、起動し直すときに agy の記録からフォルダで引く。ADR-0012 決めたこと 8 の例外は要らない。**（Chief Engineer が決めた。決めたこと 17 の引く先と、決めたこと 21 の「P10 が通らないときは例外をオーナーに聞く」を改める。例外が要らないことは、オーナーが 2026-12-02 の入口の確かめで同意した）
    `andon issue resume` は、agy のレビュアーの課題では、`~/.gemini/antigravity-cli/cache/last_conversations.json`（事実 40）を読み、レビュアーの作業フォルダのパスと字で同じキーの値を、会話の id として引く。次の 3 つが全部成り立てば、その id を kanban の `session` に書き、続きから起動する行を打つ。
    - id が UUID の形である。
    - 会話の本体のファイル（`conversations/<id>.db`）が在る。
    - 本体のファイルの最後に変わった時刻が、その課題の最後の「続きからでない起動」の時刻より新しい。起動の時刻は、起動の記録（`library/launches.jsonl`）のうち、起動のしかたが続きからでない最後の行の `at` である。起動の記録が無い課題では、この確かめを飛ばす。
    どれかが成り立たないか、記録が無い、JSON として読めない、フォルダのキーが無い、のどれかなら、今と同じく理由を出して 0 でない終了コードで止まる。オーナーの go で、`--fresh` で最初から起動し直す。読むのは、フォルダのキーと id だけである。記録には書かない。
    理由: [ADR-0012](0012-resume-and-worktree-home.md) 決めたこと 7・8（続けられないときは止まる。レビュアーも同じ口の対象）を、そのまま守れる。Codex のレビュアーも、起動し直すときに、Codex の記録から、作業フォルダが同じ最新の id を引いている（ADR-0012 決めたこと 11）。agy も同じ形になり、起動のときに足すものが無い。決めたこと 9 の表の、セッションの id を起動のときに決めない行の扱いのままである。
    この JSON は、agy が `--continue` で続ける会話を決めるのに使う対と見られる。`--continue` に足りなかったのは、会話が在るかを先に確かめる口である。Andon が自分で確かめて、id を名指して起動すれば、黙って新しい会話で始まることが無い（事実 36・40）。JSON なので、`andon` の今の依存だけで読める。
    本体のファイルの時刻を見るのは、`--fresh` で始めた新しい会話の対がまだ書かれていない間に止まると、対が前の会話を指したままになるからである。前の会話のファイルは、`--fresh` の起動より前から変わっていない。
    引き受けるもの:
    - 記録の形は agy の内部のもので、公式の文書に無い。バージョンを固定し（決めたこと 26）、上げるときに測り直す。形が変わって読めなくなったときは、黙って最初から動かず、止まる。
    - 対がいつ書かれるかは、測っていない（事実 40）。agy が急に止まったあとに対が無ければ、止まる。マージしたあとの検証（決めたこと 32）で、ターンを終えた会話の対が、急に止めたあとの JSON に無く、SQLite の表に在ると分かったら、直す課題で、引く先を表（`conversation_summaries` の `workspace_uris` と `conversation_id`）に替える。確かめる 3 つと、止まる条件は変えない。表は、Go のライブラリを足して読む。
    - レビュアーが自分の作業フォルダで `agy` を打つと、対がその会話に替わる（事実 40）。worker skill の「自分の作業フォルダでハーネスを起動しない」の行に、`agy` を足す（決めたこと 31）。
    捨てた案:
    - **agy が command に渡す環境変数を、レビュアーに控えさせる**: 測った課題の推奨だった。変数は公式の文書に無い（事実 44）。レビュアーが仕事の中で必ず打つ `andon` の command は無く、控えるための command を、起動の文で打たせることになる。モデルが打たなければ、続きから起動できない。
    - **セッションの始まりのフックで控える**: 公式の文書に在り、モデルに依らない。セルの本物で測っていない。フックが失敗したときの挙動が文書に無い。フックの置き場はセルに 1 つで、オーナーが打つ agy にも効く（決めたこと 22）。
    - **`--continue` で続ける**: 会話の無いフォルダで、黙って新しい会話で始まる（事実 40）。
    - **会話の一覧の表を読む**: フォルダが出ない（事実 40）。
    - **SQLite の表を、image の Python で読む**: 依存は増えないが、`andon` が実行のときに Python を呼ぶ最初の所になる。`andon` の言語を決めたオーナーの決定は、Python を捨てている（事実 45）。
    - **はじめから SQLite の表を、Go のライブラリで読む**: 依存が増える。JSON で足りる間は要らない。

30. **2026-12-02 boot は、agy の指示のファイルが上限を超えても止まらず、理由を 1 行出す。**（Chief Engineer が決めた。決めたこと 15 の「boot が理由を出して止める」を改める）
    boot は、`~/.gemini/AGENTS.md` をいつも書く。24,000 バイトを超えたら、後ろが切られることを 1 行出す。
    理由: agy は、上限を超えた `AGENTS.md` を断らず、上限の手前で切って読む（事実 39）。agy を使わないセルで、環境メモが伸びただけで boot が止まるのは、agy を必須にしない（前提 4）ことに合わない。今は 11,275 バイトである（事実 26）。
    引き受けるもの: agy が `~/.gemini/AGENTS.md` を読むことは、公式の文書に在るが、測っていない（事実 39）。マージしたあとの検証で見る（決めたこと 32）。読まなければ、直す課題で、`agy-review` の template の本文に、環境メモと書き方のパスを読ませる 1 行を足す。

31. **2026-12-02 運用の文書と image の文書と skill の直しを、測った結果に合わせる。**（Chief Engineer が決めた。決めたこと 20 の一部を改める）
    - [operate.md](../operate.md) §6 の agy のサインインの手順は、「セルのシェルで `agy` を打ち、出た URL を手元のブラウザで開き、コードを貼る」にする。利用のデータの設定は、「agy の設定の画面（`/config`）で Enable Telemetry を確かめる」にする（事実 44）。
    - 同じ節に、枠の減り方を測った値で書く（事実 38）。レビューの多いプロジェクトでは、agy だけを並びに書くと枠が足りなくなりうることと、並びに 2 つ書けば付け替わること（決めたこと 8）を書く。会話の記録が溜まる量（事実 40）も書く。
    - [image.md](../image.md) の信頼の表に、agy の列を足す。親のフォルダは子に効かないことと、起動の直前に足すこと（決めたこと 28）を書く。agy の起動行の変数を、起動行の節に書く。バージョンを上げるときに測り直すもの（決めたこと 26）を書く。
    - worker skill の、自分の作業フォルダで `claude`・`codex` を起動しないと書いた行に、`agy` を足す（決めたこと 29）。
    - 葉 `andon agy run` を葉の表と command の一覧に足すことは、やめる（決めたこと 24）。起動の記録の検査（`internal/launch/launch_test.go`）は、見本の起動行に葉の形を使っている。切る案 4 で、決めたこと 27 の形に直す。
    - README の要るものの文は、決めたこと 20 のままである。

32. **2026-12-04 測っていない 6 点は、先に測る課題を挟まず、マージしたあとの検証でまとめて見る。**（オーナーが決めた。Chief Engineer の推奨は、受け入れの実装の前に、調べる課題を 1 つ切って測ることだった）
    反論（下の「反論で直したこと」の 11）で、改めが依っている事実のうち、測っていないものが 6 つ見つかった。調べる課題は切らない。受け入れの実装（切る案 4）は、決めたこと 27〜31 の形のまま進める。6 点は、検証の課題（切る案 5、受け入れ条件 18）が、セルの本物で見る。
    | # | 見ること | 通る条件 | 通らないとき |
    |---|---|---|---|
    | P12 | template からの起動 | 検証のレビューを、dispatcher が template と最初のメッセージで起動する。D-Bus は渡らない。最初のメッセージが 1 つの入力として届き、動き出す | 今の送り直しの 1 回で届けば、通ったとする。それでも届かなければ、このテーマに戻す |
    | P13 | 急に止めたあとの対 | 最初のターンを終えたあとに、agy の process を KILL で止める。`andon issue resume` が会話の id を引き、続きから起動した agy が前のターンを覚えている | 対が JSON に無く SQLite の表に在れば、直す課題で、決めたこと 29 の引く先を表に替える。どちらにも無ければ、止まる形のままにする |
    | P14 | ターンの途中で止めたあと | 最初のターンの途中で KILL で止め、`andon issue resume` が続けるか止まるかを控える | 控えるだけである。引けなければ、決めたこと 29 のとおり止まる |
    | P15 | 同じフォルダの新しい会話 | `--fresh` で起動し直し、最初のターンを終えたあとに止める。`andon issue resume` が、前の会話でなく新しい会話を続ける | 前の会話を続けたら、このテーマに戻す |
    | P16 | ユーザーの指示のファイル | レビュアーの端末の返事で、`~/.gemini/AGENTS.md` に置いた文を agy が読んでいることを見る | 決めたこと 30 の引き受けるもののとおり、直す課題で template の本文に読ませる 1 行を足す |
    | P17 | バージョンと、動いている間の画面 | 検証を終えたあと、agy のバージョンが 1.5.21 のままである。動いている間の最後の行の画面を控える | 変わっていれば、直す課題で、起動の記録がバージョンを聞くときにも変数を渡す |
    理由: オーナーが選んだ。課題が 1 つ減る。
    引き受けるもの: 通らなかった点の直しは、受け入れの実装をマージしたあとになる。P12 か P15 が通らなければ、入れた実装を持ったまま、このテーマに戻る。検証が通るまでは、検証に使うプロジェクトのほかで、並びに `agy-review` を書かない（切る案 5）。
    入口の前提との関係: 入口でオーナーが同意した前提は、「3 か所とも、もう測ってある事実だけで形を決められる。もう一度測る課題は挟まない」だった。反論で、前半は成り立たなくなった（測っていない点が 6 つ在る）。後半は、オーナーがそのまま選んだ。
    捨てた案: **受け入れの実装の前に、調べる課題を 1 つ切って測る**（Chief Engineer の推奨だった。通らない点を、実装の前に形に入れられる。今のセルに agy のバイナリとサインインが残っていて、オーナーの手は要らない。課題が 1 つ増える）。

## 比べた案（構造）

| 案 | 中身 | 大きさ | リスク | 再利用するもの | 捨てるもの |
|---|---|---|---|---|---|
| 最小 | `agy-review` を値に足すだけ。既定は Codex のまま。課題ごとに `reviewer` を書く | 小。schema 5 か所と `Brand` と template | Codex の無いセルでは、Chief of Staff が全部の課題に書く。書き忘れると Codex を起動して止まる。付け替えは対のまま | 今の既定と付け替え | 無し |
| 選んだ案 | ブランドの表、プロジェクトの並び、候補の順からの付け替え、対話の端末の agy | 中。上に加えて、分岐の書き直し（`Brand` の呼び出し 17 行と、Claude かで分ける 10 行）、`SettingsOf` の呼び出し 21 か所に並びを渡すこと、boot の agy の段、keyring と葉 | keyring と信頼と会話の一覧が、測るまで分からない | 見張り・送り直し・付け替え・続きからの起動・gate の数え方 | 既定のコードへの固定、対の表 |
| 横から | agy を対話なし（`agy -p`）の、終わると消える端末で動かす | 中。見張りに、状態を報告しない端末の道を足す | レビュアーの見張りが 2 系統になる。止まったレビュアーに誰も入れない。送り直しが効かない | 終了コードと結果の JSON（トークンも取れる） | 画面の文の見分け、貼り付け、信頼の画面の心配 |
| 理想 | ハーネスを設定で登録する仕組み | 大 | 設定だけで足したハーネスは、安全の網が弱い | — | — |

選んだのは 2 つ目である。最小の案は、Codex を必須にしないという目的（前提 4）に届かない。横からの案は、agy が状態の報告に対応している（事実 28）ので要らない。決めたこと 21 の P2 か P3 が通らないときに、もう一度比べる候補にする。理想の案は、オーナーが範囲で外した（決めたこと 1）。

## 反論で直したこと

別のコンテキストの読むだけのサブエージェントに、この設計を壊させた（2026-12-02）。gate の別ブランドの照合が、並びや予約キーの書き換えで破れる道は見つからなかった。受け入れ条件の表は、規則の文だけから全部導けた。次は、指摘をコードに照らして直した所である。

1. **Gemini への固定を boot で守る形は、止まらなかった。** boot は hc の置き場のファイルを消さないので、前の回の template が使われる。`--model` の有無だけを見る照らし方は、行をつないだ形で抜けられる。起動の直前に行の全体を照らす形に替えた（決めたこと 4）。
2. **もう付け替えたかを動く値から導く形は、誤った。** 並びの入れ替え、`reviewer` の書き直し、担当の `profile` の付け替えの 3 つの場合で、付け替えを飛ばすか、2 回付け替える。dispatcher が付け替えのときに書くキーが在るかで見る形に替えた（決めたこと 8）。
3. **`reviewer` を任意にする案は、2 つの決定の記録を断らずに覆していた。** 2026-11-22 と 2026-11-23 の記録である。`reviewer` が要る決まりは残し、command が規則の値を書く形に替えた（決めたこと 7）。
4. **agy のレビュアーを黙って最初から起動し直す案は、ADR-0012 決めたこと 7・8 が捨てた形だった。** 会話の id をフォルダから引いて、続きから起動する形に替えた（決めたこと 17）。
5. **keyring の用意を起動行の `$(…)` で渡す形は、失敗しても agy が起動した。** 葉が agy に入れ替わる形に替えた（決めたこと 11）。サインインの command が自動更新を止める変数を渡していなかった点も、葉に集めて直した。
6. **信頼を測る場所が違っていた。** レビュアーの作業フォルダは worktree でなく kanban の置き場である。信頼済みにする根と、測る場所を直した（決めたこと 14、P5）。
7. **トークンの「記録なし」は、今の schema では行に書けなかった。** 行を出さない形に決めた（決めたこと 18）。
8. **バージョンを戻す手順が足りなかった。** 並びから値を外すだけでは戻らず、キーごと消す（決めたこと 19）。
9. **数を直した。** レビュアーの課題は 686 件（数えた時刻で増える）。2 択を前提にした分岐は 3 つ。レビュアーの値を字で持つコードは 8 行。
10. **直す文書と、切る案の順を直した。** `process/states/reviewer.yaml` と葉の表が漏れていた。agy の名前は最初の課題で足す。keyring が volume に残るかは、実測でなく image のあとの検証で見る。

測った結果で足した改め（決めたこと 22〜32）も、同じ日に、別のコンテキストの読むだけのサブエージェントに壊させた。agy の記録を実際に開かせ、文書の数を数え直させた。ADR-0012 決めたこと 7・8・11 と、この ADR の決めたこと 1・2・5 を、断らずに覆した所は見つからなかった。名前と規則（決めたこと 3・6〜9・19）の中身に触れる所も無かった。次は、指摘をコードと記録に照らして直した所である。

11. **測ったと書いた事実のうち、測っていないものが在った。** 最初のメッセージは、待っている agy に送って測っただけで、template から起動する道は測っていなかった。対話の起動は、どれも D-Bus を渡した状態だった。ユーザーの指示のファイルを読むことと、動いている間の画面と、effort の 3 つの値も、控えが無かった。事実 31・33・36・37・39 を直した。残りは、マージしたあとの検証で見る（決めたこと 32）。
12. **`--fresh` のあとで、前の会話を黙って続ける道が在った。** 同じフォルダに前の会話の対が残る。会話の本体のファイルの時刻を、最後の「続きからでない起動」と比べる確かめを足した（決めたこと 29）。
13. **会話の id を SQLite の表から Python で読む形は、前の決定に触れていた。** `andon` の言語を決めたオーナーの決定が、Python を捨てている。同じ対を持つ JSON が agy の置き場に在ったので、そちらから引く形に替えた（決めたこと 29、事実 40・45）。
14. **boot が課題の置き場の下のフォルダを並びから除く形は、動いているレビュアーに当たった。** boot は役が動いている間にも走り、信頼を足す関数は起動のたびにも呼ばれる。除くのを、課題を片付けるときに替えた。設定を書く所は、全部が同じ鍵を取ると決めた（決めたこと 28）。
15. **volume と環境変数は、書いた 2 か所では済まなかった。** volume の一覧は 3 か所を揃える決まりで、Go の検査が突き合わせている。image の環境変数は、ssh のセッションには sshd の設定で渡している。Andon 自身も、起動行の外で `agy --version` を打っていた（決めたこと 24・25、受け入れ条件 16、切る案 3）。
16. **数を直した。** レビュー 1 回の会話は、およそ 5.6 MB である（6 つの会話の平均の 1.5 MB を、レビュー 1 回と書いていた）。指示のファイルを切る所は、23,961 バイトでなく、24,000 バイトの手前の行の区切りである。大きさの単位を揃えた（Codex は 541 MB）。D-Bus と keyring を入れない分だけ「見込みより軽い」と書いた文は、消した。
17. **照らす形の言い直しで、モデルの名前に使える字の決まりが落ちていた。** 決めたこと 27 に書き戻した。モデルと effort の、agy に無い組が照らしを通ることも、引き受けるものに書いた。
18. **受け入れ条件に無い決まりが在った。** id の形、読めない JSON、記録を書き換えないこと、片付けで除くことを、受け入れ条件 13・20 に足した。バージョンを上げるときに測り直す一覧の置き場を決めた（決めたこと 31）。
19. **並行する変更と、同じ ADR の索引の行がぶつかった。** 中身は食い違わない。名前と規則の変更が先に入ったので、この改めの側で、索引の行を合わせ直した。

## やらないこと（範囲の外。理由）

- **agy を担当にすること。** 決めたこと 1。
- **設定だけで任意のハーネスを足す仕組み。** 決めたこと 1。
- **Gemini API のキーで動かすこと。** 決めたこと 2。
- **2 人のレビュアーに同時に読ませること。** ADR-0032 決めたこと 8（レビュアーは 1 人ずつ）を覆さない。
- **agy のトークンとトレースを取ること。** 決めたこと 18。
- **`codex-review` と `claude-review` の起動行を照らすこと。** 決めたこと 4 の引き受けるもの。
- **Codex を image から外すこと。** 入っていても、サインインしなければ使われない。外すのは、image の作りを変える別の話である。
- **サインインしているかを前もって確かめる検査。** サインインしていないレビュアーを起動すると、今と同じく、認証の誤りとして Chief of Staff に届く。
- **`claude-review` の中身を変えること。** Claude 以外が書いたものを Claude が読む形は、今のままである。
- **agy の会話の記録を掃除すること。** レビュー 1 回でおよそ 5.6 MB 溜まる（事実 40）。Codex と Claude Code の記録も、今は掃除していない。3 つをまとめて扱う別の話である。
- **親の無い課題に `agy-review` を書いて起動すること。** `andon issue start` は、親の無い課題のレビューのプロファイルを断らない（事実 46）。この道は、信頼を足さず、起動行も照らさない。gate はレビューに数えないので、塞がない。
- **agy のフックと、その回だけの設定を渡す旗を使うこと。** 決めたこと 22。測っていない。
- **セルに keyring と D-Bus を用意すること。** 決めたこと 23。

## 受け入れ条件（テストできる形。どの継ぎ目でテストするかを先に）

継ぎ目は 4 つである。Go の検査（偽の `hc` と偽の kanban を `PATH` に置く）。`tests/package.sh` の節と `tests/schema.sh`。CI の docker のある runner で回る `tests/image.sh`。セルの本物で測る調べる課題と、マージしたあとの検証の課題。証拠は、走らせた command と出力のパスを報告に書く。前もって用意した出力と、確かめる継ぎ目を偽物に置き換えた検査は証拠にしない。

1. `ledger.Brand` は、`agy-review` に `agy` を、`codex-review` に `codex` を、`claude-review`・`sonnet`・`fable` に `claude` を返す。証拠: `go test ./internal/ledger/...` の検査の名前と出力。（決めたこと 3・9）
2. Claude の担当の課題に、dispatcher が作った `agy-review` のレビュアーの課題があると、gate の照合はレビューに数える。`codex-review` も数える。`claude-review` は数えない。並びをどう書いても、この 3 つは変わらない。証拠: 同上。（決めたこと 3・6）
3. 規則の値は次のとおりになる。Claude の担当で、並びが `["agy-review"]` なら `agy-review`、並びが無ければ `codex-review`、並びが `["codex-review", "agy-review"]` なら `codex-review`。Codex の担当では、並びに依らず `claude-review`。`reviewer=agy-review` を書いた課題では、並びに依らず `agy-review` が使われる。証拠: 同上。（決めたこと 6・7）
4. `project.json` の `chief_of_staff.reviewers` が、空の並び・知らない名前・`claude-review`・同じ名前の重なりのとき、読む口が理由の文を出して断る。schema は、重なりを除く 3 つの入力を断る。`project.json` が読めないとき、並びは `["codex-review"]` として読まれ、理由が 1 行出る。証拠: `go test ./internal/delegate/...` と `tests/schema.sh` の出力。（決めたこと 6・19）
5. 並びが `["agy-review"]` のプロジェクトで、`andon issue create` に `review=on` を渡して `reviewer` を渡さないと、課題に `reviewer=agy-review` が書かれる。`reviewer=codex-review` を渡すと、候補を並べた文を出して断り、課題を足さない。`andon issue start` は、`reviewer` が `codex-review` の課題を、候補を並べた文を出して断る。`ledger.DefaultSettings` が書く `reviewer` も `agy-review` になる。証拠: `go test ./internal/issue/...` と `go test ./internal/ledger/...` の検査の名前と出力。断る検査は、理由の文まで照らす。（決めたこと 7）
6. 付け替え先は次の表のとおりになる。証拠: `go test ./internal/dispatcher/...` の検査の名前と出力。（決めたこと 8）
   | 担当 | 止まったレビュアー | 並び | 付け替え先 |
   |---|---|---|---|
   | Claude | `codex-review` | `["codex-review", "agy-review"]` | `agy-review` |
   | Claude | `agy-review` | `["codex-review", "agy-review"]` | `codex-review` |
   | Claude | `codex-review` | 無し | 無し（知らせる） |
   | Claude | `agy-review` | `["agy-review"]` | 無し（知らせる） |
   | Codex | `claude-review` | `["codex-review", "agy-review"]` | `agy-review` |
   | Codex | `claude-review` | 無し | 無し（知らせる） |
   | Codex | `codex-review` | 無し | `claude-review` |
7. 付け替えたあとのレビュアーがもう一度上限で止まると、付け替えずに知らせる。次の 2 つの場合も正しく動く。レビュアーが動いている間に並びの順を入れ替えても、1 回目の付け替えは起きる。付け替えたあとに元の課題の `reviewer` を書き直しても、2 回目の付け替えは起きない。証拠: 同上。（決めたこと 8）
8. レビュアーの `enum` の 3 か所が `agy-review` を通し、知らない値を落とす。ハーネスの名前の `enum` の 2 か所が `agy` を通し、`gemini` を落とす。証拠: `tests/schema.sh` の出力。（決めたこと 19）
9. `package/templates/agy-review.md` の起動行と続きから起動する行が、決めたこと 27 の 2 行と字で同じである。証拠: `go test ./internal/tools/...` の検査の名前と出力。（決めたこと 12・24・27）
10. 起動の直前の照らしは、次の行を断り、理由を知らせて、`hc run` を打たない。`--model` が Claude のモデルの行。`--model` が 2 つある行。`;` で 2 つ目の command をつないだ行。2 つの変数のどちらかが無い行。`--model` が `gemini-pro-orchestrator` で始まる行。`--effort` が 4 つの値の外の行。`--model` に大文字か空白を含む行。`--model gemini-4-hydrogen --effort xhigh` に書き換えた行は通す。hc の置き場に前の回の合わない template が残っていても、断る。証拠: `go test ./internal/dispatcher/...` と `go test ./internal/issue/...` の検査の名前と出力。偽の `hc` に `run` が渡らないことを見る。（決めたこと 4・27）
11. boot は、agy の設定に deny の一覧と、根の `trustedWorkspaces` を足し、前からあるほかのキーと、ほかのフォルダを残す。2 回走らせても同じ中身になり、2 回目は書き換えない。`~/.gemini/AGENTS.md` を作り、24,000 バイトを超える入力でも書いて、理由を 1 行出し、0 で終わる。合わない `agy-review` の template があると、理由を 1 行出す。証拠: `go test ./internal/boot/...` の検査の名前と出力。（決めたこと 4・13・14・15・28・30）
12. Claude Code の deny・Codex の rules・agy の deny が、同じ command の組を断る。agy の一覧から 1 行を消した写しで、検査が落ちる。証拠: `bash tests/package.sh` の、その節の名前と出力。（決めたこと 13）
13. agy のレビュアーの課題を `andon issue resume` に渡すと、Codex のセッションの記録を探さず、検査が一時の HOME に置いた agy の記録（事実 40 の JSON と、会話の本体のファイル）から id を引いて、kanban の `session` に書き、続きから起動する template を打つ。次のときは、どれも理由の文を出して 0 でない終了コードで止まり、`hc run` を打たず、kanban を変えない。記録のファイルが無い。JSON として読めない。作業フォルダのキーが無い。値が UUID の形でない。会話の本体のファイルが無い。本体のファイルの時刻が、起動の記録の最後の「続きからでない起動」より古い。作業フォルダが別のフォルダの名前の頭に当たるだけのキー（`…/A-0001` と `…/A-00012`）は引かない。続きから起動した行だけが起動の記録の最後に在っても、その前の「続きからでない起動」の時刻で比べる。検査の前後で、agy の記録のファイルの中身と時刻が変わらない。`--fresh` なら最初から起動する。知らないブランドは誤りになる。証拠: `go test ./internal/issue/...` の検査の名前と出力。断る検査は、理由の文まで照らす。（決めたこと 9・17・29）
14. agy のレビュアーの課題は、計測でトークンの行を持たず、0 として数えられない。起動の記録のハーネスの名前は `agy` になる。証拠: `go test ./internal/measure/...` と `go test ./internal/launch/...` の検査の名前と出力。（決めたこと 18）
15. 取り下げた（決めたこと 24。葉 `andon agy run` を作らない）。
16. image の中で `agy --version` が `1.5.21` を返す。コンテナの環境と、ssh のセッションの両方で、`AGY_CLI_DISABLE_AUTO_UPDATE` が `true` である。`~/.gemini` と `~/.config/antigravity` が在り、役のユーザーの持ち物で、`~/.config/antigravity` の権限は 0700 である。`package/compose.yaml` が、その 2 つを volume にしていて、`HomeVolumes` と揃っている。証拠: CI の `tests/image.sh` の出力と、`bash tests/sshd-env.sh` の出力と、`go test ./internal/boot/...` の volume の一覧を突き合わせる検査の名前と出力。（決めたこと 10・24・25・26）
17. 決めたこと 21 の表の P1〜P11 を、セルの本物で測る。証拠: 打った command と、画面を控えたファイルのパス。P1 のサインインは、オーナーがする（`manual`）。（決めたこと 21。2026-12-02 に測り終えた。結果は「測って分かった事実」）
18. マージしてセルを作り直し、オーナーがサインインし直す。そのあとセルをもう一度作り直しても、サインインが残っている。並びを `["agy-review"]` にしたプロジェクトで、Claude が書いた PR のレビューを 1 回通す。信頼の確認画面が出ずに、dispatcher が渡した最初のメッセージが届き、レビュアーの結果が担当に届き、gate の記録の `review.state` が `current` になる。決めたこと 32 の表の P12〜P17 を、同じ検証の中で見る。別のレビューを 1 回、最初のターンが終わったあとに agy の process を KILL で止め、`andon issue resume` で続きから起動する。前のターンを覚えていることを、端末の返事で見る。同じ課題を `--fresh` で起動し直し、最初のターンのあとに止めて、`andon issue resume` が新しい会話を続けることを見る。ターンの途中で止めたときの結果と、レビュアーがユーザーの指示のファイルを読んでいるかと、動いている間の最後の行の画面を控える。検証を終えたあと、`agy --version` が `1.5.21` を返す。証拠: 検証の課題の報告の、課題の id と gate の記録のパスと、端末の画面を控えたファイルのパスと、P12〜P17 の結果の表。サインインが残っているかは、オーナーが見る（`manual`）。（決めたこと 3・6・12・16・23・25・28・29・32）
19. 決めたこと 19 と 20 に挙げた文書と skill が、決めたこと 31 の改めを入れた形で直っている。`docs/process/` は `process/` から作り直しても変わらない。証拠: 直した節の見出しと、`tests/run --changed` の出力。（決めたこと 19・20・31）
20. agy のレビュアーを `hc run` で起動する所（dispatcher の最初の起動、上限で止まったときの付け替え、`andon issue resume`）は、`hc run` を打つ前に、レビュアーの作業フォルダを agy の設定の `trustedWorkspaces` に足す。前からあるほかのキーと、ほかのフォルダは残る。もう在るフォルダでは、ファイルを書き換えない。設定が JSON として読めないときと、書けないときは、`hc run` を打たず、理由を知らせる。Codex と Claude のレビュアーでは、agy の設定に触らない。フォルダを足す 2 つの起動と、根を足す boot を同時に走らせても、全部のフォルダが残る。`andon issue finish` は、agy のレビュアーの課題のフォルダを並びから除き、ほかのフォルダは残す。除けないときも、片付けは終わる。証拠: `go test ./internal/dispatcher/...` と `go test ./internal/issue/...` の検査の名前と出力。偽の `hc` が `run` を受けた時点で、設定にフォルダが在ることを見る。（決めたこと 28）

## 価値の仮説

1. 誰の何が変わるか: Codex を使わないセルのオーナーが、Claude が書いた PR に、別のモデルの独立レビューを付けられる。Codex と agy の両方を使うセルでは、片方の枠が尽きてもレビューが止まらない。
2. 見る信号: kanban の記録である。`profile` が `agy-review` のレビュアーの課題の数と、そのうち結果を返した数と、レビュアーの端末について Chief of Staff に届いた `error`・`blocked`・`finished` の通知の数を数える。
3. 見る日: 2027-01-06。受け入れの実装が年内に入る見込みで、その 2 週間あとである。
4. 誰が要るか: オーナーが、セルで Google にサインインし、プロジェクトの並びに `agy-review` を書く。
5. 効いたとどう分かるか: `agy-review` のレビューが 20 回以上あり、その 9 割以上が、オーナーの手なしで結果を返している。
6. 何があれば止めるか: レビューの 2 割を超えて、端末の通知でオーナーの手が要った。または、セルを作り直すたびにサインインが消える。どちらかなら、並びから `agy-review` を外し、対話なしで動かす案（比べた案の「横から」）をもう一度比べる。

## 依頼書に切る案（縦に薄く・依存だけ。切るのは Chief of Staff）

1. **名前と規則。** ブランドの表（`agy` の行を含む）、プロジェクトの並び、選び方と command が書く値、付け替え、schema の値、contract.md、skill の選び方の文。決めたこと 3・6・7・8・9・19 と、決めたこと 20 のうち skill と dispatcher.md §2.8 と `process/states/reviewer.yaml`。受け入れ条件 1〜8 と 14。依存は無い。この課題が入ってから 4 が入るまでの間、並びに `agy-review` を書くと、template が無いという理由でレビュアーを起動できない。skill に触れるので、レベル C のパスに当たる。
2. **agy をセルの本物で測る（調べる課題）。** 決めたこと 21。受け入れ条件 17。オーナーのサインインが 1 回要る。依存は無い。1 と並べて進められる。2026-12-02 に測り終えた。
3. **image と volume。** agy を 1.5.21 で image に入れ、自動更新を止める変数を image に置き、agy の 2 つの置き場を volume にする。葉も、D-Bus と keyring の道具も入れない。決めたこと 10・24・25・26。受け入れ条件 16。依存は無い。触れるのは、`image/aqua/`、`image/Dockerfile`、`image/sshd_config.d/`、`package/compose.yaml`、`internal/boot/owners.go` と、それを見る検査である。`image/**` と `package/compose.yaml` に触れるので、オーナーがマージする。入ったあと、オーナーがセルを作り直し、`agy` を打ってサインインし直す（今のサインインは volume に無いので、作り直すと消える）。
4. **agy のレビュアーを受け入れる。** template、起動の直前の照らし、boot の agy の段、安全の網、起動の直前に信頼を足すこと、見張りの文、続きからの起動、README と運用の文書。決めたこと 4・5・12〜17 と、決めたこと 20 の残りを、決めたこと 27〜31 の改めを入れた形で。受け入れ条件 9〜13 と 19・20。1 のあと（1 は入っている）。3 とは並べて進められる（Go の検査は、偽の `hc` と一時の HOME で回る）。`package/gate.json` と `package/templates/` に触れるので、レベル C のパスに当たる。大きければ、続きからの起動（決めたこと 29。受け入れ条件 13）を別の課題に分けてよい。
5. **検証と観察。** 受け入れ条件 18 と、価値の仮説の観察の課題。3 と 4 をセルへ当て、オーナーがサインインし直したあと。検証は、決めたこと 32 の表の 6 点も見る。通らなかった点は、表の「通らないとき」のとおり、直す課題に切るか、このテーマに戻す。検証が通るまでは、検証に使うプロジェクトのほかで、並びに `agy-review` を書かない。

1 は、この改めより先に main に入った。この改めは、1 が直した決定の索引の行（3・6・7・8・9・19・20）を残して、その上に足している。

## 開いている問い（残った問い。決断の種類つき）

無し。

## 出典

- オーナーの発言: 2026-12-02（「codexのレビュアーをagy(gemini)にもできるようにしたい」と、入口の確かめへの答え）。同じ日の、測った結果で直すテーマの入口の確かめへの答え（言い直しと前提への同意、範囲）と、2026-12-04 の出口の答え（測っていない点を先に測らないことと、最後の確かめへの「決めた」）。
- agy をセルの本物で測った結果（2026-12-02。agy 1.5.21。中身は「測って分かった事実」に写した）。
- repo の中: [contract.md](../contract.md) §2、[dispatcher.md](../dispatcher.md) §2.3・§2.4・§2.8・§5、[design.md](../design.md) §1.10・§2.7、[image.md](../image.md)、[operate.md](../operate.md) §6、[2026-11-09 の決定の記録](../decisions/2026-11-09-reviewer-allowance-fallback.md)、[2026-11-22 の決定の記録](../decisions/2026-11-22-issue-start-refuses-unset-settings.md)、[2026-11-23 の決定の記録](../decisions/2026-11-23-commands-write-default-settings.md)、[ADR-0001](0001-skills-distribution.md)、[ADR-0005](0005-cell-repo.md)、[ADR-0012](0012-resume-and-worktree-home.md)、[ADR-0032](0032-shorten-time-to-merge.md)、[ADR-0046](0046-readme-for-first-time-readers.md)、[ADR-0050](0050-external-compute.md)、[ADR-0058](0058-agents-stay-out-of-pr-conversation.md)、[ADR-0064](0064-tray.md)、[design.md](../design.md) §6 問い 24。
- agy の公式の文書（2026-12-02 に読んだ）: https://antigravity.google/docs/install 、 https://antigravity.google/docs/models 、 https://antigravity.google/docs/plans 、 https://antigravity.google/docs/permissions 、 https://antigravity.google/docs/settings 、 https://antigravity.google/docs/rules 、 https://antigravity.google/docs/hooks 、 https://antigravity.google/docs/cli/reference 、 https://antigravity.google/docs/cli/conversations 、 https://antigravity.google/docs/cli/headless 、 https://antigravity.google/docs/cli/troubleshooting 、 https://antigravity.google/docs/changelog
- agy の release と不具合の報告: https://github.com/google-antigravity/antigravity-cli/releases 、 https://github.com/google-antigravity/antigravity-cli/issues
- 端末の状態の報告（OSC 7501）: https://herdr.dev/core
