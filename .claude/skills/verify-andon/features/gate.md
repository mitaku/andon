# gate

課題が `review` に入ると、dispatcher が `andon issue gate <id>` を回し、PR の head・checks・レビュー・委譲・条件表（`/opt/andon/gate.json`）を照合して、判定（`approve`・`fix`・`needs_human`・積んだ課題の前の PR 待ちの `behind`）とレベル（A・B・C）を記録に書く。`merge: auto` で委譲の範囲の中の `approve` は dispatcher がマージし、`fix` は担当へ、`needs_human` はオーナーへの問いになる。

## 細かい機能

- `gt-record` 当てたあとの gate の記録（`library/gate/<head>.json`）が、判定が `approve`・`fix`・`needs_human`・`behind` のどれかで、レベルが A・B・C のどれかで、head が 40 桁の commit で、理由が配列である。積んだ課題の前の PR 待ち（判定 `behind`・終了コード 6）の記録も同じ形で、理由の 1 行目が前の課題を名指す決まった文（前の PR 待ちの「前の課題 <id> の PR がまだ main に入っていない」か、前の課題がマージされずに終わったときの「前の課題 <id> がマージされずに終わった」）で、名指す課題がその課題に積んだ前の課題（`stacked_on`）で、`merged` が false。読めない記録（JSON の object でないか、時刻 `at` が文字列でない）が当てたあとに書かれていれば落ちる。手順はこの 2 つも確かめ、外れた behind の記録で落ちる。見る道: 検証の担当だけ。
- `gt-size` 当てたあとの gate の記録で、行数の線（`size_human_lines`）は、既定の条件表（パッケージの `gate.json`）が持たず、セルの `gate.local.json` に書いたときだけ働く。`gate.local.json` は gate と同じに、セルの repo の HEAD のもので、最後に変えた commit の author が `andon.toml` の owner のときだけ重ねる。表がキーを持たなければ、線を持たない表として確かめる（既定の値が効く）。キーの値が gate の読めない形（null・負の数・整数でない値・int64 に入らない数）なら FAIL にする。重ねた表が線を持たなければ、どの記録も `tier_reasons` に `size_human_lines` の理由を持たない（1,000 行を超えた PR も行数ではレベル C にならない）。持てば、`changed_lines` が線を超えた記録がその理由を持つ（ADR-0076 決めたこと 11）。線を超えた記録（持たない表では 1,000 行を超えた記録）が無いか、当てたあとの期間に `gate.local.json` を変えた commit があれば、ok にせず note を出す。見る道: 検証の担当だけ。
- `gt-route` 判定ごとに課題が動いた（`approve` はマージかオーナーへ、`fix` は `doing`、`needs_human` は問い、`behind` はマージも問いもせず `review` のまま通知 `gate` を Chief of Staff へ届ける）。手順は behind の記録を名指す gate の問い（facts の「gate の記録 <パス>」）があれば落ちる。前の PR 待ちのまま（課題の最後の gate の記録が behind で、報告の commit がその head）の課題が review でなければ落ちる。最後に status を変えたのが Chief of Staff の端末（差し戻し・取り消し）なら落とさない。通知は届いたあと控えから消えるので、手順は読まない。見る道: 検証の担当だけ。
- `gt-answer` dispatcher が閉じた問いは gate の問い（`from: gate`）だけで、dispatcher が書いた答えは印が `machine`、「決め直した」の答えが名指す gate の記録が在る。見る道: 検証の担当だけ。
- `gt-past` 当てたあとに、担当の `andon issue submit` が受け取られていない問いを越えて `review` に入った（`kanban review <id> --past <id>#<n>,…`。kanban の履歴の `review` の行の `forced`）とき、越えた問いは gate の問い（`from: gate`）だけで、前の head の問い（事実の「gate の記録 <…>/gate/<head>.json」の行が、その行のあとに gate が判定した最初の記録の head と違う）か、gate が判定できずに出した問い（その行が無い）である。今の head の gate の問いは越えない。Chief of Staff の端末の `review` の行（`--force` で越えた）は数えない。その行のあとに gate の記録が無い行（gate が wait か判定できずに終わった）と、最初の記録の順が分からない行（記録の時刻が行と同じ秒か、最初の時刻の記録が 2 つ以上）は、今の head の問いかを確かめられないので ok に数えない。確かめた行が無ければ note を出す。見る道: 検証の担当だけ。
- `gt-headless` 当てたあとに dispatcher が「gate が判定できずに出した問い。gate が今の head（<head>）で決め直した（記録 <パス>）」と答えて閉じた問い（事実に gate の記録の行が無く、どの head の問いか読めない問い）は、閉じた行より前に課題が最後に `review` に入った行より前に出ていた（前の `review` の行の問い）。今の `review` の行のあとに出た問い（同じ行の gate が判定できなかった問い・マージのあとの片付けの失敗の問いなど）は閉じない。時刻は秒までしか無いので、kanban の履歴の行の順で見る。閉じた問いが無ければ note を出す。見る道: 検証の担当だけ。
- `gt-tools` セルの条件表（`gate.local.json`）に検査の command がある repo で、PR の head に `mise.toml` があるとき、当てたあとの gate が検査の command の前に一時の worktree で `mise install` を打ち、検査が道具の無いことで落ちない（gate の記録の `checks` が `command not found` の失敗を持たない）。入れられなければ判定せず、理由を事実に持つ gate の問いが試しの課題に出る。dispatcher の端末のログ（`hc read dispatcher`）にも理由が出る（ADR-0063 決めたこと 8）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
- `gt-skip` 当てたあとに PR 無しで `review` に入った課題（検証・マージ後のレビュー）のうち、報告の課題（`deliverable: report` を書いた時点の Chief of Staff が書いた課題。報告の commit を見ない。数えるのは印を書いた行より後の `review` の行だけ）と、報告の commit が既定の branch に入っているもの（自分の commit が無い）に、gate が fix を返していない（kanban の履歴で、`review` に入った行の次の status の行が同じ担当の端末の `doing` でない。`<slug>.merge.json` にその行の分が残っていれば、`decision` が `fix` でない）。見る道: 検証の担当だけ。

