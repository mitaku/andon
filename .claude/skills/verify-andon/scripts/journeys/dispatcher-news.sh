#!/usr/bin/env bash
# dispatcher の通知（features/dispatcher-news.md）。dispatcher の端末と、当てたあとに Chief of Staff へ届けた通知の記録を読む。読むだけ。
set -uo pipefail
. "$(dirname "$0")/../cell.sh"
state=${XDG_STATE_HOME:-$HOME/.local/state}/andon/dispatcher

# dn-live: dispatcher が当てた andon の andon dispatcher run で、最後に当てたあとに起動して動いている（今の状態なので、検証する commit でなく
# 最後に当てた時刻と比べる）。名前を変える前の形 andon dispatcher なら、当てる前のバージョンが起動したまま
d=$(hc get dispatcher --json 2>/dev/null) || d=
dlive= # dn-live を確かめた（ok）か。dn-delivered の note が、落ちた dn-live を確かめたと書かないために控える
echo "-- dn-live: hc get dispatcher --json"
[ -n "$d" ] && jq -c '{state, argv, created_ms, labels: (.labels | {role})}' <<<"$d" | sed 's/^/  | /'
if [ -n "$d" ] && [ "$(jq -r .state <<<"$d")" = live ] && [ "$(jq -r '.argv[0]' <<<"$d")" = "$pkg/bin/andon" ] \
  && [ "$(jq -c '.argv[1:]' <<<"$d")" = '["dispatcher","run"]' ] && [ "$(jq -r '.created_ms // 0' <<<"$d")" -ge "$now_ms" ]; then
  ok "dn-live: dispatcher は $pkg/bin/andon dispatcher run で、当てたあとに起動して live"; dlive=ok
else
  fail "dn-live: dispatcher が無いか、live でないか、andon dispatcher run でないか、当てる前から動いている"
fi

# ここから後の段は dispatcher が書いた記録を dsince で読むので、dispatcher が切り替わった時刻が決まらない回は読まない（cell.sh の need_switched）
need_switched

# dn-delivered: 当てたあとに Chief of Staff へ届けた通知（<slug>.delivered.jsonl）と、記録だけの通知（<slug>.recorded.jsonl）
del=$(dsince "$state"/*.delivered.jsonl) rec=$(dsince "$state"/*.recorded.jsonl)
nd=$(grep -c . <<<"$del" || true) nr=$(grep -c . <<<"$rec" || true)
echo "-- dn-delivered: 当てたあとに届けた通知 $nd 件・記録だけの通知 $nr 件"
jq -c '{at, project, acked, news: [.news[] | "\(.issue // "-") \(.kind)"]}' <<<"$del" 2>/dev/null | tail -10 | sed 's/^/  | /'
jq -c '{at, issue, kind}' <<<"$rec" 2>/dev/null | tail -10 | sed 's/^/  | /'

# dn-idle: 当てたあとに枠の空きを見た控え（<slug>.json の idle）と、通知 idle。撃つかは枠の空き次第なので、通知が無くても壊れではない
echo "-- dn-idle: 控えの idle と、当てたあとの通知 idle"
looked=0
for f in "$state"/*.json; do
  i=$(jq -c --arg t "$d_at" --arg u "$d_until" 'select(.idle.at != null and .idle.at >= $t and ($u == "" or .idle.at < $u)) | {at: .idle.at, free: .idle.free, ready: (.idle.ready // [] | length), told: (.idle.told // [])}' "$f" 2>/dev/null) || continue
  [ -n "$i" ] && { echo "  | ${f##*/}: $i"; looked=$((looked + 1)); }
done
ni=$(jq -c 'select(any(.news[]?; .kind == "idle"))' <<<"$del" 2>/dev/null | grep -c . || true)
jq -c '.at as $at | .news[] | select(.kind == "idle") | {at: $at, detail}' <<<"$del" 2>/dev/null | tail -5 | sed 's/^/  | /'
if [ "$looked" -gt 0 ]; then
  ok "dn-idle: 当てたあとに枠の空きを見た控えが $looked 件。通知 idle を届けた回は $ni 回"
else
  echo "note dn-idle: 当てたあとに枠の空きを見た控えが無い（idle_minutes が 0 か、Chief of Staff の留守か、dispatcher がまだ見ていない）。dn-idle は未確認"
