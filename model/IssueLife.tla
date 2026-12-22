---- MODULE IssueLife ----
\* 課題 1 つの一生（kanban に入ってから片付くまで）と、それに関わる役の動き（行動）。規則は IssueRules.tla に分けてある。
\* 行動ごとに、写したコードの場所を書く（repo からの相対パスと関数）。課題の一生の動きを変えたら、同じ PR でここを直す。
\* 課題は 1 つ・PR は 1 つ・レビューの回は区別しない。commit は「いまの head」と「それより古いもの」の 2 つに分けて見る。
\* 省いたものは README.md の「モデルが省いたもの」。

VARIABLES
    status,     \* kanban の status: todo・doing・review・done
    worker,     \* 担当の端末: none（まだ起こしていない）・live・gone（落ちた・片付けで消した）
    wt,         \* 担当の worktree: none・here・removed（finish が消した）
    pr,         \* PR: none・open・closed（マージせずに閉じた。開き直されうる）・merged
    reviewing,  \* 動いているレビュアーが見ている commit の集まり: "head"（いまの head）・"old"（head より古い commit）
    ci,         \* いまの head の CI（GitHub の checks）: none（PR がまだ無い）・running・failed・passed
    result,     \* 照合が読むレビュー（結果を出したレビュアーのうち回の番号が最後のもの。internal/ledger/ledger.go reviewers）:
                \* none・old（head より古い commit を見た。stale）・clean（head を見て Must fix 以上が無い）・mustfix（head を見て Must fix 以上がある）
    headSeen,   \* いまの head を見たレビューの結果がある（どれが最後かに関わらず。review-request はこれがあると断る）
    dirty,      \* 担当に直すことがある（head のレビューの Must fix・gate の fix で届いた直し）。CI が落ちたことは ci で表す
    gate,       \* いまの review の行に対する gate の答え: none・approve・fix・human
    fixSent,    \* gate の fix が担当の端末に届いた（hc send が通った）
    told,       \* いまの gate の答えが Chief of Staff に届いた（<news> か問い）
    q,          \* 担当の問いが受け取られていない（kanban received の前）
    gq,         \* gate の問い（from: gate）が受け取られていない: none・head（いまの head について出た）・old（前の head について出た。
                \* 問いの事実のgate の記録の行から head を読む。internal/gate/gate.go QuestionHead）。オーナーの答えは受け取りにならない
                \* （受け取るのは dispatcher だけ。internal/issue/merge.go closeQuestion）ので、答えたかどうかは見ない。
                \* doing の課題には残らない（作業中へ戻る歩みで閉じる。ADR-0083 決めたこと 10）
    cancel,     \* オーナーがやめると決め、Chief of Staff の finish が通った
    mergeAuto,  \* issue.yaml の merge: auto で、委譲の範囲内。Chief of Staff とオーナーが変えうる（MergeSettingChanges）
    moved,      \* gate が approve か needs_human を決めたあとに、PR の head が動いた（決めた head はもういまの head でない）
    autoMerged, \* dispatcher が自分でマージした（オーナーのマージでない。規則 R8 が見る）
    \* ---- ペインから判断の問いに答える口（ADR-0042 決めたこと 17〜19） ----
    ans,        \* いまの問いの答えを書いたのは: none（まだ open）・cos（Chief of Staff が会話で受けて kanban answer）・pane（オーナーがペインから andon waiting answer）
    news,       \* ペインの答えの通知 answered: none・pending（dispatcher が積んだ）・read（Chief of Staff が読んだ）
    sent,       \* 答えが担当の端末に届いた（Chief of Staff の hc send が通った）
    twice,      \* いまの問いに答えが 2 度書かれた（規則 R10 が見る）
    \* ---- gate の印と止め（ADR-0056 決めたこと 3・5・7〜10・17） ----
    mark,       \* いまの head の印 andon/gate: none（書かれていない）・ok（success）・red（failure）・held（pending。問いで止めている）
    hold,       \* Chief of Staff がこの課題の PR を止めている（issue.yaml の予約キー hold。andon issue hold が書き、andon issue unhold が消す）
    required,   \* repo の ruleset が andon/gate を必須にしている（オーナーが設定する。途中で変わらない）
    rel,        \* gate がいまの head を approve か needs_human と判定した（マージを渡した）
    badMerge,   \* 渡していない head か、止めている間にマージされた（規則 R12 が見る）
    \* ---- 前の課題の PR の branch の上で起動する（Stacked PR。ADR-0067 決めたこと 16） ----
    base,       \* この課題の branch が載っている所: main（既定の branch）・prev（前の課題の PR の branch。PR は draft で、向き先は前の課題の branch）
    prev,       \* 前の課題（after で待つ相手）の PR: none（前の課題が無い）・waiting（オーナーのマージ待ち）・merged（main に入った）・gone（マージされずに終わった）
    prevTold,   \* 前の課題がマージされずに終わったことを、Chief of Staff に知らせたか（gate の回し直しと通知 gate。ADR-0067 決めたこと 14）
    \* ---- 予約と取り込み（ADR-0068 決めたこと 18） ----
    works,      \* 仕組みが働く repo（ruleset が base の最新と印 andon/gate の両方を求め、マージの方式が rebase でない。オーナーが設定する。
                \* 働く repo から働かない repo へは、オーナーが ruleset を戻すと途中で変わる〈OwnerRevertsRuleset〉。逆向きの変化は入れていない）
    behind,     \* PR が既定の branch より遅れている（ほかの PR が main に入った。仕組みが働く repo では GitHub がマージを断る）
    resv,       \* オーナーのマージの予約（GitHub の auto-merge）: none・seen（gate が通した head〈緑の印〉を見て入れた）・other（そうでない）
    updated,    \* いまの head は、gate が通した head に main を取り込んだだけで、gate がまだ判定し直していない
    resvMerged, \* 予約で GitHub がマージした（規則 R23 が見る）
    lost        \* いまの gate の approve（dispatcher が自分でマージする。told が偽）は仕組みが働く repo として決めたもので、そのあとオーナーが ruleset を戻した。
                \* dispatcher が gate を回し直すまで真（internal/issue/merge.go guardLost。規則 R26 が見る。needs_human は回し直さない。ADR-0086 決めたこと 3）

vars == <<status, worker, wt, pr, reviewing, ci, result, headSeen, dirty, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, ans, news, sent, twice, mark, hold, required, rel, badMerge, base, prev, prevTold, works, behind, resv, updated, resvMerged, lost>>
stackVars == <<base, prev, prevTold>>
qVars == <<ans, news, sent, twice>>
\* commit とレビューの変数（担当の push・CI・レビュアーが動かす）
reviewVars == <<reviewing, ci, result, headSeen, dirty>>
\* 予約と取り込みの変数（ADR-0068 決めたこと 18）
resVars == <<works, behind, resv, updated, resvMerged, lost>>

