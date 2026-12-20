# VTube Studio Bridge — Desktop Client

A small Windows desktop relay that forwards iPhone VTube Studio face tracking to the PC VTube Studio plugin API.

The full documentation is in Chinese: **[README.md](README.md)**.

Version history: [docs/releases/README.md](docs/releases/README.md).

## What changed

The browser dashboard has been replaced by a Wails v2 desktop client using the system WebView2 runtime:

- native window with three sidebar pages: **中转配置**, **运行日志** and **应用设置**;
- on Windows the native window controls stay while the title text is cleared and the title-bar icon is hidden, so the title bar does not repeat the sidebar brand;
- no face preview, charts, dashboard cards, HTTP web console, or built-in simulator;
- Grouped settings UI with light, dark and follow-system appearance modes (system blue accent; native title bar synced);
- one-click Windows Firewall allow button (UAC prompt) that adds a program-scoped inbound UDP rule;
- the settings UI only asks for two addresses: the iPhone IP and the PC VTube Studio IP. The iPhone-side UDP port stays at the official default `21412`; the local listening port starts at `21412` and automatically walks forward to the first free port when occupied; the PC plugin API connection is fixed to `ws://<PC VTube Studio IP>:8001` (plain local WebSocket, no wss option);
- the VTube Studio plugin identity is fixed to **VTube Studio Bridge / vts-bridge-go@maoatao** and is not editable in the UI; a legacy identity/token will be replaced and VTube Studio asks for Allow again once;
- advanced options contain only send rate, request interval and request duration as positive-integer inputs with hover-only stepper arrows; **应用设置** contains the theme control, version + reserved update-check slot, app info and a confirmed **恢复出厂设置** action that returns to the first-run state and clears config, theme and token (the OS firewall rule is left untouched);
- the two connection fields are stacked (iPhone address, first helper, PC address, second helper) and the Windows Firewall card is a full-width row at the bottom of the config page;
- custom blue double-arrow app icon embedded in the Windows exe (plus a DPI-aware manifest);
- config moves to the user config directory (`%APPDATA%\VTubeStudioBridge\config.json` on Windows); legacy configs from the working/exe directory and `%APPDATA%\VTSRelay` are imported automatically when the new file is absent;
- first run starts paused: a fresh config has `enabled=false` and no iPhone address; the first valid setup starts forwarding automatically, and later launches restore the saved running/paused state from `config.json`;
- HarmonyOS Sans SC Regular is embedded as the Windows font; its license is included in `frontend/fonts/`;
- the Go relay core is unchanged.

![Settings](docs/screenshots/client-config.png)

Dark mode and the logs page are shown in [README.md](README.md).

## Run

Download the Windows asset from the Release (currently `VTubeStudioBridge_1.1.1_windows_amd64.exe`) and double-click it on Windows 11. Enable the VTube Studio plugin API on PC and **3rd Party PC Clients** on the iPhone VTube Studio app, fill in the iPhone IP and the PC VTube Studio IP (usually `127.0.0.1`), and save. The first valid save starts forwarding automatically and triggers the VTube Studio **Allow** popup; future launches restore the saved state. If the firewall card says the rule is missing, click **允许通过防火墙** and confirm the UAC prompt.

If authorization does not take effect after clicking **Allow**, fully restart the VTube Studio app on the affected side (PC or iPhone), then resume forwarding in this client. Screenshot-based setup steps are in [README.md](README.md).

The old `http://127.0.0.1:8787` page no longer exists.

## Build

Requires Go 1.21+ and the dependencies in `go.mod` (Wails v2.8.2). No Wails CLI or Node.js is needed; the frontend is plain HTML/CSS/JS embedded with `embed.FS`.

```bash
go test ./...
./scripts/build-windows.sh     # -> dist/VTubeStudioBridge_1.1.1_windows_amd64.exe (Windows amd64 GUI)
```

The script runs the equivalent of:

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -tags "desktop,production" \
  -ldflags="-H windowsgui -s -w -X main.version=1.1.1" \
  -o dist/VTubeStudioBridge_1.1.1_windows_amd64.exe .
```

Windows release artifacts use the name `VTubeStudioBridge_<version>_windows_amd64.exe` with a sibling `.sha256` file. The current v1.1.1 build is `dist/VTubeStudioBridge_1.1.1_windows_amd64.exe`.

In GoLand use a **Directory / Package** run configuration, not the old single-file `main.go` configuration.

`dist/` is git-ignored. Source code belongs in Git; attach the versioned Windows executable and its `.sha256` file to a GitHub/Gitee Release instead.

Windows icon and manifest resources are prebuilt in `rsrc_windows_amd64.syso` and linked automatically when building for Windows. Font and icon sources live under `frontend/fonts/` and `build/`.

## Verification status

- Go unit, race, relay end-to-end and app-controller tests pass.
- The frontend was exercised in headless Edge with a mocked Wails bridge: config/log pages, validation, save, pause/resume, light/dark/follow-system theme switching (including `prefers-color-scheme` changes and native-theme calls), firewall state change, log copy/clear and a 960×640 window without horizontal overflow.
- The Windows executable cross-compiles as a single GUI PE32+ file and has been verified on a real Windows host for basic connection and forwarding.
- **Not fully verified:** the PowerShell/UAC/netsh firewall path on Windows, abnormal network conditions, and long-running stability.

See [README.md](README.md) for protocol, mapping, firewall details, troubleshooting and directory layout.