fi
# dn-version: 当てたあとに前のタグからの変更を数えた控え（<slug>.json の version。repo ごとの at・tag・count・told）と、通知 version。
# 通知は線の倍に達したときだけなので、無くても壊れではない。控えの数えた時刻が当てたあとでなければ ok にしない（前のパッケージが数えたもの）
echo "-- dn-version: 控えの version と、当てたあとの通知 version"
counted=0
for f in "$state"/*.json; do
  v=$(jq -c --arg t "$d_at" --arg u "$d_until" '[(.version | if type == "object" then . else {} end) | to_entries[]
    | select((.value.at | type) == "string" and .value.at >= $t and ($u == "" or .value.at < $u))
    | "\(.key) \(.value.tag) から \(.value.count) 本（知らせた段 \(.value.told // 0)）"] | select(length > 0)' "$f" 2>/dev/null) || continue
  [ -n "$v" ] && { echo "  | ${f##*/}: $v"; counted=$((counted + 1)); }
done
nv=$(jq -c 'select(any(.news[]?; .kind == "version"))' <<<"$del" 2>/dev/null | grep -c . || true)
if [ "$counted" -gt 0 ]; then
  ok "dn-version: 当てたあとに前のタグからの変更を数えた控えが $counted 件。通知 version を届けた回は $nv 回"
else
  echo "note dn-version: 当てたあとに数えた控えが無い（kanban の repos にタグを持つ repo が無いか、dispatcher がまだ数えていないか、数えられない理由が dispatcher のログ〈hc read dispatcher の「前のタグからの変更を数えられない」〉にある）。dn-version は未確認"
fi

