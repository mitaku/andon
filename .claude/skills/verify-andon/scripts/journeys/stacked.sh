#!/usr/bin/env bash
# 積む起動の通し（features/stacked.md）。積んで起動された課題を、起動から main へ向く PR になるまで、kanban の履歴・gate の記録・GitHub で辿る。読むだけ。
# 辿る課題は、Chief of Staff の端末が stacked_on を書いた行（積んで起動した行）が、検証する commit が当たっていた間にあるもの。
# 起動のあとの出来事（前の PR 待ち・前の課題の done・載せ替え・main へ向く PR）は、次の commit を当てたあとも今まで辿る
# （オーナーのマージを挟むので、1 つの commit の間に収まらないことがあるため）。
# 細かい機能は、辿る課題の全部がその段を通ったときだけ ok（1 件だけ通っても ok にしない）。課題ごとの結果は「  | ok <名前>」の行に出す。
# 前の PR 待ち（behind）は、gate の記録（library/gate/<head>.json）が同じ head の載せ替えの fix に上書きし、通知も記録に残らない
# （dispatcher は behind を Chief of Staff へ届けるだけ）。そこで、gate が PR の head に付けた印（commit status andon/gate）の履歴を gh api で読む。
# GitHub は gh api で読むだけ（VERIFY_GH は tests/verify-andon.sh が偽の gh を指すときだけ使う）。
# 終了コード: 1 は FAIL の行がある。3 は辿る課題が無いか、どれかの細かい機能が全部の課題で通っていない（まだ起きていない段がある）。0 は全部 ok。
set -uo pipefail
. "$(dirname "$0")/../cell.sh"
gh=${VERIFY_GH:-gh}
ghv='X-GitHub-Api-Version: 2026-03-10' # Stacked PR の API のバージョン（ADR-0067 事実 15）
behind_mark='andon gate: 前の PR のマージを待っている' # internal/gate/mark.go の behind の黄（pending）の説明文
subs=(sk-launch sk-behind sk-restack sk-handoff sk-github)

