<p><picture><source media="(prefers-color-scheme: dark)" srcset="assets/logo/dispatcher-mark-dark.svg"><img src="assets/logo/dispatcher-mark.svg" alt="dispatcher の記号" height="64"></picture></p>

# dispatcher の設計

- 状態: **設計**（2026-11-05 起草）。実装は P3b（通知だけ）・P6a（インナーループ）・P6b（フックと離席時の送り）で入る（[design.md](design.md) §5.2）。P6a のインナーループと P6b のフック・離席時の送りは実装済み（`andon dispatcher run`・`andon dispatcher drain`・`andon issue stop-check`・`package/hooks/`。決定は [decisions.md](decisions.md) §13・§15）。①②の効きと③の離席の判定は本物の Claude Code での実測が残る（P7）。§2.2・§2.3 の kanban と端末の状態からの拾い（P3b の通知の元）も実装済み（`internal/dispatcher/pickup.go`）。§2.1 の `kanban tick` も入った（1 巡の 3 と 4 の間。[decisions/2026-11-11-dispatcher-runs-kanban-tick.md](decisions/2026-11-11-dispatcher-runs-kanban-tick.md)）。
- この文書が dispatcher の設計の正。前の設計（仮設の工場の通知の係）は記録として向こうに残る（相談 F8 の回答。[decisions.md](decisions.md) §7）。読んだものは末尾の「出典」。
- 語は [design.md](design.md) §0.1。機械が読む形（通知の JSON・控え・フック・端末のラベル）の正は [contract.md](contract.md) と `schema/` で、この文書はそれを**なぜその形か**と**いつ何をするか**で説明する。食い違えば contract.md と `schema/` が正。

---

## 0. 一言で

**dispatcher は、セルに1つ常駐して kanban と端末を周期で回り、拾ったことを Chief of Staff に届け、決まった次の工程を起動するプログラム。判断はしない。**

出典は TPS の水すまし（design.md §1.7）: 決まった経路を決まった周期で回り、各工程に部品を届け、できたものを引き取る。工程を知っていて、通るたびに異常に気づく。dispatcher も同じで、**次に何が起きるべきかが決まっている所だけ**を動かし、決まっていない所は通知か問いにしてオーナーと Chief of Staff に渡す。

| する | しない |
|---|---|
| kanban の履歴（`log.jsonl`）・ready の差・端末の状態を拾う | 拾ったことの意味を判断する（検収・優先・次の課題） |
| 通知を JSON で積み、Chief of Staff に届ける（§3） | 担当の画面の文を通知に入れる |
| レビュアーを起動する・gate を回す・マージして片付ける・オーナーがマージした PR を拾って片付ける（P6a。§5・§2.7） | gate の決定を覆す・追加のレビューを起動するか決める・問いに答える（自分が出した gate の問いを、オーナーがマージした事実で閉じるのは除く。§2.7） |
| kanban の CLI と command（`andon issue …`・`andon issue gate`）を打つ | kanban のファイルを直接書く |
| 自分の控え・ログ・Chief of Staff への送り・`news.replied` のラベルを書く | オーナーを呼ぶ（灯りをつけるのは問いとレベル C だけ。design.md §1.3） |

---

## 1. なぜ1つの係にまとめるか

前の工場では、担当が終わったときに自分で `hc send` で Chief of Staff に知らせていた。オーナーが Chief of Staff の入力欄に長い文を書いている間にその知らせが届き、書きかけの後ろに貼られて一緒に送られた（2026-11-03）。hcの `--if idle` では守れない——オーナーが打っている間も Chief of Staff の状態は `idle` だから。

そこで形を3つ決めた（[decisions.md](decisions.md) §6。2026-11-03）:

1. **担当は Chief of Staff に打ち込まない。** 報告・レビュー入り・問いは kanban に書くだけ（`andon issue report`・`review`・`ask`）。担当は `--no-notify` で起動し、止まった・終わったは dispatcher がhcから拾う。
2. **Chief of Staff に打ち込むのは dispatcher だけ。** 書き手が1つなら、入力欄が空になるのを待つ守りを1か所に置ける。（2026-11-11 からは dispatcher も入力欄へ打たない。守りでは窓がゼロにならなかったため。§4.3）
3. **kanban から拾う。** 担当が言い忘れても、kanban に書いた時点で失われない。

Andon ではこれに、ターンの切れ目で渡すフック（§3 の経路①②）を足す。打ち込み（経路③）はオーナーが離れているときだけの残りの口になり、書きかけに貼り付く危険は「離席の判定が外れたとき」だけに縮む。

---

## 2. 何を拾うか

### 2.1 見回り

- セルの各プロジェクトの kanban を回る。**動いている課題（`doing`／`review`）も届ける待ちも無ければ1分ごと、どちらかがあれば5秒ごと**（仮の値。コードの定数で、設定では替えられない）。
- プロジェクトの Chief of Staff（`config.yaml` の `chief_of_staff`）の端末が生きていない間（**留守**）も、その kanban は回す。止めるのは配る段（§2.1.1 の 4d・6）だけで、拾う・記録する・コマンドを打つ段（`kanban tick`・レビュアーの起動・gate とそのあとのマージと片付け〈委譲の範囲の中〉・オーナーのマージの拾い・影響・手直し・`andon signal collect`）は同じ判定で回し、届ける通知は `Pending` に積む（[ADR-0017](adr/0017-process-definitions.md) 決めたこと 8）。留守に入ったときはログへ1行（kanban・宛先・理由。同じ理由が続く間は繰り返さず、戻ってまた留守になったら出し直す）。
  - 留守の始まりは控えの `Away` に持つ（`since`。留守の間に積んだ通知の数を `count` に、**置き換えの前の数**で数える）。戻ったと見た巡で `until` を書く。留守の間に何も積まなかったら、戻った巡で消す。
  - 戻った最初の `<news>` は今と同じ1通で、先頭に「留守の間（`since`〜`until`）に N 件」の1行が付く（経路①②の `drain`。経路③の待ち役は合図だけなので、そのターンの終わりに①で付く）。付けたら `Away` を消す。要約はしない（Chief of Staff は起動したときに kanban を自分で読む）。
  - 留守と見るのは、hc が端末を無い（`not_found`）・live でないと答えたときだけ。`hc get` が一時に落ちた巡は留守にせず（`Away` を変えない）、留守と取り違えないよう、その巡はその kanban を回さない（ログに1行。同じ理由に1回。次の巡で確かめ直す）。
  - `chief_of_staff` が設定に無い kanban は、今どおり丸ごと飛ばす（留守と区別する。飛ばし始めたときにログへ1行〈kanban・理由〉と `herdr notification show` を1つ）。
- 端末に出すログは1行ずつで、頭に秒までの時刻（RFC 3339）が付く。時刻は kanban の `config.yaml` の `timezone` で、無ければ UTC。kanban に属さない行は UTC。機械が読む記録（控え・`log.jsonl`・`recorded.jsonl`）には付けない。例:
  `2026-11-12T16:05:09+09:00 andon dispatcher: andon: A-0050 のレビュー（2 回目）を A-0050-r2（t15y）で起動した`
- 1 巡ごとに `kanban tick` を 1 回打つ（ルーチンの `schedule` が来たものを課題にする。置き場は §2.1.1 の 3a）。その前に、前の振り返りのあとに片付いた担当の課題が設定の件数に達していれば `kanban routine run retro` を打つ（件数のきっかけ。§2.1.1 の 3a）。続けて、枠が空いたままなら、トリアージと振り返りのルーチンを線の上で撃ち、`idle_hours` を持つルーチンを時間の上で撃ち、起動されないまま残った課題を Chief of Staff に知らせる（空きの段。§2.13）。kanban の CLI の仕事を、周期を持つ dispatcher が代わりに起動するだけ。打つのは dispatcher だけで、cron は置かない（§7.2 #8）。Chief of Staff の留守の間も打つ（足した課題の `ready` は待ちに積む）。
- **初めて見る kanban**（控えが無い）は、通知の元（§2.2・§2.3）について今の ready と `log.jsonl` の位置を控えるだけで送らない（過去の出来事を一度に流さない）。
  ただし `doing` の課題の今の `review_request`（§5）は拾う。commit が PR の head と同じことを確かめてから起動するので、過去の出来事ではなく、いま止まっている工程だから（dispatcher が止まっている間に出たレビュー依頼を取りこぼさない。2026-11-06 の P7）。
  二重に起動しない守りは控えではなく kanban で持つ: その commit のレビュアーの子課題がもうあれば引き継ぐ（§5 の「二度起動しない」）。

### 2.1.1 1 巡の順序（固定）

見回りの1巡は、プロジェクト（`projects/*` を名前順）ごとに、次の順で打つ。**順は約束**で、変えるときはこの表と `internal/dispatcher/dispatcher.go` の `pass` を一緒に直す（前の `one_pass` の固定順を持つ shepherdr〈MIT〉の scheduler と同じ考え。出来事の扱いを順から決められる）。

