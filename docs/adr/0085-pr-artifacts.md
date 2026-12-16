# ADR-0085: PR の Artifacts に、検証・レビュー・変更の案内・画面の前後を出し、PR だけで変更の話が完結するようにする（仕様・設計。2026-12-16）

- 状態: **決定（2026-12-16。オーナーが決めた）**。実装は「依頼書に切る案」のとおり別の課題（切るのは Chief of Staff）。覆すときは新しい ADR を書き、この文書の状態を「ADR-NNNN で覆された」に変える。決めたこと 1 と 3 と 10 は、オーナーが入口と出口で決めた。ほかは Chief Engineer が決めた。
- 主題: GitHub の PR の Artifacts（public preview）に、Andon が何を、いつ、どう出すか。何を公開しないか。
- 語は [design.md](../design.md) §0.1。この文書で「Artifact」は、PR の Artifacts タブに出る Markdown か HTML の文書 1 つを指す。CI の成果物（Actions の artifact）は指さない。「会話欄」は [ADR-0058](0058-agents-stay-out-of-pr-conversation.md) と同じで、PR のコメントとレビューを指す。

## 決定の索引

| # | 何を決めたか | 今の正 | 守るもの | 今 |
|---|---|---|---|---|
| 1 | 紹介サイトの 5 つの例と検証の記録を出し、gate のコメントは今のまま残す | この ADR | 記録 | 生きている |
| 2 | Artifact は足すだけにし、PR の本文はそれだけで読める形に保つ。出せなくてもマージを止めない | `internal/dispatcher/publish.go` | 検査 | 生きている |
| 3 | Artifact は PR の本文と同じ扱いにし、委譲の `publish` を見ない。プロジェクトごとに止められる | `internal/prartifact/publish.go` | 検査 | 生きている |
| 4 | Artifact は「検証」「レビュー」「変更の案内」「画面の前後」の 4 つにする | `internal/prartifact/attach.go` | 検査 | 生きている |
| 5 | 出すのは `andon issue publish` だけで、dispatcher が lock を離したあとに別のプロセスで打つ | `internal/dispatcher/publish.go` | 検査 | 生きている |
| 6 | 「検証」は受け入れ条件と検査の記録から機械が作り、検査の出力は載せない | `internal/prartifact/render.go` | 検査 | 生きている |
| 7 | 「レビュー」は `findings.json` から機械が作り、指摘の文を書く任意の欄を足す | `internal/prartifact/render.go` | 検査 | 生きている |
| 8 | 「変更の案内」は、大きい変更と動きを変える変更で担当が書く。gate は求めない | `package/skills/worker/pr-artifacts.md` | 検査 | 生きている |
| 9 | 「画面の前後」は、画像の組から command が 1 枚の HTML に組む | `internal/prartifact/screens.go` | 検査 | 生きている |
| 10 | 外へ出す前に機械がセルの中の語を探す。案内は書いた時に断り、ほかの文は省いた印を残す | `internal/prartifact/scrub.go` | 検査 | 生きている |
| 11 | commit への結び付けは、その head について言えるものだけにする | `internal/prartifact/attach.go` | 検査 | 生きている |
| 12 | `gh api` で送り、拡張も GitHub MCP Server も足さない | この ADR | 記録 | 生きている |

## 問題（オーナーの言葉で。言い直しの段落）

オーナー（2026-12-16）: 「Andonはこちらに対応してほしい 私のユーザーは 有効にしてある。」「Artifactの紹介サイトにあるような例を元にArtifactを活用してPRの完成度（完結性）を高めたい」。

言い直し。Andon の PR は、開いただけでは話が完結しない。何をどう確かめたかの記録と、独立レビューが何を見つけて何を直したかは、セルの中にだけある。大きい変更では、どこから読めばよいかも差分から読み取るしかない。GitHub の紹介サイトは、画面の前後、性能の比較、構成図、コードの案内、レビューのまとめを例に挙げている。これを手本に、PR を開いた人が PR だけで、何が変わり、どう確かめ、何が残っているかを読めるようにする。

モデル: 調べなかった（課題の状態の定義も、状態を動かす command の順と断り方も、gate の判定も変えない。足すのは、判定の記録を読むだけの別のプロセスの書き込みで、kanban と dispatcher の lock を持たず、結果を誰も待たない）

## 読んで分かった事実（2026-12-16 に main `67961e94` で読み、確定の前に `19eaa951` までの差分を読んだ）

### 今の PR

直近にマージした 100 本（PR #934〜#1033）と、それを作った課題の記録を数えた。

