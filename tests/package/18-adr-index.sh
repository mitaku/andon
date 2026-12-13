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
# 決まりを持つ段（始まりの行の頭から、終わりの行の頭の手前まで）を切り、決めた文がその段の中にあるかを見る。別の所へ移した行を落とす。
# 段の全体は控えと比べない（決まりにかかわらない行を変えるたびに写し直しを求める。tests/README.md）。段の中の決めた文の外の行に
# 足した抜け道は字面で見ず、レビューで見る。決めた文を変えたら、同じ PR で上の要の行と下の ai_need の文も同じに直す（Edit ツールで直す）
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
# 段の中にある決めた文: 段の名前・比べ方（x は行を丸ごと、F は行の中の文）・FAIL の行に出す番号・文
ai_nd_span=() ai_nd_how=() ai_nd_no=() ai_nd_text=()
ai_need() { ai_nd_span+=("$1"); ai_nd_how+=("$2"); ai_nd_no+=("$3"); ai_nd_text+=("$4"); }
ai_need ce x 1 "${ai_ce_lines[0]}"

ai_need ce x 2 "${ai_ce_lines[1]}"

ai_need ce x 3 "${ai_ce_lines[2]}"

ai_need ce x 4 "${ai_ce_lines[3]}"

ai_need ce_read F 1 'repo に ADR の決定の索引を引く口があれば（口は repo の `AGENTS.md` が書く）、変えるものの語かパスでそれも引く。モデルが何を写しているかは'

ai_need design x 1 "${ai_design_lines[0]}"

ai_need design x 2 "${ai_design_lines[1]}"

ai_need design x 3 "${ai_design_lines[2]}"

ai_need design_read F 1 'repo に ADR の決定の索引を引く口があれば（口は repo の `AGENTS.md` が書く。[ADR-0077](adr/0077-decisions-name-their-guards.md) 決めたこと 10）、それでも引く。**オーナーに事実を聞かない。'

ai_need worker x 1 "$ai_worker_line"

ai_need cut x 1 "$ai_cut_line"

# AGENTS.md の 3 つの行は「決まり」の欄を丸ごと比べる（欄の前後の「| 」「 | 」まで含め、欄の中に足した句を落とす。「守らせるもの」の欄は比べない）
ai_need agents F 1 '| ADR の決定の索引の「守るもの」は 検査・まだ無い・文・記録 のどれかで書き、「今」が覆された・役目を終えたの行は「—」と書く（一部が生きている行は、生きている部分について 4 つの値のどれかを書いてよい）。守るものが検査の決定は、守る検査のファイル（検査の置き場。`internal/gate/gate.go` の `CheckPlaces` に `model/` を足したもののうち Markdown でないもの）の中で「ADR-NNNN 決めたこと N」と指す。守らずに理由や経緯として挙げるだけの所は、番号のすぐ後に「（言及）」と書く。「（言及）」が外すのはすぐ前の 1 つ（並びの最後の番号か範囲）だけなので、並べた番号を全部外すなら番号ごとに書き分ける。 | '

ai_need agents F 5 '| ADR の決定の索引の「今」は「生きている」「覆された」「役目を終えた」「まだ実装していない」のどれかで始める。「今の正」の欄のバッククォートはパスとして読まれるので、パス以外をバッククォートで囲まない。 | '

ai_need agents F 6 '| ADR から切った実装の課題の受け入れ条件にある定型の条件（その課題で実装が済んだ決定の索引の行に、まだ実装していない が残っていない）の証拠は、索引の行を直して commit してから `bash tests/adr-index.sh --pending <ADR の番号> <決定の番号…>` を `andon issue record` で撮り、報告の行の `run` で指す（終了コード 0）。前の決定を覆すテーマで索引を引く口は `bash tests/adr-index.sh --find <語かパス>` で、守るものの数は `--guards` で出る。 | '

