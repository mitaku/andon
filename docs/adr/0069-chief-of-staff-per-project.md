# ADR-0069: Chief of Staff はプロジェクトごとのままにし、プロジェクトが複数あるセルの穴を塞ぐ（仕様・設計。2026-12-02）

- 状態: **決定（2026-12-02）**。オーナーは 2026-11-30 に範囲と決めたこと 4 を選び、2026-12-02 に決めたこと 7 を選んで、全体を「決めた」と言った。
- 主題: [ADR-0031](0031-cell-chief-of-staff.md)（Chief of Staff をセルに1人にする提案）を取り下げ、Chief of Staff をプロジェクトごとに置く今の形を正にする。そのうえで、プロジェクトが複数あるセルで残る穴を塞ぐ。
- 語は [design.md](../design.md) §0.1。セルとセルの repo の定義は [ADR-0029](0029-factory-place-and-mechanism.md)。
- この文書の語: 「接頭字」は、課題の id の頭の字（`A-0001` の `A`）を指す。

## 決定の索引

| # | 何を決めたか | 今の正 | 守るもの | 今 |
|---|---|---|---|---|
| 1 | ADR-0031 を取り下げ、Chief of Staff はプロジェクトごとに1人のままを正にする | `docs/adr/0002-herdr-spaces.md` | 検査 | 生きている |
| 2 | 作業フォルダ・委譲・並行の上限・課題の指し方・予約キーを信じる相手は、今の形のままにする | この ADR | 記録 | 生きている |
| 3 | `andon project create` は、セルの中に同じ接頭字のプロジェクトがあると断る | `internal/create/create.go` | 検査 | 生きている |
| 4 | `andon triage apply` は、集めたあとに置き場から消えた memory の判定を飛ばして、残りを適用する | `internal/triage/apply.go` | 検査 | 生きている |
| 5 | wiki の書き手は、各プロジェクトの Chief of Staff のままにする | `package/skills/chief-of-staff/playbooks/wiki.md` | 文 | 生きている |
| 6 | プロジェクトをまたぐ依頼は今の決まりのままにし、command を足さない | `package/skills/chief-of-staff/playbooks/triage.md` | 文 | 生きている |
| 7 | セルの根の `.claude/skills/` と `.claude/agents/` をセル専用の置き場にし、根の `.claude/rules/` は deny で塞ぐ | `package/skills/chief-of-staff/playbooks/skills.md` | 検査 | 生きている |
| 8 | セルに1つのものとプロジェクトごとのものを、運用の文書に表で書く | `docs/operate.md` | 文 | 生きている |

## 問題（オーナーの言葉で。言い直しの段落）

オーナー（2026-11-19）: 「CoSをプロジェクト毎にすべきかHomeRepoに一人にするべきか悩んでいる」。オーナー（2026-11-30）: この提案を Chief Engineer に渡し、決定にするか取り下げるかを詰める、と決めた。

言い直し（オーナーが 2026-11-30 に同意した）: 2026-11-19 にオーナーは、Chief of Staff をプロジェクトごとに置く今の形をやめて、セルに1人にする向きを選んだ。確定は、セルの根で走る Chief of Staff に設定と指針がどう読まれるかの実測のあとに回した。その実測は終わっている。今回決めるのは、この提案を決定にして実装へ進めるか、取り下げて今の形を正にするかである。困りごとは、提案のままの文書が 11 日残り、そのあいだの設計が「どちらに決まっても使える」と両方をにらんで書かれ続けていることである。

モデル: 調べなかった（課題の状態の定義も、状態を動かす command の順も、自動で動く部品の順も変えない。変えるのは、プロジェクトを作るときの断りと、トリアージの適用が消えた memory を飛ばすことである）

## 読んで分かった事実（2026-11-30。main `80419bb7` と、Andon を開発しているセルで確かめた。2026-12-02 に main `eb051788` で、事実 3・8・11・12 のコードが変わっていないことを確かめ直した）

1. Andon を開発しているセルはプロジェクトが1つで、Chief of Staff は1人で動いている。プロジェクトが2つ以上あるセルは、オーナーの手元に今は無い。オーナーは作る予定があると答えた（2026-11-30）。
2. セルの根で走る Chief of Staff の実測（2026-11-20。Claude Code で、偽のセルで 13 回、本物のセルで 2 回）。
   - セルの根の `.claude/` に置いた `settings.json`・skills・agents は、`.worktrees/` の下の担当には届かない。探す範囲が worktree の根で止まるためである。
   - セルの根の `.claude/rules/` と、根の `CLAUDE.md`・`AGENTS.md` は、担当にも届く。根の `CLAUDE.md` があると、担当の repo の `AGENTS.md` が読まれなくなる。
   - Chief of Staff を根へ移すと、`projects/<slug>/AGENTS.md` と `projects/<slug>/.claude/skills` は、起動では読まれず、そのフォルダのファイルを読んだときにだけ読まれる。`projects/<slug>/.claude/agents` は起動の `--add-dir` でだけ読まれる。`projects/<slug>/.claude/settings.json` はどの道でも読まれない。
   - 作業フォルダが課題のフォルダ（`projects/<slug>/kanban/issues/<id>/`）の役は、根の `.claude/` の skills・agents・rules を読む。
