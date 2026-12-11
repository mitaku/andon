#!/usr/bin/env bash
# dispatcher のマージ（features/merge.md）。本物の andon dispatcher run --once を、偽のセルの repo（オーナーが条件表と委譲を commit）の
# プロジェクトで回し、merge: auto の approve を dispatcher がマージしたあと、PR の読み直し（gh pr view）が一時に落ちたときの道を通す。
# 偽の gh は gate とマージと読み直しの呼び出しを知る（事実は $tmp/dg/ のファイル）:
#   PR の事実 view.json・checks（graphql）・ファイル files.json・差分 diff。印の書き込みは marks に、マージは merges に足して merged を置く。
#   pr view は --json の欄と -q の式を並びに依らずに読み、求めた欄だけを切って返す（読みに欄を足しても偽の gh を直さない。元に無い欄は null）。
#   読みの種類は欄の並びでなく目印の欄で決め、reads に1行ずつ足す。PR 7 は目印の欄を持つかで決める（mergeCommit と statusCheckRollup は
#   settle、mergeCommit と mergedAt は結果の記録、ほかの mergeCommit は読み直し、commits は手直し、ほかは view.json）。2つの読み直しは欄では
#   見分けられない（マージのあとの読みに headRefOid を足すと、失敗のあとの読みと同じ引数になる）ので、直前の gh pr merge が通ったか
#   （lastmerge）で分ける（remerge: 通ったあとの読み直し。reread: 失敗したあとの読み直し）。URL の読みは、-q の無い mergeCommit の読み
#   （impact）と、-q で headRefOid か headRefName を読むものだけを知る（ほかは 99）。どの読みも、ほかの読みの目印でない欄を足しても
#   種類は変わらない。view.json を読めなければ落ちる。
#   viewfail（数）があれば、マージのあとの読み直し（remerge）がその回数だけ 502 で落ちる。
#   rereadfail（数）があれば、gh pr merge の失敗のあとの読み直し（reread）が同じに落ちる。
#   race があれば、gh pr merge はオーナーが直前にマージしていた形で失敗する（merged を置いてから 1 で終わる）。
#   limit があれば、次の gate の読み（view）が1回だけ、2 行目で secondary の上限を言って落ちる（limit を消してから 1 で終わる）。
#   polllimit があれば、gate が判定したあとの head の読み直し（--json state,headRefOid）が1回だけ、同じに落ちる。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

