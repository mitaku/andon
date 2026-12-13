---- MODULE BrokenNoCloseStaleGate ----
\* 壊した見本（R22 で落ちるはず）: gate が今の head で approve を決めても、前の head について出た gate の問いを閉じない
\* （internal/issue/merge.go の closeStaleGateQuestions を外した動き）。needs_human のあと担当が doing に戻って head を動かし、
\* 次の review で gate が approve を決めて dispatcher がマージすると、前の head の問いが残ったまま片付けに進む。
EXTENDS IssueRules

BrokenGateApproves ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ ~hold /\ mark' = "ok" /\ rel' = TRUE
    /\ status = "review" /\ pr = "open"
    /\ (gate = "none" \/ Regate)
    /\ ci = "passed" /\ result = "clean"
    /\ base = "main"
    /\ gate' = "approve" /\ told' = ~mergeAuto /\ moved' = FALSE
    /\ UNCHANGED <<status, worker, wt, pr, reviewVars, fixSent, q, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<hold, required, badMerge>>
    /\ UNCHANGED gq

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT GateApproves BrokenGateApproves に替えた（approve でも前の head の gate の問いを閉じない）
BrokenNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes \/ WorkerRebasesSamePatch
    \/ ReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ GateAsksHuman \/ BrokenGateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ WorkerTakesRebase \/ WorkerTakesFix \/ DispatcherMerges
    \/ HumanMergesDecided \/ HumanMergesEarly
    \/ SettleFinishes \/ ChiefOfStaffCancels
    \/ HeadMovesAfterGate \/ PRClosesOrReopens \/ MergeSettingChanges
    \/ ChiefOfStaffHolds \/ ChiefOfStaffUnholds \/ DispatcherAlignsMark
    \/ GateSaysBehind \/ WorkerRestacks \/ PrevMerges \/ PrevEnds \/ ChiefOfStaffContinuesWithoutPrev \/ GateTellsPrevGone
    \/ OtherPRMerges \/ OwnerReserves \/ DispatcherDropsReserve \/ DispatcherUpdates \/ OwnerRevertsRuleset
    \/ ReserveMergesDecided \/ ReserveMergesEarly \/ Done

\* 前の課題の無い課題だけを見る（積んだ課題の動きは、この見本が壊したものに関わらない。状態の図を積む前の大きさに保つ。ADR-0067 決めたこと 16（言及））
BrokenInit == Init /\ prev = "none"

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
