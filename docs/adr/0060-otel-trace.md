# ADR-0060: 開発の一連の流れを OpenTelemetry のトレースで辿れるようにし、振り返りと measure がそこから読む（仕様・設計。2026-11-24）

- 状態: **決定（2026-11-24）**。オーナーが 2026-11-24 に「決めた」と答えた。実装は「依頼書に切る案」のとおり別の課題（切るのは Chief of Staff）。覆すときは新しい ADR を書き、この行を「覆された → ADR-NNNN」に直す。
- 主題: Claude Code と Codex が自分で出す OpenTelemetry のトレースとイベントを、セルの中の受け口で受けて課題ごとに貯めること。kanban の記録から導いた段と束ねて、課題 1 件の流れを通して引けるようにすること。その内訳を、結果の記録と `andon measure` と振り返りの入力に足すこと。
- 語は [design.md](../design.md) §0.1。機械が読む形の正は [contract.md](../contract.md) と `schema/`。この文書が足す約束は「決めたこと」に形を書き、実装の課題が写す（それまでは提案）。OpenTelemetry の語（トレース・span・OTLP・resource 属性）は英語のまま使う。

## 決定の索引

| # | 何を決めたか | 今の正 | 守るもの | 今 |
|---|---|---|---|---|
| 1 | 範囲は、受け口と保存、課題 1 件の流れを引く command、measure と振り返りへの内訳、直しの前後の比較までにする | この ADR・`docs/design.md` §1.9・§2.2・§4 | 文 | 生きている |
| 2 | 受け口は andon のバイナリの中に作り、OpenTelemetry Collector は入れない | `internal/otel/otel.go`・`internal/otel/serve.go` | まだ無い | 生きている |
| 3 | 受けるのは OTLP/HTTP の JSON のトレースとログだけで、metrics は受けない | `internal/otel/otel.go`・`docs/contract.md` §30 | 検査 | 生きている |
| 4 | 受け口は boot と役の起動のたびに確かめて起動し、止まっていても課題を止めない | `internal/otel/env.go`・`internal/boot/start.go`・`docs/dispatcher.md` §7.2 | 検査 | 生きている |
| 5 | 送る設定は起動の行で渡し、役の起動だけが送る | `internal/otel/env.go`・`package/templates/`・`docs/contract.md` §30 | 検査 | 生きている |
| 6 | セッションを課題に結ぶのは、起動のときに載せる resource 属性にする | `internal/otel/env.go`・`docs/contract.md` §30 | 検査 | 生きている |
| 7 | ツールの詳細は載せ、プロンプトと応答の本文は載せない | `internal/otel/env.go`・`docs/contract.md` §30 | 検査 | 生きている |
| 8 | 受け口は、書く前に個人の属性を落とし、秘密の形を伏せる | `internal/otel/otel.go`・`docs/contract.md` §30 | 検査 | 生きている（Codex の属性は v0.166.0 のソースで決めた。動かしての確かめは受け入れ条件 17） |
| 9 | 置き場は作り直しても残る volume にし、課題ごとのファイルに OTLP の JSON の行で書く | `internal/otel/otel.go`・`docs/contract.md` §30 | 検査 | 生きている |
| 10 | 生の記録の寿命は 30 日、合計の上限は 10 GB にし、片付けは dispatcher が 1 日に 1 回走らせる | `internal/otel/prune.go`・`internal/dispatcher/otel.go`・`docs/dispatcher.md` §2.14 | 検査 | 生きている（値は `project.json` の `otel` で替えられる。決めたこと 11） |
| 11 | 止める設定と寿命の設定は `project.json` の任意のキー `otel` に置き、既定は送る。読めないときは送らない | `schema/project.schema.json`・`internal/otel/env.go`・`internal/dispatcher/otel.go`・`docs/contract.md` §11 | 検査 | 生きている |
| 12 | 段は kanban の記録から導き、andon の command と dispatcher とフックは span を出さない | `internal/trace/trace.go` | 検査 | 生きている |
| 13 | 流れの単位は課題にし、レビュアーの課題は親の課題の木に入れる | `internal/trace/trace.go`・`internal/trace/harness.go` | 検査 | 生きている |
| 14 | `andon trace <id>` を足し、1 本のトレースに縫い直した OTLP の JSON も出せるようにする | `internal/trace/output.go`・`internal/cli/leaves.go`・`docs/commands.md` | 検査 | 生きている（command の名前は、葉の形の決まり〈ADR-0053 決めたこと 5〉に合わせて `andon issue trace <id>`） |
| 15 | 結果の記録に課題ごとの内訳 `breakdown` を足し、生の記録が消えたあとも残す | `internal/trace/breakdown.go`・`internal/dispatcher/outcome.go`・`schema/outcome.schema.json`・`docs/contract.md` §19 | 検査 | 生きている（待ちのうち問いの分は `question_ms` の名前にした。セルの本物でトークンの合計を比べる確かめは受け入れ条件 16） |
| 16 | `andon measure` に内訳の節とプロファイルごとの節を足す | `internal/measure/breakdown.go`・`internal/trace/roletokens.go`・`schema/measure.schema.json`・`docs/contract.md` §13 | 検査 | 生きている。command の名前は、ADR-0053 決めたこと 8 の表の `andon metrics show` である |
| 17 | 振り返りの入力に、課題ごとの内訳と、直しの前後の数字を足す | `internal/retro/numbers.go`・`internal/retro/retro.go`・`internal/retro/apply.go`・`docs/contract.md` §20・§21・`package/skills/retro/SKILL.md` | 検査 | 生きている（collect の出力は保存しないので、Chief of Staff のトークンは `andon retro patterns` が `retro.json` に書いて課題のフォルダに残す） |
| 18 | 比べる形はバージョンごとの表にせず、プロファイルごとと直しの前後にする | `internal/measure/breakdown.go`（プロファイルごと）・`internal/retro/numbers.go`（直しの前後）・`docs/contract.md` §13・§20 | 検査 | 生きている |
| 19 | Codex は別の課題で取り込み、最初に実測する。Codex の既定の利用統計には触らない | `internal/otel/env.go`・`internal/otel/otel.go`・`package/templates/codex.md`・`package/templates/codex-review.md`・`docs/contract.md` §30 | 検査 | 生きている（動かしての実測は当てたあとの検証。受け入れ条件 17）。「利用統計には触らない」は 2026-12-05 のオーナーの決定で覆された（事実 16 の追記。boot と Codex のプロファイルが `analytics.enabled = false` にする） |
| 20 | セッションの記録から数える今のトークンは、そのまま残す | この ADR | 検査 | 生きている |
| 21 | ダイジェストと通知には、このテーマで何も足さない | この ADR | 記録 | 生きている |
| 22 | トレースの閲覧器は常設しない | `docs/operate.md` §11 | 文 | 生きている（閲覧器は `otel-tui` を `andon issue trace <id> --open` が aqua で取って開き、閉じたら片付ける。2026-12-16 に改めた） |
| 23 | このテーマでは statechart のモデルを書かない | この ADR | 記録 | 生きている |
| 24 | 改善のループの前提のうち、受け口と保存先と常駐の 3 つを、この範囲で改める | `docs/adr/0028-improvement-loop.md`（前提の注）・`docs/design.md` §4 | 文 | 生きている |

## 問題（オーナーの言葉で。言い直しの段落）

オーナー（2026-11-24）: 「振り返り、wiki にも通じますが、セル内のテレメトリーもう少し本格的に考えても良さそうです」「開発の一連の流れを Otel でトレースできるようになること、そこから改善できることが factory たる所以かも」「セルの中に otel サーバーの受け口を用意するのが良いんじゃないかな」。知識の蓄え方の話は「分けて考えよう」と言い、別のテーマにした。

オーナーの目的は、工場である Andon を、実行の記録から直せるようにすることである。今は記録が目的ごとのファイルに分かれている。そのため、1 件の仕事が信号かテーマから始まり、依頼書、担当、レビュー、gate、マージ、マージ後へ進む流れを、通して辿れない。課題の中でどの段が時間とトークンを使ったかも見えない。skill を直したあとに、同じ段の数字を直す前と比べる土台も無い。これを OpenTelemetry のトレースで辿れるようにし、振り返りと `andon measure` がそこから読めるようにする。受け口はセルの中に置く。オーナーは 2026-11-24 にこの言い直しに同意した。

モデル: 調べなかった（受け口は記録を受けて書くだけで、課題の状態、状態を動かす command の順と断り方、dispatcher と gate とレビューの順、役の間のやりとりのどれも変えない）

