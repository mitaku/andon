#!/usr/bin/env bash
# `andon dispatcher run`（インナーループ。docs/dispatcher.md §5 の P6a）。本物の kanban の CLI と git・一時のセルの repo・偽の hc・偽の gh で回す。
# Chief of Staff（t5）は kanban を用意したあと1つも打たず、review-request → レビュアーを起動する → レビュー → ready → gate →
# マージ → finish が通ることを見る。fix は担当へ hc send、needs_human は問い（from: gate）。GitHub と本物の hc には出ない。
# ANDON_EMIT_DIR があれば、通知・問い・gate の記録を写す（tests/schema.sh が schema に通す）。kanban の CLI は tests/lib/kanban.sh が焼く。
set -euo pipefail
for c in git jq; do command -v "$c" >/dev/null || { echo "skip: $c が無い"; exit 0; }; done
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
. "$(dirname "$0")/lib/andon.sh"
. "$(dirname "$0")/lib/kanban.sh"
export HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_NOSYSTEM=1
export GIT_COMMITTER_NAME=c GIT_COMMITTER_EMAIL=c@example.com GIT_AUTHOR_NAME=a GIT_AUTHOR_EMAIL=agent@example.com
export ANDON_HOME="$andon_root/package" ANDON_WORKSPACE="$tmp/plant" GHQ_ROOT="$tmp/ghq"
unset KANBAN_ROOT HC_TERMINAL_ID
mkdir -p "$HOME" "$tmp/bin" "$tmp/gh" "$tmp/hc"
pass=0
ok() { gh_settled "$1"; [ ! -f "${parked:-}" ] || [ -z "$(park_used)" ] || die "$1: 退けた課題 $(park_used | tr '\n' ' ')に後の場面が報告を書いた（park の所を直す）"; echo "ok   $1"; pass=$((pass + 1)); }
die() { # 落ちたら、dispatcher のログの末尾・控えのレビュアー・kanban の一覧も stderr に出す。一時領域は終わると消えるので、
    # CI でまれにしか落ちない揺れは、ここで出したものしか手がかりが残らない（dispatcher が起動を見送った理由はログにだけ書かれる）
    echo "FAIL $1" >&2
    local st=$tmp/state/andon/dispatcher/demo.json
    [ -z "${gh_open:-}" ] || echo "--- 偽の gh の答えは、場面「$gh_open」が書き換えたまま（gh_reset の前）" >&2
    if [ -s "$tmp/dispatcher.log" ]; then echo "--- dispatcher.log の末尾 40 行" >&2; tail -n 40 "$tmp/dispatcher.log" >&2; fi
    if [ -f "$st" ]; then echo "--- 控えの reviewers" >&2; jq -c '.reviewers' "$st" >&2 || true; fi
    if [ -n "${KANBAN_ROOT:-}" ]; then
        echo "--- kanban の課題（id・status・parent）" >&2
        kanban list --all --json 2>&1 | jq -r '.[] | [.id, .status, (.parent // "")] | @tsv' >&2 || true
    fi
    exit 1
}
emit() { [ -z "${ANDON_EMIT_DIR:-}" ] || cp "$1" "$ANDON_EMIT_DIR/$2"; }
as_owner() { GIT_AUTHOR_NAME=o GIT_AUTHOR_EMAIL=owner@example.com "$@"; }

# 案件 repo: origin（PR の head と main を持つ）と、ghq の clone（担当とレビュアーの worktree の元）
git init -q -b main "$tmp/origin"
git -C "$tmp/origin" commit -q --allow-empty -m base
git -C "$tmp/origin" config receive.denyCurrentBranch ignore
app=$tmp/ghq/github.com/example/app
git clone -q "$tmp/origin" "$app"
git config --global url."file://$tmp/origin".insteadOf https://github.com/example/app

# 偽の gh: PR 7 の事実は $tmp/gh/ のファイル。マージは origin の main をその head に進める
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
d=$tmp/gh
echo "\$*" >> \$d/calls   # 打ったもの（REST の回数を数える）
# pr view は --json の欄と -q の式を並びに依らずに読み、答えの元から求めた欄だけを jq で切って返す（読みに欄を足しても台本を直さない。
# 元に無い欄は null）。読みの種類（k）は欄の並びや組でなく、その読みが持つ目印の欄で上から順に決め、reads に「種類 PR」の行で足す:
# mergeCommit と statusCheckRollup は settle、mergeCommit と mergedAt は結果の記録（outcome）、URL の mergeCommit は impact、ほかの
# mergeCommit は読み直し、commits は手直し（corrections）、isDraft は gate、autoMergeRequest と -q の読みは view、-q の無い headRefOid は
# merge が head を聞く読み（poll）、baseRefName は前の課題の PR（prev）。読みに、ほかの読みの目印でない欄を足しても種類は変わらない。
# 2つの読み直しは欄では見分けられない（マージのあとの読みに headRefOid を足すと、失敗のあとの読みと同じ引数になる）ので、直前の
# gh pr merge が通ったか（lastmerge）で分ける: 通ったあとは remerge（dispatcher がマージしたあと）、ほかは reread（gh pr merge が失敗した
# あとと、打ち直しの巡）。回数を数える読み（states・poll）と落とす読み（ghfail・viewfail など）は種類で見分ける。読む PR ごとに知っている
# 種類だけ答え、ほか（PR 8 の gate の読み・URL の head でない欄の -q の読みなど）は前と同じに 99 で落ちる。答えの元を読めなければ落ちる
if [ "\$1 \$2" = "pr view" ]; then
  set -e
  f= q= p=
  for a; do case \$p in --json) f=\$a ;; -q|--jq) q=\$a ;; esac; p=\$a; done
  has() { case ",\$f," in *",\$1,"*) ;; *) return 1 ;; esac; }   # has <欄>: --json がその欄を求めたか
  sig=; for m in mergeCommit headRefOid statusCheckRollup mergedAt commits isDraft baseRefName headRefName autoMergeRequest; do ! has \$m || sig=\$sig,\$m; done
  t=\$3; [ "\$4" != --repo ] || t="\$3 \$5"   # 読む PR（番号と repo か、URL）
  k=; case "\$t" in https://*) u=1 ;; *) u= ;; esac
  if has mergeCommit; then
    if has statusCheckRollup; then k=settle; elif has mergedAt; then k=outcome
    elif [ -n "\$u" ]; then [ -n "\$q" ] || k=impact
    elif [ "\$(cat \$d/lastmerge 2>/dev/null)" = ok ]; then k=remerge; else k=reread; fi
  elif has commits; then k=corrections
  elif has isDraft; then k=gate
  elif has autoMergeRequest; then k=view   # 予約の読み
  elif [ -n "\$q" ]; then if has headRefOid || has headRefName || [ -z "\$u" ]; then k=view; fi   # -q で1つの欄の読み（URL は head の欄だけ）
  elif has headRefOid; then k=poll
  elif has baseRefName; then k=prev
  else k=view; fi
  case "\$k:\$t" in   # 読む PR ごとに知っている種類だけ答える
    *:"7 example/app") [ "\$k" != prev ] || k=view ;;
    settle:"7 example/"*|remerge:"7 example/"*|reread:"7 example/"*) ;;   # ほかの repo の PR 7 は読み直しと settle だけ
    impact:https://github.com/example/app/pull/[78]|view:https://github.com/example/app/pull/7) ;;
    outcome:"8 example/app"|corrections:"8 example/app"|prev:"8 example/app") ;;
    *) k= ;;
  esac
  [ -n "\$k" ] || { echo "unexpected gh \$*" >&2; exit 99; }
  echo "\$k \${t%% *}" >> \$d/reads
  case "\$k \${t%% *}" in
    "gate 7") [ ! -f \$d/ghfail ] || { cat \$d/ghfail >&2; exit 1; }   # ghfail があれば、gate の最初の pr view がその文を stderr に出して落ちる
      v=\$(cat \$d/view.json) ;;
    "poll 7"|"view 7"|"view https://github.com/example/app/pull/7")   # 予約（autoMergeRequest）は auto の中身（予約の時刻）。無ければ null（gh は予約が無いときも null で答える）
      if [ "\${sig#,}" = autoMergeRequest ]; then v='{}'; else v=\$(cat \$d/view.json); fi   # 予約だけの読みは view.json に頼らない
      if has autoMergeRequest; then
        v=\$(printf '%s\n' "\$v" | jq --arg t "\$(cat \$d/auto 2>/dev/null || :)" '. + {autoMergeRequest: (if \$t == "" then null else {enabledAt: \$t} end)}')
      fi ;;
    "remerge 7"|"reread 7")   # dispatcher がマージしたあとの読み直し（remerge）と、andon issue settle と gh pr merge が失敗したあとの読み直し（reread）。
      echo x >> \$d/states    # 打った回数を states に（オーナーのマージを見る間隔）。viewfail（remerge）・rereadfail（reread）があれば1回だけ、その文を
      x=viewfail; [ "\$k" = remerge ] || x=rereadfail   # stderr に出して落ちる（一時の失敗）。closed があれば閉じた PR
      if [ -f \$d/\$x ]; then cat \$d/\$x >&2; rm \$d/\$x; exit 1
      elif [ "\$k" = remerge ]; then   # remerge は前と同じに view.json に頼らない
        if [ -f \$d/closed ]; then v='{"state":"CLOSED","mergeCommit":null}'
        elif [ -f \$d/merged ]; then v=\$(jq -n --arg o "\$(cat \$d/merged)" '{state:"MERGED",mergeCommit:{oid:\$o}}'); else v='{"state":"OPEN","mergeCommit":null}'; fi
      elif [ -f \$d/closed ]; then v=\$(jq '. + {state:"CLOSED",mergeCommit:null}' \$d/view.json)
      elif [ -f \$d/merged ]; then v=\$(jq --arg o "\$(cat \$d/merged)" '. + {state:"MERGED",mergeCommit:{oid:\$o}}' \$d/view.json)
      else v=\$(jq '. + {state:"OPEN",mergeCommit:null}' \$d/view.json); fi ;;
    "settle 7")   # andon issue settle。打った回数を states に（上と同じ）。statusCheckRollup は head に書いた gate の印（marks/<sha>。説明文は出さない）
      echo x >> \$d/states                                                                    # 予約（autoMergeRequest）は auto の中身（予約の時刻）。無ければ予約は無い
      h=\$(jq -r .headRefOid \$d/view.json); m=\$(cat \$d/marks/\$h 2>/dev/null || :)
      r=\$(jq -n --arg m "\$m" 'if \$m == "" then [] else [{__typename: "StatusContext", context: "andon/gate", state: (\$m | ascii_upcase)}] end')
      a=\$(if [ -f \$d/auto ]; then jq -n --arg t "\$(cat \$d/auto)" '{enabledAt: \$t}'; else echo null; fi)
      if [ -f \$d/closed ]; then v=\$(jq --argjson r "\$r" '. + {state:"CLOSED",mergeCommit:null,statusCheckRollup:\$r,autoMergeRequest:null,mergeable:"UNKNOWN"}' \$d/view.json)
      elif [ -f \$d/merged ]; then v=\$(jq --arg o "\$(cat \$d/merged)" --argjson r "\$r" '. + {state:"MERGED",mergeCommit:{oid:\$o},statusCheckRollup:\$r,autoMergeRequest:null,mergeable:"UNKNOWN"}' \$d/view.json)
      else v=\$(jq --argjson r "\$r" --argjson a "\$a" '. + {state:"OPEN",mergeCommit:null,statusCheckRollup:\$r,autoMergeRequest:\$a,mergeable:"MERGEABLE"}' \$d/view.json); fi ;;
    "corrections 7")   # オーナーの手直し（prcfail があれば落ちる。prc.json があればその中身）
      [ ! -f \$d/prcfail ] || { echo "HTTP 502" >&2; exit 1; }
      if [ -f \$d/prc.json ]; then v=\$(cat \$d/prc.json)
      else v=\$(jq --arg s "\$(if [ -f \$d/merged ]; then echo MERGED; else echo OPEN; fi)" '. + {state:\$s,commits:[{oid:.headRefOid,messageHeadline:"x"}],comments:[],reviews:[]}' \$d/view.json); fi ;;
    "outcome 7")   # 結果の記録（outcomefail があれば落ちる。closed・merged で PR の状態）
      [ ! -f \$d/outcomefail ] || { echo "HTTP 502" >&2; exit 1; }
      if [ -f \$d/closed ]; then v='{"state":"CLOSED","mergeCommit":null,"mergedAt":null}'
      elif [ -f \$d/merged ]; then v=\$(jq -n --arg o "\$(cat \$d/merged)" '{state:"MERGED",mergeCommit:{oid:\$o},mergedAt:"2026-11-19T10:00:00Z"}')
      else v='{"state":"OPEN","mergeCommit":null,"mergedAt":null}'; fi ;;
    "impact https://github.com/example/app/pull/7")   # andon issue impact（impactfail があれば落ちる。ファイルは REST の pulls/7/files）
      [ ! -f \$d/impactfail ] || { echo "HTTP 502" >&2; exit 1; }
      if [ -f \$d/merged ]; then v=\$(jq -n --arg o "\$(cat \$d/merged)" '{state:"MERGED",mergeCommit:{oid:\$o}}')
      else v='{"state":"OPEN","mergeCommit":null}'; fi ;;
    "prev 8")   # 積んだ課題の前の課題の PR（gate が main に入ったかを読む。ADR-0067 決めたこと 12。prev8fail の数だけ落ちる）
      n=\$(cat \$d/prev8fail 2>/dev/null || echo 0)
      if [ "\$n" -gt 0 ]; then echo \$((n - 1)) > \$d/prev8fail; echo "HTTP 502: Bad Gateway" >&2; exit 1; fi
      v=\$(cat \$d/prev8.json) ;;
    "corrections 8") v='{"state":"MERGED","commits":[],"comments":[],"reviews":[]}' ;;   # 前の課題の done のあとのオーナーの手直し（無い）
    "outcome 8") v='{"state":"CLOSED","mergeCommit":null,"mergedAt":null}' ;;   # 結果の記録（閉じられた PR）
    "impact https://github.com/example/app/pull/8") v='{"state":"CLOSED","mergeCommit":null}' ;;   # 前の課題の done のあとの影響（見ない）
  esac
  o=\$(printf '%s\n' "\$v" | jq -c --arg f "\$f" '. as \$v | reduce (\$f | split(","))[] as \$k ({}; .[\$k] = \$v[\$k])')   # 壊れた元なら落ちる
  [ -z "\$o" ] || if [ -n "\$q" ]; then printf '%s\n' "\$o" | jq -r "\$q"; else printf '%s\n' "\$o"; fi
  exit
fi
case "\$*" in
  "api rate_limit") cat \$d/rate_limit.json ;;
  "pr merge 7 --repo example/app --disable-auto") echo "disable" >> \$d/posted; rm -f \$d/auto ;;   # 予約を外す
  "repo view example/"*" --json defaultBranchRef -q .defaultBranchRef.name") echo main ;;   # settle がマージされた PR の base と比べる
  "api repos/example/app/commits/main/check-runs?per_page=100 "*) echo '{"check_runs":[]}' ;;   # 列が既定の branch の先頭の必須の checks を読む（ADR-0068 決めたこと 7）
  "api repos/example/app/commits/main/status "*) echo '{"statuses":[]}' ;;
  "api -X PUT repos/example/app/pulls/7/update-branch -f expected_head_sha="*)   # 取り込み（ADR-0068 決めたこと 6）。updatehook があれば GitHub の側で取り込む
    [ ! -f \$d/updatehook ] || sh \$d/updatehook ;;
  "api repos/example/app/commits/"*)   # オーナーの commit ごとの親とファイル（commits/<sha>.json があればその中身）
    sha=\${2##*/}; if [ -f \$d/commits/\$sha.json ]; then cat \$d/commits/\$sha.json; else echo '{"files":[{"filename":"docs/b.md"}]}'; fi ;;
  "api --paginate --slurp repos/example/app/pulls/7/comments") echo '[[]]' ;;   # インラインのレビューコメント（無い。有る場合は Go のテストが見る）
  "api graphql "*)  # statusCheckRollup.contexts を100件ずつ（after は前のページの件数）
    off=\$(printf '%s\n' "\$@" | sed -n 's/^after=//p'); echo "graphql \${off:-0}" >> \$d/pages
    jq --argjson off "\${off:-0}" --slurpfile v \$d/view.json '{data: {viewer: {login: "plant-bot"}, repository: {defaultBranchRef: {name: "main"}, pullRequest: {headRefOid: \$v[0].headRefOid,
      commits: {nodes: [{commit: {oid: \$v[0].headRefOid, statusCheckRollup: (if length == 0 then null else
        {contexts: {pageInfo: {hasNextPage: (length > \$off + 100), endCursor: ((\$off + 100) | tostring)}, nodes: .[\$off:\$off + 100]}} end)}}]}}}}}' \$d/rollup.json ;;
  "api --paginate --slurp repos/example/app/pulls/7/files") cat \$d/files.json ;;
  "pr diff 7 --repo example/app") cat \$d/diff ;;
  "api repos/example/app/compare/"*)   # gate の古い base: compare.json が無ければ、既定ブランチは PR の分かれ目から進んでいない
    if [ -f \$d/compare.json ]; then cat \$d/compare.json; else echo '{"ahead_by":0,"files":[]}'; fi ;;
  "api repos/example/app --jq .default_branch")   # branchfail があれば、その文を stderr に出して落ちる（既定の branch が読めない）
    if [ -f \$d/branchfail ]; then cat \$d/branchfail >&2; exit 1; fi; echo main ;;
  "api repos/example/app/rules/branches/main?per_page=100")   # 既定の branch の ruleset の規則（ADR-0068）。rulesfail があれば、その文を stderr に出して落ちる
    if [ -f \$d/rulesfail ]; then cat \$d/rulesfail >&2; exit 1; elif [ -f \$d/rules.json ]; then cat \$d/rules.json; else echo '[]'; fi ;;
  "api -X POST repos/example/app/statuses/"*) echo "status \$*" >> \$d/posted   # 書いた印は head ごとに marks/<sha>（settle の読みが返す）
    [ ! -f \$d/statusfail ] || { echo "HTTP 502" >&2; exit 1; }
    sha=\${4##*/}; mkdir -p \$d/marks; printf '%s\n' "\$@" | sed -n 's/^state=//p' > \$d/marks/\$sha ;;
  "pr comment 7 --repo example/app --body "*) echo "comment" >> \$d/posted
    if [ -f \$d/hook ]; then sh \$d/hook; rm -f \$d/hook; fi
    echo "https://github.com/example/app/pull/7#issuecomment-1" ;;  # gate の最後の書き込み。マージの前に状態を変える
  "pr merge 7 --repo example/app "*)   # race があれば、オーナーが直前に同じ head でマージしていて失敗する。mergefail があれば、その文を stderr に出してマージせずに失敗する
    echo "\$*" >> \$d/merges   # mergehook があれば、マージを打った時の GitHub の側の動きを先にする（1 回だけ）
    echo fail > \$d/lastmerge   # 通ったかを lastmerge に（pr view が2つの読み直しを分ける）
    if [ -f \$d/mergehook ]; then sh \$d/mergehook; rm -f \$d/mergehook; fi
    if [ -f \$d/mergefail ]; then cat \$d/mergefail >&2; exit 1; fi
    h=\$(jq -r .headRefOid \$d/view.json)
    git -C $tmp/origin update-ref refs/heads/main "\$h" && echo "\$h" > \$d/merged
    if [ -f \$d/race ]; then rm \$d/race; echo "Pull request example/app#7 was already merged" >&2; exit 1; fi
    echo ok > \$d/lastmerge ;;
  *) echo "unexpected gh \$*" >&2; exit 99 ;;
esac
EOF
# GitHub の checks（statusCheckRollup）は $tmp/gh/rollup.json。既定は通っている
checks() { jq -n --arg s "$1" --arg c "${2:-}" '[{__typename: "CheckRun", name: "test", status: $s, conclusion: $c}]' > "$tmp/gh/rollup.json"; }
mkdir -p "$tmp/gh"; checks COMPLETED SUCCESS; : > "$tmp/gh/reads"
# 場面は偽の gh の答え（$tmp/gh/ の下）を共有する。場面が答えを書き換えたまま終わると、後ろに足した場面が前の場面の残りを踏んで、
# 原因の分からない落ち方をする。そこで ok（場面の終わり）のたびに、答えが初めの形に戻っているかを照らし、戻っていなければ場面の名前で落とす。
# 初めの形: 偽の gh の台本は上で書いたまま（PATH で前に別の gh を置かない）、rollup.json は checks の既定（通っている）。PR の事実
# （view.json の head と branch・files.json・diff）は最後の work が書いた形（work が $gh_work に控える。work の前は無い）で、view.json の
# ほかの項目は gh_view0。ほかの答えのファイルは無い。照らさないのは、打ったものの記録（calls など）と andon が head ごとに書いた印（marks）。
# 答えを書き換えたまま次の ok（場面）へ渡す並びは、gh_scene <名前> で始め、gh_reset で終える。その間の ok は照らさない
gh_view0='{"state":"OPEN","isDraft":false,"baseRefName":"main","mergeStateStatus":"CLEAN","author":{"login":"plant-bot"},"changedFiles":1,"isCrossRepository":false}'
gh_rollup0='[{"__typename":"CheckRun","name":"test","status":"COMPLETED","conclusion":"SUCCESS"}]'
gh_logs=" calls reads states merges lastmerge posted pages marks "   # 照らさず、gh_reset も消さないもの
gh_work=$tmp/gh-work   # work が書いた PR の事実の控え（head.json・files.json・diff）
cp "$tmp/bin/gh" "$tmp/gh-script0"
gh_mark_work() { mkdir -p "$gh_work"; jq -c '{headRefName, headRefOid}' "$tmp/gh/view.json" > "$gh_work/head.json"; cp "$tmp/gh/files.json" "$tmp/gh/diff" "$gh_work/"; }
gh_open=   # 答えを渡している場面の名前（gh_scene が書き、gh_reset が消す）
gh_scene() { [ -z "$gh_open" ] || die "場面「$gh_open」が gh_reset で終わる前に、場面「$1」を始めた"; gh_open=$1; }
gh_left() { # 初めの形と違うものを、1つずつ「名前: 中身」の行で出す（無くなったものも出す）
    local f n
    cmp -s "$tmp/gh-script0" "$tmp/bin/gh" || echo "偽の gh の台本（$tmp/bin/gh）が作り直されたまま"
    [ "$(command -v gh)" = "$tmp/bin/gh" ] || echo "PATH の前に別の gh がある: $(command -v gh)"
    [ -e "$tmp/gh/rollup.json" ] || echo 'rollup.json: 無い'
    if [ -e "$gh_work/head.json" ]; then
        for n in view.json files.json diff; do [ -e "$tmp/gh/$n" ] || echo "$n: 無い（work が書いたあと消えた）"; done
    fi
    for f in "$tmp/gh"/*; do
        [ -e "$f" ] || continue
        n=${f##*/}
        case $gh_logs in *" $n "*) continue ;; esac
        case $n in
            view.json)
                jq -e --argjson v "$gh_view0" 'del(.headRefName, .headRefOid) == $v' "$f" >/dev/null || echo "$n: $(jq -c 'del(.headRefName, .headRefOid)' "$f")"
                if [ -e "$gh_work/head.json" ]; then
                    jq -e --slurpfile w "$gh_work/head.json" '{headRefName, headRefOid} == $w[0]' "$f" >/dev/null || echo "$n: head と branch が work の書いた $(cat "$gh_work/head.json") でなく $(jq -c '{headRefName, headRefOid}' "$f")"
                fi ;;
            rollup.json) jq -e --argjson r "$gh_rollup0" '. == $r' "$f" >/dev/null || echo "$n: $(jq -c . "$f")" ;;
            files.json|diff) cmp -s "$gh_work/$n" "$f" || echo "$n: work が書いた形でない: $(head -c 200 "$f" | tr '\n' ' ')" ;;
            *) if [ -d "$f" ]; then echo "$n/: $(ls "$f" | tr '\n' ' ')"; else echo "$n: $(head -c 200 "$f" | tr '\n' ' ')"; fi ;;
        esac
    done
}
gh_reset() { # 答えを初めの形に戻す（PR の事実は最後の work が書いた形に）。場面の終わり（ok の前）に呼ぶ。PATH は戻さない（照らしが出す）
    local f
    for f in "$tmp/gh"/*; do
        [ -e "$f" ] || continue
        case $gh_logs in *" ${f##*/} "*) continue ;; esac
        rm -rf "$f"
    done
    if [ -e "$gh_work/head.json" ]; then
        jq --argjson v "$gh_view0" '. + $v' "$gh_work/head.json" > "$tmp/gh/view.json"
        cp "$gh_work/files.json" "$gh_work/diff" "$tmp/gh/"
    fi
    checks COMPLETED SUCCESS
    cp "$tmp/gh-script0" "$tmp/bin/gh"
    gh_open=
}
gh_settled() { # gh_settled <場面の名前>: 答えが初めの形でなければ、場面の名前と残ったものを出して落とす
    local left
    [ -z "$gh_open" ] || return 0
    left=$(gh_left)
    [ -z "$left" ] || die "場面「$1」が共有の偽の gh の答えを初めの形に戻さずに終えた（後ろの場面が残りを踏む。ok の前に gh_reset で戻すか、次の場面へ渡すなら gh_scene で始めて gh_reset で終える）: $left"
}
# 偽の hc: 生きている端末は $tmp/hc/live（address issue の行）。run は t9, t10 … を返し、打ったものを $tmp/hc/log に。
# run の first_message は $tmp/hc/first の中身（無ければ届いた: sent・started が true）
# get --json は $tmp/hc/term-<addr>.json、read は screen-<addr>。attach は無い（打てば 99 で落ちる。dispatcher は入力欄を読まない）
cat > "$tmp/bin/hc" <<EOF
#!/bin/bash
d=$tmp/hc
echo "\$*" >> \$d/log
case \$1 in
  get) grep -q "^\$2 " \$d/live || { echo '{"error":{"kind":"not_found","message":"no terminal"}}' >&2; exit 3; }
       [ "\${3:-}" != --json ] || cat \$d/term-\$2.json 2>/dev/null ;;
  read) cat \$d/screen-\$2 2>/dev/null || : ;;                      # hc read <addr> [--lines n]: 文字だけの画面
  label) echo "\$2 \$3" >> \$d/labels ;;
  run) n=\$(( \$(cat \$d/next 2>/dev/null || echo 9) )); echo \$((n + 1)) > \$d/next
       task=\$(printf '%s\n' "\$@" | sed -n 's/^issue=//p')
       # 起動した時の課題の kanban の worktree（ADR-0063 受け入れ条件 5: レビュアーは hc run の前に書いてある）
       [ -z "\$task" ] || kanban show "\$task" --json 2>/dev/null | jq -r '.issue.worktree // ""' > "\$d/wt-at-run-\$task" || :
       echo "t\$n \$task" >> \$d/live
       printf '{"address":"t%s","first_message":%s}\n' "\$n" "\$(cat \$d/first 2>/dev/null || echo '{"sent":true,"started":true}')" ;;
  send) [ "\$2" != --if ] || shift 2
        printf '%s\t%s\n' "\$2" "\$3" >> \$d/sent ;;
  ls) task=\$(printf '%s\n' "\$@" | sed -n 's/^issue=//p')
      awk -v t="\$task" '\$2 == t { printf "%s{\"address\":\"%s\",\"state\":\"live\"}", (n++ ? "," : ""), \$1 }' \$d/live | { printf '{"terminals":['; cat; printf ']}\n'; } ;;
  templates) echo '{"templates":[{"name":"claude"},{"name":"claude-resume"}]}' ;;
  kill|keep) ;;
  rm) sed -i "/^\$2 /d" \$d/live ;;
  *) exit 99 ;;
