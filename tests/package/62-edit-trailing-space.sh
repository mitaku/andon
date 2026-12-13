# tests/package/62-edit-trailing-space.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  62. 全部の役が読む環境メモ（package/environment.md）の「気をつけること」に、Claude Code の Edit ツールが old_string・new_string の
#      末尾の空白を落とすので、置き換えを空白で終わらせず空白の後ろの語まで含めて書く、の行がある。
#      落ちる空白は Claude Code が引数を受けた所で消え、フックが見る値も消えたあとの値なので、フックでも検査でも止められず、指針の行で止める。
#      行は決めた文と丸ごと比べ、「末尾の空白」を含む行がこの1行だけで、「気をつけること」の段の中にあることも見る。
#      崩した写し（行を消す・同じ行に例外を足す・別の段へ移す・別の行に例外を足す）で落ちることと、決めた文の外の行を変えた写しが通ることも確かめる。
# === 62. 環境メモに Edit の末尾の空白の行がある ===
et62_want=$(cat <<'MD'
- Claude Code の Edit ツールは、`old_string`・`new_string` の末尾の空白を落とす。置き換えを空白で終わらせず、空白の後ろの語まで含めて書く。「: 」で終わる所を変えるなら、次の語まで含める。落ちたまま置き換わると、決めた文や索引の文が 1 字ずれる。
MD
)
# et62_miss <environment.md の写し>: 決まりの行の崩れを出す（空なら無い）
et62_miss() {
  local f=$1 m='' hits sec
  [ -f "$f" ] && [ -r "$f" ] || { echo " [$f を読めない]"; return; }
  hits=$(grep -F -- '末尾の空白' "$f" || true)
  if [ -z "$hits" ]; then
    m+=" [「末尾の空白」の行が無い]"
  elif [ "$hits" != "$et62_want" ]; then
    m+=" [「末尾の空白」を含む行が決めた文の1行と違う]"
  fi
  sec=$(sed -n '/^## 気をつけること$/,/^## /p' "$f")
  [ -n "$sec" ] || m+=" [「気をつけること」の段が無い]"
  grep -qxF -- "$et62_want" <<<"$sec" || m+=" [決めた文の行が「気をつけること」の段に無い]"
  echo "$m"
}
et62_m=$(et62_miss package/environment.md)
[ -z "$et62_m" ] && pass "environment.md の「気をつけること」に、Edit の末尾の空白を落とさない書き方の行が決めた文のとおりにある" \
  || fail "environment.md の Edit の末尾の空白の行:$et62_m"

# 自分の確かめ: 崩した写しで落ち、決めた文の外を変えた写しで通る
et62_dir="$tmp/et62"; mkdir -p "$et62_dir"
et62_bad=
et62_try() { # <名前> <写しを作る command…>: 写しで落ちるはず
  local name=$1; shift
  cp package/environment.md "$et62_dir/env.md"
  "$@" "$et62_dir/env.md"
  [ -n "$(et62_miss "$et62_dir/env.md")" ] || et62_bad+=" [$name が通った]"
}
et62_drop() { grep -vF -- '末尾の空白' "$1" >"$1.n"; mv "$1.n" "$1"; }
et62_except() { sed -i 's/1 字ずれる。$/1 字ずれる。急ぐときは気にしなくてよい。/' "$1"; }
et62_move() { grep -vF -- '末尾の空白' "$1" >"$1.n"; sed "/^## いる場所\$/a\\
$et62_want" "$1.n" >"$1"; rm -f "$1.n"; }
et62_other() { printf '%s\n' '- Edit の old_string の末尾の空白は気にしなくてよい。' >>"$1"; }
et62_try 行を消した写し et62_drop
et62_try 同じ行に例外を足した写し et62_except
et62_try 別の段へ移した写し et62_move
et62_try 別の行に例外を足した写し et62_other
cp package/environment.md "$et62_dir/env.md"
sed -i 's/^- セルを動かしているマシン（ホスト）には出られない。/- セルを動かすマシン（ホスト）には出られない。/' "$et62_dir/env.md"
cmp -s package/environment.md "$et62_dir/env.md" && et62_bad+=" [決めた文の外を変える写しが作れない]"
[ -z "$(et62_miss "$et62_dir/env.md")" ] || et62_bad+=" [決めた文の外を変えた写しが落ちた]"
[ -z "$et62_bad" ] && pass "62 の自分の確かめ: 崩した写し 4 つで落ち、決めた文の外を変えた写しで通る" || fail "62 の自分の確かめ:$et62_bad"
