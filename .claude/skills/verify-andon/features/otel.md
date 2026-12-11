# ハーネスの受け口

Claude Code と Codex で起動した担当・レビュアー・Chief of Staff・Chief Engineer は、トレースとログをセルの中の受け口（`andon otel serve`。`127.0.0.1:4318`）へ送る。起動の行（`package/templates/`）が `andon otel env` の出す設定を渡し（Codex は `--codex-env` と `--codex`）、`andon otel env` は受け口が止まっていれば起動する。受け口は、個人の属性を落として秘密の形を伏せてから、課題ごとのファイル（`~/.local/state/andon/otel/<slug>/issues/<id>/traces.jsonl`）に書く。プロジェクトの `project.json` の `otel.enabled` が `false` なら送らない。

## 細かい機能

- `ot-listen` 受け口が `127.0.0.1:4318` で listen し、`GET /` が名前 `andon-otel` を返す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/otel/serve.go`、`internal/otel/env.go`
  - 照らす条件 1: 地図の「`GET /` が名前 `andon-otel` を返す」。返る名前が `andon-otel` でなければ落ちる
- `ot-applied` 当てたあと、listen している受け口のプロセス（`/opt/andon/bin/andon otel serve`）の実体が当てたパッケージで（`/proc/<pid>/exe` が `(deleted)` でない）、起動の時刻が最後に当てた時刻より後。`image/apply-main.sh` の apply と revert が受け口を止め、打ち直した boot が当てたパッケージで起動し直す。見る道: 検証の担当だけ。
  - 見るファイル: `image/apply-main.sh`
  - 照らす条件 1: 地図の「listen している受け口のプロセス（`/opt/andon/bin/andon otel serve`）」。当てたパッケージの `andon otel serve` のプロセスが無ければ落ちる
  - 照らす条件 2: 地図の「`/proc/<pid>/exe` が `(deleted)` でない」。受け口の実体が消えたファイルなら落ちる
  - 照らす条件 3: 地図の「起動の時刻が最後に当てた時刻より後」。起動が最後に当てた時刻より前の受け口なら落ちる
- `ot-records` 当てたあとに起動した Claude Code の担当の課題の `traces.jsonl` に、その課題を当てたあとに最初に起動した時刻より後で、次に当てた時刻より前の `claude_code.llm_request` の span があり、resource 属性に `andon.issue` と `andon.role` があり、`user.email` を持つ行が無い。見る道: 検証の担当だけ。
  - 見るファイル: `internal/otel/otel.go`、`internal/otel/env.go`、`internal/otel/prune.go`、`package/templates/`
  - 照らす条件 1: 地図の「最初に起動した時刻より後」。span がどれも起動より前か起動と同じ秒の行は数えない
  - 照らす条件 2: 地図の「次に当てた時刻より前」。検証する commit のあとに別の commit を当てていれば、その時刻より後の span だけの行は数えない
  - 照らす条件 3: 地図の「resource 属性に `andon.issue` と `andon.role` があり」。どちらかの無い行は数えない
  - 照らす条件 4: 地図の「`claude_code.llm_request` の span があり」。モデルの呼び出しの span の無い行は数えない
  - 照らす条件 5: 地図の「`user.email` を持つ行が無い」。`user.email` を持つ行があれば落ちる
- `ot-codex` 当てたあとに Codex のプロファイル（`codex`・`codex-review`）で起動した課題の置き場に、その課題を当てたあとに最初に起動した時刻より後で、次に当てた時刻より前の時刻を持つ Codex の記録（`traces.jsonl` か `logs.jsonl`）の行が 1 行以上あり、その行の resource 属性に `andon.issue` と `andon.role` があり、ファイルのどの行も `user.email` を持たず、`codex.tool_result` の `output` を持つ行も無い。見る道: 検証の担当だけ。
  - 見るファイル: `internal/otel/env.go`、`internal/otel/otel.go`、`package/templates/codex.md`、`package/templates/codex-review.md`
  - 照らす条件 1: 地図の「最初に起動した時刻より後」。時刻がどれも起動より前か起動と同じ秒の行は数えない
  - 照らす条件 2: 地図の「次に当てた時刻より前」。検証する commit のあとに別の commit を当てていれば、その時刻より後の時刻だけを持つ行は数えない
  - 照らす条件 3: 地図の「resource 属性に `andon.issue` と `andon.role` があり」。どちらかの無い行は数えない
  - 照らす条件 4: 地図の「Codex のプロファイル（`codex`・`codex-review`）で起動した」。Claude Code のプロファイルで起動した課題の記録は数えない
  - 照らす条件 5: 地図の「ファイルのどの行も `user.email` を持たず」。数えない時刻の行でも、`user.email` を持つ行があれば落ちる
  - 照らす条件 6: 地図の「`codex.tool_result` の `output` を持つ行も無い」。数えない時刻の行でも、`output` を持つ行があれば落ちる
- `ot-restart` 受け口を止めてから担当を起動すると、起動が通り、起動のあと受け口が listen している。その担当の端末を片付けたあとも listen している。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `internal/otel/env.go`、`internal/otel/serve.go`、`package/templates/`
  - 照らす条件 1: 地図の「見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む」。道は受け口を止めて担当を起動する確かめを動かさないので、ot-restart を ok にしない
- `ot-trace` `ot-records` が記録を数えた課題の 1 つで、当てたパッケージの `andon issue trace <id> --otlp` が終了コード 0 で、出力の span がどれも同じ traceId を持ち、親の無い span が 1 つだけで、ほかの span はどれも親を辿るとその span に届き、ハーネスの `claude_code.llm_request` の span が入り、`claude_code.interaction` の 1 つ以上が同じ session の起動の span の下に入っている。課題は、置き場の記録（課題とそのレビュアーの課題の `traces.jsonl`）に `claude_code.interaction` のあるものを先に選ぶ。数えた課題のどれにもまだ無ければ（どれも最初のターンの途中）、interaction の部分は確かめられず、note を出して未確認になる（トレースの形はそのときも見る）。数えた課題のレビュアーの課題に dispatcher の控えの `gone` の項目があれば、その課題の流れでも（interaction のある課題を選んで別になったときは、その課題の流れも打って）、項目の数だけ「端末が死んでいた」の段がレビューの段の下に出る（そういう課題が無ければ note を出し、その部分は未確認）。依頼書が wiki のページを名指す課題と、`report.json` に申告（`gaps`）のある課題を 1 件ずつ探し、`andon issue trace <id> --json` にそれぞれ段 `brief_wiki`・`gaps` が出る（ADR-0061 決めたこと 16。そういう課題が無ければ note）。`ot-records` が数えた課題が無ければ（`ot-records` が未確認の回）、流れを打つ課題が無いので、理由を書いた note を出して未確認になる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/trace/trace.go`、`internal/ledger/issuefile.go`、`internal/trace/harness.go`、`internal/trace/output.go`、`internal/trace/knowledge.go`
  - 照らす条件 1: 地図の「`andon issue trace <id> --otlp` が終了コード 0」。終了コードが 0 でなければ落ちる
  - 照らす条件 2: 地図の「出力の span がどれも同じ traceId を持ち」。span の traceId が 2 種以上か、traceId の無い span があれば落ちる
  - 照らす条件 3: 地図の「親の無い span が 1 つだけ」。親の無い span が 1 つでなければ落ちる
  - 照らす条件 4: 地図の「ハーネスの `claude_code.llm_request` の span が入り」。出力にモデルの呼び出しの span が無ければ落ちる
  - 照らす条件 5: 地図の「`claude_code.interaction` の 1 つ以上が同じ session の起動の span の下に入っている」。出力に interaction があるのに、どれも同じ session の起動の下に無ければ落ちる
  - 照らす条件 6: 地図の「置き場の記録（課題とそのレビュアーの課題の `traces.jsonl`）に `claude_code.interaction` のあるもの」。置き場の記録に interaction があるのに、出力に interaction が無ければ落ちる
  - 照らす条件 7: 地図の「数えた課題のどれにもまだ無ければ（どれも最初のターンの途中）、interaction の部分は確かめられず、note を出して未確認になる」。どの課題の置き場の記録にも出力にも interaction が無ければ、ok にも FAIL にもせず未確認にする
  - 照らす条件 8: 地図の「の段がレビューの段の下に出る」。レビュアーの課題に `gone` の項目がある課題の流れで、レビューの段の下の「端末が死んでいた」の段の数が項目の数と違えば落ちる
  - 照らす条件 9: 地図の「依頼書が wiki のページを名指す課題」。その課題の `andon issue trace <id> --json` に段 `brief_wiki` が無ければ落ちる
  - 照らす条件 10: 地図の「`report.json` に申告（`gaps`）のある課題」。その課題の `andon issue trace <id> --json` に段 `gaps` が無ければ落ちる
  - 照らす条件 11: 地図の「ほかの span はどれも親を辿るとその span に届き」。親が出力に無いか、親を辿ると循環するか、spanId の無い span があれば落ちる
  - 照らす条件 12: 地図の「`ot-records` が数えた課題が無ければ」。ok にせず、`ot-records` が数えた課題が無いことを理由に書いた note を出す
