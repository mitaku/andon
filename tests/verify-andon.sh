#!/usr/bin/env bash
# 検証の skill（.claude/skills/verify-andon/）の地図の形（ADR-0035 決めたこと 4・5、ADR-0080 決めたこと 6・8）。文書だけの PR でも走る（tests/lib/scope.sh のいつもの分）。
#   1. SKILL.md は名指されたときだけ読まれる設定で、Codex 向けの置き場（.agents/skills/verify-andon）が同じ中身を指す
#   2. 目次（features/README.md の表）と features/*.md と scripts/journeys/*.sh が1対1
#   3. 機能のファイルの節の形（ADR-0080 決めたこと 5 で「変えたら動かすパス」の節は無い）
#   4. 手順が名指す command の実在（andon の葉は andon help --all の表と照らす。tests/lib/andon-refs.sh で、tests/commands.sh と同じ読み方。
#      scripts/・tests/ の名前・repo のパス）。手順が drive.sh を名指すときは、いつも検証する commit を添える（省ける書き方を残さない）
#   5. 自分の確かめ: 地図の形の誤りを3つ（目次に無い機能のファイル・道のスクリプトの無い機能・andon help に無い command）入れた写しで、
#      この検査が誤りごとの FAIL の行を出して落ちる。差分から機能を引く仕組みの行と節（「見るファイル:」「照らす条件」の行・
#      目次の「地図が覆わないもの」の節）を戻した写しでも落ちる
#   6. 道の kanban の作り方: 受け継いだ KANBAN_ROOT が別の kanban を指していても、scripts/sandbox.sh の ledger_init はそこへ書かず、
#      道の kanban を $tmp/project に作る（ledger_init だけを打つ）
#   7. 道の JSON の切り出し: scripts/common.sh の step_json が、標準エラーの警告の行が JSON の前か後に混ざった step.out から、
#      最初の JSON の文書だけを出す（6 と同じに、関数だけを打つ）
# 道は1回も回さない（6 も ledger_init だけを打つ）。道が製品の今の形と食い違うことは、週1回の点検で落ちた機能として見つかる（ADR-0080 決めたこと 6。点検は ADR-0080 決めたこと 3（言及））。
# 回し方は1つだけで、手元でも CI でも同じものを回す（ADR-0080 決めたこと 8）。全部の回が数十秒で終わる。
# 誤りの出し方: 地図の誤り（地図を直せば消えるもの）は fail で1件ずつ出して先へ進み、終わり（finish）に件数を出して 1 で落ちる
#   （1回の実行で全部を並べる）。読み方の壊れと検査の自分の確かめの誤りは die で止まる。
# 使い方: bash tests/verify-andon.sh [--skill <skill の置き場>]
#   --skill: 5 の写しを見るときだけ。andon は tests/lib/andon.sh が用意し、写しの回にも渡す
set -euo pipefail
# 標準入力を閉じる（tests/run と CI は標準入力を閉じて回すので、直に回す回も同じにする）
exec </dev/null
cd "$(dirname "$0")/.."
root=$PWD
skill=.claude/skills/verify-andon self=true
usage='使い方: bash tests/verify-andon.sh [--skill <skill の置き場>]'
while [ $# -gt 0 ]; do
  case $1 in
    --skill) skill=${2:?--skill に skill の置き場が無い}; self=false; shift 2 ;;
    *) echo "$usage（知らない引数: $1）" >&2; exit 2 ;;
  esac
done
fails=0 okfails=0
fail() {
  echo "FAIL verify-andon: $*" >&2
  fails=$((fails + 1))
}
die() {
  echo "FAIL verify-andon: $*" >&2
  if [ "$fails" != 0 ]; then echo "FAIL verify-andon: （上の地図の誤り $fails 件のあとで止まった。先に上の誤りを直す）" >&2; fi
  exit 1
}
# 誤りの出た段は ok の行を出さない
ok() {
  if [ "$fails" -gt "$okfails" ]; then okfails=$fails; return 0; fi
  echo "ok   $*"
}
# finish: 集めた地図の誤りがあれば件数を出して 1、無ければ 0 で終わる
finish() {
  if [ "$fails" -gt 0 ]; then
    echo "FAIL verify-andon: 地図の誤りが $fails 件（上の FAIL の行に1件ずつ並べた。直す決まりは $skill/SKILL.md の 6 と $skill/features/README.md）" >&2
    exit 1
  fi
  exit 0
}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
. tests/lib/andon.sh
. tests/lib/andon-refs.sh
export ANDON_BIN=$andon # 5 の写しの回が焼き直さない

