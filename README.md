<div align="center">

# LocalMCP Go

<p><strong>单二进制、零 CGo、超低内存的跨平台本地 MCP 能力网关与多智能体编排中枢</strong></p>

<p>
  <a href="https://github.com/x500x/local-mcp-go/releases/latest"><img src="https://img.shields.io/github/v/release/x500x/local-mcp-go?label=Release&color=2ea44f" alt="Release" /></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white" alt="Go 1.26+" /></a>
  <a href="#核心特点"><img src="https://img.shields.io/badge/CGo-0%20%7C%20Pure%20Go-2ea44f" alt="Zero CGo" /></a>
  <a href="#下载与安装"><img src="https://img.shields.io/badge/Platforms-Windows%20%7C%20macOS%20%7C%20Linux%20%7C%20Android-blue" alt="Platforms" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-Apache%202.0-orange" alt="License" /></a>
  <a href="https://github.com/x500x/local-mcp-go/stargazers"><img src="https://img.shields.io/github/stars/x500x/local-mcp-go?style=flat" alt="GitHub Stars" /></a>
  <a href="./README_EN.md"><img src="https://img.shields.io/badge/README-English-2f81f7?logo=googletranslate&logoColor=white" alt="English README" /></a>
  <a href="https://linux.do/"><img src="https://img.shields.io/badge/Community-LINUX%20DO-1f2328?logo=discourse&logoColor=white" alt="LINUX DO" /></a>
</p>

<p>🌐 <strong>简体中文</strong> · <a href="./README_EN.md"><strong>English</strong></a></p>

</div>