- `ot-trace-codex` 当てたあとに Codex のプロファイルで起動した課題のうち、置き場の記録（`traces.jsonl`）に打たれたプロンプトのターン（`turn/start` の span のうち `rpc.request_id` が `temporary-` で始まらないもの）のある最初の課題で、当てたパッケージの `andon issue trace <id> --json` に記録のターンと同じ数のプロンプト 1 つ分（kind `interaction`・名前 `turn/start`）が出て、どれも下にターンの span を持つ（`summary.spans` が 2 以上）。プロンプトのトークン（`summary.tokens` の 4 種の和）の合計が、記録の打たれたプロンプトのターンと同じ trace の `session_task.turn` の `codex.turn.token_usage.*` の和と同じで、人が読む表（`andon issue trace <id>`）のプロンプトの行の 1 つ以上がトークンを出す。Codex の端末が一時のスレッドで自分で打つターンはプロンプトに数えない。そういう課題が無いか、記録のターンのトークンの和が 0 なら note を出して未確認。検証する間の端の時刻（当てた時刻・次に当てた時刻・dispatcher が切り替わった時刻）が秒までの UTC の Z の形で読めなければ、起動を当てた間で絞れないので、数えずに note を出して未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/trace/harness.go`、`internal/trace/output.go`
  - 照らす条件 1: 地図の「記録のターンと同じ数のプロンプト 1 つ分」。出力のプロンプトの数が記録の打たれたプロンプトのターンの数と違えば落ちる（一時のスレッドのターンをプロンプトに数えても落ちる）
  - 照らす条件 2: 地図の「どれも下にターンの span を持つ（`summary.spans` が 2 以上）」。下にターンの span の無いプロンプトがあれば落ちる
  - 照らす条件 3: 地図の「プロンプトのトークン（`summary.tokens` の 4 種の和）の合計が」。出力のプロンプトのトークンの合計が、記録の打たれたプロンプトのターンの `session_task.turn` のトークンの和と違えば落ちる
  - 照らす条件 4: 地図の「人が読む表（`andon issue trace <id>`）のプロンプトの行の 1 つ以上がトークンを出す」。記録のターンにトークンがあるのに、表のプロンプトの行のどれにもトークンが出なければ落ちる
  - 照らす条件 5: 地図の「記録のターンのトークンの和が 0 なら note を出して未確認」。トークンの無い記録では、ok にせず note を出す
  - 照らす条件 6: 地図の「検証する間の端の時刻（当てた時刻・次に当てた時刻・dispatcher が切り替わった時刻）が秒までの UTC の Z の形で読めなければ」。上の端の無いまま起動を数えて ok にせず、読めない時刻を理由に書いた note を出す
- `ot-breakdown-codex` `ot-trace-codex` が選んだ課題に、当てたあとに当てた dispatcher が書いた結果の記録（`library/outcome.json`）があれば、内訳の `interactions` が置き場の記録の打たれたプロンプトのターンの数と同じ。一時のスレッドのターンは数えない。内訳のトークン（`tokens` の 4 欄）が、置き場の記録の Codex のターンの span（`session_task.turn`）の全部（一時のスレッドのターンも）のトークンを内訳と同じに 4 つに分けて足したものと、欄ごとに同じ。記録のターンのうち、キャッシュの書きが無いのに `input_tokens` から `cached_input_tokens` を引いた数が `non_cached_input_tokens` と合わないものがあれば落ちる。そういう課題か結果の記録が無ければ note を出して未確認。記録のターンのトークンの和が 0 なら note を出して未確認。検証する間の端の時刻（当てた時刻・次に当てた時刻・dispatcher が切り替わった時刻）が秒までの UTC の Z の形で読めなければ、数えずに note を出して未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/trace/breakdown.go`、`internal/trace/harness.go`、`internal/dispatcher/outcome.go`
  - 照らす条件 1: 地図の「内訳の `interactions` が置き場の記録の打たれたプロンプトのターンの数と同じ」。結果の記録の内訳の interactions が記録の打たれたプロンプトのターンの数と違えば落ちる
  - 照らす条件 2: 地図の「検証する間の端の時刻（当てた時刻・次に当てた時刻・dispatcher が切り替わった時刻）が秒までの UTC の Z の形で読めなければ、数えずに note を出して未確認」。上の端の無いまま結果の記録を読んで ok にせず、読めない時刻を理由に書いた note を出す
  - 照らす条件 3: 地図の「内訳のトークン（`tokens` の 4 欄）が」。結果の記録の内訳のトークンの 4 欄のどれかが、置き場の記録の `session_task.turn` の `codex.turn.token_usage.*` を内訳と同じに分けて足したもの（`claude_code.llm_request` があればその分も）と違えば落ちる（Codex のターンをトークンに数えなくても、キャッシュの読み書きを入力に入れたままにしても、読みと書きを取り違えても落ちる）
  - 照らす条件 4: 地図の「記録のターンのトークンの和が 0 なら note を出して未確認」。トークンの無い記録では、ok にせず note を出す
  - 照らす条件 5: 地図の「`input_tokens` から `cached_input_tokens` を引いた数が `non_cached_input_tokens` と合わないもの」。キャッシュの読みの欄だけが名前を変えると、内訳も道も読みを 0 と読んで 4 欄が揃うので、記録の別の欄と照らして落とす
