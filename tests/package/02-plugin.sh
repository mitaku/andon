# tests/package/02-plugin.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・fm・tmp は入口が置き、前の節が置いた変数も使う）。
#   2. plugin.json の name が andon。Claude Code 系のプロファイルは command で plugin と役の skill を運び（本文で読ませない）、Codex 系は本文で skill を指す。
# === 2. plugin とプロファイルが指す skill（ADR-0001 決めたこと 2・3） ===
jq -e '.name == "andon"' package/.claude-plugin/plugin.json >/dev/null 2>&1 \
  && pass "package/.claude-plugin/plugin.json の name は andon" || fail "package/.claude-plugin/plugin.json が無いか name が andon でない"
# Claude Code 系: command が plugin と役の skill を運び、本文は skill を読ませない。役の skill は package/skills/ にある
role() { case $1 in chief-engineer|chief-of-staff) echo "$1" ;; *-review) echo reviewer ;; *) echo worker ;; esac; }
for p in chief-engineer chief-of-staff claude claude-medium sonnet fable claude-review; do
  f=package/templates/$p.md r=$(role "$p")
  cmd=" $(fm "$f" command) "
  body=$(awk 'n >= 2; /^---$/ && n < 2 {n++}' "$f")
  case $cmd in *" --plugin-dir /opt/andon "*) ;; *) fail "プロファイル $p の command に --plugin-dir /opt/andon が無い"; continue ;; esac
  case $cmd in *" --append-system-prompt-file /opt/andon/skills/$r/SKILL.md "*) ;; *) fail "プロファイル $p の command に --append-system-prompt-file /opt/andon/skills/$r/SKILL.md が無い"; continue ;; esac
  [ -f "package/skills/$r/SKILL.md" ] || { fail "プロファイル $p の skill $r が package/skills に無い"; continue; }
  if grep -qE 'SKILL\.md|読む|読み' <<<"$body"; then fail "プロファイル $p の本文に「先に読む」の行が残る: $(grep -E 'SKILL\.md|読む|読み' <<<"$body" | head -1)"
  else pass "プロファイル $p は command で plugin と skill $r を運ぶ（本文で読ませない）"; fi
done
# Codex 系: 本文で役の skill を絶対パスで指す（今のまま）
for p in codex codex-review; do
  f=package/templates/$p.md
  for field in command resume; do
    value=$(fm "$f" "$field")
    for key in features.memories memories.generate_memories memories.use_memories analytics.enabled; do
      case " $value " in
        *" -c $key=false "*) pass "プロファイル $p の $field が $key を無効化する" ;;
        *) fail "プロファイル $p の $field に -c $key=false が無い" ;;
      esac
    done
  done
  case " $(fm "$f" command) " in *--plugin-dir*|*--append-system-prompt-file*) fail "プロファイル $p（Codex）の command に Claude Code の口がある"; continue ;; esac
  r=$(role "$p")
  grep -qF "\`/opt/andon/skills/$r/SKILL.md\` を最初に読み" "$f" && [ -f "package/skills/$r/SKILL.md" ] \
    && pass "プロファイル $p（Codex）は本文で $r skill を指す" || fail "プロファイル $p（Codex）が本文で $r skill を指していない"
done
# レビュアーの 3 つのプロファイルは worker skill を読まず、reviewer skill だけを読む（ADR-0078 決めたこと 17）
# パスの書き方（../ を挟む）や名前（skill worker）を変えても通さないよう、語 worker を持たないことで見る。
# worker skill の description は、レビュアーの最初のメッセージにも当たる使う条件のあとで、レビュアーを外す。
# reviewer skill §1 は、dispatcher がどのプロファイルにも3行目を付けること（internal/dispatcher の reviewerFirst）と合わせる。
rv_miss() {
  local m=''
  grep -qi 'worker' "$@" && m="$m [レビュアーのプロファイルが worker を名指す]"
  [ "$(grep -lF 'skills/reviewer/SKILL.md' "$@" | wc -l)" = 3 ] || m="$m [reviewer skill を指さないプロファイルがある]"
  echo "$m"
}
rv_doc_miss() {
  local m=''
  grep -q '^description: .*依頼書が「<id> のレビュー」のレビュアーは使わない（skill reviewer を使う）$' "$1" || m="$m [worker の description がレビュアーを外さない]"
  grep -qF '（gate が読む指摘。§6）' "$1" && m="$m [worker skill が findings.json の決まりを §6 で指す]"
  grep -qF 'どのプロファイルでも3行目に「先に `<この SKILL.md のパス>` を読む。」が付く。' "$2" || m="$m [reviewer skill §1 が3行目の付くプロファイルを絞る]"
  echo "$m"
}
rv=(package/templates/codex-review.md package/templates/agy-review.md package/templates/claude-review.md)
miss=$(rv_miss "${rv[@]}")
[ -z "$miss" ] && pass "レビュアーのプロファイルは worker skill を読まず reviewer skill を指す" || fail "レビュアーのプロファイル:$miss"
miss=$(rv_doc_miss package/skills/worker/SKILL.md package/skills/reviewer/SKILL.md)
[ -z "$miss" ] && pass "worker skill の description がレビュアーを外し、reviewer skill §1 が3行目をどのプロファイルにも付けると書く" || fail "worker と reviewer の skill の分け目:$miss"
# 検査が当たる場合があること: 前の形・../ を挟んだパス・名前で worker を足した写し、description と §1 と §6 の指しを戻した写しで落ちる
mkdir -p "$tmp/rv"
rv_caught=0
for add in '`/opt/andon/skills/worker/SKILL.md` を最初に読み、その §6 に従う。' '`/opt/andon/skills/reviewer/../worker/SKILL.md` も読む。' 'skill worker の §4 にも従う。'; do
  cp "${rv[@]}" "$tmp/rv/"; echo "$add" >>"$tmp/rv/agy-review.md"
  [ -n "$(rv_miss "$tmp/rv/codex-review.md" "$tmp/rv/agy-review.md" "$tmp/rv/claude-review.md")" ] && rv_caught=$((rv_caught + 1))
done
sed 's/。依頼書が「<id> のレビュー」のレビュアーは使わない（skill reviewer を使う）$//' package/skills/worker/SKILL.md >"$tmp/rv/w1.md"
sed 's/（gate が読む指摘。skill reviewer の §3）/（gate が読む指摘。§6）/' package/skills/worker/SKILL.md >"$tmp/rv/w2.md"
sed 's/どのプロファイルでも3行目に/Codex と agy のプロファイルでは3行目に/' package/skills/reviewer/SKILL.md >"$tmp/rv/r1.md"
[ -n "$(rv_doc_miss "$tmp/rv/w1.md" package/skills/reviewer/SKILL.md)" ] && rv_caught=$((rv_caught + 1))
[ -n "$(rv_doc_miss "$tmp/rv/w2.md" package/skills/reviewer/SKILL.md)" ] && rv_caught=$((rv_caught + 1))
[ -n "$(rv_doc_miss package/skills/worker/SKILL.md "$tmp/rv/r1.md")" ] && rv_caught=$((rv_caught + 1))
[ "$rv_caught" = 6 ] && pass "レビュアーのプロファイルと skill の分け目の検査は、崩した写し 6 つで落ちる" \
  || fail "レビュアーのプロファイルと skill の分け目の検査が、崩した写し 6 つのうち $rv_caught つでしか落ちない"
