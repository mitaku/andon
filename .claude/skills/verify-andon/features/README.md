# Andon の機能の地図

この地図は、Andon の利用者から見た機能を、セルの本物で動かして確かめるための正。動かす前にこの目次を読み、当たる機能のファイルを手順として使う。手順の全体（当てる・診断・動かす・証拠・片付け）は `../SKILL.md`。

## 動かす前の決まり

- 動かすのは、セルに当てた本物（`/usr/local/bin/andon`・`/usr/local/bin/kanban`・`/opt/andon` のパッケージ）。repo の checkout から焼いたものでは動かさない。
- 先に `bash .claude/skills/verify-andon/scripts/doctor.sh` を打ち、終了コード 0 を確かめる。
- 1機能は `bash .claude/skills/verify-andon/scripts/drive.sh <機能> <検証する commit>` の1回の呼び出しで、作る・動かす・片付ける・跡の確かめまで済む。手順を Bash の呼び出しに分けない（呼び出しごとに環境が戻り、後の呼び出しがセルの本物の kanban を見る）。
- 証拠は `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh <機能> <検証する commit>` で撮る。出力がそのまま記録の `runs/<n>.log` になる。
- `drive.sh` を経ずに道（`scripts/journeys/<機能>.sh`）だけを回すときは、`drive.sh` が渡す3つを自分で渡す。`VERIFY_TMP` は一時の置き場、`VERIFY_RUN` は記録の番号（跡の印）、`VERIFY_REPO` は repo の根。本物の記録を読む道は `VERIFY_COMMIT` も要る（省くと今当たっている commit の期間を読む）。例: `VERIFY_COMMIT=<検証する commit> VERIFY_TMP=$(mktemp -d) VERIFY_RUN=verify-gate-$$ VERIFY_REPO=$(git rev-parse --show-toplevel) bash .claude/skills/verify-andon/scripts/journeys/gate.sh`

## 動かし方の2つの形

- **切り離して動かす**: `scripts/sandbox.sh` を読む道。一時の HOME と一時の kanban を作り、本物の andon・`kanban`・`/opt/andon` を動かす。`hc` と `gh` は偽物で、本物の端末と GitHub には届かない。kanban を書く機能はこの形にする。
- **本物の記録を読む**: `scripts/cell.sh` を読む道。検証する commit を当てた時刻（`/opt/andon/applied.json`）から次の commit を当てた時刻までに、セルで本当に起きた出来事の記録を読む。検証する commit は `drive.sh` の2つ目の引数で、省けない（省くと使い方の誤りの終了コード 2）。dispatcher が書く記録（gate・通知・枠の空き）は、当てた時刻でなく dispatcher が切り替わった時刻（記録の `switched_at`。無ければ当てた時刻）で区切る。当ててから前の dispatcher が見回りを終えるまで、その記録は前のパッケージのコードが書くため。前に当てた commit と時刻は記録の `previous`（新しい順）にあり、そこに無い commit（前のバージョンの記録）は間が決まらないので終了コード 3（未確認）。何も書かず、何も起動しない。出来事がまだ無ければ終了コード 3（未確認）。今の状態を読む行（dispatcher の端末・boot の生成物）は、今当たっているパッケージを読む。

本物の記録を読む道で、置き場の記録（受け口の `traces.jsonl` など）を時刻で数える判定は、下の端（その課題を起動した時刻）と上の端（次に当てた時刻。`scripts/cell.sh` の `a_until`）の両方で切る。下の端だけで切ると、前に当てた commit を検証するとき、次に当てたあとに起動し直した記録を前の commit の結果に数える。手本は [otel.md](./otel.md) の `ot-records` と `ot-codex`。

## 見る道（誰が見られるか）

検証の担当はエージェントを起動しない。本物のエージェントが要る機能は、細かい機能ごとに次の3つへ仕分けて、各ファイルの「## 細かい機能」に書く。

- **検証の担当だけ**: `drive.sh` か読むだけの command で、検証の担当が1人で証拠を取れる。
- **Chief of Staff が試しの課題を起動し、検証の担当が画面を読む**: 検証の担当が報告の `## Next` に「試しの課題を起動する」と書き、Chief of Staff が起動した端末を `hc read <address>` で読む。
- **オーナーが見る**: 画面の操作や、オーナーの離席が要る。報告の `acceptance[]` に `manual` と書き、見る場所を `evidence` に書く。

