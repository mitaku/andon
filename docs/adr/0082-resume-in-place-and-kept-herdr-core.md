# ADR-0082: Chief of Staff と dispatcher の端末を、再起動のあと同じ端末のまま起き直させ、App の置いた herdr-core を作り直しで失わない（仕様・設計。2026-12-11）

- 状態: **決定（2026-12-11。オーナーが決めた）**。実装は「依頼書に切る案」のとおり別の課題（切るのは Chief of Staff）。覆すときは新しい ADR を書き、この文書の状態を「ADR-NNNN で覆された」に変える。決めたこと 1 と 2 と 5 と 8 と 9 と 12 と 14 と 17 は、オーナーが入口と出口で決めた。ほかは Chief Engineer が決めた。
- 主題: セルを作り直すか herdr-core が止まったあと、Chief of Staff だけがオーナーの `andon open` を待つ形と、App が置いた herdr-core が作り直しで image のバージョンに戻る形を直す。herdr-core 0.1.23 の再開の合図をどの役の端末に使い、今ある起動し直しの仕組みをどこまで残すかを決める。
- 語は [design.md](../design.md) §0.1。この文書は約束（[contract.md](../contract.md)）の JSON の形を変えない。§8 と §9 と §18 の文を足す。
- この文書の語: 「再開の合図」は、端末の中のプログラムが端末へ書く OSC 7577 の列を指す。herdr-core は合図に書かれた command を覚え、端末を失ったあとにその command で端末の中身を起動し直す。「その場の再開」は、herdr-core が同じ端末（同じ address とラベル）のまま、合図の command で中身を起動し直すことを指す。「受け皿」は、その場の再開が効かなかったときに端末を戻す、今ある仕組み（dispatcher の端末を確かめて起動し直す `Ensure`、`andon open`、dispatcher による担当の起動し直し）を指す。「種」は、image が焼いた herdr-core を指す。

## 決定の索引

| # | 何を決めたか | 今の正 | 守るもの | 今 |
|---|---|---|---|---|
| 1 | その場の再開を使うのは Chief of Staff と dispatcher の 2 つで、担当と Chief Engineer とレビュアーは今の起動し直しのままにする | この ADR | 検査 | 生きている |
| 2 | 今ある受け皿は消さずに残し、herdr-core が 0.1.23 より古いセルは今までどおりに動く | この ADR | 検査 | 生きている |
| 3 | 再開の合図は Andon が出し、合図を組んで端末へ書く部品を 1 か所に置く | `internal/spawn/resume.go` | 検査 | 生きている |
| 4 | dispatcher は、起動のときに自分で再開の合図を出す | `internal/dispatcher/terminal.go` | 検査 | 生きている |
| 5 | dispatcher の端末を確かめる側は、再開の途中の端末を片付けず、30 秒を過ぎても進まないものだけを片付ける。boot は 30 秒まで読み直す | `internal/dispatcher/terminal.go` | 検査 | 生きている |
| 6 | Chief of Staff の template の起動行が、頭で再開の合図を出す | `package/templates/chief-of-staff.md` | 検査 | 生きている |
| 7 | Chief of Staff の再開の command は `andon terminal resume` で、今の template の行を読んで起動する | `internal/terminal/terminal.go` | 検査 | 生きている |
| 8 | その場で戻った Chief of Staff は、前の会話の続きから始める | `internal/terminal/terminal.go` | 検査 | 生きている |
| 9 | その場で戻った Chief of Staff は、オーナーを待たずに、起動したときの手順を始める | `package/skills/chief-of-staff/playbooks/wake.md` | 検査 | 生きている |
| 10 | 再開の文は、起動の引数で渡す。dispatcher は Chief of Staff の入力欄に打たない | `internal/terminal/terminal.go` | 検査 | 生きている |
| 11 | Chief of Staff のセッションの id は、SessionStart のフックが端末のラベルに書き直す | `package/hooks/session-start` | 検査 | 生きている |
| 12 | `andon open` は Chief of Staff を `--keep` で起動し、その場で戻った端末を動いていると読む | `internal/spawn/term.go` | 検査 | 生きている |
| 13 | dispatcher は、Chief of Staff の端末が素のシェルに替わっていれば、留守と読む | `internal/dispatcher/dispatcher.go` | 検査 | 生きている |
| 14 | 作り直しのあとは、App が置いた herdr-core と種のうち、バージョンの新しいほうを使う | `internal/boot/boot.go` | 検査 | 生きている |
| 15 | App が置いた herdr-core は、boot と dispatcher が、作り直しで消えない置き場へ写す | `internal/dispatcher/herdrcore.go`・`internal/boot/boot.go` | 検査 | 生きている |
| 16 | boot は、写しが種より新しいときだけ写しへ繋ぎ、そうでなければ種へ繋ぐ。写しは消さない | `internal/boot/boot.go` | 検査 | 生きている |
| 17 | 最初のメッセージの送り直し（ラベル `first_message.sent`）は変えない | `internal/dispatcher/pickup.go` | 検査 | 生きている |
| 18 | 前の画面を残す設定（`restore_screen`）は、Andon が書かない | この ADR | 記録 | 生きている |

## 問題（オーナーの言葉で。言い直しの段落）

セルを作り直すか herdr-core が止まると、役の端末で動いていたプログラムは止まる。担当と Chief Engineer とレビュアーは、dispatcher が見回りで自動で起動し直している。Chief of Staff だけは、オーナーが `andon open` を打つまでシェルのままである。dispatcher の端末も、boot かほかの役のフックが動くまでシェルのままである。herdr-core 0.1.23 の再開の合図を使い、Chief of Staff と dispatcher が同じ端末のまま自分で戻るようにして、作り直しのあとにオーナーが打つ手を無くしたい。あわせて、App が Update HC で置いた herdr-core が、作り直しで image のバージョンに戻るのを止めたい。

オーナーは 2026-12-11 に、この言い直しに同意した。依頼の問いは 2 つあった。1 つ目は、再開の合図で `internal/dispatcher/terminal.go` と `andon open` の手当てと、ラベル `first_message.sent` の送り直しをどこまで減らせるかである。2 つ目は、App の置いた herdr-core を作り直しで失わない形をどれにするかである。

