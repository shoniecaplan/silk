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
delay=0.25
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
 sleep "$delay" 2>/dev/null || sleep 1
 delay=$1
done
`

// macOS iostat takes whole-second intervals. For startup only, read the
// four HOST_CPU_LOAD_INFO counters through the built-in JavaScript bridge.
const macInitialCPU = `
ObjC.bindFunction("mach_host_self", ["unsigned int", []])
ObjC.bindFunction("host_statistics", ["int", ["unsigned int","int","void *","void *"]])
const host = $.mach_host_self()
const data = $.NSMutableData.dataWithLength(16)
const count = $.NSMutableData.dataWithLength(4)
count.mutableBytes[0] = 4
function ticks() {
    if ($.host_statistics(host, 3, data.mutableBytes, count.mutableBytes)) throw Error()
    const b = data.mutableBytes
    // Little-endian uint32 counters in user, system, idle, nice order.
    return [0,4,8,12].map(i => (b[i] | b[i+1]<<8 | b[i+2]<<16 | b[i+3]<<24) >>> 0)
}
const before = ticks()
$.NSThread.sleepForTimeInterval(0.25)
const delta = ticks().map((n,i) => (n-before[i]) >>> 0)
const total = delta.reduce((a,b) => a+b)
if (!total) throw Error()
Math.round(100 * delta[2] / total)
`

const macScript = `
set -e
export LC_ALL=C
cores=$(sysctl -n hw.logicalcpu)
mem=$(sysctl -n hw.memsize)
arch=$(uname -m)
gpu=-1
probe=0
if [ "$arch" = arm64 ]; then probe=1; fi
sample() {
 if [ "$probe" = 1 ]; then
  gpu=$(ioreg -r -c AGXAccelerator -l | awk -F '"Device Utilization %"=' 'NF>1 {print $2+0; exit}')
  if [ -z "$gpu" ]; then gpu=-1; probe=0; fi
 fi
 vm_stat | awk -v ticks="$1" -v idle="$2" -v cores="$cores" -v mem="$mem" -v gpu="$gpu" -v arch="$arch" '
 /page size of/ {size=$8}
 /^Anonymous pages:|^Pages wired down:|^Pages occupied by compressor:/ {used+=$NF}
 END {
  if(!size || !used) exit 1
  printf "%d %d %d %.0f %.0f %s %d\n",cores,ticks,idle,size*used,mem,arch,gpu
 }'
}
# Ignore iostat's first (since-boot) row. Idle precedes three load averages.
intervals() {
 skip=1
 while read -r line; do
  case "$line" in [0-9]*) ;; *) continue ;; esac
  if [ "$skip" = 1 ]; then skip=0; continue; fi
  set -- $line
  while [ "$#" -gt 4 ]; do shift; done
  [ "$#" -eq 4 ] && sample 100 "$1"
 done
}
sample 0 0
if idle=$(osascript -l JavaScript -e '` + macInitialCPU + `' 2>/dev/null); then
 sample 100 "$idle"
else
 iostat -w 1 -c 2 | intervals
fi
iostat -w "$1" | intervals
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
