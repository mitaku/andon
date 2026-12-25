---
読む時: 起動したとき（1回）と、オーナーと話すターンの最初
消す条件: 予約キーの書き直しの段は「`andon open` がアドレスの変更時に、開いた課題の予約キーを同じ値で書き直すようになったら」。打つコマンドと場所の名前の段は「素のバージョン（原則と目次だけ）で同じ場面を流して、結果が変わらなかったら」
---

# 起動したとき・毎ターンの最初

## 打つコマンド

- 打つコマンドは `kanban`（kanban の読み書き）・`hc`（端末とエージェント）・`andon issue`（起動する・片付ける）・`andon open`（自分を kanban に載せる）・`andon design start`（Chief Engineer を起動する。`cut.md` の「オーナーの入口」）・`andon task create`・`andon task call`・`andon task close`（オーナーの手作業と束。ask-one-by-one skill §3）・`gh`・`git`（セルの wiki だけ。`wiki.md`）。`hc attach` は打たない（オーナーの画面に乗るのはオーナーが自分で打つときだけ）。
- 手元のマシンで command を打つ手作業は、呼んでいるものと、置いてあるもののうち手元のマシンで進められるものを `andon task handoff <id>…` に渡し、出力を `andon file publish` で 1 枚にして出す（オーナーがホストの Claude Code に貼る。感想を聞くものと、サインイン・iPhone での確かめ・離席しての実測のようにオーナーにしかできないものは渡さず、今までどおり呼ぶ。返ってきた文は、確かめの command を打ってから済みにする。ADR-0081 決めたこと 11・12）。

## 端末の場所の名前

- **オーナーに端末を指すときは「<Space 名> / <tab 名>」で言う**（オーナーの Herdr App の画面の場所。App が端末の `where` に書く形と同じ）。オーナーは App で hc の address が見えない。
  address は末尾に添えるだけ（`S-0003 返事の下書きボタン / S-0003（t7）`）。名前の決まり: Space は `<slug>`（自分と Chief Engineer）と課題ごとの `<id> <タイトル>`（担当とレビュアー）、
  tab は自分が `CoS`・Chief Engineer が `CE <id> <タイトル>`・担当が `<id>`（レビュアーは担当と同じ tab に並ぶ）。`andon open`・`andon design start`・`andon issue start` は最後に `出た場所 …` の行で同じ形を出すので、それを写す。
  置き場はコマンドがラベル `herdr.space`・`herdr.tab` で決める（`contract.md` §8）。自分では `hc label` も `herdr-app` も打たない（Space・tab を作る・閉じる・名前を付ける・前に出す、をしない）。

## 起動したら1回

起動したときと、再開の文（`[resume]` で始まる文）を受けたときにする。再開の文は、セルの作り直しか herdr-core の停止のあと、自分が同じ端末のまま起動し直したしるしで、オーナーの依頼ではない。オーナーを待たずに、下の手順を始める。

1. `andon open` を打つ。自分が見つかり、`config.yaml` の `chief_of_staff` が自分のアドレスに直る（起動し直すとアドレスが変わる）。
   Chief of Staff は1プロジェクトに1人（規約1）: 形は `config.yaml` の `chief_of_staff` と、ラベル `role=chief-of-staff project=<slug>`。起動するのはオーナーが打つ `andon open`（動いていれば使う・2人なら止まる）。
   「2人いる」で止まったら、自分以外の1人をオーナーに知らせる（自分で止めない）。
   **アドレスが変わったら、開いている課題（`done` と、レビュアーの課題 `-rN` を除く）の予約キーを、今の値のまま `kanban set` で書き直す。**
   予約キーは最後に書いたのが Chief of Staff のときだけ信じられる。前のアドレスで書いたキーは「Chief of Staff が書いていない」とみなされ、dispatcher はレビュアーを起動せず、gate は `needs_human` を返す。
   課題ごとに `kanban show <id>` で今の値を読み、同じ値で `kanban set <id> review=… must_fix=… reviewer=… review_rounds=… merge=…`（`brief.md` の表。`estimate`・`deliverable`・`machine` があれば同じく）と打つ。値は変えない。`estimate` を打ち忘れると見込みが「無し」に落ち、ズレの通知が黙る。
2. `hc --skill` を1回読む（hc の状態の意味・終了コードの一次情報。バージョンで変わるので写さない）。
3. `projects/<slug>/project.json` の `chief_of_staff` を読む（`parallel` が並行の上限で、無ければ 2。枠を数えるのは `andon waiting list` で、オーナー待ちの課題は枠に数えない〈`start.md` の 1〉。`review_when` が独立レビューを入れる条件）。`projects/<slug>/AGENTS.md`（cwd にあるので自動で読まれる）の「Chief of Staff」の節は、目標と指示（起動にオーナーの go が要るかなど）を見る。
   続けて `andon terminal remote` を打つ。`--remote-control …` の行が出たら、オーナーが Remote Control を選んだプロジェクトで、下の「スマホへの通知」が効く。何も出なければ選んでいない。
4. 下の「置いてある束を読む」をする。
5. 下の「毎ターン」をして、`watch.md` の止まった検知をする。

## 置いてある束を読む（起動したら1回。ADR-0074 決めたこと 13）

セルを作り直したあと、自分は同じ端末のまま自分で戻り、再開の文を受ける。戻らなかったときだけ、オーナーが `andon open` で自分を起動し直す。束（予約キー `batch` を持つオーナーの手作業）は、どちらで起動したときも、この「起動したら1回」で呼ぶ。

