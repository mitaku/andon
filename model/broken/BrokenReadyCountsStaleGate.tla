---- MODULE BrokenReadyCountsStaleGate ----
\* 壊した見本（R7 で落ちるはず）: andon issue submit が、gate が前の head について出した問いも数えて断る（submit が前の head の gate の問いを数えない直しの前の動き。
\* 直す前は kanban review を --force でなく打ち、前の head の問いでも止まった）。gate が needs_human を決めたあと、担当が rebase を
\* 頼まれて doing に戻り head を動かすと、問いを閉じる gate は review に入るまで回らないので、取り消しを使わずにマージまで行けない。
EXTENDS IssueRules

BrokenWorkerReady ==
    /\ UNCHANGED resVars
    /\ UNCHANGED stackVars
    /\ status = "doing" /\ worker = "live" /\ pr = "open" /\ ~q /\ gq = "none"
    /\ ~(base = "prev" /\ prev # "waiting")
    /\ result \in {"clean", "mustfix"}
    /\ status' = "review" /\ gate' = "none" /\ fixSent' = FALSE /\ told' = FALSE
    /\ UNCHANGED <<worker, wt, pr, reviewVars, q, gq, cancel, mergeAuto, moved, autoMerged, qVars>>
    /\ UNCHANGED <<mark, hold, required, rel, badMerge>>

\* 本物の Next の行動のうち並べないもの（model/next.mjs が確かめる）
\* OMIT WorkerReady BrokenWorkerReady に替えた（submit が前の head の gate の問いも数えて断る）
BrokenNext ==
    \/ ChiefOfStaffStarts \/ WorkerAsks \/ ChiefOfStaffAnswers \/ OwnerAnswersInPane \/ DispatcherNotifiesAnswer
    \/ ChiefOfStaffRelays \/ AnswerReceived \/ WorkerOpensPR
    \/ CIFinishes \/ WorkerPushes \/ WorkerRebasesSamePatch
    \/ ReviewerStarts \/ ReviewerReturns \/ BrokenWorkerReady \/ WorkerTerminalDies
    \/ DispatcherResumes \/ GateSaysFix \/ GateAsksHuman \/ GateApproves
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
