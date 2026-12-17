#!/usr/bin/env bash
# gate（features/gate.md）。当てたあとに dispatcher が回した gate の記録（library/gate/<head>.json）を読む。読むだけ。
# 当てたあと（検証する commit が当たっていた間）に gate が1回も回っていなければ、gt-record・gt-route は読まず、
# gt-answer（dispatcher が閉じた問い。オーナーのマージでも閉じるので gate の記録が無くても起きる）だけを読んで 3（未確認）。
set -uo pipefail
. "$(dirname "$0")/../cell.sh"
# gate の記録は dispatcher が書くので、dispatcher が切り替わった時刻が決まらない回は読まない（cell.sh の need_switched）
need_switched

# 記録を 1 つずつ読む。JSON の object で時刻 at が文字列の記録は、dsince で当てたあと（dispatcher が切り替わった時刻から）のものだけを残す。
# 読めない記録（JSON の object でないか、at が文字列でない）は時刻で区切れないので、ファイルを書き換えた時刻が同じ間に入るものを数えて落とす
# （黙って捨てると、壊れた記録があっても形どおりと読む）。書き換えた時刻が読めなければ、間に入るものと数える
d_from=$(date -u -d "$d_at" +%s) d_to=
[ -z "$d_until" ] || d_to=$(date -u -d "$d_until" +%s)
recs= broken=()
for f in "$ws"/projects/*/kanban/issues/*/library/gate/*.json; do
  [ -f "$f" ] || continue
  if r=$(jq -ce --arg f "$f" 'if type == "object" and (.at | type) == "string" then . + {file: $f} else false end' "$f" 2>/dev/null); then
    recs+=$r$'\n'
  else
    m=$(stat -c %Y "$f" 2>/dev/null) || m=$d_from
    if ((m >= d_from)) && { [ -z "$d_to" ] || ((m < d_to)); }; then broken+=("$f"); fi
  fi
done
recs=$(printf '%s' "$recs" | dsince)
n=$(grep -c . <<<"$recs" || true)
nrec=$n # 下の gt-answer の read が n を問いの番号に使う
echo "-- gt-record: 当てたあとの gate の記録 $n 件（読めない記録 ${#broken[@]} 件）"
f0=$fails
[ "${#broken[@]}" = 0 ] || fail "gt-record: 読めない gate の記録がある（JSON の object でないか、時刻 at が文字列でない）: ${broken[*]}"
if [ "$n" = 0 ]; then
  echo "note gt-record: 当てたあとに gate が回っていない。gt-record・gt-route は未確認。次の課題が review に入ったあとで打ち直す"
else
  jq -c '{at, id, pr, head: (.head | tostring)[0:12], tier, decision, merged, reasons: (.reasons | length), checks: .github_checks.state, review: .review.state}' <<<"$recs" | sed 's/^/  | /'
  # 条件ごとに、外れた記録を理由の文つきで落とす（1 つの条件ごとに 1 つの理由の文）。
  # behind（前の PR 待ち。ADR-0067 決めたこと 8）は、理由の 1 行目が前の課題を名指す決まった文（internal/gate の BehindReason か、
  # 前の課題がマージされずに終わったときの PrevGoneReason。決めたこと 14）で、名指す課題はその課題に積んだ前の課題（kanban の履歴の stacked_on）で、
  # dispatcher はマージしない（merged が false）。課題の番号の prefix は kanban と同じ [A-Z][A-Z0-9]*。jq の ^ と $ は改行の隣でも当たるので、
  # 文字列の端は \A と \z で固定する。型の違う値（数の head など）で jq が止まらないよう型を先に見て、それでも jq が止まれば外れた記録として落とす
  behind_re='\A前の課題 (?<p>[A-Z][A-Z0-9]*-[0-9]+) (の PR がまだ main に入っていない|がマージされずに終わった)\z'
  # rcheck <理由の文> <外れた記録を選ぶ jq の式（$re は behind の理由の 1 行目の正規表現）>
  rcheck() {
    local bad
    bad=$(jq -c --arg re "$behind_re" "select($2)" <<<"$recs" 2>&1) || bad=${bad:-jq が止まった}
    [ -z "$bad" ] || { fail "gt-record: $1"; sed 's/^/  | /' <<<"$bad"; }
  }
  rcheck '判定が approve・fix・needs_human・behind のどれでもない記録がある' '.decision | IN("approve", "fix", "needs_human", "behind") | not'
  rcheck 'レベルが A・B・C のどれでもない記録がある' '.tier | IN("A", "B", "C") | not'
  rcheck 'head が 40 桁の commit でない記録がある' '(.head | type) != "string" or (.head | test("\\A[0-9a-f]{40}\\z") | not)'
  rcheck '理由が配列でない記録がある' '(.reasons | type) != "array"'
  rcheck 'behind の記録の理由の 1 行目が、前の課題を名指す決まった文（PR がまだ main に入っていない・マージされずに終わった）でない' \
    '.decision == "behind" and ((.reasons | type) != "array" or (.reasons[0] | type) != "string" or (.reasons[0] | test($re) | not))'
  rcheck 'behind の記録の merged が false でない（behind では dispatcher はマージしない）' '.decision == "behind" and .merged != false'
  # 決まった文が名指す前の課題は、その課題の stacked_on に書いた課題（internal/gate の Decide は f.StackedOn を名指す）。積んだ印は載せ替えで
  # 消えるので、今の値でなく kanban の履歴（log.jsonl）に書いた行を探す。履歴は cell_rows で 1 行ずつ読み、読めない行は控えて未確認にする
  # 行が見つからず、その履歴に読めない行があれば、積んだ行が読めない行だったかもしれないので数えない（cell_unread_in。道は未確認で終わる）
  unstacked= unsure=
  while IFS=$'\t' read -r prev file; do
    [ -n "$file" ] || continue
    iid=${file%/library/gate/*}; iid=${iid##*/}
    lg=${file%%/issues/*}/log.jsonl
    cell_rows "$lg" | jq -e --arg id "$iid" --arg p "$prev" 'select(.id == $id and (.change.stacked_on? // null) == $p)' >/dev/null 2>&1 && continue
    if cell_unread_in "$lg"; then unsure+=$'\n'"  | $file（前の課題 $prev）"; else unstacked+=$'\n'"  | $file（前の課題 $prev）"; fi
  done < <(jq -r --arg re "$behind_re" 'select(.decision == "behind" and (.reasons | type) == "array" and (.reasons[0] | type) == "string")
    | (.reasons[0] | capture($re).p) as $p | [$p, .file] | @tsv' <<<"$recs" 2>/dev/null)
  [ -z "$unstacked" ] || fail "gt-record: behind の記録の理由の 1 行目が名指す前の課題を、課題の stacked_on に書いた行が kanban の履歴に無い$unstacked"
  [ -z "$unsure" ] || echo "note gt-record: behind の記録が名指す前の課題を stacked_on に書いた行が見つからないが、履歴に読めない行があるので、無いとは読まない$unsure"
  if [ "$fails" = "$f0" ]; then
    ok "gt-record: 当てたあとの gate $n 回は、全部が判定・レベル・head・理由の形を持つ（behind は積んだ前の課題を名指す理由が先頭で、マージしていない）"
  fi

  # gt-route: 判定が kanban に届いた（fix は担当へ、needs_human は問い、approve はマージかオーナーへ、behind は review のまま）。課題の今の status を並べる。
  # behind は問いを出さないので、その記録を名指す gate の問い（facts に「gate の記録 <パス>」）があれば落とす。
  # $ws を cwd にしても kanban は見つからない（projects/*/kanban が複数あり得る）ので、記録のパスから kanban の親を KANBAN_ROOT に渡す
  unread=0 f0=$fails
  while IFS=$'\t' read -r id decision merged file; do
    st=$(KANBAN_ROOT="${file%%/kanban/issues/*}" kanban show "$id" --json 2>/dev/null | jq -r '.issue.status // empty')
    [ -n "$st" ] || { st='?'; unread=$((unread + 1)); }
    echo "  | $id: 判定 $decision・merged $merged・今の status $st"
    [ "$decision" = behind ] || continue
    # 前の PR 待ちのまま（課題の最後の gate の記録がこの behind で、報告の commit がその head）なら、課題は review にいる。
    # 動かしてよいのは Chief of Staff（差し戻し・取り消し）だけで、最後に status を変えた行の書き手が今の Chief of Staff の端末なら数えない
    lib=${file%/gate/*} k=${file%%/issues/*}
    last=$(for r in "$lib"/gate/*.json; do jq -r '.at // empty' "$r" 2>/dev/null; done | sort | sed -n '$p')
    now=$(jq -r '.commit // empty' "$lib/report.json" 2>/dev/null)
    if [ "$(jq -r '.at' "$file")" = "$last" ] && { [ -z "$now" ] || [ "$now" = "$(jq -r .head "$file")" ]; } && [ "$st" != review ]; then
      cos=$(sed -n 's/^chief_of_staff: *//p' "$k/config.yaml" 2>/dev/null | tr -d "\"'" | sed -n 1p)
      by=$(cell_rows "$k/log.jsonl" | jq -r --arg id "$id" 'select(.id == $id and .change.status) | .by' 2>/dev/null | sed -n '$p')
      if [ -n "$cos" ] && [ "$by" = "terminal:$cos" ]; then
        echo "  | $id: 前の PR 待ちのあと Chief of Staff（$by）が $st に動かした"
      elif cell_unread_in "$k/log.jsonl"; then
        # 最後に status を変えた行が読めない行だったかもしれないので、書き手を決めない（道は未確認で終わる）
        echo "note gt-route: 前の PR 待ちのままの課題 $id が $st にいる。最後に status を変えたのは ${by:-不明}と読めたが、履歴に読めない行があるので書き手を決めない"
      else
        fail "gt-route: 前の PR 待ち（behind）のままの課題 $id が review でなく $st（最後に status を変えたのは ${by:-不明}。behind では dispatcher は課題を動かさない）"
      fi
    fi
    for q in "${file%/gate/*}"/questions/*.json; do
      [ -f "$q" ] || continue
      jq -e --arg f "gate の記録 $file" '.from == "gate" and ((.facts // []) | index($f))' "$q" >/dev/null 2>&1 \
        && fail "gt-route: 前の PR 待ち（behind）の記録 $file を名指す gate の問い ${q##*/} がある（behind は問いを出さない）"
    done
  done < <(jq -r '[.id, .decision, (.merged | tostring), .file] | @tsv' <<<"$recs")
  if [ "$unread" != 0 ]; then
    fail "gt-route: 課題 $unread 件の今の status を kanban show で読めない"
  elif [ "$fails" = "$f0" ]; then
    ok "gt-route: 判定ごとの課題の今の status を並べた（読み方は features/gate.md）。behind の記録を名指す gate の問いは無い"
  fi
fi

# gt-size: 行数の線（size_human_lines）は、既定の条件表（パッケージの gate.json）が持たず、セルの gate.local.json に書いたときだけ働く
# （ADR-0076 決めたこと 11）。パッケージの gate.json が持てば落とす（直す前の形）。gate.local.json は gate と同じに読む
# （internal/delegate の OwnerFile: セルの repo の HEAD のもので、最後に変えた commit の author が andon.toml の owner のときだけ重ねる）。
# 当てたあとの期間の中で gate.local.json を変えた commit があれば、記録ごとの表が分からないので未確認にする。
# 持たなければ、当てたあとの記録のどれも tier_reasons に size_human_lines の理由を持たない。持てば、changed_lines が線を超えた記録は
# その理由を持つ。線を超えた記録（持たない表では前の線の 1000 行を超えた記録）が無ければ ok にせず note
f0=$fails
lim= sized=
if ! pkg_lim=$(jq -e 'if type == "object" then (.size_human_lines // "") else error end' "$pkg/gate.json" 2>/dev/null); then
  fail "gt-size: パッケージの条件表 $pkg/gate.json を JSON の object で読めない"
elif [ "$pkg_lim" != '""' ]; then
  fail "gt-size: パッケージの既定の条件表 $pkg/gate.json が size_human_lines（$pkg_lim）を持つ（行数だけでオーナーへ回す前の形）"
elif local_json=$(git -C "$ws" show HEAD:gate.local.json 2>/dev/null); then
  owner=$(sed -n '/^[[:space:]]*\[/q; s/^[[:space:]]*owner[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$ws/andon.toml" 2>/dev/null | sed -n 1p)
  author=$(git -C "$ws" log -1 --format=%ae HEAD -- gate.local.json 2>/dev/null)
  changed=$(git -C "$ws" log --format=%h --since="$d_at" ${d_until:+--until="$d_until"} HEAD -- gate.local.json 2>/dev/null)
  if [ -n "$changed" ]; then
    sized=changed
  elif [ -n "$owner" ] && [ "$author" = "$owner" ]; then
    # キーが無いときは「持たない表」（gate と同じに既定の値が効く）。lim を空にして先へ進む。jq -e は何も出さないと終了コード 4 で
    # 終わるので使わない。-s で読み、値が1つの object で、キーがあれば schema が許し gate が *int で読める整数の書き方（0 から int64 の上限まで。null・false・負・小数・指数を除く）の
    # ときだけ通す。gate が断る値（internal/contract の noNull・int に入らない数）は「読めない」にする
    lim=$(jq -s 'if length == 1 and (.[0] | type) == "object" then (.[0] | if has("size_human_lines") then (.size_human_lines
        | if type == "number" and (tojson | test("\\A(0|[1-9][0-9]{0,17}|[1-9][0-9]{18})\\z"))
            and ((tojson | length) < 19 or tojson <= "9223372036854775807") then . else error end) else empty end)
      else error end' <<<"$local_json" 2>/dev/null) || sized=unread
  else
    echo "note gt-size: gate.local.json を最後に変えた author（$author）が owner（${owner:-無し}）でないので、gate と同じに重ねない"
  fi
fi
if [ "$fails" != "$f0" ]; then
  :
elif [ "$sized" = changed ]; then
  echo "note gt-size: 当てたあとの期間に gate.local.json を変えた commit がある（$(tr '\n' ' ' <<<"$changed")）。記録ごとの条件表が分からないので gt-size は未確認"
elif [ "$sized" = unread ]; then
  fail "gt-size: セルの repo の HEAD の gate.local.json を JSON の object で読めないか、size_human_lines が数でない"
elif [ "$n" = 0 ]; then
  echo "note gt-size: 当てたあとに gate が回っていない。gt-size は未確認"
else
  over=${lim:-1000}
  big=$(jq -c --argjson o "$over" 'select((.changed_lines | type) == "number" and .changed_lines > $o)' <<<"$recs")
  nbig=$(grep -c . <<<"$big" || true)
  echo "-- gt-size: セルの条件表の size_human_lines ${lim:-無し}。当てたあとの記録のうち $over 行を超えたもの $nbig 件"
  if [ -z "$lim" ]; then
    bad=$(jq -c 'select(any(.tier_reasons[]?; type == "string" and contains("size_human_lines"))) | {id, head, tier, tier_reasons, file}' <<<"$recs" 2>&1) || bad=${bad:-jq が止まった}
    [ -z "$bad" ] || { fail "gt-size: 条件表が size_human_lines を持たないのに、行数の線を理由に持つ記録がある"; sed 's/^/  | /' <<<"$bad"; }
  else
    bad=$(jq -c 'select(any(.tier_reasons[]?; type == "string" and contains("size_human_lines")) | not) | {id, head, tier, changed_lines, tier_reasons, file}' <<<"$big" 2>&1) || bad=${bad:-jq が止まった}
    [ -z "$bad" ] || { fail "gt-size: gate.local.json の size_human_lines $lim を超えたのに、行数の線を理由に持たない記録がある"; sed 's/^/  | /' <<<"$bad"; }
  fi
  if [ "$fails" = "$f0" ]; then
    if [ "$nbig" = 0 ]; then
      echo "note gt-size: 当てたあとに $over 行を超えた PR の記録が無い。行数の線の分かれ道は未確認。大きい PR が gate を通ったあとで打ち直す"
    elif [ -z "$lim" ]; then
      ok "gt-size: 既定の条件表と gate.local.json が size_human_lines を持たず、$over 行を超えた $nbig 件を含む当てたあとの記録のどれも、行数の線を理由に持たない"
    else
      ok "gt-size: gate.local.json の size_human_lines $lim を超えた $nbig 件は、どれも行数の線を理由に持つ"
    fi
  fi
fi

# gt-answer: dispatcher が閉じた問い（kanban の履歴で by が terminal:dispatcher の received）は、gate の問い（from: gate）だけ。
# dispatcher が答えも書いた問いは、印が machine で、「決め直した」の答えが名指す gate の記録が在る。閉じた問いが無ければ note（終了コードは変えない）
closed=0 f0=$fails
for k in "$ws"/projects/*/kanban; do
  [ -f "$k/log.jsonl" ] || continue
  while IFS=$'\t' read -r id n; do
    closed=$((closed + 1))
    from=$(jq -r '.from // "?"' "$k/issues/$id/library/questions/$n.json" 2>/dev/null || echo '?')
    q=$(KANBAN_ROOT="${k%/kanban}" kanban show "$id" --json 2>/dev/null | jq -c --argjson n "$n" '.questions[]? | select(.n == $n) | {answeredBy, decidedBy, answer}')
    echo "  | $id#$n: from $from・$(jq -r '"答えた \(.answeredBy // "?")・印 \(.decidedBy // "無し")・\(.answer // "答え無し")"' <<<"${q:-null}")"
    [ "$from" = gate ] || fail "gt-answer: dispatcher が gate の外の問い $id#$n（from $from）を閉じた"
    [ -n "$q" ] || { fail "gt-answer: 問い $id#$n を kanban show で読めない"; continue; }
    [ "$(jq -r '.answeredBy // empty' <<<"$q")" = terminal:dispatcher ] || continue
    [ "$(jq -r .decidedBy <<<"$q")" = machine ] || fail "gt-answer: dispatcher が答えた $id#$n の印が machine でない"
    rec=$(jq -r '.answer' <<<"$q" | sed -n 's/.*決め直した（記録 \([^）]*\)）.*/\1/p')
    [ -z "$rec" ] || [ -f "$rec" ] || fail "gt-answer: $id#$n の答えが名指す gate の記録 $rec が無い"
  done < <(dsince "$k/log.jsonl" | jq -r 'select(.by == "terminal:dispatcher" and .change.status == "received" and .change.question) | [.id, (.change.question | tostring)] | @tsv')
done
echo "-- gt-answer: 当てたあとに dispatcher が閉じた問い $closed 件"
if [ "$closed" = 0 ]; then
  echo "note gt-answer: 当てたあとに dispatcher が閉じた問いが無い。gate がオーナーへ回した PR の head が動くか、オーナーがマージしたあとで打ち直す"
elif [ "$fails" = "$f0" ]; then
  ok "gt-answer: dispatcher が閉じた問い $closed 件は全部 gate の問いで、dispatcher の答えは印が machine、名指す gate の記録が在る"
fi
# gt-past: 当てたあとに担当の submit が問いを越えて review に入った行（kanban review --past。kanban の履歴の forced）。越えた問いは gate の問い
# （from: gate）だけで、その問いの head（facts の「gate の記録 <…>gate/<head>.json」の行。行が無ければ gate が判定できずに出した問い）は、
# その行のあとに gate が判定した最初の記録の head と違う（今の head の問いは越えない）。Chief of Staff の端末の行（--force で越えた）は数えない。
# 行のあとに gate の記録が無い行（gate が wait か判定できずに終わった）と、最初の記録の順が分からない行（記録の時刻が行と同じ秒か、
# 最初の時刻の記録が 2 つ以上）は、今の head の問いかを確かめられないので ok に数えない。確かめた行が無ければ note（終了コードは変えない）
passed=0 unchecked=0 f0=$fails
for k in "$ws"/projects/*/kanban; do
  [ -f "$k/log.jsonl" ] || continue
  cos=$(sed -n 's/^chief_of_staff: *//p' "$k/config.yaml" 2>/dev/null | tr -d "\"'" | sed -n 1p)
  while IFS=$'\t' read -r id at by ns; do
    if [ -n "$cos" ] && [ "$by" = "terminal:$cos" ]; then continue; fi
    lib=$k/issues/$id/library
    after=$(for r in "$lib"/gate/*.json; do
      jq -r --arg at "$at" 'select((.at | type) == "string" and .at >= $at and (.head | type) == "string") | [.at, .head] | @tsv' "$r" 2>/dev/null
    done | sort)
    first=$(sed -n '1s/\t.*//p' <<<"$after")
    next=
    if [ -n "$first" ] && [ "$first" != "$at" ] && [ "$(grep -c "^$first"$'\t' <<<"$after")" = 1 ]; then
      next=$(sed -n '1s/.*\t//p' <<<"$after")
    fi
    if [ -n "$next" ]; then passed=$((passed + 1)); else unchecked=$((unchecked + 1)); fi
    for n in ${ns//,/ }; do
      from=$(jq -r '.from // "?"' "$lib/questions/$n.json" 2>/dev/null || echo '?')
      # 事実の行の語は gate の記録（前のバージョンは別の語）。パスは絶対でも相対でも、最後の gate/<head>.json を読む（gate.QuestionHead と同じ）
      qhead=$(jq -r '[(.facts // [])[] | strings | capture("の記録 (.*/)?gate/(?<h>[0-9a-f]{40})[.]json\\z").h] | .[0] // empty' "$lib/questions/$n.json" 2>/dev/null)
      echo "  | $id#$n: review にした $by・from $from・問いの head ${qhead:-無し（判定できずに出した問い）}・review の行のあとの gate の head ${next:-無し（確かめられない）}"
      [ "$from" = gate ] || fail "gt-past: 担当の submit が gate の外の問い $id#$n（from $from）を越えた"
      if [ -n "$qhead" ] && [ "$qhead" = "$next" ]; then
        fail "gt-past: 担当の submit が、review の行のあとに gate が判定した head（${next:0:12}）の gate の問い $id#$n を越えた"
      fi
    done
  done < <(dsince "$k/log.jsonl" | jq -r 'select(.change.status == "review" and (.change.forced | type) == "array") | [.id, .at, .by, (.change.forced | map(tostring) | join(","))] | @tsv')
done
echo "-- gt-past: 当てたあとに担当の submit が問いを越えて review に入った行のうち、あとの最初の gate の記録の順が分かる行 $passed 件（記録が無いか順が分からない行 $unchecked 件）"
if [ "$passed" = 0 ] && [ "$fails" = "$f0" ]; then
  echo "note gt-past: 当てたあとに担当の submit が問いを越えて review に入り、そのあと gate が判定した行が無い。gate がオーナーへ回したあと担当が doing に戻って打ち直し、gate が回ったあとで打ち直す"
elif [ "$fails" = "$f0" ]; then
  ok "gt-past: 担当の submit が越えた問いは全部 gate の問いで、review の行のあとに gate が判定した head の問いは無い（確かめた行 $passed 件）"
fi
# gt-headless: dispatcher が「gate が判定できずに出した問い。gate が今の head（…）で決め直した（記録 <パス>）」と答えて閉じた問い（どの head の
# 問いか読めない問い）は、閉じた行より前に課題が最後に review に入った行より前に出ていた（前の review の行の問い。今の review の行のあとに
# 出た問いは閉じない）。時刻は秒までしか無いので、kanban の履歴の行の順で見る。閉じた問いが無ければ note
headless=0 f0=$fails
for k in "$ws"/projects/*/kanban; do
  [ -f "$k/log.jsonl" ] || continue
  # 履歴は 1 行ずつ読む（cell_rows。row は読めた行の番号で、問いの出た行・review の行・閉じた行を同じ番号で比べる）
  all=$(cell_rows "$k/log.jsonl")
  while IFS=$'\t' read -r id n row; do
    ans=$(KANBAN_ROOT="${k%/kanban}" kanban show "$id" --json 2>/dev/null | jq -r --argjson n "$n" '.questions[]? | select(.n == $n) | .answer // empty')
    [[ "$ans" == "gate が判定できずに出した問い。"* ]] || continue
    headless=$((headless + 1))
    # 問いの出た行と、閉じた行より前に課題が最後に review に入った行（履歴の行の番号）
    read -r asked review < <(jq -s -r --arg id "$id" --argjson n "$n" --argjson r "$row" 'map(select(.row < $r and .id == $id)) as $mine
      | [([$mine[] | select(.change.question == $n and .change.status == "open") | .row] | last // "無し"),
         ([$mine[] | select((.change | has("question") | not) and .change.status == "review") | .row] | last // "無し")] | @tsv' <<<"$all" | tr '\t' ' ')
    echo "  | $id#$n: 出た行 ${asked:-無し}・その前の最後の review の行 ${review:-無し}・閉じた行 $row"
    if { [ "${asked:-無し}" = 無し ] || [ "${review:-無し}" = 無し ] || ((asked > review)); } && cell_unread_in "$k/log.jsonl"; then
      # 問いの出た行か review の行が読めない行だったかもしれないので、無いとも順が違うとも読まない（道は未確認で終わる）
      echo "note gt-headless: 問い $id#$n の出た行か review の行が見つからないか順が合わないが、履歴に読めない行があるので決めない"
    elif [ "${asked:-無し}" = 無し ]; then
      fail "gt-headless: 判定できずに出した問い $id#$n の出た行が kanban の履歴に無い"
    elif [ "${review:-無し}" = 無し ] || ((asked > review)); then
      fail "gt-headless: 判定できずに出した問い $id#$n は、課題が最後に review に入った行より前に出ていないのに閉じた（出た行 $asked・review の行 ${review:-無し}）"
    fi
  done < <(dsince <<<"$all" | jq -r 'select(.by == "terminal:dispatcher" and .change.status == "received" and .change.question)
    | [.id, (.change.question | tostring), (.row | tostring)] | @tsv')
done
echo "-- gt-headless: 当てたあとに dispatcher が閉じた、gate が判定できずに出した問い $headless 件"
if [ "$headless" = 0 ]; then
  echo "note gt-headless: 当てたあとに dispatcher が、gate が判定できずに出した問いを閉じていない。gate が判定できなかった課題を担当が直して出し直し、gate が回ったあとで打ち直す"
elif [ "$fails" = "$f0" ]; then
  ok "gt-headless: dispatcher が閉じた、gate が判定できずに出した問い $headless 件は、どれも名指す gate の記録の時刻より前に出ていた"
fi
# gt-skip: 当てたあとに PR 無しで review に入った課題（report.json に pr が無い。検証・マージ後のレビュー）のうち、
# 報告の課題（deliverable: report を書いた時点の Chief of Staff が書いた。ADR-0066 決めたこと 7）と、報告の commit が既定の branch に
# 入っているもの（自分の commit が無い）には、dispatcher が gate を回さず fix を送らない。報告の課題は commit を見ずに数える。
# 報告の課題と読むのは、review に入った行より前の deliverable を最後に変えた行が report で、その行の書き手がその行の時点の
# Chief of Staff の端末だったときだけ（印の無い間に正しく fix を受けた行を、あとから書いた印で数えない。照合は ledger.TrustedThen と同じ辿り方）。
# pr が無いときの gate の fix は、gate の記録も通知の記録も書かない。後から残るのは kanban の履歴で、fix を受けた担当は
# 自分の端末で kanban start を打って doing に戻す。そこで review に入った行の次の status の行が、同じ端末の doing でないことを見る。
# andon issue merge の記録（<slug>.merge.json）がその行の分を残していれば（課題が片付くと消える）、decision が fix でないことも見る。
# commit が既定の branch に入っているかは repo の clone（.ghq）で見る。読めなければ数えない
state=${XDG_STATE_HOME:-$HOME/.local/state}/andon/dispatcher
skipped=0 f0=$fails
for k in "$ws"/projects/*/kanban; do
  [ -f "$k/log.jsonl" ] || continue
  slug=${k%/kanban}; slug=${slug##*/}
  cos=$(sed -n 's/^chief_of_staff: *//p' "$k/config.yaml" 2>/dev/null | tr -d "\"'" | sed -n 1p)
  # 履歴は 1 行ずつ読む（cell_rows）。row は読めた行の番号（読めない行の無い履歴では ledger.Log と同じ番号で、merge の記録の row と比べる）
  all=$(cell_rows "$k/log.jsonl")
  rows=$(jq -c 'select(.change.status)' <<<"$all")
  while IFS=$'\t' read -r id row by; do
    rep=$k/issues/$id/library/report.json
    [ -f "$rep" ] && [ -z "$(jq -r '.pr // empty' "$rep" 2>/dev/null)" ] || continue
    show=$(KANBAN_ROOT="${k%/kanban}" kanban show "$id" --json 2>/dev/null) || continue
    repo=$(jq -r '.issue.repo // empty' <<<"$show")
    [ -n "$repo" ] && [ "$(jq -r '.issue.deliverable // "pr"' <<<"$show")" != candidates ] || continue
    commit=$(jq -r '.commit // empty' "$rep")
    form=$(jq -rs --arg id "$id" --argjson r "$row" --arg cur "$cos" '
      def coss: [.[] | select(.config) | .config | select(has("chief_of_staff") or has("coordinator")) | (.coordinator // .chief_of_staff)];
      . as $all
      | ([$all[0:$r - 1] | to_entries[] | select(.value.id == $id and ((.value.change // {}) | has("deliverable")))] | last) as $d
      | if $d == null or $d.value.change.deliverable != "report" then "pr" else
          ($all[0:$d.key] | coss | last) as $then
          | (if $then != null then $then elif ($all | coss | length) > 0 then null else $cur end) as $c
          | if $c != null and $c != "" and $d.value.by == "terminal:" + $c then "report" else "pr" end
        end' <<<"$all" 2>/dev/null)
    if [ "$form" = report ]; then
      what="報告の課題（commit ${commit:0:12} は見ない）"
    else
      git -C "$ws/.ghq/$repo" merge-base --is-ancestor "$commit" refs/remotes/origin/HEAD 2>/dev/null || continue
      what="commit ${commit:0:12}（既定の branch に入っている）"
    fi
    skipped=$((skipped + 1))
    dec=$(jq -r --arg id "$id" --argjson r "$row" '.[$id] | select(. != null and .row == $r) | .decision // "決まっていない"' "$state/$slug.merge.json" 2>/dev/null)
    next=$(jq -r --arg id "$id" --argjson r "$row" 'select(.id == $id and .row > $r) | "\(.change.status) \(.by)"' <<<"$rows" | sed -n 1p)
    echo "  | $id: pr 無し・$what・review にした $by・次の status ${next:-無し（review のまま）}・merge の記録 ${dec:-無し}"
    [ "$dec" != fix ] || fail "gt-skip: PR を出さない課題 $id に gate が fix を返した（merge の記録）"
    [ "$next" != "doing $by" ] || fail "gt-skip: PR を出さない課題 $id を、review のあと担当（$by）が doing に戻した（fix を受けた形。Chief of Staff が戻したなら担当の画面で確かめる）"
  done < <(jq -c 'select(.change.status == "review")' <<<"$rows" | dsince | jq -r '[.id, (.row | tostring), .by] | @tsv')
done
echo "-- gt-skip: 当てたあとに PR 無しで review に入った、報告の課題か自分の commit の無い課題 $skipped 件"
if [ "$skipped" = 0 ]; then
  echo "note gt-skip: 当てたあとに、報告の課題か自分の commit の無い課題が PR 無しで review に入っていない。検証の課題が kanban review で返ったあとで打ち直す"
elif [ "$fails" = "$f0" ]; then
  ok "gt-skip: PR 無しで返った報告の課題か自分の commit の無い課題 $skipped 件は、gate の fix を受けた形（担当が doing に戻す・merge の記録の fix）が無い"
fi
[ "$fails" = 0 ] || exit 1
[ "$nrec" -gt 0 ] || exit 3
