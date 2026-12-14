---
読む時: gate がオーナーを要する（`<id> asked` で `from: gate`）・approve で止まった・予約した PR が進まない・上限を超えた回（dispatcher がレビュアーを起動しなかった）・差し戻しのとき
消す条件: needs_human の理由ごとの振り分け（2）は「gate の問いの JSON が理由ごとにオーナーへ出す文と推奨案を持つようになったら」。差し戻しの数え方は「kanban が差し戻しの回数を数え、2回目で切り直しを通知に出すようになったら」。予約した PR が進まないときの手は「dispatcher が止まっている間も列が進み、main の検査が落ちたときに回し直すか直す課題を切るかを推奨まで出すようになったら」
---

# レビューと gate（オーナーの判断が要るときだけ）

**インナーループは dispatcher が回す**（`docs/dispatcher.md` §5）。Chief of Staff はターンを使わない:
担当の `andon issue review-request` → dispatcher がレビュアーを起動する（`kanban add --parent`・detached worktree・`hc run`。依頼書の宛先は担当）→ レビュアーの結果は担当へ届く →
担当の `andon issue submit` → dispatcher が `andon issue gate` を回す → `approve` ＋ `merge: auto` ＋ 委譲の範囲内ならマージして `andon issue finish` ／ `fix` は担当へ返す ／ `needs_human` は問い（`from: gate`）。
gate は PR の head の GitHub の checks が揃うまで `wait`（終了コード 5）で、**通知も問いも出ない**。dispatcher が見回りのたびに gate から回し直す。CI が1つも無いまま 30 分たつと `needs_human`（`asked` で届く）。
誰がどの端末をどう起動するかの一覧は `docs/operate.md` の「役の配置と起動」。
Chief of Staff が決めるのは、依頼書の Settings（`brief.md`。`review`・`reviewer`・`review_rounds`・`merge`）だけ。レビュアーを手で起動しない・`andon issue gate` を手で回さない（下の「予約した PR が進まないとき」の 1 だけは手で打つ）・指摘を中継しない。
名指しの委譲（`andon delegation grant merge <A|B|C> --issues <id,…>`）は gate が回る前に効かせる。名指しされた課題を、担当の `andon issue submit` の前に `merge=auto` にする。gate がもう決めた課題には head が動くまで効かず、担当が `one_way` を申告した課題には効かない（どちらも今までどおりオーナーのマージ）。

## `needs_human` のとき（`<id> asked` で `from: gate`）

1. `issues/<id>/library/questions/<n>.json`（`facts` に理由・PR・gate の記録のパス）と、記録 `library/gate/<head>.json` の `reasons[]` を読む。
   問いがもう閉じていて、答えが「担当が作業中に戻した。」か「担当が作業中に戻してからレビュー待ちに戻した。」で始まるなら、オーナーにマージを頼まず何もしない（担当が作業中に戻した課題の問いを dispatcher が閉じた。gate がレビュー待ちの新しい回で決め直し、オーナーへ回れば新しい問いが来る）。
2. 理由が委譲（`delegation: merge=… < tier …`）だけなら照合は通っている。gate は委譲の範囲を最後に見るので、検査・CI・レビュー・受け入れ条件は済んでいる（`docs/contract.md` §7 の「決定式の順」）。オーナーにマージを頼む（3）。
   ほかの理由（conflict・base・作者・予約キーを信じられない・Must fix の見送り・同じ head で2度目の Must fix・gate が判定できない）は、オーナーへ（ask-one-by-one skill の1問ずつ）。
   gate が判定できなかった問いの推奨は「Chief of Staff が原因を直してから回し直す」（印が無いと、必須の check でオーナーもマージできない）。原因を直したら担当に `andon issue submit` を打ち直させ、gate を回し直す。
   直せば済むとオーナーが答えたら、担当へ `hc send` で理由を返す（担当が `kanban start` で戻して直し、同じ手順で返す）。
