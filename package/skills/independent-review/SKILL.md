---
name: independent-review
description: Chief of Staff が、担当の成果（PR の差分）を実装と別ブランドのレビュアーに独立レビューさせるときに読む（kanban のレビュアーの課題）。入れる条件・プロファイルの選び方・dispatcher がレビュアーを起動する形・依頼書の型と結果の宛先・振り分けと周回の上限（担当の工程）を持つ
argument-hint: "[PR の URL か番号]"
---

# independent-review

**担当の成果（PR）を、実装と別ブランドのレビュアーに独立レビューさせる。** 読むのは Chief of Staff。
レビューは担当の工程で、頼むのも指摘を振り分けるのも担当（worker skill の §4）。Chief of Staff は入れるかを決め（依頼書の Settings）、レビュアーは dispatcher が起動する。
レビュアー側の決まりは reviewer skill。

## 1. 入れるか決める

次のどれかに当たれば入れる。

1. 外向きの面に触れる（listen・認証・exec・秘密の扱い）
2. 新しい module を足す
3. テストを除いて約500行を超える
4. オーナーが求めた

**入れる条件はプロジェクトごとに決める**。趣味・個人のプロジェクトでは独立レビューを要らないとしてよく、
その場合の既定は「①か④のときだけ入れる」。決めた条件は `projects/<slug>/project.json` の `chief_of_staff.review_when` に1行1条件で書く（`project.json` はオーナーが書いて commit する）。

Chief of Staff が依頼書を書くときにこの条件で決め、Settings の `Review` に `on` / `off` で書く（既定 `off`）。

`off` でも、PR の差分がレベル B・C なら gate はレビューを求める。担当の `andon issue review-request` と dispatcher は gate と同じ条件で受け、レビュアーを起動する。`andon issue submit` はレビューが無いと断る。
Chief of Staff は `review` を `on` に書き直さない。書き直すのは、レベル A の差分にもレビューを入れたいときだけ。

## 2. プロファイルを選ぶ

- **実装と別ブランド**。レビュアーのプロファイルは `codex-review`（Codex）・`agy-review`（agy で動かす Gemini）・`claude-review`（Claude）。依頼書の Settings の `Reviewer`。
- **既定は規則の値**（contract.md §2 の「レビュアーを選ぶ規則」）。候補は、プロジェクトの並び（`project.json` の `chief_of_staff.reviewers`。オーナーが書く。無ければ `["codex-review"]`）から、担当と同じブランドを除いたもの。規則の値はその先頭:
  - Claude が書いたもの（profile `claude`・`claude-medium`・`sonnet`・`fable`）→ 並びの先頭（並びが無ければ `codex-review`）。
  - Codex が書いたもの（profile `codex`）→ `claude-review`（並びに依らない）。
- `andon issue create` に `review=on` を渡して `reviewer` を渡さなければ、command が規則の値を書く。`reviewer` を渡すのは、既定と違うレビュアーに読ませたい課題だけ。候補に無い値は、`andon issue create` が候補を並べて断る。`andon issue start` が断るのは並びに無い別ブランドの値だけで、担当と同じブランドの値（あとで担当の `profile` を替えた課題）は断らず、gate がそのレビューを数えない。`profile` を替えたら `reviewer` も新しい担当の候補に書き直す。
- オーナーが並びを書き換えても、もう足した課題の `reviewer` は変わらない。書き換えを知ったら、動いている課題（`todo`・`doing`・`review`）の `reviewer` を自分の端末で `kanban set <id> reviewer=<新しい規則の値>` で書き直す。
- 使用量の上限で止まったレビュアーは、dispatcher が候補の順のうち止まったものを除いた先頭へ 1 回だけ付け替える（`docs/dispatcher.md` §2.8）。並びが 1 つだけなら付け替え先が無く、通知 `error` で届く。
- **強さはプロファイルの template が決める**（`/opt/andon/templates/`。`hc templates`）。`codex-review` は gpt-6-luna・effort max、`claude-review` は opus・effort medium。依頼書でモデルや effort を変えない。
- プロファイルは hc の template（`hc templates`）。無ければオーナーに作ってもらうよう頼む。Chief of Staff は作らない。

## 3. レビュアーを起動する（dispatcher）

担当が `andon issue review-request` を打つと、dispatcher が拾ってレビュアーを起動する（回ごとに子課題 `<id>-r<回>` と detached の worktree。起動する条件と手順は `docs/dispatcher.md` §5 の P6a）。**Chief of Staff は起動しない。**
上限を超えた回（`extra: true`）は起動されず、通知 `report` で Chief of Staff に届く。起動するかの決め方は chief-of-staff skill の `playbooks/gate.md` の「上限を超えた回」。
信頼の画面はセルでは出ない。出たら答えずにオーナーへ回す（`chief-of-staff/playbooks/blocked.md`）。codex を初めて使う repo のフックの確認画面もオーナーへ回す。

