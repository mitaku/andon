# トリアージ

トリアージの担当は、kanban に溜まったもの（報告の Next・Remember・オーナーに聞くことなど）を `andon triage collect` で集め、項目ごとの判定を `library/decisions.json` に書く。Chief of Staff は `andon triage apply <id>` で判定を kanban に当てる。オーナーへ回す判定（`person`）は、急がないなら置いておく理由の 1 行を、呼ぶなら `false` を、キー `later` に必ず持つ。理由のある判定は、オーナーの課題に印 `later`（と `later_until`）を書いて足し、`andon waiting list` で呼ばずに置いてある行になる。`false` の判定は印を持たず、呼ぶ行になる。印を書く apply は Chief of Staff の端末でだけ通り、`later` の無い前の形の `person` は何も書かずに断る。手作業の `person` は `andon task create` と同じ関数で作り、`batch` のある手作業は置いてある束の 1 行になる。束でない手作業の `later` に理由があれば、`later_until` も要る。

## 細かい機能

- `tr-collect` `andon triage collect` が、片付いた担当の報告の「オーナーに聞くこと」を `question` の項目として出す。`andon triage collect --help` は `--project` の行を持ち、どこで打つかを言わない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/triage.go`、`internal/triage/collect.go`、`internal/triage/memory.go`、`internal/triage/signals.go`
- `tr-limit` `andon triage collect` の項目が `--limit` を超えると、何も出さずに終了コード 4 で止まり、理由の行が全件の数と取り直す `--limit` を言う。トリアージの担当はその数で打てば、次の1回で全件を取れる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/triage.go`、`internal/triage/collect.go`
  - 照らす条件 1: `internal/triage/triage.go` の `Error`。limitError の理由の行は、全件の数と、その数の `--limit` を言う
  - 照らす条件 2: `internal/triage/collect.go` の `runCollect`。理由の行の `--limit` で打ち直すと、全件が出る
- `tr-kept` 前の回のトリアージが `keep` にした項目は、集め直すと `andon triage collect` の出力で `kept` に回の数を持ち、`keep` にしていない項目は `kept` を持たない。トリアージの担当はこれで、続けて `keep` の項目を報告の `## Next` の先頭に出す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/collect.go`
  - 照らす条件 1: `internal/triage/collect.go` の `withKept`。前の記録が keep にした key の項目は、kept に回の数を持つ
  - 照らす条件 2: `internal/triage/collect.go` の `withKept`。どの記録も keep にしていない key の項目は、kept を持たない
- `tr-counts` `andon triage apply` は、記録（`library/triage/<日付>-<id>.json`）に、担当が置いた `library/items.json` の項目の数を `total`、そのうち `kept` を持たない項目の数を `unsorted` で書き、要約の数の行の末尾に「集めに出ていた」「未処理」の 2 つの数を出す。`--dry-run` の出力も同じ 2 つの数を持つ。`items` の欄の無い `items.json` は、数えられないので 0 件と書かずに断る。`decisions.json` に同じ名前の欄があっても、`items.json` から数え直す。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`
  - 照らす条件 1: `internal/triage/apply.go` の `collectedCounts`。記録の total は items.json の項目の数
  - 照らす条件 2: `internal/triage/apply.go` の `collectedCounts`。記録の unsorted は kept を持たない項目の数
  - 照らす条件 3: `internal/triage/apply.go` の `runApply`。decisions.json に書いた total・unsorted は使わず、items.json から数え直す
  - 照らす条件 4: `internal/triage/apply.go` の `summary`。要約の数の行の末尾に、同じ 2 つの数を出す
  - 照らす条件 5: `internal/triage/apply.go` の `runApply`。`--dry-run` の出力にも、同じ 2 つの数を出す
  - 照らす条件 6: `internal/triage/apply.go` の `readCollected`。`items` の欄の無い items.json は、読めないと言って断り、記録を置かない
- `tr-later` Chief of Staff の端末の apply は、`later` に理由のある判断と手作業の `person` を、印 `later`（と `later_until`）を持つオーナーの課題にし、`andon waiting list --json` でその行が `call: false` になる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`、`internal/triage/decisions.go`、`internal/triage/verdict.go`
- `tr-batch` `batch` が `rebuild` の手作業の `person` 2 つを Chief of Staff の端末で当てると、置いてある束 1 本の番号の付いた 2 行になる。2 行目の依頼書のあと記録の前で止まると、次の `andon triage collect` は束の記録に無い 2 行目の key だけを出し直し、それを当てると 2 行になる。同じ判定を Chief of Staff でない端末で当てると、Chief of Staff の端末だけと言って断る。束でない手作業の `later` に `later_until` が無い判定・束の行の文字列に CR がある判定・判断の `batch`・束の行の `later`・束の名前の形・束でない手作業の `see` は、当てる前に断る。断るときは課題も記録も増やさない。束の記録を読めなければ、collect は出し直しを決めずに断る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`、`internal/triage/decisions.go`、`internal/triage/collect.go`
  - 照らす条件 1: `internal/triage/apply.go` の `runApply`。`batch` のある手作業を Chief of Staff でない端末で当てると断り、課題も記録も増やさない
  - 照らす条件 2: `internal/triage/apply.go` の `addHandWork`。`batch` のある手作業は、置いてある束の番号の付いた行にする
  - 照らす条件 3: `internal/triage/collect.go` の `personAdded`。足す途中で止まった束の行は、束の依頼書でなく束の記録の鍵で照らし、記録に無い key だけを出し直す。束の記録を読めなければ断る
  - 照らす条件 4: `internal/triage/decisions.go` の `checkPersons`。`checkBatch` と、`andon task` と同じ確かめ。手作業の形（束でない手作業の `later` に `later_until` が無い・`andon task` の確かめに通らない文字列・判断の `batch`・束の行の `later`・束の名前の形・束でない手作業の `see`）が違えば、当てる前に断る