d=$tmp/dg; mkdir -p "$d"
cat >"$tmp/bin/gh" <<EOF
#!/bin/sh
echo "gh \$*" >>"$tmp/gh.calls"
st() { if [ -f $d/merged ]; then echo MERGED; else echo OPEN; fi; }
flaky() { n=\$(cat "$d/\$1" 2>/dev/null) && [ "\$n" -gt 0 ] || return 0; echo \$((n - 1)) >"$d/\$1"; echo "HTTP 502: Bad Gateway" >&2; exit 1; }
if [ "\$1 \$2" = "pr view" ]; then
  set -e
  f= q= p=
  for a; do case \$p in --json) f=\$a ;; -q|--jq) q=\$a ;; esac; p=\$a; done
  sig=; for m in mergeCommit headRefOid statusCheckRollup mergedAt commits isDraft baseRefName headRefName autoMergeRequest; do case ",\$f," in *,\$m,*) sig=\$sig,\$m ;; esac; done
  case "\$3 \$4 \$5:\${sig#,}" in
    "7 --repo example/sample-site:"*mergeCommit*statusCheckRollup*) k=settle ;;
    "7 --repo example/sample-site:"*mergeCommit*mergedAt*) k=outcome ;;
    "7 --repo example/sample-site:"*mergeCommit*) if [ "\$(cat $d/lastmerge 2>/dev/null)" = ok ]; then k=remerge; else k=reread; fi ;;   # 直前の gh pr merge が通ったか
    "7 --repo example/sample-site:"*commits*) k=corrections ;;
    "7 --repo example/sample-site:"*) k=view ;;   # gate の読み・予約（autoMergeRequest）の読み・-q で1つの欄の読み・ほかの読み
    "https://github.com/example/sample-site/pull/7 --json "*mergeCommit*) if [ -z "\$q" ]; then k=impact; else k=; fi ;;   # andon issue impact
    "https://github.com/example/sample-site/pull/7 --json "*headRefOid*|"https://github.com/example/sample-site/pull/7 --json "*headRefName*) if [ -n "\$q" ]; then k=view; else k=; fi ;;
    *) k= ;;
  esac
  [ -n "\$k" ] || { echo "偽の gh: 知らない呼び出し \$*" >&2; exit 99; }
  echo "\$k" >>$d/reads
  if [ "\$k" = view ] && [ "\${sig#,}" = headRefOid ] && [ -z "\$q" ] && [ -f $d/polllimit ]; then   # 判定のあとの head の読み直し（state,headRefOid）
    rm $d/polllimit; printf '%s\n' 'HTTP 403' 'gh: You have exceeded a secondary rate limit.' >&2; exit 1; fi
  if [ "\$k" = view ] && [ -f $d/limit ]; then rm $d/limit; printf '%s\n' 'HTTP 403' 'gh: You have exceeded a secondary rate limit.' >&2; exit 1; fi
  [ "\$k" != remerge ] || flaky viewfail
  [ "\$k" != reread ] || flaky rereadfail
  case \$k in   # 答えの元。gh は予約が無いときも null で答える。impact（andon issue impact）はマージの commit を見ない
    view) v=\$(jq '. + {autoMergeRequest: (.autoMergeRequest // null)}' $d/view.json) ;;
    *) v=\$(jq --arg s "\$(st)" --arg m "\$(tail -1 $d/marks 2>/dev/null)" --arg k "\$k" '. + {state: \$s, autoMergeRequest: (.autoMergeRequest // null),
         mergeCommit: (if \$s == "MERGED" and \$k != "impact" then {oid: .headRefOid} else null end), mergedAt: (if \$s == "MERGED" then "2026-01-01T00:00:00Z" else null end),
         statusCheckRollup: (if \$m == "" then [] else [{__typename: "StatusContext", context: "andon/gate", state: (\$m | ascii_upcase)}] end),
         commits: [{oid: .headRefOid, messageHeadline: "x"}], comments: [], reviews: []}' $d/view.json) ;;
  esac
  o=\$(printf '%s\n' "\$v" | jq -c --arg f "\$f" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])')   # 壊れた元なら落ちる
  if [ -n "\$q" ]; then printf '%s\n' "\$o" | jq -r "\$q"; else printf '%s\n' "\$o"; fi
  exit
fi
case "\$*" in
  "repo view example/sample-site --json defaultBranchRef -q .defaultBranchRef.name") echo main ;;   # settle がマージされた PR の base と比べる
  "api graphql "*) jq '{data: {viewer: {login: "verify-bot"}, repository: {defaultBranchRef: {name: "main"}, pullRequest: {headRefOid: .headRefOid,
      commits: {nodes: [{commit: {oid: .headRefOid, statusCheckRollup: {contexts: {pageInfo: {hasNextPage: false, endCursor: "1"},
        nodes: [{__typename: "CheckRun", name: "test", status: "COMPLETED", conclusion: "SUCCESS"}]}}}}]}}}}}' $d/view.json ;;
  "api --paginate --slurp repos/example/sample-site/pulls/7/files") cat $d/files.json ;;
  "pr diff 7 --repo example/sample-site") cat $d/diff ;;
  "api repos/example/sample-site/compare/"*) echo '{"ahead_by":0,"files":[]}' ;;
  "api -X POST repos/example/sample-site/statuses/"*) printf '%s\n' "\$@" | sed -n 's/^state=//p' >>$d/marks ;;
  "pr comment 7 --repo example/sample-site --body "*) echo "https://github.com/example/sample-site/pull/7#issuecomment-1" ;;
  "pr merge 7 --repo example/sample-site "*) echo "\$*" >>$d/merges; touch $d/merged
    if [ -f $d/race ]; then rm $d/race; echo fail >$d/lastmerge; echo "Pull request example/sample-site#7 was already merged" >&2; exit 1; fi
    echo ok >$d/lastmerge ;;   # 通ったかを lastmerge に（pr view が2つの読み直しを分ける）
  *) echo "偽の gh: 知らない呼び出し \$*" >&2; exit 99 ;;
