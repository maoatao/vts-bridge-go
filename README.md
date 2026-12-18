# VTS Relay · GoRelay

**iPhone VTube Studio → PC VTube Studio 的极简面捕 UDP 中转工具。**

一个 Go 单文件桌面小工具：监听 iPhone VTS 的局域网 UDP 面捕包，做必要的参数映射和指数平滑，再通过 VTube Studio 公开的 WebSocket 插件 API 注入电脑端模型。不需要 VBridger，不做嘴型/表情识别，不修改 VTube Studio。

控制台、实时姿态预览、参数仪表、曲线、日志、模拟输入都内嵌在同一个 exe 中，离线可用。

![Web 控制台](docs/screenshots/dashboard-desktop.png)

> 上图来自本机端到端联调：`cmd/sim` 模拟 iPhone，`cmd/mockvts` 模拟 PC VTube Studio，输入/注入均为 60 帧/秒。

---

## 1. 功能

- 按 VTube Studio 官方 iOS UDP 协议发送 `iOSTrackingDataRequest` 保活请求并接收面捕包。
- 把 52 个 ARKit blendshape 中后续映射需要的值、头部旋转、头部位置和眼球旋转，映射为 **20 个 VTS 默认输入参数**。
- 每帧最多发送一次 `InjectParameterDataRequest`，默认 60 帧/秒；新帧覆盖未发送的旧帧，避免积压。
- 指数平滑，可在 Web 界面调节（0–95%）；首次收帧、长时间断流后恢复、人脸重新出现时直接对齐，不产生追赶式跳变。
- 自动连接/重连 PC VTS，完成插件授权并把 token 保存到本地 `config.json`，之后无需再次点 Allow。
- 内嵌 Web 控制台：
  - 数据链路、UDP / VTS / iPhone 连接状态；
  - 表情示意图、20 项参数实时数值和进度条、30 秒趋势曲线；
  - 输入/转发帧率、累计帧数、无效 UDP 包；
  - 事件日志；
  - 两端地址、端口、平滑度、请求参数设置；
  - **模拟输入**（不需要 iPhone，也不需要 VTS）。
- 仅监听 `127.0.0.1` 的 Web 控制台，带 Host / Origin 校验，网页不接触授权 token。

---

## 2. 验证状态（请先读）

本仓库交付时的实际验证范围：

