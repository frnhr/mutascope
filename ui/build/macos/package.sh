#!/bin/bash
# Builds Mutascope.app for this Mac's processor, in the given directory.
# Without one it goes to dist/ in the root of the repository.
set -euo pipefail
source=$(cd "$(dirname "$0")" && pwd)
output=${1:-$source/../../../dist}

# The oldest macOS that Go 1.26 supports; also in Info.plist.
export MACOSX_DEPLOYMENT_TARGET=12.0
export CGO_CFLAGS="-O2 -g -mmacosx-version-min=12.0"
export CGO_LDFLAGS="-mmacosx-version-min=12.0"

mkdir -p "$output"
output=$(cd "$output" && pwd)
# Built beside its destination, so that moving it there is only a rename.
work=$(mktemp -d "$output/.mutascope.XXXXXX")
trap 'rm -rf "$work"' EXIT
app=$work/Mutascope.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Helpers" "$app/Contents/Resources"
version=$(git -C "$source" describe --tags --always --dirty)

go -C "$source/../.." build -tags production -trimpath -ldflags="-s -w" -o "$app/Contents/MacOS/Mutascope" .
CGO_ENABLED=0 go -C "$source/../../.." build -trimpath \
  -ldflags="-s -w -X github.com/frnhr/mutascope/internal/cli.version=$version" \
  -o "$app/Contents/Helpers/mutascope" ./cmd/mutascope

cp "$source/Info.plist" "$app/Contents/Info.plist"
plutil -replace CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"

iconset=$work/Mutascope.iconset
mkdir "$iconset"
for size in 16 32 128 256 512; do
  for scale in 1 2; do
    suffix=
    [ $scale = 2 ] && suffix=@2x
    pixels=$((size * scale))
    sips -z $pixels $pixels "$source/../appicon.png" --out "$iconset/icon_${size}x${size}$suffix.png" >/dev/null
  done
done
iconutil -c icns -o "$app/Contents/Resources/Mutascope.icns" "$iconset"

# Signed without an identity. That is enough on this Mac, but macOS blocks a
# downloaded copy.
codesign --sign - --identifier io.github.frnhr.mutascope.cli "$app/Contents/Helpers/mutascope"
codesign --sign - "$app"

rm -rf "$output/Mutascope.app"
mv "$app" "$output/"
echo "$output/Mutascope.app"