1 つ目の答えは次のとおりである。`terminal.go` のコードは減らない。その場の再開が効かないときの受け皿として要るからで、減るのは、片付けて起動し直す回数である。`andon open` も残り、オーナーが打つのは、初めて起動するときと、その場の再開が失敗したときだけになる。`first_message.sent` の送り直しは減らせない（下の事実 10）。2 つ目の答えは、決めたこと 14 から 16 である。

モデル: 調べた（規則 5 本・見つけた破れ 2 件）。

## 読んで分かった事実（2026-12-11。main `23d01131` と、Andon を開発しているセルの記録と、herdr-core 0.1.23 の source と、切り離した herdr-core 0.1.23 での実測）

### 今の戻り方

1. **自動で戻らないのは Chief of Staff だけである。** dispatcher の端末は、作り直しでは boot が、herdr-core だけが止まったときは Chief of Staff と担当のフックが、シェルに替わった端末を片付けて起動し直す（`internal/dispatcher/terminal.go` の `Ensure`）。担当と Chief Engineer とレビュアーは、dispatcher が見回りで `andon issue resume` を打ち、会話の続きから新しい端末で起動する（[ADR-0012](0012-resume-and-worktree-home.md)）。Chief of Staff は、オーナーが `andon open` を打つと、シェルに替わった端末を片付けて、新しい端末と新しい会話で起動する。
2. **担当の起動し直しは働いている。** Andon を開発しているセルの dispatcher の記録には、自動の起動し直し（`resumed`）が 43 件ある。2026-12-09 は 5 件だった。同じセルの Chief of Staff の起動の記録（kanban の `chief-of-staff/launches.jsonl`）は 12 行で、全部が `andon open` による `start` である。直近の 3 行は 12-02 と 12-08 と 12-09 だった。
3. **どの役も動いていないと、ラインは自分では戻らない。** herdr-core が端末ごと止まり、boot が走らない場合、dispatcher の端末を戻すのは役のフックだけである。フックは役のターンでしか走らないので、役が全部シェルに替わっていると、オーナーが `andon open` か `andon boot` を打つまで、dispatcher も戻らない。
4. **止まっている Chief of Staff に次のターンを始めさせるのは、Chief of Staff 自身の待ち役である。** dispatcher は Chief of Staff の入力欄に通知を打たない（[ADR-0019](0019-cos-input-box.md) 決めたこと 1）。通知は Chief of Staff のフックが渡し、止まっている Chief of Staff に次のターンを始めさせるのは、Stop のフックが起動する待ち役（`andon dispatcher wait`）である。待ち役は Claude Code のプロセスの子なので、Claude Code が止まると一緒に消える。起き直した Chief of Staff は、自分で 1 回ターンを回すまで、通知が来ても動き出さない。

### herdr-core 0.1.23 の再開の合図（source と実測）

5. **合図を出した端末は、同じ address のまま、合図の command から戻る。** 本物と切り離した herdr-core 0.1.23（別のセッションの名前と一時の置き場）で、端末を 3 つ起動し、herdr-core と端末を持つプロセスとプログラムを一度に止めて、作り直しをまねた。herdr-core を起動し直すと、6 秒以内に次のようになった。合図を出した端末は、同じ address と同じラベルのまま、合図の command から戻った。合図を出さない端末は、今までどおり素のシェルに戻った。合図の command が無いファイルを指す端末は、素のシェルに落ちた。戻った command が合図を出し直しておくと、2 回目の停止のあとも戻った。
6. **合図は、端末の最初のプロセスの子が、親の pid で出せる。** 合図は、端末の環境変数 `OSC7577_TOKEN` で署名した列である。pid は端末の最初のプロセスかその子孫でなければならない。実測では、`sh -c` の子のスクリプトが親の pid で出した合図が受け取られた。Claude Code と Codex は合図を出さないので、出すのは Andon になる。
7. **戻った端末は、top-level の argv がシェルになる。** herdr-core は、戻すときに端末の argv をシェルに替え、template の名前を消し、エージェントの状態の報告を消す。合図の command は `bash -ic` を通って起動されるので、起動が済むまでの間、前に出ているものは引数つきのシェルである。Andon の端末の見分け（`internal/spawn/term.go` の `Kind`）は、top-level の argv がシェルで前に別のものが出ている端末を、どちらとも言えないと読む。dispatcher の端末を確かめる側（`ensureTerm`）は、前に出ているものの名前がシェルなら、シェルに替わったと読んで片付ける。どちらも、その場の再開の途中と済んだあとを読み違える。
8. **合図の記録が消える場合がある。** herdr-core は、プログラムのふつうの終了と、明示の kill では戻さない。戻してから 10 秒以内にまた失うと、記録を捨てる。herdr-core が 1 分より長く止まっている間に出た合図は取りこぼす。合図の command は 64 語までで、列は 8192 バイトまでである。再開は、herdr-core が root でなく、状態の置き場が自分の持ち物で他から読めないときだけ効く。セルの状態の置き場はこの形である。herdr-core の設定の `shell` に、ログインと対話の指定のほかの引数があると、再開は効かない。動いている herdr-core の実行ファイルが消えていても、再開は効かない。
9. **`--keep` の端末の最初のプロセスがシグナルで止まると、ふつうの終了と違って戻される。** SIGTERM と SIGHUP なら合図の command で戻り、ほかのシグナルなら記録を捨てて素のシェルで戻る。dispatcher は最初のプロセスが andon そのものなので、pid を `kill` しても止まらずに戻る。Andon が dispatcher を止める所（`internal/dispatcher/terminal.go` の `respawn` と `image/apply-main.sh`）は `hc keep --off` と `hc kill` を使う。これは明示の kill で、記録が消えて戻らない。Chief of Staff は最初のプロセスが `sh -c` なので、Claude Code が終わると端末も終わる。

### 最初のメッセージの送り直し

