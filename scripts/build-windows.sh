#!/usr/bin/env bash
# Cross-compile the Wails desktop client for Windows from macOS/Linux.
# Requires Go 1.21+. No Wails CLI, Node or WebView2 SDK is needed to build.
set -euo pipefail

cd "$(dirname "$0")/.."
version="${VERSION:-1.1.0}"
mkdir -p dist

CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -tags "desktop,production" \
  -ldflags="-H windowsgui -s -w -X main.version=${version}" \
  -o dist/VTubeStudioBridge.exe .

echo "Built dist/VTubeStudioBridge.exe (version ${version})"
ls -lh dist/VTubeStudioBridge.exe