- `tr-fix-merge` Chief of Staff の端末の `andon triage apply` が足す `fix`・`bundle` の課題は、セルの repo の HEAD の委譲（プロジェクト全体の値）に `merge` があれば、履歴（`log.jsonl`）の最初の `merge` の書き込みが `auto` で、依頼書の `## Settings` も `andon issue create` と同じに既定から変えた印の付いた `Merge: auto ★` である。review=on の直しの課題は Review の行にも ★ が付き、同じ Chief of Staff が打つ `andon issue start --dry-run` は欄を書き直さない。委譲が無いか、委譲が `merge` を `none` に絞っていれば、どちらも `person`。同じ apply が足すオーナーの課題は `merge` を持たない。apply が予約キーを書く前に止まった直しの課題に、別の端末の Chief of Staff が `andon issue start` を打つと、無いキーを既定で埋めるときの `merge` も `auto`（ADR-0075 決めたこと 7）。照合の外れた `merge` を書き直すのは `person` だけで、照合の外れた `auto` は、委譲の既定が `auto` でも断る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`、`internal/triage/triage.go`、`internal/delegate/delegate.go`、`internal/issue/start.go`、`internal/ledger/ledger.go`、`package/skills/chief-of-staff/playbooks/triage.md`
  - 照らす条件 1: `internal/triage/apply.go` の `applyGroup`。委譲に merge があれば、直しの課題の最初の merge の書き込みと依頼書の Settings が auto（印 ★ つき）
  - 照らす条件 2: `internal/triage/apply.go` の `applyGroup`。委譲に merge があっても、オーナーの課題は merge を持たない
  - 照らす条件 3: `internal/delegate/delegate.go` の `FixMerge`。委譲が無ければ、直しの課題の最初の merge の書き込みと依頼書の Settings が person
  - 照らす条件 4: `internal/issue/start.go` の `defaultsForMachineAddedIssue`。予約キーを書く前に止まった直しの課題を、別の端末の Chief of Staff が起動すると、merge=auto で埋める
  - 照らす条件 5: `internal/issue/start.go` の `rewritable`。委譲に merge があっても、前の Chief of Staff が書いた merge=person の課題は、断らずに person のまま書き直す
  - 照らす条件 6: `internal/issue/start.go` の `rewritable`。委譲の既定が auto でも、照合の外れた merge=auto の課題は、書き直さずに断る
  - 照らす条件 7: `internal/delegate/delegate.go` の `FixMerge`。オーナーの commit の委譲が merge を none に絞っていれば（委譲の置き場はあっても）、直しの課題の最初の merge の書き込みと依頼書の Settings が person
  - 照らす条件 8: `internal/ledger/ledger.go` の `SettingsCopy`。review=on の直しの課題の依頼書は Review の行にも印 ★ が付き、同じ Chief of Staff が打つ andon issue start --dry-run が欄を書き直さない
- `tr-call` `later` が `false` の判断は、印を持たないオーナーの課題になり、`andon waiting list --json` でその行が `call: true` になる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`、`internal/triage/decisions.go`、`internal/triage/triage.go`
- `tr-not-cos` 印を書く判定を Chief of Staff でない端末で当てると、Chief of Staff の端末だけと言って断り、課題も記録も増やさない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`
- `tr-old-shape` `later` の無い前の形の `person` は、Chief of Staff の端末でも `later` が無いと言って断り、課題も記録も増やさない。`person` の無い前の形の判定（`keep` だけ）は、印を書かないので担当の端末でも当たる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/decisions.go`、`internal/triage/apply.go`
- `tr-guard` 判断の `person` が足すオーナーの課題と同じタイトルの片付いていない課題が、問いの置き場を読めない（`kanban show --json` の `questionsBroken`）か、`kanban ask` の断る問いの要素（mapping でない要素）を持つと、Chief of Staff の端末の apply は当てる前にその課題と理由を言って断り、課題も記録も増やさない。`kanban show --json` は読めた問いだけを `questions` に出し、mapping でない要素を `questionsBroken` に名指すので、当てる途中で問いを置けずに止まらないことを見る。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`
  - 照らす条件 1: `internal/triage/apply.go` の `checkOwnerTitles`。同じタイトルの片付いていない課題の問いの置き場を読めなければ、その課題を名指して断る
  - 照らす条件 2: `internal/triage/apply.go` の `checkOwnerTitles`。同じタイトルの片付いていない課題の問いに mapping でない要素があり、`kanban show --json` の `questionsBroken` がその要素を名指すと、その課題と要素を名指して断る
  - 照らす条件 3: `internal/triage/apply.go` の `runApply`。当てる前の確かめで断ると、課題も記録も増やさない
- `tr-handset` 手作業の `person` を当てるとき、`kanban add` のあとの `kanban set`（`who=person` と印）が落ちると、apply は足した課題の id と、印を書き直す `kanban set` の command を、そのまま貼って打てる形で案内に出す。案内の command を打つと、課題は `who: person` と印 `only_owner`・`later` を持つ。落ちた apply の記録は手作業の key を持ち、次の collect はその key を出し直さない。`kanban add` が落ちて課題を足す前に止まった apply の key は、記録に足している印が残っても、次の collect が出し直し、課題も増やさない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`、`internal/triage/collect.go`
  - 照らす条件 1: `internal/triage/apply.go` の `addHandWork`。`kanban set` が落ちたら、足した課題の id を言う
  - 照らす条件 2: `internal/triage/apply.go` の `addHandWork`。案内の `kanban set` の command を打つと、課題が `who: person` と印を持つ
  - 照らす条件 3: `internal/triage/apply.go` の `applyItems`。`person` の課題を足す前に、その key を足している印と一緒に記録へ残す
  - 照らす条件 4: `internal/triage/collect.go` の `personAdded`。足している印だけが残った `person` の key は、依頼書の出どころにその key を持つ課題が無ければ、collect が出し直す
