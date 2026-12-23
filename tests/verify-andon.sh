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
#   8. features/gate.md の ruleset を読む台本が、gate と同じに per_page=100 で読み、読めないときは未確認と読む（台本を偽の gh で打つ）
#   9. 本物の記録を読む道（stacked・gate・dispatcher-news）が、壊れた行のある kanban の履歴と switched_at の無い当てた記録を
#      未確認と読む（偽のセルの記録と偽の hc・kanban・gh で道を回す）
#  10. scripts/breakdown.sh が、形だけ合う時刻と英字の結果の記録の at を間の外と読む（breakdown_check だけを打つ）
# 道は、セルの本物と製品に向けては1回も回さない（6 は ledger_init だけを打ち、9 は偽のセルの記録を読む道だけを回す）。道が製品の今の形と食い違うことは、週1回の点検で落ちた機能として見つかる（ADR-0080 決めたこと 6。点検は ADR-0080 決めたこと 3（言及））。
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

# 8. ruleset を読む台本（features/gate.md の落とし穴）: gate（internal/gate/ruleset.go の ReadReserve・ParseRules）と同じに、
#    規則を per_page=100 で読み、読めない（gh が 0 以外で終わる〈権限・404・5xx〉・JSON でない・配列でない・100 件以上・
#    規則か required_status_checks の規則の形が違う）ときは「未確認（…）」を出して 3 で終わる。読めたときは、base の最新と印 andon/gate の
#    両方を求め、マージの方式が rebase でないときだけ「働く」。台本を地図から切り出し、条件表の場所だけを一時のファイルに替え、
#    偽の gh（答えは G_CASE で選ぶ。打たれた引数を控える）で打つ。合わない形の名前を1行ずつ出す
if [ "$self" = true ]; then
  g=$tmp/ruleset
  mkdir -p "$g/bin" || die "8 の置き場が作れない"
  body=$(sed -n "/^  bash -uo pipefail -s <owner>\/<repo> <既定の branch> <<'SH'\$/,/^  SH\$/p" "$skill/features/gate.md" | sed '1d;$d;s/^  //')
  [ -n "$body" ] || die "8: features/gate.md に ruleset を読む台本（bash -uo pipefail -s <owner>/<repo> <既定の branch> <<'SH'）が無い"
  grep -qx 't=/workspace/gate.local.json' <<<"$body" || die "8: 台本に条件表の場所の行 t=/workspace/gate.local.json が無い（検査が置き換えられない）"
  printf '%s\n' "${body/t=\/workspace\/gate.local.json/t=\$G_TABLE}" >"$g/script.sh"
  cat >"$g/bin/gh" <<'GH'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$G_CALLS"
rule() { printf '{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":%s,"required_status_checks":[{"context":"go"},{"context":"%s"}]}}' "$1" "$2"; }
many() { local i; printf '['; for ((i = 1; i < $1; i++)); do printf '{"type":"deletion"},'; done; rule true andon/gate; printf ']'; }
case $G_CASE in
  403) echo 'gh: Resource not accessible by integration (HTTP 403)' >&2; exit 1 ;;
  404) echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;
  5xx) echo 'gh: HTTP 502: Bad Gateway' >&2; exit 1 ;;
  object) echo '{"message":"Moved"}' ;;
  notjson) echo '<html>' ;;
  empty) ;;
  two) echo '[] []' ;;
  full) many 100 ;;
  nearfull) many 99 ;;
  nostrict) echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"andon/gate"}]}}]' ;;
  noparams) echo '[{"type":"required_status_checks"}]' ;;
  badcontext) echo '[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":1}]}}]' ;;
  badrule) echo '[1]' ;;
  works) echo "[$(rule true andon/gate)]" ;;
  lax) echo "[$(rule false andon/gate)]" ;;
  nogate) echo "[$(rule true ci)]" ;;
  *) exit 99 ;;