3. オーナーにマージを頼む。ほかの問いと同じく返事の本文に書いて終える（ask-one-by-one skill §2）。オーナー待ちの PR の印（`andon/gate`）は緑で、説明文の括弧に理由がある（印の読み方は `docs/operate.md` の「PR の印の読み方」）。課題の番号（タイトル）と PR の URL を書き、何が変わったかを言う。CI の結果も書く。gate の記録 `library/gate/<head>.json` に `reserve_update: true` があれば、その repo は仕組みが働く repo（既定の branch の ruleset が base の最新と印 `andon/gate` の両方を求める）なので、「PR が main より遅れていれば、GitHub はマージを断り、予約のボタン（Enable auto-merge）を出す。それを押せば足りる」と書き添える。担当に rebase を頼まない。予約を見た dispatcher が main を取り込ませ、gate が判定し直して緑の印を書くと、GitHub がマージする（ADR-0068 決めたこと 2・5）。記録に `reserve_update` が無い repo では書き添えない。印が必須でない repo で予約や「Update branch」を押すと、gate が判定し直す前に GitHub がマージしうるので、遅れた PR は今までどおり `finish.md` の影響の表で扱う。レビューの回数と結果、見送った指摘があればそれも、それぞれ文で書く。`andon waiting list --json` のその課題の行の `holds` が1件以上なら、「この後ろで N 件が待っている」を書き足す（N は `holds` の件数。ask-one-by-one skill §2 の 1）。**Chief of Staff はマージしない**（`gh pr merge` は managed settings で打てない）。
   オーナーがマージしたら、dispatcher が次の見回り（1分以内）で拾い、この問いを「オーナーがマージした」と閉じて片付ける（`finish.md`）。問いの答えと受け取りを手で書かない。
   マージ待ちの PR の rebase を担当に頼んだときも、この問いを手で閉じない。担当が `kanban start` で作業中に戻すと、dispatcher が 1 分以内にこの問いを閉じる。担当の `andon issue submit` は gate の問いを数えずに通り、閉じる前に戻っても gate がレビュー待ちの新しい回で決めたときに閉じる（オーナーへ回れば新しい問いが来る）。
4. マージの依頼を出した課題はオーナー待ちになり、枠から外れる。続けて `start.md` の 1 で枠を数え直し、空いていれば起動できる課題を起動する（オーナーのマージを待たない）。

## PR を止める（オーナーに待つよう頼むとき）

別の問い（理由の課題。オーナーの課題の判断や Chief Engineer の検討）の答えが出るまで、ある課題の PR をマージさせたくないときに使う（`docs/contract.md` §2 の `hold`）。頼む文だけではマージは止まらない。

1. オーナーに待つよう頼む前に `andon issue hold <id> <理由の課題>` を打つ。成功で返ってから、オーナーに待つよう伝える（返る前は、印がまだ緑のことがある）。失敗で返ったら、理由の1行をそのままオーナーに伝え、待つよう頼まない（`hold` は書いたままで、dispatcher が次に PR を読むとき印を黄に揃える）。`kanban set <id> hold=…` で直に書かない（印を黄にするのが次の巡まで遅れる）。
2. 止めている間、gate は回らず、dispatcher はマージしない。PR の印は黄（「メンテナーの確認を待っています」）で、オーナー待ちの一覧はこの PR をマージの依頼に出さず、理由の課題の行の後ろに数える。gate が判定したあとに止めたら、その判定と gate の問いは dispatcher が捨てる。担当は止めを外せない（担当が `hold` を消しても止めたまま）。
3. 答えが出たら、答えを担当へ渡し、担当がそれを直しに入れて push し `andon issue submit` を打ってから、`andon issue unhold <id>` を打つ。答えが「直さない」なら、担当へ伝えたうえですぐ外してよい。外すと次の巡で gate が今の head で回り直して印を書く。理由の課題が done になっても止めは外れない。外し忘れは dispatcher が知らせる（`watch.md` の通知の表）。
4. レビュー中・止めている PR の URL を、マージの依頼と同じ返事に並べない（オーナーがどれを押してよいか取り違える）。

## approve で止まったとき（`<id> gate: approve` のあと `merged` が来ない）

`merge: person`、または `merge: auto` を最後に書いたのが Chief of Staff でない。オーナーにマージを頼む（上の3と同じ形）。枠は上の4と同じく数え直す。オーナーがマージしたあとは `finish.md`。
理由に「既定の branch の先頭の commit で必須の checks が落ちていて、列が取り込みを打たずに止まっている」があれば、PR はもう列に入っている（オーナーが予約したか、dispatcher が自分でマージする）。マージを頼み直さず、下の「予約した PR が進まないとき」の 2。

## 予約した PR が進まないとき

既定の branch の ruleset が base の最新と印 `andon/gate` の両方を求める repo（仕組みが働く repo）では、main より遅れた PR はオーナーの予約（GitHub の自動マージ）を合図に、dispatcher が 1 本ずつ main を取り込ませ、gate が新しい head で判定し直してから GitHub がマージする（ADR-0068 決めたこと 2・7）。
予約した PR が何を待っているかは、予約の控え `issues/<id>/library/reserved.json` の `waiting` で読む（書くのは dispatcher だけ。読むだけ）。`order`（列で順を待つ）と `checks`（取り込んだ head の検査を待つ。30 分を過ぎると列は次へ進む）は、何もしない。`conflict` は、衝突していて取り込めないので、`finish.md` の影響の表の `conflict: true` の行の文で担当に rebase を頼む。`waiting` が空（取り込んだ検査が待つ上限を過ぎた・もう追いついている）なら、dispatcher の次の巡を待つ。
列が進まないのは次の 2 つのときで、どちらも ADR-0068 決めたこと 14 の手を使う:

