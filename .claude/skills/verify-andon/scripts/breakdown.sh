# breakdown.sh: journeys/otel.sh が cell.sh のあとに source する。結果の記録の内訳を比べる breakdown_check を持つ（ot-breakdown。ADR-0060 受け入れ条件 16）。
# 読むだけ。何も書かない・何も起動しない。判定は週1回の点検と名指しの検証で道を回して見る（tests/verify-andon.sh は道を回さない）。
# 使うもの: cell.sh の $ws・$d_at・$d_until・since・cell_rows・zreal・ok・fail・$fails。BREAKDOWN_GRACE（秒。既定 600）は、done から結果の記録を待つ間。
#
# 当てたあとに Claude Code の担当として起動した課題ごとに:
#   - まだ done でなければ数えない。
#   - done から BREAKDOWN_GRACE を過ぎても outcome.json が無ければ fail（dispatcher が結果の記録を書けていない）。過ぎていなければ note。
#   - outcome.json の at が、dispatcher が切り替わった時刻 $d_at より前か、次の dispatcher に切り替わった時刻 $d_until から後なら note（別の dispatcher が書いた）。at が無いか、秒までの UTC の Z の形で実在する時刻でなくても note（outcome_at_why）。
#   - outcome.json に breakdown のキーが無ければ fail（当てた dispatcher が書いていない）。
#   - breakdown が null なのに課題の置き場の traces.jsonl に行があれば fail（記録があるのに数えていない）。行が無ければ note（受け口が止まっていた）。
#   - 内訳のトークンの合計（4 種の和）から、課題の置き場の traces.jsonl の裏の呼び出しのトークン（side_tokens）を引いた数が、
#     sessions[].cost のトークンの合計の上下 5% に入らなければ fail、入れば ok に数える。内訳は claude_code.llm_request の全部を数え、
#     セッションの記録は会話の記録（本筋とサブエージェントの .jsonl）に残る呼び出しだけを数えるので、会話の記録に残らない裏の
#     呼び出し（プロンプトの提案・compact・タイトル作り・サブエージェントの要約など）の分だけ内訳が多い。
#     置き場の記録が無いか開けなければ、引く数が決まらないので note（比べない。読めないものを裏の呼び出し 0 と取り違えない）。
#   - 内訳が null でなければ、知識の読み breakdown.knowledge（ot-knowledge。ADR-0061 受け入れ条件 13）を見る。キーが無ければ fail
#     （当てた dispatcher が数えていない）。読んだページがあれば、その課題を ok に数える。ページが空なのに課題の置き場の
#     traces.jsonl が wiki のページ（<ANDON_WORKSPACE>/wiki/ の entities・topics・sources の下の .md）を名指していれば fail（数えていない）。
#   - 内訳が null でなければ、CI 待ち breakdown.waits.ci_ms（ot-ciwait）を見る。課題の置き場の traces.jsonl で、hc run --bg で
#     裏に回した checks（gh pr checks・gh run watch・andon issue checks）の Bash のすぐ次の、同じセッションの Bash が hc wait で新しい宛先を名指して
#     待った時間か、hc wait を打たずに終わりの知らせで待った（回してから宛先を初めて名指すまでの）時間
#     （ciwait_ms。結び方が 1 通りに決まる所の最も長いもの）が 1 秒以上なら、ci_ms がそれ以上でなければ fail
#     （裏の checks の待ちを数えていない）。
# 上下 5% に入った課題があれば ok（件数は入った課題の数）、比べた課題がどれも入らなければ FAIL の行だけ、片付いた課題が無いか比べられなければ note（未確認）。ot-knowledge は、ページを読んだ課題があれば ok、
# 無ければ note（wiki のページを読んだ担当の課題を Chief of Staff に 1 件片付けてもらってから打ち直す）。ot-ciwait は、比べた課題が
# あれば ok、無ければ note（PR を出して checks を裏で待った担当の課題を片付けてもらってから打ち直す）。
#
# ciwait_ms <traces.jsonl>: 裏に回した checks の Bash のすぐ次の Bash が hc wait で待った時間（ミリ秒）の最も長いもの。無ければ 0。
# 結び方が 1 通りに決まる所だけを読む: その Bash が裏に回すのは checks の 1 つだけで、それより前にそのセッションで裏に回した
# 端末の数と、それまでに hc wait・get・read・rm・kill が名指した宛先の数が同じ（前に回した端末の宛先がどれも出ている）で、
# すぐ次の Bash が hc wait で名指す宛先が、それまでに出ていない。
# 知らせで待つ形（worker skill §3 の 4）も同じ条件で読む: 回したあと、ほかの端末を裏に回さずに、まだ出ていない宛先を初めて
# 名指した Bash までの時間（回した Bash の始まりから、その Bash の始まりまで。hc wait ならその終わりまで）。
ciwait_ms() {
  jq -s '
    [.[] | .resourceSpans[]? | (.resource.attributes // []) as $ra | .scopeSpans[]?.spans[]? | select(.name == "claude_code.tool")
        | ((.attributes // []) + $ra) as $a
        | {s: ([$a[] | select(.key == "session.id") | .value.stringValue][0] // ""),
           st: (.startTimeUnixNano | tonumber), en: (.endTimeUnixNano | tonumber),
           c: ([$a[] | select(.key == "full_command") | .value.stringValue][0] // "")}]
      | unique_by([.s, .st, .c]) | group_by(.s) | map(sort_by(.st))
      | "(^|[\\s;&|(])hc\\s+run\\b[^;&|()\\n]*--bg" as $bg
      | "(^|[\\s;&|(])hc\\s+(wait|get|read|rm|kill)\\s+(-[^\\s]*\\s+([0-9]+\\s+)?)*((?<a>[^\\s/;&|()]+/)?t[0-9a-z]+)([\\s;&|)]|$)" as $use
      | [.[] | . as $l | range(0; length - 1) as $i
          | select($l[$i].c | test("(^|[\\s;&|(])hc\\s+run\\b[^;&|()\\n]*--bg[^;&|()\\n]*(gh\\s+(pr\\s+checks|run\\s+watch)|andon\\s+issue\\s+checks)"))
          | select([$l[$i].c | match($bg; "g")] | length == 1)
          | ([$l[0:$i][] | .c | match($bg; "g")] | length) as $nb
          | ([$l[0:$i][] | .c | match($use; "g") | .captures[4].string] | unique) as $seen
          | ([$l[$i + 1].c | match($use; "g") | select(.captures[1].string == "wait") | .captures[4].string]) as $w
          | select(($w | length) > 0 and ($seen | index($w[0]) == null) and $nb == ($seen | length))
          | (($l[$i + 1].en - $l[$i + 1].st) / 1000000 | floor)]
      + [.[] | . as $l | range(0; length - 1) as $i
          | select($l[$i].c | test("(^|[\\s;&|(])hc\\s+run\\b[^;&|()\\n]*--bg[^;&|()\\n]*(gh\\s+(pr\\s+checks|run\\s+watch)|andon\\s+issue\\s+checks)"))
          | select([$l[$i].c | match($bg; "g")] | length == 1)
          | ([$l[0:$i][] | .c | match($bg; "g")] | length) as $nb
          | ([$l[0:$i][] | .c | match($use; "g") | .captures[4].string] | unique) as $seen
          | select($nb == ($seen | length))
          | ([range($i + 1; length) as $j
              | {j: $j, n: [$l[$j].c | match($use; "g") | {v: .captures[1].string, a: .captures[4].string} | select(.a as $a | $seen | index($a) == null)]}
              | select((.n | length) > 0)] | first) as $f
          | select($f != null)
          | select([$l[$i + 1:$f.j][] | .c | match($bg; "g")] | length == 0)
          | (if $f.n[0].v == "wait" then $l[$f.j].en else $l[$f.j].st end) as $end
          | (($end - $l[$i].st) / 1000000 | floor)]
      | max // 0' "$1" 2>/dev/null || echo 0
}

# side_tokens <traces.jsonl>: 会話の記録に残らない裏の呼び出しのトークンの合計（4 種の和）。置き場の記録が無いか開けなければ、何も出さずに 1 で返る（0 と取り違えない）。
# claude_code.llm_request の span（trace と span の id で1回。内訳と同じ）のうち、query_source_safe があって、本筋（repl_main_thread）
# でもサブエージェントの会話（agent. で始まる）でもないもの。query_source_safe の無い span は会話の呼び出しに数える（引かない）。
# JSON でない行は、その行だけを飛ばす（内訳の BreakdownOf と同じ）。
side_tokens() {
  local n
  n=$(jq -nR '
    [inputs | fromjson? | .resourceSpans[]? | .scopeSpans[]?.spans[]? | select(.name == "claude_code.llm_request" and (.traceId // "") != "" and (.spanId // "") != "")
        | (.attributes // []) as $a
        | {k: [.traceId, .spanId],
           q: ([$a[] | select(.key == "query_source_safe") | .value.stringValue][0] // null),
           t: ([$a[] | select(.key | IN("input_tokens", "output_tokens", "cache_read_tokens", "cache_creation_tokens"))
                | .value | (.intValue // .doubleValue // .stringValue // 0) | tonumber? // 0] | add // 0)}]
      | unique_by(.k)
      | [.[] | select(.q != null and .q != "repl_main_thread" and (.q | startswith("agent.") | not)) | .t] | add // 0' 2>/dev/null <"$1") || return 1
  [[ "$n" =~ ^[0123456789]+$ ]] || return 1
  echo "$n"
}

# outcome_at_why <at>: 結果の記録の at が、dispatcher が切り替わった時刻 $d_at から次に切り替わった時刻 $d_until の前までに入れば 0 で何も出さない。
#   入らないか読めなければ、理由（「の at …」か「は …」で始まる句）を出して 1 で返る。at は字の順で端と比べるので、秒までの UTC の Z の形で、
#   date で読み直して同じ字に戻るものだけを比べる（cell.sh の zreal。形だけ合う 99:99:99 や英字の値は、字の順では間に入りうる）
outcome_at_why() {
  local at=$1
  if [ -z "$at" ]; then echo "の at が無いか文字列でない（どの dispatcher が書いたか決まらない）"; return 1; fi
  if ! zreal "$at"; then echo "の at $at が読めない（秒までの UTC の Z の形で実在する時刻でない。どの dispatcher が書いたか決まらない）"; return 1; fi
  if [[ "$at" < "$d_at" ]]; then echo "は $at に書かれ、dispatcher が切り替わった $d_at より前（前の dispatcher が書いた）"; return 1; fi
  if [ -n "$d_until" ] && ! [[ "$at" < "$d_until" ]]; then echo "は $at に書かれ、次の dispatcher に切り替わった $d_until から後（次の dispatcher が書いた）"; return 1; fi
  return 0
}

breakdown_check() {
  local root=${XDG_STATE_HOME:-$HOME/.local/state}/andon/otel grace=${BREAKDOWN_GRACE:-600} now kanban id slug o oat why done_at bsum ssum tr kpages kraw ciw ci side
  local nb=0 ndone=0 bpairs=() nk=0 kread=() nciw=()
  now=$(date -u +%s)
  while IFS=$'\t' read -r kanban id; do
    [ -n "$id" ] || continue
    slug=$(basename "$(dirname "$kanban")")
    done_at=$(cell_rows "$kanban/log.jsonl" | jq -r --arg id "$id" 'select(.id == $id and (.change.status? // null) != null) | [.at, .change.status] | @tsv' 2>/dev/null | tail -n 1)
    [ "${done_at#*$'\t'}" = done ] || continue
    done_at=${done_at%%$'\t'*}
    ndone=$((ndone + 1))
    o=$kanban/issues/$id/library/outcome.json
    if [ ! -f "$o" ]; then
      if [ $((now - $(date -u -d "$done_at" +%s))) -ge "$grace" ]; then
        fail "ot-breakdown: $slug/$id は $done_at に done になったのに、結果の記録 $o が無い（dispatcher が書けていない）"
      else
        echo "note ot-breakdown: $slug/$id は $done_at に done になったばかりで、結果の記録はまだ無い。次の見回りのあとに打ち直す"
      fi
      continue
    fi
    oat=$(jq -r '.at | strings' "$o" 2>/dev/null) || oat=
    # 結果の記録は dispatcher が書くので、dispatcher が切り替わった時刻で両端を切る（前の dispatcher・次の dispatcher が書いた記録は読まない）
    why=$(outcome_at_why "$oat") || { echo "note ot-breakdown: $slug/$id の結果の記録 $o $why。比べていない"; continue; }
    if [ "$(jq -r 'has("breakdown")' "$o" 2>/dev/null)" != true ]; then
      fail "ot-breakdown: $o に breakdown のキーが無い（当てた dispatcher が書いていない）"
      continue
    fi
    read -r bsum ssum < <(jq -r '[([.breakdown.tokens // {} | .[]] | add // "null"), ([.sessions // [] | .[].cost.tokens // {} | .[]] | add // "null")] | @tsv' "$o" 2>/dev/null) || true
    echo "  | $slug/$id: 内訳のトークン ${bsum:-?}・セッションの記録のトークン ${ssum:-?}"
    if [ "${bsum:-null}" = null ]; then
      tr=$root/$slug/issues/$id/traces.jsonl
      if [ -n "$(grep -m 1 -v '^[[:space:]]*$' "$tr" 2>/dev/null)" ]; then
        fail "ot-breakdown: $slug/$id は置き場 $tr に記録があるのに、内訳が null（数えていないか、読めなかった。dispatcher のログを見る）"
      else
        echo "note ot-breakdown: $slug/$id は置き場に記録が無く、内訳が null（受け口が止まっていた）。比べていない"
      fi
      continue
    fi
    if [ "$bsum" = 0 ]; then
      : # モデルの呼び出しの span が無い内訳（Claude Code の span が無ければ knowledge も無い）は知識の読みを見ない
    elif [ "$(jq -r '.breakdown | has("knowledge")' "$o" 2>/dev/null)" != true ]; then
      fail "ot-knowledge: $o の内訳に knowledge のキーが無い（当てた dispatcher が知識の読みを数えていない）"
    else
      nk=$((nk + 1))
      kpages=$(jq -r '[.breakdown.knowledge.pages[]? | "\(.path)×\(.reads)"] | join(",")' "$o" 2>/dev/null) || kpages=
      echo "  | $slug/$id: 知識の読み 目録 $(jq -r '.breakdown.knowledge.index_reads // 0' "$o" 2>/dev/null)・ページ ${kpages:-無し}"
      tr=$root/$slug/issues/$id/traces.jsonl
      if [ -n "$kpages" ]; then
        kread+=("$id($kpages)")
      elif kraw=$(grep -o -m 1 -E "$ws/wiki/(entities|topics|sources)/[A-Za-z0-9_.@+/-]+\.md([^A-Za-z0-9_.@+/-]|$)" "$tr" 2>/dev/null); then
        fail "ot-knowledge: $slug/$id は置き場 $tr の記録が wiki のページを名指しているのに（${kraw%%.md*}.md）、内訳のページが空（数えていない）"
      fi
    fi
    tr=$root/$slug/issues/$id/traces.jsonl
    ciw=$(ciwait_ms "$tr")
    if [ "${ciw:-0}" -ge 1000 ]; then
      ci=$(jq -r '.breakdown.waits.ci_ms // 0' "$o" 2>/dev/null) || ci=0
      echo "  | $slug/$id: CI 待ち ${ci}ms・裏に回した checks を hc wait で待った最も長い 1 回 ${ciw}ms"
      if [ "${ci:-0}" -ge "$ciw" ]; then
        nciw+=("$id")
      else
        fail "ot-ciwait: $slug/$id は置き場 $tr の記録で hc run --bg で裏に回した checks を hc wait で ${ciw}ms 待ったのに、内訳の CI 待ちが ${ci}ms（裏の checks の待ちを数えていない）"
      fi
    fi
    if [ "${ssum:-null}" = null ] || [ "$ssum" = 0 ]; then
      echo "note ot-breakdown: $slug/$id はセッションの記録のトークンが無い（セッションの記録が読めない）。比べていない"
      continue
    fi
    if ! side=$(side_tokens "$tr"); then
      echo "note ot-breakdown: $slug/$id は置き場の記録 $tr が無いか読めず、内訳から引く裏の呼び出しのトークンが決まらない。比べていない"
      continue
    fi
    nb=$((nb + 1))
    echo "  | $slug/$id: 置き場の記録の、会話の記録に残らない裏の呼び出しのトークン $side"
    if awk -v b="$bsum" -v x="$side" -v s="$ssum" 'BEGIN { d = (b - x - s) / s; if (d < 0) d = -d; exit !(d <= 0.05) }'; then
      bpairs+=("$id")
    else
      fail "ot-breakdown: $slug/$id の内訳のトークン $bsum から裏の呼び出しのトークン $side を引いた数が、セッションの記録のトークン $ssum の上下 5% に入らない。端末を片付けるときに最後の分が送られ切っていないかを調べる"
    fi
  done < <(for f in "$ws"/projects/*/kanban/issues/*/library/launches.jsonl; do
    since "$f" | jq -r --arg k "${f%/issues/*}" 'select(.role == "worker" and ((.profile // "") | test("codex") | not)) | [$k, .issue] | @tsv'; done | sort -u)
  # ok の行は上下 5% に入った課題があるときだけ出し、件数はその数にする（比べて入らなかった課題は上の FAIL の行が結果）
  if [ "${#bpairs[@]}" -gt 0 ]; then
    ok "ot-breakdown: 当てたあとに片付いた担当の課題 ${#bpairs[@]} 件の結果の記録に内訳があり、トークンの合計から裏の呼び出しの分を引いた数がセッションの記録の上下 5% に入る（${bpairs[*]}）"
  elif [ "$nb" -gt 0 ]; then
    : # 比べた課題はどれも上下 5% に入らなかった（上の FAIL の行）
  elif [ "$ndone" = 0 ]; then
    echo "note ot-breakdown: 当てたあとに起動した Claude Code の担当の課題が、まだ片付いていない。Chief of Staff に試しの課題を 1 件片付けてもらってから打ち直す"
  else
    echo "note ot-breakdown: 当てたあとに片付いた担当の課題 $ndone 件は、どれも比べられなかった（上の note）"
  fi
  if [ "${#nciw[@]}" -gt 0 ]; then
    ok "ot-ciwait: 当てたあとに片付いた担当の課題の内訳の CI 待ちに、hc run --bg で裏に回した checks を hc wait で待った時間が入る（${nciw[*]}）"
  else
    echo "note ot-ciwait: 当てたあとに片付いた担当の課題の記録に、hc run --bg で裏に回した checks を hc wait で 1 秒以上待った所が無い。PR を出して checks を裏で待った担当の課題を Chief of Staff に 1 件片付けてもらってから打ち直す"
  fi
  if [ "${#kread[@]}" -gt 0 ]; then
    ok "ot-knowledge: 当てたあとに片付いた担当の課題の内訳に、読んだ wiki のページがある（${kread[*]}）"
  else
    echo "note ot-knowledge: 当てたあとに片付いた担当の課題 $nk 件の内訳に、読んだ wiki のページが無い。wiki のページを読んだ担当の課題を Chief of Staff に 1 件片付けてもらってから打ち直す"
  fi
}
