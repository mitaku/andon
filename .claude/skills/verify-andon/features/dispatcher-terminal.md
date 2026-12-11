# dispatcher の端末

dispatcher の端末はセルに1つで、名前は `dispatcher`。常駐の `andon dispatcher run` は、起動のときに herdr-core 0.1.23 の再開の合図（OSC 7577）を端末へ書き、端末を失ったあとに herdr-core が同じ端末のまま自分を起動し直せるようにする。boot と役のフックは dispatcher の端末を確かめ、中身が引数の無いシェルに替わっていれば片付けて起動し直す。前に再開の途中のもの（引数つきのシェル・herdr-core の再開の helper）が出ていれば、始まって 30 秒を過ぎるまで片付けない。

## 細かい機能

- `dt-arm` role=dispatcher の端末で起動した常駐の `andon dispatcher run` は、自分の pid で `<andon> dispatcher run`（作業フォルダはセルの repo）の再開の合図を、環境変数 `OSC7577_TOKEN` の鍵で署名して端末に書く。`--once` の回と、ラベルが role=dispatcher でない端末の回と、鍵の無い端末・hc の端末の外の回は書かない。合図が herdr-core の受け取る長さを超えるときと、端末の無い起動では書かず、出せなかった理由を stderr に1行出して見回りを続ける。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/dispatcher.go`、`internal/dispatcher/terminal.go`、`internal/spawn/resume.go`
- `dt-resume-wait` 担当の Stop フック（`andon issue stop-check`）は、dispatcher の端末の前に引数つきのシェル（名前もシェル）か再開の helper が出ていて、そのプロセスが始まって 30 秒以内なら、端末を片付けず、行も出さない。30 秒を過ぎていれば、止まった再開として片付けて起動し直す。始まった時刻が読めなければ、確かめられなかったと1行出して触らない。シェルを直に指す shebang の台本（名前は台本の名前）と、2 語目が `__resume` でも argv の頭と名前が herdr-core でないプログラムは再開の途中と読まず、触らない。前が引数の無いシェルなら、今までどおり待たずに片付けて起動し直す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/terminal.go`、`internal/dispatcher/drain.go`、`internal/spawn/term.go`、`internal/spawn/resume.go`
- `dt-boot-wait` `andon boot` は、dispatcher の端末の前に再開の途中のものが出ていれば、始まって 30 秒を過ぎるまで読み直す。途中で前に何も出ない間があっても読み直し、`andon dispatcher run` に替われば端末に触らず、替わらなければ止まった再開として片付けて起動し直す。再開の途中のあと前に何も出ないまま期限を過ぎたときも、止まった再開として片付けて起動し直す。再開のプロセスが入れ替わって若く読まれ続けても、30 秒と前に出ているものを待つ長さの和で読み直しをやめ、触らずに理由を1行出す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/boot/start.go`、`internal/dispatcher/terminal.go`、`internal/spawn/resume.go`

## 辿り着き方（利用者から）

- `andon boot`（セルの起動のたびと、当てたあと）が dispatcher の端末を `hc run --keep … andon dispatcher run` で起動する。起動した dispatcher が合図を書く。
- セルを作り直すか herdr-core が止まると、herdr-core 0.1.23 以上のセルでは、herdr-core が同じ端末のまま `andon dispatcher run` を起動し直す。その間、boot と Chief of Staff・担当のフックが端末を確かめる。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- `script`（util-linux）が在る。dispatcher を pty の中で起動するのに使う。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh dispatcher-terminal <検証する commit>` を打つ。一時のセルの repo（`ANDON_WORKSPACE`）で、`hc` は偽物。本物の dispatcher と herdr-core には触れない。
- **合図を書く。** `dt-arm` の行に、`script` の中で起動した dispatcher の pid と、端末に書いた合図の数と、合図の本体が出る。本体の署名が本体と鍵の SHA-256 と合い、pid が dispatcher の pid で、command と作業フォルダが合えば `ok   dt-arm` が出る。`--once` の回とほかの役の端末の回で合図が 0 件なら、2 つ目の `ok   dt-arm` が出る。鍵の無い端末と hc の端末の外で、ラベルを読まず合図が 0 件なら3つ目が、セルの repo のパスが 9000 字の回と `setsid` で端末の無い起動の回で合図を書かず理由の行が出れば4つ目が出る。
- **再開の途中を待つ。** `dt-resume-wait` の行に、偽の `hc get dispatcher` の前に出ているもの（引数つきのシェル・再開の helper・無い pid の helper・shebang の台本・2 語目が `__resume` のほかのプログラム・引数の無いシェル）ごとに、担当の Stop フックの出力と、偽の `hc` に届いた呼び出しが出る。始まって間もない再開の途中・無い pid・shebang の台本で `hc keep`・`kill`・`rm`・`run` が届かず、30 秒を過ぎた再開の途中と引数の無いシェルで4つが順に届けば、`ok   dt-resume-wait` が6行出る。pid 1 が始まって 60 秒以内のセルでは、30 秒を過ぎた場合と shebang の台本とほかのプログラムを確かめず `note dt-resume-wait` が出る。
- **boot が待つ。** `dt-boot-wait` の行に、一時のパッケージ・HOME・セルの repo で `env -i` で打った `andon boot` の dispatcher の行と、かかった秒と、偽の `hc` に届いた呼び出しの数が出る。前に何も出ない間を挟んで 7 秒あとに `andon dispatcher run` に替わる場合は 7 秒以上待って片付けず、替わらない場合と、再開の途中のあと前に何も出ないままの場合は 25 秒以上待ってから4つが順に届き、再開のプロセスが 10 秒ごとに入れ替わる場合は 30 秒から 45 秒で触らずに「待ちの上限を過ぎた」の行を出せば、`ok   dt-boot-wait` が4行出る。この段は 2 分ほどかかる。