esac
EOF
chmod +x "$tmp/bin/"*
export PATH="$tmp/bin:$PATH"
# 偽の gh の自己確認: pr view は欄の並びと足した欄に依らず、求めた欄だけを答え（元に無い欄は null）、-q の式を当てる。読みの種類は
# 目印の欄で決まり、回数を数える読み（states）と落とす読み（viewfail）が欄の並びに依らずに効く。知らない読みは 99 で落ちる
echo '{"state":"OPEN","headRefOid":"h0","headRefName":"b0"}' > "$tmp/gh/view.json"
gv=$(gh pr view 7 --repo example/app --json title,headRefOid,state)
jq -e '. == {title: null, headRefOid: "h0", state: "OPEN"}' <<<"$gv" >/dev/null || die "偽の gh が求めた欄だけを答えない: $gv"
gv=$(gh pr view https://github.com/example/app/pull/7 --json url,headRefName -q .headRefName)
[ "$gv" = b0 ] || die "偽の gh が -q の式を当てない: $gv"
: > "$tmp/gh/reads"; rm -f "$tmp/gh/lastmerge"
for fs in url,mergeCommit,state headRefOid,mergeCommit,state,url mergeable,url,autoMergeRequest,baseRefName,statusCheckRollup,state,headRefName,mergeCommit,headRefOid \
    headRefOid,url,state body,url,baseRefName,headRefName,isDraft,headRefOid,state mergedAt,state,mergeCommit,url reviews,commits,url; do
  gh pr view 7 --repo example/app --json "$fs" >/dev/null || die "偽の gh が欄 $fs の読みに答えない"
done
[ "$(tr '\n' ' ' < "$tmp/gh/reads")" = "reread 7 reread 7 settle 7 poll 7 gate 7 outcome 7 corrections 7 " ] && [ "$(wc -l < "$tmp/gh/states")" = 3 ] ||
  die "偽の gh が読みの種類を欄の並びに依らずに見分けない: $(tr '\n' ' ' < "$tmp/gh/reads")・states $(wc -l < "$tmp/gh/states") 行"
# 2つの読み直しは、直前の gh pr merge が通ったかで分ける。マージのあとの読みに headRefOid などの目印の欄を足しても remerge のまま
# viewfail で落ち、失敗のあとの読みは欄によらず reread のまま rereadfail で落ちる
echo ok > "$tmp/gh/lastmerge"; : > "$tmp/gh/reads"
for fs in url,mergeCommit,state headRefOid,url,mergeCommit,state headRefName,mergeCommit,state; do
  gh pr view 7 --repo example/app --json "$fs" >/dev/null || die "偽の gh が欄 $fs の読みに答えない"
done
[ "$(tr '\n' ' ' < "$tmp/gh/reads")" = "remerge 7 remerge 7 remerge 7 " ] || die "偽の gh がマージのあとの読み直しを欄で別の読みに数えた: $(tr '\n' ' ' < "$tmp/gh/reads")"
echo boom > "$tmp/gh/viewfail"; echo boom2 > "$tmp/gh/rereadfail"
r=0; gh pr view 7 --repo example/app --json headRefOid,url,mergeCommit,state >/dev/null 2>"$tmp/gh-err" || r=$?
[ "$r" = 1 ] && grep -qx boom "$tmp/gh-err" && [ ! -e "$tmp/gh/viewfail" ] && [ -e "$tmp/gh/rereadfail" ] ||
  die "偽の gh が headRefOid を足したマージのあとの読み直しを viewfail で落とさない（終了コード $r）"
echo fail > "$tmp/gh/lastmerge"
r=0; gh pr view 7 --repo example/app --json url,mergeCommit,state >/dev/null 2>"$tmp/gh-err" || r=$?
[ "$r" = 1 ] && grep -qx boom2 "$tmp/gh-err" && [ ! -e "$tmp/gh/rereadfail" ] || die "偽の gh が失敗のあとの読み直しを rereadfail で落とさない（終了コード $r）"
rm -f "$tmp/gh/lastmerge"
# ほかの読みの目印でない欄を足しても種類は変わらない: impact・-q の head の読み・予約の読みに headRefOid などを足す
: > "$tmp/gh/reads"; echo '2026-11-19T09:00:00Z' > "$tmp/gh/auto"; echo '{"state":"MERGED","baseRefName":"main"}' > "$tmp/gh/prev8.json"
for c in 'https://github.com/example/app/pull/7 --json state,mergeCommit,headRefOid' 'https://github.com/example/app/pull/7 --json headRefOid,state,baseRefName -q .headRefOid' \
    'https://github.com/example/app/pull/7 --json headRefName,mergedAt -q .headRefName' '7 --repo example/app --json autoMergeRequest,headRefOid,baseRefName' \
    '8 --repo example/app --json state,baseRefName,headRefName'; do
  read -ra ca <<<"$c"; gh pr view "${ca[@]}" >/dev/null || die "偽の gh が欄を足した読み（pr view $c）に答えない"
done
[ "$(tr '\n' ' ' < "$tmp/gh/reads")" = "impact https://github.com/example/app/pull/7 view https://github.com/example/app/pull/7 view https://github.com/example/app/pull/7 view 7 prev 8 " ] ||
  die "偽の gh が欄を足した読みを別の読みに数えた: $(tr '\n' ' ' < "$tmp/gh/reads")"
gv=$(gh pr view 7 --repo example/app --json autoMergeRequest,headRefOid -q .autoMergeRequest.enabledAt)
[ "$gv" = '2026-11-19T09:00:00Z' ] || die "偽の gh が欄を足した予約の読みに auto の中身で答えない: $gv"
rm -f "$tmp/gh/auto" "$tmp/gh/prev8.json"
# 知らない読み（読む PR がその種類を知らない）は、目印の欄の1つで別の読みに移らず 99 で落ちる。prev8fail も減らない
echo 1 > "$tmp/gh/prev8fail"
for c in 'https://github.com/example/app/pull/7 --json state,headRefOid' 'https://github.com/example/app/pull/7 --json state -q .state' \
    'https://github.com/example/app/pull/7 --json baseRefOid -q .baseRefOid' 'https://github.com/example/app/pull/7 --json state,isDraft' \
    '8 --repo example/app --json state,isDraft,headRefName,headRefOid,baseRefName' '8 --repo example/app --json state,baseRefName,isDraft' \
    '7 --repo example/other --json state,commits'; do
  r=0; read -ra ca <<<"$c"; gh pr view "${ca[@]}" >/dev/null 2>&1 || r=$?
  [ "$r" = 99 ] || die "偽の gh が知らない読み（pr view $c）を 99 で落とさない（終了コード $r）"
done
[ "$(cat "$tmp/gh/prev8fail")" = 1 ] || die '偽の gh が知らない読みで prev8fail を減らした'
echo '{"state":' > "$tmp/gh/view.json"   # 壊れた答えの元
r=0; gh pr view 7 --repo example/app --json url,headRefOid,state >/dev/null 2>&1 || r=$?
[ "$r" != 0 ] || die '偽の gh が壊れた view.json の読みを終了コード 0 で答えた'
rm -f "$tmp/gh/view.json"
r=0; gh pr view 7 --repo example/app --json state,isDraft,headRefName,headRefOid,baseRefName >/dev/null 2>&1 || r=$?
[ "$r" != 0 ] || die '偽の gh が view.json の無い gate の読みを終了コード 0 で答えた'
rm -f "$tmp/gh/states" "$tmp/gh/prev8fail" "$tmp/gh-err"; : > "$tmp/gh/reads"; : > "$tmp/gh/calls"
ok '偽の gh は pr view の欄の並びと足した欄に依らずに答え、読みの種類で数え・落とす'
# 検査の git は、commit・fetch のあとに裏で自動の保守（git maintenance run --auto・git gc --auto）を走らせない（tests/lib/isolate.sh）。
# 裏の gc が打つ git worktree prune は、andon が作りかけの worktree（gate の一時 worktree・レビュアーの detached worktree）の置き場を
# 消し、worktree add が「locked を書けない」で落ちる。場面は、loose の object の数と裏の gc が走り出す時刻しだいで、まれに落ちていた。
# 当たる場合として、isolate.sh の設定を外した commit は保守を走らせることも見る
git init -q "$tmp/gm"
GIT_TRACE="$tmp/gm.trace" git -C "$tmp/gm" commit -q --allow-empty -m x
! grep -qE 'run_command: git (maintenance run|gc) --auto' "$tmp/gm.trace" || die "検査の git が commit のあとに自動の保守を走らせる: $(grep -E 'run_command: git (maintenance run|gc) --auto' "$tmp/gm.trace")"
(unset GIT_CONFIG_COUNT; GIT_TRACE="$tmp/gm.trace2" git -C "$tmp/gm" commit -q --allow-empty -m y)
grep -qE 'run_command: git (maintenance run|gc) --auto' "$tmp/gm.trace2" || die '当たる場合: isolate.sh の設定を外した commit が自動の保守を走らせない（保守を見分ける照らしが何も見ていない）'
rm -rf "$tmp/gm" "$tmp/gm.trace" "$tmp/gm.trace2"
ok '検査の git は commit のあとに裏で自動の保守（worktree prune を打つ git gc --auto）を走らせない（作りかけの worktree を消さない）'
echo "t5 chief-of-staff" > "$tmp/hc/live"
echo '{"address":"t5","state":"live","status":{"state":"working"},"labels":{"role":"chief-of-staff","project":"demo"}}' > "$tmp/hc/term-t5.json"   # Chief of Staff の端末（無ければ cos() が書き直す）
# dispatcher の端末（Chief of Staff のフックの drain が中身を確かめる。terminal.go）。中身は andon dispatcher run
# （fg_dispatcher old は、名前を変える前のバージョンが起動した andon dispatcher。ADR-0053 受け入れ条件 A13）
echo "dispatcher role" >> "$tmp/hc/live"
fg_dispatcher() {
  local argv='"'"$andon"'","dispatcher","run"'
  [ "${1:-}" != old ] || argv='"'"$andon"'","dispatcher"'
  echo '{"address":"dispatcher","state":"live","labels":{"herdr.space":"andon-demo","herdr.tab":"andon-demo-dispatcher"},"foreground":{"name":"andon","argv":['"$argv"']}}' > "$tmp/hc/term-dispatcher.json"
}
fg_dispatcher

# セルの repo（オーナーのもの）: 条件表（squash・検査）と委譲（merge B）を owner が commit する
git init -q "$tmp/plant"
printf 'owner = "owner@example.com"\n' > "$tmp/plant/andon.toml"
echo '{"repos": {"github.com/example/app": {"merge": "squash", "check": ["test -f docs/a.md"]}}}' > "$tmp/plant/gate.local.json"
mkdir -p "$tmp/plant/projects/demo"
echo '{"version": 1, "project": {"title": "Demo", "prefix": "D"}, "repos": ["github.com/example/app"], "delegation": {"version": 1, "project": "demo", "preset": "work"}}' > "$tmp/plant/projects/demo/project.json"
as_owner git -C "$tmp/plant" add -A; as_owner git -C "$tmp/plant" commit -qm plant
cd "$tmp/plant/projects/demo"
kanban init --prefix D --repo github.com/example/app >/dev/null
export KANBAN_ROOT=$PWD
kanban config set chief_of_staff=t5 >/dev/null
L=$PWD/kanban
dispatcher() { freeze; "$andon" dispatcher run --once --project demo 2>>"$tmp/dispatcher.log"; }
state=$tmp/state/andon/dispatcher/demo.json
mergerec=$tmp/state/andon/dispatcher/demo.merge.json   # andon issue merge の記録（書き手は merge だけ）
settled=${state%.json}.settle.json   # andon issue settle の記録（書き手は settle だけ。ADR-0017 決めたこと 5）
# 見張りの時計を止める。merge の記録の polled・approved と settle の記録の at は、merge と settle が実際の時刻で書く。
# 1分（approved は10分）たつと、どの場面の課題でも PR を GitHub に聞き直し、gate を回し直すか知らせる。検査が遅いと（負荷が高い・
# 並べて回す）、前の場面に残った課題の聞き直しが後ろの場面に割り込み、gh の hook を先に使う・ログや数がずれる、で落ちる。
# そこで dispatcher・merge・settle を打つ前に、検査が戻した時刻（$due）のほかを 2999 年へ送る。聞き直させたい場面は、
# mpoll・watch_due でその課題だけ $due にする。初めて見る課題（時刻が無い）はこれまでどおりすぐ聞く。
due=2000-01-01T00:00:00Z
freeze() {
    if [ -f "$mergerec" ]; then
        jq --arg d "$due" 'map_values(with_entries(if (.key == "polled" or .key == "approved") and .value != $d then .value = "2999-01-01T00:00:00Z" else . end))' \
            "$mergerec" > "$mergerec.new" && mv "$mergerec.new" "$mergerec"
    fi
    if [ -f "$settled" ]; then
        jq --arg d "$due" 'map_values(if .at and .at != $d then .at = "2999-01-01T00:00:00Z" else . end)' "$settled" > "$settled.new" && mv "$settled.new" "$settled"
    fi
}
pending() { jq -c --arg t "$1" --arg k "$2" '[.pending[] | select(.issue == $t and .kind == $k)] | last' "$state"; }
recorded_log=$tmp/state/andon/dispatcher/demo.recorded.jsonl   # 記録だけの通知（ADR-0010 決めたこと 2）
recorded() { if [ -f "$recorded_log" ]; then jq -cs --arg t "$1" --arg k "$2" '[.[] | select(.issue == $t and .kind == $k)] | last' "$recorded_log"; else echo null; fi; }
# 前の節の課題を退ける。dispatcher は巡ごとに、report.json のある doing・review の課題の数だけ andon issue merge・settle を子に起動する。
# 場面は課題を doing・review のまま残すので、節が進むと巡が 1 秒を超え、検査の時間の大半が前の節の課題の子になっていた（時計は
# freeze が止めるので、その子は何もしない）。park は、節の頭で doing・review の課題の report.json を report.json.parked へ移し、
# dispatcher にその課題を飛ばさせる。status は変えないので、並行の数・待ちの一覧・done の行から集める影響と結果は変わらない。
# 引数の課題（次の節が続けて使う $id）は退けない。退けた課題に後の場面が報告を書き直すと、ok が場面の名前で落とす（退けた所が誤り）
parked=$tmp/parked
park() {
    local t keep
    for t in $(kanban list --all --json | jq -r '.[] | select(.status == "doing" or .status == "review") | .id'); do
        for keep; do [ "$t" != "$keep" ] || continue 2; done
        [ -f "$L/issues/$t/library/report.json" ] || continue
        mv "$L/issues/$t/library/report.json" "$L/issues/$t/library/report.json.parked"
        echo "$t" >> "$parked"
    done
}
park_used() { # 退けた課題のうち、退けたあとに report.json を書かれたもの（後の場面が使った）を出す
    local t
    [ -f "$parked" ] || return 0
    while read -r t; do [ ! -e "$L/issues/$t/library/report.json" ] || echo "$t"; done < "$parked"
}

# ほかの andon dispatcher が .dispatcher.lock を持っていれば、巡を回さずに 0 で終わる（dispatcher.md §7.2 #1）
mkdir -p "$tmp/state/andon/dispatcher"
r=0; flock "$tmp/state/andon/dispatcher/.dispatcher.lock" "$andon" dispatcher run --once --project demo 2>"$tmp/g1" || r=$?
[ "$r" = 0 ] && grep -q 'ほかの andon dispatcher が動いている' "$tmp/g1" && [ ! -e "$state" ] || die "lock を持たれていても巡を回した: rc=$r $(cat "$tmp/g1")"
ok 'andon dispatcher は .dispatcher.lock をほかが持っていれば巡を回さずに終わる'

# Chief of Staff が課題を切る（t5 が予約キーを書く）。担当 t7 が worktree で作業し、PR 7 を出す
newtask() { # newtask <タイトル> <merge> → id。$(...) の中で呼ばれて set -e が効かないので、各行の失敗は die で止める（die の exit 1 が外の代入を落とす）
    local id; id=$(HC_TERMINAL_ID=t5 kanban add "$1" --profile claude --repo github.com/example/app) || die "newtask: kanban add が失敗した: $1"
    [ -n "$id" ] || die "newtask: kanban add が id を返さなかった: $1"
    HC_TERMINAL_ID=t5 kanban set "$id" review=on must_fix=major merge="$2" >/dev/null || die "newtask: kanban set（review・must_fix・merge）が失敗した: $id"
    git -C "$app" fetch -q origin || die "newtask: git fetch が失敗した: $id"
    git -C "$app" worktree add -q -b "demo/$id" "$ANDON_WORKSPACE/.worktrees/app/demo-$id" origin/main || die "newtask: git worktree add が失敗した: $id"
    HC_TERMINAL_ID=t5 kanban set "$id" "branch=demo/$id" "worktree=$ANDON_WORKSPACE/.worktrees/app/demo-$id" >/dev/null || die "newtask: kanban set（branch・worktree）が失敗した: $id"  # andon issue start の代わり
    (cd "$ANDON_WORKSPACE/.worktrees/app/demo-$id" && HC_TERMINAL_ID=t7 kanban start "$id" >/dev/null) || die "newtask: kanban start が失敗した: $id"
    echo "t7 $id" >> "$tmp/hc/live" || die "newtask: hc/live への追記が失敗した: $id"
    echo "$id"
}
work() { # work <id> <path>: 担当が commit して push し、PR 7 の事実をその head にする
    local wt=$ANDON_WORKSPACE/.worktrees/app/demo-$1
    mkdir -p "$wt/$(dirname "$2")"; echo "x$RANDOM" >> "$wt/$2"
    git -C "$wt" add -A; git -C "$wt" commit -qm "$2"; git -C "$wt" push -q origin "HEAD:demo/$1"
    head=$(git -C "$wt" rev-parse HEAD)
    jq -n --arg h "$head" --arg b "demo/$1" '{state:"OPEN",isDraft:false,headRefName:$b,headRefOid:$h,baseRefName:"main",
      mergeStateStatus:"CLEAN",author:{login:"plant-bot"},changedFiles:1,isCrossRepository:false}' > "$tmp/gh/view.json"
    jq -n --arg p "$2" '[[{filename:$p,additions:1,deletions:0}]]' > "$tmp/gh/files.json"
    printf '+++ b/%s\n+x\n' "$2" > "$tmp/gh/diff"
    rm -f "$tmp/gh/merged"
    gh_mark_work   # 場面の終わりの照らしが比べる PR の事実
}
restart() { (cd "$ANDON_WORKSPACE/.worktrees/app/demo-$1" && HC_TERMINAL_ID=t7 kanban start "$1" >/dev/null); }  # 直しが届いた担当
# 担当の報告は反論の段の行を持つ（gate がレビューを求める課題の1回目の review-request は、報告に「反論:」の行を求める）。
# レビュアーの課題があれば、最後の回を名指す変種の行も持つ（前の回に critical・major が返ったあとの頼み直しは、報告に「変種:」の行を求める）
as_worker() {
    local md=$'## Report\n反論: 自分で。疑い 0 件。' rv
    rv=$(kanban list --all --json | jq -r --arg p "$1" '[.[] | select(.parent == $p and (.profile // "" | endswith("-review")))] | last | .id // empty')
    [ -z "$rv" ] || md+=$'\n変種: '"$rv"' の指摘のうち直した 1 件。当てた変種 1 件。'
    (cd "$ANDON_WORKSPACE/.worktrees/app/demo-$1" && HC_TERMINAL_ID=t7 "$andon" issue "$2" "$1" "${@:3}" <<<"$md" >/dev/null)
}
review_by() { # review_by <レビュアーの id> <findings>: レビュアーが依頼書の示す置き場に findings.json を書いて review にする
    # 置き場は依頼書から読む（dispatcher の依頼書が kanban の外を指せば、gate は findings.json を読めず落ちる。A-0216）
    local f
    case $1 in ''|null) die "レビュアーの子課題が kanban に無い（直前の dispatcher の巡がレビュアーを起動しなかった）" ;; esac
    f=$(grep -o '`[^`]*/findings\.json`' "$L/issues/$1/brief.md" | tr -d '`' || true)
    [ "$(printf '%s\n' "$f" | grep -c .)" = 1 ] || die "レビュアーの依頼書に findings.json の置き場が1つでない: $f"
    mkdir -p "${f%/*}"
    jq -n --arg c "$head" --argjson f "$2" '{commit: $c, findings: $f}' > "$f"
    HC_TERMINAL_ID=t9 kanban review "$1" >/dev/null
}

# 照らし（gh_left）が当たる場合があることを、場面の前に変種ごとに見る（当たらない照らしは何も見ずに通る）。work が書いたのと同じ形の
# PR を手で置き、変種ごとに 1 か所だけ壊して照らしが 1 行出すこと、gh_reset で戻せば何も出さないことを見る。終わったら PR の事実を消す
gh_break() {
    case $1 in
        flag) touch "$tmp/gh/closed" ;;
        draft) jq '.isDraft = true' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json" ;;
        branch) jq '.headRefName = "demo/other"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json" ;;
        head) jq --arg h "$(printf 'f%.0s' $(seq 40))" '.headRefOid = $h' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json" ;;
        noview) rm "$tmp/gh/view.json" ;;
        norollup) rm "$tmp/gh/rollup.json" ;;
        rollup) checks IN_PROGRESS ;;
        files) echo '[[{"filename":"model/issue-map.txt","additions":1,"deletions":0}]]' > "$tmp/gh/files.json" ;;
        nofiles) rm "$tmp/gh/files.json" ;;
        extra) jq '.mergeable = "CONFLICTING"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json" ;;
        diff) : > "$tmp/gh/diff" ;;
        script) echo '# 場面が足した口' >> "$tmp/bin/gh" ;;
        path) mkdir -p "$tmp/shadow"; cp "$tmp/bin/gh" "$tmp/shadow/gh"; PATH="$tmp/shadow:$PATH" ;;
    esac
}
jq -n --argjson v "$gh_view0" --arg h "$(printf '0%.0s' $(seq 40))" '{headRefName: "demo/selftest", headRefOid: $h} + $v' > "$tmp/gh/view.json"
jq -n '[[{filename:"docs/a.md",additions:1,deletions:0}]]' > "$tmp/gh/files.json"; printf '+++ b/docs/a.md\n+x\n' > "$tmp/gh/diff"
gh_mark_work
[ -z "$(gh_left)" ] || die "前提: 照らしの自己確認の初めの形で、照らしが何か出した: $(gh_left)"
path0=$PATH; missed=; kept=
for v in flag draft branch head noview norollup rollup files nofiles diff extra script path; do
    gh_break "$v"
    [ -n "$(gh_left)" ] || missed="$missed $v"
    PATH=$path0; gh_reset
    [ -z "$(gh_left)" ] || kept="$kept $v"
done
[ -z "$missed" ] || die "照らしが変種（場面が答えを壊したまま終える形）を見ない:$missed"
[ -z "$kept" ] || die "gh_reset が変種を初めの形に戻さない:$kept"
rm -rf "$tmp/gh/view.json" "$tmp/gh/files.json" "$tmp/gh/diff" "$tmp/shadow" "$gh_work"
ok '照らしは、答えのファイルが残る・消える・PR の向き先や head や draft や checks や差分が替わる・偽の gh の台本が替わる・別の gh が前に置かれる、のどれでも場面の名前で落とし、gh_reset で戻る'

# 0. Chief of Staff の端末が生きていなくても（留守）kanban は回す（配る段だけ飛ばす。ADR-0017 決めたこと 8）。chief_of_staff が設定に無い kanban は飛ばす。
#    初めて見る kanban は通知の元を控えるだけだが、今の review_request は拾う
id=$(newtask '初めて見た kanban のレビュー依頼' person)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
kanban config set chief_of_staff= >/dev/null
dispatcher
[ ! -e "$state" ] && ! grep -qs '^run' "$tmp/hc/log" || die 'chief_of_staff が設定に無いのに回った'
kanban config set chief_of_staff=t5 >/dev/null
sed -i '/^t5 /d' "$tmp/hc/live"
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = 1 ] || die "留守の初めて見た kanban で済んでいない review_request を拾わない: $(grep ^run "$tmp/hc/log" || :)"
jq -e --arg k "$id@$head" '(.reviewers | length) == 1 and .reviewers[$k].started == true and .pending == [] and (.away.since | length) > 0 and .away.count == 0' "$state" >/dev/null && recorded "$id" review-requested | jq -e . >/dev/null ||
    die "初めて見た kanban で控え・通知が違う（report・ready を流した・留守を控えない）: $(jq -c '{reviewers, pending, away}' "$state")"
grep -q '留守（宛先 "t5"' "$tmp/dispatcher.log" || die '留守の1行がログに無い'
echo "t5 chief-of-staff" >> "$tmp/hc/live"
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = 1 ] || die '同じ review_request で二度起動した'
jq -e 'has("away") | not' "$state" >/dev/null || die "何も積まなかった留守を戻ったあとも控えに残した: $(jq -c .away "$state")"
ok 'chief_of_staff が設定に無ければ飛ばし、Chief of Staff の留守でも回して初めて見る kanban の済んでいない review_request は拾う（過去の report・ready は流さない）'

# 0c. 前のバージョンの控え（初めて見た kanban で控えただけの回）と、起動しなかった回を同じ commit で頼み直したとき
id=$(newtask '止まっていた間のレビュー依頼' person)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
HC_TERMINAL_ID=t5 kanban set "$id" review=off >/dev/null
HC_TERMINAL_ID=t5 kanban set "$id" review=on >/dev/null
as_worker "$id" review-request
HC_TERMINAL_ID=t5 kanban set "$id" review=off >/dev/null
runs=$(grep -c '^run' "$tmp/hc/log")
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die 'review が off なのに起動した'
jq -e --arg k "$id@$head" '.reviewers[$k].skipped | startswith("issue.yaml の review が off で、差分はレベル A")' "$state" >/dev/null || die "起動しなかった回を控えていない: $(jq -c --arg k "$id@$head" '.reviewers[$k]' "$state")"
HC_TERMINAL_ID=t5 kanban set "$id" review=on >/dev/null
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die '頼み直していないのに起動し直した'
as_worker "$id" review-request   # 同じ commit で頼み直す
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$((runs + 1))" ] || die '起動しなかった回を同じ commit で頼み直したのに拾わない'
rows=$(wc -l < "$L/log.jsonl")
! as_worker "$id" review-request 2>"$tmp/err" || die '起動した回のレビュアーが動いているのに、同じ commit の頼み直しを断らない'
grep -q "もう頼んである（$id-r1 が doing）" "$tmp/err" || die "断りの理由が違う: $(cat "$tmp/err")"
[ "$(wc -l < "$L/log.jsonl")" = "$rows" ] || die '断ったのに報告の行が増えた'
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$((runs + 1))" ] || die '起動した回を同じ commit で頼み直したら二重に起動した'
ok '同じ commit の出し直しは、前回が起動せずに終わっていれば拾い、起動してレビュアーが動いていれば review-request が断る（二重にも起動しない）'

# 0d. Chief of Staff が起き直してアドレスが変わると、前の Chief of Staff が書いた予約キーは照合が外れる。その間のレビュー依頼は見送るが、
#     新しい Chief of Staff が予約キーを書き直せば、担当が頼み直さなくても次の見回りで拾い直す
id=$(newtask '起き直しをまたぐレビュー依頼' person)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
kanban config set chief_of_staff=t6 >/dev/null
as_worker "$id" review-request
runs=$(grep -c '^run' "$tmp/hc/log")
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die '照合が外れているのに起動した'
jq -e --arg k "$id@$head" '.reviewers[$k] | (.skipped | test("最後に書いたのが Chief of Staff でない")) and .untrusted == true' "$state" >/dev/null ||
    die "照合で見送った回を控えていない: $(jq -c --arg k "$id@$head" '.reviewers[$k]' "$state")"
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die '照合が外れたままなのに起動し直した'
HC_TERMINAL_ID=t6 kanban set "$id" review=on must_fix=major merge=person >/dev/null   # 新しい Chief of Staff が同じ値で書き直す
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$((runs + 1))" ] || die '予約キーを書き直したのに、照合で見送ったレビュー依頼を拾い直さない'
jq -e --arg k "$id@$head" '.reviewers[$k].started == true' "$state" >/dev/null || die '拾い直した回を起動したと控えていない'
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$((runs + 1))" ] || die '拾い直した回を二重に起動した'
kanban config set chief_of_staff=t5 >/dev/null
HC_TERMINAL_ID=t5 kanban done "$id" >/dev/null   # あとの場面（1b のマージの影響）が数える動いている課題に残さない
ok 'Chief of Staff のアドレスが変わって照合で見送ったレビュー依頼は、予約キーを書き直せば担当の頼み直し無しに拾い直す'

# 0e. review: off で始めたコードの課題でも、差分がレベル B なら gate はレビューを求める。担当は Chief of Staff を待たずに頼め、
#     dispatcher は gate と同じ条件（差分のレベル）で決め直して起動する。review の値は Chief of Staff が書いた off のまま
id=$(newtask 'review: off のコードの課題' person)
HC_TERMINAL_ID=t5 kanban set "$id" review=off >/dev/null
work "$id" internal/issue/start_test.go
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request || die 'review: off でも差分がレベル B なのに review-request が断った'
grep -q 'review は off だが、差分がレベル B' "$L/issues/$id/report.md" || die "レビュー依頼の行に review: off で頼んだ理由が無い: $(sed -n 1,3p "$L/issues/$id/report.md")"
runs=$(grep -c '^run' "$tmp/hc/log")
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$((runs + 1))" ] || die "review: off で差分がレベル B のレビュー依頼で、レビュアーを起動しない: $(jq -c --arg k "$id@$head" '.reviewers[$k]' "$state")"
jq -e --arg k "$id@$head" '.reviewers[$k].started == true' "$state" >/dev/null || die '起動したと控えていない'
[ "$(kanban show "$id" --json | jq -r .issue.review)" = off ] || die 'review の値を書き換えた'
HC_TERMINAL_ID=t5 kanban done "$id" >/dev/null   # あとの場面が数える動いている課題に残さない
ok 'review: off でも差分がレベル B なら、担当がレビューを頼め、dispatcher が gate と同じ条件で決めてレビュアーを起動する（review は off のまま）'

