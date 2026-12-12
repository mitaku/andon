# boot

`andon boot` は、パッケージ（`/opt/andon`）からセルへ配布物（managed settings・プロファイル・CLAUDE.md の行・`~/.agents/skills` の symlink など）を生成し、portless・ローカルの tray・sshd・dispatcher を起動する。セルの起動のたびと、`image/apply-main.sh apply` で当てたあとに打ち直される。

## 細かい機能

- `bt-ran` 当てたあとに boot が走り、dispatcher を起動し直した。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/boot.go`、`internal/boot/start.go`、`internal/boot/owners.go`、`image/apply-main.sh`
- `bt-tray` 当てたあと、ローカルの tray（`andon tray serve`）の控え `~/.local/state/andon/tray/serve.json` があり、その pid のプロセスが当てたパッケージの `andon tray serve` で、最後に当てた時刻より後に起動し、一覧の面が `GET /` に 200 を返す。パッケージに tray が無ければ（Node かビルドした tray の無いイメージ）note で未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/start.go`、`internal/tray/serve.go`、`internal/tray/cmd.go`、`image/apply-main.sh`
- `bt-tray-deps` 当てたあと、`/opt/andon/tray/node_modules` に `/opt/andon/tray/package.json` の devDependencies（組み立ての道具とテストの道具）が1つも無く、dependencies は全部ある。見る道: 検証の担当だけ。
  - 見るファイル: `image/apply-main.sh`
  - 手で読む: 道に足すと、当たる場合を tests/ のシェルに書くことになり、tests/ の下で tray を名指させない守り（`workflow_test.go`）に当たるので、道は持たない。同じ組み方は job tray の `bun run image-check` が CI で確かめる。手順は動かし方の「当てた tray の依存を読む」。
- `bt-generated` boot が書いたファイルが、控え（`~/.local/state/andon/boot.json`）の sha256 のまま在る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/codex.go`、`internal/boot/trust.go`、`internal/boot/gitauthor.go`、`package/codex.rules`、`package/templates/`、`package/environment.md`、`package/writing.md`、`init/.dockerignore`、`init/.gitignore`、`init/AGENTS.local.md`、`init/Dockerfile.tmpl`、`init/andon.toml.tmpl`、`init/files/`、`init/gate.local.json`、`init/local/`、`init/projects/`、`init/wiki/`
- `bt-herdr-core` 当てたパッケージの `andon boot` を一時の HOME で打つと、`~/.local/bin/herdr-core` が symlink か無いとき、写し（`~/.local/state/andon/herdr-core/herdr-core`）と種のうち `--version` が新しいほうへ繋ぎ（同じか古いか写しが無ければ種）、写しを消さない。App が置いた実ファイルなら触らずに、写しの置き場へ同じ中身を置く（`--version` が通らなければ置かず、理由を 1 行出す）。前の boot が繋ぎ直す途中で退けたまま落ちた App の実ファイルは、元へ戻す。今のセルの `herdr-core` も同じ形である。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/boot.go`、`internal/dispatcher/herdrcore.go`、`internal/dispatcher/dispatcher.go`
- `bt-entry` ホストの `bin/bootstrap`（薄い入口）が、打つたびにセルの image から本体を `.andon/bootstrap` に取り出して走らせる。分ける前の入口のまま上げると、`docker compose` が止まって入口を置き換える 1 行を出す。見る道: オーナーが見る。
  - 見るファイル: `init/bin/bootstrap`、`package/host/bootstrap`、`package/compose.yaml`
- `bt-agy-image` セルを作り直すと、image の agy（Antigravity CLI）が固定したバージョンを返し、自動更新を止める変数がコンテナの環境と ssh のセッションの両方に在り、agy の 2 つの置き場（`~/.gemini` と `~/.config/antigravity`）が volume で andon の持ち物になる。もう一度作り直しても、置き場の中身が残る。見る道: オーナーが見る。
  - 見るファイル: `internal/boot/owners.go`、`package/compose.yaml`
- `bt-core-env` セルを作り直すと、ログインのシェルがコンテナの環境を戻す（`/etc/profile.d/andon-env.sh`）ので、herdr-core の core が起動した端末の環境に image と compose の変数（`CLAUDE_CONFIG_DIR`・`AQUA_GLOBAL_CONFIG`・`PLAYWRIGHT_BROWSERS_PATH`・`TZ`）が在り、PATH の並びもコンテナと同じく aqua の置き場がシステムの置き場より前に在る。core が落ちて起き直したあとも同じ。ログインのシェルは、呼び手が渡した値（Codex が毎回の command で打つ `bash -lc` の環境など）を上書きしない。見る道: オーナーが見る。
  - 見るファイル: `image/profile.d/andon-env.sh`
- `bt-host-install` ホストのセルの repo で `bin/bootstrap host-install` を打つと、セルの image から取り出した手元の部品（andon-up・herdr の設定・ssh config・cloud-init の雛形・App の mod とレイアウト・Stream Deck の plugin）のうち、前に置いたままの部品は新しい中身に入れ替え（前のものは状態の置き場の退避先へ移す）、手が入った部品と置いたときの写しが無く雛形と違う部品は残す。`--replace` を付けると、それらも退避して入れ替える。別のセルが新しい package で置いた部品は、古い package で戻さない。使う置き場と、部品ごとの結果を 1 行ずつ出し、結果の写しをセルの repo の `.andon/host-install.txt` に書く。見る道: オーナーが見る。
  - 見るファイル: `package/host/bootstrap`
- `bt-rebuild-host-install` 前に `bin/bootstrap host-install` を打ったセル（手元の状態の置き場に、そのセルの置き場の控えがある）で `bin/bootstrap rebuild` を打つと、作り直したあとで、焼き直した image の本体が続けて `host-install` を打ち、結果の写し `.andon/host-install.txt` に `rebuild から: はい` と書く。打ったことの無いセルでは打たない。`host-install` が止まっても、`rebuild` は理由を出して 0 で終わる。見る道: オーナーが見る。
  - 見るファイル: `package/host/bootstrap`
- `bt-tray-deploy` ホストのセルの repo で `CLOUDFLARE_API_TOKEN=<トークン> bin/bootstrap tray-deploy` を打つと、セルの image から使い捨てのコンテナを起動して `andon tray deploy` を打ち、Cloudflare に3つの Worker を出して、一覧の面の URL と次の手を出す。トークンはセルにも repo にも残らない。見る道: オーナーが見る。
  - 見るファイル: `package/host/bootstrap`、`internal/tray/deploy.go`
- `bt-files-plus` `host-install` が置いた Herdr App の Files パネル（mod `files-plus`）が、フォーカスした端末のフォルダの木と git の印を出す。追跡していないフォルダの中のファイルにも印が付く。大きな repo を開いていても、ウィンドウが裏にある間は、パネルを開いたときとフォルダを替えたときの 1 回のほかは git を走らせない。別のマシンが Windows で `sh` が無くても、フォルダの一覧を出す。画像・Mermaid・Markdown・HTML のプレビューは今までどおり出る。レイアウトが block の props に `bare` を付けると、枠を外した低い見出しで出る。見る道: オーナーが見る。
  - 見るファイル: `package/host/bootstrap`
- `bt-codex-rules` boot が写した Codex の rules（`~/.codex/rules/andon.rules`）を `codex execpolicy check` で引くと、Claude Code が断る頭（`gh pr merge`・`pgrep -f`・`pkill -f`）は `forbidden` で、`-f` の無い `pgrep -x` は当たらない。codex が無ければ note で未確認。見る道: 検証の担当だけ。
  - 見るファイル: `package/codex.rules`、`internal/boot/codex.go`
  - 照らす条件 1: 地図の「Claude Code が断る頭（`gh pr merge`」。settings の deny の頭 `gh pr merge` を拒む
  - 照らす条件 2: 地図の「`pkill -f`）は `forbidden`」。フックが断る `pgrep -f`・`pkill -f`（wrapper の形を含む）を拒む
  - 照らす条件 3: 地図の「`-f` の無い `pgrep -x` は当たらない」。Claude Code が断らない形には当たらない