3. 根の `CLAUDE.md` と `.claude/CLAUDE.md` への書き込みは、2026-11-19 に `package/settings.json` の deny で塞いである。根の `.claude/` のほかのパスを断る行は無い。Go のコードに、根の `.claude/` へ書く所は無い。
4. [ADR-0053](0053-command-system.md) の決めたこと 3・4・6・20 で、andon の葉はセルのどこで打っても動くようになった。プロジェクトは `--project`、`KANBAN_ROOT`、今いるフォルダ、「セルに1つだけ」の順で決まる。プロジェクトが1つのセルでは、根で `andon open` を打つとその Chief of Staff が開く。プロジェクトが2つ以上あるセルの根で `--project` を省くと、プロジェクトの要る葉は終了コード 2 で断る。断らないのは、プロジェクトが無くても動く葉（`file publish`・`tray status`）と、フックの葉と、全部のプロジェクトを回る `dispatcher run` である。kanban の CLI に `--project` は無い。
5. 2026-11-19 よりあとに決めた 11 本の ADR が、Chief of Staff と設定がプロジェクトごとにあることを前提にしている。

   | ADR | プロジェクトごとを前提に決めたこと |
   |---|---|
   | [0041](0041-delegation-cap-out-of-command.md) | 課題を名指ししたマージの委譲を、プロジェクトの `project.json` に置く |
   | [0042](0042-owner-waits-do-not-stop-the-line.md)・[0065](0065-owner-waits-never-stop-launch.md) | 担当の並行の上限は `project.json` の `chief_of_staff.parallel` で、kanban ごとに数える |
   | [0043](0043-lamp-lights-on-owner-waits.md) | オーナー待ちを読む mod は、動いている Chief of Staff の端末のラベル `project` からプロジェクトを引く |
   | [0044](0044-owner-digest.md) | ダイジェストの送り先はプロジェクトごと。複数のプロジェクトを1通に束ねない |
   | [0047](0047-idle-slots-run-upkeep.md) | 空きを見るのは kanban ごと。間隔も `project.json` |
   | [0059](0059-board-leaves-old-done-to-history.md) | ボードの mod はプロジェクトを指して読む |
   | [0060](0060-otel-trace.md) | トレースを止める設定は `project.json`。セルの `andon.toml` に置く案は捨てた |
   | [0061](0061-knowledge-factory.md) | Andon の repo を持たないプロジェクトの申告は、Andon のプロジェクトの Chief of Staff へ渡す |
   | [0062](0062-later-owner-waits.md) | 置いておく印は kanban ごと |
   | [0064](0064-tray.md) | Cloudflare の tray へ送るかは、プロジェクトごとに選ぶ |

