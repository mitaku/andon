---- MODULE BrokenNoCloseStaleGate ----
\* 壊した見本（R22 で落ちるはず）: gate が新しい review の行で approve を決めても、前の行で出た gate の問いを閉じない
\* （internal/issue/merge.go の closeStaleGateQuestions が前の head の問いだけを閉じ、前の行で出た今の head の問いを残す動き。ADR-0083 決めたこと 8 の前）。
\* needs_human のあと担当が作業中に戻し、dispatcher が問いを閉じるより先に head を変えずに review へ戻ると（WorkerReturnsAtOnce）、
\* 委譲か merge の設定が変わって gate が同じ head を approve と決め、dispatcher がマージしたとき、前の行の問いが残ったまま片付けに進む。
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
    /\ gq' = IF (updated \/ lost) /\ gq = "head" THEN "none" ELSE GqAfterDecide

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT GateApproves BrokenGateApproves に替えた（新しい review の行の approve でも、前の行で出た今の head の gate の問いを閉じない）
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
    \/ ReserveMergesDecided \/ WorkerReturnsAtOnce \/ ReserveMergesEarly \/ Done

\* 前の課題の無い課題だけを見る（積んだ課題の動きは、この見本が壊したものに関わらない。状態の図を積む前の大きさに保つ。ADR-0067 決めたこと 16（言及））
BrokenInit == Init /\ prev = "none"

BrokenSpec == BrokenInit /\ [][BrokenNext]_vars

====