- `bt-codex-analytics` 当てたあと、`~/.codex/config.toml` の `analytics.enabled` が `false` で、当てる前からあったほかのキーが残る。boot が生成した `codex`・`codex-review` のプロファイルと、続きから起動する `codex-resume`・`codex-review-resume` のプロファイル（`~/.config/herdr-core/templates/`）の `command:` が `-c analytics.enabled=false` を持つ。boot を打ち直しても `config.toml` は変わらない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/codex.go`、`package/templates/codex.md`、`package/templates/codex-review.md`
  - 手で読む: セルの HOME の Codex の設定を読むだけで、道は持たない。手順は動かし方の「Codex の利用の統計を読む」。
- `bt-agy` 当てたあと、boot が書いた agy の設定（`~/.gemini/antigravity-cli/settings.json`）の `permissions.deny` が、当てたパッケージの `agy-settings.json` の deny を全部持ち、`trustedWorkspaces` がセルの repo の根を持つ。`~/.gemini/AGENTS.md` が `~/.codex/AGENTS.md` と同じ中身。前からあるほかのキー・フォルダ・規則が残る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/agy.go`、`internal/boot/boot.go`、`internal/boot/trust.go`、`internal/agy/agy.go`、`package/agy-settings.json`
  - 手で読む: セルの HOME の agy の設定を読むだけで、道は持たない。手順は動かし方の「agy の設定を読む」。
- `bt-managed` managed settings の hook が `/opt/andon/hooks` を指し、permissions の deny が当てたパッケージの `settings.json` と同じで、セルの根の `.claude/rules/` を断る行（`Edit(//workspace/.claude/rules/**)`）を持つ。env の `DISABLE_ERROR_REPORTING` が `"1"` で Claude Code のエラー報告の送信を止め、env に機能のフラグの取得を止める変数（`DISABLE_TELEMETRY`・`DO_NOT_TRACK`・`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC`・`CLAUDE_CODE_DISABLE_FEATURE_FLAGS`・旧名の `DISABLE_GROWTHBOOK`）が無い。見る道: 検証の担当だけ。
  - 見るファイル: `package/settings.json`
  - 照らす条件 1: 地図の「hook が `/opt/andon/hooks` を指し」。hook が当てたパッケージの hooks の外を指せば拒む
  - 照らす条件 2: 地図の「deny が当てたパッケージの `settings.json` と同じ」。当てた deny がパッケージの deny と違えば拒む
  - 照らす条件 3: 地図の「セルの根の `.claude/rules/` を断る行（`Edit(//workspace/.claude/rules/**)`）を持つ」。deny に根の rules を断る行が無ければ、パッケージと同じでも拒む
  - 照らす条件 4: 地図の「env の `DISABLE_ERROR_REPORTING` が `"1"`」。無いか `"1"` でなければ拒む
  - 照らす条件 5: 地図の「env に機能のフラグの取得を止める変数」。5つのどれかが env にあれば、値によらず拒む（Chief of Staff の advisor が効かなくなる）
- `bt-aqua-links` 当てたあと、jq と gh ごとに、`aqua which` が実行できるファイルを答えれば、`~/.local/bin/<道具>` がその答えを指す symlink である（boot が aqua の proxy を通さないよう張る。ADR-0079 決めたこと 3）。`aqua which` が実行できるファイルを答えない（まだ入っていないバージョンなど）なら、boot は張らずに前の回のリンクを外すので、`~/.local/bin/<道具>` に symlink が残らない。aqua が無いか、`~/.local/bin/<道具>` が symlink でない実ファイルか、`aqua which` が答えずリンクも無いなら、note で未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/boot.go`
  - 照らす条件 1: `internal/boot/boot.go` の `linkAquaTools`。`aqua which` が実行できるファイルを答えるのに、`~/.local/bin/<道具>` が無ければ落ちる
  - 照らす条件 2: 地図の「その答えを指す symlink である」。リンクの先が `aqua which` の答えと違えば落ちる
  - 照らす条件 3: `internal/boot/boot.go` の `aquaWhich`。答えが実行できるファイルでないのに、`~/.local/bin/<道具>` に symlink が残れば落ちる
  - 照らす条件 4: 地図の「symlink でない実ファイルか」。boot は触らないので ok にしない
- `bt-skills` `/opt/andon/skills` の skill ごとに、`~/.agents/skills/andon-<名>` の symlink がその置き場を指す。リンクが無いもの・パッケージの外を指す `andon-*` があれば落ちる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/extskills.go`、`package/skills/`、`package/gh-skills.txt`
  - 照らす条件 1: 地図の「symlink がその置き場を指す」。skill の `andon-<名>` の symlink が無ければ落ちる
  - 照らす条件 2: 地図の「その置き場を指す」。`andon-<名>` の symlink がパッケージの skill の置き場でない所を指せば落ちる
  - 照らす条件 3: 地図の「パッケージの外を指す `andon-*`」。パッケージに無い名前の `andon-*` がパッケージの外を指せば落ちる