## 読んで分かった事実（2026-11-24。main `2b79050` と、Andon を開発しているセルの kanban と記録と、入っている道具で実測）

1. **記録は 8 種類あり、どれも時刻を持つ。** 起動の記録（`launches.jsonl`）、結果の記録（`outcome.json`）、走らせた記録（`runs/<n>.json`）、gate の記録（`gate/<head>.json`）、オーナーの手直し（`corrections.json`）、届けた通知の記録、信号の記録、kanban の行（`log.jsonl`）である。課題の一生の段は、この記録から時刻つきで並べ直せる。足りないのは、段の中で起きたことである。
2. **課題ごとのトークンの合計は、今も出ている。** `andon measure` は、Claude Code と Codex のセッションの記録を読んで数える。2026-11-18 から 2026-11-24 の 7 日では、動いた課題 873 件のうち 750 件で数えられた。合計は、入力 4,903 万、出力 2,983 万、キャッシュ読み 61.9 億、キャッシュ書き 1.02 億トークンである。入力の側の 97.6% がキャッシュ読みである。
3. **課題の中の内訳は出ていない。** 数えは課題ごとの合計で、どのターン、どのツール、どの役が使ったかに分かれない。`andon measure` は課題の `session` の 1 つだけを読むので、起動し直して `session` が替わった課題は前の分を数えない。
4. **Chief of Staff が使ったトークンは、どこにも出ていない。** Chief of Staff は課題でなく、起動の記録の `session` が `null` である。`andon measure` も結果の記録も数えない。
5. **待ちの内訳は出ていない。** `andon measure` の待ち時間は kanban の列ごとの平均である。`doing` の中の、オーナー待ち、レビュー待ち、CI 待ち、モデルの応答待ち、ツールの実行は分かれない。実働の数え（`ledger.Worked`）は、問いとレビューと端末が死んでいた間を引いた 1 つの数である。
6. **段の中で起きたことは、セッションの記録にしか無い。** 7 日以内に更新された Claude Code のセッションの記録は 532 本、1.3 GB である。ツール呼び出しは約 6.4 万回あった。この記録の形は公開の約束でなく、Claude Code は既定で 30 日で消す。Codex の記録は別の形である。
7. **パッケージのバージョンは細かく変わる。** 起動の記録にある担当の起動 309 回のうち、パッケージの commit は 176 種類あり、10 回以上起動された commit は無い。担当のプロファイルは `claude` が 253 回、`sonnet` が 55 回、`codex` が 1 回である。レビュアーの起動は 376 回、Chief Engineer は 34 回である。
8. **Claude Code はトレースとイベントを OTLP で出せる。** 入っているのは v2.1.331 である。文書（Monitoring）では、トレースはベータで、`CLAUDE_CODE_ENABLE_TELEMETRY=1` と `CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1` と `OTEL_TRACES_EXPORTER=otlp` で出る。プロンプト 1 つが根の span `claude_code.interaction` になり、その下に `claude_code.llm_request` と `claude_code.tool` が入る。ツールの下には、権限待ちの `claude_code.tool.blocked_on_user` と実行の `claude_code.tool.execution` が入る。サブエージェントの span は、親のツールの span の下に入る。
9. **対話のセッションは、親のトレースを引き継がない。** 文書は、環境変数 `TRACEPARENT` を読むのは Agent SDK と `claude -p` だけで、対話のセッションは読まないと明記している。担当、レビュアー、Chief of Staff、Chief Engineer は、どれも対話の `claude` で起動している（`package/templates/`）。逆向きには渡る。Claude Code は、Bash の子に、実行中のツールの span を指す `TRACEPARENT` を渡す。`OTEL_` で始まる環境変数は、Bash とフックと MCP の子に渡さない。
10. **起動のときに載せた属性は、span にもイベントにも載る。** `claude -p` を `OTEL_RESOURCE_ATTRIBUTES=andon.project=…,andon.issue=…,andon.role=…` つきで打って実測した。3 つの属性は、resource の属性と、span とイベントのそれぞれの属性の両方に載った。`session.id` も span に載った。文書はこの 2 点を span について書いていない。対話のセッションでは実測していない。
11. **個人の属性が、全部の記録に載る。** 同じ実測で、`user.email`、`user.account_uuid`、`user.account_id`、`user.id`、`organization.id` が、span とイベントの全部に載った。文書に、メールアドレスを止める設定は無い。
12. **本文は、既定では載らない。** プロンプト、応答、ツールの入力と出力は、それぞれ `OTEL_LOG_USER_PROMPTS`、`OTEL_LOG_ASSISTANT_RESPONSES`、`OTEL_LOG_TOOL_DETAILS`、`OTEL_LOG_TOOL_CONTENT` を立てたときだけ載る。既定で載るのは、プロンプトの長さ、ツールの名前、Bash の最初の語（`bash_argv0`）、所要時間、トークンの数である。`OTEL_LOG_TOOL_DETAILS` を立てると、Bash のコマンドの全文、ファイルのパス、検索の語、skill の名前、サブエージェントの型が載る。
13. **送る形は標準の OTLP の JSON である。** `OTEL_EXPORTER_OTLP_PROTOCOL=http/json` で使い捨ての受け口へ送らせて実測した。`/v1/traces` と `/v1/logs` へ、`Content-Type: application/json` の POST が届いた。圧縮は無く、`Content-Length` が付いていた。span は 1 つあたり約 2.7 KB、イベントは 1 件あたり約 1.9 KB だった。セッションの始めに、フックと plugin の登録のイベントが十数件出る。
14. **受け口が閉じていても、セッションは遅れない。** 送り先を、誰も listen していない `127.0.0.1` のポートにして `claude -p` を打つと、2.7 秒で終わった。送らないときは 2.8 秒だった。届かないアドレスに向けたときは 4.8 秒かかった。
15. **Codex もトレースとログを出せる。** 入っているのは v0.166.0 で、そのタグのソース（`codex-rs/config/src/types.rs`・`codex-rs/otel/`）を読んだ。設定は環境変数でなく `config.toml` の `[otel]` で、ログの `exporter`、`trace_exporter`、`metrics_exporter` を別々に持つ。OTLP/HTTP は `protocol = "json"` を選べる。`span_attributes` で、全部の span に属性を足せる。ログには足せない。`TRACEPARENT` を読むのは `codex exec` と app-server で、対話の画面の側に読む所は見つからなかった。動かしての実測はしていない。
16. **Codex の metrics の既定の送り先は、セルの外である。** `metrics_exporter` の既定は `statsig` で、送り先は `https://ab.chatgpt.com/otlp/v1/metrics` である。送るかは `analytics.enabled` に従う。セルの `config.toml` は、`analytics` も `otel` も指定していない。実際に送っているかは確かめていない。
   - 追記（2026-12-05）: オーナーが 2026-12-05 に、利用の統計を止めると決めた。boot が `~/.codex/config.toml` に `analytics.enabled = false` を書き、Codex のプロファイルが起動の行で `-c analytics.enabled=false` を渡す（`internal/boot/codex.go`・`package/templates/codex.md`・`package/templates/codex-review.md`・[image.md](../image.md) の「Codex の承認と sandbox」）。
