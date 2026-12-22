#!/usr/bin/env bash
# 型を示す1本の偽テスト。実テストはここに倣って tests/ に足す。
set -euo pipefail
cd "$(dirname "$0")/.."

fail=0
check() { # check <説明> <コマンド...>
  local name=$1; shift
  if "$@"; then echo "ok   $name"; else echo "FAIL $name"; fail=1; fi
}

check "README.md がある" test -f README.md
check "LICENSE がある" test -f LICENSE
check "docs/decisions.md がある" test -f docs/decisions.md

# 決定の記録は docs/decisions/ に1件1ファイル（書き方は docs/decisions.md の冒頭）。名前と、日付・出典の行を見る。
decision_ok() { # decision_ok <file>
  local f=$1 base date
  base=$(basename "$f")
  [[ $base =~ ^([0123456789]{4}-[0123456789]{2}-[0123456789]{2})-[a-z0123456789]+(-[a-z0123456789]+)*\.md$ ]] || { echo "  名前が YYYY-MM-DD-<英字の短いタイトル>.md でない: $f" >&2; return 1; }
  date=${BASH_REMATCH[1]}
  head -1 "$f" | grep -q '^# ' || { echo "  1行目が見出しでない: $f" >&2; return 1; }
  grep -qx -- "- 日付: $date" "$f" || { echo "  「- 日付: $date」の行が無い（名前の日付と揃える）: $f" >&2; return 1; }
  grep -q -- '^- 出典: .' "$f" || { echo "  「- 出典:」の行が無い: $f" >&2; return 1; }
}
# docs/decisions.md の表は 2026-11-07 で凍結した。それより後の日付の行は docs/decisions/ へ。
frozen_ok() { ! awk -F'|' '/^\| 20[0-9][0-9]-/ { d=$2; gsub(/ /, "", d); if (d > "2026-11-07") { print "  凍結した表に行が足された: " $0; bad=1 } } END { exit !bad }' "${1:-docs/decisions.md}" >&2; }
check "docs/decisions.md の表に 2026-11-07 より後の行が無い" frozen_ok
# 日付が 2026-11-07 以前の行や日付の形でない行の足しは、日付では見つからない。凍結した節（§1 の見出しから終わりまで）の
# 空でない行の数を控えと比べる。古い行に足す「→ 覆された」の注は、行の数を変えない
frozen_want=255
frozen_count() { # frozen_count [<file>]
  local n
  n=$(awk '/^## 1\. /{p=1} p && NF {n++} END {print n+0}' "${1:-docs/decisions.md}")
  [ "$n" -eq "$frozen_want" ] || { echo "  凍結した節（§1 から終わりまで）の空でない行が $n 行（控えは $frozen_want 行）。決定は docs/decisions/ に足す" >&2; return 1; }
}
check "docs/decisions.md の凍結した節の行の数が控えと同じ" frozen_count
ftmp=$(mktemp -d)
trap 'rm -rf "$ftmp"' EXIT
cp docs/decisions.md "$ftmp/src.md"

# 自己確認: 写しに行を足すか抜くと落ち、注を足した写しは通る
frozen_rejects() { # frozen_rejects <awk の台本>: 台本で書き換えた写しを、日付の検査は通し、行の数の検査が落とす
  local err
  awk "$1" "$ftmp/src.md" >"$ftmp/d.md"
  if cmp -s "$ftmp/src.md" "$ftmp/d.md"; then echo "  写しが作れない: $1" >&2; return 1; fi
  frozen_ok "$ftmp/d.md" || return 1
  if err=$(frozen_count "$ftmp/d.md" 2>&1); then return 1; fi
  [[ $err == *凍結した節* ]]
}
check "自己確認: 凍結した表に 2026-11-07 以前の日付の行を足すと落ちる" frozen_rejects '{print} /^\| 2026-11-05 \|/ && !d {print "| 2026-11-05 | 足した決定 | 出典 |"; d=1}'
check "自己確認: 頭の | を書かずに足した行でも落ちる" frozen_rejects '{print} /^\| 2026-11-05 \|/ && !d {print "2026-11-05 | 足した決定 | 出典"; d=1}'
check "自己確認: 終わりに節を足すと落ちる" frozen_rejects '{print} END {print "\n## 23. 足した節"}'
check "自己確認: 凍結した表から行を抜くと落ちる" frozen_rejects '/^\| 2026-11-05 \|/ && !d {d=1; next} {print}'
awk '/^\| 2026-11-05 \|/ && !d {sub(/ \|$/, " → 覆された（decisions/x.md） |"); d=1} {print}' "$ftmp/src.md" >"$ftmp/note.md"
note_ok() { ! cmp -s "$ftmp/src.md" "$ftmp/note.md" && frozen_count "$ftmp/note.md"; }
check "自己確認: 古い行に「→ 覆された」の注を足した写しは通る" note_ok

for f in docs/decisions/*; do
  [ -e "$f" ] || continue
  check "決定の記録の形: $f" decision_ok "$f"
done

# ADR-0041 受け入れ条件 2（ADR-0041 決めたこと 2）: command はプロジェクトの slug を andon と比べて委譲の上限を決めない。型 andon の名前と値は残す
cap_re='AndonProject\|andonCap'
check "上限の名前の検査が古い定義に当たる" grep -q "$cap_re" <<<'const AndonProject = "andon"'
no_cap() { ! grep -rn "$cap_re" --include='*.go' . >&2; }
check "Go のコードに AndonProject・andonCap が無い" no_cap
check "委譲の型（Presets）に andon が在る" grep -q '^	"andon": {"merge": "B"' internal/delegate/delegate.go
# 枠の空きを見る dispatcher はオーナー待ちの数では止めない（ADR-0065 決めたこと 8・受け入れ条件 6）
waits_idle='オーナー待ちが上限に達している間は'
check "オーナー待ちで空きを見ない文の検査が直す前の文に当たる" grep -q "$waits_idle" <<<'前の回の結果を消す。オーナー待ちが上限に達している間は `slots.free` が 0 なので空きにならない。'
no_waits_idle() { ! grep -n "$waits_idle" docs/dispatcher.md >&2; }
check "dispatcher.md にオーナー待ちが上限の間は空きを見ない文が無い" no_waits_idle

exit "$fail"
