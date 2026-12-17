# PR の Artifacts の書き方（担当が要るときだけ読む）

PR の Artifacts（GitHub の public preview。PR の Artifacts タブに出る文書）に、Andon は「検証」「レビュー」「変更の案内」「画面の前後」の 4 つを出す（ADR-0085）。出すのは `andon issue publish` だけで、dispatcher が gate の判定のあとに打つ。担当は Artifact を `gh api` で直に書かない。

担当がするのは次の 3 つだけである。

| すること | いつ | どうやって |
|---|---|---|
| 受け入れ条件の文を書く | `acceptance[]` を書くとき | `andon issue report --data` の `acceptance[].text` |
| 「変更の案内」を書いて渡す | 下の「書く変更」に当たるとき | `andon issue attach <id> --guide <file.md>` |
| 「画面の前後」を撮って渡す | 画面に触れる変更で、撮れる画面があるとき（前の無い新しい画面も） | `andon issue attach <id> --screen "<見出し>" <前.png> <後.png>`（前の無い新しい画面は `--screen "<見出し>" --new <後.png>`） |

「検証」と「レビュー」は機械が `report.json`・検査の記録（`andon issue record`）・`findings.json` から作る。担当は書かない。

## 外の人が読む文にする

Artifact は PR を読める人が誰でも読む。public の repo では公開したものとして扱う。`acceptance[].text`・案内・画面の見出しは、PR の本文と同じ決まり（worker skill §3）で書く。

- 課題番号・セルのパス（`/workspace/…`・kanban の置き場・`library/runs/2.log` のような記録のファイル）・セルの名前・端末の名前・秘密を書かない。要る事実は数や結果ごと書き切る。
- repo の中のファイルは repo からの相対パスで書く。
- オーナーの行いは「メンテナー」と書く。案件の repo では Andon の用語（セル・kanban・Chief of Staff など）も書かない。
- `andon issue attach` は、案内と見出しにセルの中の語があると、行の番号を出して断る（終了コード 1）。直して打ち直す。`andon issue report` は `evidence`・`text`・`waived[]` の理由に当たるものがあれば 1 行で知らせる。断らないが、出す時に機械が省くので、直して書き直す。
- 画像の中の文字は機械が見られない。画面は架空のデータで撮る。

## 受け入れ条件の文（`acceptance[].text`）

`acceptance[]` の行ごとに、条件を外の人が読める 1 文で `text` に書く（任意。空にしない）。「検証」の Artifact が条件の文として出す。無ければ番号と証拠の文だけが出る。依頼書や Chief Engineer の文書の条件の文はセルの中の文なので、そのまま写さず、外の人が読める形に言い直す。

```
{"acceptance": [{"id": "10", "result": "pass", "evidence": "tests/run tests/andon-issue.sh", "run": 3, "text": "PR を出す前に、tests/ を除いた手元の差分が 500 行以上で変更の案内をまだ渡していないと、andon issue report が数えた行数と案内を書く見込みを 1 行出す"}]}
```

検査の出力は「検証」に載らない。見せたい出力は、今までどおり PR の本文の「検証結果と確かめ方」に選んで書く。

## 「変更の案内」（ADR-0085 決めたこと 8）

**書く変更**（どれか 1 つに当たれば書く。gate は求めないが、当たるのに書かないのは手引きの破れ）:

- `tests/` を除いて `size_review_lines` 以上の変更（既定の条件表で 500 行。セルの条件表で変わる）。`andon issue report` は、PR がまだ無い間、手元の差分が当たり案内がまだ無ければ「変更の案内を書く見込み」と、数えた行数と線を 1 行出す。
- 状態の移り方を変える変更（PR の本文に状態の図を載せる変更。worker skill §3）。
- 速さか軽さを狙う変更。

当たらない小さい変更では書かない（本文と同じことを 2 度書くことになる）。

**書くこと**（この順。Markdown）:

1. 何が変わるか。3 文まで。
2. 図。Mermaid で書く（構成・流れ・状態の移り方）。
3. 読む順。差分のファイルを、読む順に 1 行ずつ、そのファイルで何を見るかと一緒に並べる。
4. 特に見てほしい所。ファイルと行と、なぜそこを見てほしいか。
5. 分かっている限り。確かめていないこと・やらなかったこと。
6. 速さを狙う変更では、前と後の数を表で書く。測った command と回数も同じ表か直下に書く。

PR の本文はそれだけで読める形に保つ（6 つの見出しと必須の節は変えない。ADR-0085 決めたこと 2）。案内は本文に足すもので、本文の節を案内へ移さない。状態の図は本文にも残す。

**渡し方**:

- 案内のファイルは worktree に置かない（commit に混ざる）。一時の置き場（`"${TMPDIR:-/tmp}"` や scratchpad）に書いて `andon issue attach <id> --guide <file.md>` で渡す。
- 打てるのは課題が `doing` の間だけで、worktree に commit していない変更（追跡しているファイルの変更。index にだけある変更も）があると断る。最後の commit のあと（積んだ課題では `andon issue restack` のあと）、`andon issue submit` の前に渡す。
- 空の案内・3,000,000 バイトを超える画面の HTML も断る（終了コード 1）。課題が `doing` でないときと gate の回らない課題は終了コード 3、形の違う引数は 2。理由は command の 1 行に従う。
- 渡すたびに置き換わる。command は渡した時の worktree の HEAD を控える。判定した head と同じなら Artifact はその commit に結び付き、違えば結び付かずに先頭の行に渡した時の commit が書かれる。差し戻しで commit を足したら、中身が変わったかを見て渡し直す。

## 「画面の前後」（ADR-0085 決めたこと 9）

画面に触れる変更（worker skill §2 の画面の確かめ）で、前と後を撮れるときに渡す。

- 画面ごとに `andon issue attach <id> --screen "<見出し>" <前.png> <後.png>` を打つ。新しい画面で前が無ければ `--screen "<見出し>" --new <後.png>`。同じ見出しで打つと置き換わる。
- 前の画面は、既定の branch との分かれ目の commit（`git merge-base origin/HEAD HEAD`）を、新しい一時フォルダ（`d=$(mktemp -d)`）に取り出し（`git archive <commit> | tar -x -C "$d"`）、同じ手順で撮る。撮り終えたら `rm -rf "$d"` で消す。
- セルの中から撮れない画面（Herdr App の mod など）では渡さない。
- command は全部の組を 1 枚の HTML に組む。3,000,000 バイトを超えたら、組を減らすか画像を小さくする。
- 画面の写しは今までどおり PR の本文にも添付する（worker skill §3 の `gh pr create --attach`）。gate が見るのは本文の添付で、Artifact ではない。

## 出たかを見る

`andon issue publish` が何を出したかは、課題の `library/artifacts/published.json` に残る。出せなくても、判定・マージ・片付けは止まらない。担当は出たかを待たず、出し直しもしない。プロジェクトの `project.json` が `pr_artifacts: false` なら出ない。
