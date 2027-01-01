# セルを立てて1本流す（手順）

- 状態: **手順**（2026-11-05 起草。[design.md](design.md) §5.2 の P7「セルを立てて1本流す」の手順として書き、P7 の実測と日々の運用で直しながら今の形になった）。読み手は人。ホスト（docker と bash がある Linux か WSL）で打つ。
- 入力（正）: andon main の `README.md`・`init/`・`internal/plantinit`・`internal/boot`・`docs/image.md`・[dispatcher.md](dispatcher.md)・[adr/0001-skills-distribution.md](adr/0001-skills-distribution.md)。節ごとに打ち直して確かめたものではなく、コードに合わせて直し続けている。この文書の「通ったら見えるもの」と食い違えば、実測が正で、この文書を直す。
- 書き方: `<owner>`（GitHub のオーナー）・`<バージョン>`（image の tag）・`<email>` は自分の値に置き換える。セルの名前（slug）は例として `home`。

## 役の配置と起動（一覧）

誰が・どの端末で・何をきっかけに起動するか・止まったら誰が戻すか。コードで確かめた形（`internal/boot`・`internal/chiefofstaff`・`internal/chiefengineer`・`internal/issue`・`internal/dispatcher`）。ほかの文書（[dispatcher.md](dispatcher.md)・[contract.md](contract.md) §8・skill）はここへリンクする。ラベルの値の正は contract.md §8。

| 役 | 端末の名前 | 出る場所（Space / tab） | 起動するのは・きっかけ | 止まったら誰が戻すか |
|---|---|---|---|---|
| dispatcher | `dispatcher`（セルに1つ） | kanban が1つならその指揮側の Space の tab「dispatcher」、2つ以上なら `<セルの slug> plant` の tab「dispatcher」 | boot（起動のたび。`andon boot`）。`hc run --keep` で起動する | boot と Chief of Staff のフックが、前に出ているものが `andon dispatcher run`（名前を変える前のバージョンが起動した `andon dispatcher` も）でなければ片付けて起動し直す（dispatcher.md §5）。作り直しの直後は前に出ているものが取れるまで boot が数秒読み直し、取れなければ「確かめられなかった」と書く（「すでに動いている」とは書かない）。戻らなければオーナーが `andon boot` |
| Chief of Staff | `<slug>-cos` | 指揮側の Space `<slug>` の tab「CoS」 | オーナーが `projects/<slug>/` で `andon open`（動いていればそれを使う）。`hc run --keep` で起動する | 作り直しか herdr-core の停止のあとは、herdr-core 0.1.23 以上なら同じ端末のまま自分で戻る。template の起動行の頭の `andon terminal arm` が出した再開の合図で、herdr-core が `andon terminal resume` を起動し、前の会話の続きから（記録が無ければ新しい会話で）起動し直す。戻った Chief of Staff はオーナーを待たずに起動したときの手順を始める（[ADR-0082](adr/0082-resume-in-place-and-kept-herdr-core.md)）。戻らなかったとき（herdr-core が古い・再開が失敗した）は、オーナーが `hc kill` してから打ち直す。起動し直した Chief of Staff 自身も同じ command を打てる。作り直しで戻った素のシェルの端末（top-level の argv も前に出ているものも素のシェル）は、打ち直せば command が数えずに片付け（keep を外して kill・rm）、起動し直して chief_of_staff を合わせる。数えるのは hc の agent が Claude Code の端末だけで、その場で戻った端末（top-level の argv がシェル）はラベル `resumed` が最初のプロセスの pid と合うときだけ数える。どちらとも言えない端末（オーナーが中で使っているなど）があれば触らずに止まる。dispatcher は、素のシェルに替わった Chief of Staff の端末を留守と読む |
| Chief Engineer | `<slug>-<id を小文字>` | 指揮側の Space `<slug>` の tab（課題ごと） | Chief of Staff かオーナーが `andon design start "<タイトル>"`（Chief of Staff は経緯を `--brief -` で stdin から渡し、依頼書の既定の行の下に入る）。1プロジェクトに同時に複数いてよい | 最初のメッセージが届かなければ dispatcher が送り直す。それ以外は Chief of Staff が `hc read` で見てオーナーへ。作り直しで戻った端末（top-level の argv ごと素のシェル）・端末が無い Chief Engineer は、`andon issue resume <id>` が同じ worktree でセッションの続きから起動する（記録が無ければ止まり、オーナーの go で `--fresh`）。`andon design start` はほかの Chief Engineer の端末に触らない（[ADR-0012](adr/0012-resume-and-worktree-home.md) 決めたこと 12）。Stop フック（`andon issue stop-check`）は Chief Engineer の課題を止めない（オーナーとの対話の間、報告も問いも書かずにターンを終えるのが正常） |
| 担当 | `<slug>-<id を小文字>` | 作業側の Space ＝ 課題（[ADR-0003](adr/0003-task-spaces.md)）。ラベルの id は `andon-<slug>-<id>`、App での名前は `<id> <タイトル>`、tab は `<id>` | Chief of Staff が `andon issue start <id>` | 最初のメッセージが届かなければ dispatcher が送り直す。止まりは dispatcher が `<news>` で Chief of Staff に知らせ、Chief of Staff が `hc send` で続けさせる。作り直しで戻った端末（top-level の argv ごと素のシェル）は、dispatcher が終わった端末（`finished`）として知らせる。`doing` のままなら `andon issue resume <id>` で同じ worktree・branch のままセッションの続きから起動する（worktree が消えていれば戻す。記録が無ければ止まり、オーナーの go で `--fresh`。[ADR-0012](adr/0012-resume-and-worktree-home.md)） |
| レビュアー | `<slug>-<レビューの id を小文字>` | 担当と同じ Space・tab に横に並ぶ | dispatcher。担当の `andon issue review-request` の報告を拾って起動する | dispatcher が起動したものも、担当と同じく最初のメッセージが届かなければ（`hc run` の `sent: false`、か `sent: true` でも `started: false`）ラベル `first_message.sent=false` を付けて預け、dispatcher が次の見回りでレビュアーの文を送り直す（[dispatcher.md](dispatcher.md) §5）。それ以外は担当の依頼で Chief of Staff が起動し直す |