# 0f. 積んだ課題（ADR-0067 決めたこと 9・受け入れ条件 10）: Chief of Staff の端末が stacked_on・stacked_base を書いた課題のレビュアーを起動するとき、
#     dispatcher は分かれ目をレビュアーの課題の review_base に書き（照合はこの書き手だけを信じる）、依頼書に分かれ目から読むよう書く
prv=$(HC_TERMINAL_ID=t5 kanban add '前の課題' --profile claude --repo github.com/example/app)
id=$(newtask '積んだ課題' auto)   # merge: auto（0g で、approve ならマージする課題でも前の PR 待ちはマージしないことを見る）
fork=$(git -C "$ANDON_WORKSPACE/.worktrees/app/demo-$id" rev-parse HEAD)
HC_TERMINAL_ID=t5 kanban set "$id" stacked_on="$prv" stacked_base="$fork" >/dev/null
work "$id" docs/a.md   # 条件表の検査（test -f docs/a.md）が 0g の gate で通るように
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
rev=$(kanban list --all --json | jq -r --arg p "$id" '.[] | select(.parent == $p) | .id')
[ -n "$rev" ] || die '積んだ課題のレビュアーの課題が無い'
[ "$(kanban show "$rev" --json | jq -r .issue.review_base)" = "$fork" ] || die "レビュアーの課題に review_base（分かれ目）が無い: $(kanban show "$rev" --json | jq -c .issue)"
jq -e --arg r "$rev" --arg b "$fork" 'select(.id == $r and .change.review_base == $b) | .by == "terminal:dispatcher"' "$L/log.jsonl" >/dev/null || die 'review_base を書いたのが dispatcher でない'
grep -qF "git diff $fork..$head" "$L/issues/$rev/brief.md" || die "積んだ課題のレビュアーの依頼書が分かれ目から読ませない: $(grep -n 差分 "$L/issues/$rev/brief.md")"
if grep -qF "gh pr diff https://github.com/example/app/pull/7" "$L/issues/$rev/brief.md"; then die '積んだ課題のレビュアーの依頼書が gh pr diff を読ませた'; fi
# 否定の確かめが当たる場合があることを同じ所で見る: 積んでいない課題（0e まで）の依頼書は gh pr diff を読ませる
#   plain が空でも here-string は空行を1つ渡し、grep -qv はその空行を選んで通るので、残った依頼書のパスを $(…) で受けて空でないことを見る
plain=$(grep -lF "gh pr diff https://github.com/example/app/pull/7" "$L"/issues/*-r1/brief.md || true)
others=$(grep -v "/$rev/" <<<"$plain" || true)
[ -n "$others" ] || die '積んでいない課題の依頼書にも gh pr diff が無い（否定の確かめが何も見ていない）'
ok '積んだ課題のレビュアーを起動するとき、dispatcher が分かれ目を review_base に書き、依頼書に git diff <分かれ目>..<commit> で読むよう書く'

# 0g. 前の PR 待ち（ADR-0067 決めたこと 8・受け入れ条件 15）: 積んだ課題の draft の PR（向き先は前の課題の branch）が review に入ると、
#     gate が behind を決め、dispatcher はマージも問いもせず、通知 gate（behind）を積んだ控えを保存する。片付けると、behind の記録を
#     含む結果の記録（outcome.json）が書ける。前の課題の branch が kanban に無い間は gate が判定できないが、問いにせず、記録の無い
#     behind の通知にする（オーナーに押せないマージの問いを出さない）
jq --arg b "demo/$prv" '.isDraft = true | .baseRefName = $b' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
review_by "$rev" '[]'
as_worker "$id" submit
dispatcher
[ ! -e "$L/issues/$id/library/gate/$head.json" ] && [ ! -e "$L/issues/$id/library/questions" ] || die '前の課題の branch が無いのに gate が記録を書いた・問いを出した'
pending "$id" gate | jq -e --arg p "$prv" '.detail.decision == "behind" and (.detail | has("record") | not)
  and .detail.reasons[0] == "前の課題 \($p) の PR がまだ main に入っていない" and (.detail.reasons[1] | startswith("gate が判定できない: "))' >/dev/null ||
    die "gate が判定できない積んだ課題の通知が、記録の無い behind でない: $(jq -c .pending "$state")"
jq -e --arg t "$id" --arg h "$head" '.[$t].decision == "behind" and .[$t].sha == $h' "$mergerec" >/dev/null || die "判定できない積んだ課題の merge の記録が behind・報告の commit でない: $(jq -c --arg t "$id" '.[$t]' "$mergerec")"
emit <(pending "$id" gate) notification-gate-behind-unread.json
# 記録の無い前の PR 待ちも、並行の枠では前の PR 待ちに数え、動いている課題に数えない（担当は手を止めている）
"$andon" waiting list --project demo --json >"$tmp/w0g.json" 2>"$tmp/w0g.err" || die "andon waiting list が落ちた: $(cat "$tmp/w0g.err")"
jq -e '.slots.behind == 1' "$tmp/w0g.json" >/dev/null || die "記録の無い前の PR 待ちを枠の前の PR 待ちに数えない: $(jq -c .slots "$tmp/w0g.json")"
jq --arg t "$id" '.pending |= map(select(.issue != $t or .kind != "gate"))' "$state" > "$state.new" && mv "$state.new" "$state"   # Chief of Staff に届いたことにする
# 前の課題の branch が kanban に書かれたら、gate が判定する（merge の記録の決めたことを消して、次の巡で回し直させる）
HC_TERMINAL_ID=t5 kanban set "$prv" "branch=demo/$prv" >/dev/null
jq --arg t "$id" 'del(.[$t])' "$mergerec" > "$mergerec.new" && mv "$mergerec.new" "$mergerec"
dispatcher
rec=$L/issues/$id/library/gate/$head.json
jq -e --arg p "$prv" '.decision == "behind" and .merged == false and .reasons[0] == "前の課題 \($p) の PR がまだ main に入っていない"' "$rec" >/dev/null ||
    die "積んだ課題の gate の記録が behind でない: $(cat "$rec" 2>/dev/null)"
! grep -qs "pr merge 7 .*--match-head-commit $head" "$tmp/gh/merges" || die '前の PR 待ちの PR（merge: auto）をマージした'
grep -q "pr merge 7 .*--match-head-commit $head" <<<"pr merge 7 --repo example/app --squash --match-head-commit $head" || die '上のマージの否定の grep が、マージの打ち方に当たらない'
[ ! -e "$L/issues/$id/library/questions" ] || die "前の PR 待ちでオーナーへの問いを出した: $(ls "$L/issues/$id/library/questions")"
kanban show "$id" --json | jq -e '.issue.status == "review"' >/dev/null || die '前の PR 待ちの課題が review でない'
pending "$id" gate | jq -e --arg r "$rec" '.detail.decision == "behind" and .detail.record == $r' >/dev/null ||
    die "通知 gate（behind）を控えの待ちに積んでいない: $(jq -c .pending "$state")"
emit <(pending "$id" gate) notification-gate-behind.json
jq --arg t "$id" '.pending |= map(select(.issue != $t or .kind != "gate"))' "$state" > "$state.new" && mv "$state.new" "$state"   # Chief of Staff に届いたことにする
HC_TERMINAL_ID=dispatcher kanban done "$rev" --force >/dev/null; HC_TERMINAL_ID=t5 kanban done "$id" --force >/dev/null; HC_TERMINAL_ID=t5 kanban done "$prv" --force >/dev/null
# PR の向き先を既定の branch に戻し、draft も外す（あとの場面のオーナーのマージは既定の branch へ。向き先が違うと片付けない。ADR-0067 決めたこと 15）
gh_reset
dispatcher
jq -e '[.gates[] | select(.decision == "behind")] | length == 1' "$L/issues/$id/library/outcome.json" >/dev/null ||
    die "behind の記録が残った課題の結果の記録が無い・behind が入らない: $(cat "$L/issues/$id/library/outcome.json" 2>/dev/null; tail -3 "$tmp/dispatcher.log")"
ok '積んだ課題の draft の PR は gate が behind（前の PR 待ち）を決め、マージも問いもせず、通知を積んだ控えを保存する。片付けると behind を含む結果の記録が書ける'

# 1. 一周: review-request → レビュアーを起動する → レビュー → ready → gate → マージ → finish。Chief of Staff は留守（端末が無い）でも回る（ADR-0017 決めたこと 8）
id=$(newtask 'docs を直す' auto)
sed -i '/^t5 /d' "$tmp/hc/live"
mark=$(wc -l < "$L/log.jsonl")
# 担当 t7 は andon issue start のラベルで App の課題の Space の tab にいる（ADR-0003）。レビュアーは同じ値を付ける
echo '{"address":"t7","state":"live","labels":{"issue":"'"$id"'","herdr.space":"andon-demo-'"$id"'","herdr.tab":"andon-demo-'"$id"'","where":"x / y"}}' > "$tmp/hc/term-t7.json"
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
rev=$(kanban list --all --json | jq -r --arg p "$id" '.[] | select(.parent == $p) | .id')
[ -n "$rev" ] || die 'レビュアーの課題が無い'
[ "$rev" = "$id-r1" ] || die "レビュアーの課題の id が <親>-r<回> でない: $rev"
raddr=$(jq -r --arg k "$id@$head" '.reviewers[$k].address' "$state")
kanban show "$rev" --json | jq -e --arg p "$id" --arg a "$raddr" '.issue.profile == "codex-review" and .issue.status == "doing" and .issue.agent == $a and ($a | startswith("t")) and .issue.parent == $p' >/dev/null ||
    die "レビュアーの課題の項目が違う: $(kanban show "$rev" --json)"
jq -e --arg r "$rev" 'select(.id == $r and has("change") and .change.add != null) | .by == "terminal:dispatcher"' "$L/log.jsonl" >/dev/null || die 'レビュアーの課題の作成が dispatcher でない'
rwt=$ANDON_WORKSPACE/.worktrees/app/demo-$id-r1
[ "$(git -C "$rwt" rev-parse HEAD)" = "$head" ] && wtl=$(git -C "$app" worktree list --porcelain) && grep -qx "worktree $rwt" <<<"$wtl" || die 'detached worktree が head に無い'
# kanban（$tmp/plant/projects/demo）はセルの git の中にあるが、レビュアーの課題の作業場所は detached worktree（branch は無い）
kanban show "$rev" --json | jq -e --arg w "$rwt" '.issue.worktree == $w and (.issue.branch // "") == ""' >/dev/null ||
    die "レビュアーの課題の worktree・branch が detached worktree でない（セルの本体を書いた）: $(kanban show "$rev" --json | jq -c '.issue | {worktree, branch}')"
grep -q "^run --json --bg --outlive-parent --no-notify --name demo-$(echo "$rev" | tr A-Z a-z) .*--cwd $L/issues/$rev codex-review" "$tmp/hc/log" || die "hc run の形が違う: $(grep ^run "$tmp/hc/log")"
# hc run より前に、レビュアーの課題の kanban に worktree が書いてある（端末の andon tools env が cwd でなく worktree を引く。ADR-0063 受け入れ条件 5）
[ "$(cat "$tmp/hc/wt-at-run-$rev" 2>/dev/null)" = "$rwt" ] || die "hc run の時にレビュアーの課題の kanban に worktree が無い: '$(cat "$tmp/hc/wt-at-run-$rev" 2>/dev/null)'"
grep -q "hc send t7 " "$L/issues/$rev/brief.md" && grep -q 'Chief of Staff・dispatcher へは送らない' "$L/issues/$rev/brief.md" || die 'レビュアーの依頼書に宛先（担当 t7）が無い'
grep -q "commit $head" "$L/issues/$rev/brief.md" && ! grep -q '## Report' "$L/issues/$rev/brief.md" || die 'レビュアーの依頼書に commit が無い・担当の報告が入った'
recorded "$id" review-requested | jq -e --arg r "$rev" '.detail == {round: 1, reviewer: "codex-review", reviewer_issue: $r}' >/dev/null || die '通知 review-requested を記録していない'
[ "$(pending "$id" review-requested)" = null ] || die '記録だけの review-requested を Chief of Staff への待ちに積んだ'
grep -q -- "--label issue=$rev " <<<"$(grep "^run " "$tmp/hc/log")" && ! grep -q -- '--label task=' <<<"$(grep "^run " "$tmp/hc/log")" ||
    die "レビュアーの端末のラベルが issue=<親>-r<回> でない（task= を書いた。ADR-0008）: $(grep ^run "$tmp/hc/log")"
recorded "$id" review-requested | jq -e 'has("issue") and (has("task") | not)' >/dev/null || die '通知のキーが issue でない'
jq -e --arg k "$id@$head" '.reviewers[$k] | has("issue") and has("reviewer_issue") and (has("task") | not)' "$state" >/dev/null || die "控えのキーが issue でない: $(jq -c --arg k "$id@$head" '.reviewers[$k]' "$state")"
emit <(recorded "$id" review-requested) notification-review-requested.json
grep -q -- "--label herdr.space=andon-demo-$id --label herdr.tab=andon-demo-$id --cwd " <<<"$(grep "^run " "$tmp/hc/log")" && ! grep -q 'where=' <<<"$(grep "^run " "$tmp/hc/log")" ||
    die "レビュアーに担当の herdr.space・herdr.tab が無い（where を写した）: $(grep ^run "$tmp/hc/log")"
grep -qx "get t7 --json" "$tmp/hc/log" || die '担当の端末を hc get --json で読んでいない'
rm "$tmp/hc/term-t7.json"
# 起動の記録（contract.md §18。ADR-0028 受け入れ条件 2）: レビュアーの課題に1件。repo は PR の head を読む detached worktree
lrec=$L/issues/$rev/library/launches.jsonl
[ "$(wc -l < "$lrec")" = 1 ] && jq -e --arg r "$rev" --arg a "$raddr" --arg h "$head" --arg w "$rwt" '.role == "reviewer" and .launch == "start" and .issue == $r
  and .profile == "codex-review" and .template == "codex-review" and .terminal == $a and .session == null and .repo == {name: "github.com/example/app", path: $w, commit: $h, dirty: false}' "$lrec" >/dev/null \
  || die "レビュアーの起動の記録: $(cat "$lrec" 2>/dev/null)"
emit "$lrec" launch-reviewer.json
ok "review_request でレビュアーを起動する（kanban add --parent・by terminal:dispatcher・detached worktree〈kanban の worktree もそれで、hc run の前に書く・branch 無し〉・hc run --no-notify・担当と同じ herdr.space・herdr.tab・依頼書の宛先は担当・起動の記録）"
runs=$(grep -c '^run' "$tmp/hc/log")
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die '同じ review_request で二度起動した'
ok '同じ review_request（issue と commit）で二度起動しない'

review_by "$rev" '[{"severity":"minor","file":"docs/a.md","line":1}]'
as_worker "$id" report --data '{"waived":[{"severity":"minor","file":"docs/a.md","line":1,"reason":"起きる条件が無い"}]}'
as_worker "$id" submit
dispatcher
rec=$L/issues/$id/library/gate/$head.json
jq -e '.decision == "approve" and .merged == true and .tier == "B"' "$rec" >/dev/null || die "gate の記録が approve・merged でない: $(cat "$rec")"
grep -qx "pr merge 7 --repo example/app --squash --match-head-commit $head" "$tmp/gh/merges" || die 'マージの打ち方が違う'
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null || die '課題が done でない'
kanban show "$rev" --json | jq -e '.issue.status == "done"' >/dev/null || die 'レビュアーの課題が done でない'
[ ! -e "$ANDON_WORKSPACE/.worktrees/app/demo-$id" ] && [ ! -e "$rwt" ] || die 'worktree が残った'
! git -C "$app" show-ref --verify --quiet "refs/heads/demo/$id" || die 'origin/main に入った branch が残った'
! grep -q " $id\$\| $rev\$" "$tmp/hc/live" || die '端末が残った'
recorded "$id" gate | jq -e --arg r "$rec" '.detail == {decision: "approve", reasons: [], record: $r}' >/dev/null || die '通知 `gate`（merge: auto の approve）を記録していない'
recorded "$id" merged | jq -e --arg h "$head" '.detail == {pr: "https://github.com/example/app/pull/7", sha: $h}' >/dev/null || die '通知 merged を記録していない'
jq -e --arg t "$id" '[.pending[] | select(.issue == $t and (.kind == "gate" or .kind == "merged" or .kind == "review"))] == []' "$state" >/dev/null &&
    jq -e --arg t "$id" '(.[$t].approved // "") == ""' "$mergerec" >/dev/null ||
    die "記録だけの review・gate・merged を待ちに積んだ・マージしたのに approve の待ちを残した: $(jq -c .pending "$state") $(cat "$mergerec")"
recorded "$id-r1" report | jq -e . >/dev/null && [ "$(pending "$id-r1" report)" = null ] || die 'レビュアーの課題の report を記録だけにしていない'
emit <(recorded "$id" gate) notification-gate.json
emit <(recorded "$id" merged) notification-merged.json
emit "$rec" gate-record-merged.json
gh_scene '一周のマージ'   # 1 の 2 つ目の ok・1b・1c は、このマージ（PR 7 が MERGED）を見る。1c の終わりの gh_reset で戻す
ok 'review に入ったら gate を回し、approve ＋ merge: auto ＋ 委譲 B でマージ（squash・head を固定）して finish（レビュアーと worktree も）'
emit "$L/log.jsonl" ledger-log.jsonl   # 本物の kanban の CLI が書いた行（tests/schema.sh が1行ずつ schema/ledger/log.v3 に通す）
tail -n +"$((mark + 1))" "$L/log.jsonl" | jq -e -s 'all(.by != "terminal:t5")' >/dev/null || die 'Chief of Staff が kanban に書いた'
[ ! -e "$tmp/hc/sent" ] || die "誰かに hc send した: $(cat "$tmp/hc/sent")"
ok 'その間 Chief of Staff（t5）は留守で、kanban に1行も書いていない・誰にも hc send していない'
echo "t5 chief-of-staff" >> "$tmp/hc/live"

# 1b. マージのあと（done の行）、同じ repo の動いている課題への影響を andon issue impact で1回だけ集めて知らせる
# 0・0c の課題は同じ docs/a.md を別の行で足した branch（doing）なので、ぶつかり・重なる。判断は Chief of Staff（通知だけ）
merged_id=$id
old0=$(kanban list --json | jq -r '.[] | select(.title == "初めて見た kanban のレビュー依頼") | .id')
echo "入力: docs/a.md を読む" >> "$L/issues/$old0/brief.md"
nsent() { if [ -e "$tmp/hc/sent" ]; then wc -l < "$tmp/hc/sent"; else echo 0; fi; }
sent0=$(nsent)
dispatcher
pending "$merged_id" impact | jq -e --arg h "$head" --arg o "$old0" '.detail.pr == "https://github.com/example/app/pull/7" and .detail.sha == $h
  and .detail.reserve_update == false and (.detail.issues | length) == 2 and all(.detail.issues[]; .conflict == true and .overlap == ["docs/a.md"])
  and ([.detail.issues[] | select(.issue == $o) | .brief_refs] == [["docs/a.md"]])' >/dev/null ||
    die "通知 impact が無い・形が違う: $(pending "$merged_id" impact)"
emit <(pending "$merged_id" impact) notification-impact.json
jq -e '(.impact // {}) | length == 0' "$state" >/dev/null || die "済んだ impact が控えに残った: $(jq -c .impact "$state")"
[ "$(nsent)" = "$sent0" ] || die '影響を見て dispatcher が担当に hc send した（判断と依頼は Chief of Staff）'
# 同じ課題・同じ kind の通知は置き換わって数が変わらないので、消してから届かないことを見る
jq --arg t "$merged_id" '.pending |= map(select(.issue != $t or .kind != "impact"))' "$state" > "$state.new" && mv "$state.new" "$state"
dispatcher
[ "$(pending "$merged_id" impact)" = null ] || die "同じマージの影響を二度知らせた: $(pending "$merged_id" impact)"
ok 'マージで done になったら andon issue impact を1回打ち、ぶつかる・重なる・依頼書が指す動いている課題を通知 impact にする（担当には送らない）'
# 1c. 影響を集められない（gh が落ちる）ときは次の見回りで打ち直し、3 回で諦めて Chief of Staff に error の impact を積む
jq --arg m "$merged_id" '.impact = {($m): 0}' "$state" > "$state.new" && mv "$state.new" "$state"
touch "$tmp/gh/impactfail"
dispatcher; dispatcher
jq -e --arg m "$merged_id" '.impact[$m] == 2' "$state" >/dev/null || die "失敗の回数を控えていない: $(jq -c .impact "$state")"
[ "$(pending "$merged_id" impact)" = null ] || die "3 回の前に諦めた: $(pending "$merged_id" impact)"
dispatcher
pending "$merged_id" impact | jq -e '.detail.pr == "https://github.com/example/app/pull/7" and (.detail.error | contains("3 回打って失敗")) and (.detail | has("issues") | not)' >/dev/null ||
    die "諦めたのに Chief of Staff に知らせない: $(pending "$merged_id" impact)"
jq -e '(.impact // {}) | length == 0' "$state" >/dev/null || die '諦めたあとも控えに残った'
emit <(pending "$merged_id" impact) notification-impact-error.json
gh_reset
ok '影響を集められなければ次の見回りで打ち直し、3 回で諦めて Chief of Staff に error の impact を積む（ログだけにしない）'

# corrections.json の置き場と Chief of Staff の片付け（1d-1 からあとの節が使う）
cj() { echo "$L/issues/$1/library/corrections.json"; }
cos_done() { HC_TERMINAL_ID=t5 kanban done "$1" >/dev/null; }   # Chief of Staff が片付ける（done の行）
# 1d-1（推奨と違う答え → answer）と 1d-2b（インラインのレビューコメントだけの PR → pr）は Go のテスト
# （internal/dispatcher の TestCorrectionsGlueAnswer・TestCorrectionsGlueInline）が見る
# 1d-2c. 報告より後の commit が、main を取り込んだ merge commit（親 2 つ）と親 1 つの 1 本ずつ → human_commits は親 1 つの 1 本だけ（ADR-0058 決めたこと 7）
id=$(newtask '見出しを揃える' person)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
mc=$(printf 'e%.0s' {1..40}); oc=$(printf 'b%.0s' {1..40})
jq --arg m "$mc" --arg o "$oc" '{state: "MERGED", commits: [{oid: .headRefOid, messageHeadline: "x"}, {oid: $m, messageHeadline: "Merge branch main"}, {oid: $o, messageHeadline: "オーナーが直した"}], comments: [], reviews: []}' \
    "$tmp/gh/view.json" > "$tmp/gh/prc.json"
mkdir -p "$tmp/gh/commits"
jq -n --arg h "$head" '{parents: [{sha: $h}, {sha: "0000000000000000000000000000000000000000"}], files: [{filename: "docs/adr/README.md"}]}' > "$tmp/gh/commits/$mc.json"
jq -n --arg m "$mc" '{parents: [{sha: $m}], files: [{filename: "docs/b.md"}]}' > "$tmp/gh/commits/$oc.json"
cos_done "$id"; dispatcher
jq -e --arg o "$oc" '.corrections == [{kind: "pr", comments: [], human_commits: [{sha: $o, headline: "オーナーが直した", files: ["docs/b.md"]}]}]' "$(cj "$id")" >/dev/null ||
    die "merge commit を外し、親 1 つの commit だけを human_commits にしていない: $(cat "$(cj "$id")" 2>/dev/null)"
rm -r "$tmp/gh/prc.json" "$tmp/gh/commits"
ok '報告より後の merge commit（親 2 つ）はオーナーの commit に数えず、親 1 つの commit だけを human_commits に書く'
# 1d-3（must_fix 以上の waived がマージされたら override）は Go のテスト（TestCorrectionsGlueOverride）が見る
# 1d-4. gh が落ちたら書かず、次の見回りで1回だけ打ち直す。それも落ちたら書かずに通知 corrections を積む
id=$(newtask '表を足す' person)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
touch "$tmp/gh/prcfail"
cos_done "$id"; dispatcher
[ ! -e "$(cj "$id")" ] || die 'gh が落ちたのに corrections.json を書いた（集めていないのに「無かった」にした）'
jq -e --arg m "$id" '.corrections[$m] == 1' "$state" >/dev/null || die "失敗の回数を控えていない: $(jq -c .corrections "$state")"
rm "$tmp/gh/prcfail"; dispatcher
jq -e '.corrections == []' "$(cj "$id")" >/dev/null || die '次の見回りで打ち直していない'
rm "$(cj "$id")"
jq --arg m "$id" '.corrections = {($m): 0}' "$state" > "$state.new" && mv "$state.new" "$state"
touch "$tmp/gh/prcfail"; dispatcher; dispatcher
[ ! -e "$(cj "$id")" ] || die '2 回とも落ちたのに書いた'
pending "$id" corrections | jq -e '.detail.error | contains("2 回打って失敗")' >/dev/null || die "諦めたのに Chief of Staff に知らせない: $(pending "$id" corrections)"
jq -e '(.corrections // {}) | length == 0' "$state" >/dev/null || die '諦めたあとも控えに残った'
emit <(pending "$id" corrections) notification-corrections.json
rm "$tmp/gh/prcfail"
ok 'gh が落ちたら書かずに次の見回りで1回だけ打ち直し、それも落ちたら書かずに Chief of Staff に通知 corrections を積む'

# 2. fix は担当へ hc send（Must fix が残る）
id=$(newtask '説明を足す' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
rev=$(kanban list --all --json | jq -r --arg p "$id" '.[] | select(.parent == $p) | .id')
review_by "$rev" '[{"severity":"major","file":"docs/a.md","line":1}]'
as_worker "$id" submit
dispatcher
grep -q "^t7	\[gate\] $id（説明を足す）: gate が fix を返した。理由: Must fix 以上が 1 件" "$tmp/hc/sent" || die "fix が担当に届いていない: $(cat "$tmp/hc/sent" 2>/dev/null)"
[ ! -e "$tmp/gh/merged" ] && kanban show "$id" --json | jq -e '.issue.status == "review"' >/dev/null || die 'fix なのにマージした・片付けた'
recorded "$id" gate | jq -e '.detail.decision == "fix"' >/dev/null && [ "$(pending "$id" gate)" = null ] || die 'gate: fix を記録だけにしていない'
dispatcher
[ "$(grep -c "	\[gate\] $id（" "$tmp/hc/sent")" = 1 ] || die '同じ review 入りで二度 gate を回した'
ok 'fix は理由を担当（issue.yaml の agent）へ hc send し、同じ review 入りでは二度回さない'

# 3. needs_human は問い（from: gate）。レベル C は委譲 merge B の外
restart "$id"
work "$id" package/gate.json
as_worker "$id" report
as_worker "$id" review-request
dispatcher
rev=$(kanban list --all --json | jq -r --arg p "$id" '[.[] | select(.parent == $p)] | last | .id')
[ "$rev" = "$id-r2" ] || die "2 回目のレビュアーの課題の id が $id-r2 でない: $rev"
kanban list --all --json | jq -e '[.[].id | select(test("^D-[0-9]+$")) | ltrimstr("D-") | tonumber] | sort == [range(1; length + 1)]' >/dev/null &&
  kanban list --all --json | jq -e 'all(.[]; (.id | test("^D-[0-9]{4}(-r[1-9][0-9]*)?$")) and ((.id | test("-r")) == (.profile == "codex-review")))' >/dev/null ||
    die "レビュアーの課題が通し番号を使った・id の形が違う: $(kanban list --all --json | jq -c 'map([.id, .profile])')"
review_by "$rev" '[]'
as_worker "$id" submit
dispatcher
q=$L/issues/$id/library/questions/1.json
jq -e '.from == "gate" and .kind == "line" and (.facts | any(contains("delegation: merge=B < tier C"))) and .options[0].pick == true' "$q" >/dev/null || die "問いが無い・形が違う: $(cat "$q" 2>/dev/null)"
kanban questions --json 2>/dev/null | jq -e --arg t "$id" 'any(.[]; .id == $t)' >/dev/null || { kq=$(kanban questions) && grep -q "$id" <<<"$kq"; } || die 'kanban に問いが無い'
pending "$id" asked | jq -e '.detail.n == 1 and .detail.kind == "line"' >/dev/null || die '通知 asked が無い'
[ ! -e "$tmp/gh/merged" ] || die 'needs_human なのにマージした'
emit "$q" question-gate.json
emit <(pending "$id" asked) notification-asked.json
ok 'needs_human は問い（from: gate・kind line）を kanban に出し、マージしない'
ok 'レビュアーの課題の id は <親>-r<回>（1 回目 r1・2 回目 r2）で、通し番号を使わない'

# 3b. andon issue merge は2回打っても同じ結果（同じ review 入りでは gate も問いも通知も1回だけ）。
#     記録が無くなっても、その review 入りのあとの gate の記録を引き継ぎ、問いを出し直さない（ADR-0017 受け入れ条件 7）
mrun() { freeze; HC_TERMINAL_ID=dispatcher "$andon" issue merge "$1"; }
lost_merge_record() { # lost_merge_record <id>: merge の記録を消してその課題に andon issue merge を打ち、ほかの課題の記録は戻す（あとの場面の数に入れない）
    # dispatcher の巡では、記録を作り直すのは最初に打つ課題なので、場面の課題に直に打つ（下の 3b と同じ）
    cp "$mergerec" "$tmp/merge.bak"
    rm "$mergerec"
    mrun "$1" > "$tmp/merge.out"
    jq -s --arg t "$1" '(.[0] | del(.[$t])) + .[1]' "$tmp/merge.bak" "$mergerec" > "$tmp/merge.new" && mv "$tmp/merge.new" "$mergerec"
}
posted=$(grep -c '^status' "$tmp/gh/posted")
mrun "$id" | jq -e --arg t "$id" '.issue == $t and .state == "skip" and .notify == []' >/dev/null || die "2 回目の merge が何かをした: $(mrun "$id")"
jq -e --arg t "$id" '.[$t].decision == "needs_human" and .[$t].row > 0' "$mergerec" >/dev/null || die "merge の記録に決めたことが無い: $(cat "$mergerec")"
cp "$mergerec" "$tmp/merge.bak"
rm "$mergerec"
mrun "$id" | jq -e '.state == "skip" and .notify == []' >/dev/null || die '記録が無くなったら、gate の記録を引き継がずに回し直した'
jq -e --arg t "$id" '.[$t].decision == "needs_human"' "$mergerec" >/dev/null || die "gate の記録から決めたことを引き継いでいない: $(cat "$mergerec")"
[ ! -e "$L/issues/$id/library/questions/2.json" ] && [ "$(grep -c '^status' "$tmp/gh/posted")" = "$posted" ] || die '2 回目の merge で問い・PR への書き込みを出し直した'
cp "$tmp/merge.bak" "$mergerec"
ok 'andon issue merge を2回打っても、同じ review 入りでは gate・問い・通知は1回だけ。記録が無くなっても、gate の記録を引き継いで問いを出し直さない'

# 4. merge: person は approve でも止まる（通知 `gate` だけ）
id=$(newtask 'オーナーがマージする' person)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
rev=$(kanban list --all --json | jq -r --arg p "$id" '.[] | select(.parent == $p) | .id')
review_by "$rev" '[]'
as_worker "$id" submit
dispatcher
pending "$id" gate | jq -e '.detail.decision == "approve"' >/dev/null || die '通知 `gate` が無い'
[ ! -e "$tmp/gh/merged" ] && kanban show "$id" --json | jq -e '.issue.status == "review"' >/dev/null || die 'merge: person なのにマージした'
ok 'merge: person は approve でもマージせず、通知 `gate` で止まる（オーナーがマージする）'

park "$id"   # 前の節の課題を退ける（4 の $id は 6 が片付ける）
# 自分の確かめ: park が課題を退け、退けた課題に report.json が戻ると park_used が出す（ok の守りが何も見ずに通らない）
t=$(sed -n 1p "$parked"); [ -n "$t" ] && [ "$t" != "$id" ] || die "park が前の節の課題を退けていない: ${t:-無し}"
cp "$L/issues/$t/library/report.json.parked" "$L/issues/$t/library/report.json"
[ "$(park_used)" = "$t" ] || die "park_used が報告を書き直した課題を出さない: $(park_used)"
rm "$L/issues/$t/library/report.json"
# 4a. gate が approve か needs_human を決めたあと、review のうちに PR に push された（head が動いた）。merge は決めたあとも、
#     課題ごとに1分に1回だけ PR の head を聞き、判定した head と違えば前の head の gate の問いを閉じて、今の head で gate を回し直す。
#     report.json の commit は前の head のままなので、回し直した gate は fix を返して担当へ送る。gate の見ていない head はマージしない（dispatcher.md §5 の P6a）
mpoll() { # mpoll <id>: その課題だけ、次の merge で PR の head を聞かせる（ほかの課題の polled は先へ送り、聞かせない）
    jq --arg t "$1" --arg d "$due" 'with_entries(if .value.polled then .value.polled = (if .key == $t then $d else "2999-01-01T00:00:00Z" end) else . end)' "$mergerec" > "$mergerec.new" && mv "$mergerec.new" "$mergerec"
}
hv() { jq -r --arg t "$1" '.[$t] | "\(.decision) \(.sha)"' "$mergerec"; }
polls() { grep -cx 'poll 7' "$tmp/gh/reads" || true; }   # merge が PR の head を聞いた回数（偽の gh が読みの種類を reads に足す）
to_gate() { # to_gate <id> <path>: 担当が commit・PR・レビュー（指摘なし）・ready まで進め、dispatcher が gate を回す
    work "$1" "$2"
    as_worker "$1" report --pr https://github.com/example/app/pull/7
    as_worker "$1" review-request
    dispatcher
    review_by "$(kanban list --all --json | jq -r --arg p "$1" '[.[] | select(.parent == $p)] | last | .id')" '[]'
    as_worker "$1" submit
    dispatcher
}
# merge: person の approve（オーナーのマージを待つ間）
pa=$(newtask 'approve のあとに push される' person)
to_gate "$pa" docs/a.md; old=$head
[ "$(hv "$pa")" = "approve $old" ] || die "前提: gate が approve を決めていない: $(hv "$pa")"
jq -e --arg t "$pa" '.[$t].polled | test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T")' "$mergerec" >/dev/null || die "決めたときに polled を書いていない: $(cat "$mergerec")"
work "$pa" docs/z.md   # 担当かオーナーが review のうちに push した（checks は通る）
n=$(polls)
mrun "$pa" | jq -e '.state == "skip" and .notify == []' >/dev/null || die '1分たたないうちに回し直した'
[ "$(polls)" = "$n" ] && [ "$(hv "$pa")" = "approve $old" ] || die "1分たたないうちに PR の head を GitHub に聞いた: $(( $(polls) - n )) 回"
mpoll "$pa"; : > "$tmp/dispatcher.log"; dispatcher
[ "$(polls)" = $((n + 1)) ] || die "PR の head を聞いた回数が1回でない: $(( $(polls) - n )) 回"
grep -q "$pa の PR https://github.com/example/app/pull/7 の head が gate の判定（approve）のあとに動いた（${old:0:12} → ${head:0:12}）。gate を回し直す" "$tmp/dispatcher.log" ||
    die "回し直しをログに書いていない: $(grep "$pa" "$tmp/dispatcher.log")"
[ "$(hv "$pa")" = "fix $head" ] && [ -e "$L/issues/$pa/library/gate/$head.json" ] || die "今の head で gate を回し直していない: $(hv "$pa")"
grep -q "^t7	\[gate\] $pa（.*）: gate が fix を返した。理由: .*report.json の commit が PR の head と違う" "$tmp/hc/sent" || die "回し直した gate の fix が担当に届いていない: $(grep "$pa" "$tmp/hc/sent")"
mpoll "$pa"; n=$(polls); dispatcher
[ "$(polls)" = "$n" ] || die 'fix を決めたあとも PR の head を聞いた（担当が ready し直す）'
ok 'merge: person の approve のあとに PR の head が動いたら、1分に1回だけ聞いて気づき、今の head で gate を回し直す（report.json と違うので fix を担当へ）'
# merge: auto の needs_human（gate の問いが開いている）
pn=$(newtask 'needs_human のあとに push される' auto)
to_gate "$pn" package/gate.json; old=$head
q=$L/issues/$pn/library/questions/1.json
[ "$(hv "$pn")" = "needs_human $old" ] && jq -e '.from == "gate"' "$q" >/dev/null || die "前提: needs_human の問いが無い: $(hv "$pn")"
merges=$(cat "$tmp/gh/merges" 2>/dev/null | wc -l)
work "$pn" docs/z.md
mpoll "$pn"; : > "$tmp/dispatcher.log"; dispatcher
[ "$(hv "$pn")" = "fix $head" ] || die "needs_human のあとに head が動いても回し直していない: $(hv "$pn")"
kanban questions --json | jq -e --arg t "$pn" 'all(.[]; .id != $t)' >/dev/null || die "前の head の gate の問いが閉じていない: $(kanban questions --json | jq -c --arg t "$pn" 'map(select(.id == $t))')"
# 問いは head が動いたのを見た時でなく、gate が今の head で決めた時に閉じる（取り込みの形の head なら引き継いで閉じない。ADR-0068 決めたこと 8）
grep -q "PR の head が動いた（${old:0:12} → ${head:0:12}）。gate が今の head で決め直した" "$L/issues/$pn/questions.yaml" || die "gate の問いに head が動いたことを答えていない: $(cat "$L/issues/$pn/questions.yaml")"
[ ! -e "$L/issues/$pn/library/questions/2.json" ] || die '回し直した gate が fix なのに問いを出した'
[ "$(cat "$tmp/gh/merges" 2>/dev/null | wc -l)" = "$merges" ] && [ ! -e "$tmp/gh/merged" ] || die 'merge: auto の課題を gate の見ていない head でマージした'
ok 'merge: auto の needs_human のあとに PR の head が動いたら、前の head の gate の問いを閉じて回し直し、見ていない head はマージしない'
# needs_human の問いが開いたまま、Chief of Staff が rebase を頼み、担当が doing に戻って新しい head を出した（review の外で head が動いた）。
# ready は前の head についての gate の問いを数えずに review にし、gate が今の head で決めたときにその問いを閉じる（答えに前と今の head）
pb=$(newtask 'needs_human のあとに rebase する' auto)
to_gate "$pb" package/gate.json; old=$head
[ "$(hv "$pb")" = "needs_human $old" ] && jq -e '.from == "gate"' "$L/issues/$pb/library/questions/1.json" >/dev/null || die "前提: needs_human の問いが無い: $(hv "$pb")"
restart "$pb"
work "$pb" package/gate.json
as_worker "$pb" report --pr https://github.com/example/app/pull/7
as_worker "$pb" review-request
dispatcher
review_by "$(kanban list --all --json | jq -r --arg p "$pb" '[.[] | select(.parent == $p)] | last | .id')" '[]'
as_worker "$pb" submit || die 'rebase のあとの ready が、前の head についての gate の問いで断った'
kanban show "$pb" --json | jq -e '.issue.status == "review"' >/dev/null || die 'rebase のあとの ready が review にしていない'
dispatcher
[ "$(hv "$pb")" = "needs_human $head" ] || die "今の head で gate を回していない: $(hv "$pb")"
kanban show "$pb" --json | jq -e '.questions[0].status == "received"' >/dev/null || die "前の head の gate の問いが閉じていない: $(kanban show "$pb" --json | jq -c '.questions')"
grep -q "PR の head が動いた（${old:0:12} → ${head:0:12}）。gate が今の head で決め直した" "$L/issues/$pb/questions.yaml" || die '前の head の gate の問いに、閉じた理由を答えていない'
# 事実の行の頭の語は andon issue gate が決める（RecordFact）。ここは今の head の記録を指す「gate の記録 <パス>」の行があることを見る
jq -e --arg p "$L/issues/$pb/library/gate/$head.json" '.from == "gate" and (.facts | any(startswith("gate の記録 ") and endswith(" " + $p)))' "$L/issues/$pb/library/questions/2.json" >/dev/null ||
    die '今の head の gate の問いを出していない'
kanban show "$pb" --json | jq -e '.questions[1].status == "open"' >/dev/null || die '今の head の gate の問いまで閉じた'
jq -se --arg t "$pb" '[.[] | select(.id == $t and .change.status == "review")] | last | .change.forced == [1]' "$L/log.jsonl" >/dev/null ||
    die 'ready が数えずに押し切った問いの番号を log.jsonl に残していない'
# gate が決めたときに閉じ損ねた前の head の問い（閉じる前にオーナーが答えた）は、merge が次に打たれたときに、オーナーの答えを残して受け取る
HC_TERMINAL_ID=dispatcher kanban ask "$pb" 'マージするか' --kind line >/dev/null
# 事実の行は 2026-11-20 までの語で書いた古い問いの形（読む側は古い語も受ける。ADR-0040 決めたこと 7）
jq -n --arg r "ゲートの記録 $L/issues/$pb/library/gate/$old.json" '{kind: "line", question: "マージするか", facts: [$r],
  options: [{label: "オーナーが PR を読んでマージする", pick: true}, {label: "担当に直させる"}], from: "gate"}' > "$L/issues/$pb/library/questions/3.json"
HC_TERMINAL_ID=t5 kanban answer "$pb#3" 'オーナーの答え' >/dev/null
mrun "$pb" >/dev/null
kanban show "$pb" --json | jq -e '.questions[2] | .status == "received" and .answer == "オーナーの答え"' >/dev/null ||
    die "閉じ損ねた前の head の問いを、次の merge で閉じ直していない: $(kanban show "$pb" --json | jq -c '.questions[2]')"
kanban show "$pb" --json | jq -e '.questions[1].status == "open"' >/dev/null || die '閉じ直すときに今の head の gate の問いまで閉じた'
# 後の検査の見回りがこの課題の PR の head を聞かないよう、fix で終える（needs_human のままだと1分ごとに聞き直す）
work "$pb" docs/z.md; mpoll "$pb"; dispatcher
[ "$(hv "$pb")" = "fix $head" ] || die "後始末: fix で終わっていない: $(hv "$pb")"
ok 'needs_human の問いが開いたまま rebase した担当は、前の head の問いを数えずに ready でき、gate が今の head で決めたときにその問いを閉じる'
# ADR-0068 受け入れ条件 6: needs_human の問いが開いたまま、GitHub の側で PR の branch に main が取り込まれた（取り込みの形の head）。
# merge は head が動いたのに気づいて gate を回し直し、gate は前と同じ needs_human を引き継ぐ（記録に carried_from）。gate の問いは
# 報告の commit を指したまま閉じず、新しい問いも、Chief of Staff への通知も、PR へのコメントも出ない。判断待ちの一覧に行が残る
pc=$(newtask 'needs_human のあとに main を取り込まれる' auto)
to_gate "$pc" package/gate.json; old=$head
[ "$(hv "$pc")" = "needs_human $old" ] && jq -e '.from == "gate"' "$L/issues/$pc/library/questions/1.json" >/dev/null || die "前提: needs_human の問いが無い: $(hv "$pc")"
# 通知 gate は判定で行き先が違う。needs_human は記録だけ（追記だけのファイル）なので行の数で見る。届ける判定は待ちに積まれ、同じ課題・同じ kind の
# 通知は置き換わって数が変わらないので、待ちの通知 gate を消してから届かないことを見る
ngate() { if [ -f "$recorded_log" ]; then jq -s --arg t "$1" '[.[] | select(.issue == $t and .kind == "gate")] | length' "$recorded_log"; else echo 0; fi; }
recorded "$pc" gate | jq -e '.detail.decision == "needs_human"' >/dev/null || die "前提: needs_human の通知 gate が記録だけに無い: $(recorded "$pc" gate)"
rgates=$(ngate "$pc")
jq --arg t "$pc" '.pending |= map(select(.issue != $t or .kind != "gate"))' "$state" > "$state.new" && mv "$state.new" "$state"
comments=$(grep -c '^comment$' "$tmp/gh/posted" || true)
git clone -q "$tmp/origin" "$tmp/upd-$pc"   # GitHub の側（担当の worktree は取ってこない）
echo m > "$tmp/upd-$pc/main-$pc.md"; git -C "$tmp/upd-$pc" add -A; git -C "$tmp/upd-$pc" commit -qm '別の PR'; git -C "$tmp/upd-$pc" push -q origin HEAD:main
git -C "$tmp/upd-$pc" checkout -q -b pr "origin/demo/$pc"; git -C "$tmp/upd-$pc" merge -q --no-edit main; git -C "$tmp/upd-$pc" push -q origin "HEAD:demo/$pc"
head=$(git -C "$tmp/upd-$pc" rev-parse HEAD); rm -rf "$tmp/upd-$pc"
gh_scene '取り込みの形の head'
jq --arg h "$head" '.headRefOid = $h' "$tmp/gh/view.json" > "$tmp/view.new" && mv "$tmp/view.new" "$tmp/gh/view.json"
mpoll "$pc"; : > "$tmp/dispatcher.log"; dispatcher
[ "$(hv "$pc")" = "needs_human $head" ] || die "取り込みの形の head で gate を回し直していない: $(hv "$pc")"
jq -e --arg o "$old" '.carried_from == $o and .review.state == "current"' "$L/issues/$pc/library/gate/$head.json" >/dev/null ||
    die "取り込みの形の head で前の判定とレビューを引き継いでいない: $(jq -c '{carried_from, review, reasons}' "$L/issues/$pc/library/gate/$head.json")"
kanban show "$pc" --json | jq -e '[.questions[] | select(.status != "received")] | length == 1' >/dev/null ||
    die "取り込みの形の head で gate の問いを閉じた: $(kanban show "$pc" --json | jq -c .questions)"
[ ! -e "$L/issues/$pc/library/questions/2.json" ] || die '取り込みの形の head で新しい問いを出した'
[ "$(pending "$pc" gate)" = null ] && [ "$(ngate "$pc")" = "$rgates" ] ||
    die "取り込みの形の head で通知 gate を足した: 待ち $(pending "$pc" gate)・記録だけ $(recorded "$pc" gate)"
[ "$(grep -c '^comment$' "$tmp/gh/posted" || true)" = "$comments" ] || die '取り込みの形の head で PR にコメントを書いた'
grep -q "$pc の gate は取り込みの形の head ${head:0:12} で前の判定（needs_human）を引き継いだ" "$tmp/dispatcher.log" || die "引き継いだことをログに書いていない: $(grep "$pc" "$tmp/dispatcher.log")"
"$andon" waiting list --project demo --json >"$tmp/wc.json" 2>"$tmp/wc.err" || die "andon waiting list が落ちた: $(cat "$tmp/wc.err")"
jq -e --arg t "$pc" 'any(.items[]; .id == $t and .question == "\($t)#1")' "$tmp/wc.json" >/dev/null || die "判断待ちの一覧から行が消えた: $(jq -c '[.items[] | {kind, id, question}]' "$tmp/wc.json")"
# 引き継いだあとに止めて外すと、止めで閉じた問いの代わりに、同じ head で問いを出し直す（引き継いだ判定でも、問いが 1 つも無い
# needs_human にしない）
pcwhy=$(HC_TERMINAL_ID=t5 kanban add '取り込んだ課題を止めた理由' --profile claude --repo github.com/example/app)
HC_TERMINAL_ID=t5 "$andon" issue hold "$pc" "$pcwhy" >/dev/null || die '止める口が落ちた'
mpoll "$pc"; dispatcher
kanban show "$pc" --json | jq -e '.questions[0].status == "received"' >/dev/null || die "止めたのに引き継いだ gate の問いを閉じない: $(kanban show "$pc" --json | jq -c .questions)"
HC_TERMINAL_ID=t5 "$andon" issue unhold "$pc" >/dev/null
mpoll "$pc"; dispatcher
[ "$(hv "$pc")" = "needs_human $head" ] || die "外したあと同じ head で回し直していない: $(hv "$pc")"
kanban show "$pc" --json | jq -e '[.questions[] | select(.status != "received")] | length == 1' >/dev/null ||
    die "止めを外したあと、引き継いだ判定で問いを出し直さない（問いの無い needs_human）: $(kanban show "$pc" --json | jq -c .questions)"
jq -e '.from == "gate"' "$L/issues/$pc/library/questions/2.json" >/dev/null || die '出し直した問いが gate の問いでない'
jq -e --arg o "$old" '.carried_from == $o' "$L/issues/$pc/library/gate/$head.json" >/dev/null ||
    die "前提: 外したあとの gate が判定を引き継いでいない（引き継いだ判定で問いを出し直すかを見ていない）: $(jq -c '{carried_from, reasons}' "$L/issues/$pc/library/gate/$head.json")"
# 受け入れ条件 7 のふつうの commit: 形に合わないので、前の問いを閉じて差し戻す（後の検査の見回りがこの PR の head を聞かないよう、fix で終える）
git -C "$ANDON_WORKSPACE/.worktrees/app/demo-$pc" pull -q --ff-only origin "demo/$pc"   # 担当が取り込みを受けてから足す
work "$pc" docs/z.md; gh_reset; mpoll "$pc"; dispatcher
[ "$(hv "$pc")" = "fix $head" ] || die "ふつうの commit で差し戻していない: $(hv "$pc")"
kanban show "$pc" --json | jq -e 'all(.questions[]; .status == "received")' >/dev/null || die "ふつうの commit で前の問いを閉じていない: $(kanban show "$pc" --json | jq -c .questions)"
HC_TERMINAL_ID=t5 kanban done "$pcwhy" >/dev/null
ok 'needs_human のあとに main を取り込まれた head は、gate が前の判定とレビューを引き継ぎ、問いを閉じず・出し直さず・通知もコメントも足さず、判断待ちの一覧に残す。止めて外すと問いを出し直す。ふつうの commit は問いを閉じて差し戻す（ADR-0068 受け入れ条件 6・7）'
# ADR-0068 受け入れ条件 9: 取り込んだ head で checks が落ちると、gate が差し戻し、担当へ届く文に git pull --ff-only の 1 文が入る。
# 担当が取り込みを受けて直したあとの gate の問いに、予約のあとに検査が落ちたことの 1 文が入る
pd=$(newtask '取り込んだ head の検査が落ちる' person)
to_gate "$pd" package/gate.json; old=$head
[ "$(hv "$pd")" = "needs_human $old" ] || die "前提: needs_human を決めていない: $(hv "$pd")"
jq -e '.facts | index("予約のあと、main を取り込んだ検査が落ちたので担当が直した") | not' "$L/issues/$pd/library/questions/1.json" >/dev/null || die '取り込みの無い課題の問いに予約のあとの 1 文がある'
git clone -q "$tmp/origin" "$tmp/upd-$pd"   # GitHub の側で main を取り込む
echo m > "$tmp/upd-$pd/main-$pd.md"; git -C "$tmp/upd-$pd" add -A; git -C "$tmp/upd-$pd" commit -qm '別の PR'; git -C "$tmp/upd-$pd" push -q origin HEAD:main
git -C "$tmp/upd-$pd" checkout -q -b pr "origin/demo/$pd"; git -C "$tmp/upd-$pd" merge -q --no-edit main; git -C "$tmp/upd-$pd" push -q origin "HEAD:demo/$pd"
head=$(git -C "$tmp/upd-$pd" rev-parse HEAD); rm -rf "$tmp/upd-$pd"
gh_scene '取り込んだ head の検査が落ちる'
jq --arg h "$head" '.headRefOid = $h' "$tmp/gh/view.json" > "$tmp/view.new" && mv "$tmp/view.new" "$tmp/gh/view.json"
checks COMPLETED FAILURE
mpoll "$pd"; dispatcher
[ "$(hv "$pd")" = "fix $head" ] || die "取り込んだ head の checks が落ちても差し戻していない: $(hv "$pd")"
grep -q "^t7	\[gate\] $pd（.*）: gate が fix を返した。.*直す前に git pull --ff-only で branch の先を受ける。" "$tmp/hc/sent" ||
    die "取り込んだ head の差し戻しの文に git pull --ff-only の 1 文が無い: $(grep "$pd" "$tmp/hc/sent")"
checks COMPLETED SUCCESS
restart "$pd"
git -C "$ANDON_WORKSPACE/.worktrees/app/demo-$pd" pull -q --ff-only origin "demo/$pd"   # 担当が取り込みを受けてから直す
to_gate "$pd" package/gate.json
[ "$(hv "$pd")" = "needs_human $head" ] || die "直したあと needs_human を決めていない: $(hv "$pd")"
qn=$(ls "$L/issues/$pd/library/questions" | sort -n | tail -n 1)
jq -e '.from == "gate" and .facts[0] == "予約のあと、main を取り込んだ検査が落ちたので担当が直した"' "$L/issues/$pd/library/questions/$qn" >/dev/null ||
    die "直したあとの gate の問いに予約のあとの 1 文が無い: $(cat "$L/issues/$pd/library/questions/$qn")"
work "$pd" docs/z.md; gh_reset; mpoll "$pd"; dispatcher   # 後の検査の見回りがこの PR の head を聞かないよう、fix で終える
[ "$(hv "$pd")" = "fix $head" ] || die "後始末: fix で終わっていない: $(hv "$pd")"
ok '取り込んだ head の checks が落ちると担当へ返し、文に git pull --ff-only の 1 文が入る。直したあとの gate の問いに予約のあとに検査が落ちた 1 文が入る（ADR-0068 受け入れ条件 9）'
# ADR-0068 受け入れ条件 3: 仕組みが働く repo（ruleset が base の最新と印 andon/gate を求める）で gate が通した review の課題は、
# 通した時に既定ブランチが進んでいなくても（base_ahead が 0）、オーナーが ruleset を戻して働かない repo に変わると、次の巡で同じ head のまま gate が回し直される
# （古い base を今の守りで見て、担当へ返す）。ruleset が今のままの間と、回し直したあとは回し直さない
jq -n '[{type: "required_status_checks", parameters: {strict_required_status_checks_policy: true,
  required_status_checks: [{context: "tests"}, {context: "go"}, {context: "andon/gate"}]}}]' > "$tmp/gh/rules.json"
pr8=$(newtask '働く repo で古い base のまま通る' person)
to_gate "$pr8" docs/a.md
[ "$(hv "$pr8")" = "approve $head" ] || die "前提: 働く repo で gate が approve を決めていない: $(hv "$pr8")"
jq -e '.reserve_update == true and .base_ahead == 0' "$L/issues/$pr8/library/gate/$head.json" >/dev/null || die "前提: 記録に reserve_update・base_ahead が無い: $(cat "$L/issues/$pr8/library/gate/$head.json")"
# 通したあとに main が検査の置き場を変えた（働く repo の間は Chief of Staff が rebase を頼まないので、PR は古い base のまま残る）
echo '{"ahead_by":3,"files":[{"filename":"tests/x.sh","previous_filename":null}]}' > "$tmp/gh/compare.json"
mpoll "$pr8"; : > "$tmp/dispatcher.log"; dispatcher
[ "$(hv "$pr8")" = "approve $head" ] || die "ruleset が今のままなのに回し直した: $(hv "$pr8")"
! grep -q "$pr8 の gate の判定.*働かない repo に変わった" "$tmp/dispatcher.log" || die "働く repo のまま回し直しをログに書いた"
# 既定の branch か ruleset が読めない巡（権限・404・形が違う）は、働かない repo に変わったと読まず、回し直さない（次に聞く巡で聞き直す）。
# 読みが揺れるたびに同じ head で gate を回し直さない
for unread in branchfail rulesfail shape; do
    case $unread in
        branchfail) echo 'HTTP 404: Not Found (https://api.github.com/repos/example/app)' > "$tmp/gh/branchfail"; why='既定の branch が読めない: ' ;;
        rulesfail) echo 'HTTP 403: Resource not accessible by integration' > "$tmp/gh/rulesfail"; why='ruleset が読めない: ' ;;
        shape) mv "$tmp/gh/rules.json" "$tmp/gh/rules.keep"; echo '{"message":"Not Found"}' > "$tmp/gh/rules.json"; why='ruleset の規則が読めない（配列でない）' ;;
    esac
    mpoll "$pr8"; : > "$tmp/dispatcher.log"; sent8=$(nsent); dispatcher
    [ "$(hv "$pr8")" = "approve $head" ] || die "読めない巡（$unread）で gate を回し直した: $(hv "$pr8")"
    [ "$(nsent)" = "$sent8" ] || die "読めない巡（$unread）で担当に直しを送った: $(tail -n +$((sent8 + 1)) "$tmp/hc/sent")"
    grep -qF "$pr8 の仕組みが働く repo かを確かめられない（$why" "$tmp/dispatcher.log" ||
        die "読めない巡（$unread）を聞き直すとログに書いていない: $(grep "$pr8" "$tmp/dispatcher.log")"
    ! grep -q "$pr8 の gate の判定.*gate を回し直す" "$tmp/dispatcher.log" || die "読めない巡（$unread）の回し直しをログに書いた"
    rm -f "$tmp/gh/branchfail" "$tmp/gh/rulesfail"
    if [ -f "$tmp/gh/rules.keep" ]; then mv "$tmp/gh/rules.keep" "$tmp/gh/rules.json"; fi
done
rm "$tmp/gh/rules.json"   # オーナーが ruleset を戻した
# PR が open でない（閉じた・マージされた）間は回し直さない（担当に直しを送らない。片付けの道に任せる）
jq '.state = "CLOSED"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
mpoll "$pr8"; : > "$tmp/dispatcher.log"; sent8=$(nsent); dispatcher
[ "$(hv "$pr8")" = "approve $head" ] || die "閉じた PR の gate を回し直した: $(hv "$pr8")"
[ "$(nsent)" = "$sent8" ] || die "閉じた PR の担当に直しを送った: $(tail -n +$((sent8 + 1)) "$tmp/hc/sent")"
! grep -q "$pr8 の gate の判定.*gate を回し直す" "$tmp/dispatcher.log" || die '閉じた PR の回し直しをログに書いた'
jq '.state = "OPEN"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
mpoll "$pr8"; : > "$tmp/dispatcher.log"; dispatcher
grep -q "$pr8 の gate の判定（approve）は、仕組みが働く repo として古い base を見ずに決めた（既定ブランチは分かれ目から進んでいなかった）が、repo が働かない repo に変わった（ruleset が base の最新も印 andon/gate も求めていない）。gate を回し直す" "$tmp/dispatcher.log" ||
    die "回し直しをログに書いていない: $(grep "$pr8" "$tmp/dispatcher.log")"
[ "$(hv "$pr8")" = "fix $head" ] || die "働かない repo に変わっても回し直していない: $(hv "$pr8")"
jq -e '(has("reserve_update") | not) and .base_ahead == 3 and (.reasons[0] | startswith("base が古い: "))' "$L/issues/$pr8/library/gate/$head.json" >/dev/null ||
    die "回し直した gate が古い base を返していない: $(jq -c '{reasons, reserve_update, base_ahead}' "$L/issues/$pr8/library/gate/$head.json")"
grep -q "^t7	\[gate\] $pr8（.*）: gate が fix を返した。理由: base が古い" "$tmp/hc/sent" || die "回し直した gate の fix が担当に届いていない: $(grep "$pr8" "$tmp/hc/sent")"
mpoll "$pr8"; n=$(polls); dispatcher
[ "$(polls)" = "$n" ] && [ "$(hv "$pr8")" = "fix $head" ] || die '回し直して fix を決めたあとも PR を聞いた'
rm "$tmp/gh/compare.json"
ok '仕組みが働く repo で通した課題は、通したあとに main が検査の置き場を変えていると、repo が働かない repo に変わると次の巡で gate が回し直されて担当へ返る（今のままの間は回し直さない）'

park "$id"
# 4b. オーナーが GitHub でマージした（merge: person・needs_human）。dispatcher は review の課題の PR を1分に1回だけ見て、MERGED なら
#     gate の問い（from: gate。重なったものも）を「オーナーがマージした」と閉じ、andon issue finish し、通知 merged（by: person）を積む。
#     次の巡で影響（impact）とオーナーの手直し（corrections）も dispatcher がマージしたときと同じ道で拾う。dispatcher.md §2.7
watch_due() { # watch_due <id>: その課題だけ、次の見回りで GitHub に聞く（ほかの review の課題は聞かない）
    [ -f "$settled" ] || return 0
    jq --arg t "$1" --arg d "$due" 'with_entries(.value.at = (if .key == $t then $d else "2999-01-01T00:00:00Z" end))' "$settled" > "$settled.new" && mv "$settled.new" "$settled"
}
person_merges() { git -C "$tmp/origin" update-ref refs/heads/main "$head"; echo "$head" > "$tmp/gh/merged"; }
hm=$(newtask 'オーナーがマージする課題' person)
work "$hm" package/gate.json
as_worker "$hm" report --pr https://github.com/example/app/pull/7
as_worker "$hm" review-request
dispatcher
review_by "$(kanban list --all --json | jq -r --arg p "$hm" '[.[] | select(.parent == $p)] | last | .id')" '[]'
as_worker "$hm" submit
dispatcher
jq -e '.from == "gate"' "$L/issues/$hm/library/questions/1.json" >/dev/null || die '前提: needs_human の問いが無い'
HC_TERMINAL_ID=dispatcher "$andon" issue ask "$hm" - >/dev/null <<<'{"kind":"irreversible","question":"重なった gate の問い","options":[{"label":"オーナーが見る","pick":true},{"label":"x"}],"from":"gate"}'
HC_TERMINAL_ID=t5 kanban answer "$hm#2" 'オーナーが見る' >/dev/null   # answered のまま（received でない）
n=$(wc -l < "$tmp/gh/states")
watch_due "$hm"; dispatcher; dispatcher
[ "$(wc -l < "$tmp/gh/states")" = $((n + 1)) ] || die "1分たたないうちに同じ PR を GitHub に聞き直した: $(( $(wc -l < "$tmp/gh/states") - n )) 回"
kanban show "$hm" --json | jq -e '.issue.status == "review"' >/dev/null || die 'OPEN の PR の課題を片付けた'
merges=$(cat "$tmp/gh/merges" 2>/dev/null | wc -l)
person_merges
sed -i '/^t5 /d' "$tmp/hc/live"   # オーナーのマージは Chief of Staff の留守でも拾う（ADR-0017 決めたこと 8）
watch_due "$hm"; dispatcher
echo "t5 chief-of-staff" >> "$tmp/hc/live"
kanban show "$hm" --json | jq -e '.issue.status == "done"' >/dev/null || die "留守の間にオーナーがマージしたのに片付けない: $(tail -3 "$tmp/dispatcher.log")"
kanban questions --json | jq -e --arg t "$hm" 'all(.[]; .id != $t)' >/dev/null || die "gate の問いが閉じていない: $(kanban questions --json | jq -c --arg t "$hm" 'map(select(.id == $t))')"
grep -q 'オーナーがマージした（https://github.com/example/app/pull/7）' "$L/issues/$hm/questions.yaml" || die 'gate の問いに「オーナーがマージした」と記録していない'
recorded "$hm" merged | jq -e --arg h "$head" '.detail == {pr: "https://github.com/example/app/pull/7", sha: $h, by: "person"}' >/dev/null && [ "$(pending "$hm" merged)" = null ] ||
    die "通知 merged（by: person）を記録だけにしていない: $(recorded "$hm" merged)"
[ "$(cat "$tmp/gh/merges" 2>/dev/null | wc -l)" = "$merges" ] || die 'オーナーがマージする課題に gh pr merge を打った'
jq -e --arg t "$hm" 'has($t) | not' "$settled" >/dev/null || die '片付けたあとも settle の記録に残った'
jq -e 'has("watch") | not' "$state" >/dev/null || die 'dispatcher の控えにオーナーのマージの項目がある（settle の記録に持つ）'
emit <(recorded "$hm" merged) notification-merged-person.json
dispatcher
jq -e --arg t "$hm" '((.impact // {}) | has($t) | not) and ((.corrections // {}) | has($t) | not)' "$state" >/dev/null || die "オーナーのマージのあと impact・corrections を拾っていない: $(jq -c '{impact, corrections}' "$state")"
[ -e "$(cj "$hm")" ] || die 'オーナーのマージのあと corrections.json を書いていない'
gh_reset
ok 'オーナーが GitHub でマージしたら（Chief of Staff の留守でも）、次の見回りで gate の問い（重なったものも）を閉じて finish し、通知 merged（by: person）・impact・corrections を同じ道で回す。PR は1分に1回だけ見る'

# 4c. オーナーがマージしたが、gate の外の問い（担当の ask）が開いている → 片付けずに知らせる（1回）。問いが閉じたら次の巡で片付ける
hm=$(newtask '問いが残る課題' person)
work "$hm" docs/a.md
as_worker "$hm" report --pr https://github.com/example/app/pull/7
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$hm" && HC_TERMINAL_ID=t7 "$andon" issue ask "$hm" - >/dev/null <<<'{"kind":"users","question":"どちらにする","options":[{"label":"A","pick":true},{"label":"B"}],"from":"issue"}')
# 入口の守り（ready・kanban review）を通らずに問いを残して review に入った課題として、--force で直に打つ
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$hm" && HC_TERMINAL_ID=t7 kanban review "$hm" --force >/dev/null)
HC_TERMINAL_ID=t5 kanban set "$hm" review=off >/dev/null
dispatcher
person_merges
watch_due "$hm"; dispatcher
kanban show "$hm" --json | jq -e '.issue.status == "review"' >/dev/null || die 'gate の外の問いが開いているのに片付けた'
pending "$hm" merged | jq -e --arg q "$hm#1" '.detail.by == "person" and (.detail.held | contains($q))' >/dev/null || die "片付けない理由を知らせていない: $(pending "$hm" merged)"
emit <(pending "$hm" merged) notification-merged-held.json
jq --arg t "$hm" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
n=$(wc -l < "$tmp/gh/states"); dispatcher
[ "$(pending "$hm" merged)" = null ] || die '同じ理由で二度知らせた'
[ "$(wc -l < "$tmp/gh/states")" = "$n" ] || die 'MERGED と分かった PR を GitHub に聞き直した'
HC_TERMINAL_ID=t5 kanban answer "$hm#1" A >/dev/null; HC_TERMINAL_ID=t7 kanban received "$hm#1" >/dev/null
dispatcher
kanban show "$hm" --json | jq -e '.issue.status == "done"' >/dev/null || die "問いが閉じたのに片付けない: $(tail -3 "$tmp/dispatcher.log")"
recorded "$hm" merged | jq -e '.detail.by == "person" and (.detail | has("held") | not)' >/dev/null || die "片付けた通知を記録していない: $(recorded "$hm" merged)"
gh_reset
ok 'オーナーがマージしても gate の外の問いが開いていれば片付けずに1回だけ知らせ、問いが閉じたら次の巡で片付ける（GitHub には聞き直さない）'

# 4d. PR がマージされずに閉じた → 片付けず、通知 closed を閉じるたびに1回。閉じた PR も1分に1回聞き直し、
#     オーナーが開き直してマージしたら片付ける（dispatcher.md §2.7）
hm=$(newtask '閉じた PR の課題' person)
work "$hm" docs/a.md
as_worker "$hm" report --pr https://github.com/example/app/pull/7
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$hm" && HC_TERMINAL_ID=t7 kanban review "$hm" >/dev/null)
HC_TERMINAL_ID=t5 kanban set "$hm" review=off >/dev/null
dispatcher
touch "$tmp/gh/closed"
watch_due "$hm"; dispatcher
kanban show "$hm" --json | jq -e '.issue.status == "review"' >/dev/null || die '閉じた PR の課題を片付けた'
pending "$hm" closed | jq -e '.detail == {pr: "https://github.com/example/app/pull/7"}' >/dev/null || die "通知 closed が無い: $(pending "$hm" closed)"
emit <(pending "$hm" closed) notification-closed.json
jq --arg t "$hm" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
n=$(wc -l < "$tmp/gh/states"); dispatcher; dispatcher
[ "$(wc -l < "$tmp/gh/states")" = "$n" ] || die "1分たたないうちに閉じた PR を聞き直した: $(( $(wc -l < "$tmp/gh/states") - n )) 回"
watch_due "$hm"; dispatcher
[ "$(wc -l < "$tmp/gh/states")" = $((n + 1)) ] || die "1分たっても閉じた PR を聞き直さない: $(( $(wc -l < "$tmp/gh/states") - n )) 回"
[ "$(pending "$hm" closed)" = null ] || die '閉じたままの PR を二度知らせた'
rm "$tmp/gh/closed"   # オーナーが開き直した
watch_due "$hm"; dispatcher
jq -e --arg t "$hm" '.[$t].state // "" | . == ""' "$settled" >/dev/null || die "開き直した PR を CLOSED のまま記録している: $(cat "$settled")"
touch "$tmp/gh/closed"; watch_due "$hm"; dispatcher   # また閉じた
pending "$hm" closed | jq -e '.detail == {pr: "https://github.com/example/app/pull/7"}' >/dev/null || die "開き直したあと閉じたのに知らせない: $(pending "$hm" closed)"
jq --arg t "$hm" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
rm "$tmp/gh/closed"; person_merges   # 開き直してマージした
watch_due "$hm"; dispatcher
kanban show "$hm" --json | jq -e '.issue.status == "done"' >/dev/null || die "閉じた PR を開き直してマージしたのに片付けない: $(grep "$hm" "$tmp/dispatcher.log" | tail -3)"
recorded "$hm" merged | jq -e --arg h "$head" '.detail == {pr: "https://github.com/example/app/pull/7", sha: $h, by: "person"}' >/dev/null || die "通知 merged（by: person）を記録していない: $(recorded "$hm" merged)"
jq -e --arg t "$hm" 'has($t) | not' "$settled" >/dev/null || die "片付けたあとも settle の記録に残った: $(cat "$settled")"
rm -f "$tmp/gh/merged"   # 後の節は PR 7 を OPEN から使う
ok 'PR がマージされずに閉じたら片付けず、通知 closed を閉じるたびに1回積む。閉じた PR も1分に1回聞き直し、開き直してマージしたら片付ける'

# 4d-2. merge: auto の課題を、dispatcher の gh pr merge の直前にオーナーが同じ head でマージした → gh pr merge は失敗するが、
#     読み直して MERGED・head が gate と同じなら問い（irreversible の誤報）を出さず、オーナーがマージしたときの道（§2.7）で片付ける
hm=$(newtask 'オーナーが先にマージする' auto)
work "$hm" docs/a.md
as_worker "$hm" report --pr https://github.com/example/app/pull/7
as_worker "$hm" review-request
dispatcher
review_by "$hm-r1" '[]'
as_worker "$hm" submit
touch "$tmp/gh/race"; watch_due "$hm"   # doing のうちに聞いた分は待たせない（ほかの課題は聞かない）
merges=$(wc -l < "$tmp/gh/merges"); n=$(wc -l < "$tmp/gh/states")
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = $((merges + 1)) ] || die '前提: gh pr merge を打っていない'
kanban show "$hm" --json | jq -e '.issue.status == "done"' >/dev/null || die "オーナーが先にマージしたのに片付けない: $(tail -3 "$tmp/dispatcher.log")"
! grep -q " $hm をマージしない" "$tmp/dispatcher.log" && [ "$(pending "$hm" asked)" = null ] && [ "$(recorded "$hm" asked)" = null ] || die "オーナーが先にマージしただけで問いを出した: $(grep "$hm" "$tmp/dispatcher.log" | tail -3)"
jq -e '.decision == "approve" and (.merged // false) == false' "$L/issues/$hm/library/gate/$head.json" >/dev/null || die "オーナーのマージなのに gate の記録に merged を書いた: $(cat "$L/issues/$hm/library/gate/$head.json")"
recorded "$hm" merged | jq -e --arg h "$head" '.detail == {pr: "https://github.com/example/app/pull/7", sha: $h, by: "person"}' >/dev/null || die "通知 merged（by: person）を記録していない: $(recorded "$hm" merged)"
jq -e --arg t "$hm" '[.pending[] | select(.issue == $t and (.kind == "asked" or .kind == "merged"))] == []' "$state" >/dev/null && jq -e --arg t "$hm" '(.[$t].approved // "") == ""' "$mergerec" >/dev/null ||
    die "問い・merged を待ちに積んだ・approve の待ちを残した: $(jq -c .pending "$state") $(cat "$mergerec")"
jq -e --arg t "$hm" 'has($t) | not' "$settled" >/dev/null || die "片付けたあとも settle の記録に残った: $(cat "$settled")"
[ "$(wc -l < "$tmp/gh/states")" = $((n + 2)) ] || die "読み直しと settle のほかに同じ PR を聞いた: $(( $(wc -l < "$tmp/gh/states") - n )) 回"
gh_reset
ok 'merge: auto でもオーナーが先に同じ head でマージしていれば、gh pr merge の失敗を問いにせず §2.7 の道で片付ける（gate の記録の merged は書かない）'

# 4d-3. merge: auto の gh pr merge は通ったが、そのあとの読み直し（gh pr view --json state,mergeCommit）が一時に落ちた →
#     問い（「MERGED にならない」の誤報）を出さず、読み直して MERGED を確かめ、dispatcher がマージしたときの道で片付ける
hm=$(newtask 'マージのあとの読み直しが一時に落ちる' auto)
work "$hm" docs/a.md
as_worker "$hm" report --pr https://github.com/example/app/pull/7
as_worker "$hm" review-request
dispatcher
review_by "$hm-r1" '[]'
as_worker "$hm" submit
echo 'HTTP 502: Bad Gateway' > "$tmp/gh/viewfail"; watch_due "$hm"
dispatcher
[ ! -e "$tmp/gh/viewfail" ] && [ -e "$tmp/gh/merged" ] || die "前提: マージして読み直しを打っていない: $(grep "$hm" "$tmp/dispatcher.log" | tail -3)"
! grep -q " $hm をマージしない" "$tmp/dispatcher.log" && [ ! -e "$L/issues/$hm/library/questions" ] && [ "$(pending "$hm" asked)" = null ] ||
    die "マージのあとの読み直しが一時に落ちただけで問いを出した: $(grep "$hm" "$tmp/dispatcher.log" | tail -3)"
kanban show "$hm" --json | jq -e '.issue.status == "done"' >/dev/null || die "読み直しが一時に落ちたあと片付けない: $(grep "$hm" "$tmp/dispatcher.log" | tail -3)"
jq -e '.decision == "approve" and .merged == true' "$L/issues/$hm/library/gate/$head.json" >/dev/null || die "gate の記録に merged を書いていない: $(cat "$L/issues/$hm/library/gate/$head.json")"
recorded "$hm" merged | jq -e --arg h "$head" '.detail == {pr: "https://github.com/example/app/pull/7", sha: $h}' >/dev/null || die "通知 merged（dispatcher のマージ）を記録していない: $(recorded "$hm" merged)"
gh_reset
ok 'merge: auto のマージのあと読み直しが一時に落ちても問いにせず、読み直して MERGED を確かめてから片付ける'

# 4d-4. 4d-2 と同じにオーナーが先にマージしていて、gh pr merge の失敗のあとの読み直しが一時に落ちた → 読み直して MERGED・同じ head を
#     確かめ、問いを出さずオーナーがマージしたときの道（§2.7）で片付ける
hm=$(newtask 'オーナーが先にマージして読み直しが一時に落ちる' auto)
work "$hm" docs/a.md
as_worker "$hm" report --pr https://github.com/example/app/pull/7
as_worker "$hm" review-request
dispatcher
review_by "$hm-r1" '[]'
as_worker "$hm" submit
touch "$tmp/gh/race"; echo 'HTTP 502: Bad Gateway' > "$tmp/gh/rereadfail"; watch_due "$hm"
dispatcher
[ ! -e "$tmp/gh/race" ] && [ ! -e "$tmp/gh/rereadfail" ] || die "前提: gh pr merge の失敗のあとの読み直しを打っていない: $(grep "$hm" "$tmp/dispatcher.log" | tail -3)"
! grep -q " $hm をマージしない" "$tmp/dispatcher.log" && [ ! -e "$L/issues/$hm/library/questions" ] && [ "$(pending "$hm" asked)" = null ] ||
    die "gh pr merge の失敗のあとの読み直しが一時に落ちただけで問いを出した: $(grep "$hm" "$tmp/dispatcher.log" | tail -3)"
kanban show "$hm" --json | jq -e '.issue.status == "done"' >/dev/null || die "読み直しが一時に落ちたあと片付けない: $(grep "$hm" "$tmp/dispatcher.log" | tail -3)"
recorded "$hm" merged | jq -e --arg h "$head" '.detail == {pr: "https://github.com/example/app/pull/7", sha: $h, by: "person"}' >/dev/null || die "通知 merged（by: person）を記録していない: $(recorded "$hm" merged)"
gh_reset
ok 'gh pr merge の失敗のあとの読み直しが一時に落ちても、読み直して MERGED・同じ head を確かめ、問いにせず §2.7 の道で片付ける'

# merge: auto でマージしたあと、受け取られていない担当の問いで finish が断られても、片付けかけ（review のまま worktree・端末が消える）を残さない
# （A-0002・A-0001 の repro-b3）。finish は何も消さずに止まり、dispatcher は「片付けに失敗した」を問いにする
qa=$(newtask '問いを残したまま通る' auto)
qwt=$ANDON_WORKSPACE/.worktrees/app/demo-$qa
work "$qa" docs/a.md
(cd "$qwt" && HC_TERMINAL_ID=t7 "$andon" issue ask "$qa" - <<<'{"kind":"users","question":"どちらにするか","options":[{"label":"A","pick":true},{"label":"B"}],"from":"issue"}' >/dev/null)
as_worker "$qa" report --pr https://github.com/example/app/pull/7
as_worker "$qa" review-request
dispatcher
review_by "$qa-r1" '[]'
# andon issue submit は受け取られていない問いがあれば断る（入口の守り）。ここでは submit を通らずに review へ入った課題として、
# finish の守り（奥の守り）を確かめる。kanban review も問いを確かめて断るので、--force で直に打つ
! as_worker "$qa" submit 2>/dev/null || die 'ready が受け取られていない問いを残したまま通った'
kanban show "$qa" --json | jq -e '.issue.status == "doing"' >/dev/null || die "ready が断ったのに課題が doing でない: $(kanban show "$qa" --json | jq -c .issue)"
! (cd "$qwt" && HC_TERMINAL_ID=t7 kanban review "$qa" >/dev/null 2>&1) || die 'kanban review が受け取られていない問いを残したまま通った'
(cd "$qwt" && HC_TERMINAL_ID=t7 kanban review "$qa" --force >/dev/null)
dispatcher
[ -e "$tmp/gh/merged" ] || die "前提: マージしていない: $(grep "$qa" "$tmp/dispatcher.log" | tail -3)"
kanban show "$qa" --json | jq -e '.issue.status == "review"' >/dev/null || die "問いが残るのに課題が review でない: $(kanban show "$qa" --json | jq -c .issue)"
[ -d "$qwt" ] && git -C "$app" show-ref --verify --quiet "refs/heads/demo/$qa" && grep -q "^t7 $qa\$" "$tmp/hc/live" \
  && [ -d "$ANDON_WORKSPACE/.worktrees/app/demo-$qa-r1" ] && kanban show "$qa-r1" --json | jq -e '.issue.status != "done"' >/dev/null \
  || die "断られた finish が片付けかけを残した（worktree・branch・端末・レビュアー）: $(grep "$qa" "$tmp/dispatcher.log" | tail -3)"
jq -e --arg q "$qa#1（open）" '.from == "gate" and .kind == "irreversible" and any(.facts[]; contains($q))' "$L/issues/$qa/library/questions/2.json" >/dev/null \
  && pending "$qa" asked | jq -e '.detail.n == 2' >/dev/null || die "片付けに失敗したことを問いにしていない: $(cat "$L/issues/$qa/library/questions/2.json" 2>&1)"
# 問いを受け取れば Chief of Staff の finish で片付く
for q in $(kanban questions --json | jq -r --arg t "$qa" '.[] | select(.id == $t) | "\(.id)#\(.n) \(.status)"' | tr ' ' :); do
    [ "${q#*:}" = answered ] || kanban answer "${q%%:*}" x >/dev/null; kanban received "${q%%:*}" >/dev/null
done
HC_TERMINAL_ID=t5 "$andon" issue finish "$qa" >/dev/null || die '問いを受け取ったあとの finish が通らない'
[ ! -e "$qwt" ] && kanban show "$qa" --json | jq -e '.issue.status == "done"' >/dev/null || die '受け取ったあとに片付かない'
gh_reset
ok 'merge: auto のマージのあと担当の問いで finish が断られても、review のまま worktree・branch・端末・レビュアーを消さずに止まり、片付けの失敗を問いにする'

# 4e. report.json の pr が issue.yaml の repo と違う repo の PR なら、それがマージされていても見ない・片付けない
hm=$(newtask '別の repo の PR' person)
work "$hm" docs/a.md
# andon issue report は違う repo の PR を断る（ADR-0034 決めたこと 11）ので、report.json は手で書く
mkdir -p "$L/issues/$hm/library"
jq -n --arg h "$head" '{commit: $h, pr: "https://github.com/example/other/pull/7"}' > "$L/issues/$hm/library/report.json"
r=0; as_worker "$hm" report --pr https://github.com/example/other/pull/7 2>/dev/null || r=$?
[ "$r" = 1 ] && jq -e '.pr == "https://github.com/example/other/pull/7"' "$L/issues/$hm/library/report.json" >/dev/null || die "andon issue report が違う repo の PR を断らない（終了コード $r）"
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$hm" && HC_TERMINAL_ID=t7 kanban report "$hm" <<<'## Report' >/dev/null && HC_TERMINAL_ID=t7 kanban review "$hm" >/dev/null)
HC_TERMINAL_ID=t5 kanban set "$hm" review=off >/dev/null
person_merges
n=$(wc -l < "$tmp/gh/states"); dispatcher; watch_due "$hm"; dispatcher
kanban show "$hm" --json | jq -e '.issue.status == "review"' >/dev/null || die '別の repo の PR がマージされたのを見て片付けた'
[ "$(wc -l < "$tmp/gh/states")" = "$n" ] && [ "$(pending "$hm" merged)" = null ] && [ "$(recorded "$hm" merged)" = null ] || die '別の repo の PR を GitHub に聞いた・知らせた'
rm -f "$tmp/gh/merged"
HC_TERMINAL_ID=t5 "$andon" issue finish "$hm" >/dev/null
ok 'issue.yaml の repo と違う repo の PR は、マージされていても見ず、片付けない'

# 4f. andon issue settle は 2 回打っても同じ結果（GitHub に聞くのは 1 分に 1 回・通知は 1 回・finish は 1 回）。dispatcher が
#     自分でマージした PR（gate の記録 library/gate/<head>.json の merged が true）は、dispatcher の控えを読まずに見分けて片付けない
#     （同じ巡で finish が失敗してもオーナーのマージと誤報しない）。ADR-0017 決めたこと 5 の (d)・受け入れ条件 7
settle() { freeze; HC_TERMINAL_ID=dispatcher "$andon" issue settle "$1"; }
hm=$(newtask 'dispatcher がマージした課題' person)
work "$hm" docs/a.md
as_worker "$hm" report --pr https://github.com/example/app/pull/7
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$hm" && HC_TERMINAL_ID=t7 kanban review "$hm" >/dev/null)
HC_TERMINAL_ID=t5 kanban set "$hm" review=off >/dev/null
person_merges
mkdir -p "$L/issues/$hm/library/gate"
jq -n --arg h "$head" '{head: $h, decision: "approve", merged: true}' > "$L/issues/$hm/library/gate/$head.json"
watch_due "$hm"; n=$(wc -l < "$tmp/gh/states")
a=$(settle "$hm"); b=$(settle "$hm")
[ "$a" = "$b" ] && jq -e '.state == "auto" and .notify == []' <<<"$a" >/dev/null || die "dispatcher がマージした PR をオーナーのマージとした・2 回で結果が違う: $a / $b"
[ "$(wc -l < "$tmp/gh/states")" = $((n + 1)) ] || die 'MERGED と分かった PR を GitHub に聞き直した'
kanban show "$hm" --json | jq -e '.issue.status == "review"' >/dev/null || die 'dispatcher がマージした課題を settle が片付けた'
rm "$L/issues/$hm/library/gate/$head.json"   # オーナーがマージした（gate の記録に merged が無い）
a=$(settle "$hm"); b=$(settle "$hm")
jq -e --arg h "$head" '.state == "finished" and .notify == [{kind: "merged", detail: {pr: "https://github.com/example/app/pull/7", sha: $h, by: "person"}}]' <<<"$a" >/dev/null ||
    die "オーナーのマージを片付けて通知を返さない: $a"
jq -e '.state == "skip" and .notify == []' <<<"$b" >/dev/null || die "2 回目にまた片付けた・知らせた: $b"
kanban show "$hm" --json | jq -e '.issue.status == "done"' >/dev/null || die 'オーナーのマージを settle が片付けない'
[ "$(wc -l < "$tmp/gh/states")" = $((n + 1)) ] || die '2 回目に GitHub に聞き直した'
rm -f "$tmp/gh/merged"
ok 'andon issue settle は 2 回打っても同じ（聞く・知らせる・片付けるのは 1 回）。gate の記録の merged が true なら dispatcher のマージとして片付けない'

# 4g. 担当が doing のうちにオーナーが GitHub で PR をマージした → review のときと同じ道で片付ける（done・端末・worktree）。
#     受け取られていない問い・commit していない変更があれば片付けず、理由つきの通知 merged（held）を理由ごとに1回だけ積む。dispatcher.md §2.7
hm=$(newtask 'doing のうちにマージされる' person)
dwt=$ANDON_WORKSPACE/.worktrees/app/demo-$hm
work "$hm" docs/a.md
as_worker "$hm" report --pr https://github.com/example/app/pull/7
(cd "$dwt" && HC_TERMINAL_ID=t7 "$andon" issue ask "$hm" - >/dev/null <<<'{"kind":"users","question":"どちらにする","options":[{"label":"A","pick":true},{"label":"B"}],"from":"issue"}')
n=$(wc -l < "$tmp/gh/states")
watch_due "$hm"; dispatcher
[ "$(wc -l < "$tmp/gh/states")" = $((n + 1)) ] || die "doing の課題の PR を聞いていない・聞きすぎた: $(( $(wc -l < "$tmp/gh/states") - n )) 回"
kanban show "$hm" --json | jq -e '.issue.status == "doing"' >/dev/null || die 'OPEN の PR の doing の課題を片付けた'
person_merges
watch_due "$hm"; dispatcher
kanban show "$hm" --json | jq -e '.issue.status == "doing"' >/dev/null && [ -d "$dwt" ] && grep -q "^t7 $hm\$" "$tmp/hc/live" || die '問いが開いているのに doing の課題を片付けた'
pending "$hm" merged | jq -e --arg q "$hm#1" '.detail.by == "person" and (.detail.held | contains($q))' >/dev/null || die "片付けない理由（問い）を知らせていない: $(pending "$hm" merged)"
jq --arg t "$hm" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
n=$(wc -l < "$tmp/gh/states"); dispatcher
[ "$(pending "$hm" merged)" = null ] && [ "$(wc -l < "$tmp/gh/states")" = "$n" ] || die 'doing の課題で同じ理由を二度知らせた・MERGED の PR を聞き直した'
HC_TERMINAL_ID=t5 kanban answer "$hm#1" A >/dev/null; HC_TERMINAL_ID=t7 kanban received "$hm#1" >/dev/null
echo wip >> "$dwt/docs/a.md"   # 担当が commit していない変更
dispatcher
kanban show "$hm" --json | jq -e '.issue.status == "doing"' >/dev/null && [ -d "$dwt" ] && grep -q "^t7 $hm\$" "$tmp/hc/live" || die 'commit していない変更があるのに doing の課題を片付けた'
pending "$hm" merged | jq -e '.detail.by == "person" and (.detail.held | contains("commit していない変更"))' >/dev/null || die "片付けない理由（変更）を知らせていない: $(pending "$hm" merged)"
git -C "$dwt" checkout -q -- docs/a.md
dispatcher
kanban show "$hm" --json | jq -e '.issue.status == "done"' >/dev/null || die "doing のうちにオーナーがマージした課題を片付けない: $(tail -3 "$tmp/dispatcher.log")"
[ ! -e "$dwt" ] && ! grep -q "^t7 $hm\$" "$tmp/hc/live" || die 'doing の課題を done にしたが worktree・端末が残った'
recorded "$hm" merged | jq -e --arg h "$head" '.detail == {pr: "https://github.com/example/app/pull/7", sha: $h, by: "person"}' >/dev/null || die "通知 merged（by: person）を記録していない: $(recorded "$hm" merged)"
jq -e --arg t "$hm" 'has($t) | not' "$settled" >/dev/null || die "片付けたあとも settle の記録に残った: $(cat "$settled")"
rm -f "$tmp/gh/merged"
ok 'doing のうちにオーナーがマージした PR も、review のときと同じ道で片付ける（done・端末・worktree）。問い・commit していない変更があれば片付けず、理由ごとに1回だけ知らせる'

# 4h. Chief Engineer の課題（profile chief-engineer）の文書の PR をオーナーがマージした → gate は回さず、review にいれば settle で片付け、
#     通知 merged（by: person）を届ける（CE の課題に impact は回らない）。doing の間（オーナーと話している）は PR を読んで印を揃えるだけで、
#     片付けない（マージされたことは記録し、review に入ったら GitHub に聞き直さずに片付ける）。dispatcher.md §2.7・ADR-0056 決めたこと 6
ce=$(HC_TERMINAL_ID=t5 kanban add '設計を文書にする' --profile chief-engineer --repo github.com/example/app)
cwt=$ANDON_WORKSPACE/.worktrees/app/demo-$ce
git -C "$app" fetch -q origin
git -C "$app" worktree add -q -b "demo/$ce" "$cwt" origin/main
HC_TERMINAL_ID=t5 kanban set "$ce" "branch=demo/$ce" "worktree=$cwt" >/dev/null   # andon design start の代わり
(cd "$cwt" && HC_TERMINAL_ID=t7 kanban start "$ce" >/dev/null); echo "t7 $ce" >> "$tmp/hc/live"
work "$ce" docs/adr/0001-design.md
as_worker "$ce" report --pr https://github.com/example/app/pull/7
person_merges
n=$(wc -l < "$tmp/gh/states"); watch_due "$ce"; dispatcher
kanban show "$ce" --json | jq -e '.issue.status == "doing"' >/dev/null && [ "$(pending "$ce" merged)" = null ] || die 'doing の Chief Engineer の課題の PR を片付けた・知らせた'
[ "$(wc -l < "$tmp/gh/states")" = $((n + 1)) ] && jq -e --arg t "$ce" '.[$t].state == "MERGED"' "$settled" >/dev/null || die "doing の Chief Engineer の課題の PR を読まない・マージを記録しない: $(jq -c --arg t "$ce" '.[$t]' "$settled" 2>/dev/null)"
(cd "$cwt" && HC_TERMINAL_ID=t7 kanban review "$ce" >/dev/null)
merges=$(cat "$tmp/gh/merges" 2>/dev/null | wc -l)
dispatcher
kanban show "$ce" --json | jq -e '.issue.status == "done"' >/dev/null || die "オーナーがマージした Chief Engineer の文書の PR を片付けない: $(grep "$ce" "$tmp/dispatcher.log" | tail -3)"
[ ! -e "$cwt" ] && ! grep -q "^t7 $ce\$" "$tmp/hc/live" || die 'Chief Engineer の課題を done にしたが worktree・端末が残った'
pending "$ce" merged | jq -e --arg h "$head" '.detail == {pr: "https://github.com/example/app/pull/7", sha: $h, by: "person"}' >/dev/null ||
    die "通知 merged（by: person）を Chief of Staff に届けない: $(pending "$ce" merged) $(recorded "$ce" merged)"
[ "$(recorded "$ce" merged)" = null ] || die 'Chief Engineer の merged を記録だけにした'
[ ! -e "$L/issues/$ce/library/gate" ] && [ "$(cat "$tmp/gh/merges" 2>/dev/null | wc -l)" = "$merges" ] || die 'Chief Engineer の課題に gate を回した・gh pr merge を打った'
jq --arg t "$ce" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
dispatcher
[ "$(pending "$ce" merged)" = null ] || die '片付けた Chief Engineer の課題をまた知らせた'
rm -f "$tmp/gh/merged"
ok 'Chief Engineer の文書の PR をオーナーがマージしたら、gate を回さずに review の課題を片付け、通知 merged（by: person）を届ける。doing の間は片付けない'

park "$id"
# 4i. ADR-0056 A6（揃える場面）: dispatcher は PR を読むたびに（settle の 1 分に 1 回の読み）、開いている PR の head の印を課題の状態に揃える。
#     オーナー待ちに残った前のバージョンの赤は緑に、判定のあと doing に戻った課題の緑は赤に、Chief Engineer の文書の PR は緑に。
#     判定の無い head・閉じた PR には書かない。揃っていれば書かない（ADR-0056 決めたこと 3・5・6）
marks() { grep -c "^status .*/statuses/$1 " "$tmp/gh/posted" || true; }   # その head に書いた印の数
lastmark() { grep "^status .*/statuses/$1 " "$tmp/gh/posted" | tail -1; }
al=$(newtask '印を揃える課題' person)
work "$al" package/gate.json
as_worker "$al" report --pr https://github.com/example/app/pull/7
as_worker "$al" review-request
dispatcher
review_by "$(kanban list --all --json | jq -r --arg p "$al" '[.[] | select(.parent == $p)] | last | .id')" '[]'
as_worker "$al" submit
dispatcher
jq -e '.from == "gate"' "$L/issues/$al/library/questions/1.json" >/dev/null || die '前提: needs_human の問いが無い'
lastmark "$head" | grep -q 'state=success .*description=andon gate: メンテナーの判断が要る変更です（自動でマージしてよい範囲を超える変更） -f target_url=https://' ||
    die "gate がオーナー待ちに緑の印（コメントへのリンクつき）を書かない: $(lastmark "$head")"
# 前のバージョンが書いた赤（オーナー待ちなのに failure）が残っている → 次に読んだとき緑に直す
echo failure > "$tmp/gh/marks/$head"; n=$(marks "$head"); : > "$tmp/dispatcher.log"
watch_due "$al"; dispatcher
[ "$(marks "$head")" = $((n + 1)) ] && lastmark "$head" | grep -q 'context=andon/gate -f state=success -f description=andon gate: メンテナーの判断が要る変更です（自動でマージしてよい範囲を超える変更）$' ||
    die "オーナー待ちの赤を緑に直さない: $(lastmark "$head")"
grep -q "$al の PR の印を success に揃えた" "$tmp/dispatcher.log" || die "揃えたことをログに書かない: $(cat "$tmp/dispatcher.log")"
n=$(marks "$head"); watch_due "$al"; dispatcher
[ "$(marks "$head")" = "$n" ] || die '揃っている印を書き直した'
ok 'オーナー待ちの PR に残った赤は、次に PR を読んだとき緑（理由の括弧つき）に直し、揃っていれば書き直さない（ADR-0056 A6）'
# 判定のあと doing に戻った（オーナーが直させると答えた）→ 緑を赤に書き換える。赤になったら書き直さない
HC_TERMINAL_ID=t5 kanban answer "$al#1" '直させる' >/dev/null; HC_TERMINAL_ID=t7 kanban received "$al#1" >/dev/null
restart "$al"; n=$(marks "$head")
watch_due "$al"; dispatcher
[ "$(marks "$head")" = $((n + 1)) ] && lastmark "$head" | grep -q 'state=failure -f description=andon gate: 作った側が直しています$' ||
    die "doing に戻った課題の緑を赤にしない: $(lastmark "$head")"
watch_due "$al"; dispatcher
[ "$(marks "$head")" = $((n + 1)) ] || die '赤くした印をまた書いた'
ok 'gate が緑を付けたあと課題が doing に戻ったら、次に PR を読んだとき赤（作った側が直しています）に書き換える（ADR-0056 A6）'
# 同じ head のまま review に入り直し、今の回の gate がまだ決めていない → 前の回の判定（緑）を書き戻さない
# （前の回の判定・doing・review が同じ秒に並んでも見分ける。時刻でなく merge の記録の行で照らす）
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$al" && HC_TERMINAL_ID=t7 kanban review "$al" >/dev/null)
watch_due "$al"; HC_TERMINAL_ID=dispatcher "$andon" issue settle "$al" >/dev/null
[ "$(marks "$head")" = $((n + 1)) ] || die "review に入り直した回で、前の回の判定から印を書き戻した: $(lastmark "$head")"
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$al" && HC_TERMINAL_ID=t7 kanban start "$al" >/dev/null)
ok '同じ head のまま review に入り直しても、今の回の gate が決めるまで前の回の判定から印を書き戻さない'
# 担当が push した（gate の判定の無い head）→ 書かない。印の無い head は doing でも review でも書かない
old=$head; work "$al" package/gate.json; n=$(wc -l < "$tmp/gh/posted")
watch_due "$al"; dispatcher
as_worker "$al" report; (cd "$ANDON_WORKSPACE/.worktrees/app/demo-$al" && HC_TERMINAL_ID=t7 kanban review "$al" >/dev/null)
freeze; HC_TERMINAL_ID=dispatcher "$andon" issue settle "$al" >/dev/null   # review でも、判定の無い head（gate の前）
[ "$(wc -l < "$tmp/gh/posted")" = "$n" ] && [ "$(marks "$head")" = 0 ] || die "判定の無い head に印を書いた: $(tail -2 "$tmp/gh/posted")"
ok '判定の無い head（gate の前）には doing でも review でも印を書かない'
HC_TERMINAL_ID=t5 kanban done "$al" >/dev/null; sed -i "/^t7 $al\$/d" "$tmp/hc/live"   # あとの場面が数える動いている課題に残さない
# Chief Engineer の文書の PR（gate を通らない）は review に入ったら緑。閉じた PR には書かない
ce2=$(HC_TERMINAL_ID=t5 kanban add '設計の文書の印' --profile chief-engineer --repo github.com/example/app)
cwt2=$ANDON_WORKSPACE/.worktrees/app/demo-$ce2
git -C "$app" fetch -q origin
git -C "$app" worktree add -q -b "demo/$ce2" "$cwt2" origin/main
HC_TERMINAL_ID=t5 kanban set "$ce2" "branch=demo/$ce2" "worktree=$cwt2" >/dev/null
(cd "$cwt2" && HC_TERMINAL_ID=t7 kanban start "$ce2" >/dev/null); echo "t7 $ce2" >> "$tmp/hc/live"
work "$ce2" docs/adr/0002-design.md
as_worker "$ce2" report --pr https://github.com/example/app/pull/7
(cd "$cwt2" && HC_TERMINAL_ID=t7 kanban review "$ce2" >/dev/null)
touch "$tmp/gh/closed"; watch_due "$ce2"; dispatcher; rm "$tmp/gh/closed"
[ "$(marks "$head")" = 0 ] || die "閉じた PR に印を書いた: $(lastmark "$head")"
jq --arg t "$ce2" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"   # 閉じた通知は見ない
watch_due "$ce2"; dispatcher
[ "$(marks "$head")" = 1 ] && lastmark "$head" | grep -q 'state=success -f description=andon gate: 仕様・設計の文書です。メンテナーがマージします$' ||
    die "Chief Engineer の文書の PR に緑を書かない: $(lastmark "$head")"
[ ! -e "$L/issues/$ce2/library/gate" ] || die 'Chief Engineer の課題に gate を回した'
(cd "$cwt2" && HC_TERMINAL_ID=t7 kanban start "$ce2" >/dev/null)   # オーナーと話し直す（doing に戻った）
watch_due "$ce2"; dispatcher
[ "$(marks "$head")" = 2 ] && lastmark "$head" | grep -q 'state=failure -f description=andon gate: 作った側が直しています$' && kanban show "$ce2" --json | jq -e '.issue.status == "doing"' >/dev/null ||
    die "doing に戻った Chief Engineer の文書の PR の緑を赤にしない: $(lastmark "$head")"
ok 'Chief Engineer の文書の PR は、review に入って PR を読んだとき緑（仕様・設計の文書です）、doing に戻ったら赤。閉じた PR には書かない（ADR-0056 A6）'
HC_TERMINAL_ID=t5 kanban done "$ce2" >/dev/null
sed -i "/^t7 $ce2\$/d" "$tmp/hc/live"

# 4j. ADR-0056 A6（止める場面）: Chief of Staff が止めた課題（予約キー hold）は gate を回さない。判定のあとに止めたら、判定を捨てて
#     gate の問いを閉じ、緑を黄（メンテナーの確認を待っています）に揃える。外したら次の巡で gate から回し直す。理由の課題が done に
#     なったら、止めが残っている間だけ1回知らせる（決めたこと 7・9）
hd=$(newtask '止める課題' person)
hwhy=$(HC_TERMINAL_ID=t5 kanban add '止めた理由の問い' --profile claude --repo github.com/example/app)
work "$hd" package/gate.json
as_worker "$hd" report --pr https://github.com/example/app/pull/7
as_worker "$hd" review-request
dispatcher
review_by "$(kanban list --all --json | jq -r --arg p "$hd" '[.[] | select(.parent == $p)] | last | .id')" '[]'
as_worker "$hd" submit
dispatcher
kanban show "$hd" --json | jq -e '.questions[0].status == "open"' >/dev/null && lastmark "$head" | grep -q 'state=success' || die '前提: gate の問いと緑が無い'
hrec=$L/issues/$hd/library/gate/$head.json; hat=$(jq -r .at "$hrec")   # gate の記録は head ごとに1つ（回し直すと上書き）
HC_TERMINAL_ID=t5 kanban set "$hd" "hold=$hwhy" >/dev/null   # 口（andon issue hold）を通さずに書いても、dispatcher が揃える
n=$(marks "$head"); : > "$tmp/dispatcher.log"
watch_due "$hd"; dispatcher
[ "$(jq -r .at "$hrec")" = "$hat" ] || die '止めた課題に gate を回した'   # 秒の時刻なので、回し直しの見張りは問いで見る
kanban show "$hd" --json | jq -e '.questions[0].status == "received"' >/dev/null || die "止めたのに gate の問いを閉じない: $(kanban show "$hd" --json | jq -c '.questions')"
jq -e --arg t "$hd" '.[$t] | has("decision") | not' "$mergerec" >/dev/null || die "止めたのに判定を捨てない: $(jq -c --arg t "$hd" '.[$t]' "$mergerec")"
[ "$(marks "$head")" = $((n + 1)) ] && lastmark "$head" | grep -q 'state=pending -f description=andon gate: メンテナーの確認を待っています$' ||
    die "止めた課題の緑を黄にしない: $(lastmark "$head")"
grep -q "$hd は gate の判定（needs_human）のあとに止められた" "$tmp/dispatcher.log" || die "判定を捨てたことをログに書かない: $(cat "$tmp/dispatcher.log")"
n=$(marks "$head"); watch_due "$hd"; dispatcher
[ "$(marks "$head")" = "$n" ] && [ "$(jq -r .at "$hrec")" = "$hat" ] || die '止めている間に gate を回したか、黄を書き直した'
ok '判定のあとに止めた課題は、次の巡で判定を捨てて gate の問いを閉じ、緑を黄にする。止めている間は gate を回さない（ADR-0056 A6）'
HC_TERMINAL_ID=t5 "$andon" issue unhold "$hd" >/dev/null
watch_due "$hd"; dispatcher
kanban show "$hd" --json | jq -e '.questions[1] | .status == "open"' >/dev/null ||
    die "外したのに gate を回し直さない: $(kanban show "$hd" --json | jq -c '.questions')"
lastmark "$head" | grep -q 'state=success' || die "外したあと gate が印を書かない: $(lastmark "$head")"
ok '止めを外したら、次の巡で gate を今の head で回し直す（ADR-0056 A6）'
# 止めてから外すまでに dispatcher が一度も見なかったとき: 止める前の判定から緑に戻さず、判定を捨てて今の head で gate から回す
lastmark "$head" | grep -q 'state=success' || die '前提: 回し直した gate の緑が無い'
HC_TERMINAL_ID=t5 "$andon" issue hold "$hd" "$hwhy" >/dev/null || die '止める口が落ちた'
lastmark "$head" | grep -q 'state=pending' || die "止める口が黄を書かない: $(lastmark "$head")"
HC_TERMINAL_ID=t5 "$andon" issue unhold "$hd" >/dev/null
: > "$tmp/dispatcher.log"; watch_due "$hd"; dispatcher
kanban show "$hd" --json | jq -e '.questions[1].status == "received" and .questions[2].status == "open"' >/dev/null ||
    die "止めてすぐ外したのに、止める前の判定を捨てて gate を回し直さない: $(kanban show "$hd" --json | jq -c '.questions')"
grep -q "$hd は gate の判定（needs_human）のあとに止められた" "$tmp/dispatcher.log" || die "判定を捨てたことをログに書かない: $(cat "$tmp/dispatcher.log")"
ok '止めてから外すまでに dispatcher が見なかったときも、止める前の判定を捨てて gate を今の head で回し直す（ADR-0056 A6）'
HC_TERMINAL_ID=t5 "$andon" issue hold "$hd" "$hwhy" >/dev/null
HC_TERMINAL_ID=t5 kanban done "$hwhy" >/dev/null
dispatcher
pending "$hd" hold | jq -e --arg r "$hwhy" '.detail == {reason: $r}' >/dev/null || die "理由の課題が done になったのに知らせない: $(pending "$hd" hold)"
holds() { jq --arg t "$hd" '[.pending[] | select(.issue == $t and .kind == "hold")] | length' "$state"; }
[ "$(holds)" = 1 ] || die "知らせが1件でない: $(holds)"
# 同じ課題・同じ kind の通知は置き換わって数が変わらないので、消してから届かないことを見る
jq --arg t "$hd" '.pending |= map(select(.issue != $t or .kind != "hold"))' "$state" > "$state.new" && mv "$state.new" "$state"
dispatcher
[ "$(holds)" = 0 ] || die "理由の課題の done を2度知らせた: $(pending "$hd" hold)"
ok '止めた理由の課題が done になっても止めは外れず、止めが残っていれば Chief of Staff に1回だけ知らせる（ADR-0056 A6）'
# 止めている間の巡が判定を捨てて問いを閉じたあと、merge の記録が消えてから外した → 止める前の判定を gate の記録から引き継がず、gate から回し直す
kanban show "$hd" --json | jq -e '[.questions[] | select(.status != "received")] | length == 0' >/dev/null || die "前提: 止めている間に gate の問いを閉じていない: $(kanban show "$hd" --json | jq -c '.questions')"
nq=$(kanban show "$hd" --json | jq '.questions | length')
HC_TERMINAL_ID=t5 "$andon" issue unhold "$hd" >/dev/null
lost_merge_record "$hd"
kanban show "$hd" --json | jq -e --argjson n "$nq" '.questions | length == $n + 1 and (last | .status == "open")' >/dev/null ||
    die "止めのあとに記録が消えたら、捨てた判定を引き継いで問いも無く止まった: $(cat "$tmp/merge.out") $(kanban show "$hd" --json | jq -c '.questions')"
ok '止めて判定を捨てたあとに merge の記録が消えても、外したら止める前の判定を引き継がず、gate を今の head で回し直す'
HC_TERMINAL_ID=t5 kanban done "$hd" --force >/dev/null; sed -i "/^t7 $hd\$/d" "$tmp/hc/live"
jq --arg t "$hd" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"

park "$id"
# 4k. 積んだ課題の前の課題が done になったら（ADR-0067 決めたこと 12・14）。前の課題の PR は PR 8（$tmp/gh/prev8.json）。
#     stack_on <前の課題> <タイトル>: 前の課題の上に積んだ課題 $sk を作り、draft の PR（向き先は前の課題の branch）で review まで進め、
#     gate が behind（前の PR 待ち）を決めたことを確かめる。prev <タイトル>: PR 8 を報告に持つ前の課題 $pk を足す
prev() {
    pk=$(HC_TERMINAL_ID=t5 kanban add "$1" --profile claude --repo github.com/example/app) || die "前の課題を足せない: $1"
    HC_TERMINAL_ID=t5 kanban set "$pk" "branch=demo/$pk" >/dev/null
    mkdir -p "$L/issues/$pk/library"
    jq -n --arg c "$(git -C "$tmp/origin" rev-parse main)" '{commit: $c, pr: "https://github.com/example/app/pull/8"}' > "$L/issues/$pk/library/report.json"
}
stack_on() {
    sk=$(newtask "$2" auto)
    local fork; fork=$(git -C "$ANDON_WORKSPACE/.worktrees/app/demo-$sk" rev-parse HEAD)
    HC_TERMINAL_ID=t5 kanban set "$sk" stacked_on="$1" stacked_base="$fork" >/dev/null
    work "$sk" docs/a.md
    jq --arg b "demo/$1" '.isDraft = true | .baseRefName = $b' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
    as_worker "$sk" report --pr https://github.com/example/app/pull/7
    as_worker "$sk" review-request
    dispatcher
    review_by "$(kanban list --all --json | jq -r --arg p "$sk" '[.[] | select(.parent == $p)] | last | .id')" '[]'
    as_worker "$sk" submit
    dispatcher
    jq -e --arg p "$1" '.decision == "behind" and .reasons[0] == "前の課題 \($p) の PR がまだ main に入っていない"' "$L/issues/$sk/library/gate/$head.json" >/dev/null ||
        die "前提: 積んだ課題の gate が behind を決めていない: $(cat "$L/issues/$sk/library/gate/$head.json" 2>/dev/null)"
}
restacks() { grep -F "$sk（" "$tmp/hc/sent" 2>/dev/null | grep -c 'andon issue restack' || true; }   # 担当へ送った載せ替えの直しの数
regates() { grep -c "$sk の前の課題 .* が done になった。前の PR 待ちの gate を回し直す" "$tmp/dispatcher.log" || true; }
unstack() { # 積んだ課題とレビュアーの課題を片付ける（あとの場面の数をずらさない）
    kanban list --all --json | jq -r --arg p "$sk" '.[] | select(.parent == $p and .status != "done") | .id' | while read -r r; do HC_TERMINAL_ID=dispatcher kanban done "$r" --force >/dev/null; done
    HC_TERMINAL_ID=t5 kanban done "$sk" --force >/dev/null; sed -i "/^t7 $sk\$/d" "$tmp/hc/live"
    jq --arg t "$sk" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
}
# 受け入れ条件 8: 前の課題が done でない間は載せ替えを頼まない。done になり PR が既定の branch にマージされていれば、次の巡で担当に
# 載せ替えの直しが 1 回だけ届く（記録は fix に restack の印。差し戻しの率に数えない）
prev '前の課題（main に入る）'
stack_on "$pk" '積んだ課題（載せ替えを頼まれる）'
dispatcher
[ "$(restacks)" = 0 ] || die "前の課題が done でないのに載せ替えを頼んだ: $(grep -F "$sk（" "$tmp/hc/sent")"
echo '{"state":"MERGED","baseRefName":"main"}' > "$tmp/gh/prev8.json"
HC_TERMINAL_ID=t5 kanban done "$pk" --force >/dev/null
# 前の課題の PR を読めない巡では、2 回までは知らせずに次の巡で回し直し、3 回目に 1 回だけ知らせる（理由は「判定できない」で、
# 「まだ main に入っていない」と言わない）。そのあとも 1 分に 1 回回し直し、読めたら載せ替えの直しが届く
echo 3 > "$tmp/gh/prev8fail"
gates_of() { jq --arg t "$sk" '[.pending[] | select(.issue == $t and .kind == "gate")] | length' "$state"; }
# 同じ種類の通知は置き換わって数が変わらないので、消してから届くかを見る
drop_gates() { jq --arg t "$sk" '.pending |= map(select(.issue != $t or .kind != "gate"))' "$state" > "$state.tmp" && mv "$state.tmp" "$state"; }
drop_gates
dispatcher; dispatcher
[ "$(cat "$tmp/gh/prev8fail")" = 1 ] || die "前提: 回し直しで前の課題の PR を 2 回読んでいない: $(cat "$tmp/gh/prev8fail")"
[ "$(restacks)" = 0 ] && [ "$(gates_of)" = 0 ] || die "前の課題の PR を読めなかった巡で、載せ替えを頼んだ・知らせた: $(restacks) $(jq -c .pending "$state")"
dispatcher
[ "$(gates_of)" = 1 ] || die "3 回読めなかったのに知らせない: $(jq -c .pending "$state")"
pending "$sk" gate | jq -e --arg p "$pk" '.detail.decision == "behind" and (.detail.reasons[0] | startswith("前の課題 \($p) が done になったが、main に入ったかを gate が判定できない"))' >/dev/null ||
    die "3 回読めなかった知らせの理由が違う: $(pending "$sk" gate)"
drop_gates
dispatcher
[ "$(restacks)" = 0 ] && [ "$(gates_of)" = 0 ] || die "知らせたあと 1 分たたずに回し直した・二度知らせた: $(restacks) $(gates_of)"
mpoll "$sk"; dispatcher
[ "$(restacks)" = 1 ] || die "前の課題が main に入ったのに、読めるようになった巡で載せ替えの直しが 1 回届かない: $(restacks) $(tail -5 "$tmp/dispatcher.log")"
jq -e --arg p "$pk" '.decision == "fix" and .restack == true and .reasons == ["前の課題 \($p) が main に入った。andon issue restack で載せ替える"]' "$L/issues/$sk/library/gate/$head.json" >/dev/null ||
    die "載せ替えの直しの記録が違う: $(cat "$L/issues/$sk/library/gate/$head.json")"
emit "$L/issues/$sk/library/gate/$head.json" gate-restack.json
dispatcher
[ "$(restacks)" = 1 ] || die "載せ替えの直しを 2 回送った: $(restacks)"
[ ! -e "$L/issues/$sk/library/questions" ] || die '載せ替えでオーナーへの問いを出した'
# 否定の確かめが当たる場合があることを同じ所で見る: 送った直しの文は数える形に当たる
grep -q 'andon issue restack' <<<"$(grep -F "$sk（" "$tmp/hc/sent")" || die '載せ替えの直しの数え方が送った文に当たらない'
unstack; gh_reset   # 前の課題の PR（prev8.json・prev8fail）と積んだ PR の draft・向き先を戻す
ok '積んだ課題の前の課題が done になり既定の branch にマージされていれば、次の巡で担当に載せ替えの直しが 1 回だけ届く（done でない間は届かない）'

# 受け入れ条件 11: 前の課題がマージされずに done になると、gate の記録の理由の 1 行目が替わり、通知 gate が Chief of Staff に 1 回届く。
# gate の問いは出さず、担当へ載せ替えも頼まない（続けるかはオーナーが決める）
echo '{"state":"MERGED","baseRefName":"main"}' > "$tmp/gh/prev8.json"
prev '前の課題（やめになる）'
stack_on "$pk" '積んだ課題（前の課題がやめになる）'
jq --arg t "$sk" '.pending |= map(select(.issue != $t or .kind != "gate"))' "$state" > "$state.new" && mv "$state.new" "$state"   # behind の通知は届いたことにする
echo '{"state":"CLOSED","baseRefName":"main"}' > "$tmp/gh/prev8.json"
HC_TERMINAL_ID=t5 kanban done "$pk" --force >/dev/null
dispatcher
rec=$L/issues/$sk/library/gate/$head.json
jq -e --arg p "$pk" '.decision == "behind" and .reasons[0] == "前の課題 \($p) がマージされずに終わった"' "$rec" >/dev/null || die "前の課題がやめになった gate の記録が違う: $(cat "$rec")"
gates() { jq --arg t "$sk" '[.pending[] | select(.issue == $t and .kind == "gate")] | length' "$state"; }
[ "$(gates)" = 1 ] || die "前の課題がやめになった通知 gate が 1 件でない: $(gates)"
pending "$sk" gate | jq -e --arg p "$pk" --arg r "$rec" '.detail.decision == "behind" and .detail.record == $r and .detail.reasons[0] == "前の課題 \($p) がマージされずに終わった"' >/dev/null ||
    die "前の課題がやめになった通知 gate が違う: $(pending "$sk" gate)"
emit <(pending "$sk" gate) notification-gate-behind-gone.json
[ ! -e "$L/issues/$sk/library/questions" ] && [ "$(restacks)" = 0 ] || die '前の課題がやめになったのに gate の問いを出した・載せ替えを頼んだ'
# 同じ課題・同じ kind の通知は置き換わって数が変わらないので、消してから届かないことを見る
jq --arg t "$sk" '.pending |= map(select(.issue != $t or .kind != "gate"))' "$state" > "$state.new" && mv "$state.new" "$state"
dispatcher
[ "$(gates)" = 0 ] && [ "$(regates)" = 1 ] || die "前の課題がやめになったことを同じ head で 2 回知らせた・回し直した: 通知 $(gates)・回し直し $(regates)"
kanban show "$sk" --json | jq -e '.issue.status == "review"' >/dev/null || die '前の課題がやめになった積んだ課題が review でない'
unstack; gh_reset
ok '前の課題がマージされずに done になると、積んだ課題の gate の記録の理由が替わり、通知 gate が 1 回届く（問いも載せ替えの直しも出さない）'

# 積んだ PR をオーナーが前の課題の branch へマージしたあとで前の課題が done になっても、gate を回し直さず、担当に直しを送らない
# （open でない PR は片付けの道。ADR-0067 決めたこと 15）
echo '{"state":"MERGED","baseRefName":"main"}' > "$tmp/gh/prev8.json"
prev '前の課題（積んだ PR がその branch へマージされる）'
stack_on "$pk" '積んだ課題（前の課題の branch へマージされる）'
echo "$head" > "$tmp/gh/merged"
jq '.state = "MERGED"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"   # merge が聞く state,headRefOid も MERGED
watch_due "$sk"; dispatcher
pending "$sk" merged | jq -e '.detail.held | startswith("PR が既定の branch でない base")' >/dev/null || die "前提: 積んだ PR の前の課題の branch へのマージを知らせていない: $(pending "$sk" merged)"
fixes() { grep -c -F "[gate] $sk（" "$tmp/hc/sent" 2>/dev/null || true; }
nfix=$(fixes)
HC_TERMINAL_ID=t5 kanban done "$pk" --force >/dev/null
dispatcher; dispatcher
[ "$(fixes)" = "$nfix" ] || die "マージされた積んだ PR の担当に直しを送った: $(grep -F "$sk（" "$tmp/hc/sent")"
grep -q "$sk の前の課題 $pk が done になったが、PR が open でないので gate を回し直さない" "$tmp/dispatcher.log" || die "open でない PR を回し直さない理由を出さない: $(tail -5 "$tmp/dispatcher.log")"
[ "$(regates)" = 0 ] || die "open でない PR の gate を回し直した: $(regates)"
rm -f "$tmp/gh/merged"
jq '.baseRefName = "main" | .state = "OPEN"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
unstack
# 変種: 積んだ PR が閉じられている（マージなし）
prev '前の課題（積んだ PR が閉じられる）'
stack_on "$pk" '積んだ課題（PR が閉じられる）'
touch "$tmp/gh/closed"
jq '.state = "CLOSED"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
nfix=$(fixes)
HC_TERMINAL_ID=t5 kanban done "$pk" --force >/dev/null
dispatcher; dispatcher
[ "$(fixes)" = "$nfix" ] && [ "$(regates)" = 0 ] || die "閉じた積んだ PR の担当に直しを送った・gate を回し直した: $(grep -F "$sk（" "$tmp/hc/sent") $(regates)"
grep -q "$sk の前の課題 $pk が done になったが、PR が open でないので" "$tmp/dispatcher.log" || die "閉じた PR を回し直さない理由を出さない: $(tail -5 "$tmp/dispatcher.log")"
rm -f "$tmp/gh/closed"
jq '.baseRefName = "main" | .state = "OPEN"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
unstack; gh_reset
ok '積んだ PR が前の課題の branch へマージされたか閉じられたあとに前の課題が done になっても、gate を回し直さず担当に直しを送らない'

# 受け入れ条件 12: 既定の branch でない base にマージされた PR の課題は片付かず、通知 merged（held）が Chief of Staff に 1 回届く
bk=$(newtask '前の課題の branch へマージされる' person)
work "$bk" docs/a.md
as_worker "$bk" report --pr https://github.com/example/app/pull/7
jq '.baseRefName = "demo/other"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
echo "$head" > "$tmp/gh/merged"
dispatcher
kanban show "$bk" --json | jq -e '.issue.status == "doing"' >/dev/null || die '既定の branch でない base にマージされた課題を片付けた'
pending "$bk" merged | jq -e '.detail.by == "person" and (.detail.held | startswith("PR が既定の branch でない base（demo/other）にマージされた"))' >/dev/null ||
    die "既定の branch でない base へのマージを知らせていない: $(pending "$bk" merged) $(tail -3 "$tmp/dispatcher.log")"
emit <(pending "$bk" merged) notification-merged-held-base.json
jq --arg t "$bk" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
watch_due "$bk"; dispatcher
[ "$(pending "$bk" merged)" = null ] || die '既定の branch でない base へのマージを 2 回知らせた'
kanban show "$bk" --json | jq -e '.issue.status == "doing"' >/dev/null || die '2 回目の巡で片付けた'
# 対照: 既定の branch にマージされた PR は片付く（上の held が base で決まったことを見る）
jq '.baseRefName = "main"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
jq --arg t "$bk" 'del(.[$t])' "$settled" > "$settled.new" && mv "$settled.new" "$settled"
dispatcher
kanban show "$bk" --json | jq -e '.issue.status == "done"' >/dev/null || die "既定の branch にマージされた PR を片付けない: $(tail -3 "$tmp/dispatcher.log")"
rm -f "$tmp/gh/merged"; sed -i "/^t7 $bk\$/d" "$tmp/hc/live"
jq --arg t "$bk" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
ok '既定の branch でない base にマージされた PR の課題は片付けず、Chief of Staff に 1 回だけ知らせる（既定の branch なら片付ける）'
# 前のバージョンが書いた MERGED の記録（向き先を比べた印 base_ok が無い）も、片付ける前に向き先を比べ直す
ob=$(newtask '前のバージョンの MERGED の記録' person)
work "$ob" docs/a.md
as_worker "$ob" report --pr https://github.com/example/app/pull/7
jq '.baseRefName = "demo/other"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
echo "$head" > "$tmp/gh/merged"
oc=$(jq -r .commit "$L/issues/$ob/library/report.json")
# 前のバージョンが問いで片付けを止めていた記録（held つき）。問いはもう閉じている
jq --arg t "$ob" --arg c "$oc" --arg h "$head" '.[$t] = {pr: "https://github.com/example/app/pull/7", commit: $c, state: "MERGED", head: $h, sha: $h, held: "gate の外の問いが開いている: \($t)#1"}' "$settled" > "$settled.new" && mv "$settled.new" "$settled"
dispatcher
kanban show "$ob" --json | jq -e '.issue.status == "doing"' >/dev/null || die "前のバージョンの MERGED の記録を、向き先を比べずに片付けた: $(tail -3 "$tmp/dispatcher.log")"
pending "$ob" merged | jq -e '.detail.held | startswith("PR が既定の branch でない base（demo/other）にマージされた")' >/dev/null ||
    die "前のバージョンの MERGED の記録で、既定の branch でない base へのマージを知らせない: $(pending "$ob" merged) $(tail -3 "$tmp/dispatcher.log")"
jq -e --arg t "$ob" '.[$t].base_ok == true and .[$t].base == "demo/other"' "$settled" >/dev/null || die "比べ直した印を記録に残さない: $(jq -c --arg t "$ob" '.[$t]' "$settled")"
# 対照: 比べ直して既定の branch なら片付ける
jq '.baseRefName = "main"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
jq --arg t "$ob" --arg c "$oc" --arg h "$head" '.[$t] = {pr: "https://github.com/example/app/pull/7", commit: $c, state: "MERGED", head: $h, sha: $h}' "$settled" > "$settled.new" && mv "$settled.new" "$settled"
dispatcher
kanban show "$ob" --json | jq -e '.issue.status == "done"' >/dev/null || die "前のバージョンの MERGED の記録で、既定の branch へのマージを片付けない: $(tail -3 "$tmp/dispatcher.log")"
rm -f "$tmp/gh/merged"; sed -i "/^t7 $ob\$/d" "$tmp/hc/live"
jq --arg t "$ob" '.pending |= map(select(.issue != $t))' "$state" > "$state.new" && mv "$state.new" "$state"
ok '前のバージョンが書いた MERGED の記録も、片付ける前に PR の向き先を比べ直し、既定の branch でない base なら片付けない'

park "$id"
# 5. 上限を超えた回（extra）は起動しない（Chief of Staff が決める）
HC_TERMINAL_ID=t5 kanban set "$id" review_rounds=1 >/dev/null
restart "$id"
work "$id" docs/a.md
as_worker "$id" report
as_worker "$id" review-request
runs=$(grep -c '^run' "$tmp/hc/log")
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die '上限を超えた回でレビュアーを起動した'
pending "$id" report | jq -e '.detail.report | endswith("/report.md")' >/dev/null || die '通知 report が無い'
grep -q '追加の回（2 回目／上限 1）' "$tmp/dispatcher.log" || die '起動しない理由がログに無い'
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die '上限を超えた回を二度目の見回りで起動した'
HC_TERMINAL_ID=t5 kanban set "$id" review_rounds=2 >/dev/null
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$((runs + 1))" ] || die 'Chief of Staff が review_rounds を上げたのに起動しない'
ok '上限を超えた回（extra）は起動せず通知 report。Chief of Staff が review_rounds を上げたら次の見回りで起動する'

# 5b. deliverable: candidates（調べる課題。Chief of Staff が書いた）はインナーループを通らない: review_request があってもレビュアーを起動せず、
#     review に入っても andon issue gate を回さない（通知は届ける）。ADR-0006 受け入れ条件 3
sid=$(newtask '誤りの候補を調べる' person)
HC_TERMINAL_ID=t5 kanban set "$sid" deliverable=candidates >/dev/null
mkdir -p "$L/issues/$sid/library"
jq '.review_request' -e "$L/issues/$id/library/report.json" >/dev/null || die '写す review_request が無い'
cp "$L/issues/$id/library/report.json" "$L/issues/$sid/library/report.json"   # 形の合う review_request つきの報告
runs=$(grep -c '^run' "$tmp/hc/log"); posted=$(grep -c '^status' "$tmp/gh/posted")
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die 'candidates の課題の review_request でレビュアーを起動した'
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$sid" && HC_TERMINAL_ID=t7 kanban review "$sid" >/dev/null)
dispatcher
[ "$(grep -c '^status' "$tmp/gh/posted")" = "$posted" ] && [ ! -e "$L/issues/$sid/library/gate" ] || die 'candidates の課題に gate を回した'
jq -e --arg t "$sid" 'has($t) | not' "$mergerec" >/dev/null || die "candidates の課題に andon issue merge を打った: $(cat "$mergerec")"
[ "$(pending "$sid" review)" != null ] || [ "$(pending "$sid" report)" != null ] || die "candidates の課題の review の通知が無い: $(jq -c .pending "$state")"
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] || die 'candidates の課題でレビュアーを起動した'
ok 'deliverable: candidates の課題は review_request でレビュアーを起動せず、review に入っても gate を回さない（通知は届ける）'

