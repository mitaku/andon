# cell.sh: セルの本物の記録を読むだけの journeys/*.sh が source する。何も書かない・何も起動しない。
#   当てた記録（<パッケージ>/applied.json）から、検証する commit を当てた時刻と、次に当てた時刻を読む。この間だけを読む。
#   検証する commit は VERIFY_COMMIT（drive.sh の2つ目の引数。drive.sh は省けず、先頭の 7 文字以上を必ず渡す）。無い（道を直に呼ぶ検査だけ）なら今当たっている commit。今当たっていれば次に当てた時刻は無く、今まで。
#   前に当てた commit は記録の previous（新しい順）から探す。同じ commit を続けて当てたら、最初に当てた時刻から。
#   記録が無い・previous に無い（前のバージョンの記録）なら、間が決まらないので 3（未確認）で終わる。
# パッケージの置き場は /opt/andon（VERIFY_PACKAGE は、当てる前に別の置き場のパッケージで回すときだけ使う。features/digest.md の「当てる前にブランチの tray で回す」）。
# 読んだあとに使えるもの: common.sh の分と $pkg（パッケージの置き場）・$ws（セルの repo）・$a_commit（検証する commit）・$a_at（それを当てた時刻。UTC の ISO 8601）・
#   $now_ms（最後に当てた時刻のミリ秒。今の状態を読む行が比べる）・$a_until（次に当てた時刻。今当たっていれば空）・since <jsonl…>（.at が当てた時刻から次に当てた時刻までの行だけを出す。引数が無ければ標準入力）・
#   $d_at・$d_until・dsince <jsonl…>（同じことを dispatcher が切り替わった時刻 switched_at で。dispatcher が書く記録〈gate・通知・枠の空き〉はこちらで読む。
#   当ててから前の dispatcher が見回りを終えるまでの間、その記録は前のパッケージのコードが書くため）・
#   $d_nosw（検証する commit を当てた回の記録に switched_at が無いとき、その理由の1行。$d_at は当てた時刻に戻すが、当ててから前の dispatcher が
#   見回りを終えるまでに前のパッケージが書いた記録も間に入る。その記録を読み分ける段〈otel.sh の ot-breakdown・ot-breakdown-codex〉は端が決まらないと扱う）
# since と dsince は記録を1行ずつ読む。JSON の object として読めない行（途中で切れた行・壊れた行・object でない値）は飛ばしてその後ろも読み、
#   読めない行があったファイルを控える。控えがある回は、そのあとの ok を「読めない行のある記録を読んだ」の note に替え、道の終了コード 0 を 3（未確認）にする。
#   読めない行は時刻で絞れず、間の出来事を数え落としているかもしれないため。空の行は読めない行に数えない。NUL を含むファイル（落ちたあとに NUL で埋まった区間）は、
#   NUL を除いて読んだうえで読めない行のあるものと控える。無いファイル（当たらない glob）は今までどおり黙って飛ばすが、先の無い symlink は読めないと控える
. "$(dirname "${BASH_SOURCE[0]}")/common.sh"
ws=${ANDON_WORKSPACE:-/workspace}
pkg=${VERIFY_PACKAGE:-/opt/andon}
applied=$pkg/applied.json
[ -f "$applied" ] || { echo "note 当てた記録 $applied が無い（イメージのバージョンのまま）。当てたあとの出来事が決まらないので確かめない"; exit 3; }
# 今と前に当てたもの（新しい順）から、検証する commit（無ければ今のもの）で始まる一番新しい回 i と、同じ commit を続けて当てた一番古い回 j。
# 当たっていた間は j を当てた時刻から、i の1つ新しい回（次に当てたもの）を当てた時刻まで
# dispatcher が書く記録は、当てた時刻でなく dispatcher が切り替わった時刻（switched_at。無ければ当てた時刻）で区切る。
# 下の端の回 j に switched_at が無い（空の文字列も）ときは、6つ目に「-」を出して $d_nosw に理由を書く。上の端は次に当てた時刻に戻しても、
# 検証する commit の dispatcher の記録を落とすだけで、別のパッケージの記録を読まないので印を付けない
hit=$(jq -r --arg w "${VERIFY_COMMIT:-}" '([{commit, applied_at, switched_at}] + (.previous // [])) as $all
  | def has_sw(k): ($all[k].switched_at | type) == "string" and $all[k].switched_at != "";
  def sw(k): if has_sw(k) then $all[k].switched_at else $all[k].applied_at end;
  first(range(0; $all | length) | select($all[.].commit | startswith($w))) as $i
  | last(range($i; $all | length) | select(all(range($i; . + 1); $all[.].commit == $all[$i].commit))) as $j
  | [$all[$i].commit, $all[$j].applied_at, sw($j), (if $i == 0 then "-" else $all[$i - 1].applied_at end), (if $i == 0 then "-" else sw($i - 1) end),
    (if has_sw($j) then "+" else "-" end)] | map(tostring) | join("\u001f")' "$applied" 2>/dev/null)
[ -n "$hit" ] || { echo "note 当てた記録 $applied に ${VERIFY_COMMIT:-今の commit} を当てた記録が無い（前のバージョンの記録か、古くて残っていないか、読めない）。当たっていた間が決まらないので確かめない"; exit 3; }
# 欄は US（0x1f）で区切る。空白で区切ると、時刻に空白が入ったときに後ろの欄がずれる（壊れた時刻は otel.sh の zbad が読めないと出す）
IFS=$'\x1f' read -r a_commit a_at d_at a_until d_until d_has <<<"$hit"
[ "$a_until" != - ] || a_until=
[ "$d_until" != - ] || d_until=
d_nosw=
[ "$d_has" = + ] || d_nosw="当てた記録 $applied の $a_commit を当てた回に dispatcher が切り替わった時刻 switched_at が無い（前のパッケージの道具で当てたか、boot が終わらなかった）。当てた時刻 $a_at から前の dispatcher が見回りを終えるまでの記録を、前のパッケージが書いたか見分けられない"
# 今の状態（dispatcher の端末・boot の生成物）を読む行は、最後に当てた時刻と比べる
now_ms=$(($(date -u -d "$(jq -r .applied_at "$applied")" +%s) * 1000))
echo "検証する commit $a_commit・当てた時刻 $a_at・次に当てた時刻 ${a_until:-無し（今も当たっている）}"
echo "dispatcher の記録を読む間: $d_at から ${d_until:-今}まで（dispatcher が切り替わった時刻。記録に無ければ当てた時刻）"
[ -z "$d_nosw" ] || echo "note $d_nosw"
# 読めない行の控え。since・dsince はコマンド置換や <( ) の中で走るので、変数でなくファイルに書く
cell_unread=$tmp/cell-unread.txt
: >"$cell_unread"
# window <下の端（「-」なら時刻で絞らない）> <上の端（空なら無し）> [<jsonl>…]: 1行ずつ読み、.at が間に入る object の行を出す。引数が無ければ標準入力。
# 読めない行の数を控えに書いてから出す（読み手が終わりを読んだときには控えが書き終わっている）。
# kanban の履歴（名前が log.jsonl のファイル）は、kanban の行の形（ledger.Row）で読めない object の行も読めない行に数える。
# 欄 at・by・id・routine・fired が文字列でも null でもない行と、change・config が object でも null でもない行で、kanban の CLI は書かない。
# 数えずに出すと、後ろの jq（select(.change.status) など）がその行で止まり、その行から後ろを黙って落とす
window() {
  local t=$1 u=$2 f name buf out bad nul ledger; shift 2
  [ $# -gt 0 ] || set -- -
  buf=$tmp/cell-window.$BASHPID
  for f in "$@"; do
    if [ "$f" = - ]; then name=標準入力; cat >"$buf"
    else
      name=$f
      [ -e "$f" ] || [ -L "$f" ] || continue
      cat -- "$f" >"$buf" 2>/dev/null || { cell_mark "$name: 読めない（cat が失敗）"; continue; }
    fi
    # コマンド置換は NUL を黙って捨てるので、先に数える
    nul=$(tr -cd '\000' <"$buf" | wc -c)
    [ "$nul" = 0 ] || cell_mark "$name: NUL を $nul バイト含む"
    ledger=false
    [[ "$name" != */log.jsonl && "$name" != log.jsonl ]] || ledger=true
    out=$(tr -d '\000' <"$buf" | jq -cR --arg t "$t" --arg u "$u" --argjson ledger "$ledger" 'if test("^[ \t\r]*$") then empty
      else (try fromjson catch null) as $v
      | if ($v | type) != "object" then "unread"
        elif $ledger and any($v | to_entries[]; (.value | type) as $y
          | (.key | IN("at", "by", "id", "routine", "fired")) and $y != "string" and $y != "null"
            or (.key | IN("change", "config")) and $y != "object" and $y != "null") then "unread"
        else $v | select($t == "-" or (.at >= $t and ($u == "" or .at < $u))) end end') \
      || { cell_mark "$name: 読めない（jq が失敗）"; continue; }
    bad=$(grep -c '^"' <<<"$out")
    [ "$bad" = 0 ] || cell_mark "$name: 読めない行 $bad 行"
    grep '^{' <<<"$out"
  done
  rm -f "$buf"
  return 0
}
cell_mark() { echo "$1" >>"$cell_unread"; }
# cell_unread_in <ファイル>: そのファイルに読めない行（か読めないこと）を控えたか。履歴で行を探す段は、探す行が見つからないか順が合わないとき、
#   このファイルに読めない行があれば、探す行そのものが読めない行だったかもしれないので、FAIL にせず note にする
cell_unread_in() { grep -qF -- "$1: " "$cell_unread"; }
# cell_list: 控えを「・」で区切って 1 行にする（paste -d は区切りを 1 バイトずつ回すので、多バイトの字を区切りに使えない）
cell_list() { sort -u "$cell_unread" | sed ':a;N;$!ba;s/\n/・/g'; }
since() { window "$a_at" "$a_until" "$@"; }
dsince() { window "$d_at" "$d_until" "$@"; }
# cell_rows <log.jsonl>: kanban の履歴を since と同じに 1 行ずつ読み、時刻で絞らずに、JSON の object の行に番号 row を足して出す。
#   row は読めた行だけを 1 から数える（読めない行を飛ばして数える。読めない行の無い履歴では ledger.Log の番号と同じ。読めない行のある
#   履歴では、JSON の null だけの行のように kanban と数え方が違いうるが、その回は道が未確認で終わる）。読めない行は since と同じに控え、
#   そのあとの ok を note に替えて道を未確認で終える。jq -n '[inputs]' や jq -s で履歴を丸ごと読むと、壊れた行が 1 行あるだけで
#   その kanban の記録がまるごと空になり、jq に 1 行ずつ読ませると壊れた行から後ろを黙って落とすので、セルの履歴はこれで読む
cell_rows() { window - "" "$1" | jq -c -n '[inputs] | to_entries[] | .value + {row: (.key + 1)}'; }
# zform・zreal <時刻>: 記録の時刻は字の順で比べるので、字の順が時刻の順になる秒までの UTC の Z の形（2026-01-01T00:00:00Z）だけを読む。
#   zreal は、その形の時刻を date が読み、同じ字に戻すか（形だけ合う実在しない日時〈99:99:99・12 月 32 日・24:00:00〉でない）を見る
zform='^[0123456789]{4}-[0123456789]{2}-[0123456789]{2}T[0123456789]{2}:[0123456789]{2}:[0123456789]{2}Z$'
zreal() { [[ "$1" =~ $zform ]] && [ "$(date -u -d "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null)" = "$1" ]; }
# need_switched: dsince で読む道の頭で打つ。検証する commit を当てた回の記録に switched_at が無い（$d_nosw）なら、dsince の下の端は
#   当てた時刻に戻り、当ててから前の dispatcher が見回りを終えるまでに前のパッケージが書いた記録も間に入る。その記録で ok も FAIL も
#   出さないよう、理由の note を出して道を終える。それまでに FAIL があれば 1、無ければ 3（未確認）
need_switched() {
  [ -n "$d_nosw" ] || return 0
  echo "note dispatcher が切り替わった時刻が決まらないので、dispatcher が書いた記録を読まない。ここから後の段は未確認で終わる（$d_nosw）"
  [ "$fails" = 0 ] || exit 1
  exit 3
}
# 読めない行を読んだあとの ok は note に替える（drive.sh は名指した細かい機能の ok で終了コードを決めるので、終了コードだけでは未確認に倒れない）
ok() {
  if [ -s "$cell_unread" ]; then echo "note $*。ただし読めない行のある記録を読んだので ok にしない（$(cell_list)）"
  else echo "ok   $*"; fi
}
# 道の終わりに、読めない行があれば並べ、終了コード 0 を 3 にする（FAIL の 1 はそのまま）
cell_exit() {
  local rc=$?
  [ -s "$cell_unread" ] || return "$rc"
  echo "note 読めない行のある記録を読んだ（$(cell_list)）。その行は時刻で絞れず、間の出来事を数え落としているかもしれないので、道は未確認で終わる"
  [ "$rc" != 0 ] || exit 3
  exit "$rc"
}
trap cell_exit EXIT
