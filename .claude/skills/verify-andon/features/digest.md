# ダイジェスト

ダイジェストの担当が、期間の記録を集め（`andon digest collect`）、要旨とテーマの文を照らして1枚の HTML とメッセージに組み立て（`andon digest build`）、files/ と送り先へ出す（`andon digest send`）道。送り先はオーナーが `project.json` の `digest` に書いたチャンネルだけで、無ければ files/ だけに出す。

## 細かい機能

- `dg-collect` 期間の記録が `library/digest/input.json` に集まり、期間に片付いた課題が入る。`andon digest collect --help` は `--project` の行を持ち、どこで打つかを言わない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/collect.go`、`internal/ledger/issuefile.go`、`internal/digest/decided.go`、`internal/digest/digest.go`、`internal/redact/redact.go`、`internal/ledger/cron.go`、`internal/ledger/config.go`、`internal/measure/measure.go`、`internal/waiting/waiting.go`、`schema/digest-input.schema.json`
- `dg-symlink` `issue.yaml` が kanban の外を指す symlink の課題は、`andon digest collect` が中身を読まず、`input.json` の飛ばした記録（`skipped`）にその `issue.yaml` を名指して数えない。外のファイルのタイトルは `input.json` に入らない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/collect.go`、`internal/ledger/issuefile.go`、`internal/ledger/issuefile_linux.go`
  - 照らす条件 1: `internal/digest/collect.go` の `readTasks`。`issue.yaml` を `ledger.ReadIssueFile` で読み、symlink なら飛ばした記録に出して数えない
- `dg-deep` kanban の CLI と同じく、alias なしで 32 段より深い `issue.yaml` の片付いた課題は、`andon digest collect` が読まず、`input.json` の `issues` に入れず、飛ばした記録（`skipped`）にその `issue.yaml` を名指す。32 段より深い `questions.yaml` の範囲の問いの答えも、`input.json` に入れず、飛ばした記録にその `questions.yaml` を名指す。`kanban lint` が読めないと言う 32 段より深いルーチンの定義と、alias を開くと 64 KiB を超えて膨らむルーチンの定義も、タイトルを `input.json` に入れず、飛ばした記録にそのルーチンの定義を名指す。32 段より深い `config.yaml` は、`kanban list` と同じに `andon digest collect` も読めないと言って止まる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/ledger/yamlcap.go`、`internal/digest/collect.go`、`internal/digest/decided.go`、`internal/ledger/config.go`
  - 照らす条件 1: `internal/digest/collect.go` の `readTasks`。上限より深い `issue.yaml` の課題は、飛ばした記録に出して数えない
  - 照らす条件 2: `internal/digest/decided.go` の `scopeReplies`。上限より深い `questions.yaml` の問いの答えは、飛ばした記録に出して入れない
  - 照らす条件 3: `internal/digest/collect.go` の `next`。上限より深いか、alias で上限を超えて膨らむルーチンの定義は、飛ばした記録に出してタイトルを入れない
  - 照らす条件 4: `internal/ledger/config.go` の `ReadConfig`。上限より深い `config.yaml` は読めないものにする
- `dg-redact` 片付いた課題のタイトルの2行目に置いた、改行の直後のトークンと、入れ子の JSON の引用符つきの値（`api_key` を持つ JSON を文字列として持つ JSON）が、`input.json` で `[REDACTED:github]`・`[REDACTED:assignment]` に伏せられる。伏せた印を元の形に書き戻した `input.json` から組み立てても、`digest.html` と `message.txt` に2つの形が残らない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/redact/redact.go`、`internal/digest/collect.go`、`internal/digest/build.go`
  - 照らす条件 1: `internal/redact/redact.go` の `Strings`。文字列を JSON に書き直す前の形で伏せるので、改行の直後のトークンを伏せる
  - 照らす条件 2: `internal/redact/redact.go` の `Strings`。文字列を JSON に書き直す前の形で伏せるので、入れ子の JSON の引用符つきの値を伏せる
  - 照らす条件 3: `internal/digest/build.go` の `compose`。組み立てる前に、読んだ入力の文字列をもう一度伏せる
