# host-install は、herdr-app check が mod に書き足すファイルを手の変更と数えない

- 日付: 2026-12-18
- 出典: オーナーの依頼（2026-12-18）。ホストで image v0.0.21 の `/opt/andon/host/<mod>` と App の `mods/<mod>` を比べると、違いは herdr-app 0.1.21 の `herdr-app check` が書き足した `gpui-kit.d.ts` と `jsconfig.json` だけだった。[ADR-0074](../adr/0074-owner-hand-work-batched.md) 決めたこと 3（言及）

`bin/bootstrap host-install` は、mod を新しい中身と比べるときと、置いたときの写しと比べるときに、mod のフォルダの直下にある、herdr-app check が書き足すと分かっている名前のふつうのファイルを比べから外す。この 2 つだけが足された mod は、同じ image なら「同じ」、新しい image なら入れ替える。

- 一覧は `package/host/bootstrap` の `hi_app_files` の 1 か所に置く。App のバージョンが上がって増えたら、そこだけを直す。
- 外すのは mod（App の mod のフォルダ）の直下だけ。symlink・フォルダ・下のフォルダの同じ名前・一覧の外のファイル・mod のファイルの中身の変更は、今までどおり手が入ったと数えて残す。単独のファイル・レイアウト・Stream Deck の plugin の比べは変えない。`--replace` の振る舞いも変えない。
- 入れ替えるときは、App が書いたファイルを新しい mod へ引き継がない。前のフォルダごと退避先へ移る。App は次の check で書き直し、前のバージョンの App が書いた古い型の定義を新しい mod に残さないため。
