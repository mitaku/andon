# tests/package/65-pr-artifacts.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  65. PR の Artifacts の書き方（ADR-0085 受け入れ条件 10。ADR-0085 決めたこと 8）: 担当の書き方は要るときだけ読む
#      package/skills/worker/pr-artifacts.md に置き、worker の SKILL.md はそれを指す 1 行だけを持つ（ADR-0084 の狙い）。
#      案内を書く変更（500 行以上・状態の移り方・速さ）と書くこと（3 文まで・Mermaid の図・読む順・見てほしい所・分かっている限り・
#      速さの前後の表）、andon issue attach の --guide・--screen・--new、acceptance[].text、外の人が読む文にする決まりがあること。
#      レビュアーの skill §3 とレビュアーの依頼書（internal/dispatcher/loop.go）が findings.json の text と checked を外の人が読む文で書くよう言い、
#      環境メモの会話欄の行が Artifact を gh api で直に書かないと言うこと。検査が見ていることも、壊した写しで確かめる。
# === 65. PR の Artifacts の書き方（ADR-0085 受け入れ条件 10） ===
pa_doc=package/skills/worker/pr-artifacts.md
# worker の SKILL.md: 新しい文書を指す行がちょうど 1 行で、書き方の中身（attach の旗）は SKILL.md に無い
pa_worker() {
  [ "$(grep -c '/opt/andon/skills/worker/pr-artifacts\.md' "$1")" = 1 ] && ! grep -qE 'issue attach|--guide|--screen' "$1"
}
# 書き方の文書: ADR-0085 決めたこと 8 の書く変更と書くこと、attach の 3 つの形、新しい欄、外の人が読む文の決まり
pa_guide() {
  local f=$1 w
  for w in 'tests/` を除いて 500 行以上の変更' '状態の移り方を変える変更' '速さか軽さを狙う変更' '3 文まで' 'Mermaid' '読む順' '特に見てほしい所' '分かっている限り' \
    '前と後の数を表で書く。測った command と回数' 'andon issue attach <id> --guide <file.md>' 'andon issue attach <id> --screen "<見出し>" <前.png> <後.png>' \
    '--screen "<見出し>" --new <後.png>' 'acceptance[].text' '## 外の人が読む文にする' '課題番号・セルのパス' '架空のデータで撮る' \
    '6 つの見出しと必須の節は変えない' '`gh api` で直に書かない' '案内のファイルは worktree に置かない'; do
    grep -qF -- "$w" "$f" || { echo "$w"; return 1; }
  done
}
# レビュアー: skill §3 と依頼書に text・checked と外の人が読む文
pa_reviewer() {
  local s3
  s3=$(sed -n '/^## 3\. /,/^## 4\. /p' "$1")
  grep -qF '"text": "<起きる条件と結果。1〜3 文>"' <<<"$s3" && grep -qF '"checked": ["<この回に確かめたこと。1 行に 1 つ>"]' <<<"$s3" \
    && grep -qF 'セルの外の人が読む文にする' <<<"$s3" && grep -qF '前の回の指摘が直ったかもここに書く' <<<"$s3" && ! grep -qF '余分なキーを足さない）。`severity`' <<<"$s3"
}
pa_brief() {
  grep -qF '\"text\": \"<起きる条件と結果。1〜3 文>\"' "$1" && grep -qF '\"checked\": [\"<この回に確かめたこと。1 行に 1 つ>\"]' "$1" \
    && grep -qF 'text と checked は任意で gate は読まず、PR の Artifacts の「レビュー」が外へ出すので、セルの外の人が読む文で書く' "$1"
}
pa_env() {
  grep -F 'PR の会話欄（会話のコメント・レビュー）には、どの役も書かない。' "$1" | grep -qF '役は `gh api` で直に Artifact を書かない'
}
[ -f "$pa_doc" ] && pa_worker package/skills/worker/SKILL.md \
  && pass "worker の SKILL.md は pr-artifacts.md を指す 1 行だけを持ち、attach の書き方は持たない（ADR-0085 決めたこと 8・ADR-0084）" \
  || fail "worker の SKILL.md に pr-artifacts.md を指す行がちょうど 1 行でないか、書き方を SKILL.md に書いている"
miss=$(pa_guide "$pa_doc") && pass "pr-artifacts.md に案内を書く変更と書くこと・attach の 3 つの形・acceptance[].text・外の人が読む文の決まりがある（ADR-0085 受け入れ条件 10）" \
  || fail "pr-artifacts.md に「$miss」が無い"
pa_reviewer package/skills/reviewer/SKILL.md && pass "reviewer skill §3 が findings.json の text と checked を外の人が読む文で書くよう言う" \
  || fail "reviewer skill §3 に text・checked の書き方が無いか、余分なキーを断る古い行が残る"
pa_brief internal/dispatcher/loop.go && pass "レビュアーの依頼書が findings.json の text と checked を並べ、外の人が読む文で書くよう言う" \
  || fail "internal/dispatcher/loop.go のレビュアーの依頼書に text・checked の行が無い"
pa_env package/environment.md && pass "環境メモの会話欄の行が、Artifact を gh api で直に書かないと言う" || fail "環境メモの会話欄の行に Artifact の決まりが無い"
# 検査が見ていることの確かめ: 指す行の無い写し・2 行ある写し・書き方を写した SKILL.md、語を 1 つ消した文書、古い §3、text の無い依頼書、行の無い環境メモで落ちる
pa=$tmp/pa65; mkdir -p "$pa"; broke=
grep -vF 'pr-artifacts.md' package/skills/worker/SKILL.md >"$pa/w1"; pa_worker "$pa/w1" && broke="$broke [指す行の無い SKILL.md]"
{ cat package/skills/worker/SKILL.md; grep -F 'pr-artifacts.md' package/skills/worker/SKILL.md; } >"$pa/w2"; pa_worker "$pa/w2" && broke="$broke [指す行が 2 行の SKILL.md]"
{ cat package/skills/worker/SKILL.md; echo '- 案内は `andon issue attach <id> --guide <file.md>` で渡す'; } >"$pa/w3"; pa_worker "$pa/w3" && broke="$broke [書き方を写した SKILL.md]"
for w in 'Mermaid' 'acceptance[].text' '--new <後.png>' '架空のデータで撮る'; do
  grep -vF -- "$w" "$pa_doc" >"$pa/g"; pa_guide "$pa/g" >/dev/null && broke="$broke [「$w」の無い文書]"
done
sed 's/, "checked": \["<この回に確かめたこと。1 行に 1 つ>"\]//' package/skills/reviewer/SKILL.md >"$pa/r"; pa_reviewer "$pa/r" && broke="$broke [checked の無い §3]"
sed 's/^## 3\. .*/&\nキーはこの名前だけ（余分なキーを足さない）。`severity` は小文字/' package/skills/reviewer/SKILL.md >"$pa/r2"; pa_reviewer "$pa/r2" && broke="$broke [古い行の残る §3]"
sed 's/text と checked は任意で gate は読まず/x/' internal/dispatcher/loop.go >"$pa/b"; pa_brief "$pa/b" && broke="$broke [外の人の文の無い依頼書]"
sed 's/役は `gh api` で直に Artifact を書かない//' package/environment.md >"$pa/e"; pa_env "$pa/e" && broke="$broke [Artifact の決まりの無い環境メモ]"
[ -z "$broke" ] && pass "PR の Artifacts の書き方の検査は、壊した写しで落ちる" || fail "PR の Artifacts の書き方の検査が見ていない:$broke"
