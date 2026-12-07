# tests/package/52-cos-after-and-brief-names.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  52. package の文が書く after= は、どれも今の after を残して status=queued と一緒に書き、前の課題がもう done なら todo に戻す文を同じ行に持つ
#      （cut.md の「切り方」と start.md の 1 の打ち方）。brief.md は、依頼書に書く名前と写した所の一覧を今の repo で確かめる決まりと、
#      claude や codex の起動が要る実測を誰が測るかを書き、どちらでも manual と書かせる決まりと、
#      skill の文の振る舞いを変える課題は細かい機能を完了条件に書き、bt-skills の名指しだけにしない決まりを持つ。
# === 52. after の打ち方と依頼書の名前の確かめ（CoS の手引き） ===
af52_good='after=<今の after>,<前の課題> status=queued'
af52_back='打ったあと、前の課題がもう `done` なら `kanban set <id> status=todo` で戻す（同じ command の `status=` が勝つので、待つ相手が済んでいても `queued` のまま残り、`stackable` にも出ない）。'
# af52_miss <置き場>: 置き場の下のどのファイルでも、after= の現れ（--after= を除く）ごとに上の打ち方かを見て、違うものを1件ずつ出す（空なら合っている）。
#   バッククォートや改行で割った形・空白の数・`;` で並べた形も、after= の現れごとに見るので落ちる。
af52_miss() {
  local m='' f n line rest pre
  while IFS= read -r f; do
    n=0
    while IFS= read -r line || [ -n "$line" ]; do
      n=$((n + 1))
      rest=$line
      while [[ "$rest" == *after=* ]]; do
        pre=${rest%%after=*}; rest=${rest#*after=}
        [[ "$pre" == *- ]] && continue
        [[ "after=$rest" == "$af52_good"* ]] || m="$m [${f#"$1"/}:$n: after=${rest:0:40}]"
      done
      if [[ "$line" == *"$af52_good"* && "$line" != *"$af52_back"* ]]; then m="$m [${f#"$1"/}:$n: 前の課題が done なら todo に戻す文が無い]"; fi
    done <"$f"
  done < <(find "$1" -path "$1/host" -prune -o -type f -print | sort)
  echo "$m"
}
# 要の2行は丸ごと比べる（同じ行に足した抜け道を落とす）
af52_start='     もう切った課題を並べるときは `kanban set <id> after=<今の after>,<前の課題> status=queued` と打つ（`cut.md` の「切り方」と同じ）。`kanban set` の `after` は足さずに置き換えるので、今の `after` を残して書く。`todo` の課題に `after` だけを置くと `todo` のままで、`stackable` に出ず、前の課題が済むまで起動できない。'"$af52_back"
af52_cut='  もう切った課題を続けるときは `kanban set <id> after=<今の after>,<前の課題> status=queued` と打つ。`kanban set` の `after` は足さずに置き換えるので、今の `after` を残して書く。`todo` の課題に `after` だけを置くと `todo` のままで、`andon waiting list` の `stackable` に出ず、前の課題が済むまで起動できない。`queued` は前の課題が done になると `todo` に戻る。'"$af52_back"
# lines52_miss <start.md> <cut.md>
lines52_miss() {
  grep -qxF -- "$af52_start" "$1" || echo ' [start.md の after の打ち方の行が控えと違う]'
  grep -qxF -- "$af52_cut" "$2" || echo ' [cut.md の after の打ち方の行が控えと違う]'
}
# brief52_miss <brief.md>: 欄の読み方の表のあとから「## 調べる課題の雛形」の手前までの段が、箇条5つだけで、3つ目から5つ目が決まりの行か
brief52_want='- 依頼書に名前（command・旗・ファイル・キー）や写した所の一覧（同じ値を写したファイルの並び）を書くときは、書く前に今の repo で確かめる。repo のある課題は `git fetch` したあとの `origin/main` を `git grep` で読み、command の名前は help（Andon なら `andon help --all`）でも見る。写した所の一覧は、思い当たるファイルを並べず、写した値の並び（語・数・キーの並び）を `git grep -n` で repo の全体から洗い、当たったファイルを全部書く。洗った command を同じ所に1行で書く。記憶や前の依頼書・報告から写した名前は変わっていることがあり、思い当たるファイルだけの一覧は写した所を漏らすため。'
# brief52_launch: 4つ目の決まりの行。claude や codex の起動が要る実測は、誰が測るかを依頼書に書き、どちらでも manual と書かせる
brief52_launch='- 受け入れ条件の確かめに、claude や codex を起動する実測（`claude -p` の応答・Codex のセッションでの振る舞いなど）が要るときは、誰が測るかを完了条件に書く。オーナーが見るときも、Chief of Staff かオーナーが PR のあとに測るときも、「条件 <番号> は `manual`」と書く。Chief of Staff かオーナーが測るときは、測る役と測る command も同じ所に1行で書く。担当にその実測をさせる書き方はしない。担当は `claude`・`codex` を command で起動できない（worker skill の冒頭の表）ので、誰が測るかが無いと担当はその条件を確かめられず、報告の受け入れ条件の行を書けないため。担当はその条件の行を依頼書のとおり `manual` で書き、gate は `manual` の行があるとレベルを1つ上げる。'
# brief52_skill: 5つ目の決まりの行。skill の文の振る舞いを変える課題は、変えた振る舞いを打つ細かい機能を完了条件に書き、bt-skills の名指しだけにしない
brief52_skill='- 検証の地図を持つ repo（Andon なら `.claude/skills/verify-andon/features/`）で skill の文の振る舞いを変える課題は、変えた振る舞いを打つ細かい機能を地図に足すか、既にあるどの細かい機能が打つかを完了条件に書く。完了条件を commit の `Verify-features:` の `bt-skills` の名指しだけにしない。`bt-skills` は skill の配り（symlink の先）しか見ず、変えた振る舞いを打たないので、名指しだけでは担当が細かい機能を足さずに PR を出し、1回目のレビューで検証の道の指摘が返るため。'
brief52_miss() {
  local -a sec=()
  local line
  while IFS= read -r line; do [ -n "$line" ] && sec+=("$line"); done < <(sed -n '/^| Settings |/,/^## 調べる課題の雛形$/p' "$1" | sed '1d;$d')
  if [ "${#sec[@]}" -ne 5 ]; then echo " [brief.md の欄の読み方の段が箇条5つでない（${#sec[@]} 行）]"; return; fi
  [[ "${sec[0]}" == '- 「解決すべき問題」に手順'* && "${sec[1]}" == '- 依頼書に数（件数'* ]] || echo ' [brief.md の欄の読み方の段の箇条の並びが違う]'
  [ "${sec[2]}" = "$brief52_want" ] || echo ' [brief.md に名前と写した所の一覧を今の repo で確かめる行が無い]'
  [ "${sec[3]}" = "$brief52_launch" ] || echo ' [brief.md に claude や codex の起動が要る実測を誰が測るかを書く行が無い]'
  [ "${sec[4]}" = "$brief52_skill" ] || echo ' [brief.md に skill の振る舞いを変える課題は細かい機能を完了条件に書く行が無い]'
}
cs52=package/skills/chief-of-staff
miss="$(af52_miss package)$(lines52_miss "$cs52/playbooks/start.md" "$cs52/playbooks/cut.md")$(brief52_miss "$cs52/playbooks/brief.md")"
[ -z "$miss" ] && pass "package の文の after は今の after を残して status=queued と打ち、前の課題が done なら戻す。brief.md は依頼書の名前と一覧を今の repo で確かめる" \
  || fail "after の打ち方と依頼書の名前の確かめ:$miss"
# 検査が当たる場合があること: 崩した打ち方の写しは落ち、cut.md の打ち方と --after= は落ちない。要の行と brief.md の段に抜け道を足した写しも落ちる
rm -rf "$tmp/af52"; mkdir -p "$tmp/af52/p/skills" "$tmp/af52/p/host"; bad52=''
af52_try() { # af52_try <名前> <期待: miss | ok> <ファイル名> <中身（printf の形）>
  printf "$4" >"$tmp/af52/p/skills/$3"
  local got; got=$(af52_miss "$tmp/af52/p")
  if [ "$2" = miss ] && [ -z "$got" ]; then bad52="$bad52 [落ちない: $1]"; fi
  if [ "$2" = ok ] && [ -n "$got" ]; then bad52="$bad52 [落ちる: $1:$got]"; fi
  rm -f "$tmp/af52/p/skills/$3"
}
af52_try '元の start.md の打ち方' miss x.md '並べるか（`kanban set <id> after=<id>`）、束ねる。\n'
af52_try 'status だけ' miss x.md '`kanban set <id> after=<前の課題> status=queued`\n'
af52_try '今の after だけ' miss x.md '`kanban set <id> after=<今の after>,<前の課題>`\n'
af52_try '番号で書いた打ち方' miss x.md 'kanban set A-0002 after=A-0001\n'
af52_try 'バッククォートを分けた形' miss x.md '`kanban set <id>` に `after=<id>` を書く\n'
af52_try '改行で割った形' miss x.md '`kanban set <id>\nafter=<id>` と打つ\n'
af52_try '空白が2つ' miss x.md '`kanban  set <id> after=<id>`\n'
af52_try 'status を先に書いた形' miss x.md '`kanban set <id> status=queued after=<id>`\n'
af52_try '.md でない置き場' miss x.yaml 'run: kanban set <id> after=<id>\n'
af52_try '戻す文の無い良い形' miss x.md "\`kanban set <id> $af52_good\` と打つ。\n"
printf '`kanban set <id> %s; kanban set <id> after=<id>`。%s\n' "$af52_good" "$af52_back" >"$tmp/af52/p/skills/y.md"
[ -n "$(af52_miss "$tmp/af52/p")" ] || bad52="$bad52 [落ちない: 同じ code に良い形と悪い形]"
printf '`kanban set <id> %s` と打つ。%s\n' "$af52_good" "$af52_back" >"$tmp/af52/p/skills/y.md"
[ -z "$(af52_miss "$tmp/af52/p")" ] || bad52="$bad52 [落ちる: cut.md の打ち方]"
printf '`kanban set <id> %s` と打つ。%s ただし急ぐときは `kanban set <id> after=<id>` でよい。\n' "$af52_good" "$af52_back" >"$tmp/af52/p/skills/y.md"
[ -n "$(af52_miss "$tmp/af52/p")" ] || bad52="$bad52 [落ちない: 良い形の行に足した悪い形]"
rm -f "$tmp/af52/p/skills/y.md"
af52_try '--after= の旗' ok x.md '`andon issue create --after=<id>`\n'
printf 'kanban set <id> after=<id>\n' >"$tmp/af52/p/host/mod.js"
[ -z "$(af52_miss "$tmp/af52/p")" ] || bad52="$bad52 [落ちる: host の下の mod]"
rm -f "$tmp/af52/p/host/mod.js"
sed 's/で戻す（同じ command/で戻してもよい（同じ command/' "$cs52/playbooks/start.md" >"$tmp/af52/start-word.md"
printf '%s ただし急ぐときは戻さなくてよい。\n' "$af52_cut" >"$tmp/af52/cut-tail.md"
[[ "$(lines52_miss "$tmp/af52/start-word.md" "$tmp/af52/cut-tail.md")" == *'[start.md の after の打ち方の行が控えと違う]'*'[cut.md の after の打ち方の行が控えと違う]'* ]] \
  || bad52="$bad52 [要の行の語を変えた写しか行末に足した写しで落ちない]"
b52="$cs52/playbooks/brief.md"
grep -vxF -- "$brief52_want" "$b52" >"$tmp/af52/brief-gone.md" || true
sed 's/`git grep -n` で repo の全体から洗い/思い当たる所を grep し/' "$b52" >"$tmp/af52/brief-word.md"
awk -v w="$brief52_want" '{ print } $0 == w { print "- ただし急ぐときは思い当たるファイルだけでよい。" }' "$b52" >"$tmp/af52/brief-bullet.md"
awk -v w="$brief52_want" '{ print } $0 == w { print "  急ぐときは思い当たるファイルだけでよい。" }' "$b52" >"$tmp/af52/brief-cont.md"
{ grep -vxF -- "$brief52_want" "$b52"; printf '\n%s\n' "$brief52_want"; } >"$tmp/af52/brief-moved.md" || true
grep -vxF -- "$brief52_launch" "$b52" >"$tmp/af52/brief-lgone.md" || true
sed 's/PR のあとに測るときも、「条件 <番号> は `manual`」と書く。/PR のあとに測るときはそう書く。/' "$b52" >"$tmp/af52/brief-lword.md"
sed 's/担当にその実測をさせる書き方はしない。/担当が測れるなら担当に測らせてよい。/' "$b52" >"$tmp/af52/brief-lworker.md"
awk -v w="$brief52_launch" '{ print } $0 == w { print "- ただし急ぐときは担当に claude -p を打たせてよい。" }' "$b52" >"$tmp/af52/brief-lbullet.md"
awk -v w="$brief52_launch" '{ print } $0 == w { print "  急ぐときは担当に claude -p を打たせてよい。" }' "$b52" >"$tmp/af52/brief-lcont.md"
grep -vxF -- "$brief52_skill" "$b52" >"$tmp/af52/brief-sgone.md" || true
sed 's/既にあるどの細かい機能が打つかを完了条件に書く。/既にあるどの細かい機能が打つかを書いてもよい。/' "$b52" >"$tmp/af52/brief-sword.md"
sed 's/`bt-skills` の名指しだけにしない。/`bt-skills` の名指しだけでもよい。/' "$b52" >"$tmp/af52/brief-sonly.md"
awk -v w="$brief52_skill" '{ print } $0 == w { print "- ただし小さい直しは bt-skills の名指しだけでよい。" }' "$b52" >"$tmp/af52/brief-sbullet.md"
awk -v w="$brief52_skill" '{ print } $0 == w { print "  小さい直しは bt-skills の名指しだけでよい。" }' "$b52" >"$tmp/af52/brief-scont.md"
awk -v l="$brief52_launch" -v s="$brief52_skill" '$0 == l { print s; next } $0 == s { print l; next } { print }' "$b52" >"$tmp/af52/brief-sswap.md"
for c in gone word bullet cont moved lgone lword lworker lbullet lcont sgone sword sonly sbullet scont sswap; do
  if cmp -s "$b52" "$tmp/af52/brief-$c.md"; then bad52="$bad52 [brief.md の写し $c が作れていない]"; fi
  [ -n "$(brief52_miss "$tmp/af52/brief-$c.md")" ] || bad52="$bad52 [brief.md の写し $c で落ちない]"
done
if [ -z "$bad52" ]; then
  pass "after の打ち方と依頼書の名前の確かめの検査は、崩した写しと抜け道を足した写しで落ちる（検査が見ている）"
else
  fail "after の打ち方と依頼書の名前の確かめの検査が、崩した写しで落ちない:$bad52"
fi