# 1. 名指されたときだけ読まれる・Codex 向けの symlink
[ -f "$skill/SKILL.md" ] || die "$skill/SKILL.md が無い"
fm=$(awk 'NR == 1 && $0 != "---" { exit } NR > 1 && $0 == "---" { exit } NR > 1' "$skill/SKILL.md")
grep -qx 'name: verify-andon' <<<"$fm" || fail "SKILL.md の frontmatter に name: verify-andon が無い"
grep -qx 'disable-model-invocation: true' <<<"$fm" || fail "SKILL.md が名指されたときだけ読まれる設定（disable-model-invocation: true）でない"
grep -q '^description: ..' <<<"$fm" || fail "SKILL.md の frontmatter に description が無い"
if [ "$self" = true ]; then
  [ -L .agents/skills/verify-andon ] || fail ".agents/skills/verify-andon が symlink でない（ADR-0004）"
  [ "$(readlink .agents/skills/verify-andon)" = ../../.claude/skills/verify-andon ] || fail ".agents/skills/verify-andon が ../../.claude/skills/verify-andon を指さない"
  [ -f .agents/skills/verify-andon/SKILL.md ] || fail ".agents/skills/verify-andon から SKILL.md に届かない"
fi
ok "verify-andon: SKILL.md は名指されたときだけ読まれ、Codex 向けの置き場は symlink で同じ中身を指す"

# 2. 目次 ↔ 機能のファイル ↔ 道
idx=$skill/features/README.md
[ -f "$idx" ] || die "目次 $idx が無い"
# 表の行が無いときも黙って落ちない（grep が何も当てないと pipefail で止まるので受ける。空は下の fail が並べる）
listed=$(grep -oE '^\| [^|]+ \| \[[a-z0-9-]+\.md\]\(\./[a-z0-9-]+\.md\)' "$idx" | sed -E 's/.*\(\.\/([a-z0-9-]+)\.md\)$/\1/' | sort || true)
files=$(find "$skill/features" -maxdepth 1 -name '*.md' ! -name README.md -printf '%f\n' | sed 's/\.md$//' | sort)
journeys=$(find "$skill/scripts/journeys" -maxdepth 1 -name '*.sh' -printf '%f\n' | sed 's/\.sh$//' | sort)
[ -n "$listed" ] || fail "目次の表に機能の行が無い"
[ "$listed" = "$files" ] || fail "目次の表と features/*.md が食い違う: 表だけ [$(comm -23 <(echo "$listed") <(echo "$files") | tr '\n' ' ')] ファイルだけ [$(comm -13 <(echo "$listed") <(echo "$files") | tr '\n' ' ')]"
[ "$files" = "$journeys" ] || fail "features/*.md と scripts/journeys/*.sh が食い違う: 地図だけ [$(comm -23 <(echo "$files") <(echo "$journeys") | tr '\n' ' ')] 道だけ [$(comm -13 <(echo "$files") <(echo "$journeys") | tr '\n' ' ')]"
ok "verify-andon: 目次の表・features/*.md・scripts/journeys/*.sh が1対1（$(wc -w <<<"$files") 機能）"

