#!/bin/sh
# Puts one deliberate fault at a time into a copy of the program. The tests must fail for each one.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
missed=0
fault() { # name, file, text, replacement
  cp ./*.go go.mod "$work/"
  FROM=$3 TO=$4 perl -0pi -e 's/\Q$ENV{FROM}\E/$ENV{TO}/ or die "text not found: $ENV{FROM}\n"' "$work/$2"
  (cd "$work" && go vet . >/dev/null) || { echo "does not compile: $1"; exit 1; }
  if (cd "$work" && go test -timeout 60s . >/dev/null 2>&1); then
    echo "MISSED  $1"
    missed=1
  else
    echo "caught  $1"
  fi
}
fault "the pool is never filled again" model.go 'pool = min(pool+l.Quota, l.Quota+l.Burst)' 'pool += 0'
fault "unused quota is saved without a cap" model.go 'min(pool+l.Quota, l.Quota+l.Burst)' 'pool + l.Quota'
fault "burst is ignored" model.go 'l.Quota+l.Burst)' 'l.Quota)'
fault "a CPU keeps its unused slice" model.go 'pool += c.runtime - keep' 'pool += 0'
fault "returned time is invented" model.go 'c.runtime = keep' 'c.runtime = keep + msec'
fault "returned time wakes nobody" model.go 'if limited && pool > slice {' 'if false {'
fault "throttled periods are counted as normal" model.go 'out.Throttled++' 'out.Throttled += 0'
fault "idle periods are counted" model.go 'timerOn = false' 'timerOn = true'
fault "the queue is skipped when workers go idle together" model.go 'busy == 0 && len(waiting) == 0 &&' 'busy == 0 &&'
fault "threads that share a CPU never take turns" model.go 'c.turn >= timeslice' 'false'
fault "latency ignores the time in the queue" model.go 'done[tk.req] = t + ran - reqs[tk.req].At' 'done[tk.req] = t + ran - reqs[tk.req].At/2'
fault "a request is done after its first part" model.go 'parts[tk.req]--; parts[tk.req] == 0' 'parts[tk.req]--; parts[tk.req] == s.Split-1'
fault "overload is not noticed" main.go 'o.rps*o.cpuMS/1000 >= room' 'false'
fault "the target is ignored" main.go 'if p99 > target {' 'if p99 < 0 {'
fault "every comparison is close" main.go 'math.Abs(a-b) <= tolerance' 'true'
fault "a short check is trusted" main.go 'real.Periods < 50' 'false'
exit $missed
