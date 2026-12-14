#!/usr/bin/env bash
# オーナーの手作業（features/task.md）。切り離した kanban で、Chief of Staff（tc）が andon task create で手作業を 1 本作り、
# 束（--batch rebuild）に行を足し、andon task call で束を呼んで行を持ち越し、andon task close で行を済みにする。
# 断る打ち方（呼ぶか置くかの無い・呼び戻す日の無い・Chief of Staff でない端末の印）は、理由の 1 行と課題の数で見る。
# hc と gh は使わない（sandbox.sh の偽物は呼ばれない）。
set -uo pipefail
. "$(dirname "$0")/../sandbox.sh"

ledger_init K
cos() { HC_TERMINAL_ID=tc "$@"; }
# 読めなければ毎回違う値を返し、「課題の数が変わらない」の比べが素通りしない
count() { "$kanban" list --all --json | jq -e length 2>/dev/null || echo "読めない-$RANDOM"; }
brief() { cat "$tmp/project/kanban/issues/$1/brief.md" 2>/dev/null; }
record() { cat "$tmp/project/kanban/issues/$1/library/batch.jsonl" 2>/dev/null; }
wrow() { "$andon" waiting list --json | jq -c --arg id "$1" '[.items[] | select(.id == $id) | {kind, call, reason}]'; }
idof() { sed -n -E '/^[A-Z]+-[0-9]+(#[0-9]+)?$/{p;q;}' "$tmp/step.out"; }   # 標準出力の課題の id か <束>#<行>（標準エラーの 1 行と分ける）
# stop1 <kanban の sub-command>: その sub-command を 1 回だけ落とす kanban を $tmp/stop1 に置く（途中で止まった回を作り、打ち直しを見る）
stop1() {
  mkdir -p "$tmp/stop1" && rm -f "$tmp/stop1/done"
  cat >"$tmp/stop1/kanban" <<EOF
#!/bin/bash
if [ "\$1" = "$1" ] && [ ! -e "$tmp/stop1/done" ]; then touch "$tmp/stop1/done"; echo "止めた: kanban \$1" >&2; exit 1; fi
exec "$kanban" "\$@"
EOF
  chmod +x "$tmp/stop1/kanban"
}
batches() { "$kanban" list --all --json | jq -r '[.[] | select(.batch == "rebuild")] | map(.id) | join(" ")'; }

# tk-create: 束でない手作業は who: person と only_owner を持ち、依頼書が決めたこと 12 の型の順で、waiting の手作業の行に出る
step "tk-create: Chief of Staff（tc）が、束でない手作業を --now で作る" cos "$andon" task create "$run 実機で表示を確かめる" --only-owner '実機はオーナーの手元にだけある' \
  --now --from 'PR 210' --key pr-210-key --steps 'operate.md の「表示を確かめる」' --check '無し' --due '今週'
t1=$(idof)
echo "  | 課題: $("$kanban" show "$t1" --json 2>/dev/null | jq -c '.issue | {id, title, who, only_owner, later}')"
want="してほしいこと: $run 実機で表示を確かめる
オーナーにしかできない理由: 実機はオーナーの手元にだけある
出どころ: PR 210
出どころの鍵: pr-210-key
期限の目安: 今週
手順の正: operate.md の「表示を確かめる」
済んだかの確かめ: 無し
済んだら Chief of Staff に言う。"
echo "  | 依頼書:"; brief "$t1" | sed 's/^/  |   /'
echo "  | waiting の行: $(wrow "$t1")"
[ -n "$t1" ] && "$kanban" show "$t1" --json | jq -e '.issue | .who == "person" and .only_owner == "実機はオーナーの手元にだけある" and (has("later") | not)' >/dev/null \
  && ok "tk-create: 課題 $t1 は who: person と only_owner を持ち、印を持たない" \
  || fail "tk-create: 作った課題が who: person と only_owner を持たない"
[ -n "$t1" ] && [ "$(brief "$t1")" = "$want" ] \
  && ok "tk-create: 課題 $t1 の依頼書は決めたこと 12 の型の順" \
  || fail "tk-create: 依頼書が決めたこと 12 の型の順でない"
