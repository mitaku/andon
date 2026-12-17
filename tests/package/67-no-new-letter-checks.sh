# tests/package/67-no-new-letter-checks.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  67. tests/ の下のシェルに、文の字面を固定する検査の行を新しく足さない（tests/README.md の「文の字面を固定する検査を、新しく足さない」）。
#      数え方と例外の注釈は tests/package/letter-checks.py の冒頭。ファイルごとに字面の行を base と今の木で数え、増えたら落とす。
#      base は ANDON_LETTER_BASE、無ければ CI の PR では merge commit の 1 つ目の親、手元では origin/main との分かれ目。
#      CI の PR でない回（main の push）と、手元で分かれ目を引けない回は見ない（pass の行に見ない理由を書く）。
#      この節は自分の確かめに字面の行の見本を持つので、letter-checks.py は数えない。
# === 67. tests/ の下に文の字面を固定する検査の行を新しく足さない ===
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
    pass "67: tests/ の下のシェルは、文の字面を固定する行を base（$lc67_base）より増やしていない"
  else
    fail "67: $(tr '\n' ' ' <"$tmp/lc67.out")"
  fi
else
  pass "67: 字面の行の数は見ない（$lc67_why）"
fi

# 自分の確かめ: 見本の repo で、字面の行を足した木で落ち、振る舞いの検査・今ある行の書き換え・例外の注釈の木で通る
lc67_repo=$tmp/lc67-repo
mkdir -p "$lc67_repo/tests/package" "$lc67_repo/docs" "$lc67_repo/package/skills/x" "$lc67_repo/package/skills/worker" \
  "$lc67_repo/package/skills/chief-of-staff/playbooks"
# 文書は木に在るものだけを文書と見るので、見本の文書を置く（docs/a.md は置かない。振る舞いの検査が偽の repo に作るパスの見本）
for f in docs/contract.md docs/x.md docs/y.md package/skills/x/SKILL.md package/skills/worker/SKILL.md \
  package/skills/chief-of-staff/playbooks/start.md; do echo '# 見本' >"$lc67_repo/$f"; done
lc67_git() { git -C "$lc67_repo" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false "$@" >/dev/null 2>&1; }
cat >"$lc67_repo/tests/package/10-a.sh" <<'SH'
f=package/skills/x/SKILL.md
grep -qF '今ある決まりの文です' "$f" && pass "a" || fail "b"
SH
cat >"$lc67_repo/tests/b.sh" <<'SH'
out=$("$tmp/bin/andon" foo 2>&1)
grep -qF 'オーナーへ回した' <<<"$out" || die 'd'
SH
lc67_git init -q -b main && lc67_git add -A && lc67_git commit -q -m base && lc67_git tag base
# lc67_case <名前> <ファイル> <足す行>: base から枝を切り、ファイルの末尾に足して commit し、letter-checks.py の終了コードを返す
lc67_case() {
  lc67_git checkout -q -B "$1" base
  printf '\n%s\n' "$3" >>"$lc67_repo/$2"
  lc67_git add -A && lc67_git commit -q -m "$1"
  python3 "$lc67_py" -C "$lc67_repo" --base base --head "$1" >"$tmp/lc67-$1.out" 2>&1
}
lc67_bad=''
# 落ちる木: 文書を読む段に足した控えの比べ（手引きの行を丸ごと比べる形）・文書の文を grep -qF で照らす行・
# 別の段に置いた関数に文書を渡す形・here-doc の控え・5 つの線でない例外の注釈
lc67_fail_cases=(
  "f1|tests/package/10-a.sh|spb=package/skills/chief-of-staff/playbooks/start.md
want='   - 起動できる課題が複数あれば先に起動する。'
got=\$(grep -F '起動できる課題' \"\$spb\"); [ \"\$got\" = \"\$want\" ] || fail \"e\""
  "f2|tests/b.sh|grep -E '^- 閉じ方' docs/contract.md | grep -qF '判断の閉じには使えない。' || die 'f'"
  "f3|tests/package/10-a.sh|lc() { grep -qF '別の段に置いた決まりの文' \"\$1\"; }

lc package/skills/worker/SKILL.md || fail \"g\""
  "f4|tests/b.sh|want=\$(cat <<'MD'
- 控えの文をここに書いて比べる
MD
)
[ \"\$(sed -n 3p docs/x.md)\" = \"\$want\" ] || die 'h'"
  "f5|tests/b.sh|# 字面の例外: 便利 書きたいから
grep -qF '便利だから足した文' docs/y.md || die 'i'"
)
for c in "${lc67_fail_cases[@]}"; do
  IFS='|' read -r n f body <<<"${c%%$'\n'*}"
  body="${c#*|*|}"
  if lc67_case "$n" "$f" "$body"; then
    lc67_bad+=" [$n が落ちない]"
  elif ! grep -qF '秘密・権限・公開・消す操作・マージの線' "$tmp/lc67-$n.out" || ! grep -qF "$f" "$tmp/lc67-$n.out"; then
    lc67_bad+=" [$n の落ちの文が例外の線かファイルを名指さない: $(tr '\n' ' ' <"$tmp/lc67-$n.out")]"
  fi
done
# 通る木: command の出力を照らす振る舞いの検査・$tmp の下の偽の文書を照らす行・結果を言う文だけの構造の検査・5 つの線の例外の注釈
lc67_pass_cases=(
  "p1|tests/b.sh|out2=\$(\"\$tmp/bin/andon\" bar 2>&1)
grep -qF '新しい出力の文です' <<<\"\$out2\" || die 'j'"
  "p2|tests/package/10-a.sh|grep -qF '偽の依頼書に書いた文' \"\$tmp/k/brief.md\" || fail \"k\""
  "p3|tests/package/10-a.sh|[ \"\$(grep -c '^## ' docs/x.md)\" = 3 ] && pass \"見出しは三つある\" || fail \"見出しの数が違う\""
  "p4|tests/b.sh|# 字面の例外: 権限 担当にマージを許さない文
grep -qF '担当はマージしない' package/skills/worker/SKILL.md || die 'l'"
  "p6|tests/b.sh|work() { cat \"\$1\" >/dev/null; }
work docs/a.md
grep -qF '偽の repo の差分を照らした' <<<\"\$out\" || die 'm'"
)
for c in "${lc67_pass_cases[@]}"; do
  IFS='|' read -r n f _ <<<"${c%%$'\n'*}"
  body="${c#*|*|}"
  lc67_case "$n" "$f" "$body" || lc67_bad+=" [$n が落ちる: $(tr '\n' ' ' <"$tmp/lc67-$n.out")]"
done
# 通る木: 今ある字面の行を書き換えるだけ（文の直しに合わせて決めた文を直す）
lc67_git checkout -q -B p5 base
sed -i 's/今ある決まりの文です/直した決まりの文です/' "$lc67_repo/tests/package/10-a.sh"
lc67_git add -A && lc67_git commit -q -m p5
python3 "$lc67_py" -C "$lc67_repo" --base base --head p5 >"$tmp/lc67-p5.out" 2>&1 || lc67_bad+=" [p5 が落ちる: $(tr '\n' ' ' <"$tmp/lc67-p5.out")]"
[ -z "$lc67_bad" ] && pass "67: 検査は字面の行を足した木 5 つで落ち、振る舞いの検査・書き換え・例外の注釈の木 6 つで通る" \
  || fail "67: 検査の自己確認が崩れた:$lc67_bad"
