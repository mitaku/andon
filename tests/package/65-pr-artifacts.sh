# tests/package/65-pr-artifacts.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  65. PR の Artifacts の書き方（ADR-0085 受け入れ条件 10。ADR-0085 決めたこと 8）: 担当の書き方は要るときだけ読む
#      package/skills/worker/pr-artifacts.md に置き、worker の SKILL.md はそれを指す 1 行だけを持つ（ADR-0084 の狙い）。
#      案内を書く変更（size_review_lines 以上・状態の移り方・速さ）と書くこと（3 文まで・Mermaid の図・読む順・見てほしい所・
#      分かっている限り・速さの前後の表）、gate は求めないこと、andon issue attach の --guide・--screen・--new と断る条件、
#      acceptance[].text、外の人が読む文にする決まりがあること。要の決まりは行ごと照らし、行の中で意味を裏返した写しも落とす。
#      レビュアーの skill §3 が findings.json の text と checked を外の人が読む文で書くよう言い、
#      環境メモの会話欄の行が Artifact を gh api で直に書かないと言うこと。レビュアーの依頼書（internal/dispatcher/loop.go）の字面は
#      go test ./internal/dispatcher の TestReviewerBriefAsksArtifactFields が本物の依頼書で見る。検査が見ていることも、壊した写しで確かめる。
# === 65. PR の Artifacts の書き方（ADR-0085 受け入れ条件 10） ===
pa_doc=package/skills/worker/pr-artifacts.md
# worker の SKILL.md: 新しい文書を指す行がちょうど 1 行で、その行が読む時（acceptance[] を書くとき・案内を書く変更・画面）を言い、
# 書き方の中身（attach の旗・書くことの項目）は SKILL.md に無い（Mermaid は §3 の状態の図で前から使うので見ない）
pa_worker() {
  [ "$(grep -c '/opt/andon/skills/worker/pr-artifacts\.md' "$1")" = 1 ] \
    && grep -qxF '   - **PR の Artifacts**（「変更の案内」「画面の前後」と `acceptance[].text`）の書き方は `/opt/andon/skills/worker/pr-artifacts.md`。`acceptance[]` を書くとき・差分が `tests/` を除いて `size_review_lines`（既定 500 行）以上か状態の移り方を変えるか速さを狙う変更のとき・画面を撮ったときに読む。' "$1" \
    && ! grep -qE 'issue attach|--guide|--screen|読む順|特に見てほしい所|分かっている限り' "$1"
}
# 書き方の文書: 要の決まりは行ごと、ADR-0085 決めたこと 8 の書くことは語で照らす。注釈で隠した文書も落とす
pa_guide() {
  local f=$1 w
  grep -q '<!--' "$f" && { echo '<!--'; return 1; }
  while IFS= read -r w; do
    grep -qxF -- "$w" "$f" || { echo "$w"; return 1; }
  done <<'LINES'
PR の Artifacts（GitHub の public preview。PR の Artifacts タブに出る文書）に、Andon は「検証」「レビュー」「変更の案内」「画面の前後」の 4 つを出す（ADR-0085）。出すのは `andon issue publish` だけで、dispatcher が gate の判定のあとに打つ。担当は Artifact を `gh api` で直に書かない。
| 受け入れ条件の文を書く | `acceptance[]` を書くとき | `andon issue report --data` の `acceptance[].text` |
| 「変更の案内」を書いて渡す | 下の「書く変更」に当たるとき | `andon issue attach <id> --guide <file.md>` |
| 「画面の前後」を撮って渡す | 画面に触れる変更で、撮れる画面があるとき（前の無い新しい画面も） | `andon issue attach <id> --screen "<見出し>" <前.png> <後.png>`（前の無い新しい画面は `--screen "<見出し>" --new <後.png>`） |
- 課題番号・セルのパス（`/workspace/…`・kanban の置き場・`library/runs/2.log` のような記録のファイル）・セルの名前・端末の名前・秘密を書かない。要る事実は数や結果ごと書き切る。
- 画像の中の文字は機械が見られない。画面は架空のデータで撮る。
**書く変更**（どれか 1 つに当たれば書く。gate は求めないが、当たるのに書かないのは手引きの破れ）:
- `tests/` を除いて `size_review_lines` 以上の変更（既定の条件表で 500 行。セルの条件表で変わる）。`andon issue report` は、PR がまだ無い間、手元の差分が当たり案内がまだ無ければ「変更の案内を書く見込み」と、数えた行数と線を 1 行出す。
- 状態の移り方を変える変更（PR の本文に状態の図を載せる変更。worker skill §3）。
- 速さか軽さを狙う変更。
PR の本文はそれだけで読める形に保つ（6 つの見出しと必須の節は変えない。ADR-0085 決めたこと 2）。案内は本文に足すもので、本文の節を案内へ移さない。状態の図は本文にも残す。
- 案内のファイルは worktree に置かない（commit に混ざる）。一時の置き場（`"${TMPDIR:-/tmp}"` や scratchpad）に書いて `andon issue attach <id> --guide <file.md>` で渡す。
- 打てるのは課題が `doing` の間だけで、worktree に commit していない変更（追跡しているファイルの変更。index にだけある変更も）があると断る。最後の commit のあと（積んだ課題では `andon issue restack` のあと）、`andon issue submit` の前に渡す。
- 空の案内・3,000,000 バイトを超える画面の HTML も断る（終了コード 1）。課題が `doing` でないときと gate の回らない課題は終了コード 3、形の違う引数は 2。理由は command の 1 行に従う。
- 前の画面は、既定の branch との分かれ目の commit（`git merge-base origin/HEAD HEAD`）を、新しい一時フォルダ（`d=$(mktemp -d)`）に取り出し（`git archive <commit> | tar -x -C "$d"`）、同じ手順で撮る。撮り終えたら `rm -rf "$d"` で消す。
LINES
  for w in '3 文まで' '図。Mermaid で書く' '読む順' '特に見てほしい所' '分かっている限り' '前と後の数を表で書く。測った command と回数' 'acceptance[].text'; do
    grep -qF -- "$w" "$f" || { echo "$w"; return 1; }
  done
}
# レビュアー: skill §3 のキーの行と jq の例に text・checked と外の人が読む文
pa_reviewer() {
  local s3
  s3=$(sed -n '/^## 3\. /,/^## 4\. /p' "$1")
  grep -qF '"text": "<起きる条件と結果。1〜3 文>"' <<<"$s3" && grep -qF '"checked": ["<この回に確かめたこと。1 行に 1 つ>"]' <<<"$s3" \
    && grep -qF '   キーはこの名前だけ（ほかに `preexisting` だけ足してよい。余分なキーを足さない）。`text` と `checked` は任意で、gate は読まず、PR の Artifacts の「レビュー」が外へ出す。`text` は指摘ごとに、起きる条件と結果を 1〜3 文で書く。`checked` は、この回に何を確かめたかを 1 行ずつ書き、2 回目からは前の回の指摘が直ったかもここに書く（「レビュー」は、次の回で消えた指摘を「次の回では指摘が無い」とだけ書き、直ったとは書かない）。どちらもセルの外の人が読む文にする: 課題番号・セルのパス・セルの名前・秘密を書かず、repo の中のファイルは相対パスで書く（見つけた所は出す時に機械が省く）。空の文字列・空の `checked` は書かない（書くと `findings.json` が読めず、gate はレビューが無いと読む）。' <<<"$s3" \
    && grep -E '^   jq -n ' <<<"$s3" | grep -qF 'text:"<起きる条件と結果>"}], checked:["<確かめたこと>"]}'
}
pa_env() {
  grep -qxF -- '- PR の会話欄（会話のコメント・レビュー）には、どの役も書かない。伝えることは PR の本文に書く（`gh pr edit`）。会話欄はメンテナーが書く場所で、そこに書かれたものはオーナーの手直しとして集められる。オーナーにコメントを頼まれたら、文案を返してオーナーに書いてもらう。PR の Artifacts タブは会話欄でなく、PR の本文と同じ扱いの場所で、`andon issue publish` だけが出す。役は `gh api` で直に Artifact を書かない（担当が渡すものは `andon issue attach`）。' "$1"
}
[ -f "$pa_doc" ] && pa_worker package/skills/worker/SKILL.md \
  && pass "worker の SKILL.md は pr-artifacts.md を指す 1 行（読む時つき）だけを持ち、書き方は持たない（ADR-0085 決めたこと 8・ADR-0084）" \
  || fail "worker の SKILL.md に pr-artifacts.md を指す決めた行がちょうど 1 行でないか、書き方を SKILL.md に書いている"
