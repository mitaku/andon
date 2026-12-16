# ADR-0085: PR の Artifacts に、検証・レビュー・変更の案内・画面の前後を出し、PR だけで変更の話が完結するようにする

- 日付: 2026-12-16
- 出典: ADR-0085（[adr/0085-pr-artifacts.md](../adr/0085-pr-artifacts.md)。Chief Engineer のテーマ。オーナーの 2026-12-16 の依頼と、同じ日の入口と出口の答え）
- 覆す: [2026-11-23-adr-0058-agents-stay-out-of-pr-conversation.md](2026-11-23-adr-0058-agents-stay-out-of-pr-conversation.md) の決めたこと 2 の一部（書く場所に PR の Artifacts を足す）。[2026-11-19-adr-0026-pr-rules-for-outside-readers.md](2026-11-19-adr-0026-pr-rules-for-outside-readers.md) の決めたこと 7 の一部（PR の Artifacts だけは機械が確かめる）

GitHub の PR の Artifacts（public preview）に 4 つの文書を出す。「検証」は受け入れ条件と検査の記録から、「レビュー」は独立レビューの指摘から、機械が作る。「変更の案内」は、500 行以上の変更と、状態の移り方を変える変更と、速さを狙う変更で、担当が書く。「画面の前後」は、担当が撮った画像の組を機械が 1 枚に組む。材料の無いものは出さない。

Artifact は足すだけにする。PR の本文と gate のコメントは今のまま残し、出せなくても判定もマージも止めない。会話欄に書かない決まりも変えない。

セルが扱う全部の repo で、設定なしで出す。委譲の `publish` の値は見ない。止めたいプロジェクトは `project.json` に `pr_artifacts: false` と書く。

外へ出す前に、秘密の形・セルのパス・課題番号・セルの名前を機械が探す。機械が作る文書では、見つけた所を省いて印を残す。担当が書く案内では、書いた時に断る。PR のタイトル・本文・commit には、機械の検査を足さない。

出すのは command だけで、dispatcher が gate の判定の記録を見て、lock を離したあとに別のプロセスで打つ。