1. **検査の記録は PR に無い。** gate が判定したのは 95 本である（残りの 5 本は Chief Engineer の文書）。受け入れ条件の行を持つのは 44 本で、行は 102 ある。そのうち 94 行に、検査を打った記録（command・終了コード・commit・出力）がある。受け入れ条件が無く記録だけあるのは 6 本で、合わせて 50 本に材料がある。残りの 45 本は、担当が本文に書いた要約だけである。
2. **レビューの中身は PR に無い。** 92 本が独立レビュー済みで、レビューの報告は 161 回分、指摘は 97 件ある。PR に出るのは gate のコメントの「済み（直す重さの指摘が残り 0 件・見送り 0 件）」の 1 行である。
3. **オーナーのマージに回ったのは 22 本である**（最後の gate のコメントが、自動でマージしてよい範囲の外だったもの）。
4. **例に当たる PR の数。** gate の数え方（`tests/` を除いた変更の行数）で 500 行以上の変更は 17 本、`model/` か `process/states/` を変えたものは 7 本で、どちらかに当たるのは 21 本である。300 行を線にすると 29 本になる。画面のファイルを変えたものは 5 本で、そのうちブラウザで開ける画面（tray）は 1 本、残りの 4 本は Herdr App の mod で、セルの中からは撮れない。タイトルで速さや軽さを狙うと言うものは 2 本である。
5. **会話欄は gate のコメントだけである。** 183 件あり、ほかのコメントとレビューは 0 件だった。

### 材料に混ざるセルの中の語

6. 検査の出力は、94 件のうち 48 件がセルのパスを、34 件が課題番号の形を含む。中央値は 3,484 字、最大は 509,319 字である。
7. 記録の command は、94 件のうち 11 件がセルのパスを含む。受け入れ条件の証拠の文は、102 行のうち 2 行が課題番号を含み、絶対パスを含むものは無い。ただし 13 行が `library/runs/2.log` のような記録のファイルを指す。
8. レビューの報告は、161 回分のうち 32 回分が課題番号を、4 回分がセルのパスを含む。`findings.json` は重さ・ファイル・行だけで、指摘の文を持たない。`report.json` の `acceptance[]` は条件の番号と証拠の文だけで、条件の文を持たない。
9. 2 回目からのレビューの報告は、前の指摘が直ったかを文で書くが、`findings.json` には残らない。次の回で 0 件になった指摘が、コードの直しでなく手順の書き足しで解消していた例が 1 件あった（PR #966）。`findings.json` と `report.json` の schema は、知らないキーを断る。読み手より先に書き手が新しいキーを書くと、gate はレビューが無いと読む。

### Artifacts の動き

GitHub の文書と、拡張 `github/gh-pr-artifact` v0.5.1 のソースと、実測用の private の repo の PR への書き込みで確かめた。試しに書いたものは全部消した。

10. `PUT /repos/{owner}/{repo}/pulls/{n}/artifacts/{name}` に `type`（`generic` は Markdown、`embedded_html` は HTML）・`body`・`commit_oid`（任意）を送る。セルの `gh` の今の認証（scope は `repo` など）のままで通った。1 回は 0.3〜0.5 秒である。
11. 同じ名前で送ると新しいバージョンになる。中身も commit も同じなら、バージョンは増えない。名前は日本語でよい。種類は後から変えられない（409）。
12. **大きさ。** 3.5 MB は通り、4 MB は 503「Artifact storage is temporarily unavailable」で断られた。上限は文書に書かれていない。
13. **既定の一覧は、今の head に結び付いたものと、commit に結び付いていないものだけを出す。** head が進むと、前の head のものは既定の一覧から消える（消されはしない）。
14. `commit_oid` に在りもしない commit を渡しても通る。GitHub は確かめない。
15. 閉じた PR にも、マージ済みの PR にも書ける。書いても PR の更新時刻は動かず、コメントも増えない。
16. 有効にするのは利用者ごとの設定である。有効にしていない人にはタブが無い。public の repo でも、認証なしの API は 401 だった。
17. 消せるのは Artifact ごとである。バージョンを 1 つだけ消す口は、文書にも拡張にも無い。
18. GitHub の見本の「Visual Diff」は約 1 MB の HTML で、画像を埋め込み、`<script>` を使っていない。HTML の中の JavaScript が動くかと、Markdown の Mermaid が図になるかは、API では確かめられなかった。
19. `andon issue merge` は kanban の lock を、それを打つ dispatcher の巡は控えの lock を持ったまま走る。Chief of Staff に通知を渡すフックは、控えの lock を 10 秒しか待たず、取れなければ何も出さずに通る（`internal/dispatcher/drain.go`）。
20. command を足す PR は、補完の `image/completions/andon` も作り直す。このパスはオーナーがマージする。担当の手引き（`package/skills/worker/SKILL.md`）は 41,642 字ある。[ADR-0084](0084-read-every-time-size-as-metric.md) は、毎回読む文の字数を、増えたら縮める指標にした。
21. 画像を Artifact に添える API は REST に無い。拡張は、PR の本文への添付と同じ口に画像を上げ、Markdown の中の参照をその URL に書き換える。

