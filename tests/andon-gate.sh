#!/usr/bin/env bash
# `andon issue gate` と `andon delegation`。本物の kanban の CLI と git・一時のセルの repo・偽の gh で回す。
# PR の head は手元の origin から取る（git の insteadOf）。GitHub には出ない。kanban の CLI は tests/lib/kanban.sh が焼く。
# ANDON_EMIT_DIR があれば、gate の記録と委譲を写す（tests/schema.sh が schema に通す）。
set -euo pipefail
for c in git jq; do command -v "$c" >/dev/null || { echo "skip: $c が無い"; exit 0; }; done
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
. "$(dirname "$0")/lib/andon.sh"
. "$(dirname "$0")/lib/kanban.sh"
export HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_NOSYSTEM=1
export GIT_COMMITTER_NAME=c GIT_COMMITTER_EMAIL=c@example.com
export ANDON_HOME="$andon_root/package" ANDON_WORKSPACE="$tmp/plant" GHQ_ROOT="$tmp/ghq"
unset KANBAN_ROOT HC_TERMINAL_ID
mkdir -p "$HOME" "$tmp/bin" "$tmp/gh"
pass=0
ok() { echo "ok   $1"; pass=$((pass + 1)); }
die() { echo "FAIL $1" >&2; exit 1; }
emit() { [ -z "${ANDON_EMIT_DIR:-}" ] || cp "$1" "$ANDON_EMIT_DIR/$2"; }
as_owner() { GIT_AUTHOR_NAME=o GIT_AUTHOR_EMAIL=owner@example.com "$@"; }
as_agent() { GIT_AUTHOR_NAME=a GIT_AUTHOR_EMAIL=agent@example.com "$@"; }

# 案件 repo: origin（PR の head を持つ）と、gate が fetch する clone
git init -q "$tmp/origin"
as_agent git -C "$tmp/origin" commit -q --allow-empty -m base
git clone -q "$tmp/origin" "$tmp/ghq/github.com/example/app"
git config --global url."file://$tmp/origin".insteadOf https://github.com/example/app
change() { # change <path> <行>: origin に commit して head を返す
    mkdir -p "$tmp/origin/$(dirname "$1")"; echo "$2" >> "$tmp/origin/$1"
    git -C "$tmp/origin" add -A; as_agent git -C "$tmp/origin" commit -qm "$1"; git -C "$tmp/origin" rev-parse HEAD
}

# 偽の gh: PR の事実は $tmp/gh/ のファイル（GitHub の checks は rollup.json）。書き込み（status・comment）は $tmp/gh/posted に1行ずつ、コメントの本文は $tmp/gh/bodies に足す。
# pr comment はコメントの URL を出す（commentfail があれば落ちる）
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
d=$tmp/gh
echo "\$*" >> \$d/calls   # 呼ばれたことの控え（止めている課題で gate が GitHub を読まないことを見る）
# pr view は --json の欄と -q の式を並びに依らずに読み、view.json から求めた欄だけを jq で切って返す（読みに欄を足しても台本を直さない。
# 元に無い欄は null）。gh は予約（autoMergeRequest）が無いときも null で答える。nofield があれば予約の欄の無い答え。
# URL では -q で欄 headRefOid か headRefName を読むだけで、-q が無いか、そのどちらも求めなければ 99 で落ちる（ほかの欄は足してよい）。
# view.json を読めなければ落ちる
if [ "\$1 \$2" = "pr view" ]; then
  set -e
  f= q= p=
  for a; do case \$p in --json) f=\$a ;; -q|--jq) q=\$a ;; esac; p=\$a; done
  case "\$3 \$4 \$5:,\$f,:\$q" in
    "7 --repo example/app:"*) ;;
    "https://github.com/example/app/pull/7 --json "*,headRefOid,*:?*|"https://github.com/example/app/pull/7 --json "*,headRefName,*:?*) ;;
    *) echo "unexpected gh \$*" >&2; exit 99 ;;
  esac
  v=\$(jq '. + {autoMergeRequest: (.autoMergeRequest // null)}' \$d/view.json)
  o=\$(printf '%s\n' "\$v" | jq -c --arg f "\$f" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])')
  [ ! -f \$d/nofield ] || o=\$(printf '%s\n' "\$o" | jq -c 'del(.autoMergeRequest)')
  if [ -n "\$q" ]; then printf '%s\n' "\$o" | jq -r "\$q"; else printf '%s\n' "\$o"; fi
  exit
fi
case "\$*" in
  "api graphql "*)  # statusCheckRollup.contexts を100件ずつ（after は前のページの件数）
    off=\$(printf '%s\n' "\$@" | sed -n 's/^after=//p'); echo "graphql \${off:-0}" >> \$d/pages
    jq --argjson off "\${off:-0}" --slurpfile v \$d/view.json '{data: {viewer: {login: "plant-bot"}, repository: {defaultBranchRef: {name: "main"}, pullRequest: {headRefOid: \$v[0].headRefOid,
      commits: {nodes: [{commit: {oid: \$v[0].headRefOid, statusCheckRollup: (if length == 0 then null else
        {contexts: {pageInfo: {hasNextPage: (length > \$off + 100), endCursor: ((\$off + 100) | tostring)}, nodes: .[\$off:\$off + 100]}} end)}}]}}}}}' \$d/rollup.json ;;
  "api --paginate --slurp repos/example/app/pulls/7/files") cat \$d/files.json ;;
  "pr diff 7 --repo example/app") cat \$d/diff ;;
  "api repos/example/app/compare/"*) # PR の分かれ目より後の既定ブランチの変更（compare.json が無ければ進んでいない）
    if [ -f \$d/compare.json ]; then cat \$d/compare.json; else echo '{"ahead_by":0,"files":[]}'; fi ;;
  "api repos/example/app/rules/branches/main?per_page=100") # 既定の branch の ruleset の規則（rules.json が無ければ規則が無い。rulesfail があれば落ちる）
    [ ! -f \$d/rulesfail ] || { cat \$d/rulesfail >&2; exit 1; }
    if [ -f \$d/rules.json ]; then cat \$d/rules.json; else echo '[]'; fi ;;
  "api -X POST repos/example/app/statuses/"*) echo "status \$*" >> \$d/posted ;;
  "pr merge 7 --repo example/app --disable-auto") echo "disable" >> \$d/posted   # 予約（view.json の autoMergeRequest）を外す
    jq 'del(.autoMergeRequest)' \$d/view.json > \$d/view.new && mv \$d/view.new \$d/view.json ;;
  "pr comment 7 --repo example/app --body "*) [ ! -f \$d/commentfail ] || { echo "HTTP 502" >&2; exit 1; }
    echo "comment" >> \$d/posted; printf '%s\n' "\$7" >> \$d/bodies
    echo x >> \$d/ncomments; echo "https://github.com/example/app/pull/7#issuecomment-\$(wc -l < \$d/ncomments)" ;;
  *) echo "unexpected gh \$*" >&2; exit 99 ;;
