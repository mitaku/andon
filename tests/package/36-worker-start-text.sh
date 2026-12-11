# tests/package/36-worker-start-text.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  36. 担当の起動の文と worker skill の線: 担当のプロファイル（claude・claude-medium・codex・sonnet・fable）の本文が、ほかの担当・レビュアー・プロファイルと
#      claude・codex の command の起動を断り、見るだけで書き換えず、ほかの担当を起動せず、結果を返したら終わるサブエージェントを許す。
#      worker skill は許しの線を冒頭の「サブエージェントの線」の段の1か所だけに起動の文と同じ言い方で書き、表と §4 はその段を指す。
#      用語集も同じ言い方で書き、§4 の反論の段が起動の文に断られない。
# === 36. 担当の起動の文と worker skill の表（worker skill 冒頭・§4）と用語集 ===
# 起動の文が「ほかのエージェントを起動しない」だけだと、許可の判定が反論の段のサブエージェントを断る。
# 許す範囲を広く書くと、担当が長く走るエージェントや claude・codex の command を起動しうる。どちらに戻っても落とす。
# サブエージェントは裏で起動され、結果は通知で届く。「その turn のうちに返る」「裏で走らせ続けない」と書くと守れないので、
# 守るのは結果が届くまで PR を出さないことと、結果を返したら終わること。
# 文が在るかだけを見ると、同じ本文やほかのテンプレートの1つに許しを広げる文・打ち消す文・前の言い方を足しても通る。
# そこでテンプレートの本文と用語集の項は決めた文と丸ごと、worker skill の冒頭（表と起動の文の段）は控えのハッシュと比べる。
start_deny='ほかの担当・レビュアー・プロファイルは起動しない（`hc run` でも、`claude`・`codex` を command で打つのでも起動しない）。'
start_core='見るだけで書き換えず、ほかの担当を起動せず、結果を返したら終わる'
start_allow="${start_core}サブエージェントは起動してよい"
start_wait='サブエージェントは裏で起動され、結果は通知で届く。結果が届くまで PR を出さない。'
# テンプレートの本文の2行目（全部のプロファイルで同じ）と、1行目（Claude Code 系と Codex 系で違う）
start_line="課題（依頼書の場所）はこの下に続く。書く場所は skill の決まりに従う。${start_deny}${start_allow}（skill の §4 の反論の段で使う）。${start_wait}"
start_first_claude='Andon の担当として働く。system prompt に入った skill worker の決まりに従う。'
start_first_codex='Andon の担当として働く。`/opt/andon/skills/worker/SKILL.md` を最初に読み、その決まりに従う。'
# 用語集のサブエージェントの項の説明の行
start_term="1つのエージェントのセッションの中で動く助手。hc からは見えない。${start_core}仕事に限る。裏で起動され、結果は通知で届く。"
# worker skill の冒頭（「| する | しない |」の行から「## 1.」の手前まで）の控え。変えたら、意図した変更かを読んでから start_miss が出す値をここに写す
start_head_sum=3b7a650c4a1559536235e2159e8cd6266a3c712813d371fabe4e1d7935cbd1a8
# start_head_sum=off のときは控えを比べない（下の写しの検査で、ほかの判定が当たることを1つずつ見るため）
start_head_check=on
# start_miss <テンプレート> <worker SKILL.md> <用語集 SKILL.md>: 足りないものを1行で出す（空なら合っている）
start_miss() {
  local m='' body head term sum first
  body=$(awk 'n >= 2; /^---$/ && n < 2 {n++}' "$1")
  case $(sed -n 1p <<<"$body") in
    "$start_first_claude"|"$start_first_codex") ;;
    *) m="$m [起動の文の1行目が決めた文でない]" ;;
  esac
  [[ "$(sed -n 2p <<<"$body")" == "$start_line" ]] || m="$m [起動の文の2行目が決めた文でない（断る線・許す線・裏で起動され届くまで PR を出さない）]"
  [ "$(grep -c . <<<"$body")" = 2 ] || m="$m [起動の文が2行でない]"
  grep -qF 'ほかのエージェントを起動しない' <<<"$body" && m="$m [起動の文に前の「ほかのエージェントを起動しない」が残る]"
  head=$(sed -n '/^| する | しない |$/,/^## 1\. /p' "$2")
  grep -qF '| 下の「サブエージェントの線」の内のサブエージェントを起動する（§4 の反論の段など） |' <<<"$head" \
    && grep -q '| ほかの担当・レビュアー・プロファイルを起動する.*`claude`・`codex` を command で起動する・「サブエージェントの線」の外のサブエージェント・マージ |$' <<<"$head" \
    || m="$m [worker の表の「する」「しない」が「サブエージェントの線」の段を指していない]"
  grep -qF "「$start_allow」" <<<"$head" || m="$m [worker の冒頭が起動の文の許す線を引いていない]"
  grep -q '^\*\*サブエージェントの線\*\*: .*書くサブエージェントと、結果を返したあとも走り続けるサブエージェントは、この線の外である。' <<<"$head" \
    || m="$m [worker の冒頭の「サブエージェントの線」の段に、書くものと走り続けるものが線の外だと無い]"
  # 許しの線は worker skill の中で1か所（冒頭の段）だけに書く。表・§4 に写すと、繰り返しが強調として働く
  [ "$(grep -cF "$start_core" "$2")" = 1 ] || m="$m [worker skill の許しの線が1か所でない]"
  # 言い方を変えて許しを書き足しても1か所でなくなる。サブエージェントの起動を言う行は、表の「する」・冒頭の段・§4 の「起動してよい」だけ
  local re_launch='サブエージェント.*起動(してよい|する)'
  grep -E "$re_launch" "$2" | grep -qvE '^(\| 下の「サブエージェントの線」|\*\*サブエージェントの線\*\*: |- \*\*起動してよい\*\*: )' \
    && m="$m [worker skill の、表・冒頭の段・§4 の「起動してよい」の外にサブエージェントの起動を言う行がある]"
  grep -qF "結果が届くまで PR を出さず" <<<"$head" || m="$m [worker の冒頭に、結果が届くまで PR を出さないことが無い]"
  grep -q '^- \*\*起動してよい\*\*:.*「ほかの担当・レビュアー・プロファイルは起動しない」に当たらない' "$2" || m="$m [worker §4 の反論の段に、起動の文に当たらないことが無い]"
  if [ "$start_head_check" = on ]; then
    sum=$(printf '%s\n' "$head" | sha256sum | cut -d' ' -f1)
    [ "$sum" = "$start_head_sum" ] || m="$m [worker の冒頭（表と起動の文の段）が控えと違う（意図した変更なら控えを $sum に）]"
  fi
  term=$(sed -n '/^\*\*サブエージェント\*\*/,/^$/p' "$3")
  [[ "$(sed -n 2p <<<"$term")" == "$start_term" ]] || m="$m [用語集のサブエージェントの説明が起動の文と同じ言い方でない]"
  [ "$(grep -c . <<<"$term")" = 3 ] || m="$m [用語集のサブエージェントの項が見出し・説明・避ける語の3行でない]"
  # 前の言い方（その場で返る前提）が、起動の文・worker skill・用語集のどこにも残らない
  grep -qE 'その turn のうちに|turn を越えて走る|裏で走らせ続けない' <(printf '%s\n' "$body") "$2" <(printf '%s\n' "$term") \
    && m="$m [その turn のうちに返る前提の前の言い方が残る]"
  echo "$m"
}
w=package/skills/worker/SKILL.md
g=package/skills/glossary/SKILL.md
for p in claude claude-medium codex sonnet fable; do
  miss=$(start_miss "package/templates/$p.md" "$w" "$g")
  [ -z "$miss" ] && pass "プロファイル $p の起動の文が、ほかのエージェントと claude・codex の command を断り、見るだけで書き換えず結果を返したら終わるサブエージェントを許し、worker skill の表と冒頭・§4・用語集と同じ言い方で書く" \
    || fail "プロファイル $p の起動の文:$miss"
