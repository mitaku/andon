---- MODULE BrokenGateQuestionStaysWhileDoing ----
\* 壊した見本（R27 で落ちるはず）: 担当が作業中（doing）に戻しても、gate の問いを閉じない（ADR-0083 の直しの前の動き。
\* dispatcher の andon issue settle が作業中の課題の gate の問いを閉じない。internal/issue/settle.go settleOne）。gate が needs_human を決めたあと、
\* Chief of Staff が担当へ rebase を頼み、担当が kanban start で作業中に戻ると、受け取られていない gate の問いが作業中の課題に残る。
EXTENDS IssueRules

BrokenWorkerTakesRebase ==
    /\ UNCHANGED <<works, behind, resv, resvMerged>> /\ updated' = FALSE /\ lost' = FALSE
    /\ UNCHANGED stackVars
    /\ status = "review" /\ gate = "human" /\ worker = "live"
    /\ status' = "doing" /\ gate' = "none" /\ fixSent' = FALSE /\ told' = FALSE /\ moved' = FALSE
    /\ UNCHANGED <<worker, wt, pr, reviewVars, q, gq, cancel, mergeAuto, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT WorkerTakesRebase BrokenWorkerTakesRebase に替えた（作業中に戻っても gate の問いを閉じない）
BrokenNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes \/ WorkerRebasesSamePatch
    \/ ReviewerStarts \/ ReviewerReturns \/ WorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ GateAsksHuman \/ GateApproves
    \/ ChiefOfStaffSendsBack \/ ChiefOfStaffRevives \/ BrokenWorkerTakesRebase \/ WorkerTakesFix \/ DispatcherMerges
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
