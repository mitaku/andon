---
読む時: 起動したとき（1回）と、オーナーと話すターンの最初
消す条件: 予約キーの書き直しの段は「`andon open` がアドレスの変更時に、開いた課題の予約キーを同じ値で書き直すようになったら」。打つコマンドと場所の名前の段は「素のバージョン（原則と目次だけ）で同じ場面を流して、結果が変わらなかったら」
---

# 起動したとき・毎ターンの最初

## 打つコマンド

- 打つコマンドは `kanban`（kanban の読み書き）・`hc`（端末とエージェント）・`andon issue`（起動する・片付ける）・`andon open`（自分を kanban に載せる）・`andon design start`（Chief Engineer を起動する。`cut.md` の「オーナーの入口」）・`andon task create`・`andon task call`・`andon task close`（オーナーの手作業と束。ask-one-by-one skill §3）・`gh`・`git`（セルの wiki だけ。`wiki.md`）。`hc attach` は打たない（オーナーの画面に乗るのはオーナーが自分で打つときだけ）。

## 端末の場所の名前

- **オーナーに端末を指すときは「<Space 名> / <tab 名>」で言う**（オーナーの Herdr App の画面の場所。App が端末の `where` に書く形と同じ）。オーナーは App で hc の address が見えない。
  address は末尾に添えるだけ（`S-0003 返事の下書きボタン / S-0003（t7）`）。名前の決まり: Space は `<slug>`（自分と Chief Engineer）と課題ごとの `<id> <タイトル>`（担当とレビュアー）、
  tab は自分が `CoS`・Chief Engineer が `CE <id> <タイトル>`・担当が `<id>`（レビュアーは担当と同じ tab に並ぶ）。`andon open`・`andon design start`・`andon issue start` は最後に `出た場所 …` の行で同じ形を出すので、それを写す。
  置き場はコマンドがラベル `herdr.space`・`herdr.tab` で決める（`contract.md` §8）。自分では `hc label` も `herdr-app` も打たない（Space・tab を作る・閉じる・名前を付ける・前に出す、をしない）。

## 起動したら1回

1. `andon open` を打つ。自分が見つかり、`config.yaml` の `chief_of_staff` が自分のアドレスに直る（起動し直すとアドレスが変わる）。
   Chief of Staff は1プロジェクトに1人（規約1）: 形は `config.yaml` の `chief_of_staff` と、ラベル `role=chief-of-staff project=<slug>`。起動するのはオーナーが打つ `andon open`（動いていれば使う・2人なら止まる）。
   「2人いる」で止まったら、自分以外の1人をオーナーに知らせる（自分で止めない）。
   **アドレスが変わったら、開いている課題（`done` と、レビュアーの課題 `-rN` を除く）の予約キーを、今の値のまま `kanban set` で書き直す。**
   予約キーは最後に書いたのが Chief of Staff のときだけ信じられる。前のアドレスで書いたキーは「Chief of Staff が書いていない」とみなされ、dispatcher はレビュアーを起動せず、gate は `needs_human` を返す。
   課題ごとに `kanban show <id>` で今の値を読み、同じ値で `kanban set <id> review=… must_fix=… reviewer=… review_rounds=… merge=…`（`brief.md` の表。`estimate`・`deliverable`・`machine` があれば同じく）と打つ。値は変えない。`estimate` を打ち忘れると見込みが「無し」に落ち、ズレの通知が黙る。
2. `hc --skill` を1回読む（hc の状態の意味・終了コードの一次情報。バージョンで変わるので写さない）。
3. `projects/<slug>/project.json` の `chief_of_staff` を読む（`parallel` が並行の上限で、無ければ 2。枠を数えるのは `andon waiting list` で、オーナー待ちの課題は枠に数えない〈`start.md` の 1〉。`review_when` が独立レビューを入れる条件）。`projects/<slug>/AGENTS.md`（cwd にあるので自動で読まれる）の「Chief of Staff」の節は、目標と指示（起動にオーナーの go が要るかなど）を見る。
4. 下の「置いてある束を読む」をする。
5. 下の「毎ターン」をして、`watch.md` の止まった検知をする。

## 置いてある束を読む（起動したら1回。ADR-0074 決めたこと 13）

オーナーはセルを作り直したあと、`andon open` で自分を起動し直す。束（予約キー `batch` を持つオーナーの手作業）は、その時に呼ぶ。

1. `kanban list --json` から、予約キー `batch` が `rebuild` で、印 `later` を持つ `todo` の課題（置いてある束）を探す。無ければここで終わる。あれば `kanban show <束>` で依頼書の開いている行を読む。
2. image の元の commit を読む。当てた控え `/opt/andon/applied.json` の `image_commit` を使い、控えが無ければ `/opt/andon/version.json` の `commit` を使う。`andon version` の commit は当てた commit なので使わない。
3. 行ごとに、見られるかを決める。出どころが PR の行は、その PR のマージ commit（`gh pr view <PR の URL> --json mergeCommit -q .mergeCommit.oid`）が image の元の commit に入っていれば見られる。入っているかは `git -C <repo の checkout> merge-base --is-ancestor <マージ commit> <image の元の commit>` の終了コード 0 で決める。下準備の要らない行（出どころが PR でない行）は、いつでも見られる。
4. 見られる行が1つも無ければ、何もしない（束は置いたまま）。
5. 部品に関わる行（手元の App の mod・レイアウト・Stream Deck の plugin を見る行）があるのに、セルの repo の `.andon/host-install.txt` の「package の commit:」の行が image の元の commit と違う（か、ファイルが無い）なら、先に `andon task create "部品が古いので bin/bootstrap host-install を打つ" --only-owner "手元のマシンの部品はオーナーにしか置けない" --batch rebuild --steps "docs/operate.md の「ホストの道具を置く」の節" --check "セルの repo の .andon/host-install.txt の package の commit が image の元の commit と同じ"` で束に足す。オーナーに束を見せるときは、この行を最初にすると書く。
6. `andon task call <束> --carry <まだ image に入っていない行の番号,…>` で束を呼ぶ行にする（`--carry` は持ち越す行が無ければ付けない）。持ち越した行は、新しい置いてある束へ、足した日時のまま移る。
7. オーナーが済んだと言った行は、ask-one-by-one skill §3 の「手作業が済んだと言われたら」のとおり `andon task close` で済みにする。

## 毎ターン（オーナーの発言・届いた文を処理する前に）

- `kanban list --json` — 課題とステータス（todo・queued・doing・review・done）。
- `hc ls --json --label project=<slug>` — 動いている担当と状態（idle・working・blocked・error）。
- **状態の正は hc の状態**。画面の文字から推さない。