# 3. 節の形
# 消した行と節（ADR-0080 決めたこと 5・6）: 箇条の「見るファイル:」「照らす条件」と、深さに依らない見出し
old_line='^[[:space:]]*[-*][[:space:]]+(\*\*)?(見るファイル|照らす条件)'
old_head='^#+[[:space:]]*(\*\*|__)?(変えたら動かすパス|地図が覆わないもの|変更ごとの名指し|照らす条件の表)'
want='細かい機能
辿り着き方（利用者から）
動かし方
既に見ている検査
落とし穴'
for name in $files; do
  f=$skill/features/$name.md
  grep -q '^# ' <<<"$(sed -n 1p "$f")" || fail "$f が H1 で始まらない"
  [ "$(grep '^## ' "$f" | sed 's/^## //')" = "$want" ] || fail "$f の H2 が「${want//$'\n'/・}」の順でない"
  # 節を変数で受けてから grep する（pipefail の下で grep -q が先に終わると、長い節の sed が SIGPIPE で落ちる）
  run_sec=$(sed -n '/^## 動かし方$/,/^## /p' "$f")
  grep -q '^前提:$' <<<"$run_sec" || fail "$f の動かし方が「前提:」で始まらない"
  grep -qF "scripts/drive.sh $name <検証する commit>" <<<"$run_sec" || fail "$f の動かし方が drive.sh $name <検証する commit> を名指さない"
  # 見る道の無い行は1行ずつ出す（直す行を1回で全部並べる）
  nosee=$(sed -n '/^## 細かい機能$/,/^## /p' "$f" | grep '^- `' | grep -vE '見る道: (検証の担当だけ|Chief of Staff が試しの課題を起動し、検証の担当が画面を読む|オーナーが見る)。$' || true)
  while IFS= read -r l; do
    if [ -n "$l" ]; then fail "$f の細かい機能に、見る道（3つのどれか）の無い行がある: $(grep -oE '^- `[^`]+`' <<<"$l")"; fi
  done <<<"$nosee"
  # 見る道が検証の担当だけの細かい機能は、道が結果を出すか、地図が「手で読む:」の行を持つかの片方（どちらも無いと、drive.sh の未確認に理由が出ない）。
  # 道が出すと読むのは、道と、道がファイル名で読む scripts/ のシェルの、注釈でない行の ok・note のすぐ後ろに名前があるもの
  # （fail の行だけでは、壊れの無い回に何も出ない。分岐ごとに出るかは見ない）
  emits=$(grep -v '^[[:space:]]*#' "$skill/scripts/journeys/$name.sh" 2>/dev/null || true)
  for lib in "$skill"/scripts/*.sh; do
    if grep -qF "/${lib##*/}" <<<"$emits"; then emits+=$'\n'$(grep -v '^[[:space:]]*#' "$lib" || true); fi
  done
  while IFS='|' read -r sn inside hand; do
    [ -n "$sn" ] || continue
    out=false
    ! grep -qE "(^|[^a-z])(ok|note)[ \"']+$sn([^a-z0-9-]|\$)" <<<"$emits" || out=true
    if [ "$hand" = - ]; then
      if [ "$inside" = 1 ] && [ "$out" = false ]; then fail "$sn: 見る道が検証の担当だけなのに、道が結果を出さず、「手で読む:」の行も無い（$f。features/README.md の「見る道」）"; fi
    elif [ "$inside" = 0 ]; then fail "$sn: 見る道が検証の担当だけでないのに「手で読む:」の行がある（$f）"
    elif [ "$out" = true ]; then fail "$sn: 道が結果を出すのに「手で読む:」の行がある（$f）"
    elif ! grep -qE '。手順は動かし方の「[^」]+」。$' <<<"$hand"; then fail "$sn: 「手で読む:」の行が「<理由>。手順は動かし方の「<見出し>」。」の形でない（$f）"
    fi
  done < <(sed -n '/^## 細かい機能$/,/^## /p' "$f" | awk '
    function flush() { if (n != "") print n "|" i "|" h }
    /^- `/ { flush(); split($0, a, "`"); n = a[2]; i = ($0 ~ /見る道: 検証の担当だけ。$/) ? 1 : 0; h = "-" }
    /^  - 手で読む: / { h = $0; sub(/^  - 手で読む: /, "", h) }
    END { flush() }')
  # 差分から機能を引く仕組みの行は戻さない（ADR-0080 決めたこと 5・6）
  # 字下げ（空白・タブ）と箇条の印（- と *）と太字の書き方に依らず、見出しは深さに依らずに見る
  old=$(grep -nE "$old_line|$old_head" "$f" || true)
  if [ -n "$old" ]; then fail "$f に「見るファイル:」か「照らす条件」で始まる行か、消した節の見出しがある（ADR-0080 決めたこと 5・6 で消した）: $(sed -n 1p <<<"$old")"; fi
done
old=$(grep -nE "$old_line|$old_head" "$idx" || true)
if [ -n "$old" ]; then fail "目次に消した節の見出しか「見るファイル:」「照らす条件」で始まる行がある（ADR-0080 決めたこと 5・6 で消した）: $(sed -n 1p <<<"$old")"; fi
ok "verify-andon: 機能のファイルは5つの節をこの順に持ち、地図に差分から機能を引く仕組みの行と節が無い"

# 4. 手順が名指す command の実在
# 手順が drive.sh を名指すときは、いつも検証する commit を添える（省いて打つと 2 で断られる。省ける書き方を写させない）
uses=$(cat "$skill/SKILL.md" "$skill"/features/*.md | grep -oE 'scripts/drive\.sh [^`|]*' || true)
[ "$(grep -c . <<<"$uses")" -gt 10 ] || fail "手順が drive.sh を名指す所が $(grep -c . <<<"$uses") 件しか読めない（読み方が壊れている）"
bare=$(grep -vxE 'scripts/drive\.sh (<機能>|[a-z0-9-]+) <検証する commit>( <名指した細かい機能>)?' <<<"$uses" || true)
while IFS= read -r b; do
  if [ -n "$b" ]; then fail "手順が drive.sh を検証する commit なしで名指す: $b"; fi
done <<<"$bare"
ok "verify-andon: 手順が drive.sh を名指す $(grep -c . <<<"$uses") か所は、どれも検証する commit を添える"
andon_leaves >"$tmp/leaves"
grep -qx 'issue record' "$tmp/leaves" || die "andon help --all から葉が読めない（下の確かめが何も見ない）"
andon_refs md "$skill/SKILL.md" "$skill"/features/*.md >"$tmp/refs"
bads=$(andon_bad_refs "$tmp/leaves" <"$tmp/refs") # 分けて受ける（andon_bad_refs の失敗で止まる）
while IFS= read -r bad; do
  if [ -n "$bad" ]; then fail "手順が名指す ${bad#*: } が無い（${bad%%: andon *}）"; fi
done <<<"$bads"
n=$(wc -l <"$tmp/refs")
# `` で囲んだ語と、コードの囲み（```）の中の行
spans=$( {
  cat "$skill/SKILL.md" "$skill"/features/*.md | grep -v '^```' | grep -oE '`[^`]+`' | tr -d '`'
  cat "$skill/SKILL.md" "$skill"/features/*.md | awk '/^```/ { inside = !inside; next } inside'
} | sort -u)
while IFS= read -r s; do
  read -r -a w <<<"$s"
  for t in "${w[@]}"; do
    case "$t" in
      *'<'* | *'*'*) ;;
      scripts/*) [ -e "$skill/$t" ] || fail "手順が名指す $t が $skill に無い" ; n=$((n + 1)) ;;
      .claude/skills/verify-andon/*) [ -e "$skill/${t#.claude/skills/verify-andon/}" ] || fail "手順が名指す $t が無い"; n=$((n + 1)) ;;
      tests/*.sh | image/*.sh | docs/*.md | process/* | package/* | internal/* | cmd/* | schema/*)
        [ -e "$root/${t%%[),。]*}" ] || fail "手順が名指す $t が repo に無い"; n=$((n + 1)) ;;
    esac
  done
done <<<"$spans"
for s in "$skill"/scripts/*.sh "$skill"/scripts/journeys/*.sh; do
  bash -n "$s" || fail "$s が bash として読めない"
done
for s in doctor.sh drive.sh; do [ -x "$skill/scripts/$s" ] || fail "scripts/$s が実行できない"; done
for s in "$skill"/scripts/journeys/*.sh; do [ -x "$s" ] || fail "$s が実行できない"; done
[ "$n" -gt 10 ] || die "名指しの確かめが $n 件しか見ていない（読み方が壊れている）"
ok "verify-andon: 手順が名指す command・スクリプト・パス $n 件が在り、スクリプトは bash として読める"

# 5. 自分の確かめ: 地図の形の誤りを3つ入れた写しで、この検査が誤りごとの FAIL の行を出して落ちる（上の確かめが何も見ていないことを避ける）。
#    1つ目は目次に無い機能のファイル（道は在る）、2つ目は道のスクリプトの無い機能、3つ目は andon help に無い command を名指す手順。
#    誤りの件数は決め打ちしない（1つの誤りがほかの段でも FAIL を出しうる）。誤りごとの行と、落ちた終わりの行を照らす
if [ "$self" = true ]; then
  b=$tmp/broken
  cp -r "$skill" "$b" || die "写しが作れない"
  cp "$b/features/hold.md" "$b/features/zz-extra.md" && cp "$b/scripts/journeys/hold.sh" "$b/scripts/journeys/zz-extra.sh" \
    && rm "$b/scripts/journeys/stacked.sh" \
    && sed -i '/^## 動かし方$/a - `andon issue zz-no-such-leaf`' "$b/features/gate.md" || die "写しに誤りを入れられない"
  grep -qxF -- '- `andon issue zz-no-such-leaf`' "$b/features/gate.md" || die "写しの gate.md に無い command を入れられない（自分の確かめが何も見ない）"
  # 自分は repo の根から呼ぶ（頭で cd したので、根の外から相対パスで起動した回の $0 は読めない）
  rc=0; out=$(bash "$root/tests/verify-andon.sh" --skill "$b" 2>&1) || rc=$?
  [ "$rc" = 1 ] || die "地図の形の誤りを3つ入れた写しで、終了コードが 1 でない（$rc）: $out"
  for want in 'FAIL verify-andon: 目次の表と features/*.md が食い違う: 表だけ [] ファイルだけ [zz-extra ]' \
    'FAIL verify-andon: features/*.md と scripts/journeys/*.sh が食い違う: 地図だけ [stacked ] 道だけ []' \
    'FAIL verify-andon: 手順が名指す andon issue zz-no-such-leaf が無い' \
    'FAIL verify-andon: 地図の誤りが '; do
    grep -qF -- "$want" <<<"$out" || die "地図の形の誤りを入れた写しで「$want」の行が出ない: $out"
  done
  ok "verify-andon: 目次に無い機能のファイル・道のスクリプトの無い機能・andon help に無い command を入れた写しは、誤りごとの FAIL の行を出して 1 で落ちる"
  # 消した行と節を戻した写し（細かい機能の下の「見るファイル:」の行・「照らす条件」の行・目次の「地図が覆わないもの」の節）も、それぞれの FAIL の行で落ちる
  b2=$tmp/broken2
  cp -r "$skill" "$b2" || die "2つ目の写しが作れない"
  sed -i '/^- `hd-refuse` /a\  - 見るファイル: `internal/issue/hold.go`' "$b2/features/hold.md" \
    && sed -i '/^- `hd-unhold` /a\  - 照らす条件 1: `internal/issue/hold.go` の `unhold`' "$b2/features/hold.md" \
    && printf '\n## 地図が覆わないもの\n\n- `package/lib/`。動かす道が無い。\n' >>"$b2/features/README.md" || die "2つ目の写しに誤りを入れられない"
  [ "$(grep -cE '^  - (見るファイル:|照らす条件)' "$b2/features/hold.md")" = 2 ] || die "2つ目の写しの hold.md に消した行を入れられない（細かい機能の行が無い）"
  rc=0; out=$(bash "$root/tests/verify-andon.sh" --skill "$b2" 2>&1) || rc=$?
  [ "$rc" = 1 ] || die "消した行と節を戻した写しで、終了コードが 1 でない（$rc）: $out"
  for want in "FAIL verify-andon: $b2/features/hold.md に「見るファイル:」か「照らす条件」で始まる行か、消した節の見出しがある" \
    'FAIL verify-andon: 目次に消した節の見出しか「見るファイル:」「照らす条件」で始まる行がある'; do
    grep -qF -- "$want" <<<"$out" || die "消した行と節を戻した写しで「$want」の行が出ない: $out"
  done
  # 1つの書き方だけを戻した写しも、それぞれ落ちる（片方の語・字下げ・箇条の印・太字・見出しの深さと語の続きに依らない）。
  # 欄は <ファイル>|<足す行>（\t はタブ）
  n3=0
  while IFS='|' read -r vf vl; do
    n3=$((n3 + 1)); b3=$tmp/broken3-$n3
    cp -r "$skill" "$b3" && printf "\n$vl\n" >>"$b3/features/$vf" || die "写し $n3 が作れない"
    rc=0; out=$(bash "$root/tests/verify-andon.sh" --skill "$b3" 2>&1) || rc=$?
    if [ "$vf" = README.md ]; then want='目次に消した節の見出しか'; else want="$b3/features/$vf に「見るファイル:」か「照らす条件」"; fi
    [ "$rc" = 1 ] && grep -qF -- "$want" <<<"$out" || die "写し $n3（$vf に「$vl」）で落ちない（$rc）: $out"
  done <<'V'
hold.md|  - 見るファイル: `internal/issue/hold.go`
hold.md|  - 照らす条件 1: `internal/issue/hold.go` の `unhold`
hold.md|\t- 見るファイル: `internal/issue/hold.go`
hold.md|  * 見るファイル: `internal/issue/hold.go`
hold.md|  - **照らす条件 1**: `internal/issue/hold.go`
hold.md|### 変えたら動かすパス
README.md|## 地図が覆わないもの（mod）
README.md|### 変更ごとの名指し
README.md|## **変更ごとの名指し**
hold.md|## __変えたら動かすパス__
README.md|## 照らす条件の表
README.md|- 見るファイル: `internal/issue/hold.go`
V
  [ "$n3" = 12 ] || die "1つの書き方だけを戻した写しが $n3 本しか読めない"
  ok "verify-andon: 「見るファイル:」「照らす条件」の行と消した節を戻した写しは、書き方に依らず、それぞれの FAIL の行を出して 1 で落ちる（$n3 本）"
fi

# 6. 道の kanban: 受け継いだ KANBAN_ROOT が別の kanban を指していても、sandbox.sh の ledger_init はそこへ書かず、道の kanban を
#    $tmp/project に作る。sandbox.sh は isolate.sh で KANBAN_ROOT を外すので、読んだあとで別の置き場へ向け直して打つ。
#    別の置き場は 3 つの形: 揃った kanban（full）・空のフォルダ（empty。--root 無しの init はここに kanban を作る）・空のフォルダで、
#    $tmp を相対のパスで渡す回（rel。kanban を入れ子に作らない）。別の置き場は、中の全部の名前・種類・権限・大きさとファイルの hash で比べる。
#    道の kanban は、kanban list で読めて、config.yaml に chief_of_staff: tc があること。
#    道そのものは回さない（ledger_init だけ）。kanban は tests/lib/kanban.sh が用意する（go が無ければ skip の行を出して飛ばす）。
#    終了コード: 10 は別の置き場に触れた、11 は道の kanban ができない（ledger_init が落ちたも）。ほかは確かめが組めない
if [ "$self" = true ]; then
  l=$tmp/ledger
  mkdir -p "$l/bin" || die "6 の置き場が作れない"
  rc=0
  out=$(
    tmp=$l/bin
    . tests/lib/kanban.sh || exit 2
    export PATH="$(dirname "$andon"):$PATH"
    for c in full empty rel; do
      d=$l/decoy-$c
      mkdir -p "$d" || exit 2
      if [ "$c" = full ]; then
        "$kanban" init --root "$d" --prefix D >/dev/null && KANBAN_ROOT=$d HC_TERMINAL_ID=real "$kanban" config set chief_of_staff=real >/dev/null \
          || { echo "6 の別の kanban が作れない"; exit 2; }
      fi
      sum() { (cd "$d" && find . -printf '%y %m %s %p\n' | sort && find . -type f -print0 | sort -z | xargs -0 -r sha256sum) || echo "読めない"; }
      before=$(sum)
      if [ "$c" = rel ]; then vt=run-$c; else vt=$l/run-$c; fi
      (cd "$l" && VERIFY_TMP=$vt VERIFY_RUN=verify-ledger VERIFY_REPO=$root bash -c '. "$1/scripts/sandbox.sh"; export KANBAN_ROOT=$2; ledger_init V' _ "$root/$skill" "$d") 2>&1 \
        || { echo "$c: ledger_init が落ちた"; exit 11; }
      [ "$(sum)" = "$before" ] || { echo "$c: 受け継いだ KANBAN_ROOT の置き場（$d）が変わった"; exit 10; }
      p=$l/run-$c/project
      KANBAN_ROOT=$p "$kanban" list >/dev/null 2>&1 && grep -qx 'chief_of_staff: tc' "$p/kanban/config.yaml" 2>/dev/null \
        || { echo "$c: 道の kanban（$p/kanban）が読めないか、chief_of_staff: tc が無い"; exit 11; }
    done
  ) || rc=$?
  case $rc in
    0) case $out in
         skip:*) echo "$out" ;;
         *) ok "verify-andon: KANBAN_ROOT が別の kanban か空のフォルダを指していても、ledger_init はそこへ書かず、道の kanban を \$tmp/project に作る（\$tmp が相対のパスでも）" ;;
       esac ;;
    10) fail "sandbox.sh の ledger_init が道の外の置き場に書く: $out" ;;
    11) fail "sandbox.sh の ledger_init が道の kanban を作れない: $out" ;;
    *) die "6 の確かめが組めない（$rc）: $out" ;;
  esac
fi

# 7. 道の JSON の切り出し: step は標準エラーを step.out に混ぜるので、道は step_json で JSON の文書だけを切り出して jq で読む。
#    警告の行が JSON の前か後に在る形・後の警告が } で終わる形・後の警告や本体の末尾に改行が無い形・1 行の文書の後に閉じない行か
#    } で終わる行が続く形で、切り出した文書を jq が 0 で読み、警告の無いときと同じ値になる。common.sh は ok・fail を定めるので、
#    子のシェルで読む。読めない形の名前を1行ずつ出す
if [ "$self" = true ]; then
  j=$tmp/step-json
  mkdir -p "$j" || die "7 の置き場が作れない"
  out=$(
    export VERIFY_TMP=$j VERIFY_RUN=verify-json
    . "$root/$skill/scripts/common.sh" || exit 2
    want='{"a":1,"b":[1,2]}'
    body=$'{\n  "a": 1,\n  "b": [\n    1,\n    2\n  ]\n}'
    line='{"a":1,"b":[1,2]}'
    t() {
      printf '%s' "$2" >"$tmp/step.out" || exit 2
      got=$(step_json | jq -c . 2>/dev/null) && [ "$got" = "$want" ] || echo "$1（読めた値: ${got:-空}）"
    }
    t 警告なし "$body"$'\n'
    t 前の警告 $'andon: 警告 {x}\n'"$body"$'\n'
    t 後の警告 "$body"$'\nandon: 警告\n'
    t '後の警告が } で終わる' "$body"$'\nwarn: map[a:b]}\n'
    t 後の警告に改行が無い "$body"$'\nwarn: x'
    t 本体に改行が無い "$body"
    t '1 行の本体の後に閉じない行' "$line"$'\n{"broken": \n'
    t '1 行の本体の後に } で終わる行' "$line"$'\nwarn }\n'
  ) || die "7 の確かめが組めない: $out"
  if [ -z "$out" ]; then
    ok "verify-andon: step_json は、警告の行が JSON の前か後に混ざった step.out から、最初の JSON の文書だけを切り出す"
  else
    fail "scripts/common.sh の step_json が JSON の文書を切り出せない形: $(sed ':a;N;$!ba;s/\n/／/g' <<<"$out")"
  fi
fi

finish