17. **OpenTelemetry Collector の中身。** 最新は v0.165.0（2026-11-07）である。core の配布に、OTLP の受け口と、ファイルへ書く exporter（alpha）と、属性を書き換える transform（beta）が入っている。属性を落とす redaction は contrib の配布にだけある。ファイルへ書く exporter は、resource 属性 1 つでファイルを分けられるが、その属性の無い記録は捨てる。同じ exporter の文書は、フィールドの名前が変わらない保証は無いと書いている。イメージの道具を入れている aqua の標準の登録簿に、Collector は無い。端末で見る閲覧器 `otel-tui` はある。
18. **Andon の依存と常駐は少ない。** `go.mod` の直接の依存は 4 つで、OpenTelemetry のものは無い。boot が起動する常駐は、portless、files のサーバ、sshd、dispatcher の 4 つである。バイナリの中の HTTP のサーバは、files のサーバの 1 つである。秘密の形を伏せる部品（`internal/redact`）は 1 つあり、振り返りとダイジェストが共有している。
19. **起動の行は、呼び手の環境変数を継がない。** hc の template は、起動した側の環境変数を受け取らない。そのため、セッションの id は端末のラベルに載せ、template の行が `andon issue session` で読んでいる。担当とレビュアーの端末のラベルは `project`、`issue`、`title`、`session` で、`role` は無い。`role` があるのは Chief of Staff と Chief Engineer と dispatcher の端末だけである。App の mod は、`role` が無いことで担当の端末を見分けている（`package/host/andon/main.js`）。レビュアーの端末の `issue` は、親の課題でなく、レビュアーの課題の id である。起動の記録は、役をプロファイルから決めている（`internal/issue/start.go` の `roleOf`）。
20. **置き場とディスク。** kanban は git の外にある。dispatcher の控えは、作り直しても残る volume（`~/.local/state`）にある。このセルのディスクの空きは 892 GB である。事実 6 と 13 から見積もると、トレースとイベントは、このセルの流量で週に 1 GB 弱になる。
21. **関わる過去の決定。** トークンをドルに直さない（[decisions/2026-11-12-measure-tokens.md](../decisions/2026-11-12-measure-tokens.md)）。judge による採点と replay は最初のバージョンに入れない（[design.md](../design.md) §1.9 の 4）。記憶と指標はファイルで持ち、ホストされた置き場を持たない（同 §1.9 の 5）。ダイジェストの節は 8 つである（[ADR-0044](0044-owner-digest.md) 決めたこと 6）。工場の中の出来事は信号の記録に乗せない（[ADR-0051](0051-signals-flow-and-breaking-change.md) 決めたこと 2）。重い command を外のマシンで回す [ADR-0050](0050-external-compute.md) は、提案のままである。
22. **改善のループを決めたときの前提と、向きが逆の所がある。** [ADR-0028](0028-improvement-loop.md) の前提は、オーナーが 2026-11-19 に同意している。前提 1 は「新しい受け口は足さない」、前提 4 は「新しい保存先を作らない。記録は kanban の課題のフォルダに置く」、前提 5 は「新しい役と常駐を足さない」である。
23. **常駐と定期の処理を足すときの決まりがある。** [dispatcher.md](../dispatcher.md) §7.1 は、定期の処理は dispatcher だけが走らせると書いている。§7.4 は、常駐か定期の処理を足すときは、先に §7.2 の表に行を足すと書いている。files のサーバの二重の起動は、listen の確認と bind の失敗で防いでいる。
24. **結果の記録は課題ごとに 1 回だけ書かれる。** レビュアーの課題と Chief Engineer の課題にも、それぞれの `outcome.json` が書かれる。親の課題の `outcome.json` は、レビュアーのセッションを持たない。書く時点で、その課題の端末は片付いている（`internal/issue/finish.go`・`internal/dispatcher/outcome.go`）。親子は `issue.yaml` の `parent` で引ける。

## 前提（同意済み。番号）

オーナーが 2026-11-24 に同意した。

1. 困りごとは、記録が足りないことではなく、散っていて内訳が見えないことである。見えていないのは、課題の中のどの段とどのツールが時間とトークンを使ったか、待ちの内訳、Chief of Staff 自身が使ったトークンの 3 つである。
2. 何もしないと、振り返りは再発の数でしか直しの効きめを見られないままになる。内訳を知るには、セッションの記録を手で読むしかない。
3. ターンとツールとトークンの記録は、Andon が作らない。Claude Code と Codex が自分で出す。Andon が足すのは、その上の段の記録と、セッションを課題に結ぶ処理と、受け口の 3 つである。
4. 流れの単位は課題にする。課題の id で束ねて、起動からマージ後までを通して引ければよい。全部が OpenTelemetry のトレース 1 本に入っていることは求めない。
5. 記録はセルの外へ出さない。外へ送る話は、このテーマでは決めない。
6. 配り方はパッケージに入れる形にする。どのセルでも、手作業なしで既定で動く。止める設定は用意する。

## 決めたこと

### 範囲

1. **2026-11-24 範囲は、受け口と保存、課題 1 件の流れを引く command、measure と振り返りへの内訳、直しの前後の比較までにする（オーナーが決めた）。** 入口で 4 つの向きを並べ、オーナーは「選んで広げる」を選んだ。Chief Engineer の推奨も同じだった。
   理由: オーナーの言葉の「そこから改善できる」に届くのは、直す前と後を比べられるところまで作ったときである。
   捨てた案: 受け口と保存と、流れを引く command だけにする（数字を自分で command を打って読むことになり、振り返りが使わない）／measure と振り返りに内訳を足すところまでにする（直しが効いたかは、今と同じく再発の数だけになる）／今の記録をトレースから作り直す形に替え、judge と replay にも手を付ける（gate と dispatcher が読む記録が受け口の稼働に頼り、受け口が止まるとラインが止まる。[design.md](../design.md) §1.9 の 4 も覆す）。

### 受け口

2. **2026-11-24 受け口は andon のバイナリの中に作り、OpenTelemetry Collector は入れない（Chief Engineer が決めた）。** `andon otel serve` が、OTLP/HTTP の POST を受けてファイルに書く。使うのは Go の標準のライブラリだけで、`go.mod` の依存は増やさない。
   理由は 3 つある。1 つ目に、受け口の仕事の半分は Andon に固有である。課題ごとに振り分けること、個人の属性を落とすこと、振り返りとダイジェストが共有している部品で秘密の形を伏せることである。Collector ではこれを設定の言語で書くことになり、伏せる正規表現が 2 か所に分かれる。2 つ目に、受ける相手は信頼の境界の中の 2 種類の道具だけで、形は実測で確かめた標準の JSON である（事実 13）。3 つ目に、このセルの PC は並行 4 つが限度で、常駐は軽いほうがよい。
   標準から外れないための歯止めを 1 つ置く。書く行の形を、Collector のファイルの exporter と同じ OTLP の JSON にする（決めたこと 9）。あとで Collector や閲覧器を足すとき、貯めたファイルをそのまま読ませられる。
   捨てた案: Collector の core の配布をイメージに入れて常駐させる（イメージに別のバイナリが 1 つ増える。aqua の標準の登録簿に無いので、入れ方も別に持つ。個人の属性を落とす設定と伏せる正規表現を、Go と別の言語で二重に持つ。事実 17）／受け口を持たず、セッションの記録から読むときに組み立てる（今のトークンの数えと同じやり方。記録の形が公開の約束でなく、30 日で消え、Codex は別の形である。オーナーの向きとも違う）／andon の command と dispatcher にも OpenTelemetry の SDK を入れ、全部を 1 本のトレースとして送る（依存が増える。対話のセッションが親のトレースを引き継がないので、1 本にはならない。事実 9）。
3. **2026-11-24 受けるのは OTLP/HTTP の JSON のトレースとログだけで、metrics は受けない（Chief Engineer が決めた）。** 受け口は `127.0.0.1:4318` だけに listen する。受ける道は `/v1/traces` と `/v1/logs` の 2 つである。`/v1/metrics` と、JSON でない本文は断る。認証は付けない。
   理由: metrics の中身は、トークンと所要時間ではイベントと span に重なる。重ならないのはドルに直したコストで、Andon はトークンをドルに直さないと決めている（事実 21）。protobuf を受けるには依存が要る。Claude Code も Codex も JSON で送れる（事実 13・15）。
   捨てた案: metrics も受ける（量が増え、読み手が無い）／gRPC と protobuf も受ける（依存が要る。送り手の側で JSON を選べる）／`0.0.0.0` に listen する（セルの外から届く口を作る理由が無い）。
4. **2026-11-24 受け口は boot と役の起動のたびに確かめて起動し、止まっていても課題を止めない（Chief Engineer が決めた）。** boot は、files のサーバと同じ形で受け口を起動する。決めたこと 5 の `andon otel env` は、打たれるたびにポートが listen しているかを見て、していなければ起動する。listen している相手が andon の受け口であることは、受け口が返す名前で確かめる。別のプロセスがポートを取っているときは、送る設定を出さない。受け口が止まっている間の記録は欠ける。欠けは、読む側が「記録なし」として見せる（決めたこと 14・15）。二重の起動は、files のサーバと同じく、listen の確認と bind の失敗で防ぐ。ポートを取れるプロセスは 1 つだけである。常駐を足すので、[dispatcher.md](../dispatcher.md) §7.2 の表に、受け口の行を先に足す（事実 23）。
   理由: 受け口が閉じていても、送り手は遅れない（事実 14）。記録のために課題を止める理由が無い。起動し直す所を起動の口に置けば、dispatcher の 1 巡に手を入れずに済む。
   捨てた案: dispatcher の 1 巡で確かめる（dispatcher の検査に手が入る。起動のたびに確かめれば足りる）／受け口が止まっていたら起動を断る（記録のためにラインを止めることになる）。