- `dg-build-refuse` 入力に無い課題を指す文は理由1行で断り、何も書かない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/build.go`
- `dg-build` 照らした文から `digest.json`・図を持つ `digest.html`・`message.txt` が書かれる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/build.go`、`internal/digest/render.go`、`internal/digest/digest.html.tmpl`、`schema/digest.schema.json`
- `dg-later` 冒頭の「オーナーが呼ばれている」の数と琥珀は呼んでいるオーナー待ちだけで、節 2 は「呼んでいるもの」と「置いてあるもの」に分かれ、置いてある行に置いた理由が出る。`message.txt` は呼んでいるものと置いてあるものの 2 つの数を書く。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/build.go`、`internal/digest/render.go`、`internal/digest/digest.html.tmpl`、`internal/digest/collect.go`、`internal/digest/digest.go`、`internal/waiting/waiting.go`
- `dg-reserved` オーナーがマージを予約した PR（dispatcher が予約の控えを置いた `review` の課題）は、冒頭の「オーナーが呼ばれている」の数と琥珀に入らず、節 2 の「予約済み」の見出しの下にだけ描かれ、呼んでいるものにも置いてあるものにも入らない。`message.txt` は「予約済み: N 件」の行を書き、その課題を並べない（ADR-0068 決めたこと 13 の 2026-12-05 の追記）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/render.go`、`internal/digest/build.go`、`internal/digest/digest.html.tmpl`、`internal/waiting/waiting.go`
  - 照らす条件 1: `internal/digest/render.go` の `waiting`。予約済みの行を節 2 の予約済みの見出しの下に描き、呼んでいるものにも置いてあるものにも入れない
  - 照らす条件 2: `internal/digest/build.go` の `Message`。短い文に予約済みの数の行を書き、予約済みの行を並べない
