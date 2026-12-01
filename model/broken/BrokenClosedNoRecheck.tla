---- MODULE BrokenClosedNoRecheck ----
\* 壊した見本（R7 で落ちるはず）: andon issue settle が、閉じた PR を聞き直さない（internal/issue/settle.go settleOne が
\* CLOSED と分かったあと GitHub に聞かなくなる動き）。オーナーが PR を開き直しても、ラインは閉じたままと見るので、
\* やめるか先回りのマージのほかにマージへ進む道が無い。
EXTENDS IssueRules

BrokenPRCloses ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status \in {"doing", "review"}
    /\ pr = "open" /\ pr' = "closed"
    /\ UNCHANGED <<status, worker, wt, reviewVars, gate, fixSent, told, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* rebase を頼まれて doing に戻る行動（WorkerTakesRebase）は並べない。この見本は衝突の無い rebase（WorkerRebasesSamePatch）を並べて
\* いないので、doing に戻ると push する手が無く、見本が壊したものと別の理由で R7 に落ちるため
BrokenNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes
    \/ ReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ GateAsksHuman \/ GateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ WorkerTakesFix \/ DispatcherMerges
    \/ HumanMergesDecided \/ HumanMergesEarly
    \/ SettleFinishes \/ ChiefOfStaffCancels
    \/ HeadMovesAfterGate \/ BrokenPRCloses \/ MergeSettingChanges
    \/ ChiefOfStaffHolds \/ ChiefOfStaffUnholds \/ DispatcherAlignsMark
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone \/ Done

\* 前の課題の無い課題だけを見る（積んだ課題の動きは、この見本が壊したものに関わらない。状態の図を積む前の大きさに保つ。ADR-0067 決めたこと 16）
BrokenInit == Init /\ prev = "none"

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