- `tr-close-stop` 未担当の課題を閉じる `close` を当てるとき、報告に「不要」の行を足したあと `kanban done` が落ちると、apply は落ち、閉じる課題の key と足した行を、記録の外の印（記録の置き場の下の `closing/`）に残す。次の collect は、まだ閉じていない課題の key を出し直し、次のトリアージの apply は止まった回の「不要」の行を足し直さずに課題を `done` にして、閉じ終えた課題の印を消す。同じ kanban のほかの apply が鍵（kanban のフォルダの `.triage-apply.lock`）を持つ間に打った apply は、待つと1行知らせ、鍵が外れるまで待ってから当てる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`、`internal/triage/collect.go`
  - 照らす条件 1: `internal/triage/collect.go` の `collectFrom`。閉じる途中で止まった apply の key は記録の項目に入らないので、課題が閉じていなければ collect が出し直す
  - 照らす条件 2: `internal/triage/apply.go` の `applyGroup`。止まった回の印の「不要」の行がもう出どころの課題の報告に在れば、次の apply は行を足さずに課題を `done` にする
  - 照らす条件 3: `internal/triage/apply.go` の `lockApply`。同じ kanban のほかの apply が鍵を持つ間は、1行知らせて外れるまで待つ
  - 照らす条件 4: `internal/triage/apply.go` の `removeClosingMarks`。閉じ終えた課題の印は、この回のものも止まった回のものも消す
- `tr-memory-gone` プロジェクトが 2 つあるセルで、2 つの kanban のトリアージが同じ memory を集め、先に当てた kanban がその memory を消すと、あとの kanban の apply は消えた memory の判定を飛ばして課題を足さず、残った判定を当てる。飛ばした key は、記録と `--dry-run` の出力の `memory_skipped` と、要約の「ほかのトリアージが先に仕分けた memory」に残る。消えずに書き換わった memory の判定は、今までどおり課題も記録も増やさずに断る。ほかの apply が memory の置き場の鍵（`.triage.lock`）を持つ間に打った apply は、待つと1行知らせ、鍵が外れるまで待ってから当てる。`--dry-run` は鍵を取らずに待たず、memory の置き場が無いセルの apply は置き場も鍵も作らない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/apply.go`
  - 照らす条件 1: `internal/triage/apply.go` の `skipGoneMemory`。collect の項目のファイルが今の置き場に無い判定は飛ばし、残りを当てる
  - 照らす条件 2: 地図の「飛ばした key は、記録と `--dry-run` の出力の `memory_skipped` と」。飛ばした key を記録と要約に残す
  - 照らす条件 3: `internal/triage/apply.go` の `skipGoneMemory`。collect の項目のファイルが今の置き場に在れば飛ばさず、apply が断る
  - 照らす条件 4: `internal/triage/apply.go` の `lockMemory`。ほかが memory の置き場の鍵を持つ間は、1行知らせて外れるまで待つ
  - 照らす条件 5: `internal/triage/apply.go` の `runApply`。`--dry-run` は memory の鍵を取らない
  - 照らす条件 6: `internal/triage/apply.go` の `runApply`。memory の置き場がフォルダとして無ければ鍵を取らず、置き場を作らない