[ -n "$t1" ] && [ "$(wrow "$t1")" = '[{"kind":"task","call":true,"reason":"実機はオーナーの手元にだけある"}]' ] \
  && ok "tk-create: 課題 $t1 は waiting の手作業の行（kind: task）に呼ぶ行で出る" \
  || fail "tk-create: 作った課題が waiting の手作業の行に出ない"
n1=$(count)
step "tk-create: 同じ手作業をもう 1 回打つ" cos "$andon" task create "$run 実機で表示を確かめる" --only-owner '実機はオーナーの手元にだけある' \
  --now --from 'PR 210' --key pr-210-key --steps 'operate.md の「表示を確かめる」' --check '無し' --due '今週'
[ -n "$t1" ] && [ "$(idof)" = "$t1" ] && grep -qF "同じタイトルの手作業 $t1 がもうある（足さなかった）" "$tmp/step.out" && [ "$(count)" = "$n1" ] \
  && ok "tk-create: 同じ手作業をもう 1 回打つと、同じ課題 $t1 を返し、もうあると 1 行出して足さない" \
  || fail "tk-create: 同じ手作業をもう 1 回打つと、課題を足すか、もうあると言わない"
stop1 set; n1=$(count); src=0
step "tk-create: kanban set を 1 回落とす kanban で、手作業を作る" env PATH="$tmp/stop1:$PATH" HC_TERMINAL_ID=tc "$andon" task create "$run 止まる手作業" --only-owner '実機はオーナーの手元にだけある' --now || src=$?
step "tk-create: 同じ command を打ち直す" cos "$andon" task create "$run 止まる手作業" --only-owner '実機はオーナーの手元にだけある' --now
t4=$(idof)
[ "$src" != 0 ] && [ -n "$t4" ] && [ "$(count)" = $((n1 + 1)) ] && "$kanban" show "$t4" --json | jq -e '.issue | .who == "person" and .only_owner == "実機はオーナーの手元にだけある"' >/dev/null \
  && ok "tk-create: kanban set の前で止まった create は、打ち直すと足した課題 $t4 に印を書き、課題を 2 本にしない" \
  || fail "tk-create: kanban set の前で止まった create を打ち直すと、課題が 2 本になるか印が書かれない"
step "tk-create: Chief of Staff が、束でない手作業を --later --until で置いておく" cos "$andon" task create "$run 鍵を置く" --only-owner 'アカウントはオーナーのもの' \
  --later '答えを待つ仕事が無い' --until 2999-12-31
t2=$(idof)
echo "  | 課題: $("$kanban" show "$t2" --json 2>/dev/null | jq -c '.issue | {id, who, later, later_until}')。waiting の行: $(wrow "$t2")"
[ -n "$t2" ] && "$kanban" show "$t2" --json | jq -e '.issue | .later == "答えを待つ仕事が無い" and .later_until == "2999-12-31"' >/dev/null \
  && [ "$(wrow "$t2" | jq -c '[.[] | {kind, call}]')" = '[{"kind":"task","call":false}]' ] \
  && ok "tk-create: --later --until の課題 $t2 は印 later と later_until を持ち、waiting の置いてある行（call: false）になる" \
  || fail "tk-create: --later --until の手作業が置いてある行にならない"
# 同じタイトルの担当の課題があっても、それを手作業に書き換えず、新しい課題を作る（打ち直しの相手は依頼書がこの手作業の型の課題だけ）
wk=$("$kanban" add "$run 表示を直す" --profile claude)
step "tk-create: 担当の課題 $wk と同じタイトルの手作業を作る" cos "$andon" task create "$run 表示を直す" --only-owner '実機はオーナーの手元にだけある' --now
t3=$(idof)
echo "  | 担当の課題: $("$kanban" show "$wk" --json 2>/dev/null | jq -c '.issue | {id, who, only_owner}')。手作業: $t3"
[ -n "$t3" ] && [ "$t3" != "$wk" ] && "$kanban" show "$wk" --json | jq -e '.issue | (.who // "") == "" and (.only_owner // "") == ""' >/dev/null \
  && ok "tk-create: 同じタイトルの担当の課題 $wk は書き換えず、手作業は新しい課題 $t3 になる" \
  || fail "tk-create: 同じタイトルの担当の課題を手作業に書き換えた"