## 前提（番号）

範囲の問い（決めたこと 1）に添えてオーナーに示した。オーナーは異を唱えずに範囲を選んだ。

1. 困りごとの芯は、PR だけでは変更の話が完結しないことである。
2. 何もしなくてもラインは止まらない。
3. タブが見えない人がいるので、PR の本文はそれだけで読める形に保つ。
4. public の repo の Artifact は公開したものとして扱い、課題番号・セルのパス・秘密を載せない。
5. 利用者がすることは、自分のアカウントで preview を有効にすることだけにする。

## 検討した案

| 案 | 中身 | 大きさ | リスク | 捨てるもの |
|---|---|---|---|---|
| 担当が拡張で出す | 担当の手引きに `gh pr-artifact publish` の打ち方を書く | 手引きだけ。拡張を image に足す | 出し忘れと、セルの中の語の混入を止めるものが無い。レビューのあとに head が動くと、一覧から消えたままになる（事実 13） | 無し |
| gate の中で出す | gate がコメントと印を書く所で、Artifact も書く | gate に足す | 判定の部品が太る。書き込みの遅れが印を遅らせる | 無し |
| `andon issue merge` の最後で出す | 判定とマージのあとに、同じプロセスで送る | 下の案と同じ | 送る間、2 つの lock を持ち続け、Chief of Staff への通知が止まる（事実 19）。途中で返る道では出ない | 無し |
| 判定の記録を見て、別のプロセスが出す（選んだ） | dispatcher が、判定済みで未送の head を見つけ、lock を離したあとに `andon issue publish` を打つ | package を 1 つ、leaf を 2 つ、schema の任意の欄を 4 つ | 判定から数秒遅れて出る | 無し |
| GitHub Actions で出す | workflow が作って出す | workflow を repo ごとに置く | kanban の記録は CI から読めない | 検証とレビューの中身 |

選んだ案だけが、判定した head に結び付き、出す前に機械が中身を確かめられ、遅れと失敗が判定にも通知にも響かない。出し忘れは、次の巡が同じ見方で拾う。

## 決めたこと（番号・日付・誰が決めたか・理由・捨てた案。あとから覆したら上書きせず下に足す）

1. **2026-12-16 紹介サイトの 5 つの例（画面の前後・性能の前後・構成図・コードの案内・レビューのまとめ）と、検証の記録を出す。gate のコメントは会話欄に今のまま残す。対象はセルが扱う全部の repo にする。**（オーナーが決めた）
   理由: オーナーの目的は、例を手本に PR の完結性を高めることである。
   捨てた案: gate の判定も Artifact に移す（preview を有効にしていない人に、判定の理由が短い 1 行しか見えなくなる）。機械が作る 2 つだけにする（変更の中身の説明が今のままになる）。

2. **2026-12-16 Artifact は足すだけにする。PR の本文の 6 つの見出しと必須の節は変えず、本文だけで読める形に保つ。出せなくても、判定もマージも片付けも止めない。**（Chief Engineer が決めた）
   理由: タブが見えない人がいる（事実 16）。public preview で、仕様が変わることがある。
   捨てた案: 本文を短くして中身を Artifact に移す。画面の証拠を Artifact だけにする（gate は本文とコメントの添付を見ている）。
   細部: 画面の写しは今までどおり PR の本文にも添付する。状態の図も本文に残す。