- `dg-send` 送り先の無い `project.json` で、ローカルの tray に届かなければ、`digest.html` を files/ にそのまま出し、置いたパスを返し、`sent.json` の送り先は `path` を持つ files だけ。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/send.go`、`internal/publish/publish.go`、`internal/tray/tray.go`、`internal/tray/html.go`、`schema/digest-sent.schema.json`
- `dg-tray` 切り離した置き場で当てたパッケージのローカルの tray（`andon tray serve`）を起動し、送りを入れて打ち直すと、files/ に倒れた files の行がローカルの tray の URL に置き直る。`andon file publish` は tray の URL を返して files/ に写さず、`andon tray status` が上がった 2 枚を数える。`dg-tray-old` のあと、形式から拡張子が決まらない csv（`application/octet-stream` で上がる）を `andon file publish` で出すと、報告の面のダウンロード名に `.csv` が付く。アップロードの口を直に打つと、元のファイル名（`X-Tray-Filename`）を送らない前のバージョンのセルの同じ中身の出し直しは付いた拡張子を残し、元のファイル名を替えた同じ中身の出し直しは拡張子を替える。R2 から消した中身は、送らない同じ中身の出し直しが D1 の元のファイル名で置き直し、送らない新しい中身は拡張子を持たない。読めない元のファイル名は 400 で断る。形式から拡張子が決まる中身（`application/json`）は、元のファイル名の拡張子（`.geojson`）でなく形式の拡張子（`.json`）を足す。制御文字を含む名前のファイルは、元のファイル名を送らずに出す。パッケージに tray が無ければ note で未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/send.go`、`internal/publish/publish.go`、`internal/tray/tray.go`、`internal/tray/html.go`、`tray/src/lib/upload-api.ts`、`tray/src/lib/view-face.ts`、`tray/src/lib/formats.ts`、`tray/migrations/0002_file.sql`
- `dg-tray-old` `dg-tray` のあと、同じ slug で中身を変えて `andon file publish` を打ち直すと、報告は新しいバージョンになり、一覧の面で開くと今の中身が出る。前に開いた署名付き URL では、置いてから1日に満たない前の中身がまだ読める。続けて、切り離した tray の R2（miniflare の sqlite）で前の中身の置いた時刻を 25 時間前と 23 時間前に、ほかの報告の中身を 25 時間前に書き換えて出し直すと、同じ報告の 25 時間前の中身だけが消える。パッケージに tray が無ければ note で未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/publish/publish.go`、`tray/src/lib/upload-api.ts`
- `dg-tray-remote` `dg-tray` のあと、owner の commit で `project.json` に `tray`（`https://tray-up.invalid`）を書くと、`andon tray status` がそのプロジェクトは Cloudflare の tray へ送ると出し、API キーが無いと出す。`andon file publish` は鍵が無いので Cloudflare へは何も出さず、ローカルの tray の URL を返して理由を出す。owner でない commit で `project.json` を変えると、`andon tray status` は設定を読めないと出す。パッケージに tray が無ければ note で未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/tray/tray.go`、`internal/delegate/project.go`、`schema/project.schema.json`、`internal/publish/publish.go`
- `dg-check-refuse` 送り先が無ければ、`andon digest check` は何も送らずに断る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/digest/send.go`
- `dg-slack` 送り先の Slack のチャンネルに、`digest.html` と `message.txt` の文が届く。見る道: オーナーが見る。
  - 見るファイル: `internal/digest/slack.go`
- `dg-page-title` tray の一覧の面で報告を開くと、ページの title（ブラウザのタブの名前と、ページを保存したときのファイル名）がその報告のタイトルになり、帯の戻る口で一覧へ戻ると「tray」に戻る。ローカルの tray と Cloudflare の tray の両方で同じ。見る道: オーナーが見る。
  - 見るファイル: `tray/web/src/pages/report.tsx`

## 辿り着き方（利用者から）

- ルーチンが足したダイジェストの課題を担当が受け持ち、`andon digest collect <id>`・`andon digest build <id> -`・`andon digest send <id>` を順に打つ。
- オーナーが送り先を書いたあと、`andon digest check` で送り先へ確かめのファイルを送る。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh digest <検証する commit>` を打つ。切り離した kanban に片付いた課題とダイジェストの課題を作り、送り先を書かないセルの repo（一時の git の repo）で、担当として5つの細かい機能を順に動かす。Slack へは何も送らない。
- **集める。** `dg-collect` の行に `input.json` の `since`・`until`・`issues`・`skipped` が出る。続く `dg-collect` の行に `andon digest collect --help` が出る。`ok   dg-collect` が2行見えれば動いた。
- **深い文書を読まない（`dg-deep`）。** `dg-symlink` のあと、片付いた課題の `issue.yaml` と、端末 `tc` が答えた範囲の問い（`scope`）の `questions.yaml` に、40 段の括弧の値を持つ行 `deep:` を足して集める。`dg-deep` の行に `input.json` の飛ばした記録のうち2つの課題のものが出る。`ok   dg-deep` が2行見えれば動いた。
- **伏せる。** `dg-redact` の行に、`input.json` の片付いた課題のタイトルが出る。`ok   dg-redact` が、集めたあとに2行、組み立てたあとに1行、合わせて3行見えれば動いた。
- **断られる。** `dg-build-refuse` の行に `andon digest build` の終了コード 1 と、入力に無い課題を指したという理由1行が出る。`ok   dg-build-refuse` が見えれば動いた。
- **組み立てる。** `dg-build` の行に3つのファイルのパスと `ls -l` が出る。`ok   dg-build` が見えれば動いた。
- **分けて描く。** 集める前に、Chief of Staff の端末が呼ぶ判断（`andon issue ask --new --now`）と置いておく判断（`--later`）を 1 件ずつ足してある。`dg-later` の行に節 2 の 2 つの見出しと置いた理由、`message.txt` の 2 つの数の行が出る。`ok   dg-later` が見えれば動いた。
- **予約済みを分ける。** 集める前に、`review` に入れた課題に予約の控え（`library/reserved.json`）を手で置いてある。`dg-reserved` の行に節 2 の予約済みの見出しと `message.txt` の予約済みの行が出る。見出しの下にだけその課題があれば `ok   dg-reserved` が1行、`message.txt` に「予約済み: 1 件」の行があってその課題が並ばなければもう1行見える。
- **送る。** `dg-send` の行に files/ に置いたパスと `sent.json` が出る。`sent.json` の `destinations` が `path` を持つ `files` の1件だけで、`ok   dg-send` が見えれば動いた。
- **tray へ送る。** `dg-tray` の行に切り離した tray の控え、打ち直した send の URL と `sent.json`、`andon file publish` の URL、`andon tray status` の出力が出る。`ok   dg-tray` が見えれば、当てたパッケージで tray へ送る道が動いた。`note dg-tray` なら、パッケージに tray が無い。
- **出し直す。** `dg-tray-old` の行に、出し直した `andon file publish` の出力と、前の URL と今の URL で読んだ中身が出る。続く `dg-tray-old` の行に、置いた時刻を書き換える前と、出し直したあとの R2 のキーが出る。`ok   dg-tray-old` が2行見えれば、当てたパッケージの掃除が 1 日を過ぎた同じ報告の中身だけを消し、ほかを消していない。
- **ダウンロード名の拡張子を見る。** `dg-tray-old` のあとの `dg-tray` の行に、csv を出したときの `Content-Disposition`、アップロードの口を直に打った出し直しごとの `Content-Disposition`、読めない元のファイル名の状態、形式から拡張子が決まる中身と制御文字を含む名前のファイルの `Content-Disposition` が出る。`ok   dg-tray` がもう1行見えれば、当てたパッケージが元のファイル名の拡張子をダウンロード名に足す。
- **Cloudflare の tray を選ぶ。** `dg-tray-remote` の行に、`tray` を書いたあとの `andon tray status` と `andon file publish` の出力、owner でない commit のあとの `andon tray status` の出力が出る。`ok   dg-tray-remote` が見えれば、当てたパッケージが `project.json` の `tray` を owner の commit のときだけ読む。Cloudflare へは送らない（鍵を置かず、ホスト名は引けない `.invalid`）。
- **確かめを断る。** `dg-check-refuse` の行に「送り先の設定が無いので何も送らない」が出る。`ok   dg-check-refuse` が見えれば動いた。
- **Slack を見る（`dg-slack`）。** オーナーが送り先を書いたプロジェクトで、次のダイジェストのあとにチャンネルを見る。報告の `acceptance[]` に `manual` と書き、見る場所（チャンネルとダイジェストの課題）を `evidence` に書く。
- **ページの title を見る（`dg-page-title`）。** 当てたあと、オーナーがローカルの tray の一覧の面を開き、タイトルの分かっている報告（`andon file publish --title` で出したものなど）を開いて、ブラウザのタブの名前がそのタイトルであることを見る。帯の「← 一覧」で戻り、タブの名前が「tray」に戻ることも見る。無い報告の URL（一覧の面の `/r/0`）を開くと「開けない」が出て、タブの名前が「tray」のままであることも見る。Cloudflare の tray は、オーナーが `tray/` を含むバージョンをデプロイしたあとに同じに見る。デプロイの前は Cloudflare の側を未確認と書く。報告が開けず「開けない」と出たときと、タブの名前が「tray」のままのときは、動いたと読まず、開いた報告と見えた名前を書く。報告の `acceptance[]` に `manual` と書き、見る場所（ローカルか Cloudflare の tray と、開いた報告のタイトル）と、見えたタブの名前を `evidence` に書く。
- **片付く。** 最後に `ok   片付けた` が出る。
- **当てる前にブランチの tray で回す（`dg-tray`・`dg-tray-old`・`dg-tray-remote`）。** `tray/` か tray の道を変えた担当が、PR を出す前に自分のブランチの tray で3つの細かい機能を回す手順。当てたあとの検証の課題の証拠にはしない（検証の課題は当てた本物を動かす）。変更を commit してから、下の囲みを worktree の中で丸ごと打つ。囲みは `set -euo pipefail` のサブシェルで、途中の command が失敗するとそこで止まり、`drive.sh` を打たずに 0 でない終了コードで終わる。4行目と5行目で、HEAD の `tray/` を一時の置き場に展開し、`image/Dockerfile` の段 tray と同じ順で組む。worktree の中では組まないので、前に組んだ `dist` や commit していない変更は混ざらない。6行目と7行目で、`/opt/andon` の項目を symlink で並べ、`tray` だけを組んだ tray（`dist`・`migrations`・`scripts`・`public`・`package.json`・`bun.lock`・`node_modules`）にした置き場を作る。8行目でブランチの andon を build する。9行目で、その置き場を `VERIFY_PACKAGE` に、ブランチの andon を `PATH` の先頭に置いて `drive.sh` を打つ。`<検証する commit>` はブランチの HEAD、`<名指した細かい機能>` は `dg-tray` にする。道は `VERIFY_PACKAGE` の置き場の `tray/scripts/serve.mjs` を `andon tray serve` で起動する（`ANDON_HOME` をその置き場に向ける）ので、動くのはブランチの tray である。一時の置き場は終わると消える。
  動いた証拠は4つで、全部が揃ったときだけ動いたと書く。囲みの終了コードが 0 であること、`drive.sh` の頭の `andon:` の行が一時の置き場の `bin/andon` を指すこと、`ok   dg-tray` が2行・`ok   dg-tray-old` が2行・`ok   dg-tray-remote` が1行見えること（ok の行の数は、上の「tray へ送る」「出し直す」「ダウンロード名の拡張子を見る」「Cloudflare の tray を選ぶ」の合計）、最後に `結果 dg-tray ok（名指し）` が出ることである。`andon:` の行が `/usr/local/bin/andon` を指すなら、ブランチの andon でなくセルの andon で動いたので、動いたと書かない。囲みが `drive.sh` の出力の前に止まったら、止まる直前の command の出力（`bun run build` か `go build` の誤り）を読み、直して commit してから打ち直す。

