#!/bin/sh
# Renders build/appicon.png, the application icon, from frontend/favicon.svg.
#
# The application icon is the favicon with the transparent margin that macOS
# expects around an icon: an 824 pixel tile on a 1024 pixel canvas.
#
# Needs macOS (sips) and ImageMagick (magick). ImageMagick's own SVG renderer
# loses the gradient and the strokes, so sips does the rendering.
set -eu
cd "$(dirname "$0")"

tile=$(mktemp -t mutascope-icon).png
trap 'rm -f "$tile"' EXIT

sips -s format png ../frontend/favicon.svg --out "$tile" >/dev/null
magick "$tile" -resize 824x824 -background none -gravity center -extent 1024x1024 -strip appicon.png
