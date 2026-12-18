# VTS Relay (GoRelay)

A small, local-only Windows desktop relay that forwards iPhone VTube Studio face tracking to the PC VTube Studio plugin API.

The full documentation is in Chinese: **[README.md](README.md)**.

## What it does

- Sends the official UDP `iOSTrackingDataRequest` to the iPhone (default port `21412`) and receives the raw 52-blendshape tracking stream.
- Maps head pose, eye gaze/opening, mouth, brows, cheek puff and tongue-out blend shapes to 20 default VTube Studio input parameters.
- Applies a configurable exponential smoothing filter and injects the newest frame through `InjectParameterDataRequest` at up to 60 fps.
- Reconnects and authenticates through the VTube Studio WebSocket plugin API (`ws://127.0.0.1:8001`), reusing the saved token.
- Ships an embedded, offline web dashboard for status, live face preview, 20 parameter bars, 30-second charts, logs and all connection settings.
- Includes a built-in simulator for testing without an iPhone or VTube Studio.

## Quick start

Build the executable first (see `## Build` below, or download it from a Release), run `vts-relay.exe` on Windows 11 and open `http://127.0.0.1:8787`. Enable the VTube Studio plugin API on PC, enable **3rd Party PC Clients** on the iPhone VTS app, fill in the iPhone IP, save, and click **Allow** in the VTube Studio popup.

## Build

Requires Go 1.21+. The only third-party dependency is `github.com/gorilla/websocket`.

```bash
go test ./...
go build -ldflags="-s -w" -o vts-relay.exe .
```

Cross-compile from macOS/Linux:

```bash
./scripts/build-windows.sh
```

The `dist/` directory is git-ignored: source code only in Git, release binaries attached to Releases.

## Verification status

Tested end to end with a fake iPhone (real UDP) and a fake VTube Studio (real WebSocket handshake and injection), plus browser-driven tests. The Windows executable has been cross-compiled, but this environment has no real iPhone, no real VTube Studio, and no Windows 11 host, so those parts remain unverified. See section 2 of [README.md](README.md) for details.

## Protocol notes

- The iPhone expects `{"messageType":"iOSTrackingDataRequest","time":3,"sentBy":"GoRelay","ports":[21412]}`; it does **not** use the non-official `timeInSeconds` / `clientName` / `port` field names.
- Hotkey presses are parsed but intentionally not forwarded.
- The dashboard API is loopback-only and never returns the saved authentication token.
