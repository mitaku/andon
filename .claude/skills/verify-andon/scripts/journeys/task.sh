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

# tk-batch: 違う鍵で 2 回 → 束は 1 本・依頼書に番号の付いた行 2 行・waiting の手作業の行は 1 つ増えて置いてある。同じ鍵では行が増えない
w0=$("$andon" waiting list --json | jq '[.items[] | select(.kind == "task")] | length')
step "tk-batch: 束に 1 行目（見る）を足す" cos "$andon" task create "$run 部品を置き直してパネルを見る" --only-owner '手元の画面はオーナーにだけ見える' \
  --batch rebuild --see --key pr-220 --steps 'operate.md の「新しいバージョンに置き直す」' --due '次の作り直し'
r1=$(idof) b1=${r1%#*}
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
  && ok "tk-batch: 同じ鍵では行が増えず、前の行 $r3 を返す" \
  || fail "tk-batch: 同じ鍵で行が増えた"

# tk-call: call --carry 2 → 元の束は印を外して呼ぶ行になり行 1 だけ、新しい置いてある束が行 2 を元の日時と鍵のまま持つ。そのあとの行は新しい束に足す
at2=$(record "$b1" | jq -r 'select(.event == "add" and .n == 2) | .at')
step "tk-call: Chief of Staff が束 $b1 を呼び、行 2 を持ち越す" cos "$andon" task call "$b1" --carry 2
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
step "tk-call: 呼んだあとに束へ行を足す" cos "$andon" task create "$run plugin を置き直す" --only-owner 'x' --batch rebuild --key pr-230
r4=$(idof)
[ -n "$b2" ] && [ "$r4" = "$b2#2" ] \
  && ok "tk-call: 呼んだあとの行は、新しい置いてある束 $b2 に足される" \
  || fail "tk-call: 呼んだあとの行が新しい束に足されない（$r4）"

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

touch "$tmp/hc.calls" "$tmp/gh.calls"
echo "偽の hc への呼び出し: $(wc -l <"$tmp/hc.calls") 件。偽の gh への呼び出し: $(wc -l <"$tmp/gh.calls") 件"
[ "$fails" = 0 ]