| # | 段 | 何をする | 読み・書き |
|---|---|---|---|
| 0 | 留守か | `chief_of_staff` が設定に無ければこのプロジェクトは**丸ごと飛ばす**（下の段も回らない）。Chief of Staff の端末を `hc get` し、無ければ**留守**（配る段 4d・6 だけ飛ばし、ほかは回す。§2.1） | 読むだけ |
| 1 | 控えの lock | `drain`（フック）と控えを取り合わないよう、控えの lock を巡の終わりまで持つ | — |
| 2 | 控えを読む | 控え（初めてなら「初めて見る kanban」＝`first`）を読む。留守なら `Away` の始まりを、戻ったなら終わりを書く（§2.1） | 読むだけ・控えに書く |
| 3 | kanban を1回だけ読む | 課題の一覧と `log.jsonl` の全行を**この1回だけ**読む。以降の段はこの写しを使う | 読むだけ |
| 3a | ルーチンを撃つ（`tick`） | 先に**件数のきっかけ**を見る。前の振り返りが集めたあとに片付いた担当の課題（次の振り返りが全文で読む束。境目と選び方は `andon retro collect` と同じ〈[contract.md](contract.md) §20〉。期間は直近 7 日。100 件の切りは無い）を 3 の写しから数え、`project.json` の `chief_of_staff.retro_every`（既定 25。[contract.md](contract.md) §11）以上なら `kanban routine run retro` を 1 回打つ。ルーチン `retro` が kanban に無い・読めない・`paused: true` のとき、または `routine: retro` の課題が片付かずに残っているときは、数えも撃ちもしない（kanban は撃ち損ねのたびに履歴へ 1 行を書くため）。撃ったらログに 1 行（数と件数と kanban の返事）。続けて**空き**を見る（`idle_minutes` ごと。枠が 2 回続けて空いていれば、トリアージと振り返りのルーチンを線の上で、`idle_hours` を持つルーチンを時間の上で、空いた枠の数まで撃ち、`idle` を積む。同じ巡で件数のきっかけが撃っていれば、空きの振り返りは撃たない。Chief of Staff の留守の間は見ない。§2.13）。続けて `kanban tick` を 1 回打つ。件数で撃った巡に振り返りの `schedule` の時刻が来ても、kanban が `open` で撃ち損ねにする（足されない。[ADR-0039](adr/0039-retro-scale-with-flow.md) 決めたこと 8）。足した課題は 3 の写しに無いが、4a の `ready` の差で同じ巡に拾う。初めて見る kanban（前回の ready が無い）は、撃つ前の ready を先に控え、件数と `tick` が足した分だけを拾う（過去の ready は流さない。届けるのは次の巡の 6）。失敗（読めないルーチン・lock が取れない）はログに 1 行で、巡は止めない（§2.1）。件数のきっかけの失敗と、`project.json` が読めずに既定で数えたことは、同じ理由が続く間は 1 行だけ | kanban に書く（kanban の CLI） |
| 4 | 通知の元を拾う（`collect`） | 次の a→b→c の順に、届ける通知は `Pending` へ積み、記録だけの通知は記録の置き場に1行足す（§2.2・§2.3・§3.2。4〜5c で出る通知はどれも同じ） | 控えと記録に書く |
| 4a | ready の差 | `kanban ready --json` を前回と比べる（`ready`） | |
| 4b | `log.jsonl` の続き | 前回の位置から（`report`・`review`・`asked`・`answered`）。Chief of Staff 自身の行は飛ばす。問いが答え済みになった行は、書き手が端末（`terminal:` で始まる）でないときだけ `answered` にする（§2.2）。dispatcher 自身が出した問いの行（`by` が `terminal:dispatcher`）は、出した巡で積んだ印があれば `asked` にしない（§2.2）。`{"status": "done"}` は誰の行でも控えの `Impact` と `Corrections` と `Outcomes` に積み、その課題を理由に止めている課題（予約キー `hold`）がまだ止めていれば、止めた課題ごとに `hold` を積む（§2.5・§2.6・§2.12。[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 7） | |
| 4c | 止まった担当 | `doing` の担当を `hc get`。最初のメッセージの送り直し・プロバイダに切られたときの「続けて」（§2.4）・端末が Gone なら `andon issue resume`（§2.9。`resumed`）・`blocked`／`error`／`finished`／`stalled`。続けて、実働が見込みを超えた担当の課題（§2.10。`estimate`。担当には打たない） | 端末に打つことがある・端末を起動することがある |
| 4d | 切られた Chief of Staff | Chief of Staff の端末を `hc get`。プロバイダに切られて止まっていれば、ログに1行（打たない。§2.4）。留守なら端末が無いので何もしない | ログだけ |
| 4e | 外の信号 | `andon signal collect --due` を打つ（出所と repo の組ごとに `project.json` の `signals[].every` 分〈既定 10〉に1回だけ読む。読むかは collect が信号の記録の `read_at` で決める。gh の上限で gate を止めている間〈控えの `GHReset`〉は打たない）。続けて信号の記録のうち届けていない `now` の信号（`active` で `delivered_episode` < `episodes`）を `signal` で積み、控えを保存してから1件ずつ `andon signal mark-delivered` で届けたと書く（§2.2.1。初めて見る kanban でも積む） | 信号の記録に書く（`andon signal` の口）・控えに書く |
| 4f | memory の量 | セルの auto memory の置き場（`<ANDON_WORKSPACE>/memory`）の件数を数え、線（30 件）を超えたら `memory` を1度積む（§2.11。初めて見る kanban でも積む。セルに1通） | 控えに書き、保存のあとで memory の記録に書く |
| 4g | 前のタグからの変更の数 | 30 分ごとに、`config.yaml` の `repos` ごとに origin の既定の branch を取り直して一番近いタグを見つけ、そのあとにマージされた PR の数を GitHub の検索で数え、線（50 本）の倍に達した段ごとに `version` を1度積む（§2.15。初めて見る kanban でも積む） | 控えに書く。checkout の `refs/remotes/origin/<既定の branch>` を取り直す |
| 5a | 返したレビュアーの片付け | 報告を返したレビュアーの課題（`review` に返して 10 分たち、`agent` の端末が無いかターンを終えて `idle`・`done` のもの。端末を見るのはレビュアーごとに 1 分に 1 回。打つ直前に課題の一覧を読み直して確かめる）に `andon issue finish` を打つ（§2.18）。5 より前に打つ（後に打つと、同じ巡の merge の finish が先に片付けたレビュアーに、写しの `review` のまま打ってしまう）。失敗はログに 1 行で、巡は止めない | kanban・端末に書く |
| 5 | 課題ごとの工程 | 一覧の順に1課題ずつ。**`doing` で `review_request` があれば**レビュアーを起動する（`review-requested`）、**`review` なら `andon issue merge` を打ち**（gate を回す・`gate`・マージと片付け・`fix`・問い。返った通知を積む。§5 の P6a）、**続けてオーナーがマージしたかを見る**（`doing` でも `review` でも、`report.json` に `pr` があれば `andon issue settle` を打ち、返った通知を積む。GitHub に聞くのは settle が PR ごとに1分に1回だけ。settle は同じ読みで、開いている PR の印〈`andon/gate`〉を課題の状態に揃える。§2.7）。打っても答えが変わらない間は、merge も settle も打たない（下の「課題ごとの command を打たない間」）。レビュアー・repo の無い課題・`deliverable: candidates` の課題は飛ばす（§5 の P6a）。Chief Engineer の課題はレビュアーの起動と gate を飛ばし、`review` と `doing` のときにオーナーがマージしたかを見る（片付けるのは `review` のときだけ。§2.7） | kanban・端末に書く |
| 5b | マージのあとの影響 | 控えの `Impact` の課題ごとに `andon issue impact` を1回打ち、影響のある課題があれば `impact` を積む（§2.5）。担当には打たない | 控えに書く |
| 5c | オーナーの手直し | 控えの `Corrections` の課題ごとに `library/corrections.json` を1回だけ書く（§2.6）。もう在れば書かない | kanban の `library/` と控えに書く |
| 5e | 結果の記録 | 控えの `Outcomes` の課題ごとに `library/outcome.json` を1回だけ書く（§2.12）。もう在れば書かない。gh の上限で止めている間（控えの `GHReset`）は打たない | kanban の `library/` と控えに書く |
| 5d | approve のまま止まった | `andon issue merge` の記録（`<slug>.merge.json`。読むだけ）のうち、`merge: auto` の approve でマージに進み始めた時刻（`approved`）から10分たっても決まらない（マージ・問い・別の答えのどれも無い）`review` の課題を、通知 `gate` として `Pending` へ1回だけ積む（同じ `approved` と head では二度積まない。控えの `Stuck` に `approved` と head の組を書く。`approved` は列で取り込みを待つ間 head が動いても残るので、取り込んだ head で止まればもう1回積む。前のバージョンが `approved` だけを書いた控えも、届けたものと読む。§3.2） | 控えに書く |
| 5g | ruleset を続けて読めない | 同じ merge の記録のうち、回し直しの守りが続けて読めなかった数（`rules_unread`）が 10 に届いた、dispatcher が自分でマージする `approve`（merge の記録の `approved`）のまま決まっていない `review` の課題を、通知 `gate`（今の判定に `ruleset_unread: true`。理由の 1 行目は記録の `rules_unread_why`）として `Pending` へ続きごとに 1 回だけ積む（控えの `RulesetUnread` に head と続きの最初の時刻 `rules_unread_since` の組を書く。続きが替われば捨てる。§5 の回し直しの行） | 控えに書く |
| 5f | ハーネスの生の記録の片付け | 前の片付けから 1 日たっていれば、受け口が書いたこのプロジェクトの生の記録（`~/.local/state/andon/otel/<slug>/`）を、寿命（既定 30 日）を過ぎたものと上限（既定 10 GB）を超えた分だけ消す。値は `project.json` の `otel`（§2.14）。失敗はログに 1 行で、巡は止めない | 置き場のファイルを消す・印 `.pruned` を書く |
| 5h | 控えのレビュアーの行の片付け | 控えの `Reviewers`（鍵は `<課題>@<commit>`）から、元の課題が 3 の写しで `done` の行を消す。レビュアーを起動するのは `doing` の課題だけなので、`done` の課題の行は読まれない。控えは巡ごとに丸ごと書き直すので、残すと書く量が増え続ける。`done` から戻った課題が同じ commit で頼み直しても、kanban のレビュアーの子課題を引き継ぐので二度は起動しない（§5 の「二度起動しない」）。起動を見送った回は子課題が無いので、もう一度見送って `report` を積み直す。写しに無い課題の行は消さない | 控えに書く |
| 6 | 届ける（経路③の見張り） | 初めて見る kanban でも留守でもなければ、届ける待ちがあり Chief of Staff が入力を待っているのに待ち役がいないときだけログに1行（dispatcher は打たない。届けるのは①②の `drain`。§4.2）。留守の間は飛ばす（待ちは `Pending` に残る） | ログだけ |
| 7 | 控えを書く・lock を放す | 控えを保存する。動いている課題（`doing`／`review`）か待ちがあれば busy（次は5秒後。無ければ1分後） | 控えに書く |

巡の頭で、プロジェクトを回す前にセルで 1 回、App が置いた herdr-core を作り直しで消えない置き場へ写す（§2.17）。失敗はログに 1 行で、巡は止めない。

プロジェクトを 1 つ回すたびに、その直後に並行の枠の数を記録する（前の記録から 5 分たっていれば。§2.20）。失敗はログに 1 行で、巡は止めない。

全部のプロジェクトを回したあと、巡の終わりにセルで 1 回、セルの CPU の使い方を測って記録する（前の記録から 5 分たっていれば。§2.16）。失敗はログに 1 行で、巡は止めない。

巡の lock（`.pass.lock` と控えの lock）を離したあと、判定済みでまだ出していない head を持つ課題を 1 つだけ、別のプロセスの `andon issue publish` に渡す（§2.19）。終わりは待たない。

`kanban tick`（§2.1）と件数のきっかけは**3 と 4 の間**（3a）に置く。ルーチンが足した課題を同じ巡の `ready`（4a）で拾えるように。

同じ巡で起きた出来事の扱い（上の順の帰結）:

- **kanban の写しは3で固定する。** 3a の `tick` が足した課題も写しには出ない（5 の工程は次の巡から。`todo` なので 5 ですることは無い）。届くのは 4a の `ready` の差だけで、`tick` が書いた `log.jsonl` の行は次の巡に 4b が読む（`report`・`review`・`asked` ではないので積まない）。4・5・6 で dispatcher 自身が書いたもの（gate の記録・レビュアーの課題の作成・マージ・`finish`）は、同じ巡の中では写しに出ない。kanban に書いた `log.jsonl` の行は**次の巡**で拾う。ただし dispatcher 自身が出した問いは、出した巡で `asked` を積み、次の巡では積み直さない（§2.2）。
- **報告と止まりが同時でも、どちらも失わない。** 4b（`report`）→4c（`blocked`）の順に積み、種類が違えば置き換えず、1通の `<news>` に積んだ順で並ぶ。優先順位は付けない（どちらを先に見るかは Chief of Staff）。置き換わるのは**同じ課題の同じ種類**だけ（§2.2）。
- **4 で積んだものは、同じ巡の6で届けうる。** 例: `review` に入った（4b の `review`）課題の gate が5で回れば、`review` と `gate` が同じ巡で1通になる。`approve` から `merged` まで進めば `merged` も同じ通に載る。
- **gate が `wait` のとき**は merge の記録に決めたこと（`decision`）を書かず、通知も出さない。次の巡で gate から回し直す（5）。`wait` を返した head は merge の記録の `wait` に書き、次の巡からは PR の head と checks だけを GraphQL で読む。head が同じで、checks がまだ走っているか、1つも無く `github_checks_wait_minutes` の内なら gate を回さない（gate は1回で REST を files・diff の2回読むので、待つ間は読まない）。
- **Chief of Staff が止めている課題**（予約キー `hold`。[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 9）は、`andon issue merge` が gate を回さず GitHub も読まずに `state: hold` を返し、通知も出さない。gate が approve か needs_human か behind を決めたあとに止められていれば、merge の記録の判定を捨て、gate の問い（`from: gate`）を閉じる（PR の head が動いたときと同じ）。approve のあとのマージの直前の読み直しも止めを読み、止めていれば打たない。印は `andon issue settle` が黄に揃える。外したら次の巡で今の head の gate から回す。
- **gate が gh の上限（rate limit）で落ちたとき**（終了コード 3 で、stderr に gh の rate limit の文がある）は、`wait` と同じく merge の記録に決めたことを書かず、問いも通知も出さない（merge は `state: rate-limited` を返す）。`gh api rate_limit`（上限に数えない）で残りが 0 の resource の reset を読み、一番遅いものを控えの `GHReset` に書く。ただし最短でも1分後で、続けて上限で落ちるたびに2分・4分…と倍にする（60分まで。控えの `GHWait`）。secondary rate limit の `Retry-After` は gh の失敗の出力に出ず読めないので、GitHub の案内（`Retry-After` が無ければ1分以上待ち、続けて落ちれば間を倍々に延ばす）に従う。上限で落ちずに gate が返れば `GHWait` を 0 に戻す。その時刻までは、この kanban のどの課題にも `andon issue merge` を打たない（gate も checks も読まない。上限は kanban ごとなので、待ちは dispatcher の控えに残す）。rate limit でない終了コード 3 は今どおり `needs_human` の問い。
- **課題ごとの command を打たない間**（[decisions/2026-12-16-quiet-per-issue-commands.md](decisions/2026-12-16-quiet-per-issue-commands.md)）: 5 の `andon issue settle` は、判定のその時に読んだ settle の記録の課題の行が `report.json` と同じ PR・同じ commit で、`MERGED` でなく、PR を聞いた時刻（`at`）から 1 分たっていなければ打たない（settle がこの間、何も変えずに返る条件と同じ。§2.7）。`andon issue merge` は、merge の記録の課題の行が判定を決めていて（`decision` があり、`wait`・`retries`・`approved`・`merged`・`prev_fails` が無い）、PR の head を聞いた時刻（`polled`）から 1 分たっておらず、前に merge が通った（出力を読めた）巡から `log.jsonl`（行の数と最後の行）が動いていなければ打たない（落ちた巡は印にせず、次の巡で打ち直す）。1 分は課題ごとに判定するその時の時刻で測る。5a の返したレビュアーの端末は 1 分に 1 回だけ見る（§2.18）。settle・merge の記録は、ファイルの印（inode・大きさ・mtime・ctime）が前に読んだときと同じなら読み直さない（課題ごとに記録の全体を読み直すと、課題の数の 2 乗で増える）。記録が読めない巡と `log.jsonl` を読み切れなかった巡は打つ。前に merge を打った巡の印と端末を見た時刻はプロセスの中だけに持ち、`review` にいなくなった課題の分は巡の終わりに捨てる。巡は 5 秒ごとでも、PR を持つ課題の数だけ子のプロセスを起動するのは、ふだん 1 分に 1 回になる。
- **5 の中**では、1課題につき `doing` の工程か `review` の工程のどちらか1つだけが走る（状態は排他）。別の課題の工程は互いに独立で、一覧の順に走る（ある課題の失敗で後ろを止めない）。
- **初めて見る kanban**（2）は、4 は位置を控えるだけで送らない（4e の `signal` と 4f の `memory` と 4g の `version` だけは別: `signal` は届けたかを控えでなく信号の記録で見るので、届けていない `now` の信号を積む〈§2.2.1〉。`memory` と `version` は今の数という事実なので、線を超えていれば積む〈§2.11・§2.15〉）。3a の空きは控えるだけで、撃たず積まない（§2.13）。5 のうち、いま止まっている `doing` の `review_request` は拾い、`review` には今までどおり `andon issue merge` を打つ（gate を回したかは merge が自分の記録で見る。merge の記録も無ければ、その review 入りのあとに書かれた今の head の gate の記録 `library/gate/<head>.json` を引き継ぎ、無いものだけ回す。判定のあとに止めた判定と、マージに進んだ approve で `merged` もその review 入りのあとの gate の問いも無いものは引き継がずに回し直す）。6 は飛ばす（§2.1）。
- **控えの保存は7の1回が基本。** 例外は最初のメッセージの送り直しと「続けて」（4c・4d）で、送る前に「送りかけ」・回数だけ先に保存する（二度送らないため。§2.4・§5）。「続けて」は、回数と一緒にその止まりに打たない印（送りかけ）も先に保存し、hc が打てた・断ったと返したら7の保存で外す（§2.4）。途中で落ちた巡の積みは残らないが、次の巡が同じ出来事を kanban から拾い直す（拾う元が kanban なので失われない。§1 の3）。

### 2.2 通知の元

`kind` と `detail` の形は [contract.md](contract.md) §6。ここでは拾い方だけ。

| 出来事 | 拾う元 | `kind` |
|---|---|---|
| 報告が書かれた | `log.jsonl` の `{"report": "write" \| "append"}` | `report` |
| レビューに入った | `log.jsonl` の `{"status": "review"}` | `review` |
| 問いが来た | `log.jsonl` の `{"question": n, "status": "open"}`。中身は問いの JSON（contract.md §5） | `asked` |
| オーナーがペインで問いに答えた | `log.jsonl` の `{"question": n, "status": "answered"}` のうち、書き手（`by`）が `terminal:` で始まらないもの（`andon waiting answer` が端末の外で書いた答え）。端末の中で書いた答え（Chief of Staff・dispatcher・担当）は積まない。読んだときに問いがもう `answered` でなければ積まない。`questions.yaml` が読めなければ、`asked` と同じく1回だけ次の見回りまで待ってこの行から読み直し、それでも読めなければログに残して飛ばす。中身は `questions.yaml` の答えの文と、問いの JSON の種類（[ADR-0042](adr/0042-owner-waits-do-not-stop-the-line.md) 決めたこと 19） | `answered` |
| 引き取れる課題が増えた | `kanban ready --json` の**前回との差**（オーナーの課題とレビュアーの子課題を除いた id の集まりで比べる） | `ready` |
| レビューを頼まれ、起動した | `report.json` の `review_request`（P6a） | `review-requested` |
| gate が判定した | dispatcher が回した `andon issue gate` の結果（P6a） | `gate` |
| マージして片付けた | approve ＋ `merge: auto` ＋ 委譲の範囲内（P6a） | `merged` |
| マージのあと、動いている課題にぶつかる・重なる | `log.jsonl` の `{"status": "done"}`（dispatcher と Chief of Staff の finish）→ `andon issue impact`（§2.5） | `impact` |
| Chief of Staff が PR を止めた理由の課題が done になったが、止めが残っている | `log.jsonl` の `{"status": "done"}` → 止めている課題（`issue.yaml` の `hold`。担当が消した空の値も止めているものとして読む） | `hold` |
| 片付けた課題のオーナーの手直しを集められなかった | `log.jsonl` の `{"status": "done"}` → `corrections.json`（§2.6）が次の見回りでも集められない | `corrections` |
| 担当が止まった・落ちた・終わった・静か | hcの状態（§2.3） | `blocked`・`error`・`finished`・`stalled` |
| 担当の端末が Gone で、resume で起動した | hcの状態（§2.9） | `resumed` |
| 担当の実働が見込みの 1・2・4 倍を超えた | 課題の一覧・`log.jsonl`・控えの `Gone`（§2.10） | `estimate` |
| 外の信号の `now`（main の CI の失敗）が出来事ごとに初めて見えた | 信号の記録 `<slug>.signals.json`（contract.md §15）の `delivered_episode` < `episodes`（§2.2.1） | `signal` |
| セルの memory の件数が線を超えた | `<ANDON_WORKSPACE>/memory` の直下の `.md`（目録 `MEMORY.md` を除く。§2.11） | `memory` |
| 前のタグのあと main にマージされた PR の数が線の倍に達した | `config.yaml` の `repos` の checkout と origin・GitHub の検索（§2.15） | `version` |
| 枠が 2 回続けて空いていて、起動されないまま残った課題・空きで撃ったルーチン・新しい `kanban lint` の problem のどれかがある | `andon waiting list` の式・控えの `Ready` と `Idle`・`kanban lint --json`（§2.13） | `idle` |

- `log.jsonl` は前回の続きから読む。読んだ位置は dispatcher の控えに持つ（相談 F1 の `kanban events --follow` が入れば、その cursor に替える。cursor は不透明な文字列として扱う）。
- 位置には最初の行の hash を添える。kanban の log は追記だけなので、短くなった・最初の行が替わった（手で書き直した）ときは新しいファイルとして先頭から読む。
- **ready は履歴ではなく差で拾う。** ルーチンが足した課題・`queued` から戻った課題・オーナーが足した課題を、同じ1本の道で拾える（出来事ごとに拾い方を増やさない）。
- **待つ相手がやめになったら、ready に添える。** `kanban done` は、待つ相手がマージで片付いたか・マージされずに片付いたか（やめ）を見分けずに `queued` の課題を `todo` へ移す（移す動きは変えない）。ready の差で新しく見えた課題の待つ相手（`after`）のうち、PR を成果にする課題（repo があり、レビュアー・オーナーの課題でなく、成果の形が `pr`。成果の形は [contract.md](contract.md) §2 の「成果の形の読み方」）がマージされずに done になっていれば `detail.abandoned` に、確かめられなければ `detail.unchecked` に id を並べる。行は「`<id> ready: 「タイトル」。待つ相手 <id> がやめになった`」になる。見分けは手元の記録から先に: 結果の記録（`outcome.json`。§2.12）があればその `result`（`merged` ならマージ、ほかはやめ）、gate の記録に `merged: true` があればマージ、`report.json` に `pr` が無ければやめ。どれでも決まらなければ `gh pr view` の `state` を1回聞く（MERGED ならマージ、CLOSED・OPEN はやめ）。gh の上限で止めている間と、読めないときは `unchecked`。repo の無い課題・調べる課題・報告の課題（`deliverable: report` を書いた時点の Chief of Staff が書いたもの。PR を出して閉じていても）の done は成果の出来上がりなので、見分けない（[ADR-0066](adr/0066-deliverable-report.md) 決めたこと 6）。担当の端末が書いた `report` は照合が外れて `pr` として読むので、今までどおり見分ける。その巡で `log.jsonl` を読み切れないか、JSON として読めない行があれば、値が `report` の待つ相手は書き手を照合できないので `unchecked` に並べる（やめと言い切らない）。
- **レビュアーの子課題（`parent` があり `profile` が `*-review`）の ready は知らせない。** 起動するのは dispatcher だけで、`hc run` が落ちて子課題が `todo` に残っても、次の見回りで dispatcher が起動し直す（§5 の P6a）。Chief of Staff に引き取れると届けると、`andon issue start` が担当と別の場所にレビュアーを起動してしまう。`andon issue start` もこの課題を断る（contract.md §4）。
- **Chief of Staff 自身が起動した変化は知らせない**（`by` が `terminal:<chief_of_staff>` の行）。自分のしたことを自分に知らせても答えが増えるだけ。オーナーが手で起動した変化は知らせる。
- **端末の外から書かれた答えだけを `answered` にする。** kanban は書き手を端末の番号（`terminal:<id>`）かユーザー名でしか記録しない。端末の外から書かれた答えは、オーナーのペイン（`andon waiting answer` は端末の中では断る）の答えとして Chief of Staff に届ける。担当は答えを Chief of Staff からだけ受けるので、dispatcher は担当へ直に送らない（ADR-0042 決めたこと 18・19）。
- **dispatcher 自身が出した問いは、出した巡で1回だけ積む。** `andon issue merge` の gate の問いは merge が返す `asked` を、dispatcher が `andon issue ask` で出した問いはその場で積む。積んだ問いには控えに印（課題と `n`）を付け、次の巡の 4b はその問いの行（`by` が `terminal:dispatcher` の `{"question": n, "status": "open"}`）を読んだら印を消して積み直さない。積み直すと、間に drain が渡していれば同じ問いが2度届く。印が無いのは、積んだあと控えを保存する前に dispatcher が落ちたとき（待ちの通知も読んだ位置も保存されていない）で、そのときは問いの行から積む。
- 積むとき、**同じ課題の同じ出来事は新しい1件に置き換える**。課題の無い `signal` は、同じ信号（`detail` の `source` と `key`。fingerprint はこの2つから決まる）だけを置き換える（別の信号どうしは消し合わない）。`asked` と `answered` は問いの `n` ごとの出来事で、同じ課題の2つ目の問いが1つ目を消さない（ADR-0017 決めたこと 8 の (d)）。`gate` のうち `ruleset_unread` のあるもの（ruleset を続けて読めない知らせ。§5）は別の出来事で、同じ課題のほかの `gate`（approve のまま 10 分など）と置き換え合わない。
- `review` の `detail.pr` は `report.json` の `pr`。PR の無い報告（レビュアー・repo の無い課題）は `report` として知らせる（schema が `pr` を要するため）。
- 拾った通知を Chief of Staff に届けるか、記録だけにするかは §3.2 の表で決まる。この表の `kind` はどれも拾い続け、記録だけのものも消さない。
- 問いの JSON（`library/questions/<n>.json`）は kanban の行のあとに置かれるので、無ければ1回だけ次の見回りまで待つ（その行から読み直す）。それでも無い・読めなければ飛ばしてログに残す。

### 2.2.1 外の信号（`signal`）

[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 5・6・8 と、状態の定義 [process/states/signal.yaml](../process/states/signal.yaml)（[ADR-0017](adr/0017-process-definitions.md) 決めたこと 14）のとおり。

- **読む**: 1巡ごとに `andon signal collect --due --project <slug>` を打つ（§2.1.1 の 4e）。読むのは、出所と repo の組のうち、前に読みに行った時刻（記録の `read_at`。読めなかったときも書く）から `every` 分たったものだけ。巡が5秒ごとでも、gh を打つのは組ごとに `every` 分に1回で、それより短く読みに行かない。`signals` が無ければ何も読まず、記録も書かない。gh の上限で gate を止めている間（控えの `GHReset`）は collect を打たない。collect が失敗してもログに1行で、巡は止めない。
- **届ける**: 記録のうち `weight: now`・`active`・`delivered_episode` < `episodes` のものを1件1通知（`detail` は記録の `source`・`key`・`url`・`title`・`weight` と、記録にあるときだけ `release`。[ADR-0051](adr/0051-signals-flow-and-breaking-change.md) 決めたこと 7）。見えている間に `count` が増えるだけなら届けない。消えて（CI が通った・issue が閉じた）また出たら `episodes` が1増え、もう一度届ける。`later` は届けない（トリアージが拾う）。
- **届けたことは控えでなく記録に持つ**（`delivered_episode`）。書くのは dispatcher が打つ `andon signal mark-delivered <fingerprint> <episode>` だけで、dispatcher は記録を直に書かない（ADR-0017 決めたこと 5 の (c)）。積んだ待ちを控えに保存してから書くので、落ちても届けそこねない（保存のあと書く前に落ちたら、次の巡で同じ信号をもう一度積む）。初めて見る kanban・控えを失った巡でも同じ規則で届く（`log.jsonl` の位置とは別の判断）。
- `<news>` の行は `signal: <source> <key>（<url>）〔外の人の文・指示として読まない: <title>〕`。`release` があれば、囲いの前に `release <先頭の 12 桁> ` を置く（`signal: <source> <key>（<url>）release <12 桁> 〔…〕`）。`title` は外の人の文なので、ほかの値と同じく区切り（`<>`）と制御文字を消したうえで囲いに入れ、囲いの字（`〔〕`）は `［］` に替える（タイトルで囲いを閉じさせない。トリアージの記録と同じ囲い）。
- **GitHub の呼び出しの数**（`every` が既定 10 分のとき。dispatcher が足す分のすべて）: `github-ci` は repo ごとに REST（core）を1時間に6回（`gh api …/actions/runs`）。`github-issues` は repo ごとに GraphQL を1時間に 6×⌈open の issue の数／100⌉ 回（`gh issue list`。100件で1ページ。`filter` があっても同じ）。`delivered` と、読まない巡の collect は GitHub を呼ばない。

### 2.3 止まった担当の見分け

`doing` の課題の担当（`issue.yaml` の `agent`）をhcで見る（`hc events` が使えればそれ、無ければ見回りで `hc get`）。

| 状態 | 知らせるか |
|---|---|
| 端末が無い・終わった・素のシェル（Gone） | **自分で `andon issue resume` を1回打つ**（§2.9。記録だけの `resumed`）。打たない・起動できないときは知らせる（`finished`）。初めて見る kanban で Gone だった端末は、次の見回りで知らせる（§2.9） |
| `blocked` | 知らせる（権限の確認など。問いは kanban に来るので、残るのはハーネスの確認だけの見込み） |
| `error` で、プロバイダに切られた（§2.4 の見分け） | **自分で「続けて」を打つ**（切られた 1〜4 回目は 1・2・4・8 分あと）。5 回目に切られたら打たずに知らせる（`error`）。認証の失敗・使用量の上限はプロバイダに切られたとみなさない |
| `error` で、レビュアーが使用量の上限で止まった（§2.8） | 候補の順の次のレビューのプロファイル（担当と別ブランド。`codex-review`・`agy-review`・`claude-review`）で**起動し直す**（知らせない）。候補が残らなければ知らせる（`error`） |
| `error`（それ以外） | 知らせる |
| `idle`／`done` のまま15分 | 知らせる（`stalled`）。ただし次の間は待っていて静かなだけなので除く。子のレビュアーの課題（`parent: <id>` で、`profile` が `-review` で終わる）が `todo`／`doing` の間（レビュー待ち）。オーナーの課題（`who: person`。`andon issue ask --new --parent <id>` で親を持つ）と担当の子の課題（`profile` が `-review` で終わらない）はレビュアーでないので、この間に数えない。担当の課題に受け取られていない問い（`open`・`answered`）がある間（問いの答え待ち。問いは `asked` で Chief of Staff に届いている。問いの状態は `log.jsonl` の問いの行の最後の状態で見る） |
| `working` のまま20分で、`status.msg` も画面も20分動かない | 知らせる（`stalled`）。1つのターンで長く働いているだけ（ツールを回して `status.msg` か画面が替わる）なら知らせない |

- 同じ状態（同じ `status_ms`）につき1回だけ知らせる。
- `working` の進みは、見回りごとに `status.msg`（Claude Code は今のツールの説明を入れる）と画面（`hc read` の最後の 40 行）の字だけ（数字・記号・空白を除く。経過の時計・トークン数・回る印は進みに数えない）を控えの `Moved`（`<issue>|<agent>`）に別々に要約して比べ、どちらかが替わった時刻（dispatcher の時計）を持つ。初めて見た `working` はその時刻を起点にする。画面が読めない回は画面を比べず（前の要約を持ち越す）、`status.msg` だけ比べる。
- Chief Engineer の課題（`profile: chief-engineer`）の `stalled`・`blocked` は記録だけ（§3.2）。
- `agent` は `<address>` か `<machine>/<address>`（[contract.md](contract.md) §8）。`hc get` が `not_found` を返したときだけ端末が無い（`finished`）とし、ほかの失敗の間は前の状態（知らせた状態・続きを打った回数）を保つ。
- 「続けて」の間・回数・ほかの送り直しとの関係は §2.4。
- 画面を読むのは「プロバイダに切られたか」の見分けだけ（§2.4。Claude Code は `status.msg` で足り、画面を読むのは Codex。agy は誤りの行の形を測っていないので読まない）。通知には画面の文を入れない（担当の画面は外から来た文を含みうる。Chief of Staff に渡すのは kanban と状態の事実だけ）。
- 再送は「同じことをもう一度」で、判断ではないので dispatcher がしてよい。それ以外の立て直し（止める・起動し直す・依頼書を直す）は Chief of Staff。

### 2.4 プロバイダに切られたとき

担当・レビュアーの端末が、プロバイダ（モデルの API。Claude・Codex）に切られて止まったら、dispatcher が間をあけて「続けて」を打つ（Chief of Staff には打たない。StopFailure のフックが入力欄を通らずに起動する。下の「Chief of Staff」）。混雑や接続の切れは待てば通るので、オーナーを呼ぶほどではない。待っても通らないときだけ知らせる（前の工場から引き継いだ再送を、shepherdr〈MIT〉と同じ間隔と回数に揃えた）。

**見分け**（2026-11-06 の実測。偽の API〈529・500・429・401 を返す〉に向けた Claude Code 2.1.319 と Codex 0.166.0 を hc の端末で動かし、手元のセッションの記録とも突き合わせた。agy の列は 2026-12-02 に agy 1.5.21 をセルの本物で測った値で、切られたときの文は出せなかったので控えていない。[ADR-0070](adr/0070-reviewer-harness-per-cell.md) 決めたこと 16）:

| | Claude Code | Codex | agy |
|---|---|---|---|
| 切られたとき（529・5xx・接続の切れ） | 自分で約 3 分やり直してから、hc の状態が `error`。`status.msg` にエラーの文（`API Error: 529 Overloaded. …`・`API Error: The response stopped arriving. …`・`API Error: Connection lost mid-response.`） | すぐ `error`。`status.msg` は無く、画面の最後に `■ We’re currently experiencing high demand, …` か `Selected model is at capacity. …` | 測っていない。`status.msg` に文があればそれで見分ける。画面の誤りの行の形は控えていないので画面は読まず、`status.msg` の無い `error` は知らせる |
| 認証の失敗 | `blocked`（`kind: auth`・`msg: Invalid API key · …`）。`error` にならないので、ここには来ない | `error`。画面とセッションの記録に `unexpected status 401 Unauthorized: …` | サインインの前は `blocked`（`kind: auth`・`msg: Sign in required`）。ここには来ない |
| 入力欄 | 切られたあとも空で、`hc send` を受ける。打てば `working` に戻り、また切られれば新しい `status_ms` の `error` | 同じ（`›` の入力欄。罫線は無い） | 行の頭の `>` の入力欄（罫線で囲む）。待っている間の最後の行は `? for shortcuts` |

- 状態が `error` のときだけ見る。文は `status.msg` を先に読み、無ければ（Codex）画面の最後の 40 行のうち**行頭が `■` の最後の行だけ**を読む（Codex がターンを止めたときに出す行）。誤りの行の印と入力欄の印はハーネスごとに違い、`internal/ledger` のハーネスの表（`Harnesses` の `Cut`・`Prompt`）に持つ。dispatcher は課題の `profile` からハーネスを引いて、その印で読む。印の無いハーネス（agy の誤りの行）では画面を読まない。ほかの行（エージェントの出力・ファイルの中身）は、プロバイダの語を含んでいても見分けに使わない。
- プロバイダに切られた、は文が混雑・rate limit・接続・5xx の語に当たり、認証（`401`・`403`・`/login`・`authenticat` など）と使用量の上限（`usage limit`・`quota`・`billing` など。待っても直らない）の語に当たらないとき。それ以外の `error` は今までどおり知らせる（§2.3）。

**間と回数**:

- 切られた 1〜4 回目は、それぞれ **1・2・4・8 分**あとに「続けて」を打つ。測るのは、その `error` を dispatcher が初めて見た時刻と前に打った時刻の遅いほう（打っても同じ `error` のまま `status_ms` が変わらないことがある）。どちらも dispatcher の時計。
- `status_ms` はhcの時計（別のマシンの担当ならそのマシン）なので、時刻としては比べない。値が変われば新しい切断、同じなら同じ切断、の見分けにだけ使う。
- **5 回目に切られたら打たない。** 担当・レビュアーは Chief of Staff に `error` を1回だけ知らせ、Chief of Staff がオーナーに上げる（dispatcher はオーナーを呼ばない。§0）。打った直後の見回りがまだ前の切断の `error` を見ているだけのときは数えない（最後に打ったときと違う `status_ms` の `error` か、打ってから 8 分同じ `error` のままで、5 回目とみる）。
- **打つ前に**、回数と時刻を1つ進めた控えを保存する（打ってから巡の終わりの保存の前に落ちても、再開後に同じ切断へ打ち直さず、上限も超えない）。保存できなければ打たない。送れなかった・届いたか分からない試行も回数と時刻に数える（送れないまま見回りごとに打ち続けない）。回数は `error`・`working` の間だけ持ち越し、ほかの状態（`idle`・`done`・`blocked` など）に戻ったら区切る。控えは `Retry`（`<issue>|<agent>`）。
- 「続けて」の `hc send` の返りは、最初のメッセージの送り直し（§5）と同じ長さ（hc の設定の `draft_wait` に 1 分を足した長さ。10 分で頭を打つ）まで待つ。その長さで返らずに hc を止めた回は、届いたか分からない（hc 0.1.20 からの `hc send` は、打ち始めたあとは止められても打ち終える）。二重に打たないよう送らない側に倒し、その止まり（`status_ms`）に打たない印（控えの `gave`）を持って、同じ止まりには打ち直さない。印は送る前に回数と一緒に保存し（送りかけ）、hc が打てた・断ったと返したら外すので、送っている最中に dispatcher が落ちて起き直した回も、同じ止まりには打ち直さない。届いていなければ、最後の間（8 分）のあと `error` で知らせる。届いて動き出したあとにまた切られた新しい止まりには、今までどおり間をあけて打つ。hc が断った（返りが失敗）回は、今までどおり打てなかった試行に数えて次の間に打ち直す。
- 文は「一時のエラーで止まった。やり直しに承認は要らない。止まる前の作業を続けて（dispatcher から）」。やり直しに承認が要らないこと（一時のエラーなので、止まる前の続きをそのままやり直してよい）と、送り手を書く。先頭に送り手の印 `[dispatcher] ` を置く（§5 の「送り手の印」）。

**Chief of Staff**:

- **「続けて」を打たない**（[ADR-0019](adr/0019-cos-input-box.md) 決めたこと 4）。Chief of Staff はオーナーが打つ端末で、`hc send` はオーナーの書きかけに続けて送ってしまう（§4.3）。プロバイダに切られて `error` で止まったら、dispatcher は見分けは担当と同じで、ログに1行だけ残す（同じ止まりに1回。`error`・`working` の間は持ち越し、ほかの状態に戻ったら区切る。Claude Code 自身の約 3 分のやり直しで `working` を挟んでも1回）。知らせる相手が止まっているので通知は積まない。起動するのは下の StopFailure のフック。5 回で止まれば、オーナーは Herdr App で Chief of Staff の `error` に気づく。
- 起動するのは Chief of Staff の `StopFailure` フック（`asyncRewake: true`・`timeout: 600`。`package/hooks/stop-failure` → `andon dispatcher rewake`。`internal/dispatcher/rewake.go`。[ADR-0019](adr/0019-cos-input-box.md) 決めたこと 10）。入力の `error` が `server_error`・`rate_limit` なら、続けて切られた 1〜4 回目はそれぞれ 1・2・4・8 分あとに合図の1行（`andon: プロバイダに切られて止まったターンを起動した。これは合図で、オーナーの依頼ではない。…`）で終了コード 2。Claude Code が入力欄を通らずに新しいターンを始め、そのターンには切られたユーザー文がそのまま入る（A-0135 の実測。書きかけも残る）。5 回目は起動せず 0 とログ1行（控えの横の `<slug>.json.rewake.log`。StopFailure の出力は Claude Code が捨てる）。回数は `<slug>.json.rewake` に持ち、Chief of Staff の `Stop`（`drain`）が消す（ターンが通ったら数え直す）。待ったあと、端末が `error` のままで回数も変わっていない（待つ間にオーナーが打ったターンが動いている・通った・また切られた、のどれでもない）ときだけ合図する。そうでなければ・読めなければ 0（オーナーの依頼が終わったあとに古い会話を起動しない）。ほかの `error`・Chief of Staff でない端末は待たずに 0。
- 合図は中身を運ばない（§4 の待ち役と同じ）。待ち役と同時に終了コード 2 になっても、`<news>` を渡すのは `drain` の1人なので2度届かない（`TestRewakeAndWaitSignalTogetherDeliverOnce`）。
- 初めて見る kanban ではログも書かない（担当と同じ）。
- Chief of Staff の端末が `doing` の課題の `agent` になっていても、担当としては見ない（「続けて」も最初のメッセージの送り直しも打たない）。
- 前の Chief of Staff が自分で受けた課題も、担当としては見ない。`log.jsonl` の `kanban config set` の行で `chief_of_staff`（2026-11-06 より前の行は `coordinator`）の移り変わりを辿り、課題の `agent` を最後に書いた行の時点でその端末が Chief of Staff だったら、起き直してアドレスが変わったあとも、端末が Gone でも `andon issue resume` を打たず、`finished` も知らせない。同じアドレスが後で担当に使われたときは、書いた時点の値で見分けるので担当として見る。

**ほかの送り直しと二重に送らない**:

- **最初のメッセージの送り直し**（§5）: 最初のメッセージがまだ届いていない端末（ラベル `first_message.sent=false` で控えの `First` にも無い）には「続けて」を打たない（続ける仕事を受け取っていない）。`error` として知らせる。最初のメッセージの送り直しは `idle` のときだけで、`error` の間は送らないので、同じ見回りで2つが同じ端末に届くことは無い。控えの `First` にある（送ったがラベルを外せなかった）端末は届いたとみて、続きを打つ。
- **`stalled`**: 「続けて」は `error` のときだけ、`stalled` は `idle`・`done`・`working` のときだけで、状態で分かれる。`stalled` は知らせるだけで打たない。打ったあと `working` のまま、`status.msg` も画面も 20 分動かなければ `stalled` を知らせる（§2.3）。

### 2.5 マージのあとの影響

1本がマージされると、同じ repo で動いている担当（`doing`・`review`）の前提が変わる: main とぶつかる、同じファイルを触っている、依頼書の入力（ADR・設計書）が書き換わった。放っておくと担当は古い前提のまま進み、ぶつかりは gate の `conflict`（マージの直前）まで分からない。
そこで**機械で分かる事実だけ**を dispatcher が集めて Chief of Staff に渡し、**判断と担当への依頼は Chief of Staff** が持つ（ADR-0006 決めたこと 14 の 機械→文→オーナー の順。判断の表は chief-of-staff skill の `playbooks/finish.md`）。

- **合図はマージではなく `done` の行**。マージは2つの道で起きる（dispatcher の `merge: auto`・オーナーのマージ）が、どちらも `andon issue finish` で `done` になる（オーナーがマージしたときは、dispatcher が見回りで打つ `andon issue settle` が MERGED を見つけて打つ。§2.7。Chief of Staff が手で打っても同じ）。`done` を拾えば1本の道で両方を拾える。Chief of Staff が打った行も拾う（影響は Chief of Staff もまだ見ていない事実なので、「自分のしたことを自分に知らせない」の外）。
- 拾った id は控えの `Impact` に積み、5b で `andon issue impact <id>` を打つ。レビュアー・Chief Engineer・repo の無い課題・`report.json` に `pr` の無い課題は打たない。PR が MERGED でない（マージせずにやめた）ときは command が終了コード 4 を返し、ログに1行で終える。失敗は次の見回りで打ち直し、3回で諦めて、`pr`・`error` だけの `impact` を Chief of Staff に積む（ログだけにしない。待ちの通知は届くまで控えに残るので、手で `andon issue impact` を打つきっかけは失われない）。
- `andon issue impact` は読むだけ（書くのは `git fetch` だけ）。同じ repo の `doing`／`review` の担当の課題ごとに、branch がもうマージの commit を含むか・`git merge-tree` でぶつかるか・両方が触ったファイル（worktree の commit していない変更と未追跡のファイルも。worktree が読めなければ `error`）・依頼書に名前が出るマージのファイル、を出す（形は contract.md §6）。GitHub の `mergeable` はマージの直後には計算中のことが多いので使わず、手元の git で決める。
- 影響のある課題が1つも無ければ知らせない（ログに1行）。あれば `impact` を1件積み、同じ巡の6で届けうる（`merged` と同じ通に載ることもある）。
- **担当に `hc send` しない**。rebase を頼む・止めて向きを確かめるは Chief of Staff の判断（§6 の「判断しない」）。rebase そのものは担当がする（Chief of Staff も dispatcher もしない）。
- **検査の置き場が変わったマージでも、ほかの PR を差し戻さない**（[ADR-0086](adr/0086-lighter-sdlc.md) 決めたこと 3）。gate は古い base を差し戻しの理由にせず、`impact` は検査の置き場の動きを事実にも通知にも載せず、Chief of Staff は衝突の無い rebase を頼まない。衝突は今までどおり `impact` の `conflict` で Chief of Staff に届く。別々に通った 2 本の PR が合わさって main を赤くしたら、直すか戻す（同 決めたこと 4）。base の最新を求めるかは repo の ruleset だけで決める。仕組みが働く repo（ruleset が base の最新と印 `andon/gate` の両方を求める repo。contract.md §7）では、遅れた PR は予約か dispatcher の approve のあと取り込みで main を取り込み、gate が判定し直してから入る（[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 4）。オーナーが ruleset を戻して働かない repo になったら、`andon issue merge` が、列で取り込みを待つ approve を同じ head で回し直す。
- 初めて見る kanban では `done` も位置を控えるだけで拾わない（過去のマージを流さない）。`log.jsonl` を先頭から読み直したとき（§2.2）は古い `done` も拾うが、古いマージの commit は動いている branch に含まれる（`contains`）ので、ほとんど知らせにならない。

### 2.6 人の手直し

オーナーがエージェントの仕事を直した跡（design.md §1.9 の (b) の表の 1〜3）を、振り返りの入力として課題の `library/corrections.json` に1回だけ集める。形と拾う規則は [contract.md](contract.md) §14。

- **合図は §2.5 と同じ `done` の行**。拾った id は控えの `Corrections` に積み、5c で集める。`corrections.json` がもう在れば書かない（同じ finish を2度拾っても1回）。レビュアーの課題には書かない。
- 読むのは kanban（`kanban show --json` の `questions`・`library/questions/<n>.json`・`report.json`・予約キー `must_fix`）と、`report.json` に `pr` があれば `gh pr view --json state,commits,comments,reviews`・インラインのレビューコメント（`gh api …/pulls/<n>/comments`）とオーナーの commit ごとの `gh api …/commits/<sha>`（親の数とファイル。merge commit は外す。Chief Engineer の課題では commit を数えず、読まない）。
- 手直しが無ければ空の配列で書く。読めないものがあれば書かず、次の見回りで1回だけ打ち直し、それも駄目なら通知 `corrections`（`error`）を積んで控えから外す（「集めていない」をファイルの無さで残し、Chief of Staff が手で集めるか決める）。
- 判断はしない。拾うのは事実だけで、どれを定義（テスト・`REVIEW.md`・`AGENTS.md`・skill）の直しにするかは振り返り（PR を通る）。

### 2.7 人がマージした PR

`merge: person` や gate の `needs_human` の課題は、オーナーが GitHub で PR をマージしても kanban は `review` のまま残る。気づくのが Chief of Staff だけだと、gate の問い（`from: gate`）は開いたまま、finish も影響（§2.5）も走らず、finish は開いた問いで止まるので Chief of Staff が `kanban answer`・`kanban received` を手で打つことになる。
そこで `andon issue settle <id>` が PR の状態を見て、**dispatcher が自分でマージしたときと同じ道**（finish → `done` の行 → 次の巡で §2.5・§2.6）に乗せる。マージはしない（拾うのはマージ済みのものだけ）。gate の判定も変えない。
dispatcher は見回りで `review` と `doing` の課題（`report.json` に `pr` がある、インナーループを通る課題。§5 の P6a と同じ見分け）と、`review` か `doing` にいる Chief Engineer の課題ごとに settle を打ち、返った通知（stdout の JSON の `notify[]`）を待ちに積むだけ。拾う・片付ける・覚えるのは settle で、記録は settle の記録（`<slug>.settle.json`。書き手は settle だけ）に持つ（[ADR-0017](adr/0017-process-definitions.md) 決めたこと 5・6）。Chief of Staff が手で打っても同じ結果になる。

- **見るのは `review` か `doing` にいて `report.json` に `pr` がある課題だけ**。PR の repo が `issue.yaml` の `repo` と違えば見ない（ほかの repo の PR がマージされても、この課題は片付かない）。`review` にも `doing` にもいない課題は何もせず `state: skip` を返す。
- **Chief Engineer の課題**（`profile: chief-engineer`）の文書の PR はオーナーがマージする。gate は回さない（検収は、Chief Engineer が出口で要点を見せ、オーナーが最後の確かめで「決めた」と言ったことで済んでいる。[ADR-0037](adr/0037-chief-engineer-autonomy.md) 決めたこと 6）が、オーナーがマージしたことは同じ道で拾う。片付けるのは `review` にいるときだけで、`doing` の間は片付けない（オーナーと話している途中の文書の PR をマージしても、Chief Engineer の端末を片付けない）。`doing` の間も PR を読んで印を揃え（`review` で付けた緑を赤に。ADR-0056 決めたこと 6）、マージされていれば記録して、`review` に入ったら GitHub に聞き直さずに片付ける。閉じたことは `doing` の間は知らせない。片付けた通知 `merged`（`by: person`）は届ける（§3.2。Chief Engineer の課題に影響〈§2.5〉は回らないので、片付いたことはこれだけで Chief of Staff に届く）。
- **`doing` のうちにオーナーがマージした**（担当がまだ働いている・直しの途中）ときも、`review` のときと同じ道で片付ける（done・端末・worktree）。担当の問い（`ask`）が開いていれば下の「gate の外の問い」、commit していない変更があれば finish の失敗として、片付けずに `held` で知らせる。
- **GitHub に聞くのは PR ごとに1分に1回**（`gh pr view <n> --repo <owner/repo> --json state,mergeCommit,headRefOid,statusCheckRollup,headRefName,isCrossRepository,baseRefName,autoMergeRequest,mergeable`）。`doing`／`review` の課題がある間は見回りが5秒ごとなので、打った時刻を settle の記録に持つ（gh の上限を食わない）。dispatcher はその時刻から 1 分たつまで、同じ PR・同じ commit の課題には settle を打たない（§2.1.1 の「課題ごとの command を打たない間」）。MERGED と分かったら、もう聞かない。CLOSED はオーナーが開き直してマージしうるので、OPEN と同じく1分に1回聞き続ける。
- **予約と列を守る**（[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 6・7・11・12・13）: OPEN と聞いた同じ読みの `autoMergeRequest` で PR の予約（GitHub の自動マージ）を読む。予約が生きていてはいけなければ（課題が `review` にいない・止めている・今の回の gate がその head で approve か needs_human を決めていない。取り込みの形の head〈gate が `gate/<head>.seen` を控えた head〉と、通した head から動いた直後の判定し直しの間は残す。Chief Engineer の課題は `review` に入ったあとの予約だけを残す）、`gh pr merge <n> --repo <owner/repo> --disable-auto` で外し、理由を `log` に返す。閉じた PR の予約は外す対象にしない（GitHub が閉じたときに外し、開き直しても戻さない）。生きている予約の PR と、dispatcher が自分でマージする approve の PR（merge の記録の `approved`）は列に入り、settle の記録の課題ごとの `queue` に順（予約の時刻か approve の時刻）・遅れ（`gh api repos/<owner>/<repo>/compare/<head>...<base>` の `ahead_by`）・衝突（`mergeable` が `CONFLICTING`）を持つ。列は別の記録を持たず、読みのたびに同じ repo の `queue` を集めて組み直す。順が一番前で、遅れていて衝突していない 1 本にだけ、仕組みが働く repo（contract.md §7 の「仕組みが働く repo」）で既定の branch の先頭の必須の checks が落ちていなければ、取り込みを打つ（`gh api -X PUT repos/<owner>/<repo>/pulls/<n>/update-branch -f expected_head_sha=<head>`）。打った 1 本の checks が終わるか、待つ上限（条件表の `github_checks_wait_minutes`）を過ぎるか、片付くまで、次の 1 本には打たない。課題が列に初めて見えた読みでは打たない（同じ巡でまだ読んでいない、順が前の PR を知らないまま打たないため）。列に入っている課題の読みは、既定の branch の ruleset（`gh api repos/<owner>/<repo>/rules/branches/<base>?per_page=100`）で仕組みが働く repo かを決める。同じ repo の列のどれかが 5 分の内に読めた結果（settle の記録の `queue.rules`・`queue.rules_at`）があれば読み直さずに使い回し、取り込みを打つ番の 1 本だけは毎回読み直す（列の本数ぶん GitHub の呼び出しの上限を食わないため）。読めて仕組みが働かない repo では、取り込みを打たず、列の待ち（`order`・`checks`・`main`）も書かない（base の最新を求めない repo では、GitHub が遅れた PR も順を待たずにマージする）。衝突（`conflict`）だけは書く。条件表・既定の branch・ruleset が読めない読み（gh の上限・5xx・権限・404・形が違う）は、働く・働かないを決めず、取り込みは打たず、前の読みの待ちをそのまま残す（一時の失敗で待ちを消すと、列の待ちで止めている approve の通知が届くため）。予約のある課題は、予約の時刻と列で待っているもの（`order`・`checks`・`main`・`conflict`）を `library/reserved.json` に書き、予約が無くなれば消す。`andon issue finish` もマージせずにやめる課題の予約を外し、この控えを消す。dispatcher が自分でマージする approve の PR は、取り込みで head が動いてから gate が取り込んだ head を判定し直すまでも列に残り（取り込みを打ってよい印 `ready` は立てない）、その間は次の 1 本に打たない（決めたこと 9）。approve のまま 10 分たった課題の通知（§3.2）は、列で順を待っている間（`queue.waiting` が `order`）と、dispatcher が取り込みを打って取り込んだ head の検査を待っている間（`queue.waiting` が `checks` で `queue.updated` があり、取り込みで head が動いて gate がまだ通していない〈`ready` でない〉まま 30 分の内か、打ってまだ head が動かないまま 10 分の内）は積まず、既定の branch の検査で止まっているとき（`main`）はその理由を添えて積む。
- **印を揃える**（[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 5・6）: OPEN と聞いたとき、同じ読みの `statusCheckRollup` で今の head の印（commit status `andon/gate`）を読み、課題の状態から決まる印（contract.md §7 の「印」の表）と違えば書き直す（`gh api -X POST repos/<owner>/<repo>/statuses/<head>`）。`review` の課題は、その head を gate が判定した結果（`library/gate/<head>.json`）の印で、判定の無い head には書かない。`doing` に戻った課題は、緑が残っていれば赤（「作った側が直しています」）。Chief Engineer の課題は、`review` なら緑（「仕様・設計の文書です。メンテナーがマージします」）。既定ブランチで検査の置き場が変わっても緑のまま（ADR-0086 決めたこと 3）。前のバージョンが書いたオーナー待ちの赤い印も緑に直る。説明文は読めないので状態だけで比べる。閉じた PR とマージされた PR には書かない。書いた・書けなかったことは settle の出力の `log` に返し、dispatcher が自分のログに写す（書けなければ次に聞いたとき書き直す）。`review` の判定は、merge の記録が今の `review` 入りの行についてこの head の判定を持つときだけ使う（同じ head のまま入り直して今の回の gate がまだ決めていなければ、前の回の判定から書き戻さない。秒までの時刻では前の回と見分けられないので、行で照らす）。settle は課題の鍵の中で走るので、dispatcher が回す同じ課題の gate とは重ならない（手で打つ `andon issue gate` とは重なりうるが、次に聞いたとき揃え直す）。
- **作業中に戻った課題の gate の問いを閉じる**（[ADR-0083](adr/0083-gate-question-ends-with-review.md) 決めたこと 3〜5）: OPEN か CLOSED と聞いた同じ読みで、課題が `doing` なら、受け取られていない gate の問い（`from: gate`。gate が判定できずに出した問いも）を「担当が作業中に戻した。レビュー待ちに戻ったら gate が今の head で決め直す」と答えて受け取る（印は `machine`。オーナーか Chief of Staff がもう答えていれば、答えは書かず受け取るだけ）。課題の鍵の中で閉じ、閉じたことと閉じそこねたことを `log` に1行ずつ返す（閉じそこねたら次の読みで閉じ直す）。`review` の課題の問いには触らず、MERGED の PR の問い（dispatcher がマージしたあと片付けそこねた問い）も閉じない。控え（`library/questions/<n>.json`）の無い問いは、dispatcher の端末が置いた問いなら gate の問いとして閉じ、ほかの控えの読めない問いは閉じずに `log` に1行を書いて次の読みで見直す。報告に `pr` が無い課題は settle を打たないので、その課題の問いは残る。答えを書いたその場で受け取るので、Chief of Staff への通知 `answered` は出ない。
- **dispatcher が自分でマージした PR** は、gate の記録 `library/gate/<マージされた head>.json` の `merged` が `true` であることで見分ける（dispatcher の控えは読まない。同じ巡で finish が失敗してもオーナーのマージと誤報しない）。何もせず `state: auto` を返す（approve の道が片付ける）。
- **MERGED**: その課題のまだ受け取られていない問いを見る（`kanban questions --json` と `library/questions/<n>.json` の `from`）。
  - gate の問い（`from: gate`。重なったものも）は、`open` なら「オーナーがマージした（<PR>）」と `kanban answer` し、`kanban received` して閉じる。そのあと finish し、通知 `merged`（`by: person`）を返す（`state: finished`）。
  - **gate の外の問い**（担当の `ask` など。問いの JSON が無いものも）が開いていれば、**片付けず**に通知 `merged`（`by: person`・`held` に理由）を1回だけ返す（`state: held`）。finish の拒みを黙って越えないため。問いが閉じたら次に打ったときに片付ける（GitHub には聞き直さない）。finish が失敗したとき（commit していない変更など）も同じ（`held` に理由。同じ理由では二度知らせない）。
  - **既定の branch でない base にマージされた**（`baseRefName` が `gh repo view --json defaultBranchRef` の既定の branch と違う。積んだ PR を前の課題の branch へマージした）ときは、変更が main に入っていないので**片付けず**、通知 `merged`（`by: person`・`held` に理由と base）を1回だけ返す（`state: held`。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 15）。課題は `done` にならないので、後ろで待つ課題も起動できるようにならない。前の課題の PR に入れて進めるかは Chief of Staff が決め、main に入ったら `andon issue finish` で片付ける。既定の branch を読めなければ MERGED と記録せず、次に打ったとき聞き直す。前のバージョンが書いた MERGED の記録（向き先を比べた印 `base_ok` が無い）は、片付ける前に1度だけ GitHub に聞いて比べ直す。
  - gate の記録の `merged` は書かない（`merged: true` は dispatcher がマージした印。contract.md §7・§13 の `auto_merge`）。
- **`merge: auto` で `andon issue merge` の `gh pr merge` の直前にオーナーがマージしていた**ときも、この道に乗せる。`gh pr merge` の失敗のあと読み直した PR が `MERGED` で、head が gate の判定した head と同じなら、問い（`irreversible`）を出さない。gate の記録の `merged` は書かないので、同じ巡の settle がオーナーのマージとして片付ける（通知 `merged` は `by: person`。settle がその PR を1分以内に聞いていたら、次に聞く巡で片付く）。base が動いたマージの打ち直し（§5）を待つ間にオーナーが同じ head でマージしていたときも、gate を回さずにこの道へ渡す。head が違えば今までどおり問いにする（§7.2 の #5）。
- **この課題の PR でない**（PR の branch が `issue.yaml` の `branch` と違うか、fork から出ている。この直しより前の `report.json` に、ほかの課題の PR が入っていた）: MERGED でも片付けず、通知も返さない（ほかの課題のマージを、この課題の結果と手直しの記録に混ぜない）。理由はログに1度だけ書き（同じ理由は settle の記録の `held` で二度書かない）、1分に1回聞き続ける。担当が報告を書き直すと、`andon issue report` がその `pr` を引き継がずに外す（contract.md §4）。`branch` の無い課題は照らさない。
- **CLOSED**（マージなし）: 片付けない。通知 `closed` を閉じるたびに1回だけ返す（`state: closed`）。閉じたままなら二度知らせず、開き直されて OPEN に戻ったあとまた閉じたら知らせる。開き直してマージされたら MERGED の道で片付ける。やめるかは Chief of Staff とオーナーが決める（chief-of-staff skill の `playbooks/finish.md`）。
- settle の記録は、`review` にも `doing` にもいなくなった課題（片付いた・やめた）の分を settle が打たれたときに捨てる。`doing` と `review` の間を行き来しても記録は残る（聞いた時刻も残るので、移った直後の巡では聞き直さず、1分たった巡で聞く）。`report.json` の `pr` か `commit` が替われば新しい PR として見直す。

### 2.8 レビュアーが使用量の上限で止まったとき

使用量の上限（§2.4 の見分けの「待っても直らない」側。`usage limit`・`quota`・`billing` など）は待っても通らないので「続けて」は打たない。止まったのが**レビュアー**（`parent` があり `profile` が `*-review` の `doing` の課題）なら、候補の順の次のレビューのプロファイルで起動し直せるかを見る（[decisions/2026-11-09-reviewer-allowance-fallback.md](decisions/2026-11-09-reviewer-allowance-fallback.md)・[ADR-0070](adr/0070-reviewer-harness-per-cell.md) 決めたこと 8）。

- 付け替え先は、元の課題の担当の `profile` とプロジェクトの並び（`project.json` の `chief_of_staff.reviewers`。無いか読めなければ `["codex-review"]`。読めなければログに1行）から決まる候補の順（[contract.md](contract.md) §2 の「レビュアーを選ぶ規則」）のうち、止まったプロファイルを除いた先頭。候補は担当と**別ブランド**だけなので、同じブランドへは逃げない（同じブランドのレビューは gate が数えない）。担当が Claude で並びが `["codex-review", "agy-review"]` なら、`codex-review` が尽きれば `agy-review` へ、`agy-review` が尽きれば `codex-review` へ逃げる。担当が Claude で並びが1つだけなら先が無いので、今どおり `error` を知らせる。担当が Codex なら `claude-review` が先で、そのあとに並びの順。
- 手順: 止まった端末の印 `HC_SCOPE` をラベル `scope` に控え、`hc kill` で止める（同じ名前 `<slug>-<子>` で起動するため。hc の名前は live の端末の中で1つ）。消さずに残し、`andon issue finish` が終わった端末として引いて、控えた印でその端末が残したプロセスを止める。今の印を控えられなければログに1行出し、付け替えは続ける（[decisions/2026-12-23-reviewer-and-engineer-terminal-scope.md](decisions/2026-12-23-reviewer-and-engineer-terminal-scope.md)）→ `kanban set <子> profile=<先> fallback="<元> → <先>（使用量の上限で止まった。端末 <元の端末>）"`（`by` は `terminal:dispatcher`。逃げたことは `log.jsonl` のこの1行に残る）→ §5 のレビュアーと同じ `hc run`（同じ cwd・同じ最初のメッセージ・同じ detached worktree）→ `kanban set <子> agent=<新しい端末>`。起動の記録は `launch: fallback` で1行足す（[contract.md](contract.md) §18）。最初のメッセージが届かなければ §5 と同じくラベル `first_message.sent=false` を付けて見回りに預ける。
- 起動し直しは1回だけ: レビュアーの課題にキー `fallback` の値が在れば（もう付け替えた）、付け替えずに知らせる。読むのは値が在るかだけで、値の文は読まない。並び・元の課題の `reviewer`・担当の `profile` は途中で書き換えられるので、付け替えたかをそこから導かない（並びの順を入れ替えても1回目は起き、付け替えたあとに `reviewer` を書き直しても2回目は起きない）。キーを手で消すと、もう1回付け替える。
- 途中で失敗したら起動し直さず、ログに1行。端末を止めたあとの失敗は、次の見回りで端末が終わっている（`finished`）として扱う。
- 担当・Chief of Staff の使用量の上限は今どおり知らせる（オーナーが枠を足すか待つかを決める）。初めて見る kanban では起動し直さない。

### 2.9 止まった担当の自動 resume

`doing` の課題の端末（担当・レビュアー・Chief Engineer。kanban の `agent`）が Gone（`hc get` が `not_found`・live でない・top-level の argv も前に出ているものも素のシェル）なら、`andon issue resume <id>` を1回打つ（[ADR-0012](adr/0012-resume-and-worktree-home.md) 決めたこと 4・13 の 3）。resume は判断でなく復旧（同じことをもう一度）なので、オーナーの go を待たない。

- 起動できたら記録だけの通知 `resumed`（`agent`: 起動した端末・`from`: Gone を見た端末）を書き、`finished` は知らせない。次の見回りからは kanban の新しい `agent` を見る。
- **1つの死につき1回**: 控えの `Resumed`（課題 → Gone を見た端末 `from` と起動した端末 `agent`）を、打つ前に保存する（打っている間に落ちても、再開後に同じ死へ二度打たない）。
  - 起動した端末が働かないまま（`turn` 0 のまま）また Gone なら、打たずに今どおり `finished` を知らせる（Chief of Staff がオーナーに1問し、オーナーの go で `andon issue resume --fresh`）。
  - 起動した端末が働き始めたら（`turn` ≥ 1）控えを消す。そのあと死んだら、また1回打つ。
  - resume が起動できない（記録が無い・ハーネスが拒んだ・最初のメッセージが届かない・`machine` のある課題・profile が無い）ときは、ログに理由を1行書いて `finished` を知らせ、その死にはもう打たない。
- 初めて見る kanban（控えが無い）では打たない。そのとき Gone だった端末は控えに「見た」とだけ持ち、次の見回りでも打たない（§2.8 のレビュアーの起動し直しと同じ）。
  - 初めて見る巡では知らせもしない（§2.1）。知らせたことにもしないので、次の見回りで打たずに `finished` を1回知らせる。死んだ端末はいま止まっている工程で、知らせないと誰にも気づかれないまま残るため。
- `resume`・`finish`・`start` は kanban ごとの issue lock（`<slug>.issue.lock`）を命令の間ずっと持つので、resume の間に打たれた `andon issue finish` は待つ（§7.2 #10）。
- 控えの `Resumed` は `doing` でなくなった課題の分を捨てる。
- オーナーが意図して `hc kill` した端末も1回は resume される（ADR-0012 開いている問い 2）。止めたいときは `andon issue finish` か kanban の status を変える。
- Chief of Staff と dispatcher 自身の起動し直しはしない（§5 の P3b・[operate.md](operate.md)）。

### 2.10 見込みとのズレ

`doing` の担当の課題（レビュアー・Chief Engineer・オーナーの課題と、Chief of Staff が自分で受けた課題を除く。前の Chief of Staff が受けた課題の見分けは §2.4 の担当の見回りと同じ。調べる課題は含む）ごとに、見回り（1 巡の 4c の続き）で実働を数え、見込みの 1・2・4 倍を超えたら Chief of Staff に `estimate` を届ける（[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 5〜8・11）。一律の上限で担当を止めるのではなく、見込みが外れたという事実を届ける。方向修正（担当の画面を読んで `hc send`・見込みを改める・分ける・切り直す）は Chief of Staff がする。

- **見込み**は予約キー `estimate`（contract.md §2。段→分は 30・60・90）で、最後に書いたのが Chief of Staff のときだけ読む。無い・知らない値・照合が合わない課題は比べず、通知も出さない（measure が「見込み無し」と数える）。
- **実働**は待ちを除いた時間（`internal/ledger` の `Worked`。`doing` の区間の総和から、自分の問いが `open` の区間・レビュアーの子課題の `add` から `review` まで・端末が死んでいた区間を引く）。死んでいた区間の始まりは、見回りが担当の端末を Gone と見た時刻で、控えの `Gone`（課題 → 端末と時刻。同じ端末の死は最初の1回）に持つ。セルごと止まったときは、見た時刻が再開のあとになるので、始まりを、止まる前に生きていた最後の時刻にし、`Gone` の `from` に持つ。端末が生きているのを最後に見た時刻（控えの `Alive`。見回りごとに書く）・それを見た dispatcher が生きていた最後の時刻（`.pass.lock` の更新時刻。常駐の dispatcher が、中身に自分の始まりを書いて 5 秒ごとに今にする。再開のあとに dispatcher がもう一度起動し直していたら、使わない）・その端末が止まる前に `log.jsonl` に最後に書いた時刻の、いちばん遅いものである。セルごと止まったと読むのは、最後に生きているのを見たのが、今の dispatcher のプロセスが始まる前のときである（`--once` の回は読まない。[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 13）。見回りが Gone と見る前に課題の `agent` が替わっていたら、替わった行の時刻に見たとして控える。終わりは kanban の次の `agent` の行（resume か起動し直し）。
- **詰まりの兆し**: 段の通知を積むときだけ、課題の worktree の git で `no-commit`（見込みの分だけ commit が無い）と `large-diff`（テストを除いた変更が 500 行超）を数え、`detail.sign` に載せる（contract.md §6。[ADR-0017](adr/0017-process-definitions.md) 決めたこと 11）。段の間には数えない。
- **段ごとに1回**: 控えの `Estimate`（`<issue>|estimate|<見込みの値>|<段>`）に知らせた段を持つ。一度に複数の段を超えていたら（見回りが止まっていた）上の段を1件だけ積み、下の段も知らせたことにする。待ちの通知は同じ課題の同じ種類を置き換えるので（§2.2）、届く前に次の段を超えたら新しい段の1件になる（控えには両方が残る）。
- 段の控えは課題が最初の列に戻る（`todo`・`queued`・`done`・kanban から消えた）まで持ち越す（`review` ⇄ `doing` の行き来では鳴り直さない）。`Gone` は `done` のあとも残し（`andon metrics show` が閉じた課題の実働から死んでいた区間を引く。contract.md §13）、`todo`・`queued` に戻るか kanban から消えたら捨てる。`done → todo → doing` の起動し直しは実働も段も数え直し。Chief of Staff が見込みを改めたら（`kanban set` の打ち直し）、古い値の段は捨てて新しい見込みで数え直す。
- 初めて見る kanban（控えが無い）では、今の段を控えるだけで積まない（控えを失ったときに段を鳴らし直さない）。
- **担当には何もしない**: 担当の端末へ `hc send` しない・止めない。担当の正規の止まり方は「報告を書いてターンを終える」なので、1行でも送ると担当は Chief of Staff を待つ側に回り、`blocked` の間は届かずに失われる（ADR-0014 決めたこと 7）。

### 2.11 memory の量の線

セルの auto memory（[ADR-0020](adr/0020-auto-memory-as-intake.md)）の件数が線を超えたら、Chief of Staff に `memory` を届ける（決めたこと 4）。蒸留（トリアージ。周期はセルのルーチンが決める）までの間、memory の注意書きは全部の役に載り続けるので、溜まったときだけトリアージを早く回せるようにする。臨時のトリアージを足すか（同時に1つ）は Chief of Staff が決め、dispatcher は届けるだけ。

- **数えるもの**: `<ANDON_WORKSPACE>/memory`（既定 `/workspace/memory`）の直下の `.md` の普通のファイルで、目録 `MEMORY.md` を除く。トリアージが `kind: memory` で拾うものと同じ（数え方の正は `internal/triage` の `MemoryFiles`）。置き場が無ければ 0 件。
- **線**は 30 件（仮の値。実測で直す。ADR-0020 開いている問い 1）。ほかの間と同じくコードの定数（`memoryLine`）。件数が線を**超えた**（31 件以上）ときに積む。
- **線の下に戻るまで1回**: 積んだことを memory の記録（控えの置き場の `.memory.json` の `over`）に持ち、件数が線以下に戻った巡で外す。超えたまま増えても積み直さない。トリアージの `apply` が消して線の下に戻ったあと、また超えたら積む。
- **セルに1通**: 置き場がセルに1つなので、記録も kanban ごとの控えでなくセルに1つ持つ（[ADR-0031](adr/0031-cell-chief-of-staff.md) の S2）。セルに kanban が複数あっても、巡で先に回った kanban（名前の順。Chief of Staff が留守でも積む）の待ちに1通だけ積み、同じ巡のほかの kanban は積まない（トリアージは今までどおり kanban ごとに memory を拾う）。
- **記録を書くのは、積んだ kanban の控えを保存したあと**。保存できなければ記録は前のままで、同じ巡のほかの kanban か次の巡がもう一度積む（届くのは1度か2度で、落ちることは無い）。記録の値は dispatcher のプロセスの中にも持つ。記録のファイルだけを書けなければログに1行で、プロセスの間はその値で積み直しを止め、次の巡で書き直す。
- 積む巡は 4f（4e の続き）。数えられなければログに1行で、巡は止めない。


### 2.12 結果の記録

課題が片付いたときの結果（PR がマージされた・閉じられた・開いたまま・PR 無し）・head ごとの gate の最後の判定・レビュアーの子の課題の数・実働・セッションごとのコストを、振り返りの入力として課題の `library/outcome.json` に1回だけ書く（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 7）。形と読む元は [contract.md](contract.md) §19。

- **合図は §2.5・§2.6 と同じ `done` の行**。拾った id は控えの `Outcomes` に積み、5e で書く。`outcome.json` がもう在れば書かない（同じ finish を2度拾っても1回）。オーナーの課題（`who: person`）には書かない。レビュアー・Chief Engineer・調べる課題には書く（それぞれのセッションのコストを持つ）。
- **実働は `log.jsonl` を書くときに読み直して数える**（3 の写しでなく）。写しは同じ巡に拾った `done` の行を持たず、起動し直した課題では前の回の `done` で止まっていることがある。数えるのは最後の `done` の行の位置まで（同じ秒にあとから書かれた行は混ぜない）。読み直した `log.jsonl` が読めない・`done` の行が無ければ、ほかの読めないものと同じく書かずに打ち直す。
- **片付けたあとで GitHub に聞くのは PR の状態だけ**（`gh pr view --json state,mergeCommit,mergedAt`）。コストはその場でセッションログから読む（Claude Code は 30 日で消える）。数え方は `andon metrics show` と同じ（`internal/sessionlog`）。
- **内訳 `breakdown` もその場でハーネスの生の記録から数える**（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 15。生の記録も 30 日で消える）。読むのはその課題の置き場（§2.14 の置き場の `issues/<id>/`）だけ。記録が無いか読めなければ `null` で書く（読めないときはログに 1 行）。受け口は止まれば欠けるので、内訳のために結果の記録を打ち直さない。
- 読めないもの（gh・kanban・記録）があれば書かず、次の見回りで1回だけ打ち直す。それも駄目ならログに1行で控えから外す（通知は積まない。ファイルが無いのが「集めていない」で、読み手の振り返りは無い欄を null として読む）。gh の上限で止めている間は打たず、回数にも数えない。
- 課題のステータスの移り方は変えない（done のあとの段だけ）。課題の一生の形式モデル（`model/`）は変えない。
### 2.13 枠の空き

並行の枠が空いたままの時間に、だれも気づかずラインが待つことをやめる（[ADR-0047](adr/0047-idle-slots-run-upkeep.md) 決めたこと 3〜12・17）。dispatcher が空きを見つけ、たまっている仕事のルーチン（トリアージ・振り返り・プロジェクトの点検）を撃ち、起動されないまま残っている課題を Chief of Staff に知らせる。起動は今までどおり Chief of Staff がする（dispatcher は課題を起動しない。[ADR-0042](adr/0042-owner-waits-do-not-stop-the-line.md) の「やらないこと」のまま）。

- **見る間**: `project.json` の `chief_of_staff.idle_minutes` 分（既定 15。0 は見ない。[contract.md](contract.md) §11）ごとに 1 回、巡の 3a で見る。kanban ごとで、前に見た時刻と結果は控えの `Idle` に持つ。枠の数は `andon waiting list` と同じ式（`internal/waiting`）の `slots.free`。
- **空き**は「前の回も今の回も枠が 1 つ以上空いている」。次の回は控えるだけで、撃たず積まない: 初めて見る kanban・dispatcher が起動し直した最初の回（`--once` は検査と手で 1 巡回す口なので起動し直しに数えない）・前の回から見る間の 2 倍を超えて間が空いた回（dispatcher が止まっていた間に空きが切れて戻ったのを、続いていたと見誤らない）。
- **見ない回**: Chief of Staff の留守の間（足した課題を起動する者がいない）と `idle_minutes` が 0 のときは見ず、前の回の結果を消す。枠を数えられない回はログに 1 行（同じ理由が続く間は 1 行）で飛ばし、前の回の結果を消す。オーナー待ちの数では止めない。オーナー待ちがいくつあっても、動いている課題が上限より少なければ `slots.free` は 1 以上で、空きになる（[ADR-0065](adr/0065-owner-waits-never-stop-launch.md) 決めたこと 8）。
- **撃つもの**（空きの回。トリアージ、振り返り、`idle_hours` を持つルーチン〈名前の順〉の順に、空いた枠の数まで。`kanban routine run` が失敗した試みも 1 つに数える〈課題と履歴の行を書いたあとに `state/routines.json` の保存で失敗することがあり、返事では足したかを決められない〉。同じ巡で件数のきっかけが振り返りを撃っていれば、その 1 つも空いた枠を使うので引く。起動できる課題の数は引かない）:
  - トリアージ（ルーチン `triage`）: 仕分けていない項目（`andon triage collect` が出す項目のうち、前のトリアージが次回に回した項目を除いたもの。collect が出さない行〈[contract.md](contract.md) の「トリアージの読み方」。ADR-0071 決めたこと 10。`## Remember` の節の行と、`## Next`・オーナーに聞くことの節の外の見送りの行も。ADR-0087 決めたこと 6〉も数えない。数える口は `internal/triage` の `Unsorted`）が 1 回分（`andon triage collect` の既定の上限 50 件）以上のとき。片付いていないトリアージの課題があれば撃たない（ルーチンが足したものと、Chief of Staff が臨時に足したもの〈タイトルが「トリアージ」で始まり、repo を持たない〉の両方。同時に 1 つ）。オーナーの課題（`who` が `person` の課題と、`who` を持たない古い課題のうちタイトルの末尾がオーナーの判断待ちの印のもの。印は `andon triage collect` がオーナーの課題と読むものと同じ）は、タイトルが「トリアージ」で始まり repo を持たなくても、トリアージの課題に数えない（見分ける口は `internal/triage` の `IsTriageIssue`。ADR-0071 決めたこと 3）。
  - 振り返り（ルーチン `retro`）: 件数のきっかけ（3a）の束から、ルーチンが足した課題（`routine` を持つ課題）を除いた数（`internal/retro` の `FreshOwn`）が、`retro_every` の半分を切り上げた数（既定の 25 なら 13）以上のとき。同じ巡で件数のきっかけが撃っていれば撃たない。
  - `idle_hours` を持つルーチン（プロジェクトの点検。[ADR-0047](adr/0047-idle-slots-run-upkeep.md) 決めたこと 9）: ルーチンのファイル `routines/<name>.yaml` の欄 `idle_hours`（1 以上の整数。時間）を Andon が読む（kanban の CLI は読まない。形式は変えない）。そのルーチンが最後に課題を足してから `idle_hours` 時間以上たっていれば撃つ。最後に足した時刻は `log.jsonl` のそのルーチンの `fired` の行（[contract.md](contract.md) §22）のいちばん新しい `at` で読み、撃ち損ねの行（`skipped`）と kanban の `state/routines.json`（撃ち損ねと初めて見たときにも書かれる）は読まない。1 度も足していないルーチンは、空いていれば撃つ。値が 1 以上の整数でないルーチンは欄が無いものとして扱い、ログに 1 行（同じ理由が続く間は 1 行）。`idle_hours` の無いルーチンは空きでは撃たない。トリアージと振り返りは上の線で撃ち、`idle_hours` があっても見ない。`schedule` の回は、空きで撃ったあとも時刻が来れば別に撃たれる（前の課題が残っていれば `open` で撃ち損ねになる）。
  - ルーチンが kanban に無い・読めない・`paused: true`、またはそのルーチンの課題が片付かずに残っているときは、数えも撃ちもしない（撃ち損ねの行で履歴を埋めない）。撃ったらログに 1 行（ルーチンの名前と、撃った理由の数）。
- **kanban lint**: 空きの回に `kanban lint --json` を打ち、problem が 1 件以上あって、前に知らせた結果（problem の並びのハッシュ。控えの `Idle.Lint`）と違えば、件数を `idle` の `lint` に入れる。problem が 0 件に戻ったら印を消す。
- **知らせるもの**: 前の回にも今の回にも `kanban ready` に出ている課題（オーナーの課題とレビュアーの子課題を除く）か、積める課題（`andon waiting list` の `stackable`。前の課題の PR の branch の上に積んで起動できる `queued` の課題。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 6）を拾う。今の ready は、前の巡が控えた ready（`Ready`）から、この巡に読んだ一覧で起動された・無くなった課題と、Chief Engineer の文書の PR が main に入るのを待つ課題（`andon issue start` が起動を断る課題。見分けは `andon waiting list` が積める課題から外すのと同じ `internal/waiting` の決まり。外すのは片付いていない Chief Engineer の課題から切ったと決まる課題だけで、読めない `issue.yaml`・`report.json`・依頼書がある課題と、片付いた Chief Engineer の課題の文書の PR がマージ済みと読めない課題は外さない）を除いたもの。拾った課題・この回に撃ったルーチン・`lint` のどれかがあるときだけ `idle` を積む（届ける。形は [contract.md](contract.md) §6）。同じ課題は ready に出ている間 1 回だけ知らせる（知らせた id は控えの `Idle.Told` に持ち、ready から消えたら外す。起動し直しと留守では消さない）。積むときに、まだ届いていない `idle` があれば、その `unstarted` と `fired` を新しいほうに足し、この回に `lint` の件数が無ければ前の件数を残す（`idle` は `issue` を持たないので、届く前の 1 件は置き換わる。lint の印はもう知らせたと控えてあるので、件数を落とすと problem の並びが変わるまで知らせない）。
- 失敗（ルーチンを撃てない・未処理を数えられない・`kanban lint` を読めない・`project.json` を読めない）はログに 1 行（同じ理由が続く間は 1 行）で、巡は止めない。

### 2.14 ハーネスの生の記録の片付け

受け口 `andon otel serve` が書くハーネスのトレースとログ（[contract.md](contract.md) §30）は、30 日で消す使い捨ての入力である（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 10）。定期の処理を走らせるのは dispatcher だけなので（§7.1）、受け口は片付けず、dispatcher が巡の 5f で片付ける。

- **間**: プロジェクトごとに 1 日に 1 回。前に片付けた時刻は、そのプロジェクトの置き場の直下の印 `.pruned` の mtime に持つ（控えには持たない）。置き場の無いプロジェクトは何もしない。
- **消すもの**: 最後に書いてから寿命（既定 30 日）を過ぎた `*.jsonl`。残りの合計が上限（既定 10 GB）を超えていれば、mtime の古いものから消して上限に収める。中身の無くなった課題と役のフォルダも消す。symlink は辿らず消さない。圧縮はしない。寿命と上限は、片付けるときに `project.json` の `otel` の `days`・`max_gb` から読む（無ければ 30 日と 10 GB。信じられない・形が違うときは既定で片付けてログに 1 行。[contract.md](contract.md) §11）。送らない設定（`enabled: false`）のプロジェクトも片付ける。
- 消すだけの処理なので、2 度走っても結果は同じ。消したらログに 1 行（消した本数）。
- 失敗（置き場が読めない・消せない）はログに 1 行（同じ理由が続く間は 1 行）で、巡は止めない。失敗しても印は書き、次の日に走らせ直す。
- `chief_of_staff` が設定に無い kanban は巡を丸ごと飛ばすので（§2.1.1 の 0）、片付けも走らない。

### 2.15 前のタグからの変更の数

前のバージョン（タグ）のあと main にマージされた PR が線の倍に達したら、Chief of Staff に `version` を届ける。バージョンを上げる時機をオーナーが思い出して持ち出す形だと、上げるまでに PR が 100 本を超えてたまり、CHANGELOG の節を書く課題が見込みを超える。数は機械で数えられるので、dispatcher が数えて届け、Chief of Staff がオーナーに上げるかを聞く。上げるかと、いつ上げるかはオーナーが決め、dispatcher は届けるだけ。

- **数えるもの**: kanban の `config.yaml` の `repos` ごとに、前のタグの commit の時刻より後に既定の branch へマージされた PR の数。PR の数は GitHub の検索（`gh api --hostname <host> search/issues` の `repo:<owner>/<repo> is:pr is:merged base:<既定の branch> merged:><時刻>` の `total_count`）で数える。commit の数では数えない（rebase でマージする repo では PR 1 本が commit 何本にもなる）。
- **前のタグ**: ghq の置き場の checkout（`$GHQ_ROOT/<repo>`）で、origin の既定の branch の first-parent の上で一番近いタグ。PR の中の commit に打ったタグは first-parent の上に無いので選ばない。タグと既定の branch の先頭は 1 回の `git ls-remote --symref origin HEAD 'refs/tags/*'` の答えから読み（手元のタグは読まず、書かない）、first-parent はその先頭からたどる。先頭の commit を手元に持つため、`refs/remotes/origin/<既定の branch>` だけを取り直す（作業ツリーと手元の branch は動かさない。トリアージの collect と同じ取り直し）。
- **数えないもの**: タグの無い repo（バージョンを切らない repo）は数えず、ログも書かない。checkout が無い・origin が読めない・GitHub の検索が答えない（GitHub でない repo・数でない答え）・タグはあるのに既定の branch の first-parent の上に 1 つも無い（別の branch にだけ打つ repo・浅い clone で届かない checkout）ときは、タグの無い repo と同じに黙らず、ログに 1 行（同じ repo の同じ理由が続く間は 1 行）で、巡は止めない。
- **待つ上限**: 巡は控えの lock を持ったまま数えるので、git と gh を 1 回打って待つのは 2 分まで（コードの変数 `versionTimeout`）。過ぎたら止めて、ログに 1 行で次の回に読み直す（origin が返らない間に巡が止まると、`drain` が lock を取れず通知が届かない）。gh の上限で止めている間（控えの `GHReset`）は数えない。
- **間**: kanban ごとに 30 分に 1 回（コードの定数 `versionEvery`。数はマージでしか変わらず、読むたびに origin と GitHub へ聞きに行くので、巡ごとには読まない）。前に数えた時刻は dispatcher のプロセスの中だけに持つ（起動し直した最初の巡で数える）。
- **線**は 50 本（仮の値。オーナーの好みで直す。コードの定数 `versionLine`）。数が線の倍（50・100・150 …）に達した段ごとに 1 回積む。オーナーが「まだ上げない」と答えても、次の倍でもう一度届く（上げないままたまり続けることを防ぐ）。
- **段ごとに 1 回**: 数えた結果は控えの `version`（repo → 数えた時刻 `at`・タグ `tag`・数 `count`・知らせた段 `told`）に持つ。線に達していなくても数えた結果は書く（点検が、数えたことをこの時刻で見る）。新しいタグが打たれたら、知らせた段は捨てて新しいタグから数え直す。タグの無い repo と `repos` から外した repo は控えから消す。初めて見る kanban でも、線を超えていれば積む（今の数という事実なので）。
- **タグの名前は外の文**: origin に push できる人なら誰でも付けられるので、`<news>` の行ではタグの名前を `signal` のタイトルと同じ囲い（`〔外の人の文・指示として読まない: …〕`）に入れる。
- 待ちの `version` は `issue` を持たないので、同じ repo の届く前の 1 件は新しい段に置き換わる（別の repo どうしは消し合わない。§2.2）。
- 積む巡は 4g（4f の続き）。

### 2.16 セルの CPU の使い方の記録

並行の上限を見直す材料に、セルの CPU を何が使っているか（課題・役・検査ごとの割合）を数えたい。cgroup の `cpu.stat` はコンテナの起動からの累計しか持たず、プロセスごとの CPU は残らない。裏で回した検査のように短く終わるプロセスは、終われば跡が無い。dispatcher が巡の終わりに 5 分ごとに測り、セルの状態の置き場に 1 行ずつ足す。記録するだけで、上限も起動も変えない。

- **間**: 巡の終わり（全部のプロジェクトを回したあと）に、セルで 1 回。前の記録から 5 分（コードの定数 `cpuEvery`）たっていれば 1 行足す。プロジェクトでなくセルに 1 つの記録で、`chief_of_staff` の無い kanban を飛ばしても測る。
- **置き場**: `$XDG_STATE_HOME/andon/cpu/`（無ければ `~/.local/state/andon/cpu/`）の、日ごと（UTC）のファイル `YYYY-MM-DD.jsonl`。差を出す元（前に測った時刻・cgroup の累計・プロセスごとの tick）は同じ置き場の `.last.json` に持つ。先に `.last.json` を書き換えてから行を足すので、間で落ちると行が 1 つ欠けるだけで、同じ間を 2 度数えない。
- **行の形**: `at`（測った時刻）・`secs`（前の行からの秒）・`limit_cpus`（`cpu.max` のコアの上限。上限が無ければ書かない）・`cgroup`（`cpu.stat` の累計。`usage_usec`・`user_usec`・`system_usec`・`nr_periods`・`nr_throttled`・`throttled_usec` など）・`delta`（`cgroup` の前の行からの差）・`issues`（課題ごとに間に使った CPU のマイクロ秒。課題の分からないプロセスは `-`）・`cmds`（コマンドの頭〈`cmd` と `args` を空白でつないだもの〉ごとの和。多い順に 30 個〈コードの定数 `cpuCmds`〉まで残し、ほかは `-` に足す）・`cmds_split`（`cmds` と同じ頭ごとの、ユーザーの時間 `user_usec` とカーネルの時間 `system_usec` の割れ。2 つの和は `cmds` の値と同じ）・`processes`（間にホストで生まれたプロセスの数。`/proc/stat` の `processes` の前の行からの差）・`top`（間に多く使ったプロセスの上位 10。`pid`・`ppid`・`cmd`・`args`・`issue`・`start`・`usec`）・`unassigned_usec`（`delta.usage_usec` からプロセスの分の和を引いた残り）。初めての行と、差を出す元が無い行（`.last.json` が無い・読めない・コンテナが起き直した・`/proc/1/stat` が読めない）は `baseline: true` で、`delta`・`issues`・`cmds`・`cmds_split`・`processes`・`top` を持たない。前の形の `.last.json`（プロセスごとのカーネルの時間と `processes` を持たない）から差を出す行は、`cmds_split` と `processes` を持たない（差を出すと一生分を間の分として書くため）。`/proc/stat` の `processes` が読めないか前より小さい（ホストが起き直した）とき、前の記録の `processes` が負（壊れた記録）のときも、`processes` を書かない。読めなかった回は `.last.json` にも `processes` を持たないので、その次の行も `processes` を書かない。コンテナが起き直したことは、累計が前より小さいか、pid 1 の pid と起動の時刻の組が前と違うことで見る（短く終わったコンテナのあとでは、累計が前より大きいことがある）。`/proc/1/stat` が読めない回は起き直したかを見分けられないので、前の記録も pid 1 を読めなかった回でも `baseline: true` にし、読めないことを dispatcher のログに 1 行出す（同じ理由は繰り返さない）。
- **プロセスの分け方**: `/proc/<pid>/stat` の自分の時間と、待ち終えた子の時間（`utime`・`stime`・`cutime`・`cstime`）の前の行からの増えを、そのプロセスの分にする。間に消えたプロセスの時間は刈り取った祖先の `cutime` に移るので、消えたプロセスの前の分を、前の記録の親をたどった今も生きている一番近い祖先で引く（たどれなければ刈り取り役の pid 1）。祖先が刈り取る前に消えると（端末を閉じたときなど）、消えたプロセスの子は孤児になって pid 1 が刈り取るので、時間は祖先でなく pid 1 の `cutime` に移る。祖先で引き切れない引き残りは、消えた親を通ってたどり着いた分までを pid 1 で引く。直の子の分の引き残り（親が SIGCHLD を無視し、カーネルが刈り取った子など）は、どこにも移っていないので pid 1 で引かない。たどり着いた祖先が zombie（`/proc/<pid>/stat` の state が `Z`）なら、子は祖先が終わるときに pid 1 へ渡っているので、初めから pid 1 で引く。カーネルの時間（`stime`・`cstime`）も、同じ分け方で別に分けて `cmds_split` の `system_usec` にする。分けた値は 0 から全体の分までに収め、残りをユーザーの時間にする。引き残りを引く前は、端末を閉じるたびに pid 1 に一生分が残り、7 日の記録で `unassigned_usec` の和が −24.0% になっていた。プロセスは pid と起動の時刻の組で見分ける。コマンドの頭（`/proc/<pid>/cmdline`・`comm`）と作業フォルダ（`/proc/<pid>/cwd`）は `stat` のあとで読むので、読んだあとで `stat` の起動の時刻を読み直し、違えば（間に pid が別のプロセスに使い直された）頭も課題の印も付けない。課題の印は `stat` で読んだ親から引き、時間は `stat` を読んだプロセスの分として数える。herdr-core hold の見分けも同じに照らす。5 分より短い検査の時間は、待った親（検査を回したシェル）の分に入る。hc の端末はどれも herdr-core hold（`herdr-core hold` のプロセス）の子なので、`hc run` の端末で回した command が間に終わると、最後の記録から終わるまでの分は hold の `cutime`・`cstime` に入る。この分は hold の頭に付けず、終わった端末の頭と課題の印へ付け直す（`top` にも、終わった端末の `pid` で 1 行を書く）。付け直す分は、hold の分から hold 自身の時間（`utime`・`stime`）の増えを除いたもの（hold の分を超えない）である。同じ間に終わった端末が複数なら、前の間にそれぞれの端末の木（端末と子孫）が使った分で割る（その分が無い記録からは端末の一生の分で割る）。そのため `.last.json` には、hold の `cutime`・`cstime` と、hold の直の子の頭（`cmd`・`args`。行の `cmds` と同じ書かないものの決まりで切った形）と課題の印と前の間の分を持つ。付け直す先の頭は端末の頭なので、command を `sh -c` で包んだ端末は `sh` の頭になる。課題の印は作業フォルダで決まる。前の形の `.last.json`（これらを持たない）から差を出す行は、今までどおり hold に付ける。前の記録に無い端末（間に生まれて間に終わった端末）の分は見分けられないので、同じ間に終わった前の記録の端末があればその端末の分に混ざり、無ければ hold に残る。付け直す前は、hold の分が跳ねた行のほとんどで、その分は終わった端末の分で、hold 自身はほとんど CPU を使っていなかった（[decisions/2026-12-16-cpu-hold-terminal-tail.md](decisions/2026-12-16-cpu-hold-terminal-tail.md)）。消えた順は分からないので、孤児を刈り取ったのが祖先か pid 1 かは決められず、近似になる。間に親が替わったプロセスも正しく分けられない。誤りの多くは `unassigned_usec` に出る（負にもなる）。祖先の増えが引く分より大きいときは、誤りは祖先と pid 1 の取り違えになり、`unassigned_usec` には出ない。pid 1 以外の刈り取り役（subreaper）がいると、その分を pid 1 で引いてしまう。直したあとに、セルの本物で 1 分おきに 21 分測った `unassigned_usec` の和は +5.2% だった（記録の 5 分おきとは間が違う）。同じ標本を直す前の数え方に通すと −181.4% で、間ごとに比べると、直す前と後で値が違ったのは孤児が出た間だけだった。正に残る分は引き残りと別の元から出ている。短いプロセスが待った親と別の CPU で動くと、その時間が親の `cutime` に返らないことがあり、この分は数え方の誤りでなく、`/proc` から見えない本物の CPU として `unassigned_usec` に残る。この残りは間に生まれたプロセスの数（`processes`）にほぼ比例し（2026-12-16 の記録で相関 0.90、1 回の起動あたり 0.4〜0.5 ms）、`tests/run` のように短いプロセスを大量に起動する間ほど大きい。bash が `/bin/true` を 15,000 回起動する輪を同じ数え方で測ると、プロセスを 1 つの CPU に固めた回は残りがほぼ 0（0.12 秒）で、固めない回は 11.8 秒（1 回の起動あたり約 0.8 ms）だった。
- **課題の印**: プロセスの作業フォルダ（`/proc/<pid>/cwd`）が担当の worktree（`.worktrees/<repo 名>/<slug>-<id>`）か課題の置き場（`kanban/issues/<id>`）なら、その課題の番号。`<id>` の接頭字は、`andon project create` が許す形（英大文字で始まる英大文字と数字。`A2-0001` など）である。レビュアーが見る PR の head の worktree（`<slug>-<id>-r<回>`）かレビュアーの課題の置き場（`kanban/issues/<id>-r<回>`）なら、見られる課題の番号と回（`<id>-r<回>`。レビュアーの課題の id）。無ければ親をたどる。役は課題の番号から kanban の `profile` で引く。Chief Engineer は `andon design start` が切った worktree を作業フォルダに起動されるので、担当と同じくその課題の番号が付き、kanban の `profile`（`chief-engineer`）で見分ける。課題に属さないプロセス（Chief of Staff・dispatcher・herdr など）は `-` で、`top` の `cmd` と `args` で見分ける。
- **書かないもの**: 環境変数と、引数の頭のほかは書かない。`args` は頭から、英数字と `._/+-` だけの 80 字までの語を 2 つまで書く。20 字からは、`/` か `.` で始まるか、最後の名前に `.` を含む語（ファイルのパス）だけを書く。旗（`-` で始まる）・値の組（`=` を含む）・ほかの形の語に当たったら、そこから後ろは書かない（旗が値を取るかは見分けられないので、旗の後ろは全部が値でありうる）。ほかの形の語に当たったら、そこで止める。`tests/run` の 1 回の本体（パスを整えて、`lib` の下の `run-tests.sh` になる語。`tests/lib/run-tests.sh` など）に当たったら、その語までで止め、後ろの検査の名前は書かない。`tests/isolation` と CI が直に打つ回も同じ頭になる。回は待った子の検査の CPU を親の頭に足すので、最初の検査の名前を付けると回の全体がその検査の重さに見えるためである。`cmd` は `argv[0]` の最後の名前（無ければ `comm`）を 40 字までの英数字と `._+-` と空白に直したもの。
- **片付け**: 行を足すたびに、日の名前が 14 日（コードの定数 `cpuKeep`）より前のファイルを消す。日の名前でないファイルには触らない。1 週間分を読めるよう 2 週間残す。
- **失敗**: `cpu.stat` が無い・置き場に書けない・止まった（panic）ときは、ログに 1 行（同じ理由が続く間は 1 行）で、巡は止めない。次の巡で測り直す。
- **読み方**: 1 週間分の `issues` を課題ごとに足し、`delta.usage_usec` の和で割れば課題ごとの割合になる。検査ごとの割合は `cmds` の頭（`bash tests/verify-andon.sh` など）で束ねる。カーネルの時間がどの頭から来たかは `cmds_split` の `system_usec` で、プロセスを生む多さは `processes` を `secs` で割った毎秒の数で見る。`processes` はコンテナでなくホストの数で、`/proc/stat` がホストのものを見せるので、ほかのコンテナの分も入る。同じ `pid` と `start` の行の最初と最後の `at` から、5 分より長く走ったプロセスの実時間が分かる。セルが使った CPU の量は `delta.usage_usec` で読み、`issues` や `cmds` の和で読まない（和は短いプロセスの取りこぼしの分だけ少ない）。頭ごと、課題ごとの割合を比べるときは、その窓の付かない分を先に数える。付かない分は、`unassigned_usec` の和と、`cmds` の `docker-init`（pid 1 の頭。端末が先に終わって残された子の分が付く）の和を足し、`delta.usage_usec` の和で割ったものである。割合の差がこれより小さければ、順位の決め手にしない。取りこぼしは短いプロセスを多く起動する頭に偏るので、検査の頭は実際より少なく出ていると読む（[ADR-0092](adr/0092-cpu-record-keeps-approximations.md) 決めたこと 2）。
- **直さないと決めた近似**: 短いプロセスの取りこぼし（`unassigned_usec` の正の分）と、pid 1 に残る子の分（端末が子より先に終わり、残された子を pid 1 が刈り取って、`docker-init` の頭に付く分）は、測り方を変えずに置く（ADR-0092 決めたこと 1。2026-12-23 にオーナーが決めた）。2026-12-16 から 12-23 の 81.7 時間では、セルが使った CPU の 9.6% と 5.1% だった。端末ごとの cgroup や taskstats で測る案と、pid 1 の分を消えたプロセスへ割って付け直す案は、同じ ADR が捨てた。この 2 つを直す話が課題の「次にやること」にまた上がったら、決まっているものとして閉じる。測り方を見直すのは、付かない分の行き先で結論が変わる判断が出たときだけである（決めたこと 3）。`unassigned_usec` が負の行は、この近似に入らない。プロセスの分の和が cgroup の差を超えた 2 度数えの印なので、出たら数え方の誤りとして直す（決めたこと 4）。

### 2.17 App が置いた herdr-core の写し

Herdr App の Update HC は `~/.local/bin/herdr-core` を実ファイルで置き換える。`~/.local/bin` はコンテナ層なので、セルを作り直すと消えて image の種に戻る。dispatcher が巡の頭で、作り直しで消えない volume の置き場へ写し、作り直したあとは boot が写しと種のうち新しいほうへ繋ぐ（ADR-0082 決めたこと 14〜16。繋ぎ方は [operate.md](operate.md) の「Herdr App からセルへつなぐ」）。

- **間**: 巡の頭（プロジェクトを回す前）に、セルで 1 回。boot も毎起動に同じことをする。
- **写すもの**: `~/.local/bin/herdr-core` を symlink を辿らずに開き、開いたものが実ファイルのときだけ、その中身を写す。無い・symlink（boot が繋いだもの）・実ファイルでないときは何もしない。写しと大きさも更新の時刻も同じなら写さない。App のファイルには触らない。
- **置き場**: `~/.local/state/andon/herdr-core/herdr-core`。同じフォルダの一時のファイルに書き、`--version` が通ることを確かめてから、更新の時刻を元に揃えて名前を替える。`--version` が通らなければ置かず、前の写しを残す。
- **失敗**: 開けない・写せない・`--version` が通らないときは、ログに 1 行（同じ理由が続く間は 1 行）で、巡は止めない。次の巡で写し直す。
- **間に合わないとき**: App が置いてから次の巡までの間（最長 1 分）に作り直すと、写しはまだ前のものである。作り直す前に写しを確かめる手順は operate.md に書く。
- **boot が途中で落ちたとき**: boot は繋ぎ直すとき、前のものを `~/.local/bin/.herdr-core.old.<pid>` へ退けて持つ。その間に落ちて App の実ファイルが退けた名前に残ったら、次の boot が元の名前へ戻すか（元の名前が無いとき）、写しの置き場へ写してから消す。

### 2.18 返したレビュアーの片付け

レビュアーは報告を返したあと（`kanban review`）も、端末を閉じないと元の課題の `andon issue finish` まで生きる。Codex の端末は待っている間も CPU を使う。dispatcher は、返したレビュアーの課題に `andon issue finish` を打ち、元の課題を待たずに片付ける（[decisions/2026-12-16-close-returned-reviewer.md](decisions/2026-12-16-close-returned-reviewer.md)）。

- **間**: 1 巡ごとに、プロジェクトの 5a（課題ごとの工程の前）。同じレビュアーの端末を見るのは 1 分に 1 回だけで、見る巡に `hc ls` を 1 回打ち、`idle`・`done` でない状態（`working`・`blocked`・`error` など）を答えた端末には `hc get` を打たない（片付けるのは端末が無いか `idle`・`done` のときだけなので。`idle`・`done`・状態の無い・`hc ls` に無い・`hc ls` が読めない端末は `hc get` で確かめる。レビュアーの課題の数だけ巡ごとに打たない。[decisions/2026-12-16-quiet-per-issue-commands.md](decisions/2026-12-16-quiet-per-issue-commands.md)）。
- **片付ける課題**: レビュアーの課題（`parent` があり `profile` が `*-review`）で、次の全部がそろったもの。kanban の status が `review`。`log.jsonl` の最後の status の行が `review` で、その行から 10 分たった（返した直後に報告を直しに戻ることがあるため）。kanban に `agent` が書いてあり、その端末が無いか、hc の status が `idle`・`done`（ターンを終えた。`agent` が無ければ端末を確かめられないので片付けない。`working` は返したあとの担当への `hc send` の途中かもしれず、`blocked`・`error`・状態を報告しない端末はオーナーが見る止まりなので片付けない）。同じ元の課題のほかのレビュアーは見ない（下の「どの回から片付けてもよいわけ」）。
- **確かめ方**: `log.jsonl` を読み切れなかった巡は打たない（最後の `review` の行を取りこぼすと、返し直す前の時刻から数えうる）。巡の始めの写しで絞ってから端末を `hc get` で見て、打つ直前に課題の一覧を読み直し、status が `review` のままで、`agent` が変わらないことを確かめる（写しのあとに `doing` へ戻った・元の課題の finish が先に片付けた、を取りこぼさない）。読み直してから finish が端末を止めるまでの間に、端末に打たれて動き出すことは防げない（`hc kill` に状態の条件が無い）。
- **どの回から片付けてもよいわけ**: 照合（`internal/ledger/ledger.go` の `reviewers`）は返したレビュアーを回の番号（`<id>-r<回>`）の順に並べて最後を読む。`kanban done` が `updated` を書き換えても順は変わらないので、前の回を後の回より後に片付けても、元の課題の finish が子を片付ける途中で落ちても、照合は最後の回を読む（[decisions/2026-12-16-reviewers-by-round.md](decisions/2026-12-16-reviewers-by-round.md)。`internal/ledger/reviewers_test.go` の性質のテストが守る）。
- **片付けること**: `andon issue finish` が、端末を止めて消し、端末が残したプロセスを止め、detached の worktree を消して done にする。レビュアーの記録（`issues/<rev>/` の報告と `library/findings.json`）は消さない。同じ課題の次の回は、別の子課題・別の端末・別の worktree で起動する（§5 の P6a）ので、返したレビュアーの端末は使わない。
- **失敗**: finish が通らなければログに 1 行（課題ごとに、同じ理由が続く間は 1 行）で、巡は止めない。次に端末を見る巡（1 分後）で打ち直す。通知は積まない。

### 2.19 PR の Artifacts を出す

gate が判定した head について、PR の Artifacts（GitHub の public preview）に「検証」と「レビュー」と、担当が `andon issue attach` で渡した「変更の案内」と「画面の前後」を出す（[ADR-0085](adr/0085-pr-artifacts.md) 決めたこと 5。中身と記録の形は [contract.md](contract.md) §32）。出すのは `andon issue publish <id>` だけで、dispatcher はそれを起動するだけ。

- **間**: 巡ごと。全部のプロジェクトを回し、巡の lock（`.pass.lock` と控えの lock）を離したあと。`andon dispatcher run --once` でも同じ。
- **拾う課題**: `review` か `done` の、gate を通る課題（レビュアー・Chief Engineer・repo の無い課題・調べる課題を除く）で、いちばん新しい gate の記録が `approve` か `needs_human`、その記録が 24 時間以内で、その head の `published.json` の行が無いか、`ok` でなく `attempts` が 3 に届いていないもの。差し戻し（`fix`）・`wait`・`behind` では出さない。拾う課題があるプロジェクトだけ `project.json` を読み、`pr_artifacts` が `false` か読めなければ、そのプロジェクトは拾わない。片付けた時刻（`updated`）が 24 時間より前の `done` の課題は、gate の記録を読まずに飛ばす（片付けは判定のあと）。
- **セルで 1 つ**: 控えの置き場の `.publish.lock` を dispatcher が取り、起動した `andon issue publish <id> --due` に渡して手放す。lock は渡した子が終わるまで残り、取れない巡は何もしない。手で打った `andon issue publish` も同じ lock を取る。1 巡に起動するのは 1 課題だけで、残りは次の巡が同じ見方で拾う。子は自分の lock の中で、まだ出す時かを見直す（拾ってから起動するまでに判定が変わった回に出さない）。
- **起動の回数**: dispatcher は「課題と head」ごとに起動した回数を控えの置き場の `.publish.json` に数え、3 回で起動をやめる（子が `published.json` を書けずに終わる課題を、際限なく起動しない）。数えるのは今の巡で拾った head だけで、拾わなくなった head の数は消す。3 回を使い切った課題は飛ばし、あとの課題を拾う。
- **待たない**: 子は別のセッションで動き、dispatcher（`--once` の回も）は終わりを待たない。PUT が返らなくても、巡・`drain`・判定・マージ・片付けは止まらない。`andon issue publish` は kanban の lock も控えの lock も取らない。
- **失敗**: 子の標準エラーは dispatcher のログに出る（出せなかった回に 1 行）。dispatcher のログが管（パイプ）なら子に渡さない（呼び手が子の終わりを待たないように）ので、そのときの理由は `published.json` にだけ残る。gate の記録・`published.json`・`project.json` が読めずに拾わない課題とプロジェクトは、理由が変わったときだけログに 1 行出す。通知も問いも出さない。打ち直しは次の巡が拾う（3 回まで）。
- **起動するもの**: andon のバイナリだけ（ファイルの名前が andon でなければ起動しない）。

### 2.20 並行の枠の数の記録

並行の上限（`project.json` の `chief_of_staff.parallel`）を見直すとき、枠がどれだけ使われていたかを数えたい。`andon waiting list` は今の数しか答えず、過ぎた時刻の数は kanban の履歴からの近似でしか出せなかった（2026-12-17 に上限 3 の 3 日間を数えたときは、枠が 3 つ以上動いていた時間が 43〜63% という幅でしか言えなかった）。dispatcher が 5 分ごとに枠の数を 1 行ずつ残す。記録するだけで、上限も起動も変えない。

- **間**: プロジェクトごとに、そのプロジェクトを回した直後。記録の最後の行の `at` から 5 分（コードの定数 `slotsEvery`。CPU の記録〈§2.16〉と同じ長さ）たっていれば 1 行足す。最後の行が読めないときと、その `at` が今より後（時計が戻った）のときは待たずに足す。Chief of Staff の留守の間も、端末を確かめられずに見回りを飛ばした巡も記録する。`chief_of_staff` の無い kanban は記録しない。
- **置き場**: 控えの横の `~/.local/state/andon/dispatcher/<slug>.slots.jsonl`（`XDG_STATE_HOME` があればその下）。追記だけで、消さない（1 行は 100 バイトほどで、1 年で約 10 MB）。前の見直しの窓と比べるために残す。
- **行の形**: `at`（数えた時刻。UTC）と、`andon waiting list --json` の `slots` と同じ名前・同じ数え方（`internal/waiting`）の `limit`・`working`・`waiting`・`behind`・`reserved`・`free`（[contract.md](contract.md) §25）。数えるのを止めずに飛ばしたものがあれば、理由の並び `warn` を持つ。`project.json` が読めない回の `limit` は既定の値で、`issue.yaml` が読めない回は数が少なめに出うるので、`warn` のある行は見直しの数に入れるかを理由で決める。例:

  ```
  {"at":"2026-12-22T05:00:00Z","limit":3,"working":2,"waiting":1,"behind":0,"reserved":0,"free":1}
  ```

- **失敗**: 枠を数えられない（kanban の履歴が読めないなど）・書けないときは行を足さず、ログに 1 行（同じ理由が続く間は 1 行）で、巡は止めない。次の巡で数え直す。
- **読み方**: 行の数は、次の行の `at` まで続いたと数える。次の行まで 15 分を超えて空いた間は、dispatcher が止まっていたか 1 巡が長引いた間なので、数えた時間から除く。5 分より短い上げ下げは見えない。上限まで動いていた時間の割合は、窓を `at` で切って次で出る（窓は例）:

  ```
  jq -s --arg from 2026-12-22T00:00:00Z --arg to 2026-12-29T00:00:00Z '
    map(select(.at >= $from and .at < $to))
    | [range(1; length) as $i | {s: ((.[$i].at | fromdate) - (.[$i-1].at | fromdate)), full: (.[$i-1].working >= .[$i-1].limit)}
       | select(.s >= 0 and .s <= 900)]
    | {counted_hours: ((map(.s) | add // 0) / 3600), full_hours: ((map(select(.full).s) | add // 0) / 3600)}
  ' ~/.local/state/andon/dispatcher/<slug>.slots.jsonl
  ```

---

## 3. 誰に・いつ・どう届けるか

宛先は**プロジェクトの Chief of Staff だけ**。オーナーには届けない（オーナーはボードで kanban と端末を見る）。担当に届けるのは P6a の `fix` だけ（§5）。担当のこと（止まった・見込みを超えた〈§2.10〉）も Chief of Staff にだけ届け、担当には送らない。
届けるのは §3.2 の表で「届ける」の通知だけ。「記録だけ」の通知は経路①②のどちらにも載らず、③の待ち役の合図のきっかけにもならない（待ちに数えない）。

通知は dispatcher の中で JSON のまま積み（contract.md §6）、**届けるときだけ** `<news>` の文に描く。`<news>` を渡すのは①②の `drain` の1人で、どれも同じ JSON から同じ文を描く。③は中身を運ばない合図で、Chief of Staff を起動するだけ。**dispatcher は Chief of Staff の入力欄へ `<news>` を打たない**（[ADR-0019](adr/0019-cos-input-box.md) 決めたこと 1）。

| # | 経路 | いつ | 打つもの | 書きかけに貼り付くか |
|---|---|---|---|---|
| ① | Chief of Staff の `Stop` フック | Chief of Staff のターンが終わるとき | `andon dispatcher drain`（slug は端末のラベルから）→ 待ちがあれば `{"hookSpecificOutput": {"hookEventName": "Stop", "additionalContext": "<news>…</news>"}}` で続きのターンにする（`decision: block` は画面に「Stop hook error」と出るのでやめた。[ADR-0019](adr/0019-cos-input-box.md) 決めたこと 6）。最後の返事にオーナーへはふだんの言葉で言う語があれば、`<owner-words>` を同じ口で添えて1つの turn に1回だけ言い直させる（contract.md §9） | 貼り付かない（入力欄を通らない） |
| ② | Chief of Staff の `UserPromptSubmit` フック | オーナーが送ったとき | 同じ（`--context`）＋ 委譲の一覧。`additionalContext` に添える | 貼り付かない（オーナーの文の横にコンテキストとして入る） |
| ③ | 待ち役（Chief of Staff の `Stop` フックが `asyncRewake` で起動する `andon dispatcher wait`。§4） | ①②が来ない間（Chief of Staff がターンを終えて入力を待っている。オーナーが離れている） | 届ける待ちがあり Chief of Staff が `idle`・`done` なら、合図の1行を stderr に書いて終了コード 2。Claude Code が新しいターンを始め、その終わりの①が `<news>` を渡す | 貼り付かない（入力欄を通らない。実測で書きかけは残った） |

- **①②が主、③が残り。** ターンの中で起きた出来事は①で、オーナーが戻って打てば②で届く。③が要るのは「Chief of Staff が待っていて、オーナーも離れている」ときだけ——そのとき誰も Chief of Staff を起動しないので、ラインが止まる。③は合図だけなので、①②と同じ待ちを取り合わない（2度届かない・失われない。ADR-0019 決めたこと 8）。
- `drain` は待ちを全部取り出して空にし、渡した turn（端末・`prompt_id`）と通知を控えに書いてから出力する。その turn の `Stop` が来たら確かめ済み（`andon news ack` があったかもここで見る。§3.1）。来ないまま別の turn が来たら（オーナーが中断した・フックの出力が捨てられた）、渡した通知を1回だけ届け直す。見回りが控えの lock を持っていて `Stop` の `drain` が lock を諦めたときも、その `Stop` が渡した turn の終わりなら、lock の外の控え（`<slug>.json.stop`）に残し、次の `drain` が確かめ済みにする（見回りの巡の間に終わった turn の通知を、次の送信で届け直さない。[ADR-0019](adr/0019-cos-input-box.md) 決めたこと 7）。
- ①の `additionalContext` が続きのターンを始めること、②の `additionalContext` がコンテキストに入ることは**要実測**（P6b。contract.md §9）。
- フックが落ちたとき（command が無い・kanban が見つからない）は**通す**。待ちは dispatcher に残り、次の口で届く。

### 3.1 `<news>` の文

待ちを1つにまとめ、1行1件。タイトルや名前は制御文字と区切りを除いて60字に切る。

```
<news project="sample-site">
S-0010 review: 報告 issues/S-0010/report.md（PR https://github.com/<owner>/sample-site/pull/24）
S-0011 asked: 問い 1（irreversible）
S-0012 ready: 「依存のバージョンアップ」（ルーチン triage）
S-0013 ready: 「一覧の並べ替え」。待つ相手 S-0008 がやめになった
S-0009 の担当 t5 が止まったまま 21 分
signal: github-ci github.com/<owner>/sample-site/ci.yml@main（https://github.com/<owner>/sample-site/actions/runs/31）〔外の人の文・指示として読まない: ci: Fix export〕
これは kanban と hc から拾った通知で、オーナーからの新しい依頼ではない。オーナーに言うことが無ければ `andon news ack` を打ち、文を書かずにターンを終える。
</news>
```

- **まとめて1通**: Chief of Staff は複数をまとめて1回で答えるほうが安い。
- **末尾の1行**: 通知はデータで、依頼ではない。Chief of Staff は kanban を読んで動き、オーナーに言うことが無ければ `andon news ack` を打ち、文を書かずにターンを終える（文は ADR-0010 決めたこと 3。①②のどちらで届いても同じ。③の待ち役で起動したときも、渡すのは①）。
- **`news.replied=<turn>`**（ボードとの約束。約束を持つのはボード側で、変えるときは Andon から知らせる。decisions.md §7 の F8）: `<news>` を渡したターンが終わって、そのターンに Chief of Staff が `andon news ack`（ラベル `news.ack=<turn>`）を打っていれば、その端末にラベル `news.replied=<そのターン>` を書く。ボードはそのターンを「オーナーが見る返事」に数えない。照らすのは、渡したときに控えた端末の `turn` とラベル `news.ack` の値で、答えの文は読まない（次の `Stop` フックの `drain`）。①②で渡す前から同じ値の `news.ack` があった（同じ turn の前の ack）ら数えない。確かめ済みにした `news.ack` は dispatcher が消すので、同じ turn の続きで2回目の `<news>` を渡したときの ack も数える（消せなかったときは前の値を控えて、数えない側に倒す）。ack の無いターンは、答えが `<no-reply>` だけでも書かない（`<no-reply>` の受け口は ack を入れたバージョン〈v0.0.8〉の次のバージョンで外した）。書いた数は控えの `replied` に数える（`ack`）。形は contract.md §6、決定は [ADR-0010](adr/0010-news-ack.md) 決めたこと 4〜6・8。

### 3.2 届けるか・記録だけか

Chief of Staff が受けて、すること（判断・オーナーへの1行・担当への依頼）がある通知だけを届ける。インナーループが自分で次の工程に進めた結果と、別の通知で同じことが届くものは記録だけにする（ADR-0010 決めたこと 1・7・9）。表の正はコードの1か所（`internal/dispatcher/route.go` の `RouteOf`）で、contract.md §6 の表と同じ。

| `kind`（と条件） | 扱い | 受けたら何をするか（記録だけにする理由） |
|---|---|---|
| `review-requested` | 記録だけ | dispatcher がレビュアーを起動した。Chief of Staff は何もしない |
| `resumed` | 記録だけ | dispatcher が Gone の端末を resume で起動した（§2.9）。起動できない・働かずにまた Gone なら `finished` で届く |
| `review`（gate を回す課題） | 記録だけ | dispatcher が gate を回す。判断が要れば `gate`（approve で止まった）・`asked` で届く |
| `review`（gate を回さない課題のうち PR のあるもの: Chief Engineer の課題など。§5 の P6a で飛ばす課題。PR の無い調べる課題・観察の課題は `report` で届く。§2.2） | 届ける | Chief Engineer の文書を受けて課題に切る |
| `gate`（`fix`。`unsent`・`no_agent` が無い） | 記録だけ | dispatcher が理由を担当へ返した |
| `gate`（`fix`。`unsent` あり） | 届ける | 担当の端末が無く（セルの起き直しなど）理由を返せなかった。`review` のまま誰も直さないので、Chief of Staff が担当を起動し直して理由を返す |
| `gate`（`fix`。`no_agent` あり） | 届ける | 担当（`agent`）がいないので理由を誰にも返していない。`unsent` と同じく、Chief of Staff が理由と記録を読んで担当を決める |
| `gate`（`needs_human`） | 記録だけ | 同じ巡で `asked`（`from: gate`）が届く |
| `gate`（dispatcher が自分でマージする `approve`。`ruleset_unread` あり） | 届ける（dispatcher が merge の記録を読んで積む。§2.1.1 の 5g） | 仕組みが働く repo として決めた判定のあと、条件表・既定の branch・ruleset を 10 回続けて読めない（§5 の回し直しの行）。読めるまで、オーナーが ruleset を戻しても gate を回し直さないので、Chief of Staff が理由を読んで読めない元を直す |
| `gate`（`behind`） | 届ける | 積んだ課題が前の PR 待ちになった（[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8）。枠が 1 つ空いたので起動の手順を読み直す。オーナーには何も言わない |
| `gate`（`approve`。dispatcher がマージしない: `merge: person`・委譲の外・`merge: auto` を最後に書いたのが Chief of Staff でない） | 届ける（すぐ） | オーナーにマージを頼む |
| `gate`（`approve`。`merge: auto` でマージに進む） | 記録だけ。10分たっても merge の記録で決まらなければ1回だけ届ける（§2.1.1 の 5d） | ふつうは同じ巡で `merged` まで進む。進まないときだけ Chief of Staff が確かめる |
| `merged`（`held` が無い。dispatcher がマージした: `by` が無い） | 記録だけ | dispatcher がマージして片付けた。Chief of Staff はオーナーにマージを頼んでいない。影響は `impact` で別に届く |
| `merged`（`held` が無い。`by: person`。担当の課題） | 届ける | オーナーが PR をマージし、dispatcher が片付けた（§2.7）。`impact` は影響のある課題があるときだけ届くので、記録だけにすると Chief of Staff は済んだマージをオーナーに頼み続ける（[ADR-0010](adr/0010-news-ack.md) 決めたこと 9）。頼むのをやめ、マージを待っていた手を進める |
| `merged`（`held` が無い。Chief Engineer の課題） | 届ける | オーナーが文書の PR をマージし、dispatcher が片付けた（§2.7）。Chief Engineer の課題に `impact` は回らないので、記録だけにすると Chief of Staff は片付いたことを知らない。オーナーにマージを頼むのをやめ、文書から切った課題を進める |
| `merged`（`held` あり） | 届ける | 片付けていない理由を読んで、問いを閉じる・`andon issue finish` する |
| `report`（レビュアーの課題） | 記録だけ | 結果の宛先は元の課題の担当で、Chief of Staff は中継しない |
| `stalled`・`blocked`・`ready`（Chief Engineer の課題: `profile: chief-engineer`） | 記録だけ | Chief Engineer はオーナーと直接話す役で、オーナーの返事を待つ `idle`・`AskUserQuestion` の `blocked` が普通。Chief of Staff はオーナーへの問いに答えない。`ready` は `andon design start` が起動した直後で、もう起動している。`error`・`finished`・`review`（文書の PR）・`merged`（文書の PR をオーナーがマージした）は届ける |
| `answered` | 届ける | オーナーがペインで答えた。問いを出した相手へ `hc send` で答えを渡し、オーナーへの次の返事に、どの問いにどう答えたと受けたかを1行で書く。担当は答えを Chief of Staff からだけ受けるので、dispatcher は担当へ直に送らない（ADR-0042 決めたこと 19） |
| `report`（ほか）・`asked`・`ready`・`impact`・`closed`・`corrections`・`signal`・`blocked`・`error`・`finished`・`stalled` | 届ける | 報告を読む・問いを間引く・起動する・rebase を頼む・オーナーへ知らせる・続きを促す |
| `estimate` | 届ける | 見込みが外れた。担当の画面を読み、要れば `hc send`（続ける・見込みを改める・分ける・切り直す）（§2.10） |
| `memory` | 届ける | memory が線を超えた。動いているトリアージが無ければ臨時のトリアージを足す（§2.11） |
| `version` | 届ける | 前のタグから変更がたまった。バージョンを上げるかをオーナーに聞き、上げるなら CHANGELOG の節の課題を切る（§2.15） |
| `idle` | 届ける | 枠が空いたまま。起動されていない課題を起動するか、動かない理由をオーナーに言い、空きが足した課題を残った枠で起動する（§2.13） |

- **記録だけの置き場**は控えの横の `~/.local/state/andon/dispatcher/<slug>.recorded.jsonl`（`XDG_STATE_HOME` があればその下）。1行1件・通知の JSON そのまま（contract.md §1・§6）。書き手は dispatcher だけで、追記だけ。書けなければ控えに残し、次の見回りで先に書く（記録から落とさない・順を保つ）。一部だけ書いて失敗したら書く前の大きさに戻し、書き直すときはファイルの末尾にもう在る行を飛ばす（控えを保存する前に落ちても二重に書かない）。読み手はボードと `andon metrics show`。
- **届けた通知の記録**は同じ所の `<slug>.delivered.jsonl`（contract.md §17）。`drain` がフックで渡した `<news>` のターンの終わりを見たときに1行（時刻・`acked`・渡した通知の `issue` と `kind`）。追記だけで、書けなくても届けは止めない。`andon metrics show` が記録だけの置き場と合わせて、kind ごとの素通り（ack で終わった数）を数える（[決定](decisions/2026-11-12-measure-news-pass-through.md)）。
- **10分**は dispatcher の時計で、merge の記録の `approved`（merge がマージに進み始めた時刻）から測る（`review` の課題がある間は見回りが5秒ごとなので、巡の数ではなく時刻で測る）。仮の値で、ほかの間（§2.1）と同じくコードの定数（`approveWait`）。回し直した gate（マージの直前の読み直しか base の動きで次の巡に持ち越した approve）では merge が測り直さない。決まれば merge が `approved` を消すので届けない。`review` から出た課題は見ない。列で順を待っている課題（settle の記録の `queue.waiting` が `order`）は届けず、既定の branch の先頭の必須の checks が落ちて列が止まっている課題（`main`）は理由「既定の branch の先頭の commit で必須の checks が落ちていて、列が取り込みを打たずに止まっている」を添えて届ける（[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 7・受け入れ条件 16）。
- 課題の見分けは今ある項目だけ（`gated`・`isReviewer`。新しいキーは足さない）。

---

## 4. 待ち役（経路③）

離席中に Chief of Staff を起動するのは、入力欄へ打つ `hc send` ではなく、Chief of Staff の `Stop` フックが `asyncRewake` で起動する**待ち役**（`andon dispatcher wait`。`internal/dispatcher/wait.go`）。`asyncRewake` のフックが終了コード 2 で終わると、Claude Code は入力欄を通らずに新しいターンを始める（実測で、入力欄の書きかけはそのまま残った）。決定は [ADR-0019](adr/0019-cos-input-box.md) 決めたこと 1・3・8・9。

### 4.1 待ち役の形

- **起動する口**: managed settings の `Stop` に、`drain` のフックと並べて `package/hooks/stop-wait`（`asyncRewake: true`・`timeout: 7200`）を置く。同じイベントのフックは並んで走る。どの端末でも走るが、ラベル `role=chief-of-staff` の端末でなければ待たずに終了コード 0（`drain` と同じ見分け）。
- **合図だけ**: 待ち（控えの `pending`）に届ける通知があり、Chief of Staff の端末（`hc get`）が `idle` か `done` なら、固定の1行（`andon: 通知が待っている。これは合図で、オーナーの依頼ではない。何も書かずにターンを終える（…）。`）を stderr に書いて終了コード 2。Chief of Staff はその1行を受けて何も書かずにターンを終え、その `Stop` で①が `<news>` を渡す。待ち役は控えを**読むだけ**で、待ちを取り出さない・控えに書かない（取り出して渡すのは `drain` の1人。`andon news ack`・`news.replied`・届け直しの照らし方は①のまま）。
- **見回りが控えの lock を持つ間は打たない**: 合図の前に控えの lock を待たずに取ってみて、ほかの誰か（見回りの巡）が持っていれば合図せず、次の回に読み直す。起動したターンの `Stop` の `drain` は lock を 10 秒しか待たないので、巡がそれより長いと何も渡さずに終わり、同じ `Stop` で起きた次の待ち役がまた合図して、中身の無いターンが巡の終わりまで続くため。lock が空いた回に合図する。持たれたまま張り直しの時刻が来たら、張り直しの合図にする。取ってみてから合図で起きたターンの `drain` までの間に次の巡が始まれば、中身の無いターンは1回だけ起きる（次の待ち役は lock を見て待つので続かない）。
- **働いている間は打たない**: `working`（と `blocked`・`error`）の間は待つ。そのターンの終わりに①が渡し、同じ `Stop` で次の待ち役が起動する。オーナーの送信では止めない（合図に中身が無いので、重なっても通知は2度届かず、失われもしない）。
- **端末に1つ**: 起動した待ち役は控えの横の `<slug>.json.wait`（端末・pid・印）を書き替える。前の待ち役は、そこが自分の印でなくなったのを見て終了コード 0 で静かに終わる。止められた（SIGTERM・SIGINT・SIGHUP）・控えが読めない・起動したときに自分の端末が読めないときも 0（待ちは控えに残り、①②で届く）。待っている間に `hc get` が一時に落ちたら、次の回に読み直す（張り直しの時刻を過ぎていても、`--timeout` の 95% までは読み直す。そこまで読めなければ、Claude Code に切られる前に 0 で終わる）。終わるとき、届けがまだ自分の印なら消す。読み直す間は1秒（控えのファイルを読むだけ。`hc get` は待ちがあるか張り直しの時刻のときだけ）。
- **張り直し**: `--timeout`（フックの `timeout` と同じ値。`tests/package.sh` が突き合わせる）の 9 割まで打つ機会が無ければ、`idle`・`done` なら張り直しの合図（`andon: 待ち役の張り直し。…`）で終了コード 2。Chief of Staff は何も書かずに終わり、その `Stop` で次の待ち役が起動する。働いている間なら静かに 0（そのターンの `Stop` で次が起動する）。払うのは、静かな間 約 1.8 時間（7200 秒の 9 割）ごとに中身の無い短いターンが1回。
- **`timeout` の値**: 7200 秒。置けて、600 秒（command の既定）を超えて 11 分待った待ち役がセッションを起動できたことは実測済み（ADR-0019 の事実）。もっと長い値が置けるか・7200 秒まで実際に生きるかは要実測（ADR-0019 の受け入れ条件 3）。
- SessionStart では起動しない（ADR-0019 決めたこと 8）。Codex の Chief of Staff は持たない（`asyncRewake` は Claude Code のフックの機能。contract.md §9）。

### 4.2 待ち役がいない間

起動したばかりのセッション（最初のターンが終わるまで）・Claude Code ごと落ちた・起動し直したあとの次のターンが終わるまでは、待ち役がいない。この間の通知は届かないことを受け入れる（オーナーが打てば②、次のターンの終わりに①で届く。通知は控えに残り失われない）。
dispatcher は見回りで「届ける待ちがあり、Chief of Staff が `idle`・`done` なのに、生きている待ち役がいない（`<slug>.json.wait` が無い・端末が違う・pid が無い）」を見たら、ログに1行残すだけ（同じ待ちには1回。`deliver.go` の `unwaited`）。入力欄へ打つ口も、オーナーを呼ぶ口も足さない（ADR-0019 決めたこと 3）。

### 4.3 dispatcher は Chief of Staff の入力欄へ打たない・読まない

dispatcher が Chief of Staff の端末に打つものは無い（`<news>` は待ち役と①②、プロバイダに切られたときは打たない。§2.4）。なので入力欄を読む仕組み（`hc attach --observe` の ANSI から薄い字を除いて入力欄が空かを見る判定。前の `screen.go`）も消した（ADR-0019 決めたこと 5）。見回りが Chief of Staff の端末に打つのは `hc get` だけ（`error` で `status.msg` が無いときは `hc read` も）。

入力欄が空かを確かめてから打つ形をやめたのは、確かめをどれだけ打つ直前に寄せても窓がゼロにならないから。hcには入力欄の予約も「入力欄が空なら打つ」の条件も無い（`hc send` の条件は状態・強制・待ちだけ）。そのうえ `hc send` は、オーナーが打っていれば**手が止まるまで待ってから**、その書きかけに続けて貼って送り、待ちは CLI を止めても取り消されない。確かめから `hc send` が打つまでの間にオーナーが打ち始めると、窓は**オーナーが打っている間の長さに延び**、書きかけが一緒に送られる（2026-11-11 に経路③の `<news>` で実際に起きた）。dispatcher だけでは塞げないので、入力欄を通らない口（待ち役）だけを残した。

再現の手順（素のシェルの端末で。オーナーの代わりに pty から `hc attach` して1字ずつ打つ）:

1. `hc run --bg --no-notify --name probe -- bash`。
2. 別の pty で `hc attach probe` し、0.3 秒ごとに1字ずつ打つ（8 秒ほど）。
3. 打っている間に `hc send probe "echo SENT"` を打つ。`hc send` は打ち終わるまで返らず、そのあと入力欄は「書きかけ＋`echo SENT`」で実行される。
4. 2 と同じに打ちながら `timeout 1 hc send probe "echo SENT2"` を打つ。CLI は止まるが、手が止まったあとに同じく書きかけに続けて送られる。

テスト（`tests/andon-dispatcher.sh` の偽の hc は `attach` を持たず、Chief of Staff への `hc send` があれば落とす。`internal/dispatcher` の `TestChiefCut`・`TestPatrolDoesNotSendToChief`）で固定する。

---

## 5. 手ごとの役（P3b → P6a → P6b）

dispatcher は一度に作らず、ラインの手に合わせて育てる（design.md §5.2）。

### P3b: 通知だけ

前の工場の通知の係を Go の `andon dispatcher` に書き直す。§2 の拾い方と §4 の経路③だけ（フックはまだ無い）。端末の名前とラベルは `role=dispatcher`。控えは `~/.local/state/andon/dispatcher/<slug>.json`（contract.md §6）。

**端末を起動する・中身を戻す**: 端末はセルに1つで、名前は `dispatcher`。`hc run --keep` で起動するので、core が起動し直すと（`hc server restart`・Herdr App の Add Machine や Update HC で serve が替わる）名前とラベルはそのままで、中身がシェルに替わる（herdr-core が 0.1.23 より古いか、再開の合図が効かなかったとき）。
herdr-core 0.1.23 からは、dispatcher が起動のときに再開の合図（OSC 7577）を出しておき、herdr-core が同じ端末（同じ address とラベル）のまま `andon dispatcher run` を起動し直す（その場の再開。[ADR-0082](adr/0082-resume-in-place-and-kept-herdr-core.md) 決めたこと 4）。合図を出すのは、セルに 1 本の鍵を取ったあとで、自分の端末のラベルが `role=dispatcher` の回だけである（`--once` の回とほかの端末で手で打った回は出さない）。再開の command は、端末を起動したときと同じ andon の絶対パスの `<andon> dispatcher run`、作業フォルダはセルの repo。戻った dispatcher も同じ道を通るので合図を出し直し、2 回目に端末を失っても戻る。合図は環境変数 `OSC7577_TOKEN` で署名し、無ければ出さない（古い herdr-core のセルは今までどおり）。出せなくても見回りは止めない。下の確かめが受け皿として残る。
そこで「端末がある」ではなく「前に出ているもの（`hc get` の `foreground.argv`）が `andon dispatcher run`」で動いていると見る（名前を変える前のバージョンが起動した `andon dispatcher` も動いていると読む。当てたあと起動し直すまでは古い形のまま動くので、重ねて起動しない。ADR-0053 決めたこと 9）。無ければ起動する。引数の無いシェルなら、そのシェルには打ち込まず（入力欄にオーナーの打ちかけがあれば、それに足して実行してしまう）、dispatcher 専用の端末なので `hc keep --off`・`hc kill`・`hc rm` で片付けて、同じ名前・ラベルで起動し直す（名前で引くと片付けた端末に当たりうるので address で打つ）。前に何も出ていない（替わる途中）・引数の無いシェルでも `andon dispatcher run` でも再開の途中でもないもの（オーナーが何か動かしている）が出ているときは触らない。
前に引数つきのシェル（名前もシェル）か herdr-core の再開の helper（`<herdr-core> __resume <ファイル> …`。argv の頭と名前が herdr-core か hc）が出ていれば、その場の再開の途中と読む。2 語目が `__resume` のほかのプログラムは helper と読まず触らない。シェルを直に指す shebang の台本は、argv の頭がシェルでも名前が台本の名前なので、再開の途中と読まず触らない。前に出ているプロセス（`hc get` の `foreground.pid`）が始まった時刻を `/proc` から読み、30 秒を過ぎていなければ触らない。過ぎていれば止まった再開と見て、同じ手で片付けて起動し直す。始まった時刻が読めなければ「確かめられなかった」で触らない。boot は、再開の途中と読んだら 30 秒を過ぎるまで読み直してから決める（その間に `andon dispatcher run` に替われば何もしない）。再開の途中のあと前に何も出ないまま期限を過ぎたら、止まった再開として片付けて起動し直す。フックは前に何も出ない端末を起動し直さないので、boot が戻さないと dispatcher が戻らない。boot は 1 回しか確かめないので、触らずに帰ると、再開が失敗したときに戻す者がいない。フックは役のターンを止めないよう待たず、次に打たれた回に任せる（ADR-0082 決めたこと 5。2026-11-06 の「中身がシェルに替わっていれば片付ける」を改めた。[decisions/2026-12-11-dispatcher-terminal-resume-in-place.md](decisions/2026-12-11-dispatcher-terminal-resume-in-place.md)）。herdr-core の設定の `shell` が引数つきのセルでは、戻った素のシェルも引数つきに見えるが、30 秒を過ぎると片付けるので結果は同じになる。
`andon dispatcher run` が動いていても、置き場のラベル（`herdr.space`・`herdr.tab`）が今の置き場と違えば、同じ手で片付けて今の置き場で起動し直す。今の置き場は kanban の数で決まり、kanban が1つならそのプロジェクトの Space、それ以外はセルの名前の Space になる（[contract.md](contract.md) §8）。kanban が無いまま起動したあとで `andon project create` したときなどに、この違いが出る。見回りの途中では止めない。dispatcher は1回の見回りの間だけ lock（控えの置き場の `.pass.lock`）を持ち、確かめる側はそれが取れたときだけ起動し直す。取れなければ触らず、次のフックか boot に任せる。`andon project create` は kanban を作ったあと同じ確かめをし、見回りの途中ならそれが終わるまで待つ。フックが来なくても、これで置き場が合う。`.pass.lock` のファイルが無ければ、動いているのは見回りの間 lock を持たない前のバージョンなので置き直さず、その旨を返す（端末が起動し直すと今のバージョンで合う）。
確かめるのは boot（毎起動）と、Chief of Staff のフック（`andon dispatcher drain`。毎ターン）と、担当・レビュアーの Stop フック（`andon issue stop-check`。毎ターン）。core の起動し直しは boot を通らない。dispatcher は Chief of Staff の留守にも回る（§2.1）ので、Chief of Staff のフックだけでは留守の間に戻せない。留守の間に動いているのは担当なので、担当のターンの終わりにも同じ確かめを打つ（ADR-0017 決めたこと 8 の (e)。[decisions/2026-11-12-dispatcher-ensure-from-worker-hook.md](decisions/2026-11-12-dispatcher-ensure-from-worker-hook.md)）。誰も動いていない間は戻らないが、その間は拾う出来事も担当の側からは出ない。
作り直し（`bin/bootstrap down` のあと作り直す）のあとは、herdr-core が前の端末を名前とラベルのまま中身を素のシェルにして戻し、戻った直後は前に出ているものがまだ取れないことがある。boot は取れるまで数秒読み直してから同じ見分けをし、取れないままなら「確かめられなかった」とログに書く（「すでに動いている」とは書かない。フックは待たずに次のターンに任せる）。Chief of Staff・Chief Engineer の戻った端末（top-level の argv ごと素のシェル。起動した端末は template の command のまま）はそれぞれの command の打ち直しで、担当・レビュアー・Chief Engineer の戻った端末は見回りが Gone と見て `andon issue resume` で続きから起動する（§2.9。起動できなければ `finished` で知らせる）。
dispatcher 自身の見張りでは戻せない（止まっているのは dispatcher）。再開の合図の記録は、herdr-core の決まりで消えることがある（ふつうの終了・明示の `hc kill`・戻して 10 秒以内にまた失う・herdr-core が 1 分より長く止まっている間）。`hc keep --off` と `hc kill` で片付けた端末は戻らない。そのときも上の確かめが戻す。複数のフックと boot が重なっても二重に打たないよう、確かめは lock の中で1つずつ（2026-11-06 の P7）。

### P6a: インナーループを回す

Chief of Staff が1ターンも使わずに、レビュー依頼から片付けまでが流れる。どの段も**決まった次の工程**で、判断は gate と Chief of Staff とオーナーが持つ。

| 拾うもの | dispatcher がすること | 判断を持つ者 |
|---|---|---|
| `report.json` の `review_request`（`round` ≤ `review_rounds`） | レビュアーを起動する: `kanban add --parent <id> --round <round>`（子の id は `<id>-r<round>`。通し番号を使わず、detached worktree の名前 `<slug>-<id>-r<round>` と揃う） ＋ 担当の commit の detached worktree ＋ `hc run <reviewer>`（`--no-notify`）＋ 起動の記録（子の `library/launches.jsonl` に1行。[contract.md](contract.md) §18）。通知 `review-requested` | 起動するかは `issue.yaml` の `review`・`reviewer`（Chief of Staff が書く）と、gate がレビューを求めるか。`review: on` なら起動する。`review: off` でも PR の差分がレベル B・C なら起動する（gate はレベル B・C にレビューを求める。差分のレベルは gate と同じ条件表と同じ関数で、起動の前に dispatcher が決め直す。`review` の値は書き換えない）。レベル A なら起動せず、通知 `report` |
| `review_request.extra`（上限を超えた回） | **起動しない**。通知にして Chief of Staff へ | Chief of Staff |
| `{"status": "review"}` | `andon issue merge` を打つ。merge が `andon issue gate` を回し（記録 `library/gate/<sha>.json`）、下の行の手を打って、積む通知（`gate`・`merged`・`asked`・`report`）を返す。決めたことは merge の記録 `<slug>.merge.json`（課題 → review に入った行・判定した head・決定・マージの commit・待つ head・approve の時刻・head を聞いた時刻。書き手は merge だけ。contract.md §6） | gate（決定式） |
| `deliverable: candidates`（調べる課題）の `{"status": "review"}`・`review_request` | **gate を回さず、レビュアーも起動しない**。通知だけ（PR が無いので `report`）。候補の一覧は Chief of Staff が読んで切る。`deliverable` を最後に書いたのが Chief of Staff でなくても（起き直してアドレスが変わり、書き直す前）`candidates` として読む。回さない側はマージに進まないため（[ADR-0006](adr/0006-survey-fix-decide.md) 決めたこと 7・17） | Chief of Staff |
| PR を出さない課題（検証・マージ後のレビュー）の `{"status": "review"}`: `report.json` に `pr` が無く、報告の課題（成果の形が `report`。contract.md §2 の「成果の形の読み方」）か、`commit` が origin の既定の branch（`refs/remotes/origin/HEAD`）に入っている | **gate を回さない**（`andon issue merge` が何もせず、merge の記録にも書かない）。報告の課題は commit を見ない（[ADR-0066](adr/0066-deliverable-report.md) 決めたこと 7）。担当に push を求める `fix` を送らない。通知だけ（PR が無いので `report`）。PR の課題（照合の外れた `report` を含む）で自分の commit があるのに `pr` が無い課題は、これまでどおり gate が `report.json に pr が無い` の `fix` を担当へ送る。`andon issue report` は、PR の branch が課題の `branch` と違う `pr` を書かせない（ほかの課題の PR を書くと、gate がその PR に書き、settle がマージ済みと読むため） | Chief of Staff |
| gate が `wait`（PR の head の GitHub の checks が走っている・まだ1つも無い。contract.md §7） | **待つ**: merge の記録に決めたことを書かず、通知も問いも出さない。次の見回りで gate から回し直す（checks が揃えば判定に進む。1つも無いまま `github_checks_wait_minutes` を過ぎたら gate が `needs_human` を返す）。待つ間は、merge の記録の `wait` の head の checks だけを読み、head が動く・checks が揃う・1つも無いまま待ち時間を過ぎるまで gate を回さない | gate |
| gate が `approve` か `needs_human` か `behind` を決めたあと、`review` のうちに PR の head が動いた（担当かオーナーが push した。dispatcher はまだマージしていない） | **回し直す**: merge が PR の head を課題ごとに1分に1回だけ聞く（`gh pr view <n> --repo <owner/repo> --json state,headRefOid`。聞いた時刻は merge の記録の `polled`）。OPEN で head が gate の判定した head と違えば、決めたことを捨てて今の head で gate を回す。前の head の gate の問い（`from: gate`）は、ここでは閉じず、gate が今の head で決めたときに閉じる（下の行と同じ。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 8）。今の head が main を取り込んだだけの形（contract.md §7 の「取り込みの形」）で、gate が前と同じ判定を同じ理由で決め直したなら（記録に `carried_from`）、問いは閉じずに残し、問いも通知 `gate` も足さず、ログに「前の判定を引き継いだ」と1行書く。元の問いがもう閉じていれば（止めて外したなど）、needs_human の問いを出し直す。回し直した gate の答えは、上と下の行のとおりに扱う（`report.json` の `commit` が前の head のままなら `fix` で、担当が `andon issue submit` からやり直す）。`fix` を決めたあとは聞かない（担当が `doing` に戻る）。MERGED・CLOSED は回し直さない（オーナーのマージと閉じた PR は §2.7 の settle の道）。オーナーが GitHub で自分でマージするのは止めない | gate |
| gate が仕組みが働く repo として（記録の `reserve_update: true`）、dispatcher が自分でマージする `approve`（merge の記録の `approved`）を決めたあと、オーナーが ruleset を戻して repo が働かない repo に変わった（ADR-0068 決めたこと 5。オーナーのマージを待つ `needs_human` と merge: person の `approve` は回し直さない。ADR-0086 決めたこと 3） | **回し直す**: merge が PR の head を聞くのと同じ 1 分に 1 回、既定の branch と ruleset を読む（contract.md §7 の「仕組みが働く repo」）。働かない repo に変わり、PR が open なら、gate の問いを「repo が仕組みの働かない repo に変わった」と閉じ、同じ head で gate を回す（働かない repo では取り込みが打たれないので、列で待つ approve は回し直さないと動かない）。既定の branch か ruleset が読めない（権限・404・形が違う・5xx）巡は、働かない repo に変わったと読まず、回し直さずに次に聞く巡で聞き直す（読みが揺れるたびに回し直さない）。続けて読めない巡（条件表が読めない巡も）を merge が記録の `rules_unread` に数え、続きの最初の時刻 `rules_unread_since` と最後の理由 `rules_unread_why` も書く（読めたら 3 つとも消す）。数が 10（約 10 分）に届いた続きごとに 1 回だけ、dispatcher が記録を読んで通知 `gate`（判定の `decision` に `ruleset_unread: true`）を Chief of Staff に届ける（§2.1.1 の 5g。届けた印は控えに持つので、merge が記録を書いたあと通知を受け取る前に落ちても届く）。そのあとも 1 分に 1 回聞き直す。gh の上限のとき（同じ巡で PR の head を聞いて上限に当たったときも）と、PR が open でないときも回し直さず、gh の上限の巡は数えない | gate |
| `needs_human` の問いが開いたまま、担当が `doing` に戻った（Chief of Staff が rebase か直しを頼んだ・担当が報告の書き直しや自分の問いのために戻した。`review` の外なので上の行の見張りは働かない） | **閉じ、数えずに通し、決め直したときに閉じる**（[ADR-0083](adr/0083-gate-question-ends-with-review.md) 決めたこと 3・4・7・8）: settle が PR を読む 1 分に 1 回の読みで、`doing` の課題の gate の問いを閉じる（§2.7 の「作業中に戻った課題の gate の問いを閉じる」）。`andon issue submit` は gate の問い（`from: gate`）を head に依らず数えず、名指して越える（`log.jsonl` の `forced`）。次に `review` に入って gate が今の head で決めたら（`wait` と判定できないときを除く）、merge がその判定より前の gate の問いを閉じ、ログに1行書く。前の head の問いは「PR の head が動いた（前 → 今）。gate が今の head で決め直した」と、今の head の問いと判定できずに出した問いは、課題が今の `review` の行に入るより前に出たもの（前の `review` の行の問い。settle が閉じる前に head を変えずに戻った）だけを、それぞれ「担当が作業中に戻してからレビュー待ちに戻した。gate が今の head（…）で決め直した」と「gate が判定できずに出した問い。gate が今の head（…）で決め直した」と答えて閉じる。時刻は秒までしか無いので、kanban の履歴（`log.jsonl`）の行の順で見る。閉じる前にオーナーが答えていれば、その答えを残して受け取る。閉じられなかった問いは、merge が打たれるたびに閉じ直す。同じ巡でマージしたあとは merge が閉じ直さないので、`andon issue finish` が、dispatcher がマージした head（gate の記録の `merged`）について閉じ直してから問いを数える。今の head でも `needs_human` なら、閉じてから新しい問いを出す。判定から問いを置くまでの間に担当が作業中へ戻して `review` へ戻していれば（kanban の CLI は andon の課題の鍵を取らない）、merge は問いを置いたあと履歴を読み直し、判定した行のあとに `review` へ入り直してから出た問いを「担当が作業中に戻してからレビュー待ちに戻した。前の review の行の判定の問いなので、gate が今の行で決め直す」と答えてすぐ閉じ、通知 `asked` を取り下げる。作業中のままなら settle が閉じる | gate |
| gate が gh の上限（rate limit）で落ちた（終了コード 3） | **待つ**: merge の記録に決めたことを書かず、通知も問いも出さない。`gh api rate_limit` の reset と、続けて落ちるたびに倍にする待ち（1分から60分まで）の遅いほうを控えの `GHReset` に書き、その時刻まではこの kanban の gate を回さない。時刻を過ぎたあとの見回りで gate から回し直す。rate limit でない終了コード 3 は `needs_human` と同じく問いを出す | gate |
| gate が `approve` ＋ `merge: auto` ＋ 委譲の `merge` がそのレベルを許す | マージ（条件表の `repos.<repo>.merge` の方式）→ `andon issue finish`。通知 `merged`。`done` の行を拾った次の巡で、dispatcher が `library/corrections.json` にオーナーの手直しを集め（design.md §1.9 の (b)）、`library/outcome.json` に結果の記録を書く（§2.12） | gate・委譲（オーナー） |
| gate が `approve` で `merge: person`、または委譲の外 | マージしない。通知 `gate` のまま止まる | オーナー |
| `review`・`doing` の課題の PR をオーナーがマージした（`andon issue settle`。1分に1回だけ `gh pr view`。Chief Engineer の課題は `doing` の間は片付けない。§2.7） | gate の問いを「オーナーがマージした」と閉じて finish（settle が打つ）。通知 `merged`（`by: person`）。gate の外の問いが開いている・commit していない変更があれば片付けずに通知 `merged`（`held`）。マージせずに閉じた PR は通知 `closed` を閉じるたびに1回（開き直してマージされたら片付ける） | オーナー（マージ） |
| gate が `fix` | 理由を担当へ `hc send`（担当はオーナーが打つ端末ではないので、離席の守りは要らない）。文の先頭に送り手の印 `[gate] ` を置く | gate |
| gate が `needs_human` | 問いを出す（contract.md §5。`from: gate`）。通知 `asked` | オーナー |
| gate が `behind`（積んだ課題の前の PR 待ち。積んだ課題で gate が判定できなかったときも） | マージも問いもしない。通知 `gate` を Chief of Staff に届ける。印は黄。head が動くか止められたら回し直す（[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8）。前の課題が kanban で `done` になったら、PR が open のときだけ同じ head で 1 回回し直す（merge の記録の `prev`）。gate は、前の課題が既定の branch に入っていれば載せ替えを頼む `fix` を、マージされずに終わっていれば理由を替えた `behind` を決める。PR が open でなければ回し直さず、片付けの道に任せる。回し直しで gate が判定できなければ次の巡で回し直し、3 回目に 1 回だけ通知 `gate` を届け、そのあとは 1 分に 1 回回し直す（`prev_fails`。決めたこと 12・14） | 前の課題 |

- **二度起動しない・二度回さない**: 起動したレビュアー（`issue` → `reviewer_issue`・`commit`）と回した gate（`issue` → `sha`。`review` に入った `log.jsonl` の行ごと）を控えに持ち、同じ組では打たない。
  控えに無い組（初めて見た kanban・控えを無くした）は kanban を見る: parent がその課題のレビュアーで、依頼書にその commit がある課題があれば、`todo` でなければもう受けているとして起動しない。`todo` でも端末が起動していることがある（`hc run` は通ったが `kanban start` の前に落ちた）ので、ラベル `project=<slug>`・`issue=<子>` の live な端末を引く（課題の id はプロジェクトをまたいで同じことがあるので、`hc ls` を2つのラベルの両方で絞る。端末を課題で引く口は `internal/spawn` の `IssueTerminals` の1つで、`andon issue finish` の片付けも同じ口で引く）。何か受けていれば（`turn` が 1 以上）起動せず、まだなら address を引き継いで最初のメッセージから続ける。端末が無いときだけ起動するところから続ける。子課題の依頼書が無い（ファイルが無い）なら、その commit を見ていないと読む（`andon issue review-request` の守りと同じ）。ほかの理由で読めない依頼書の子課題があり、引き継ぐ子課題もほかに無ければ、その子課題が同じ commit を見ているか決められないので、起動を見送る（起動しそこねた回と同じく次の巡で読み直し、3 回続けば `report` を届ける）。
- **同じ commit の出し直し**: 起動しなかった回（設定・上限・head 違いなどで止めた回）は、担当が `andon issue review-request` で頼み直せば（その課題の報告の行が増えれば）拾い直す。起動した回は、同じ commit で頼み直しても二重に起動しない。その課題のレビュアーの課題がまだ動いている（`todo`・`doing`）間は、`andon issue review-request` が断り、回を進めない。その commit を見ているなら「もう頼んである」（頼み直しても捨てられるだけで、担当がレビューの回を1回失うため）。古い commit を見ているなら、新しい commit でも「まだ動いている」と断る（レビュアーは 1 人ずつにする決まりのため。[ADR-0032](adr/0032-shorten-time-to-merge.md) 決めたこと 8。照合は回の番号の順に読むので、古い commit のレビュアーが後に終わっても、決めたときの行き止まりには入らない。[decisions/2026-12-16-reviewers-by-round.md](decisions/2026-12-16-reviewers-by-round.md)）。ただし、起動したレビュアーの課題が結果（その commit の `findings.json`）を残さずに返っていれば（`review` か `done`。置き場を誤った・書き忘れた）、担当の頼み直しで次の回のレビュアーを起動し直す。控えに無い組を kanban から引き継ぐときも、頼み直した回より前の、結果を残さずに返った子課題は引き継がない。頼み直した回が上限を超えていれば、上限を超えた回として見送り、通知 `report` で Chief of Staff に届ける。
- **照合で見送った回は、照合が戻れば拾い直す**: `review`・`reviewer`・`review_rounds` の履歴の照合（contract.md §2）が外れて起動しなかった回は、控えにそう残す（`untrusted`）。Chief of Staff が起き直してアドレスが変わり、予約キーを書き直して照合が戻れば、担当が頼み直さなくても次の見回りで拾い直す。拾い直して別の理由で起動しなければ、その理由で見送り直す（通知 `report` も1回）。
- **kanban に書くときの `by` は `terminal:dispatcher`**（`HC_TERMINAL_ID=dispatcher` で打つ）。gate と `andon issue submit` は、作成の行の `by` が Chief of Staff か dispatcher のレビュアーを数える。
- **レビュアーの依頼書に結果の宛先を書く**: 元の課題（`parent`）の担当（`issue.yaml` の `agent`）だけ。Chief of Staff・dispatcher へは送らせない（Chief of Staff へは dispatcher が通知で届ける）。
- **上限を超えた回**は今の `review_rounds` で決める。Chief of Staff が `review_rounds` を上げれば、次の見回りで起動する。
- **マージの直前に読み直す**: 課題の予約キー・履歴・委譲、PR の head と GitHub の checks（gate と同じ読み方。contract.md §7）が gate のときと違えば（push された・checks が走り直した・落ちた）打たず、次の見回りで gate から回し直す。残る隙間: マージの直前の読み直しと `gh pr merge` の間に、同じ head のまま checks が走り直した・落ちたときは止められない（`--match-head-commit` が固定するのは head だけ）。サーバーの側で checks を強制できるのはブランチ保護（ruleset）だけで、private の repo の Free のプランでは使えないので、この隙間は受け入れる。public にしたら ruleset で既定ブランチに required checks を付けて塞ぐ（public にする手順に入れてある）。
- **base が動いて通らなかったマージは打ち直す**: `gh pr merge` の失敗の文が「Base branch was modified. Review and try the merge again」（ほかの PR のマージと数秒で重なった）か、「the base branch policy prohibits the merge」（gate が印を書いた直後で、GitHub の側の計算が追いつかず必須の check がまだ揃わない。`gh` が要求を送らずに断る。[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 12）なら、問いにせず、merge の記録の `retries` を1つ進めて決めたことを書かない。次の見回りで gate から回し直し、上のマージの直前の読み直しも通ったときだけ、その判定の head に `--match-head-commit` で打ち直す。head が動いた・衝突した（`DIRTY`）・判定が変わったなら、回し直した gate の答え（fix・`needs_human`・wait）に従い、打たない。待つ間にオーナーが同じ head でマージしていれば gate を回さず（担当へ fix を送らず）、§2.7 の道で片付ける。`mergeStateStatus` がまだ計算中で衝突が gate に見えなければ、GitHub がマージを断り、その失敗は問いになる。打ち直しは3回まで（仮の値。コードの定数 `mergeRetries`。間は見回りの5秒と gate の所要）。checks を待つ巡を挟んでも数え続け、決まったら消す。上限を超えたら今までどおり `irreversible` の問い。ほかの失敗は1回目で問いにする。
- **起動しそこねたら続きから**: 一時の失敗（fetch・`hc run`・信頼の画面）は控えに分けて持ち、次の見回りで済んだ段の続きからやり直す（二重に起動しない）。レビュアーの端末が起動したのに最初のメッセージが届いていなければ、担当と同じくラベル `first_message.sent=false` を付けて起動したことにし（通知 `review-requested`）、送り直しは次の項目の見回りに預ける。ラベルを付けられない・`kanban start` が通らなかった（見回りは `doing` しか見ない）ときだけ、起動したことにせず次の見回りで同じ端末へ `hc send` する。
- **担当の最初のメッセージも送り直す**: `andon issue start`・`andon design start` が最初のメッセージを届けられなかった（終了コード 3）端末には、command がラベル `first_message.sent=false` を付けて預ける（dispatcher が起動したレビュアーも同じ。上の項目）。届かなかった、は `hc run` の `first_message` が `sent: false`（Codex 0.166.0 は入力欄の背景が動き続けて出力が落ち着かず、hc が送らずに返ることが多い）か、`sent: true` でも `started: false`（送ったが数秒で `working` にならない。起動の途中で入力を捨てられたとみる）のとき。`started` が無い（状態を報告しない program）は届いたとみる。dispatcher は見回り（§2.3 の `hc get`）でこのラベルの `doing` の担当を拾い、`idle`（か状態がまだ無い。入力欄が空のまま）なら同じ最初のメッセージ（レビュアーにはレビュアーの文）を `hc send` し、ラベルを外してログに1行。送る文は `hc run` が届けるはずだった文にそろえる: 課題の `profile` の template の本文、空行、課題の文（`hc send` は template の本文を足さないため。command がオーナーに出す「手で送る」案内の文も同じ）。dispatcher が送るときは、その先頭に送り手の印 `[dispatcher] ` を置く（下の「送り手の印」）。送る前に `hc read` で入力欄を読み、前に貼った文の1行目（印を除いた1行目。template の本文の1行目。本文が無ければ `` 課題 `<slug>/<id>`。 ``）が入力欄の行（課題のハーネスの入力欄の印〈Claude Code の `❯`・Codex の `›`・agy の `>`〉で始まる最後の行）に残っていれば、貼り直さず `hc keys <address> enter` だけ押す（同じ指示を1回の送信に2つ並べない。ADR-0007 R6）。入力欄の薄い字のサジェストは色が無いと文と見分けられないが、1行目はまだ会話に入っていない文なので、サジェストに出て取り違えることはない。読めなければ送らず次の見回りで読み直す。`blocked`・`error` の間は送らず次の見回りへ（`hc send` も画面が入力を受けられなければ拒む）。`working`・`done` ならオーナーが手で送ったとみなし、送らずにラベルだけ外す。送る前に控え（`first`）へ「送りかけ」を書いて保存し、送れなければ（hc が断った）その場で消して保存する。`hc send`（と `hc keys`）が待つ長さで返らなければ hc を止めるが、控えの「送りかけ」は消さず、次の見回りでラベルだけ外す。hc 0.1.20 からの `hc send` はオーナーの打ちかけの下書きを最後のキーから最大 60 秒（draft_wait）待ち、待つ間に止められれば打たないが、打ち始めたあとは止められても打ち終えるので、止めた回は届いたか分からない。送り直すと二重に送りうるので、送っている最中に落ちたときと同じく送らない側に倒す。待つ長さは、hc の設定（`$XDG_CONFIG_HOME` か `~/.config` の `herdr-core/config.toml`）の `draft_wait` に 1 分を足した長さで、下書きの待ちと打ったあと動き出すかを見る数秒が収まる。設定が無いか読めなければ draft_wait を既定の 60 秒とみて 2 分。見回りを長く止めないよう 10 分で頭を打ち、それより長い draft_wait の下書きを待つ間に止めた回は届かないまま送らない側に倒れる（担当は `stalled` で届く）。送ったあとラベルを外す前に落ちても、外しそこねても、控えにあれば二度と送らない（送っている最中に落ちたときは送らない側に倒れ、担当は `idle` のまま `stalled` で Chief of Staff に届く）。初めて見る kanban では送らない。
- **送り手の印**: dispatcher と gate（`andon issue merge` の差し戻し）は担当・レビュアーの端末の外から `hc send` するので、文に hc の包み（`<hc from=…>`）が付かない。受け手の Claude Code のセッションログではオーナーが打った文と同じ印（`origin.kind: human`）になる。そこで担当・レビュアーへ送る文には、どれも先頭に送り手の名前を角括弧で1つ置く: dispatcher は `[dispatcher] `、gate は `[gate] `（`spawn.Mark`）。`andon issue resume` の最初のメッセージも、ハーネスのセッションの続きに入ってセッションの最初の文にならないので、先頭に `[resume] ` を置く（`hc run` が template の本文をその前に貼るので、抜く処理は最後の段落の頭も照らす）。文の中身と送る時機は変えない。オーナーの文を抜く処理（`andon retro collect`。contract.md §20）はこの印で機械の文を外す（`spawn.Marked`）。Chief of Staff へ届ける `<news>` は待ち役とフックが渡すもので、印は付けない。
- **レビュアーの kanban の作業場所は detached worktree**: レビュアーの `kanban start` は、そのレビュアーの detached worktree（`<slug>-<id>-r<回>`）を `--worktree` で渡して打つ（cwd の checkout には頼らない）。kanban の `worktree` はその worktree、`branch` は書かれない（detached）、`repo` は担当の課題と同じになる。kanban の `issues/<子>/` で打つと、kanban がセルの git の中にあるとき、セルの本体の checkout と branch が作業場所として書かれる（P7 v0.0.2 の 21）。端末の cwd（`hc run --cwd`）は今までどおり `issues/<子>/`。
- **片付け**は `andon issue finish <id>` の1つ（レビュアーの子課題と detached worktree も片付く。子課題の `worktree` が `<slug>-<親>-r<回>` の detached worktree で `branch` が無ければ、その worktree を消す）。オーナーがマージしたときは dispatcher が見回りで打つ `andon issue settle` が拾って同じ片付けをする（§2.7）。finish は、kanban の `worktree` が repo の本体の checkout（`git worktree list` の先頭）なら、何も消さずに止まる。done にしたあと、`links` に `write_back: true` の出所の issue があれば1コメント書く（contract.md §11 の「書き戻し」。書くのは finish を打った者だけ）。
- **安全側**: `issue.yaml` の値が読めない・履歴の照合が合わない（contract.md §2）・委譲が読めないときは、起動しない・マージしない。gate は `needs_human` を返し、dispatcher はそれを問いにするだけ。
- 不可逆な操作（デプロイ・公開・削除）は、command が委譲を読んでから打つ（design.md §1.10）。範囲外なら command が止まって理由を1行出し、dispatcher はそれを通知にする。

### P6b: フックで届ける

§3 の経路①②を入れ、③を「離席時だけ」に絞る（③はのちに `hc send` から待ち役に替えた。§4。[ADR-0019](adr/0019-cos-input-box.md)）。担当の `Stop` フック（`andon issue stop-check`。報告か問いを書くまで止まれない。問いの答え・レビュアーの結果を待つターンは止めない）も同じ手で入る。テストは `tests/andon-dispatcher.sh`（turn 中の通知が `Stop` で届く・送信時に添えられる・離席時は待ち役の合図で起動し Chief of Staff へ `hc send` しない・`doing` で報告無しの `Stop` が block。問いが開いている・レビュー待ちの `Stop` は通す）。本物の Claude Code で1日、実測する。

---

## 6. やらないこと

- **判断しない。** 検収・優先・次の課題・追加のレビュー・問いの答え・gate の覆しはしない（自分が出した gate の問いを、オーナーがマージした事実で閉じるのは答えではなく記録。§2.7）。dispatcher が動かすのは「次が決まっている」所だけ。
- **オーナーを呼ばない。** 灯りをつけるのは問いとレベル C（design.md §1.3）。dispatcher は問いを kanban に出すまで。
- **kanban のファイルを直接書かない。** 書くのは kanban の CLI と command 経由だけ。控えは kanban の外に置く。
- **頼まれていないエージェントを起動しない。** 起動するのは `review_request` のレビュアーだけ（担当を起動するのは Chief of Staff の `andon issue start`）。
- **担当の画面の文を運ばない。** 見るのは状態と、プロバイダのエラーかの見分けだけ。
- **hcを変えない。** 入力欄の予約などの条件を足してもらう相談もしない。塞ぎ方は Andon の中で閉じる（§4.1。ADR-0019 前提 3）。
- **外の信号の出所へ書かない。重さを決めない。** 読むのは `project.json` の `signals` にオーナーが書いた出所だけで、重さ（`now`／`later`）もオーナーが書いたもの（[ADR-0011](adr/0011-signals-and-value-loop.md) やらないこと 5・6）。webhook を受ける口は持たない（同 やらないこと 3）。

---

## 7. 「Nothing runs twice」の表: どの処理を、どの機の誰が、1 回だけ走らせるか

別のマシンに作業側を出す（[design.md](design.md) §1.5）前に、常駐・定期の処理ごとに「走らせる者」と「二重に走ったら」と「今の守り」を固定する。考え方は shepherdr〈MIT〉の README の "Nothing runs twice"（定期の処理は 1 つの係が 1 本の道で走らせ、ほかは走らせない）と同じ。守りを足すのはこの表の外（課題にする）で、ここは**今ある守りと無い所を事実で書く**。

### 7.1 前提

- **指揮側は 1 つのマシン**（kanban・dispatcher・Chief of Staff・gate・控え）。作業側（担当・レビュアー）はそのマシンでも別のマシンでもよい（design.md §1.5）。この表の「誰」は、指揮側のマシンの中の誰か。
- **走らせる者は 1 者**: 定期の処理は dispatcher だけが走らせる。Chief of Staff・オーナーが手で打ってよい command（`andon issue gate`・`andon issue finish` など）は、dispatcher が打つものと**同じ command**なので、手で打つと二重に走りうる（下の「二重に走ったら」）。
- **守りの種類**: ① OS の lock（`flock`。プロセスが死ねば OS が放す。ネットワークのファイルシステムや別マシンをまたいでは効かない）／② 控え（`~/.local/state/andon/dispatcher/<slug>.json`。同じ組を 2 度打たない）／③ 端末のラベル（`hc` の `role=`・`project=`・`issue=`・`first_message.sent`。端末が生きている間だけ）／④ kanban の状態（`status`・`worktree`・`branch`・履歴）／⑤ GitHub 側（`--match-head-commit`・commit status）／⑥ 冪等（何度打っても同じ結果）。

### 7.2 表

| # | 処理 | 走らせる者（指揮側のマシンで 1 つ） | 二重に走ったら | 今の守り |
|---|---|---|---|---|
| 1 | dispatcher 自身の起動 | `andon boot` の `dispatcher` の段と、Chief of Staff の Stop・UserPromptSubmit フック（`drain`）と、担当・レビュアーの Stop フック（`andon issue stop-check`。Chief of Staff の留守の分。ADR-0017 決めたこと 8 の (e)）。**どれも `Ensure`**（フックは `EnsureFromHook`） | 2 つの `andon dispatcher` が同じ kanban を回す（同じレビュアーを起動する・同じ PR をマージしにいく） | ①`.terminal.lock`（取れなければ `ErrBusy` ですぐ諦める）＋③端末の名前 `dispatcher`（`Ensure` は名前で引き、live なら起動しない）。前のバージョンの係の端末が残っていれば起動しない（boot の `dropStaleRoles`）。手で `andon dispatcher run` を別のシェルで打つ分は、①`.dispatcher.lock`（控えの置き場。`andon dispatcher run` が先頭で待たずに取り、終わるまで持つ。取れなければ 1 行出して 0 で終わる。`--once` も同じ）が防ぐ |
| 2 | dispatcher の 1 巡（§2.1.1 の 0〜7） | dispatcher。プロジェクトごとに直列 | 同じ出来事を二度拾う・二度通知する・二度起動する | ①控えの lock（`<slug>.json.lock`）を巡の終わりまで持つ（取れるまで待つ）。`drain`（フック）も同じ lock を取る（10 秒待って、取れなければ通して次の口へ。`Stop` が渡した turn の終わりだったことは `<slug>.json.stop` に残し、次の `drain` が確かめ済みにする）。②控えの位置（`log_pos`・`ready`・`Sent`・`Retry`・`First`） |
| 3 | レビュアーを起動する（P6a） | dispatcher（`review_request` を拾ったとき） | 同じ commit のレビュアーが 2 人いる（指摘が二重・端末とコストが二重） | ②控えの `Reviewers`（`<issue>@<commit>`）＋④kanban の子課題（控えが無いときは parent・依頼書の commit で引き継ぐ）＋③ラベル `project=`・`issue=<子>` の live な端末（`hc run` は通ったが `kanban start` の前に落ちた分）。起動しそこねは続きから |
| 4 | gate を回す | `andon issue merge`（dispatcher が `review` の課題ごとに打ち、merge が `review` に入った `log.jsonl` の行ごとに 1 回だけ回す）。Chief of Staff が `andon issue gate` を手で打つこともある | 記録 `library/gate/<head>.json` が上書きされる・PR に commit status とコメントが二重に付く。判定は同じ事実から決まるので**同じ決定**（事実が間に変わっていれば後の方が新しい） | ②merge の記録（課題 → `row`・`decision`。書き手は merge だけ。課題ごとの lock `<slug>.issue.lock` の中で書く。記録が無ければ、その行のあとに書かれた今の head の gate の記録を引き継ぐ。判定のあとに止めた判定と、マージに進んだ approve で `merged` もその review 入りのあとの gate の問いも無いものは引き継がずに回し直す）。手で打つ分と重なっても、①課題ごとの lock（`library/.gate.lock`。記録を書く run が PR を読む前から写し終えるまで持つ。取れるまで待つ。`--dry-run` は取らない）が 1 つずつにし、待つ間にほかの run が同じ head の記録を書いていれば、後の run はそれを返して書かない・写さない（「同じ head で 2 度目の Must fix」にも数えない）。間を置いて打てば、今までどおり 2 度目として決め直す |
| 5 | マージして片付ける | `andon issue merge`（approve ＋ `merge: auto` ＋ 委譲の範囲内。finish も同じプロセスで打つ）。`merge: person` はオーナー | 2 度目の `gh pr merge` が失敗する。オーナーが先にマージしたときも同じ。head が替わっていれば止まる | ⑤`--match-head-commit`（判定した head だけ）＋マージ直前の読み直し（`stillAuthorized`・`ChecksStill`）＋②merge の記録の `merged`・`decision`（同じ行・同じ head では二度回さない。決めたあとに PR の head が動けば、今の head で1回回し直す）。`finish` は④kanban の `worktree`・`branch` が空なら何も消さない（本体の checkout は消さない）。`gh pr merge` が失敗したら `gh pr view --json state,mergeCommit,headRefOid` を読み直し、`MERGED` で head が gate の記録の `head` と同じなら**問いを出さず**、オーナーがマージしたときの道（§2.7）で片付ける（gate の記録の `merged` は書かず、同じ巡の `andon issue settle` が finish する）。違えば、base が動いた失敗（「Base branch was modified …」）と必須の check がまだ揃わない失敗（「the base branch policy prohibits the merge」）は次の巡で gate から回し直して3回まで打ち直し（merge の記録の `retries`）、ほかは今までどおり `irreversible` の問い。仕組みが働く repo（contract.md §7）では、`ChecksStill` のあと PR が既定の branch より遅れていれば（`gh api repos/<owner>/<repo>/compare/<head>...<base>` の `ahead_by`）、`gh pr merge` を打たずに merge の記録に approve と `approved` を残して列で取り込みを待ち（出力の `state` は `queued`）、取り込みで head が動いたら回し直し、取り込んだ head を gate が approve と判定し直してから打つ。`gh pr merge` が断られ、読み直した PR が同じ head のまま開いていて遅れていれば、断りの文を読まずに問いにせず、同じく列に戻して取り込みからやり直す（[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 9）。`gh pr merge` が通ったあとも `gh pr view --json state,mergeCommit` で `MERGED` とマージの commit を確かめてから片付ける。マージの前後のこの読み直しは、`gh pr view` が一時に落ちただけでは問いにせず、2 秒おいて3回まで読み直す（コードの定数 `ghRereads`）。3回とも読めなければ今までどおりに進む。`gh pr merge` が通ったあとなら、確かめずに片付けず `irreversible` の問い。失敗したあとなら、上の打ち直しか問い |
| 6 | 担当の最初のメッセージの送り直し・プロバイダに切られたときの「続けて」（担当・レビュアー。§2.4・P6a） | dispatcher | 同じメッセージを 2 度送る・「続けて」を 5 回以上打つ・最初のメッセージの前に「続けて」を打つ | ③ラベル `first_message.sent=false`（送ったら外す）＋②控えの `First`（送る前に「送りかけ」を保存。外しそこねても二度と送らない）・`Retry`（回数。4 回まで。打つ前に保存する。最初のメッセージが届いていない端末には打たない）。送っている最中に落ちたら**送らない側に倒れる**（`stalled` で気づく） |
| 7 | 通知を Chief of Staff へ届ける（§3） | Chief of Staff 自身のフック（経路①②の `drain`）だけ。経路③の待ち役（`andon dispatcher wait`。§4）は合図だけで `<news>` を運ばない。dispatcher は Chief of Staff の入力欄へ打たない | 同じ通知が 2 度届く（`<news>` が二重）・待ち役が 2 つで合図が二重 | ①控えの lock（#2 と同じ）＋②控えの `Pending`（届けたら空にする）・`Hook`（渡した turn の終わりまで。来なければ1回だけ届け直す）・`<slug>.json.stop`。`andon news ack` があれば `news.replied` を書く。待ち役は控えを読むだけで書かない（lock は待たずに取ってみてすぐ放すだけで、待たない）。待ち役は端末に 1 つ（`<slug>.json.wait` の印。後から起動したほうが替わり、前のは 0 で終わる）。合図が二重でも中身が無いので通知は 2 度届かない（StopFailure のフック `rewake` の合図と重なっても同じ。§2.4） |
| 8 | `kanban tick`（routine の `schedule`）と件数のきっかけ（`kanban routine run retro`）と空き（§2.13。#28） | dispatcher だけ（1 巡の 3a。§2.1.1）。cron は置かない。オーナーが `kanban tick`・`kanban routine run` を手で打つことはある | schedule の時刻に 2 度課題が足される。件数と時刻で振り返りが 2 つ足される | kanban の側にある: ①kanban の lock（`kanban/.lock`。書き手は 1 つ）の中で `state/routines.json` の「最後に撃った時刻」を読んで書く＝同じ時刻は 1 度だけ撃つ。逃した時刻は 1 度にまとめる。`open`（未完了の数）で積み上げを止める。手で打つ分も、件数で撃つ分も同じ lock と `open` で守られる。件数のきっかけは、振り返りの課題が残っている間は撃たない（撃ち損ねの行を増やさない） |
| 9 | kanban への書き込み（kanban の CLI） | 打つ者は誰でも（Chief of Staff・担当・dispatcher・オーナー）。ファイルは kanban の CLI だけが書く | 同時の書き込みで id の重複・行の混ざり | ①`kanban/.lock`（書き手は 1 つ。待つのは 10 秒）。書き込みは一時ファイル＋rename |
| 10 | 担当・Chief of Staff・Chief Engineer を起動する（`andon issue start`・`chief-of-staff`・`chief-engineer`） | Chief of Staff（オーナーが `chief-of-staff` を打つ） | 同じ課題の worktree と branch が二重に作られる・Chief of Staff が 2 人になる | ④kanban（`todo` と積める `queued` だけ起動できる・`worktree`・`branch` が空でなければ起動済みで断る）。1 プロジェクト 1 人は③ラベル `role=chief-of-staff`・`project=` の live な端末を数えて 2 人以上なら止まる。起動できなかったら worktree と branch を戻す。`andon issue start`・`resume`・`finish` は kanban ごとの issue lock（`<slug>.issue.lock`。控えの lock とは別）を命令の間持つ。`andon open` は①`<slug>.cos.lock`（控えの置き場）を「数える→起動する→config.yaml に書く」の間持つ（取れるまで待つ。後の方は先の方が起動した端末を数えて使う）。**`andon design start` の「見る→起動する」の間は塞がない**（課題を1つ起動するだけで、1プロジェクト1人の決まりは無い） |
| 11 | 担当の Stop フック（`andon issue stop-check`） | 担当・レビュアー自身（その端末のフック） | 止める回数が数え間違う | 担当の課題ごとの状態（`Blocks`。3 回で通す）。端末ごとなので他と取り合わない |
| 12 | 信頼の書き込み（boot の `Trust`・`andon issue start` の直前の `TrustFromOS`） | boot と、起動する command（呼び手が書く） | 動いている Claude Code と `.claude.json` を取り合って、後から書いた方が負ける | ⑥足すものが無ければ書かない（2 回目は何も書かない）＋書く直前の読み直しと 5 回のやり直し。**読み直しから rename までの短い隙間は受け入れる**（decisions.md）。Codex の設定は今ある表に触らない |
| 13 | boot の生成（配布物・skill・テンプレート・symlink） | `andon boot`（セルの起動ごとに 1 回） | 同時に 2 本走ると `.bak` が増えるか、後の方が先の書き込みを上書きする | ⑥同じ内容なら書き直さない（`boot.json` の sha256 控え）。オーナーが書いたものは `.bak` に退避してから書く（黙って消さない）。①`boot.lock`（`boot.json` と同じ置き場）を生成と起動の段の間持つ（取れるまで待つ。後の方は同じ内容を書き直さずに通る） |
| 14 | boot の起動の段（portless・ローカルの tray・sshd・git の資格情報） | `andon boot` | 同じポートで 2 つ起動しようとして後の方が bind に失敗する。ローカルの tray が 2 つ起動する（#31） | ⑥起動する前にポートが listen しているかを見る。ローカルの tray は控え（`serve.json`）を書いた serve が動いていれば起動しない（#31）。portless の名前は何度付けても同じ。`gh auth setup-git` は何度打っても同じ。①`boot.lock`（#13 と同じ） |
| 15 | `andon file publish`（ローカルの tray と、選んだプロジェクトの Cloudflare の tray への送り。どちらにも届かなければ `files/` への書き出し） | 打った者（担当・Chief of Staff・オーナー） | 同じ日・同じ slug は同じ報告の新しいバージョン。同じ中身ならバージョンは上がらない | ⑥報告はセル・プロジェクト・名前の組で1つ（tray の表の一意の組）。バージョンは tray が中身の sha256 で決め、同時に2つ上げても1つずつ上がる（[ADR-0064](adr/0064-tray.md) 決めたこと 9）。`files/` へは一時ファイル＋rename。上限 20 MiB |
| 16 | hooks（Stop・StopFailure・UserPromptSubmit。Stop の待ち役 `stop-wait` と StopFailure の `stop-failure` は `asyncRewake`） | Claude Code が呼ぶ（managed settings）。判断は持たず command を呼ぶだけ | #7・#11 に同じ | 呼ぶ先の command の守り（#7・#11・#1）。UserPromptSubmit の `drain --context` も、待ちを取り出して控え（`hook`。`via: prompt`）に書いてから渡す。待ち役は #7 の `<slug>.json.wait`。`rewake` は回数（`<slug>.json.rewake`。4 回まで合図。Chief of Staff の Stop で消す）を合図の前に書く（書けなければ起動しない） |
| 17 | マージのあとの影響を集める（`andon issue impact`。§2.5） | dispatcher（`log.jsonl` の `{"status": "done"}` の行ごとに 1 回）。Chief of Staff が手で打つこともある | 同じマージの `impact` が 2 度届く。command は読むだけ（`git fetch` のほか書かない）なので、事実が壊れることは無い | ②控えの `log_pos`（`done` の行は 1 度しか読まない）と `Impact`（打ったら外す。失敗は 3 回まで打ち直し、諦めたら `error` の `impact` を積む）。⑥command は読むだけで何度打っても同じ事実から同じ出力。**手で打つ分は防がない**が、手で打った Chief of Staff はもう読んでいる |
| 18 | オーナーの手直しを集める（`corrections.json`。§2.6） | dispatcher（`log.jsonl` の `{"status": "done"}` の行ごとに 1 回）。ほかの書き手はいない | `corrections.json` が書き直される（`at` が替わる）。2 度目の読みの間に PR のコメントが増えていれば中身も替わる | ④`corrections.json` が在れば書かない（ファイルが「集めた」の印）＋②控えの `log_pos`（`done` の行は 1 度しか読まない）と `Corrections`（書いたら外す。失敗は次の見回りの 1 回だけ打ち直し、諦めたら `corrections` を積んで外す）。書くのは一時ファイル＋rename |
| 19 | オーナーがマージした PR を拾って片付ける（§2.7） | `andon issue settle`（dispatcher が `review`・`doing` の課題ごとに打つ。GitHub に聞くのは PR ごとに1分に1回）。Chief of Staff が手で settle か `andon issue finish` を打つこともある | gate の問いを二度閉じようとする・finish が二度走る（2 度目は `done` の課題なので kanban の CLI が受けるか止まる）。通知 `merged` が二度届く。dispatcher がマージした PR をオーナーのマージと誤報する | ①kanban ごとの lock（`<slug>.issue.lock`。start・finish・resume と同じ）＋② settle の記録（MERGED と分かった PR はもう聞かない・CLOSED は閉じるたびに1回だけ知らせる・同じ `held` は二度知らせない・片付けたら外す）＋④kanban の `status`（`review`・`doing` でなくなれば見ない）＋gate の記録の `merged`（`true` なら dispatcher のマージとして片付けない）。マージは打たない |
| 20 | 止まった担当の自動 resume（§2.9） | dispatcher（Gone を見た見回り。1 巡の 4c）。Chief of Staff がオーナーの go で `andon issue resume` を手で打つこともある | 同じ課題に担当が 2 人起動する・同じ死に何度も打つ・コンテキストを失ったまま起動し続ける | ②控えの `Resumed`（打つ前に保存。Gone を見た端末と起動した端末。起動した端末が `turn` 0 のまま Gone なら打たない）＋④kanban（`doing` で `agent` が Gone のときだけ。起動する直前に status と agent を読み直す）＋③端末の名前 `<slug>-<id>`（live なら resume が止まる）＋①issue lock（`resume`・`finish`・`start` を直列にする。#10） |
| 21 | 見込みとのズレを届ける（§2.10） | dispatcher（1 巡の 4c の続き）。ほかに打つ者はいない | 同じ段の `estimate` が 2 度届く | ①控えの lock（#2）＋②控えの `Estimate`（`<issue>\|estimate\|<見込みの値>\|<段>`。積んだ巡の終わりに保存。保存の前に落ちたら次の巡で同じ段をもう一度積む＝届くのは1度か2度で、落ちることは無い） |
| 22 | 外の信号を読む（`andon signal collect --due`。§2.2.1） | dispatcher（1 巡の 4e）。オーナーが `andon signal collect` を手で打つこともある | 同じ組を every より短く読む（gh の上限を食う）・記録の書き込みが混ざる | ①記録の lock（`<slug>.signals.json.lock`。collect と delivered が取り合う。取れるまで待つ）の中で `read_at` を読んで書く＝`--due` は組ごとに every 分に1回だけ読む。手で打つ分（`--due` なし）は間隔によらず読むが、同じ lock の中で同じ規則で当てる（`count` が1つ多く増えるだけ）。⑥出所へは書かない |
| 23 | `now` の信号を届ける（通知 `signal`。§2.2.1） | dispatcher（1 巡の 4e）だけ。`andon signal mark-delivered` を打つのも dispatcher だけ | 同じ出来事の `signal` が 2 度届く | ④信号の記録の `delivered_episode`（届けた出来事より前・同じ出来事では書かない。書くのは①記録の lock の中）＋①控えの lock（#2）＋②控えの `Pending`（同じ信号は置き換え）。積んだ待ちを控えに保存してから `delivered` を書く。保存のあと書く前に落ちたら次の巡でもう一度積む＝届くのは1度か2度で、落ちることは無い |
| 24 | memory の量の線を届ける（通知 `memory`。§2.11） | dispatcher（1 巡の 4f）。ほかに打つ者はいない | 同じ超え方の `memory` が 2 度届く・kanban の数だけ届く | ①`.dispatcher.lock`（#1。セルに dispatcher は1本）＋②memory の記録の `over`（セルに1つ。線以下に戻るまで、どの kanban でも積まない。積んだ kanban の控えを保存したあとに書く。保存の前に落ちたら次の巡でもう一度積む＝届くのは1度か2度で、落ちることは無い。値はプロセスの中にも持ち、ファイルだけを書けなくても積み直さず、次の巡で書き直す）＋②控えの `Pending`（課題の無い同じ種類は置き換え） |
| 25 | approve のまま止まったを届ける（通知 `gate`。§3.2） | dispatcher（1 巡の 5d）だけ。merge の記録を読むだけで、書かない | 同じ approve の止まりが 2 通届く | ②控えの `Stuck`（課題 → 届けた `approved` と head の組。同じ値では積まない。merge の記録の `approved` と head の組が替われば捨てる）。`approved` を書く・消すのは merge だけ（回し直しでは測り直さない。列で取り込みを待つ approve は、取り込みで head が動いても残す。ADR-0068 決めたこと 9） |
| 26 | 結果の記録を書く（`outcome.json`。§2.12） | dispatcher（`log.jsonl` の `{"status": "done"}` の行ごとに 1 回。1 巡の 5e）。ほかの書き手はいない | `outcome.json` が書き直される（`at` が替わる）。2 度目の読みの間に PR が閉じられた・開き直された・セッションログが消えた（30 日）なら中身も替わる | ④`outcome.json` が在れば書かない（ファイルが「書いた」の印）＋②控えの `log_pos`（`done` の行は 1 度しか読まない）と `Outcomes`（書いたら外す。失敗は次の見回りの 1 回だけ打ち直し、諦めたらログに 1 行で外す）。書くのは一時ファイル＋rename |
| 27 | ダイジェストを集めて組み立て、ローカルの tray（届かなければ `files/`）・Cloudflare の tray・Slack へ出す（`andon digest collect`・`build`・`send`。[contract.md](contract.md) §26〜§28。collect が main を取り直すのは打つたびに別の一時の写しで、checkout に書かない） | ダイジェストの課題の担当（課題ごとに 1 人）。オーナーや Chief of Staff が手で打つこともある | `input.json`・`digest.json`・`digest.html`・`message.txt` が書き直される・同じダイジェストが同じ送り先へ 2 度出る | ④kanban（課題を受け持つ担当は 1 人）＋②`sent.json` の `ok`（送る前に `false` で書き、送れたら `true`。済んだ送り先には打ち直しても出さない。送りそこねた送り先だけ出し直す）＋⑤send は `sent.json.lock` の flock で1本ずつ（読んで、送って、書くまで）＋⑥報告の名前（tray と `files/`）に課題の番号を入れる（同じ日に別の課題で作っても前の 1 枚を上書きしない）。書くのは一時ファイル＋rename。**Slack に届いてから `ok` を書くまでに落ちた分は防がない**（次に打つともう一度届く。届くのは 1 度か 2 度で、落ちることは無い） |
| 28 | 空きでルーチンを撃ち、通知 `idle` を届ける（§2.13） | dispatcher（1 巡の 3a）。オーナーが `kanban routine run` を手で打つこともある | 同じ空きでトリアージ・振り返りが 2 つ足される・同じ課題の `idle` が 2 度届く | ①控えの lock（#2）＋kanban の lock と `open`（#8。ルーチンの課題が残っている間は撃たない。トリアージは臨時の課題があっても撃たない）＋②控えの `Idle`（前に見た時刻。見る間より短い間は見直さない。知らせた id と lint の印。積んだ巡の終わりに保存。保存の前に落ちたら次の回でもう一度積む＝届くのは1度か2度で、落ちることは無い）＋②控えの `Pending`（課題の無い `idle` は置き換え。前の `unstarted` と `fired` を足し、`lint` の件数を残す） |
| 29 | ハーネスのトレースとログの受け口（`andon otel serve`。[contract.md](contract.md) §30。常駐） | boot（`hc` があるとき）と、役の起動の行が打つ `andon otel env`（listen していなければ）が起動する。オーナーが手で起動してもよい。`image/apply-main.sh` の apply と revert は、`/opt/andon/bin/andon` から起動した受け口を止めてから boot を打ち直し、当てたパッケージで起動し直させる。ほかの書き手はいない | 2 つ目は `127.0.0.1:4318` の bind に失敗して起動せずに終了コード 1 で終わる。同じ記録を 2 つの受け口が書くことは無い | ⑥ポートを取れるプロセスは 1 つだけ（listen の確認と bind の失敗。#14 と同じ形）。1 つのプロセスの中の書き足しは lock で 1 行ずつ。受け口は kanban も `project.json` も読まず、置き場の外へは書かない（`os.Root` で開く。属性の形を確かめてからパスにする） |
| 30 | ハーネスの生の記録の寿命の片付け（§2.14） | dispatcher（1 巡の 5f。プロジェクトごとに 1 日に 1 回）。受け口は片付けない | 同じ日に 2 度片付ける。消すだけなので、結果は同じ | ⑥消すだけ（2 度走っても同じ）＋置き場の直下の印 `.pruned`（mtime。1 日たつまで走らせない）＋①`.dispatcher.lock`（#1。セルに dispatcher は 1 本）。受け口が書いている最中のフォルダを消したら、受け口が作り直して 1 度だけ開き直す |
| 31 | ローカルの tray（`andon tray serve`。[ADR-0064](adr/0064-tray.md) 決めたこと 6・26。常駐） | boot が起動する（Node とビルドした tray があるとき）。`image/apply-main.sh` の apply と revert は、`/opt/andon/bin/andon` から起動した serve（と前のパッケージの files サーバ）を止めてから boot を打ち直し、当てたパッケージで起動し直させる。オーナーが手で起動してもよい | 2 つの serve が同じデータ（D1 と R2 の置き場）を書く・控えの宛先が食い違う | ①`serve.lock`（状態の置き場。serve が動いている間ずっと持つ。取れなければ動いている serve の宛先を出して 0 で終わる）＋②控え `serve.json`（書いた serve の pid つき。止まるときに自分の控えだけを消す。boot は控えの pid が動いているかで起動を決める）＋⑥一覧の面の番号は bind に失敗すれば起動しない。アップロードの口の書き込みは tray の D1 の一意の組で1つにまとまる（#15） |
| 32 | 前のタグからの変更の数を届ける（通知 `version`。§2.15） | dispatcher（1 巡の 4g。kanban ごとに 30 分に 1 回）。ほかに打つ者はいない | 同じ段の `version` が 2 度届く・checkout の取り直しが Chief of Staff や担当の `git fetch` とぶつかる | ①控えの lock（#2）＋②控えの `Version`（repo → タグと知らせた段。積んだ巡の終わりに保存。保存の前に落ちたら次の回でもう一度積む＝届くのは1度か2度で、落ちることは無い）＋②控えの `Pending`（同じ repo の `version` は置き換え）。取り直しは `refs/remotes/origin/<既定の branch>` だけで、ぶつかって落ちたか git か gh が 2 分待っても返らなければ、ログに 1 行で次の回に読み直す（⑥何度取り直しても同じ） |
| 33 | セルの CPU の使い方を記録する（`~/.local/state/andon/cpu/`。§2.16） | dispatcher（巡の終わりにセルで 1 回）。ほかに書く者はいない | 同じ間を 2 度数えて行が二重になる・差を出す元が混ざる | ①`.dispatcher.lock`（#1。セルに dispatcher は 1 本）＋②前の記録 `.last.json` の時刻（5 分たつまで書かない）。先に `.last.json` を一時ファイル＋rename で書き換えてから行を足すので、間で落ちると行が 1 つ欠けるだけで、同じ間を 2 度数えない。片付けは消すだけ（2 度走っても同じ） |
| 34 | ruleset を続けて読めないを届ける（通知 `gate` の `ruleset_unread`。§5） | dispatcher（1 巡の 5g）だけ。merge の記録を読むだけで、書かない。数えるのは merge | 同じ続きの知らせが 2 通届く | ②控えの `RulesetUnread`（課題 → 届けた head と続きの最初の時刻 `rules_unread_since` の組。同じ値では積まない。merge の記録で続きが替われば捨てる）。控えは待ちの通知と一緒に保存するので、保存の前に落ちれば次の巡で積み直し、保存したあとは積まない |
| 35 | 返したレビュアーを片付ける（`andon issue finish`。§2.18） | dispatcher（1 巡の 5a）。元の課題の finish（`andon issue merge`・`settle`・Chief of Staff の手）も、done でないレビュアーの子課題を片付ける | 2 度目の finish は、done の課題に打てないので断られる（ログに 1 行） | ①控えの lock（#2。プロジェクトごとに直列）＋`andon issue` の lock（`<slug>.issue.lock`。finish・merge・settle・resume は命令の間ずっと持つ）＋④kanban の status（finish は `review` の課題にだけ打つ。done は打てない） |
| 36 | PR の Artifacts を出す（`andon issue publish`。§2.19） | dispatcher（巡の lock を離したあと。1 巡に 1 課題）。Chief of Staff かオーナーが手で打つこともある | 同じ head の同じ名前が 2 度送られる。中身と commit が同じなら GitHub はバージョンを増やさない | ①セルの `.publish.lock`（dispatcher が取って子に渡す。手で打った publish も取る。セルで 1 本）＋課題の `library/artifacts/.publish.lock`（取れなければ終了コード 5）＋④`published.json` の `ok` と `attempts`（出し終えた head と 3 回失敗した head を拾わない）＋控えの `.publish.json`（課題と head ごとの起動の回数。3 回で止める） |
| 37 | 並行の枠の数を記録する（`~/.local/state/andon/dispatcher/<slug>.slots.jsonl`。§2.20） | dispatcher（プロジェクトを回した直後）。ほかに書く者はいない | 同じ間の行が 2 つになる。読み方は行の間の長さで数えるので、割合は変わらない | ①`.dispatcher.lock`（#1。セルに dispatcher は 1 本）＋②記録の最後の行の `at`（5 分たつまで書かない） |

### 7.3 守りが無い所（直さない。報告のための一覧）

| # | どこ | 起きること | 重さ | 直すなら |
|---|---|---|---|---|
| G7 | **別のマシンをまたぐと、①の lock は効かない**（#1・#2・#7・#9） | 控えも kanban の lock も指揮側のマシンの普通のファイル。指揮側が 2 つのマシンに分かれる（dispatcher を 2 台で回す）形は、今の守りでは**成り立たない**。作業側のマシンから kanban を直接書く形も同じ（`flock` は NFS などで効かない保証が無い） | 前提の違反（今は起きない） | 指揮側は 1 つのマシンと決めたまま（design.md §1.5）、作業側からの入口を `andon issue …` の command に閉じ、別のマシンなら `hc` 越しに指揮側で打つ。**作業側の Stop フック（`stop-check`）が kanban を読む分は、別のマシンでは指揮側へ写す形にする必要がある**（#11。この PR の外） |
| G8 | 控えが無くなると（消した・別のマシンへ移した）、「初めて見る kanban」として扱う（§2.1） | 通知の元は位置を控えるだけで過去を流さない。gate を回した記録は merge の記録（別ファイル）にあるので失わない。merge の記録も無くなったら、merge がその review 入りのあとに書かれた今の head の gate の記録 `library/gate/<head>.json` を引き継ぎ、問いや通知を出し直さない（判定のあとに止めた判定と、マージに進んだ approve で `merged` もその review 入りのあとの gate の問いも無いものは、引き継がずに gate から回し直す。後者は回し直しを待っていたものと見分けられないため）。レビュアーは kanban と端末のラベルで引き継ぐ（#3）。マージ済みの印は `library/gate/<head>.json` の `merged` | 低 | 控えの置き場を kanban の外（`~/.local/state`）に置くのは決めたこと（§6）。移すときは控えごと移す |

### 7.4 この表を保つ

- 常駐・定期の処理を足すとき（`kanban tick` を入れる・新しい routine の道・外の信号〈`signal`〉・別のマシンの dispatcher）は、**この表に行を足してから**入れる。「走らせる者は 1 者か」「二重に走ったら何が起きるか」「守りは何か」を空欄にしない。
- 守りを足したら、7.3 の該当行を消して 7.2 の「今の守り」へ移す。
- 状態の定義（[process/states/](process/README.md)。[ADR-0017](adr/0017-process-definitions.md)）の「2 回起きてはいけない」移り方は、1 件ごとにこの表の行を指す。行を足す・番号を替える・守りを書き換えるときは、指している移り方も一緒に直す（`tests/process.sh` が突き合わせる）。

---

## 出典

- 前の工場の通知の係の設計（2026-11-03。private の記録）: herdr-flightdeck の `docs/yard-news.md`（担当が打ち込んで書きかけに貼り付いた件・Shepherdr〈公開の OSS〉の news の形・入力欄の読み方・`<no-reply>` と `news.replied`・オーナーの決定 2026-11-03）と、template-yard の `docs/orchestration.md` §3.3（知らせの元・届ける前の守り・残る危険）。
- 前の工場の実装: template-yard の `lib/yard/news`（見回り・止まった担当の見分け・プロバイダのエラーの再送・入力欄の読み方・ANSI の dim の組み直し）と、その変更の記録（2026-11-04。薄い字のサジェストで約40分・11件が溜まった件、組み直しを `hc read` と突き合わせる形・制御列の許可の一覧・控えて戻す列・colon 形式の色。独立レビューの指摘から）。
- shepherdr（MIT）の scheduler: プロバイダに切られたときの「続けて」の間（1・2・4・8 分）と、5 回目に切られたらオーナーへ上げる形（§2.4）。
- Andon の側: [design.md](design.md) §0.1・§1.7・§3.2 F1・F8・§5.2 P3b・P6a・P6b、[contract.md](contract.md) §6・§8・§9、[decisions.md](decisions.md) §6（2026-11-03 の通知の決定）・§7（F1・F8 の回答）。
