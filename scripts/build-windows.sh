#!/usr/bin/env bash
# Cross-compile the Wails desktop client for Windows from macOS/Linux.
# Requires Go 1.21+. No Wails CLI, Node or WebView2 SDK is needed to build.
set -euo pipefail

cd "$(dirname "$0")/.."
version="${VERSION:-1.1.0}"
artifact_name="VTubeStudioBridge_${version}_windows_amd64.exe"
artifact_path="dist/${artifact_name}"
mkdir -p dist

CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -tags "desktop,production" \
  -ldflags="-H windowsgui -s -w -X main.version=${version}" \
  -o "$artifact_path" .

echo "Built ${artifact_path} (version ${version})"
ls -lh "$artifact_path"

if command -v sha256sum >/dev/null 2>&1; then
  (cd dist && sha256sum "$artifact_name" > "${artifact_name}.sha256")
else
  (cd dist && shasum -a 256 "$artifact_name" > "${artifact_name}.sha256")
fi
cat "dist/${artifact_name}.sha256"