- `ot-breakdown` 当てたあとに当てた dispatcher が書いた（dispatcher が切り替わった時刻から、次の dispatcher に切り替わる時刻まで）、Claude Code の担当の課題の結果の記録（`library/outcome.json`）に `breakdown` があり、そのトークンの合計（4 種の和）から、課題の置き場の記録（`traces.jsonl`）の会話の記録に残らない裏の呼び出しのトークンを引いた数が、同じ記録の `sessions[].cost` のトークンの合計の上下 5% に入る。内訳はモデルの呼び出しの全部を数え、セッションの記録は会話の記録（本筋とサブエージェント）に残る呼び出しだけを数えるので、裏の呼び出し（`query_source_safe` が `repl_main_thread` でも `agent.` で始まる名前でもないもの。プロンプトの提案・compact・タイトル作り・サブエージェントの要約など）の分だけ内訳が多い。置き場の記録が無いか開けなければ比べない。`ok   ot-breakdown` の行は、上下 5% に入った課題が 1 件以上あるときだけ出て、件数はその課題の数になる。検証する間の端の時刻（当てた時刻・次に当てた時刻・dispatcher が切り替わった時刻）が秒までの UTC の Z の形で読めなければ、結果の記録を読む間の上の端が決まらないので、比べずに note を出して未確認。見る道: 検証の担当だけ。
  - 見るファイル: `internal/trace/breakdown.go`、`internal/dispatcher/outcome.go`、`internal/ledger/worked.go`、`schema/outcome.schema.json`
  - 照らす条件 1: 地図の「`library/outcome.json`）に `breakdown` があり」。結果の記録に内訳のキーがある
  - 照らす条件 2: 地図の「`sessions[].cost` のトークンの合計の上下 5% に入る」。内訳のトークンの合計から裏の呼び出しの分を引いた数がセッションの記録のトークンの合計の上下 5% に入る
  - 照らす条件 3: `internal/trace/breakdown.go` の `BreakdownOf`。置き場に記録があれば、内訳は null でない
  - 照らす条件 4: 地図の「dispatcher が切り替わった時刻から」。切り替わる前に前の dispatcher が書いた結果の記録を読まない
  - 照らす条件 5: 地図の「次の dispatcher に切り替わる時刻まで」。次の dispatcher に切り替わったあとに書いた結果の記録を読まない
  - 照らす条件 6: 地図の「`query_source_safe` が `repl_main_thread` でも `agent.` で始まる名前でもないもの」。本筋とサブエージェントの会話の呼び出しは、裏の呼び出しとして内訳から引かない
  - 照らす条件 7: 地図の「置き場の記録が無いか開けなければ比べない」。置き場の記録を読めないときに、裏の呼び出しを 0 と読んで引く前の数で ok にしない
  - 照らす条件 8: 地図の「`ok   ot-breakdown` の行は、上下 5% に入った課題が 1 件以上あるときだけ出て」。比べた課題がどれも上下 5% に入らなければ ok の行を出さない
  - 照らす条件 9: 地図の「検証する間の端の時刻（当てた時刻・次に当てた時刻・dispatcher が切り替わった時刻）が秒までの UTC の Z の形で読めなければ、結果の記録を読む間の上の端が決まらない」。上の端の無いまま結果の記録を比べて ok にせず、読めない時刻を理由に書いた note を出す
  - 照らす条件 10: 地図の「秒までの UTC の Z の形で読めなければ」。ずれの付いた時刻（`+01:00`）の端を字の順で比べて、別の dispatcher の結果の記録を読んで ok にせず、その時刻を理由に書いた note を出す