## 4. 依頼書の型

dispatcher が書く（`internal/dispatcher` の `reviewerBrief`。型を変えるときはそこと、この節を一緒に変える）。レビュアー側の決まりは reviewer skill。要点:

- **plan と担当の報告は見せない**。渡すのは差分と仕様の正（元の課題の依頼書の完了条件・README・docs の該当節）だけ。
- 見てほしいこと（重い順）: 一番怖いところ（外向きの面）・正しさ（並行性・失敗の波及・境界・前のバージョンの形・落ちたあとの起き直し）・仕様と実装の食い違い・テストが主張を本当に検証しているか。
  加えて、画面に触れる差分（条件表の `screen_paths` に当たるファイル）に画面の証拠（PR の画像の添付）が無い・証拠と差分が合わないときは major の指摘にする。
- **1回目は PR 自身の差分だけを見せる**。差分は `gh pr diff`。手元の git で読むなら、起点は merge-base: `git diff <baseRefOid>...<commit>`（点3つ。対象の worktree で打ち、読めなければ `gh pr diff` だけで読む）。
  main の先頭（baseRefOid）との2点の差分 `git diff <baseRefOid>..<commit>` は使わない（空白で並べる形・origin/main との2点も同じ。main に後から入った変更が PR の削除に見える）。
  書く前に、指摘する file が PR の差分にあるかを `gh pr diff <PR> --name-only` で確かめる（名前を変えた file の元のパスは一覧に出ないので、`gh pr diff` の `rename from` のパスも PR の差分に数える）。差分に無い file の変更や削除は PR のものと読ませず、その file を指すなら差分のどの行か・どの完了条件による指摘かを報告に書かせる（課題の前からあった問題は `preexisting: true`）。
- **再レビュー（2回目以降）は前の回からの違いだけを見せる**。前の回の commit が今の commit の祖先なら `git diff <前>..<今>`。
  祖先でない（rebase をまたいだ）なら素の差分は base に入ったほかの変更まで含むので、PR 自身の差分どうしの違い `git range-diff <前の merge-base>..<前> <今の merge-base>..<今>` を見せる（merge-base は PR の base の今の先頭とのもの）。
  range-diff が中身を出さない足した commit は `git show` で、直しを前後ごと読むときは `gh pr diff` で読むよう依頼書に書く。
  dispatcher が祖先か・PR の base を確かめられなければ、素の差分は使わせず、確かめ方と `gh pr diff` を書く。
- **積んだ課題（前の課題の PR の branch の上で起動した課題）の差分は、分かれ目から見せる**。分かれ目は課題の予約キー `stacked_base`（Chief of Staff の端末が書いた値だけを信じる）。
  dispatcher は分かれ目をレビュアーの課題の予約キー `review_base` に控え、依頼書に `git diff <分かれ目>..<commit>` で読むよう書く。`gh pr diff` と PR の base との merge-base からの差分は、前の課題の PR が書き直されると前の課題の古い変更が混ざるので使わせない。
  載せ替えのあとの再レビューは、前の回の起点を前の回のレビュアーの課題の `review_base` に取って range-diff を書く。
- **結果の宛先は元の課題の担当だけ**。Chief of Staff・dispatcher へは送らない（Chief of Staff へは dispatcher が届ける）。

## 5. 振り分け・周回・片付け

振り分けと周回は担当の工程（worker skill の §4）。gate が数えない指摘（`preexisting: true` と、2回目以降の回の critical でない新しい指摘）は contract.md §3。Chief of Staff がするのは次だけ:

- 指摘を中継しない（レビュアーの `hc send` は担当に直接届く）。
- 上限を使い切っても critical / major が残るときの追加の回は、`playbooks/gate.md` の「上限を超えた回」で決める。
- 課題の前からの問題（`preexisting: true`）を直すかは、報告に残った名前を読んで決める（切るなら課題にする）。
- レビュアーが使用量の上限で止まったときの起動し直しは dispatcher がする（`docs/dispatcher.md` §2.8）。`reviewer` を書き換えない。
- 報告を返したレビュアーは、返して 10 分たち端末がターンを終えていれば、dispatcher が `andon issue finish` で片付ける（端末・detached の worktree。報告と `findings.json` は残る。`docs/dispatcher.md` §2.18）。残りの子課題と detached の worktree は、元の課題の `andon issue finish` で片付く（`docs/dispatcher.md` §2.7）。
- kanban のルーチン（`on: [review]`）でレビューを自動で足さない。入れる条件は Chief of Staff の判断で、依頼書は PR ごとに変わるので。

## pstack を使う repo

pool が Claude だけだと judge / arena の cross-judge が回らない。その repo では、
この別ブランドの独立レビューを cross-judge の代わりにしてよい。

## ルール

- レビュアーに plan・担当の報告を見せない。
- レビュアーには直させない。直すのは担当。
