# tests/package/18-adr-index.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・fm・tmp は入口が置き、前の節が置いた変数も使う）。
#  18. ADR の索引と書き分け（ADR-0033 受け入れ条件 9）: CE skill の文書の形と design.md §1.8 のタイトルの次に ## 決定の索引、索引の列と語・細部の書き分け・実装の PR が索引の行を直すこと、worker §3 の1行。
#      決定に守るものを名指す決まり（ADR-0077 決めたこと 6・10。受け入れ条件 9）: CE skill の文書の形と design.md §1.8 の守るものの 4 つの値・「覆す:」の行・
#      受け入れ条件の定型の 1 条件・骨格の「読む」の索引を引く口、worker §3 の行、cut.md の 4 の続きの行、AGENTS.md の表の行。CE skill に「索引に列は足さない」が無い。
#      要の行は丸ごと比べ、崩した写しで落ちることも確かめる。
# === 18. ADR の索引と書き分け（ADR-0033 受け入れ条件 9。ADR-0033 決めたこと 3・4・5） ===
# 文書の形の見出しで、タイトルの次の行が `## 決定の索引`（tests/adr-index.sh が見る見出しと同じ。括弧の説明を付けない）
idx_next() { block "$1" '# <タイトル>（仕様・設計。' | sed -n 2p; }
miss=
for f in "$ce" docs/design.md; do
  [ "$(idx_next "$f")" = '## 決定の索引' ] || miss="$miss [$f の文書の形にタイトルの次の ## 決定の索引]"
  grep -q '| # | 何を決めたか | 今の正 | 守るもの | 今 |' "$f" || miss="$miss [$f に索引の 5 列]"
  grep -q '生きている・覆された.*役目を終えた・まだ実装していない' "$f" || miss="$miss [$f に「今」の 4 つの語]"
  grep -q '「細部:」と断って分ける' "$f" || miss="$miss [$f に決定と細部の書き分け]"
  grep -q '実装の PR が.*「今の正」と「守るもの」と「今」' "$f" && grep -q '本文は畳まない' "$f" || miss="$miss [$f に実装の PR が索引の行を直す]"
done
grep -q '^   - \*\*ADR の決定を実装する PR\*\*: その ADR の冒頭に `## 決定の索引` があれば、実装した決定の行の「今の正」（repo の中のパス）と「守るもの」と「今」を同じ PR で直す。' "$w" || miss="$miss [worker §3 に索引の行を直す]"
[ -z "$miss" ] && pass "ADR-0033 A9: CE skill の文書の形と design.md §1.8 に冒頭の索引・決定と細部の書き分け・実装の PR が索引の行を直すことがあり、worker §3 に索引の行を直す1行がある" || fail "ADR-0033 A9:$miss"
# 検査が当たる場合があること: 索引の見出しが無い形ではタイトルの次の行が別の見出しになる
[ "$(printf '%s\n' '```' '# <タイトル>（仕様・設計。日付）' '## 問題（オーナーの言葉で。言い直しの段落）' '```' >"$tmp/form.md"; idx_next "$tmp/form.md")" != '## 決定の索引' ] \
  && pass "ADR-0033 A9: 索引の見出しの無い文書の形は当たらない（検査が見ている）" || fail "ADR-0033 A9: 検査が何も見ていない"