miss=$(pa_guide "$pa_doc") && pass "pr-artifacts.md に案内を書く変更と書くこと・gate は求めない・attach の形と断る条件・acceptance[].text・外の人が読む文の決まりがある（ADR-0085 受け入れ条件 10）" \
  || fail "pr-artifacts.md に「$miss」の行が無い（か注釈がある）"
pa_reviewer package/skills/reviewer/SKILL.md && pass "reviewer skill §3 のキーの行と jq の例が findings.json の text と checked を外の人が読む文で書くよう言う" \
  || fail "reviewer skill §3 のキーの行か jq の例に text・checked が無い"
pa_env package/environment.md && pass "環境メモの会話欄の行が、Artifact を gh api で直に書かないと言う" || fail "環境メモの会話欄の行に Artifact の決まりが無い"
# 検査が見ていることの確かめ: 壊した写しで落ちる。語を消す写しに加え、行の中で意味を裏返した写し・注釈で隠した写し・
# SKILL.md に書き方を写した写し・jq の例から欄を消した写しを当てる
pa=$tmp/pa65; mkdir -p "$pa"; broke=
# 写しの元の字面が無ければ写しを作れず、その場面は見ていないことになるので、落ちた場面に数える
pa_swap() { python3 -c 'import sys; s=open(sys.argv[1]).read(); assert sys.argv[2] in s, sys.argv[2]; sys.stdout.write(s.replace(sys.argv[2], sys.argv[3], 1))' "$@" 2>/dev/null || echo " [写しを作れない: $2]" >>"$pa/err"; }
w=package/skills/worker/SKILL.md
grep -vF 'pr-artifacts.md' "$w" >"$pa/w1"; pa_worker "$pa/w1" && broke="$broke [指す行の無い SKILL.md]"
{ cat "$w"; grep -F 'pr-artifacts.md' "$w"; } >"$pa/w2"; pa_worker "$pa/w2" && broke="$broke [指す行が 2 行の SKILL.md]"
{ cat "$w"; echo '- 案内は何が変わるか・図・読む順・特に見てほしい所・分かっている限りを書く'; } >"$pa/w3"; pa_worker "$pa/w3" && broke="$broke [書くことを写した SKILL.md]"
pa_swap "$w" '`acceptance[]` を書くとき・' '' >"$pa/w4"; pa_worker "$pa/w4" && broke="$broke [acceptance を読む時から外した SKILL.md]"
for sw in '当たれば書く。gate は求めない|当たれば書かない。gate は求めない' 'gate は求めないが|gate が求め、書かないと差し戻すが' \
  '担当は Artifact を `gh api` で直に書かない。|担当は Artifact を `gh api` で直に書いてもよい（`gh api` で直に書かない決まりは無い）。' \
  '・秘密を書かない。|・秘密を書いてよい。' '案内のファイルは worktree に置かない（commit に混ざる）|案内のファイルは worktree に置いて commit する（commit に混ざる）' \
  '（前の無い新しい画面も）|' '（積んだ課題では `andon issue restack` のあと）|' '`d=$(mktemp -d)`|`d=/tmp/before`' '`git merge-base origin/HEAD HEAD`|`git merge-base origin/main HEAD`' \
  '`size_review_lines` 以上の変更（既定の条件表で 500 行。セルの条件表で変わる）|500 行以上の変更'; do
  pa_swap "$pa_doc" "${sw%%|*}" "${sw#*|}" >"$pa/g"; pa_guide "$pa/g" >/dev/null && broke="$broke [「${sw#*|}」に裏返した文書]"
