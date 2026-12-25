#!/bin/bash
# Runs the checks of CI on this computer, side by side.
#
# With --desktop it also runs the application, which opens a window for a few
# seconds. Needs golangci-lint 2.16 and mutagen 0.18.1 on PATH.
set -uo pipefail
cd "$(dirname "$0")/.."

desktop=
case "$*" in
  "") ;;
  --desktop) desktop=yes ;;
  *) echo "usage: scripts/check.sh [--desktop]" >&2; exit 2 ;;
esac

logs=$(mktemp -d)
names=()
pids=()

# With job control each check gets a process group of its own, so that an
# interrupted run can end the checks with everything they started.
set -m
stop() {
  for pid in "${pids[@]}"; do
    kill -- "-$pid" 2>/dev/null
  done
  wait
  rm -rf "$logs"
}
trap stop EXIT
trap 'exit 130' INT TERM

# check runs a command in the background, under a name.
check() {
  local name=$1
  shift
  "$@" > "$logs/$name" 2>&1 &
  names+=("$name")
  pids+=($!)
}

lint() {
  cd "$1" && golangci-lint run --allow-parallel-runners && go mod tidy -diff
}

check test go test -race ./...
check integration go test -race -tags integration ./internal/daemon
check build go build -o "$logs/bin/" ./cmd/mutascope
check ui-test go -C ui test -race ./...
check lint lint .
check ui-lint lint ui
# The other systems are compiled only. Linux needs GTK for the UI.
check vet-linux env GOOS=linux go vet ./...
check vet-windows env GOOS=windows go vet ./...
check ui-vet-windows env GOOS=windows go -C ui vet ./...
check sspl scripts/check-sspl.sh
if [ -n "$desktop" ]; then
  check desktop go -C ui test -count=1 -tags desktop .
fi

failed=0
for i in "${!names[@]}"; do
  if wait "${pids[$i]}"; then
    echo "ok    ${names[$i]}"
  else
    echo "FAIL  ${names[$i]}"
    sed 's/^/      /' "$logs/${names[$i]}"
    failed=1
  fi
done
exit $failed