### 送り手

5. **2026-11-24 送る設定は起動の行で渡し、役の起動だけが送る（Chief Engineer が決めた）。** command `andon otel env` を足す。自分の端末のラベルから `project` と `issue` と `role` を読み、送る設定を `KEY=VALUE` の並びで出す。ラベル `role` があれば、その値を役にする。無ければ、ラベル `issue` の課題のプロファイルから、起動の記録と同じ決め方で、担当かレビュアーかを決める（事実 19）。端末にラベルは足さない。App の mod が、`role` の無いことで担当の端末を見分けているからである。template の行は、これを `env` に渡して `claude` を起動する。送らない設定のとき（決めたこと 11）、ラベルが読めないとき、受け口を起動できないときは、何も出さずに終了コード 0 で終わる。起動は止めない。
   managed settings の `env` には置かない。送るのは、template から起動した担当、レビュアー、Chief of Staff、Chief Engineer のセッションだけになる。オーナーが自分で打った `claude` は送らない。
   理由: 属性は起動ごとに違うので、どのみち起動の行で渡す。送り先も同じ所で渡せば、止める設定を 1 か所で効かせられる。managed settings に置くと、オーナーが手で起動したセッションまで送ることになり、オーナーの記録の扱いを広げる。
   捨てた案: managed settings の `env` に送り先を置く（役でないセッションも送る。止めるには settings を書き換える）／課題に結ぶ処理を受け口の側でする（受け口が kanban を読むことになる。属性で渡せば受け口は何も引かない）。
   細部: Claude Code に渡すのは、`CLAUDE_CODE_ENABLE_TELEMETRY=1`、`CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1`、`OTEL_TRACES_EXPORTER=otlp`、`OTEL_LOGS_EXPORTER=otlp`、`OTEL_METRICS_EXPORTER=none`、`OTEL_EXPORTER_OTLP_PROTOCOL=http/json`、`OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318`、`OTEL_RESOURCE_ATTRIBUTES`、それに決めたこと 7 の 1 つである。起動し直す行（`resume:`）にも同じものを渡す。
6. **2026-11-24 セッションを課題に結ぶのは、起動のときに載せる resource 属性にする（Chief Engineer が決めた）。** 属性は `andon.project`、`andon.issue`、`andon.role` の 3 つである。`andon.issue` は端末のラベルの値のままで、レビュアーではレビュアーの課題の id になる。Chief of Staff には `andon.issue` を載せない。パッケージのバージョン、プロファイル、何回目の起動かは載せない。読む側が、`session.id` と時刻を起動の記録（`launches.jsonl`）と照らして引く。
   理由: 属性が載ることは実測した（事実 10）。バージョンとプロファイルは起動の記録が正で、2 か所に持つと食い違う。
   捨てた案: 環境変数 `TRACEPARENT` で親子を結ぶ（対話のセッションは読まない。事実 9）／`session.id` だけで結ぶ（Chief of Staff は起動の記録に `session` が無い。Codex は起動のときに id が決まらない）。

### 載せる中身

7. **2026-11-24 ツールの詳細は載せ、プロンプトと応答の本文は載せない（オーナーが決めた）。** 渡すのは `OTEL_LOG_TOOL_DETAILS=1` だけである。`OTEL_LOG_USER_PROMPTS`、`OTEL_LOG_ASSISTANT_RESPONSES`、`OTEL_LOG_TOOL_CONTENT` は立てない。載るのは、Bash のコマンドの全文、ファイルのパス、検索の語、skill の名前、サブエージェントの型である。プロンプトは長さだけが載る。ツールの出力は載らない。
   理由: ツールの詳細が無いと、Bash は最初の語までしか分からない。`go test` と `go build` が分かれず、CI を待っている時間も切り出せない。どの skill が呼ばれたか、wiki のどのページを読んだかも分からない。改善の材料として効くのは、この詳細である。同じ中身は、セッションの記録としてセルの中に既にある（事実 6）。本文は、振り返りがセッションの記録から要る分だけ抜いている（[ADR-0028](0028-improvement-loop.md) 決めたこと 4）ので、トレースに重ねて持たない。
   捨てた案: どちらも載せない（文書の既定。内訳はツールの名前までになり、待ちの内訳から CI 待ちが落ちる）／本文も載せる（オーナーが端末で打った文と、依頼書と報告の全文が、寿命 30 日の置き場にもう 1 つできる。読み手が無い）。
8. **2026-11-24 受け口は、書く前に個人の属性を落とし、秘密の形を伏せる（Chief Engineer が決めた）。** 落とす属性は `user.email`、`user.account_uuid`、`user.account_id`、`user.id`、`organization.id` である。そのあと、行の全体を `internal/redact` に通す。Codex の、ツールの出力を運ぶ属性も落とす（属性の名前は決めたこと 19 の実測で決める）。
   理由: 1 人のセルで、個人の属性は読み手が無い。ファイルがセルの外へ出たとき、誰のセルかが分かる値になる（事実 11）。Bash のコマンドの全文には、トークンが混ざりうる。
   捨てた案: 送り手の設定で止める（メールアドレスを止める設定が無い）／伏せずに書き、読むときに伏せる（置き場に秘密が残る）。

### 保存

9. **2026-11-24 置き場は作り直しても残る volume にし、課題ごとのファイルに OTLP の JSON の行で書く（Chief Engineer が決めた）。** 置き場は `~/.local/state/andon/otel/<project>/` である。課題の属性のある記録は `issues/<id>/traces.jsonl` と `issues/<id>/logs.jsonl` に、課題の属性の無い役の記録は `roles/<role>/<日付>.traces.jsonl` と `roles/<role>/<日付>.logs.jsonl` に足す。日付は UTC である。1 行は、resource 1 つ分の OTLP の JSON（`resourceSpans` か `resourceLogs` を 1 つ持つ書き出しの要求）である。
   `andon.project` が無い記録、`andon.project` と `andon.issue` と `andon.role` が id の形に合わない記録は書かずに捨て、捨てた数を受け口のログに残す。
   理由: 課題ごとに分ければ、`andon trace` は、その課題とレビュアーの課題のフォルダを読むだけで済む。寿命もファイルの単位で切れる。行の形を Collector の exporter と同じにしておけば、標準の道具がそのまま読める（事実 17）。属性は送り手が書く値なので、パスに使う前に形を確かめる。
   捨てた案: 日ごとの 1 ファイルにする（課題 1 件を引くのに、期間の全部を読む）／データベースに入れる（記憶と指標はファイルで持つ。事実 21）。生の記録を kanban の課題のフォルダに置く案は、決めたこと 24 で比べる。
10. **2026-11-24 生の記録の寿命は 30 日、合計の上限は 10 GB にし、片付けは dispatcher が 1 日に 1 回走らせる（Chief Engineer が決めた）。** 片付けは、そのプロジェクトの dispatcher が 1 日に 1 回走らせる。最後に書いてから 30 日を過ぎたファイルを消す。プロジェクトの置き場の合計が上限を超えたら、古いファイルから消す。圧縮はしない。片付けが失敗しても、dispatcher の 1 巡は止めない。[dispatcher.md](../dispatcher.md) §7.2 の表に、片付けの行を先に足す。消すだけの処理で、2 度走っても結果は同じである。
   片付けを受け口にさせない理由は 2 つある。定期の処理は dispatcher だけが走らせる決まりである（事実 23）。寿命と上限はプロジェクトの設定で、`project.json` を決まった読み方で読むのは dispatcher である（決めたこと 11）。受け口は kanban も設定も読まず、受けて書くだけにする。
   理由: 30 日は、Claude Code がセッションの記録を消すまでの日数と同じである。直しの前後の比較は、マージから 14 日以内の直しが対象で、30 日あれば足りる（決めたこと 17）。このセルの流量で 30 日は 4 GB ほどになる（事実 20）。長く残したい数は、結果の記録に内訳として残る（決めたこと 15）。
   捨てた案: 消さない（セルの PC の容量を食い続ける）／受け口が自分で 1 日に 1 回片付ける（定期の処理を走らせる者が 2 つになる。送らない設定のプロジェクトで、古い記録が残り続ける）／圧縮する（量が 1 割ほどになるが、標準の道具がそのまま読めなくなる。上限に当たるセルが出てから足す）。