esac
EOF
# 偽の hc: HC_TERMINAL_ID の端末のラベル（$tmp/labels）
cat > "$tmp/bin/hc" <<EOF
#!/bin/sh
[ "\$1" = get ] && printf '{"address":"%s","labels":%s}\n' "\$2" "\$(cat $tmp/labels)"
EOF
chmod +x "$tmp/bin/"*
export PATH="$tmp/bin:$PATH"
# rollup <状態…>: GitHub の checks（CheckRun の status/conclusion か ctx:<state>）。gate 自身の andon/gate の印をいつも混ぜる
# （既定は説明文とリンクの無い failure。gate_state・gate_desc・gate_link で変える）
rollup() {
    printf '%s\n' "$@" | jq -R -s --arg gs "${gate_state:-FAILURE}" --arg gd "${gate_desc:-}" --arg gl "${gate_link:-}" '[split("\n")[] | select(. != "") |
      if startswith("ctx:") then {__typename: "StatusContext", context: "ci/x", state: .[4:]}
      else (split("/") | {__typename: "CheckRun", name: "test", status: .[0], conclusion: (.[1] // "")}) end]
      + [{__typename: "StatusContext", context: "andon/gate", state: $gs, description: $gd, targetUrl: $gl}]' > "$tmp/gh/rollup.json"
}
rollup COMPLETED/SUCCESS
# pr <path> <行数>: PR の head を進め、view・files・diff を作る
pr() {
    head=$(change "$1" "${3:-x}")
    jq -n --arg h "$head" '{state:"OPEN",isDraft:false,headRefName:"feat",headRefOid:$h,baseRefName:"main",
      mergeStateStatus:"CLEAN",mergeable:"MERGEABLE",author:{login:"plant-bot"},changedFiles:1,isCrossRepository:false}' > "$tmp/gh/view.json"
    jq -n --arg p "$1" --argjson n "$2" '[[{filename:$p,additions:$n,deletions:0}]]' > "$tmp/gh/files.json"
    printf '+++ b/%s\n+%s\n' "$1" "${3:-x}" > "$tmp/gh/diff"
    git -C "$tmp/wt" fetch -q origin && git -C "$tmp/wt" checkout -q "$head"
}

# セルの repo（オーナーのもの）と kanban
git init -q "$tmp/plant"
printf 'owner = "owner@example.com"\n' > "$tmp/plant/andon.toml"
echo '{"repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"]}}}' > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" add -A; as_owner git -C "$tmp/plant" commit -qm plant
mkdir -p "$tmp/plant/projects/demo"
cd "$tmp/plant/projects/demo"
kanban init --prefix D --repo github.com/example/app >/dev/null
export KANBAN_ROOT=$PWD
kanban config set chief_of_staff=t5 >/dev/null
git clone -q "$tmp/origin" "$tmp/wt"
id=$(HC_TERMINAL_ID=t5 kanban add 'docs を直す' --profile claude)
HC_TERMINAL_ID=t5 kanban set "$id" status=doing review=on must_fix=major branch=feat "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
lib=kanban/issues/$id/library
gate() { local rc=0; "$andon" issue gate "$@" >"$tmp/out" 2>"$tmp/err" || rc=$?; echo "$rc"; }
# rereport: 担当が直して返し直す（doing に戻し、andon issue report、kanban を review へ。andon issue は review の課題に report を打てない）
rereport() {
    HC_TERMINAL_ID=t5 kanban set "$id" status=doing >/dev/null
    HC_TERMINAL_ID=t7 "$andon" issue report "$id" <<<'## Report' >/dev/null
    HC_TERMINAL_ID=t7 kanban review "$id" >/dev/null
}
expect() { # expect <rc> <decision> <理由に含む語>
    local rc=$1; shift
    [ "$got" = "$rc" ] && jq -e --arg d "$1" --arg w "${2:-}" '.decision == $d and ($w == "" or any(.reasons[]; contains($w)))' "$tmp/out" >/dev/null ||
        { cat "$tmp/out" "$tmp/err" >&2; die "want rc $rc $*, got rc $got"; }
}

# 1. report.json が無ければ記録も GitHub への書き込みもせず fix
pr docs/a.md 3
got=$(gate "$id"); expect 1 fix 'report.json'
[ ! -e "$lib/gate" ] && [ ! -e "$tmp/gh/posted" ] || die '信じられる PR が無いのに書いた'
ok '信じられる PR（report.json の pr）が無ければ記録せずに fix'

# 担当の手順: report → レビュアーの findings → ready
export HC_TERMINAL_ID=t7
"$andon" issue report "$id" --pr https://github.com/example/app/pull/7 <<<'## Report' >/dev/null
rev=$(HC_TERMINAL_ID=t5 kanban add "$id のレビュー" --parent "$id" --profile codex-review)
mkdir -p "kanban/issues/$rev/library"
findings() { jq -n --arg c "$1" --argjson f "${2:-[]}" '{commit: $c, findings: $f}' > "kanban/issues/$rev/library/findings.json"; }
findings "$head"
HC_TERMINAL_ID=t5 kanban review "$rev" >/dev/null
"$andon" issue submit "$id" >/dev/null
unset HC_TERMINAL_ID

# 2. 委譲が無ければ approve にならない（全部オーナー）
got=$(gate "$id"); expect 4 needs_human 'delegation: merge=none < tier B'
rec="$lib/gate/$head.json"
jq -e '.tier == "B" and .delegation == {merge: "none", ok: false} and .review.state == "current" and (.review | has("issue") and (has("task") | not)) and .merged == false' "$rec" >/dev/null
# ADR-0056 決めたこと 4（A1）: 委譲の外でも、条件表の検査を回してから委譲を見る（オーナー待ちは検査とレビューが済んだものだけ）
jq -e '.checks == [{cmd: "test -f docs/a.md", ok: true}] and .reasons == ["delegation: merge=none < tier B"]' "$rec" >/dev/null || die "委譲の外で検査を回していない: $(jq -c '{checks, reasons}' "$rec")"
grep -q comment "$tmp/gh/posted" || die 'コメントを書いていない'
ok '委譲が無ければ needs_human（検査を回し、記録を書き、status と comment を付ける）'
# ADR-0056 A3: オーナー待ちは緑（context=andon/gate・state=success）。印は commit status の andon/gate（ADR-0054 決めたこと 4）。説明文は見出しに最初の理由を括弧で持つ（ADR-0054 決めたこと 5）
grep -q 'context=andon/gate .*state=success .*description=andon gate: メンテナーの判断が要る変更です（自動でマージしてよい範囲を超える変更）' <<<"$(grep 'status ' "$tmp/gh/posted")" ||
    die "オーナー待ちに緑の印と理由の括弧が無い: $(cat "$tmp/gh/posted")"
! grep -q 'status .*state=failure' "$tmp/gh/posted" || die "オーナー待ちに赤い印を書いた: $(cat "$tmp/gh/posted")"
grep -q 'status .*state=failure' <<<"status api -X POST repos/example/app/statuses/x -f context=andon/gate -f state=failure" || die '赤い印の検査が当たらない（上の検査が何も見ていない）'
# ADR-0054 決めたこと 6（A5）: コメントを先に書き、gh pr comment が出した URL を印のリンク（target_url）にする
[ "$(sed -n 1p "$tmp/gh/posted")" = comment ] && grep -q 'status .*target_url=https://github.com/example/app/pull/7#issuecomment-1$' "$tmp/gh/posted" ||
    die "コメントが印より先でない・印にコメントへのリンクが無い: $(cat "$tmp/gh/posted")"
ok 'needs_human は緑の印（理由を括弧で持つ）。コメントを先に書き、その URL を印のリンクにする（ADR-0056 A3・ADR-0054 A5）'
# ADR-0026 A5: PR のコメントと commit status の説明文は外の人が読む文（内輪の語が無い。頭は andon gate: ）。記録の文は今までどおり
inside='needs_human|tier|delegation|report\.json|issue\.yaml|条件表'
recs=$(jq -r '.decision, .reasons[]' "$rec") && grep -qE "$inside" <<<"$recs" || die '記録の文に内輪の語が無い（下の検査が何も見ていない）'
head -n 1 "$tmp/gh/bodies" | grep -q '^andon gate: \*\*メンテナーの判断が要る変更です\*\*' || die "コメントの見出しが違う: $(cat "$tmp/gh/bodies")"
! grep -iE "$inside" "$tmp/gh/bodies" || die "コメントに内輪の語: $(cat "$tmp/gh/bodies")"
grep -q 'description=andon gate: メンテナーの判断が要る変更です' <<<"$(grep 'status ' "$tmp/gh/posted")" || die "status の説明文が違う: $(cat "$tmp/gh/posted")"
! grep 'status ' "$tmp/gh/posted" | grep -iE "$inside" || die "status の説明文に内輪の語: $(cat "$tmp/gh/posted")"
ok 'needs_human: コメントと commit status の説明文に内輪の語が出ない（頭は andon gate: 。記録の文は変えない。ADR-0026 A5）'
# ADR-0036 A4: 外の読み手には役をメンテナーと書く。セルの中の語「人」「オーナー」はコメントにも status にも出ない
grep -qE '人|オーナー' <<<'andon gate: **人の判断が要る変更です**' || die '役の語の検査が古い見出しに当たらない（下の検査が何も見ていない）'
! grep -E '人|オーナー' "$tmp/gh/bodies" || die "コメントに役の語: $(cat "$tmp/gh/bodies")"
! grep 'status ' "$tmp/gh/posted" | grep -E '人|オーナー' || die "status の説明文に役の語: $(cat "$tmp/gh/posted")"
ok 'needs_human: コメントの見出しは「メンテナーの判断が要る変更です」で、コメントと status に「人」「オーナー」が出ない（ADR-0036 A4）'
# ADR-0068 受け入れ条件 10: オーナー待ち（needs_human）の緑の印も、初めて通す head なら書く前に予約を外す。外さないと、判定の前に入った
# 予約で、オーナーが問いを見ないまま GitHub がマージする
reserve() { jq '.autoMergeRequest = {enabledAt: "2026-12-01T00:00:00Z"}' "$tmp/gh/view.json" > "$tmp/view.new" && mv "$tmp/view.new" "$tmp/gh/view.json"; }
lineof() { { grep -n "$1" "$tmp/gh/posted" || true; } | sed -n '1s/:.*//p'; }   # 当たらなければ空（pipefail で黙って落ちない）
rm -f "$rec" "$tmp/gh/posted"; reserve
got=$(gate "$id"); expect 4 needs_human 'delegation: merge=none < tier B'
dl=$(lineof '^disable$'); sl=$(lineof "status .*statuses/$head .*state=success")
[ -n "$dl" ] && [ -n "$sl" ] && [ "$dl" -lt "$sl" ] && jq -e 'has("autoMergeRequest") | not' "$tmp/gh/view.json" >/dev/null ||
    die "初めて通す head のオーナー待ちの緑の印の前に予約を外していない: $(cat "$tmp/gh/posted")"
ok 'needs_human: 初めて通す head に緑の印を書く前に予約を外す（ADR-0068 受け入れ条件 10）'
# 予約の答えに欄が無ければ、予約が無いと読まずに止まり、緑の印を書かない（予約が残ったまま印を書くと、GitHub がマージする）
rm -f "$rec" "$tmp/gh/posted"; reserve; touch "$tmp/gh/nofield"
got=$(gate "$id")
[ "$got" != 0 ] && [ "$got" != 4 ] && grep -q '緑の印を書く前に PR の予約を外せない: PR の予約（autoMergeRequest）が答えに無い' "$tmp/err" &&
    ! grep -q "status .*statuses/$head .*state=success" "$tmp/gh/posted" 2>/dev/null ||
    die "予約の答えに欄が無いのに止まらない・緑の印を書いた（$got）: $(cat "$tmp/err") $(cat "$tmp/gh/posted" 2>/dev/null)"
rm "$tmp/gh/nofield"; got=$(gate "$id"); expect 4 needs_human 'delegation: merge=none < tier B'
ok 'gate: 予約の答えに欄が無ければ、予約が無いと読まずに止まり、緑の印を書かない（ADR-0068 受け入れ条件 10）'

# 2a. base と作者は checks と同じ GraphQL の既定ブランチ・viewer と比べる（REST の repos/<slug>・user は打たない。打てば偽の gh が 99 で落ちる）
cp "$tmp/gh/view.json" "$tmp/view0.json"
jq '.baseRefName = "develop"' "$tmp/view0.json" > "$tmp/gh/view.json"
got=$(gate "$id" --dry-run); expect 4 needs_human 'base が既定ブランチでない'
jq '.author.login = "someone-else"' "$tmp/view0.json" > "$tmp/gh/view.json"
got=$(gate "$id" --dry-run); expect 4 needs_human '作者がセルの gh アカウントでない'
cp "$tmp/view0.json" "$tmp/gh/view.json"
ok 'base が既定ブランチでない・作者が gh のアカウントでなければ needs_human（どちらも GraphQL で読む）'
# 2a-2. ADR-0056 決めたこと 13（A3）: 必須の check が足りない PR は mergeStateStatus が BLOCKED になる。mergeable が CONFLICTING なら衝突として needs_human
jq '.mergeStateStatus = "BLOCKED" | .mergeable = "CONFLICTING"' "$tmp/view0.json" > "$tmp/gh/view.json"
got=$(gate "$id" --dry-run); expect 4 needs_human 'conflict'
jq -e '.reasons == ["conflict"]' "$tmp/out" >/dev/null || die "衝突の理由が違う: $(jq -c .reasons "$tmp/out")"
jq '.mergeStateStatus = "BLOCKED"' "$tmp/view0.json" > "$tmp/gh/view.json"
got=$(gate "$id" --dry-run); expect 4 needs_human 'delegation'
! jq -e '.reasons | any(. == "conflict")' "$tmp/out" >/dev/null || die 'BLOCKED だけで衝突と読んだ'
cp "$tmp/view0.json" "$tmp/gh/view.json"
ok 'mergeStateStatus が BLOCKED で mergeable が CONFLICTING なら衝突として needs_human（BLOCKED だけでは衝突にしない）'

# 2b. 同時に2本（dispatcher の巡と手の andon issue gate）: 後の run は lock を待ち、待つ間にほかが書いた同じ head の記録を返す（書かない・写さない）
posted=$(wc -l < "$tmp/gh/posted")
exec 9>"$lib/.gate.lock"; flock 9
"$andon" issue gate "$id" >"$tmp/out" 2>"$tmp/err" & bg=$!
sleep 1   # 後の run が lock を待ち始める
jq '.reasons = ["ほかの run の記録"]' "$rec" > "$tmp/rec" && mv "$tmp/rec" "$rec"
flock -u 9; exec 9>&-
got=0; wait "$bg" || got=$?
expect 4 needs_human 'ほかの run の記録'
[ "$(wc -l < "$tmp/gh/posted")" = "$posted" ] && jq -e '.reasons == ["ほかの run の記録"]' "$rec" >/dev/null || die "lock を待つ間に書かれた記録を上書きした・PR に二重に付けた: $(tail -2 "$tmp/gh/posted")"
ok '同時に打たれた gate は lock を待ち、待つ間にほかが書いた同じ head の記録を返す（上書きしない・PR に二重に付けない）'

# 2c. ADR-0054 A5: コメントが書けなくても印は書く（リンクの無い印）。ADR-0056 決めたこと 3: 同じ状態と説明文の印が既にあれば書き直さない
rm -f "$tmp/gh/posted"; touch "$tmp/gh/commentfail"
got=$(gate "$id"); expect 4 needs_human 'delegation'
rm "$tmp/gh/commentfail"
grep -q 'status .*state=success' "$tmp/gh/posted" && ! grep -q 'target_url' "$tmp/gh/posted" && ! grep -q '^comment' "$tmp/gh/posted" && grep -q 'コメントの記録に失敗' "$tmp/err" ||
    die "コメントが落ちたときに印を書かない・リンクを付けた: $(cat "$tmp/gh/posted" 2>/dev/null) $(cat "$tmp/err")"
rm -f "$tmp/gh/posted"
gate_state=SUCCESS gate_desc='andon gate: メンテナーの判断が要る変更です（自動でマージしてよい範囲を超える変更）' gate_link=https://github.com/example/app/pull/7#issuecomment-1 rollup COMPLETED/SUCCESS
got=$(gate "$id"); expect 4 needs_human 'delegation'
grep -q '^comment' "$tmp/gh/posted" && ! grep -q '^status' "$tmp/gh/posted" || die "同じ印が既にあるのに書き直した: $(cat "$tmp/gh/posted")"
rm -f "$tmp/gh/posted"
# 同じ状態と説明文でもリンクが無い印（前のバージョンが書いた印・コメントが書けなかった回の印）は、リンクを付けて書き直す（ADR-0054 決めたこと 6）
gate_state=SUCCESS gate_desc='andon gate: メンテナーの判断が要る変更です（自動でマージしてよい範囲を超える変更）' rollup COMPLETED/SUCCESS
got=$(gate "$id"); expect 4 needs_human 'delegation'
grep -q '^status .*state=success .*-f target_url=https://github.com/example/app/pull/7#issuecomment-' "$tmp/gh/posted" || die "リンクの無い同じ印にリンクを付けて書き直さない: $(cat "$tmp/gh/posted")"
rm -f "$tmp/gh/posted"
gate_state=SUCCESS gate_desc='andon gate: 確かめが通った変更です' rollup COMPLETED/SUCCESS
got=$(gate "$id"); expect 4 needs_human 'delegation'
grep -q '^status .*state=success' "$tmp/gh/posted" || die "説明文の違う緑を書き直さない: $(cat "$tmp/gh/posted")"
rollup COMPLETED/SUCCESS
ok 'コメントが書けなくても印はリンク無しで書く。同じ状態と説明文でリンクのある印は書き直さず、リンクが無いか説明文が違えば書き直す（ADR-0054 A5・決めたこと 6・ADR-0056 決めたこと 3）'

# 3. andon delegation: オーナーが委譲を書く（project.json の delegation。project.json は先にオーナーが書く）
rc=0; as_owner "$andon" delegation grant merge B --evidence x >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'project.json が無い' "$tmp/err" && [ ! -e project.json ] || die 'project.json が無いのに書けた'
ok 'delegate: project.json が無ければ作らない（先にオーナーが書く）'
# 移す前の delegation.json は、owner が commit していても読まない（無委譲）
echo '{"version": 1, "project": "demo", "preset": "work", "grants": [{"id": "d1", "scope": "merge", "value": "B", "by": "owner", "at": "2026-11-05", "evidence": "x"}]}' > delegation.json
as_owner git -C "$tmp/plant" add projects/demo/delegation.json; as_owner git -C "$tmp/plant" commit -qm 'legacy delegation.json'
"$andon" delegation show --json | jq -e '(.trusted | not) and .effective.merge == "none" and (.reason | contains("delegation.json は読まない"))' >/dev/null || die "delegation.json を読んだ: $("$andon" delegation show --json)"
got=$(gate "$id" --dry-run); expect 4 needs_human 'delegation: merge=none < tier B'
as_owner git -C "$tmp/plant" rm -q projects/demo/delegation.json; as_owner git -C "$tmp/plant" commit -qm 'legacy を消す'
ok 'delegate show・gate: 移す前の delegation.json だけのセルは無委譲（読まない）'
echo '{"version": 1, "project": {"title": "Demo", "prefix": "D"}, "repos": ["github.com/example/app"], "references": ["https://example.com/spec"]}' > project.json
as_owner git -C "$tmp/plant" add projects/demo/project.json; as_owner git -C "$tmp/plant" commit -qm 'project.json'
"$andon" delegation show --json | jq -e '(.trusted | not) and (.reason | contains("delegation が無い"))' >/dev/null || die 'delegation の無い project.json を委譲として読んだ'
echo '{"role":"chief-of-staff"}' > "$tmp/labels"
rc=0; HC_TERMINAL_ID=t5 "$andon" delegation grant merge B --evidence x --project demo >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'role=chief-of-staff' "$tmp/err" && ! jq -e 'has("delegation")' project.json >/dev/null || die 'Chief of Staff の端末で書けた'
ok 'delegate: Chief of Staff・担当の端末（role= / issue=）では打てない'
as_owner "$andon" delegation grant merge B --evidence '2026-11-05 の対話' >/dev/null
jq -e '.delegation | .version == 1 and .project == "demo" and .grants[0].id == "d1" and .grants[0].value == "B" and .grants[0].until == null' project.json >/dev/null
jq -e '.project == {title: "Demo", prefix: "D"} and .repos == ["github.com/example/app"] and .references == ["https://example.com/spec"]' project.json >/dev/null || die "オーナーが書いたキーを変えた: $(cat project.json)"
[ ! -e delegation.md ] && [ "$(git -C "$tmp/plant" show --name-only --format= HEAD)" = projects/demo/project.json ] || die 'project.json のほかを書いた'
body=$(git -C "$tmp/plant" log -1 --format=%B)
grep -q 'evidence: 2026-11-05 の対話' <<<"$body"
emit project.json project.json
ok 'delegate grant: project.json の delegation だけを書き、根拠つきで commit する（cwd から slug。ほかのキーはオーナーのまま）'
rc=0; as_owner "$andon" delegation narrow merge C --evidence x >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q '広げない' "$tmp/err" || die 'narrow で広げられた'
rc=0; as_owner "$andon" delegation grant irreversible delete-remote --evidence x >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'delete-remote は委譲できない' "$tmp/err" || die 'delete-remote を委譲できた'
mkdir -p "$tmp/plant/projects/andon"
echo '{"version": 1, "project": {"title": "Andon", "prefix": "A"}, "repos": []}' > "$tmp/plant/projects/andon/project.json"
as_owner git -C "$tmp/plant" add projects/andon/project.json; as_owner git -C "$tmp/plant" commit -qm 'andon の project.json'
ok 'delegate: narrow は広げない・delete-remote は断る'
# ADR-0041 受け入れ条件 1: slug が andon のプロジェクトも、ほかと同じ決まりで委譲を書く（merge C・line-change plant。型は書かなければ work）
as_owner "$andon" delegation grant merge C --evidence x --project andon >/dev/null 2>"$tmp/err" || die "andon プロジェクトに merge C を委譲できない: $(cat "$tmp/err")"
as_owner "$andon" delegation grant line-change plant --evidence x --project andon >/dev/null 2>"$tmp/err" || die "andon プロジェクトに line-change plant を委譲できない: $(cat "$tmp/err")"
"$andon" delegation show --json --project andon | jq -e '.trusted and .preset == "work" and .effective.merge == "C" and .effective["line-change"] == "plant"' >/dev/null ||
    die "andon プロジェクトの委譲の読み方が違う: $("$andon" delegation show --json --project andon)"
ok 'delegate: slug が andon のプロジェクトにも merge C と line-change plant を委譲できる（型を書かなければ work）'
# 作業ツリーの変更（エージェントが repos を足した、など）をオーナーの commit に混ぜない。HEAD が owner の commit でなければ書かない
jq '.repos += ["github.com/example/other"]' project.json > "$tmp/p.json" && cp "$tmp/p.json" project.json
rc=0; as_owner "$andon" delegation grant profile true --evidence x >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'commit していない変更がある' "$tmp/err" || die "未 commit の変更があるのに書けた: $(cat "$tmp/err")"
as_agent git -C "$tmp/plant" commit -qm 'agent が repos を足した' -- projects/demo/project.json
rc=0; as_owner "$andon" delegation grant profile true --evidence x >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'owner でない' "$tmp/err" || die "owner でない HEAD の上に書けた: $(cat "$tmp/err")"
as_owner git -C "$tmp/plant" revert --no-edit HEAD >/dev/null
jq -e '.repos == ["github.com/example/app"] and (.delegation.grants | length) == 1' project.json >/dev/null || die "戻っていない: $(cat project.json)"
ok 'delegate: project.json に未 commit の変更がある・HEAD が owner の commit でなければ書かない（ほかの変更をオーナーの commit に混ぜない）'
"$andon" delegation show --json | jq -e '.trusted and .preset == "work" and .effective.merge == "B" and .effective.deploy == "none"' >/dev/null
ok 'delegate show: HEAD の委譲を読み手と同じに読む'

# 4. 委譲の範囲内で揃えば approve
got=$(gate "$id"); expect 0 approve
jq -e '.delegation == {merge: "B", ok: true} and .checks == [{cmd: "test -f docs/a.md", ok: true}] and .reasons == []' "$rec" >/dev/null
jq -e '.github_checks == {state: "success", names: ["test"]}' "$rec" >/dev/null || die 'approve の記録に通した checks の名前が無い'
grep -q 'state=success' "$tmp/gh/posted"
emit "$rec" gate-record.json
ok 'approve: 予約キー・report.json の pr・findings.json・検査・委譲が揃う（記録に通した checks の名前）'

# 5. --dry-run は書かない
rm -f "$rec" "$tmp/gh/posted"
got=$(gate "$id" --dry-run); expect 0 approve
[ ! -e "$rec" ] && [ ! -e "$tmp/gh/posted" ] || die 'dry-run が書いた'
ok '--dry-run は記録も GitHub への書き込みもしない'

# 5b. GitHub の checks（PR の head の statusCheckRollup。gate 自身の andon/gate は数えない）
rm -f "$rec" "$tmp/gh/posted"
rollup COMPLETED/SUCCESS IN_PROGRESS
got=$(gate "$id"); expect 5 wait 'まだ走っている: test'
jq -e '.github_checks == {state: "pending", names: ["test"]} and .checks == []' "$tmp/out" >/dev/null || die 'wait の出力の形が違う・検査を回した'
emit "$tmp/out" gate-record-wait.json
[ ! -e "$rec" ] && [ ! -e "$tmp/gh/posted" ] || die 'wait なのに記録・GitHub へ書いた'
ok 'GitHub の checks が走っていれば wait（終了コード 5。記録も GitHub への書き込みもしない・検査を回さない）'
rollup COMPLETED/SUCCESS COMPLETED/FAILURE
got=$(gate "$id" --dry-run); expect 1 fix 'GitHub の checks が落ちた: test'
jq -e '.github_checks.state == "failure" and .checks == []' "$tmp/out" >/dev/null || die 'failure の出力の形が違う'
rollup ctx:PENDING
got=$(gate "$id" --dry-run); expect 5 wait 'まだ走っている: ci/x'
rollup COMPLETED/ACTION_REQUIRED
got=$(gate "$id" --dry-run); expect 4 needs_human '決められない'
ok 'GitHub の checks が落ちれば fix・commit status の pending は wait・action_required は needs_human'
# 100 件を超える checks は全ページ読む（後のページだけの failure を見落とさない）
jq -n '[range(150) | {__typename: "CheckRun", name: "job\(.)", status: "COMPLETED", conclusion: (if . == 120 then "FAILURE" else "SUCCESS" end), databaseId: .}]' > "$tmp/gh/rollup.json"
rm -f "$tmp/gh/pages"
got=$(gate "$id" --dry-run); expect 1 fix 'GitHub の checks が落ちた: job120'
grep -qx 'graphql 100' "$tmp/gh/pages" || die '2ページ目を読んでいない'
# 同じ check の再実行は最新（databaseId が大きい）だけを数える。出てくる順に依らない
rerun() { jq -n --arg a "$1" --arg b "$2" '[{__typename: "CheckRun", name: "test", status: "COMPLETED", conclusion: $a, databaseId: 1,
  checkSuite: {app: {slug: "github-actions"}, workflowRun: {workflow: {id: "W_tests"}}}},
  {__typename: "CheckRun", name: "test", status: "COMPLETED", conclusion: $b, databaseId: 2,
  checkSuite: {app: {slug: "github-actions"}, workflowRun: {workflow: {id: "W_tests"}}}}] | if $ARGS.named.rev == "1" then reverse else . end' --arg rev "${3:-0}" > "$tmp/gh/rollup.json"; }
rerun FAILURE SUCCESS;   got=$(gate "$id" --dry-run); expect 0 approve
rerun FAILURE SUCCESS 1; got=$(gate "$id" --dry-run); expect 0 approve
rerun SUCCESS FAILURE;   got=$(gate "$id" --dry-run); expect 1 fix 'GitHub の checks が落ちた: test'
rerun SUCCESS FAILURE 1; got=$(gate "$id" --dry-run); expect 1 fix 'GitHub の checks が落ちた: test'
# 表示名が同じ別ファイルの workflow（id が違う）の同じ名前の check は束ねない
jq -n '[{__typename: "CheckRun", name: "test", status: "COMPLETED", conclusion: "FAILURE", databaseId: 1,
  checkSuite: {app: {slug: "github-actions"}, workflowRun: {workflow: {id: "W_a"}}}},
  {__typename: "CheckRun", name: "test", status: "COMPLETED", conclusion: "SUCCESS", databaseId: 2,
  checkSuite: {app: {slug: "github-actions"}, workflowRun: {workflow: {id: "W_b"}}}}]' > "$tmp/gh/rollup.json"