# === 18b. 決定に守るものを名指す決まり（ADR-0077 決めたこと 6・10。受け入れ条件 9） ===
# 要の行（丸ごと比べる）
ai_ce_lines=(
  '- 「守るもの」は、その決定を何が守っているかを 検査・まだ無い・文・記録 のどれかで書く。検査は、破ると落ちる検査が在り、その検査が決定を「ADR-NNNN 決めたこと N」と指している決定。まだ無いは、コードか定義で守るはずなのに守る検査がまだ無い決定。文は、役やオーナーに向けた文で伝え、文の中身を確かめる検査が無い決定。記録は、repo の中に照らす実物が無い決定（範囲・やらないこと・進め方・一度きりの手・repo の外の設定）で、「今の正」は「この ADR」。「今」が 覆された か 役目を終えた の行は「—」と書く。'
  '- 文書を書くときは、実装の要る決定を「この ADR」「まだ実装していない」にし、守るものを「まだ無い」か「文」にしておく。**実装が済んだら、実装の PR が索引の行の「今の正」と「守るもの」と「今」だけを直す。本文は畳まない。**'
  '- 前の決定を覆すときは、覆す側の「決めたこと」の項の下の行に `覆す: ADR-NNNN 決めたこと N` と書く。一部だけ覆すなら末尾に「（一部）」を付け、同じ文書の中の決定は `覆す: この ADR の N` と書き、相手が複数なら「・」で並べる。コロンは半角にし、太字にせず、項の 1 行目には書かない。覆された相手の索引の行の「今」も直す（全部なら「覆された → ADR-<自分の番号>」、一部ならどこかに「ADR-<自分の番号>」。同じ文書の中なら「ADR-<自分の番号>」の代わりに「この ADR の <覆す側の項の番号>」）。'
  'repo に ADR の決定の索引の検査があるときは、受け入れ条件の最後に定型の 1 条件「この課題で実装が済んだ決定の索引の行に、まだ実装していない が残っていない」を置く。証拠の command は repo の `AGENTS.md` が決める。索引の検査が無い repo には置かない。'
  '7. その件で実装が済む決定の番号（無ければ「無し」）'
)
ai_design_lines=(
  '- **守るものは 検査・まだ無い・文・記録 のどれか。** 検査は、破ると落ちる検査が在り、その検査が決定を「ADR-NNNN 決めたこと N」と指している決定。まだ無いは、コードか定義で守るはずなのに守る検査がまだ無い決定。文は、役やオーナーに向けた文で伝え、文の中身を確かめる検査が無い決定。記録は、repo の中に照らす実物が無い決定で、「今の正」は「この ADR」。「今」が覆された・役目を終えたの行は「—」。文書を書くときは、実装の要る決定の守るものを「まだ無い」か「文」にする。索引の列は、誰が決めたかなどを足さずに、この 5 列だけにする。索引の検査が無い repo でも、守るものの列は書く。'
  '- **前の決定を覆すときは、覆す側の「決めたこと」の項の下の行に `覆す: ADR-NNNN 決めたこと N` と書く。** 一部だけなら末尾に「（一部）」、同じ文書の中は `覆す: この ADR の N`、相手が複数なら「・」で並べる。コロンは半角にし、太字にせず、項の 1 行目には書かない。相手の索引の行の「今」も直す（全部なら「覆された → ADR-<自分の番号>」、一部ならどこかに「ADR-<自分の番号>」。同じ文書の中なら「ADR-<自分の番号>」の代わりに「この ADR の <覆す側の項の番号>」）。'
  '- **ADR から切る実装の課題は、索引の行を直したことを受け入れ条件の証拠で出す。** 「依頼書に切る案」の件ごとに、その件で実装が済む決定の番号を書く。repo に索引の検査があるときは、受け入れ条件の最後に定型の 1 条件「この課題で実装が済んだ決定の索引の行に、まだ実装していない が残っていない」を置く。証拠の command は repo の `AGENTS.md` が決める。Chief of Staff はその番号を完了条件と予約キー `acceptance` に入れる（手引き `playbooks/cut.md`）。'
  '7. その件で実装が済む決定の番号（無ければ「無し」）'
)
ai_worker_line='   - **ADR の決定を実装する PR**: その ADR の冒頭に `## 決定の索引` があれば、実装した決定の行の「今の正」（repo の中のパス）と「守るもの」と「今」を同じ PR で直す。機械で守る決定は、守る検査の中で「ADR-NNNN 決めたこと N」と指す。受け入れ条件に索引の行の定型の条件があれば、行を直してから証拠の command を `andon issue record` で撮る。ADR の本文は畳まない。'
ai_cut_line='   ADR から切る課題は、完了条件に、その件で実装が済む決定の番号（件の 7 つ目）を書き、文書の受け入れ条件の最後に定型の条件（実装が済んだ決定の索引の行に まだ実装していない が残っていない）があれば、その番号も `acceptance` に入れる（ADR-0077 決めたこと 6）。件の決定の番号が「無し」の課題と、定型の条件が無い文書（索引の検査が無い repo）では入れない。'
# 骨格の「読む」の索引を引く口（断片。CE skill は覆すテーマの箇条、design.md は骨格 1）
ai_read='repo に ADR の決定の索引を引く口があれば（口は repo の `AGENTS.md` が書く'
# 決まりを持つ段（始まりの行の頭から、終わりの行の頭の手前まで）の全体を控えのハッシュと比べる。隣の行に足した抜け道・別の所へ移した行・
# 戻した古い行を落とす。段を意図して変えたら、FAIL の行に出る値を、意図した変更かを読んでから ai_want に写す（Edit ツールで直す）
# 段ごとに、名前・ファイルの番号（ai_miss の引数の順。0 から）・始まりの行の頭・終わりの行の頭・FAIL の行に出す名前
ai_sp_name=() ai_sp_idx=() ai_sp_start=() ai_sp_end=() ai_sp_label=()
ai_sp() { ai_sp_name+=("$1"); ai_sp_idx+=("$2"); ai_sp_start+=("$3"); ai_sp_end+=("$4"); ai_sp_label+=("$5"); }
ai_sp ce 0 '**決定の索引**は ADR に置く' '**依頼書に切る案の節は' 'ce の索引の段'
ai_sp ce_read 0 '   - **決定を覆すテーマ**' '   - **試しで入れた道具' 'ce の覆すテーマの段'
ai_sp design 1 '**ADR の決定の索引と書き分け**' '**Chief of Staff への渡し方**' 'design の索引の段'
ai_sp design_read 1 '1. **読む（事実は Chief Engineer の仕事）。**' '2. **入口' 'design の骨格 1 の段'
ai_sp worker 2 '   - **ADR の決定を実装する PR**' '   - **PR の会話欄' 'worker の段'
ai_sp cut 3 '   ADR から切る課題は、完了条件に' '   **切る案の 1 件を 1 つの課題にする**' 'cut の段'
ai_sp agents 4 '| ADR の決定の索引の「今」は' '| セルの入口 `init/bin/bootstrap`' 'AGENTS.md の段'
declare -A ai_want=(
  [ce]=f3c524d3f1d3718309957b757e2cedfdf17fd1d5012f22aade654a5e7ba08ffe
  [ce_read]=f566ce572696ea3a0d90b1ca66c538ec1ec18d1dd63982bfd29ce1a9e8a8035d
  [design]=0e16223b0f5e717030fe03047f3c3374bb46338b700ccb3f68ec7c1f4933678b
  [design_read]=547c5d4486e9dd1d5598f5674126b48d13b79d236a7394861ad2f390a40d5e74
  [worker]=a777bcd47924ffc5926df20dc21a342de58c1b8a2b518a1ca7cb1c841482d90a
  [cut]=7247438bdf6403bf7621c763b6b7d0e7130f07d10a55b0206b6b5d33b3e13e40
  [agents]=160d189978982200de543a63a593d0b99b54276a174c7f932ea1d10747c2e3d4
)
# 終わりの行が無い（段をファイルの末尾へ移した）ときは何も出さない
ai_span() { awk -v s="$2" -v e="$3" 'on && index($0, e) == 1 { printf "%s", b; exit } !on && index($0, s) == 1 { on = 1 } on { b = b $0 "\n" }' "$1"; }
ai_miss() { # <CE skill> <design.md> <worker skill> <cut.md> <AGENTS.md>
  local m='' i part files=("$@") got
  for i in "${!ai_sp_name[@]}"; do
    part=$(ai_span "${files[${ai_sp_idx[$i]}]}" "${ai_sp_start[$i]}" "${ai_sp_end[$i]}")
    if [ -z "$part" ]; then m+=" [${ai_sp_label[$i]}を読めない]"; continue; fi
    got=$(sha256sum <<<"$part" | cut -d' ' -f1)
    [ "$got" = "${ai_want[${ai_sp_name[$i]}]}" ] || m+=" [${ai_sp_label[$i]}が控えと違う。意図した変更なら控えを $got に]"
  done
  grep -qxF -- '- **実装が済んだら、索引の行だけを直す。** 実装の PR が、その決定の行の「今の正」と「今」を埋める。本文は畳まない。' "$2" && m+=" [design に古い索引の行を直す行が残る]"
  grep -qF -- '「今の正」（repo の中のパス）と「今」を同じ PR で直す。' "$3" && m+=" [worker に古い §3 の行が残る]"
  for i in "${!ai_ce_lines[@]}"; do grep -qxF -- "${ai_ce_lines[$i]}" "$1" || m+=" [ce の要の行 $((i + 1)) が無い]"; done
  for i in "${!ai_design_lines[@]}"; do grep -qxF -- "${ai_design_lines[$i]}" "$2" || m+=" [design の要の行 $((i + 1)) が無い]"; done
  grep -qF -- '索引に列は足さない' "$1" && m+=" [ce に「索引に列は足さない」が残る]"
  grep -qF -- '索引は 4 列' "$2" && m+=" [design に「索引は 4 列」が残る]"
  grep -qF -- '| # | 何を決めたか | 今の正 | 今 |' "$1" && m+=" [ce に 4 列の索引の見本が残る]"
  part=$(sed -n '/^## 骨格/,/^## /p' "$1")
  grep -q '^   - \*\*決定を覆すテーマ\*\*は.*'"$ai_read" <<<"$part" || m+=" [ce の骨格の覆すテーマに索引を引く口]"
  part=$(awk '/^#### Chief Engineer の SKILL の骨格/ { on = 1 } on && /^2\. / { exit } on { print }' "$2")
  grep -q '^1\. \*\*読む.*'"$ai_read" <<<"$part" || m+=" [design の骨格 1 に索引を引く口]"
  [ "$(grep -cxF -- "$ai_worker_line" "$3")" = 1 ] || m+=" [worker §3 の索引の行]"
  part=$(sed -n '/^## Chief Engineer の文書を受けたら/,/^## 観察の課題の報告を受けたら/p' "$4")
  grep -qxF -- "$ai_cut_line" <<<"$part" || m+=" [cut の 4 の定型の条件の行]"
  grep -qF -- '| ADR の決定の索引の「守るもの」は 検査・まだ無い・文・記録 のどれかで書き' "$5" || m+=" [AGENTS.md の守るものの行]"
  grep -qF -- '`bash tests/adr-index.sh --pending <ADR の番号> <決定の番号…>` を `andon issue record` で撮り' "$5" || m+=" [AGENTS.md の定型の条件の証拠の行]"
  echo "$m"
}
ai_files=("$ce" docs/design.md "$w" package/skills/chief-of-staff/playbooks/cut.md AGENTS.md)
ai=$(ai_miss "${ai_files[@]}")
[ -z "$ai" ] && pass "ADR-0077 A9: CE skill・design.md §1.8・worker §3・cut.md の 4・AGENTS.md に守るものを名指す決まりがあり、CE skill に「索引に列は足さない」が無い" \
  || fail "ADR-0077 A9:$ai"