10. **herdr-core の送り直しと Andon の送り直しは、受け持つ時間が違う。** herdr-core 0.1.18 からの送り直しは、`hc run` の中の最大 60 秒の待ちである。60 秒を過ぎると herdr-core はもう送らず、送れなかったことを `hc get` に残す。Andon のラベル `first_message.sent` は、60 秒を過ぎたあと、信頼の画面などにオーナーが答えるまでを受け持つ。送ったが動き出さない場合も、Andon だけが拾う。役目が重なるのは最初の 60 秒だけで、ラベルを消すには、起動のしかたそのものを変える必要がある。最初のメッセージを組む道は 5 つある（`AGENTS.md` の「検査を回す」の表）。

### herdr-core の置き場

11. **App が置いた herdr-core は、作り直しで消える。** App の Update HC は、`~/.local/bin/herdr-core` を一時のファイルからの `mv` で実ファイルに置き換える。置き場は固定である。`~/.local/bin` はコンテナ層で、作り直すと image の中身に戻る。boot の `linkHerdrCore` は、そこが無いか symlink なら種へ繋ぎ、実ファイルなら触らない。Andon を開発しているセルは、今は種の 0.1.17 への symlink である。
12. **`~/.local/bin` の中身は、ほとんどが image の焼いた置き場を指す。** 同じセルの `~/.local/bin` は 15 個で、13 個が symlink、2 個が実ファイルである。symlink のうち 9 個は、image が焼いた道具の置き場（aqua と uv の下）を指す。
13. **herdr-core の状態は、作り直しで消えない volume にある。** `~/.local/state` は volume で、herdr-core の状態もその下にある。herdr-core の更新の説明には、保存した状態は前へしか進まないとある。新しいバージョンが書いた状態を古いバージョンが読めるかは、確かめていない。

## 前提（同意済み）

オーナーは 2026-12-11 に、次の 6 つに同意した。

1. 本当の問題は 2 つである。作り直しのたびにオーナーが `andon open` を打つことと、どの役も動いていないとラインが自分では戻らないことである。担当と Chief Engineer とレビュアーは今も自動で戻っているので、困りごとではない。
2. 何もしないと、作り直しのたびに `andon open` と、App の Update HC の打ち直しが要るままである。
3. dispatcher による担当の起動し直しと、dispatcher の端末を確かめて起動し直す仕組みと、`andon open` は、消さずに残す。その場の再開が効かなかったときの受け皿にする。
4. Andon の command と template と boot の変更で届ける。herdr-core が 0.1.23 以上のセルでだけ効き、古い herdr-core のセルは今までどおりに動く。
5. 自分で戻った Chief of Staff は、オーナーの go を待たずに、起動したときの手順と見回りを始める。担当が今そうであるのと同じである。
6. 作り直しのあとは、App が置いた herdr-core と種のうち、バージョンの新しいほうを使う。App が置いたほうが古いときは種を使う。

## 選んだ構造と、捨てた案

その場の再開を、端末を Andon が 1 つだけ持つ役（Chief of Staff と dispatcher）に使い、課題ごとに端末を持つ役は今の起動し直しのままにする。その場の再開は、今の受け皿の前に置く速い道で、受け皿に取って替わらない。

| 案 | 大きさ | リスク | 再利用するもの | 捨てるもの |
|---|---|---|---|---|
| 選んだ案。Chief of Staff と dispatcher だけ、その場で戻す | Go の葉 2 つと、template 1 行と、フック 1 本と、端末の読み方 2 か所 | 再開の途中の端末を受け皿が片付ける競り（決めたこと 5 で塞ぐ） | `Ensure`、`andon open`、[ADR-0012](0012-resume-and-worktree-home.md) の resume の template | 無い |
| 全部の役をその場で戻す | 上に加えて、template 9 本と、課題の一生のモデルと、dispatcher の見回りの見分け | 担当の起動し直しの道が 2 本になる。その場で戻った担当と、dispatcher が新しい端末で起動した担当が重なる場面を、新しく塞ぐことになる | 同じ | 無い（dispatcher の起動し直しは受け皿に残る） |
| 再開の合図を使わず、boot と dispatcher が Chief of Staff も起動し直す | Go の変更だけ | herdr-core だけが止まったときは boot が走らず、事実 3 の場面が残る。Chief of Staff の address が毎回変わり、予約キーの書き直しが残る | `andon open` の中身 | 無い |
| herdr-core の保存と dispatcher だけ | いちばん小さい | オーナーの `andon open` の手が残る | `Ensure` | 無い |

全部の役をその場で戻す案を捨てた理由は、担当の起動し直しが 43 件働いていて困りごとでなく、2 本目の道が重なりを生むからである。再開の合図を使わない案を捨てた理由は、事実 3 の場面を消せないからである。オーナーは入口で、選んだ案の範囲を選び、出口でこの案に決めた。

モデルで調べた結果は次のとおりである。端末 1 つの戻り方を、端末の中身と、合図の記録と、address と、記録された address と、受け皿の手番で写し、端末を失う回数を 2 回までにして調べた。規則は 5 本である。受け皿は動いている役のプログラムを片付けない。動いている役のプログラムは合図の記録を持つ。動いている端末の address は記録された address と同じである。その場の再開は address を変えない。失う回数が尽きれば、役のプログラムは動いている所に落ち着く。選んだ案の形では 5 本とも通った。破れは 2 件見つかり、どちらも決まりにした。

- 受け皿の読み方を今のコードのままにすると、1 本目の規則が破れる。道は、端末を失う、herdr-core が再開の command を起動する、受け皿が端末を見てシェルと読む、再開の command が役のプログラムを起動する、受け皿が片付けて新しい端末で起動する、の 5 手である。作り直しでは boot が herdr-core を起動した直後に dispatcher の端末を確かめるので、この道はほぼ毎回通る。決めたこと 5 で塞ぐ。
- 再開の command が合図を出し直さないと、2 本目の規則が破れる。1 回目は戻るが、2 回目に失ったときは素のシェルに戻る。決めたこと 4 と 7 で、出し直すと決める。