3. **2026-12-16 エージェントが PR に書く場所に Artifact を足し、PR の本文と同じ扱いにする。委譲の `publish` の値を見ない。プロジェクトごとに `project.json` の `pr_artifacts: false` で止められ、書いていなければ出す。**（オーナーが決めた）
   覆す: ADR-0058 決めたこと 2（一部）
   理由: PR の本文も gate のコメントも、今 `publish` の値に依らずに書いている。Artifact の読み手は、その PR を読める人と同じか、それより狭い（事実 16）。ADR-0058 が「書く場所は PR の本文だけ」と決めたのは、会話欄をメンテナーの場所に保つためで、Artifact は会話欄に入らない（事実 15）。
   前の形との違い: Slack と Cloudflare の tray へ送る時は、オーナーが `project.json` に送り先を書いたことを go にしている（[ADR-0044](0044-owner-digest.md) 決めたこと 12、[ADR-0064](0064-tray.md) 決めたこと 14）。Artifact は、もう書き込んでいる PR の中に出るので、書かなくても出す側にする。
   捨てた案: `project.json` に書いたプロジェクトだけ出す（案件ごとに設定が要り、前提 5 に反する）。public の repo でだけ設定を求める（repo の見え方で出方が変わり、出ない理由が分かりにくい）。委譲の `publish` が `public` のときだけ出す（Andon 自身も `none` なので、どこにも出ない）。
   細部: `project.json` が読めなければ出さない。会話欄に書かない決まりは変えない。エージェントが `gh api` で直に Artifact を書くことはしない。

4. **2026-12-16 Artifact は 4 つにする。名前は「検証」「レビュー」「変更の案内」「画面の前後」で固定する。**（Chief Engineer が決めた）
   「検証」と「レビュー」は機械が作る。「変更の案内」は担当が書き、構成図と性能の前後もこの中に置く。「画面の前後」は担当が撮り、機械が組む。材料の無い Artifact は出さない。
   理由: 同じ名前で送ると上書きになるので、名前を固定すれば、1 本の PR に同じ役の文書が増えない（事実 11）。図と性能は案内を読む流れの中で読むもので、別にすると往復が増える。
   捨てた案: 例ごとに 1 つずつ、6 つに分ける。全部を 1 枚にまとめる（機械が作る部分と担当が書く部分で、作り直す時が違う）。

5. **2026-12-16 出すのは新しい command `andon issue publish <id>` だけにする。dispatcher が、判定済みでまだ出していない head を見つけ、lock を離したあとに別のプロセスで打つ。**（Chief Engineer が決めた）
   対象は、`review` か `done` の課題のうち、いちばん新しい gate の記録が approve か needs_human で、その head を出した記録が無いものである。
   理由: 判定した head が決まっていて、レビューも検査の記録もそろっている。head が進むと一覧から消えるが（事実 13）、次の判定の記録が付けば同じ見方で拾う。判定の道のどこで返っても、落ちて起き直しても、次の巡が拾う。マージのあとでも書ける（事実 15）。
   捨てた案: 検討した案のほかの 4 つ。差し戻しのたびにも出す（直す前の head のもので、次の判定で出し直す）。
   細部:
   - 同時に動くのはセルで 1 つにする。dispatcher は終わりを待たない。command は kanban の lock も控えの lock も取らず、課題ごとの自分の lock だけを取る。
   - 1 回は全部で 20 秒を上限にし、過ぎたら残りを諦める。失敗した head は 3 回まで打ち直す。失敗は dispatcher のログに 1 行出し、通知も問いも出さない。
   - 何を出したかを `library/artifacts/published.json`（head・時刻・名前・中身のハッシュ・成否・理由・回数）に書く。形は schema に足す。
   - 拾うのは、gate の記録が 24 時間以内のものだけにする。入れた日に過去の PR へ出さないためである。
   - 手で打てば、いちばん新しい gate の記録の head に出し直せる。gate の記録が無ければ断る。`--dry-run` は、何も書かずに、作ったものを標準出力に出す。
   - gate が回らない課題（Chief Engineer の文書・レビュアー・PR の無い報告の課題）では出さない。

6. **2026-12-16 「検証」は、`report.json` の `acceptance[]` と検査の記録から機械が作る。検査の出力は載せない。**（Chief Engineer が決めた）
   載せるのは、条件ごとの結果と証拠の文、記録ごとの command・終了コード・通る見込みか落ちる見込みか・打った commit・打った時刻である。`acceptance[]` に任意の欄 `text`（条件を外の人が読める 1 文で書いたもの）を足す。
   理由: 出力の半分はセルのパスを含み（事実 6）、誰も読まずに公開されることになる。公開した中身は取り消しにくい。見せたい出力は、担当が今までどおり本文に選んで書く。
   捨てた案: 出力の末尾を伏せ字にして載せる（伏せる規則が知らない形は素通りする）。依頼書の完了条件を写す（依頼書はセルの中の文である）。
   細部:
   - 受け入れ条件も記録も無い課題では出さない。今の割合だと、gate が判定した 95 本のうち 45 本である（事実 1）。この 45 本の確かめた中身は、今までどおり本文の「検証結果と確かめ方」で読む。
   - 載せる記録には番号を付け、証拠の文の「記録 2」や `library/runs/2.log` は、同じ Artifact の中のその番号を指す形に直す。
   - 記録の commit が head と違えば、そのことを行に書く。作業ツリーに commit していない変更があった記録も、そう書く。
   - `text` が無ければ番号と証拠の文だけを出す。

