#!/usr/bin/env bash
# tests/lib/cpus.sh
#
# 検査を並べる数の既定を1行で出す（tests/lib/run-tests.sh と tests/schema.sh が使う）。
# cgroup v2 の cpu.max（ANDON_CPU_MAX。既定は /sys/fs/cgroup/cpu.max）が「<quota> <period>」なら、quota ÷ period を
# 切り上げた数（1 以上）。docker の --cpus はここに出るが、nproc は見ない。cpu.max が無い・読めない・「max」・数でない
# ときは nproc（それも打てなければ 2）。cgroup v1 は読まない。
#   --headroom（tests/lib/run-tests.sh が使う）: cpu.max の数から 4 分の 1（切り捨て）を引いた数を出す（8 → 6、4 → 3、
#   3 以下はそのまま）。上限まで並べると上限に当たって絞られ、同じセルのエージェントと dispatcher も一緒に止まるので、
#   残りを空ける。nproc で決まるとき（CI の runner など cpu.max に上限が無いとき）は引かない。
set -uo pipefail
headroom=false
[ "${1:-}" = --headroom ] && headroom=true

max=${ANDON_CPU_MAX:-/sys/fs/cgroup/cpu.max}
quota='' period=''
[ -r "$max" ] && read -r quota period <"$max" 2>/dev/null
if [[ "$quota" =~ ^[0123456789]+$ && "$period" =~ ^[0123456789]+$ ]] && [ "$period" -gt 0 ]; then
  n=$(((quota + period - 1) / period))
  [ "$n" -ge 1 ] || n=1
  [ "$headroom" = true ] && n=$((n - n / 4))
  echo "$n"
else
  nproc 2>/dev/null || echo 2
fi
