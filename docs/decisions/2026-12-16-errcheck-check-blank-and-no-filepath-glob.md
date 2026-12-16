# errcheck で `_` に捨てた誤りも落とし、テストの外の filepath.Glob を断る

- 日付: 2026-12-16
- 出典: 繰り返す誤りを、文やレビューより上の段で止める候補の調べ。`filepath.Glob` が読めないフォルダを黙って外し、隣のプロジェクトへ課題を書く道が残ったレビューの指摘（`cmd/kanban` の `projectsFor` の直し）。オーナー 2026-12-16「最初にする 5 個を順に流す」。[ADR-0034](../adr/0034-prevention-before-tests.md) 決めたこと 4・14。

- `.golangci.yml` の errcheck に `check-blank: true` を入れる。`_ = f()`・`v, _ := f()` で捨てた誤りも落とす。テストの中と出力への書き込みを除くのは今までどおり（ADR-0034 決めたこと 14）。
- forbidigo を入れ、テストの外で `path/filepath` の `Glob` を断る。型で見るので、import の別名・dot import・関数の値として渡す形も落とす。代わりは `internal/fsglob` の `Glob` で、形は `filepath.Glob` と同じまま、一覧できない・探せないフォルダを誤りで返す（無いものは今までどおり当たりなし）。
- 入れた時点の当たりは errcheck 139 件（`filepath.Glob` の 20 件を含む）と、誤りを見ていた `filepath.Glob` 3 か所。直せるものは直し、直さないものはその行の `//nolint:errcheck // <理由>` に、その行で捨ててよい訳を書いた（足した理由は 58 行）。理由の文は行ごとに書き、写して使い回さない。
- `REVIEW.md` の 8 から、lint が落とす分（捨てた誤りと `filepath.Glob`）を外し、`//nolint:errcheck` の理由が訳になっているかを見る文にした。

決めていないこと: 抑えた行に期限やオーナーの承認を求めるか（[ADR-0035](../adr/0035-pstack-correct-and-verification-skill.md) の開いている問い 1）。理由つきで除いた行の数は上のとおり見えたが、決めるのはこの変更ではない。

捨てた案:

- **関数の名前で errcheck から除く（`exclude-functions`）**: `json.Unmarshal` や `os.ReadFile` を名前で除くと、本物の見落としも黙る。
- **`filepath.Glob` を残し、誤りを見させるだけにする**: `filepath.Glob` の誤りは形の誤りだけで、読めないフォルダは誤りにならない。見ても防げない。