- ✅ Go 单元测试、Web API 测试、`-race` 竞态测试通过。
- ✅ 用 **模拟 iPhone（真实 UDP 包）+ 模拟 VTS（真实 WebSocket 握手/授权/注入）** 完成端到端测试：60 帧/秒输入、20 项参数、人脸丢失包、暂停/恢复、token 复用、内置模拟器。
- ✅ 用无头 Edge 实际操作 Web 页面：加载、非法 iPhone IP 报错、保存并重连、暂停/恢复、模拟输入开关、刷新后配置保留、390px / 900px / 1440px 无横向溢出；浏览器无脚本或 CSP 错误。
- ✅ 交叉编译生成 `dist/vts-relay.exe`（Windows amd64，PE32+，CGO 关闭；`dist/` 是本地构建产物，不提交 Git）。
- ⚠️ **当前环境没有真实 iPhone 和真实 VTube Studio，因此未在真机组合上验证，也没有在 Windows 11 上实际启动 exe。** 协议实现依据 VTube Studio 官方仓库和官方 iOS UDP 示例；真机首次使用如遇问题，请先看[排障](#9-排障)。Windows 上的浏览器自动打开、杀软/防火墙提示等桌面行为也属于未实机验证部分。

本次验证时在本机构建过 Windows 产物（**不提交 Git，仅保留在本地；发布时建议作为 Release 附件上传**）：

```text
dist/vts-relay.exe        7.2 MB（PE32+ executable (console) x86-64, for MS Windows）
dist/vts-relay.exe.sha256 对应 SHA-256；两者都在 .gitignore 中
```

重新构建后用 `shasum -a 256 dist/vts-relay.exe`（PowerShell：`Get-FileHash .\dist\vts-relay.exe -Algorithm SHA256`）生成/核对校验值。

---

## 3. 快速开始（Windows 11）

1. 先按第 7 节构建出 exe（或从 Release 附件下载），放到一个有写入权限的目录，双击运行；保持随后出现的控制台窗口打开。
2. 浏览器会自动打开 `http://127.0.0.1:8787`。如果没有自动打开，手动访问该地址。
3. 在 **PC 端 VTube Studio** 设置中打开“允许插件 API 访问 / Allow Plugin API access”（不同版本措辞略有不同）。
4. 在 **iPhone 端 VTube Studio** 设置最下方打开 **3rd Party PC Clients / 第三方 PC 客户端**，记下显示的本机 IP 和 UDP 端口（默认 `21412`）。手机和 PC 必须在同一个局域网。
5. 回到 Web 控制台：
   - **iPhone 地址**：填手机上显示的 IPv4 地址；
   - **iPhone UDP 端口**：默认 `21412`；
   - **本机监听端口**：默认 `21412`。若被占用，改成 `21413` 等空闲端口（请求包会自动携带新端口）；
   - **PC VTS WebSocket 地址**：默认 `ws://127.0.0.1:8001`；VTS 改过端口就填实际值；
   - 点击 **保存并应用**。
6. 首次连接时 PC 端 VTube Studio 会弹出插件授权窗口，点击 **Allow**。之后控制台显示“转发中”，数据开始流动。
7. 如果 PC 端模型没有反应：确认模型设置中已把 `FaceAngleX/Y/Z`、`EyeOpenLeft/Right`、`MouthOpen` 等输入参数映射到对应 Live2D 输出参数。工具的“注入的参数”列表就是它写入的 20 个输入名。

> 首次启动会生成 `config.json`。`enabled` 默认是 `true`，但 iPhone 地址为空时只监听、不请求；填好地址并保存后会自动开始。再次启动会记住上次运行/暂停状态和授权 token。
>
> Windows 防火墙首次可能询问是否允许 `vts-relay.exe` 访问网络：请允许“专用网络”。否则 iPhone 回包可能被拦截。

### 运行参数

```text
vts-relay.exe [-config config.json] [-web 127.0.0.1:8787] [-no-browser] [-version]
```

- `-config`：配置文件路径（默认当前目录的 `config.json`，首次不存在时自动创建）。
- `-web`：Web 控制台监听地址，只能是回环地址；默认 `127.0.0.1:8787`。若端口被占用，可传 `-web 127.0.0.1:8788`。
- `-no-browser`：不自动打开浏览器。
- `-version`：打印版本后退出。

Web 控制台只监听回环地址；不需要、也不应该把它暴露到公网或局域网。程序退出可点击页面右上角“退出”或在控制台按 `Ctrl+C`。

---

## 4. 数据流与协议

```text
                       iOSTrackingDataRequest (UDP)
        iPhone VTS  ◀──────────────────────────────────  GoRelay
        UDP :21412                                      UDP 监听 :21412
             │
             │ 每帧：Timestamp / FaceFound / 52×BlendShapes /
             │       Rotation / Position / EyeLeft / EyeRight / Hotkey
             ▼
        GoRelay  ── 参数映射 + 平滑 ──▶  WebSocket  ──▶  PC VTube Studio
                                           InjectParameterDataRequest     ws://127.0.0.1:8001
```

### 4.1 iPhone → GoRelay

GoRelay 周期性向 `iPhone地址:iOS端口` 发送：

```json
{"messageType":"iOSTrackingDataRequest","time":3,"sentBy":"GoRelay","ports":[21412]}
```

- `time`：0.5–10 秒，默认 3 秒；`ports`：本机监听端口（1 个）；每 1 秒重发一次，默认参数均在界面“高级选项”中可调。
- **注意字段名**：官方 iOS 应用读取的是 `time`、`sentBy`、`ports`。`timeInSeconds` / `clientName` / `port` 不是官方 iOS UDP 监听器使用的字段，本工具不会发送它们。iOS 官方示例见 [VTubeStudioBlendshapeUDPReceiverTest](https://github.com/DenchiSoft/VTubeStudioBlendshapeUDPReceiverTest)。
- iPhone 从请求包的源地址回包到 `ports` 中的端口。GoRelay 监听该端口，接受合法面捕 JSON；不按源 IP 做硬过滤（DHCP 换地址/本机模拟器时更耐用），页面会显示实际来源，UDP 解析失败会计入“无效 UDP 包”。
- 面捕包的官方字段是 C# 序列化后的 PascalCase：`Timestamp`、`Hotkey`、`FaceFound`、`Rotation{x,y,z}`、`Position{x,y,z}`、`BlendShapes:[{k,v}]`、`EyeLeft`、`EyeRight`。解析器同时接受小驼峰写法、忽略未来新增字段；只要求 `FaceFound` 和 `BlendShapes` 存在。
- **Hotkey 当前只读取，不转发**。本工具不调用 `HotkeyTriggerRequest`；手机屏幕热键不会触发 PC 热键。需要在 VTS 里直接触发热键的话，请用别的插件或键位。

### 4.2 GoRelay → PC VTube Studio

连接 `ws://127.0.0.1:8001` 后的握手顺序：

1. 没有 token 时：`AuthenticationTokenRequest` → 等待用户在 VTS 中 Allow → `AuthenticationTokenResponse`，token 存入 `config.json`。
2. `AuthenticationRequest` → `AuthenticationResponse.authenticated=true`。
3. `APIStateRequest` → 取得 `vTubeStudioVersion` 并显示。
4. 进入注入循环：有更新的面捕帧时发送

```json
{
  "apiName": "VTubeStudioPublicAPI",
  "apiVersion": "1.0",
  "requestID": "gorelay-123",
  "messageType": "InjectParameterDataRequest",
  "data": {
    "faceFound": true,
    "mode": "set",
    "parameterValues": [
      {"id": "FaceAngleX", "value": 12.3}
    ]
  }
}
```

- 默认发送帧率 60 帧/秒，可设 10–120；只发最新帧，不排队补帧。
- 每次注入后 VTS 都会回 `InjectParameterDataResponse`；单独的读协程持续排空响应，避免 socket 反压。注入相关的 `APIError` 会进入事件日志。
- token 失效/被撤销时：先清掉旧 token 并重新请求一次；若用户拒绝授权（API Error 50），**不会每几秒反复弹窗**，而是提示“先暂停再开始转发”后等待用户操作。
- 断线自动重连，退避从 1 秒开始，最长 5 秒。修改设置或暂停/开始会完整重启 UDP/WS 循环，但会复用已有 token。
- 注入的 20 项参数只要有一项在当前 VTS 中不存在，整包会返回错误（VTS 的 `InjectDataParamNameNotFound` 453）；工具会在日志中提示，并继续尝试。正常版本的 VTS 均提供这些默认输入。

---

## 5. 参数映射

只做“原始数值 → VTS 输入参数”的逐项换算；没有 VBridger 音节、嘴型求解或模型绑定。所有值最终限制在 VTS 默认输入范围内。

记号：`wrap` 把角度折到 `[-180,180)`；`clamp(x,a,b)` 截断；`blink*`、`jawOpen` 等均来自 ARKit blendshape。

| VTS 参数 | 输入 | 规则 |
| --- | --- | --- |
| `FaceAngleX` | `Rotation.x` | `clamp(wrap(Rotation.x), -30, 30)` |
| `FaceAngleY` | `Rotation.y` | `clamp(-wrap(Rotation.y), -30, 30)` |
| `FaceAngleZ` | `Rotation.z` | `clamp(-wrap(Rotation.z), -30, 30)` |
| `FacePositionX` | `Position.x` | `clamp(-Position.x, -10, 10)` |
| `FacePositionY` | `Position.y` | `clamp(Position.y, -10, 10)` |
| `FacePositionZ` | `Position.z` | `clamp(Position.z, -10, 10)` |
| `EyeOpenLeft` | `eyeBlinkLeft`, `eyeWideLeft` | `clamp(1 - 1.28*blink + 0.24*wide, 0, 1)` |
| `EyeOpenRight` | `eyeBlinkRight`, `eyeWideRight` | 同上 |
| `EyeLeftX` / `EyeRightX` | `EyeLeft.y` / `EyeRight.y` | `clamp(y / 22, -1, 1)`（角度制） |
| `EyeLeftY` / `EyeRightY` | `EyeLeft.x` / `EyeRight.x` | `clamp(-x / 18, -1, 1)`（角度制） |
| `MouthOpen` | `jawOpen` | `clamp(jawOpen, 0, 1)` |
| `MouthSmile` | `mouthSmileLeft`, `mouthSmileRight` | 两者平均 |
| `MouthX` | `mouthLeft`, `mouthRight` | `clamp(mouthLeft - mouthRight, -1, 1)` |
| `BrowLeftY` | `browOuterUpLeft`, `browInnerUp`, `browDownLeft` | `clamp(1.15*(0.65*outerUp + 0.45*innerUp - 1.05*down), -1, 1)` |
| `BrowRightY` | 右侧同名三项 | 同上 |
| `Brows` | 左右 `Brow*Y` | 两者平均 |
| `CheekPuff` | `cheekPuff` | `clamp(..., 0, 1)` |
| `TongueOut` | `tongueOut` | `clamp(..., 0, 1)` |

方向约定：`Rotation.x > 0` 时头向画面右转；`Rotation.y < 0` 表示抬头；`Rotation.z < 0` 表示头向画面右侧倾；`Position.x < 0` 表示脸向画面右移。眼球旋转按公开的 VTS iOS 实测约定换算（`.y` 为水平、`.x` 为垂直，向上为负）。这些换算针对 VTS 默认输入语义，不是相机坐标系下的原样拷贝。

其余 32 个 ARKit 通道（例如 `browDown*` 之外的更多嘴形、鼻子、脸颊细节）不注入；它们不参与上述公式时就被忽略。需要更细的表情请使用 VBridger 等专用方案。

### 平滑

配置项 `smoothing` 取值 `0–0.95`（界面显示为 0–95%）：

```text
α = 1 − smoothing^(60 × Δt)      # Δt 为距上一帧的秒数，限制在 [1/240, 0.25]
smooth = smooth + α × (target − smooth)
```

`smoothing=0` 时不平滑；数值越大越稳、但更迟滞。首帧、与上一帧间隔超过 300ms、以及人脸从丢失恢复时直接对齐当前目标，不从旧值慢慢追赶。`FaceFound=false` 的帧仍会发送，参数置为中性值（眼睛睁开=1，其余=0），由 VTS 决定是否播放 tracking-lost 动作。

---

## 6. 配置说明

`config.json` 示例（[config.example.json](config.example.json) 可直接复制）：

```json
{
  "iosIP": "192.168.1.23",
  "iosPort": 21412,
  "listenPort": 21412,
  "vtsURL": "ws://127.0.0.1:8001",
  "smoothing": 0.35,
  "sendRate": 60,
  "requestIntervalMs": 1000,
  "requestDuration": 3,
  "pluginName": "GoRelay",
  "pluginDeveloper": "GoRelay Local",
  "enabled": true
}
```

| 字段 | 说明 | 范围 / 默认 |
| --- | --- | --- |
| `iosIP` | iPhone 的 IPv4/IPv6 地址；空字符串表示只监听、不主动请求 | 默认空 |
| `iosPort` | iPhone 的 UDP 监听端口 | 1–65535，默认 21412 |
| `listenPort` | 本机接收面捕包的 UDP 端口；会放进请求包的 `ports` | 1–65535，默认 21412 |
| `vtsURL` | PC VTube Studio WebSocket 地址，只能是 `ws(s)://主机:端口` | 默认 `ws://127.0.0.1:8001` |
| `smoothing` | 平滑系数 | 0–0.95，默认 0.35 |
| `sendRate` | 向 VTS 注入的最大帧率 | 10–120，默认 60 |
| `requestIntervalMs` | 保活请求间隔 | 250–5000ms，默认 1000 |
| `requestDuration` | 每次请求覆盖的秒数 | 0.5–10，默认 3 |
| `pluginName` / `pluginDeveloper` | 向 VTS 申请的插件身份 | 各 3–32 字符，默认 GoRelay / GoRelay Local |
| `enabled` | 下次启动是否自动开始 | 默认 true；页面暂停后为 false |
| `authToken` | VTS 授权后自动写入；**不要在网页请求/截图中分享它** | 自动管理，可不手写 |

设置从 Web 页保存后立即写盘；若转发正在运行，会自动重连使新端口/地址生效。`authToken` 只保存在本地 `config.json`（文件权限 `0600`，Windows 上由目录 ACL 决定），不会出现在 `/api/state` 或页面中。删除 `config.json` 或点击“高级选项 → 重置授权”可重新触发 VTS 授权。

不要把 `iosIP` 填成 PC 自己的 IP 来期望连上手机；它必须是 iPhone 的地址。手机热点/NAT/访客 Wi-Fi 隔离等网络结构不在本工具处理范围内。

---

## 7. 从源码构建

要求：Go **1.21+**。唯一第三方依赖是 `github.com/gorilla/websocket v1.5.3`。

```bash
go mod download
go test ./...
# 在 Windows 上：
go build -ldflags="-s -w" -o vts-relay.exe .
# 在 macOS/Linux 本机调试：
go build -ldflags="-s -w" -o vts-relay .
```

本机构建完成后用 `./vts-relay -no-browser` 运行。

> GoLand 如果使用“单文件”运行配置（构建命令行是 `go build main.go`，只编译 `main.go`），本项目的 `openBrowser` / `showError` 也放在 `main.go` 内，因此同样可以直接 Run；不需要改运行配置。用 GoLand 默认的 package 运行配置运行整个目录也可以。

从 macOS/Linux 交叉编译 Windows amd64（推荐）：

```bash
./scripts/build-windows.sh
# 等价于：
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w -X main.version=1.0.0" \
  -o dist/vts-relay.exe .
```

也可以 `make windows` / `make test` / `make race`。产物是单个 exe；HTML/CSS/JS 已通过 `embed.FS` 编入，不需要旁边放任何资源文件（运行时仍会生成 `config.json`）。

本次本地构建验证的 exe 为 Windows amd64；如需 Windows arm64，把 `GOARCH=amd64` 改为 `GOARCH=arm64` 重新构建即可。`dist/` 已在 `.gitignore` 中忽略，源代码仓库不包含二进制文件。

---

## 8. 本地模拟与测试

### 8.1 自动测试

```bash
go test ./...
go test -race ./...
```

覆盖内容：

- `internal/relay/mapping_test.go`：方向符号、角度回绕、钳位、20 项映射、平滑公式/首帧对齐/丢失恢复/时间常数。
- `internal/relay/protocol_test.go`：官方 UDP 包解析、小驼峰兼容、未知字段、非法包、官方请求字段（确认不发 `timeInSeconds` 等无效字段）、注入包结构。
- `internal/relay/config_test.go`：字段校验、配置读写、默认值补齐。
- `internal/relay/integration_test.go`：**真实本机 UDP + 真实本机 WebSocket** 的假 iPhone / 假 VTS 端到端测试；覆盖授权、20 项注入、`faceFound=false`、暂停、token 复用、内置模拟器。
- `internal/webui/server_test.go`：内嵌资源、状态 JSON 不泄露 token、配置校验、跨站/非回环 Host 拒绝、退出回调等。
- 浏览器实测脚本（本次开发环境使用，不在自动测试内）：无头 Edge + Playwright 操作页面并生成 `docs/screenshots/`。

### 8.2 只用界面里的“模拟输入”

启动 `vts-relay.exe`，等页面加载后点 **模拟输入**。内置模拟器以 60 帧/秒产生包含完整 52 个 ARKit 通道、头部旋转/位置、眼球旋转的包，只用于本机验证映射、平滑、仪表和曲线；它不访问 UDP 网卡、不依赖 iPhone。可以没有 VTS（此时“转发速率”为 0，但监控页照常动）；VTS 在线时会实际注入这些模拟值，别同时接真 iPhone。

### 8.3 完整回环联调（假 iPhone + 假 VTS + 真 exe）

准备一个空闲端口布局：模拟 iPhone 占 UDP `21412`，GoRelay 监听 UDP `21413`，模拟 VTS WebSocket 占 TCP `18001`，Web 用 `8787`。可直接复制 [sim-config.example.json](sim-config.example.json) 为 `sim-config.json`。然后开三个终端：

```bash
# 终端 1：假 PC VTube Studio（自动同意插件授权、打印注入计数）
go run ./cmd/mockvts -addr 127.0.0.1:18001

# 终端 2：假 iPhone（等待 iOSTrackingDataRequest 后按请求端口回 60fps 包）
go run ./cmd/sim -listen 127.0.0.1:21412

# 终端 3：GoRelay
go run . -config sim-config.json -no-browser
# 浏览器打开 http://127.0.0.1:8787
```

预期：`mockvts` 打印 `插件认证成功`，之后每秒出现“注入 #60/#120/...，faceFound=true，参数 20 项”；页面显示“转发中”、`60.0 帧/秒`、`人脸已锁定`。`cmd/sim` 是 iPhone 模拟器，**接真 iPhone 时不要运行它**。

### 8.4 本次实测记录

- 端到端：假 iPhone 用 UDP 发送真实面捕 JSON，GoRelay 发出官方请求并回收到 `127.0.0.1:21413`；假 VTS 收到的 `InjectParameterDataRequest` 中 `mode=set`、`parameterValues` 长度 20，`FaceAngleX` 等值与映射公式一致；`faceFound=false` 帧发送中性值。
- 连续运行：输入/转发稳定在 60.0 帧/秒，历史曲线按 5Hz 采样（最多 150 点 = 30 秒）。
- 页面交互：非法 IP 保存返回“iPhone 地址必须是 IPv4 或 IPv6 地址…”；改正后保存触发自动重连并恢复 60fps；暂停/恢复、模拟输入开关、刷新后配置保留均通过；控制台无 CSP/JS 错误。
- 扩展性检查：1440px、900px、390px 宽度下无横向溢出；移动端可操作、可读。
- 未验证：真实 iPhone VTS 回包格式可能随 iOS 版本变化（例如新增字段，本工具会忽略未知字段）；真实 VTS 的授权弹窗、参数存在性、Live2D 模型参数映射需在 Windows 11 上用真机确认。

---

## 9. 排障

| 现象 | 排查 |
| --- | --- |
| 页面显示“控制服务离线” | 确认 exe 还在运行、控制台没关；地址是否为 `http://127.0.0.1:8787`；端口被占时用 `-web 127.0.0.1:8788`。 |
| “无法连接 PC VTube Studio” | 启动 PC VTS；确认设置里已打开“允许插件 API 访问”；默认地址 `ws://127.0.0.1:8001`；VTS 改过端口就同步改。 |
| “等待 VTube Studio 授权”一直不动 | 切到 PC 的 VTube Studio 窗口，看是否被遮挡了 Allow 弹窗；点了 Deny 的话页面会提示，先暂停再开始转发重试。 |
| “已向 iPhone 请求，等待回包” | 手机和 PC 是否同一 Wi-Fi；iPhone 是否打开 3rd Party PC Clients；iPhone 地址/端口是否填对；Windows 防火墙是否允许了 UDP；换一个本机监听端口再保存。 |
| iPhone 发了一两秒就停 | 看高级选项中请求间隔和持续时长；默认是每 1 秒请求 3 秒。网络很差时可把时长调到 5–8 秒，但不要超过 10 秒。 |
| VTS 已连接但没有注入 | VTS 弹出 Allow 后是否点了允许；模型是否加载；日志里是否出现 “VTS API 错误 453”（参数不存在）或其他 `APIError`。 |
| 参数条在动，模型不动 | VTS 只负责接收“输入参数”，需要模型设置把输入参数映射到 Live2D 输出；若同时运行 VBridger 等占用同一参数的插件，先停掉它们（同一参数只能被一个插件以 `set` 模式控制）。 |
| 端口被占用 / 写入 config 失败 | 换一个监听端口；把 exe 放在可写目录（不要放 `Program Files`），或者用 `-config D:\\vts-relay\\config.json`。 |
| Windows SmartScreen 提示未知发布者 | exe 未签名，属于常见提示。仅在信任本仓库源码/构建产物时点击“更多信息 → 仍要运行”；也可以按第 7 节自行构建。 |

日志里的原始 VTS 错误信息会保留在事件面板中，便于搜索 ErrorID（官方错误码列表见 [Files/ErrorID.cs](https://github.com/DenchiSoft/VTubeStudio/blob/master/Files/ErrorID.cs)）。

---

## 10. 已知边界与声明

- 仅面向个人本地使用；**未在真实 iPhone + PC VTube Studio 上验证**，也未在 Windows 11 上运行过 exe（只做了交叉编译）。
- 本工具使用 VTube Studio 公开的 iOS UDP 监听接口和 WebSocket 插件 API，不修改 VTS 进程、不截获 VTS 流量、不做破解。它通过“第三方 PC 客户端”数据而不是手机端直接推流来喂模型；这能否替代 Pro 功能、是否符合你所用 VTS 版本的使用条款，请自行确认。不是 DenchiSoft 官方产品，也不受其支持。
- 只转发 20 个基础面捕输入；热键、高级嘴型、自定义参数创建、模型加载/换装、表情激活等 API 不使用。
- Web 页面无登录鉴权，只靠回环绑定、Host 校验和 Origin 校验防浏览器跨站访问；不要在运行本工具时把 8787 端口反向代理到公网。配置文件里的 `authToken` 是明文，分享日志/配置前请删掉它。
- WebSocket 是明文 `ws://`（默认本机或局域网自管 VTS）；若你把它指向公网/不可信网络，请自行加 TLS/隧道。
- 目前只支持单实例：UDP 监听端口和 Web 端口都只能被一个进程占用。

---

## 11. 目录结构

```text
.
├── main.go                    # 入口：配置、Web 服务、信号/退出、打开浏览器
├── internal/relay/            # UDP、VTS WS、映射、平滑、模拟器、生命周期
│   ├── bridge.go
│   ├── config.go
│   ├── mapping.go
│   ├── protocol.go
│   ├── udp.go
│   ├── vts.go
│   ├── sim.go
│   └── *_test.go
├── internal/webui/            # 内嵌页面 + 本地 JSON API + 安全校验
│   ├── server.go
│   └── web/{index.html,style.css,app.js,favicon.svg}
├── cmd/sim/                   # 假 iPhone（UDP 回包）
├── cmd/mockvts/               # 假 PC VTS（WS 插件 API）
├── config.example.json
├── sim-config.example.json
├── scripts/build-windows.sh
├── docs/screenshots/
└── dist/                      # 本地构建产物（已加入 .gitignore，不提交）
```

### 参考

- [VTube Studio Public API README](https://github.com/DenchiSoft/VTubeStudio)（WebSocket 插件 API、认证、`InjectParameterDataRequest`、错误码）
- [VTubeStudioBlendshapeUDPReceiverTest](https://github.com/DenchiSoft/VTubeStudioBlendshapeUDPReceiverTest)（官方 iOS UDP 请求/包格式示例）
- [VTS Model Settings / 支持的输入参数](https://github.com/DenchiSoft/VTubeStudio/wiki/VTS-Model-Settings)
- [VTube Studio 官方站点](https://denchisoft.com/)
