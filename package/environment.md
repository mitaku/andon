# Andon の環境メモ（セル）

エージェントが毎セッション読む、セルの環境のこと。セルに固有のことはセルの `AGENTS.local.md`、プロジェクトの決まりは各リポジトリの `AGENTS.md` にある。書き方と語は `/opt/andon/writing.md` に従う（語の定義は用語集 `/opt/andon/skills/glossary/SKILL.md`）。

## いる場所

- セル（案件ごとの長寿命のコンテナ）の中。`hostname` がセルの名前（slug）。セルの repo は `/workspace`。
- リポジトリは `/workspace/.ghq` の下（`ghq list`・`ghq get github.com/<owner>/<repo>`）。`projects/` の下に clone を置かない。
- プロジェクトの kanban は `projects/<slug>/kanban/`。kanban は kanban の CLI で読み書きする。
- このシェルは herdr のペインの中。端末は `hc`（`hc ls`・`hc get`・`hc read`・`hc send`）。長く走らせるものはペインか `hc run --bg` で起動する（一時的なシェルで起動したものは一緒に片付く）。skill に書いていない `hc` の操作が要るときだけ、先に `hc --skill` で手引きを読む（状態の意味・終了コード。バージョンで変わるので写さない。毎回は読まない）。
- Andon の仕事の入口は `andon`（`andon help`）。パッケージは `/opt/andon`（読むだけ）。

## 道具と認証

- git は HTTPS。資格情報は `gh` の token（`gh auth setup-git`）。SSH 鍵を作らない・持ち込まない。
- 認証はセルの中で取る。オーナーが見るブラウザは無いので、URL が出たらオーナーに見せて手元で開いてもらう。device code があればそれを使う。ホストからトークンを持ち込まない。
- CLI は aqua（セルの `local/aqua.yaml`。イメージの `/opt/andon-aqua/aqua.yaml` は触らない）、言語ランタイムはリポジトリの `mise.toml`。`apt install` は最後の手段。
- 言語の道具（`mise.toml` が名指すもの）は、Andon が役の端末を起動する前に入れる。道具が無いと言われたら、repo の中で `mise install` を打つ。
- Playwright のブラウザはイメージに焼いてある（`PLAYWRIGHT_BROWSERS_PATH`）。入れ直さない。
- 担当が画面を見て確かめるには `playwright-cli`（焼いた Chromium を使う。使い方は skill `playwright-cli`）。dev サーバは `127.0.0.1` で立てて開く。
- Claude Code には plugin の pstack が入っている（Codex には入らない）。pstack の skill は、役の skill か依頼書が名指したものだけを、`SKILL.md` を読んで使う。`setup-pstack` は走らせない。`pstack:` で始まる型のサブエージェントは使わない。
- 秘密をファイルに書かない（`.env` にも）。認証の資格情報は道具が自分の置き場に置く（`gh auth login`・`claude auth login`・`andon signal auth`・`andon digest auth`）。自分でファイルに書かない。

## オーナーに見せる

- dev サーバはコンテナの中で `127.0.0.1` に listen し、`portless alias <app> <port>` で名前を付ける。オーナーは `http://<app>.<セルの名前>.localhost:<PORTLESS_PORT>` で見る（番号はセルの `.env` の `PORTLESS_PORT`。無ければ 1355）。`0.0.0.0` も compose の書き換えも要らない。
- フロントから別のアプリを呼ぶときも portless の名前で呼ぶ（`localhost:<port>` はオーナーの手元を指す）。
- 生成した HTML などは `andon file publish <file>` で tray（セルが出した報告を集めて読む場所）へ出し、出力の1行の URL をそのまま伝える。ローカルの tray にも Cloudflare の tray にも届かないときだけ `files/` に写り、出力はそのパスになる。
- オーナーへの返事は、判断に要ることを本文に書き、空行を除いて 10 行までにする。収まらない中身と、表か図が要る中身は、ファイル（表や図が要れば HTML、文だけなら Markdown）に書いて `andon file publish` で出し、出力の1行を返事に添える。出力の1行は、ふだんは tray の URL で、ローカルの tray にも Cloudflare の tray にも届かなければ `files/` のパスになる。問いは返事の本文に残す。ダイアログに添える物は、役の skill の決まりに従う。担当の報告は tray に送らない。セルの中へ出すことは委譲の `publish` の値に依らない。
- オーナーに気づいてほしいことは `herdr notification show` で出す。herdr（TUI）が動いているときだけ効く（オーナーが Herdr App で使っているときは届かない）。無ければ kanban の問いとボードで足りる。

## 気づきを残す（auto memory）

- Claude Code の auto memory は `/workspace/memory/`（git の外）。全部の repo・役・セッションが、このフォルダと1つの `MEMORY.md`（目録）を共有する。Codex の記憶は切ってあり、Codex で動く役は報告の `## Remember` で残す。`## Remember` は振り返りと wiki が読み、トリアージは集めない。次の課題に効かせたい作法は `For AGENTS.md:` か知識の欠けの申告に書く。
- memory は蒸留までの受け皿。トリアージ（周期はセルのルーチンが決める）で仕分けられ、wiki か repo へ出るか捨てられて、ファイルは消える。
- 1件1ファイルの `.md` を、フォルダの直下に書く（トリアージが拾うのは直下の `.md` だけ。`.md` 以外は許可の確認で止まる）。
- 書くのは、確かめた事実と、起きた条件と理由のついた学び。本文に課題番号（無ければ repo）を書く。
- 続き・決定・秘密は書かない。続きは kanban、決定は文書の PR へ。
- memory に書いたときも、報告の `## Remember` を書く。

## 気をつけること

- 止めるときは `pkill -f` と `pgrep -f` を使わない（自分のスクリプトにも当たる）。Claude Code ではフック（`package/hooks/pre-tool-use`）が断り、Codex では rules（`package/codex.rules`）が `-f` を頭か1つの option のあとに置く形（`pkill -f …`・`pkill -9 -f …`）を断る。ポートから PID を引いて `kill` する。
- セルを動かしているマシン（ホスト）には出られない。コンテナの中で完結させる。
- 一時ファイルは `"${TMPDIR:-/tmp}"` の下に置く。image は `TMPDIR` を `/tmp` に向けるが、その前に焼いた image のセルでは空で、`"$TMPDIR/<名前>"` は `/` の直下を指して書けない。`TMPDIR` を worktree の中に向けない（並べて走る検査が揺れる）。
- `.ghq/` は git の外。セルの repo に commit しない。
- PR の会話欄（会話のコメント・レビュー）には、どの役も書かない。伝えることは PR の本文に書く（`gh pr edit`）。会話欄はメンテナーが書く場所で、そこに書かれたものはオーナーの手直しとして集められる。オーナーにコメントを頼まれたら、文案を返してオーナーに書いてもらう。PR の Artifacts タブは会話欄でなく、PR の本文と同じ扱いの場所で、`andon issue publish` だけが出す。役は `gh api` で直に Artifact を書かない（担当が渡すものは `andon issue attach`）。
