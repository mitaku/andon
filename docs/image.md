# Base image のビルド

`image/Dockerfile` は Ubuntu 24.04 に備品と `package/`（`/opt/andon`）を焼く。CLI は `image/aqua/` のバージョンと checksum で固定し、プロジェクトの言語の道具は mise で管理する。image が持つのは mise 本体と、PATH に入れた shims の置き場（`~/.local/share/mise/shims`）までで、言語の道具のバージョンも mise の既定の設定も焼かない（[ADR-0063](adr/0063-language-tools-on-volume.md)）。バージョンの正は案件の repo の `mise.toml` で、Andon が役の端末を起動する前にその worktree で `mise install` を打つ。入れた道具はセルの compose の volume `mise`（`~/.local/share/mise`）に置くので、作り直しでも残る（掃除の手は [operate.md](operate.md) の「言語の道具の volume」）。`mise.toml` の無い所（一時の置き場・repo の外へ展開した検査）では、役の端末と gate の検査だけが、自分の worktree の `mise.toml` を `MISE_SYSTEM_CONFIG_FILE` で引く。オーナーの対話のシェルと Chief of Staff の端末では、repo の外で打った `go` はバージョンが決まらずに落ちる。Claude Code はバージョンつきのバイナリを直接取得し、固定 SHA-256 を確認してから配置する。バージョンと checksum の出典は [公式 manifest](https://downloads.claude.ai/claude-code-releases/2.1.322/manifest.json)。セル固有の設定と起動処理は boot（`andon boot`。[operate.md](operate.md)）が起動のたびに足す。

## ローカルで確かめる

Docker（BuildKit 対応）を用意する。

```sh
bash tests/image.sh
```

焼く手順は `image/build.sh <andon の checkout> <tag>` の1本だけ。`tests/image.sh`（CI も）とセルの `bin/bootstrap rebuild --from`（[operate.md](operate.md) の 3）が同じものを打つ。要るのは docker と bash だけ。焼いた元の commit（汚れた checkout なら末尾に `-dirty`）を label `org.opencontainers.image.revision` に付ける（`bin/bootstrap status` が出す）。

kanban の CLI `kanban`（`cmd/kanban/`。P3c）と `andon`（`cmd/andon/`）は、`image/Dockerfile` の最初の段 `bin`（golang の image。バージョンは `mise.toml` の go と揃え、`tests/image.sh` が確かめる）で linux の静的バイナリに焼き、`/usr/local/bin/kanban`・`/opt/andon/bin/andon` に COPY する（`/usr/local/bin/andon` はそこへの symlink）。`kanban --version` は commit の先頭12文字。別名 `deck` は置かない。最後の段で、焼いた元の commit と `/opt/andon` の中身の digest を `/opt/andon/version.json` に焼く（`andon package stamp`）。`image/build.sh` が commit の時刻（UNIX 時刻の秒）を渡したときは、`commit_time` も焼く。ホストの `bin/bootstrap host-install` が、別のセルの置いた手元の部品と新しい古いを比べるのに読む（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 4）。`andon version` がそれを読み、パッケージの commit と、中身がその commit と食い違うか（手で書き換えた・汚れた checkout から焼いた）を JSON で返す（[ADR-0028](adr/0028-improvement-loop.md) P0-1）。private release の取得や取得用 token は使わない（オーナーの決定 2026-11-05、decisions.md §9）。ホストは同じ `andon` を image から取り出して使う（[operate.md](operate.md) の 2）。

テストは `andon:test` を作り、ネットワークを切ったコンテナで `/opt/andon`・`andon help` と主要な CLI を確かめる。同じ image の actionlint・ghalint・pinact で `.github/workflows/` の全部の workflow の構文・権限・固定 SHA も検査する。対話の bash（`bash -ic`・`bash -lic`）で補完・`HISTFILE`・プロンプト・fzf のキー割り当てが効くことと、`rg`・`fzf`・`jq` が動くことも見る。続けてセルを立てる道を通す: image から取り出した `andon` で `andon cell init` → `bin/bootstrap up`（`FROM andon:test`）→ compose の起動で `andon boot` が `ready` まで走り、managed settings・プロファイル・`CLAUDE.md` の3行（`environment.md`・`writing.md`・`AGENTS.local.md`）・skill のリンクができたことを確かめる。Docker が使えなければローカルは SKIP を表示し、CI は失敗する。

## セルの bash（対話）

シェルは bash のまま。設定は `image/bashrc`（image の `/etc/andon-bashrc`。`~/.bashrc` の末尾が読む）に1か所にまとめてある。ssh のログインシェル（`~/.profile` → `~/.bashrc`）・`bin/bootstrap herdr`・App の端末のどれでも同じに効く。

- **道具**: ripgrep（`rg`）・fzf・jq。aqua でバージョンと checksum を固定している（`image/aqua/`）。fzf は Ctrl-R（履歴検索）・Ctrl-T（ファイル）・Alt-C（cd）が効く。mise の補完が呼ぶ `usage` も入っている。
- **Tab 補完**: bash-completion（apt）と、git・gh・hc・andon・kanban・just・mise。gh・just・mise は各 CLI の生成物、hc は `hc --help` の一覧から image を焼くときに作る（hc に生成の口が無い）、andon・kanban はサブコマンド名だけ（`image/completions/`。フラグは補わない。andon の分は葉の表から `andon help --all --bash` で作り、`tests/commands.sh` が作り直しても変わらないことを見る）。どれも `/usr/share/bash-completion/completions/` に置き、最初の Tab を待たずに登録する。
- **履歴**: `~/.local/state/bash/history`。`state` の volume の下なので、作り直しても残る。追記式・大きめの上限・重複と先頭空白の行は残さない。
- **プロンプト**: `セルの名前:ディレクトリ (git のブランチ)`。色は控えめ。

## 画面を見る道具（playwright-cli）

担当が自分の変更を画面で確かめる道具は、焼いてある Playwright に同梱の `playwright cli`（[ADR-0018](adr/0018-screen-check-tooling.md)）。新しい備品は足さず、配線だけを焼く。

- **入口**: `playwright`（`portless` と同じく `image/agent-wrapper` 経由でセル固定の node で起動する）と `playwright-cli`（`playwright cli "$@"` を呼ぶ wrapper。`image/playwright-cli`）を `~/.local/bin` に置く。実体の置き場 `/opt/andon-tools/bin` は PATH に入れない。
- **設定**: `~/.playwright/cli.config.json`（`image/playwright/cli.config.json`）。cwd に依らず効く全体の設定で、ブラウザを焼いた Chromium に（同梱の既定は Google Chrome を探して落ちる）、出力（スナップショット・スクリーンショット）を `/tmp/playwright-cli` に置く（同梱の既定は cwd の `.playwright-cli/` で、担当の worktree の git に出る）。`~/.playwright` は volume に無いので image に焼く。
- **確かめ**: `tests/image.sh` がネットワークを切ったコンテナで、コンテナの中の静的ページを `open` → `snapshot`（ref が出る）→ `screenshot`（PNG）→ `close` し、git の worktree に何も出ないことを見る。

## 信頼の画面（Claude Code・Codex）

セルでは信頼の画面（trust this folder）を出さない。セル＝コンテナが信頼の境界なので、boot と、起動する直前の `andon issue start`・`andon design start` が、セルの repo（`/workspace`）と、kanban に載った案件の repo の根（`projects/*/kanban/config.yaml` の `repos` にあり、`/workspace/.ghq/<host>/<owner>/<repo>` に clone されたもの）を信頼済みにする。ghq の下の repo を全部は信頼しない（kanban に載せるのは Chief of Staff と人）。Claude Code は `$CLAUDE_CONFIG_DIR/.claude.json` の `projects["<根>"].hasTrustDialogAccepted: true`、Codex は `~/.codex/config.toml` の `[projects."<根>"] trust_level = "trusted"`。足りない所だけ足し、今ある値には触らない。

Claude Code には、配布するプロファイル（パッケージの `templates/` とセルの `templates.local/`）の `command:`・`resume:` の行が `--add-dir` で渡すフォルダも足す（Chief of Staff の `/opt/andon/skills/chief-of-staff/playbooks` と `/workspace/wiki`）。足すのはそのフォルダだけで、親は足さない。Codex のプロファイルは `--add-dir` を使わないので、Codex には足さない。

足すのが根だけで足りる理由は、効く範囲の実測（測ったバージョンは image が固定しているもの。この表はバージョンを書かない。使い捨ての HOME で各条件を起動し、最初の画面だけを読んだ）:

| 信頼した所 → 起動した所 | Claude Code | Codex | agy |
|---|---|---|---|
| git の外の親 → その下の dir | 効く（`/` まで親を遡る） | 信頼の画面がもともと出ない | （測っていない） |
| git の repo の根 → repo の中の dir | 効く | 効く（画面に「Trusting will apply to the repository root」と出る） | 効かない（セルの repo の根を書いても、中の新しい dir で信頼の画面が出る。`--dangerously-skip-permissions` を付けても出る） |
| repo の根より上の親 → repo の中の dir | 効かない（根で止まる） | 効かない | （測っていない） |
| 元の repo の根 → その worktree | 効く | 効く | （測っていない） |
| worktree の置き場（実測は旧の `~/.herdr/worktrees`。今の `/workspace/.worktrees` も worktree の根より上の親）→ worktree | 効かない | 効かない | （測っていない） |
| 信頼していない git の外の dir を `--add-dir` で渡す（起動した所は信頼済み） | 信頼の画面が出る。答えはそのセッションだけで残らない | （測っていない。`--add-dir` を使わない） | （同上） |
| `--add-dir` の dir そのもの（か、git の外の親）→ その dir を `--add-dir` で渡す | 効く。symlink を通して渡しても、実体のパスの信頼が効く | （同上） | （同上） |
| 信頼した repo の中の dir を `--add-dir` で渡す | 効く（画面は出ない） | （同上） | （同上） |

agy（独立レビューのレビュアー。[ADR-0070](adr/0070-reviewer-harness-per-cell.md)）は、信頼した dir を `~/.gemini/antigravity-cli/settings.json` の `trustedWorkspaces` の並びに持つ。agy の信頼は親の dir から子に効かず、その dir 自身を書いたときだけ画面が出ない（agy 1.5.21 の実測。上の表の agy の列）。boot は Claude Code・Codex と同じ根を並びに足すが、それだけでは、課題ごとに新しく作るレビュアーの作業フォルダ（`projects/<slug>/kanban/issues/<レビュアーの課題>`）で画面が出る。そこで、agy のレビュアーを `hc run` で起動する所（dispatcher の最初の起動と使用量の上限での付け替え、`andon issue resume`。続きからの起動も `--fresh` も）が、`hc run` を打つ前にその作業フォルダ自身（symlink を解いた実体のパスも）を並びに足す。`andon issue finish` は、片付けるレビュアーの課題のフォルダを並びから除く（除けなくても片付けは続ける）。足す・除くは `internal/agy` の 1 つの関数で、鍵（`~/.local/state/andon/agy-settings.lock`）を取り、ほかのキーと dir を残し、一時のファイルに書いてから名前を替える。もう在る dir では書き換えない。設定が JSON として読めないときと書けないときは、`hc run` を打たずに理由を出す（dispatcher はレビュアーの課題を `todo` に残し、次の見回りで起動し直す）。

`tests/image.sh` が、セルの claude と codex を `/workspace` の下の新しい dir で起動しても信頼の画面が出ないこと（対照に `/tmp` の新しい repo では出ること）を確かめる。Claude Code か Codex のバージョンを上げたら同じ表を測り直す。agy の列は `tests/image.sh` が見ない。agy のバージョンを上げるときに測り直すものは、下の「agy の承認と deny」にまとめる。

## プロファイルの起動の行

配布するプロファイル（パッケージの `templates/`）の `command:`・`resume:` の行は、役のプログラムを `env` で起動し、2 つの葉が出す環境変数を渡す。Claude Code の行は `env $(andon otel env) $(andon tools env) CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1 ENABLE_CLAUDEAI_MCP_SERVERS=false claude …`、Codex の行は `env $(andon otel env --codex-env) $(andon tools env) codex …` の形である。`andon otel env` はトレースとログを送る設定を出す（[contract.md](contract.md) §30）。`andon tools env` は、端末の課題の worktree の根に `mise.toml` があれば `MISE_SYSTEM_CONFIG_FILE=<根>/mise.toml` を出す。mise はこの設定をいちばん弱い既定として読むので、役が repo の外（一時の置き場・repo の外へ展開した検査）で打つ道具も、自分の worktree の `mise.toml` のバージョンを引く（[ADR-0063](adr/0063-language-tools-on-volume.md) 決めたこと 10）。`ENABLE_CLAUDEAI_MCP_SERVERS=false` は、claude.ai のアカウントにつないだコネクタ（Gmail・Google Drive・Google Calendar など）を役の Claude Code に読ませない。役はコネクタを使わず、読ませるとコネクタの道具の定義が要求ごとに入る（2026-12 の実測で 75 本、約 17 万バイト）。オーナーが自分で打つ `claude` と、claude.ai のコネクタのつなぎ方には効かない。担当とレビュアーの Claude Code の行（worker skill を `--append-system-prompt-file` で足す行）は、claude の旗の `--disallowedTools` で、担当が使わない組み込みの道具 24 本（Artifact・AskUserQuestion・SendMessage・Workflow・Cron など）を外す。外さないと道具の定義が要求ごとに入る（2026-12 の実測で、対話の起動の道具が 33 本・約 15.7 万バイトから 11 本・約 2.8 万バイトに減る）。残すのは worker skill が名指す道具（Agent・Bash・Read・Edit・Write・Skill）と、担当が呼んでいる道具（Monitor・TaskStop・WebSearch・WebFetch）と ToolSearch である。担当はオーナーに直接聞かず、ほかのセッションへ送らないので、AskUserQuestion と SendMessage も外す。Chief of Staff と Chief Engineer の行は使う道具が違うので、この一覧を渡さない。`go test ./...` の `internal/tools` と `internal/otel` の検査が、行の形を字面で見る。

agy のレビュアー（`agy-review`）の行は `env $(andon tools env) AGY_CLI_DISABLE_AUTO_UPDATE=true AGY_CLI_OSC7501=on agy --model gemini-4-neon --effort high --dangerously-skip-permissions`、続きから起動する行は `s=$(andon issue session); <同じ行> --conversation "$s"` である（[ADR-0070](adr/0070-reviewer-harness-per-cell.md) 決めたこと 27）。`AGY_CLI_DISABLE_AUTO_UPDATE=true` は、起動からおよそ 20 秒でバイナリが新しいバージョンに置き換わるのを止める（見張りの画面の文と安全の網は、測ったバージョンでしか確かでない）。`AGY_CLI_OSC7501=on` は、agy に端末の状態（`idle`・`working`・`done`・`blocked`）を OSC 7501 で hc へ報告させる（dispatcher の見張りが読む）。agy は OpenTelemetry を出さないので `andon otel env` は渡さない。`--dangerously-skip-permissions` は承認の確認を出さない旗で、信頼の画面は消さない（上の「信頼の画面」）。dispatcher と `andon issue resume` は、起動の直前に hc の置き場の今の行を照らし、違ってよいのは `--model` と `--effort` の値だけである。`--model` は `gemini` で始まる小文字・数字・`.`・`-` の語で、`gemini-pro-orchestrator` で始まるもの（Orchestrator。ほかのモデルに仕事を回す）は断る。`--effort` は `low`・`medium`・`high`・`xhigh` のどれか。合わない行では `hc run` を打たず、理由を 1 行出す（`internal/agy` の `CheckTemplate`）。boot も、パッケージかセルの `templates.local/` の `agy-review` の行が合わなければ、理由を 1 行出す。

セルが自分で足したプロファイル（セルの repo の `templates.local/`）には、この句と変数が届かない。パッケージと同じ名前のプロファイルを置くと、パッケージの行の代わりにその行で起動する。役のプログラムを起動する `env` に、同じ `$(andon tools env)` を写す。写さないと、その端末の役が repo の外で打つ道具は、セルの既定（`~/.config/mise/config.toml`）が無ければバージョンが決まらずに落ちる。`ENABLE_CLAUDEAI_MCP_SERVERS=false` は写さなくても届く。boot がプロファイルを生成するとき、`command:`・`resume:` の行で claude を起動する語の直前に入れる（セルの `templates.local/` のファイルは書き換えず、生成した写しに入れる）。行が `ENABLE_CLAUDEAI_MCP_SERVERS` をもう名指していれば、セルが決めた値として変えない。直前の語が行の頭・`env`・`NAME=値`・置き換えの閉じ・`;`・`&&`・`||`・`|` のどれでもない形（`exec claude` など）は、入れると壊れるので入れない。hc は frontmatter を YAML として読まず、`command:` の後ろを引用符ごと shell に渡すので、値ごと引用符で包んだ行（`command: "claude --model opus"`）は1語になって claude を起動せず、これも変えない。どちらも、値に claude の語があるのに入れなかった行として boot のログに1行出す。その行で claude を起動するなら役はコネクタを読むので、変数をプロファイルに写す。担当とレビュアーの `--disallowedTools` は boot が入れないので、パッケージの担当とレビュアーと同じ名前のプロファイルをセルに置くときは、旗もプロファイルに写す。どの道具を外すかは役で違い、boot はセルのプロファイルの役を見分けられない。写さなくても役は動くが、使わない道具の定義を要求ごとに読む。

## Codex の承認と sandbox

セル（コンテナ）が信頼の境界なので、Codex を承認の確認で止めない。boot が毎起動、`~/.codex/config.toml` の top-level に無いキーだけを先頭（BOM があればその後ろ）に足す。キーの有無は TOML のパーサで読み、あるキーは値が何でもそのまま、TOML として読めなければ書かない:

- `approval_policy = "never"` — 確認の画面を出さない。
- `sandbox_mode = "danger-full-access"` — 担当とレビュアーは worktree の外（kanban の `projects/<slug>/kanban` とその `.lock`。`kanban report`・`kanban review`・`library/`）に書き、`git push`（ネットワーク）と hc の socket を使う。`workspace-write` に `writable_roots`・`network_access` を足す形は、kanban の置き場がセルごとに違ううえ socket の扱いもあり、その割にセルの外へは届かない（境界はコンテナ）ので採らない。Claude Code もセルでは sandbox なしで動く。

Codex の自動の記憶は boot で止める。`features.memories = false` で機能を止め、`memories.generate_memories = false` と `memories.use_memories = false` も設定し、既存の `true` も覆す。承認・sandbox の既定とは扱いが異なる。`memories`・`features` の表が無ければ先頭に inline table を足す。いずれかの表が既にあり変更が必要なときは TOML を再生成し、コメントや書式を含む元の設定は `config.toml.bak` に退避する。ほかの設定の値とファイルの権限は保つ。既存の記憶ファイルは消さない。Codex 0.166.0 で設定を受け付けることを確認した。設定の意味は [OpenAI の構成リファレンス](https://developers.openai.com/codex/config-reference) に従う。生成を止めると新しいスレッドが記憶生成の入力として保存されず、利用を止めると既存の記憶が今後のセッションに挿入されない。

Codex の利用の統計も boot で止める。`analytics.enabled` を書かないと、Codex は metrics をセルの外（`https://ab.chatgpt.com/otlp/v1/metrics`）へ送る側になる（[ADR-0060](adr/0060-otel-trace.md) の事実 16）。扱いは記憶と同じで、`analytics` の表が無ければ先頭に `analytics = { enabled = false }` を足し、表があって `enabled` が `false` でなければ TOML を再生成して `false` にし、元の設定を `config.toml.bak` に退避する。もう `false` なら書き換えない。表の中のほかのキーと、ほかの設定の値は保つ。Codex 0.166.0 が `analytics.enabled` を真偽値として読むことを確認した。信頼した repo の `.codex/config.toml` も `analytics` を `true` に戻せる（Codex 0.166.0 が project 層で外すキーに `otel` はあるが `analytics` は無い）ので、配布する `codex`・`codex-review` のプロファイルは、記憶と同じく通常起動と再開の両方で `-c analytics.enabled=false` を渡す。起動の行の `-c otel.…`（セルの中の受け口へ送るトレース）はこれと別で、変えない。

user 層の設定だけでは、信頼した repo の `.codex/config.toml` が記憶を有効に戻せる。そのため、配布する `codex`・`codex-review` のプロファイルは、通常起動と再開の両方で `-c features.memories=false -c memories.generate_memories=false -c memories.use_memories=false` を渡す。CLI の設定が project 層より優先されるため、repo の設定が `true` でも、このプロファイルから起動した Codex の記憶は無効になる。boot が生成したプロファイルを `tests/andon-boot.sh` で検査する。

Claude Code が断るコマンドの頭を、Codex にも execpolicy の rules で引く。Claude Code が断る頭は2か所にある。managed settings の deny のうちコマンドの頭で引くもの（今は `gh pr merge`・`gh pr comment`・`gh pr review`）と、PreToolUse のフック（`package/hooks/pre-tool-use`）が断る `pgrep -f`・`pkill -f`（`-af`・`--full` なども）。`package/codex.rules` を boot が `~/.codex/rules/andon.rules` に写す（オーナーの rules は別のファイルに書く）。rules は承認の方針の前に引かれ、`forbidden` は `never` でも拒む（Codex 0.166.0 の [`codex-rs/core/src/exec_policy.rs`](https://github.com/openai/codex/blob/rust-v0.166.0/codex-rs/core/src/exec_policy.rs) の `create_exec_approval_requirement_for_parsed_commands`。当たらないコマンドだけが `render_decision_for_unmatched_command` で `never` → Allow になる）。`bash -lc "a && b"` のような平らな script は1つずつに割って引く。

**Claude Code と同じ広さではない。** rules は token の頭の一致で、引数の値を読み飛ばせない。Codex が拒むのは直接の形（絶対パスを含む）と、引数を取らない wrapper（`env`・`command`・`exec`・`nohup`・`nice`・`sudo`・`xargs`）の形だけ。Claude Code の deny が見る、引数を取る wrapper（`timeout 30 …`・`env FOO=bar …`）・先頭の代入（`FOO=bar gh pr merge`）・`$( )` の中は拒めない。`pgrep`・`pkill` では、rules が名指す option は、`-f`・`--full` と `-f` にもう1文字を束ねたよくある形（`-af`・`-fl`・`-fn`・`-fo` など）と、その前に引数を取らない option かシグナルを1つ置いた形（`pkill -9 -f …`・`pgrep -c -f …`）だけで、`-f` の前に引数を取る option か2つ以上の option を置く形（`pkill -s KILL -f …`・`pgrep -c -x -f …`）・`-f` に2文字以上を束ねた形（`pgrep -afl …`）・終わりを待つループの中（平らな script でないので割られない）も拒めない（`tests/image.sh` が「拒めないことが分かっている形」として持つ）。守る相手は間違える担当で、偽る担当ではない（下の「残る危険」と同じ D1）。マージを本当に止めるのは gate と、public にしたあとのブランチ保護。

オーナーのファイルの書き換えの deny（`Edit(//workspace/andon.toml)` など。[ADR-0005](adr/0005-cell-repo.md) 決めたこと 6）も Codex には引けない。rules は argv の頭の一致で、`sed -i … <path>` の書き先のパスに当たらず、`apply_patch` の書き込みにも当たらない。Codex の担当がオーナーのファイルを書いても、機械が読むもの（`project.json`・`gate.local.json`）は author の照合（[contract.md](contract.md) §11）で信じられない（セルの repo の既定の作者は owner でない。下の「git の作者」）。

Claude Code の許可の規則は managed だけが効く（`package/settings.json` の `allowManagedPermissionRulesOnly: true`。[ADR-0018](adr/0018-screen-check-tooling.md) 決めたこと 6）。skill の frontmatter の `allowed-tools`（同梱の `playwright-cli` の skill は `Bash(npx:*)`・`Bash(npm:*)` を持つ）と user・project・local の `allow` は無視され、許可の確認は Chief of Staff が答える。足りない allow は `package/settings.json` に足す。

deny のうち `Bash(git diff *--output*)` などは allow の穴を塞ぐもので、allow を持たない Codex には引かない。Claude Code が断る頭（deny の頭の線と、フックの `cmds` の行）と rules の一覧は `tests/package.sh` が突き合わせ、片方だけに足すと足りない頭の名前で落ちる。Codex 自身の危険の判定（`rm -f` など）は `never` の下では確認ではなく拒否になる。

Codex のフックは配っていない（フックは Claude Code だけ。[contract.md](contract.md)）ので、フックの信頼の画面は出ない。

`tests/image.sh` は、モデルを呼ばずに `codex debug prompt-input` の permissions の文（実効の設定から組む）と `codex execpolicy check` で確かめる。

## agy の承認と deny

agy のレビュアーは、承認の確認で止めない（起動行の `--dangerously-skip-permissions`）。境界はセル（コンテナ）で、Codex と同じである。

Claude Code が断るコマンドの頭を、agy にも設定の deny で引く。一覧は `package/agy-settings.json` の `permissions.deny` で、boot が毎起動 `~/.gemini/antigravity-cli/settings.json` の `permissions.deny` に足りない行だけを足す（オーナーが書いたほかのキーと規則は残す。JSON として読めなければ書かず、boot はほかの段を続けて最後に誤りを返す）。規則の形は `command(<頭>)` で、引数が付いても断る（agy 1.5.21 の実測）。中身は Codex の rules と同じ組で、直接の形（`gh pr merge`・`gh pr comment`・`gh pr review` と、`pgrep`・`pkill` の `-f`・`--full`、`-f` に 1 文字を束ねた形、その前に引数を取らない option かシグナルを 1 つ置いた形）と、その前に引数を取らない wrapper（`env`・`command`・`exec`・`nohup`・`nice`・`sudo`・`xargs`）を 1 つ置いた形を、1 つずつ行にしてある。wrapper の形が agy で効くかは測っていない（当たらなくても害は無い）。`tests/package.sh` が、agy の一覧を Claude Code の断る頭と Codex の rules の組と突き合わせ、片方だけにある頭の名前で落ちる。`bash -c "…"` で包んだ形は通る（同じ実測）。Codex と同じく、引数を取る wrapper・先頭の代入・`$( )` の中も拒めないと見る。守る相手は間違える担当で、偽る担当ではない（下の「残る危険」と同じ D1）。

boot は、Codex の `~/.codex/AGENTS.md` と同じ連結（環境メモ・書き方・セルの指針）で、agy のユーザーの指示 `~/.gemini/AGENTS.md` も作る。agy は 1 ファイルを 24,000 バイトまでしか読まない。超えても boot は書いて止まらず、理由を 1 行出す（超えた分を agy は読まない）。

agy のバージョンを上げるときは、次をセルの本物で測り直す（[ADR-0070](adr/0070-reviewer-harness-per-cell.md) 決めたこと 26）。サインインが別の端末から見えること。レビュアーの作業フォルダで信頼の画面が出ないこと。会話の id が記録から引けること。入力欄の印（行の頭の `>`）と、待っている間の最後の行（`? for shortcuts`）。deny が効くこと。dispatcher が読む画面の印は `internal/ledger` のハーネスの表（`Harnesses` の `Prompt`・`Cut`）にあり、測り直して変わったらそこを直す。

## git の作者

セルの `~` は作り直すと消えるので、git の既定の作者は boot が毎起動書く（`internal/boot/gitauthor.go`）。`~/.gitconfig` に `includeIf` を2つ、この順に置く（後ろが勝つ）:

| 当たる repo | include するファイル | 作者 |
|---|---|---|
| `gitdir:/workspace/`（セルの repo） | `~/.config/andon/git/cell.gitconfig` | `Andon agent <andon-agent@cell.invalid>`。owner と一致しない |
| `gitdir:$GHQ_ROOT/`（案件の repo と、その worktree。worktree は元の repo の gitdir で当たる） | `~/.config/andon/git/product.gitconfig` | `andon.toml` の `owner`（名前は noreply なら login、ほかは `@` の前） |

- セルの repo の作者を owner にしないのは、委譲の照合（[contract.md](contract.md) §11。`project.json`・`gate.local.json` を最後に変えた commit の author ＝ owner）を、担当や Chief of Staff の commit が素通りしないため。上の Codex の段のとおり、Codex の担当にはオーナーのファイルの deny が引けず、この照合が守り。
- author ＝ owner で照合するファイル（`project.json`・`gate.local.json`）をオーナーが commit するときは、ホストの checkout で打つか、セルの中なら作者を明示する（`GIT_AUTHOR_NAME=<name> GIT_AUTHOR_EMAIL=<owner> git commit …`。`andon delegation grant` は自分で owner を作者にして commit する）。セルの repo の `git config user.email`（repo の中だけの設定）で合わせない: その設定はセルの中の担当にも効き、照合が素通りになる。
- `owner` が空・`andon.toml` に無いときは、案件の repo もセルの作者で書く（commit は通り、owner は名乗らない。委譲はもともと無委譲として読まれる）。ログに1行出す。
- `~/.gitconfig` に `user.name` か `user.email` が直に書いてあれば、オーナーの設定として何もしない（ログに `触らない`）。boot の `includeIf` 以外の節（`gh auth setup-git` の credential helper など）には触らない。何度打っても同じ。

## CI と配布

配るバージョンと日々のサイクルを分ける。日々の直しはセルで andon の checkout から焼いて試す（`bin/bootstrap rebuild --from`。[operate.md](operate.md) の 3）ので、マージも GHCR も要らない。

PR と main の push は、tests の job（`packages` の権限を持たない）で image を焼いて検査するだけで、GHCR に書かない。GHCR に書くのは `vX.Y.Z` の tag の push でだけ動く release の job: tag の名前と「main に含まれる commit か」を先に確かめ、同じ job の中で `tests/*.sh`（`image/build.sh` で焼いた `andon:test` の検査を含む）を通した image を `ghcr.io/<owner>/andon:vX.Y.Z` に push する（image を artifact で受け渡さない。GitHub のストレージ枠を使うため）。マージのたびに約 1 GiB のバージョンが増えて private の package のストレージ枠に当たったので、main の push での `:<40桁のcommit SHA>` の push はやめた。いま GHCR にある SHA のバージョンは残る（tag を切るまでのセルはそれを使う）。配布は Linux amd64 から始める。GHCR の package は Public（2026-11-13 に、認証なしで tag の一覧が取れることを確かめた）。tag は、v0.0.x の間は Andon を開発するセルの Chief of Staff が切る（手順は [operate.md](operate.md) §14。v0.1.0 の前にオーナーが決め直す）。

`packages: write` は release の job だけに付ける（step の `if` は token の権限を狭めないので、job で分ける）。PR で動く job の token は GHCR に書けない。`workflow_test.go`（`go test`）が、`.github/workflows/` の全部の workflow で、tag でだけ動く job 以外（job に permissions が無ければ workflow の top のものを継ぐ）に `packages`・`contents` の書き込みと GHCR への push が無いことを確かめる。checkout は認証情報を残さない。Actions は commit SHA、Ubuntu と golang は digest、Python・uv tool は直接指定するバージョンを固定する。

### CI の所要時間

tests の job は、ほとんどが image の build と `tests/image.sh` の検査だった（PR で 6〜7 分）。次の4つで縮める。どれも check の名前（`tests`・`go`）は変えず、飛ばすときも job は成功で終わる（gate は PR の head の checks が揃うのを待つので、workflow ごと `paths` で外さない）。

- **andon・kanban を1回だけ焼く**: job の先頭で `go build` し、`ANDON_BIN`・`KANBAN_BIN` で `tests/*.sh` に渡す。release の job も同じく焼いて渡す。`tests/*.sh` を回すのは tests の workflow だけで、go の workflow は回さない（二重に回さない。`workflow_test.go` が確かめる）。
- **並べる**: `tests/lib/run-tests.sh` が `tests/*.sh` を runner の CPU 数だけ並べて走らせる。出力は1本ごとに受けて、終わった順に1本ずつまとめて出す（混ざらない）。ただし `tests/image.sh` だけは溜めずに、1行ごとに「[tests/image.sh] 」を付けて流す（job が上限で打ち切られても、どこまで進んだかがログに残る）。tests の job の上限は45分。最後に1本ごとの秒の表を、ログと job の summary に出す。release の job も同じものを打つ。長い `tests/image.sh` と `tests/andon-dispatcher.sh` を先に起動する。`tests/schema.sh` は command の出力を schema に通すのに、写す側の検査（`andon-dispatcher.sh` など11本）が同じ回で写したものを読む。写す側が全部終わってから最後に起動し、回し直さない（[ADR-0032](adr/0032-shorten-time-to-merge.md) 決めたこと 2。前は自分の中で11本をもう一度走らせ、102〜220 秒かかっていた）。
- **image に関係しない PR では `tests/image.sh` を飛ばす**（下の表）。
- **文書だけの PR では、文書を読む検査だけを走らせる**（下の「文書だけの PR」）。go の job もこれに従う。
- **PR では、`tests/verify-andon.sh` の偽のセルの場面を、変えたものに関係する分だけ回す**（下の「`verify-andon.sh` の場面」）。全部は main の push とタグの回が回す。

**image の build の cache は使わない。** buildx の GitHub Actions cache（`type=gha`、`mode=max`）を試したが、Go だけを変えた PR で `tests/image.sh` が 224 秒から 307 秒に延びた。約 1 GiB の層を cache から取り込む時間と、docker-container の builder から docker へ渡す `--load`（約 70 秒）が、build で浮く時間を上回る。cache を持たないので、release の job が PR の書いたものを読む心配も無い。

**image の build の apt は、CI の tests の job だけ Azure の mirror から取る。** 取得元が `archive.ubuntu.com`・`security.ubuntu.com` だけだと、その日の速さに引きずられる（2026-11-19 は 70〜90 kB/s で、`tests/image.sh` が 194 秒から 1358 秒に延びた）。tests の job の `tests/*.sh` を回す step だけが `ANDON_APT_MIRROR=http://azure.archive.ubuntu.com/ubuntu/`（runner と同じ mirror）を置き、`image/build.sh` がそれを build-arg の `APT_MIRROR` に渡す。`image/Dockerfile` は build の中でだけ sources をそこへ向け、playwright の段の apt が済んだら元に戻す。手元・release の job・`bin/bootstrap rebuild --from` は渡さないので、取得元は今のまま。release の job の取得元は変えない（`workflow_test.go` が確かめる）。

**apt の索引は build の中で1回だけ取る。** apt の段が取った索引（`/var/lib/apt/lists`）を build の cache（`RUN --mount=type=cache`）に置き、playwright の段がそれで Chromium の依存（`playwright install-deps`。入れる顔ぶれは `--with-deps` と同じ）を入れる。playwright は必ず `apt-get update` を打つので、その RUN だけ update を飛ばす `apt-get` を PATH の先に置く。飛ばすのは、apt の段が update した時刻（索引の cache の `andon-updated-at`）が1時間以内のときだけ。手元で apt の段が層の cache から来て索引が前の build のものなら、古いので update する（古い索引のまま古い依存を入れない）。索引が無い・取得元と合わず install が落ちたときも update からやり直す。索引は層に残らない。取得元と取得の回数は build のログで見る: apt の段の「apt の取得元: …」の行と `Get:` の行、playwright の段の「apt-get update を飛ばす」の行。

**image に関係しない PR では `tests/image.sh` を飛ばす。** PR の変更（merge commit と base の差分。rename は元と先の両方）を `tests/lib/image-scope.sh` が分ける。飛ばしてよいのは、変更が全部、下の表の「飛ばす」に入るときだけ。知らないパスは走らせる側に倒す。main の push では必ず全部走る（release も）。

| 変更 | image の build と runtime の検査 | 理由 |
|---|---|---|
| `image/`・`package/`・`schema/`・`init/`・`cmd/`・`internal/`（`_test.go` を除く）・`go.mod`・`go.sum`・`embed.go`・`process/states/issue.yaml`（`andon` に埋め込む）・`.dockerignore` | 走らせる | image の build の context に入る（`.dockerignore` が通すもの）。Go の変更も、image の中の `andon` で `andon cell init`・`boot` を通す検査に効く |
| `tests/image.sh`・`tests/lib/pty-probe.py`・`tests/lib/run-tests.sh`・`tests/lib/image-scope.sh` | 走らせる | 検査そのものと、それを走らせ分ける道具 |
| `.github/`・`mise.toml` | 走らせる | `tests/image.sh` が image の中の actionlint・ghalint・pinact で `.github/workflows/` の全部を検査し、`go.mod` の go と Dockerfile の golang のバージョンを `mise.toml` と突き合わせる |
| `docs/`・`tests/` のほか・`cmd/`・`internal/`・root の `*_test.go`（`package/` などの下のものは image に入るので含めない）・root の `README.md`・`README.ja.md`・`CHANGELOG.md`・`AGENTS.md`・`REVIEW.md`・`SECURITY.md`・`LICENSE` | 飛ばす | image に入らず、`tests/image.sh` も読まない |
| `image/apply-main.sh` | 飛ばす | セルに main の commit を当てる道具（[ADR-0027](adr/0027-apply-package-without-rebuild.md)）。`image/` の下だが Dockerfile は COPY しない |
| `model/` | 飛ばす | 課題の一生のモデルと検査器のバージョン。image に入らず、`tests/image.sh` も読まない。回すのは model の workflow の job（[ADR-0025](adr/0025-formal-model-in-repo.md)） |
| `tray/test/` | 飛ばす | tray（[ADR-0064](adr/0064-tray.md)）の Workers の検査。image の段 tray は写さず、`tests/image.sh` も読まない。回すのは tray の workflow の job。`tray/` のほかは image の段 tray がビルドして焼くので走らせる（`tests/ci.sh` が段 tray の写すものを見る） |
| `.claude/skills/`・`.agents/skills/` | 飛ばす | repo の中の skill の置き場（検証の skill。[ADR-0035](adr/0035-pstack-correct-and-verification-skill.md) 決めたこと 4）。image にも `andon` にも入らない |
| `.claude/hooks/`・`.claude/settings.json` | 飛ばす | この repo の Claude Code のフックと、フックを呼ぶ設定。image に入らず、`tests/image.sh` も読まない。フックの検査は `shell-edit-hook.sh`・`tests-run-edit-hook.sh`。ほかの `.claude/` は知らないパスとして走らせる |
| 上のどれでもないパス | 走らせる | 知らないものは安全な側に倒す |

**文書だけの PR では、文書を読む検査だけを走らせる。** PR の変更が全部 `docs/` の下（ADR・決定の記録・設計書・`docs/assets/`）か、root の `README.md`・`README.ja.md`・`CHANGELOG.md`・`AGENTS.md`・`REVIEW.md`・`SECURITY.md`・`LICENSE` のときを、`tests/lib/docs-scope.sh` が文書だけと判定する。`tests/README.md` やコード・知らないパスが1つでも混ざれば全部走る。main の push と tag では必ず全部走る。

- go の job: gofmt・vet・golangci-lint・`go test ./...`・build を飛ばし、文書を読む Go のテスト（`internal/chiefengineer` の `TestDocumentedInvocations`。`docs/design.md`・`README.md`・`README.ja.md` に書いた `andon design start` の呼び出しを打つ）だけを走らせる。
- tests の job: `tests/lib/scope.sh` が選ぶ `tests/*.sh` だけを走らせる（下の「手元は関係する検査だけ」の表と同じ）。文書を読む検査は次のとおり。

| 検査 | 読む文書 | 文書だけの PR で走らせるとき |
|---|---|---|
| `public.sh`・`public-selftest.sh` | repo の全部のファイル（秘密・禁止の語） | いつも |
| `smoke.sh` | `README.md`・`LICENSE`・`docs/decisions.md`・`docs/decisions/` があるか・形 | いつも |
| `ci.sh` | 文書は読まない（判定の道具の検査。安いので回す） | いつも |
| `shell-and.sh` | 文書は読まない（`tests/` の下のシェルで、set -e で止まらない `A && B` の判定を探す。安いので回す） | いつも |
| `shell-sigpipe.sh` | 文書は読まない（`tests/` の下のシェルで、pipefail の下の pipe の後ろの途中で抜ける読み手を探す。前からある行は控え `tests/shell-sigpipe.allow`。安いので回す） | いつも |
| `readme.sh` | root の `README.md` と `README.ja.md` の見出しの並び・相対リンクの先（在るか）・command・図・表示名・注記（[ADR-0046](adr/0046-readme-for-first-time-readers.md) 決めたこと 10）。README が指す文書を消す・動かす PR でも走るよう、いつもの分に置く | いつも |
| `words.sh`・`words-selftest.sh` | repo の全部の文書とコード（ADR-0013 で置き換えた「今」の語）。selftest は ADR-0013 の写しを読む | いつも |
| `agents-md.sh` | root の `AGENTS.md` の「決まり｜守らせるもの」の表と、守らせるものが名指したファイル（[ADR-0035](adr/0035-pstack-correct-and-verification-skill.md) 決めたこと 6） | いつも |
| `verify-andon.sh` | 検証の skill（`.claude/skills/verify-andon/`）の目次・機能の地図と、手順が名指す command の実在（[ADR-0035](adr/0035-pstack-correct-and-verification-skill.md) 決めたこと 5。andon のコマンドは `andon help --all` の表と照らす） | いつも |
| `schema.sh` | `docs/contract.md` の例を schema と突き合わせる | `docs/contract.md`（出力を読む11本も並べる。下の「手元は関係する検査だけ」） |
| `package.sh` | `docs/contract.md` §4 の `acceptance[]` の行を skill と突き合わせる。root の `REVIEW.md` の項目（当てたあとの検証の道・照らす条件の表の行の広さ）の文と番号を、worker skill と検証の地図の目次に突き合わせる | `docs/contract.md`・`docs/adr/`・`REVIEW.md` |
| `adr-index.sh` | `docs/adr/` の索引・状態行（[ADR-0033](adr/0033-adr-inventory-and-slimming.md)）と同じ番号の ADR が 2 本無いこと、ADR ごとの決定の記録（`docs/decisions/`・`docs/decisions.md` §14）、`docs/adr/README.md` の一覧の見出しのバージョンと `CHANGELOG.md` の一番上のバージョン（[ADR-0055](adr/0055-adr-prs-without-conflicts.md)） | `docs/adr/`・`docs/decisions.md`・`docs/decisions/`・`CHANGELOG.md` |
| `kanban.sh` | `docs/ledger.md`。schema・`docs/ledger.md`・`cmd/kanban` が指す `docs/` の文書があるか | `docs/ledger.md`・消した（動かした）`docs/` の文書 |
| `process.sh` | `docs/process/` が `process/` から作り直して変わらないか・`docs/dispatcher.md` §7.2 | `docs/process/`・`docs/dispatcher.md` |
| `commands.sh` | `docs/commands.md` が andon の葉の表から作り直して変わらないか（[ADR-0053](adr/0053-command-system.md) 決めたこと 16）。配る文の andon のコマンドは `package/` を見る | `docs/commands.md` |

ほかの `tests/*.sh`（`andon-*.sh`・`host.sh`・`sshd-env.sh`・`image.sh`）は、文書をコメントやテストの中の例の名前として書くだけで、repo の文書を読まない。

**手元は関係する検査だけ。** `tests/*.sh` を全部手元で回すと長い（セルで 20 分を超えた）。`tests/run --changed [<base>]` は、`<base>`（既定は `origin/main` との merge-base）からの差分と未 commit・未追跡のファイルを `tests/lib/scope.sh` で分け、関係する `tests/*.sh` だけを並べて走らせ、1本ごとの秒を出す。全部は `tests/run`（引数なし）か CI に任せる。検査を1本だけ確かめるときは `tests/run tests/<名前>.sh` と渡す（打った所からのパスで、いくつでも渡せる）。`<base>` には commit だけを渡す。ファイルを渡すと、検査を1本だけ回す形と取り違えたものとして断る。どの形でも、検査は標準入力を閉じて走るので、端末の入力を待って止まらない。`go test ./...` は別に打つ。`tests/run` は worktree をまたいで同時に1本だけ走る。鍵のファイル（既定は `/tmp/andon-tests-run.lock`）を flock で取り、ほかの回が走っていれば理由を1行出して、その回が終わるまで待つ。CI は今までどおり全部を走らせる（文書だけの PR を除く）。

`verify-andon.sh` は「どれでも」の行に入るが、全部の回のほとんどは偽のセルで道を回す段で、安くはない。この段の場面は、`ANDON_VERIFY_JOBS` 本（既定はコンテナの CPU の数で、4 まで）の子のプロセスに分けて並べて回す。並べる前は、セルの全部の回が 25〜32 分かかった。CI の tests の job でも 12 分ほどかかり、いちばん長い検査だった。並べてからは、セルで 10 分ほどで終わる。偽の andon を替えて道を何度も回す重い場面は、道を回すごとの区切りに分け、空いた子が区切りを取って並べて回す（1つの重い場面を1本の子が抱えて、ほかの子が先に終わって待つ形にしない）。それでも、いちばん長い区切り（道を1回回す分）より短くはならず、場面の和を本数で割った時間も下回らない。並べずに回すときは `ANDON_VERIFY_JOBS=1` を渡す（場面の分け方と、場面を書くときの決まりは `.claude/skills/verify-andon/features/README.md`）。

**`verify-andon.sh` の場面。** 2026-12-08 に数えた全部の回の中身は、偽のセルの場面（7）が子 4 本の和で約 3,300 秒、自分の確かめ（6）が親の1本で約 1,170 秒、ほかの段が合わせて約 100 秒だった（セルで子 4 本。CI の tests の job では 851〜1,010 秒で、job の大半を占めた）。7 の場面 53 個のうち、重い 7 個（偽の andon で道を何度も回す場面）が約 2,000 秒を占める。そこで、場面を回す時を分ける。2026-12-10 には、重い場面を道を回すごとの区切りに分けた。CPU を 4 つに絞った手元の回で、waiting を変えた PR の形は 571 秒が 321 秒に、triage を変えた PR の形は 349 秒が 232 秒になった。前は、どちらの形も1つの場面（waiting の道を 14 回回す場面と、triage の道を 17 回回す場面）を1本の子が抱え、ほかの子は先に終わって待っていた。

- **PR の CI**（tests の job と、検査の土台を変えていない PR の isolation の job が `ANDON_VERIFY_CHANGED=1` を渡す）: 比べる base から変えたものに関係する場面だけを回す（`--only` と同じに選び、8 も名指した分だけ見る）。選ぶ場面は次のとおり。
  - 細かい機能の見るファイルを変えたら、その細かい機能の名前が出る場面。
  - 地図（`features/<機能>.md`）を変えたら、その機能の細かい機能。
  - 道（`scripts/journeys/<機能>.sh`）を変えたら、その機能の細かい機能と、その道を呼ぶ場面。呼ぶ場面は、道の名前か、道の名前を本体に持つ 7 の関数の名前が出る場面である。
  - 7 の場面を変えたら、変えた最初の場面から最後の場面まで。後ろの場面は前の場面で定義した関数と残した状態に頼るためで、最後に足した場面ならその場面だけになる。消した行に出る細かい機能も選ぶ。
  - 選んだ場面に細かい機能の名前が出なければ全部を回す。7 の土台（最初の場面の前と最後の場面のあと。8 を含む）・道の共通の部品・道が読む `tests/lib/` の `andon.sh`・`isolate.sh`・`kanban.sh`・`go.mod`・`go.sum`・`mise.toml`・andon が埋め込むもの（`embed.go`・`schema/`・`init/`・`process/states/issue.yaml`）・`testdata/` を変えたときも全部を回す。
  - どれにも当たらなければ 7 を回さない。自分の確かめ（5・6）は、`verify-andon.sh`・検証の skill・それが読む `tests/lib/` を変えたときだけ回す。

  落ちても PR では見つからないのは、見るファイルに名指していない道の通り道（多くの道が通る共通のコードなど）と、地図が覆わないものを変えた場合である。それで落ちる場面は main の回で見つかる。Go のファイルを package と import で道に結ぶ `scripts/features.sh` で選ぶと、`internal/` のどのファイルでもほぼ全部の機能に当たり、PR の回が縮まないので使わない。この形はオーナーが 2026-12-09 に認めた。採らなかった案とその数は [decisions/2026-12-09-pr-verify-scenes-by-watched-files.md](decisions/2026-12-09-pr-verify-scenes-by-watched-files.md) にある。
- **main の push とタグ**: 全部を回す。
- **手元**: `tests/run --changed` は、地図の側（検証の skill の置き場・`verify-andon.sh`・`tests/lib/`）を変えていなければ地図の形だけを回す。地図の側を変えたら、PR と同じ選び方で変えたものに関係する場面だけを回し（`ANDON_VERIFY_CHANGED=1`）、自分の確かめ（5・6 と 8 の写しの確かめ）は回さない（`ANDON_VERIFY_NOSELF=1`。下の表。[ADR-0078](adr/0078-worker-does-not-grow-verify-map.md) 決めたこと 11）。自分の確かめは PR の CI と main の回が回す。比べる base は `ANDON_VERIFY_BASE` か `origin/main` との分かれ目。全部を回すときは `tests/run tests/verify-andon.sh` と名指す。

6 の写しの回（写しや名指しを変えてこの検査を打つ回、30 本ほど）は互いに独立なので、`ANDON_VERIFY_JOBS` 本ずつ裏で並べて回す。4b の自分の確かめは、base と中身が同じ地図のファイルを読まない（1 つのファイルだけを変えた写しで何十回も打つので、前は 1〜4 の時間のほとんどを占めた）。

重い検査は、その検査が見る部分を変えたときだけ手元で回す（[ADR-0032](adr/0032-shorten-time-to-merge.md) 決めたこと 4）。コードを変えたら、重い検査を除く全部と、変えたパスを見る重い検査を走らせる。知らないパスでは、重い検査を含む全部を走らせる。

| 変えたもの | 走らせる `tests/*.sh` |
|---|---|
| どれでも | `public.sh`・`public-selftest.sh`・`smoke.sh`・`ci.sh`・`words.sh`・`words-selftest.sh`・`agents-md.sh`・`verify-andon.sh`・`shell-and.sh`・`shell-sigpipe.sh`・`readme.sh`（安く全体を見るもの） |
| 地図の側（検証の skill の置き場・`verify-andon.sh`・`tests/lib/`）を含まないもの（製品のコード・文書・ほかの検査も） | `verify-andon.sh` は地図の形だけを見る（`--shape` と同じ。数秒で終わる）。目次・機能の地図・見るファイルの名指し・手順が名指す command の実在は見て、偽のセルの道と当たる場合は回さない。製品の変更で既にある場面が落ちることは、PR の CI か main の回で初めて分かる（[ADR-0078](adr/0078-worker-does-not-grow-verify-map.md) 決めたこと 11）。`tests/run --changed` が、`verify-andon.sh` の比べる base（`ANDON_VERIFY_BASE` か `origin/main` との分かれ目）からの変えたものを `tests/lib/scope.sh --verify` で分けて決め、`ANDON_VERIFY_SHAPE=1` を渡す。`<base>` を狭めて渡しても、判定は狭めない。`tests/lib/` は全部を地図の側に数える。地図の側が1つでも混ざれば、地図の形だけにせず、変えたものに関係する場面だけを自分の確かめなしで回す（`ANDON_VERIFY_CHANGED=1` と `ANDON_VERIFY_NOSELF=1` を渡す）。全部を回したいときは `tests/run tests/verify-andon.sh` と名指す。CI は、文書だけの PR では文書を読む検査だけを回し、ほかの PR では変えたものに関係する場面だけを回す（上の「`verify-andon.sh` の場面」） |
| `docs/contract.md` | `schema.sh`・`package.sh` を足す（例を schema と、§4 の行を skill と突き合わせる） |
| root の `REVIEW.md` | `package.sh` を足す（節 29 が項目の文と番号を、worker skill と検証の地図の目次に突き合わせる） |
| `docs/ledger.md`・`tests/kanban/`・消した（動かした）`docs/` の文書 | `kanban.sh` を足す |
| `tests/host/` | `host.sh` を足す |
| `tests/package/` | `package.sh` を足す（`package.sh` の節。入口の `tests/package.sh` が順に読む） |
| `.yomiyasu-words/` | `package.sh` を足す（yomiyasu の許可の一覧。節の `tests/package/23-yomiyasu-words.sh` が正と突き合わせる。image には入らない） |
| `.claude/hooks/test-shell-edit` | `shell-edit-hook.sh` を足す（検査のシェルを Bash で書き換える呼び出しを断る、この repo の Claude Code のフック。image には入らない。`.claude/settings.json` は知らないパスとして `image.sh` 以外の全部） |
| `.claude/hooks/tests-run-edit`・`tests/run`・`tests/isolation` | `tests-run-edit-hook.sh` を足す（裏の `tests/run` や直に回した検査の台本が走っている間、同じ worktree への書き込みを断る、この repo の Claude Code のフック。image には入らない。`tests/isolation` は写し終えると写しの中の台本へ移り、そのあとの書き込みをフックが断らないことを同じ検査が見る）。`tests/isolation` では `isolation-reap.sh` も足す（回し終えたときと TERM で止めたときに、その回の一時の置き場を持つプロセスを残さないことを見る） |
| `docs/process/`・`docs/dispatcher.md`・`process/`・`schema/process/`・`tests/process/` | `process.sh` を足す |
| `docs/adr/` | `package.sh`・`adr-index.sh` を足す |
| `docs/decisions.md`・`docs/decisions/`・root の `CHANGELOG.md` | `adr-index.sh` を足す |
| `tests/adr-new`（ADR の番号を取る command） | `adr-new.sh` を足す |
| `tests/<x>.sh` | その `tests/<x>.sh` を足す |
| `image/apply-main.sh` | `apply-main.sh` を足す |
| `docs/` のほか・`tests/README.md`・`cmd/`・`internal/`・root の `*_test.go`・root の `README.md`・`README.ja.md`・`.claude/skills/`・`.agents/skills/`・`tray/`（tray の workflow の job が回す）など | 足さない |
| `tests/lib/scope.sh`・`docs-scope.sh`・`image-scope.sh` | 足さない（判定の道具は、いつも走る `ci.sh` が見る） |
| `tests/lib/` のほか | `image.sh` 以外の全部 |
| `cmd/`・`internal/`・`package/`・`schema/`・`init/`・`image/`・`embed.go`・andon に埋め込む `process/states/issue.yaml` | 重い検査を除く全部と、変えたパスを見る重い検査（下の表） |
| それ以外（`go.mod`・`go.sum`・`mise.toml`・`.dockerignore`・`.github/`・`model/` と知らないパス） | `image.sh` 以外の全部 |
| `schema.sh` を走らせるとき | `schema.sh` が出力を読む11本（`andon-issue.sh`・`andon-dispatcher.sh` など。`bash tests/schema.sh --emitters`）も並べる。並べないと `schema.sh` が自分の中で1本ずつ走らせて遅い |
| CI の表で「走らせる」もの | `image.sh` も（Docker が無ければ SKIP） |

重い検査と、その検査が見る部分は次のとおり（正は `tests/lib/scope.sh` の表。`bash tests/lib/scope.sh --heavy` で出る）。Go の package は、検査が打つ command の package と、それが import する package。`tests/ci.sh` が `go list -deps` と突き合わせ、import を足して表から漏れると落ちる。`cmd/andon` と `internal/cli` は全部の command の入口なので、どの検査の部分にも入る。

| 重い検査 | 見る部分 |
|---|---|
| `andon-dispatcher.sh` | andon issue が使う Go の package（下）・`package/gate.json`・`package/hooks/` |
| `andon-issue.sh` | andon issue が使う Go の package・`package/gate.json` |
| `andon-gate.sh` | andon issue が使う Go の package・`package/gate.json` |
| `apply-main.sh` | `image/apply-main.sh`・`cmd/andon`・`cmd/kanban`・`internal/cli`・`internal/pkgversion` と、`cmd/kanban` が import する `internal/ledger`・`delegate`・`spawn`・`contract`、`contract` が import する root の `embed.go` |
| `schema.sh` | `schema/` の直下の `*.schema.json`・`schema/ledger/` の `*.schema.json`・`docs/contract.md`・`package/lib/andon/schema_check.py`・照合に打つ `andon schema` の Go の package（`cmd/andon`・`internal/cli`・`internal/schema`・`internal/contract`・root の `embed.go`） |

andon issue が使う Go の package は、`cmd/andon`・`cmd/kanban`・`internal/cli` と、`internal/issue`・`dispatcher`・`gate`・`board` とそれが import するもの（`boot`・`chiefengineer`・`process`・`triage`・`retro`・`ghpr`・`signal`・`launch`・`sessionlog`・`pkgversion`・`ledger`・`flock`・`delegate`・`spawn`・`contract`・`redact`・`waiting`・`otel`・`trace`・`tools`・`agy`・`task`）、root の `embed.go` と、それが埋め込む `init/`・`process/states/issue.yaml`・`schema/` の直下の `*.schema.json`。たとえば `internal/measure/` だけを変えたら、重い検査は1本も走らない。skill の文（`package/skills/`）だけを変えたときも同じ。

### 検査の隔離

検査がセルの本物（kanban・HOME）を読み書きしないかは、`tests/isolation` が偽のセル（番兵）で回して確かめる（`tests/README.md`）。全部を回すと、セルでは 15 分を超え、GitHub の runner では約 5 分かかる（tests の job は約 3 分半）。tests の job に足すとその分だけ延びるので、PR では別の job の isolation が、PR の変更に関係する分だけを並べて回す。

回す検査は `tests/lib/scope.sh --isolation` が PR の変更（tests の job と同じ差分）から選び、`tests/isolation` に渡す。`tests/isolation` は `go test ./...` を毎回回し、渡した `tests/*.sh` を番兵の中で回す。選ぶものが無ければ回さず、job は成功で終わる。選び方は `tests/ci.sh` が確かめる。

| 変えたもの | 番兵の中で回す `tests/*.sh` |
|---|---|
| 検査の土台（`tests/lib/` のうち判定の道具と `pty-probe.py` を除くもの・`tests/isolation`・job を書く `.github/workflows/tests.yml`） | `image.sh` を除く全部 |
| 検査が読む置き場（`tests/host/`・`tests/kanban/`・`tests/package/`・`tests/process/`・`tests/adr-new`） | その置き場を読む検査（`host.sh` など） |
| `package/host/`（`host.sh` が回す plugin。HOME や上のフォルダの kanban を読む） | `host.sh` |
| `tests/<x>.sh` | その `tests/<x>.sh`（`schema.sh` なら出力を読む11本も） |
| Go（`cmd/`・`internal/`・root の `*.go`・`go.mod`・`go.sum`） | `smoke.sh`（`go test ./...` の隔離を見る。数分） |
| それ以外（文書・`package/` のほか・`schema/`・`image/`・`model/`・`tray/`・`mise.toml` など） | 回さない |

番兵の中の `verify-andon.sh` は、検査の土台を変えた PR では全部の場面を回す。番兵の作り方や検査の環境が変わると、どの場面の隔離も変わりうるためである。ほかの PR では、tests の job と同じ base と `ANDON_VERIFY_CHANGED=1` を渡し、変えたものに関係する場面だけを回す（上の「`verify-andon.sh` の場面」）。どちらにするかは `tests/lib/scope.sh --isolation-verify` が同じ差分から決め、選び方は `tests/ci.sh` が確かめる。3c が base から PR の commit の本文を読むので、job isolation も履歴を全部取る。

2026-12-10 に直近の PR の run 60 回を数えると、job isolation が `verify-andon.sh` を回した 28 回は平均 1,130 秒かかり、そのうち `verify-andon.sh` が平均 1,027 秒を占めた（全部の場面 57 個を子 4 本で回していた）。回さなかった回は、選ぶ検査があれば平均 133 秒、無ければ十数秒だった。場面を変えたものに関係する分に絞る前は、`tests/` を変えた PR では job isolation が PR の検査の時間を決めていた。絞ったことで番兵の中で回さなくなる場面の隔離は、Go の変更で `verify-andon.sh` を番兵の中で回さないのと同じく、週1回の点検が見る。

`image.sh` は docker が要るので番兵の中では回さない（tests の job が回す）。main の push では回さない。main で隔離が壊れていないかは、Andon を開発するセルの週1回の点検 `check-isolation`（[ADR-0047](adr/0047-idle-slots-run-upkeep.md) 決めたこと 18）が全部を回して見る。

## 残る危険

workflow を書き換えた branch をこの repo に push できる者は、マージ前でも GHCR に push できる。workflow 内の権限制限だけでは、この操作を防げない。
D1 の守る相手は「間違える担当」であり「偽る担当」ではないため、この意図的な回避は対象外として受け入れる（オーナーの決定、2026-11-05）。

apt のパッケージと npm・PyPI の推移的な依存は今回固定しないため、ビルド全体の完全な再現性は保証しない。sudo の権限を実行時に絞る判断も後続工程に残す。
