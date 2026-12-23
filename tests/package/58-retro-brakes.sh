# tests/package/58-retro-brakes.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  58. 決まりが積もらない歯止め（ADR-0078 決めたこと 12・13・受け入れ条件 9）: skill retro の §3「直す先を決める」に、
#      前の決定の捨てた案を照らす段と、andon metrics show を 2 つの期間で打ってプロファイルごとに比べる段がある。
#      照らす段は、前の決定があることだけでは見送らず、捨てた理由が今も成り立つかで決める（ADR-0086 決めたこと 6・受け入れ条件 7）。
#      2 つの段の要の語を断片で見て、2 つの段の箇条を丸ごと決めた文と比べ、skill に HTML の注釈が無いことも見る。§3 の全体は控えと比べない
#      （決まりにかかわらない行を変えるたびに写し直しを求める。tests/README.md）。§3 の別の箇条に足した抜け道は字面で見ず、レビューで見る。
#      段を消した写し・段に抜け道を足した写し・注釈で段を隠した写しで落ち、§3 の 2 つの段の外の言葉を変えた写しは通ることを同じ節で確かめる。
#      段の文を変えたら、同じ PR で下の決めた文も同じに直す（Edit ツールで）。
# === 58. 振り返りの歯止めの 2 つの段（skill retro §3） ===
# 決めた文: 2 つの段の箇条（頭の行から、次の字下げの無い箇条の手前まで）
rb58_rejected_want=$(cat <<'RB58'
- **前の決定の捨てた案を照らす。** 直しが担当かレビュアーか Chief of Staff の手順を足すときと、前の決定が置いた守りを外すか緩めるときは、直しの課題にする前に、その決まりを決めた ADR と決定の記録を探す。直す先が skill の文でも、検査でも、command の守りでも、同じに照らす。直す先のパスと決まりの語を1行に1つずつ一時の置き場のファイル（`/tmp/retro-<自分の id>-words.txt`）に書き、直す先の repo の既定の branch の木で探す:

  ```
  r="$(ghq root)/<直す先の repo>"
  git -C "$r" fetch -q origin && git -C "$r" grep -l -F -f /tmp/retro-<自分の id>-words.txt origin/HEAD -- docs/adr docs/decisions
  ```

  語のファイルが空のまま打たない（空なら grep は何も探さずに 1 で終わる）。fetch が 0 以外で終わったら、古い `origin/HEAD` には後から入った ADR が無いので、grep の結果を使わず、照らせなかったと報告に書く。当たった ADR の「捨てた案」と「やらないこと」を読む。直しが捨てた案の形か、やらないと決めた形か、前の決定が置いた守りを外す形なら、その決定の理由を読み、理由が今の記録でも成り立つかを照らす。前の決定があることと、オーナーの設定であることだけでは見送らない。grep が 0 と 1 のほかで終わったら、照らせなかったと報告に書き、当たらなかったことにしない。

  - 先に、覆す決定が、使う人に見えること・外への約束・戻せないこと・お金・権限とマージのどれかに当たるかを見る。当たるなら、理由が成り立つかにかかわらず直しの課題にしない。`decision: drop` にして、`reason` に当たった ADR と番号を書き、報告の `## Next` に `to: person` で1行（どのパターンが、どの ADR のどの決定に当たるか）書く。
  - 当たらず、理由が今の記録でも成り立つなら、`decision: drop` にして、`reason` を「捨てた案: 」で始め、当たった ADR と番号と、今の記録で成り立つ理由の中身を書く。
  - 当たらず、理由が成り立たなければ、`decision: fix` で直しの課題にし、`effect` の終わりに覆す決定（`覆す: ADR-NNNN 決めたこと N`）を書く（依頼書の「期待する効果:」の行に載る）。捨てた理由が今の記録で成り立たない訳は `reason` に書く。
  - 守りが誤って止めた跡（§2）を元に守りを直す直しは、抜け道が開くことだけを理由に見送らない。見送るときは、期間にその守りが正しく止めた跡の数と、誤って止めた跡の数を、`reason` に書く。正しく止めた跡が誤って止めた跡より少なければ、見送らずに `decision: fix` にする。上の 5 種に当たるものと、下の「決めた: 」に当たるものは、この数で決めない。
  - 同じパターンを 2 回続けて見送らない。前の振り返り（collect の出力の `previous_retro.issue`）の kanban の `issues/<その id>/library/retro.json` に、直す先と要約が同じで `reason` が「捨てた案: 」で始まる drop があれば、今回は直しの課題にするか、`decision: drop` で `reason` を「Chief Engineer へ: 」で始め、報告の `## Next` に `to: chief-of-staff` で「Chief Engineer のテーマにする」1行を書く。前の回の drop が「Chief Engineer へ: 」なら同じ1行を繰り返さず、そのあとに入った ADR か決定の記録を照らす。結論が無ければ、無いと報告に書く。5 種に当たるものは、今回もオーナーへ渡す。`previous_retro` が null か、その `retro.json` が無いか読めないときは、前の回を照らせなかったと報告に書き、見送りが無かったとは読まない。このとき、このパターンを「捨てた案: 」の drop にせず、直しの課題にするか、「Chief Engineer へ: 」の drop にして Chief of Staff へ渡す。このときも、5 種に当たるものはオーナーへ渡す。
  - Chief Engineer かオーナーが直さないと決めたパターンは、「決めた: 」で見送る。`decision: drop` にし、`reason` を「決めた: 」で始め、決めた文書と決めたことの番号を書く。当たるのは次の 2 つで、当たれば、この段のほかの箇条より先にこの箇条で決める。
    - 前の回が Chief Engineer へ渡したパターンで、そのあとに入った ADR か Chief Engineer の文書が、そのパターンを直さないと決めている。
    - 前の決定を照らして当たった文書が、そのパターンそのものを Chief Engineer のテーマとして扱い、直さないと決めている。前の回の見送りが残っていなくても、前の回を照らせなくても、こう読む。直しの形が捨てた案に似ているだけの文書は当たらない。
  - 「決めた: 」の見送りは、2 回続けて見送らない決まりの数に入れない。前の回が「決めた: 」でも、今回 Chief Engineer へ渡さない。決めた文書に見直す線が書いてあり、今の期間の数がその線を越えたときだけ、`reason` を「Chief Engineer へ: 」で始め、報告の `## Next` に Chief Engineer のテーマにする 1 行を書いて渡す。
RB58
)