「検証の担当だけ」の細かい機能は、道が結果を出すものと、検証の担当が手で読むもののどちらかにする。手で読むものは、`見るファイル:` の行の下に `  - 手で読む: <道で読まない理由>。手順は動かし方の「<見出し>」。` の行を1行置く。`drive.sh` はその行を `note <名前>: 手で読む（道は読まない）。…` として出し、結果は未確認のままにする。検証の担当は手順のとおりに読み、読んだ command と結果を報告に書く。道が `ok`・`fail`・`note` の行でその名前を出すようになったら、`手で読む:` の行を消す。`tests/verify-andon.sh` は、どちらでもないもの・両方のもの・「検証の担当だけ」でないのに `手で読む:` の行を持つものを落とす。

## 手作業の手順の書き方

手作業の手順は、見る道が「Chief of Staff が試しの課題を起動し、検証の担当が画面を読む」か「オーナーが見る」の細かい機能の手順と、`手で読む:` の行が指す手順。道が結果を出さないので、照らす条件の表と当たる場合では、誤った入力を落とせない。手順の文そのものを、次の3つの入力でも「動いた」と読めない形に書く。

- **読めない入力**: 手順の command が 0 以外で終わるか、出力が空のとき。終了コードを見て、読めなかった間を未確認と書く。空の出力を「0 件」「行が無い」と読まない。command の出力を `grep` などで絞る手順は、前の command の失敗が後ろの 0 件に紛れないよう、`set -o pipefail` を置くか、出力を一時のファイルに受けて終了コードを先に見る。
- **欠けた記録**: 読む画面の履歴・ログ・記録が、検証する期間の一部しか持たないとき（履歴の上限で古い行が消えた・端末が途中で起動し直した・その期間の記録がまだ無い）。残っている最初の時刻を期間の始まりと比べ、欠けた間を未確認と書く。欠けた間に出来事が無かったとは読まない。
- **古い checkout**: 手元の checkout が `origin/main` より古いとき。今の名前や在るかを確かめる手順は、`git fetch origin` のあと `origin/main` を名指して読む（`git grep -n <語> origin/main`）。`origin/main` を名指さない `git grep`・`grep -rn` は、古い checkout を読んでも同じ形になるので、確かめた証拠に数えない。

手作業の手順を足すか変えたら、PR を出す前に、手順の command を3つの入力で打ってみる。読めない入力は偽の command を `PATH` の先頭に置いて作り、欠けた記録は記録を消した一時の置き場で、古い checkout は古い commit で切った一時の worktree で作る。どの入力でも、手順が未確認か止まると読めることを確かめる。手本は [gate.md](./gate.md) の「予約と列を読む」と、[boot.md](./boot.md) の `bt-brief-names`。

## 証拠と未確認の書き方

- 操作と結果の両方を残す。`drive.sh` は、打った command・終了コード・出力・結果の状態（kanban の JSON）を出す。
- kanban に書く機能は、書いたあとに別の口（`kanban show`・`log.jsonl`）で読み直したものを証拠にする。
- 機能と細かい機能の名前（`rr-ready` など）を、記録と報告の行に添える。
- journey（`scripts/journeys/*.sh`）の細かい機能の結果を言う行は、`ok   <名前>: …`・`FAIL <名前>: …`・`note <名前>: …` と細かい機能の名前で始める。読み手は `scripts/drive.sh` の集計で、ok の行に添わせる note は `note <名前>:` で始まるものだけを拾う。
- 確かめられなかった道は、打った command と欠けた前提を書く。別の道で確かめたものを、その道の証拠にしない。
- 終了コード 3 の機能は「未確認」と書き、動いたとは書かない。
- 細かい機能ごとの結果は、`drive.sh` の最後の `結果` の行を写す。名指した細かい機能（commit の本文の `Verify-features:`）を3つ目の引数で渡すと、終了コードはその分だけで決まる。記録の期待と acceptance の行の書き方は SKILL.md の 3 の表。

## 機能のファイルの形

各ファイルは、H1 のタイトルと、利用者から見た振る舞いの1段落で始める。そのあとの H2 は次の6つで、この順に置く。