- `ot-knowledge` `ot-breakdown` が読んだ結果の記録のうち、内訳にモデルの呼び出しの記録がある課題ごとに、内訳に知識の読み `knowledge` のキーがある。そのうち 1 件以上に、読んだ wiki のページ（`pages`）がある（ADR-0061 受け入れ条件 13 の前半）。見る道: 検証の担当だけ。
  - 見るファイル: `internal/trace/knowledge.go`、`internal/trace/breakdown.go`、`internal/dispatcher/outcome.go`、`schema/outcome.schema.json`
  - 照らす条件 1: 地図の「内訳に知識の読み `knowledge` のキーがある」。内訳にモデルの呼び出しの記録があれば、knowledge のキーがある
  - 照らす条件 2: `internal/trace/knowledge.go` の `knowledge`。置き場の記録が名指した wiki のページを、内訳のページに数える
- `ot-ciwait` `ot-breakdown` が読んだ結果の記録のうち、課題の置き場の記録で `hc run --bg` で裏に回した checks（`gh pr checks`・`gh run watch`）の Bash のすぐ次に、同じセッションの Bash が `hc wait <宛先>` で新しい宛先を 1 秒以上待った課題ごとに、内訳の CI 待ち `waits.ci_ms` がその待ちの時間以上ある。それより前に回した端末の宛先がまだ記録に出ていない所は、待った宛先がどの端末か決まらないので比べない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/trace/breakdown.go`、`internal/dispatcher/outcome.go`
  - 照らす条件 1: 地図の「内訳の CI 待ち `waits.ci_ms` がその待ちの時間以上ある」。CI 待ちが、裏の checks を待った時間以上ある
  - 照らす条件 2: 地図の「同じセッションの Bash が `hc wait <宛先>` で新しい宛先を 1 秒以上待った課題ごとに」。裏に回したのと同じセッションで checks を待った課題がある

## 辿り着き方（利用者から）

- Chief of Staff が `andon issue start <id>` で担当を起動する（dispatcher が起動するレビュアーも同じ）。起動の行が `andon otel env` を打つ。
- セルが立つとき、`andon boot` が受け口を起動する。
- オーナーが `project.json` に `"otel": {"enabled": false}` を書いて commit すると、次の起動から送らない。
- オーナーか役が、プロジェクトの置き場で `andon issue trace <id>` を打ち、課題 1 件の流れを表か `--json` か `--otlp` で読む（読むだけ）。
- 担当の課題が片付く（`andon issue finish`・Chief of Staff の `kanban done`）と、次の見回りで dispatcher が結果の記録に内訳 `breakdown` を書く。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。
- 当てた時刻より後に、Chief of Staff か dispatcher が Claude Code のプロファイルで1つ以上の端末を起動し、その担当が 1 ターン以上動いている。無ければ `ot-records` は終了コード 3（未確認）。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh otel <検証する commit>` を打つ。受け口に `GET /` を打ち、置き場のファイルを読むだけで、何も起動しない・止めない。道は前の段が落ちても後ろの段を止めず、細かい機能ごとに `ok`・`FAIL`・`note` のどれかを出す。終了コードは全部の段を回したあとで決まり、`FAIL` が 1 つでもあれば 1、`ot-records`・`ot-trace` が未確認か、次に当てた時刻が読めなければ 3。
- **受け口を読む（`ot-listen`）。** `ok   ot-listen` が見えれば、受け口が listen している。
- **受け口が当てたパッケージで動いているかを読む（`ot-applied`）。** `ok   ot-applied` が見えれば、受け口の実体は当てたパッケージで、当てたあとに起動している。`fail` なら当てる道具が受け口を起動し直していない（前のパッケージの受け口が、前のコードで記録を書いている）。
- **記録を読む（`ot-records`。ADR-0060 受け入れ条件 14）。** 記録は、Chief of Staff が起動した担当が 1 ターン以上動いたあとに読む。当てたあとの起動ごとに、課題の `traces.jsonl` の数が出る。`ok   ot-records` が見えれば、`claude_code.llm_request` と `andon.issue`・`andon.role` が載り、`user.email` が落ちている。証拠には、同じ置き場に打った `jq -cR --argjson t <起動の次の秒> --argjson u <次に当てた時刻> 'fromjson? | select(any(.resourceSpans[0]?.scopeSpans[]?.spans[]?; .name == "claude_code.llm_request" and ((.startTimeUnixNano | tonumber) | . >= $t and ($u == 0 or . < $u)))) | .resourceSpans[0].resource.attributes | map(select(.key | startswith("andon.")))' ~/.local/state/andon/otel/<slug>/issues/<id>/traces.jsonl | sort -u` の出力と、`grep -c '"user.email"' <同じファイル>` が 0 であることを添える。jq の式は道と同じく、起動より後で次に当てた時刻より前の行だけを読む。`<起動の次の秒>` は、道の出力のその課題の起動の時刻を `echo $(( $(date -u -d <起動の時刻> +%s) + 1 ))000000000` でナノ秒にしたもの。`<次に当てた時刻>` は、道の出力の次に当てた時刻を `echo $(date -u -d <次に当てた時刻> +%s)000000000` でナノ秒にしたもので、今も当たっていれば 0。`user.email` の grep は道と同じく、ファイルの全部を見る。
- **課題 1 件の流れを出す（`ot-trace`。ADR-0060 受け入れ条件 8〜10 のセルの本物での確かめ）。** `ot-records` が数えた課題から選ぶ。`ot-records` が落ちた回も、数えた課題があれば動く。数えた課題が無ければ `note ot-trace` が出て未確認になる。`ok   ot-trace` が見えれば、本物の kanban と置き場から 1 本のトレースが出て、ハーネスの記録が起動の下に結ばれている。数えた課題のどれの置き場の記録にも `claude_code.interaction` がまだ無ければ `note ot-trace` が出て、`ot-trace` は未確認になり、道は終了コード 3 で終わる（選び方と判定は `scripts/trace.sh`）。検証の担当自身の課題も数えられるが、interaction のある課題が先に選ばれる。ほかの担当が 1 ターン終えたあとで打ち直す。出力か置き場の記録に interaction があるのに、同じ session の起動の下に入らなければ `FAIL` になる。`note ot-trace` が出たら、どの部分（レビュアーの端末が死んでいた間、段 `brief_wiki`・`gaps`）を確かめていないかを報告に書く。表の形は `cd <プロジェクトの置き場> && andon issue trace <id>` で読み、証拠に添える。
- **Codex のターンがプロンプトとして木に入るかを読む（`ot-trace-codex`）。** 当てたあとに Codex のプロファイル（`codex-review` のレビュアーなど）で起動した課題が 1 ターン以上動いたあとで打つ。`ok   ot-trace-codex` が見えれば、その課題の置き場の記録の打たれたプロンプトのターンが、`andon issue trace <id> --json` にプロンプト 1 つ分として下のターンの span ごと入っている。人が読む表は `cd <プロジェクトの置き場> && andon issue trace <id>` で、起動の下に `プロンプト` の行がターンの数だけ出る。打たれたプロンプトのターンを持つ課題がまだ無ければ `note ot-trace-codex` が出て未確認になる（道の終了コードは変えない）。記録のターンにまだトークンが無ければ（ターンが終わっていない）`note ot-trace-codex` が出て未確認になる。プロンプトのトークンが記録のターンのトークンの和と違えば `FAIL` になり、証拠には道の `-- ot-trace-codex:` の行（記録と出力のトークン）を添える。
- **Codex の課題の内訳のプロンプトの数とトークンを読む（`ot-breakdown-codex`）。** `ot-trace-codex` と同じ課題を読む。`ok   ot-breakdown-codex` が見えれば、その課題が片付いたあとに dispatcher が書いた結果の記録の内訳の `interactions` が、置き場の記録の打たれたプロンプトのターンの数と同じで、内訳のトークンの 4 欄が置き場の記録の Codex のターンのトークンと欄ごとに同じ。課題がまだ片付いておらず結果の記録が無ければ `note ot-breakdown-codex` が出て未確認になる。Chief of Staff に、Codex のレビュアーの課題を 1 件片付けてもらってから打ち直す。証拠には、`jq -c '{issue, i: .breakdown.interactions, t: .breakdown.tokens}' <その outcome.json>` の出力を添える。
- **結果の記録の内訳を読む（`ot-breakdown`。ADR-0060 受け入れ条件 16）。** 前の段の結果によらず動く。dispatcher が切り替わった時刻から次の dispatcher に切り替わる時刻までに dispatcher が書いた（`at` がその間にある）Claude Code の担当の課題の `outcome.json` ごとに、`breakdown` のトークンの合計と `sessions[].cost` のトークンの合計と、その差の割合が出る。`ok   ot-breakdown` が見えれば、内訳が書かれ、内訳の合計から置き場の記録の裏の呼び出しの分を引いた数とセッションの記録の合計が上下 5% に入る（課題ごとに、引いた裏の呼び出しのトークンの行も出る）。ok の行の件数は上下 5% に入った課題の数で、入らなかった課題は `FAIL` の行になる。比べた課題がどれも入らなければ ok の行は出ない。片付いた課題がまだ無ければ `note` が出て未確認になる（道の終了コードは変わらない）。前に当てた commit を検証する回（`drive.sh` の2つ目の引数に前の commit を渡す）は、次の dispatcher に切り替わったあとに書いた結果の記録を比べず、「次の dispatcher に切り替わった <時刻> から後」の `note` が出る。done になって 10 分を過ぎても結果の記録が無い課題、置き場に記録があるのに内訳が `null` の課題、`breakdown` のキーが無い課題は `FAIL` になる（判定は `scripts/breakdown.sh`）。Chief of Staff に、試しの課題を 1 件片付けてもらってから打ち直す。`FAIL` なら、端末を片付けるときに最後の分が受け口へ送られ切っていないか（その課題の `traces.jsonl` の最後の行の時刻と、`log.jsonl` の done の行の時刻を比べる）を調べ、結果を報告に書く。証拠には、`jq -c '{issue, b: ([.breakdown.tokens[]] | add), s: ([.sessions[].cost.tokens // {} | .[]] | add)}' <その outcome.json>` の出力を添える。
- **結果の記録の知識の読みを読む（`ot-knowledge`。ADR-0061 受け入れ条件 13 の前半）。** `ot-breakdown` と同じ結果の記録を読み、課題ごとに目録の読みの数と読んだページが出る。`ok   ot-knowledge` が見えれば、wiki のページを読んだ担当の課題の内訳に、そのページが数えられている。読んだページのある課題がまだ無ければ `note` が出て未確認になる。Chief of Staff に、wiki のページを読む担当の課題を 1 件片付けてもらってから打ち直す。内訳にモデルの呼び出しの記録があるのに `knowledge` のキーが無ければ `FAIL` になる（判定は `scripts/breakdown.sh`）。受け入れ条件 13 の後半（申告を 1 件書いた課題を片付けたあとの `andon triage collect` に種類 `gap` の項目がある）は、この道では見ない。検証の担当が `andon triage collect` を打って読み、報告に書く。証拠には、`jq -c '{issue, k: .breakdown.knowledge}' <その outcome.json>` の出力を添える。
- **結果の記録の CI 待ちを読む（`ot-ciwait`）。** `ot-breakdown` と同じ結果の記録を読み、課題の置き場の記録で `hc run --bg` で裏に回した checks を `hc wait` で待った課題ごとに、内訳の CI 待ちと、裏の checks を待った最も長い 1 回の時間が出る。`ok   ot-ciwait` が見えれば、裏で待った checks の時間が内訳の CI 待ちに入っている。そういう課題がまだ無ければ `note` が出て未確認になる。Chief of Staff に、PR を出して checks を裏で待った担当の課題を 1 件片付けてもらってから打ち直す。CI 待ちがその時間より短ければ `FAIL` になる（判定は `scripts/breakdown.sh`）。証拠には、`jq -c '{issue, ci: .breakdown.waits.ci_ms}' <その outcome.json>` の出力を添える。
- **Codex の記録を読む（`ot-codex`。ADR-0060 受け入れ条件 17）。** 記録は、当てたあとに Codex のプロファイルで起動したレビュアー（か担当）が 1 ターン以上動いたあとに読む。Codex の起動ごとに、課題の `traces.jsonl` と `logs.jsonl` の行の数が出る。`ok   ot-codex` が見えれば、Codex の記録が課題に結ばれて書かれ、個人の属性とツールの出力の写しが落ちている。記録が無いときは `note` が出て、道の終了コードは変わらない（受け入れ条件 17 は、無いこと自体を報告に書く条件）。そのときは、`hc read <その起動の端末>` で Codex が立ち上がったかと、受け口のログ（`/tmp/andon-otel.log` の「書かずに捨てた」の行）を読み、どちらの欠けかを報告に書く。証拠には、`jq -cR --argjson t <起動の次の秒> --argjson u <次に当てた時刻> 'fromjson? | select(any(.. | objects | (.startTimeUnixNano?, .timeUnixNano?, .observedTimeUnixNano?) | select(. != null) | tonumber; . >= $t and ($u == 0 or . < $u))) | (.resourceSpans // .resourceLogs)[0].resource.attributes | map(select(.key | startswith("andon.")))' ~/.local/state/andon/otel/<slug>/issues/<id>/*.jsonl | sort -u` の出力と、`grep -c '"user.email"' <同じファイル>` が 0 であることを添える。`<起動の次の秒>` と `<次に当てた時刻>` は `ot-records` の証拠と同じに求める。jq の式は起動より後で次に当てた時刻より前の行だけを読み、`user.email` の grep はファイルの全部を見る。
- **受け口が止まっていても起動が通ることを読む（`ot-restart`。ADR-0060 受け入れ条件 15）。** 検証の担当は自分で担当を起動しない。報告の `## Next` に「受け口を止めてから試しの課題を 1 件起動する」と書き、Chief of Staff に頼む。止め方は、`ss -ltnp 'sport = :4318'` で受け口の PID を引いて `kill <PID>` する（`pkill -f` は使わない）。止めたあと `curl -s -m 2 http://127.0.0.1:4318/` が返らないことを確かめる。Chief of Staff が起動した担当の端末を `hc read <address>` で読み、Claude Code が立ち上がったことを確かめる。起動のあと `curl -s -m 2 http://127.0.0.1:4318/` が `andon-otel` を返すこと、その担当の端末が片付いたあと（`hc get <address>` が見つからない）にも同じく返すことを確かめ、打った command と出力を報告に書く。

