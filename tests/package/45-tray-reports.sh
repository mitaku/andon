# tests/package/45（報告の出し方） — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  45. 報告の出し方（ADR-0064 決めたこと 13・14・受け入れ条件 17 のうち、ADR-0094 が変えなかった所）。報告を集めて読む場所の名前は、
#      この節では書かない（tests/ の下で名指してよいのは振り分けの道具だけ。workflow_test.go の TestWorkflowTrayOnlyInTrayJob）。文の形で照らす。
#      CE の skill の骨格 3（入口）に、3行を超えるか表を含む報告を `andon file publish` で出す決まりと、ダイアログでは URL を問いの本文にも
#      書くことがあり、表や代案を本文に出す古い文が無い。骨格 7（出口）に `andon file publish` がある。
#      environment.md の「オーナーに見せる」の節に、報告を集めて読む場所へ出す `andon file publish` の文があり、「`files/` へ出し」が無い。
#      決まりの行に打ち消し（出さず・使わず・ではなく など）があれば、語が残っていても落とす。
#      どの検査も、その文を消した写し・節の外へ動かした写し・語を残して意味を逆にした写しで当たることを確かめる。
#      CoS の返事の線と担当の報告の文（ADR-0094 決めたこと 5・6・8）は照らさない（字面を固定する検査を足さない。ADR-0086 決めたこと 9）。
# === 45. 報告の出し方（ADR-0064 受け入れ条件 17） ===
# block <file> <始まりの正規表現> <終わりの正規表現>: 始まりの行から、終わりの行の手前までを出す（始まりが無ければ空）
block() { awk -v a="$2" -v b="$3" 'on && $0 ~ b {exit} $0 ~ a {on=1} on' "$1"; }
# negated <文>: 決まりの行が打ち消しの形なら真
negated() { grep -qE '出さず|出さない|使わず|使わない|ではなく|書かず|書かない|やめる|しない' <<<"$1"; }
# tray_miss <CE SKILL.md> <environment.md>: 足りないものを1行で出す（空なら合っている）
tray_miss() {
  local m='' ce3 ce3r ce7 env envp w
  ce3=$(block "$1" '^3[.] [*][*]入口: ' '^4[.] [*][*]')
  ce3r=$(grep -F '3行を超えるか表を含む' <<<"$ce3" | grep -F '`andon file publish')
  if [ -z "$ce3r" ]; then
    m="$m [CE の骨格 3（入口）に andon file publish で出す決まりが無い]"
  else
    for w in 'にも届かなければ `files/` のパス' '問いは返事の本文かダイアログに残す' 'URL を問いの本文' '委譲の `publish` の値に依らない'; do
      grep -qF "$w" <<<"$ce3r" || m="$m [CE の骨格 3 の決まりに「$w」が無い]"
    done
    if negated "$ce3r"; then m="$m [CE の骨格 3 の決まりが打ち消しの形]"; fi
  fi
  if grep -qF '表・代案・自由記述の添削は本文に出し' "$1"; then m="$m [CE の skill に表や代案を本文に出す古い文が残る]"; fi
  ce7=$(block "$1" '^7[.] [*][*]出口: ' '^8[.] [*][*]' | grep -F '`andon file publish`')
  if [ -z "$ce7" ] || negated "$ce7"; then m="$m [CE の骨格 7（出口）に andon file publish で出す決まりが無い]"; fi
  env=$(block "$2" '^## オーナーに見せる$' '^## ')
  envp=$(grep -F '`andon file publish <file>`' <<<"$env" | grep -F 'セルが出した報告を集めて読む場所）へ出し')
  if [ -z "$envp" ] || negated "$envp"; then m="$m [environment.md の「オーナーに見せる」に報告の場所へ出す andon file publish の文が無い]"; fi
  if grep -qF '`files/` へ出し' "$2"; then m="$m [environment.md に「files/ へ出し」が残る]"; fi
  echo "$m"
}
te=package/skills/chief-engineer/SKILL.md tn=package/environment.md
miss=$(tray_miss "$te" "$tn")
[ -z "$miss" ] && pass "ADR-0064 受け入れ条件 17: CE の skill と environment.md に報告の出し方が書いてある" \
  || fail "ADR-0064 受け入れ条件 17:$miss"
