#!/usr/bin/env bash
# Runs the Mac app's tests (apps/mac/Tests). With only the Command Line Tools
# installed, Swift Testing sits in a folder SwiftPM doesn't look in by itself.
#
#   scripts/test-mac-app.sh
#   TODO_TEST_HOME=/data/folder scripts/test-mac-app.sh   # also against that
#                    test server (it adds and deletes a to-do; never the real one)
set -euo pipefail
cd "$(dirname "$0")/.."
flags=()
clt=/Library/Developer/CommandLineTools/Library/Developer
if [[ "$(xcode-select -p)" == /Library/Developer/CommandLineTools && -d "$clt/Frameworks/Testing.framework" ]]; then
  flags=(-Xswiftc -F -Xswiftc "$clt/Frameworks" -Xlinker -F -Xlinker "$clt/Frameworks"
         -Xlinker -rpath -Xlinker "$clt/Frameworks" -Xlinker -rpath -Xlinker "$clt/usr/lib")
fi
swift test --package-path apps/mac ${flags[@]+"${flags[@]}"} "$@"