モデルが写していないものは 4 つある。1 つ目に、30 秒を過ぎた再開は止まっていると仮定し、30 秒の直後に再開が済む競りは写していない。そのとき起きるのは、動き始めた dispatcher を 1 回片付けて起動し直すことで、今の作り直しのあとと同じである。2 つ目に、受け皿はいつか必ず端末を見ると仮定している。作り直しでは boot が見る（決めたこと 5）。herdr-core だけが止まり、その場の再開も失敗し、どの役も動いていない場合は、事実 3 のとおり、今と同じくオーナーが打つまで戻らない。3 つ目に、シグナルで止まった端末の戻り方（事実 9）は写していない。4 つ目に、Chief of Staff と dispatcher の間のやりとりは写していない（どちらも自分の端末だけで戻る）。

## 決めたこと

### 範囲と受け皿

1. **その場の再開を使うのは Chief of Staff と dispatcher の 2 つである。担当と Chief Engineer とレビュアーは、今の dispatcher の起動し直しのままにする。**（オーナーが決めた。2026-12-11）
   - 理由: 困りごとは前提 1 の 2 つで、どちらも Chief of Staff と dispatcher が自分で戻れば消える。担当の起動し直しは働いている。
   - 捨てた案: 「選んだ構造と、捨てた案」の 3 つ。
2. **今ある受け皿は消さない。herdr-core が 0.1.23 より古いセルと、その場の再開が失敗した端末は、今までどおり受け皿が戻す。**（オーナーが決めた。2026-12-11。前提 3 と 4）
   - 理由: 合図の記録は事実 8 の場合に消える。herdr-core のバージョンは App が上げ下げするので、古いバージョンのセルが残る。
   - 細部: 受け皿は 3 つである。dispatcher の端末は `Ensure`（boot とフック）が戻す。Chief of Staff はオーナーの `andon open` が戻す。担当と Chief Engineer とレビュアーは dispatcher の見回りが戻す。
3. **再開の合図は Andon が出す。合図を組んで端末へ書く部品を、`internal/spawn` の下に 1 つ置く。**（Chief Engineer が決めた）
   - 理由: Claude Code と Codex は合図を出さない。dispatcher と Chief of Staff の 2 つの口が同じ形の列を書くので、署名と上限の決まりを 1 か所に置く。
   - 細部: 部品は、環境変数 `OSC7577_TOKEN` が空なら何もしない。端末に書けなければ何もしない。合図を出せなくても、呼んだ側の起動は止めない。合図に書くのは、戻す対象のプログラムの pid と、時刻と、再開の command と、作業フォルダである。再開の command の頭は、dispatcher の端末を起動するときと同じ andon の絶対パスにする。
   - 捨てた案: template の中にシェルで列を組んで書く。署名の計算が template ごとに散らばり、検査できない。

### dispatcher

4. **dispatcher は、起動のときに自分の pid で再開の合図を出す。再開の command は `<andon> dispatcher run` で、作業フォルダはセルの repo である。**（Chief Engineer が決めた）
   - 理由: dispatcher は端末の最初のプロセスなので、自分で出せば、戻ったときにも同じ道で出し直される。
   - 細部: 合図を出すのは、セルに 1 本の鍵（`SingletonLock`）を取ったあとで、自分の端末のラベルが `role=dispatcher` のときだけである。`--once` の回と、オーナーが手で打った回は出さない。
   - 捨てた案: 起動する側（`runDispatcher`）が合図を出す。端末の外からは署名の鍵を読めない。
5. **dispatcher の端末を確かめる側は、前に出ているものを argv で読む。引数の無いシェルなら今までどおり片付けて起動し直す。引数つきのシェルか、herdr-core の再開の helper なら、再開の途中と読み、そのプロセスが始まって 30 秒を過ぎていなければ片付けない。30 秒を過ぎていれば、止まった再開と見て片付けて起動し直す。boot は、再開の途中と読んだら、30 秒を過ぎるまで読み直してから決める。フックは待たず、次に打たれた回に任せる。**（オーナーが決めた。2026-12-11。2026-11-06 の決定を改める。Chief Engineer の推奨のとおり）
   - 理由: モデルの 1 件目の破れを塞ぐ。boot は dispatcher の端末を 1 回しか確かめないので、触らずに帰ると、再開が失敗したときに戻す者がいない。boot が 30 秒まで読み直せば、作り直しでは、再開が済むか、失敗して受け皿が起動し直すかのどちらかで終わる。フックは役のターンを止めるので待たせない。
   - 細部: 改めるのは、[decisions.md](../decisions.md) の 2026-11-06 の決定のうち、dispatcher の端末について「中身がシェルに替わっていれば片付けて起動し直す」と決めた行である。引数の無いシェルについては変わらない。同じ行の「hc に打ち直しの機能は無い」は、herdr-core 0.1.23 で事実でなくなった。
   - 細部: 始まった時刻は、`hc get` の `foreground.pid` のプロセスの開始の時刻を `/proc` から読む。読めなければ、今までどおり「確かめられなかった」で触らない。シェルでも、再開の helper でも、`andon dispatcher run` でもないものが前に出ているときは、今までどおり触らない。herdr-core の設定の `shell` が引数つきのセルでは、戻った素のシェルも引数つきに見えるが、30 秒を過ぎると片付けるので、今と同じ結果になる。
   - 捨てた案: 再開の途中を、いつまでも触らない。再開が止まったままになると、dispatcher が戻らない。
   - 捨てた案: 今のまま名前で読む。作り直しのたびに、boot がその場の再開を片付ける。

### Chief of Staff

6. **Chief of Staff の template の起動行は、頭で `andon terminal arm` を打つ。この葉は、親の pid（端末の最初のプロセス）で再開の合図を出す。**（Chief Engineer が決めた）
   - 理由: 合図は、端末の中で、Claude Code が画面を使い始める前に出す必要がある。事実 6 のとおり、子が親の pid で出せる。
   - 細部: 葉は、自分の端末のラベルが `role=chief-of-staff` でなければ何もしない。再開の command は `<andon> terminal resume` で、作業フォルダは今の作業フォルダである。`andon open` が template の起動行を照らす所（`ReadsSession`）は、この頭を許す形に直す。セルの上書きの template がこの頭を持たなければ、合図は出ず、今までどおりになる。
   - 捨てた案: Claude Code のフックから合図を出す。フックの出力は端末でなく、画面を使っている最中の端末へ列を書くことになる。
   - 捨てた案: `andon issue session` に合図を出す働きを足す。読むだけの葉に書く働きが混ざる。