# 5c. Chief of Staff が起き直してアドレスが変わり、deliverable の照合が外れても（書き直す前でも）、調べる課題は PR の課題として扱わない:
#     gate を回さず（担当に「report.json に pr が無い」の fix を送らない）、返ったことを Chief of Staff に届ける（PR が無いので通知は report）
sid=$(newtask '起き直しをまたぐ調べる課題' person)
HC_TERMINAL_ID=t5 kanban set "$sid" deliverable=candidates >/dev/null
kanban config set chief_of_staff=t6 >/dev/null
sends=$(nsent); posted=$(grep -c '^status' "$tmp/gh/posted")
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$sid" && HC_TERMINAL_ID=t7 kanban review "$sid" >/dev/null)
dispatcher
[ ! -e "$L/issues/$sid/library/gate" ] && [ "$(grep -c '^status' "$tmp/gh/posted")" = "$posted" ] || die '照合が外れた調べる課題に gate を回した'
jq -e --arg t "$sid" 'has($t) | not' "$mergerec" >/dev/null || die "照合が外れた調べる課題に andon issue merge を打った: $(cat "$mergerec")"
[ "$(nsent)" = "$sends" ] || die "照合が外れた調べる課題の担当に何か送った: $(tail -n 1 "$tmp/hc/sent")"
[ "$(pending "$sid" report)" != null ] || die "照合が外れた調べる課題が返ったことが Chief of Staff に届かない: $(jq -c .pending "$state")"
kanban config set chief_of_staff=t5 >/dev/null
ok 'deliverable: candidates の照合が外れていても（Chief of Staff の起き直しのあと）、gate を回さず返ったことを Chief of Staff に届ける'