7. **2026-12-16 「レビュー」は、全部の回の `findings.json` と、`report.json` の `waived[]` から機械が作る。`findings.json` に任意の欄を 2 つ足す。**（Chief Engineer が決めた）
   足すのは、指摘ごとの `text`（起きる条件と結果を外の人が読める 1〜3 文で書いたもの）と、回ごとの `checked[]`（何を確かめたかの文の並び）である。gate はどちらも判定に使わない。
   理由: レビューの報告は担当に向けたセルの中の文で、5 回に 1 回は課題番号を含む（事実 8）。外へ出す文を別の欄にすれば、書く時点で読み手が決まる。
   捨てた案: 報告の Markdown をそのまま載せる。別のエージェントに要約させる（起動が増え、要約が指摘とずれる）。
   細部:
   - 指摘の扱いは、記録から言えることだけを書く。`waived[]` に当たれば「見送り」と理由、あとの回があれば「次の回（commit）では指摘が無い」と書く。「直した」とは書かない（事実 9）。直ったかの説明は、次の回の `checked[]` にレビュアーが書く。
   - `text` の無い指摘は、重さとファイルと行だけを出す。

8. **2026-12-16 「変更の案内」は、`tests/` を除いて 500 行以上の変更と、状態の移り方を変える変更と、速さを狙う変更で、担当が書く。gate は求めない。**（Chief Engineer が決めた）
   書くのは、何が変わるか（3 文まで）・図・読む順・特に見てほしい所・分かっている限りである。速さを狙う変更では、前後の数を、測った command と回数と一緒に表で書く。
   理由: 100 本のうち 21 本ほどに当たる（事実 4）。500 行は、gate がレビューの要否を決める今の線（`size_review_lines`）と同じで、担当が覚える数が増えない。小さい変更では本文と同じことを 2 度書くことになる。gate で求めると、差し戻しの理由が 1 つ増える。
   捨てた案: 全部の PR で書く。機械が差分から作る（どこを見てほしいかは、書いた者しか知らない）。
   細部:
   - 担当は Markdown を書き、`andon issue attach <id> --guide <file>` で渡す。command が確かめて `library/artifacts/` に置き、書いた時の commit を控える。
   - `andon issue report` は、PR がまだ無い間、手元の差分が 500 行以上で案内がまだ無ければ、「変更の案内を書く見込み」と 1 行出す。
   - 図は Mermaid で書く。

9. **2026-12-16 「画面の前後」は、前後の画像の組を command が 1 枚の HTML に組む。**（Chief Engineer が決めた）
   担当は `andon issue attach <id> --screen "<見出し>" <前.png> <後.png>` を、画面ごとに打つ。command は画像を読んで PNG に書き直し（撮った時のメタデータが落ちる）、重ねて見比べる形と並べて見る形を 1 枚に作る。`<script>` を使わず、外の URL を読まない。
   理由: 見本も script を使っていない（事実 18）。動くか分からないものに頼らない。
   捨てた案: 見本の作り方（Node のスクリプト）を写す（repo ごとに直す前提の作りである）。画像を PR の本文に 2 枚並べるだけにする（今の形で、範囲の例に届かない）。
   細部:
   - 出来上がりが 3,000,000 バイトを超えたら断り、組を減らすか画像を小さくするよう 1 行で言う。
   - 前の画面は、分かれ目の commit を一時フォルダに取り出して撮る。撮れない画面（Herdr App の mod など）では出さない。新しい画面で前が無ければ、後だけを出せる。

