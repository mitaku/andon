# tests/package/52-cos-after-and-brief-names.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  52. skill の文の `kanban set … after=` は、どれも今の after を残して status=queued を一緒に書く（cut.md の「切り方」の打ち方）。
#      brief.md は、依頼書に書く名前と写した所の一覧を今の repo で確かめる決まりを持つ。
# === 52. after の打ち方と依頼書の名前の確かめ（CoS の手引き） ===
# af52_miss <skill の置き場>: `kanban set` の中で after を書く所のうち、cut.md の打ち方でないものを1件ずつ出す（空なら合っている）
af52_miss() {
  local m='' f n hits h line
  while IFS= read -r f; do
    n=0
    while IFS= read -r line || [ -n "$line" ]; do
      n=$((n + 1))
      hits=$(grep -oE 'kanban set [^`]*after=[^`]*' <<<"$line" || true)
      while IFS= read -r h; do
        [ -n "$h" ] || continue
        [[ "$h" == *'after=<今の after>,'* && "$h" == *' status=queued'* ]] || m="$m [${f#"$1"/}:$n: $h]"
      done <<<"$hits"
    done <"$f"
  done < <(find "$1" -name '*.md' | sort)
  echo "$m"
}
# brief52_miss <brief.md>: 依頼書の名前と写した所の一覧を確かめる行が丸ごと在るか
brief52_want='- 依頼書に名前（command・旗・ファイル・キー）や写した所の一覧（同じ値を写したファイルの並び）を書くときは、書く前に今の repo で確かめる。repo のある課題は `git fetch` したあとの `origin/main` を `git grep` で読み、command の名前は help（Andon なら `andon help --all`）でも見る。写した所の一覧は、思い当たるファイルを並べず、写した値の並び（語・数・キーの並び）を `git grep -n` で repo の全体から洗い、当たったファイルを全部書く。洗った command を同じ所に1行で書く。記憶や前の依頼書・報告から写した名前は変わっていることがあり、思い当たるファイルだけの一覧は写した所を漏らすため。'
brief52_miss() {
  grep -qxF -- "$brief52_want" "$1" || echo ' [brief.md に名前と写した所の一覧を今の repo で確かめる行が無い]'
}
cs52=package/skills/chief-of-staff
miss="$(af52_miss package/skills)$(brief52_miss "$cs52/playbooks/brief.md")"
[ -z "$miss" ] && pass "skill の文の after は今の after を残して status=queued と打ち、brief.md は依頼書の名前と一覧を今の repo で確かめる" \
  || fail "after の打ち方と依頼書の名前の確かめ:$miss"
# 検査が当たる場合があること: 元の start.md の打ち方・status だけ・今の after だけ・番号で書いた打ち方・コードの塊の中・同じ行の2つ目、
# brief.md の行を消した写しと語を変えた写しで落ち、cut.md の打ち方では落ちない
rm -rf "$tmp/af52"; mkdir -p "$tmp/af52/playbooks"; bad52=''
for bad in '`kanban set <id> after=<id>`' '`kanban set <id> after=<前の課題> status=queued`' '`kanban set <id> after=<今の after>,<前の課題>`' 'kanban set A-0002 after=A-0001'; do
  printf '並べるか（%s）、束ねる。\n' "$bad" >"$tmp/af52/playbooks/x.md"
  [[ "$(af52_miss "$tmp/af52")" == *"[playbooks/x.md:1: "* ]] || bad52="$bad52 [落ちない: $bad]"
done
printf '```\nok\nkanban set <id> status=queued after=<id>\n```\n' >"$tmp/af52/playbooks/x.md"
[[ "$(af52_miss "$tmp/af52")" == *"[playbooks/x.md:3: kanban set <id> status=queued after=<id>]"* ]] || bad52="$bad52 [コードの塊の中の行で落ちない]"
printf '`kanban set <id> after=<今の after>,<前の課題> status=queued` と `kanban set <id> after=<id>`\n' >"$tmp/af52/playbooks/x.md"
[[ "$(af52_miss "$tmp/af52")" == *"[playbooks/x.md:1: kanban set <id> after=<id>]"* ]] || bad52="$bad52 [同じ行の2つ目の打ち方で落ちない]"
printf '`kanban set <id> after=<今の after>,<前の課題> status=queued`\n' >"$tmp/af52/playbooks/x.md"
[ -z "$(af52_miss "$tmp/af52")" ] || bad52="$bad52 [cut.md の打ち方で落ちる]"
grep -vxF -- "$brief52_want" "$cs52/playbooks/brief.md" >"$tmp/af52/brief-gone.md" || true
sed 's/`git grep -n` で repo の全体から洗い/思い当たる所を grep し/' "$cs52/playbooks/brief.md" >"$tmp/af52/brief-word.md"
[ -n "$(brief52_miss "$tmp/af52/brief-gone.md")" ] || bad52="$bad52 [brief.md の行を消した写しで落ちない]"
if cmp -s "$cs52/playbooks/brief.md" "$tmp/af52/brief-word.md"; then bad52="$bad52 [語を変えた写しが作れていない]"; fi
[ -n "$(brief52_miss "$tmp/af52/brief-word.md")" ] || bad52="$bad52 [brief.md の語を変えた写しで落ちない]"
if [ -z "$bad52" ]; then
  pass "after の打ち方と依頼書の名前の確かめの検査は、崩した写しで落ちる（検査が見ている）"
else
  fail "after の打ち方と依頼書の名前の確かめの検査が、崩した写しで落ちない:$bad52"
fi