# dn-cpu: 当てたあとに dispatcher が書いたセルの CPU の使い方の記録（<state>/andon/cpu/<日>.jsonl）。前の行からの差（delta）を持つ行だけを
# 証拠にする。baseline の行は差を出す元が無かった回で、プロセスの分け方を通っていない。当てる前の行は前のパッケージが書いた
cpudir=${XDG_STATE_HOME:-$HOME/.local/state}/andon/cpu
cpulines=$(dsince "$cpudir"/*.jsonl)
cpun=$(grep -c . <<<"$cpulines" || true)
cpudelta=$(jq -c 'select(.baseline != true and (.delta | type) == "object")' <<<"$cpulines" 2>/dev/null | grep -c . || true)
# プロセスの分け方を通った行: 課題ごとの和（issues）・コマンドの頭ごとの和（cmds）・上位のプロセス（top）がどれも空でない
cpuprocs=$(jq -c 'select(.baseline != true and (.delta | type) == "object" and (.issues | type) == "object" and (.issues | length) > 0
  and (.cmds | type) == "object" and (.cmds | length) > 0 and (.top | type) == "array" and (.top | length) > 0)' <<<"$cpulines" 2>/dev/null | grep -c . || true)
echo "-- dn-cpu: 当てたあとの記録 $cpun 行（前の行からの差を持つ行 $cpudelta 行）"
jq -c '{at, secs, baseline, usage_usec: .delta.usage_usec, issues, cmds: (.cmds // {} | to_entries | sort_by(-.value) | .[:3] | from_entries), top: [.top[]? | "\(.cmd) \(.args // [] | join(" ")) \(.issue // "-") \(.usec)"][:3]}' <<<"$cpulines" 2>/dev/null | tail -3 | sed 's/^/  | /'
if [ "$cpuprocs" -gt 0 ]; then
  ok "dn-cpu: 当てたあとにセルの CPU の使い方を記録した行が $cpun 行（前の行からの差とプロセスごとの分を持つ行 $cpuprocs 行）"
elif [ "$cpudelta" -gt 0 ]; then
  echo "note dn-cpu: 当てたあとの差を持つ行に、課題ごと・コマンドの頭ごとの和か上位のプロセスが無い（/proc を読めていない）。dn-cpu は未確認"
elif [ "$cpun" -gt 0 ]; then
  echo "note dn-cpu: 当てたあとの行が baseline だけ（差を出す元が無かった。次の記録を待つ）。dn-cpu は未確認"
else
  echo "note dn-cpu: 当てたあとの記録が無い（dispatcher がまだ 5 分たった巡を回していないか、記録できない理由が dispatcher のログ〈hc read dispatcher の「セルの CPU の使い方を記録できない」〉にある）。dn-cpu は未確認"
fi

# 空きで撃てるルーチン: 名前・idle_hours（空きで撃つのはトリアージ・振り返りと、これが 1 以上の整数のルーチン。Andon はほかの値を欄が無いものとして扱う）・
# paused・片付いていない課題・検証する間に足した課題。paused のルーチンと、課題が片付かずに残っているルーチンは空きでも撃たないので、
# 撃てるものが無ければ撃つところは見られない。履歴の fired は dispatcher の空きと schedule の別を持たない
echo "-- dn-idle: 空きで撃てるルーチン（名前・idle_hours・paused・片付いていない課題は今の状態。足した課題だけ検証する間）"
# yval <欄> <ファイル>: 頭の欄の値（YAML と同じく、前に空白のある # から後を注釈として外す）。欄が無ければ何も出さず 1
yval() { grep -q "^$1:" "$2" || return 1; sed -n "s/^$1:[[:space:]]*//p" "$2" | sed -n 1p | sed -E 's/(^|[[:space:]]+)#.*$//; s/[[:space:]]+$//'; }
can=0 hrs=0
for k in "$ws"/projects/*/kanban; do
  # 片付いていない課題（status が done でない）を「id、routine、トリアージの課題なら 1」の並びで1度だけ読む（区切りは空の欄を潰さない 0x1f）。
  # dispatcher と同じく kanban list --all --json から読み、文字列でない欄は空と読む（ledger.Issue の Str）。トリアージの課題の見分けは dispatcher の
  # triageOpen と同じ internal/triage の IsTriageIssue（ADR-0071 決めたこと 3）: ルーチン triage が足した課題か、タイトルが「トリアージ」で始まり、
  # repo を持たず、オーナーの課題（who が person か、タイトルの末尾が「（オーナーの判断待ち）」か古い「（人の判断待ち）」）でない課題。
  # 読めなければ（出力が空か配列でないときも）片付いていない課題を決められないので、その kanban のルーチンは open=[?] と出し、撃てるに数えない
  opens=$(KANBAN_ROOT=${k%/kanban} kanban list --all --json 2>/dev/null | jq -rn 'def s($k): (.[$k] | if type == "string" then . else "" end);
    input | if type == "array" then .[] else error("kanban list が配列でない") end | select(s("status") != "done")
    | [s("id"), s("routine"), (if s("routine") == "triage" or (s("repo") == "" and (s("title") | startswith("トリアージ")) and s("who") != "person"
        and ((s("title") | endswith("（オーナーの判断待ち）") or endswith("（人の判断待ち）")) | not)) then "1" else "0" end)] | join("\u001f")' 2>/dev/null) || opens='?'
  for r in "$k"/routines/*.yaml; do
    [ -f "$r" ] || continue
    n=${r##*/}; n=${n%.yaml}
    h=$(yval idle_hours "$r")
    hv=0; [[ "$h" =~ ^[123456789][0123456789]*$ ]] && hv=1
    case $n in triage | retro) hv=1 ;; *) [ -n "$h" ] || continue; [ "$hv" = 0 ] || hrs=$((hrs + 1)) ;; esac
    # dispatcher（routineOn）が撃つのは paused が無いか、真偽値の false のときだけ。true・引用符の文字列・空・null は撃たない
    pz=1; if ! pv=$(yval paused "$r"); then pz=0; else case $pv in false | False | FALSE) pz=0 ;; esac; fi
    # 片付いていない課題: dispatcher は、トリアージにはトリアージの課題の見分け（triageOpen）を、ほかのルーチンには routine の欄（routineOpen）を使う
    open=
    if [ "$opens" = '?' ]; then open='? '; else
      while IFS=$'\x1f' read -r id ro tri; do
        [ -n "$id" ] || continue
        if [ "$ro" = "$n" ] || { [ "$n" = triage ] && [ "$tri" = 1 ]; }; then open+="$id "; fi
      done <<<"$opens"
    fi
    fired=$(dsince "$k/log.jsonl" | jq -r --arg n "$n" 'select(.routine == $n and .fired != null) | "\(.fired)@\(.at)"' 2>/dev/null | tr '\n' ' ')
    s=${k%/kanban}; echo "  | ${s##*/}: $n idle_hours=${h:--}$([ "$hv" = 1 ] || echo '（1 以上の整数でないので撃たない）') paused=$([ "$pz" = 0 ] && echo false || echo true) open=[${open% }] fired=[${fired% }]"
    [ "$hv" = 1 ] && [ "$pz" = 0 ] && [ -z "$open" ] && can=$((can + 1))
  done