7. **Chief of Staff の再開の command は `andon terminal resume` である。この葉は、自分の端末のラベルを読み、今の template の行を読み、合図を出し直してから、その行に替わる。**（Chief Engineer が決めた）
   - 理由: 合図に書ける command は短い。作り直しはパッケージの入れ替えを伴うことが多いので、起動行は合図を出したときのものでなく、戻るときの template から読む。
   - 細部: 葉は次の順で動く。自分の端末（`HC_TERMINAL_ID`）のラベルを読む。`role=chief-of-staff` でなければ非 0 で終わる。ラベル `session` の id のセッションの記録が在れば、template `chief-of-staff-resume` の行を使う。無ければ、新しい id を決めてラベルに書き、template `chief-of-staff` の行を使う。再開の合図を出し直す。起動の記録を 1 行足す（`launch` は、続きからなら `resume`、新しいセッションなら `fresh`。`terminal` は同じ address）。端末にラベル `resumed` を、自分の pid を値にして書く。葉は端末の最初のプロセスで、替わったあとも pid は同じである。最後に、template の行に再開の文を引数として足した command に替わる（exec）。途中で失敗したら非 0 で終わり、端末は終わるか素のシェルになって、受け皿に落ちる。
   - 細部: Chief of Staff の template に `resume:` の行を足す。boot が `chief-of-staff-resume` の template を作る（[ADR-0012](0012-resume-and-worktree-home.md) 決めたこと 13 の 1 と 14 の 2 の形）。
   - 捨てた案: 合図に起動行をそのまま書く。パッケージを入れ替えたあとに、古い起動行で戻る。
8. **その場で戻った Chief of Staff は、前の会話の続きから始める。セッションの記録が無いときだけ、新しい会話で始める。**（オーナーが決めた。2026-12-11。Chief Engineer の推奨のとおり）
   - 理由: オーナーが言ったばかりで、まだ kanban に載っていない依頼が、会話にだけ残っていることがある。新しい会話で戻ると、それが黙って消える。担当も続きから戻る（[ADR-0012](0012-resume-and-worktree-home.md) 決めたこと 1）。
   - 細部: オーナーが `andon open` で起動し直すときは、今までどおり新しい会話で始まる。
   - 捨てた案: 新しい会話で戻る。コンテキストは軽くなるが、途中の依頼が消える。
9. **その場で戻った Chief of Staff は、オーナーを待たずに、起動したときの手順を始める。**（オーナーが決めた。2026-12-11。前提 5）
   - 理由: 事実 4 のとおり、起き直した Chief of Staff は、自分で 1 回ターンを回すまで、通知が来ても動き出さない。
   - 細部: 手引き `wake.md` の「起動したら1回」を、再開の文を受けたときにもすると書く。「オーナーはセルを作り直したあと、`andon open` で自分を起動し直す」の文は、自分で戻ることと、戻らなかったときだけオーナーが `andon open` を打つことに改める。address が変わらないので、予約キーの書き直しは起きない。作り直しのあとに見る束（予約キー `batch` が `rebuild` の手作業）は、今までどおり「起動したら1回」で読む。
10. **再開の文は、Claude Code の起動の引数で渡す。dispatcher は Chief of Staff の入力欄に打たない。**（Chief Engineer が決めた）
    - 理由: その場の再開には `hc run` が無く、herdr-core は最初のメッセージを送らない。[ADR-0019](0019-cos-input-box.md) 決めたこと 1 を保つ。
    - 細部: 文は `[resume]` で始め、セルが起き直したこと、同じ端末で起動し直したこと、オーナーの依頼ではないこと、「起動したら1回」をすることを言う。新しい会話で始めるときは、template の本文と `andon open` の最初のメッセージの 2 行を前に付ける。引数は、起動行の最後に 1 語として足す。
    - 捨てた案: dispatcher が戻った Chief of Staff を見つけて文を送る。入力欄に打つことになり、見つける仕組みも要る。
11. **Claude Code の SessionStart のフックを足し、Chief of Staff の端末でだけ、今のセッションの id を端末のラベル `session` に書く。**（Chief Engineer が決めた）
    - 理由: オーナーが `/clear` で会話を替えると、セッションの id が替わる。ラベルが古いままだと、その場の再開が、オーナーが捨てた会話を続ける。
    - 細部: フックは判断を持たず、command を呼ぶだけにする（[contract.md](../contract.md) §9 の形）。Chief of Staff の端末でなければ何もしない。Chief of Staff が自分の端末の中で別の Claude Code を起動すると、そのセッションの id がラベルに書かれる。Chief of Staff は自分の端末でハーネスを起動しない決まりなので、守りは置かない。
    - 捨てた案: 毎ターンのフック（`andon dispatcher drain`）で照らす。`/clear` の直後で、まだターンが無い間は、ラベルが古い。