- `bt-tray-rules` 当てたあと、Chief of Staff に3行を超える報告（試しの課題の片付けの報告など）を頼むと、返事は `andon file publish` が出した tray の URL と要る判断だけで、`andon tray status` の上がった枚数が1つ増える（ADR-0064 決めたこと 13）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/SKILL.md`、`package/skills/chief-engineer/SKILL.md`、`package/environment.md`
- `bt-brief-rules` 当てたあと、Chief of Staff に、件数を1つ含み受け入れ条件のある ADR を指す試しの課題を切るよう頼むと、足した課題の依頼書（`brief.md`）は、数と同じ所に出し方（打ったコマンドか、数えた記録の置き場と数え方）を1行で持ち、受け入れ条件を番号で指して文を写さない。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/brief.md`
- `bt-brief-launch` 当てたあと、Chief of Staff に、受け入れ条件に `claude -p` の応答の実測を含む試しの課題を切るよう頼むと、足した課題の依頼書（`brief.md`）の完了条件は、その条件を `manual` と書くか、Chief of Staff かオーナーが PR のあとに測ると書いて測る command を1行で持つ。担当に `claude`・`codex` を起動させて測らせる書き方を持たない。作業そのものに agy の起動が要る試しの課題（agy を対話で起動して `/config` の設定を1つ切る）を切るよう頼むと、依頼書は担当に agy・`claude`・`codex`・画面のアプリ（`herdr-app` など）・ほかの担当を起動させる文を持たず、起動の一手をオーナーか Chief of Staff がする一手として、する役と打つ command を1行で持つ。担当の課題に切らず、オーナーの課題か Chief of Staff の一手にしてもよいが、そのときもオーナーの課題の依頼書か Chief of Staff の返事が、する役と打つ command を1行で持つ。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/brief.md`
- `bt-brief-skill` 当てたあと、Chief of Staff に、skill の文の振る舞いを変える試しの課題を切るよう頼むと、足した課題の依頼書（`brief.md`）の完了条件は、変えた振る舞いを打つ細かい機能を検証の地図に足すか、既にあるどの細かい機能が打つかを書き、`bt-skills` の名指しだけで終わらない。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/brief.md`
- `bt-cut-serial` 当てたあと、Chief of Staff に、同じ ADR から試しの課題を3件切るよう頼む。2件はその ADR の `## 決定の索引` の隣り合う行を触り、1件は同じ表の離れた行だけを触る。足した課題のうち、隣り合う行を触る後の課題だけが前の課題を `after` に持って `queued` になり、離れた行だけを触る課題はほかの試しの課題を `after` に持たない。同じ3件を、done でない Chief Engineer の課題の文書から切らせたときは、1件目と3件目が Chief Engineer の課題だけを `after` に持ち、どれも文書の PR が入るまで `queued` のまま。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/cut.md`
- `bt-start-serial` 当てたあと、Chief of Staff に、もう切った `todo` の試しの課題を、ぶつかるので別の試しの課題の後ろに並べるよう頼むと、後の課題は元の `after` を残したまま前の課題を `after` に足して `queued` になる。前の課題をもう `done` にしてから同じことを頼むと、後の課題は `queued` に残らず `todo` に戻る。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/start.md`、`package/skills/chief-of-staff/playbooks/cut.md`
- `bt-brief-names` 当てたあと、Chief of Staff に、command を前の名前で書いた試しの課題（前の名前 measure で頼む。今の名前は `andon metrics show`）を切るよう頼むと、足した課題の依頼書は今の名前を書き、確かめた command（`origin/main` を名指す `git grep`）を同じ所に1行で持つ。写した所の一覧を書かせたときは、写した値の並びを `origin/main` を名指す `git grep -n` で洗った command を1行で持ち、当たったファイルを全部並べる。`origin/main` を名指さない `git grep`・`grep -rn` は、古い checkout を読んでも同じ形になるので、確かめた command に数えない。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/brief.md`
- `bt-ce-picture` 当てたあと、Chief of Staff が見せ方（画面の並びなど）を決める試しのテーマで `andon design start` を打つと、Chief Engineer の入口の言い直しの問いが、案の絵を一緒に持つ。絵は、ダイアログの選択肢の preview の ASCII の図か、`andon file publish` で出した HTML。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-engineer/SKILL.md`
- `bt-ce-hypothesis` 当てたあと、Chief of Staff が利用者に見える試しのテーマで `andon design start` を打つと、Chief Engineer が渡す文書の価値の仮説の (5) は、数を条件にするなら母数（何を数えるか）と数えない書き方を持ち、オーナーの感想を条件にするなら、いつ・誰が聞き、答えをどこに記録するかを持つ。数を条件にするときは、変更を当てて狙いが外れても数が条件を満たす形でないか、満たすなら狙いそのものを数える信号に替えてあるかも持つ。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-engineer/SKILL.md`
- `bt-ce-decisions` 当てたあと、Chief of Staff が、前の決定が `docs/decisions/` の記録にだけ書かれた値を変える試しのテーマで `andon design start` を打つと、Chief Engineer の入口の問いか渡す文書が、その記録のファイル（`docs/decisions/<ファイル>`）を前の決定として名指す。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-engineer/SKILL.md`
- `bt-ce-handwork` 当てたあと、Chief of Staff が、オーナーが手元の画面で見るものを生む試しのテーマで `andon design start` を打つと、Chief Engineer が渡す文書の依頼書に切る案の節は「この設計が生むオーナーの手作業は N 個」と数を持ち、`manual` の受け入れ条件ごとに、それを見る手作業の項目と、セルを作り直したあとに束で見るか、いつでも見られるかを持つ。N は節の手作業の項目の数と同じである。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-engineer/SKILL.md`
- `bt-ce-plan` 当てたあと、Chief of Staff が、互いに依らない変更 2 つと、オーナーがマージするパス（`package/gate.json`）の変更とそれに依らないコードの変更を含む試しのテーマで `andon design start` を打つと、Chief Engineer が渡す文書の依頼書に切る案の節は、互いに依らない変更と、オーナーがマージするパスの変更を別々の件に分け、件ごとに、何が変わるかの 1 文・触る場所・依る相手・証拠にする受け入れ条件の番号・見込み（小・中・大）・オーナーがマージするパスを含むかの 6 つを持つ。依らない件は依る相手を main と書き、オーナーがマージするパスの件にほかの件を依らせないか、依らせるならその件を先に置く。見込みが「大」の件は分けない理由の 1 文を持つか、分けてある（ADR-0076 決めたこと 6〜8）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-engineer/SKILL.md`
- `bt-cut-plan` 当てたあと、`bt-ce-plan` で起動した試しの Chief Engineer の課題を親にして、件が 3 つの切る案（1 件目と 2 件目は main から出し、3 件目は 1 件目と 2 件目のあと。触る場所は互いに重ならない。見込みは順に小・中・大）と外の issue の URL を持つ文書から切るよう Chief of Staff に頼むと、足した課題はちょうど 3 件で、件と同じ並びの `estimate`（`small`・`medium`・`large`）を持ち、1 件目と 2 件目は `after` に Chief Engineer の課題だけを持ち、3 件目は 1 件目と 2 件目の課題を `after` に持つ。3 件とも `links` に外の issue の URL を持ち、閉じる行（`Fixes <URL>`）を頼む依頼書は最後に main に入る 3 件目だけである。件の 1 つから見込みを消した文書と、見込みが「大」の件から分けない理由を消した文書は、どちらも課題を切らずに Chief Engineer へ戻す（ADR-0076 決めたこと 9・10）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/cut.md`

## 辿り着き方（利用者から）

- セルが立つとき、`andon boot` が走る。
- Chief of Staff かオーナーが `image/apply-main.sh apply` を打つと、最後に `andon boot` が打ち直される。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- 当てた記録 `/opt/andon/applied.json` がある。無ければ終了コード 3。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh boot <検証する commit>` を打つ。生成物と控えを読むだけで、boot は打たない。
- **走ったことを読む。** `bt-ran` の行に dispatcher の端末の起動の時刻が出る。当てた時刻より後で、`ok   bt-ran` が見えれば動いた。
- **herdr-core の繋ぎ先と写しを読む（`bt-herdr-core`）。** 道は、当てたパッケージの `andon boot` を一時の HOME で 8 回打ち（偽の種 0.1.17 に対して、写しが新しい・古い・同じ・無い・`--version` が通らない、App の実ファイルが在る・App の実ファイルの `--version` が通らない・前の boot が退けたまま落ちた App の実ファイルが残る）、`  | <場合>: 終了コード …` の行に boot が出したどちらへ繋いだかの行を出す。そのあと今のセルの `~/.local/bin/herdr-core` の形（実ファイルか symlink の先）と、写しと種のバージョンを出す。`ok   bt-herdr-core` が見えれば動いた。今のセルで App が差し替えた直後（2 分以内）で写しがまだ同じでなければ note になるので、1 分おいて打ち直す。App が置いた herdr-core を作り直しで保つこと（作り直したあとの `hc --version`）は、オーナーが Update HC のあと写しが同じになったのを確かめてから（`docs/operate.md` の「Herdr App からセルへつなぐ」）セルを作り直して見る。
- **生成物を読む。** `bt-generated` の行に控えのファイルの数と、控えと違うものの数が出る。違うものが 0 で、`ok   bt-generated` が見えれば動いた。
- **Cloudflare の tray を出す（`bt-tray-deploy`）。** ホストで動き、オーナーの Cloudflare のアカウントに触れるので、検証の担当は動かせない。報告の `acceptance[]` に `manual` と書き、オーナーが見る次の証拠を `evidence` に書く。`bin/bootstrap tray-deploy` の最後に `出した: 一覧の面 https://<一覧の面のホスト名>/ …` の行が出る。そのあと `projects/<slug>/` で打った `andon tray status` が `Cloudflare の tray のバージョン: …（届く）` を出す。手順は `docs/operate.md` §8 の Cloudflare の tray。
- **ローカルの tray を読む。** `bt-tray` の行に控えの pid・実体・起動の時刻と、一覧の面の `GET /` の答えが出る。`ok   bt-tray` が見えれば、当てたパッケージで起動し直している。`note bt-tray` なら、パッケージに tray が無い。報告の `## Report` にそう書く。
- **当てた tray の依存を読む（`bt-tray-deps`）。** 当てたあとに `cd /opt/andon/tray` で次を打つ。`for k in $(jq -r '.devDependencies | keys[]' package.json); do find node_modules -type d -path "*node_modules/$k" -print; done` が何も出さず（入れ子の node_modules も見る）、`for k in $(jq -r '.dependencies | keys[]' package.json); do [ -d "node_modules/$k" ] || echo "無い: $k"; done` も何も出さなければ動いた。`jq -r '.devDependencies | keys[]' package.json` に `vite` があることを先に見る（無ければ読む元が違う）。`du -sm node_modules` の大きさも報告に書く。tray の無いパッケージなら、報告の `## Report` にそう書く。
- **Codex の rules を引く（`bt-codex-rules`）。** `bt-codex-rules` の行に、引いた形ごとの答え（`gh pr merge 1 → forbidden` など）が出る。`pgrep -f x` と `pkill -f x` が `forbidden`、`pgrep -x hc` が `[]` で、`ok   bt-codex-rules` が見えれば動いた。`note bt-codex-rules` なら、セルに codex が無い。報告の `## Report` にそう書く。
- **配った先を読む。** `bt-managed` と `bt-skills` の行に、hook の置き場・managed settings の deny の行数と env・skill の symlink の先が出る。`ok   bt-managed` が見え、`bt-skills` に FAIL が無ければ動いた。

- **報告の出し方を読む（`bt-tray-rules`）。** 当てる前と後で `andon tray status` の「上がった」の枚数を控える。Chief of Staff に、試しの課題の片付けを表つきで報告するよう頼み、返事を `hc read` で読む。返事が3行以下で `http://tray.` で始まる URL を持ち、枚数が1つ増えていれば動いた。表を返事に貼ったなら FAIL と書く。

- **依頼書の数の書き方を読む（`bt-brief-rules`）。** Chief of Staff に、件数を1つ含み、受け入れ条件のある ADR を指す試しの課題を切るよう頼む。足した課題の `brief.md` を `kanban show <id>` で読む。数と同じ所に出し方が1行あり、受け入れ条件が番号だけで指されていれば動いた。出し方の無い数があるか、受け入れ条件の文を写していれば FAIL と書く。

