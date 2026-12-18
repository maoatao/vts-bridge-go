#!/usr/bin/env bash
# Build a proper macOS .app bundle with the spaced display name and icon, then
# package it as a versioned zip. Run on macOS with a C toolchain.
set -euo pipefail

cd "$(dirname "$0")/.."
version="${VERSION:-1.1.1}"
goarch="$(go env GOARCH)"
app="dist/macos/VTube Studio Bridge.app"
artifact_name="VTubeStudioBridge_${version}_macos_${goarch}.zip"
artifact_path="dist/${artifact_name}"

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

# The release asset is a zip of the .app bundle (the architecture is the host
# GOARCH because the macOS Wails frontend uses cgo).
rm -f "$artifact_path"
ditto -c -k --sequesterRsrc --keepParent "$app" "$artifact_path"

if command -v sha256sum >/dev/null 2>&1; then
  (cd dist && sha256sum "$artifact_name" > "${artifact_name}.sha256")
else
  (cd dist && shasum -a 256 "$artifact_name" > "${artifact_name}.sha256")
fi
echo "Packaged: $artifact_path"
cat "dist/${artifact_name}.sha256"
