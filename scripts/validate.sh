#!/bin/sh
# Runs described work for real in a limited container and compares the model with the kernel.
#
#   scripts/validate.sh QUOTA_MS PERIOD_MS BURST_MS [burn options]     one run
#   scripts/validate.sh all                                            the runs in docs/validation.md
#
# QUOTA_MS 0 means no limit. Needs Go and Docker on cgroup v2. A run with a burst needs --privileged,
# because Docker has no option for it. That gives the image full access to the Docker host, so use an
# image you trust. The container gets priority over other containers, so that the
# comparison is about the limit and not about its neighbours. IMAGE chooses the image: any Linux image with a shell.
set -eu
cd "$(dirname "$0")/.."
IMAGE=${IMAGE:-alpine:3.22}
work=$(mktemp -d "$PWD/.validate.XXXXXX") # inside the project, because some Docker setups share only the home folder
trap 'rm -rf "$work"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=$(docker version -f '{{.Server.Arch}}') go build -o "$work/throttleproof" .

run() {
  quota=$1 period=$2 burst=$3
  shift 3
  echo "== quota $quota ms, period $period ms, burst $burst ms: $*"
  if [ "$burst" = 0 ]; then
    set -- /w/throttleproof burn "$@"
    if [ "$quota" = 0 ]; then
      docker run --rm --cgroupns private --network none --read-only --tmpfs /tmp --cpu-shares 100000 -v "$work:/w:ro" "$IMAGE" "$@"
    else
      docker run --rm --cgroupns private --network none --read-only --tmpfs /tmp --cpu-shares 100000 -v "$work:/w:ro" --cpu-period "${period}000" --cpu-quota "${quota}000" "$IMAGE" "$@"
    fi
  else
    # A child group of this container's own group, so that nothing outside it is changed.
    docker run --rm --cgroupns private --network none --read-only --tmpfs /tmp --cpu-shares 100000 --privileged -v "$work:/w:ro" "$IMAGE" sh -euc '
      cd /sys/fs/cgroup
      mkdir init limited
      echo $$ > init/cgroup.procs
      echo +cpu > cgroup.subtree_control
      echo "${1}000 ${2}000" > limited/cpu.max
      echo "${3}000" > limited/cpu.max.burst
      shift 3
      echo $$ > limited/cgroup.procs
      exec /w/throttleproof burn --cgroup /sys/fs/cgroup/limited "$@"' sh "$quota" "$period" "$burst" "$@"
  fi
}

if [ "${1:-}" != all ]; then
  run "$@"
  exit
fi
failed=0
while read -r line; do
  # shellcheck disable=SC2086 # the words of a line are the arguments
  run $line </dev/null || failed=1
done <scripts/validation-runs.txt
exit $failed
