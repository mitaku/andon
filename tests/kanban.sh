#!/usr/bin/env bash
# kanban の CLI（cmd/kanban）の振る舞い。herdr-flightdeck の deck-v0.4.0 から写して Andon が直してきた
# 振る舞いテスト（tests/kanban/test-deck.mjs）を、ここで焼いた kanban に当てる。加えて --version。
# node が要る（CI では無ければ失敗、手元では skip）。
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
. tests/lib/kanban.sh
if ! command -v node >/dev/null; then
  if [ "${CI:-false}" = true ]; then echo 'FAIL kanban: CI requires node' >&2; exit 1; fi
  echo 'skip: node が無い'; exit 0
fi
pass=0
ok() { echo "ok   $1"; pass=$((pass + 1)); }
die() { echo "FAIL $1" >&2; exit 1; }

# 1. deck-v0.4.0 の振る舞いテスト（K4）
out=$(DECK_BIN="$kanban" node tests/kanban/test-deck.mjs) || { echo "$out"; die "test-deck.mjs"; }
echo "$out" | tail -1 | grep -qE ': [0-9]+ passed, 0 failed$' || { echo "$out"; die "test-deck.mjs の結果の行"; }
ok "test-deck.mjs（$(echo "$out" | tail -1 | sed 's/.*: //')）"

# 2. help の1行目。別名 deck は無い
help_out=$("$kanban" --help)
head -n 1 <<<"$help_out" | grep -q '^kanban: ' || die "kanban --help の1行目"
! grep -qw 'deck' <<<"$help_out" || die "kanban --help に deck が残っている"
ok "kanban --help"

# 3. --version（K4 で足す）。go build のままなら dev、CI は -X main.version でバージョンを入れる
ver=$("$kanban" --version) && grep -qE '^kanban [^ ]+$' <<<"$ver" || die "kanban --version: $("$kanban" --version)"
ok "kanban --version（$("$kanban" --version)）"