11. **2026-11-24 止める設定と寿命の設定は `project.json` の任意のキー `otel` に置き、既定は送る。読めないときは送らない（Chief Engineer が決めた。既定で動かすことは前提 6 でオーナーが同意した）。** 形は `{"enabled": false, "days": 30, "max_gb": 10}` で、どのキーも任意である。`project.json` が読めて `otel` が無ければ、送り、30 日と 10 GB で回す。`andon otel env` は、`enabled` が `false` のプロジェクトで何も出さない。`project.json` が無いとき、読めないとき（オーナーの commit でない、schema を通らない）も、何も出さない。そのとき、片付けは既定の 30 日と 10 GB で回す。
   理由: `project.json` は、オーナーが commit したものだけが読まれる（[contract.md](../contract.md) §11）。記録の扱いを変える設定の置き場として合う。読めない値を黙って既定に落とさない決まり（[contract.md](../contract.md) の原則 2）に合わせ、読めないときは送らない側に倒す。止めると書いた設定が読めなくなったとき、黙って送り始めない。
   捨てた案: セルの `andon.toml` に置く（置き場はプロジェクトごとに分かれていて、止めたい単位もプロジェクトである）／環境変数で止める（template は呼び手の環境変数を継がない。事実 19）。

### 段と流れ

12. **2026-11-24 段は kanban の記録から導き、andon の command と dispatcher とフックは span を出さない（Chief Engineer が決めた）。** 課題の一生の段は、読むときに、今ある記録から時刻つきで組み立てる。新しく書く記録は無い。
   理由: 段の時刻は、今の記録に全部ある（事実 1）。同じ出来事を、記録と span の 2 か所に書かない。過去の課題にも、さかのぼって段を引ける。受け口が止まっていても、段は欠けない。dispatcher と gate の検査にも手が入らない。
   捨てた案: command ごとに span を出す（同じ出来事を 2 か所に書く。OpenTelemetry の SDK の依存か、span を組む自前のコードが要る）／dispatcher の 1 巡を span にする（誰が何を決めるために読むかが無い）。
   細部: 導く段と、元の記録は次のとおり。

   | 段 | 元の記録 |
   |---|---|
   | 列ごとの待ちと動き | `log.jsonl` |
   | 起動、起動し直し | `launches.jsonl` |
   | 走らせた command | `runs/<n>.json` |
   | レビュー | `parent` がこの課題のレビュアーの課題と、その `findings.json` |
   | gate の判定 | `gate/<head>.json` |
   | 問いとオーナー待ち | `questions.yaml` と `questions/<n>.json` |
   | 端末が死んでいた間 | dispatcher の控えの `gone` |
   | マージ | `outcome.json` の `merged_at` |

   別のテーマが新しい記録を足したとき（wiki のページを依頼書に載せた、知識の欠けを申告した、など）は、この表に行を足せば段になる。
13. **2026-11-24 流れの単位は課題にし、レビュアーの課題は親の課題の木に入れる（Chief Engineer が決めた。課題を単位にすることは前提 4 でオーナーが同意した）。** レビュアーの記録は、レビュアーの課題のフォルダに貯まる（決めたこと 6）。読む側は、`issue.yaml` の `parent` がこの課題で、プロファイルがレビュアーの課題を引き、その記録を同じ木に入れる。Chief Engineer のテーマと、そこから切った課題は、`parent` の id を出すだけにし、1 本の木にしない。信号と課題も、`links` を出すだけにする。Chief of Staff のターンは、課題に割り当てない。
   理由: テーマと課題、信号と課題を結ぶ記録は、id の参照がもうある。木にまとめても、読む人が増えない。Chief of Staff のターンは 1 つで何件もの課題を扱うので、割り当てには決めごとが要り、その数字は当てにならない。
   捨てた案: テーマを根にした 1 本の木にする（何日にもまたがり、読める大きさでなくなる）／届けた通知の記録で、Chief of Staff のターンを課題に割り当てる（通知の無いターンが残る）。

### 読み手

14. **2026-11-24 `andon trace <id>` を足し、1 本のトレースに縫い直した OTLP の JSON も出せるようにする（Chief Engineer が決めた）。** 出すのは、課題 1 件の木である。上から、段、起動、プロンプト 1 つ分の `interaction`、その下のモデルの呼び出しとツールの順に並べる。既定は人が読む表で、プロンプト 1 つ分までを 1 行ずつ出す。`--json` は木の全部を出す。`--otlp` は、同じ木を OTLP の JSON の 1 本のトレースとして出す。
   `--otlp` では、トレースの id を課題から決まる値にし、段を span にし、ハーネスの根の span の親を起動の span に付け替える。標準の閲覧器で、課題 1 件が 1 本として開ける。
   生の記録が無い課題では、段だけを出し、ハーネスの記録が無いと 1 行で言う。0 件とは分ける。
   理由: 前提 4 のとおり、貯める形では 1 本にならない。読むときに縫い直せば、貯める形を変えずに、標準の道具で 1 本として見られる。
   捨てた案: 受け口が、受けたときにトレースの id を書き換える（受け口が起動の記録を読むことになる。送り手が出した形が残らない）／表だけを出す（オーナーの「Otel でトレースできる」に届かない）。
15. **2026-11-24 結果の記録に課題ごとの内訳 `breakdown` を足し、生の記録が消えたあとも残す（Chief Engineer が決めた）。** dispatcher は、課題が片付いて `outcome.json` を書くとき、その課題の生の記録を読んで内訳にまとめ、任意のキー `breakdown` として一緒に書く。生の記録が 1 行も無い課題は `breakdown: null` と書く。内訳は、今の `sessions[]` と同じく、課題ごとに持つ。レビュアーの課題と Chief Engineer の課題にも、それぞれの内訳を書く。親の課題の内訳に、レビュアーの分は入れない（事実 24）。`andon measure` と振り返りは、課題の分については、生の記録でなく、この内訳を読む。
   `outcome.json` を書く時点で、その課題の端末は片付いているので、あとから届く span は無い。端末を片付けるときに、最後にまとめた分が送られ切るかは、測っていない。受け入れ条件 16 で確かめる。
   理由: 生の記録は 30 日で消える。比較に使う数は、小さくまとめて、課題の記録と同じ所に置く。記録のファイルは増やさない。読み手が毎回、数十 MB を読まずに済む。
   捨てた案: 新しい記録のファイルを足す（記録が散っているという問題に、ファイルを 1 つ足すことになる）／measure が読むたびに生の記録から数える（7 日分で 1 GB 弱を毎回読む。30 日より前は数えられない）。
   細部: 内訳の骨は次のとおり。キーの名前と細目は、実装の課題が schema に書く。

   ```json
   {"breakdown": {
     "role": "worker",
     "coverage": {"sessions": 3, "traced": 3},
     "interactions": 12, "llm_ms": 1810000, "tool_ms": 640000, "blocked_ms": 0,
     "tokens": {"input": 1200, "output": 35000, "cache_read": 2400000, "cache_write": 180000},
     "errors": {"llm": 2, "tool": 5},
     "tools": [{"name": "Bash", "argv0": "go", "count": 14, "ms": 412000, "errors": 1}],
     "waits": {"owner_ms": 0, "review_ms": 540000, "ci_ms": 300000, "gone_ms": 0}}}
   ```

   `role` は、起動の記録の役である。`coverage` は、起動の記録にあるセッションのうち、生の記録に span が 1 つでもあったものの数である。サブエージェントの分は、親のセッションに入れる。`tools` は、時間の長い順の上から 10 個である。`waits` の `owner_ms` と `review_ms` と `gone_ms` は kanban の記録から、`ci_ms` は PR の checks を待つ command のツールの span から数える。
16. **2026-11-24 `andon measure` に内訳の節とプロファイルごとの節を足す（Chief Engineer が決めた。足すことは決めたこと 1 でオーナーが決めた）。** 内訳の節は、期間に片付いた課題の `breakdown` を役ごとに合わせて、次を出す。担当の課題の待ちの内訳。役ごとのトークンと、キャッシュ読みの割合。時間を使ったツールの上から 10 個。モデルの呼び出しとツールの失敗の数。内訳の無い課題の数。あわせて、期間の Chief of Staff のトークンと、全体に占める割合を出す。
   Chief of Staff には課題が無く、内訳を置く `outcome.json` が無い。この分だけは、役ごとの生の記録から数える。生の記録は 30 日で消えるので、数えられるのは残っている日の分だけである。期間がそれより前に掛かるときは、数えられた日数を添えて出す。長く残す数は、振り返りの入力に載せる（決めたこと 17）。
   プロファイルごとの節は、プロファイルごとに、課題の数と、実働とトークンの中央値と、gate の差し戻しの率と、レビューの周回の中央値を出す。
   `--json` にも同じ節を足す。
   理由: 前提 1 の、見えていない 3 つに当たる。
   捨てた案: 課題ごとの行に内訳を足す（今も課題ごとの行が千行を超える）／ドルに直したコストを出す（事実 21 の決定を覆す。サブスクリプションでは意味の薄い数である）。
