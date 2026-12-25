#!/bin/sh
# Tests kernel-check.sh with a false docker: a run that fails must not pass, and a "not close" one must.
set -eu
cd "$(dirname "$0")/.."
stub=$(mktemp -d)
trap 'rm -rf "$stub"' EXIT
false_docker() { # what "docker run" does
  # shellcheck disable=SC2016 # $1 belongs to the false docker
  printf '#!/bin/sh\nif [ "$1" = version ]; then echo amd64; exit; fi\n%s\n' "$1" >"$stub/docker"
  chmod +x "$stub/docker"
}
false_docker 'echo "mkdir: cannot create directory" >&2; exit 1'
if PATH="$stub:$PATH" scripts/kernel-check.sh >/dev/null; then
  echo "MISSED  a container that could not start its test passed"
  exit 1
fi
echo "caught  a container that could not start its test"
false_docker 'echo "throttling: not close, more than 10 points apart"; exit 1'
PATH="$stub:$PATH" scripts/kernel-check.sh >/dev/null
echo "passed  a real result that is not close"