12. **`andon open` は Chief of Staff を `--keep` で起動する。端末の見分けは、top-level の argv がシェルでも、ラベル `resumed` の値が端末の最初のプロセスの pid と同じで、前に出ているものが引数の無いシェルでなく、エージェントの報告が Claude Code なら、動いていると読む。**（オーナーが決めた。2026-12-11。2026-11-06 の決定を改める。Chief Engineer の推奨のとおり）
    - 理由: herdr-core が戻すのは `--keep` の端末だけである。Andon が `--keep` を付けて起動しているのは dispatcher だけで、Chief of Staff の端末が今 `keep` なのは、Andon でない何かが付けているからである。事実 7 のとおり、その場で戻った端末は top-level の argv がシェルになる。今の見分けのままだと、戻った Chief of Staff が「起動したら1回」で打つ `andon open` が、確かめられないと言って止まる。
    - 細部: 改めるのは、[decisions.md](../decisions.md) の 2026-11-06 の決定のうち、役の端末について「top-level の argv ごとシェルに替わった端末は動いていると数えない」と「Chief of Staff は打ち直しが片付けて起動し直す」と決めた行である。前に出ているものも引数の無いシェルである端末は、今までどおり片付けてよい端末と読む。エージェントの報告がまだ無い間（再開の途中）は、今までどおり、どちらとも言えないと読んで読み直す。Chief Engineer の端末の読み方は変えない。
    - 細部: ラベルは herdr-core が戻すときに消えない。一度その場で戻った端末が、あとで素のシェルに落ちると、ラベルは残る。そのとき最初のプロセスは別の pid になっているので、値が合わず、動いているとは読まれない。pid は `hc get` の `pid` で読む。
    - 捨てた案: ラベルを見ず、エージェントの報告だけで読む。役のラベルの残った素のシェルでオーナーが手で Claude Code を起動したものを、Chief of Staff と読む。
    - 捨てた案: ラベルの値を時刻にする。素のシェルに落ちたあとも残り、同じ読み違いになる。
13. **dispatcher は、Chief of Staff の端末が素のシェルに替わっていれば（top-level の argv も前に出ているものも引数の無いシェル）、留守と読む。**（Chief Engineer が決めた）
    - 理由: dispatcher が Chief of Staff の留守を決める所（`internal/dispatcher/dispatcher.go` の `cosDown`）は、端末が `live` かだけを読む。`--keep` の端末は、失っても `live` の素のシェルで戻るので、その場の再開が効かなかった Chief of Staff を、いると読んでルーチンを撃ち続ける。決めたこと 12 が `--keep` を決まりにするので、ここで塞ぐ。Andon を開発しているセルの Chief of Staff の端末は、今も `keep` である。
    - 細部: どちらとも言えない端末（再開の途中など）は、今までどおり、いると読む。

### herdr-core の置き場

14. **作り直しのあとは、App が置いた herdr-core と種のうち、バージョンの新しいほうを使う。**（オーナーが決めた。2026-12-11。前提 6）
    - 理由: オーナーが App で上げたバージョンが、作り直しで黙って下がらない。image を上げて種のほうが新しくなったときは、種が使われる。事実 13 のとおり、状態を書いたバージョンより古いバージョンへ戻すことを避ける。
15. **App が置いた herdr-core（`~/.local/bin/herdr-core` が実ファイルのもの）は、boot と dispatcher の見回りが、volume の下の `~/.local/state/andon/herdr-core/herdr-core` へ写す。**（Chief Engineer が決めた）
    - 理由: 写せるのは、実ファイルが在る間だけである。作り直しのあとの boot では、もう消えている。dispatcher は 5 秒から 1 分ごとに見回るので、App が置いてから写すまでの間が短い。
    - 細部: 見回りの頭で `~/.local/bin/herdr-core` を `Lstat` で見る。実ファイルで、写しと大きさか更新の時刻が違えば、写しの置き場の一時のファイルへ写し、`--version` が通ることを確かめてから、名前を替えて置く。App のファイルには触らない。写せなくても見回りは止めず、ログに 1 行出す。
    - 捨てた案: `~/.local/bin` を丸ごと volume にする。volume の中身は最初に作ったときの image の中身で決まり、あとから image が焼いたものが届かない。事実 12 のとおり、中身のほとんどは image の焼いた置き場を指す。
    - 捨てた案: image の道具を別の置き場へ移して、`~/.local/bin` を App だけの volume にする。`PATH` と image の作りを大きく変える。
    - 捨てた案: 何もせず、種を上げ続ける。作り直しのたびにオーナーが Update HC を打ち直す。
16. **boot の `linkHerdrCore` は、`~/.local/bin/herdr-core` が無いか symlink のとき、写しと種の `--version` を比べ、写しのほうが新しいときだけ写しへ繋ぐ。そうでなければ種へ繋ぐ。写しは消さない。実ファイルは今までどおり触らない。**（Chief Engineer が決めた）
    - 理由: 写しが種と同じか古ければ、image が正である。写しを消さないのは、boot が作り直しでないときにも走るからである。動いている herdr-core が写しから起動していると、写しを消したあとは、その場の再開が効かなくなる（事実 8）。
    - 細部: バージョンは `--version` の出力の数字 3 つを数として比べる。写しが無い、`--version` が通らない、出力が読めないときは、種へ繋ぐ。boot は、どちらへ繋いだかと 2 つのバージョンを 1 行出す。動いている herdr-core と違うものへ繋ぎ直したときは、次に herdr-core が起動し直すまで前のバージョンが動くことも、その行に書く。写しへ繋いだあとにセルの中で `hc update` を打つと、写しそのものが新しくなる。
    - 捨てた案: 種へ繋ぐときに写しを消す。上の理由による。残った古い写しは、次に App が置いたものを写すときに置き換わる。
    - 細部: [operate.md](../operate.md) の「セルの herdr-core のバージョンは App が決める」の節を、新しいほうを使うことと、作り直しのあとに Update HC を打ち直さなくてよいことに改める。

### 変えないもの

17. **最初のメッセージの送り直し（ラベル `first_message.sent` と dispatcher の `sendFirst`）は変えない。**（オーナーが決めた。2026-12-11。範囲の問い）
    - 理由: 事実 10 のとおり、herdr-core の送り直しが代われるのは最初の 60 秒だけである。
    - 細部: 2 つの送り直しが同じ文を二重に送るかは、別の課題が調べている。この文書は扱わない。
18. **前の画面を残す設定（herdr-core の `restore_screen`）は、Andon が書かない。**（Chief Engineer が決めた）
    - 理由: 設定のファイルはオーナーと App のもので、Andon が書くと、オーナーの設定とぶつかる。Claude Code は続きから起動すると会話を描き直すので、前の画面を残すと同じ会話が 2 度並ぶ。
    - 捨てた案: boot が設定を書く。

## やらないこと