1. **dispatcher が止まっている**（`watch.md` の「留守のあと・dispatcher の様子」で戻らない）。列は進まず、予約した PR は取り込まれない。dispatcher を戻すのが先で、戻るまでの間は、予約した PR を 1 本ずつ次のとおり進める。
   オーナーに、PR の画面の「Update branch」を押してもらう（PR の URL を書き、押すと main が取り込まれることを言う）。取り込まれたら、Chief of Staff が `andon issue gate <id>` を手で打って新しい head で判定し直させる。checks が終わっていなければ `wait`（終了コード 5）で返るので、終わってから打ち直す。前と同じ判定（approve かオーナー待ち）を決めて緑の印が付くと、GitHub が予約どおりにマージする。判定が前と違えば gate が予約を外し、dispatcher が止まっているので問いも置かれない。記録の `decision` と `reasons[]` を読み、approve かオーナー待ちなら上の「`needs_human` のとき」の 2 から進める。差し戻しを決めたら、下の「差し戻し」の 1 を足してから、記録 `library/gate/<head>.json` の `reasons[]` を担当へ `hc send` で返す（dispatcher が返すはずだった文）。取り込んだ head の差し戻しなので、文に「直す前に git pull --ff-only で branch の先を受ける。」を添える。
   マージされたら `finish.md` の「dispatcher が止まっているとき」の手で片付け、次の 1 本を頼む。2 本を同時に取り込ませない（1 本入るたびに残りがまた遅れ、検査が回り直る）。
2. **main の検査が落ちている**（`waiting` が `main`、または approve の通知の理由に上の文がある）。既定の branch の先頭の commit で必須の checks が落ちている間、dispatcher は取り込みを打たない。落ちた run を `gh run list --repo <owner/repo> --branch <既定の branch> --limit 5` と `gh run view <run> --repo <owner/repo> --log-failed` で読む。
   揺れる検査（同じ検査が前にも、変更と関係なく落ちて回し直しで通った）なら、回し直す。Chief of Staff は `gh run rerun` を打てない（`package/settings.json` の許可に無い）ので、オーナーに、落ちた run の URL を書いて、画面の「Re-run failed jobs」を押してもらう。揺れか壊れかが読めなければ、回し直しを 1 回だけ頼む。
   また落ちるか、本当に壊れているなら、直す課題を切り（`cut.md`）、その PR を先に入れる。直す PR が遅れていれば、列は止まっていて取り込まれないので、オーナーに「Update branch」を押してもらうか、担当に rebase を頼む。main が直れば、列は次の巡から進む。

## 上限を超えた回（`<id> report` で、dispatcher がレビュアーを起動しなかった）

`report.json` の `review_request` の `round` が `review_rounds` を超えた（`extra: true`）。起動するかは Chief of Staff が決める:
上限を使い切っても critical / major が残っているなら起動する——`kanban set <id> review_rounds=<round>` を打てば、dispatcher が次の見回りで起動する（見るのは `previous..commit` の差分だけ）。
minor 以下だけが残っているなら起動せず、見送りに残して `andon issue submit` へ進むよう担当に `hc send` で返す。追加の回でも同じ指摘が続いて収まらないと見たらオーナーへ（1問ずつ）。

## 差し戻し（2回で通らなければ切り直す）

差し戻し＝担当の成果を通さずに返すこと（gate の `fix`・オーナーの差し戻し）。レビューの回（`review_rounds`）は担当の工程なので数えない。
担当の日報（`library/journal.md`）は検収の判定に使わない。日報の中身（無い・短い・不満）を理由に差し戻さない。
記録は依頼書への追記で、その数が回数:

1. 返す前に、依頼書（`issues/<id>/brief.md`）の末尾に `## 差し戻し（<日付>）` と理由を1行足す。
   gate の `fix` は dispatcher が担当へ返し済みなので、`<id> gate: fix` の行を受けたら足すだけ（届くのは担当へ送れなかったときだけ。`watch.md` の表の `gate: fix` の行）。オーナーの差し戻しは足してから `hc send <agent> "<理由>"`。
2. 依頼書に `## 差し戻し` が2つあってまだ通らない（3回目を返すことになる）なら、手直しを重ねない（advisor に相談してから決める。`cut.md` の「オーナーの入口」）:
   依頼書を直した新しい課題を `kanban add`（「なぜ」に元の番号（タイトル）と差し戻しの要点）し、オーナーに go を取って元の課題を `andon issue finish <id>`、PR を `gh pr close <n>`（branch は残る）。
   go を待つ間は担当へ `hc send <agent> "手を止めて。依頼書を直して切り直す"`。新しい課題は `start.md` の手順で起動する。