1. `細かい機能` は、短い名前・1行の説明・見る道を1行ずつ並べる。
   各行の下に `  - 見るファイル: ` の行を置き、その細かい機能が動かすファイルを `` で囲んで「、」で並べる。見るファイルは同じ機能の「変えたら動かすパス」の下にあるものだけ。Go のファイルは1つずつ書き、`<dir>/` は Go のファイルを持たない置き場（skill・テンプレートなど）だけに使う。
   道が ok を出す細かい機能のうち、道を足すか変えたものは、`見るファイル:` の行の下に照らす条件の表を置く（下の「照らす条件の表」）。
2. `辿り着き方（利用者から）` は、利用者（担当・Chief of Staff・オーナー）がその機能に触る入口を並べる。
3. `動かし方` は `前提:` で始め、操作ごとに command と、見えれば動いた証拠になるものを対にして書く。
4. `変えたら動かすパス` は、差分がこのパスに当たれば検証の課題でこの機能を動かす、という行を1行1つ `` で囲んで書く（`scripts/features.sh` が読む）。書き方は `tests/lib/scope.sh` と同じで、`<dir>/` はその下の全部。
   Go のファイルは package の単位でも読む（`scripts/gopkgs.go`）。差分の Go のファイルが、このパスが名指す Go のファイルと同じ package か、このパスの package が repo の中で推移的に import する package にあれば、この機能を動かす。共通の部品（`internal/ledger/` など）や同じ package の呼び出し元は、行に書かなくても当たる。そのため、多くの package が import する部品を変えると、ほとんどの機能が当たる。
   逆に、機能の「変えたら動かすパス」に `internal/ledger/` のファイルを1つ足すと、その機能は `internal/ledger` のどの差分でも選ばれる。`tests/verify-andon.sh` の `features.sh` の自己確認が控える機能の並び（`feat "$c5..$c6"` など）もずれて落ちるので、控えの並びも同じ commit で直す。この自己確認は付けずに回す回だけで走り、`--shape` では走らない（`--shape` が通っても、付けずに回すと落ちる）。
5. `既に見ている検査` は、同じ振る舞いを CI で見ている `tests/*.sh` と Go のテストを並べる。
6. `落とし穴` は、検証を無駄にするか、証拠を無効にする罠を並べる。

`tests/verify-andon.sh` は地図について3つを見る。1つ目は、「変えたら動かすパス」の下のテストでないファイル（`*_test.go`・`testdata/`・親の package の名前に test を付けたテスト用の package〈`internal/ledger/ledgertest/`〉を除く）が、どれかの細かい機能の見るファイルに入ること。2つ目は、`internal/`・`cmd/`・`package/` の下のテストでないファイルが、どれかの機能の「変えたら動かすパス」か、下の「地図が覆わないもの」に入ること。製品の変更がファイルや package を足したら、同じ変更で地図を直す。3つ目は、下の「変更ごとの名指し」。1つ目と2つ目は `git ls-files` でファイルを数えるので、`git add` していない新しいファイルは、`--shape` でも付けずに回しても数えない。新しい Go のファイルを足したら、`git add` するか commit してから `bash tests/verify-andon.sh --shape` を回す。

`tests/verify-andon.sh` は、地図の誤り（見る道の形・在るパス・見るファイル・照らす条件の表・当たる場合・名指し）を見つけても止まらず、誤りごとに `FAIL` の行を1行ずつ出し、終わりに件数を出して落ちる。1回の実行の出力を見て、並んだ誤りを全部直してから回し直す。落ちた回は終わりの `next verify-andon:` の行に、直す決まりの置き場と、回し直す command（`--shape` と、落ちた細かい機能を名指した `--only`）を出すので、2回目からは全部を回さずにその command で直す。地図を直す途中は `bash tests/verify-andon.sh --shape` で、地図の形と照らす条件の表の形と、道を変えた細かい機能が控えに残らず表を持つことを数秒で見る。細かい機能を足すか直す途中は `bash tests/verify-andon.sh --only <細かい機能>` で、地図の形と、偽のセルの道（7）のうちその名前が出る場面と、その細かい機能の当たる場合（8）だけを1分ほどで回す。名指さない場面も状態を書く行は走らせるので、後の場面が前の場面の残した状態に頼っていても回せる。`--shape` と `--only` は、ほかの細かい機能の当たる場合と照らす条件の表との食い違いを見ないので、PR を出す前に1回、付けずに全部を回す。

