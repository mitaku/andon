# ADR-0070: レビュアーのハーネスをセルごとに選べるようにし、agy（Gemini）のレビュアーを足す

- 日付: 2026-12-02
- 出典: ADR-0070（[adr/0070-reviewer-harness-per-cell.md](../adr/0070-reviewer-harness-per-cell.md)。Chief Engineer のテーマ。元はオーナーの発言 2026-12-02「codexのレビュアーをagy(gemini)にもできるようにしたいと考えています」と、同じ日にオーナーが選んだ範囲と認証の形）
- 覆す: 次の 2 つの決定の一部。[2026-11-09-reviewer-allowance-fallback.md](2026-11-09-reviewer-allowance-fallback.md)（上限で止まったレビュアーの付け替え先を、2 つの対でなく `project.json` の並びから選ぶ。子課題のキー `fallback` は、値が在るかだけを dispatcher が読む。別ブランドが保てるときだけ付け替えること、付け替えは 1 回だけであること、予約キー `reviewer` を書き換えないことは残す）。[2026-11-23-commands-write-default-settings.md](2026-11-23-commands-write-default-settings.md)（command が書く既定の `reviewer` を、2 択でなく `project.json` の並びから引く。`review` が `on` のときに書くことは残す）
- 覆された（一部。セルに keyring を 1 つ用意することと、agy を葉 `andon agy run` を通して起動すること）: [2026-12-02-adr-0070-agy-measured-amendments.md](2026-12-02-adr-0070-agy-measured-amendments.md)

独立レビューのレビュアーを、Codex に固定せず、Claude 以外のハーネスからプロジェクトごとに選べるようにする。最初の 1 つとして、Google の Antigravity CLI（`agy`）で動かす Gemini のレビュアー `agy-review` を足す。範囲はレビュアーだけで、担当は Claude Code が主のままにする。Codex も agy もセルに必須にしない。

既定のレビュアーは `project.json` の `chief_of_staff.reviewers` の並びの先頭で、キーが無ければ今と同じ `codex-review` になる。予約キー `reviewer` が要る決まりは変えず、課題を足す command が並びから引いた値を書く。上限で止まったレビュアーは、並びの中の、担当と別ブランドのレビュアーへ 1 回だけ付け替える。gate の別ブランドの照合は並びを読まない。agy のレビュアーは Gemini のモデルに固定し、起動の直前に起動行の全体を照らす。agy の認証は Google アカウントのサインインだけにし、セルに keyring を 1 つ用意して、agy は葉 `andon agy run` を通して起動する。agy は image にバージョンと checksum を固定して入れ、Claude Code と Codex と同じ command を断る。止まった agy のレビュアーは、ほかのレビュアーと同じく続きから起動する。agy の受け入れを実装する前に、keyring・状態の報告・信頼の画面・権限・会話の一覧をセルの本物で測り、通らなければテーマに戻す。中身・理由・捨てた案は ADR が正。

捨てた案:

- **agy を担当にも使えるようにする**: 担当のセッションの記録の読み方とトークンの計測を agy 用に作ることになり、規模がおよそ倍になる。オーナーが要るのはレビュアーである。
- **設定だけで任意のハーネスを足せる仕組み**: 安全の網と見張りの文は、ハーネスごとに本物で測らないと作れない。
- **Gemini API のキーで動かす**: レビューの回数に応じて請求が増え、キーの置き場を決め直すことになる。
- **`agy-review` を値に足すだけにし、既定は Codex のままにする**: Codex の無いセルでは、Chief of Staff が全部の課題にレビュアーを書くことになる。
- **agy を対話なしで動かす**: レビュアーの見張りが 2 系統になる。agy は端末の状態の報告に対応しているので、対話の端末で足りる。
- **予約キー `reviewer` を任意にし、読むときに並びから決める**: `review` が `off` でなければ `reviewer` を求める決まり（2026-11-22）を覆すことになり、前のバージョンが書いた課題が起動の前の確かめに落ちる。
- **agy のレビュアーだけ、黙って最初から起動し直す**: ADR-0012 決めたこと 7・8 が捨てた形である。