done
[ "$hrs" -gt 0 ] || echo "note dn-idle: idle_hours（1 以上の整数）を持つルーチンが kanban に無い。空きで idle_hours のルーチンを撃つところは未確認"
[ "$can" -gt 0 ] || echo "note dn-idle: 空きで撃てるルーチンが無い（どれも paused か、片付いていない課題を持つ）。空きでルーチンを撃つところは未確認"

# 片付いていないオーナーの課題のあいだに、空きでトリアージを撃ったか（ADR-0071 決めたこと 3。見分けは internal/triage の IsTriageIssue）。
# 当てたあとにトリアージを撃った kanban の履歴の fired の行ごとに、タイトルが「トリアージ」で始まり、その時刻より前に作った課題を、
# repo を持つ・撃つ前に片付いた・オーナーの課題でない・片付いていないオーナーの課題、に数えて出す。オーナーの課題は、dispatcher の IsTriageIssue が
# トリアージの課題に数えない課題（routine が triage でなく、who が person か、タイトルの末尾が「（オーナーの判断待ち）」か古い「（人の判断待ち）」）。
# 履歴の fired は空き・schedule・手で打った kanban routine run の別を持たないので、dispatcher の画面（hc read dispatcher）に、空きの段が出す
# 「<slug>: 枠が N つ空いたままなので、triage のルーチンを撃った（…）: triage: added <id>」の行がある回だけを空きで撃ったと数える（idle.go の fire）。
# 画面は当てたあとに起動し直した dispatcher のもので、前の commit を検証するときや履歴から消えた回・画面の幅で折り返した回は行が当たらず、数えない。撃たなくても未確認
echo "-- dn-owner-triage: 当てたあとに撃ったトリアージごとの、タイトルが「トリアージ」で始まり撃つ前に作った課題"
otwhen=0 otfire=0
otscr=$(hc read dispatcher --lines 100000 2>/dev/null) || otscr=
# otidle <slug> <id>: 画面に、空きの段がその kanban でその課題を足した行があるか（行の末尾の空白は外す。画面の幅で折り返した行は当たらず、数えない）
otidle() {
  local l
  while IFS= read -r l; do
    l=${l%"${l##*[![:space:]]}"}
    [[ "$l" == *" andon dispatcher: $1: 枠が "*" つ空いたままなので、triage のルーチンを撃った（"*"）: triage: added $2" ]] && return 0
  done <<<"$otscr"
  return 1
}
for k in "$ws"/projects/*/kanban; do
  [ -d "$k" ] || continue
  s=${k%/kanban}; s=${s##*/}
  # 課題の状態の移り（問いの状態の行を除く）を「id 時刻 状態」で1度だけ読む
  # 読めなければ（壊れた行で途中までしか読めないときも）、撃つ前に片付いた課題を片付いていないと読みうるので、その kanban は未確認と出して数えない
  # 履歴は cell_rows で 1 行ずつ読む。壊れた行は控えて道を未確認にし、その後ろの行も読む
  if [ ! -f "$k/log.jsonl" ] || ! moves=$(cell_rows "$k/log.jsonl" | jq -r 'select(.id != null and (.change | type) == "object" and (.change | has("status")) and ((.change | has("question")) | not)) | "\(.id) \(.at) \(.change.status)"' 2>/dev/null); then
    echo "  | $s: kanban の履歴 log.jsonl を読めないので、この kanban の撃った回は数えない（未確認）"
    continue
  fi
  # タイトルが「トリアージ」で始まる課題を、id・作った時刻・repo を持つか・今の状態・オーナーの課題かの並びで1度だけ読む（区切りは空の欄を潰さない 0x1f）。
  # dn-idle と同じく dispatcher と同じ kanban list --all --json から読み、文字列でない欄は空と読む（ledger.Issue の Str）。タイトルは jq の中だけで照らし、
  # 外に出さない（改行を含むタイトルで並びが割れない。全角の空白のあとの # も注釈と読まない）。読めなければ（出力が空か配列でないときも）数えられないので、その kanban は未確認と出して数えない
  if ! cands=$(KANBAN_ROOT=${k%/kanban} kanban list --all --json 2>/dev/null | jq -rn 'def s($k): (.[$k] | if type == "string" then . else "" end);
    input | if type == "array" then .[] else error("kanban list が配列でない") end | select(s("title") | startswith("トリアージ"))
    | [s("id"), s("created"), (if s("repo") == "" then "" else "1" end), s("status"),
      (if s("routine") != "triage" and (s("who") == "person" or (s("title") | endswith("（オーナーの判断待ち）") or endswith("（人の判断待ち）"))) then "1" else "" end)] | join("\u001f")' 2>/dev/null); then
    echo "  | $s: kanban list --all --json を読めないので、この kanban の撃った回は数えない（未確認）"
    continue
  fi
  while IFS= read -r ft; do
    [ -n "$ft" ] || continue
    fat=${ft#* } fid=${ft%% *}
    otwhen=$((otwhen + 1))
    if ! otidle "$s" "$fid"; then
      echo "  | $s $fid@$fat: dispatcher の画面に空きで撃った行が無い（手で打ったか、schedule で撃ったか、画面の履歴に無い）ので、空きで撃ったと数えない"
      continue
    fi
    nrepo=0 ndone=0 nother=0 owners=
    while IFS=$'\x1f' read -r id cr r st own; do
      [ -n "$id" ] && [ -n "$cr" ] && [[ "$cr" < "$fat" ]] || continue
      # 撃った時刻までの最後の状態の移りと、そのあとの移りの数。履歴に移りが無くても今 done なら、撃つ前に片付いたと読む（欠けた履歴を片付いていないと読まない）
      read -r last later <<<"$(awk -v id="$id" -v at="$fat" '$1 == id && $2 <= at { s = $3 } $1 == id && $2 > at { n++ } END { print (s == "" ? "-" : s), n + 0 }' <<<"$moves")"
      if [ -n "$r" ]; then
        nrepo=$((nrepo + 1))
      elif [ "$last" = done ] || { [ "$st" = done ] && [ "$later" = 0 ]; }; then
        ndone=$((ndone + 1))
      elif [ -z "$own" ]; then
        nother=$((nother + 1))
      else
        owners="$owners $id"
      fi
    done <<<"$cands"
    echo "  | $s $fid@$fat: repo を持つ $nrepo 件・撃つ前に片付いた $ndone 件・オーナーの課題でない $nother 件・片付いていないオーナーの課題 [${owners# }]"
    [ -z "$owners" ] || otfire=$((otfire + 1))
  done < <(dsince "$k/log.jsonl" | jq -r 'select(.routine == "triage" and .fired != null) | "\(.fired) \(.at)"' 2>/dev/null)
done
if [ "$otfire" -gt 0 ]; then
  ok "dn-owner-triage: タイトルが「トリアージ」で始まり repo を持たない、片付いていないオーナーの課題があるあいだに、空きでトリアージを $otfire 回撃った"
else
  echo "note dn-owner-triage: 当てたあとに撃ったトリアージ $otwhen 回のうち、片付いていないオーナーの課題があるあいだに空きで撃った回が無い（片付いていないオーナーの課題をトリアージに数えないことは未確認）"
fi

# dn-corrections: 当てたあとに片付いた課題の手直しの記録（library/corrections.json。書き手は dispatcher だけ）。片付く課題が無ければ書かれないので、無くても壊れではない
echo "-- dn-corrections: 当てたあとに dispatcher が書いた手直しの記録"
nc=0 cm=0 co=0 f0=$fails
for f in "$ws"/projects/*/kanban/issues/*/library/corrections.json; do
  [ -f "$f" ] || continue
  cr=$(jq -c --arg t "$d_at" --arg u "$d_until" 'select(.at != null and .at >= $t and ($u == "" or .at < $u))
    | {at, kinds: ([.corrections[]?.kind] | group_by(.) | map({(.[0]): length}) | add // {}), human_commits: ([.corrections[]?.human_commits[]?] | length)}' "$f" 2>/dev/null) || continue
  [ -n "$cr" ] || continue
  i=${f%/library/corrections.json}
  echo "  | ${i##*/}: $cr"
  nc=$((nc + 1))
  # 記録を問いの印（kanban show の decidedBy）と照らす。条件 1: 印が machine の答えは載らない。
  # 条件 2: 印が owner の gate の問い（問いの JSON が選択肢を持つもの）の答えは、文の形に依らず override に載る
  id=${i##*/} k=${f%/issues/*}
  show=$(KANBAN_ROOT="${k%/kanban}" kanban show "$id" --json 2>/dev/null) || { fail "dn-corrections: 課題 $id を kanban show で読めない"; continue; }
  listed=$(jq -r '[.corrections[]? | select(.question != null) | .question] | map(tostring) | join(" ")' "$f")
  while IFS=$'\t' read -r n by; do
    case " $listed " in *" $n "*) on=1 ;; *) on=0 ;; esac
    if [ "$by" = machine ]; then
      cm=$((cm + 1))
      [ "$on" = 0 ] || fail "dn-corrections: $id#$n は印が machine の答えなのに、手直しの記録に載った"
    elif [ "$by" = owner ] && jq -e '.from == "gate" and (.options | length) > 0' "$i/library/questions/$n.json" >/dev/null 2>&1; then
      co=$((co + 1))
      [ "$on" = 1 ] || fail "dn-corrections: $id#$n は印が owner の gate の問いの答えなのに、手直しの記録に載らない"
    fi
  done < <(jq -r '.questions[]? | select((.status == "answered" or .status == "received") and ((.answer // "") | test("\\S")) and (.decidedBy | type) == "string") | [.n, .decidedBy] | @tsv' <<<"$show")
done
echo "  | 印と照らした答え: machine $cm 件・owner の gate の問い $co 件"
if [ "$nc" = 0 ]; then
  echo "note dn-corrections: 当てたあとに書いた手直しの記録が無い（当てたあとに片付いた課題がまだ無い）。dn-corrections は未確認"
elif [ "$fails" = "$f0" ]; then
  ok "dn-corrections: 当てたあとに手直しの記録を $nc 件書き、印が machine の答え $cm 件を載せず、印が owner の gate の問いの答え $co 件を載せた"
fi

# dn-signal: 当てたあとの通知 signal に release（失敗が始まった commit。記録にあるときだけ載る）が載ったか。言えるのは通知の detail だけ。
# 届けた記録（delivered.jsonl）は課題と kind だけで detail を持たないので数だけを読み、release は記録だけの通知（recorded.jsonl。dsince で
# 検証する間に絞ってある）の detail で読む。信号の記録（signals.json）は今の状態で、通知の中身でも検証する間の状態でもないので証拠にしない。title は外の人の文なので出さない
echo "-- dn-signal: 当てたあとの通知 signal と、通知に載った release"
nsd=$(jq -c '.news[]? | select(.kind == "signal")' <<<"$del" 2>/dev/null | grep -c . || true)
srec=$(jq -c 'select(.kind == "signal") | {at, key: .detail.key, url: .detail.url, release: .detail.release}' <<<"$rec" 2>/dev/null)
nsr=$(grep -c . <<<"$srec" || true)
echo "  | 届けた通知 signal $nsd 件・記録だけの通知 signal $nsr 件"
jq -c '.release //= "-"' <<<"$srec" 2>/dev/null | tail -5 | sed 's/^/  | /'
bad=$(jq -c 'select(.release != null and (.release | test("^[0-9a-f]{40}$") | not))' <<<"$srec" 2>/dev/null | grep -c . || true)
wr=$(jq -c 'select(.release != null)' <<<"$srec" 2>/dev/null | grep -c . || true)
if [ "$bad" != 0 ]; then
  fail "dn-signal: 通知 signal の release が 40 桁の commit でないものが $bad 件"
elif [ "$wr" != 0 ]; then
  ok "dn-signal: 記録だけの通知 signal $wr 件の detail に、release（40 桁の commit）が載った"
elif [ $((nsd + nsr)) = 0 ]; then
  echo "note dn-signal: 当てたあとの通知 signal が無い（信号の出所が無いか、新しい信号がまだ無い）。dn-signal は未確認"
else
  echo "note dn-signal: 当てたあとの通知 signal は $((nsd + nsr)) 件あるが、detail を読める通知に release が無い（届けた記録は detail を持たず、記録だけの通知は release を載せていない）。release が載ったかは未確認"
fi
# 記録だけの通知は Chief of Staff に届けていないので、届けた証拠にしない
# ほかの細かい機能が落ちた回も、dn-delivered の ok か note を出してから 1 で終える（未確認の行に理由が添うように）
if [ "$nd" = 0 ]; then
  if [ "$dlive" = ok ]; then dchecked="dn-live は確かめたが、dn-delivered は未確認"
  else dchecked="dn-live は上の FAIL のとおり落ちていて、dn-delivered は未確認"; fi
  echo "note dn-delivered: 当てたあとに Chief of Staff へ届けた通知がまだ無い（記録だけの通知 $nr 件）。$dchecked"
else
  ok "dn-delivered: 当てたあとに Chief of Staff へ通知を $nd 回届けた"
fi
[ "$fails" = 0 ] || exit 1
[ "$nd" != 0 ] || exit 3