```
(
set -euo pipefail; shopt -s dotglob
w=$(git rev-parse --show-toplevel) p=$(mktemp -d); trap 'rm -rf "$p"' EXIT
mkdir -p "$p/src" "$p/pkg/tray" "$p/bin"; git -C "$w" archive HEAD tray | tar -x -C "$p/src"
cd "$p/src/tray"; bun install --frozen-lockfile --ignore-scripts; bun run build; rm -rf node_modules; bun install --frozen-lockfile --ignore-scripts --production --omit=peer
for f in /opt/andon/*; do [ "${f##*/}" = tray ] || ln -s "$f" "$p/pkg/${f##*/}"; done
for f in dist migrations scripts public package.json bun.lock node_modules; do ln -s "$p/src/tray/$f" "$p/pkg/tray/$f"; done
cd "$w"; mise exec -- go build -o "$p/bin/andon" ./cmd/andon
PATH="$p/bin:$PATH" VERIFY_PACKAGE="$p/pkg" bash .claude/skills/verify-andon/scripts/drive.sh digest <検証する commit> <名指した細かい機能>
)
```

## 変えたら動かすパス

- `internal/digest/`
- `internal/ledger/`
- `internal/publish/`
- `internal/tray/tray.go`
- `internal/tray/html.go`
- `internal/redact/`
- `internal/measure/`
- `internal/waiting/`
- `schema/digest-input.schema.json`
- `schema/digest.schema.json`
- `schema/digest-sent.schema.json`
- `internal/delegate/project.go`
- `schema/project.schema.json`
- `tray/src/lib/upload-api.ts`
- `tray/src/lib/view-face.ts`
- `tray/src/lib/formats.ts`
- `tray/migrations/0002_file.sql`
- `tray/web/src/pages/report.tsx`

