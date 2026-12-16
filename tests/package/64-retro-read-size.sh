# tests/package/64-retro-read-size.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  64. 毎回読む 3 つの文の字数の見張り（ADR-0084 決めたこと 5・6・7・8・9、受け入れ条件 4・5）:
#      skill retro の §3 の「担当 1 本の重さの数を比べる」の次の箇条に、3 つの文を「前」と「今」の commit で数え、5,000 字刻みの線を
#      越えた回に ## Next へ「毎回読む文を縮める:」の行を書く段があり、§7 の報告の書式の囲いの中に「毎回読む文:」の行（今の commit を
#      持つ。## Next の前）と、## Next の行（## Next と ## Remember の間）がある。
#      手引き playbooks/retro.md の 3「報告が届いたら」の最後の続きの行（すぐ次が 4）に、縮める課題を切る手順がある。手順の見出しの
#      並び 1〜7 は変わらない。段と 3 つの行は、要の語を断片で見て、丸ごと決めた文と比べる。§3 と手引きの全体は控えと比べない
#      （tests/README.md）。§3・§5 のほかの箇条や段の前の箇条に足した抜け道は字面で見ず、レビューで見る（節 58 と同じ）。
#      段を消した写し・刻みを 5,000 でない数に変えた写し・数えられない回も線を読む写し・§7 の行を消すか緩めるか囲いの外へ移した写し・
#      ## Next の行を ## Remember の下へ移した写し・段を別の位置へ移した写し・手引きの行を消すか 3 の外へ移すか下に抜け道の行を足した
#      写し・手順の番号を変えた写し・同じ頭の段をもう 1 つ置いた写しで落ち、段の外の言葉を変えた写しは通ることを同じ節で確かめる。
#      段か行の文を変えたら、同じ PR で下の決めた文も同じに直す（Edit ツールで）。
# === 64. 毎回読む文の字数を数える段（skill retro §3・§7）と、縮める課題を切る行（手引き retro.md の 3） ===
# 決めた文: §3 の段の箇条（頭の行から、次の字下げの無い箇条の手前まで）
rs64_item_want=$(cat <<'RS64'
- **毎回読む文の字数を数える。** プロジェクトの `repos` に `package/skills/worker/SKILL.md` を持つ repo（Andon の repo）があるときだけ、毎回、3 つの文（`package/skills/worker/SKILL.md`・`AGENTS.md`・`REVIEW.md`）の字数を「前」と「今」の 2 つの commit で数える。無いときは、この段を飛ばし、報告の「毎回読む文:」の行も書かない。「今」は、fetch した既定の branch の先頭の commit である。「前」は、前の振り返り（collect の出力の `previous_retro.issue`。報告は `kanban show <id>` で読む）の報告の「毎回読む文:」の行が「今」として書いた commit である。前の振り返りが無いか、その報告に行が無いか、行に commit が無いときは、境目（`boundary`）の時刻に既定の branch の先頭だった commit を「前」にする。境目も無いときは、集めた期間の初めの時刻（`since`）を使う:

  ```
  r="$(ghq root)/<repo>"; e=''
  git -C "$r" fetch -q origin || e='fetch が 0 以外で終わった'
  now=$(git -C "$r" rev-parse origin/HEAD)
  was=<前の報告の行の commit>   # 無ければ: was=$(git -C "$r" rev-list -1 --before='<境目か since>' origin/HEAD)
  git -C "$r" cat-file -e "${was:-?}^{commit}" && git -C "$r" cat-file -e "${now:-?}^{commit}" || e="${e:-前か今の commit が引けない}"
  for c in "$was" "$now"; do t=0; for f in package/skills/worker/SKILL.md AGENTS.md REVIEW.md; do k=0; if git -C "$r" cat-file -e "$c:$f" 2>/dev/null; then k=$(git -C "$r" show "$c:$f" | LC_ALL=C.UTF-8 wc -m); elif [ "$c" = "$now" ]; then e="${e:-今の $f が無い}"; fi; echo "${c:0:12} $f $k"; t=$((t + k)); done; echo "${c:0:12} 合計 $t"; [ "$c" = "$was" ] && p=$t; done
  if [ -n "$e" ]; then echo "数えられない: $e"; elif [ $((t / 5000)) -gt $((p / 5000)) ]; then echo "線 $((t / 5000 * 5000)) 字を越えた"; else echo "線は越えていない"; fi
  ```

  最後の行が「数えられない:」を出したら（fetch が 0 以外で終わった・前か今の commit が引けない・今の時点に文が無い）、字数を使わず、数えられなかったと理由を報告の行に書く（その行には commit を書かないので、次の回は境目の時刻で比べる）。「前」の時点にまだ無かった文は 0 字と数える。今の合計を 5,000 で割った商が、前の合計を 5,000 で割った商より大きいとき、線を越えたと読む。越えた線は、今の合計以下でいちばん大きい 5,000 の倍数である。線を越えた回は、報告の `## Next` に「毎回読む文を縮める:」で始まる「課題に切る」の 1 行（越えた線と、合計の前と今と、文ごとの前と今）を書き、`report.json` の `next` に `to: issue` で写す。パターンにはしない。開いている縮める課題があるかは見ない（切るかは Chief of Staff が決める）。
RS64
)
# 決めた文: §7 の報告の書式の 2 つの行
rs64_s7_want='毎回読む文: 合計 前 <字> → 今 <字>（worker skill <前>→<今>・AGENTS.md <前>→<今>・REVIEW.md <前>→<今>）。<線 <N> 字を越えた か 線は越えていない>。前 <commit の先頭 12 桁>（<前の報告の行・境目・since のどれで決めたか>）、今 <commit の先頭 12 桁>。<数えられなければ「数えられなかった（<理由>）」だけを書き、commit を書かない。Andon の repo の無いプロジェクトでは行ごと書かない>'
rs64_next_want='- 毎回読む文を縮める: 線 <N> 字を越えた。合計 前 <字> → 今 <字>（worker skill <前>→<今>・AGENTS.md <前>→<今>・REVIEW.md <前>→<今>）   ← 線を越えた回だけ（§3）'
# 決めた文: 手引きの 3 の最後の続きの行
rs64_pb_want=$(cat <<'RS64'
   報告の `## Next` に「毎回読む文を縮める:」で始まる行があれば、縮める課題を 1 件切る（ADR-0084 決めたこと 8・9）。先に `l=$(kanban list --json) && jq -nr 'input | if type == "array" then .[] else error("一覧でない") end | select((.title // "") | startswith("毎回読む文を縮める")) | .id' <<<"$l"` で開いている縮める課題を探し、1 件でもあれば切らない。この command が 0 以外で終わったとき（`kanban list` が失敗した・出力が空か一覧でない）も切らない。無ければ、タイトルを「毎回読む文を縮める: 線 <越えた線> 字」にして、Andon の repo に `andon issue create` で切る（`review=on`・`estimate=small`。`cut.md`）。依頼書には、行の数（合計と文ごとの前と今）と、戻す先と、直し方と、完了条件を書く。戻す先は、合計を越えた線より 1,000 字以上下である。直し方は、削るか、要るときだけ読む文書へ移すことで、決まりの中身は変えない。削ってよいのは、ほかの行と重なる文と、守る検査か command が在って文が要らなくなった行である。移す先は、場面ごとの文書か、要るときだけ読む skill と手引きである。文を固定している検査は同じ PR で直す。完了条件は、「main の上で、合計が越えた線より 1,000 字以上少ない」か、「戻せなかった分の理由が報告にある」のどちらかである。戻せずに終わっても、オーナーへの問いにしない。
RS64
)
# 手引きの手順の見出しの並び（番号を変えない）
rs64_steps_want='1. **足す**|2. **起動する**|3. **報告が届いたら**|4. **当てる**|5. **続ける**|6. **オーナーへ**|7. **止める**|'
# rs64_miss <retro SKILL.md> <playbooks/retro.md>: 足りないものを1行で出す（空なら合っている）
rs64_miss() {
  local m='' s3 fence item prev p3 k
  s3=$(sed -n '/^## 3\. 直す先を決める/,/^## 4\. /p' "$1")
  [ -n "$s3" ] || m="$m [§3「直す先を決める」の節が無い]"
  item=$(awk -v head='- **毎回読む文の字数を数える。** ' 'on && /^- / { exit } index($0, head) == 1 { on = 1 } on { print }' <<<"$s3")
  if [ -z "$item" ]; then
    m="$m [§3 に毎回読む文の字数を数える段]"
  else
    for k in 'package/skills/worker/SKILL.md AGENTS.md REVIEW.md' 'LC_ALL=C.UTF-8 wc -m' "rev-list -1 --before='<境目か since>' origin/HEAD" 'if [ -n "$e" ]; then echo "数えられない: $e"' '$((t / 5000)) -gt $((p / 5000))' '$((t / 5000 * 5000))' '5,000 で割った商' '`previous_retro.issue`' '「毎回読む文を縮める:」で始まる「課題に切る」の 1 行' '`to: issue`' 'パターンにはしない'; do
      grep -qF -- "$k" <<<"$item" || m="$m [段に $k]"
    done
    [ "$item" = "$rs64_item_want" ] || m="$m [段が決めた文と違う]"
    # 段は「担当 1 本の重さの数を比べる」の次の箇条（ADR-0084 決めたこと 5 の細部）
    prev=$(awk -v head='- **毎回読む文の字数を数える。** ' 'index($0, head) == 1 { print last; exit } /^- / { last = $0 }' <<<"$s3")
    [[ "$prev" == '- **担当 1 本の重さの数を比べる。** '* ]] || m="$m [段が重さの段の次でない]"
  fi
  [ "$(grep -cF -- '- **毎回読む文の字数を数える。**' <<<"$s3")" = 1 ] || m="$m [§3 に毎回読む文の段が 1 つでない]"
  # §7 の報告の書式の囲い（最初の ``` から次の ``` まで）の中で、行の位置を見る
  fence=$(sed -n '/^## 7\. 報告して返す/,$p' "$1" | awk '/^```/ { n++; next } n == 1')
  awk -v a="$rs64_s7_want" '$0 == "## Next" { exit } $0 == a { f = 1 } END { exit !f }' <<<"$fence" || m="$m [§7 の書式の ## Next の前に毎回読む文の行]"
  awk -v a="$rs64_next_want" '$0 == "## Next" { on = 1; next } $0 == "## Remember" { on = 0 } on && $0 == a { f = 1 } END { exit !f }' <<<"$fence" || m="$m [§7 の書式の ## Next に毎回読む文を縮める行]"
  p3=$(sed -n '/^3\. \*\*報告が届いたら\*\*/,/^4\. /p' "$2")
  grep -qxF -- "$rs64_pb_want" <<<"$p3" || m="$m [手引きの 3 に縮める課題を切る行]"
  # 決めた行は 3 の最後の行（すぐ次が 4。下に抜け道の行を足させない）
  [ "$(grep -A1 -xF -- "$rs64_pb_want" "$2" | sed -n 2p)" = "$(grep -m1 '^4\. ' "$2")" ] || m="$m [手引きの行のすぐ次が 4 でない]"
  [ "$(grep -cF -- '「毎回読む文を縮める:」で始まる行があれば' "$2")" = 1 ] || m="$m [手引きに縮める課題を切る行が 1 つでない]"
  [ "$(grep -oE '^[0-9]+\. \*\*[^*]+\*\*' "$2" | tr '\n' '|')" = "$rs64_steps_want" ] || m="$m [手引きの手順の番号]"
  if grep -qF -- '<!--' "$1" || grep -qF -- '<!--' "$2"; then m="$m [HTML の注釈がある（段を隠せる）]"; fi
  echo "$m"
}
r64=package/skills/retro/SKILL.md
p64=package/skills/chief-of-staff/playbooks/retro.md
miss=$(rs64_miss "$r64" "$p64")
[ -z "$miss" ] && pass "ADR-0084 受け入れ条件 4・5: skill retro の §3 と §7 に毎回読む文の字数を数える段と行があり、手引きの 3 に縮める課題を切る行がある" || fail "ADR-0084 受け入れ条件 4・5:$miss"
# 検査が当たる場合があること
# rs64_case <説明> <落ちたと読む印（空なら通ると読む）> <skill の写し> [<手引きの写し>]
rs64_case() {
  local got
  if cmp -s "$3" "$r64" && cmp -s "${4:-$p64}" "$p64"; then fail "64 の自分の確かめ: $1 が書き換わっていない"; return; fi
  got=$(rs64_miss "$3" "${4:-$p64}")
  if [ -z "$2" ]; then
    [ -z "$got" ] && pass "毎回読む文の検査は、$1で落ちない" || fail "毎回読む文の検査が、$1で落ちる:$got"
  else
    [[ "$got" == *"$2"* ]] && pass "毎回読む文の検査は、$1で落ちる" || fail "毎回読む文の検査が、$1で落ちない:$got"
  fi
}
awk '/^- \*\*毎回読む文の字数を数える。\*\*/ { skip = 1; next } skip && /^- / { skip = 0 } !skip' "$r64" >"$tmp/rs64-gone.md"
rs64_case '段を消した写し' '[§3 に毎回読む文の字数を数える段]' "$tmp/rs64-gone.md"
sed 's|\$((t / 5000))|$((t / 4000))|; s|\$((p / 5000))|$((p / 4000))|; s|\$((t / 5000 \* 5000))|$((t / 4000 * 4000))|' "$r64" >"$tmp/rs64-step.md"
rs64_case '刻みを 4000 に変えた写し' '[段が決めた文と違う]' "$tmp/rs64-step.md"
sed 's/今の合計を 5,000 で割った商が、前の合計を 5,000 で割った商より/今の合計を 10,000 で割った商が、前の合計を 10,000 で割った商より/' "$r64" >"$tmp/rs64-prose.md"
rs64_case '読み方の刻みを 10,000 に変えた写し' '[段に 5,000 で割った商]' "$tmp/rs64-prose.md"
sed 's/^  if \[ -n "\$e" \]; then echo "数えられない: \$e"; elif /  [ -n "$e" ] \&\& echo "数えられない: $e"; if /' "$r64" >"$tmp/rs64-noguard.md"
rs64_case '数えられない回も線を読む写し' '[段に if [ -n "$e" ]; then echo "数えられない: $e"]' "$tmp/rs64-noguard.md"
sed 's/パターンにはしない。開いている/パターンにはしない。急ぐときは書かなくてよい。開いている/' "$r64" >"$tmp/rs64-loose.md"
rs64_case '段に抜け道を足した写し' '[段が決めた文と違う]' "$tmp/rs64-loose.md"
awk '/^- セルの設定・依頼書の切り方・/ { print "- **毎回読む文の字数を数える。** 急ぐときは飛ばしてよい。" } { print }' "$r64" >"$tmp/rs64-dup.md"
rs64_case '同じ頭の段を §3 にもう 1 つ置いた写し' '[§3 に毎回読む文の段が 1 つでない]' "$tmp/rs64-dup.md"
awk '/^- \*\*毎回読む文の字数を数える。\*\*/ { mv = 1 } mv && /^- 担当の工程に決まりを足す直しは/ { mv = 0; print; printf "%s", held; next } mv { held = held $0 "\n"; next } { print }' "$r64" >"$tmp/rs64-order.md"
rs64_case '段を重さの段の次でない位置へ移した写し' '[段が重さの段の次でない]' "$tmp/rs64-order.md"
grep -v '^毎回読む文: 合計 前' "$r64" >"$tmp/rs64-s7.md"
rs64_case '§7 の毎回読む文の行を消した写し' '[§7 の書式の ## Next の前に毎回読む文の行]' "$tmp/rs64-s7.md"
sed 's/^毎回読む文: 合計 前 <字> → 今 <字>（worker skill <前>→<今>・AGENTS.md <前>→<今>・REVIEW.md <前>→<今>）。/毎回読む文: 合計 前 <字> → 今 <字>（）。/' "$r64" >"$tmp/rs64-s7loose.md"
rs64_case '§7 の行から文ごとの数を消した写し' '[§7 の書式の ## Next の前に毎回読む文の行]' "$tmp/rs64-s7loose.md"
sed 's/、今 <commit の先頭 12 桁>。/。/' "$r64" >"$tmp/rs64-nocommit.md"
rs64_case '§7 の行から今の commit を消した写し' '[§7 の書式の ## Next の前に毎回読む文の行]' "$tmp/rs64-nocommit.md"
awk 'index($0, "毎回読む文: 合計 前") == 1 { held = $0; next } { print } /^- 直しが届いたら/ { print held }' "$r64" >"$tmp/rs64-s7out.md"
rs64_case '§7 の行を書式の囲いの外へ移した写し' '[§7 の書式の ## Next の前に毎回読む文の行]' "$tmp/rs64-s7out.md"
sed 's/   ← 線を越えた回だけ（§3）$/   ← 毎回書く/' "$r64" >"$tmp/rs64-every.md"
rs64_case '## Next の行の「越えた回だけ」を消した写し' '[§7 の書式の ## Next に毎回読む文を縮める行]' "$tmp/rs64-every.md"
awk 'index($0, "- 毎回読む文を縮める: 線") == 1 { held = $0; next } { print } $0 == "## Remember" { print held }' "$r64" >"$tmp/rs64-remember.md"
rs64_case '## Next の行を ## Remember の下へ移した写し' '[§7 の書式の ## Next に毎回読む文を縮める行]' "$tmp/rs64-remember.md"
grep -vF '「毎回読む文を縮める:」で始まる行があれば' "$p64" >"$tmp/rs64-pb-gone.md"
rs64_case '手引きの行を消した写し' '[手引きの 3 に縮める課題を切る行]' "$r64" "$tmp/rs64-pb-gone.md"
awk 'index($0, "「毎回読む文を縮める:」で始まる行があれば") { held = $0; next } { print } /^   当てたら `andon issue finish/ { print held }' "$p64" >"$tmp/rs64-pb-moved.md"
rs64_case '手引きの行を 4 へ移した写し' '[手引きの 3 に縮める課題を切る行]' "$r64" "$tmp/rs64-pb-moved.md"
sed 's/1 件でもあれば切らない。/1 件でもあれば、線が高いときだけ切る。/' "$p64" >"$tmp/rs64-pb-loose.md"
rs64_case '手引きの行に抜け道を足した写し' '[手引きの 3 に縮める課題を切る行]' "$r64" "$tmp/rs64-pb-loose.md"
awk '{ print } index($0, "「毎回読む文を縮める:」で始まる行があれば") { print "   ただし合計が 90,000 字に満たなければ、縮める課題は切らない。" }' "$p64" >"$tmp/rs64-pb-after.md"
rs64_case '手引きの行の下に抜け道の行を足した写し' '[手引きの行のすぐ次が 4 でない]' "$r64" "$tmp/rs64-pb-after.md"
sed 's/^4\. \*\*当てる\*\*/4. **縮める課題を切る**: 「毎回読む文を縮める:」の行から切る。\n5. **当てる**/' "$p64" >"$tmp/rs64-pb-num.md"
rs64_case '手引きに手順を足して番号を変えた写し' '[手引きの手順の番号]' "$r64" "$tmp/rs64-pb-num.md"
sed 's/^- セルの設定・依頼書の切り方・プロファイルの選び方・委譲は直す先にしない（オーナーの持ち物）。/- セルの設定と依頼書の切り方とプロファイルの選び方と委譲は直す先にしない（オーナーの持ち物）。/' "$r64" >"$tmp/rs64-other.md"
rs64_case '段の外の §3 の言葉を変えた写し' '' "$tmp/rs64-other.md"
# 手引きの「開いている縮める課題を探す」command を偽の kanban で打つ（ADR-0084 決めたこと 8）。
# 一覧を読めない回（kanban が失敗して出力が空・0 で終わって出力が空・一覧でない JSON）に 0 で終わると、開いている課題が無いと読めて
# 2 件目を切るので、0 以外で終わることを見る。title の無い課題があっても、開いている縮める課題の id を出して 0 で終わることも見る。
# rs64_cmd_miss <playbooks/retro.md>: 合わないものを1行で出す（空なら合っている）
rs64_cmd_miss() {
  local line cmd m='' c out rc
  line=$(grep -F '「毎回読む文を縮める:」で始まる行があれば' "$1")
  cmd=${line#*先に \`}
  cmd=${cmd%%\` で開いている縮める課題を探し*}
  { [ -n "$cmd" ] && [ "$cmd" != "$line" ]; } || { echo ' [手引きに開いている縮める課題を探す command]'; return; }
  mkdir -p "$tmp/rs64-bin"
  for c in fail-empty ok-empty ok-object open; do
    case $c in
      fail-empty) printf '#!/bin/sh\nexit 1\n' ;;
      ok-empty) printf '#!/bin/sh\nexit 0\n' ;;
      ok-object) printf '#!/bin/sh\necho "{}"\n' ;;
      open) printf '#!/bin/sh\necho %s\n' "'[{\"id\":\"X-1\",\"title\":null},{\"id\":\"X-2\",\"title\":\"毎回読む文を縮める: 線 75000 字\"}]'" ;;
    esac >"$tmp/rs64-bin/kanban"
    chmod +x "$tmp/rs64-bin/kanban"
    out=$(PATH="$tmp/rs64-bin:$PATH" bash -c "$cmd" 2>/dev/null </dev/null); rc=$?
    if [ "$c" = open ]; then
      { [ "$rc" = 0 ] && [ "$out" = X-2 ]; } || m="$m [開いている縮める課題を出さない（終了コード $rc）]"
    else
      [ "$rc" != 0 ] || m="$m [$c で 0 で終わる]"
    fi
  done
  echo "$m"
}
miss=$(rs64_cmd_miss "$p64")
[ -z "$miss" ] && pass "ADR-0084 受け入れ条件 5: 手引きの開いている縮める課題を探す command は、一覧を読めない回に 0 以外で終わり、開いている課題の id を出す" || fail "ADR-0084 受け入れ条件 5: 開いている縮める課題を探す command:$miss"
sed "s/先に \`l=\$(kanban list --json) \&\& jq -nr 'input | if type == \"array\" then .\[\] else error(\"一覧でない\") end | /先に \`kanban list --json | jq -r '.[] | /; s/ | .id' <<<\"\$l\"\` で開いている/ | .id'\` で開いている/" "$p64" >"$tmp/rs64-pipe.md"
if cmp -s "$tmp/rs64-pipe.md" "$p64"; then fail "64 の自分の確かめ: 手引きの command をパイプの形に戻す写しが書き換わっていない"
else
  miss=$(rs64_cmd_miss "$tmp/rs64-pipe.md")
  [[ "$miss" == *'[fail-empty で 0 で終わる]'*'[ok-empty で 0 で終わる]'* ]] && pass "探す command の検査は、パイプで jq に渡す形に戻した写しで落ちる" || fail "探す command の検査が、パイプで jq に渡す形に戻した写しで落ちない:$miss"
fi