\* 初めの状態。prevs は前の課題の PR の初めの値の集まり、worksSet は仕組みが働く repo かの初めの値の集まり。
\* model/check はモデルを 3 つの写しで調べる（ADR-0068 決めたこと 18 の細部）: 積んだ課題の動きを持ち、予約と取り込みの動きを持たない写し（Spec。
\* 遅れは前の課題を持たない課題だけ）と、予約と遅れの動きを持ち、前の課題を持たない課題だけの写し（ReserveSpec）と、積んだ課題だけで
\* 載せ替えたあとの遅れを持つ写し（StackedSpec。ADR-0086 決めたこと 3）。どれも同じ規則で調べる
InitWith(prevs, worksSet) ==
    /\ status = "todo" /\ worker = "none" /\ wt = "none" /\ pr = "none"
    /\ reviewing = {} /\ ci = "none" /\ result = "none" /\ headSeen = FALSE /\ dirty = FALSE
    /\ gate = "none" /\ fixSent = FALSE /\ told = FALSE
    /\ q = FALSE /\ gq = "none" /\ cancel = FALSE /\ mergeAuto \in BOOLEAN
    /\ moved = FALSE /\ autoMerged = FALSE
    /\ ans = "none" /\ news = "none" /\ sent = FALSE /\ twice = FALSE
    /\ mark = "none" /\ hold = FALSE /\ required \in BOOLEAN /\ rel = FALSE /\ badMerge = FALSE
    /\ base = "main" /\ prev \in prevs /\ prevTold = FALSE
    /\ works \in worksSet /\ (works => required)
    /\ behind = FALSE /\ resv = "none" /\ updated = FALSE /\ resvMerged = FALSE /\ lost = FALSE

Init == InitWith({"none", "waiting"}, {FALSE})
ReserveInit == InitWith({"none"}, BOOLEAN)

\* head が取り込み（DispatcherUpdates）でなく新しくなると、それまでの予約は、gate が通した head を見て入れたものでなくなる
Other(r) == IF r = "none" THEN "none" ELSE "other"
\* gate が初めて通す head に緑の印を書くとき、見て入れたのでない予約を外す（internal/gate。ADR-0068 決めたこと 10）
KeepSeen(r) == IF r = "seen" THEN "seen" ELSE "none"

\* gate の問いの移り（internal/issue/merge.go closeStaleGateQuestions・internal/issue/settle.go closeDoingGateQuestions）:
\*   head が新しくなる（push・載せ直し・判定のあとの push）と、いまの head について出た gate の問いは前の head の問いになる。
\*   gate が今の head で決めると（wait と判定できないときを除く）、merge が前の head の問いを閉じる。gate の判定が無い状態
\*   （新しい review の行）から決めたときは、前の行で出た今の head の問いも閉じる（各行動に書く）。それ以外で今の head の問いは閉じない
GqAfterPush == IF gq = "head" THEN "old" ELSE gq
GqAfterDecide == IF gq = "old" THEN "none" ELSE gq

\* andon issue finish（internal/issue/finish.go finish）: 何かを消す前に closable で受け取られていない問いを確かめ、
\* あれば何もしない（片付けは全部か無し）。無ければ端末を消し（removeTerminals）、worktree を消し、最後に kanban done。
\* 呼び手が ~q と gate の問い（gq）を確かめてから使う。
Finish ==
    /\ ~q
    /\ worker' = IF worker = "none" THEN "none" ELSE "gone"
    /\ wt' = IF wt = "none" THEN "none" ELSE "removed"
    /\ status' = "done"
    /\ reviewing' = {}
    /\ UNCHANGED <<ci, result, headSeen, dirty, qVars>>

\* andon issue start（internal/issue/start.go start。transition.go が todo と queued の課題だけを通す）: worktree と branch を作り、担当の端末を起こす。
\* queued はモデルに無いので、積める queued の課題の起動（前の課題が gate を通って review にいる間）は prev = "waiting" の枝として写す
ChiefOfStaffStarts ==
    /\ UNCHANGED resVars
    /\ status = "todo"
    /\ status' = "doing" /\ worker' = "live" /\ wt' = "here"
    /\ base' = (IF prev = "waiting" THEN "prev" ELSE "main")
    /\ UNCHANGED <<prev, prevTold>>
    /\ UNCHANGED <<pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* andon issue ask（internal/issue/issue.go ask。doing の担当が打つ）
WorkerAsks ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status = "doing" /\ worker = "live" /\ ~q
    /\ q' = TRUE /\ ans' = "none" /\ news' = "none" /\ sent' = FALSE /\ twice' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, gq, cancel, mergeAuto, moved, autoMerged>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* オーナーが Chief of Staff との会話で答え、Chief of Staff が kanban answer を打つ（cmd/kanban/questions.go cmdAnswer。moveQuestion が open の問いだけを通す）