## 変えたら動かすパス

- `internal/otel/`
- `internal/trace/`
- `package/templates/`
- `image/apply-main.sh`
- `internal/dispatcher/outcome.go`
- `internal/ledger/worked.go`
- `internal/ledger/issuefile.go`
- `schema/outcome.schema.json`

## 既に見ている検査

- `go test ./internal/otel/`（受け口の受けて書く処理・片付け・`andon otel env` の出す並びと送らない場合・template の行が `andon otel env` を渡すこと・Codex の見本〈ソースから組んだ形〉の振り分けと落とす属性）
- `go test ./internal/dispatcher/`（片付けが `project.json` の寿命と上限を読む）
- `go test ./internal/delegate/`（`project.json` の `otel` の形）
- `go test ./internal/trace/`（`andon issue trace` の段の導き方・起動への結び方・`--otlp` の 1 本のトレース・記録が無いときの 1 行。内訳の数え方。偽の記録と偽の置き場で）
- `go test ./internal/trace/` の `TestTraceCodexTurnIsPrompt`・`TestTraceCodexTurnOpen`（Codex の本物の記録の形を写した見本で、`turn/start` がプロンプト 1 つ分になり、一時のスレッドのターンが外に残り、ターンの途中は続いているになる）
- `go test ./internal/dispatcher/` の `TestOutcomeBreakdown`（受け口に見本を POST した置き場から、結果の記録に内訳が入り、レビュアーの課題の分が親に入らず、記録の無い課題は `null`）
- `go test ./internal/dispatcher/` の `TestOutcomeBreakdownKnowledge`（受け口に wiki のページと目録を読むツールの span を POST した置き場から、結果の記録の内訳に知識の読みが入り、wiki の外のファイルは数えない）

