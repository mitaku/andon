# tests/package/60-no-verify-map-rules.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  60. 製品の PR に検証の地図を触らせる決まりの語が、worker skill・REVIEW.md・手引き brief.md・AGENTS.md に無い（ADR-0080 決めたこと 10、受け入れ条件 7）。
#      語は Verify-features・見るファイル・照らす条件・検証の道。worker skill の「当てたあとの検証の道の疑い」「足した分岐の検証の道」の箇条と
#      §7 の「検証の道:」の行、REVIEW.md の項目 10・11、brief.md の地図に細かい機能を足させる2行、AGENTS.md の mod の手順を足させる行を外した。
#      外した箇条や行を戻した写しで落ちることも見る（検査が何も見ていないことを避ける）。
# === 60. 製品の PR に検証の地図を触らせる決まりの語が無い ===
nm60_re='Verify-features|見るファイル|照らす条件|検証の道'
nm60_files=(package/skills/worker/SKILL.md REVIEW.md package/skills/chief-of-staff/playbooks/brief.md AGENTS.md)
# nm60_miss <ファイル>...: 語が在るファイルと行を1行で出す（空なら無い）。読めないファイルは無いと読まず、読めないと出す
nm60_miss() {
  local m='' f hits
  for f in "$@"; do
    [ -r "$f" ] || { m="$m [$f を読めない]"; continue; }
    hits=$(grep -nE "$nm60_re" "$f" | cut -d: -f1 | tr '\n' ',' || true)
    [ -z "$hits" ] || m="$m [$f の ${hits%,} 行目に地図の決まりの語]"
  done
  echo "$m"
}
miss=$(nm60_miss "${nm60_files[@]}")
[ -z "$miss" ] && pass "worker skill・REVIEW.md・手引き brief.md・AGENTS.md に、製品の PR に検証の地図を触らせる決まりの語（Verify-features・見るファイル・照らす条件・検証の道）が無い" \
  || fail "製品の PR に検証の地図を触らせる決まりの語が残っている:$miss"
# 検査が当たる場合があること: 外した箇条や行を、それぞれのファイルの元の場所の近くに戻した写しで落ちる
bad60=''
rm -rf "$tmp/nm60"; mkdir -p "$tmp/nm60"
nm60_try() { # nm60_try <名前> <元のファイル> <sed の式>
  sed "$3" "$2" >"$tmp/nm60/$1"
  if cmp -s "$2" "$tmp/nm60/$1"; then bad60="$bad60 [写し $1 が作れていない]"; return; fi
  [ -n "$(nm60_miss "$tmp/nm60/$1")" ] || bad60="$bad60 [写し $1 で落ちない]"
}
w60=package/skills/worker/SKILL.md
nm60_try worker-vpath "$w60" '/^- \*\*手作業の手順の疑い\*\*/i - **当てたあとの検証の道の疑い**: `REVIEW.md` の項目のうち、変えた振る舞いを当てたあとの検証の道が通るかから出た疑いは、落ちる検査を書けなくても捨てない。'
nm60_try worker-fork "$w60" '/^- \*\*起動してよい\*\*/i - **足した分岐の検証の道**: 差分が足した振る舞いを自分で全部数え、分岐ごとに細かい機能の名前か打たない理由を書く。'
nm60_try worker-s7 "$w60" '/^当て直し: </i 検証の道: 足した分岐 N 件'
nm60_try worker-s4 "$w60" 's/^1\. PR を出したらすぐ頼む（反論の段〈上〉の行と、/1. PR を出したらすぐ頼む（反論の段〈上〉の行と、足した分岐の検証の道〈上〉の行と、/'
nm60_try review-10 REVIEW.md '$a 10. **変えた振る舞いを、当てたあとの検証の道が通るか。** commit の本文の `Verify-features:` で名指した細かい機能のどれかが、それを打つかを見る。'
nm60_try review-11 REVIEW.md '$a 11. **照らす条件の表の行が、出所より狭くないか。**'
b60=package/skills/chief-of-staff/playbooks/brief.md
nm60_try brief-skill "$b60" '/^- 決定の記録の置き場/i - skill の文の振る舞いを変える課題は、完了条件を commit の `Verify-features:` の `bt-skills` の名指しだけにしない。'
nm60_try agents-mod AGENTS.md '$a | mod の画面の振る舞いを変えたら、地図に手順を同じ PR で足し、地図が覆わない mod のファイルは「見るファイル:」に書かない。 | 無し。手順が足されたかを見る検査は無い。 |'
# 読めないファイルは「語が無い」と読まない
[ -n "$(nm60_miss "$tmp/nm60/no-such.md")" ] || bad60="$bad60 [読めないファイルを語が無いと読んだ]"
if [ -z "$bad60" ]; then
  pass "地図の決まりの語の検査は、外した箇条や行を戻した写しと読めないファイルで落ちる（検査が見ている）"
else
  fail "地図の決まりの語の検査が写しで落ちない:$bad60"
fi