10. **2026-12-16 外へ出す前に、機械がセルの中の語を探す。担当が書く案内は、書いた時に見つけて断る。ほかの文は、見つけた所を省き、省いた印を残す。**（オーナーが決めた）
    覆す: ADR-0026 決めたこと 7（一部）
    見るのは、秘密の形（今の `internal/redact` の規則）・セルのパス・そのプロジェクトの課題番号・セルの名前である。
    理由: PR の本文は担当が外に向けて書く文だが、検証とレビューの材料はセルの中で使う記録である。レビューの報告は 161 回分のうち 32 回分が課題番号を、記録の command は 94 件のうち 11 件がセルのパスを含む（事実 7・8）。誰も読まずに出るので、担当の手引きだけでは止まらない。Artifact のバージョンを 1 つだけ消す口も無い（事実 17）。
    前の決定との関係: ADR-0026 は、PR のタイトル・本文・commit に機械の検査を足さないと決めた。この決まりは Artifact だけに効き、そちらは変えない。
    捨てた案: 手引きの文だけで守る（ADR-0026 と同じ形）。見つけたら Artifact を丸ごと出さない（証拠の 1 行の番号で、検証の全体が消える）。印を付けずに伏せる（文の意味が変わっても気づかない）。
    細部:
    - 省いた所は「［セルの中の記録のため省略］」と書く。command の中の一時ファイルのパスも同じにし、その command は外では打ち直せないと書く。自分の worktree のパスは、repo の中の相対パスに直す。
    - `andon issue report` は、`evidence`・`text`・`waived[]` の理由に当たるものがあれば 1 行で知らせる。断らない。
    - 案内の番号は、repo の追跡しているファイルにもう出ている番号なら通す。検査の例に架空の番号を使う repo があるからである。
    - ほかの文からの文字は Markdown と HTML の記号と `@` を効かない形にする。作り終えた本文をもう一度同じ規則に当て、残っていればその Artifact を出さない。
    - 画像の中の文字は見られないので、担当の手引きに、架空のデータの画面を撮ると書く。

11. **2026-12-16 commit への結び付けは、その head について言えるものだけにする。**（Chief Engineer が決めた）
    「検証」と「レビュー」は、判定した head に結び付ける。「変更の案内」と「画面の前後」は、作った時の commit が head と同じなら結び付け、違えば結び付けずに、先頭の行に作った時の commit を書く。
    理由: 結び付いた commit は「この文書が言っているバージョン」と読まれ、GitHub は確かめない（事実 14）。結び付けなければ、head が進んでも一覧に残る（事実 13）。

12. **2026-12-16 送るのは `gh api` の PUT にする。拡張 `gh-pr-artifact` も GitHub MCP Server も足さない。**（Chief Engineer が決めた）
    理由: 要るのは PUT 1 つで、今の `gh` と今の認証で通った（事実 10）。画像は HTML に埋め込む。
    細部: 本文は標準入力で渡す（引数だと 128 KiB で断られる）。
    捨てた案: 拡張を image に足す（preview の道具で、バージョンの追従が 1 つ増える。画像の添付の口は要らない）。MCP Server を足す（どの役の端末にも道具の一覧が増える）。

## やらないこと（範囲の外。理由）

- **gate のコメントを減らすか移すこと。** オーナーが範囲の外にした。
- **ほかの者が出した Artifact（Copilot のレビューなど）をエージェントが読むこと。** 外の文を入力にする話で、別のテーマである。
- **Chief Engineer の文書の PR に Artifact を出すこと。** 文書そのものが説明である。
- **過去の PR に出すこと。**
- **受け入れ条件の無い課題で、担当に検証の行を新しく書かせること。** 本文に同じ中身があり、担当の作業が半分の課題で増える。
- **PR のタイトル・本文・commit に機械の検査を足すこと。** ADR-0026 決めたこと 7 のままにする。
- **英語の repo で名前と見出しを英語にすること。** gate のコメントも今は日本語だけで、同じ時に決める。
- **tray を置き換えること。** 担当の報告は今までどおり tray に出す。
- **検証の地図に機能を足すこと。** [ADR-0078](0078-worker-does-not-grow-verify-map.md) のとおり、担当は足さない。

## 受け入れ条件

継ぎ目は 3 つ使う。`tests/andon-issue.sh` と `tests/andon-dispatcher.sh`（本物の andon と kanban の CLI と、偽の `gh`）と、新しい package の Go の検査である。

