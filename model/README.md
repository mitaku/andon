# model/ — 課題の一生のモデルと規則

課題 1 つの一生（kanban に入ってから片付くまで）を TLA+ で写したモデルと、その一生が守る規則です。検査器 [tla-ts](https://github.com/aidenybai/tla-ts) が、届く全部の状態で規則が成り立つかを調べます。決めた経緯は [ADR-0025](../docs/adr/0025-formal-model-in-repo.md) にあります。

モデルが確かめるのは設計（規則と動き）です。コードの退行は、今までどおり `tests/` の筋書きのテストが確かめます。モデルとコードを機械で照らすことはしません。モデルは Go のコードを読んで手で写したもので、写したコードの場所を行動ごとに書いてあります。

## 回し方

```sh
model/check
```

手元も CI（`.github/workflows/model.yml` の job `model`）も、この 1 つを打ちます。CI は main の push では毎回回し、PR では `model/` の下か `process/states/issue.yaml` かその workflow 自身を変えたときだけ回します（ADR-0079 決めたこと 4。結果はこの 3 つの入力だけで決まるためです）。`model/check` が `model/` の外から読むパスを足したら、同じ PR で workflow のパスの条件と `workflow_test.go` の `modelPRPaths` にも足します。足さないと `TestWorkflowModelCheckOnlyInModelJob` が落ちます。要るのは Node と npm だけです（バージョンは repo の `mise.toml`）。検査器は `package-lock.json` のとおりに一時の場所へ入れ、install のスクリプトは走らせません。モデルの写しも一時の場所で回すので、repo にも HOME にも書きません。

`model/check` は全体に時間の上限を持ちます。下の `--draft` も同じです。秒は環境変数 `MODEL_TIMEOUT` で渡し、既定は 1680（28 分）です。超えたら走っている検査を止め、理由の 1 行を出して終了コード 1 で終わります。CI の job の `timeout-minutes`（30 分）に当たった run は cancelled になり、dispatcher の CI の信号が飛ばすので、main の赤として届かないためです。

互いに独立な検査（モデルの写し・`REACH` の規則・壊した見本・下書きの口の確かめ）は、並べて回します。並べる数は環境変数 `MODEL_JOBS` で、既定は 2 です。検査器は 1 本で 5 GB 近くのメモリを使うことがあるので、増やすときは空いているメモリを見ます。出力は、並べても順に回したときと同じ順に出ます。1 本でも落ちたら新しい検査は始めず、走っている分を待ってから、落ちた理由を最後に出して終わります。

`model/check` が確かめること:

1. 本物のモデル（`IssueRules.cfg`）が規則を全部守り、どの状態からも先がある。モデルは 3 つの写しで調べる（下の「予約と取り込み」）。調べる規則は控え（`expected.txt` の `rule`）と同じ集合でなければならない（規則を設定から消すと落ちる）。規則には、検査器が調べるもの（`INVARIANT`）と、検査器が書いた状態の図を `reach.mjs` が読むもの（`IssueRules.cfg` の `\* REACH` の行）の 2 種類がある（下の「行ける」の形の規則）。
2. 状態の数が控え（`expected.txt` の `states` と `states-reserve` と `states-stacked`）と同じ。
3. 壊した見本（`broken/`）がどれも、控え（`expected.txt` の `broken`）に書いた規則の破れで落ちる。`REACH` の規則の見本は、`INVARIANT` を全部守ったうえで、その規則だけで落ちなければならない。見本の `BrokenNext` は、本物の `Next` の行動を並べるか、並べない理由を持つ（下の「壊した見本の Next」）。
4. モデルと課題の状態の定義（`process/states/issue.yaml`）が食い違わない（下の「issue.yaml と照らす」）。
5. 下書きを調べる口（下の「下書きを調べる」）が動く。手を入れていない写しは通る。dispatcher の取り込みを外した写しは、予約の写しで R25 の破れを出して落ちる。壊した見本を下書きとして渡すと、控えに書いた規則の名前を出して落ちる。状態の数が控えと違う写しでも、規則を守っていれば通り、飛ばした確かめの名前を書く。

2 と 3 は、検査器の誤りで「破れているのに通る」を見つけるための確かめです。

TLC で見比べるときは、TLC と同じ旗を受けるコマンドを `MODEL_CHECKER` に渡します（例: `MODEL_CHECKER="<java の絶対パス> -cp <tla2tools.jar の絶対パス> tlc2.TLC" model/check`。jar を絶対パスで渡すわけは下の「下書きを調べる」）。モデルと設定のファイルは TLC と共通です。

### 下書きを調べる

```sh
model/check --draft <フォルダ> [<モジュール>]
```

設計の段で、このモデルの写しに案を書き足して規則を確かめるときの口です（ADR-0038 決めたこと 13）。フォルダの直下の `*.tla` と `*.cfg` を一時の場所に写し、上と同じバージョンの検査器と、repo の `reach.mjs` だけを回します。モジュールの既定は `IssueRules` で、設定は `<モジュール>.cfg` です。調べる規則は、その設定の `INVARIANT` と `\* REACH` の行です。設定の `SPECIFICATION` が `Spec` で、写しに `ReserveSpec` の定義があれば、本物のモデルと同じく予約の写し（`SPECIFICATION ReserveSpec`）も回し、`StackedSpec` の定義もあれば積んだ課題の遅れの写し（`SPECIFICATION StackedSpec`）も回して、`REACH` は状態の図を合わせて読みます（下の「予約と取り込み」）。写しが 1 つだけのとき（壊した見本の `BrokenSpec` など）は、`REACH` の除く行動のうち、その写しで一度も起きないものを名前違いとして落としません（`reach.mjs` の `REACH_PARTIAL`）。

案を足した写しは、控えや対応表を直さない限り `model/check` のどこかで落ちます。そこでこの口は、控え（`expected.txt` の規則の集合と状態の数）・壊した見本（`broken/`）・状態の定義との照らし（`issue-map.txt` と `process/states/issue.yaml`）を飛ばし、飛ばしたことを出力の「飛ばす:」の行に書きます。規則を全部守り、どの状態からも先があれば終了コード 0 です。規則が破れたら、その名前と初めの状態から破れまでの並びを書いて 1 で終わります。渡したフォルダには書きません。設定に `CHECK_DEADLOCK` の行があると、先の無い状態の検査を切れてしまうので、値に関わらず断ります（引数なしのときも同じ）。

検査器 tla-ts 0.0.10 が回せる状態の数には上限があり、25 万前後で落ちます。状態の図を 1 本の文字列に書き出すためです。168,644 状態と 235,124 状態の写しは通りましたが、255,164 状態と 261,102 状態の写しは書き出しで `Invalid string length` を出して止まり、567,048 状態の写しはメモリが足りずに止まりました。効くのは状態の図の字の数なので、1 つの状態の変数が増えると、もっと少ない状態の数で落ちます。

上限に近い写しや上限を越える写しは、環境変数 `MODEL_CHECKER` に TLC を渡して回します。下書きの口も、`MODEL_CHECKER` があれば tla-ts の代わりにそのコマンドを回します（例: `MODEL_CHECKER="<java の絶対パス> -Xmx6g -cp <tla2tools.jar の絶対パス> tlc2.TLC" model/check --draft <フォルダ>`）。検査器は一時の場所で起動するので、jar は絶対パスで渡します。相対パスで渡すと `ClassNotFoundException` で落ちます。Java と TLC は image に入っておらず、pstack の statechart を使ったセルにだけ入ります（ADR-0038 決めたこと 14）。TLC では、280,340 状態の写し（予約の写しは 204,954 状態）がこの口で通りました。ただし `reach.mjs` も状態の図を 1 本の文字列で読むので、TLC で書き出せても、もっと大きい写し（567,048 状態など）は `REACH` の規則を読むところで落ちることがあります。

TLC で通すのは設計の段で案を調べるときだけです。repo に入れる写しは、引数なしの `model/check` と CI が tla-ts で回すので、tla-ts の上限の内に収めます（ADR-0038 決めたこと 8）。

状態の数を抑えるには、案を新しい行動として別に足さず、今ある歩み（行動）にまとめて写す手があります。280,340 状態だった案の写しは、こうして 187,076 状態に減りました（ADR-0083 分かったこと 5）。まとめると、間の状態とそこで割り込む行動が消えます。割り込みの窓が案の要のときは、まとめる前に、行動を別に足した写しを TLC で調べます。

実装の PR では、下書きの口ではなく引数なしの `model/check` を通します。

## ファイル

| ファイル | 中身 |
|---|---|
| `IssueLife.tla` | 状態の変数と行動（コマンド・dispatcher・オーナーの動き・gate が決めたあとの変化）。行動ごとに写したコードの場所 |
| `IssueRules.tla` | 規則 R1〜R26（`IssueLife` を読む。R7・R18・R20・R25・R26 は文で書き、確かめるのは `reach.mjs`） |
| `IssueRules.cfg` | 検査器の設定（調べる規則の並び）と、`reach.mjs` が読む `\* REACH` の行 |
| `reach.mjs` | 状態の図を読んで「行ける」の形の規則を確かめる（`check` が打つ。Node の標準だけ） |
| `issue-map.txt` | 対応表: 行動とコマンドの対応と、「モデルの外」と名指しする `issue.yaml` の行 |
| `conform.mjs` | 状態の図と `issue.yaml` を対応表で照らす（`check` が打つ。Node の標準だけ） |
| `next.mjs` | 壊した見本の `BrokenNext` を本物の `Next` と比べる（`check` が打つ。Node の標準だけ） |
| `expected.txt` | 調べるはずの規則・状態の数の控えと、見本ごとの落ちるはずの規則 |
| `broken/` | 直す前の動きに戻した見本（A-0002・A-0003・A-0006 で直した動きと、ADR-0032 決めたこと 8 で直す review-request の守りと、作業中へ戻る歩みが gate の問いを閉じる守りと、gate が新しい review の行で決めたときに前の行の問いを閉じる守り。ADR-0083 決めたこと 10）と、守りを外した見本（ADR-0034 決めたこと 3 の、マージの直前の読み直しと、閉じた PR の聞き直し。ADR-0042 決めたこと 19 の、ペインの答えの通知と、開いている問いだけに書く守り。ADR-0056 決めたこと 17 の、止める口が印を黄にする守りと、マージの直前に止めを読み直す守り。ADR-0067 決めたこと 16 の、前の課題が main に入ったあとの判定のやり直しと、積んだ PR のマージの守りと、前の課題が終わったことの知らせ。ADR-0068 決めたこと 18 の、gate が緑を書く前に予約を外す守りと、やめる片付けが予約を外す守りと、dispatcher の取り込み。ADR-0068 決めたこと 5 の、ruleset を戻したあとの判定のやり直し〈どの判定でも回し直さない見本と、列で取り込みを待つ approve だけで回し直さない見本〉。この 5 つは予約の写しの初めの状態で回す。ADR-0086 決めたこと 3 で外した、仕組みが働かない repo で遅れた PR を古い base として差し戻す守り。これも予約の写しの初めの状態で回す）。積む前からある見本は、前の課題の無い課題（`prev = "none"`）だけを見る（積んだ課題の動きは見本が壊したものに関わらず、状態の図が大きくなりすぎるため） |
| `check` | 入口 |
| `package.json`・`package-lock.json` | 検査器のバージョン |

## 壊した見本の Next

壊した見本は、本物の `Next` を写した `BrokenNext` で歩み、壊した行動だけを替えます。本物の `Next` にあとから足した行動が見本の写しから抜けると、見本は本物と別の動きを調べることになり、壊したものと別の理由で落ちたり、落ちなくなったりします。

そこで `model/check` は、検査器を回す前に `next.mjs` で見本ごとに `BrokenNext` と本物の `Next` を比べます。本物の行動のうち `BrokenNext` に並べないものは、見本の `BrokenNext` の上に `\* OMIT <行動> <理由>` の行で理由を書きます。理由は、壊した行動に替えた（`BrokenCancels` に替えた、など）か、並べると見本が別の理由で落ちる・落ちなくなる、のどちらかです。次のどれかなら落ちます。

- 本物の行動が `BrokenNext` に無く、その行動の `OMIT` の行も無い
- `OMIT` の行に理由が無い、同じ行動の `OMIT` の行が 2 つある
- `OMIT` の行の行動が本物の `Next` に無い、または `BrokenNext` に並んでいる（古い行）
- 本物の `Next` に無い行動を `BrokenNext` に並べていて、その行動を見本で定義していない（本物の `Next` から外した行動が見本に残っている）
- `BrokenSpec` が `BrokenNext` で歩まない
- `Next`・`BrokenNext` が `\/ <行動> \/ <行動> …` の形で読めない（TLA+ の予約語や、名前でない語がある）

定義の本文は、次に行の頭から書いた行（次の定義や `====`）の手前までです。空行や行の頭からの注釈をはさんでも、検査器と同じく続きとして読みます。

`model/check` は続けて、上の落ちる形ごとに見本か本物の写しを書き換えて `next.mjs` に渡し、どれも落ちることを確かめます。見本の写しでは、行動を 1 つ抜く・`OMIT` の行の理由を消す・`OMIT` の行の行動を並べる・`BrokenSpec` を `Next` で歩ませる・行動を予約語で包む・本物の `Next` に無い行動を並べる、を試します。本物の写しでは、`Next` から行動を外す・名前を替える・空行や注釈をはさんで行動を足す、を試します。

予約と取り込みの行動（`OtherPRMerges` など）は、`works` が `FALSE` の初めの状態（`Init`）から始める見本では起きませんが、並べておきます。本物の `Next` に合わせておけば、初めの状態を変えたときにも見本が本物と同じ動きを調べるためです。

## issue.yaml と照らす

`issue.yaml` は手で書く定義で、`andon issue …` はそこに無い移り方を断ります。モデルから作るのではなく、`model/check` が 2 方向で照らします（ADR-0025 決めたこと 6）。検査器が書き出した状態の図（`-dump dot,actionlabels`。TLC も同じ旗）を、`conform.mjs` が対応表 `issue-map.txt` を介して `issue.yaml` と突き合わせます。

- **モデル → issue.yaml**: 行動が `status` を動かすなら、その `from`・`to`・コマンドの行が `issue.yaml` にある。コマンドを `-` とした行動（端末が落ちる・gate の答えなど）は `status` を動かしてはいけない。
- **issue.yaml → モデル**: `issue.yaml` の行（`command` の「andon issue a・b」は a と b を 1 つずつ）は、モデルで起きるか、対応表の `outside` に理由つきで名指しされている。モデルで起きる行を `outside` に書いても落ちる。

`issue.yaml` に行を足したら、モデルに行動を足すか、`issue-map.txt` に `outside` の行を足すかを決めます。モデルに行動を足したら、`issue-map.txt` に `action` の行を足します。

## 規則

| 名前 | 中身 |
|---|---|
| R1 `R1_NoWorkerAfterCancel` | やめると決めた課題で、担当がまた動き出すことはない |
| R2 `R2_FixReachesSomeone` | gate が直しを返したら、担当か Chief of Staff のどちらかが必ずそれを知る |
| R3 `R3_CleanupIsWhole` | worktree を片付けたら、課題は done になっている（片付けは全部か無し） |
| R4 `R4_DoneMeansMergedOrCancelled` | done の課題は、マージしたか、やめると決めたものだけ |
| R5 `R5_NoWorkerWhenDone` | done の課題に担当は残らない |
| R6 `R6_NoReviewWithOpenQuestion` | 担当の問いが開いたまま review にならない |
| R7 `R7_MergeWithoutCancel` | 取り消しを使わずに届くどの状態からも、取り消しを使わずにマージまで行ける（ADR-0032 決めたこと 9）。閉じた PR を開き直す道も含む |
| R8 `R8_AutoMergeOnlyApproved` | dispatcher が自動でマージするのは、gate が approve と判定した head で、その時点で任されているものだけ（ADR-0034 決めたこと 3）。取り込みで動いた head は、gate が判定し直すまでマージしない（ADR-0068 決めたこと 9） |
| R9 `R9_OnlyWrittenAnswersReachWorker` | 担当に届く答えは、だれかが書いた答えだけ。ペインの答えは、Chief of Staff が通知 `answered` を読んでから届く（ADR-0042 決めたこと 19） |
| R10 `R10_OneAnswerPerQuestion` | 1 つの問いに、答えは 1 つだけ（会話の答えとペインの答えが重ならない。ADR-0042 決めたこと 19） |
| R11 `R11_NoRelayWithoutAnswer` | 答えの無い問いは、担当に届いたことにならない（ADR-0042 決めたこと 19） |
| R12 `R12_NoMergeBeforeGate` | repo の ruleset が印 `andon/gate` を必須にしていれば、gate が渡していない head も、止めている間の PR も、マージされない（オーナーのマージも dispatcher のマージも。ADR-0056 決めたこと 17） |
| R13 `R13_GreenOnlyWhenReleased` | 開いている PR の今の head の印が緑なのは、gate がその head を approve か needs_human と判定していて、止めていないときだけ（ADR-0056 決めたこと 17） |
| R14 `R14_NoAutoMergeWhileHeld` | dispatcher は、止めている PR を自分でマージしない（ruleset が印を必須にしていなくても。ADR-0056 決めたこと 17） |
| R15 `R15_NoMergeWhileStacked` | 前の課題の branch に載ったままの PR は、マージされない（オーナーのマージも dispatcher のマージも。ADR-0067 決めたこと 16） |
| R16 `R16_BehindIsNotReleased` | 前の PR 待ちと判定した PR には、緑の印が付かず、マージを渡したことにもならず、オーナーにマージを頼まない |
| R17 `R17_ApproveOnlyOnMain` | gate が approve と判定するのは、既定の branch に載った PR だけ |
| R18 `R18_RestackWithoutOwner` | 前の課題がマージされずに終わる場合を除き、届くどの状態からも、オーナーの判断も、だれかの push も、Chief of Staff の止めも借りずに、既定の branch に載った形まで行ける（「行ける」の形） |
| R19 `R19_NoGreenWhileStacked` | 前の課題の branch に載ったままの head には、緑の印が付かない |
| R20 `R20_ContinueAfterPrevEnds` | 前の課題がマージされずに終わっても、やめる口も、だれかの push も、Chief of Staff の止めも借りずに、既定の branch に載った形まで行ける（「行ける」の形） |
| R21 `R21_ToldOnlyWhenGone` | 前の課題がマージされずに終わったと Chief of Staff に知らせるのは、終わったあとだけ |
| R22 `R22_NoGateQuestionAtAutoMerge` | dispatcher が自分でマージするとき、gate の問いは残っていない（前の head の問いと前の review の行の問いは、gate が今の head で approve を決めたときに閉じている） |
| R23 `R23_ReserveMergesOnlySeen` | ruleset が印を必須にしていれば、予約でマージされるのは、gate が通した head（か、その取り込み）をオーナーが見て入れた予約だけ（ADR-0068 決めたこと 18） |
| R24 `R24_NoReserveAfterCancel` | やめた課題の PR に、予約は残らない |
| R25 `R25_MergeWithoutRebase` | 担当が衝突の無い rebase をしなくても、取り消しを使わずに届くどの状態からも、マージまで行ける。仕組みが働く repo で PR が遅れても、予約を受けた dispatcher が取り込ませ、gate が判定し直す。仕組みが働かない repo で PR が遅れても（積んだ課題が載せ替えたあとに遅れても）、gate は古い base を差し戻しの理由にしない（ADR-0086 決めたこと 3）。オーナーが ruleset を戻す道は数えない（「行ける」の形） |
| R27 `R27_NoGateQuestionWhileDoing` | 作業中（doing）の課題に、受け取られていない gate の問いは残らない（担当が作業中に戻した課題の問いは dispatcher が閉じる。ADR-0083 決めたこと 3・4・10） |
| R26 `R26_RegateAfterRulesetRevert` | オーナーが ruleset を戻して仕組みが働かない repo になったら、仕組みが働く repo として決めた、dispatcher が自分でマージする approve（needs_human と merge: person の approve は回し直さない。ADR-0086 決めたこと 3）は、取り消しもマージもせず、だれの push も Chief of Staff の止めも担当へ返すことも借りずに、gate がいまの ruleset で判定し直した形まで行ける（ADR-0068 決めたこと 5。「行ける」の形） |

### 「行ける」の形の規則

R7・R18・R20・R25・R26 のほかの規則は「この状態のときはこうなっている」の形で、検査器が状態 1 つずつ確かめます（`INVARIANT`）。R7 の「どの状態からも、マージまで行ける道がある」は状態 1 つの式では書けません。検査器の時相の性質（`PROPERTY`）は「どの道を進んでも」の形なので、これも「行ける道がある」は言えません。そこで、検査器が書いた状態の図を `reach.mjs` が読み、初めの状態から届く状態のそれぞれから、マージした状態まで道があるかを辿ります。

R7 の取り消しは、Chief of Staff のやめる（`ChiefOfStaffCancels`）と、gate を待たずにオーナーが先にマージすること（`HumanMergesEarly`）です。オーナーのマージは同じ動きを 2 つの行動に分けてあり、gate が決めたあと（approve で `merge: person`・needs_human の問いにオーナーが答えた）のマージ（`HumanMergesDecided`）は道に数えます。破れていると、`reach.mjs` は行けない状態のうち初めから一番近いものと、そこまでの行動の並びを書きます。

`IssueRules.cfg` の `\* REACH` の行は検査器にはコメントで、`check` が読んで `reach.mjs` に渡します。`reach.mjs` が読むのは 3 つの写しの状態の図を合わせたものです（図ごとに状態の番号を分けた、別々の図の和です）。形は `\* REACH <規則> <変数> = <値> EXCEPT <除く行動…>` です。状態の図は同じ 2 つの状態の間の移り方を 1 本にまとめるので、除く行動には、ほかの行動と同じ移り方にならないものを選びます。

## 変えるとき

- 課題の一生の動き（finish・resume・gate の返し方など、行動が写しているコード）を変えたら、`IssueLife.tla` の行動とコードの場所を直します。状態の数が変わったら、`model/check` を打って `expected.txt` の `states` を直します。
- `IssueLife.tla` の `Next` に行動を足したら、壊した見本の `BrokenNext` にも並べ、見本が控えの規則で落ちたままかを `model/check` で確かめます。並べると見本が別の理由で落ちる・落ちなくなるときは、並べずに `\* OMIT` の行に理由を書きます（上の「壊した見本の Next」）。
- 規則を足すときは `IssueRules.tla` に書き、`IssueRules.cfg` の `INVARIANT`（「行ける」の形なら `\* REACH` の行）と `expected.txt` の `rule` に名前を足します。
- `model/` のモデルは整数の演算を読み込んでいないので、写しに足す変数は数でなく真偽で書きます。数で書くと検査器が構文で落ちます。
- 流れの順や状態の移り方を変えるときは、実装の前にこのモデルに書いて `model/check` で確かめます（ADR-0032 決めたこと 9）。

## 直すときの作法

`model/` を直す担当の作法です。`AGENTS.md` から移しました（ADR-0078 決めたこと 16）。行は「決まり｜守らせるもの」の対で、`tests/agents-md.sh` が `AGENTS.md` と同じ形で見ます。作法を足すときは、この表に行を足します。

| 決まり | 守らせるもの |
|---|---|
| `model/` の壊した見本を直す・試すときは、`model/` と `process/` を一時の置き場に写し、写しの中で見本を書き換える。`model/check` は全体で 10〜15 分ほどかかり、worktree で裏に回している間は `.claude/hooks/tests-run-edit` が同じ worktree への書き込みを断る。見本 1 本は、`model/` の `*.tla`・`*.cfg`・見本を一時フォルダに集め、`IssueRules.cfg` の `SPECIFICATION Spec` を `BrokenSpec` に替えた `<見本>.cfg` を置いて `model/check --draft <フォルダ> <見本>` に渡すと、破れた規則の名前が数十秒で出る（終了コード 1 になる）。 | 一部だけ。引数なしの `model/check` が、見本ごとに控え（`model/expected.txt`）の規則の破れで落ちることを見る。手で試す手順は見ない。 |
| `model/IssueLife.tla` の `Next` に行動を足すときは、`Next` の最後の行を「`ReserveMergesEarly \/ Done`」で終えたままにする（足す行動はその前に置く）。`model/check` の自己確認が sed でこの形の行末を書き換えるためで、`model/check --draft` は自己確認を飛ばすので気づけない。壊した見本の `BrokenNext` も同じ並びにする。 | 一部だけ。引数なしの `model/check` が、`Next` の行末がこの形でないと「写しを書き換えられない」で落ちる。`BrokenNext` は `model/next.mjs` が行動の抜けを見る。見本ごとの `BrokenNext` の最後の行がこの形かは見ない。 |

## gate が決めたあとの変化

gate が決めたあとに起きる 3 つの変化を、行動として入れてあります（ADR-0034 決めたこと 3）。

| 行動 | 中身 |
|---|---|
| `HeadMovesAfterGate` | gate が approve か needs_human を決めたあとに、PR の head が動く（担当かオーナーが push した）。PR が閉じている間の push も入る |
| `PRClosesOrReopens` | オーナーが PR をマージせずに閉じる・閉じた PR を開き直す。`andon issue settle` が聞き直して知る |
| `MergeSettingChanges` | issue.yaml の `merge` か委譲の `merge` が変わる。モデルは 2 つを「任されている」の 1 つ（`mergeAuto`）にまとめた |

gate の答えを捨てて回し直すのは、gate の 3 つの行動の始まりの 1 つ（`Regate`）にまとめました。オーナーが ruleset を戻したあとの回し直し（`lost`）もここに入れました（下の「予約と取り込み」）。コードでは、読み直しが通らない巡と、base が動いて `gh pr merge` が通らなかった巡は決めたことを書かずに終わり、次の巡で gate が決め直します。モデルはその 2 歩を 1 歩にしています。dispatcher が自分でマージする approve は、マージの直前に head と任されているかを読み直し、通ったときだけマージします（`DispatcherMerges`）。

## 印と止め

gate の印 `andon/gate`（`mark`）と、Chief of Staff の止め（`hold`。issue.yaml の予約キー）を入れてあります（ADR-0056 決めたこと 17）。`required` は repo の ruleset が印を必須にしているかで、初めにどちらかに決まり、途中で変わりません（オーナーが ruleset を戻す動き〈下の「予約と取り込み」〉も、印の必須は変えません）。`rel` は gate が今の head を渡した（approve か needs_human と判定した）か、`badMerge` は渡していない head か止めている間の PR がマージされたかです。

| 行動 | 中身 |
|---|---|
| `ChiefOfStaffHolds` | `andon issue hold`。hold を書き、今の head の緑を黄にしてから返る。gate が決めたあとなら判定を捨てる（コードでは次の巡の `holdDecision` が捨て、その間のマージは直前の読み直しが断る） |
| `ChiefOfStaffUnholds` | `andon issue unhold`。印は書かず、次の巡で gate が回り直して書く |
| `DispatcherAlignsMark` | dispatcher が PR を読むとき印を揃える。止めているのに緑なら黄に、doing に戻った課題の緑は赤に |

R8 は、dispatcher がマージした状態で、gate の答えと head と設定を確かめます。マージしたあとは、head は動かず、PR も閉じず、設定の変更も入れていないので、マージした時点の値がそのまま残ります。

## gate の問い

gate が needs_human で出す問い（from: gate）を `gq` で持ちます。`none` は受け取られていない問いが無い、`head` はいまの head について出た問いがある、`old` は前の head について出た問いがある、です。どの head の問いかは、コードでは問いの事実のgate の記録の行から読みます（`gate.QuestionHead`）。gate の問いを受け取るのは dispatcher だけで、オーナーが答えても受け取りにはなりません。

| 行動 | 中身 |
|---|---|
| `GateAsksHuman` | 前の head の問いと前の review の行の問いを閉じてから、いまの head の問いを出す（`head`） |
| `GateSaysFix`・`GateApproves`・`GateSaysBehind` | gate が今の head で決めたので、前の head の問いを閉じる（`old` から `none`。`GqAfterDecide`）。gate の判定が無い状態（新しい review の行）から決めたときは、前の行で出たいまの head の問いも閉じる（`none`。ADR-0083 決めたこと 8）。取り込みの head（`updated`）と、ruleset を戻したあとの回し直し（`lost`）では、いまの head の問いも閉じる |
| `WorkerPushes`・`WorkerRebasesSamePatch`・`HeadMovesAfterGate`・`WorkerRestacks` | head が新しくなるので、いまの head の問いは前の head の問いになる（`head` から `old`。`GqAfterPush`） |
| `WorkerTakesRebase`・`WorkerTakesFix` | 担当が `kanban start` で doing に戻る。dispatcher が 1 分以内に gate の問いを閉じる歩みを、同じ歩みにまとめる（`none`。ADR-0083 決めたこと 4・10） |
| `WorkerReturnsAtOnce` | 担当が doing に戻し、dispatcher が問いを閉じるより先に `andon issue submit` で review へ戻る 2 歩を 1 歩にまとめる。問いと印は動かさない（`review` のまま、gate の判定を無しに戻す） |
| `WorkerReady` | `andon issue submit` は gate の問いを head に依らず数えない（ADR-0083 決めたこと 7）。doing の課題には問いが残らないので、守りに `gq` を入れない |
| `SettleFinishes` | オーナーがマージしたので、gate の問いを閉じてから片付ける |
| `ChiefOfStaffHolds` | gate が決めたあとに止めると、判定を捨てて gate の問いを閉じる |

`ChiefOfStaffCancels` は、gate の問いが残っていれば finish が断るので歩みません。見本 `BrokenGateQuestionStaysWhileDoing` は、作業中へ戻る歩みが問いを閉じない（ADR-0083 の直しの前の）動きで、R27 で落ちます。見本 `BrokenNoCloseStaleGate` は、gate が新しい review の行で approve を決めても前の行で出たいまの head の問いを閉じない動きで、担当が head を変えずに戻ってから設定が変わって approve になると、問いが残ったまま dispatcher がマージし、R22 で落ちます。

## 積んだ課題

前の課題の PR の branch の上で起動する課題（ADR-0067 決めたこと 16）を入れてあります。モデルは課題 1 つの一生なので、前の課題はその PR の状態だけを変数で持ちます。`base` はこの課題の branch が載っている所（`main` か、前の課題の branch の `prev`）、`prev` は前の課題の PR（`none`・`waiting`・`merged`・`gone`）、`prevTold` は前の課題がマージされずに終わったことを Chief of Staff に知らせたかです。起動（`ChiefOfStaffStarts`）は、前の課題が main に入っていなければその branch の上に載せます。approve・オーナー待ち・dispatcher のマージ・オーナーのマージは、既定の branch に載った PR だけに起きます。

| 行動 | 中身 |
|---|---|
| `GateSaysBehind` | gate が前の PR 待ち（`behind`）と判定する。印は黄。CI の結果が無い head にも起きる |
| `WorkerRestacks` | `andon issue restack`。担当が既定の branch の先へ載せ直し、PR の向き先を既定の branch にする |
| `PrevMerges` | 前の課題の PR が main に入る。`Regate` が、前の PR 待ちの判定を捨てて回し直す |
| `PrevEnds` | 前の課題がマージされずに終わる |
| `GateTellsPrevGone` | 前の課題が終わったことを、dispatcher が Chief of Staff に知らせる |
| `ChiefOfStaffContinuesWithoutPrev` | 知らせたあと、オーナーの答えで Chief of Staff が担当へ返す |

待つ相手（`after`）と kanban の守り、3 つ以上積んだ列の 2 つ目から上、オーナーが draft を外して積んだ PR を前の課題の branch へマージすることは、モデルの外です（受け入れ条件の筋書きのテストで見る）。

## 予約と取り込み

仕組みが働く repo（ruleset が base の最新と印 `andon/gate` の両方を求め、マージの方式が rebase でない repo）で、オーナーが GitHub でマージを予約し、遅れた PR に dispatcher が main を取り込ませる動き（ADR-0068 決めたこと 18）を入れてあります。`works` は仕組みが働く repo か（初めに決まり、オーナーが ruleset を戻すと働かない repo に変わる）、`behind` は PR が既定の branch より遅れているか、`resv` はオーナーの予約（`none`・`seen`〈gate が通した head かその取り込みを見て入れた〉・`other`）、`updated` は今の head が gate の通した head に main を取り込んだだけで、gate がまだ判定し直していないか、`resvMerged` は予約で GitHub がマージしたかです。`lost` は、いまの gate の、dispatcher が自分でマージする approve を仕組みが働く repo として決めたあとに、オーナーが ruleset を戻したかです（needs_human と merge: person の approve は回し直さない。ADR-0086 決めたこと 3）。dispatcher が gate を回し直すまで真です。

積んだ課題の動きと合わせると状態が検査器の扱える数を超えるので、モデルは 3 つの写しで調べます。積んだ課題の写し（`Spec`）は `works` を偽にして、予約と取り込みの動きを起こしません。遅れ（`OtherPRMerges`）は前の課題の無い課題だけに起こし、仕組みが働かない repo で遅れた PR を見ます（ADR-0086 決めたこと 3）。予約の写し（`ReserveSpec`。設定は `IssueRules.cfg` の `SPECIFICATION` だけを替えたもので、`check` が作る）は前の課題の無い課題（`prev = "none"`）だけを見て、`works` は真と偽の両方から始めます。積んだ課題の遅れの写し（`StackedSpec`。同じく `check` が作る）は積んだ課題（`prev = "waiting"`）だけを見て、載せ替えて既定の branch を向いたあとに遅れる動き（`OtherPRMergesStacked`）を起こします。状態の数を収めるため、止める（`ChiefOfStaffHolds`・`ChiefOfStaffUnholds`）とやめる（`ChiefOfStaffCancels`）は起こしません。規則はどの写しでも同じものを調べます。状態の定義との照らし（`conform.mjs`）は、`Next` で歩む `Spec` と `ReserveSpec` の図で見ます。

| 行動 | 中身 |
|---|---|
| `OtherPRMerges` | ほかの PR が main に入って、PR が遅れる。仕組みが働かない repo でも起きる（積んだ課題を除く） |
| `OtherPRMergesStacked` | 積んだ課題が載せ替えて既定の branch を向いたあとに、ほかの PR が main に入って遅れる（`StackedSpec` だけ） |
| `OwnerReserves` | オーナーが予約する。緑の印の付いた head か取り込みの head を見て入れたものは `seen` |
| `DispatcherDropsReserve` | dispatcher が、doing に戻った・止めている・差し戻した課題の予約を外す |
| `DispatcherUpdates` | dispatcher が、予約のある遅れた PR か、dispatcher が自分でマージする approve（`merge: auto`）の遅れた PR の、gate が通した head に main を取り込ませる。報告とレビューと gate の問いは引き継ぎ、CI は走り直し、印は外れ、gate が回し直す（`Regate`） |
| `ReserveMergesDecided`・`ReserveMergesEarly` | GitHub が予約どおりにマージする。gate が決めたあとと決める前に分ける（R25 は決める前のマージを道に数えない） |
| `OwnerRevertsRuleset` | オーナーが ruleset を戻し、仕組みが働かない repo になる。review で approve か needs_human を決めたままなら `lost` にし、dispatcher が gate の問いを閉じて同じ head で回し直す（`Regate`。コードは `internal/issue/merge.go` の `guardLost`） |

gate は初めて通す head に緑を書くとき、`seen` でない予約を外します（`GateApproves`・`GateAsksHuman`）。取り込みの head で前と同じ判定を決め直したときは外しません。取り込みでない head の動き（push・rebase・restack・gate のあとの動き）は、それまでの予約を `other` にします。取り込みの head で前と違う判定を決めると、報告の commit を指す gate の問いを閉じます。

ruleset を戻す動きは、働く repo から働かない repo への 1 回だけを写しています。印の必須も外す戻し方は、状態の数を検査器が扱える大きさに収めるために入れていません（`required` は変えない）。働かない repo が働く repo に変わる動きは、そのあとの判定を今の守りで決めるので回し直す対象が無く、入れていません。dispatcher が ruleset を読み直すのは 1 分に 1 回です。読み直すまでの間は、`lost` が真の状態で表します。この間に、オーナーのマージと予約による GitHub のマージは起きえます。遅れ（`behind`）は戻したあとも残し、マージの行動は遅れを「仕組みが働く repo で遅れている」の形で見ます。遅れた PR で列に置いた approve（`merge: auto`）は、`gh pr merge` を打たずに決めたことを残すので、回し直すきっかけは取り込みか head の動きか ruleset を戻したことだけです（`Regate` のいつでも回し直せる approve から除く）。働かない repo では取り込みも打たれないので、ruleset を戻したあとはこの回し直しでしか動きません。

既定の branch か ruleset が読めない（権限・404・形が違う）巡は、コードは働かない repo に変わったと読まず、回し直さずに次の巡で聞き直します（`gate.RepoReserve` の `Read` と `internal/issue/merge.go` の `RulesetLost`）。読めない巡は何も変えないので、モデルには入れていません。続けて読めない巡を数えて 10 回目に Chief of Staff へ通知 `gate` を届けること（merge の記録の `rules_unread`）も、課題の状態を変えないので入れていません。gate が判定できずに決めた needs_human（記録に `reserve_update` が無い）は、コードでは回し直しませんが、モデルは `lost` に含めます。

衝突する取り込み、列の中のほかの PR と main の検査が落ちている間の待ち、Chief Engineer の文書の PR、gate が予約を読んでから緑を書くまでの間、base の最新だけを求めて印を必須にしていない repo は、モデルの外です（ADR-0068 決めたこと 18 の細部。受け入れ条件の筋書きのテストで見る）。

## モデルが省いたもの

- 課題は 1 つ、PR も 1 つです。レビューの回（round・`review_rounds`・extra）、`queued`、PR の無い課題（調べる課題・Chief Engineer・トリアージ・オーナーの課題）、レビュアーの子課題そのものの一生は入れていません。
- commit は「いまの head」と「それより古いもの」の 2 つだけを見ます。古い commit が何本あっても 1 つにまとめ、動いているレビュアーは見ている commit の集まり（`reviewing`）で表します。CI は head の 1 つの状態（`ci`）で、job ごとの区別はありません。担当が push するのは直すことがあるとき（CI が落ちた・Must fix・gate の直し）だけです。
- レビューの結果は、Must fix 以上があるかどうかだけです（`result`）。レビュアーの指摘を担当が見送る道、gate が同じ head で 2 度目の Must fix をオーナーに回す道は、gate の答えを選ぶ自由さ（fix・needs_human）にまとめました。
- 二重に走らない守り（dispatcher の lock・控え）、gate の rate limit、GitHub に聞く間隔（1 分に 1 回）は入れていません。gate の wait は「CI が走っている間は approve しない」で表します。通知の配達は「Chief of Staff に届いた」の 1 ビットです。
- gate の問い（from: gate）は、受け取られていないかと、どの head について出たかだけを持ちます（`gq`。下の「gate の問い」）。答えの中身と、だれが答えたかは入れていません。gate が判定できずに出す問い（事実にgate の記録の行が無く、head を読めない問い）も入れていません。コードでは、submit は gate の問いを head に依らず数えずに通し、settle は doing の課題の問いを閉じ、merge は課題が今の review の行に入るより前（kanban の履歴の行の順）に出たものを閉じるので、モデルの今の head の問いと同じに動きます。
- 担当が作業中に戻してから dispatcher が gate の問いを閉じるまでの間（1 分ほど）は写していません（ADR-0083 決めたこと 10）。この間に gate の問いを読むのは、Stop フック（1 度だけ待ちと読む。ADR-0083 決めたこと 6）と、止まった担当の判定と、`andon issue finish`（やめるとき。問いが残っていれば断る。dispatcher が閉じたあとに打ち直せば通る）です。gate の判定と問いを置く間（同じ巡の中の数秒）に担当が作業中へ戻す競り合いも写していません。コードでは、作業中のままなら settle が閉じ、review へ戻っていれば merge が問いを置いたあと履歴を読み直してすぐ閉じます。PR の無い報告の課題に残った gate の問い（dispatcher が settle を打たない）と、dispatcher がマージしたあと片付けそこねた問いも写していません。
- gate の問いを閉じる操作（`kanban received`）の失敗は入れていません。コードでは、approve の巡で前の head の問いを閉じるのに失敗しても、記録して先へ進み、同じ巡で自分でマージします。そのあとの片付け（finish）は、dispatcher がマージした head（gate の記録の `merged`）について前の head の問いを閉じ直してから問いを数えるので、閉じ直せれば片付きます。規則 R22 はこの失敗の無い道だけを見ています。
- resume は 1 つの死に 1 回までですが、モデルは毎回起こし直します。worktree に commit していない変更があると finish・settle が止まる道も省きました。
- 「いつか必ず片付く」の形の規則（公平さの仮定が要るもの）は置いていません。
