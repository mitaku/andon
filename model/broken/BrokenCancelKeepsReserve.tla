---- MODULE BrokenCancelKeepsReserve ----
\* 壊した見本（R24 で落ちるはず）: Chief of Staff が課題をやめる片付け（andon issue finish）が、PR の予約を外さない
\* （ADR-0068 決めたこと 11 の片付けの手を外した動き）。やめた課題の PR に予約が残り、だれかが開いたままの PR を GitHub がマージしうる。
EXTENDS IssueRules

BrokenCancels ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status \in {"doing", "review"} /\ pr # "merged" /\ ~cancel /\ ~q /\ gq = "none"
    /\ cancel' = TRUE
    /\ Finish
    /\ UNCHANGED <<pr, gate, fixSent, told, q, gq, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT ChiefOfStaffCancels BrokenCancels に替えた（予約を外さない片付け）
BrokenNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes \/ WorkerRebasesSamePatch
    \/ ReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ GateAsksHuman \/ GateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ WorkerTakesRebase \/ WorkerTakesFix \/ DispatcherMerges
    \/ HumanMergesDecided \/ HumanMergesEarly
    \/ SettleFinishes \/ BrokenCancels
    \/ HeadMovesAfterGate \/ PRClosesOrReopens \/ MergeSettingChanges
    \/ ChiefOfStaffHolds \/ ChiefOfStaffUnholds \/ DispatcherAlignsMark
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone
    \/ OtherPRMerges \/ OwnerReserves \/ DispatcherDropsReserve \/ DispatcherUpdates \/ OwnerRevertsRuleset
    \/ ReserveMergesDecided \/ WorkerReturnsAtOnce \/ ReserveMergesEarly \/ Done

\* 予約と遅れの動きを持ち、前の課題を持たない写し（ReserveSpec と同じ初めの状態。ADR-0068 決めたこと 18（言及））
BrokenInit == ReserveInit

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
