# ADR-0095: Chief of Staff を Remote Control につなぎ、離れた所から Duet とアプリで話せるようにする。選ぶのはプロジェクトごとで、届いた文はオーナー本人の文として扱う（仕様・設計。2026-12-25）

- 状態: **決定（2026-12-25。オーナーが決めた）**。実装は「依頼書に切る案」のとおり別の課題（切るのは Chief of Staff）。覆すときは新しい ADR を書き、この文書の状態を「ADR-NNNN で覆された」に変える。決めたこと 1 と 2 と、5 の受け入れは、オーナーが入口で決めた。決めたこと 4 は、実物での確かめのあとで、オーナーが決めた。決めたこと 9 の線は、オーナーが出口で決めた。価値の仮説と手作業は、オーナーが出口の最後の確かめで通した。
- 主題: オーナーが、手元の PC の前にいないときも、Chief of Staff に話して指示し、オーナーの判断待ちに気づけるようにする。入口には、Claude Code の Remote Control と、スマホの Claude のアプリと、Claude Duet を使う。[ADR-0062](0062-later-owner-waits.md) 決めたこと 16 が「次のテーマが試して決める」と残した、Chief of Staff の起動に Remote Control を付けるかと、通知の設定を、この文書が決める。
- 語は [design.md](../design.md) §0.1。この文書は約束（[contract.md](../contract.md)）のうち、`project.json` にキーを 1 つ足し、command を 1 つ足す。課題の状態の動きは変えない。
- この文書の語: 「Remote Control」は、手元で動く Claude Code のセッションを、claude.ai とスマホの Claude のアプリから開いて話せるようにする、Claude Code の機能を指す。「Duet」は、Anthropic のアプリ Claude Duet を指す。「離れた側」は、claude.ai と、スマホの Claude のアプリと、Duet をまとめて指す。「確かめ用のセッション」は、2026-12-25 にセルの空のフォルダで起動した、中身の無い Claude Code のセッションを指す。「開発セル」と「使うセル」は [ADR-0091](0091-use-driven-line.md) の語と同じである。

## 決定の索引

| # | 何を決めたか | 今の正 | 今 |
|---|---|---|---|
| 1 | 範囲は、Chief of Staff を Remote Control につなぐ設定と、届いた文の扱いと、離れた側からの使い方と、数日の試しまでにする。kanban を外から読む MCP サーバーは入れない | この ADR | 生きている |
| 2 | 狙いは、離れた所からの指示と、判断待ちへの気づきと、見やすい画面と、複数のセルの束ねを、Duet に集めることである | この ADR | 生きている |
| 3 | Chief of Staff のセッションそのものを Remote Control につなぐ。Claude Projects は経由しない | この ADR | 生きている |
| 4 | Remote Control で届いた文は、Duet が送ったものも含めて、オーナー本人の文として扱う | この ADR | 生きている |
| 5 | Chief of Staff の会話の記録が Anthropic の側に保存されることを受け入れる。go は `project.json` のキーで、委譲の `publish` の値に依らない | この ADR | 生きている |
| 6 | 選ぶ口は、`project.json` の `chief_of_staff.remote_control` にする。既定は偽で、オーナーが書いたと照らして読む | `internal/delegate/project.go` | 生きている |
| 7 | Chief of Staff の template の起動の行と再開の行が、`claude` のすぐ後ろに `andon terminal remote` の出力を置く | `package/templates/chief-of-staff.md` | 生きている |
| 8 | 離れた側に出るセッションの名前は、セルの名前とプロジェクトの slug から組む | `internal/terminal/terminal.go` | 生きている |
| 9 | スマホへの通知は、呼んでいるオーナー待ちを新しく置いたターンと、止まった端末か失敗を知らせるターンでだけ出す | `package/skills/chief-of-staff/playbooks/wake.md` | 生きている |
| 10 | 通知の設定と、アカウントの守りは、オーナーの手に置く。Andon は Claude Code の設定を書かない | `docs/operate.md` | 生きている |
| 11 | Chief Engineer と担当とレビュアーの起動には付けない | この ADR | 生きている |
| 12 | dispatcher と、フックと、再開の仕組みは変えない | この ADR | 生きている |
| 13 | 試しは、実装を待たずに、オーナーが Chief of Staff の端末で `/remote-control` を打って始める | この ADR | 生きている |
| 14 | 実装の課題は、使う側の気づきの直しとして流す。新しい狙いは置かない | この ADR | 生きている |
| 15 | 離れた先から、ローカルの tray のページが開けないことは、直さない | この ADR | 生きている |

## 問題（オーナーの言葉で。言い直しの段落）

オーナーは 2026-12-25 に、Claude Projects がよくできていると言い、Chief of Staff を Projects から操作できれば良くなるのではないかと言った。入口で聞くと、狙いは 4 つだった。離れた所から Chief of Staff に指示したい。Chief of Staff がオーナーの判断を待っていることに、スマホで気づきたい。見やすい画面で、会話と仕事の並びを読みたい。複数のセルの Chief of Staff を束ねて見たい。オーナーは、Duet が Projects を扱えるので、Duet に集められれば解決するかもしれない、とも言った。

今は、Chief of Staff と話すには、Herdr App を開いた PC が要る。離れた先に届くのは、朝のダイジェストだけである。指示と答えは、PC に戻ってからになる。

モデル: 調べなかった（課題の状態の動きを変えない。足すのは、起動の行の引数と、`project.json` のキーと、手引きの文である）。