実装の細部は地図に書かない。書くのは、利用者の道・決まった名前・要る状態・command・見える証拠だけ。

## 変更ごとの名指し

見るファイルに載っているだけでは、変えた振る舞いを通る細かい機能があるとは限らない。そこで、細かい機能の見るファイルを変えた変更は、変えた振る舞いを通る細かい機能の名前を、commit の本文の1行で名指す。

```
Verify-features: wl-resume, wl-record
```

- 変えたテストでないファイルが細かい機能の見るファイルに入るなら、そのファイルを見る細かい機能のうち1つ以上を名指す。見るファイルは、変更の前と後の両方の地図から引く。同じ変更で見るファイルから外したファイルや、消したファイルも名指しが要る。
- Go のファイルでコメントだけを変えたもの（`scripts/gocode.go` が go/scanner で読んだ字句の並びが、前後で同じもの）は、名指しが要らない。`scripts/features.sh` も、そのファイルで機能を出さない。振る舞いを変えるコメント（`//go:` の指令・`//line`・`// +build`・`//export`・`//extern`）は字句に数え、`import "C"` を持つファイルはコメントを全部数える（cgo の前置きがコメントに入るため）。
- 名指す名前は、地図の細かい機能に在るもの。同じ変更で足した細かい機能も、同じ変更で消した細かい機能も名指せる。
- 名指せる細かい機能が、変えた振る舞いを通らないなら、同じ変更で細かい機能を足して（か、既にある細かい機能の手順を直して）名指す。見るファイルに載っているだけの細かい機能を名指さない。名指した細かい機能が、当てたあとの検証の課題が動かす道になる。
- 行は、変更の commit のどれかの本文にあればよい。後から足すなら、行だけの commit を積む（`git commit --allow-empty`）。
- `tests/verify-andon.sh` が、比べる base から HEAD までの差分と commit の本文で確かめる。base は、PR の CI では tests の job が `ANDON_VERIFY_BASE` で渡し、手元では `origin/main` との分かれ目を使う。
- 手元（CI の外）では、commit していない変更（index・作業ツリー・未追跡）も変えたものに数える。commit の前に回した `tests/run --changed` が素通りして、CI で初めて落ちることを防ぐ。落ちたら、名指しはその変更を入れる commit の本文に書く。commit したあとは `bash tests/verify-andon.sh --shape` で、名指しを数秒で確かめ直せる（`--shape` でも名指しは見る）。
- 落ちた行は、変えたファイルを見る細かい機能を、名前と説明の1文で並べる。名指す名前を git log の前例から探さず、並んだ説明を読んで、変えた振る舞いを通るものを選ぶ。並んだ名前は見るファイルに載っている細かい機能で、名指してよい名前ではない。通るものが無ければ、上のとおり細かい機能を足すか手順を直す。

## 照らす条件の表

道の判定が、照らす先の Go の条件や地図の文の一部しか確かめないと、誤った入力でも ok を出す。細かい機能ごとに当たる場合が1つあっても、ほかの条件を崩した入力は通ってしまう。そこで、ok を出す道を足すか変えた細かい機能は、道が照らす先の条件を1行1条件で並べた表を、細かい機能の行の下に置く。

```
- `sk-launch` …、`stacked_base` が前の課題の報告（`report.json`）の commit と同じで、…。見る道: 検証の担当だけ。
  - 見るファイル: `internal/issue/start.go`、`internal/waiting/stack.go`
  - 照らす条件 1: `internal/waiting/stack.go` の `of`。前の課題が `review` にいる
  - 照らす条件 2: 地図の「`stacked_base` が前の課題の報告（`report.json`）の commit と同じ」。積めるのは報告の commit の上だけ
```

