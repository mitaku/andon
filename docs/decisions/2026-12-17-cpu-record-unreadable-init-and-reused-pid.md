# CPU の記録は、pid 1 が読めない回を baseline にし、読んだあとで pid の使い直しを照らす

- 日付: 2026-12-17
- 出典: セルの CPU の記録を直した PR の調べ。`internal/dispatcher/cpu.go` と `docs/dispatcher.md` の CPU の記録の「行の形」「プロセスの分け方」「課題の印」。

CPU の記録（`internal/dispatcher/cpu.go` の `RecordCPU`）は、`/proc/1/stat` が読めない回を `baseline: true` にする。前の記録も pid 1 を読めなかったとき、pid 1 の組が空どうしで「前と同じ」と見なして差を出していたが、空ではコンテナが起き直したかを見分けられない。読めない回が続くと全部の行が baseline になるので、読めないことを dispatcher のログに 1 行出す（同じ理由は繰り返さない）。

コマンドの頭（`cmdline`・`comm`）と作業フォルダ（`cwd`）と herdr-core hold の見分けは、`/proc/<pid>/stat` を読んだあとで読む。読んだあとで `stat` の起動の時刻を読み直し、`stat` を読んだときと違えば、その pid は間に別のプロセスに使い直されたので、頭も課題の印も付けない（hold とも見なさない）。同じ pid の起動の時刻（10 ms の tick）は使い直すたびに増えるか同じで、同じになるのは 10 ms の中で pid を一巡して同じ番号を割り当てたときだけなので、起きないと見る。そのため、読んだあとの照らしで同じなら、読んだものは `stat` を読んだプロセスのものである。時間は `stat` を読んだプロセスの分として数え、課題の印は `stat` で読んだ親から引く。

課題の印の id の接頭字は、`andon project create` が許す形（英大文字で始まる英大文字と数字）と同じにする。前は英大文字だけで、`A2-0001` のような課題に印が付かなかった。

Chief Engineer は `andon design start` が切った worktree を作業フォルダに起動されるので、記録では課題の番号が付く。`docs/dispatcher.md` が課題に属さないプロセスに Chief Engineer を挙げていたのを直し、kanban の `profile` で見分けると書く。
