# VTS Relay (GoRelay) — Desktop Client

A small Windows desktop relay that forwards iPhone VTube Studio face tracking to the PC VTube Studio plugin API.

The full documentation is in Chinese: **[README.md](README.md)**.

## What changed in this branch

The browser dashboard has been replaced by a Wails v2 desktop client using the system WebView2 runtime:

- native window with only two pages: **配置 (Settings)** and **日志 (Logs)**;
- no face preview, charts, dashboard cards, HTTP web console, or built-in simulator;
- Apple-style grouped settings UI with light, dark and follow-system appearance modes (system blue accent; native title bar synced);
- one-click Windows Firewall allow button (UAC prompt) that adds a program-scoped inbound UDP rule;
- config moves to the user config directory (`%APPDATA%\VTSRelay\config.json` on Windows); an old `config.json` in the working/exe directory is imported automatically when the new file is absent;
- the Go relay core is unchanged.

![Settings](docs/screenshots/client-config.png)

Dark mode and the logs page are shown in [README.md](README.md).

## Run

Double-click `vts-relay.exe` on Windows 11. Enable the VTube Studio plugin API on PC and **3rd Party PC Clients** on the iPhone VTS app, fill in the iPhone IP, save, and click **Allow** in the VTube Studio popup. If the firewall card says the rule is missing, click **允许通过防火墙** and confirm the UAC prompt.

The old `http://127.0.0.1:8787` page no longer exists.

## Build

Requires Go 1.21+ and the dependencies in `go.mod` (Wails v2.8.2). No Wails CLI or Node.js is needed; the frontend is plain HTML/CSS/JS embedded with `embed.FS`.

```bash
go test ./...
./scripts/build-windows.sh     # -> dist/vts-relay.exe (Windows amd64 GUI)
```

The script runs the equivalent of:

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -tags "desktop,production" \
  -ldflags="-H windowsgui -s -w -X main.version=1.1.0" \
  -o dist/vts-relay.exe .
```

For local macOS development use a C toolchain and `go build -tags production -o vts-relay .`; `darwin_link.go` adds the `UniformTypeIdentifiers` framework missing from Wails v2.8.2's linker flags on recent macOS SDKs. In GoLand use a **Directory / Package** run configuration, not the old single-file `main.go` configuration.

`dist/` is git-ignored. Source code belongs in Git; attach the executable and its SHA-256 to a GitHub/Gitee Release instead.

## Verification status

- Go unit, race, relay end-to-end and app-controller tests pass.
- The frontend was exercised in headless Edge with a mocked Wails bridge: config/log pages, validation, save, pause/resume, light/dark/follow-system theme switching (including `prefers-color-scheme` changes and native-theme calls), firewall state change, log copy/clear and a 960×640 window without horizontal overflow.
- The Wails window launches on macOS; the Windows executable cross-compiles as a single GUI PE32+ file.
- **Not verified here:** this Wails build on a real Windows 11 host, real WebView2 window behavior, the PowerShell/UAC/netsh firewall path on Windows, and a real iPhone + VTube Studio. The previous v1.0 web build's network path was verified on Windows 11 by the user; this client should be checked again on Windows before release.

See [README.md](README.md) for protocol, mapping, firewall details, troubleshooting and directory layout.