- 行は `  - 照らす条件 <番号>: <出所>。<条件>` の形。番号は細かい機能ごとに 1 からの続き番号。
- 出所は2つの形のどちらか。Go の関数は `` `<パス>.go` の `<関数>` `` で、関数はそのファイルに `func <関数>(` か `func (<受け手>) <関数>(` で書かれている。地図の文は `地図の「<引用>」` で、引用はその細かい機能の行にそのまま在る。出所のあとの「。」に、条件を1つ書く。
- 照らす先の関数の分岐（switch の case・if の条件）と、地図の行が並べる条件を、1つずつ行にする。1つの行に2つの条件を書かない。
- 行ごとに、`tests/verify-andon.sh` の 7 に当たる場合を書く。その行の条件だけを崩した入力で道を動かし、その細かい機能が ok にならないことを確かめる文の die の文に、`照らす条件 <名前> <番号>` と書く（判定の書き方は `../SKILL.md` の 6）。1つの文が名指す行は1つだけ。
- 行を名指す文は、判定を `&&` だけでつなぎ、引用符の外の `|| die` で受ける（`;` や途中の `||` があると、判定の偽が die に届かない）。判定は、`grep -qF 'FAIL <名前>:' <<<"$jout"` のように、名前のあとに `:` を続ける（`'FAIL rr-ready'` は `rr-ready-refuse` の FAIL にも当たる）。その行の条件で出る理由の文は、同じパターンに続けるか、`&& grep -qF '<理由の文>' <<<"$jout"` と同じ文に並べる。ok でないことを見るなら、旗の無い `! grep -q '^ok   <名前>'` で書く（`-F` の `'^ok'` と `-x` は、いつも当たらず `!` でいつも真になる）。
- 行の文は、`!` の無い grep のパターンのどれかが、同じ細かい機能のほかの行の文のパターンのどれにも含まれないときだけ、その行に数える。`'FAIL <名前>:'` だけの判定は、ほかの行の `'FAIL <名前>: <理由>'` の出力でも通るので、表が2行以上あれば数えない。同じ判定を写して番号だけ変えた文も数えない。行ごとに、その行の条件で出る理由の文をパターンに書く。
- `tests/verify-andon.sh` の 8 が、表の形と、行ごとの当たる場合を照らす。base から HEAD までに道を変えた細かい機能に表が無いと、名前で落ちる。行に当たる場合が無いと、名前と行で落ちる。当たる場合の文が名指す行が表に無いか、その文の判定が上の形でないか、走っていないときも落ちる。「照らす条件」を含むのに行の形に合わない行（全角のコロンや数字・字下げ・印の違い）も、形の崩れとして落ちる。`--shape` は 7 を回さないので、行ごとの当たる場合は見ず、表の形と、道を変えた細かい機能が表を持つことと控えに残らないことを見る。
- 前からある細かい機能は、道を変えるまで表を求めない（控え `hits_allow` の細かい機能も、道を変えたら控えから外して表を書く）。名前に `tests/` の下へ書けない語を含む細かい機能は、7 に当たる場合を書けないので表を求めない（`tests/verify-andon.sh` の 8 の注釈）。そのような細かい機能は、当たる場合を書けず、控えにも足せないので、道（`scripts/` の下）が名前を出す形では新しく足せない。道の判定は前からある同じ語の細かい機能の段に足す。道を持たない形（`手で読む:` の行を持つもの・見る道が「検証の担当だけ」でないもの）なら、名前を `scripts/` の下に出さないので足せる（[digest.md](./digest.md) の落とし穴）。
- 控え `hits_allow` に載る細かい機能の段に判定を足すと、控えから外し、その細かい機能の条件を並べた表と行ごとの当たる場合を書くことになる（`../SKILL.md` の 6）。足す判定は、既存の段に入れるより新しい細かい機能に分ける方が軽い。表と当たる場合が、足した判定の条件の分だけで済む。
- 道を変えた細かい機能は、`tests/verify-andon.sh` の `touched_names` が `git diff -U0` の塊ごとに数える。数えるのは次の名前で、注釈だけの直しは数えない（`../SKILL.md` の 6）。
  - 変えた行（足した行と消した行。注釈と空の行を除く）に出る名前。
  - 足した行の最後（消しただけなら消した所のすぐ上）から上へ辿り、最初に名前の出る行の名前。その行が注釈でなければ、これで決まる。
  - その行が注釈なら、注釈の名前でなく、塊より下の段・`ok`・`fail` の行のうち最初に名前の出る行の名前。名前の出る次の注釈より先は見ず、そこまでに無ければ注釈の名前。