## 読んで分かった事実（2026-12-25。main `d656b66f` と、Claude Code 2.1.358 と、公開の文書と、確かめ用のセッションで確かめた）

### Remote Control

1. **起動の口は 3 つある。** 起動の引数 `--remote-control [名前]` と、動いているセッションの中の `/remote-control` と、常に有効にする設定である。`/remote-control` は、その会話のまま有効にする。
2. **通信は、セルから外向きの HTTPS だけである。** ポートは開けない。claude.ai のログインが要り、API キーでは使えない。開発セルは、claude.ai のログインで動いている。
3. **つないでいる間、セッションの記録が Anthropic の側に保存される。** 記録は、発言と、返事と、道具の出力である。実行と、ファイルの読み書きは、セルの中に残る。Chief of Staff の会話には、kanban の中身と、repo の名前が出る。
4. **コンテナの中で動いた。** 確かめ用のセッションを `--remote-control` つきで起動すると、数秒でつながり、離れた側の一覧に名前が出た。
5. **離れた側から打った文は、手元で打った文と同じ形で届いた。** オーナーがスマホから送った 1 通は、包みも印も無い、ふつうの利用者の発言として届いた。セッションの記録の出所の欄は、利用者が打った発言を表す値だった。
6. **Duet が送った文も、同じ形で届いた。** オーナーが Duet に「このセッションに送って」と頼むと、Duet は送れた。届いた文は、オーナーが打った文と、記録の上でも見分けられなかった。比べると、同じセルの別の端末から `hc send` で送った文は、送り元の包みが付いて届く。
7. **フックは、今までどおり動いた。** 離れた側から届いた 1 通ごとに、UserPromptSubmit のフックと、Stop のフックが動いた。dispatcher は、この 2 つのフックと、Stop のフックの待ち役（`asyncRewake`）で、Chief of Staff に通知を届けている。待ち役と同じ形のフックを確かめ用のセッションに置くと、Remote Control がつながったまま、合図でターンが始まり、返事は離れた側へも送られた。
8. **離れた側から届く文は、入力欄を通らない。** セッションに直に入る。オーナーの書きかけと混ざる経路（[ADR-0019](0019-cos-input-box.md)）は増えない。
9. **`--resume` と一緒に使えて、同じセッションのまま続いた。** 確かめ用のセッションを止め、`--resume` と `--remote-control` を付けて起動し直すと、離れた側のセッションは同じものだった。一覧に 2 件目は増えなかった。新しい会話を `--session-id` と `--remote-control` を付けて起動する形も動き、会話の id は渡したものだった。
10. **外へつながらないときも、起動は止まらなかった。** 外への通信を塞いで起動すると、Remote Control は「失敗」と出たが、セッションは起動して入力を待った。
11. **離れた側は、セッションの設定に触れる。** 文書は、離れた側からモデルと、許可モードを変えられると書いている。許可モードは、確認を全部飛ばすものだけは選べない。確かめ用のセッションでは、離れた側が MCP サーバーを足す要求を 1 回送り、セッションは断った。確かめ用のセッションは、Chief of Staff と同じく、claude.ai のコネクタを切る環境の値を付けて起動していた。
12. **セッションを開けるのは、本人のアカウントである。** 文書は、Remote Control のセッションは自分のアカウントのアプリにだけ出て、ほかの誰にも入口を与えないと書いている。共有のリンクを作れば、別である。
13. **端末を絞る設定がある。** Trusted Devices を入れると、Remote Control のセッションを見て操作できるのは、登録した端末だけになる。既定は切れていて、個人のプランでは本人が設定で入れる。

### 通知

14. **スマホへの通知は、モデルが道具を呼んで送る。** Claude Code には、利用者へ通知を送る道具 `PushNotification` がある。道具の説明は、Remote Control がつながっていれば、スマホにも届くと書いている。ターンが終わるたびに自動で届く、とは書かれていない。
15. **通知の設定は 2 つである。** 「Claude が決めたときに送る」と、「許可の確認か質問で待っているときに送る」の、オンとオフである。出来事ごとの設定は無い。
16. **Chief of Staff は、質問のダイアログを使わない。** 問いは返事の本文に書いて、ターンを終える（起動の行で、ダイアログを外してある）。このため、2 つ目の設定の通知は、Chief of Staff の問いでは届かない。届くのは、Chief of Staff が道具を呼んだときだけである。
17. **担当の template は、通知の道具を外してある。** Chief of Staff の template が外しているのは、質問のダイアログだけである。
18. **外へ届く通知の線は、もう決まっている。** [ADR-0062](0062-later-owner-waits.md) 決めたこと 16 は、外へ届けてよいのを、呼んでいるオーナー待ちと、止まった端末と、失敗に絞った。役がターンを終えたことと、置いてあるオーナー待ちでは、届けない。Chief of Staff は、60 時間で 619 回ターンを終える（[ADR-0043](0043-lamp-lights-on-owner-waits.md) 事実 2）。

### Claude Projects と Duet

