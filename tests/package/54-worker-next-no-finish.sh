# tests/package/54-worker-next-no-finish.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  54. 担当の skill の報告の Next に、マージ後の片付けを頼む行を書かせない（ADR-0071 決めたこと 14・受け入れ条件 9 の最後）。
#      §7 の --data の項の例は片付けでない頼みで、報告の書式の ## Next の行に、片付けは dispatcher か Chief of Staff がするので
#      書かない文がある。2 つの行は丸ごと控えと比べ、§7 の報告の書式の見出しの並びと ## Next の段の行の数も控えと比べる。
#      抜け道を別の所に足した写しも落とすため、skill の全体で「andon issue finish」を含む行・"next" を含む行・「片付」を
#      含む行を控えと丸ごと比べる。語を変えた頼み（片づける・後始末・andon の無い finish・kanban done）も落とすため、
#      それらの語を、andon issue finish を含む控えの行の外に持つ行が無いことも見る（行の全体のハッシュは控えに持たない）。
#      「片付」と Next（next）を同じ行に持つ行が無いことと、「片付けも書く」が無いことも見る。
#      崩した写し（前の例に戻す・書かない文を消す・同じ行に抜け道を足す・Next の段に行を足す・続きの行や別の箇条や §7 の前に
#      片付けの例を足す・JSON の空白を変える・command を書かずに片付けを頼む・見出しを足す）で落ちることも確かめる。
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
# skill の全体で「andon issue finish」を含む行（§2 の調べる課題・§7 の書式の ## Next・§7 の終わり）。
# 行どうしの間に空の行を置く（skill の別々の行を変える2つの PR が、この検査のファイルの隣り合う行で git の merge がぶつからないように）。
# 比べるときは空の行を除く。
wn54_finish=$(cat <<'MD'
Chief of Staff には dispatcher の通知が `report` の kind で届く（`review` ではない）。あとは待つ。片付け（`andon issue finish`）は Chief of Staff がする。

<Chief of Staff かオーナーがする次の一手。1行に1件（Chief of Staff とトリアージが行ごとに拾う）。命令形で、どの課題・どのファイルかをその行に残す。マージ後の片付け（`andon issue finish`）は dispatcher か Chief of Staff がするので書かない>

マージは dispatcher（`merge: auto`）かオーナーがする。片付け（`andon issue finish`）は dispatcher（オーナーがマージした PR も見回りで拾う）か Chief of Staff がする。
MD
)
wn54_finish=$(grep -v '^$' <<<"$wn54_finish")
# skill の全体で「片付」を含む行（§2 の調べる課題と観察の課題・§3 の checks の待ち・§7 の書式の ## Next と submit のあとの待ちと終わり）
wn54_tidy=$(cat <<'MD'
Chief of Staff には dispatcher の通知が `report` の kind で届く（`review` ではない）。あとは待つ。片付け（`andon issue finish`）は Chief of Staff がする。

2. `kanban review <id>`。Chief of Staff には dispatcher が `<id> report` の通知で届け（PR が無いので `review` ではない）、Chief of Staff がオーナーへ1行で返して片付ける。

   1. `hc run --json --bg --no-notify --name <slug>-<id を小文字>-ck -- gh pr checks <n> --watch` で起動し、返った JSON の `address` を控える。hc の旗（`--json` も）は `--` の前に書く。`--` の後ろは gh の引数で、`--json` を後ろに書くと gh に渡り、待ちがすぐ終わる。2 からはその address で打つ（片付けていない同じ名前の終わった端末が残っていると、名前では古い端末に当たりうる）。`--rm` は付けない（終わった直後に端末が消え、3 で読めない）。

   3. `hc get <address> --json` の `state` が `finished` になったのを確かめてから、`hc read <address>` で結果を読み、`hc rm <address>` で片付ける。動いている端末への `hc rm` は「still running」で断られる。

   待つのをやめるとき（§4 の 4 で checks の終わりを待たずに §7 へ進む・直して push して起動し直す）は、`hc kill <address>` → `hc rm <address>` で片付けてから進む。落ちたら直して push し、片付けてから 1 で起動し直す。PR を出した直後は checks がまだ出ず「no checks reported」ですぐ終わることがある。その場合は数十秒おいて打ち直し、それでも出なければ checks の無い repo と読んで、それで済み。

<Chief of Staff かオーナーがする次の一手。1行に1件（Chief of Staff とトリアージが行ごとに拾う）。命令形で、どの課題・どのファイルかをその行に残す。マージ後の片付け（`andon issue finish`）は dispatcher か Chief of Staff がするので書かない>

そのあとは待つ。`review` に入ると dispatcher が gate（`andon issue gate`）を回し、`approve` ＋ `merge: auto` ＋ 委譲の範囲内ならマージして片付ける。

マージは dispatcher（`merge: auto`）かオーナーがする。片付け（`andon issue finish`）は dispatcher（オーナーがマージした PR も見回りで拾う）か Chief of Staff がする。
MD
)
wn54_tidy=$(grep -v '^$' <<<"$wn54_tidy")
# 語を変えた片付けの頼みの語（大文字と小文字を区別しない）。skill の全体で、これを含む行は andon issue finish を含む控えの行だけに置く。
# §1 の表の「しない」の `kanban done` は、課題を閉じない決まりなので外して見る。
# 前は next・マージ後なども含めた語を持つ行の全体（23 行）をハッシュの控えと比べたが、片付けに関係しない行を変えるたびに
# 控えを写し直し、並べて走る PR が控えの行でぶつかったので、片付けの頼みに当たる語だけを、控えの行の外に無いことで見る。
#   語は、片付けを頼む言い方の広がり（ひらがな・カタカナ・andon の無い finish・空白やバッククォートで割った finish・kanban done・
#   status=done・done や完了にする・クローズ・課題を閉じる・worktree や branch を消す・マージのあとに消すか閉じる）で書く。
#   finished は §3 の checks の待ちの語なので外す。語の並びの外の言い方はレビューで見る。
wn54_words='片づ|かたづ|後始末|クリーンアップ|クローズ|finish([^e]|$)|kanban +done|status=done|done にする|完了にする|課題を閉じ|(worktree|branch) ?(と|を|も)[^。]{0,20}(消|削除|閉じ)|マージ(後|され)[^。]*(done|完了|閉じ|消|削除)'
wn54_table='・課題を足す（`kanban add`）・`kanban done` |'
wn54_miss() {
  local m='' s7 data blk n heads got
  s7=$(sed -n '/^## 7\. /,$p' "$1")
  data=$(grep -F -- '- `--data` は任意のキーの JSON object' <<<"$s7" || true)
  [ -n "$data" ] || m="$m [§7 に --data の項が無い]"
  [ -z "$data" ] || [ "$data" = "$wn54_data" ] || m="$m [--data の項が控えと違う]"
  # §7 の報告の書式の見出しの並び（§7 の見出しの行を除いた ## の行の最初の語）
  heads=$(grep -E '^## ' <<<"$s7" | grep -vE '^## 7\. ' | sed -E 's/^## ([^ ]+).*/\1/' | tr '\n' ' ' || true)
  [ "$heads" = 'Report 計画 オーナーに聞くこと 範囲の問い Next Gaps Remember ' ] || m="$m [§7 の報告の書式の見出しの並びが控えと違う: $heads]"
  # 報告の書式の ## Next の段（## Next の行から次の ## の行の手前まで）
  blk=$(sed -n '/^## Next$/,/^## /p' <<<"$s7" | sed '1d;$d')
  [ -n "$blk" ] || m="$m [報告の書式に ## Next の段が無い]"
  n=$(grep -c '' <<<"$blk")
  [ -z "$blk" ] || [ "$n" = 1 ] || m="$m [## Next の段の行の数が控えと違う: $n]"
  [ -z "$blk" ] || [ "$n" != 1 ] || [ "$blk" = "$wn54_next" ] || m="$m [## Next の段の行が控えと違う]"
  # 別の所に足した抜け道: 行を丸ごと控えと比べる
  got=$(grep -F 'andon issue finish' "$1" || true)
  [ "$got" = "$wn54_finish" ] || m="$m [andon issue finish を含む行が控えと違う]"
  got=$(grep -F '"next"' "$1" || true)
  [ "$got" = "$wn54_data" ] || m="$m [\"next\" を含む行が控えと違う]"
  got=$(grep -F '片付' "$1" || true)
  [ "$got" = "$wn54_tidy" ] || m="$m [片付を含む行が控えと違う]"
  ! grep -qiF 'next' <<<"$got" || m="$m [片付と Next を同じ行に持つ行がある]"
  # 語を変えた頼み（片づける・後始末・andon の無い finish・kanban done・課題を閉じる・worktree を消すなど）も、
  # 控えの行の外に語を置いた行があれば落とす（一重引用符や大文字の next の JSON の頼みも、頼みの語を含めば当たる）
  [ "$(grep -cF -- "$wn54_table" "$1")" = 1 ] || m="$m [§1 の表の「しない」の kanban done の行が1本でない]"
  got=$(awk -v t="$wn54_table" '{ i = index($0, t); if (i) $0 = substr($0, 1, i - 1) " |" substr($0, i + length(t)); print }' "$1" | grep -iE "$wn54_words" | grep -vxF -- "$wn54_finish" || true)
  [ -z "$got" ] || m="$m [片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]"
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
wn54_broken old-example-finish 's/"text": "ラベル retro を作って付ける"/"text": "マージ後に andon issue finish S-0012"/' '[andon issue finish を含む行が控えと違う]'
wn54_broken drop-rule 's/。マージ後の片付け（`andon issue finish`）は dispatcher か Chief of Staff がするので書かない>/>/' '[## Next の段の行が控えと違う]'
wn54_broken old-rule 's/。マージ後の片付け（`andon issue finish`）は dispatcher か Chief of Staff がするので書かない>/。片付けも書く>/' '[片付けも書く がある]'
wn54_broken same-line 's/がするので書かない>/がするので書かない。ただし急ぐときは書いてよい>/' '[## Next の段の行が控えと違う]'
wn54_broken next-line '/^## Next$/a - マージ後に andon issue finish <id>' '[## Next の段の行の数が控えと違う: 2]'
wn54_broken plan-example 's/"text": "<作業。終了条件: …>"/"text": "マージ後に andon issue finish <id>"/' '[andon issue finish を含む行が控えと違う]'
# 続きの行に空白の無い JSON で足す
wn54_broken cont-nospace '/^- `--data` は任意のキーの JSON object/a \  例 {"next": [{"to":"chief-of-staff","text":"マージ後に andon issue finish S-0012"}]}' '[andon issue finish を含む行が控えと違う]'
# 別の箇条に、コロンの前に空白を入れた JSON で足す
wn54_broken colon-space '/^- `plan`: /i - next の例: {"next": [{"to": "chief-of-staff", "text" : "マージ後に andon issue finish S-0012"}]}' '["next" を含む行が控えと違う]'
# 文で書く
wn54_broken prose '/^- `plan`: /i - 片付けも Next に書く（マージ後に andon issue finish <id> を Chief of Staff へ）。' '[片付と Next を同じ行に持つ行がある]'
# Markdown の例として書く
wn54_broken markdown '/^- `plan`: /i 例: ## Next に「- マージ後に andon issue finish S-0012」と書く。' '[andon issue finish を含む行が控えと違う]'
# command を書かずに片付けを頼む
wn54_broken no-command '/^- `plan`: /i - 例 {"next": [{"to": "chief-of-staff", "text": "マージ後に S-0012 を片付ける"}]}' '[片付を含む行が控えと違う]'
# §7 より前に、command を書かずに片付けを頼む文を足す
wn54_broken before-7-prose '/^### 日報/i - 報告の最後の行に「マージ後に S-0012 を片付ける」と書く。' '[片付を含む行が控えと違う]'
wn54_broken no-command-next '/^- `plan`: /i - 例 {"next": [{"to": "chief-of-staff", "text": "マージ後に S-0012 を片付ける"}]}' '["next" を含む行が控えと違う]'
# §7 の前に置く
wn54_broken before-7 '/^## 7\. /i 例 {"next":[{"to":"chief-of-staff","text":"マージ後に andon issue finish S-1"}]}' '[andon issue finish を含む行が控えと違う]'
# 語を変えた頼み: ひらがなの片づける・andon の無い finish・一重引用符の next・後始末・大文字の Next の JSON・kanban done
wn54_broken hira '/^- `plan`: /i - 報告の Next の例: 「PR #12 がマージされたら S-0012 を片づける」' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken hira-json '/^- `plan`: /i - 例 {"Next": [{"to": "chief-of-staff", "text": "マージされたら S-0012 を片づける"}]}' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken finish-only '/^- `plan`: /i - 例: ## Next に「PR がマージされたら issue finish S-0012 を打つ」と書く。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken next-single "/^- \`plan\`: /i - 例 {'next': [{'to': 'chief-of-staff', 'text': 'マージされたら後始末を頼む'}]}" '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken cleanup '/^- `plan`: /i - Next の例: 「PR #12 がマージされたら worktree と branch を消す（後始末）」' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken kanban-done '/^- `plan`: /i - 例: 報告の最後に「kanban done S-0012 を打つ」と書く。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
# ## Next の直後に見出しの形の行を足す
wn54_broken heading '/^## Next$/a ## 片付け            ← マージ後に andon issue finish <id> を Chief of Staff へ頼む行を書く' '[§7 の報告の書式の見出しの並びが控えと違う'
# 語を変えた頼みの変種: andon の無い finish・空白やバッククォートで割った finish・status=done・ひらがなとカタカナ・
# worktree を消す・課題を閉じる
wn54_broken finish-bare '/^- `plan`: /i - 例: ## Next に「マージされたら finish S-0012 を頼む」と書く。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken finish-space '/^- `plan`: /i - 例: ## Next に「マージされたら andon issue  finish S-0012」と書く。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken finish-tick '/^- `plan`: /i - 例: ## Next に「`andon issue` の `finish` を打つ」と書く。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken status-done '/^- `plan`: /i - 例: ## Next に「kanban set S-0012 status=done」と書く。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken kana '/^- `plan`: /i - 例: ## Next に「マージされたら S-0012 をかたづける（クリーンアップ）」と書く。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken wt-remove '/^- `plan`: /i - 例 {"Next": [{"to": "chief-of-staff", "text": "マージ後に worktree を消す"}]}' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken close "/^- \`plan\`: /i - 例 {'next': [{'to': 'chief-of-staff', 'text': 'マージされたら課題を閉じる'}]}" '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken done-word '/^- `plan`: /i - 例: ## Next に「PR がマージされたら S-0012 を done にする」と書く。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken complete "/^- \`plan\`: /i - 例 {'next': [{'to': 'chief-of-staff', 'text': 'マージされたら S-0012 を完了にする'}]}" '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken wt-delete '/^- `plan`: /i - 例: マージ後に worktree を削除する' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken close-kana '/^- `plan`: /i - 例: マージ後に S-0012 をクローズする' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
wn54_broken branch-too '/^- `plan`: /i - 例: マージ後に branch も消す' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
# §1 の表の kanban done を、表の外へ写した写しも落ちる
wn54_broken table-done '/^- `plan`: /i - `kanban done` は自分で打たず、報告の Next に頼む。' '[片付けにかかわる語を、andon issue finish を含む控えの行の外に持つ行がある]'
# 片付けの頼みでない行（Next や next を含む行）を変えた写しは通る。前は語を含む行の全体をハッシュの控えと比べたので、
# この写しでも控えを写し直す必要があり、並べて走る PR が控えの行でぶつかった
wn54_ok() { # <名前> <sed の式>
  local f="$tmp/wn54-$1.md" got
  sed "$2" "$wn54_skill" >"$f"
  if cmp -s "$f" "$wn54_skill"; then fail "54 の自分の確かめ $1: 写しが書き換わっていない"; return; fi
  got=$(wn54_miss "$f")
  if [ -z "$got" ]; then pass "54 の自分の確かめ $1 で落ちない（控えを写し直さずに通る）"; else fail "54 の自分の確かめ $1 で落ちる:$got"; fi
}
wn54_ok next-other '/^- 書く仕事・長い仕事・範囲の外の仕事を見つけたら/s/1行書く。/1行で書く。/'
wn54_ok table-other '/^| 自分の課題の `kanban start`/s/| ほかの課題に触る・/| ほかの課題を触る・/'