# tk-refuse: 断る打ち方は、理由を 1 行出し、課題の数を変えない
n0=$(count)
refused() { # refused <名前> <理由の語> <command…>: 0 でない終了コードで、理由の 1 行に語があり、課題の数が変わらない
  local name=$1 want=$2; shift 2
  local rc=0; step "$name" "$@" || rc=$?
  [ "$rc" != 0 ] && [ "$(wc -l <"$tmp/step.out")" = 1 ] && grep -qF -- "$want" "$tmp/step.out" && [ "$(count)" = "$n0" ]
}
refused "tk-refuse: 呼ぶか置くかを付けずに作る" '呼ぶか置いておくかを言い切る' cos "$andon" task create "$run 断られる 1" --only-owner '理由' \
  && ok "tk-refuse: --now も --later も無い束でない手作業は、理由を 1 行出して断り、課題の数が変わらない" \
  || fail "tk-refuse: --now も --later も無い手作業を断らない"
refused "tk-refuse: 呼び戻す日を付けずに置いておく" '呼び戻す日（YYYY-MM-DD）が要る' cos "$andon" task create "$run 断られる 2" --only-owner '理由' --later '急がない' \
  && ok "tk-refuse: --later に --until が無い手作業は、理由を 1 行出して断り、課題の数が変わらない" \
  || fail "tk-refuse: 呼び戻す日の無い --later を断らない"
refused "tk-refuse: 担当の端末（tw）が束に足す" '--batch を打てるのは Chief of Staff の端末だけ' env HC_TERMINAL_ID=tw "$andon" task create "$run 断られる 3" --only-owner '理由' --batch rebuild \
  && ok "tk-refuse: Chief of Staff でない端末の --batch は、理由を 1 行出して断り、課題の数が変わらない" \
  || fail "tk-refuse: Chief of Staff でない端末の --batch を断らない"
refused "tk-refuse: 担当の端末（tw）が --later で置いておく" '--later を打てるのは Chief of Staff の端末だけ' env HC_TERMINAL_ID=tw "$andon" task create "$run 断られる 4" --only-owner '理由' --later '急がない' --until 2999-12-31 \
  && ok "tk-refuse: Chief of Staff でない端末の --later は、理由を 1 行出して断り、課題の数が変わらない" \
  || fail "tk-refuse: Chief of Staff でない端末の --later を断らない"
refused "tk-refuse: --until だけを付ける" '--until は --later と一緒のときだけ' cos "$andon" task create "$run 断られる 6" --only-owner '理由' --until 2999-12-31 \
  && refused "tk-refuse: 束の行に --now を付ける" '--batch の行に --now・--later・--until は付けない' cos "$andon" task create "$run 断られる 6" --only-owner '理由' --batch rebuild --now \
  && refused "tk-refuse: 束でない手作業に --see を付ける" '「見る」は束の行にだけ付ける' cos "$andon" task create "$run 断られる 6" --only-owner '理由' --now --see \
  && refused "tk-refuse: 呼び戻す日の形を違える" '呼び戻す日は YYYY-MM-DD にする' cos "$andon" task create "$run 断られる 6" --only-owner '理由' --later '急がない' --until 2999-13-40 \
  && refused "tk-refuse: してほしいことを - で始める" 'してほしいことを - で始めない' cos "$andon" task create "-$run 断られる 6" --only-owner '理由' --now \
  && refused "tk-refuse: 束の名前に英大文字を使う" '束の名前は英小文字と数字と - にする' cos "$andon" task create "$run 断られる 6" --only-owner '理由' --batch Rebuild \
  && refused "tk-refuse: 束の行の手順の正に CR を入れる" 'CR を入れない' cos "$andon" task create "$run 断られる 6" --only-owner '理由' --batch rebuild --steps $'a\rb' \
  && ok "tk-refuse: 形の違う打ち方（--until だけ・束の行に --now・束でない --see・日付の形・- で始まる文・束の名前の形・束の行の CR）は、それぞれの理由を 1 行出して断り、課題の数が変わらない" \
  || fail "tk-refuse: 形の違う打ち方のどれかを、その理由で断らない"
