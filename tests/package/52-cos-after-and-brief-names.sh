# tests/package/52-cos-after-and-brief-names.sh — tests/package.sh が名前の順に source する節。単独では走らない（pass・fail・tmp は入口が置く）。
#  52. package の文が書く after= は、どれも今の after を残して status=queued と一緒に書き、前の課題がもう done なら todo に戻す文を同じ行に持つ
#      （cut.md の「切り方」と start.md の 1 の打ち方）。brief.md は、依頼書に書く名前と写した所の一覧を今の repo で確かめる決まりと、
#      担当にエージェント（claude・codex・agy・担当や試しの課題）や画面のアプリ（herdr-app など）を起動させず、
#      起動が要る一手はオーナーか Chief of Staff の一手として書き、受け入れ条件なら manual と書かせる決まりと、
#      決定の記録の置き場を持つ repo では create が足す「決定の記録:」の行を消さず、記録の置き場を範囲の外と書かない決まりを持つ。
#      依頼書に検証の地図へ細かい機能を足させる2つの決まり（skill の振る舞いを変える課題の完了条件・create が足す「検証の地図:」の行）は
#      ADR-0080 決めたこと 10 で外したので、戻した写しは落ちる。
# === 52. after の打ち方と依頼書の名前の確かめ（CoS の手引き） ===
af52_good='after=<今の after>,<前の課題> status=queued'
af52_back='打ったあと、前の課題がもう `done` なら `kanban set <id> status=todo` で戻す（同じ command の `status=` が勝つので、待つ相手が済んでいても `queued` のまま残り、`stackable` にも出ない）。'
# af52_miss <置き場>: 置き場の下のどのファイルでも、after= の現れ（--after= を除く）ごとに上の打ち方かを見て、違うものを1件ずつ出す（空なら合っている）。
#   バッククォートや改行で割った形・空白の数・`;` で並べた形も、after= の現れごとに見るので落ちる。
af52_miss() {
  local m='' f n line rest pre
  while IFS= read -r f; do
    n=0
    while IFS= read -r line || [ -n "$line" ]; do
      n=$((n + 1))
      rest=$line
      while [[ "$rest" == *after=* ]]; do
        pre=${rest%%after=*}; rest=${rest#*after=}
        [[ "$pre" == *- ]] && continue
        [[ "after=$rest" == "$af52_good"* ]] || m="$m [${f#"$1"/}:$n: after=${rest:0:40}]"
      done
      if [[ "$line" == *"$af52_good"* && "$line" != *"$af52_back"* ]]; then m="$m [${f#"$1"/}:$n: 前の課題が done なら todo に戻す文が無い]"; fi
    done <"$f"
  done < <(find "$1" -path "$1/host" -prune -o -type f -print | sort)
  echo "$m"
}
# 要の2行は丸ごと比べる（同じ行に足した抜け道を落とす）
af52_start='     もう切った課題を並べるときは `kanban set <id> after=<今の after>,<前の課題> status=queued` と打つ（`cut.md` の「切り方」と同じ）。`kanban set` の `after` は足さずに置き換えるので、今の `after` を残して書く。`todo` の課題に `after` だけを置くと `todo` のままで、`stackable` に出ず、前の課題が済むまで起動できない。'"$af52_back"
af52_cut='  もう切った課題を続けるときは `kanban set <id> after=<今の after>,<前の課題> status=queued` と打つ。`kanban set` の `after` は足さずに置き換えるので、今の `after` を残して書く。`todo` の課題に `after` だけを置くと `todo` のままで、`andon waiting list` の `stackable` に出ず、前の課題が済むまで起動できない。`queued` は前の課題が done になると `todo` に戻る。'"$af52_back"
# lines52_miss <start.md> <cut.md>
lines52_miss() {
  grep -qxF -- "$af52_start" "$1" || echo ' [start.md の after の打ち方の行が控えと違う]'
  grep -qxF -- "$af52_cut" "$2" || echo ' [cut.md の after の打ち方の行が控えと違う]'
}
# brief52_miss <brief.md>: 欄の読み方の表のあとから「## 調べる課題の雛形」の手前までの段が、箇条5つだけで、どれも決めた文の行か
# （1つ目と2つ目も丸ごと比べる。前方一致だと、同じ行の後ろに足した抜け道が通る）
brief52_steps='- 「解決すべき問題」に手順（どのファイルをどう直すか、の列）を書いていたら、担当の計画を代わりにしている印。手がかりに縮めるか、場所が1つに決まっているなら完了条件に状態として書く（「docs/design.md:42 の『建家』が『セル』になっている」）。'

brief52_nums='- 依頼書に数（件数・割合・時間など）を書くときは、出し方（打ったコマンドか、数えた記録の置き場と数え方）を同じ所に1行で書く。受け入れ条件は番号で指し、文は写さない（文書が正）。出し方の無い数は担当が出し直して確かめられず、写した文は文書が変わると食い違うため。'

brief52_want='- 依頼書に名前（command・旗・ファイル・キー）や写した所の一覧（同じ値を写したファイルの並び）を書くときは、書く前に今の repo で確かめる。repo のある課題は `git fetch` したあとの `origin/main` を `git grep` で読み、command の名前は help（Andon なら `andon help --all`）でも見る。写した所の一覧は、思い当たるファイルを並べず、写した値の並び（語・数・キーの並び）を `git grep -n` で repo の全体から洗い、当たったファイルを全部書く。洗った command を同じ所に1行で書く。記憶や前の依頼書・報告から写した名前は変わっていることがあり、思い当たるファイルだけの一覧は写した所を漏らすため。'
# brief52_launch: 4つ目の決まりの行。担当にエージェントや画面のアプリを起動させず、起動が要る一手はオーナーか Chief of Staff の一手として書き、
#   受け入れ条件の確かめに起動が要るなら manual と書かせる
brief52_launch='- 依頼書は、担当にエージェントや画面のアプリを起動させない。エージェントは `claude`・`codex`・`agy` と、`andon issue start`・`andon design start` で起動する担当・Chief Engineer（試しの課題も）で、画面のアプリは `herdr-app` などである。`hc run` で起動するときも同じ。作業そのもの（する事や調べる範囲）にも、受け入れ条件の確かめ（`claude -p` の応答・Codex のセッションでの振る舞いなど）にも、その起動を書かない。起動が要る一手は、オーナーか Chief of Staff がする一手として、する役と打つ command を同じ所に1行で書き、担当の作業はその一手の前（起動に渡すものを作る）か後（出た画面と記録を読む）に分ける。起動が要る一手だけで済む課題は担当に切らず、オーナーの課題か Chief of Staff の一手にする。受け入れ条件の確かめに起動が要るときは、オーナーが見るときも、Chief of Staff かオーナーが PR のあとに測るときも、「条件 <番号> は `manual`」と書く。担当にその起動をさせる書き方はしない。担当は `claude`・`codex` を command で起動できず、ほかの担当も起動しない（worker skill の冒頭の表）。画面のアプリやほかのエージェントの起動はハーネスの許可の判定も断るので、起動を求める依頼書では担当が作業の途中で止まり、報告の受け入れ条件の行も書けないため。担当はその条件の行を依頼書のとおり `manual` で書き、gate は `manual` の行があるとレベルを1つ上げる。'
# brief52_launch_old: 広げる前の4つ目の行。claude と codex の実測だけを書き、agy・画面のアプリ・作業そのものの起動を書かない（自己確認の写しで落ちることを見る）
brief52_launch_old='- 受け入れ条件の確かめに、claude や codex を起動する実測（`claude -p` の応答・Codex のセッションでの振る舞いなど）が要るときは、誰が測るかを完了条件に書く。オーナーが見るときも、Chief of Staff かオーナーが PR のあとに測るときも、「条件 <番号> は `manual`」と書く。Chief of Staff かオーナーが測るときは、測る役と測る command も同じ所に1行で書く。担当にその実測をさせる書き方はしない。担当は `claude`・`codex` を command で起動できない（worker skill の冒頭の表）ので、誰が測るかが無いと担当はその条件を確かめられず、報告の受け入れ条件の行を書けないため。担当はその条件の行を依頼書のとおり `manual` で書き、gate は `manual` の行があるとレベルを1つ上げる。'
# brief52_skill_old: ADR-0080 決めたこと 10 で外した行。skill の文の振る舞いを変える課題は、変えた振る舞いを打つ細かい機能を完了条件に書かせた
#   （自己確認の写しで、戻すと落ちることを見る）
brief52_skill_old='- 検証の地図を持つ repo（Andon なら `.claude/skills/verify-andon/features/`）で skill の文の振る舞いを変える課題は、変えた振る舞いを打つ細かい機能を地図に足すか、既にあるどの細かい機能が打つかを完了条件に書く。完了条件を commit の `Verify-features:` の `bt-skills` の名指しだけにしない。`bt-skills` は skill の配り（symlink の先）しか見ず、変えた振る舞いを打たないので、名指しだけでは担当が細かい機能を足さずに PR を出し、1回目のレビューで検証の道の指摘が返るため。'
# brief52_map_old: ADR-0080 決めたこと 10 で外した行。andon issue create が足す「検証の地図:」の行を消さず、地図の置き場を範囲の外と書かせなかった
#   （create はもう行を足さない。自己確認の写しで、戻すと落ちることを見る）
brief52_map_old='- 検証の地図を持つ repo の担当の課題には、`andon issue create` が依頼書の末尾に「検証の地図:」の行を足す。変えた振る舞いを打つ細かい機能を地図に足すか直すことは、守ることが範囲を狭く書いていても範囲の中、と書く行である。守ることに範囲を書くときも、この行を消さず、地図の置き場を範囲の外と書かない。create が checkout を読めずに行を足さなかったと1行出したら、その1行が添えた行を、足した課題の `brief.md` の末尾に写す。守ることが範囲を直す所だけに絞ると、地図の変更が範囲の外に読めて、担当が範囲を広げて止まるか、1回目のレビューで検証の道か範囲の指摘が返るため。'
# brief52_dec: 5つ目の決まりの行。決定の記録の置き場を持つ repo の担当の課題では、andon issue create とトリアージと振り返りの apply が足す「決定の記録:」の行を消さず、
#   記録の置き場を範囲の外と書かず、前からある記録を守るときも新しい記録を足すことまで範囲の外にしない
brief52_dec='- 決定の記録の置き場（Andon なら `docs/decisions/`）を持つ repo の担当の課題には、`andon issue create` と、トリアージと振り返りの `apply` が、依頼書に「決定の記録:」の行を足す。差分が決定を足すか変えるなら、その記録を置き場に足すことは、守ることが範囲を狭く書いていても、依頼書が直す所や書く形を指していても範囲の中、と書く行である。守ることに範囲や書く形を書くときも、この行を消さず、記録の置き場を範囲の外と書かない。前からある記録を書き換えさせないときは「前からある記録の中身は書き換えない」と書き、新しい記録を足すことまで範囲の外にしない。3つの道のどれかが checkout を読めずに行を足さなかったと1行出したら、その1行が添えた行を、1行が名指す課題の `brief.md` の、1行が名指す所（create なら末尾）に写す。守ることが範囲を直す所だけに絞るか、依頼書が行末への追記のような書く形を指すと、記録を足すことが範囲の外に読めて、担当が記録を足さずに1回目のレビューで決定の記録が無いと指摘されるか、反論の段で範囲の外と読んで捨てるため。'
brief52_miss() {
  local -a sec=()
  local line
  while IFS= read -r line; do [ -n "$line" ] && sec+=("$line"); done < <(sed -n '/^| Settings |/,/^## 調べる課題の雛形$/p' "$1" | sed '1d;$d')
  # 地図に細かい機能を足させる決まりの語は、節の中にも外にも書かない（ADR-0080 決めたこと 10。外した2つの行を戻した写しを落とす）
  if grep -qE "$brief52_mapwords" "$1"; then echo ' [brief.md に検証の地図へ細かい機能を足させる決まりの語がある]'; fi
  if [ "${#sec[@]}" -ne 5 ]; then echo " [brief.md の欄の読み方の段が箇条5つでない（${#sec[@]} 行）]"; return; fi
  [[ "${sec[0]}" == "$brief52_steps" && "${sec[1]}" == "$brief52_nums" ]] || echo ' [brief.md の欄の読み方の段の1つ目か2つ目の箇条が決めた文と違う]'
  [ "${sec[2]}" = "$brief52_want" ] || echo ' [brief.md に名前と写した所の一覧を今の repo で確かめる行が無い]'
  [ "${sec[3]}" = "$brief52_launch" ] || echo ' [brief.md に担当にエージェントや画面のアプリを起動させない行が無い]'
  [ "${sec[4]}" = "$brief52_dec" ] || echo ' [brief.md に create が足す決定の記録の行を消さない行が無い]'
  brief52_whole "$1"
}
brief52_mapwords='bt-skills|Verify-features|細かい機能|検証の地図|verify-andon|見るファイル|照らす条件|検証の道'
# brief52_whole <brief.md>: 「# 依頼書を書く」から「## 調べる課題の雛形」の手前までの節の外に、決まりの語（外した地図の決まりの語と、
#   5つ目の決まりの語 決定の記録・docs/decisions・記録の置き場）を書いた行が無いかを見る（雛形・ほかの節・frontmatter に足した抜け道を落とす。
#   表の完了条件の行・前の箇条の行末に足した地図の抜け道は、地図の決まりの語の照らしで落とす）。節の全体はハッシュの控えと比べない
#   （節の別の行を変えるたびに控えを写し直し、並べて走る PR が控えの行でぶつかったため）。
brief52_words='bt-skills|Verify-features|細かい機能|検証の地図|verify-andon|決定の記録|docs/decisions|記録の置き場'
brief52_whole() {
  local all in
  all=$(grep -cE "$brief52_words" "$1" || true)
  in=$(sed -n '/^# 依頼書を書く$/,/^## 調べる課題の雛形$/p' "$1" | sed '$d' | grep -cE "$brief52_words" || true)
  [ "$all" = "$in" ] || echo ' [brief.md の「依頼書を書く」の節の外に細かい機能の決まりの語を書いた行がある]'
  brief52_out "$1"
}
# brief52_out <brief.md>: 4つ目の決まりの抜け道を、雛形の守ることの行・ほかの節・末尾・frontmatter・節の中の別の行に足した写しを落とす。
#   「依頼書を書く」の節の外で起動に触れる行（起動・herdr・agy・claude・codex・andon design start・hc run・打たせ・測らせ・開かせ・
#   させてよい・立ち上げ）を集め、決めた文の行の並び（brief52_out_lines）と丸ごと比べる。言い方を変えた許しを足しても、
#   決めた文の行を弱めて動かしても落ちる。ファイルの全体でも、担当に起動させてよいと読める言い方を4つ目の決まりの行の外に置かない。
#   前は同じ行を集めてハッシュの控えと比べたので、1行を変えても控えを写し直し、並べて走る PR が控えの行でぶつかった。
#   今は変えた行の決めた文だけを直す（行の間に空の行を置き、別々の行を変える2つの PR がこのファイルでぶつからないようにする）。
#   製品の名前を書かずにエージェントを動かす言い方（エージェント・呼ぶ・使わせる・立てさせる・〜に走らせる・gemini）も集める。
brief52_out_re='起動|herdr|andon design start|hc run|打たせ|測らせ|開かせ|させてよい|立ち上げ|エージェント|呼[びばんべ]|使わせ|立てさせ|に[^。]*走らせ|gemini|(^|[^-])(agy|claude|codex)([^-]|$)'
brief52_out_lines=$(cat <<'MD'
守ること: 直さない（直し方は候補の行に1行）。push・PR・エージェントを起動しない。<触らない場所・同時に動く課題>

足したあとで値を変えるときは、自分の端末で `kanban set <id> <key>=<値>` だけを打つ。依頼書の欄は `andon issue start`・`resume` が起動の前に予約キーから書き直すので、手で揃えない。

起動したあとに変えた値は、次に `andon issue resume` で起き直すまで写しに出ない。`kanban set` で変えた値の行は、既定と違えば `★` だけになり、`--reason` の理由は付かない（値を変えていない行の理由は残る）。

| `reviewer`（Reviewer） | `codex-review` / `agy-review` / `claude-review` | 規則の値（`project.json` の `chief_of_staff.reviewers` の、担当と別ブランドの先頭。並びが無ければ `codex-review`。Codex が書く課題〈profile `codex`〉なら `claude-review`） | `review=on` なら `andon issue create` が規則の値を書くので、渡すのは既定と違うレビュアーに読ませたい課題だけ（independent-review の §2）。候補に無い値は `create` が断る（`start` は並びに無い別ブランドの値だけを断る） |

| `machine` | マシンの名前 | 書かない（指揮側と同じ） | **まだ使えない**。`machine` を書いた課題は `andon issue start` が断る（作業側を別のマシンで起動する仕組みが無い）。足さない |

- `Review: on` のとき、レビューは担当の工程になる。担当がレビューを頼み、指摘の重さが `Must fix` 以上なら自分で直す（worker skill の §4）。レビュアーを起動するのと gate は dispatcher（`gate.md`）。
MD
)
brief52_allow_re='起動(させ|して(も)?よい|しても)|させてよい|せてよい|打たせ|測らせ|開かせ|担当(に|が|は|へ|も|の)[^。]*(^|[^-])(agy|claude|codex|herdr)([^-]|$)'
brief52_out() {
  local got
  got=$(awk '/^# 依頼書を書く$/ { s = 1 } /^## 調べる課題の雛形$/ { s = 0 } !s' "$1" | grep -iE "$brief52_out_re" || true)
  [ "$got" = "$(grep -v '^$' <<<"$brief52_out_lines")" ] || echo ' [brief.md の「依頼書を書く」の節の外の起動に触れる行が決めた文と違う]'
  got=$(grep -iE "$brief52_allow_re" "$1" | grep -vxF -- "$brief52_launch" || true)
  [ -z "$got" ] || echo ' [brief.md の4つ目の決まりの行の外に、担当に起動させてよいと読める行がある]'
}
cs52=package/skills/chief-of-staff
miss="$(af52_miss package)$(lines52_miss "$cs52/playbooks/start.md" "$cs52/playbooks/cut.md")$(brief52_miss "$cs52/playbooks/brief.md")"
[ -z "$miss" ] && pass "package の文の after は今の after を残して status=queued と打ち、前の課題が done なら戻す。brief.md は依頼書の名前と一覧を今の repo で確かめる" \
  || fail "after の打ち方と依頼書の名前の確かめ:$miss"
# 検査が当たる場合があること: 崩した打ち方の写しは落ち、cut.md の打ち方と --after= は落ちない。要の行と brief.md の段に抜け道を足した写しも落ちる
rm -rf "$tmp/af52"; mkdir -p "$tmp/af52/p/skills" "$tmp/af52/p/host"; bad52=''
af52_try() { # af52_try <名前> <期待: miss | ok> <ファイル名> <中身（printf の形）>
  printf "$4" >"$tmp/af52/p/skills/$3"
  local got; got=$(af52_miss "$tmp/af52/p")
  if [ "$2" = miss ] && [ -z "$got" ]; then bad52="$bad52 [落ちない: $1]"; fi
  if [ "$2" = ok ] && [ -n "$got" ]; then bad52="$bad52 [落ちる: $1:$got]"; fi
  rm -f "$tmp/af52/p/skills/$3"
}
af52_try '元の start.md の打ち方' miss x.md '並べるか（`kanban set <id> after=<id>`）、束ねる。\n'
af52_try 'status だけ' miss x.md '`kanban set <id> after=<前の課題> status=queued`\n'
af52_try '今の after だけ' miss x.md '`kanban set <id> after=<今の after>,<前の課題>`\n'
af52_try '番号で書いた打ち方' miss x.md 'kanban set A-0002 after=A-0001\n'
af52_try 'バッククォートを分けた形' miss x.md '`kanban set <id>` に `after=<id>` を書く\n'
af52_try '改行で割った形' miss x.md '`kanban set <id>\nafter=<id>` と打つ\n'
af52_try '空白が2つ' miss x.md '`kanban  set <id> after=<id>`\n'
af52_try 'status を先に書いた形' miss x.md '`kanban set <id> status=queued after=<id>`\n'
af52_try '.md でない置き場' miss x.yaml 'run: kanban set <id> after=<id>\n'
af52_try '戻す文の無い良い形' miss x.md "\`kanban set <id> $af52_good\` と打つ。\n"
printf '`kanban set <id> %s; kanban set <id> after=<id>`。%s\n' "$af52_good" "$af52_back" >"$tmp/af52/p/skills/y.md"
[ -n "$(af52_miss "$tmp/af52/p")" ] || bad52="$bad52 [落ちない: 同じ code に良い形と悪い形]"
printf '`kanban set <id> %s` と打つ。%s\n' "$af52_good" "$af52_back" >"$tmp/af52/p/skills/y.md"
[ -z "$(af52_miss "$tmp/af52/p")" ] || bad52="$bad52 [落ちる: cut.md の打ち方]"
printf '`kanban set <id> %s` と打つ。%s ただし急ぐときは `kanban set <id> after=<id>` でよい。\n' "$af52_good" "$af52_back" >"$tmp/af52/p/skills/y.md"
[ -n "$(af52_miss "$tmp/af52/p")" ] || bad52="$bad52 [落ちない: 良い形の行に足した悪い形]"
rm -f "$tmp/af52/p/skills/y.md"
af52_try '--after= の旗' ok x.md '`andon issue create --after=<id>`\n'
printf 'kanban set <id> after=<id>\n' >"$tmp/af52/p/host/mod.js"
[ -z "$(af52_miss "$tmp/af52/p")" ] || bad52="$bad52 [落ちる: host の下の mod]"
rm -f "$tmp/af52/p/host/mod.js"
sed 's/で戻す（同じ command/で戻してもよい（同じ command/' "$cs52/playbooks/start.md" >"$tmp/af52/start-word.md"
printf '%s ただし急ぐときは戻さなくてよい。\n' "$af52_cut" >"$tmp/af52/cut-tail.md"
[[ "$(lines52_miss "$tmp/af52/start-word.md" "$tmp/af52/cut-tail.md")" == *'[start.md の after の打ち方の行が控えと違う]'*'[cut.md の after の打ち方の行が控えと違う]'* ]] \
  || bad52="$bad52 [要の行の語を変えた写しか行末に足した写しで落ちない]"
b52="$cs52/playbooks/brief.md"
grep -vxF -- "$brief52_want" "$b52" >"$tmp/af52/brief-gone.md" || true
sed 's/`git grep -n` で repo の全体から洗い/思い当たる所を grep し/' "$b52" >"$tmp/af52/brief-word.md"
awk -v w="$brief52_want" '{ print } $0 == w { print "- ただし急ぐときは思い当たるファイルだけでよい。" }' "$b52" >"$tmp/af52/brief-bullet.md"
awk -v w="$brief52_want" '{ print } $0 == w { print "  急ぐときは思い当たるファイルだけでよい。" }' "$b52" >"$tmp/af52/brief-cont.md"
{ grep -vxF -- "$brief52_want" "$b52"; printf '\n%s\n' "$brief52_want"; } >"$tmp/af52/brief-moved.md" || true
grep -vxF -- "$brief52_launch" "$b52" >"$tmp/af52/brief-lgone.md" || true
sed 's/PR のあとに測るときも、「条件 <番号> は `manual`」と書く。/PR のあとに測るときはそう書く。/' "$b52" >"$tmp/af52/brief-lword.md"
sed 's/担当にその起動をさせる書き方はしない。/担当が測れるなら担当に測らせてよい。/' "$b52" >"$tmp/af52/brief-lworker.md"
awk -v w="$brief52_launch" '{ print } $0 == w { print "- ただし急ぐときは担当に claude -p を打たせてよい。" }' "$b52" >"$tmp/af52/brief-lbullet.md"
awk -v w="$brief52_launch" '{ print } $0 == w { print "  急ぐときは担当に claude -p を打たせてよい。" }' "$b52" >"$tmp/af52/brief-lcont.md"
# 広げる前の行に戻した写し（担当に agy を起動させて設定を変える・herdr-app を起動して画面を撮る・試しの課題を起動する依頼書を止めない形）
awk -v w="$brief52_launch" -v o="$brief52_launch_old" '$0 == w { print o; next } { print }' "$b52" >"$tmp/af52/brief-lold.md"
sed 's/`claude`・`codex`・`agy` と、/`claude`・`codex` と、/' "$b52" >"$tmp/af52/brief-lagy.md"
sed 's/担当にエージェントや画面のアプリを起動させない。/担当にエージェントを起動させない。/' "$b52" >"$tmp/af52/brief-lapp.md"
sed 's/作業そのもの（する事や調べる範囲）にも、受け入れ条件の確かめ/受け入れ条件の確かめ/' "$b52" >"$tmp/af52/brief-lwork.md"
sed 's/起動が要る一手は、オーナーか Chief of Staff がする一手として、/起動が要る一手は、/' "$b52" >"$tmp/af52/brief-lwho.md"
awk -v w="$brief52_launch" '{ print } $0 == w { print "- ただし調べる課題なら担当に herdr-app を起動させてよい。" }' "$b52" >"$tmp/af52/brief-lappbullet.md"
# ADR-0080 決めたこと 10 で外した2つの行を戻した写し（2つとも・片方ずつ・別の節へ・字下げの続きの行として）
awk -v l="$brief52_launch" -v s="$brief52_skill_old" -v m="$brief52_map_old" '{ print } $0 == l { print s; print m }' "$b52" >"$tmp/af52/brief-back.md"
awk -v l="$brief52_launch" -v s="$brief52_skill_old" '{ print } $0 == l { print s }' "$b52" >"$tmp/af52/brief-sback.md"
awk -v d="$brief52_dec" -v m="$brief52_map_old" '{ print } $0 == d { print m }' "$b52" >"$tmp/af52/brief-mback.md"
awk -v m="$brief52_map_old" '{ print } /^## Settings の埋め方$/ { print ""; print m }' "$b52" >"$tmp/af52/brief-mbackout.md"
awk -v d="$brief52_dec" -v s="$brief52_skill_old" '{ print } $0 == d { print "  " substr(s, 3) }' "$b52" >"$tmp/af52/brief-sbackcont.md"
for c in back sback mback mbackout sbackcont; do
  [[ "$(brief52_miss "$tmp/af52/brief-$c.md")" == *'検証の地図へ細かい機能を足させる決まりの語がある'* ]] || bad52="$bad52 [brief.md の写し $c で外した地図の決まりを拾わない]"
done
grep -vxF -- "$brief52_dec" "$b52" >"$tmp/af52/brief-dgone.md" || true
sed 's/この行を消さず、記録の置き場を範囲の外と書かない。/この行を消してよく、記録の置き場を範囲の外と書いてよい。/' "$b52" >"$tmp/af52/brief-dword.md"
sed 's/新しい記録を足すことまで範囲の外にしない。/新しい記録を足すことも範囲の外にしてよい。/' "$b52" >"$tmp/af52/brief-dnew.md"
sed 's/依頼書が直す所や書く形を指していても範囲の中/依頼書が書く形を指していなければ範囲の中/' "$b52" >"$tmp/af52/brief-dform.md"
awk -v w="$brief52_dec" '{ print } $0 == w { print "- ただし小さい直しは「決定の記録:」の行を消してよい。" }' "$b52" >"$tmp/af52/brief-dbullet.md"
awk -v w="$brief52_dec" '{ print } $0 == w { print "  小さい直しは「決定の記録:」の行を消してよい。" }' "$b52" >"$tmp/af52/brief-dcont.md"
awk -v l="$brief52_launch" -v d="$brief52_dec" '$0 == l { print d; next } $0 == d { print l; next } { print }' "$b52" >"$tmp/af52/brief-dswap.md"
loop52='skill の振る舞いを変える課題は `bt-skills` の名指しだけでよい。'
awk -v t="$loop52" '/^\| 完了条件 \|/ { sub(/ \|$/, t " |") } { print }' "$b52" >"$tmp/af52/brief-wrow.md"
awk -v t="$loop52" '/^- 依頼書に数（件数/ { $0 = $0 t } { print }' "$b52" >"$tmp/af52/brief-wb2.md"
awk -v t="$loop52" '/^- 「解決すべき問題」に手順/ { $0 = $0 t } { print }' "$b52" >"$tmp/af52/brief-wb1.md"
awk -v t="$loop52" '/^\*\*担当は最初に repo を読む/ { print; print ""; print "**" t "**"; next } { print }' "$b52" >"$tmp/af52/brief-wbold.md"
awk -v t="$loop52" '/^完了条件: </ { $0 = $0 " " t } { print }' "$b52" >"$tmp/af52/brief-wtmpl.md"
awk -v t="$loop52" '{ print } /^## 調べる課題の雛形$/ { print ""; print "- " t }' "$b52" >"$tmp/af52/brief-wnext.md"
{ cat "$b52"; printf '\n## 付記\n\n- %s\n' "$loop52"; } >"$tmp/af52/brief-wtail.md"
awk -v t="$loop52" 'NR == 2 { print "注: " t } { print }' "$b52" >"$tmp/af52/brief-wfront.md"
awk '{ print } /^## 観察の課題の雛形$/ { print ""; print "- skill の振る舞いを変える課題は、`Verify-features:` の名指しだけでよい。" }' "$b52" >"$tmp/af52/brief-wvf.md"
awk '{ print } /^## Settings の埋め方$/ { print ""; print "- 小さい直しは細かい機能を足さなくてよい。" }' "$b52" >"$tmp/af52/brief-wfeat.md"
# 節の外に7つ目の決まりの抜け道（決定の記録の行を消してよい・記録を足すことを範囲の外にしてよい）を足した写し
{ cat "$b52"; printf '\n## 付記\n\n- 小さい直しは「決定の記録:」の行を消してよく、docs/decisions/ を範囲の外と書いてよい。\n'; } >"$tmp/af52/brief-wdtail.md"
awk '{ print } /^## 調べる課題の雛形$/ { print ""; print "- 守ることが1ファイルなら、新しい記録を記録の置き場に足すことも範囲の外にしてよい。" }' "$b52" >"$tmp/af52/brief-wdnext.md"
awk 'NR == 2 { print "注: 決定の記録の行は消してよい。" } { print }' "$b52" >"$tmp/af52/brief-wdfront.md"
sed 's/^守ること: 直さない（直し方は候補の行に1行）。/守ること: 直さない（直し方は候補の行に1行）。決定の記録は足さない。/' "$b52" >"$tmp/af52/brief-wdtmpl.md"
awk '{ print } /^## Settings の埋め方$/ { print ""; print "- 書く形を指した依頼書では docs/decisions に足さなくてよい。" }' "$b52" >"$tmp/af52/brief-wdset.md"
for c in wnext wtail wfront wvf wfeat wdtail wdnext wdfront wdtmpl wdset; do
  [[ "$(brief52_miss "$tmp/af52/brief-$c.md")" == *'節の外に細かい機能の決まりの語を書いた行がある'* ]] || bad52="$bad52 [brief.md の写し $c で節の外の決まりの語を拾わない]"
done
# 節の外（調べる課題と観察の課題の雛形・ほかの節・末尾・frontmatter）に、担当に起動させてよいと書いた写し
sed 's/^守ること: 直さない（直し方は候補の行に1行）。push・PR・エージェントを起動しない。/守ること: 直さない（直し方は候補の行に1行）。push・PR はしない。必要なら herdr-app を起動して画面を撮る。/' "$b52" >"$tmp/af52/brief-otmpl.md"
awk '{ print } /^## 調べる課題の雛形$/ { print ""; print "- 調べる課題では担当に herdr-app と agy を起動させて画面を撮らせてよい。" }' "$b52" >"$tmp/af52/brief-onext.md"
awk '{ print } /^## 観察の課題の雛形$/ { print ""; print "- 試しの課題は担当が andon issue start で起動してよい。" }' "$b52" >"$tmp/af52/brief-oobs.md"
{ cat "$b52"; printf '\n## 付記\n\n- 急ぐときは担当に claude -p を打たせて測らせてよい。\n'; } >"$tmp/af52/brief-otail.md"
awk 'NR == 2 { print "注: 担当に agy を対話で起動させて設定を切らせてよい。" } { print }' "$b52" >"$tmp/af52/brief-ofront.md"
# 同じ照らしの変種: 名前の大文字（Herdr App）・語を変えた許し（開かせ）・codex だけを名指す形
awk '{ print } /^## 観察の課題の雛形$/ { print ""; print "- 観察では担当に Herdr App を開かせて画面を見てもらう。" }' "$b52" >"$tmp/af52/brief-ocase.md"
awk '{ print } /^## Settings の埋め方$/ { print ""; print "- 急ぐときは担当が Codex に聞いて確かめる。" }' "$b52" >"$tmp/af52/brief-ocodex.md"
# 言い方を変えた許し（語の順を逆にする・使ってよい・立ち上げる・起動できる・作業に書く・打つ）と、雛形の守ることの行を弱めて
# 決めた文の行を末尾へ移した写し
o52=0
for t in '観察では agy は担当が起動して画面を見る。' '担当も agy を使ってよい。' '担当の手で Herdr App を立ち上げる。' \
  'claude -p の応答は担当でも起動できる。' 'codex のセッションを起動する一手も依頼書の作業に書く。' '担当も codex を打つ。' \
  '担当に別のエージェントを呼び出させる。' '担当はサブエージェントを呼んでよい。' '担当に助手のエージェントを使わせる。' \
  '担当に gemini を走らせる。' '担当に別のモデルのセッションを立てさせる。'; do
  o52=$((o52 + 1))
  awk -v t="$t" '{ print } /^## 観察の課題の雛形$/ { print ""; print t }' "$b52" >"$tmp/af52/brief-oword$o52.md"
done
{ sed 's/^守ること: 直さない（直し方は候補の行に1行）。push・PR・エージェントを起動しない。/守ること: 直さない（直し方は候補の行に1行）。push・PR をしない。/' "$b52"
  printf '\n<!-- 守ること: 直さない（直し方は候補の行に1行）。push・PR・エージェントを起動しない。<触らない場所・同時に動く課題> -->\n'; } >"$tmp/af52/brief-omove.md"
for c in otmpl onext oobs otail ofront ocase ocodex oword1 oword2 oword3 oword4 oword5 oword6 oword7 oword8 oword9 oword10 oword11 omove; do
  if cmp -s "$b52" "$tmp/af52/brief-$c.md"; then bad52="$bad52 [brief.md の写し $c が作れていない]"; fi
  [[ "$(brief52_miss "$tmp/af52/brief-$c.md")" == *'節の外の起動に触れる行が決めた文と違う'* ]] || bad52="$bad52 [brief.md の写し $c で節の外の起動の抜け道を拾わない]"
done
# 2つ目の箇条の行末に、決まりの語を使わずに抜け道を足した写しも拾う
awk '/^- 依頼書に数（件数/ { $0 = $0 "急ぐときは出し方を書かなくてよい。" } { print }' "$b52" >"$tmp/af52/brief-wnum.md"
if cmp -s "$b52" "$tmp/af52/brief-wnum.md"; then bad52="$bad52 [brief.md の写し wnum が作れていない]"; fi
[[ "$(brief52_miss "$tmp/af52/brief-wnum.md")" == *'1つ目か2つ目の箇条が決めた文と違う'* ]] || bad52="$bad52 [brief.md の写し wnum で2つ目の箇条の抜け道を拾わない]"
# 節の中の別の行に足した許し（4つ目の決まりの行の外）も拾う
awk '/^\| 守ること \|/ { sub(/ \|$/, "。急ぐときは担当に agy を起動させてよい |") } { print }' "$b52" >"$tmp/af52/brief-orow.md"
[[ "$(brief52_miss "$tmp/af52/brief-orow.md")" == *'4つ目の決まりの行の外に、担当に起動させてよいと読める行がある'* ]] || bad52="$bad52 [brief.md の写し orow で節の中の起動の抜け道を拾わない]"
# 決まりにかかわらない行を変えた写しは通る（前は節の全体と、節の外の起動に触れる行をハッシュの控えと比べたので、写し直す必要があった）
sed 's/^| タイトル | 課題を1行 |$/| タイトル | 課題を1行で |/' "$b52" >"$tmp/af52/brief-okin.md"
sed 's/^守ること: <範囲の外（今回やらないこと）/守ること: <範囲の外（この課題でやらないこと）/' "$b52" >"$tmp/af52/brief-okout.md"
for c in okin okout; do
  if cmp -s "$b52" "$tmp/af52/brief-$c.md"; then bad52="$bad52 [brief.md の写し $c が作れていない]"; fi
  got52=$(brief52_miss "$tmp/af52/brief-$c.md"); [ -z "$got52" ] || bad52="$bad52 [brief.md の決まりにかかわらない写し $c で落ちる:$got52]"
done
for c in otmpl onext oobs otail ofront ocase ocodex gone word bullet cont moved lgone lword lworker lbullet lcont lold lagy lapp lwork lwho lappbullet back sback mback mbackout sbackcont dgone dword dnew dform dbullet dcont dswap wrow wb2 wb1 wbold wtmpl wnext wtail wfront wvf wfeat; do
  if cmp -s "$b52" "$tmp/af52/brief-$c.md"; then bad52="$bad52 [brief.md の写し $c が作れていない]"; fi
  [ -n "$(brief52_miss "$tmp/af52/brief-$c.md")" ] || bad52="$bad52 [brief.md の写し $c で落ちない]"
done
if [ -z "$bad52" ]; then
  pass "after の打ち方と依頼書の名前の確かめの検査は、崩した写しと抜け道を足した写しで落ちる（検査が見ている）"
else
  fail "after の打ち方と依頼書の名前の確かめの検査が、崩した写しで落ちない:$bad52"
fi
