#!/usr/bin/env bash
# Draws apps/mac/Dmg/background.tiff again, after changing background.swift.
# The icons' places are in scripts/make-dmg.py.
set -euo pipefail
cd "$(dirname "$0")/.."
swift apps/mac/Dmg/background.swift apps/mac/Dmg/background.tiff