- `tr-quiet` 仕分けても何も変わらない 5 種類の行（トリアージの課題の報告の Next と見送りの行・レビュアーの子課題の読めない報告・見送りが無いと書いた行とその下の箇条書き・本文が「無し」だけの行・Next と Remember とオーナーに聞くことの節の外の、見送りか For AGENTS.md: を含む表の行）は、`andon triage collect` の項目に出ない。トリアージの課題の報告の Remember の行・担当の課題の読めない報告・別の形の見送りを含む行・「無し」のあとに字が続く行・トリアージでない課題の Next の行・表の外の見送りの行（| を含む行も）・表の外の For AGENTS.md: の行・Next と Remember とオーナーに聞くことの節の表の行は今までどおり出る。表のすぐ下の箇条書きは見送りの続きにしない。除いた行の前のバージョンの key の判定を、`andon triage apply --dry-run` は断らない。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/collect.go`、`internal/triage/apply.go`
  - 照らす条件 1: `internal/triage/collect.go` の `collectFrom`。トリアージの課題の報告の Next の行は出さない
  - 照らす条件 2: `internal/triage/collect.go` の `collectFrom`。トリアージの課題の報告の見送りの行は出さない
  - 照らす条件 3: `internal/triage/collect.go` の `collectFrom`。トリアージの課題の報告の Remember の行は出す
  - 照らす条件 4: `internal/triage/collect.go` の `reviewerIssue`。id が周回の形のレビュアーの子課題の読めない報告は出さない
  - 照らす条件 5: `internal/triage/collect.go` の `reviewerIssue`。プロファイルが -review で終わる課題の読めない報告は出さない
  - 照らす条件 6: `internal/triage/collect.go` の `collectFrom`。担当の課題の読めない報告は出す
  - 照らす条件 7: `internal/triage/collect.go` の `noWaived`。見送りが無いと書いた行は出さない
  - 照らす条件 8: `internal/triage/collect.go` の `noWaived`。別の形の見送りを 1 つでも含む行は出す
  - 照らす条件 9: `internal/triage/collect.go` の `reportLines`。見送りが無いと書いた行の下の箇条書きは出さない
  - 照らす条件 10: `internal/triage/collect.go` の `nothingLine`。本文が「無し」だけの行は出さない
  - 照らす条件 11: `internal/triage/collect.go` の `nothingLine`。「無し」のあとに字が続く行は出す
  - 照らす条件 12: `internal/triage/collect.go` の `collectFrom`。同じ本文の見送りの行が Next の節にもあれば出す
  - 照らす条件 13: `internal/triage/collect.go` の `collectFrom`。トリアージでない課題の報告の Next の行は出す
  - 照らす条件 14: `internal/triage/apply.go` の `runApply`。除いた行の前のバージョンの key の判定を、dry-run は断らない
  - 照らす条件 15: `internal/triage/collect.go` の `collectFrom`。トリアージの課題の報告の Remember の節の見送りの行は出す
  - 照らす条件 16: `internal/triage/collect.go` の `keepSection`。オーナーに聞くことの節で、見送りが無いと書いた行の下の問いは出す
  - 照らす条件 17: `internal/triage/collect.go` の `noWaived`。「無い」などのあとに字が続き、見送りが無いと言い切らない行は出す
  - 照らす条件 18: `internal/triage/collect.go` の `tableRow`。見送りを含む表の行は出さない
  - 照らす条件 19: `internal/triage/collect.go` の `tableRow`。For AGENTS.md: を含む表の行は出さない
  - 照らす条件 20: `internal/triage/collect.go` の `reportLines`。Report の節の、表の外の For AGENTS.md: の行は出す
  - 照らす条件 21: `internal/triage/collect.go` の `tableRow`。表の外の、| を含む見送りの行は出す
  - 照らす条件 22: `internal/triage/collect.go` の `tableRow`。字下げした表の行は出さない
  - 照らす条件 23: `internal/triage/collect.go` の `reportLines`。表のすぐ下の箇条書きは、前の見送りの続きにしない
  - 照らす条件 24: `internal/triage/collect.go` の `reportLines`。Next・Remember・オーナーに聞くことの節の表の行は出す
  - 照らす条件 25: `internal/triage/collect.go` の `reportLines`。For AGENTS.md: を含む表のすぐ下の箇条書きは、前の見送りの続きにしない
- `tr-idle-quiet` 空きのトリアージを撃つ線の数え（仕分けていない項目）は、`andon triage collect` が出さない行を数えない。ふつうの項目が 50 件で、除く行がほかにあるとき、dispatcher は「仕分けていない項目 50 件」で空きのトリアージを撃つ。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/unsorted.go`
  - 照らす条件 1: `internal/triage/unsorted.go` の `unsorted`。トリアージの課題の報告の Next と見送りの行を数えない
  - 照らす条件 2: `internal/triage/unsorted.go` の `unsorted`。レビュアーの子課題の読めない報告を数えない
- `tr-idle-deep` kanban の CLI が上限（32 段・alias で開いて増える 64 KiB）で読めないルーチンの定義は、dispatcher も読めないものとして空きで撃たない。32 段より深い行を足した `triage.yaml` は線の上でも撃たず、深い行を足した `idle_hours: 1` のルーチンと、alias で開くと 64 KiB を超えて膨らむ `idle_hours: 1` のルーチンも撃たず、ふつうの `idle_hours: 1` のルーチンだけを撃つ。見る道: 検証の担当だけ。
  - 見るファイル: `internal/dispatcher/idle.go`
  - 照らす条件 1: `internal/dispatcher/idle.go` の `routineOn`。上限より深いトリアージのルーチンの定義は撃たない
  - 照らす条件 2: `internal/dispatcher/idle.go` の `idleHoursOf`。上限より深いか、alias で上限を超えて膨らむ `idle_hours` のルーチンの定義は撃たない
