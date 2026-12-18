#!/usr/bin/env bash
# Cross-compile vts-relay.exe from macOS/Linux. Requires Go 1.21+.
set -euo pipefail

cd "$(dirname "$0")/.."
version="${VERSION:-1.0.0}"
mkdir -p dist

CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w -X main.version=${version}" \
  -o dist/vts-relay.exe .

echo "Built dist/vts-relay.exe (version ${version})"
ls -lh dist/vts-relay.exe
