#!/usr/bin/env bash
# Makes every icon from the drawings in apps/mac/Icon. The results are
# committed, so app builds don't need to redraw them. Run on a Mac after
# changing a drawing:
#
#   icon.svg         the app icon, from 48 pixels up
#   icon-small.svg   without the tile and with a bigger head: small sizes,
#                    the favicons and the logo in the web viewer and website
#   icon-16.svg      drawn pixel by pixel
#
# The logo in the Windows app's title bar is a copy of icon-small.svg in
# apps/windows/TodoForAI/Glyph.cs: change it by hand.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
src="$root/apps/mac/Icon"
windows="$root/apps/windows/TodoForAI"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT

sizes=(16 20 24 32 40 48 64 128 256 512 1024)
draw=()
for s in "${sizes[@]}"; do
  svg=icon.svg
  if ((s < 48)); then svg=icon-small.svg; fi
  if ((s == 16)); then svg=icon-16.svg; fi
  draw+=("$s" "$src/$svg" "$work/$s.png")
done
swift "$src/draw-icon.swift" "${draw[@]}"

set_dir="$work/AppIcon.iconset"; mkdir "$set_dir"
for s in 16 32 128 256 512; do
  cp "$work/$s.png" "$set_dir/icon_${s}x${s}.png"
  cp "$work/$((s*2)).png" "$set_dir/icon_${s}x${s}@2x.png"
done
iconutil -c icns "$set_dir" -o "$src/AppIcon.icns"
cp "$work/1024.png" "$src/AppIcon.png"
cp "$work/256.png" "$windows/NotificationIcon.png"

# The .ico has the sizes Windows uses for the tray, taskbar, Explorer and the
# installer, each stored as PNG, which Windows Vista and later read.
python3 - "$work" "$windows/AppIcon.ico" <<'PY'
import struct, sys
work, out = sys.argv[1:]
sizes = [16, 20, 24, 32, 40, 48, 64, 256]
images = [open(f"{work}/{s}.png", "rb").read() for s in sizes]
head, offset = struct.pack("<HHH", 0, 1, len(sizes)), 6 + 16 * len(sizes)
for s, data in zip(sizes, images):
    head += struct.pack("<BBBBHHII", s % 256, s % 256, 0, 0, 1, 32, len(data), offset)
    offset += len(data)
open(out, "wb").write(head + b"".join(images))
PY

cp "$src/icon-small.svg" "$root/apps/viewer/public/favicon.svg"
cp "$src/icon-small.svg" "$root/marketing-website/public/favicon.svg"
echo "made the icons"
