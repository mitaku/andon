# tests/package/67-no-new-letter-checks.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  67. tests/package/ の下と tests/package.sh に、文の字面を固定する検査の文を新しく足さない（tests/README.md の「文の字面を固定する検査を、新しく足さない」）。
#      数え方と例外の注釈は tests/package/letter-checks.py の冒頭。この範囲の字面の文を base と今の木で数え、合計が増えたら落とす。
#      範囲の外の検査は数えない（ADR-0093 決めたこと 3）。
#      base は ANDON_LETTER_BASE、無ければ CI の PR では merge commit の 1 つ目の親、手元では origin/main との分かれ目。
#      CI の PR でない回（main の push）と、手元で分かれ目を引けない回は見ない（pass の行に見ない理由を書く）。
#      この節は自分の確かめに字面の文の見本を持つので、letter-checks.py は数えない。
# === 67. tests/package/ の下に文の字面を固定する検査の文を新しく足さない ===
lc67_py=tests/package/letter-checks.py
lc67_base=${ANDON_LETTER_BASE:-}
lc67_why=
if [ -z "$lc67_base" ]; then
  if [ "${GITHUB_ACTIONS:-}" = true ]; then
    if [ "${GITHUB_EVENT_NAME:-}" = pull_request ]; then lc67_base=HEAD^1; else lc67_why="PR でない CI の回"; fi
  else
    lc67_base=$(git merge-base origin/main HEAD 2>/dev/null) || { lc67_base=; lc67_why="origin/main との分かれ目を引けない"; }
  fi
fi
if [ -n "$lc67_base" ]; then
  if python3 "$lc67_py" --base "$lc67_base" >"$tmp/lc67.out" 2>&1; then
    pass "67: tests/package/ の下と tests/package.sh は、文の字面を固定する文を base（$lc67_base）より増やしていない"
  else
    fail "67: $(tr '\n' ' ' <"$tmp/lc67.out")"
  fi
else
  pass "67: 字面の文の数は見ない（$lc67_why）"
fi

# 自分の確かめ: 見本の repo で、字面の文を足した木で落ち、振る舞いの検査・今ある文の書き換え・名前の変更・例外の注釈の木で通る。
# 見本の git は、受け継いだ GIT_DIR などを外して打つ（本物の repo の index を書き換えない）。
# LC67_ONLY=<見本の名前> を渡すと、その見本だけを回す（直す前の台本で見本が落ちないことを撮るため）
lc67_repo=$tmp/lc67-repo
mkdir -p "$lc67_repo/tests/package" "$lc67_repo/tests/lib" "$lc67_repo/docs" "$lc67_repo/package/skills/x" \
  "$lc67_repo/package/skills/worker" "$lc67_repo/package/skills/chief-of-staff/playbooks"
# 文書は木に在るものだけを文書と見るので、見本の文書を置く（docs/a.md は置かない。振る舞いの検査が偽の repo に作るパスの見本）
for lc67_f in docs/contract.md docs/x.md docs/y.md package/skills/x/SKILL.md package/skills/worker/SKILL.md \
  package/skills/chief-of-staff/playbooks/start.md; do echo '# 見本' >"$lc67_repo/$lc67_f"; done