- `gt-restack` 積んだ課題の前の課題が `done` になると、dispatcher が次の巡で、PR が open の積んだ課題の gate を 1 回だけ回し直す（前の課題の PR を読めなければ次の巡で回し直し、3 回目に Chief of Staff へ知らせる）。前の課題の PR が既定の branch へマージされていれば、gate は理由「前の課題 <id> が main に入った。andon issue restack で載せ替える」の `fix`（記録に `restack: true`）を返し、担当へ載せ替えの直しが 1 回届く。マージされずに終わっていれば `behind` のまま理由の 1 行目を「前の課題 <id> がマージされずに終わった」に替え、通知 `gate` が Chief of Staff に 1 回届く（問いは出さない。ADR-0067 決めたこと 12・14）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
- `gt-stale-base` PR の分かれ目より後に main で検査の置き場（`internal/gate` の `CheckPlaces`。tray の検査と設定も入る）が変わった PR と、PR 自身が検査の置き場を変えて main が進んだ PR を、当てたあとの gate が古い base を理由に返さない。記録の理由に「base が古い」が無く、記録に `base_ahead` も無い（ADR-0086 決めたこと 3）。見る道: 検証の担当だけ。
  - 手で読む: 当てたあとに main で検査の置き場が変わったかを `git log` で読み、その後の記録と突き合わせる。道は GitHub と main の履歴を読まない。手順は動かし方の「古い base を読む」。
- `gt-reserve` 当てたあとの gate の記録のうち、積んでいない PR で PR の事情・予約キー・条件表が揃った判定は、repo の既定の branch の ruleset が base の最新と印 `andon/gate` の両方を求めていれば `reserve_update: true` を持ち、求めていなければ持たない。どちらでも理由に「base が古い」が無く、`base_ahead` を持たない（ADR-0086 決めたこと 3）。`reserve_update: true` で、dispatcher が自分でマージする approve（merge の記録に `approved`）を決めた `review` の課題は、ruleset を戻すと、dispatcher が 1 分以内に同じ head で gate を回し直す。`needs_human` と merge: person の approve は回し直さない（ADR-0068 決めたこと 4・5。ADR-0086 決めたこと 3）。既定の branch か ruleset が読めない（権限・404・形が違う・5xx）巡は、働かない repo に変わったと読まず、回し直さない。続けて読めない巡（条件表が読めない巡も）を merge の記録の `rules_unread` に数え、数が 10 に届いた続きごとに 1 回だけ、dispatcher が記録を読んで Chief of Staff に通知 `gate`（今の判定に `ruleset_unread: true`）を届け、ログに「<id> の仕組みが働く repo かを 10 回続けて読めない（<続きの最初の時刻> から）。…Chief of Staff に知らせる」を出す。読めた巡で数えが消える（ADR-0068 決めたこと 4 の 2026-12-12 の追記）。見る道: 検証の担当だけ。
  - 手で読む: GitHub の ruleset の今の形と dispatcher のログを記録と突き合わせる。道は GitHub を読まない。手順は動かし方の「仕組みが働く repo の印を読む」。
- `gt-carry` 報告の commit に既定の branch を merge commit で取り込んだだけの head（親が 2 つ・一方が報告の commit か同じ形の head・もう一方が既定の branch・中身が git の自動の合わせと同じ）を、当てたあとの gate が「report.json の commit が PR の head と違う」で返さず、前と同じ判定なら記録に `carried_from` を書いて、PR へのコメントも、Chief of Staff への通知 `gate` も、新しい問いも足さない（開いている gate の問いは `carried_from` の head を指したまま残る）。checks を待つ時計はその head を初めて見た時刻（`gate/<head>.seen`）から数え、計測と振り返りが `carried_from` の記録を数えないことは `ms-behind`・`rt-behind` が通る。マージされた PR の head が手元の branch の先なら、finish が branch を消す（ADR-0068 決めたこと 8）。取り込みの形の head（`gate/<head>.seen` のある head）を gate が `fix` で返すと、担当へ届く文に「直す前に git pull --ff-only で branch の先を受ける。」の 1 文が入り、担当が直したあとの head で gate がオーナーへ回すと、問いの `facts` の先頭が「予約のあと、main を取り込んだ検査が落ちたので担当が直した」になる（ADR-0068 決めたこと 12・受け入れ条件 9）。見る道: 検証の担当だけ。
  - 手で読む: 担当の端末の画面か問いの文まで読み、どの回の取り込みかを読み分ける。手順は動かし方の「取り込みを引き継いだ記録を読む」。
- `gt-settle-base` オーナーが既定の branch でない base（前の課題の branch）にマージした PR の課題を、settle が片付けず、通知 `merged`（`held` に「PR が既定の branch でない base（<base>）にマージされた」）を Chief of Staff に 1 回届ける（ADR-0067 決めたこと 15）。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
- `gt-queue` 当てたあと、仕組みが働く repo の予約（GitHub の自動マージ）のある PR を、settle の 1 分に 1 回の読みが列に入れ、遅れていて順が一番前の 1 本にだけ取り込み（`update-branch`）を打ち、その課題の `library/reserved.json` に予約の時刻と待っているもの（`order`・`checks`・`main`・`conflict`）を書く。生きていてはいけない予約（`review` にいない・止めている・gate がその head を通していない）は外し、dispatcher のログに「予約を外した（<理由>。ADR-0068 決めたこと 11）」の行が出る。gate は初めて通す head に緑の印を書く前に予約を外す。`andon issue finish` はマージせずにやめる課題の予約を外し、予約を確かめられなければ片付けずに止まる。dispatcher が自分でマージする approve の PR も列に入る。仕組みが働く repo でその PR が既定の branch より遅れていれば、dispatcher は `gh pr merge` を打たず（ログに「PR が既定の branch（<base>）より遅れている。列で取り込みを待ち」）、取り込みで head が動いたら gate を回し直し、取り込んだ head を approve と判定し直してから `gh pr merge` を打つ。`gh pr merge` が断られ、読み直した PR が遅れていれば、問いを出さず（ログに「問いにせず、列で取り込みからやり直す」）、次の読みで取り込みを打ち直す（決めたこと 9・受け入れ条件 13）。approve のまま 10 分たった課題の通知 `gate` は、列で順を待つ間（settle の記録の `queue.waiting` が `order`）と、dispatcher が取り込みを打って取り込んだ head の検査を待つ間（`queue.waiting` が `checks` で `queue.updated` がある）は届かず、既定の branch の先頭の checks で列が止まると、理由「既定の branch の先頭の commit で必須の checks が落ちていて、列が取り込みを打たずに止まっている」を添えて届く（ADR-0068 決めたこと 6・7・10・11・12・13・受け入れ条件 16）。取り込みは仕組みが働く repo でだけ打つので、仕組みが働かない repo（ruleset が base の最新を求めない repo。セルの andon の repo は 2026-12-08 からこの形）では、予約を外す行と予約の控えだけが見え、取り込みの行は出ず、控えに `waiting` が無い（衝突しているときだけ `conflict`）。試しの課題の PR には Chief of Staff かオーナーが予約を入れる。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
- `gt-review-named` 当てたあとの gate の記録のうち、レビューが無いので `fix` で返した記録の理由と、`andon issue submit` がレビューが無いので断った文の「子課題 <id,…> はレビューに数えない」が名指す子課題は、どれも profile が `*-review` で終わる（レビュアーに見える子だけ）。担当の子の課題（profile が `*-review` でない）は、review か done でも名指さない。見る道: 検証の担当だけ。
  - 手で読む: 名指した子課題の profile を kanban から引いて照らし、submit の断りは担当のセッションの記録から読む。当たる記録は担当の端末やほかの端末がレビュアーを足した回にしか出ない。手順は動かし方の「数えないレビューの名指しを読む」。