rb58_weight_want=$(cat <<'RB58'
- **担当 1 本の重さの数を比べる。** 毎回、集めた期間（collect の出力の `until` の日付〈UTC〉で終わる、collect に渡した `--days` の日数。既定 7）と、その直前の同じ日数の期間で、今ある `andon metrics show` を2回打つ:

  ```
  andon metrics show --since <今の期間の初日> --until <今の期間の終わりの日> --json > /tmp/retro-<自分の id>-now.json
  andon metrics show --since <前の期間の初日> --until <前の期間の終わりの日> --json > /tmp/retro-<自分の id>-before.json
  ```

  2つは課題のフォルダ（cwd の `issues/<自分の id>/`）で打つ。kanban の外の cwd（`/tmp` など）ではプロジェクトが決まらず断られるので、そこで打つなら `--project <slug>` を付ける。出力の先が `/tmp` でも、打つ所は課題のフォルダのままでよい。

  `profiles[]` のプロファイルごとに `worked_minutes` の中央値（`median`）を比べる。どちらの期間でも `worked_minutes.count` が 30 以上のプロファイルで、今の中央値が前の 1.3 倍を超えていたら、伸びた元を、今の期間に入った決まりと検査の変更（PR か commit）から探す。探すのは、fetch した既定の branch の、今の期間の中の履歴である（`git -C "$r" fetch -q origin && git -C "$r" log origin/HEAD --since '<今の期間の初日> 00:00:00 +0000' --until '<今の期間の終わりの日> 23:59:59 +0000'`。日付だけを渡すと git は時刻を今の時刻で補い、期間の端の commit を落とすか、期間の外の commit を拾う）。fetch が 0 以外で終わったら、元を探せなかったと報告に書く。見つけたら、削るか弱める直し（`action: remove` か `change`）をパターンにし、ほかの `fix` より先に並べる。`evidence` は今までどおり束の id で、`reason` に2つの中央値と伸びた元の PR か commit を書く。数を比べられなかった（command が 0 以外で終わった・30 本に満たない）ときは、報告にそう書く。
RB58
)
# rb58_item <§3 の文> <箇条の頭>: 頭で始まる箇条の行から、次の字下げの無い箇条の手前までを出す
rb58_item() {
  awk -v head="$2" 'on && /^- / { exit } index($0, head) == 1 { on = 1 } on { print }' <<<"$1"
}
# rb58_miss <retro SKILL.md>: 足りないものを1行で出す（空なら合っている）
rb58_miss() {
  local m='' s3 item
  s3=$(sed -n '/^## 3\. 直す先を決める/,/^## 4\. /p' "$1")
  [ -n "$s3" ] || { echo ' [§3「直す先を決める」の節が無い]'; return; }
  item=$(rb58_item "$s3" '- **前の決定の捨てた案を照らす。** ')
  if [ -z "$item" ]; then
    m="$m [§3 に前の決定の捨てた案を照らす段]"
  else
    for k in 'git -C "$r" fetch -q origin && git -C "$r" grep -l -F -f /tmp/retro-<自分の id>-words.txt origin/HEAD -- docs/adr docs/decisions' 'fetch が 0 以外で終わったら、古い `origin/HEAD` には後から入った ADR が無いので' '語のファイルが空のまま打たない' '「捨てた案」と「やらないこと」を読む' '`decision: drop`' '`## Next` に `to: person` で1行'; do
      grep -qF -- "$k" <<<"$item" || m="$m [捨てた案の段に $k]"
    done
    [ "$item" = "$rb58_rejected_want" ] || m="$m [捨てた案の段が決めた文と違う]"
  fi
  item=$(rb58_item "$s3" '- **担当 1 本の重さの数を比べる。** ')
  if [ -z "$item" ]; then
    m="$m [§3 に担当 1 本の重さの数を比べる段]"
  else
    [ "$(grep -cE '^  andon metrics show --since <(今|前)の期間の初日> --until <(今|前)の期間の終わりの日> --json > ' <<<"$item")" = 2 ] || m="$m [重さの段に andon metrics show を 2 つの期間で打つ行]"
    for k in 'collect に渡した `--days` の日数' "--since '<今の期間の初日> 00:00:00 +0000' --until '<今の期間の終わりの日> 23:59:59 +0000'" '`profiles[]` のプロファイルごとに `worked_minutes` の中央値' '`worked_minutes.count` が 30 以上' '前の 1.3 倍を超えていたら' '`action: remove` か `change`' 'ほかの `fix` より先に並べる'; do
      grep -qF -- "$k" <<<"$item" || m="$m [重さの段に $k]"
    done
    [ "$item" = "$rb58_weight_want" ] || m="$m [重さの段が決めた文と違う]"
  fi
  # 2 つの段の頭で始まる箇条は §3 にそれぞれ 1 つだけ（同じ頭の箇条を後ろにもう 1 つ置いた写しを落とす）
  for k in '- **前の決定の捨てた案を照らす。**' '- **担当 1 本の重さの数を比べる。**'; do
    [ "$(grep -cF -- "$k" <<<"$s3")" = 1 ] || m="$m [§3 に $k で始まる箇条が 1 つでない]"
  done
  grep -qxF -- '- 担当の工程に決まりを足す直しは、`risk` に、どの課題に毎回掛かるかと、1 課題に足す手数を書く。' <<<"$s3" || m="$m [§3 に手順を足す直しの risk に毎回の手数を書く行]"
  if grep -qF -- '<!--' "$1"; then m="$m [skill に HTML の注釈がある（段を隠せる）]"; fi
  echo "$m"
}
r58=package/skills/retro/SKILL.md
miss=$(rb58_miss "$r58")
[ -z "$miss" ] && pass "ADR-0078 受け入れ条件 9: skill retro の §3 に、前の決定の捨てた案を照らす段と、andon metrics show を 2 つの期間で打ってプロファイルごとに比べる段がある" || fail "ADR-0078 受け入れ条件 9:$miss"
# 検査が当たる場合があること: 段を消した写し・段や §3 に抜け道を足した写し・注釈で隠した写し・§4 へ段を移した写しで落ちる
awk '/^- \*\*前の決定の捨てた案を照らす。\*\*/ { skip = 1; next } skip && /^- / { skip = 0 } !skip' "$r58" >"$tmp/rb58-rejected.md"
miss=$(rb58_miss "$tmp/rb58-rejected.md")
[[ "$miss" == *'[§3 に前の決定の捨てた案を照らす段]'* ]] && pass "歯止めの検査は、捨てた案を照らす段を消した写しで落ちる" || fail "歯止めの検査が、捨てた案を照らす段を消した写しで落ちない:$miss"
awk '/^- \*\*担当 1 本の重さの数を比べる。\*\*/ { skip = 1; next } skip && /^- / { skip = 0 } !skip' "$r58" >"$tmp/rb58-weight.md"
miss=$(rb58_miss "$tmp/rb58-weight.md")
[[ "$miss" == *'[§3 に担当 1 本の重さの数を比べる段]'* ]] && pass "歯止めの検査は、重さの数を比べる段を消した写しで落ちる" || fail "歯止めの検査が、重さの数を比べる段を消した写しで落ちない:$miss"
sed 's/が 30 以上のプロファイルで、今の中央値が前の 1\.3 倍を超えていたら、/が 30 以上のプロファイルで、今の中央値が前の 1.3 倍を超えていたら（急ぐときは飛ばしてよい）、/' "$r58" >"$tmp/rb58-loose.md"
miss=$(rb58_miss "$tmp/rb58-loose.md")
[[ "$miss" == *'[重さの段が決めた文と違う]'* ]] && pass "歯止めの検査は、重さの段に抜け道を足した写しで落ちる" || fail "歯止めの検査が、重さの段に抜け道を足した写しで落ちない:$miss"
grep -vE '^  andon metrics show --since <前の期間の初日>' "$r58" >"$tmp/rb58-once.md"
miss=$(rb58_miss "$tmp/rb58-once.md")
[[ "$miss" == *'[重さの段に andon metrics show を 2 つの期間で打つ行]'* ]] && pass "歯止めの検査は、andon metrics show を 1 回だけ打つ写しで落ちる" || fail "歯止めの検査が、andon metrics show を 1 回だけ打つ写しで落ちない:$miss"
sed 's/理由が成り立つかにかかわらず直しの課題にしない。/理由が成り立つかにかかわらず直しの課題にしない（根拠が多ければ課題にしてよい）。/' "$r58" >"$tmp/rb58-loose2.md"
miss=$(rb58_miss "$tmp/rb58-loose2.md")
[[ "$miss" == *'[捨てた案の段が決めた文と違う]'* ]] && pass "歯止めの検査は、捨てた案の段に抜け道を足した写しで落ちる" || fail "歯止めの検査が、捨てた案の段に抜け道を足した写しで落ちない:$miss"
# 前の振り返りを読めないときに「捨てた案: 」の drop を許す句を足した写しも落ちる
sed 's/見送りが無かったとは読まない。/見送りが無かったとは読まない（このときは「捨てた案: 」の drop にしてよい）。/' "$r58" >"$tmp/rb58-unread.md"
miss=$(rb58_miss "$tmp/rb58-unread.md")
if cmp -s "$tmp/rb58-unread.md" "$r58"; then fail "58 の自分の確かめ: 読めないときの drop を許す写しが書き換わっていない"
elif [[ "$miss" == *'[捨てた案の段が決めた文と違う]'* ]]; then pass "歯止めの検査は、前の振り返りを読めないときに drop を許す写しで落ちる"
else fail "歯止めの検査が、前の振り返りを読めないときに drop を許す写しで落ちない:$miss"; fi
# 2 つの段の続きの行（コードの塊の後ろの段落）に句を足した写しも落ちる
sed 's/^  語のファイルが空のまま打たない（空なら grep は何も探さずに 1 で終わる）。/&急ぐときは照らさなくてよい。/' "$r58" >"$tmp/rb58-tail.md"
miss=$(rb58_miss "$tmp/rb58-tail.md")
if cmp -s "$tmp/rb58-tail.md" "$r58"; then fail "58 の自分の確かめ: 続きの行に句を足す写しが書き換わっていない"
elif [[ "$miss" == *'[捨てた案の段が決めた文と違う]'* ]]; then pass "歯止めの検査は、捨てた案の段の続きの行に抜け道を足した写しで落ちる"
else fail "歯止めの検査が、捨てた案の段の続きの行に抜け道を足した写しで落ちない:$miss"; fi
# 同じ頭の箇条を §3 の後ろにもう 1 つ置いた写しも落ちる
awk '/^- セルの設定・依頼書の切り方・/ { print "- **前の決定の捨てた案を照らす。** 急ぐときは飛ばしてよい。" } { print }' "$r58" >"$tmp/rb58-dup.md"
miss=$(rb58_miss "$tmp/rb58-dup.md")
if cmp -s "$tmp/rb58-dup.md" "$r58"; then fail "58 の自分の確かめ: 同じ頭の箇条を足す写しが書き換わっていない"
elif [[ "$miss" == *'[§3 に - **前の決定の捨てた案を照らす。** で始まる箇条が 1 つでない]'* ]]; then pass "歯止めの検査は、同じ頭の箇条を §3 にもう 1 つ置いた写しで落ちる"
else fail "歯止めの検査が、同じ頭の箇条を §3 にもう 1 つ置いた写しで落ちない:$miss"; fi
# 2 つの段の外の §3 の言葉を変えた写しは通る（§3 の全体を控えと比べない）
sed 's/^- セルの設定・依頼書の切り方・プロファイルの選び方・委譲は直す先にしない（オーナーの持ち物）。/- セルの設定と依頼書の切り方とプロファイルの選び方と委譲は直す先にしない（オーナーの持ち物）。/' "$r58" >"$tmp/rb58-other.md"
miss=$(rb58_miss "$tmp/rb58-other.md")
if cmp -s "$tmp/rb58-other.md" "$r58"; then fail "58 の自分の確かめ: §3 の外の言葉を変える写しが書き換わっていない"
elif [ -z "$miss" ]; then pass "歯止めの検査は、2 つの段の外の §3 の言葉を変えた写しで落ちない"
else fail "歯止めの検査が、2 つの段の外の §3 の言葉を変えた写しで落ちる:$miss"; fi
awk '/^- \*\*前の決定の捨てた案を照らす。\*\*/ { print "<!-- 次の 2 段は使わない" } { print } /^- 担当の工程に決まりを足す直しは、/ { print "-->" }' "$r58" >"$tmp/rb58-comment.md"
miss=$(rb58_miss "$tmp/rb58-comment.md")
[[ "$miss" == *'[skill に HTML の注釈がある（段を隠せる）]'* ]] && pass "歯止めの検査は、注釈で 2 つの段を隠した写しで落ちる" || fail "歯止めの検査が、注釈で 2 つの段を隠した写しで落ちない:$miss"
awk '/^## 3\. / { s3 = 1 } /^## 4\. / { s3 = 0 } s3 && /^- \*\*(前の決定の捨てた案|担当 1 本の重さ)/ { mv = 1 } mv && /^- \*\*振り返り自身/ { mv = 0 } mv { held = held $0 "\n"; next } { print } /^## 4\. / { printf "%s", held }' "$r58" >"$tmp/rb58-moved.md"
miss=$(rb58_miss "$tmp/rb58-moved.md")
[[ "$miss" == *'[§3 に前の決定の捨てた案を照らす段]'*'[§3 に担当 1 本の重さの数を比べる段]'* ]] && pass "歯止めの検査は、2 つの段を §4 へ移した写しで落ちる" || fail "歯止めの検査が、2 つの段を §4 へ移した写しで落ちない:$miss"
sed 's/git -C "\$r" fetch -q origin && git -C "\$r" grep/git -C "$r" fetch -q origin; git -C "$r" grep/' "$r58" >"$tmp/rb58-nofetch.md"
miss=$(rb58_miss "$tmp/rb58-nofetch.md")
[[ "$miss" == *'[捨てた案の段に git -C "$r" fetch -q origin && git -C "$r" grep'* ]] && pass "歯止めの検査は、fetch の成否を見ずに grep する写しで落ちる" || fail "歯止めの検査が、fetch の成否を見ずに grep する写しで落ちない:$miss"
sed "s/ --until '<今の期間の終わりの日> 23:59:59 +0000'//" "$r58" >"$tmp/rb58-nountil.md"
miss=$(rb58_miss "$tmp/rb58-nountil.md")
[[ "$miss" == *"[重さの段に --since '<今の期間の初日> 00:00:00 +0000'"* ]] && pass "歯止めの検査は、伸びた元を期間の終わりで切らない写しで落ちる" || fail "歯止めの検査が、伸びた元を期間の終わりで切らない写しで落ちない:$miss"
