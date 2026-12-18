# tests/run の検査の枠の細部: 検査の中の印、枠の置き場の渡し方、写しの鍵の名前、待ちの数え方

- 日付: 2026-12-18
- 出典: ADR-0089（[adr/0089-test-slots-per-cell.md](../adr/0089-test-slots-per-cell.md)）決めたこと 2〜7 の実装。ADR が名前と形を決めなかった所を、実装の PR で決めた

ADR-0089 の決めたこと 2〜7 を `tests/run` と `tests/lib/run-tests.sh` に入れるときに、次の細部を決めた。

1. 検査の中にいる印は `ANDON_TEST_INSIDE=1` である。`tests/lib/run-tests.sh` が、直に呼ばれたときも含めて、いつも検査の環境に置く。印のある所で打たれた `tests/run` は、`ANDON_TEST_SLOTS` を渡されていなければ枠を取らない。
2. `tests/run` は、枠の置き場を内側の値 `ANDON_TEST_RUN_SLOTS` で `tests/lib/run-tests.sh` に渡す。`tests/lib/run-tests.sh` は、この値があるときだけ枠を取る。利用者が `ANDON_TEST_SLOTS` を環境に置いたまま `tests/lib/run-tests.sh` を直に呼んでも、枠は取らない（決めたこと 5）。回の種類（`ANDON_TEST_RUN_MODE`）と打った時刻（`ANDON_TEST_RUN_START`）も同じ形で渡し、記録の `mode` と `wall_secs` に使う。`tests/lib/run-tests.sh` は、これらと `ANDON_TEST_SLOTS`・`ANDON_TEST_SLOT_MAX` を検査の環境から外す。
3. 枠の数は `tests/lib/run-tests.sh` が決める（`ANDON_TEST_SLOT_MAX`、無ければ `tests/lib/cpus.sh --headroom`）。1 以上の数でなければ、理由を1行出して終了コード 2 で終わる。
4. git の置き場が引けない所の回の鍵は、`/tmp/andon-tests-run.<repo の根の実パスの cksum>.lock` である。
5. 枠を待つ間、`tests/lib/run-tests.sh` は自分の終わった検査を片付けて、その枠を返しながら試し直す。片付けずに待つと、自分の終わった検査が枠を持ったままになり、枠の数が自分の回の検査で埋まっているときに進まない。
6. `stalled_secs` は、枠を待つ 1 秒ずつの間のうち、待ち始めたときに自分の検査が1本も走っていなかった間の和である。`slot_wait_secs` は、検査ごとに枠を試し始めてから取れるまでの秒の和である。どちらも記録には整数で書く。

捨てた案:

- `ANDON_TEST_SLOTS` をそのまま `tests/lib/run-tests.sh` への合図にする。利用者の環境に値が残ったまま直に呼ぶと枠を取り、決めたこと 5 に反する。
- 枠の数を `tests/run` で決める。`tests/run` を写して偽の `run-tests.sh` を置く検査（`tests/tests-run-edit-hook.sh`）の写しに `tests/lib/cpus.sh` が無く、`tests/run` が落ちる。