17. **2026-11-24 振り返りの入力に、課題ごとの内訳と、直しの前後の数字を足す（Chief Engineer が決めた。足すことは決めたこと 1 でオーナーが決めた）。** `andon retro collect` は、全文の束に `breakdown` を足す。前の直しの一覧 `fixes[]` には、直しのマージの前と後の数字を足す。前と後は、それぞれ、マージの時刻より前と後に片付いた担当の課題の、近いほうから 30 件までである。出すのは、実働とトークンの中央値と、gate の差し戻しの率と、レビューの周回の中央値である。前か後が 10 件に満たないときは、数字を出さず、件数が足りないと書く。束には、振り返りの期間の Chief of Staff のトークンの合計と、数えられた日数も足す。束は振り返りの課題のフォルダに残るので、生の記録が消えたあとも、この数は残る。
   振り返りの担当は、直しの見立てを書くとき、再発の数に加えてこの数字を読む。数字だけで直しを戻す判定はしない。
   理由: 直しが効いたかを、今は再発の数だけで見ている（前提 2）。前後の数字は、直しと関係の無い変化も拾うので、判定でなく材料にする。
   捨てた案: 直しが当たったセッションだけを起動の記録の commit で選ぶ（確かだが、起動のたびに git の履歴を引く。まず時刻で分け、粗さが問題になってから改める）／数字が悪くなった直しを自動で戻す（skill の自己書き換えと同じで、ラインの変更になる。[design.md](../design.md) §1.9 の 5）。
18. **2026-11-24 比べる形はバージョンごとの表にせず、プロファイルごとと直しの前後にする（Chief Engineer が決めた）。** 入口では「skill とプロファイルのバージョンごとの比較」と言った。調べると、パッケージの commit は 176 種類あり、10 回以上起動されたものが無い（事実 7）。バージョンごとに並べても、1 行が数件にしかならない。
   理由: 比べたいのは、ある直しの前と後である。直しのマージの時刻で分ければ、前後に数十件ずつ集まる。
   捨てた案: バージョンごとの表を出す（1 行が 2 件足らずになる）／タグを打ったバージョンごとに並べる（直しとバージョンが 1 対 1 にならない）。

### Codex とほかの記録

19. **2026-11-24 Codex は別の課題で取り込み、最初に実測する。Codex の既定の利用統計には触らない（Chief Engineer が決めた）。** Codex の起動の行には、`andon otel env --codex` が出す `-c` の並びを渡す。ログとトレースの exporter を同じ受け口へ向け、`span_attributes` に決めたこと 6 の 3 つを載せる。`metrics_exporter` は書かない。
   実測で確かめるのは、`-c` で `otel` の設定が渡るか、対話の Codex が出すか、ログとトレースに何が載るか、ログを課題に結べるか、の 4 つである。結べないと分かったら、Codex の分は内訳の `coverage` に欠けとして出す。設計は変えない。
   理由: Codex の事実はソースを読んだだけで、動かしていない（事実 15）。担当の起動は 1 回で、主な使い道はレビュアーである（事実 7）。Claude Code の分を先に流せる。metrics の既定の送り先（事実 16）は、このテーマが足すものではない。止めるかは、外のサービスとの関わりの話で、オーナーが別に決める。
   - 追記（2026-12-05）: オーナーが 2026-12-05 に止めると決めた（事実 16 の追記）。`metrics_exporter` を書かないことは変わらず、統計は `analytics.enabled = false` で止める。
   捨てた案: Claude Code と同じ課題で取り込む（実測の結果で形が変わる分が、受け口の課題を止める）／`metrics_exporter = "none"` を一緒に書く（今の挙動を、このテーマのついでに変えることになる）。
20. **2026-11-24 セッションの記録から数える今のトークンは、そのまま残す（Chief Engineer が決めた）。** `andon measure` のトークンの節と、結果の記録の `sessions[].cost` は変えない。内訳のトークンは、別の数として並ぶ。2 つの数が近いことは、受け入れ条件 16 で確かめる。
   理由: トレースはベータで、受け口が止まれば欠ける。今の数えは、受け口と無関係に取れる。片方を消すのは、内訳が 30 日ほど欠けずに取れたと分かってからにする。
   捨てた案: 今の数えを消して、トレースから数える（受け口が止まった日のトークンが分からなくなる）。
21. **2026-11-24 ダイジェストと通知には、このテーマで何も足さない（Chief Engineer が決めた）。** ダイジェストの節は 8 つのままにする。通知の種類も足さない。受け口が止まったことは、オーナーにも Chief of Staff にも知らせない。
   理由: オーナーに届く量を増やさない。内訳は、オーナーが `andon measure` を打ったときと、振り返りが読むときに見える。受け口の欠けは、`andon measure` の「内訳の無い課題の数」に出る。
   捨てた案: ダイジェストに内訳の節を足す（[ADR-0044](0044-owner-digest.md) 決めたこと 6 を覆す）／受け口が止まったら通知する（記録が欠けるだけで、誰かが今すぐすることが無い）。
22. **2026-11-24 トレースの閲覧器は常設しない（Chief Engineer が決めた）。** 見たいときは、`andon trace <id> --otlp` の出力を閲覧器に読ませる。手順を [operate.md](../operate.md) に書く。閲覧器はイメージに入れない。
   理由: 常駐とポートを増やさない。端末の閲覧器 `otel-tui` は aqua の標準の登録簿にあり、セルの `local/aqua.yaml` に足せば入る（事実 17）。
   捨てた案: 閲覧器をイメージに入れて常駐させる（使わないセルにも常駐が増える）。
   - 追記（2026-12-16）: オーナーが 2026-12-16 に、手順の手数を減らすよう求めた。閲覧器は `andon issue trace <id> --open` の 1 行で開く。otel-tui は andon が決めたバージョンを aqua で取り、aqua の設定は andon のキャッシュの置き場に書いて、セルの `local/aqua.yaml` には書かない。閉じたら一時のファイルを消し、常設しないことは変わらない（[decisions/2026-12-16-adr-0060-trace-open-one-line.md](../decisions/2026-12-16-adr-0060-trace-open-one-line.md)）。
23. **2026-11-24 このテーマでは statechart のモデルを書かない（Chief Engineer が決めた）。** 理由は「問題」の節の最後の行のとおりである。

### 前の決定との関係

24. **2026-11-24 改善のループの前提のうち、受け口と保存先と常駐の 3 つを、この範囲で改める（オーナーが決めた）。** [ADR-0028](0028-improvement-loop.md) の前提 1 と 5 は、新しい受け口と常駐を足さないと言っていた。オーナーは 2026-11-24 に、セルの中に受け口を用意する向きを言った。この ADR は、ハーネスが出すトレースとログの受け口を 1 つと、その常駐を 1 つ足す。前提 4 は、新しい保存先を作らず、記録を kanban の課題のフォルダに置くと言っていた。この ADR は、生の記録だけを kanban の外の置き場に置く（決めたこと 9）。長く残す内訳は、前提 4 のとおり、kanban の課題のフォルダの `outcome.json` に置く（決めたこと 15）。ADR-0028 のほかの前提と決定は変えない。
   理由: 生の記録は、30 日で消す使い捨ての入力である。量は 30 日で 4 GB ほどになる。kanban の課題のフォルダは、gate と dispatcher が読む記録の正の置き場である。認証の無い口が受けた行を、そこへ直に書かせない。消す処理も、kanban の外で済ませる。
   捨てた案: 生の記録も kanban の課題のフォルダに置く（前提 4 は保てる。認証の無い受け口が kanban に書くことになり、寿命の片付けが kanban の中のファイルを消すことになる。課題の無い Chief of Staff の記録は、どのみち別の置き場が要る）。

## やらないこと（範囲の外。理由）

