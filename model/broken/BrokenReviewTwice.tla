---- MODULE BrokenReviewTwice ----
\* 壊した見本（R7 で落ちるはず）: review-request が断るのは head を見るレビュアーが動いているときだけで、古い commit を見る
\* レビュアーが動いていても頼み直せる（ADR-0032 決めたこと 8 で直す前の動き）。CI が落ちて直した commit で頼み直すと
\* レビュアーが 2 人走り、古い commit のレビュアーが後に終わると、submit は stale で断り、review-request は「head のレビューは
\* もうある」で断る。直すことが無ければ push もしないので、取り消しのほかにマージへ進む道が無い。
EXTENDS IssueRules

BrokenReviewerStarts ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status = "doing" /\ worker = "live" /\ pr = "open"
    /\ "head" \notin reviewing /\ ~headSeen
    /\ reviewing' = reviewing \cup {"head"}
    /\ UNCHANGED <<status, worker, wt, pr, ci, result, headSeen, dirty, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT ReviewerStarts BrokenReviewerStarts に替えた（古い commit を見るレビュアーが動いていても頼み直せる）
\* OMIT WorkerRebasesSamePatch 並べると、頼まれていない衝突の無い rebase で詰まりを抜けられ、R7 で落ちなくなる（R25 で落ちる）。この見本が見るのは頼み直しの守りで、その rebase は見本の外
\* OMIT WorkerTakesRebase 衝突の無い rebase（WorkerRebasesSamePatch）を並べないので、rebase を頼まれて doing に戻ると push する手が無く、見本が壊したものと別の理由で R7 に落ちる
BrokenNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes
    \/ BrokenReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ GateAsksHuman \/ GateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ WorkerTakesFix \/ DispatcherMerges
    \/ HumanMergesDecided \/ HumanMergesEarly
    \/ SettleFinishes \/ ChiefOfStaffCancels
    \/ HeadMovesAfterGate \/ PRClosesOrReopens \/ MergeSettingChanges
    \/ ChiefOfStaffHolds \/ ChiefOfStaffUnholds \/ DispatcherAlignsMark
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone
    \/ OtherPRMerges \/ OwnerReserves \/ DispatcherDropsReserve \/ DispatcherUpdates \/ OwnerRevertsRuleset
    \/ ReserveMergesDecided \/ WorkerReturnsAtOnce \/ ReserveMergesEarly \/ Done

\* 前の課題の無い課題だけを見る（積んだ課題の動きは、この見本が壊したものに関わらない。状態の図を積む前の大きさに保つ。ADR-0067 決めたこと 16（言及））
BrokenInit == Init /\ prev = "none"

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