## 既に見ている検査

- `go test ./internal/digest/` の `TestCollectTooDeepIsUnreadable`（深い `issue.yaml`・`questions.yaml` を飛ばした記録に出す）
- `tests/andon-digest.sh`（collect・build・send で files/ に HTML ができること、送り先の設定が無ければ送らないこと）
- `go test ./internal/digest/`（送る中身と順は `slack_test.go` が偽のサーバで見る）
- `tray/browser/screens.spec.ts`（ローカルの tray で報告を開くと title が報告のタイトルになり、一覧へ戻ると「tray」に戻ること。CI の job `tray` が回す）

## 落とし穴

- 本物の andon は Slack の API の根を差し替えられないので、Slack へ送る道は切り離して動かせない。切り離した HOME にはトークン（`~/.config/andon/digest/slack.token`）が無く、送り先を書いても送りそこねるだけで、`dg-slack` の証拠にならない。`dg-slack` はオーナーが見る。
- `andon digest check` は、送り先があれば本物のチャンネルへ確かめのファイルを送る。検証の担当は、送り先のあるプロジェクトで打たない。
- 切り離した道は、検査と同じく報告をローカルの tray へ送らない（`tests/lib/isolate.sh` が送りを切る）。`dg-send` が見るのは、tray に届かないときに `files/` へ倒れる道。tray へ送る道は `dg-tray` が、切り離した置き場に別のローカルの tray を起動して見る。セルの本物の tray（オーナーの一覧）には送らない。
- `dg-tray` の一覧の面は空いている番号で起動する（切り離したセルの repo の `.env` に `TRAY_PORT=0`）。セルの本物の tray が既定の番号を持っているため。
- `dg-tray` の URL のホスト名とポートは、セルの名前と `.env` の `PORTLESS_PORT` から決まる。URL がオーナーの手元で開けるかは見ない。
- ダイジェストの期間は前に送ったダイジェストの `sent.json` から決まる。切り離した kanban には前のダイジェストが無いので、期間は 24 時間前から今まで。
- 名前に語 tray を含む細かい機能（`dg-tray` の形）は、道（`scripts/` の下）が名前を出す形では新しく足せない。`tests/` の下に語 tray を書くと、`go test ./...` の `workflow_test.go` の `TestWorkflowTrayOnlyInTrayJob` が「tray を名指す（振り分けの道具の外）」で落ちる。そのため `tests/verify-andon.sh` の 7 に当たる場合を書けない。控え `hits_allow` に名前を足すと、「base の控えに無い名前を、控えに足した」で落ちる。足した回は、付けずに回す `tests/verify-andon.sh` と、その名前を名指す `--only` が、「当たる場合の確かめが足りない」の `<名前>: 道が名指すのに、7 に当たる場合の確かめが無い` の行で落ちる。`--shape` と、ほかの名前を名指す `--only` は当たる場合を見ないので通る。道を持たない形なら足せる。検査が当たる場合を求めるのは、名前が `scripts/` の下に語として出る細かい機能だけだからである。手本は boot の `bt-tray-deps` で、`手で読む:` の行を持ち、道は名前を出さない。
- tray を本物で動かす判定を足すときは、新しい細かい機能に分けず、`dg-tray`・`dg-tray-old`・`dg-tray-remote` の段に足す。この3つは控えに残ったまま道を変えてよい（`tests/verify-andon.sh` の 8 の `unnameable`）。ただし、その名前の段・`ok`・`fail` の行と段の `"$andon"` の呼び出しの数のどれかを base より減らすと、`--shape` でも「名前を書けない細かい機能の道で、段・ok・fail の行か段の andon の呼び出しが減った」で落ちる。足した判定は、当てたあとの検証の課題が道を回して見る。当てる前に見るなら、動かし方の「当てる前にブランチの tray で回す」で回す。