- **担当と Chief Engineer とレビュアーをその場で戻すこと。** 決めたこと 1 の理由による。困りごとになったら、別のテーマで決める。
- **最初のメッセージを起動の引数で渡す形に替え、送り直しの仕組みを消すこと。** 起動の口 5 つと 3 つのハーネスの実測が要る。別のテーマにする。
- **種を 0.1.23 に上げることと、暗に起動した herdr-core の環境の直し。** 別の課題が進めている。この文書の実装は、種が 0.1.23 以上になってから本物で確かめる。
- **App が、種より古い herdr-core を置くのを止めること。** App の Update HC は Andon の外にある。作り直しのあとは、種のほうが新しければ種に戻る（決めたこと 16）。
- **課題の一生のモデル（`model/`）に、Chief of Staff と dispatcher の端末を足すこと。** モデルが写しているのは担当の端末だけで、この文書は担当の流れを変えない。検討のモデルは資料として実装の課題に渡す。
- **dispatcher の端末を確かめる仕組み（`Ensure`）と `andon open` を消すこと。** 決めたこと 2 による。

## 受け入れ条件

継ぎ目は 3 つである。1 つ目は Go の検査で、偽の `hc` と一時の置き場で回し、CI でも回る。2 つ目は、セルの中で、本物と切り離した herdr-core 0.1.23 以上（別のセッションの名前と一時の置き場）を使う実測で、担当が `andon issue record` で撮る。Claude Code は、引数を書き残して待つ偽の `claude` に替える。3 つ目は、作り直したあとにオーナーが見るものである。

1. 合図の部品は、`OSC7577_TOKEN` が空なら 1 バイトも書かない。在れば、pid と時刻と command と作業フォルダを書いた列を書き、署名が herdr-core の決まりと合う。証拠: `go test ./internal/spawn/...` の出力。
2. `andon dispatcher run` は、鍵を取ったあと、自分の端末のラベルが `role=dispatcher` のときだけ合図を出す。`--once` の回は出さない。証拠: `go test ./internal/dispatcher/...` の出力。
3. dispatcher の端末を確かめる側は、前に出ているものが引数つきのシェルか再開の helper で、始まって 30 秒以内なら、`hc kill` を打たない。30 秒を過ぎていれば片付けて起動し直す。引数の無いシェルは今までどおり片付ける。boot からの回は、30 秒を過ぎるまで読み直し、その間に `andon dispatcher run` に替われば何もせず、替わらなければ片付けて起動し直す。フックからの回は待たない。証拠: `go test ./internal/dispatcher/... ./internal/boot/...` の出力（偽の `hc` が受けた呼び出しの並び）。
4. 切り離した herdr-core で、`role=dispatcher` のラベルで起動した `andon dispatcher run` が、herdr-core と端末のプロセスを一度に止めて起動し直したあと、同じ address で、前に出ているものが `andon dispatcher run` で戻る。2 回続けて戻る。戻ったプロセスの環境変数のうち、image の `ENV` が決めるものが、止める前と同じである。証拠: 止める前とあとの `hc get` の出力と、`/proc/<pid>/environ` の名前と値の比べ。
5. `andon terminal arm` は、ラベルが `role=chief-of-staff` の端末でだけ合図を出し、ほかの端末では何も書かず終了コード 0 で終わる。証拠: `go test` の出力。
6. `andon terminal resume` は、セッションの記録が在れば template `chief-of-staff-resume` の行で、無ければ新しい id をラベルに書いて template `chief-of-staff` の行で起動し、どちらも再開の文を最後の引数に渡す。起動の記録に `resume` か `fresh` の行が、同じ address で足される。ラベル `resumed` の値が自分の pid である。証拠: `go test` の出力。
7. 切り離した herdr-core で、Chief of Staff の template から起動した端末（偽の `claude`）が、止めて起動し直したあと、同じ address と同じラベルで戻り、偽の `claude` が受けた引数に `--resume <ラベルの id>` と、`[resume]` で始まる文が在る。2 回続けて戻る。戻ったプロセスの環境変数のうち、image の `ENV` が決めるものが、止める前と同じである。証拠: 止める前とあとの `hc get` の出力と、偽の `claude` が書き残した引数と環境変数。
8. `andon open` は、top-level の argv がシェルで、ラベル `resumed` の値が `hc get` の `pid` と同じで、エージェントの報告が Claude Code の端末を、動いていると読んで使う。ラベルが無いか、値が `pid` と違う同じ形の端末は、確かめられないと言って止まる。前に出ているものも引数の無いシェルの端末は、今までどおり片付ける。証拠: `go test ./internal/spawn/... ./internal/chiefofstaff/...` の出力。
9. `andon open` が新しく起動する Chief of Staff の `hc run` に `--keep` が付く。証拠: `go test ./internal/chiefofstaff/...` の出力（偽の `hc` が受けた引数）。
10. SessionStart のフックは、Chief of Staff の端末でだけ、入力の `session_id` を端末のラベル `session` に書く。ほかの端末では `hc label` を打たない。証拠: `go test` の出力と、`tests/package.sh` のフックの節の出力。
11. dispatcher は、Chief of Staff の端末が `live` でも、top-level の argv も前に出ているものも引数の無いシェルなら、留守と読んでルーチンを撃たない。前に Claude Code が出ている端末は、いると読む。証拠: `go test ./internal/dispatcher/...` の出力。
12. dispatcher の見回りと boot は、`~/.local/bin/herdr-core` が実ファイルのとき、写しの置き場に同じ中身を置く。`--version` が通らないファイルは置かない。symlink のときは何もしない。証拠: `go test ./internal/boot/... ./internal/dispatcher/...` の出力。
13. `linkHerdrCore` は、写しが種より新しいとき写しへ繋ぎ、同じか古いとき、写しが無いとき、写しの `--version` が通らないとき、種へ繋ぐ。どの場合も写しを消さない。実ファイルには触らない。証拠: `go test ./internal/boot/...` の出力（5 つの場合）。
14. 本物の Claude Code で、`claude --resume <id> <文>` の形の起動が、前の会話の続きに文を 1 ターンとして入れる。SessionStart のフックの入力に `session_id` が在り、`/clear` のあとにも呼ばれる。証拠: 当てたあとの検証の課題が、セルの本物で見る。製品の PR は、commit の本文に、道が無いことを書く（[ADR-0078](0078-worker-does-not-grow-verify-map.md) 決めたこと 3）。
15. セルを作り直したあと、オーナーが何も打たずに、Chief of Staff と dispatcher が同じ端末で動いている。オーナーが見る（`manual`）。見るのは、セルを作り直したあとである。
16. App の Update HC で種より新しい herdr-core を置いてからセルを作り直すと、`hc --version` が Update HC のあとのバージョンのままである。オーナーが見る（`manual`）。見るのは、セルを作り直したあとである。