- 新しい細かい機能に分けた判定が控えの名前に数えられないようにするには、足す行を1か所にまとめて塊を1つにし、控えの段の行は変えも消しもしない。足す行には控えの名前を書かず、足す行のうち名前の出る最後の行を、新しい名前の `ok` か `fail` の行にする。commit して `bash tests/verify-andon.sh --shape` を回すと、控えの名前に数えられた回は名前つきで落ちる。
- 表が照らす先の条件を書き漏らすと、検査は通っても同じ穴が残る。表は照らす先の関数を読みながら書き、レビューでは照らす先と表を突き合わせる。
- 行の条件は出所と同じ広さで書く。行ごとの当たる場合が通っても、行そのものが出所より狭いと、出所が断る入力で道は ok を出す。狭さは2つの形で起きる。
  - 出所が読む値の決め打ち。出所が設定・記録・引数から読む値（kanban の最後の列・既定の branch・課題の profile など）を、道が名前や既定の値で決め打ちしない（出所が最後の列を済んだと読むのに、道が `done` を済んだと読む）。道も出所と同じ所から値を読み、当たる場合の入力は、その値を既定と違えたもの（最後の列が `shipped` の設定など）にする。
  - 道の見る範囲への縮め。出所が条件を守る範囲（いつからいつまで・どの入力まで）を、道が確かめやすい所だけに縮めない（出所は clone から設定を書き終えるまで鍵を持つのに、道は偽の clone が止まっている間だけを見る）。行の文を道が見られる範囲に合わせて書き換えない。範囲の途中（clone のあと、設定を書き終える前）で崩す入力を当たる場合にする。
  - 表を書いたら、行ごとに出所が値を読む先と条件を守る範囲を書き出し、出所と道が違う答えを返す入力が無いかを読んでから1回目のレビューを頼む。レビューは `REVIEW.md` の項目 11 で、同じことを行ごとに見る。

## 機能

| 機能 | ファイル | 動かし方の形 | 見る道 |
|---|---|---|---|
| 担当の起動 | [worker-launch.md](./worker-launch.md) | 本物の記録を読む | 記録は検証の担当だけ。最初の turn は起動した担当の端末を読み、ほかに担当が無ければ検証の担当自身の端末を読む |
| 報告と ready | [report-ready.md](./report-ready.md) | 切り離して動かす | 検証の担当だけ |
| gate | [gate.md](./gate.md) | 本物の記録を読む | 検証の担当だけ |
| dispatcher のマージ | [merge.md](./merge.md) | 切り離して動かす | 検証の担当だけ |
| dispatcher の通知 | [dispatcher-news.md](./dispatcher-news.md) | 本物の記録を読む | 記録は検証の担当だけ。届いた turn は Chief of Staff の試しの課題 |
| hook | [hooks.md](./hooks.md) | 切り離して動かす | 振る舞いは検証の担当だけ。待ち役と Esc はオーナーが見る |
| boot | [boot.md](./boot.md) | 本物の記録を読む | 検証の担当だけ。ホストの入口（`bt-entry`）と、作り直して効く agy の image と置き場（`bt-agy-image`）はオーナーが見る |
| ダイジェスト | [digest.md](./digest.md) | 切り離して動かす | 検証の担当だけ。Slack に届いたかはオーナーが見る |
| 流れの数え | [measure.md](./measure.md) | 切り離して動かす | 検証の担当だけ |
| プロジェクトを立てる | [create.md](./create.md) | 切り離して動かす | 検証の担当だけ。端末で聞く道はオーナーが見る |
| オーナー待ち | [waiting.md](./waiting.md) | 切り離して動かす | 検証の担当だけ。Herdr App のパネルとボードのキーはオーナーが見る |
| PR を止める | [hold.md](./hold.md) | 切り離して動かす | 検証の担当だけ |
| トリアージ | [triage.md](./triage.md) | 切り離して動かす | 検証の担当だけ |
| 振り返り | [retro.md](./retro.md) | 切り離して動かす | 検証の担当だけ |
| ハーネスの受け口 | [otel.md](./otel.md) | 本物の記録を読む | 記録は検証の担当だけ。受け口を止めて起動する道は Chief of Staff の試しの課題 |
| 積む起動の通し | [stacked.md](./stacked.md) | 本物の記録を読む | 検証の担当だけ。積む課題を起動するのは Chief of Staff、前の課題をマージするのはオーナー |

