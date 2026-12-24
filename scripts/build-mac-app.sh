#!/usr/bin/env bash
# Builds "To-do for AI.app" into dist/: the Swift menu-bar app plus a
# universal `todo` binary (arm64 + x86_64) and Postgres inside the bundle.
# Needs Go, Node (for the web viewer) and the Xcode Command Line Tools.
#
#   scripts/build-mac-app.sh            # ad-hoc signed, runs on this Mac
#   SIGN_IDENTITY="Developer ID Application: …" scripts/build-mac-app.sh
#   SKIP_WEB=1 scripts/build-mac-app.sh # reuse the last web viewer build
#   DIST_DIR=/some/folder …             # build there instead of dist/, e.g.
#                                       # while the app in dist/ is running
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

sha="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
dirty="$(git diff --quiet HEAD 2>/dev/null || echo ".dirty.$(date +%s)")"
version="${VERSION:-0.2.0-dev+${sha}${dirty}}"
short_version="${version%%[-+]*}"           # CFBundleShortVersionString: digits only
build_number="${BUILD_NUMBER:-$(git rev-list --count HEAD 2>/dev/null || echo 1)}"
identity="${SIGN_IDENTITY:--}"              # "-" = ad-hoc
timestamp="--timestamp"                     # notarization needs a secure timestamp
harden=1                                    # hardened runtime, also for notarization
if [[ "$identity" == "-" ]]; then
  timestamp="--timestamp=none"
  # Ad-hoc signatures have no team, so the hardened runtime's library
  # validation would refuse to load Sparkle.framework. Notarized builds
  # (Developer ID) keep it.
  harden=0
fi

# Liquid Glass comes from the macOS 26 SDK. With an older one the app would not
# compile, and older apps get no glass even on macOS 26.
sdk="$(xcrun --sdk macosx --show-sdk-version)"
if [[ "${sdk%%.*}" -lt 26 ]]; then
  echo "This needs the macOS 26 SDK (Xcode 26 or its Command Line Tools); found $sdk." >&2
  exit 1
fi

dist="${DIST_DIR:-$root/dist}"
app="$dist/To-do for AI.app"
work="$dist/.build"
rm -rf "$app" "$work"
mkdir -p "$work" "$app/Contents/MacOS" "$app/Contents/Resources"

echo "==> web viewer"
if [[ -z "${SKIP_WEB:-}" ]]; then
  make -s web
fi

echo "==> todo $version (universal)"
for arch in arm64 amd64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$work/todo-$arch" ./cmd/todo
done
lipo -create -output "$app/Contents/MacOS/todo" "$work/todo-arm64" "$work/todo-amd64"

echo "==> Postgres (the local database)"
go run ./internal/tools/fetchpg -platform darwin-universal
ditto build/postgres/darwin-universal "$app/Contents/Resources/postgres"

echo "==> app"
# A universal Swift build needs full Xcode; with only the Command Line
# Tools, build each architecture and join them.
swift_archs=(arm64 x86_64)
bins=()
bin_dirs=()
for arch in "${swift_archs[@]}"; do
  if swift build -c release --package-path apps/mac --arch "$arch" --scratch-path "$work/swift-$arch" >"$work/swift-$arch.log" 2>&1; then
    bin_dir="$(swift build -c release --package-path apps/mac --arch "$arch" --scratch-path "$work/swift-$arch" --show-bin-path)"
    bins+=("$bin_dir/TodoForAI")
    bin_dirs+=("$bin_dir")
  else
    echo "    skipping $arch (see $work/swift-$arch.log)"
  fi
done
if [[ ${#bins[@]} -eq 0 ]]; then
  for log in "$work"/swift-*.log; do
    echo "--- $log (last 40 lines)" >&2
    tail -n 40 "$log" >&2
  done
  echo "Swift build failed; see $work/swift-*.log" >&2
  exit 1
fi
lipo -create -output "$app/Contents/MacOS/TodoForAI" "${bins[@]}"

# Sparkle (updates). Its framework is already universal; the app finds it
# through the @executable_path/../Frameworks rpath set in Package.swift.
mkdir -p "$app/Contents/Frameworks"
ditto "${bin_dirs[0]}/Sparkle.framework" "$app/Contents/Frameworks/Sparkle.framework"

# The launchd agent that runs the server (SMAppService looks here).
mkdir -p "$app/Contents/Library/LaunchAgents"
cp apps/mac/LaunchAgents/ai.todo-for-ai.server.plist "$app/Contents/Library/LaunchAgents/"
plutil -lint -s "$app/Contents/Library/LaunchAgents/ai.todo-for-ai.server.plist"

cp apps/mac/Icon/AppIcon.icns "$app/Contents/Resources/"

echo "==> licenses"
# Shown by Settings > General. Fails when something in the app has no license
# listed (internal/tools/notices).
cp LICENSE "$app/Contents/Resources/LICENSE.txt"
go run ./internal/tools/notices -platform darwin -o "$app/Contents/Resources/THIRD-PARTY-NOTICES.txt"

sed -e "s/__VERSION__/$short_version/" -e "s/__BUILD__/$build_number/" apps/mac/Info.plist >"$app/Contents/Info.plist"
plutil -lint -s "$app/Contents/Info.plist"

echo "==> sign ($identity)"
sign() {
  if [[ "$harden" == 1 ]]; then
    codesign --force --options runtime "$timestamp" --sign "$identity" "$1"
  else
    codesign --force "$timestamp" --sign "$identity" "$1"
  fi
}
# Inside out: the nested binary first, then the bundle. Hardened runtime is
# required for notarization; the app isn't sandboxed (it runs `todo` and
# edits agent configs).
sparkle="$app/Contents/Frameworks/Sparkle.framework"
for part in \
  "$sparkle/Versions/B/XPCServices/Installer.xpc" \
  "$sparkle/Versions/B/XPCServices/Downloader.xpc" \
  "$sparkle/Versions/B/Autoupdate" \
  "$sparkle/Versions/B/Updater.app" \
  "$sparkle"; do
  sign "$part"
done
while IFS= read -r file; do
  sign "$file"
done < <(find "$app/Contents/Resources/postgres" -type f \( -path '*/bin/*' -o -name '*.dylib' \))
sign "$app/Contents/MacOS/todo"
sign "$app"
codesign --verify --strict "$app"

rm -rf "$work"
echo "==> $app"
lipo -archs "$app/Contents/MacOS/TodoForAI" | sed 's/^/    app:  /'
lipo -archs "$app/Contents/MacOS/todo" | sed 's/^/    todo: /'
du -sh "$app" | awk '{print "    size: " $1}'
