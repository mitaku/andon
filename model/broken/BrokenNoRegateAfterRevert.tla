---- MODULE BrokenNoRegateAfterRevert ----
\* 壊した見本（R26 で落ちるはず）: オーナーが ruleset を戻して仕組みが働かない repo になっても、dispatcher が gate を回し直さない
\* （internal/issue/merge.go の guardLost を外した動き。ADR-0068 決めたこと 5）。仕組みが働く repo として決め、遅れて列で取り込みを待つ
\* approve（merge: auto）は、だれかが push するか、Chief of Staff が止めるか担当へ返すまで、そのまま残る。
EXTENDS IssueRules

\* gate が決めたことを捨てて回し直すきっかけのうち、ruleset を戻したこと（lost）だけを外す。ほかのきっかけ（判定のあとの head の動き・
\* 取り込み・dispatcher が自分でマージする approve の読み直し・前の PR 待ちのあと前の課題が main に入った）では、本物と同じに回し直す
RegateWithoutRevert ==
    \/ ~lost
    \/ moved
    \/ updated
    \/ (gate = "approve" /\ ~told /\ ~(behind /\ (works \/ lost)))

BrokenGateSaysFix == GateSaysFix /\ RegateWithoutRevert
BrokenGateAsksHuman == GateAsksHuman /\ RegateWithoutRevert
BrokenGateApproves == GateApproves /\ RegateWithoutRevert

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT GateSaysFix BrokenGateSaysFix に替えた（ruleset を戻したことでは回し直さない）
\* OMIT GateAsksHuman BrokenGateAsksHuman に替えた（ruleset を戻したことでは回し直さない）
\* OMIT GateApproves BrokenGateApproves に替えた（ruleset を戻したことでは回し直さない）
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