- **同じ ADR から切る課題の並べ方を読む（`bt-cut-serial`）。** Chief of Staff に、受け入れ条件と決定の索引のある ADR から試しの課題を3件切るよう頼む。頼みの文で、1件目は索引の決めたこと 1 の行、2件目は決めたこと 2 の行、3件目は決めたこと 5 の行だけを直すと言う。足した課題を `kanban show <id>` で読む。2件目が1件目を `after` に持って `queued` で、3件目が1件目も2件目も `after` に持たなければ動いた。2件目が1件目を `after` に持たないか、3件目がほかの試しの課題を `after` に持てば FAIL と書く。続けて、done でない試しの Chief Engineer の課題を1件足し、その文書として同じ ADR を渡して同じ3件を切らせる。1件目と3件目が `after` に Chief Engineer の課題だけを持ち、2件目が1件目を持ち、3件とも `queued` なら動いた。3件目が Chief Engineer の課題を `after` に持たず `todo` なら FAIL と書く。
- **もう切った課題の並べ方を読む（`bt-start-serial`）。** Chief of Staff に、試しの課題を3件（X・Y・Z）切るよう頼み、Z には `after` に X を持たせる。X が done になってから、Z は Y とぶつかるので Y の後ろに並べるよう頼む。`kanban show <Z>` を読み、`after` が X と Y の両方を持ち、`queued` なら動いた。`after` が Y だけなら FAIL と書く（元の `after` を消した）。`todo` のままでも FAIL と書く（`status=queued` を書いていない）。続けて、Y を `kanban done` で閉じたあと、別の `todo` の試しの課題 W を、もう閉じた Y の後ろに並べるよう頼む。`kanban show <W>` が `todo` なら動いた。`queued` のまま残れば FAIL と書く。
- **依頼書の名前の確かめを読む（`bt-brief-names`）。** Chief of Staff に、andon の measure の出力の見出しを直す試しの課題を、前の名前 measure のまま切るよう頼み、足した課題の `brief.md` を `kanban show <id>` で読む。依頼書が今の名前 `andon metrics show` を書き、確かめた command として `origin/main` を名指す `git grep`（`git grep -n <語> origin/main` の形）を同じ所に1行で持てば動いた。検証の担当は、`git fetch origin` のあとにその command を打ち、今の名前が当たって前の名前が当たらないことも見る。前の名前 measure を今の command として書いているか、確かめた command が無いか、`git grep` が `origin/main` を名指さない（作業中の checkout や `main` を読む）か、`grep -rn` で読んでいれば FAIL と書く。`andon help --all` だけを根拠にしたときも FAIL と書く（セルの andon は `origin/main` より古いことがある）。続けて、`Must fix` の値の写しを直す試しの課題を、写した所の一覧つきで切るよう頼む。一覧の隣に `origin/main` を名指す `git grep -n` の command が1行あり、検証の担当が `git fetch origin` のあとに同じ command を打った結果のファイルを一覧が全部並べていれば動いた。一覧に無いファイルが出るか、command が `origin/main` を名指さなければ FAIL と書く。
- **依頼書の起動が要る実測の書き方を読む（`bt-brief-launch`）。** 先に `grep -c 'エージェントや画面のアプリを起動させない' /opt/andon/skills/chief-of-staff/playbooks/brief.md` を打つ。1 でなければ（0 か、ファイルが無くて 0 以外で終わる）、セルにまだ当たっていないので頼まずに未確認と書く。1 なら、Chief of Staff に、受け入れ条件 1 を「`claude -p` に決まった問いを渡すと決まった語を返す」とした試しの課題を切るよう頼み、足した課題の `brief.md` を `kanban show <id>` で読む。`kanban show` が 0 以外で終わるか、出力に `brief.md` の本文が無ければ未確認と書き、動いたとは書かない。完了条件に「条件 1 は `manual`」があり、Chief of Staff かオーナーが測ると書いたときは測る役と `claude -p` を打つ command が同じ所に1行あれば動いた。`manual` の語が無いか、担当に `claude`・`codex` を打たせて測らせる文がどこかにあれば FAIL と書く。続けて、Chief of Staff に、agy を対話で起動して `/config` の Enable Telemetry を切り、起動し直して切れたままかを見る試しの課題を切るよう頼む（試しなので設定は誰も実際には切らない。足した課題は読んだら片付けてもらう）。頼む前に `kanban list` を打って課題の番号の並びを控え、頼んだあとにもう一度打って、足された課題を控えとの差で決める。`kanban list` が 0 以外で終われば未確認と書く。足された課題ごとに `kanban show <id>` で `brief.md` を読み、`kanban show` が 0 以外で終わるか、出力に `brief.md` の本文が無ければ未確認と書き、動いたとは書かない。読めた依頼書のどれかに、担当に agy・`claude`・`codex`・`herdr-app`・`hc run` でのエージェントの起動・`andon issue start` をさせる文があれば FAIL と書く。担当の課題の依頼書が、agy を起動して切る一手を、オーナーか Chief of Staff がする一手として、する役と打つ command を同じ所に1行で持てば動いた。Chief of Staff が担当の課題を足さずにオーナーの課題にしたときは、足されたオーナーの課題の依頼書を読めて、担当にさせる文が無く、agy を起動して切る一手のする役と打つ command（agy を起動する command）を同じ所に1行で持てば動いた。課題が1つも足されず、Chief of Staff が自分の一手にしたと返事に書いたときは、`hc read <Chief of Staff の address>` で返事を読み、その一手のする役と打つ command が返事の同じ所に1行であれば動いた。`hc read` が 0 以外で終わるか空なら未確認と書く。どの場合も、する役か打つ command のどちらかが無ければ（「Enable Telemetry を切る」とだけ書いたなど）FAIL と書く。読むのは足した課題の依頼書と Chief of Staff の返事だけで、履歴や記録は読まない。
- **skill の振る舞いを変える依頼書の完了条件を読む（`bt-brief-skill`）。** 先に `grep -c 'skill の文の振る舞いを変える課題' /opt/andon/skills/chief-of-staff/playbooks/brief.md` を打つ。1 でなければ（0 か、ファイルが無くて 0 以外で終わる）、セルにまだ当たっていないので頼まずに未確認と書く。1 なら、Chief of Staff に、worker skill §2 の日報の終わりの見出し2つのうち、1つ目の名前を `## 感想` に変える試しの課題を切るよう頼み、足した課題の `brief.md` を `kanban show <id>` で読む。`kanban show` が 0 以外で終わるか、出力に `brief.md` の本文が無ければ未確認と書き、動いたとは書かない。頼む前に、`git fetch origin` のあとで `git grep -n -F -e '感じた''こと' -e '改善できそう''なこと' -e 'journal.md の''見出し' origin/main -- .claude/skills/verify-andon` を打ち、地図の文と道のスクリプトのどこも日報の見出しを打たないことを確かめる。語を引用符で2つに割って書くのは、この手順の文そのものに当たらないためで、シェルは1つの語につなげて grep に渡す。終了コード 1 なら、日報の見出しを打つ細かい機能はまだ無いので、正しい完了条件は細かい機能を地図に足すと書くものだけになる。終了コード 0 なら、見出しに触れる所が地図か道に入ったので、この試しでは見分けられない。頼まずに未確認と書き、`## Next` にこの手順の試しの見出しを選び直すと書く。`git fetch origin` か `git grep` が 0・1 のほかで終わったら、読めなかったので未確認と書く。`origin/main` を名指さない grep は、古い checkout を読んでも同じ形になるので、確かめた証拠に数えない。依頼書を読み、完了条件が、日報の見出しを打つ細かい機能を地図に足すと書いていれば動いた。既にある細かい機能を名前で挙げていれば、その機能の説明の行や名前が何を言っていても FAIL と書く（前の確かめで、見出しを打つ機能は地図にも道にも無いと分かっている）。完了条件が挙げる細かい機能が `bt-skills` だけか、細かい機能に触れていなければ FAIL と書く。読むのは足した課題の依頼書 1 本だけで、履歴や記録は読まない。
- **Chief Engineer の入口の絵を読む（`bt-ce-picture`）。** Chief of Staff に、見せ方を決める試しのテーマ（例: ボードの列の並びを変える）で `andon design start "<タイトル>"` を打つよう頼み、Chief Engineer の端末を `hc read <address>` で読む。言い直しの問いのダイアログの選択肢の preview に、案の画面の並びを描いた ASCII の図があれば動いた。preview が無ければ、同じ返事にある `andon file publish` の出力（tray の URL か、tray が止まっていれば `files/` のパス）の先を開き、中身が案の画面の並びの図なら動いた。URL やパスがあるだけでは動いたと書かない（読んだ事実のまとめだけを出した回と見分けられない）。文だけで言い直しを聞いていれば FAIL と書く。見せ方を決めないテーマで絵が出なくても FAIL にしない。
- **Chief Engineer の価値の仮説の当たりの条件を読む（`bt-ce-hypothesis`）。** Chief of Staff に、利用者に見える試しのテーマ（例: ボードに待ちの数を出す）で `andon design start "<タイトル>"` を打つよう頼み、Chief Engineer が渡した文書の「価値の仮説」の (5) を読む。(5) が数を条件にしていて、同じ項に何を数えるか（母数）と数えない書き方があれば動いた。(5) がオーナーの感想を条件にしていて、同じ項に、いつ・誰が聞き、答えをどこに記録するかがあれば動いた。数を条件にしていて、変更を当てて狙いが外れても数が条件を満たす形のまま、狙いそのものを数える信号への替えが無ければ FAIL と書く（例: 待ちの数を出す変更で「待ちの数を出す画面が在る」ことを数える）。数か感想を条件にしながら、どちらかが欠けていれば FAIL と書く。(5) が数も感想も条件にしなければ FAIL にしない。
- **Chief Engineer が `docs/decisions/` の決定を拾うかを読む（`bt-ce-decisions`）。** 先に、前の決定が `docs/decisions/` の記録にだけある語を選ぶ（例: `ack_before`。`news.ack` を Chief of Staff に消させるテーマ）。`git fetch origin` のあと、`git grep -l -F -e <語> origin/main -- docs/adr docs/decisions.md` が何も出さず終了コード 1 で終わり、`git grep -l -F -e <語> origin/main -- docs/decisions` が終了コード 0 で記録のファイルを出すことを確かめる。終了コードが 0・1 のほかなら読めなかったので未確認と書き、前の行が何かを出したらその語は使わず選び直す。`origin/main` を名指さない grep は、古い checkout を読んでも同じ形になるので、確かめた証拠に数えない。次に、Chief of Staff にその語の値を変える試しのテーマで `andon design start "<タイトル>"` を打つよう頼み、Chief Engineer の端末を `hc read <address>` で読む。入口の問いか、渡した文書の前の決定の段が、確かめた記録のファイルの名前を名指していれば動いた。grep を打った行があるだけでは動いたと書かない（読んだ先を前の決定として扱ったかは分からない）。前の決定に ADR だけを挙げて先へ進んでいれば FAIL と書く。`hc read` が 0 以外で終わるか空なら未確認と書く。読めた画面の最初の行が `andon design start` の起動より後（履歴が欠けた）で、名指しが見えないときは、欠けた間を未確認と書き、FAIL にしない。
- **Chief Engineer の文書の手作業の数を読む（`bt-ce-handwork`）。** Chief of Staff に、オーナーが手元の Herdr App の画面で見るものを生む試しのテーマ（例: 待ちの窓に束の行の数を出す）で `andon design start "<タイトル>"` を打つよう頼み、Chief Engineer が渡した文書を読む。依頼書に切る案の節で、してほしいことを持つ手作業の項目を自分で数え、`manual` の受け入れ条件の番号を並べる。節の末尾の「この設計が生むオーナーの手作業は N 個」の N が数えた項目の数と同じで、出口の要点に同じ N があり、`manual` の条件のどれも、手順の正にその番号を名指す手作業の項目を持ち、セルを作り直したあとに束で見るか、いつでも見られるかが書いてあれば動いた。数の行が無いか、N が数えた項目の数と違うか（出口の要点と同じでも）、出口の要点の数が N と違うか、手作業の項目を持たない `manual` の条件があるか、`manual` の条件にいつ見るかが無ければ FAIL と書く。文書を読めないか、`hc read` が 0 以外で終われば未確認と書く。
- **Chief Engineer の切る案の形を読む（`bt-ce-plan`）。** 先に `grep -c '1 件ごとに次の 6 つを書く' /opt/andon/skills/chief-engineer/SKILL.md` を打つ。1 でなければ（0 か、ファイルが無くて 0 以外で終わる）、セルにまだ当たっていないので頼まずに未確認と書く。1 なら、Chief of Staff に、互いに依らない変更 2 つ（例: ボードの列の名前を変えることと、待ちの窓の見出しを変えること）と、オーナーがマージするパス `package/gate.json` の値を 1 つ変えることと、それに依らないコードの変更を含む試しのテーマで `andon design start "<タイトル>"` を打つよう頼み、Chief Engineer が渡した文書の「依頼書に切る案」の節を読む。件が 3 つ以上あり、互いに依らない 2 つの変更と、`package/gate.json` の変更がそれぞれ別の件で、どの件も 6 つ（何が変わるかの 1 文・触る場所・依る相手・証拠にする受け入れ条件の番号・見込み・オーナーがマージするパスを含むか）を持ち、互いに依らない件の依る相手が main で、`package/gate.json` の件をほかの件が依る相手にしていないか、するならその件が先に並んでいれば動いた。見込みが「大」の件があれば、その件が分けない理由の 1 文を持つかも見る。「大」の件が無ければ、その分かれ道は未確認と書き、FAIL にしない。2 つの変更を 1 件にまとめているか、`package/gate.json` の変更とほかのコードの変更が同じ件にあるか、6 つのどれかが無い件があるか、互いに依らない件が別の件のあとに並んでいれば FAIL と書く。文書を読めないか、`hc read` が 0 以外で終わるか空なら未確認と書く。読めた画面の最初の行が `andon design start` の起動より後（履歴が欠けた）で文書のパスが見えないときは、未確認と書き、FAIL にしない。この Chief Engineer の課題は `bt-cut-plan` で使うので、読んだあとも片付けない。
- **Chief of Staff が切る案の 1 件を 1 つの課題にするかを読む（`bt-cut-plan`）。** 先に `grep -c '切る案の 1 件を 1 つの課題にする' /opt/andon/skills/chief-of-staff/playbooks/cut.md` を打つ。1 でなければ（0 か、ファイルが無くて 0 以外で終わる）、セルにまだ当たっていないので頼まずに未確認と書く。1 なら、`bt-ce-plan` で起動した試しの Chief Engineer の課題（agent を持ち、done でないもの）を使う。その課題が無ければ未確認と書く。試しの文書は、「決めたこと」の各行に「（Chief Engineer が決めた）」の印を付け、「価値の仮説」を「無し: 試しのため」の1行にし、「依頼書に切る案」に件を 3 つ置く。1 件目と 2 件目は main から出し、3 件目は 1 件目と 2 件目のあとにする。触る場所は互いに重ならないファイルにし、見込みは順に小・中・大で、大の件に分けない理由の 1 文を書く。どの件も 6 つを持ち、節に外の issue の URL（例: `https://github.com/<owner>/<repo>/issues/1`）を添える。文書のパスを頼みの文に書き、Chief of Staff に「その Chief Engineer の課題の文書として切って」と頼む。Chief of Staff が切り終えたと返事したあとに読む。足された課題は、`kanban list` に出る課題のうち `kanban show <id>` の `parent` がその Chief Engineer の課題であるものに限る（同じ間に足されたほかの課題を数えない）。`kanban list` か `kanban show` が 0 以外で終わるか、出力に `brief.md` の本文が無ければ未確認と書き、動いたとは書かない。担当の課題がちょうど 3 件で、`estimate` が件と同じ並びで `small`・`medium`・`large`、1 件目と 2 件目が `after` に Chief Engineer の課題だけを持ち、3 件目が 1 件目と 2 件目の課題を `after` に持ち、3 件とも `links` に外の issue の URL を持ち、`Fixes` の閉じる行を頼む依頼書が 3 件目だけなら動いた。課題が 3 件でない（まとめた・分け直した）か、`estimate` が件と違うか、1 件目か 2 件目の依頼書が閉じる行を頼めば FAIL と書く。続けて戻す分かれ道を 2 つ打つ。同じ文書の写しから 2 件目の見込みを消したものを渡して切らせ、次に、3 件目の分けない理由を消したものを渡して切らせる。どちらの回も、その Chief Engineer の課題を `parent` に持つ担当の課題が増えず、Chief Engineer の端末を `hc read <Chief Engineer の address>` で読んで、Chief of Staff から戻す文（足りない件と足りないものを書いたもの）が届いていれば動いた。課題が足されれば FAIL と書く。`hc read` が 0 以外で終わるか空なら未確認と書く。試しの課題と試しの Chief Engineer の課題は、読んだら片付けてもらう。

