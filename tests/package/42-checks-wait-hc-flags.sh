# tests/package/42-checks-wait-hc-flags.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  42. worker skill §3 の 4 の checks の待ちの起動の例が、andon issue checks を hc の端末で裏に回し、hc の旗（--json・--bg・--name）を
#      全部 -- の前に書き、-- の後ろ（andon の引数）に hc の旗を書かない。終わりの知らせで受けるので --no-notify と --rm を付けない。
#      andon issue checks を待つ例を全部見る。gh pr checks を hc の端末で待つ古い例が戻っていないことも見る。
#      --json を -- の後ろに書いた写し・--no-notify を足した写し・2つ目の誤った例を足した写し・古い例を足した写しで当たることも確かめる。
# === 42. checks の待ちの hc run の旗の位置（worker skill §3 の 4） ===
wsk=package/skills/worker/SKILL.md
# ck_miss <worker SKILL.md>: 足りないものを1行で出す（空なら合っている）
ck_miss() {
  local m='' cmds cmd pre post f
  # andon issue checks を待つ例（バッククォートで囲んだ hc run の command）を全部見る
  cmds=$(grep -F 'andon issue checks' "$1" | grep -oE '`hc run [^`]*`' | tr -d '`' | grep -F -- ' -- andon issue checks ' || true)
  [ -n "$cmds" ] || { echo " [checks の待ちの hc run の例が無い]"; return; }
  while IFS= read -r cmd; do
    pre=${cmd%% -- *}; post=${cmd#* -- }
    for f in --json --bg --name; do
      [[ " $pre " == *" $f "* || " $pre " == *" $f="* ]] || m="$m [$f が -- の前に無い]"
    done
    for f in --no-notify --rm; do
      if [[ " $pre " == *" $f "* || " $pre " == *" $f="* ]]; then m="$m [$f を付けている]"; fi
    done
    for f in --json --bg --no-notify --name --rm --keep --cwd; do
      if [[ " $post " == *" $f "* || " $post " == *" $f="* ]]; then m="$m [$f が -- の後ろにある]"; fi
    done
  done <<<"$cmds"
  grep -qF '返った `address` を控える' "$1" || m="$m [address を控える文が無い]"
  cmds=$(grep -oE '`hc run [^`]*`' "$1" || true)
  if grep -qF -- ' -- gh pr checks ' <<<"$cmds"; then m="$m [gh pr checks を hc の端末で待つ古い例がある]"; fi
  echo "$m"
}
miss=$(ck_miss "$wsk")
[ -z "$miss" ] && pass "worker skill §3 の 4: checks の待ちの hc run が hc の旗を全部 -- の前に書き、--no-notify を付けない" \
  || fail "worker skill §3 の 4: checks の待ちの hc run の旗が違う:$miss"
# 自分の確かめ: 崩した写しで落ちる（どれも書き換えが効いたことを先に見る）
ck_broken() { # <名前> <落ちる理由の断片>（写しは標準入力。fail の数を数えるので pipe でなくリダイレクトで渡す）
  local f="$tmp/ck-$1.md" got
  cat >"$f"
  if cmp -s "$f" "$wsk"; then fail "42 の自分の確かめ $1: 写しが書き換わっていない"; return; fi
  got=$(ck_miss "$f")
  if [[ "$got" == *"$2"* ]]; then pass "42 の自分の確かめ $1 で落ちる"; else fail "42 の自分の確かめ $1 で落ちない: [$got]"; fi
}
# --json を -- の後ろに書いて andon に渡す
ck_broken json-after '[--json が -- の後ろにある]' \
  < <(sed 's/`hc run --json --bg --name \([^`]*\) -- andon issue checks <id>`/`hc run --bg --name \1 -- andon issue checks <id> --json`/' "$wsk")
# --no-notify を付けて終わりの知らせを消す
ck_broken no-notify '[--no-notify を付けている]' < <(sed 's/`hc run --json --bg --name /`hc run --json --bg --no-notify --name /' "$wsk")
# 正しい例の後ろに、--rm を -- の後ろに書いた2つ目の例を足す
ck_broken second '[--rm が -- の後ろにある]' < <(cat "$wsk"; echo '別の例: `hc run --json --bg --name x -- andon issue checks S-1 --rm`')
# gh pr checks を hc の端末で待つ古い例を足す
ck_broken old '[gh pr checks を hc の端末で待つ古い例がある]' < <(cat "$wsk"; echo '古い例: `hc run --json --bg --no-notify --name x -- gh pr checks <n> --watch`')
