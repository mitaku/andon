# AGENTS.md の表から、名指した検査が全部を守り手元で落ちる 7 行を消す

- 日付: 2026-12-17
- 出典: `docs/adr/0086-lighter-sdlc.md` 決めたこと 7（減らす回の 1 回目）

`AGENTS.md` の表から、名指した検査が決まりの全部を守り、手元で落ちる 7 行を消す。検査は残す。消した行と守る検査は、ワークストリームの名前（`tests/process.sh` の節 5）、worker skill §2 の 3 つの観点の並び（`tests/package/20-review-viewpoints.sh`・`tests/package/23-yomiyasu-words.sh`）、手引きの文と番号を検査が固定していて変えると落ちる 2 行（`tests/package/11-value-loop.sh` が照らす番号と、Settings 欄の写しを固定する `tests/package/14-acceptance-evidence.sh`・`tests/package/06-skill-commands.sh`・`tests/package/43-deliverable-report.sh`）、`internal/issue` に共通の関数を置かないことと retro から `internal/measure` を import しないこと（`go build ./...` の import の循環）、`package/skills/chief-of-staff/playbooks/cut.md` の 4 の 1 行目（`tests/package/14-acceptance-evidence.sh`）である。消した行を今の正にする索引の行は無いので、索引は書き換えない。ADR-0086 の索引の 7 は、減らす回のルーチンがセルに足されたので「生きている」に直す。捨てた案: 決定の記録を `docs/decisions/` に 1 件 1 ファイルで足す行と `docs/adr/README.md` の一覧に触らない行も消す（`tests/smoke.sh` は凍結した表に日付を前にした行を足しても落ちず、`tests/adr-index.sh` は ADR ごとの行を足しても落ちず、どちらも全部を守っていない）／索引の「今」と 4 列の行も消す（`tests/package/18-adr-index.sh` が 2 行の文を求めている）。
