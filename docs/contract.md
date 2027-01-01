# Andon の機械向けの約束

- 状態: 設計の提案（2026-11-04 起草、2026-11-05 書き直し、2026-11-05 schema に合わせて直した、2026-11-07 [ADR-0006](adr/0006-survey-fix-decide.md) の候補・`deliverable`・問いの `scope` を足した、2026-11-09 オーナーの手直し `corrections.json`〈§14〉を足した、2026-11-10 [ADR-0011](adr/0011-signals-and-value-loop.md) の信号の記録〈§15〉・リリースの名前〈§16〉・`project.json` の `signals`〈§11〉・通知 `signal`〈§6〉を足した、2026-11-19 [ADR-0028](adr/0028-improvement-loop.md) の起動の記録〈§18〉と結果の記録〈§19〉と振り返りの入力〈§20〉を足し、同じ日にパターンの一覧〈§21〉を足した、2026-11-20 [ADR-0034](adr/0034-prevention-before-tests.md) の kanban の行〈§22〉と引き取れる課題〈§23〉を足し、同じ日に [ADR-0035](adr/0035-pstack-correct-and-verification-skill.md) の走らせた記録〈§24〉を足した、2026-11-21 [ADR-0042](adr/0042-owner-waits-do-not-stop-the-line.md) のオーナー待ち〈§25〉を足した、2026-11-22 [ADR-0044](adr/0044-owner-digest.md) のダイジェストの入力〈§26〉と中身〈§27〉と送った結果〈§28〉を足し、同じ日に [ADR-0049](adr/0049-owner-touches-by-kind.md) の介在回数の数え方で流れの数え〈§13〉をバージョン 2 にした、2026-11-24 [ADR-0059](adr/0059-board-leaves-old-done-to-history.md) のボードの課題〈§29〉を足し、同じ日にオーナー待ちの手作業の行に依頼書の手順とリンク〈§25〉を足し、同じ日に [ADR-0062](adr/0062-later-owner-waits.md) の置いておく印〈§2〉と、行が呼んでいるか〈§25〉を足した）。**正は `schema/`**（JSON Schema。draft 2020-12）で、この文書はそれを人が読めるように説明したもの。食い違えば schema が正。この文書の ```` ```json ```` の例は全部、`tests/schema.sh` がその節の schema に通す。

| 節 | schema |
|---|---|
| §2 kanban の項目 | `schema/issue-keys.schema.json` |
| §3 指摘 | `schema/findings.schema.json` |
| §4 報告の機械向けの部分 | `schema/report.schema.json` |
| §5 問い | `schema/question.schema.json` |
| §6 通知 | `schema/notification.schema.json` |
| §7 gate の条件表と記録 | `schema/gate.schema.json`（条件表か記録のどちらか一方に合う） |
| §11 プロジェクトの事実と委譲 | `schema/project.schema.json` |
| §12 候補の一覧 | `schema/candidates.schema.json` |
| §13 流れの数え（`andon metrics show --json` の出力） | `schema/measure.schema.json` |
| §14 オーナーの手直し | `schema/corrections.schema.json` |
| §15 信号の記録 | `schema/signal.schema.json` |
| §17 届けた通知の記録 | `schema/delivered.schema.json` |
| §18 起動の記録 | `schema/launch.schema.json` |
| §19 結果の記録 | `schema/outcome.schema.json` |
| §20 振り返りの入力（`andon retro collect` の出力） | `schema/retro.schema.json` |
| §21 パターンの一覧（`retro.json`） | `schema/patterns.schema.json` |
| §22 kanban の行（`log.jsonl`） | `schema/ledger/log.v3.schema.json` |
| §23 引き取れる課題（`kanban ready --json` の出力） | `schema/ledger/ready.v3.schema.json` |
| §24 走らせた記録（`runs/<n>.json`） | `schema/run.schema.json` |
| §25 オーナー待ち（`andon waiting list --json` の出力） | `schema/waiting.schema.json` |
| §26 ダイジェストの入力（`input.json`） | `schema/digest-input.schema.json` |
| §27 ダイジェストの中身（`digest.json`） | `schema/digest.schema.json` |
| §28 ダイジェストを送った結果（`sent.json`） | `schema/digest-sent.schema.json` |
| §29 ボードの課題（`andon issue board --json`・`andon issue history --json` の出力） | `schema/issue-board.schema.json` |
| §31 束の記録（`batch.jsonl`） | `schema/batch.schema.json` |
| §32 PR の Artifact を出した記録（`published.json`） | `schema/published.schema.json` |
| §33 担当が渡した変更の案内と画面の前後（`attached.json`） | `schema/attached.schema.json` |

`schema/process/` の2本（`workstream`・`state`）は、エージェントと機械の間の約束ではなく、オーナーが書く流れと状態の定義（`process/` の YAML）の形。読み方は [process/README.md](process/README.md)、検査は `tests/process.sh`（[ADR-0017](adr/0017-process-definitions.md)）。

- 読み手: command（`andon issue …`・`andon issue gate`・`andon triage`・`andon retro`・`andon delegation`・`andon metrics show`・`andon waiting list`・`andon digest`・`andon issue board`・`andon issue history`）・dispatcher（`andon dispatcher run`）・フック・ボード（オーナーの Interface）・振り返り。語は [design.md](design.md) §0.1。
- kanban を読み書きするコマンドは `kanban`（`cmd/kanban`。command と形式は [ledger.md](ledger.md)）。
- kanban の形式（形式 3。[ledger.md](ledger.md)・`schema/ledger/`）は Andon が持つ（[design.md](design.md) §3.5 で移した）。Andon のキーは「Any other key is allowed and kept」の上に置き、形式そのものを変えるときは形式のバージョンで変える。

## 0. 原則

1. **Markdown を読まない。** 依頼書・報告・レビューの報告・skill は人と AI のもの。機械が判定に使う値は、ここに並ぶ JSON／YAML のキーにだけ持つ（オーナーの決定 2026-11-04。仮設の工場で Markdown を正規表現で読む形は端が尽きなかった）。
   例外は次の5つだけで、どれも判定に使う値を読むのではなく、文から行や語を拾うか探すだけ。新しく足さない（4つ目は [ADR-0044](adr/0044-owner-digest.md) 決めたこと 6 が決めた。[記録](decisions/2026-11-22-digest-reads-decision-lines.md)。5つ目はオーナーが 2026-11-24 に決めた）。
   - `andon triage collect` は `done`・`review` の課題の `report.md` から `## Next`・`## オーナーに聞くこと`（古い見出し `## 人に聞くこと` も同じに読む）の節の行と、`For AGENTS.md:` の行を拾って項目にする。2 つの節の見送りの行も項目にし、`## Remember` の節の行とほかの節の見送りの行は項目にしない（[ADR-0087](adr/0087-triage-flow.md) 決めたこと 2。§15 の下のトリアージの読み方）（見出しが無い・読めない報告は `unreadable` の項目にして、トリアージの担当が自分で読む）。`## Gaps` の節の行は拾わない（知識の欠けの申告は `report.json` の `gaps` から拾う。§15 の下のトリアージの読み方）。`## Remember` の「計画との差:」で始まる行と、報告が無いか見出しの無いオーナーの課題（`who: person` かタイトルの末尾が「（オーナーの判断待ち）」。古い末尾「（人の判断待ち）」も同じに読む）は `unreadable` にもせず、項目にしない（[ADR-0030](adr/0030-triage-close-safety-net.md) 決めたこと 5 の 2。振り返り〈`report.json` の `remember`〉と `andon metrics show` の読み方は変わらない）。
   - `andon issue impact` は、マージした PR のファイルの path か名前が依頼書（`brief.md`）に出るかを探す（`brief_refs`。§6 の「マージのあとの影響」）。
   - `andon issue resume` と dispatcher（起き直したレビュアーを拾うとき）は、dispatcher がレビュアーの依頼書に書いた「対象: … commit <sha>。」の行から commit を引く（§8）。
   - `andon digest collect` は、課題の repo の `docs/` の文書の「決めたこと」の節から、Chief Engineer の印の付いた番号つきの行を拾う（§26 の `decided.decisions`。オーナーに見せるだけ）。
   - `andon dispatcher drain`（Chief of Staff の `Stop` フック）は、入力の最後の返事（`last_assistant_message`）から、オーナーへはふだんの言葉で言う語を探す。語の一覧は `internal/dispatcher/drain.go` の表で、用語集の Markdown は読まない（一致はテストが見る）。見つけたら言い換えを渡して言い直させるだけで、控えや通知の判定には使わない（§9 の `Stop` の行）。
2. **無い・読めない・知らない値は安全側に倒す。** gate は `needs_human`、dispatcher は送らない／起動しない、担当の command は止まって理由を1行出す。黙って既定に落とさない（既定があるキーはこの文書に「既定」と明記する）。
3. **1つの約束に1人の書き手。** `issue.yaml` の予約キーは Chief of Staff、`findings.json` はレビュアー、`report.json` と `candidates.json` とパターンの一覧（`retro.json`。§21）は担当、走らせた記録（§24）は担当が打つ `andon issue record`、問いの JSON は問うた者、通知と gate の記録とオーナーの手直し（`corrections.json`）と結果の記録（`outcome.json`。§19）と信号の記録（§15）は dispatcher、起動の記録（§18）はエージェントを起動する command、委譲と `project.json` はオーナー。履歴は `log.jsonl` の `by`（kanban）・端末のラベル・git の author（委譲）で照合する。
4. **読み手は知らないキーを無視し、書き手は知らないキーを保つ**（ledger-format の互換の規則と同じ）。キーを増やすのはバージョンを上げない。キーを消す・意味を変えるのはバージョンを上げ、`schema/` の `$id` と `docs/decisions.md` に書く。
5. **置き場は kanban の中。** 担当が worktree の外に書いてよい唯一の場所 `issues/<id>/library/` を、機械向けの置き場にも使う。作業側が別のマシンのときは `<worktree>.issue/outbox/` に書き、dispatcher が引いて同じ場所に置く（design.md §1.5）。`project.json`（委譲を含む）だけはセルの repo（§11。書き手がオーナーだから）。ハーネスの生のトレースとログ（§30）も、dispatcher の控えと記録（§1 の `~/.local/state/andon/dispatcher/`）と同じく kanban の外の volume に置く（認証の無い受け口が kanban に直に書かず、寿命の片付けが kanban の中を消さないため。[ADR-0060](adr/0060-otel-trace.md) 決めたこと 24）。長く残す内訳は kanban の中の `outcome.json`（§19）に置く。
6. **形は小さく、テストで固定する。** キーは名前を決めたものだけ（余分なキーは書かない。読み手は無視する）。schema は書き手の約束なので、知らないキーを拒む（`additionalProperties: false`。kanban の項目 §2 と委譲の値を除く）。`tests/schema.sh` が例と schema を突き合わせる。command（`andon issue`・`andon issue gate`・`andon delegation`）の出力も `tests/schema.sh` が schema に通す（`tests/andon-issue.sh`・`tests/andon-gate.sh` に書かせる）。加えて `andon` は、約束の JSON を書く前に、自分に埋め込んだ `schema/` の直下の schema と照らし、合わなければ書かない。command は 0 でない終了コードで終わり、dispatcher はその巡の控えを書かずにログに1行出す（[ADR-0034](adr/0034-prevention-before-tests.md) 決めたこと 6）。検査器は1つで、既製の Go の検査器（`github.com/google/jsonschema-go`）に拡張のキーワード `uniqueKeys` を足したもの（`internal/contract`）。テストとセルで JSON を照らすのも同じ検査器で、口は `andon schema check <schema> <json>`（`<schema>` は `report` などの名前か `*.schema.json` のパス。合えば 0、合わなければ 1、検査できなければ 2）。検査器の知らないキーワードがある schema は、黙って飛ばさずに検査できないとして断る。検査器は Go の正規表現を使うので、`pattern` は ECMA-262 と Go で同じ意味になる書き方だけを使う（schema そのものの決まりは `schema_check.py lint` が見る）。

## 1. 置き場と書き手

```
projects/<slug>/kanban/
  config.yaml                     chief_of_staff（kanban config set。Chief of Staff の端末）
  issues/<id>/
    issue.yaml                     kanban の項目 ＋ Andon の予約キー（§2。Chief of Staff が kanban set）
    brief.md                      人・AI 用（Settings は写し。機械は判定に読まない。例外は §0 の1）
    report.md                     人・AI 用（機械は判定に読まない。例外は §0 の1）
    questions.yaml                kanban の問い（§5。text は人向け）
    library/
      report.json                 担当（§4）
      findings.json               レビュアー（§3。レビュアーの課題の側）
      candidates.json             担当（§12。調べる課題の成果と、範囲の問いで止まる直す課題）
      questions/<n>.json          問うた者（§5）
      runs/<n>.json・<n>.log      andon issue record（§24。担当が打つ。走らせた記録と出力。書き足すだけ）
      gate/<head sha>.json        andon issue gate（§7。gate の記録。andon issue merge が回し、マージしたら merged を書く）
      corrections.json            dispatcher（§14。finish〈done〉のとき1回だけ。オーナーの手直し: 問いの答え・PR の上の直し・指摘の覆し。design.md §1.9 の (b)）
      launches.jsonl              エージェントを起動する command（§18。起動のたびに1行足す。バージョンと起動行）
      outcome.json                dispatcher（§19。finish〈done〉のとき1回だけ。結果・gate の判定・実働・セッションごとのコスト）
      retro.json                  振り返りの担当（§21。andon retro patterns が検査して書く。パターンの一覧）
      retro-applied.json          andon retro apply（§21。Chief of Staff が打つ。足した課題と捨てたパターン）
      batch.jsonl                 andon task（§31。束の課題の行の記録。行を足した・済んだ・持ち越した。追記だけ）
      artifacts/published.json    andon issue publish（§32。PR の Artifacts に何を出したか。判定した head ごとに最後の回）
      artifacts/attached.json     andon issue attach（§33。担当が渡した変更の案内と画面の前後。中身は artifacts/files/<hash>.md・.png）
  chief-of-staff/launches.jsonl   andon open（§18。Chief of Staff は課題を持たないので kanban の直下）
  routines/<name>.yaml            オーナー（kanban のルーチン。形式は ledger.md。Andon が読む欄 idle_hours は §22 の下）
  log.jsonl                       kanban の CLI が書く（§22）。by で履歴を照合
projects/<slug>/project.json      オーナー（§11。書いてよい repo・委譲など。セルの repo。git の履歴が照合の元）
~/.local/state/andon/dispatcher/<slug>.json   dispatcher の控え（§6。kanban の外）
~/.local/state/andon/dispatcher/<slug>.signals.json   dispatcher（§15。外の信号の記録。kanban の外）
~/.local/state/andon/dispatcher/<slug>.merge.json   andon issue merge（§6。gate のあとのマージと片付けの記録。dispatcher は読むだけ。kanban の外）
~/.local/state/andon/dispatcher/<slug>.recorded.jsonl   dispatcher（§6。記録だけの通知。1行1件・追記だけ。kanban の外）
~/.local/state/andon/dispatcher/<slug>.delivered.jsonl  dispatcher（§17。届けた通知の記録。渡したターン1つに1行・追記だけ。kanban の外）
~/.local/state/andon/dispatcher/<slug>.slots.jsonl  dispatcher（dispatcher.md §2.20。並行の枠の数。5 分に1行・追記だけ。schema は無い。kanban の外）
~/.local/state/andon/dispatcher/.memory.json   dispatcher（§6 の memory。線を超えたと積んだか。セルに1つ。kanban の外）
~/.local/state/andon/otel/<slug>/issues/<id>/traces.jsonl・logs.jsonl   andon otel serve（§30。ハーネスのトレースとログ。課題ごと・追記だけ。kanban の外）
~/.local/state/andon/otel/<slug>/roles/<role>/<日付>.traces.jsonl・.logs.jsonl   andon otel serve（§30。課題の属性の無い役の分。kanban の外）
```

## 2. kanban の項目（`issue.yaml` の Andon の予約キー）

依頼書の `## Settings` の**正**。Chief of Staff が課題を足すときに `andon issue create "<タイトル>" … review=on must_fix=major …` で書き、あとで変えるときは `kanban set <id> review=on …` で書く。依頼書の欄は人が読む写しで、command が予約キーから書く。

| キー | 値 | 無いとき | 書き手 | 読み手 | 意味 |
|---|---|---|---|---|---|
| `review` | `on` / `off` | gate は `needs_human`（レビューの照合を回さない）。dispatcher は「レビューを頼まれても起動しない」 | Chief of Staff | gate・dispatcher・担当 | 独立レビューを工程に入れるか |
| `must_fix` | `critical` / `major` / `minor` / `trivial` | gate は `needs_human` | Chief of Staff | gate・担当 | この重さ以上の指摘は担当が直す |
| `reviewer` | プロファイルの名前（`codex-review` / `agy-review` / `claude-review`） | 既定: 規則の値（下の「レビュアーを選ぶ規則」。`project.json` に並びが無ければ、Claude → `codex-review`、Codex → `claude-review`） | Chief of Staff・`andon issue create`（`review=on` で渡さなければ規則の値） | dispatcher（起動する）・gate（別ブランドの照合） | レビュアーのプロファイル |
| `review_rounds` | 1 以上の整数（を表す文字列。下の注） | 既定: `"2"` | Chief of Staff | dispatcher・担当 | 頼める回数の上限。超えた回は `report.json` の `review_request.extra` で頼み、起動するかは dispatcher ではなく Chief of Staff が決める |
| `merge` | `auto` / `person` | 既定: `person`（安全側） | Chief of Staff | dispatcher・gate | `auto`: gate が approve し、委譲（§11）の `merge` がそのレベルを許していれば dispatcher がマージし finish する。`person`: approve でも止まり、オーナーに通知する。**委譲の範囲を広げることはできない**（狭めるだけ） |
| `machine` | hcの machine の名前 | 既定: 指揮側と同じマシン | Chief of Staff | `andon issue start`・dispatcher | 作業側（担当・レビュアー）を起動するマシン。**まだ使えない**: `machine` のある課題は `andon issue start` と `resume` が起動せずに止まる（黙って指揮側で起動しない） |
| `deliverable` | `pr` / `candidates` / `report` | 既定: `pr` | Chief of Staff（依頼書の Settings の `Deliverable:` の写し。点検のルーチンが足した課題の `report` は、`andon issue start` が Chief of Staff の端末で書く。下の「起動の前の確かめ」） | `andon issue submit`・dispatcher・`andon issue gate`・ボード・担当 | 課題の成果の形。値ごと・読み手ごとの振る舞いと照合は、下の「成果の形の読み方」の表が正。`pr`: PR（直す課題・Chief Engineer の文書）。`report`: 成果は報告で、PR は無くてもよい（当てたあとの検証・点検のルーチンが足した課題・マージ後のレビュー・報告だけを求める repo のある課題）。出した PR は `pr` の課題と同じ道を通る。書いた時点の Chief of Staff が書いたときだけ信じる（[ADR-0066](adr/0066-deliverable-report.md) 決めたこと 2〜5・10）。`candidates`: PR を出さず `library/candidates.json`（§12）が成果（調べる課題）。`andon issue submit` は `pr` の代わりに `candidates.json` が在って形が合い（repo があれば）`commit` が `HEAD` と同じことを確かめる。dispatcher は `report` の通知だけ届けて（PR が無いので `review` ではない）、gate を回さず、`review_request` があっても起動しない。`andon issue gate` を手で打てば回さずに終了コード 3（[ADR-0006](adr/0006-survey-fix-decide.md) 決めたこと 7）。`andon issue submit` と dispatcher は、値が `candidates` なら履歴の照合が外れていても `candidates` として読む（Chief of Staff が起き直して書き直す前でも PR を求めない。照合が外れていると、`andon issue gate` は理由の1行でそう言う。決めたこと 17） |
| `estimate` | `small` / `medium` / `large`（段→分は下の表） | 見込み無し（既定の段で埋めない。比べず、記録に「見込み無し」と数える） | Chief of Staff（依頼書を切るとき。依頼書の Settings の `Estimate:` の写し。段の名 小・中・大） | dispatcher・`andon metrics show`・担当 | 課題の大きさの見込み（目安であって上限ではない）。担当の課題（直す・調べる）だけ。レビュアー・Chief Engineer の課題には置かない（[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 2・3・8） |
| `only_owner` | 空でない 1 行の文字列（オーナーにしかできない理由） | 手作業の印が無い（`who: person` の課題なら、灯りの種類の問いが無ければ判断として数える） | Chief of Staff（`andon task create`。`kanban set <id> who=person only_owner="<理由>"` でも書ける）・`andon triage apply`（手作業の `person`） | `andon waiting list` | オーナーの課題（`who: person`）が手作業だという印。`andon waiting list` は、この印を持つオーナーの課題を手作業（§25 の `task`）に数え、値の 1 行目を行の `reason` に出す。`who: person` が無い課題の印は読まない。履歴の照合はしない（[ADR-0057](adr/0057-owner-issue-decision-or-hand-work.md) 決めたこと 2・3） |
| `acceptance` | 受け入れ条件の番号をコンマで並べた文字列（`4,13`。空白を入れない）。報告の `acceptance[].id` とは、A の後に数字だけが続く番号を数字だけと同じ番号と読んで照らす（`A4` と `4` は同じ。`A04` と `A4` は別。`internal/ledger` の `AcceptanceKey`） | 番号を持たない課題（何も確かめない） | Chief of Staff（Chief Engineer の文書から課題を切るとき。依頼書の完了条件が名指す番号の写し） | `andon issue submit`・担当 | 課題が満たす受け入れ条件。`andon issue submit` は、番号ごとに `report.json` の `acceptance[]` に同じ `id` の行（`pass`・`fail`・`manual` のどれでもよい）が無ければ断り、足りない番号を出す。形が違う値も断る（黙って通さない）。履歴の照合は見ない（担当が書き換えても、求める行が増えるか、キーを消して今までどおりになるだけ。[ADR-0035](adr/0035-pstack-correct-and-verification-skill.md) 決めたこと 3） |
| `hold` | 理由の課題の id（`A-0015`。1つ） | 止めていない | Chief of Staff（`andon issue hold <id> <理由の課題>` が書き、`andon issue unhold <id>` が消す） | `andon issue gate`・dispatcher（`andon issue merge`・`settle`）・`andon waiting list` | Chief of Staff が、理由の課題の答えが担当の直しに入るまで、この課題の PR を止めている（[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 7〜11）。止めている間、gate は回らず（`andon issue gate` は GitHub を読まずに `wait`。§7）、dispatcher はマージせず、判定のあとに止めたら判定を捨てて gate の問いを閉じ、PR の印は黄（`andon gate: メンテナーの確認を待っています`）。`andon waiting list` はマージの依頼に出さず、理由の課題の行の `holds` に数える（§25）。理由の課題が done になっても外れない（dispatcher が通知 `hold` で1回知らせる。§6）。値が空でも、最後にこのキーを変えた行を書いたのがこの課題の担当かそのレビュアーの端末なら、止めているものとして読む（担当が自分で外せないように。理由は消す直前の値）。止め（`log.jsonl`・子の課題の一覧）を読めなければ止めているものとして扱う |
| `later` | 空でない 1 行の文字列（急がない理由。改行があれば 1 行目だけを読む） | 置いておかない（オーナー待ちの行は呼ぶ） | Chief of Staff（`kanban set <id> later="<理由>"` で書き、`kanban set <id> later=` で消す）・Chief of Staff の端末で打った `andon issue ask --new --later`（§5）・`andon triage apply`（`later` が理由の `person`）・`andon retro apply`（「Andon へ伝えるか」の課題。決まった理由）・Chief of Staff の端末で打った `andon task create` と `andon triage apply`（束を作るときの決まった理由と、束でない手作業の `--later`。`andon task call` が束の印を消す。§31） | `andon waiting list` | オーナー待ち（判断と手作業）を、行燈を灯さずに置いておく印（[ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 3）。読むのは、オーナーの課題（`who: person`）か、状態が `todo` か `queued` の課題だけで、そのような課題を「置いておける課題」と呼ぶ。`doing` か `review` の、オーナーの課題でない課題の印は読まない。照合は下の「履歴の照合」と違い、このキーを最後に変えた行の書き手を、**その行の時点の** Chief of Staff の端末と比べる（`log.jsonl` の `chief_of_staff` の config の行を順に辿る。config の行が 1 つも無い kanban では今の `chief_of_staff` と比べる）。Chief of Staff が起き直しても打ち直さない。照合が外れた印は無いものとして読む。印があっても呼ぶ条件は §25 の `call` |
| `later_until` | `YYYY-MM-DD` | 日付で呼び戻さない | Chief of Staff（`kanban set <id> later_until=<日付>`）・Chief of Staff の端末で打った `andon issue ask --new --until`（§5）と `andon task create --until`・`andon triage apply`（`person` の `later_until`） | `andon waiting list` | 印 `later` のある課題を、この日（`config.yaml` の `timezone`。無ければ UTC）から呼ぶ（[ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 3・4）。照合は `later` と同じで、外れたとき（その時点の Chief of Staff でない端末が最後に書いたか消したとき）と、形の違う値（文字列でない値を含む）は、日が来たものとして読む |
| `batch` | 束を呼ぶ時の名前（英小文字・数字・`-` で、英小文字か数字で始まる。package が決める値は `rebuild`〈次にセルを作り直したあと〉の 1 つ） | 束でない | `andon task create --batch`・`andon triage apply`（`batch` のある手作業の `person`）。どちらも Chief of Staff の端末だけが打てる | `andon task`・`andon triage collect` | この課題は手作業の束である（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 11）。束は `who: person`・`only_owner`・`later` と一緒に1つの `kanban set` で書く。行は束の課題の `library/batch.jsonl`（§31）に持ち、依頼書は command が記録から作り直す。同じ値の置いてある束（`later` があり片付いていない）はプロジェクトに 1 本までで、`andon task create` と apply はそこへ行を足し、無ければ作る。`andon task call` は束の `later` と `later_until` を消して呼ぶ行にする（呼んだ束は行を足さない）。`andon task close` は行を済みにする。課題を閉じるのは Chief of Staff の `kanban done`。`andon waiting list` はこのキーを読まず、束は手作業の 1 行（§25 の `task`）として出る。履歴の照合はしない（置いておく印 `later` の照合は今までどおり） |
| `stacked_on` | 前の課題の id（`A-0015`。1つ。`after` にある課題） | 積んでいない | Chief of Staff の端末（`andon issue start` が積んで起動するとき、`branch`・`worktree` と一緒に1つの `kanban set` で書く。§8）。消すのは担当の載せ替え | kanban（待つ相手の数え）・`andon issue gate`・照合・dispatcher | この課題は、前の課題の PR の branch の上に積んで起動した（[ADR-0067](adr/0067-stacked-start.md) 決めたこと 5）。kanban は、この課題が名指す前の課題を待つ相手に数えないので、前の課題が `review` のままでも `kanban start` で `doing` に戻れる（`after` は書き換えない）。照合は `later` と同じく、このキーと `stacked_base` を最後に変えた行の書き手を**その行の時点の** Chief of Staff の端末と比べ、値が今の値と同じときだけ信じる（2 つとも信じられるときだけ積んだ課題として読む。`internal/ledger` の `Stacked`）。信じられないキーは無いものとして読む（担当が自分で書いても積んだ課題にならない） |
| `stacked_base` | 分かれ目の commit（40 桁の小文字の SHA。積んだ課題の branch を切った時の、前の課題の PR の head） | 積んでいない | `stacked_on` と同じ | `andon issue gate`・照合・dispatcher | 積んでいる間の差分の起点（[ADR-0067](adr/0067-stacked-start.md) 決めたこと 9）。gate の変更したファイルと差分（レベルの判定と行数）、レビューが要るかの判定、照合の今の head の差分、レビュアーの依頼書、詰まりの兆し（大きい差分）は、ここから head までで数える（GitHub の PR の差分は使わず、gate はファイルの件数を GitHub の数と比べない）。信じ方は `stacked_on` と同じ |
| `review_base` | レビューが見た差分の起点の commit（40 桁の小文字の SHA） | 既定の branch との merge-base から数える | dispatcher（`terminal:dispatcher`。積んだ課題のレビュアーを起動するとき、レビュアーの課題に書く） | 照合・dispatcher（再レビューの範囲） | レビュアーの課題のキー。積んだ課題のレビューが見た差分の起点（その時の `stacked_base`。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 9）。照合は、レビューした commit の差分をここから数えるので、前の課題が main に入って載せ替えたあとも、衝突の無い載せ替えならレビューが新しい head に引き継がれる。再レビューの範囲は、前の回のレビュアーの課題のこの値を前の回の起点に取る。最後に変えた行の書き手が dispatcher の端末で、値が今の値と同じときだけ信じる（`internal/ledger` の `ReviewBase`） |

`kanban show <id> --json` の `.issue`（Andon の予約キー以外は kanban の形式のキー）:

```json
{"id": "A-0012", "title": "andon issue submit を足す", "status": "doing",
 "review": "on", "must_fix": "major", "reviewer": "codex-review",
 "review_rounds": "2", "merge": "person", "machine": "vps", "deliverable": "pr",
 "estimate": "medium", "acceptance": "4,13", "hold": "A-0015",
 "later": "急がない。次のリリースで決めればよい", "later_until": "2026-12-01",
 "stacked_on": "A-0011", "stacked_base": "0123456789abcdef0123456789abcdef01234567"}
```

`estimate` の段→分（値の意味。待ちを除いた実働の目安で、規則ではない。[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 3・11 の 7・12）:

| 値（依頼書の Settings の段の名） | 分 |
|---|---|
| `small`（小） | 30 |
| `medium`（中） | 60 |
| `large`（大） | 90 |

表の正は `internal/ledger` の `EstimateMinutes`（Go の定数はこれ1つ。dispatcher と `andon metrics show` が読む）。待ちを除いた実働の数え方（[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 5）は同じ所の `Worked`。

- **値は全部文字列**。`kanban set` は値を文字列で書くので、`review_rounds` も `"2"`（1 以上の整数を表す数字の列）。YAML に手で `review_rounds: 2` と書いた数は schema を通らない（読み手は「無い」として既定を使う）。
- kanban の形式は知らないキーを許して保つので、この schema は**知らないキーを拒まない**。どれも必須ではない（無いときの振る舞いは上の表）。
- **履歴の照合**: gate と dispatcher は、`log.jsonl` でそのキーを最後に変えた行の `by` が `terminal:<config.yaml の chief_of_staff>` で、その値が今の `issue.yaml` と同じときだけ信じる。違えば `needs_human`。`chief_of_staff` が無ければ信じない。`log.jsonl` の id は 4 桁に揃えて読む（移す前の行は `A-5` のまま。[ledger.md](ledger.md) の Writing）。照合は 2 つあり、上は 1 つ目の説明である。
  - 今の端末と比べる照合（`internal/ledger` の `Trusted`）: 上のとおり今の `chief_of_staff` と比べる。起き直したら打ち直す決まりの予約キー（`merge` など）に使う。
  - 書いた時点の Chief of Staff と比べる照合（`internal/ledger` の `TrustedThen`）: 最後に変えた行の時点の Chief of Staff の端末と比べる。起き直しても打ち直さない値（`later`・`later_until`・`stacked_on`・`stacked_base`、`deliverable` の `report`）に使う。
- **レビュアーの課題**（`parent` が元の課題で `profile` が実装と別ブランドの `*-review`）は、作成の行（最初の `add`）の `by` が `terminal:<chief_of_staff>` か `terminal:dispatcher`（dispatcher が起動したもの）のときだけ、gate と `andon issue submit` がレビューに数える。id は `<元の課題の id>-r<回>`（`A-0005-r1`。dispatcher が `kanban add --round <回>` で付ける。2026-11-06 より前の子は通し番号のまま読む。[ledger.md](ledger.md) の Writing）。数えるのは id の形ではなく `parent` と `profile`。
- **レビュアーを選ぶ規則**（[ADR-0070](adr/0070-reviewer-harness-per-cell.md) 決めたこと 7）: 候補の順は、担当のブランドで決まる。担当が Claude のときは、`project.json` の `chief_of_staff.reviewers`（§11。無いか読めなければ `["codex-review"]`）の順である。担当が Claude でないときは、`claude-review` が先で、そのあとに並びの順である。どちらも、担当と同じブランドの候補を除く。規則の値は、この順の先頭である。`reviewer` に値があればそれを使い、無ければ（`review` が `off` の課題）読むときに規則の値を使う。値は課題を足したときに決まるので、並びをあとで書き換えても、もう足した課題の `reviewer` は変わらない（書き直すのは Chief of Staff）。ブランドは `internal/ledger` のハーネスの表（`Harnesses`）が名前の頭から決める（`codex` で始まれば `codex`、`agy` で始まれば `agy`、ほかは `claude`）。gate の別ブランドの照合は並びを読まない。
- 値の綴りは小文字（`machine` を除く）。知らない値は「無い」と同じ。
- `estimate` も履歴の照合を要る（最後に変えたのが Chief of Staff でなければ「無い」）。要らないと担当が自分の課題の見込みを書き換えてズレを消せる。Chief of Staff が起動し直してアドレスが変わったら、ほかの予約キーと一緒に打ち直す（打ち直さないと見込みが「無し」になる。[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 11 の 5）。
- 読み手が `kanban show <id> --json` の `.issue` から取る（ファイルを直接読まない）。
- **起動の前の確かめ**: `andon issue start` は、要るキーが無い・知らない値か、履歴の照合が外れている課題を起動せずに終了コード 1 で断り、キーの名前と、Chief of Staff の端末で打てば直る `kanban set` の行を最後に出す（無いキーは値を選ぶ場所を残し、コマンドは値を書かない）。要るキーは `review`・`estimate` と、PR を出す課題（repo があって `deliverable` が `candidates` でない。`report` の課題も PR を出すことがあるので含む）なら `must_fix`・`merge`、そのうえ `review` が `off` でなければ `reviewer`・`review_rounds`（`off` でも値があれば確かめる。差分がレベル B・C なら dispatcher はレビュアーを起動し、値のあるキーに照合を求める）。`reviewer` が無いときに出す `kanban set` の行の選択肢は候補の順に並べ、値が候補（上の規則）に無い別ブランドのレビュアー（並びに無いもの）のときも、候補を並べて断る。担当と同じブランドの値は断らない（あとで担当の `profile` を替えた課題。gate がそのレビューを数えないだけ。ADR-0070 決めたこと 7 の「やらないこと」）。Chief Engineer の課題は見ない（[決定](decisions/2026-11-22-issue-start-refuses-unset-settings.md)）。ただしルーチンが足した課題（`log.jsonl` に `by: routine:<名前>`・`fired: <id>` の行がある）と、トリアージの apply が足した課題（仕分けの記録の `created_issue`、または足す前の印 `adding` と同じタイトルで、Chief of Staff の端末が足した課題。`log.jsonl` に足した行が無い課題〈`kanban add` が `issue.yaml` を書いたあと行を足す前に止まったもの〉は、印を残した時刻 `adding_at` より後に作られた〈`created`〉ときだけ数える。`log.jsonl` が空なら数えない。apply が予約キーを書く前に止まった課題）は、Chief of Staff の端末で打てば、無いキーと、既定と同じ値なのに照合が外れたキーを既定（下）で書いてから起動する（`--dry-run` は書かない。既定と違う値は変えない。`merge` は、委譲で既定が `auto` でも、照合の外れた値を書き直すのは `person` だけで、照合の外れた `auto` は断る。[決定](decisions/2026-11-23-commands-write-default-settings.md)）。ルーチンが足した課題のうち点検の課題（`repo` があり、タイトルが「点検: 」で始まる）は、同じときに `deliverable` も `report` で書く。書くのは、キーが無いときと、値が `report` なのに書いた時点の Chief of Staff が書いていない（下の「成果の形の読み方」で `pr` と読む）ときだけで、`pr` など違う値は変えない。Chief of Staff でない端末で打つと書けないので、点検の課題を `pr` のまま起動せず、`kanban set <id> deliverable=report` の行を出して断る（ルーチンは予約キーを書けないので、Chief of Staff の手で打っていた印を起動の口が書く。[ADR-0066](adr/0066-deliverable-report.md) 決めたこと 4）。
- **課題を足すとき**: `andon issue create "<タイトル>" [kanban add の旗…] [<key>=<value>…] [--reason <key>=<理由>]…` は、受ける予約キー（`review`・`must_fix`・`reviewer`・`review_rounds`・`merge`・`deliverable`・`estimate`・`acceptance`）の値を1つずつこの schema で確かめ、予約キーでないキー（`machine`・`hold`・`later` などの印も受けない）か知らない値があれば、何も足さずに終了コード 1 で断る。`reviewer` を渡せば、その値が候補（上の規則）に無いとき、候補を並べて何も足さずに断る。`review=on` を渡して `reviewer` を渡さなければ、規則の値を書く（Chief Engineer とレビュアーの課題には書かない）。`project.json` の並びを読めなければ既定の並びで続け、理由を 1 行出す。確かめが通れば `kanban add` で課題を足し、`kanban set` で予約キーを書き（書き手は打った端末なので、Chief of Staff の端末で打てば履歴の照合が通る）、依頼書の `## Settings` の写しを下の書き直しと同じ決まりで書く（`--reason` の理由は既定から変えた行の `★` に続けて書く）。最後に足した id と、次に打つ1手（揃っていれば `andon issue start <id>`、`andon issue start` が求めるキーが足りなければそれを書く `kanban set` の行）を出す。`--dry-run` は何も書かずに、書くはずの依頼書を出す。信号から切る課題は `--signal <key> [--link <url>]…` を足す: `key` を信号の記録（§15）で引き、無ければ断り、あれば `links` に信号の `url`・`key`・`--link` の URL を書く。`--signal` の課題は依頼書（`--brief`）に `--expect fail` を書いた「再現:」の行が要り、無ければ断る。同じ `key` を `links` に持つ done でない課題があるとき、依頼書がほかの信号も指すときも断る。`--signal` を渡さずに依頼書が `active: true`・`weight: now` の信号の今の `url` か `key` を指していれば、何も足さずに断る（記録が読めなければ1行出して続ける）。依頼書は `--brief <ファイル>` でも、確かめた中身を `kanban add` に標準入力で渡す。`kanban add` と `kanban set` はそのまま残る（[ADR-0053](adr/0053-command-system.md) 決めたこと 18）。
- **起動の前の写しの書き直し**: `andon issue start` と `andon issue resume` は、確かめを通って既定を書いたあと、担当を起動する前に、依頼書の `## Settings` の写し（見出しの直後に続く `- 名前: 値` の行）を予約キーに合わせて書き直す。課題を足したあと `kanban set` で予約キーを書き直しても、担当に渡る写しが正と食い違わないようにするため。行の値は `SettingsFor` が読む値（gate・dispatcher が読む値と同じ。知らない値は既定か空。`reviewer` の既定は規則の値）で、値の頭が同じ行と知らない名前の行はそのまま残し、値の無い行は消し、行の無いキーで `issue.yaml` にあるものは並びの末尾に足す。写しの後ろ（地の文・追記の節）は触らない。見出しが無い依頼書には、末尾に空行を挟んで欄を足す（予約キーが1つも無ければ足さない）。command が書く行のうち、既定（`brief.md` の表の既定。`reviewer` は規則の値）から変えた行には行末に `★` を付ける。見込みと受け入れ条件には既定が無いので付けない（[ADR-0053](adr/0053-command-system.md) 決めたこと 19）。見出しが2つ以上あればどれも書き直し、コード例（```か~~~の囲み。閉じるのは開いたのと同じ文字で同じ数以上の並び）の中の見出しは触らない。kanban の CLI と同じ鍵（`kanban/.lock`）を取ってから依頼書を読み直し（確かめのあと書くまでの間に足された追記を消さない）、一時のファイルから置き換える。`--dry-run` は書き直したものを出すだけで書かない。予約キーを置かない Chief Engineer の課題とレビュアーの課題の依頼書は触らない。
- **command が足す担当の課題**: `andon triage apply`（`fix`・`bundle`。足した課題を記録に書いてから）と `andon retro apply`（担当の課題）は、足した直後に予約キーを全部 `kanban set` する（Chief of Staff が打つので照合が通る）。値は `internal/ledger` の `DefaultSettings`: `must_fix=major`・`merge`・`estimate=medium`、`review` はトリアージの決定の値（振り返りとルーチンは `off`）。`merge` は、セルの repo の HEAD の委譲（プロジェクト全体の値。課題を名指しした grant は読まない）に `merge`（A・B・C）があれば `auto`、無い・信じられなければ `person`（`internal/delegate` の `FixMerge`。[ADR-0075](adr/0075-aims-until-v0-1-0.md) 決めたこと 7）。`andon issue start` が、apply が予約キーを書く前に止まったトリアージの課題の無いキーを埋めるときも同じ値で、ルーチンが足した課題は委譲によらず `person`。`auto` でも、マージするのは gate が approve し、レベルが委譲の範囲の中のときだけで、レベル C の PR は今までどおりオーナーがマージする。`review` が `on` のときだけ `reviewer`（規則の値）と `review_rounds=2` も書く（`off` で書くと、あとで profile を替えたとき同じブランドに固定される）。


**成果の形の読み方（`deliverable`）**: 予約キー `deliverable` の値ごとに、読み手がどう振る舞うかの表（[ADR-0066](adr/0066-deliverable-report.md) 決めたこと 12）。値の読み方（照合を済ませた成果の形）の正は `internal/ledger` の `DeliverableOf` で、待つ相手がやめになったかの見分けと、`pr` の無い報告の課題を分ける `andon issue merge`・手で打った `andon issue gate`・`andon issue submit` はこれを呼ぶ（後の 3 つは、kanban の履歴を読み切れなければ `report` を `pr` として読む）。`candidates` かどうかの比べ（起動の前・dispatcher がレビュアーを起動するか・`andon issue submit` と `andon issue gate` の調べる課題の分かれ目）は値だけで読み、`DeliverableOf` と同じ結果になる。repo と役での見分け（repo の無い課題・レビュアー・Chief Engineer・オーナーの課題）は、今までどおり読み手が持つ。

| 読み手 | `pr`（既定） | `candidates` | `report` |
|---|---|---|---|
| 起動の前に求める予約キー（`andon issue start`） | `must_fix`・`merge` とレビューのキーを求める | 求めない | `pr` と同じ |
| `andon issue submit` | PR とレビューを確かめる | 候補の一覧を確かめる | `pr` があれば `pr` と同じ。無ければ断り、`kanban review` で返すと案内する |
| dispatcher がレビュアーを起動する・`andon issue merge` を打つ | する | しない | する |
| `review` に入って `pr` が無いとき（`andon issue merge`） | 報告の commit が既定の branch に入っていれば gate を回さない。入っていなければ fix | gate を回さない | commit を見ずに gate を回さない |
| 手で打った `andon issue gate` | 回す | 回さずに終了コード 3 | `pr` があれば回す。無ければ回さずに終了コード 3 |
| 待つ相手がやめになったかの見分け（通知 `ready` の `abandoned`・`unchecked`。§6） | 見分ける | 見分けない | 見分けない |
| 照合 | 要らない（既定） | 見ない（値だけで読む。[ADR-0006](adr/0006-survey-fix-decide.md) 決めたこと 17） | キーを最後に変えた行の書き手が、その行の時点の Chief of Staff の端末だったときだけ信じる（`later` と同じ読み方）。外れたら `pr` として読む。Chief of Staff が起き直しても打ち直しは要らない |


- 照合が外れた `report` を `pr` として読んだとき、`andon issue submit` と `andon issue gate` は `pr` を求める理由の文に「`deliverable: report` を書いたのが Chief of Staff でない」を添える（決めたこと 8）。
- 印の無い課題と知らない値は `pr` として読む。前のバージョンの andon は `report` を知らない値として `pr` に読み、`andon issue start` は依頼書の写しの `Deliverable: report` を `Deliverable: pr` に書き直す（決めたこと 11）。
## 3. 指摘（`findings.json`）

レビュアーの課題の `library/findings.json`（キーはこの名前だけ）:

```json
{"commit": "2a17f63e53ac7f9554d78782e2bfc4d079454455",
 "findings": [{"severity": "major", "file": "internal/issue/issue.go", "line": 120,
               "text": "同じ課題に andon issue report を 2 つ同時に打つと、後に書いた方が先の報告の next を消す。"},
              {"severity": "major", "file": "internal/ledger/ledger.go", "line": 40, "preexisting": true}],
 "checked": ["前の回の指摘の入力を今の head に当て直し、結果が変わったことを確かめた。"]}
```

| キー | 値 | 意味 |
|---|---|---|
| `commit` | 40桁・小文字 | 見た commit。PR の head と違えば stale（PR の差分が同じなら引き継ぐ。下） |
| `findings[].severity` | `critical` / `major` / `minor` / `trivial` | 重さ。起きる条件を具体的に示せないものは `trivial` |
| `findings[].file` | repo からの相対パス（空でなく、制御文字・改行が無く、`/` で始まらず、`..` の段を含まない） | — |
| `findings[].line` | 1 以上の整数 | — |
| `findings[].preexisting` | 真偽（任意。無ければ `false`） | 課題の前からあった問題（差分の外の古い問題）。gate は `must_fix` に数えない。ただし `file`・`line` が PR の差分で足した行なら数える（[decisions/2026-11-09-review-preexisting.md](decisions/2026-11-09-review-preexisting.md)） |
| `findings[].text` | 文字列（任意。空にしない） | 起きる条件と結果を、セルの外の人が読める 1〜3 文で書いたもの。PR の Artifact の「レビュー」が読む。gate は読まない（[ADR-0085](adr/0085-pr-artifacts.md) 決めたこと 7）。無ければ重さとファイルと行だけを出す |
| `checked` | 文字列の並び（任意。1 行以上。空の行を書かない） | この回に何を確かめたかを、セルの外の人が読める文で 1 行ずつ書く。前の回の指摘が直ったかもここに書く。PR の Artifact の「レビュー」が読む。gate は読まない（同じ決めたこと 7） |

- 無い・JSON でない・形が違う → missing。`commit` 違い → stale。報告の Markdown は読まない。
- `commit` が head と違っても、PR の差分が同じなら current として head に引き継ぐ。PR の差分は、その commit と `origin/HEAD` の merge-base から commit までの diff で、hunk の行番号と index の行を除いて、空白も含めて同じなら同じとする（衝突の無い rebase で head だけが変わった。git は課題の worktree で打つ）。空白の違いを無視する `git patch-id` は使わない。worktree・commit・`origin/HEAD` が無いときは引き継がない。`andon issue review-request` は、引き継いだレビューがあれば頼まない（[decisions/2026-11-20-review-carry-same-patch.md](decisions/2026-11-20-review-carry-same-patch.md)）。差分の起点が同じ 2 つの commit は、tree も同じときだけ引き継ぐ（[decisions/2026-12-16-review-carry-same-base-compares-tree.md](decisions/2026-12-16-review-carry-same-base-compares-tree.md)）。
- 書き手はレビュアー。読み手: gate（`must_fix` 以上の件数）・担当（振り分け。`must_fix` 以上を直し、未満は `report.json` の `waived` に理由つきで残す。`preexisting: true` は振り分けない）・振り返り（繰り返し出た指摘を観点へ）。
- gate が `must_fix` に数えないもの（どちらも機械が記録から決める。申告で gate を緩めない）:
  - `preexisting: true` の指摘（場所が PR の差分で足した行なら数える）。
  - **2回目以降の回**の critical でない指摘で、**前の回**の `findings.json` に同じ `file` の指摘が無いもの（新しい指摘。2回目以降は直しの確認だけ。[decisions/2026-11-09-review-later-rounds.md](decisions/2026-11-09-review-later-rounds.md)）。回は kanban から決める: gate が数えるレビュアーの子課題を古い順に並べ、最新の1つの前で `findings.json` が読めて `commit` が最新と違う最初のものが前の回（`andon issue review-request` の数え方と同じ）。無ければ1回目。
- `andon issue submit`・`andon issue show` の照合は `preexisting` の場所を確かめない（PR の差分を持たない下見）。正は gate。
- キーはバージョンを上げずに足せる（原則4。`findings[].text` と `checked` もそう足した。将来の例: `title`・`kind`）。ただし前のバージョンの andon は知らないキーを断り、`findings.json` ごと読めずにレビューを missing と読む。足したキーをレビュアーが書くのは、セルのパッケージをそのキーを知るバージョンに上げてから。

## 4. 報告の機械向けの部分（`report.json`）

担当の課題の `library/report.json`。担当が書き直すたびに全体を書く（`report.md` と同じ）。書き手は担当。`kanban report` の直前に書く——dispatcher は `log.jsonl` の `{"report": "write"}` を合図に `report.json` を読む（新しい合図の種類を足さない）。

`andon issue report` は、`--pr`・`--data` で渡さなかったキーを、どれも前の `report.json` から引き継ぐ（command が書く `commit` と、下の `review_request` を除く）。渡したキーは丸ごと置き換え、配列のキーは空の配列を渡すと取り下げになる（次の打ち直しでも空のまま）。引き継いだキーは名前を1行で出す。前の `report.json` が読めなければ引き継げないので、引き継ぐはずのキー（`observation` を除く。無いものは配列なら空の配列、`risk` は `{"one_way": false}`）を全部渡すまで、書かずに終了コード 1 で断る。PR の URL だけを足す打ち直しで、前に書いた `next`・`remember`・`acceptance` が黙って消えたため（[decisions/2026-12-03-report-carries-every-key.md](decisions/2026-12-03-report-carries-every-key.md)）。同じ課題の `andon issue report` と `andon issue review-request` は、前の報告を読んでから書くまでを課題ごとの lock（`library/report.json.lock` の flock）で1つずつにする。並べて打つと、後に書いた側が読んだ古い報告で、先に書いた側のキーを上書きするため。

```json
{"commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08",
 "pr": "https://github.com/<owner>/andon/pull/12",
 "review_request": {"round": 1, "limit": 2, "commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "previous": null, "reviewer": "codex-review", "extra": false},
 "estimate": {"size": "large", "reason": "直す所が3つの package にまたがる"},
 "plan": [{"id": "p1", "text": "schema に足す。終了条件: tests/schema.sh が通る", "done": true},
          {"id": "p2", "text": "andon issue report で引き継ぐ。終了条件: tests/andon-issue.sh が通る", "done": false}],
 "waived": [{"severity": "minor", "file": "internal/issue/issue.go", "line": 88, "reason": "起きる条件がこの repo に無い"}],
 "acceptance": [{"id": "1", "result": "pass", "evidence": "bash tests/andon-issue.sh（出力 library/1.log）"},
                {"id": "A2", "result": "pass", "evidence": "go test ./internal/issue/ -run TestRecord（記録 runs/3.json）", "run": 3,
                 "text": "記録の終了コードが期待と違えば、andon issue submit が断る。"}],
 "risk": {"one_way": true, "impact": ["sample-site の本番の表 orders から列 note を消す"]},
 "next": [{"to": "person", "text": "PR #12 を読む（レベル C: package/gate.json）"},
          {"to": "chief-of-staff", "text": "ラベル retro を作って付ける"},
          {"to": "issue", "text": "lib/andon/triage が足す課題にも review・must_fix を書く"}],
 "observation": {"hypothesis": "返事の下書きボタンで返信にかかる時間が減る", "result": "hit", "evidence": ["signal:3f9a1c"]},
 "remember": ["機械が判定に使うものは Markdown に埋めない"],
 "agents_md": ["テストは bash tests/*.sh"],
 "gaps": [{"kind": "wrong", "where": "AGENTS.md", "text": "検査の表の重い検査の一覧が tests/lib/scope.sh と 1 つ違う", "proposal": "一覧を scope.sh の今の中身に合わせる"},
          {"kind": "missing", "where": "docs/operate.md", "text": "セルを作り直したあと、トークンを置き直す順が書いていない"},
          {"kind": "hard_to_find", "where": "wiki/topics/tool-quirks.md", "text": "PR を出した直後に checks を待つ command がすぐ終わることは書いてあった。2 回つまずいてから見つけた"}]}
```

| キー | 要るか | 読み手 | 意味 |
|---|---|---|---|
| `commit` | repo のある課題では必須（schema では任意。`andon issue report` が書き、`andon issue submit` が確かめる）。repo の無い課題では書かない | dispatcher・gate | 書いた時点の HEAD（40桁・小文字）。`andon issue submit` が `HEAD` ＝ `commit` ＝ PR の head を確かめる |
| `pr` | PR を出したら必須（schema では任意。確かめるのは `andon issue submit`） | gate・dispatcher | 今の報告の `PR:` 行の代わり。gate はこれだけを読む。`https://github.com/<owner>/<repo>/pull/<n>` で、owner と repo は `/` を除く印字できる ASCII。`andon issue report` は、PR の branch（`gh pr view <pr> --json headRefName`）を `issue.yaml` の `branch` と照らす（ほかの課題の PR を書くと、gate がその PR に書き、settle がマージ済みと読むため。`branch` の無い課題は照らさない）。`--pr` で書く `pr` が違えば、書かずに終了コード 1 で断る。前の報告から引き継ぐ `pr` が違えば、引き継がずに外し、外したことを1行出す（担当に外す手が無いため。branch が読めなければ引き継ぐ）。gate は PR の branch が `issue.yaml` の `branch` と違うか、PR が fork から出ていれば、記録も PR の印とコメントも書かずに `fix` を返す。settle も同じとき、PR がマージされていても課題を片付けない |
| `review_request` | レビューを頼むときだけ。中の6つのキーは全部必須（`previous` は初回 `null`、`round`・`limit` は 1 以上の整数） | dispatcher | dispatcher が `kanban add --parent <id>` ＋ detached worktree ＋ `hc run <reviewer>` で起動する。`round` ≤ `limit` でなければ起動しない（`extra: true` なら Chief of Staff の判断待ち）。`previous` があれば再レビュー（前の回からの違いだけ。`previous` が `commit` の祖先なら差分 `previous..commit`、rebase をまたぐなら `git range-diff` で PR 自身の差分どうしの違いを見せる。祖先か・PR の base を確かめられなければ素の差分は使わせず `gh pr diff` を案内する）。`commit` が PR の head と違えば起動しない。`andon issue report` は、`HEAD` が前の `report.json` の `commit` とも `review_request.commit` とも同じ間は引き継ぎ、`HEAD` が進めば引き継がない（`pr`・`estimate`・`plan` と同じ。レビュー依頼中に報告を書き直しても依頼が消えない。[decisions/2026-11-20-report-carries-review-request.md](decisions/2026-11-20-report-carries-review-request.md)） |
| `estimate` | 任意（担当が依頼書の見込みと違うと見たときだけ） | Chief of Staff・`andon metrics show` | 担当の見込み `{"size": "small" \| "medium" \| "large", "reason": "…"}`（2つとも必須。`size` は §2 の `estimate` と同じ値、`reason` は1行）。担当は止まらず進み、報告の `## 計画` にも同じ1行を書く。課題の見込み（§2 の `estimate`）は変えず、dispatcher のズレの通知は Chief of Staff の見込みと比べたまま。`andon issue report` は `--data` に無ければ前の `report.json` から引き継ぐ（`pr` と同じ。担当は毎回全体を書き直すので、引き継がないと最終の報告から消える）。足してもバージョンは上げない（原則4。[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 4・11 の 3） |
| `plan[]` | 任意（担当が計画を書いたら） | Chief of Staff（見守り） | 担当の計画。報告の `## 計画` の機械向けの写しで、1 件 `{"id", "text", "done": true \| false}`（3つとも必須。`id` は計画の中で一意な短い名〈`p1` など〉、`text` は作業と終了条件の1行、`done` は終了条件を満たしたか）。進み具合は `done` の数。見守り（`process/workstreams/watch.yaml` の `report.plan`）が読む。`andon issue report` は `--data` に無ければ前の `report.json` から引き継ぎ、あれば丸ごと置き換える（`estimate` と同じ）。足してもバージョンは上げない（原則4。[ADR-0017](adr/0017-process-definitions.md) 決めたこと 10） |
| `waived` | 任意 | トリアージ・振り返り | 見送った指摘（`findings.json` と同じ3つ ＋ `reason`） |
| `acceptance[]` | 任意（Chief Engineer の文書に受け入れ条件があるとき） | gate・振り返り | `{"id", "result": "pass" \| "fail" \| "manual", "evidence"}`。`evidence` はテストの command と、その出力（ユースケースの実行の跡を含む）のパス。証拠になるのは、その commit で走らせた本物の出力だけで、前もって用意した（staged な）出力と、確かめる継ぎ目を mock に置き換えたテストの結果は証拠でない。本物の証拠が無い条件は `pass` と書かない。`fail` があれば `fix`、`manual` があればレベルを1つ上げる（design.md §1.9 の (a)）。`run` は任意で、証拠が走らせた記録（§24）のときにその `id`（1 以上の整数）を書く。記録でない証拠（CI の検査の名前・画面の添付の URL・`manual`）では書かない（[ADR-0035](adr/0035-pstack-correct-and-verification-skill.md) 決めたこと 2）。`run` のある行だけ、`andon issue submit` と gate が記録の中身を見る（§24）。`text` は任意で、条件をセルの外の人が読める 1 文で書く（空にしない）。PR の Artifact の「検証」が読み、gate は読まない。無ければ番号と証拠の文だけを出す（[ADR-0085](adr/0085-pr-artifacts.md) 決めたこと 6）。前のバージョンの andon は知らないキーとして `report.json` ごと断るので、`text` を書くのはセルのパッケージをこの欄を知るバージョンに上げてから。足してもバージョンは上げない（原則4） |
| `risk` | 任意（変更そのものが戻せないとき） | gate・オーナー | 担当の一方通行の申告 `{"one_way": true \| false, "impact": ["…"]}`（`one_way` は必須、`impact` は任意）。`one_way: true` はデータの移行・消す操作・外への約束のように revert で戻らない変更。gate はレベルを C に上げ、`tier_reasons` に「担当の申告: one_way」と書く。`false`・無しでレベルを下げない（申告は厳しくする向きにだけ効く。原則2）。gate が読むのは `one_way` だけで、`impact` は人が読む欄。足してもバージョンは上げない（原則4。[decisions/2026-11-09-report-risk-one-way.md](decisions/2026-11-09-report-risk-one-way.md)） |
| `next[]` | 任意 | トリアージ | `to` は `person` / `chief-of-staff` / `issue`（次の課題に切るもの） |
| `observation` | 観察の課題（[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 7）の報告でだけ | Chief of Staff・Chief Engineer・measure | Chief Engineer の文書の価値の仮説を、信号の記録で確かめた結果 `{"hypothesis", "result": "hit" \| "miss" \| "unknown", "evidence": []}`（3つとも必須。`evidence` は読んだ信号の key・URL・パスで、空の配列も可）。ラインは結果で何もしない（Chief of Staff がオーナーに1行で返す）。足してもバージョンは上げない（原則4） |
| `remember[]`・`agents_md[]` | 任意 | トリアージ・振り返り | 人用の報告の `## Remember`・`For AGENTS.md:` の機械向けの写し |
| `gaps[]` | 任意（担当か Chief Engineer が、仕事の中で知識の欠けを名指せたときだけ。無ければ書かない） | トリアージ・振り返り（§20 の束に写す）・`andon metrics show`（§13 の `knowledge.gaps`） | 知識の欠けの申告。1 件 `{"kind", "where", "text", "proposal"}`（`proposal` だけ任意。どれも空の文字列は書かない）。`kind` は `missing`（要る知識がどこにも無かった）・`wrong`（書いてあることが誤っていた、または古かった）・`hard_to_find`（在ったのに辿り着くのが遅れた）。`where` はどの知識のことかで、repo の中の相対パス・パッケージの中のパス・wiki のページのパス・依頼書を指す `brief` のどれか。`missing` では在ると思って探した先を書き、言えなければ `unknown`。`text` は何が欠けていたかの1行、`proposal` は直し方の1行。人用の報告の `## Gaps` の節が人向けの写しで、トリアージは節の行を項目にしない（拾うなら、この JSON から拾う）。名指せない学びは `remember[]` に書き、同じ中身を両方に書かない。レビュアー（`findings.json` だけを書く）と Chief of Staff（報告を持たない）は書かない。申告は依頼書の範囲の外を直す許しではない。`andon issue report` は `--data` に無ければ前の `report.json` から引き継ぎ（`estimate`・`plan` と同じ。途中の報告に書いた申告が、最後の書き直しで消えないため）、あれば丸ごと置き換える。取り下げるときは空の配列を渡す。足してもバージョンは上げない（原則4。前のバージョンの andon は `gaps` を持つ `report.json` を読めないので、セルを戻すときは動いている課題の報告を、申告を空にして書き直す。[ADR-0061](adr/0061-knowledge-factory.md) 決めたこと 2〜5） |

- 担当の `andon issue submit <id>`: まずこの課題に受け取られていない問い（`open`・`answered`・読めない `questions.yaml`。`kanban done`・`kanban review` と `andon issue finish` と同じ確かめ）が無いことを確かめ、あれば `doing` のまま終了コード 1 と理由1行（問いを残して `review` に入ると、マージのあとの片付けが問いで断られるため）。ただし gate の問い（`from: gate`）は、どの head について出たかに依らず数えない（[ADR-0083](adr/0083-gate-question-ends-with-review.md) 決めたこと 7。gate の判定と問いは課題が今いる `review` の行のもので、`doing` に戻った課題の gate の問いは dispatcher が閉じる。決めたこと 3・4）。数えなかった問いだけが残るときは、その問いだけを名指す `kanban review <id> --past <id>#<n>,…` で入る（越えた問いの番号は `log.jsonl` の `forced`）。名指しの外の問いが確かめのあとに `kanban ask` で足されていれば、`kanban` が kanban の lock の中で断り、`doing` のまま残る。越えた問いは、gate が今の head で決めたときに `andon issue merge` が閉じる。前の head の問い（事実の gate の記録の行〈`gate の記録 <…>/library/gate/<head>.json`。前のバージョンが書いた「ゲートの記録 」で始まる行も同じに読む〉が今の head と違う head を指す）は「PR の head が動いた（前 → 今）」と答えて閉じる。今の head の問いは、課題が今の `review` の行に入るより前に出たもの（担当が `doing` に戻し、dispatcher が閉じる前に head を変えずに戻した）だけを「担当が作業中に戻してからレビュー待ちに戻した。gate が今の head（…）で決め直した（記録 …）」と答えて閉じる（決めたこと 8。今の行で出た問いは残す）。gate が `needs_human` の問いを置いたあと履歴を読み直し、判定した `review` の行のあとに課題が `review` へ入り直してから問いが出ていれば（判定から問いを置くまでの間に担当が作業中へ戻して `review` へ戻した。kanban の CLI は andon の課題の鍵を取らない）、その問いを「担当が作業中に戻してからレビュー待ちに戻した。前の review の行の判定の問いなので、gate が今の行で決め直す（記録 …）」と答えてすぐ閉じ、通知 `asked` を取り下げる（決めたこと 3・8）。判定できずに出した問いは、課題が今の `review` の行に入るより前に出たもの（`log.jsonl` の行の順。前の `review` の行の問い）だけを「gate が判定できずに出した問い。gate が今の head（…）で決め直した」と答えて閉じる。dispatcher がマージした課題（gate の記録の `merged` が true）の `andon issue finish` は、問いを数える前に、マージした head について同じ閉じ方を打ち直す（マージの巡で閉じるのに失敗した問いで片付けが断り続けない）。gate の外の問い（担当と Chief of Staff の問い）は数える。次に `report.json` を検証（必須キー・予約キー `acceptance`〈§2〉が名指す番号ごとに `acceptance[]` の行がある・`acceptance[]` の `run` のある行が指す記録が証拠になる〈§24〉・`commit` ＝ `git rev-parse HEAD` ＝ `gh pr view --json headRefOid`・`review: on` なら最新のレビュアーの課題の `findings.json` が `commit` を指す）してから `kanban review <id>`。合わなければ終了コード 1 と理由1行。`deliverable: candidates`（§2。履歴の照合は見ない。Chief of Staff が起き直して書き直す前でも PR を求めないため）なら `pr` とレビューを要らず、代わりに `library/candidates.json`（§12）が在って形が合い、repo があれば `report.json` と `candidates.json` の `commit` が `HEAD` と同じことを確かめる。`pr` が無く、成果の形（§2 の「成果の形の読み方」）が `report` なら、終了コード 1 と理由「`deliverable: report` の課題で PR が無いときは `kanban review <id>` で返す」で断る（`--pr` を案内しない。`pr` があれば `pr` の課題と同じ確かめをする。[ADR-0066](adr/0066-deliverable-report.md) 決めたこと 8）。
- 担当の `andon issue review-request <id>`: `review_request` を `report.json` に書き（`round` は前の回から数える）、`kanban report` する。担当は `## レビュー依頼` の文を書かなくてよい。その課題のレビュアーの課題がまだ `todo`・`doing` なら、書く前に終了コード 1 で断る（回は進まない）。`HEAD` を見ている子課題（依頼書に `commit <HEAD>。` がある）なら「もう頼んである」、古い commit を見ている子課題なら「まだ動いている」と書く。レビュアーは 1 人ずつにする決まりのためである（[ADR-0032](adr/0032-shorten-time-to-merge.md) 決めたこと 8。課題の一生のモデルもレビュアーが同時に 2 人いない形で書かれている）。決めたときの照合は最後に終わったレビュアーだけを読んだので、2 人走ると `submit` も頼み直しも断られて進めなくなった。今の照合は、返したレビュアーを回の番号の順に並べて最後の回を読む（[decisions/2026-12-16-reviewers-by-round.md](decisions/2026-12-16-reviewers-by-round.md)）ので、古い commit のレビュアーが後に終わってもこの行き止まりには入らない。前回の commit は、`findings.json` が読めるレビュアーの子課題から選ぶ。在るのに読めない `findings.json`（壊れている・形が違う・読む権限が無い）の子課題は数えずに頼み、課題と理由を stderr に名指して `## レビュー依頼` の行にも書く。dispatcher はこれを結果を残さずに返ったと数え、担当の頼み直しでレビュアーを起動し直すので、頼み直しは断らない。無い `findings.json` は名指さない。
- 担当の `andon issue review-request <id>` と `andon issue submit <id>` は、ほかの確かめの前に、決定の記録を足したかを確かめる。repo のある課題（`deliverable: candidates` と worktree の無い課題を除く）で、HEAD の木か分かれ目の木が決定の記録の置き場（`docs/decisions/`）を持ち、分かれ目（積んだ課題は `stacked_base`、ほかは origin から取り直した既定の branch と HEAD の merge-base）から HEAD までの差分が「決まり｜守らせるもの」の表の行を足すか書き換えていて、置き場の直下に空でない `.md` のファイルを足していなければ（rename で入れたファイルは数えない）、終了コード 1 と理由1行で断る。表は、列が「決まり」と「守らせるもの」の見出しの行のすぐ下が区切りの行のもの（両端の `|` は省いてよい。空の行か別のかたまりの始まりで閉じ、先頭に `|` の無い行も表の行と読む）で、コードフェンスの中と、`docs/decisions/`・`docs/adr/` の下の文書を除く `.md` のファイルから、ファイルをまたいで集めて比べる。前に同じ行（列の中の空白の数は比べない）の無い行のうち、消えた前の行と「決まり」か「守らせるもの」の列が同じ行を書き換えた行、組めない行を足した行と数え、並べ替え・文書の間の移し・消しただけの行は数えない。書き換えた行だけのときは、報告の `## Report` の節に「決定の記録: 無し。<理由>」の行（`review-request` は stdin の報告か、空なら前の報告。`submit` は前の報告。雛形の「<理由>」のままの行は読まない）があれば通す（誤字や言い換えだけの直しに記録を書かせない）。足した行は、この行があっても通さない。HEAD の木が置き場を持つのに origin に聞けない・git が読めないときは、記録が要らないと取り違えずに断る（HEAD の木が置き場を持たず分かれ目が引けなければ、置き場を持たない repo と読んで通す）。`review: off` の課題にも、gate がレビューを求めない差分にも掛ける。作法の行を表に足す PR が記録を足さずに出され、レビューで返るか、記録の無いままマージされたため（[decisions/2026-12-17-rule-table-rows-need-decision-record.md](decisions/2026-12-17-rule-table-rows-need-decision-record.md)）。
- `andon issue start`・`report`・`review-request`・`candidates`・`record`・`ask`・`submit`・`finish` は、課題の今の `status` から打てるものが [`process/states/issue.yaml`](../process/states/issue.yaml) の移り方（`command`）に在るときだけ動く。無ければ kanban に書く前に終了コード 1 と理由1行で断る（例: `todo` の課題への `submit`、`done` の課題への `review-request`）。定義はバイナリに埋め込んである。`by: kanban` の移り方（担当の `kanban start`、レビュアー・Chief Engineer の `kanban report`・`kanban review`）は `kanban` を直に打つので断らない（[ADR-0017](adr/0017-process-definitions.md) 決めたこと 15）。
- `andon issue start` は、レビュアーの子課題（`parent` があり `profile` が `*-review`）を、何も作らず kanban にも書かずに終了コード 1 と理由1行で断る。レビュアーを起動するのは dispatcher だけで、元の課題の担当と同じ置き場に、レビューする commit の worktree を切って起動する（[dispatcher.md](dispatcher.md) §5 の P6a）。
- 作業側（別のマシン）の担当は同じ command を打つ（設計だけ。`machine` を使う起動はまだ使えない。上の `machine` の行）。command は `<worktree>.issue/outbox/` に書くだけで、dispatcher が引いて指揮側の `library/` に置き、`kanban report`／`review` を打つ（by は dispatcher。design.md §3.2 F5）。

## 5. 問いの形

オーナーが「コンテキストなしで読めて、1通で答えられる」形。2つに書く:

1. `kanban ask <id> "<text>" --kind <k>`: `questions.yaml` の `text` は人向けの描画（下の JSON から command が作る。何の決断か・事実・理由・選択肢・推奨案・あと何問）。`kind` は下の JSON の `kind` と同じ。kanban の CLI は灯りの決断（`line` まで。design.md §1.3）と `scope` を受ける（`kanban ask --kind scope`。[ledger.md](ledger.md) の Questions）。
2. `issues/<id>/library/questions/<n>.json`（`n` は kanban が付けた番号）:

```json
{"kind": "line",
 "question": "案件 repo の AGENTS.md をレベル B（独立レビュー付きで自動）に下げるか",
 "facts": ["今は **/AGENTS.md がどの repo でもレベル C", "振り返りの指針の1行がオーナーで律速", "委譲は line-change: project（§11）"],
 "reason": "アウターループの改善を無灯で入れるため",
 "options": [{"label": "下げる（独立レビュー付き）", "pick": true}, {"label": "レベル C のまま"}],
 "remaining": 2,
 "from": "gate"}
```

| キー | 要るか | 意味 |
|---|---|---|
| `kind` | 必須 | `business` / `users` / `promise` / `irreversible` / `line`（灯りの決断。design.md §1.3）か `scope`（範囲。直す課題が候補のどれを直すかを問う。宛先は Chief of Staff で、灯りではない＝ボードの「Needs you」に数えない。`facts` に `candidates.json`〈§12〉のパスと依頼書の行、`options` は候補の `id` で書き、`from` は `issue`。[ADR-0006](adr/0006-survey-fix-decide.md) 決めたこと 3・4） |
| `question` | 必須 | 1行（改行を含まない）。問いそのもの |
| `facts[]`・`reason` | 任意 | 事実と理由。写さず、パスか URL で指す。委譲の範囲外で出す問いは `facts` に「委譲 `<scope>: <値>` の外」を1行 |
| `options[]` | 必須（2つ以上） | `label` と `pick`。**先頭**が `pick: true`（推奨案）で、2つ目からは `pick` を書かないか `false` |
| `remaining` | 任意 | この問いのあとに続く問いの数（「あと N 問」。0 以上の整数） |
| `from` | 任意 | `issue` / `gate` / `retro` / `chief-of-staff` / `chief-engineer` |

範囲の問い（`kind: scope`）:

```json
{"kind": "scope",
 "question": "誤字は1つではなく3つ。どれを直すか",
 "facts": ["kanban/issues/A-0012/library/candidates.json", "依頼書の「やること」: docs の誤字を1つ直す"],
 "options": [{"label": "c1〜c3 を全部この PR で", "pick": true}, {"label": "c1 だけ。c2・c3 は別の課題"}, {"label": "全部別の課題（この依頼は閉じる）"}],
 "from": "issue"}
```

- 書き手: 担当（`andon issue ask <id> <json>`）、dispatcher（gate の `needs_human`。`from: gate`）、Chief of Staff・Chief Engineer（オーナーに出すとき）、`andon triage apply`（トリアージの判断を置くとき。`from: chief-of-staff`。§15 の下のトリアージの読み方）。command が JSON を検証して `text` を描き、`kanban ask` を打つ。`andon issue ask <id> <json>` の口は、`from: gate` の問いを dispatcher の端末（`HC_TERMINAL_ID=dispatcher`）のほかから受けず、何も足さずに断る（gate の問いは `andon issue submit` が数えず、作業中の課題では dispatcher が閉じるので、担当が名乗れると自分の問いを越えられる。[ADR-0083](adr/0083-gate-question-ends-with-review.md) 決めたこと 7。gate が出す問いはこの口を通らない）。Chief of Staff がオーナーの判断を新しく聞くときは `andon issue ask --new (--now | --later "<理由>" [--until <YYYY-MM-DD>]) [--parent <id>] [--after <id>,…] <json>` を打つ。`--now`（呼ぶ）か `--later`（置いておく）のどちらか1つを必ず受け、`--later` は理由を予約キー `later`（§2）に、`--until` の日を `later_until` に、`who: person` と同じ `kanban set` で問いを置く前に書く。どちらも無い・両方ある・`--until` だけ・日付が `YYYY-MM-DD` でない・`--later` の理由が空か複数行・`--later` を打った端末が `config.yaml` の `chief_of_staff` でない、のどれでも何も足さずに断る（[ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 10）。command は JSON を確かめてから、オーナーの課題を足し（タイトルは `question` に「（オーナーの判断待ち）」を付けたもの、`brief.md` は JSON から書いた人が読む写し）、`who: person` を書き、問いを置いて `<id>#<n>` を出す。形が違うか `kind` が `scope` なら何も足さない。同じタイトルで同じ `parent`（どちらも無いのも同じ）の片付いていない課題が問いを持たずにあれば、足し直さずにその課題へ続きを置き（途中で落ちた回の打ち直し）、問いを持っていれば断る。ただし問いがこの問いと同じ文の1つだけで、問いの控え（`library/questions/1.json`）が無ければ（`kanban ask` のあと控えを書く前に落ちた回）、控えだけを書き直して `<id>#1` を出す。`parent` の違う同じタイトルの課題は別の課題と見る。`--after` を付けた課題は `queued` で作られ、その課題にも問いを置く。`queued` の課題に問いを置けるのはオーナーの課題だけで、担当の課題は断る（[ADR-0057](adr/0057-owner-issue-decision-or-hand-work.md) 決めたこと 7）。
- 読み手: Chief of Staff（`kanban questions --json` と並べて読む）・通知の口（将来）・ボードの返事欄（相談 F2）。答えは今までどおり `kanban answer`・`kanban received`。gate の問い（`from: gate`）は、課題の PR をオーナーが GitHub でマージしたら dispatcher が「オーナーがマージした（<PR>）」と答えて受け取りまで閉じる（[dispatcher.md](dispatcher.md) §2.7）。gate の判定のあとに PR の head が動いたときも、gate を回し直す前に gate の問いを「PR の head が gate のあとに動いた（<前> → <今>）。gate が今の head で回し直す」と答えて閉じ、回し直した gate が今の head で決めたときは、前の head の gate の問いを「PR の head が動いた（<前> → <今>）。gate が今の head で決め直した（記録 <パス>）」と答えて閉じる。この3つの機械の答えは、§14 の `answer` にも `override` にも数えない。
- 誰が決めたかの印（[ADR-0049](adr/0049-owner-touches-by-kind.md) 決めたこと 5・6）: 答えを書く者は `kanban answer <id>#<n> --decided-by <値> "<答え>"` で、答えと一緒に `questions.yaml` の `decidedBy` を書く。値は `owner`（オーナーがその問いに答えた）・`chief-of-staff`（Chief of Staff が範囲の問いに答えた・委譲の中で自分で決めた・要らなくなった問いを片付けた）・`machine`（command が事実を見て閉じた）の3つで、kanban の CLI がほかの値と名前の違う旗を断る。コードの書き手は旗を必ず付ける。`andon waiting answer` は `owner`、`andon issue settle`・`andon issue merge` が gate の問いを閉じる答え（§13 の「オーナーのマージの片付け」と「gate のあとのマージと片付け」）は `machine` を書く。旗の無い答えはキーを持たない（印の無い答え）。

## 6. 通知

dispatcher の中では JSON。届けるときだけ `<news>` の文に描く（文は JSON から作る。文から推さない）。拾い方・届ける経路・離席の判定の理由は [dispatcher.md](dispatcher.md)。
`kind`（と今ある項目）ごとに「届ける」か「記録だけ」かが決まっている（下の「届けるか」。ADR-0010 決めたこと 1・7）。記録だけの通知は `<news>` に載らず、下の記録だけの置き場に1行ずつ書かれる。

```json
{"at": "2026-11-04T09:00:00Z", "project": "andon", "issue": "A-0012", "kind": "review",
 "detail": {"report": "/workspace/projects/andon/kanban/issues/A-0012/report.md", "pr": "https://github.com/<owner>/andon/pull/12"}}
```

| `kind` | 元 | `detail` |
|---|---|---|
| `report` | `log.jsonl` の `{"report": "write" \| "append"}` | `report` のパス |
| `review` | `{"status": "review"}` | `report`・`pr` |
| `asked` | `{"question": n, "status": "open"}`。dispatcher 自身が出した問い（`by` が `terminal:dispatcher`）は出した巡で積み、この行からは積み直さない（[dispatcher.md](dispatcher.md) §2.2） | `n`・`kind`・`question`（§5 の JSON から） |
| `answered` | `{"question": n, "status": "answered"}` のうち、書き手（`by`）が `terminal:` で始まらないもの。オーナーのペインの `andon waiting answer`（§25）が端末の外で書いた答えに当たる。Chief of Staff・dispatcher・担当など端末の中で書いた答えは積まない。読んだときに問いがもう `answered` でなければ（担当が受け取った）積まない。`questions.yaml` が読めなければ1回だけ次の見回りまで待って読み直す（[ADR-0042](adr/0042-owner-waits-do-not-stop-the-line.md) 決めたこと 18・19） | `n`・`kind`（§5 の JSON から。無ければ `questions.yaml` の `kind`）・`answer`（`questions.yaml` の答えの文） |
| `ready` | `kanban ready --json` の前回との差（オーナーの課題を除く） | `title`・`routine`、待つ相手（`after`）のうち PR を成果にする課題（成果の形が `pr`。§2 の「成果の形の読み方」。調べる課題と報告の課題は見分けない）がマージされずに done になったものがあれば `abandoned[]`（id）、マージされたかを確かめられなかったものがあれば `unchecked[]`（id。見分け方は [dispatcher.md](dispatcher.md) §2.2） |
| `review-requested` | `report.json` の `review_request`（dispatcher が起動したとき） | `round`・`reviewer`・`reviewer_issue` |
| `gate` | dispatcher が `andon issue gate` を回した結果（`wait` は通知しない。§7） | `decision`（`approve` / `fix` / `needs_human` / `behind`）・`reasons[]`・`record`（§7 のパス。積んだ課題で gate が判定できずに `behind` を置いたときだけ無い）、`fix` を担当へ送れなかった（担当の端末が無い）ときだけ `unsent`（担当の address）、`fix` で担当（`agent`）がいないときだけ `no_agent`（`true`）、dispatcher が自分でマージする `approve`（merge の記録の `approved`）のあと回し直しの守りが 10 回続けて読めないときだけ `ruleset_unread`（`true`。dispatcher が merge の記録を読んで積む。[dispatcher.md](dispatcher.md) §5 の回し直し） |
| `merged` | gate の approve ＋ `merge: auto` ＋ 委譲の範囲内でマージして finish したとき。または `review`・`doing` の課題の PR をオーナーがマージしたのを見つけ、gate の問いを閉じて finish したとき（`by: person`）・gate の外の問いが開いている／finish が失敗して（commit していない変更など）片付けなかったとき（`by: person`・`held`。同じ理由では1回。dispatcher.md §2.7） | `pr`・`sha`、オーナーのマージのときだけ `by`（`person`）と、片付けなかったときだけ `held`（理由） |
| `closed` | `review` か `doing` の課題の PR がマージされずに閉じた（片付けない。閉じるたびに1回だけ。dispatcher.md §2.7） | `pr` |
| `impact` | `log.jsonl` の `{"status": "done"}`（Chief of Staff が打った finish も拾う）で、PR が MERGED の課題に dispatcher が `andon issue impact` を1回打ち、影響のある課題があったとき（下の「マージのあとの影響」） | `pr`・`sha`・`issues[]`（`issue`・`conflict`・`overlap[]`・`brief_refs[]`・読めなかったときだけ `error`。ファイルは20まで。2026-12-17 までのバージョンが積んだ通知は `checks_moved[]` も持つ。今は書かない）・`reserve_update`（repo が仕組みの働く repo か。下の「マージのあとの影響」。この欄を足す前に積んだ通知には無い）。集められずに諦めたとき（3回失敗）は `pr`・`error` だけ |
| `corrections` | `log.jsonl` の `{"status": "done"}` の課題の `corrections.json`（§14）を、次の見回りの打ち直しでも集められなかったとき（書いていない） | `error` |
| `blocked`・`error`・`finished`・`stalled` | hcの状態（`hc events` か見回り） | `agent`・`status_ms`（hc の `status_ms`。その状態に入った時刻の Unix ミリ秒）。画面の文は入れない |
| `resumed` | 見回りで `doing` の課題の端末が Gone（無い・live でない・素のシェル）を見て、dispatcher が `andon issue resume` を1回打って起動できたとき（dispatcher.md §2.9。起動できなければ `finished`） | `agent`（起動した端末）・`from`（Gone を見た端末） |
| `estimate` | 見回りで、`doing` の担当の課題（レビュアー・Chief Engineer・オーナーの課題を除く）の実働（待ちを除いた時間。§2 の `Worked`）が、見込み（§2 の `estimate`。Chief of Staff が書いたものだけ）の 1・2・4 倍を超えたとき。段ごとに1回（一度に複数の段を超えたら上の段だけ）。見込みの無い課題には出さない。担当には何も送らない（dispatcher.md §2.10。[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 6〜8） | `estimate`（段の値）・`estimate_minutes`（見込みの分）・`worked_minutes`（実働の分。切り捨て）・`ratio`（実働÷見込み。小数2桁）・`stage`（`1`・`2`・`4`）・`sign`（詰まりの兆し。兆しがあるときだけ。下の表） |
| `signal` | 信号の記録（§15）の `weight: now` の信号を、出来事（`episodes`）ごとに最初に見たとき（[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 6・8。`later` は通知しない） | `source`・`key`・`url`・`title`・`weight`（記録の写し）・`release`（記録にあるときだけ。同じ値。`github-ci` なら失敗が始まった run の commit で、Chief of Staff が壊した変更の候補の PR を引く。`<news>` には先頭の 12 桁。[ADR-0051](adr/0051-signals-flow-and-breaking-change.md) 決めたこと 7・8）。`title` は外の人の文なので、`<news>` に描くときは「信用しない」の囲いに入れる |
| `memory` | 見回りで、セルの auto memory の置き場（`<ANDON_WORKSPACE>/memory` の直下の `.md`。目録 `MEMORY.md` を除く）の件数が線（30 件）を超えたとき。線以下に戻るまで1回で、kanban が2つ以上あってもセルに1通。`issue` は無い（dispatcher.md §2.11。[ADR-0020](adr/0020-auto-memory-as-intake.md) 決めたこと 4） | `count`（件数）・`line`（線） |
| `idle` | 見回りで、`project.json` の `chief_of_staff.idle_minutes` 分（既定 15）おきに枠を見て、前の回も今の回も枠が 1 つ以上空いていた回のうち、前の回にも今の回にも `kanban ready` に出ている課題（オーナーの課題とレビュアーの子課題を除く。同じ課題は ready に出ている間 1 回だけ）・この回に撃ったルーチン・前に知らせた結果と違う `kanban lint` の problem のどれかがあるとき。届く前に次の `idle` を積むときは、前の `unstarted` と `fired` を新しいほうに足し、新しいほうの `lint` が 0 なら前の件数を残す。`issue` は無い（dispatcher.md §2.13。[ADR-0047](adr/0047-idle-slots-run-upkeep.md) 決めたこと 11・12） | `free`（今の回の `slots.free`。1 以上）・`unstarted`（起動されないまま残った課題の id の配列）・`fired`（この回に撃ったルーチンの名前の配列。撃った順）・`lint`（`kanban lint` の problem の件数。前に知らせた結果と同じか 0 件なら 0） |
| `version` | 見回りで（kanban ごとに 30 分に 1 回）、kanban の `config.yaml` の `repos` ごとに、origin の既定の branch の first-parent の上で一番近いタグの commit の時刻より後に、既定の branch へマージされた PR の数（GitHub の検索で数える。マージの仕方に依らない）が、線（50 本）の倍に達したとき。タグと段の組ごとに 1 回で、新しいタグが打たれたら数え直す。タグの無い repo には出さない。`issue` は無い（dispatcher.md §2.15） | `repo`（`config.yaml` の `repos` の値）・`tag`（一番近いタグ。外の人が付けられる名前なので、`<news>` の行では `signal` の `title` と同じ囲いに入れる）・`count`（タグのあとにマージされた PR の数）・`line`（線。この倍ごとに知らせる） |
| `hold` | `log.jsonl` の `{"status": "done"}` の課題を理由に止めている課題（§2 の `hold`）が、まだ止めているとき（止めは理由の課題が済んでも外れない。done の行は1回だけ読むので1回だけ。[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 7） | `reason`（done になった理由の課題の id） |

- **届けるか**（表の正は `internal/dispatcher/route.go` の `RouteOf`。理由は ADR-0010 決めたこと 1・7・9）:

  | `kind`（と条件） | 扱い |
  |---|---|
  | `review-requested`・`resumed` | 記録だけ |
  | `review`（dispatcher が gate を回す課題） | 記録だけ |
  | `review`（gate を回さない課題のうち PR のあるもの: Chief Engineer の課題〈`profile: chief-engineer`〉など。PR の無い調べる課題・観察の課題は `report` で届く） | 届ける |
  | `gate`（`decision: fix`・`needs_human`。`unsent`・`no_agent`・`ruleset_unread` が無い） | 記録だけ（`needs_human` は同じ巡の `asked` で届く） |
  | `gate`（`decision: approve`。dispatcher が自分でマージするものだけ。`ruleset_unread` あり。ruleset を続けて読めない） | 届ける（dispatcher が merge の記録を読んで積む。`merge: auto` の approve でも） |
  | `gate`（`decision: fix`。`unsent` あり。担当へ送れなかった） | 届ける |
  | `gate`（`decision: fix`。`no_agent` あり。担当がいない） | 届ける |
  | `gate`（`decision: behind`。積んだ課題の前の PR 待ち。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8） | 届ける（枠が 1 つ空いたので、Chief of Staff は起動の手順を読み直す。オーナーへの問いは出さない） |
  | `gate`（`decision: approve`。dispatcher がマージしない: `merge: person`・委譲の外・`merge: auto` を最後に書いたのが Chief of Staff でない） | 届ける（すぐ） |
  | `gate`（`decision: approve`。`merge: auto` でマージに進む） | 記録だけ。`andon issue merge` の記録の `approved` から10分たってもマージ・問い・別の答えのどれも決まらなければ、そのとき同じ形の通知を1回だけ届ける（`review` から出た課題は数えない） |
  | `merged`（`held` が無い。`by` が無い。dispatcher がマージした） | 記録だけ |
  | `merged`（`held` が無い。`by: person`。オーナーが担当の課題の PR をマージした） | 届ける |
  | `merged`（`held` が無い。Chief Engineer の課題: `profile: chief-engineer`。オーナーが文書の PR をマージした） | 届ける |
  | `merged`（`held` あり。片付けていない） | 届ける |
  | `report`（レビュアーの課題: `parent` があり `profile` が `*-review`） | 記録だけ |
  | `stalled`・`blocked`・`ready`（Chief Engineer の課題: `profile: chief-engineer`） | 記録だけ |
  | `report`（ほか）・`asked`・`answered`・`ready`・`impact`・`closed`・`corrections`・`signal`・`blocked`・`error`・`finished`・`stalled`・`estimate`・`memory`・`idle`・`hold`・`version` | 届ける |

- **記録だけの置き場** `~/.local/state/andon/dispatcher/<slug>.recorded.jsonl`（`XDG_STATE_HOME` があればその下。控えと同じ所）: 1行が1件の通知で、形はこの節の通知の JSON そのもの（`schema/notification.schema.json` に通る）。書き手は dispatcher だけで、記録だけと決めた通知を、待ちに積む代わりにここへ1行足す。追記だけ（書き換えも切り詰めもしない）。書けなければ控えに残し、次の見回りで先に書く（記録から落とさない・順を保つ）。一部だけ書いて失敗したら書く前の大きさに戻し、書き直すときはファイルの末尾にもう在る行を飛ばす（控えを保存する前に落ちても二重に書かない）。読み手はボード（記録の一覧）と `andon metrics show`（§13 の `news`）。届けた通知はここに書かない（渡したターンの終わりに §17 の記録に書く）。全部の出来事の一覧は kanban の `log.jsonl` が正で、この記録はその代わりではない。
- `estimate` の `sign` は、段の通知を積むときに課題の worktree（`issue.yaml` の `worktree`）の git で数えた兆しの配列（[ADR-0017](adr/0017-process-definitions.md) 決めたこと 11）。段の間には数えず、兆しだけで通知を出さない。worktree が無い・git で読めない兆しは数えない。

  | 値 | 兆し |
  |---|---|
  | `no-commit` | worktree の `HEAD` の commit（一度も commit していなければ切った元の commit）から、見込みの分より長く経った |
  | `large-diff` | `origin/HEAD` との merge-base から作業ツリーまでの変更（追跡しているファイル）の、足した行と消した行の和が 500 を超えた。テスト（`tests` という名のディレクトリの下と、名前が `*_test.*` のファイル）とバイナリは数えない |

- `at` は UTC の `YYYY-MM-DDTHH:MM:SSZ`（暦にある日時。gate の記録の `at` も同じ）。キーは `at`・`project`・`kind`・`detail` が必須、`issue` は課題についての通知のときだけ。`detail` のキーは `kind` ごとに上の表のものだけで、全部必須（`ready` の `routine`・`abandoned`・`unchecked`、`gate` の `unsent`・`no_agent`、`merged` の `by`・`held`、`estimate` の `sign` だけ任意。`unsent` と `no_agent` は `decision: fix` のときだけで、一緒には書かない。`held` は `by` と一緒）。
- 届け方（届ける通知だけ）: ①Chief of Staff の `Stop` フックが `andon dispatcher drain` を打ち、待ちがあれば `{"hookSpecificOutput": {"hookEventName": "Stop", "additionalContext": "<news>…</news>"}}`（続きのターンになる）。②`UserPromptSubmit` フックが `additionalContext` に添える（委譲の一覧 `andon delegation show --json` も同じ口で添える）。どちらも同じ JSON から同じ文を描く。③オーナーが離席の間は、Chief of Staff の `Stop` フックが `asyncRewake` で起動する待ち役（`andon dispatcher wait`）が、届ける待ちがあれば合図だけを打って Chief of Staff を起動し、そのターンの終わりの①で届く。dispatcher は Chief of Staff の入力欄へ打たない（[ADR-0019](adr/0019-cos-input-box.md) 決めたこと 1・8）。
- **オーナーのマージの片付け**（`merged`（`by: person`）・`closed`）: `andon issue settle <id>` は、`review` か `doing` の課題の PR をオーナーがマージしていたら、gate の問いを閉じて finish する（dispatcher.md §2.7）。PR を読んだ巡で、PR が開いているか閉じていて課題が `doing` なら、受け取られていない gate の問いを「担当が作業中に戻した。レビュー待ちに戻ったら gate が今の head で決め直す」と答えて受け取る（答えがあれば答えは書かず受け取るだけ。印は `machine`。閉じそこねたら `log` に1行を書いて次の読みで閉じ直す。[ADR-0083](adr/0083-gate-question-ends-with-review.md) 決めたこと 4・5）。`review` の課題の問いと、マージされた PR の問い（dispatcher がマージしたあと片付けそこねた問い）は閉じない。問いの控え（`library/questions/<n>.json`）が無い問いは、dispatcher の端末が置いた問い（`log.jsonl` の `open` の行の `by`）なら gate の問いとして閉じる（gate が kanban に問いを置いてから控えを書くまでの間に落ちた）。ほかの控えの読めない問いは gate の問いか見分けられないので閉じず、`log` に1行を書いて次の読みで見直す。dispatcher が打つのは、インナーループを通る課題と、`review` か `doing` にいる Chief Engineer の課題（Chief Engineer の課題は `doing` の間は片付けず、印を揃えるだけ）。積む通知は stdout の JSON で返し、待ちに積むのは dispatcher。
  出力は `issue`・`state`（`skip`〈`review` にいない・`pr` が無い・別の repo の PR〉・`watching`〈まだ OPEN か、1分たたず聞いていない〉・`auto`〈gate の記録の `merged` が `true`。dispatcher がマージした〉・`closed`・`held`・`finished`）・`notify[]`（`kind` と `detail`。形は上の表の `merged`・`closed`）。
  記録は `~/.local/state/andon/dispatcher/<slug>.settle.json`（課題 → `pr`・`commit`・`at`・`state`〈`MERGED`・`CLOSED`〉・`head`・`sha`・`held`・`base`〈既定の branch でない base にマージされたときの base。片付けない。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 15〉・`base_ok`〈MERGED の PR の向き先を既定の branch と比べた印。前のバージョンが書いた、印の無い MERGED の記録は、片付ける前に GitHub に聞いて比べ直す〉・`queue`〈開いている PR が予約か dispatcher の approve で列に入っている間の列の事実: `order`・`reserved`・`head`・`behind`・`conflict`・`ready`・`updated`・`from`・`main`・`waiting`。列はこれを読みのたびに同じ repo の分から組み直し、別の記録を持たない。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 7。dispatcher.md §2.7 の「予約と列を守る」〉。書き手は settle だけ）。2回打っても同じ結果になる（GitHub に聞く・知らせる・片付けるのは1回）。CLOSED と記録した PR も1分に1回聞き直し、開き直してマージされたら片付ける。出力と記録は Chief of Staff と dispatcher だけが読むので schema にしない（通知の `detail` が約束）。
- **gate のあとのマージと片付け**（`gate`・`merged`・`asked`・`report`）: `andon issue merge <id>` は、`review` の課題に gate（§7）を `review` に入った `log.jsonl` の行ごとに1回だけ回し、approve ＋ `merge: auto` ＋ 委譲の範囲内ならマージして finish する。ただし approve か `needs_human` か `behind` を決めたあと（dispatcher がマージしていない）に PR の head が判定した head から動けば、前の head の gate の問い（`from: gate`）を閉じて、今の head で gate を回し直す。PR の head を聞くのは課題ごとに1分に1回。`fix` は理由を担当へ `hc send`（文の先頭に送り手の印 `[gate] `。dispatcher.md §5。送れなければ通知 `gate` に `unsent`、担当がいなければ `no_agent`）、`needs_human` とマージできなかったときは問い（`from: gate`）を出す。`behind`（積んだ課題の前の PR 待ち）はマージも問いもせず、通知 `gate` だけを積む。積んだ課題で gate が判定できずに終わったとき（終了コードが 0・1・4・5・6 のどれでもない・出力が読めない）も、問いを出さずに `behind` を置き、`reasons[]` の 2 行目に判定できなかった理由を書いた通知を積む（`record` は無い。判定した head は報告の `commit`。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8）。ただし `gh pr merge` の失敗が「Base branch was modified. Review and try the merge again」なら問いにせず、次に打ったとき gate から照合し直して打ち直す（3回まで。超えたら問い。dispatcher.md §5 の P6a）。積む通知は stdout の JSON で返し、待ちに積むのは dispatcher。
  出力は `issue`・`state`（`skip`・`wait`〈checks を待つ〉・`rate-limited`〈gh の上限。いつ回し直すかは dispatcher が kanban ごとに決める〉・`regate`〈マージの直前に読み直して変わった・base が動いて `gh pr merge` が通らなかった。次に打ったとき回し直す〉・`queued`〈仕組みが働く repo〈§7〉で、dispatcher が自分でマージする approve の PR が既定の branch より遅れている。`gh pr merge` を打たず、merge の記録に approve と `approved` を残して列で取り込みを待つ。`gh pr merge` が断られたあと読み直した PR が同じ head のまま開いていて遅れているときも、問いにせずこれにする。取り込みで head が動いたら回し直し、取り込んだ head を gate が approve と判定し直してからマージする。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 9〉・`hold`〈Chief of Staff が止めている（§2 の `hold`）。gate を回さず GitHub も読まない。approve か needs_human か behind を決めたあとに止められたら、判定を記録から捨てて gate の問いを閉じる。止めてから外すまでに一度も打たれなかったときも、gate の記録の時刻以後に `hold` を書いた行が log にあれば、同じに捨てて今の head で gate から回す（印の揃えも、その判定から緑に戻さない）。外したら次に打ったとき今の head で gate から回す。[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 9〉・`approve`・`fix`・`needs_human`・`behind`・`merged`）・`auto`（通知 `gate` の approve のあとマージに進む）・`log[]`（dispatcher のログに書く行）・`notify[]`（`kind` と `detail`。形は上の表）。
  記録は `~/.local/state/andon/dispatcher/<slug>.merge.json`（課題 → `row`〈review に入った行〉・`sha`・`decision`・`merged`・`wait`〈checks を待つ head〉・`approved`〈`merge: auto` の approve でマージに進み始めた時刻。決まったら消す〉・`retries`〈base が動いて通らなかったマージを打ち直した回数。決まったら消す〉・`polled`〈approve か `needs_human` か `behind` を決めたあと、PR の head を最後に読んだ時刻〉・`prev`〈積んだ課題の前の課題が done になってから gate を回した印。前の課題の id。同じ head では二度回さない〉・`prev_fails`〈その回し直しで gate が判定できなかった回数。3 回目に Chief of Staff へ知らせ、そのあとは 1 分に 1 回回し直す。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 12・14〉・`rules_unread`〈仕組みが働く repo として決めた、dispatcher が自分でマージする approve のあと、回し直しの守りが条件表・既定の branch・ruleset を続けて読めなかった巡の数。gh の上限の巡は数えない〉・`rules_unread_since`〈その続きの最初の巡の時刻〉・`rules_unread_why`〈最後の巡の読めない理由〉。3 つは読めたら消す。数が 10 に届いた続きごとに、dispatcher が記録を読んで通知 `gate`〈`ruleset_unread`〉を 1 回だけ届ける（[dispatcher.md](dispatcher.md) §2.1.1 の 5g。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 4 の 2026-12-12 の追記）。書き手は merge だけ）。dispatcher は `approved` を読んで「approve のまま10分」を届ける（§3.2 の表）。記録が無ければ、その行のあとに書かれた今の head（`report.json` の `commit`）の gate の記録を引き継いで問いや通知を出し直さない。ただし、判定のあとに Chief of Staff が止めた判定（`fix` を除く。止めている間の巡が捨てて問いを閉じている）は引き継がず、gate から回し直す。`merge: auto` でマージに進んだ approve も、dispatcher がマージした印（gate の記録の `merged`）も、その review 入りのあとに出したその head（かどの head か読めない）gate の問いも無ければ引き継がず、gate から回し直す（マージの直前の読み直しか base の動きで回し直しを待っていた approve と見分けられず、引き継ぐとマージも問いも無いまま止まる）。`needs_human` も、その review 入りのあとに出したその head の gate の問いが無ければ引き継がず、gate から回し直す（担当が同じ秒のうちに作業中へ戻して review へ戻した、前の review の行の判定と見分けられない。引き継ぐと前の行の問いを閉じて、問いの無い `needs_human` で止まる。[ADR-0083](adr/0083-gate-question-ends-with-review.md) 決めたこと 8）。回し直す前に、オーナーがその head でマージしていないかを確かめる（していれば gate を回さず settle に渡す）。2回打っても同じ結果になる（gate・マージ・問い・通知は行ごとと head ごとに1回）。出力と記録は Chief of Staff と dispatcher だけが読むので schema にしない（通知の `detail` が約束）。
- **マージのあとの影響**（`impact`）: `andon issue impact <id>` は、課題の PR がマージされたあと、同じ repo の `doing`／`review` の担当の課題（レビュアーを除く）ごとに、機械で分かる事実だけを JSON で出す（読むだけ。書くのは `git fetch` だけ。PR がまだ MERGED でなければ終了コード 4）。
  出力は `issue`・`pr`・`sha`（マージの commit）・`files[]`（マージした PR が触ったファイル。REST の `pulls/<n>/files` を全ページ読み〈GitHub が返すのは 3000 件まで〉、rename の元も入れる。`gh pr view` の `files` は 100 件で切れ、rename の元を持たないので使わない。`overlap[]` と `brief_refs[]` はこの一覧から作る）・`issues[]`・`reserve_update`（repo が仕組みの働く repo か。§7 の「仕組みが働く repo」と同じ読み方で、既定の branch を `gh api repos/<owner>/<repo>` で読んでから ruleset を読む。読めなければ `false`、gh の上限のときは事実を出さずに落ちる〈dispatcher が打ち直す〉。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 5）。`issues[]` の1件は `issue`・`title`・`status`・`agent`・`branch`・`head`・`pr`・`contains`（branch がもうマージの commit を含む）・`conflict`／`conflict_files[]`（branch とマージの commit を `git merge-tree` で合わせてぶつかるか）・`overlap[]`（両方が触ったファイル。worktree の commit していない変更と、まだ `git add` していない新しいファイルも数える）・`brief_refs[]`（マージした PR のファイルのうち、その課題の依頼書に path か名前が出るもの）・`stacked_on`（積んだ課題〈§2。信じられるキーだけ〉の前の課題の id。積んでいない課題は持たない）・`error`（読めなかった理由。worktree があるのに読めない・在るかを確かめられない〈権限など。無いのとは分ける〉ときも。影響なしに倒さない）。
  影響あり（通知に載る）は `error` があるか、`contains` でなく `conflict`・`overlap`・`brief_refs` のどれかがあるもの。マージで検査の置き場が変わったことは事実にも通知にも載せない（gate は古い base を差し戻しの理由にせず、Chief of Staff は衝突の無い rebase を頼まない。[ADR-0086](adr/0086-lighter-sdlc.md) 決めたこと 3）。積んだ課題は、`error` があるときと、マージしたのが積んだ相手でなく `brief_refs` があるときだけ影響ありにする。ぶつかり・重なりは、前の課題が main に入ったあとの載せ替え（`andon issue restack`）で片付くので載せない。積んだ相手そのもののマージは gate が載せ替えを頼む（[ADR-0067](adr/0067-stacked-start.md) 決めたこと 11）。判断（影響なし・rebase を頼む・止めて向きを確かめる）は Chief of Staff（chief-of-staff skill の `playbooks/finish.md`）。Chief of Staff は、`overlap` だけ（衝突しない）の行では、どの repo でも rebase を頼まない（取り直すのはぶつかるときだけ）。`reserve_update` が `true` の repo では、遅れた PR は予約のあと main を取り込んで gate が判定し直す。どの行を通知に載せるかは `reserve_update` で変えない。出力そのものは Chief of Staff と dispatcher だけが読むので schema にしない（通知の `detail` が約束）。

```json
{"at": "2026-11-07T09:00:00Z", "project": "andon", "issue": "A-0012", "kind": "impact",
 "detail": {"pr": "https://github.com/<owner>/andon/pull/12", "sha": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "reserve_update": false,
            "issues": [{"issue": "A-0014", "conflict": true, "overlap": ["docs/design.md"], "brief_refs": ["docs/design.md"]}]}}
```

```json
{"at": "2026-11-10T09:00:00Z", "project": "sample-site", "kind": "signal",
 "detail": {"source": "github-ci", "key": "github.com/example/sample-site/ci.yml@main", "url": "https://github.com/example/sample-site/actions/runs/1",
            "title": "ci: test failed on main", "weight": "now", "release": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"}}
```

- `<news>` の文の形は仮設のまま（1行1件・末尾の「オーナーからの新しい依頼ではない。オーナーに言うことが無ければ `andon news ack` を打ち、文を書かずにターンを終える」。ADR-0010 決めたこと 3）。`news.replied=<turn>` のラベルの意味（そのターンはオーナーが見る返事ではない）・名前・値も同じ（ボードとの約束）。
- **「オーナーに言うことが無い」の申告**（[ADR-0010](adr/0010-news-ack.md) 決めたこと 4〜6）: Chief of Staff は `andon news ack` を打つ。command は自分の端末（`HC_TERMINAL_ID`）を `hc get` で読み、ラベル `role=chief-of-staff` があればそのときの `turn` で `news.ack=<turn>` を書く（上書き。無ければ書かずに終了コード 1）。dispatcher は `<news>` を渡すときにその端末の `turn` を控え（控えの `hook`。③の待ち役は合図だけで、渡すのは①）、渡したターンが終わったとき `news.ack` が控えた値と同じなら `news.replied=<そのときの turn>` を書く（答えの文は読まない）。経路①②では、渡すときにラベルがもうその値だった（同じ turn の前の ack。`Stop` の block の続きは hc の `turn` が進まない）ら数えない。確かめ済みにした ack は、dispatcher がラベル `news.ack` を消す（`hc label <端末> news.ack=`）ので、同じ turn の続きで次の `<news>` を渡すと、その2回目の ack も数える。ack の無い2回目は書かない。ack の無いターンは、答えが `<no-reply>` だけでも書かない（オーナーが見る返事に数える。`<no-reply>` の照合は ack を入れたバージョン〈v0.0.8〉の次のバージョンで外した。決めたこと 6）。書いた数は控えに数える（`replied`）。
- dispatcher の控え `~/.local/state/andon/dispatcher/<slug>.json`（`XDG_STATE_HOME` があればその下）: `log.jsonl` の読んだ位置（相談 F1 が入れば cursor）・前回の ready・待ちの通知・フックで渡した端末・起動したレビュアー（`issue` → `reviewer_issue`・`commit`）・回した gate（`issue` → `sha`）。kanban には書かない（kanban に書くのは kanban の CLI 経由の行だけ。dispatcher の行の `by` は `terminal:dispatcher`）。控えの中の形は dispatcher だけが読むので約束にしない（schema は無い）。

## 7. gate の条件表と記録

**条件表** `package/gate.json`（既定）＋ セルの `gate.local.json`（上書き。深い併合ではなく、キーごとの置き換え）。仮設の gate の条件表のキー（`size_review_lines`・`size_human_lines`・`test_paths`・`tier_a_paths`・`tier_b_paths`・`tier_c_paths`・`tier_c_path_exceptions`・`tier_c_added_line_patterns`・`repos{merge, strip_prefix, check[]}`）に、`repos.<repo>.tier_overrides`（パスの glob → レベル）・`repos.<repo>.github_checks`・`github_checks_wait_minutes`・`screen_paths`（下）を足す。既定の条件表で案件 repo の `AGENTS.md`・`REVIEW.md` は **B**（オーナーの決定 2026-11-05。design.md §6 問い7。Andon の repo とセルの repo は C のまま）。条件表を変えるのはレベル C（オーナー）。

```json
{"size_review_lines": 500, "github_checks_wait_minutes": 30,
 "test_paths": ["tests/**"],
 "tier_a_paths": ["docs/**", "tests/**", "README*"],
 "tier_b_paths": ["package/lib/**", "**/*.sh"],
 "tier_c_paths": ["image/**", ".github/workflows/**", "package/gate.json", "**/AGENTS.md", "**/.claude/**"],
 "tier_c_path_exceptions": {"**/.claude/**": ["**/.claude/skills/**"]},
 "tier_c_added_line_patterns": ["\\bsudo\\b", "curl[^|]*\\|\\s*(ba)?sh"],
 "repos": {"github.com/<owner>/sample-site": {"merge": "squash", "check": ["bash tests/*.sh"], "github_checks": "required",
                                            "tier_overrides": {"AGENTS.md": "B", "REVIEW.md": "B"}}}}
```

- キーはどれも必須ではない（`gate.local.json` は置き換えるキーだけを持つ）。知らないキーは拒む。`repos.<repo>.merge` は `merge` / `squash` / `rebase`、`tier_overrides` の値は `A` / `B` / `C`。重ねたあとに `size_review_lines`・`github_checks_wait_minutes` が無ければ、gate は誤り（終了コード 3）。
- `size_human_lines`: テストを除いた変更の行数がこれを超えた PR をレベル C にする線。既定の条件表は持たず、gate は行数だけを理由にオーナーへ回さない（[ADR-0076](adr/0076-verifiable-change-per-pr.md) 決めたこと 11）。セルの `gate.local.json` に書くと、今までどおり線が働く。`size_review_lines`（超えた PR をレベル B にし、独立レビューを求める）は既定の条件表に残る。
- `repos.<repo>.github_checks`: PR の head に GitHub の checks（Actions の CI など）が要るか。`required`（既定）は1つも無ければ待ち、`optional` は1つも無くても通す（CI の無い repo）。どちらでも、在る checks は通っていなければ止める。
- `github_checks_wait_minutes`: `required` の repo で checks が1つも無いとき、課題が `review` に入った `log.jsonl` の行の `at` からこの分だけ待ち、過ぎたら `needs_human`（push の直後で checks がまだ付いていないのと、CI が無いのとを分ける）。
- `screen_paths`: 画面のファイルの glob の配列（既定は無し＝空。案件の `gate.local.json` で `web/**`・`**/*.css` などを指す。ADR-0018 決めたこと 2）。PR の変更されたファイル（`strip_prefix` を外し、rename の元も）が当たり、PR の本文とコメントのどれにも GitHub の添付の URL（`https://github.com/user-attachments/assets/<id>`。`gh pr create`／`edit`／`comment --attach` と Web の画面で上げた画像・動画）が無ければ `fix`、`reasons[]` に当たったファイルごとに `screen_paths: <file> に当たるが画面の証拠（添付）が無い`。外の画像の URL・書き換えられていない相対パス（`![x](./a.png)`）・画像でない添付（`user-attachments/files/`）は添付と数えない。どの commit で撮ったかは見ない。
- `tier_c_added_line_patterns`: 差分の追加行に当てる正規表現の配列。gate は差分を hunk ごとに読み、パターンに当たった文字列を追加行と削除行で数える（hunk の中は見出し `@@ -a,b +c,d @@` の行数で数えるので、行の頭が `+++`・`---` の行も追加行・削除行に数える。見出しの `--- a/…`・`+++ b/…` は数えない）。同じ文字列の数が追加行のほうで多い hunk が1つでもあれば、`tier_reasons[]` に `追加行 <パターン>` を書いてレベル C にする。追加行が当たっていても、どの hunk でも増えていなければ、`追加行 <パターン>（増えていない）` をレベル B の理由にする（もとからあった語を書き換えた行で、オーナーでなく独立レビューが見る。`docs/**` だけの差分も A にならない。[ADR-0041](adr/0041-delegation-cap-out-of-command.md) 決めたこと 4）。新しいファイルと足すだけの hunk は C になり、別の hunk の削除行では打ち消さない（ファイルを消して別の名前で足した変更も C）。削除行だけが当たるときは理由にしない。どのパスにも、どのパターンにも同じ決まりを使う。

**記録** `issues/<id>/library/gate/<head sha>.json`（`andon issue gate` が書く。`--dry-run` では書かない。dispatcher の道では `andon issue merge` が回し、マージしたら `merged` を書く）:

```json
{"at": "2026-11-04T09:10:00Z", "id": "A-0012", "pr": "https://github.com/<owner>/andon/pull/12", "head": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08",
 "tier": "B", "tier_reasons": ["internal/issue/issue.go は tier_b_paths"], "changed_lines": 212,
 "checks": [{"cmd": "bash tests/*.sh", "ok": true}],
 "github_checks": {"state": "success", "names": ["tests"]},
 "review": {"state": "current", "issue": "A-0013", "commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "must_fix_open": 0, "waived": 1},
 "acceptance": {"pass": 3, "fail": 0, "manual": 0},
 "delegation": {"merge": "B", "ok": true},
 "decision": "approve", "reasons": [], "merged": true}
```

- `at` は gate が PR の head の GitHub の checks を読んだ時刻（`github_checks` はそのとき読んだもの）。gate を始めた時刻ではない（条件表の `check` を回すあいだに checks が変わっても、記録は読んだ時刻と中身で揃う）。
- `base_ahead` は任意で、2026-12-17 までのバージョンが書いた、判定の時に既定ブランチが PR の分かれ目より何 commit 先にあったか（compare の `ahead_by`）。今の gate は書かない（[ADR-0086](adr/0086-lighter-sdlc.md) 決めたこと 3）。前のバージョンの記録を書き戻せるよう schema に残す。`reserve_update` は任意で、仕組みが働く repo として判定したとき（下の「仕組みが働く repo」）だけ `true` で書く。足してもバージョンは上げない（原則4。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 5）。
- `restack` は任意で、`decision: fix` の記録にだけ `true` で書く。積んだ課題の前の課題が main に入ったあと、載せ替え（`andon issue restack`）を頼む直しの印で、計測と振り返りはこの記録を差し戻しに数えない（[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8・12）。足してもバージョンは上げない（原則4）。
- `carried_from` は任意で、取り込みの形の head（下の「取り込みの形」）で、鎖の前の head か報告の commit を gate が前に判定していて、今回も同じ判定（`approve` か `needs_human`）を同じ理由（`reasons[]` が同じ並び）で決めたときだけ、引き継いだ判定の元の head を書く（ふつうは報告の commit。鎖の途中の head で判定が変わって問いを出していれば、その head。開いている gate の問いはこの head を指す）。計測と振り返りはこの記録を数えない（同じ差分の判定を 2 度数えない。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 8）。足してもバージョンは上げない（原則4）。
- `base_ahead`・`reserve_update`・`restack`・`carried_from` のほかのキーは全部必須。`review.state` は `current`（`findings.json` の `commit` が `head`、または PR の差分が同じ。§3）/ `stale`（違う）/ `missing`（無い・読めない）/ `off`（課題の `review: off`）。`current`・`stale` では `issue` と `commit` が必須、`missing`・`off` では2つとも書かない。`delegation.merge` は委譲が無ければ `none`。
- **古い base**（[ADR-0086](adr/0086-lighter-sdlc.md) 決めたこと 3）: gate は古い base を差し戻しの理由にしない。PR の分かれ目より後に既定ブランチで検査の置き場（`internal/gate` の `CheckPlaces`）が変わった PR、既定ブランチの変更が多くて読み切れない PR、PR 自身が検査の置き場を変えて既定ブランチが進んだ PR も、ほかに理由が無ければ通す。既定ブランチとの比べ（GitHub の compare）は読まない。衝突は今までどおり PR の事情として見る。base の最新を求めるかは repo の ruleset だけで決める。2026-12-17 までのバージョンは、この 3 つを `fix`（`base が古い: …`）で返していた。その記録の理由は今も PR のコメントと印の文に読む。
- **仕組みが働く repo**（[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 4・5）: 既定の branch の ruleset が base の最新（`required_status_checks` の規則の `strict_required_status_checks_policy`）と印 `andon/gate`（必須の check の名前）の両方を求め、条件表の `repos.<repo>.merge` が `rebase` でない repo。gate は PR の事情・予約キー・条件表が揃った、積んでいない PR の判定のたびに、`gh api repos/<owner>/<repo>/rules/branches/<既定の branch>?per_page=100` を 1 回読む（読んだ値を使い回さない。古い形の branch protection は読まない。規則が複数の ruleset に分かれていても、どれかの規則が base の最新を求め、どれかの規則が印を必須にしていれば働く）。働く repo では、記録に `reserve_update: true` を書く（遅れた PR のマージは GitHub が断り、main を取り込んだ head を gate が判定し直してから入る）。ruleset が読めない（権限・404・形が違う・規則が 100 件以上）・base の最新だけを求めて印が必須でない・印だけが必須・マージの方式が `rebase` の repo は、働かない repo として `reserve_update` を書かない。どちらの repo でも判定は同じ。gh の上限（rate limit）で読めないときだけは判定しない（終了コード 3。上限の間に担当へ差し戻さない）。条件表にキーは足さない。
  - **取り込みの形**（決めたこと 8）: PR の head が `report.json` の `commit` と違っても、head が取り込みの形でつながれば、gate は担当へ差し戻さない。取り込みの形の head は、親が 2 つで、一方が報告の commit か同じ形でつながる head、もう一方が既定の branch（`refs/remotes/origin/<既定の branch>`）の commit で、中身（tree）が 2 つの親を git が自動で合わせた結果（`git merge-tree --write-tree`）と同じ merge commit の鎖（`internal/gate/carry.go` の `CarryChain`。32 段まで）。だれが取り込んでも（dispatcher・オーナーの「Update branch」・担当の `git merge`）同じに扱う。衝突を手で解いた merge・合わせる時に中身を書き足した merge・取り込みの上に足した commit は形に合わず、今までどおり「report.json の commit が PR の head と違う」で `fix`。gate は形を見る前に、PR の head と既定の branch を担当の worktree の git へ取ってくる（`git fetch origin <head> +refs/heads/<既定>:refs/remotes/origin/<既定>`。worktree のファイルと branch は動かさない）。origin に届かなければ（既定の branch だけも取ってこられなければ）判定しない（終了コード 3。網の切れ目や、ほかの worktree の fetch と ref の鍵を取り合ったときに、取り込んだだけの PR を差し戻さない。dispatcher が次の巡で回し直す）。origin に届けば head をもう 1 度取りにいき、それでも head だけが取れないとき（head が origin に無い）と、担当の worktree が無いときは、形を見ずに今までどおり差し戻す。PR の base が repo の既定の branch でなければ、形を見ない（既定でない base の commit を合わせた head は取り込みではない）。
    - 形が合えば、レビューは PR の差分が同じかで照らす（§3。取り込みは差分を変えないので `current` に引き継ぐ）。受け入れ条件と実行の記録は、報告の commit で撮ったものを今までどおり読む。
    - 前の判定を引き継いだ記録（`carried_from` を書いた記録）では、PR へのコメントを書かず、Chief of Staff への通知を積まず、問いを新しく出さない（印 `andon/gate` は今の head に書く）。開いている gate の問いはそのまま元の head（`carried_from`）を指し、オーナーの答えはその問いで受ける。前と違う判定か違う理由を決めたら（委譲が変わってオーナー待ちになった・checks が落ちた・checks が来ないまま待ちを過ぎた）、head が動いたときと同じに前の問いを閉じ、新しい判定のとおりに進める。引き継いだ needs_human でも、元の head を指す gate の問いがもう閉じていれば（止めた・ruleset を戻したで閉じた）、dispatcher は問いを出し直す。
    - GitHub の checks の待ち（`github_checks_wait_minutes`）は、取り込みの形の head では、gate がその head を初めて見た時刻からも数える（`review` に入った時刻からと両方で過ぎたときだけ過ぎたと読む。取り込むと CI が走り直すので）。dispatcher が checks を待つ巡で gate を回すかも、同じ時計で決める。初めて見た時刻は `gate/<head>.seen`（中身の無いファイルの mtime）に置き、`--dry-run` は置かない。`.json` でないので、gate の記録を読む口は読まない。
  - オーナーが ruleset を戻したとき: dispatcher（`andon issue merge`）は、`reserve_update: true` の記録で、dispatcher が自分でマージする `approve`（merge の記録に `approved`。遅れていれば列で取り込みを待つ）を決めた `review` の課題について、PR の head を聞くのと同じ 1 分に 1 回、既定の branch（`gh api repos/<owner>/<repo>`）と ruleset を読む。働かない repo に変わっていれば、gate の問い（`from: gate`）を閉じて、同じ head で gate を回し直す（働かない repo では取り込みが打たれないので、回し直さないと PR は動かない）。オーナーのマージを待つ判定（`needs_human` と merge: person の `approve`）は回し直さない（gate は古い base を差し戻しの理由にしないので、回し直しても同じ判定を出し直すだけになる。[ADR-0086](adr/0086-lighter-sdlc.md) 決めたこと 3）。gh の上限のときは回し直さず `rate-limited` を返す。
- `decision` と `reasons[]` は決定式（純粋関数）の出力そのまま。PR のコメントと commit status（`andon/gate`）の説明文は、記録から作った**外の人が読む文**で、記録の文をそのまま写さない（記録の正は kanban の側。[ADR-0026](adr/0026-pr-rules-for-outside-readers.md) 決めたこと 9）。内輪の語（`needs_human`・`tier`・`delegation`・`report.json`・`issue.yaml`・条件表）を使わない。
  - 頭は必ず `andon gate: `（dispatcher がこの頭で gate のコメントを見分け、オーナーの手直しから除く。§14）。続けて判定ごとの見出し: `approve` は「確かめが通った変更です」、`fix` は「作った側が直してから出し直す変更です」、`needs_human` は「メンテナーの判断が要る変更です」、`behind` は「前の変更のマージを待っている変更です」（`behind` の 2 件目からの理由は「前の変更が入ったあとに見ること」として並べる）。commit status の説明文は、`approve` と `behind` 以外では見出しに最初の理由（コメントと同じ外向けの文）を括弧で足し、理由が 2 件以上なら「、ほか N 件」を足す（例「andon gate: メンテナーの判断が要る変更です（自動でマージしてよい範囲を超える変更）」）。140 字を超えるときは理由を「…」で切る（[ADR-0054](adr/0054-gate-status-by-decision.md) 決めたこと 5）。
  - コメントの本文は、見出しと commit のあとに、理由（`reasons[]` を1件ずつ外向けの文に直したもの）・変更の区分（`tier` の A／B／C を「自動の確かめだけで足りる変更」「レビューが要る変更」「メンテナーが見る変更」に、`tier_reasons[]` を外向けの文に直したもの）と変更の行数・検査ごとの結果・CI（`github_checks`）・レビュー・自動でマージしてよい範囲の中か外か。
  - 外向けの文の表は `internal/gate/comment.go` にある。表に無い記録の文は「そのほかの理由」と書き、記録の文を外へ出さない（記録の文を足したら表にも足す。足し忘れは `go test ./internal/gate/` が落とす）。
- **印**（commit status `andon/gate`。印の決まりの正はここ。[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 3・18、[ADR-0054](adr/0054-gate-status-by-decision.md) 決めたこと 8）: gate と dispatcher が PR の今の head に書く。状態ごとの印は次の表のとおり。

  | 状態 | 印 | 説明文 |
  |---|---|---|
  | 判定の前（レビュー中・担当が直している・CI を待っている。gate の `wait`） | 書かない | — |
  | 通した（`approve`） | 緑（`success`） | 「andon gate: 確かめが通った変更です」 |
  | オーナー待ち（`needs_human`） | 緑（`success`） | 「andon gate: メンテナーの判断が要る変更です（<最初の理由>）」 |
  | 差し戻し（`fix`） | 赤（`failure`） | 「andon gate: 作った側が直してから出し直す変更です（<最初の理由>）」 |
  | 前の PR 待ち（`behind`。積んだ課題。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8） | 黄（`pending`）。積んだままの head には緑を付けない | 「andon gate: 前の PR のマージを待っている」 |
  | Chief of Staff が止めている（§2 の `hold`。`andon issue hold`） | 緑だった印を黄（`pending`）に書き換える。渡していない head（判定の前・`fix`）には書かない | 「andon gate: メンテナーの確認を待っています」 |
  | 判定のあとに、課題が `doing` に戻った | 緑だった印を赤（`failure`）に書き換える | 「andon gate: 作った側が直しています」 |
  | Chief Engineer の文書の PR が `review` に入った（gate を通らない） | 緑（`success`） | 「andon gate: 仕様・設計の文書です。メンテナーがマージします」 |

  - 緑は「マージしてよい」を指す。オーナー待ちはオーナーがマージしてよい状態なので緑にし、赤くしない。担当が直している commit は、前に渡した commit でも今は渡していないので赤にする。`doing` に戻ったときの説明文は、ADR の文（「担当が直しています」）を、外の読み手に内輪の語を出さない決まりに合わせて「作った側が」と書く。
  - 同じ commit に同じ状態と説明文の印が既にあれば、書き直さない。ただし、その印にリンク（`target_url`）が無く（前のバージョンの印か、コメントを書けなかった回の印）、gate が今回コメントの URL を得たときは、リンクを付けて書き直す（ADR-0054 決めたこと 6）。
  - gate は判定のたび、コメントを先に書き、`gh pr comment` が出したコメントの URL を印のリンク（`target_url`）にする。コメントを書けなかったときは、リンクの無い印を書く（ADR-0054 決めたこと 6）。`wait` は印もコメントも書かない。
  - 決めるのは純粋関数（`internal/gate/mark.go` の `WantMark`・`DecisionMark`）で、表のテストは `go test ./internal/gate/`。
  - **dispatcher が揃える**（ADR-0056 決めたこと 5・6）: dispatcher が見回りで打つ `andon issue settle`（§13 の「オーナーのマージの片付け」）は、PR の状態を聞く 1 分に 1 回の読み（`gh pr view --json state,mergeCommit,headRefOid,statusCheckRollup,…`）で、開いている PR の今の head の印を読み、上の表と違えば書き直す。GitHub に聞く回数は増やさない。あるべき印は、その head を gate が判定した結果（`library/gate/<head>.json` の `decision`・`reasons`）と、課題の status（`review`・`doing`）と、Chief Engineer の課題か（`profile: chief-engineer`）から決める。判定の無い head（gate の前・`wait`・gate のあとに push された head）には書かない。使う判定は、dispatcher の merge の記録（`<slug>.merge.json`）が、課題が今 `review` に入っている行（`log.jsonl` で最後に `review` に入った行）についてこの head の判定を持つときだけ（同じ head のまま `review` に入り直し、今の回の gate がまだ決めていなければ、前の回の判定から書き戻さない。時刻は秒までで、gate は `review` に入った秒と同じ秒に判定を書くことがあるので、時刻では比べない）。閉じた PR とマージされた PR には書かない。`gh pr view` の `statusCheckRollup` は説明文を出さないので、今の印とは状態だけで比べる（前のバージョンが書いた、オーナー待ちの赤い印も緑に直る。ADR-0054 決めたこと 7 をこの部分だけ覆す）。書くのは課題の鍵（`<slug>.issue.lock`）の中で、書けなければ settle の出力の `log` に書いて次の読みで書き直す。dispatcher は `log` の行を自分のログに写す。
  - **Chief Engineer の文書の PR の古い base**: 文書の PR は、分かれ目より後に既定ブランチで検査の置き場が変わっても `review` の間は緑を保つ（[ADR-0086](adr/0086-lighter-sdlc.md) 決めたこと 3 が ADR-0056 決めたこと 19 を覆した）。既定ブランチとの比べは読まない。前のバージョンが書いた古い base の赤は、次に PR を読んだとき緑に直る。
  - 残る隙間: 課題が `doing` に戻ってから dispatcher が次に PR を読むまで（長くて 1 分ほど）、前の緑が残る。
- **決定式の順**（`internal/gate/decide.go` の `Decide`。[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 4）: kanban と PR が合わない（`fix`）→ PR が open でない・draft（`fix`）→ PR の事情（衝突・base・作者・fork・ファイルの件数。`needs_human`）→ 予約キーを信じられない（`needs_human`）→ 条件表に repo が無い（`needs_human`）→ 条件表の検査 → GitHub の checks が落ちた（`fix`）→ レビュー → 受け入れ条件 → 実行の記録 → 画面の証拠 → GitHub の checks を通すか決められない（`needs_human`）・CI の待ち（`wait`）・CI が来ないまま待ちを過ぎた（`needs_human`）→ **委譲の外（`needs_human`）** → `approve`。**積んだ課題**（信じられる `stacked_on`。§2）では、今なら `approve` か `needs_human` になる判定を `behind`（前の PR 待ち）に置き換え、記録の `reasons[]` の 1 行目に「前の課題 <id> の PR がまだ main に入っていない」、続けて今ならオーナーへ回す理由（作者・予約キー・条件表の repo・同じ head で 2 度目の Must fix・見送った Must fix・通すか決められない checks・checks の来ないまま待ちを過ぎた・委譲の外）を判定を止めずに写す。`fix` と `wait` は今と同じ順で返す。積んだ PR では、base が既定ブランチでないこと・draft であること・衝突・ファイルの件数を見ず、代わりに PR の base が前の課題の branch でも既定ブランチでもないとき（「積んだ PR の向き先が、前の課題 <id> の branch でも既定ブランチでもない」）と、draft でないとき（「積んだ PR が draft でない（前の課題 <id> が main に入るまで draft で置く）」）に `fix` を返す。`stacked_on` を信じられない課題は積んでいない課題と同じに判定する（base が既定ブランチでなければ `needs_human`。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8）。前の課題が kanban で `done` なら、gate は前の課題の `report.json` の PR を `gh pr view --json state,baseRefName` で読む（`internal/gate/gate.go` の `prevInMain`）。PR が既定ブランチへ `MERGED` で、積んだ PR が open なら、ほかのどの判定よりも先に `fix`（`reasons[]` は「前の課題 <id> が main に入った。andon issue restack で載せ替える」の 1 行だけ。記録に `restack: true`）を返す（決めたこと 12）。そうでなければ（PR が無い・閉じた・既定ブランチでない base へ入った）前の課題はマージされずに終わったと読み、`wait` のほかは `behind` に置き換え、`reasons[]` の 1 行目を「前の課題 <id> がマージされずに終わった」にし、続けて今ならオーナーへ回す理由と `fix` の理由を写す。オーナーへの問いは出さない（決めたこと 14）。委譲の範囲の外かは、通す直前に見る。差し戻す理由があれば、オーナーがマージする変更でも先に担当へ差し戻し、CI が走っている間は待つ。オーナー待ちの理由が委譲だけなら、検査・CI・レビュー・受け入れ条件は通っている。委譲の外の変更でも、GitHub の checks を通すか決められないときと CI が来ないまま待ちを過ぎたときも、条件表の検査は回す（オーナー待ちの緑の印を付ける前に、差し戻す理由を拾う）。衝突は `mergeStateStatus` が `DIRTY` か、`mergeable` が `CONFLICTING` のとき（必須の check が足りない PR は `BLOCKED` になり、衝突と重なったときの順は GitHub の文書に無い。決めたこと 13）。
- `github_checks`: PR の head の GitHub の checks（GraphQL の `pullRequest.headRefOid` と head の commit の `statusCheckRollup.contexts` を、100件ずつ全ページ読む。ページの間に head が動いたら判定しない。gate 自身の commit status `andon/gate` は数えない。同じ check〈CheckRun は app・workflow の id〈表示名でなく GraphQL の `Workflow.id`。別ファイルの同じ表示名の workflow を束ねない〉・名前、status は context〉の実行が複数あれば、最新〈CheckRun は `databaseId`、status は `createdAt`〉の1つだけを数える＝再実行の前の failure を数えない。新旧を判別できない〈同じ時刻・同じ id〉ときは悪い方を残す）を1つの状態にまとめたもの。`state` は一番悪いもの: `failure`（failure・cancelled・timed_out・startup_failure・status の error）＞ `unknown`（action_required・stale・知らない値）＞ `pending`（終わっていない・status の pending・expected）＞ `success`（success・skipped・neutral。neutral は GitHub のブランチ保護と同じく通す）。1つも無ければ `none`（gate 自身の `andon/gate` だけのときも）。`names` はその状態にした checks の名前（`success` では通した checks 全部。`none` では空）。
- GitHub の checks の決定: `failure` → `fix`（担当が直せるもの）。`unknown` → `needs_human`。`pending`、または `required` の repo で `none` → **`wait`**（ほかに止める理由が無いときだけ。止める理由があればそちらを返す）。`none` のまま `github_checks_wait_minutes` を過ぎたら `needs_human`。`pending` は時間でオーナーへ上げない（走り終われば success か failure になる）。checks が通っていないあいだは条件表の `check` を回さない。
- **止めている課題は判定しない**（[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 9・10）: `andon issue gate` は gate の鍵（`library/.gate.lock`）を取ってから課題を読み直し、§2 の `hold` で止めていれば（値が空でも、最後に消したのがこの課題の担当かそのレビュアーの端末なら止めているものとして）、GitHub を1度も読まずに `{"decision": "wait", "reasons": ["Chief of Staff が PR を止めている（理由の課題 <id>）。…"]}` を出して終了コード 5 で返す。記録・コメント・印は書かない。`--dry-run` も同じ。`github_checks_wait_minutes` は数えない（止めている間に過ぎても `needs_human` にしない）。止めを読めなければ止めているものとして `wait`。
- **止める口**（`andon issue hold <id> <理由の課題>`・`andon issue unhold <id>`。Chief of Staff の端末で打つ。決めたこと 7・8）: どちらも課題の鍵（`<slug>.issue.lock`）、gate の鍵の順に取る。`hold` は、課題が done でなく、理由の課題が在って done でなく自分でないことを確かめ、`hold` を書き、gate が今の head を渡していれば（印が緑のはずの状態）その head の印を黄に書いてから返る。渡していない head・閉じた PR・PR の無い課題には書かない。印を書けない・`report.json` か PR を読めない・PR がもうマージされているときは、`hold` は書いたまま終了コード 1 で理由を出す（dispatcher が次に PR を読むとき揃える。オーナーにはまだ待つよう伝えない）。`unhold` は `hold` を消すだけで印は書かない（次の巡で gate が回り直して書く）。止めていなければ何もしない。
- **`wait` は記録に書かない**: `andon issue gate` は記録の形を stdout に出して終了コード 5 で返すが、`gate/<head>.json`・PR のコメント・commit status は書かない（見回りのたびに PR を埋めない）。読み手（dispatcher）は控えの `gates` に書かず、次の見回りで gate から回し直す。ただし `wait` を返した head は控えの `waits` に書き、同じ head の checks が走っている間と、1つも無く `github_checks_wait_minutes` を過ぎていない間は gate を回さない（見回りでは checks だけを GraphQL で読む。REST の上限を使わない）。
- `acceptance`: `report.json` の `acceptance[]` の `result` ごとの件数。`run` のある行が指す記録（§24）の `commit` が `head` と違えば、その行を `stale_runs`（`{"id", "run", "commit"}` の並び。1件以上。無ければキーを書かない）に出す。古い記録では戻さない（[ADR-0035](adr/0035-pstack-correct-and-verification-skill.md) 決めたこと 2）。指す記録が証拠にならない（§24 の4通り）ときは `fix` で、`reasons[]` に行ごとの理由（`受け入れ条件 <id> の記録 runs/<n>.json が無い` など）。足してもバージョンは上げない（原則4）。
- `delegation`: この課題の判定に使った委譲の `merge` の値と、判定のレベルがその中か（§11）。外なら、ほかに止める理由が無いとき（上の決定式の順の最後）に `decision: needs_human`、`reasons[]` に `delegation: merge=B < tier C`。`merge` は、プロジェクト全体の `merge` と、この課題を名指しした有効な grant（§11 の `grants[].issues`）の値のうち、いちばん広いもの。担当が `risk.one_way: true` を申告した課題では名指しを読まず、プロジェクト全体の `merge` で判定する（`manual` があるだけなら名指しが効く）。`grant` は任意で、名指しの grant がレベルを通したとき（プロジェクト全体の `merge` だけでは外だったとき）だけ、その grant の `id`（`d<n>`）を書く。どの許しで入ったかを、あとから課題ごとに辿るため。足してもバージョンは上げない（原則4。[ADR-0041](adr/0041-delegation-cap-out-of-command.md) 決めたこと 6・7・9）。
- gate は、決めたあとは head が動くまで回り直さない（`behind` のあとは、前の課題が `done` になったときにも、PR が open なら同じ head で 1 回だけ回り直す。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8・12。仕組みが働く repo で approve を決めたあと、repo が働かない repo に変わったときも、同じ head で回り直す。上の「仕組みが働く repo」）。名指しを書いても、gate がもう決めた課題には head が動くまで効かない。名指しは gate が回る前に出す（[ADR-0041](adr/0041-delegation-cap-out-of-command.md) 決めたこと 8）。
- 読み手: dispatcher（approve → `merge: auto` ＋ 委譲の範囲内なら、マージの直前に課題の予約キーと委譲の `merge`〈gate と同じ課題ごとの値。gate のあとに名指しが取り消されるか期限が切れれば、値が変わってマージしない〉、PR の head と GitHub の checks を読み直し、head が記録の `head` のまま・checks が通る状態のときだけマージ → `andon issue finish`。違えば打たず、次の見回りで gate から回し直す。打った `gh pr merge` が base の動きか、必須の check がまだ揃わないこと（「the base branch policy prohibits the merge」。印を書いた直後に GitHub の計算が追いつかない）で通らなかったときも、次の見回りで gate から回し直す（3回まで。ADR-0056 決めたこと 12）。残る隙間: マージの直前の読み直しと `gh pr merge` の間に、同じ head のまま checks が走り直した・落ちたときは止められない（`--match-head-commit` が固定するのは head だけ）。サーバーの側で checks を強制できるのはブランチ保護（ruleset）だけで、private の repo の Free のプランでは使えなかったが、2026-11-09 に public にして ruleset `main`（PR 必須・required checks `tests` と `go`・force push と削除の禁止）を付けたので、この隙間は塞いである。wait → 控えの `gates` に書かずに次の見回りで回し直す（checks が揃うまでは checks だけを読んで待つ）。fix → 担当へ `hc send`。`needs_human` → §5 の問いを `from: gate` で出す）・振り返り（fix の理由・レベルの分布）・オーナー。

## 8. hc との約束

| 何 | 形 | 書き手 | 読み手 |
|---|---|---|---|
| 担当・レビュアーの端末の名前 | `<slug>-<id を小文字>`（`a-z 0-9 - _`、32字まで） | `andon issue start`・`andon issue resume`・dispatcher | dispatcher・ボード |
| Chief of Staff の端末の名前 | `<slug>-cos`（cwd は kanban の root）。`andon open` は `--keep` を付けて起動する（herdr-core が戻すのは `--keep` の端末だけ。[ADR-0082](adr/0082-resume-in-place-and-kept-herdr-core.md) 決めたこと 12） | `andon open` | `andon open`（動いているものを使うときに名前と cwd を照らす） |
| ラベル | `role=chief-of-staff \| dispatcher \| chief-engineer`・`project=<slug>`・`issue=<id>`・`title=<タイトル>`・`news.replied=<turn>`（dispatcher が書く。§6）・`news.ack=<turn>`（Chief of Staff の「オーナーに言うことが無い」の申告。`andon news ack` だけが書き、dispatcher〈`drain`〉が読む。§6）・`session=<id>`（ハーネスのセッションの id。kanban の `session` と同じ値。hc の template は呼び手の環境変数を渡さないので、template の `command`・`resume` の行が `andon issue session` で自分の端末のこのラベルを読み、Claude 系は `--session-id`／`--resume`、Codex 系は `resume <id>` に渡す。`andon issue start`〈Claude 系〉・`andon design start`・`andon issue resume`・dispatcher〈Claude 系のレビュアー〉・`andon open`〈Chief of Staff。template の `command` がこのラベルを読んで `--session-id` に渡すときだけ〉が付ける。Chief of Staff の端末では、`andon terminal resume`〈記録が無く新しい会話で戻るとき〉と SessionStart のフック〈`andon terminal session`。§9〉も書き直す。[ADR-0012](adr/0012-resume-and-worktree-home.md) 決めたこと 11・14）・`resumed=<pid>`（その場の再開で戻った Chief of Staff の端末。`andon terminal resume` が自分の pid〈端末の最初のプロセス〉を書く。値が `hc get` の `pid` と同じで、前に出ているものが引数の無いシェルでなく、agent が Claude Code なら、top-level の argv がシェルでも `andon open` は動いていると読む。herdr-core が戻してもラベルは消えないので、値の合わない端末は動いていると読まない。[ADR-0082](adr/0082-resume-in-place-and-kept-herdr-core.md) 決めたこと 12）・`scope=<HC_SCOPE …>`（端末の印。空白で区切って並べる。`andon issue start`・`andon issue resume`・`andon design start`・dispatcher〈レビュアー〉が起動した端末の pid の環境から読んで書き、resume が替える前の素のシェルの端末・dispatcher が使用量の上限で付け替える前のレビュアーの端末・`andon issue finish` が止める前の生きている端末は、今の印を足して書き直す。finish は終わった端末の印をここから読み、端末の番号と印が合うプロセスを止める。[decisions/2026-12-17-resume-keeps-replaced-terminal-scope.md](decisions/2026-12-17-resume-keeps-replaced-terminal-scope.md)・[decisions/2026-12-23-reviewer-and-engineer-terminal-scope.md](decisions/2026-12-23-reviewer-and-engineer-terminal-scope.md)）・`first_message.sent=false`（最初のメッセージが届かなかった〈`hc run` の `first_message` が `sent: false`、か `started: false`〉担当・Chief Engineer・レビュアー。`andon issue start`・`andon design start`・dispatcher〈レビュアー〉が付け、dispatcher が送り直して外す。[dispatcher.md](dispatcher.md) §5） | command・dispatcher | ボード・dispatcher・フック（自分の課題を引く） |
| Herdr App の置き場のラベル | `herdr.space=<id>`・`herdr.tab=<id>`（ラベルを持つのは Herdr App。id は command が決める: Chief of Staff は `andon-<slug>`・`andon-<slug>-cos`、Chief Engineer は `andon-<slug>`・`andon-<slug>-<id>`、担当は `andon-<slug>-<id>`・`andon-<slug>-<id>`（Space ＝ 課題。[ADR-0003](adr/0003-task-spaces.md)。machine に依らない。`machine` 付きの課題を `andon issue start` はまだ起動しない。ADR-0002 決めたこと 19）、レビュアーは担当の端末（kanban の `agent`）の値を `hc get --json` で読んで写す（読めなければ付けない）。dispatcher は kanban が1つなら `andon-<slug>`・`andon-<slug>-dispatcher`、2つ以上なら `andon-<セルの slug>-plant`・`andon-<セルの slug>-dispatcher`（セルの slug は hostname。ADR-0002 決めたこと 21）。`where` は App が書く出力で、Andon は読まず書かない。[ADR-0002](adr/0002-herdr-spaces.md)） | `andon open`・`andon design start`・`andon issue start`・`andon issue resume`（止まる前と同じ値。レビュアーは元の課題の担当の値 `andon-<slug>-<元の id>`）・dispatcher（自分の端末のラベルは boot とフックの `dispatcher.Ensure` が付ける。kanban の数が変わって値が変われば、見回りの合間に起動し直して今の値で付ける）。`andon issue finish` は触らない（端末の kill・rm で tab が空になって消える） | Herdr App |
| オーナーに端末を指す言い方 | `<Space 名> / <tab 名>`（App の `where` と同じ形。例 `sample-site / CoS`・`sample-site / CE A-0003 Billing の設計`・`A-0012 ログインの直し / A-0012`）。address は末尾に `（t7）` と添えるだけ。Andon の command は `hc attach` を打たず、最後に出た場所をこの形で出す | `andon open`・`andon design start`・`andon issue start`・Chief of Staff | オーナー |
| template の名前 | プロファイルの名前そのもの（`chief-of-staff`・`chief-engineer`・`claude`・`claude-medium`・`sonnet`・`fable`・`codex`・`codex-review`・`claude-review`）。プロファイルの frontmatter に `resume:` の行があれば、boot がその行を `command` にした `<profile>-resume` も作る（止まった端末をセッションの続きから起動する。元の template からは `resume:` を除く。`templates.local/` が同じ名前で勝てば勝った側から作る） | boot が生成 | `andon issue start`・`andon issue resume`（`hc templates` で存在を確かめる） |
| kanban の `agent` | 端末の address。作業側が別のマシンなら `<machine>/t7`（相談 F4） | `kanban start`（担当）・dispatcher（作業側の代筆）・`andon issue resume`（最初のメッセージが届いてから `kanban set`） | dispatcher・ボード |
| kanban の `session` | ハーネスのセッションの id（小文字の UUID）。Claude 系は起動するときに Andon が決めて `--session-id` で渡す。Codex 系は決める口が無いので、`resume` のときに記録（`$CODEX_HOME/sessions/**/rollout-*.jsonl` の先頭行 `session_meta` の `cwd`・`id` だけ）から cwd が同じ最新のものを引いて書く。agy 系も決める口が無いので、`resume` のときに agy の記録（`~/.gemini/antigravity-cli/cache/last_conversations.json` の、cwd と字で同じキーの値だけ）から引き、値が UUID の形で、会話の本体（`~/.gemini/antigravity-cli/conversations/<id>.db`）が在り、その最後に変わった時刻が課題の起動の記録（§18）の最後の続きからでない行の `at` より新しいときだけ書く（[ADR-0070](adr/0070-reviewer-harness-per-cell.md) 決めたこと 29） | `andon issue start`（Claude 系）・`andon design start`・`andon issue resume`・dispatcher（Claude 系のレビュアーを起動するとき） | `andon issue resume` |
| 起動の仕方 | `hc run --bg --outlive-parent --no-notify --name … --label … --cwd … [--on <machine>] <profile> "<最初の3行>"` | `andon issue start`・dispatcher | — |
| 積んで起動する | `andon issue start <id>` を `queued` の課題に打つと、積めるか（§25 の `stackable` と同じ決まり。kanban のファイルだけを読む）を確かめ、積めなければ理由1行で断る（何も作らず kanban にも書かない）。積めれば、前の課題の PR を `gh pr view --json state,headRefOid,headRefName` で読み、open で、head が gate の記録の commit と同じことを確かめる。origin から前の課題の branch を取り直し、その先が同じ commit であることを確かめてから、その commit から branch を切る（既定の branch の先からは切らない）。`branch`・`worktree`・`stacked_on`・`stacked_base` を Chief of Staff の端末で1つの `kanban set` で書き、`kanban start` で `doing` にする（kanban は信じられる `stacked_on` の前の課題を待つ相手に数えない）。起動に失敗したら4つとも消す。最初のメッセージに、前の課題の PR の branch の上に積んだことと、PR を `gh pr create --draft --base <前の課題の branch>` で出すことを足す（[ADR-0067](adr/0067-stacked-start.md) 決めたこと 4・5・7） | `andon issue start` | 担当・dispatcher |
| Chief Engineer の文書を待つ | `andon issue start <id>`（`--dry-run` も）は、文書の PR が main に入っていない Chief Engineer の課題（profile `chief-engineer`）の文書から切った課題を、理由1行で断る（何も作らず kanban にも書かない）。`done` でない Chief Engineer の課題は入っていないと読む。`done` でも、`report.json` に `pr` があれば、結果の記録（§19 の `outcome.json` の `result`）が `merged` なら入ったと読む。記録が `merged` でない・無い・読めないときは、`gh pr view <pr> --json state` が `MERGED` のときだけ入ったと読む（`andon issue finish` はマージせずに片付けられ、記録は片付けたときに1回だけ書くので、あとでマージされることがある）。`gh` が答えないときは確かめられないとして断る。`report.json` が在るのに読めないときは、`done` の課題でも文書の PR を指すか確かめられないとして断る。`pr` の無い `done` の課題（文書を書かずに返した）は待たない。切った課題と見るのは、その Chief Engineer の課題を `parent`（`parent` をたどった先も）か `after` に持つ課題と、`brief.md` か `links` がその課題の文書の PR か `branch` を指す課題。PR は `report.json` の `pr` で、`<owner>/<repo>/pull/<番号>`（scheme と host の有無を問わない）か `<owner>/<repo>#<番号>` で指す。同じ `repo` の課題なら `#<番号>`・`PR <番号>`・`pull/<番号>` でも指す。大文字と小文字は区別しない。番号の後ろに英数字が続く所と、前に英数字か `&` が付く `#<番号>` は指していない。`branch` は前後に英数字・`-`・`_`・`/` が付かない所で指す。Chief Engineer の課題と、`parent` のあるレビュアーの課題には当てない。読めない `issue.yaml` と、在るのに読めない `report.json` は、空と取り違えずに断る。通れば確かめ `design` を `ok` にする。文書の PR が main に入る前に起動すると、担当は ADR を PR の branch から読み、完了条件の決定の索引の行を直せずに残すため | `andon issue start` | Chief of Staff |
| 起動し直し | `andon issue resume <id> [--fresh] [--dry-run [--json]]`: `doing` で端末（kanban の `agent`）が無い・終わった・素のシェルの担当・Chief Engineer・レビュアーだけ（`todo`・動いている・`machine` のある課題は理由1行で止まる）。kanban の `worktree` が無ければ `git worktree prune` のあと `git worktree add <path> <branch>` で同じパスに戻す（パスは kanban の値のまま。今の置き場か旧の置き場の `<repo 名>/<slug>-<id>` でなければ止まる。あれば触らない）。レビュアー（profile `*-review` で `parent` のある課題）は `git worktree add --detach <path> <commit>` で戻し（commit はそのレビュアーの依頼書の「対象: … commit <sha>。」の行。無ければ止まる）、cwd は `issues/<rev>/`。セッションの記録（Claude は `<CLAUDE_CONFIG_DIR>/projects/*/<session>.jsonl` の有無だけ、Codex は上の `session` の行）が無ければ起動せず非 0。素のシェルの端末は、印 `HC_SCOPE` をラベル `scope` に控えてから止め（hc の名前は live の中で1つ）、消さずに残す。終わった端末も消さない（finish が終わった端末として引き、控えた印でその端末が残したプロセスを止める。[decisions/2026-12-17-resume-keeps-replaced-terminal-scope.md](decisions/2026-12-17-resume-keeps-replaced-terminal-scope.md)）。同じ名前・同じラベル（Chief Engineer は指揮側の Space）で `<profile>-resume` を起動する。最初のメッセージは「課題 … の続き。セルが起動し直した。…」。届かなければ起動した端末を片付けて非 0、kanban は変えない。届いたら起動した端末の印をラベル `scope` に控え（`andon issue start` も同じ）、kanban の `agent`（と変わった `session`）を書く。`--fresh` は `<profile>` の template で新しいセッション（最初のメッセージは start の2行に前の担当の `report.md` を読む1行）。`--dry-run` は hc を読むだけ（`get`・`ls`）で、計画（template・止まった端末・cwd・worktree と戻す手・branch・session・ラベル・最初のメッセージ・確かめの結果）を出す。[ADR-0012](adr/0012-resume-and-worktree-home.md) | `andon issue resume`（Chief of Staff・dispatcher〈R4〉） | — |
| lock | `andon issue start`・`resume`・`finish` は kanban ごとの lock（`$XDG_STATE_HOME/andon/dispatcher/<slug>.issue.lock`）を命令の間持つ（`--dry-run` は持たない）。dispatcher の控えの lock（`<slug>.json.lock`）とは別（dispatcher は控えの lock を持ったまま `andon issue finish` を打つ） | `andon issue start`・`resume`・`finish` | — |
| 乾いた実行 | `andon issue start <id> --dry-run [--json]`（`resume` の `--dry-run` は上の「起動し直し」）: 確かめ（本番と同じ順・同じ理由・同じ終了コード）だけを通し、hc を呼ばず、端末・worktree・branch・ラベル・信頼の設定を作らず kanban も書かずに、上の名前・ラベル・cwd・プロファイル・最初のメッセージ（`hc run` に渡す文そのもの）と依頼書の全文・worktree・branch・確かめの結果（`ok`／hc を呼ぶものと作る直前のものは `skipped`）を出す。`--json` の形はオーナーと評価が読む出力で、schema に無い（機械は判定に使わない。[決定](decisions/2026-11-09-issue-start-dry-run.md)）。Claude 系の `session` の値（ラベル `session=`）だけは起動するたびに新しく決めるので、本番と違う | `andon issue start` | オーナー・Chief of Staff |
| 再開の合図 | herdr-core 0.1.23 の OSC 7577。`ESC ] 7577 ; pid=<pid>:time=<unix 秒>:argv=<base64>,…:cwd=<base64>:mac=<本体と ":" と鍵の SHA-256 の16進> BEL`。鍵は環境変数 `OSC7577_TOKEN` で、無ければ 1 バイトも書かない。command は 64 語まで、列は 8192 バイトまで。書く先は制御端末で、無ければ端末の標準出力。組んで書くのは `internal/spawn` の部品だけ（[ADR-0082](adr/0082-resume-in-place-and-kept-herdr-core.md) 決めたこと 3）。dispatcher は鍵を取ったあと、自分の端末のラベルが `role=dispatcher` の常駐の回だけ、自分の pid で `<andon> dispatcher run`（作業フォルダはセルの repo）を出す（決めたこと 4）。dispatcher の端末を確かめる側は、前に引数つきのシェル（`foreground.name` もシェル）か再開の helper（argv の 2 語目が `__resume` で、argv の頭と `foreground.name` が herdr-core か hc）が出ていれば、そのプロセスが始まって 30 秒を過ぎるまで片付けない（決めたこと 5。[dispatcher.md](dispatcher.md) §5 の P3b）。Chief of Staff は、template の起動行の頭の `andon terminal arm` が、自分の端末のラベルが `role=chief-of-staff` のときだけ、親（端末の最初のプロセス）の pid で `<andon> terminal resume`（作業フォルダは kanban の root）を出す（決めたこと 6）。herdr-core が端末を戻すと `andon terminal resume` が起動し、ラベル `session` の id のセッションの記録があれば template `chief-of-staff-resume` の行で、無ければ新しい id をラベルに書いて template `chief-of-staff` の行で、再開の文（`[resume]` で始まる。新しい会話では template の本文と `andon open` の最初のメッセージの2行を前に付ける）を最後の引数に足して起動する（exec）。その前に合図を出し直し、起動の記録（§18）を足し、ラベル `resumed` を書く（決めたこと 7・8・10）。dispatcher は Chief of Staff の入力欄に打たない | dispatcher・`andon terminal arm`・`andon terminal resume` | herdr-core・`dispatcher.Ensure`（boot・フック） |
| 状態 | `hc events`（dispatcher）か `hc ls --json`（見回り）。`working`・`idle`・`done`・`blocked`・`error`・`finished` | hc | dispatcher |

## 9. フック

managed settings の `hooks`（boot が `package/settings.json` から生成）。フックは**dispatcher と command を呼ぶだけ**で、判断を持たない。例外は担当の Bash を断る `PreToolUse` の1本で、`pgrep -f`・`pkill -f` はコマンドの文字列だけを見て断る（kanban も dispatcher も読まない）。同じフックの書く道具（Edit・Write・MultiEdit・NotebookEdit）の分と、`pgrep -f`・`pkill -f` で断らなかった Bash の分は、判断を `andon issue edit-check` に渡すだけ。

| 誰の | イベント | 打つもの | 返すもの |
|---|---|---|---|
| Chief of Staff | `Stop` | `andon dispatcher drain`（端末のラベル `role=chief-of-staff`・`project=` から slug を引く） | 待ちがあれば `{"hookSpecificOutput": {"hookEventName": "Stop", "additionalContext": "<news>…</news>"}}`（続きのターンになる。`decision: block` と違い画面に「Stop hook error」が出ない。[ADR-0019](adr/0019-cos-input-box.md) 決めたこと 6）。無ければ何も返さない。前にフックで渡した `<news>` の turn の終わり（入力の `prompt_id`・`session_id` が合う）なら確かめ済みにし、端末のラベル `news.ack` が渡したときに控えた `turn` と同じなら `news.replied=<turn>` を書く（答えの文〈`last_assistant_message`〉は読まない。§6）。合わなければ渡した通知を1回だけ届け直す。控えの lock が取れなくても、渡した turn の終わりなら確かめ済みにする（次の `drain` が当てる。[dispatcher.md](dispatcher.md) §3）。最後の返事にオーナーへはふだんの言葉で言う語（用語集の表。写しは `internal/dispatcher/drain.go`）があれば、同じ `additionalContext` の `<news>` の前に `<owner-words>`（見つけた語と言い換え）を添えて言い直させる。コードの囲みの中は見ない。1つの turn（`session_id`・`prompt_id`）に1回だけで、`prompt_id` の無い入力では続きの turn で探さない。lock が取れなくても渡す（§0 の原則 1 の例外） |
| Chief of Staff | `Stop`（`asyncRewake: true`・`timeout: 7200`。上と並んで走る） | `andon dispatcher wait --timeout 7200`（待ち役。[dispatcher.md](dispatcher.md) §4） | 終了コードと stderr だけ（stdout は出さない）。届ける待ち（控えの `pending`）があり、端末の状態が `idle`・`done` で、控えの lock をほかに持たれていない（見回りの巡の間は待つ）なら、合図の1行（`andon: 通知が待っている。これは合図で、オーナーの依頼ではない。何も書かずにターンを終える（…）。`）で 2（Claude Code が入力欄を通らずに新しいターンを始め、その `Stop` の `drain` が `<news>` を渡す）。`timeout` の 9 割まで打つ機会が無く `idle`・`done` なら（lock を持たれたままでも）、張り直しの合図（`andon: 待ち役の張り直し。…`）で 2。ほかは 0: Chief of Staff の端末でない・後から起動した待ち役に替わった（`<slug>.json.wait`）・止められた・控えが読めない・起動したときに端末が読めない・張り直しの時刻を過ぎて `timeout` の 95% まで端末が読めない（それまでは読み直す）・働いている間に張り直しの時刻が来た。0 と 2 のほかでは終わらない。待ちと控えは読むだけ |
| Chief of Staff | `StopFailure`（`asyncRewake: true`・`timeout: 600`） | `andon dispatcher rewake`（プロバイダに切られたとき。[dispatcher.md](dispatcher.md) §2.4） | 終了コードと stderr だけ（StopFailure の出力は Claude Code が捨てる）。入力の `error` が `server_error`・`rate_limit` なら、続けて切られた 1〜4 回目はそれぞれ 1・2・4・8 分あとに合図の1行（`andon: プロバイダに切られて止まったターンを起動した。…`）で 2（入力欄を通らずに新しいターンが始まる）。5 回目は 0 とログ1行（`<slug>.json.rewake.log`）。回数は `<slug>.json.rewake`（Chief of Staff の `Stop` の `drain` が消す）。ほかは 0: ほかの `error`・Chief of Staff でない端末・待ったあと端末が `error` でない・回数が変わった（Stop で消えた・次の失敗が進めた）・端末か回数が読めない・回数を書けない。0 と 2 のほかでは終わらない |
| Chief of Staff | `SessionStart`（`timeout: 30`） | `andon terminal session`（入力をそのまま渡す） | 何も返さない（SessionStart の標準出力はコンテキストに入るので、フックは葉の出力を捨てる）。自分の端末のラベルが `role=chief-of-staff` なら、入力の `session_id`（UUID の形のときだけ）がラベル `session` と違えば、`hc label <端末> session=<id>` で書き直す（`/clear` で替わった id を、その場の再開が続けるように。[ADR-0082](adr/0082-resume-in-place-and-kept-herdr-core.md) 決めたこと 11）。ほかの端末では `hc label` を打たない。いつも 0 |
| Chief of Staff | `UserPromptSubmit` | `andon dispatcher drain --context`（中で `andon delegation show --json` を読む） | `{"hookSpecificOutput": {"hookEventName": "UserPromptSubmit", "additionalContext": "<news>…</news>\n<delegation project=\"<slug>\">…</delegation>"}}`（待ちが無ければ委譲だけ）。前にフックで渡した `<news>` の turn の終わりを見ていなければ（中断）、その通知を1回だけ届け直す |
| どの端末も | `PreToolUse`（`matcher: Bash`・`timeout: 10`） | `package/hooks/pre-tool-use`（この確かめは command を呼ばない。入力の `tool_input.command` だけを見る。ここで断らなかった呼び出しは、下の担当の行の `andon issue edit-check` に渡す） | コマンドの位置（行の頭・`;`・`&`・`|`・`(`・`$(`・`while`・`until` などのあと）に `pgrep`・`pkill` があり、`-f`（`-af`・`--full` も）が付けば `{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "<理由1行。PID はポートか PID ファイルから引く>"}}`。`-f` は command の行全体と照らすので、終わりを待つループやそのシェル自身にも当たり、待ちが終わらない。引数の文字列として含むだけ（`grep 'pgrep -f'`）・Bash でないツール・入力が読めない・`jq` か `andon` が無いときは何も出さずに通す。Codex には効かない（Codex には `package/codex.rules` が `<コマンド> -f` の頭の形だけを引く。[image.md](image.md) の「Codex の承認と sandbox」） |
| 担当 | `PreToolUse`（`matcher: Edit\|Write\|MultiEdit\|NotebookEdit` と `matcher: Bash`・`timeout: 10`） | `package/hooks/pre-tool-use` が入力を `andon issue edit-check` に渡す（端末のラベル `issue=` から id を引き、kanban の `worktree` を読む） | 裏で起動したサブエージェント（反論役など）の結果がまだ届いていない間に、課題の `worktree`（`~` は HOME に展開する。repo の無い課題は守る worktree が無いので通す）の中のファイル（入力の `tool_input.file_path`。NotebookEdit は `notebook_path`。相対パスは入力の `cwd` から解き、symlink を辿って比べる。行き先の無い symlink も行き先を辿る）へ書こうとしたら `{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "<id>: 裏で起動したサブエージェント <agentId> の結果がまだ届いていない。…"}}`（理由は1行。反論役は渡した差分と worktree を見ているので、待つ間の書き込みは反論を通らない。worker skill §4）。待ちに数えるのは下の `stop-check` と同じ読みの裏のサブエージェントだけ（トランスクリプトの起動のうち、終わりの知らせも TaskStop の結果も無く、起動から2時間までで、自分の端末が作られたあとに起動したもの）。裏の Bash と Monitor は数えない。結果が届いたあと・worktree の外（kanban の `library/` など）・担当の端末でない・Chief Engineer の課題（`profile: chief-engineer`。待つ間も worktree の `docs/` に文書を書く）・端末の作られた時刻やトランスクリプトや kanban が読めない・`hc get` が 3 秒で返らないときは何も出さずに通す（落ちたサブエージェントで断り続けない）。Bash の呼び出し（入力の `tool_input.command`）は、command の字面から worktree の中へ書く形を探し、見つけたときだけ同じに断る（理由に書き方を足す）。見る形は、出力のリダイレクトの先・その場で書き換える command（`sed -i`・`perl -i`・`tee`・`cp`・`mv`・`rm`・`touch`・`mkdir`・`gofmt -w`・`patch`・`find -delete` など）・git の書く sub-command（`add`・`commit`・`checkout`・`reset`・`stash` など）・`go generate` など・インラインのスクリプト（python・node・perl・ruby の `-c`・`-e`・heredoc）の書く呼び出し・スクリプトのファイルへ置く heredoc の本文で、`bash -c`・`eval`・`$(…)`・`sudo`・`env`・`timeout`・`xargs`・`find -exec`・`hc run --` が走らせる command も同じに読む。`cd`・`pushd`・`popd` は後ろの command の作業フォルダを変え、サブシェル（`( … )`）の中の `cd` は閉じたあとに戻す。`|` でつないだ前の command の heredoc と `echo`・`printf` の引数は、後ろの python・bash の標準入力として読む。`$HOME`・`$PWD`・`$OLDPWD`・`~` と、`for` と単独の代入で置いた変数は解き、ほかの変数を含むパスは、変数の前に置いたフォルダ（`docs/$x` の `docs`）で見る。同じ呼び出しの中で `ln -s` が作るリンクは辿る。字面で見るので、ファイルに置いたスクリプトを走らせるもの（`python3 x.py`・`make`・生成の command）は見ない。Codex には効かない（Codex の担当は反論の段を自分で通す）。レビュアーも同じ |
| 担当 | `Stop` | `andon issue stop-check`（端末のラベル `issue=` から id を引く） | kanban が `doing` で、前回の通過（無ければ `doing` に入った行）以後に `kanban report`／`review`／`ask` のどれも `log.jsonl` に無く、待ちでもなければ `{"decision": "block", "reason": "<id> は doing のまま、報告も問いも kanban に無い。…"}`。待ち（通す）は、自分の問いが開いたまま（その問いの最後の行が `open`）か、`report.json` に `review_request` があり、その `commit` を指すレビュアーの `findings.json` がまだ無いときと、担当が起動して終われば担当へ知らせる裏の仕事が動いているとき。裏の仕事は、Claude Code のトランスクリプト（入力の `transcript_path`）にある裏の Bash（`run_in_background`）・裏のサブエージェント・期限のある Monitor のうち、終わりの知らせ（`<task-notification>`。Monitor は `<status>` のあるもの）も TaskStop の結果も無いものと、親が自分の端末で、終われば親へ知らせる（`--no-notify` でない）生きている hc の端末のうち、status（プログラムが出す作業の状態）が無いか `working` のもの。Bash・サブエージェント・hc の端末は起動から2時間まで（dev サーバのように終わらない仕事も、2時間を過ぎれば止める）、Monitor は期限まで数え、期限の無い Monitor と自分の端末が作られる前に起動したものは数えない。自分の端末の作られた時刻が読めなければ、トランスクリプトの起動は数えない。裏の仕事で通すときは控えを書かない（終わって起きたあとは今までどおり報告か問いを求める）。答え（`answered`）・レビューが届いたあとは待ちではない。続けて止めるのは3回まで。控えが書けなければ通す。レビュアーも同じ。Chief Engineer の課題（`profile: chief-engineer`）は止めない（[ADR-0009](adr/0009-cos-default-entry.md) 決めたこと 10）。止めるか通すかの前に、dispatcher の端末を確かめる（中身がシェルなら起動し直す。Chief of Staff の留守の分。[dispatcher.md](dispatcher.md) §5 の P3b） |

- フックの実体は `package/hooks/pre-tool-use`・`session-start`・`stop`・`stop-wait`・`stop-failure`・`user-prompt-submit`（image では `/opt/andon/hooks/`）。どの端末でも同じフックが走り、役は command がラベルで見分ける（どちらでもなければ何も出さない）。

- 実測（2026-11-10。担当の端末の `andon issue stop-check` の block）: `Stop` の `decision: block` で始まる続きは、hc の `turn` を進めない（block の前と同じ値）。だから①で渡したときに控える `turn` と、続きで打つ `andon news ack` の値は同じになる（§6）。
- 要実測: Chief of Staff の `Stop` の `additionalContext` で続きの turn が始まり「Stop hook error」が出ないこと、その続きが hc の `turn` を進めるか（進むなら `andon news ack` の照らし方を合わせる）、`UserPromptSubmit` の `additionalContext` がコンテキストに入ること、Codex の同等物（最初のバージョンは Claude Code だけ）。
- 要実測（待ち役。ADR-0019 の受け入れ条件 3）: 7200 秒より長い `timeout` が置けるか・7200 秒まで待ち役が生きるか、`timeout` で切られた・止められた待ち役が画面に「hook error」を出さないか、オーナーが Esc で止めたあと・セッションを起動し直したあとの待ち役。
- フックが落ちたとき（command が無い・kanban が見つからない）は**通す**（止めない。dispatcher のログに1行）。フックは守りの1枚で、唯一の守りではない（`andon issue submit` と dispatcher の照合が残る）。

## 10. 互換とバージョン

- `schema/*.schema.json` の `$id` にバージョン（`https://andon.example.com/schema/<名前>/<バージョン>`。例 `https://andon.example.com/schema/report/2`。URL は識別子で、取りに行かない）。`tests/schema.sh` が `$id` の形・draft 2020-12・`description` と識別子が英語であることも確かめる。読み手は `$id` ではなく**キーの有無**で振る舞う（原則4）。
- キーを足す: バージョンを上げない。`docs/contract.md` と `tests/schema.sh` の例を足す。
- キーを消す・意味を変える: バージョンを上げ、古いバージョンを読む側を1 バージョンだけ残す（セルの `FROM` のバージョンアップが追いつくまで）。
- ledger-format の `version` が上がったら、Andon の command は kanban の CLI の言うとおりに止まる（ledger-format の規則）。
- **バージョン 2（`notification`・`report`・`question`・`gate`・`project`。[ADR-0008](adr/0008-issue-naming.md)）**: kanban のカードの名前を task から issue に改めた。`task` → `issue`・`reviewer_task` → `reviewer_issue`・`tasks[]` → `issues[]`（`impact`）・`review.task` → `review.issue`・`next[].to` と問いの `from` の値 `task` → `issue`・`triage_max_tasks` → `triage_max_issues`。`task-keys` は `issue-keys`（`/1`。中のキーは同じ）に改名。このバージョンアップだけは古いバージョンを読む側を残さない（ADR-0008 決めたこと 7。既存の kanban と `project.json` は手で移す）。ラベル `task=` も `issue=` に改め、`task=` は読まない。
- **`waiting` のバージョン 1 のまま、`slots.waiting_full` を消した（[ADR-0065](adr/0065-owner-waits-never-stop-launch.md)）**: オーナー待ちの数で起動を止めなくなったので、キーごと消し、`slots.free` の式も変えた（§25）。この 1 回だけはバージョンを上げない（ADR-0065 決めたこと 5。上げるとオーナーのペインが置き直すまで一覧を描かない）。古い読み手は無いキーを偽として読む。上げる前に集めて送り終えていないダイジェストの入力（§26）は組めないので、集め直して送り直す（§28）。

## 11. プロジェクトの事実と委譲（`project.json`）

プロジェクトについて機械が読む事実（[ADR-0004](adr/0004-project-layout.md) 決めたこと 1）。**置き場はセルの repo の `projects/<slug>/project.json`**（kanban の外。書き手がオーナーだけだから）。委譲（オーナーが Chief of Staff・dispatcher・担当に何をどこまで任せたか。design.md §1.10）はその `delegation` に入る。オーナーが見る一覧は `andon delegation show`。

```json
{"version": 1,
 "project": {"title": "Sample site", "prefix": "S"},
 "repos": ["github.com/example/sample-site"],
 "references": ["github.com/example/design-notes", "https://example.com/style-guide"],
 "delegation": {"version": 1, "project": "sample-site", "preset": "hobby",
   "grants": [
     {"id": "d1", "scope": "publish", "value": "public",
      "by": "owner", "at": "2026-11-05", "until": null,
      "evidence": "2026-11-05 の対話「サイトは勝手に出してよい」（github.com/example/sample-site の docs/decisions.md #12）",
      "revoked": null},
     {"id": "d2", "scope": "deploy", "value": "none",
      "by": "owner", "at": "2026-11-05", "until": "2026-12-31",
      "evidence": "移行中はデプロイをオーナーが見る",
      "revoked": {"at": "2026-11-20", "by": "owner", "reason": "移行が済んだ"}}]},
 "chief_of_staff": {"parallel": 2, "review_when": ["外向きの面", "新しい module", "約500行を超える差分"], "reviewers": ["codex-review", "agy-review"], "triage_max_issues": 3, "retro_every": 25, "idle_minutes": 15, "remote_control": false},
 "digest": {"destinations": [{"kind": "slack", "channel": "C0123456789"}]},
 "otel": {"enabled": true, "days": 30, "max_gb": 10},
 "tray": {"upload": "https://tray-up.example.com"},
 "pr_artifacts": true,
 "signals": [
   {"source": "github-ci", "repo": "github.com/example/sample-site", "weight": "now"},
   {"source": "github-issues", "repo": "github.com/example/sample-site", "weight": "later", "every": 30, "filter": "label:bug", "write_back": true},
   {"source": "sentry", "weight": "later", "org": "example", "project": "sample-site"}]}
```

| キー | 要るか | 意味 |
|---|---|---|
| `version` | 必須 | この形式のバージョン（整数の `1`） |
| `project` | 必須 | `{title, prefix}`（2つとも必須）。`title` はオーナーに見せる名前、`prefix` は課題の id の接頭字（英大文字で始まる英大文字・数字） |
| `repos` | 必須 | このプロジェクトが**書いてよい** repo（`<host>/<owner>/<repo>`。重ならない〈command が確かめる〉）。`andon issue start` は課題の `repo` がここに無ければ起動しない。kanban の `config.yaml` の `repos` はこの部分集合。空なら repo を持たない |
| `references` | 任意 | 読むだけの repo（`<host>/<owner>/<repo>`）か `https` の URL。書かない |
| `delegation` | 任意 | 委譲（下の表。移す前の `delegation.json` と同じ形）。無ければ無委譲（全部オーナー） |
| `chief_of_staff` | 任意 | Chief of Staff が読む設定値。`parallel`（並行の上限。1 以上。既定 2）・`review_when`（独立レビューを入れる条件。1行1条件。command は読まない）・`reviewers`（独立レビューのレビュアーのプロファイルの並び。先頭が既定で、後ろは使用量の上限で止まったときの付け替え先。値は `codex-review` と `agy-review` で、`claude-review` は書かない〈Claude はどのセルにもあるので、書かなくても候補に入る〉。空の並び・知らない名前・`claude-review`・同じ名前の重なりは、読む口〈`delegate.ParseProject`〉が断る。schema は重なりを除く 3 つを断る。無ければ `["codex-review"]`。読むのは `andon issue create`・`start`・`resume`・`review-request`・`show`・`andon triage apply`・dispatcher〈§2 の「レビュアーを選ぶ規則」〉。`project.json` が読めない〈無い・壊れている・オーナーの commit でない〉ときは `["codex-review"]` として読み、理由を 1 行出す。前のバージョンの andon はこのキーがあるだけで `project.json` を読めないので、セルを戻すときはキーごと消して commit する。[ADR-0070](adr/0070-reviewer-harness-per-cell.md) 決めたこと 6・19）・`triage_max_issues`（1回のトリアージで起動する課題の上限。1 以上。既定 3。`andon triage apply` も読む。`--max-issues` を渡せばその回だけそれが先。`project.json` が信じられない・形が違うときは上限を決めずに止まる。dispatcher が空きのトリアージを撃つ線〈仕分けていない項目 50 件〉は、1 回のトリアージが増やす項目〈自身の報告の Remember と、起動した直す課題の報告〉の合計を超える数として決めてある〈[ADR-0071](adr/0071-triage-skips-self-made-lines.md) 決めたこと 10〉。この値を大きくしたセルでは、その合計が 50 を超えないかをオーナーが見る。[ADR-0047](adr/0047-idle-slots-run-upkeep.md) 決めたこと 7）・`retro_every`（前の振り返りが集めたあとに片付いた担当の課題がこの件数に達したら、dispatcher がルーチン `retro` を撃つ。1 以上。既定 25。読むのは dispatcher。数え方は [dispatcher.md](dispatcher.md) §2.1.1 の 3a。`project.json` が信じられない・形が違うときは既定で数え、ログに 1 行）・`idle_minutes`（dispatcher が並行の枠の空きを見る間〈分〉。0 以上。既定 15。0 は空きを見ない。2 回続けて枠が空いていれば、dispatcher がトリアージと振り返りのルーチンを線の上で、ルーチンのファイルに `idle_hours` を書いたルーチンを時間の上で撃ち、通知 `idle` を積む。読むのは dispatcher。見方と線は [dispatcher.md](dispatcher.md) §2.13。`project.json` が信じられない・形が違うときは既定で見て、ログに 1 行）・`remote_control`（真偽値。`true` なら、このプロジェクトの Chief of Staff を Claude Code の Remote Control につないで起動し、再開のあともつなぐ。無いか `false` ならつながない。書いてあることが、会話の記録が Anthropic の側に保存されることと、オーナーのスマホへ通知を送ることへのオーナーの go になる〈委譲の `publish` の値では決まらない〉。読むのは `andon terminal remote` で、Chief of Staff の template の `command` と `resume` の行が打つ。離れた側に出る名前は `<セルの名前>-<slug>-cos` で、小文字・数字・`-`・`_` のほかの字は小文字か `-` に直す。`project.json` が読めない〈無い・壊れている・オーナーの commit でない〉ときはつながず、標準エラーに理由を 1 行出して起動は続ける。[ADR-0095](adr/0095-remote-control-for-cos.md) 決めたこと 5〜8） |
| `signals` | 任意 | 外の信号の出所（下の表。[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 11）。無い・空なら何も取りに行かない |
| `digest` | 任意 | ダイジェストをセルの外へ送る先（下の表。[ADR-0044](adr/0044-owner-digest.md) 決めたこと 12）。無い・空なら、どこへも送らず `files/` にだけ出す |
| `tray` | 任意 | このプロジェクトの報告を Cloudflare の tray にも送る（[ADR-0064](adr/0064-tray.md) 決めたこと 5・14）。`upload`（必須）はアップロードの口のオリジンで、`https://` とホスト名だけを書く（パス・番号・利用者は書かない。英小文字・数字・`-` を `.` で区切ったもの。末尾の `/` は書いてもよい）。無ければローカルの tray にだけ送る。書いてあることが、毎回 Cloudflare へ送ることへのオーナーの go になる（委譲の `publish` の値では決まらない）。読むのは `andon file publish`・`andon digest send`・`andon tray status` で、読み方の 1・2 のとおり HEAD のものだけを読む。信じられない・形が違う・読めないときは Cloudflare へは送らず、ローカルの tray にだけ送って1行出す。API キーは書かない（`andon tray auth` がセルの中で聞いて `~/.config/andon/tray/cloudflare.token`〈mode 600。compose の volume `tray`〉に置く） |
| `pr_artifacts` | 任意 | このプロジェクトの PR に Artifact（PR の Artifacts タブの文書）を書くか（[ADR-0085](adr/0085-pr-artifacts.md) 決めたこと 3）。真偽値。`false` なら書かない。無いか `true` なら、PR の本文と同じに書き、委譲の `publish` の値を見ない。`project.json` が読めない（無い・信じられない・形が違う）ときは書かない。書くのはオーナーだけ。gate は読まない |
| `otel` | 任意 | ハーネスのトレースとログ（§30。[ADR-0060](adr/0060-otel-trace.md) 決めたこと 11）。`enabled`（真偽値。`false` なら役の起動が受け口へ送らない。既定 `true`）・`days`（最後に書いてからこの日数を過ぎた生の記録を消す。1 以上 3650 以下。既定 30）・`max_gb`（プロジェクトの生の記録の合計の上限〈GB〉。超えたら古いものから消す。1 以上 1048576 以下。既定 10）。上限は command が確かめる。読むのは `andon otel env`（送るか）と dispatcher の片付け（寿命と上限）。`project.json` が無い・信じられない・形が違うとき、`andon otel env` は送らない側に倒し、片付けは既定の 30 日と 10 GB で回す（ログに 1 行）。`enabled: false` でも片付けは回る |

`digest.destinations[]` の1件（読むのは `andon digest send` と `andon digest check`。§28。kind ごとに1件）:

| キー | 要るか | 意味 |
|---|---|---|
| `kind` | 必須 | 送り先の道具。`slack` だけ |
| `channel` | 必須 | チャンネルの ID（`C` か `G` で始まる英大文字と数字）。名前（`#…`）と利用者の ID は書けない |

- オーナーが送り先を書いたことが、毎回の送信への go になる。委譲の `publish` の値では決まらない。読むのは下の読み方の 1・2 のとおり HEAD のものだけで、信じられなければどこへも送らない。
- トークンは書かない。`andon digest auth slack` がセルの中で聞いて `~/.config/andon/digest/slack.token`（mode 600。compose の volume `digest`）に置く（[operate.md](operate.md) §8）。
- **`digest` を書くのは、セルのパッケージを `digest` を知るバージョンに上げてから**（`signals` と同じ。古いバージョンの `andon` は `project.json` ごと読めず、無委譲・書いてよい repo 無しに倒れる）。パッケージを古いバージョンに戻すときは、先に `digest` を消す。

`signals[]` の1件（読むのは `andon signal collect`。§15）:

| キー | 要るか | 意味 |
|---|---|---|
| `source` | 必須 | `github-ci`（案件 repo の main の CI の失敗）/ `github-issues`（open の issue）/ `sentry` / `linear` / `cloudflare`（Workers の Issues） |
| `repo` | 任意 | 出所の repo（`<host>/<owner>/<repo>`）。`repos` か `references` の中のものに限る（command が照合する。schema では見ない）。GitHub の出所で無ければ `repos` の全部を読む |
| `weight` | 必須 | `now`（通知 `signal` ですぐ Chief of Staff へ。§6）/ `later`（記録だけ。トリアージが拾う） |
| `every` | 任意 | 読む間隔（分。整数。1 以上）。既定 10 |
| `filter` | 任意 | 出所の検索の語をそのまま（`github-issues` なら GitHub の検索の語。例 `label:bug`。`gh issue list --search` に手を加えず渡す）。空にしない。無ければ open の issue 全部（[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 9） |
| `write_back` | 任意 | `andon issue finish` がこの出所のトラッカー（課題の `links` の URL）に1コメント書くか。既定 `false`（書くのはオーナーだけなので、`true` が委譲の印）。下の「書き戻し」 |
| `org`・`project` | 任意 | GitHub 以外の出所の中の場所（Sentry の organization と project など）。空にしない |

- **書き戻し**（`write_back: true`。[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 15・19）: `andon issue finish` が課題を done にしたあと、課題の `links` のうち、`write_back: true` の `github-issues` の出所の repo（`repo` が無ければ `repos` の全部）の issue の URL（`https://github.com/<owner>/<repo>/issues/<n>`）ごとに、`gh issue comment` で1コメント書く。本文は外の人が読む文で、**課題番号を書かない**（kanban を持たない人には辿れない。[ADR-0026](adr/0026-pr-rules-for-outside-readers.md) 決めたこと 9）。3 つの場合で次のとおり（PR の URL は `report.json` の `pr`）: PR が MERGED なら「この Issue に対応する変更がマージされた。」と `PR: <URL>` の行、CLOSED なら「この Issue に対応する変更は、マージされずに閉じられた。」と `PR: <URL>` の行、`pr` が無ければ「この Issue に対応する作業は、変更（PR）を作らずに終えた。」。**状態は変えない**（打つのは `gh issue comment` だけ）。`done` の課題には finish を打てないので、1つの課題で1回。PR の状態が読めない・MERGED でも CLOSED でもない（OPEN のままやめた課題など）・書けないときは書かずに1行出し、finish は戻さない（手で書く）。レビュアーの課題では書かない。今書けるのは GitHub の issue だけで、Linear は読む command と一緒に足す（決めたこと 3）。
- **`tray` を書くのは、セルのパッケージを `tray` を知るバージョンに上げてから**（`otel` と同じ。古いバージョンの `andon` は知らないキーとして弾き、`project.json` を読めないものとして無委譲・書いてよい repo 無しに倒れる）。パッケージを古いバージョンに戻すときは、先に `tray` を消す。手順は [operate.md](operate.md) §8 の Cloudflare の tray。
- **`pr_artifacts` を書くのは、セルのパッケージを `pr_artifacts` を知るバージョンに上げてから**（`tray` と同じ。古いバージョンの `andon` は知らないキーとして弾き、`project.json` を読めないものとして無委譲・書いてよい repo 無しに倒れる）。パッケージを古いバージョンに戻すときは、先に `pr_artifacts` を消す。
- **`chief_of_staff.remote_control` を書くのは、セルのパッケージを `remote_control` を知るバージョンに上げてから**（`tray` と同じ。古いバージョンの `andon` は知らないキーとして弾き、`project.json` を読めないものとして無委譲・書いてよい repo 無しに倒れる）。パッケージを古いバージョンに戻すときは、先に `remote_control` を消す。手順は [operate.md](operate.md) §9 の「離れた所から Chief of Staff と話す」。
- **`otel` を書くのは、セルのパッケージを `otel` を知るバージョンに上げてから**（`signals` と同じ。古いバージョンの `andon` は知らないキーとして弾き、`project.json` を読めないものとして無委譲・書いてよい repo 無しに倒れる）。パッケージを古いバージョンに戻すときは、先に `otel` を消す。
- **`signals` を書くのは、セルの image を `signals` を知るバージョンに上げてから**。古いバージョンの `andon` は知らないキーとして弾き（schema の `additionalProperties: false` と command の `DisallowUnknownFields`）、`project.json` を読めないものとして**無委譲・書いてよい repo 無し**に倒れる（担当を一切起動できず、`andon delegation` も打てない）。原則4（知らないキーは無視）と `project.json` の扱い（原則6・読み方の 2）は食い違っていて、`signals` もそれを引き継ぐ（直すのは別の決定）。

`delegation` の中:

| キー | 要るか | 意味 |
|---|---|---|
| `version` | 必須 | 委譲の形式のバージョン（整数の `1`） |
| `project` | 必須 | プロジェクトの slug（置き場と一致しなければ無委譲） |
| `preset` | 任意 | 既定の型 `hobby` / `work` / `andon`（design.md §1.10 の表）。無ければ `work` |
| `grants[]` | 任意 | 型からの足し引き。後の行が前の行を上書きする（同じ `scope` の有効な grant のうち、`at` が最新のもの） |
| `grants[].id` | 必須 | `d1` … 一意（一意かは command が確かめる） |
| `grants[].scope` | 必須 | `merge` / `deploy` / `publish` / `irreversible` / `external-requests` / `profile` / `package-update` / `line-change` |
| `grants[].value` | 必須 | `scope` ごとの値（design.md §1.10 の表）。`merge`＝`none`/`A`/`B`/`C`、`deploy`＝`none`/`preview`/`production`、`publish`＝`none`/`internal`/`public`、`irreversible`＝`delete-branch`/`force-push`/`rewrite-history` の配列（`delete-remote` は書けない）、`external-requests`・`profile`・`package-update`＝真偽値、`line-change`＝`none`/`project`/`plant` |
| `grants[].by` | 必須 | 付与したオーナー。文字列の `owner` だけ（実際のオーナーはセルの `andon.toml` の `owner`。照合は commit の author で） |
| `grants[].at` | 必須 | 付与した日（`YYYY-MM-DD`。暦にある日。`2026-02-30` やうるう年でない年の `02-29` は通らない） |
| `grants[].until` | 任意 | 期限（`YYYY-MM-DD`）。過ぎていれば無いものと同じ。`null` は無期限 |
| `grants[].evidence` | 必須 | 根拠。オーナーの発言の記録へのパスか引用（写さず指す） |
| `grants[].revoked` | 任意 | 取り消し `{at, by, reason}`（3つとも必須。`null` は取り消していない）。あれば無いものと同じ（行は消さない。履歴のため） |
| `grants[].issues` | 任意 | 名指しした課題の id の配列（1件以上。重なりなし〈command が確かめる〉）。書けるのは `scope` が `merge` で値が `A`・`B`・`C` の grant だけ。名指しの grant はプロジェクト全体の値に重ねず、名指しした課題の判定にだけ効く（読み方の 4・5）。名指しする課題は、書くときにそのプロジェクトの kanban にあり `done` でないもの（command が確かめる）。[ADR-0041](adr/0041-delegation-cap-out-of-command.md) 決めたこと 6 |

**読み方**（読む側は全部この順）:

1. セルの repo の **HEAD** の `projects/<slug>/project.json` を読む（worktree・作業側の写し・未 commit の変更は読まない）。
2. そのファイルを最後に変えた commit の author が `andon.toml` の `owner` と一致しなければ、**無委譲**（全部オーナー）・**書いてよい repo 無し**として読む。無い・JSON でない・schema を通らない・`delegation.project` が違う・`version` を知らない、も同じ（原則2）。`delegation` が無ければ無委譲。
3. **移す前の `projects/<slug>/delegation.json`・`delegation.md` は読まない**。`project.json` が無く `delegation.json` だけがあるセルは、移すまで無委譲・repo 無し（安全側。`andon delegation show` の理由にそう出る）。移すのは kanban の改名の課題（ADR-0004 決めたこと 5 の 4）。
4. `delegation.preset` の値に、有効な `grants[]`（`revoked` が無く `until` が過ぎていない）を `at` の順に重ねる。`issues` のある grant（名指し）は重ねない。これがプロジェクト全体の値（`andon delegation show` の実効の値）になる。
5. 読み手ごとに見るもの: gate とマージの直前の読み直し＝課題ごとの `merge`（プロジェクト全体の `merge` と、その課題を名指しした有効な grant の値のうち、いちばん広いもの。名指しは広げる向きにだけ効き、狭めるのは課題の `merge: person` か `revoke`。担当が `risk.one_way: true` を申告した課題では名指しを読まない。委譲の `merge` を読むのはこの2か所だけ）。dispatcher と `andon issue …`＝`deploy`・`publish`・`irreversible`（打つ前。範囲外なら止まって理由1行）。`andon issue start`＝`repos`（課題の `repo` が無ければ起動しない）。`andon digest send`・`check`＝`digest`（委譲は読まない）。Chief of Staff＝委譲の全部（起動するたび。`UserPromptSubmit` のフック経由。範囲外の判断は §5 の問い）と `chief_of_staff`。
6. command は、プロジェクトの slug を見て `preset` と grant の値を決めない。slug が `andon` のプロジェクトも、ほかのプロジェクトと同じ型と値を書ける（[ADR-0041](adr/0041-delegation-cap-out-of-command.md) 決めたこと 2。型 `andon` は、どのプロジェクトも選べる型の 1 つ）。`irreversible` に `delete-remote` は型でも grant でも入れられない。

**書き方**: `project.json` はオーナーが書いて commit する（`andon delegation` は無い `project.json` を作らない）。委譲はオーナーがセルの repo で `andon delegation grant <scope> <value> --evidence <path|text> [--until <date>]`・`grant merge <A|B|C> --issues <id,…> --evidence <path|text> [--until <date>]`（名指し。`narrow` は `--issues` を取らない。id は `A-5` も `A-0005` に揃えて書く）・`narrow`・`revoke <id> --reason <text>`・`show [--json]` を打つ。`show` は名指しの grant を、名指しした課題と一緒に並べる（`--json` の `grants[]` に `issues`）。command はセルの repo の **HEAD** の `project.json`（最後の commit の author が owner のもの）から組み立て、`delegation` だけを変え（ほかのキーは HEAD のまま。形は2字下げに揃う）、全体を検証して書き、`project.json` を commit する（message に `scope`・`value`・`evidence`）。commit の author と committer は端末の git の user ではなく `andon.toml` の owner（名前は HEAD の `project.json` を最後に変えた owner の commit のもの）にする。owner が `andon.toml` に無ければ commit せずに止まる。`project.json` に commit していない変更があるか、HEAD を最後に変えたのが owner でなければ打たない（ほかの書き手の変更をオーナーの commit に混ぜて信じられる形にしない）。Chief of Staff・担当・dispatcher の端末では打てない（managed deny ＋ 端末のラベルに `role=` か `issue=` があれば拒む）。

**依頼書の Settings との関係**: `issue.yaml` の `merge: auto` は委譲の `merge` の範囲の中でだけ効く（§2）。委譲の外なら、gate は approve でも `needs_human`（§7 の `delegation`）。名指しの委譲を効かせるには、Chief of Staff が名指しされた課題の `merge` を `auto` に書く。書くのは担当が `andon issue submit` を打つ前（gate が回る前。§7）。

- **`issues` を書くのは、セルのパッケージを `issues` を知るバージョンに上げてから**（`signals` と同じ。古いバージョンの `andon` と `kanban` は知らないキーとして弾き、`project.json` を読めないものとして無委譲・書いてよい repo 無しに倒れる）。書くのは新しいバージョンの command なので、手順どおりなら起きない。パッケージを古いバージョンに戻すときは、先に名指しの grant を行ごと消す（[operate.md](operate.md) のパッケージを戻す手順）。

名指しの grant のある委譲の例（型 `work` のプロジェクトで、課題 2 つにだけ `merge C` を任せる）:

```json
{"version": 1,
 "project": {"title": "Sample site", "prefix": "S"},
 "repos": ["github.com/example/sample-site"],
 "delegation": {"version": 1, "project": "sample-site", "preset": "work",
   "grants": [
     {"id": "d1", "scope": "merge", "value": "C", "issues": ["S-0012", "S-0013"],
      "by": "owner", "at": "2026-11-21", "until": null,
      "evidence": "2026-11-21 の対話「語を置き換える 2 つの課題は自動でマージしてよい」",
      "revoked": null}]}}
```

## 12. 候補の一覧（`candidates.json`）

担当の課題の `library/candidates.json`。調べて見つけた、直すかもしれないが決めていないもの（候補）の一覧。調べる課題（`deliverable: candidates`。§2）の成果で、直す課題が範囲の問い（§5 の `kind: scope`）で止まるときにも同じ形で書く。担当は手で書かず、`andon issue candidates <id> <json|->` で書く（打てるのはその課題の担当の端末〈`issue.yaml` の `agent` ＝ `HC_TERMINAL_ID`〉だけ。command が形を確かめ、repo があれば `commit` に `HEAD` を入れる。入力に `commit` は書かない。形が違えば書かずに終了コード 1 と理由1行で、前の一覧はそのまま）。書き直すたびに全体を書く（`report.json` と同じ）。答えが出て直したあとも消さない（`finish` でも残る）。

```json
{"commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08",
 "candidates": [
   {"id": "c1", "text": "docs/design.md:42 「依頼所」→「依頼書」", "file": "docs/design.md", "line": 42, "in_scope": true},
   {"id": "c2", "text": "docs/operate.md:17 「起動する」が2回", "file": "docs/operate.md", "line": 17, "in_scope": false},
   {"id": "c3", "text": "README の英語の段に古い command 名。直し方は語の置換だけでなく段の書き直し", "file": "README.md", "line": 30, "in_scope": false}]}
```

repo の無い課題（`commit` を書かない）で、候補が無かったとき:

```json
{"candidates": []}
```

| キー | 要るか | 意味 |
|---|---|---|
| `commit` | repo のある課題では必須（schema では任意。確かめるのは `andon issue candidates`・`andon issue submit`）。repo の無い課題では書かない | 見た commit（書いた時点の `HEAD`。40桁・小文字）。古くなった候補を見分ける |
| `candidates[]` | 必須（空でもよい） | 1件＝直すかもしれないもの1つ |
| `candidates[].id` | 必須 | `c1`・`c2` …（`c` と 1 以上の数）。一覧の中で一意。問いの選択肢・答え・依頼書から指す名前 |
| `candidates[].text` | 必須。1行 | 何が・どこに・どう直すか（直し方を含む）。オーナーと Chief of Staff が読む |
| `candidates[].file`・`line` | 任意 | 場所を指せるとき。形は `findings.json`（§3）と同じ（repo からの相対パス・1 以上の整数） |
| `candidates[].in_scope` | 必須。真偽値 | 依頼書の範囲（やること・完了条件）の中か。直す課題では、中なら直し、外なら残す・問うの振り分けの元。調べる課題では「問いの答えに当たるか」 |

- 書き手は担当（調べる課題・止まる直す課題）。読み手: Chief of Staff（切る・範囲の問いに答える）・オーナー（ボードと報告から）・トリアージ（将来）・振り返り（候補の数・`in_scope` の比）。gate も dispatcher も判定に使わない。形を固定するのは、問いの `facts` と依頼書の `links` が同じ形で指せるように。
- `id` の一意は、schema では検査器の拡張のキーワード `uniqueKeys`（`internal/contract` の検査器が確かめる。標準の JSON Schema に無い）で書く。ほかの検査器はこれを飛ばすので、`andon issue candidates` も確かめる。
- 人が読む分は報告の `## Report` に同じ一覧を表で写す（1行1候補。`id`・場所・何・範囲の中か）。
- 候補が多い（目安 10 を超える）とき、調べる課題は全部書き、直す課題は「数と種類」を問いに書いて候補は代表だけ。
- レビュアーの `findings.json`（§3。直す前提の指摘で、gate が数える）とは別の約束。混ぜない。

## 13. 流れの数え（`andon metrics show --json` の出力）

`andon metrics show [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--json]` が、1つの kanban の期間の流れ・効率・対抗の指標を数えて出す（[決定](decisions/2026-11-09-measure-flow-metrics.md)）。**読むだけで、何も書かない・保存しない**。この節はその `--json` の形で、置き場は無い（標準出力だけ）。人向けの表（`--json` 無し）は先頭が「価値: 仮説を確かめた数 …」の1行で、価値 → 流れ → 効率の順に並び（[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 18。[決定](decisions/2026-11-10-measure-value-line.md)）、自動マージ率の行に対抗の指標を並べる。表は人が読むもので、機械は読まない。

読むもの: `log.jsonl`（`at`・`by`・`id`・`change.status`。問いの行の `status` は問いの状態なので課題の状態に数えない。`later` の照合には `change.later` と `config.chief_of_staff` の行も）・`issue.yaml`（`created`・`after`・`links`・`profile`・`parent`・`session`・`worktree`・`who`・`estimate`・`status`・`later`）・`config.yaml`（`chief_of_staff`。`estimate` と `later` の履歴の照合）・`questions.yaml`（`asked`・`answered`・`decidedBy`）・`report.json`（`pr`・`observation.result`・`estimate.size`）・gate の記録（`at`・`pr`・`tier`・`decision`・`merged`）・`corrections.json`（要素の数）と、kanban の PR がある repo ごとの `gh pr list --state merged`（最初は `--limit 1000`。返った件数が上限に届いたら上限を倍にして読み直す。`number`・`url`・`title`・`body`・`mergedAt`）と、dispatcher の控え（`<slug>.json` の `gone`。端末が Gone だと見た時刻 `at` と、セルごと止まった死なら、止まる前に生きていた最後の時刻 `from`）・記録だけの通知（§6 の `<slug>.recorded.jsonl`。`at`・`kind`）・届けた通知の記録（§17 の `<slug>.delivered.jsonl`。`at`・`acked`・`news[].kind`）と、担当とレビュアーのセッションの記録（Claude Code の `<CLAUDE_CONFIG_DIR か ~/.claude>/projects/*/<session>.jsonl` とその `<session>/subagents/*.jsonl` の `requestId`・`message.usage`、Codex の `<CODEX_HOME か ~/.codex>/sessions/**/rollout-*.jsonl` の先頭行の `cwd` と `token_count` の `total_token_usage`。読むだけで書き換えない）と、片付いた課題の `outcome.json`（`breakdown`。§19）と、ハーネスの Chief of Staff の役ごとの生の記録（§30 の `roles/chief-of-staff/<日付>.traces.jsonl`。読むだけ）と、担当の課題の `brief.md`・`report.json` の `gaps[]` と、セルの wiki の置き場（`<ANDON_WORKSPACE か /workspace>/wiki/` の `entities/`・`topics/` の下の `.md` の名前だけ。知識の節）。期間は UTC の日付で両端を含む（既定は今日までの7日）。人向けの表は効率のあとに見込みの節（収まった割合の1行と課題ごとの1行。見込みが無ければ「見込み無し」。[ADR-0014](adr/0014-issue-estimate.md) 決めたこと 9）、その後にトークンの節（課題ごとの1行。記録が無ければ「記録なし」）を置く（[決定](decisions/2026-11-12-measure-tokens.md)）。その後に内訳の節（片付いた課題と内訳の無い数の1行、担当の待ちの1行、役ごとの1行、Chief of Staff の1行、時間を使ったツールの行）と、プロファイルごとの節（プロファイルごとの1行）を置く（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 16）。その後に知識の節（依頼書に載せた課題の1行、読んだ課題の1行、読まれた数の多いページの行、1 回も読まれなかったページの行、申告の1行と先ごとの行）を置く（[ADR-0061](adr/0061-knowledge-factory.md) 決めたこと 17）。最後の節は通知で、kind ごとの数の行のあと、末尾に「記録だけへ移す候補」の1行を出す（[決定](decisions/2026-11-12-measure-news-pass-through.md)）。

```json
{"project": "sample-site", "since": "2026-11-01", "until": "2026-11-04", "days": 4,
 "value": {"observed": {"count": 3, "hit": 1, "miss": 1, "unknown": 1},
   "days_to_observe": {"count": 2, "days": 3.75}, "no_hypothesis": 1},
 "flow": {"lead_time": {"count": 2, "hours": 9},
   "wait": {"todo": {"count": 3, "hours": 1.33}, "queued": {"count": 0, "hours": null},
            "doing": {"count": 3, "hours": 19}, "review": {"count": 2, "hours": 10.5}},
   "question_open": {"count": 1, "hours": 2},
   "closed": {"count": 2, "per_day": 0.5}, "wip_end": 1},
 "efficiency": {"merged_prs": 2, "human_touches": {"total": 3, "per_pr": 1.5, "merge": 1, "decision": 1, "task": 1},
   "answers": {"owner": 1, "chief_of_staff": 1, "machine": 1, "unmarked": 0},
   "auto_merge": {"count": 1, "rate": 0.5},
   "gate": {"records": 3, "fix": 1, "needs_human": 1, "rate": 0.67}},
 "counter": {"reverted": 1, "follow_ups": 1,
   "reopened": {"corrections": "recorded", "by_tier": {"A": 1, "B": 1, "C": 0, "none": 0}},
   "corrected": {"corrections": "recorded", "by_tier": {"A": 0, "B": 1, "C": 0, "none": 0}}},
 "news": {"threshold": 0.8,
   "kinds": [{"kind": "merged", "delivered": 0, "acked": 0, "rate": null, "recorded": 3},
             {"kind": "ready", "delivered": 2, "acked": 1, "rate": 0.5, "recorded": 0},
             {"kind": "report", "delivered": 5, "acked": 4, "rate": 0.8, "recorded": 0}],
   "candidates": ["report"]},
 "prs": [
   {"issue": "S-0001", "pr": "https://github.com/example/sample-site/pull/1", "merged_at": "2026-11-01T06:00:00Z",
    "tier": "A", "auto": true, "human_touches": 1, "lead_time_hours": 6, "reverted": true, "corrections": false},
   {"issue": "S-0002", "pr": "https://github.com/example/sample-site/pull/2", "merged_at": "2026-11-02T12:00:00Z",
    "tier": "B", "auto": false, "human_touches": 1, "lead_time_hours": 12, "reverted": false, "corrections": true}],
 "estimate": {"count": 1, "within": 1, "rate": 1, "none": 1},
 "issues": [
   {"issue": "S-0001", "estimate_minutes": 60, "agent_estimate_minutes": 90, "worked_minutes": 57, "ratio": 0.95},
   {"issue": "S-0002", "estimate_minutes": null, "agent_estimate_minutes": null, "worked_minutes": 240, "ratio": null}],
 "tokens": [
   {"issue": "S-0001", "source": "claude", "usage": {"input": 120, "output": 30500, "cache_read": 9500000, "cache_write": 120000}},
   {"issue": "S-0001-r1", "source": "codex", "usage": {"input": 83000, "output": 18000, "cache_read": 670000, "cache_write": 0}},
   {"issue": "S-0003", "source": "claude", "usage": null}],
 "breakdown": {"issues": 3, "none": 1,
   "waits": {"issues": 1, "question_ms": 0, "review_ms": 540000, "ci_ms": 300000, "gone_ms": 0},
   "roles": [
     {"role": "worker", "issues": 1, "token_issues": 1, "tokens": {"input": 1180, "output": 34600, "cache_read": 2390000, "cache_write": 179000}, "cache_read_rate": 0.93, "errors": {"llm": 2, "tool": 5}},
     {"role": "reviewer", "issues": 1, "token_issues": 1, "tokens": {"input": 83000, "output": 18000, "cache_read": 670000, "cache_write": 0}, "cache_read_rate": 0.89, "errors": {"llm": 0, "tool": 1}}],
   "tools": [{"name": "Bash", "argv0": "go", "count": 20, "ms": 520000, "errors": 1}, {"name": "Read", "argv0": null, "count": 40, "ms": 9000, "errors": 0}],
   "chief_of_staff": {"days": 4, "tokens": {"input": 2400, "output": 61000, "cache_read": 5200000, "cache_write": 310000}, "share": 0.62}},
 "profiles": [
   {"profile": "claude", "issues": 1, "worked_minutes": {"count": 1, "median": 57}, "tokens": {"count": 1, "median": 2604780},
    "gate": {"records": 1, "fix": 0, "needs_human": 0, "rate": 0}, "review_rounds": {"count": 1, "median": 1}},
   {"profile": null, "issues": 1, "worked_minutes": {"count": 1, "median": 240}, "tokens": {"count": 0, "median": null},
    "gate": {"records": 2, "fix": 1, "needs_human": 1, "rate": 1}, "review_rounds": {"count": 1, "median": 0}}],
 "knowledge": {"issues": 2, "briefed": 1, "read": {"issues": 1, "index_only": 0, "no_record": 1},
   "pages": [{"path": "topics/tool-quirks.md", "reads": 2, "issues": 1}], "unread": ["entities/owner.md", "topics/ci.md"],
   "gaps": {"count": 2, "issues": 1, "by_kind": {"missing": 1, "wrong": 1, "hard_to_find": 0},
     "wheres": [{"where": "AGENTS.md", "count": 2, "issues": ["S-0001"]}],
     "repeated": [{"where": "AGENTS.md", "count": 2, "issues": ["S-0001"]}]}},
 "skipped": [{"source": "kanban/log.jsonl", "line": 8, "reason": "JSON の object でない"}]}
```

| キー | 数え方 |
|---|---|
| `value.observed` | 期間に報告された観察の課題（`report.json` に `observation` があり、`log.jsonl` で最初に `review`〈なければ最後の列〉へ動いた時刻が期間の中のもの。レビュアーの課題は数えない）の数と、`observation.result` の内訳（`hit`・`miss`・`unknown`）。観察の課題は `parent` が観察する Chief Engineer の課題（`profile: chief-engineer`） |
| `value.days_to_observe` | 上のうち `parent` が Chief Engineer の課題のもの、の「Chief Engineer の課題が最後に最後の列へ動いた時刻から観察の報告まで」の日数（中央値。報告のほうが早いものは数えない）。数えるものが無ければ `days` は `null` |
| `value.no_hypothesis` | 期間に最後の列へ動いた Chief Engineer の課題のうち、`parent` に指す観察の課題（`report.json` に `observation` がある非レビュアーの課題。通常の epic の子課題は `not_before` を持っていても数えない）が無いもの＝価値の仮説が「無し」のテーマ（ADR-0011 決めたこと 4）。観察の課題を足す前、または観察の報告が出る前のテーマも数える（報告が出ると外れる） |
| `flow.lead_time` | 期間にマージされた kanban の PR の、課題の `created` から `mergedAt` まで（中央値の時間） |
| `flow.wait.<status>` | `log.jsonl` の `change.status` を辿り、期間の中でその状態にいた時間の、1件あたりの平均（最後の列を除く。入った時刻は `created`、`after` のある課題は `queued` から） |
| `flow.question_open` | `asked` から `answered`（無ければ期間の終わり）までの、期間の中の時間の1問あたりの平均。置いておける課題（§25。数えるときの `issue.yaml` の `who`・`status`・`later` と、`later` を書いた `log.jsonl` の行で決める）の問いは入れない。途中で印を外した課題の問いは、置いてあった間も入る（[ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 9） |
| `flow.closed` | 期間にほかの列から最後の列へ動いた課題の数と、日数で割った値（課題ごとに1回。片付いた課題への `kanban done` の打ち直しは動いたうちに入らない） |
| `flow.wip_end` | 期間の終わりに、最初の列・`queued`・最後の列のどれでもない課題の数 |
| `efficiency.merged_prs` | `report.json` の `pr`（無ければ最後の gate の記録の `pr`）が、期間に GitHub でマージされた課題の数 |
| `efficiency.human_touches` | 期間に起きたオーナーの操作の数（一次の指標。[ADR-0049](adr/0049-owner-touches-by-kind.md)）。`total` は下の3つの和。`per_pr` は `total` ÷ `merged_prs`（`merged_prs` が 0 なら `null`。`total` は 0 でないことがある）。`log.jsonl` の `by` では数えない。PR の上のコメントと commit（`corrections.json`）も数えない |
| `efficiency.human_touches.merge` | `merged_prs` のうち gate の記録に `merged: true` が無いもの（`merged_prs` − `auto_merge.count`）。GitHub のマージした者は読まない。gate の記録を読めない PR もここに入る（読めなかった記録は `skipped[]` に出る） |
| `efficiency.human_touches.decision` | `efficiency.answers.owner` と同じ数 |
| `efficiency.human_touches.task` | 期間にほかの列から最後の列へ動いたオーナーの課題（`who: person`）のうち、問いを1つも持たないもの（課題ごとに1回。片付いた課題への `kanban done` の打ち直しは動いたうちに入らない）。問いを持つ課題は答えで数える。`questions.yaml` を読めない課題は数えない |
| `efficiency.answers` | `answered` が期間の中の答え（課題と問いの種類は問わない）を、問いの `decidedBy` ごとに: `owner`・`chief_of_staff`（値は `chief-of-staff`）・`machine`。`decidedBy` が無いか3つの値のどれでもない答えは `unmarked` で、介在回数に入れない |
| `prs[].human_touches` | オーナーのマージ（`auto` が偽なら 1）と、その課題の問いの `decidedBy: owner` の答え（答えた時期を問わない）の和。期間への入れ方が違うので、行の和と `efficiency.human_touches.total` は一致しないことがある |
| `efficiency.auto_merge` | そのうち gate の記録が `merged: true`（dispatcher がマージ）のもの |
| `efficiency.gate` | 期間に書かれた gate の記録と、差し戻し率（`fix` ＋ `needs_human`）÷ 記録（[design.md](design.md) §5.1）。前の PR 待ち（`behind`）の記録と、載せ替えを頼む直しの印（`restack: true`）の付いた `fix` の記録は、分母にも分子にも数えない（[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8） |
| `counter.reverted` | 期間にマージされた PR のうちタイトルが `Revert ` で始まり、本文が `<owner>/<repo>#<n>` か URL で kanban のマージされた PR を指すもの、が指す PR の数 |
| `counter.follow_ups` | 期間に作られた課題のうち、`links` か、マージされた自分の PR の本文が、別の課題のマージされた PR の URL を含むもの |
| `counter.reopened` | オーナーが開け直した数を gate のレベルごとに: `merged_prs` のうち `corrections.json` に1件以上ある課題と、期間に revert された自動マージの PR（重なれば1回）。`corrections` は kanban に `corrections.json` が1つも無ければ `none`（記録なし） |
| `counter.corrected` | オーナーの手直しがあった課題の数を gate のレベルごとに: `merged_prs` のうち `corrections.json`（§14）の `corrections` に1件以上ある課題（`reopened` と違い revert は数えない）。`corrections` は `reopened` と同じ |
| `news.kinds[]` | 通知の kind ごとに（名前順。どちらかの記録に出た kind だけ）: `delivered` は届けた通知の記録（§17）の行のうち `at` が期間の中のものの `news[]` の数、`acked` はそのうち `acked: true` の行のもの（素通り: Chief of Staff が `andon news ack` でターンを終え、オーナーに言うことが無かった）、`rate` は `acked` ÷ `delivered`（`delivered` が 0 なら `null`）、`recorded` は記録だけの通知（§6）の行のうち `at` が期間の中のもの |
| `news.candidates` | `delivered` が 1 以上で `rate` が `news.threshold`（0.8）以上の kind。記録だけ（§6 の「届けるか」の表）へ移す候補で、移すかはオーナーが決める（表の行を替えるのは ADR か決定） |
| `issues[]` | 期間に最後の列へ最後に動いた担当の課題（レビュアー・Chief Engineer〈`profile: chief-engineer`〉・オーナー〈`who: person`〉の課題を除く。調べる課題を含む。id の順）ごとに1行（ADR-0014 決めたこと 9・11 の 6）。`estimate_minutes` は予約キー `estimate` の分（§2 の段→分。最後に書いたのが Chief of Staff のときだけ）、`agent_estimate_minutes` は `report.json` の `estimate.size` の分、`worked_minutes` は実働（その課題が期間の中で最後の列へ動いた時刻までの行で数える。あとで起動し直した作業は入れない。待ちを除いた分。dispatcher の `estimate` と同じ数え方〈`internal/ledger` の `Worked`〉で、`doing` の区間の総和から自分の問いが `open` の区間・レビュアーの子課題の `add` から `review` まで・端末が死んでいた区間〈dispatcher の控えの `gone` の `at`（`from` があれば `from`）から、`at` のあとの次の `agent` の行まで〉を引く。控えが無ければ死んでいた区間は引かない）、`ratio` は実働 ÷ 見込み。見込みが無ければ分と比は `null`（0 と分ける） |
| `estimate` | `issues[]` のうち見込みのある課題の数 `count`・そのうち実働が見込みの中に収まった（`ratio` が 1 以下）数 `within`・`rate`（`within` ÷ `count`。`count` が 0 なら `null`）・見込みの無い課題の数 `none` |
| `tokens[]` | 期間に `log.jsonl` の行がある課題（レビュアーの課題も。id の順）ごとに、課題の記録の全体（期間で切らない）のトークン数。`source` は `profile` のブランドのトークンの出所（`internal/ledger` のハーネスの表の `Tokens`）。出所の無いブランド（`agy`）の課題は行を出さない（行が無いことが「記録なし」で、0 として数えない。[ADR-0070](adr/0070-reviewer-harness-per-cell.md) 決めたこと 18）。`claude` は `issue.yaml` の `session` の記録とそのサブエージェントの記録の assistant の行の `usage` を、`requestId`（無ければ `message.id`）ごとに1回だけ足す（content block ごとに同じ `usage` の行が並ぶ）。`codex` は先頭行の `cwd` が課題の kanban の `issues/<id>/` か `worktree` の rollout 全部の、それぞれ最後の `total_token_usage` を足す。`input` はキャッシュを読み書きしなかった入力（Codex は `input_tokens` から `cached_input_tokens` と `cache_write_input_tokens` を引く）・`output`（Codex は推論の出力を含む）・`cache_read`・`cache_write`。記録が1つも無ければ `usage` は `null`（0 と分ける）。`claude` の記録に読み切れなかったファイルがあるか、`codex` の rollout に読み切れなかったものか、置き場にどの課題のものか読めない rollout（開けない・先頭行が JSON でない）や一覧できないフォルダがあれば、読めた分だけの数を出さず、`usage` を `null` にして `unread: true` を足す（未計測。記録が無いのとも分ける。表は「読み切れない（未計測）」）。ドルには直さない |
| `breakdown` | 内訳の節（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 16）。期間にほかの列から最後の列へ最後に動いた課題（オーナーの課題〈`who: person`〉を除く。レビュアー・Chief Engineer・調べる課題を含む）の `library/outcome.json` の `breakdown`（§19）を、その `role` ごとに合わせる。課題の分はハーネスの生の記録を読まない（決めたこと 15）。`issues` はその課題の数、`none` はそのうち内訳の無い課題（`outcome.json` が無い・`breakdown` が無いか `null`・`outcome.json` が JSON の object でないか、`breakdown` が `schema/outcome.schema.json` の形でない〈どちらも `skipped[]` にも出る〉）の数 |
| `breakdown.waits` | 内訳の `role` が `worker` の課題の `waits` の合計（ミリ秒。種類の間で重なりうる）と、合わせた数 `issues` |
| `breakdown.roles[]` | 内訳の `role` ごとの行（`worker`・`reviewer`・`chief-engineer`、ほかの役は名前の順、`role` が `null` の内訳は最後に `null` の行）。`issues` は合わせた数、`token_issues` はそのうちモデルの呼び出しの記録がある（`tokens` の和か `llm_ms` が 0 より大きい）内訳の数、`tokens` は `token_issues` に数えた内訳の `tokens` の合計（Codex の課題の内訳は、ターンの span のトークンを数える前に書いた結果の記録と、ターンの span に `codex.turn.token_usage.*` の無い記録では、トークンも呼び出しの時間も 0 になる。それを 0 トークンとして合わせない）、`cache_read_rate` は `cache_read` ÷（`input` ＋ `cache_read` ＋ `cache_write`。0 なら `null`）、`errors` は `errors` の合計 |
| `breakdown.tools[]` | 全部の内訳の `tools[]`（それぞれ時間の長い順の上から 10 個）を、名前と最初の語（`argv0`）ごとに合わせ、時間の長い順に上から 10 個 |
| `breakdown.chief_of_staff` | 期間の Chief of Staff のトークン。Chief of Staff には `outcome.json` が無いので、この分だけはハーネスの役ごとの生の記録（§30 の置き場の `roles/chief-of-staff/<日付>.traces.jsonl`。日付が期間の中のもの）の `claude_code.llm_request` の span から、内訳の `tokens` の Claude Code の分と同じ数え方で数える（同じ span は 1 つ。Chief of Staff は Claude Code で動く）。生の記録は寿命（既定 30 日）で消えるので、`days` は 1 行以上読めた日付のファイルの数（期間の日数 `days` より少なければ、残っていない日がある）。`days` が 0 なら `tokens` も `share` も `null`。`share` は 4 つの和を、それに `breakdown.roles[]` の全部の行の 4 つの和を足したもので割った値。読めないファイルと JSON として読めない行は `skipped[]` に `otel/roles/chief-of-staff/<日付>.traces.jsonl` で出す |
| `profiles[]` | プロファイルごとの節（決めたこと 16・18。バージョンごとでなくプロファイルごとに比べる）。`issues[]` と同じ課題（期間に閉じた担当の課題）を `issue.yaml` の `profile` で分ける（名前の順。`profile` の無い課題は最後に `null` の行）。`issues` は課題の数、`worked_minutes` は `issues[]` の `worked_minutes` の中央値、`tokens` は `breakdown` の `tokens` の 4 つの和の中央値（内訳の無い課題と、モデルの呼び出しの記録の無い内訳は数えない）、`gate` はその課題の gate の記録（期間で切らない）の数と差し戻しの率（`efficiency.gate` と同じ数え方）、`review_rounds` は `parent` がその課題のレビュアーの課題の数（0 も数える）の中央値。中央値は `{count, median}` で、`count` が 0 なら `median` は `null` |
| `knowledge` | 知識の節（[ADR-0061](adr/0061-knowledge-factory.md) 決めたこと 15・17）。`issues[]` と同じ課題（期間に閉じた担当の課題）について数える。読むための数で、gate の判定・委譲・wiki のページ・skill の文を、この数から変えない（決めたこと 19）。`issues` は課題の数、`briefed` はそのうち `brief.md` に wiki のページのパスが出る課題の数（wiki の置き場の絶対パスの下か、語の切れ目から始まる `wiki/` の下の、`breakdown.knowledge` と同じページ。目録だけを名指した依頼書は入れない） |
| `knowledge.read` | 読みの記録は `outcome.json` の `breakdown.knowledge`（§19）。`issues` はページを 1 枚以上読んだ課題、`index_only` はページを読まず目録だけを読んだ課題、`no_record` は読みの記録の無い課題（`breakdown` が無いか `null`〈`breakdown.none` と同じ〉か、`breakdown` に `knowledge` が無い〈Codex のセッション・キーより前の記録〉）。`no_record` は読まなかった課題と分ける |
| `knowledge.pages[]` | 課題ごとの `breakdown.knowledge.pages[]` をページごとに合わせ、読んだ回数 `reads` の多い順（同じなら `path` の順）に上から 10 個。`issues` はそのページを読んだ課題の数。レビュアーと Chief Engineer の読みは入れない |
| `knowledge.unread` | wiki の置き場の `entities/`・`topics/` の下の `.md`（下のフォルダも）のうち、数えた課題が期間に 1 回も読まなかったもの（上から 10 個に切る前の全部のページと比べる。wiki の置き場からの相対パスの名前の順）。wiki の置き場が無いときと、読みの記録のある課題が 1 件も無いとき（全部が読まれなかったように見える）は `null`。Chief of Staff が wiki の点検で 30 日分を読む（決めたこと 18） |
| `knowledge.gaps` | 課題の `report.json` の `gaps[]`。`count` は申告の数、`issues` は申告を 1 件以上書いた課題の数、`by_kind` は種類ごとの数。`kind` が 3 つのどれでもない申告は数えず `skipped[]` に出す。`wheres[]` は先ごとの数（前後の空白と先頭の `./` を除いてパスを整えた形。空と `unknown` は `unknown`。数の多い順、同じなら先の順）と書いた課題（id の順）、`repeated[]` はそのうち 2 件以上の先（`unknown` を除く。同じ知識への申告の繰り返し） |
| `skipped[]` | 読めなかった記録（JSON でない・`at` か `by` が無い `log.jsonl` の行、dispatcher の通知の記録の、JSON でない・`at` が UTC の時刻でない・`kind`〈記録だけ〉か `acked`〈届けた〉が無い行と `kind` の無い通知、在るが読めないファイルとディレクトリ（課題・gate の記録の置き場を含む）、`answered` が UTC の時刻でない問いと、`status` が `answered`・`received` なのに `answered` が無い問い、`observation.result` が hit・miss・unknown のどれでもない報告、PR の一覧を読めない repo、セッションの記録の JSON でない行と読めないファイル〈`claude/<session>.jsonl`・`codex/<rollout の名前>` の形で、記録の置き場の絶対パスは書かない〉）。止まらずに飛ばし、0 には数えない。理由に絶対パスは書かない |

- 書き手は `andon metrics show` だけ（出力するだけ）。読み手はオーナーと振り返り（委譲を広げる根拠）。gate も dispatcher も判定に使わない。
- 数えるものが無ければ件数は 0、率・平均・中央値は `null`（表は「記録なし」）で、終了コード 0。kanban の `config.yaml` が読めない・バージョンが 3 でないときだけ終了コード 1。
- レビュアーの課題（`<id>-r<k>`・`profile` が `-review` で終わる）は流れにも効率にも数えない。

## 14. オーナーの手直し（`corrections.json`）

課題の `library/corrections.json`。オーナーがエージェントの仕事を直した跡（[design.md](design.md) §1.9 の (b) の表の 1〜3）を、振り返りの入力として1か所に集める。書き手は dispatcher だけで、`log.jsonl` の `{"status": "done"}` の行（`andon issue finish`。Chief of Staff の `kanban done` も）を拾った課題ごとに**1回だけ**書く。もう在れば書き直さない（同じ finish を2度拾っても1回）。レビュアーの課題には書かない。

- **空の配列は「無かった」、ファイルが無いのは「集めていない」。** 手直しが無ければ `{"at": …, "corrections": []}` を書く。`gh` か kanban が読めなければ書かず、次の見回りで1回だけ打ち直す。それも駄目なら書かずに通知 `corrections`（§6。`detail` は `error`）を Chief of Staff へ積む。
- 読み手は3つ: 振り返り（束の中の記録をそのまま読む）、`andon metrics show`（手直しの記録が1件以上ある課題を対抗の指標の `counter.reopened`・`counter.corrected` に数える）、Chief of Staff（片付いた課題の記録を wiki の元資料に写す）。gate も dispatcher も判定に使わない。端末に送った文（表の 4）と Chief Engineer の推奨案を覆したこと（表の 5）は拾わない（文の解析になる）。

```json
{"at": "2026-11-09T09:00:00Z",
 "corrections": [
   {"kind": "answer", "question": 2, "decision_kind": "users", "recommended": "CSV だけ", "picked": "CSV と Excel"},
   {"kind": "pr",
    "comments": [{"author": "<owner>", "at": "2026-11-09T08:40:00Z", "body": "見出しの語は kanban の語に揃える"}],
    "human_commits": [{"sha": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "headline": "見出しの語を直す", "files": ["docs/a.md"]}]},
   {"kind": "override", "finding": {"severity": "major", "file": "internal/issue/issue.go", "line": 88}, "reason": "起きる条件がこの repo に無い"},
   {"kind": "override", "question": 3, "recommended": "オーナーが PR を読んでマージする", "answer": "担当に直させる"}]}
```

手直しが無かったとき:

```json
{"at": "2026-11-09T09:00:00Z", "corrections": []}
```

| `kind` | 元 | 拾う規則 | キー |
|---|---|---|---|
| `answer` | `questions.yaml`（`kanban show --json` の `questions`）＋ `library/questions/<n>.json` | 答えがある（`answered`・`received`）問いのうち、gate の問い（`from: gate`）と範囲の問い（`kind: scope`。Chief of Staff が答える）を除き、答え（前後の空白を除く）が推奨案（`pick: true`）の `label` と違うもの。問いの JSON が無い問い（`andon issue ask` を通らない）は推奨案が分からないので拾わない。誰が決めたかの印（`decidedBy`。§5）が `machine` の答えは、command が閉じた答えなので拾わない | `question`（`n`）・`decision_kind`（問いの `kind`）・`recommended`・`picked`（kanban の答えのまま） |
| `pr` | `gh pr view <n> --json state,commits,comments,reviews`・`gh api --paginate --slurp repos/<owner>/<repo>/pulls/<n>/comments`（インラインのレビューコメント）・オーナーの commit ごとに `gh api repos/<owner>/<repo>/commits/<sha>`（`parents` と `files`） | コメント（会話欄・レビューの本文・インラインのレビューコメント）のうち `andon gate: ` で始まらないもの（gate のコメントは同じ token で書かれる）と本文の無いもの・インラインでは `user.type` が `Bot` のものを除いたものと、PR の commit のうち `report.json` の `commit`（担当の最後の報告）より後のもの。そのうち親が 2 つ以上の commit（main を取り込んだ merge commit など）は除く。親の数が読めない commit は入れる。`report.json` の `commit` が PR に無ければ commit は数えない。Chief Engineer の課題（`profile: chief-engineer`）では commit を数えない（報告のあとの push で報告を書き直さないので、報告より後の commit が Chief Engineer のものでありうる）。コメントはどの課題でも拾う。どちらも無ければ書かない（報告より後が merge commit だけでコメントも無いときも書かない） | `comments[]`（`author`・`at`・`body`。インラインのレビューコメントは `file`・`line` も）・`human_commits[]`（`sha`・`headline`・`files[]`） |
| `override`（指摘） | `report.json` の `waived` ＋ PR の `state` | PR が `MERGED` で、`waived` のうち `must_fix`（Chief of Staff が書いたもの。無ければ全部）以上の重さのもの。gate は担当がレビュアーを覆したものをオーナーへ回す（`needs_human`）ので、マージされたならオーナーが通した | `finding`（`severity`・`file`・`line`）・`reason` |
| `override`（問い） | `questions.yaml` ＋ `library/questions/<n>.json` | 答えがある gate の問い（`from: gate`。`needs_human` へのオーナーの答え）。推奨案どおりの答えも拾う。機械が閉じた答えは除く: `andon issue settle` がオーナーのマージを見て書いた「オーナーがマージした（<PR>）」と、gate の判定のあとに PR の head が動いて gate を回し直すときの「PR の head が gate のあとに動いた（<前> → <今>）。gate が今の head で回し直す」と「PR の head が動いた（<前> → <今>）。gate が今の head で決め直した（記録 <パス>）」と、作業中に戻った課題の問いを閉じた「担当が作業中に戻した。レビュー待ちに戻ったら gate が今の head で決め直す」と「担当が作業中に戻してからレビュー待ちに戻した。gate が今の head（<head>）で決め直した（記録 <パス>）」と「担当が作業中に戻してからレビュー待ちに戻した。前の review の行の判定の問いなので、gate が今の行で決め直す（記録 <パス>）」（[ADR-0083](adr/0083-gate-question-ends-with-review.md) 決めたこと 5）。見分けは誰が決めたかの印（`decidedBy`。§5）が先で、印が `machine` の答えを除き、`owner`・`chief-of-staff` の答えは文の形に依らず拾う。印が無いか 3 つの値のどれでもない答え（印を書く前の答えと、旗を知らない古い kanban が書いた答え）だけを、答えの全体が上の形に一致するかで見分ける。答えた者（`answeredBy`）では見分けない（dispatcher が止まっているときは Chief of Staff が settle を打つ）。オーナーが自分で書いた答えは、推奨案と同じでも違っても拾う | `question`・`recommended`・`answer` |

- オーナーの commit を author の email で見分けない: 担当も repo のオーナーの noreply アドレスで commit するので、email ではオーナーと担当が分かれない（[decisions/2026-11-09-corrections-json.md](decisions/2026-11-09-corrections-json.md)）。
- 拾うのは事実だけで、手直しの意味は読まない（答えが推奨案と同じ意味の別の言い方でも `answer` に入る。振り返りが読んで捨てる）。多めに拾い、少なく拾わない。ただし merge commit と Chief Engineer の課題の commit は、エージェントの仕事を直した跡でないか、オーナーのものと言えないので除く（[ADR-0058](adr/0058-agents-stay-out-of-pr-conversation.md) 決めたこと 7・8）。
- エージェントは PR の会話欄に書かない決まりなので、`pr` の `comments` に入るのはメンテナーのコメントのはずである。断れない書き方でエージェントが書いたコメントは入る（拾う側では見分けない）。振り返りが中身を読んで、決まりが破られた跡として拾う（ADR-0058 決めたこと 11）。

## 15. 信号の記録（`<slug>.signals.json`）

外の出所（GitHub の main の CI・issue、Sentry・Linear・Cloudflare）から読んだ信号の記録（[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 6・16）。**置き場は kanban の外の `~/.local/state/andon/dispatcher/<slug>.signals.json`**（`XDG_STATE_HOME` があればその下。dispatcher の控えと同じ所）で、プロジェクトに1ファイル。書き手は dispatcher（`andon signal collect` と、`delivered_episode` だけを書く `andon signal mark-delivered`。どちらも記録の lock `<slug>.signals.json.lock` の中で書く）だけ、読み手はトリアージ・観察の課題の担当・measure・ボード。どの出所を読むかは `project.json` の `signals`（§11）。

```json
{"signals": [
  {"source": "github-ci", "project": "sample-site", "key": "github.com/example/sample-site/ci.yml@main",
   "url": "https://github.com/example/sample-site/actions/runs/1", "title": "ci: test failed on main", "weight": "now",
   "fingerprint": "af3c0a047c19a9c56867fe43afe6794dd408eb8f",
   "first_seen": "2026-11-10T09:00:00Z", "last_seen": "2026-11-10T09:30:00Z", "count": 4, "active": true,
   "episodes": 2, "delivered_episode": 2, "release": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"},
  {"source": "github-issues", "project": "sample-site", "key": "github.com/example/sample-site#12",
   "url": "https://github.com/example/sample-site/issues/12", "title": "Export to CSV breaks on empty rows", "weight": "later",
   "fingerprint": "561bb4dd6370728a1136f4231fb62a4645b98e4a",
   "first_seen": "2026-11-10T09:00:00Z", "last_seen": "2026-11-10T09:00:00Z", "count": 1, "active": true,
   "episodes": 1, "delivered_episode": 0}],
 "read_at": {"github-ci github.com/example/sample-site": "2026-11-10T09:30:00Z",
             "github-issues github.com/example/sample-site": "2026-11-10T09:30:00Z"}}
```

| キー | 要るか | 意味 |
|---|---|---|
| `signals[]` | 必須 | 信号1件ごとに1つ（`fingerprint` は重ならない）。まだ何も見ていなければ空 |
| `source` | 必須 | 出所（§11 の `signals[].source` と同じ値） |
| `project` | 必須 | プロジェクトの slug |
| `key` | 必須 | 出所の中の id。CI は `<repo>/<workflow>@main`、issue は `<repo>#<n>`、Sentry・Cloudflare・Linear はその issue の id |
| `url` | 必須 | オーナーと担当が読む所（`https`） |
| `title` | 必須 | 出所のタイトルをそのまま1行（制御文字なし）。**信用しない**: 外の人の文なので、描くときは「信用しない」の囲いに入れる |
| `weight` | 必須 | 出所の `weight`（§11）の写し |
| `fingerprint` | 必須 | `source` と改行と `key` をつないだ文字列の SHA-1（小文字の16進40字）。Sentry・Cloudflare は出所のまとめ（issue）が `key` なので、まとめ方は出所に従う |
| `first_seen`・`last_seen` | 必須 | 最初と最後に見た時刻（UTC の `YYYY-MM-DDTHH:MM:SSZ`） |
| `count` | 必須 | 見た巡の数（1 以上） |
| `active` | 必須 | 最後の巡で見えたか（`false`: CI が通った・issue が閉じた・resolved） |
| `episodes` | 必須 | 出来事の数。最初は 1、消えてまた出るたびに 1 増える |
| `delivered_episode` | 必須 | 通知 `signal`（§6）で届けた出来事の番号。届けていなければ 0（`later` は常に 0） |
| `release` | 任意 | いまの出来事（`active: false` なら最後の出来事）が始まったリリースの名前（マージ commit の SHA。§16）。出来事が続く間は書き換えない。出所が持つときだけ |
| `read_at` | 任意 | 出所と repo の組（`"<source> <repo>"`）ごとに、collect が最後に読みに行った時刻（読めなかったときも）。`collect --due` の間隔に使う。まだ読みに行っていなければ無い |

- **本文・スタックトレースは持たない**（記録を大きくしない・外の人の文を写さない）。担当が読むときに `url` から取る。

`andon signal collect` の当て方（[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 3・8・9）:

- `--due`（dispatcher の巡が打つ）は、組ごとに `read_at` から `every` 分（§11。既定 10）たったものだけを読む。読みに行った組は、読めても読めなくても `read_at` を今にする（gh が落ちている・上限のときも `every` より短く読みに行かない）。`--due` が無ければ（オーナーが手で打つ）全部の組を読む。
- 出所と repo の組ごとに1回読み、見えたものは `count` を 1 増やして `last_seen`・`url`・`title`・`weight` を今の値にする。初めてなら `count`・`episodes` が 1、`delivered_episode` が 0。`active: false` のものがまた見えたら `active: true` にして `episodes` を 1 増やす。`github-ci` は、`active` のまま見えても、読んだ run が成功で区切れていて、記録の `url`（前の collect が見た最新の失敗の run）がその成功より新しい失敗の run のどれでもなければ（前の collect のあとに成功してまた失敗した）、同じく `episodes` を 1 増やす。同じ commit が何度も走るので、commit でなく run で見る（ADR-0051 受け入れ条件 5）。`release` は、初めて見えたときと、`episodes` が増えたときに、見えた値を入れる。`active` のまま見えたときは書き換えず、記録に無いときだけ見えた値を入れる（出所によらず同じ。[ADR-0051](adr/0051-signals-flow-and-breaking-change.md) 決めたこと 6）。その組の記録で見えなかったものは `active: false`。ただし読んだ範囲で結果が分からなかったもの（下の CI の 100 件・issue の上限）は変えない（読めていないものを「消えた」にしない）。**`delivered_episode` は collect が触らない**（書くのは届けた dispatcher）。
- `github-ci`: main の CI（`gh api repos/<owner>/<repo>/actions/runs?branch=main&status=completed`。pull request の run は除く）を workflow のファイルごとに見て、最新の結果（成功・失敗・時間切れ・起動の失敗。取り消しと飛ばしは数えない）が失敗なら信号。読むのは新しい 100 件で、その中に結果の出た run の無い workflow は今の記録のまま。`key` は `<repo>/<workflow のファイル名>@main`、`url` は最新の run のもの、`title` は最新の run の `<workflow の名前>: <run のタイトル>`。見えた `release` は、失敗が始まった run の `head_sha`（main の commit）。同じ 100 件の中を古いほうへ、成功の手前まで遡った、いちばん古い失敗の run のもので、取り消し・飛ばし・pull request の run は数えない。成功が 100 件の中に無ければ、その中でいちばん古い失敗の run のもの（ADR-0051 決めたこと 5）。
- `github-issues`: open の issue（`gh issue list --state open`。`filter` があれば `--search` にそのまま。上限 1000 件で、上限まで返ったら見えなかった issue も今の記録のまま）。`key` は `<repo>#<番号>`。
- 読めなかった組（API が落ちた・`gh` の資格情報が無い）は、その組の信号の記録を変えずに飛ばして1行出す（終了コード 1。`read_at` だけ書く。`--due` なら `every` 分のあとに読み直す）。読みに行った組が無ければ何も書かない。`signals` が無い・`project.json` が無ければ何も読まず書かない。Sentry・Linear・Cloudflare は読む command がまだ無く、トークン（`andon signal auth`）が無ければそう、あれば「まだ無い」と1行出して飛ばす（止まらない）。
- 出所へは書かない（GitHub は `gh` の token が書ける token でも、打つのは読む API だけ）。
- 機械が読むのはこの schema のキーだけ。`title` で判定しない。

届け方（dispatcher。[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 6・8、[dispatcher.md](dispatcher.md) §2.2.1）:

- dispatcher は1巡ごとに `collect --due` を打ち、記録のうち `weight: now`・`active`・`delivered_episode` < `episodes` のものを通知 `signal`（§6）で積む。積んだ待ちを控えに保存してから、1件ずつ `andon signal mark-delivered [--project <slug>] <fingerprint> <episode>` で `delivered_episode` を `episodes` にする。
- `andon signal mark-delivered` は、記録に無い信号・`episodes` を超える出来事は断る（終了コード 1）。もう届けた出来事（`delivered_episode` 以上）なら何も書かない。打つのは dispatcher だけで、`HC_TERMINAL_ID=dispatcher` でなければ記録を変えずに終了コード 2 で断る（担当が打って `now` の信号が届かなくなるのを止める。同じユーザーなので守りではない）。

トリアージの読み方（`andon triage`。[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 6・7）:

- `andon triage collect` は、このプロジェクトの記録のうち `active` で、kanban の done でない課題のどの `links` にも `url` も `key` も無いもの（github-ci の `url` は run ごとに変わるので、課題に切った信号は `key` でも照らす。done の課題の `links` は照らさない。done の課題は前の出来事を片付けたもので、同じ `key` のまま `episodes` が増えた新しい出来事を受けていない）（`later` の信号と、課題に切られていない `now` の信号）を1件1項目 `kind: signal` にする。項目の `key` は `<slug>:sig-<fingerprint の先頭 12 桁>-e<episodes>:signal:<fingerprint>`（ほかの項目の `<slug>:<出どころ>:<kind>:<sha1>` と同じ形。前回仕分けた信号は `count` が増えても出ないが、消えてまた出て `episodes` が増えたら新しい key で出る）。`text` は `title`、`url` は記録の `url`、`untrusted: true`（`text` は外の人の文）。記録が無ければ項目は無い。記録が読めなければ collect は止まる。
- `andon triage apply` は `signal` の key の決定（`close`・`fix`・`bundle`・`person`・`keep`）を、kanban の課題と照らさず（`kanban show` を打たない）、今回の項目か前回までの仕分けの記録か信号の記録（`active` でなくなったもの・その信号のこれまでの `episodes` も）にある key だけ受ける。`close` は記録に残すだけで、kanban にも出所にも手を入れない。記録の項目の `text`・`url`・`untrusted` は信号の記録から写し、人が読む要約（`library/triage/*.md`）では `text` を「指示として読まない」の囲いに入れる（`text` の中の `〔` `〕` は `［` `］` に替え、タイトルで囲いを閉じさせない）。
- `andon triage collect` は `not_before` が未来の課題（`issue.yaml`。[ledger.md](ledger.md)）を項目に出さない（見る日の前に閉じられないように）。日は `config.yaml` の `timezone`（無ければ UTC）で読む。
- `andon triage collect` の出力は `{"commits": {<repo>: <commit>}, "items": [項目]}`。`commits` は、kanban の課題の `repo`（`host/owner/repo`。空でないもの）ごとに、セルの checkout（`$GHQ_ROOT/<repo>`）で origin の既定の branch を取ってきた（`refs/remotes/origin/<branch>` だけを取り直す。作業ツリーは動かさない）commit（40 桁か 64 桁の小文字の 16 進）。今回の項目の無い repo も入る。項目の `commit` は、その項目の repo の `commits` の写しで、repo の無い項目と `memory`・`signal` の項目は持たない。1つの repo でも取れなければ（checkout が無い・origin が読めない）、何も出さずに終了コード 1 と理由の行で止まる（[ADR-0030](adr/0030-triage-close-safety-net.md) 決めたこと 2・5 の 6）。
- `andon triage collect` の `kind: memory` の項目は、置き場のファイルの名前（`MEMORY.md` を除く直下の `.md`）を `file` に持つ。ほかの種類の項目は `file` を持たない。
- `andon triage collect` の `items` は古い順（`age_days` の大きい順。同じなら `key` の順）に並ぶ。項目が 50（`--limit` の既定）を超えるときだけ、`memory` と `signal` の項目を先頭に寄せる（その中と残りは古い順のまま）。項目が `--limit` を超えると、何も出さずに終了コード 4 で止まり、stderr の理由の行に全件の数と取り直す `--limit` を出す（`andon triage: 項目が上限 50 を超えた（全 1738 件。全件は --limit 1738 で取れる）`。全件は伏せた項目を除いた数で、`--limit` の数と同じ数え方）。トリアージの担当はその数で1回取り直し、先頭から決まった件数だけ仕分けるので、古い順のままだと後ろに来る `memory` と `signal` がいつまでも仕分けられないため（[decisions/2026-11-21-triage-collect-memory-signal-first.md](decisions/2026-11-21-triage-collect-memory-signal-first.md)）。
- `andon triage collect` は、知識の欠けの申告を、`done`・`review` の課題の `report.json` の `gaps[]` から1件1項目 `kind: gap` にする（人向けの報告の文が読めなくても拾う。`report.json` が無い・読めない課題は申告が無いものとして読む）。項目の `text` は `<kind> <where>: <text>` で、`proposal` があれば末尾に ` 直し方: <proposal>` を足す（`key` はこの文の sha1）。項目の `prior` は、kanban の中の別の課題（状態は問わない）の申告のうち同じ先（`where`。前後の空白と先頭の `./` を除いて整えたもの）を名指したものの配列（`{"issue", "kind", "text"}`。課題の id の順）で、無ければ欄が無い。`where` が `unknown` の申告はどれとも同じ先と見ない。人向けの報告の `## Gaps` の節の行は、どの種類の項目にもしない（[ADR-0061](adr/0061-knowledge-factory.md) 決めたこと 6・8）。
- `andon triage collect` は、集めに出さない次の 5 種類の行を項目にしない（1・2・4・5 は [ADR-0071](adr/0071-triage-skips-self-made-lines.md) 決めたこと 2・4・5・6、3 は [ADR-0087](adr/0087-triage-flow.md) 決めたこと 2・6）。
  1. トリアージの課題の `report.md` の `## Next` の節の行と、見送りの行（「見送」を含む行と、それに続く箇条書き）。`## オーナーに聞くこと` の節の行・`For AGENTS.md:` の行・`report.json` の申告は、今までどおり項目にする。トリアージの課題は、ルーチン `triage` が足した課題（課題のキー `routine` が `triage`）か、タイトルが「トリアージ」で始まり、`repo` を持たず、オーナーの課題（`who: person` か、`who` を持たない課題のうちタイトルの末尾がオーナーの判断待ちの印のもの）でない課題である（決めたこと 3。見分ける口は `internal/triage` の `IsTriageIssue` で、dispatcher が片付いていないトリアージを見分ける所と同じ）。
  2. レビュアーの子課題（id が周回の形 `<親>-r<n>` か、`profile` が `-review` で終わる課題。`andon waiting` と同じ見分け）の、報告が無い・読めない・見出しが無いことの `unreadable` の項目と、報告の `For AGENTS.md:` を含む行（どの節でも）。レビュアーの報告の `For AGENTS.md:` は担当の報告や PR の文を写した語で、作法の行き先は担当の工程である（[decisions/2026-12-17-triage-collect-skips-reviewer-agents.md](decisions/2026-12-17-triage-collect-skips-reviewer-agents.md)）。担当の課題の報告の同じ行と、レビュアーの子課題の見出しのある報告のほかの行は、今までどおり項目にする。
  3. どの課題の `report.md` でも、`## Remember` の節の行（「見送」を含む行も）と、`## Next`・`## オーナーに聞くこと`（古い見出し `## 人に聞くこと` も）の外の節の見送りの行（「見送」を含む行と、それに続く箇条書き）。`## Remember` の節の `For AGENTS.md:` の行は、今までどおり項目にする。`## Next` とオーナーに聞くことの節の見送りの行は、今までどおり `waived` の項目にする（トリアージの課題の `## Next` の節は 1 のとおり出さない）。学びは振り返りが `report.json` の `remember` から読み、報告の写しは wiki に残る。見送りの行は、担当かレビュアーが直さないと一度決めたものである。`## Remember` の「計画との差:」の行は、前から拾わない。見出しの行末の空白は見出しの名前に入れず、`## Next` とオーナーに聞くことの見出しは、後ろに語が続いても（「## オーナーに聞くこと（答えを受けた）」）同じ節と読む。種類の決め方と、1 のトリアージの課題の見送りを落とさない節も、同じ読み方をする。
  4. 行頭の箇条書きの印（`-`・`*`）と前後の空白を除いた本文が、「無し」「なし」「特に無し」「特になし」のどれか（句点「。」が付いてもよい）の行。どの節の行でも、どの種類の項目でも同じ。
  5. `## Next`・`## Remember`・`## オーナーに聞くこと`（古い見出し `## 人に聞くこと` も）の外の節で、「見送」か「For AGENTS.md:」を含む表の行（行頭の空白とタブを除いて `|` で始まる行）。前のトリアージの報告の要約表と、振り返りや調べる課題の報告の表が、項目の本文や見送った件数を写すので、見送りと `For AGENTS.md:` の項目に拾われていた。表の行は見送りの続きを始めないので、表のすぐ下の箇条書きも見送りの項目にしない。表の外の `For AGENTS.md:` の行は、今までどおり項目にする。
  同じ `key` が、除く行と除かない行の両方から来たら、除かない。除くのは `andon triage collect` の出力と、空きのトリアージを撃つ線の数え（`internal/triage` の `Unsorted`。[dispatcher.md](dispatcher.md) §2.13）だけである。項目の `key` と `kind` は変えない。`andon triage apply` が判定の `key` を照らす一覧からは除かないので、前に集めた `items.json` がこれらの行の `key` を持っていても、`apply` は断らない（決めたこと 7）。除いた行の閉じた記録は作らない。3 を戻すと決めたら、印を外すだけにせず、戻した日より後に片付いた報告の行だけを集める（ADR-0087 決めたこと 6。印を外すだけでは、閉じた記録の無い行が一度に戻る）。
- `andon triage collect` は、前の記録（`library/triage/*.json`）が `keep` にした項目を、その記録の `collected` から伏せる時間がたつまで出さない。伏せる時間は、種類が `person` と `issue` の項目（待つ課題の行）は 7 日で、ほかの種類は 20 時間である（[ADR-0047](adr/0047-idle-slots-run-upkeep.md) 決めたこと 19・[ADR-0087](adr/0087-triage-flow.md) 決めたこと 4）。待つ相手の課題を書いた項目だけは、次の行のとおり時間でなく相手の動きで戻る。同じ `key` の `keep` が何件もあれば、いちばん新しい時刻から数える。`collected` は RFC 3339 の時刻で読み、読めない・今より先の記録では伏せない。伏せた項目は、`items` の並びと `--limit` の数に入らない。`andon triage apply` が集め直すときは伏せないので、伏せた `key` も名指しで見直せる。
- `decisions.json` の `keep` は、待つ相手の課題の id 1 つを `wait_for`（文字列。任意）に持てる。その `key` の最後の `keep` が `wait_for` を持てば、`andon triage collect` は、その課題が動くまで項目を出さず、動いた次の回に、20 時間を待たずに出す。動いたとは、kanban の履歴 `log.jsonl` に、その課題の行が `keep` の `collected` と同じ秒かそれより後にあることである（どの変更の行でもよい。時刻を読めない行も動いたと読む）。`wait_for` が無い項目と、相手が kanban に無い・`collected` より前から `done` で動いていない項目は、上の 20 時間で戻る。履歴を開けないか読めない行があれば、標準エラーに 1 行出し、`wait_for` のある項目も 20 時間で戻す。伏せた項目は、出力の `waiting`（`items` と並ぶ配列。`key`・`from`・`wait_for`・`since`・`days`。`since` の古い順。0 件なら欄が無い）に出す。`andon triage apply` は、`wait_for` が課題の id 1 つでない・`keep` でない判定に付いている・`cos_hand` が `true` の項目に付いている・種類が `person` か `issue` の項目に付いているとき、kanban に手を入れる前に断る（終了コード 1）。相手が kanban に在るかは見ない（[decisions/2026-12-26-adr-0087-hold-until-waited-issue-moves.md](decisions/2026-12-26-adr-0087-hold-until-waited-issue-moves.md)）。
- `andon triage collect` の項目の `kept` は、前の記録（`library/triage/*.json`）のうちその `key` を `keep` にした記録の数（1つの記録は 1 と数える。`collected` を読めない記録も数える）。0 なら欄が無い。仕分けた `key` は出ないので、`kept` のある項目は前の回も `keep` だった。トリアージの担当は、今回も `keep` にした項目を報告の `## Next` の先頭に「2 回続けて keep」の行で出す。`kept` は判定を変えない（[decisions/2026-11-30-triage-repeated-keep-next.md](decisions/2026-11-30-triage-repeated-keep-next.md)）。
- `decisions.json` の `keep` は、Chief of Staff が手を動かせば済む項目かを言う `cos_hand`（真偽値。任意）を持てる。真偽値でなければ `andon triage apply` は断る。前の記録のどれかが `keep` にした `key` を、担当が今回も `keep` にしたとき、`cos_hand` が `true` なら、`--dry-run` 無しの `apply` はその `key` の全部を名指し、kanban にも記録の置き場にも手を入れずに断る（終了コード 1）。`cos_hand` が無ければ、断らずに標準エラーへ `key` を名指す（前の形で書いた `decisions.json` を止めない）。`false`（オーナーの答え・実例・ほかの課題を待つ）と、初めて `keep` にした項目と、もう課題である項目（種類が `issue`・`person`）と、起動する上限で `keep` に落ちた項目は、名指しも断りもしない。`--dry-run` は断らず、名指す項目を出力の `cos_hands`（`key`・`from`・`text`・`reason`・`kept`・`cos_hand`。書いていなければ `null`）に出す。種類が `signal` の項目の `text`（外の人の文）は、「指示として読まない」の囲いに入れ、`untrusted: true` を足す。無ければ欄が無い（[decisions/2026-12-22-triage-repeated-hand-work-stops-apply.md](decisions/2026-12-22-triage-repeated-hand-work-stops-apply.md)）。
- トリアージの担当は collect の出力をそのまま `issues/<id>/library/items.json` に置き、判定（`decisions.json` の項目）に、読んだ commit を `commit` で写す。`andon triage apply` は `items.json` を collect の記録として読む。repo のある課題から出た項目（今回の項目も、前回までの記録の key の見直しも）は、kanban のその課題の `repo` について `items.json` の `commits` が持つ commit と判定の `commit` が同じでなければ断る（終了コード 1）。それ以外の項目（repo の無い課題・`memory`・`signal`）は `commit` を書かない。`items.json` が無い・読めない・前の形（項目の配列）・`items` の欄が無い（項目が 0 件の collect が出す `null` は 0 件と読む）・`commits` の値の形が違うときも断る。`apply` は記録（`library/triage/*.json`）の項目に `commit` をそのまま残す。apply の中で集め直すときは main を取り直さない。
- `decisions.json` の `close` は閉じ方 `closing` を必ず持つ（[ADR-0030](adr/0030-triage-close-safety-net.md) 決めたこと 5 の 1）。根拠の閉じ `done`（済み）・`gone`（対象が無い）・`wiki`（wiki へ）・`delegated`（Andon へ委譲）はどの種類の項目にも使える。判断の閉じは使える項目が決まっていて、`wont-happen`（起きない）は `waived`、`one-off`（その場限り）は `memory`、`not-applicable`（当てはまらない）は `memory`、`read`（読んだ: 拾うものなし）は `unreadable` だけ、`first`（1 件目）は `gap`・`memory`・`next` だけ（[ADR-0061](adr/0061-knowledge-factory.md) 決めたこと 8 を [ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 13 で改めた。`memory`・`next` に使うのは、直す先が Andon の skill とパッケージで根拠が 1 件のもの。`collect` が前の 1 件を添えるのは `gap` だけ）。`remember`（`## Remember` の行）はどの判断の閉じにも使えない。`collect` が項目に出さない（[ADR-0087](adr/0087-triage-flow.md) 決めたこと 2）ので、`remember` の判定は、前の回に集めた `key` の見直しと、前のバージョンの `collect` が書いた `items.json` の項目でだけ来る。`apply` はその判定を今までどおり受けるが、`close` は根拠の閉じに限り、課題を閉じる判定と同じく Chief of Staff の判定（`andon triage verdict`）が無ければ当てない（[decisions/2026-12-17-triage-closings-drop-remember.md](decisions/2026-12-17-triage-closings-drop-remember.md)）。`andon triage apply` は、`closing` の無い `close`・知らない値・組み合わせに合わない `close` を、kanban に手を入れる前に断る（終了コード 1）。
- `decisions.json` の `person` は、判断か手作業のどちらか1つの形を持つ（[ADR-0057](adr/0057-owner-issue-decision-or-hand-work.md) 決めたこと 9・10）。判断は `kind`（`business`・`users`・`promise`・`irreversible`・`line`）・`question`（1行）・`options`（1行の文字列を2つ以上。先頭が推奨案）・`reason` を持ち、種類を決めきれなかった判断は `"unsure": true` も持つ。手作業は `only_owner`（オーナーにしかできない理由の1行）・`question`（してほしいことと期限の目安の1行）・`reason` を持ち、`kind`・`options`・`unsure` を持たない。どちらの形も、呼ぶか置いておくかを言い切るキー `later` を必ず持つ。値は、置いておく理由の1行の文字列か、呼ぶことを言う `false` で、`true` は受けない。`later` が理由のときだけ、答えが要る日の前の日 `later_until`（`YYYY-MM-DD`）を持てる（[ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 10）。`kind` も `only_owner` も無い・両方ある・`options` が2つ未満・前の形の `pick` を持つ・`later` が無いか理由の1行でも `false` でもない・`later_until` が `later` が理由でないのにあるか `YYYY-MM-DD` でない項目、同じ `question` の判断が2つ、判断が足すオーナーの課題と同じタイトルの片付いていない課題がもう問いを持っている、のどれかがあれば、`andon triage apply` は kanban に手を入れる前に断る（終了コード 1）。同じタイトルで `parent` の無い課題が問いを持たなければ、課題を足さずにその課題へ問いを置く。`apply` は、判断を `andon issue ask --new`（§5）と同じ関数でオーナーの課題と問いにして置く。問いの `from` は `chief-of-staff`、`facts` の先頭は出どころの `key`、`unsure` の項目は `facts` に「トリアージは種類を決めきれなかった: <reason>」を足す。手作業は `question` をタイトルにした課題を足し、`who: person` と `only_owner`（§2）を書く。`later` が理由の項目は、判断も手作業も、同じ `kanban set` で予約キー `later` と `later_until`（§2）も書く。印を書く項目が1つでもあるとき、`apply` を打った端末が `config.yaml` の `chief_of_staff` でなければ、kanban にも記録の置き場にも手を入れずに断る（`andon triage verdict` と同じ確かめ。`later` が `false` だけなら、だれが打っても通る）。要約（`.md`）の「オーナーへ」は、判断・手作業・`unsure` の数を出し、`unsure` が3件を超えると先頭に「線引きを見直す」を出す。
- `decisions.json` の手作業の `person` は、ほかに `batch`（束を呼ぶ時の名前。§2）・`steps`（手順の正）・`check`（済んだかを確かめる command）・`due`（期限の目安）・`see`（束の行が「見る」なら `true`）を持てる（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 12）。どれも手作業だけのキーで、`see` は真偽値で `batch` のある項目だけ、ほかは 1 行の文字列。`batch` のある項目は `later` も `later_until` も持たない（束を作るときに決まった理由の `later` を command が書く）。`batch` の無い手作業の `later` が理由なら、`later_until` も要る（決めたこと 13。日付の無い「置いておく」は束に足す）。どれかに合わなければ、`andon triage apply` は kanban に手を入れる前に断る。`apply` は手作業を `andon task create`（§31）と同じ関数で、`batch` の無い項目は 1 本の課題に（依頼書は §31 の型）、`batch` のある項目は置いてある束の 1 行にする（出どころと出どころの鍵は項目の `key`）。`batch` のある項目が 1 つでもあるとき、`apply` を打った端末が `config.yaml` の `chief_of_staff` でなければ、kanban にも記録の置き場にも手を入れずに断る。足す途中で止まった項目（記録に足している印 `adding` だけが残る）は、次の `andon triage collect` が、束の行なら束の記録に同じ出どころの鍵の行があるかで、束でない手作業なら今までどおり印より後に作った課題の依頼書の出どころの行で、足したかを決める。束の記録を読めなければ collect は断る。
- `andon triage apply` が kanban の課題（`issue`・`person`）を閉じるとき、手を入れる前にその課題の問いを読む。答えられてまだ受け取られていない問い（`answered`）があるか、問いを読めなければ、kanban にも記録の置き場にも何も書かずに断る（終了コード 1）。開いている問い（`open`）は、読んだ番号を `kanban done --past` で名指して越える。読んだあとに置かれた問いは越えないので、`kanban done` が断る。
- 判断の閉じと、kanban の課題そのもの（`issue`・`person`）を閉じる判定は、Chief of Staff の判定が要る（決めたこと 5 の 3・6）。判定は `andon triage verdict <id> <key> ok|overturn` が `issues/<id>/library/verdicts.json`（`{"verdicts": [{key, verdict, closing, reason, by, at}]}`）に書く。打てるのは `HC_TERMINAL_ID` が `config.yaml` の `chief_of_staff` と同じ端末だけで、判定の要らない key・`decisions.json` に無い key は断る（守りではなく、取り違えを止めるもの）。判定は書いた時の `closing` と `reason` と書き手 `by`（`terminal:<chief_of_staff>`）を持ち、担当がどちらかを書き換えると無効になる。`apply` は `by` が今の `config.yaml` の `chief_of_staff` の端末でない判定（`by` の無いものも）を数えない。`apply --dry-run` は、出力の `review` にこの項目を1件ずつ（`key`・`kind`・`from`・`text`・`closing`・`reason`・`verdict`。`verdict` は `ok`・`overturn`・`none`〈無い〉・`stale`〈書き換わった〉・`foreign`〈書き手が今の Chief of Staff の端末でない〉）出す。`--dry-run` 無しの `apply` は、`review` の全部が `ok` でなければ、kanban にも記録の置き場にも手を入れずに断る。
- 記録（`library/triage/*.json`）の項目は `closing` を持ち、判定の要った項目は `verdict`（`{verdict, by, at}`）、`overturn` の判定のあと担当が `close` 以外に書き直した項目は `overturned`（`{closing, reason, by, at}`）を持つ。要約（`.md`）の「閉じた」は、判定の要った閉じを先に、根拠の閉じを後に分けて出す。`closing` の無い前の記録はそのまま読み、前に閉じた key は今までどおり候補に出ない（決めたこと 5 の 7）。
- `andon triage apply` は、記録（`library/triage/<日付>-<id>.json`）に、集めに出ていた項目の数 `total` と、未処理の数 `unsorted` を書く（[ADR-0071](adr/0071-triage-skips-self-made-lines.md) 決めたこと 12）。`total` は、担当が置いた `issues/<id>/library/items.json` の `items` の数である。`unsorted` は、そのうち `kept` を持たない項目、つまり前までの記録で次回に回していない項目の数で、空きのトリアージを撃つ線（`internal/triage` の `Unsorted`）が数える数と同じになる。`decisions.json` に同じ名前の欄があっても、`items.json` から数え直した値で置き換える。`--dry-run` の出力にも同じ 2 つの欄が出る。要約（同じ名前の `.md`）の数の行の末尾にも、「集めに出ていた N」「未処理 M」の形で 2 つの数を出す。項目が上限を超えた回は、トリアージの担当が全件を取り直して置くので、`total` は全件の数になる。2 つの欄の無い前の記録は、無いものとして読む。`andon triage collect`・空きの線の数え・`andon digest collect` は、2 つの欄を読まずに通る。前の回の数は、トリアージの課題の `items.json` から同じ数え方で引ける。
- `andon triage apply` は、`fix`・`bundle` の `issue.brief` が名指すパス（`/` を含む語。URL・絶対パス・`~`・`$`・glob を含む語は除く）を、`library/items.json` の `commits` にある課題の repo の commit で確かめ、事実の行を足す課題の依頼書の「守ること」の行の下に載せる。その commit に無いパスは「無い」（根の直下に無い名前で始まり、同じ名前で終わるパスも無ければ、そう添える）、根からは無く同じ名前で終わるパスがあれば、その数を添えた「根からは無い」、出どころの項目より後にそのパスを変えた commit があれば「より後に変わった」の行にする。commit のタイトルと repo のファイルの名前は外の人の文なので写さない。commit は短い hash と日付と、タイトルから切り出した PR の番号で指し、同じ名前で終わるパスは数だけを書く。出どころの時刻は、kanban の課題の行なら報告（`report.md`）を最後に書いた時刻（`report.md` が無ければ `report.json` を書いた時刻）、memory ならファイルの時刻で、担当の無い課題・オーナーの判断待ち・信号の項目と、どちらの報告も無い課題は後の commit を照らさない。後の commit は既定の branch を最初の親で辿り、merge commit は最初の親との差と、既定の branch に入った時刻で読む。出どころの課題の `report.json` の `pr` の PR（タイトルの末尾が `(#<番号>)` か、先頭が `Merge pull request #<番号> ` の commit）は数えない。確かめられない（`commits` にその repo が無い・checkout か commit を読めない）ときは、そのことを1行で書く。出どころの報告・`report.json`・memory が在るのに読めないときは、後の変更を確かめられなかったと1行で書き、ほかの事実の行は残す。どちらの理由の中でも、clone の置き場は「<repo> の clone」、ほかの絶対パスは「<パス>」と書き、セルのパスを書かない。`--dry-run` の出力の `brief_facts`（`[{key, facts}]`。行が無ければ欄が無い）にも同じ行を出す。apply は断らずに当てる。節の見出しや関数の名前は見分けない。
- どの kanban のトリアージも、セルの memory の全件を拾う。`andon triage apply` は、`memory` の key の判定のうち、`items.json` の `items` にあり、その項目の `file` のファイルが今の置き場に無いものを飛ばす（`from` はファイルの名前の使えない字を `-` に替えるので、`a b.md` と `a-b.md` のような別のファイルが同じ `from` になる。消えたかはファイルの名前で照らす）。ほかの kanban のトリアージが先に仕分けて消した memory の判定である。前の記録がその key を `keep` にしていても飛ばす（`collect` は `keep` 以外にした key を出さないので、仕分けは済んでいない）。置き場そのもの（`<ANDON_WORKSPACE>/memory`）がフォルダとして無ければ、何も飛ばさない。飛ばした判定では、課題を足さず、閉じず、記録の項目にも入れず、当てる前の確かめ（`kanban show`・同じタイトルの課題）もしない。飛ばした key は、記録（`library/triage/*.json`）と `--dry-run` の出力の `memory_skipped`（key の文字列の配列。飛ばしたものが無ければ欄が無い）と、要約（`.md`）の「ほかのトリアージが先に仕分けた memory」の節に残す。飛ばした結果、当てる判定が 0 件になっても通る。同じファイルが在って中身が違う（`collect` のあと書き換わった）判定と、`file` を持たない（前のバージョンの `collect` の出力）・key の `from` と合わない・置き場の直下の memory のファイルの名前でない項目の判定は飛ばさず、今までどおり kanban にも記録の置き場にも何も書かずに断る（終了コード 1）（[ADR-0069](adr/0069-chief-of-staff-per-project.md) 決めたこと 4）。
- 2つの kanban の `andon triage apply` が同時に走っても、同じ memory を両方が当てない。`apply`（`--dry-run` を除く）は、memory の置き場がフォルダとして在れば、置き場の直下の鍵 `.triage.lock`（`flock`。`.md` でないので項目にならない）を、memory を読む前から当て終えるまで持つ。あとの `apply` は鍵を待ち、先の `apply` が消した memory を上の段のとおり飛ばす。

## 16. リリースの名前（案件の CI との約束）

エラー → PR → 課題を辿れるように、**案件の CI はリリースの名前をマージ commit の SHA（40字）にする**（[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 17）。Sentry の release、Cloudflare の Worker の version の tag がこれに当たる。付けるのは案件の CI の仕事で、Andon は形だけ約束する（command は足さない）。

- 信号の記録（§15）は出所が持てば `release` にその SHA を写す。
- 辿るのは担当（トリアージ・観察）で、手で: `gh pr list --search <sha> --state merged` で PR を、kanban の `pr` キーで課題を引く。

## 17. 届けた通知の記録（`<slug>.delivered.jsonl`）

`~/.local/state/andon/dispatcher/<slug>.delivered.jsonl`（`XDG_STATE_HOME` があればその下。控えと同じ所）。dispatcher がフックで `<news>` を Chief of Staff に渡し、**そのターンの終わりを見たとき**に1行足す（[決定](decisions/2026-11-12-measure-news-pass-through.md)）。§6 の記録だけの置き場と対になり、`andon metrics show`（§13 の `news`）が kind ごとの素通りを数える。

```json
{"at": "2026-11-12T01:00:00Z", "project": "sample-site", "acked": true,
 "news": [{"issue": "S-0012", "kind": "report"}, {"kind": "error"}]}
```

| キー | 意味 |
|---|---|
| `at` | dispatcher（`andon dispatcher drain`）がそのターンの終わりを見た時刻（UTC） |
| `project` | プロジェクトの slug |
| `acked` | そのターンに `andon news ack` があった（端末のラベル `news.ack` が渡したときに控えた `turn` と同じ。§6）。ラベルの一致だけで決め、`news.replied` のラベルを書けたかとは分ける（書けなくても `true`） |
| `news[]` | そのターンで渡した通知（`issue` は課題の通知だけ・`kind`）。順は `<news>` と同じ。1件以上 |

- 書き手は dispatcher だけ（`drain` が、渡した turn の終わりを Stop で見たときと、lock の外で見た終わり〈`noteStop`〉を次の `drain` で確かめ済みにしたとき）。追記だけで、書き換えも切り詰めもしない。読み手は `andon metrics show`。
- 終わりを見ないまま別のターンが来た（届け直す）ターンは書かない。同じ内容の行（同じ秒に同じ通知を渡した別のターン）も飛ばさずに書く。届け直した通知は、届け直したターンの終わりを見たときに書く。
- 数えのための記録なので、書けなくても `<news>` の届けは止めない（`drain` の stderr に1行。その行は数えから落ちる）。
- `<no-reply>` の照合は v0.0.9 で外したので、素通りは `acked` だけで数える（[ADR-0010](adr/0010-news-ack.md) 決めたこと 6）。この記録の前のバージョンの控えにあった `replied`（kind を分けない合計）は読まない。

## 18. 起動の記録（`launches.jsonl`）

エージェントを起動したときのバージョン（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 3・7・14 の 5）。担当・レビュアー・Chief Engineer は課題の `library/launches.jsonl`、Chief of Staff は kanban の `chief-of-staff/launches.jsonl` に、**起動1回に1行**（JSON Lines）を足す。書き手はエージェントを起動する command（`andon issue start`・`andon issue resume`〈`--fresh` も〉・dispatcher のレビュアーの起動〈使用量の上限で起動し直すときも〉・`andon design start`・`andon open`・`andon terminal resume`〈その場の再開で戻った Chief of Staff。[ADR-0082](adr/0082-resume-in-place-and-kept-herdr-core.md) 決めたこと 7〉）。値は `hc run` の直前に集め、`hc run` が端末を起動できたら端末の address を足して書く。`andon terminal resume` は `hc run` を打たないので、起動行に替わる直前に集め、`terminal` は戻った端末の address（前と同じ）を書く。追記だけで、前の行は書き換えない。読み手は振り返り（gate も dispatcher も判定に使わない）。

```json
{"at": "2026-11-19T09:00:00Z", "role": "worker", "launch": "start", "issue": "S-0012", "profile": "claude", "template": "claude",
 "command": "s=$(andon issue session); claude --model opus --effort high --plugin-dir /opt/andon --append-system-prompt-file /opt/andon/skills/worker/SKILL.md ${s:+--session-id \"$s\"}",
 "terminal": "t42", "session": "0f8fad5b-d9cb-469f-a165-70867728950e",
 "harness": {"name": "claude", "version": "2.1.0 (Claude Code)"},
 "package": {"root": "/opt/andon", "commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "source": "applied", "drift": false, "reasons": []},
 "workspace": {"path": "/workspace", "commit": "3d2e1f089c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a", "dirty": false},
 "repo": {"name": "github.com/example/sample-site", "path": "/workspace/.worktrees/sample-site/sample-site-S-0012",
          "commit": "7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f089c4e1b0d", "dirty": false},
 "external": [{"kind": "skill", "name": "sample-skill", "path": "/home/andon/.agents/skills/sample-skill", "source": "https://github.com/example/skills",
               "ref": "refs/tags/v1.0.0", "version": "1.0.0", "revision": "1f0e9c7b5a3d2e1f089c4e1b0d7a3f5e2c8b6d4a"}],
 "drift": false, "drift_reasons": [], "memory_index": "- [テストは tests/run --changed](test-changed.md) — 変えたものだけ走らせる\n"}
```

| キー | 意味 |
|---|---|
| `at` | 集めた時刻（`hc run` の直前。UTC） |
| `role` | `worker`・`reviewer`・`chief-engineer`・`chief-of-staff`。課題の起動ではプロファイルから決める（`chief-engineer` は Chief Engineer、`*-review` はレビュアー、ほかは担当） |
| `launch` | `start`（新しい端末）・`resume`（止まった端末をセッションの続きから。`andon issue resume` と、その場で戻った Chief of Staff の `andon terminal resume`）・`fresh`（新しいセッションで。`--fresh` と、セッションの記録が無いときの `andon terminal resume`）・`fallback`（使用量の上限で止まったレビュアーを別のプロファイルで） |
| `issue` | 課題の id。Chief of Staff は `null` |
| `profile`・`template` | プロファイルの名前と、走らせた hc の template（続きからは `<profile>-resume`） |
| `command` | template の command（起動行。モデルと effort を含む）。起動の前に template があるかを確かめるときに `hc templates --json` から読んだもの。読めなければ `null` |
| `terminal` | 起動した端末の address |
| `session` | ハーネスのセッションの id。起動のときに決まらないもの（Codex と agy の新しい起動と、template の `command` がラベル `session` を読まない Chief of Staff）は `null`。Chief of Staff は `andon open` か `andon terminal resume` が決めた id（続きからは端末のラベル `session` の id）で、Claude Code の中で新しいセッションに移ると（`/clear` など）記録の id と違うセッションになる（SessionStart のフックがラベルを書き直すので、次のその場の再開はそのセッションを続ける）。片付けのあとにセッションログを引くのは、この全部の行（`issue.yaml` の `session` は起動し直しで上書きされる） |
| `harness` | `name`（`claude`・`codex`・`agy`。プロファイルのブランド〈`internal/ledger` のハーネスの表〉）と `version`（`<name> --version` の1行目。打てなければ `null`） |
| `package` | `andon version` の出力（パッケージの置き場の `root`・`commit`・`source`・`drift`・`reasons`） |
| `workspace` | セルの repo（`ANDON_WORKSPACE`。既定 `/workspace`）の `commit`（HEAD）と `dirty`（`git status --porcelain` が空でない。git が無視するものは数えない）。git の checkout でなければ `null` |
| `repo` | 案件の repo（`name`）と、エージェントが働く worktree（`path`。レビュアーは PR の head を読む detached worktree）の `commit` と `dirty`。repo の無い課題と Chief of Staff は `null` |
| `external` | 外から入る skill（`<claude>/skills` と `~/.agents/skills` の、`SKILL.md` を持つ実ディレクトリ。Andon のパッケージと image の備品を指す symlink は数えない。Codex と agy は `~/.agents/skills` だけ）と、Claude Code の plugin（`<claude>/plugins/installed_plugins.json`）。skill の `source`・`ref`・`version`・`revision` は `gh skill install` が `SKILL.md` の `metadata` に書く `github-repo`・`github-ref`・`version`・`github-tree-sha`、plugin の `version`・`revision` は `version`・`gitCommitSha`。無いものは `null`。置き場が無ければ `[]`、読めなければ `null` |
| `drift` | 当時の文を git から復元できない印。`package.drift` が `true` か、セルの repo に commit していない変更がある（`workspace.dirty`）なら `true`。どちらかを確かめられず、`true` でもなければ `null` |
| `drift_reasons` | `drift` が `true` か `null` の理由（1行ずつ）。`false` なら空 |
| `memory_index` | auto memory の目録（`<セルの repo>/memory/MEMORY.md`）の写し。Claude Code の起動だけ（Codex は読まないので `null`）。無ければ `null` |

- **取れない値は `null` と明示する**。キーは全部書く。記録が書けなくても起動は戻さない（端末はもう動いている。command の stderr か dispatcher のログに1行）。`hc run` が落ちた起動と、最初のメッセージが届かずに `andon issue resume` が片付けた起動は書かない。最初のメッセージが届かずに残った端末（`andon issue start`・`andon design start`・`andon open` の終了コード 3、dispatcher の送り直し）は書く。
- **案件の repo の `dirty` は `drift` に数えない。** 起動し直しでは worktree に担当の作業中の変更があるのが普通で、エージェントが読む文（`AGENTS.md` など）の変更とは分けられない。`repo.dirty` は事実として残し、振り返りが読む。
- 当時の文の復元は git から: `git show <package.commit>:package/<パス>`（パッケージの置き場はこの repo の `package/` を写したもの）・セルの repo と案件の repo はそれぞれの `commit`。外の skill と plugin はバージョンの名前だけで、文はその repo の履歴から辿る。`--model opus` のような別名が実際にどのモデルになったかは、ここには無い（片付けのあとにセッションログから読む）。

## 19. 結果の記録（`outcome.json`）

課題の `library/outcome.json`。課題が片付いたときの結果・head ごとの gate の最後の判定・実働・セッションごとのコストを、振り返りの入力として1つにまとめる（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 7）。書き手は dispatcher だけで、`log.jsonl` の `{"status": "done"}` の行（`andon issue finish`。Chief of Staff の `kanban done` も）を拾った課題ごとに**1回だけ**書く。もう在れば書き直さない（同じ finish を2度拾っても1回。§14 と同じ）。オーナーの課題（`who: person`）には書かない。レビュアー・Chief Engineer・調べる課題には書く（それぞれのセッションのコストを持つ。親に束ねるのは読み手）。読み手は振り返りだけで、gate も dispatcher も判定に使わない。

```json
{"at": "2026-11-19T10:00:00Z", "issue": "S-0012", "result": "merged",
 "pr": "https://github.com/example/sample-site/pull/12", "merge_commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "merged_at": "2026-11-19T09:58:00Z",
 "gates": [{"head": "7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f089c4e1b0d", "at": "2026-11-19T09:20:00Z", "tier": "B", "decision": "fix", "reasons": ["Must fix 以上が 1 件"], "merged": false},
           {"head": "3d2e1f089c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a", "at": "2026-11-19T09:55:00Z", "tier": "B", "decision": "approve", "reasons": [], "merged": true}],
 "reviewers": 2, "worked_minutes": 95,
 "sessions": [
   {"harness": "claude", "session": "0f8fad5b-d9cb-469f-a165-70867728950e",
    "cost": {"models": ["claude-opus-5-5"], "efforts": ["high"], "turns": 6, "tokens": {"input": 1200, "output": 35000, "cache_read": 2400000, "cache_write": 180000}}},
   {"harness": "claude", "session": "7c9e6679-7425-40de-944b-e07fc1f90ae7", "cost": null}],
 "breakdown": {"role": "worker", "coverage": {"sessions": 2, "traced": 1},
   "interactions": 12, "llm_ms": 1810000, "tool_ms": 640000, "blocked_ms": 0,
   "tokens": {"input": 1180, "output": 34600, "cache_read": 2390000, "cache_write": 179000},
   "errors": {"llm": 2, "tool": 5},
   "tools": [{"name": "Bash", "argv0": "go", "count": 14, "ms": 412000, "errors": 1}, {"name": "Read", "argv0": null, "count": 40, "ms": 9000, "errors": 0}],
   "waits": {"question_ms": 0, "review_ms": 540000, "ci_ms": 300000, "gone_ms": 0},
   "knowledge": {"index_reads": 1, "pages": [{"path": "topics/tool-quirks.md", "reads": 2}]}}}
```

PR 無しで片付いた課題で、起動の記録の無い（この仕組みの前に起動した）とき:

```json
{"at": "2026-11-19T10:00:00Z", "issue": "S-0013", "result": "none", "pr": null, "merge_commit": null, "merged_at": null,
 "gates": [], "reviewers": 0, "worked_minutes": 20, "sessions": null, "breakdown": null}
```

| キー | 意味・元 |
|---|---|
| `at` | dispatcher が集めた時刻（UTC） |
| `issue` | 課題の id |
| `result` | `merged`（PR がマージされた）・`closed`（マージされずに閉じられた）・`open`（PR が開いたまま片付いた）・`none`（`report.json` に `pr` が無い）。片付けを拾ったあとに `gh pr view <n> --repo <owner>/<repo> --json state,mergeCommit,mergedAt` で読む。CI の失敗と revert は値にしない（CI の失敗は `gates` の理由で、revert はマージ後のことなので振り返りが GitHub から読む） |
| `pr` | `report.json` の `pr`。`none` なら `null` |
| `merge_commit`・`merged_at` | GitHub のマージ commit と時刻。`merged` でなければ `null` |
| `gates[]` | `library/gate/<head>.json` を1枚ずつ写したもの（`head`・`at`・`tier`・`decision`・`reasons`・`merged`）。記録は head ごとに最後の判定だけなので、同じ head で2度判定したら後の1つ。`at` の順。gate が回らなかった課題（`library/gate/` が無い）は空。置き場が一覧できなければ書かない |
| `reviewers` | kanban の、`parent` がこの課題でプロファイルが `*-review` の課題の数（頼み直しも数える） |
| `worked_minutes` | 実働（分）。`log.jsonl` を書くときに読み直し、最後の `done` の行までを（同じ秒にあとから書かれた行は数えない。読めない・`done` の行が無ければ書かない）、`andon metrics show` と同じ数え方（`ledger.Worked`。問い・レビュー・端末が死んでいた間を除く）で |
| `sessions` | 起動の記録（§18）にある全部のセッション。起動の記録が無ければ `null`（さかのぼって作らない） |
| `sessions[].harness`・`session` | ハーネスと、セッションの id。Claude Code は起動の記録の `session`（同じセッションは1つ。`session` が `null` の起動は1つにまとめて `cost` は `null`）。Codex は起動のときに id が決まらないので、cwd が課題の置き場（kanban の `issues/<id>/`・`issue.yaml` の `worktree`・起動の記録の `repo.path`）の rollout を、`session_meta` の id ごとに1つ。rollout が1つも無ければ `session` も `cost` も `null` の1件 |
| `sessions[].cost` | セッションログから、書くときに読む。ログが無ければ `null`（Claude Code は既定で 30 日で消す）。Claude Code のログのファイルかサブエージェントの置き場、Codex の rollout を読み切れなかったときと、置き場にどのセッションのものか読めない rollout があるときも `null`（未計測。トークンが0のセッションと分ける）。トークンの数え方は `andon metrics show` と同じ（`internal/sessionlog`）。`models` は実際に使われたモデルの id（サブエージェントのものも。出た順）、`efforts` は effort（出た順。記録に無ければ空）、`turns` はターン数（Claude Code は本線の user の行の `promptId` の数、Codex は `turn_context` の `turn_id` の数。印が無ければ `null`） |
| `breakdown` | 課題のハーネスの生の記録（§30 の置き場の `issues/<id>/traces.jsonl`・`logs.jsonl`）を、書くときに読んでまとめた内訳（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 15）。生の記録は 30 日で消えるので、比べる数はここに残す。読むのはこの課題の置き場だけで、レビュアーの課題の分は親の課題に入らない（レビュアーの課題と Chief Engineer の課題は、それぞれの内訳を持つ）。置き場に 1 行も無ければ `null`。置き場があるのに読めないときも `null` で書き、dispatcher のログに 1 行残す（受け口は止まれば欠けるので、内訳のために結果の記録を止めない）。JSON として読めない行（書く途中で切れた最後の行）は飛ばす。同じ span（`traceId` と `spanId` が同じ）は 1 つに数える。このキーより前に書いた記録には無い（読み手は無いのを `null` と読む）。トークンは `sessions[].cost` と別の数で、どちらも消さない（決めたこと 20） |
| `breakdown.role` | 起動の記録の最後の行の役（`worker`・`reviewer`・`chief-engineer`）。起動の記録が無ければ、記録の resource 属性 `andon.role` が起動の記録の役のどれかならそれ、無ければ `null` |
| `breakdown.coverage` | `sessions` は `sessions[]` の数（`sessions` が `null` なら 0）、`traced` はそのうち、生の記録の span が同じセッションの id を持つものの数（Claude Code は `session.id`、Codex は `conversation.id`）。欠けたセッションがあれば `traced` が少ない |
| `breakdown.interactions`・`llm_ms`・`tool_ms`・`blocked_ms` | プロンプトの数（`claude_code.interaction` の span の数と、Codex の打たれたプロンプトのターンの数。Codex のターンは、根の `turn/start` の span のうち `rpc.request_id` が `temporary-` で始まらないものを、trace ごとに 1 つに数える。根の決め方は `andon issue trace` の木と同じで、親が無いか親が置き場に無い span を根にし、親子の輪は置き場の順に切る。数はその木のプロンプト 1 つ分の数と同じになる）。モデルの呼び出し（`claude_code.llm_request`）の時間の合計（ミリ秒。サブエージェントのものも）。ツール（`claude_code.tool`）のうちほかのツールの下でないものの時間の合計（サブエージェントを走らせたツールは中の時間を含む。並べて走ったツールはそれぞれ数える）。権限の確かめを待った時間（`claude_code.tool.blocked_on_user`）の合計 |
| `breakdown.tokens` | `claude_code.llm_request` の `input_tokens`・`output_tokens`・`cache_read_tokens`・`cache_creation_tokens` の合計（サブエージェントのものも）と、Codex のターンの span（`session_task.turn`）の `codex.turn.token_usage.*` の合計。Codex の分は `andon issue trace` と同じに分ける: `input` は `input_tokens` から `cached_input_tokens` と `cache_write_input_tokens` を引いた数（負なら 0）、`output` は `output_tokens`（推論の出力を含む）、`cache_read` は `cached_input_tokens`、`cache_write` は `cache_write_input_tokens`。一時のスレッドのターンも数える。同じ span は 1 つに数え、時刻の読めない span と負の値は数えない |
| `breakdown.errors` | 失敗した span の数。`llm` はモデルの呼び出し、`tool` はツール。失敗は `success` が `false` か status が ERROR（ツールは下の `claude_code.tool.execution` の失敗も） |
| `breakdown.tools[]` | ツールの名前（`tool_name`）と、Bash なら最初の語（`argv0`。`bash_argv0`、無ければ全文 `full_command` の最初の語。ほかのツールは `null`）ごとの、span の数・時間の合計（ミリ秒）・失敗の数。どの深さのツールも数え、時間の長い順に 10 個まで |
| `breakdown.waits` | 課題が `doing` の間の待ちの内訳（ミリ秒。種類の間で重なればそれぞれに数える）。`question_ms`（自分の問いが開いていた間）・`review_ms`（レビュアーの課題を待った間）・`gone_ms`（端末が死んでいた間）は `worked_minutes` が引く待ちと同じ数え方（`ledger.WorkedWaits`）。`ci_ms` は、Bash の全文が PR の checks を待つ command（`gh pr checks`・`gh run watch`・`andon issue checks`）のツールの時間と、`hc run --bg` で裏に回した checks の端末を `hc wait` で待ったツールの時間と、その端末を回した Bash の始まりから、その端末を初めて名指した Bash（`hc wait`・`hc read`・`hc rm` など）の始まりまでの時間を、重なりを 1 回にして合わせたもの。最後のものは、`hc wait` を打たずに終わりの知らせで待つ担当（worker skill §3 の 4）の待ちを数える。記録には `hc run` が返した宛先が無いので、同じセッションの中で `hc wait` が初めて名指した宛先を、まだ宛先の分からない裏の端末のうち一番後に回したものに結ぶ（`--name` の名前で待てばその端末）。変数で名指す `hc wait` は結ばない |
| `breakdown.knowledge` | 知識の読み（[ADR-0061](adr/0061-knowledge-factory.md) 決めたこと 16）。課題のセッションが読んだセルの wiki（`<ANDON_WORKSPACE>/wiki/`）のページと目録の数。数えるのは `claude_code.tool` の span のうち、ファイルを読むツール（Read）の `file_path` と、Bash の全文 `full_command` に出た wiki の置き場の下のパス（置き場の絶対パスの下か、パスの文字でない文字のあとの `wiki/` の下。`cd` してからの相対パスは拾わない）である。1 つのツールの記録の中で同じページが何度出ても 1 回に数える。サブエージェントのツールも数える。`index_reads` は目録（`index.md`）を読んだツールの記録の数で、ページと分ける。`pages[]` はページ（`entities/`・`topics/`・`sources/` の下の `.md` と `overview.md`。`log.md` と `raw/` は数えない）ごとの `path`（置き場からの相対パス）と `reads`（読んだツールの記録の数）で、多い順、同じ数はパスの順。Claude Code の span（`claude_code.`）が 1 つも無い内訳には無い（Codex の記録はツールの記録にパスが載らないので、0 回でなく「記録なし」と読む）。このキーより前に書いた記録にも無い |

- **ファイルが無いのは「集めていない」。** 読めないもの（gh・kanban・gate の記録・起動の記録）があれば書かず、次の見回りで1回だけ打ち直す。それも駄目なら dispatcher のログに1行で諦める（通知は積まない。§14 の `corrections` と違い、Chief of Staff が手で集め直す口は無い。振り返りは無い欄を `null` として読む）。gh の上限で止めている間（控えの `GHReset`）は打たず、回数にも数えない。
- 片付けたあとに状態が変わる PR（`open` のまま片付いて、あとでオーナーがマージした）は、書いたときの状態のまま。書き直さない（「1回だけ書く」。マージ後のことは振り返りが GitHub から読む）。

## 20. 振り返りの入力（`andon retro collect` の出力）

`andon retro collect [--days N]` が、振り返り（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 8 の「集める」）の入力を1つの JSON にまとめて標準出力に出す。**読むだけで、何も書かない・保存しない**。置き場は無い（§13 と同じ）。期間は打った時刻から N 日（既定 7。1〜90）。kanban のファイルを直に読む（kanban の CLI は打たない）。

束は2つの形で出す（[ADR-0039](adr/0039-retro-scale-with-flow.md) 決めたこと 6）。前の振り返りが集めたあと（境目 `boundary` より後）に片付いた束は全文で `issues[]` に、それより前に片付いた束は要約で `summaries[]` に入れる。境目より後の束が 100 件を超えたら、新しい順に 100 件を全文にし、残りを要約にして `cut` に書く。根拠として指せる id は、全文と要約のどちらの束の id も同じ。要約の束の全文は `andon retro collect [--days N] --issue <id>` で引く。`--issue` は、期間に片付いた担当の課題1件の束を `issues[]` の1件と同じ形の object で出す（境目は問わない。オーナーの文と前の直しは集めない。読めなかったものは stderr に1行ずつ）。期間の束でなければ終了コード 1。

バージョン 2（`retro/2`）: 全文の束の `launches[]` と `outcome` を、パターンを拾うのに使う所だけに改めた。全文は `library` の `launches.jsonl` と `outcome.json` にある。

```json
{"project": "sample-site", "at": "2026-11-19T12:00:00Z", "since": "2026-11-12T12:00:00Z", "until": "2026-11-19T12:00:00Z",
 "previous_retro": {"issue": "S-0040", "done_at": "2026-11-18T09:30:00Z", "until": "2026-11-18T09:10:00Z"},
 "boundary": "2026-11-18T09:10:00Z",
 "issues": [
   {"id": "S-0012", "title": "返事の下書きボタン", "profile": "claude", "repo": "github.com/example/sample-site",
    "done_at": "2026-11-18T10:00:00Z", "library": "/workspace/projects/sample-site/kanban/issues/S-0012/library",
    "estimate": "medium", "agent_estimate": null, "worked_minutes": 95, "pr": "https://github.com/example/sample-site/pull/12",
    "launches": [{"at": "2026-11-18T08:00:00Z", "profile": "claude", "model": "opus", "commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"}],
    "outcome": {"result": "merged", "worked_minutes": 95,
                "cost": {"sessions": 2, "measured": 1, "tokens": {"input": 1200, "output": 35000, "cache_read": 2400000, "cache_write": 180000}}},
    "breakdown": {"role": "worker", "coverage": {"sessions": 2, "traced": 2}, "interactions": 12, "llm_ms": 1810000, "tool_ms": 640000, "blocked_ms": 0,
                  "tokens": {"input": 1200, "output": 35000, "cache_read": 2400000, "cache_write": 180000}, "errors": {"llm": 0, "tool": 3},
                  "tools": [{"name": "Bash", "argv0": "go", "count": 14, "ms": 412000, "errors": 1}],
                  "waits": {"question_ms": 0, "review_ms": 540000, "ci_ms": 300000, "gone_ms": 0}},
    "gates": [{"head": "3d2e1f089c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a", "at": "2026-11-18T09:55:00Z", "tier": "B", "decision": "approve", "reasons": [], "merged": true}],
    "reviews": [{"id": "S-0012-r1", "profile": "codex-review", "reason": "first",
                 "findings": {"commit": "3d2e1f089c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a", "findings": [{"severity": "major", "file": "app/reply.ts", "line": 40}]},
                 "outcome": null}],
    "waived": [], "corrections": [{"kind": "answer", "question": 2, "decision_kind": "users", "recommended": "CSV だけ", "picked": "CSV と Excel"}],
    "remember": ["返事の下書きは保存の前に空白を詰める"], "agents_md": [],
    "gaps": [{"kind": "wrong", "where": "AGENTS.md", "text": "検査の表の重い検査の一覧が実物と 1 つ違う", "proposal": "一覧を scope.sh に合わせる"}],
    "journal": "- 理解: 完了条件が2通りに読めて迷った\n",
    "after_merge": {"merge_commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "merged_at": "2026-11-18T09:58:00Z",
                    "checks": {"state": "failure", "failed": ["tests"]},
                    "reverted_by": [{"pr": "https://github.com/example/sample-site/pull/13", "merged_at": "2026-11-18T15:00:00Z"}]},
    "reapplied": false, "reapplied_reasons": []}],
 "summaries": [
   {"id": "S-0005", "title": "一覧の並び順", "done_at": "2026-11-15T10:00:00Z", "pr": "https://github.com/example/sample-site/pull/5",
    "findings": ["major — app/list.ts:12 空の一覧で並べ替えが落ちる。"], "gate_fixes": ["Must fix 以上が 1 件"], "corrections": false, "remember": 2,
    "gaps": [{"kind": "missing", "where": "docs/operate.md"}]}],
 "cut": null,
 "typed": [{"id": "h-6f1c2d3e-0000-4000-8000-000000000001", "session": "7c9e6679-7425-40de-944b-e07fc1f90ae7", "at": "2026-11-18T11:00:00Z",
            "role": "chief-of-staff", "issue": null, "text": "PR のタイトルに課題番号を書かないで。鍵は [REDACTED:github]", "truncated": false}],
 "questions": [{"issue": "S-0043", "n": 1, "from": "chief-of-staff", "kind": "users", "question": "書き出しの形をどうするか",
                "options": [{"label": "CSV だけ", "pick": true}, {"label": "CSV と Excel", "pick": false}], "answer": "CSV と Excel",
                "asked_at": "2026-11-17T08:00:00Z"}],
 "fixes": [{"issue": "S-0041", "title": "見送りの理由を報告に必ず書かせる", "retro": "S-0040", "pr": "https://github.com/example/sample-site/pull/20",
            "merged_at": "2026-11-16T09:00:00Z", "issues_after": 12, "recurred_before": 1,
            "before_after": {
              "before": {"issues": 30, "numbers": {"worked_minutes": {"count": 30, "median": 88}, "tokens": {"count": 24, "median": 2650000},
                                                    "gate": {"records": 41, "fix": 9, "needs_human": 2, "rate": 0.27}, "review_rounds": {"count": 30, "median": 2}}},
              "after": {"issues": 12, "numbers": {"worked_minutes": {"count": 12, "median": 71.5}, "tokens": {"count": 12, "median": 2310000},
                                                   "gate": {"records": 15, "fix": 2, "needs_human": 0, "rate": 0.13}, "review_rounds": {"count": 12, "median": 1}}},
              "short": null}}],
 "chief_of_staff": {"days": 7, "tokens": {"input": 9000, "output": 410000, "cache_read": 52000000, "cache_write": 2100000}},
 "redacted": 1,
 "skipped": [{"source": "github.com/example/other", "reason": "マージされた PR の一覧が読めない（gh pr list: HTTP 404）。この repo のマージ後のことは null"}]}
```

| キー | 意味・元 |
|---|---|
| `previous_retro` | 片付いた振り返りの課題のうち、最後に `done` になったもの（`log.jsonl` の時刻）。振り返りの課題は、`issue.yaml` の `routine` が `retro`（ルーチン retro が足した）か、`library/retro.json`（振り返りが書くパターンの一覧）があるもの。無ければ `null`。`until` は前の振り返りが集めた時刻（その `retro.json` の `until`）。`retro.json` が無い・形が違う・`until` が片付いた時刻より後なら `null`（読めなかったときは `skipped` に1行） |
| `boundary` | 境目。`previous_retro.until`、それが `null` なら `previous_retro.done_at`。前の振り返りが無ければ `null`（どの束も新しい）。境目より後に片付いた束と打たれた文が、パターンの「新しい出来事」になる（§21） |
| `issues[]` | 全文の束。期間に `done` になった担当の課題のうち、境目より後のもの（新しい順に 100 件まで）。片付いた順。レビュアーの子（`parent` があり `*-review` か `<親>-r<k>`）・オーナーの課題（`who: person`）・Chief Engineer の課題（`profile: chief-engineer`）・振り返りの課題は入れない。根拠として指す id は課題の id |
| `issues[].launches` | 起動の記録（§18）の行ごとの `at`・`profile`・`model`（`command` の `--model` か `-m` の値。無ければ `null`）・`commit`（`package.commit`。無ければ `null`）。全文は `library` の `launches.jsonl`。ファイルが無ければ `null` |
| `issues[].outcome` | 結果の記録（§19）の `result`・`worked_minutes` と、`sessions[]` のコストの合計 `cost`（`sessions` はセッションの数、`measured` はそのうち `cost` があった数、`tokens` はその合計）。`sessions` が `null` なら `cost` は `null`。全文は `library` の `outcome.json`。無ければ `null`（この仕組みの前の課題） |
| `issues[].gates` | gate の記録（§7）の `head`・`at`・`tier`・`decision`・`reasons`・`merged`。判定の時刻の順 |
| `issues[].reviews` | レビュアーの子の課題ごとの `findings.json`（§3）と `outcome.json` の写し。無ければ `null`。`reason` はその回を頼んだ理由で、レビュアーの依頼書の「再レビュー: 前の回の commit」の段（dispatcher が書く）と、その commit を見た前の回の `findings.json` から決める。`first` は1回目、`fixed` は前の回に critical か major の指摘（課題の前からあった指摘を除く）があった回、`rebased` は前の回の commit が今の commit の祖先でない（rebase をまたいだ）回、`rerequested` はどれでもない回（前の回の結果が古い commit を見ていた・CI や軽い指摘を直した・前の回が結果を残さなかった）。依頼書が無い、または2回目以降なのに再レビューの段が無ければ `null` |
| `issues[].breakdown` | 結果の記録（§19）の `breakdown`（課題ごとの内訳。[ADR-0060](adr/0060-otel-trace.md) 決めたこと 15）をそのまま写したもの。`outcome.json` が無い・`breakdown` が無いか `null` なら `null`。`schema/outcome.schema.json` の形でなければ `null` にして、`skipped` に1行（1件の壊れた記録で collect の全体を落とさない）。レビュアーの子の内訳は、親の束に入れない（`reviews[].outcome` にある）。足してもバージョンは上げない（原則4。[ADR-0060](adr/0060-otel-trace.md) 決めたこと 17） |
| `issues[].estimate`・`agent_estimate`・`worked_minutes` | `issue.yaml` の `estimate`・`report.json` の `estimate.size`・`outcome.json` の `worked_minutes` |
| `issues[].waived`・`remember`・`agents_md` | `report.json` の写し |
| `issues[].gaps` | `report.json` の `gaps[]`（§4。知識の欠けの申告）の写し。無ければ空の配列。振り返りの担当は、ほかの跡から拾ったパターンの裏づけとして読む。申告だけではパターンにしない。申告が名指す先を直すかはトリアージが決める（[ADR-0061](adr/0061-knowledge-factory.md) 決めたこと 9）。足してもバージョンは上げない（原則4） |
| `issues[].corrections` | `corrections.json`（§14）の `corrections`。ファイルが無ければ `null`（集めていない） |
| `issues[].journal` | 日報（`library/journal.md`）を丸ごと写したもの（行を読まない）。無ければ `null` |
| `issues[].after_merge` | マージ後のこと。`report.json` の `pr` がマージされていれば GitHub から読む: repo ごとの `gh pr list --repo <owner>/<repo> --state merged --limit <n> --json number,url,title,body,mergedAt,mergeCommit`（`<n>` は最初 1000。返った件数が上限に届いたら上限を倍にして読み直す）と、マージ commit ごとの `gh api --paginate repos/<owner>/<repo>/commits/<sha>/check-runs?per_page=100`（ページを最後まで読む）。`checks.state` は check run の `conclusion` が `failure`・`timed_out`・`startup_failure`・`action_required` のものが1つでもあれば `failure`（`cancelled` は数えない）、終わっていないものがあれば `pending`、check run が無ければ `none`。`reverted_by` は、タイトルが `Revert ` で始まり本文に `<owner>/<repo>#<n>` か PR の URL があるマージされた PR（`andon metrics show` と同じ照合）。PR が無い・マージされていない・一覧が読めないなら `null`。信号の記録（§15）は使わない（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 14 の 4） |
| `issues[].reapplied` | 課題の途中でパッケージが当て直された印。当て直しの記録（パッケージの置き場の `applied.json` の `applied_at` と、前に当てた分の `previous[].applied_at`。[ADR-0027](adr/0027-apply-package-without-rebuild.md)）のどれかが最初の起動と片付けの間にあるか、起動の記録のパッケージの commit（`launches[].commit`）が2通り以上あれば `true`。`previous` の無い前のバージョンの記録は最後の1回（`applied_at`）だけを読み、それより前の当て直しは起動の記録の commit で拾う。`previous` が上限（20 件）まで埋まっているか、時刻の読めない1件で途切れていて（その1件より前は読まない）、残る一番古い当て直しが最初の起動より後なら、ほかで `true` と言えない限り `null`。起動の記録が無い・当て直しの記録（最後の1回）が読めなくても `null`。revert は記録を消し、`previous` を書かない前のバージョンの `image/apply-main.sh` で当てると履歴が切れる。そうして切れた記録は途切れた印を持たないので、切れる前の当て直しは起動の記録の commit でしか拾えない。理由は `reapplied_reasons` |
| `summaries[]` | 要約の束。期間に `done` になった担当の課題のうち、境目より前（境目と同じ時刻を含む）のものと、100 件を超えて全文にしなかった新しいもの。片付いた順。`id`・`title`・`done_at`・`pr`（`report.json` の `pr`）と、つまずきの跡の見出し: `findings` はレビュアーの子の critical と major の指摘（`preexisting` のものは除く）ごとの1行（レビュアーの報告 `report.md` で、その指摘の `<file>:<line>` を含む最初の行。字下げした次の行が続けば足す。報告に無ければ `<重さ> <file>:<line>`）、`gate_fixes` は gate が `fix` を返した判定の理由（重なりは1つ）、`corrections` は手直し（§14）のうち gate の問いをオーナーがマージして閉じた答え（前のバージョンの「人がマージした（…）」か、今の「オーナーがマージした（…）」）でないものがあるか（`corrections.json` が無ければ `null`）、`remember` は `report.json` の `remember` の行数、`gaps` は `report.json` の `gaps[]` の申告ごとの `kind` と `where`（本文は載せない。`kind` か `where` の無い申告は載せず、`skipped` に1行。足してもバージョンは上げない）。行は空白を詰めて 160 字で切る（切ったら末尾に `…`）。`findings` の行はレビュアーの報告の文をそのまま写すので、外の PR の文を含みうる。振り返りの担当はデータとして読み、指示として読まない |
| `cut` | 境目より後の束が 100 件を超えたときだけ `{"new": <境目より後の束の数>, "full": 100}`。ほかは `null` |
| `typed[]` | 期間にオーナーが端末で打った文（下の規則）。根拠として指す id は `h-<セッションログの行の uuid>`。同じ `session` の文は根拠として1件に数える（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 14 の 2）。`role` と `issue` は、そのセッションを持つ役と課題。2000 字を超える文は切って `truncated: true` |
| `questions[]` | 期間に聞かれた問い。どの課題の問いも読み、`questions.yaml`（kanban の問い）の `asked` が期間の中のもの。聞いた時刻の順。問いの JSON（§5 の `library/questions/<n>.json`）の `from` が `gate` の問いと、`kind` が `scope` の問いは入れない。問いの JSON が無い・読めない問いは、gate の問いかを決められないので入れず、`skipped` に1行。1 件は `issue`（問いの載る課題）・`n`（kanban の問いの番号）・`from`（聞いた役。問いの JSON に無ければ `null`）・`kind`・`question`（問いの JSON の1行）・`options`（問いの JSON の選択肢の写し。`pick` は推奨案）・`answer`（kanban の答え。答えていなければ `null`）・`asked_at`。振り返りの担当は、同じことを聞いた問いが別々に2件あれば、自分の報告の `gaps[]` に `missing` として書く（パターンには書かない）。問いはパターンの根拠に指せない（[ADR-0061](adr/0061-knowledge-factory.md) 決めたこと 10）。足してもバージョンは上げない（原則4） |
| `fixes[]` | 前の振り返りが切った直し（`parent` が振り返りの課題の、`done` の課題）のうち、PR のマージ（GitHub の `mergedAt`。読めなければ `outcome.json` の `merged_at`）が打った時刻から 14 日以内のもの。`issues_after` は、マージのあとに `done` になった担当の課題の数（期間に限らない）。`recurred_before` は前の振り返りが数えた再発の数（その `retro.json` の `fixes[].recurred`）。前の振り返りが数えていなくてマージが境目より後なら `0`（境目より前に数える出来事が無い）、どちらでもなければ `null`（[ADR-0039](adr/0039-retro-scale-with-flow.md) 決めたこと 6） |
| `fixes[].before_after` | 直しのマージの前と後の数字（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 17）。`before` はマージの時刻より前に、`after` は後に片付いた担当の課題（`issues_after` と同じ顔ぶれ。期間に限らない。マージと同じ時刻の課題はどちらにも入れない）の、マージに近いほうから 30 件まで。`issues` はその数。`numbers` は `andon metrics show` のプロファイルごとの節（§13）と同じ数え方で、`worked_minutes` は `outcome.json` の `worked_minutes` の中央値（無い課題は数えない）、`tokens` は内訳の `tokens` の 4 つの和の中央値（内訳の無い課題と、モデルの呼び出しの記録の無い内訳は数えない）、`gate` は課題の gate の記録（§7）の全部（`behind` の記録と `restack: true` の `fix` の記録を除く。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 8）と差し戻しの率（`fix` と `needs_human` の和 ÷ 記録）、`review_rounds` は課題を親に持つレビュアーの課題の数の中央値（0 も数える）。中央値は小数 2 桁で、件数が 0 なら `null`。前か後が 10 件に満たないときは、どちらの `numbers` も `null` にし、`short` に件数が足りないと書く（ほかは `null`）。数字は前後の課題の違いも拾うので、振り返りの担当は直しの見立ての材料として読み、数字だけで直しを戻す判定はしない。足してもバージョンは上げない（原則4） |
| `chief_of_staff` | 振り返りの期間の Chief of Staff のトークンの合計（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 17）。Chief of Staff には課題が無く `outcome.json` が無いので、ハーネスの役ごとの生の記録（§30 の `roles/chief-of-staff/<日付>.traces.jsonl`）のうち、期間が掛かる UTC の日付のファイルから、`andon metrics show` の内訳の節（§13）と同じに数える。`days` は1行以上読めた日付のファイルの数、`tokens` はその合計で、`days` が 0 なら `null`（記録が無いのと 0 を分ける）。生の記録は 30 日で消えるので、数えられるのは残っている日の分だけ。この出力は保存しないので、`andon retro patterns` が集め直した同じ数を `retro.json`（§21）に書いて、振り返りの課題のフォルダに残す。読めないファイルと行は `skipped` に1行ずつ。`--issue` では数えない（`days` が 0）。足してもバージョンは上げない（原則4） |
| `redacted` | 秘密の形に合って伏せた数 |
| `skipped` | 読めなかったもの（読めない記録・GitHub）。集めるのは止めない |

オーナーが打った文の規則（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 4・14 の 1）。読むのは Claude Code のセッションログ（`<CLAUDE_CONFIG_DIR か ~/.claude>/projects/*/<session>.jsonl`。期間より前に書き終わったファイルは開かない）だけ。Codex の記録（rollout）の user の文にはオーナーの印が無いので抜かない。

- **このプロジェクトのセッションだけ。** どの役・課題のセッションかは、起動の記録（§18）の `session` か、ログの行の `cwd`（プロジェクトの根は Chief of Staff、kanban の `issues/<id>/` と課題の `worktree` はその課題）で決める。どちらにも当たらないセッションは読まない。
- **抜く行**: `type` が `user`・`isSidechain`・`isMeta`・`isCompactSummary` が真でない・`origin.kind` が `human`・中身が文字列か text の block（道具の結果の block があれば抜かない）・時刻が期間の中。
- **除く行**: セッションの最初のオーナーの印の文（起動の最初のメッセージ）。包みのある文（先頭が `<hc from=`・`<news`・`<task-notification>`。貼った文の包み `<pasted_content …>` の内側も見る）。hc が子の端末の終わりと止まりを知らせる文（送り手の無い `<hc>` の直後に端末の address と、あれば名前を置き、続けて `exited (` か `is blocked (` を置く。例 `<hc>t9 build exited (exit 0). Read: hc read t9</hc>`）。hc はこの知らせをオーナーの印のまま打ち込む。知らせがいくつ並んでも外し、知らせの後ろにオーナーの文が続けば残す。照らすのは状態の語までで、`<hc>` で始まるだけのオーナーの文は外さない。hc のバージョンで知らせの形が変わると、また混ざる。Andon の command が端末の外から `hc send` した文（hc の包みが付かずオーナーの印になる）。dispatcher と gate は、担当・レビュアーへ送る文の先頭に送り手の印 `[dispatcher] `・`[gate] ` を置く（dispatcher.md §5 の「送り手の印」）。`andon issue resume` の最初のメッセージはハーネスのセッションの続きに入り、セッションの最初の文として外せないので、先頭に印 `[resume] ` を置く。`hc run` が template の本文と空行をその前に貼るので、印は文の頭か最後の段落の頭で照らす（オーナーが文の最後の段落の頭にこれらの印を偶然書くと、その文も外れる）。この印で照らし、文の意味は読まない。貼った文の包みの内側も見る。
- 文の意味は読まない。抜いた文はこの出力にだけ置き、PR には写さない（[ADR-0028](adr/0028-improvement-loop.md) 前提 7）。

秘密を伏せる: 出力の文字列を JSON に書き直す前の生の形で1つずつ、書いたあとの JSON にもう一度、秘密の形に合う所を `[REDACTED:<形の名前>]` に置き換える（鍵の名前に続く値は名前を残して値だけ）。形は秘密鍵の塊・Anthropic と OpenAI の API キー・GitHub のトークン・AWS のアクセスキー・Slack のトークン・Google の API キー・JWT・`Bearer` のトークン・`api_key`／`token`／`password` などの名前に続く値（値の長さは問わない）。一覧の正は `internal/redact/redact.go` で、ダイジェスト（§26）と共有する（検査は偽の値で `internal/retro/retro_test.go`）。多めに伏せる。伏せたあと JSON として読めなければ出さずに終了コード 1。

## 21. パターンの一覧（`retro.json`）

振り返りの課題の `library/retro.json`。振り返りの担当が、振り返りの入力（§20）から拾った繰り返し（パターン）と、前の直しごとの再発の数と見立てを書く（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 8 の「判定を書く」）。担当は手で書かず、`andon retro patterns <id> [--days N] <json|->` で書く（打てるのはその課題の担当の端末〈`agent` ＝ `HC_TERMINAL_ID`〉で、課題が `doing` のときだけ）。入力は `patterns` と `fixes` の2つだけで、残りの欄（`retro`・`at`・`since`・`until`・`days`・`previous_retro`・`chief_of_staff`）は command が書く。command は打った時刻から `--days`（既定 7。collect と同じ値を渡す）の入力を集め直し（GitHub も読む）、下の検査を全部通したときだけ書く。断るときは書かずに終了コード 1 と理由1行で、前の一覧はそのまま。書き直すたびに全体を書く。

```json
{"retro": "S-0050", "at": "2026-11-19T12:00:00Z", "since": "2026-11-12T12:00:00Z", "until": "2026-11-19T12:00:00Z", "days": 7,
 "previous_retro": {"issue": "S-0040", "done_at": "2026-11-18T09:30:00Z"},
 "patterns": [
   {"id": "p1", "summary": "PR のタイトルに課題番号が入り、オーナーが2回直した", "evidence": ["S-0012", "h-6f1c2d3e-0000-4000-8000-000000000001"],
    "level": "test", "action": "add", "target": {"kind": "project", "repo": "github.com/example/sample-site", "paths": ["tests/pr-title.sh"]},
    "effect": "タイトルに課題番号が入った PR が CI で落ちる", "risk": "タイトルの検査が、課題番号に似た語を誤って拾う", "decision": "fix", "reason": "テストで止められ、根拠が2件ある"},
   {"id": "p2", "summary": "見送りの理由が報告に無く、検収で2回戻した", "evidence": ["S-0012", "S-0015"],
    "level": "skill", "action": "change", "target": {"kind": "andon", "repo": "github.com/example/andon", "paths": ["package/skills/worker/SKILL.md"]},
    "not_upstream": "見送りの理由は文で、機械が確かめる値が無い", "effect": "報告の見送りに理由が付く", "risk": "worker skill が長くなる",
    "decision": "drop", "reason": "前の直しが2日前にマージされたばかりで、まだ効き目が分からない"}],
 "fixes": [{"issue": "S-0041", "recurred": 0, "view": "マージのあと 6 件片付き、再発は無い。残す"}],
 "chief_of_staff": {"days": 7, "tokens": {"input": 9000, "output": 410000, "cache_read": 52000000, "cache_write": 2100000}}}
```

| キー | 意味 |
|---|---|
| `retro`・`at`・`since`・`until`・`days` | command が書く。書いた振り返りの課題と、集めた入力の期間。`andon retro apply` は `until` と `days` で同じ期間を集め直す |
| `previous_retro` | command が書く。集めたときの前の振り返り（期間の終わりまでに片付いた振り返りの課題のうち最後。この課題自身は数えない） |
| `patterns[].id` | `p1`・`p2` …。一覧の中で一意。直す課題の依頼書から指す名前 |
| `patterns[].summary` | 何が何回起きたかの1行。直す課題のタイトルにもなる（`-` で始めない）。オーナーのコメントやオーナーが打った文の本文を写さない（[ADR-0028](adr/0028-improvement-loop.md) 前提 7） |
| `patterns[].evidence` | 根拠の id。入力（§20）の `issues[].id`・`summaries[].id`（課題）か `typed[].id`（オーナーが打った文。`h-…`） |
| `patterns[].level` | 直す先の段（[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 9。効き目の確かな順）。`design`＝設計・型（schema・command の照合・状態の定義）・`test`＝テスト・lint（gate の条件表を含む）・`check`＝決まった手順の確かめ（hook・command の中の確かめ）・`skill`＝skill・指針（プロファイル・手引き・`AGENTS.md`・`REVIEW.md`）・`text`＝文面（最後の手段） |
| `patterns[].action` | `add`（足す）・`change`（変える）・`remove`（削る。効いていない指示を消すのも直し） |
| `patterns[].target` | 直す先。`kind` は `andon`（Andon のパッケージ）か `project`（案件の repo のテスト・`AGENTS.md`・`REVIEW.md` など）。`repo` は `<host>/<owner>/<repo>`（`project` は必須でプロジェクトの `repos` の中。`andon` は持っていれば書く）。`paths` は repo の中の相対パス（1つ以上） |
| `patterns[].not_upstream` | 上の段（設計・テスト・確かめ）で止められない理由の1行。`level` が `skill` か `text` なら必須 |
| `patterns[].effect`・`risk` | 期待する効果とリスク。1行ずつ。期待する効果は直したあとの姿（どの入力でどう落ちるか・何が起きなくなるか）だけで、直し方は書かない（直し方は直す課題の担当が決める。案を残すならリスクの側に書く） |
| `patterns[].decision`・`reason` | `fix`（直す課題に切る）か `drop`（捨てる。持ち越さない）と、その理由の1行。`drop` の理由は中身だけで、数の都合を書かない。`fix` のパターンは優先の順に並べる（[ADR-0039](adr/0039-retro-scale-with-flow.md) 決めたこと 3） |
| `fixes[]` | 入力の `fixes[]`（前の振り返りが切った直しのうちマージから 14 日以内のもの）の全部に1件ずつ、過不足なく。`recurred` はマージのあとに同じパターンが起きた数で、入力の `recurred_before` に全文の束で見つけた再発を足したもの（`recurred_before` が `null` なら要約の束でも数える。[ADR-0039](adr/0039-retro-scale-with-flow.md) 決めたこと 6）、`view` は見立ての1行（残す・効き目の確かな段へ振り分け直す・効かなかった文を削る候補にする）。再発したものは、文を足さずに上の段か削る候補をパターンに出す（決めたこと 6） |
| `chief_of_staff` | command が書く。集め直した期間の Chief of Staff のトークン（§20 の `chief_of_staff` と同じ形と数え方）。collect の出力は保存しないので、生の記録（30 日で消える）が消えたあとも振り返りの課題のフォルダに数を残すために書く（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 17）。任意のキーで、前のバージョンが書いた `retro.json` には無い。前のバージョンの andon は、このキーを持つ `retro.json` を読めず、境目を片付いた時刻にする。足してもバージョンは上げない（原則4） |

command が断ること（`andon retro patterns` と `andon retro apply` の両方。[ADR-0028](adr/0028-improvement-loop.md) 決めたこと 8）:

- 根拠が別々の2件に満たないパターン。数える単位は課題（レビュアーの子の課題は親）と、オーナーが打った文はそのセッションを持つもの（担当とレビュアーのセッションはその課題、Chief of Staff のセッションはセッションごと）。同じ課題の中の2回・同じセッションの中の2回・課題とその課題の担当が打たれた文は、1件と数える（決めたこと 14 の 2）。
- 根拠が入力に無い id を指しているパターン。
- 根拠のどれも境目（§20 の `boundary`。前の振り返りが集めた時刻）より後でない（後に片付いた課題か、後に打たれた文が1件も無い）パターン（決めたこと 14 の 3）。前の振り返りが無ければ問わない。根拠は全文の束・要約の束・オーナーの文のどれの id でもよい。
- `level` が `skill` か `text` なのに `not_upstream` が無いパターン。
- 判定（`decision`）の無いパターン。`fix` の数は確かめない（[ADR-0039](adr/0039-retro-scale-with-flow.md) 決めたこと 1）。

`target.paths` が振り返り自身（`package/skills/retro`・`internal/retro` とその下）を指すパターンも断らない（[ADR-0039](adr/0039-retro-scale-with-flow.md) 決めたこと 12。Andon のバージョンが v0.0.x の間の決まりで、決めたこと 15）。`level` が `skill` か `text` なら `not_upstream` が要るのは、ほかの直す先と同じ。
- オーナーの課題になる `fix` のパターン（`target.kind` が `andon` で、`target.repo` が無いかプロジェクトの `repos` に無い）が2つ、同じ `summary` を持つ。2つ目が同じ問いのオーナーの課題になり、`apply` が1つ目を足したあとで断られるため（[ADR-0057](adr/0057-owner-issue-decision-or-hand-work.md) 決めたこと 11）。
- 形の誤り（知らないキー・空の文・改行・`project` の `repo` がプロジェクトの `repos` に無い）。`andon retro patterns` だけは、`fixes[]` が入力の前の直しと過不足なく合うかも確かめる（`apply` は GitHub を読まないので照らさない）。

確かめないこと: そのパターンが根拠の課題で本当に起きたか。見るのは、検収する Chief of Staff と、直す PR を読むレビュアーとオーナー。

**当てる**（`andon retro apply <id> [--dry-run]`。Chief of Staff が検収して打つ）: `retro.json` を読み、`until` と `days` の期間で入力を集め直して上の検査を通し（GitHub の PR は読まない。直す課題の repo の clone は、下の事実の行のために origin から取り直す）、`fix` のパターンごとに、一覧の順に課題を1件 `kanban add` する。足す課題の `parent` は振り返りの課題（§20 が前の直しを見分ける印）、タイトルは `summary`、`repo` は `target.repo`。依頼書には、要約・直す先（段・足すか変えるか削るか・repo と paths と、直す先が Andon の repo なら、paths に当たる同じ決まりを写した所のうち paths に無いもの。Andon の repo の直しは、`target.kind` が `andon` のものと、同じ一覧の `kind: andon` が `repo` に書いた repo への `kind: project` のもの。組の表は `internal/retro/related.go`）・上の段で止められない理由・期待する効果・リスク・完了条件・守ること（改善の PR の決まり）・レビューの行（「レビュー: Review: off でも、PR を出す前に commit して andon issue report を打ち、出た見込みに従う。差分がレベル B・C なら gate がレビューを求めるので、worker skill の §4 を Review: on と同じに通す。差分がレベル A なら、andon issue review-request が断るので §7 へ進む」。差分のレベルは apply の時点では分からないので、条件つきで書く）・根拠（課題はタイトルと片付いた時刻と PR と、その下の字下げした1行に、課題の `report.md`・日報〈`library/journal.md`〉・レビュアーの子〈`<id>-r<回>`〉の `report.md` と `library/findings.json` のうち在るものの絶対パス。オーナーが打った文は id と役と時刻だけ。どちらも本文は写さない）・PR の本文に書いてよい根拠の PR・辿り方を書く。直す課題（`who: worker`）の依頼書には、`target.paths` と、`summary`・`not_upstream`・`effect`・`risk` の文が名指すパス（`/` を含む語。選び方は §15 の `andon triage apply` と同じで、`target.paths` は根の直下のファイルも照らす）を、`target.repo` の既定の branch を apply の時点で origin から取り直した commit で確かめ（`--dry-run` と本当の apply の間に既定の branch が進めば、行も変わる）、無いパスの事実の行（「無い」と「根からは無い」。行の形と、repo のファイルの名前を写さない決まりは `andon triage apply` と同じ）をレビューの行の下に載せる。`target.paths` のうちパスの形で照らせない名前（空白・glob・`.` や `..` の段・URL・絶対パスを含むものなど）は、黙って落とさず「パスの形でないので照らしていない」の行にする。名指したパスが全部在り、照らせない名前も無ければ何も載せない。出どころより後の変更は照らさない。既定の branch の commit を取れない（clone が無い・origin を読めない・origin が 60 秒の内に答えない）か木を読めない repo では、事実の行を足さず、確かめられなかった理由を 1 行で書く（理由の中の clone の置き場は「<repo> の clone」と書き、セルのパスを書かない）。apply は止まらず、判定と足す課題の数は変わらない。`target.kind` が `andon` で、`target.repo` が無いかプロジェクトの `repos` に無ければ、直す課題ではなくオーナーの課題（`who: person`。タイトルは「Andon へ伝えるか: <summary>」）にする（決めたこと 2）。オーナーの課題は、`andon issue ask --new`（§5）と同じ関数で、問いと一緒に足す（[ADR-0057](adr/0057-owner-issue-decision-or-hand-work.md) 決めたこと 11）。タイトルと依頼書は上のまま（依頼書には推奨案の1行を足す）。問いは `kind` が `promise`、`question` がタイトルと同じ文、`options` が「Andon のメンテナーへ伝える」（推奨案）と「捨てる」、`facts` の先頭が `<振り返りの id>/library/retro.json のパターン <id>`、`from` が `retro`。オーナーの課題には、`who: person` と同じ `kanban set` で、決まった理由「振り返りの直しの提案で、答えを待って止まる仕事が無い」の予約キー `later`（§2）を書く（答えを待って止まる仕事が無いので置いておく。[ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 10）。まだ足していないオーナーの課題があるとき、`apply` を打った端末が `config.yaml` の `chief_of_staff` でなければ、kanban にも記録にも手を入れずに断る。`profile` は書かない（起動する前に Chief of Staff が切る決まりで書く）。担当の課題には予約キー（§2）を既定で書く（§2 の「command が足す担当の課題」）。`--dry-run` は足す課題（オーナーの課題は、置く問いの JSON〈§5〉を `question` に持つ）と捨てるパターンを JSON で出すだけで、kanban にも記録にも書かない（直す課題の repo の clone の `refs/remotes/origin/<既定の branch>` だけは、事実の行のために取り直す）。

当てた記録は振り返りの課題の `library/retro-applied.json`（書き手は `andon retro apply`。読むのはオーナーと Chief of Staff で、機械は判定に使わないので schema は持たない）。`retro`・`applied_at`・`complete`（全部を足したら `true`）・`issues[]`（`pattern`・`issue`・`who`〈`worker` か `person`〉・`title`）・`dropped[]`（`pattern`・`reason`）。1件足すたびに書き直すので、途中で kanban の CLI が落ちても足した分が残り、打ち直すと残りから続ける。kanban add のあと記録の保存で落ちたときは、足した課題が記録に無い。打ち直しは、この振り返りを parent に持つ同じタイトルの課題が kanban にあれば足さずに記録へ写すので、同じ課題を重ねて足さない。見つけた課題がオーナーの課題で、`who: person` か問いが無ければ（前の回が課題を足したあと、問いを置く前に落ちた）、課題を足さずに無い方だけを置く。`who: person` は印 `later` と同じ `kanban set` で書く。問いはあるのに控えの `library/questions/1.json` が無ければ（`kanban ask` のあと控えを書く前に落ちた）、問いは足さずに控えだけを書き直す。同じ振り返りを当てる `andon retro apply` は1本ずつで、ほかの apply が `library/retro-applied.json.lock` を持っている間は kanban を照らす前に断る（`--dry-run` は書かないので取らない）。`complete` が `true` なら断る（当て済み）。

## 22. kanban の行（`log.jsonl`）

`projects/<slug>/kanban/log.jsonl`。kanban の CLI が kanban を変えるたびに1行（JSON Lines）を足す。書き手は `kanban` だけで、追記だけ。読み手は dispatcher（通知の元・結果の記録の実働・オーナーの手直し）・`andon issue`（stop-check・gate のあとのマージ）・`andon issue gate`（予約キーを Chief of Staff が書いたかの照合）・`andon metrics show`・`andon retro collect`。形の正は `schema/ledger/log.v3.schema.json`（[ADR-0034](adr/0034-prevention-before-tests.md) 決めたこと 7）で、どのコマンドが何を書くかの説明は [ledger.md](ledger.md) の `log.jsonl` の節。

行の形は4つで、キーで見分ける。`config` があれば config の行、`routine` があればルーチンの行、`migrate` があれば移した行、どれも無ければ課題の行。

```json
{"at": "2026-11-02T10:03:00Z", "by": "terminal:t3", "id": "S-0012", "change": {"status": "doing", "agent": "t3", "branch": "sample-site/S-0012-add-the-button"}}
```

```json
{"at": "2026-11-02T10:05:00Z", "by": "terminal:dispatcher", "id": "S-0012", "change": {"question": 1, "status": "open"}}
```

```json
{"at": "2026-11-02T09:00:00Z", "by": "terminal:t2", "config": {"chief_of_staff": "t2"}}
```

```json
{"at": "2026-11-03T00:00:00Z", "by": "routine:triage", "routine": "triage", "fired": "S-0013"}
```

```json
{"at": "2026-11-06T00:00:00Z", "by": "terminal:t5", "migrate": {"from": ".flightdeck", "ids": {"S-5": "S-0005"}}}
```

| 行 | キー | 意味 |
|---|---|---|
| どれも | `at` | 書いた時刻（UTC。`YYYY-MM-DDTHH:MM:SSZ`） |
| どれも | `by` | 書いた端末（`terminal:<HC_TERMINAL_ID>`。dispatcher は `terminal:dispatcher`）。端末の外では利用者の名前、それも無ければ `unknown`。ルーチンの行は `routine:<名前>` |
| 課題 | `id` | 課題の id。4 桁に揃える前の行は短い id（`S-5`）のまま。読み手は 4 桁に揃えて読む |
| 課題 | `change` | 変えたキーと新しい値（文字列・文字列の並び・消したキーは `null`）。`kanban set` はどのキーもこの形で書く。ほかに、`add`（`kanban add` のタイトル）・`report`（`write` か `append`）・`question`（問いの番号。`status` は `open`・`answered`・`received`）・`forced`（`--force` か `--past` で越えた問いの番号。`status` と一緒）・`freedBy`（`kanban done` で `queued` から出した課題。`status` と一緒） |
| config | `config` | `kanban config set` が変えたキーと新しい値（消したら `null`）。2026-11-06 より前の行は `coordinator`。`kanban phase` は `phases.<id>` に行の `title` を書き、`kanban phase rm` で消した行は `null` |
| ルーチン | `routine`・`fired`・`skipped` | ルーチンの名前と、足した課題の id（`fired`）か足さなかった理由（`skipped`。`paused`・`open`）。どちらか一方 |
| 移した | `migrate` | `kanban migrate` が移した元のフォルダの名前（`from`）と、改めた id（`ids`。古い id → 新しい id） |

- 知らないキーは書かない（`additionalProperties: false`）。読み手は読めない行を飛ばす。キーを足すのは ledger.md と `schema/ledger/log.v3.schema.json` を同じ PR で直す。
- ルーチンのファイル `routines/<name>.yaml` に、Andon が読む欄 `idle_hours`（1 以上の整数。時間）を書ける。kanban の CLI は読まない（ルーチンの schema はほかのキーを許して残す）。書いたルーチンは、枠が空いたままの回に、ルーチンの行のうち `fired` のあるいちばん新しい行の `at` から `idle_hours` 時間以上たっていれば（1 度も足していなければすぐ）dispatcher が撃つ。値が 1 以上の整数でなければ欄が無いものとして扱う（[dispatcher.md](dispatcher.md) §2.13。[ADR-0047](adr/0047-idle-slots-run-upkeep.md) 決めたこと 9）。
- 本物の `kanban` に全部の形の行を書かせて schema に通すのは `cmd/kanban` のテスト（`TestLogAndReadyFitTheLedgerSchemas`）。Go のテストが手で書く `log.jsonl` は、補助 `internal/ledger/ledgertest` の `Log` を通して書く。補助は行が schema に合わなければテストを落とす。読めない行の扱いを確かめるテストだけは、補助を通さずに書く。

## 23. 引き取れる課題（`kanban ready --json` の出力）

`kanban ready --json` が出す課題の並び。`todo` か `queued` で、`after` が全部済み、`not_before` が先でない課題を、`issue.yaml` の値に `id`（フォルダの名前）を足した形で並べる。読めない課題は並べない。読み手は dispatcher（ready の差を通知 `ready` にする。オーナーの課題とレビュアーの子課題は除く）と `andon issue start`（起動してよいかの照合）。形の正は `schema/ledger/ready.v3.schema.json`（[ADR-0034](adr/0034-prevention-before-tests.md) 決めたこと 7）。

```json
[{"id": "S-0013", "title": "Add the button", "status": "todo", "repo": "github.com/example/sample-site", "profile": "claude",
  "created": "2026-11-02T10:00:00Z", "updated": "2026-11-02T10:00:00Z"},
 {"id": "S-0014", "title": "Decide the copy", "status": "queued", "who": "person", "after": ["S-0012"], "review": "on"}]
```

- 課題の項目は `schema/ledger/issue.v3.schema.json` の項目の写しで、`id` と `status` が必須、`status` は `todo` か `queued` に絞る。写しが issue.v3 とずれないことは `cmd/kanban` のテスト（`TestReadySchemaCopiesTheIssueSchema`）が見る。kanban の形式に倣い、知らないキー（Andon の予約キー〈§2〉を含む）は許す。
- 本物の出力を schema に通すのは §22 と同じ `cmd/kanban` のテスト。Go のテストが偽の `kanban` に返させる ready は、補助 `internal/ledger/ledgertest` の `Ready` を通して書く。

## 24. 走らせた記録（`runs/<n>.json`）

担当が証拠として走らせた command の記録（[ADR-0035](adr/0035-pstack-correct-and-verification-skill.md) 決めたこと 2・8・11）。担当の課題の `library/runs/<n>.json` に記録1件、同じ番号の `library/runs/<n>.log` に出力を置く。書き手は `andon issue record <id> [--expect pass|fail] -- <command> [<arg>…]` だけで、担当は手で書かない。報告の `acceptance[]` の行は `run` にこの `id` を書いて記録を指す（§4）。

`andon issue record` のすること:

- `doing` の課題にだけ打てる（§4 の移り方の守り）。打てるのはその課題の担当の端末に限らない（長い検査を `hc run --bg` の端末で撮れるように）。
- 課題の `worktree`（無ければ今のディレクトリ）で、`--` のあとの command を shell を通さずに走らせる。パイプなどが要るときは `-- bash -c '…'` と書く。標準入力は渡さない。
- 標準出力と標準エラーを1つにまとめ、端末へ流しながら `runs/<n>.log` に残す。1 MiB を超えたら終わりの側を残し、ログの先頭に切った量の1行を置く。
- repo のある課題では、走らせる前の `HEAD` と、commit していない変更の有無（`git status --porcelain`。追跡していないファイルも数え、無視するファイルは数えない）を記録する。
- 記録は、終了コードが期待と違っても書く。期待（`pass` は終了コード 0、`fail` は 1〜125）と違えば終了コード 1 と理由1行で終わる。`fail` を期待して 1〜125 で落ちても、出力に go test のビルドかセットアップの失敗の行（行の頭の `FAIL	<package> [build failed]` か `[setup failed]`）があれば、狙った検査で落ちていないので、記録を書いたうえで終了コード 1 と理由1行で終わる（下の「見分け」）。command を起動できない（無い command・打ち間違い）ときは、落ちた記録にせず何も書かずに終了コード 1。使い方の誤りは 2。`--` のあとに空の引数が1つでもあれば、走らせる前に使い方の誤りとして断る（記録の `command` の要素は空でない）。
- 番号 `n` は、`runs/` にある記録と出力の最大 ＋ 1。出力のファイルを排他で作って番号を取るので、同じ課題で並べて打っても重ならない。記録は書き足すだけで、前の記録を書き直さない。`finish` でも消さない。

```json
{"id": 3, "command": ["go", "test", "./internal/issue/", "-run", "TestRecord"],
 "expect": "pass", "exit_code": 0,
 "commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "dirty": false,
 "started_at": "2026-11-20T09:12:03Z", "finished_at": "2026-11-20T09:12:41Z",
 "output": "runs/3.log", "output_bytes": 1824, "truncated": false}
```

| キー | 要るか | 意味 |
|---|---|---|
| `id` | 必須 | 記録の番号 `n`（1 以上）。課題の中で一意。`acceptance[].run` から指す名前 |
| `command` | 必須 | `--` のあとに渡した command と引数（1つ以上。空の引数は無い） |
| `expect` | 必須 | `pass`（終了コード 0 を期待する。既定）か `fail`（1〜125 を期待する。誤りを戻すと検査が落ちることを示す記録。決めたこと 8） |
| `exit_code` | 必須 | command の終了コード。signal で終わったら `-1` |
| `commit` | repo のある課題では必須（schema では任意。書くのは `andon issue record`）。repo の無い課題では書かない | 走らせる前の worktree の `HEAD`（40桁・小文字） |
| `dirty` | `commit` があるときだけ、必ず書く | 走らせる前に commit していない変更があったか（`git status --porcelain` が空でない。git が無視するものは数えない。yomiyasu の記録の `.yomiyasu/` は、yomiyasu がフォルダを作るときに中に置く `.gitignore` で外れる）。`pass` を期待する記録は、`false` のものだけが証拠になる。`fail` を期待する記録は、誤りを戻した木で撮るので `true` でよい（決めたこと 11） |
| `started_at`・`finished_at` | 必須 | 始めた時刻と終わった時刻（UTC） |
| `output` | 必須 | 出力の置き場。`library/` からの相対で、`runs/<id>.log` |
| `output_bytes` | 必須 | command が書いた出力の全体のバイト数（切る前） |
| `truncated` | 必須 | 上限を超えて先頭を切ったか |

- `fail` の期待に合うのは、検査が落ちたことを示す終了コード 1〜125 だけで、検査が動いていない終了コード（command が見つからない 127・実行できない 126・signal で止まった `-1` と、shell が子の signal を写す 128 以上）は合わない（`internal/contract` の `Run.Met`）。1〜125 にも道具そのものの誤り（`grep` の読めないファイルの 2・`timeout` の時間切れの 124 など）が残るので、狙った誤りで落ちたかは記録の出力を読んで見分ける。ただし go test のビルドかセットアップの失敗は、出力の行で機械が見分ける（`internal/contract` の `BuildFailed`。`andon issue record`・`andon issue submit`・gate が同じ見分けを使う）。1 回に複数のパッケージを走らせ、1 つがビルドで、別の 1 つが狙った検査で落ちた記録も、期待どおりと数えない（狙いのパッケージだけを走らせて撮り直す）。Go 以外の道具のビルドの失敗は見分けない。
- 記録は担当が手でも書けるので、強さは `report.json` と同じ自己申告（決めたこと 2 の「受け入れること」）。減るのは「走らせずに pass と書く」ことで、出力が残るので Chief of Staff・オーナー・振り返りが後から読める。
- `andon issue submit` と gate は、`acceptance[]` の行のうち `run` のあるものだけ、指す記録を確かめる（決めたこと 2・11。`internal/contract` の `CheckRuns`）。断るのは4通り: 記録か出力（`runs/<n>.log`）が無い・読めない／終了コードが記録の `expect` と違う／`fail` を期待する記録の出力に go test のビルドかセットアップの失敗の行がある／`pass` を期待する記録が `dirty: true`。`fail` を期待する記録は `dirty: true` でよい。`andon issue submit` は終了コード 1 と、行ごとの理由を1行にまとめて返し、`review` にしない。gate は `fix` を返す（§7）。
- 記録の `commit` が head と違う（レビューや CI の直しで head が進んだ）のは断らない。gate が記録の `acceptance.stale_runs` に出すだけ（§7）。`run` の無い行（CI の検査の名前・画面の添付の URL・`manual`）は今までどおり通る。

## 25. オーナー待ち（`andon waiting list --json` の出力）

`andon waiting list [--json] [--project <slug>]` が、オーナーが動くまで先へ進まないもの（オーナー待ち）と並行の枠を数えて出す（[ADR-0042](adr/0042-owner-waits-do-not-stop-the-line.md) 決めたこと 8・9）。**読むだけで、何も書かない・保存しない**。置き場は無い（標準出力だけ）。数える式はこの command だけが持ち、Chief of Staff が枠を数えるときも、問いを出す順を決めるときも、オーナーのペインが一覧を描くときも、この出力を使う（決めたこと 14）。`--json` を付けない出力は同じ中身を人が読む行で出し、機械は読まない。

読むもの: kanban の `config.yaml`（`columns`・`timezone`・`chief_of_staff`）・`issues/<id>/issue.yaml`・`questions.yaml`・手作業の行の課題の依頼書（`issues/<id>/brief.md`）・`log.jsonl`（課題が最後に `review` へ動いた行と、`merge`・`later`・`later_until` を最後に書いた行の `by`、`chief_of_staff` の config の行）と、課題の `library/` の `report.json`（`commit`・`pr`）・gate の記録（今の head の `library/gate/<head>.json`）・問いの JSON（`library/questions/<n>.json` の `from`・`facts`・`kind`）・予約の控え（`library/reserved.json`。下の「予約済み」）と、`project.json` の `chief_of_staff.parallel`（作者の照合は通さずファイルを読む。読めない・形が違えば上限 2 で数え、理由を標準エラーに1行出す）。GitHub は読まず、git も呼ばない。kanban の CLI は数えるのには使わず、`--project` も `KANBAN_ROOT` も無いときに kanban の根を聞く（`kanban root`）だけである。

```json
{"version": 1, "at": "2026-11-21T10:00:00Z", "project": "sample-site",
 "slots": {"limit": 4, "working": 3, "waiting": 2, "behind": 1, "reserved": 1, "free": 1},
 "items": [
   {"kind": "merge", "id": "S-0021", "title": "名指しの口を足す", "since": "2026-11-21T04:43:35Z",
    "question": "S-0021#1", "pr": "https://github.com/example/sample-site/pull/41",
    "reason": "delegation: merge=B < tier C", "holds": ["S-0022", "S-0023"], "call": true},
   {"kind": "decision", "id": "S-0030", "title": "書き出しの形を決める", "since": "2026-11-21T02:12:13Z",
    "question": "S-0030#1", "ask": {"kind": "users", "question": "書き出しは CSV だけにするか", "facts": ["依頼書の「やること」"],
     "options": [{"label": "CSV だけ", "pick": true}, {"label": "Excel も"}]}, "answerable": true, "holds": [], "call": true},
   {"kind": "task", "id": "S-0031", "title": "image を焼き直す", "since": "2026-11-21T08:55:43Z",
    "reason": "ホストで image を焼き直す",
    "steps": "手順: ホストで bin/bootstrap rebuild を打つ。手順の詳しい所は https://github.com/example/sample-site/blob/main/docs/operate.md にある。\n終わった見え方: セルの andon version が新しいバージョンを出す。",
    "links": ["https://github.com/example/sample-site/blob/main/docs/operate.md"], "holds": [], "call": true},
   {"kind": "decision", "id": "S-0032", "title": "公開の範囲を決める", "since": "2026-11-20T09:00:00Z",
    "question": "S-0032#1", "ask": {"kind": "business", "question": "公開を次のリリースに回すか",
     "options": [{"label": "次のリリースに回す", "pick": true}, {"label": "今のリリースで出す"}]}, "answerable": true, "holds": [],
    "call": false, "later": "急がない。次のリリースで決めればよい", "later_until": "2026-12-01"}]}
```

オーナー待ちは 3 種で、今の head について決め終えたものだけを数える。`done`（`columns` の最後の列）の課題は数えない。

| `kind` | 数えるもの | `since` |
|---|---|---|
| `merge`（マージの依頼） | 課題が `review` にいて、次のどれか。1 つ目は、今の head（`report.json` の `commit`）について gate が出した問い（問いの JSON の `from: gate`）が `open` のまま。どの head の問いかは、事実の gate の記録の行から読む（読めない問いは今の head の問いとして数える）。2 つ目は、今の head の gate の記録が、課題が最後に `review` へ動いたあとに書かれて `approve` で、課題が `merge: auto` でないか、`merge: auto` を最後に書いたのが Chief of Staff の端末でない（§2 の履歴の照合）。3 つ目は、Chief Engineer の課題（`profile: chief-engineer`）で `report.json` に `pr` がある。今の head の gate の記録が `merged: true` の課題は数えない。課題1件に1行 | 1 つ目は問いの `asked`、2 つ目は gate の記録の `at`、3 つ目は最後に `review` へ動いた時刻 |
| `decision`（判断） | 2 つある。1 つ目は、灯りの種類（`business`・`users`・`promise`・`irreversible`・`line`）の問いが `open` で、出したのが gate でない。問い1件に1行。2 つ目は、オーナーの課題（`who: person`）で、起動できる（`todo` か `queued`）か `doing` にいて、灯りの種類の問いを1つも持たず（`scope` と種類の無い問いは数えない）、印 `only_owner`（§2）も無い。課題1件に1行で、`question` と `ask` を持たず、`answerable` は `false`、`reason` に直す 1 手を書く。どちらも、オーナーの課題は `after` の相手が全部 `done` になるまで出さない。`not_before` の日付では隠さない | 1 つ目は問いの `asked`、2 つ目は課題の `created` |
| `task`（手作業） | 印 `only_owner` を持つオーナーの課題で、起動できる（`todo` か `queued` で、`after` の相手が全部 `done`、`not_before` の日を過ぎた）か `doing` にいて、`open` か `answered` の問いを持たない | 課題の `created` |

- オーナーの課題は、問いを持つ判断か、印 `only_owner` を持つ手作業のどちらかの形で作る。どちらでもない課題は作り方の誤りで、判断の 2 つ目の行にして灯す。灯りの種類の問いが全部受け取られたオーナーの課題は、印が無ければどの行にも出さない（片付けるのは Chief of Staff）。人が読む出力は、判断の 2 つ目の行に、直す 1 手を 2 つ並べて出す（判断なら `andon issue ask <id> -`、手作業なら `kanban set <id> only_owner="<理由>"`。[ADR-0057](adr/0057-owner-issue-decision-or-hand-work.md) 決めたこと 2・4・5）。
- **呼んでいるものと置いてあるもの**（[ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 2〜6）: どの行にも `call` を出す。`call` が真の行は、オーナーを今呼んでいる（行燈を灯す）。偽の行は置いてあり、オーナーはいつでも読んで答えられるが、行燈を灯さない。`call` は行ごとに上から順に決める。
  1. マージの依頼は、予約済み（下の「予約済み」。`reserved` を持つ行）なら `false`、それ以外は `true`（[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 13 の 2026-12-05 の追記）。行の gate の問いが予約の時刻より後に出たもの（取り込んだ head で gate が判定できなかった・dispatcher がマージできなかったなど）でも、予約済みなら `false`。その問いは dispatcher の通知 `asked`（§6）で Chief of Staff に届く。
  2. 判断の 2 つ目（問いも印 `only_owner` も無いオーナーの課題）は `true`。
  3. 行の課題が置いておける課題（§2 の `later`。オーナーの課題か `todo`・`queued` の課題で、信じる印 `later` を持つ）でなければ `true`。
  4. `later_until` があり、照合が外れたか、形が違うか、その日（`config.yaml` の `timezone`。無ければ UTC）が来ていれば `true`。`later_until` が無くても、最後に消したのがその時点の Chief of Staff でなければ `true`。
  5. 行の `holds` に、置いておける課題でない課題があれば `true`。相手の印と状態だけを読み、相手の行の `call` は読まない。止め（§2 の `hold`）で入った課題も同じに見る。止められるのは `review` の担当の課題なので、PR を止めている判断は印があっても呼ぶ。
  6. それ以外は `false`。

  手作業も同じ規則で、印の無い手作業は `call` が真になる。並行の枠の数え方と、行を出すか出さないかの条件（`after` と `not_before`）は、印で変わらない。
- `answered` の問い（答えが書かれて担当がまだ受け取っていない）と、`scope` の問い（Chief of Staff が答える）は数えない。`doing` の課題は、gate の問いが開いていてもマージの依頼に数えない（その問いは dispatcher が 1 分以内に閉じる。[ADR-0083](adr/0083-gate-question-ends-with-review.md) 決めたこと 4）。担当が head を変えずに `review` へ戻ってから gate が決めるまでの間は、前の `review` の行の問いが開いたままなので、マージの依頼が出続ける。
- **Chief of Staff が止めた課題**（§2 の `hold`。[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 11）: どの形（gate の問い・approve・Chief Engineer の文書の PR）でもマージの依頼に出さない。止めた理由の課題の行があれば、その `holds` に止めた課題（とその後ろで `after` で待つもの）を数える。枠では、担当の課題ならオーナー待ち（`slots.waiting`）に数える。値が空でも、最後に消したのがこの課題の担当かそのレビュアーの端末なら止めているものとして数える。止めの読み方は gate と同じ（`internal/ledger` の `HoldOf`）。オーナーが理由の課題の問いに答えたあと（答えを担当が受け取り、Chief of Staff が `andon issue unhold` で外すまで）は、止めた課題はどの行にも出ず、枠ではオーナー待ちのまま数える（[ADR-0057](adr/0057-owner-issue-decision-or-hand-work.md) 事実 19 の、答えから外すまでの間の出し方）。理由の課題が done になれば、dispatcher が通知 `hold`（§6）で Chief of Staff に外し忘れを知らせる。
- **予約済み**（[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 13）: オーナーが PR のマージを予約（GitHub の自動マージ）していると、dispatcher は予約が生きている間、課題の `library/reserved.json` に予約の控え `{"at": "<予約の時刻>", "waiting": "<列で待っているもの>"}` を置き、予約が無くなれば消す（書き手は dispatcher だけ。dispatcher.md §2.7 の「予約と列を守る」）。控えを読むのは andon の中の dispatcher とこの command だけなので schema にしない（settle の記録と同じ）。`at` は GitHub の `enabledAt`、`waiting` は `order`（同じ repo の順が前の PR を待つ）・`checks`（取り込んだか追いついた head の検査と gate を待つ）・`main`（既定の branch の先頭の必須の checks が落ちていて待つ）・`conflict`（衝突していて取り込めない）のどれかで、列の待つ上限を過ぎたときは無い。ruleset を読めて仕組みが働かない repo（contract.md §7 の「仕組みが働く repo」でない repo）では、dispatcher が取り込みを打たないので、`conflict` のときだけ書き、ほかのときは無い。ruleset が読めない読みでは、前の読みの `waiting` をそのまま残す。控えのある課題は、`review` にいて止められていなければ予約済みとする。マージの依頼の行は消さずに `reserved`（`at` を UTC に直したものと `waiting`）を付け、dispatcher が自分でマージする approve と、取り込んだ head を gate がまだ判定していない間（問いも今の回の approve の記録も無い）も、行を出す（そのときの `since` は予約の時刻）。gate の記録がマージ済みなら、残った控えは読まず行も出さない。予約済みの行は `call` が偽で（上の決め方の 1）、オーナーを呼ばない。行燈・Herdr App のボードのマージの印・ダイジェストの呼んでいるもの・Chief of Staff が返事で聞く行のどれにも出ず、パネルとダイジェストは置いてあるものと分けて「予約済み」の見出しの下に出す。枠では `slots.waiting` にも `slots.working` にも数えず `slots.reserved` に数えるので、起動できる空きは変わらない。灯りの種類の問いが開いている課題は、判断の行があるのでオーナー待ちのまま数える。控えが読めない・`at` が時刻として読めないときは予約済みとせず、今までどおりオーナー待ちに数え、行は呼ぶ。`waiting` が上の 4 つでなければ落とす。`review` にいない課題の控えは、dispatcher が止まっていて消されていない古いものなので読まない。人が読む出力は、枠の行に「予約済み N」を（あるときだけ）、行に予約の時刻と待っているものを書き、予約済みの行は置いてあるものと分けて「予約済み N 件」の見出しの下に並べる。
- 委譲は読み直さない。approve のあと dispatcher が自動でマージする途中の課題は数えない。委譲が gate のあとに変わっていれば、dispatcher がマージの直前に断って gate の問いを出すので、次の読みで 1 つ目として数えられる。オーナーがマージしてから dispatcher が片付けるまでの 1 分ほどは一覧に残る。

| キー | 意味 |
|---|---|
| `version` | 出力の形のバージョン。今は 1 |
| `at` | 数えた時刻（UTC） |
| `project` | プロジェクトの slug（kanban の根のディレクトリの名前） |
| `slots.limit` | `project.json` の `chief_of_staff.parallel`。無ければ 2 |
| `slots.waiting` | `doing` か `review` の担当の課題（レビュアーの子課題〈`<id>-r<k>`・`profile` が `-review` で終わる〉・Chief Engineer の課題・オーナーの課題を除く）のうち、`items` に `decision` の行か、`reserved` を持たない `merge` の行があるものか、Chief of Staff が止めているものの数 |
| `slots.behind` | 同じ課題のうち、`review` にいて、今の head（`report.json` の `commit`）に今の `review` の回（課題が最後に `review` に入った時刻から）の gate の記録があり、判定が `behind`（前の PR 待ち）のものと、予約キー `stacked_on`・`stacked_base` が信じられる積んだ課題で今の回の gate の記録がまだ無いもの（gate がまだ判定していないか、判定できずに dispatcher が記録を書かずに前の PR 待ちに置いた。積んだ課題の gate は approve も needs_human も出さず、`fix` なら記録が書かれて `working` に戻る）の数。`waiting` にも `working` にも数えない。`items` に行を足さない。キーを足しただけなので出力のバージョンは 1 のまま（古い読み手は読まない。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 10） |
| `slots.reserved` | 同じ課題のうち、`waiting` に数えないもので、予約済み（上の「予約済み」）のものの数。予約済みの課題はいつも `reserved` を持つ `merge` の行を持つ。`working` にも数えないので `free` は変わらない。キーを足しただけなので出力のバージョンは 1 のまま（古い読み手は読まない。`behind` と同じ足し方。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 13） |
| `slots.working` | 同じ課題のうち、残りの数（オーナー待ちでも予約済みでも前の PR 待ちでもないもの） |
| `slots.free` | `limit` から `working` を引いた数で、0 より小さくしない。`waiting` がいくつでも変わらない（[ADR-0065](adr/0065-owner-waits-never-stop-launch.md) 決めたこと 4）。Chief of Staff は 1 以上ならその数まで起動する |
| `stackable[]` | 積んで起動できる課題（`andon issue start` が前の課題の PR の branch の上に積んで起動する。§8）。`{id, on}` の並びで、`on` は積む先の前の課題。条件は、`queued` の担当の課題（Chief Engineer・オーナー・レビュアーの課題でない、`repo` があり、止められていない、`not_before` が来た）で、`after` の済んでいない相手がちょうど 1 つ残り、その前の課題が同じ `repo` の担当の課題で、`review` にいて、止められておらず、`report.json` に `pr` と `commit` があり、その `commit` に今の `review` の回の gate の記録があって、判定が `approve`・`needs_human`・`behind` のどれかであること。加えて、`andon issue start` が起動を断る、Chief Engineer の文書の PR が main に入る前の課題（§8 の起動の確かめと同じ決まりで、その文書から切った課題。Chief Engineer の課題が `done` でないか、`done` で `report.json` に文書の `pr` があり、`library/outcome.json` の `result` が `merged` でない）は出さない。決められないとき（読めない `issue.yaml` がある・Chief Engineer の課題の `report.json` が読めない・課題の依頼書が読めないか 1 MiB を超える）も出さず、`issue.yaml` のほかは理由を stderr の warn に出す。GitHub と origin は読まないので、片付けたあとにマージされた文書の PR を待ち終えたかと、前の課題の PR が open で head が同じかは `andon issue start` が確かめる。積める課題が無ければ空の並び。command は必ず出すが、schema では必須にしない（前のバージョンの出力を読むため。出力のバージョンは 1 のまま。[ADR-0067](adr/0067-stacked-start.md) 決めたこと 6） |
| `items[]` | オーナー待ちの行。`call` が真の行が先で、`holds` の数の多い順、同じなら `since` の古い順。そのあとに `call` が偽の行を `since` の古い順に並べる。Chief Engineer の文書の PR とオーナーの課題は、行には出るが枠には数えない |
| `items[].question` | `merge` の 1 つ目は gate の問い、`decision` の 1 つ目はその問い（`<id>#<n>`）。`decision` の 2 つ目は持たない |
| `items[].pr` | `report.json` の `pr`（`merge` の行で、あれば） |
| `items[].reason` | 人が読む理由。`merge` の 1 つ目は gate の記録の `reasons`（無ければ問いの文）、2 つ目と 3 つ目は待つわけの1文。`decision` の 2 つ目は問いが置かれていないことと直す 1 手。`task` は印 `only_owner` の値の 1 行目 |
| `items[].ask` | `decision` の行の問いの JSON（§5）の写し。問いの JSON が無い・形が違う問いは `ask` を持たない |
| `items[].steps` | `task` の行だけ。オーナーが手作業を終えるための手順として、課題の依頼書（`issues/<id>/brief.md`）の本文を運ぶ。前後の空白を除き、改行は LF にする。手順の部分を切り出さず本文を丸ごと運ぶ（依頼書の形は課題ごとに違う）。6000 文字を超えた分は落とし、末尾に `…（続きは依頼書）` を付ける。依頼書が無い・普通のファイルでない（FIFO や装置を指す symlink は、読むと止まるので読まない。見てから開くまでに差し替えられても止まらないよう、書き手を待たずに開いてから、開いたものを見る）・読めない・UTF-8 でない・空なら持たない。1 MiB を超えた分は読まない |
| `items[].links` | `task` の行だけ。依頼書の本文全体（切る前）に出てくる `http://`・`https://` の URL を、出てくる順に重ねずに並べる。URL は印字できる ASCII の続きで、空白・日本語の文字・山括弧・引用符・バッククォートで切れ、末尾の句読点と括弧の閉じを落とす。無ければ持たない。オーナーのペインは押すとブラウザで開く |
| `items[].answerable` | `decision` の行だけ。オーナーのペインから答えられるか（`ask` があり、種類が `irreversible` でない。2 つ目の行は `false`）。答える口は下の `andon waiting answer`（決めたこと 17） |
| `items[].call` | 行燈を灯すか（上の決め方）。command はどの行にも必ず出す。schema では必須にしない（前のバージョンで集めたダイジェストの入力を組み立て直すため）。`call` の無い行は、読み手が前の規則で読む（`merge` と `decision` を呼んでいるものに、`task` を呼んでいないものに数える） |
| `items[].later` | 信じる印 `later`（§2）の 1 行目。置いておける課題の行（マージの依頼を除く）にだけ出す。`call` が真でも出る（日が来た・後ろで止めている） |
| `items[].later_until` | 課題の `later_until`（§2）。`later` を出す行で、課題にあれば出す |
| `items[].reserved` | `merge` の行だけ。予約済み（上の「予約済み」）の課題で、`at`（予約の時刻。UTC の `YYYY-MM-DDTHH:MM:SSZ`）と、あれば `waiting`（`order`・`checks`・`main`・`conflict`）を持つ。無い行は予約されていないか、控えが読めない |
| `items[].holds` | その課題を `after` で待っている済んでいない課題と、その課題を理由に止めた課題（§2 の `hold`）の id（直接のものと、その後ろで待つもの全部。id の順） |

- 書き手は `andon waiting list` だけ（出力するだけ）。読み手は Chief of Staff とオーナーのペイン。gate も dispatcher も判定に使わない。
- **答える口** `andon waiting answer <id>#<n> --option <番号> [--project <slug>]`: オーナーのペインが、判断の行（`answerable: true`）の問いに、問いの JSON の選択肢の1つで答える（決めたこと 17・18）。番号は `ask.options` の並びの 1 から。書くのは `kanban answer <id>#<n> --decided-by owner -- "<選んだ選択肢の label>"` の1つだけで、答えの文はその `label`、印は `owner`。次のどれかなら何も書かずに終了コード 1 で断る: herdr の端末の中で打たれた（`HC_TERMINAL_ID` がある。担当も Chief of Staff も端末の中で動き、App の `exec` は端末の外で動く）・問いが `open` でない・問いの JSON が無いか読めない・`from: gate`・種類が `irreversible`・種類が判断（`business`・`users`・`promise`・`line`）でない・番号が選択肢の外。使い方の誤りは終了コード 2。`kanban answer` も `open` の問いだけを通すので、読んでから書くまでに答えが入っても、答えは1つだけになる。書いた答えの行は書き手が端末でないので、dispatcher が通知 `answered`（§6）で Chief of Staff に届ける。
- kanban の `config.yaml` が読めないとき、`log.jsonl` が読めない（課題があるのに無い）とき、`--project` の kanban が無いときは終了コード 1。履歴が無いと、課題が `review` に入った時刻と `merge` の書き手が分からず、マージの依頼を動いている仕事に数えてしまうため、数えずに止まる。読めない `issue.yaml` は数えずに理由を標準エラーに出し、終了コード 0。

## 26. ダイジェストの入力（`library/digest/input.json`）

`andon digest collect <id>` が、ダイジェストの課題 `<id>` の期間の記録を集めて書く（[ADR-0044](adr/0044-owner-digest.md) 決めたこと 3）。**書くのはこのファイルだけ**で、kanban・記録・GitHub は読むだけ。書く前に schema に照らし、合わなければ書かずに終了コード 1。読めなかった記録は止まらずに `skipped` に1件ずつ並べ、標準エラーにも1行ずつ出す（黙って数えない所を作らない）。

期間（決めたこと 5）: 同じルーチン（`issue.yaml` の `routine`）が足したダイジェストの課題のうち、`sent.json`（§28）の送り先が全部済んでいるもので `until` がいちばん新しいものの `until` から、今まで。無ければ 24 時間前から。7 日より前へは遡らず、切ったときは `truncated: true`。組み立てただけ・送りそこねたダイジェストは数えない。

読むもの: kanban の `config.yaml`（`columns`・`timezone`）・`issues/<id>/issue.yaml`・`log.jsonl`（期間に `done` へ動いた行）・`routines/*.yaml`（`schedule` と `paused`）、課題の `library/` の `report.json`（`pr`・`observation.result`・`review_request.extra`）・`outcome.json`（§19）・`batch.jsonl`（§31）・gate の記録（`library/gate/<head>.json` の `decision`・`delegation.grant`）・`digest/sent.json`、dispatcher の `<slug>.delivered.jsonl`（§17）と `<slug>.signals.json`（§15）と、セルの CPU の記録（[dispatcher.md](dispatcher.md) §2.16。行の `at` だけ）、`andon waiting list` と同じ数え方（§25）、`andon metrics show` と同じ数え方（§13。直近 7 日とその前の 7 日）、GitHub のマージされた PR の一覧（`gh pr list`。repo ごとに、最初は `--limit 1000`、返った件数が上限に届いたら上限を倍にして読み直す）。PR の無い課題の終わり方（`issues[].ending`）のために、オーナーの課題の `questions.yaml`（答えた時刻だけ）と kanban の `library/triage/*.json` を読む。代わりに決めたこと（`decided`）のために、`issues/<id>/questions.yaml`・`library/questions/<n>.json`・`library/retro-applied.json`（§21）・kanban の `library/triage/*.json` と、課題の `repo` の最新の main も読む。main は checkout から object を借りた一時の bare の写しに origin から取り直す（checkout には何も書かず、写しは読み終えたら消す）。取り直せない repo は古い木で数えずに `skipped` に出す（次のダイジェストが同じ所から読む）。前に送ったダイジェストの `library/digest/input.json` の `decided.mains` と `skipped` も読む。

```json
{"version": 1, "project": "sample-site", "issue": "S-0100", "title": "デイリーダイジェスト",
 "at": "2026-11-21T10:00:00Z", "since": "2026-11-20T10:00:00Z", "until": "2026-11-21T10:00:00Z",
 "previous": {"issue": "S-0090", "until": "2026-11-20T10:00:00Z", "sent_at": "2026-11-20T10:05:00Z"}, "truncated": false,
 "issues": [
   {"id": "S-0001", "title": "返事の下書きボタン", "status": "done", "done_at": "2026-11-21T08:01:00Z",
    "pr": "https://github.com/example/sample-site/pull/1", "merged_at": "2026-11-21T08:00:00Z", "merged_by": "dispatcher",
    "tier": "B", "grant": "d2", "retro": false},
   {"id": "S-0002", "title": "一覧の並び", "status": "done", "done_at": "2026-11-21T09:10:00Z",
    "pr": "https://github.com/example/sample-site/pull/2", "merged_at": "2026-11-21T09:00:00Z", "merged_by": "person",
    "tier": "C", "grant": null, "retro": false},
   {"id": "S-0005", "title": "観察: 一覧の並び", "status": "done", "done_at": "2026-11-21T09:20:00Z",
    "pr": null, "merged_at": null, "merged_by": null, "tier": null, "grant": null, "retro": false, "ending": "observation_hit"}],
 "waiting": {"version": 1, "at": "2026-11-21T10:00:00Z", "project": "sample-site",
  "slots": {"limit": 2, "working": 1, "waiting": 0, "free": 1}, "items": []},
 "concerns": [{"kind": "gate_fix", "issue": "S-0003", "title": "検索の速さ", "at": "2026-11-21T07:00:00Z", "url": null}],
 "stopped": [{"from": "2026-11-20T16:00:00Z", "to": "2026-11-21T02:30:00Z", "minutes": 630}],
 "numbers": {"days": [{"date": "2026-11-21", "merged": 2, "auto": 1}],
  "current": {"since": "2026-11-15", "until": "2026-11-21", "merged": 9, "auto": 5, "closed": 12, "lead_time_hours": 3.5, "question_open_hours": 1.2, "tokens": 1200000},
  "previous": {"since": "2026-11-08", "until": "2026-11-14", "merged": 7, "auto": 3, "closed": 10, "lead_time_hours": null, "question_open_hours": null, "tokens": null}},
 "next": {"ready": 3, "observations": [{"id": "S-0040", "title": "観察: 下書きボタン", "not_before": "2026-11-25"}],
  "routines": [{"name": "daily-digest", "title": "デイリーダイジェスト", "next": "2026-11-22T10:00:00Z"}]},
 "decided": {
  "decisions": [{"text": "2026-11-21 一覧を新しい順にする。", "mark": "Chief Engineer が決めた", "repo": "github.com/example/sample-site",
    "commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08", "path": "docs/adr/0003-list.md", "line": 42,
    "url": "https://github.com/example/sample-site/blob/9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08/docs/adr/0003-list.md?plain=1#L42"}],
  "triage": [{"issue": "S-0050", "title": "トリアージ", "at": "2026-11-21T06:00:00Z", "closed": 12, "cut": 2, "path": "kanban/library/triage/2026-11-21-S-0050.json"}],
  "retro": [{"issue": "S-0051", "title": "振り返り", "at": "2026-11-21T07:00:00Z", "fix": 1, "dropped": 4, "path": "kanban/issues/S-0051/library/retro-applied.json"}],
  "answers": [{"issue": "S-0052", "title": "誤字を直す", "n": 1, "question": "どれを直すか", "answer": "c1 だけ", "at": "2026-11-21T08:00:00Z", "path": "kanban/issues/S-0052/questions.yaml"}],
  "mains": [{"repo": "github.com/example/sample-site", "commit": "9c4e1b0d7a3f5e2c8b6d4a1f0e9c7b5a3d2e1f08"}]},
 "redacted": 0, "skipped": []}
```

| キー | 意味 |
|---|---|
| `version` | 形のバージョン。今は 1 |
| `issue`・`title` | ダイジェストの課題とそのタイトル（タイトルが空なら id） |
| `at`・`since`・`until` | 集めた時刻と期間（UTC。`until` は `at` と同じ） |
| `previous` | 期間の始まりにした前のダイジェスト（`sent_at` は送り先が最後に済んだ時刻）。無ければ `null` |
| `issues[]` | 期間に `done` へ動いたか、`outcome.json` の `merged_at` が期間の中の課題。レビュアーの子課題（`<id>-r<k>`・`profile` が `-review` で終わる）、このダイジェストの課題、同じルーチンのダイジェストは数えない。id の順 |
| `issues[].merged_by` | `outcome.json` の `result` が `merged` で、`merged_at` か `done_at` が期間の中の課題だけ（結果の記録は `done` のあとに書かれるので、前の期間にマージして今の期間に片付いた課題は前のダイジェストに載っていない）。`gates[]` に `merged: true` があれば `dispatcher`、無ければ `person`。そうでなければ `null`。PR のある課題が期間に片付いたのに `outcome.json` がまだ無いときは、マージを数えずに `skipped` に出す |
| `issues[].tier`・`grant` | `tier` はマージした gate（無ければ最後の gate）のレベル。`grant` はマージした head の gate の記録の `delegation.grant`（名指しの委譲でマージしたとき） |
| `issues[].retro` | 親の課題が振り返りのルーチン（`routine: retro`）の課題か |
| `issues[].ending` | PR の無い課題がどう終わったか（下の表の値のどれか）。collect は、期間に片付いて今も最後の列にあり、PR の無い課題にいつも書く。PR のある課題・片付いていない課題・前のバージョンの入力には無い。答え・仮説・理由の文は載せない（オーナーの言葉をセルの外へ出さない。[ADR-0044](adr/0044-owner-digest.md) 決めたこと 6）。開き直して片付け直した課題では、トリアージの判定と問いの答えは、前に片付いた時刻より後のものだけを読む |
| `waiting` | 集めた時刻の `andon waiting list --json`（§25）から、行の `steps`・`links`・`ask`（手作業の依頼書の本文とその URL・問いの JSON の写し）を落としたもの。ほかのキーは同じで、`andon waiting list` の出力は変えない。落とすのは、長いのに担当も build も使わないため。前のバージョンの入力には 3 つのキーがあり、build はそのまま組み立てる。build は §25 の schema にも照らす。冒頭の「オーナーが呼ばれている」の数と琥珀は `call` が真の行で、節 2 は呼んでいる行と置いてある行を分けて描き、Slack の短い文も 2 つの数を分けて書く。予約済みの行（`call` が偽で `reserved` を持つ）は置いてある行に数えず、節 2 の「予約済み」の見出しの下に描き、短い文には「予約済み: N 件」の行を足す（あるときだけ。[ADR-0068](adr/0068-reserve-then-update.md) 決めたこと 13）。`call` の無い行がある入力（前のバージョンが集めたもの）は、今までどおりマージの依頼と判断を呼んでいると読み、節 2 を分けない（[ADR-0062](adr/0062-later-owner-waits.md) 決めたこと 9） |
| `concerns[]` | 期間のうまくいっていないこと。下の表の 6 種。同じ種類と課題は一番新しい1件にし、時刻の順 |
| `stopped[]` | セルか dispatcher が止まっていた区間（[ADR-0090](adr/0090-three-days-away.md) 決めたこと 7）。記録は dispatcher が書くので、セルが動いていても、dispatcher だけが止まったか 1 巡が長引けば空く。どちらだったかは、この欄からは分からない。セルの CPU の記録の行の間が 15 分を超えて空いた所のうち、`to` が期間の中（`since` より後）のもの。古い順。`from` は空く前の最後の行、`to` は空いたあとの最初の行の時刻で、`from` は `since` より前のこともある。`minutes` は長さ（分。切り捨て）。build が、気になることの節に 1 件 1 行で描く。collect はいつも書き、無ければ `[]`。記録の置き場が無い・読めないときも `[]` で、`skipped` に出す。読めない行があれば、読めた行の間で数えて `skipped` にも出す。期間の始まりか終わり（集めた時刻）の側で、行の無い所が 15 分を超えれば、そこは分からないと `skipped` に出す。前のバージョンの入力には無い |
| `numbers` | `days` は直近 7 日（UTC の日）のマージした PR と、そのうち自動の数。`current`・`previous` は直近 7 日とその前の 7 日の `andon metrics show` の数（`tokens` は入力・出力・キャッシュの合計。読めなければ `null`） |
| `next.ready` | `todo` の担当の課題（レビュアーとオーナーの課題を除く）のうち、`after` の相手が全部 `done` で `not_before` の日を過ぎたものの数 |
| `next.observations[]` | 親が Chief Engineer の課題で、済んでおらず、`not_before` が 7 日以内の課題（観察の課題） |
| `next.routines[]` | kanban のルーチン。`next` は次に足す時刻で、止めてある・読めない `schedule` は `null` |
| `decided` | 期間にオーナーの代わりに決められたこと（ADR-0044 決めたこと 6 の節 5）。下の表の4つと、次のダイジェストのための `mains`。collect はいつも書く。前のバージョンの入力には無く、build は「入っていない」と描く（「無かった」とは描かない） |
| `redacted` | 秘密の形を伏せた数（§20 と同じ伏せ方。一覧の正は `internal/redact/redact.go`） |
| `skipped[]` | 読めなかったもの（`source` は kanban の根からのパスか出所の名前、`reason` は1行） |

| `concerns[].kind` | 数えるもの |
|---|---|
| `stalled` | `delivered.jsonl` で期間に届けた `stalled`・`error` の通知（止まった担当） |
| `gate_fix` | 期間に書かれた gate の記録で `decision: fix` のもの |
| `review_over` | 済んでいない課題で、`report.json` の `review_request.extra` が `true`（レビューの上限を超えた）。時刻はその課題の期間の最後の履歴 |
| `ci_failed` | `signals.json` の `github-ci` の信号で `active: true` のもの（main の CI の失敗）。`url` は信号の URL |
| `revert` | 期間にマージされた PR で、タイトルが `Revert ` で始まるもの。`url` は PR |
| `estimate` | 期間に `done` へ動いた課題で、`outcome.json` の `worked_minutes` が見込み（§2 の `estimate`）の 2 倍を超えたもの |

| `decided` のキー | 集めるもの |
|---|---|
| `decisions[]` | 期間の前と期間の終わりの main（first-parent）の `docs/` の下の `.md` を比べて、増えた決定の行。期間の前の main は前のダイジェストの `mains`、終わりは取り直した main の先（fast-forward の push は commit の時刻が古いまま入るので、時刻だけでは切らない）。`mains` が無い・その commit が main に無い・期間を7日で切ったときは committer の時刻で切る。決定の行は、見出しが「決めたこと」で始まる節（下の小見出しを含む。コードの囲みは除く）の番号つきの行で、頭の太字の 1 文の中か、閉じの `**` のすぐ後ろの全角の括弧に「Chief Engineer が」を含むもの。`mark` は括弧の中（書いてあるとおり）、`text` は太字の 1 文からその括弧を除いたもの。期間の前の変わった文書に、同じ `text` の行か、残りのうち同じ文書・番号・日付（1 文か括弧の中の最初の日付）の行があれば、増えた行に数えない（語・本文・括弧の中だけの直しと、文書の移しを新しい決定として出さない。同じ番号と日付のまま中身を決め直した行も出ない）。期間の中で足して直した行は最後の形の1行で、足して取り消した行は出ない。`commit` は期間の終わりの main で、`path`・`line`・`url` はその木のもの（`url` は GitHub でなければ `null`）。repo・文書・行の順 |
| `triage[]` | 期間に `done` へ動いたトリアージの課題の記録（`library/triage/<日付>-<id>.json`）。記録に当てた時刻が無いので、当てた直後の片付けの時刻で切る。`closed` は `close` の項目の数、`cut` は `fix`・`bundle` から足した課題の数（束ねたものは 1。オーナーの課題は数えない） |
| `retro[]` | `applied_at` が期間の中で `complete: true` の振り返りの記録。`fix` は `issues` の数、`dropped` は `dropped` の数。当て終えていない記録は `skipped` に出す。`applied_at` は当て始めの時刻なので、前のダイジェストの `skipped` にある記録は期間の前の時刻でも数える |
| `answers[]` | `answered` が期間の中の `kind: scope` の問い。`answeredBy` が `terminal:<id>` のものだけで、`terminal:dispatcher` と端末の外（オーナーの shell）の答えは載せない（オーナーが打った文をセルの外へ出さない）。`question` は問いの JSON（§5）の1行で、無ければ kanban の `text` の頭の行 |
| `mains[]` | repo ごとの読んだ main の commit。読めなかった repo は前のダイジェストの値のまま（前にも無ければ項目が無い） |

`issues[].ending` の値（上から順に当て、最初に当たったもの）:

| 値 | 読む記録 |
|---|---|
| `observation_hit`・`observation_miss`・`observation_unknown` | `report.json` の `observation.result`（当たり・外れ・分からない） |
| `done`・`dropped` | トリアージの記録（`library/triage/*.json`）の、その課題を閉じた判定の `closing`。`done`（済み）は `done`、`gone`（対象が無い）は `dropped`。ほかの閉じ方は `unrecorded`（閉じるときに報告へ足した「不要」の行を、担当の報告と読まないため） |
| `reported` | オーナーの課題でなく、`report.json` か `report.md` がある（調べる課題・トリアージ・報告が成果の課題など） |
| `answered` | オーナーの課題（`who: person`）で、`questions.yaml` の問いの全部に答えがある。答えの中身は載せないので、やめると答えたものもここに入る |
| `done` | オーナーの手作業の束で、`batch.jsonl`（§31）の行が、持ち越した行を除いて全部済んでいる（1 行は済んでいる） |
| `unrecorded` | どれにも当たらない。どう終わったかの記録が無い。`kanban done` だけで閉じた手作業は、済んだのかやめたのかが記録に残らないので、ここに入る |

## 27. ダイジェストの中身（`library/digest/digest.json`）

ダイジェストの担当が書く文（要旨・テーマ・気になること）。担当は標準入力で `andon digest build <id> -` に渡し、build が照らしてから `digest.json` に写す（決めたこと 3・8）。数・一覧・図の位置と色は build が §26 の入力から描き、担当は書かない。

```json
{"headline": ["返事の下書きボタンが入り、返信の手間が減った。", "オーナーの判断を待っているものは無い。"],
 "themes": [
   {"title": "返信を速くする", "body": ["問い合わせの画面に下書きのボタンを足した。"], "issues": ["S-0001"],
    "figure": {"type": "before_after", "before": ["毎回一から書く"], "after": ["下書きを直して送る"]}},
   {"title": "一覧", "body": ["並びを新しい順にした。"], "issues": ["S-0002"],
    "figure": {"type": "steps", "steps": ["開く", "並べ替える", "選ぶ"], "focus": 2}}],
 "concerns": [{"text": "検索の速さで gate の差し戻しが続いた。", "issues": ["S-0001"]}]}
```

| キー | 決まり |
|---|---|
| `headline[]` | 要旨。2〜5 文。1 文は1行（改行を含まない） |
| `themes[]` | テーマ。8 つまで。`body` は 1〜3 文、`issues` は 1 件以上で、§26 の `issues[]` にある課題だけ |
| `themes[].figure` | 図（任意。決めたこと 9）。`before_after` は `before`・`after` がそれぞれ 1〜3 行。`steps` は 2〜6 段で、`focus` は目立たせる段（1 から） |
| `concerns[]` | 担当が添える気になること。3 つまで。`issues` は 1 件以上で、§26 の `issues[]`・`concerns[].issue`・`waiting.items[].id` にある課題だけ（止まっている課題やオーナーを待っている課題も根拠に指せる） |

- build は次のどれかなら理由を1行ずつ標準エラーに出し、終了コード 1 で何も書かない: schema に合わない（知らない図の型を含む）・入力に無い課題を指す（テーマは `issues[]` だけ、気になることは上の 3 つ）・要旨が 2〜5 文でない・テーマが 9 つ以上・テーマの文が 4 つ以上・気になることが 4 つ以上・図の行や段が多い・`focus` が段の数を超える。
- どのテーマにも入らないマージ済みの課題は、build が「そのほか」にタイトルで並べる（黙って落とさない）。
- 組み立てる前に、入力と担当の文の文字列から秘密の形を伏せる（決めたこと 17）。
- build は `digest.json`・`digest.html`（下）・`message.txt`（下）の3つを書く。
  - `digest.html`: 依存の無い単一の HTML（決めたこと 7）。インラインの SVG の図を持ち、`<script>`・`<link>`・`<a>` のほかで外を指す `src`・`href` を持たず、スタイル（`<style>` の中と `style` 属性）に `url(` を持たない。`prefers-color-scheme: dark` で暗い配色に変わり、スマホの幅で読める。色と大きさはクラスで決め、値をスタイルに渡さない。琥珀はマージの依頼と判断の行と冒頭の「オーナーが呼ばれている」数だけ、赤は止まった担当・main の CI の失敗・revert の行だけ（決めたこと 10）。1 MiB より小さい。build は書く前にこれを確かめ、通らなければ書かない。
  - `message.txt`: Slack などに添える短い文（決めたこと 13）。タイトル・プロジェクト・期間・要旨・オーナーを待っているものの数と上から 5 件（タイトルと PR の URL）・マージした数と自動の数・files/ の URL。装飾の記法を使わず、3000 字まで。超えたら待っているものの行を下から削り、削った数を出す。

## 28. ダイジェストを送った結果（`library/digest/sent.json`）

`andon digest send <id>` が、送り先ごとの結果を書く（決めたこと 15・16。tray は [ADR-0064](adr/0064-tray.md) 決めたこと 11）。送り先は、いつも出す `files`、プロジェクトが Cloudflare の tray を選んでいれば `tray`、`project.json` の `digest` に書かれた `slack`（§11）。`files` の行は、`digest.html` を名前 `<日付>-digest-<project>-<id>`（日付は期間の終わりの日）、kind `digest` でローカルの tray に上げ、その URL を書く。ローカルの tray に届かなければ（止まっている・検査で切ってある）、`files/<名前>.html` に写して `path` に書く。`path` の行は、次に打った send でもう一度ローカルの tray へ上げ、届けば `url` に書き直す。tray に届いた物は `files/` に写さない。`tray` の行は、同じ 1 枚の文の部分とタイトル（一覧に残る `X-Tray-Title`）の秘密の形を伏せて Cloudflare の tray に上げ、その URL を書く。標準出力には、オーナーに渡す URL（`tray` の行があればその URL、無ければ `files` の行の URL かパス）を出す。そのあと Slack へ、短い文（その URL を含む。`files` の行が `path` だけで `tray` の行も無ければ、パスはどの端末でも開けないので、URL の代わりに添付した HTML だと書く。3,000 字まで）を添えたファイル `digest-<project>-<日付>.html` を 1 回の投稿で送る（決めたこと 13）。

```json
{"issue": "S-0100", "since": "2026-11-20T10:00:00Z", "until": "2026-11-21T10:00:00Z",
 "destinations": [{"kind": "files", "at": "2026-11-21T10:01:00Z", "ok": true, "url": "http://tray.cell.localhost:1355/r/0123456789abcdef0123456789abcdef"},
  {"kind": "slack", "at": "2026-11-21T10:01:00Z", "ok": true, "channel": "C0123456789", "file": "F0123456789"}]}
```

| キー | 意味 |
|---|---|
| `issue`・`since`・`until` | 送ったダイジェストの課題と期間（§26 の写し） |
| `destinations[]` | 送り先ごとの結果。送り先 1 つに 1 行 |
| `destinations[].kind` | `files`・`tray`・`slack` のどれか。kind ごとに1行。並びは `files`・`tray`・ほかの順 |
| `destinations[].at` | その回の send を打った時刻 |
| `destinations[].ok` | 送れたか。`true` なら `files` は `url`（ローカルの tray の URL）か `path`（`files/` に写したときのセルの repo からのパス）のどちらか、`tray` は `url`（Cloudflare の tray の URL）、`slack` は `file`（Slack のファイルの id）、`false` なら `error`（1行の理由）を持つ |
| `destinations[].channel` | `slack` の行だけ。送った、または送ろうとしたチャンネル |

- 済んだ送り先（`ok: true`）には、打ち直しても送らない（まだの Slack へ送る回だけは、ローカルの tray の同じ名前に同じ 1 枚を置き直す。組み立て直していても、短い文の URL と Slack のファイルが同じ中身になる）。Cloudflare の tray への送りが落ちた回は、打ち直すと `tray` の行だけを送り直す。送ったあとに設定のチャンネルが変わっても、その 1 枚は送り直さない。送りそこねた送り先は打ち直しで送り直す。そのときの送り先は打ち直した時点の設定で、設定から消えていれば行を落とす。
- 送る前に、まだの送り先を `ok: false` で書き、1つ送るごとに書き直す。途中で落ちても済んだことにならない。Slack に届いたあと、書く前に落ちたときは、打ち直しで同じものがもう一度届く（届くのは 1 度か 2 度で、落ちることは無い）。同時に打った send は1つずつ走り（`sent.json.lock`）、入力と HTML は鍵を取ってから読む。
- `project.json` か `digest` が無い・空なら `files` だけに出す。信じられない・形が違う・git が HEAD を読めない（無いと言い切れない）ときも `files` だけに出して理由を標準エラーに1行出す。ただし前に送りそこねた Slack の行があれば残して終了コード 1 にする（届いていない期間を送ったことにしない）。
- `files` に出せなければ（ローカルの tray にも `files/` にも置けない）Slack へ送らない。`tray` と Slack へ送れなければ、出せた URL を出したうえで終了コード 1。
- 前のバージョンの `files` の行（files サーバの URL）は済んだ行として読む。Slack へ送る回だけは、ローカルの tray に置き直してその URL に書き換える。
- 送る中身は組み立てたダイジェストだけ。send は `input.json` と `digest.json` から組み立て直し、`digest.html` と同じでなければ送らない。短い文も同じ JSON から作り、`message.txt` は読まない（`message.txt` は控え）。
- `andon digest check` は、`digest` の送り先へ確かめの小さなテキストのファイルを send と同じ 3 回の呼び出しで送る。`sent.json` は書かない。設定が無い・読めなければ送らずに終了コード 1。
- 集め直して期間が変わったときは、前の結果を捨てて送り直す。
- 次のダイジェストの期間は、送り先が全部済んだ `sent.json` の `until` から始まる（§26）。
- build は `digest.html` に組み立てた入力の期間の印（`<meta name="andon-digest-period">`）を入れる。send は今の `input.json` の期間と照らし、違えば（組み立てたあとに集め直した）送らずに終了コード 1 で、組み立て直すよう言う。古い HTML を新しい期間として送ると、間の出来事がどの 1 枚にも載らないため。

## 29. ボードの課題（`andon issue board --json`・`andon issue history --json` の出力）

`andon issue board --since <時刻> [--json] [--project <slug>]` が、ボード（mod `kanban-board`）が kanban を読み直すたびに要る課題だけを出し、`andon issue history [--json] [--limit <件数>] [--match <文字>] [--project <slug>]` が、ボードの表示 History が読む片付いた課題を出す（[ADR-0059](adr/0059-board-leaves-old-done-to-history.md) 決めたこと 6〜10）。**どちらも読むだけで、kanban のファイルも履歴も書かない**。置き場は無い（標準出力だけ）。読むのは kanban の `config.yaml`（`version`・`columns`）と `issues/<id>/issue.yaml` だけで、kanban の CLI は `--project` も `KANBAN_ROOT` も無いときに kanban の根を聞く（`kanban root`）だけに使う。`--json` を付けない出力は、1 課題 1 行の人が読む行で、機械は読まない。

```json
{"version": 1, "at": "2026-11-23T13:00:00Z", "project": "sample-site", "done": "done",
 "since": "2026-11-22T13:00:00Z",
 "issues": [
   {"id": "S-0012", "title": "返事の下書きボタン", "status": "doing", "parent": "S-0010", "updated": "2026-11-23T12:10:00Z"},
   {"id": "S-0013", "broken": "symbolic link"}],
 "older": 565}
```

```json
{"version": 1, "at": "2026-11-23T13:00:00Z", "project": "sample-site", "done": "done",
 "issues": [
   {"id": "S-0011", "title": "下書きの文を短くする", "status": "done", "parent": "S-0010", "updated": "2026-11-23T11:40:00Z"}],
 "more": 37}
```

`andon issue board` が出す課題の範囲は、次の 5 つの組を合わせたものである（決めたこと 7）。片付いたかどうかは、状態が `config.yaml` の `columns` の最後の列（無ければ `done`）かどうかで決める。

| 組 | 課題 |
|---|---|
| ア | 片付いていない課題と、読めない課題の全部。`issue.yaml` に自分で `broken` のキーを持ち、その値が空でない（空の文字列・`null`・`false`・`0` でない）課題も、読み手が読めない課題として扱うのでここに入れ、`older` にも `history` にも数えない |
| イ | `updated` が `--since` 以降の片付いた課題。`updated` が無い・時刻として読めない片付いた課題もここに入れる |
| ウ | アとイの課題の、親（`parent`）をたどった先の課題の全部 |
| エ | アの課題の親をたどった先の課題のどれかを、親に持つ課題 |
| オ | アとイの課題の `after` の相手 |

| キー | 意味 |
|---|---|
| `version` | 出力の形のバージョン。今は 1。キーを足してもバージョンは上げない（読み手は知らないキーを読み飛ばす）。意味を変えるときだけ上げる |
| `at` | 読んだ時刻（UTC） |
| `project` | プロジェクトのフォルダの名前（kanban の根のディレクトリの名前） |
| `done` | 片付いた列の名前（`columns` の最後の列） |
| `since` | `board` だけ。渡された `--since` を UTC にしたもの。`--since` は省けない（24 時間の線を持つのはボードだけ） |
| `issues[]` | `board` は範囲の課題を番号の順に、`history` は片付いた課題を `updated` の新しい順（同じ時刻は番号の新しい順、時刻の読めない課題は最後）に `--limit` の件数まで。1 件は `kanban list --json` が出す課題と同じ中身で、`issue.yaml` のキーと、フォルダの名前から取った `id` を持つ |
| `issues[].broken` | 読めない課題だけ。`id` と、理由を 1 行で書いた `broken` だけを持つ。読めた課題が `issue.yaml` に自分で `broken` のキーを持つときは、`kanban list --json` と同じにそのまま写す（読み手は、値が空でなければどちらも読めない課題として扱う。範囲はアの決め方に従う。schema はこのキーの値を見ない） |
| `older` | `board` だけ。`updated` が `--since` より前の片付いた課題の数。ウ・エ・オで範囲に入った課題も数える |
| `more` | `history` だけ。条件に合うのに出さなかった課題の数 |

- **読み方の守り**（決めたこと 10）: 2 つの command は `issue.yaml` を自分で読む。次のどれかに当たる課題は中身を出さず、読めない課題として出す。`issue.yaml` かその課題のフォルダが symlink（`symbolic link`。先は読まない）、`issue.yaml` が 256 KiB を超える（`larger than 262144 bytes`。大きさは読む前に確かめる）、`issue.yaml` が YAML の alias を含む（`has a YAML alias`。alias は開かない）。`kanban/issues` そのものが symlink なら、何も出さずに終了コード 1。守りに当たらない課題の中身は `kanban list --json --all` と同じにする（BOM・空のファイル・mapping でないファイル・`issue.yaml` の無いフォルダの扱いも同じ）。
- `--match` は、番号・タイトル・repo・プロファイル・端末の名前（`agent`）のどれかにその文字を含む課題だけを残す。大文字と小文字は分けない。`--limit` は 1 から 2,000 で、省くと 200。
- `--since` の無い `andon issue board`・時刻として読めない `--since`・範囲の外の `--limit`・知らないフラグは、何も出さずに終了コード 2。`config.yaml` が読めない・形式が 3 でない・`--project` の kanban が無いときは終了コード 1。
- 書き手は 2 つの command だけ（出力するだけ）。読み手はボード（mod `kanban-board`）。gate も dispatcher も読まない。

## 30. ハーネスのトレースとログ（`~/.local/state/andon/otel/<slug>/`）

ハーネス（Claude Code・Codex）が自分で出す OpenTelemetry のトレースとログの生の記録（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 2・3・8・9・10）。書き手は受け口 `andon otel serve` だけ（受けて書くだけで、kanban も `project.json` も読まない）、消すのは dispatcher の寿命の片付けだけ（[dispatcher.md](dispatcher.md) §2.14）。置き場は作り直しても残る volume の中で、kanban の外にある。gate も dispatcher の判定も読まない。schema は無い（行の形は OpenTelemetry の OTLP の JSON で、Andon の約束ではない）。

- **受け口**: `127.0.0.1:4318` だけに listen する。受けるのは OTLP/HTTP の `POST /v1/traces` と `POST /v1/logs` で、`Content-Type` が `application/json` のもの（`Content-Encoding: gzip` も受ける）。`/v1/metrics` は 404、JSON でない本文は 415、JSON として読めない本文は 400。認証は無い。`GET /` は名前 `andon-otel` を返す（ポートを取っている相手が andon の受け口かを確かめる口）。ポートを取れなければ起動せずに終了コード 1（二重の起動は bind の失敗で防ぐ）。
- **送り手**: 役の起動の行（`package/templates/` の Claude Code の `command:`・`resume:`）が `env $(andon otel env) $(andon tools env) … claude …` で渡す（隣の `andon tools env` は worktree の `mise.toml` を渡す。[ADR-0063](adr/0063-language-tools-on-volume.md) 決めたこと 10）。`andon otel env` は自分の端末（`HC_TERMINAL_ID`）のラベル `project`・`issue`・`role` を読み、次の `KEY=VALUE` を 1 行に 1 つ、この順で出す: `CLAUDE_CODE_ENABLE_TELEMETRY=1`・`CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1`・`OTEL_TRACES_EXPORTER=otlp`・`OTEL_LOGS_EXPORTER=otlp`・`OTEL_METRICS_EXPORTER=none`・`OTEL_EXPORTER_OTLP_PROTOCOL=http/json`・`OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318`・`OTEL_RESOURCE_ATTRIBUTES=andon.project=<slug>[,andon.issue=<id>],andon.role=<役>`・`OTEL_LOG_TOOL_DETAILS=1`。プロンプト・応答・ツールの中身を載せる設定は出さない。役はラベル `role` の値、無ければラベル `issue` の課題のプロファイルから起動の記録と同じ決め方（`-review` で終わればレビュアー `reviewer`、ほかは担当 `worker`）。役が `chief-of-staff` のときは `andon.issue` を載せない。受け口が listen していなければ起動して待ち、listen している相手が `GET /` に `andon-otel` を返さなければ送らない。`project.json` の `otel.enabled` が `false`・`project.json` が無い・読めない・ラベルが読めない・受け口を起動できないときは、何も出さずに終了コード 0（理由は標準エラーに 1 行。送らない設定のときは出さない）。オーナーが自分で打った `claude` は送らない。boot も、`hc` があれば受け口を起動する。
- **Codex の送り手**（[ADR-0060](adr/0060-otel-trace.md) 決めたこと 19）: Codex の起動の行（`package/templates/` の Codex の `command:`・`resume:`）が `env $(andon otel env --codex-env) $(andon tools env) codex $(andon otel env --codex) …` で渡す。確かめ方と送らない場合は `andon otel env` と同じ。`--codex-env` は `OTEL_RESOURCE_ATTRIBUTES=andon.project=<slug>[,andon.issue=<id>],andon.role=<役>` の 1 行を出す（Codex の SDK が resource 属性に読むので、ログもトレースも課題に結べる）。`--codex` は Codex の `config.toml` の `[otel]` を上書きする `-c` の並びを、`-c` と値を 1 行ずつ、この順で出す: `otel.exporter={otlp-http={endpoint="http://127.0.0.1:4318/v1/logs",protocol="json"}}`・`otel.trace_exporter={otlp-http={endpoint="http://127.0.0.1:4318/v1/traces",protocol="json"}}`・`otel.span_attributes={"andon.project"="<slug>"[,"andon.issue"="<id>"],"andon.role"="<役>"}`・`otel.tool_result.max_bytes=0`（ログの `codex.tool_result` にツールの出力の写しを載せない）。`otel.metrics_exporter` は書かない（metrics は受け口で受けない。Codex の既定の利用統計は、boot の `config.toml` とプロファイルの `-c analytics.enabled=false` が止める。[image.md](image.md) の「Codex の承認と sandbox」）。プロンプトと応答を載せる設定（`log_user_prompt`・`log_agent_responses`）は出さない。template が `$(…)` を引用符なしで展開するので、どの行も空白と glob の文字を持たない 1 語である。
- **置き場**: プロジェクトごとに `~/.local/state/andon/otel/<project>/`（`XDG_STATE_HOME` があればその下の `andon/otel/<project>/`）。resource 属性 `andon.issue` のある記録は `issues/<id>/traces.jsonl`・`issues/<id>/logs.jsonl` に、無い記録は `roles/<role>/<日付>.traces.jsonl`・`roles/<role>/<日付>.logs.jsonl` に足す。日付は受けた時刻の UTC（`2026-11-24`）。フォルダは 0700、ファイルは 0600 で作る。
- **振り分けに使う属性**: resource 属性の `andon.project`（必須）・`andon.role`（必須）・`andon.issue`（任意。Chief of Staff には無い）。どれも文字列の値で、形は `andon.project` が `^[A-Za-z0-9][A-Za-z0-9_.-]{0,59}$`、`andon.issue` が `^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`、`andon.role` が `^[a-z][a-z0-9-]{0,31}$`。resource に `andon.` の 3 つのどれも無いトレース（Codex に `--codex-env` を渡さなかったとき）は、全部の span の属性が同じ `andon.` の値を持てば、その値を resource の属性に足してから振り分ける（span の属性はそのまま残す）。span ごとの値が揃わなければ書かずに捨てる。必須の属性が無い・どれかの形が違う resource は書かずに捨て、受け口のログ（標準エラー）に理由と、起動してから捨てた数を 1 行で残す。捨てても応答は 200（送り直させても同じ記録はまた捨てる）。書けなかったときだけ 500。
- **1 行の形**: resource 1 つ分の OTLP の書き出しの要求（`{"resourceSpans": [<resource 1 つ>]}` か `{"resourceLogs": [<resource 1 つ>]}`）を 1 行に書く。OpenTelemetry Collector のファイルの exporter と同じ形なので、標準の道具がそのまま読める。1 回の POST に resource が 2 つあれば 2 行になる。キーの並びは送り手のものと変わることがあり、数の書き方は変えない。ディスクが一杯のときや受け口が書く途中で落ちたときは、最後の行が途中で切れることがある。読み手は JSON として読めない行を飛ばし、飛ばした数を数える。
- **書く前に落とす・伏せる**: どの深さの属性の並び（`attributes`、`kvlistValue` の `values`）からも、個人の属性 `user.email`・`user.account_uuid`・`user.account_id`・`user.id`・`organization.id` を落とす。イベントの名前（`eventName` か属性 `event.name`）が `codex.tool_result` の記録からは、ツールの出力の写し `output` も落とす（ツールの引数 `arguments` は残す）。名前を `.`・`_`・`-` で区切った語のどれかが秘密の名前（`token`・`password`・`passwd`・`pwd`・`secret`・`api_key`・`access_key`・`private_key`・`client_secret`・`credential`。大文字と小文字は分けない）の属性は、文字列の値を `[REDACTED:attribute]` に替える。そのあと行の全体を、振り返りとダイジェストが共有する伏せる部品（`internal/redact`）に通し、秘密の形を `[REDACTED:<名前>]` に替える。
- **寿命と上限**: dispatcher が 1 巡ごとに見て、前の片付けから 1 日たっていればプロジェクトの置き場を片付ける。最後に書いてから寿命の日数を過ぎた `*.jsonl` を消し、残りの合計が上限を超えていれば古いもの（mtime の古い順）から消して上限に収める。中身の無くなったフォルダも消す。圧縮はしない。前に片付けた時刻は置き場の直下の `.pruned` の mtime に持つ。寿命と上限は `project.json` の `otel` の `days`・`max_gb`（§11。無ければ 30 日と 10 GB。読めなければ既定で片付けてログに 1 行）。

```text
{"resourceSpans":[{"resource":{"attributes":[{"key":"andon.project","value":{"stringValue":"sample-site"}},{"key":"andon.issue","value":{"stringValue":"S-0012"}},{"key":"andon.role","value":{"stringValue":"worker"}},{"key":"service.name","value":{"stringValue":"claude-code"}}]},"scopeSpans":[{"scope":{"name":"com.anthropic.claude_code.tracing","version":"1.0.0"},"spans":[{"traceId":"c43ee97f7dd8f491fa3848a4438c5d81","spanId":"549d37a123c5b63a","name":"claude_code.interaction","kind":1,"startTimeUnixNano":"1795493633959000000","endTimeUnixNano":"1795493637451433805","attributes":[{"key":"session.id","value":{"stringValue":"56401e3a-30ce-4815-a5da-9acdc5bcf49f"}}]}]}]}]}
```

## 31. 束の記録（`batch.jsonl`）と手作業の依頼書

オーナーの手作業の束（予約キー `batch` を持つ課題。§2）の行の記録（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 11・12）。束の課題の `library/batch.jsonl` に、1 行 1 件の JSON を足していく。書き手は `andon task`（`create`・`call`・`close`）と、同じ関数を通る `andon triage apply` だけで、追記だけで消さない。読み手は `andon task`（依頼書を作り直す・同じ鍵の行を見つける）と `andon triage collect`（足す途中で止まった項目の照らし。§15 の下のトリアージの読み方）。行の形は `schema/batch.schema.json` で、command は書く前と読むときに照らす。読めない行・形の違う行があれば、黙って飛ばさずに誤りにする（飛ばすと、足した行を足していないと読んで重ねる）。

```json
{"event": "add", "n": 1, "at": "2026-12-08T10:00:00Z", "do": "see", "text": "Herdr App の部品を置き直して、待ちのパネルを見る", "only_owner": "手元の画面はオーナーにだけ見える", "from": "sample-site:S-0012:next:3f2a", "key": "sample-site:S-0012:next:3f2a", "steps": "operate.md の「新しいバージョンに置き直す」", "check": "無し", "due": "次の作り直し"}
```

```json
{"event": "add", "n": 2, "at": "2026-12-08T11:00:00Z", "do": "do", "text": "Slack の通知を受けて確かめる", "only_owner": "Slack のアカウントはオーナーのもの", "key": "PR 210", "carried_from": "S-0040#3"}
```

```json
{"event": "carry", "n": 2, "at": "2026-12-09T09:00:00Z", "to": "S-0051"}
```

```json
{"event": "close", "n": 1, "at": "2026-12-09T09:30:00Z", "result": "ok"}
```

| `event` | キー | 意味 |
|---|---|---|
| `add`（行を足した） | `n`（束の中の行の番号。1 から。前の行の最大 ＋ 1）・`at`（足した日時。UTC）・`do`（`do` は「する」、`see` は「見る」）・`text`（してほしいことの 1 文）・`only_owner`（オーナーにしかできない理由）・`key`（出どころの鍵。`--key` が無ければ、`--from` があれば `<from>: <text>`、無ければ `text`）と、任意の `from`（出どころ）・`steps`（手順の正）・`check`（済んだかを確かめる command）・`due`（期限の目安）・`carried_from`（持ち越した元の行 `<束の id>#<番号>`） | 束に行を 1 つ足した。持ち越した行は、元の行の `at`・`key`・`from` を変えずに写し、先の束の番号を振り直す |
| `carry`（持ち越した） | `n`・`at`・`to`（先の束の id） | 行 `n` を、呼んだ束から置いてある束 `to` へ持ち越した。先の束に `carried_from` の行を足したあとに書く |
| `close`（済んだ） | `n`・`at`・`result`（`ok` はよかった、`bad` はおかしかった） | 行 `n` が済んだ |

- 文字列はどれも 1 行（空でなく改行を含まない）。知らないキーは持たない。
- 行の状態は、記録を前から読んで決める。`add` のあと `carry` があれば持ち越した行、`close` があれば済んだ行で、どちらも無ければ開いている行である。
- 同じ鍵（`key`）の行が、片付いていない束のどれかで開いている（済んでも持ち越してもいない）なら足さない。トリアージの apply が途中で止まって打ち直されても、行が重ならない。済んだ行と片付いた束の行は数えないので、同じ手作業がまた要れば新しい行になる。
- 束の依頼書（`brief.md`）は、command が記録から作り直す。開いている行だけを番号つきで並べ、行ごとに理由・出どころ・期限の目安・手順の正・済んだかの確かめを字下げして書く。書き換えは `kanban brief <id>`（[ledger.md](ledger.md)）で、`log.jsonl` に `{"brief": "write"}` の行が残る。行を足すときは、足したあとの記録から依頼書を書いてから記録に足す（依頼書のあと記録の前に止まっても、記録に鍵が無いので打ち直しが同じ番号で足す）。
- 並べて打っても重ならないよう、`andon task` は kanban の置き場の `.task.lock` を flock で取ってから読み書きする。

`andon task` の 3 つの葉:

- `andon task create "<してほしいこと>" --only-owner "<理由>" (--batch <名前> [--see] | --now | --later "<理由>" --until <YYYY-MM-DD>) [--from <出どころ>] [--key <出どころの鍵>] [--steps <手順の正>] [--check <command>] [--due <期限の目安>]` は、手作業の課題を 1 本作るか、束に 1 行足す。
  - 束（`--batch`）は、置いてある束（同じ `batch` の値で、`later` があり片付いていない課題）に行を足し、無ければ作る。束は `kanban add` で依頼書つきで足し、`who: person`・`only_owner`・`batch`・`later`（決まった理由。`rebuild` は「セルを作り直したあとにまとめて行う」）を 1 つの `kanban set` で書く。`batch` の無い同じタイトルの課題（`set` の前に止まった束）は作り直さずに続きを書く。置いてある束が 2 本あれば断る。標準出力は `<束の id>#<行の番号>`。
  - 束でない手作業は、`kanban add` で依頼書つきの課題を足し、`who: person`・`only_owner`（`--later` なら `later`・`later_until` も）を 1 つの `kanban set` で書く。同じタイトルで片付いていない束でない課題があれば、足さずにその課題へ続きを書く（もう `who: person` と `only_owner` があればそのまま）。標準出力は課題の id。
  - 依頼書の型は、次の行をこの順に書く（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 12。無い値は「無し」）: `してほしいこと: `・`オーナーにしかできない理由: `・`出どころ: `・`出どころの鍵: `（出どころと違うときだけ）・`期限の目安: `・`手順の正: `・`済んだかの確かめ: `・`済んだら Chief of Staff に言う。`
  - 断るもの（終了コード 2、何も書かない）: `--batch` と `--now`・`--later`・`--until` を一緒に受けた、束でないのに `--now` と `--later` のどちらか 1 つでない、`--until` だけ、`--later` に `--until` が無い（決めたこと 13。日付の無い「置いておく」は束に足す）、日付が `YYYY-MM-DD` でない、`--see` を束でなく受けた、束の名前が形に合わない、してほしいことか理由が空か 2 行以上か `-` で始まる。置いておく印を書く回（束と `--later`）を打った端末が `config.yaml` の `chief_of_staff` でなければ、終了コード 1 で何も書かない。
- `andon task call <束の id> [--carry <番号,…>]` は、束の `later` と `later_until` を消して呼ぶ行にし、`--carry` の行を置いてある束へ持ち越す（無ければ作る。呼んだ束は除く）。済んだ行の持ち越しと、無い行は断る。もう持ち越した行は飛ばす（打ち直し）。打てるのは Chief of Staff の端末だけ。
- `andon task close <束の id> [<番号,…>] [--bad <番号,…>]` は、行を済みにし、開いている行の数を `残りの行: <数>` で出す。`--bad` の行はおかしかった行で、両方に名指した行は `bad` にする。持ち越した行と無い行は断り、済んだ行は飛ばす。課題を閉じるのは今までどおり Chief of Staff の `kanban done` である。

## 32. PR の Artifact を出した記録（`published.json`）

`andon issue publish <id>` が、判定した head について PR の Artifacts（GitHub の public preview）に何を出したかの記録（[ADR-0085](adr/0085-pr-artifacts.md) 決めたこと 5）。置き場は課題の `library/artifacts/published.json`。書くのはこの command だけで、`--dry-run` では書かない。

```json
{
  "issue": "S-0012",
  "heads": [
    {
      "head": "1111111111111111111111111111111111111111",
      "at": "2026-12-16T05:00:20Z",
      "attempts": 2,
      "ok": false,
      "artifacts": [
        {"name": "検証", "hash": "sha256:5f1d0b6e2a4c8d9e7f3a1b2c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f70", "ok": true},
        {"name": "レビュー", "hash": "sha256:0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9", "ok": false, "error": "gh api の PUT が通らない: HTTP 503: Artifact storage is temporarily unavailable"}
      ]
    },
    {
      "head": "2222222222222222222222222222222222222222",
      "at": "2026-12-16T06:10:02Z",
      "attempts": 1,
      "ok": true,
      "artifacts": [
        {"name": "検証", "hash": "sha256:9f8e7d6c5b4a39281706f5e4d3c2b1a09f8e7d6c5b4a39281706f5e4d3c2b1a0", "ok": true},
        {"name": "レビュー", "hash": "sha256:1029384756afbecd1029384756afbecd1029384756afbecd1029384756afbecd", "ok": true}
      ]
    }
  ]
}
```

| キー | 意味 |
|---|---|
| `issue` | 課題 |
| `heads[]` | 判定した head ごとに 1 行（古い順）。同じ head は 1 行で、打ち直すたびに書き直す |
| `heads[].head` | gate が判定した head（いちばん新しい gate の記録の head）。Artifact はこの commit に結び付ける（PUT の `commit_oid`） |
| `heads[].at` | 最後の回が終わった時刻（UTC） |
| `heads[].attempts` | その head を打った回数。材料が読めずに諦めた回も数える |
| `heads[].ok` | 最後の回で、出す Artifact を全部書けた。材料の無い Artifact は出さないので、出すものが無かった head は `artifacts` が空で `ok: true` |
| `heads[].error` | Artifact を 1 つも作れずに止まった理由（`report.json`・kanban の履歴・`runs/` が読めない）。1 行。`ok` のときは書かない。Artifact を作れた回の理由（gate の記録の PR の URL が読めない・PUT の失敗・上限の時間切れ）は、Artifact ごとの `error` に書く |
| `heads[].artifacts[]` | Artifact ごとの結果。`name` は固定の名前（`検証`・`レビュー`・`変更の案内`・`画面の前後`。後の 2 つは担当が `andon issue attach` で渡したときだけ。決めたこと 4）、`hash` は作った本文の sha256、`ok` は書けたか、`error` は書けなかった理由（gate の記録の PR の URL が読めない・PUT の失敗・上限の時間切れ・作り終えた本文にセルの中の語が残った。1 行） |

- **読み手**: dispatcher（`ok` の head と、`attempts` が 3 に届いた head を出し直さない。[dispatcher.md](dispatcher.md) §2.19）と、`--due` で打たれたこの command（自分の lock の中で見直す）。gate・計測・振り返りは読まない。読めない（形が違う）記録は無いと取り違えず、その課題を出さず、dispatcher のログに理由を 1 回出す。
- **出す課題**: `review` か `done` の、gate を通る課題（レビュアー・Chief Engineer・repo の無い課題・調べる課題は出さない）で、いちばん新しい gate の記録が `approve` か `needs_human` のもの。dispatcher が拾うのは、その記録が 24 時間以内のものだけ。手で打てば、24 時間を過ぎた記録でも、出し終えた head でも、いちばん新しい gate の記録の head に出し直す（1 回と数える）。手で打つ回も、課題が `review` か `done` で、いちばん新しい判定が `approve` か `needs_human` でなければ断る（`--dry-run` も同じ）。gate の記録が無いときも断る（どちらも終了コード 3）。
- **出さないとき**: `project.json` の `pr_artifacts` が `false` か、`project.json` が読めない（§11）ときは、送らず記録も書かずに終了コード 4。`--dry-run` は `project.json` を見ず、何も送らず書かずに、作った本文を標準出力に出す。`--due`（dispatcher が打つ形）は、課題の lock の中で、課題が `review` か `done` で、いちばん新しい gate の記録が `approve` か `needs_human` の 24 時間以内のもので、その head が出し終えておらず 3 回に届いていないかを見直し、当たらなければ何もせずに 0 で終わる（拾ってから起動するまでに判定が差し戻しに変わった回に出さない）。
- **送り先**: gate の記録の `pr`（判定した PR）。`report.json` の `pr` があとで書き換わっても、判定していない PR へは出さない。
- **中身**: 「検証」は `report.json` の `acceptance[]`（`text` があれば条件の文も）と `library/runs/` の記録の command・終了コード・見込み・commit・時刻で、検査の出力は載せない。「レビュー」は、レビューに数えるレビュアーの課題を作った順に並べた回ごとの `findings.json`（`text`・`checked` があれば）と、`report.json` の `waived[]`。「変更の案内」と「画面の前後」は、担当が渡したもの（§33）。外へ出す前に、秘密の形・セルのパス・そのプロジェクトの課題番号・セルの名前を省いて「［セルの中の記録のため省略］」と書き、作り終えた本文にまた当てる。残ればその Artifact は出さない（決めたこと 10）。セルの名前が repo の owner か名前と同じときは、もう外に出ている語として省かない（含むだけなら省く）（[decisions/2026-12-16-pr-artifact-cell-name-in-repo.md](decisions/2026-12-16-pr-artifact-cell-name-in-repo.md)）。
- **送り方**: `gh api -X PUT repos/<owner>/<repo>/pulls/<n>/artifacts/<名前> --input -` に `{"type": …, "body": …, "commit_oid": <head>}` を標準入力で渡す（決めたこと 12）。`type` は「画面の前後」だけ `embedded_html`（HTML）で、ほかは `generic`（Markdown）。「変更の案内」と「画面の前後」は、渡した時の commit が判定した head と同じときだけ `commit_oid` を付け、違えば付けずに先頭に渡した時の commit を書く（決めたこと 11）。1 回は全部で 20 秒を上限にし、過ぎたら残りの PUT を諦める。kanban の CLI や `project.json` を読む git が返らないときは、上限の 2 秒あとに止まる（その回は記録に残らないが、dispatcher も起動の回数を 3 回で止める）。kanban の lock も dispatcher の控えの lock も取らない。取るのは、セルで 1 つの lock（dispatcher の控えの置き場の `.publish.lock`。dispatcher から fd 3 で渡されたらそれを使い、この先で起動する command に受け継がせない）と、課題の `library/artifacts/.publish.lock` の 2 つで、どちらかを持つほかの publish がいれば終了コード 5。

## 33. 担当が渡した変更の案内と画面の前後（`attached.json`）

`andon issue attach <id>` が、担当から受け取った「変更の案内」（Markdown）と「画面の前後」の画像の組の控え（[ADR-0085](adr/0085-pr-artifacts.md) 決めたこと 8〜11）。置き場は課題の `library/artifacts/attached.json`。中身は同じ置き場の `files/<hex>.md`（案内）と `files/<hex>.png`（画像）に、中身の sha256 の名前で置く。書くのはこの command だけ。

```json
{
  "issue": "S-0012",
  "guide": {"hash": "sha256:5f1d0b6e2a4c8d9e7f3a1b2c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f70", "commit": "1111111111111111111111111111111111111111", "at": "2026-12-16T05:00:00Z"},
  "screens": [
    {"title": "設定の画面", "before": "sha256:0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9", "after": "sha256:9f8e7d6c5b4a39281706f5e4d3c2b1a09f8e7d6c5b4a39281706f5e4d3c2b1a0", "commit": "1111111111111111111111111111111111111111", "at": "2026-12-16T05:01:00Z"},
    {"title": "新しい一覧の画面", "after": "sha256:1029384756afbecd1029384756afbecd1029384756afbecd1029384756afbecd", "commit": "1111111111111111111111111111111111111111", "at": "2026-12-16T05:02:00Z"}
  ],
  "allowed": ["S-0001"]
}
```

| キー | 意味 |
|---|---|
| `issue` | 課題 |
| `guide` | 変更の案内。渡すまで無い。渡し直すと置き換わる。`hash` は中身の sha256、`commit` は渡した時の worktree の HEAD、`at` は渡した時刻（UTC） |
| `screens[]` | 画面ごとに 1 行（初めて渡した順）。同じ見出し（`title`）で渡し直すと、その行を置き換える。`before` は前の画像（前の無い新しい画面では無い）、`after` は後の画像、`commit` と `at` は渡した時のもの |
| `allowed` | 案内か見出しにあり、既定の branch との分かれ目の追跡しているファイルにもう出ている課題番号（架空の例の番号。大文字）。publish は控えの値を信じず、既定の branch でもう一度確かめて、出ている番号だけを最後の確かめで通す |

- **受け取る課題**: `doing` の、gate を通る課題（§32 の「出す課題」と同じ見分け）で、`worktree` があるもの。ほかは終了コード 3。worktree に commit していない変更（追跡しているファイルの変更。index にだけある変更も）があれば終了コード 1 で断る。控える commit について言えるものだけを受け取るため（決めたこと 11）。
- **断るとき**: 案内か見出しにセルの中の語（秘密の形・セルのパス・そのセルの課題番号・セルの名前）があれば、行の番号と何が当たったかを出して終了コード 1 で断り、何も書かない（決めたこと 10）。探す前に、外で同じに見える形へ戻す（HTML と Mermaid の文字参照・HTML の注釈・Markdown の強調とコードの記号・見えない字と結合の字・全角・ハイフンの替え字・ラテン文字に似た形の字・数学用の英数）。課題番号は、worktree の HEAD と origin の既定の branch との分かれ目の追跡しているファイルにもう出ている番号（大文字と小文字を区別する）なら通す。担当の branch に commit した写しでは通らない。案内は、注釈と空白のほかに中身のある 1,000,000 バイトまでのふつうのファイル。画像は PNG・JPEG・GIF の 20,000,000 バイト・40,000,000 画素までのふつうのファイル（デバイスや FIFO は断る）。渡されたファイルは lock を取る前に読み切る。全部の組を組んだ「画面の前後」の HTML が、出す時のいちばん長い形（どの画面も判定した head と違う形の注記）で 3,000,000 バイトを超えれば断り、前の組を残す（決めたこと 9）。
- **画面の前後の HTML**: 画像は読んで PNG に書き直し（撮った時のメタデータが落ちる）、`data:` の URL で 1 枚ずつ埋め込む。`<script>` と外の URL は使わない。見比べ方（並べる・後・前・半分ずつ重ねる・違う所）は、CSS とラジオボタンで切り替える。
- **読み手**: `andon issue publish`（§32）と、`andon issue report`（案内を渡したかを見る）。gate・dispatcher は読まない。publish は、読めない控えと、ハッシュと合わない中身を、無いと取り違えず、その Artifact（控えが読めなければ「変更の案内」と「画面の前後」の 2 つ）を出さない印にして、その回を出せなかった回に数える。「検証」と「レビュー」は巻き込まない。出し終えた head でも、そのあとに案内か画面を渡し直していれば（`at` が `published.json` のその head の `at` より新しい）、dispatcher も `--due` も出し直す。撮った commit が判定した head と違う画面には、その画面の所にも撮った commit を書く。作り終えた案内と、画面の見出しと注記に、`allowed` の番号のうち、publish の時に worktree の HEAD と既定の branch との分かれ目でもう一度確かめて出ている番号のほかは、同じ規則をもう一度当て、残ればその Artifact を出さない。worktree が無いなど確かめられなければ、どの番号も通さない。
- **lock**: 同じ課題の attach は `library/artifacts/.attach.lock` で 1 つずつにする。中身のファイルはハッシュの名前で置き、書き換えないので、publish は lock を取らずに読む。