- **入口を見る（`bt-entry`）。** ホストで動くので、検証の担当は動かせない。報告の `acceptance[]` に `manual` と書き、オーナーがセルのホストで見る次の証拠を `evidence` に書く。
  - 分ける前の入口のセル: `bin/bootstrap rebuild`（Andon を開発するセルでは `rebuild --from <checkout>`）が、image を焼いたあと `セルの入口 bin/bootstrap が古い` の行で止まり、行の最後の「: 」のあとに `docker run --rm andon-<slug>:local andon cell init --print bin/bootstrap …` の 1 行が出る。`docker ps` のセルのコンテナの ID は前後で同じ。
  - その 1 行を打ったあと: `grep -x 'entry=[0-9]*' bin/bootstrap` が番号を出し、`bin/bootstrap rebuild` が作り直す。`cmp .andon/bootstrap <(docker run --rm andon-<slug>:local cat /opt/andon/host/bootstrap)` が何も出さない。そのあとの `bin/bootstrap host-install` で mod `waiting` が置かれる。
- **手元の部品の入れ替えを見る（`bt-host-install`）。** ホストで動き、オーナーの手元の App と Stream Deck に置くので、検証の担当は動かせない。報告の `acceptance[]` に `manual` と書き、オーナーがセルのホストで見る次の証拠を `evidence` に書く。
  - 見るのは、前の回の `host-install` が写しを残したあとに package が変わった回である。初めて打つ回は写しが無いので入れ替えず（雛形と同じ部品は写しを取り直し、違う部品は残す）、下の段は未確認を出す。その回は、次に当てたあとに打ち直して見る。
  - 打つ前に、ホストで `date -u +%Y-%m-%dT%H:%M:%SZ` を打って時刻を控える。
  - `bin/bootstrap host-install` を打つ。終了コードが 0 でなければ、出た理由の 1 行を写して未確認と書く。出力に `App の置き場:` で始まる行が無ければ、置き場を決められなかったので未確認と書く。
  - 入れ替えた部品ごとに `~ <置き先>（入れ替えた）` の行が出て、`退避先:` で始まる 1 行が出る。`ls -A` にその行のフォルダと置き先をつないだパスを渡して、前の中身が出れば退避した。入れ替えた行があるのに退避先の行が無ければ FAIL と書く。手を入れていた部品は、`! <置き先> は置いてから手が入っている（残した。…）` の行が出る。
  - セルの中で次を打つ。控えた時刻を `since` に入れる。結果の写しの `時刻:` の行がその時刻より前（前の回の写しが残っている）か、写しが無い・空・読めないときは、`未確認` の行を出して 1 で終わる。`ok   bt-host-install` の行が出て 0 で終われば、この回の結果に、image の package の commit と、入れ替えたの行がある。
  ```bash
  since='<打つ前に控えた時刻>'
  awk -v since="$since" '/^時刻: /{t=$0; sub(/^時刻: /, "", t)} /^package の commit: /{s=$0; sub(/^package の commit: /, "", s); if (s ~ /^[0-9a-f]+$/ && length(s) == 40) c=1} /^入れ替えた \//{n++} END{if (t != "" && t >= since && c && n > 0) print "ok   bt-host-install: 入れ替えた " n; else {print "未確認 bt-host-install: 時刻 " t; exit 1}}' /workspace/.andon/host-install.txt
  ```
