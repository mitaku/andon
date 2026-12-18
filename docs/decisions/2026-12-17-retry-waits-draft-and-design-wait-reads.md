# 「続けて」の hc send を最初のメッセージと同じ長さで待ち、止めた回は打ち直さず、文書を待つ課題を空きの知らせから外し、未計測と開けない理由を揃える

- 日付: 2026-12-17
- 出典: トリアージが拾った担当の報告の次の一手 6 件。`internal/dispatcher/pickup.go` の `retry`、`internal/dispatcher/idle.go` の `readyNow`、`internal/ledger/design.go` の `DesignCut`、`internal/sessionlog/sessionlog.go` の `Codex`、`package/host/waiting/main.js` と `package/host/kanban-board/main.js` の `openWeb`、`package/host/files-plus/main.js` の `cacheFile`

決めたこと:

1. プロバイダに切られた担当へ「続けて」を打つ `hc send` は、最初のメッセージの送り直しと同じ長さ（`firstSendWait`。hc の設定の `draft_wait` に 1 分を足し、10 分で頭を打つ）まで返りを待つ。その長さで返らずに hc を止めた回は、届いたか分からないので、送らない側に倒す。その止まり（`status_ms`）に打たない印を控えに保存し、同じ止まりには打ち直さない。印は送る前に回数と一緒に保存し、hc が打てた・断ったと返したら外す。送っている最中に dispatcher が落ちて起き直した回も、届いたか分からない回として同じに扱う。届いていなければ、最後の間（8 分）のあと `error` で Chief of Staff に知らせる。届いて動き出したあとにまた切られた新しい止まりには、今までどおり間をあけて打つ（回数を上限にすると、別の止まりにも打たずにすぐ知らせてしまう）。hc が断った回は、今までどおり打てなかった試行に数えて次の間に打ち直す。`AGENTS.md` の `hc send` を時間で止める呼び手の行も、`retry` を見る検査（`TestRetryTimeoutNotResent`）を名指す形に直す。
2. dispatcher の空きの知らせ（通知 `idle` の `unstarted`）は、`kanban ready` に出ていても、Chief Engineer の文書の PR が main に入るのを待つ課題を数えない。見分けは `andon waiting list` が積める課題から外すのと同じ `internal/waiting` の決まりで、`waiting.Result` の `DesignWait`（JSON には出さない）で dispatcher に渡す。外すのは、片付いていない Chief Engineer の課題から切ったと決まる課題だけである。決められない課題（読めない `issue.yaml`・`report.json`・依頼書がある、片付いた Chief Engineer の課題の文書の PR がマージ済みと読めない）は外さない。待つのでなく決められないだけで、外すと起動されないまま残る課題を誰も知らされなくなる。積める課題の見分け（`stackable`）は今までどおり、決められなければ待つ側に倒す。
3. Chief Engineer の文書から切った課題の見分け（`ledger.DesignCut`）は、`parent`・`after` と課題ごとの `parent` を、正規でない id（`S-5`・`S-05`）も kanban の形（`S-0005`。`ledger.CanonID`）に揃えて照らす。片付いた Chief Engineer の課題は、`done` の字面でなく `config.yaml` の `columns` の最後の列（`ledger.Config.Done`。columns が無ければ `done`）で読む。`andon issue start` の `waitDesign` と `andon waiting list` の両方に効く。
4. Codex の rollout のトークン（`sessionlog.Codex`。`andon metrics show` の `tokens[]`）は、読み切れなかった rollout があれば、Claude と同じく読めた分を足さずに未計測（`usage` が `null`・`unread: true`）にする。置き場を cwd で分ける段（`sessionlog.CodexByCwd`）で、どの課題のものか読めない rollout（開けない・先頭行が JSON でない・rollout の名前のフォルダ）か一覧できないフォルダがあれば、Codex の課題を全部未計測にする（結果の記録の Codex のセッションの `cost` も `null`）。読めた分を足すと、小さい数が本当の数に見えるため。
5. Herdr App の mod の waiting と kanban-board で web リンクを開くもの（explorer.exe・open・xdg-open）が起動しないか失敗したら、files-plus の `openWith` と同じ読み方（explorer.exe の終了コード 1 は stderr が空なら開けた）で理由を作り、waiting は行（捌く画面では行の下）に、kanban-board は開いた課題の詳細に出す。次に開けたら消す。
6. files-plus の `cacheFile` は、base64 で写すとき、base64 の長さを先に読んだ大きさ（4 × ⌈大きさ ÷ 3⌉）と照らし、合わなければ写しを cache に残さず「The file changed while it was copied: not copied」を出す。大きさを読んだあとにファイルが育つと、exec が 8 MiB で切った base64 が正しいファイルの hash の名前で残るため。

捨てた案:

- 返らなかった「続けて」を、今までどおり打てなかった試行に数えて次の間に打ち直す。届いていれば同じ担当に 2 度打つことになり、`AGENTS.md` の `hc send` を時間で止める呼び手の決まり（止めた回は届かなかったと読んで送り直さない）に反する。
- 空きの知らせから外す課題を、dispatcher が `andon issue start --dry-run` を課題ごとに打って決める。見回りのたびに課題の数だけ command を打つことになり、GitHub も読む。