# 検査が当たる場合があること: 文を消した写し・節の外へ動かした写し・古い文を戻した写し・語を残して意味を逆にした写し
# t17 <説明> <期待する印> <CE> <env>
t17() {
  local got
  got=$(tray_miss "$3" "$4")
  if [[ "$got" == *"$2"* ]]; then pass "ADR-0064 受け入れ条件 17: $1で当たる"; else fail "ADR-0064 受け入れ条件 17: $1で当たらない: [$got]"; fi
}
# mv_after <file> <動かす行> <この正規表現の行の後ろへ>: 行を消して、印の行の後ろへ置いた写しを出す
mv_after() { grep -vxF -e "$2" "$1" | awk -v l="$2" -v at="$3" '{print} $0 ~ at {print l}'; }
# moved <写し> <行>: 動かした写しを作れたかを見る（作れないと、空の写しで当たったことになる）
moved() { grep -qxF -e "$2" "$1" || fail "ADR-0064 受け入れ条件 17: 動かした写しを作れない（$1）"; }
# CE: 入口の決まりを骨格 1（読む）の下へ動かした写し（ファイルのどこかにあるだけでは足りない）
cl=$(grep -F '3行を超えるか表を含む' "$te" | sed -n 1p)
mv_after "$te" "$cl" '^1[.] [*][*]読む' >"$tmp/t-ce.md"; moved "$tmp/t-ce.md" "$cl"
t17 "CE の入口の決まりを骨格 1 へ動かした写し" '[CE の骨格 3（入口）に andon file publish で出す決まりが無い]' "$tmp/t-ce.md" "$tn"
sed 's/問いは返事の本文かダイアログに残す/問いもファイルに書く/' "$te" >"$tmp/t-ce.md"
t17 "CE の入口から問いを本文に残す文を消した写し" '[CE の骨格 3 の決まりに「問いは返事の本文かダイアログに残す」が無い]' "$tmp/t-ce.md" "$tn"
sed 's/URL を問いの本文/URL を返事/' "$te" >"$tmp/t-ce.md"
t17 "CE の入口からダイアログの問いに URL を書く文を消した写し" '[CE の骨格 3 の決まりに「URL を問いの本文」が無い]' "$tmp/t-ce.md" "$tn"
sed "s/\`andon file publish <file> --title <タイトル>\` で出し、返事には/\`andon file publish\` は使わず本文に出し、返事には/" "$te" >"$tmp/t-ce.md"
t17 "CE の入口を語を残して打ち消した写し" '[CE の骨格 3 の決まりが打ち消しの形]' "$tmp/t-ce.md" "$tn"
{ cat "$te"; echo '   表・代案・自由記述の添削は本文に出し、決断そのものだけをダイアログで1問ずつ取る。'; } >"$tmp/t-ce.md"
t17 "CE に表や代案を本文に出す古い文を戻した写し" '[CE の skill に表や代案を本文に出す古い文が残る]' "$tmp/t-ce.md" "$tn"
sed '/^7\. \*\*出口: /s/`andon file publish`/別の口/' "$te" >"$tmp/t-ce.md"
t17 "CE の出口から andon file publish を消した写し" '[CE の骨格 7（出口）に andon file publish で出す決まりが無い]' "$tmp/t-ce.md" "$tn"
sed '/^7\. \*\*出口: /s/`andon file publish` で出し/`andon file publish` では出さず/' "$te" >"$tmp/t-ce.md"
t17 "CE の出口を語を残して打ち消した写し" '[CE の骨格 7（出口）に andon file publish で出す決まりが無い]' "$tmp/t-ce.md" "$tn"
# どこにも届かず files/ のパスが返るときの書き方（返事に URL だけを求めると、その場合に届ける道が無い）を消した写し
sed 's/にも届かなければ `files\/` のパス/にも届かなければ何も/' "$te" >"$tmp/t-ce.md"
t17 "CE の入口から files/ のパスの場合を消した写し" '[CE の骨格 3 の決まりに「にも届かなければ `files/` のパス」が無い]' "$tmp/t-ce.md" "$tn"
# environment.md: 報告の場所へ出す文を古い文に戻した写し・語を残して打ち消した写し
sed 's/^- 生成した HTML などは `andon file publish <file>` で .*$/- 生成した HTML などは `andon file publish <file>` で `files\/` へ出し、返った URL を伝える。/' "$tn" >"$tmp/t-env.md"
t17 "environment.md の publish の文を古い文に戻した写し" '[environment.md の「オーナーに見せる」に報告の場所へ出す andon file publish の文が無い]' "$te" "$tmp/t-env.md"
t17 "environment.md の publish の文を古い文に戻した写し" '[environment.md に「files/ へ出し」が残る]' "$te" "$tmp/t-env.md"
sed '/^- 生成した HTML などは /s/読む場所）へ出し、/読む場所）へ出し、ではなく files\/ に写し、/' "$tn" >"$tmp/t-env.md"
t17 "environment.md の publish の文を「ではなく」と打ち消した写し" '[environment.md の「オーナーに見せる」に報告の場所へ出す andon file publish の文が無い]' "$te" "$tmp/t-env.md"