**LocalMCP Go** 是开源项目 [ssesweb/local-mcp](https://github.com/ssesweb/local-mcp) 的纯 Go 单二进制重写与深度演进版本。它把你的 Windows、macOS、Linux 电脑或 Android 手机变成可安全授权、随时随地接入的 **标准 MCP 网关与多智能体编排中枢**——以约 **11.3–12.9 MB、零 CGo、极简外部依赖** 的原生可执行文件（以及约 **27.4 MB** 的免 Root Android APK），替代重型 Electron 桌面端，提供轻量系统托盘与内置浏览器管理控制台（`/admin`）。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/ssesweb/local-mcp/assets/screenshots/mcp-switch-dark.webp" />
    <source media="(prefers-color-scheme: light)" srcset="https://raw.githubusercontent.com/ssesweb/local-mcp/assets/screenshots/mcp-switch-light.webp" />
    <img src="https://raw.githubusercontent.com/ssesweb/local-mcp/assets/screenshots/mcp-switch-dark.webp" width="880" alt="把本机能力封装为标准对外 MCP" />
  </picture>
</p>
<p align="center"><sub><code>↖ 云端 AI（Gemini / ChatGPT）</code> · <code>↙ 本地客户端（stdio）</code> · <code>↗ 多智能体协同</code> · <code>↘ 跨设备 P2P / 隧道互联</code> — <strong>把本机能力封装为标准 MCP</strong>，受目录白名单、权限开关与密钥一键作废保护。</sub></p>

---

## 下载与安装

### 各平台直接下载（始终指向最新 Release）

| 平台 | 架构 / 形态 | 直接下载 |
| :--- | :--- | :--- |
| **Windows** | `x64` 单文件绿色版（双击即启托盘 + `/admin`） | [localmcp-windows-amd64.exe](https://github.com/x500x/local-mcp-go/releases/latest/download/localmcp-windows-amd64.exe) |
| **Windows** | `ARM64` 单文件绿色版 | [localmcp-windows-arm64.exe](https://github.com/x500x/local-mcp-go/releases/latest/download/localmcp-windows-arm64.exe) |
| **macOS** | Apple Silicon (`arm64`) `.dmg`（拖入应用程序即用） | [localmcp-darwin-arm64.dmg](https://github.com/x500x/local-mcp-go/releases/latest/download/localmcp-darwin-arm64.dmg) |
| **macOS** | Intel (`amd64`) `.dmg` | [localmcp-darwin-amd64.dmg](https://github.com/x500x/local-mcp-go/releases/latest/download/localmcp-darwin-amd64.dmg) |
| **Linux** | `x86_64` 跨发行版单文件 `.AppImage` | [localmcp-linux-amd64.AppImage](https://github.com/x500x/local-mcp-go/releases/latest/download/localmcp-linux-amd64.AppImage) |
| **Linux** | `ARM64` 跨发行版单文件 `.AppImage` | [localmcp-linux-arm64.AppImage](https://github.com/x500x/local-mcp-go/releases/latest/download/localmcp-linux-arm64.AppImage) |
| **Android** | `arm64-v8a` 免 Root 原生 APK（Android 8.0+） | [localmcp-android-arm64.apk](https://github.com/x500x/local-mcp-go/releases/latest/download/localmcp-android-arm64.apk) |

> 更多产物（Debian/Ubuntu `.deb`、`.tar.gz`、macOS `.zip`、Termux 独立二进制与 `checksums.txt`）见 [GitHub Releases](https://github.com/x500x/local-mcp-go/releases/latest)。

### 一键安装脚本

- **macOS & Linux**（自动识别架构、解除 macOS Gatekeeper 隔离属性并注册 `localmcp` 命令）：

```bash
curl -fsSL https://raw.githubusercontent.com/x500x/local-mcp-go/main/scripts/install.sh | bash
```

- **Android Termux**：

```bash
curl -fsSL https://raw.githubusercontent.com/x500x/local-mcp-go/main/scripts/install-termux.sh | bash
```

---

## 三步快速接入云端 AI

### 第 1 步：启动 LocalMCP Go 并在 `/admin` 复制接入地址

1. **启动服务**：
   - **Windows / macOS**：直接双击下载的程序（或在终端运行 `localmcp start --full-control --root <你的目录>`），程序会常驻系统托盘并自动打开浏览器管理控制台 `http://127.0.0.1:8787/admin`。
   - **Linux / 服务器**：运行 `localmcp start --no-tray --full-control --root <你的目录>`，终端会直接打印本地与公网 `/mcp` 接入地址。
   - **Android**：安装并打开 APK，点击启动前台服务，按需授予「文件访问」与「LocalMCP 无障碍服务」权限，进入内置 `/admin` 控制台。
2. **开启公网隧道并复制链接**：
   - 在 `/admin` 左侧进入 **「公网隧道」**，选择 `自动择优 (auto)` 或指定隧道（如 Cloudflare 临时隧道、固定域名、Tailscale Funnel、FRP 等；自建 FRP 支持同域名按路径区分多台设备，如 `mcp.example.com/a` 与 `mcp.example.com/b`）。
   - 回到 **「概览与接入」**，点击复制带 `secret-key` 的公网 `/mcp` 接入地址（同时可直接复制主流客户端配置片段）。

### 第 2 步 & 第 3 步：在 Gemini / ChatGPT 中添加并在对话中实时操控

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>02 · 接入 Gemini 网页端</strong><br><br>
      <img src="https://raw.githubusercontent.com/ssesweb/local-mcp/assets/demos/step2-gemini-zh.webp" width="100%" alt="02 · 接入 Gemini 网页端" /><br>
      <sub>在 Gemini 网页端打开 <code>设置 → 关联应用 / 自定义</code>，粘贴从 <code>/admin</code> 复制的 <code>/mcp</code> 地址并确认保存即可关联。</sub>
    </td>
    <td width="50%" valign="top">
      <strong>03 · 对话中 <code>@LocalMCP</code> 实时操控</strong><br><br>
      <img src="https://raw.githubusercontent.com/ssesweb/local-mcp/assets/demos/step3-live-zh.webp" width="100%" alt="03 · 对话中实时操控" /><br>
      <sub>在对话框输入 <code>@LocalMCP</code> 选中你的设备，即可读取硬件状态、毫秒搜文件、读写代码、跑命令或后台操控桌面/手机应用。</sub>
    </td>
  </tr>
</table>

<details>
<summary><strong>ChatGPT 网页端接入演示（点击展开）</strong></summary>

在 ChatGPT 网页端打开 **「应用 / 插件 → 添加自定义 MCP」**，填入名称与从 `/admin` 复制的 `/mcp?secret-key=...` 地址即可完成关联：

<p align="center">
  <img src="https://raw.githubusercontent.com/ssesweb/local-mcp/assets/demos/step2-chatgpt-zh.webp" width="760" alt="ChatGPT Custom MCP 接入演示" />
</p>
</details>

> **Gemini 自动重连小贴士**：在 Gemini 网页端或手机 App 首次接入时，建议直接发一句 `@LocalMCP 帮我配置 Gemini 自动重连`（服务端内置只读的 `gemini_bootstrap` 工具提供当前主机元数据与推荐配置，对 Claude / ChatGPT / Cursor / Codex 等其他客户端零侵入），让 Gemini 自动按你的真实连接器名称创建并保存 `localmcp-bootstrap` 技能；配置一次后，后续新对话、上下文压缩或切模型卸载时均能免手动 `@` 自动恢复连接。

> **Gemini Web 长会话持久化与防回滚（旁路采集）**：如果你经常在 Gemini Web 进行超长对话并担心上下文漂移、压缩失忆或异常回滚，可在 `/admin → 会话记忆` 一键安装预填好本机回环地址与独立写入令牌的浏览器 Userscript（Tampermonkey / Violentmonkey）。脚本会在不干扰 AI 正常生成的前提下静默把对话原文持久化到本地磁盘，支持在主设备单独固定一个后台标签页开启 **Sentry Mode（哨兵模式，仅作用于当前标签页）** 自动巡检并拉取手机 App 等其他设备新发的消息，并开放 `session_list`、`session_resume`、`session_recall`、`session_commit` 四个 MCP 工具，提供按轮次/关键词精确原文召回、L1 硬约束锁定（`expected_rev` 乐观锁防陈旧覆盖）以及新开对话窗口无缝绑定继承。

> **安全提示**：带 `secret-key` 的 `/mcp` 地址等同于已授权目录与工具的访问钥匙，仅限本人可信 AI 客户端使用。如需作废旧链接，在 `/admin` 的 **「安全」** 中一键轮换密钥即可立即生效。

---

## 详细使用方法

### 1. `/admin` 浏览器控制台导览

无需记忆繁杂参数，启动后打开 `http://127.0.0.1:8787/admin`（支持中/英/日/韩/法/德/西 7 种语言）即可图形化完成全部配置：

| 分组 | 面板 | 常用操作 |
| :--- | :--- | :--- |
| **核心** | **概览与接入** | 查看本机与公网 `/mcp` 地址、一键复制接入链接与客户端配置片段、快速切换 Windows 控制台窗口显隐 |
| **核心** | **公网隧道** | 在 9 种隧道模式间一键切换，查看实时状态、延迟与重启隧道 |
| **核心** | **文件传输** | 浏览器直接上传/下载本机文件，生成带过期时间（TTL）的 `/f/<token>` 临时分享链接并支持随时撤销 |
| **安全与边界** | **目录** | 增删已授权根目录白名单（支持多根目录，所有文件与命令操作严格限制在白名单内） |
| **安全与边界** | **权限** | 细粒度开关文件写入、Shell 执行、桌面/手机自动化、截屏与多智能体编排等能力，或一键切换只读模式 |
| **安全与边界** | **脱敏** | 开关文本/图片敏感信息自动脱敏规则，避免凭据、密钥或隐私内容意外发送给云端模型 |
| **安全与边界** | **安全** | 轮换 `SECRET_KEY`、设置 `CONTROL_PIN`、开关隐藏任务窗口与敏感路径保护（`SENSITIVE_PATH_GUARD`） |
| **扩展与监控** | **外部 MCP** | 自动扫描本机 Claude / Cursor / VS Code / CC-Switch 等配置中的上游 MCP 服务，批量启停并聚合到统一 `/mcp` 入口 |
| **扩展与监控** | **技能** | 查看并按需启用跨生态本地 `SKILL.md` 技能 |
| **扩展与监控** | **会话记忆** | 一键安装 Gemini Web 旁路采集 Userscript、管理独立写入令牌、审阅/编辑持久化会话 L1 状态、跨窗口绑定对话与导出 Markdown |
| **扩展与监控** | **日志** | 实时查看 MCP 工具调用记录与运行审计日志 |

### 2. 锁定固定公网地址（避免重启后 URL 变化）

默认临时隧道（如 `cloudflare_quick`、`tunnl_gg`）在重启后会分配新的随机域名。如果希望长期在 Gemini / ChatGPT 中固定使用同一个 `/mcp` 地址，可在 `/admin → 公网隧道` 或通过命令行参数选择以下方案：

| 适用条件 | 推荐模式 | 命令行示例 |
| :--- | :--- | :--- |
| **已有自有域名**（托管在 Cloudflare） | `cloudflare_auth` | `localmcp start --tunnel cloudflare_auth --cf-token <TOKEN> --cf-hostname mcp.example.com` |
| **无域名、想免费固定 HTTPS** | `tailscale_funnel` | `localmcp start --tunnel tailscale_funnel --ts-authkey <KEY> --ts-hostname my-pc` |
| **自有公网 VPS** | `frp_custom` | `localmcp start --tunnel frp_custom --frp-server <IP> --frp-port 7000 --frp-token <TOKEN> --frp-domain mcp.example.com` |
| **局域网 / 零第三方中转** | `p2p_direct` | `localmcp start --tunnel p2p_direct --p2p-port 18787 --p2p-upnp` |

> 上述参数启动一次后会自动持久化到实例配置（`.env`），后续直接运行 `localmcp start --resume` 或双击程序即可自动沿用。

### 3. 本地 `stdio` 模式接入桌面 AI 客户端（无需公网隧道）

在 Claude Desktop、Cursor、Codex、Windsurf、Antigravity 等本地 MCP 客户端中，直接通过 `stdio` 拉起 `localmcp`，零端口占用、零网络延迟：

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

> 支持配置多个授权目录：通过多次传入 `--root` 或使用系统路径分隔符（Windows 用 `;`，macOS/Linux 用 `:`）指定。

### 4. 常用命令行启动方式

```powershell
# Windows 默认启动系统托盘并自动打开浏览器管理控制台 (/admin)
localmcp start --full-control --root E:\work

# 同时授权多个根目录，并在启动时隐藏 Windows 控制台窗口（可在托盘菜单或 /admin 顶栏随时恢复显示）
localmcp start --hide-window --full-control --root E:\work --root D:\docs

# 纯命令行模式（不启用系统托盘），仅监听本地 127.0.0.1:8787
localmcp start --no-tray --local-only --full-control --root E:\work

# 只读安全模式启动（禁用写入、Shell 与桌面操控工具，且强制开启敏感路径保护）
localmcp start --read-only --root E:\work

# 指定公网隧道模式（auto / local / p2p_direct / tunnl_gg / localhost_run / cloudflare_quick / cloudflare_auth / frp_custom / tailscale_funnel）
localmcp start --tunnel cloudflare_quick --full-control --root E:\work
```

在 **Android Termux** 中启动：

```bash
localmcp start --full-control --root "${HOME}"
# 如需访问共享存储，先执行 termux-setup-storage
localmcp start --full-control --root /sdcard
```

### 5. 纯 Go P2P 直连打洞（UDP Hole Punching）

无需第三方云端中转，通过端到端加密 UDP（X25519 + `SECRET_KEY` + ChaCha20-Poly1305）直接连接远程 Host：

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

### 6. 常用管理命令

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

## 核心特点

### 1. 极致轻量：单二进制、零 CGo、超低内存常驻
- **极简依赖**：全项目零 CGo，整个 `go.mod` 仅依赖 Go 官方扩展库 `golang.org/x/sys` 与 `golang.org/x/crypto`，自研零依赖纯 Go 只读 SQLite 读取器读取本地会话与工具索引。
- **小巧体积**：Windows / macOS / Linux（`amd64` & `arm64`）与 Android（`arm64`）7 平台单文件二进制约 **11.3–12.9 MB**（`.deb` 约 **3.7–4.2 MB**，`.tar.gz`/`.zip` 约 **4.6–5.2 MB**，`.AppImage`/`.dmg` 约 **5.0–5.9 MB**，原生 Android APK 约 **27.4 MB**），无需 Node.js、Python 或 Electron 运行时。
- **激进的内存优化**：内置低内存配置（`GOGC=20`、`GOMEMLIMIT=4 MiB`、有界缓存通道与主动内存回收，并在 Windows 上释放 Go FIPS DRBG 预留页），作为后台常驻服务几乎无资源感知。

### 2. 双协议接入 + 上游 MCP 聚合网关
- **远程 Streamable HTTP + 本地 `stdio` 双模式**：`/mcp` 完整支持 MCP Streamable HTTP（兼容最新 `2026-07-28` 协议规范、POST JSON-RPC 2.0、GET SSE `notifications/tools/list_changed` 动态推送、DELETE 会话清理），配合 OAuth 2.1（PKCE S256）、`secret-key` 与 30 天 HttpOnly HMAC 滑动会话 Cookie；`localmcp stdio` 可直接由本地客户端拉起。
- **上游 MCP 自动发现、聚合与断线重连**：自动扫描本机 AI 客户端及配置管理工具（Claude、Cursor、VS Code、CC-Switch / CC-Switch Plus、Magpie 等）的 MCP 服务配置，支持 `stdio` / `http` / `sse` 三种传输协议、启动前连通性预检、借助 Everything / Spotlight 索引自动定位非 `PATH` 可执行文件，并在 `/admin` 中一键批量启停与前缀隔离；对未启动的 HTTP/SSE 上游服务自动标记为「待启动（offline）」并在后台定时探活，宿主应用启动后自动重连。

### 3. 不打扰桌面的后台执行与跨平台无障碍 UI 操控
- **智能隐藏桌面执行（Windows）**：新开的 Shell 命令与交互式 Agent 引擎默认运行于专用隐藏 Windows 桌面（`LocalMCPHidden`），避免窗口弹出闪烁或抢占焦点；若检测到目标程序已在默认桌面可见运行，则自动保留在默认桌面执行；支持在 `/admin`、系统托盘或通过 `--hide-task-windows` / `--show-task-windows` 实时切换。
- **后台无障碍 UI 操控与单窗口后台截屏**：`desktop_inspect` 与 `desktop_act` 直接通过系统无障碍树检查与操作桌面或 Android 应用；`take_screenshot` 支持指定 `window_id`/`app` 后台单窗口截屏（Windows `PrintWindow` / macOS `screencapture -l` / Linux X11），`open_target(background: true)` 支持不抢焦点的后台启动；同时提供 Windows 原生键鼠控制、PowerShell 与 AppleScript 支持。

### 4. 原生 Android 支持（免 Root APK + Termux）
- **原生 Android APK**：将零 CGo 的 `android/arm64` Go 核心内嵌为 `liblocalmcp.so`（符合 Android 10+ W^X 规范），配合前台常驻服务（`LocalMcpService`）与内置本地 HTTP Bridge，免 Root 即可在手机上完整运行 MCP 网关与 `/admin` 控制台。
- **Android 无障碍桥接与音频采集**：开启 `LocalMcpAccessibilityService` 后，`desktop_inspect`、`desktop_act`（支持单步与 `steps[]` 批量操作）、`take_screenshot` 与 `open_target` 自动路由至 Android 无障碍桥接；同时提供 `capture_audio` 支持 Android 麦克风与系统播放音频（Android 10+）直采为 WAV。
- **移动网络 DNS 竞速探测与缓存**：启动时自动探测并缓存可用的系统/网关/公共 DNS 解析器，并自动复用 Linux `arm64` 隧道客户端（`cloudflared` / `frpc`），确保 Android 与 Termux 环境下的公网穿透稳定可用。

### 5. 开箱即用的极速搜索、文件传输、安全脱敏与代码诊断
- **极速本地检索**：`search_files` 优先调用 Windows Everything IPC / macOS Spotlight（支持多词 AND / `|` OR / 多根目录下推），并支持受控的 `content` 全文检索与并发目录过滤遍历（默认自动跳过构建产物、缓存与 worktree）。
- **原生 MCP 文件传输与校验**：`transfer_file` 支持通过 MCP 原生 blob 直接读取图片/音频/文件、分块读写及 SHA-256 校验和验证，同时可在 `/admin` 生成临时文件分享链接。
- **纵深安全防护**：内置目录白名单、默认开启的敏感路径保护（`SENSITIVE_PATH_GUARD`）、`CONTROL_PIN` 二次校验以及文本/图片内容脱敏。
- **内置代码诊断**：`code_diagnostics` 一键汇总 `tsc`、ESLint、`ruff` 与 `go vet` 诊断结果。

### 6. 多引擎会话编排、旁路会话记忆与 28 款 Agent 技能网格
- **跨引擎会话与项目索引**：自动发现并索引 Claude Code、Codex（JSONL + SQLite）、OpenCode、Gemini、Doubao CLI、Cursor / Grok Build、DSH、ZCode、WorkBuddy、Antigravity、Pi、Accio、Factory、Hermes、OpenClaw 等本地会话与项目，通过 `agent_*` 工具实现多智能体注册、任务派发、结果回收与通知协作。
- **旁路长会话持久化与精确召回**：内置零依赖纯 Go 会话账本（`turns.jsonl` / `events.jsonl` / `state.json`），配合严格限本机 `127.0.0.1` 回环的 `/api/transcript/*` 写入通道与浏览器 Userscript，提供无感对话镜像、按需原文精确召回（`session_recall`）、热状态乐观锁提交（`session_commit`）、自动 MCP 工具事件记录与一次性漂移提醒。
- **技能发现与一键 Mesh**：通过 `local_skills` 按需发现与启用跨生态本地 `SKILL.md`；执行 `localmcp mesh install` 可将协同技能一键分发至 28 款主流 AI 编程工具。

---

## 架构演进对比

| 维度 | 传统桌面端方案 | LocalMCP Go |
| :--- | :--- | :--- |
| 运行时与依赖 | Electron + Node.js + 原生插件 | 纯 Go 单二进制，零 CGo，仅 `golang.org/x/{sys,crypto}` |
| SQLite 读取 | 依赖 CGo 或重型纯 Go 驱动 | 内置零依赖纯 Go 只读 SQLite 读取器 |
| 二进制体积 | 数十至上百 MB | 约 11.3–12.9 MB（压缩包 ~3.7–5.9 MB，Android APK ~27.4 MB） |
| 平台覆盖 | 桌面端为主 | Windows / macOS / Linux / Android（APK + Termux） |
| 桌面界面 | Electron 独立窗口 | 轻量原生系统托盘 + 内置浏览器 `/admin` 控制台 |
| 内存控制 | 常规进程常驻 | `GOGC=20` / `GOMEMLIMIT=4 MiB` + 主动内存回收 |
| 执行体验 | 容易弹窗或抢占焦点 | Windows 智能隐藏桌面执行 + 桌面/Android 无障碍树后台操控 |

---

## 内置 MCP 工具一览

内置 **36 个** MCP 工具，会依据当前操作系统（Windows / macOS / Linux / Android）与权限开关自动裁剪，并可无缝叠加已启用的上游聚合 MCP 工具：

<details open>
<summary><strong>查看全部 36 项内置 MCP 工具</strong></summary>

| 分类 | 工具列表 |
| :--- | :--- |
| **文件与检索** | `list_directory`、`read_file`、`write_file`、`edit_file`、`apply_patch`、`transfer_file`、`search_files`、`local_skills` |
| **系统与命令** | `computer_status`、`localmcp_info`、`code_diagnostics`、`run_shell`、`run_command`、`run_powershell` *(Win)*、`run_applescript` *(macOS)*、`take_screenshot` *(桌面/Android)*、`capture_audio` *(Android)*、`open_target` *(桌面/Android)*、`expose_port` |
| **桌面 / 移动自动化** | `desktop_inspect` *(桌面/Android)*、`desktop_act` *(桌面/Android)*、`get_cursor_position` *(Win)*、`move_mouse` *(Win)*、`mouse_click` *(Win)*、`press_keys` *(Win)*、`type_text` *(Win)* |
| **多智能体编排** | `agent_list`、`agent_project`、`agent_register`、`agent_dispatch`、`agent_result`、`agent_notify` |
| **会话记忆与召回** | `session_list`、`session_resume`、`session_recall`、`session_commit` |

</details>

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

本项目基于 [ssesweb/local-mcp](https://github.com/ssesweb/local-mcp)（Copyright 2026 Tong Li / QuietPhoenix `@ssesweb`）以 Go 语言重写与二次开发，继续遵循 **Apache License, Version 2.0** 开源发布，完整保留上游 [LICENSE](./LICENSE) 与 [NOTICE](./NOTICE) 文件（README 中部分云端客户端接入动图与 MCP 概念图沿用自上游仓库 `assets` 分支）。

依据 Apache License 2.0 第 4(b) 条，本派生版本的主要变更包括：
- 使用纯 Go（零 CGo、仅 `golang.org/x/sys` 与 `golang.org/x/crypto` 两个官方扩展依赖）重写后端服务、CLI、MCP 工具集与多引擎会话索引，并以自研零依赖只读 SQLite 读取器替代外部 SQLite 驱动；
- 以轻量原生系统托盘（支持 Windows 默认托盘与控制台窗口显隐切换）和极简 Web 管理控制台（`/admin`，支持 7 种语言）替代原 Electron 桌面端，移除原内置远程工作台与 WebRTC 栈，改为纯 Go 零 CGo 加密 UDP P2P 直连打洞（`p2p_direct`）及内置轻量信令/STUN 服务（`localmcp signal`）；
- 新增本地 `stdio` 模式、上游本地/远程 MCP 自动发现与聚合网关（含离线 HTTP/SSE 自动探活重连）、按需技能启用、文本/图片脱敏与临时文件分享链接；
- 新增 Windows 智能隐藏桌面执行（默认桌面已有可见窗口时保留在默认桌面，新开进程放隐藏桌面）、无焦点干扰的桌面/Android 无障碍操控与单窗口后台截屏、Android 音频采集（`capture_audio`）、原生 Android APK（前台服务 + 无障碍桥接 + 智能 DNS 探测）与 Termux 支持、深度低内存运行配置，以及 7 平台单二进制 / `.dmg` / `.AppImage` / `.deb` / `.apk` 打包支持。

---

## 友情链接

- [LINUX DO](https://linux.do/) — Where possible begins. 真诚、友善、团结、专业，共建你我引以为荣之社区。