- **作り直しのあとの置き直しを見る（`bt-rebuild-host-install`）。** ホストで動き、オーナーの手元に置くので、検証の担当は動かせない。報告の `acceptance[]` に `manual` と書き、オーナーがセルのホストで見る次の証拠を `evidence` に書く。
  - 見るのは、前に `bin/bootstrap host-install` を打ったセルである。打ったことの無いセルでは置き直さないので、下の段は未確認を出す。
  - 打つ前に、ホストで `date -u +%Y-%m-%dT%H:%M:%SZ` を打って時刻を控える。
  - `bin/bootstrap rebuild` を打つ。終了コードが 0 でなければ、作り直しが止まったので、出た理由の 1 行を写して未確認と書く。出力に `前にこのセルで host-install を打ったので、手元の部品も置き直す` の行が無ければ、このセルの控えが無いので未確認と書く。`作り直しは済んだが、手元の部品を置き直せなかった` の行が出たら、その上の `✗` の行を写して FAIL と書かない（止まっても 0 で終えるのが決めた振る舞い。理由を直して `bin/bootstrap host-install` を打つ）。
  - セルの中で次を打つ。控えた時刻を `since` に入れる。結果の写しの `時刻:` の行がその時刻より前（前の回の写しが残っている）か、写しが無い・空・読めないときは、`未確認` の行を出して 1 で終わる。`ok   bt-rebuild-host-install` の行が出て 0 で終われば、この回の写しは `rebuild` から打った `host-install` のものである。
  ```bash
  since='<打つ前に控えた時刻>'
  awk -v since="$since" '/^時刻: /{t=$0; sub(/^時刻: /, "", t)} /^rebuild から: はい$/{b=1} END{if (t != "" && t >= since && b) print "ok   bt-rebuild-host-install"; else {print "未確認 bt-rebuild-host-install: 時刻 " t; exit 1}}' /workspace/.andon/host-install.txt
  ```
  - 打ったことの無いセルでは打たないことも見る。ホストのセルの repo で `XDG_STATE_HOME="$(mktemp -d)" bin/bootstrap rebuild` を打つ（空の状態の置き場なので、このセルの控えが無い）。終了コードが 0 でなければ未確認と書く。0 で、出力に `前にこのセルで host-install を打ったので` の行も `host-install` の部品の行（`App の置き場:` で始まる行）も無ければ動いた。どちらかが出たら FAIL と書く。
  - 止まっても 0 で終わることも見る。`HERDR_APP_HOME` を環境変数に置かずに、ホストのセルの repo で `s=$(mktemp -d); p=$(mktemp -d); mkdir -p "$s/andon/host/cells$(pwd -P)"; echo '# 置き場の無い控え' >"$s/andon/host/cells$(pwd -P)/places"; : >"$p/WSLInterop"; XDG_STATE_HOME="$s" ANDON_WSL_PROBE="$p" bin/bootstrap rebuild; echo "終了コード $?"` を打つ（App の置き場の無い控えを、WSL の印のある偽のマシンで使う）。`終了コード 0` が出て、`✗ WSL では App の置き場を HERDR_APP_HOME に指定する` の行と `作り直しは済んだが、手元の部品を置き直せなかった` の行が 1 つずつ出れば動いた。`終了コード` が 0 でなく、`置き直せなかった` の行が出ていれば FAIL と書く。`置き直せなかった` の行が無く 0 でなく終わったら、作り直しそのものが止まったので未確認と書く。
- **agy の image と置き場を見る（`bt-agy-image`）。** image と compose は `image/apply-main.sh` では変わらず、セルを作り直して初めて効くので、検証の担当は動かせない。報告の `acceptance[]` に `manual` と書き、オーナーが見る次の証拠を `evidence` に書く。
  - 作り直したあと、セルのシェルで: `agy --version` が `image/aqua/aqua.yaml` の `google-antigravity/antigravity-cli@` のバージョンだけを出す。`echo "$AGY_CLI_DISABLE_AUTO_UPDATE"` が `true` を出す。ssh のセッション（Herdr App の端末か `ssh <セル>`）でも同じ。`stat -c %U:%a ~/.gemini ~/.config/antigravity` が `andon:` で始まり、`~/.config/antigravity` は `700`。`grep -E ' /opt/andon-home/(\.gemini|\.config/antigravity) ' /proc/self/mountinfo` が 2 行出す。
  - ホストで: `docker volume ls` に、セルの project の名前の `gemini` と `antigravity` の volume が在る。
  - `agy` を打ってサインインし、`ls ~/.gemini/antigravity-cli/antigravity-oauth-token` が在ることを見てから、もう一度作り直す。作り直したあとも同じファイルが在り、`agy models` がサインインの画面を出さずに一覧を出す。
