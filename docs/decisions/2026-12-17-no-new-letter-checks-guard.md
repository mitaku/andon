# 文の字面を固定する検査の行を新しく足した PR を、tests/package.sh の節で落とす

- 日付: 2026-12-17
- 出典: ADR-0086 決めたこと 9（[2026-12-17-adr-0086-reverse-line-and-no-literal-tests.md](2026-12-17-adr-0086-reverse-line-and-no-literal-tests.md)）のあとも、skill と文書の文を字面で照らす検査を足した PR が続いた（https://github.com/mitaku/andon/pull/1120 ・ https://github.com/mitaku/andon/pull/1124 ）

決めたこと:

1. `tests/README.md` の「文の字面を固定する検査を、新しく足さない」の行を、`tests/package/67-no-new-letter-checks.sh` が守らせる。節は `tests/package/letter-checks.py` で、base と今の木の `tests/` の下の `*.sh` と台本（`.py`・`.js`・`.mjs`・`.cjs`・`.ts`）を読み、字面の文の合計を比べ、増えたら落とす。base は、CI の PR では merge commit の 1 つ目の親、手元では origin/main との分かれ目である。CI の main の push は見ない。
2. 字面の文は、文書を読む段にある、かな・漢字を 4 字以上含む文字列である。文書を読む段は、木に在る文書のパスか、そのパスを代入した変数を、読む command に渡す段（位置の引数を読む関数に渡す段も）である。シェルから書き出す台本の本文と台本のファイルは、本文が文書を名指すときだけ文を数える。pass・fail などの結果を言う文と、文書を名指さない偽の command の台本と、木に無いパス（振る舞いの検査が偽の repo に作る `docs/a.md` など）は数えない。数は足した行でなく文の合計で比べるので、今ある文を書き換えるだけ（文の直しに合わせて決めた文を直す）・ファイルの名前を変えるだけ・行を分けるだけの PR は落ちない。
3. 例外（秘密・権限・公開・消す操作・マージの線を書いた文を照らす検査）は、その段に注釈「# 字面の例外: <線> <理由>」を書いて外す。例外を語の一覧で見分けると言い換えを通すか誤って落とすので、見分けは書いた人の注釈に任せ、名指した線が正しいかはレビューで見る。線が 5 つのどれでもない注釈は落とす。

捨てた案:

- 今ある字面の行を控えのファイルに載せ、控えに無い行を落とす。文を直す PR が控えの行を写し直すことになり、並べて走る PR が控えの行でぶつかる。
- `git diff` で足した行だけを見る。今ある決めた文を文の直しに合わせて直す行も足した行に出るので、決めた文を直す PR を落とす。

- 覆された: [2026-12-23-adr-0092-guards-that-work-are-not-stumbles.md](2026-12-23-adr-0092-guards-that-work-are-not-stumbles.md)（一部。`tests/` の下の全部のシェルと台本を読む所。`tests/package/` の下と `tests/package.sh` だけを数える）