# 5d. PR を出さない課題（検証・マージ後のレビュー）が、自分の commit を持たず、PR 無しで kanban review で返した: gate を回さず、
#     担当に push を求める fix を送らず、返ったことを Chief of Staff に届ける（PR が無いので通知は report）。
#     ほかの課題の PR（branch が違う）を報告に書こうとすると断る（書くと gate がその PR に書き、settle がマージ済みと読む）
nid=$(newtask 'マージ後のレビュー（PR を出さない）' person)
[ "$(jq -r .headRefName "$tmp/gh/view.json")" != "demo/$nid" ] || die 'PR 7 がこの課題の branch を指している（前提）'
r=0; as_worker "$nid" report --pr https://github.com/example/app/pull/7 2>"$tmp/g1" || r=$?
[ "$r" = 1 ] && grep -q 'この課題の PR でない' "$tmp/g1" && [ ! -e "$L/issues/$nid/library/report.json" ] ||
    die "ほかの課題の PR を報告に書いた: rc=$r $(cat "$tmp/g1")"
as_worker "$nid" report
jq -e '.pr == null and (.commit | length) == 40' "$L/issues/$nid/library/report.json" >/dev/null || die "PR の無い報告の形が違う: $(cat "$L/issues/$nid/library/report.json")"
sends=$(nsent); posted=$(grep -c . "$tmp/gh/posted")
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$nid" && HC_TERMINAL_ID=t7 kanban review "$nid" >/dev/null)
dispatcher
[ ! -e "$L/issues/$nid/library/gate" ] && [ "$(grep -c . "$tmp/gh/posted")" = "$posted" ] || die '自分の commit の無い PR 無しの課題に gate を回した'
jq -e --arg t "$nid" 'has($t) | not' "$mergerec" >/dev/null || die "自分の commit の無い PR 無しの課題の gate を merge の記録に書いた: $(cat "$mergerec")"
[ "$(nsent)" = "$sends" ] || die "自分の commit の無い PR 無しの課題の担当に何か送った: $(tail -n 1 "$tmp/hc/sent")"
[ "$(pending "$nid" report)" != null ] || die "PR 無しで返ったことが Chief of Staff に届かない: $(jq -c .pending "$state")"
[ "$(kanban show "$nid" --json | jq -r .issue.status)" = review ] || die 'PR 無しの課題が review から動いた'
HC_TERMINAL_ID=t5 kanban done "$nid" >/dev/null; sed -i "/^t7 $nid\$/d" "$tmp/hc/live"   # あとの場面が数える動いている課題に残さない
ok 'PR を出さない課題（自分の commit が無い）は、PR 無しで返っても gate を回さず fix を送らず、通知 report で Chief of Staff に届く。ほかの課題の PR は報告に書けない'
# 前提の確かめ: 課題の branch の PR は報告に書ける（上の断りが、何でも断る形でないこと）
nid=$(newtask '自分の PR を書く' person)
work "$nid" docs/g.md
as_worker "$nid" report --pr https://github.com/example/app/pull/7 || die '課題の branch の PR を報告に書けない'
HC_TERMINAL_ID=t5 kanban done "$nid" --force >/dev/null; sed -i "/^t7 $nid\$/d" "$tmp/hc/live"