declare -A cnt=() # 細かい機能ごとに、その段を通った課題の数
pass() { local s=$1; shift; echo "  | ok $s: $*"; cnt[$s]=$((${cnt[$s]:-0} + 1)); }
# ghj <置き場> <path…>: gh api を読み、失敗すれば 1（エラーの 1 行目は $tmp/gh.err）
ghj() { "$gh" api -H "$ghv" "$@" 2>"$tmp/gh.err"; }
n=0
for k in "$ws"/projects/*/kanban; do
  [ -f "$k/log.jsonl" ] || continue
  cur=$(sed -n 's/^chief_of_staff: *//p' "$k/config.yaml" 2>/dev/null | tr -d "\"'" | sed -n 1p)
  rows=$(jq -c -n '[inputs] | to_entries[] | .value + {row: (.key + 1)}' "$k/log.jsonl" 2>/dev/null)
  # 積んで起動した行: stacked_on に値を書いた行で、検証する commit が当たっていた間のもの
  while IFS=$'\t' read -r id prev base lrow lat by; do
    n=$((n + 1))
    lib=$k/issues/$id/library
    echo "-- $id: 前の課題 $prev の上に積んだ行（$lat・行 $lrow・$by・stacked_base ${base:0:12}）"
    # 課題の gate の記録（古い順）。同じ head の回は上書きされる
    recs=$(for f in "$lib"/gate/*.json; do [ -f "$f" ] && jq -c '{at, pr, head, tier, decision, merged, restack: (.restack // false), r0: (.reasons[0] // "")}' "$f" 2>/dev/null; done | jq -sc 'sort_by(.at)[]')
    [ -z "$recs" ] || jq -r '"  | gate \(.at) \(.decision) レベル \(.tier) head \(.head[0:12]) restack \(.restack)・\(.r0)"' <<<"$recs"
    # 前の課題が done になった最初の行（積んだ行より後）と、積んだ印を消した行（restack）
    done_at=$(jq -r --arg p "$prev" --argjson r "$lrow" 'select(.id == $p and .row > $r and .change.status == "done") | .at' <<<"$rows" | sed -n 1p)
    clear=$(jq -c --arg id "$id" --argjson r "$lrow" 'select(.id == $id and .row > $r and (.change | has("stacked_on")) and .change.stacked_on == null)' <<<"$rows" | sed -n 1p)
    crow=$(jq -r '.row // empty' <<<"${clear:-null}") clr_at=$(jq -r '.at // empty' <<<"${clear:-null}")
    # PR（gate の記録か報告の pr）。GitHub を読む段が使う
    pr=$(jq -r 'select(.pr != null) | .pr' <<<"$recs" | sed -n '$p')
    [ -n "$pr" ] || pr=$(jq -r '.pr // empty' "$lib/report.json" 2>/dev/null)
    rslug= num=
    [[ ! "$pr" =~ ^https://github\.com/([^/]+/[^/]+)/pull/([0-9]+)$ ]] || rslug=${BASH_REMATCH[1]} num=${BASH_REMATCH[2]}

    # sk-launch: その行の時点の Chief of Staff の端末が書き（ledger.TrustedThen と同じ辿り方。Chief of Staff は起き直すと替わる）、
    # 前の課題はそのとき review（オーナーのマージ待ち）、書いた行のあとで課題が doing に入った
    cos=$(jq -rs --argjson r "$lrow" --arg cur "$cur" '
      def coss: [.[] | select(.config) | .config | select(has("chief_of_staff") or has("coordinator")) | (.coordinator // .chief_of_staff)];
      . as $all | ($all[0:$r - 1] | coss | last) as $then
      | if $then != null then $then elif ($all | coss | length) > 0 then "" else $cur end' "$k/log.jsonl" 2>/dev/null)
    pst=$(jq -r --arg p "$prev" --argjson r "$lrow" 'select(.id == $p and .row < $r and .change.status) | .change.status' <<<"$rows" | sed -n '$p')
    pgate=$(for f in "$k/issues/$prev/library/gate"/*.json; do [ -f "$f" ] && jq -c '{at, decision, tier}' "$f" 2>/dev/null; done | jq -sc --arg t "$lat" '[.[] | select(.at <= $t)] | sort_by(.at) | last // empty')
    doing=$(jq -r --arg id "$id" --argjson r "$lrow" 'select(.id == $id and .row > $r and .change.status) | "\(.change.status) \(.by)"' <<<"$rows" | sed -n 1p)
    echo "  | 積んだとき: その時点の Chief of Staff ${cos:-不明}・前の課題 $prev の status ${pst:-不明}・最後の gate ${pgate:-無し}。積んだ行の次の status ${doing:-無し}"
    f0=$fails
    [ -n "$cos" ] && [ "$by" = "terminal:$cos" ] || fail "sk-launch: $id の stacked_on を書いたのが、その時点の Chief of Staff の端末（${cos:-不明}）でなく $by"
    [[ "$base" =~ ^[0-9a-f]{40}$ ]] || fail "sk-launch: $id の stacked_base「$base」が 40 桁の commit でない"
    [ "$pst" = review ] || fail "sk-launch: $id を積んだとき、前の課題 $prev が review でなく ${pst:-不明}（積めるのは前の課題が review にいるときだけ）"
    # stacked_base は、前の課題の今の review の回の gate が通した head（internal/waiting/stack.go と同じ条件: その head の gate の記録が
    # 前の課題が最後に review に入った行より後で、判定が approve・needs_human・behind で、dispatcher がマージしていない）
    prev_rev=$(jq -r --arg p "$prev" --argjson r "$lrow" 'select(.id == $p and .row < $r and .change.status == "review") | .at' <<<"$rows" | sed -n '$p')
    brec=$k/issues/$prev/library/gate/$base.json hold=
    # stack.go は前の課題の報告（report.json）の commit の gate の記録を読む。報告は時刻を持たず書き直されるので、
    # 積んだあとに前の課題が doing に戻っていれば（直して出し直した）、違っても積んだ時点の commit は読めない
    pcommit=$(jq -r '.commit // ""' "$k/issues/$prev/library/report.json" 2>/dev/null)
    rework=$(jq -r --arg p "$prev" --argjson r "$lrow" 'select(.id == $p and .row > $r and .change.status == "doing") | .at' <<<"$rows" | sed -n 1p)
    echo "  | 前の課題 $prev の報告の commit ${pcommit:0:12}（積んだあとに doing に戻った行 ${rework:-無し}）"
    if [[ "$base" =~ ^[0-9a-f]{40}$ ]] && [ "$pst" = review ] && [ "$pcommit" != "$base" ]; then
      if [ -n "$rework" ]; then
        echo "note sk-launch: $id の stacked_base ${base:0:12} が前の課題 $prev の今の報告の commit ${pcommit:0:12} と違うが、前の課題は積んだあと（$rework）に直し直していて、積んだ時点の報告の commit が読めない"; hold=1
      else
        fail "sk-launch: $id の stacked_base ${base:0:12} が、前の課題 $prev の報告（report.json）の commit ${pcommit:-無し} と違う（積めるのは報告の commit の上だけ）"
      fi
    elif [[ "$base" =~ ^[0-9a-f]{40}$ ]] && [ "$pst" = review ]; then
      if [ ! -f "$brec" ]; then
        fail "sk-launch: $id の stacked_base ${base:0:12} に、前の課題 $prev の gate の記録が無い（前の課題の gate が通した head の上に積んでいない）"
      else
        bat=$(jq -r '.at // ""' "$brec" 2>/dev/null) bdec=$(jq -r '.decision // ""' "$brec" 2>/dev/null) bmg=$(jq -r '.merged // false' "$brec" 2>/dev/null)
        echo "  | 前の課題 $prev の head ${base:0:12} の gate: $bat $bdec merged $bmg（前の課題が最後に review に入った行 ${prev_rev:-無し}）"
        if [[ "$bat" > "$lat" ]]; then
          echo "note sk-launch: $id の stacked_base の gate の記録は積んだあと（$bat）に書き直されていて、積んだ時点の判定が読めない"; hold=1
        elif [ -z "$prev_rev" ] || [[ "$bat" < "$prev_rev" ]]; then
          fail "sk-launch: $id の stacked_base ${base:0:12} の gate の記録（$bat）が、前の課題 $prev の今の review の回（${prev_rev:-無し}）のものでない"
        elif [ "$bmg" = true ] || { [ "$bdec" != approve ] && [ "$bdec" != needs_human ] && [ "$bdec" != behind ]; }; then
          fail "sk-launch: $id の stacked_base ${base:0:12} の前の課題 $prev の gate が $bdec・merged $bmg（積めるのは approve・needs_human・behind でマージしていないとき）"
        fi
      fi
    fi
    [ "${doing%% *}" = doing ] || fail "sk-launch: $id の積んだ行のあとの status が doing でなく ${doing:-無し}（起動されていない）"
    if [ "$fails" = "$f0" ] && [ -z "$hold" ]; then pass sk-launch "$id は Chief of Staff の端末が $prev（review）の gate が通した head の上に積んで起動し、doing に入った"; fi

    # sk-behind: 前の課題が main に入る前の gate は behind か fix だけで、behind が 1 回以上ある。
    # gate の記録（残っていれば）と、head ごとの印 andon/gate の履歴（behind は黄 pending の決まった説明文、approve・needs_human は緑 success）で見る
    upto=${done_at:-9999}
    [ -z "$clr_at" ] || [[ "$clr_at" > "$upto" ]] || upto=$clr_at # 前の課題が done になる前に印を消した（Chief of Staff が「その変更なしで続ける」と決めた）なら、そこまで
    before=$(jq -c --arg u "$upto" 'select(.at < $u)' <<<"$recs")
    bad=$(jq -c 'select(.decision != "behind" and .decision != "fix")' <<<"$before")
    beh=$(jq -c --arg p "$prev" 'select(.decision == "behind" and .r0 == "前の課題 \($p) の PR がまだ main に入っていない" and .merged == false)' <<<"$before")
    marks= mread=false
    if [ -n "$rslug" ]; then
      mread=true
      for h in $(jq -r '.head // empty' <<<"$recs" | sort -u); do
        if ! st=$(ghj --paginate "repos/$rslug/commits/$h/statuses" | jq -sc --arg h "$h" 'add // [] | .[] | select(.context == "andon/gate") | {head: $h[0:12], state, description, at: .created_at}'); then
          echo "note sk-behind: $id の head ${h:0:12} の印を gh api で読めない: $(sed -n 1p "$tmp/gh.err")"; mread=false; continue
        fi
        marks+=$st$'\n'
      done
      [ -z "${marks//$'\n'/}" ] || { echo "  | \$ gh api --paginate repos/$rslug/commits/<head>/statuses（andon/gate の印）"; grep . <<<"$marks" | sed 's/^/  |   /'; }
    fi
    mbeh=$(grep . <<<"$marks" | jq -c --arg u "$upto" --arg d "$behind_mark" 'select(.at < $u and .state == "pending" and .description == $d)' 2>/dev/null)
    mbad=$(grep . <<<"$marks" | jq -c --arg u "$upto" 'select(.at < $u and .state == "success")' 2>/dev/null)
    if [ -n "$bad" ] || [ -n "$mbad" ]; then
      fail "sk-behind: $id は前の課題 $prev が main に入る前に、behind でも fix でもない gate を受けた: $(sed -n 1p <<<"${bad:-$mbad}")"
    elif [ -n "$beh" ] || [ -n "$mbeh" ]; then
      pass sk-behind "$id は前の課題 $prev が main に入る前に、前の PR 待ち（behind）で置かれた（記録 $(grep -c . <<<"$beh") 回・印 $(grep -c . <<<"$mbeh") 回）"
    elif [ "$mread" = false ] && [ -n "$done_at" ]; then
      echo "note sk-behind: $id の前の PR 待ちの gate の記録は上書きされていて、PR の印を読めない（PR ${pr:-無し}）。gh api で読めるようになってから打ち直す"
    else
      echo "note sk-behind: $id はまだ前の PR 待ち（behind）の gate を受けていない（PR を出して submit したあとで打ち直す）"
    fi

    # sk-restack: 前の課題が done になったあと、gate が載せ替えを頼む fix を restack: true で返した（gate の記録だけを見る。
    # 載せ替えの fix の記録は、担当が載せ替えると head が動くので上書きされない）
    if [ -z "$done_at" ]; then
      echo "note sk-restack: $id の前の課題 $prev はまだ done でない。sk-handoff・sk-github も未確認（オーナーが $prev をマージしたあとで打ち直す）"
      continue
    fi
    after=$(jq -c --arg d "$done_at" 'select(.at >= $d)' <<<"$recs")
    gone=$(jq -c --arg p "$prev" 'select(.decision == "behind" and .r0 == "前の課題 \($p) がマージされずに終わった")' <<<"$after")
    rs=$(jq -c --arg p "$prev" 'select(.decision == "fix" and .restack == true and .r0 == "前の課題 \($p) が main に入った。andon issue restack で載せ替える")' <<<"$after" | sed -n 1p)
    echo "  | 前の課題 $prev が done になった: $done_at。積んだ印を消した行: ${clr_at:-無し}"
    if [ -n "$gone" ]; then
      echo "note sk-restack: $id の前の課題 $prev はマージされずに終わった（behind の理由が「マージされずに終わった」）。載せ替えの道でないので sk-restack・sk-handoff・sk-github は未確認"
      continue
    elif [ -n "$rs" ]; then
      pass sk-restack "前の課題 $prev が done になったあと、gate が $id に載せ替えの fix（restack: true）を返した（$(jq -r .at <<<"$rs")）"
    elif [ -n "$clr_at" ] && [ -z "$(jq -c --arg c "$clr_at" 'select(.at < $c)' <<<"$after")" ]; then
      echo "note sk-restack: $id は前の課題 $prev が done になったあと、gate を受ける前に担当が自分で載せ替えた（$clr_at）。gate が載せ替えを頼む道は通っていない"
    else
      later=$(jq -c --arg c "${clr_at:-9999}" 'select(.at < $c)' <<<"$after" | sed -n 1p)
      if [ -n "$later" ]; then
        fail "sk-restack: 前の課題 $prev が done になったあと、$id の gate が載せ替えの fix（restack: true）でない: $later"
      else
        echo "note sk-restack: 前の課題 $prev が done になったあと、$id の gate がまだ回っていない（dispatcher の次の巡で回し直す）"
      fi
    fi

    # sk-handoff: 積んだ印を消した（restack）あと、gate が main へ向く PR として決めた（approve か needs_human。behind ではない）
    if [ -z "$clr_at" ]; then
      echo "note sk-handoff: $id の積んだ印がまだ消えていない（担当の andon issue restack のあとで打ち直す）。sk-github も未確認"
      continue
    fi
    cby=$(jq -r .by <<<"$clear")
    final=$(jq -c --arg c "$clr_at" 'select(.at > $c)' <<<"$recs" | sed -n '$p')
    rev=$(jq -r --arg id "$id" --argjson r "$crow" 'select(.id == $id and .row > $r and .change.status == "review") | .at' <<<"$rows" | sed -n 1p)
    echo "  | 載せ替え: $clr_at（$cby）。そのあとの review ${rev:-無し}・最後の gate ${final:-無し}"
    if [ -z "$final" ]; then
      echo "note sk-handoff: $id は載せ替えのあと、まだ gate を受けていない（submit したあとで打ち直す）"
    else
      fd=$(jq -r .decision <<<"$final")
      case $fd in
        approve | needs_human)
          if [ -n "$rev" ]; then
            pass sk-handoff "$id は載せ替えたあと review に入り、gate が main へ向く PR として $fd（レベル $(jq -r .tier <<<"$final")）を決めた"
          else
            fail "sk-handoff: $id の載せ替えのあとの gate が $fd なのに、review に入った行が無い"
          fi ;;
        behind) fail "sk-handoff: $id は積んだ印を消したあとも前の PR 待ち（behind）の gate を受けた: $final" ;;
        *) echo "note sk-handoff: $id は載せ替えのあとの最後の gate が $fd（直して出し直したあとで打ち直す）" ;;
      esac
    fi

    # sk-github: GitHub の PR が、既定の branch へ向き、draft でなく、stack に入っていない（stacks の一覧が空・PR の stack の欄が空・
    # stack に入った出来事が無い）。draft を外した出来事がある（draft の PR として出た）。
    # 向き先の付け替えは、前の課題が done になる前の出来事なら GitHub（前の課題の branch がマージで消えた）。andon issue restack は
    # 前の課題が done になったあとにだけ載せ替え、向き先が既定の branch でないときだけ付け替えるので、done のあとの出来事は restack
    if [ -z "$rslug" ]; then
      echo "note sk-github: $id の PR の URL が読めない（${pr:-無し}）"
      continue
    fi
    if ! p=$(ghj "repos/$rslug/pulls/$num"); then
      echo "note sk-github: $id の PR $pr を gh api で読めない: $(sed -n 1p "$tmp/gh.err")"
      continue
    fi
    if ! sl=$(ghj "repos/$rslug/stacks?pull_request=$num"); then
      echo "note sk-github: $id の PR $pr の stack の一覧を gh api で読めない: $(sed -n 1p "$tmp/gh.err")"
      continue
    fi
    if ! tl=$(ghj --paginate "repos/$rslug/issues/$num/timeline" | jq -sc 'add // []'); then
      echo "note sk-github: $id の PR $pr の出来事（timeline）を gh api で読めない: $(sed -n 1p "$tmp/gh.err")"
      continue
    fi
    echo "  | \$ gh api -H '$ghv' repos/$rslug/pulls/$num"
    jq -c '{base: .base.ref, default: .base.repo.default_branch, draft, state, merged, has_stack: has("stack"), stack}' <<<"$p" | sed 's/^/  |   /'
    echo "  | \$ gh api -H '$ghv' 'repos/$rslug/stacks?pull_request=$num'"
    jq -c . <<<"$sl" | sed 's/^/  |   /'
    echo "  | \$ gh api -H '$ghv' --paginate repos/$rslug/issues/$num/timeline（向き先・draft・stack・閉じた出来事）"
    ev=$(jq -c '.[] | select(.event | IN("base_ref_changed", "automatic_base_change_succeeded", "automatic_base_change_failed", "ready_for_review", "convert_to_draft", "added_to_stack", "removed_from_stack", "closed", "reopened"))
      | {event, at: .created_at, actor: (.actor.login // null)}' <<<"$tl")
    [ -z "$ev" ] || sed 's/^/  |   /' <<<"$ev"
    f0=$fails
    [ "$(jq -r '.base.ref' <<<"$p")" = "$(jq -r '.base.repo.default_branch' <<<"$p")" ] || fail "sk-github: $id の PR $pr の向き先が既定の branch でなく $(jq -r .base.ref <<<"$p")"
    [ "$(jq -r '.draft' <<<"$p")" = false ] || fail "sk-github: $id の PR $pr が載せ替えたあとも draft のまま（$(jq -r .draft <<<"$p")）"
    [ "$(jq -r 'if type == "array" then length else "?" end' <<<"$sl")" = 0 ] || fail "sk-github: $id の PR $pr の stack の一覧が空の並びでない: $(jq -c . <<<"$sl")"
    [ "$(jq -r '.stack // null' <<<"$p")" = null ] || fail "sk-github: $id の PR $pr の stack の欄が空でない: $(jq -c .stack <<<"$p")"
    [ -z "$(jq -c 'select(.event == "added_to_stack")' <<<"$ev")" ] || fail "sk-github: $id の PR $pr に stack に入った出来事（added_to_stack）がある"
    rd=$(jq -r 'select(.event == "ready_for_review") | .at' <<<"$ev" | sed -n '$p')
    [ -n "$rd" ] || fail "sk-github: $id の PR $pr に draft を外した出来事（ready_for_review）が無い（draft の PR として出ていない）"
    if [ "$fails" = "$f0" ]; then
      # 自動の付け替えの証拠は automatic_base_change_succeeded だけ。base_ref_changed は手でも出るので、done の前にあっても自動とは言わない
      evs() { jq -r --arg d "$done_at" "select($1) | \"\\(.event) \\(.at) \\(.actor // \"?\")\"" <<<"$ev" | sed -n 1p; }
      auto=$(evs '.event == "automatic_base_change_succeeded" and .at < $d')
      hand=$(evs '.event == "base_ref_changed" and .at < $d')
      byr=$(evs '(.event | IN("base_ref_changed", "automatic_base_change_succeeded")) and .at >= $d')
      pass sk-github "$id の PR は既定の branch へ向き、draft でなく（draft を外した $rd）、stack に入っていない。前の課題の done の前: 自動の付け替え ${auto:-無し}・base_ref_changed ${hand:-無し}。done のあと（restack）: ${byr:-無し}"
      if [ -n "$auto" ]; then echo "  | 向き先: GitHub が自動で付け替えた（$auto）"
      elif [ -n "$hand" ]; then echo "  | 向き先: 前の課題の done の前に向き先が変わったが、自動の付け替えの出来事は無い（$hand。手か GitHub かは出来事から決まらない）"
      else echo "  | 向き先: GitHub は付け替えていない"; fi
    fi
  done < <(since <<<"$rows" | jq -r 'select((.change.stacked_on // "") != "") | [.id, .change.stacked_on, (.change.stacked_base // ""), (.row | tostring), .at, .by] | @tsv')
done

echo "-- 当てたあとに積んで起動した課題 $n 件"
if [ "$n" = 0 ]; then
  echo "note sk-launch: 当てたあとに Chief of Staff が積んで起動した課題が無い（stacked_on を書いた行が無い）。sk-behind・sk-restack・sk-handoff・sk-github も未確認"
else
  for s in "${subs[@]}"; do
    c=${cnt[$s]:-0}
    if [ "$c" = "$n" ]; then ok "$s: 積んだ課題 $n 件とも通った"
    else echo "note $s: 積んだ課題 $n 件のうち $c 件だけ通った（残りは上の課題ごとの note と FAIL）"; fi
  done
fi
[ "$fails" = 0 ] || exit 1
[ "$n" -gt 0 ] || exit 3
for s in "${subs[@]}"; do [ "${cnt[$s]:-0}" = "$n" ] || exit 3; done
exit 0