got=$(gate "$id" --dry-run); expect 1 fix 'GitHub の checks が落ちた: test'
ok 'GitHub の checks は100件を超えても全ページ読み、同じ check の再実行は最新だけを数える（順に依らない。workflow は表示名でなく id で分ける）'
rollup
got=$(gate "$id" --dry-run); expect 5 wait 'まだ1つも無い'
jq -e '.github_checks == {state: "none", names: []}' "$tmp/out" >/dev/null || die 'none の形が違う（andon/gate を数えた）'
log=kanban/log.jsonl; cp "$log" "$tmp/log.bak"
jq -c --arg id "$id" 'if .id == $id and .change.status == "review" then .at = "2020-01-01T00:00:00Z" else . end' "$tmp/log.bak" > "$log"
got=$(gate "$id" --dry-run); expect 4 needs_human '1つも無いまま 30 分'
echo '{"repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"], "github_checks": "optional"}}}' > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" commit -qam 'CI の無い repo'
got=$(gate "$id" --dry-run); expect 0 approve
rollup COMPLETED/FAILURE
got=$(gate "$id" --dry-run); expect 1 fix 'GitHub の checks が落ちた'
cp "$tmp/log.bak" "$log"
echo '{"repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"]}}}' > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" commit -qam 'checks を要るに戻す'
rollup COMPLETED/SUCCESS
got=$(gate "$id" --dry-run); expect 0 approve
ok 'checks が1つも無ければ wait、review から github_checks_wait_minutes を過ぎたら needs_human。optional の repo は無くても通し、在る checks は見る'