## 変えたら動かすパス

- `internal/dispatcher/terminal.go`
- `internal/dispatcher/dispatcher.go`
- `internal/dispatcher/drain.go`
- `internal/spawn/resume.go`
- `internal/spawn/term.go`
- `internal/boot/start.go`

## 既に見ている検査

- `go test ./internal/spawn/`（合図の列が herdr-core の検査の見本と同じ本体と署名になること・上限と制御文字で組まないこと・鍵が空なら書かないこと・再開の途中の argv の見分け）
- `go test ./internal/dispatcher/`（`armResume` が role=dispatcher の端末だけで書くこと・Main が鍵のあと --once でないときだけ呼ぶこと・再開の途中を 30 秒まで片付けないこと・boot の回が読み直すこと）
- `go test ./internal/boot/`（boot が再開の途中を待ち、替われば触らず、替わらなければ起動し直すこと）

## 落とし穴

- 本物の herdr-core が端末を戻すこと（同じ address で `andon dispatcher run` に戻ること）は、この道では見ない。合図を受ける herdr-core 0.1.23 以上を切り離して起動し、止めて起動し直す実測は、ADR-0082 の受け入れ条件 4 で担当が撮る。
- 偽の `hc` は `hc get <addr> --json` に `$tmp/hc/<addr>.json` を返すだけで、前に出ているものの pid は道が書いた値になる。30 秒を過ぎた場合は pid 1（セルの最初のプロセス）を使うので、作り直した直後のセルでは確かめられない。
- `dt-boot-wait` の `andon boot` は、PATH に andon と偽の `hc` だけを置くので、portless・sshd・tray・外の skill は飛ばす。boot が新しく外の command を `hc` 経由で呼ぶようになると、偽の `hc` は記録して 0 を返すだけなので、その呼び出しは見ない。
- dispatcher を pty の外で起動すると、制御端末も端末の標準出力も無いので合図を書かず、stderr に1行出して見回りを続ける。`dt-arm` は `script` の中で起動する。