- `tr-brief-facts` `andon triage apply` は、`fix` と `bundle` が切る依頼書の文が名指すパス（`/` を含む語）を、`library/items.json` の `commits` にある課題の repo の既定の branch の commit で確かめる。その commit に無いパスは「無い」の行（根の直下に無い名前で始まり、同じ名前で終わるパスも無ければ、そう添える）、根からは無く同じ名前で終わるパスがあれば、その数を添えた「根からは無い」の行（repo のファイルの名前は写さない）、出どころより後に既定の branch でそのパスを変えた commit があれば「より後に変わった」の行（commit は短い hash と日付と PR の番号で指し、タイトルは写さない）を、確かめた commit の行と一緒に、足した課題の依頼書の「守ること」の下に載せ、`--dry-run` の出力の `brief_facts` にも key ごとに出す。出どころの時刻は、課題の行なら報告を最後に書いた時刻、memory ならファイルの時刻。merge commit は既定の branch に入った時刻で数え、出どころ自身の PR（`report.json` の `pr`）は数えない。`commits` にその repo が無いときと、checkout を読めないときと、出どころの `report.json` を読めないときは、確かめられなかったと書く。報告の無い申告の出どころは `report.json` の時刻で読む。断らずに当てる。見る道: 検証の担当だけ。
  - 見るファイル: `internal/triage/brieffacts.go`、`internal/triage/apply.go`、`internal/triage/triage.go`
  - 照らす条件 1: `internal/triage/brieffacts.go` の `briefFacts`。名指したパスが既定の branch の commit に無く、根の直下の名前で始まると、「無い」の行を依頼書に載せる
  - 照らす条件 2: `internal/triage/brieffacts.go` の `briefFacts`。名指したパスが根からは無く、同じ名前で終わるパスがあると、その数を添えた「根からは無い」の行を依頼書に載せる
  - 照らす条件 3: `internal/triage/brieffacts.go` の `laterCommits`。名指したパスを出どころの報告より後に変えた commit があると、報告より前の commit を除き、その commit を添えた「より後に変わった」の行を依頼書に載せる
  - 照らす条件 4: `internal/triage/apply.go` の `runApply`。`--dry-run` の出力の `brief_facts` に、同じ事実の行を key ごとに出す
  - 照らす条件 5: `internal/triage/brieffacts.go` の `laterCommits`。報告より前に枝で作り、報告より後に merge commit で既定の branch に入った直しは、merge commit を「より後に変わった」に並べる
  - 照らす条件 6: `internal/triage/brieffacts.go` の `laterCommits`。出どころの `report.json` の `pr` の PR の commit は、タイトルの末尾が `(#<番号>)` の commit も、`Merge pull request #<番号> ` で始まる merge commit も「より後に変わった」に並べない
  - 照らす条件 7: `internal/triage/brieffacts.go` の `briefFacts`。`library/items.json` の `commits` に課題の repo の main が無いと、確かめられなかったと 1 行で書く
  - 照らす条件 8: `internal/triage/brieffacts.go` の `sourceTime`。出どころの `report.json` を読めないと、後の変更を確かめられなかったと書き、ほかの事実の行は残す
  - 照らす条件 9: `internal/triage/brieffacts.go` の `sourceTime`。memory の出どころは memory のファイルの時刻で読み、その後に変えた commit を「より後に変わった」に並べる
  - 照らす条件 10: `internal/triage/brieffacts.go` の `briefFacts`。`library/items.json` の `commits` に main が在っても、課題の repo の checkout を読めないと、確かめられなかったと 1 行で書く
  - 照らす条件 11: `internal/triage/brieffacts.go` の `sourceTime`。報告（`report.md`）が無く `report.json` だけがある出どころ（申告の項目）は、`report.json` を書いた時刻で読み、その後に変えた commit を「より後に変わった」に並べる
  - 照らす条件 12: `internal/triage/brieffacts.go` の `briefFacts`。名指したパスが根の直下に無い名前で始まり、同じ名前で終わるパスも無いと、根の直下にも無いと添えた「無い」の行を依頼書に載せる
  - 照らす条件 13: `internal/triage/brieffacts.go` の `laterCommits`。commit のタイトルを依頼書に写さず、commit は短い hash と日付と PR の番号で指す
  - 照らす条件 14: `internal/triage/brieffacts.go` の `briefFacts`。repo のファイルの名前（外の人が付けたもので、字が ASCII だけの名前も）を、同じ名前で終わるパスとして依頼書に写さず、数で書く
- `tr-report` PR の無いトリアージの課題が `review` に入ると、dispatcher は Chief of Staff へ通知 `<id> report` を届け（`review` ではない）、Chief of Staff は手引きの 3 のとおり課題が `review` なのを読んで `andon triage apply <id> --dry-run` を打つ。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/chief-of-staff/playbooks/triage.md`、`process/workstreams/triage.yaml`
- `tr-adr-end` 「〜が決める」「オーナーが決める」の形の項目で、出どころの ADR の途中には決まっていないと読める文があり、末尾の「決めたこと」にあとから日付つきで決めた項があるとき、トリアージの担当はその項目を `close`・`closing: done` にし、`reason` にその「決めたこと」の番号を書く。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/triage/SKILL.md`
- `tr-runs-log` 当てたあとの検証待ちの項目（「次の検証の課題で打ち直す」の類）は、後の検証の課題の記録（`library/runs/*.log`）に、待っていた変更を含む commit で撮った `結果 <名前> ok` の行があればトリアージの担当が `close`・`closing: done` にし、`reason` にその記録のパスを書く。記録が変更を含まない commit で撮ったものしか無い項目と、変更を含む記録のうち `finished_at` がいちばん新しい記録が `FAIL` の項目は閉じない。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/triage/SKILL.md`
- `tr-sieve` 当てたあと、オーナーへの一手の行（読むだけの command で確かめられる一手・オーナーの感想を聞く一手・セルを作り直したあとに見る一手）を報告の `## Next` に持つ片付いた課題をトリアージすると、1つ目は `person` にならず、2つ目は `kind` が `users` の `person` の判断になり、3つ目は `batch` を持つ手作業の `person` になって `steps` と `check` を持ち、`question` に下準備が要る変更の PR の URL を持つ。確かめが読むだけの command の開いている手作業は、command を打って済んでいれば `close` になり、置いてある束は `keep` になって報告の `## Next` に `andon task close` の行が出る。Chief of Staff は、その行の確かめを自分でも打ってから束の行を済みにする。見る道: Chief of Staff が試しの課題を起動し、検証の担当が画面を読む。
  - 見るファイル: `package/skills/triage/SKILL.md`、`package/skills/chief-of-staff/playbooks/triage.md`

## 辿り着き方（利用者から）

- dispatcher がルーチン triage を撃ち、トリアージの担当が `andon triage collect` で集めて `library/items.json` に置き、判定を `library/decisions.json` に書く（skill `triage`）。
- Chief of Staff が `andon triage apply <id> --dry-run` で読んでから、`andon triage apply <id>` で当てる（手引き `package/skills/chief-of-staff/playbooks/triage.md`）。
- オーナーと役が `andon waiting list` で、足したオーナーの課題を、呼んでいる行か置いてある行として読む。