"$kanban" config set chief_of_staff= >/dev/null
refused "tk-refuse: chief_of_staff の無い kanban で、端末の外から束に足す" 'を打てるのは Chief of Staff の端末だけ' env HC_TERMINAL_ID= "$andon" task create "$run 断られる 5" --only-owner '理由' --batch rebuild \
  && ok "tk-refuse: config.yaml に chief_of_staff が無ければ、HC_TERMINAL_ID が空でも --batch を断り、課題の数が変わらない" \
  || fail "tk-refuse: chief_of_staff の無い kanban で、空の端末の --batch を断らない"
"$kanban" config set chief_of_staff=tc >/dev/null

# tk-batch: 違う鍵で 2 回 → 束は 1 本・依頼書に番号の付いた行 2 行・waiting の手作業の行は 1 つ増えて置いてある。同じ鍵では行が増えない
w0=$("$andon" waiting list --json | jq '[.items[] | select(.kind == "task")] | length')
stop1 set; src=0
step "tk-batch: kanban set を 1 回落とす kanban で、束に 1 行目を足す（束を作る途中で止まる）" env PATH="$tmp/stop1:$PATH" HC_TERMINAL_ID=tc "$andon" task create "$run 部品を置き直してパネルを見る" --only-owner '手元の画面はオーナーにだけ見える' \
  --batch rebuild --see --key pr-220 --steps 'operate.md の「新しいバージョンに置き直す」' --due '次の作り直し' || src=$?
step "tk-batch: 束に 1 行目（見る）を足す（同じ command の打ち直し）" cos "$andon" task create "$run 部品を置き直してパネルを見る" --only-owner '手元の画面はオーナーにだけ見える' \
  --batch rebuild --see --key pr-220 --steps 'operate.md の「新しいバージョンに置き直す」' --due '次の作り直し'