19. **Claude Projects は public beta である。** Project の会話で、まとめ役が thread を作る。thread は、既定ではクラウドのセッションである。CLI からは使えない。
20. **Project は、自分で起動した手元のセッションへ、文を送れなかった。** オーナーが、Project のまとめ役に、確かめ用のセッションへ送るよう頼むと、送れなかった。文書にも、その口は書かれていない。
21. **Project は、Remote Control でつないだ PC のフォルダに、新しい thread を作れる。** その thread は、手元の `claude` のプロセスである。Project が作る新しいセッションで、Andon が起動した Chief of Staff ではない。
22. **Duet は、Anthropic の別のアプリである。** 先回りして動くエージェントで、朝のまとめを送り、頼まれた作業をこなし、代わりに動く前に尋ねる。2026-12-10 に研究プレビューを終えた。Duet が Remote Control のセッションへ文を送れることは、公開のページには書かれていない。事実 6 は、実物で確かめた 1 回である。
23. **自作の MCP サーバーを claude.ai のコネクタにするには、外から届く口が要る。** コネクタは Anthropic のクラウドから呼ばれるので、サーバーは公開の HTTPS で届く必要がある。セルは、外から届かない。コネクタは呼ばれて答えるだけで、動いているセッションへ文を押し込めない。

### Andon の今の作り

24. **Chief of Staff の起動の行は、template にある。** `package/templates/chief-of-staff.md` の `command` の行と `resume` の行である。その場の再開（`andon terminal resume`）は、今の template の行を読んで起動する（[ADR-0082](0082-resume-in-place-and-kept-herdr-core.md) 決めたこと 7）。
25. **オーナーが書いたと信じて使う値は、`project.json` に置いて、author を照らして読む。** `delegate.ReadProject` は、セルの repo の HEAD の `project.json` を読み、最後に変えた commit の author がオーナーかを照らす。`project.json` は、エージェントが書けない。Cloudflare の tray へ送るかも、オーナーが `project.json` に書いて commit してあることを go にしている（[ADR-0064](0064-tray.md) 決めたこと 14）。
26. **戻せない操作の答えは、今も会話で受けている。** オーナー待ちのペインの答える口（`andon waiting answer`）は、種類が `irreversible` の問いを断る。答えは、Chief of Staff との会話でする（[ADR-0042](0042-owner-waits-do-not-stop-the-line.md) 決めたこと 18）。マージは、オーナーが GitHub でする。
27. **ローカルの tray のページは、セルを動かしている PC からしか開けない。** Chief of Staff は、10 行に収まらない中身をページに出し、結論は返事にも書く（Chief of Staff の skill の原則 12）。Cloudflare の tray は、開発セルでは出していない。
28. **起動の行を字面で読む所が 2 つある。** `internal/chiefofstaff/chiefofstaff.go` の `ReadsSession` は、template の行が会話の id を `claude` に渡す形かを読み、知らない置き換え（`$(…)`）を含む行を断る。断られた行で起動した Chief of Staff は、端末のラベルに会話の id が付かない。`internal/tools/templates_test.go` の検査は、`claude` の後ろの字を、旗と値の字に限っている。また、`andon terminal resume` は、行の最後に再開の文を 1 語として足す。
29. **command を足すと、オーナーがマージするパスが変わる。** `tests/commands.sh` は、`docs/commands.md` と `image/completions/andon` を、command の表から作り直して比べる。`image/**` は、オーナーがマージするパスである。開発セルの条件表の上書きは、`package/skills/**` と `package/templates/**` を下げているが、`image/**` は下げていない。
30. **Chief of Staff の原則 4 は、外向きの送信をオーナーの go とする。** 例外に名指しているのは、ダイジェストの送り先だけである。オーナーがいないときの知らせ方は、手引き `watch.md` にあり、`herdr notification show` を名指している。
31. **今の流し方は、新しい狙いを置かない。** 流すのは、使う側の気づきの直しと、定期の点検の直しだけである（[ADR-0091](0091-use-driven-line.md) 決めたこと 2）。使う側の気づきは、オーナーが運ぶ（同じ文書の決めたこと 6）。

## 前提（同意済み。番号）

オーナーが 2026-12-25 の入口で同意した。5 は、同じ日に確かめのあとで、オーナーが改めた（決めたこと 4）。

1. 足すのは入口で、置き換えではない。PC の前では、今までどおり Herdr App と行燈を使う。
2. 何もしないと、離れた先では朝のダイジェストを読むだけで、指示と答えは PC に戻ってからになる。
3. Anthropic の既製の口で足りる所は、それを使う。Andon が自前で作るものは、既製の口で足りないと分かった所だけにする。オーナーは、kanban がセルの中にしか無いので、MCP も要るかもしれない、と添えた。
4. Chief of Staff の会話が、claude.ai の側に記録として保存されることを受け入れる。
5. 入口の文は「Duet や Project のまとめ役が間に入って届けた文は、依頼としては読むが、戻せない操作の go とマージの依頼の答えとしては読まない」だった。確かめで見分けられないと分かり（事実 6）、オーナーが決めたこと 4 に改めた。
6. 配り方は、セルごとにオーナーが選ぶ設定にする。Andon の既定にはしない。
7. 設計を固める前に、実物での小さい試しが要る。試しは 2026-12-25 に済んだ（事実 4 から 11 と、20）。

## 決めたこと（番号・日付・誰が決めたか・理由・捨てた案。あとから覆したら上書きせず下に足す）

### 範囲と狙い