# 5e. PR を出すはずの課題（自分の commit がある）が PR 無しで kanban review で返したら、これまでどおり gate が fix を担当へ送る
nid=$(newtask 'PR を出し忘れた' person)
work "$nid" docs/e.md
as_worker "$nid" report
sends=$(nsent)
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$nid" && HC_TERMINAL_ID=t7 kanban review "$nid" >/dev/null)
dispatcher
[ "$(nsent)" = "$((sends + 1))" ] && grep -q "^t7"$'\t'".*$nid.*gate が fix を返した。理由: report.json に pr が無い" <<<"$(tail -n 1 "$tmp/hc/sent")" ||
    die "自分の commit がある PR 無しの課題に fix を送らない: $(tail -n 1 "$tmp/hc/sent" 2>/dev/null)"
HC_TERMINAL_ID=t5 kanban done "$nid" --force >/dev/null; sed -i "/^t7 $nid\$/d" "$tmp/hc/live"
ok 'PR を出すはずの課題（自分の commit がある）が PR 無しで返ったら、gate は「report.json に pr が無い」の fix を担当へ送る'

# 5f. 自分の commit がある課題でも、ほかの課題の branch の PR は報告に書けない。この直しの前に書かれた報告に入っていたら、
#     gate は記録も PR の印もコメントも書かず、理由の fix を担当へ送る
nid=$(newtask 'ほかの課題の PR を書いた' person)
work "$nid" docs/f.md
jq '.headRefName = "demo/D-9999"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
r=0; as_worker "$nid" report --pr https://github.com/example/app/pull/7 2>"$tmp/g1" || r=$?
[ "$r" = 1 ] && grep -q 'この課題の PR でない' "$tmp/g1" && [ ! -e "$L/issues/$nid/library/report.json" ] ||
    die "自分の commit がある課題の報告に、ほかの課題の PR を書いた: rc=$r $(cat "$tmp/g1")"
as_worker "$nid" report
jq '.pr = "https://github.com/example/app/pull/7"' "$L/issues/$nid/library/report.json" > "$tmp/rep.new" && mv "$tmp/rep.new" "$L/issues/$nid/library/report.json"   # 直しの前に書かれた報告
sends=$(nsent); posted=$(grep -c . "$tmp/gh/posted")
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$nid" && HC_TERMINAL_ID=t7 kanban review "$nid" >/dev/null)
dispatcher
[ ! -e "$L/issues/$nid/library/gate" ] && [ "$(grep -c . "$tmp/gh/posted")" = "$posted" ] || die "ほかの課題の PR に gate が書いた: $(tail -n 2 "$tmp/gh/posted")"
[ "$(nsent)" = "$((sends + 1))" ] && grep -q "^t7"$'\t'".*$nid.*この課題の PR でない" <<<"$(tail -n 1 "$tmp/hc/sent")" ||
    die "ほかの課題の PR を書いた担当に理由の fix を送らない: $(tail -n 1 "$tmp/hc/sent" 2>/dev/null)"
HC_TERMINAL_ID=t5 kanban done "$nid" --force >/dev/null; sed -i "/^t7 $nid\$/d" "$tmp/hc/live"
gh_reset
ok 'ほかの課題の branch の PR を報告に書いた課題には、gate は PR に何も書かず、理由の fix を担当へ送る'