- **セルの外へ送ること。** 前提 5。外の監視の製品も選ばない。送る日が来たら、何を伏せてどこへ出すかを別に決める。
- **judge による採点と replay。** [design.md](../design.md) §1.9 の 4 のまま、最初のバージョンに入れない。
- **今の記録を、トレースから作り直す形に替えること。** 決めたこと 1。起動の記録、結果の記録、gate の記録は、今までどおり記録の正である。
- **andon の command と dispatcher とフックの計装。** 決めたこと 12。フックの所要時間は、Claude Code のイベント（`hook_execution_complete`）に載る。
- **Chief of Staff のターンを課題に割り当てること。** 決めたこと 13。役の合計と、全体に占める割合までを出す。
- **トークンをドルに直すこと。** 事実 21。Claude Code のイベントに載るコストの値は、落とさずに貯まるが、どこにも出さない。
- **Codex の既定の利用統計を止めること。** 決めたこと 19。2026-12-05 のオーナーの決定で、このテーマの外で止めた（事実 16 の追記）。
- **外のマシンで回した command のトレース。** [ADR-0050](0050-external-compute.md) は提案のままである。決まったとき、走らせた記録に載るマシンの名前を、段の表に足す。受け口をセルの外へ開けない。
- **知識の蓄え方についての記録。** オーナーが別のテーマにした。段の表（決めたこと 12）に行を足せる形にしてある。
- **オーナーが自分で打った `claude` の記録。** 決めたこと 5。
- **内訳の数字で、gate の判定や委譲を変えること。** 内訳は読むための数で、判定の入力にしない。

## 受け入れ条件（テストできる形。どの継ぎ目でテストするかを先に）

継ぎ目は 4 つである。受け口は、Go の `net/http/httptest` で立てて、見本の JSON を POST する。見本は、Claude Code v2.1.331 が実際に出した形を写し、個人の値を架空の値に置き換えたものを `testdata` に置く。段の組み立てと束ねは、偽の kanban のフォルダと偽の置き場のフォルダを読ませる。結果の記録は、dispatcher の今ある検査の口を使う。本物のセルで確かめるのは、条件 14 から 17 である。

1. 受け口に、resource 属性 `andon.project`・`andon.issue`・`andon.role` を持つ `/v1/traces` の見本を POST すると、200 が返り、その課題の `traces.jsonl` に 1 行が足される。足された行は OTLP の JSON として読め、span の数が見本と同じである。`/v1/logs` も同じである。証拠は `go test ./internal/otel/` の出力である。
2. 条件 1 で足された行に、`user.email`・`user.account_uuid`・`user.account_id`・`user.id`・`organization.id` の属性が無い。同じ検査で、見本にはその 5 つが在ることも確かめる。証拠は同じ検査の出力である。
3. 属性の値に GitHub のトークンの形を入れた見本を POST すると、足された行では、その値が伏せた印に替わっている。証拠は同じ検査の出力である。
4. `andon.issue` が `../x` の見本と、`andon.project` の無い見本は、200 が返り、何も書かれず、捨てた数が 1 ずつ増える。置き場のフォルダの外に、ファイルができない。証拠は同じ検査の出力である。
5. `/v1/metrics` への POST と、`Content-Type` が JSON でない POST は、4xx が返り、何も書かれない。証拠は同じ検査の出力である。
6. 最後に書いた時刻が 31 日前のファイルは、寿命の片付けで消え、29 日前のファイルは残る。合計が上限を超えるフォルダでは、古いファイルから消えて上限に収まる。片付けの処理が失敗を返しても、dispatcher の 1 巡は最後まで進む。証拠は同じ検査と `go test ./internal/dispatcher/` の出力である。
7. ラベルが `project` と `issue` だけで、課題のプロファイルが担当の端末として `andon otel env` を打つと、決めたこと 5 の細部の並びが出て、`OTEL_RESOURCE_ATTRIBUTES` に `andon.role=worker` と、ほかの 2 つの属性がある。プロファイルがレビュアーの課題では `andon.role=reviewer` になる。ラベル `role` が `chief-of-staff` の端末では、`andon.role=chief-of-staff` が出て、`andon.issue` が無い。`project.json` の `otel.enabled` が `false` のとき、`project.json` が schema を通らないとき、端末の id が無いとき、別のプロセスがポートを取っているときは、何も出さずに終了コード 0 で終わる。証拠は `go test ./internal/otel/` の出力である。
8. 偽の kanban と偽の置き場に対して `andon trace <id> --json` を打つと、決めたこと 12 の表の段が時刻の順に出る。起動の下に、その `session.id` の `interaction` が入り、その下にモデルの呼び出しとツールが入る。`parent` がこの課題のレビュアーの課題の起動と、レビュアーの課題のフォルダに置いた記録も、同じ木に入る。証拠は `go test ./internal/trace/` の出力である。
9. 同じ入力で `andon trace <id> --otlp` を打つと、出力の全部の span の `traceId` が同じで、親の無い span が 1 つだけである。同じ課題で 2 回打つと、`traceId` が同じである。証拠は同じ検査の出力である。
10. 置き場に記録の無い課題で `andon trace <id>` を打つと、段が出て、ハーネスの記録が無いという 1 行が出て、終了コードが 0 である。証拠は同じ検査の出力である。
11. dispatcher が片付けを拾うと、`outcome.json` に `breakdown` が入り、トークンの合計が、見本の `claude_code.llm_request` の合計と同じである。置き場に記録の無い課題では `breakdown` が `null` である。レビュアーの課題の `outcome.json` には、レビュアーの課題のフォルダの記録だけを数えた `breakdown` が入り、親の課題の `breakdown` にその分が入らない。どれも `schema/outcome.schema.json` に通る。証拠は `go test ./internal/dispatcher/` と、`tests/run --changed` の中の `tests/schema.sh` の出力である。
12. `breakdown` のある課題と無い課題を混ぜた偽の kanban で `andon measure --json` を打つと、内訳の節に、待ちの内訳と、役ごとのトークンと、内訳の無い課題の数がある。役ごとのトークンには、担当とレビュアーが別の行で出る。役ごとの置き場に 2 日分の記録を置くと、Chief of Staff のトークンと、数えられた日数の 2 が出る。プロファイルごとの節に、プロファイルごとの課題の数がある。`schema/measure.schema.json` に通る。証拠は `go test ./internal/measure/` と、`tests/run --changed` の中の `tests/schema.sh` の出力である。
13. 直しのマージの前に 12 件、後に 10 件の担当の課題がある偽の kanban で `andon retro collect` を打つと、その直しに前後の数字が出る。後が 9 件のときは、数字が無く、件数が足りないという理由が出る。証拠は `go test ./internal/retro/` の出力である。
14. セルに当てたあと、対話の Claude Code の担当を 1 人起動し、1 ターン以上動かす。その課題の `traces.jsonl` に、`claude_code.llm_request` の span が 1 つ以上あり、resource 属性に `andon.issue` と `andon.role` がある。`user.email` を持つ行が無い。証拠は、置き場のファイルに打った `jq` の出力である。当てたあとの検証の課題が、セルの本物で確かめる。対話のセッションで属性が載らないと分かったら、決めたこと 6 を見直す。
15. 同じ検証で、受け口のプロセスを止めてから担当を 1 人起動する。起動が通り、起動のあと受け口が listen している。その担当の端末を片付けたあとも、受け口が listen している。証拠は検証の課題の報告である。
16. 内訳を足した変更をセルに当てたあと、対話の Claude Code の担当の課題を 1 件片付ける。`andon trace <id>` に `claude_code.llm_request` が出る。`outcome.json` の `breakdown` のトークンの合計が、同じ課題の `sessions[].cost` のトークンの合計の上下 5% に入る。入らないときは、端末を片付けるときに最後の分が送られ切っていないかを調べ、結果を報告に書く。当てたあとの検証の課題が、セルの本物で確かめる。
    - 追記（2026-12-17）: 比べる前に、会話の記録に残らない裏の呼び出しのトークンを、内訳のトークンの合計から引く。裏の呼び出しは、課題の `traces.jsonl` の `claude_code.llm_request` の span のうち、`query_source_safe` があって、その値が `repl_main_thread` でも `agent.` で始まる名前でもないものである（プロンプトの提案・compact・タイトル作り・サブエージェントの要約など）。内訳は `claude_code.llm_request` の全部を数え、`sessions[].cost` は会話の記録（本筋とサブエージェントの `.jsonl`）に残る呼び出しだけを数えるので、引かないと裏の呼び出しの分だけ内訳が多くなる。`query_source_safe` の無い span は会話の呼び出しに数え、引かない。課題の `traces.jsonl` が無いか開けないときは、引く数が決まらないので比べず、未確認とする。検証の道の `.claude/skills/verify-andon/scripts/breakdown.sh`（`side_tokens`）が、PR https://github.com/mitaku/andon/pull/933 からこの形で比べている。上下 5% の線は変えない。