# 5c. 古い base: PR の分かれ目より後に既定ブランチで検査の置き場が変わっていれば、CI が通っていても fix（rebase して回し直す）。
# 読むのは compare の1回で、PR の head と既定ブランチを名指す。検査の置き場の外だけが変わったなら通す
echo '{"ahead_by":2,"files":[{"filename":"tests/verify-andon.sh","previous_filename":null},{"filename":"internal/a.go","previous_filename":null}]}' > "$tmp/gh/compare.json"
rm -f "$tmp/gh/calls"
got=$(gate "$id" --dry-run); expect 1 fix 'base が古い'
jq -e '.reasons | length == 1 and (.[0] | contains("tests/verify-andon.sh") and (contains("internal/a.go") | not))' "$tmp/out" >/dev/null || die "古い base の理由が違う: $(jq -c .reasons "$tmp/out")"
grep -qxF "api repos/example/app/compare/$head...main --jq {ahead_by, files: (if .files == null then null else [.files[] | {filename, previous_filename}] end)}" "$tmp/gh/calls" || die "compare を PR の head と既定ブランチで読んでいない: $(cat "$tmp/gh/calls")"
echo '{"ahead_by":1,"files":[{"filename":"internal/a.go","previous_filename":null}]}' > "$tmp/gh/compare.json"
got=$(gate "$id" --dry-run); expect 0 approve
for bad in '{"files":[]}' '{"ahead_by":2,"files":null}'; do
    echo "$bad" > "$tmp/gh/compare.json"
    got=$(gate "$id" --dry-run)
    [ "$got" = 3 ] && grep -q 'compare' "$tmp/err" || { cat "$tmp/out" "$tmp/err" >&2; die "読めない compare（$bad）で rc $got"; }
done
# 逆の向き: PR 自身が検査の置き場を変え、分かれ目より後に既定ブランチが置き場の外だけ進んだ
echo '{"ahead_by":1,"files":[{"filename":"internal/a.go","previous_filename":null}]}' > "$tmp/gh/compare.json"
cp "$tmp/gh/files.json" "$tmp/files0.json"
jq '.[0][0].filename = "tests/x.sh"' "$tmp/files0.json" > "$tmp/gh/files.json"
got=$(gate "$id" --dry-run); expect 1 fix 'PR が検査の置き場を変えた（tests/x.sh）'
cp "$tmp/files0.json" "$tmp/gh/files.json"
# compare は条件表の検査のあとに読む（判定からマージまでの間に既定ブランチが動く窓を狭める）
echo "{\"repos\": {\"github.com/example/app\": {\"merge\": \"squash\", \"check\": [\"test -f docs/a.md && echo check >> $tmp/gh/calls\"]}}}" > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" commit -qam '検査が走った印を残す'
rm -f "$tmp/gh/compare.json" "$tmp/gh/calls"
got=$(gate "$id" --dry-run); expect 0 approve
order=$(grep -nE '^check$|^api repos/example/app/compare/' "$tmp/gh/calls" | cut -d: -f2- | cut -c1-5 | tr '\n' ' ')
[[ "$order" == "check api r " ]] || die "compare を条件表の検査より先に読んだ: $(cat "$tmp/gh/calls")"
echo '{"repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"]}}}' > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" commit -qam '検査を戻す'
got=$(gate "$id" --dry-run); expect 0 approve
ok '古い base（分かれ目より後に既定ブランチで検査の置き場が変わった・PR が置き場を変えたのに既定ブランチが進んだ）は CI が通っていても fix。置き場の外だけなら通し、compare が読めなければ判定しない。compare は条件表の検査のあとに読む'

# 5d. 仕組みが働く repo（ADR-0068 決めたこと 1・4・5。受け入れ条件 1・2）: 既定の branch の ruleset が base の最新と印 andon/gate の両方を
# 求め、マージの方式が rebase でなければ、古い base を差し戻しの理由にしない。記録に base_ahead と reserve_update が残る。
# ruleset は判定のたびに読む。読めない・片方だけ・rebase の repo は今のまま差し戻す。gh の上限のときは判定しない
rules() { # rules <strict> <必須の check…>
    local strict=$1; shift
    printf '%s\n' "$@" | jq -R -s --argjson s "$strict" '[{type: "deletion"}, {type: "required_status_checks",
      parameters: {strict_required_status_checks_policy: $s, required_status_checks: [split("\n")[] | select(. != "") | {context: .}]}}]' > "$tmp/gh/rules.json"
}
echo '{"ahead_by":4,"files":[{"filename":"tests/verify-andon.sh","previous_filename":null}]}' > "$tmp/gh/compare.json"
rules true tests go andon/gate
rm -f "$tmp/gh/calls"
got=$(gate "$id" --dry-run); expect 0 approve
jq -e '.base_ahead == 4 and .reserve_update == true and .reasons == []' "$tmp/out" >/dev/null || die "働く repo の記録に base_ahead・reserve_update が無い: $(jq -c '{base_ahead, reserve_update, reasons}' "$tmp/out")"
grep -qxF 'api repos/example/app/rules/branches/main?per_page=100' "$tmp/gh/calls" || die "ruleset を既定の branch で読んでいない: $(cat "$tmp/gh/calls")"
# 書く判定（--dry-run でない）でも記録に残る。オーナー待ちの判定にもなる（委譲の外）
jq 'del(.delegation)' project.json > "$tmp/p.json" && cp "$tmp/p.json" project.json
as_owner git -C "$tmp/plant" commit -qm '委譲を外す' -- projects/demo/project.json
got=$(gate "$id"); expect 4 needs_human 'merge=none'
jq -e '.base_ahead == 4 and .reserve_update == true and all(.reasons[]; startswith("base が古い") | not)' "$lib/gate/$head.json" >/dev/null || die "書いた記録が違う: $(cat "$lib/gate/$head.json")"
emit "$lib/gate/$head.json" gate-record-reserve.json
as_owner git -C "$tmp/plant" revert --no-edit HEAD >/dev/null
# 同じ事実で、働かない repo は差し戻す（base の最新だけ・印だけ・規則が無い・読めない・rebase）
for r in 'true tests go' 'false tests andon/gate' 'none' 'fail'; do
    rm -f "$tmp/gh/rules.json" "$tmp/gh/rulesfail"
    case $r in none) ;; fail) echo 'HTTP 404: Not Found' > "$tmp/gh/rulesfail" ;; *) rules $r ;; esac
    got=$(gate "$id" --dry-run); expect 1 fix 'base が古い'
    jq -e '.base_ahead == 4 and (has("reserve_update") | not)' "$tmp/out" >/dev/null || die "働かない repo（$r）の記録が違う: $(jq -c '{base_ahead, reserve_update}' "$tmp/out")"
done
rm -f "$tmp/gh/rulesfail"; rules true tests andon/gate
echo '{"repos": {"github.com/example/app": {"merge": "rebase", "check": ["test -f docs/a.md"]}}}' > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" commit -qam 'rebase の repo'
got=$(gate "$id" --dry-run); expect 1 fix 'base が古い'
echo '{"repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"]}}}' > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" commit -qam 'squash に戻す'
got=$(gate "$id" --dry-run); expect 0 approve
# gh の上限のときは働かない repo と読まず、判定しない（担当へ差し戻さない）
echo 'API rate limit exceeded for user ID 1' > "$tmp/gh/rulesfail"
got=$(gate "$id" --dry-run)
[ "$got" = 3 ] && grep -q 'rate limit' "$tmp/err" || { cat "$tmp/out" "$tmp/err" >&2; die "上限で判定した（rc $got）"; }
rm -f "$tmp/gh/rulesfail" "$tmp/gh/rules.json" "$tmp/gh/compare.json"
got=$(gate "$id" --dry-run); expect 0 approve
jq -e '.base_ahead == 0 and (has("reserve_update") | not)' "$tmp/out" >/dev/null || die "進んでいない既定ブランチの base_ahead が 0 でない: $(jq -c '{base_ahead, reserve_update}' "$tmp/out")"
ok '仕組みが働く repo（ruleset が base の最新と印の両方を求め、rebase でない）では古い base で差し戻さず、記録に base_ahead と reserve_update を残す。読めない・片方だけ・rebase は差し戻し、上限では判定しない'

# 5e. 取り込みの形の head（ADR-0068 決めたこと 8。受け入れ条件 6・7・8）: PR の branch に既定の branch を自動で合わせた merge commit は、
# 報告の commit の食い違いを理由にせず、レビューを引き継ぎ、前と同じ判定を決めて記録に carried_from を残す。PR へのコメントは書かない。
# 衝突を手で解いた merge・合わせたあと中身を書き足した merge・ふつうの commit は形に合わず、今までどおり差し戻す。
# 取り込んだ直後で checks がまだ無いときは、review に入ってから上限を過ぎていても、その head を初めて見た時刻から数えて待つ
ob=$(git -C "$tmp/origin" symbolic-ref --short HEAD)   # origin の PR の branch（取り込みの commit を置く）
f=$(git -C "$tmp/origin" diff-tree --no-commit-id --name-only -r "$head" | sed -n 1p)
rep0=$head
# 受け入れ条件 10: 初めて通す head に緑の印を書く前に、予約を外す（外す呼び出しが印を書く呼び出しより前）
rm -f "$lib/gate/$rep0.json" "$tmp/gh/posted"; reserve
got=$(gate "$id"); expect 0 approve   # 報告の commit の判定を書く（引き継ぐ元）
dl=$(lineof '^disable$'); sl=$(lineof "status .*statuses/$rep0 .*state=success")
[ -n "$dl" ] && [ -n "$sl" ] && [ "$dl" -lt "$sl" ] && jq -e 'has("autoMergeRequest") | not' "$tmp/gh/view.json" >/dev/null ||
    die "初めて通す head の緑の印の前に予約を外していない: $(cat "$tmp/gh/posted")"