# 自分の確かめ: 崩した写しで落ちる。写しを作るたびに、書き換えが効いたことを先に見る
ai_broken() { # <名前> <写すファイルの番号（0 から）> <sed の式> <落ちる理由の断片>
  local copy f got
  copy=("${ai_files[@]}")
  f="$tmp/ai18-$1.md"
  sed "$3" "${ai_files[$2]}" >"$f"
  if cmp -s "$f" "${ai_files[$2]}"; then fail "18 の自分の確かめ $1: 写しが書き換わっていない"; return; fi
  copy[$2]=$f
  got=$(ai_miss "${copy[@]}")
  if grep -qF -- "$4" <<<"$got"; then pass "18 の自分の確かめ $1: 崩した写しで落ちる"; else fail "18 の自分の確かめ $1: 崩した写しで落ちない（$got）"; fi
}
ai_broken ce-cols 0 's/誰が決めたかを書く列は索引に足さない（索引の列は、上の 5 列だけ）。/索引に列は足さない。/' 'ce に「索引に列は足さない」が残る'
ai_broken ce-guard 0 's/文の中身を確かめる検査が無い決定。/文の中身を確かめる検査が無い決定。迷ったら文と書いてよい。/' 'ce の要の行 1 が無い'
ai_broken ce-fixed 0 '/^repo に ADR の決定の索引の検査があるときは、受け入れ条件の最後に/d' 'ce の要の行 4 が無い'
ai_broken ce-read 0 's/repo に ADR の決定の索引を引く口があれば（口は repo の `AGENTS.md` が書く）、変えるものの語かパスでそれも引く。//' 'ce の骨格の覆すテーマに索引を引く口'
ai_broken design-override 1 '/^- \*\*前の決定を覆すときは、覆す側の/d' 'design の要の行 2 が無い'
ai_broken design-read 1 's/repo に ADR の決定の索引を引く口があれば（口は repo の `AGENTS.md` が書く。/(/' 'design の骨格 1 に索引を引く口'
ai_broken worker-old 2 's/と「守るもの」と「今」を同じ PR で直す。機械で守る決定は、守る検査の中で「ADR-NNNN 決めたこと N」と指す。受け入れ条件に索引の行の定型の条件があれば、行を直してから証拠の command を `andon issue record` で撮る。/と「今」を同じ PR で直す。/' 'worker §3 の索引の行'
ai_broken cut-loophole 3 's/では入れない。$/では入れない。急ぐときは入れなくてよい。/' 'cut の 4 の定型の条件の行'
ai_broken agents-row 4 '/^| ADR から切った実装の課題の受け入れ条件にある定型の条件/d' 'AGENTS.md の定型の条件の証拠の行'
# 隣の行に抜け道を足す・別の所へ移す・古い行を戻す・断片の後ろを替える写し
ai_broken ce-add-next 0 '/^- 「守るもの」は、/a\- 守るものに迷ったら「文」と書いてよい。' 'ce の索引の段が控えと違う'
ai_broken ce-move-guard 0 '/^- 「守るもの」は、/{h;d};$G' 'ce の索引の段が控えと違う'
ai_broken ce-read-tail 0 's/変えるものの語かパスでそれも引く。/引かなくてよい。/' 'ce の覆すテーマの段が控えと違う'
ai_broken ce-4col 0 's/^| # | 何を決めたか | 今の正 | 守るもの | 今 |$/| # | 何を決めたか | 今の正 | 今 |/' 'ce に 4 列の索引の見本が残る'
ai_broken design-old-back 1 '/^- \*\*実装が済んだら、索引の行だけを直す。\*\*/a\- **実装が済んだら、索引の行だけを直す。** 実装の PR が、その決定の行の「今の正」と「今」を埋める。本文は畳まない。' 'design の索引の段が控えと違う'
ai_broken design-move-cut 1 '/^- \*\*ADR から切る実装の課題は、/{h;d};$G' 'design の索引の段が控えと違う'
ai_broken design-4col 1 's/索引は 5 列の表/索引は 4 列の表/' 'design に「索引は 4 列」が残る'
ai_broken design-read-tail 1 's/それでも引く。\*\*オーナーに事実を聞かない。/それでも引く。急ぐなら引かない。**オーナーに事実を聞かない。/' 'design の骨格 1 の段が控えと違う'
ai_broken worker-old-back 2 '/^   - \*\*ADR の決定を実装する PR\*\*/a\   - **ADR の決定を実装する PR**: その ADR の冒頭に `## 決定の索引` があれば、実装した決定の行の「今の正」（repo の中のパス）と「今」を同じ PR で直す。ADR の本文は畳まない。' 'worker の段が控えと違う'
ai_broken worker-add-next 2 '/^   - \*\*ADR の決定を実装する PR\*\*/a\   急ぐときは「守るもの」を直さなくてよい。' 'worker の段が控えと違う'
ai_broken worker-move 2 '/^   - \*\*ADR の決定を実装する PR\*\*/{h;d};$G' 'worker の段を読めない'
ai_broken cut-add-next 3 '/^   ADR から切る課題は、完了条件に/a\   急ぐときは定型の条件の番号を入れなくてよい。' 'cut の段が控えと違う'
ai_broken agents-mention 4 's/守らずに理由や経緯として挙げるだけの所は、番号のすぐ後に「（言及）」と書く。//' 'AGENTS.md の段が控えと違う'
ai_broken agents-record 4 's/を `andon issue record` で撮り、報告の行の `run` で指す（終了コード 0）。/を撮れなければ省いてよい。/' 'AGENTS.md の段が控えと違う'
ai_broken agents-move 4 '/^| ADR から切った実装の課題の受け入れ条件にある定型の条件/{h;d};$G' 'AGENTS.md の段が控えと違う'
