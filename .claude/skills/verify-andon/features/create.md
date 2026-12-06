# プロジェクトを立てる

オーナーがセルの repo で `andon project create <slug>` を打つと、`projects/<slug>/` に kanban・`project.json` の下書き（委譲は無し）・`AGENTS.md` の雛形を作り、repo の clone が無ければ `ghq get` で足す。作ったあと、dispatcher の置き場が kanban の数に合わなければ起動し直す。役の端末では打てず、在る slug と、ほかのプロジェクトと同じ接頭字には何も変えずに断る。

## 細かい機能

- `cr-role-refuse` 役の端末（`hc` のラベル `role=` か `issue=`）では断り、`projects/<slug>` を作らない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/create/create.go`、`internal/spawn/spawn.go`
- `cr-create` オーナーの端末で、kanban・`project.json` の下書き（接頭字・repos・main の CI の信号の行。委譲は無し）・`AGENTS.md` ができ、作った kanban に接頭字の番号の課題を足せる。dispatcher が無ければ `hc run` で起動しようとする。見る道: 検証の担当だけ。
  - 見るファイル: `internal/create/create.go`、`internal/dispatcher/terminal.go`、`internal/spawn/term.go`、`internal/delegate/project.go`、`schema/project.schema.json`
- `cr-not-andon` 名前が andon でない写し（go test のバイナリを真似る）で `andon project create` を打つと、kanban は作るが dispatcher を `hc run` で起動せず、起動しない理由を1行出す。同じ写しで `andon dispatcher run --once` を打つと、見回らずに終了コード 1 と理由の1行を返す。同じ写しで担当の Stop フック（`andon issue stop-check`）を打つと、dispatcher の端末を確かめずに理由を1行出す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/create/create.go`、`internal/dispatcher/terminal.go`、`internal/dispatcher/dispatcher.go`、`internal/dispatcher/drain.go`
  - 照らす条件 1: `internal/dispatcher/terminal.go` の `ensureTerm`。渡された実行ファイルの名前が andon でなければ hc を打たない
  - 照らす条件 2: `internal/dispatcher/dispatcher.go` の `Main`。自分の名前が andon でなければ見回らない
  - 照らす条件 3: `internal/dispatcher/drain.go` の `EnsureFromHook`。起動しない理由をフックの頭をつけて1行出す
- `cr-list` `andon project list` が、kanban のあるプロジェクトの slug を1行ずつ出す。読むだけ。見る道: 検証の担当だけ。
  - 見るファイル: `internal/open/open.go`