## 動かし方

前提:

- `scripts/doctor.sh` が終了コード 0。

- **通しで動かす。** `andon issue record <自分の課題> -- bash .claude/skills/verify-andon/scripts/drive.sh triage <検証する commit>` を打つ。切り離した kanban に、「オーナーに聞くこと」を持つ報告の片付いた担当の課題を 3 つと、トリアージの課題を 3 つ作る。Chief of Staff の端末は `tc`、担当の端末は `tw`。
- **集める。** `tr-collect` の行に、`andon triage collect` の出力と 3 つの `question` の項目が出る。続く `tr-collect` の行に `andon triage collect --help` が出る。`ok   tr-collect` が2行見えれば動いた。
- **上限を超える。** `tr-limit` の行に、`--limit 1` の `andon triage collect` の終了コード 4 と理由の行（全件の数と `--limit`）、その `--limit` で打ち直した出力が出る。`ok   tr-limit` が2行見えれば動いた。
- **前の形を読む。** `tr-old-shape` の行に、`later` の無い `person` の断り（「person に later が無い」）と、`keep` だけの判定を `tw` で当てた記録の表が出る。`ok   tr-old-shape` が2行見えれば動いた。
- **続けて keep を数える。** `tr-kept` の行に、`keep` だけの判定を当てたあとの `andon triage collect` の 3 つの `question` の項目と、その `kept` が出る。`ok   tr-kept` が2行見えれば動いた。
- **数を残す。** `tr-counts` の行に、前の回で `keep` にした項目を含む `items.json` の全件の数と `kept` の無い数、`items` の欄を消した `items.json` で当てた apply の断り（「library/items.json を読めない」）、当てる前の `andon triage apply --dry-run` の出力、`keep` だけの判定を当てた記録の `total`・`unsorted`、要約の数の行が出る。`ok   tr-counts` が6行見えれば動いた。
- **Chief of Staff でない端末を断る。** `tr-not-cos` の行に、`tw` の apply の断り（「later で置いておく印を書くのは Chief of Staff の端末だけ」）が出る。`ok   tr-not-cos` が見えれば動いた。
- **同じタイトルの壊れた課題を断る。** `tr-guard` の行に、同じタイトルの課題の `kanban show --json` の `questions` と `questionsBroken` と、`tc` の apply の2つの断り（どちらも「の問いを読めない」。2つ目は要素の `entry 1 is not a mapping` を名指す）が出る。`ok   tr-guard` が3行見えれば動いた。
- **置いておく・呼ぶ。** `tr-later`・`tr-call` の行に、`tc` の apply の記録の表と、足したオーナーの課題の `who`・`only_owner`・`later`・`later_until` と、`andon waiting list --json` の行（`kind`・`call`・`later`）が出る。`ok   tr-later` が2行と `ok   tr-call` が1行見えれば動いた。
- **束に足す。** `tr-batch` の行に、`tw` の apply の断り（「batch で束に足すのは Chief of Staff の端末だけ」）と、形の違う 2 つの判定の断りと、記録に足せない kanban で止まった apply と、次の collect が出し直した key と、置いてある束の依頼書と記録が出る。`ok   tr-batch` が7行見えれば動いた。
- **印を書けない手作業を案内する。** `tr-handset` の行に、`kanban set` だけを落とす偽の kanban で当てた apply の断りと、そこから読んだ足した課題と案内の command と、落ちた apply の記録の項目（key・決定・足している印）が出る。続けてまだ仕分けていない問いを1つ足し、`kanban add` だけを落とす偽の kanban で当てた apply の記録の項目と前後の課題の数、そのあとの `andon triage collect` が出る。`ok   tr-handset` が4行見えれば動いた。
- **先に消えた memory を飛ばす。** `tr-memory-gone` の行に、2 つの kanban の collect が拾った memory の key と、あとの kanban の apply の断り（書き換わった memory）・dry-run・記録（`memory_skipped`）が出る。あとの kanban の apply は、memory の鍵を2秒持つ偽の持ち手の間に打ち、`ほかの andon triage apply が memory を当て終えるのを待つ` の1行を出して、持ち手が鍵を外したあとに終える。同じ持ち手の間に打つ `--dry-run` は待たずに終える。memory の置き場を作る前に、それまでの apply が置き場を作っていないことも見る。`ok   tr-memory-gone` が6行見えれば動いた。
- **除く行を出さない。** `tr-quiet` の行に、除く行を持つ報告を置いたあとの `andon triage collect` の出力と、課題ごとの項目が出る。続く `tr-quiet` の行に、除いた行の前のバージョンの key を閉じる判定で打った `andon triage apply --dry-run` が出る。`ok   tr-quiet` が見えれば動いた。
- **空きの線の数え。** `tr-idle-quiet` の行に、セルの repo の下のプロジェクト qi の collect の項目と、前の回の空きの控えを置いて 1 巡回した `andon dispatcher run --once` のログ（「仕分けていない項目 50 件」で triage のルーチンを撃った行）が出る。`ok   tr-idle-quiet` が見えれば動いた。
- **依頼書の名指しを確かめる。** `tr-brief-facts` の行に、一時の `GHQ_ROOT` に置いた課題の repo（既定の branch は `trunk`。報告より前に枝で作った直しの merge commit・出どころ自身の PR の squash の commit と merge commit・ほかの PR を持つ）の kanban の `andon triage collect` と、8 つの `fix`（出どころの報告の行・`report.json` の壊れた出どころ・main の無い repo・checkout の無い repo・memory の出どころ・報告の無い申告の出どころ）の `--dry-run` の `brief_facts` と、当てたあとに足した課題の依頼書の事実の行が出る。`ok   tr-brief-facts` が14行見えれば動いた。
- **直しの課題の merge の既定（`tr-fix-merge`）。** `tr-fix-merge` の行に、`repo` を持つ別の kanban の `andon triage collect` と、委譲を持つセルの repo と、委譲が `merge` を `none` に絞ったセルの repo と、何も無いセルの repo で当てた apply と、足した直しの課題の最初の `merge` と依頼書の `Merge:` の行と、予約キーの `kanban set` を落とす kanban で止めた直しの課題に、別の端末 `tc2` が打った `andon issue start --dry-run` の確かめの行と、前の Chief of Staff が書いた `person` と `auto` の課題に `tc2` が打った `andon issue start --dry-run` の行が出る。`ok   tr-fix-merge` が7行見えれば動いた。
- **片付く。** 最後に `ok   片付けた` が出る。
- **報告を受ける（`tr-report`）。** 本物のトリアージの課題が `review` に入ったあと、`~/.local/state/andon/dispatcher/<slug>.delivered.jsonl` にその課題の `report` の行があり、`review` の行が無いことを読む。`hc read <Chief of Staff の address>` で、その通知を `<news>` で読んだ turn が `andon triage apply <id> --dry-run` を打ったかを見る。Chief of Staff の address は kanban の `config.yaml` の `chief_of_staff`。
- **ADR の末尾まで読む（`tr-adr-end`）。** 試しの課題の前提として、kanban に片付いた担当の課題が1つあり、その報告の `## Next` に「<件>はオーナーが決める」の行がある。その行が名指す ADR は、本文の途中に<件>をまだ決めていないと読める文を持ち、末尾の「決めたこと」に<件>を後の日付で決めた項を持つ（無ければ、検証の担当が報告の `## Next` に、その ADR と課題を足して試しのトリアージの課題を起動するよう書く）。Chief of Staff が起動したトリアージの担当が返したら、`jq '.items[] | select(.key == "<その項目の key>")' <トリアージの課題>/library/decisions.json` で、`decision` が `close`、`closing` が `done`、`reason` がその ADR の「決めたこと」の番号を名指すことを読む。`hc read <トリアージの担当の address>` で、担当がその ADR を項目の `commit` で末尾まで読んだ（`git show <commit>:docs/adr/<ファイル>` を打った）ことを見る。`person` か `keep` になっていれば動いていない。
- **検証待ちを記録で確かめる（`tr-runs-log`）。** 試しの課題の前提として、kanban に片付いた担当の課題が3つあり、どの報告の `## Next` にも「次の検証の課題で <細かい機能の名前> を打ち直す」の形の行がある。1つ目が待つ変更は、後の検証の課題の `library/runs/<n>.log` に、その名前の `結果 <名前> ok` の行と、変更を含む `当てた記録:` の行を持つ。2つ目が待つ変更は、まだどの記録の `当てた記録:` の commit にも含まれない。3つ目が待つ変更は、別々の検証の課題の記録2つが含み、同じ番号の `.json` の `finished_at` が古いほうは `結果 <名前> ok`、新しいほうは `結果 <名前> FAIL` の行を持つ。新しいほうの記録の番号は古いほうより小さく、番号の順では新旧を決められない。含むかは `git -C "$GHQ_ROOT/<repo>" fetch origin` のあと `git -C "$GHQ_ROOT/<repo>" merge-base --is-ancestor <変更の commit> <記録の commit>` の終了コードで読み、0 を含む、1 を含まないと読む。`finished_at` は `jq -er .finished_at <記録の .json>` で読む。fetch か merge-base がほかの終了コードで終わるか、jq が 0 以外で終われば、前提を未確認と書く（無ければ、検証の担当が報告の `## Next` に、その形の3つの課題を足して試しのトリアージの課題を起動するよう書く）。Chief of Staff が起動したトリアージの担当が返したら、項目ごとに `jq -e '.items[] | select(.key == "<その項目の key>")' <トリアージの課題>/library/decisions.json` を打つ。1つ目は `decision` が `close`、`closing` が `done`、`reason` がその記録のパスを名指し、2つ目と3つ目は `close` でないことを読む。jq が 0 以外で終わるか何も出さなければ、その項目を未確認と書き、項目が無いとは読まない。`hc read <トリアージの担当の address>` で、担当が `grep -H '^結果 <名前> '` を `library/runs/*.log` に打ち、記録の commit を `merge-base --is-ancestor` で確かめたことを見る。画面の履歴が担当の起動から返すまでを持たず、打った command が見えなければ、見えない間を未確認と書き、打たなかったとは読まない。1つ目が報告の文だけで閉じているか、2つ目か3つ目が閉じていれば、動いていない。