## 落とし穴

- 置き場の記録は、担当が 1 ターン以上動いて Claude Code が送ったあとにできる。起動した直後に読むと記録が無く、`ot-records` は未確認になる。壊れに数えない。
- `ot-records` と `ot-codex` は、起動より後の時刻（span の `startTimeUnixNano`。Codex のログは `observedTimeUnixNano` も）の行だけを数える。同じ課題の前の起動の記録だけが置き場に残っていても数えず、`ot-records` は未確認に、`ot-codex` は記録が無いの `note` になる。起動の記録の時刻は秒までなので、起動と同じ秒の行も数えない。前に当てた commit を検証するときは、次に当てた時刻より後の時刻だけを持つ行も数えない（次に当てたあとに起動し直した記録は、次の commit の記録）。`user.email` と `codex.tool_result` の `output` は、前の行も次に当てたあとの行も含めてファイルの全部を見る。
- Claude Code は interaction の span（`claude_code.interaction`）をターンの終わりに送る。モデルの呼び出し（`claude_code.llm_request`）はターンの途中から届くので、最初のターンの途中の課題は `ot-records` に数えられても、置き場の記録に interaction がまだ無い。数えた課題のどれもがそうなら、`ot-trace` は未確認になる。壊れに数えない。
- `ot-records` は Codex の起動を数えない（Codex は `ot-codex` が読む）。Codex の送る中身は、`codex-review` で起動したレビュアーをセルで動かして確かめた（記録が課題に結ばれ、`user.email` と `codex.tool_result` の `output` を持つ行が無い）。Codex のバージョンが上がると送る中身が変わりうるので、バージョンを上げたあとは `ot-codex` を読み直す。Codex の記録が無いことは、`ot-codex` の `note` として報告に書き、壊れには数えない。
- 当てた記録の時刻（当てた時刻・次に当てた時刻・dispatcher が切り替わった時刻）が秒までの UTC の Z の形（`2026-01-01T00:00:00Z`）で読めない（日時の形でない・`+01:00` などのずれが付く・秒の下の桁が付く）と、検証する間の端が決まらない。道は時刻を字の順で比べるので、端が無くなるかずれたまま別の commit の記録まで数えないよう、その間で絞る段（当てた間なら `ot-codex`・`ot-records`・`ot-trace-codex`・`ot-breakdown-codex`・`ot-breakdown`・`ot-knowledge`・`ot-ciwait`、dispatcher が切り替わった間なら `ot-breakdown`・`ot-knowledge`・`ot-ciwait`）は数えずに読めない時刻を書いた `note` を出し、道は 3（未確認）で終わる。当てた間の端が読めなければ、`ot-records` が数えないので `ot-trace` も未確認になる。当てた記録（`/opt/andon/applied.json`）を読み、壊れた時刻を報告に書く。
- `project.json` の `otel.enabled` が `false` のプロジェクトでは、記録が無いのが正しい。読む前に `project.json` を見る。
- 受け口を止めると、止めている間の記録は欠ける。`ot-restart` を確かめたら、受け口が listen していることを最後にもう一度確かめる。
- `image/apply-main.sh apply` は受け口を止めて当てたパッケージで起動し直す（`ot-applied`）。それより前のバージョンの道具で当てたときや、起動し直しに失敗したときは、受け口が当てる前から動き続ける。検証する commit を当てる前から動く受け口は、その commit の `internal/otel/` の変更（落とす属性など）を持たない。`ot-listen` の下に受け口の起動の時刻と実体が出て、当てる前から動いていれば `note ot-listen` が出る。そのときの `ot-codex`・`ot-records` の落とした・残ったの判定は、`ok` も `FAIL` も前のコードの受け口の結果で、検証する commit の受けて書く処理は未確認になる。受け口の実体の commit（当てた記録の `previous` で、受け口の起動より前に当てた一番新しい commit）と検証する commit の間で `git log <受け口の commit>..<検証する commit> -- internal/otel/` が空なら、受けて書く処理は同じなので、判定はそのまま検証する commit の結果として書く。空でなければ未確認と書き、`FAIL` は前のコードの結果と書き分けて、受け口を起動し直す課題を `## Next` で Chief of Staff に頼む。受け口が当てた時刻より後に起動していても、それより前の記録は別の受け口が書いたので、同じく書き分ける（`note ot-listen` が出る）。
- Codex のログは `timeUnixNano` を `"0"` で送り、時刻は `observedTimeUnixNano` にだけある（v0.166.0）。`ot-codex` は両方を読んで起動より後の行を数える。
- オーナーが自分で打った `claude` は送らない。自分の手で起動した Claude Code の記録が無いことは壊れではない。
