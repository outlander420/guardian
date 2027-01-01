#!/usr/bin/env bash
# Build a Guardian.app bundle and DMG for macOS.
# Usage: packaging/macos/package.sh <version> <amd64|arm64> <dist-dir>
set -euo pipefail

VERSION="${1:?version required}"
ARCH="${2:?arch required}"
DIST="${3:?dist dir required}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

APP="$DIST/Guardian.app"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp "$DIST/guardian" "$APP/Contents/MacOS/guardian"
chmod 0755 "$APP/Contents/MacOS/guardian"
cp internal/desktop/assets/icon.icns "$APP/Contents/Resources/icon.icns"
cp THIRD-PARTY-NOTICES.md "$APP/Contents/Resources/THIRD-PARTY-NOTICES.md"
cp LICENSE "$APP/Contents/Resources/LICENSE"
cp ui/fonts/OFL-SchibstedGrotesk.txt ui/fonts/OFL-IBMPlexMono.txt "$APP/Contents/Resources/"
sed "s/__VERSION__/${VERSION}/g" packaging/macos/Info.plist.tmpl > "$APP/Contents/Info.plist"

# Ad-hoc signing is free and satisfies local Gatekeeper checks; users still
# need to approve the unsigned/un-notarized app once in Privacy & Security.
codesign --force --deep --sign - "$APP"
codesign --verify --deep --strict "$APP"

STAGE="$DIST/dmg"
rm -rf "$STAGE"
mkdir -p "$STAGE"
cp -R "$APP" "$STAGE/Guardian.app"
ln -s /Applications "$STAGE/Applications"

OUT="$DIST/Guardian-${VERSION}-macos-${ARCH}.dmg"
rm -f "$OUT"
hdiutil create -volname "Guardian" -srcfolder "$STAGE" -ov -format UDZO "$OUT"
echo "$OUT"