esac
EOF
chmod +x "$tmp/bin/gh"

# 偽のセルの repo: オーナーが条件表（squash）と委譲（preset work）を commit する。プロジェクト mg の kanban の Chief of Staff は tc
ws=${ANDON_WORKSPACE:?}
git init -q "$ws" && printf 'owner = "owner@example.com"\n' >"$ws/andon.toml"
echo '{"repos": {"github.com/example/sample-site": {"merge": "squash"}}}' >"$ws/gate.local.json"
mkdir -p "$ws/projects/mg"
echo '{"version": 1, "project": {"title": "Merge", "prefix": "M"}, "repos": ["github.com/example/sample-site"], "delegation": {"version": 1, "project": "mg", "preset": "work"}}' >"$ws/projects/mg/project.json"
git -C "$ws" add -A && GIT_AUTHOR_EMAIL=owner@example.com GIT_COMMITTER_EMAIL=owner@example.com git -C "$ws" commit -qm plant
cd "$ws/projects/mg" && KANBAN_ROOT=$PWD "$kanban" init --prefix M --repo github.com/example/sample-site >/dev/null && export KANBAN_ROOT=$PWD
HC_TERMINAL_ID=tc "$kanban" config set chief_of_staff=tc >/dev/null
# dispatcher は Chief of Staff の端末の形（address・state）を読む。読めなければその kanban を回さない
echo '{"address":"tc","state":"live","status":{"state":"working"},"labels":{"role":"chief-of-staff","project":"mg"}}' >"$tmp/hc/tc.json"
dlog=$tmp/dispatcher.log
dispatch() { : >"$tmp/gh.calls"; : >"$d/reads"; : >"$dlog"; "$andon" dispatcher run --once --project mg >/dev/null 2>"$dlog"; }
# reads <json の欄>: この巡で偽の gh に打った gh pr view 7 の読みの数。読みは、この道を書いたときの欄（state,mergeCommit は remerge、
# state,mergeCommit,headRefOid は reread）で名指し、偽の gh が reads に足した種類で数える（読みに欄を足しても数がずれない）
reads() {
  local k
  case $1 in
    state,mergeCommit) k=remerge ;;
    state,mergeCommit,headRefOid) k=reread ;;
    *) echo "reads: 知らない読み $1" >&2; return 1 ;;
  esac
  grep -cx "$k" "$d/reads" || true
}
gate_merged() { jq -r '.merged // false' "$KANBAN_ROOT"/kanban/issues/"$1"/library/gate/*.json 2>/dev/null; }
# asked <id>: 課題に出た問いの文（library/questions/<n>.json の question）を1行1つ。あとで閉じられた問いも出る。
# マージできなかった問いは文に $cannot を含む。切り離した場所では finish が片付けに失敗した問い（「マージしたが片付けに失敗した」）も出るが、
# それはこの道の外（worktree が本物の clone の worktree でない）なので数えない。同じ巡の settle がオーナーのマージとして問いを閉じることもある
cannot='dispatcher がマージできなかった'
asked() { cat "$KANBAN_ROOT"/kanban/issues/"$1"/library/questions/*.json 2>/dev/null | jq -r '.question'; }
show() { # show <名前> <id>: 巡の出力と、偽の gh への読み直しと、課題の今を証拠に出す
  echo "-- $1: $2 で andon dispatcher run --once（終了コード $drc）"
  sed 's/^/  | /' "$dlog"; grep -F 'gh pr ' "$tmp/gh.calls" | sed 's/^/  gh.calls: /'
  echo "  status: $("$kanban" show "$2" --json | jq -r .issue.status)・gate の記録の merged: $(gate_merged "$2")"
  asked "$2" | sed 's/^/  問い: /'
}
# mkpr <タイトル>: Chief of Staff が merge: auto の課題を切り、担当 tw が受け持って文書1行の PR 7 を出し、報告して ready する（review: off・レベル A）。
# 標準出力は課題の id だけ。どこかで落ちたら 1 を返す（呼び手が fail を数える）
mkpr() {
  local i wt
  i=$(HC_TERMINAL_ID=tc "$kanban" add "$run の $1" --profile claude --repo github.com/example/sample-site) && [ -n "$i" ] || return 1
  wt=$tmp/wt-$i
  git init -q -b "verify/$i" "$wt" && mkdir -p "$wt/docs" && echo "$i" >"$wt/docs/verify.md" && git -C "$wt" add -A && git -C "$wt" commit -qm "$i" || return 1
  HC_TERMINAL_ID=tc "$kanban" set "$i" review=off must_fix=major merge=auto "worktree=$wt" "branch=verify/$i" >/dev/null || return 1
  (cd "$wt" && HC_TERMINAL_ID=tw "$kanban" start "$i" >/dev/null) || return 1
  jq -n --arg h "$(git -C "$wt" rev-parse HEAD)" --arg b "verify/$i" '{state: "OPEN", isDraft: false, headRefName: $b, headRefOid: $h, baseRefName: "main",
    mergeStateStatus: "CLEAN", author: {login: "verify-bot"}, changedFiles: 1, isCrossRepository: false}' >"$d/view.json"
  echo '[[{"filename":"docs/verify.md","additions":1,"deletions":0}]]' >"$d/files.json"
  printf '%s\n' 'diff --git a/docs/verify.md b/docs/verify.md' '--- /dev/null' '+++ b/docs/verify.md' '@@ -0,0 +1 @@' "+$i" >"$d/diff"
  rm -f "$d/merged" "$d/merges" "$d/marks" "$d/viewfail" "$d/rereadfail" "$d/race" "$d/limit" "$d/polllimit"
  (cd "$wt" && HC_TERMINAL_ID=tw "$andon" issue report "$i" --pr https://github.com/example/sample-site/pull/7 <<<"## Report" >/dev/null \
    && HC_TERMINAL_ID=tw "$andon" issue submit "$i" >/dev/null) >&2 || return 1
  echo "$i"
}

# mg-reread: gh pr merge は通り、そのあとの読み直しが1回だけ落ちる。問いにせず読み直して MERGED を確かめ、dispatcher のマージとして記録する
a=$(mkpr "読み直しが1回落ちる PR") || fail "前提: mg-reread の課題を ready まで進められない"
echo 1 >"$d/viewfail"
dispatch; drc=$?
show mg-reread "$a"
[ "$drc" = 0 ] && [ -s "$d/merges" ] && [ "$(cat "$d/viewfail")" = 0 ] && [ "$(reads state,mergeCommit)" = 2 ] \
  && grep -qF "$a の PR https://github.com/example/sample-site/pull/7 をマージした" "$dlog" && ! grep -qF "$a をマージしない" "$dlog" \
  && [ "$(gate_merged "$a")" = true ] && ! asked "$a" | grep -qF "$cannot" \
  && ok "mg-reread: マージのあとの読み直しが1回落ちても問いにせず、2回目で MERGED を確かめて gate の記録に merged を書いた" \
  || fail "mg-reread: 読み直しが1回落ちただけで問いにしたか、読み直していないか、マージを記録していない"

# mg-reread-exhausted: 読み直しが3回とも落ちる。MERGED を確かめられないので片付けず、gate の記録に merged を書かず、問いにする
b=$(mkpr "読み直しが3回落ちる PR") || fail "前提: mg-reread-exhausted の課題を ready まで進められない"
echo 3 >"$d/viewfail"
dispatch; drc=$?
show mg-reread-exhausted "$b"
[ "$drc" = 0 ] && [ -s "$d/merges" ] && [ "$(reads state,mergeCommit)" = 3 ] && grep -qF "$b をマージしない" "$dlog" \
  && [ "$(gate_merged "$b")" != true ] && ! grep -qF "$b の PR https://github.com/example/sample-site/pull/7 をマージした" "$dlog" \
  && [ "$(asked "$b" | grep -cF "$cannot")" = 1 ] \
  && ok "mg-reread-exhausted: 読み直しが3回とも落ちたら、MERGED を確かめずに片付けず、gate の記録に merged を書かず、問いを1つ出した" \
  || fail "mg-reread-exhausted: 3回読み直していないか、確かめずに片付けたか、問いを出していない"

# mg-reread-race: オーナーが直前に同じ head でマージしていて gh pr merge が失敗し、そのあとの読み直しが1回だけ落ちる。
# 問いにせず読み直して MERGED と同じ head を確かめ、オーナーのマージの道（settle）へ渡す
c=$(mkpr "オーナーが先にマージして読み直しが1回落ちる PR") || fail "前提: mg-reread-race の課題を ready まで進められない"
touch "$d/race"; echo 1 >"$d/rereadfail"
dispatch; drc=$?
show mg-reread-race "$c"
[ "$drc" = 0 ] && [ -s "$d/merges" ] && [ ! -e "$d/race" ] && [ "$(cat "$d/rereadfail")" = 0 ] && [ "$(reads state,mergeCommit,headRefOid)" = 2 ] \
  && grep -qF "$c の PR https://github.com/example/sample-site/pull/7 は gh pr merge の前に同じ head でマージされていた" "$dlog" \
  && ! grep -qF "$c をマージしない" "$dlog" && [ "$(gate_merged "$c")" != true ] && ! asked "$c" | grep -qF "$cannot" \
  && ok "mg-reread-race: gh pr merge の失敗のあとの読み直しが1回落ちても問いにせず、2回目で MERGED と同じ head を確かめてオーナーのマージの道へ渡した" \
  || fail "mg-reread-race: 読み直しが1回落ちただけで問いにしたか、読み直していないか、オーナーのマージの道へ渡していない"

# repo の無い課題の worktree は、担当が旗を付けずに打った kanban start が書いたセルの repo の根で、課題の worktree でない。
# dispatcher の巡は、その根を見積もりの兆しにも結果の記録のセッションにも使わない。repo のある課題は worktree を使う（比べの前提）。
# 根と worktree は、見込み（小 30 分）より古い commit だけを持つ repo にする（読めば兆し no-commit が出る）。Codex の rollout の cwd もそこに置く
nrwt=$tmp/cell-root nywt=$tmp/wt-norepo-pair
for w in "$nrwt" "$nywt"; do git init -q "$w" && GIT_COMMITTER_DATE=2020-01-01T00:00:00Z git -C "$w" commit -q --allow-empty -m old; done
mkdir -p "$HOME/.codex/sessions/2026/12/01"
for w in "$nrwt" "$nywt"; do printf '%s\n' "{\"type\":\"session_meta\",\"payload\":{\"id\":\"s-${w##*/}\",\"cwd\":\"$w\"}}" >"$HOME/.codex/sessions/2026/12/01/rollout-${w##*/}.jsonl"; done
echo '{"address":"tw","state":"live","status":{"state":"working"},"labels":{"project":"mg"}}' >"$tmp/hc/tw.json"
past=$(date -u -d '-3 hour' +%FT%TZ)
nradd() { # nradd <タイトル> <profile> <worktree> [<repo>]: 3 時間前に担当 tw が kanban start した課題を足し、worktree と branch を書く（repo があれば repo も）
  local i
  i=$(DECK_NOW=$past HC_TERMINAL_ID=tc "$kanban" add "$1" --profile "$2") || return 1
  DECK_NOW=$past HC_TERMINAL_ID=tc "$kanban" set "$i" estimate=small agent=tw >/dev/null && DECK_NOW=$past HC_TERMINAL_ID=tw "$kanban" start "$i" >/dev/null \
    && HC_TERMINAL_ID=tc "$kanban" set "$i" "worktree=$3" branch=main ${4:+"repo=$4"} >/dev/null && echo "$i"
}
en=$(nradd "repo の無い課題（見積もり）" claude "$nrwt") ey=$(nradd "repo のある課題（見積もり）" claude "$nywt" github.com/example/sample-site)
on=$(nradd "repo の無い Codex の課題（結果の記録）" codex "$nrwt") oy=$(nradd "repo のある Codex の課題（結果の記録）" codex "$nywt" github.com/example/sample-site)
for i in $on $oy; do
  mkdir -p "$KANBAN_ROOT/kanban/issues/$i/library"
  echo '{"role":"worker","session":null,"harness":{"name":"codex"},"repo":null}' >"$KANBAN_ROOT/kanban/issues/$i/library/launches.jsonl"
  HC_TERMINAL_ID=tc "$kanban" done "$i" >/dev/null