grep -q '緑の印を書く前に PR https://github.com/example/app/pull/7 の予約を外した' "$tmp/err" || die "予約を外したことを出していない: $(cat "$tmp/err")"
# GitHub の既定の branch: 報告の commit の親から分かれ、別の PR が入って進んだ（PR とは別のファイル）
git -C "$tmp/origin" branch -f main "$rep0^"
git -C "$tmp/origin" worktree add -q "$tmp/omain" main
echo m > "$tmp/omain/other.md"; git -C "$tmp/omain" add -A; as_agent git -C "$tmp/omain" commit -qm 'another PR'
# 担当の worktree の既定の branch は main（実際の clone と同じ。レビューの照合は origin/HEAD から PR の差分を数える）
git -C "$tmp/wt" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
carry_head() { # carry_head <commit>: origin の PR の branch をその commit にし、PR の事実の head を書き換える（files・diff は PR の差分のまま）
    git -C "$tmp/origin" reset -q --hard "$1"
    head=$1; jq --arg h "$1" '.headRefOid = $h' "$tmp/gh/view.json" > "$tmp/view.new" && mv "$tmp/view.new" "$tmp/gh/view.json"
}
as_agent git -C "$tmp/origin" merge -q --no-edit main   # 「Update branch」: 衝突の無い取り込み
carry_head "$(git -C "$tmp/origin" rev-parse HEAD)"; c1=$head
! git -C "$tmp/wt" cat-file -e "$c1^{commit}" 2>/dev/null || die '前提: 取り込みの commit が担当の worktree にある（gate が取ってくることを見ない）'
rm -f "$tmp/gh/posted" "$tmp/gh/bodies"; reserve   # オーナーが通した差分を見て予約した
got=$(gate "$id"); expect 0 approve
jq -e --arg r "$rep0" '.carried_from == $r and .review.state == "current" and all(.reasons[]; contains("report.json") | not)' "$lib/gate/$c1.json" >/dev/null ||
    die "取り込みの形の head で引き継いでいない: $(jq -c '{carried_from, review, reasons}' "$lib/gate/$c1.json")"
! grep -q '^disable$' "$tmp/gh/posted" && jq -e 'has("autoMergeRequest")' "$tmp/gh/view.json" >/dev/null ||
    die "前に通した head の取り込みの判定し直しで予約を外した: $(cat "$tmp/gh/posted")"
# 通したあとに止めた課題（Chief of Staff が止めて外した）では、同じ head の判定し直しでも外す
c1why=$(HC_TERMINAL_ID=t5 kanban add '取り込んだ課題を止めた理由' --profile claude)
HC_TERMINAL_ID=t5 kanban set "$id" "hold=$c1why" >/dev/null; HC_TERMINAL_ID=t5 kanban set "$id" hold= >/dev/null
rm -f "$tmp/gh/posted"
got=$(gate "$id"); expect 0 approve
dl=$(lineof '^disable$'); sl=$(lineof "status .*statuses/$c1 .*state=success")
[ -n "$dl" ] && { [ -z "$sl" ] || [ "$dl" -lt "$sl" ]; } || die "通したあとに止めた課題で予約を外していない: $(cat "$tmp/gh/posted")"
HC_TERMINAL_ID=t5 kanban done "$c1why" --force >/dev/null
git -C "$tmp/wt" cat-file -e "$c1^{commit}" || die 'gate が取り込みの commit を担当の worktree へ取ってきていない'
! grep -q comment "$tmp/gh/posted" || die "引き継いだ判定で PR にコメントを書いた: $(cat "$tmp/gh/posted")"
grep -q "status .*statuses/$c1 .*state=success" "$tmp/gh/posted" || die "取り込みの head に印を書いていない: $(cat "$tmp/gh/posted")"
emit "$lib/gate/$c1.json" gate-record-carried.json
# 判定が前と違えば（委譲が外れてオーナー待ちになった）引き継がない。コメントも書く
jq 'del(.delegation)' project.json > "$tmp/p.json" && cp "$tmp/p.json" project.json
as_owner git -C "$tmp/plant" commit -qm '委譲を外す' -- projects/demo/project.json
rm -f "$tmp/gh/posted"
got=$(gate "$id" --dry-run); expect 4 needs_human 'merge=none'
jq -e 'has("carried_from") | not' "$tmp/out" >/dev/null || die "判定が前と違うのに引き継いだ: $(jq -c .carried_from "$tmp/out")"
as_owner git -C "$tmp/plant" revert --no-edit HEAD >/dev/null
# 受け入れ条件 8: 取り込んだ直後で checks がまだ無い。review に入ってから上限を過ぎていても、初めて見てから上限までは待つ
cp "$tmp/gh/rollup.json" "$tmp/rollup.bak"; rollup
log=kanban/log.jsonl; cp "$log" "$tmp/log.bak"
jq -c --arg id "$id" 'if .id == $id and .change.status == "review" then .at = "2020-01-01T00:00:00Z" else . end' "$tmp/log.bak" > "$log"
as_agent git -C "$tmp/omain" commit -q --allow-empty -m 'main がまた進んだ'
as_agent git -C "$tmp/origin" merge -q --no-edit main
carry_head "$(git -C "$tmp/origin" rev-parse HEAD)"; c2=$head
got=$(gate "$id"); expect 5 wait 'まだ1つも無い'
[ -e "$lib/gate/$c2.seen" ] || die '取り込みの形の head を初めて見た時刻を控えていない'
touch -d '2020-01-01 00:10:00' "$lib/gate/$c2.seen"   # 初めて見てから上限を過ぎた
got=$(gate "$id" --dry-run); expect 4 needs_human '1つも無いまま 30 分'
# 否定の確かめが当たる場合: ふつうの head なら、review に入ってから数えて上限を過ぎている（取り込みの形の head だけが待つ）
carry_head "$rep0"
got=$(gate "$id" --dry-run); expect 4 needs_human '1つも無いまま 30 分'
cp "$tmp/log.bak" "$log"; cp "$tmp/rollup.bak" "$tmp/gh/rollup.json"
# 2 度続けて取り込んだ head も、報告の commit までたどって引き継ぐ
carry_head "$c2"
got=$(gate "$id"); expect 0 approve
jq -e --arg r "$rep0" '.carried_from == $r' "$lib/gate/$c2.json" >/dev/null || die "続けて取り込んだ head で引き継いでいない: $(jq -c .carried_from "$lib/gate/$c2.json")"
# 取ってこられなければ判定しない（終了コード 3。一時の誤りで、取り込んだだけの PR を担当へ差し戻さない）
ourl=$(git -C "$tmp/wt" remote get-url origin)
as_agent git -C "$tmp/omain" commit -q --allow-empty -m 'main が 3 度目に進んだ'
as_agent git -C "$tmp/origin" merge -q --no-edit main
carry_head "$(git -C "$tmp/origin" rev-parse HEAD)"; c3=$head
git -C "$tmp/wt" remote set-url origin "$tmp/no-such-origin"
got=$(gate "$id")
[ "$got" = 3 ] && grep -q '取り込みの形を見る前の fetch に失敗' "$tmp/err" || { cat "$tmp/out" "$tmp/err" >&2; die "fetch に失敗したのに判定した（終了コード $got）"; }
[ ! -e "$lib/gate/$c3.json" ] || die 'fetch に失敗したのに記録を書いた'
git -C "$tmp/wt" remote set-url origin "$ourl"
got=$(gate "$id" --dry-run); expect 0 approve   # 否定の確かめが当たる場合: 取ってこられれば同じ head を判定する
# PR の base が既定の branch でなければ、その base を合わせた head も取り込みと読まない（報告の食い違いで返す）
jq '.baseRefName = "main-old"' "$tmp/gh/view.json" > "$tmp/view.new" && mv "$tmp/view.new" "$tmp/gh/view.json"
git -C "$tmp/origin" branch -f main-old main
got=$(gate "$id" --dry-run)
jq -e 'any(.reasons[]; contains("report.json の commit が PR の head と違う")) and (has("carried_from") | not)' "$tmp/out" >/dev/null ||
    { cat "$tmp/out" "$tmp/err" >&2; die "既定でない base の取り込みを引き継いだ（終了コード $got）"; }
jq '.baseRefName = "main"' "$tmp/gh/view.json" > "$tmp/view.new" && mv "$tmp/view.new" "$tmp/gh/view.json"
got=$(gate "$id" --dry-run); expect 0 approve   # 否定の確かめが当たる場合: base が既定の branch なら同じ head を引き継ぐ
# 受け入れ条件 7: 形に合わない head は、報告の commit の食い違いで差し戻す
# （足した行と消した行が同じでも合わないことは、internal/gate の TestCarryChainRejects が SamePatch と並べて見る）
git -C "$tmp/omain" reset -q --hard "$rep0^"
mkdir -p "$tmp/omain/$(dirname "$f")"; echo m > "$tmp/omain/$f"; git -C "$tmp/omain" add -A; as_agent git -C "$tmp/omain" commit -qm 'main が同じファイルを足した'
carry_head "$rep0"
! git -C "$tmp/origin" merge -q --no-edit main >/dev/null 2>&1 || die '前提: main と衝突しなかった'
{ git -C "$tmp/omain" show "HEAD:$f"; git -C "$tmp/origin" show "$rep0:$f"; } > "$tmp/origin/$f"   # 両方を残して手で解く
git -C "$tmp/origin" add -A; as_agent git -C "$tmp/origin" commit -q --no-edit
carry_head "$(git -C "$tmp/origin" rev-parse HEAD)"
got=$(gate "$id" --dry-run); expect 1 fix 'report.json の commit が PR の head と違う'
jq -e 'has("carried_from") | not' "$tmp/out" >/dev/null || die "衝突を手で解いた merge で引き継いだ: $(jq -c .carried_from "$tmp/out")"
carry_head "$rep0"
git -C "$tmp/omain" reset -q --hard "$rep0^"; echo m > "$tmp/omain/other.md"; git -C "$tmp/omain" add -A; as_agent git -C "$tmp/omain" commit -qm 'another PR'
git -C "$tmp/origin" merge -q --no-commit --no-ff main; echo evil > "$tmp/origin/evil.md"; git -C "$tmp/origin" add -A; as_agent git -C "$tmp/origin" commit -q --no-edit
carry_head "$(git -C "$tmp/origin" rev-parse HEAD)"
got=$(gate "$id" --dry-run); expect 1 fix 'report.json の commit が PR の head と違う'
carry_head "$c1"; carry_head "$(change "$f" y)"
got=$(gate "$id" --dry-run); expect 1 fix 'report.json の commit が PR の head と違う'
# 後始末: PR の branch を報告の commit に戻し、担当の worktree の既定の branch を前の形に戻す
carry_head "$rep0"
git -C "$tmp/wt" symbolic-ref refs/remotes/origin/HEAD "refs/remotes/origin/$ob"
git -C "$tmp/origin" worktree remove --force "$tmp/omain"
got=$(gate "$id" --dry-run); expect 0 approve
ok '取り込みの形の head は、gate が取ってきて形を見て、報告の食い違いを理由にせず、レビューと判定を引き継ぎ（carried_from・コメント無し）、checks の時計を初めて見た時から数える。手で解いた・書き足した merge とふつうの commit は差し戻す（ADR-0068 受け入れ条件 6・7・8）'

# 6. 委譲を最後に変えたのが owner でなければ無委譲
jq '.delegation = {"version": 1, "project": "demo", "preset": "hobby"}' project.json > "$tmp/p.json" && cp "$tmp/p.json" project.json
as_agent git -C "$tmp/plant" commit -qm 'agent が書いた' -- projects/demo/project.json
got=$(gate "$id" --dry-run); expect 4 needs_human 'merge=none'
as_owner git -C "$tmp/plant" revert --no-edit HEAD >/dev/null
ok '委譲の commit の author が owner でなければ無委譲'
as_owner "$andon" delegation revoke d1 --reason 'やめる' >/dev/null
got=$(gate "$id" --dry-run); expect 0 approve
"$andon" delegation show --json | jq -e '.effective.merge == "B" and .grants == []' >/dev/null
jq -e '.delegation.grants[0].revoked.reason == "やめる"' project.json >/dev/null
ok 'delegate revoke: 行を残して取り消す（型 work の merge B に戻る）'

