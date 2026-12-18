#!/usr/bin/env bash
# Build a proper local macOS .app bundle with the spaced display name and icon.
# This is for local development/preview; Windows remains the release target.
set -euo pipefail

cd "$(dirname "$0")/.."
version="${VERSION:-1.1.0}"
app="dist/macos/VTube Studio Bridge.app"

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

# Wails' macOS frontend needs cgo and Xcode Command Line Tools.
CGO_ENABLED=1 go build -trimpath -tags production \
  -ldflags="-s -w -X main.version=${version}" \
  -o "$app/Contents/MacOS/VTube Studio Bridge" .

cp build/appicon.icns "$app/Contents/Resources/AppIcon.icns"
sed "s/@VERSION@/${version}/g" build/macos/Info.plist > "$app/Contents/Info.plist"

# Ad-hoc signing helps LaunchServices/Dock pick up the display name and icon.
if command -v codesign >/dev/null 2>&1; then
  codesign --force --deep --sign - "$app" >/dev/null 2>&1 || true
fi

echo "Built: $app"
