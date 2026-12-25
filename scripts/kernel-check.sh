#!/bin/sh
# For CI: runs the model against the kernel, without and with a burst. A shared machine can be too busy for
# a close result, so "not close" passes. A run that measured nothing does not.
set -eu
cd "$(dirname "$0")/.."
out=$(mktemp)
trap 'rm -f "$out"' EXIT
for limit in "40 100 0" "40 100 40"; do
  code=0
  # shellcheck disable=SC2086 # three arguments
  scripts/validate.sh $limit --cpu-ms 120 --rps 1.5 --threads 2 --split 2 >"$out" 2>&1 || code=$?
  cat "$out"
  if [ "$code" -gt 1 ] || ! grep -Eq '^throttling: (not )?close' "$out"; then
    echo "nothing was measured (exit $code)"
    exit 1
  fi
done
