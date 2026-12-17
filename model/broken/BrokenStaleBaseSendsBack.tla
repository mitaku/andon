---- MODULE BrokenStaleBaseSendsBack ----
\* 壊した見本（R25 で落ちるはず）: 仕組みが働かない repo で、gate が古い base を差し戻しの理由にする（ADR-0086 決めたこと 3 の前の
\* internal/gate/decide.go の古い base の 2 つの向きに戻した動き）。ほかの PR が先に main に入って遅れた PR は、gate が approve も
\* needs_human も決めず、担当が衝突の無い rebase をしないとマージまで行けない
EXTENDS IssueRules

\* 働かない repo の遅れた PR には、approve も needs_human も決めない（コードでは fix で担当へ rebase を頼んでいた）
StaleBaseGuard == works \/ ~behind

BrokenGateAsksHuman == GateAsksHuman /\ StaleBaseGuard
BrokenGateApproves == GateApproves /\ StaleBaseGuard

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT GateAsksHuman BrokenGateAsksHuman に替えた（働かない repo の遅れた PR では決めない）
\* OMIT GateApproves BrokenGateApproves に替えた（働かない repo の遅れた PR では決めない）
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

\* 予約と遅れの動きを持ち、前の課題を持たない写し（ReserveSpec と同じ初めの状態）。働く repo と働かない repo の両方から始めるので、
\* R25 が除く行動（予約のマージ・ruleset を戻す）がどれも図に現れ、reach.mjs が名前違いでなく行けない状態で落とす
BrokenInit == ReserveInit

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