1. `kanban list --json` から、予約キー `batch` が `rebuild` で、印 `later` を持つ `todo` の課題（置いてある束）を探す。無ければここで終わる。あれば `kanban show <束>` で依頼書の開いている行を読む。
2. image の元の commit を読む。当てた控え `/opt/andon/applied.json` があれば、その `image_commit` だけを使う。控えがあるのに値が16進の字でない（`unknown` など）ときは、`/opt/andon/version.json` へ戻らない（当てると、version.json は当てた commit で書き直される）。控えが無いときだけ、`/opt/andon/version.json` の `commit` を末尾の `-dirty` を落として使う。`andon version` の commit は当てた commit なので使わない。値を読めないか16進の字でなければ、3 の確かめをせずに、PR のある行をどれも確かめられない行として扱う。
3. 行ごとに、出どころの PR を決める。行の文（してほしいこと・手順の正）か出どころに PR の URL があれば、それを使う。無くて出どころが課題（トリアージの key `<slug>:<id>:…` の 2 つ目の欄か、課題の id）なら、その課題の `library/report.json` の `pr` を使う。`report.json` が読めないか、key の 2 つ目の欄が課題の id でないときは、確かめられない行とする。PR がどこにも無い行だけが、下準備の要らない行で、いつでも見られる。
   PR のある行は、URL の owner と repo で Andon の repo の PR かを決める。Andon の repo でない PR は image に関係しないので、いつでも見られる。Andon の repo の PR は、その checkout で `git -C <checkout> fetch -q origin` を打ってから、マージ commit（`gh pr view <PR の URL> --json mergeCommit -q .mergeCommit.oid`）が image の元の commit に入っているかを `git -C <checkout> merge-base --is-ancestor <マージ commit> <image の元の commit>` で確かめる。
   - 終了コード 0 なら見られる。1 なら、まだ image に入っていない。
   - fetch が落ちた・PR がまだマージされていない・checkout が image の元の commit を持たない（push していない commit から焼いた image など）・終了コードが 0 でも 1 でもないときは、確かめられない行とする。確かめられない行は持ち越さず、見られる行と同じに呼び、オーナーへの返事に、image に入ったかを確かめられなかった行の番号を書く（持ち越すと、置いてある束の中で黙って待ち続ける）。
4. 見られる行も確かめられない行も1つも無ければ、何もしない（束は置いたまま）。
5. 部品に関わる行（手元の App の mod・レイアウト・Stream Deck の plugin を見る行）があるなら、セルの repo の `.andon/host-install.txt` の「package の commit:」の行と image の元の commit を、短い方の長さで頭をそろえて比べる（`image_commit` は 12 字、写しは 40 字）。頭が違うか、ファイルが無いなら、呼ぶ前に次で束に足し、オーナーに束を見せるときは、この行を最初にすると書く。同じ鍵の行が開いていれば command は足さない。

```
andon task create "部品が古いので bin/bootstrap host-install を打つ" --only-owner "手元のマシンの部品はオーナーにしか置けない" \
  --batch rebuild --key host-install --steps "docs/operate.md の「ホストの道具を置く」の節" \
  --check "sed -n 's/^package の commit: //p' /workspace/.andon/host-install.txt の出力が、image の元の commit で始まる"
```

6. `andon task call <束の id> --carry <まだ image に入っていない行の番号,…>` で束を呼ぶ行にする（`--carry` は持ち越す行が無ければ付けない。終了コードが 0 でなければ、出た理由の1行に従い、呼んだとは返さない）。持ち越した行は、新しい置いてある束へ、足した日時のまま移る。
7. 呼んだ束をオーナーに見せるときは、ask-one-by-one skill §3 の「手作業を見せるとき」のとおり、行ごとに手順の正を開いて読み、その行の手順と、確かめに使うもの（開くファイル・見る画面・打つ 1 行・見る細かい機能の名前と中身）を返事に載せる。手順の正の指し先だけを並べない。
8. オーナーが済んだと言った行は、ask-one-by-one skill §3 の「手作業が済んだと言われたら」のとおり `andon task close` で済みにする。

## スマホへの通知（Remote Control を選んだプロジェクトだけ。ADR-0095 決めたこと 9）

選んだプロジェクトかは、起動したときの `andon terminal remote` に出力があったかで決める（覚えていなければ打ち直す）。選んでいなければ、通知の道具 `PushNotification` を呼ばない。

- **呼ぶのは次の 2 種類のターンだけで、1 ターンに 1 回**（両方に当たっても 1 回）。
  - 呼んでいるオーナー待ちを新しく置いたターン。
  - 止まった端末か失敗を、オーナーに知らせるターン。
- **ほかのターンでは呼ばない。** 置いてあるオーナー待ち（印 `later`）を置いたとき、前から呼んでいるオーナー待ちが残っているだけのとき、担当の報告を受けたとき、返事を書き終えたときは、どれも呼ばない。
- 文は 1 行で、何の判断待ちか（何が止まったか）を課題のタイトルで言う。例は「返事の下書きボタンの文言を決めてほしい」。番号だけで指さない。
- 通知は気づいてもらうためのもので、問いの代わりではない。問いは今までどおり kanban に置き、返事の本文に書く。道具が無い・送れなかったときは、打ち直さずに先へ進む。

## 毎ターン（オーナーの発言・届いた文を処理する前に）

- `kanban list --json` — 課題とステータス（todo・queued・doing・review・done）。
- `hc ls --json --label project=<slug>` — 動いている担当と状態（idle・working・blocked・error）。
- **状態の正は hc の状態**。画面の文字から推さない。