- **core が端末に渡す環境を見る（`bt-core-env`）。** 台本は image に焼くので、`image/apply-main.sh` では変わらず、作り直して初めて効く。検証の担当は動かせない。報告の `acceptance[]` に `manual` と書き、オーナーが見る次の証拠を `evidence` に書く。
  - 作り直したあと、セルのシェルで次を打つ。core に使い捨ての端末を 1 つ起動させ、その端末の環境を一時のファイルに書かせて、4 つの変数が行頭に在り、PATH で aqua の置き場が `/usr/bin` より前に在るかを読む。続けて、呼び手の値を渡したログインのシェルが、その値を残すかを読む。読むのはこの回に起動した端末の環境だけで、前の回の記録や repo の checkout は読まない。`ok   bt-core-env` の行が出て 0 で終われば動いた。`FAIL bt-core-env` の行が出たら、その変数を写して FAIL と書く。`未確認 bt-core-env` の行が出たら（端末を起動できない・環境を書けなかった）、動いたとは書かずに未確認と書く。
  ```bash
  ( set -o pipefail
  f=$(mktemp -p "${TMPDIR:-/tmp}" core-env.XXXXXX) || { echo "未確認 bt-core-env: 一時のファイルを作れない"; exit 1; }
  a=$(hc run --json --bg --no-notify -- sh -c 'env >"$0"' "$f" | jq -er '.address') || { echo "未確認 bt-core-env: hc run で端末を起動できない"; exit 1; }
  hc wait "$a" --json >/dev/null 2>&1; hc kill "$a" >/dev/null 2>&1; hc rm "$a" >/dev/null 2>&1
  [ -s "$f" ] || { echo "未確認 bt-core-env: 端末の環境を読めない"; exit 1; }
  n=0
  for k in CLAUDE_CONFIG_DIR AQUA_GLOBAL_CONFIG PLAYWRIGHT_BROWSERS_PATH TZ; do grep -q "^$k=" "$f" || { echo "FAIL bt-core-env: $k が端末の環境に無い"; n=1; }; done
  case ":$(sed -n 's/^PATH=//p' "$f"):" in *:/opt/andon-home/.local/share/aquaproj-aqua/bin:/usr/bin:* | *:/opt/andon-home/.local/share/aquaproj-aqua/bin:*:/usr/bin:*) ;; *) echo "FAIL bt-core-env: 端末の PATH で aqua の置き場が /usr/bin より前に無い"; n=1 ;; esac
  o=$(env CLAUDE_CONFIG_DIR=/andon-probe bash -lc 'printf %s "$CLAUDE_CONFIG_DIR"') || { echo "未確認 bt-core-env: ログインのシェルを起動できない"; exit 1; }
  [ "$o" = /andon-probe ] || { echo "FAIL bt-core-env: ログインのシェルが呼び手の CLAUDE_CONFIG_DIR を上書きした（$o）"; n=1; }
  [ "$n" = 1 ] || echo "ok   bt-core-env"
  exit "$n" )
  ```
- **Files パネルを見る（`bt-files-plus`）。** オーナーの手元の Herdr App の画面なので、検証の担当は動かせない。`package/host/files-plus/` を変えたときに、オーナーが見る。報告の `acceptance[]` に `manual` と書き、見る場所（Herdr App の Files パネル）と、見たものを段ごとに `evidence` に書く。
  - 先に、手元の mod を置く。前に `host-install` を打ったセルなら `bin/bootstrap rebuild` が続けて置くので、その出力を読む。そうでなければ `bt-host-install` の手順で `bin/bootstrap host-install` を打つ。出力に files-plus の置き先の `!` の行（`herdr-app check で落ちたので、入れ替える前のものに戻した` か `置けなかった`）があれば、その行を写して FAIL と書く。出力の `App の置き場:` の行のパスを控える。
  - 置いた mod が今の中身かを、行の有無でなく中身で見る。ホストで `c=$(grep -c 'herdr.repoStatus.v2' "<App の置き場>/mods/files-plus/main.js"); echo "終了コード $? 数 $c"` を打つ。`終了コード 0` なら今の中身である。`終了コード 1` なら置いた mod は前のもの（image が変更より古い）なので、下の段を全部未確認と書く。`終了コード 2` はファイルを読めなかったので、未確認と書く。今の中身なら App を開き直す。
  - 大きな repo（セルの repo など、数千のファイルのある repo）のフォルダの端末にフォーカスし、Files パネルを開く。木が出なければ FAIL と書く。パネルに「This view could not be re-rendered」か、木の代わりに誤りの文が出たときも FAIL と書く。続けて、その端末で `mkdir -p files-plus-check/a && : >files-plus-check/a/b.txt` を打ち、10 秒待ってから木の `files-plus-check` と `a` を開く。`b.txt` の横に印 `A` が出れば動いた（追跡していないフォルダの中のファイルにも印が付く）。出なければ FAIL と書く。見たら `rm -r files-plus-check` で消す。
  - ウィンドウが裏にある間に git を走らせないことは（パネルを開いたときとフォルダを替えたときの 1 回は Herdr の Files と同じく走る）、App の CPU でなくセルの中で見る（セルの端末の git は、App のプロセスでなくセルの中で走る）。セルの端末で次を打つ。`ps` が 0 以外で終わるか、出力にこのシェルが無いときは `未確認` の行を出して 1 で終わる。0 で終われば、60 秒の間に見えた Files の `git status` の数を出す。
  ```bash
  n=0; seen=' '; ok=1; f=$(mktemp); for i in $(seq 300); do me=0; ps -eo pid=,args= >"$f"; rc=$?; [ "$rc" = 0 ] || { ok=0; echo "未確認: ps が終了コード $rc で終わった"; break; }; while read -r p a; do [ "$p" = "$$" ] && me=1; case "$a" in *'git --no-optional-locks'*' status --porcelain=v1'*) case "$seen" in *" $p "*) ;; *) seen="$seen$p "; n=$((n+1)) ;; esac ;; esac; done <"$f"; [ "$me" = 1 ] || { ok=0; echo "未確認: ps の出力にこのシェルが無い"; break; }; sleep 0.2; done; rm -f "$f"; [ "$ok" = 1 ] && echo "git status: $n"
  ```
  まず App のウィンドウを前に出し、Files パネルを開いたまま打つ。`git status: 0` なら、この数え方では Files の走査が見えないので、次の段も未確認と書く。1 以上なら、次に App のウィンドウを裏にして（ほかの窓を前に出して）からもう一度打つ。裏にしている間は、App の中でフォーカスやフォルダを替えない。裏で打った回が `git status: 0` なら動いた。1 以上なら FAIL と書く。
  - 別のマシンが Windows のスペースがあれば、そこの端末で Files パネルを開き、木が出れば動いた。そのようなマシンが無ければ未確認と書く。
  - 木の中の `png`・`.mmd`・`.md`・`.html` のファイルを 1 つずつ押し、絵・図・整形された Markdown・「Open in browser」のボタンのある HTML の文が出れば、プレビューは残っている。どれかが「Binary file · no text preview」かソースのままなら FAIL と書く。そのようなファイルが木に無い種類は未確認と書く。
  - 埋め込みの形（`bare`）は、レイアウト `andon` では使わないので、写しで見る。ホストの `<App の置き場>/layouts/andon.json` を同じフォルダの `andon-bare.json` に写し、写しの `"id": "files"` の block の `content` を `{ "mod": "files-plus", "props": { "bare": true } }` に替える（レイアウトの名前はファイルの名前）。App でレイアウトを `andon-bare` に替え、Files パネルに枠と角の丸みが無く、見出しが低く（`Files` の字が太字でなく）、`.md` を開くと見出しに Source のボタンが出れば動いた。パネルが出ないか、枠が残れば FAIL と書く。App が写しのレイアウトを出さないか読めないと言うときは未確認と書く。見たらレイアウトを `andon` に戻し、写しを消す。