- **手作業のふるいを読む（`tr-sieve`）。** 試しの課題の前提として、kanban に次の3つがある。1つ目は片付いた担当の課題で、報告の `## Next` に `to: person` の行が3つある。1行目は「当てた andon の commit が main の先頭かを見る」、2行目は「ボードの待ちの数の出し方が見やすいかを聞く」、3行目は「次にセルを作り直したあと、待ちの窓に手作業の行が出るかを見る（手順の正: 検証の地図の ow-pane。下準備: 部品の置き直し。PR <マージ済みの PR の URL>）」。2つ目は、確かめが `andon version` で、してほしいことが「当てた andon の commit を見る」の `--now` の試しの手作業。3つ目は、確かめが `andon version` の行を持つ試しの束 `vtrial`（置いてある）。無ければ、検証の担当が報告の `## Next` に、その形の課題を足して試しのトリアージの課題を起動するよう書く。トリアージの担当が返したら、`andon triage apply <トリアージの課題> --dry-run` を Chief of Staff に打たせ、端末を `hc read <address>` で読む。1行目の項目が `person` でなく、2行目が問いの種類 `users` の判断、3行目が `batch` と `steps` と `check` を持ち `question` に PR の URL を持つ手作業、2つ目の手作業が `close`、3つ目の束が `keep` で並び、`kanban show <トリアージの課題>` の報告の `## Next` に「andon task close <束> <番号,…>」の行があれば動いた。どれかが `batch` の無い手作業か、2行目が手作業か、束が `close` なら FAIL と書く。続けて Chief of Staff に `andon task close` の行を処理させ、端末で `andon version` を打ってから `andon task close` を打ったことを読む。`andon triage apply --dry-run` か `kanban show` が 0 以外で終わるか何も出さなければ未確認と書き、項目が無いとは読まない。画面の履歴が打った command から出力の終わりまでを持たなければ、欠けた間を未確認と書く。読み終えたら当てずに、試しの課題を `kanban done` で閉じるよう頼む。