## 価値の仮説

1. **誰の何が変わるか。** オーナーが、セルを作り直したあとに `andon open` と Update HC を打たなくてよくなる。作り直しから Chief of Staff が動き出すまでの、オーナーが気づくまでの留守が無くなる。
2. **見る信号。** 外の信号は無い。kanban の Chief of Staff の起動の記録（`chief-of-staff/launches.jsonl`）の `launch` を数える。
3. **見る日。** 2026-12-28。実装のマージの見込みを 2026-12-16 とし、作り直しが 2 回は起きる 12 日後にした。
4. **誰が要るか。** オーナー。作り直しはオーナーが打つ。
5. **効いたとどう分かるか。** 母数は、実装を当ててから見る日までに、起動の記録に足された行の数である。herdr-core が 0.1.23 より古かった間の行は数えない。当たりは、`resume` か `fresh` の行が 1 行以上あり、`start` の行が 0 行であること。`start` が 1 行でもあれば、その行の前にその場の再開が失敗した理由を、端末の画面か dispatcher のログで調べる。記録に 1 行も足されていなければ、作り直しが無かったので「分からない」とする。
6. **何があれば止めるか。** その場で戻った Chief of Staff が、オーナーの捨てた会話を続けた。Chief of Staff が 2 つ動いた。再開の失敗で端末が終わる回が 2 回続いた。このどれかが起きたら、template の起動行から `andon terminal arm` を外す。合図が出なくなり、今の形に戻る。

## 依頼書に切る案

実装は 3 つに切る。1 と 3 は並べて進められる。2 は 1 の部品を使うので、1 のあとにする。3 つとも、本物での確かめ（受け入れ条件 4 と 7）は、種が 0.1.23 以上になってから撮る。

1. **合図の部品と dispatcher。** 決めたこと 3 と 4 と 5。受け入れ条件 1 から 4。[dispatcher.md](../dispatcher.md) の「端末を起動する・中身を戻す」の段と、[contract.md](../contract.md) §8 を直す。2026-11-06 の dispatcher の端末の決定を改めたことを、決定の記録に書く。検討のモデルを依頼書に添える。
2. **Chief of Staff のその場の再開。** 決めたこと 6 から 13。受け入れ条件 5 から 11 と 14。葉 `andon terminal arm` と `andon terminal resume` を `internal/cli/leaves.go` の表に載せ、`docs/commands.md` を作り直す。Chief of Staff の template と、managed settings のフックと、手引き `wake.md` と、[contract.md](../contract.md) §9 と §18 と、`schema/launch.schema.json` の説明の文と、[operate.md](../operate.md) の役の端末の表を直す。`wake.md` を変えると `tests/package/56-owner-hand-work.sh` の控えが変わるので、同じ PR で直す。再開の葉は最初のメッセージを組む 6 つ目の道になるので、`AGENTS.md` の「最初のメッセージを組む道は5つある」の行を直す。2026-11-06 の役の端末の決定を改めたことを、決定の記録に書く。
3. **herdr-core の写し。** 決めたこと 14 から 16。受け入れ条件 12 と 13。[operate.md](../operate.md) の「セルの herdr-core のバージョンは App が決める」の節を直す。

オーナーの手作業は次の 2 つである。

| してほしいこと | 手順の正 | 済んだかの確かめ | 束 |
|---|---|---|---|
| セルを作り直したあと、何も打たずに、Chief of Staff と dispatcher が同じ端末で動いているのを見る | 受け入れ条件 15 | `hc ls --json --label role=chief-of-staff` の端末にラベル `resumed` が在り、kanban の `chief-of-staff/launches.jsonl` の最後の行の `launch` が `resume` である | `rebuild` |
| App の Update HC で種より新しい herdr-core を置いてから、セルを作り直し、バージョンが保たれているのを見る | 受け入れ条件 16 | `readlink ~/.local/bin/herdr-core` が `~/.local/state/andon/herdr-core/herdr-core` を指し、`hc --version` が Update HC のあとのバージョンである | `rebuild` |

この設計が生むオーナーの手作業は 2 個。

## 開いている問い

- 無し。

## 出典

- オーナーの 2026-12-11 の依頼と、同じ日の入口の 2 つの答え（言い直しと前提 6 つへの同意、範囲）と、出口の 3 つの答え（戻った Chief of Staff は前の会話を続ける、2026-11-06 の 2 つの決定を改める、この案で決めた）。
- [ADR-0012](0012-resume-and-worktree-home.md)（resume と worktree の置き場）、[ADR-0019](0019-cos-input-box.md)（入力欄を通らない届け方）、[ADR-0078](0078-worker-does-not-grow-verify-map.md)（検証の地図）。
- [decisions.md](../decisions.md) の 2026-11-06 の 2 つの決定（dispatcher の端末の戻し方と、戻った素のシェルの数え方）。
- [operate.md](../operate.md) の「セルの herdr-core のバージョンは App が決める」、[dispatcher.md](../dispatcher.md) の「端末を起動する・中身を戻す」、[contract.md](../contract.md) §8 と §9 と §18。
- `internal/dispatcher/terminal.go`、`internal/spawn/term.go`、`internal/spawn/spawn.go`、`internal/chiefofstaff/chiefofstaff.go`、`internal/boot/boot.go`、`internal/dispatcher/pickup.go`、`package/templates/chief-of-staff.md`、`package/compose.yaml`。
- herdr-core 0.1.23 の source と更新の記録 https://github.com/herdrdev/herdr-core 。
