# worker skill から、command とフックが自分で断るか知らせることの説明を消す

- 日付: 2026-12-31
- 出典: `docs/adr/0086-lighter-sdlc.md` 決めたこと 7（減らす回の 5 回目）。選び方は `docs/adr/0088-less-self-work.md` 決めたこと 11 の (4)「lint・フック・command が確かめていること」と (1)「コードか検査を読めば分かる説明」

`package/skills/worker/SKILL.md` の §2・§4・§5・§7 から、`andon issue report`・`review-request`・`submit`・`ask`・`candidates` と、`Stop` と `PreToolUse` のフックの、断る条件と中の動きの説明を消す。35,577 字が 32,704 字になる。担当がすること（報告を先に書く・commit してから記録を撮る・待つ間は書き換えない・断られたら理由の 1 行に従う）は残す。断る条件は command とフックが理由の 1 行で言い、`tests/andon-issue.sh`・`tests/package/61-edit-wait-subagent.sh` と `internal/issue` の Go の検査が見ているので、文を消しても守りは変わらない。元の ADR の決定（`docs/adr/0014-issue-estimate.md` の見込みの引き継ぎなど）は command の側で生きているので、決定の索引は変えない。引き継ぎの文の字面を見ていた `tests/package/06-skill-commands.sh` と `tests/package/37-report-gaps.sh` の確かめも消す。戻す線は ADR-0086 決めたこと 7 のとおり。捨てた案: `tests/package/` の 11・18・21 の行を丸ごと比べる部分を先に消す（選び方は、毎回読む文と skill を先にする）／積んだ課題の手順を消す（使うかをオーナーに聞いている途中である）。