1. `findings[].text`・`checked[]`・`acceptance[].text` のある JSON と無い JSON の両方で、gate の判定が同じになる。証拠は `go test ./internal/gate/ ./internal/contract/` と `tests/run tests/schema.sh`。
2. gate がオーナーへ回した課題で dispatcher の巡を回すと、偽の `gh` に「検証」と「レビュー」の PUT が 1 回ずつ届き、`commit_oid` は判定した head である。もう 1 巡しても増えない。gate が自動で通して片付けた課題でも同じである。差し戻しでは届かない。証拠は `tests/run tests/andon-dispatcher.sh`。
3. 偽の `gh` が PUT に返事をしない間も、`andon dispatcher drain` は待たずに通知を返し、課題の状態・問い・印・マージは 2 と同じになる。PUT に 503 を返すと 3 回で打ち直しが止まり、`published.json` に理由が残る。上限の秒数は検査の中で短くする。証拠は 2 と同じ検査。
4. 判定のあとに head が動いて判定の記録が新しく付くと、新しい head に結び付けてもう一度出す。24 時間より古い判定の記録では出さない。証拠は 2 と同じ検査。
5. `project.json` に `pr_artifacts: false` があるか、`project.json` が読めないとき、PUT は届かない。gate の記録が無い課題で手で打つと断る。`--dry-run` はファイルを作らない。証拠は `tests/run tests/andon-issue.sh`。
6. 「検証」に検査の出力の文字が入らない。`library/runs/2.log` は記録 2 を指す形になる。「レビュー」は、次の回で 0 件になった指摘に「次の回では指摘が無い」と書き、「直した」とは書かない。記録の commit が head と違う行には、そのことが書いてある。証拠は新しい package の `go test`。
7. セルのパス・課題番号・秘密の形・セルの名前を入れた材料で作った「検証」と「レビュー」に、どれも残らず、省いた印がある。同じものを入れた案内を `andon issue attach` に渡すと、行の番号を出して断る。repo にもう出ている架空の番号は通る。証拠は 6 と同じ `go test`。
8. `andon issue attach --screen` が作った HTML に `<script>` と外の URL が無く、埋め込んだ画像に元のメタデータが無く、`playwright-cli` で開いた写しで前後を見比べられる。3,000,000 バイトを超える組は断る。証拠は 6 と同じ `go test` と、PR に添付した写し。
9. 案内を渡したあとに commit を足して判定に進むと、案内は commit に結び付かず、先頭の行に作った時の commit がある。証拠は `tests/run tests/andon-issue.sh`。
10. 担当とレビュアーの手引きに、新しい欄と `andon issue attach` の書き方と、外の人が読む文にする決まりがある。差分 500 行以上で案内が無いと、`andon issue report` が 1 行出す。証拠は `tests/run tests/andon-issue.sh` と `bash tests/package.sh`。
11. オーナーが見る（`manual`）: 本物の PR の Artifacts タブで、表・Mermaid の図・画面の前後が崩れずに読める。4 件目を当てたあと、いつでも見られる。
12. この課題で実装が済んだ決定の索引の行に、まだ実装していない が残っていない。証拠は `bash tests/adr-index.sh --pending 0085 <その件の決定の番号>` の終了コード 0。

## 価値の仮説

1. **誰の何が変わるか。** PR をマージするか決めるオーナーと、repo を読む外の人が、PR だけで、何をどう確かめ、レビューで何が見つかってどうなったかを読める。
2. **見る信号。** 外の信号は無い。`library/artifacts/published.json` と、オーナーの答え。
3. **見る日。** 2027-01-08。実装のマージの見込みを 2026-12-23 とし、年末年始をはさんで 16 日後にした。
4. **誰が要るか。** オーナー（5 の問いへの答え）。
5. **効いたとどう分かるか。** 2 つとも満たせば当たり。(a) 実装を当てた時刻から見る日までにマージされた PR のうち、gate が判定した課題の PR を母数にし（Chief Engineer の文書・レビュアーの課題・`pr_artifacts: false` のプロジェクトは除く）、マージした head の「検証」か「レビュー」が成功しているものが 9 割以上である。(b) 見る日に、観察の担当が問い「オーナーのマージに回った PR で、Artifacts を開いてマージを決めたことがあったか」を課題に置き、オーナーが「あった」と答える。答えは kanban のその問いに残る。母数が 10 本に満たなければ「分からない」とする。
6. **何があれば止めるか。** 公開してはいけないものが 1 件でも出たら、直るまで全部のプロジェクトで止める。(b) が「開かなかった」なら、「変更の案内」を書く決まりをやめる。GitHub が preview をやめるか、PUT の 2 割以上が失敗し続けたら、呼ぶのをやめる。

## 依頼書に切る案

1. **`findings.json` と `report.json` と `project.json` が、新しい任意の欄を受け取れるようにする。**
   - 触る場所: `schema/findings.schema.json`・`schema/report.schema.json`・`schema/project.schema.json`・`internal/contract/`・`internal/gate/review.go`・`internal/delegate/`・`docs/contract.md` と、それぞれの検査
   - 依る相手: 無い。main から出す
   - 証拠にする受け入れ条件: 1・12
   - 見込み: 小
   - オーナーがマージするパスを含むか: 含まない
   - その件で実装が済む決定の番号: 無し
