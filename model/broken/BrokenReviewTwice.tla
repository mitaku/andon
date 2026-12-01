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

\* rebase を頼まれて doing に戻る行動（WorkerTakesRebase）は並べない。この見本は衝突の無い rebase（WorkerRebasesSamePatch）を並べて
\* いないので、doing に戻ると push する手が無く、見本が壊したものと別の理由で R7 に落ちるため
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
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone \/ Done

\* 前の課題の無い課題だけを見る（積んだ課題の動きは、この見本が壊したものに関わらない。状態の図を積む前の大きさに保つ。ADR-0067 決めたこと 16）
BrokenInit == Init /\ prev = "none"

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