done
dispatch; drc=$?
dispatch || drc=$?
st=$HOME/.local/state/andon/dispatcher/mg.json
sign() { jq -c --arg i "$1" '[.pending[]? | select(.kind == "estimate" and .issue == $i) | .detail.sign] | last' "$st" 2>/dev/null; }
told() { jq -e --arg i "$1" 'any(.pending[]?; .kind == "estimate" and .issue == $i)' "$st" >/dev/null 2>&1; } # 見積もりの通知が積まれた
sess() { jq -c '[.sessions[]?.session]' "$KANBAN_ROOT/kanban/issues/$1/library/outcome.json" 2>/dev/null; }
echo "-- mg-norepo-estimate・mg-norepo-outcome: andon dispatcher run --once を2回（終了コード $drc）"
echo "  | 見積もりの兆し: repo の無い $en ${en:+$(sign "$en")}・repo のある $ey ${ey:+$(sign "$ey")}"
echo "  | 結果の記録のセッション: repo の無い $on ${on:+$(sess "$on")}・repo のある $oy ${oy:+$(sess "$oy")}"
if [ "$drc" != 0 ] || [ -z "$en" ] || [ -z "$ey" ] || ! told "$en" || ! told "$ey"; then
  fail "mg-norepo-estimate: 課題を足せないか、巡が落ちたか、見積もりの通知が無い"
