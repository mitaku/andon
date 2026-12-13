# tests/

`for f in tests/*.sh; do bash "$f" </dev/null; done` で全部回る。標準入力を閉じるのは、端末（pty。hc の端末も）では EOF が来ず、標準入力を読む偽の command が止まるため。CI は `tests/lib/run-tests.sh` で並べて回し、1本ごとの秒を表に出す（`tests/ci.sh` がその道具と、image の検査を飛ばしてよい PR の判定 `tests/lib/image-scope.sh` を見る。[docs/image.md](../docs/image.md) の「CI の所要時間」）。

要るのは bash・python3（標準ライブラリだけ）・jq・Go（`mise.toml` のバージョン）・Node.js（手元の推奨のバージョンは `mise.toml`、CI は runner に同梱のバージョン）。`tests/andon*.sh` は `andon` を `go build` で一時ディレクトリに焼いて回す（`ANDON_BIN` があればそれを使う。CI の tests の workflow が渡す。dispatcher は自分の実体の名前が andon のときだけ見回るので、`ANDON_BIN` のファイルの名前か symlink を辿った実体の名前が andon でなければ、`tests/lib/andon.sh` が場面を回す前に理由の1行で落とす）。go が PATH に無ければ `mise exec` で焼く。`tests/lib/run-tests.sh` は並べる前に `mise install` を一度打つ（入っていない go を並べた `mise exec` が同時に入れると、入れ終わる前の go を exec して落ちる）。`tests/andon-boot.sh` は偽の HOME・偽のセル・偽のパッケージで `andon boot` を2回打ち、生成（信頼の設定を含む）と冪等を見る（PATH に hc を置かないので起動しない）。`tests/andon-init.sh` は `andon cell init x` でセルの repo を作り、偽のイメージ（`package/` を一時ディレクトリの `opt/andon` に写したもの。`ANDON_IMAGE_ROOT`）で `bin/bootstrap --dry-run` と `host-install`（偽の HOME）を回す（docker を PATH に置かない）。薄い入口が本体を取り出す順（create・cp・rm）・焼く回数・名指しの本体・help の案内は、同じ偽のイメージを `docker create`・`docker cp` で返す偽の docker で見る。薄い入口の中身のハッシュと番号の控え（`entry_sum`・`entry_num`）もここにあり、入口を変えたら控えを直す。`tests/andon-issue.sh`・`andon-gate.sh`・`andon-triage.sh` は kanban の CLI（`kanban`）を `tests/lib/kanban.sh` で一時ディレクトリに焼いて PATH の先頭に置く（`KANBAN_BIN` があればそれを使う。CI の tests の workflow が渡す）。`tests/andon-issue.sh` の start は bare な origin とその clone・偽の hc で、worktree と branch・`hc run`・`kanban start`・最初のメッセージが届かないときの案内・finish での片付けまでを見る。`tests/andon-chief-of-staff.sh` も同じ `kanban` と偽の hc で、起動する・二重に起動しない・`chief_of_staff` が直る・2人なら止まるを見る。`tests/andon-dispatcher.sh` も同じ `kanban` と偽の hc・gh で、Go のテストへ移していない dispatcher の場面（フックで届ける・止める節など）を見る。review-request → レビュアー → gate → マージ → finish の一周と、レビュアーの起動・留守・finish・lock の場面は、`internal/issue/reviewloop_test.go` が焼いた andon で `andon dispatcher run --once` を打って見る。`tests/kanban.sh` は herdr-flightdeck の `deck-v0.4.0` の振る舞いテスト（`tests/kanban/test-deck.mjs`。写しのまま。node が要る）を `kanban` に当て、`kanban --help` に別名 `deck` が無いこと・`--version` を見る。Go の単体テストは `go test ./...`。`tests/package.sh` は `package/` の skill・プロファイル（顔ぶれ・frontmatter・仮設の語が残っていないこと）・`gate.json`（schema に合う）・`settings.json`・statusline を見る。節は `tests/package/` に1節1ファイルで置き、`tests/package.sh` が名前の順に読む。節を足す PR は `tests/package/` に新しいファイルを置き、入口とほかの節を書き換えない。skill に書いた機械向けの手順（`report.json`・問いの JSON・`issue.yaml` の予約キー）は、skill の塊をそのまま抜いて偽の kanban で回し、schema に通す。`tests/schema.sh` は `schema/` と `docs/contract.md` の例を突き合わせる（照合は `andon schema batch`。command が書く前に照らすのと同じ検査器。schema に新しいキーワードを使うなら、先に検査器〈`internal/contract` の `Keywords`〉と lint〈`package/lib/andon/schema_check.py` の `KEYWORDS`〉に足す。pattern には ECMA-262 と Go で意味が割れる `.`・`\s`・`\d`・`\w`・`\b` を使わず、明示した ASCII の文字クラスで書く。lint が落とす）。`tests/schema.sh` は制約を緩めた schema の写しで自分を回す自己検査を持つ。command の出力は、`andon-issue.sh`・`andon-dispatcher.sh` など写す側の検査（`bash tests/schema.sh --emitters` が出す）が `ANDON_EMIT_DIR` に写したものを schema に通す。`tests/lib/run-tests.sh` が同じ回で写す側を走らせたときは、その1度目の実行が写したものを読み、回し直さない（写す側が全部終わってから `tests/schema.sh` を起動する）。単独で `bash tests/schema.sh` を打つと写す側を自分で走らせるので、2分ほどかかる。