## 地図が覆わないもの

`internal/`・`cmd/`・`package/` の下のうち、次のものはどの機能の道も通らない。機能の「変えたら動かすパス」の下にあっても、変えたときに検証の課題は切られない（`scripts/features.sh` が機能を返さない）。細かい機能の見るファイルには書かない。機能のパスを丸ごと外す置き場も書かない。1行に置き場と理由を書く。行の先頭に `` で囲んで「・」で並べたパスを `tests/verify-andon.sh` が読む。

- `package/lib/`（statusline と schema の検査器）。利用者が動かす道が無い。statusline は Claude Code が画面に出すだけで、検査器は `tests/schema.sh` と `go test ./internal/contract/` が CI で見ている。セルの本物で動かして増える証拠が無い。
- `package/host/andon/`・`package/host/andon-up`・`package/host/cloud-init.yaml`・`package/host/context-header/`・`package/host/files-plus/`・`package/host/herdr-config.toml`・`package/host/inbox/`・`package/host/kanban-board/`・`package/host/layouts/`・`package/host/ssh_config`・`package/host/streamdeck/`・`package/host/waiting/`（ホスト用の雛形、Herdr App の mod、Stream Deck の plugin。入口の本体 `package/host/bootstrap` は boot の `bt-entry`）。セルの外のオーナーの手元で動き、セルの中の検証の担当は動かせない。画面は、変えた PR でオーナーが見る。
- `package/bin/`。焼いた andon を置く場所で、repo には空の印しか無い。
- `internal/triage/unsorted.go`（トリアージの溜まった数）。dispatcher がトリアージのルーチンを撃つかを決める数え方で、`triage` の道は通らない。撃つところは `dispatcher-news` の `dn-idle` が見る。`go test ./internal/triage/` が見ている。
- `internal/board/board.go`（ボード。`internal/board/cmd.go` の history の引数の読みは、オーナー待ちの `ow-history-match` が見る）。開く口 `internal/open/` は、プロジェクトの一覧を出す `andon project list` を `create` の `cr-list` が見る。オーナーか Chief of Staff が端末で開く道で、機能のファイルはまだ無い。Chief Engineer を起動する口（`internal/chiefengineer/`）は、起動の前に道具を入れる手を担当の起動の `wl-tools` が見る。Chief of Staff を起動する口（`internal/chiefofstaff/`）は、起動のあとに出す次の1手の行を担当の起動の `wl-next` が見る。
- `internal/plantinit/`（`andon cell init`）。新しいセルの repo を作る口で、動いているセルの検証の道には出てこない。`tests/andon-init.sh` が見ている。
- `internal/schema/`（`andon schema check`）。schema の検査器を包む口で、`tests/schema.sh` が見ている。
- `internal/ledger/issuefile_other.go`（Linux 以外の issue.yaml の読み口）。Andon のセルは Linux で動き、セルの道は Linux の読み口（`internal/ledger/issuefile_linux.go`。`ow-symlink` などが見る）だけを通る。Linux 以外では `cmd/kanban` のクロスビルドが package を読むだけで、この関数は呼ばない。CI の go の job の kanban のクロスビルドがコンパイルを見ている。
- `cmd/kanban/migrate.go`・`cmd/kanban/dispatcherstate.go`（`kanban migrate`）。前の形の kanban を移す口で、どの機能の道も打たない。`go test ./cmd/kanban/` と `tests/kanban.sh` が見ている。
- `internal/delegate/cmd.go`（`andon delegation grant` など）。オーナーが委譲を変える口で、機能の道は委譲を変えない。gate が委譲を読むところは `gt-route` が、どこで打ってもプロジェクトが決まることは `ow-anywhere` が `andon delegation show` で見る。`go test ./internal/delegate/` と `tests/andon-gate.sh` が見ている。
- `cmd/kanban/lock_windows.go`・`cmd/kanban/rename_windows.go`・`internal/spawn/tty_other.go`・`internal/signal/echo_other.go`。linux でない OS でだけ build されるファイルで、セルの andon と kanban には入らない。

`package/gh-skills.txt` は覆う。`boot.md` の「変えたら動かすパス」に載せた。