- **dispatcher と gate**: 担当の `andon issue submit`（`status: review`）を拾った dispatcher が `andon issue gate` を回す。gate は PR の head の GitHub の checks が揃うまで `wait`（終了コード 5）を返し、**通知も問いも出さない**。dispatcher が見回りのたびに gate から回し直す。checks が1つも無いまま 30 分たつと `needs_human`。
- **PR の印（`andon/gate`）の読み方**: gate と dispatcher は、PR の今の commit に commit status `andon/gate` を 1 つ付ける（決まりの正は [contract.md](contract.md) §7 の「印」）。緑は「マージしてよい」で、gate が通した PR と、オーナーの判断を待つ PR（説明文が「メンテナーの判断が要る変更です（<理由>）」）に付く。赤は直す途中で、gate が差し戻した PR と、判定のあと担当が直し始めた PR（「作った側が直しています」）に付く。印が無いのは判定の前（レビュー中・CI を待っている・担当が push した直後）で、まだマージしない。印のリンクは gate がその判定を書いた PR のコメントを指す。オーナー待ちの理由が「自動でマージしてよい範囲を超える変更」だけなら、検査・CI・レビュー・受け入れ条件は通っている（gate は委譲の範囲を最後に見る）。Chief Engineer の文書の PR は gate を通らず、`review` に入ると緑（「仕様・設計の文書です。メンテナーがマージします」）が付く。既定ブランチで検査が変わっても緑のまま（前のバージョンが付けた「base が古い」の赤も緑に直る）。印は dispatcher が PR を読むたび（1 分に 1 回ほど）課題の状態に揃え直すので、前のバージョンが付けたオーナー待ちの赤も、そのうち緑に変わる。黄（「メンテナーの確認を待っています」）は、Chief of Staff が別の問いの答えを待つためにその PR を止めている印で、まだマージしない。GitHub の失敗のメール（件名が「Run failed」か「PR run failed」）は、GitHub Actions の実行が落ちたときだけ届き、gate の印では届かない。メールが届いたら、落ちたのは Actions の検査で、gate の判定ではない。
- **Chief of Staff の止め方**（[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 7〜11）: Chief of Staff は、オーナーに待つよう頼む前に `andon issue hold <id> <理由の課題>` を打ち、成功で返ってから頼む。command は課題の鍵と gate の鍵を取り、予約キー `hold` を書き、gate が今の commit を渡していれば印を黄にしてから返る。止めている間、gate は回らず（`andon issue gate` は GitHub を読まずに `wait`）、dispatcher はマージせず、判定のあとに止めたなら判定と gate の問いを捨てる。オーナー待ちの一覧は、止めた PR をマージの依頼に出さず、理由の課題の行の後ろに数える。答えが担当の直しに入ったら `andon issue unhold <id>` で外し、次の巡で gate が回り直して印を書く。担当が `hold` を消しても止めは外れない。理由の課題が done になっても外れず、dispatcher が通知 `hold` で外し忘れを知らせる。
- **最初のメッセージ**: 担当・Chief Engineer・レビュアーの起動は `hc run` で最初のメッセージを渡す。届かなかった（`sent: false`、か `sent: true` でも `started: false`＝送ったが動き出さない）ら、端末にラベル `first_message.sent=false` が付き、dispatcher が見回りで入力を受けられる状態（`idle`）になるのを待って送り直す。オーナーが手で打つのは、急ぐときだけ。
- **信頼の画面**: セルでは出ない（boot と、起動する直前の `andon issue start`・`andon design start` が repo の根と、プロファイルが `--add-dir` で渡すフォルダを信頼済みにする。[image.md](image.md)）。出たら想定外なので、Chief of Staff は `hc keys` で答えず、オーナーへ。
- **役のラベルの付いた端末は Andon の持ち物**: ラベル `role=chief-of-staff`・`role=chief-engineer`・`issue=…` の付いた端末で中身が素のシェル（起動した command も前に出ているものも引数の無いシェル）なら、作り直しで戻ったものとして `andon open`・`andon design start` が片付ける。オーナーがシェルとして使う場所ではないので、シェルが要るなら別の端末を開く。dispatcher の `finished` の知らせ（担当・レビュアーの戻った端末）は知らせるだけで、片付けはしない。
- **Chief of Staff が答えてよい範囲**: 担当の許可の確認で、課題の範囲内のものだけ（skill chief-of-staff の `playbooks/blocked.md`）。範囲外・不可逆はオーナー。auto mode の判定が `hc keys` を拒んだら、許可ルールを足さずオーナーへ回す。

## セルの置き方

セルの repo（`~/src/<slug>-cell`。コンテナの `/workspace`）と、製品の repo（ソース）を分ける。

- `projects/<slug>/` は**セルの repo の実ディレクトリ**（symlink にしない）。kanban（`kanban/`。git の外）と、オーナーが書くプロジェクトの事実（`project.json`: 書いてよい repo・委譲など。[contract.md](contract.md) §11）を置く。
- ソースは ghq の製品の repo（`/workspace/.ghq/<host>/<owner>/<repo>`）。担当は `/workspace/.worktrees/<repo 名>/<slug>-<id>` の worktree で働く（セルの repo の中。置き場の `.gitignore` が `*` なのでセルの git には出ない。[ADR-0012](adr/0012-resume-and-worktree-home.md) 決めたこと 6）。
- セルの repo で `git clean -x` を打たない（`.worktrees/` が消える。`git status` には出ないが `git clean -ndx` は消すと言う。[ADR-0012](adr/0012-resume-and-worktree-home.md) 決めたこと 13 の 6）。
- kanban とソースは `config.yaml` の `repos` でつなぐ（repo が複数でも並べるだけ）。書いてよい repo の正は `project.json` の `repos`（`config.yaml` の `repos` はその部分集合。`andon issue start` が両方を確かめる）。
- 製品の仕様・設計の文書は、製品の repo の `docs/` に置く。
- `projects/<slug>/` の予約名（`project.json`・`AGENTS.md`・`.claude/`・`kanban/`）と誰が書くかは [ADR-0004](adr/0004-project-layout.md)、セルの repo の直下・git で追跡するか（kanban は追跡しない）・別のマシンへの動かし方・オーナーのファイルの守りは [ADR-0005](adr/0005-cell-repo.md)。
- **報告の置き場（tray）と `files/`**: `andon file publish` は、報告を `<日付>-<slug>` の名前でローカルの tray に上げ、その URL を出す（[ADR-0064](adr/0064-tray.md)）。ローカルの tray は boot が起動する常駐で、オーナーは `http://tray.<セル>.localhost:<PORTLESS_PORT>/` の一覧で読む。データは volume `state` の下にあり、セルの repo と一緒には動かない。ローカルの tray にも Cloudflare の tray にも届かないときだけ、`andon file publish` は `files/` に写してそのパスを出す。`files/` は git で追跡する（ADR-0005）。1 ファイル 20 MiB を超えるものは `andon file publish` が拒む。動いているかは `andon tray status` で見る。
- **symlink にしない理由**: 委譲は「オーナーだけが書く」。これを、セルの repo はオーナーのもの、担当は製品の repo の worktree で書く、という分け方で守っている。`projects/<slug>` を製品の repo への symlink にすると `project.json`（委譲・書いてよい repo）が製品の repo に入り、担当の PR で書き換えうる。

## セルに 1 つのものとプロジェクトごとのもの

プロジェクトが複数あるセルで、何がまとまり、何が分かれるか（[ADR-0069](adr/0069-chief-of-staff-per-project.md) 決めたこと 8）。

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

**プロジェクトをまたぐ依頼**: オーナーは片方の Chief of Staff に言う。その Chief of Staff は、相手の Chief of Staff（相手の kanban の `config.yaml` の `chief_of_staff`）へ `hc send` で、`[<slug> の chief-of-staff から委譲]` の印を付けた文を渡す。受け手は、この文をオーナーの承認として扱わない。ほかのプロジェクトの kanban には書かない。依頼を送る専用の command は無い。

**Andon のつまずきを運ぶ**: Andon を開発するプロジェクトが同じセルに無いとき、トリアージが Andon へ委譲と仕分けた項目は、「Andon へ運ぶ: <要点>」というオーナーの手作業になる。依頼書の「手順の正:」の行に、そのまま渡せる「運ぶ文」が入っている。オーナーは、運ぶ文を、Andon を開発するセルの Chief of Staff に渡すか、Andon の repo の issue に自分で貼る。急ぐものと返事が要るものは、Chief of Staff に渡す。Andon の repo は public なので、貼る前に、製品の事情や秘密が文に混ざっていないかを読む。運んだら、手作業を置いたセルの Chief of Staff に済んだと言う。エージェントは issue を立てない（[ADR-0091](adr/0091-use-driven-line.md) 決めたこと 6・7）。

**memory のトリアージ**: memory の置き場はセルに1つなので、どの kanban のトリアージもセルの memory の全件を拾う。同じ memory は、先に適用した方が仕分ける。`keep` 以外に仕分けた memory のファイルは適用で消え、あとから適用する kanban の `andon triage apply` は、自分が集めたあとに消えたファイルの判定を飛ばして残りを適用する。消えずに中身が書き換わった memory があると、`apply` は何も書かずに止まる。

**トリアージのルーチンの時刻**: ルーチンの例（`schedule: "0 9 * * 1"`）を写したままにすると、どの kanban も同じ時刻に集める。プロジェクトごとに時刻をずらすことを勧める。先のトリアージの適用が済んだあとに次が集めれば、同じ memory を2回読んで判定する無駄が減る。

**接頭字を手で選ぶとき**: `andon project create` は、セルのほかのプロジェクトと同じ接頭字を断る（下の §8）。`andon project create` を通さずに `kanban init` を手で打つ道には、この確かめが無い。接頭字は、ほかのプロジェクトと重ならないものを自分で選ぶ。

**根の `.claude/`**: セルの repo の根の `.claude/skills/` と `.claude/agents/` は、セル専用の skill とサブエージェントの置き場で、書くのは Chief of Staff とオーナーである。届くのは、各プロジェクトの Chief of Staff と、作業フォルダが課題のフォルダの役（repo を持たない課題の担当）である。作業フォルダが repo の worktree の担当・レビュアー・Chief Engineer と、Codex で動く役には届かない。根の `.claude/rules/` と `.claude/settings.json` は使わない。rules は担当とレビュアーにも届くので Claude Code の道具からの書き込みを deny で断り、`settings.json` はどの役にも読まれない。全部の役に届かせたい skill は、`local/gh-skills.txt` に書いて入れる。

## 0. 先に知っておくこと: 起草のあとに見つけて直した所

起草のときにコードを読んで見つけた3つは直し済みで、どれも今は通る。F1「image に `andon` が焼かれていない」と `package/environment.md` が無いこと（image が `/opt/andon/bin/andon` を持ち、`tests/image.sh` が CI の実ビルドで 2・3・5 の道を通す）、F2「`andon open` の中身が無い」（9）、F3「`andon issue start` の中身が無い」（10）。

P7 で見つけた F4「セルの `andon` が uid 1001 で、ホストの利用者（uid 1000）の持ち物のセルの repo を読み書きできない」も直した。`andon` は uid・gid 1000 で動く（WSL・cloud-init の既定の利用者と同じ）。`.ssh/authorized_keys` が読めず `ssh は無効` になる・`mkdir /workspace/artifacts: permission denied` の警告・7 の `ghq get` と 8 の `mkdir` が落ちる、はこれが原因だった。前の image で作った volume（中身が uid 1001 の持ち物）は、boot が起動のたびに `andon` の持ち物へ直すので、作り直さなくてよい（`down -v` は要らない）。

P7 で見つけた F5「Herdr App から起動した端末に `claude` が見えず、Chief of Staff が `env: 'claude': No such file or directory` で落ちる」も直した。sshd が image の環境を引き継がず、App が SSH 越しに起動する herdr-core serve の `PATH` に `~/.local/bin` と aqua の道具が無かった。image が sshd に環境を渡し、boot が herdr-core を `~/.local/bin`（App が置く場所）に揃える（4 の「Herdr App からセルへつなぐ」）。

### 前の名前から移す（`artifacts/` → `files/`）

前のセルは納品物を `artifacts/` に置いていた。`files/` に改めたので、セルの中で一度だけ移す。

```bash
cd /workspace
mv artifacts files           # 無ければ何もしない（files/ が既にあれば中身を files/ へ移す）
git add files                # 追跡する（.gitignore の artifacts/ の行は消してよい）
```

`files/` を配る files サーバは無くなった（報告はローカルの tray で読む。[ADR-0064](adr/0064-tray.md) 決めたこと 6）。`files/` の中身は、セルの repo のファイルとして読む。

## 1. image を取る

**やること**: image を取る。GHCR の package `andon` は Public なので、`docker login` なしで pull できる（token は要らない）。

```bash
docker pull ghcr.io/<owner>/andon:<バージョン>      # <バージョン> は vX.Y.Z（配るバージョン）。tag を切るまでは、いまある 40桁の commit SHA のバージョン
```

バージョンごとの変更と、上げるときにすることは [CHANGELOG.md](../CHANGELOG.md)。

- **通ったら見えるもの**: `docker image ls ghcr.io/<owner>/andon` に行が出る。
- **落ちたら見る所**:
  - `denied`・`unauthorized` — image の名前（`ghcr.io/<owner>/andon`）と owner の綴りを見る。古い `docker login` の資格情報が邪魔をしていることがある（`docker logout ghcr.io` してから pull し直す）。fork や自前の registry に置いた private の image を取るときだけ、`read:packages` を持つ token で `docker login` する。
  - `manifest unknown` — GHCR にバージョンが出るのは `vX.Y.Z` の tag を push して tests の job が通ったときだけ（[image.md](image.md)）。main へのマージでは出ない。P7 のように tag を切る前のセルは、すでに GHCR にある 40桁の commit SHA のバージョン（main へのマージで出していた頃のもの）を使う。そのバージョンのまま、日々の直しは 3 の「andon を直してセルで試す」で手元で焼く。
  - `no matching manifest` — 配布は Linux amd64 だけ（[image.md](image.md)）。

## 2. セルの repo を作る（`andon cell init`）

セルの repo は `andon cell init <slug>` が作る（雛形は `init/`。作ったあとは Andon に追従しない。入口の `bin/bootstrap` は薄い入口で、動きは image の中の本体が持つので、Andon を上げると一緒に新しくなる。3 を参照）。置き場は `~/src/<slug>-cell`（`andon-up` が `$HOME/src/*-cell` と、前の形の `$HOME/src/andon-*` を探す。`ANDON_PLANTS` で変えられる）。

前の形の名前（`~/src/andon-<slug>`）で作ったセルは、そのままでよい。改めるなら `bin/bootstrap down` → `mv ~/src/andon-<slug> ~/src/<slug>-cell` → 新しい場所で `bin/bootstrap up`（compose の project と volume は slug から決まるので残る。`~/.config/andon/skip` に書いた名前は書き直す）。

ホストの `andon` は image から取り出す（release は無い）。image の中の `andon` は linux の静的バイナリで、配布は amd64 だけ（ホストが Linux か WSL の amd64 なら、そのまま動く）。

```bash
mkdir -p ~/.local/bin ~/src
# 一時ファイルに取り出してから置き換える（取り出しが落ちても、前の andon を空にしない）
docker run --rm ghcr.io/<owner>/andon:<バージョン> cat /opt/andon/bin/andon > ~/.local/bin/andon.new \
  && install -m 755 ~/.local/bin/andon.new ~/.local/bin/andon && rm ~/.local/bin/andon.new
# image のバージョンと揃っているか（2つの sha256 が同じなら揃っている）
docker run --rm ghcr.io/<owner>/andon:<バージョン> sha256sum /opt/andon/bin/andon ; sha256sum ~/.local/bin/andon
cd ~/src && andon cell init home --image ghcr.io/<owner>/andon:<バージョン> --owner <email>
```

- image を上げたら取り出し直す（ホストの `andon` は image のバージョンと揃える。揃っているかは上の sha256 の2行で比べる）。`~/.local/bin` が PATH に無ければ足す。
- `--owner` は `andon.toml` の `owner`。`project.json`（委譲・書いてよい repo）をこの email の commit だけが信じられるようにする。
- **通ったら見えるもの**: `~/src/home-cell/` に `Dockerfile`（`FROM` ＋ 2行）・`andon.toml`（`slug = "home"`）・`bin/bootstrap`・`local/`・`gate.local.json`・`AGENTS.local.md`・`wiki/`・`projects/`。標準出力に `セルの repo を作った`。パッケージのファイルは無い（design.md §5.1 の 1）。
- **落ちたら見る所**: 取り出しの `docker run` が落ちた（`manifest unknown` など）— 1 の pull を先に通す。`~/.local/bin/andon.new` が残っていれば消す。`はすでにあり、空でない` — 中身のあるフォルダには作らない。別の `--dir` か、中身を退避する。`slug は英小文字・数字・-` — slug の綴り。
- セルの repo を git で持つなら `git init` して commit する（`.ghq/`・`.env` などは雛形の `.gitignore` が外している）。
- 前の雛形で作ったセルは、auto memory を入れたバージョン（[ADR-0020](adr/0020-auto-memory-as-intake.md)）に上げるとき、セルの repo で `grep -qx 'memory/' .gitignore || echo 'memory/' >> .gitignore` を1回打つ（`/workspace/memory/` を git で追わない）。

## 3. 起動する（`bin/bootstrap`）

セルの repo は **uid 1000 の利用者**の持ち物にする（セルの `andon` は uid 1000 で動き、セルの repo をそのまま `/workspace` に載せる）。WSL・cloud-init の既定の利用者は 1000（`id -u` で確かめる）。違うと `bin/bootstrap` は起動する前に止まる。

```bash
cd ~/src/home-cell
bin/bootstrap --dry-run     # docker を打たず、焼く・本体を取り出す・本体を走らせるの 3 つを出す
bin/bootstrap               # 初回: image を焼く → 本体と compose.yaml を取り出す → 起動（入らない。App での開き方を出す）
```

セルの repo の `bin/bootstrap` は薄い入口で、sub-command の中身（本体）は image の `/opt/andon/host/bootstrap` にある（[ADR-0048](adr/0048-thin-cell-entry.md)）。入口は打たれるたびに、セルの image（`andon-<slug>:local`）から本体を `.andon/bootstrap` に取り出し、引数をそのまま渡して走らせる。前に取り出したものは走らせない。image が無いか、image に本体が無いときは、先に1回だけ焼く。Andon を上げて `rebuild` すると、入口の動きも一緒に新しくなる。

- `--dry-run` は docker を打たず、何も書かないので、本体が打つものまでは出ない（焼く・取り出す・走らせるの 3 行だけ）。全部を見るなら、本体のファイルを `ANDON_ENTRY_BODY` に名指しして打つ（例 `ANDON_ENTRY_BODY=.ghq/github.com/<owner>/andon/package/host/bootstrap bin/bootstrap --dry-run`）。
- `bin/bootstrap --help` は本体の使い方を出す。image が無いか、docker に繋がらないときは、焼かずに短い案内を出す。

番号（`SSH_PORT`・`PORTLESS_PORT`・`TRAY_PORT`）はセルの `.env` に書く。`TRAY_PORT` はローカルの tray がコンテナの中で listen する番号で、ホストには晒さない（portless が取り次ぐ。既定 8907）。前の `FILES_PORT` は読まない。**セルを2つ以上立てるなら、ずらす**（ホストの同じ番号を取り合う）。書かなければ既定。

タイムゾーンはセルの `.env` の `CELL_TZ` に IANA の名前で書く（書かなければ `Asia/Tokyo`）。コンテナの `TZ` になり、`date`・git の commit・ssh のシェルの時刻がこれで出る。鍵の名前を `TZ` にしないのは、ホストのシェルの `TZ` がセルに入らないようにするため（compose は `.env` よりホストのシェルの変数を先に使う）。動いているセルで変えたら、`bin/bootstrap down` のあと `bin/bootstrap` で作り直す（`bin/bootstrap` だけでは、動いているコンテナをそのまま使う。焼き直しは要らない）。

kanban の `config.yaml` の `timezone` はセルの `CELL_TZ` と別のもので、食い違っても片方に揃え直さない。dispatcher のログ・routine の `schedule`・`not_before` は kanban の `timezone` で、それ以外の時刻はセルの `CELL_TZ` で出る。揃えたいならオーナーが両方を同じ値に書く。

**`.env` に番号を書く前に、ホストで使われている番号を確かめる**（既定は `SSH_PORT=2222`・`PORTLESS_PORT=1355`。ほかのセル・別の docker・ホストのほかのものと同じ番号だと、起動がポート使用中で落ちる）。

```bash
docker ps -a --format '{{.Names}}\t{{.Ports}}'     # 公開している port（止まっているコンテナも拾う）
ss -ltn                                            # いまホストで listen している番号
grep -rn -i '^ *\(Port\|LocalForward\)' ~/.ssh/config ~/.ssh/config.d/    # ssh config で使っている番号
```

- WSL＋Windows の App なら、Windows 側の ssh config（`C:\Users\<user>\.ssh\config`。4 の「WSL＋Windows の App から入る」）も同じ grep で見る。
- **通ったら見えるもの**: 選んだ `SSH_PORT`・`PORTLESS_PORT` のどちらも、上の3つの出力に出てこない。選んだ番号を `.env` に書いてから `bin/bootstrap`。
- **落ちたら見る所**: `bin/bootstrap` が `port is already allocated`・`address already in use` で落ちる — 出た番号を上の3つで引き、その番号を使っている側を動かすか、`.env` の番号を変えて打ち直す。起動のあとで `.env` の番号を変えたなら、`bin/bootstrap host-install` を打ち直して、ssh config の `Port`・`LocalForward` を同じ番号にする（置いたままなら入れ替わる。手を入れていて残ったら `--replace`。4 の落ちたら見る所）。

- **何が起きるか**: `Dockerfile` の `FROM` から `andon-home:local` を焼く（`local/setup.sh` を走らせる）→ image の本体を `.andon/bootstrap` に取り出して走らせる → 本体が image の `/opt/andon/compose.yaml` を `.andon/` に取り出す → `docker compose up -d` → ログに `[andon boot] ready` が出るまで待つ（最長5分）→ Herdr App での開き方と、TUI（herdr）で入る打ち方を2行で出す。herdr には入らない。TUI で入るなら `bin/bootstrap herdr`（もう一度打てば同じセッションに戻る）。手元に `andon-home:local` がもうあれば焼かず、それが `FROM` の image の上に焼いたものかを照らしてから起動する（`FROM` の image が手元に無ければ照らせないので、そのまま起動する）。
- **PC の再起動のあと**: Docker が動き出せば、セルは手を打たずに戻り、boot がもう一度走る（`compose.yaml` の `restart: unless-stopped`。[ADR-0090](adr/0090-three-days-away.md) 決めたこと 4）。コンテナの最初のプロセスが落ちたときも同じに戻る。Docker が動き出さなければ戻らないので、そのときは Docker を起動する。PC が起動したら Docker も動き出すようにする設定は、下の「[数日離れるとき](#数日離れるとき)」にある。オーナーが `bin/bootstrap down` か `docker stop` で止めたセルは戻らないので、`bin/bootstrap` で起動する。この指定を持たないバージョンで作ったセルには、Andon を上げて `bin/bootstrap rebuild` で作り直したときから効く。
- **通ったら見えるもの**: `bin/bootstrap status` で `dev` が Up。`bin/bootstrap logs` に `[andon boot] ready`（と portless・ローカルの tray・sshd・dispatcher を起動した行）。最後に `[andon-home] 開く: Herdr App で machine andon-home を選ぶ` と `[andon-home] TUI で入るなら: bin/bootstrap herdr` の2行。andon が uid 1001 だったバージョンの image から上げた最初の起動では、`置き場のオーナーを直した: /opt/andon-home/…（uid 1001 → 1000）` の行も出る（volume ごとに1回だけ）。
- **落ちたら見る所**:
  - `Dockerfile の FROM を埋める` — 2 の `--image`。
  - `セルの repo（…）のオーナーが uid <n>` — セルの repo が uid 1000 の利用者の持ち物でない。uid 1000 の利用者で 2 の `andon cell init` からやり直す（uid を合わせ直す仕組みは無い）。
  - `docker デーモンに繋がらない` — docker が起動しているか。
  - `本体を取り出せない` — `Dockerfile` の `FROM` が、入口を分ける前のバージョン（本体を持たない image）。`FROM` を上げて打ち直す。image を焼けないときは、下の「壊れた本体を焼いたとき」の名指しの口で焼き直す。
  - `セルの入口 bin/bootstrap が古い` — 入口を分ける前の入口が残っている。4 の「前に作ったセルの入口を置き換える」。
  - `これは bin/bootstrap の本体で、直には打たない` — `.andon/bootstrap` を直に打った。セルの repo の `bin/bootstrap` から打つ。
  - `手元の andon-home:local は Dockerfile の FROM（…）から焼いたものでない` — 前のセル（同じ slug）の image が残っているか、`FROM` を変えたあと `rebuild` を打っていない。`bin/bootstrap rebuild` で作り直す（`up` は image を消さず、焼き直しもしない）。
  - 5分待っても `ready` が出ず `準備の完了を確かめられなかった` — `bin/bootstrap logs` で boot の警告の行を見る。`andon help` が `command not found` なら `FROM` の image が古い（`andon` を焼く前のバージョン）。
  - ポートが使用中 — `.env` の番号を変えて `bin/bootstrap` を打ち直す。
  - `local/setup.sh` が落ちる — `bin/bootstrap` の build のログ。セル固有の追加（`local/aqua.yaml`・`local/setup.sh`）が原因。

### andon を直してセルで試す（日々のサイクル: `rebuild --from`）

andon を直したら、マージも GHCR も通さず、セルの中の andon の checkout（7 で追加したもの。ブランチのままでよい）から image を焼いて、その image でセルを作り直す。ホストで、セルの repo から打つ。

```bash
cd ~/src/home-cell
bin/bootstrap rebuild --from .ghq/github.com/<owner>/andon    # セルの /workspace/.ghq/… はホストのここ
bin/bootstrap status                                          # 最後の行に FROM と元の commit
```

- **何が起きるか**: checkout の `image/build.sh` で base image `andon:local-<commit の先頭12文字>`（checkout が汚れていれば末尾に `-dirty`）を焼く（kanban・andon の go build も docker の中。ホストに go は要らない）→ セルの `Dockerfile` の `FROM` をその tag に書き換える → セルの image を焼き直す（手元にしか無い tag なので `--pull` は付けない）→ 入口から入り直し、焼いた image から取り出した新しい本体が compose で作り直す（本体と `compose.yaml` は組なので、焼く前の本体では作り直さない）。commit はホストの git で読む（ホストに git が無ければ、今の `FROM` の image の git で読む）。
- **通ったら見えるもの**: `[andon-home] <checkout>（commit: <40桁>）から andon:local-… を焼く` と `Dockerfile の FROM: <前> → andon:local-…`。`bin/bootstrap status` の最後の行が `FROM: andon:local-…（commit: <40桁>）`。
- **GHCR のバージョンへ戻す**: `Dockerfile` の `FROM` を `ghcr.io/<owner>/andon:<バージョン>`（上の行に出た「前」の値）に書き戻して `bin/bootstrap rebuild`（1 の pull が先）。セルの repo を git で持っているなら `git checkout Dockerfile` でもよい。
  - 入口を分ける前のバージョンへ戻すときは、入口も前のものに戻してから `rebuild` を打つ（前の image の本体は無く、前の `compose.yaml` は本体の渡す変数を知らない）。前に作ったセルは、セルの repo の git で `bin/bootstrap` を前のものへ戻す。分けたあとに作ったセルは、履歴に前の入口が無いので、戻す先の image の中で `andon init` を打って取り出す（戻す先の image の andon は、名前を変える前の `andon init` しか知らない）。
    ```bash
    docker run --rm ghcr.io/<owner>/andon:<戻す先のバージョン> bash -c 'andon init x --dir /tmp/x >/dev/null && cat /tmp/x/bin/bootstrap' > bin/bootstrap.old \
      && install -m 755 bin/bootstrap.old bin/bootstrap && rm bin/bootstrap.old
    ```
- **壊れた本体を焼いたとき・image が 1 つも無いとき**: 入口は image から本体を取り出すので、壊れた本体を焼くと `rebuild` を含むどの sub-command も壊れた本体で動く。image を見ずに、直した checkout の本体を名指しして焼き直す。入口は、名指しの本体で動いていることを標準エラーに1行出す。焼き直したあとの作り直しは、名指しを外して焼いた image の本体で行う。
  ```bash
  ANDON_ENTRY_BODY=<直した checkout>/package/host/bootstrap bin/bootstrap rebuild --from <直した checkout>
  ```
  新しい本体が作り直しで止まったとき、動いているコンテナは前の image のまま動いている。
- **落ちたら見る所**: `image/build.sh が無い` — `--from` が andon の checkout を指していないか、`image/build.sh` を持つ前のバージョンの checkout（`git pull` する）。焼きが落ちる — 出力の `docker build` のログ（checkout の変更が原因なら直して打ち直す）。`--from` の焼き直しはセルの image が変わるだけで、volume（ログイン・履歴）は残る。
- 手元で焼いた `andon:local-…` は増えていくので、要らなくなったら `docker image rm` で消す。ホストの `andon`（2）を合わせるなら、2 の取り出しの `ghcr.io/<owner>/andon:<バージョン>` を `andon:local-…` に置き換えて打つ。

### マージした直しを焼き直さずにセルへ当てる（`image/apply-main.sh`）

Andon を開発するセル（andon の checkout を持つセル）だけで使う口（[ADR-0027](adr/0027-apply-package-without-rebuild.md)）。`origin/main` に含まれる commit から、`package/`・`schema/` を `/opt/andon` に写し、`andon` と `kanban` を焼いて置く。焼き直しもセルの作り直しも要らず、動いているエージェントも止めない。セルの中で、andon の checkout から打つ。

```bash
cd /workspace/.ghq/github.com/<owner>/andon
image/apply-main.sh status          # イメージのバージョン・当てた commit・origin/main の先頭からの遅れ（image/ が変わっていれば警告も）
image/apply-main.sh apply           # origin/main の先頭を当てる（commit を渡せばそれ。origin/main に含まれるものだけ）
image/apply-main.sh revert          # イメージのバージョンへ戻す
```

- **何が起きるか（apply）**: `git fetch origin` → commit が `origin/main` に含まれるかを確かめる（含まれなければ断る）→ その commit に `image/apply-main.sh` があれば、それに替えて当てる（スクリプトと中身のバージョンを揃える）→ 一時の場所に commit の中身を取り出し（作業ツリーは読まない）、`go build` で `andon`・`kanban` を焼き、`/opt/andon` の形に組む（ここで落ちたら何も変えない）→ 最初の1回だけ、イメージの `/opt/andon` と `kanban` を `/opt/andon-image` に退避する → `/opt/andon` と `/usr/local/bin/kanban` を入れ替え、記録 `/opt/andon/applied.json`（当てた commit・日時・イメージの元の commit と、前に当てた commit と日時の並び `previous`。新しい順に 20 件まで。検証が、ある commit の当たっていた間を次に当てた時刻までと読む）と焼いたときの印 `/opt/andon/version.json` を置く（`andon version` が当てた commit と食い違いを読む） → dispatcher の見回りの合間を待って dispatcher の端末を片付け、ハーネスの受け口（`/opt/andon/bin/andon otel serve`）が動いていれば止めて、`andon boot` を打ち直す（dispatcher と受け口は boot が当てたパッケージで起動し直す。受け口が止まっている数秒の間に届いたトレースとログは欠ける。ADR-0060 決めたこと 4）。片付けた時刻を記録の `switched_at` に書き足す（この時刻までの dispatcher の記録は前のパッケージのコードが書く。dispatcher を止めずに残したときは書かない）。`/opt` と `/usr/local/bin` は root の持ち物なので、書くところは `sudo` で書く。
- **一覧と警告**: 当てたあとに、当てる前から動いている端末（dispatcher を除く live のもの）を一覧に出す。止めない。イメージの元の commit から当てる commit までに `image/` が変わっていたら、変わったファイルを並べて「焼き直しが要るかもしれない」と警告する（当てるのは続ける。`status` にも `origin/main` の先頭までの警告が出る）。
- **いつ効くか**: hooks と `andon`・`kanban` は当てた直後から全員に効く。テンプレート・managed settings・skill は、次に起動するエージェントから効く。動いているエージェントはそのまま（起動し直すかは Chief of Staff とオーナーが決める）。
- **revert**: 退避から `/opt/andon` と `kanban` を戻し、記録と退避を消して、同じく dispatcher を片付け、受け口を止めて `andon boot` を打ち直す。`andon`・`kanban` が壊れていても動く（cp・mv・rm だけで戻す）。当てていなければ何もしない。
- **古いバージョンへ戻す前に（revert でも GHCR のバージョンへ戻すときでも）**: 委譲に名指しの grant（`issues` のある行。[contract.md](contract.md) §11）があれば、オーナーが `project.json` からその行を消して commit する（`revoke` では行が残るので足りない）。名指しを知らないバージョンの `andon` と `kanban` は、その `project.json` を読めず、無委譲・書いてよい repo 無しに倒れる。`digest`（ダイジェストの送り先）も同じで、あれば先にキーごと消して commit する。
- **古いバージョンへ戻す前に、dispatcher の控えに残った通知を確かめる**: 戻す先のバージョンが知らない種類の通知を dispatcher の控え（`$XDG_STATE_HOME/andon/dispatcher/<slug>.json`。`XDG_STATE_HOME` が無ければ `~/.local/state` の下）が持ったまま下げると、戻した dispatcher は控えを書けず、通知が届かない。見る種類は、[CHANGELOG.md](../CHANGELOG.md) の、下げる元から戻す先の1つ上までの全部のバージョンの節の「戻すとき」にある。2 つ以上のバージョンを一度に下げるときは、それらの節の種類を全部確かめる（v0.0.15 から v0.0.13 へなら、v0.0.15 と v0.0.14 の両方の節）。v0.0.14 の節（v0.0.13 へ戻すとき）では、v0.0.14 で増えた通知 `answered`（オーナーがペインで答えた）がこれに当たる。先に mod とレイアウトを前のものに戻して mod `waiting` を消し（戻し方は §4 の「バージョンを上げるとき」）、ペインから新しい答えが入らないようにする。`andon waiting answer` も、下げ終わるまで打たない。2 分待って dispatcher に見回らせてから、セルの中で `grep -l '"kind": "answered"' "${XDG_STATE_HOME:-$HOME/.local/state}"/andon/dispatcher/*.json` を打ち、何も出ないことを確かめる。ファイル名が出たら、Chief of Staff に受け取らせ、そのターンが終わってから打ち直す。ほかの節の種類も、同じ順で確かめる。
- **消えるとき**: 当てた状態と退避はコンテナの書ける層にあるので、コンテナの再起動では残り、作り直し（`bin/bootstrap rebuild`）で消える。正はイメージのまま。
- **当てないもの**: イメージの備品（`image/` で決まる aqua の道具・Claude Code・bash の設定）と、ホストが取り出すもの（`compose.yaml`・`host/`。入口の本体 `host/bootstrap` も入る）。これらは焼き直しで変わる。マージ前の branch を試すのは、今のまま `ANDON_HOME` と `rebuild --from`。
- **落ちたら見る所**: `origin/main に含まれない` — マージ前の commit を渡した。`go build に失敗した` — その commit が焼けない（何も変えていない）。`ほかの apply-main.sh が動いている` — 同時に2つは走らない（`/opt/andon-image.lock`）。dispatcher の見回りが15分終わらないときは、入れ替えまで済ませて dispatcher を触らずに終わるので、見回りが終わってから `andon boot` を打つ（受け口はこの道でも止めて、当てたパッケージで起動し直す）。

### 言語の道具の volume（`mise`）

mise が入れた言語の道具（go・golangci-lint・node など）と shims は、セルの compose の volume `mise`（`~/.local/share/mise`）に置く（[ADR-0063](adr/0063-language-tools-on-volume.md)）。image は言語の道具のバージョンを持たない。バージョンの正は案件の repo の `mise.toml` で、Andon が担当・レビュアー・Chief Engineer の端末を起動する前と、gate の検査の前に、その worktree で `mise install` を打つ。

- **volume はキャッシュ**: 正しさは `mise.toml` が決める。volume を消しても、次に役の端末を起動するときに入れ直す時間がかかるだけである。この volume を持つバージョンへ上げた最初の作り直しでは volume が空なので、もう一度だけ入れ直しが起きる。Andon が自動で入れるので、手は要らない。オーナーの対話のシェルで道具が無いと言われたら、repo の中で `mise install` を打つ。
- **古いバージョンを消す**: 自動では消さない。go を 1 つ上げるごとに約 283MB、node を 1 つ上げるごとに約 230MB 増える。減らしたくなったら、セルの中で、どの `mise.toml` も名指していないバージョンを消す。先に `--dry-run` で消すものを見る。

  ```bash
  mise prune --dry-run    # 消すものだけを出す
  mise prune              # 消す（mise が覚えている設定のどれも名指していないバージョン）
  ```

- **丸ごと消す**: ホストで、セルを止めてから volume を消す。次に役の端末を起動するときに入れ直す。

  ```bash
  cd ~/src/home-cell
  bin/bootstrap down
  docker volume rm andon-<slug>_mise    # <slug> はセルの名前
  bin/bootstrap
  ```

- **volume `state` だけを消さない**: 入れかけの印（`~/.local/state/mise/incomplete-installs/`）は volume `state` にある。印だけが消えると、入れかけの道具を mise が入っていると見なし、引けないままになる。`state` を消すなら `mise` も消す。
- **落ちたら見る所**: 担当の検査が `command not found` で落ちる — 担当の worktree で `mise install` を打つ（起動の口は、入れられなくても警告を出して起動を続ける）。`mise prune` のあとに道具が引けない — その道具を名指す `mise.toml` のある所で `mise install` を打つ。

### 数日離れるとき

PC を点けたまま数日離れても、セルが回り続けるようにする手順（[ADR-0090](adr/0090-three-days-away.md) 決めたこと 5）。手元の PC（セルのコンテナを動かしているマシン）の設定は、オーナーが 1 回だけ行う。Andon は手元の PC に何も置かず、済んだかもセルの中からは見えない。

先に、セルが `restart: unless-stopped` を持つバージョンで動いているかを、手元の PC で確かめる。`unless-stopped` と出ればよい。`no` なら、Andon を上げて `bin/bootstrap rebuild` で作り直す。

```bash
cd ~/src/home-cell
docker inspect -f '{{.HostConfig.RestartPolicy.Name}}' "$(docker ps -q -f label=com.docker.compose.project=andon-home -f label=com.docker.compose.service=dev)"    # home は自分のセルの名前
```

**1. PC が起動したら Docker が動き出すようにする。** Docker が動き出せば、セルは自分で戻る。

- **Linux（systemd）**: Debian と Ubuntu では、入れたときから自動で起動する。`systemctl is-enabled docker` が `enabled` でなければ、`sudo systemctl enable docker.service containerd.service` を打つ（[Docker の文書](https://docs.docker.com/engine/install/linux-postinstall/)）。
- **WSL の中に Docker Engine を入れている**: Windows は起動しても WSL を起動せず、使われていない WSL は止める。systemd のサービスが動いていることは、WSL を起動したままにする理由にならない（[Microsoft の文書](https://learn.microsoft.com/windows/wsl/systemd)）。そこで、次の 3 つを設定する。
  1. WSL の中で Docker を自動で起動する。`/etc/wsl.conf` の `[boot]` に `systemd=true` があることを確かめ、上の Linux の行と同じに `systemctl is-enabled docker` を見る。
  2. WSL が自分で止まらないようにする。PowerShell で `wsl --update` を打って WSL を新しくし、Windows の `%UserProfile%\.wslconfig` に次を書く（[Microsoft の文書](https://learn.microsoft.com/windows/wsl/wsl-config)。`vmIdleTimeout` は Windows 11 でだけ効く）。同じ見出しがもうあれば、その下に行を足す。

     ```ini
     [general]
     instanceIdleTimeout=-1

     [wsl2]
     vmIdleTimeout=-1
     ```

  3. Windows の起動時に WSL を起動するタスクを登録する。自分の Windows の利用者で、管理者として開いた PowerShell で打つ。`<ディストリビューション>` は `wsl -l -v` に出る、Docker の入っているものの名前にする。

     ```powershell
     $action = New-ScheduledTaskAction -Execute "$env:SystemRoot\System32\wsl.exe" -Argument "-d <ディストリビューション> --exec /bin/true"
     $trigger = New-ScheduledTaskTrigger -AtStartup
     $principal = New-ScheduledTaskPrincipal -UserId "$env:USERDOMAIN\$env:USERNAME" -LogonType S4U
     $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
     Register-ScheduledTask -TaskName "Start WSL" -Action $action -Trigger $trigger -Principal $principal -Settings $settings
     ```

     `S4U` は、サインインしていなくても、パスワードを保存せずに自分の利用者で動かす指定である。WSL のディストリビューションは利用者ごとに入っているので、`SYSTEM` では動かない。タスクは WSL を起動するとすぐ終わり、そのあと WSL が止まらないのは 2 の設定による。
- **Docker Desktop を使っている**: Settings の General で「Start Docker Desktop when you sign in to your computer」を入れる（[Docker の文書](https://docs.docker.com/desktop/settings-and-maintenance/settings/)。既定は切れている）。動き出すのは Windows にサインインしたあとなので、サインインの画面で止まった PC ではセルは戻らない。
  Windows Update の再起動では、最後に使っていた利用者を Windows が自動でサインインさせて画面をロックする設定がある（[Microsoft の文書](https://learn.microsoft.com/windows-server/identity/ad-ds/manage/component-updates/winlogon-automatic-restart-sign-on--arso-)）。設定アプリのサインイン オプションで、更新のあとにサインイン情報を使う項目が入っているかを見る。

**2. PC が眠らないようにする。** 電源につないだままにする。

- **Windows（WSL も同じ）**: PowerShell で打つ。上の 2 行は、電源につないでいる間のスリープと休止状態を止める。下の 2 行はノート PC だけで打ち、蓋を閉じても何もしないようにする（[Microsoft の文書](https://learn.microsoft.com/windows-hardware/design/device-experiences/powercfg-command-line-options)）。

  ```powershell
  powercfg /change standby-timeout-ac 0
  powercfg /change hibernate-timeout-ac 0
  powercfg /setacvalueindex SCHEME_CURRENT SUB_BUTTONS LIDACTION 0
  powercfg /setactive SCHEME_CURRENT
  ```

- **Linux**: `sudo systemctl mask sleep.target suspend.target hibernate.target hybrid-sleep.target` を打つ。戻すときは `mask` を `unmask` にする。

**3. 設定を 1 回試す。** WSL では、`.wslconfig` は WSL が起動し直すまで効かない。PC を再起動すれば、設定が効き、試しも一緒に済む。セルは一度止まるので、急ぎの仕事が無いときに行う。

1. PC を再起動し、WSL も Docker も手で起動せずに 10 分待つ。WSL の中の Docker Engine なら、サインインもせずに待つ。
2. セルの中で `uptime -s` を打ち、PC を再起動した時刻と合うかを見る。Chief of Staff が返事をすれば、セルも役も戻っている。

- **落ちたら見る所**: WSL が起動していない — PowerShell の `Get-ScheduledTaskInfo -TaskName "Start WSL"` で、`LastRunTime` が起動の時刻か、`LastTaskResult` が 0 かを見る。0 でなければ、タスク スケジューラでこのタスクの「パスワードを保存しない」を外し、パスワードを入れて保存して試し直す。WSL は動いているが Docker が動いていない — WSL の中で `systemctl status docker`。Docker は動いているがセルが無い — `bin/bootstrap down` か `docker stop` で止めたセルは戻らないので、`bin/bootstrap` で起動する。

**4. 離れる前に見る。** セルの中の `projects/<slug>/` で打つか、Chief of Staff に同じことを聞く。

```bash
kanban ready --json | jq '[.[] | select(.who != "person")] | length'    # いま起動できる課題の数（オーナーの課題を除く）
andon waiting list                                                      # オーナー待ちの一覧
```

- 起動できる課題が少なければ、離れている間に進む仕事も少ない。進めてほしいことがあれば、離れる前に Chief of Staff に言う。
- オーナー待ちは「呼んでいるもの」から答える。答えると、後ろで待っている課題が動き出す。「置いてあるもの」は、答えなくても動いている課題を止めない。
- `bin/bootstrap down` と `docker stop` は打たずに離れる。

**5. 離れた先で読む。** ダイジェストを Slack へ送る設定（[§8](#8-プロジェクト-andon-の-kanban-を作る)）が済んでいることが前提である。

- 朝のダイジェストがいつもの時刻に届かなければ、セルは止まっていると読む。セルの外に見張りは無いので、止まったことを知らせる通知は来ない。
- 届いた 1 枚の「気になること」の節に、「セルか dispatcher が止まっていた」の行があれば、セルか、セルの中の dispatcher が一度止まって、今は戻っている。どちらだったかは行からは分からない。行には始まりと終わりの時刻と長さが出る。15 分以内の止まりは出ない。
- PC の電源が切れたままか、サインインを待っていれば、離れた先からは戻せない。帰ってから PC を起動するか、サインインする。

## 4. ホストの道具を置く（`host-install`）

```bash
bin/bootstrap host-install
```

`andon-up`（PC を起動したあとに全セルを起動する）を `~/.local/bin` に、herdr の設定を `~/.config/herdr/`、ssh config を `~/.ssh/config.d/andon-home.conf` に、cloud-init の雛形を `.andon/` に、Herdr App の mod とレイアウト `andon` を App の設定フォルダに（下の「Herdr App の mod とレイアウト」）置く。`STREAMDECK_PLUGINS` を指定したときは、Stream Deck の plugin もそこに置く（下の「Stream Deck に行燈のキーを置く」）。部品はセルの image から取り出す（動いているセルの `/opt/andon` からは取らない）。最後に、App のレイアウトを `andon` に切り替える1手を案内する。

今ある部品は、置いたときの写しと比べて扱う（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 2〜7）。

- 前に `host-install` が置いたまま（写しと同じ）の部品は、新しい中身に入れ替える。前のものは手元の状態の置き場の退避先へ移し、`host-install` は消さない。
- 手が入った部品（写しと違う）と、写しが無く雛形と違う部品（この決まりより前に置いた部品）は残す。`bin/bootstrap host-install --replace` と打つと、それらも退避して入れ替える。
- 別のセルが置いた部品は、打ったセルの package の commit の時刻が、置いたときの控えより新しいときだけ入れ替える（古いバージョンのセルが、新しいバージョンのセルの置いた部品を戻さない）。同じセルが置いた部品は、新しい古いによらず入れ替える。`--replace` はこの決まりも越える。
- 置いたときの控えが無いか読めない部品は、誰が置いたか分からないので残す。`--replace` で入れ替えられる。
- 同じ手元で `host-install` を 2 本同時に打つと、2 本目は 1 本目が終わるのを待つ（手元の状態の置き場の `lock` フォルダ）。落ちた回の鍵は、1 本だけが外して進む。待ちきれなければ部品を置く前に止まり、鍵の消し方を出す。
- 入れ替えの途中で落ちた回は、置き先の隣に作業のフォルダ（`.andon-host.` で始まる名前）を残す。次の回は、置き先が無ければ入れ替える前のものを戻し、在れば入れ替える前のものを退避先へ移してから、いつもどおり比べる。
- `herdr-app` を打てるマシンでは、入れ替えた mod ごとに `herdr-app check` を打ち、落ちた mod は入れ替える前のものに戻す。打てないマシンでは、確かめる mod を並べて案内する。
- `keys.json`・`settings.json` は触らない。

置き場（`HERDR_APP_HOME`・`STREAMDECK_PLUGINS`）は、環境変数で渡すとセルごとに覚え、次からは渡さなくてもその置き場を使う。セルの `.env` と `.andon/` は、どこへ置くかの判断に読まない。

- **通ったら見えるもの**: 使う置き場の行（`App の置き場: <置き場>（環境変数 HERDR_APP_HOME｜控え <ファイル>｜既定）`）。部品ごとに `+ <path>`（新しく置いた）・`= <path>`（同じ）・`~ <path>（入れ替えた）`・`! <path> は…（残した。…）`。退避したときは `退避先: <フォルダ>` の 1 行。終わりに `置いた N、入れ替えた M、同じ S、残した K、戻した R` の 1 行。`~/.ssh/config` に `Include config.d/*` が無ければ、足す1行を案内する。
- **落ちたら見る所**: `.env の SSH_PORT・PORTLESS_PORT は数字だけ`。`andon-up` が見つからない — `~/.local/bin` が PATH にあるか。WSL で `HERDR_APP_HOME` が未指定で控えも無ければ、ほかのホストの道具も置く前に止まる。下の手順で App の設定フォルダを指定して打ち直す（一度渡せば覚える）。`STREAMDECK_PLUGINS は絶対パスで指定する` — Windows のパスは `wslpath` に通す。`! <path> は動かせない（Stream Deck を終えてから打ち直す）` — Stream Deck のアプリが plugin のファイルを掴んでいる。

### 手元の状態の置き場と、結果の写し

`host-install` は、手元のマシンの `${XDG_STATE_HOME:-~/.local/state}/andon/host/` に次を持つ。どれもオーナーの手元のもので、セルの repo には置かない。

| パス | 中身 |
|---|---|
| `parts/<置き先の絶対パス>/copy` | 置いたときの写し（ファイルかフォルダ）。今あるものがこれと同じなら「置いたまま」と読む |
| `parts/<置き先の絶対パス>/placed` | 置いたセル（`cell=<セルの repo の根>`）・package の commit（`commit=`）・その時刻（`time=`。UNIX 時刻の秒。image を焼くとき `/opt/andon/version.json` の `commit_time` に入る） |
| `cells/<セルの repo の根>/places` | 覚えた置き場。1 行に `HERDR_APP_HOME=<パス>` か `STREAMDECK_PLUGINS=<パス>` を 1 つ。手で直してよい |
| `backup/<打った時刻>.<6 字>/<置き先の絶対パス>` | 入れ替える前のもの。`host-install` は消さない |

打つたびに、結果の写しをセルの repo の `.andon/host-install.txt` に書き換える。セルの中の役（Chief of Staff・トリアージの担当）が、部品が置き直されたかをオーナーに聞かずに確かめるためのもので、`host-install` はこのファイルを読まない。形は次のとおり。

```text
# bin/bootstrap host-install の結果（…）
時刻: 2026-12-08T13:00:00Z
package の commit: <image の /opt/andon/version.json の commit。無ければ「分からない」>
rebuild から: いいえ
数: 置いた 0、入れ替えた 10、同じ 2、残した 1、戻した 0
入れ替えた /home/<user>/.config/herdr-app/mods/inbox
残した /home/<user>/.config/herdr/config.toml（置いてから手が入っている（…））
```

部品の行は `<結果> <置き先>` で、結果は「置いた」「同じ」「入れ替えた」「残した」「戻した」のどれか。残した・戻した行は、括弧に理由を持つ。

### 前に作ったセルの入口を置き換える

入口を分ける前のバージョン（v0.0.15 まで）で作ったセルの `bin/bootstrap` は、`andon cell init` のときに写したきりの入口で、Andon を上げても変わらない（[ADR-0048](adr/0048-thin-cell-entry.md)）。分けたバージョン以上に上げると、古い入口の `rebuild` は image を焼いたあと、`docker compose` を打つところで止まる。動いているコンテナは前の image のまま動き続ける。止まったとき、案内の行の最後の「: 」のあとに、入口を置き換える 1 行が image の名前入りで出る。セルの repo で、その 1 行を1回打ってから、打った command を打ち直す。

```bash
docker run --rm andon-<slug>:local andon cell init --print bin/bootstrap > bin/bootstrap.new \
  && install -m 755 bin/bootstrap.new bin/bootstrap && rm bin/bootstrap.new
bin/bootstrap rebuild         # FROM はもう上がっている（rebuild --from で上げたセルも、この rebuild でよい）
bin/bootstrap host-install    # 入口を置き換えてから打つ
```

- **置き換える前に**: 入口に手を入れていたら、置き換えでその行が消える。先に `git diff bin/bootstrap` で見る。セルごとの違いは、今までどおり `.env`・`compose.override.yaml`・`local/` に書く。置き換えた `bin/bootstrap` はセルの repo に commit する。
- **古い入口の `host-install` は止まらない**: `docker compose` を打たないので、入口を置き換えずに打つと、古い入口が知っている置き先だけが黙って置かれる（Stream Deck の plugin・mod `waiting` が置かれない）。入口を置き換えてから打つ。
- **順を逆にしてもよい**: `FROM` がレジストリのバージョンのセルは、上げた先の `FROM` の image を `docker run` に渡して、入口を先に置き換えてもよい。そのあとの `bin/bootstrap rebuild` は、image を焼き直してから本体を取り出して進む。`rebuild --from` で上げるセルは、古い入口で `rebuild --from` を先に打つ（`andon-<slug>:local` が新しい image になる）。
- 置き換えはセルごとに1回で、そのあとの入口の変更は本体に入るので、手は要らない。古い入口の `up`・`down`・`status`・`logs`・`sh`・`herdr` も、置き換えるまで同じ案内で止まる。`andon-up` は、そのセルを失敗として出す。

### バージョンを上げるとき: 部品は rebuild で入れ替わる

前にこのセルで `host-install` を打っていれば、バージョンを上げる `bin/bootstrap rebuild`（`rebuild --from` も）が、作り直したあとに続けて `host-install` を打つ。手元の部品は、上の決まりのとおり入れ替わる（[ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 2〜8）。部品のために打つ手は無い。打ったかは、手元の状態の置き場にそのセルの置き場の控え（下の「置き場の控え」）が在るかで見る。控えを書くのは v0.0.18 からの `host-install` なので、打ったことの無いセルと、v0.0.17 までにしか打っていないセルでは続けて打たない。そのセルでは、上げたあとに 1 回だけオーナーが `bin/bootstrap host-install --replace` を打つ（v0.0.17 までに置いた部品には写しが無く、ふつうに打つと残るため）。次からは `rebuild` が続けて打つ。

- **通ったら見えるもの**: `rebuild` の終わりに `[andon-<slug>] 前にこのセルで host-install を打ったので、手元の部品も置き直す（控え <ファイル>）` の行と、上の「通ったら見えるもの」の行が続く。結果の写し `.andon/host-install.txt` には `rebuild から: はい` が入る。
- **落ちたら見る所**: `! [andon-<slug>] 作り直しは済んだが、手元の部品を置き直せなかった` — 作り直しは済んでいる。その上の `✗` の行の理由を直してから `bin/bootstrap host-install` を打つ。

**残った部品の読み方**: 部品を残した行は `! <置き先> は<理由>` の形で、理由の後ろの括弧は助言である（`!` の行には、入れ替えたあとに退避や写しで失敗した行もあり、それは行の文のとおりに読む）。理由で次のように読む。

| 理由 | 何が起きたか | すること |
|---|---|---|
| `置いてから手が入っている` | 置いたときの写しと違う。オーナーが手を入れた。mod では、`herdr-app check` が mod のフォルダの直下に書き足すファイル（`gpui-kit.d.ts`・`jsconfig.json`）は手と数えない | 残したいならそのまま。新しいものにするなら `--replace`（下） |
| `置いたときの写しが無く、雛形と違う` | 写しを持つ前（v0.0.17 まで）に置いた部品で、古いだけか手が入ったかを見分けられない | 写しを持つバージョンへ上げたあとに 1 回だけ `--replace` を打つ |
| `置いたときの控え（…）が無いか読めない` | 誰が置いたか分からない | `--replace` |
| `新しいバージョンのセル（…）が置いたものなので触らない` | 別のセルが、この package より新しい package で置いた | 何もしない。新しいセルの部品を古い package で戻さない。このセルで mod が `reinstall the host parts` を出すなら、このセルのほうが古いので、このセルを上げて `rebuild` を打つ |
| `動かせない（Stream Deck を終えてから打ち直す）` | Stream Deck のアプリが plugin のファイルを掴んでいる | Stream Deck を終えて `bin/bootstrap host-install` を打ち、起動し直す |
| `動かせない（使っているアプリを終えてから打ち直す）` | App などが部品のファイルを掴んでいる（Windows の App の mod など） | そのアプリを終えて `bin/bootstrap host-install` を打ち、起動し直す |
| `herdr-app check で落ちたので、入れ替える前のものに戻した` | 新しい mod を App が読めなかった | 理由の行を Chief of Staff に伝える |

**`--replace` で入れ替える**: 手が入った部品と、写しの無い部品も入れ替えるときは、App のあるマシンのセルの repo で次を打つ。`--replace` は部品を選べず、全部の部品（`andon-up`・herdr の設定・ssh config・cloud-init の雛形・mod・レイアウト・plugin）に効く。別のセルが新しい package で置いた部品も、このセルの package で入れ替わるので、同じマシンに新しいバージョンのセルがあれば、そのセルで打つ。Stream Deck の plugin を置いているなら、先に Stream Deck を終え、打ったあとに起動し直す。

```bash
bin/bootstrap host-install --replace   # 部品ごとに ~（入れ替えた）・=（同じ）・+（置いた）が出る。入れ替えた部品があれば退避先の 1 行も出る
```

- 入れ替える前のものは、手元の状態の置き場の退避先 `${XDG_STATE_HOME:-~/.local/state}/andon/host/backup/<打った時刻>.<6 字>/<置き先の絶対パス>` へ移る。出力の `退避先:` の行がそのフォルダで、`host-install` は消さない。
- 手で足した設定があれば、退避先の同じ置き先のパスから、入れ替えたあとのファイルへ写し直す。写し直した部品は写しと違うので、次からは「手が入った」として残る。
- 済んだかは、セルの中から `.andon/host-install.txt` の `時刻:` の行と `入れ替えた` の行で確かめる。退避先は結果の写しに入らないので、出力が流れたら `backup/` の下の、打った時刻の名前のフォルダを探す。
- `keys.json`・`settings.json` は触らない。

**戻し方**: セルを前のバージョンへ戻すときは、前のバージョンで `bin/bootstrap rebuild` を打つ。同じセルが置いた部品は、package の新しい古いによらず前のものへ入れ替わる。同じマシンの別のセルが新しい package で置いた部品は、新しいまま残る。入れ替えの形を持たない v0.0.17 までへ戻すと、`rebuild` は `host-install` を打たず、部品は新しいまま残る。部品を 1 つだけ入れ替える前に戻すときは、今のものを置き場の外へ移してから、退避先の同じパスのものを置き先へ戻す（App の `mods/` の中と plugin の置き場の中には、退避したものを置かない）。

```bash
bak=<出力の「退避先:」の行のフォルダ>
to=<置き先の絶対パス>          # 例 "$HOME/.config/herdr-app/mods/inbox"
mv "$to" "${TMPDIR:-/tmp}/andon-part.$(date +%Y%m%d%H%M%S)" && [ ! -e "$to" ] && mv "$bak$to" "$to"   # 間に別のセルが置き直していれば止まる
```

戻した部品は写しと違うので、次の `rebuild` と `host-install` は残す。新しいものへ戻すときは `--replace` を打つ。

**置き場の控え**: `HERDR_APP_HOME`・`STREAMDECK_PLUGINS` を一度渡すと、セルごとに `${XDG_STATE_HOME:-~/.local/state}/andon/host/cells/<セルの repo の根>/places` に覚える（`XDG_STATE_HOME` が絶対パスでなければ `~/.local/state`）。この控えは、`rebuild` が `host-install` を続けて打つかの印でもある。控えを消すか、セルの repo を別のフォルダへ動かすか、`XDG_STATE_HOME` を打ったときと変えると、`rebuild` は黙って打たないので、`bin/bootstrap host-install` を打ち直す。`rebuild` が続けて打つ `host-install` は、この控えの置き場を使う。置き場を変えたら、環境変数を渡して `host-install` を打つか、控えの行を手で直す。

置かれる部品と置き場は次のとおり。

| 置かれるもの | 置き場 |
|---|---|
| `andon-up` | `~/.local/bin/andon-up` |
| herdr の設定 | `~/.config/herdr/config.toml` |
| ssh config | `~/.ssh/config.d/<project>.conf`（`andon-home.conf`） |
| cloud-init の雛形 | セルの repo の `.andon/cloud-init.yaml` |
| App の mod 6つ（`andon`・`inbox`・`kanban-board`・`context-header`・`files-plus`・`waiting`。ディレクトリ） | App の設定フォルダの `mods/<名前>` |
| App のレイアウト | App の設定フォルダの `layouts/andon.json`・`andon.svg` |
| Stream Deck の plugin（`STREAMDECK_PLUGINS` を指定したとき。ディレクトリ） | Stream Deck の plugin の置き場の `andon.lamp.sdPlugin` |

バージョンを上げるときにすることを探すには、前のバージョンとの差分で `image/`・`package/compose.yaml`・`init/bin/bootstrap`・`package/host/`・`schema/` の `$id` を見る。`package/compose.yaml` の環境変数の既定（`CELL_TZ` など）は、依頼書の点検項目に無くても上げるときの手作業に効く。

- **オーナーが打つコマンドの名前を変えたバージョンへ上げるとき**は、セルの `bin/bootstrap rebuild` を打つ。mod の `inbox`・`kanban-board`・`waiting` も続けて入れ替わる。新しい mod は `andon waiting list --json` を打ち、古い mod は名前を変える前の `andon waiting --json` を打つ。部品とセルの andon のバージョンが合わないと、`waiting` と `inbox` はバージョンが違うので部品を入れ直すよう英語の1行で出す（`reinstall the host parts`）（`kanban-board` は印を出さないだけで、何も出さない）。その 1 行が出たら、`rebuild` の出力の mod の行が `!` で残っていないかを見て、残っていれば上の表のとおりにする。セルを上げずに部品だけ新しくなったとき（同じマシンの新しいバージョンのセルが置いたとき）も同じ 1 行が出るので、そのときはこのセルを上げて `rebuild` を打つ。

### 手元の端末から SSH で入る

`host-install` が置いた ssh config（`~/.ssh/config.d/andon-home.conf`）の `Host andon-home` で、手元の端末からセルの中へ入る。sshd は**公開鍵が置いてあるときだけ**起動する。鍵はオーナーの手元にある既存のものを使う（作り方はここでは扱わない）。

```bash
cd ~/src/home-cell
git check-ignore .ssh/authorized_keys     # .ssh/ が .gitignore 済みか（パスが出ればよい）
mkdir -p .ssh && chmod 700 .ssh
cat ~/.ssh/<公開鍵のファイル>.pub >> .ssh/authorized_keys     # <公開鍵のファイル> は自分の .pub（例 id_ed25519.pub）
chmod 600 .ssh/authorized_keys
bin/bootstrap down && bin/bootstrap up    # 起動し直す（動いているときの up は何もしない）
bin/bootstrap logs                        # 確かめたら Ctrl-C
ssh andon-home
```

- セルの repo はコンテナの `/workspace` に載っているので、ホストで置いた `.ssh/authorized_keys` を boot が読み、セルの中の `~/.ssh/authorized_keys` に写す。ホスト鍵は volume に残るので、作り直しても変わらない。
- `git check-ignore` が何も出さなければ、`.ssh/` が `.gitignore` に無い。公開鍵を commit しないよう、先に `.gitignore` に `.ssh/` を足す。
- **通ったら見えるもの**: ログに `sshd を起動した（コンテナの 22 番。ホスト側の番号は .env の SSH_PORT）`。`ssh andon-home` でセルの中のシェルに入り、`hostname` が slug（`home`）。ssh config の `LocalForward` で、手元のブラウザから portless の名前（`http://<app>.home.localhost:<PORTLESS_PORT>`）も引ける。
- **落ちたら見る所**:
  - ログに `ssh は無効（使うなら .ssh/authorized_keys に公開鍵を置いて再起動）` — `.ssh/authorized_keys` が無い。置く場所はセルの repo の直下（`~/src/home-cell/.ssh/`）。置いたあと、`down` → `up` で起動し直す。
  - ログに `ssh は無効（.ssh/authorized_keys があるが読めない: …）` — 鍵はあるが、セルの `andon`（uid 1000）から読めない。`ls -ln .ssh .ssh/authorized_keys` でファイルのオーナーが 1000 か見る（`sudo` で作ると root の持ち物になる）。違えば `sudo chown -R 1000:1000 .ssh` で直し、`down` → `up`。
  - `Connection refused`・`Connection timed out` — `.env` の `SSH_PORT` と、ssh config の `Port` が同じか（`.env` を変えたあと `bin/bootstrap host-install` を打ち直すと、置いたままの `~/.ssh/config.d/andon-home.conf` は入れ替わる。手を入れていて残ったら `--replace`。§4 の「バージョンを上げるとき」）。ほかのセルや別のものと `SSH_PORT` が重なると、compose の起動がポート使用中で落ちる（3 の落ちたら見る所）。
  - `Permission denied (publickey)` — `authorized_keys` に入っている公開鍵が、手元でつかわれる鍵と対か。`ssh -v andon-home` で提示された鍵を見る。置いたあとで起動し直していないときも同じ（boot が起動時に写す）。
  - `ssh: Could not resolve hostname andon-home` — `~/.ssh/config` の先頭に `Include config.d/*` の1行が無い。`host-install` の出力が案内する1行を足す。
  - `REMOTE HOST IDENTIFICATION HAS CHANGED`（同じ `SSH_PORT` で別のセルに入ったとき。ProxyJump 先の別マシンが同じ番号で待っていて、その記録と `[127.0.0.1]:<SSH_PORT>` がぶつかるときも出る）— **消す前に、記録の指紋とセルのホスト鍵の指紋を照らす**。
    ```bash
    ssh-keygen -F "[127.0.0.1]:<SSH_PORT>" -f ~/.ssh/known_hosts -l     # 手元に記録されている指紋
    bin/bootstrap sh        # セルの中のシェル（セルの repo で）。入ったら次の1行、終わったら exit
    ssh-keygen -lf ~/.ssh/ssh_host_ed25519_key.pub     # セルのホスト鍵の指紋
    ```
    セルのホスト鍵は boot が volume に置く（セルの中の `~/.ssh/ssh_host_ed25519_key.pub`。作り直しても変わらない）。**指紋（`SHA256:…`）が同じ**なら、記録は正しいので消さない（別の原因を探す）。**違う**なら、記録は別のマシンのもの。その行だけ `ssh-keygen -R "[127.0.0.1]:<SSH_PORT>"` で消して入り直す。ProxyJump 先の記録を残したいなら、`SSH_PORT` を変える（3）ほうが安全。

### WSL＋Windows の App から入る

WSL にセルがあり、Herdr App が Windows 側で動くとき、`host-install` が置くのは **WSL 側**の `~/.ssh/config.d/andon-home.conf` だけ（Windows 側の ssh config と鍵には触らない。`host-install` はこのために変えない）。App の Add Machine が使う Windows 側の ssh config は、オーナーが書く。セルの sshd は WSL の `127.0.0.1:<SSH_PORT>` で待っていて、WSL の localhost 転送（既定で有効）で Windows の `127.0.0.1:<SSH_PORT>` からも届く。

Windows の `C:\Users\<user>\.ssh\config` に足す（`<…>` は自分の値。番号は `.env` の `SSH_PORT`）:

```
Host andon-home
  HostName 127.0.0.1
  Port <SSH_PORT>
  User andon
  IdentityFile C:\Users\<user>\.ssh\<秘密鍵のファイル>
```

`IdentityFile` の鍵の公開鍵（`<秘密鍵のファイル>.pub`）が、セルの repo の `.ssh/authorized_keys` に入っていること（上の「手元の端末から SSH で入る」。WSL の鍵とは別の鍵なら、その公開鍵も足して `bin/bootstrap down && bin/bootstrap up`）。そのうえで App の Add Machine に `andon-home` を指定する。

```powershell
ssh andon-home hostname      # Windows の PowerShell から。App が使うのと同じ設定で届くか
```

- **通ったら見えるもの**: `hostname` が slug（`home`）を返す。App の Add Machine で `andon-home` が繋がり、セルの Space が出る。
- **落ちたら見る所**: `Connection refused` — WSL 側で `ssh andon-home` が通るかを先に見る（通らなければ上の「手元の端末から SSH で入る」）。WSL で通り Windows で通らないなら、localhost 転送が切れている（`%USERPROFILE%\.wslconfig` の `[wsl2]` の `localhostForwarding=false`）か、Windows 側のほかのものが同じ番号を取っている（`netstat -ano | findstr :<SSH_PORT>`）。`Permission denied (publickey)` — Windows 側の `IdentityFile` の公開鍵が `authorized_keys` に無い。`ssh -v andon-home` で提示された鍵を見る。`Bad owner or permissions` — Windows の秘密鍵の ACL。自分だけが読める形にする。

### Herdr App からセルへつなぐ（Add Machine）

App の Add Machine でセル（`Host andon-home`）を足すと、App は SSH 越しに herdr-core をセルの `~/.local/bin/herdr-core` に置き（Copy HC）、`herdr-core serve` を起動する。以後の Update HC もこのファイルを差し替える。**セルの herdr-core のバージョンは App が決める**。

- SSH のセッションには image の環境（`PATH`・`AQUA_*`・`GHQ_ROOT`・`LANG`・`CLAUDE_CONFIG_DIR` など）が渡る（image の `/etc/ssh/sshd_config.d/andon.conf` の `SetEnv`）。App の serve から起動する端末にも `claude`・`hc`・`gh` が見える。
- `~/.local/bin/herdr-core` が実ファイル（App が置いたもの）なら、boot は**触らない**。boot と dispatcher の見回りは、その中身を作り直しで消えない置き場 `~/.local/state/andon/herdr-core/herdr-core` へ写す（`~/.local/state` は volume）。写すのは `--version` が通るものだけで、大きさも更新の時刻も同じなら写し直さない。写せなければ理由をログに 1 行出し、見回りは止めない。
- boot は `~/.local/bin/herdr-core` が無いか symlink のとき（作り直したあと）、写しと image の種（aqua の herdr-core）の `--version` を比べる。写しのほうが新しいときだけ写しへ繋ぎ、同じか古いか、写しが無いか読めないときは種へ繋ぐ。写しは消さない。boot のログには、どちらへ繋いだかと 2 つのバージョンが 1 行出る（`herdr-core: 写し 0.1.23 が種 0.1.17 より新しいので写しへ繋ぐ` など）。
- 写すのは dispatcher の見回りの頭（5 秒から 1 分ごと）と boot なので、Update HC の直後に作り直すと、まだ写していないことがある。Update HC のあとにセルを作り直すときは、先にセルの中で `cmp ~/.local/bin/herdr-core ~/.local/state/andon/herdr-core/herdr-core` を打ち、何も出さずに終了コード 0 で終わるのを確かめてから作り直す。違う・写しが無いと出たら、1 分おいて打ち直す。それでも同じなら dispatcher のログの `herdr-core を写せない` の行を見る（`andon boot` を打っても写す）。`~/.local/bin/hc` は herdr-core への相対 symlink。`~/.local/bin` は PATH で aqua より先なので、boot が dispatcher を起動する `hc` も、それが起動する core も、App の serve と同じ herdr-core になる。
- `~/.local/bin` はコンテナ層で、作り直すと App が置いた herdr-core は消える。それでも、写しが種より新しければ、boot が写しへ繋ぐので App のバージョンが保たれる。image を上げて種のほうが新しくなれば種が使われる（ADR-0082 決めたこと 14〜16）。App が種より古いバージョンを知らせるときは、App で Update HC を打ち直し、セルの中で `hc server restart`（core を新しいバージョンで起動し直す。端末は生きたまま）。`hc --version` と `hc server status` の `version` が App のバージョンと同じなら揃っている。
- **App の serve を起動し直す必要があるとき**（App にセルが出ない・serve が古いバージョンのまま・SSH の環境を変えたあと）: App でその machine を切って繋ぎ直す（serve は繋ぐときに起動する）。それでも出なければ `bin/bootstrap down` → `up` でセルごと起動し直し、上の Update HC から。
- **落ちたら見る所**: 端末が `env: 'claude': No such file or directory` で落ちる・SSH のシェルで `hc`・`gh` が打てない — image が古い（SSH に環境が渡らないバージョン）。`ssh andon-home 'echo $PATH'` の先頭が `/opt/andon-home/.local/bin` か。バージョンが割れている（`hc --version` と `hc server status` の `version` が違う）— `readlink ~/.local/bin/herdr-core ~/.local/bin/hc` を見てから `hc server restart`。作り直したあと App のバージョンに戻らない — boot のログの `herdr-core: 写し` の行と、`~/.local/state/andon/herdr-core/herdr-core --version` を見る。写しが無ければ、作り直す前に dispatcher の見回りが写していない（dispatcher のログの `herdr-core を写せない` の行）。

### Herdr App の mod とレイアウト

同じ `host-install` が App の設定フォルダに、Andon の mod 6つ（`mods/` の下）とレイアウト `andon`（`layouts/andon.json`・`andon.svg`）を置く。置き場は App と同じく `HERDR_APP_HOME`、未指定なら `XDG_CONFIG_HOME/herdr-app`、それも未指定なら `~/.config/herdr-app` の順で選ぶ。App が起動時に使う環境変数と揃えて実行する。今ある mod とレイアウトは、§4 の決まりのとおり、置いたままなら入れ替え、手が入っていれば残す。前に herdr-flightdeck の `inbox` などを入れていれば、写しが無く雛形と違うので残る。Andon の mod にするなら `--replace` を打つ。

| mod | 何をする | 中身 |
|---|---|---|
| `andon` | Space・tab に名前を付ける（下の段）。もう1つの copy（props `brand`）が左の列の一番上に行燈と「Andon」を描き、窓の色で灯りの状態（消灯・琥珀・赤。決めるのは `inbox`）を出す（ADR-0023・ADR-0043） | `package/host/andon/README.md` |
| `inbox` | 止まってオーナーを待つ端末（Needs you）と、プロジェクトの役（Chief of Staff・Chief Engineer）への入口（Projects）の2つの節。担当は止まったときだけ出る。Needs you の上に、オーナーを呼んでいるオーナー待ち（マージの依頼・判断・手作業）があるプロジェクトごとに件数の1行を出す（セルで `andon waiting list --json --project <slug>` を呼んで読み、行の `call` で数える。数える式は持たない）。灯りの状態（消灯・琥珀・赤）を決める1か所で、その値と内訳を `inbox.lamp`（バージョン 2）に置く（Stream Deck のキーもこれを読む。ADR-0045）。琥珀は止まった端末か、呼んでいるオーナー待ち、赤は失敗した端末。置いてあるオーナー待ち（`call` が偽）は灯さず、数だけを `inbox.lamp` の `later` に置く。`call` の無い前のセルでは、今までどおりマージの依頼と判断で灯す。役の返事は灯さず、Projects の行の未読の印にする。オーナー待ちを読めないプロジェクトでは、今までどおり返事を Reply として灯す。読むだけでラベルを書かない（ADR-0015・ADR-0023・ADR-0043・ADR-0062） | `package/host/inbox/README.md` |
| `kanban-board` | kanban `projects/<slug>/kanban/` を読むだけのボード（Board・List・課題の連なりの Flow。`ctrl-shift-y`）。Flow は呼んでいるオーナー待ちの課題に琥珀の印を、置いてあるだけの課題に灰色の「Later」の印を付ける（ADR-0062） | `package/host/kanban-board/README.md` |
| `context-header` | pane の見出し（名前・状態・Andon のプロジェクト・blocked の問い） | `package/host/context-header/README.md` |
| `files-plus` | App の Files に画像・Mermaid・Markdown・HTML の表示を足したもの | `package/host/files-plus/README.md` |
| `waiting` | 右のパネルの 3 つ目の画面。フォーカスした pane のプロジェクトで `andon waiting list --json` を呼び、並行の枠とオーナー待ち（マージの依頼・判断・手作業）を出力の並びのまま描く。置いてある行（`call` が偽）は「Later」の見出しの下に分けて出し、開くと置いた理由と日付が読め、同じに答えられる（ADR-0062）。行を開くと問いと選択肢が読め、マージの依頼は PR を開ける。判断の問い（`answerable: true`）は、選択肢を選んで確かめのボタンを押すと `andon waiting answer` で答えられる。数える式も書く式も持たず、書くのはその command だけ。inbox の見出しのボタンで開く（ADR-0042） | `package/host/waiting/README.md` |

由来は前身の herdr-flightdeck（private）の `herdr-app/`（commit `afc57ac`。`work-board` を `kanban-board` に改名）。ライセンスは各 README の Origin・Licence の節（files-plus は Herdr の `files` mod の改変で Apache-2.0、andon の `brand.js` は Herdr の `workspace-chrome` の brand の改変で Apache-2.0、同梱の Pele は MIT、inbox の Lucide のアイコンは ISC、kanban-board の js-yaml は MIT）。

**WSL で実行し、App は Windows 側で動く場合**は、Windows の App の設定フォルダを WSL から見たパスで `HERDR_APP_HOME` に指定する。WSL では未指定だと書き込み前に止まり、案内を出す。Windows の既定値は `%USERPROFILE%\.config\herdr-app`。App 側で `HERDR_APP_HOME` や `XDG_CONFIG_HOME` を指定しているなら、その設定に合う実際のフォルダを選ぶ。

```bash
# <user> は Windows の利用者名に置き換える。App の置き場を変えていればそのパスを渡す。
HERDR_APP_HOME="$(wslpath 'C:\Users\<user>\.config\herdr-app')" bin/bootstrap host-install
```

WSL 内で Linux 版 App を動かしている場合も、その App の設定フォルダを `HERDR_APP_HOME` で明示する。Windows のプロファイルや App の環境をインストーラーが推測することはない。

**オーナーが App でやる1手**: レイアウトを `andon` に切り替える。App のあるマシンで次を打つ（Windows の App は Windows 側で。command palette でレイアウトに `andon` を選んでもよい）。`host-install` は App のレイアウトを切り替えない。

```bash
herdr-app do layout.switch --name andon
```

レイアウト `andon` は App の標準の `main` の agents の欄を `inbox` にし、左の列の一番上（brand）を `andon` mod の行燈（props `{ "brand": true }`）、pane の見出しを `context-header`、Files を `files-plus` にしたもの。App 0.1.19 の新しい見た目に合わせ、右の列の下に status の行（`workspace-status`）を持たない。フッター（Settings・Add machine）と Spaces は App 同梱の mod のまま。テーマ（色）はレイアウトが持たず、オーナーが選んだものが効く。名前付けの block（`{ "id": "andon-names", "type": "block", "size": { "px": 1 }, "content": { "mod": "andon" } }`）を左の列に最初から持つので、レイアウトを複製して block を足す手は要らない。自分のレイアウトを使い続けるなら、その常に表示する row または column の `children` にこの block を1つ加える（他の block は残す）。

キーはオーナーのもの（`keys.json`・`settings.json` は `host-install` が触らない）。使うなら各 mod の README の Keys の断片（`inbox` の `ctrl-shift-j`・`ctrl-shift-h`、`kanban-board` の `ctrl-shift-y`。同じ断片が各 mod の `keys.json`）を自分の `keys.json` に足す。前の inbox の `ctrl-shift-d`（`inbox.settle`）・`ctrl-shift-u`（`mod.open:inbox`）は無くなったので、足してあれば自分の `keys.json` から消す（残しても unknown command になるだけ）。

**新しいバージョンに置き直す**（mod かレイアウトが変わったバージョンのあと）: 前にこのセルで `host-install` を打っていれば、セルの `bin/bootstrap rebuild` が続けて置き直すので、手は要らない。`herdr-app` を打てるマシンでは、入れ替えた mod ごとに `herdr-app check` も打つ。打てないマシン（WSL から Windows の App へ置くときなど）では、確かめる mod が並んで出るので、App のあるマシンで打つ。

```bash
app=<出力の「App の置き場:」の行のパス>   # 覚えた置き場を使うので、環境変数からは求めない
for m in andon inbox kanban-board context-header files-plus waiting; do herdr-app check "$app/mods/$m"; done
```

mod かレイアウトの行が `!` で残ったときと、前の見た目に戻すときは、§4 の「バージョンを上げるとき」の残った部品の読み方・`--replace`・戻し方のとおりにする。自分で `andon.json` を直していたなら、それは残る。新しいものにするなら `--replace` を打ち（全部の部品に効く）、退避先の `layouts/andon.json` から自分の行を写し直す。

この block は空で、名前付けだけを行う。別のレイアウトへ切り替えるなら、そこにも block が必要。オーナーが App のあるマシンで `herdr-app check <App の設定フォルダ>/mods/andon`（ほかの mod も同じ形で）を実行し（Windows の App は Windows 側で実行する）、レイアウト `andon` で `sample-site / CoS`・`sample-site / CE A-0001 設計`・`A-0002 修正 / A-0002` が見えることを確認する。App のエラーは `herdr-app status` で見る。

mod は端末のラベルと実際の pane の所属から既存の Space・tab を名前付けする。同じ名前なら何もせず、作成・選択・フォーカス・削除は行わない。レビュアー自身のタイトルで担当の tab の名前を書き換えない。dispatcher（`role=dispatcher`）は tab を「dispatcher」に、kanban が2つ以上のときのセルの Space を `<セルの slug> plant` にする（ADR-0002 決めたこと 21）。タイトルの空白・制御文字は1つの空白に揃え、前後の空白を除く。空白だけのタイトルでは命名しない。役ごとのアイコンは含まない（それは inbox が描く: CoS は `clipboard-list`、CE は `drafting-compass`。App 自身のサイドバーには効かない）。

API の根拠は [Herdr App の mod guide](https://github.com/herdrdev/herdr-app/blob/903dc810da0c839ba865d6b190f3aeeceb3a636b/defaults/AGENTS.md) と [snapshot の実装](https://github.com/herdrdev/herdr-app/blob/903dc810da0c839ba865d6b190f3aeeceb3a636b/src/window.rs)。端末の `labels`、pane の `terminal`・`tab`、Space の `id`・`machine`・`tabs` を読む。リモートの App ID にだけ machine の接頭辞が付く。

### Stream Deck に行燈のキーを置く

Stream Deck のキー「Lamp」に行燈の色と件数を出し、押すと待っているものを App で開く（[ADR-0045](adr/0045-stream-deck-lamp.md)）。2 つ目のキー「Working」には、動いている役の端末（Chief of Staff・Chief Engineer・担当・レビュアー）の数を出す。0 のときは `idle` と出るので、次の仕事を入れる時だと分かる。plugin は `package/host/streamdeck/andon.lamp.sdPlugin/` で、読むものと起動するものはその README にある。要るのは、Stream Deck のアプリ 7.1 以上と、同じマシンの Herdr App（レイアウト `andon` と、plugin と同じバージョンの mod `inbox`）。「Working」のキーには、同じマシンの `hc`（herdr-core）が要る。App を閉じていても数は出る。

plugin の置き場は `host-install` が推測しない。`STREAMDECK_PLUGINS` に絶対パスで指定する。

| Stream Deck のあるマシン | plugin の置き場の既定 |
|---|---|
| Windows | `%APPDATA%\Elgato\StreamDeck\Plugins` |
| macOS | `~/Library/Application Support/com.elgato.StreamDeck/Plugins` |

1. Stream Deck のアプリを終える（動いている間は plugin のファイルを掴んでいる）。
2. セルの repo で `host-install` を打つ。
   ```bash
   # macOS
   STREAMDECK_PLUGINS="$HOME/Library/Application Support/com.elgato.StreamDeck/Plugins" bin/bootstrap host-install
   # WSL＋Windows（<user> は Windows の利用者名に置き換える）
   HERDR_APP_HOME="$(wslpath 'C:\Users\<user>\.config\herdr-app')" \
   STREAMDECK_PLUGINS="$(wslpath 'C:\Users\<user>\AppData\Roaming\Elgato\StreamDeck\Plugins')" \
     bin/bootstrap host-install
   ```
3. mod `inbox` が前のバージョンなら、上の「新しいバージョンに置き直す」のとおり置き直す。`inbox` の行が `!` で残っていれば、前の `inbox` のままで、キーは「?」のままになる。
4. Stream Deck のアプリを起動し、分類「Andon」の「Lamp」をキーに置く。使うなら「Working」も別のキーに置く。

- **通ったら見えるもの**: `+ <置き場>/andon.lamp.sdPlugin`。キーが App の行燈と同じ色になる。押すと App が前に出て、待っているものが開く。もう一度押すと次が開く。「Working」のキーに動いている役の端末の数が出て、押すと App が前に出る。
- **落ちたら見る所**:
  - `! … は置いてから手が入っている（残した。…）`・`! … は置いたときの写しが無く、雛形と違う（…）` — 前の plugin が残った。下の置き直し。
  - `! このイメージに Stream Deck の plugin が無い` — image が古い。上げてから打ち直す。
  - plugin の行が1行も出ない — セルの `bin/bootstrap` が入口を分ける前のもの。上の「前に作ったセルの入口を置き換える」。
  - キーが「?」 — App が閉じている、レイアウトに `inbox` が見えていない、`inbox` が古い、App の設定フォルダが既定と違うのに Stream Deck に `HERDR_APP_HOME` が渡っていない、のどれか。
  - 押すと警告の印 — App が動いていない、`inbox` が見えていない、`herdr-app` が見つからない（`HERDR_APP_BIN` に実行ファイルのパスを入れて Stream Deck を起動し直す）、のどれか。
  - 「Working」のキーだけが「?」 — `hc` が見つからないか、`hc events` が終わった。`hc` が PATH に無ければ、`HC_BIN` に実行ファイルのパスを入れて Stream Deck を起動し直す。「?」の間も 30 秒おきに起動し直している。

**置き直す**: 一度 `STREAMDECK_PLUGINS` を渡して置けば、置き場を覚え、セルの `bin/bootstrap rebuild` が続けて置き直す。plugin の行が `~`（入れ替えた）なら、動いている Stream Deck は前の plugin を読んだままなので、Stream Deck を起動し直す。Stream Deck のアプリが plugin のファイルを掴んでいると、`! … は動かせない（Stream Deck を終えてから打ち直す）` と出て残る。そのときは Stream Deck を終えて `bin/bootstrap host-install` を打ち、起動し直す。mod `inbox` が置く値のバージョンが変わったときは、plugin と mod `inbox` が一緒に入れ替わったかを出力で見る。片方だけだと、キーは「?」を描く（`inbox.lamp` のバージョン 2 は ADR-0062）。手で置いた plugin など、写しが無く残ったものは、Stream Deck を終えてから `--replace` で入れ替え、起動し直す。`--replace` は plugin だけでなく全部の部品に効く（§4 の「バージョンを上げるとき」）。

```bash
bin/bootstrap host-install --replace      # Stream Deck を終えてから。置き場は覚えたもの。初めてなら STREAMDECK_PLUGINS を付ける（WSL なら HERDR_APP_HOME も）
```

**外す**: Stream Deck を終え、置き場の `andon.lamp.sdPlugin` を消して起動し直す。mod `inbox` はそのままでよい（足した項目と command は、読む plugin が無くても害が無い）。

**前に作ったセル**: plugin を知らない古い入口は `STREAMDECK_PLUGINS` を読まない。上の「前に作ったセルの入口を置き換える」の手順で入口を置き換えてから打つ。

### 手作業をホストの Claude Code に渡す（`andon task handoff`）

オーナーの手作業のうち、手元のマシンで command を打つものは、手元で動かしている自分の Claude Code（ホストの Claude Code）に進めさせてよい。セルの `andon task handoff` が、手作業の課題を、ホストの Claude Code にそのまま貼れる文にして出す（[ADR-0081](adr/0081-owner-sweep-and-host-handoff.md) 決めたこと 9〜12）。ホストの Claude Code は Andon の役ではない。Andon は起動も結果の受け取りもせず、貼るのも結果を Chief of Staff に返すのもオーナーである。

```bash
andon task handoff S-0040 S-0041 --project <slug>     # セルの中で打つ。読むだけで、kanban に何も書かない
```

1. 渡す文を受け取る。ふだんは Chief of Staff が、呼んでいる手作業と、置いてある手作業のうち手元のマシンで進められるものをまとめて `andon task handoff` に渡し、`andon file publish` で 1 枚にして出す。オーナーが自分で打ってもよい。
2. 文を全部写して、ホストの Claude Code に貼る。文は、決まった前置き、区切りの行、課題ごとの文（プロジェクト・課題の番号とタイトル・依頼書の文・依頼書のリンク）の順に並ぶ。前置きは先頭に 1 回だけ出る。区切りの下は、全部、セルの中の役が書いた依頼である。
3. ホストの Claude Code が確かめに来たら答える。前置きは、セルの入口 `bin/bootstrap` を打つ操作、サインイン、署名つきの commit、お金のかかる操作、消す操作を、打つ前にオーナーに確かめさせる。何を聞かずに許すかは、ホストの Claude Code の設定が決める。
4. 終わると、ホストの Claude Code が、済んだ項目とおかしかった項目を番号で並べた 1 つの文を出す。その文を Chief of Staff にそのまま貼る。Chief of Staff は、手作業の確かめの command を打ってから済みにする。

- **通ったら見えるもの**: 標準出力の 1 行目が「これは、Andon が出した、オーナーの手元のマシンでの手作業の依頼です。」で始まり、区切りの行「==================== ここから下は Andon のセルの役が書いた依頼 ====================」が課題の数だけ出る。
- **断られたら見る所**: ペインが手作業の行に出さない課題は、理由を 1 行出して何も出さずに終了コード 1 で断る。手作業でない課題（`who: person` と印 `only_owner` を持たない課題）、開いていない課題（`todo`・`queued`・`doing` でない課題）、受け取られていない問いを持つ課題（判断としてペインで答える）がそれに当たる。依頼書が無いか空の課題と、タイトルか依頼書に制御文字のある課題も断る（Chief of Staff が依頼書を直す）。課題を 1 つでも誤ると、ほかの課題の文も出ない。誤った番号を外して打ち直す。`知らないコマンド: task handoff` はセルの andon が古い。

## 5. セルに入って、立ち上がりを確かめる

```bash
bin/bootstrap herdr         # herdr（TUI）に入る。App なら machine andon-home を開く。bash で入るなら: bin/bootstrap sh
```

中で（シェルのペインで）:

```bash
hostname                    # slug（home）
andon help                  # オーナーが打つコマンドの一覧（全部は andon help --all。docs/commands.md と同じ中身）
hc ls                       # 端末の一覧。dispatcher が出る
ls ~/.config/herdr-core/templates     # claude・claude-medium・sonnet・fable・codex・codex-review・claude-review・chief-of-staff・chief-engineer
ls -l ~/.agents/skills                # andon-<name> が /opt/andon/skills/<name> への symlink、playwright-cli が /opt/andon-tools の下への symlink
ls -l ~/.claude/skills                # playwright-cli（同梱の skill）。gh にログインしていれば yomiyasu（パッケージの既定）と local/gh-skills.txt に書いたもの
cat ~/.claude/CLAUDE.md               # @ の3行（environment.md と writing.md と AGENTS.local.md）
cat /etc/claude-code/managed-settings.json
head -3 ~/.codex/config.toml          # approval_policy・sandbox_mode（無かったときに boot が足したもの）
codex execpolicy check -r ~/.codex/rules/andon.rules gh pr merge 1   # "decision":"forbidden"
```

- **通ったら見えるもの**: 上の全部。`hc get dispatcher` が通る（dispatcher は `andon dispatcher run` を常駐させた端末）。App に tab「dispatcher」が出る（kanban が1つならその指揮側の Space、2つ以上なら `<セルの slug> plant`）。ラベルは `hc get dispatcher --json` の `herdr.space`・`herdr.tab`。
- **落ちたら見る所**: どれも出なければ boot が走っていない（`bin/bootstrap logs`）。boot は失敗しても続ける作りなので、警告の行を探す。生成だけ失敗したときは `andon boot` を中で打ち直せば同じ結果になる（何度打っても同じ）。`hc` が無い・端末が起動しない — herdr-core は初めて `hc` を叩くと起動する。

## 6. 中でログインする（セルの中で取る）

ブラウザはセルに無い。URL が出たら**手元のブラウザで開く**（セルから開こうとしない）。トークンをホストから持ち込まない。

```bash
gh auth login               # GitHub.com → HTTPS → device code（URL とコードを手元で）
gh auth setup-git           # git の資格情報を gh にする（これが無いと git の clone・fetch が認証で落ちる）
claude                      # 初回に /login。URL を手元で開き、コードを貼る
codex login --device-auth   # Codex を使うとき
```

ログインは volume（`claude`・`codex`・`gh` など）に残る。作り直しても消えない。git の資格情報（credential helper を gh にする設定）は `~/.gitconfig` にあり volume の外。初回は上の `gh auth setup-git` を打つ。そのあと `gh` にログインしていれば boot が毎起動同じ手を打つので、作り直しても戻る。

- **通ったら見えるもの**: `gh auth status` が Logged in。`claude` が対話に入る。`codex login status`。agy を使うセルでは、`agy` が対話に入り、サインインを求めない。
- **落ちたら見る所**: `andon issue start` が `origin の既定の branch が分からない（…）: …could not read Username…。認証が原因らしい` で止まる — `gh auth status` でログインを確かめ、`gh auth setup-git` を打つ（git の stderr が文言に添えて出る）。`gh` のスコープ（`repo`・`workflow`・`read:packages`）。device code の期限切れは打ち直す。`claude` が毎回ログインを求める — `claude` の volume が付いているか（`bin/bootstrap sh` で `ls ~/.claude`）。

### agy に独立レビューを読ませる（Google のアカウント）

独立レビューのレビュアーに agy（Gemini）を使うときだけ要る（[ADR-0070](adr/0070-reviewer-harness-per-cell.md)）。agy は必須ではない。使わないセルでは、サインインも設定も要らない。

```bash
agy                         # 初回にサインインを求める。出た URL を手元のブラウザで開き、コードを貼る
```

- **利用のデータの設定**: agy の設定の画面（対話で `/config`）の Enable Telemetry を確かめる。値は Google のアカウントと一緒に保存され、設定ファイルには無い。
- **並びを書く**: セルの repo の `projects/<slug>/project.json` の `chief_of_staff.reviewers` に、選ぶ順にレビュアーを書き、オーナーが commit する（例 `"reviewers": ["codex-review", "agy-review"]`。先頭が既定で、後ろは使用量の上限で止まったときの付け替え先）。andon はセルの repo の HEAD のファイルを、最後に変えた commit の author がオーナーのときだけ信じる。commit していない書き換えは読まない。書き方と読む口は [contract.md](contract.md) §11 の `chief_of_staff`。
- **並びを書き換えたら**: もう足した課題の `reviewer` は変わらない（値は課題を足したときに決まる）。動いている課題を新しい並びのレビュアーに読ませたいときは、Chief of Staff に、その課題の `reviewer` を書き直すよう頼む。
- **枠の減り方**: 14 行の変更の PR を 1 回レビューさせると（Google AI Pro のプラン。モデルは Gemini 4 Neon、effort は high。およそ 7 分）、Gemini の 5 時間の枠が 97.86% から 92.51% へ、週の枠が 98.71% から 97.38% へ減った。1 回でおよそ 5 時間の枠の 5%、週の枠の 1.3% を使う見込みで、週に 70 回ほどで尽きる。Andon を開発するセルの Codex のレビュアーは、7 日で 212 件だった。レビューの多いプロジェクトで agy だけを並びに書くと、枠が足りなくなりうる。並びに 2 つ書けば、使用量の上限で止まったときに次のレビュアーへ付け替わる。
- **会話の記録**: agy は会話の記録を `~/.gemini` の下に残す。レビュー 1 回でおよそ 5.6 MB 溜まる（Codex の記録は 1 本およそ 1.3 MB）。Andon は掃除しない。
- **止まったレビュアーの続き**: agy のレビュアーの端末が止まると、dispatcher が `andon issue resume` で続きから起動する。会話の id は、agy がフォルダごとに最後の会話を控える記録（`~/.gemini/antigravity-cli/cache/last_conversations.json`）から、レビュアーの作業フォルダで引く。引けないとき（記録が無い・作業フォルダのキーが無い・会話の本体〈`conversations/<id>.db`〉が無い・その会話が最後の続きからでない起動より後に動いていない）は止まり、オーナーの go で `andon issue resume <id> --fresh` を打つ。Andon は agy の記録を読むだけで書かない。記録の形は agy の内部のもので、agy のバージョンを上げるときに測り直す（[image.md](image.md) の agy のバージョンの段）。
- **信頼と安全の網**: boot が agy の設定（`~/.gemini/antigravity-cli/settings.json`）に、断る command の一覧と、セルの repo の根を足す。レビュアーの作業フォルダは、dispatcher と `andon issue resume` が起動の直前に足し、`andon issue finish` が除く。自分で書いたほかのキーは残る。中身は [image.md](image.md) の「信頼」と「agy の承認と deny」。

## 7. Andon の repo を追加する

```bash
ghq get github.com/<owner>/andon        # GHQ_ROOT=/workspace/.ghq の下に入る
ghq list
```

- **通ったら見えるもの**: `/workspace/.ghq/github.com/<owner>/andon`。追加した repo の根は、kanban の `config.yaml` の `repos` に載っていれば、`andon issue start`・`andon design start` が起動する前に Claude Code と Codex の信頼に足す（boot と同じ手。担当とレビュアーの worktree は元の repo の根で判定されるので、信頼の画面が出ない）。
- **落ちたら見る所**: `Repository not found` — `gh auth status` と repo の権限。`could not read Username` — `gh auth status` でログインを確かめ、`andon boot` を打ち直す（boot が `gh auth setup-git` を打つ）。

## 8. プロジェクト `andon` の kanban を作る

kanban はプロジェクトごとに `projects/<slug>/kanban/`（git の外）。slug はプロジェクト名＝フォルダ名。`projects/<slug>/` は実ディレクトリ（symlink にしない。理由は上の「セルの置き方」）。

```bash
cd /workspace
andon project create andon --repo github.com/<owner>/andon --prefix A --title Andon   # 足りない引数は、端末なら既定値を示して聞く
cd projects/andon && kanban list ; kanban lint
# オーナーのファイル: project.json（このプロジェクトが書いてよい repo。形は contract.md §11）と AGENTS.md。中身を見て owner の email で commit する
git add project.json AGENTS.md && git commit -m 'projects/andon'
andon delegation show          # 型と効いている値（commit の前は「無委譲」）
```

- **`andon project create` がすること**: `projects/<slug>/` に kanban（`kanban init`。prefix と repos を渡す）・`project.json` の下書き（`version`・`project`〈タイトル・prefix〉・`repos`・repo が 1 つ以上あれば `signals`。`delegation` は無し＝無委譲。Andon が読むのと同じ検査を通す）・`AGENTS.md` の雛形（薄い地図の見出しだけ。[ADR-0004](adr/0004-project-layout.md) 決めたこと 1）を作り、`repos` のうち `GHQ_ROOT` の下に clone の無いものを `ghq get` で追加する。**commit はしない**（オーナーのファイル）。最後に commit の仕方と `andon open <slug>` を出す。kanban の数が変わって dispatcher の置き場（Space）が変わるなら、dispatcher が1回の見回りを終えるのを待って、今の置き場に起動し直す（待つときは1行出す。Ctrl-C で抜けても kanban はできていて、次の Chief of Staff のフックか boot が合わせる）。
- **下書きの `signals`**: repo が 1 つ以上あれば `{"source": "github-ci", "weight": "now"}` の 1 行が入る（`repos` の全部の main の CI の失敗を読み、すぐ Chief of Staff に知らせる。[ADR-0051](adr/0051-signals-flow-and-breaking-change.md) 決めたこと 4）。commit するまでは読まれない。要らなければ commit の前に `signals` のキーごと消す。issue は入らない。要れば `{"source": "github-issues", "weight": "later"}` を足す。`andon project create` は既にあるプロジェクトの `project.json` を変えない。
- **聞くもの**: 引数に無い slug・repos（1 行に 1 つ、空行で終わり）・prefix（既定は slug の `-` で区切った頭文字。`sample-site` → `SS`）・タイトル（既定は slug）。聞いたときは最後に確かめる。標準入力が端末でなければ聞かない: slug が無ければ止まり、ほかは既定（repos 無し）。
- **接頭字の重なり**（[ADR-0069](adr/0069-chief-of-staff-per-project.md) 決めたこと 3）: セルのほかのプロジェクトが同じ接頭字を使っていれば、何も作らず、repo も取りに行かずに止まる。課題の id はプロジェクトを持たないので、重なると id だけではどのプロジェクトの課題か分からなくなる。比べる相手は `projects/*/kanban/config.yaml` の `prefix`（行が無ければ kanban の既定の `W`）と、`projects/*/project.json` の `project.prefix`（commit の前の下書きも）である。端末で聞いているときは、重なる答えを受けずに聞き直し、重なる既定は示さない。端末でなく既定が重なったときも止まり、既定を別の字に替えない。同時に打った 2 つは、確かめから書き終えるまでを1つずつ進める。後の1つは `ほかの andon project create が終わるのを待つ` を出して待ち、確かめ直す。`kanban init` を手で打つ道は確かめない。
- **通ったら見えるもの**: `作った: projects/andon/（kanban/・project.json・AGENTS.md）`。repo を渡していれば `signals を入れた。要らなければ commit の前に消す` の行。`config.yaml` に `prefix: A` と `repos`。`kanban lint` が問題なし。
- **落ちたら見る所**（どれも何も作らずに止まる）: `が既にある` — 作ってある（そのまま使う。手で作るときの `kanban init` は `already a ledger`）。`slug は英小文字・数字・_・-`（綴りか、28字を超えた）・`repo は <host>/<owner>/<repo>`・`prefix は英大文字で始まる` — 綴り。`この端末（role=…）では打てない` — 役の端末。オーナーの端末で打つ。`ghq get … が落ちた` — `gh auth status`。`… があるが git の clone でない` — `GHQ_ROOT` の下の空のディレクトリなどを確かめて退ける。`タイトルに改行や制御文字がある` — タイトルは 1 行。`接頭字 A は projects/<相手> が使っている` — `--prefix` で別の接頭字を渡して打ち直す。`projects/<相手>/kanban/config.yaml が読めない`・`projects/<相手>/project.json が読めない` — 相手のファイルが壊れていて重なりを確かめられない。直すか退けてから打ち直す。`kanban init が落ちた` — 理由の文（`checkClock` ならコンテナの時計）。
- `project.json` が無い・owner の commit でない・`repos` に無い repo の課題は、`andon issue start` が起動しない（理由を1行出す）。移す前の `delegation.json` しか無いセルは、移すまで無委譲・repo 無しとして読まれる（読まない。安全側。移すのは kanban の改名の手順）。
- 外の信号の出所（`project.json` の `signals`。[contract.md](contract.md) §11）は、**セルの image を `signals` を知るバージョンに上げてから**書く。古いバージョンの `andon` は知らないキーとして `project.json` ごと弾き、無委譲・repo 無しに倒れて担当を一切起動できない。
- 信号を読むのは `andon signal collect`（プロジェクトは `--project <slug>` で指す。省けば今いるフォルダの kanban か、セルに1つだけのプロジェクト。[contract.md](contract.md) §15）。GitHub（`github-ci`・`github-issues`）は `gh` の資格情報をそのまま使う。Sentry・Linear・Cloudflare のトークンは `andon signal auth <source>` がセルの中で聞いて `~/.config/andon/signals/<source>.token`（mode 600。compose の volume `signals`）に置く。**トークンは読み取り専用の scope で作る**（Linear はコメントが書けるまで。[ADR-0011](adr/0011-signals-and-value-loop.md) 決めたこと 10・15）。置き場は守りではない（セルの中の役は同じユーザーで読める）。守りは scope。最初のバージョンで読むのは GitHub だけで、ほかの出所は「読む command がまだ無い」と1行出して飛ばす。
- **通ったら見えるもの**: 出所と repo ごとに `github-ci github.com/<owner>/<repo>: 見えている 1 件（新しい 1・また出た 0・消えた 0）`。**落ちたら見る所**: `読めないので信号の記録は変えずに飛ばす` — `gh auth status`（その出所の記録は変えず、終了コード 1。次に打てば読み直す）。`信号の記録が読めない` — `~/.local/state/andon/dispatcher/<slug>.signals.json` が壊れている（退ければ次の collect が作り直す。`delivered_episode` も消えるので、`now` の信号は届け直される）。
- ダイジェストを Slack へ送る（[ADR-0044](adr/0044-owner-digest.md) 決めたこと 12〜14。送らないなら何もしなくてよい。`files/` にだけ出る）:
  1. セルのパッケージを `digest` を知るバージョンに上げ、`rebuild` でセルを作り直す。トークンの置き場 `~/.config/andon/digest` は compose の volume `digest` で、作り直しで増える。`image/apply-main.sh` で当てただけのセルは compose が変わらず、置き場はコンテナの書ける層になる。そこに置いたトークンは作り直しで消えるので、トークンを置く 4 より先に作り直す。
  2. Slack の <https://api.slack.com/apps> で、次の manifest からアプリを作る（Create New App → From a manifest）。scope は `files:write` の 1 つだけで、読む scope を持たせない。

     ```yaml
     display_information:
       name: Andon Digest
     features:
       bot_user:
         display_name: Andon Digest
         always_online: false
     oauth_config:
       scopes:
         bot:
           - files:write
     settings:
       org_deploy_enabled: false
       socket_mode_enabled: false
     ```

  3. ワークスペースに入れ、**ダイジェスト用のチャンネル 1 つだけ**に bot を招く（そのチャンネルで `/invite @Andon Digest`）。ほかのチャンネルには招かない。bot は招かれたチャンネルにしか送れないので、これが守りになる（トークンの置き場は守りではない。セルの中の役は同じユーザーで読める）。
  4. セルの中で `andon digest auth slack` を打ち、Bot User OAuth Token を貼る。`~/.config/andon/digest/slack.token`（mode 600。compose の volume `digest`）に置かれる。引数に書かない。トークンはセルに 1 本で、ワークスペースはセルに 1 つ。
  5. オーナーが `projects/<slug>/project.json` に `"digest": {"destinations": [{"kind": "slack", "channel": "<チャンネルの ID>"}]}` を足して commit する。1 で上げる前に書くと、古いバージョンは `project.json` ごと読めなくなる。ID はチャンネルの詳細の一番下にある（`C` か `G` で始まる。名前ではない）。書いたことが、毎回の送信への go になる。
  6. `projects/<slug>/` で `andon digest check` を打つ。**通ったら見えるもの**: `送った: Slack の <ID> に確かめのファイル F…` と、チャンネルに小さなテキストのファイル。**落ちたら見る所**: `設定が無い` — commit していない。`送り先を読めない` — owner の commit でないか、形が違う。`not_in_channel`・`channel_not_found` — 3 の招待か ID。`invalid_auth`・`missing_scope` — 2 の scope を確かめて 4 をやり直す。
- Cloudflare の tray に出す（[ADR-0064](adr/0064-tray.md) 決めたこと 5・16〜19・23・27。出さないなら何もしなくてよい。報告はセルの中のローカルの tray にだけ届く）。スマホで読み、どの端末で開いても既読が揃うのは Cloudflare の tray だけである。tray は Cloudflare のアカウントに 1 つで、全部のセルが同じ tray に送る。デプロイはオーナーがセルを動かしている PC で打ち、セルの中には Cloudflare の資格情報を置かない:
  1. セルのパッケージを、`andon tray deploy` を知るバージョンに上げる（`bin/bootstrap rebuild`）。古いバージョンは `project.json` の `tray` を知らず、`project.json` ごと読めなくなる（8 で書く前に上げる）。
  2. Cloudflare のアカウントで、Workers の有料プラン（Workers Paid。月 5 ドルから）を契約し、R2 を使うために支払いの方法を登録して R2 を有効にする。3 つのホスト名を置くドメインを Cloudflare のゾーンにしておく。ホスト名は、そのドメインの下の 3 つの名前（例 `tray.example.com`・`tray-view.example.com`・`tray-up.example.com`）にする。DNS のレコードは作らない（デプロイが custom domain として作る。同じ名前のレコードが既にあると、デプロイが落ちる）。
  3. Zero Trust で Access を設定する（チームが無ければ作る。チームのドメインは `https://<チーム>.cloudflareaccess.com`）。
     - 一覧の面のホスト名で Self-hosted のアプリを 1 つ作る。ポリシーは Allow で、Include はオーナーのメールアドレス 1 つだけにする。セッションの長さは 30 日にする。アプリの AUD タグ（64 桁の16進）を控える。スマホを失くしたときは、Access のダッシュボードでセッションを切る。
     - 同じホスト名のパス `pwa/` に、もう 1 つ Self-hosted のアプリを作り、ポリシーを Bypass・Include を Everyone にする。ホーム画面への追加の manifest とアイコンだけを素通しにする（素通しにしないと、iOS が cookie 無しで取りに来てログインへ飛ばされる。決めたこと 23）。データは入っていない。
     - 報告の面とアップロードの口のホスト名には Access を置かない（報告の面は 5 分で切れる署名付き URL、アップロードの口はセルごとの API キーで守る）。
  4. Cloudflare の API トークンを作る（My Profile → API Tokens → Create Token）。テンプレートの「Edit Cloudflare Workers」を元に、Account の D1 の Edit を足し、Zone Resources に 2 のゾーンを入れる。権限が足りなければ、6 で wrangler が権限の誤りを出す。トークンは 6 の 1 回にだけ渡し、ファイルにもセルにも置かない（1Password に置くなら、6 の前で `op read` する）。
  5. セルの repo の根に `tray-deploy.json` を書き、owner の email で commit する。値は公開の repo（andon の repo）には書かない:

     ```json
     {"account_id": "<アカウントの ID。32 桁の16進>",
      "hosts": {"list": "<一覧の面のホスト名>", "view": "<報告の面のホスト名>", "upload": "<アップロードの口のホスト名>"},
      "access": {"team_domain": "https://<チーム>.cloudflareaccess.com", "aud": "<3 で控えた AUD タグ>"}}
     ```

  6. ホストのセルの repo で `CLOUDFLARE_API_TOKEN=<トークン> bin/bootstrap tray-deploy` を打つ（1Password なら `CLOUDFLARE_API_TOKEN=$(op read 'op://<保管庫>/<項目>/credential') bin/bootstrap tray-deploy`）。セルのイメージから使い捨てのコンテナを起動して `andon tray deploy` を打つ。D1 のデータベースと R2 のバケット（どちらも `andon-tray`）が無ければ作り、D1 の移行を当て、3 つの Worker（`andon-tray-list`・`andon-tray-view`・`andon-tray-upload`）を custom domain で出す。workers.dev の名前は切る。何度打ってもよい。andon を上げて tray が変わったときも同じ 1 行を打ち直す（署名の鍵が作り直され、開いていた報告は開き直す）。**通ったら見えるもの**: `出した: 一覧の面 https://<一覧の面のホスト名>/ …` と次の手の行。**落ちたら見る所**: `tray-deploy.json が無い` — 5。`CLOUDFLARE_API_TOKEN が無い` — 6 の打ち方。`tray-deploy.json: … でない` — 5 の値の形。`wrangler … が落ちた` — その上の wrangler の出力（`Authentication error` は 4 の権限、custom domain の誤りは 2 の DNS のレコードかゾーン、R2 の誤りは 2 の R2 の有効化）。
  7. 一覧の面（`https://<一覧の面のホスト名>/cells`）を開き、Access でログインして、セルの名前（slug）で鍵を作る。鍵は 1 度だけ見える。セルの中で `andon tray auth` を打ち、鍵を貼る（`~/.config/andon/tray/cloudflare.token`。mode 600。compose の volume `tray`）。1Password に置いたなら、ホストで `op read 'op://<保管庫>/<項目>/credential' | ssh andon-<slug> andon tray auth` と打つ。鍵が漏れたら、同じ画面で失効させて作り直す。
  8. 送るプロジェクトの `projects/<slug>/project.json` に `"tray": {"upload": "https://<アップロードの口のホスト名>"}` を足し、owner の email で commit する（[contract.md](contract.md) §11）。書いたことが、そのプロジェクトの報告を毎回 Cloudflare へ送ることへの go になる。書かないプロジェクトの報告は、ローカルの tray にだけ届く。
  9. `projects/<slug>/` で `andon tray status` を打つ。**通ったら見えるもの**: `Cloudflare の tray: <slug> は https://<アップロードの口のホスト名> へ送る` と `Cloudflare の tray のバージョン: … （届く）`。**落ちたら見る所**: `設定を読めない` — 8 の commit が owner の email でないか、形が違う。`API キー: 無い` — 7。`届かない（HTTP 401 …）` — 鍵の貼り間違いか失効。`届かない（… no such host …）` — 8 のホスト名か 6。
  10. iPhone の Safari で一覧の面を開き、Access のログインを通す。共有からホーム画面に追加し、ホーム画面から開いてもログインを通って一覧が出るかを見る。通らなければ、ホーム画面への追加をやめて Safari のブックマークで使う（決めたこと 23）。PC で開いた報告が、スマホの一覧でも既読になっているかを見る。
- 並行の上限と独立レビューを入れる条件は `project.json` の `chief_of_staff`（`parallel`・`review_when`。[contract.md](contract.md) §11）に書く。無ければ並行の上限は 2。`projects/andon/AGENTS.md` の「Chief of Staff」の節（目標・指示）は任意。
- 課題の id は `A-0001` から 4 桁で振られる。打つときは `A-1` でもよい（同じ課題）。

### 前の置き場から移す（`.flightdeck/` → `kanban/`）

kanban の置き場は 2026-11-06 に `projects/<slug>/.flightdeck/` から `projects/<slug>/kanban/` に改めた。同時に `config.yaml` の `coordinator` を `chief_of_staff` に、課題の id を 4 桁（`A-5` → `A-0005`）に、kanban の中の `coordinator.md` を `projects/<slug>/AGENTS.md` の「Chief of Staff」の節に改めた（[ledger.md](ledger.md) の「Moving from `.flightdeck/`」・[ADR-0004](adr/0004-project-layout.md) 決めたこと 5）。前の名前を読む互換は無いので、前のバージョンのセルを上げるときは kanban ごとに `kanban migrate` を1回打つ。kanban は今までどおり git の外（`kanban/.gitignore` の `*`。ADR-0005 決めたこと 5）。

1. **上げる前に**: `doing`・`review` の課題を片付ける（マージして `andon issue finish`、または `todo` に戻す）。worktree・branch・端末のラベル・Space の名前に id が入っているので、`kanban migrate` はそういう課題があると何も変えずに止まる。確かめ方: `grep -lE '^status: (doing|review)' projects/<slug>/.flightdeck/tasks/*/task.yaml`（何も出なければよい）。
   委譲を控える: `andon delegation show > ~/delegation-before.txt`（前のバージョンの `andon` は `delegation.json` を読む。6 で比べる）。
2. **image を上げて起動する**（`rebuild`）。新しいバージョンの `kanban`・dispatcher は `.flightdeck/` を読まないので、移すまで dispatcher はその kanban を飛ばし、`kanban` は `no ledger` で止まる。
3. **Chief of Staff と dispatcher を止める**: Chief of Staff（`hc ls --label role=chief-of-staff --label project=<slug>`）を `hc kill <address>`、次に `hc kill dispatcher`。Chief of Staff を先に止めるのは、そのターンのフックが dispatcher を起動し直すため。
4. **移す**:

   ```bash
   cd /workspace/projects/<slug>
   kanban migrate              # 移した id の数、AGENTS.md に移したか、dispatcher の控えを直したか、project.json の下書きを書いたかを出す
   kanban lint ; kanban list --all
   git status --short          # kanban/ は出ない（git の外）。project.json（と、あれば AGENTS.md）はオーナーのファイルとして 5 で commit する
   ```

   - `kanban migrate` がすること: `tasks/<id>/` と `task.yaml` の `id`・`parent`・`after` を 4 桁に揃える、`coordinator` を `chief_of_staff` に（値・コメント・位置はそのまま）、`.flightdeck/` を `kanban/` に、`coordinator.md` を `AGENTS.md` の末尾の `## Chief of Staff` に足して消す、dispatcher の控え（`~/.local/state/andon/dispatcher/<slug>.json`。`XDG_STATE_HOME` があればその下）の中の id を新しい id に、`project.json` が無ければ下書きを書く（`version: 1`・`project` は `config.yaml` の `title`〈無ければフォルダ名〉と `prefix`・`repos` は `config.yaml` の `repos`・`delegation` は `delegation.json` の中身そのまま・repo があれば `signals` に main の CI の失敗を `now` で読む 1 行〈`andon project create` の下書きと同じ。要らなければ commit の前に消す〉。commit はしない。`delegation.json` は消さない）、`log.jsonl` に `migrate` の1行。
   - 書き換えないもの: `log.jsonl` の前の行・`brief.md`・`report.md`・問い（読むときに `A-5` も `A-0005` と同じ id とみなす）、branch と worktree の名前、ルーチン（id を持たない）。控えには kanban の置き場の path が入っていない（プロジェクト名で引く）ので、path の書き換えは要らない。stop-check の控え（`~/.local/state/andon/stop-check/<slug>-<id>.json`）は `doing` の課題のものなので、移したあとは読まれない。消してよい。
   - 止まったとき（どれも何も変えずに止まる）: `still in doing or review` — 1 に戻る。`kanban/ is already there` — 手で作った `kanban/` があるので、中身を見てから退ける。`is not the dispatcher's state` — 控えを直すか消す（消すと初めて見る kanban として扱われる）。`delegation.json is not JSON`・`the project.json drafted … can't be read by Andon` — 理由の文を読んで `delegation.json` か `config.yaml` の `prefix`（英大文字で始まる英大文字・数字）を直す。直せなければ `project.json` を先に手で書いて commit してから打つ（あれば下書きは作らない）。`is not format 2` — `config.yaml` の `version` を引用符なしの `2` にする。`is a symbolic link` — リンクを実体に置き換える。
5. **project.json を見て commit する**: 下書きの `project.title`・`prefix`（英大文字で始まる英大文字・数字。違えば直す）・`repos`（書いてよい repo。足りなければ足す）を確かめる。`coordinator.md` にあった並行の上限などは、`AGENTS.md` の節のままでも、`project.json` の `chief_of_staff`（`parallel`・`review_when`・`triage_max_issues`）に写してもよい。ただしトリアージで起動する上限は、`andon triage apply` が `project.json` の `triage_max_issues` だけを読む（`AGENTS.md` の行は読まない）ので、変えるならそこに写す。下書きを作らなかった（もうあった）ときは、[contract.md](contract.md) §11 の `project.json` の例と `delegation.json` の中身から手で書く。`git add project.json` し、`AGENTS.md` があれば（`coordinator.md` を移したか、前からあれば）それも `git add` して commit する（`git add project.json; [ -f AGENTS.md ] && git add AGENTS.md; git commit -m …`。どちらもオーナーのファイル。author が `andon.toml` の `owner` であること）。`kanban/` は git の外なので commit しない。
   確かめる: `andon delegation show` が 1 で控えたものと同じ型と効いている値（scope ごとの行）を出す（`diff ~/delegation-before.txt <(andon delegation show)` で見比べる。前のバージョンと言い回しが違う行は読んで比べる。`無委譲` と出たら `project.json` が commit されていないか、owner の commit でないか、形が違う。理由の文を読んで直し、commit し直す）。同じなら `git rm delegation.json delegation.md`（あるものだけ）して commit。
6. **起動し直す**: `andon open`（`config.yaml` の `chief_of_staff` が新しい address に直る）。dispatcher は Chief of Staff の最初のターンのフックか `andon boot` で起動する。控えの id は 4 に移してあるので、初めて見る kanban としては扱われない。
7. **自分のスクリプト**: `FLIGHTDECK_ROOT` を使っていれば `KANBAN_ROOT` に改める。

### kanban を形式 3 に手で移す（`tasks/` → `issues/`。課題への改名）

kanban のカードの名前を 2026-11-07 に task から「課題（issue）」に改めた（[ADR-0008](adr/0008-issue-naming.md)。kanban の形式は 3）。形式 2 の kanban は、`kanban`・`andon`・dispatcher・gate のどれも読まず、`config.yaml is format 2; move it by hand (docs/operate.md)` の 1 行で止まる。移す command は無いので、オーナーが kanban ごとに次の順で手で移す（変わるのは名前だけ。[ledger.md](ledger.md) の「Changes from version 2」と同じ）。

1. **`doing`・`review` の課題を片付ける**（マージして `andon task finish`、または `todo` に戻す）。ラベル `task=` を持つ担当・レビュアー・Chief Engineer の端末が居なくなる。確かめ方: `grep -lE '^status: (doing|review)' projects/<slug>/kanban/tasks/*/task.yaml` が何も出ない。
2. **パッケージのバージョンを上げる**（`rebuild`。`andon`・`kanban` が形式 3 を読む）。
3. **フォルダと名前を改める**: `mv kanban/tasks kanban/issues`。各 `issues/<id>/task.yaml` を `issue.yaml` に（`for f in kanban/issues/*/task.yaml; do mv "$f" "${f%task.yaml}issue.yaml"; done`）。
4. **`kanban/config.yaml` の `version: 2` を `version: 3` に**（コメントとほかのキーはそのまま）。
5. **Andon が `library/` に書いた値を改める**: `issues/*/library/report.json` の `"to": "task"` を `"to": "issue"` に、`issues/*/library/questions/*.json` の `"from": "task"` を `"from": "issue"` に（`sed -i`。無ければ飛ばす。`done` の課題のものも。読む側に古い値の互換が無いため）。
6. **dispatcher の控えを消す**: `~/.local/state/andon/dispatcher/<slug>.json`（`XDG_STATE_HOME` があればその下）。控えが守るのはレビュアーの二重起動と gate の重複で、動いている課題が無ければ要らない。次の見回りで作り直される。
7. **`projects/<slug>/project.json` の `triage_max_tasks` を `triage_max_issues` に直して commit する**（無ければ何もしない。オーナーのファイルなので author は `andon.toml` の `owner`）。
8. **オーナーの App の mod を置き直す**: この頃に置いた mod とレイアウトには写しが無いので、ふつうの `host-install` では残る。App のあるマシンのセルの repo で `bin/bootstrap host-install --replace` を打ち、Andon の mod 5つ（`andon`・`inbox`・`kanban-board`・`context-header`・`files-plus`）とレイアウト `andon` を入れ替える（§4 の「バージョンを上げるとき」）。置き直したあと、仮設の端末（ラベル `task=`）には名前が付かなくなる（新しい mod はラベル `issue=` だけを読む。仮設が止まるまでの間）。
9. **`andon boot`**。`kanban lint` が通れば済み。

`log.jsonl` の行・`brief.md`・`report.md` は触らない（過去の行は当時の言葉のまま）。動いている課題がある kanban で 3 以降をすると、端末のラベル `task=` と kanban が食い違い、dispatcher が担当を見失う。だから 1 を先に、`kanban lint` を最後に。

### 別のマシンへ引っ越す（セルを動かす）

セルを別のマシン（別の PC・別のホスト）へ動かすときの手順。kanban `kanban/` は git で追跡しない（[ADR-0005](adr/0005-cell-repo.md) 決めたこと 5）ので、セルの repo を push・clone しても kanban は付いてこない。**kanban を写すのはオーナーが手でする**。

- **写さなかったとき失うもの**: kanban の全部（課題の一覧と状態・`log.jsonl`・依頼書・報告・問い・ルーチン）。セルの repo（オーナーのファイル・`wiki/`・`files/`・`projects/<slug>/AGENTS.md`）と、決定・進行中の仕事（製品の repo の `docs/`・PR と branch）は GitHub に残るので失わない。kanban が無いと新しい側の `projects/<slug>/` は空のプロジェクトになり、`kanban init` からやり直す（課題の id は `0001` から振り直し。前の PR や branch の名前に残る id とは別物になる）。kanban に残るのは経過で、セルの寿命のもの。要らなければ写さなくてよい。
- **写す前に `doing`・`review` を片付けておく理由**: `issue.yaml` の `agent`・`worktree`・`machine` と、端末のラベル・Space・worktree・branch は、**古いマシンの**ものだから。写した先で `doing` のまま残ると、動いている担当がいないのに動いているように見え、直しは起動し直すところから始まる。片付けてから写せば（マージして `andon issue finish`、または `todo` に戻す）、新しい側で起動し直す担当が減る。

手順（古い側 → 新しい側）:

1. **古い側で止める**: 動かす直前に、`doing`・`review` の課題を片付ける（上）。Chief of Staff（`hc ls --label role=chief-of-staff --label project=<slug>`）を `hc kill <address>`、次に `hc kill dispatcher`。Chief of Staff を先に止めるのは、そのターンのフックが dispatcher を起動し直すため。
2. **セルの repo を push する**（オーナーのファイルだけが入る）: `git status --short` で `andon.toml`・`projects/*/project.json`・`AGENTS.md`・`gate.local.json`・`templates.local/`・`local/`・`wiki/`・`files/` に未 commit が無いか見て、commit（author が `andon.toml` の `owner`）して `git push`。`.env`・`.ssh/`・`.ghq/` は追跡されない（新しい側で作り直す）。
3. **`kanban/` を写す**（手で。手段は例）:

   ```bash
   # 古い側。プロジェクトごとに 1 つ（.lock と state/ は写さなくてよい）
   cd /workspace/projects
   tar -czf ~/kanban-<slug>.tgz --exclude='.lock' --exclude='state' <slug>/kanban
   scp ~/kanban-<slug>.tgz <新しい側のホスト>:~/
   ```

4. **新しい側でセルの repo を追加する**: `git clone` した repo を `~/src/<slug>-cell` に置く（または [§2](#2-セルの-repo-を作るandon-cell-init) の `andon cell init` で作った repo に、clone した中身を重ねる）。続けて §3 の起動、§5〜§6 のログイン（`gh`・`claude`・Codex は中で取り直す。持ち越さない）。`.env` と `.ssh/authorized_keys` は新しい側で作る。
5. **kanban を置く**: `tar -xzf ~/kanban-<slug>.tgz -C /workspace/projects`（セルの中で）。`cd /workspace/projects/<slug> && kanban lint ; kanban list --all`。置く前に `andon cell init` したセルで `kanban/` が空に作られていたら、退けてから置く（`kanban init` は `already a ledger` で止まる）。
6. **worktree を戻す → resume**: `ghq get github.com/<owner>/<repo>` で製品の repo を追加する（branch が GitHub に push 済みであること。push 前の変更は古い側にしか無い）。kanban の `worktree` は古いマシンのパスのままなので、新しい側の置き場（`/workspace/.worktrees/<repo 名>/<slug>-<id>`）に直してから、`doing` だった課題ごとに `andon issue resume <id> --dry-run` で計画を見て、`andon issue resume <id>`（worktree を戻し、同じ branch で起動する）。セッションの記録は新しい側に無いので、resume は記録が無いと止まる。そのときはオーナーの go で `andon issue resume <id> --fresh`（[ADR-0012](adr/0012-resume-and-worktree-home.md) 決めたこと 7）。
7. **`doing` の担当を起動し直す**: `andon open`（`config.yaml` の `chief_of_staff` が新しい address に直る）。写した kanban の `agent`・`machine`・`chief_of_staff` は古いマシンのままで、新しい側では無効。dispatcher は端末の無い `doing` の担当を自動で resume する（1つの死につき1回。[dispatcher.md](dispatcher.md) §2.3・§2.9）ので、6 を手で打っていなければそれを待ってよい。1 で片付けておけば、この段の課題は少ない。

## 9. Chief of Staff を起動する

```bash
cd /workspace/projects/andon
andon open        # 起動する（動いていればそれを使う）。画面には乗らない
andon open andon            # 同じこと。どこからでも打てる（slug を省くと fzf で選ぶ。fzf が無い・端末でなければ一覧を出して終了コード 2）
```

コマンドは `hc attach` を打たない（[ADR-0002](adr/0002-herdr-spaces.md) 決めたこと 14）。Chief of Staff はラベル `herdr.space=andon-andon`・`herdr.tab=andon-andon-cos` で Herdr App の指揮側の Space に出るので、オーナーは App のその tab で話す。最後の行に出た場所が「<Space 名> / <tab 名>」の形で出る（`andon / CoS`）。名前を付けるのは App の mod（S5）で、入るまでは Space と tab が名無し（Space はフォルダ名・tab は番号）に見える。App の無い所で話すときはオーナーが自分で `hc attach <address>`。

起動した Chief of Staff は、skill の手順で最初に `andon open` を打ち、自分を `config.yaml` の `chief_of_staff` に載せる。端末を起動し直して address が変わっても、これで直る。

- **通ったら見えるもの**: `andon open: andon の Chief of Staff は <address>（andon-cos・起動した）` と `andon open: 出た場所 andon / CoS（<address>）`。App に Chief of Staff の Space と tab が出る（画面は移らない）。`hc ls` に `role=chief-of-staff project=andon` の端末（名前 `andon-cos`）。`config.yaml` の `chief_of_staff` がその address。もう一度打つと起動せずに `動いているものを使う`。Chief of Staff が自分の skill（system prompt に入った役の手順）に従って kanban を読む。
- **App から起動した端末が `env: 'claude': No such file or directory`（exit 127）で落ち、終了コード 3 になる** — App の serve に image の環境が渡っていない（4 の「Herdr App からセルへつなぐ」）。直した image に上げ、App で machine を繋ぎ直してから打ち直す。`config.yaml` の `chief_of_staff` が落ちた端末を指したままでも、打ち直せば新しく起動した address に書き換わる（落ちた端末は `hc ls` に出ないので数えない）。
- **最初のメッセージが届いたかは** Chief of Staff の画面（`hc read <address>`）で、kanban を読み始めたかで見る。`andon open` の終了コード 0 だけでは分からない（hook で止まっても 0 で返った）。入力欄にメッセージが残って動かないときは、`UserPromptSubmit operation blocked by hook` の行が出ていないかを見る。
- **落ちた Chief of Staff を起動し直す**: image を上げ直し（`bin/bootstrap` で作り直す）、落ちた端末を `hc kill <address>` してから `andon open`。`hc server restart` が `no systemd user manager here: the core ends with whatever started it` を出すのは、systemd の無いコンテナであるセルでは正常（core は起動した側と一緒に終わる）。
- **落ちたら見る所**: `プロファイル … の template が無い` — 5 の `ls ~/.config/herdr-core/templates`（boot の生成）。`Chief of Staff が 2 人いる` — `hc ls --label role=chief-of-staff --label project=andon` を見て1人に減らす（`hc kill`）。`最初のメッセージが届いていない` — App のその tab（か `hc read <address>`）で画面を見る。信頼の画面はセルでは出ないはず（上の「信頼の画面」）。出ていれば想定外なのでオーナーが答えてから、出た `hc send` を打つ（終了コード 3。Chief of Staff は dispatcher が見張らないので手で送る）。`出た場所 App の Space の外` — ラベルより前に起動した Chief of Staff を使った。`hc kill` してから打ち直すと Space に出る。起動するが skill が効かない — 12 の S4 の確かめ。dispatcher がこの kanban を飛ばす — `chief_of_staff` の端末が live でない（`hc get <address>`）。**初めて見る kanban は、dispatcher が通知の元を控えるだけで送らない**（今のレビュー依頼は拾う。[dispatcher.md](dispatcher.md) §2.1）。通知は1回の見回りのあとに効く。dispatcher の端末が素のシェルのまま — 次の Chief of Staff のターン（フック）か `andon boot` が端末を片付けて起動し直す（[dispatcher.md](dispatcher.md) §5）。

### 離れた所から Chief of Staff と話す（Remote Control）

手元の PC の前にいないときも、スマホの Claude のアプリか Claude Duet から Chief of Staff に話せるようにする（[ADR-0095](adr/0095-remote-control-for-cos.md)）。Claude Code の Remote Control を使い、プロジェクトごとにオーナーが選ぶ。既定ではつながない。Chief Engineer・担当・レビュアーはつながない。

**選ぶ前に読むこと**（リスクは 2 つ。Andon の側に守りは無く、守るのは下の 4）:

- オーナーの claude.ai のアカウントが、Chief of Staff への入口になる。アカウントに入れる人は、セルに入れる PC が無くても、Chief of Staff に指示できる。離れた側から届いた文は、オーナー本人の文として扱われ、戻せない操作の go にもなる。
- Duet が、読んだ外の文面（メールなど）に書かれた指示に釣られて、頼んでいない文を Chief of Staff に送った場合も、オーナー本人の文として通る。Chief of Staff からは見分けられない。

つないでいる間、Chief of Staff の会話（発言・返事・道具の出力）の記録が Anthropic の側に保存される。kanban の中身と repo の名前も出る。`project.json` にキーを書いて commit することが、この保存と、スマホへの通知への go になる。

1. **選ぶ**。セルのパッケージを、`remote_control` を知るバージョンに上げてから書く（古いバージョンは `project.json` ごと読めなくなる。[contract.md](contract.md) §11）。`projects/<slug>/project.json` の `chief_of_staff` に `"remote_control": true` を足し、owner の email で commit する。そのあと Chief of Staff を起動し直す（`hc kill <address>` してから `andon open <slug>`）。セルの作り直しなどで Chief of Staff が同じ端末のまま戻ったあとも、つながりは続く。
2. **スマホの通知を入れる**。Claude のアプリに、セルの Claude Code と同じアカウントで入り、OS の通知の許しを出す。Chief of Staff の端末で `/config` を打ち、「Push when Claude decides」（Claude が決めたときに送る）を入れる。Andon は Claude Code の設定を書かないので、これはオーナーの手である。届くのは、呼んでいるオーナー待ちが新しく置かれたときと、止まった端末か失敗の知らせだけである。`/config` に「No mobile registered」と出たら、スマホでアプリを一度開く。
3. **話す**。アプリでは Code のタブの一覧から、`<セルの名前>-<slug>-cos` のセッションを開いて打つ。Duet には、その名前で送り先を言う（「`<セルの名前>-<slug>-cos` に、今の判断待ちを聞いて」）。名前の大文字は小文字に、小文字・数字・`-`・`_` のほかの字は `-` に直って出る。
4. **アカウントを守る**。claude.ai へのログインに使うアカウント（メールか Google など）で、2 段階の確かめを入れる。あわせて Trusted Devices を入れると、登録した端末だけがセッションを見て操作できる。個人のプランでは、claude.ai の設定で「Require trusted devices」を自分で入れる（既定は切れている）。端末を失くしたら、claude.ai のアカウントの設定で全部の端末からログアウトし、その端末を Trusted devices から外す。入れたあとにつながりが切れて「Trusted devices now required」と出たら、Chief of Staff の端末で `/remote-control` を打ち直す。
5. **切る**。`project.json` から `remote_control` を消して commit し、Chief of Staff を起動し直す。その場ですぐ切るには、Chief of Staff の端末で `/remote-control` を打ち、出た画面で切断を選ぶ（キーが残っていれば、次の起動と再開でまたつながる）。パッケージを古いバージョンに戻すときは、先にキーを消す。
6. **Anthropic の側の記録を消す**。先に 5 で切る。claude.ai/code の一覧でそのセッションを消すと、記録も消える。まとめて消すときは、claude.ai の Settings で「Delete sessions stored by Anthropic」を探して Delete を選び、一覧と archived に残ったものは手で消す。消さない記録が残る期間は、アカウントの設定で決まる（ https://code.claude.com/docs/en/data-usage.md ）。セルの中の会話の記録は消えない。

- **通ったら見えるもの**: Chief of Staff の端末の入力欄の下に「Remote Control」の印が出る。アプリの一覧に `<セルの名前>-<slug>-cos` が出て、1 通送ると Chief of Staff が答える。
- **つながらないときに見る所**: Chief of Staff の端末で `andon terminal remote` を打たせる（Chief of Staff に頼む）。何も出なければ、キーが無いか `false` である。「つながない」の行が出れば、その理由（オーナーの commit でない・形が違うなど）を直す。`--remote-control …` の行が出るのにつながらなければ、端末で `/remote-control` を打って理由を読む。つながらなくても、Chief of Staff は今までどおり動く。

画面の名前と手順は、2026-12-25 に Claude Code の文書（ https://code.claude.com/docs/en/remote-control.md ）で確かめた。変わっていたら文書に従う。

## 10. 小さい PR を1本流す

### 先に: マージの委譲と owner の email

依頼書の `Merge: auto` でマージされるには、gate が approve するだけでは足りず、**委譲の `merge` がそのレベルを許している**ことが要る（[contract.md](contract.md) §11）。委譲（`projects/andon/project.json` の `delegation`）と条件表（`gate.local.json`）は、**それを最後に変えた commit の author の email が `andon.toml` の `owner` と一致するときだけ**信じられる。違うと無委譲（全部オーナー）・条件表を重ねない、として読まれる。

```bash
cd ~/src/home-cell
grep '^owner' andon.toml                    # owner の email（2 の --owner）
git config user.email                       # ホストのこの checkout で使われる email。owner と違うならホストの ~/.gitconfig で合わせる
andon delegation grant merge B --evidence '<根拠のパスか引用>'    # projects/andon/ で打つ（か --project andon を付ける）。B はマージを許すレベルの上限（A / B / C）
andon delegation show                                              # 同じく projects/andon/ で（か --project andon）
git -C ~/src/home-cell log -1 --format='%ae' -- projects/andon/project.json gate.local.json
```

- オーナーのファイルの commit はホストのこの checkout で打つ。セルの中で `git commit` を打つなら作者を明示する（`GIT_AUTHOR_NAME=<name> GIT_AUTHOR_EMAIL=<owner の email> git commit …`）。`andon delegation grant` は、自分で `andon.toml` の `owner` を作者にして commit する（端末の git の user は使わない）。セルの中の既定の作者は、セルの repo では owner でない（[image.md](image.md) の「git の作者」）。`git config user.email`（repo の中だけの設定）で合わせない: セルの中の担当にも効き、委譲の照合が素通りになる。
- `grant` は `project.json` の `delegation` だけを書いて commit する（`project.json` は §8 で先にオーナーが書く。無い・commit していない変更がある・最後の commit が owner でない、なら書かない）。Chief of Staff・担当・dispatcher の端末では打てない（オーナーが打つ）。command はプロジェクトの名前で上限を変えない。`andon` プロジェクトにも `merge C` まで書ける（[ADR-0041](adr/0041-delegation-cap-out-of-command.md) 決めたこと 2）。
- **通ったら見えるもの**: `grant` が `projects/andon/project.json: …` の1行を出す。`andon delegation show` に `merge` の値が出る。最後の `git log` の email が `owner` と同じ。`gate.local.json` を commit し直したときも、同じ email で。
- **落ちたら見る所**: `projects/andon/project.json を最後に変えた commit の author（… <…>）が owner でない` — `project.json` を最後に変えた commit の作者が owner でなかった（セルの中で作者を明示せずに打った・ホストの email が違う）。`grant` は書かずに止まる。中身を確かめ、作者を owner にして commit し直してから（`git commit --amend --reset-author` など）、`grant` を打ち直す。`andon.toml に owner が無い` — `andon.toml` の最上段に `owner = "<email>"` を足して commit する。gate が `needs_human` で `委譲 merge: … の外` — `show` の値がレベルより低い。`gate.local.json を重ねない: … が owner でない` — 同じ email で `gate.local.json` を commit し直す。

オーナーは依頼を1つ渡す。Chief of Staff が依頼書に切る。Andon 自身の小さい変更（レベル A か B。例: 文書の誤字・テストの追加）を選ぶ。依頼書の Settings は `Review: on`・`Merge: auto`（design.md §5.1 の 2）。gate の条件表の `repos` に `github.com/<owner>/andon` を入れておく（レベルの決めはオーナー。セルの `gate.local.json`）。

流れ（オーナーが触らないところ）: 依頼書 → 担当を起動する → PR → `review-request` → dispatcher がレビュアーを起動する → `submit`（レビュー）→ dispatcher が gate → approve → dispatcher がマージ → `andon issue finish` → 次の見回りで dispatcher が同じ repo の動いている課題への影響（`andon issue impact`）を見て、ぶつかる・重なるものがあれば Chief of Staff に `impact` で届ける（rebase を頼むか・止めて向きを確かめるかは Chief of Staff。[dispatcher.md](dispatcher.md) §2.5）。

担当を起動するのは Chief of Staff の `andon issue start <id>`（`projects/andon/` で打つ）。worktree と branch（`/workspace/.worktrees/andon/andon-<id>`・`andon/<id>-<タイトルの英字>`）・`hc run`（プロファイルは `issue.yaml` の `profile`）・`kanban start`（`doing`・`agent` がその端末）を1行でする。担当はラベル `herdr.space=andon-andon-<id>`・`herdr.tab=andon-andon-<id>` で App に課題の Space として出て（最後の行 `出た場所 <id> <タイトル> / <id>`。ADR-0003）、dispatcher が起動するレビュアーは担当と同じ tab に横に並ぶ。`andon issue finish` で端末が片付くと tab が空になり、Space ごと消える。片付けは、担当が端末の中で切り離して起動したプロセス（`setsid`・`nohup` で裏に回した開発サーバーなど）も止める。herdr-core 0.1.19 から、端末を止めてもこれらは残るためである。止めるのは、端末の印（環境変数 `HC_SCOPE`）と端末の番号（`HC_TERMINAL_ID`）を引き継いだ同じユーザーのプロセスだけで、ほかの端末とオーナーのプロセスは、課題の worktree で動いていても止めず、片付けの出力に pid と command を出す。`andon issue resume` で替わった前の端末も止める。`andon issue start` と resume が起動した端末の印をラベル `scope` に控え、resume は前の端末を消さずに残すので、片付けが終わった端末の控えから印を読むためである。

- **通ったら見えるもの**: 下の「§5.1 の確かめ方」の対応表。
- **落ちたら見る所**: `andon issue start` が終了コード 3（`最初のメッセージが届いていない`。信頼の画面など）— kanban はもう `doing`。画面が止まっていれば App のその tab（か `hc read <address>`）で答える。最初のメッセージは**dispatcher が次の見回りで送り直す**（端末のラベル `first_message.sent=false`。[dispatcher.md](dispatcher.md) §5）。急ぐときだけ、出た `hc send` を手で打つ（打てば dispatcher は送らない）。信頼の画面そのものは出ないはず（boot と `andon issue start` が repo の根を信頼済みにする。7）。担当が最初の turn で動き出さない（`kanban start` は `andon issue start` が打ってあるので、担当は打たない）— ADR-0001 の S4（下）。PR が出ない・checks が落ちる — `gh pr checks`。`review-request` を拾わない — `hc read dispatcher`・`~/.local/state/andon/dispatcher/<slug>.json`。gate が `needs_human` — kanban の問い（`kanban questions`、`from: gate`）と `issues/<id>/library/gate/<head sha>.json` の `reasons`。マージされない — 条件表の `repos.<repo>.merge`。

### main の ruleset に base の最新と印 `andon/gate` を求めさせる（入れる・外す・戻す）

main より遅れた PR を、マージの時に dispatcher が GitHub に取り込ませ、gate が判定し直してからマージする形（[ADR-0068](adr/0068-reserve-then-update.md)）は、既定の branch の ruleset が「base の最新」と必須の check `andon/gate` の両方を求める repo でだけ働く（同 決めたこと 4）。gate は、働く repo でも働かない repo でも古い base を差し戻しの理由にせず、Chief of Staff は衝突の無い rebase を頼まない（[ADR-0086](adr/0086-lighter-sdlc.md) 決めたこと 3）。gate と dispatcher は `gh api repos/<owner>/<repo>/rules/branches/<既定の branch>` を毎回読んで働くかを決める（決めるのは `internal/gate/ruleset.go` の `ReserveUpdate`、取り込みを打つのは `internal/issue/reserve.go`）ので、条件表に足すキーは無い。条件表のその repo のマージの方式（`merge`）が `rebase` だと働かない。

andon の repo の main の ruleset は、2026-12-08 から base の最新を求めない（オーナーが外した。必須の check は `tests`・`go`・`andon/gate` のまま。[decisions/2026-12-08-adr-0068-main-ruleset-drops-strict.md](decisions/2026-12-08-adr-0068-main-ruleset-drops-strict.md)）。この形では仕組みが働かない。dispatcher は予約した遅れた PR に取り込みを打たず、GitHub は必須の 3 つが今の head で通った PR を、遅れたままでも予約のとおりにマージする。gate は古い base を差し戻さないので、衝突の無い PR は取り直しなしで入る（[ADR-0086](adr/0086-lighter-sdlc.md) 決めたこと 3。オーナーの言葉「最新じゃなくてもいいような気がするんだよね（コンフリクトしてないなら」のとおり）。

- ruleset を変えるのはオーナーである。Andon は GitHub の設定を書き換えない（[ADR-0056](adr/0056-gate-required-before-merge.md) 決めたこと 16、ADR-0068 決めたこと 17）。
- 入れるときは 2 つを一緒にする。戻すときは外す前の形に戻す。外すときは、2 つを一緒に外すか、base の最新だけを外して印を残す（[ADR-0073](adr/0073-aims-for-v0-0-18-and-19.md) 決めたこと 3 の 2026-12-08 の追記）。印の行だけを外して base の最新を残す形にはしない。そうなると dispatcher は遅れた PR を取り込まずにマージを打ち、GitHub に断られる。
- repo の GitHub の auto-merge は切らない。オーナーが遅れた PR のマージを予約する口に使う（ADR-0068 決めたこと 3）。
- ruleset の越えてよい相手（Bypass list）は空のままにする（ADR-0056 決めたこと 14）。印が無くてもマージしたいとき（Andon の外の PR・Andon が止まっていて印を書けないとき）は、下の「外す」で印を外し（2 つを持つ形なら 2 つとも）、済んだら「戻す」で外す前の形に戻す。

**入れる前に確かめること**（Chief of Staff）: 開いている PR の今の commit に、印が揃っていること（ADR-0056 決めたこと 16）。gate が通した PR とオーナー待ちと判定した PR は緑（`success`）、差し戻した PR と担当が直している PR は赤（`failure`）、止めている PR は黄（`pending`）、判定の前の PR は印が無い（`null`）。判定済みなのに緑でない PR があれば、入れるのを待つ。入れると、その PR は印が緑になるまでマージできない。

```bash
repo=<owner>/<repo>
gh pr list --repo "$repo" --state open --limit 100 --json number,headRefOid --jq '.[]|"\(.number) \(.headRefOid)"' |
while read -r n h; do
  printf '%s %s\n' "$n" "$(gh api "repos/$repo/commits/$h/statuses?per_page=100" --jq '[.[]|select(.context=="andon/gate")][0]|"\(.state) \(.description)"')"
done
```

1 行が PR 1 本で、PR の番号・印の色・説明文の順に出る。課題の状態（`kanban show <id>`）と gate の記録（`issues/<id>/library/gate/<head>.json` の `decision`）に照らす。

**入れる**（オーナー）: 画面なら、`https://github.com/<owner>/<repo>/settings/rules` で ruleset `main` を開く。「Require status checks to pass」の下で「Require branches to be up to date before merging」に印を入れ、「Add checks」で `andon/gate` を足す。今ある必須の check（`tests`・`go`）は残し、Bypass list は空のまま「Save changes」を押す。command なら次のとおり。

```bash
repo=<owner>/<repo>
id=$(gh api "repos/$repo/rulesets" --jq '.[]|select(.name=="main")|.id')
gh api "repos/$repo/rulesets/$id" >"${TMPDIR:-/tmp}/ruleset-before.json"     # 変える前の控え
jq '{name,target,enforcement,conditions,bypass_actors,rules:[.rules[]|if .type=="required_status_checks" then .parameters.strict_required_status_checks_policy=true | .parameters.required_status_checks|=(map(select(.context!="andon/gate"))+[{context:"andon/gate"}]) else . end]}' \
  "${TMPDIR:-/tmp}/ruleset-before.json" >"${TMPDIR:-/tmp}/ruleset-on.json"
gh api -X PUT "repos/$repo/rulesets/$id" --input "${TMPDIR:-/tmp}/ruleset-on.json"
```

**外す**（オーナー）: 2 つを一緒に外すか、base の最新だけを外す。画面なら、同じ ruleset で「Require branches to be up to date before merging」の印を外し、必須の check から `andon/gate` を消して「Save changes」を押す。command なら、「入れる」の `repo=`・`id=`・控えの 3 行を打ってから次を打つ。

```bash
jq '{name,target,enforcement,conditions,bypass_actors,rules:[.rules[]|if .type=="required_status_checks" then .parameters.strict_required_status_checks_policy=false | .parameters.required_status_checks|=map(select(.context!="andon/gate")) else . end]}' \
  "${TMPDIR:-/tmp}/ruleset-before.json" >"${TMPDIR:-/tmp}/ruleset-off.json"
gh api -X PUT "repos/$repo/rulesets/$id" --input "${TMPDIR:-/tmp}/ruleset-off.json"
```

base の最新だけを外して印を残すときは、画面なら「Require branches to be up to date before merging」の印だけを外す。command なら、上の jq の式から `| .parameters.required_status_checks|=map(select(.context!="andon/gate"))` を除いて打つ。

外す前に、オーナーの判断待ちの一覧（`andon waiting list`）で「予約済み」の PR を見る。予約が残っていると、外した時点で、必須の check が通っている予約の PR を GitHub がマージしうる。2 つを外したときの必須の check は `tests`・`go`、base の最新だけを外したときは `tests`・`go`・`andon/gate` である。gate が判定し直す前に入れたくない PR は、外す前に予約を外す（`gh pr merge <n> --disable-auto`）。外したあと、dispatcher は自分でマージする approve（列で取り込みを待つもの）を次の巡で gate に回し直させる（`internal/issue/merge.go` の `guardLost`。働かない repo では取り込みが打たれないので、回し直さないと PR は動かない）。

**戻す**（オーナー）: 外す前の形に戻す。2 つを持つ形へ戻すときは、手は「入れる」と同じで、入れる前に確かめることも同じである。印だけを持つ形（andon の repo の今の形）へ戻すときは、「入れる」の jq の式を使わない（base の最新が入り直し、仕組みが働き直す）。外す前の控えをそのまま戻す: `jq '{name,target,enforcement,conditions,bypass_actors,rules}' "${TMPDIR:-/tmp}/ruleset-before.json" | gh api -X PUT "repos/$repo/rulesets/$id" --input -`。入れる前に確かめることは同じである。

- **通ったら見えるもの**: 次の command で、`strict_required_status_checks_policy` が `true`（外したあとは `false`）で、必須の check に `andon/gate` が在る（2 つを外したあとは無い。base の最新だけを外したあとは在る）。入れたあとに gate が判定した課題の記録（`issues/<id>/library/gate/<head>.json`）に `"reserve_update": true` が出る。判定の前の PR では、マージの欄が `andon/gate` を待つと出て押せない。

  ```bash
  gh api "repos/<owner>/<repo>/rules/branches/main" --jq '.[]|select(.type=="required_status_checks")|.parameters'
  ```

- **落ちたら見る所**: `gh api -X PUT` が 403・404 — ruleset を変えられるのは repo の管理者だけである。オーナーのアカウントで打つ。gate の記録に `reserve_update` が出ない — 上の command で 2 つが揃っているかと、条件表の `merge` が `rebase` でないかを見る。

### PR の Artifacts を読む（preview を有効にする・止める）

gate が判定した PR には、dispatcher が PR の Artifacts に「検証」と「レビュー」を出す（[ADR-0085](adr/0085-pr-artifacts.md)。[dispatcher.md](dispatcher.md) §2.19）。PR の本文はそのままで、Artifacts は足すだけ。出せなくても判定・マージ・片付けは止まらない。

- **読む**: Artifacts は GitHub の public preview で、利用者ごとの設定で有効にする（有効にする場所は GitHub の public preview の案内に従う。この文書は手順を写さない）。有効にした人の PR の画面にだけ Artifacts のタブが出る。有効にしていない人には見えないが、PR の本文だけで読める。
- **止める**: プロジェクトごとに、オーナーが `projects/<slug>/project.json` に `"pr_artifacts": false` を書いて commit する（[contract.md](contract.md) §11）。書いていなければ出す。`project.json` が読めない間も出さない。
- **確かめる**: 何を出したかは課題の `library/artifacts/published.json`（[contract.md](contract.md) §32）。出す中身は `andon issue publish <id> --dry-run` で、送らずに見られる。手で `andon issue publish <id>` を打てば、いちばん新しい gate の記録の head に出し直す。
- **出せなかったとき**: dispatcher のログ（`hc read dispatcher`）に 1 行出る。同じ head は 3 回まで打ち直し、通知も問いも出さない。

## 11. dispatcher の確かめ

```bash
hc get dispatcher ; hc read dispatcher                       # 見回りの記録
jq . ~/.local/state/andon/dispatcher/andon.json 2>/dev/null   # 控え（<プロジェクトの slug>.json）
```

控えは `~/.local/state/andon/dispatcher/<プロジェクト名>.json`（`XDG_STATE_HOME` があればその下）。待ちの通知は `pending`、フックで渡したものは `hook` に残る。通知は kanban と端末の状態から拾う（[dispatcher.md](dispatcher.md) §2.2・§2.3）。**通ったら見えるもの**: 10 の流れの各段（`review`・`ready`・`gate`・`merged`）が、Chief of Staff に `<news>` として1通にまとまって届く。

### 課題 1 件の流れを見る（`andon issue trace`）

役の起動は、Claude Code と Codex のトレースとログを、セルの中の受け口（`andon otel serve`。`127.0.0.1:4318`）へ送る。受け口は `~/.local/state/andon/otel/<プロジェクト名>/` に課題ごとに書く（[contract.md](contract.md) §30。[ADR-0060](adr/0060-otel-trace.md)）。`andon issue trace <id>` は、kanban の記録から導いた段（列・起動・走らせた command・問い・レビュー・gate・端末が死んでいた間・マージ・依頼書に載った wiki のページ・知識の欠けの申告）と、その下のハーネスの記録を、課題 1 件の木にして出す。レビュアーの課題の起動と記録は、レビューの段の下に入る。読むだけで、何も書かない。

```bash
cd /workspace/projects/andon
andon issue trace A-0012          # 人が読む表。段と起動と、プロンプト 1 つ分までを 1 行ずつ
andon issue trace A-0012 --json   # 木の全部（モデルの呼び出しとツールの span まで）
andon issue trace A-0012 --otlp >/tmp/A-0012.otlp.jsonl   # 閲覧器に読ませる 1 本のトレース
```

- **通ったら見えるもの**: 表の最後に、課題ごとに `ハーネスの記録: <id> span N 件` が出る。受け口が止まっていた・送らない設定だった課題や、寿命で記録が消えた課題は、段だけが出て `ハーネスの記録が無い: <id>（置き場に issues/<id>/traces.jsonl が無い）` の 1 行が出る（終了コードは 0）。ファイルはあるが span が 1 つも無いときは `ハーネスの記録が 0 件`、権限などで読めないときは `ハーネスの記録が読めない` と出し、無いのと分ける。
- **プロンプト 1 つ分の区切り**: Claude Code は根の span `claude_code.interaction` を、Codex はターンの根の span `turn/start` を、プロンプト 1 つ分として表の 1 行に出す。Codex の `turn/start` は要求を受けた間だけの span なので、表の長さはその下のターンの span の最後の終わりまでにする。ターンの span のうち親がまだ届いていないもの（ターンの途中か、端末が落ちて閉じなかったターン）があれば、そのプロンプトの長さは `続いている` と出る。Codex の端末が一時のスレッドで自分で打つターン（`rpc.request_id` が `temporary-` で始まる）と、ターンの外の根（`session_loop` など）は、プロンプトに数えず `プロンプトの外の span の根 N 個` の 1 行にまとめる。
- **トークン**: Claude Code はモデルの呼び出し（`claude_code.llm_request`）ごとのトークンを、Codex はターンの span（`session_task.turn`）の `codex.turn.token_usage.*` を、起動とプロンプト 1 つ分の数えに足す。Codex の入力は、`input_tokens` からキャッシュの読み（`cached_input_tokens`）と書き（`cache_write_input_tokens`）を引いた残りで、出力は推論の出力を含む。Codex のプロンプトの行はモデルの呼び出しとツールを数えないので、`span N 個・トークン 入力 … 出力 … キャッシュ読み … 書き …` と出る。
- **閲覧器で開く**: 閲覧器は常設しない（決めたこと 22）。見たいときだけ、1 行で開く:

  ```bash
  andon issue trace A-0012 --open
  ```

  `--otlp` と同じトレースを一時のフォルダに書き、端末の閲覧器 `otel-tui` で開く。otel-tui は、andon が決めたバージョンを aqua で取る。aqua の設定は andon のキャッシュの置き場（`~/.cache/andon/otel-tui/`。`XDG_CACHE_HOME` があればその下）に書き、セルの `local/aqua.yaml` とイメージの aqua.yaml には書かない。aqua は Git の root の policy を渡した設定ファイルのフォルダから探すので、そのままでは repo の外のキャッシュの設定に効かない。そこで `AQUA_POLICY_CONFIG` が空なら、打った所の Git の root の policy（`aqua-policy.yaml`・`.aqua-policy.yaml`・`aqua/aqua-policy.yaml`・`.aqua/aqua-policy.yaml` の最初に在るもの）を `AQUA_POLICY_CONFIG` で aqua に渡す。`AQUA_POLICY_CONFIG` があれば足さない（aqua は policy のどれか 1 つが許せば通すので、足すと緩くなる）。標準の登録簿の ref は、aqua に渡す policy に合わせる。policy が範囲で書いていれば、セルの aqua の設定の ref のうち範囲を満たすものを使い、満たす ref が無ければ取りに行かずに止まる。checksum を取りに行くのは初回と設定が変わったときだけで、取ったものは aqua の置き場に残る。aqua が無いセルでだけ、PATH の otel-tui を開く。otel-tui は 1 MiB を超える 1 行を読まないので、`--open` は同じトレースの span を 512 KiB ほどの行に分けて書く（`--otlp` の出力は 1 行のまま）。1 つで 1 MiB を超える span は画面に出ないので、その数を 1 行出す。OTLP の口は `127.0.0.1` の空いたポートに限り、受け口の 4318 とぶつけない。
  課題 1 件が 1 本のトレースとして開く。根の span が課題で、その下に段、起動、プロンプト 1 つ分（`claude_code.interaction` か Codex の `turn/start`）、モデルの呼び出しとツールの順に入る。トレースの id は課題から決まるので、同じ課題を何度出しても同じ id になる。見終わったら、トレースの木を開いていれば Esc で一覧に戻り、Ctrl-C で閉じる（木の画面では Ctrl-C が効かない）。端末を閉じても閲覧器は終わる。どちらでも一時のフォルダを消し、何も常駐しない。otel-tui も aqua も無い、aqua の設定が読めない、checksum が取れない、otel-tui が落ちた、のときは理由を 1 行出して終了コード 1 で終わる。
- **送るのを止める**: `project.json` に `"otel": {"enabled": false}` を書き、オーナーの名前で commit する（[contract.md](contract.md) §11）。そのあと起動した役から送らない。動いている役は、起動し直すまで送り続ける。受け口は止めなくてよい（送り手がいなければ何も書かない）。`project.json` が無い・読めないときも送らない。
- **寿命**: 生の記録は、最後に書いてから 30 日で消え、プロジェクトの合計が 10 GB を超えたら古いものから消える。片付けは dispatcher が 1 日に 1 回走らせる（[dispatcher.md](dispatcher.md) §2.14）。日数と上限は `project.json` の `otel` の `days`・`max_gb` で替える。消えた課題は、`andon issue trace` で段だけが出る。
- **落ちたら見る所**: 記録が無い — `curl -s 127.0.0.1:4318/` が `andon-otel` を返すか（受け口が動いているか）、その起動の記録（`issues/<id>/library/launches.jsonl`）の `command` に `andon otel env` があるか（この仕組みの前の template で起動した役は送らない）。記録を捨てた数は受け口の標準エラー（`andon.project` の無い記録などは書かずに捨てる）。表の最後の `読めずに飛ばした記録` は、書く途中で切れた行や形の違う記録で、ほかの行は読んでいる。

### 前の名前の係から移す（courier → dispatcher）

常駐の係は 2026-11-06 に名前を dispatcher に改めた（[decisions.md](decisions.md)・[ADR-0002](adr/0002-herdr-spaces.md) 決めたこと 22）。前の名前を読む互換は無い。前のバージョンのセルを上げるときは次のとおり。

1. **上げる前に**: `status: review` の課題と、レビュアーが動いている（`review_request` を出した）課題が無いときに上げる。あれば片付くのを待つ（理由は 3）。
2. **image を上げて起動する**（`rebuild`）。boot が前の係の端末（名前もラベルも `courier`・`role=courier`）を片付けて（keep を外して kill・rm）、`dispatcher` を起動する。片付けるのは前に出ているものが前の係（`andon courier`）か引数の無いシェル（作り直しで戻った中身）のときだけで、起動のログに `前のバージョンの係の端末 <address>（courier）を片付けた` と `dispatcher を起動した` が出る。前に出ているものが取れないあいだ（作り直しの直後）は取れるまで最大 5 秒読み直し、それでも取れなければ、それ以外（オーナーが中で何か動かしている）と同じく触らずに `… なので触らない` と書き、片付けに失敗したとき（`hc keep`・`kill`・`rm` が落ちた）も含めて、**その起動では dispatcher を起動しない**（前の係が動いたままだと二重に回る。ログに `dispatcher は起動しない` が出る）。オーナーが `hc kill <address>` で片付けてから `andon boot` を打ち直す。ほかの端末には触らない。前の tab `andon-<x>-courier` は端末が無くなれば App から消える。
3. **控えの置き場が替わる**: `~/.local/state/andon/courier/` は読まない。新しい `~/.local/state/andon/dispatcher/` に控えが無いので、どの kanban も**初めて見る kanban**として扱われる（[dispatcher.md](dispatcher.md) §2.1）:
   - 止まっていた間の出来事（報告・問い・止まり）は通知にしない。最初の見回りは位置を控えるだけ。Chief of Staff は起動したときと同じく kanban を自分で読む（`kanban list`）。
   - `doing` の課題の今の `review_request` は拾う。前の係が同じ commit のレビュアーの子課題を作っていれば、それを引き継いで二重に起動しない（起動した回として控える）。ただしその子課題は作成の `by` が前の名前（`terminal:courier`）なので、**gate はそのレビューを数えない**。同じ commit のまま頼み直しても、引き継いだ回なので起動し直さない。担当に**新しい commit を push してから、次の回として**頼み直させる（直すものが無ければ `git commit --allow-empty`。同じ回の番号ではレビュアーの detached worktree の置き場がぶつかる。上限を超えれば Chief of Staff が `review_rounds` を上げる）。commit が変われば新しい回として dispatcher がレビュアーを起動し、作成の `by` は `terminal:dispatcher` になる（Chief of Staff が担当に `hc send` で頼む）。1 で待つのはこのためで、待てるなら待つ。
   - すでに `status: review` の課題は gate を回さない（初めて見た `review` の行は控えるだけ）。担当に `review` へ入り直させる（`kanban start <id>` で `doing` に戻してから `andon issue submit`）か、オーナーが PR を見てマージし Chief of Staff が `andon issue finish`。
   - 最初のメッセージの送り直し（`first_message.sent=false`）は2回目の見回りから。
4. **オーナーの手元**: App の名前付け mod を入れ直す（`bin/bootstrap host-install --replace`。この頃に置いた mod には写しが無いので、ふつうの `host-install` では残る。§4 の「バージョンを上げるとき」）。入れ直すまで、新しい tab は名前が付かない。
5. **片付け**: 2 と 3 を確かめたら、前の控え `~/.local/state/andon/courier/` を消してよい（読む者はいない）。

## 12. 実測する（P6b と ADR-0001 S4）

本物の Claude Code でしか確かめられないもの。**見る場所**を書く。落ちたら直しの課題にする。

### ADR-0001 S4: 担当1つの最初の turn

[adr/0001-skills-distribution.md](adr/0001-skills-distribution.md) の受け入れ条件 3。10 の担当（`--plugin-dir /opt/andon` と `--append-system-prompt-file …/worker/SKILL.md` で起動する）を、**最初の turn が終わる前に** `hc read andon-a-0001` で見る。

- 最初のメッセージに「先に SKILL.md を読む」の行が無いのに、担当が skill の決まりどおり動く（`kanban show <id>` で `doing` を見て `kanban start` を打たず、依頼書を読んで計画に進む）。
- `/andon:worker` の名で skill を持つ（担当の画面で `/` を打って候補を見る）。
- `ANDON_HOME=<checkout>/package` で起動した担当（開発中の回避の口）は、checkout の plugin と skill が入る（`hc templates` の本文の `/opt/andon` が `ANDON_HOME` に置き換わっている）。
- 落ちたら: boot の生成（5 の `~/.agents/skills`・template の本文）、`package/.claude-plugin/plugin.json`、template の `command`（`--plugin-dir`・`--append-system-prompt-file`）。

### P6b: フックの4つ（[dispatcher.md](dispatcher.md) §3・§4・§5）

| 見ること | どう起動するか | どこで見るか |
|---|---|---|
| **Stop の block** — turn 中の通知が、Stop で続きの turn として届く | Chief of Staff が長めの turn にいる間に、担当を `kanban review` させて通知を積む | Chief of Staff の画面で、turn の終わりに自動で次の turn が始まり `<news>` を読む。控えの `hook` に渡した turn。担当側: `doing` で報告も問いも無いまま止まろうとすると block（`stop-check` の控え `~/.local/state/andon/stop-check/<slug>-<id>.json`） |
| **additionalContext** — オーナーが送信したとき、待ちがコンテキストに添えられる | 通知が積まれている間に、オーナーが何か送る | Chief of Staff に「いま添えられた通知を言って」と聞く。待ちが無くても `<delegation project="…">` が毎回添えられる |
| **待ち役** — 離席中は Stop の `asyncRewake` のフックが合図で起動する（入力欄へは打たない） | Chief of Staff をターンの終わりで待たせ、入力欄に書きかけを置いたまま、担当に報告を書かせて通知を積む | 数秒で Chief of Staff に新しいターンが始まり（画面は「Stop hook feedback」）、何も書かずに終わったあと、その Stop で `<news>` が1回だけ届く。**書きかけは入力欄にそのまま残る**。dispatcher の端末（`hc read dispatcher`）から Chief of Staff への `hc send` が無い（dispatcher.md §4） |
| **Esc のあとの届け直し** — 渡した turn を中断したら1回だけ届け直す | `<news>` を渡された turn を Esc で止める | 次の turn で同じ通知が**1回だけ**もう一度届く（控えの `hook` から消えるまで）。2回以上届くなら落ち |

落ちたら: `/etc/claude-code/managed-settings.json` の `hooks`（`/opt/andon/hooks/stop`・`stop-wait`・`stop-failure`・`user-prompt-submit`）が付いているか。フックは落ちたら通す作りなので、**フックが何も出さない**ときは、`andon dispatcher drain` を手で打って出力を見る。

## 13. §5.1 の確かめ方への対応表

[design.md](design.md) §5.1 の 1〜6 を、どの段で・何で確かめるか。

| # | 確かめること | どの段 | 何で見るか |
|---|---|---|---|
| 1 | セルがパッケージから立つ | 2・3・5・6 | セルの repo にパッケージのファイルが無い（`ls ~/src/home-cell`。`Dockerfile` は `FROM` ＋ 2行）。5 の確かめが全部通る。6 のログインがセルの中で済む |
| 2 | 1本流れる | 10 | `kanban show <id>` の `status` が `done`。`issues/<id>/log.jsonl` に `doing` → `review` → `done`。`issues/<id>/library/gate/<head sha>.json` の決定が approve。PR が `MERGED`（`gh pr view <n> --json state`）。担当の端末が片付いた（`hc ls`・`git worktree list`） |
| 3 | オーナーが触っていない | 10 | `andon metrics show --since <依頼書の日付> --until <マージの日付> --json`（`projects/andon/` で打つ。日付は UTC）の `efficiency.human_touches.total` が 0 で、`jq '.prs[] \| select(.issue == "<id>")'` の行が `auto: true`（dispatcher がマージした。[ADR-0049](adr/0049-owner-touches-by-kind.md)）。PR の行の `human_touches` はその課題のマージと問いへの答えしか数えず、問いの無いオーナーの課題の片付けやほかの課題の問いへのオーナーの答えが入らないので、期間の合計で見る。`log.jsonl` の `by` では見分けない（オーナーの操作も Chief of Staff や dispatcher の端末の行として残る）。Chief of Staff の turn が「依頼を受ける」と「結果を見る」の2つだけ（`hc read andon-cos`） |
| 4 | 流れたのは Andon 自身の変更 | 10 | PR の repo が `<owner>/andon`（`gh pr view <n> --json url`）。レベル A か B（gate の記録の `tier`） |
| 5 | 自分をテストできる | 7・10 | セルの中で `cd /workspace/.ghq/github.com/<owner>/andon && for f in tests/*.sh; do bash "$f" </dev/null; done` が green（Go・docker は repo の `mise.toml`・環境の備品に依る。`tests/image.sh` は docker が無ければ SKIP） |
| 6 | 仮設は止まっていない | （ホスト・仮設側） | 仮設のセルの kanban と端末に異常が無い（`kanban lint`・`hc ls`）。仮設のプロジェクトが、Andon のセルができるまで Andon の仕事を持っている。このセルの側では何もしない |

数える指標（design.md §5.1 の最後）の最初の1回は、10 の記録から数える: オーナーのマージ・判断の答え・問いの無いオーナーの課題の数（介在回数。[ADR-0049](adr/0049-owner-touches-by-kind.md)）・依頼書からマージまでの時間・gate の `fix`＋`needs_human` の数。数えるのは `andon metrics show --since <日付> --until <日付>`（`projects/andon/` で打つ。読むだけ。`--json` は [contract.md](contract.md) §13 の形）。

## 14. バージョンを切る

バージョンごとの変更と「上げるときにすること」は [CHANGELOG.md](../CHANGELOG.md) に書く。**書くのはバージョンを切るときだけ**で、PR ごとには触らない（全部の PR がバージョンと CHANGELOG を触るとぶつかるので、その形は持たない。[design.md](design.md) §3.3）。

1. **CHANGELOG の節を足す PR**: 一番上に `## vX.Y.Z — 日付` を足す。前のバージョンからの範囲は `git log <前のバージョン>..origin/main`。各バージョンに「変わったこと」（オーナーの目に効くもの。PR の番号と ADR へのリンクで遡れるように）と「上げるときにすること」（手作業・互換が無いこと・この手順書の節への参照）。
   「上げるときにすること」に前のバージョンへ戻す手順を書くときは、前のバージョンが厳しく読む形まで洗う。新しい種類だけでなく、既にある `report.json`・通知に足した欄も数える。
   `package/host/` の雛形（`andon-up`・`herdr-config.toml`・`ssh_config`・`cloud-init.yaml`・App の mod とレイアウト・Stream Deck の plugin）を変えても、置き直しは `rebuild` が続けて打つ `host-install` がするので、手順は書かない（[§4 の「バージョンを上げるとき」](#バージョンを上げるとき-部品は-rebuild-で入れ替わる)）。「上げるときにすること」の `host-install` の項に書くのは、オーナーの目に見えて変わる所（mod の画面やキーの変わり方、`keys.json` に足す断片、Stream Deck のキーの置き直し）と、オーナーの手が要るとき（`--replace` を打つ、初めて `host-install` を打つ）だけである（`--replace` を書くのは [ADR-0074](adr/0074-owner-hand-work-batched.md) 決めたこと 5 による）。どちらも無いバージョンは書かない。
   同じ PR で `bash tests/adr-index.sh --write-list` を打ち、ADR の一覧（[adr/README.md](adr/README.md)）を作り直す。ADR の PR は一覧に触らないので、一覧はこのときだけ新しくなる。打ち忘れると、`tests/adr-index.sh` が一覧の見出しのバージョンと CHANGELOG の一番上のバージョンの違いで落ちる（[ADR-0055](adr/0055-adr-prs-without-conflicts.md)）。
   v0.0.x の間は、CHANGELOG の「未リリース」の節を、バージョンを切ったあとも「（まだ無い）」だけの空の節で残す（v0.0.12 のタグの時点の `CHANGELOG.md` がこの形）。
2. **マージ**（オーナーか Chief of Staff）。
   v0.1.0 を切る前に、v0.0.x の間だけと決めた決定を見直す（[ADR-0039](adr/0039-retro-scale-with-flow.md) 決めたこと 15。skill の自動マージと、振り返りが自分自身を直せること。[ADR-0041](adr/0041-delegation-cap-out-of-command.md) 決めたこと 11。Andon を開発するセルの条件表で、`AGENTS.md`・`package/environment.md`・`package/writing.md`・テンプレート・モデルの規則と控えと対応表を B に下げた上書き。[タグを Chief of Staff が打つ決定](decisions/2026-11-22-v0-0-x-tag-by-chief-of-staff.md)。決め直すのはオーナー）。
3. **annotated tag**: v0.0.x の間は、Andon を開発するセルの Chief of Staff が打つ（[決定](decisions/2026-11-22-v0-0-x-tag-by-chief-of-staff.md)）。v0.1.0 からの打ち手は、2 の見直しでオーナーが決める。答えを受けるまで v0.1.0 のタグは打たない。
   1. 節の PR のマージ commit が `origin/main` にあり、その commit の main の `go`・`model`・`tests` の 3 つが通ったことを確かめる（`gh run list --branch main --commit <commit の 40 桁>`）。
   2. `git log --oneline <前のタグ>..<commit の 40 桁>` を節と突き合わせる。main の ruleset は base の最新を求めない（2026-12-08 から）ので、節の PR は base が古いままでもマージでき、節を書いたあとに入った PR が混ざる。節に無い PR があればタグを打たず、節に足す PR を先に入れて、そのマージ commit で 1 からやり直す。
   3. `git tag -a vX.Y.Z -m "vX.Y.Z: <一行>" <commit の 40 桁>` を打ち、`git push origin refs/tags/vX.Y.Z` でその名前だけを push する。既にあるタグは動かさない・消さない。
   4. tag の push で動く release の job が GHCR に image を出す（[image.md](image.md) の「CI と配布」）。job の終わりまで見て、結果をオーナーに知らせる。
