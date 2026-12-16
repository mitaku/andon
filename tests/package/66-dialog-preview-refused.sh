# ダイアログが preview を断るときの道（2026-12-16 の決定 docs/decisions/2026-12-16-dialog-preview-refused.md）:
# chief-engineer の骨格 2・ask-one-by-one §2 の 2・design.md §1.8 の骨格 2 が、断られたら preview を外して聞き直し、
# 絵や比べる物は3行以内なら question に入れ、超えれば andon file publish の出力の1行を question に書くと言う。
# 返事の本文に書いて見せるときはダイアログを使わず本文の問いで聞き直し、本文を question から指す道（ダイアログの間は本文が見えない）を書かない
ce=package/skills/chief-engineer/SKILL.md
aobo=package/skills/ask-one-by-one/SKILL.md
ce2=$(sed -n '/^2\. \*\*入口: 言い直しと前提/,/^3\. \*\*入口/p' "$ce")
aobo2=$(sed -n '/^2\. \*\*Chief Engineer は、選択肢で答えられる問いをダイアログで出す\*\*/,/^3\. /p' "$aobo")
d18=$(sed -n '/^### 1\.8 /,/^### 1\.9 /p' docs/design.md | grep '^2\. \*\*入口')
refused() {
  grep -q 'preview を断る' <<<"$1" \
    && grep -q 'preview を外して' <<<"$1" \
    && grep -q 'andon file publish.*出力の1行を[^。]*question' <<<"$1" \
    && grep -q '3行以内なら[^。]*question に入れ' <<<"$1" \
    && grep -q '返事の本文に書[^。]*ダイアログを使わず本文の問いで聞き直す' <<<"$1" \
    && ! grep -q 'question で本文' <<<"$1"
}
for pair in "chief-engineer の骨格 2:ce2" "ask-one-by-one §2 の 2:aobo2" "design.md §1.8 の骨格 2:d18"; do
  name=${pair%%:*}
  var=${pair##*:}
  refused "${!var}" && pass "preview を断られたときの道が $name にある" || fail "$name に、preview を断られたときの道（preview を外す・3行以内なら question に・超えれば publish の出力の1行を question に・本文に書くなら本文の問いで聞き直す）が無いか、本文を question から指す道がある"
done
refused 'ダイアログが preview を断るときは、preview を外して聞き直す。3行以内なら question に入れる。andon file publish で出し、出力の1行を question に書く。返事の本文に書くときは、ダイアログを使わず本文の問いで聞き直す。' \
  && ! refused 'ダイアログが preview を断るときは、preview を外して聞き直す。3行以内なら question に入れる。andon file publish で出し、出力の1行を question に書く。返事の本文に書くときは、ダイアログを使わず本文の問いで聞き直す。返事の本文に書いて、question で本文を見るよう書いてもよい。' \
  && ! refused 'ダイアログが preview を断るときは、andon file publish で出して URL を問いの本文に書くか、返事の本文に書いてから聞き直す。' \
  && pass "preview の検査の語が当たる文に当たり、足りない文に当たらない（検査が見ている）" || fail "preview の検査の語が何も見ていない"