# 5g. この直しより前の報告に、ほかの課題のマージ済みの PR が入っていた。settle はこの課題を片付けない（結果と手直しの記録に混ぜない）。
#     担当が --pr を付けずに報告を書き直すと、その pr を引き継がずに外す（断ると担当に外す手が無い）
nid=$(newtask 'ほかの課題のマージ済みの PR を持つ' person)
work "$nid" docs/g.md
jq '.headRefName = "demo/D-9999"' "$tmp/gh/view.json" > "$tmp/gh/view.new" && mv "$tmp/gh/view.new" "$tmp/gh/view.json"
as_worker "$nid" report
jq '.pr = "https://github.com/example/app/pull/7"' "$L/issues/$nid/library/report.json" > "$tmp/rep.new" && mv "$tmp/rep.new" "$L/issues/$nid/library/report.json"   # 直しの前に書かれた報告
echo "$head" > "$tmp/gh/merged"
watch_due "$nid"; dispatcher
kanban show "$nid" --json | jq -e '.issue.status == "doing"' >/dev/null || die "ほかの課題のマージ済みの PR で、この課題を片付けた: $(kanban show "$nid" --json | jq -c .issue.status)"
[ "$(recorded "$nid" merged)" = null ] && [ "$(pending "$nid" merged)" = null ] || die "ほかの課題のマージを、この課題の merged として知らせた: $(recorded "$nid" merged)"
[ ! -e "$L/issues/$nid/library/outcome.json" ] && [ ! -e "$(cj "$nid")" ] || die 'ほかの課題のマージを、この課題の結果か手直しの記録に書いた'
grep -q "$nid の report.json の PR .* はこの課題の PR でない" "$tmp/dispatcher.log" || die "片付けない理由をログに書かない: $(tail -n 3 "$tmp/dispatcher.log")"
out=$(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$nid" && HC_TERMINAL_ID=t7 "$andon" issue report "$nid" <<<'## Report')
grep -q 'この課題の PR でないので引き継がない' <<<"$out" && jq -e '(.pr // "") == ""' "$L/issues/$nid/library/report.json" >/dev/null ||
    die "報告を書き直しても、ほかの課題の PR を引き継いだ: $out $(jq -c .pr "$L/issues/$nid/library/report.json")"
rm -f "$tmp/gh/merged"; HC_TERMINAL_ID=t5 kanban done "$nid" --force >/dev/null; sed -i "/^t7 $nid\$/d" "$tmp/hc/live"
gh_reset
ok '直しの前の報告に入っていたほかの課題のマージ済みの PR では、settle は課題を片付けず、報告を書き直すとその pr を引き継がない'

# 5h. 報告の課題（deliverable: report を Chief of Staff が書いた。検証・マージ後のレビュー）は、自分の commit があって
#     報告の commit が既定の branch に入っていなくても、PR 無しで返れば gate を回さず、fix も merge の記録も無く、通知 report で
#     Chief of Staff に届く（ADR-0066 決めたこと 7・受け入れ条件 4）。同じ状態の PR の課題に fix が届くのは 5e、commit が既定の
#     branch に入っている PR の課題に回さないのは 5d。担当が書いた report は PR の課題と同じに fix、pr のある報告の課題は gate を回す
nid=$(newtask 'マージ後のレビュー（報告の課題）' person)
HC_TERMINAL_ID=t5 kanban set "$nid" deliverable=report >/dev/null
work "$nid" docs/h.md
as_worker "$nid" report
git -C "$app" fetch -q origin
! git -C "$app" merge-base --is-ancestor "$(jq -r .commit "$L/issues/$nid/library/report.json")" origin/main || die '報告の commit が既定の branch に入っている（前提）'
sends=$(nsent); posted=$(grep -c . "$tmp/gh/posted")
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$nid" && HC_TERMINAL_ID=t7 kanban review "$nid" >/dev/null)
dispatcher
[ ! -e "$L/issues/$nid/library/gate" ] && [ "$(grep -c . "$tmp/gh/posted")" = "$posted" ] || die 'PR の無い報告の課題に gate を回した'
jq -e --arg t "$nid" 'has($t) | not' "$mergerec" >/dev/null || die "PR の無い報告の課題の gate を merge の記録に書いた: $(cat "$mergerec")"
[ "$(nsent)" = "$sends" ] || die "PR の無い報告の課題の担当に何か送った: $(tail -n 1 "$tmp/hc/sent")"
[ "$(pending "$nid" report)" != null ] || die "PR の無い報告の課題が返ったことが Chief of Staff に届かない: $(jq -c .pending "$state")"
[ "$(kanban show "$nid" --json | jq -r .issue.status)" = review ] || die 'PR の無い報告の課題が review から動いた'
HC_TERMINAL_ID=t5 kanban done "$nid" --force >/dev/null; sed -i "/^t7 $nid\$/d" "$tmp/hc/live"
# 担当が自分で書いた report は信じない: PR の課題と同じに「report.json に pr が無い」の fix が届き、外れた理由が添わる
nid=$(newtask '担当が report を書いた' person)
HC_TERMINAL_ID=t7 kanban set "$nid" deliverable=report >/dev/null
work "$nid" docs/h2.md
as_worker "$nid" report
sends=$(nsent)
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$nid" && HC_TERMINAL_ID=t7 kanban review "$nid" >/dev/null)
dispatcher
[ "$(nsent)" = "$((sends + 1))" ] && grep -q "^t7"$'\t'".*$nid.*gate が fix を返した。理由: report.json に pr が無い.*deliverable: report を書いたのが Chief of Staff でない" <<<"$(tail -n 1 "$tmp/hc/sent")" ||
    die "担当が report を書いた PR 無しの課題に fix を送らない: $(tail -n 1 "$tmp/hc/sent" 2>/dev/null)"
HC_TERMINAL_ID=t5 kanban done "$nid" --force >/dev/null; sed -i "/^t7 $nid\$/d" "$tmp/hc/live"
# pr のある報告の課題は、PR の課題と同じに gate を回す
nid=$(newtask 'PR を出した報告の課題' person)
HC_TERMINAL_ID=t5 kanban set "$nid" deliverable=report >/dev/null
work "$nid" docs/h3.md
as_worker "$nid" report --pr https://github.com/example/app/pull/7
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$nid" && HC_TERMINAL_ID=t7 kanban review "$nid" >/dev/null)
dispatcher
jq -e --arg t "$nid" 'has($t)' "$mergerec" >/dev/null || die "pr のある報告の課題に gate を回さない: $(cat "$mergerec")"
HC_TERMINAL_ID=t5 kanban done "$nid" --force >/dev/null; sed -i "/^t7 $nid\$/d" "$tmp/hc/live"
ok '報告の課題は、自分の commit があっても PR 無しで返れば gate を回さず fix も merge の記録も無く通知 report で届く。担当が書いた report は fix、pr があれば gate を回す'

# 6. andon issue finish（オーナーがマージしたあと Chief of Staff が打つ）はレビュアーの子課題と detached worktree も片付ける
revs=$(kanban list --all --json | jq -r --arg p "$id" '[.[] | select(.parent == $p and .status != "done")] | length')
[ "$revs" -ge 2 ] && ls -d "$ANDON_WORKSPACE/.worktrees/app/demo-$id-r"* >/dev/null || die 'レビュアーの子課題・detached worktree が無い（前提）'
HC_TERMINAL_ID=t5 "$andon" issue finish "$id" >/dev/null
kanban list --all --json | jq -e --arg p "$id" 'all(.[] | select(.id == $p or .parent == $p); .status == "done")' >/dev/null || die '子課題が done でない'
! ls -d "$ANDON_WORKSPACE/.worktrees/app/demo-$id"* >/dev/null 2>&1 || die 'worktree が残った'
git -C "$app" show-ref --verify --quiet "refs/heads/demo/$id" || die 'マージしていない branch を消した'
ok 'andon issue finish はレビュアーの子課題と detached worktree も片付け、origin に入っていない branch は残す'
dispatcher
grep -q "$id の PR はマージされていないので影響を見ない" "$tmp/dispatcher.log" || die 'Chief of Staff が打った finish（done）を拾って andon issue impact を打っていない'
ok 'Chief of Staff が打った finish（done）も拾い、PR が MERGED でなければ影響を知らせない'

# 6b. kanban の worktree が repo の本体の checkout（git worktree list の先頭）を指していたら、finish は何も消さずに止まる
id=$(HC_TERMINAL_ID=t5 kanban add '本体を指す' --profile claude --repo github.com/example/app)
HC_TERMINAL_ID=t5 kanban set "$id" "worktree=$app" branch=main >/dev/null
if out=$(HC_TERMINAL_ID=t5 "$andon" issue finish "$id" 2>&1); then die "本体の checkout を指す課題を finish が片付けた: $out"; fi
grep -q 'repo の本体の checkout' <<<"$out" || die "止まった理由が本体の checkout でない: $out"
[ -d "$app/.git" ] && [ "$(git -C "$app" worktree list --porcelain | sed -n 1p)" = "worktree $app" ] || die '本体の checkout が消えた'
kanban show "$id" --json | jq -e '.issue.status != "done"' >/dev/null || die '止まったのに done にした'
ok 'andon issue finish は kanban の worktree が repo の本体の checkout なら、消さずに止まる'

park "$id"
# 7. 最初のメッセージが届かなければ（送れなかった・送ったが動き出さなかった）、端末にラベル first_message.sent=false を付けて
#    起動したことにし、次の見回りで1回だけ送り直す（担当と同じ。dispatcher.md §5）。課題も端末も二つにしない
for first in '{"sent":false,"reason":"t9 is still starting: its output has not settled"}' '{"sent":true,"started":false,"turn":1}'; do
  id=$(newtask "最初の文が届かない $(jq -r .sent <<<"$first")" auto)
  work "$id" docs/a.md
  as_worker "$id" report --pr https://github.com/example/app/pull/7
  as_worker "$id" review-request
  runs=$(grep -c '^run' "$tmp/hc/log")
  echo "$first" > "$tmp/hc/first"
  dispatcher
  rm "$tmp/hc/first"
  key="$id@$head"
  jq -e --arg k "$key" '.reviewers[$k] | .started == true and .reviewer_issue != null and .address != null' "$state" >/dev/null || die "ラベルを付けたのに起動したことにならない（$first）: $(jq -c --arg k "$key" '.reviewers[$k]' "$state")"
  addr=$(jq -r --arg k "$key" '.reviewers[$k].address' "$state")
  rev=$(jq -r --arg k "$key" '.reviewers[$k].reviewer_issue' "$state")
  grep -qx "$addr first_message.sent=false" "$tmp/hc/labels" || die "届いていない端末にラベルを付けていない（$first）"
  ! grep -q "^$addr	" "$tmp/hc/sent" 2>/dev/null || die "起動した回に送り直した（$first）"
  # 次の見回り: レビュアーは idle のまま（入力欄が空）。同じ端末へレビュアーの最初のメッセージを1回だけ送り、ラベルを外す
  printf '{"address":"%s","state":"live","status":{"state":"idle"},"status_ms":%s,"turn":1,"labels":{"first_message.sent":"false"}}\n' "$addr" "$(date +%s%3N)" > "$tmp/hc/term-$addr.json"
  dispatcher
  [ "$(grep -c '^run' "$tmp/hc/log")" = "$((runs + 1))" ] || die "二重に起動した（$first）"
  [ "$(grep -c "^$addr	\[dispatcher\] 課題 \`demo/$rev\`。" "$tmp/hc/sent")" = 1 ] || die "同じ端末へレビュアーの最初のメッセージを送り直していない（$first）"
  grep -q "^先に \`.*/skills/worker/SKILL.md\` を読む。" <<<"$(grep -A2 "^$addr	\[dispatcher\] 課題" "$tmp/hc/sent")" || die "送り直した文がレビュアーの最初のメッセージでない（$first）"
  grep -qx "$addr first_message.sent=" "$tmp/hc/labels" || die "送り直したのにラベルを外していない（$first）"
  # ラベルが外れたので、idle のままでももう送らない（外しそこねたときは控えの first が守る。first_test.go）
  printf '{"address":"%s","state":"live","status":{"state":"idle"},"status_ms":%s,"turn":1,"labels":{}}\n' "$addr" "$(date +%s%3N)" > "$tmp/hc/term-$addr.json"
  dispatcher
  [ "$(grep -c "^$addr	" "$tmp/hc/sent")" = 1 ] || die "二度送った（$first）"
  rm "$tmp/hc/term-$addr.json"
  [ "$(kanban list --all --json | jq --arg p "$id" '[.[] | select(.parent == $p)] | length')" = 1 ] || die "レビュアーの課題を二つ足した（$first）"
done
rm "$tmp/hc/labels" # 後ろの見出し（12）は labels の行を先頭から数える
ok '最初のメッセージが届かなければ（sent=false・sent=true でも動き出さない）ラベルを付け、次の見回りで idle のレビュアーへ1回だけ送り直す（課題も端末も二つにしない）'

# 8. fetch の一時の失敗は次の見回りでやり直す
id=$(newtask 'fetch が一度落ちる' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
runs=$(grep -c '^run' "$tmp/hc/log")
insteadof() { git config --global --remove-section "url.file://$2" 2>/dev/null || true; git config --global url."file://$1".insteadOf https://github.com/example/app; }
insteadof "$tmp/nowhere" "$tmp/origin"
dispatcher
insteadof "$tmp/origin" "$tmp/nowhere"
[ "$(grep -c '^run' "$tmp/hc/log")" = "$runs" ] && jq -e --arg k "$id@$head" '.reviewers[$k].failed | contains("fetch")' "$state" >/dev/null || die 'fetch に失敗したのに起動した・控えに失敗が無い'
dispatcher
[ "$(grep -c '^run' "$tmp/hc/log")" = "$((runs + 1))" ] && jq -e --arg k "$id@$head" '.reviewers[$k].started == true' "$state" >/dev/null || die 'fetch が戻ったのに起動しない'
! grep '^run ' "$tmp/hc/log" | tail -n 1 | grep -q 'herdr\.' || die "担当の端末のラベルが読めないのに herdr.space・herdr.tab を付けた: $(grep ^run "$tmp/hc/log" | tail -n 1)"
ok 'fetch の一時の失敗は控えで成功と分け、次の見回りで起動する（担当の端末のラベルが読めなければ herdr.space・herdr.tab を付けない）'

# 9. gate のあと Chief of Staff が merge: person に変えたら、マージせず次の見回りで gate から回し直す
gate_through() { # gate_through <id>: レビュアーが指摘なしで返し、担当が ready まで
    local rev; rev=$(kanban list --all --json | jq -r --arg p "$1" '[.[] | select(.parent == $p)] | last | .id')
    review_by "$rev" '[]'
    as_worker "$1" submit
}
gate_through "$id"
merges=$(wc -l < "$tmp/gh/merges")
echo "cd $PWD && HC_TERMINAL_ID=t5 kanban set $id merge=person >/dev/null" > "$tmp/gh/hook"
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] || die 'gate のあと merge: person に変えたのにマージした'
grep -q "$id をいまはマージしない.*予約キーが gate のあとに変わった" "$tmp/dispatcher.log" || die '止めた理由がログに無い'
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] && kanban show "$id" --json | jq -e '.issue.status == "review"' >/dev/null || die '回し直しでマージした'
[ "$(grep -c "^status .*$head" "$tmp/gh/posted")" = 2 ] || die 'gate を回し直していない'
ok 'gate のあと merge: person に変わったら gh pr merge を打たず、次の見回りで gate から回し直す（approve でも person なので止まる）'

park "$id"
# 9b. GitHub の checks が走っている間は待ち（マージしない・オーナーに回さない・控えに書かない）。通れば次の見回りでマージ
id=$(newtask 'CI を待つ' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
checks IN_PROGRESS
gate_through "$id"
merges=$(wc -l < "$tmp/gh/merges")
rest() { grep -cE '^api --paginate --slurp repos/[^ ]+/pulls/[0-9]+/files$|^pr diff |^api user|^api repos/[^/ ]+/[^/ ]+ |^api repos/[^/ ]+/[^/ ]+/compare/' "$tmp/gh/calls" || true; }   # gate が読む REST
: > "$tmp/gh/calls"
dispatcher
[ "$(rest)" = 3 ] || die "gate の1回で読む REST が files・diff・compare の3回でない: $(cat "$tmp/gh/calls")"
: > "$tmp/gh/calls"
dispatcher
dispatcher
[ "$(rest)" = 0 ] && grep -q '^api graphql ' "$tmp/gh/calls" || die "checks が走っている間の見回りで REST を読んだ・checks を読んでいない: $(cat "$tmp/gh/calls")"
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] && kanban show "$id" --json | jq -e '.issue.status == "review"' >/dev/null || die 'checks が走っているのにマージした'
[ "$(grep -c "$id の gate は GitHub の checks を待つ: GitHub の checks がまだ走っている: test" "$tmp/dispatcher.log")" = 1 ] &&
    [ "$(grep -c "$id は GitHub の checks を待つ（gate は回さない）" "$tmp/dispatcher.log")" = 2 ] || die 'wait のあと checks が走っている間も gate を回し直した'

[ ! -e "$L/issues/$id/library/questions" ] && [ ! -e "$L/issues/$id/library/gate" ] || die 'wait で問い・gate の記録を書いた'
checks COMPLETED SUCCESS
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = "$((merges + 1))" ] && kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null || die 'checks が通ったのにマージしない'
gh_reset
ok 'GitHub の checks が走っている間は gate が wait。merge の記録に決めたことを書かず問いも出さず、同じ head の checks が走っている間は gate を回さず（REST 0 回）、通ればマージする'

# 9c. checks が1つも無い（none）間も、review から github_checks_wait_minutes を過ぎるまでは gate を回さない（REST 0 回）。過ぎたら gate の needs_human
id=$(newtask 'CI がまだ付かない' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
echo '[]' > "$tmp/gh/rollup.json"
gate_through "$id"
: > "$tmp/gh/calls"
dispatcher
[ "$(rest)" = 3 ] && grep -q "$id の gate は GitHub の checks を待つ: GitHub の checks がまだ1つも無い" "$tmp/dispatcher.log" || die "none の wait で gate を回していない: $(cat "$tmp/gh/calls")"
: > "$tmp/gh/calls"
dispatcher
dispatcher
[ "$(rest)" = 0 ] && [ "$(grep -c "$id は GitHub の checks を待つ（gate は回さない）" "$tmp/dispatcher.log")" = 2 ] || die "checks が1つも無い間の見回りで REST を読んだ: $(cat "$tmp/gh/calls")"
cp "$L/log.jsonl" "$tmp/log.bak"   # review に入った時刻を昔にする（同じ長さの時刻なので読んだ位置はずれない）
jq -c --arg id "$id" 'if .id == $id and .change.status == "review" then .at = "2020-01-01T00:00:00Z" else . end' "$tmp/log.bak" > "$L/log.jsonl"
dispatcher
q=$L/issues/$id/library/questions/1.json
jq -e '.from == "gate" and (.facts | any(contains("1つも無いまま")))' "$q" >/dev/null || die "待ち時間を過ぎた none で gate の needs_human の問いが出ない: $(cat "$q" 2>/dev/null)"
checks COMPLETED SUCCESS
ok 'GitHub の checks が1つも無い間も、github_checks_wait_minutes を過ぎるまでは gate を回さず（REST 0 回）、過ぎたら gate が needs_human を返して問いになる'

# 9d. gate が gh の上限（rate limit）で落ちたら、問いにせず merge の記録に決めたことも書かず、gh api rate_limit の reset まで gate を回さない
id=$(newtask 'gh の上限' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
gate_through "$id"
reset=$(( $(date +%s) + 3600 ))
jq -n --argjson r "$reset" '{resources: {core: {limit: 5000, remaining: 4000, reset: ($r + 600)}, graphql: {limit: 5000, remaining: 0, reset: $r}}}' > "$tmp/gh/rate_limit.json"
printf 'GraphQL: API rate limit exceeded for user ID 1.\n' > "$tmp/gh/ghfail"
merges=$(wc -l < "$tmp/gh/merges")
dispatcher
jq -e --arg t "$id" --arg r "$(date -u -d "@$reset" +%Y-%m-%dT%H:%M:%SZ)" '.gh_reset == $r and
    ([.pending[] | select(.issue == $t and (.kind == "gate" or .kind == "asked"))] | length) == 0' "$state" >/dev/null &&
    jq -e --arg t "$id" '(.[$t].decision // "") == ""' "$mergerec" >/dev/null ||
    die "rate limit で控えに書いた・問いを出した・reset を graphql の値にしていない: $(jq -c '{gh_reset, pending: [.pending[] | select(.issue == "'"$id"'")]}' "$state")"
[ ! -e "$L/issues/$id/library/questions" ] && grep -q "$id の gate は gh の上限（rate limit）で落ちた" "$tmp/dispatcher.log" || die 'rate limit で問いを書いた・ログに無い'
rm "$tmp/gh/ghfail"
: > "$tmp/gh/calls"; : > "$tmp/gh/reads"
dispatcher
! grep -qx 'gate 7' "$tmp/gh/reads" && ! grep -q '^api graphql ' "$tmp/gh/calls" || die "reset の前に gate・checks を読んだ: $(cat "$tmp/gh/calls")"
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] && kanban show "$id" --json | jq -e '.issue.status == "review"' >/dev/null || die 'reset の前にマージした'
cp "$state" "$tmp/state.bak"; jq '.gh_reset = "2020-01-01T00:00:00Z"' "$tmp/state.bak" > "$state"   # reset を過ぎた
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = "$((merges + 1))" ] && kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null || die 'reset を過ぎても gate を回し直さない'
jq -e '(.gh_wait // 0) == 0' "$state" >/dev/null || die "上限で落ちずに gate が返ったのに gh_wait が残る: $(jq -c .gh_wait "$state")"
gh_reset
ok 'gate が gh の上限で落ちたら、問いにも merge の記録の決めたことにもせず、gh api rate_limit の reset まで回さない。過ぎたら回し直してマージする'

# 9d2. secondary rate limit（rate_limit の残りがある。Retry-After は gh の出力に出ない）は1分から待ち、続けて落ちるたびに倍にする
id=$(newtask 'gh の secondary 上限' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
gate_through "$id"
jq -n '{resources: {core: {remaining: 4000, reset: 0}, graphql: {remaining: 4000, reset: 0}}}' > "$tmp/gh/rate_limit.json"
printf 'gh: You have exceeded a secondary rate limit. Please wait a few minutes before you try again. (HTTP 403)\n' > "$tmp/gh/ghfail"
waited() { # waited <分>: gh_wait がその分で、gh_reset が今からおよそその分後
    jq -e --argjson m "$1" --argjson now "$(date +%s)" '.gh_wait == $m and ((.gh_reset | fromdate) - $now - $m * 60 | fabs) < 30' "$state" >/dev/null ||
        die "secondary rate limit の待ちが $1 分でない: $(jq -c '{gh_wait, gh_reset}' "$state")"
}
dispatcher; waited 1
cp "$state" "$tmp/state.bak"; jq '.gh_reset = "2020-01-01T00:00:00Z"' "$tmp/state.bak" > "$state"
dispatcher; waited 2
cp "$state" "$tmp/state.bak"; jq '.gh_reset = "2020-01-01T00:00:00Z"' "$tmp/state.bak" > "$state"
dispatcher; waited 4
[ ! -e "$L/issues/$id/library/questions" ] || die 'secondary rate limit で問いを書いた'
rm "$tmp/gh/ghfail"
cp "$state" "$tmp/state.bak"; jq '.gh_reset = "2020-01-01T00:00:00Z"' "$tmp/state.bak" > "$state"
dispatcher
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null && jq -e '(.gh_wait // 0) == 0' "$state" >/dev/null || die 'secondary rate limit が明けてもマージしない・gh_wait が残る'
gh_reset
ok 'secondary rate limit（Retry-After は読めない）は1分から待ち、続けて上限で落ちるたびに2分・4分と延ばし、明ければ回し直して待ちを戻す'

# 9e. rate limit 以外で gate が落ちた（終了コード 3）なら、今どおり needs_human の問い
id=$(newtask 'gh が落ちる' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
gate_through "$id"
printf 'HTTP 502: Bad Gateway\n' > "$tmp/gh/ghfail"
dispatcher
rm "$tmp/gh/ghfail"
jq -e '.from == "gate" and (.question | contains("判定できなかった"))' "$L/issues/$id/library/questions/1.json" >/dev/null &&
    jq -e '(.gh_reset // "") == ""' "$state" >/dev/null || die "rate limit でない終了コード 3 が needs_human の問いにならない: $(cat "$L/issues/$id/library/questions/1.json" 2>/dev/null)"
# ADR-0056 A7: 印が無いとオーナーもマージできないので、先頭（推奨）は「原因を直して回し直す」
jq -e '.options[0].pick == true and (.options[0].label | contains("原因を直してから回し直す")) and (.options[1].label | contains("オーナーが PR を読んで"))' "$L/issues/$id/library/questions/1.json" >/dev/null ||
    die "gate が判定できない問いの先頭が原因を直して回し直すでない: $(jq -c .options "$L/issues/$id/library/questions/1.json")"
ok 'rate limit でない gh の失敗で gate が落ちたら、今どおり needs_human の問いにする（上限の控えは付けない。先頭は原因を直して回し直す）'

# 9e-2. ほかの PR のマージと重なって gh pr merge が「Base branch was modified」で失敗した → 問いにせず、次の巡で gate から照合し直して打ち直す
basemod='GraphQL: Base branch was modified. Review and try the merge again. (mergePullRequest)'
tried() { grep -c -- "--match-head-commit $head\$" "$tmp/gh/merges" || true; }   # 今の head（$head）に gh pr merge を打った回数
no_question() { [ ! -e "$L/issues/$id/library/questions" ]; }
base_moved() { # base_moved <タイトル>: gate の approve のあと、1回目の gh pr merge が base の動きで失敗した所まで。id と head を置く
    id=$(newtask "$1" auto)
    printf '%s\n' "$basemod" > "$tmp/gh/mergefail"
    to_gate "$id" docs/a.md
    [ "$(tried)" = 1 ] || die "前提: gh pr merge を1回打っていない（$1）: $(tried)"
    no_question || die "base が動いただけの失敗を問いにした（$1）: $(cat "$L/issues/$id/library/questions/1.json")"
    jq -e --arg t "$id" '.[$t] | (.decision // "") == "" and .retries == 1 and .approved != ""' "$mergerec" >/dev/null ||
        die "打ち直しの回数を記録していない・決めたことにした（$1）: $(cat "$mergerec")"
    grep -q "$id をいまはマージしない.*base が動いて gh pr merge が通らなかった" "$tmp/dispatcher.log" || die "打ち直す理由がログに無い（$1）"
}
drop() { # drop: 場面の課題を片付ける（あとの場面の数に入れない）
    rm -f "$tmp/gh/mergefail"
    checks COMPLETED SUCCESS
    HC_TERMINAL_ID=t5 kanban done "$id" --force >/dev/null
}

base_moved 'マージが重なる'
rm "$tmp/gh/mergefail"   # base が落ち着いた
dispatcher
[ "$(tried)" = 2 ] || die "同じ head で打ち直していない: $(tried)"
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null && no_question || die "打ち直したのに片付かない・問いにした: $(tail -3 "$tmp/dispatcher.log")"
jq -e '.merged == true' "$L/issues/$id/library/gate/$head.json" >/dev/null || die '打ち直したマージを gate の記録に書いていない'
gh_reset
ok 'base が動いて gh pr merge が失敗したら問いにせず、次の巡で gate から照合し直し、同じ head でマージを打ち直して片付ける'

# 打ち直しを待つ間に merge の記録が消えた → gate の記録の approve を決め終えたと引き継がず、gate から回し直して打ち直す
base_moved '待つ間に merge の記録が消える'
rm "$tmp/gh/mergefail"
lost_merge_record "$id"
[ "$(tried)" = 2 ] || die "記録が消えたら approve を引き継いで止まり、打ち直さない: $(tried) $(cat "$tmp/merge.out")"
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null && no_question || die "記録が消えたあと打ち直して片付けない・問いにした: $(cat "$tmp/merge.out")"
gh_reset
ok '打ち直しを待つ間に merge の記録が消えても、gate の approve を決め終えたと読まず、gate から回し直して打ち直す'

# ADR-0056 A7（決めたこと 12）: 印を書いた直後で必須の check がまだ揃わず「the base branch policy prohibits the merge」で断られた → 同じく打ち直す
id=$(newtask '必須の check が揃う前' auto)
printf 'X Pull request example/app#7 is not mergeable: the base branch policy prohibits the merge.\n' > "$tmp/gh/mergefail"
to_gate "$id" docs/a.md
no_question && jq -e --arg t "$id" '.[$t].retries == 1' "$mergerec" >/dev/null && grep -q "$id をいまはマージしない.*必須の check がまだ揃わず gh pr merge が通らなかった" "$tmp/dispatcher.log" ||
    die "必須の check で断られたマージを打ち直しにしない: $(cat "$mergerec") $(grep "$id" "$tmp/dispatcher.log" | tail -2)"
rm "$tmp/gh/mergefail"
dispatcher
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null && no_question && [ "$(tried)" = 2 ] || die "必須の check が揃ったあと打ち直して片付けない: $(tail -3 "$tmp/dispatcher.log")"
gh_reset
ok '必須の check で断られた gh pr merge（the base branch policy prohibits the merge）も問いにせず、次の巡で gate から照合し直して打ち直す（ADR-0056 A7）'

base_moved '打ち直す前に push される'
jq --arg h "$(printf 'e%.0s' $(seq 40))" '.headRefOid = $h' "$tmp/gh/view.json" > "$tmp/gh/v" && mv "$tmp/gh/v" "$tmp/gh/view.json"
merges=$(wc -l < "$tmp/gh/merges")
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] || die 'head が動いたのに打ち直した'
grep -q "^t7	\[gate\] $id（.*report.json の commit が PR の head と違う" "$tmp/hc/sent" || die '動いた head を担当へ返していない'
drop

base_moved '打ち直す前に衝突する'
jq '.mergeStateStatus = "DIRTY"' "$tmp/gh/view.json" > "$tmp/gh/v" && mv "$tmp/gh/v" "$tmp/gh/view.json"
dispatcher
[ "$(tried)" = 1 ] || die '衝突したのに打ち直した'
jq -e '.from == "gate" and (.facts | index("conflict"))' "$L/issues/$id/library/questions/1.json" >/dev/null || die '衝突が gate の問いになっていない'
drop

base_moved '打ち直す前に判定が変わる'
checks COMPLETED FAILURE
dispatcher
[ "$(tried)" = 1 ] || die 'gate の判定が fix に変わったのに打ち直した'
jq -e --arg t "$id" '.[$t] | .decision == "fix" and (.retries // 0) == 0' "$mergerec" >/dev/null || die "変わった判定を記録していない・回数を残した: $(cat "$mergerec")"
drop

base_moved '打ち直す前に委譲の外になる'
HC_TERMINAL_ID=t5 kanban set "$id" merge=person >/dev/null
dispatcher
[ "$(tried)" = 1 ] || die 'merge: person に変わったのに打ち直した'
drop
ok 'base が動いたあと head が動く・衝突する・gate の判定が変わる・merge: person になると、マージを打ち直さない'

# 打ち直しを待つ間にオーナーが同じ head でマージした → gate を回さず（fix を送らず）、settle が片付ける
base_moved '待つ間にオーナーがマージする'
rm "$tmp/gh/mergefail"
git -C "$tmp/origin" update-ref refs/heads/main "$head"; echo "$head" > "$tmp/gh/merged"
jq '.state = "MERGED"' "$tmp/gh/view.json" > "$tmp/gh/v" && mv "$tmp/gh/v" "$tmp/gh/view.json"
watch_due "$id"
dispatcher
[ "$(tried)" = 1 ] || die 'オーナーがマージしたのに打ち直した'
! grep -q "^t7	\[gate\] $id（" "$tmp/hc/sent" || die "オーナーがマージした課題の担当へ fix を送った: $(grep "\[gate\] $id（" "$tmp/hc/sent")"
jq -e '.decision == "approve" and (.merged // false) == false' "$L/issues/$id/library/gate/$head.json" >/dev/null || die 'オーナーのマージで gate の記録を書き換えた'
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null && no_question || die '待つ間のオーナーのマージを片付けない・問いにした'
gh_reset
ok '打ち直しを待つ間にオーナーが同じ head でマージしたら、fix も問いも出さずオーナーのマージとして片付ける'

# 同じく待つ間にオーナーがマージし、settle が片付ける前に merge の記録が消えた → 引き継がない approve でも gate を回さず（fix を送らず）、settle が片付ける
base_moved '待つ間にオーナーがマージして記録が消える'
rm "$tmp/gh/mergefail"
git -C "$tmp/origin" update-ref refs/heads/main "$head"; echo "$head" > "$tmp/gh/merged"
jq '.state = "MERGED"' "$tmp/gh/view.json" > "$tmp/gh/v" && mv "$tmp/gh/v" "$tmp/gh/view.json"
lost_merge_record "$id"
[ "$(tried)" = 1 ] || die "記録が消えたあと、オーナーがマージしたのに打ち直した: $(cat "$tmp/merge.out")"
! grep -q "^t7	\[gate\] $id（" "$tmp/hc/sent" || die "記録が消えたあと、オーナーがマージした課題の担当へ fix を送った: $(cat "$tmp/merge.out")"
watch_due "$id"
dispatcher
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null && no_question || die '記録が消えたあと、待つ間のオーナーのマージを片付けない・問いにした'
gh_reset
ok '打ち直しを待つ間にオーナーがマージし、merge の記録が消えても、gate を回さずオーナーのマージとして片付ける'

# ADR-0068 受け入れ条件 13（決めたこと 9）: 仕組みが働く repo で、dispatcher が自分でマージする approve の PR が既定の branch より遅れている。
# dispatcher は gh pr merge を打たずに列に入れ、取り込みを打ち、取り込んだ head を gate が判定し直してから gh pr merge を打つ。
# 判定し直しと gh pr merge の間に main が動いて断られたら、断りの文を読まずに PR を読み直し、遅れていれば問いを置かずに次の巡で取り込みを打つ
gh_scene '遅れた approve の PR を取り込んでからマージする'
jq -n '[{type: "required_status_checks", parameters: {strict_required_status_checks_policy: true,
  required_status_checks: [{context: "tests"}, {context: "andon/gate"}]}}]' > "$tmp/gh/rules.json"
main_moves() { # main_moves <ファイル>: GitHub の側で別の PR が main に入り、PR の分かれ目より main が進む
    git clone -q "$tmp/origin" "$tmp/mm" && echo m > "$tmp/mm/$1" && git -C "$tmp/mm" add -A && git -C "$tmp/mm" commit -qm "別の PR $1" &&
        git -C "$tmp/mm" push -q origin HEAD:main || die "main_moves: main を進められない: $1"
    rm -rf "$tmp/mm"
    echo '{"ahead_by":1,"files":[{"filename":"docs/m.md","previous_filename":null}]}' > "$tmp/gh/compare.json"
}
updates() { grep -c '^api -X PUT repos/example/app/pulls/7/update-branch ' "$tmp/gh/calls" || true; }   # 取り込みを打った回数
id=$(newtask '遅れた PR を取り込んでからマージする' auto)
main_moves "m1-$id.md"
# 取り込み: GitHub の側で PR の branch に main を取り込み、PR の head を動かす（遅れは無くなる）
cat > "$tmp/gh/updatehook" <<EOF
git clone -q "$tmp/origin" "$tmp/carry" && git -C "$tmp/carry" checkout -q -b pr "origin/demo/$id" &&
    git -C "$tmp/carry" merge -q --no-edit origin/main && git -C "$tmp/carry" push -q origin "HEAD:demo/$id" || exit 1
h=\$(git -C "$tmp/carry" rev-parse HEAD); rm -rf "$tmp/carry"
jq --arg h "\$h" '.headRefOid = \$h' "$tmp/gh/view.json" > "$tmp/gh/v" && mv "$tmp/gh/v" "$tmp/gh/view.json"
rm -f "$tmp/gh/compare.json"
EOF
: > "$tmp/dispatcher.log"; u0=$(updates)
to_gate "$id" docs/a.md; h0=$head
jq -e '.decision == "approve" and .reserve_update == true and .base_ahead == 1' "$L/issues/$id/library/gate/$h0.json" >/dev/null ||
    die "前提: 働く repo で遅れた PR を gate が approve していない: $(jq -c '{decision, reasons, reserve_update, base_ahead}' "$L/issues/$id/library/gate/$h0.json")"
[ ! -e "$tmp/gh/merges" ] || ! grep -q -- "--match-head-commit $h0\$" "$tmp/gh/merges" || die '遅れた PR に gh pr merge を打った'
[ "$(hv "$id")" = "approve $h0" ] && jq -e --arg t "$id" '.[$t].approved != null and .[$t].approved != ""' "$mergerec" >/dev/null ||
    die "遅れた PR を approve のまま列に置いていない: $(jq -c --arg t "$id" '.[$t]' "$mergerec")"
grep -q "$id をいまはマージしない: PR が既定の branch（main）より遅れている。列で取り込みを待ち" "$tmp/dispatcher.log" || die "列で取り込みを待つ理由がログに無い: $(grep "$id" "$tmp/dispatcher.log")"
# 次の PR の読みで列に入る（列に初めて見えた読みでは、まだ取り込みを打たない）
watch_due "$id"; dispatcher
[ "$(updates)" = "$u0" ] || die '列に初めて見えた読みで取り込みを打った'
jq -e --arg t "$id" --arg h "$h0" '.[$t].queue | .head == $h and .behind == true and .ready == true and (.reserved // false) == false' "$settled" >/dev/null ||
    die "遅れた approve の PR が列に入っていない: $(jq -c --arg t "$id" '.[$t]' "$settled")"
# 次の読み: 列の先頭として取り込みを打つ（gate の判定した head を expected_head_sha に）
watch_due "$id"; dispatcher
[ "$(updates)" = $((u0 + 1)) ] && grep -q "^api -X PUT repos/example/app/pulls/7/update-branch -f expected_head_sha=$h0\$" "$tmp/gh/calls" ||
    die "遅れた approve の PR に取り込みを打っていない: $(grep "$id" "$tmp/dispatcher.log" | tail -3)"
h1=$(jq -r .headRefOid "$tmp/gh/view.json"); [ "$h1" != "$h0" ] || die '前提: 取り込みで PR の head が動いていない'
# 取り込んだ head の検査を待つ間は、列に残る（Ready でない）。gate が判定し直すまでマージしない
[ "$(hv "$id")" = "approve $h0" ] || die "取り込んだ head の判定の前に記録を変えた: $(hv "$id")"
watch_due "$id"; dispatcher   # merge は head をまだ聞かない（1 分たっていない）。settle だけが取り込んだ head を読む
jq -e --arg t "$id" --arg h0 "$h0" --arg h1 "$h1" '.[$t].queue | .head == $h1 and .from == $h0 and .updated != null and (.ready // false) == false and .waiting == "checks"' "$settled" >/dev/null ||
    die "取り込んだ head の判定を待つ間、列に残って取り込みの検査を待っていない: $(jq -c --arg t "$id" '.[$t]' "$settled")"
[ "$(updates)" = $((u0 + 1)) ] || die '取り込んだ head を gate が判定する前に、取り込みを打ち直した'
# 次の巡: merge が head の動きに気づいて gate を回し直し、取り込んだ head を approve と判定し直してから gh pr merge を打つ。
# その間に別の PR が main に入って、GitHub が遅れで断る
cat > "$tmp/gh/mergehook" <<EOF
git clone -q "$tmp/origin" "$tmp/mm" && echo m > "$tmp/mm/m2-$id.md" && git -C "$tmp/mm" add -A && git -C "$tmp/mm" commit -qm '別の PR m2' &&
    git -C "$tmp/mm" push -q origin HEAD:main || exit 1
rm -rf "$tmp/mm"
echo '{"ahead_by":1,"files":[{"filename":"docs/m.md","previous_filename":null}]}' > "$tmp/gh/compare.json"
EOF
printf 'X Pull request example/app#7 is not mergeable: the head branch is not up to date with the base branch.\n' > "$tmp/gh/mergefail"
mpoll "$id"; dispatcher
jq -e --arg h "$h0" '.decision == "approve" and .carried_from == $h' "$L/issues/$id/library/gate/$h1.json" >/dev/null ||
    die "取り込んだ head を gate が判定し直していない: $(jq -c '{decision, reasons, carried_from}' "$L/issues/$id/library/gate/$h1.json" 2>&1)"
[ "$(grep -c -- '--match-head-commit' "$tmp/gh/merges")" -ge 1 ] && [ "$(tail -n 1 "$tmp/gh/merges" | grep -c -- "--match-head-commit $h1\$")" = 1 ] ||
    die "取り込んだ head に gh pr merge を打っていない: $(tail -n 2 "$tmp/gh/merges")"
! grep -q -- "--match-head-commit $h0\$" "$tmp/gh/merges" || die '取り込む前の head に gh pr merge を打った'
# 順: 取り込み → 取り込んだ head の判定 → gh pr merge（ログの行の並びで見る）
nu=$(grep -n "$id の PR に既定の branch を取り込ませた（head ${h0:0:12}" "$tmp/dispatcher.log" | sed -n '1s/:.*//p' || true)
ng=$(grep -n "$id の gate は取り込みの形の head ${h1:0:12} で前の判定（approve）を引き継いだ" "$tmp/dispatcher.log" | sed -n '1s/:.*//p' || true)
nm=$(grep -n "$id をいまはマージしない: gh pr merge が通らず、読み直した PR は既定の branch（main）より遅れている。問いにせず" "$tmp/dispatcher.log" | sed -n '1s/:.*//p' || true)
[ -n "$nu" ] && [ -n "$ng" ] && [ -n "$nm" ] && [ "$nu" -lt "$ng" ] && [ "$ng" -lt "$nm" ] ||
    die "取り込み・判定し直し・gh pr merge の順でない（$nu $ng $nm）: $(grep "$id" "$tmp/dispatcher.log")"
# 断られても問いを置かない。approve のまま列に戻る
no_question || die "遅れで断られた gh pr merge を問いにした: $(cat "$L/issues/$id/library/questions/1.json")"
[ "$(pending "$id" asked)" = null ] || die "遅れで断られた gh pr merge で問いの通知を積んだ: $(pending "$id" asked)"
[ "$(hv "$id")" = "approve $h1" ] && kanban show "$id" --json | jq -e '.issue.status == "review"' >/dev/null ||
    die "断られたあと approve のまま列に戻していない: $(hv "$id")"
rm "$tmp/gh/mergefail"
# 次の巡: 取り込みからやり直す（取り込んだ head を expected_head_sha に）
watch_due "$id"; dispatcher
grep -q "^api -X PUT repos/example/app/pulls/7/update-branch -f expected_head_sha=$h1\$" "$tmp/gh/calls" && [ "$(updates)" = $((u0 + 2)) ] ||
    die "断られたあと次の巡で取り込みを打っていない: $(grep "$id" "$tmp/dispatcher.log" | tail -3)"
h2=$(jq -r .headRefOid "$tmp/gh/view.json"); [ "$h2" != "$h1" ] || die '前提: 2 回目の取り込みで PR の head が動いていない'
mpoll "$id"; dispatcher
[ "$(tail -n 1 "$tmp/gh/merges" | grep -c -- "--match-head-commit $h2\$")" = 1 ] || die "2 回目に取り込んだ head に gh pr merge を打っていない: $(tail -n 2 "$tmp/gh/merges")"
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null && no_question || die "取り込んでからのマージで片付かない・問いにした: $(grep "$id" "$tmp/dispatcher.log" | tail -3)"
jq -e '.merged == true' "$L/issues/$id/library/gate/$h2.json" >/dev/null || die '取り込んだ head のマージを gate の記録に書いていない'
gh_reset
ok '働く repo で遅れた approve の PR は、取り込み・取り込んだ head の判定・gh pr merge の順に打たれ、gh pr merge が遅れで断られても問いを置かずに次の巡で取り込み直す（ADR-0068 受け入れ条件 13）'

base_moved '待つ間に gate が落ちる'
printf 'HTTP 502: Bad Gateway\n' > "$tmp/gh/ghfail"
dispatcher
rm "$tmp/gh/ghfail"
jq -e '.question | contains("判定できなかった")' "$L/issues/$id/library/questions/1.json" >/dev/null || die '落ちた gate が問いにならない'
jq -e --arg t "$id" '.[$t] | (.approved // "") == "" and (.retries // 0) == 0' "$mergerec" >/dev/null || die "問いにしたのに approve の待ちを残した（10 分で止まったと届く）: $(cat "$mergerec")"
printf 'HTTP 502: Bad Gateway\n' > "$tmp/gh/ghfail"   # まだ落ちる間に merge の記録が消えても、判定できなかった問いを出し直さない
lost_merge_record "$id"
rm "$tmp/gh/ghfail"
[ ! -e "$L/issues/$id/library/questions/2.json" ] || die "判定できなかった問いのあとに記録が消えたら、問いを出し直した: $(cat "$tmp/merge.out")"
drop
ok '打ち直しを待つ間に gate が落ちて問いにしたら、approve の待ちと回数を残さない'

base_moved '重なり続ける'
checks IN_PROGRESS   # checks を待つ巡は打たず、回数も忘れない
dispatcher
[ "$(tried)" = 1 ] || die 'checks を待つ間に打ち直した'
checks COMPLETED SUCCESS
dispatcher; dispatcher
[ "$(tried)" = 3 ] && no_question || die "上限の内で問いにした・打ち直していない: $(tried)"
dispatcher
[ "$(tried)" = 4 ] || die "上限（打ち直し 3 回）まで打っていない: $(tried)"
jq -e '.from == "gate" and .kind == "irreversible" and (.question | contains("dispatcher がマージできなかった")) and (.facts[0] | contains("Base branch was modified"))' \
    "$L/issues/$id/library/questions/1.json" >/dev/null || die "上限を超えた失敗がオーナーへの問いにならない: $(cat "$L/issues/$id/library/questions/1.json" 2>/dev/null)"
dispatcher
[ "$(tried)" = 4 ] || die '上限を超えても打ち直した'
jq -e --arg t "$id" '.[$t] | .decision == "approve" and (.retries // 0) == 0 and (.approved // "") == ""' "$mergerec" >/dev/null || die "決めたあとに待ちを残した: $(cat "$mergerec")"
lost_merge_record "$id"   # 問いを出したあとに記録が消えても、gate の記録を引き継いで打ち直さず、問いを出し直さない
[ "$(tried)" = 4 ] && [ ! -e "$L/issues/$id/library/questions/2.json" ] || die "問いを出した approve の記録が消えたら、打ち直した・問いを出し直した: $(tried) $(cat "$tmp/merge.out")"
gh_reset
ok 'base が動き続けたら打ち直しは 3 回までで、checks を待っても回数を忘れず、超えたら今までどおりオーナーへの問いにする'
# Chief of Staff が原因を直し、担当が同じ head で ready し直した回でまた base が動き、待つ間に記録が消えた → 前の review 入りの問いで決め終えたと読まない
HC_TERMINAL_ID=t5 kanban answer "$id#1" 'Chief of Staff が原因を直した。ready し直す' >/dev/null
HC_TERMINAL_ID=t7 kanban received "$id#1" >/dev/null
rm -f "$tmp/gh/mergefail"   # 同じ review 入りで問いを受け取ったあとに記録が消えても、問いを出した行で決め終えたと読み、打ち直さない
lost_merge_record "$id"
[ "$(tried)" = 4 ] && [ ! -e "$L/issues/$id/library/questions/2.json" ] || die "受け取った問いのあとに記録が消えたら、打ち直した・問いを出し直した: $(tried) $(cat "$tmp/merge.out")"
printf '%s\n' "$basemod" > "$tmp/gh/mergefail"
(cd "$ANDON_WORKSPACE/.worktrees/app/demo-$id" && HC_TERMINAL_ID=t7 kanban start "$id" >/dev/null)
as_worker "$id" submit
dispatcher
[ "$(tried)" = 5 ] && jq -e --arg t "$id" '.[$t] | (.decision // "") == "" and .retries == 1' "$mergerec" >/dev/null ||
    die "前提: ready し直した回で gate が approve して打ち直しを待っていない: $(tried) $(jq -c --arg t "$id" '.[$t]' "$mergerec")"
rm "$tmp/gh/mergefail"
lost_merge_record "$id"
[ "$(tried)" = 6 ] || die "ready し直した回の記録が消えたら、前の回の問いで approve を引き継いで止まった: $(tried) $(cat "$tmp/merge.out")"
kanban show "$id" --json | jq -e '.issue.status == "done"' >/dev/null && [ ! -e "$L/issues/$id/library/questions/2.json" ] ||
    die "ready し直した回の記録が消えたあと打ち直して片付けない・問いにした: $(cat "$tmp/merge.out")"
gh_reset
ok '同じ head で ready し直した回の打ち直しを待つ間に merge の記録が消えても、前の review 入りの問いで決め終えたと読まず、打ち直して片付ける'

# 似た文の失敗は今までどおり1回で問いにする
for why in 'GraphQL: Pull Request is not mergeable (mergePullRequest)' \
    'GraphQL: Head branch was modified. Review and try the merge again. (mergePullRequest)' 'HTTP 502: Bad Gateway'; do
    id=$(newtask 'ほかの失敗' auto)
    printf '%s\n' "$why" > "$tmp/gh/mergefail"
    to_gate "$id" docs/a.md
    dispatcher
    [ "$(tried)" = 1 ] || die "ほかの失敗で打ち直した: $why"
    jq -e --arg w "$why" '.from == "gate" and (.facts[0] | contains($w))' "$L/issues/$id/library/questions/1.json" >/dev/null || die "ほかの失敗が問いにならない: $why"
    drop
done
ok 'base の動きでない gh pr merge の失敗（衝突・head の動き・502）は、打ち直さず今までどおり問いにする'

# 9f.gate のあと checks が変わった・push されたら、マージの直前に読み直して打たない
# 遅い機械を写す: 前の場面までの課題の見張りの時刻を、実際の2分前にする（負荷が高いと、9e から 9f までに1分を超え、dispatcher はこう読む）。
# 時計が止まっていなければ、approve・needs_human のまま残った前の場面の課題の PR を聞き直し、head が動いたので gate を回し直す。
# その gate の書き込みが 9f の hook を先に使うと、9f の gate は checks の走り直しを見ずに終わる（揺れの元）
# 前提: 時計の確かめが何かを見るように、merge の記録に見張りの時刻を持ち、dispatcher が巡で回す（report.json のある）review の
# 前の場面の課題が要る。9f の前では park しない（退けると、時計が止まっていなくても聞き直す課題が無く、確かめが空振りする）
watched=0
for t in $(kanban list --all --json | jq -r '.[] | select(.status == "review") | .id'); do
    if [ -f "$L/issues/$t/library/report.json" ] && jq -e --arg t "$t" '.[$t].polled' "$mergerec" >/dev/null; then watched=$((watched + 1)); fi
done
[ "$watched" -ge 1 ] || die '9f の前提: 見張りの時刻を持ち dispatcher が回す前の場面の review の課題が無い（時計の確かめが何も見ない）'
ago=$(date -u -d '-2 min' +%Y-%m-%dT%H:%M:%SZ)
jq --arg a "$ago" 'map_values(if .polled then .polled = $a else . end)' "$mergerec" > "$mergerec.new" && mv "$mergerec.new" "$mergerec"
jq --arg a "$ago" 'map_values(if .at then .at = $a else . end)' "$settled" > "$settled.new" && mv "$settled.new" "$settled"
id=$(newtask 'CI が走り直す' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
n=$(polls) s=$(wc -l < "$tmp/gh/states")
dispatcher
[ "$(polls)" = "$n" ] && [ "$(wc -l < "$tmp/gh/states")" = $((s + 1)) ] ||
    die "前の場面の課題の PR を、実際に1分過ぎたので聞き直した（見張りの時計が止まっていない）: head $(( $(polls) - n )) 回・状態 $(( $(wc -l < "$tmp/gh/states") - s )) 回（9f の課題の初めの1回だけのはず）"
gate_through "$id"
merges=$(wc -l < "$tmp/gh/merges")
checks IN_PROGRESS; mv "$tmp/gh/rollup.json" "$tmp/gh/rollup-pending.json"; checks COMPLETED SUCCESS
echo "mv $tmp/gh/rollup-pending.json $tmp/gh/rollup.json" > "$tmp/gh/hook"  # gate が approve を書いたあとに走り直す
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] || die 'gate のあと checks が走り直したのにマージした'
grep -q "$id をいまはマージしない.*GitHub の checks が gate のあとに変わった（pending: test）" "$tmp/dispatcher.log" || die '止めた理由がログに無い'
checks COMPLETED SUCCESS
old=$head
echo "jq --arg h $(printf 'f%.0s' $(seq 40)) '.headRefOid = \$h' $tmp/gh/view.json > $tmp/gh/v && mv $tmp/gh/v $tmp/gh/view.json" > "$tmp/gh/hook"
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] || die 'gate のあと push されたのにマージした'
grep -q "$id をいまはマージしない.*PR の head が gate のあとに動いた（${old:0:12} → ffffffffffff）" "$tmp/dispatcher.log" || die '止めた理由がログに無い'
dispatcher
grep -q "^t7	\[gate\] $id（CI が走り直す）: gate が fix を返した。理由: .*report.json の commit が PR の head と違う" "$tmp/hc/sent" || die "回し直した gate が fix を担当へ返していない: $(tail -n 2 "$tmp/hc/sent" 2>/dev/null)"
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] || die '回し直しでマージした'
gh_reset
ok 'マージの直前に PR の head と GitHub の checks を読み直し、checks が変わった・head が動いたら打たない（回し直した gate が担当へ fix）'

# 10. gate のあとオーナーが委譲の merge を取り消したら、マージしない（回し直した gate は needs_human）
id=$(newtask '委譲が取り消される' auto)
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
as_worker "$id" review-request
dispatcher
gate_through "$id"
echo "cd $tmp/plant/projects/demo && env -u HC_TERMINAL_ID GIT_AUTHOR_NAME=o GIT_AUTHOR_EMAIL=owner@example.com $andon delegation narrow merge none --evidence x >$tmp/hook.out 2>&1" > "$tmp/gh/hook"
dispatcher
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] || die 'gate のあと委譲を取り消したのにマージした'
grep -q "$id をいまはマージしない.*委譲の merge が gate のあとに変わった（B → none）" "$tmp/dispatcher.log" || die '止めた理由がログに無い'
dispatcher
jq -e '.from == "gate" and (.facts | any(contains("delegation: merge=none")))' "$L/issues/$id/library/questions/1.json" >/dev/null || die '回し直した gate の needs_human が問いになっていない'
[ "$(wc -l < "$tmp/gh/merges")" = "$merges" ] || die 'マージした'
ok 'gate のあと委譲の merge が取り消されたら gh pr merge を打たず、回し直した gate の needs_human を問いにする'

# === フックで届ける・止める（P6b。dispatcher.md §3・§4、contract.md §9）===
# フックは package/hooks/ を Claude Code と同じに打つ（stdin にフックの入力の JSON、HC_TERMINAL_ID は自分の端末）
ln -sf "$andon" "$tmp/bin/andon"
hooks=$andon_root/package/hooks
term() { # term <addr> <状態> <turn> [<k=v>…]: 偽の hc get --json
    local a=$1 s=$2 n=$3; shift 3
    printf '%s\n' "$@" | jq -R 'select(. != "") | split("=") | {(.[0]): .[1]}' | jq -s --arg a "$a" --arg s "$s" --argjson n "$n" \
        '{address: $a, state: "live", status: {state: $s}, turn: $n, labels: (add // {})}' > "$tmp/hc/term-$a.json"
}
cos() { term t5 "$1" "$2" role=chief-of-staff project=demo; }
event() { # event <タイトル>: dispatcher が通知 report を積む出来事（担当が報告を書く。届ける kind）。id を返す
    local id; id=$(newtask "$1" person)
    work "$id" docs/a.md
    as_worker "$id" report --pr https://github.com/example/app/pull/7
    dispatcher
    pending "$id" report | jq -e . >/dev/null || die "$1: 通知が積まれていない"
    echo "$id"
}
sent() { cat "$tmp/hc/sent" 2>/dev/null | grep -c '^t5	'; }

park "$id"
# 11. turn 中の通知が Stop で届く（dispatcher は Chief of Staff に hc send しない）
cos working 3
id=$(event 'ターンの中の通知')
[ "$(sent)" = 0 ] || die 'working の Chief of Staff に hc send した'
out=$(HC_TERMINAL_ID=t5 sh "$hooks/stop" <<<'{"hook_event_name":"Stop","stop_hook_active":false,"last_assistant_message":"見た"}')
jq -e --arg id "$id" '(has("decision") | not) and .hookSpecificOutput.hookEventName == "Stop" and (.hookSpecificOutput.additionalContext | startswith("<news project=\"demo\">\n") and contains("\n\($id) report: 報告 ") and endswith("オーナーに言うことが無ければ `andon news ack` を打ち、文を書かずにターンを終える。\n</news>"))' <<<"$out" >/dev/null ||
    die "Stop が <news> を additionalContext で渡さない: $out"
jq -e '.pending == [] and .hook.terminal == "t5" and .hook.via == "stop"' "$state" >/dev/null || die '取り出した待ちが控えに残った・渡した turn を控えていない'
: >> "$tmp/hc/labels"
out=$(HC_TERMINAL_ID=t5 sh "$hooks/stop" <<<'{"stop_hook_active":true,"last_assistant_message":"<no-reply>"}')
[ -z "$out" ] || die "待ちが無いのに block した: $out"
! grep -qx 't5 news.replied=3' "$tmp/hc/labels" && jq -e 'has("hook") | not' "$state" >/dev/null || die '<no-reply> だけの答え（ack なし）に news.replied を書いた・確かめ済みにしない'
out=$(HC_TERMINAL_ID=t7 sh "$hooks/stop" <<<'{}')
[ -z "$out" ] || die "Chief of Staff でも担当でもない端末で何か出した: $out"
ok 'turn 中の通知は Chief of Staff の Stop フック（drain）が additionalContext で渡し（末尾は andon news ack の1行）、答えが <no-reply> だけでは news.replied を書かない'

# 12. 送信時に添えられる（UserPromptSubmit。委譲の一覧も同じ口で）
id=$(event '送信時の通知')
out=$(HC_TERMINAL_ID=t5 sh "$hooks/user-prompt-submit" <<<'{"hook_event_name":"UserPromptSubmit","prompt":"次は？"}')
jq -e --arg id "$id" '.hookSpecificOutput.hookEventName == "UserPromptSubmit" and (.hookSpecificOutput.additionalContext
    | contains("\($id) report:") and contains("<delegation project=\"demo\">\n{\"project\":\"demo\""))' <<<"$out" >/dev/null ||
    die "additionalContext に待ちと委譲が無い: $out"
jq -e '.pending == []' "$state" >/dev/null || die '添えた待ちが残った'
HC_TERMINAL_ID=t5 sh "$hooks/stop" <<<'{"last_assistant_message":"了解"}' >/dev/null
! grep -q 'news.replied=3$' "$tmp/hc/labels" || die 'オーナーへの答えに news.replied を書いた'
out=$(HC_TERMINAL_ID=t5 sh "$hooks/user-prompt-submit" <<<'{"prompt":"もう一つ"}')
jq -e '.hookSpecificOutput.additionalContext | (contains("<news") | not) and contains("<delegation")' <<<"$out" >/dev/null || die "待ちが無いときに委譲だけを添えない: $out"
out=$(HC_TERMINAL_ID=t5 PATH=/usr/bin:/bin sh "$hooks/user-prompt-submit" <<<'{}'); rc=$?
[ "$rc" = 0 ] && [ -z "$out" ] || die 'andon が無いときに通さない'
ok 'オーナーが送ったとき、待ちと委譲の一覧を UserPromptSubmit の additionalContext に添える（andon が無ければ通す）'

# 12a. core が起き直して dispatcher の端末の中身がシェルに替わっていたら、Chief of Staff のフックが片付けて起動し直す（シェルには打ち込まない）
sw=$(event 'シェルに替わった dispatcher の場面')   # 担当の Stop フックの場面が使う、報告済みの doing の課題。積んだ通知は Chief of Staff の Stop で渡しきる
HC_TERMINAL_ID=t5 sh "$hooks/stop" <<<'{"stop_hook_active":false,"last_assistant_message":"y"}' >/dev/null
HC_TERMINAL_ID=t5 sh "$hooks/stop" <<<'{"stop_hook_active":true,"last_assistant_message":"y"}' >/dev/null
echo '{"address":"t3","state":"live","argv":["/bin/sh"],"foreground":{"name":"sh","argv":["/bin/sh"]}}' > "$tmp/hc/term-dispatcher.json"
logs=$(wc -l < "$tmp/hc/log")
HC_TERMINAL_ID=t5 sh "$hooks/user-prompt-submit" <<<'{"prompt":"x"}' >/dev/null
got=$(tail -n +"$((logs + 1))" "$tmp/hc/log" | grep -v '^get \|^ls ')
want="keep t3 --off
kill t3
rm t3
run --bg --no-parent --no-notify --keep --name dispatcher --label role=dispatcher --label herdr.space=andon-demo --label herdr.tab=andon-demo-dispatcher --cwd $tmp/plant -- $andon dispatcher run"
[ "$got" = "$want" ] || die "シェルに替わった dispatcher を片付けて起動し直さない: $got"
! grep -q '^dispatcher	' "$tmp/hc/sent" || die 'dispatcher のシェルに打ち込んだ'
# フックは標準エラーを捨てるので、フックが打つ drain を直に打って、確かめの言葉（動いていないと読めば「確かめられない」）も見る
for form in run old; do
  fg_dispatcher "$form"
  logs=$(wc -l < "$tmp/hc/log")
  HC_TERMINAL_ID=t5 "$andon" dispatcher drain <<<'{"last_assistant_message":"x"}' >/dev/null 2>"$tmp/ensure.err"
  got=$(tail -n +"$((logs + 1))" "$tmp/hc/log")
  ! grep -q '^run \|^kill \|^rm ' <<<"$got" || die "中身が andon dispatcher（$form）の dispatcher を起動し直した"
  ! grep -q 'dispatcher の端末を確かめられない' "$tmp/ensure.err" || die "中身が andon dispatcher（$form）の dispatcher を動いていると読まない: $(cat "$tmp/ensure.err")"
done
fg_dispatcher
# 担当の Stop フック（stop-check）も同じ確かめを打つ（Chief of Staff の留守にも戻す。ADR-0017 決めたこと 8 の (e)）
sed -i '/^t5 /d' "$tmp/hc/live"
echo '{"address":"t3","state":"live","argv":["/bin/sh"],"foreground":{"name":"sh","argv":["/bin/sh"]}}' > "$tmp/hc/term-dispatcher.json"
echo '{"address":"t7","state":"live","labels":{"issue":"'"$sw"'"}}' > "$tmp/hc/term-t7.json"
logs=$(wc -l < "$tmp/hc/log")
HC_TERMINAL_ID=t7 sh "$hooks/stop" <<<'{}' >/dev/null
got=$(tail -n +"$((logs + 1))" "$tmp/hc/log" | grep -v '^get \|^ls ')
[ "$got" = "$want" ] || die "担当の Stop フックがシェルに替わった dispatcher を起動し直さない: $got"
rm "$tmp/hc/term-t7.json"; fg_dispatcher
echo "t5 chief-of-staff" >> "$tmp/hc/live"
ok 'dispatcher の端末の中身がシェルに替わっていたら、Chief of Staff のフック（drain）と担当の Stop フック（stop-check）が片付けて同じ名前・ラベルで起動し直す（シェルに打ち込まない・動いていれば触らない）'

# 12b. UserPromptSubmit で渡したあと turn が中断された（Stop が来ない）ら、次の送信で1回だけ届け直す。news.replied は渡した turn の答えにだけ
ups() { HC_TERMINAL_ID=t5 sh "$hooks/user-prompt-submit" <<<"{\"session_id\":\"s1\",\"prompt_id\":\"$1\",\"prompt\":\"x\"}" | jq -r '.hookSpecificOutput.additionalContext'; }
cstop() { HC_TERMINAL_ID=t5 sh "$hooks/stop" <<<"{\"session_id\":\"s1\",\"prompt_id\":\"$1\",\"stop_hook_active\":${3:-false},\"last_assistant_message\":\"$2\"}"; }
id=$(event '中断される送信')
labels=$(wc -l < "$tmp/hc/labels")
up=$(ups p1) && grep -q "$id report:" <<<"$up" || die '1回目の送信で渡さない'
jq -e '.hook.via == "prompt" and .hook.prompt_id == "p1" and (.hook.news | any(.kind == "report"))' "$state" >/dev/null || die '渡した <news> を turn の終わりまで控えに残さない'
# p1 は中断（Stop が来ない）。次の送信で届け直す
up=$(ups p2) && grep -q "$id report:" <<<"$up" || die '中断された turn の <news> を次の送信で届け直さない'
jq -e '(.hook.news // []) == [] and (.hook.again | any(.kind == "report"))' "$state" >/dev/null || die '届け直した分を控えていない'
# p2 も中断。届け直しは1回だけ
up=$(ups p3)
! grep -q "$id report:" <<<"$up" || die '届け直しを2回した'
cstop p3 '<no-reply>' >/dev/null
[ "$(wc -l < "$tmp/hc/labels")" = "$labels" ] || die '<news> を渡していない turn の <no-reply> に news.replied を書いた'
# 渡した turn と違う turn の Stop では書かない・渡した turn の Stop では書く
id=$(event '照合する送信')
ups p4 >/dev/null
cos working 6
out=$(cstop p0 'x')
[ "$(wc -l < "$tmp/hc/labels")" = "$labels" ] || die '別の turn（prompt_id 違い）の Stop で news.replied を書いた'
jq -e --arg id "$id" '(has("decision") | not) and (.hookSpecificOutput.additionalContext | contains("\($id) report:"))' <<<"$out" >/dev/null || die "確かめていない <news> をその Stop で届け直さない: $out"
term t5 working 6 role=chief-of-staff project=demo news.ack=6
r=$(grep -c 'news.replied' "$tmp/hc/labels" || true)
cstop p0 'x' true >/dev/null
grep -qx 't5 news.replied=6' "$tmp/hc/labels" && jq -e 'has("hook") | not' "$state" >/dev/null || die '届け直した turn の ack に news.replied を書かない'
cstop p0 'x' true >/dev/null
[ "$(grep -c 'news.replied' "$tmp/hc/labels")" = $((r + 1)) ] || die '確かめ済みの <news> に二度 news.replied を書いた'
ok '送信で渡した <news> は turn の Stop まで控えに残し、中断されたら次の送信で1回だけ届け直す。news.replied は prompt_id で照合した turn だけ（違う turn の Stop では書かず届け直す）'

# 12c. andon news ack（ADR-0010 決めたこと 4〜6）: Chief of Staff の端末だけに news.ack=<turn> を書き、
# 渡した turn に ack があれば答えの文に関わらず news.replied を書く（<no-reply> だけの答えでは書かない。ADR-0010 決めたこと 6・受け入れ条件 6）
replied() { grep -c 'news.replied' "$tmp/hc/labels"; }
cos working 7
out=$(HC_TERMINAL_ID=t5 "$andon" news ack) && tail -1 "$tmp/hc/labels" | grep -qx 't5 news.ack=7' || die "Chief of Staff の端末に news.ack=<turn> を書かない: $out"
term t7 working 1 project=demo issue=A-0001
labels=$(wc -l < "$tmp/hc/labels")
HC_TERMINAL_ID=t7 "$andon" news ack >/dev/null 2>&1 && die 'Chief of Staff でない端末の ack が 0 で終わった'
[ "$(wc -l < "$tmp/hc/labels")" = "$labels" ] || die 'Chief of Staff でない端末に news.ack を書いた'
# 渡し中が無い（控えに hook が無い）ときの ack は news.replied を書かせない
n=$(replied) a=$(jq '.replied.ack // 0' "$state")
term t5 working 7 role=chief-of-staff project=demo news.ack=7
HC_TERMINAL_ID=t5 sh "$hooks/stop" <<<'{"stop_hook_active":false,"last_assistant_message":"了解"}' >/dev/null
[ "$(replied)" = "$n" ] || die '渡し中が無いのに ack で news.replied を書いた'
# Stop で渡し（turn 8）、続きのターンで ack して人向けの文も返した: 文に関わらず書く。2回 ack しても1回だけ
id=$(event 'ack する通知')
term t5 working 8 role=chief-of-staff project=demo news.ack=7
cstop p8 '見た' | jq -e --arg id "$id" '.hookSpecificOutput.additionalContext | contains("\($id) report:")' >/dev/null || die 'Stop で <news> を渡さない'
jq -e '.hook.turn == 8 and .hook.ack_before == "7"' "$state" >/dev/null || die '渡したときの turn と news.ack を控えていない'
HC_TERMINAL_ID=t5 "$andon" news ack >/dev/null && HC_TERMINAL_ID=t5 "$andon" news ack >/dev/null || die 'ack が通らない'
term t5 working 8 role=chief-of-staff project=demo news.ack=8
cstop p8 '片付けた。オーナーへ言うことは無い' true >/dev/null
cstop p8 '片付けた。オーナーへ言うことは無い' true >/dev/null
[ "$(replied)" = $((n + 1)) ] && grep -qx 't5 news.replied=8' "$tmp/hc/labels" || die 'ack したターンに news.replied を1回だけ書かない'
# 確かめ済みの news.ack は消す（同じ turn の続きで次の <news> を渡したとき、2回目の ack も数えるため。A-0305）
tail -1 "$tmp/hc/labels" | grep -qx 't5 news.ack=' || die '確かめ済みの news.ack を消さない'
jq -e --argjson a "$a" '.replied.ack == $a + 1' "$state" >/dev/null || die 'ack で書いたことを控えに数えない'
# ack の無いターン（前のターンの値のまま）は書かない
id=$(event 'ack しない通知')
term t5 working 9 role=chief-of-staff project=demo news.ack=8
cstop p9 'x' >/dev/null
cstop p9 'オーナーへの答え' true >/dev/null
[ "$(replied)" = $((n + 1)) ] || die 'ack の無いターンに news.replied を書いた'
# <no-reply> の受け口は外した: ack が無ければ、答えが <no-reply> だけでも書かない・数えない
id=$(event '<no-reply> で答える通知')
cstop p9 'x' >/dev/null
cstop p9 '<no-reply>' true >/dev/null
[ "$(replied)" = $((n + 1)) ] && jq -e --argjson a "$a" '(.replied | has("no-reply") | not) and .replied.ack == $a + 1 and (has("hook") | not)' "$state" >/dev/null || die 'ack の無い <no-reply> だけの答えに news.replied を書いた・数えた'
# 同じ turn（Stop の block の続きは turn が進まない）で、渡す前にもう ack していたら、その ack は数えない
id=$(event '前の ack が残る通知')
term t5 working 9 role=chief-of-staff project=demo news.ack=9
cstop p9 'x' >/dev/null
cstop p9 'オーナーへの答え' true >/dev/null
[ "$(replied)" = $((n + 1)) ] || die '渡す前の同じ turn の ack で news.replied を書いた'
ok 'andon news ack は Chief of Staff の端末だけに news.ack=<turn> を書き、渡した turn に ack があれば文に関わらず news.replied を1回だけ書く（渡し中が無い・前の ack は数えない。<no-reply> だけの答えでは書かない）'

# 待ち役の道具（13a が使う）
waitf=$tmp/state/andon/dispatcher/demo.json.wait
wstart() { # wstart <名前> [<andon dispatcher wait の引数>…]: 待ち役を背景で起動する（引数が無ければフックの stop-wait そのもの）。終了コードは $tmp/<名前>.rc
    local n=$1; shift
    rm -f "$tmp/$n.rc" "$tmp/$n.err"
    if [ $# = 0 ]; then set -- sh "$hooks/stop-wait"; else set -- "$andon" dispatcher wait "$@"; fi
    (rc=0; HC_TERMINAL_ID=t5 "$@" </dev/null 2>"$tmp/$n.err" || rc=$?; echo $rc > "$tmp/$n.rc~"; mv "$tmp/$n.rc~" "$tmp/$n.rc") &
    local was; was=$(jq -r .token "$waitf" 2>/dev/null || true)
    for _ in $(seq 50); do   # 起きて届けを書いた（か、もう終わった）まで待つ
        [ -e "$tmp/$n.rc" ] && break
        t=$(jq -r .token "$waitf" 2>/dev/null || true); [ -n "$t" ] && [ "$t" != "$was" ] && break
        sleep 0.1
    done
}
wend() { # wend <名前> <秒>: 終わるまで待って終了コードを出す（終わらなければ空）
    for _ in $(seq $(( $2 * 10 ))); do [ -e "$tmp/$1.rc" ] && { cat "$tmp/$1.rc"; return; }; sleep 0.1; done
}
# 13a. 待ちが無い間・working の間は終わらない。次の待ち役が起きたら前のは 0 で終わる。止められたら 0。担当の端末では待たずに 0
cos done 6
wstart w2
sleep 1.5
[ -z "$(wend w2 0)" ] || die "待ちが無いのに待ち役が終わった: $(cat "$tmp/w2.rc")"
cos working 6
id=$(event '働いている間の通知')
sleep 1.5
[ -z "$(wend w2 0)" ] || die 'Chief of Staff が working の間に待ち役が終わった'
logs=$(wc -l < "$tmp/dispatcher.log")
dispatcher
! grep -q '待ち役がいない' <<<"$(tail -n +"$((logs + 1))" "$tmp/dispatcher.log")" || die '待ち役が生きているのに、いないとログに書いた'
wstart w3
[ "$(wend w2 5)" = 0 ] && [ ! -s "$tmp/w2.err" ] || die "次の待ち役が起きても、前の待ち役が静かに 0 で終わらない: $(cat "$tmp/w2.rc" "$tmp/w2.err" 2>/dev/null)"
[ -z "$(wend w3 1)" ] || die '新しい待ち役が残らない'
kill -TERM "$(jq -r .pid "$waitf")"
[ "$(wend w3 5)" = 0 ] && [ ! -e "$waitf" ] || die "止められた待ち役が 0 で終わらない・届けを残した: $(cat "$tmp/w3.rc" 2>/dev/null)"
term t7 idle 1 project=demo issue=A-0001
rc=0; HC_TERMINAL_ID=t7 timeout 5 sh "$hooks/stop-wait" </dev/null || rc=$?
[ "$rc" = 0 ] || die "担当の端末で待ち役が待った・0 で通さない: $rc"
rc=0; HC_TERMINAL_ID=t5 PATH=/usr/bin:/bin sh "$hooks/stop-wait" </dev/null || rc=$?
[ "$rc" = 0 ] || die 'andon が無いときに通さない'
ok '待ち役は待ちが無い間・working の間は終わらず、次の待ち役が起きたら前のは静かに 0、止められたら 0。Chief of Staff でない端末・andon が無ければ待たずに 0'

# 13c. プロバイダに切られた Chief of Staff を起動する StopFailure のフック（andon dispatcher rewake。ADR-0019 決めたこと 10）。
# 待って合図する筋と、待ち役と同時に合図しても <news> が1回だけなのは Go のテスト（rewake_test.go。待ちが分の単位）。ここはすぐ 0 で通す筋と、Stop で数え直す筋
rwf=$tmp/state/andon/dispatcher/demo.json.rewake
rw() { # rw <端末> <入力>: フックそのものを打って終了コードを出す（5 秒で切る。待ったら 124）
    local rc=0; HC_TERMINAL_ID=$1 timeout 5 sh "$hooks/stop-failure" <<<"$2" 2>"$tmp/rw.err" || rc=$?; echo "$rc"
}
cos error 8
for in in '{"error":"authentication_failed"}' '{"error":"billing_error"}' '{}'; do
    [ "$(rw t5 "$in")" = 0 ] && [ ! -s "$tmp/rw.err" ] || die "ほかの error で起動した・待った: $in"
done
term t7 error 1 project=demo issue=A-0001
[ "$(rw t7 '{"error":"server_error"}')" = 0 ] || die '担当の端末で起動した・待った'
[ ! -e "$rwf" ] || die '起動しない入力で回数を数えた'
rc=0; HC_TERMINAL_ID=t5 PATH=/usr/bin:/bin sh "$hooks/stop-failure" <<<'{"error":"server_error"}' || rc=$?
[ "$rc" = 0 ] || die 'andon が無いときに通さない'
echo '{"count":4}' > "$rwf"
[ "$(rw t5 '{"error":"rate_limit"}')" = 0 ] && [ ! -s "$tmp/rw.err" ] || die '5 回目に起動した・待った'
grep -q 't5 はプロバイダに切られて 5 回目（rate_limit）。起動しない' "$rwf.log" || die "5 回目のログが無い: $(cat "$rwf.log" 2>/dev/null)"
cos done 8
HC_TERMINAL_ID=t5 sh "$hooks/stop" <<<'{"stop_hook_active":false}' >/dev/null
[ ! -e "$rwf" ] || die 'Chief of Staff の Stop（ターンが通った）で回数を数え直さない'
ok 'StopFailure のフックは、ほかの error・担当の端末・andon が無いときは待たずに 0、5 回目は 0 とログ1行。Chief of Staff の Stop で回数を数え直す'

# 14. doing で報告無しの Stop が block（担当・レビュアーの Stop フック。stop-check）
id=$(newtask '止まる前に報告する' person)
wt=$ANDON_WORKSPACE/.worktrees/app/demo-$id
term t7 idle 1 project=demo "issue=$id"
stop() { (cd "$wt" && HC_TERMINAL_ID=t7 sh "$hooks/stop" <<<"{\"stop_hook_active\":${1:-false}}"); }
out=$(stop)
jq -e --arg id "$id" '.decision == "block" and (.reason | startswith("\($id) は doing のまま"))' <<<"$out" >/dev/null || die "報告の無い doing の Stop が block しない: $out"
work "$id" docs/a.md
as_worker "$id" report --pr https://github.com/example/app/pull/7
[ -z "$(stop)" ] || die '報告を書いたのに block した'
[ -n "$(stop)" ] || die '前回の通過のあと報告も問いも無い（次のターン）のに通した'
restart "$id"
[ -n "$(stop)" ] || die '直しで doing に戻ったのに、報告の前の Stop を通した'
(cd "$wt" && HC_TERMINAL_ID=t7 "$andon" issue ask "$id" - <<<'{"kind":"line","question":"どちらにする？","facts":["x"],"options":[{"label":"A","pick":true},{"label":"B"}]}' >/dev/null)
[ -z "$(stop)" ] || die '問いを書いたのに block した'
restart "$id"
stop >/dev/null; stop true >/dev/null; stop true >/dev/null
[ -z "$(stop true)" ] || die '続けて止める回数の上限を超えても block した'
# 控えが書けなければ止めない（止めた回数を数えられないまま止め続けない）
restart "$id"
: > "$tmp/notadir"
for a in false true true true true; do
    [ -z "$(cd "$wt" && XDG_STATE_HOME=$tmp/notadir HC_TERMINAL_ID=t7 sh "$hooks/stop" <<<"{\"stop_hook_active\":$a}")" ] || die '控えが書けないのに block した'
done
term t7 idle 1
[ -z "$(stop)" ] || die 'ラベル issue= の無い端末で block した'
ok 'doing で報告・問いの無い Stop は block（stop-check。前回の通過以後に報告か問いがあれば通す。続けて止めるのは3回まで・控えが書けなければ通す）'

# === 通知の元（dispatcher.md §2.2・§2.3。contract.md §6）===
# 別の kanban pick（Chief of Staff t6。working なので待ち役の見張りはログも書かない）で、拾う元ごとに正負を見る
mkdir -p "$tmp/plant/projects/pick"
cd "$tmp/plant/projects/pick"
env -u KANBAN_ROOT kanban init --prefix P >/dev/null
export KANBAN_ROOT=$PWD
kanban config set chief_of_staff=t6 >/dev/null
echo "t6 chief-of-staff" >> "$tmp/hc/live"
echo '{"address":"t6","state":"live","status":{"state":"working"},"labels":{}}' > "$tmp/hc/term-t6.json"
P=$PWD/kanban
pk() { "$andon" dispatcher run --once --project pick 2>>"$tmp/dispatcher.log"; }
pst=$tmp/state/andon/dispatcher/pick.json
pp() { jq -c --arg t "$1" --arg k "$2" '[.pending[] | select(.issue == $t and .kind == $k)]' "$pst"; }  # その issue と kind の待ち（配列）
clear_pending() { jq '.pending = []' "$pst" > "$pst.tmp" && mv "$pst.tmp" "$pst"; }
as_cos() { HC_TERMINAL_ID=t6 "$@"; }
as_w() { HC_TERMINAL_ID=t8 "$@"; }
now_ms() { echo $(( $(date +%s) * 1000 )); }
termp() { # termp <addr> <status> <status_ms>: 生きている担当の偽の hc get --json
    mkdir -p "$(dirname "$tmp/hc/term-$1.json")"
    jq -n --arg a "$1" --arg s "$2" --argjson ms "$3" '{address: $a, state: "live", status: {state: $s}, status_ms: $ms, turn: 1, labels: {}}' > "$tmp/hc/term-$1.json"
    grep -q "^$1 " "$tmp/hc/live" || echo "$1 agent" >> "$tmp/hc/live"
}
qjson='{"kind":"business","question":"どちらの名前にする？","facts":["x"],"options":[{"label":"A","pick":true},{"label":"B"}]}'

# 16 の前の回: 初めて見る kanban で、前からある ready（p1）を控えさせる。初めて見る kanban が ready と log.jsonl の位置を
# 控えるだけで積まないこと（15）は Go のテスト（internal/dispatcher の TestFirstSeenLedgerOnlyMarks）が見る
p1=$(as_cos kanban add '前からある課題')
pk

# 16. ready は差で拾う（オーナーの課題とレビュアーの子課題は除く・ルーチンは detail.routine）
p2=$(as_cos kanban add '新しく引き取れる')
p3=$(as_cos kanban add 'オーナーがする'); as_cos kanban set "$p3" who=person >/dev/null
p4=$(as_cos kanban add 'ルーチンが足した'); as_cos kanban set "$p4" routine=nightly >/dev/null
# レビュアーを起動しそこねて todo に残った子課題。起動するのは dispatcher だけなので、引き取れるとは知らせない
p5=$(as_cos kanban add --parent "$p2" "$p2 のレビュー"); as_cos kanban set "$p5" profile=codex-review >/dev/null
# 同じ親の子課題でも、レビュアーでない（観察など）ものは知らせる
p6=$(as_cos kanban add --parent "$p2" '観察'); as_cos kanban set "$p6" profile=sonnet >/dev/null
kanban ready --json | jq -e --arg p "$p5" 'any(.[]; .id == $p and .profile == "codex-review" and .parent != null)' >/dev/null ||
    die "レビュアーの子課題が kanban ready に出ない（検査が何も見ていない）: $(kanban ready --json | jq -c .)"
kanban ready --json >"$tmp/ready.json"; emit "$tmp/ready.json" ledger-ready.json
pk
pp "$p2" ready | jq -e '.[0].detail == {title: "新しく引き取れる"}' >/dev/null || die "増えた ready を拾わない: $(pp "$p2" ready)"
pp "$p4" ready | jq -e '.[0].detail == {title: "ルーチンが足した", routine: "nightly"}' >/dev/null || die "ルーチンの ready に routine が無い: $(pp "$p4" ready)"
[ "$(pp "$p1" ready)" = '[]' ] || die '前回もあった ready を拾った'
[ "$(pp "$p3" ready)" = '[]' ] || die 'オーナーの課題の ready を拾った'
[ "$(pp "$p5" ready)" = '[]' ] || die "レビュアーの子課題の ready を拾った: $(pp "$p5" ready)"
pp "$p6" ready | jq -e '.[0].detail == {title: "観察"}' >/dev/null || die "レビュアーでない子課題の ready を拾わない: $(pp "$p6" ready)"
jq -e --arg p "$p5" '.ready | index($p) == null' "$pst" >/dev/null || die "レビュアーの子課題を ready の控えに入れた: $(jq -c .ready "$pst")"
emit <(pp "$p4" ready | jq '.[0]') notification-ready.json
clear_pending; pk
[ "$(jq '[.pending[] | select(.kind == "ready")] | length' "$pst")" = 0 ] || die '同じ ready を二度拾った'
ok 'ready は前回との差で拾い（オーナーの課題とレビュアーの子課題は除く・routine を添える）、同じものを二度拾わない'

# 17（log.jsonl の報告・問い・review を拾う）は Go のテスト（TestReadLogReports・TestReadLogAsked・TestReadLogReview）が見る

# 担当の課題と時刻の道具（18c が使う）
st_task() { local id; id=$(as_cos kanban add "$1"); HC_TERMINAL_ID=$2 kanban start "$id" >/dev/null; echo "$id"; }
old_idle=$(( $(now_ms) - 16 * 60 * 1000 ))
# 18c. 担当が自分の問いの答えを待つ間（受け取られていない問いが open・answered）は stalled を積まず、received したあとは積む（A-0221）
a=$(st_task '問いの答えを待つ' w32); termp w32 idle "$old_idle"
mkdir -p "$P/issues/$a/library/questions"; echo "$qjson" > "$P/issues/$a/library/questions/1.json"
HC_TERMINAL_ID=w32 kanban ask "$a" 'どちらの名前にする？' >/dev/null
clear_pending; pk
pp "$a" asked | jq -e 'length == 1' >/dev/null && [ "$(pp "$a" stalled)" = '[]' ] || die "問いの答えを待つ担当を stalled で知らせた・asked を積まない: $(jq -c .pending "$pst")"
HC_TERMINAL_ID=t5 kanban answer "$a#1" 'A' >/dev/null
pk
[ "$(pp "$a" stalled)" = '[]' ] || die "答えを受け取る前（answered）の担当を stalled で知らせた: $(pp "$a" stalled)"
HC_TERMINAL_ID=w32 kanban received "$a#1" >/dev/null
pk
pp "$a" stalled | jq -e --argjson ms "$old_idle" '.[0].detail == {agent: "w32", status_ms: $ms}' >/dev/null || die "問いを受け取ったあと idle のまま15分を stalled で知らせない: $(pp "$a" stalled)"
ok '担当が自分の問いの答えを待つ間（open・answered）は stalled を積まず、received したあとは積む'

# 20. log.jsonl が書き直されて前の位置より長くなっても、先頭の行が替われば先頭から読む
old=$(stat -c %s "$P/log.jsonl")
p7=$(as_cos kanban add '書き直しのあと')
{ echo "{\"at\":\"2026-01-01T00:00:00Z\",\"by\":\"terminal:t6\",\"id\":\"$p7\",\"change\":{\"title\":\"書き直した\"}}"
  echo "{\"at\":\"2026-01-01T00:00:01Z\",\"by\":\"terminal:t8\",\"id\":\"$p7\",\"change\":{\"report\":\"write\"}}"
  while [ "$(stat -c %s "$P/log.jsonl.new" 2>/dev/null || echo 0)" -le "$old" ]; do
    echo "{\"at\":\"2026-01-01T00:00:02Z\",\"by\":\"terminal:t6\",\"id\":\"$p7\",\"change\":{\"title\":\"埋め草\"}}" >> "$P/log.jsonl.new"
  done; } >> "$P/log.jsonl.new.head"
cat "$P/log.jsonl.new.head" "$P/log.jsonl.new" > "$P/log.jsonl"; rm "$P/log.jsonl.new.head" "$P/log.jsonl.new"
[ "$(stat -c %s "$P/log.jsonl")" -gt "$old" ] || die '前提: 書き直した log が前の位置より長くない'
clear_pending; pk
pp "$p7" report | jq -e 'length == 1' >/dev/null || die "書き直した log の先頭の報告を拾わない: $(jq -c .pending "$pst")"
grep -q 'log.jsonl の先頭の行が替わった' "$tmp/dispatcher.log" || die '読み直した理由がログに無い'
clear_pending; pk
[ "$(pp "$p7" report)" = '[]' ] || die '読み直したあと同じ行をもう一度拾った'
ok 'log.jsonl が書き直されて前の位置より長くなっても、先頭の行が替われば先頭から読み直す（追記では読み直さない）'

# 21. 別のマシンの担当（agent: <machine>/<address>）も見る
m=$(as_cos kanban add '別のマシン'); HC_TERMINAL_ID=m1/w30 kanban start "$m" >/dev/null
kanban show "$m" --json | jq -e '.issue.agent == "m1/w30"' >/dev/null || die '前提: agent が m1/w30 でない'
termp m1/w30 blocked "$(now_ms)"
clear_pending; pk
pp "$m" blocked | jq -e '.[0].detail.agent == "m1/w30"' >/dev/null || die "別のマシンの担当の blocked を知らせない: $(pp "$m" blocked)"
sed -i '/^m1\/w30 /d' "$tmp/hc/live"
pk
pp "$m" finished | jq -e '.[0].detail.agent == "m1/w30"' >/dev/null || die '別のマシンの担当の端末が無いのを知らせない'
ok '別のマシンの担当（<machine>/<address>）の blocked・finished も知らせる'

# 22（hc get の一時の失敗で前の状態を保つ）と 23（続きを送れなかった試行も数える）は Go のテスト
# （TestWatchKeepsStateWhileGetFails・TestRetryCountsUnsentTries）が見る

# 27. 件数のきっかけ（ADR-0039 決めたこと 7・8。受け入れ条件 10・11。dispatcher.md §2.1.1 の 3a）。別の kanban rt で、
#     project.json の chief_of_staff.retro_every を 3 にする（オーナーの commit）。ルーチン retro の schedule は 1 月 1 日だけ（検査の間は撃たない）
mkdir -p "$tmp/plant/projects/rt"
cd "$tmp/plant/projects/rt"
env -u KANBAN_ROOT kanban init --prefix R >/dev/null
export KANBAN_ROOT=$PWD
kanban config set chief_of_staff=t6 >/dev/null
R=$PWD/kanban
echo '{"version": 1, "project": {"title": "Retro", "prefix": "R"}, "repos": [], "chief_of_staff": {"retro_every": 3}}' > project.json
as_owner git -C "$tmp/plant" add projects/rt/project.json; as_owner git -C "$tmp/plant" commit -qm 'rt の project.json'
mkdir -p "$R/routines"
routine() { printf 'title: 振り返り\nbrief: 振り返り\nprofile: claude\nschedule: "0 0 1 1 *"\n%s' "${1:-}" > "$R/routines/retro.yaml"; }
routine
rk() { "$andon" dispatcher run --once --project rt 2>>"$tmp/dispatcher.log"; }
retros() { kanban list --all --json | jq -r '[.[] | select(.routine == "retro")] | length'; }   # ルーチン retro が足した課題の数
open_retro() { kanban list --all --json | jq -r '[.[] | select(.routine == "retro" and .status != "done")][0].id // empty'; }
routine_rows() { grep -c '"by":"routine:retro"' "$R/log.jsonl" || true; }   # ルーチンが撃った・撃ち損ねた行
workers() { local i id; for i in $(seq 1 "$1"); do id=$(as_cos kanban add "担当の課題 $i" --profile claude); as_cos kanban done "$id" >/dev/null; done; }
close_retro() { # close_retro <id>: 振り返りが集めて（retro.json の until）、1 秒あとに片付く。境目は until
    local u; u=$(date -u +%Y-%m-%dT%H:%M:%SZ); sleep 1
    mkdir -p "$R/issues/$1/library"
    jq -n --arg r "$1" --arg u "$u" '{retro: $r, at: $u, since: $u, until: $u, days: 7, previous_retro: null, patterns: [], fixes: []}' > "$R/issues/$1/library/retro.json"
    as_cos kanban done "$1" >/dev/null; sleep 1
}
workers 2                                   # 前の振り返りより前に片付いた担当の課題（数えない）
as_cos kanban routine run retro >/dev/null  # 前の振り返り
close_retro "$(open_retro)"
rk
[ "$(retros)" = 1 ] || die "前の振り返りより前の課題を数えて撃った: $(retros)"
workers 2; rk
[ "$(retros)" = 1 ] || die "件数（3）に足りない 2 件で撃った: $(retros)"
workers 1; rk
[ "$(retros)" = 2 ] && [ -n "$(open_retro)" ] || die "件数に達した巡で振り返りの課題を足さない: $(retros)"
grep -q 'rt: 片付いた担当の課題が 3 件（設定 3 件）たまったので、振り返りのルーチンを撃った' "$tmp/dispatcher.log" || die "撃ったことがログに無い: $(tail -3 "$tmp/dispatcher.log")"
rk
[ "$(retros)" = 2 ] || die "次の巡でもう一度足した: $(retros)"
ok '前の振り返りが集めたあとに片付いた担当の課題が設定の件数に達した巡で、振り返りの課題を 1 件足し、次の巡では足さない'

close_retro "$(open_retro)"
for i in 1 2 3; do p=$(as_cos kanban add "親 $i" --profile claude); c=$(as_cos kanban add "レビュー $i" --profile codex-review --parent "$p"); as_cos kanban done "$c" >/dev/null; done
rk
[ "$(retros)" = 2 ] || die "レビュアーの子の課題を数えて撃った: $(retros)"
routine 'paused: true
'
workers 3; rk
[ "$(retros)" = 2 ] || die "paused のルーチンを撃った: $(retros)"
routine; rk
[ "$(retros)" = 3 ] || die "paused を外した巡で撃たない（数え方が違う）: $(retros)"
workers 3
rows=$(routine_rows)
rk; rk; rk
[ "$(retros)" = 3 ] && [ "$(routine_rows)" = "$rows" ] || die "振り返りが残っている間に撃った・撃ち損ねの行を書いた: $(retros) 件・行 $rows → $(routine_rows)"
ok '数えるのは担当の課題だけで、paused のルーチンは撃たず、振り返りが残っている間は 3 巡回しても kanban の履歴にルーチンの行を足さない'

# 28. 空き（ADR-0047 決めたこと 4・11・12。受け入れ条件 6・7。dispatcher.md §2.13）。別の kanban ie（Chief of Staff は t4。生きている）。
#     project.json は無い（idle_minutes は既定の 15 分）。並行の上限は既定の 2 で、動いている課題が無いので枠は 2 つ空いている。
#     --once は起動し直しに数えない。見る時刻は、控えの idle.at を 16 分前に戻して来させる
mkdir -p "$tmp/plant/projects/ie"
cd "$tmp/plant/projects/ie"
env -u KANBAN_ROOT kanban init --prefix I >/dev/null
export KANBAN_ROOT=$PWD
kanban config set chief_of_staff=t4 >/dev/null
echo "t4 chief-of-staff" >> "$tmp/hc/live"
echo '{"address":"t4","state":"live","status":{"state":"working"},"labels":{}}' > "$tmp/hc/term-t4.json"
I=$PWD/kanban
ist=$tmp/state/andon/dispatcher/ie.json
ik() { "$andon" dispatcher run --once --project ie 2>>"$tmp/dispatcher.log"; }
later() { jq '.idle.at = (now - 16 * 60 | strftime("%Y-%m-%dT%H:%M:%SZ"))' "$ist" > "$ist.tmp" && mv "$ist.tmp" "$ist"; }   # 前に見てから 16 分たった
pidle() { jq -c '[.pending[] | select(.kind == "idle")]' "$ist"; }
w1=$(HC_TERMINAL_ID=t4 kanban add "起動できる担当の課題" --profile claude)
ow=$(HC_TERMINAL_ID=t4 kanban add "オーナーの課題（オーナーの判断待ち）"); HC_TERMINAL_ID=t4 kanban set "$ow" who=person >/dev/null
rp=$(HC_TERMINAL_ID=t4 kanban add "レビューの親" --profile claude --status doing)
rv=$(HC_TERMINAL_ID=t4 kanban add "レビュー" --profile codex-review --parent "$rp" --round 1)
kanban ready --json | jq -e --arg o "$ow" --arg r "$rv" 'map(.id) | index($o) and index($r)' >/dev/null || die "前提: オーナーの課題とレビュアーの子が ready に出ない: $(kanban ready --json | jq -c 'map(.id)')"
ik
[ "$(pidle)" = '[]' ] || die "初めて見る kanban で idle を積んだ: $(pidle)"
later; ik
pidle | jq -e --arg w "$w1" 'length == 1 and (.[0] | has("issue") | not) and .[0].detail == {free: 1, unstarted: [$w], fired: [], lint: 0}' >/dev/null \
  || die "2 回続けて ready に出た担当の課題で idle を積まない・形が違う（オーナーの課題とレビュアーの子は入らない）: $(pidle)"
emit <(pidle | jq '.[0]') notification-idle.json
later; ik
pidle | jq -e --arg w "$w1" 'length == 1 and .[0].detail.unstarted == [$w]' >/dev/null || die "同じ課題でもう一度 idle を積んだ: $(pidle)"
w2=$(HC_TERMINAL_ID=t4 kanban add "あとから起動できる担当の課題" --profile claude)
later; ik; later; ik; later; ik
pidle | jq -e --arg a "$w1" --arg b "$w2" 'length == 1 and .[0].detail.unstarted == [$a, $b]' >/dev/null \
  || die "届く前に積んだ次の idle が、前の unstarted を残さない: $(pidle)"
jq '.pending = []' "$ist" > "$ist.tmp" && mv "$ist.tmp" "$ist"
later; ik
[ "$(pidle)" = '[]' ] || die "知らせた課題で、届いたあとにもう一度 idle を積んだ: $(pidle)"
ok '前の回にも今の回にも ready に出ている担当の課題を idle で 1 回だけ知らせ、届く前の次の idle に前の unstarted を残す（オーナーの課題とレビュアーの子は入れない）'

d1=$(HC_TERMINAL_ID=t4 kanban add "片付いた課題" --profile claude); HC_TERMINAL_ID=t4 kanban done "$d1" >/dev/null
echo "parent: I-9999" >> "$I/issues/$d1/issue.yaml"   # kanban lint の problem（無い親）
! kanban lint >/dev/null 2>&1 || die '前提: kanban lint が problem を出さない'
later; ik
pidle | jq -e 'length == 1 and .[0].detail.lint == 1 and .[0].detail.unstarted == []' >/dev/null || die "kanban lint の problem の件数が idle に入らない: $(pidle)"
jq '.pending = []' "$ist" > "$ist.tmp" && mv "$ist.tmp" "$ist"
later; ik
[ "$(pidle)" = '[]' ] || die "同じ problem のままの次の回に idle を積んだ: $(pidle)"
ok 'kanban lint が problem を出す回に idle の lint へ件数を入れ、同じ problem のままの次の回には積まない'

[ -z "$gh_open" ] || die "場面「$gh_open」が gh_reset で終わらないまま検査が終わった（偽の gh の答えを初めの形に戻していない）"
echo "all passed ($pass)"
