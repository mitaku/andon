---- MODULE BrokenGateKeepsReserve ----
\* 壊した見本（R23 で落ちるはず）: gate が初めて通す head に緑の印を書くとき、前からの予約（緑の印の無い head で入れた予約）を外さない
\* （ADR-0068 決めたこと 10 の手を外した動き）。オーナーが gate の判定の前に予約すると、gate が通した head を見ないまま、予約で GitHub がマージする。
EXTENDS IssueRules

BrokenGateApproves ==
    /\ UNCHANGED <<works, behind, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ UNCHANGED resv
    /\ UNCHANGED stackVars
    /\ ~hold /\ mark' = "ok" /\ rel' = TRUE
    /\ status = "review" /\ pr = "open"
    /\ (gate = "none" \/ Regate)
    /\ ci = "passed" /\ result = "clean"
    /\ base = "main"
    /\ gate' = "approve" /\ told' = ~mergeAuto /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, fixSent, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = IF (updated \/ lost) /\ gq = "head" THEN "none" ELSE GqAfterDecide

BrokenGateAsksHuman ==
    /\ UNCHANGED <<works, behind, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ UNCHANGED resv
    /\ UNCHANGED stackVars
    /\ ~hold /\ mark' = "ok" /\ rel' = TRUE
    /\ status = "review" /\ pr = "open"
    /\ (gate = "none" \/ Regate)
    /\ base = "main"
    /\ gate' = "human" /\ told' = TRUE /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, fixSent, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ gq' = "head"

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT GateAsksHuman BrokenGateAsksHuman に替えた（緑の印を書くとき前からの予約を外さない）
\* OMIT GateApproves BrokenGateApproves に替えた（緑の印を書くとき前からの予約を外さない）
BrokenNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes \/ WorkerRebasesSamePatch
    \/ ReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ BrokenGateAsksHuman \/ BrokenGateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ WorkerTakesRebase \/ WorkerTakesFix \/ DispatcherMerges
    \/ HumanMergesDecided \/ HumanMergesEarly
    \/ SettleFinishes \/ ChiefOfStaffCancels
    \/ HeadMovesAfterGate \/ PRClosesOrReopens \/ MergeSettingChanges
    \/ ChiefOfStaffHolds \/ ChiefOfStaffUnholds \/ DispatcherAlignsMark
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone
    \/ OtherPRMerges \/ OwnerReserves \/ DispatcherDropsReserve \/ DispatcherUpdates \/ OwnerRevertsRuleset
    \/ ReserveMergesDecided \/ WorkerReturnsAtOnce \/ ReserveMergesEarly \/ Done

\* 予約と遅れの動きを持ち、前の課題を持たない写し（ReserveSpec と同じ初めの状態。ADR-0068 決めたこと 18（言及））
BrokenInit == ReserveInit

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