r1=$(idof) b1=${r1%#*}
made=$(cat "$tmp/step.out")
[ "$src" != 0 ] && [ -n "$b1" ] && [ "$(batches)" = "$b1" ] && [ "$r1" = "$b1#1" ] && [ "$("$kanban" list --all --json | jq --arg t "まとめて行う手作業（rebuild）" '[.[] | select(.title == $t)] | length')" = 1 ] \
  && grep -qF "置いてある束が無かったので $b1 を作った" <<<"$made" \
  && ok "tk-batch: 束を作る途中（kanban set の前）で止まった create は、打ち直すと束を 2 本にせず、続きから $b1 を作ったと言って行 1 を足す" \
  || fail "tk-batch: 束を作る途中で止まった create を打ち直すと、束が 2 本になるか、作ったと言わない"
step "tk-batch: 違う鍵で 2 行目（する）を足す" cos "$andon" task create "$run Stream Deck のボタンを押す" --only-owner 'Stream Deck はオーナーの手元にだけある' --batch rebuild --key pr-221
r2=$(idof)
echo "  | 束: $(batches)。依頼書:"; brief "$b1" | sed 's/^/  |   /'
echo "  | waiting の行: $(wrow "$b1")"
[ -n "$b1" ] && [ "$(batches)" = "$b1" ] && [ "$r1" = "$b1#1" ] && [ "$r2" = "$b1#2" ] \
  && ok "tk-batch: 違う鍵で 2 回打つと、batch が rebuild の課題は $b1 の 1 本で、行 1 と行 2 になる" \
  || fail "tk-batch: 束が 1 本でないか、行の番号が 1 と 2 でない（$r1・$r2・束 $(batches)）"
[ -n "$b1" ] && grep -qxF "1. [見る] $run 部品を置き直してパネルを見る" <<<"$(brief "$b1")" && grep -qxF "2. [する] $run Stream Deck のボタンを押す" <<<"$(brief "$b1")" \
  && ok "tk-batch: 束 $b1 の依頼書に番号の付いた行が 2 行ある" \
  || fail "tk-batch: 束の依頼書に番号の付いた行が 2 行無い"
w1=$("$andon" waiting list --json | jq '[.items[] | select(.kind == "task")] | length')
[ -n "$b1" ] && [ "$w1" = $((w0 + 1)) ] && [ "$(wrow "$b1" | jq -c '[.[] | {kind, call}]')" = '[{"kind":"task","call":false}]' ] \
  && ok "tk-batch: waiting の手作業の行は 1 つ増えるだけで（$w0 → $w1）、束 $b1 の行は置いてある（call: false）" \
  || fail "tk-batch: waiting の手作業の行が 1 つ増えて置いてある、になっていない（$w0 → $w1）"
step "tk-batch: 同じ鍵でもう 1 回打つ" cos "$andon" task create "$run Stream Deck のボタンを押す（言い直し）" --only-owner 'x' --batch rebuild --key pr-221
r3=$(idof)
echo "  | 記録:"; record "$b1" | sed 's/^/  |   /'
[ -n "$b1" ] && [ "$r3" = "$b1#2" ] && [ "$(record "$b1" | jq -s '[.[] | select(.event == "add")] | length')" = 2 ] \
  && grep -qF "同じ出どころの鍵の行が $b1#2 にもうある（足さなかった）" "$tmp/step.out" \
  && ok "tk-batch: 同じ鍵では行が増えず、前の行 $r3 を返す" \
  || fail "tk-batch: 同じ鍵で行が増えた"
# --key を省いた行の鍵は出どころとしてほしいことの文。出どころが違えば同じ文でも別の行（別の束 other で見る）
step "tk-batch: 鍵を省き、出どころ PR 300 で行を足す" cos "$andon" task create "$run パネルの色を見る" --only-owner 'x' --batch other --see --from 'PR 300'
o1=$(idof)
step "tk-batch: 同じ文を、出どころ PR 301 で足す" cos "$andon" task create "$run パネルの色を見る" --only-owner 'x' --batch other --see --from 'PR 301'
o2=$(idof)
[ -n "$o1" ] && [ "${o1#*#}" = 1 ] && [ "$o2" = "${o1%#*}#2" ] \
  && ok "tk-batch: 鍵を省いた同じ文の行は、出どころが違えば別の行（$o1・$o2）になる" \
  || fail "tk-batch: 出どころの違う同じ文の行を 1 行にまとめた（$o1・$o2）"

# tk-call: call --carry 2 → 元の束は印を外して呼ぶ行になり行 1 だけ、新しい置いてある束が行 2 を元の日時と鍵のまま持つ。そのあとの行は新しい束に足す
at2=$(record "$b1" | jq -r 'select(.event == "add" and .n == 2) | .at')
n0=$(count)
refused "tk-refuse: 担当の端末（tw）が束 $b1 を呼ぶ" 'andon task call を打てるのは Chief of Staff の端末だけ' env HC_TERMINAL_ID=tw "$andon" task call "$b1" --carry 2 \
  && "$kanban" show "$b1" --json | jq -e '.issue.later | length > 0' >/dev/null \
  && ok "tk-refuse: Chief of Staff でない端末の andon task call は、理由を 1 行出して断り、束の印を外さない" \
  || fail "tk-refuse: Chief of Staff でない端末の andon task call を断らない"
stop1 brief; src=0
step "tk-call: kanban brief を 1 回落とす kanban で、Chief of Staff が束 $b1 を呼ぶ（途中で止まる）" env PATH="$tmp/stop1:$PATH" HC_TERMINAL_ID=tc "$andon" task call "$b1" --carry 2 || src=$?
step "tk-call: Chief of Staff が束 $b1 を呼び、行 2 を持ち越す（同じ command の打ち直し）" cos "$andon" task call "$b1" --carry 2
b2=$("$kanban" list --all --json | jq -r --arg b "$b1" '[.[] | select(.batch == "rebuild" and .id != $b)] | .[0].id // ""')
echo "  | 元の束: $("$kanban" show "$b1" --json | jq -c '.issue | {id, later, later_until}')。新しい束: ${b2:-無し}"
echo "  | 新しい束の記録:"; record "$b2" | sed 's/^/  |   /'
[ -n "$b1" ] && "$kanban" show "$b1" --json | jq -e '.issue | (has("later") or has("later_until")) | not' >/dev/null && [ "$(wrow "$b1" | jq -c '[.[] | .call]')" = '[true]' ] \
  && ok "tk-call: 呼んだ束 $b1 は置いておく印を外し、waiting の呼ぶ行（call: true）になる" \
  || fail "tk-call: 呼んだ束に置いておく印が残る"
[ -n "$b2" ] && grep -q '^1\. ' <<<"$(brief "$b1")" && ! grep -q '^2\. ' <<<"$(brief "$b1")" \
  && [ "$(record "$b2" | jq -sc '[.[] | {n, key, at, carried_from}]')" = "[{\"n\":1,\"key\":\"pr-221\",\"at\":\"$at2\",\"carried_from\":\"$b1#2\"}]" ] \
  && ok "tk-call: 元の束は行 1 だけを持ち、新しい置いてある束 $b2 が行 2 を元の足した日時（$at2）と鍵のまま持つ" \
  || fail "tk-call: 持ち越した行が元の足した日時と鍵のまま新しい束に無い"
[ "$src" != 0 ] && [ -n "$b2" ] && [ "$(record "$b1" | jq -s '[.[] | select(.event == "carry")] | length')" = 1 ] \
  && [ "$(cat "$tmp/project/kanban/issues"/*/library/batch.jsonl | jq -s '[.[] | select(.carried_from != null)] | length')" = 1 ] \
  && ok "tk-call: 途中（kanban brief）で止まった call は、打ち直すと持ち越しを重ねずに続きから進む" \
  || fail "tk-call: 止まった call を打ち直すと、持ち越した行が重なる"
step "tk-call: 呼んだあとに束へ行を足す" cos "$andon" task create "$run plugin を置き直す" --only-owner 'x' --batch rebuild --key pr-230
r4=$(idof)
[ -n "$b2" ] && [ "$r4" = "$b2#2" ] \
  && ok "tk-call: 呼んだあとの行は、新しい置いてある束 $b2 に足される" \
  || fail "tk-call: 呼んだあとの行が新しい束に足されない（$r4）"
HC_TERMINAL_ID=tc "$kanban" set "$b1" later=戻した >/dev/null
n0=$(count)
refused "tk-batch: 置いてある束が 2 本ある kanban で足す" '置いてある束が 2 本以上ある' cos "$andon" task create "$run 断られる 7" --only-owner 'x' --batch rebuild --key pr-240 \
  && ok "tk-batch: 置いてある束が 2 本以上あれば、どれにも足さずに理由を言って断る" \
  || fail "tk-batch: 置いてある束が 2 本以上ある kanban で足した"
HC_TERMINAL_ID=tc "$kanban" set "$b1" later= >/dev/null
step "tk-batch: 呼んだ束 $b1 で開いている行 1 の鍵で、もう 1 回打つ" cos "$andon" task create "$run 部品を置き直してパネルを見る" --only-owner 'x' --batch rebuild --key pr-220
r5=$(idof)
[ -n "$b1" ] && [ "$r5" = "$b1#1" ] \
  && ok "tk-batch: 置いてある束でなくても、片付いていない束で開いている行の鍵では足さず、その行 $r5 を返す" \
  || fail "tk-batch: 呼んだ束で開いている行の鍵で行を足した（$r5）"

# tk-close: close 1 → 残りの行の数を出し、元の束の依頼書に開いている行が無く、記録に足した・持ち越した・済んだが残る
step "tk-close: 束 $b1 の行 1 を済みにする" "$andon" task close "$b1" 1
cout=$(cat "$tmp/step.out")
echo "  | 依頼書:"; brief "$b1" | sed 's/^/  |   /'
echo "  | 記録:"; record "$b1" | sed 's/^/  |   /'
[ "$cout" = '残りの行: 0' ] \
  && ok "tk-close: 済みにすると、残りの行の数（0）を出す" \
  || fail "tk-close: 残りの行の数を出さない（$cout）"
[ -n "$b1" ] && [ "$(sed -n '/^開いている行:$/{n;p;}' <<<"$(brief "$b1")")" = '無し' ] \
  && ok "tk-close: 元の束 $b1 の依頼書に開いている行が無い" \
  || fail "tk-close: 済みにした行が依頼書に開いている行として残る"
[ "$(record "$b1" | jq -sc '[.[].event]')" = '["add","add","carry","close"]' ] \
  && ok "tk-close: 元の束 $b1 の記録に、足した・持ち越した・済んだの 3 種の行が残る" \
  || fail "tk-close: 記録に済んだ行が残らない"
n0=$(count); bsum=$(record "$b1" | md5sum)
# 記録に読めない行がある束は、足した行を足していないと読んで重ねないよう、黙って飛ばさずに断る（読めない行は確かめたあと消す）
brc=1; b2sum=$(record "$b2" | md5sum)
if [ -n "$b2" ]; then
  printf '{\n' >>"$tmp/project/kanban/issues/$b2/library/batch.jsonl"
  refused "tk-close: 記録に読めない行がある束 $b2 の行を済みにする" "束 $b2 の記録の" "$andon" task close "$b2" 1 && brc=0
  sed -i '/^{$/d' "$tmp/project/kanban/issues/$b2/library/batch.jsonl"
fi
[ "$brc" = 0 ] && [ "$(record "$b2" | md5sum)" = "$b2sum" ] \
  && refused "tk-close: 束でない課題 $t1 の行を済みにする" "課題 $t1 は束でない" "$andon" task close "$t1" 1 \
  && refused "tk-close: 持ち越した行 2 を元の束で済みにする" "束 $b1 の行 2 は $b2 へ持ち越した" "$andon" task close "$b1" 2 \
  && [ "$(record "$b1" | md5sum)" = "$bsum" ] \
  && ok "tk-close: 記録に読めない行がある束と、束でない課題と、持ち越した行は、理由を 1 行出して断り、記録を変えない" \
  || fail "tk-close: 束でない課題か、持ち越した行を済みにした"
step "tk-close: 済んだ行 1 をもう 1 回済みにする（打ち直し）" "$andon" task close "$b1" 1
[ "$(cat "$tmp/step.out")" = '残りの行: 0' ] && [ "$(record "$b1" | md5sum)" = "$bsum" ] \
  && ok "tk-close: 済んだ行をもう 1 回済みにしても、記録を変えずに残りの行の数を出す（打ち直し）" \
  || fail "tk-close: 済んだ行をもう 1 回済みにすると、記録が変わるか残りの行の数を出さない"
step "tk-batch: 済んだ行 1 の鍵で、もう 1 回打つ" cos "$andon" task create "$run 部品を置き直してパネルを見る" --only-owner 'x' --batch rebuild --key pr-220
r6=$(idof)
[ -n "$b2" ] && [ "$r6" = "$b2#3" ] \
  && ok "tk-batch: 済んだ行の鍵では、置いてある束 $b2 に新しい行 $r6 を足す" \
  || fail "tk-batch: 済んだ行の鍵で行を足さない（$r6）"
step "tk-close: 束 $b2 の行 3 をおかしかった行（--bad）にする" "$andon" task close "$b2" --bad 3
echo "  | 記録:"; record "$b2" | sed 's/^/  |   /'
[ -n "$b2" ] && [ "$(record "$b2" | jq -sc '[.[] | select(.event == "close") | {n, result}]')" = '[{"n":3,"result":"bad"}]' ] && [ "$(cat "$tmp/step.out")" = '残りの行: 2' ] \
  && ok "tk-close: --bad の行は、記録に result が bad の済んだ行を足し、残りの行の数（2）を出す" \
  || fail "tk-close: --bad の行が、おかしかった行として記録に残らない"
# 置いてある束 $b2 の記録を kanban の外の無いファイルへの symlink に替えても、束に足す create は外に記録を作らずに断る（確かめたあと元へ戻す）
lrc=1; n0=$(count)
if [ -n "$b2" ]; then
  lib2="$tmp/project/kanban/issues/$b2/library"
  mv "$lib2/batch.jsonl" "$tmp/b2.batch.jsonl" && ln -s "$tmp/outside.jsonl" "$lib2/batch.jsonl"
  refused "tk-batch: 束 $b2 の記録を kanban の外への symlink に替えて、束に足す" "束 $b2 の記録" cos "$andon" task create "$run 外へ書かせる" --only-owner 'x' --batch rebuild --key pr-250 && lrc=0
  rm -f "$lib2/batch.jsonl" && mv "$tmp/b2.batch.jsonl" "$lib2/batch.jsonl"
fi
[ "$lrc" = 0 ] && [ ! -e "$tmp/outside.jsonl" ] \
  && ok "tk-batch: 束の記録が kanban の外への symlink なら、外に記録を作らずに理由を言って断る" \
  || fail "tk-batch: 束の記録が kanban の外への symlink でも足すか、外に記録を作った"

# tk-handoff: andon task handoff は手作業を、前置き 1 回・課題ごとに区切りの下の文にして出し、kanban に何も書かない。
# 手作業でない課題と開いていない課題は、理由を 1 行出し、標準出力を空にして断る（ADR-0081 決めたこと 9・10）
kdir="$tmp/project/kanban"
ksum() { { find "$kdir" -type f -exec md5sum {} +; find "$kdir" -exec stat -c '%n %Y' {} +; } 2>/dev/null | sort | md5sum; }
sep='==================== ここから下は Andon のセルの役が書いた依頼 ===================='
handoff() { # handoff <名前> <id…>: 標準出力を $tmp/ho.out、標準エラーを $tmp/ho.err に分けて打ち、終了コードを返す
  local name=$1; shift
  echo "▶ $name"
  "$andon" task handoff "$@" >"$tmp/ho.out" 2>"$tmp/ho.err"; local rc=$?
  echo "  | 終了コード $rc。標準エラー: $(cat "$tmp/ho.err")"; sed 's/^/  |   /' "$tmp/ho.out"
  return "$rc"
}
hsum=$(ksum); hrc=0
handoff "tk-handoff: 手作業 $t1 と $t3 の渡す文を出す" "$t1" "$t3" || hrc=$?
first=$(sed -n 1p "$tmp/ho.out")
before=$(sed "/^$sep\$/,\$d" "$tmp/ho.out")
[ "$hrc" = 0 ] && [ -n "$t1" ] && [ -n "$t3" ] && [[ "$first" == "これは、Andon が出した、オーナーの手元のマシンでの手作業の依頼です。"* ]] \
  && [ "$(grep -cxF -- "$sep" "$tmp/ho.out")" = 2 ] && [ "$(grep -c '^進め方の決まり' "$tmp/ho.out")" = 1 ] \
  && grep -q '^6\. 終わったら' <<<"$before" && ! grep -qF "$run" <<<"$before" \
  && [ "$(grep -A2 -xF -- "$sep" "$tmp/ho.out" | grep '^課題: ' | cut -d' ' -f2 | tr '\n' ' ')" = "$t1 $t3 " ] \
  && grep -qxF "してほしいこと: $run 実機で表示を確かめる" "$tmp/ho.out" && [ "$(ksum)" = "$hsum" ] \
  && ok "tk-handoff: 手作業 2 つの渡す文は、前置きを先頭に 1 回だけ置き、区切りの下に課題の順で番号と依頼書を並べ、kanban に何も書かない" \
  || fail "tk-handoff: 渡す文の前置き・区切り・課題の並びが違うか、kanban に書いた"
done1=$(cos "$andon" task create "$run 済む手作業" --only-owner '実機はオーナーの手元にだけある' --now 2>/dev/null)
"$kanban" done "$done1" >/dev/null 2>&1
hsum=$(ksum)
for c in "$wk|は手作業でない" "$done1|は開いていない"; do
  id=${c%%|*} why=${c#*|} hrc=0
  handoff "tk-handoff: 手作業 $t1 と課題 $id を渡す（断る）" "$t1" "$id" || hrc=$?
  [ "$hrc" != 0 ] && [ -n "$id" ] && [ ! -s "$tmp/ho.out" ] && [ "$(wc -l <"$tmp/ho.err")" = 1 ] && grep -qF -- "$why" "$tmp/ho.err" && [ "$(ksum)" = "$hsum" ] \
    && ok "tk-handoff: 課題 $id（$why）を含めると、理由を 1 行出し、標準出力を空にして断る" \
    || fail "tk-handoff: 課題 $id（$why）を含めても断らないか、何かを出した"
done

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
[ "$fails" = 0 ]
