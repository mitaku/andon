# 呼び手の無くなった scope.sh の段と、消えた検査の節を名指す文を消し、作法を 4 行足す

- 日付: 2026-12-17
- 出典: 作業の振り返りで拾った学び 4 件と、地図を守る検査を地図の形だけにした変更（ADR-0080 決めたこと 6・8）と、CI が使わなくなった環境変数を渡さなくした変更のあとに残った古い行

地図を守る検査（`tests/verify-andon.sh`）が地図の形だけを見るようになり、`.github/workflows/tests.yml` が回し方の選び分けを呼ばなくなったあとも、それを前提にした段と文が残っていた。これを消すか今の形に直し、同じ回り道を防ぐ作法を、既にある「決まり｜守らせるもの」の表に 1 件 1 行で足す。

決めたこと:

1. `tests/lib/scope.sh` の `--isolation-verify` の段と使い方の行を消し、それを確かめる `tests/ci.sh` の節と `ok` の行も消す。workflow が `ANDON_VERIFY_*` と `--isolation-verify` を書かないことを見る `tests/ci.sh` の節は残す。`tests/lib/scope.sh` は、`--heavy`・`--isolation`・引数無しのほかの引数を終了コード 2 で断る。消した引数を渡しても、黙って既定の選び方に落ちない。`docs/image.md` の「検査の隔離」は、job isolation がこれらを呼ばず渡さないという今の事実を書く。
2. 名前に語 tray を含む細かい機能を地図に足すことを止める決まりを消す。止めていた理由は `tests/verify-andon.sh` の当たる場合の節（7）と、名前を書けない機能の控え（8 の `unnameable`）で、どちらも ADR-0080 決めたこと 6 で消えた。今は `tests/` の下に名前を書かずに足せる。`.claude/skills/verify-andon/features/digest.md` の落とし穴の 2 行と、`.claude/skills/verify-andon/SKILL.md` の 6 の表の行を消すか直す。
3. `.claude/skills/verify-andon/features/gate.md` の、ruleset の読み方を `tests/verify-andon.sh` の 4c が見るという文を、見る検査が無いという今の事実に直す。
4. `AGENTS.md` の表: `hc send` を時間で止める呼び手は、待つ長さを hc の `draft_wait` より長くとり、止めた回は届いたか分からないと扱って送り直さない。
5. `AGENTS.md` の表: workflow から環境の値や呼び出しを外すときは、注釈が名指す検査の節がまだ在るかを確かめ、消えていれば注釈を直す。
6. `.claude/skills/verify-andon/SKILL.md` の 6 の表: この skill の 1 の手順の番号は、手引き `package/skills/chief-of-staff/playbooks/verify.md` の雛形が名指すので、並びを変えたら雛形も直す。
7. `.claude/skills/verify-andon/SKILL.md` の 6 の表: 道で `$( )` の中から裏に起動したプロセスは pid の控えが親に残らないので、環境の印で引いて片付ける。

捨てた案:

- `--isolation-verify` の段を、いつも `changed` を出す形のまま残す。呼び手が無く、workflow が書かないことは `tests/ci.sh` が見るので、残す理由が無い。
- 作法ごとに検査を足す。どれも書き方の作法で、守っているかを機械で見分ける形が無い。