ai_need agents F 2 '守るものが検査の決定は、守る検査のファイル（検査の置き場。`internal/gate/gate.go` の `CheckPlaces` に `model/` を足したもののうち Markdown でないもの）の中で「ADR-NNNN 決めたこと N」と指す。'

ai_need agents F 3 '守らずに理由や経緯として挙げるだけの所は、番号のすぐ後に「（言及）」と書く。'

ai_need agents F 4 '`bash tests/adr-index.sh --pending <ADR の番号> <決定の番号…>` を `andon issue record` で撮り、報告の行の `run` で指す（終了コード 0）。'
# 終わりの行が無い（段をファイルの末尾へ移した）ときは何も出さない
ai_span() { awk -v s="$2" -v e="$3" 'on && index($0, e) == 1 { printf "%s", b; exit } !on && index($0, s) == 1 { on = 1 } on { b = b $0 "\n" }' "$1"; }
ai_miss() { # <CE skill> <design.md> <worker skill> <cut.md> <AGENTS.md>
  local m='' i j part files=("$@") ok
  for i in "${!ai_sp_name[@]}"; do
    part=$(ai_span "${files[${ai_sp_idx[$i]}]}" "${ai_sp_start[$i]}" "${ai_sp_end[$i]}")
    if [ -z "$part" ]; then m+=" [${ai_sp_label[$i]}を読めない]"; continue; fi
    for j in "${!ai_nd_span[@]}"; do
      [ "${ai_nd_span[$j]}" = "${ai_sp_name[$i]}" ] || continue
      if [ "${ai_nd_how[$j]}" = x ]; then ok=$(grep -cxF -- "${ai_nd_text[$j]}" <<<"$part"); else ok=$(grep -cF -- "${ai_nd_text[$j]}" <<<"$part"); fi
      [ "$ok" = 1 ] || m+=" [${ai_sp_label[$i]}に決めた文 ${ai_nd_no[$j]} が 1 つない]"
    done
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
# 別の所へ移す・古い行を戻す・決めた文の後ろを替える・決めた文を消す写し
ai_broken ce-move-guard 0 '/^- 「守るもの」は、/{h;d};$G' 'ce の索引の段に決めた文 1 が 1 つない'
ai_broken ce-twice-guard 0 '/^- 「守るもの」は、/p' 'ce の索引の段に決めた文 1 が 1 つない'
ai_broken ce-read-tail 0 's/変えるものの語かパスでそれも引く。/引かなくてよい。/' 'ce の覆すテーマの段に決めた文 1 が 1 つない'
ai_broken ce-4col 0 's/^| # | 何を決めたか | 今の正 | 守るもの | 今 |$/| # | 何を決めたか | 今の正 | 今 |/' 'ce に 4 列の索引の見本が残る'
ai_broken design-old-back 1 '/^- \*\*実装が済んだら、索引の行だけを直す。\*\*/a\- **実装が済んだら、索引の行だけを直す。** 実装の PR が、その決定の行の「今の正」と「今」を埋める。本文は畳まない。' 'design に古い索引の行を直す行が残る'
ai_broken design-move-cut 1 '/^- \*\*ADR から切る実装の課題は、/{h;d};$G' 'design の索引の段に決めた文 3 が 1 つない'
ai_broken design-4col 1 's/索引は 5 列の表/索引は 4 列の表/' 'design に「索引は 4 列」が残る'
ai_broken design-read-cut 1 's/、それでも引く。\*\*オーナーに事実を聞かない。/。**オーナーに事実を聞かない。/' 'design の骨格 1 の段に決めた文 1 が 1 つない'
ai_broken worker-old-back 2 '/^   - \*\*ADR の決定を実装する PR\*\*/a\   - **ADR の決定を実装する PR**: その ADR の冒頭に `## 決定の索引` があれば、実装した決定の行の「今の正」（repo の中のパス）と「今」を同じ PR で直す。ADR の本文は畳まない。' 'worker に古い §3 の行が残る'
ai_broken worker-move 2 '/^   - \*\*ADR の決定を実装する PR\*\*/{h;d};$G' 'worker の段を読めない'
ai_broken cut-tail 3 's/では入れない。$/では入れない。急ぐときは入れなくてよい。/' 'cut の段に決めた文 1 が 1 つない'
ai_broken agents-mention 4 's/守らずに理由や経緯として挙げるだけの所は、番号のすぐ後に「（言及）」と書く。//' 'AGENTS.md の段に決めた文 3 が 1 つない'
ai_broken agents-record 4 's/を `andon issue record` で撮り、報告の行の `run` で指す（終了コード 0）。/を撮れなければ省いてよい。/' 'AGENTS.md の段に決めた文 4 が 1 つない'
ai_broken agents-move 4 '/^| ADR から切った実装の課題の受け入れ条件にある定型の条件/{h;d};$G' 'AGENTS.md の段に決めた文 4 が 1 つない'
# 決めた文と同じ行の、決めた文のすぐ後ろに句を足す写し（行の中の文で比べる所も、後ろに続く文の頭まで比べる）
ai_broken design-read-tail 1 's/それでも引く。\*\*オーナーに事実を聞かない。/それでも引く。急ぐなら引かない。**オーナーに事実を聞かない。/' 'design の骨格 1 の段に決めた文 1 が 1 つない'
ai_broken ce-read-append 0 's/変えるものの語かパスでそれも引く。/&急ぐなら引かない。/' 'ce の覆すテーマの段に決めた文 1 が 1 つない'
ai_broken agents-guard-tail 4 's/のどれかを書いてよい）。/&迷ったら文でよい。/' 'AGENTS.md の段に決めた文 1 が 1 つない'
ai_broken agents-record-tail 4 's/で指す（終了コード 0）。/&撮れなければ省いてよい。/' 'AGENTS.md の段に決めた文 6 が 1 つない'
ai_broken agents-find-drop 4 's/前の決定を覆すテーマで索引を引く口は `bash tests\/adr-index.sh --find <語かパス>` で、//' 'AGENTS.md の段に決めた文 6 が 1 つない'
ai_broken agents-ima-row 4 's/^| ADR の決定の索引の「今」は「生きている」/| ADR の決定の索引の「今」はおおむね「生きている」/' 'AGENTS.md の段に決めた文 5 が 1 つない'
# 決めた文の外の言葉を変えた写しは通る（段の全体を控えと比べない）。段の中の決めた文の外の行に足した抜け道も字面では落ちず、レビューで見る
ai_kept() { # <名前> <写すファイルの番号（0 から）> <sed の式>
  local copy f got
  copy=("${ai_files[@]}")
  f="$tmp/ai18-kept-$1.md"
  sed "$3" "${ai_files[$2]}" >"$f"
  if cmp -s "$f" "${ai_files[$2]}"; then fail "18 の自分の確かめ $1: 写しが書き換わっていない"; return; fi
  copy[$2]=$f
  got=$(ai_miss "${copy[@]}")
  if [ -z "$got" ]; then pass "18 の自分の確かめ $1: 決めた文の外を変えた写しは通る"; else fail "18 の自分の確かめ $1: 決めた文の外を変えた写しで落ちる（$got）"; fi
}
ai_kept ce-other 0 's/^\(- `#` は「決めたこと」の番号と同じ並びにする。\)/\1（言い換えた）/'
ai_kept ce-read-other 0 's/「無い」と言い切る前に日本語の語でも探す。/「無い」と言い切る前に、日本語の語でも探す。/'
ai_kept design-other 1 's/^\(- \*\*冒頭に決定の索引を必ず置く。\*\*\)/\1（言い換えた）/'
ai_kept design-read-other 1 's/数回の読みで済むものは回さない。/数回で読めるものは回さない。/'
ai_kept agents-other 4 's/「今」が4つの語のどれでもないか、「今の正」のパスが repo に無いと落ちる。/「今」が4つの語のどれでもないとき、または「今の正」のパスが repo に無いときに落ちる。/'