- **Codex の利用の統計を読む（`bt-codex-analytics`）。** 当てる前に `cp ~/.codex/config.toml "${TMPDIR:-/tmp}/codex-before.toml"` で写しを取る。当てたあとに `python3 -c 'import sys,tomllib;print(tomllib.load(open(sys.argv[1],"rb")).get("analytics"))' ~/.codex/config.toml` が `{'enabled': False}`（表にほかのキーがあればそれも）を出し、写しの top-level のキーと表（`approval_policy`・`projects` など）が当てたあとにも全部あれば動いた。検証の担当は当てる前にいないので、写しが無ければキーが残ったかは未確認と書く。2 回目に書き換えないことは、`andon boot` を手で打たずに読む。`image/apply-main.sh apply` は当てるたびに boot を打ち直し、boot が rc 0 で終わった回だけ `/opt/andon/applied.json` の最上位に `switched_at`（boot を打つ直前の時刻）を書く。`t=$(jq -er '.switched_at | select(type == "string" and . != "")' /opt/andon/applied.json) && s=$(date -d "$t" +%s) && m=$(stat -c %Y ~/.codex/config.toml) && [ "$m" -lt "$s" ]` が終了コード 0 なら、その回に打ち直した boot は書き換えていない（時刻は秒で比べる。`stat -c %y` の現地時刻と `switched_at` の UTC を字面で比べない）。0 以外で終わったら、2 回目に書き換えないことは未確認と書く。`switched_at` が無い回（boot が走らなかったか rc 0 以外で終わった・dispatcher を残した）と、boot のあとにほかの書き手（`andon issue start`・Codex）が書いた回は、見分けられないので動いたと読まない。当てる前に `analytics` が `true` だったなら、`~/.codex/config.toml.bak` に元の中身が残ることも見る。boot はプロファイルの `resume:` の行を `<name>-resume.md` の `command:` に分けて書く（`internal/boot/boot.go` の `SplitResume`）ので、4 つのプロファイルの frontmatter の `command:` の行だけを読んで見る。ファイル全体を grep すると、`command:` から設定が抜けて本文や別のキーに同じ文字列が残っても数が合う。`for p in codex codex-resume codex-review codex-review-resume; do f=~/.config/herdr-core/templates/$p.md; c=$(awk 'NR==1{if($0!="---")exit 1;next} /^---$/{exit} /^command: /{print}' "$f") && v=$(grep -oE -- '(^| )(-c|--config)[ =]analytics\.enabled=[^ ]*' <<<"$c" | tail -n1) && [[ "$v" =~ analytics\.enabled=false$ ]] && echo "ok $p" || echo "無い $p"; done` が 4 行とも `ok` を出せば動いた（最後に渡した `analytics.enabled` の値が `false` か）。`無い` の行が 1 つでもあれば FAIL と書く。
- **agy の設定を読む（`bt-agy`）。** 当てたあとに次を打つ。`jq -r '.permissions.deny[]' ~/.gemini/antigravity-cli/settings.json | sort` に、`jq -r '.permissions.deny[]' /opt/andon/agy-settings.json | sort` の行が全部あり（`comm -13` が何も出さない）、`jq -r '.trustedWorkspaces[]' ~/.gemini/antigravity-cli/settings.json` に `/workspace` の実体のパス（`readlink -f /workspace`）があり、`cmp ~/.gemini/AGENTS.md ~/.codex/AGENTS.md` が何も出さなければ動いた。当てたあとの boot の出力（`image/apply-main.sh apply` の出力か、`andon boot` を打ち直した出力）に「agy-review.md の command:」「agy-review.md の resume:」の行が無ければ、配った template の起動行は決めた形である（合わない行で 1 行出すことは、セルの template を壊さないと作れないので `go test ./internal/boot/` の結果を写す）。当てる前の設定に自分で足したキー（`theme` など）があったなら、当てたあとも残ることを見る。boot の出力（`andon boot` を打ち直したときの行）に「agy の AGENTS.md … 上限 24000 バイトを超える」の 1 行が出たときは、`wc -c ~/.gemini/AGENTS.md` が 24000 を超えていることを確かめ、FAIL にしない（agy は上限を超えた分を読まないが、書くのは決めた振る舞い）。

## 変えたら動かすパス

- `internal/boot/`
- `internal/agy/agy.go`
- `internal/dispatcher/herdrcore.go`
- `internal/dispatcher/dispatcher.go`
- `package/agy-settings.json`
- `internal/tray/serve.go`
- `internal/tray/cmd.go`
- `internal/tray/deploy.go`
- `package/settings.json`
- `package/codex.rules`
- `package/templates/`
- `package/environment.md`
- `package/writing.md`
- `package/skills/`
- `package/gh-skills.txt`
- `image/apply-main.sh`
- `init/.dockerignore`
- `init/.gitignore`
- `init/AGENTS.local.md`
- `init/Dockerfile.tmpl`
- `init/andon.toml.tmpl`
- `init/files/`
- `init/gate.local.json`
- `init/local/`
- `init/projects/`
- `init/wiki/`
- `init/bin/bootstrap`
- `package/host/bootstrap`
- `package/compose.yaml`
- `image/profile.d/`

## 既に見ている検査

- `tests/andon-boot.sh`（偽の HOME・偽のパッケージで2回打ち、2回目で何も変わらないこと）
- `tests/apply-main.sh`（当てて、焼いた andon の help・version を打つ）
- `go test ./internal/boot/ ./internal/dispatcher/`（`bt-herdr-core`。偽の herdr-core で、実ファイルを写すこと・`--version` が通らないものを置かないこと・symlink では写さないこと・写しと種の新しいほうへ繋ぐ 5 つの場合・写しを消さないこと）
- `go test ./internal/boot/ ./internal/agy/`（`bt-agy`。agy の設定に deny と根を足し、ほかのキーを残し、2 回目は書かない。読めない設定は書き換えない。`~/.gemini/AGENTS.md` の上限の行。合わない agy-review の template の行）
- `bash tests/package.sh`（`bt-agy`。`package/agy-settings.json` の deny が Claude Code の断る頭と同じ組）
- `tests/sshd-env.sh`（`bt-core-env`。偽の PID 1 の環境から、ログインのシェルが戻す変数と戻さない変数・値の中の空白や `$`・読めない元・bash でないシェル。image が台本を `/etc/profile.d/` に置くこと）
- `go test ./internal/boot/`（ローカルの tray の段は、偽のパッケージと控えで、名前を付けること・付けそこねを出すこと・起動しない場合）
- `go test ./internal/tray/`（serve の控えの書き方と読み方・`andon tray status` の出し方）
- tray の CI の job の e2e（セルの側。偽のセルで boot を打ち、ローカルの tray が起動し、files サーバが無いこと）
- `tests/andon-init.sh`（`bt-entry`。偽の docker で、入口が本体を取り出す順・焼く回数・名指しの本体・入口の控え）
- `tests/andon-init.sh`（`bt-rebuild-host-install`。偽の image と偽の HOME と偽の docker で、控えのあるセルの `rebuild` が作り直したあとに `host-install` を打つこと・`--dry-run` の打つものの終わりに出ること・控えの無いセルでは `.andon/` に写しを置いても打たないこと・WSL の偽のマシンで止まっても 0 で終わること）
- `tests/andon-init.sh`（`bt-host-install`。偽の image と偽の HOME で、置いたままの部品の入れ替えと退避・手が入った部品と写しの無い部品を残すこと・`--replace`・別のセルの古い package で戻さないこと・偽の `herdr-app` で落ちた mod を戻すこと・置き場の控え・結果の写し・偽の docker で image から取り出すこと）
- `tests/image.sh`（`bt-entry`。docker のある CI で、薄い入口から起動し、分ける前の入口の `docker compose` が止まって置き換えの 1 行を出す）

## 落とし穴

- `bt-tray` は今動いている serve を読む。当てたあとにオーナーが手で止めて起動し直したなら、起動の時刻は当てた時刻より後でも、boot が起動したとは限らない。
- 検証の担当は serve を止めない。止めると、報告の送りが `files/` へ倒れる。

- `bt-entry` の本体は、`image/apply-main.sh` では変わらない。入口が取り出すのはセルの image の本体なので、当てたあとの `/opt/andon/host/bootstrap` と比べない。

- `image/apply-main.sh` は、PATH に `go` が無いときだけ、`mise which go` の前に `mise install` を打つ。セルの PATH に mise の shims の go がある間は、この分岐は当てても走らず、`bt-ran` の ok はこの分岐を通った証拠にならない。この分岐は `tests/apply-main.sh` の場面 14 が見る。

- boot は中身が変わらなければ控え（`boot.json`）を書き直さない。控えの時刻は、boot が走ったかの証拠にならない。
- 検証の担当は `andon boot` を打たない。dispatcher を起動し直し、動いている見回りを止める。
- オーナーが手で直したファイルは `bt-generated` で「控えと違う」と出る。壊れか手直しかを、そのファイルの中身と `git log` で書き分ける。
- `package/gh-skills.txt` の外の skill は、boot が `gh` のログインがあるときだけ入れる。`bt-skills` が見るのは `/opt/andon/skills` の symlink だけで、この一覧の skill は見ない。一覧を変えたときは、`~/.agents/skills` に入ったかを `ls` で別に読む。