- `cr-exists-refuse` 在る slug は断り、`projects/<slug>` の中身を変えない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/create/create.go`
- `cr-prefix-refuse` セルのほかのプロジェクトと同じ接頭字は、相手の slug と `--prefix` を出して終了コード 1 で断り、`projects/<slug>` を作らず、repo も取りに行かない（ADR-0069 決めたこと 3）。端末でなく既定の接頭字が重なっても断る。相手は `project.json` だけのプロジェクトも含み、`prefix` の行の無い `config.yaml` は `W` と読む。読めない相手のファイルがあれば、その名前を出して断る。ほかの `andon project create` が確かめから書き終えるまでの鍵を持つ間は、1行知らせて、作らずに待ち、鍵が外れたら確かめ直して、鍵を持ったまま作る。`--help` は同じ接頭字なら止まると言う。`andon help --all` の `project create` の行は接頭字が重なれば断ると言う。見る道: 検証の担当だけ。
  - 見るファイル: `internal/create/create.go`、`internal/cli/leaves.go`
  - 照らす条件 1: `internal/create/create.go` の `Main`。`--prefix` で渡した接頭字が重なれば、終了コード 1 で何も作らずに止める
  - 照らす条件 2: `internal/create/create.go` の `errTaken`。断りの行に、相手の slug と `--prefix` を出す
  - 照らす条件 3: `internal/create/create.go` の `Main`。重なりの確かめは `ghq get` より前に済ませる
  - 照らす条件 4: `internal/create/create.go` の `Main`。端末でなく既定の接頭字が重なっても断り、既定を替えない
  - 照らす条件 5: `internal/create/create.go` の `readTaken`。`project.json` の `project.prefix` を相手にする
  - 照らす条件 6: `internal/create/create.go` の `readTaken`。`prefix` の行の無い `config.yaml` は `W` と読む
  - 照らす条件 7: `internal/create/create.go` の `readTaken`。読めない相手のファイルがあれば、その名前を出して断る
  - 照らす条件 8: 地図の「`--help` は同じ接頭字なら止まると言う」。葉の使い方に出る
  - 照らす条件 9: 地図の「`andon help --all` の `project create` の行は接頭字が重なれば断ると言う」。葉の一覧に出る
  - 照らす条件 10: `internal/create/create.go` の `lockCreate`。ほかの `andon project create` が鍵を持つ間は、鍵の前で待つ（待ちの行を 10 回見る間に、終わらず鍵の前を離れない）
  - 照らす条件 11: `internal/create/create.go` の `Main`。鍵を待つ間は `projects/<slug>` を作らない
  - 照らす条件 12: `internal/create/create.go` の `Main`。鍵が外れたら、終了コード 0 で作る
  - 照らす条件 13: `internal/create/create.go` の `lockCreate`。鍵が外れる前に、待つことを1行知らせる
  - 照らす条件 14: `internal/create/create.go` の `Main`。鍵を取ったまま作る（`ghq get` の間と、`kanban init` が `config.yaml` を書き終えるまで鍵を持つ）
  - 照らす条件 15: `internal/create/create.go` の `Main`。鍵が外れたら確かめ直し、待つ間にできた同じ接頭字の相手と重ねずに断る
- `cr-ask` 端末で引数を省くと、slug・repos・接頭字・タイトルを既定値つきで1つずつ聞く。ほかのプロジェクトと重なる接頭字の答えは受けずに聞き直し、重なる既定は示さない。見る道: オーナーが見る。
  - 見るファイル: `internal/spawn/tty_linux.go`

## 辿り着き方（利用者から）

- オーナーがセルの repo で `andon project create <slug> --repo <host>/<owner>/<repo> [--prefix X] [--title <タイトル>]` を打つ。引数を省けば端末で聞かれる。
- 作ったあと、オーナーが `project.json` と `AGENTS.md` を見て commit し、`andon open <slug>` で Chief of Staff を開く。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh create <検証する commit>` を打つ。一時のセルの repo（`ANDON_WORKSPACE`）と一時の clone の根（`GHQ_ROOT`。repo の clone を先に置く）で、端末でなく（標準入力を `/dev/null` にして）打つ。`hc` は偽物で、偽の `hc get dispatcher` は終わった端末を返す。
- **役の端末で断られる。** `cr-role-refuse` の行に `andon project create` の終了コード 1 と「この端末（role=chief-of-staff）では打てない」が出る。`ok   cr-role-refuse` が見えれば動いた。
- **立てる。** `cr-create` の行に作ったファイルの一覧と `project.json` が出る。そのあとに `kanban add` が返した `VC-0001` と、偽の `hc` に届いた `hc run --bg … --name dispatcher … dispatcher run` が出る。`ok   cr-create` が3行見えれば動いた。
- **一覧を読む。** `cr-list` の行に、立てたプロジェクトの slug の1行が出る。`ok   cr-list` が見えれば動いた。
- **在る slug で断られる。** `cr-exists-refuse` の行に「projects/<slug> が既にある」が出る。`ok   cr-exists-refuse` が見えれば動いた。
- **同じ接頭字で断られる。** `cr-prefix-refuse` の行に、立てたプロジェクトと同じ接頭字 `VC` を別の slug で打った終了コード 1 と「projects/<slug> が使っている」「--prefix」が出る。続けて、既定の接頭字が `VC` になる slug・`project.json` だけの相手・`prefix` の行の無い kanban・壊れた `config.yaml` の相手で断られる。鍵を持たれている間に打つと待ってから作り、待つ間に同じ接頭字の相手ができれば鍵が外れてから断る。`--help` と `andon help --all` が重なれば断ると言う。`ok   cr-prefix-refuse` が9行見えれば動いた。
- **聞かれる（`cr-ask`）。** オーナーが次にプロジェクトを立てるとき、端末で引数を省いて打ち、聞かれる順と既定値を見る。ほかのプロジェクトと同じ接頭字を答えると、理由を1行出して聞き直されることも見る。報告の `acceptance[]` に `manual` と書き、見る場所（オーナーの端末）を `evidence` に書く。
- **片付く。** 最後に `ok   片付けた` が出る。

## 変えたら動かすパス

- `internal/create/`
- `internal/dispatcher/terminal.go`
- `internal/dispatcher/dispatcher.go`
- `internal/dispatcher/drain.go`
- `internal/spawn/`
- `internal/delegate/`
- `schema/project.schema.json`
- `internal/open/`
- `internal/cli/leaves.go`

## 既に見ている検査

- `tests/andon-create.sh`（偽の ghq と hc で、作る中身・commit しないこと・在る slug と役の端末で断ること・端末でなければ聞かないことを見る）
- `go test ./internal/create/`（聞く道の中身と、接頭字の重なり。相手の `project.json`・`prefix` の行の無い `config.yaml`・壊れたファイル・端末での聞き直し）
- `go test ./internal/open/`（`andon project list` の出力と、slug を省いた `andon open` が今いるプロジェクトを開くこと）と `tests/andon-chief-of-staff.sh`（その Chief of Staff の起動）

## 落とし穴

- `andon project create` をセルの本物の repo で打つと、`projects/<slug>/` を作り、本物の dispatcher を起動し直す。検証の担当は `drive.sh create` の切り離した道だけで打つ。
- repo の clone が一時の `GHQ_ROOT` に無いと `ghq get` がネットワークへ出る。`journeys/create.sh` は clone を先に置く。clone の判定（git の作業ツリーの一番上か）が変わると `cr-create` が `ghq get` で落ちる。そのときは置き方を直す。
- `internal/open/` の slug を省いた `andon open` は Chief of Staff を起動するので、この道では打たない。`cr-list` が通るのは `andon project list` だけ。
- 一時のセルの repo は git の repo でない。`project.json` を commit する手と、`andon delegation show` が HEAD の `project.json` を読む道は見ない。