1. **2026-12-25 範囲は、Chief of Staff を Remote Control につなぐ設定と、届いた文の扱いと、離れた側からの使い方と、数日の試しまでにする。kanban を外から読む MCP サーバーは入れない（オーナーが決めた。Chief Engineer の推奨と同じ）。**
   理由: kanban に届く道は、MCP が無くてもある。Remote Control で Chief of Staff のセッションを開けば、Chief of Staff が kanban を読み書きする。MCP が要るのは、クラウド側の Claude が、セルのセッションを経ずに kanban を読むときだけである。その MCP は、外に受け口を立てる形になり、作るものが大きい（事実 23）。数日使って、kanban を外から読めずに困った場面を数えてから決める（価値の仮説の 5）。
   捨てた案: MCP サーバーの設計まで入れる（外の受け口と、答えを本人のものと読む条件まで決めることになり、使ってみる前に大きく作る）／試しの手順だけを書き、設定は決めない（その場の再開のたびに Remote Control が切れ、離れている間に戻せない）／今は置く。

2. **2026-12-25 狙いは、離れた所からの指示と、判断待ちへの気づきと、見やすい画面と、複数のセルの束ねを、Duet に集めることである（オーナーが決めた）。**
   オーナーは、入口の問いで 4 つを全部選び、Duet に集めたいと添えた。

### 構造

3. **2026-12-25 Chief of Staff のセッションそのものを Remote Control につなぐ。オーナーは、スマホの Claude のアプリか Duet から、そのセッションに直に話す。Claude Projects は経由しない（Chief Engineer が決めた）。**
   理由: 確かめで、アプリからも Duet からも文が届き、フックも、合図で始まるターンも、再開も、今のまま動いた（事実 5・6・7・9）。Andon が足すのは、起動の行の引数 1 つである。Project のまとめ役は、Chief of Staff のセッションへ送れなかった（事実 20）。オーナーの狙いは Duet に集めることで（決めたこと 2）、Duet からは直に届く。
   捨てた案は「比べた案」の節に書く。

### 届いた文の扱いと、外へ出るもの

4. **2026-12-25 Remote Control で届いた文は、Duet が送ったものも含めて、オーナー本人の文として扱う。戻せない操作の go も、この経路で受ける（オーナーが決めた。Chief Engineer の入口の推奨は、間に入った Claude が届けた文を、戻せない操作の go としては読まないことだった）。**
   理由: Chief of Staff からは、手元で打った文と、アプリから打った文と、Duet が送った文を、見分けられない（事実 5・6）。見分けられない線を skill に書いても、守れない。離れた側を開けるのは、オーナーのアカウントだけである（事実 12）。
   リスク: 2 つある。1 つ目は、オーナーの claude.ai のアカウントが、Chief of Staff への入口になることである。今までは、セルに入れる PC が要った。2 つ目は、Duet が、読んだ外の文面（メールなど）に書かれた指示に釣られて、オーナーが頼んでいない文を Chief of Staff に送った場合も、本人の文として通ることである。守りは、オーナーの側に置く（決めたこと 10）。Andon の側では、選ぶ口を既定で偽にし（決めたこと 6）、Chief of Staff 以外には付けない（決めたこと 11）。
   マージは、今までどおり、オーナーが GitHub でする。この経路では変わらない。
   捨てた案: Remote Control を選んだセルでは、戻せない操作の go を会話で受けず、オーナー待ちのペインの答える口でだけ受ける（離れた先からは答えられず、ペインの答える口が不可逆の問いを断る決まりも変えることになる。事実 26）／受付の別のセッションを立てて、届いた文に包みを付ける（比べた案の B）／記録の出所の欄や、フックの入力で、離れた側の文を見分ける（文書に無い内側の値に頼る。Duet の文とオーナーの文は、それでも見分けられない）。

5. **2026-12-25 Chief of Staff の会話の記録が Anthropic の側に保存されることを受け入れる。go は、オーナーが `project.json` にキーを書いて commit してあることである。委譲の `publish` の値に依らない（受け入れは、オーナーが決めた。go の形は、Chief Engineer が決めた）。**
   理由: Cloudflare の tray と同じ形である（事実 25）。会話は、今も推論のために Anthropic へ送られている。新しいのは、claude.ai のアカウントから読める記録として残ることである。
   細部: 保存の期間は、Claude Code の文書の一般の決まりに従う。消し方は、オーナーの手に置く（決めたこと 10）。

### 設定と起動

6. **2026-12-25 選ぶ口は、`project.json` の `chief_of_staff.remote_control` にする。真偽の値で、無いときは偽である。`delegate.ReadProject` で読む（Chief Engineer が決めた）。**
   理由: Chief of Staff はプロジェクトに 1 人なので、選ぶ単位はプロジェクトになる。`project.json` は、オーナーだけが書け、author を照らして読める（事実 25）。
   捨てた案: オーナーが、セルの `templates.local/` に、引数を足した template の写しを置く（コードは要らないが、パッケージの template が変わるたびに、写しを直す手がオーナーに残る）／Claude Code の、常に有効にする設定を使う（セルの全部のセッションに効き、担当とレビュアーの会話まで外へ出る）／オーナーが、起動のたびに `/remote-control` を打つ（その場の再開で切れる。離れている間は打てない）。
   細部: 古いバージョンの `andon` は、知らないキーを弾き、`project.json` を読めないものとして扱う。キーを書くのは、パッケージを上げてからにする（`tray` のキーと同じ。[contract.md](../contract.md) §11）。

