#!/bin/bash
# Fails if either module links Mutagen code under the SSPL.
set -euo pipefail
cd "$(dirname "$0")/.."

for module in . ui; do
  for os in linux darwin windows; do
    # Build tags swap files, so both sets count: a plain build and a release
    # with all tests.
    for tags in "" production,integration,desktop; do
      # A separate command, so that a failing "go list" ends the script.
      packages=$(GOOS=$os go -C "$module" list -deps -test -tags "$tags" ./...)
      if [[ $packages == */sspl/* ]]; then
        echo "SSPL-licensed Mutagen code is imported by module $module on $os, tags \"$tags\":"
        grep /sspl/ <<< "$packages"
        exit 1
      fi
    done
  done
done
