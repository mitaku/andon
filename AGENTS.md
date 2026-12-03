# AGENTS.md（この repo で働く担当の指針）

## 検査を回す

| 決まり | 守らせるもの |
|---|---|
| テストは `go test ./...` と `tests/run --changed`（変えたものに関係する `tests/*.sh` だけを並べて走らせる）。commit の前に通す。手元では関係する検査だけ、全部（`tests/run`）は CI に任せる。 | `.github/workflows/go.yml` と `.github/workflows/tests.yml`。main の ruleset が checks の `go`・`tests` の通過をマージの条件にしている。base の最新への追従は求めないが、PR の分かれ目より後に main で検査の置き場（`tests/`・`.github/workflows/`・検証の地図・Go の `*_test.go`・tray の検査と設定）が変わっていれば、gate が古い base として fix で返す（`internal/gate/gate.go` の `CheckPlaces`。rebase して checks を回し直す）。commit の前に回したかは見ない。 |
| Go のバージョンは `mise.toml`（`go.mod` と揃える）。image は言語の道具のバージョンを持たない（ADR-0063）。 | `tests/image.sh`。`go.mod` の go と Dockerfile の段 bin の golang のバージョンを `mise.toml` と突き合わせ、image が mise の既定の go を持たないことを見る。 |
| `gofmt -l .` が空で、`golangci-lint run ./...` の指摘が 0 件であること（バージョンは `mise.toml`、設定は `.golangci.yml`。CI の go の job も回す）。 | `.github/workflows/go.yml` の gofmt と golangci-lint の step。設定は `.golangci.yml`。 |
| errcheck はテストと出力への書き込み（`fmt.Fprint*`・`io.Writer` の `Write`）を見ない。ほかで戻り値の err を捨てるときは、その行に `//nolint:errcheck // <理由>` を書く。 | `.golangci.yml` の errcheck と nolintlint。linter の名前か理由の無い nolint の注釈で落ちる。 |
| `tests/run` は同時に1本だけ走る（mise の置き場と CPU を取り合う）。2本目は理由を1行出して、前の回が終わるまで待つ。 | `tests/run`。鍵のファイルを flock で取る。`tests/ci.sh` が2本を同時に起動して、2本目が1本目の終わるまで走らないことを確かめる。 |
| `tests/isolation` は15分以上かかるので、hc の端末（`hc run --bg`）で裏に回す。 | 無し。どこで走らせるかは担当の手順で、見るものが無い。 |
| `tests/run --changed` は、重い検査（`andon-dispatcher.sh`・`schema.sh`・`apply-main.sh`・`andon-issue.sh`・`andon-gate.sh`）を、その検査が見る部分を変えたときだけ選ぶ。対応の表は `tests/lib/scope.sh`。重い検査が打つ command や読むファイルを変えたら、表と `docs/image.md` の「手元は関係する検査だけ」を同じ PR で直す。 | `tests/ci.sh`。Go の import の漏れだけを落とす。打つ command・読むファイルと `docs/image.md` の表は見ない。 |
| 約束の JSON は `contract.Write`・`Encode`・`EncodeLine` で書く。schema に照らさずに JSON を作る呼び出し（`json.Marshal` など）を `internal` の下の `_test.go` でない `.go` ファイルに足したら、`internal/contract/writers_test.go` の表に数と理由を足す。`_test.go` のファイルは数えない。 | `go test ./...` の `internal/contract/writers_test.go`。テスト以外のファイルの呼び出しの数を表と突き合わせ、足して表を直さないと落ちる。 |
| 直す前と後の検査の数を比べるときは、直す前を merge-base の木（`git archive` で展開）で数える。書き換え中の worktree や動いている main で数えると、比べる控えにならない。 | 無し。手で数える手順で、見るものが無い。 |
| 検査はセルの本物（kanban・HOME・セルの repo の memory・`CLAUDE_CONFIG_DIR`・`CODEX_HOME`）を読み書きしない。`tests/*.sh` は `tests/lib/andon.sh`・`kanban.sh` を読んで切り離す（`tests/lib/isolate.sh`）。Go の検査は、起動の記録のように置き場を読むコードを通すとき、`HOME`・`ANDON_WORKSPACE` を `t.Setenv` で一時に向け、`CLAUDE_CONFIG_DIR`・`CODEX_HOME` を空にする。 | `tests/lib/isolate.sh` が読んだ検査の環境を切り離す。`tests/isolation` が偽のセルで全部を回し、番兵のファイルが変わるか、番兵のファイルを読む（atime が動く）と落ちる。番兵には中身が空の memory の目録と壊れた JSON の plugin の控えを置く。PR では `.github/workflows/tests.yml` の job isolation が、変更に関係する分を `tests/isolation` で回す。 |
| 検査の土台（`tests/lib/`・`tests/host/` などの検査が読む置き場・HOME や kanban を読む検査）や Go を変えた PR は、`tests/isolation` を通す。 | `.github/workflows/tests.yml` の job isolation。PR の変更から `tests/lib/scope.sh --isolation` が選んだ検査を `tests/isolation` で回し、番兵を読み書きすると落ちる。土台の変更で全部、Go の変更で `tests/smoke.sh` を選ぶことは `tests/ci.sh` が見る。 |
| Go の検査の隔離の漏れは `tests/isolation tests/smoke.sh`（go test と smoke.sh の1本だけ）で数分で再現できる。全部を回すと15分以上かかる。 | 無し。どの検査で再現するかは手順の話で、見るものが無い。 |
| `tests/run --changed` は `package/` に触れると長くかかる。`hc run --bg` で裏に回し、worker skill §3 の 4 の順（返った address で、`reason` が `exit` になるまで `hc wait` を打ち直し、`finished` を確かめてから読んで片付ける。`--rm` は付けない）で待ち、結果をファイルに残して、表の行のうち ok でない行（`grep '^\|' \| grep -v '\| ok \|'`）で失敗を見る。裏の回が終わるまで、同じ worktree のファイルを書き換えない（走っている回の台本や差分が変わり、結果が当てにならなくなる）。`tests/run` を通さずに直に裏で回した台本（`bash tests/verify-andon.sh` など）も同じ。 | `.claude/hooks/tests-run-edit`。`.claude/settings.json` が Claude Code の PreToolUse（Edit・Write・MultiEdit・NotebookEdit）で呼び、`tests/run` の鍵（`ANDON_TEST_LOCK`。`tests/run` が worktree の git の置き場の `andon-tests-run-lock` に残す鍵の場所も辿る）が flock で持たれ、控えの pid が生き、書く先の worktree が控えの PWD と同じ間と、書く先と同じ worktree の中の台本をシェル（bash・dash など）が開いて走らせている間（シェルが台本を開く fd と標準入力で見る）、書き込みを断る。断る形と通す形（別の worktree・入れ子の worktree・終わった回の控え・直に回した台本の起動の形・標準入力から読ませた台本・シェルでないプロセスや台本を持たないシェルが開いたファイル）は `tests/tests-run-edit-hook.sh` が見る。Bash の書き込みと Codex には効かない。 |
| セルには docker が無く、手元の `tests/image.sh` は build と compose を飛ばして ok になる（`tests/lib/run-tests.sh` を変えると選ばれるが、何も見ていない）。image・compose・sshd に触れる変更は、推測でコードを足す前に検査を CI に出して確かめる。 | `.github/workflows/tests.yml` の tests の job。docker のある runner で `tests/image.sh` が回り、CI（`CI=true`）では docker が無いと落ちる。 |
| `review-request` の守りを変えたら、`tests/andon-issue.sh` などで、レビュアーの課題を `todo` のまま結果を置いて作っていないかを見る。動いている（`todo`・`doing`）レビュアーの課題があると頼み直しは断られるので、返した形（`kanban start`・`kanban review`）にし、照合に数えたくないものは Chief of Staff でない端末で足す。 | `tests/andon-issue.sh`。レビュアーの課題が `todo`・`doing` の間は「もう頼んである」と断ることと、返したあとの頼み直しが通ることを見る。 |
| boot の実測は `tests/andon-boot.sh` の `env -i` と一時領域の指定を使う。`HOME` だけを変える手順は使わない。 | 無し。手で実測する手順で、見るものが無い。 |
| 否定の grep（`! grep -q <古い名前>`）には、当たる場合があることを同じ所で確かめる行を添える（添えないと、検査が何も見ていなくても通る）。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| `tests/andon-dispatcher.sh` の偽の `gh` は `pr view 7 --json state,mergeCommit` の回数を settle の検査が数えるので、新しい問い合わせは欄を変えて別の case にする。 | `tests/andon-dispatcher.sh`。同じ欄の問い合わせを足すと、settle の回数の検査が落ちる。 |
| gate を偽の `gh` で回すシェルは、`tests/andon-gate.sh`・`tests/andon-dispatcher.sh`・`.claude/skills/verify-andon/scripts/journeys/hold.sh`・`.claude/skills/verify-andon/scripts/journeys/merge.sh` の4つ。gate の `gh` の呼び出しを足したら、4つの偽の `gh` の全部に口を足す。 | `tests/andon-gate.sh` と `tests/andon-dispatcher.sh`。偽の `gh` は知らない呼び出しに終了コード 99 を返すが、失敗を呑む呼び出しでは落ちるとは限らない。`pr view <番号> --json` の新しい欄と、新しい `api graphql` の問い合わせは、受け皿の case が終了コード 0 で答えるので 99 にならない。`.claude/skills/verify-andon/scripts/journeys/hold.sh` と `.claude/skills/verify-andon/scripts/journeys/merge.sh` の口の不足は CI では落ちない。 |
| schema の検査器の lint は `maximum` と `\s` を知らずに断る。上限は command で確かめ、空白は明示した文字の組で書く。 | 無し。検査器の lint が知らない書き方は、その場で断られて気づく。 |
| schema の `pattern` は Go の正規表現（google/jsonschema-go）で読まれるので、先読みと `\u` を書かない。 | 無し。検査器の lint が知らない書き方は、その場で断られて気づく。 |
| schema（`schema/` の下の `*.schema.json`）の `title` と `description` は ASCII の字だけで書く。「§」「…」も ASCII の外の字で、lint に断られる。lint が見ない `schema/ledger/` の config・issue・questions・routine の 4 本も同じに書く（`questions.v3` には前から「§」と「…」が残っている）。 | `tests/schema.sh` と `tests/process.sh`。`package/lib/andon/schema_check.py` の lint が、`title`・`description`・プロパティの名前に ASCII の外の字があると落とす。`tests/schema.sh` は `schema/` の直下と `schema/ledger/` の log・ready を、`tests/process.sh` は `schema/process/` を見る。`schema/ledger/` のほかの 4 本は見ない。 |
| `delegate.ReadProject` は、セルの repo の HEAD の `project.json` を git で読み、最後に変えた commit の author がオーナーかを照らす。git を呼ばない口（`andon waiting` など）で `project.json` を読むときは、ファイルの中身を `delegate.ParseProject` に渡す。この読み方は author を照らさない（`andon waiting` は照らさずに読んだ `chief_of_staff.parallel` を並行の上限に使う）。委譲の範囲のように、オーナーが書いたと信じて使う値は `delegate.ReadProject` で読む。 | 無し。どの口が git を呼ばないかは呼び出し元で決まり、どちらの関数を呼んだかを見る検査は無い。 |
| `andon waiting` は kanban の CLI を通さず、kanban のファイルを直に読む（`internal/waiting/waiting.go` の `readIssues` が `issue.yaml` と `questions.yaml` を yaml として読む）。kanban の `issue.yaml`・`questions.yaml` の形式を変えたら、同じ PR で `internal/waiting` の読み手も直す。 | `tests/andon-issue.sh` と `tests/andon-triage.sh`。kanban の CLI で置いたオーナーの課題と問い（`andon issue ask --new` とトリアージの判断）が、`andon waiting list` の判断の行に出ることだけを見る。ほかの欄（`after`・`only_owner`・`later` など）は、`internal/waiting` の Go の検査と `tests/andon-waiting.sh` が手で書いたファイルで見るので、kanban の CLI が書く形が変わっても落ちない。 |
| `process/workstreams/` のワークストリームは、`tests/process.sh` の節 5 が名前で固定している。全部の名前の並び（`want`）と、項目を全部持つものの一覧と、name・title・purpose だけのものの一覧の3つがある。name・title・purpose だけのワークストリームに中身を書き起こすときは、その名前を name・title・purpose だけの一覧から、項目を全部持つ一覧へ移す。 | `tests/process.sh` の節 5。中身を書き起こしたものが name・title・purpose だけの一覧に残ると落ちる。 |
| Herdr App の mod（`package/host/` の下）で `exec` が返らないと、それを待つ `cx.spawn` が終わらず、読みの印（`kanban-board` の `reading`）が立ったまま次の読みが始まらない。読みに command の呼び出しを足すときは、結果をその読みが使わないなら、元の読みと別の `cx.spawn` に分けて別の印で守る（`package/host/kanban-board/main.js` の `readWaits` が `andon waiting list` を `waitReading` の印で分けている形）。結果をその読みが使うなら、`within` と `timeout` で待つ長さを切る（同じファイルの `readBoard` が `andon issue board` を待つ形）。 | `tests/host.sh` が回す `tests/host/screen.mjs`。kanban-board で `andon waiting list` と `andon issue board` が返らなくても、ボードの読みが止まらないことを見る。ほかの mod と、足した command の呼び出しごとには見ない。 |
| `tests/package.sh` は実行権限が無いので、`bash tests/package.sh` で走らせる。 | 無し。実行権限の有無は手順の話で、見るものが無い。 |
| `tests/andon-dispatcher.sh` で pending の report を `last` で見ると、担当の review-request が積んだ report を拾う。通知が積まれたかは前後の件数で比べる。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| `tests/package.sh` の仮設の語の検査は `package/skills` の文を「推し」で見るので、「推した」と書かず「推奨は〜だった」と書く。 | `tests/package.sh`。`package/skills` に「推し」を含む文があると落ちる。 |
| `.claude/skills/verify-andon/` は追跡済み。生成物を片付けるときは `.claude` を丸ごと消さず、`git ls-files` と `git status --short` で自分が作ったフォルダだけを消す。 | 無し。片付けの手順で、見るものが無い。 |
| worker skill §2 の「3つの観点」の並びは `tests/package.sh` の検査 20 と 23（yomiyasu の `allow.txt`）が数と語を固定している。観点を足すなら、並びの外の項にする。 | `tests/package.sh` の検査 20 と 23。並びの数と語が変わると落ちる。 |
| `tests/andon-init.sh` の sandbox の `PATH` には `awk` が無い。`bin/bootstrap` はホストの前提が docker と bash だけなので、文字の処理は bash で書き、`awk` などの外の command を足さない。 | 無し。sandbox の `PATH` に無い command は、その場で「見つからない」と落ちて気づく。 |
| 検査の中の偽の鍵と秘密鍵の見出しは、文字列を組み立てて作る（そのまま書くと `tests/public.sh` に当たる）。 | `tests/public.sh`。そのまま書くと当たって落ちる。 |
| 起動の口を足すときは、Go の検査が `hc` の呼び出しの並びを固定しているので、`hc` を余分に呼ぶと `internal/issue`・`chiefengineer`・`chiefofstaff` の検査が落ちる。 | `go test ./...`。`internal/issue` などの検査が `hc` の呼び出しの並びを固定している。 |
| `tests/schema.sh` に新しい schema を足すときは、`schema_of`・`expected`・`$id`・必須の表・`NESTED`・3b の値・`LOOSE`・`EMIT` の8か所を触る。 | `tests/schema.sh`。`schema/` の顔ぶれと `expected`、`$id` のバージョンを突き合わせるので、触り忘れの一部で落ちる。 |
| `\|` で割る表（`LOOSE`・`NESTED`・`EMIT` など、`IFS='\|'` で読むもの）の jq の式には `\|` を書かず、`+=` や `del()` で書く。3b の表は式を最後の `\|` の手前までとして読むので、式の中の `\|` は書いてよい。 | 無し。書いても落ちるとは限らない。 |
| dispatcher の控え（State）の項目を足す・消す・別の記録に移すときは、`cmd/kanban/dispatcherstate.go` の写しと `process/states/` の record か positions も揃える。 | `go test ./...` の `TestDispatcherStateShape`（`cmd/kanban/dispatcherstate_test.go`）と `TestStateFieldsInProcess`（`internal/dispatcher/process_test.go`）。 |
| `tests/*.sh` で `kanban add` する課題には `--repo` を付ける。`kanban init --repo` の値は課題に引き継がれず、課題の repo が空になる。 | 無し。付け忘れても落ちるとは限らず、見るものが無い。 |
| シェルの検査で文字列を比べるときは `[[ "$a" == "$b" ]]` と右辺も引用符で包む。包まないと右辺が glob に読まれて、違う文字列が一致したり、一致すべきものが落ちたりする。 | 無し。書き方の決まりで、見るものが無い。 |
| `tests/` の下のシェルで `awk -v` に正規表現を渡すときは、`.` と `*` そのものは `\.`・`\*` でなく `[.]`・`[*]` と書く。CI の runner の awk は gawk で、`-v` の値の `\.` と `\*` を `.` と `*` に読み替える。セルの awk は mawk で逃がしを残すので、手元で通って CI で落ちる。 | 無し。書き方を見る検査は無い。`.github/workflows/tests.yml` の runner で、読み替えで結果が変わった検査だけが落ちる。 |
| kanban は課題の番号を正規の形に直す（`S-7` は `S-0007`）。検査で `library/` のパスを組むときは正規の形で書く。 | 無し。書き方の決まりで、見るものが無い。 |
| `tests/andon-dispatcher.sh` は場面が kanban を共有する。場面を足して課題を `doing` のまま残すと、後の場面の数がずれる。足した場面は終わりで `kanban done` する。 | `tests/andon-dispatcher.sh`。残した課題があると、後の場面の数の検査が落ちる。 |
| `set -o pipefail` の下で、pipe の後ろに途中で抜ける読み手（`cmd \| head -1`・`cmd \| grep -q`・`grep -m`）を置かず、`sed -n 1p` か `$(…)` で受ける（`grep -q x <<<"$out"`）。`cmd` の出力が増えると SIGPIPE で落ちる。前からある行は控えに載せてあり、控えは減らすだけで行を足さない。 | `tests/shell-sigpipe.sh`。pipefail を set する `tests/` の下のシェルで、控え（`tests/shell-sigpipe.allow`）の外のそのような行があると、ファイルと行を出して落ちる。控えの行がもう無いときも落ちる。`tests/lib/scope.sh` のいつもの分で、CI でもいつも走る。 |
| `cmd \| grep …` を here-string に書き換える前に、パターンが空行を選ぶか（`-v`・`-x ''`・`^$` など）を見る。`$(cmd)` は末尾の改行を全部落とし、here-string は改行を 1 つ足すので、出力が空なら空行が 1 つ増え、末尾の空行は消え、空行を選ぶパターンでは判定が変わる。選ばないパターンは `$(…)` で受ける（終了コードを見ていた行は `out=$(cmd) && grep … <<<"$out"`）。選ぶパターンは `$(…)` を使わない。`cmd` が読むだけで終了コードを見ない行は、プロセス置換 `grep -qv x < <(cmd)` で受ける。プロセス置換は `cmd` の終了コードを捨て、終了も待たないので、終了コードを見る行と、`cmd` が何かを書く行は、`cmd >"$f" && grep … "$f"` と一時ファイルで受ける。 | 無し。書き換え方の決まりで、見るものが無い。`tests/shell-sigpipe.sh` は pipe の後ろの読み手を見るだけで、書き換えたあとの判定は見ない。 |
| `tests/` の下のシェルで判定を `A && B` と並べたら、行末に `\|\| die "<何が起きなかったか>"` を付ける。set -e は `&&` の最後でない項と `!` の付いた文では止まらない。if・while の条件と、関数・サブシェルの本体の最後の文には要らない。A が偽なら B を見ずに先へ進む見張り（`[ -n "$want" ] && grep -q …`）は、判定と見分けられないので `if A; then B; fi` と書く。 | `tests/shell-and.sh`。set -e が効く所で、最後の項が判定（`[`・`[[`・`grep`・`cmp`・`jq -e` など）の `A && B` に受け手が無いと、ファイルと行を出して落ちる。`tests/lib/scope.sh` のいつもの分で、CI でもいつも走る。 |
| 走っている `tests/andon-dispatcher.sh` を書き換えると、bash が途中から読み直して場面が飛ぶ。直しの有無で比べるときは、写しを `tests/` の下に置いて走らせ（`$(dirname "$0")/lib` を読むため）、終わったら消す。 | 無し。比べ方の手順で、見るものが無い。 |
| flock の鍵を持つ fd は、bash の `( … ) &` の子のシェルにも引き継がれる。子の頭で `exec {fd}>&-` と閉じないと、親が閉じても鍵が外れず、待つ側が止まる。 | 無し。作法で、見るものが無い。 |
| 名指した subcommand だけ落ちる偽の `git` を `PATH` の先頭に置くと、`git` が失敗する道を一時の repo で試せる。 | 無し。試し方の手順で、見るものが無い。 |
| 偽の kanban を bash で書くとき、状態のファイルの欄はタブでなく `\|` で区切る。`IFS=$'\t' read` は空の欄を潰して次の欄がずれる（`internal/retro/apply_test.go` が `\|` で区切る）。 | 無し。書き方の決まりで、見るものが無い。 |
| 補助の検査は、比べる元の値を読めたことを各判定で確かめる。確かめないと、入力の形を誤っても「値が同じ」「信じない」で通る。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| 検査のシェル（`tests/*.sh`）を直すときは Edit ツールで直し、heredoc で包んだスクリプトで文字列を差し替えない。内側の `EOF` で外側が閉じ、破壊的な行（`rm -f "$HOME/.gitconfig"` など）が本物の HOME で走る。 | `.claude/hooks/test-shell-edit`。`.claude/settings.json` が Claude Code の PreToolUse で呼び、`tests/` の下の検査のシェルへ書く Bash の呼び出し（heredoc で包んだ python・node・perl の書き込み・`sed -i`・`perl -i`・リダイレクト・`tee`）を断る。断る形と通す形は `tests/shell-edit-hook.sh` が見る。字面で見るので、find や一覧を渡す一括置換とファイルに置いたスクリプトの中身は拾わない。Codex には効かない。 |
| 否定の検査で注釈の行を外すときは、行頭の空白と `#` で外す（`^[^#]*` は `"${#arr[@]}"` の `#` に当たり、行を全部落とす）。 | 無し。書き方の決まりで、見るものが無い。 |
| 対話シェルの grep は ugrep の関数で、ファイルが1つでもファイル名を出す。`bash tests/*.sh` の中は GNU grep で、ファイルが1つだと出さない。出力の形を確かめるときは `/usr/bin/grep` か `bash -c` で打つ。 | 無し。確かめ方の手順で、見るものが無い。 |
| 表の「守らせるもの」の列に repo に無いファイル（`gate.local.json` など）を `…` で書くと `tests/agents-md.sh` が落ちる。repo の外の置き場は「決まり」の列に書く。 | `tests/agents-md.sh`。守らせるものの `…` に書いたパスの語が repo に無いと落ちる。 |
| `tests/smoke.sh` の否定の grep は Go の検査の関数名にも当たる。消す識別子を含む名前を検査に付けない。 | 無し。名前の付け方の決まりで、見るものが無い。 |
| gate の差分の見本を repo に置くときは、元の PR の削除行に古い語が残って `tests/words.sh` に当たる。当たった所の前後で行を切って置く。 | `tests/words.sh`。CI でいつも走る。 |
| andon の schema の検査器は `uniqueItems` を知らず、schema に書くと command が落ちる。重なりは Go の Parse で見る。 | 無し。検査器の lint が知らない書き方は、その場で断られて気づく。 |
| 直す前の木で新しい検査が落ちるかを見るときは、ローカルの main でなく自分の HEAD から一時の worktree を切る。 | 無し。確かめ方の手順で、見るものが無い。 |
| `tests/schema.sh` を単独で `andon issue record` に撮らない。emitters を全部走らせ直して10分を超える。schema の証拠は `tests/run --changed` の中で撮る。 | 無し。撮り方の手順で、見るものが無い。 |
| `andon process render` は、その worktree で `mise exec -- go build ./cmd/andon` で作った andon で打つ。セルの andon は古いバージョンのことがある。 | `tests/process.sh`。`docs/process/` が `process/` から作り直しても変わらないことを見る。どの andon で打ったかは見ない。 |
| 手元に docker が無いと `tests/image.sh` は飛ばされる。boot の `gh` の呼び出しを変えたら、偽の `gh` の部分を `env -i` と一時の HOME で `andon boot` に打たせて確かめる。 | 無し。手で確かめる手順で、見るものが無い。 |
| セルに入れたバイナリで `tests/andon-dispatcher.sh` を回すときは、`ANDON_BIN` に `readlink -f` で引いた実体のパス（`/opt/andon/bin/andon` の実体）を渡す。symlink のままだと「シェルに替わった dispatcher を片付けて起動し直さない」の検査が誤って落ちる。 | 無し。どのバイナリで回すかは手順の話で、見るものが無い。 |
| `tests/andon-dispatcher.sh` の merge・settle の見張りの時刻は `freeze` が止める。直に打つ口を足すときは先に `freeze` を呼び、聞き直させたい課題だけ `mpoll`・`watch_due` で due にする。 | `tests/andon-dispatcher.sh`。`freeze` を呼ばずに打つと時刻が進み、後の場面の問い合わせの数の検査が落ちる。 |
| `internal/chiefofstaff` の `TestChiefOfStaffForegroundUnknown` と `internal/dispatcher` の `TestRewakeSkipsWhenNoLongerStopped` は、`tests/run` と `go test ./...` を並べるなど負荷の下で揺れる。落ちたら単独で回し直す。 | 無し。負荷で揺れるので見るものが無い。 |
| 時刻で待つ Go の検査が負荷で揺れるときは、偽の `hc` の起動時間が待ちの幅を食っていることが多い。順を時刻でなく、ファイルが書かれた・n 回目の答え、の条件で決める。 | 無し。揺れの直し方の手順で、見るものが無い。 |
| 依頼書の `-count=200` は `go test` の既定の 10 分に収まるかを先に見積もる。 | 無し。見積もりの手順で、見るものが無い。 |
| `spawn.Look` は Unsure のあいだ上限まで読み直す。読み直しの確かめは 2 回目を Running にした場面で、上限で止まる確かめは `SettleWait = 0` で書く。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| 実装が `time.Sleep` で待つ間に起きることを検査するときは、待ちを `var` に出して検査が差し替え、待ちの中で変化を打つ。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| この表の「守らせるもの」の列は、repo に在るパスを名指す。無いものを名指さない。 | 無し。書き方の決まり。 |
| 起動の口（`andon issue start`・`andon issue resume`・`andon design start`・dispatcher のレビュアーの起動）を通る Go の検査は、偽の mise と偽の codex を、その口を打つより前に `PATH` の先頭に置く。 | 無し。CI の job isolation の runner には mise と codex を入れていないので、偽物を置かなくても落ちない。本物の在るセルで `tests/isolation tests/smoke.sh` を打つと、番兵への書き込みで気づく。 |
| CI の go の job には kanban の CLI が無い。Go のテストで kanban を打つ所は、偽の kanban を PATH に置いて受けた引数を見る（`internal/dispatcher/fallback_test.go` の `fakeKanban` が形の見本）。 | 無し。作法。仕組みは無い。 |
| mod の偽の API でフォーカスを移す検査は、refresh を呼ぶ前の窓（クリックが描き直しより先に届く）も別に検査する。refresh の後だけを見ると `this.where` が先に替わって隙間が隠れる。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` の `waitingPane` の偽の `exec` は、引数 `a[1]` で command を見分ける。書く口（`andon waiting answer`）の返事は `answer` の引数で渡すと、場合ごとに作り直せる。 | 無し。作法。仕組みは無い。 |
| mod の書く口（`package/host/waiting/main.js`）は、今の画面の data に行が入っているか（`items.includes`）と、今の `location()` が data を読んだ場所か、の両方で守る。片方だけだと、場所の移った直後か読み直しの後のどちらかで古いボタンが通る。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` の偽の spawn で返らない promise を待つと、検査が終了コード 13 で黙って終わる。FAIL の行を数えるだけでは気づかないので、終了コードも見る。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` で VM の中の配列を `assert.deepEqual` で比べると、中身が同じでも別の realm として落ちる。`fromMod` か JSON を通して比べる。 | 無し。作法。仕組みは無い。 |
| `tests/host/screen.mjs` で消した表示を見るときは、`byId` の 1 要素だけでなく、木全体の文字と色（`colors`・`border_color`）も見る。1 要素だけを見ると、子の要素や別の行に残った表示が素通りする。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| ADR にオーナーの言葉を引用するとき、役を指す「人」を含む文は `tests/words.sh` に当たる。引用を言い直すか、`tests/words.sh` の名指しの引用に足す。 | `tests/words.sh`。役を指す形の「人」が ADR や決定の記録に残ると落ちる。名指しした引用だけを外す。 |
| `tests/package.sh` の節を足すときは `tests/package/NN-名前.sh` を新しく置く。入口の `tests/package.sh` と、ほかの節は書き換えない。番号は今ある最大の次。 | `tests/package.sh`。入口が `tests/package/*.sh` を名前の順に source するので、足したファイルは自動で走る。入口は節の一覧を持たない。 |
| `tests/schema.sh` の表は、表ごとに `\|` の書き方が違う。3b の表は jq の式の中の `\|` をそのまま書く。`LOOSE` の表は `\|` を書けない（`+=` や `del()` で書く）。足す表の読み方を、先に表の上の注釈で確かめる。 | `tests/schema.sh`。書き方が違うと、式が割れて 3b や `LOOSE` の検査が落ちる。 |
| 終了コードだけで「断るか」を見る検査は、別の理由で断られても通る。断る理由の文（stderr の1行）まで grep で照らす。照らす grep には、理由が合わないと落ちる場合があることを同じ所で確かめる行を添える。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| 検査の偽ホストが上のフォルダをたどる code（kanban の置き場を親へ探すものなど）を本物の `sh` に通すと、`GIT_CEILING_DIRECTORIES` では止まらず、セルの kanban を読む。偽ホストは一時フォルダの下に置き、たどる先に本物のセルが入らないことを確かめる。 | `tests/lib/isolate.sh` と `tests/isolation`。偽のセルで全部を回し、番兵のファイルを読むと落ちる。`GIT_CEILING_DIRECTORIES` で止まらない道は、書いた検査ごとに `tests/isolation` で確かめる。 |
| `tests/isolation` を `hc kill` で止めると、一時フォルダが残る。消す前に、自分の回のものか複製元のものかを確かめる（動いている回のものを消さない）。 | 無し。片付けの手順で、見るものが無い。 |
| 手引き（`package/skills/chief-of-staff/playbooks/` の文）の手順の番号を変えると、`tests/package/11-value-loop.sh` が番号で照らしていて落ちる。同じ PR で検査も直す。 | `tests/package/11-value-loop.sh`。`bash tests/package.sh` が走らせ、手順の番号が合わないと落ちる。 |
| verify-andon の細かい機能の名指しは base の地図も見る。同じ PR で地図から外した機能にも、名指し（commit の本文の `Verify-features:`）が要る。 | `tests/verify-andon.sh` の 3c。base から HEAD までに変えた見るファイルごとに、base の地図が引く細かい機能が名指されていないと落ちる。 |
| `internal/triage` の `collectFrom` は `apply` の照合にも使う。`collect` の出力だけを絞る処理は `collectFrom` に入れず、`listFrom` の側に置く。 | `go test ./...` の `internal/triage`。`apply` の照合が絞られた一覧を見ると、照合の検査が落ちる。絞りを `collectFrom` に入れた場合を直に見る検査は無い。 |
| dispatcher に新しい package の import を足したら、`tests/lib/scope.sh` の対応表と `docs/image.md` の一覧も同じ PR で直す。 | `tests/ci.sh`。import と対応表・一覧が合わないと落ちる。 |
| triage・retro・dispatcher から呼ぶ共通の関数は `internal/issue` に置かず、`internal/ledger` などの低い package に置く。`internal/issue` が dispatcher を通して triage・retro を import するので、`internal/issue` に置くと import が循環する。 | `go build ./...`。Go のコンパイルが import の循環で落とす。名前の付け方でなく置き場の決まり。 |
| `internal/dispatcher` の偽の道具（`scripted_test.go` の `scriptedBody`）は、答えを置いていない command に終了コード 1 を返す。空きの段で新しいルーチンを撃つ検査は、その command の reply を置く。 | 無し。置き忘れると偽の道具が終了コード 1 を返して、その場で検査が落ちる。 |
| 検査の script に相対パスを受ける口を足すときは、`cd` の前に打った所を控えて（`caller=$PWD`）、相対パスをそこから解く。手本は `tests/adr-index.sh`。 | 無し。作法で、見るものが無い。 |
| 自己確認で、書く command を写しに打つときは、書く先のファイルを symlink でなく実体で写す。 | 無し。作法で、見るものが無い。 |
| `tests/` の検査を main に戻して撮るときは、リダイレクトでなく `git checkout origin/main -- <file>` を使う。 | `.claude/hooks/test-shell-edit`。`tests/` の下の検査のシェルへのリダイレクトを断る。Codex には効かない。 |
| `cmd/kanban` の `projectDraft` と `internal/create` の `Draft` は、同じ `project.json` の下書きを別々に組む。片方を変えたら両方を揃える。 | 無し。2つの下書きを突き合わせる検査は無い。 |
| 葉を名前で打つ検査は、引数を取る1語の葉（`open`）を本物で走らせてしまう。`chief-of-staff`・`init`・`create`・`gate` は退役名で、実行されず終了コード 2 で断られる（`internal/cli/leaves.go` の `retired`）。葉の表を回す検査は、葉の `run` を差し替えるか、`--help` だけを打つ。 | 無し。作法で、見るものが無い。 |
| `andon` の振り分けを変えると、名詞だけの終了コードを見る `tests/andon-digest.sh`・`tests/andon-retro.sh` と、help の usage 行を grep する `tests/image.sh` が落ちる。`tests/image.sh` は手元で飛ぶので、grep の文字列は `andon help` で確かめる。 | `tests/andon-digest.sh`・`tests/andon-retro.sh`・`tests/image.sh`。振り分けを変えて終了コードや usage 行が変わると落ちる。`tests/image.sh` は CI だけで回る。 |
| `internal/retro` の検査の一部は、決まった時刻 2026-11-19 で記録を作る。今の時刻で期間を決める口を足すと、日が経つと検査が落ちる。口は時刻を引数で受けるか、検査が時刻を差し替える形にする。 | 無し。日が経ってから落ちるので、足した日には見るものが無い。 |
| Settings 欄の写しを変えると、手引きの文を固定した `tests/package/` の検査が落ちる。手引きの文を変えるときは、同じ PR で検査も直す。 | `tests/package/14-acceptance-evidence.sh`・`tests/package/06-skill-commands.sh`・`tests/package/43-deliverable-report.sh`。手引きの文や欄の写しが変わると落ちる。 |
| `os.Executable` で自分を子に起動する処理は、ファイルの名前が andon のとき（`otel.IsAndon`）だけ起動する。go test のバイナリを起動すると、引数を無視して検査を走らせ直し、process が際限なく増えてセルが落ちる。dispatcher の端末を起動する道（`dispatcher.Ensure`・`EnsureAfterCreate`）は、渡された実行ファイルが andon でなければ hc を打たずに `dispatcher.ErrNotAndon` を返すので、中で `os.Executable` を取る `EnsureFromHook` と `internal/create` の `placeDispatcher` をテストから呼んでもよい（1行出して起動しない）。`andon dispatcher run` も andon でなければ見回らない。子を起動する道を足すときは、同じ守りを入れ、`PATH` の先頭に偽の `hc` を置いて検査のバイナリが渡らないことを見る。 | `go test ./...` の `internal/otel` の `TestDetachOnlyAndon`（`otel.Detach`）と、`internal/dispatcher` の `TestEnsureFromHookDoesNotLaunchTestBinary`・`TestEnsureRefusesNonAndonBinary`・`TestMainRefusesNonAndonBinary` と、`internal/create` の `TestCreateDoesNotLaunchTestBinaryAsDispatcher`。偽の `hc` に検査のバイナリが渡らないことを見る。これから足す子の起動の道は見ない。 |
| `package/skills` の文を変えた commit は、本文の `Verify-features:` に `bt-skills` を名指す。 | `tests/verify-andon.sh` の 3c。`bt-skills` は見るファイルに `package/skills/` を持つので、名指しが無いと落ちる。`package/skills` の文が `bt-skills` の見る道を本当に通るかは見ない。 |
| verify-andon の `drive.sh` は `command -v andon` でセルの andon を使う。branch の振る舞いを見るときは、`go build` した andon を `PATH` の先頭に置いてから打つ。 | 無し。どの andon を使うかは打つ人の `PATH` で決まり、`drive.sh` は先頭に `andon:` の行を出すだけで、枝の andon かは見ない。 |
| retro から `internal/measure` を import しない（measure → dispatcher → retro の循環になる）。retro と measure が共有するものは `internal/trace` に置く。 | `go build ./...`。Go のコンパイルが import の循環で落とす。名前の付け方でなく置き場の決まり。 |
| skill の文を字面で見る検査で「ある語が無いこと」を見るときは、項の範囲でなく節の全体で探す。古い項が隣に丸ごと戻る形は、項の範囲の外にある。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| `report.json` にキーを足すときは、`contract.Report` の Check と schema の両方が同じ入力を断るかを、空の文字列と null まで並べて確かめる。 | `go test ./...` の `internal/contract` と `tests/schema.sh`。片方だけが断る入力は、検査に並べた入力の外では見ない。 |
| `andon retro collect` の出力は Redacted が schema に照らす。元の記録の enum の外の値が 1 つ入るだけで collect 全体が出なくなるので、写す値は種類の表で確かめ、外の値は skipped に回す。 | 無し。enum の外の値は、入った回に collect が落ちて気づく。 |
| 最初のメッセージを組む道は5つある（`internal/issue/start.go`・`resume.go` の `--fresh`・`internal/dispatcher/pickup.go` の `sendFirst`・`loop.go` の `reviewerFirst`・`internal/chiefengineer`）。役で行を変えるときは5つ全部を見る。 | 無し。どの道が行を組むかは呼び出し元で決まり、5つを突き合わせる検査は無い。 |
| 同梱の受け口の見本 `internal/otel/testdata/traces.json` の Read の span には `file_path` が無い。パスを数える検査は、span を組んで受け口に送る。 | 無し。検査の書き方の決まりで、見るものが無い。 |
| kanban に順に書く道（kanban の CLI の書く command を続けて打つ道）を足すか変えたら、`ledgertest.Fault` の `Converge` で、止める所ごとに打ち直して止めなかった回と同じ記録と課題に揃う検査を足す。打ち直しを断る道は `After` で、止まった直後の形を見る。 | 無し。道ごとの検査の有無を見るものが無い。使い方の手本は `internal/issue/fault_test.go`（打ち直して揃う）と `internal/triage/fault_test.go`（`After`）。 |
| `tests/` の下のファイルに、語 tray と bun を書かない。語 bun と bunx は、行の末尾か、空白か `"` が続く形がどのファイルでも落ちる。語 tray を名指してよいのは `tests/ci.sh`・`tests/lib/scope.sh`・`tests/lib/image-scope.sh`・`tests/isolation`・`tests/andon-init.sh` の 5 つだけで、その 5 つでも tray を含む行に `cd`・`node`・`npm`・`npx`・`scripts/`・`node_modules` を書かない。隠れた置き場と `node_modules` の下は見ない。 | `go test ./...` の `workflow_test.go`（`TestWorkflowTrayOnlyInTrayJob` の `trayProblems`）。 |

## 約束と文書

| 決まり | 守らせるもの |
|---|---|
| 約束の正は `schema/`。schema を変えたら `docs/contract.md` と tests も直す。 | `tests/schema.sh`。`docs/contract.md` の例を schema と突き合わせる。 |
| andon の葉を足す・変えるときは `internal/cli/leaves.go` の表に載せ、`andon help --all --markdown >docs/commands.md` と `andon help --all --bash >image/completions/andon` で作り直す。 | `tests/commands.sh`。作り直したものと比べ、`package/` の skill・フック・テンプレートが名指すコマンドを表と照らす。 |
| `go:embed` で repo のファイルを足したら、`image/Dockerfile` の `COPY` と `.dockerignore` も直す。 | `tests/image.sh`。image の build で、`go build` が埋め込むファイルを見つけられずに落ちる。 |
| `package/` の変更のうち、検証の skill（`.claude/skills/verify-andon/`）の機能の地図の「変えたら動かすパス」に当たるものは、マージしてセルへ当てたあと（`image/apply-main.sh apply`）、検証の課題が当たる機能をセルの本物で動かす。検証の課題は Chief of Staff が `package/skills/chief-of-staff/playbooks/verify.md` の手順で切る。地図に無いパス（`package/lib/`・`package/host/` など）の変更では、検証の課題は切られない。`internal/`・`cmd/`・`package/` にファイルや package を足したら、同じ PR で地図を直す。「変えたら動かすパス」の下なら、それを動かす細かい機能の「見るファイル:」に足す。どの機能にも当たらないか、どの細かい機能の道も通らないなら、機能のパスと細かい機能に足すか、地図の目次（`features/README.md`）の「地図が覆わないもの」に理由と書く。 | `tests/verify-andon.sh`。機能の地図の形と、地図の「変えたら動かすパス」が repo に在ること、`.claude/skills/verify-andon/scripts/features.sh` が差分から機能を引くことを見る。「変えたら動かすパス」の下のテストでないファイルが、どれかの細かい機能の見るファイルに入ることと、`internal/`・`cmd/`・`package/` の下のテストでないファイルが、地図か「地図が覆わないもの」に入ることも見る。細かい機能が名指したファイルを本当に動かすかは見ない。 |
| `package/host/` の mod は検証の地図が覆わないものがある。mod の画面の振る舞いを変えたら、`.claude/skills/verify-andon/features/` の手作業の項（見る道がオーナーが見るの細かい機能と、その「動かし方」の手順）に、メンテナーが画面で見る手順を同じ PR で足す。その mod を見る項が無くても `features/` に手作業の項として手順を足し、地図が覆わない mod のファイルは「見るファイル:」に書かない（`.claude/skills/verify-andon/features/waiting.md` の `ow-pane` の形）。 | 無し。手順が足されたかを見る検査は無い。 |
| 細かい機能の見るファイルを変えた PR は、変えた振る舞いを通る細かい機能の名前を、commit の本文の `Verify-features: <名前>, …` の行で名指す（書き方は `.claude/skills/verify-andon/features/README.md` の「変更ごとの名指し」）。見るファイルに載っているだけの細かい機能は名指さない。Go のファイルでコメントだけを変えたもの（`//go:` の指令と cgo の前置きを除く）は名指しが要らない。名指せる細かい機能が無ければ、同じ PR で細かい機能を足して名指す。名指す名前は、検査の出力が並べる細かい機能の説明から選び、git log の前例から探さない。commit の前の `tests/run --changed` で名指しの不足が出たら、その変更を入れる commit の本文に書き、commit したあと `bash tests/verify-andon.sh --shape` で確かめ直す。 | `tests/verify-andon.sh` の 3c。base から HEAD までに変えた見るファイルごとに、それを見る細かい機能が名指されていないか、地図に無い名前を名指すと落ちる。手元（CI の外）では commit していない変更も変えたファイルに数え、落ちた行は見る細かい機能を名前と説明の1文で並べる。Go のファイルは `.claude/skills/verify-andon/scripts/gocode.go` が go/scanner で字句の並びを比べ、コメントだけの変更を除く。base は PR の CI では `.github/workflows/tests.yml` の tests の job が渡す。名指した細かい機能が変えた振る舞いを本当に通るかは見ない。 |
| `package/skills` の文を `playbooks/` へ移したら、`tests/words.sh` の禁止語に当たらないか回す。 | `tests/words.sh`。CI でいつも走る。 |
| `package/skills/chief-of-staff/playbooks/cut.md` の「Chief Engineer の文書を受けたら」の 4 は、`tests/package/14-acceptance-evidence.sh` が 1 行目を正規表現で見ている。1 行目に「依頼書に切る案」、完了条件に受け入れ条件の番号を書く文、`andon issue create` に `acceptance=4,13` を渡す文がこの順に並ぶこと。4 に文を足すときは 1 行目を崩さず、字下げした続きの行に足す。 | `bash tests/package.sh` の節 `tests/package/14-acceptance-evidence.sh`。4 の 1 行目が正規表現に合わないと落ちる。 |
| 報告や依頼書の文を `docs/`・注釈に写したら、commit の前に `bash tests/words.sh` を回す（報告・依頼書は語の検査を通らず、禁止語が残っている）。 | `tests/words.sh`。CI でいつも走る。 |
| README を直すときは、同じ PR で `README.md`（英語）と `README.ja.md`（日本語）の両方を直す。文の正は `README.ja.md`（ADR-0046 決めたこと 3）。 | `tests/readme.sh`。2 つの見出しの並び・相対リンクの先・command・図のノードと矢印がずれると落ちる。文の意味のずれは見ない。 |
| 設計の正は `docs/design.md` と `docs/adr/`。 | 無し。どれを正とするかの決まりで、見るものが無い。 |
| Chief Engineer の skill の骨格の正は `docs/design.md` §1.8。`package/skills/chief-engineer/SKILL.md` の手順を変える PR は、同じ PR で §1.8 も直す。 | 無し。`tests/package.sh` は skill の有無を見るだけで、SKILL.md と §1.8 の食い違いは見ない。 |
| 決定の記録は `docs/decisions/` に1件1ファイルで足す（書き方は `docs/decisions.md` の冒頭。`docs/decisions.md` の表には行を足さない）。 | `tests/smoke.sh`。`docs/decisions/` のファイルの名前と行の形、`docs/decisions.md` の凍結した表に行が足されていないことを見る。 |
| ADR の番号・状態行・覆し方は `docs/design.md` §1.8 の「置き場」。 | `tests/adr-index.sh`。ADR の状態行と索引、決定の記録を突き合わせ、`docs/adr/README.md` の一覧の行が在る ADR を指すことを見る。 |
| ADR は `tests/adr-new <英字の短い名前> "<タイトル>"` で始める。番号を手で決めない。同じ番号の ADR が main と重なったら、あとからマージする側が取り直す。 | `tests/adr-index.sh`。`docs/adr/` に同じ番号の ADR が 2 本あると落ちる。 |
| ADR の PR は `docs/adr/README.md` の一覧に触らない。一覧は、バージョンを切る PR が `bash tests/adr-index.sh --write-list` で置き換える。 | `tests/adr-index.sh`。一覧の見出しの下のバージョンを `CHANGELOG.md` の一番上のバージョンと突き合わせ、違えば落ちる。ADR ごとの行は求めない。 |
| ADR を足したら、決定の記録にも ADR 1本につき1件を `docs/decisions/YYYY-MM-DD-adr-NNNN-<タイトル>.md` で足す。 | `tests/adr-index.sh`。ADR ごとに `docs/decisions/` の対か `docs/decisions.md` の凍結した表（§14）の行が無ければ落ちる。 |
| オーナーの決定を日付つきで足したら、小さな改めでも、その日付の決定の記録を `docs/decisions/` に1件足す。ADR の「決めたこと」に後の日付で足した項は `YYYY-MM-DD-adr-NNNN-<タイトル>.md` で ADR-NNNN を名指し、`docs/design.md` に「YYYY-MM-DD のオーナーの決定」と書いた行は出典に design.md の節を書く。名指しは記録の名前か出典の行に書き、ADR の項は出典に「決めたこと」の番号も書く（同じ日の 2 件は「決めたこと 25・26」か 2 件の記録）。前例を探さない。 | `tests/adr-index.sh`。ADR の最初の記録と状態行の決定の日より後の、2026-11-30 からの日付ごとに、同じ日付で名前か出典の行が ADR か design.md を名指す記録が無ければ落ちる。読む日付は、「決めたこと」の項・見出し・太字の日付と、ADR と design.md のどこでもオーナーと並べた日付。先の予定（日付のすぐ後が「に・まで・から」など）とコードフェンスの中は読まない。design.md だけの PR でも `tests/lib/scope.sh` が選ぶ。skill だけに足した決定は見ない。 |
| 迷ったら推奨案で進めて報告に書く。 | 無し。判断の決まりで、見るものが無い。 |
| 1ファイル1読み手。人用の文書（`README.md`・`docs/`）に機械が読む行を埋めない。AI 用の文書（この `AGENTS.md`・`REVIEW.md`・`package/skills/`）に人向けの経緯を書かない。 | 無し。読み手は文の中身で決まり、機械では見分けない。 |
| この repo は public。秘密・個人の環境に固有の値（セル名・ホスト名・ポート番号・メールアドレス・ユーザー名・ホームのパス）・案件に固有の名前を入れない。例は架空の名前（`example.com`・`<owner>`・`sample-site`）で。禁止リストは repo の外に置く（書き方は `tests/README.md`。リストの語を repo に書かない）。 | `tests/public.sh`。禁止リストと秘密の形に当たる行で落ちる。 |
| この表の決まりは「決まり｜守らせるもの」の対で書く。守らせるものは、検査・command・hook・repo の設定の名前か、「無し。」と理由。 | `tests/agents-md.sh`。表の外の決まり・対になっていない行・名指したファイルが無い行で落ちる。CI でいつも走る。 |
| settle（オーナーのマージの片付け）の約束は、コードの注釈・`docs/dispatcher.md`・`docs/contract.md`・`process/states/human-merge.yaml`・`docs/decisions/` に写されている。settle を変えたら全部を揃え、YAML を変えたら `andon process render` で `docs/process/` を作り直す。 | `tests/process.sh`。`docs/process/` が `process/` から作り直しても変わらないことを見る。ほかの写しの食い違いは見ない。 |
| ADR の決定の索引の「今の正」は、実物の `ls`・`grep` で在るパスを確かめてから書く。 | `tests/adr-index.sh`。「今の正」が「この ADR」でも repo に在るパスでもないと落ちる。 |
| ADR の決定の索引の「今」は「生きている」「覆された」「役目を終えた」「まだ実装していない」のどれかで始める。「今の正」の欄のバッククォートはパスとして読まれるので、パス以外をバッククォートで囲まない。 | `tests/adr-index.sh`。「今」が4つの語のどれでもないか、「今の正」のパスが repo に無いと落ちる。 |
| セルの入口 `init/bin/bootstrap` は薄い入口で、前に作ったセルには届かない。sub-command の動きは本体の `package/host/bootstrap` に書く。入口の動きを変えるときは入口の `entry` と本体の `need_entry` の番号を上げ、CHANGELOG の「上げるときにすること」に置き換える手を書く。入口を変えたら `tests/andon-init.sh` の控え（`entry_sum`・`entry_num`）を直す（ADR-0048 決めたこと 12）。 | `tests/andon-init.sh`。入口の中身のハッシュと番号を控えと、本体の `need_entry` を入口の番号と突き合わせ、違えば落ちる。動きが変わったか（番号を上げるべきか）は見ない。 |

## PR とマージ

| 決まり | 守らせるもの |
|---|---|
| `.github/workflows/**` と `tests/public*.sh` を弱める変更はオーナーが見る。 | `package/gate.json` の `tier_c_paths`。gate がレベル C にし、委譲の `merge` が C でなければオーナーのマージに回す。 |
| 課題の一生の動き（finish・resume・gate の返し方など、`model/IssueLife.tla` が写しているコード）を変える PR は、同じ PR で `model/` のモデルも直す。回すのは `model/check`（ADR-0025）。 | `model/check` を `.github/workflows/model.yml` が回し、モデルと `process/states/issue.yaml` の状態を対応表で照らす。コードとモデルのずれは見ない。 |
| 規則（`model/IssueRules.*`）・控え（`model/expected.txt`）・対応表（`model/issue-map.txt`）を弱める・消す変更は、既定の条件表でレベル C になり、オーナーが見る。Andon を開発するセルでは、v0.0.x の間、オーナーがセルの条件表の上書きでレベル B に下げる（ADR-0041 決めたこと 10・11）。 | `package/gate.json` の `tier_c_paths`。gate がレベル C にし、委譲の `merge` が C でなければオーナーのマージに回す。 |
| 課題の一生に触れる設計を Chief Engineer がモデルで調べるときは、`model/` のモデルと規則を自分の課題の資料置き場に写して案を書き足し、statechart と `model/check --draft <フォルダ>` の両方で調べる（statechart は「行ける」の形の規則を調べない。口の中身は `model/README.md` の「下書きを調べる」）。写しの控え・対応表・壊した見本は直さず、足す規則と変わる見込みの控えを文書に文で書く（直すのは実装の PR の担当）。 | 無し。Chief Engineer の検討の手順で、どの道具で調べたかを見るものが無い。 |
| main へ直接 push しない。 | GitHub の ruleset `main`。PR を通さない push を断る。 |
| マージはオーナーがする。 | `package/settings.json` が担当の `gh pr merge` を deny する。 |
