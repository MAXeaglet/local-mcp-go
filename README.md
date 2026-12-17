# LocalMCP Go

[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Zero CGo](https://img.shields.io/badge/CGo-0%20%7C%20Pure%20Go-2ea44f)](#核心特点)
[![Platforms](https://img.shields.io/badge/Platforms-Windows%20%7C%20macOS%20%7C%20Linux%20%7C%20Android-blue)](#快速安装)
[![License](https://img.shields.io/badge/License-Apache%202.0-orange)](./LICENSE)
[![LINUX DO](https://img.shields.io/badge/Community-LINUX%20DO-1f2328?logo=discourse&logoColor=white)](https://linux.do/)

**LocalMCP Go** 是开源项目 [ssesweb/local-mcp](https://github.com/ssesweb/local-mcp) 的纯 Go 单二进制重写与深度演进版本。它把一台本地电脑或 Android 设备变成可安全授权、随时随地接入的 **MCP 能力网关与多智能体编排中枢**——以约 **9.6–10.9 MB、零 CGo、极简外部依赖** 的原生可执行文件（以及约 **27.8 MB** 的免 Root Android APK），替代重型 Electron 桌面端，提供轻量系统托盘与内置浏览器管理控制台（`/admin`）。

---

## 核心特点

### 1. 极致轻量：单二进制、零 CGo、超低内存常驻
- **极简依赖**：全项目零 CGo，整个 `go.mod` 仅依赖 Go 官方扩展库 `golang.org/x/sys` 与 `golang.org/x/crypto`，甚至移除了 `modernc.org/sqlite`，改用自研的零依赖纯 Go 只读 SQLite 读取器读取本地会话与工具索引。
- **小巧体积**：Windows / macOS / Linux（`amd64` & `arm64`）与 Android（`arm64`）7 平台单文件二进制约 **9.6–10.9 MB**（`.deb` 约 **3.2–3.6 MB**，`.tar.gz`/`.zip` 约 **3.9–4.5 MB**，`.AppImage`/`.dmg` 约 **4.4–5.1 MB**，原生 Android APK 约 **27.8 MB**），无需 Node.js、Python 或 Electron 运行时。
- **激进的内存优化**：内置低内存配置（`GOGC=20`、`GOMEMLIMIT=4 MiB`、有界缓存通道与主动内存回收，并在 Windows 上释放 Go FIPS DRBG 预留页），作为后台常驻服务几乎无资源感知。

### 2. 双协议接入 + 上游 MCP 聚合网关
- **远程 Streamable HTTP + 本地 `stdio` 双模式**：
  - `/mcp` 完整支持 MCP Streamable HTTP（POST JSON-RPC 2.0 单请求/批处理、GET SSE `notifications/tools/list_changed` 动态推送、DELETE 会话清理），配合 OAuth 2.1（PKCE S256）、`secret-key` 与 30 天 HttpOnly HMAC 滑动会话 Cookie。
  - `localmcp stdio` 支持标准输入输出模式，可直接由 Claude Desktop、Cursor、Codex 等本地客户端拉起使用。
- **上游 MCP 自动发现、聚合与断线重连**：自动扫描本机 AI 客户端及配置管理工具（如 Claude、Cursor、VS Code、CC-Switch / CC-Switch Plus、Magpie 等）的 MCP 服务配置，支持 `stdio` / `http` / `sse` 三种传输协议、启动前连通性预检、借助 Everything / Spotlight 索引自动定位非 `PATH` 可执行文件，并在 `/admin` 中一键批量启停与前缀隔离；对未启动的 HTTP/SSE 上游服务自动标记为「待启动（offline）」并在后台定时探活，宿主应用启动后自动重连。

### 3. 不打扰桌面的后台执行与跨平台无障碍 UI 操控
- **智能隐藏桌面执行（Windows）**：新开的 Shell 命令与交互式 Agent 引擎默认运行于专用隐藏 Windows 桌面（`LocalMCPHidden`），避免窗口弹出闪烁或抢占焦点；若检测到目标程序已在默认桌面（`Default`）可见运行，则自动保留在默认桌面执行，不强行隐藏已有前台应用；支持在 `/admin` 设置、系统托盘菜单或通过 `--hide-task-windows` / `--show-task-windows`（`HIDE_TASK_WINDOWS`）自由切换是否隐藏任务过程中的窗口并立即生效。
- **后台无障碍 UI 操控**：`desktop_inspect` 与 `desktop_act` 直接通过系统无障碍树检查与操作桌面或 Android 应用，在不打断当前前台工作的前提下完成 UI 自动化；同时提供 Windows 原生键鼠控制、跨平台截屏、PowerShell 与 AppleScript 支持。

### 4. 原生 Android 支持（免 Root APK + Termux）
- **原生 Android APK**：将零 CGo 的 `android/arm64` Go 核心内嵌为 `liblocalmcp.so`（符合 Android 10+ W^X 规范），配合前台常驻服务（`LocalMcpService`）与内置本地 HTTP Bridge，免 Root 即可在手机上完整运行 MCP 网关与 `/admin` 控制台。
- **Android 无障碍桥接与音频采集**：开启 `LocalMcpAccessibilityService` 后，`desktop_inspect`、`desktop_act`（支持单步与 `steps[]` 批量操作）、`take_screenshot` 与 `open_target` 会自动路由至 Android 无障碍桥接，支持界面控件树检查、点击/输入/滑动、截屏与应用拉起；同时提供 `capture_audio` 支持 Android 麦克风与系统播放音频（Android 10+）直采为 WAV。
- **移动网络 DNS 竞速探测与缓存**：启动时自动探测并缓存可用的系统/网关/公共 DNS 解析器，并自动复用 Linux `arm64` 隧道客户端（`cloudflared` / `frpc`），确保 Android 与 Termux 环境下的公网穿透稳定可用。
- **Termux 命令行支持**：同时提供独立 `localmcp-android-arm64` 二进制与 `install-termux.sh` 一键脚本，方便在 Termux 中以 CLI 方式运行。

### 5. 开箱即用的极速搜索、文件传输与代码诊断
- **极速本地检索**：`search_files` 优先调用 Windows Everything IPC / macOS Spotlight，并辅以并发目录过滤遍历（默认自动跳过构建产物、缓存与 worktree）。
- **原生 MCP 文件传输与校验**：`transfer_file` 支持通过 MCP 原生 blob 直接读取图片/音频/文件、分块读写及 SHA-256 校验和验证，同时可在 `/admin` 生成临时文件分享链接。
- **内置代码诊断**：`code_diagnostics` 一键汇总 `tsc`、ESLint、`ruff` 与 `go vet` 诊断结果。

### 6. 多引擎会话编排与 28 款 Agent 技能网格
- **跨引擎会话与项目索引**：自动发现并索引 Claude Code、Codex（JSONL + SQLite）、OpenCode、Gemini、DSH、ZCode、WorkBuddy、Antigravity、Pi、Accio、Factory、Hermes、OpenClaw 等本地会话与项目，通过 `agent_*` 工具实现多智能体注册、任务派发、结果回收与通知协作。
- **技能发现与一键 Mesh**：通过 `local_skills` 按需发现与启用跨生态本地 `SKILL.md`；执行 `localmcp mesh install` 可将协同技能一键分发至 28 款主流 AI 编程工具。

### 7. 轻量原生托盘、`/admin` 控制台与 9 种内网穿透（含 P2P 直连打洞）
- **原生系统托盘与窗口控制**：Windows 默认启用带专属图标的系统托盘（可通过 `--no-tray` 关闭），支持在托盘菜单或 `/admin` 顶栏一键「隐藏/显示控制台窗口」（持久化 `--hide-window` / `HIDE_WINDOW` 配置），可执行文件内置应用图标与版本资源。
- **极简 Web 控制台 (`/admin`)**：单页集中管理 MCP 接入地址与密钥、公网隧道切换、授权根目录与安全权限开关（只读 / 全控 / 控制 PIN）、文件上传下载与临时分享、上游 MCP 聚合（含「待启动」筛选）、技能开关及审计日志。
- **9 种隧道模式与 P2P 直连打洞**：内置 `auto`、`local`、`p2p_direct`、`tunnl_gg`、`localhost_run`、`cloudflare_quick`、`cloudflare_auth`、`frp_custom`、`tailscale_funnel`；其中 `p2p_direct` 基于纯 Go 加密 UDP（X25519 + PSK + ChaCha20-Poly1305）实现局域网/DDNS/UPnP 零信令直连与内置信令 + STUN 公网 NAT 打洞；支持通过 `expose_port` 将本机服务以 `/p/` 或 `/r/` 临时暴露。
- **系统集成与在线更新**：提供 `service install/uninstall` 开机自启与 `update` 从 GitHub Releases 在线自更新。

---

## 架构演进对比

| 维度 | 传统桌面端方案 | LocalMCP Go |
| :--- | :--- | :--- |
| 运行时与依赖 | Electron + Node.js + 原生插件 | 纯 Go 单二进制，零 CGo，仅 `golang.org/x/{sys,crypto}` |
| SQLite 读取 | 依赖 CGo 或重型纯 Go 驱动 | 内置零依赖纯 Go 只读 SQLite 读取器 |
| 二进制体积 | 数十至上百 MB | 约 9.6–10.9 MB（压缩包 ~3.2–5.1 MB，Android APK ~27.8 MB） |
| 平台覆盖 | 桌面端为主 | Windows / macOS / Linux / Android（APK + Termux） |
| 桌面界面 | Electron 独立窗口 | 轻量原生系统托盘 + 内置浏览器 `/admin` 控制台 |
| 内存控制 | 常规进程常驻 | `GOGC=20` / `GOMEMLIMIT=4 MiB` + 主动内存回收 |
| 执行体验 | 容易弹窗或抢占焦点 | Windows 智能隐藏桌面执行 + 桌面/Android 无障碍树后台操控 |

---

## 内置 MCP 工具一览

内置 **32 个** MCP 工具，会依据当前操作系统（Windows / macOS / Linux / Android）与权限开关自动裁剪，并可无缝叠加已启用的上游聚合 MCP 工具：

| 分类 | 工具列表 |
| :--- | :--- |
| **文件与检索** | `list_directory`、`read_file`、`write_file`、`edit_file`、`apply_patch`、`transfer_file`、`search_files`、`local_skills` |
| **系统与命令** | `computer_status`、`localmcp_info`、`code_diagnostics`、`run_shell`、`run_command`、`run_powershell` *(Win)*、`run_applescript` *(macOS)*、`take_screenshot` *(桌面/Android)*、`capture_audio` *(Android)*、`open_target` *(桌面/Android)*、`expose_port` |
| **桌面 / 移动自动化** | `desktop_inspect` *(桌面/Android)*、`desktop_act` *(桌面/Android)*、`get_cursor_position` *(Win)*、`move_mouse` *(Win)*、`mouse_click` *(Win)*、`press_keys` *(Win)*、`type_text` *(Win)* |
| **多智能体编排** | `agent_list`、`agent_project`、`agent_register`、`agent_dispatch`、`agent_result`、`agent_notify` |

---

## 快速安装

### macOS & Linux 一键安装（推荐）

自动识别系统与架构（`arm64` / `amd64`）、下载对应安装包、赋予可执行权限、解除 macOS Gatekeeper 隔离属性，并注册应用入口与 `localmcp` 命令：

```bash
curl -fsSL https://raw.githubusercontent.com/x500x/local-mcp-go/main/scripts/install.sh | bash
```

### Android Termux 一键安装

```bash
curl -fsSL https://raw.githubusercontent.com/x500x/local-mcp-go/main/scripts/install-termux.sh | bash
```

### 各平台直接安装包

从 [GitHub Releases](https://github.com/x500x/local-mcp-go/releases) 下载对应平台产物：

- **Windows**：下载 `localmcp-windows-amd64.exe`（或 `arm64`），双击直接运行，默认启动系统托盘并打开 `/admin` 控制台。
- **macOS**：下载 `localmcp-darwin-arm64.dmg`（Apple Silicon）或 `localmcp-darwin-amd64.dmg`（Intel），将 `LocalMCP.app` 拖入「应用程序」即可双击静默启动并打开 `/admin` 控制台（另提供 `.zip`）。
- **Linux**：下载跨发行版单文件 `localmcp-linux-amd64.AppImage`（或 `arm64`）赋予可执行权限即可运行；Debian / Ubuntu 也可直接安装 `localmcp_*.deb`（`sudo dpkg -i localmcp_*.deb`）。
- **Android**：下载 `localmcp-android-arm64.apk`（Android 8.0+ / `arm64-v8a`，免 Root），安装后打开应用启动前台服务，按需授予文件访问权限与「LocalMCP 无障碍服务」即可在手机上启用 MCP 网关、`/admin` 控制台与 UI 自动化。

---

## 使用方式

### 1. 启动 HTTP 服务或系统托盘

```powershell
# Windows 默认启动系统托盘并自动打开浏览器管理控制台 (/admin)
localmcp start --full-control --root E:\work

# 启动时隐藏 Windows 控制台窗口（可在托盘菜单或 /admin 顶栏随时切换显示）
localmcp start --hide-window --full-control --root E:\work

# 纯命令行模式（不启用系统托盘），仅监听本地 127.0.0.1:8787
localmcp start --no-tray --local-only --full-control --root E:\work

# 只读安全模式启动（禁用写入、Shell 与桌面操控工具）
localmcp start --read-only --root E:\work

# 指定公网隧道模式（支持 auto / p2p_direct / tunnl_gg / localhost_run / cloudflare_quick / cloudflare_auth / frp_custom / tailscale_funnel）
localmcp start --tunnel cloudflare_quick --full-control --root E:\work
```

在 **Android Termux** 中启动：

```bash
localmcp start --full-control --root "${HOME}"
# 如需访问共享存储，先执行 termux-setup-storage
localmcp start --full-control --root /sdcard
```

### 2. 以本地 `stdio` 模式接入 AI 客户端

无需启动 HTTP 服务，直接在 Claude Desktop、Cursor、Codex 等客户端的 MCP 配置中拉起：

```json
{
  "mcpServers": {
    "localmcp": {
      "command": "localmcp",
      "args": ["stdio", "--full-control", "--root", "E:\\work"]
    }
  }
}
```

### 3. P2P 直连打洞（UDP Hole Punching）

无需第三方中转，通过端到端加密 UDP（X25519 + `SECRET_KEY` + ChaCha20-Poly1305）直接连接远程 Host：

```powershell
# 1) Host 端：局域网 / 公网直连 / UPnP 模式（零信令）
localmcp start --tunnel p2p_direct --p2p-port 18787 --p2p-upnp --full-control --root E:\work

# 2) 可选：在公网 VPS 启动内置轻量信令 + RFC 5389 UDP STUN 服务
localmcp signal --listen :8790 --udp-port 3478

# 3) Host 端：配合自建信令进行公网 NAT 打洞
localmcp start --tunnel p2p_direct --p2p-port 18787 --p2p-signal http://<VPS>:8790

# 4) Client 端：直连或打洞并在本地暴露 HTTP/MCP 桥接
localmcp p2p connect --target 192.168.1.20:18787 --secret-key <KEY>
localmcp p2p connect --target <DEVICE_ID> --signal http://<VPS>:8790 --secret-key <KEY>

# 5) Client 端：直接以 stdio MCP 模式接入 AI 客户端（支持 /admin 复制的 localmcp-p2p:// URI）
localmcp p2p connect --target "localmcp-p2p://..." --secret-key <KEY> --stdio

# 诊断本机 NAT 类型、端口步长、STUN 外网地址与 UPnP 状态
localmcp p2p probe --upnp
```

### 4. 常用管理命令

```bash
localmcp status               # 查看运行状态
localmcp url                  # 输出当前 MCP 接入地址
localmcp stop                 # 停止后台运行实例
localmcp update               # 检查并应用 GitHub Releases 在线自更新
localmcp mesh install         # 向 28 款 AI 编程工具安装 localmcp-mesh 技能
localmcp mesh uninstall       # 卸载已安装的 mesh 技能
localmcp service install      # 注册系统登录开机自启服务
localmcp service uninstall    # 移除开机自启服务
```

---

## 从源码构建与测试

要求 **Go 1.26+**，由于零 CGo，可在任意平台直接交叉编译全部 7 个目标平台（含 `android/arm64`）：

```powershell
# 编译单二进制（国内网络建议配置 GOPROXY）
$env:GOPROXY = "https://goproxy.cn,direct"
go build -o localmcp.exe ./cmd/localmcp

# 运行单元测试
go test -v ./...
```

### 跨平台一键打包

```powershell
# Windows PowerShell（构建全部 7 个平台二进制及压缩包）
.\scripts\build-all.ps1

# 构建 Android 原生 APK（需 JDK 17、Android SDK 36 与 Gradle 8.14.5）
.\scripts\build-android-apk.ps1
```

```bash
# macOS / Linux
./scripts/build-all.sh
```

推送 `v*` 标签后，`.github/workflows/release.yml` 会自动构建并发布全平台产物与 SHA-256 校验文件（`checksums.txt`）：
- **Windows**：`localmcp-windows-{amd64,arm64}.exe`
- **macOS**：`localmcp-darwin-{arm64,amd64}.dmg` 与 `.zip`（默认 ad-hoc 签名，配置 `MAC_CERTIFICATE_P12` 等 Secret 后自动启用 Developer ID 签名与 Apple 公证）
- **Linux**：`localmcp-linux-{amd64,arm64}.AppImage`、`localmcp_*.deb` 与 `.tar.gz`
- **Android**：`localmcp-android-arm64.apk` 与 `localmcp-android-arm64`

---

## 免责声明与合规使用

1. **仅限合法授权场景**：本项目仅用于个人设备管理、软件开发调试、运维自动化及经明确授权的远程协助与技术研究。严禁在未获得目标设备所有者及所属网络管理员明确书面授权的情况下，对任何计算机、移动设备或网络环境进行安装、连接、穿透或操控。
2. **严禁用于灰黑产及违法用途**：严禁将本项目的远程控制、P2P 直连打洞、内网穿透、命令执行、文件传输、无障碍 UI 自动化、截屏或音频采集等任何能力用于未经授权的远控植入、隐私窃取、数据抓取、恶意群控、灰黑产业务或其他违反适用法律法规、监管要求及公序良俗的用途。
3. **安全配置与使用者责任**：使用者应遵循最小权限原则妥善配置授权根目录与权限开关（如只读模式、`CONTROL_PIN`、`SECRET_KEY` 等），并自行负责凭据安全及使用行为的合法合规性。因违规使用、越权操作、配置不当或二次修改/分发所引发的一切法律纠纷、安全事故与损失，均由使用者自行承担全部责任。
4. **免责条款**：本项目遵循 Apache License 2.0 协议按「现状（AS IS）」免费开源提供，作者及贡献者不对本项目的适用性、无缺陷性作任何明示或暗示担保，亦不对任何第三方基于本项目源码进行的修改、编译、打包、分发或滥用行为承担任何法律责任。下载、编译、部署或使用本项目即视为已充分阅读并同意上述条款；如不同意，请立即停止使用并删除相关文件。

---

## License

本项目基于 [ssesweb/local-mcp](https://github.com/ssesweb/local-mcp)（Copyright 2026 Tong Li / QuietPhoenix `@ssesweb`）以 Go 语言重写与二次开发，继续遵循 **Apache License, Version 2.0** 开源发布，完整保留上游 [LICENSE](./LICENSE) 与 [NOTICE](./NOTICE) 文件。

依据 Apache License 2.0 第 4(b) 条，本派生版本的主要变更包括：
- 使用纯 Go（零 CGo、仅 `golang.org/x/sys` 与 `golang.org/x/crypto` 两个官方扩展依赖）重写后端服务、CLI、MCP 工具集与多引擎会话索引，并以自研零依赖只读 SQLite 读取器替代外部 SQLite 驱动；
- 以轻量原生系统托盘（支持 Windows 默认托盘与控制台窗口显隐切换）和极简 Web 管理控制台（`/admin`，支持 7 种语言）替代原 Electron 桌面端，移除原内置远程工作台与 WebRTC 栈，改为纯 Go 零 CGo 加密 UDP P2P 直连打洞（`p2p_direct`）及内置轻量信令/STUN 服务（`localmcp signal`）；
- 新增本地 `stdio` 模式、上游本地/远程 MCP 自动发现与聚合网关（含离线 HTTP/SSE 自动探活重连）、按需技能启用与临时文件分享链接；
- 新增 Windows 智能隐藏桌面执行（默认桌面已有可见窗口时保留在默认桌面，新开进程放隐藏桌面）、无焦点干扰的桌面/Android 无障碍操控与 Android 音频采集（`capture_audio`）、原生 Android APK（前台服务 + 无障碍桥接 + 智能 DNS 探测）与 Termux 支持、深度低内存运行配置，以及 7 平台单二进制 / `.dmg` / `.AppImage` / `.deb` / `.apk` 打包支持。

---

## 友情链接

- [LINUX DO](https://linux.do/) — Where possible begins. 真诚、友善、团结、专业，共建你我引以为荣之社区。