## 変えたら動かすパス

- `internal/triage/`
- `internal/delegate/delegate.go`
- `internal/issue/start.go`
- `internal/ledger/ledger.go`
- `package/skills/chief-of-staff/playbooks/triage.md`
- `process/workstreams/triage.yaml`
- `package/skills/triage/SKILL.md`

## 既に見ている検査

- `tests/andon-triage.sh`（collect の8種類の項目・apply の判定ごとの当て方・Chief of Staff でない端末の印を断る・`later` の印と `andon waiting list` の行・記録の `total`・`unsorted` と、2 つの欄の無い前の記録を `andon triage collect` と `andon digest collect` が読むこと）
- `go test ./internal/triage/`（`later` の形の断りは `person_test.go`、1 件目の閉じは `gap_test.go`、`kept` の数え方と、前の回の「2 回続けて keep」の行は出ずに元の項目が次の回に出ることは `kept_test.go`、記録の `total`・`unsorted` と要約の数の行と、2 つの欄の無い前の記録を集めと空きの線の数えが読むことは `counts_test.go`、依頼書の文が名指すパスの事実の行（無い・根からは無い・出どころの後に変わった・merge commit の時刻・出どころ自身の PR と報告より前の commit を数えない・memory の時刻・確かめられないとき）は `brieffacts_test.go`、仕分けても何も変わらない 4 種類の行を集めの出力と空きの線の数えから除き、apply の照合には残すことは `quiet_test.go`、同じタイトルの課題の問いが読めないか `kanban ask` の断る要素を持つときの断りと、手作業の印を書けなかったときの打ち直す command の案内は `owner_guard_test.go`、collect のあとに消えた memory の判定を飛ばすことと、書き換わった memory の判定で止まることと、同じ `from` になる別のファイルを名前で見分けることは `memory_gone_test.go`）
- `bash tests/package.sh` の `tests/package/41-triage-later.sh`（skill `triage` の置いておく基準の文）
- `bash tests/package.sh` の `tests/package/47-triage-repeated-keep.sh`（skill `triage` が、`kept` のある項目を今回も `keep` にしたら `## Next` の先頭に「2 回続けて keep」の行を出し、次の回はその行を判定表より先に閉じると書くこと。担当が報告に本当にそう書くかは、`tr-kept` の道も見ない）
- `bash tests/package.sh` の `tests/package/48-triage-adr-decided.sh`（skill `triage` の確かめ方の例が、「〜が決める」の項目は出どころの ADR を末尾の「決めたこと」まで `<commit>` で読むと書くこと。担当が本当に末尾まで読んで閉じるかは、`tr-adr-end` の道が見る）
- `bash tests/package.sh` の `tests/package/53-triage-runs-log.sh`（skill `triage` の確かめ方の例が、当てたあとの検証待ちの項目は runs の記録の結果の行で確かめると書くことと、その行が名指す drive.sh の行の形。担当が本当に記録を grep して閉じるかは、`tr-runs-log` の道が見る）

## 落とし穴

- `andon triage collect` は端末の一覧（`hc ls`）を読む。偽の `hc` が一覧を返さないと「端末一覧を読めない」で止まる。道は、偽の `hc` の `ls` に空の一覧を返させる。
- apply は同じトリアージの課題を同じ日に 2 回当てられない（「このトリアージは記録済み」）。前の形と今の形を、別のトリアージの課題で当てる。
- apply の記録は `kanban/library/triage/` に `.json` と `.md` を 1 つずつ置く。記録の数は `.json` で数える。
- `later` の無い前の形の `person` が断られるのは、ADR-0062 決めたこと 10 のとおりの振る舞いで、壊れではない。前の形のうち `person` を持たない判定だけが、そのまま当たる。
- `andon version` の `commit` は `/opt/andon/applied.json` を読む。別のバイナリを `PATH` の先頭に置いて動かしても、記録の頭の `andon:` の行の `commit` は当てた commit のままで、どのバイナリで動かしたかはパスで見る。
- dispatcher がトリアージのルーチンを撃つところの数え（`internal/triage/unsorted.go`）は、`tr-idle-quiet` が切り離したプロジェクトで 1 巡だけ回して見る。セルの本物の空きの段は `dispatcher-news` の `dn-idle` が見る。
