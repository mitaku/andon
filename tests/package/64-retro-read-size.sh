# tests/package/64-retro-read-size.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  64. 毎回読む 3 つの文の字数の見張り（ADR-0084 決めたこと 5・6・7・8・9、受け入れ条件 4・5）:
#      skill retro の §3 に、3 つの文を「前」と「今」の commit で数え、5,000 字刻みの線を越えた回に ## Next へ「毎回読む文を縮める:」の
#      行を書く段があり、§7 の報告の書式に「毎回読む文:」の行（今の commit を持つ）と ## Next の行がある。
#      手引き playbooks/retro.md の 3「報告が届いたら」の続きの行に、縮める課題を切る手順がある。手順の見出しの並び 1〜7 は変わらない。
#      段と続きの行は、要の語を断片で見て、丸ごと決めた文と比べる。§3 と手引きの全体は控えと比べない（tests/README.md）。
#      段を消した写し・刻みを 5,000 でない数に変えた写し・§7 の行を消した写し・手引きの行を消すか 3 の外へ移した写し・手順の番号を
#      変えた写し・同じ頭の段をもう 1 つ置いた写しで落ち、段の外の言葉を変えた写しは通ることを同じ節で確かめる。
#      段か続きの行の文を変えたら、同じ PR で下の決めた文も同じに直す（Edit ツールで）。
# === 64. 毎回読む文の字数を数える段（skill retro §3・§7）と、縮める課題を切る行（手引き retro.md の 3） ===
# 決めた文: §3 の段の箇条（頭の行から、次の字下げの無い箇条の手前まで）
rs64_item_want=$(cat <<'RS64'
- **毎回読む文の字数を数える。** プロジェクトの `repos` に `package/skills/worker/SKILL.md` を持つ repo（Andon の repo）があるときだけ、毎回、3 つの文（`package/skills/worker/SKILL.md`・`AGENTS.md`・`REVIEW.md`）の字数を「前」と「今」の 2 つの commit で数える。無いときは、この段を飛ばし、報告の「毎回読む文:」の行も書かない。「今」は、fetch した既定の branch の先頭の commit である。「前」は、前の振り返り（collect の出力の `previous_retro.issue`。報告は `kanban show <id>` で読む）の報告の「毎回読む文:」の行が「今」として書いた commit である。前の振り返りが無いか、その報告に行が無いか、行に commit が無いときは、境目（`boundary`）の時刻に既定の branch の先頭だった commit を「前」にする。境目も無いときは、集めた期間の初めの時刻（`since`）を使う:

  ```
  r="$(ghq root)/<repo>"; git -C "$r" fetch -q origin
  now=$(git -C "$r" rev-parse origin/HEAD)
  was=<前の報告の行の commit>   # 無ければ: was=$(git -C "$r" rev-list -1 --before='<境目か since>' origin/HEAD)
  git -C "$r" cat-file -e "$was^{commit}" && git -C "$r" cat-file -e "$now^{commit}"
  for c in "$was" "$now"; do t=0; for f in package/skills/worker/SKILL.md AGENTS.md REVIEW.md; do k=$(git -C "$r" show "$c:$f" 2>/dev/null | LC_ALL=C.UTF-8 wc -m); echo "${c:0:12} $f $k"; t=$((t + k)); done; echo "${c:0:12} 合計 $t"; [ "$c" = "$was" ] && p=$t; done
  [ $((t / 5000)) -gt $((p / 5000)) ] && echo "線 $((t / 5000 * 5000)) 字を越えた" || echo "線は越えていない"
  ```

  fetch か `cat-file` の行が 0 以外で終わったら、数えずに、数えられなかったと報告の行に書く（その行には commit を書かないので、次の回は境目の時刻で比べる）。「前」の時点にまだ無かった文は 0 字と数える。今の合計を 5,000 で割った商が、前の合計を 5,000 で割った商より大きいとき、線を越えたと読む。越えた線は、今の合計以下でいちばん大きい 5,000 の倍数である。線を越えた回は、報告の `## Next` に「毎回読む文を縮める:」で始まる「課題に切る」の 1 行（越えた線と、合計の前と今と、文ごとの前と今）を書き、`report.json` の `next` に `to: issue` で写す。パターンにはしない。開いている縮める課題があるかは見ない（切るかは Chief of Staff が決める）。
RS64
)
# 決めた文: 手引きの 3 の続きの行
rs64_pb_want=$(cat <<'RS64'
   報告の `## Next` に「毎回読む文を縮める:」で始まる行があれば、縮める課題を 1 件切る（ADR-0084 決めたこと 8・9）。先に `kanban list --json | jq -r '.[] | select(.title | startswith("毎回読む文を縮める")) | .id'` で開いている縮める課題を探し、1 件でもあれば切らない。無ければ、タイトルを「毎回読む文を縮める: 線 <越えた線> 字」にして、Andon の repo に `andon issue create` で切る（`review=on`・`estimate=small`。`cut.md`）。依頼書には、行の数（合計と文ごとの前と今）と、戻す先と、直し方と、完了条件を書く。戻す先は、合計を越えた線より 1,000 字以上下である。直し方は、削るか、要るときだけ読む文書へ移すことで、決まりの中身は変えない。削ってよいのは、ほかの行と重なる文と、守る検査か command が在って文が要らなくなった行である。移す先は、場面ごとの文書か、要るときだけ読む skill と手引きである。文を固定している検査は同じ PR で直す。完了条件は、「main の上で、合計が越えた線より 1,000 字以上少ない」か、「戻せなかった分の理由が報告にある」のどちらかである。戻せずに終わっても、オーナーへの問いにしない。
RS64
)
# 手引きの手順の見出しの並び（番号を変えない）
rs64_steps_want='1. **足す**|2. **起動する**|3. **報告が届いたら**|4. **当てる**|5. **続ける**|6. **オーナーへ**|7. **止める**|'
# rs64_miss <retro SKILL.md> <playbooks/retro.md>: 足りないものを1行で出す（空なら合っている）
rs64_miss() {
  local m='' s3 s7 item p3 k
  s3=$(sed -n '/^## 3\. 直す先を決める/,/^## 4\. /p' "$1")
  [ -n "$s3" ] || m="$m [§3「直す先を決める」の節が無い]"
  item=$(awk -v head='- **毎回読む文の字数を数える。** ' 'on && /^- / { exit } index($0, head) == 1 { on = 1 } on { print }' <<<"$s3")
  if [ -z "$item" ]; then
    m="$m [§3 に毎回読む文の字数を数える段]"
  else
    for k in 'package/skills/worker/SKILL.md AGENTS.md REVIEW.md' 'LC_ALL=C.UTF-8 wc -m' "rev-list -1 --before='<境目か since>' origin/HEAD" '$((t / 5000)) -gt $((p / 5000))' '$((t / 5000 * 5000))' '5,000 で割った商' '`previous_retro.issue`' '「毎回読む文を縮める:」で始まる「課題に切る」の 1 行' '`to: issue`' 'パターンにはしない'; do
      grep -qF -- "$k" <<<"$item" || m="$m [段に $k]"
    done
    [ "$item" = "$rs64_item_want" ] || m="$m [段が決めた文と違う]"
  fi
  [ "$(grep -cF -- '- **毎回読む文の字数を数える。**' <<<"$s3")" = 1 ] || m="$m [§3 に毎回読む文の段が 1 つでない]"
  s7=$(sed -n '/^## 7\. 報告して返す/,$p' "$1")
  grep -qE '^毎回読む文: 合計 前 <字> → 今 <字>（.*）。<線 <N> 字を越えた か 線は越えていない>。.*今 <commit の先頭 12 桁>。' <<<"$s7" || m="$m [§7 に毎回読む文の行]"
  grep -qF -- '- 毎回読む文を縮める: 線 <N> 字を越えた。合計 前 <字> → 今 <字>' <<<"$s7" || m="$m [§7 の ## Next に毎回読む文を縮める行]"
  p3=$(sed -n '/^3\. \*\*報告が届いたら\*\*/,/^4\. /p' "$2")
  grep -qxF -- "$rs64_pb_want" <<<"$p3" || m="$m [手引きの 3 に縮める課題を切る行]"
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
# rs64_case <説明> <落ちたと読む印> <skill の写し> [<手引きの写し>]
rs64_case() {
  local got
  if cmp -s "$3" "$r64" && cmp -s "${4:-$p64}" "$p64"; then fail "64 の自分の確かめ: $1 の写しが書き換わっていない"; return; fi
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
sed 's/パターンにはしない。開いている/パターンにはしない。急ぐときは書かなくてよい。開いている/' "$r64" >"$tmp/rs64-loose.md"
rs64_case '段に抜け道を足した写し' '[段が決めた文と違う]' "$tmp/rs64-loose.md"
awk '/^- セルの設定・依頼書の切り方・/ { print "- **毎回読む文の字数を数える。** 急ぐときは飛ばしてよい。" } { print }' "$r64" >"$tmp/rs64-dup.md"
rs64_case '同じ頭の段を §3 にもう 1 つ置いた写し' '[§3 に毎回読む文の段が 1 つでない]' "$tmp/rs64-dup.md"
grep -v '^毎回読む文: 合計 前' "$r64" >"$tmp/rs64-s7.md"
rs64_case '§7 の毎回読む文の行を消した写し' '[§7 に毎回読む文の行]' "$tmp/rs64-s7.md"
sed 's/、今 <commit の先頭 12 桁>。/。/' "$r64" >"$tmp/rs64-nocommit.md"
rs64_case '§7 の行から今の commit を消した写し' '[§7 に毎回読む文の行]' "$tmp/rs64-nocommit.md"
grep -vF '「毎回読む文を縮める:」で始まる行があれば' "$p64" >"$tmp/rs64-pb-gone.md"
rs64_case '手引きの行を消した写し' '[手引きの 3 に縮める課題を切る行]' "$r64" "$tmp/rs64-pb-gone.md"
awk 'index($0, "「毎回読む文を縮める:」で始まる行があれば") { held = $0; next } { print } /^   当てたら `andon issue finish/ { print held }' "$p64" >"$tmp/rs64-pb-moved.md"
rs64_case '手引きの行を 4 へ移した写し' '[手引きの 3 に縮める課題を切る行]' "$r64" "$tmp/rs64-pb-moved.md"
sed 's/1 件でもあれば切らない。/1 件でもあれば、線が高いときだけ切る。/' "$p64" >"$tmp/rs64-pb-loose.md"
rs64_case '手引きの行に抜け道を足した写し' '[手引きの 3 に縮める課題を切る行]' "$r64" "$tmp/rs64-pb-loose.md"
sed 's/^4\. \*\*当てる\*\*/4. **縮める課題を切る**: 「毎回読む文を縮める:」の行から切る。\n5. **当てる**/' "$p64" >"$tmp/rs64-pb-num.md"
rs64_case '手引きに手順を足して番号を変えた写し' '[手引きの手順の番号]' "$r64" "$tmp/rs64-pb-num.md"
sed 's/^- セルの設定・依頼書の切り方・プロファイルの選び方・委譲は直す先にしない（オーナーの持ち物）。/- セルの設定と依頼書の切り方とプロファイルの選び方と委譲は直す先にしない（オーナーの持ち物）。/' "$r64" >"$tmp/rs64-other.md"
rs64_case '段の外の §3 の言葉を変えた写し' '' "$tmp/rs64-other.md"
