#!/usr/bin/env bash
# 積む起動の通し（features/stacked.md）。積んで起動された課題を、起動から main へ向く PR になるまで、kanban の履歴・gate の記録・GitHub で辿る。読むだけ。
# 辿る課題は、Chief of Staff の端末が stacked_on を書いた行（積んで起動した行）が、検証する commit が当たっていた間にあるもの。
# 起動のあとの出来事（前の PR 待ち・前の課題の done・載せ替え・main へ向く PR）は、次の commit を当てたあとも今まで辿る
# （オーナーのマージを挟むので、1 つの commit の間に収まらないことがあるため）。
# GitHub は gh api で読むだけ（VERIFY_GH は tests/verify-andon.sh が偽の gh を指すときだけ使う）。
# 終了コード: 1 は FAIL の行がある。3 は辿る課題が無いか、どれかの細かい機能が ok にならなかった（まだ起きていない段がある）。0 は全部 ok。
set -uo pipefail
. "$(dirname "$0")/../cell.sh"
gh=${VERIFY_GH:-gh}
ghv='X-GitHub-Api-Version: 2026-03-10' # stack の欄を返すバージョン（ADR-0067 事実 15）

state=${XDG_STATE_HOME:-$HOME/.local/state}/andon/dispatcher
declare -A okd=() # 細かい機能ごとに ok を出したか
mark() { okd[$1]=1; }
n=0
for k in "$ws"/projects/*/kanban; do
  [ -f "$k/log.jsonl" ] || continue
  cos=$(sed -n 's/^chief_of_staff: *//p' "$k/config.yaml" 2>/dev/null | tr -d "\"'" | sed -n 1p)
  rows=$(jq -c -n '[inputs] | to_entries[] | .value + {row: (.key + 1)}' "$k/log.jsonl" 2>/dev/null)
  # 積んで起動した行: stacked_on に値を書いた行で、検証する commit が当たっていた間のもの
  while IFS=$'\t' read -r id prev base lrow lat by; do
    n=$((n + 1))
    lib=$k/issues/$id/library
    echo "-- $id: 前の課題 $prev の上に積んだ行（$lat・行 $lrow・$by・stacked_base ${base:0:12}）"
    # 課題の gate の判定（古い順）。gate の記録（library/gate/<head>.json）は同じ head の回が上書きする（前の PR 待ちの記録は、
    # 同じ head の載せ替えの fix に替わる）ので、dispatcher が Chief of Staff へ積んだ通知 gate の記録（<slug>.recorded.jsonl。足すだけ）も読む
    slug=${k%/kanban}; slug=${slug##*/}
    recs=$({
      for f in "$lib"/gate/*.json; do [ -f "$f" ] && jq -c '{src: "記録", at, pr, head, tier, decision, merged, restack: (.restack // false), r0: (.reasons[0] // "")}' "$f" 2>/dev/null; done
      jq -c --arg id "$id" 'select(.issue == $id and .kind == "gate") | {src: "通知", at, pr: null, head: null, tier: null, decision: .detail.decision, merged: null, restack: null, r0: (.detail.reasons[0] // "")}' "$state/$slug.recorded.jsonl" 2>/dev/null
    } | jq -sc 'sort_by(.at)[]')
    [ -z "$recs" ] || jq -r '"  | gate（\(.src)） \(.at) \(.decision) レベル \(.tier // "-") head \((.head // "-")[0:12]) restack \(.restack // "-")・\(.r0)"' <<<"$recs"
    # 前の課題が done になった最初の行（積んだ行より後）と、積んだ印を消した行（restack）
    done_at=$(jq -r --arg p "$prev" --argjson r "$lrow" 'select(.id == $p and .row > $r and .change.status == "done") | .at' <<<"$rows" | sed -n 1p)
    clear=$(jq -c --arg id "$id" --argjson r "$lrow" 'select(.id == $id and .row > $r and (.change | has("stacked_on")) and .change.stacked_on == null)' <<<"$rows" | sed -n 1p)
    crow=$(jq -r '.row // empty' <<<"${clear:-null}") clr_at=$(jq -r '.at // empty' <<<"${clear:-null}")

    # sk-launch: Chief of Staff の端末が書き、前の課題はそのとき review（オーナーのマージ待ち）、書いた行のあとで課題が doing に入った
    pst=$(jq -r --arg p "$prev" --argjson r "$lrow" 'select(.id == $p and .row < $r and .change.status) | .change.status' <<<"$rows" | sed -n '$p')
    pgate=$(for f in "$k/issues/$prev/library/gate"/*.json; do [ -f "$f" ] && jq -c '{at, decision, tier}' "$f" 2>/dev/null; done | jq -sc --arg t "$lat" '[.[] | select(.at <= $t)] | sort_by(.at) | last // empty')
    doing=$(jq -r --arg id "$id" --argjson r "$lrow" 'select(.id == $id and .row > $r and .change.status) | "\(.change.status) \(.by)"' <<<"$rows" | sed -n 1p)
    echo "  | 積んだとき: 前の課題 $prev の status ${pst:-不明}・最後の gate ${pgate:-無し}。積んだ行の次の status ${doing:-無し}"
    f0=$fails
    [ -n "$cos" ] && [ "$by" = "terminal:$cos" ] || fail "sk-launch: $id の stacked_on を書いたのが Chief of Staff の端末（${cos:-不明}）でなく $by"
    [[ "$base" =~ ^[0-9a-f]{40}$ ]] || fail "sk-launch: $id の stacked_base「$base」が 40 桁の commit でない"
    [ "$pst" = review ] || fail "sk-launch: $id を積んだとき、前の課題 $prev が review でなく ${pst:-不明}（積めるのは前の課題が review にいるときだけ）"
    [ "${doing%% *}" = doing ] || fail "sk-launch: $id の積んだ行のあとの status が doing でなく ${doing:-無し}（起動されていない）"
    [ "$fails" != "$f0" ] || { ok "sk-launch: $id は Chief of Staff の端末が $prev（review）の上に積んで起動し、doing に入った"; mark sk-launch; }

    # sk-behind: 前の課題が main に入る前の gate は、behind（理由の 1 行目が前の課題を名指す・マージしない）か fix だけ
    upto=${done_at:-9999}
    [ -z "$clr_at" ] || [[ "$clr_at" > "$upto" ]] || upto=$clr_at # 前の課題が done になる前に印を消した（Chief of Staff が「その変更なしで続ける」と決めた）なら、そこまで
    before=$(jq -c --arg u "$upto" --arg t "$lat" 'select(.at >= $t and .at < $u)' <<<"$recs")
    bad=$(jq -c 'select(.decision != "behind" and .decision != "fix")' <<<"$before")
    beh=$(jq -c --arg p "$prev" 'select(.decision == "behind" and .r0 == "前の課題 \($p) の PR がまだ main に入っていない" and .merged != true)' <<<"$before")
    if [ -n "$bad" ]; then
      fail "sk-behind: $id は前の課題 $prev が main に入る前に、behind でも fix でもない gate を受けた: $(sed -n 1p <<<"$bad")"
    elif [ -n "$beh" ]; then
      ok "sk-behind: $id は前の課題 $prev が main に入る前の gate で、前の PR 待ち（behind）で置かれた（$(grep -c . <<<"$beh") 回）"; mark sk-behind
    else
      echo "note sk-behind: $id はまだ前の PR 待ち（behind）の gate を受けていない（PR を出して submit したあとで打ち直す）"
    fi

    # sk-restack: 前の課題が done になったあと、gate が載せ替えを頼む fix（restack: true）を返した
    if [ -z "$done_at" ]; then
      echo "note sk-restack: $id の前の課題 $prev はまだ done でない。sk-handoff・sk-github も未確認（オーナーが $prev をマージしたあとで打ち直す）"
      continue
    fi
    after=$(jq -c --arg d "$done_at" 'select(.at >= $d)' <<<"$recs")
    gone=$(jq -c --arg p "$prev" 'select(.decision == "behind" and .r0 == "前の課題 \($p) がマージされずに終わった")' <<<"$after")
    rs=$(jq -c --arg p "$prev" 'select(.decision == "fix" and .restack != false and .r0 == "前の課題 \($p) が main に入った。andon issue restack で載せ替える")' <<<"$after" | sed -n 1p)
    echo "  | 前の課題 $prev が done になった: $done_at。積んだ印を消した行: ${clr_at:-無し}"
    if [ -n "$gone" ]; then
      echo "note sk-restack: $id の前の課題 $prev はマージされずに終わった（behind の理由が「マージされずに終わった」）。載せ替えの道でないので sk-restack・sk-handoff・sk-github は未確認"
      continue
    elif [ -n "$rs" ]; then
      ok "sk-restack: 前の課題 $prev が done になったあと、gate が $id に載せ替えの fix（restack: true）を返した（$(jq -r .at <<<"$rs")）"; mark sk-restack
    elif [ -n "$clr_at" ] && [ -z "$(jq -c --arg c "$clr_at" 'select(.at < $c)' <<<"$after")" ]; then
      echo "note sk-restack: $id は前の課題 $prev が done になったあと、gate を受ける前に担当が自分で載せ替えた（$clr_at）。gate が載せ替えを頼む道は通っていない"
    else
      later=$(jq -c --arg c "${clr_at:-9999}" 'select(.at < $c)' <<<"$after" | sed -n 1p)
      if [ -n "$later" ]; then
        fail "sk-restack: 前の課題 $prev が done になったあと、$id の gate が載せ替えの fix でない: $later"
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
    [ "$cby" != "terminal:$cos" ] || echo "note sk-handoff: $id の積んだ印を消したのが Chief of Staff の端末（$cby）。担当の andon issue restack でなく手で消した"
    if [ -z "$final" ]; then
      echo "note sk-handoff: $id は載せ替えのあと、まだ gate を受けていない（submit したあとで打ち直す）"
    else
      fd=$(jq -r .decision <<<"$final")
      case $fd in
        approve | needs_human)
          if [ -n "$rev" ]; then
            ok "sk-handoff: $id は載せ替えたあと review に入り、gate が main へ向く PR として $fd（レベル $(jq -r '.tier // "-"' <<<"$final")）を決めた"; mark sk-handoff
          else
            fail "sk-handoff: $id の載せ替えのあとの gate が $fd なのに、review に入った行が無い"
          fi ;;
        behind) fail "sk-handoff: $id は積んだ印を消したあとも前の PR 待ち（behind）の gate を受けた: $final" ;;
        *) echo "note sk-handoff: $id は載せ替えのあとの最後の gate が $fd（直して出し直したあとで打ち直す）" ;;
      esac
    fi

    # sk-github: GitHub の PR が、既定の branch へ向き、draft でなく、stack の欄が空で、stack に入った出来事が無い。
    # 向き先の付け替えの出来事（GitHub か restack か）と、draft を外した時刻を並べる
    pr=$(jq -r 'select(.pr != null) | .pr' <<<"$recs" | sed -n '$p')
    [ -n "$pr" ] || pr=$(jq -r '.pr // empty' "$lib/report.json" 2>/dev/null)
    if [[ ! "$pr" =~ ^https://github\.com/([^/]+/[^/]+)/pull/([0-9]+)$ ]]; then
      echo "note sk-github: $id の PR の URL が読めない（${pr:-無し}）"
      continue
    fi
    rslug=${BASH_REMATCH[1]} num=${BASH_REMATCH[2]}
    if ! p=$("$gh" api -H "$ghv" "repos/$rslug/pulls/$num" 2>"$tmp/gh.err"); then
      echo "note sk-github: $id の PR $pr を gh api で読めない: $(sed -n 1p "$tmp/gh.err")"
      continue
    fi
    if ! tl=$("$gh" api -H "$ghv" --paginate "repos/$rslug/issues/$num/timeline" 2>"$tmp/gh.err" | jq -sc 'add // []'); then
      echo "note sk-github: $id の PR $pr の出来事（timeline）を gh api で読めない: $(sed -n 1p "$tmp/gh.err")"
      continue
    fi
    echo "  | \$ gh api -H '$ghv' repos/$rslug/pulls/$num"
    jq -c '{base: .base.ref, default: .base.repo.default_branch, draft, state, merged, has_stack: has("stack"), stack}' <<<"$p" | sed 's/^/  |   /'
    echo "  | \$ gh api -H '$ghv' --paginate repos/$rslug/issues/$num/timeline（向き先・draft・stack の出来事）"
    ev=$(jq -c '.[] | select(.event | IN("base_ref_changed", "automatic_base_change_succeeded", "automatic_base_change_failed", "ready_for_review", "convert_to_draft", "added_to_stack", "removed_from_stack"))
      | {event, at: .created_at, actor: (.actor.login // null)}' <<<"$tl")
    [ -z "$ev" ] || sed 's/^/  |   /' <<<"$ev"
    f0=$fails
    [ "$(jq -r '.base.ref' <<<"$p")" = "$(jq -r '.base.repo.default_branch' <<<"$p")" ] || fail "sk-github: $id の PR $pr の向き先が既定の branch でなく $(jq -r .base.ref <<<"$p")"
    [ "$(jq -r '.draft' <<<"$p")" = false ] || fail "sk-github: $id の PR $pr が載せ替えたあとも draft のまま（$(jq -r .draft <<<"$p")）"
    [ "$(jq -r '.stack // null' <<<"$p")" = null ] || fail "sk-github: $id の PR $pr の stack の欄が空でない: $(jq -c .stack <<<"$p")"
    ! grep -q '"event":"added_to_stack"' <<<"$ev" || fail "sk-github: $id の PR $pr に stack に入った出来事（added_to_stack）がある"
    rd=$(jq -r 'select(.event == "ready_for_review") | .at' <<<"$ev" | sed -n '$p')
    [ -n "$rd" ] || fail "sk-github: $id の PR $pr に draft を外した出来事（ready_for_review）が無い（draft の PR として出ていない）"
    if [ "$fails" = "$f0" ]; then
      rb=$(jq -r --arg c "$clr_at" 'select((.event | IN("base_ref_changed", "automatic_base_change_succeeded")) and .at < $c) | "\(.event) \(.at) \(.actor // "?")"' <<<"$ev" | sed -n 1p)
      ok "sk-github: $id の PR は既定の branch へ向き、draft でなく（draft を外した $rd）、stack の欄が空で、stack に入った出来事が無い。載せ替え（$clr_at）より前の向き先の付け替え: ${rb:-無し（GitHub は付け替えていない）}"
      mark sk-github
    fi
  done < <(since <<<"$rows" | jq -r 'select((.change.stacked_on // "") != "") | [.id, .change.stacked_on, (.change.stacked_base // ""), (.row | tostring), .at, .by] | @tsv')
done

echo "-- 当てたあとに積んで起動した課題 $n 件"
if [ "$n" = 0 ]; then
  echo "note sk-launch: 当てたあとに Chief of Staff が積んで起動した課題が無い（stacked_on を書いた行が無い）。sk-behind・sk-restack・sk-handoff・sk-github も未確認"
fi
[ "$fails" = 0 ] || exit 1
for s in sk-launch sk-behind sk-restack sk-handoff sk-github; do [ -n "${okd[$s]:-}" ] || exit 3; done
exit 0