esac
GH
  chmod +x "$g/bin/gh" || die "8 の偽の gh が作れない"
  echo '{"repos": {"github.com/example/sample-site": {"merge": "rebase"}}}' >"$g/rebase.json" || die "8 の条件表が作れない"
  out=$(
    # t <名前> <G_CASE> <条件表> <期待する終了コード> <期待する出力の頭>: 出力は 1 行で、gh は per_page=100 で 1 回だけ打たれる
    t() {
      local got rc
      : >"$g/calls"
      got=$(G_CASE=$2 G_TABLE=$3 G_CALLS=$g/calls PATH="$g/bin:$PATH" bash -uo pipefail -s example/sample-site main <"$g/script.sh" 2>&1) && rc=0 || rc=$?
      [ "$rc" = "$4" ] && [[ "$got" == "$5"* ]] && [ "$(wc -l <<<"$got")" = 1 ] || { echo "$1（終了コード $rc・出力 ${got:-空}）"; return; }
      [ "$(cat "$g/calls")" = 'api repos/example/sample-site/rules/branches/main?per_page=100' ] || echo "$1（gh の引数が per_page=100 の 1 回でない: $(cat "$g/calls")）"
    }
    for c in 403 404 5xx object notjson empty two full nostrict noparams badcontext badrule; do t "読めない形 $c" "$c" "$g/none.json" 3 '未確認（'; done
    t 働く works "$g/none.json" 0 '働く'
    t '99 件の規則' nearfull "$g/none.json" 0 '働く'
    t 'base の最新を求めない' lax "$g/none.json" 0 '働かない（strict=false gate=true'
    t '印を必須にしない' nogate "$g/none.json" 0 '働かない（strict=true gate=false'
    t 'マージの方式が rebase' works "$g/rebase.json" 0 '働かない（strict=true gate=true merge=rebase）'
    echo '{"repos": {"github.com/example/sample-site": {"merge": "Rebase"}}}' >"$g/unknown.json" || exit 2
    t 'マージの方式が知らない値' works "$g/unknown.json" 3 '未確認（'
  )
  if [ -z "$out" ]; then
    ok "verify-andon: gate.md の ruleset の台本は、per_page=100 で読み、権限・404・5xx・形の違い・100 件以上を未確認（3）と読み、読めたときだけ働くかを決める"
  else
    fail "features/gate.md の ruleset の台本が gate と同じに読まない形: $(sed ':a;N;$!ba;s/\n/／/g' <<<"$out")"
  fi
fi

# 9. 本物の記録を読む道の読めない記録（scripts/cell.sh）: 偽のセル（applied.json・kanban の履歴・dispatcher の記録）を一時の置き場に作り、
#    道を回す。偽の hc・kanban・gh を PATH の先頭に置き、HOME と XDG_STATE_HOME も偽のセルに向けるので、セルの本物には届かない。
#    a. 壊れた行と、kanban の行の形でない object の行（change が文字列）を 1 行ずつ混ぜた log.jsonl で、stacked と gate は、
#       読めない行 2 行の note を出して 3（未確認）で終わる。gate は、履歴を読む 4 か所のどれでも 2 行の後ろの行を読む
#       （behind の stacked_on の行〈gt-record〉・status を変えた端末〈gt-route〉・閉じた問いの出た行〈gt-headless〉・review の行〈gt-skip〉。
#       履歴を丸ごと読むと壊れた行 1 行でその kanban の記録が空になり、形でない行を数えずに出すと後ろの jq がそこで止まる）
#    b. 検証する commit を当てた回の記録に switched_at が無いとき、dsince で dispatcher の記録を読む gate と dispatcher-news は、
#       間に dispatcher の記録（gate の記録・届けた通知）があっても読まず、ok を出さずに 3 で終わる。stacked は、sk-launch だけを決め、
#       gate の記録と印で決める段（sk-behind から後）を決めずに 3 で終わる
#    c. gate が履歴で探す行そのもの（積んだ行・status の行・問いの出た行）が読めない行のとき、gate は行が無いと読んで FAIL にせず、3 で終わる
#    合わない形の名前を1行ずつ出す
if [ "$self" = true ]; then
  c=$tmp/cell
  mkdir -p "$c/bin" || die "9 の置き場が作れない"
  out=$(
    J=$root/$skill/scripts/journeys
    a40=$(printf 'a%.0s' {1..40}) c40=$(printf 'c%.0s' {1..40})
    # 偽の kanban: show だけに答える。P-1 は PR 無しで review にいる報告の課題で、問い 1 は gate が判定できずに出した問い。P-2 は doing
    cat >"$c/bin/kanban" <<'K' || exit 2
#!/bin/sh
[ "$1" = show ] || exit 1
case $2 in
  P-1) echo '{"issue":{"repo":"github.com/example/sample-site","deliverable":"report","status":"review"},"questions":[{"n":1,"answer":"gate が判定できずに出した問い。gate が今の head で決め直した"}]}' ;;
  P-2) echo '{"issue":{"repo":"github.com/example/sample-site","status":"doing"}}' ;;
  *) exit 1 ;;