# 7. 検査が落ちれば fix（gate.local.json はセルの repo の HEAD で、owner が commit したものだけ）
set_check() { echo "{\"repos\": {\"github.com/example/app\": {\"merge\": \"squash\", \"check\": [\"$1\"]}}}" > "$tmp/plant/gate.local.json"; }
set_check 'test -f nothing'
got=$(gate "$id" --dry-run); expect 0 approve
as_owner git -C "$tmp/plant" commit -qam 'check を変える'
got=$(gate "$id" --dry-run); expect 1 fix 'check: test -f nothing'
set_check 'true'; as_agent git -C "$tmp/plant" commit -qam 'agent が検査を緩めた'
got=$(gate "$id" --dry-run); expect 4 needs_human '条件表の repos'
grep -q 'gate.local.json を重ねない' "$tmp/err" || die '信じない理由が出ない'
set_check 'test -f docs/a.md'; as_owner git -C "$tmp/plant" commit -qam 'check を戻す'
got=$(gate "$id" --dry-run); expect 0 approve
ok 'gate.local.json は作業ツリーの変更を読まず、owner でない commit は重ねない'
ok '条件表の検査が PR の head で落ちれば fix'

# 8. 予約キーを書いたのが Chief of Staff でなければ needs_human
HC_TERMINAL_ID=t7 kanban set "$id" must_fix=trivial >/dev/null
got=$(gate "$id" --dry-run); expect 4 needs_human 'Chief of Staff'
HC_TERMINAL_ID=t5 kanban set "$id" must_fix=major >/dev/null
ok '予約キーを最後に書いたのが Chief of Staff でなければ needs_human'

# 9. Must fix が残れば fix、同じ head で2度目は needs_human
findings "$head" '[{"severity":"major","file":"docs/a.md","line":1},{"severity":"minor","file":"docs/a.md","line":2}]'
got=$(gate "$id"); expect 1 fix 'Must fix 以上が 1 件'
jq -e '.review.must_fix_open == 1' "$rec" >/dev/null
got=$(gate "$id"); expect 4 needs_human '2度目'
ok 'Must fix が残れば fix、同じ head で2度目は needs_human'

# 9b. preexisting: true の指摘は Must fix に数えない。ただし PR の差分で足した行に当たれば数える（申告で gate を緩めない）
printf 'diff --git a/docs/a.md b/docs/a.md\n--- a/docs/a.md\n+++ b/docs/a.md\n@@ -1,0 +2 @@\n+x\n' > "$tmp/gh/diff"
findings "$head" '[{"severity":"major","file":"docs/a.md","line":1,"preexisting":true},{"severity":"critical","file":"docs/old.md","line":3,"preexisting":true}]'
got=$(gate "$id" --dry-run); expect 0 approve
jq -e '.review.must_fix_open == 0' "$tmp/out" >/dev/null || die 'preexisting を数えた'
findings "$head" '[{"severity":"major","file":"docs/a.md","line":2,"preexisting":true}]'
got=$(gate "$id" --dry-run); expect 1 fix 'Must fix 以上が 1 件'
printf '+++ b/docs/a.md\n+x\n' > "$tmp/gh/diff"
ok 'preexisting: true の Must fix 以上だけなら fix にしない（PR が足した行の指摘は preexisting でも数える）'

# 9c. 2回目以降のレビューは直しの確認だけ: 前の回の findings.json に同じ file の指摘が無い critical でない指摘は数えない
findings "$(git -C "$tmp/origin" rev-parse HEAD~1)" '[{"severity":"major","file":"docs/a.md","line":1}]'
rev1=$rev
rev=$(HC_TERMINAL_ID=t5 kanban add "$id のレビュー（2 回目）" --parent "$id" --profile codex-review)
[ "$rev" != "$rev1" ] || die '2回目のレビュアーの課題が足せない'
mkdir -p "kanban/issues/$rev/library"
findings "$head" '[{"severity":"major","file":"docs/new.md","line":3}]'
HC_TERMINAL_ID=t5 kanban review "$rev" >/dev/null
got=$(gate "$id" --dry-run); expect 0 approve
jq -e --arg r "$rev" '.review.issue == $r and .review.must_fix_open == 0' "$tmp/out" >/dev/null || die "2回目の新しい major を数えた: $(cat "$tmp/out")"
findings "$head" '[{"severity":"critical","file":"docs/new.md","line":3}]'
got=$(gate "$id" --dry-run); expect 1 fix 'Must fix 以上が 1 件'
findings "$head" '[{"severity":"major","file":"docs/a.md","line":9}]'
got=$(gate "$id" --dry-run); expect 1 fix 'Must fix 以上が 1 件'
findings "$head" '[]'
ok '2回目のレビューで新しい major だけなら fix にしない（critical と、前の回と同じ file の指摘は数える）'

# 10. head が進んでレビューが古ければ stale で fix
pr docs/a.md 4 y
rereport
got=$(gate "$id"); expect 1 fix 'review stale'
jq -e --arg c "$(jq -r .commit "kanban/issues/$rev/library/findings.json")" '.review.state == "stale" and .review.commit == $c' "$lib/gate/$head.json" >/dev/null
emit "$lib/gate/$head.json" gate-record-stale.json
ok 'レビューが古い commit を見ていれば stale で fix（記録の形）'

# 11. レベル C の変更は委譲 merge B の外
pr package/gate.json 1
rereport
findings "$head"
got=$(gate "$id" --dry-run); expect 4 needs_human 'delegation: merge=B < tier C'
jq -e '.tier == "C" and (.tier_reasons | any(contains("package/gate.json")))' "$tmp/out" >/dev/null
ok 'レベル C の変更は委譲 merge B の外で needs_human'
# ADR-0078 受け入れ条件 10（ADR-0078 決めたこと 15）: 毎回読む 3 つの文の字数の上限の検査の節と、上限の値のファイルを変える PR もレベル C
for p in tests/package/63-read-every-time-size.sh tests/package/63-read-every-time-limits.txt; do
    pr "$p" 1
    rereport
    findings "$head"
    got=$(gate "$id" --dry-run); expect 4 needs_human 'delegation: merge=B < tier C'
    jq -e --arg p "$p" '.tier == "C" and (.tier_reasons | any(contains($p)))' "$tmp/out" >/dev/null ||
        die "$p の変更がレベル C にならない: $(jq -c '{tier, tier_reasons}' "$tmp/out")"
done
pr package/gate.json 1
rereport
findings "$head"
ok '字数の上限の検査の節と上限の値のファイルを変える PR はレベル C（ADR-0078 受け入れ条件 10）'
# ADR-0041 受け入れ条件 3（ADR-0041 決めたこと 3）: 型 andon で grant の無いプロジェクトでも、レベル C の PR は今までどおり needs_human
cp project.json "$tmp/p0.json"
jq '.delegation = {"version": 1, "project": "demo", "preset": "andon", "grants": []}' "$tmp/p0.json" > project.json
as_owner git -C "$tmp/plant" commit -qm '型 andon・grant なし' -- projects/demo/project.json
"$andon" delegation show --json | jq -e '.trusted and .preset == "andon" and .effective.merge == "B"' >/dev/null || die "型 andon の委譲を読めない: $("$andon" delegation show --json)"
got=$(gate "$id" --dry-run); expect 4 needs_human 'delegation: merge=B < tier C'
jq -e '.tier == "C" and .delegation == {merge: "B", ok: false}' "$tmp/out" >/dev/null || die "型 andon の記録の形が違う: $(cat "$tmp/out")"
as_owner git -C "$tmp/plant" revert --no-edit HEAD >/dev/null
ok '型 andon で grant の無いプロジェクトのレベル C の変更は needs_human（delegation: merge=B < tier C）'

# 11a. ADR-0041 受け入れ条件 6・7（ADR-0041 決めたこと 6・7・9）: 課題を名指しした merge の委譲（andon delegation grant merge C --issues）。
# 別の課題だけを名指ししているあいだ、この課題の同じレベル C の PR は needs_human。この課題を名指しすると approve で、記録に grant の id
oid=$(HC_TERMINAL_ID=t5 kanban add '名指しする別の課題' --profile claude)
rc=0; as_owner "$andon" delegation grant merge C --issues D-9999 --evidence x >/dev/null 2>"$tmp/err" || rc=$?
[ "$rc" = 1 ] && grep -q 'D-9999 が kanban に無い' "$tmp/err" || die "kanban に無い課題を名指しできた: rc=$rc $(cat "$tmp/err")"
as_owner "$andon" delegation grant merge C --issues "$oid" --evidence '2026-11-21 の対話' >/dev/null
o_grant=$(jq -r '.delegation.grants[-1].id' project.json)
jq -e --arg o "$oid" '.delegation.grants[-1] | .scope == "merge" and .value == "C" and .issues == [$o]' project.json >/dev/null ||
    die "名指しの grant の形が違う: $(jq -c '.delegation.grants[-1]' project.json)"
"$andon" delegation show --json | jq -e --arg o "$oid" '.effective.merge == "B" and any(.grants[]; .issues == [$o])' >/dev/null ||
    die "名指しがプロジェクト全体の値に漏れた: $("$andon" delegation show --json)"
got=$(gate "$id" --dry-run); expect 4 needs_human 'delegation: merge=B < tier C'
jq -e '.tier == "C" and .delegation == {merge: "B", ok: false}' "$tmp/out" >/dev/null || die "名指ししていない課題の記録が違う: $(jq -c .delegation "$tmp/out")"
as_owner "$andon" delegation grant merge C --issues "${id%%-*}-$((10#${id##*-}))" --evidence '2026-11-21 の対話' >/dev/null
grant=$(jq -r '.delegation.grants[-1].id' project.json)
shown=$("$andon" delegation show) && grep -q "名指し $grant merge C: $id" <<<"$shown" || die "show に名指しが出ない: $("$andon" delegation show)"
got=$(gate "$id" --dry-run); expect 0 approve
jq -e --arg g "$grant" '.tier == "C" and .delegation == {merge: "C", ok: true, grant: $g}' "$tmp/out" >/dev/null ||
    die "名指しした課題の記録が違う: $(jq -c '{tier, delegation}' "$tmp/out")"
emit "$tmp/out" gate-record-named.json
emit project.json project-named.json
ok '名指しした課題のレベル C の PR は approve（記録に grant の id）、名指ししていない課題の同じ PR は needs_human（ADR-0041 受け入れ条件 6）'
# 受け入れ条件 7: 担当が one_way を申告すれば名指しを読まない。manual があるだけなら名指しが効く
report_with() { # report_with <report.json の --data>: doing に戻して書き直し、review へ
    HC_TERMINAL_ID=t5 kanban set "$id" status=doing >/dev/null
    HC_TERMINAL_ID=t7 "$andon" issue report "$id" --data "$1" <<<'## Report' >/dev/null
    HC_TERMINAL_ID=t7 kanban review "$id" >/dev/null
}
report_with '{"risk": {"one_way": true, "impact": ["本番の表の列を消す"]}}'
got=$(gate "$id" --dry-run); expect 4 needs_human 'delegation: merge=B < tier C'
jq -e '.delegation == {merge: "B", ok: false} and (.tier_reasons | any(. == "担当の申告: one_way"))' "$tmp/out" >/dev/null ||
    die "one_way の申告のある課題で名指しを読んだ: $(jq -c '{tier_reasons, delegation}' "$tmp/out")"
# andon issue report は --data に無いキーを前の report.json から引き継ぐので、risk は one_way false で置き換えて外す
report_with '{"risk": {"one_way": false}, "acceptance": [{"id": "A1", "result": "manual", "evidence": "マージのあとにセルで見る"}]}'
got=$(gate "$id" --dry-run); expect 0 approve
jq -e --arg g "$grant" '.acceptance.manual == 1 and .delegation == {merge: "C", ok: true, grant: $g}' "$tmp/out" >/dev/null ||
    die "manual だけの課題で名指しが効かない: $(jq -c '{acceptance, delegation}' "$tmp/out")"
report_with '{"risk": {"one_way": false}, "acceptance": []}'
as_owner "$andon" delegation revoke "$grant" --reason '片付いた' >/dev/null
as_owner "$andon" delegation revoke "$o_grant" --reason '片付いた' >/dev/null
got=$(gate "$id" --dry-run); expect 4 needs_human 'delegation: merge=B < tier C'
ok '名指しした課題でも one_way の申告があれば needs_human、manual があるだけなら approve。revoke すれば名指しは効かない（ADR-0041 受け入れ条件 7）'