done
# 検査が当たる場合があること: 前の文に戻した・断る線を抜いた・許す線を広げた・打ち消す文や前の言い方を足した・
# skill の表や冒頭や用語集を戻した写しでは落ちる
miss=
t=package/templates/claude.md
# m <写しの説明> <テンプレート> <worker> <用語集>: 写しで start_miss が何か出すこと
# 説明を引用符で包み忘れると、語が後ろの引数にずれ、start_miss は無いファイルを読んだエラーで何か出して、中身を見ずに通る。
# そこで引数が4つで、3つのファイルが在ることを先に確かめる。
m() {
  if [ $# != 4 ] || [ ! -f "$2" ] || [ ! -f "$3" ] || [ ! -f "$4" ]; then
    miss="$miss [m の引数が説明と3つのファイルでない: $*]"
    return
  fi
  [ -n "$(start_miss "$2" "$3" "$4")" ] || miss="$miss [$1]"
}
sed "s/書く場所は skill の決まりに従う。.*/書く場所は skill の決まりに従い、ほかのエージェントを起動しない。/" "$t" >"$tmp/start.md"; m 前の文に戻した "$tmp/start.md" "$w" "$g"
sed 's/、`claude`・`codex` を command で打つのでも起動しない//' "$t" >"$tmp/start.md"; m 'claude・codex の command を抜いた' "$tmp/start.md" "$w" "$g"
sed 's/見るだけで書き換えず、ほかの担当を起動せず、結果を返したら終わる/ファイルを書かない/' "$t" >"$tmp/start.md"; m 許す線を広げた "$tmp/start.md" "$w" "$g"
sed 's/結果が届くまで PR を出さない。//' "$t" >"$tmp/start.md"; m '起動の文から届くまで PR を出さないを抜いた' "$tmp/start.md" "$w" "$g"
sed 's/見るだけで書き換えず、ほかの担当を起動せず、結果を返したら終わるサブエージェントは起動してよい（skill の §4 の反論の段で使う）。.*/見るだけで書き換えず、その turn のうちに結果を返して終わるサブエージェントは起動してよい（skill の §4 の反論の段で使う）。裏で走らせ続けない。/' "$t" >"$tmp/start.md"
m '起動の文をその turn のうちに返る前の形に戻した' "$tmp/start.md" "$w" "$g"
# 同じ行や別の行に前の言い方・許しを広げる文・打ち消す文を足した写し（文が在るかだけを見る検査は通した）
for add in '裏で走らせない。' '裏に回さない。' 'そのターンのうちに返す。' 'サブエージェントはその場で返る。' '書くサブエージェントも起動してよい。' 'ただし急ぐときは hc run で起動してよい。' '急ぐときは届く前に PR を出してよい。'; do
  sed "/^課題（依頼書の場所）/s/\$/$add/" "$t" >"$tmp/start.md"; m "起動の文の行末に「$add」を足した" "$tmp/start.md" "$w" "$g"
  { cat "$t"; echo "$add"; } >"$tmp/start.md"; m "起動の文の次の行に「$add」を足した" "$tmp/start.md" "$w" "$g"
done
# claude のほかの1つのテンプレートにだけ足した写し
for p in codex sonnet fable claude-medium; do
  sed '/^課題（依頼書の場所）/s/$/書くサブエージェントも起動してよい。/' "package/templates/$p.md" >"$tmp/start.md"; m "$p にだけ許しを広げた" "$tmp/start.md" "$w" "$g"
done
sed 's/・「サブエージェントの線」の外のサブエージェント//' "$w" >"$tmp/worker.md"; m 表の「しない」から線の外のサブエージェントを抜いた "$t" "$tmp/worker.md" "$g"
sed 's/と、結果を返したあとも走り続けるサブエージェントは、この線の外/は、この線の外/' "$w" >"$tmp/worker.md"; m 冒頭の段から結果を返したあとも走り続けるサブエージェントを抜いた "$t" "$tmp/worker.md" "$g"
grep -vF "「$start_allow」" "$w" >"$tmp/worker.md"; m 冒頭から起動の文の引用を消した "$t" "$tmp/worker.md" "$g"
{ cat "$w"; echo '結果が返るまで待ち、裏で走らせ続けない。'; } >"$tmp/worker.md"; m 'worker skill に前の言い方を足した' "$t" "$tmp/worker.md" "$g"
sed 's/書くサブエージェントと、結果を返したあとも/結果を返したあとも/' "$w" >"$tmp/worker.md"; m 冒頭の段から書くサブエージェントを消した "$t" "$tmp/worker.md" "$g"
sed '/^| 下の「サブエージェントの線」/s/（§4 の反論の段など）/（§4 の反論の段など）・書くサブエージェントを起動する/' "$w" >"$tmp/worker.md"; m 表の「する」に書くサブエージェントを足した "$t" "$tmp/worker.md" "$g"
sed "/^- \*\*頼み方\*\*/s/冒頭の「サブエージェントの線」の内の/${start_core}/" "$w" >"$tmp/worker.md"; m '§4 の頼み方に許しの線を写し戻した' "$t" "$tmp/worker.md" "$g"
sed '/^\*\*サブエージェントの線\*\*/s/$/ただし結果が届く前に PR を出してよい。/' "$w" >"$tmp/worker.md"; m 冒頭の段に打ち消す文を足した "$t" "$tmp/worker.md" "$g"
sed '/^\*\*サブエージェントの線\*\*/s/$/裏で走らせない。/' "$w" >"$tmp/worker.md"; m 冒頭の段に前の言い方を足した "$t" "$tmp/worker.md" "$g"
sed 's/見るだけで書き換えず、ほかの担当を起動せず、結果を返したら終わる仕事に限る。裏で起動され、結果は通知で届く。/読むだけで、その turn のうちに返る仕事に限る。/' "$g" >"$tmp/glossary.md"; m 用語集を前の形に戻した "$t" "$w" "$tmp/glossary.md"
sed '/^1つのエージェントのセッションの中で動く助手。/s/$/書く仕事もしてよい。/' "$g" >"$tmp/glossary.md"; m 用語集の項に書く仕事を足した "$t" "$w" "$tmp/glossary.md"
sed '/^1つのエージェントのセッションの中で動く助手。/a その場で返る。' "$g" >"$tmp/glossary.md"; m 用語集の項に行を足した "$t" "$w" "$tmp/glossary.md"
[ -z "$miss" ] && pass "起動の文の検査は、前の文・断る線の抜け・広い許し・足した文や前の言い方・1つのテンプレートだけの違い・skill の表や冒頭や用語集の戻しで落ちる（検査が見ている）" || fail "起動の文の検査が落ちない:$miss"
# 控えを外しても、表・冒頭の判定は1つずつ当たる
miss=
start_head_check=off
sed 's/・「サブエージェントの線」の外のサブエージェント//' "$w" >"$tmp/worker.md"; m 控えを外して表から線の外を抜いた "$t" "$tmp/worker.md" "$g"
sed 's/と、結果を返したあとも走り続けるサブエージェントは、この線の外/は、この線の外/' "$w" >"$tmp/worker.md"; m 控えを外して冒頭から走り続けるを抜いた "$t" "$tmp/worker.md" "$g"
sed "/^- \*\*頼み方\*\*/s/冒頭の「サブエージェントの線」の内の/${start_core}/" "$w" >"$tmp/worker.md"; m 控えを外して頼み方に許しの線を写し戻した "$t" "$tmp/worker.md" "$g"
# 冒頭と §4 の外に、言い方を変えて許しを書き足した写し（字面の同じ写し戻しだけを数える判定は通した）
sed '/^## 5\. /a 急ぐときは書くサブエージェントも起動してよい。' "$w" >"$tmp/worker.md"; m 控えを外して§5に許しを広げる行を足した "$t" "$tmp/worker.md" "$g"
sed '/^## 3\. /a サブエージェントは、見るだけで書き換えず結果を返したら終わるものなら起動してよい。' "$w" >"$tmp/worker.md"; m 控えを外して§3に言い方を変えた許しを足した "$t" "$tmp/worker.md" "$g"
sed '/^## 6\. /a - 指摘を探すサブエージェントを起動する。' "$w" >"$tmp/worker.md"; m 控えを外して§6に起動する箇条を足した "$t" "$tmp/worker.md" "$g"
sed '/^- \*\*頼み方\*\*/s/$/書くサブエージェントを起動してよい。/' "$w" >"$tmp/worker.md"; m 控えを外して頼み方の行末に許しを足した "$t" "$tmp/worker.md" "$g"
grep -vF "「$start_allow」" "$w" >"$tmp/worker.md"; m 控えを外して冒頭から引用を消した "$t" "$tmp/worker.md" "$g"
sed 's/結果が届くまで PR を出さず、push も/結果を待たずに PR を出してよく、push も/' "$w" >"$tmp/worker.md"; m 控えを外して冒頭から届くまでを消した "$t" "$tmp/worker.md" "$g"
start_head_check=on
[ -z "$miss" ] && pass "起動の文の検査は、控えを外しても worker の表と冒頭の判定が1つずつ当たる（検査が見ている）" || fail "起動の文の検査（控えを外した写し）が落ちない:$miss"