7. **2026-12-25 Chief of Staff の template の `command` の行と `resume` の行が、`claude` のすぐ後ろに `$(andon terminal remote)` を置く。`andon terminal remote` は、選んだプロジェクトの Chief of Staff の端末で打たれたときだけ、`--remote-control <名前>` の 1 行を出す。ほかのときは何も出さず、終了コード 0 で終わる（Chief Engineer が決めた）。**
   理由: 起動の行に値を渡す形は、`andon otel env` と `andon tools env` が先例である。その場の再開は template の行を読むので（事実 24）、行に入れれば、再開のあとも同じセッションで続く（事実 9）。起動の行を止めないために、読めないときも終了コードは 0 にする。Remote Control がつながらなくても、起動は止まらない（事実 10）。
   細部: 置く所は、`claude` と `--model` の間である。`--remote-control` は名前を省ける引数なので、出力の後ろには旗が続く所に置く。行の最後には、会話の id の句と、再開の文が来る（事実 28）。何も出さないのは、次のどれかのときである。端末のラベルの役が Chief of Staff でない。プロジェクトのラベルが引けない。キーが無いか偽である。`project.json` が読めないか、author がオーナーでない。読めないときは、標準エラーに理由を 1 行出す。行を字面で読む 2 つの所（事実 28）は、この 1 つの置き換えだけを、`claude` のすぐ後ろに許す形に直す。ほかの置き換えは、今までどおり断る。

8. **2026-12-25 離れた側に出るセッションの名前は、`<セルの名前>-<プロジェクトの slug>-cos` にする（Chief Engineer が決めた）。**
   理由: オーナーは、複数のセルの Chief of Staff を、Duet とアプリの一覧で見分ける（決めたこと 2）。Duet には、名前で「どのセッションに送るか」を言う。template は `$(…)` を語で割るので、名前は空白を含まない形にする。
   細部: セルの名前は `hostname` で、slug は端末のラベルの値である。小文字と数字と `-` と `_` のほかの字は、小文字に直すか、`-` に置き換える。名前の形のせいで、付かなくなることは無い。

### 通知

9. **2026-12-25 Chief of Staff は、Remote Control を選んだプロジェクトで、呼んでいるオーナー待ちを新しく置いたターンと、止まった端末か失敗をオーナーに知らせるターンでだけ、通知の道具を 1 回呼ぶ。ほかのターンでは呼ばない。決まりの文は、Chief of Staff の手引き `wake.md` に置き、原則 4 に 1 句を足す（線と、原則 4 に足す 1 句は、オーナーが出口で決めた。Chief Engineer の推奨と同じ。線は、ADR-0062 決めたこと 16 と同じである。文の置き場は、Chief Engineer が決めた）。**
   理由: スマホへの通知は、モデルが道具を呼んだときにだけ届く（事実 14・16）。何も書かなければ、判断待ちは届かない。線を書かなければ、ターンの終わりごとに届きうる（事実 18）。
   細部: 選んだプロジェクトかは、起動したときに `andon terminal remote` を打ち、出力があるかで分かる。通知の文は 1 行で、何の判断待ちかを、課題のタイトルで言う。置いてあるオーナー待ちでは呼ばない。原則 4 には、ダイジェストの例外と同じ形で、「オーナーが `project.json` に `remote_control` を書いたプロジェクトで、オーナーのスマホへ通知を送ることは、go が出ている」の 1 句を足す。足さないと、Chief of Staff は、通知を外向きの送信と読んで、呼ばないことがある（事実 30）。手引き `watch.md` の知らせ方の行は、`wake.md` の決まりを指す。
   捨てた案: 原則に決まりの全文を足す（毎回読む文が増える。選んでいないセルでは要らない文である）／dispatcher が通知を出す（通知の道具は、セッションの中からしか呼べない）／通知は決めず、モデルの判断に任せる（線が守られるかが、モデルしだいになる）／呼んでいるオーナー待ちだけで通知し、止まった端末と失敗は朝のダイジェストで読む（オーナーが出口で選ばなかった）。

10. **2026-12-25 通知の設定と、アカウントの守りと、記録の消し方は、オーナーの手に置く。Andon は Claude Code の設定を書かない。手順は `docs/operate.md` の 1 節に書く（Chief Engineer が決めた）。**
    理由: どれも、オーナーの claude.ai のアカウントか、スマホの設定である。セルの中からは見えない。
    細部: 節に書くのは、次の 6 つである。キーの書き方と、Chief of Staff の起動し直し。スマホのアプリの通知の許しと、「Claude が決めたときに送る」の設定。Duet とアプリからの話し方（名前で送り先を言う）。アカウントの 2 段階の確かめと、Trusted Devices（事実 13）。切り方（キーを消して起動し直す。その場では `/remote-control` で切る）。Anthropic の側の記録の消し方。リスクの 2 つ（決めたこと 4）も、同じ節に書く。

### 変えないもの

11. **2026-12-25 Chief Engineer と担当とレビュアーの起動には付けない（Chief Engineer が決めた。範囲は、オーナーが決めたこと 1 で選んだ）。**
    理由: 外へ出る会話と、入口になるセッションを、要る 1 つに絞る。担当は、オーナーと話さない。Chief Engineer は、入口と出口でオーナーと話すが、数日の試しの結果を見てから決める。
    ADR-0062 決めたこと 16 が残した問いのうち、Chief Engineer の起動に付けるかは、この文書では「付けない」と答える。

12. **2026-12-25 dispatcher と、フックと、再開の仕組みは変えない（Chief Engineer が決めた）。**
    理由: 離れた側から届いた文でも、フックは動く（事実 7）。届く文は入力欄を通らない（事実 8）。再開は template の行を読む（事実 24）。足すものが無い。起動の行を字面で読む 2 つの所（事実 28）だけは、決めたこと 7 で直す。