# 11b. screen_paths（ADR-0018 受け入れ条件 3）: 当たる差分の PR に GitHub の添付が無ければ fix。本文かコメントに添付があれば通る
echo '{"screen_paths": ["web/**"], "repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"]}}}' > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" commit -qam 'screen_paths で画面を指す'
pr web/a.css 1
rereport
findings "$head"
got=$(gate "$id" --dry-run); expect 1 fix 'screen_paths: web/a.css に当たるが画面の証拠（添付）が無い'
jq -e '.tier == "B" and .github_checks.state == "success"' "$tmp/out" >/dev/null || die "添付の無い fix の記録の形が違う: $(cat "$tmp/out")"
jq '.body = "![x](./a.png)" | .comments = [{body: "andon gate: **fix**"}]' "$tmp/gh/view.json" > "$tmp/v.json" && cp "$tmp/v.json" "$tmp/gh/view.json"
got=$(gate "$id" --dry-run); expect 1 fix 'screen_paths: web/a.css'
jq '.comments += [{body: "![after](https://github.com/user-attachments/assets/0a1b2c3d-4e5f-6789-abcd-ef0123456789)"}]' "$tmp/gh/view.json" > "$tmp/v.json" && cp "$tmp/v.json" "$tmp/gh/view.json"
got=$(gate "$id" --dry-run); expect 0 approve
jq '.comments = [] | .body = "## Summary\n\n![after](https://github.com/user-attachments/assets/0a1b2c3d-4e5f-6789-abcd-ef0123456789)"' "$tmp/gh/view.json" > "$tmp/v.json" && cp "$tmp/v.json" "$tmp/gh/view.json"
got=$(gate "$id" --dry-run); expect 0 approve
pr docs/b.md 1
rereport
findings "$head"
got=$(gate "$id" --dry-run); expect 0 approve
echo '{"repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"]}}}' > "$tmp/plant/gate.local.json"
as_owner git -C "$tmp/plant" commit -qam 'screen_paths を戻す'
ok 'screen_paths に当たる差分は PR の本文かコメントに GitHub の添付（user-attachments）が無ければ fix、あれば通す。当たらない差分は要らない'

# 11c. 受け入れ条件の行が記録（andon issue record）を指すときだけ中身を見る（ADR-0035 受け入れ条件 3）。
# 記録の commit が PR の head より古くても戻さず、記録の acceptance.stale_runs に出す。指す記録が無ければ fix
HC_TERMINAL_ID=t5 kanban set "$id" status=doing >/dev/null
HC_TERMINAL_ID=t7 "$andon" issue record "$id" -- true >/dev/null   # 記録 1: 今の head で撮る
old=$head
pr docs/b.md 1 z
HC_TERMINAL_ID=t7 "$andon" issue record "$id" -- true >/dev/null   # 記録 2: 進めた head で撮る
report_runs() { # report_runs <受け入れ条件の行の JSON>: doing に戻して書き直し、review へ
    HC_TERMINAL_ID=t5 kanban set "$id" status=doing >/dev/null
    HC_TERMINAL_ID=t7 "$andon" issue report "$id" --data "{\"acceptance\": $1}" <<<'## Report' >/dev/null
    HC_TERMINAL_ID=t7 kanban review "$id" >/dev/null
}
report_runs '[{"id": "A1", "result": "pass", "evidence": "true", "run": 1}, {"id": "A2", "result": "pass", "evidence": "true", "run": 2},
              {"id": "A3", "result": "pass", "evidence": "CI の go"}]'
findings "$head"
got=$(gate "$id"); expect 0 approve
jq -e --arg c "$old" '.acceptance == {pass: 3, fail: 0, manual: 0, stale_runs: [{id: "A1", run: 1, commit: $c}]}' "$lib/gate/$head.json" >/dev/null ||
    die "古い記録が acceptance.stale_runs に出ない: $(jq -c .acceptance "$lib/gate/$head.json")"
emit "$lib/gate/$head.json" gate-record-stale-runs.json
report_runs '[{"id": "A2", "result": "pass", "evidence": "true", "run": 2}, {"id": "A3", "result": "pass", "evidence": "CI の go"}]'
got=$(gate "$id" --dry-run); expect 0 approve
jq -e '.acceptance | has("stale_runs") | not' "$tmp/out" >/dev/null || die '古い記録が無いのに stale_runs を書いた'
report_runs '[{"id": "A4", "result": "pass", "evidence": "true", "run": 9}]'
got=$(gate "$id" --dry-run); expect 1 fix '受け入れ条件 A4 の記録 runs/9.json が無い'
ok '受け入れ条件の行が指す記録が古い commit なら戻さず acceptance.stale_runs に出し、無ければ fix（記録を指さない行は見ない）'

# 12. deliverable: candidates（調べる課題）には gate が無い: 理由1行と終了コード 3、記録も GitHub への書き込みもしない（ADR-0006 受け入れ条件 4）
sid=$(HC_TERMINAL_ID=t5 kanban add 'docs の誤りを調べる' --profile claude)
HC_TERMINAL_ID=t5 kanban set "$sid" deliverable=candidates branch=survey "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
rm -f "$tmp/gh/posted"
got=$(gate "$sid")
[ "$got" = 3 ] && [ ! -s "$tmp/out" ] && [ "$(wc -l < "$tmp/err")" = 1 ] && grep -q 'deliverable: candidates' "$tmp/err" || { cat "$tmp/out" "$tmp/err" >&2; die "candidates に rc $got"; }
[ ! -e "kanban/issues/$sid/library/gate" ] && [ ! -e "$tmp/gh/posted" ] || die 'candidates なのに記録・GitHub に書いた'
# 最後に書いたのが今の Chief of Staff でなくても（起き直して書き直す前）PR を求めない: 照合の理由1行と終了コード 3、記録しない
HC_TERMINAL_ID=t7 kanban set "$sid" deliverable=candidates >/dev/null
got=$(gate "$sid")
[ "$got" = 3 ] && [ ! -s "$tmp/out" ] && [ "$(wc -l < "$tmp/err")" = 1 ] && grep -q '最後に書いたのが Chief of Staff でない' "$tmp/err" && ! grep -q 'report.json' "$tmp/err" ||
    { cat "$tmp/out" "$tmp/err" >&2; die "照合が外れた candidates に rc $got"; }
[ ! -e "kanban/issues/$sid/library/gate" ] && [ ! -e "$tmp/gh/posted" ] || die '照合が外れた candidates なのに記録・GitHub に書いた'
ok 'deliverable: candidates は回さず終了コード 3（記録しない）。最後に書いたのが Chief of Staff でなくても PR を求めない'

# 12b. deliverable: report（報告の課題）で report.json に pr が無ければ、gate は回さず理由1行と終了コード 3、記録も GitHub への書き込みもしない
#      （ADR-0066 決めたこと 8・受け入れ条件 5）。report.json が無くても同じ。照合が外れた report（担当が書いた）は PR の課題として fix を返し、
#      外れた理由を添える。pr のある報告の課題は PR の課題と同じに回す
rid=$(HC_TERMINAL_ID=t5 kanban add '当てたあとの検証' --profile claude)
HC_TERMINAL_ID=t5 kanban set "$rid" deliverable=report status=doing review=on must_fix=major branch=verify "worktree=$tmp/wt" repo=github.com/example/app >/dev/null
rlib=kanban/issues/$rid/library
rm -f "$tmp/gh/posted"
for with_report in false true; do
    if [ "$with_report" = true ]; then mkdir -p "$rlib" && jq -n --arg c "$(git -C "$tmp/wt" rev-parse HEAD)" '{commit: $c}' > "$rlib/report.json"; fi
    got=$(gate "$rid")
    [ "$got" = 3 ] && [ ! -s "$tmp/out" ] && [ "$(wc -l < "$tmp/err")" = 1 ] && grep -q 'deliverable: report の課題で PR が無い' "$tmp/err" ||
        { cat "$tmp/out" "$tmp/err" >&2; die "PR の無い報告の課題（report.json あり: $with_report）に rc $got"; }
    [ ! -e "$rlib/gate" ] && [ ! -e "$tmp/gh/posted" ] || die "PR の無い報告の課題（report.json あり: $with_report）なのに記録・GitHub に書いた"
done
HC_TERMINAL_ID=t7 kanban set "$rid" deliverable=report >/dev/null
got=$(gate "$rid"); expect 1 fix 'report.json に pr が無い'
grep -q 'deliverable: report を書いたのが Chief of Staff でない' "$tmp/out" || { cat "$tmp/out" >&2; die '照合が外れた report の fix に外れた理由が無い'; }
[ ! -e "$rlib/gate" ] || die '照合が外れた report の PR 無しで記録を書いた'
HC_TERMINAL_ID=t5 kanban set "$id" deliverable=report >/dev/null
got=$(gate "$id" --dry-run); expect 1 fix '受け入れ条件 A4 の記録 runs/9.json が無い'
HC_TERMINAL_ID=t5 kanban set "$id" deliverable=pr >/dev/null
ok 'deliverable: report で PR が無ければ回さず終了コード 3（記録しない）。担当が書いた report は PR の課題として fix、pr があれば PR の課題と同じに回す'

# 13. 止めている課題（予約キー hold。ADR-0056 決めたこと 9・10。受け入れ条件 A4）: gate は GitHub を読まずに wait を返し、記録も印も書かない
HC_TERMINAL_ID=t5 kanban set "$id" agent=t7 >/dev/null   # 担当の端末は t7
HC_TERMINAL_ID=t5 kanban set "$id" hold="$sid" >/dev/null
nrec=$(ls "$lib/gate" | wc -l)
rm -f "$tmp/gh/posted" "$tmp/gh/calls"
got=$(gate "$id"); expect 5 wait "理由の課題 $sid"
got=$(gate "$id" --dry-run); expect 5 wait '止めている'
[ ! -e "$tmp/gh/calls" ] && [ ! -e "$tmp/gh/posted" ] && [ "$(ls "$lib/gate" | wc -l)" = "$nrec" ] || die "止めている課題で GitHub を読んだか記録を書いた: $(cat "$tmp/gh/calls" 2>/dev/null)"
cp "$log" "$tmp/log.bak"
jq -c --arg id "$id" 'if .id == $id and .change.status == "review" then .at = "2020-01-01T00:00:00Z" else . end' "$tmp/log.bak" > "$log"
got=$(gate "$id"); expect 5 wait '止めている'
cp "$tmp/log.bak" "$log"
ok '止めている課題の gate は、GitHub を1度も読まずに wait（記録も印も書かない。--dry-run も同じ）。review から github_checks_wait_minutes を過ぎても wait のまま'
HC_TERMINAL_ID=t7 kanban set "$id" hold= >/dev/null
got=$(gate "$id" --dry-run); expect 5 wait "理由の課題 $sid"
[ ! -e "$tmp/gh/calls" ] || die '担当が消した hold で GitHub を読んだ'
HC_TERMINAL_ID=t5 kanban set "$id" hold= >/dev/null
got=$(gate "$id" --dry-run); expect 1 fix 'runs/9.json'
[ -s "$tmp/gh/calls" ] || die 'Chief of Staff が外したのに GitHub を読まない'
ok 'hold を最後に消したのが担当の端末なら止めているものとして wait、Chief of Staff の端末が消したら判定に進む（ADR-0056 決めたこと 10）'