## 辿り着き方（利用者から）

- 担当が `andon issue submit <id>` で `review` に入れると、dispatcher の見回りが gate を回す。
- Chief of Staff かオーナーが `andon issue gate <id>` を打つ（記録を書く。マージはしない）。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- 当てた時刻より後に、gate が1回以上回っている。無ければ `gt-record`・`gt-route` を読まずに note を出し、`gt-answer` だけを読んで終了コード 3（未確認）。dispatcher はオーナーのマージでも問いを閉じるので、gate の記録が無い間にも `gt-answer` の証拠は出る。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh gate <検証する commit>` を打つ。セルの本物の `projects/*/kanban/issues/*/library/gate/*.json` を読むだけ。
- **記録を読む。** `gt-record` の行に、当てたあとの gate が1行ずつ（課題・PR・レベル・判定・理由の数・checks・レビュー）出る。`ok   gt-record` が見えれば動いた。
- **行き先を読む。** `gt-route` の行に、課題ごとの判定と今の `status` が出る。`approve` で `merged` が true なら課題は `done` か片付けの途中、`fix` なら `doing`、`needs_human` なら `review` のままオーナーの問いがある。`behind` なら `review` のままで、問いは無い。食い違えば、`kanban show <id>` と `log.jsonl` を読んで報告に書く。
- **行数の線を読む。** `gt-size` の行に、重ねた表の `size_human_lines`（無ければ「無し」）と、当てたあとの記録のうち線（無ければ 1,000 行）を超えたものの数が出る。`ok   gt-size` が見えれば動いた。パッケージの `gate.json` が線を持てば `FAIL gt-size` になる。線を超えた記録が無いか、当てたあとに `gate.local.json` を変えた commit があれば、`note gt-size` で未確認になる。
- **閉じた問いを読む。** `gt-answer` の行に、検証する間に dispatcher が閉じた問い（kanban の `log.jsonl` で `by` が `terminal:dispatcher` の `received`）が1件ずつ（問いの `from`・答えた端末・印・答え）出る。`ok   gt-answer` が見えれば動いた。閉じた問いが無ければ `note gt-answer` が出て、gt-answer は未確認になる（終了コードは変えない）。gate の記録が無い回は、`ok   gt-answer` が見えても終了コードは 3 のままなので、報告には gt-answer だけを動いたと書き、gt-record・gt-route は未確認と書く。
- **越えた問いを読む。** `gt-past` の行に、当てたあとに担当の submit が問いを越えて `review` に入った行の、越えた問いが1件ずつ（`review` にした端末・問いの `from`・問いの head・その行のあとの gate の head）出る。`ok   gt-past` が見えれば動いた。問いの head が「無し」の行は、gate が判定できずに出した問いを越えた。越えた行が無ければ `note gt-past` が出て、gt-past は未確認になる（終了コードは変えない）。gate がオーナーへ回したあと、Chief of Staff が rebase か直しを頼み、担当が `doing` に戻って打ち直したあとで打ち直せば読める。
- **判定できずに出した問いを閉じたかを読む。** `gt-headless` の行に、当てたあとに dispatcher が閉じた、gate が判定できずに出した問いが1件ずつ（kanban の履歴の、出た行・その前の最後の `review` の行・閉じた行の番号）出る。`ok   gt-headless` が見えれば動いた。閉じた問いが無ければ `note gt-headless` が出て、gt-headless は未確認になる（終了コードは変えない）。dispatcher がマージした課題の `andon issue finish` が閉じ直した問いも、同じ答えで並ぶ（finish を Chief of Staff が手で打った回は、答えた端末が Chief of Staff なので並ばない）。
- **PR 無しの課題を読む。** `gt-skip` の行に、当てたあとに PR 無しで `review` に入った、報告の課題か自分の commit の無い課題が1件ずつ（報告の課題か報告の commit・`review` にした端末・次の status の行・merge の記録の `decision`）出る。`ok   gt-skip` が見えれば動いた。該当する課題が無ければ `note gt-skip` が出て、gt-skip は未確認になる（終了コードは変えない）。検証の課題そのものが PR 無しで返るので、自分の課題が `review` に入ったあとに打ち直せば読める。
- **印を読む。** `drive.sh` は GitHub の印を読まない。`internal/gate/mark.go` を変えた差分では、記録の head ごとに `gh api repos/<owner>/<repo>/commits/<head>/statuses --jq '.[] | select(.context == "andon/gate") | [.created_at, .state, .description] | @tsv'` で印を読む。`approve` と `needs_human` は `success`（緑）、`fix` は `failure`（赤）、`behind` は `pending`（黄）で、説明文の見出しが判定に合えば動いた。
- **古い base を読む（`gt-stale-base`）。** `drive.sh` は読まない。当てた時刻より後の記録のうち、理由が「base が古い」で始まるものか `base_ahead` を持つものを `jq -r 'select(any(.reasons[]?; startswith("base が古い")) or has("base_ahead")) | [.id, .head, .at, .decision, (.reasons[0] // "")] | @tsv' projects/*/kanban/issues/*/library/gate/*.json` で読む。jq が 0 以外で終わったら、壊れた記録より後ろを読み落としているので未確認と書く。当てた時刻より後の記録が 1 つも出なければ動いた。出たら落ちたと書く。当てたあとに main で検査の置き場（`CheckPlaces` の glob）が変わらなかった回は、守りが試されていないので、記録が出なくても未確認と書く。
- **仕組みが働く repo の印を読む（`gt-reserve`）。** `drive.sh` は読まない。当てた時刻より後の記録を `jq -r 'select(.decision == "approve" or .decision == "needs_human" or .decision == "fix") | [.id, .head, .at, .decision, (.reserve_update // false), (.reasons[0] // "")] | @tsv' projects/*/kanban/issues/*/library/gate/*.json` で読み、repo の ruleset を `gh api repos/<owner>/<repo>/rules/branches/<既定の branch>` で読む。ruleset が base の最新と印の両方を求めていない repo で `reserve_update` が無く、両方を求める repo で `reserve_update` が `true` で、どちらでも理由に「base が古い」が無ければ動いた。当てたあとに記録が無ければ未確認と書く。ruleset を戻したあとの回し直しは、dispatcher の端末のログ（`hc read dispatcher`）に「<id> の gate の判定（approve）は、仕組みが働く repo として列で取り込みを待つが、repo が働かない repo に変わった（<理由>）。gate を回し直す」が課題ごとに 1 回出て、その課題の同じ head の記録が `reserve_update` を持たずに作り直されれば（`at` が戻した時刻より後）動いた。`needs_human` の課題か merge: person の課題にこの行が出たら落ちたと書く。戻した時刻に `reserve_update: true` で、merge: auto の approve の open の `review` の課題が無ければ、回し直しは未確認と書く。読めない巡は、dispatcher の端末のログに「<id> の仕組みが働く repo かを確かめられない（<読めない理由>。働かない repo に変わったと読まず、次に聞く巡で聞き直す。続けて <n> 回目）」が出る。その行の課題について、同じ巡に「gate を回し直す」の行が無く、同じ head の記録の `at` がその行の時刻より前のままなら動いた。この行が当てた時刻より後に 1 つも無ければ（GitHub が読めた回）、読めない巡は未確認と書く。続けて読めないときの知らせは、<n> が 10 の行（「続けて 10 回目」）で決める。<n> は merge の記録に残るので、dispatcher を途中で起動し直すと、ログは途中の <n> から始まる。1 から並んでいなくてよい。<n> が 10 の行が残っている課題について、Chief of Staff の端末の画面に「<id> gate: <判定>（仕組みが働く repo かを 10 回続けて読めない: <読めない理由>…」で始まり「。仕組みが働く repo かを続けて読めず、ruleset を戻したときの回し直しが止まっている」で終わる通知の行が 1 回だけ出て、<n> が 11 以上の行のあとに同じ通知の行が増えなければ、知らせは動いた。<n> が 10 の行が残っていない（10 に届いた課題が無い・その行の時刻がログの残っている範囲より前・古い andon で行に「続けて」が無い）か、Chief of Staff の画面がその時刻の行を残していなければ、知らせは未確認と書く。<n> が 10 の行があるのに通知の行が無ければ、落ちたと書く。ログが当てた時刻から残っているかは「予約と列を読む（`gt-queue`）」の形で確かめ、残っていない間は未確認と書く。
- **取り込みを引き継いだ記録を読む（`gt-carry`）。** `drive.sh` は読まない。当てた時刻より後の記録を `jq -r 'select(has("carried_from")) | [.id, .head, .at, .decision, .carried_from] | @tsv' projects/*/kanban/issues/*/library/gate/*.json` で読む。`carried_from` を持つ記録の理由に「report.json の commit が PR の head と違う」が無ければ動いた。取り込みの形の head を `fix` で返した回は、担当の画面（`hc read <address>`）に「直す前に git pull --ff-only で branch の先を受ける。」があることも読む。`carried_from` の記録が無ければ未確認と書く。
- **数えないレビューの名指しを読む（`gt-review-named`）。** `drive.sh` は読まない。gate の記録は dispatcher が書くので、検証する commit を当てた回の記録（`/opt/andon/applied.json`）の `switched_at`（dispatcher が切り替わった時刻）より後のものだけを読む。その回に `switched_at` が無ければ、gate の記録を読まずに未確認と書く。その間の記録のうち、理由に「はレビューに数えない」を含むものを `jq -r 'select(any(.reasons[]?; contains("はレビューに数えない"))) | [.id, .head, .at, (.reasons[] | select(contains("はレビューに数えない")) | capture("子課題 (?<ids>[^ ]+) は").ids)] | @tsv' projects/*/kanban/issues/*/library/gate/*.json` で読む。この jq が 0 以外で終わったら、壊れた記録より後ろの記録を黙って読み落としているので、出た行があっても全体を未確認と書く。`andon issue submit` の断りの文は gate の記録に残らないので、担当のセッションの記録から `grep -h 'はレビューに数えない' "$CLAUDE_CONFIG_DIR"/projects/*/*.jsonl | jq -r 'select(.timestamp >= "<当てた時刻>") | [.. | strings | select(contains("レビューが missing: 子課題")) | capture("子課題 (?<ids>[^ ]+) は").ids] | unique[]'` で引き、gate の記録の子課題と合わせる。grep が 2 以上か jq が 0 以外で終わったら、同じく全体を未確認と書く。子課題を「,」で割り、1つずつ `kanban show <子課題> --json | jq -er .issue.profile` で profile を引く。どれも `-review` で終われば動いた。`-review` で終わらない子課題が1つでもあれば落ちた。`kanban show` か jq が 0 以外で終わるか、profile が空なら、その子課題は未確認と書く（動いたと数えない）。当てた時刻より後に当たる記録が gate にもセッションにも無ければ未確認と書く。
- **道具を入れてから検査を回したかを読む（`gt-tools`）。** `drive.sh` は読まない。Chief of Staff に、セルの条件表（`gate.local.json`）が検査の command（`check`）を持つ repo で、試しの課題を `review` まで進めてもらう。試しの PR は、`mise.toml` にセルにまだ入っていない道具のバージョンを書き（`mise ls --installed <道具>` に出ないもの）、検査の command がその道具を使う形にする。道具がもう入っているセルでは、入れる手を通らなくても検査が通るので、通った記録を入れた証拠にできない。そのときは未確認と書く。積んだ課題（`stacked_on` を持つ課題）は、判定しない回が問いにならないので試しに使わない。gate が当たっていた間に書いた記録のうち、検査の command を回した（`checks` が空でない）その repo の記録を、head の commit の `mise.toml` と一緒に読む。`checks` が空の記録は、gate が検査の command を回さず `mise install` も打たないので数えない。

  ```
  bash -euo pipefail -s <検証する commit> <owner>/<repo> <<'SH'
  ws=${ANDON_WORKSPACE:-/workspace}
  # 当たっていた間: 検証する commit を続けて当てた最初の回から、次に当てた回まで（dispatcher が切り替わった時刻）。
  # 最初の回に switched_at が無ければ、前のパッケージの dispatcher が書いた記録と見分けられないので読まない（「-」で受ける）。次の回に無ければ当てた時刻まで読む
  w=$(jq -r --arg c "$1" '([{commit, applied_at, switched_at}] + (.previous // [])) as $a
    | first(range(0; $a | length) | select(($c | length) >= 7 and ($a[.].commit | startswith($c)))) as $i
    | def sw: .switched_at | if type == "string" and . != "" then . else null end;
      [($a[$i:] | until(length < 2 or .[1].commit != .[0].commit; .[1:]) | .[0] | sw // "-"),
       (if $i == 0 then "" else ($a[$i - 1] | sw // .applied_at // "") end)] | @tsv' "${ANDON_HOME:-/opt/andon}/applied.json") \
    || { echo '未確認: 当てた記録を読めない'; exit 3; }
  [ -n "$w" ] || { echo "未確認: $1 を当てた記録が無い（7 字に足りないか、古くて残っていない）"; exit 3; }
  IFS=$'\t' read -r d_at d_until <<<"$w"
  [ "$d_at" != - ] || { echo "未確認: $1 を当てた回の記録に switched_at が無い（dispatcher が切り替わった時刻が決まらない）"; exit 3; }
  [[ "$d_at" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}T ]] || { echo "未確認: $1 を当てた時刻を読めない"; exit 3; }
  echo "当たっていた間: $d_at から ${d_until:-今}まで"
  repo=github.com/$2
  if [ -n "${GHQ_ROOT:-}" ]; then root=$GHQ_ROOT; else root=$(ghq root) || { echo '未確認: ghq root を読めない'; exit 3; }; fi
  clone=$root/$repo
  git -C "$clone" rev-parse --git-dir >/dev/null 2>&1 || { echo "未確認: $repo の clone が $clone に無い"; exit 3; }
  shopt -s nullglob
  recs=("$ws"/projects/*/kanban/issues/*/library/gate/*.json)
  [ "${#recs[@]}" -gt 0 ] || { echo '未確認: gate の記録が 1 つも無い'; exit 3; }
  seen=0 good=0 bad=0 broken=0 nomise=0
  for f in "${recs[@]}"; do
    # input は空のファイルで落ちる（空の記録を黙って飛ばさない）
    r=$(jq -cn --arg t "$d_at" --arg u "$d_until" --arg p "https://$repo/pull/" 'input | if type == "object" and (.at | type) == "string" and (.checks | type) == "array" then
      select(.at >= $t and ($u == "" or .at < $u) and ((.pr // "") | tostring | startswith($p)) and (.checks | length) > 0) | {id, head, at, checks} else "broken" end' <"$f" 2>/dev/null) \
      || { echo "未確認: $f を読めない（空か壊れている）"; broken=$((broken + 1)); continue; }
    [ -n "$r" ] || continue
    [ "$r" != '"broken"' ] || { echo "未確認: $f は gate の記録の形でない"; broken=$((broken + 1)); continue; }
    head=$(jq -r .head <<<"$r")
    # clone に書かない（fetch しない）。head が無ければ、clone を取り直してから打ち直す
    git -C "$clone" cat-file -e "$head^{commit}" 2>/dev/null || { echo "未確認: $f の head $head が clone に無い（git -C $clone fetch origin のあと打ち直す）"; broken=$((broken + 1)); continue; }
    t=$(git -C "$clone" ls-tree "$head" -- mise.toml) || { echo "未確認: $head の木を読めない"; broken=$((broken + 1)); continue; }
    case ${t%% *} in
      '') nomise=$((nomise + 1)); continue ;;
      100644 | 100755) ;;
      *) echo "未確認: $head の mise.toml がふつうのファイルでない（${t%% *}。gate と数え方が食い違う）"; broken=$((broken + 1)); continue ;;
    esac
    seen=$((seen + 1))
    if jq -e 'all(.checks[]; .ok == true)' <<<"$r" >/dev/null; then
      good=$((good + 1)); jq -r '"通った: \(.id) \(.head) \(.at) 検査 \(.checks | length) 件"' <<<"$r"
    else
      bad=$((bad + 1)); jq -r '"落ちた: \(.id) \(.head) \(.at) \([.checks[] | select(.ok != true) | .cmd] | join(" / "))"' <<<"$r"
    fi
  done
  echo "検査の command を回した $repo の記録: head に mise.toml がある $seen 件（検査が全部通った $good 件・落ちた $bad 件）・mise.toml が無い $nomise 件・読めない $broken 件"
  [ "$good" -gt 0 ] && [ "$bad" = 0 ] && [ "$broken" = 0 ] || exit 3 # 通った記録が無いか、落ちた記録か読めない記録がある間は未確認
  SH
  ```

  検証する commit は依頼書の `当てた commit:` の行のまま、7 字以上の先頭で渡してよい。終了コード 0 で `通った:` の行が 1 行以上あり、その head の `mise.toml` がセルにまだ入っていなかったバージョンを書いていれば、`gt-tools` は動いた。終了コード 3 は、どの行が出ていても未確認と書く。`読めない` が 1 件以上なら、その記録の間は未確認と書く（読めない記録を 0 件と読まない）。head に `mise.toml` がある記録が 0 件なら、条件表が `check` を持たないか、試しの課題がまだ gate を通っていない。`落ちた:` の行は、記録が検査の出力を持たないので、道具が無いことで落ちたかを決められない。担当の報告か PR の checks で同じ command の落ち方を読めたときだけ、`command not found` なら FAIL と書く。記録の head は clone の中の commit から読むので、手元の checkout の古さに依らない。

  判定しない回は、続けて Chief of Staff に、`mise.toml` にありもしないバージョンを書いた試しの PR の課題を `review` に入れてもらい、Andon の repo の checkout で次を打つ。

  ```
  bash -euo pipefail -s <検証する commit> <試しの課題> <<'SH'
  # 照らす文が今の main の gate に在るか（手元の checkout でなく origin/main を名指して読む）
  git fetch -q origin || { echo '未確認: origin を取れない'; exit 3; }
  git grep -qF '検査の道具を入れられない（%s の mise install。判定しない）' origin/main -- internal/gate/gate.go \
    && git grep -qF 'const Manifest = "mise.toml"' origin/main -- internal/tools/tools.go \
    || { echo '未確認: 照らす文が今の main の gate に無い（手順の文が古い）'; exit 3; }
  d_at=$(jq -r --arg c "$1" '([{commit, applied_at, switched_at}] + (.previous // [])) as $a
    | first(range(0; $a | length) | select(($c | length) >= 7 and ($a[.].commit | startswith($c)))) as $i
    | $a[$i:] | until(length < 2 or .[1].commit != .[0].commit; .[1:]) | .[0] | .switched_at | if type == "string" and . != "" then . else "-" end' "${ANDON_HOME:-/opt/andon}/applied.json") \
    || { echo '未確認: 当てた記録を読めない'; exit 3; }
  [ "$d_at" != - ] || { echo "未確認: $1 を当てた回の記録に switched_at が無い（dispatcher が切り替わった時刻が決まらない）"; exit 3; }
  [[ "$d_at" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}T ]] || { echo "未確認: $1 を当てた時刻を読めない"; exit 3; }
  j=$(kanban show "$2" --json) || { echo "未確認: $2 を kanban から読めない"; exit 3; }
  jq -e '(.questions | type) == "array" and (.questionsBroken // "") == ""' <<<"$j" >/dev/null || { echo "未確認: $2 の問いを読めない"; exit 3; }
  jq -e '(.issue.stacked_on // "") == ""' <<<"$j" >/dev/null || { echo "未確認: $2 は積んだ課題（判定しない回が問いにならない）"; exit 3; }
  q=$(jq -r --arg t "$d_at" '.questions[] | select(.askedBy == "terminal:dispatcher" and (.asked // "") >= $t
    and ((.text // "") | contains("検査の道具を入れられない（mise.toml の mise install。判定しない）"))) | "\(.n) \(.asked) \(.status)"' <<<"$j")
  if [ -n "$q" ]; then printf '%s\n' "$q"; exit 0; fi
  # 問いが無い: gate が検査の command を回して判定していれば誤り。まだ回っていなければ未確認
  kr=$(kanban root) || { echo '未確認: kanban の置き場を読めない'; exit 3; }
  shopt -s nullglob
  for f in "$kr/kanban/issues/$2/library/gate"/*.json; do
    r=$(jq -rn --arg t "$d_at" 'input | (.at // "") >= $t and ((.checks // []) | length) > 0' <"$f" 2>/dev/null) || { echo "未確認: $f を読めない"; exit 3; }
    [ "$r" = false ] || { echo "FAIL: 道具を入れられないのに、gate が検査の command を回して判定した（$f）"; exit 1; }
  done
  echo "未確認: $2 に、道具を入れられずに判定しなかった gate の問いも、検査の command を回した記録も無い（gate がまだ回っていないか、上限で待っている）"
  exit 3
  SH
  ```

  問いの行が出て終了コード 0 なら、判定しない回は動いた。dispatcher の端末の画面（`hc read dispatcher`）の「<id> の gate が判定できない:」の行は、端末を起動し直すと消えるので証拠にせず、問いを証拠にする。試しの PR を作れなければ、判定しない回は未確認と書く。
- **積んだ課題の前の課題が終わる（`gt-restack`・`gt-settle-base`）。** 本物のセルで、Chief of Staff が積んだ課題を試しに起動し（`stacked_on` を持つ課題）、前の PR 待ちで `review` に置かれたところで、前の課題をマージする。dispatcher の端末のログ（`hc read dispatcher`）に「<id> の前の課題 <前の id> が done になった。前の PR 待ちの gate を回し直す」が 1 回出て、積んだ課題の `library/gate/<head>.json` が理由「前の課題 <前の id> が main に入った。andon issue restack で載せ替える」の `fix` で `restack: true` を持ち、担当の画面に載せ替えの直しが 1 回届けば `gt-restack` は動いた。前の課題をマージせずにやめた回は、記録が `behind` で理由の 1 行目が「前の課題 <前の id> がマージされずに終わった」、Chief of Staff に通知 `gate` が 1 回。積んだ PR を前の課題の branch へオーナーがマージした回は、課題が片付かず、Chief of Staff に通知 `merged` の `held` が「PR が既定の branch でない base」で始まれば `gt-settle-base` は動いた。
- **予約と列を読む（`gt-queue`）。** `drive.sh` は読まない。dispatcher のログはファイルに残らず、dispatcher の端末の画面にだけ出るので、`hc read dispatcher --lines 100000` で読む。行の頭は書いた時刻で、プロジェクトの行は kanban の `timezone` の、プロジェクトに付かない行は UTC の RFC 3339 で書くので、文字で比べず `date -d` で秒に直して比べる。dispatcher の端末は commit を当てるたびに起動し直し、画面に残るのは今の commit を当ててからの行だけになる。検証する commit が `/opt/andon/applied.json` の `commit` でなければ、その commit の間のログはもう無いので、ログの行の証拠は未確認と書く。画面の履歴には端末ごとに上限（10 MB）があり、超えると古い行から消える。消えたかは画面から分からないので、残っている最初の行の時刻で見る。dispatcher が当てたあと途中で起動し直したとき（`hc get dispatcher --json` の `created_ms` が当てた時刻より後に離れている）も、起動より前の行は無い。どちらも、当てた時刻から残っている最初の時刻までを未確認と書く。`switched_at` は前の dispatcher を止めた時刻で、新しい dispatcher はふつう数秒あとに起動するので、起動が当てた時刻の 10 秒より後なら途中で起動し直したと見る。履歴の最初の行が起動の 1 分より後なら、それより前の行が消えたと見る（上限を超えるほどの行を 1 分で書くことは無い）。次の形で、当てた時刻より後の行を絞り、読めない・欠けている間を未確認の行で出す（引数は検証する commit）:

  ```
  bash -euo pipefail -s <検証する commit> <<'SH'
  since=$(jq -r --arg c "$1" 'select(($c | length) >= 7 and (.commit | startswith($c))) | .switched_at | if type == "string" and . != "" then . else "-" end' /opt/andon/applied.json)
  [ -n "$since" ] || { echo '未確認: 検証する commit は今の commit でない（その間のログはもう無い）'; exit 3; }
  [ "$since" != - ] || { echo "未確認: $1 を当てた回の記録に switched_at が無い（dispatcher が切り替わった時刻が決まらない）"; exit 3; }
  s=$(date -d "$since" +%s)
  j=$(hc read dispatcher --json --lines 100000) || { echo '未確認: dispatcher の端末を読めない'; exit 3; }
  jq -e '.complete == true' <<<"$j" >/dev/null || { echo '未確認: dispatcher の画面の履歴を読み切れない'; exit 3; }
  born=$(hc get dispatcher --json | jq -er '.created_ms / 1000 | floor') || { echo '未確認: dispatcher の起動の時刻を読めない'; exit 3; }
  head=$(jq -r .text <<<"$j" | sed -n '/./{p;q}')
  avail=$born
  if [ -n "$head" ]; then
    first=$(date -d "${head%% *}" +%s 2>/dev/null) || { echo '未確認: 履歴の最初の行に時刻が無い'; exit 3; }
    if [ "$first" -gt $((born + 60)) ]; then avail=$first; fi
  fi
  if [ "$avail" -gt $((s + 10)) ]; then echo "未確認: $(date -d @"$s" -Iseconds) から $(date -d @"$avail" -Iseconds) まで（その間の行が履歴に無い）"; fi
  hits=$(jq -r .text <<<"$j" | grep -E '予約を外した|既定の branch を取り込ませた|必須の checks が落ちている|列で取り込みを待ち|列で取り込みからやり直す|をマージした' || true)
  n=0
  while IFS= read -r l; do
    t=$(date -d "${l%% *}" +%s 2>/dev/null) || continue
    if [ "$t" -ge "$s" ]; then printf '%s\n' "$l"; n=$((n + 1)); fi
  done <<<"$hits"
  echo "当てた時刻より後の行: $n 件"
  SH
  ```

  検証する commit は依頼書の `当てた commit:` の行のまま、7 字以上の先頭で渡してよい（`scripts/cell.sh` と同じに先頭で比べる）。検証する commit が今の commit でないか、7 字に足りないか、`applied.json` を読めなければ、`since` が空になり、行を出さずに理由を 1 行出して止まる（`date -d ""` は今日の 0 時を返して絞らなくなるので、空のまま進めない）。dispatcher の端末を読めないときと、履歴を読み切れないときも、行を出さずに「未確認:」の 1 行を出して終了コード 3 で止まる。終了コード 0 で「当てた時刻より後の行: 0 件」なら、読めたうえで当たる行が無い。「未確認: … から … まで」の行が出たら、その間の出来事は証拠にせず未確認と書く（その間に何も書かなかっただけのこともあるが、消えた行と見分けられない）。次に、予約のある課題の `projects/*/kanban/issues/*/library/reserved.json` を `jq -c .` で読む。取り込みを打った課題が列の順の一番前（`reserved.json` の `at` が一番早い）で、ほかの課題の `waiting` が `order` なら動いた。`merge: auto` の課題では、「列で取り込みを待ち」の行のあとに同じ課題の「既定の branch を取り込ませた」の行があり、そのあとに同じ課題の「の PR <URL> をマージした（<マージの commit>）」の行があって、その課題の gate の記録のうち `merged` が true のもの（`library/gate/<head>.json`）が `carried_from` を持てば、遅れた PR を取り込んでからマージした。閉じた PR の予約は外さない（GitHub が閉じたときに外す）ので、閉じた PR の課題に外した行が無いのは壊れではない。仕組みが働かない repo では「既定の branch を取り込ませた」の行が出ないのが正しい。そのときは、予約を外した行と `reserved.json` を証拠にし、取り込みの道は未確認と書く。働かない repo かは、その repo の ruleset を `gh api repos/<owner>/<repo>/rules/branches/<既定の branch>` で読んで決める（読めなければ、働くかを未確認と書き、`waiting` の有無を証拠にしない）。証拠にするのは、settle の記録（`~/.local/state/andon/dispatcher/<slug>.settle.json`）で、控えと同じ読みの `queue.behind` が真（dispatcher が compare で既定の branch より遅れていると読んだ）の課題の控えだけである。遅れていない PR は、予約から待つ上限（30 分）を過ぎると直す前の本体でも `waiting` が消えるので、証拠にしない。settle の記録が読めないか、その課題の `queue` が無ければ、その課題も証拠にしない。遅れている PR の `reserved.json` に `waiting` が無いか `conflict` なら動いた。`order`・`checks`・`main` があれば壊れている。ただし同じ時刻の dispatcher のログに「仕組みが働く repo かを確かめられない」か「ruleset が読めない」の行があれば、その読みでは待ちを今までどおり書くので、壊れていると読まない。遅れている PR の予約が無ければ、控えの道は未確認と書く。通知の止めは、settle の記録（`~/.local/state/andon/dispatcher/<slug>.settle.json`）の `queue.waiting` と、Chief of Staff に届いた通知 `gate` の `reasons` を突き合わせて読む。取り込みの形の head の差し戻しの 1 文（`gt-carry`）は、担当の端末を `hc read <address>` で読むか、gate の問いの JSON（`library/questions/<n>.json`）の `facts` を `jq` で読む。

## 既に見ている検査

- `tests/andon-gate.sh`（偽の gh で判定とレベルの全部の枝を見る）
- `tests/andon-dispatcher.sh`（gh の上限の待ち・打ち直し・取り込み・止め）
- `go test ./internal/issue/` の `TestGate*`（`gatemerge_test.go`。本物の kanban・git・gate と偽の gh・hc で、判定のあとの通知とマージ・判定のあとに head や予約キーや委譲が変わったとき・オーナーのマージ・checks の待ち・gate の落ち方の型）
- `go test ./internal/gate/`

## 落とし穴

- `gt-tools` は、道具がもう入っているセルでは入れる手を通らなくても ok になる。判定しない回は、道具を入れられない PR（`mise.toml` にありもしないバージョンを書いた試しの PR）でしか起きない。作れなければ、判定しない回は未確認と書く。判定しない回は今、オーナーの判断を求める gate の問いになる（次の見回りで打ち直されない）。

- `gt-queue` のうち、取り込み（`update-branch`）の行・予約の控えの `waiting`（`order`・`checks`・`main`）・遅れた approve の PR に `gh pr merge` を打たない行・断られたあとに列で取り込みからやり直す行・approve のまま 10 分の通知を列の待ちで止める間は、仕組みが働く repo（既定の branch の ruleset が base の最新と印 `andon/gate` の両方を求める repo）でだけ起きる。セルの andon の repo は 2026-12-08 から ruleset が base の最新を求めない（`docs/decisions/2026-12-08-adr-0068-main-ruleset-drops-strict.md`）ので、この repo の PR だけを見るセルでは、待っても起きない。仕組みが働くかは、検証に使う repo ごとに gate と同じ3つで決める（`internal/gate/ruleset.go` の `ReserveUpdate`）。ruleset は GitHub から、マージの方式はセルの条件表（`/workspace/gate.local.json` の `repos` の `merge`）から、次の台本で読む（引数は `<owner>/<repo>` と既定の branch）。

  ```
  bash -uo pipefail -s <owner>/<repo> <既定の branch> <<'SH'
  e=$(mktemp) || { echo "未確認（一時のファイルが作れない）"; exit 3; }
  b=$(gh api "repos/$1/rules/branches/$2?per_page=100" 2>"$e"); rc=$?
  w=$(sed -n 1p "$e"); rm -f "$e"
  [ "$rc" = 0 ] || { echo "未確認（ruleset が読めない: 終了コード $rc ${w}）"; exit 3; }
  r=$(jq -cs 'if length != 1 then "応答が JSON の値 1 つでない" else .[0] |
    if type != "array" then "規則が配列でない"
    elif length >= 100 then "規則が 100 件以上あり、読み切れない"
    elif any(.[]; type != "object" or ((.type // "") | type) != "string") then "規則の形が違う"
    else [.[] | select(.type == "required_status_checks") | .parameters] as $p
      | if any($p[]; type != "object" or (.strict_required_status_checks_policy | type) != "boolean" or (.required_status_checks | type) != "array"
          or any(.required_status_checks[]; (type != "object" and type != "null") or ((.context // "") | type) != "string"))
        then "required_status_checks の規則が読めない"
        else {strict: any($p[]; .strict_required_status_checks_policy), gate: any($p[].required_status_checks[]; .context == "andon/gate")} end end end' <<<"$b" 2>/dev/null) \
    || r='"JSON でない"'
  case $r in '"'*|'') echo "未確認（ruleset の${r:+$(jq -r . <<<"$r")}${r:-出力が空}）"; exit 3 ;; esac
  t=/workspace/gate.local.json
  if [ -e "$t" ]; then m=$(jq -r --arg k "github.com/$1" '.repos[$k].merge // ""' "$t") || { echo "未確認（$t が読めない）"; exit 3; }; else m=; fi
  case $m in '' | squash | merge | rebase) ;; *) echo "未確認（$t の merge が知らない値 $m）"; exit 3 ;; esac
  jq -r --arg m "$m" 'if .strict and .gate and $m != "rebase" then "働く" else "働かない（strict=\(.strict) gate=\(.gate) merge=\($m)）" end' <<<"$r"
  SH
  ```

  `働く` が出た repo だけが働く。base の最新（`strict`）と印 `andon/gate` の必須（`gate`）がどちらも `true` で、マージの方式が `rebase` でないことで、どれか1つでも欠ければ `働かない` と欠けたものが出る（base の最新を求めても印を必須にしない repo・マージの方式が `rebase` の repo も働かない）。台本は gate（`internal/gate/ruleset.go` の `ReadReserve`・`ParseRules`）と同じに、規則を `per_page=100` で 1 ページ読み、読めないときは働くとも働かないとも決めない。`gh api` が 0 以外で終わる（権限が無い・404・5xx・上限）・応答が JSON の配列でないか規則の形が違う・規則が 100 件以上ある（切れているかもしれない）・`required_status_checks` の規則の `parameters` に `strict_required_status_checks_policy`（真偽）と `required_status_checks`（配列）が無いときは、`未確認（<理由>）` の 1 行を出して終了コード 3 で終わる。そのときは設定のせいと読まず、ふつうの未確認として理由を書く。終了コードが 0・3 のどちらでもないか、出力が空のときも同じに未確認と書く。ruleset の読み方が gate と同じに決めることは、`tests/verify-andon.sh` の 8 が、この台本を偽の `gh` で打って見る。マージの方式は、gate と違い、作業ツリーの条件表をそのまま読む（gate は HEAD の、オーナーが書いた条件表をパッケージの条件表に重ねて読み、知らない値を誤りにする）。`merge` が `squash`・`merge`・`rebase` のどれでもなければ、台本が未確認を出す。条件表に commit していない書き換えがある（`git -C /workspace status --short gate.local.json` が何か出す）か、最後に変えた commit の author がオーナーでなければ、gate とは違う値を読んでいるので、働くかを未確認と書く。
  gate の記録の `reserve_update` が `false` か無いことは、働かない設定の証拠にしない（gate が誤って働かないと決めても同じ形になる）。`reserve_update` が `true` の記録があれば、働く repo がある証拠として出来事を読む。どの repo も働かない設定と読めたら、これらの出来事は未確認のまま残す。動いたとも壊れとも書かず、`evidence` に「仕組みが働く repo が無い（<repo> は <欠けたもの。base の最新・印 andon/gate の必須・rebase でないマージの方式のどれか>）」と設定を書いて、出来事が起きたのに読めなかった未確認と分ける。報告の `## Next` に試しの課題の頼みを毎回は書かず、仕組みが働く repo を用意するかは Chief of Staff が決める。予約を外す行と予約の控え（衝突しているときの `conflict`）は働かない repo でも起きるので、そこは読む。

- `gate` は `andon issue gate` を本物の課題に打つと、その課題の記録と GitHub の status を書く。検証の担当は打たない。読むだけにする。
- gate が回っても記録（`library/gate/<head>.json`）を書かない回がある。`report.json` に `pr` が無い回と、PR の branch が課題の `branch` と違う回で、gate は理由の `fix` を担当へ送るが、記録も PR の印も書かない。PR が無く、報告の課題（`deliverable: report`）か、報告の `commit` が既定の branch に入っている課題（検証・マージ後のレビューのように PR を出さない課題）には、gate を回さない（merge の記録 `<slug>.merge.json` にも残らない）。記録が無いことを、gate が回っていない証拠にしない。kanban の `log.jsonl`（`review` に入った行のあとの `doing` の行）、dispatcher のログ、担当の画面（`[gate]` の印の付いた fix）も読み、報告には「gate は回ったが記録が無い」と書き分ける。
- `gt-skip` の「担当が `doing` に戻した」は、gate の fix を受けた形のほかに、Chief of Staff が直しを頼んで担当が戻した場合にも出る。落ちたら担当の画面で、`[gate]` の印の付いた fix が届いていたかを読んで書き分ける。merge の記録は課題が片付くと消えるので、片付いた課題の `decision` は「無し」と出る。
- dispatcher が問いを閉じるのは2つの場合だけ。1つは、gate がオーナーへ回した PR の head が動いたとき（答えは「PR の head が動いた（前 → 今）」で始まる）。もう1つは、オーナーが手でマージしたとき（答えは「オーナーがマージした」で始まる）。どちらも起きなければ `gt-answer` は未確認になる。オーナーが先に答えていた問いは、dispatcher が受け取るだけで答えを上書きしないので、答えた端末はオーナーのまま。
- 同じ head の gate は記録を上書きする。`at` が当てた時刻より後でも、判定は最後の1回のもの。
- `needs_human` の多くは条件表どおりのレベル C（オーナーがマージ）で、壊れではない。`tier_reasons` を読んで書き分ける。
- 検証の途中で次の commit が当たっても、`drive.sh gate <検証する commit>` の2つ目の引数は検証の課題の commit のまま変えない。`/opt/andon/applied.json` の `previous` から、検証する commit の dispatcher が動いていた間（dispatcher が切り替わった時刻 `switched_at` から、次の commit で切り替わった時刻まで）の gate だけを読む。gate は dispatcher の中で回るので、次の commit を当ててから前の dispatcher が見回りを終えるまでの gate は、前の commit のコードの結果。
- 記録に検証する commit が無い（`previous` を持たない前のバージョンの記録か、古くて残っていない）と、`drive.sh` は終了コード 3 で終わる。そのときは `library/gate/*.json` の `at` を手で挟んで読み、読んだ command を `andon issue record` で撮る。下の端には、検証する commit の PR が GitHub でマージされた時刻（`gh api repos/<owner>/<repo>/commits/<検証する commit>/pulls --jq '.[0].merged_at'`）を使う。当てるのは main に入った commit なので、この時刻は当てた時刻より前になり、窓は少し広くなる。dispatcher の `<slug>.recorded.jsonl` の `merged` の行の `at` は使わない。dispatcher がマージに気づいた時刻で、オーナーが手でマージした PR では当てた時刻より後になることがあり、その間の記録を落とす。広がった分に入った記録は、報告に書き分ける。