13. **2026-12-25 試しは、実装を待たずに、オーナーが Chief of Staff の端末で `/remote-control` を打って始める（Chief Engineer が決めた）。**
    理由: `/remote-control` は、その会話のまま有効にする（事実 1）。離れた所から話せるかは、今日から見られる。実装が届くまでは、その場の再開のたびに切れるので、オーナーが打ち直す。通知の決まり（決めたこと 9）は、実装が届いてから効く。

14. **2026-12-25 実装の課題は、使う側の気づきの直しとして、kanban の行 `from-use` で流す。新しい狙いは置かない（今流すことは、オーナーが決めたこと 1 で選んだ。行の付け方は、Chief Engineer が決めた）。**
    理由: 元は、オーナーが Andon を使っていて見つけた使いにくさである。PC の前にいないと、Chief of Staff と話せない。オーナーが自分で運んだ（事実 31）。ADR-0091 決めたこと 2 は覆さない。

15. **2026-12-25 離れた先から、ローカルの tray のページが開けないことは、直さない（Chief Engineer が決めた）。**
    理由: Chief of Staff は、ページの結論を返事にも書く（事実 27）。離れた先で中身が要るときは、オーナーが Chief of Staff に、要る所を返事に書くよう頼める。開けるようにする道は、Cloudflare の tray で、もう在る（ADR-0064）。出すかは、オーナーがプロジェクトごとに選ぶ。

## 比べた案（構造）

| 案 | 中身 | 大きさ | リスク | 再利用するもの | 捨てるもの |
|---|---|---|---|---|---|
| A（選んだ） | Chief of Staff のセッションそのものを Remote Control につなぐ | 中。command 1 つと、キー 1 つと、template の 2 行と、行を読む 2 つの所と、skill の文 | 届いた文を見分けられない（決めたこと 4） | template、`project.json`、フック、再開 | 無し |
| B | 受付の別のセッションを Remote Control につなぎ、受付が `hc send` で Chief of Staff に渡す | 中。受付の template と skill と、起動と再開の面倒 | 受付が言い換える。返事が受付を経て戻る。常に動くセッションが 1 つ増える | `hc send` の包み | オーナーが Chief of Staff の会話を直に読むこと |
| C | Project のまとめ役が、セルのフォルダに thread を作り、それを入口にする | 中から大。セルに Remote Control のサーバーを常駐させる | thread は hc の端末の外で動き、dispatcher から見えない。Chief of Staff と役が重なる | 無し | Chief of Staff を 1 人に保つ形 |
| D | Andon の MCP サーバーを外に立て、Duet と Project から kanban を読んで答える | 大。外の受け口と、セルからの取りに行く口 | 外に口が増える。答えを本人のものと読む条件が要る | Cloudflare の tray の作り | 無し |
| E | Channels で、Telegram などから Chief of Staff に文を押し込む | 中 | 研究プレビューである。Duet に集まらない | 無し | 無し |

B の良い所は、届いた文に包みが付き、Chief of Staff が「離れた側から来た」と分かることだった。オーナーが、届いた文を本人の文として扱うと決めたので（決めたこと 4）、その良さは要らなくなった。D は、オーナーが範囲の外に置いた（決めたこと 1）。

## やらないこと（範囲の外。理由）

- kanban を外から読む MCP サーバー。数日使って、困った場面を数えてから決める（決めたこと 1）。
- Claude Projects との連携。Project は、Chief of Staff のセッションへ送れない（事実 20）。
- Chief Engineer と担当とレビュアーへの Remote Control（決めたこと 11）。
- 届いた文の出所を見分ける仕組み（決めたこと 4）。
- Claude Code の設定を Andon が書くこと。通知の設定も、Trusted Devices も、オーナーの手である（決めたこと 10）。
- 離れた側からセッションの設定を変えられること（事実 11）への守り。Claude Code に、離れた側の操作だけを止める設定は無い。
- ローカルの tray のページを、離れた先から開けるようにすること（決めたこと 15）。
- 検証の地図に、機能を足すこと。担当は地図を育てない（[ADR-0078](0078-worker-does-not-grow-verify-map.md)）。

## 受け入れ条件（テストできる形。どの継ぎ目でテストするかを先に）

継ぎ目は 5 つである。`andon terminal remote` の出力は、Go の検査で見る。端末のラベルと、`project.json` の読みは、今ある検査の作りで差し替える。template の行は、今ある 2 つの検査（`internal/tools/templates_test.go` と、`internal/chiefofstaff/chiefofstaff_test.go` の `ReadsSession` の検査）で見る。schema は `tests/schema.sh` で見る。command の表と生成物は `tests/commands.sh` で見る。本物の Remote Control は、検査から起動しない。外へつながり、オーナーのアカウントに記録が残るからである。本物は、オーナーが見る。

