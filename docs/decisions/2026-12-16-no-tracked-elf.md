# 追跡したファイルに ELF（焼いた実行ファイル）を置かず、いつもの検査で落とす

- 日付: 2026-12-16
- 出典: 繰り返す誤りを、文やレビューより上の段で止める候補の調べ。https://github.com/mitaku/andon/pull/969 が repo の根に 7,169,130 byte の ELF の `kanban`（kanban の CLI を根で焼いたもの）を commit し、レビューと検査を通って main に残っていた。オーナー 2026-12-16「最初にする 5 個を順に流す」。

- 追跡したファイルに ELF を置かない。repo は public で、実行ファイルは commit した時点で履歴に残る。
- `tests/tracked-elf.sh` が、index（衝突の stage も全部）と HEAD の tree の中身の先頭 4 byte が ELF の印のファイルを出して落ちる。worktree でなく git の中身を読むので、worktree から消しただけのもの・index から消して commit していないもの・index の無い repo の HEAD のものも見つける。symlink の形で入れた中身も読み、submodule は中身がこの repo に無いので見ない。受け継いだ `GIT_DIR`・`GIT_INDEX_FILE` などの環境の値は外してから読む。一時の repo で、ELF を足すと落ち、消すと通ることを毎回自分で確かめる。
- 見ない範囲: 前の commit（PR の途中の commit で足して後の commit で消した ELF）と、ELF でない実行ファイル（Mach-O・PE・wasm）、圧縮した ELF、git LFS のポインタの先。main は squash でマージするので、途中の commit は main の履歴に入らない。ただし検査は push のあとの CI で走るので、push した PR の branch には残る。防ぐのは、手元で commit の前に回したときだけである。
- この検査は `tests/lib/scope.sh` のいつもの分に置く。実行ファイルを `docs/` の下などに足した、文書だけと判定される PR でも走る。
- 根で焼いた `andon` と `kanban`（`go build ./cmd/andon`・`./cmd/kanban`）は `.gitignore` に足す。
- 消すのは今の tree からだけで、履歴は書き換えない（force push も filter-repo もしない）。前の commit には ELF が残る。

捨てた案:

- **`tests/public.sh` に足す**: `public.sh` は worktree の全部のファイルを `find` で読む。手元で根に焼いた追跡していない `andon` に当たって落ちる。追跡したかを見るには git の index を読む別の検査がよい。
- **履歴から消す**: 公開された commit の id が変わり、外の参照と PR が壊れる。中身は秘密ではなく、残るのは大きさだけなので、書き換えの害の方が大きい。