ほかの検査（細部は各 `.sh` の先頭のコメント）: `tests/andon-create.sh`（`andon project create`）・`tests/andon-impact.sh`（`andon issue impact`）・`tests/andon-measure.sh`（`andon metrics show` の入口・表・終了コード）・`tests/andon-signal.sh`（`andon signal collect`・`auth`）・`tests/andon-dispatcher-signal.sh`（dispatcher の巡の、外の信号の段）・`tests/process.sh`（流れと状態の定義 `process/` と `schema/process/`）・`tests/sshd-env.sh`（sshd の `SetEnv` と Dockerfile の `ENV`）・`tests/words.sh`（置き換えた語が戻っていないか。`tests/words-selftest.sh` がその自己検査）・`tests/public-selftest.sh`（`tests/public.sh` の自己検査）・`tests/adr-index.sh`（ADR の冒頭の決定の索引が「決めたこと」の番号と repo のパスに合い、同じ番号の ADR が 2 本無く、ADR ごとに状態行と決定の記録があり、`docs/adr/README.md` の一覧の見出しのバージョンが `CHANGELOG.md` の一番上と同じか。壊した写しで落ちることも自分で確かめる。`--list` が今の一覧を出し、`--write-list` が一覧を作り直す）・`tests/adr-new.sh`（ADR の番号を取る `tests/adr-new`。一時の bare の repo と worktree で、枝の木・origin の控え・追跡していないファイルの番号を飛ばし、同時に打っても重ならず、fetch できないと置かないか）・`tests/agents-md.sh`（root の `AGENTS.md` が「決まり｜守らせるもの」の表で、守らせるものが名指したファイルが在るか。文書だけの PR でも走る。壊した写しで落ちることも自分で確かめる）・`tests/verify-andon.sh`（検証の skill `.claude/skills/verify-andon/` の目次と機能の地図と道が1対1で、手順が名指す command とパスが在り、節の形が崩れていないか。文書だけの PR でも走る。道は回さず、手元でも CI でも同じ回し方で数秒で終わる。壊した写しで落ちることも自分で確かめる）・`tests/smoke.sh`（型を示す1本）・`tests/apply-main.sh`（`image/apply-main.sh`。試しの repo と一時の `/opt/andon`・`kanban` に向けて、当てる・状態を出す・戻すを回す。`go build` は本物、`andon boot` と `hc` は偽物。sudo は使わない）。

## skill の決まりを字面で守る検査の型

`tests/package/` の節には、skill に書いた決まりの文を grep で守る検査がある。先に段（見出しの行から次の段の手前まで）を `sed -n` で切り出し、その中だけを見る。型は3つあり、素通りする写しが違う。