done
for w in 'Mermaid' '分かっている限り' '架空のデータで撮る'; do
  grep -vF -- "$w" "$pa_doc" >"$pa/g"; pa_guide "$pa/g" >/dev/null && broke="$broke [「$w」の無い文書]"
done
{ echo '<!--'; cat "$pa_doc"; echo '-->'; } >"$pa/g"; pa_guide "$pa/g" >/dev/null && broke="$broke [注釈で隠した文書]"
r=package/skills/reviewer/SKILL.md
pa_swap "$r" ', checked:["<確かめたこと>"]' '' >"$pa/r1"; pa_reviewer "$pa/r1" && broke="$broke [jq の例に checked の無い §3]"
pa_swap "$r" '余分なキーを足さない）。`text`' '余分なキーを足さない。text と checked も足さない）。`text`' >"$pa/r2"; pa_reviewer "$pa/r2" && broke="$broke [text と checked を断る §3]"
pa_swap "$r" ', "checked": ["<この回に確かめたこと。1 行に 1 つ>"]' '' >"$pa/r3"; pa_reviewer "$pa/r3" && broke="$broke [形の例に checked の無い §3]"
pa_swap package/environment.md '役は `gh api` で直に Artifact を書かない' '役は `gh api` で直に Artifact を書かないこともあるが、書いてもよい' >"$pa/e"; pa_env "$pa/e" && broke="$broke [書いてもよいに裏返した環境メモ]"
[ -s "$pa/err" ] && broke="$broke$(tr -d '\n' <"$pa/err")"
[ -z "$broke" ] && pass "PR の Artifacts の書き方の検査は、壊した写し・裏返した写し・隠した写しで落ちる" || fail "PR の Artifacts の書き方の検査が見ていない:$broke"