6. Chief of Staff を根で1人にするときに直す所を数えた。slug か端末のラベル `project=` をキーにしている所は、Go でおよそ 9 から 12 ファイル、40 から 50 か所ある（`internal/chiefofstaff`・`internal/open`・`internal/dispatcher` の `drain.go`・`wait.go`・`rewake.go`・`internal/otel` など）。Herdr App の mod は 3 つ（`inbox`・`waiting`・`andon`）、Chief of Staff の skill は 4 ファイルが当たる。
7. Chief of Staff のフックの葉 3 つ（`andon dispatcher drain`・`wait`・`rewake`）は、自分の端末のラベル `project=` から kanban を1つだけ引く。kanban の CLI は作業フォルダから kanban を探す。今は、Chief of Staff の作業フォルダが `projects/<slug>/` であることが、どの kanban に書くかを決めている。
8. `andon project create` は、接頭字の形（英大文字で始まる英大文字と数字）だけを見る。ほかのプロジェクトの接頭字は読まない。接頭字の既定は、slug を `-` で区切った頭文字である（`internal/create/create.go` の `DefaultPrefix`）。`site` と `shop` を既定で作ると、どちらも `S` になる。
9. kanban の CLI は、`/`・`\`・`:` の無い1語ならどの接頭字も受ける。`config.yaml` に `prefix` の行が無ければ `W` と読む。`kanban init` を直に打つときの既定も `W` である。
10. wiki は、片付けた課題の記録を `raw/<id>/` に写す（`package/skills/chief-of-staff/playbooks/wiki.md`）。置き場の名前は課題の id だけで、プロジェクトを持たない。接頭字が重なるセルでは、2つのプロジェクトの写しが同じ置き場に当たる。
11. `andon triage collect` は、どのプロジェクトの kanban で打っても、セルの memory の全件を項目にする（`internal/triage/triage.go` が置き場を `MemoryDir()` で決め、プロジェクトで絞らない）。トリアージのルーチンの例は、毎朝 9:07 に回る（`package/templates/routines/triage.yaml`）。プロジェクトが2つあるセルで同じ例を写すと、2つのトリアージが同じ時刻に同じ memory を拾う。
12. `andon triage apply` は、判定の key が今の項目にも自分の kanban の記録にも無いと、何も書かずに止まる（`internal/triage/apply.go` の「key が収集項目・記録に無い」）。先に適用した kanban が memory のファイルを消すと、あとの kanban の適用は、その memory の判定が1件でもあれば丸ごと止まり、`collect` からやり直しになる。同じ memory が2回適用されることは無い。
13. memory の本文が何を名指すかを、Andon を開発しているセルのトリアージの記録 24 回分で数えた。本文のある memory の項目は 116 件あった。112 件が課題の id を名指していた。4 件は repo の名前だけを名指していた。どちらも名指さないものは 0 件だった。
14. memory の量の通知は、セルに1通である（[dispatcher.md](../dispatcher.md) §2.11）。巡で先に回った kanban の待ちに積む。
15. wiki は `git -C /workspace commit --only -- wiki` で commit する（`playbooks/wiki.md`）。取り込みのたびに、目録 `index.md` と時系列 `log.md` を書く。Chief of Staff が複数いると、同じ作業の木の `wiki/` に複数の書き手が書き、この 2 つのファイルには毎回どの書き手も当たる。
16. プロジェクトをまたぐ依頼は、Chief of Staff が相手の Chief of Staff へ印つきの文を送る決まりである。受け手はその文をオーナーの承認として扱わない（`package/skills/chief-of-staff/SKILL.md` の原則 5 と 10、`playbooks/triage.md` の「ほかのプロジェクトへの委譲」）。トリアージも、Andon の skill とパッケージの直しを、Andon のプロジェクトの Chief of Staff へ渡す依頼にする（閉じ方 `delegated`）。
17. 判断待ちの一覧と行燈と tray は、プロジェクトが複数あってもセルで1つの面にまとまる。mod `inbox` は、動いている Chief of Staff の端末ごとに `andon waiting list --json --project <slug>` を呼んで並べる。行燈は全部のプロジェクトを合わせて1つである（[ADR-0045](0045-stream-deck-lamp.md)）。ローカルの tray はセルに1つである（ADR-0064）。
18. 委譲のうち、コードが読んで止めるのは `merge` だけである。`deploy`・`publish`・`irreversible`・`external-requests`・`profile`・`package-update`・`line-change` を読むコードは無く、Chief of Staff が通知に添えられた委譲を読んで守る。
19. kanban の予約キー（マージの扱い・レビューの要否など）は、その kanban の `config.yaml` に書いてある Chief of Staff の端末が書いたときだけ信じる（`internal/ledger/ledger.go` の `Trusted`）。
20. skill とサブエージェントの今の置き場は 3 つある。セルの `local/gh-skills.txt` に書いた GitHub の skill は、boot が HOME の置き場に入れ、Codex を含むセルの全部の役に届く（[ADR-0038](0038-statechart-in-chief-engineer-design.md) 決めたこと 11）。`projects/<slug>/.claude/` の skills と agents は、そのプロジェクトの Chief of Staff が読む（ADR-0004 決めたこと 1。書くのは Chief of Staff とオーナー）。セルに固有の指針の文は `AGENTS.local.md` で、全部の役が読む。プロジェクトをまたいで Chief of Staff が使う skill を、セルの中に書いて置く場所は無い。`package/settings.json` の deny に `projects/*/.claude/` を断る行は無く、担当の道具もそこへ書ける。

## 前提（同意済み。番号）

オーナーが 2026-11-30 に同意した。2 は、オーナーの答えで置き換えた。

1. 今ある問題は、提案が決まらないまま残っていることである。Andon を開発しているセルで、Chief of Staff が複数いて困っていることは無い。
2. プロジェクトが2つ以上あるセルは、オーナーの手元に今は無いが、作る予定がある。
3. 今回、決定か取り下げのどちらかに決める。何もしなければ、提案は残り続け、これからの設計も両方をにらんで書くことになる。
4. プロジェクトが1つのセルでは、今の仕組みのままで、セルに Chief of Staff が1人になっている。1つのプロジェクトは複数の repo を持てるので、repo をまたぐ仕事は1人の Chief of Staff が受け持てる。
5. 決定にする場合は、動いているセルの移行が要る。取り下げる場合は、セルの移行は無い。
6. セルは信頼の境界ごとに1つ立てる（ADR-0029 決めたこと 1）。セルの中のプロジェクトは、同じコンテナと同じ資格情報を使う。

## 決めたこと（番号・日付・誰が決めたか・理由・捨てた案。あとから覆したら上書きせず下に足す）

1. **2026-11-30 ADR-0031 を取り下げる。Chief of Staff は、プロジェクトごとに1人のままを正にする。**（オーナーが決めた。Chief Engineer の推奨も同じだった）
   [ADR-0002](0002-herdr-spaces.md) 前提 8 と決めたこと 10、[ADR-0004](0004-project-layout.md) 前提 3 と決めたこと 1 は覆さない。ADR-0031 の状態行は `覆された → ADR-0069` にする。ADR-0031 の向きは、2026-11-19 にオーナーが選んだが確定していなかった。用語集の「プロジェクト」と「Chief of Staff」の定義（Chief of Staff はプロジェクトに1人）は、今の文のままにする。
   理由: 3 つある。Chief of Staff の作業フォルダがプロジェクトであることは、どの kanban に書くかの取り違えを仕組みで防いでいる（事実 7）。根で1人にすると、kanban の command を打つたびにプロジェクトを指すことになり、指し間違えると別の kanban に書く。プロジェクトごとにコンテキストが分かれていることは、通知の量に対する守りになっている。Andon を開発しているセルの Chief of Staff は、1つのプロジェクトだけで 250 ターンを超えている。2026-11-19 の時点でオーナーの負担だった「答える相手が分かれている」は、そのあとにできた判断待ちの一覧と行燈と tray で、セルに1つの面にまとまった（事実 17）。
   捨てた案:
   - **決定にして、根で1人にする**: 話す相手が1人になり、またぐ依頼と wiki と memory の世話を同じ相手に頼める。移行は、プロジェクトが複数あるセルがまだ無い今が一番軽い。捨てた理由は上の 3 つと、直す所の多さ（事実 6）と、そのあとの 11 本の ADR の前提が変わること（事実 5）である。
   - **取り下げて、文書だけ直す**: 予定のセルを作った日に、接頭字の重なりと、トリアージの適用のやり直しがそのまま出る。
   - **「セルにプロジェクトは1つにし、増やすのは repo」を勧めにする**、**2つ目のプロジェクトを機械が断る**: オーナーの予定（前提 2）と食い違うので、範囲の問いに出す前に外した。
   引き受けるもの: プロジェクトが複数あるセルでは、オーナーが話す Chief of Staff の端末がプロジェクトの数だけある。またぐ依頼は Chief of Staff どうしが文で渡し、渡った先で承認が要る所はもう一度聞かれる。これが実際に負担になるかは、予定のセルを動かして見る（価値の仮説）。

2. **2026-11-30 ADR-0031 のほかの向きと開いている問いは、今の形のままにする。**（Chief Engineer が決めた。1 の帰結）
   - 向き 2（プロジェクトごとに代わる役を置かない）: Chief of Staff がプロジェクトごとにいるので、問いが無くなる。
   - 向き 3（作業フォルダは根）: 作業フォルダは `projects/<slug>/` のまま。`andon open [slug]` はプロジェクトの Chief of Staff を開く。
   - 向き 4 と開いている問い 2（委譲の一部をセルに1つにする）: 委譲は、どの項目もプロジェクトごとの `project.json` のまま。セルに1つの委譲は作らない。
   - 向き 5（セルの中のプロジェクトどうしに信頼の境界は無い）: 新しい決定にしない。同じコンテナと資格情報を使うこと（前提 6）は事実として変わらない。予約キーは、その kanban の Chief of Staff の端末が書いたときだけ信じる今の形（事実 19）のままにする。
   - 開いている問い 3（並行の上限の数え方）: プロジェクトごとに数える。ADR-0042 決めたこと 9 の細部と ADR-0047 決めたこと 4 が、kanban ごとに数えると決めている。
   - 案 6 と開いている問い 4（課題の取り違えを機械で止める）: 課題を `<slug>/<id>` の形で受ける口は足さない。接頭字を重ねないことは、決めたこと 3 で採る。
   理由: 機械が止めない委譲の項目をセルに1つにする案は、1人の Chief of Staff が広いプロジェクトの感覚で狭いプロジェクトの操作を進めることを防ぐためのものだった。Chief of Staff がプロジェクトごとなら、通知に添えられる委譲は自分のプロジェクトのものだけで、取り違えが起きない。`<slug>/<id>` の口は、根で打つ1人の Chief of Staff が kanban を取り違えないためのものだった。今は作業フォルダが kanban を決め、根で `--project` を省いた葉は断られる（事実 4）。
   捨てた案: `<slug>/<id>` の口だけ足す（指し方が2つになる。使う役がいない）。

3. **2026-11-30 `andon project create` は、セルの中に同じ接頭字のプロジェクトがあると断る。**（範囲はオーナーが決めた。形は Chief Engineer が決めた）
   理由: 課題の id は kanban の中でだけ一意で、どのプロジェクトかを持たない。オーナーへの文も報告も id で課題を指すので、接頭字が重なると、id だけではどのプロジェクトの課題か分からない。wiki は課題の記録を id だけの名前の置き場に写すので、重なると2つのプロジェクトの写しが同じ置き場に当たる（事実 10）。
   細部:
   - 比べる相手は、セルの `projects/*/kanban/config.yaml` の `prefix` と、`projects/*/project.json` の `project.prefix` である。どちらかが同じなら断る。`prefix` の行が無い `config.yaml` は、kanban の既定の `W` として比べる。`project.json` は、commit の前の下書きも相手にするので、git の HEAD でなくディスクのファイルを読む。
   - 確かめは、何かを作る前に済ませる。`--repo` を付けたときの `ghq get` より前である。
   - 断るときは、重なった相手の slug と、`--prefix` で別の接頭字を渡す1行を stderr に出し、何も作らずに終了コード 1 で終わる。
   - 相手の `config.yaml` か `project.json` が壊れていて読めないときは、そのファイルの名前を出して断る。重なりを確かめられないまま作らない。
   - 端末で聞いているときは、重なった接頭字を受けずに聞き直す。示す既定が重なるときは、既定を示さずに聞く。
   - 端末でなく、既定の接頭字が重なったときも断る。既定を別の字に自動で替えない。
   - 今あるセルに既に重なりがあっても、ほかの葉は断らない。直すのはオーナーの手になる。
   捨てた案: 重なったら既定を自動で替える（`S2` のような、オーナーが選んでいない接頭字が id に残る）。`kanban init` と `kanban lint` でも重なりを見る（プロジェクトが複数あるセルがまだ無い。`andon project create` を通さずに `kanban init` を手で打つ道は、運用の文書に注意を書くだけにする）。

4. **2026-11-30 `andon triage apply` は、集めたあとに置き場から消えた memory の判定を飛ばして、残りを適用する。**（オーナーが決めた。出口で、反論のあとのこの形を選んだ。Chief Engineer の推奨も同じだった）
   memory を拾う範囲は変えない。どの kanban のトリアージも、今までどおりセルの memory の全件を拾う。量の通知の届け先（[dispatcher.md](../dispatcher.md) §2.11）も変えない。
   理由: プロジェクトが2つあるセルで起きるのは、同じ memory の二重の適用ではない。あとから適用する kanban が丸ごと止まり、`collect` からやり直しになることである（事実 12）。ルーチンの例はどの kanban も同じ時刻に回る（事実 11）ので、memory がある日は毎回起きる。先に適用した kanban が仕分けを済ませた memory は、あとの kanban が仕分ける必要が無い。その判定だけを飛ばせば、やり直しが要らなくなる。memory を拾う kanban を1つに絞る形は、その kanban がトリアージを回さないと memory が誰にも仕分けられずに残るので、採らない。
   細部:
   - 飛ばすのは、判定の key が `kind: memory` で、今の置き場に、同じ出どころ（ファイルの名前から作る `from`）の memory が無いものである。
     訂正（2026-12-05。実装と照らして直した）: 消えたかは `from` でなく、ファイルの名前で照らす。`from` はファイルの名前の使えない字を `-` に替えて作るので、`a b.md` と `a-b.md` のような別のファイルが同じ `from` になる。`apply` が飛ばすのは、判定の key が `collect` の出力（`items.json`）の項目にあり、その項目の `file`（置き場のファイルの名前）が今の置き場に無いものである。`from` は、key とその項目が合うかを確かめるのに使う。`file` を持たない項目と、置き場がフォルダとして無いときは飛ばさない（`internal/triage/apply.go` の `skipGoneMemory`。細かい条件は [contract.md](../contract.md) §15 の「トリアージの読み方」）。
   - 同じ名前のファイルが在って中身が違うとき（`collect` のあとに書き換わった）は、今までどおり何も書かずに止まる。
   - 飛ばした判定では、課題を足さず、閉じず、記録の項目にも入れない。記録と、適用のあとの要約に、飛ばした key の一覧を「ほかのトリアージが先に仕分けた memory」として残す。記録の形に欄を足すので、`schema/` と [contract.md](../contract.md) も直す。
     訂正（2026-12-05。実装と照らして直した）: トリアージの記録（`library/triage/*.json`）には `schema/` の schema が無い。記録の形の直しは [contract.md](../contract.md) だけで、欄 `memory_skipped` は §15 の「トリアージの読み方」に書いた。
   - `--dry-run` も同じに飛ばし、飛ばした key を出す。
   - 飛ばした結果、適用する判定が 0 件になっても、`apply` は通る。
   - 飛ばした memory の key を理由に引いているほかの判定（「memory の仕分けに任せた」で閉じた `remember` など）は、そのまま適用する。その memory は、先に適用した kanban が仕分けている。
   捨てた案:
   - **memory の本文が名指す課題の id の接頭字から、仕分けるプロジェクトを1つ引く**: memory の 97% は課題の id を名指している（事実 13）ので、引くことはできる。ただし、引かれたプロジェクトがトリアージを回さないと、その memory は残り続ける。量の通知も、どのプロジェクトへ届けるかを作り直すことになる。役が読む文にある例の id（`S-0003` など）を、同じ接頭字のプロジェクトのものと取り違える。プロジェクトが複数あるセルができて、二重に読む無駄が数で出てから、この案を土台に検討し直す。
   - **名前の順で先頭の kanban だけが、全件を拾う**（オーナーに範囲を聞いたときの言い方は、これに近かった）: 先頭のプロジェクトが使われなくなると、セルの memory が誰にも仕分けられない。ほかのプロジェクトの repo についての memory を、その repo に書けないプロジェクトが仕分けることにもなる。
   - **拾った memory をセルに1つの記録に控え、ほかの kanban は控えのあるものを飛ばす**: 記録が1つ増え、控えを外す時（適用のあと・トリアージをやめたとき）の決まりが要る。
   - **今のままにする**: memory がある日は、あとの kanban の適用が毎回止まる。
   引き受けるもの: 同じ memory を、2つの kanban のトリアージの担当がそれぞれ読んで判定する無駄は残る。ルーチンの時刻をプロジェクトでずらすと、先の適用が済んだあとに次が集めるので、無駄が減る。決めたこと 8 の文書に書く。

5. **2026-11-30 wiki の書き手は、各プロジェクトの Chief of Staff のままにする。**（Chief Engineer が決めた）
   wiki はセルに1つで、書くのは Chief of Staff だけ、という線は変えない。プロジェクトが複数あるセルでは、書き手は Chief of Staff の数だけいる。それぞれが、自分の kanban から出た元資料を写して取り込む。skill の文は変えない。
   理由: wiki に書く元資料は、kanban ごとに出る（片付けた課題の記録・オーナーの答え・トリアージの memory と申告）。課題の記録の置き場は、決めたこと 3 で重ならなくなる。memory は、先に適用した kanban の記録にだけ残る（決めたこと 4）ので、同じ memory を2人が写すことは無い。commit は `wiki/` だけを名指す形で、wiki の外のファイルは入らない。
   引き受けるもの: 取り込みは毎回 `index.md` と `log.md` を書く（事実 15）。2人の取り込みが重なると、同じ 2 つのファイルに当たり、片方の書き換えか commit が失敗して打ち直しになることがある。相手の書きかけのページが、自分の commit に入ることもある。プロジェクトが複数あるセルがまだ無いので、頻度は分からない。価値の仮説で見る。
   捨てた案: wiki を書くプロジェクトを1つに決める（ほかのプロジェクトの学びが、Chief of Staff どうしの依頼を通らないと wiki に入らなくなる）。wiki の書き込みに鍵を足す（wiki の手順に command が無く、鍵を持たせる所が無い）。

6. **2026-11-30 プロジェクトをまたぐ依頼は今の決まりのままにし、command を足さない。**（範囲はオーナーが決めた。Chief Engineer の推奨も同じだった）
   オーナーは片方の Chief of Staff に言う。その Chief of Staff は、相手の Chief of Staff へ印つきの文で渡す。受け手は、その文をオーナーの承認として扱わない。ほかのプロジェクトの kanban には書かない（事実 16）。
   理由: またぐ依頼がどれだけ起きるかの数が無い。Andon を開発しているセルでは起きる形になっていない。回数と、承認を聞き直された回数を、予定のセルで見てから決める。
   捨てた案: またぐ依頼を送る command を足す（`playbooks/triage.md` が消す条件に挙げている形。使う場面の数が無いまま作ることになる）。

7. **2026-12-02 セルの根の `.claude/skills/` と `.claude/agents/` を、セル専用の skill とサブエージェントの置き場にする。書くのは Chief of Staff とオーナーである。根の `.claude/rules/` は使わず、deny で塞ぐ。**（オーナーが決めた。Chief Engineer の初めの推奨は、根に `.claude/` を置かない形だった。オーナーの指摘を受けて、置き場にして書くのをオーナーだけにする形を推奨した。オーナーは、Chief of Staff も書ける形を選んだ。[ADR-0005](0005-cell-repo.md) の開いている問い 3 の答え）
   オーナー（2026-12-02）: 「セル的にはおいておいたほうが都合よかったりしないかな？セル専用のSKILLやエージェントを置けるし」。
   理由: Chief of Staff がプロジェクトごとにいる形（決めたこと 1）では、どの Chief of Staff にも共通の skill を、セルの中に書いて置く場所が無い（事実 20）。根の `.claude/` の skills と agents は、全部のプロジェクトの Chief of Staff に届く（事実 2）ので、その場所になる。根の `.claude/rules/` に置いた文は、担当とレビュアーにも届く。役が根に rules を作ると、1つのプロジェクトの指示がセルの全部の役に漏れる。セルの全部の役への指針は `AGENTS.local.md` が受け持っている。
   細部:
   - 届く相手は、各プロジェクトの Chief of Staff と、作業フォルダが課題のフォルダの役（repo を持たない課題の担当。トリアージ・振り返り・ダイジェストなど）である。担当・レビュアー・Chief Engineer は作業フォルダが repo の worktree なので、届かない。Codex で動く役にも届かない。全部の役に届かせたい skill は、今までどおり `local/gh-skills.txt` で入れる。
   - Chief of Staff が根に書くのは、プロジェクトをまたいで使う手順とサブエージェントである。1つのプロジェクトだけのものは、今までどおり `projects/<slug>/.claude/` に書く。
   - セルの repo で追跡する。ADR-0005 決めたこと 2 の直下の表に予約名 `.claude/` を足し、決めたこと 4 の「エージェントが commit してよい所」に `.claude/skills/` と `.claude/agents/` を足す。commit は、wiki と同じに置き場だけを名指す形（`git -C /workspace commit --only -- .claude`）で打つ。→ 実装（Chief of Staff の手引き `package/skills/chief-of-staff/playbooks/skills.md`）では、名指す置き場を `.claude/skills` と `.claude/agents` に絞った。`-- .claude` は、追跡しない `settings.local.json` と、書かない `CLAUDE.md`・`rules/` も commit に入れるためである。
   - `package/settings.json` の `permissions.deny` に `Edit(//workspace/.claude/rules/**)` を足す。根の `CLAUDE.md` と `.claude/CLAUDE.md` を断る今の 2 行は変えない。
   - 根の `.claude/settings.json` は、どの役にも読まれない（事実 2）。使わないと運用の文書に書く。断る行は足さない。
   - Andon のパッケージと `andon init` は、根の `.claude/` に何も置かない。
   - deny が止めるのは、Claude Code の道具と Bash のふつうの書き込みである。ファイルを自分で開く子プロセスと Codex は止まらない（ADR-0005 決めたこと 6 の「塞げる・塞げない」と同じ線）。オーナーが自分の手で根に rules を置くことも止まらない。
   引き受けるもの: deny は役を見分けないので、担当の道具も根の skills と agents に書ける。守るのは「担当は自分の worktree の中だけで働く」という文の決まりだけである。担当が根に skill を書くと、その説明が全部のプロジェクトの Chief of Staff のコンテキストに入る。同じ道は `projects/<slug>/.claude/` に今もある（事実 20）が、根では届く Chief of Staff が全部のプロジェクトに広がる。1つのプロジェクトの Chief of Staff が根に書いた skill も、ほかのプロジェクトの Chief of Staff に効く。
   捨てた案:
   - **根に `.claude/` を置かず、全部を deny で塞ぐ**（Chief Engineer の初めの推奨）: 置く理由は根で走る Chief of Staff に設定を読ませることだけだ、と見ていた。オーナーの指摘のとおり、共通の skill の置き場という理由がある。
   - **置き場にして、書くのはオーナーだけにする**（Chief Engineer の推奨だった）: 上の「引き受けるもの」の道が無い。オーナーがセルの中の Claude Code に根の skill を直に書かせられず、下書きを手で移すことになる。
   - **根の rules も使う**: 担当とレビュアーにも届き、プロジェクトの指示がセルの全部の役に漏れる。

8. **2026-11-30 セルに1つのものとプロジェクトごとのものを、[operate.md](../operate.md) に表で書く。**（Chief Engineer が決めた）
   プロジェクトが複数あるセルを作るオーナーが、何がまとまり何が分かれるかを1か所で読めるようにする。
   細部（表の中身。実装の課題が、書く時点のコードで確かめ直す）:

   | セルに1つ | プロジェクトごと |
   |---|---|
   | dispatcher | Chief of Staff とその端末 |
   | 行燈 | kanban と課題の id の接頭字 |
   | 判断待ちの一覧（mod `inbox` が全部の Chief of Staff の分を並べる） | 委譲と書いてよい repo（`project.json`） |
   | ローカルの tray | 担当の並行の上限と、空きを見る間隔 |
   | wiki（書き手は各プロジェクトの Chief of Staff） | ダイジェストの送り先 |
   | memory の置き場と、量の通知（1通） | トレースの設定と、Cloudflare の tray へ送るかどうか |
   | gate の条件表の上書き（`gate.local.json`） | トリアージと振り返りのルーチン |
   | 資格情報とコンテナ | プロジェクトの指針（`projects/<slug>/AGENTS.md`） |
   | セル専用の skill とサブエージェント（根の `.claude/`） | プロジェクトの skill とサブエージェント（`projects/<slug>/.claude/`） |

   表の下に、次の 5 つを1段落ずつ書く。またぐ依頼の渡し方（決めたこと 6）。どの kanban のトリアージも memory を拾い、先に適用した方が仕分けること（決めたこと 4）。トリアージのルーチンの時刻をプロジェクトでずらす勧め。`andon project create` を通さずに `kanban init` を手で打つときは、接頭字を自分で重ならないように選ぶこと（決めたこと 3）。根の `.claude/` の skills と agents が届く相手と、rules と `settings.json` を使わないことと、全部の役に届かせたい skill は `local/gh-skills.txt` で入れること（決めたこと 7）。
   捨てた案: README に書く（README は初めて読む人向けで、運用の細部は operate.md が持つ）。

## 比べた案（構造）

| | 取り下げて、今の形の穴を塞ぐ（選んだ） | 決定にして、根で1人にする | 取り下げて、文書だけ直す |
|---|---|---|---|
| 大きさ | 文書と、小さい実装の課題が 4 本 | Go がおよそ 40 から 50 か所、mod 3 つ、skill 4 ファイル、11 本の ADR の前提の直し、セルの移行 | 文書だけ |
| リスク | 話す相手が分かれていることが、予定のセルで負担になるかは、動かすまで分からない | 全部の kanban の通知が1人のコンテキストに混ざる。kanban の command の指し間違いが、別の kanban への書き込みになる | 予定のセルを作った日に穴が出る |
| 再利用するもの | 今の起動・フック・mod・skill の全部 | dispatcher の巡と、kanban ごとの控え | 今の全部 |
| 捨てるもの | ADR-0031 の向き | プロジェクトごとの委譲のうち機械が止めない項目、作業フォルダによる守り | ADR-0031 の向き |

## 反論で直したこと

別のコンテキストの読むだけのエージェントに「この設計を壊せ。証明できたものだけ返せ」と頼んだ（2026-11-30。オーナーが範囲を選んだあと、決めたことを見せる前）。設計が成り立たなくなる指摘は無かった。直したのは次のとおりである。

1. memory の案を作り直した。初めの案は、本文が名指す課題の id から仕分けるプロジェクトを1つ引き、量の通知も持ち分の多いプロジェクトへ届ける形だった。反論は、引かれたプロジェクトがトリアージを回さないと memory が残り続けること、通知が線の下に戻るまで1回なので次のプロジェクトへ出ないこと、通知を積む kanban がその巡で回らないと積まれないこと、絞りを `collect` だけに入れると適用と空きの数が食い違うことを、コードで示した。指摘を追う中で、今のコードでも二重の適用は起きず、起きるのは適用のやり直しであること（事実 12）が分かった。決めたこと 4 を、やり直しだけを無くす形に替えた。
2. 決めたこと 3 の細部を足した。`prefix` の行が無い kanban は `W` と読むこと、確かめを `ghq get` の前に置くこと、読めない相手は断ること、`project.json` はディスクのファイルを読むこと。届かない文（作ろうとしている slug のフォルダを相手にしない）は消した。
3. 決めたこと 3 の理由に、wiki の課題の記録の置き場が id だけの名前であること（事実 10）を足した。
4. 決めたこと 5 の「引き受けるもの」を書き直した。取り込みは毎回 `index.md` と `log.md` を書くので、2人の取り込みが重なると必ず同じファイルに当たる。
5. 決めたこと 7 の初めの案（根に `.claude/` を置かず、全部を塞ぐ）の言い方を直した。deny は Codex と子プロセスを止めないので、「エージェントが作れない」でなく「Claude Code の道具が作れない」と書いた。受け入れ条件に実測を足した。
6. 決めたこと 2 の引き方を直した。ADR-0031 の 6 は向きでなく案である。向き 5 を受ける行を足した。並行の上限を kanban ごとに数えると決めているのは、ADR-0042 決めたこと 9 の細部と ADR-0047 決めたこと 4 である。
7. 事実 4 と 8 の言い切りを直した。`--project` を省いても断らない葉があること、接頭字の既定は `-` で区切った頭文字であること。
8. 捨てた理由の誤りを直した。kanban の CLI は隣の kanban の `config.yaml` を読む。
9. 価値の仮説の信号を、オーナーが頼んだまたぐ依頼に絞った。トリアージの `delegated` が作る依頼は、仕組みが作る回数である。
10. 覆さずに注だけ足す過去の決定を書き出した。ADR-0053 の「やらないこと」の 2 行と、ADR-0005 の開いている問い 3 である。

## 出口でオーナーが選んで変わったこと

1. 決めたこと 4（2026-11-30）。入口の範囲の問いでは「memory の仕分けを1つの kanban に寄せる」と言っていた。反論のあとの形（適用が飛ばす）をオーナーに見せ、オーナーがそれを選んだ。
2. 決めたこと 7（2026-12-02）。Chief Engineer は「根に `.claude/` を置かない」を推奨した。オーナーは、セル専用の skill とサブエージェントを置けると指摘した。Chief Engineer は、今の置き場と届く相手を調べ直し（事実 20）、置き場にする形に推奨を直した。書く人は、オーナーが Chief of Staff も書ける形を選んだ。この形は、反論のエージェントには見せていない。届く相手は 2026-11-20 の実測に依るので、受け入れ条件 7 で今の Claude Code でも測り直す。

## やらないこと（範囲の外。理由）

- **Chief of Staff を根で1人にする実装。** 決めたこと 1。見直す条件は、価値の仮説の 6 に書いた。
- **プロジェクトをまたぐ依頼を送る command。** 決めたこと 6。
- **memory を仕分けるプロジェクトを1つに決めること。** 決めたこと 4 の捨てた案。
- **今あるセルの接頭字の重なりを見つけて直すこと。`kanban init` を手で打つ道を守ること。接頭字を途中で替えた kanban の古い id を見ること。** 決めたこと 3。プロジェクトが複数あるセルがまだ無い。
- **wiki の書き込みの鍵。** 決めたこと 5。
- **根の skill を、担当・レビュアー・Chief Engineer に届かせること。根の `.claude/` に書ける役を機械で見分けること。** 決めたこと 7。全部の役に届かせる道は `local/gh-skills.txt` にある。
- **デプロイ・公開・不可逆な操作を、機械が委譲を読んで止める仕組み。** ADR-0031 の「やらないこと」から引き継ぐ。事実 18 のとおり、読むコードは無いままである。別のテーマにする。
- **`project.json` の `chief_of_staff.review_when` をコードが読むこと。** ADR-0031 の「やらないこと」の最後の行のうち、今も残る分である。`parallel`・`idle_minutes`・`retro_every`・`triage_max_issues` は、そのあとコードが読むようになった。
- **セルに1つのダイジェスト。** ADR-0044 の「やらないこと」のまま。プロジェクトが増えたセルで通数が多いとオーナーが言ったら考える。

## 受け入れ条件（テストできる形。どの継ぎ目でテストするかを先に）

継ぎ目は、偽のセル（一時のフォルダを `ANDON_WORKSPACE` に向け、`projects/` の下にプロジェクトを置いたもの）の上の Go の検査と、`tests/package.sh` の節である。CI の go の job には kanban の CLI が無いので、kanban を打つ所は偽の kanban を PATH に置く。証拠は、走らせた command と出力のパスを報告に書く。前もって用意した出力と、確かめる継ぎ目を偽物に置き換えた検査は証拠にしない。

1. 接頭字 `A` のプロジェクト `a` がある偽のセルで、`andon project create b --prefix A` は終了コード 1 で終わり、stderr に `a` と `--prefix` を出し、`projects/b/` を作らない。`--repo` を付けても、repo を取りに行かない。`andon project create b --prefix B` は通る。証拠: `go test ./internal/create/...` の検査の名前と出力。（決めたこと 3）
2. 同じ偽のセルで、`andon project create apple`（接頭字を渡さず、端末でない）は、既定の `A` が重なるので 1 と同じに断る。証拠: 同上。（決めたこと 3）
3. `project.json` の `project.prefix` だけが `A` で kanban の無い `projects/a/` があるときも、1 と同じに断る。`config.yaml` に `prefix` の行が無い `projects/w/kanban/` があるとき、`--prefix W` を断る。相手の `config.yaml` が壊れているときは、そのファイルの名前を出して断る。証拠: 同上。（決めたこと 3）
4. 端末で聞く場合に、重なる接頭字を答えると聞き直され、重ならない接頭字を答えると通る。証拠: 同上（答えを差し込む今の検査の形で）。（決めたこと 3）
5. memory を 2 件置いた偽のセルで `collect` し、2 件に判定を書いたあと、1 件のファイルを消す。`andon triage apply` は通り、残った 1 件を適用して消し、消えていた 1 件では課題を足さず、記録に飛ばした key を残す。`--dry-run` も通り、飛ばした key を出す。2 件とも消したときも通る。証拠: `go test ./internal/triage/...` の検査の名前と出力。（決めたこと 4）
6. 5 と同じ形で、1 件のファイルを消さずに中身を書き換えると、`apply` は今までどおり何も書かずに止まる。証拠: 同上。（決めたこと 4）
7. `package/settings.json` の `permissions.deny` に `Edit(//workspace/.claude/rules/**)` がある。証拠: `bash tests/package.sh` の、その行を見る節の名前と出力。節は、行を消した写しで落ちることも同じ所で確かめる。加えて、次の 2 つを1回ずつ測る。証拠は、打った command と出力である。（決めたこと 7）
   - ADR-0005 決めたこと 6 と同じ測り方（使い捨ての HOME で、`/workspace` を一時のフォルダに置き換えた同じ規則を `--settings` で渡す）で、`.claude/` がまだ無いフォルダへの `.claude/rules/x.md` の書き込みが拒まれ、`.claude/skills/x/SKILL.md` と `projects/p/.claude/x.md` への書き込みが通る。
   - 偽のセル（セルの repo・`projects/p/`・repo の worktree を同じ形に組んだもの）の根の `.claude/skills/` と `.claude/agents/` に印の skill とサブエージェントを置く。`projects/p/` を作業フォルダにした `claude -p` の init の行には出て、worktree を作業フォルダにしたときは出ない。
8. [operate.md](../operate.md) に、決めたこと 8 の表と 5 つの段落がある。トリアージの skill の `memory` の項目の説明に、ほかのトリアージが先に仕分けた memory を `apply` が飛ばすことが書いてある。Chief of Staff の skill に、プロジェクトをまたぐ skill とサブエージェントは根の `.claude/` に、1つのプロジェクトだけのものは `projects/<slug>/.claude/` に書くことと、根の commit の打ち方が書いてある。証拠: 直した節の見出しと、`tests/run --changed` の出力。（決めたこと 4・7・8）

## 価値の仮説

1. 誰の何が変わるか: プロジェクトが複数あるセルを作るオーナーが、Chief of Staff をプロジェクトごとに置いたまま、接頭字の取り違えと、トリアージの適用のやり直しが無い形でセルを回せる。
2. 見る信号: オーナーの目視。数えるのは、予定のセルで、オーナーが頼んだ依頼が Chief of Staff どうしで渡った回数、渡した先で承認を聞き直された回数、トリアージの記録に残った飛ばした memory の件数、wiki の書き込みがぶつかった回数である。トリアージが作る依頼（`delegated`）は数えない。
3. 見る日: 2027-01-11。
4. 誰が要るか: オーナーと、オーナーが作るプロジェクトが2つ以上あるセル。
5. 効いたとどう分かるか: 予定のセルを 2 週間動かして、トリアージの適用が memory を理由に止まった回数が 0 回、同じ接頭字のプロジェクトが 0 組、オーナーが頼んだ依頼が Chief of Staff どうしで渡った回数が週に 2 回以下である。
6. 何があれば止めるか: オーナーが頼んだ依頼が Chief of Staff どうしで渡った回数が週に 5 回を超えた。または、オーナーが、話す相手が分かれていて困ると言った。そのときは、ADR-0031 を土台にして、根で1人にする形を新しいテーマで検討し直す。飛ばした memory が週に 10 件を超えたら、memory を仕分けるプロジェクトを1つに決める案（決めたこと 4 の捨てた案）を検討し直す。見る日に、プロジェクトが2つ以上あるセルがまだ無ければ、結果は「分からない」とし、セルができた日から 2 週間後に見直す。

## 依頼書に切る案（縦に薄く・依存だけ。切るのは Chief of Staff）

- S1. `andon project create` が接頭字の重なりを断る。`internal/create`、Usage と [commands.md](../commands.md)、[operate.md](../operate.md) §8。受け入れ条件 1〜4。依存なし。
- S2. `andon triage apply` が、消えた memory の判定を飛ばす。`internal/triage`、記録の形（`schema/` と [contract.md](../contract.md)）、トリアージの skill の `memory` の項目の説明、検証の skill の機能の地図。受け入れ条件 5・6 と、8 のうち skill の分。依存なし。
  訂正（2026-12-05）: 記録の形の直しは [contract.md](../contract.md) だけである。トリアージの記録に `schema/` の schema は無い（決めたこと 4 の細部の訂正）。
- S3. `package/settings.json` の deny に根の `.claude/rules/` を足し、`tests/package.sh` の節で守る。Chief of Staff の skill に、根の `.claude/` とプロジェクトの `.claude/` の書き分けと commit の打ち方を足す。[ADR-0005](0005-cell-repo.md) 決めたこと 6 の細部に1行足す。受け入れ条件 7 と、8 のうち Chief of Staff の skill の分。依存なし。
- S4. [operate.md](../operate.md) に、セルに1つのものとプロジェクトごとのものの表と 5 つの段落を書く。受け入れ条件 8 の残り。S1・S2・S3 のあと。
- S5. 観察。価値の仮説を見る。S4 のあと。

## 開いている問い（残った問い。決断の種類つき）

無し。

## 出典

- オーナーの発言 2026-11-19（ADR-0031 の「問題」に写してある）と 2026-11-30（上の「問題」と「前提」に写した）と 2026-12-02（決めたこと 7 に写した）。
- 取り下げる提案: [ADR-0031](0031-cell-chief-of-staff.md)。覆さずに残す決定: [ADR-0002](0002-herdr-spaces.md) 前提 8・決めたこと 10、[ADR-0004](0004-project-layout.md) 前提 3・決めたこと 1・6、[ADR-0005](0005-cell-repo.md) 決めたこと 2・4・6。注を足した所: ADR-0005 の決めたこと 2・4 と開いている問い 3（決めたこと 7 が、根の `.claude/` を予約名に足した）、[ADR-0053](0053-command-system.md) の「やらないこと」の 2 行（Chief of Staff をセルに1人にすること・接頭字の重なりを断ること）。
- そのあとの決定: [ADR-0020](0020-auto-memory-as-intake.md) 決めたこと 3〜5（memory の蒸留。変えない）、[ADR-0030](0030-triage-close-safety-net.md)、[ADR-0041](0041-delegation-cap-out-of-command.md)、[ADR-0042](0042-owner-waits-do-not-stop-the-line.md)、[ADR-0043](0043-lamp-lights-on-owner-waits.md)、[ADR-0044](0044-owner-digest.md)、[ADR-0045](0045-stream-deck-lamp.md)、[ADR-0047](0047-idle-slots-run-upkeep.md)、[ADR-0053](0053-command-system.md)、[ADR-0059](0059-board-leaves-old-done-to-history.md)、[ADR-0060](0060-otel-trace.md)、[ADR-0061](0061-knowledge-factory.md)、[ADR-0062](0062-later-owner-waits.md)、[ADR-0064](0064-tray.md)、[ADR-0065](0065-owner-waits-never-stop-launch.md)。
- コード（main `80419bb7`）: `internal/chiefofstaff/chiefofstaff.go`、`internal/open/open.go`、`internal/cli/project.go`、`internal/dispatcher/drain.go`・`wait.go`・`rewake.go`・`memory.go`、`internal/create/create.go`、`internal/triage/triage.go`・`collect.go`・`apply.go`・`memory.go`、`internal/ledger/ledger.go`、`internal/delegate`、`cmd/kanban/ledger.go`・`paths.go`、`package/host/inbox/main.js`、`package/settings.json`、`package/templates/routines/triage.yaml`、`package/skills/chief-of-staff/SKILL.md` と `playbooks/triage.md`・`playbooks/wiki.md`、`package/skills/triage/SKILL.md`。
- 実測: セルの根で走る Chief of Staff に設定と指針がどう読まれるかの調べ（2026-11-20。ADR-0031 の S1）。結果は事実 2 に写した。