17. 対話の Codex のレビュアーを 1 人起動して片付ける。その課題のフォルダに、Codex の記録が 1 行以上ある。無いとき、課題に結べないときは、その事実と、内訳の `coverage` に欠けとして出ていることを、Codex の取り込みの課題の報告に書く。

## 価値の仮説

1. 誰の何が変わるか。オーナーと振り返りの担当が、課題の中でどの段とどのツールが時間とトークンを使ったかを、セッションの記録を手で読まずに引ける。振り返りが、直しの効きめを、再発の数に加えて前後の数字で見る。
2. 見る信号。外の信号は使わない。見るのは、課題の `library/outcome.json` の `breakdown` と、振り返りの課題の `library/retro.json` の、パターンの根拠と直しの見立ての文である。あわせて、オーナーが `andon trace` と `andon measure` の内訳を読んで何かを決めたかを、オーナーに聞く。
3. 見る日。2026-12-12。
4. 誰が要るか。オーナー。`andon measure` の内訳を 1 回読む。
5. 効いたとどう分かるか。見る日までの 7 日に片付いた担当の課題のうち、`breakdown` が `null` でないものが 9 割以上ある。見る日までに回った振り返りのうち、パターンの根拠か直しの見立てに、内訳か前後の数字を引いたものが 3 件以上ある。
6. 何があれば止めるか。振り返りが内訳も前後の数字も 1 度も引かず、オーナーも内訳を読んで決めたことが無いなら、既定を「送らない」に替える案をオーナーに出す。置き場が合計の上限に 2 回当たったら、寿命を縮める。`breakdown` のトークンが `sessions[].cost` と 2 割以上ずれる課題が続くなら、内訳を比較に使うのを止め、数え方を調べる。

## 構造の案（比べた 4 つ）

| 案 | 中身 | 大きさ | リスク | 再利用するもの | 捨てるもの |
|---|---|---|---|---|---|
| A | Collector の core の配布を常駐させ、ファイルへ書かせる | 設定 1 枚と、イメージへの道具の追加 | 別のバイナリの常駐になる。伏せる規則が 2 か所になる。ファイルの exporter は alpha | 標準の受け口 | 無い |
| B | andon のバイナリの中の受け口。段は kanban の記録から導く | Go のパッケージ 2 つと command 3 つ | OTLP の受け口を自前で持つ。protobuf を送る道具は受けられない | `internal/redact`、files のサーバの起動の形、今の記録の全部 | 無い |
| C | 受け口を持たず、セッションの記録から組み立てる | 今の `internal/sessionlog` の拡張 | 記録の形が公開の約束でない。30 日で消える | `internal/sessionlog` | OpenTelemetry に乗ること |
| D | andon の全部に SDK を入れ、1 本のトレースとして送る | 依存の追加と、command の全部の計装 | 対話のセッションが親を引き継がず、1 本にならない | 無い | 今の記録との重なりの整理が要る |

選んだのは B である。理由は決めたこと 2 と 12 に書いた。

## 依頼書に切る案（縦に薄く・依存だけ。切るのは Chief of Staff）

1. **受け口を足す。** `andon otel serve` と、置き場と、落とす属性と伏せる処理と、dispatcher が 1 日に 1 回走らせる寿命の片付け。決めたこと 2・3・8・9・10。[contract.md](../contract.md) に、置き場と行の形の節を足す。[dispatcher.md](../dispatcher.md) §7.2 の表に、受け口の行と片付けの行を足す。寿命と上限は、既定の値で回す。受け入れ条件 1〜6。依存は無い。
2. **Claude Code の起動に送る設定を渡す。** `andon otel env` と、boot と、`package/templates/` の Claude Code の起動の行と起動し直す行と、`project.json` の `otel`。決めたこと 4・5・6・7・11。`schema/project.schema.json` と [contract.md](../contract.md) §11 に `otel` を足し、片付けが寿命と上限をそこから読むようにする。検証の skill の機能の地図に、受け口の機能を足す。受け入れ条件 7・14・15。1 のあと。template を変えるので、セルに当てたあとの検証の課題が要る。
3. **`andon trace <id>` を足す。** 段の組み立てと、束ねと、3 つの出し方。決めたこと 12・13・14。[operate.md](../operate.md) に、閲覧器で開く手順と、止め方と、寿命を書く（決めたこと 22）。受け入れ条件 8〜10。1 のあと。検査は偽の置き場を読むので、2 を待たなくてよい。
4. **結果の記録に内訳を足す。** dispatcher と、`schema/outcome.schema.json` と、[contract.md](../contract.md) §19。決めたこと 15・20。受け入れ条件 11・16。2 と 3 のあと。条件 16 は、セルに当てたあとの検証の課題が確かめる。
5. **`andon measure` に内訳の節とプロファイルごとの節を足す。** 決めたこと 16・18。`schema/measure.schema.json` と [contract.md](../contract.md) §13。受け入れ条件 12。4 のあと。
6. **振り返りの入力に内訳と前後の数字を足す。** 決めたこと 17。`andon retro collect` と、[contract.md](../contract.md) §20 と、skill `retro` の、直しの見立ての読み方。受け入れ条件 13。4 のあと。
7. **Codex を取り込む。** 決めたこと 19。実測から始める。受け入れ条件 17。2 のあと。
8. **[design.md](../design.md) を揃える。** §1.9 の「記憶・指標」の行と、§2.2 の構成と、§4 の約束の要点に、受け口と内訳を足す。1 から 6 のどれかの PR に入れてもよい。
9. **観察の課題。** 見る日は 2026-12-12。6 のあと。

## 開いている問い（残った問い。決断の種類つき）

無い。決めたこと 7（載せる中身）と決めたこと 24（改善のループの前提を改める範囲と、生の記録の置き場）は、オーナーが 2026-11-24 に出口で答えた。どちらも Chief Engineer の推奨と同じだった。

## 出典

- [design.md](../design.md) §1.4・§1.8・§1.9・§2.2・§4、[contract.md](../contract.md) §11・§13・§18・§19・§20・§24、[dispatcher.md](../dispatcher.md)。
- [ADR-0011](0011-signals-and-value-loop.md)（価値の仮説）、[ADR-0028](0028-improvement-loop.md)（記録と振り返り）、[ADR-0039](0039-retro-scale-with-flow.md)（振り返りの回し方）、[ADR-0044](0044-owner-digest.md)（ダイジェストの節と、秘密の形を伏せる部品）、[ADR-0050](0050-external-compute.md)（外のマシン。提案）、[ADR-0051](0051-signals-flow-and-breaking-change.md)（工場の中の出来事と信号の記録）、[decisions/2026-11-12-measure-tokens.md](../decisions/2026-11-12-measure-tokens.md)（トークンの数え方と、ドルに直さないこと）。
- `internal/launch/launch.go`、`internal/dispatcher/outcome.go`、`internal/measure/tokens.go`、`internal/sessionlog/`、`internal/ledger/worked.go`、`internal/retro/retro.go`、`internal/redact/redact.go`、`internal/boot/start.go`、`internal/issue/lock.go`、`internal/spawn/spawn.go`、`package/templates/`、`package/compose.yaml`。
- Claude Code の文書「Monitoring」 https://code.claude.com/docs/en/monitoring-usage （2026-11-24 に読んだ。トレースの有効化、span の木、`TRACEPARENT` の扱い、本文を載せる設定、設定の置き場）。
- Codex のソース https://github.com/openai/codex のタグ `rust-v0.166.0`（`codex-rs/config/src/types.rs`、`codex-rs/otel/README.md`、`codex-rs/otel/src/config.rs`、`codex-rs/otel/src/trace_context.rs`）。
- OpenTelemetry Collector のファイルの exporter と redaction と transform の README https://github.com/open-telemetry/opentelemetry-collector-contrib 、core の配布の中身 https://github.com/open-telemetry/opentelemetry-collector-releases 、OTLP の仕様 https://opentelemetry.io/docs/specs/otlp/ 。
- オーナーが読んだ外の資料: Multica「Agent Platform of 2027」 https://x.com/jiayuan_jy/status/2124790534313312648 （作業の記録が欠けている層だという指摘と、調整に使うトークンとキャッシュ読みの割合の数。数は同社の計測）。
- オーナーの発言: 2026-11-24（テーマ、受け口をセルの中に置く向き、知識の蓄え方を別のテーマにすること、言い直しと前提 1〜6 への同意、範囲は「選んで広げる」、載せる中身は「ツールの詳細まで」、生の記録は「kanban の外に置く」、最後の確かめに「決めた」）。