lc67_git() { env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE git -C "$lc67_repo" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false "$@" >/dev/null 2>&1; }
cat >"$lc67_repo/tests/package/10-a.sh" <<'SH'
f=package/skills/x/SKILL.md
grep -qF '今ある決まりの文です' "$f" && pass "a" || fail "b"
SH
cat >"$lc67_repo/tests/package/20-c.sh" <<'SH'
w=$tmp/out
grep -qF '出力の文です' "$w" || fail "c"
SH
cat >"$lc67_repo/tests/lib/docs.sh" <<'SH'
contract=docs/contract.md
SH
cat >"$lc67_repo/tests/package/15-b.sh" <<'SH'
out=$("$tmp/bin/andon" foo 2>&1)
grep -qF 'オーナーへ回した' <<<"$out" || die 'd'
SH
# tests/package/ の外の検査。字面の文を 1 つ持つ（外で消した数が、下で足した数を打ち消さないかを v23 が見る）
cat >"$lc67_repo/tests/b.sh" <<'SH'
grep -qF '外の検査に今ある決まりの文' docs/x.md || die 'd'
SH
# 入口。節と同じに数える
echo 'set -u' >"$lc67_repo/tests/package.sh"
lc67_git init -q -b main && lc67_git add -A && lc67_git commit -q -m base && lc67_git tag base
# lc67_run <名前> <ファイル> <足す行>: base から枝を切り、ファイルの末尾に足して commit し、letter-checks.py の終了コードを返す。
# ファイルが「!」で始まれば、足す行を見本の repo で打つ command として回す（行を書き換える・名前を変える形）
lc67_run() {
  lc67_git checkout -q -B "$1" base
  if [ "${2:0:1}" = '!' ]; then (cd "$lc67_repo" && env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE bash -c "$3") >/dev/null 2>&1
  else mkdir -p "$(dirname "$lc67_repo/$2")" && printf '\n%s\n' "$3" >>"$lc67_repo/$2"; fi
  lc67_git add -A && lc67_git commit -q -m "$1"
  python3 "$lc67_py" -C "$lc67_repo" --base base --head "$1" >"$tmp/lc67-$1.out" 2>&1
}
lc67_bad=''
# 落ちる木。f1〜f5 は根拠の形（手引きの行を丸ごと比べる・文書の文を grep -qF で照らす・別の段の関数に文書を渡す・
# here-doc の控え・5 つの線でない注釈）。v で始まるものは素通りした書き方（変数の使い回し・./ の後ろのパス・echo や here-doc や
# 台本を経る比べ・引用符の外の文・"$( … )" の中の読み・git grep・フォルダで渡す・関数の中で受け直す・tests/lib の変数・
# 今ある行に継ぐ・算術の <<・$'…' の後ろ・理由の無い注釈）と、数える範囲の線（外で消した分だけ足す・入口 tests/package.sh に足す）
lc67_fail_cases=(
  "f1|tests/package/10-a.sh|spb=package/skills/chief-of-staff/playbooks/start.md
want='   - 起動できる課題が複数あれば先に起動する。'
got=\$(grep -F '起動できる課題' \"\$spb\"); [ \"\$got\" = \"\$want\" ] || fail \"e\""
  "f2|tests/package/15-b.sh|grep -E '^- 閉じ方' docs/contract.md | grep -qF '判断の閉じには使えない。' || die 'f'"
  "f3|tests/package/10-a.sh|lc() { grep -qF '別の段に置いた決まりの文' \"\$1\"; }

lc package/skills/worker/SKILL.md || fail \"g\""
  "f4|tests/package/15-b.sh|want=\$(cat <<'MD'
- 控えの文をここに書いて比べる
MD
)
[ \"\$(sed -n 3p docs/x.md)\" = \"\$want\" ] || die 'h'"
  "f5|tests/package/15-b.sh|# 字面の例外: 便利 書きたいから
grep -qF '便利だから足した文' docs/y.md || die 'i'"
  "v1|tests/package/30-d.sh|w=package/skills/worker/SKILL.md
grep -qF '担当は新しい決まりに従う' \"\$w\" || fail \"v1\""
  "v2|tests/package/15-b.sh|grep -qF '前に点を付けたパスの文' ./docs/x.md || die 'v2'"
  "v3|tests/package/15-b.sh|echo '新しい決まりの文を渡す' | grep -qFf - docs/x.md || die 'v3'"
  "v4|tests/package/15-b.sh|printf '%s\n' '新しい決まりの文を書く' >\"\$tmp/want\"; cmp -s \"\$tmp/want\" docs/x.md || die 'v4'"
  "v5|tests/package/15-b.sh|cat >\"\$tmp/want\" <<'M'
- 控えの文をファイルに書いて比べる
M
diff \"\$tmp/want\" <(sed -n 3p docs/x.md) || die 'v5'"
  "v6|tests/package/15-b.sh|python3 - <<'PY' || die 'v6'
assert '台本の中で照らす決まりの文' in open('docs/x.md').read()
PY"
  "v7|tests/package/15-b.sh|grep -qF 引用符の外に書いた決まりの文 docs/x.md || die 'v7'"
  "v8|tests/package/15-b.sh|[ -n \"\$(grep -F '二重引用符の中で読む決まりの文' docs/x.md)\" ] || die 'v8'"
  "v9|tests/package/15-b.sh|git grep -qF '別の道具で読む決まりの文' -- docs/x.md || die 'v9'"
  "v10|tests/package/15-b.sh|grep -rqF 'フォルダで渡す決まりの文' docs/ || die 'v10'"
  "v11|tests/package/10-a.sh|lc2() { local f=\$1 s=\$2; grep -qF \"\$s\" \"\$f\"; }

lc2 docs/x.md '関数の中で受け直す決まりの文' || fail \"v11\""
  "v12|tests/package/15-b.sh|. tests/lib/docs.sh
grep -qF '共通の置き場の変数で読む文' \"\$contract\" || die 'v12'"
  "v13|!|sed -i '2s/\$/ \&\& grep -qF \"今ある行に継いだ決まりの文\" \"\$f\"/' tests/package/10-a.sh"
  "v14|tests/package/15-b.sh|: \$(( n<<x ))
grep -qF '算術の後ろに足した決まりの文' docs/x.md || die 'v14'"
  "v15|tests/package/15-b.sh|q=\$'it\\'s'
grep -qF '引用符の読みがずれた後ろの文' docs/x.md || die 'v15'"
  "v16|tests/package/15-b.sh|# 字面の例外: 権限
grep -qF '理由の無い注釈で外した文' docs/y.md || die 'v16'"
  "v17|tests/package/15-b.sh|grep -qF '作業のフォルダの後ろのパスの文' \"\$PWD/docs/x.md\" || die 'v17'"
  "v18|tests/package/15-b.sh|[[ \$(cat docs/x.md) == *引用符の外で比べる決まりの文* ]] || die 'v18'"
  "v19|tests/package/15-b.sh|git show HEAD:docs/x.md | grep -qF 'commit から読む決まりの文' || die 'v19'"
  "v20|tests/package/15-b.sh|rg -qF '別の grep で読む決まりの文' docs/x.md || die 'v20'"
  "v21|tests/package/15-b.sh|grep -rqF '斜線の無いフォルダで渡す文' docs || die 'v21'"
  "v22|tests/package/15-b.sh|want=\$(printf '%s' '書き出して控えにする決まりの文')
[ \"\$(cat docs/x.md)\" = \"\$want\" ] || die 'v22'"
  "r1|tests/package/68-check.py|from pathlib import Path
assert '台本のファイルで照らす決まりの文' in Path('package/skills/worker/SKILL.md').read_text()"
  "r2|tests/package/15-b.sh|cat >\"\$tmp/check.py\" <<'PY'
from pathlib import Path
assert '書き出した台本で照らす決まりの文' in Path('package/skills/worker/SKILL.md').read_text()
PY
python3 \"\$tmp/check.py\" || die 'r2'"
  "v23|!|rm tests/b.sh; printf '\n%s\n' \"grep -qF '外で消した分だけ足した文' docs/x.md || fail v23\" >>tests/package/15-b.sh"
  "v24|tests/package.sh|grep -qF '入口に足した決まりの文' docs/x.md || fail 'v24'"
  "r3|tests/package/68-check.mjs|import { readFileSync } from 'node:fs';
if (!readFileSync('docs/x.md', 'utf8').includes('画面の検査の台本で照らす決まりの文')) process.exit(1);"
  "r4|tests/package/15-b.sh|cat >\"\$tmp/check.sh\" <<'SH'
grep -qF '書き出したシェルで照らす決まりの文' docs/x.md
SH
bash \"\$tmp/check.sh\" || die 'r4'"
  "r5|tests/package/15-b.sh|cat >\"\$tmp/check\" <<'PY'
#!/usr/bin/env python3
assert '拡張子の無い台本で照らす決まりの文' in open('docs/x.md').read()
PY
chmod +x \"\$tmp/check\"; \"\$tmp/check\" || die 'r5'"
)
for lc67_c in "${lc67_fail_cases[@]}"; do
  IFS='|' read -r lc67_n lc67_file _ <<<"${lc67_c%%$'\n'*}"
  lc67_body="${lc67_c#*|*|}"
  [ -z "${LC67_ONLY:-}" ] || [ "$lc67_n" = "$LC67_ONLY" ] || continue
  if lc67_run "$lc67_n" "$lc67_file" "$lc67_body"; then
    lc67_bad+=" [$lc67_n が落ちない]"
  elif ! grep -qF '秘密・権限・公開・消す操作・マージの線' "$tmp/lc67-$lc67_n.out" \
    || { [ "${lc67_file:0:1}" != '!' ] && ! grep -qF "$lc67_file" "$tmp/lc67-$lc67_n.out"; }; then
    lc67_bad+=" [$lc67_n の落ちの文が例外の線かファイルを名指さない: $(tr '\n' ' ' <"$tmp/lc67-$lc67_n.out")]"
  fi
done
# 通る木: command の出力を照らす振る舞いの検査・$tmp の下の偽の文書を照らす行・結果を言う文だけの構造の検査・5 つの線の例外の注釈・
# 木に無いパスを渡す関数・結果の文を組む書き方・今ある文の書き換え・ファイルの名前の変更・行を 2 つに分ける形・出力を見ない echo。
# o で始まるものは、tests/package/ の外に字面の文を足した木（シェル・文書を名指す画面の検査の台本・tests/lib/。o1 と o2 の文は、
# 下に足せば f2 と r3 で落ちる）
lc67_pass_cases=(
  "p1|tests/package/15-b.sh|out2=\$(\"\$tmp/bin/andon\" bar 2>&1)
grep -qF '新しい出力の文です' <<<\"\$out2\" || die 'j'"
  "p2|tests/package/10-a.sh|grep -qF '偽の依頼書に書いた文' \"\$tmp/k/brief.md\" || fail \"k\""
  "p3|tests/package/10-a.sh|[ \"\$(grep -c '^## ' docs/x.md)\" = 3 ] && pass \"見出しは三つある\" || fail \"見出しの数が違う\""
  "p4|tests/package/15-b.sh|# 字面の例外: 権限 担当にマージを許さない文
grep -qF '担当はマージしない' package/skills/worker/SKILL.md || die 'l'"
  "p6|tests/package/15-b.sh|work() { cat \"\$1\" >/dev/null; }
work docs/a.md
grep -qF '偽の repo の差分を照らした' <<<\"\$out\" || die 'm'"
  "p7|tests/package/10-a.sh|n=\$(grep -c '^## ' docs/x.md); msg=''
[ \"\$n\" = 3 ] || msg=\"\$msg\"\$'\\n'\"見出しが無いので足す\"
[ \"\$n\" = 3 ] || m=\"\${m:+\$m }見出しの数が違う\"
[ \"\$n\" = 3 ] || bad=(\"\${bad[@]}\" \"見出しの数が違う所\")
echo \"見出しを数え終えた\"; [ -z \"\$msg\" ] && pass \"見出しは三つある\""
  "p8|!|sed -i 's/今ある決まりの文です/直した決まりの文です/' tests/package/10-a.sh"
  "p9|!|git mv tests/package/10-a.sh tests/package/11-a.sh"
  "p11|tests/package/10-a.sh|[ \"\$(grep -c '^## ' docs/x.md)\" = 3 ] || echo '見出しの数を数えた結果を出す' >&2"
  "p12|tests/package/15-b.sh|n=\$(grep -c '^## ' docs/x.md)
cat >\"\$tmp/bin/go\" <<'GO'
#!/usr/bin/env bash
echo \"偽の command が落ちた\"
GO"
  "p13|tests/package/68-helper.py|import sys
print('偽の出力の文を出す台本です', file=sys.stderr)"
  "p10|!|sed -i '2s/ && pass/\n[ \$? = 0 ] \&\& pass/' tests/package/10-a.sh"
  "o1|tests/b.sh|grep -E '^- 閉じ方' docs/contract.md | grep -qF '判断の閉じには使えない。' || die 'o1'"
  "o2|tests/host/check.mjs|import { readFileSync } from 'node:fs';
if (!readFileSync('docs/x.md', 'utf8').includes('画面の検査の台本で照らす決まりの文')) process.exit(1);"
  "o3|tests/lib/docs.sh|grep -qF '共通の置き場に足した決まりの文' docs/x.md || die 'o3'"
)
for lc67_c in "${lc67_pass_cases[@]}"; do
  IFS='|' read -r lc67_n lc67_file _ <<<"${lc67_c%%$'\n'*}"
  lc67_body="${lc67_c#*|*|}"
  [ -z "${LC67_ONLY:-}" ] || [ "$lc67_n" = "$LC67_ONLY" ] || continue
  lc67_run "$lc67_n" "$lc67_file" "$lc67_body" || lc67_bad+=" [$lc67_n が落ちる: $(tr '\n' ' ' <"$tmp/lc67-$lc67_n.out")]"
done
# 書き換えの見本が本当に書き換わったか（変わらない木で通っても確かめにならない）
for lc67_n in p8 p9 p10 v13; do
  [ -z "${LC67_ONLY:-}" ] || [ "$lc67_n" = "$LC67_ONLY" ] || continue
  [ -n "$(env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE git -C "$lc67_repo" diff --stat base "$lc67_n" 2>/dev/null)" ] || lc67_bad+=" [$lc67_n の見本が base から変わっていない]"
done
[ -z "$lc67_bad" ] && pass "67: 検査は字面の文を足した木 ${#lc67_fail_cases[@]} つで落ち、振る舞いの検査・書き換え・名前の変更・例外の注釈・tests/package/ の外に足した木 ${#lc67_pass_cases[@]} つで通る" \
  || fail "67: 検査の自己確認が崩れた:$lc67_bad"