# 4. 形式の文書と schema が指す文書が repo にある（写す前の repo の concept.md・mod-design.md などを指したままにしない）
#    brief.md・report.md は kanban の中のファイルの名前、coordinator.md は前のバージョンの kanban のファイルの名前（ledger.md の履歴）、docs/ledger-format.md は写す元（herdr-flightdeck）の文書なので除く
refs=$(grep -ohE '(docs/)?[A-Za-z0-9_-]+\.md' schema/ledger/*.json docs/ledger.md $(ls cmd/kanban/*.go | grep -v _test.go) | grep -vxE 'brief\.md|report\.md|coordinator\.md|docs\/ledger-format\.md' | sort -u)
for r in $refs; do
  [ -f "$r" ] || [ -f "docs/$r" ] || [ -f "docs/adr/$r" ] || die "指す先が無い文書: $r（schema/ledger・docs/ledger.md・cmd/kanban）"
done
ok "schema/ledger・docs/ledger.md・cmd/kanban が指す文書は全部ある"

# 5. 範囲の問い（ADR-0006 受け入れ条件 5）: kanban ask --kind scope が通り、questions.yaml に kind: scope が残り、lint が受ける
# サブシェルは cd を外へ漏らさないためだけに使う。( … ) || die にすると、|| の左なので set -e が中身ごと効かず、
# 最後の行のほかは落ちても先へ進む。だから || を付けずに set -e を効かせ、判定には1つずつ || die を付ける
(
  mkdir "$tmp/scope"
  cd "$tmp/scope"
  "$kanban" init --prefix S >/dev/null
  id=$("$kanban" add '誤字を1つ直す')
  [ "$("$kanban" ask "$id" '誤字は1つではなく3つ。どれを直すか' --kind scope)" = "$id#1" ] || die "kanban ask --kind scope の番号"
  grep -qx '  kind: scope' "kanban/issues/$id/questions.yaml" || die "questions.yaml に kind: scope が無い"
  grep -q '"kind": *"scope"' <<<"$("$kanban" show "$id" --json)" || die "kanban show --json に kind: scope が無い"
  "$kanban" lint >/dev/null || die "kind: scope の問いを lint が受けない"
  ! "$kanban" ask "$id" x --kind money >/dev/null 2>&1 || die "kanban ask --kind money が通る"
)
ok "kanban ask --kind scope が通り、questions.yaml に kind: scope が残る（lint も受ける）"

# 6. 形式 v3（ADR-0008 受け入れ条件 1）: init が version 3 と issues/ を作り、add が issues/<id>/issue.yaml を書く
(
  mkdir "$tmp/v3"
  cd "$tmp/v3"
  "$kanban" init --prefix A >/dev/null
  [ "$(sed -n 1p kanban/config.yaml)" = 'version: 3' ] || die "kanban init の config.yaml が version 3 でない"
  [ -d kanban/issues ] && [ ! -e kanban/tasks ] || die "kanban init が issues/ を作らないか tasks/ を作る"
  id=$("$kanban" add 'one')
  [ -f "kanban/issues/$id/issue.yaml" ] || die "kanban add が issues/$id/issue.yaml を書かない"
  grep -q '"issue": {' <<<"$("$kanban" show "$id" --json)" || die "kanban show --json に issue が無い"
  [ "$("$kanban" lint)" = 'ok (1 issues)' ] || die "形式 v3 の kanban を lint が受けない"
)
ok "kanban init が version 3 と issues/ を作り、add が issues/<id>/issue.yaml を書く"

# 7. v2 の kanban は全部の sub command が同じ1行で止まり（終了コード 1）、何も書かない。手で移す手順を当てた写しは lint を通る
v2=$tmp/v2/app
mkdir -p "$v2/kanban/tasks/A-0001/library" "$v2/kanban/tasks/A-0002"
printf '# by hand\nversion: 2\nprefix: A\nrepos: []\n' >"$v2/kanban/config.yaml"
printf 'id: A-0001\ntitle: one\nstatus: done\n' >"$v2/kanban/tasks/A-0001/task.yaml"
printf '{"next": [{"to": "task", "text": "x"}]}\n' >"$v2/kanban/tasks/A-0001/library/report.json"
printf 'id: A-0002\ntitle: two\nstatus: todo\nafter: [A-0001]\n' >"$v2/kanban/tasks/A-0002/task.yaml"
printf -- '- n: 1\n  text: which?\n  status: open\n  asked: 2026-11-01T00:00:00Z\n' >"$v2/kanban/tasks/A-0002/questions.yaml"
mkdir -p "$v2/kanban/tasks/A-0002/library/questions"
printf '{"kind": "scope", "question": "which?", "options": [{"label": "a"}], "from": "task"}\n' >"$v2/kanban/tasks/A-0002/library/questions/1.json"
want='kanban: config.yaml is format 2; move it by hand (docs/operate.md)'
before=$(cd "$v2" && find . -print0 | sort -z | xargs -0 ls -ld --time-style=+%s.%N 2>/dev/null; find . -type f -print0 | sort -z | xargs -0 cat)
for c in 'init --root .' 'add x' list ready 'show A-0001' 'start A-0002' 'set A-0002 title=y' 'review A-0002' 'done A-0002' \
         'report A-0002' lint tick 'routine list' 'config set chief_of_staff=t9' 'ask A-0002 why' questions \
         'answer A-0002#1 this' 'received A-0002#1' 'migrate --root .' root; do
  # shellcheck disable=SC2086
  rc=0; (cd "$v2" && KANBAN_ROOT= "$kanban" $c </dev/null >"$tmp/v2.out" 2>"$tmp/v2.err") || rc=$?
  [ "$rc" = 1 ] && [ "$(cat "$tmp/v2.err")" = "$want" ] && [ ! -s "$tmp/v2.out" ] || die "v2 の kanban で kanban の CLI の $c: 終了コード $rc・$(cat "$tmp/v2.err" "$tmp/v2.out")"
done
after=$(cd "$v2" && find . -print0 | sort -z | xargs -0 ls -ld --time-style=+%s.%N 2>/dev/null; find . -type f -print0 | sort -z | xargs -0 cat)
[ "$before" = "$after" ] || die "v2 の kanban に何か書いた"
ok "v2 の kanban は全部の sub command が「$want」の1行で止まり、何も書かない"
(
  # ADR-0008 決めたこと 7 の手順 3〜5（docs/ledger.md「Changes from version 2」）を写しに当てる
  cd "$v2/kanban"
  mv tasks issues
  for d in issues/*/; do mv "$d/task.yaml" "$d/issue.yaml"; done
  sed -i 's/^version: 2$/version: 3/' config.yaml
  for f in issues/*/library/report.json; do [ -e "$f" ] && sed -i 's/"to": *"task"/"to": "issue"/g' "$f"; done
  for f in issues/*/library/questions/*.json; do [ -e "$f" ] && sed -i 's/"from": *"task"/"from": "issue"/g' "$f"; done
  cd ..
  [ "$(KANBAN_ROOT= "$kanban" lint)" = 'ok (2 issues)' ] || die "手で移した v2 の写しが lint を通らない"
  grep -q '^A-0002 ' <<<"$(KANBAN_ROOT= "$kanban" list --all)" || die "手で移した v2 の写しの list に A-0002 が無い"
  grep -q '"text": *"which?"' <<<"$(KANBAN_ROOT= "$kanban" show A-0002 --json)" || die "手で移した v2 の写しの show に問いが無い"
  grep -q '"from": "issue"' kanban/issues/A-0002/library/questions/1.json || die "問いの from が issue に移っていない"
  grep -q '"to": "issue"' kanban/issues/A-0001/library/report.json || die "報告の to が issue に移っていない"
  [ "$(sed -n 1p kanban/config.yaml)" = '# by hand' ] || die "手で書いた config.yaml の1行目が残っていない"
)
ok "v2 の kanban の写しに手で移す手順を当てると kanban の CLI の lint が通り、list・show が読める"

# 8. 積んだ課題（ADR-0067 決めたこと 5・受け入れ条件 3・16）: Chief of Staff の端末が書いた stacked_on が名指す課題は待つ相手に数えず、
#    前の課題が review のままでも doing に戻れる。担当の端末が書いた stacked_on は信じず、今までどおり断り、kanban ready にも出ない
st=$tmp/stacked
mkdir -p "$st"
cd "$st"
"$kanban" init --prefix S >/dev/null
"$kanban" config set chief_of_staff=t5 >/dev/null
k() { HC_TERMINAL_ID=$1 "$kanban" "${@:2}"; }
base=$(printf 'a%.0s' $(seq 40))
prev=$(k t5 add '前の課題')
k t7 start "$prev" >/dev/null
k t7 review "$prev" >/dev/null
lone=$(k t5 add '積まない後ろの課題' --after "$prev")
next=$(k t5 add '積んだ後ろの課題' --after "$prev")
[ "$("$kanban" show "$next" --json | jq -r .issue.status)" = queued ] || die "after の残る課題が queued でない"
# 担当の端末（t9）が自分で書いたキーは信じない
k t9 set "$next" stacked_on="$prev" stacked_base="$base" >/dev/null
if k t9 start "$next" >/dev/null 2>"$tmp/st.err"; then die "担当の端末が書いた stacked_on で kanban start が通った"; fi
grep -q "waits for $prev" "$tmp/st.err" || die "担当の端末が書いた stacked_on の断りの文: $(cat "$tmp/st.err")"
if grep -q "$next" <<<"$("$kanban" ready)"; then die "担当の端末が書いた stacked_on で kanban ready に出た"; fi
# 否定の grep が当たる場合があることを同じ所で確かめる: 待つ相手の無い課題は kanban ready に出る
free=$(k t5 add '待つ相手の無い課題')
grep -q "$free" <<<"$("$kanban" ready)" || die "kanban ready が待つ相手の無い課題を出さない（否定の grep が何も見ていない）"
ok "担当の端末が kanban set で書いた stacked_on では、kanban start が今までどおり断り、kanban ready にも出ない"
# Chief of Staff の端末が書き直すと、前の課題が review のままでも起動でき、review から doing に戻れる
k t5 set "$next" stacked_on="$prev" stacked_base="$base" >/dev/null
grep -q "$next" <<<"$("$kanban" ready)" || die "Chief of Staff の端末が書いた stacked_on で kanban ready に出ない"
k t9 start "$next" >/dev/null || die "Chief of Staff の端末が書いた stacked_on で kanban start が断った"
k t9 review "$next" >/dev/null
k t9 start "$next" >/dev/null || die "積んだ課題が review から doing に戻れない"
[ "$("$kanban" show "$next" --json | jq -r '.issue.status + " " + (.issue.after | join(","))')" = "doing $prev" ] || die "積んだ課題の status か after が変わった"
[ "$("$kanban" show "$prev" --json | jq -r .issue.status)" = review ] || die "前の課題が review でない"
# 担当が分かれ目だけを書き換えると、2 つとも信じない
k t9 review "$next" >/dev/null
k t9 set "$next" stacked_base="$(printf 'b%.0s' $(seq 40))" >/dev/null
if k t9 start "$next" >/dev/null 2>&1; then die "担当が stacked_base を書き換えたのに kanban start が通った"; fi
ok "Chief of Staff の端末が書いた stacked_on の課題は、前の課題が review のままでも review から kanban start で doing に戻れる（after は残る）"
# stacked_on の無い課題は今までどおり断る
k t7 start "$lone" --force >/dev/null
k t7 review "$lone" >/dev/null
if k t7 start "$lone" >/dev/null 2>"$tmp/st.err"; then die "stacked_on の無い課題が review から kanban start で戻れた"; fi
grep -q "waits for $prev" "$tmp/st.err" || die "stacked_on の無い課題の断りの文: $(cat "$tmp/st.err")"
ok "stacked_on の無い課題は、前の課題が done でない間、review から kanban start で戻るのを今までどおり断られる"
cd "$OLDPWD"

# 9. 狙いの行（ADR-0075 決めたこと 14・受け入れ条件 1〜4）: kanban phase add / set / rm が config.yaml の phases を1行ずつ書き、
#    phases に無い id を課題に書くことを断る
ph=$tmp/phase
mkdir -p "$ph"
cd "$ph"
"$kanban" init --prefix P >/dev/null
cfg=kanban/config.yaml
# phases の行を「id|title」の並びで読む（kanban phase は1行を「  - id: …」「    title: …」の2行で書く）
rows() { sed -n '/^phases:/,/^[^ ]/{s/^  - id: //p;s/^    title: /|/p;}' "$cfg" | paste -sd ' ' | sed 's/ |/|/g; s/ /,/g'; }
phase_of() { "$kanban" show "$1" --json | jq -r '.issue.phase // "-"'; }
# 受け入れ条件 1: 末尾に足す。同じ id は断り、理由の1行が id を名指す
"$kanban" phase add z "前からある行" >/dev/null
"$kanban" phase add a "t" >/dev/null
[ "$(rows)" = "z|前からある行,a|t" ] || die "phase add a のあと、phases の末尾が id: a・title: t でない: $(cat "$cfg")"
before=$(cat "$cfg")
if "$kanban" phase add a "t" >/dev/null 2>"$tmp/ph.err"; then die "同じ id の phase add が通った"; fi
[ "$(wc -l <"$tmp/ph.err")" = 1 ] && grep -q 'phase a is already' "$tmp/ph.err" || die "同じ id の phase add の理由が、id を名指す1行でない: $(cat "$tmp/ph.err")"
[ "$(cat "$cfg")" = "$before" ] || die "断った phase add が config.yaml を書いた"
ok "受け入れ条件 1: kanban phase add a \"t\" が phases の末尾に id: a・title: t を足し、2回目は id を名指す1行で断る"
# 受け入れ条件 2: title を直し、並びは変わらない。無い id は断る
"$kanban" phase set a title="u" >/dev/null
[ "$(rows)" = "z|前からある行,a|u" ] || die "phase set a のあと、title か並びが違う: $(cat "$cfg")"
before=$(cat "$cfg")
if "$kanban" phase set nope title="u" >/dev/null 2>"$tmp/ph.err"; then die "無い id の phase set が通った"; fi
grep -q 'phase nope is not in config.yaml phases' "$tmp/ph.err" || die "無い id の phase set の理由: $(cat "$tmp/ph.err")"
[ "$(cat "$cfg")" = "$before" ] || die "断った phase set が config.yaml を書いた"
ok "受け入れ条件 2: kanban phase set a title=\"u\" が title を u にし、並びを変えない。無い id は断る"
# 受け入れ条件 4: phases に無い id は add も set も断り、課題を作らず書き換えない。ある id は通り、phase= は欄を消す
if "$kanban" add "x" --phase nope >/dev/null 2>"$tmp/ph.err"; then die "kanban add --phase nope が通った"; fi
grep -q 'phase nope is not in config.yaml phases' "$tmp/ph.err" || die "kanban add --phase nope の理由: $(cat "$tmp/ph.err")"
[ -z "$(ls kanban/issues)" ] || die "断った kanban add --phase nope が課題を作った: $(ls kanban/issues)"
id=$("$kanban" add "x" --phase a)
[ "$(phase_of "$id")" = a ] || die "kanban add --phase a が phase: a を書かない"
before=$(cat "kanban/issues/$id/issue.yaml")
if "$kanban" set "$id" phase=nope >/dev/null 2>"$tmp/ph.err"; then die "kanban set phase=nope が通った"; fi
grep -q 'phase nope is not in config.yaml phases' "$tmp/ph.err" || die "kanban set phase=nope の理由: $(cat "$tmp/ph.err")"
[ "$(cat "kanban/issues/$id/issue.yaml")" = "$before" ] || die "断った kanban set phase=nope が issue.yaml を書き換えた"
"$kanban" set "$id" phase=z >/dev/null
[ "$(phase_of "$id")" = z ] && grep -qx 'phase: z' "kanban/issues/$id/issue.yaml" || die "kanban set phase=z が phase: z を書かない"
"$kanban" set "$id" phase= >/dev/null
[ "$(phase_of "$id")" = - ] && ! grep -q '^phase:' "kanban/issues/$id/issue.yaml" || die "kanban set phase= が欄を消さない"
ok "受け入れ条件 4: phases に無い id は kanban add --phase も kanban set phase= も断って何も書かず、ある id は通り、phase= は欄を消す"
# 受け入れ条件 3: その id を持つ課題があれば、片付いた課題でも断り、理由の1行が課題の数を言う。無ければ通る
"$kanban" set "$id" phase=a >/dev/null
"$kanban" done "$id" >/dev/null
before=$(cat "$cfg")
if "$kanban" phase rm a >/dev/null 2>"$tmp/ph.err"; then die "片付いた課題が phase: a を持つのに phase rm a が通った"; fi
[ "$(wc -l <"$tmp/ph.err")" = 1 ] && grep -q 'phase a is the phase of 1 issue ' "$tmp/ph.err" || die "phase rm a の理由が、課題の数を言う1行でない: $(cat "$tmp/ph.err")"
[ "$(cat "$cfg")" = "$before" ] || die "断った phase rm が config.yaml を書いた"
"$kanban" set "$id" phase= >/dev/null
"$kanban" phase rm a >/dev/null || die "その id を持つ課題が無いのに phase rm a が断った"
[ "$(rows)" = "z|前からある行" ] || die "phase rm a のあと、phases が z だけでない: $(cat "$cfg")"
"$kanban" lint >/dev/null || die "phase の口で書いた kanban を lint が受けない"
ok "受け入れ条件 3: kanban phase rm a は phase: a の片付いた課題があると課題の数を言う1行で断り、無ければ行を消す"
cd "$OLDPWD"

echo "kanban: $pass ok"
