#!/usr/bin/env bash
# Renders apps/mac/Icon/draw-icon.swift into apps/mac/Icon/AppIcon.icns
# (committed, so app builds don't need to redraw it). Run after changing it.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
swift "$root/apps/mac/Icon/draw-icon.swift" "$work/icon.png" >/dev/null
set_dir="$work/AppIcon.iconset"; mkdir "$set_dir"
for s in 16 32 128 256 512; do
  sips -z $s $s "$work/icon.png" --out "$set_dir/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) "$work/icon.png" --out "$set_dir/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$set_dir" -o "$root/apps/mac/Icon/AppIcon.icns"
cp "$work/icon.png" "$root/apps/mac/Icon/AppIcon.png"
echo "apps/mac/Icon/AppIcon.icns"