elif [ "$(sign "$en")" != null ]; then
  fail "mg-norepo-estimate: repo の無い課題の見積もりの兆しを、kanban の worktree（セルの repo の根）の git で数えた"
elif [ "$(sign "$ey")" != '["no-commit"]' ]; then
  fail "mg-norepo-estimate: repo のある課題の見積もりの兆しを、kanban の worktree の git で数えない"
else
  ok "mg-norepo-estimate: repo の無い課題の見積もりの兆しは kanban の worktree を読まずに付かず、repo のある課題は worktree の古い commit で no-commit が付く"
fi
if [ "$drc" != 0 ] || [ -z "$on" ] || [ -z "$oy" ] || [ -z "$(sess "$on")" ] || [ -z "$(sess "$oy")" ]; then
  fail "mg-norepo-outcome: 課題を足せないか、巡が落ちたか、結果の記録が無い"
elif [ "$(sess "$on")" != '[null]' ]; then
  fail "mg-norepo-outcome: repo の無い課題の結果の記録に、kanban の worktree（セルの repo の根）の rollout のセッションを数えた"
elif [ "$(sess "$oy")" != '["s-wt-norepo-pair"]' ]; then
  fail "mg-norepo-outcome: repo のある課題の結果の記録に、kanban の worktree の rollout のセッションを数えない"