1. 端末のラベルの役が Chief of Staff で、そのプロジェクトの `project.json` の `chief_of_staff.remote_control` が真のとき、`andon terminal remote` は `--remote-control <セルの名前>-<slug>-cos` の 1 行だけを出し、終了コード 0 で終わる。セルの名前に大文字か点があるときは、小文字と `-` に直した名前を出す。証拠: `go test ./internal/terminal/` の出力。
2. 次のどのときも、`andon terminal remote` は標準出力に何も出さず、終了コード 0 で終わる。キーが無い。キーが偽である。端末のラベルの役が Chief of Staff でない。端末のラベルが引けない。`project.json` の最後の commit の author がオーナーでない。証拠: `go test ./internal/terminal/` の出力。場合ごとに 1 つの検査がある。
3. `project.json` の `chief_of_staff.remote_control` に、真偽でない値を書くと、schema の照らしが落ちる。真と偽は通る。証拠: `tests/run tests/schema.sh` の出力。
4. `andon help` に `terminal remote` の行があり、`docs/commands.md` と `image/completions/andon` が、command の表から作り直したものと同じである。証拠: `tests/run tests/commands.sh` の出力。
5. template `chief-of-staff` の `command` の行と `resume` の行が、どちらも `claude` のすぐ後ろに `$(andon terminal remote)` を持つ。ほかの template は持たない。`ReadsSession` は、パッケージの template の行を読める形と答え、`claude` の後ろにほかの置き換えを持つ行と、`$(andon terminal remote)` をほかの所に持つ行を断る。証拠: `go test ./internal/tools/ ./internal/chiefofstaff/` と `tests/run tests/andon-chief-of-staff.sh` の出力。
6. Chief of Staff の skill の原則 4 に、決めたこと 9 の 1 句がある。`package/skills/chief-of-staff/playbooks/wake.md` に、通知を呼ぶターンの 2 種類と、置いてあるオーナー待ちでは呼ばないことを言う決まりがある。`watch.md` の知らせ方の行が、その決まりを指す。証拠: `tests/run tests/package.sh` の出力と、3 つのファイルの該当の行。
7. `docs/operate.md` に、決めたこと 10 の 6 つとリスクの 2 つを書いた節があり、`docs/contract.md` の §11 に、キーの行がある。証拠: 2 つのファイルの該当の節。
8. オーナーが見る（`manual`）。実装がセルに当たったあと、オーナーがキーを書いて commit し、Chief of Staff を起動し直す。見るのは 4 つである。スマホのアプリの一覧に、決めたこと 8 の名前のセッションが出る。アプリか Duet から 1 通送ると、Chief of Staff が答える。Chief of Staff をその場で再開したあとも、一覧のセッションは増えず、同じセッションで話せる。PC に触らずにいる間に担当の報告が届くと、Chief of Staff が動いたことが、アプリの会話に出る。見るのは、当てたあとのいつでもよい。セルの作り直しは要らない。
9. `go test ./...` と `tests/run --changed` が通る。
10. この課題で実装が済んだ決定の索引の行に、まだ実装していない が残っていない。証拠: `bash tests/adr-index.sh --pending 0095 6 7 8 9 10` の出力（終了コード 0）。

## 価値の仮説

1. 誰の何が変わるか: オーナーが、PC の前にいないときも、スマホの Duet か Claude のアプリから、Chief of Staff に指示し、呼んでいるオーナー待ちに気づいて答えられる。
2. 見る信号: 信号の記録（[contract.md](../contract.md) §15）ではなく、次の 2 つである。1 つ目は、オーナーの答えである。離れた側から届いた文は、記録の上で見分けられないので（事実 5・6）、数えられない。2 つ目は、開発セルの Chief of Staff のセッションの記録で、通知の道具を呼んだ回数である。
3. 見る日: 2027-01-12。[ADR-0090](0090-three-days-away.md) の観察の見る日と同じ日に置く。その観察が延びても、この観察は延ばさない。
4. 誰が要るか: オーナー。スマホと Duet で使い、見る日に 3 つの問いに答える。
5. 効いたとどう分かるか: 見る日に、開発セルの Chief of Staff が、オーナーに次の 3 つを 1 問ずつ聞き、答えを観察の課題の報告に書く。
   - 「2026-12-25 から 2027-01-11 の間に、PC の前にいないときに、Duet かアプリから Chief of Staff に指示したか、判断待ちに答えた日が、3 日以上あったか」。当たりは「あった」である。
   - 「スマホへの通知は、多すぎなかったか」。当たりは「多すぎなかった」である。数も添える。観察の担当が、実装がセルに当たった日の次の日から、見る日の前の日までの、Chief of Staff のセッションの記録で、道具 `PushNotification` の呼び出しを数え、1 日あたりの回数を出す。引用や例に出る語は数えず、道具の呼び出しの記録だけを数える。見る日に、実装が当たってから 7 日たっていなければ、この問いは聞かず、1 つ目だけで読む。
   - 「Chief of Staff を経ずに、kanban を外から読みたかった場面が、何回あったか」。この答えは、当たりの条件にしない。3 回以上なら、Chief of Staff が、MCP サーバーのテーマを Chief Engineer に渡す。
   1 つ目と 2 つ目の両方が当たりなら、当たった（`hit`）と読む。
6. 何があれば止めるか: 3 つある。1 つ目の答えが「無かった」なら、オーナーがキーを消し、起動の行の仕組みは残す。2 つ目の答えが「多すぎた」なら、通知の文（決めたこと 9）を直すかを、オーナーと Chief Engineer が決める。離れた側から届いた文で、フックが動かなくなったら（Claude Code のバージョンが上がって事実 7 が変わったら）、オーナーがキーを消す。dispatcher の通知が届かなくなるからである。

## 依頼書に切る案（PR の計画の形。1 件が課題 1 つと PR 1 本。切るのは Chief of Staff）

決定の記録は、この文書の PR が足す。課題には切らない。実装の課題には、kanban の行 `from-use` を付ける（決めたこと 14）。

