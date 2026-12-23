#!/usr/bin/env bash
# Builds a Mac release into dist/release/ and writes the Sparkle update
# feed (marketing-website/public/appcast.xml, served on GitHub Pages).
# The Release workflow (.github/workflows/release.yml) runs this when a
# v* tag is pushed; it also works on a Mac:
#
#   SPARKLE_BIN=/path/to/Sparkle/bin scripts/release.sh 0.2.0
#
# SPARKLE_BIN: the bin/ folder of the Sparkle release tarball (sign_update).
# The update-signing key comes from SPARKLE_PRIVATE_KEY if set (CI), else
# from the login Keychain (account "todo-for-ai", made by generate_keys).
#
# With SIGN_IDENTITY="Developer ID Application: …" the app and the .dmg are
# also notarized and stapled. That needs either NOTARY_PROFILE (a profile
# saved with `notarytool store-credentials`) or NOTARY_KEY_PATH, NOTARY_KEY_ID
# and NOTARY_ISSUER_ID (an App Store Connect API key). Without SIGN_IDENTITY
# the build is ad-hoc signed and not notarized.
set -euo pipefail

version="${1:?usage: scripts/release.sh <version, e.g. 0.2.0>}"
version="${version#v}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "version must look like 1.2.3" >&2; exit 1; }
: "${SPARKLE_BIN:?set SPARKLE_BIN to the bin/ folder of the Sparkle release}"

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
repo_url="https://github.com/niranjangirhe/To-do-for-AI"
out="dist/release"
app="dist/To-do for AI.app"
dmg="To-do-for-AI-$version.dmg"
zip="To-do-for-AI-$version-mac.zip"

identity="${SIGN_IDENTITY:--}"
notary=()
if [[ "$identity" != "-" ]]; then
  if [[ -n "${NOTARY_PROFILE:-}" ]]; then
    notary=(--keychain-profile "$NOTARY_PROFILE")
  else
    : "${NOTARY_KEY_PATH:?set NOTARY_PROFILE, or NOTARY_KEY_PATH, NOTARY_KEY_ID and NOTARY_ISSUER_ID}"
    : "${NOTARY_KEY_ID:?set NOTARY_KEY_ID}"
    : "${NOTARY_ISSUER_ID:?set NOTARY_ISSUER_ID}"
    notary=(--key "$NOTARY_KEY_PATH" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER_ID")
  fi
fi

# Sends a .zip or .dmg to Apple and waits. Anything but "Accepted" stops the
# release and prints Apple's log, which names the offending files.
notarize() {
  local result id status
  result="$(xcrun notarytool submit "$1" "${notary[@]}" --wait --timeout 1h --output-format json)" || true
  id="$(plutil -extract id raw -o - - <<<"$result" 2>/dev/null)" || id=""
  status="$(plutil -extract status raw -o - - <<<"$result" 2>/dev/null)" || status=""
  if [[ "$status" != "Accepted" ]]; then
    echo "notarizing $1 failed: $result" >&2
    if [[ -n "$id" ]]; then xcrun notarytool log "$id" "${notary[@]}" >&2 || true; fi
    return 1
  fi
}

VERSION="$version" scripts/build-mac-app.sh
build_number="$(plutil -extract CFBundleVersion raw "$app/Contents/Info.plist")"

rm -rf "$out"; mkdir -p "$out/stage"
if [[ "$identity" != "-" ]]; then
  # The app first, so the copies in both the .dmg and the zip carry the ticket.
  echo "==> notarize the app"
  ditto -c -k --keepParent "$app" "$out/notarize.zip"
  notarize "$out/notarize.zip"
  rm "$out/notarize.zip"
  xcrun stapler staple "$app"
  xcrun stapler validate "$app"
  spctl --assess --type execute -vv "$app"
fi

echo "==> packages"
ditto "$app" "$out/stage/To-do for AI.app"
ln -s /Applications "$out/stage/Applications"
hdiutil create -quiet -volname "To-do for AI $version" -srcfolder "$out/stage" \
  -fs HFS+ -format UDZO "$out/$dmg"
rm -rf "$out/stage"
hdiutil verify -quiet "$out/$dmg"
if [[ "$identity" != "-" ]]; then
  echo "==> notarize the .dmg"
  codesign --timestamp --sign "$identity" "$out/$dmg"
  notarize "$out/$dmg"
  xcrun stapler staple "$out/$dmg"
  xcrun stapler validate "$out/$dmg"
fi
# Sparkle installs updates from the zip (ditto keeps the bundle's symlinks).
ditto -c -k --keepParent "$app" "$out/$zip"

echo "==> update signature"
if [[ -n "${SPARKLE_PRIVATE_KEY:-}" ]]; then
  sig="$(printf '%s' "$SPARKLE_PRIVATE_KEY" | "$SPARKLE_BIN/sign_update" --ed-key-file - "$out/$zip")"
else
  sig="$("$SPARKLE_BIN/sign_update" --account todo-for-ai "$out/$zip")"
fi
# sig is: sparkle:edSignature="…" length="…"
[[ "$sig" == sparkle:edSignature=* ]] || { echo "sign_update failed: $sig" >&2; exit 1; }

echo "==> appcast"
# The feed lists only the newest version: Sparkle needs nothing more.
cat >marketing-website/public/appcast.xml <<XML
<?xml version="1.0" encoding="utf-8"?>
<!-- Written by scripts/release.sh; read by the Mac app (Sparkle). -->
<rss version="2.0" xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle">
  <channel>
    <title>To-do for AI</title>
    <link>$repo_url</link>
    <item>
      <title>To-do for AI $version</title>
      <pubDate>$(LC_ALL=C date -u "+%a, %d %b %Y %H:%M:%S +0000")</pubDate>
      <sparkle:version>$build_number</sparkle:version>
      <sparkle:shortVersionString>$version</sparkle:shortVersionString>
      <sparkle:minimumSystemVersion>14.0</sparkle:minimumSystemVersion>
      <sparkle:releaseNotesLink>$repo_url/releases/tag/v$version</sparkle:releaseNotesLink>
      <enclosure url="$repo_url/releases/download/v$version/$zip" type="application/octet-stream" $sig/>
    </item>
  </channel>
</rss>
XML
xmllint --noout marketing-website/public/appcast.xml

(cd "$out" && shasum -a 256 "$dmg" "$zip" >SHA256SUMS.txt)
echo "==> $out"
ls -lh "$out" | tail -n +2