else
  ok "mg-norepo-outcome: repo の無い課題の結果の記録は kanban の worktree の rollout を数えず、repo のある課題は worktree の rollout のセッションを数える"
fi

# mg-poll-limit: gate が approve を決めたあと（merge: person でオーナーのマージを待つ）、1 分たって PR の head を読み直す gh が上限で落ちる
# （上限の語は stderr の 2 行目）。上限の待ちにし、前の判定のまま先へ進まない（マージしない・問いを出さない）。上限の待ちが控えに残るので
# mg-gate-limit の前、ほかの段より後に置く
mrec=$HOME/.local/state/andon/dispatcher/mg.merge.json
p=$(mkpr "判定のあとの読み直しが gh の上限で落ちる PR") || fail "前提: mg-poll-limit の課題を ready まで進められない"
HC_TERMINAL_ID=tc "$kanban" set "$p" merge=person >/dev/null || fail "前提: mg-poll-limit の課題を merge: person にできない"
dispatch
if [ "$(jq -r --arg i "$p" '.[$i].decision // ""' "$mrec" 2>/dev/null)" != approve ]; then
  fail "mg-poll-limit: 前提の gate が approve を決めていない（$(jq -c --arg i "$p" '.[$i]' "$mrec" 2>/dev/null)）"
else
  jq --arg i "$p" '.[$i].polled = "2000-01-01T00:00:00Z"' "$mrec" >"$mrec.new" && mv "$mrec.new" "$mrec"   # 1 分たった形
  touch "$d/polllimit"
  dispatch; drc=$?
  show mg-poll-limit "$p"
  [ "$drc" = 0 ] && [ ! -e "$d/polllimit" ] && [ ! -s "$d/merges" ] && grep -qF "$p の PR の head が読めない（次に聞く巡で聞き直す）" "$dlog" \
    && grep -qF "$p の gate は gh の上限（rate limit）で落ちた" "$dlog" && [ -z "$(asked "$p")" ] \
    && [ "$(jq -r --arg i "$p" '.[$i].decision // ""' "$mrec" 2>/dev/null)" = approve ] \
    && ok "mg-poll-limit: 判定のあとの head の読み直しが 2 行目で gh の上限を言って落ちても、上限の待ちにし、approve のままマージも問いもしなかった" \
    || fail "mg-poll-limit: 読み直しの上限を待ちにしなかったか、マージか問いをしたか、判定を変えた（偽の gh の読み直しを打っていなければ前提の外）"