# 14. report.json の PR がこの課題の PR でない（branch の名前が違う・同じ名前の branch を持つ fork の PR）: gate は記録も PR の印も
#     コメントも書かずに理由の fix を返す（ほかの PR に書き込まない）
cp "$tmp/gh/view.json" "$tmp/view.bak"
nrec=$(ls "$lib/gate" | wc -l); rm -f "$tmp/gh/posted"
for c in 'headRefName = "other"|branch（other）' 'isCrossRepository = true|fork から出ている'; do
    jq ".${c%%|*}" "$tmp/view.bak" > "$tmp/gh/view.json"
    got=$(gate "$id"); expect 1 fix "${c#*|}"
    [ ! -e "$tmp/gh/posted" ] && [ "$(ls "$lib/gate" | wc -l)" = "$nrec" ] || die "この課題の PR でない PR に gate が書いた（${c%%|*}）: $(cat "$tmp/gh/posted" 2>/dev/null)"
done
cp "$tmp/view.bak" "$tmp/gh/view.json"
got=$(gate "$id"); [ "$got" != 1 ] || ! grep -q 'この課題の PR でない' "$tmp/out" || die 'この課題の PR を、この課題の PR でないと読んだ'
ok 'この課題の PR でない PR（branch の名前が違う・同じ名前の branch の fork）には、gate は記録も印もコメントも書かずに fix を返す'

# 15. 積んだ課題（ADR-0067 決めたこと 9・受け入れ条件 6）: 前の課題の PR の branch を force push で書き直したあとでも、gate が数える
#     変更したファイルと行数は、分かれ目（stacked_base）から head までの、積んだ課題の自分の commit の分だけになる。
#     偽の gh の PR の files と diff は、書き直しのあとに GitHub が見せる混ざった差分（前の課題の古い変更を含む）にしておく
git -C "$tmp/origin" checkout -q -b prev
fork=$(change Dockerfile 'FROM old')                       # 前の課題の変更（レベル C のパス）
git -C "$tmp/origin" checkout -q -b stk
stk=$(change docs/s.md one); stk=$(change docs/s.md two)   # 積んだ課題の自分の commit（docs だけ。2 行）
git -C "$tmp/origin" checkout -q prev
echo 'FROM new' > "$tmp/origin/Dockerfile"; git -C "$tmp/origin" add -A; as_agent git -C "$tmp/origin" commit -q --amend -m Dockerfile   # force push で書き直した前の課題
[ "$(git -C "$tmp/origin" rev-parse prev)" != "$fork" ] || die '前の課題の branch を書き直せていない'
# PR は前の課題の branch に向いた draft（積んだ課題の PR の出し方。view15 <base> [false] で draft を外す）。前の課題の branch を書き直したので
# base と衝突している。GitHub の数（changedFiles）は分かれ目からの数とも、files の数とも違う
view15() { jq -n --arg h "$stk" --arg b "$1" --argjson d "${2:-true}" '{state:"OPEN",isDraft:$d,headRefName:"stk",headRefOid:$h,baseRefName:$b,
  mergeStateStatus:"DIRTY",mergeable:"CONFLICTING",author:{login:"plant-bot"},changedFiles:3,isCrossRepository:false}' > "$tmp/gh/view.json"; }
view15 prev
jq -n '[[{filename:"Dockerfile",additions:1,deletions:1},{filename:"docs/s.md",additions:2,deletions:0}]]' > "$tmp/gh/files.json"
printf '+++ b/Dockerfile\n-FROM new\n+FROM old\n+++ b/docs/s.md\n+one\n+two\n' > "$tmp/gh/diff"
prv=$(HC_TERMINAL_ID=t5 kanban add '前の課題' --profile claude)
HC_TERMINAL_ID=t5 kanban set "$prv" branch=prev >/dev/null   # 積んだ PR の向き先（前の課題の branch）
kid=$(HC_TERMINAL_ID=t5 kanban add '積んだ課題' --profile claude --after "$prv")
HC_TERMINAL_ID=t5 kanban set "$kid" review=on must_fix=major branch=stk "worktree=$tmp/wt" repo=github.com/example/app stacked_on="$prv" stacked_base="$fork" >/dev/null
HC_TERMINAL_ID=t5 kanban set "$kid" status=doing >/dev/null
git -C "$tmp/wt" fetch -q origin && git -C "$tmp/wt" checkout -q "$stk"
HC_TERMINAL_ID=t7 "$andon" issue report "$kid" --pr https://github.com/example/app/pull/7 <<<'## Report' >/dev/null
# レビュアーの課題（積んだ課題の head を見た。指摘なし）
krev=$(HC_TERMINAL_ID=t5 kanban add "$kid のレビュー" --parent "$kid" --profile codex-review)
mkdir -p "kanban/issues/$krev/library"
jq -n --arg c "$stk" '{commit: $c, findings: []}' > "kanban/issues/$krev/library/findings.json"
HC_TERMINAL_ID=t5 kanban review "$krev" >/dev/null
HC_TERMINAL_ID=t7 kanban review "$kid" >/dev/null
got=$(gate "$kid" --dry-run)
jq -e '.changed_lines == 2 and .tier != "C" and ([.tier_reasons[] | select(contains("Dockerfile"))] | length == 0)' "$tmp/out" >/dev/null ||
    { cat "$tmp/out" "$tmp/err" >&2; die "積んだ課題の差分に前の課題の変更が混ざった（rc $got）"; }
if grep -q 'changedFiles と合わない' "$tmp/out"; then die '積んだ課題のファイルの件数を GitHub の数と比べた'; fi
# 16. 前の PR 待ち（ADR-0067 決めたこと 8・受け入れ条件 4）: 積んだ課題の draft の PR（向き先は前の課題の branch）で、担当へ返す理由が無ければ
#     behind（終了コード 6）。base と衝突していても、base が既定の branch でなくても、draft でも、オーナーへ回さず、rebase も求めない。
#     記録を書き、印は黄、コメントの見出しは「前の変更のマージを待っている変更です」。記録の 1 行目は前の課題の名前
expect 6 behind "前の課題 $prv の PR がまだ main に入っていない"
jq -e --arg p "$prv" '.reasons[0] == "前の課題 \($p) の PR がまだ main に入っていない" and ([.reasons[] | select(contains("conflict") or contains("base が既定ブランチでない"))] | length == 0)' "$tmp/out" >/dev/null ||
    { cat "$tmp/out" >&2; die '前の PR 待ちの記録の 1 行目が前の課題でない・衝突か base を理由にした'; }
rm -f "$tmp/gh/posted" "$tmp/gh/bodies"
got=$(gate "$kid"); expect 6 behind
klib=kanban/issues/$kid/library
jq -e '.decision == "behind"' "$klib/gate/$stk.json" >/dev/null || die '前の PR 待ちの記録を書いていない'
emit "$klib/gate/$stk.json" gate-record-behind.json
grep -q 'status .*context=andon/gate .*state=pending .*description=andon gate: 前の PR のマージを待っている' "$tmp/gh/posted" ||
    die "前の PR 待ちの印が黄でない: $(cat "$tmp/gh/posted")"
! grep -q 'status .*state=success' "$tmp/gh/posted" || die "積んだままの head に緑の印を書いた: $(cat "$tmp/gh/posted")"
grep -q '^andon gate: \*\*前の変更のマージを待っている変更です\*\*' "$tmp/gh/bodies" || die "前の PR 待ちのコメントの見出しが違う: $(sed -n 1,3p "$tmp/gh/bodies")"
! grep -q "$prv" "$tmp/gh/bodies" || die 'コメントに前の課題の番号（kanban の id）を出した'
# 担当へ返す（受け入れ条件 5）: draft でない積んだ PR と、向き先が前の課題の branch でも既定の branch でもない積んだ PR
view15 prev false
got=$(gate "$kid" --dry-run); expect 1 fix '積んだ PR が draft でない'
view15 other
got=$(gate "$kid" --dry-run); expect 1 fix "積んだ PR の向き先が、前の課題 $prv の branch でも既定ブランチでもない"
# 前の課題の branch が読めなければ、向き先が違うと取り違えて担当へ返さず、判定できないとして誤り（3）にする（dispatcher が前の PR 待ちに置く）
view15 prev
HC_TERMINAL_ID=t5 kanban set "$prv" branch= >/dev/null
got=$(gate "$kid" --dry-run)
[ "$got" = 3 ] && grep -q "前の課題 $prv の branch" "$tmp/err" || { cat "$tmp/out" "$tmp/err" >&2; die "前の課題の branch が読めないのに判定した（rc $got）"; }
HC_TERMINAL_ID=t5 kanban set "$prv" branch=prev >/dev/null
ok '積んだ課題の draft の PR は、衝突や base があっても前の PR 待ち（behind・印は黄・コメントの見出し）。draft でない・向き先が違えば担当へ返す'
# 否定の確かめが当たる場合があることを同じ所で見る: PR が既定の branch に向いていると、マージで前の課題の変更ごと入るので、
# 分かれ目から数えず、GitHub の PR の差分（前の課題の Dockerfile を含む）で数え、件数も照らす。合わない件数は、オーナーへ回す理由として
# 前の PR 待ちの記録に写す
view15 main
got=$(gate "$kid" --dry-run); expect 6 behind 'changedFiles と合わない'
jq -e '.tier == "C" and .changed_lines == 4' "$tmp/out" >/dev/null || { cat "$tmp/out" "$tmp/err" >&2; die "既定の branch に向いた積んだ PR を分かれ目から数えた（rc $got）"; }
view15 prev
# レビューが要るかの判定（review: off の課題の andon issue review-request）も gate と同じ差分で決める: 前の課題の branch に向いた PR は
# 分かれ目からの docs だけでレベル A なので頼めず、既定の branch に向いた PR は前の課題の Dockerfile ごと数えてレベル C なので頼める
HC_TERMINAL_ID=t5 kanban set "$kid" status=doing review=off >/dev/null
jq -n --arg c "$fork" '{commit: $c, findings: []}' > "kanban/issues/$krev/library/findings.json"   # 上のレビューは古い commit を見たことにする（頼み直せる）
rr=0; (cd "$tmp/wt" && HC_TERMINAL_ID=t7 "$andon" issue review-request "$kid" </dev/null) >"$tmp/rr.out" 2>&1 || rr=$?
[ "$rr" = 1 ] && grep -q 'gate はレビューを求めないので頼めない' "$tmp/rr.out" || { cat "$tmp/rr.out" >&2; die "前の課題の branch に向いた積んだ PR で、分かれ目からの docs だけの差分なのに review-request が頼めた（rc $rr）"; }
view15 main
(cd "$tmp/wt" && HC_TERMINAL_ID=t7 "$andon" issue review-request "$kid" </dev/null) >"$tmp/rr.out" 2>&1 || { cat "$tmp/rr.out" >&2; die '既定の branch に向いた積んだ PR で、前の課題の Dockerfile ごと数えずに review-request が断った'; }
grep -q 'レベル C' "kanban/issues/$kid/report.md" || die "既定の branch に向いた積んだ PR のレビュー依頼の行にレベル C が無い: $(sed -n 1,3p "kanban/issues/$kid/report.md")"
view15 prev
HC_TERMINAL_ID=t5 kanban set "$kid" review=on >/dev/null
HC_TERMINAL_ID=t7 kanban review "$kid" >/dev/null
# 担当の端末が書き直した分かれ目は信じず、GitHub の混ざった差分で数え、積んだ課題としても扱わない（受け入れ条件 5）: 前の課題の
# branch に向いた draft でない PR は、今までどおり base と衝突をオーナーへ回す（上の衝突と base を理由にしない確かめが、当たる場合）
HC_TERMINAL_ID=t7 kanban set "$kid" stacked_base="$fork" >/dev/null
view15 prev false
got=$(gate "$kid" --dry-run); expect 4 needs_human 'base が既定ブランチでない'
jq -e '.tier == "C" and .changed_lines == 4 and any(.reasons[]; . == "conflict")' "$tmp/out" >/dev/null || { cat "$tmp/out" "$tmp/err" >&2; die "担当の端末が書いた分かれ目を信じた（rc $got）"; }
ok '積んだ課題の gate は、前の課題の branch を書き直したあとも、分かれ目から数えた自分の変更だけでレベルと行数を決め、件数を GitHub の数と照らさない（PR が前の課題の branch に向いていなければ、担当の端末が書いた分かれ目なら、PR の差分で数える）'

echo "all passed ($pass)"
