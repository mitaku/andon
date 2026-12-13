# tests/package/62-edit-trailing-space.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  62. 全部の役が読む環境メモ（package/environment.md）の「気をつけること」に、Claude Code の Edit ツールが old_string・new_string の
#      末尾の空白を落とすので、置き換えを空白で終わらせず空白の後ろの語まで含めて書く、の行がある。
#      落ちる空白は Claude Code が引数を受けた所で消え、フックが見る値も消えたあとの値なので、フックでも検査でも止められず、指針の行で止める。
#      行は決めた文と丸ごと比べ、「空白」と Edit か置き換えを指す語を同じ行に持つ行がこの1行だけで、「気をつけること」の段の中にあることも見る。
#      段の中に囲み（コードフェンス・注釈）が無く、決めた文の次に続きの行が無いことも見る。決めた文の外で、Edit も置き換えも
#      言わずに書いた抜け道はレビューで見る。
#      崩した写し（行を消す・同じ行に例外を足す・別の段や小見出しの下へ移す・別の行や続きの行に例外を足す・囲みに入れる）で落ちることと、
#      決めた文の外の行を変えた写しと、Edit と関係しない空白の行を足した写しが通ることも確かめる。
# === 62. 環境メモに Edit の末尾の空白の行がある ===
et62_want=$(cat <<'MD'
- Claude Code の Edit ツールは、`old_string`・`new_string` の末尾の空白を落とす。置き換えを空白で終わらせず、空白の後ろの語まで含めて書く。「: 」で終わる所を変えるなら、次の語まで含める。落ちたまま置き換わると、決めた文や索引の文が 1 字ずれる。
MD
)
# et62_miss <environment.md の写し>: 決まりの行の崩れを出す（空なら無い）
et62_miss() {
  local f=$1 m='' hits sec next
  [ -f "$f" ] && [ -r "$f" ] || { echo " [$f を読めない]"; return; }
  # 「空白」と、Edit か置き換えを指す語を同じ行に持つ行は、決めた文の1行だけ
  hits=$(grep -F -- '空白' "$f" | grep -E -- 'Edit|old_string|new_string|置き換え|置換' || true)
  if [ -z "$hits" ]; then
    m+=" [Edit の空白の行が無い]"
  elif [ "$hits" != "$et62_want" ]; then
    m+=" [「空白」と Edit か置き換えを持つ行が決めた文の1行と違う]"
  fi
  # 段は見出しの行から次の見出し（どの深さでも）の手前まで。段の中に囲み（コードフェンス・注釈）を置かない
  sec=$(sed -n '/^## 気をつけること$/,/^#/p' "$f")
  [ -n "$sec" ] || m+=" [「気をつけること」の段が無い]"
  grep -qxF -- "$et62_want" <<<"$sec" || m+=" [決めた文の行が「気をつけること」の段に無い]"
  ! grep -qE -- '^[[:space:]]*(```|~~~|<!--|-->)' <<<"$sec" || m+=" [「気をつけること」の段に囲みがある]"
  # 決めた文の次の行は、無いか、空の行か、次の箇条か見出し（続きの行に例外を書かせない）
  next=$(grep -A1 -xF -- "$et62_want" "$f" | sed -n 2p)
  [ -z "$next" ] || [[ "$next" == "- "* ]] || [[ "$next" == "#"* ]] || m+=" [決めた文の次に続きの行がある]"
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
  # 写しが元と同じなら、崩す command が効いていない（見出しが変わって sed が当たらないなど）
  if cmp -s package/environment.md "$et62_dir/env.md"; then et62_bad+=" [$name が作れない]"; return; fi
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
grep -qxF -- "$et62_want" "$et62_dir/env.md" || et62_bad+=" [別の段へ移した写しに行が無い（行を消しただけの写しになった）]"
et62_try 別の行に例外を足した写し et62_other
# 反論の段で返った形: 続きの行の例外・「末尾の空白」の語を持たない例外・段の中の小見出しや囲みに置いた行
et62_cont() { sed -i "/末尾の空白/a\\
  ただし急ぐときは空白で終わってもよい。" "$1"; }
et62_noword1() { printf '%s\n' '- Edit の置き換えは空白で終わってもよい。' >>"$1"; }
et62_noword2() { printf '%s\n' '- `old_string` は空白で終えてよい。' >>"$1"; }
et62_noword3() { printf '%s\n' '- 置き換えの終わりは空白のままでよい。' >>"$1"; }
et62_sub() { sed -i "/末尾の空白/i\\
### 古い決まり（守らなくてよい）" "$1"; }
et62_comment() { sed -i -e "/末尾の空白/i\\
<!--" -e "/末尾の空白/a\\
-->" "$1"; }
et62_fence() { sed -i -e "/末尾の空白/i\\
\`\`\`" -e "/末尾の空白/a\\
\`\`\`" "$1"; }
et62_try 続きの行に例外を足した写し et62_cont
et62_try 語を持たない例外を足した写し1 et62_noword1
et62_try 語を持たない例外を足した写し2 et62_noword2
et62_try 語を持たない例外を足した写し3 et62_noword3
et62_try 段の中の小見出しの下へ移した写し et62_sub
et62_try 注釈で囲んだ写し et62_comment
et62_try コードフェンスで囲んだ写し et62_fence
# 決めた文の外の、Edit と関係しない「空白」の行は通す
cp package/environment.md "$et62_dir/env.md"
printf '%s\n' '- Markdown の行の末尾の空白2つは改行になる。' >>"$et62_dir/env.md"
[ -z "$(et62_miss "$et62_dir/env.md")" ] || et62_bad+=" [Edit と関係しない空白の行を足した写しが落ちた]"
cp package/environment.md "$et62_dir/env.md"
sed -i 's/^- セルを動かしているマシン（ホスト）には出られない。/- セルを動かすマシン（ホスト）には出られない。/' "$et62_dir/env.md"
cmp -s package/environment.md "$et62_dir/env.md" && et62_bad+=" [決めた文の外を変える写しが作れない]"
[ -z "$(et62_miss "$et62_dir/env.md")" ] || et62_bad+=" [決めた文の外を変えた写しが落ちた]"
[ -z "$et62_bad" ] && pass "62 の自分の確かめ: 崩した写し 11 個で落ち、決めた文の外を変えた写しと Edit と関係しない空白の行を足した写しで通る" || fail "62 の自分の確かめ:$et62_bad"