fi

# mg-gate-limit: gate の PR の読みが gh の上限で落ちる（上限の語は stderr の 2 行目）。gate の誤りの型で上限と見分け、問いにも merge の記録の
# 決めたことにもせず、dispatcher は回し直さない時刻をログに出す。巡の後ろの gh の上限の待ちが残るので、ほかの段より後に置く
g=$(mkpr "gate の読みが gh の上限で落ちる PR") || fail "前提: mg-gate-limit の課題を ready まで進められない"
st=$HOME/.local/state/andon/dispatcher/mg.json   # mg-poll-limit が残した gh の上限の待ちを消す（残すと gate を回さない）
if [ -f "$st" ]; then jq 'del(.gh_reset, .gh_wait)' "$st" >"$st.new" && mv "$st.new" "$st"; fi
touch "$d/limit"
dispatch; drc=$?
show mg-gate-limit "$g"
[ "$drc" = 0 ] && [ ! -e "$d/limit" ] && [ ! -s "$d/merges" ] && grep -qF "$g の gate は gh の上限（rate limit）で落ちた" "$dlog" \
  && ! grep -qF "$g の gate が判定できない" "$dlog" && [ -z "$(asked "$g")" ] && [ "$("$kanban" show "$g" --json | jq -r .issue.status)" = review ] \
  && [ "$(jq -r --arg i "$g" '.[$i].decision // ""' "$mrec" 2>/dev/null)" = "" ] \
  && ok "mg-gate-limit: gate の読みが 2 行目で gh の上限を言って落ちても、問いにも決めたことにもせず、回し直さない時刻をログに出した" \
  || fail "mg-gate-limit: gh の上限を問いにしたか、決めたことにしたか、上限の待ちをログに出していない（偽の gh の上限を打っていなければ前提の外）"

touch "$tmp/hc.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件"
[ "$fails" = 0 ]
