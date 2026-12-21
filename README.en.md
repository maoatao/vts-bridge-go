# VTube Studio Bridge

[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Wails v2.8.2](https://img.shields.io/badge/Wails-v2.8.2-DF234F?style=flat-square&logo=wails&logoColor=white)](https://wails.io/)
[![Windows 10/11](https://img.shields.io/badge/Windows-10%2F11-0078D6?style=flat-square)](https://www.microsoft.com/windows/)
[![Version v1.1.1](https://img.shields.io/badge/version-v1.1.1-2F81F7?style=flat-square)](docs/releases/README.md)
[![License MIT](https://img.shields.io/badge/license-MIT-3DA639?style=flat-square)](LICENSE)

[简体中文](README.md) | **English**

**Repositories:** [https://gitee.com/maoatao/vts-bridge-go](https://gitee.com/maoatao/vts-bridge-go) · [https://github.com/maoatao/vts-bridge-go](https://github.com/maoatao/vts-bridge-go)

A minimal Windows desktop relay that forwards iPhone VTube Studio face tracking to the PC VTube Studio plugin API over a LAN.

After **3rd Party PC Clients** is enabled in iPhone VTube Studio, the iPhone sends UDP tracking data to the LAN. VTube Studio Bridge listens for it, applies the required parameter mapping and smoothing, and injects the result into the desktop model through VTube Studio's public WebSocket plugin API.

Version history: [docs/releases/README.md](docs/releases/README.md).

## Desktop client

- Native **Wails v2** window backed by the system WebView2 runtime; no browser tab, and the old web console at `127.0.0.1:8787` is gone.
- Three sidebar pages: **中转配置** (relay configuration), **运行日志** (runtime logs), and **应用设置** (application settings).
- Light, dark, and follow-system themes; changes apply immediately and stay in sync with the native window chrome.
- One-click Windows Firewall helper (UAC prompt) that adds a program-scoped inbound UDP rule.
- First launch starts paused. A fresh config has no iPhone address and `enabled=false`; the first valid save starts forwarding automatically, and later launches restore the saved running/paused state.
- Only two network inputs are exposed: **iPhone address** and **PC address**. The iPhone-side UDP port stays at the official default `21412`; the local listening port starts at `21412` and automatically walks forward to the first free port; the PC plugin API connection is fixed to `ws://<PC address>:8001` (plain local WebSocket, no TLS).
- Advanced options contain only send rate, request interval, and request duration as positive-integer inputs with hover-only stepper arrows.
- **应用设置** contains the appearance controls, current version (update-check entry is a placeholder), application information, and a confirmed **恢复出厂设置** action that returns to first-run state.
- The connection form is stacked: iPhone address, first helper, PC address, second helper. The Windows Firewall card is a full-width row at the bottom of the configuration page.
- The native title-bar text is cleared and the Windows title-bar icon is hidden; the sidebar keeps the app icon and name, while the native minimize/maximize/close controls remain.
- The config is stored in the per-user directory and automatically imports old configs. The app icon uses blue opposing arrows; HarmonyOS Sans SC is embedded for Windows.

## Screenshots

**Configuration — light**

![Configuration light](docs/screenshots/client-config.png)

**Configuration — dark**

![Configuration dark](docs/screenshots/client-config-dark.png)

**Runtime logs**

![Runtime logs](docs/screenshots/client-logs.png)

**Application settings**

![Application settings](docs/screenshots/client-settings.png)

> The client screenshots come from a headless browser with a mocked Wails bridge; data is for demonstration. The PC/iPhone setup screenshots in the guide below are from an actual running session. The UI uses grouped cards and a system blue primary button instead of the old dark background + green button style, and no longer includes simulated input.

## 1. Verification status

- `go vet ./...`, `go test ./...`, and `go test -race ./...` pass.
- UDP request/receive, VTube Studio authorization, and injection are covered by end-to-end tests with a simulated iPhone UDP peer and a simulated VTube Studio WebSocket server: 60 fps, 20 parameters, face loss, pause/resume, token reuse.
- Wails controller logic is tested: first run stays paused, cannot start without an iPhone address, first valid save auto-starts, later saves keep the paused state, config validation/save/migration, fixed plugin identity, factory reset, token retention, theme persistence, log clearing, authorization reset, startup warnings.
- The real frontend was exercised in headless Edge against a mock Wails bridge: three-page navigation, validation, save, pause/resume, light/dark/system themes and `prefers-color-scheme`, firewall state changes, logs copy/clear, factory reset modal, HarmonyOS font loading, and 960×640 layout.
- The Windows amd64 client cross-compiles to a single **PE32+ GUI** file and basic connection and forwarding were verified on a real Windows host (iPhone replies received, VTube Studio connected).
- **Not fully verified:** the PowerShell query, UAC elevation and `netsh` firewall path on Windows; abnormal networks; long-running stability.

If a real-machine verification fails, include the **运行日志** page content with your report.

## 2. Quick start (Windows 11)

1. Download the Windows asset from the Release (currently `VTubeStudioBridge_1.1.1_windows_amd64.exe`) and run it, or build from source. The program opens as a native window; it no longer opens a browser.
2. In PC VTube Studio, open **“开启API（允许安装插件） / Allow Plugin API access”** in the plugin settings and confirm the port is `8001`.
3. In iPhone VTube Studio, open **“第三方 PC 客户端 / 3rd Party PC Clients”** at the bottom, turn on **“激活”**, tap **“显示 IP”**, and note the iPhone's IPv4 address and port (default `21412`). Phone and PC must be on the same LAN.
4. In the client's **中转配置** page, fill in:
   - **iPhone 地址**: the IPv4 address shown by the iPhone;
   - **PC 地址**: normally `127.0.0.1`; use the other computer's IP when VTube Studio runs on another PC;
   - click **保存并应用**. After the first valid save, forwarding starts automatically; there is no need to click Start again.
5. On the first connection, VTube Studio shows a plugin authorization dialog (plugin identity is fixed to **VTube Studio Bridge / vts-bridge-go@maoatao**). Click **允许 / Allow**. The top status should become “转发中”. **If authorization does not take effect, quit and restart the VTube Studio app on the affected side (PC or iPhone), then resume forwarding in this client.**
6. If the status is stuck at “已请求，等待回包” or no data arrives:
   - check the **网络放行** card at the bottom of the configuration page;
   - if it says “尚未放行”, click **允许通过防火墙** and confirm the UAC prompt;
   - make sure Windows treats the network as “专用网络” and that the phone and PC are on the same Wi-Fi/subnet.
7. To inspect events, open **运行日志** in the sidebar. The configuration and log pages refresh automatically.

### Screenshot guide

The screenshots below are from a real Windows PC + iPhone session; `10.0.0.199` is only an example IP.

**1. PC VTube Studio: enable the plugin API**

Open the plugin settings in PC VTube Studio and turn on **“开启API（允许安装插件）”**. Confirm the port is `8001`. Once you see **“API 已就绪”** and an API URL such as `ws://0.0.0.0:8001`, the bridge can connect; after a connection, the panel shows “插件已连接：1”.

<img src="docs/screenshots/guide-pc-vts-api.png" width="560" alt="PC VTube Studio plugin API settings">

**2. iPhone VTube Studio: enable third-party PC clients and show the IP**

At the bottom of iPhone VTube Studio settings, open **“第三方 PC 客户端”**, turn on **“激活”**, and tap **“显示 IP”**. The popup shows the port (default `21412`) and the iPhone's IPv4 address; enter that IPv4 address in the client's **iPhone 地址** field.

<p>
  <img src="docs/screenshots/guide-iphone-ip.jpg" width="300" alt="iPhone VTube Studio showing its IP and port">
  <img src="docs/screenshots/guide-iphone-third-party.jpg" width="300" alt="Third-party PC clients enabled on iPhone VTube Studio">
</p>

After the client starts forwarding, the iPhone status should show **“已连接的客户端：1”**.

**3. First Windows launch: allow the firewall prompt**

The first time you start `VTubeStudioBridge_*.exe`, Windows Security may ask “是否要允许公共网络和专用网络访问此应用？”. After confirming the filename, click **“允许”**. If you accidentally cancel, click **允许通过防火墙** in the client's **网络放行** card, or allow the current exe manually in Windows Firewall.

<img src="docs/screenshots/guide-windows-firewall.png" width="560" alt="Windows Security firewall prompt on first launch">

**4. Save the addresses and allow the plugin**

In **中转配置**, enter the iPhone address and the PC address. Use `127.0.0.1` when VTube Studio runs on this PC; otherwise use the other PC's IP. Click **保存并应用**. The first connection opens the VTube Studio plugin authorization dialog; verify the plugin name **VTube Studio Bridge** and developer **vts-bridge-go@maoatao**, then click **“允许”**.

<img src="docs/screenshots/guide-vts-allow.jpg" width="480" alt="VTube Studio plugin authorization dialog">

> **⚠️ Authorization did not take effect?** No matter whether you use the PC or iPhone VTube Studio: fully quit and restart the VTube Studio app on that side (close VTube Studio on the PC and reopen it, or swipe VTube Studio away on the iPhone and reopen it), then resume forwarding in this client.

The UI only exposes **iPhone 地址** and **PC 地址**; ports and protocols that are easy to misconfigure are hidden:

- The iPhone-side VTube Studio UDP listening port is fixed to the official default `21412`.
- The local listening port starts at `listenPort` (default `21412`) and automatically walks forward through free ports, trying at most 100 consecutive ports. The actual port is written into the request and shown in the status bar.
- The PC VTube Studio plugin API connection is fixed to `ws://<PC address>:8001` (official plugin API is a plain local WebSocket on port 8001; there is no wss option).

> Windows 11 includes WebView2. On trimmed or older systems, install the Microsoft WebView2 Runtime if the window is blank or reports a missing WebView2.
>
> If the per-user config directory has no `config.json` on first launch, the app tries the working directory, the exe directory, and the previous Wails client's `%APPDATA%\VTSRelay\config.json` in order. Do not run the old program at the same time after importing.

**How first-run state is stored:**

- On a fresh install there is no `config.json`; `enabled=false` by default, UDP is not listening, and VTube Studio receives no connection or authorization request. The top badge says “等待配置” and the start button is disabled.
- After the first successful save with a valid iPhone address, forwarding starts automatically and `enabled=true` is persisted.
- Later saves keep the current running/paused state. Clicking “暂停转发” persists `enabled=false`; the next launch stays paused.
- `config.json` is the application state store: apart from connection settings, it stores `theme`, `enabled`, the VTube Studio `authToken`, and so on. Deleting it returns to the first-run state (and loses the token).

![First run: waiting for configuration](docs/screenshots/client-first-run.png)

### Command-line options

```text
VTubeStudioBridge_1.1.1_windows_amd64.exe [-config <config file path>] [-version]
```

- The artifact name format is `VTubeStudioBridge_<version>_windows_amd64.exe`; replace `1.1.1` with the version you downloaded.
- `-config`: explicit config file path; leave empty to use the per-user config directory.
- `-version`: print the version and exit; the `-H windowsgui` build has no console and this flag is normally not needed.
- The old `-web` and `-no-browser` flags no longer exist.

### Where is the config file?

| System | Default path |
| --- | --- |
| Windows | `%APPDATA%\VTubeStudioBridge\config.json` |
| Explicit path | `VTubeStudioBridge_1.1.1_windows_amd64.exe -config D:\VTubeStudioBridge\config.json` |

If the config is damaged, it is renamed to `config.json.invalid-<time>.json` and the app starts with defaults; a warning appears on the runtime logs page.

`authToken` is stored only in the local config file and is never returned in the Wails frontend state. Deleting the config, clicking “重置授权” in Advanced options, or moving to another machine makes VTube Studio ask for authorization again. Do not run the old version simultaneously against the same config: both would compete for the UDP port and duplicate requests.

The plugin name and developer name come from VTube Studio's plugin API authentication request and are shown in the Allow dialog and plugin list; the token is tied to this identity. Users do not need to change them, so the fields are hidden and fixed to `VTube Studio Bridge` / `vts-bridge-go@maoatao`. Older config values such as `GoRelay` or `maoatao` are overwritten; the old token becomes invalid and you click Allow once on the next connection.

**恢复出厂设置** in **应用设置** requires confirmation. It stops forwarding, clears `iosIP`, smoothing/rate/request settings, theme, auth token and all log events, and writes defaults back to `config.json`; the result matches a first launch (`enabled=false`, empty iPhone address, follow-system theme). Windows Firewall rules are OS-level state and are not removed by this button; use the **网络放行** card to reapply them.

### Fonts and icon

- **Font**: Windows uses the embedded **HarmonyOS Sans SC Regular** from `frontend/fonts/` (packed into the exe) for both Chinese and Latin text. Only the Regular weight exists; bold is synthesized by WebView. Fallbacks are `Segoe UI Variable` / `Microsoft YaHei UI`.
- The HarmonyOS Sans license permits embedding and redistribution in software; the license text is at [frontend/fonts/HarmonyOS_Sans_LICENSE.txt](frontend/fonts/HarmonyOS_Sans_LICENSE.txt). Font name, copyright and license are shown in **应用设置 → 应用信息**.
- **Icon**: `build/icon.svg` is the source; `appicon.png` / `appicon.ico` are exported to `build/`. Windows builds link the icon and DPI manifest automatically through `rsrc_windows_amd64.syso`.

## 3. Windows Firewall

After the app starts listening on UDP, iPhone replies may be blocked by Windows Defender Firewall. The client provides one-click handling:

- It checks whether a rule named **`VTube Studio Bridge UDP-In`** already exists; the configuration page shows “已放行 / 尚未放行 / 状态未知 / 无需配置”.
- Clicking **允许通过防火墙** opens one UAC prompt; after approval, a hidden helper mode calls `netsh advfirewall` to add:
  - direction: inbound
  - protocol: UDP
  - program: the current Windows exe's full path
  - profiles: private and domain
  - rule name: `VTube Studio Bridge UDP-In`
- Rules are attached to the program, not a fixed port, so auto-selecting a later free local port does not require allowing it again.
- The normal program runs without admin rights; UAC is used only for adding the rule.
- Adding the rule also removes the legacy `VTS Relay UDP-In` rule.
- If you move the exe, open the configuration page and click **重新应用规则** to refresh the program path.
- The rule applies only to Private/Domain profiles. If Windows marks Wi-Fi as Public, change it to Private in Windows network settings.
- Third-party firewalls are not controlled by the Windows Firewall API and may still need manual rules.
- Manual removal:

```bat
netsh advfirewall firewall delete rule name="VTube Studio Bridge UDP-In"
```

> The first launch may show a Windows Security prompt asking whether to allow public and private network access for the exe. Click **允许** after confirming the filename. If it is missed, use **允许通过防火墙** or add the rule in Windows Firewall.

## 4. Data flow and protocol

```text
                     iOSTrackingDataRequest (UDP)
      iPhone VTube Studio  ◀────────────────────────────  VTube Studio Bridge
      UDP :21412                                   UDP listen :21412
           │
           │ per frame: Timestamp / FaceFound / 52×BlendShapes /
           │            Rotation / Position / EyeLeft / EyeRight / Hotkey
           ▼
      VTube Studio Bridge  ── mapping + smoothing ──▶ WebSocket ──▶ PC VTube Studio
                                          InjectParameterDataRequest    ws://127.0.0.1:8001
```

### 4.1 iPhone → VTube Studio Bridge

VTube Studio Bridge periodically sends the following to `iPhone address:iOS port`:

```json
{"messageType":"iOSTrackingDataRequest","time":3,"sentBy":"VTube Studio Bridge","ports":[21412]}
```

- `time` is an integer from 1 to 10 seconds (default 3); `ports` contains the single local listening port, which may auto-advance. Requests are re-sent once per second by default; time parameters can be changed under **高级选项**.
- **Field names:** the official iOS app reads `time`, `sentBy`, and `ports`. `timeInSeconds` / `clientName` / `port` are not the fields used by the official iOS UDP listener and are not sent. See the [official VTubeStudioBlendshapeUDPReceiverTest](https://github.com/DenchiSoft/VTubeStudioBlendshapeUDPReceiverTest).
- Face-tracking packets use the official PascalCase fields: `Timestamp`, `Hotkey`, `FaceFound`, `Rotation{x,y,z}`, `Position{x,y,z}`, `BlendShapes:[{k,v}]`, `EyeLeft`, and `EyeRight`. The parser also accepts lower camelCase and ignores unknown fields; `FaceFound` and `BlendShapes` are required.
- There is no hard filter on the source IP (DHCP changes and local simulators are tolerated); the actual sender is shown in logs, and malformed UDP packets do not count as input.
- **Hotkey is read-only** and is not forwarded; phone-screen hotkeys do not trigger PC hotkeys.

### 4.2 VTube Studio Bridge → PC VTube Studio

After connecting to `ws://127.0.0.1:8001`:

1. Without a token: `AuthenticationTokenRequest` → user clicks Allow in VTube Studio → `AuthenticationTokenResponse`; the token is saved to `config.json`.
2. `AuthenticationRequest` → `AuthenticationResponse.authenticated=true`.
3. `APIStateRequest` retrieves the VTube Studio version.
4. Injection loop: when a new frame is available, send `InjectParameterDataRequest` (`mode:"set"`, `faceFound`, `parameterValues`); default is 60 fps and only the latest frame is sent.

Behavior details:

- A dedicated reader drains VTube Studio responses; injection-related `APIError` messages go into the log.
- An invalid old token is cleared and requested once again. After the user denies access (API Error 50), the app does not pop up the dialog every few seconds; it tells you to pause and start again.
- Disconnects reconnect with capped backoff (starting at 1 s, maximum 5 s); saving settings/pausing/starting restarts the UDP and WebSocket loops but reuses the existing token.
- If the current VTube Studio lacks any of the 20 default inputs, the whole packet returns `InjectDataParamNameNotFound` (453), shown in the runtime logs; normal VTube Studio versions provide all 20 default inputs.
- The token exists only in the local config and is **never** included in the Wails state sent to the frontend.

## 5. Parameter mapping

Mapping is a direct “raw value → VTube Studio input parameter” conversion. There is no VBridger syllable/mouth-shape solving or model binding. All values are limited to VTube Studio's default input ranges.

Notation: `wrap` folds angles into `[-180,180)`; `clamp(x,a,b)` clamps the value.

| VTube Studio parameter | Input | Rule |
| --- | --- | --- |
| `FaceAngleX` | `Rotation.x` | `clamp(wrap(Rotation.x), -30, 30)` |
| `FaceAngleY` | `Rotation.y` | `clamp(-wrap(Rotation.y), -30, 30)` |
| `FaceAngleZ` | `Rotation.z` | `clamp(-wrap(Rotation.z), -30, 30)` |
| `FacePositionX` | `Position.x` | `clamp(-Position.x, -10, 10)` |
| `FacePositionY` | `Position.y` | `clamp(Position.y, -10, 10)` |
| `FacePositionZ` | `Position.z` | `clamp(Position.z, -10, 10)` |
| `EyeOpenLeft` | `eyeBlinkLeft`, `eyeWideLeft` | `clamp(1 - 1.28*blink + 0.24*wide, 0, 1)` |
| `EyeOpenRight` | `eyeBlinkRight`, `eyeWideRight` | same as left |
| `EyeLeftX` / `EyeRightX` | `EyeLeft.y` / `EyeRight.y` | `clamp(y / 22, -1, 1)` (degrees) |
| `EyeLeftY` / `EyeRightY` | `EyeLeft.x` / `EyeRight.x` | `clamp(-x / 18, -1, 1)` (degrees) |
| `MouthOpen` | `jawOpen` | `clamp(jawOpen, 0, 1)` |
| `MouthSmile` | `mouthSmileLeft`, `mouthSmileRight` | average of the two |
| `MouthX` | `mouthLeft`, `mouthRight` | `clamp(mouthLeft - mouthRight, -1, 1)` |
| `BrowLeftY` | `browOuterUpLeft`, `browInnerUp`, `browDownLeft` | `clamp(1.15*(0.65*outerUp + 0.45*innerUp - 1.05*down), -1, 1)` |
| `BrowRightY` | the same three right-side inputs | same as left |
| `Brows` | left/right `Brow*Y` | average of the two |
| `CheekPuff` | `cheekPuff` | `clamp(..., 0, 1)` |
| `TongueOut` | `tongueOut` | `clamp(..., 0, 1)` |

Direction conventions: `Rotation.x > 0` turns the head to screen-right; `Rotation.y < 0` looks up; `Rotation.z < 0` tilts the head toward screen-right; `Position.x < 0` moves the face toward screen-right. Eye rotation follows the publicly observed VTube Studio iOS convention (`.y` horizontal, `.x` vertical, up is negative).

The other 32 ARKit channels are not injected. For finer expressions, use a dedicated solution such as VBridger.

### Smoothing

Config `smoothing` is `0–0.95` (shown as 0–95% in the UI):

```text
α = 1 − smoothing^(60 × Δt)      # Δt: seconds since the last frame, clamped to [1/240, 0.25]
smooth = smooth + α × (target − smooth)
```

`smoothing=0` disables smoothing; larger values are more stable but laggier. The first frame, an interval over 300 ms, and recovery after face loss snap directly to the current target. Frames with `FaceFound=false` are still sent, with neutral values (eyes open=1, others=0).

## 6. Configuration

The default is `config.json` in the per-user config directory (see section 2); copy [config.example.json](config.example.json) as a starting point. Fields:

| Field | Meaning | Range / default |
| --- | --- | --- |
| `iosIP` | iPhone IPv4/IPv6 address; empty means the app stays paused and Start is unavailable | empty by default |
| `iosPort` | UDP listening port on the iPhone; hidden in the UI | fixed at official default 21412 |
| `listenPort` | Starting local UDP receive port; if occupied, the app advances at startup, writes the chosen port into requests and persists it here | default 21412; edit config.json to change the starting value |
| `vtsURL` | PC VTube Studio WebSocket URL; the UI takes only an IP and builds `ws://<IP>:8001` | default `ws://127.0.0.1:8001` |
| `smoothing` | Smoothing factor | 0–0.95, default 0.35 |
| `sendRate` | Maximum injection rate into VTube Studio | 10–120, default 60 |
| `requestIntervalMs` | Keep-alive request interval | 250–5000 ms, default 1000 |
| `requestDuration` | Seconds covered by each request | integer 1–10, default 3 |
| `pluginName` / `pluginDeveloper` | VTube Studio plugin identity; hidden in the UI | fixed to `VTube Studio Bridge` / `vts-bridge-go@maoatao`; overwritten on start and save |
| `theme` | `system`, `light`, or `dark` | default `system` |
| `enabled` | Last run state; next launch starts or stays paused accordingly | false on a fresh config; true after first valid setup |
| `authToken` | Written after VTube Studio authorization; **do not share** | managed automatically |

`theme` switches immediately in **应用设置 → 外观** without pressing Save; it does not restart UDP or the VTube Studio connection. The value is also cached in the frontend `localStorage` so the first paint of the next launch can use the right theme before the config arrives. `system` follows OS theme changes and calls the Wails `WindowSetLightTheme` / `WindowSetDarkTheme` / `WindowSetSystemDefaultTheme` APIs to sync the native window.

`authToken` is stored only in the local config and is never returned through Wails state. Deleting the config, using **重置授权** in Advanced options, or moving to another machine makes VTube Studio prompt again. Do not run an old and new version against the same `config.json` simultaneously.

The plugin identity (`VTube Studio Bridge` / `vts-bridge-go@maoatao`) is fixed and hidden: it appears in the Allow popup and plugin list, and tokens are bound to it. Legacy identities like `GoRelay` / `maoatao` are overwritten; the old token becomes invalid and you click Allow once on the next connection.

**恢复出厂设置** needs confirmation and stops forwarding, clears `iosIP`, timing/smoothing settings, theme, auth token and logs, writing defaults back to `config.json`. The result is equivalent to a fresh install (`enabled=false`, empty iPhone address, system theme). Windows Firewall rules are not removed.

## 7. Build from source

Requirements:

- Go **1.21+** (uses Wails v2.8.2)
- Windows target: Windows 11 (WebView2 runtime is usually included); cross-compilation needs no C compiler
- No Wails CLI or Node/Vite required; `frontend/` is plain HTML/CSS/JS embedded through `embed.FS`

```bash
go test ./...

# Windows amd64 single GUI exe
./scripts/build-windows.sh
```

Release artifacts use `VTubeStudioBridge_<version>_windows_amd64.exe` and a sibling `.sha256`. The current v1.1.1 build is:

```text
dist/VTubeStudioBridge_1.1.1_windows_amd64.exe
dist/VTubeStudioBridge_1.1.1_windows_amd64.exe.sha256
```

The build script is equivalent to:

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -tags "desktop,production" \
  -ldflags="-H windowsgui -s -w -X main.version=1.1.1" \
  -o dist/VTubeStudioBridge_1.1.1_windows_amd64.exe .
```

Other targets: `make windows`, `make run`, `make test`, `make race`.

The Windows icon/manifest resource is prebuilt as `rsrc_windows_amd64.syso` at the repository root; a normal Windows build links it automatically. After changing `build/appicon.ico` or `build/app.manifest`, regenerate it with:

```bash
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 \
  -ico build/appicon.ico -manifest build/app.manifest \
  -o rsrc_windows_amd64.syso
```

> **GoLand**: the desktop app consists of `main.go`, `app.go`, `config_boot.go` and multiple files under `internal/`, so the old single-file “go build main.go” run configuration no longer works. Use a **Directory / Package** run configuration pointing at the repo root. `-tags production` is optional for local runs, but production is the release mode.
>
> `dist/` is ignored by `.gitignore`; the source repo does not contain the exe. Upload `dist/VTubeStudioBridge_<version>_windows_amd64.exe` and its `.sha256` from `scripts/build-windows.sh` as Release assets rather than committing them.

## 8. Local testing

### 8.1 Automated tests

```bash
go test ./...
go test -race ./...
```

Coverage:

- `internal/relay/*_test.go`: mapping direction/angle wrap/smoothing, UDP packet parsing, official request fields, local port auto-advance when busy, the 52 blendshapes in `SimulatedTracking`, and real simulated iPhone UDP + simulated VTube Studio WebSocket end-to-end (authorization, 20 injections, `faceFound=false`, pause, token reuse).
- `app_test.go`: legacy config migration, damaged-config backup, first-run pause, no address → cannot start, first setup auto-start, paused state preserved across later saves, config save/validation, hidden-field fixed values, factory reset to defaults and token clearing, UIState token redaction, theme persistence without restarting forwarding, log clearing, auth reset, startup warning.
- `internal/firewall/firewall_other_test.go`: non-Windows states and `ErrUnsupported`.
- The frontend is not part of `go test`; development used headless Edge + a mocked Wails bridge for interaction checks (three pages, validation, save, pause, theme, firewall state, log copy/clear, factory reset, 960×640 layout).

### 8.2 Full loopback test (fake iPhone + fake VTube Studio + real client)

The “simulated input” button is gone from the client. `cmd/sim` and `cmd/mockvts` below are development-only fake devices: `cmd/sim` occupies UDP `21412`, VTube Studio Bridge listens on UDP `21413`, and the mock VTube Studio WebSocket occupies TCP `18001`. Copy [sim-config.example.json](sim-config.example.json) to `sim-config.json` and run three terminals:

```bash
# Terminal 1: fake PC VTube Studio (auto-allows plugin auth, prints injection count)
go run ./cmd/mockvts -addr 127.0.0.1:18001

# Terminal 2: fake iPhone (waits for iOSTrackingDataRequest and replies at 60 fps)
go run ./cmd/sim -listen 127.0.0.1:21412

# Terminal 3: desktop client with the loopback test config
cp sim-config.example.json sim-config.json
go run -tags production . -config "$PWD/sim-config.json"
```

Expected: `mockvts` prints “plugin authenticated”, then “injection #60/#120/... faceFound=true, 20 parameters” every second; the client shows “转发中” and 60.0 frames/s input/forwarded. Do not run `cmd/sim` when using a real iPhone.

### 8.3 Validation notes

- Real Windows: basic VTube Studio connection and iPhone replies were observed (the UI showed input/forward rates).
- Cross-compile: `dist/VTubeStudioBridge_1.1.1_windows_amd64.exe` is a `PE32+ executable (GUI) x86-64`, about 19 MB including the 7.9 MB HarmonyOS Sans font; `CGO_ENABLED=0`; the PE contains a `.rsrc` section.
- Mock-Wails UI test: sidebar “中转配置 / 运行日志 / 应用设置”; first-run “等待配置”, disabled Start, first-config notice, only two connection inputs, status labels Bridge / iPhone / PC, PC address between the two single-line helpers; advanced numeric input arrows and validation; save and auto-start; firewall card full width at the bottom; theme and native calls; 7 log rows; factory-reset modal cancel/confirm; 960×640 no horizontal overflow; no console errors.
- Windows firewall/UAC/`netsh` automatic rule path, abnormal networks, and long-running stability remain less tested (see section 1).

## 9. Troubleshooting

| Symptom | What to check |
| --- | --- |
| Blank window or “后台未响应” | Wait 1–2 seconds; make sure you did not start from a single-file run configuration (see GoLand note in section 7); verify WebView2 Runtime exists on Windows. Restart the client and check the logs page. |
| Top bar says “VTube Studio 未连接” | Start PC VTube Studio; make sure **开启API（允许安装插件）** is on; check PC address (plugin API is always `ws://<IP>:8001`); check the yellow/red notice and runtime logs. |
| Stuck at “等待 VTube Studio 授权” | Bring PC VTube Studio to the front; the Allow popup may be hidden behind it. If you previously clicked Deny, the page tells you; pause and start forwarding again. |
| Clicked Allow but authorization did not take effect | **Quit and restart the VTube Studio app on the affected side (PC or iPhone), then resume forwarding in this client.** Expected: PC shows “插件已连接：1”; iPhone shows “已连接的客户端：1”. |
| “已请求，等待回包” or no iPhone reply | Phone and PC on the same Wi-Fi; iPhone third-party PC client enabled; iPhone address/port correct; click “允许通过防火墙” in the firewall card; set the Windows network to Private; check Windows Firewall or third-party security software. |
| Firewall button does nothing / errors | Check whether the UAC prompt was cancelled; Windows must be on a Private/Domain network; group policy or third-party firewall may block `netsh`; keep the error log. If `netsh` fails, manually allow inbound UDP for the exe. |
| Firewall allowed but no iPhone reply | You may have manually allowed the old port or another program; try “重新应用规则”; also check phone hotspot, Wi‑Fi isolation, and router AP isolation. |
| Parameters/status are active but the model does not move | VTube Studio only takes “input parameters”; map `FaceAngleX/Y/Z`, `EyeOpenLeft/Right`, `MouthOpen`, etc. to Live2D outputs in model settings. If VBridger or another plugin uses the same parameters, stop it first. |
| Local port busy / config write failure | The app automatically scans for a free local port; if 100 consecutive ports fail, close programs occupying UDP and retry. On config write failure, put the exe in a writable directory or point `-config` at a writable path. |
| iPhone stops after a second or two | Advanced options request 3 seconds every 1 second by default; on poor networks raise duration to 5–8 seconds (never above 10). |
| Windows SmartScreen “unknown publisher” | The exe is unsigned; only click “更多信息 → 仍要运行” when you trust the source/artifact, or build it yourself using section 7. |
| Old `http://127.0.0.1:8787` does not open | That page no longer exists. The desktop client does not provide a web console; use the app window. |

## 10. Known limits and notices

- Intended for personal local use. On a real Windows host, connection to VTube Studio and forwarding of iPhone face data have been observed; Windows Firewall UAC automation, abnormal networks, and long-running stability are not fully verified.
- Uses VTube Studio's public iOS UDP listener and WebSocket plugin API. It does not modify or crack VTube Studio. Whether using “third-party PC client” data instead of Pro features complies with your VTube Studio version's terms is your responsibility. This is not an official DenchiSoft product.
- Only 20 basic tracking inputs are forwarded; hotkeys, advanced mouth shapes, custom parameters, model loading/swapping, expression activation, and other APIs are not used.
- Automatic firewall allow applies only to Windows Defender Firewall, the current exe, inbound UDP, and Private/Domain networks; third-party firewalls and system policy may still require manual handling.
- `authToken` is stored in plain text; remove it before sharing a config, log, or screenshot. The token is never returned through frontend state.
- The WebSocket is plain `ws://` (default local); add TLS/tunneling yourself before pointing it at public/untrusted networks.
- This is a single-instance ordinary desktop app: no tray, autostart, auto-update, or silent installation.

## 11. Repository layout

```text
.
├── main.go                  # Wails entry point and window options
├── app.go                   # App controller bound to the frontend (config/state/firewall/logs)
├── app_test.go
├── config_boot.go           # per-user config directory, legacy import, damaged config backup
├── frontend/                # plain HTML/CSS/JS embedded via embed.FS (no Node build)
│   ├── index.html
│   ├── app.js
│   ├── style.css
│   ├── favicon.svg
│   └── fonts/               # HarmonyOS Sans SC + font license
├── build/                   # icon source, PNG/ICO/ICNS, Windows DPI manifest
├── rsrc_windows_amd64.syso  # Windows exe icon and manifest resource (linked automatically)
├── internal/relay/          # UDP, VTube Studio WebSocket, mapping, smoothing, lifecycle (and sim data)
├── internal/firewall/       # Windows firewall detection, UAC helper, rule management
├── cmd/sim/                 # fake iPhone (UDP replies)
├── cmd/mockvts/             # fake PC VTube Studio (WebSocket plugin API)
├── config.example.json
├── sim-config.example.json
├── scripts/build-windows.sh
├── docs/
│   ├── screenshots/
│   └── releases/            # per-version change documents and index
└── dist/                    # local build output (ignored; attach Release assets, do not commit)
```

### References

- [VTube Studio Public API README](https://github.com/DenchiSoft/VTubeStudio)
- [VTubeStudioBlendshapeUDPReceiverTest](https://github.com/DenchiSoft/VTubeStudioBlendshapeUDPReceiverTest)
- [VTube Studio Model Settings / supported input parameters](https://github.com/DenchiSoft/VTubeStudio/wiki/VTS-Model-Settings)
- [Wails v2 documentation](https://wails.io/)
