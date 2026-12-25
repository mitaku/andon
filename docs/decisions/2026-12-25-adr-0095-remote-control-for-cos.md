# ADR-0095: Chief of Staff を Remote Control につなぎ、離れた所から Duet とアプリで話せるようにする。選ぶのはプロジェクトごとで、届いた文はオーナー本人の文として扱う

- 日付: 2026-12-25
- 出典: ADR-0095（[adr/0095-remote-control-for-cos.md](../adr/0095-remote-control-for-cos.md)。Chief Engineer のテーマ。元は、オーナーの 2026-12-25 の「Chief of Staff を Claude Projects から操作できれば良くなるのではないか」と、同じ日の入口の答えと、実物での確かめ）

オーナーは、手元の PC の前にいないときも、Chief of Staff に話して指示し、判断待ちに気づきたい。入口は、スマホの Claude Duet に集めたい。今は、Herdr App を開いた PC が要り、離れた先に届くのは朝のダイジェストだけである。

Chief of Staff のセッションそのものを、Claude Code の Remote Control につなぐ。オーナーは、スマホの Claude のアプリか Duet から、そのセッションに直に話す。Claude Projects は経由しない。Project のまとめ役は、自分で起動した手元のセッションへ文を送れなかった。kanban を外から読む MCP サーバーは入れず、数日使って困った場面を数えてから決める（範囲は、オーナーが決めた）。

Remote Control で届いた文は、Duet が送ったものも含めて、オーナー本人の文として扱う。戻せない操作の go も、この経路で受ける（オーナーが決めた）。Chief of Staff からは、手元で打った文と、アプリから打った文と、Duet が送った文を、見分けられないからである。オーナーの claude.ai のアカウントが、Chief of Staff への入口になる。守りは、オーナーの側（アカウントの 2 段階の確かめと、端末を絞る設定）に置く。Chief of Staff の会話の記録が Anthropic の側に保存されることも、受け入れる（オーナーが決めた）。

選ぶ口は、`projects/<slug>/project.json` の `chief_of_staff.remote_control` で、既定は偽である。オーナーが書いて commit してあることを go にする。Chief of Staff の template の起動の行と再開の行が、`andon terminal remote` の出力を引数に足す。この command は、選んだプロジェクトの Chief of Staff の端末でだけ、`--remote-control <セルの名前>-<プロジェクトの slug>-cos` を出す。Chief Engineer と担当とレビュアーの起動には付けない。dispatcher と、フックと、再開の仕組みは変えない。

スマホへの通知は、Chief of Staff が、呼んでいるオーナー待ちを新しく置いたターンと、止まった端末か失敗を知らせるターンでだけ出す。線は、ADR-0062 決めたこと 16 のままである。通知の設定と、記録の消し方は、オーナーの手に置き、手順を `docs/operate.md` に書く。

実装の課題は、使う側の気づきの直しとして流す。新しい狙いは置かない。試しは、実装を待たずに、オーナーが Chief of Staff の端末で `/remote-control` を打って始める。次は 2027-01-12 に見る。当たりは、オーナーが、PC の前にいないときに離れた側から指示したか答えた日が 3 日以上あり、通知が多すぎなかったことである。

番号は ADR-0095 決めたこと 1 から 15。中身・理由・捨てた案は ADR が正である。
