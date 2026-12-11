#!/usr/bin/env bash
# オーナー待ち（features/waiting.md）。切り離した kanban で、Chief of Staff がオーナーの課題を足し（andon issue ask --new --now）、
# オーナーと同じく andon waiting list で判断の行として読む。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

ledger_init V
p1=$(HC_TERMINAL_ID=tc "$kanban" add "$run の親の課題 1" --profile claude)
p2=$(HC_TERMINAL_ID=tc "$kanban" add "$run の親の課題 2" --profile claude)
export HC_TERMINAL_ID=tc
echo '{"labels":{"role":"chief-of-staff"}}' >"$tmp/hc/tc.json"
q="{\"kind\": \"users\", \"question\": \"$run の書き出しは CSV だけにするか\", \"options\": [{\"label\": \"CSV だけ\", \"pick\": true}, {\"label\": \"Excel も\"}], \"from\": \"chief-of-staff\"}"
owner_of() { "$kanban" show "$1" --json | jq -c '.issue | {id, title, parent, who, status}'; }

# ow-ask-new: オーナーの課題が足され、who: person と問いを持つ
step "ow-ask-new: 親 $p1 の下にオーナーの課題を足す" "$andon" issue ask --new --now --parent "$p1" - <<<"$q"
a=$(sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p' "$tmp/step.out")
echo "  | ${a:-無い}: $( [ -n "$a" ] && owner_of "$a")"
[ -n "$a" ] && "$kanban" show "$a" --json | jq -e --arg p "$p1" '.issue.who == "person" and .issue.parent == $p and (.issue.title | endswith("（オーナーの判断待ち）"))' >/dev/null \
  && jq -e '.kind == "users" and .from == "chief-of-staff"' "$tmp/project/kanban/issues/$a/library/questions/1.json" >/dev/null \
  && ok "ow-ask-new: オーナーの課題 $a が who: person・親 $p1 で足され、問い 1 が library/questions/1.json に置かれる" \
  || fail "ow-ask-new: オーナーの課題か問いが無い・形が違う"

# ow-same-title: 同じ問いでも親が違えば別のオーナーの課題になる。同じ親で打ち直すと断り、課題を増やさない
step "ow-same-title: 同じ問いを親 $p2 の下に足す" "$andon" issue ask --new --now --parent "$p2" - <<<"$q"
b=$(sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p' "$tmp/step.out")
echo "  | ${b:-無い}: $( [ -n "$b" ] && owner_of "$b")"
[ -n "$b" ] && [ "$b" != "$a" ] && [ "$("$kanban" show "$b" --json | jq -r .issue.parent)" = "$p2" ] \
  && ok "ow-same-title: 親の違う同じタイトルは取り違えず、別のオーナーの課題 $b になる" \
  || fail "ow-same-title: 親の違う同じ問いが別の課題にならない"
n0=$("$kanban" list --json | jq length)
step "ow-same-title: 同じ問いを親 $p1 の下に打ち直す" "$andon" issue ask --new --now --parent "$p1" - <<<"$q" \
  && fail "ow-same-title: 問いを持つ同じオーナーの課題があるのに通った" \
  || { grep -qF "同じ問いのオーナーの課題 $a がもうある" "$tmp/step.out" && [ "$("$kanban" list --json | jq length)" = "$n0" ] \
    && ok "ow-same-title: 同じ親の同じ問いは、同じ問いの課題 $a があると言って断り、課題を増やさない" \
    || fail "ow-same-title: 断った理由が同じ問いの課題でないか、断ったのに課題が増えた"; }

# ow-broken-same: 同じ親の同じ問いのオーナーの課題の問いの置き場（questions.yaml）が読めないと、問い 0 件と読まず、
# その課題を名指して問いを読めないと言って断り、kanban に何も書かない（印も問いも置かず、課題も増やさない）
p3=$("$kanban" add "$run の親の課題 3" --profile claude)
c=$("$kanban" add --parent "$p3" -- "$(jq -r .question <<<"$q")（オーナーの判断待ち）")
printf 'broken: true\n' >"$tmp/project/kanban/issues/$c/questions.yaml"
n2=$("$kanban" list --json | jq length) l2=$(wc -l <"$tmp/project/kanban/log.jsonl")
step "ow-broken-same: 問いの置き場を読めない同じ問いの課題 $c がある親 $p3 の下に足す" "$andon" issue ask --new --now --parent "$p3" - <<<"$q" \
  && fail "ow-broken-same: 同じ問いの課題 $c の問いを読めないのに通った" \
  || { grep -qF "課題 $c の問いを読めない" "$tmp/step.out" \
    && ok "ow-broken-same: 同じ問いの課題 $c の問いを読めないと、その課題を名指して断る" \
    || fail "ow-broken-same: 同じ問いの課題の問いを読めないと言って断らない"; }
echo "  | $c: $(owner_of "$c")。kanban の課題 $n2 → $("$kanban" list --json | jq length)、log.jsonl $l2 → $(wc -l <"$tmp/project/kanban/log.jsonl") 行"
[ "$("$kanban" list --json | jq length)" = "$n2" ] && [ "$(wc -l <"$tmp/project/kanban/log.jsonl")" = "$l2" ] \
  && ok "ow-broken-same: 断った ask --new は、課題を増やさず、課題 $c にも印や問いを書かない" \
  || fail "ow-broken-same: 断った ask --new が kanban に書いた"
# 壊した置き場を残すと、続く andon waiting list が読めない警告を出すので、消してから片付ける
rm -f "$tmp/project/kanban/issues/$c/questions.yaml"
"$kanban" done "$c" >/dev/null && "$kanban" done "$p3" >/dev/null || fail "ow-broken-same: 課題 $c と $p3 を片付けられない"

# ow-waiting: オーナー待ちに、2つの課題が判断の行として出る（答えられる問い）
step "ow-waiting: andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
jq -c '{slots, items: [.items[] | {kind, id, question, answerable}]}' "$tmp/step.out" 2>/dev/null | sed 's/^/  waiting: /'
jq -e --arg a "$a" --arg b "$b" '[.items[] | select(.kind == "decision" and .answerable == true) | .id] | sort == ([$a, $b] | sort)' "$tmp/step.out" >/dev/null \
  && ok "ow-waiting: オーナー待ちに $a と $b が答えられる判断の行として出る" \
  || fail "ow-waiting: 判断の行が足した2つの課題と違う"
step "ow-waiting: andon waiting list を打つ（人が読む出力）" "$andon" waiting list \
  && grep -qF "$a" "$tmp/step.out" && ok "ow-waiting: 人が読む出力にも $a が出る" || fail "ow-waiting: 人が読む出力に $a が無い"

# ow-symlink: issue.yaml が kanban の外を指す symlink の課題は、andon waiting list が中身を読まず、読めない課題として警告して数えない。
# 外のファイルはオーナーの課題の形にしてあり、辿って読めばオーナー待ちの行に出る
sl=$("$kanban" add "$run の外を指す issue.yaml の課題" --profile claude)
slf=$tmp/project/kanban/issues/$sl/issue.yaml
printf 'id: %s\ntitle: %s の外の中身\nstatus: todo\nwho: person\n' "$sl" "$run" >"$tmp/outside-issue.yaml"
mv "$slf" "$tmp/symlink-own.yaml" && ln -s "$tmp/outside-issue.yaml" "$slf"
step "ow-symlink: issue.yaml が外を指す課題 $sl のある kanban で andon waiting list --json を打つ" "$andon" waiting list --json
! grep -qF "$run の外の中身" "$tmp/step.out" && grep -qF "$sl の issue.yaml が読めない（数えない）" "$tmp/step.out" && grep -qF "\"$a\"" "$tmp/step.out" \
  && ok "ow-symlink: 外を指す issue.yaml の課題 $sl を読まずに警告し、ほかのオーナーの課題 $a は出る" \
  || fail "ow-symlink: 外を指す issue.yaml の中身を出したか、読めない課題として警告しない"
rm -f "$slf" && mv "$tmp/symlink-own.yaml" "$slf" && "$kanban" done "$sl" >/dev/null || fail "ow-symlink: 課題 $sl を片付けられない"

# ow-deep: kanban の CLI が読めない、alias なしで 32 段より深い issue.yaml・questions.yaml は、andon waiting list が読めない課題・問いとして
# 警告して数えず、andon waiting answer はその問いに答えを書かずに断り、andon issue board は理由つきの読めない課題にして中身を出さない。
# 深いのは足した行 deep: だけで、その行を消せばどの文書もふつうに読める
deep=$(printf '%.0s[' $(seq 40))x$(printf '%.0s]' $(seq 40))
dqj() { printf '{"kind": "users", "question": "%s", "options": [{"label": "CSV だけ", "pick": true}, {"label": "Excel も"}], "from": "chief-of-staff"}' "$1"; }
"$andon" issue ask --new --now --parent "$p1" - <<<"$(dqj "$run の深い issue.yaml の問い")" >"$tmp/deep.out" 2>&1
di=$(sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p' "$tmp/deep.out")
"$andon" issue ask --new --now --parent "$p1" - <<<"$(dqj "$run の深い questions.yaml の問い")" >"$tmp/deep.out" 2>&1
dq=$(sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p' "$tmp/deep.out")
dif=$tmp/project/kanban/issues/$di/issue.yaml dqf=$tmp/project/kanban/issues/$dq/questions.yaml
[ -n "$di" ] && [ -n "$dq" ] && echo "deep: $deep" >>"$dif" && echo "  deep: $deep" >>"$dqf" && cp "$dqf" "$tmp/deep-questions.yaml" \
  || fail "ow-deep: 深い issue.yaml と questions.yaml のオーナーの課題を作れない"
step "ow-deep: 深い issue.yaml の課題 $di と深い questions.yaml の課題 $dq のある kanban で andon waiting list --json を打つ" "$andon" waiting list --json
grep -qF "$di の issue.yaml が読めない（数えない）" "$tmp/step.out" && ! grep -qF "\"$di\"" "$tmp/step.out" && grep -qF "\"$a\"" "$tmp/step.out" \
  && ok "ow-deep: 深い issue.yaml の課題 $di を読めない課題として警告して数えず、ほかのオーナーの課題 $a は出る" \
  || fail "ow-deep: 深い issue.yaml の課題を数えたか、読めない課題として警告しない"
grep -qF "$dq の questions.yaml が読めない（問いを数えない）" "$tmp/step.out" \
  && ! grep -qF "\"$dq#1\"" "$tmp/step.out" && grep -qF "\"$a\"" "$tmp/step.out" \
  && sed -n '/^{/,$p' "$tmp/step.out" | jq -e --arg id "$dq" '[.. | objects | select(.id? == $id)] | length == 1 and (.[0] | has("question") or has("ask") | not)' >/dev/null \
  && ok "ow-deep: 深い questions.yaml の課題 $dq は、問いを読めないと警告して数えない" \
  || fail "ow-deep: 深い questions.yaml の問いを数えたか、問いを読めないと警告しない"
arc=0; step "ow-deep: 端末の外で andon waiting answer $dq#1 --option 1 を打つ" env -u HC_TERMINAL_ID "$andon" waiting answer "$dq#1" --option 1 || arc=$?
[ "$arc" = 1 ] && grep -qF "questions.yaml が読めない" "$tmp/step.out" && cmp -s "$dqf" "$tmp/deep-questions.yaml" \
  && ok "ow-deep: andon waiting answer は深い questions.yaml の問い $dq#1 に答えを書かず、読めないと言って断る" \
  || fail "ow-deep: andon waiting answer が深い questions.yaml の問いに答えを書いたか、読めないと言わない（終了コード $arc）"
step "ow-deep: andon issue board --json を打つ" "$andon" issue board --json --since "$(date -u -d '-1 day' +%Y-%m-%dT%H:%M:%SZ)"
jq -e --arg id "$di" '[.issues[] | select(.id == $id)] | length == 1 and .[0].broken == "nests deeper than 32 levels when opened"' "$tmp/step.out" >/dev/null \
  && ! grep -qF "$run の深い issue.yaml の問い" "$tmp/step.out" \
  && ok "ow-deep: andon issue board は深い issue.yaml の課題 $di を、深さの理由つきの読めない課題にして中身を出さない" \
  || fail "ow-deep: andon issue board が深い issue.yaml の課題を読んだか、深さの理由で読めない課題にしない"
# yaml.v3 は通すが、alias を開くと 64 KiB より膨らむ issue.yaml（2 万字の文字列を alias で 4 回開く。足した行 bomb<n>: を消せば
# ふつうに読める）も、読めない課題として警告して数えない。alias を多段に重ねた小さな文書は yaml.v3 自身が断り、上限を打たない
"$andon" issue ask --new --now --parent "$p1" - <<<"$(dqj "$run の alias を開くと膨らむ issue.yaml の問い")" >"$tmp/deep.out" 2>&1
db=$(sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p' "$tmp/deep.out")
dbf=$tmp/project/kanban/issues/$db/issue.yaml
[ -n "$db" ] && { printf 'bomb0: &b0 "%s"\n' "$(printf '%0*d' 20000 0)"; echo 'bomb1: [*b0, *b0, *b0, *b0]'; } >>"$dbf" \
  || fail "ow-deep: alias を開くと膨らむ issue.yaml の課題を作れない"
step "ow-deep: alias を開くと膨らむ issue.yaml の課題 $db のある kanban で andon waiting list --json を打つ" "$andon" waiting list --json
grep -qF "$db の issue.yaml が読めない（数えない）" "$tmp/step.out" && ! grep -qF "\"$db\"" "$tmp/step.out" && grep -qF "\"$a\"" "$tmp/step.out" \
  && ok "ow-deep: alias を開くと膨らむ issue.yaml の課題 $db を、読めない課題として警告して数えない" \
  || fail "ow-deep: alias を開くと膨らむ issue.yaml の課題を数えたか、読めない課題として警告しない"
sed -i '/^bomb[0-9]*: /d' "$dbf" && "$kanban" answer "$db#1" "CSV だけ" >/dev/null && "$kanban" received "$db#1" >/dev/null && "$kanban" done "$db" >/dev/null \
  || fail "ow-deep: 課題 $db を片付けられない"
sed -i '/^ *deep: \[/d' "$dif" "$dqf" && "$kanban" answer "$di#1" "CSV だけ" >/dev/null && "$kanban" answer "$dq#1" "CSV だけ" >/dev/null \
  && "$kanban" received "$di#1" >/dev/null && "$kanban" received "$dq#1" >/dev/null && "$kanban" done "$di" >/dev/null && "$kanban" done "$dq" >/dev/null \
  || fail "ow-deep: 課題 $di・$dq を片付けられない"

# ow-old-name: 名前を変える前の andon waiting --json（古いホストの部品が打つ形）は、新しい名前を1行で言って終了コード 2 で終わり、何も出さない
rc=0; step "ow-old-name: 古い名前 andon waiting --json を打つ" "$andon" waiting --json || rc=$?
[ "$rc" = 2 ] && [ "$(wc -l <"$tmp/step.out")" = 1 ] && grep -qF 'andon waiting list に名前が変わった' "$tmp/step.out" \
  && ok "ow-old-name: andon waiting --json は andon waiting list を1行で言って終了コード 2 で終わり、オーナー待ちを出さない" \
  || fail "ow-old-name: 古い名前が終了コード 2 と新しい名前の1行で断られない（終了コード $rc）"
# 2語の古い名前・消えた名詞だけ・子の無い1語の古い名前・名詞が生きている名詞だけの古い名前のフラグだけの形・
# 1語目が1語の葉のまま残る2語の古い名前も、同じく断る（振り分けの分かれ道ごとに1つ。機械が打つ葉は ADR-0053 切る案 5、
# 役が打つ葉は切る案 4）。
# 断れずに実行しても本物を書かないよう、置き場は一時の空の所に向ける
mkdir -p "$tmp/old-name/ws" "$tmp/old-name/pkg"
for pair in 'delegate show --json|andon delegation show' 'delegate|andon delegation' 'measure --json|andon metrics show' \
  'dispatcher --once|andon dispatcher run' 'signal delivered fp 1|andon signal mark-delivered' 'version stamp unknown|andon package stamp' \
  'gate S-0001|andon issue gate' 'issue ready S-0001|andon issue submit' 'publish x.md|andon file publish'; do
  old=${pair%%|*} neu=${pair#*|}
  rc=0; step "ow-old-name: 古い名前 andon $old を打つ" env ANDON_WORKSPACE="$tmp/old-name/ws" ANDON_HOME="$tmp/old-name/pkg" "$andon" $old || rc=$?
  [ "$rc" = 2 ] && [ "$(wc -l <"$tmp/step.out")" = 1 ] && grep -qF "$neu に名前が変わった" "$tmp/step.out" \
    && ok "ow-old-name: andon $old は $neu を1行で言って終了コード 2 で終わる" \
    || fail "ow-old-name: andon $old が終了コード 2 と $neu の1行で断られない（終了コード $rc）"
done

# ow-json: JSON を出せる葉は --json を受け、標準出力が JSON として読める（ADR-0053 決めたこと 13）。いつも JSON を出す葉（issue show・version・
# issue gate）は葉が --json を読まず、振り分けが外して渡す。--help は JSON の出し方の行を持ち、JSON を出せない葉は持たない
step "ow-json: andon issue show $p1 --json を打つ" "$andon" issue show "$p1" --json \
  && jq -e --arg p "$p1" '.id == $p' "$tmp/step.out" >/dev/null \
  && step "ow-json: andon version --json を打つ" "$andon" version --json && jq -e '.root' "$tmp/step.out" >/dev/null \
  && ok "ow-json: いつも JSON を出す issue show と version は --json を受けて JSON を出す" \
  || fail "ow-json: issue show か version が --json を受けないか、JSON を出さない"
rc=0; step "ow-json: andon issue gate $p1 --dry-run --json を打つ（report.json が無いので fix）" "$andon" issue gate "$p1" --dry-run --json || rc=$?
[ "$rc" = 1 ] && jq -e '.decision == "fix"' "$tmp/step.out" >/dev/null \
  && ok "ow-json: gate は --json を受け、判定を JSON で出す（fix は終了コード 1）" \
  || fail "ow-json: gate が --json を受けないか、判定を JSON で出さない（終了コード $rc）"
step "ow-json: andon issue show --help を打つ" "$andon" issue show --help >/dev/null \
  && grep -qx 'JSON: --json を付けても付けなくても、JSON を標準出力に出す' "$tmp/step.out" \
  && step "ow-json: andon issue finish --help を打つ" "$andon" issue finish --help >/dev/null && ! grep -q '^JSON: ' "$tmp/step.out" \
  && ok "ow-json: JSON を出せる葉の --help は JSON の行を持ち、JSON を出せない葉は持たない" \
  || fail "ow-json: --help の JSON の行が違う"

# ow-tray-deploy: Cloudflare へ出す葉 andon tray deploy は、一覧の葉に載り、--help がセルの外で打つことを言う。
# トークンの無い本番の打ち方は、設定のファイルも node も読む前に終了コード 2 で断る（Cloudflare に触れない）
step "ow-tray-deploy: andon help --all を打つ" "$andon" help --all >/dev/null \
  && grep -q '^ *tray deploy ' "$tmp/step.out" \
  && step "ow-tray-deploy: andon tray deploy --help を打つ" "$andon" tray deploy --help >/dev/null \
  && grep -qF 'bin/bootstrap tray-deploy' "$tmp/step.out" \
  && ok "ow-tray-deploy: andon tray deploy は一覧の葉に載り、--help がセルの外の bin/bootstrap tray-deploy から打つと言う" \
  || fail "ow-tray-deploy: andon tray deploy が一覧に無いか、--help が打つ場所を言わない"
rc=0; step "ow-tray-deploy: トークンなしで andon tray deploy --config を打つ" env -u CLOUDFLARE_API_TOKEN "$andon" tray deploy --config "$tmp/none.json" || rc=$?
if [ "$rc" = 2 ] && grep -qF 'CLOUDFLARE_API_TOKEN が無い' "$tmp/step.out"; then
  ok "ow-tray-deploy: トークンの無い本番の打ち方は終了コード 2 で断る"
else
  fail "ow-tray-deploy: トークンの無い本番の打ち方を断らない（終了コード $rc）"
fi

# ow-history-match: andon issue history --match の値が -h・--help・- で始まる文字でも、使い方でなく検索の結果を出す
# （値の -h は help の旗でなく、--match=<値> の形も同じ）
if step "ow-history-match: --match -h を打つ" "$andon" issue history --json --match -h \
  && jq -e '.issues | type == "array"' "$tmp/step.out" >/dev/null \
  && step "ow-history-match: --match --help を打つ" "$andon" issue history --json --match --help \
  && jq -e '.issues | type == "array"' "$tmp/step.out" >/dev/null; then
  ok "ow-history-match: --match の値の -h・--help は help でなく、検索の結果（JSON）を出す"
else
  fail "ow-history-match: --match の値の -h か --help を使い方と読んだ"
fi
if step "ow-history-match: --match=-h を打つ" "$andon" issue history --json '--match=-h' \
  && jq -e '.issues | type == "array"' "$tmp/step.out" >/dev/null; then
  ok "ow-history-match: --match=<値> の形は、値が - で始まっても検索の結果を出す"
else
  fail "ow-history-match: --match=-h を検索と読まなかった"
fi

# ow-board-rename: kanban の CLI が rename で issue.yaml を書き換え続ける間も、andon issue board はその課題を読めない課題に
# せず、rename した中身を読む。issue.yaml が外を指す symlink の課題は symbolic link の読めない課題にし、外の中身を出さない。
# rename は別の inode のファイル2つを交互に置く（同じ inode を置き直すと、確かめたものと開いたものが同じに見えて競合にならない）。
# 確かめてから開き直して照らす読み方は、この入力で数回に1回、rename の課題を symbolic link と取り違える
br=$("$kanban" add "$run の rename され続ける課題" --profile claude)
bs=$("$kanban" add "$run の外を指す issue.yaml の課題（ボード）" --profile claude)
brf=$tmp/project/kanban/issues/$br/issue.yaml bsf=$tmp/project/kanban/issues/$bs/issue.yaml
printf 'id: %s\ntitle: %s の外の中身（ボード）\nstatus: todo\n' "$bs" "$run" >"$tmp/outside-board.yaml"
mv "$bsf" "$tmp/board-own.yaml" && ln -s "$tmp/outside-board.yaml" "$bsf"
cat >"$tmp/renamer.py" <<'EOF'
import os, sys, time
f, d = sys.argv[1], sys.argv[2]
with open(f, "rb") as h:
    body = h.read()
srcs, swap = [os.path.join(d, "rename.a"), os.path.join(d, "rename.b")], os.path.join(d, "rename.swap")
for s in srcs:
    with open(s, "wb") as h:
        h.write(body)
open(os.path.join(d, "rename.started"), "w").close()
n, end = 0, time.time() + 120
while not os.path.exists(os.path.join(d, "rename.stop")) and time.time() < end:
    try:
        os.unlink(swap)
    except FileNotFoundError:
        pass
    os.link(srcs[n % 2], swap)
    os.rename(swap, f)
    n += 1
print(n)
EOF
python3 "$tmp/renamer.py" "$brf" "$tmp" >"$tmp/rename.count" 2>&1 &
rp=$!
for _ in $(seq 100); do [ -e "$tmp/rename.started" ] && break; sleep 0.1; done
bsince=$(date -u -d '-1 day' +%Y-%m-%dT%H:%M:%SZ)
runs=0 bad=0 symbad=0 leak=0 badout=
for _ in $(seq 60); do
  runs=$((runs + 1))
  bout=$("$andon" issue board --json --since "$bsince" 2>&1) || { bad=$((bad + 1)); badout=${badout:-$bout}; continue; }
  jq -e --arg id "$br" --arg t "$run の rename され続ける課題" '[.issues[] | select(.id == $id)] | length == 1 and (.[0] | (has("broken") | not) and .title == $t)' <<<"$bout" >/dev/null \
    || { bad=$((bad + 1)); badout=${badout:-$bout}; }
  jq -e --arg id "$bs" '[.issues[] | select(.id == $id)] | length == 1 and .[0].broken == "symbolic link"' <<<"$bout" >/dev/null || symbad=$((symbad + 1))
  if grep -qF "$run の外の中身（ボード）" <<<"$bout"; then leak=$((leak + 1)); fi
done
touch "$tmp/rename.stop"
wait "$rp"
renames=$(cat "$tmp/rename.count")
echo "  | rename $renames 回の間に andon issue board --json --since $bsince を $runs 回打った。$br が読めない課題か別の中身 $bad 回、$bs が symbolic link でない $symbad 回、外の中身が出た $leak 回"
if [ -n "$badout" ]; then sed -n '1,40s/^/  | /p' <<<"$badout"; fi
step "ow-board-rename: rename を止めたあとに andon issue board --json を打つ" "$andon" issue board --json --since "$bsince" >/dev/null
if ! [[ "$renames" =~ ^[0123456789]+$ ]] || [ "$renames" -lt 1000 ]; then
  fail "ow-board-rename: rename を打てなかった（$renames）"
elif [ "$bad" = 0 ]; then
  ok "ow-board-rename: rename され続ける課題 $br を、$runs 回とも読めない課題にせず、rename した中身で読む"
else
  fail "ow-board-rename: rename の間に読めない課題になった（$bad / $runs 回）"
fi
rm -f "$bsf" && mv "$tmp/board-own.yaml" "$bsf" && "$kanban" done "$br" >/dev/null && "$kanban" done "$bs" >/dev/null || fail "ow-board-rename: 課題 $br・$bs を片付けられない"
[ "$symbad" = 0 ] && ok "ow-board-rename: 外を指す issue.yaml の課題 $bs は、$runs 回とも symbolic link の読めない課題になる" \
  || fail "ow-board-rename: symlink の課題を symbolic link の読めない課題にしない（$symbad / $runs 回）"
[ "$leak" = 0 ] && ok "ow-board-rename: symlink の先の中身は $runs 回とも出力に出ない" \
  || fail "ow-board-rename: symlink の先の中身が出力に出た（$leak / $runs 回）"

# ow-later: Chief of Staff が印 later を書いたオーナーの課題は、呼ばずに置いてある行になる。日（later_until）が来るか、
# 印を担当の端末が書き直すと、また呼ぶ
row_of() { jq -c --arg id "$1" '.items[] | select(.id == $id) | {id, call, later, later_until}' "$tmp/step.out" 2>/dev/null; }
why="$run 急がない。次のリリースで決めればよい"
step "ow-later: Chief of Staff（tc）が $a に印 later を書く" "$kanban" set "$a" later="$why"
step "ow-later: 印のあとに andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  waiting: $(row_of "$a") $(row_of "$b")"
jq -e --arg a "$a" --arg b "$b" --arg w "$why" '[.items[] | select(.id == $a or .id == $b) | [.id, .call, (.later // "")]] == [[$b, true, ""], [$a, false, $w]]' "$tmp/step.out" >/dev/null \
  && ok "ow-later: $a は call: false で印の理由を持ち、呼んでいる $b の後に並ぶ" \
  || fail "ow-later: 印を書いた $a が置いてある行にならない・並びが違う"
step "ow-later: 印のあとに andon waiting list を打つ（人が読む出力）" "$andon" waiting list
grep -q '^置いてあるもの 1 件' "$tmp/step.out" && grep -qF "置いた理由: $why" "$tmp/step.out" \
  && ok "ow-later: 人が読む出力に「置いてあるもの 1 件」と置いた理由が出る" \
  || fail "ow-later: 人が読む出力に置いてあるものの見出しか理由が無い"
step "ow-later: Chief of Staff が $a に先の日 later_until=2999-12-31 を書く" "$kanban" set "$a" later_until=2999-12-31
step "ow-later: 先の日のあとに andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  waiting: $(row_of "$a")"
jq -e --arg a "$a" '.items[] | select(.id == $a) | .call == false and .later_until == "2999-12-31"' "$tmp/step.out" >/dev/null \
  && ok "ow-later: 日が先なら $a は置いたままで、呼ぶ日 2999-12-31 が出る" \
  || fail "ow-later: 日が先なのに $a を呼んだか、呼ぶ日が出ない"
step "ow-later: Chief of Staff が $a に来た日 later_until=2000-01-01 を書く" "$kanban" set "$a" later_until=2000-01-01
step "ow-later: 日が来たあとに andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  waiting: $(row_of "$a")"
jq -e --arg a "$a" '.items[] | select(.id == $a) | .call == true' "$tmp/step.out" >/dev/null \
  && ok "ow-later: 日が来た $a はまた呼ぶ（call: true）" \
  || fail "ow-later: 日が来たのに $a を呼ばない"
step "ow-later: Chief of Staff が later_until を消す" "$kanban" set "$a" later_until=
step "ow-later: 担当の端末 tw が $a の印 later を書き直す" env HC_TERMINAL_ID=tw "$kanban" set "$a" later="$why"
step "ow-later: 担当が書いたあとに andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  waiting: $(row_of "$a")"
jq -e --arg a "$a" '.items[] | select(.id == $a) | .call == true and (has("later") | not)' "$tmp/step.out" >/dev/null \
  && ok "ow-later: 担当の端末が書いた印は信じず、$a をまた呼ぶ" \
  || fail "ow-later: 担当の端末が書いた印で $a を置いたままにした"

# ow-ask-later: 作る口は呼ぶか置いておくかを言い切らせる。旗が無ければ理由を言って断り、Chief of Staff の --later は印を書いて
# 置いてある行にし、担当の端末の --later は断る。どの断りでも課題は増えない
q2="{\"kind\": \"users\", \"question\": \"$run の一覧の既定の並びを変えるか\", \"options\": [{\"label\": \"変えない\", \"pick\": true}, {\"label\": \"新しい順\"}], \"from\": \"chief-of-staff\"}"
why2="$run 急がない。答えを待つ仕事が無い"
n1=$("$kanban" list --json | jq length)
step "ow-ask-later: 旗なしで ask --new を打つ" "$andon" issue ask --new --parent "$p2" - <<<"$q2" \
  && fail "ow-ask-later: 旗なしの ask --new が通った" \
  || { grep -qF '呼ぶか置いておくかを言い切る' "$tmp/step.out" && [ "$("$kanban" list --json | jq length)" = "$n1" ] \
    && ok "ow-ask-later: 旗なしの ask --new は、呼ぶか置いておくかを言い切れと言って断り、課題を増やさない" \
    || fail "ow-ask-later: 旗なしの断りの理由が違うか、課題が増えた"; }
step "ow-ask-later: 担当の端末 tw が --later を打つ" env HC_TERMINAL_ID=tw "$andon" issue ask --new --later "$why2" --parent "$p2" - <<<"$q2" \
  && fail "ow-ask-later: 担当の端末の --later が通った" \
  || { grep -qF -- '--later で印を書くのは Chief of Staff の端末だけ' "$tmp/step.out" && [ "$("$kanban" list --json | jq length)" = "$n1" ] \
    && ok "ow-ask-later: 担当の端末の --later は、Chief of Staff の端末だけと言って断り、課題を増やさない" \
    || fail "ow-ask-later: 担当の端末の --later の断りの理由が違うか、課題が増えた"; }
step "ow-ask-later: Chief of Staff（tc）が --later --until で足す" "$andon" issue ask --new --later "$why2" --until 2999-12-31 --parent "$p2" - <<<"$q2"
c=$(sed -n 's/^\([A-Z]*-[0-9]*\)#1$/\1/p' "$tmp/step.out")
step "ow-ask-later: 足したあとに andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  waiting: $( [ -n "$c" ] && row_of "$c")"
[ -n "$c" ] && jq -e --arg c "$c" --arg w "$why2" '.items[] | select(.id == $c) | .call == false and .later == $w and .later_until == "2999-12-31"' "$tmp/step.out" >/dev/null \
  && ok "ow-ask-later: --later --until で足した $c は、印の理由と呼ぶ日を持つ置いてある行（call: false）になる" \
  || fail "ow-ask-later: --later --until で足した課題が置いてある行にならない"

# ow-slots: オーナー待ちの担当の課題が上限（既定の 2）以上でも、動いている課題が上限より少なければ空きは正になる
for i in 1 2; do
  w=$("$kanban" add "$run の判断を待つ担当の課題 $i" --profile claude)
  step "ow-slots: 担当の端末 tw$i が $w を doing にする" env HC_TERMINAL_ID="tw$i" "$kanban" start "$w"
  step "ow-slots: $w が判断の問いを出す" env HC_TERMINAL_ID="tw$i" "$kanban" ask "$w" "$run の担当 $i の問い" --kind users
done
step "ow-slots: andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  slots: $(jq -c .slots "$tmp/step.out" 2>/dev/null)"
jq -e '.slots.waiting >= .slots.limit and .slots.working < .slots.limit and .slots.free == .slots.limit - .slots.working and .slots.free > 0 and (.slots | has("waiting_full") | not)' "$tmp/step.out" >/dev/null \
  && ok "ow-slots: オーナー待ちが上限以上でも、空き（slots.free）は上限から動いている数を引いた正の数で、waiting_full は無い" \
  || fail "ow-slots: オーナー待ちが上限以上で空きが 0 か、waiting_full がある"
step "ow-slots: andon waiting list を打つ（人が読む出力）" "$andon" waiting list
if grep -q '起動しない' "$tmp/step.out"; then fail "ow-slots: 人が読む出力に、オーナー待ちで新しい課題を起動しないの文がある"
elif grep -qE 'の枠: 上限 2、動いている 0、オーナー待ち 2、空き 2$' "$tmp/step.out"; then ok "ow-slots: 人が読む枠の行は空き 2 で、新しい課題を起動しないの文が無い"
else fail "ow-slots: 人が読む枠の行が違う"; fi

# ow-stackable: 前の課題が今の回の gate（approve）を通って review にいて、after の済んでいない相手がその1つだけの queued の課題は
# stackable に出る。待つ相手が2つ残る queued の課題は出ない（ADR-0067 決めたこと 4・6）
sh=1111111111111111111111111111111111111111
# 積めるのは repo のある課題だけなので、切り離した kanban に repo を1つ登録する（kanban の CLI に登録の口は無い）
sed -i 's|^repos: \[\]$|repos:\n  - github.com/example/app|' "$tmp/project/kanban/config.yaml"
grep -q '^  - github.com/example/app$' "$tmp/project/kanban/config.yaml" || fail "ow-stackable: 切り離した kanban に repo を登録できない"
sp=$("$kanban" add "$run の積む先の課題" --profile claude --repo github.com/example/app)
sw=$("$kanban" add "$run の動いている課題" --profile claude --repo github.com/example/app)
step "ow-stackable: 担当の端末 tw3 が $sp を doing にする" env HC_TERMINAL_ID=tw3 "$kanban" start "$sp"
step "ow-stackable: 担当の端末 tw3 が $sp を review にする" env HC_TERMINAL_ID=tw3 "$kanban" review "$sp"
step "ow-stackable: 担当の端末 tw4 が $sw を doing にする" env HC_TERMINAL_ID=tw4 "$kanban" start "$sw"
mkdir -p "$tmp/project/kanban/issues/$sp/library/gate"
jq -n --arg c "$sh" '{commit: $c, pr: "https://github.com/example/app/pull/1"}' >"$tmp/project/kanban/issues/$sp/library/report.json"
jq -n --arg h "$sh" --arg at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" '{head: $h, at: $at, decision: "approve", reasons: []}' >"$tmp/project/kanban/issues/$sp/library/gate/$sh.json"
sn=$("$kanban" add "$run の積める課題" --profile claude --repo github.com/example/app --after "$sp")
s2=$("$kanban" add "$run の待つ相手が2つの課題" --profile claude --repo github.com/example/app --after "$sp,$sw")
step "ow-stackable: andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  stackable: $(jq -c .stackable "$tmp/step.out" 2>/dev/null)"
jq -e --arg n "$sn" --arg p "$sp" --arg s2 "$s2" '(.stackable | index({id: $n, on: $p})) != null and ([.stackable[] | select(.id == $s2)] | length) == 0' "$tmp/step.out" >/dev/null \
  && ok "ow-stackable: $sn は $sp の上に積める課題として stackable に出て、待つ相手が2つの $s2 は出ない" \
  || fail "ow-stackable: stackable に $sn が無いか、待つ相手が2つの $s2 が出た"
step "ow-stackable: andon waiting list を打つ（人が読む出力）" "$andon" waiting list
grep -qF "$sn（$sp の上）" "$tmp/step.out" && grep -q '^積める課題 [0-9]* 件: ' "$tmp/step.out" \
  && ok "ow-stackable: 人が読む出力に「積める課題 N 件」の行が出て、$sn（$sp の上）を持つ" \
  || fail "ow-stackable: 人が読む出力に積める課題の行が無い"

# ow-reserved: dispatcher が予約の控え（library/reserved.json）を置いた review の課題は、マージの依頼の行を残して予約済みと
# 待っているものを出し、slots.waiting から slots.reserved に移る（ADR-0068 決めたこと 13・受け入れ条件 19）
step "ow-reserved: 控えを置く前に andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
before=$(jq -c '.slots' "$tmp/step.out" 2>/dev/null)
echo "  slots（控えの前）: $before"
printf '{"at": "2026-11-21T05:00:00Z", "waiting": "order"}\n' >"$tmp/project/kanban/issues/$sp/library/reserved.json"
step "ow-reserved: $sp に予約の控えを置いて andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  slots（控えの後）: $(jq -c .slots "$tmp/step.out" 2>/dev/null)"
echo "  $sp の行: $(jq -c --arg s "$sp" '[.items[] | select(.id == $s) | {kind, reserved}]' "$tmp/step.out" 2>/dev/null)"
jq -e --arg s "$sp" '[.items[] | select(.id == $s and .kind == "merge") | .reserved] == [{at: "2026-11-21T05:00:00Z", waiting: "order"}]' "$tmp/step.out" >/dev/null \
  && ok "ow-reserved: $sp のマージの依頼の行は残って予約済み（時刻と order）を持つ" \
  || fail "ow-reserved: $sp のマージの依頼の行に予約済み（時刻と order）が無い"
jq -e --argjson b "${before:-null}" '$b != null
  and .slots.reserved == ($b.reserved // 0) + 1 and .slots.waiting == $b.waiting - 1 and .slots.working == $b.working' "$tmp/step.out" >/dev/null \
  && ok "ow-reserved: 枠は slots.waiting から slots.reserved に 1 移り、working は変わらない" \
  || fail "ow-reserved: 枠が slots.waiting から slots.reserved に移らないか、working が変わる"
rcall=$(jq -c --arg s "$sp" '[.items[] | select(.id == $s and .kind == "merge") | .call]' "$tmp/step.out" 2>/dev/null)
step "ow-reserved: andon waiting list を打つ（人が読む出力）" "$andon" waiting list
grep -q '、予約済み 1、' "$tmp/step.out" && grep -qF '。予約済み（2026-11-21T05:00:00Z から）。列で順が前の PR を待っている' "$tmp/step.out" \
  && ok "ow-reserved: 人が読む出力の枠の行に「予約済み 1」、$sp の行に予約の時刻と待っているものが出る" \
  || fail "ow-reserved: 人が読む出力の枠の行か $sp の行に予約済みが出ない"
under=$(sed -n '/^予約済み 1 件（行燈を灯さない。/{n;p;}' "$tmp/step.out") under=${under%%（*}
echo "  予約済みの見出しの下の行: ${under:-無い}"
[[ "$under" == "マージの依頼 $sp" || "$under" == "マージの依頼 $sp#"* ]] \
  && ok "ow-reserved: 人が読む出力は $sp の行を、置いてあるものと分けて「予約済み 1 件」の見出しの下に出す" \
  || fail "ow-reserved: 人が読む出力に予約済みの見出しが無いか、その下に $sp の行が無い"
rm -f "$tmp/project/kanban/issues/$sp/library/reserved.json"
# 予約済みの行は呼ばず（call: false）、控えが無くなると呼ぶ行に戻る（ADR-0068 決めたこと 13 の 2026-12-05 の追記）
step "ow-reserved: 控えを消して andon waiting list --json を打つ" "$andon" waiting list --json >/dev/null
echo "  $sp の行の call（控えの後 → 消した後）: $rcall → $(jq -c --arg s "$sp" '[.items[] | select(.id == $s and .kind == "merge") | .call]' "$tmp/step.out" 2>/dev/null)"
[ "$rcall" = '[false]' ] && jq -e --arg s "$sp" '[.items[] | select(.id == $s and .kind == "merge") | .call] == [true]' "$tmp/step.out" >/dev/null \
  && ok "ow-reserved: $sp の予約済みの行は呼ばず（call: false）、控えを消すと呼ぶ行に戻る" \
  || fail "ow-reserved: $sp の予約済みの行が呼んでいるか、控えを消しても呼ぶ行に戻らない"

# ow-behind: 前の PR 待ちの担当の課題（今の回の gate の記録が behind の review の課題と、今の回の記録がまだ無い信じられる積んだ review の課題）は、
# slots.working にも slots.waiting にも数えず slots.behind に数え、items に行を足さない（ADR-0067 決めたこと 10）。internal/waiting/waiting.go の
# behind と internal/ledger/stacked.go の Stacked の分岐ごとに課題を 1 つずつ動かし、1 つ前の枠と比べる
bslots() { # bslots <見出し>: andon waiting list --json を打ち、枠の数と行の課題を 1 行の JSON で出す（打てなければ空）
  step "ow-behind: $1" "$andon" waiting list --json >"$tmp/behind.log" || { cat "$tmp/behind.log" >&2; return 0; }
  sed -n '1,2p;$p' "$tmp/behind.log" >&2 # 見出しと打った command と終了コードを残す（出力の全文は長いので残さない）
  jq -c '{working: .slots.working, waiting: .slots.waiting, behind: (.slots.behind // 0), ids: [.items[].id]}' "$tmp/step.out" 2>/dev/null || true
}
moved() { # moved <前> <後> <working の差> <behind の差>: 枠が差のとおりに動き、オーナー待ちは変わらない
  [ -n "$1" ] && [ -n "$2" ] && jq -e --argjson p "$1" --argjson w "$3" --argjson b "$4" \
    '.working == $p.working + $w and .behind == $p.behind + $b and .waiting == $p.waiting' <<<"$2" >/dev/null
}
bhd=2222222222222222222222222222222222222222 bho=3333333333333333333333333333333333333333
# 時刻は待たずに渡す。課題は過去の時刻 bt0 に review に入れ（kanban の DECK_NOW）、gate の記録はその 1 秒後の bt1（2 つ目は bt2）を書く。
# 記録を前の回にする入れ直しは、記録の 1 秒後の bt2 に打つ（時刻を秒より粗く比べる誤りも、前の回の記録を見分けられずに落ちる）
bt0=2026-11-21T06:00:00Z bt1=2026-11-21T06:00:01Z bt2=2026-11-21T06:00:02Z
breview() { # breview <課題> <担当の端末>: 担当の端末で時刻 bt0 に review に入れ、報告（report.json。commit は $bhd）を置く
  env DECK_NOW="$bt0" HC_TERMINAL_ID="$2" "$kanban" start "$1" >/dev/null && env DECK_NOW="$bt0" HC_TERMINAL_ID="$2" "$kanban" review "$1" >/dev/null \
    && mkdir -p "$tmp/project/kanban/issues/$1/library/gate" \
    && jq -n --arg c "$bhd" '{commit: $c, pr: "https://github.com/example/app/pull/9"}' >"$tmp/project/kanban/issues/$1/library/report.json" \
    || fail "ow-behind: $1 を review に入れられない"
}
bput() { # bput <課題> <head> <decision> <時刻>: その時刻の gate の記録を置く
  jq -n --arg h "$2" --arg d "$3" --arg at "$4" '{head: $h, at: $at, decision: $d, reasons: ["前の課題 V-0001 の PR がまだ main に入っていない"], merged: false}' \
    >"$tmp/project/kanban/issues/$1/library/gate/$2.json"
}
bset() { # bset <端末> <課題> <key=value>…: 端末で予約キーを書く
  local t=$1; shift
  env HC_TERMINAL_ID="$t" "$kanban" set "$@" >/dev/null || fail "ow-behind: 端末 $t が $1 に ${*:2} を書けない"
}
# 記録で決まる課題 ba: 今の回の behind → doing に戻す → review に入れ直して前の回にする
ba=$("$kanban" add "$run の前の PR 待ちの課題" --profile claude --repo github.com/example/app)
breview "$ba" tw5
b0=$(bslots "$ba を記録の無い review に入れて打つ")
bput "$ba" "$bhd" behind "$bt1"
b1=$(bslots "$ba に今の回の behind の記録を置いて打つ")
env HC_TERMINAL_ID=tw5 "$kanban" start "$ba" >/dev/null || fail "ow-behind: $ba を doing に戻せない"
b2=$(bslots "$ba を doing に戻して打つ")
env DECK_NOW="$bt2" HC_TERMINAL_ID=tw5 "$kanban" review "$ba" >/dev/null || fail "ow-behind: $ba を review に入れ直せない"
b3=$(bslots "$ba を review に入れ直し、behind の記録を前の回にして打つ")
# 読む記録で決まる課題 bc: 報告の commit と違う head の behind の記録 → 報告を消して報告の commit の behind の記録
bc=$("$kanban" add "$run の別の head の記録を持つ課題" --profile claude --repo github.com/example/app)
breview "$bc" tw8
b4=$(bslots "$bc を記録の無い review に入れて打つ")
bput "$bc" "$bho" behind "$bt1"
b5=$(bslots "$bc に報告の commit と違う head の behind の記録を置いて打つ")
rm -f "$tmp/project/kanban/issues/$bc/library/report.json"; bput "$bc" "$bhd" behind "$bt2"
b6=$(bslots "$bc の報告を消し、behind の記録を置いて打つ")
# 積んだ課題 bs: Chief of Staff（tc）が積む印を書く → base を commit でない値に → on を自分に → 戻して今の回の fix の記録を置く
bs=$("$kanban" add "$run の積んだ課題" --profile claude --repo github.com/example/app)
breview "$bs" tw6
b7=$(bslots "$bs を積む印の無い review に入れて打つ")
bset tc "$bs" "stacked_on=$sp" "stacked_base=$bhd"
b8=$(bslots "Chief of Staff が $bs に積む印を書いて打つ")
bset tc "$bs" stacked_base=not-a-commit
b9=$(bslots "Chief of Staff が $bs の stacked_base を commit でない値にして打つ")
bset tc "$bs" "stacked_base=$bhd" "stacked_on=$bs"
b10=$(bslots "Chief of Staff が $bs の stacked_on を $bs 自身にして打つ")
bset tc "$bs" "stacked_on=$sp"
b11=$(bslots "Chief of Staff が $bs の stacked_on を $sp に戻して打つ")
bput "$bs" "$bhd" fix "$bt1"
b12=$(bslots "$bs に今の回の fix の記録を置いて打つ")
# 積む印の書き手で決まる課題 bt: Chief of Staff が書く → 担当の端末が stacked_base を書き直す → Chief of Staff が戻す → 担当の端末が stacked_on を書き直す
bt=$("$kanban" add "$run の担当が積む印を書き直した課題" --profile claude --repo github.com/example/app)
breview "$bt" tw7
b13=$(bslots "$bt を積む印の無い review に入れて打つ")
bset tc "$bt" "stacked_on=$sp" "stacked_base=$bhd"
b14=$(bslots "Chief of Staff が $bt に積む印を書いて打つ")
bset tw7 "$bt" "stacked_base=$bho"
b15=$(bslots "担当の端末 tw7 が $bt の stacked_base を書き直して打つ")
bset tc "$bt" "stacked_base=$bhd"
b16=$(bslots "Chief of Staff が $bt の stacked_base を書き直して打つ")
bset tw7 "$bt" "stacked_on=$p1"
b17=$(bslots "担当の端末 tw7 が $bt の stacked_on を書き直して打つ")
n=0; for b in "$b0" "$b1" "$b2" "$b3" "$b4" "$b5" "$b6" "$b7" "$b8" "$b9" "$b10" "$b11" "$b12" "$b13" "$b14" "$b15" "$b16" "$b17"; do
  echo "  slots $n: ${b:-打てない}"; n=$((n + 1))
done
moved "$b0" "$b1" -1 1 && ok "ow-behind: 今の回の gate の記録が behind の $ba を、slots.working から外して slots.behind に数え、オーナー待ちは変わらない" \
  || fail "ow-behind: 今の回の behind の記録の課題を slots.behind に数えないか、working から外さないか、オーナー待ちに数える"
[ -n "$b1" ] && jq -e --arg a "$ba" '.ids | index($a) == null' <<<"$b1" >/dev/null \
  && ok "ow-behind: 前の PR 待ちの $ba に、items の行（マージの依頼）を足さない" \
  || fail "ow-behind: 前の PR 待ちの課題に items の行を足す"
moved "$b1" "$b2" 1 -1 && ok "ow-behind: doing に戻した $ba は、今の回の behind の記録があっても slots.working に数える" \
  || fail "ow-behind: review にいない課題を behind の記録で slots.behind に数える"
moved "$b2" "$b3" 0 0 && ok "ow-behind: review に入れ直した $ba の前の回の behind の記録は数えず、slots.working のまま" \
  || fail "ow-behind: 前の回の behind の記録で slots.behind に数える"
moved "$b4" "$b5" 0 0 && ok "ow-behind: 報告の commit と違う head の behind の記録は読まず、$bc は slots.working のまま" \
  || fail "ow-behind: 報告の commit と違う head の behind の記録で slots.behind に数える"
moved "$b5" "$b6" 0 0 && ok "ow-behind: 報告（report.json）の無い $bc は、behind の記録があっても slots.working のまま" \
  || fail "ow-behind: 報告の無い課題を behind の記録で slots.behind に数える"
moved "$b7" "$b8" -1 1 && ok "ow-behind: 今の回の記録がまだ無い、Chief of Staff が積む印を書いた $bs を slots.behind に数える" \
  || fail "ow-behind: 今の回の記録が無い信じられる積んだ課題を slots.behind に数えない"
moved "$b8" "$b9" 1 -1 && ok "ow-behind: stacked_base が 40 桁の commit でない $bs は、積んだ課題と信じず slots.working に数える" \
  || fail "ow-behind: stacked_base が commit でない積む印を信じる"
moved "$b9" "$b10" 0 0 && ok "ow-behind: stacked_on が課題自身の $bs は、積んだ課題と信じず slots.working のまま" \
  || fail "ow-behind: stacked_on が課題自身の積む印を信じる"
moved "$b10" "$b11" -1 1 && moved "$b11" "$b12" 1 -1 \
  && ok "ow-behind: 積んだ $bs も、今の回の gate の記録（fix）があればその判定で決め、slots.working に戻す" \
  || fail "ow-behind: 積んだ課題を、今の回の fix の記録があっても slots.behind に数える"
moved "$b13" "$b14" -1 1 && moved "$b14" "$b15" 1 -1 \
  && ok "ow-behind: 担当の端末が stacked_base を書き直した $bt は、積んだ課題と信じず slots.working に数える" \
  || fail "ow-behind: Chief of Staff でない端末が書き直した stacked_base を信じる"
moved "$b15" "$b16" -1 1 && moved "$b16" "$b17" 1 -1 \
  && ok "ow-behind: 担当の端末が stacked_on を書き直した $bt は、積んだ課題と信じず slots.working に数える" \
  || fail "ow-behind: Chief of Staff でない端末が書き直した stacked_on を信じる"

# ow-doing-gate: doing の担当の課題でも、今の head の gate の問いが開いていて、gate の外の問いがどれも受け取られていれば、
# マージの依頼の行に出し、枠はオーナー待ちに数える（ADR-0042 決めたこと 8 の 2026-12-11 の改め）。internal/waiting/waiting.go の
# mergeItem と othersReceived の分岐ごとに課題を動かし、1 つ前の枠と比べる
dslots() { # dslots <見出し>: andon waiting list --json を打ち、枠の数と課題 $dg の行を 1 行の JSON で出す（打てなければ空）
  step "ow-doing-gate: $1" "$andon" waiting list --json >"$tmp/doing.log" || { cat "$tmp/doing.log" >&2; return 0; }
  sed -n '1,2p;$p' "$tmp/doing.log" >&2
  jq -c --arg id "$dg" '{working: .slots.working, waiting: .slots.waiting, rows: [.items[] | select(.id == $id) | {kind, question, call}]}' "$tmp/step.out" 2>/dev/null || true
}
dmoved() { # dmoved <前> <後> <working の差> <waiting の差>
  [ -n "$1" ] && [ -n "$2" ] && jq -e --argjson p "$1" --argjson w "$3" --argjson o "$4" \
    '.working == $p.working + $w and .waiting == $p.waiting + $o' <<<"$2" >/dev/null
}
dg=$("$kanban" add "$run の gate の問いが開いたまま doing に戻った課題" --profile claude --repo github.com/example/app)
dlib=$tmp/project/kanban/issues/$dg/library
env HC_TERMINAL_ID=tw9 "$kanban" start "$dg" >/dev/null && mkdir -p "$dlib/questions" \
  && jq -n --arg c "$bhd" '{commit: $c, pr: "https://github.com/example/app/pull/12"}' >"$dlib/report.json" \
  || fail "ow-doing-gate: $dg を doing にできない"
d0=$(dslots "$dg を doing にして打つ")
# dispatcher が今の head の gate の問いを出す（gate がオーナーへ回した直後に担当が doing に戻った形）
env HC_TERMINAL_ID=dispatcher "$kanban" ask "$dg" "$run のマージするか" --kind line >/dev/null \
  && jq -n --arg r "$dlib/gate/$bhd.json" '{kind: "line", question: "マージするか", facts: ["delegation: merge=B < tier C", ("gate の記録 " + $r)], options: [{label: "オーナーがマージする", pick: true}, {label: "直させる"}], from: "gate"}' >"$dlib/questions/1.json" \
  || fail "ow-doing-gate: $dg に gate の問いを出せない"
d1=$(dslots "$dg に今の head の gate の問いを出して打つ")
# 担当が自分の問いを出す → 答えが出る（まだ受け取らない） → 受け取る
env HC_TERMINAL_ID=tw9 "$kanban" ask "$dg" "$run の書き出しは CSV だけにするか" --kind users >/dev/null && dqj "$run の書き出しは CSV だけにするか" | jq '.from = "issue"' >"$dlib/questions/2.json" \
  || fail "ow-doing-gate: $dg に担当の問いを出せない"
d2=$(dslots "$dg の担当が判断の問いを出して打つ")
"$kanban" answer "$dg#2" "CSV だけ" >/dev/null || fail "ow-doing-gate: $dg#2 に答えられない"
d3=$(dslots "$dg#2 に答えを書いて打つ")
env HC_TERMINAL_ID=tw9 "$kanban" received "$dg#2" >/dev/null || fail "ow-doing-gate: $dg#2 を受け取れない"
d4=$(dslots "$dg#2 を担当が受け取って打つ")
step "ow-doing-gate: andon waiting list を打つ（人が読む出力）" "$andon" waiting list
dtext=$(cat "$tmp/step.out")
# 担当が commit を足して報告の head が動く → gate の問いは前の head の問い
jq --arg c "$bho" '.commit = $c' "$dlib/report.json" >"$dlib/report.json.new" && mv "$dlib/report.json.new" "$dlib/report.json" || fail "ow-doing-gate: $dg の報告の head を動かせない"
d5=$(dslots "$dg の報告の head を動かして打つ")
printf '  d0 %s\n  d1 %s\n  d2 %s\n  d3 %s\n  d4 %s\n  d5 %s\n' "$d0" "$d1" "$d2" "$d3" "$d4" "$d5"
dmoved "$d0" "$d1" -1 1 && jq -e --arg q "$dg#1" '.rows == [{kind: "merge", question: $q, call: true}]' <<<"$d1" >/dev/null \
  && ok "ow-doing-gate: 今の head の gate の問いが開いた doing の $dg は、呼ぶマージの依頼の行に出て、slots.working から slots.waiting に移る" \
  || fail "ow-doing-gate: 今の head の gate の問いが開いた doing の課題が、マージの依頼の行に出ないか、オーナー待ちに数えない"
dmoved "$d1" "$d2" 0 0 && jq -e --arg q "$dg#2" '.rows == [{kind: "decision", question: $q, call: true}]' <<<"$d2" >/dev/null \
  && ok "ow-doing-gate: 担当の判断の問いが開いている間は、判断の行だけを出し、マージの依頼の行を出さない" \
  || fail "ow-doing-gate: 担当の判断の問いが開いている間に、マージの依頼の行が出るか、判断の行が無い"
dmoved "$d2" "$d3" 1 -1 && jq -e '.rows == []' <<<"$d3" >/dev/null \
  && ok "ow-doing-gate: 担当の問いに答えが出て受け取る前は、どの行も出さず slots.working に数える" \
  || fail "ow-doing-gate: 担当がまだ受け取っていない答えがあるのに、行を出すかオーナー待ちに数える"
dmoved "$d3" "$d4" -1 1 && jq -e --arg q "$dg#1" '.rows == [{kind: "merge", question: $q, call: true}]' <<<"$d4" >/dev/null \
  && ok "ow-doing-gate: 担当が答えを受け取ると、マージの依頼の行に戻り、slots.waiting に数える" \
  || fail "ow-doing-gate: 担当が答えを受け取っても、マージの依頼の行に戻らない"
grep -qF "マージの依頼 $dg#1（$run の gate の問いが開いたまま doing に戻った課題）" <<<"$dtext" \
  && ok "ow-doing-gate: 人が読む出力にも、$dg のマージの依頼の行（問い $dg#1）が出る" \
  || fail "ow-doing-gate: 人が読む出力に $dg のマージの依頼の行が無い"
dmoved "$d4" "$d5" 1 -1 && jq -e '.rows == []' <<<"$d5" >/dev/null \
  && ok "ow-doing-gate: 報告の head が動くと、前の head の gate の問いでは行を出さず slots.working に戻す" \
  || fail "ow-doing-gate: 前の head の gate の問いで、doing の課題を行に出すかオーナー待ちに数える"

# ow-anywhere: どこで打っても読む。一時のセルにプロジェクト2つ（x・y）と1つ（solo）を作り、KANBAN_ROOT を外して打つ
c2=$tmp/cell2 c1=$tmp/cell1
for p in "$c2/projects/x" "$c2/projects/y" "$c1/projects/solo"; do
  mkdir -p "$p" && "$kanban" init --root "$p" --prefix "$(basename "$p" | tr a-z A-Z)" >/dev/null \
    && KANBAN_ROOT=$p "$kanban" add "$run の $(basename "$p") の課題" >/dev/null || fail "ow-anywhere: 一時のセルの $p を作れない"
done
mkdir -p "$c1/notes"
at() { local d=$1 ws=$2; shift 2; (cd "$d" && env -u KANBAN_ROOT ANDON_WORKSPACE="$ws" "$@"); }
step "ow-anywhere: 2つのセルの根で andon waiting list --project x を打つ" at "$c2" "$c2" "$andon" waiting list --project x \
  && grep -q '^x の枠: ' "$tmp/step.out" && ok "ow-anywhere: セルの根で --project x を付けると x のオーナー待ちを出す" \
  || fail "ow-anywhere: セルの根の --project x で x の枠の行が出ない"
for d in "$c1" "$c1/notes"; do
  step "ow-anywhere: 1つのセルの ${d#"$tmp"/} で andon waiting list を打つ" at "$d" "$c1" "$andon" waiting list \
    && grep -q '^solo の枠: ' "$tmp/step.out" && ok "ow-anywhere: プロジェクトが1つのセルの ${d#"$tmp"/} では、省いても solo のオーナー待ちを出す" \
    || fail "ow-anywhere: 1つのセルの ${d#"$tmp"/} で省くと solo の枠の行が出ない"
done
step "ow-anywhere: 1つのセルの根で kanban list を打つ" at "$c1" "$c1" "$kanban" list \
  && grep -qF "$run の solo の課題" "$tmp/step.out" && ok "ow-anywhere: プロジェクトが1つのセルの根で、kanban list も solo の kanban を読む" \
  || fail "ow-anywhere: 1つのセルの根で kanban list が solo の課題を出さない"
rc=0; step "ow-anywhere: 2つのセルの根で --project を省いて andon waiting list を打つ" at "$c2" "$c2" "$andon" waiting list || rc=$?
[ "$rc" = 2 ] && grep -qF 'セルのプロジェクト: x・y' "$tmp/step.out" && grep -qF 'andon waiting list --project <slug>' "$tmp/step.out" \
  && ok "ow-anywhere: 2つのセルの根で省くと、終了コード 2 で x と y と --project を付ける1行を出す" \
  || fail "ow-anywhere: 2つのセルの根で省いたときに終了コード 2 と一覧が出ない（終了コード $rc）"
rc=0; step "ow-anywhere: 2つのセルの根で andon waiting list --project nosuch を打つ" at "$c2" "$c2" "$andon" waiting list --project nosuch || rc=$?
[ "$rc" = 2 ] && grep -qF 'プロジェクト nosuch は無い' "$tmp/step.out" \
  && ok "ow-anywhere: 無いプロジェクトの --project は終了コード 2 で断る" \
  || fail "ow-anywhere: 無いプロジェクトの --project が終了コード 2 で断られない（終了コード $rc）"
# --project を自分で読む葉（委譲）も同じに決まる。kanban の無い projects/<slug>/ の下でも、今いるフォルダで決まる
mkdir -p "$c2/projects/z/notes"
step "ow-anywhere: 2つのセルの根で andon delegation show --project x を打つ" at "$c2" "$c2" "$andon" delegation show --project x \
  && grep -q '^x: ' "$tmp/step.out" \
  && step "ow-anywhere: 1つのセルの notes で andon delegation show を打つ" at "$c1/notes" "$c1" "$andon" delegation show \
  && grep -q '^solo: ' "$tmp/step.out" \
  && step "ow-anywhere: kanban の無い projects/z/notes で andon delegation show を打つ" at "$c2/projects/z/notes" "$c2" "$andon" delegation show \
  && grep -q '^z: ' "$tmp/step.out" \
  && ok "ow-anywhere: delegation show も、--project・セルに1つだけ・kanban の無い projects/<slug>/ の下でプロジェクトが決まる" \
  || fail "ow-anywhere: delegation show のプロジェクトの決まり方が違う"
# --project は動詞のあとならどこでも受ける。後ろに置いた signal mark-delivered は usage にならず、記録に無い信号として断る（記録は一時の HOME）
rc=0; step "ow-anywhere: andon signal mark-delivered fp 3 --project x を打つ" at "$c2" "$c2" env HC_TERMINAL_ID=dispatcher "$andon" signal mark-delivered fp 3 --project x || rc=$?
[ "$rc" = 1 ] && grep -qF '記録に無い信号: fp' "$tmp/step.out" \
  && ok "ow-anywhere: 後ろに置いた --project を signal mark-delivered が受け、x の記録を見る" \
  || fail "ow-anywhere: 後ろに置いた --project を signal mark-delivered が受けない（終了コード $rc）"
# 使い方の文はどこで打つかを言わず、振り分けが足す --project の行を持つ
bad=
for l in "retro collect" "signal collect" "design start"; do
  # shellcheck disable=SC2086 # 葉の名前は空白で区切った語
  step "ow-anywhere: andon $l --help を打つ" "$andon" $l --help >/dev/null
  grep -q '^プロジェクト: --project <slug>' "$tmp/step.out" && ! grep -q 'projects/<slug>/ .*で打つ' "$tmp/step.out" || bad+=" $l"
done
[ -z "$bad" ] && ok "ow-anywhere: プロジェクトを読む葉の --help は --project の行を持ち、projects/<slug>/ で打つと言わない" \
  || fail "ow-anywhere: --help に --project の行が無いか、projects/<slug>/ で打つと言う:$bad"
step "ow-anywhere: kanban --help を打つ" "$kanban" --help
grep -qF 'only projects/<slug>/ with a kanban' "$tmp/step.out" \
  && ok "ow-anywhere: kanban --help は、上の projects/ に kanban が1つだけならそれ、の段を言う" \
  || fail "ow-anywhere: kanban --help に根の探し方の最後の段が無い"

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
sed 's/^/  /' "$tmp/hc.calls" "$tmp/gh.calls"
[ "$fails" = 0 ]