esac
K
    printf '#!/bin/sh\nexit 1\n' >"$c/bin/gh" || exit 2
    chmod +x "$c/bin/kanban" "$c/bin/gh" || exit 2
    # cell <名前> <switched_at の欄（空なら無し）> [<読めない行>…]: 偽のセルを $c/<名前> に作る。読めない行は履歴の 3 行目から並べ、
    # 後ろに P-2 の積んだ行・P-1 の問いの行と review の行と dispatcher が閉じた行・P-2 を Chief of Staff が doing にした行を置く。
    # P-2 には behind の gate の記録（報告の commit がその head）を置く。偽の hc は dispatcher を当てたパッケージで live と答える
    cell() {
      local d=$c/$1 k=$c/$1/ws/projects/p/kanban l
      mkdir -p "$d/pkg" "$d/state/andon/dispatcher" "$d/run" "$d/bin" "$k/issues/P-1/library/gate" "$k/issues/P-1/library/questions" \
        "$k/issues/P-2/library/gate" || exit 2
      echo "{\"commit\": \"$a40\", \"applied_at\": \"2026-01-01T00:00:00Z\"$2, \"previous\": []}" >"$d/pkg/applied.json" || exit 2
      echo '{}' >"$d/pkg/gate.json" || exit 2
      printf 'chief_of_staff: tc\n' >"$k/config.yaml" || exit 2
      shift 2
      {
        echo '{"at":"2026-01-01T00:00:10Z","by":"terminal:tc","config":{"chief_of_staff":"tc"}}'
        echo '{"at":"2026-01-01T00:00:20Z","by":"terminal:tc","id":"P-1","change":{"add":"x","deliverable":"report"}}'
        for l in "$@"; do echo "$l"; done
        echo '{"at":"2026-01-01T00:00:40Z","by":"terminal:tc","id":"P-2","change":{"add":"y","stacked_on":"P-3"}}'
        echo '{"at":"2026-01-01T00:00:50Z","by":"terminal:tg","id":"P-1","change":{"question":1,"status":"open"}}'
        echo '{"at":"2026-01-01T00:01:00Z","by":"terminal:tw","id":"P-1","change":{"status":"review"}}'
        echo '{"at":"2026-01-01T00:01:10Z","by":"terminal:dispatcher","id":"P-1","change":{"question":1,"status":"received"}}'
        echo '{"at":"2026-01-01T00:02:10Z","by":"terminal:tc","id":"P-2","change":{"status":"doing"}}'
      } >"$k/log.jsonl" || exit 2
      echo '{"commit":"bbbb"}' >"$k/issues/P-1/library/report.json" || exit 2
      echo '{"from":"gate"}' >"$k/issues/P-1/library/questions/1.json" || exit 2
      echo "{\"commit\":\"$c40\"}" >"$k/issues/P-2/library/report.json" || exit 2
      echo "{\"at\":\"2026-01-01T00:02:00Z\",\"id\":\"P-2\",\"pr\":\"https://github.com/example/sample-site/pull/2\",\"head\":\"$c40\",\"tier\":\"A\",\"decision\":\"behind\",\"merged\":false,\"reasons\":[\"前の課題 P-3 の PR がまだ main に入っていない\"]}" \
        >"$k/issues/P-2/library/gate/$c40.json" || exit 2
      printf '%s\n' '#!/bin/sh' \
        "[ \"\$1 \$2\" = 'get dispatcher' ] && { echo '{\"state\":\"live\",\"argv\":[\"$d/pkg/bin/andon\",\"dispatcher\",\"run\"],\"created_ms\":4102444800000,\"labels\":{\"role\":\"dispatcher\"}}'; exit 0; }" \
        'exit 1' >"$d/bin/hc" && chmod +x "$d/bin/hc" || exit 2
    }
    # run <名前> <道>: 道を偽のセルで回し、出力を $c/<名前>.<道>.out に書いて、道の終了コードを返す
    run() {
      local d=$c/$1
      env PATH="$d/bin:$c/bin:$PATH" GIT_CEILING_DIRECTORIES="$c" VERIFY_TMP="$d/run" VERIFY_RUN=verify-cell VERIFY_PACKAGE="$d/pkg" \
        ANDON_WORKSPACE="$d/ws" XDG_STATE_HOME="$d/state" HOME="$d" bash "$J/$2.sh" </dev/null >"$c/$1.$2.out" 2>&1
    }
    lines() { grep -E '^(ok|FAIL|note)' "$1" | sed ':a;N;$!ba;s/\n/／/g'; }
    cell broken ', "switched_at": "2026-01-01T00:00:05Z"' '{"at": "2026-01-01T00:00:3' '{"at":"2026-01-01T00:00:35Z","by":"terminal:tc","id":"P-9","change":"x"}'
    # stacked は、積んだ行を除いた写し（broken-s）で回す（偽のセルは積んだ課題の gate の記録や前の課題を揃えないので、積んだ行があると FAIL になる）
    cp -r "$c/broken" "$c/broken-s" || exit 2
    grep -v '"stacked_on"' "$c/broken/ws/projects/p/kanban/log.jsonl" >"$c/broken-s/ws/projects/p/kanban/log.jsonl" || exit 2
    for x in broken-s:stacked broken:gate; do
      n=${x%%:*} j=${x#*:}
      rc=0; run "$n" "$j" || rc=$?
      [ "$rc" = 3 ] && grep -qF "note 読めない行のある記録を読んだ（$c/$n/ws/projects/p/kanban/log.jsonl: 読めない行 2 行）" "$c/$n.$j.out" \
        && ! grep -qE '^(ok|FAIL) ' "$c/$n.$j.out" \
        || echo "a. 読めない行のある log.jsonl で $j が読めない行 2 行の note を出して 3 で終わらない（終了コード $rc・$(lines "$c/$n.$j.out")）"
    done
    grep -q '^  | P-1: pr 無し・報告の課題' "$c/broken.gate.out" || echo "a. gate が読めない行の後ろの review の行を読まない（gt-skip に P-1 の行が無い）"
    grep -q '^  | P-2: 前の PR 待ちのあと Chief of Staff（terminal:tc）が doing に動かした' "$c/broken.gate.out" \
      || echo "a. gate が読めない行の後ろの status の行を読まない（gt-route に P-2 の行が無い）"
    grep -q '^  | P-1#1: 出た行 4・その前の最後の review の行 5・閉じた行 6' "$c/broken.gate.out" \
      || echo "a. gate が読めない行の後ろの問いの行を読まない（gt-headless に P-1#1 の行が無いか、行の番号が読めた行で数えていない）"
    cell nosw ''
    echo '{"at":"2026-01-01T00:02:00Z","id":"P-1","kind":"review"}' >"$c/nosw/state/andon/dispatcher/p.delivered.jsonl" || exit 2
    for j in gate dispatcher-news; do
      rc=0; run nosw "$j" || rc=$?
      [ "$rc" = 3 ] && grep -q '^note dispatcher が切り替わった時刻が決まらないので、dispatcher が書いた記録を読まない' "$c/nosw.$j.out" \
        && ! grep -qE '^ok   (gt-|dn-delivered)' "$c/nosw.$j.out" \
        || echo "b. switched_at の無い applied.json で $j が dispatcher の記録を読まずに 3 で終わらない（終了コード $rc・$(lines "$c/nosw.$j.out")）"
    done
    # stacked は、P-3（review で gate が approve）の上に P-2 を正しく積んだ記録で回す。どちらの回も sk-launch は ok。switched_at の在る回は
    # P-2 の behind の記録で sk-behind も ok と決め（偽の記録が判定に足りることの確かめ）、無い回は gate の記録で決めない
    b40=$(printf 'b%.0s' {1..40})
    for x in "sw:, \"switched_at\": \"2026-01-01T00:00:05Z\"" sw-none:; do
      n=${x%%:*}
      cell "$n" "${x#*:}"
      k=$c/$n/ws/projects/p/kanban
      mkdir -p "$k/issues/P-3/library/gate" || exit 2
      printf 'repo: github.com/example/sample-site\nprofile: claude\nafter: [P-3]\n' >"$k/issues/P-2/issue.yaml" || exit 2
      printf 'repo: github.com/example/sample-site\nprofile: claude\n' >"$k/issues/P-3/issue.yaml" || exit 2
      echo "{\"commit\":\"$b40\",\"pr\":\"https://github.com/example/sample-site/pull/3\"}" >"$k/issues/P-3/library/report.json" || exit 2
      echo "{\"at\":\"2026-01-01T00:00:35Z\",\"id\":\"P-3\",\"head\":\"$b40\",\"tier\":\"C\",\"decision\":\"approve\",\"merged\":false,\"reasons\":[]}" \
        >"$k/issues/P-3/library/gate/$b40.json" || exit 2
      {
        echo '{"at":"2026-01-01T00:00:10Z","by":"terminal:tc","config":{"chief_of_staff":"tc"}}'
        echo '{"at":"2026-01-01T00:00:30Z","by":"terminal:tw","id":"P-3","change":{"status":"review"}}'
        echo "{\"at\":\"2026-01-01T00:00:40Z\",\"by\":\"terminal:tc\",\"id\":\"P-2\",\"change\":{\"stacked_on\":\"P-3\",\"stacked_base\":\"$b40\"}}"
        echo '{"at":"2026-01-01T00:00:50Z","by":"terminal:tc","id":"P-2","change":{"status":"doing"}}'
      } >"$k/log.jsonl" || exit 2
      rc=0; run "$n" stacked || rc=$?
      o=$c/$n.stacked.out
      [ "$rc" = 3 ] && grep -q '^ok   sk-launch: ' "$o" && ! grep -q '^FAIL ' "$o" \
        || echo "b. 正しく積んだ記録（$n）で stacked が sk-launch を ok にして 3 で終わらない（終了コード $rc・$(lines "$o")）"
      if [ "$n" = sw ]; then
        grep -q '^ok   sk-behind: ' "$o" || echo "b. 前提が崩れた: switched_at の在る回に stacked が behind の記録で sk-behind を決めない（$(lines "$o")）"
      else
        grep -q '^note sk-behind: dispatcher が切り替わった時刻が決まらないので、P-2 の gate の記録と印で決めない' "$o" && ! grep -qE '^( +\| )?ok +sk-(behind|restack|handoff|github)' "$o" \
          || echo "b. switched_at の無い applied.json で stacked が dispatcher の記録で決める（$(lines "$o")）"
      fi
    done
    # c. gate が探す行そのものが読めない行のとき（積んだ行〈gt-record〉・P-2 の status の行〈gt-route〉・P-1 の問いの出た行〈gt-headless〉）、
    #    gate は行が無いと読んで FAIL にせず、未確認（3）で終わる。VERIFY_LOST で場面を絞れる（既定は 3 つ全部）
    for x in ${VERIFY_LOST:-stacked status question}; do
      if [ "$x" = stacked ]; then pat='"stacked_on"'
      elif [ "$x" = status ]; then pat='"status":"doing"'
      elif [ "$x" = question ]; then pat='"question":1,"status":"open"'
      else exit 2; fi
      cp -r "$c/broken" "$c/lost-$x" || exit 2
      l=$c/lost-$x/ws/projects/p/kanban/log.jsonl
      awk -v p="$pat" 'index($0, p) { print "{\"at\": \"2026-01-01"; next } { print }' "$c/broken/ws/projects/p/kanban/log.jsonl" >"$l" || exit 2
      [ "$(grep -c '^{"at": "2026-01-01$' "$l")" = 1 ] || exit 2
      rc=0; run "lost-$x" gate || rc=$?
      [ "$rc" = 3 ] && ! grep -q '^FAIL ' "$c/lost-$x.gate.out" && grep -qF '読めない行 3 行' "$c/lost-$x.gate.out" \
        || echo "c. gate が探す行（$x）が読めない行のとき、未確認で終わらない（終了コード $rc・$(lines "$c/lost-$x.gate.out")）"
    done
  ) || die "9 の確かめが組めない: $out"
  if [ -z "$out" ]; then
    ok "verify-andon: 本物の記録を読む道は、壊れた行のある kanban の履歴を 1 行ずつ読んで未確認で終わり、switched_at の無い回は dispatcher の記録を読まずに未確認で終わる"
  else
    fail "scripts/cell.sh を読む道が読めない記録を未確認と読まない形: $(sed ':a;N;$!ba;s/\n/／/g' <<<"$out")"
  fi
fi

# 10. ot-breakdown の結果の記録の at（scripts/breakdown.sh）: at を字の順で端と比べる前に、秒までの UTC の Z の形で実在する時刻かを
#     cell.sh の zreal で確かめる。形だけ合う時刻（99:99:99・13 月）と英字の at は間の外（note）と読み、間の中の at だけを比べる
#     （偽の結果の記録は breakdown のキーを持たないので、比べた課題は FAIL の行になる）。cell.sh と breakdown.sh を読み、breakdown_check だけを打つ
if [ "$self" = true ]; then
  b=$tmp/breakdown
  k=$b/ws/projects/p/kanban
  mkdir -p "$b/pkg" "$b/state" "$b/run" || die "10 の置き場が作れない"
  echo '{"commit": "aaaaaaa", "applied_at": "2026-01-01T00:00:00Z", "switched_at": "2026-01-01T00:00:05Z", "previous": []}' >"$b/pkg/applied.json" \
    || die "10 の置き場が作れない"
  i=0
  # P-1〜P-3 は形だけ合う時刻か英字、P-4 は間の前、P-5 は間の中、P-6 は数の at、P-7 は at が無い
  for at in '"2026-06-01T99:99:99Z"' '"zzzz"' '"2026-13-01T00:00:00Z"' '"2025-12-31T23:59:59Z"' '"2026-01-01T00:03:00Z"' 20260101000300 -; do
    i=$((i + 1))
    mkdir -p "$k/issues/P-$i/library" || die "10 の置き場が作れない"
    echo "{\"at\":\"2026-01-01T00:01:00Z\",\"role\":\"worker\",\"profile\":\"claude-medium\",\"issue\":\"P-$i\"}" >"$k/issues/P-$i/library/launches.jsonl"
    echo "{\"at\":\"2026-01-01T00:02:0${i}Z\",\"by\":\"terminal:tc\",\"id\":\"P-$i\",\"change\":{\"status\":\"done\"}}" >>"$k/log.jsonl"
    if [ "$at" = - ]; then echo '{}'; else echo "{\"at\":$at}"; fi >"$k/issues/P-$i/library/outcome.json"
  done
  got=$(env VERIFY_TMP="$b/run" VERIFY_RUN=verify-breakdown VERIFY_PACKAGE="$b/pkg" ANDON_WORKSPACE="$b/ws" XDG_STATE_HOME="$b/state" HOME="$b" \
    bash -c '. "$1/cell.sh" && . "$1/breakdown.sh" && breakdown_check' _ "$root/$skill/scripts" </dev/null 2>&1) || die "10 の breakdown_check が終わらない: $got"
  out=$(
    for i in 1 2 3; do grep -q "^note ot-breakdown: p/P-$i の結果の記録 .* が読めない" <<<"$got" || echo "P-$i の形だけ合う時刻か英字の at を読めないと読まない"; done
    grep -q '^note ot-breakdown: p/P-4 の結果の記録 .* より前' <<<"$got" || echo "P-4 の間の前の at を前と読まない"
    for i in 6 7; do grep -q "^note ot-breakdown: p/P-$i の結果の記録 .* の at が無いか文字列でない" <<<"$got" || echo "P-$i の数の at か無い at を読めないと読まない"; done
    grep -q '^FAIL ot-breakdown: .*/P-5/library/outcome.json に breakdown のキーが無い' <<<"$got" || echo "P-5 の間の中の at を比べない"
    [ "$(grep -c '^FAIL ' <<<"$got")" = 1 ] || echo "間の外の at を比べた（FAIL の行が P-5 の 1 行でない）"
  )
  if [ -z "$out" ]; then
    ok "verify-andon: ot-breakdown は、形だけ合う時刻と英字の at を間の外と読み、間の中の at だけを比べる"
  else
    fail "scripts/breakdown.sh が結果の記録の at を読み分けない: $(sed ':a;N;$!ba;s/\n/／/g' <<<"$out")／出力: $(grep -E '^(ok|FAIL|note)' <<<"$got" | sed ':a;N;$!ba;s/\n/／/g')"
  fi
fi

finish