2. **`andon issue publish` が「検証」と「レビュー」を作って出し、dispatcher が判定のあとに別のプロセスで打つ。**
   - 触る場所: 新しい package `internal/prartifact`・`internal/issue/leaves.go`・`internal/cli/leaves.go`・`internal/dispatcher/dispatcher.go`・`schema/`（`published.json`）・`tests/schema.sh`・`image/completions/andon`・`docs/contract.md`・`docs/dispatcher.md`・`docs/operate.md`（preview を有効にする手順と止め方）・`docs/commands.md`・`tests/lib/scope.sh`・`docs/image.md` と、検査
   - 依る相手: 1
   - 証拠にする受け入れ条件: 2・3・4・5・6・7（「検証」と「レビュー」の分）・12
   - 見込み: 中
   - オーナーがマージするパスを含むか: 含む（`image/completions/andon`）
   - その件で実装が済む決定の番号: 2・3・5・6・7
3. **`andon issue attach` が案内と画面の前後を受け取り、`andon issue publish` が一緒に出す。**
   - 触る場所: `internal/prartifact`・`internal/issue/leaves.go`・`internal/issue/issue.go`（見込みと知らせの 1 行）・`internal/cli/leaves.go`・`image/completions/andon`・`docs/contract.md`・`docs/commands.md` と、検査
   - 依る相手: 2
   - 証拠にする受け入れ条件: 7（案内の分）・8・9・10（`andon issue report` の分）・12
   - 見込み: 中
   - オーナーがマージするパスを含むか: 含む（`image/completions/andon`）
   - その件で実装が済む決定の番号: 4・9・10・11
4. **担当とレビュアーの手引きと環境メモに、書き方を足す。**
   - 触る場所: `package/skills/worker/` の下の新しい文書（要るときだけ読む。書き方はここに置く）・`package/skills/worker/SKILL.md`（その文書を指す 1 行だけを足す。ADR-0084 の狙いのとおり、毎回読む文を長くしない）・`package/skills/reviewer/SKILL.md`（§3）・`internal/dispatcher/loop.go`（レビュアーの依頼書が `findings.json` のキーを並べる行）・`package/environment.md`（会話欄の行）・`tests/package/`
   - 依る相手: 3
   - 証拠にする受け入れ条件: 10・11・12
   - 見込み: 小
   - オーナーがマージするパスを含むか: 含む（既定の条件表では `package/skills/` と `package/environment.md`）
   - その件で実装が済む決定の番号: 8

オーナーの手作業:

- してほしいこと: 本物の PR の Artifacts タブを開き、表・図・画面の前後が崩れずに読めるかを見る。手順の正: 受け入れ条件 11。済んだかの確かめ: 無し（画面の目視）。束に入れるか: 入れない。セルの作り直しは要らない。

この設計が生むオーナーの手作業は 1 個。

## 開いている問い

無し。

## 出典

- オーナーの発言: 2026-12-16 の依頼。同じ日の入口の答え（目的は、例を手本に PR の完結性を高めること。範囲は例の 5 つと検証の記録）と、出口の答え（設定なしで出す。外へ出す前に機械で確かめる。この内容で確定する）。
- GitHub: https://blog.github.com/changelog/2026-12-15-pull-request-artifacts-public-preview/ 、https://docs.github.com/en/pull-requests/reference/pull-request-artifacts 、https://docs.github.com/en/pull-requests/how-tos/review-pull-requests/adding-artifacts-to-a-pull-request 、https://github.com/github/gh-pr-artifact （v0.5.1）、https://github.com/github/pr-artifacts-getting-started 、https://github.com/orgs/community/discussions/214960
- 前の決定: [ADR-0018](0018-screen-check-tooling.md) 決めたこと 3、[ADR-0026](0026-pr-rules-for-outside-readers.md) 決めたこと 1・3・7・9、[ADR-0044](0044-owner-digest.md) 決めたこと 12、[ADR-0053](0053-command-system.md) 決めたこと 13、[ADR-0058](0058-agents-stay-out-of-pr-conversation.md) 決めたこと 2、[ADR-0064](0064-tray.md) 決めたこと 10・14、[ADR-0084](0084-read-every-time-size-as-metric.md) 決めたこと 1。
- コード: main `67961e94` の `internal/issue/merge.go`、`internal/issue/lock.go`、`internal/dispatcher/dispatcher.go`、`internal/dispatcher/drain.go`、`internal/gate/gate.go`、`internal/gate/comment.go`、`internal/contract/contract.go`、`internal/tray/tray.go`、`schema/`。
