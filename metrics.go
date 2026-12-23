package main

import (
	"fmt"
	"math"
	"strings"
)

// Each line carries cores, total and idle ticks, RAM bytes used and total,
// machine architecture and GPU percent (-1 when unavailable).
const linuxScript = `
set -e
export LC_ALL=C
arch=$(uname -m)
while :; do
 awk -v arch="$arch" '
 $1=="cpu" {for(i=2;i<=9;i++) t+=$i; idle=$5+$6}
 $1~/^cpu[0-9]+$/ {cores++}
 $1=="MemTotal:" {mem=$2}
 $1=="MemAvailable:" {avail=$2; ok=1}
 $1=="intr" {exit}
 END {if(!ok || !cores) exit 1
 printf "%d %.0f %.0f %.0f %.0f %s -1\n",cores,t,idle,(mem-avail)*1024,mem*1024,arch}
 ' /proc/meminfo /proc/stat
 sleep "$1"
done
`

// iostat computes interval CPU deltas. Discard its since-boot average.
// With default output the three load averages follow the idle percentage.
const macScript = `
set -e
export LC_ALL=C
cores=$(sysctl -n hw.logicalcpu)
mem=$(sysctl -n hw.memsize)
arch=$(uname -m)
gpu=-1
probe=0
if [ "$arch" = arm64 ]; then probe=1; fi
first=1
iostat -w "$1" | while read -r line; do
 case "$line" in [0-9]*) ;; *) continue ;; esac
 if [ "$probe" = 1 ]; then
  gpu=$(ioreg -r -c AGXAccelerator -l | awk -F '"Device Utilization %"=' 'NF>1 {print $2+0; exit}')
  if [ -z "$gpu" ]; then gpu=-1; probe=0; fi
 fi
 vm_stat | awk -v line="$line" -v first="$first" -v cores="$cores" -v mem="$mem" -v gpu="$gpu" -v arch="$arch" '
 /page size of/ {size=$8}
 /^Anonymous pages:|^Pages wired down:|^Pages occupied by compressor:/ {used+=$NF}
 END {
  n=split(line,a)
  if(!size || !used || n<6) exit 1
  printf "%d %d %d %.0f %.0f %s %d\n",cores,first?0:100,first?0:a[n-3],size*used,mem,arch,gpu
 }'
 first=0
done
`

type metrics struct {
	cores                    int
	ticks, idle, used, total int64
	arch                     string
	gpu                      int
	cpu                      float64
}

func parse(line string, mac bool, prev metrics) (metrics, error) {
	var m metrics
	_, err := fmt.Fscan(strings.NewReader(line), &m.cores, &m.ticks, &m.idle, &m.used, &m.total, &m.arch, &m.gpu)
	if err != nil || m.cores <= 0 || m.total <= 0 || m.used < 0 || m.used > m.total || unsafeName.MatchString(m.arch) || m.ticks < 0 || m.idle < 0 || m.idle > m.ticks || m.gpu < -1 || m.gpu > 100 {
		return metrics{}, fmt.Errorf("invalid sample")
	}
	m.cpu = -1
	if mac {
		prev = metrics{}
	} else if prev.ticks == 0 {
		return m, nil
	}
	if dt := m.ticks - prev.ticks; dt > 0 {
		m.cpu = math.Max(0, math.Min(100, 100*(1-float64(m.idle-prev.idle)/float64(dt))))
	}
	return m, nil
}
