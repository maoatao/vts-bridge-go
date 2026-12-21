# VTube Studio Bridge

[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Wails v2.8.2](https://img.shields.io/badge/Wails-v2.8.2-DF234F?style=flat-square&logo=wails&logoColor=white)](https://wails.io/)
[![Windows 10/11](https://img.shields.io/badge/Windows-10%2F11-0078D6?style=flat-square)](https://www.microsoft.com/windows/)
[![Version v1.1.1](https://img.shields.io/badge/version-v1.1.1-2F81F7?style=flat-square)](docs/releases/README.md)
[![License MIT](https://img.shields.io/badge/license-MIT-3DA639?style=flat-square)](LICENSE)

**简体中文** | [English](README.en.md)

**仓库地址：** [https://gitee.com/maoatao/vts-bridge-go](https://gitee.com/maoatao/vts-bridge-go) · [https://github.com/maoatao/vts-bridge-go](https://github.com/maoatao/vts-bridge-go)

**iPhone VTube Studio → PC VTube Studio 的极简面捕 UDP 中转工具，Windows 桌面客户端版。**

iPhone 端 VTube Studio 开启“第三方 PC 客户端”后，会向局域网发送 UDP 面捕数据。VTube Studio Bridge 监听这份数据，做必要的参数映射和平滑，再通过 VTube Studio 公开的 WebSocket 插件 API 注入电脑端模型。

桌面客户端版本把原来的浏览器控制台换成了 **Wails v2 桌面窗口**：

- 只有 **中转配置**、**运行日志** 和 **应用设置** 三个页面，不再有人脸预览、曲线图和宣传页式首页；
- 提供 **浅色 / 深色 / 跟随系统** 三种外观模式，主题设置独立保存、立即生效，并同步原生标题栏；
- 原生窗口 + 系统 WebView2，不需要打开浏览器，不再监听 `127.0.0.1:8787`；
- Windows 防火墙支持在中转配置页一键放行（弹出一次 UAC 管理员授权）；
- 首次运行不会自动转发：先填写并保存 iPhone 地址，首次保存后自动开始；之后按 `config.json` 里记录的运行状态直接开始或保持暂停；
- 高级选项只保留发送帧率、请求间隔、请求时长三个正整数输入（支持手动输入和悬停箭头调整）；**应用设置** 页包含外观、版本与预留的更新检查入口、应用信息，以及带二次确认的“恢复出厂设置”；
- 连接地址上下排列：iPhone 地址、第一段说明、PC 地址、第二段说明；网络放行卡片移到页面最下方并横向平铺；
- Windows 保留系统原生的窗口控制按钮，但清空原生窗口标题文字并隐藏标题栏图标，避免与侧栏的应用图标和名称重复；
- 配置改存用户配置目录，并自动导入旧版 `config.json`；应用图标采用蓝底双箭头，Windows exe 已嵌入自定义图标与 DPI 清单。

各版本的变更记录见 [docs/releases/README.md](docs/releases/README.md)。

**浅色**

![中转配置（浅色）](docs/screenshots/client-config.png)

**深色**

![中转配置（深色）](docs/screenshots/client-config-dark.png)

**运行日志**

![运行日志](docs/screenshots/client-logs.png)

**应用设置**

![应用设置](docs/screenshots/client-settings.png)

> 客户端界面截图来自无头浏览器 + 模拟 Wails 桥接的界面验证环境；数据为演示数据。下文「使用指南」中的 PC / iPhone 设置截图来自实际使用界面。界面采用分组卡片与系统蓝色主按钮，不再使用深色背景 + 绿色按钮的旧风格，也不再包含模拟输入。

---

## 1. 验证状态（请先看）

当前桌面客户端的验证范围：

- ✅ `go vet ./...`、`go test ./...`、`go test -race ./...` 通过。
- ✅ UDP 请求/收包、VTube Studio 授权/注入的端到端测试通过（模拟 iPhone 真实 UDP + 模拟 VTube Studio 真实 WebSocket）：60 帧/秒、20 项参数、人脸丢失、暂停/恢复、token 复用。
- ✅ Wails 客户端逻辑测试：首次运行保持暂停、无 iPhone 地址时拒绝开始、首次有效保存自动开始、暂停后再次保存不自动恢复、配置校验/保存/迁移、插件身份固定为项目值、恢复出厂设置回到首次运行状态、token 保留、主题持久化、日志清空、重置授权、启动警告。
- ✅ 无头 Edge 加载真实前端并以 mock Wails 桥接操作：左侧菜单为“中转配置 / 运行日志 / 应用设置”；状态栏标签为 Bridge / iPhone / PC，连接区按“iPhone 地址、第一段说明、PC 地址、第二段说明”排列且提示文字单行不换行，界面无 `VTS` 缩写；高级选项只有发送帧率、请求间隔、请求时长三项（单位在标签后，正整数，悬停箭头位于输入框最右侧），插件身份输入已移除；网络放行卡片在页面底部整行平铺；应用设置页包含外观、版本（含预留的更新检查）、应用信息和恢复出厂设置；首次运行“等待配置”、首次保存自动开始、非法 IP 报错、保存、暂停/恢复、防火墙按钮状态切换、复制/清空日志；浅色 / 深色 / 跟随系统切换及 `prefers-color-scheme` 跟随、原生标题栏调用；恢复出厂设置弹窗可取消/确认并回到首次运行状态；960×640 无横向溢出；无 JS/CSP 错误。
- ✅ Windows amd64 客户端可交叉编译为 **PE32+ GUI** 单文件，并已在 Windows 实机完成基本连接与转发验证（iPhone 回包、连接 VTube Studio）。
- ⚠️ **Windows 防火墙的 PowerShell 查询、UAC 提权、`netsh` 加规则这条路径只通过了交叉编译和代码检查，尚未在 Windows 上实际点击确认**；实机验证时请重点看 `%APPDATA%\VTubeStudioBridge\config.json`、防火墙卡片状态和 UAC 提示。
- 说明：v1.0 Web 控制台版曾在 Windows 实机验证网络链路；当前桌面客户端也已由作者在 Windows 实机连接成功。UAC / 防火墙自动配置路径仍需单独确认。

**任何真机/Windows 验证发现的问题，优先看第 10 节排障，并把运行日志页内容贴出来。**

---

## 2. 快速开始（Windows 11）

1. 从 Release 下载 Windows 附件（当前版本为 `VTubeStudioBridge_1.1.1_windows_amd64.exe`），双击运行；也可以从源码构建。出现的是程序窗口，不再自动打开浏览器。
2. PC 端 VTube Studio：在插件设置里打开 **“开启API（允许安装插件） / Allow Plugin API access”**，确认端口为 `8001`。
3. iPhone 端 VTube Studio：设置最下方打开 **“第三方 PC 客户端”** → 打开 **“激活”** → 点击 **“显示 IP”**，记下手机 IPv4 和端口（默认 `21412`）。手机与 PC 必须在同一局域网。
4. 在客户端 **中转配置** 页填写：
   - **iPhone 地址**：手机显示的 IPv4 地址；
   - **PC 地址**：通常为 `127.0.0.1`；VTube Studio 在另一台电脑上时填那台电脑的 IP；
   - 点击右下角 **保存并应用**。第一次填写 iPhone 地址并保存后，转发会自动开始，不需要再点“开始转发”。
5. 首次连接 VTube Studio 时会弹出插件授权窗口（插件身份固定为 **VTube Studio Bridge / vts-bridge-go@maoatao**），点击 **允许 / Allow**。顶部状态应变为“转发中”。**如果授权后未生效：请退出并重启对应端的 VTube Studio 应用（PC 端或 iPhone 端），再回到本客户端重新开始转发。**
6. 如果状态是“已请求，等待回包”或一直没有数据：
   - 看页面下方 **网络放行** 卡片；
   - 如果是“尚未放行”，点击 **允许通过防火墙**，在 UAC 提示中允许管理员操作；
   - 请确认 Windows 当前网络为“专用网络”，并且手机与 PC 在同一个 Wi-Fi/子网。
7. 想看事件：点左侧 **运行日志**。中转配置页和运行日志页的内容会持续自动刷新。

### 使用指南（带截图）

下面的截图来自 Windows PC + iPhone 的实际界面；图中的 `10.0.0.199` 只是示例 IP。

**1. PC 端 VTube Studio：开启插件 API**

打开 PC 端 VTube Studio 的插件设置，打开 **“开启API（允许安装插件）”** 开关，确认端口为 `8001`。看到 **“API 已就绪”**、API 网址 `ws://0.0.0.0:8001` 即表示可以连接；插件连上后，界面会显示“插件已连接：1”。

<img src="docs/screenshots/guide-pc-vts-api.png" width="560" alt="PC 端 VTube Studio 插件 API 设置">

**2. iPhone 端 VTube Studio：开启第三方 PC 客户端并查看 IP**

在 iPhone 端 VTube Studio 设置最下方找到 **“第三方 PC 客户端”**，打开 **“激活”**，再点 **“显示 IP”**。弹窗会显示端口（默认 `21412`）和 iPhone 的 IPv4 地址；把这个 IPv4 填到本客户端的 **iPhone 地址**。

<p>
  <img src="docs/screenshots/guide-iphone-ip.jpg" width="300" alt="iPhone 端显示 IP 与端口">
  <img src="docs/screenshots/guide-iphone-third-party.jpg" width="300" alt="iPhone 端第三方 PC 客户端已激活">
</p>

本客户端开始转发后，iPhone 端状态应显示 **“已连接的客户端：1”**。

**3. Windows 首次运行：允许防火墙提示**

首次启动 `VTubeStudioBridge_*.exe` 时，Windows 安全中心可能弹出“是否要允许公共网络和专用网络访问此应用？”的提示。确认文件名是本项目后点击 **“允许”**。如果误点了取消，再到客户端的 **网络放行** 卡片点 **“允许通过防火墙”**，或到 Windows 防火墙手动放行当前 exe。

<img src="docs/screenshots/guide-windows-firewall.png" width="560" alt="Windows 安全中心首次运行防火墙提示">

**4. 在客户端保存地址并允许插件授权**

在 **中转配置** 页面填写 iPhone 地址和 PC 地址。PC 地址在本机运行时填 `127.0.0.1`，VTube Studio 在另一台电脑时填那台电脑的 IP。点击 **保存并应用** 后，第一次连接会弹出 VTube Studio 插件授权窗口；插件名称为 **VTube Studio Bridge**，开发者名称为 **vts-bridge-go@maoatao**，核对后点击 **“允许”**。

<img src="docs/screenshots/guide-vts-allow.jpg" width="480" alt="VTube Studio 插件授权弹窗">

> **⚠️ 授权后未生效？** 无论 PC 端还是 iPhone 端的 VTube Studio，如果授权后仍未生效，请退出并重启对应端的 VTube Studio 应用（PC 端重启电脑上的 VTube Studio，iPhone 端上滑关闭后重新打开），再回到本客户端重新开始转发。

界面只保留 **iPhone 地址** 和 **PC 地址** 两个网络输入，不开放容易填错的端口/协议：

- iPhone 端 VTube Studio UDP 监听端口固定按官方默认值 `21412` 使用；
- 本机监听端口从配置里的 `listenPort`（默认 `21412`）开始自动寻找空闲端口，被占用就顺序尝试 `21413`、`21414`…（最多连续 100 个），实际端口自动写入请求包并在状态栏显示；
- PC VTube Studio 插件 API 固定按 `ws://<PC VTube Studio 地址>:8001` 连接（VTube Studio 官方插件 API 是本机明文 WebSocket，默认端口 8001；没有 wss 选项）。

> Windows 11 自带 WebView2 运行时；精简版系统或旧系统若窗口空白/提示缺少 WebView2，请安装微软的 WebView2 Runtime。
>
> 首次启动如果用户配置目录中没有 `config.json`，程序会依次尝试导入当前工作目录、exe 同目录以及上一版 Wails 客户端的 `%APPDATA%\VTSRelay\config.json`。导入后建议不要再用旧版程序同时运行。

**关于“首次不转发”的状态保存：**

- 全新安装没有 `config.json` 时，默认 `enabled=false`，UDP 不会开始监听，VTube Studio 也不会收到连接/授权请求；顶部显示“等待配置”，开始按钮保持禁用。
- 第一次成功保存了有效的 iPhone 地址后，会自动开始转发并把 `enabled=true` 写入 `config.json`。
- 之后每次保存设置都会沿用当时的运行/暂停状态；点“暂停转发”会把 `enabled=false` 持久化，下次打开保持暂停，不会偷偷恢复。
- `config.json` 就是本应用的状态存储：除了连接设置，还保存 `theme`、`enabled`、VTube Studio `authToken` 等。删除它可恢复首次运行状态（会失去 token）。

![首次运行：等待配置](docs/screenshots/client-first-run.png)

### 命令行参数

```text
VTubeStudioBridge_1.1.1_windows_amd64.exe [-config <配置文件路径>] [-version]
```

- 文件名格式为 `VTubeStudioBridge_<版本>_<系统>_<架构>.<扩展名>`；以后下载新版本时，把示例中的 `1.1.1` 换成对应版本号。
- `-config`：显式指定配置文件；留空使用用户配置目录。
- `-version`：打印版本并退出；`-H windowsgui` 构建下没有控制台，通常可忽略此参数。
- 不再有 `-web`、`-no-browser` 参数。

### 配置文件在哪里

| 系统 | 默认位置 |
| --- | --- |
| Windows | `%APPDATA%\VTubeStudioBridge\config.json` |
| 显式指定 | `VTubeStudioBridge_1.1.1_windows_amd64.exe -config D:\VTubeStudioBridge\config.json` |

如果配置文件损坏，程序会把它改名为 `config.json.invalid-<时间>.json` 备份，再用默认设置启动，并在运行日志页给出警告。

---

## 3. 网络放行（Windows 防火墙）

Windows 上监听 UDP 端口后，iPhone 的回包可能被 Windows Defender 防火墙拦截。客户端提供了一键处理：

- 启动时会在后台检查是否已有名为 **`VTube Studio Bridge UDP-In`** 的规则；中转配置页会显示“已放行 / 尚未放行 / 状态未知 / 无需配置”。
- 点击 **允许通过防火墙** 会弹出一次 **UAC 管理员授权**；同意后，程序的一个隐藏助手模式会调用 `netsh advfirewall`：
  - 方向：入站
  - 协议：UDP
  - 程序：当前 Windows exe 的完整路径
  - 配置文件：专用网络、域网络
  - 规则名：`VTube Studio Bridge UDP-In`
- 规则按程序添加，**不是写死端口**，所以本机监听端口自动顺延后不需要重新放行。
- 程序平时不以管理员身份运行，也不需要一直提权；UAC 只用于添加规则的那一次操作。
- 规则添加时会顺带清理旧版本使用的 `VTS Relay UDP-In` 规则，避免遗留旧规则。
- 如果移动了 exe 的位置，回到中转配置页点 **重新应用规则** 即可刷新路径。
- 规则只对“专用 / 域”网络生效。若 Windows 把当前 Wi-Fi 识别为“公用网络”，需要在 Windows 网络设置里改为“专用网络”，规则才会应用。
- 第三方防火墙（火绒、360、公司终端防护等）不受 Windows 防火墙 API 控制，仍可能需要手动放行。
- 手动删除规则：

```bat
netsh advfirewall firewall delete rule name="VTube Studio Bridge UDP-In"
```

> 实现细节：状态查询使用 `powershell.exe Get-NetFirewallRule`，只缓存结果并每 300ms 随状态返回，不会频繁起进程；添加规则才启动 UAC 提权助手。UAC 被取消时会写入一条日志，不修改规则。

---

## 4. 数据流与协议

```text
                       iOSTrackingDataRequest (UDP)
        iPhone VTube Studio  ◀──────────────────────────────────  VTube Studio Bridge
        UDP :21412                                      UDP 监听 :21412
             │
             │ 每帧：Timestamp / FaceFound / 52×BlendShapes /
             │       Rotation / Position / EyeLeft / EyeRight / Hotkey
             ▼
        VTube Studio Bridge  ── 参数映射 + 平滑 ──▶  WebSocket  ──▶  PC VTube Studio
                                           InjectParameterDataRequest     ws://127.0.0.1:8001
```

### 4.1 iPhone → VTube Studio Bridge

VTube Studio Bridge 周期性向 `iPhone地址:iOS端口` 发送：

```json
{"messageType":"iOSTrackingDataRequest","time":3,"sentBy":"VTube Studio Bridge","ports":[21412]}
```

- `time`：1–10 的整数秒，默认 3 秒；`ports`：本机监听端口（1 个，自动顺延）；默认每 1 秒重发一次；时间参数可在“高级选项”调整。
- **字段名注意**：官方 iOS 应用读取的是 `time`、`sentBy`、`ports`。`timeInSeconds` / `clientName` / `port` 不是官方 iOS UDP 监听器使用的字段，本工具不会发送它们。官方示例见 [VTubeStudioBlendshapeUDPReceiverTest](https://github.com/DenchiSoft/VTubeStudioBlendshapeUDPReceiverTest)。
- 面捕包官方字段为 PascalCase：`Timestamp`、`Hotkey`、`FaceFound`、`Rotation{x,y,z}`、`Position{x,y,z}`、`BlendShapes:[{k,v}]`、`EyeLeft`、`EyeRight`。解析器同时接受小驼峰、忽略未知字段；必须包含 `FaceFound` 和 `BlendShapes`。
- 不按来源 IP 做硬过滤（DHCP 换地址、本机模拟器更耐用），日志会显示实际来源；异常 UDP 包不会计入数据流。
- **Hotkey 只读取，不转发**；手机屏幕热键不会触发 PC 热键。

### 4.2 VTube Studio Bridge → PC VTube Studio

连接 `ws://127.0.0.1:8001` 后：

1. 无 token：`AuthenticationTokenRequest` → 用户在 VTube Studio 弹窗点 Allow → `AuthenticationTokenResponse`，token 存入 `config.json`。
2. `AuthenticationRequest` → `AuthenticationResponse.authenticated=true`。
3. `APIStateRequest` 获取 VTube Studio 版本。
4. 注入循环：有新帧时发送 `InjectParameterDataRequest`（`mode:"set"`、`faceFound`、`parameterValues`），默认 60 帧/秒、只发最新帧。

行为细节：

- 单独的读协程持续排空 VTube Studio 响应；注入相关的 `APIError` 进入日志。
- 旧 token 无效时清掉并重新请求一次；用户拒绝授权（API Error 50）后不会每几秒反复弹窗，而是提示“先暂停再开始转发”。
- 断线自动重连（1s 起、最长 5s）；保存设置/暂停/开始会重启 UDP 和 WS 循环，但复用已有 token。
- 若当前 VTube Studio 缺少 20 个默认输入中的任意一个，整包会返回 `InjectDataParamNameNotFound`（453），运行日志页会提示；正常版本 VTube Studio 均提供这些默认输入。
- token 只存在本地配置中，**不会**通过 Wails 状态对象传给前端。

---

## 5. 参数映射

只做“原始数值 → VTube Studio 输入参数”的逐项换算；没有 VBridger 音节、嘴型求解或模型绑定。所有值限制在 VTube Studio 默认输入范围内。

记号：`wrap` 把角度折到 `[-180,180)`；`clamp(x,a,b)` 截断。

| VTube Studio 参数 | 输入 | 规则 |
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

方向约定：`Rotation.x > 0` 时头向画面右转；`Rotation.y < 0` 表示抬头；`Rotation.z < 0` 表示头向画面右侧倾；`Position.x < 0` 表示脸向画面右移。眼球旋转按公开的 VTube Studio iOS 实测约定换算（`.y` 水平、`.x` 垂直，向上为负）。

其余 32 个 ARKit 通道不注入；需要更细的表情请使用 VBridger 等专用方案。

### 平滑

配置项 `smoothing` 取值 `0–0.95`（界面显示为 0–95%）：

```text
α = 1 − smoothing^(60 × Δt)      # Δt 为距上一帧的秒数，限制在 [1/240, 0.25]
smooth = smooth + α × (target − smooth)
```

`smoothing=0` 时不平滑；数值越大越稳、但更迟滞。首帧、间隔超过 300ms、以及人脸从丢失恢复时直接对齐当前目标。`FaceFound=false` 的帧仍会发送，参数置为中性值（眼睛睁开=1，其余=0）。

---

## 6. 配置说明

默认使用用户配置目录里的 `config.json`（见第 2 节）；可以复制 [config.example.json](config.example.json) 作为起点。字段如下：

| 字段 | 说明 | 范围 / 默认 |
| --- | --- | --- |
| `iosIP` | iPhone 的 IPv4/IPv6 地址；为空时应用保持暂停，开始按钮不可用 | 默认空 |
| `iosPort` | iPhone 的 UDP 监听端口，界面不开放 | 固定使用官方默认 21412 |
| `listenPort` | 本机接收面捕包的起始端口；被占用时启动时自动往后顺延，实际端口写入请求包并回写本字段 | 默认 21412；可手工编辑 config.json 改变起始值 |
| `vtsURL` | PC VTube Studio WebSocket 地址；界面只填 IP，保存时固定拼成 `ws://<IP>:8001` | 默认 `ws://127.0.0.1:8001` |
| `smoothing` | 平滑系数 | 0–0.95，默认 0.35 |
| `sendRate` | 向 VTube Studio 注入的最大帧率 | 10–120，默认 60 |
| `requestIntervalMs` | 保活请求间隔 | 250–5000ms，默认 1000 |
| `requestDuration` | 每次请求覆盖的秒数 | 1–10 的整数，默认 3 |
| `pluginName` / `pluginDeveloper` | 向 VTube Studio 申请的插件身份，界面不开放 | 程序固定为 `VTube Studio Bridge` / `vts-bridge-go@maoatao`，启动和保存时会覆盖旧值 |
| `theme` | 外观模式：`system` 跟随系统、`light` 浅色、`dark` 深色 | 默认 `system` |
| `enabled` | 上次的运行状态；下次启动按此状态自动开始/保持暂停 | 全新配置默认 false；首次配置完成后为 true |
| `authToken` | VTube Studio 授权后自动写入；**不要分享** | 自动管理，可不手写 |

`theme` 在 **应用设置** 页的“外观”分段控件里立即切换，不需要点“保存并应用”，也不会重启 UDP / VTube Studio 连接；程序同时缓存到前端 `localStorage`，用于下次启动时在配置读取完成前就绘制正确主题。`system` 模式会监听系统外观变化；切换主题时还会调用 Wails 的 `WindowSetLightTheme` / `WindowSetDarkTheme` / `WindowSetSystemDefaultTheme` 同步原生标题栏。

`authToken` 只保存在本地配置文件中，不通过 Wails 前端状态返回。删除配置文件、在高级选项点“重置授权”，或换一台机器后，VTube Studio 会重新询问授权。若旧版程序正在使用同一个 `config.json`，不要两个版本同时运行（会争用 UDP 端口并重复请求）。

插件名称和开发者名称都来自 VTube Studio 插件 API 的认证请求，会显示在 Allow 弹窗和插件列表里；token 也绑定这对身份。普通用户不需要改它们，因此界面已隐藏，并固定为项目相关的 `VTube Studio Bridge` / `vts-bridge-go@maoatao`。旧配置里的 `GoRelay`、`maoatao` 等身份会被覆盖，旧 token 随之失效，首次连接时重新点一次 Allow 即可。

**应用设置** 页里的“恢复出厂设置”需要二次确认：会停止转发、清除 `iosIP`、平滑/帧率/请求参数、主题、授权 token 和全部日志事件，并把 `config.json` 写回默认值，效果等同第一次打开（`enabled=false`，iPhone 地址为空，主题跟随系统）。Windows 防火墙规则属于系统级设置，不会随这个按钮删除；需要的话仍可在“网络放行”卡片重新应用或手动移除。

### 字体与图标

- **字体**：Windows 上使用内置的 **HarmonyOS Sans SC Regular**（位于 `frontend/fonts/`，随 exe 打包），中英文都用它；只有 Regular 一个字重，粗体由 WebView 合成。需要回退时使用 `Segoe UI Variable` / `Microsoft YaHei UI`。
- HarmonyOS Sans 的许可允许随软件嵌入和再分发；许可原文保存在 [frontend/fonts/HarmonyOS_Sans_LICENSE.txt](frontend/fonts/HarmonyOS_Sans_LICENSE.txt)，应用设置 → 应用信息中标注了字体名称、版权和许可名称。
- **图标**：`build/icon.svg` 是源图，导出的 `appicon.png` / `appicon.ico` 位于 `build/`。Windows 构建会通过 `rsrc_windows_amd64.syso` 自动把图标和 DPI 清单链接进 exe。

---

## 7. 从源码构建

要求：

- Go **1.21+**（当前依赖 Wails v2.8.2）
- Windows 目标：Windows 11（WebView2 运行时通常已内置），交叉编译不需要 C 编译器
- 不需要安装 Wails CLI，不需要 Node/Vite；`frontend/` 是纯 HTML/CSS/JS，已通过 `embed.FS` 打包

```bash
go test ./...

# Windows amd64 单文件 GUI exe
./scripts/build-windows.sh
```

发布产物采用 `VTubeStudioBridge_<版本>_windows_amd64.exe` 命名，并同时生成同名 `.sha256` 文件。当前 v1.1.1 的构建产物是：

```text
dist/VTubeStudioBridge_1.1.1_windows_amd64.exe
dist/VTubeStudioBridge_1.1.1_windows_amd64.exe.sha256
```

构建脚本等价于：

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -tags "desktop,production" \
  -ldflags="-H windowsgui -s -w -X main.version=1.1.1" \
  -o dist/VTubeStudioBridge_1.1.1_windows_amd64.exe .
```

也可以 `make windows`、`make run`、`make test`、`make race`。

Windows 图标/清单资源已预先生成在仓库根目录的 `rsrc_windows_amd64.syso`，普通 Windows 构建会自动链接它。修改 `build/appicon.ico` 或 `build/app.manifest` 后，可用以下命令重生成：

```bash
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 \
  -ico build/appicon.ico -manifest build/app.manifest \
  -o rsrc_windows_amd64.syso
```

> **GoLand**：桌面版由 `main.go`、`app.go`、`config_boot.go` 以及 `internal/` 多个文件组成，**不能再使用“单文件运行配置（go build main.go）”**。请把 Run Configuration 的 Run kind 改为 **Directory / Package**，指向项目根目录；不需要额外参数即可启动。`-tags production` 可选（不传也能运行，但 `production` 是发布模式）。
>
> `dist/` 已在 `.gitignore` 中忽略，源代码仓库不包含 exe。需要分发时，把 `scripts/build-windows.sh` 生成的 `dist/VTubeStudioBridge_<版本>_windows_amd64.exe` 和对应的 `.sha256` 作为 Release 附件上传，不要提交进 Git。

---

## 8. 本地测试

### 8.1 自动测试

```bash
go test ./...
go test -race ./...
```

覆盖内容：

- `internal/relay/*_test.go`：映射方向/角度回绕/平滑、UDP 包解析、官方请求字段、本机监听端口被占用时自动往后顺延、`SimulatedTracking` 的 52 个 blendshape、真实的假 iPhone UDP + 假 VTube Studio WebSocket 端到端（授权、20 项注入、`faceFound=false`、暂停、token 复用）。
- `app_test.go`：旧配置迁移、损坏配置备份、首次运行保持暂停、无地址时不能开始、首次配置自动开始、暂停状态不被后续保存覆盖、配置保存/校验、隐藏字段固定值、恢复出厂设置回到默认状态并清除 token、UIState 不泄露 token、主题设置持久化且不重启转发、日志清空、重置授权、启动警告。
- `internal/firewall/firewall_other_test.go`：非 Windows 平台状态和 `ErrUnsupported`。
- 前端没有进入 `go test`：开发时使用无头 Edge + mock Wails 桥接做了交互验证（中转配置 / 运行日志 / 应用设置页、校验、保存、暂停、主题切换、防火墙状态、复制/清空日志、恢复出厂设置、960×640 布局）。

### 8.2 完整回环联调（假 iPhone + 假 VTube Studio + 真客户端）

客户端已移除“模拟输入”按钮。下面的 `cmd/sim` 和 `cmd/mockvts` 只是开发用的假设备：`cmd/sim` 占 UDP `21412`，VTube Studio Bridge 监听 UDP `21413`，模拟 VTube Studio WebSocket 占 TCP `18001`。复制 [sim-config.example.json](sim-config.example.json) 为 `sim-config.json`，开三个终端：

```bash
# 终端 1：假 PC VTube Studio（自动同意插件授权、打印注入计数）
go run ./cmd/mockvts -addr 127.0.0.1:18001

# 终端 2：假 iPhone（等待 iOSTrackingDataRequest 后按请求端口回 60fps 包）
go run ./cmd/sim -listen 127.0.0.1:21412

# 终端 3：桌面客户端，显式使用回环测试配置
cp sim-config.example.json sim-config.json
go run -tags production . -config "$PWD/sim-config.json"
```

预期：`mockvts` 打印“插件认证成功”，之后每秒出现“注入 #60/#120/...、faceFound=true、参数 20 项”；客户端状态显示“转发中”、输入/转发 60.0 帧/秒。接真 iPhone 时不要运行 `cmd/sim`。

### 8.3 本次分支验证记录

- Windows 实机：作者反馈 v1.1.0 可正常连接 VTube Studio 并接收 iPhone 回包，界面显示输入/转发帧率。
- Windows 交叉编译：`dist/VTubeStudioBridge_1.1.1_windows_amd64.exe` 为 `PE32+ executable (GUI) x86-64`，大小约 19 MB（含 7.9 MB 的 HarmonyOS Sans 字体）；`CGO_ENABLED=0`；PE 包含 `.rsrc` 资源段（图标 + DPI 清单）。
- 模拟 Wails 桥接的 UI 测试：左侧菜单为“中转配置 / 运行日志 / 应用设置”；首次运行为“等待配置”、开始按钮禁用、提示“先完成首次配置”、连接区只有 `cfgIosIp` / `cfgVtsIp` 两个输入，状态栏标签为 Bridge / iPhone / PC，PC 地址位于两段网络提示之间，两段提示均为单行，品牌名完整显示、HarmonyOS 字体文件可加载；高级选项三个数字项箭头初始隐藏、悬停显示并位于输入框右边缘，手动输入小数显示“仅支持正整数”并阻止保存，箭头可调整发送帧率或按 50 毫秒步进请求间隔；填写两个 IP 并保存后使用 `ws://127.0.0.1:8001` 和固定 iPhone 端口并自动变为“转发中”，网络放行卡片与表单同宽并位于页面底部；浅色 / 深色 / 跟随系统切换及原生主题调用正确，`prefers-color-scheme` 变暗/变亮时系统模式自动跟随；应用设置页显示外观、当前版本 v1.1.1、禁用状态的检查更新入口、应用信息和恢复出厂设置；日志 7 行；恢复出厂设置弹窗取消不改变状态，二次确认后回到空 iPhone 地址、默认数值、system 主题和“等待配置”，并清空 token；960×640 无横向溢出；页面无旧品牌、无“模拟”文案或按钮、无旧人脸/图表元素；无控制台错误。
- Windows 防火墙/UAC/`netsh` 自动添加规则路径、异常网络和长时间运行尚未充分验证，见第 1 节。

---

## 9. 排障

| 现象 | 排查 |
| --- | --- |
| 窗口空白、一直显示“后台未响应” | 等待 1–2 秒看是否恢复；确认不是从源码用“单文件运行配置”启动（见第 7 节 GoLand 提示）；Windows 上确认 WebView2 Runtime 存在。重启客户端，再看日志页。 |
| 顶部“VTube Studio 未连接” | 启动 PC VTube Studio；确认“开启API（允许安装插件）”已打开；检查 PC 地址是否正确（插件 API 固定连 `ws://该IP:8001`）；查看中转配置页黄色/红色提示与运行日志。 |
| “等待 VTube Studio 授权”一直不动 | 切到 PC 的 VTube Studio 窗口，看是否被遮挡了 Allow 弹窗；如果之前点了 Deny，页面会提示，先暂停再开始转发重试。 |
| 已经点“允许”，但授权后未生效 | **无论 PC 端还是 iPhone 端的 VTube Studio，请退出并重启对应端的 VTube Studio 应用**，再回到本客户端重新开始转发。确认 PC 端“插件已连接：1”、iPhone 端“已连接的客户端：1”。 |
| “已请求，等待回包” / “还没有收到 iPhone 回包” | 手机与 PC 同一 Wi-Fi；iPhone 已开启第三方 PC 客户端；iPhone 地址/端口正确；先在“网络放行”卡片点“允许通过防火墙”；Windows 网络设为“专用网络”；确认 Windows 防火墙或第三方安全软件没有拦截。 |
| 防火墙按钮点击后没反应/报错 | 检查 UAC 是否被取消；Windows 不是专用/域网络；公司策略或第三方防火墙可能禁止 `netsh`；把报错日志保留。如果 `netsh` 添加失败，可手动放行所下载 exe 的 UDP 入站。 |
| 已放行但 iPhone 还是没有回包 | 可能你之前手动放行的是旧端口/其他程序；尝试“重新应用规则”；也检查手机热点、Wi-Fi 隔离、路由器 AP 隔离。 |
| 参数条/状态正常但模型不动 | VTube Studio 只接收“输入参数”，模型设置里需把 `FaceAngleX/Y/Z`、`EyeOpenLeft/Right`、`MouthOpen` 等输入映射到 Live2D 输出。若同时运行 VBridger 等占用同一参数的插件，先停掉它们。 |
| 本机端口被占用 / 配置写入失败 | 程序会自动顺延查找本机空闲端口；如果 100 个连续端口都失败，先关闭占用 UDP 的程序再重试。配置写入失败时把 exe 放在可写目录，或用 `-config` 指向可写路径。 |
| iPhone 发一两秒就停 | 高级选项里请求间隔/持续时长默认是每 1 秒请求 3 秒；网络很差时可把持续时长调到 5–8 秒（不要超过 10 秒）。 |
| Windows SmartScreen 提示未知发布者 | exe 未签名，常见提示。仅在信任本仓库源码/构建产物时点“更多信息 → 仍要运行”；也可按第 7 节自行构建。 |
| 打不开原来的 `http://127.0.0.1:8787` | 这个地址已经没有了。桌面客户端不需要也不提供 Web 控制台；请直接操作程序窗口。 |

---

## 10. 已知边界与声明

- 仅面向个人本地使用；Windows 实机已能连接 VTube Studio 并转发 iPhone 面捕数据，但 Windows 防火墙 UAC 自动配置路径、异常网络和长时间运行尚未充分验证。
- 使用 VTube Studio 公开的 iOS UDP 监听接口和 WebSocket 插件 API，不修改 VTube Studio 进程、不做破解。通过“第三方 PC 客户端”数据喂模型是否能替代 Pro 功能、是否符合你所用 VTube Studio 版本的使用条款，请自行确认。不是 DenchiSoft 官方产品，也不受其支持。
- 只转发 20 个基础面捕输入；热键、高级嘴型、自定义参数、模型加载/换装、表情激活等 API 不使用。
- 自动防火墙放行只针对 Windows Defender 防火墙、当前 exe、UDP 入站、专用/域网络；第三方防火墙和系统策略可能仍需手动处理。
- 配置里的 `authToken` 是明文；分享配置、日志或截图前检查并删除它。程序不会通过前端状态对象返回 token。
- WebSocket 是明文 `ws://`（默认本机）；若指向公网/不可信网络，请自行加 TLS/隧道。
- 目前是单实例的普通桌面程序，不做托盘、开机启动、自动更新或静默安装。

---

## 11. 目录结构

```text
.
├── main.go                  # Wails 入口与窗口参数
├── app.go                   # 绑定给前端的 App 控制器（配置/状态/防火墙/日志）
├── app_test.go
├── config_boot.go           # 用户配置目录、旧配置导入、损坏配置备份
├── frontend/                # 纯 HTML/CSS/JS，经 embed.FS 打包（无 Node 构建）
│   ├── index.html
│   ├── app.js
│   ├── style.css
│   ├── favicon.svg
│   └── fonts/               # HarmonyOS Sans SC + 字体许可
├── build/                   # 图标源文件、PNG/ICO/ICNS、Windows DPI 清单
├── rsrc_windows_amd64.syso  # Windows exe 图标与清单资源（go build 自动链接）
├── internal/relay/          # UDP、VTube Studio WS、映射、平滑、生命周期（及 cmd/sim 用的数据生成器）
├── internal/firewall/       # Windows 防火墙检测、UAC 助手、规则管理
├── cmd/sim/                 # 假 iPhone（UDP 回包）
├── cmd/mockvts/             # 假 PC VTube Studio（WS 插件 API）
├── config.example.json
├── sim-config.example.json
├── scripts/build-windows.sh
├── docs/
│   ├── screenshots/
│   └── releases/            # 各版本变更记录与总目录
└── dist/                    # 本地构建产物（已忽略，不提交；发布用 Release 附件）
```

### 参考

- [VTube Studio Public API README](https://github.com/DenchiSoft/VTubeStudio)
- [VTubeStudioBlendshapeUDPReceiverTest](https://github.com/DenchiSoft/VTubeStudioBlendshapeUDPReceiverTest)
- [VTube Studio Model Settings / 支持的输入参数](https://github.com/DenchiSoft/VTubeStudio/wiki/VTS-Model-Settings)
- [Wails v2 文档](https://wails.io/)
