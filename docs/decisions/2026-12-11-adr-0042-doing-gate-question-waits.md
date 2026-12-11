# 作業中の担当の課題に開いた今の head の gate の問いを、マージの依頼と枠のオーナー待ちに数える

- 日付: 2026-12-11
- 出典: ADR-0042（[adr/0042-owner-waits-do-not-stop-the-line.md](../adr/0042-owner-waits-do-not-stop-the-line.md)）決めたこと 8 の細部の改め。ADR-0079（[adr/0079-measured-waste-before-raising-parallel.md](../adr/0079-measured-waste-before-raising-parallel.md)）事実 12 と決めたこと 8 の調べが、数え方と一覧の直しで足りると答えた。
- 覆す: [2026-11-21-adr-0042-owner-waits-do-not-stop-the-line.md](2026-11-21-adr-0042-owner-waits-do-not-stop-the-line.md) のうち、ADR-0042 決めたこと 8 の細部「`doing` の課題は、gate の問いが開いていても、マージの依頼に数えない」（一部）

`andon waiting` は、`doing` の担当の課題でも、今の head（報告の `commit`）について gate が出した問いが開いていて、gate の外の問いがどれも受け取られていれば、マージの依頼の行に出し、並行の枠ではオーナー待ちに数える。gate がオーナーへ回した直後に担当が `doing` に戻ると、head が同じ間は `andon issue submit` が断り、課題は動かないまま枠を占め、オーナー待ちのどの行にも出なかった。オーナーが GitHub でマージすれば、`doing` の課題も settle が片付ける。

gate の外の問い（問いの JSON が無い・読めない問いも含む）が受け取られていない間と、approve の記録だけの `doing` の課題と、Chief Engineer の課題は、今までどおり数えない。課題の状態を動かす決まり（submit が gate の問いを越えること・gate が `review` でない課題に問いを出さないこと）は変えない。