ChiefOfStaffAnswers ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ q /\ ans = "none" /\ status # "done"
    /\ ans' = "cos" /\ twice' = (twice \/ ans # "none")
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, news, sent>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* オーナーがペインで選択肢を選ぶ（internal/waiting/answer.go Answer → kanban answer。開いている問いだけを通す。端末の外から打つ）
OwnerAnswersInPane ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ q /\ ans = "none" /\ status # "done"
    /\ ans' = "pane" /\ twice' = (twice \/ ans # "none")
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, news, sent>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* dispatcher が log.jsonl の answered の行（書き手が端末でない）を見て、通知 answered を積む（internal/dispatcher/pickup.go logRow・answered）
DispatcherNotifiesAnswer ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ q /\ ans = "pane" /\ news = "none"
    /\ news' = "pending"
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, ans, sent, twice>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* Chief of Staff が答えを担当へ hc send する（package/skills/chief-of-staff/playbooks/watch.md）。自分で書いた答えはすぐ、ペインの答えは通知を読んでから。端末が無ければ送れない
ChiefOfStaffRelays ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ q /\ ~sent /\ worker = "live"
    /\ (ans = "cos" \/ (ans = "pane" /\ news = "pending"))
    /\ sent' = TRUE
    /\ news' = IF ans = "pane" THEN "read" ELSE news
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, ans, twice>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* 担当が答えを受け取る（cmd/kanban/questions.go cmdReceived）。届いた答えは担当の会話の記録に残るので、端末が死んで起き直しても届いたままとする
AnswerReceived ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ q /\ sent /\ worker = "live" /\ status # "done"
    /\ q' = FALSE /\ ans' = "none" /\ news' = "none" /\ sent' = FALSE /\ twice' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, gq, cancel, mergeAuto, moved, autoMerged>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* gh pr create と andon issue report --pr（internal/issue/issue.go report）。PR を出すと head の CI が走り出す
WorkerOpensPR ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status = "doing" /\ worker = "live" /\ pr = "none"
    /\ ~(base = "prev" /\ prev # "waiting")
    /\ pr' = "open" /\ ci' = "running"
    /\ UNCHANGED <<status, worker, wt, reviewing, result, headSeen, dirty, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* GitHub の CI が head で終わった（gate が PR の head の checks を読む。internal/gate/decide.go GitHubChecks）
CIFinishes ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ ci = "running"
    /\ ci' \in {"passed", "failed"}
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, result, headSeen, dirty, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* 担当が直して commit し、push した（worker skill §3・§4）。直すことがあるとき（CI が落ちた・Must fix・gate の直し）だけ。
\* head が新しくなるので、動いているレビュアーは古い commit を見ていることになり、照合が読むレビューも古くなる。CI は走り直す
WorkerPushes ==
    /\ UNCHANGED <<works, behind, resvMerged, lost>> /\ updated' = FALSE /\ resv' = Other(resv)
    /\ UNCHANGED stackVars
    /\ mark' = "none" /\ rel' = FALSE
    /\ status = "doing" /\ worker = "live" /\ pr = "open"
    /\ (dirty \/ ci = "failed")
    /\ ci' = "running" /\ dirty' = FALSE /\ headSeen' = FALSE
    /\ reviewing' = IF reviewing = {} THEN {} ELSE {"old"}
    /\ result' = IF result = "none" THEN "none" ELSE "old"
    /\ UNCHANGED <<status, worker, wt, pr, gate, fixSent, told, q, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = GqAfterPush

\* 担当が PR の branch を衝突の無い rebase で既定の branch の先へ載せ直し、push した（worker skill §7。Chief of Staff に rebase を頼まれた）。
\* head は新しくなるが PR の差分（行番号のほか）は変わらないので、照合はそれまでのレビューを新しい head に引き継ぐ
\* （internal/ledger/review.go CheckReview・SamePatch）。動いているレビュアーの結果も、返れば引き継ぐ。review-request は
\* 引き継いだレビューがあると断る（internal/issue/issue.go rounds）。走り直すのは CI だけ。
\* 衝突を解いて差分が変わった rebase は WorkerPushes と同じ（レビューは古くなる）。担当に直すことがあるときに限らない
WorkerRebasesSamePatch ==
    /\ UNCHANGED <<works, resvMerged, lost>> /\ behind' = FALSE /\ updated' = FALSE /\ resv' = Other(resv)
    /\ UNCHANGED stackVars
    /\ mark' = "none" /\ rel' = FALSE
    /\ status = "doing" /\ worker = "live" /\ pr = "open"
    /\ ci' = "running"
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, result, headSeen, dirty, gate, fixSent, told, q, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = GqAfterPush

\* andon issue review-request（internal/issue/issue.go reviewRequest）→ dispatcher がレビュアーを起こす（internal/dispatcher/loop.go reviewRequest）。
\* review-request は CI を読まない（PR を出したらすぐ頼める）。断るのは internal/issue/issue.go rounds の 2 つ:
\*   その課題のレビュアーが動いている間（見ている commit に関わらず。ADR-0032 決めたこと 8）・head のレビューの結果がもうある
ReviewerStarts ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status = "doing" /\ worker = "live" /\ pr = "open"
    /\ reviewing = {} /\ ~headSeen
    /\ reviewing' = {"head"}
    /\ UNCHANGED <<status, worker, wt, pr, ci, result, headSeen, dirty, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* レビュアーが findings.json を書いて返した。見た commit が head なら結果を読み、古い commit なら result を old にする（照合は stale）。
\* コードの照合は、返した順でなく回の番号が最後のレビュアーを読む（internal/ledger/ledger.go reviewers・review.go CheckReview）。
\* レビュアーは 1 人ずつ（ReviewerStarts の守り）なので、いま返したものがいつも最後の回で、2 つの読み方は同じになる。
\* 2 人が並ぶ壊した見本（BrokenReviewTwice）でだけ違う。古い回が後に返るとモデルは old にするが、今のコードは後の回を読む
ReviewerReturns ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ \E c \in reviewing :
        /\ reviewing' = reviewing \ {c}
        /\ IF c = "head"
           THEN /\ result' \in {"clean", "mustfix"}
                /\ headSeen' = TRUE
                /\ dirty' = (dirty \/ result' = "mustfix")
           ELSE /\ result' = "old"
                /\ UNCHANGED <<headSeen, dirty, qVars>>
    /\ UNCHANGED <<status, worker, wt, pr, ci, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* andon issue submit（internal/issue/issue.go ready）: unreceived で受け取られていない問いがあれば断り、doing のまま残す。
\* gate の問い（from: gate）は head に依らず数えない（staleGateQuestions。ADR-0083 決めたこと 7）。doing の課題の gate の問いは、作業中へ戻る
\* 歩み（WorkerTakesRebase・WorkerTakesFix）で閉じているので、ここでは gq を守りに入れない。dispatcher が閉じる前に戻る形は WorkerReturnsAtOnce。
\* 照合が head のレビューを読めなければ（CheckReview が current でない）断る。CI は読まない（gate が待つ）
\* 受け入れ条件の行が指す記録が証拠にならなくても断る（contract.CheckRuns。担当が撮り直して打ち直すので、モデルでは歩まないだけ）
\* 課題の予約キー acceptance が名指す受け入れ条件の行が報告に無くても断る（checkAcceptanceRows。担当が行を足して打ち直すので、モデルでは歩まないだけ）
WorkerReady ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status = "doing" /\ worker = "live" /\ pr = "open" /\ ~q
    /\ ~(base = "prev" /\ prev # "waiting")
    /\ result \in {"clean", "mustfix"}
    /\ status' = "review" /\ gate' = "none" /\ fixSent' = FALSE /\ told' = FALSE
    /\ UNCHANGED <<worker, wt, pr, reviewVars, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* セルが起き直した・端末が落ちた（hc の端末が無くなる）
WorkerTerminalDies ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ worker = "live" /\ status \in {"doing", "review"}
    /\ worker' = "gone"
    /\ UNCHANGED <<status, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* dispatcher の見回り（internal/dispatcher/pickup.go watch。doing の課題だけを見る）: 担当の端末が Gone なら
\* andon issue resume（internal/dispatcher/resume.go resumeGone → internal/issue/resume.go resume。worktree が無ければ branch から戻す）
DispatcherResumes ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status = "doing" /\ worker = "gone"
    /\ worker' = "live" /\ wt' = "here"
    /\ UNCHANGED <<status, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* gate が決めたことを捨てて、今の head で回し直す（GateSaysFix・GateAsksHuman・GateApproves の始まりの 1 つ）。PR が OPEN のときだけ:
\*   - approve か needs_human を決めたあとに head が動いた。前の head の gate の問いを閉じて回し直す（internal/issue/merge.go
\*     mergeOne → headMoved）。report.json の commit が前の head のままなので、回し直した gate は fix を返す
\*     （docs/dispatcher.md の「回し直す」の行）。dispatcher が自分でマージする approve なら、マージの直前の読み直し（approve の ChecksStill）
\*   - dispatcher が自分でマージする approve（told が偽）で、マージの直前に読み直すと任されていない（approve の stillAuthorized）か、
\*     gh pr merge が base の動きで通らなかった（approve の RetryMerge）。base はモデルに無いので、この approve はいつでも回し直せるとする。
\*     ただし仕組みが働く repo で決めた遅れた PR の approve（behind /\ (works \/ lost)。lost は ruleset を戻す前に働く repo で決めた印）は
\*     除く。approve は gh pr merge を打たずに列に置き（approve の approveQueued）、決めたことを残すので、そのあとは取り込み（updated）か
\*     head の動き（moved）か ruleset を戻したこと（lost）でしか回し直さない。働かない repo で決めた approve は、遅れていても
\*     gh pr merge を打つ（GitHub が遅れを断らない）
\*   - 仕組みが働く repo として決めた、dispatcher が自分でマージする approve（gate の記録の reserve_update。told が偽）のあとに、
\*     オーナーが ruleset を戻して働かない repo になった
\*     （lost。OwnerRevertsRuleset）。dispatcher が PR の head を聞く巡で ruleset を読み直し、gate の問いを全部閉じて、同じ head で回し直す
\*     （internal/issue/merge.go mergeOne → guardLost。ADR-0068 決めたこと 5）。働かない repo では取り込みが打たれないので、列で待つ approve は
\*     回し直さないと動かない。オーナーのマージを待つ判定（needs_human と merge: person の approve）は回し直さない（gate は古い base を
\*     差し戻しの理由にしないので、同じ判定を出し直すだけになる。ADR-0086 決めたこと 3）
\* コードでは、読み直しが通らない巡は決めたことを書かずに終わり（regate）、次の巡で gate が決め直す。モデルはその 2 歩を 1 歩にまとめた
Regate ==
    /\ pr = "open"
    /\ gate \in {"approve", "human", "behind"}
    /\ \/ moved
       \/ updated
       \/ (gate = "approve" /\ ~told /\ ~(behind /\ (works \/ lost)))
       \/ (gate = "behind" /\ prev = "merged")
       \/ lost

\* gate が fix（internal/issue/merge.go mergeOne → sendFix）: 理由を担当へ hc send。送れなければ通知 `gate` に unsent を、
\* 担当（agent）がいなければ no_agent を書き、dispatcher が Chief of Staff に届ける（internal/dispatcher/route.go RouteOf。送れた fix は記録だけ）。
\* 理由（internal/gate/decide.go Decide）は CI の失敗・レビューの stale や Must fix・受け入れ条件など。直しは担当に直すことを渡すが、
\* 照合が古いレビューを読んでいる（stale）ときは、stale だけが理由のこともあり、直すことがあるとは限らない。
\* PR が閉じていれば fix（internal/gate/decide.go Decide の「PR が open でない」）。回し直しは Regate
\* PR の無い review（pr = "none"）はモデルに無い（WorkerReady が PR を求める）。コードでは、PR を出さない repo の課題（報告の課題〈deliverable: report〉か、
\* 報告の commit が既定の branch に入っている課題）に gate を回さず fix も送らない（internal/issue/merge.go mergeOne。ADR-0066 決めたこと 7（言及））。PR の無い課題はモデルの外（ADR-0025 やらないこと 5）
GateSaysFix ==
    /\ UNCHANGED <<works, behind, resv, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ UNCHANGED stackVars
    /\ ~hold /\ mark' = "red" /\ rel' = FALSE
    /\ status = "review"
    /\ ((gate = "none" /\ pr \in {"open", "closed"}) \/ Regate)
    /\ gate' = "fix" /\ fixSent' = (worker = "live") /\ told' = (worker # "live" \/ (gate = "none" /\ told))
    /\ dirty' = (dirty \/ result # "old")
    /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, ci, result, headSeen, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = IF gate = "none" \/ ((updated \/ lost) /\ gq = "head") THEN "none" ELSE GqAfterDecide

\* gate が needs_human（internal/issue/merge.go mergeOne → askGate）: 前の head の gate の問いと前の review の行の問いを閉じてから、
\* いまの head の問い（from: gate）を出す。通知 asked が届く。
\* gate が判定できずに出す問い（GateFailedQuestion。事実にgate の記録の行が無く、どの head の問いか読めない）は写していない。
\* コードでは submit がこの問いを数えずに通し、settle が doing の課題の問いを閉じ、merge が前の review の行の問いを閉じる
\* （README.md の「モデルが省いたもの」。ADR-0083 決めたこと 4・7・8）
GateAsksHuman ==
    /\ UNCHANGED <<works, behind, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ resv' = IF updated THEN resv ELSE KeepSeen(resv)
    /\ UNCHANGED stackVars
    /\ ~hold /\ mark' = "ok" /\ rel' = TRUE
    /\ status = "review" /\ pr = "open"
    /\ (gate = "none" \/ Regate)
    /\ base = "main"
    /\ gate' = "human" /\ told' = TRUE /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, fixSent, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = "head"

\* gate が approve（internal/issue/merge.go mergeOne）。merge: person なら通知 `gate` が届き、オーナーのマージを待つ（route.go RouteOf）。
\* approve は head の checks が通り、照合が head のレビューを読めて Must fix 以上が無いときだけ（internal/gate/decide.go Decide。
\* checks が走っている間は wait で何も変えない）
GateApproves ==
    /\ UNCHANGED <<works, behind, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ resv' = IF updated THEN resv ELSE KeepSeen(resv)
    /\ UNCHANGED stackVars
    /\ ~hold /\ mark' = "ok" /\ rel' = TRUE
    /\ status = "review" /\ pr = "open"
    /\ (gate = "none" \/ Regate)
    /\ ci = "passed" /\ result = "clean"
    /\ base = "main"
    /\ gate' = "approve" /\ told' = ~mergeAuto /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, fixSent, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = IF gate = "none" \/ ((updated \/ lost) /\ gq = "head") THEN "none" ELSE GqAfterDecide

\* オーナーが needs_human の問いに「担当に直させる」と答え、Chief of Staff が担当へ送った。答えても問いは受け取られず（gq は動かない）、
\* 担当が直して push したあとの gate が閉じる
ChiefOfStaffSendsBack ==
    /\ UNCHANGED <<works, behind, resv, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ UNCHANGED stackVars
    /\ status = "review" /\ gate = "human" /\ worker = "live"
    /\ gate' = "fix" /\ fixSent' = TRUE /\ dirty' = TRUE /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, ci, result, headSeen, told, q, gq, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* gate の fix が担当に届かなかった（端末が無い・送ったあとに落ちた）とき、Chief of Staff が担当を起動し直して直しを送る
\* （chief-of-staff の playbooks/watch.md の gate: fix の行: kanban set status=doing → andon issue resume → hc send）。
\* 担当はそのあと kanban start を打つ（WorkerTakesFix）。kanban set で一時 doing にする段（issue.yaml の移り方の外）はまとめた
ChiefOfStaffRevives ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status = "review" /\ gate = "fix" /\ worker # "live"
    /\ worker' = "live" /\ wt' = "here" /\ fixSent' = TRUE
    /\ UNCHANGED <<status, pr, reviewVars, gate, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* gate が needs_human を決めたあと、Chief of Staff が担当へ rebase か直しを頼み（package/skills/chief-of-staff/playbooks/gate.md の 3。
\* ほかの課題のマージで前提が変わったとき）、担当が kanban start で doing に戻る（cmd/kanban/main.go cmdStart。worker skill §7）。
\* gate の問いは、dispatcher が次の GitHub の読み（1 分に 1 回）で閉じる（internal/issue/settle.go settleOne。ADR-0083 決めたこと 4・10）。
\* 閉じる歩みを別の行動にすると状態が検査器の上限を超えるので、作業中へ戻る歩みにまとめる（gq を none にする）。
\* dispatcher が閉じる前に review へ戻る形は WorkerReturnsAtOnce。頼む段と kanban start の段はまとめた
WorkerTakesRebase ==
    /\ UNCHANGED <<works, behind, resv, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ UNCHANGED stackVars
    /\ status = "review" /\ gate = "human" /\ worker = "live"
    /\ status' = "doing" /\ gate' = "none" /\ fixSent' = FALSE /\ told' = FALSE /\ moved' = FALSE
    /\ UNCHANGED <<worker, wt, pr, reviewVars, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ gq' = "none"
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* 担当が直しを受け、kanban start で doing に戻る（cmd/kanban/main.go cmdStart）。残った gate の問いは、WorkerTakesRebase と同じに
\* dispatcher が閉じる歩みをまとめて閉じる（ADR-0083 決めたこと 10）
WorkerTakesFix ==
    /\ UNCHANGED <<works, behind, resv, resvMerged, lost>> /\ updated' = FALSE
    /\ UNCHANGED stackVars
    /\ status = "review" /\ gate = "fix" /\ fixSent /\ worker = "live"
    /\ status' = "doing" /\ gate' = "none" /\ fixSent' = FALSE /\ told' = FALSE
    /\ UNCHANGED <<worker, wt, pr, reviewVars, q, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ gq' = "none"
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* approve ＋ merge: auto（internal/issue/merge.go approve → finishHoldingIssueLock）: gate が approve を決めたときに merge: auto で委譲の
\* 範囲内だった（mergeOne の res.Auto。通知 `gate` はオーナーのマージ待ちにならないので told が偽）。gate の問いが残っていても finish が断る
\* （approve を決めたときに前の head の問いは閉じ、いまの head の問いは needs_human のあとにしか出ないので、届く状態では残っていない）。マージの直前に、課題の Settings と
\* 委譲（stillAuthorized）、PR の head と checks（ChecksStill）を読み直し、head が動かず、まだ任されているときだけマージする
\* （通らなければ Regate）。マージしたら同じプロセスで finish。finish が断ったら問い（from: gate）を出し、PR はマージしたまま残る
DispatcherMerges ==
    /\ UNCHANGED resVars /\ ~(works /\ behind)
    \* 取り込んだ head は、gate が判定し直してからマージする（ADR-0068 決めたこと 9。取り込みで動いた head を merge の headMoved が拾って回し直す）。
    \* 仕組みが働く repo は印を必須にし（works => required）、取り込みで印が外れるので、印の条件だけでも R8 は成り立つ。コードの順をそのまま写す
    /\ ~updated
    \* 遅れた PR で列に置いた approve は、ruleset を戻したあとも、gate が回し直すまでマージしない（列に置いた approve は gh pr merge を
    \* 打たずに決めたことを残し、次にマージを打つのは回し直した gate の巡。internal/issue/merge.go approve・guardLost）
    /\ ~(lost /\ behind)
    /\ UNCHANGED stackVars
    /\ status = "review" /\ gate = "approve" /\ ~told /\ pr = "open"
    /\ ~moved /\ mergeAuto /\ base = "main"
    /\ ~hold /\ (required => mark = "ok")
    /\ badMerge' = (badMerge \/ hold)
    /\ pr' = "merged" /\ autoMerged' = TRUE
    /\ IF q \/ gq # "none"
       THEN /\ told' = TRUE
            /\ UNCHANGED <<status, worker, wt, reviewVars, qVars>>
       ELSE /\ Finish
            /\ UNCHANGED told
    /\ UNCHANGED <<gate, fixSent, q, gq, cancel, mergeAuto, moved, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel>>

\* オーナーが GitHub で PR をマージした。gate が決めたあと（approve で merge: person・needs_human の問いにオーナーが答えた）と、
\* gate を待たずに先にマージした（doing のうち・gate が決める前・fix のあと）の 2 つに分ける。どちらも同じ動きで、
\* 分けるのは規則 R7（IssueRules.tla）が先回りのマージを「マージまで行ける」の道に数えないため
HumanMergesDecided ==
    /\ UNCHANGED resVars /\ ~(works /\ behind)
    /\ UNCHANGED stackVars
    /\ pr = "open" /\ status = "review" /\ gate \in {"approve", "human"}
    /\ base = "main"
    /\ (required => mark = "ok")
    /\ badMerge' = (badMerge \/ ~rel \/ hold)
    /\ pr' = "merged"
    /\ UNCHANGED <<status, worker, wt, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel>>

HumanMergesEarly ==
    /\ UNCHANGED resVars /\ ~(works /\ behind)
    /\ UNCHANGED stackVars
    /\ pr = "open" /\ status \in {"doing", "review"} /\ ~(status = "review" /\ gate \in {"approve", "human"})
    /\ base = "main"
    /\ (required => mark = "ok")
    /\ badMerge' = (badMerge \/ ~rel \/ hold)
    /\ pr' = "merged"
    /\ UNCHANGED <<status, worker, wt, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel>>

\* andon issue settle（internal/issue/settle.go settleOne → closeAndFinish）: review か doing の課題の PR が MERGED で、
\* gate の外の問いが無ければ、gate の問いを「オーナーがマージした」と閉じてから finish。gate の外の問いがあれば片付けずに通知 merged（held）。dispatcher がマージした PR は
\* DispatcherMerges が同じ歩みで片付けるので、ここには来ない（settle は mergedByGate で何もしない）
SettleFinishes ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status \in {"doing", "review"} /\ pr = "merged" /\ ~q
    /\ Finish
    /\ UNCHANGED <<pr, gate, fixSent, told, q, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>
    /\ gq' = "none"

\* オーナーの go で Chief of Staff が andon issue finish（やめる。internal/issue/finish.go finish）。問いがあれば（gate の問いも）finish が断るので何も変わらない
ChiefOfStaffCancels ==
    /\ UNCHANGED <<works, behind, updated, resvMerged, lost>> /\ resv' = "none"
    /\ UNCHANGED stackVars
    /\ status \in {"doing", "review"} /\ pr # "merged" /\ ~cancel /\ ~q /\ gq = "none"
    /\ cancel' = TRUE
    /\ Finish
    /\ UNCHANGED <<pr, gate, fixSent, told, q, gq, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* 判定のあとに PR の head が動く: gate が approve か needs_human を決めたあと、review のうちに担当かオーナーが PR の branch に push した
\* （docs/dispatcher.md の「回し直す」の行）。PR が閉じている間の push も入れる。開き直すと、gate は判定した head と違う head を
\* 読む（headMoved と approve の ChecksStill はどちらも PR の今の head を読む）。head が新しくなるので、CI は走り直し、レビューは
\* 古くなる（WorkerPushes と同じ）。gate は PR が開いてから Regate で回し直す
HeadMovesAfterGate ==
    /\ UNCHANGED <<works, behind, resvMerged, lost>> /\ updated' = FALSE /\ resv' = Other(resv)
    /\ UNCHANGED stackVars
    /\ mark' = "none" /\ rel' = FALSE
    /\ status = "review" /\ gate \in {"approve", "human", "behind"} /\ pr \in {"open", "closed"}
    /\ moved' = TRUE
    /\ ci' = "running" /\ headSeen' = FALSE
    /\ reviewing' = IF reviewing = {} THEN {} ELSE {"old"}
    /\ result' = IF result = "none" THEN "none" ELSE "old"
    /\ UNCHANGED <<status, worker, wt, pr, dirty, gate, fixSent, told, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = GqAfterPush

\* PR が閉じて開き直される: オーナーが GitHub で PR をマージせずに閉じた・閉じた PR を開き直した。andon issue settle が PR を
\* 1 分に 1 回聞き直して知る（internal/issue/settle.go settleOne。CLOSED は開き直されうるので、MERGED になるまで聞き続ける）。
\* 閉じても片付けない（通知 closed。やめるかは Chief of Staff とオーナーが決める。ChiefOfStaffCancels）
PRClosesOrReopens ==
    /\ UNCHANGED <<works, behind, updated, resvMerged, lost>> /\ resv' = IF pr = "open" THEN "none" ELSE resv  \* 閉じると GitHub が予約を外す
    /\ UNCHANGED stackVars
    /\ status \in {"doing", "review"}
    /\ \/ pr = "open" /\ pr' = "closed"
       \/ pr = "closed" /\ pr' = "open"
    /\ UNCHANGED <<status, worker, wt, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* merge の設定と委譲が変わる: Chief of Staff が issue.yaml の merge を書き換えた・オーナーが委譲の merge を変えた
\* （gate は信じる書き手と委譲の範囲を読む。internal/issue/merge.go autoMerge・Authorized）。オーナーが課題を名指しした
\* merge の委譲（andon delegation grant merge … --issues）を足す・取り消す・期限が切れるのも、その課題にとって同じ出来事で、
\* 行動は足さない（ADR-0041 決めたこと 6（言及）・8（言及）。gate を回し直すきっかけにもしない）。マージしたあとの変更は
\* マージに効かないので入れない
MergeSettingChanges ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status # "done" /\ pr # "merged"
    /\ mergeAuto' = ~mergeAuto
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* Chief of Staff が止める（andon issue hold。internal/issue/hold.go）。課題の鍵と gate の鍵の中で hold を書き、いまの head の緑の印を黄で
\* 上書きしてから返る。gate が approve か needs_human を決めたあとなら、dispatcher はその判定を捨てる（gate の問いを閉じ、外れたら gate から
\* 回し直す。internal/issue/merge.go holdDecision）。判定を捨てるのは次の巡だが、その間のマージは直前の読み直し（Authorized）が止めを見て断るので、
\* モデルでは同じ歩みにまとめる
ChiefOfStaffHolds ==
    /\ UNCHANGED <<works, behind, resv, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ UNCHANGED stackVars
    /\ status \in {"doing", "review"} /\ pr \in {"open", "closed"} /\ ~hold
    /\ hold' = TRUE
    /\ mark' = IF mark = "ok" THEN "held" ELSE mark
    /\ gate' = IF status = "review" /\ gate \in {"approve", "human", "behind"} THEN "none" ELSE gate
    /\ told' = IF status = "review" /\ gate \in {"approve", "human", "behind"} THEN FALSE ELSE told
    /\ moved' = IF status = "review" /\ gate \in {"approve", "human", "behind"} THEN FALSE ELSE moved
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, ci, result, headSeen, dirty, fixSent, q, cancel, mergeAuto, autoMerged, ans, news, sent, twice, required, rel, badMerge>>
    /\ gq' = IF status = "review" /\ gate \in {"approve", "human", "behind"} THEN "none" ELSE gq

\* Chief of Staff が止めを外す（andon issue unhold）。印は書かない。review なら、次の巡で gate が回り直して印を書く
ChiefOfStaffUnholds ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ hold /\ status # "done"
    /\ hold' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, ci, result, headSeen, dirty, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, ans, news, sent, twice, mark, required, rel, badMerge>>

\* dispatcher が 1 分に 1 回 PR を読むとき、印を揃える（andon issue settle の alignMark。internal/issue/settle.go。課題の鍵の中で）:
\*   止めているのに緑が残っている（hold を kanban set で直に書いた）→ 黄。ADR-0056 決めたこと 8
\*   doing に戻った課題の head に緑が残っている → 赤（作った側が直しています）。いまの head を渡したことを取り消す。ADR-0056 決めたこと 3・5
\* 前のバージョンが書いたオーナー待ちの赤を緑に直すのと、Chief Engineer の文書の PR の緑は、課題 1 つの一生の外なので入れない
DispatcherAlignsMark ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ pr = "open" /\ mark = "ok"
    /\ \/ status \in {"doing", "review"} /\ hold /\ mark' = "held" /\ UNCHANGED rel
       \/ status = "doing" /\ ~hold /\ mark' = "red" /\ rel' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, ci, result, headSeen, dirty, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, ans, news, sent, twice, hold, required, badMerge>>

\* gate が「前の PR 待ち」（internal/gate/decide.go Decide、internal/issue/merge.go mergeOne の behind。ADR-0067 決めたこと 8）: 積んだ PR（base が前の課題の branch）で、担当へ返す理由が無く、
\* 前の課題がまだ main に入っていない。積んでいる間、gate はオーナーへ回さない（オーナーへ回す理由は、載せ替えたあとの gate が出す）。
\* 印は黄（pending）。問いは出さない。枠では動いている課題に数えない。前の課題がマージされずに終わったあとも、この判定で置く
\* （Chief of Staff がオーナーに聞く。ChiefOfStaffContinuesWithoutPrev）
GateSaysBehind ==
    /\ UNCHANGED resVars
    /\ ~hold /\ mark' = "held" /\ rel' = FALSE
    /\ status = "review" /\ pr = "open"
    /\ (gate = "none" \/ Regate)
    /\ base = "prev" /\ prev \in {"waiting", "gone"}
    /\ ci \in {"passed", "none"} /\ result \in {"clean", "mustfix"}
    /\ gate' = "behind" /\ told' = FALSE /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, fixSent, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge, stackVars>>
    /\ gq' = IF gate = "none" THEN "none" ELSE GqAfterDecide

\* 担当が載せ替える（andon issue restack。ADR-0067 決めたこと 13）: 前の PR が main に入った（か、終わって Chief of Staff に続けると言われた）あと、
\* 自分の commit だけを既定の branch の先へ載せ直し、PR の向き先を既定の branch にして draft を外す。
\* 衝突が無ければレビューは引き継がれ（WorkerRebasesSamePatch と同じ）、衝突を解いて差分が変われば古くなる（WorkerPushes と同じ）
WorkerRestacks ==
    /\ UNCHANGED <<works, resvMerged, lost>> /\ behind' = FALSE /\ updated' = FALSE /\ resv' = Other(resv)
    /\ status = "doing" /\ worker = "live" /\ pr \in {"none", "open"}
    /\ base = "prev" /\ prev \in {"merged", "gone"}
    /\ base' = "main" /\ UNCHANGED <<prev, prevTold>>
    /\ mark' = "none" /\ rel' = FALSE
    /\ ci' = IF pr = "open" THEN "running" ELSE ci
    /\ \/ UNCHANGED <<reviewing, result, headSeen, dirty>>
       \/ /\ pr = "open"
          /\ dirty' = FALSE /\ headSeen' = FALSE
          /\ reviewing' = IF reviewing = {} THEN {} ELSE {"old"}
          /\ result' = IF result = "none" THEN "none" ELSE "old"
    /\ UNCHANGED <<status, worker, wt, pr, gate, fixSent, told, q, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = GqAfterPush

\* 前の課題の PR が main に入った（オーナーのマージか dispatcher のマージ。この課題の外の出来事）
PrevMerges ==
    /\ UNCHANGED resVars
    /\ prev = "waiting" /\ status # "done"
    /\ prev' = "merged"
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge, base, prevTold>>

\* 前の課題がマージされずに終わった（オーナーが PR を閉じ、Chief of Staff がやめた）
PrevEnds ==
    /\ UNCHANGED resVars
    /\ prev = "waiting" /\ status # "done"
    /\ prev' = "gone"
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge, base, prevTold>>

\* 前の課題がマージされずに終わり、オーナーが「前の課題の変更なしで続ける」と答えた（ADR-0067 決めたこと 14。Chief of Staff が担当へ hc send。
\* 担当の端末が無ければ、Chief of Staff が起動し直してから送る。ChiefOfStaffRevives）
ChiefOfStaffContinuesWithoutPrev ==
    /\ UNCHANGED resVars
    /\ status = "review" /\ gate = "behind" /\ base = "prev" /\ prev = "gone" /\ prevTold
    /\ gate' = "fix" /\ fixSent' = (worker = "live") /\ told' = (worker # "live")
    /\ dirty' = TRUE /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, ci, result, headSeen, q, gq, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge, stackVars>>

\* 前の課題がマージされずに終わったことを、dispatcher が Chief of Staff に知らせる（ADR-0067 決めたこと 14。前の PR 待ちの課題の gate を回し直し、
\* 理由を替えて記録して、通知 gate を届ける。判定は behind のまま）
GateTellsPrevGone ==
    /\ UNCHANGED resVars
    /\ status = "review" /\ gate = "behind" /\ base = "prev" /\ prev = "gone" /\ ~prevTold
    /\ prevTold' = TRUE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge, base, prev>>

\* ---- 予約と取り込み（ADR-0068 決めたこと 18）。既定の branch に載った PR が review にいる間だけ数える ----
\* 衝突・列の中のほかの PR と main の検査が落ちている間の待ち・Chief Engineer の文書の PR・gate が予約を読んでから緑を書くまでの間・
\* base の最新だけを求めて印を必須にしていない repo は写していない（決めたこと 18 の細部。README.md の「モデルが省いたもの」）

\* ほかの PR が main に入って、PR が遅れる（この課題の外の出来事）。仕組みが働かない repo でも起きる（ADR-0086 決めたこと 3）。
\* 働かない repo では、GitHub は遅れた PR も断らずにマージし、gate は遅れを差し戻しの理由にしない。
\* 積んだ課題（prev # "none"）が載せ替えて main を向いた（base = "main"）あとの遅れは、Spec の写しに入れると状態の図が検査器の
\* 扱える大きさを超えるので、3 つ目の写し（StackedSpec）の OtherPRMergesStacked で見る
OtherPRLags ==
    /\ ~behind /\ status = "review" /\ pr = "open" /\ base = "main"
    /\ behind' = TRUE
    /\ UNCHANGED <<works, resv, updated, resvMerged, lost>>
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge, stackVars>>
OtherPRMerges == (works \/ prev = "none") /\ OtherPRLags
OtherPRMergesStacked == ~works /\ prev # "none" /\ OtherPRLags

\* オーナーが GitHub でマージを予約する（auto-merge を有効にする）。緑の印の付いた head（gate が approve か needs_human と判定し、止めていない）か、
\* gate が通した head の取り込みを見て入れた予約と、そうでない予約に分ける。取り込みの head は、gate が判定し直すまで印が無いが、
\* オーナーは通した差分と問いを見たうえで予約している（決めたこと 10 の理由。gate はこの予約を外さない）
OwnerReserves ==
    /\ works /\ resv = "none" /\ status = "review" /\ pr = "open"
    /\ resv' = IF mark = "ok" \/ updated THEN "seen" ELSE "other"
    /\ UNCHANGED <<works, behind, updated, resvMerged, lost>>
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge, stackVars>>

\* dispatcher が PR を読むたびに、生きていてはいけない予約を外す（doing に戻った課題・止めている課題・gate が差し戻した課題。決めたこと 11）
DispatcherDropsReserve ==
    /\ resv # "none" /\ pr = "open"
    /\ (status # "review" \/ hold \/ gate = "fix")
    /\ resv' = "none"
    /\ UNCHANGED <<works, behind, updated, resvMerged, lost>>
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge, stackVars>>

\* dispatcher が、予約のある遅れた PR か、dispatcher が自分でマージする approve（merge: auto・委譲の範囲内で told が偽）の遅れた PR で、
\* gate が通した head に、GitHub の API で main を取り込ませる（決めたこと 2・6・9。internal/issue/reserve.go guardQueue。自分でマージする
\* approve は internal/issue/merge.go approve が gh pr merge を打たずに列に置く）。新しい head は取り込みの形なので、報告とレビューと
\* gate の問いを引き継ぎ（決めたこと 8。internal/gate/carry.go CarryChain）、CI は走り直し、印は付いていない。
\* gate は回し直して判定し直す（Regate の updated）
DispatcherUpdates ==
    /\ works /\ behind /\ status = "review" /\ pr = "open" /\ base = "main"
    /\ (resv # "none" \/ (gate = "approve" /\ ~told /\ mergeAuto))
    /\ gate \in {"approve", "human"} /\ rel /\ ~hold /\ ~moved /\ ~updated
    /\ behind' = FALSE /\ updated' = TRUE
    /\ ci' = "running" /\ mark' = "none" /\ rel' = FALSE
    /\ UNCHANGED <<works, resv, resvMerged, lost>>
    /\ UNCHANGED <<status, worker, wt, pr, reviewing, result, headSeen, dirty, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge, stackVars>>

\* GitHub が予約どおりにマージする（必須の checks が通り、遅れておらず、ruleset が印を必須にしていれば緑の印がある）。
\* gate が決めたあと（Decided）と、決める前（Early）の 2 つに分ける（R25 が決める前のマージを「マージまで行ける」の道に数えない）
ReserveMerges ==
    /\ pr = "open" /\ resv # "none" /\ status \in {"doing", "review"} /\ base = "main"
    /\ ~(works /\ behind) /\ ci = "passed" /\ (required => mark = "ok")
    /\ pr' = "merged" /\ resvMerged' = TRUE
    /\ badMerge' = (badMerge \/ ~rel \/ hold)
    /\ UNCHANGED <<works, behind, resv, updated, lost>>
    /\ UNCHANGED <<status, worker, wt, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, stackVars>>
ReserveMergesDecided == ReserveMerges /\ status = "review" /\ gate \in {"approve", "human"}
ReserveMergesEarly == ReserveMerges /\ ~(status = "review" /\ gate \in {"approve", "human"})

\* オーナーが repo の ruleset を戻し、仕組みが働かない repo になる（base の最新か印 andon/gate の必須を外す・マージの方式を rebase にする。
\* ADR-0068 決めたこと 5）。repo の設定なので、課題のどの段でも起きる。それまでの gate の判定はどれも仕組みが働く repo として決めたので
\* （gate の記録の reserve_update。internal/gate/gate.go）、review で dispatcher が自分でマージする approve（told が偽）を決めたままなら、
\* その判定は回し直す対象になる（lost。dispatcher の Regate。internal/issue/merge.go guardLost）。オーナーのマージを待つ判定
\* （needs_human と merge: person の approve）は回し直さない（ADR-0086 決めたこと 3）。dispatcher が ruleset を読むのは PR の head を聞くのと同じ 1 分に 1 回だが、
\* モデルは読むまでの間を、回し直しが起きうる状態（lost）として 1 歩にまとめた。その間のオーナーのマージと予約のマージは、
\* GitHub が遅れを断らなくなるので起きうる。
\* 写さないもの: 印の必須も外す戻し方（required は途中で変えない。状態の数を検査器が扱える大きさに収めるため）と、
\* 働かない repo が働く repo に変わる動き（その後の判定は今の守りで決めるので、回し直す対象が無い）。
\* 遅れ（behind）と予約と取り込みの形（updated）は残す。戻したあとは GitHub が遅れを断らないので、マージの行動は遅れを ~(works /\ behind) で見る。
\* 遅れた PR で列に置いた approve（merge: auto）は、働かない repo では取り込みも打たれず（internal/issue/reserve.go updateFront）、この回し直しでしか動かない。
\* 写さないもの（ほかに）: 既定の branch か ruleset が読めない（権限・404・形が違う）巡は、コードは働かない repo に変わったと読まず、
\* 回し直さずに次の巡で聞き直す（gate.RepoReserve の Read。internal/issue/merge.go RulesetLost）。読めない巡は何も変えないので写さない
OwnerRevertsRuleset ==
    /\ works /\ status # "done"
    /\ works' = FALSE
    /\ lost' = (status = "review" /\ gate = "approve" /\ ~told)
    /\ UNCHANGED <<behind, resv, updated, resvMerged>>
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge, stackVars>>

\* 担当が作業中に戻し、dispatcher が gate の問いを閉じるより先に andon issue submit で review へ戻る（ADR-0083 決めたこと 7・10）。
\* kanban start と submit の 2 歩を 1 歩にまとめる。submit は gate の問いを数えないので、問いは残ったまま新しい review の行に入る。
\* 残った問いは、gate がこの行で決めたときに閉じる（GateSaysFix・GateApproves・GateSaysBehind は前の行の問いを閉じ、GateAsksHuman は
\* 閉じてから出し直す。internal/issue/merge.go closeStaleGateQuestions。ADR-0083 決めたこと 8）。印も、dispatcher が赤に揃える前なので動かない
WorkerReturnsAtOnce ==
    /\ UNCHANGED <<works, behind, resv, resvMerged>> /\ updated' = FALSE
    /\ lost' = IF gate = "human" THEN FALSE ELSE lost
    /\ UNCHANGED stackVars
    /\ status = "review" /\ (gate = "human" \/ (gate = "fix" /\ fixSent)) /\ worker = "live" /\ pr = "open" /\ ~q
    /\ ~(base = "prev" /\ prev # "waiting")
    /\ result \in {"clean", "mustfix"}
    /\ gate' = "none" /\ fixSent' = FALSE /\ told' = FALSE
    /\ moved' = IF gate = "human" THEN FALSE ELSE moved
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, q, gq, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

Done ==
    /\ status = "done"
    /\ UNCHANGED vars

Next ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes \/ WorkerRebasesSamePatch
    \/ ReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ GateAsksHuman \/ GateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ WorkerTakesRebase \/ WorkerTakesFix \/ DispatcherMerges
    \/ HumanMergesDecided \/ HumanMergesEarly
    \/ SettleFinishes \/ ChiefOfStaffCancels
    \/ HeadMovesAfterGate \/ PRClosesOrReopens \/ MergeSettingChanges
    \/ ChiefOfStaffHolds \/ ChiefOfStaffUnholds \/ DispatcherAlignsMark
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone
    \/ OtherPRMerges \/ OwnerReserves \/ DispatcherDropsReserve \/ DispatcherUpdates \/ OwnerRevertsRuleset
    \/ ReserveMergesDecided \/ WorkerReturnsAtOnce \/ ReserveMergesEarly \/ Done

Spec == Init /\ [][Next]_vars
ReserveSpec == ReserveInit /\ [][Next]_vars

\* 3 つ目の写し: 積んだ課題だけで、載せ替えて main を向いたあとの遅れ（OtherPRMergesStacked）を起こす（ADR-0086 決めたこと 3）。
\* 状態の図を検査器の扱える大きさに収めるため、止める（ChiefOfStaffHolds・ChiefOfStaffUnholds）とやめる（ChiefOfStaffCancels）は起こさない。
\* 止めとやめるは Spec の写しが積んだ課題で見る
StackedInit == InitWith({"waiting"}, {FALSE})
StackedNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes \/ WorkerRebasesSamePatch
    \/ ReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ GateAsksHuman \/ GateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ WorkerTakesRebase \/ WorkerTakesFix \/ DispatcherMerges
    \/ HumanMergesDecided \/ HumanMergesEarly
    \/ SettleFinishes
    \/ HeadMovesAfterGate \/ PRClosesOrReopens \/ MergeSettingChanges
    \/ DispatcherAlignsMark
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone
    \/ OtherPRMerges \/ OtherPRMergesStacked \/ OwnerReserves \/ DispatcherDropsReserve \/ DispatcherUpdates \/ OwnerRevertsRuleset
    \/ ReserveMergesDecided \/ WorkerReturnsAtOnce \/ ReserveMergesEarly \/ Done
StackedSpec == StackedInit /\ [][StackedNext]_vars

====