- **断片の grep**: 決まりの語の一部（`grep -qF '理由だけで捨てない'`）が段の中に在るかを見る。語や段を消した写しは落とす。断片を残したまま、同じ行に例外の句を足す・続きの行や別の箇条に抜け道を書く写しは素通りする。段が在ることや、ほかの所から指されていることを見るのに使う。
- **行を丸ごと比べる**: 要の行を控えの文と `[ "$line" = "$want" ]` で比べる。同じ行に足した抜け道も落とす。行を別の行へ移す写しと、別の箇条に足した抜け道は素通りする。文を変えたら控えも直す。
- **箇条の並びを比べる**: 段の箇条の見出しを並べて控えと比べ、箇条でない行（字下げの続きの行など）が段に無いことも見る。別の箇条を足す・続きの行に書く抜け道を落とす。意図して変えたら控えを直す。

要の決まりは断片の grep だけで守らず、行を丸ごと比べる型と並びを比べる型を重ねる。どの型も、抜け道を足した写しを作って落ちることを同じ節で確かめる。手本は `tests/package/29-pre-review-rebuttal.sh` の `rebuttal_miss`。

段や節の全体のハッシュを控えと比べる形は足さない。決まりにかかわらない行を変えるたびに控えを写し直すことになり、並べて走る PR が控えの行でぶつかる。決めた文の外の行に足した抜け道は字面の検査で見ず、レビューで見る。決めた文の外の言葉を変えた写しが通ることも、同じ節で確かめる。`tests/package/61-no-section-hash.sh` が、`tests/package/` の下のファイルと入口にハッシュを取る command か、ハッシュの控えの形の 32 字以上の 16 進の文字列があると落とす（注釈の行も見るので、注釈でハッシュの command を名指さない）。中身そのものを控えで守ると決めた所（薄い入口の `tests/andon-init.sh` の `entry_sum`）は `tests/package/` の外に置く。

## セルの本物から切り離す

検査はセルの本物の kanban と HOME に書かない。`tests/*.sh` は `tests/lib/andon.sh`・`kanban.sh` を読むと `tests/lib/isolate.sh` も読み、一時ディレクトリから上の git の repo を探さないようにして（`GIT_CEILING_DIRECTORIES`）、受け継いだ `KANBAN_ROOT`・`CLAUDE_CONFIG_DIR`・`CODEX_HOME`・`ANDON_HOME`・`XDG_STATE_HOME`・`XDG_CONFIG_HOME`・`XDG_DATA_HOME`・`HC_*` を外し、`ANDON_WORKSPACE`・`GHQ_ROOT` は一時ディレクトリの中の無い場所へ向ける（外すと既定がセルの本物を指す）。kanban の CLI は、上に `kanban/` が無いと git の main checkout から上の `projects/*/kanban` を探すので、TMPDIR が repo の中にあると、一時ディレクトリで打った検査がセルの kanban に届く（[decisions/2026-11-11-tests-isolated-from-cell.md](../docs/decisions/2026-11-11-tests-isolated-from-cell.md)）。

