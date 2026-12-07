# tests/package/54-worker-next-no-finish.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  54. 担当の skill の報告の Next に、マージ後の片付けを頼む行を書かせない（ADR-0071 決めたこと 14・受け入れ条件 9 の最後）。
#      §7 の --data の項の例は片付けでない頼みで、報告の書式の ## Next の行に、片付けは dispatcher か Chief of Staff がするので
#      書かない文がある。2 つの行は丸ごと控えと比べ、書式の ## Next の段の行の数も控えと比べる。skill の全体で、
#      JSON の例の "text" の値に「andon issue finish」が無いことと、「片付けも書く」が無いことも見る。
#      崩した写し（前の例に戻す・書かない文を消す・同じ行に抜け道を足す・Next の段に行を足す・別の所に片付けの例を足す）で
#      落ちることも確かめる。
# === 54. 担当の skill の Next の例に片付けが無い ===
wn54_skill=package/skills/worker/SKILL.md
wn54_data=$(cat <<'MD'
- `--data` は任意のキーの JSON object: `estimate`・`plan`・`waived`・`acceptance`・`risk`・`next`・`observation`・`remember`・`agents_md`・`gaps`（例 `{"next": [{"to": "chief-of-staff", "text": "ラベル retro を作って付ける"}]}`。`to` は `person` / `chief-of-staff` / `issue`）。中身は下の Markdown の見送り・`## Next`・`## Remember`・`For AGENTS.md:` と同じ。渡したキーは丸ごと置き換わるので、配列は全体を渡す。取り下げるときは空の配列を渡す（`{"next": []}`。`risk` は `{"risk": {"one_way": false}}`）。PR の URL だけを足すなら `--pr` だけでよい。`review_request` は `HEAD` が前の `report.json` の `commit` と同じ間だけ command が引き継ぐ（レビュー依頼のあとに報告を書き直しても、頼み直さなくてよい）。
MD
)
wn54_next=$(cat <<'MD'
<Chief of Staff かオーナーがする次の一手。1行に1件（Chief of Staff とトリアージが行ごとに拾う）。命令形で、どの課題・どのファイルかをその行に残す。マージ後の片付け（`andon issue finish`）は dispatcher か Chief of Staff がするので書かない>
MD
)
wn54_miss() {
  local m='' s7 data blk n
  s7=$(sed -n '/^## 7\. /,$p' "$1")
  data=$(grep -F -- '- `--data` は任意のキーの JSON object' <<<"$s7" || true)
  [ -n "$data" ] || m="$m [§7 に --data の項が無い]"
  [ -z "$data" ] || [ "$data" = "$wn54_data" ] || m="$m [--data の項が控えと違う]"
  # 報告の書式の ## Next の段（## Next の行から次の ## の行の手前まで）
  blk=$(sed -n '/^## Next$/,/^## /p' <<<"$s7" | sed '1d;$d')
  [ -n "$blk" ] || m="$m [報告の書式に ## Next の段が無い]"
  n=$(grep -c '' <<<"$blk")
  [ -z "$blk" ] || [ "$n" = 1 ] || m="$m [## Next の段の行の数が控えと違う: $n]"
  [ -z "$blk" ] || [ "$n" != 1 ] || [ "$blk" = "$wn54_next" ] || m="$m [## Next の段の行が控えと違う]"
  # skill の全体: JSON の例の "text" の値に片付けの頼みが無い・前の書式の「片付けも書く」が無い
  ! grep -qE '"text": "[^"]*andon issue finish' "$1" || m="$m [JSON の例の text に andon issue finish がある]"
  ! grep -qF '片付けも書く' "$1" || m="$m [片付けも書く がある]"
  echo "$m"
}
wn54=$(wn54_miss "$wn54_skill")
[ -z "$wn54" ] && pass "worker skill の Next の例に片付けが無く、片付けを Next に書かない文がある" \
  || fail "worker skill の Next の例と書式が ADR-0071 決めたこと 14 と違う:$wn54"
# 自分の確かめ: 崩した写しで落ちる（どれも書き換えが効いたことを先に見る）
wn54_broken() { # <名前> <sed の式> <落ちる理由の断片>
  local f="$tmp/wn54-$1.md" got
  sed "$2" "$wn54_skill" >"$f"
  if cmp -s "$f" "$wn54_skill"; then fail "54 の自分の確かめ $1: 写しが書き換わっていない"; return; fi
  got=$(wn54_miss "$f")
  if grep -qF "$3" <<<"$got"; then pass "54 の自分の確かめ $1 で落ちる"; else fail "54 の自分の確かめ $1 で落ちない:$got"; fi
}
wn54_broken old-example 's/"text": "ラベル retro を作って付ける"/"text": "マージ後に andon issue finish S-0012"/' '[--data の項が控えと違う]'
wn54_broken old-example-text 's/"text": "ラベル retro を作って付ける"/"text": "マージ後に andon issue finish S-0012"/' '[JSON の例の text に andon issue finish がある]'
wn54_broken drop-rule 's/。マージ後の片付け（`andon issue finish`）は dispatcher か Chief of Staff がするので書かない>/>/' '[## Next の段の行が控えと違う]'
wn54_broken old-rule 's/。マージ後の片付け（`andon issue finish`）は dispatcher か Chief of Staff がするので書かない>/。片付けも書く>/' '[片付けも書く がある]'
wn54_broken same-line 's/がするので書かない>/がするので書かない。ただし急ぐときは書いてよい>/' '[## Next の段の行が控えと違う]'
wn54_broken next-line '/^## Next$/a - マージ後に andon issue finish <id>' '[## Next の段の行の数が控えと違う: 2]'
wn54_broken plan-example 's/"text": "<作業。終了条件: …>"/"text": "マージ後に andon issue finish <id>"/' '[JSON の例の text に andon issue finish がある]'
