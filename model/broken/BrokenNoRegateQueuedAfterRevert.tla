---- MODULE BrokenNoRegateQueuedAfterRevert ----
\* 壊した見本（R26 で落ちるはず）: オーナーが ruleset を戻したあと、dispatcher が gate を回し直さないのは、遅れた PR で列に置いた approve
\* （merge: auto）のときだけ（internal/issue/merge.go の guardLost を、列で待つ approve にだけ外した動き。ADR-0068 決めたこと 5）。
\* 働かない repo では取り込みも打たれないので、列に置いた approve は回し直しを待ったまま止まる。guardLost にいちばん頼る場合を、
\* BrokenNoRegateAfterRevert（どの判定でも回し直さない）と別に見る
EXTENDS IssueRules

\* ruleset を戻したことが、遅れて列で待つ approve を回し直す唯一のきっかけのときだけ、回し直さない
NotQueuedLost == ~(lost /\ gate = "approve" /\ ~told /\ behind /\ ~moved /\ ~updated)

BrokenGateSaysFix == GateSaysFix /\ NotQueuedLost
BrokenGateAsksHuman == GateAsksHuman /\ NotQueuedLost
BrokenGateApproves == GateApproves /\ NotQueuedLost

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT GateSaysFix BrokenGateSaysFix に替えた（列で待つ approve は、ruleset を戻したことでは回し直さない）
\* OMIT GateAsksHuman BrokenGateAsksHuman に替えた（列で待つ approve は、ruleset を戻したことでは回し直さない）
\* OMIT GateApproves BrokenGateApproves に替えた（列で待つ approve は、ruleset を戻したことでは回し直さない）
BrokenNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes \/ WorkerRebasesSamePatch
    \/ ReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ BrokenGateSaysFix \/ BrokenGateAsksHuman \/ BrokenGateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ WorkerTakesRebase \/ WorkerTakesFix \/ DispatcherMerges
    \/ HumanMergesDecided \/ HumanMergesEarly
    \/ SettleFinishes \/ ChiefOfStaffCancels
    \/ HeadMovesAfterGate \/ PRClosesOrReopens \/ MergeSettingChanges
    \/ ChiefOfStaffHolds \/ ChiefOfStaffUnholds \/ DispatcherAlignsMark
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone
    \/ OtherPRMerges \/ OwnerReserves \/ DispatcherDropsReserve \/ DispatcherUpdates \/ OwnerRevertsRuleset
    \/ ReserveMergesDecided \/ WorkerReturnsAtOnce \/ ReserveMergesEarly \/ Done

\* 予約と遅れの動きを持ち、前の課題を持たない写し（ReserveSpec と同じ初めの状態。ruleset を戻す動きは、仕組みが働く repo から始めないと起きない）
BrokenInit == ReserveInit

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