1. **Chief of Staff を、プロジェクトごとに選んで Remote Control につなげるようにする。**
   1. 何が変わるか: `project.json` に `chief_of_staff.remote_control` を書いたプロジェクトの Chief of Staff が、Remote Control つきで起動し、再開のあとも続く。Chief of Staff は、決めた線でだけスマホへ通知する。オーナーの手順が `docs/operate.md` にある。
   2. 触る場所: `schema/project.schema.json`、`internal/delegate/project.go`、`internal/terminal/terminal.go` と、その検査、`internal/cli/leaves.go`、`docs/commands.md`、`image/completions/andon`、`tests/schema.sh`、`package/templates/chief-of-staff.md`、`internal/chiefofstaff/chiefofstaff.go` と、その検査、`internal/tools/templates_test.go`、`tests/andon-chief-of-staff.sh`、`package/skills/chief-of-staff/SKILL.md` の原則 4、`package/skills/chief-of-staff/playbooks/wake.md` と `watch.md`、`tests/package/` の該当の節、`docs/contract.md` の §11、`docs/operate.md`、この ADR の索引の 6 から 10 の行。
   3. 依る相手: 無し（main から出す）。
   4. 証拠にする受け入れ条件: 1 から 10 の全部。
   5. 見込み: 中。
   6. オーナーがマージするパスを含むか: 含む（`image/completions/andon` と、`package/templates/**` と、`package/skills/**`。開発セルの条件表の上書きは `image/**` を下げていないので、開発セルでも、オーナーのマージに回る）。
   7. この件で実装が済む決定: 6・7・8・9・10。

分けない理由: command を足すと `image/completions/andon` が変わるので、command の変更も、template と skill の変更も、オーナーがマージするパスを含む（事実 29）。分けると、オーナーのマージが 2 回になる。template の行は command に依り、行を字面で読む 2 つの所（事実 28）は template の行と一緒に直すので、互いに依らない変更でもない。テストを除いた行数は、1,000 行に届かない見込みである。

PR を出さないものが 2 つある。どちらも、開発セルの Chief of Staff の手である。

- 価値の仮説の観察を、見る日の課題として置く。依頼書に、価値の仮説の 2 と 5 の問いと数え方を写す。
- 下のオーナーの手作業を作る。

オーナーの手作業は、次の 2 つである。

- **試しを始める。** してほしいこと: Chief of Staff の端末で `/remote-control` を打つ。Duet かアプリから、Chief of Staff に 1 通送る。Chief of Staff がその場で再開されたら、`/remote-control` を打ち直す。確かめに使った 2 つのセッション（名前が `andon-rc-check` で始まる）は、アプリの一覧から消してよい。手順の正: この ADR の決めたこと 13。済んだかの確かめ: 無し（スマホに届いたかは、セルの中から見えない）。束に入れるか: 入れない。
- **常設にする。** してほしいこと: 実装がセルに当たったあと、`projects/<slug>/project.json` の `chief_of_staff` に `"remote_control": true` を書いて commit し、Chief of Staff を起動し直す。スマホのアプリで通知を許し、Chief of Staff の端末の `/config` で、「Claude が決めたときに送る」通知を入れる。受け入れ条件の 8 を見る。手順の正: `docs/operate.md` の節（実装の PR が書く）と、受け入れ条件の 8。済んだかの確かめ: セルの repo で `jq '.chief_of_staff.remote_control' projects/<slug>/project.json` を打ち、`true` と出る。束に入れるか: 入れない（開発セルは、作り直さずに当たる）。実装の PR がマージされるまで、置いておく。

この設計が生むオーナーの手作業は 2 個である。実装の PR のマージは、マージの依頼として届くので、数に入れない。見る日に 3 つの問いに答えることは、Chief of Staff が問いとして置くので、数に入れない。使うセルで選ぶことは、オーナーが使うセルごとに決める手で、数に入れない。

## 開いている問い（残った問い。決断の種類つき）

無し。

## 出典

- オーナーの発言 2026-12-25（Chief of Staff との会話と、Chief Engineer の入口の 4 問と、確かめの 2 問と、届いた文の扱いの答え）。
- repo の中の文書: [ADR-0019](0019-cos-input-box.md)、[ADR-0042](0042-owner-waits-do-not-stop-the-line.md)、[ADR-0043](0043-lamp-lights-on-owner-waits.md)、[ADR-0062](0062-later-owner-waits.md)、[ADR-0064](0064-tray.md)、[ADR-0078](0078-worker-does-not-grow-verify-map.md)、[ADR-0082](0082-resume-in-place-and-kept-herdr-core.md)、[ADR-0090](0090-three-days-away.md)、[ADR-0091](0091-use-driven-line.md)、[contract.md](../contract.md) §11、`package/templates/chief-of-staff.md`、`package/skills/chief-of-staff/SKILL.md`、`package/gate.json`、`internal/chiefofstaff/chiefofstaff.go`、`tests/commands.sh`。
- 外の文書（2026-12-25 に読んだ）: Remote Control https://code.claude.com/docs/en/remote-control.md 、モバイル https://code.claude.com/docs/en/mobile.md 、Claude Projects https://code.claude.com/docs/en/claude-projects.md 、セッションの間の文 https://code.claude.com/docs/en/cross-session-messaging.md 、Channels https://code.claude.com/docs/en/channels.md 、セッションの共有 https://code.claude.com/docs/en/share-sessions.md 、データの扱い https://code.claude.com/docs/en/data-usage.md 、コネクタ https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp 、Claude Duet https://claude.com/resources/articles/claude-duet 。
- 実物での確かめ（2026-12-25。Claude Code 2.1.358。確かめ用のセッションを、セルの空のフォルダで 2 つ起動した）: 事実 4 から 11 と、20。