確かめるのは `tests/isolation [<tests/x.sh>...]`（手で打つ。全部で十数分）。PR では、`.github/workflows/tests.yml` の job isolation が、PR の変更から `tests/lib/scope.sh --isolation` が選んだ検査を `tests/isolation` で回す（選ぶものが無ければ回さない。image の検査は docker が要るので回さない）。偽のセル（番兵の kanban と HOME と、セルの repo の根・`GHQ_ROOT`）を作り、`KANBAN_ROOT`・`HOME`・`CLAUDE_CONFIG_DIR`・`XDG_STATE_HOME` などを番兵へ、TMPDIR を repo の写しの中に向けて `go test ./...` と `tests/*.sh` を回す。番兵が1つでも変われば、変わったものを出して落ちる（go が自分で書く `~/.config/go` の telemetry は数えない）。番兵のファイルを読んだ検査も、読んだファイルを出して落ちる。画面に出すのは、増えた・消えた・変わったパスを上から4段のフォルダごとに数えたまとめ（40 か所まで。超えるときは、か所の多いフォルダから1つ上にまとめる）と、読んだファイル（40 件まで）だけで、全部は `${TMPDIR:-/tmp}/isolation.XXXXXX` に残してそのパスを出す。GitHub Actions では、全部を畳んだ group でログにも出す。読んだかは atime で見るので、atime が動かない置き場（noatime）では落ちる。番兵には、本物のセルで起きた形として、中身が空の memory の目録と壊れた JSON の plugin の控えを置く。`ANDON_TEST_SKIP=tests/image.sh` で image の検査を飛ばせる。終わるとき（TERM・HUP で止めたときも）は、一時の置き場を消す前に、その回の一時の置き場を cmdline・作業フォルダ・環境の値に持つプロセスを止め、止めたものを1行ずつ出す（検査が裏に残したプロセスが、親を失って回り続けないように。`tests/isolation-reap.sh` が見る）。10 秒で止めきれなければ FAIL の行を出し、検査が通っていても 0 で終わらない。KILL で止めたときは片付けが走らない。

## public 検査の禁止リスト

`tests/public.sh` は、秘密の形に加えて、**固有の値の禁止リスト**を全ファイルに当てる。リストの中身（セル名・ユーザー名・案件名など）が git の履歴に残らないよう、**リストは repo の外に置く**。

- 手元: `${ANDON_PUBLIC_DENYLIST:-$HOME/.config/andon/public-denylist}`
- CI: secret `ANDON_PUBLIC_DENYLIST`（中身を env で渡し、ワークフローが一時ファイルに書いて読む）。secret はオーナーが置く。
- リストが無いときは、秘密の形だけを検査し、「禁止リストが無いので固有の値は見ていない」と出して通る。**public にする前の検査（design.md §5.3 の 8）は、必ずリストを置いて回す。**

書き方: 1 行に 1 語。大文字小文字は区別しない。`#` で始まる行と空行は無視。例:

```
# セル名
example-building
# 案件名
example-project
```

## image の検査

`tests/image.sh` は Docker があれば実際にビルドしてコンテナを起動する。セルの claude と codex を `/workspace` の下の新しい dir で起動し、信頼の画面が出ないことも見る（最初の画面は `tests/lib/pty-probe.py` で pty に起動して読む。標準ライブラリだけ）。手順と CI の配布条件は [docs/image.md](../docs/image.md)。Docker が無いローカルでは SKIP、CI では失敗する。

`tests/host.sh` は実物の mod を Node.js の VM に読み（node が無ければ手元では skip、CI では落ちる。`tests/kanban.sh` と同じ）、偽の `herdr`・`gpui-kit` API で名前付け・同名の無操作・レビュアーの除外・別マシンの配置・rename 以外を呼ばないことを検証する（`tests/host/mod.mjs`）。画面の mod（inbox・kanban-board・context-header・files-plus・waiting）は `tests/host/screen.mjs` が、JavaScript の構文（`node --check`）・`mod.json`・`keys.json`・レイアウト `andon` の名前付けの block、Andon に合わせた所（context-header の名前・kanban-board の kanban の見つけ方・waiting が `andon waiting list --json` の出力を描くこと・2 つの mod が呼ぶ command の一覧）を見る。`tests/andon-init.sh` は mod とレイアウトの初回配置、既存ディレクトリ・レイアウト・リンクの保護、App の環境変数による置き場と WSL の明示指定も確かめる。本物の App の描画とレイアウトへの配置は、このテストには含まれない。

`tests/host/screen.mjs` に mod の検査を足すときは、mod が返した配列・Map・Error を `tests/host/from-mod.mjs` の `fromMod` で今の realm に写してから `assert.deepEqual` や `instanceof` で比べる。mod は別の realm の VM で動くので、写さずに比べると中身が同じでも外れる。関数を含む値は写せずに投げるので、欄ごとに比べる。
