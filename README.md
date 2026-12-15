# LocalMCP Go

`LocalMCP Go` 是开源项目 [ssesweb/local-mcp](https://github.com/ssesweb/local-mcp)（v0.2.10）的纯 Go 单二进制重写版本，完整保留核心 MCP 协议、工具体系与多引擎编排能力，并以**轻量原生系统托盘 + 浏览器管理控制台 (`/admin`)** 替代重型 Electron 桌面端。

## 核心特性

- **零依赖单二进制（Pure Go / 无 CGo）**：纯 Go SQLite（`modernc.org/sqlite`）与 Win32 托盘/键鼠控制，无 WebRTC/前端重型依赖。
- **完整 MCP Streamable HTTP & 本地 stdio 协议**：支持 `/mcp`（POST JSON-RPC 2.0 单请求/批处理、GET SSE `notifications/tools/list_changed`、DELETE）、标准本地 `stdio` 模式（`localmcp stdio`）、OAuth 2.1（`/oauth/register`、`/oauth/authorize`、`/oauth/token` + PKCE S256）、`secret-key` 与 30 天 HttpOnly HMAC 滑动会话 Cookie。
- **全部 30 个内置 MCP 工具（按 OS 自动裁剪）**：
  - 文件与搜索：`list_directory`、`read_file`、`write_file`、`edit_file`、`apply_patch`、`transfer_file`、`search_files`（Windows Everything IPC / macOS Spotlight / 并发过滤遍历）
  - 系统与诊断：`computer_status`、`localmcp_info`、`code_diagnostics`、`run_shell`、`run_command`、`run_powershell`、`run_applescript`、`take_screenshot`、`open_target`、`expose_port`（`/p/` & `/r/` 端口穿透）
  - 桌面控制：`get_cursor_position`、`move_mouse`、`mouse_click`、`press_keys`、`type_text`、`desktop_inspect`、`desktop_act`
  - 多智能体调度：`agent_list`、`agent_project`、`agent_register`、`agent_dispatch`、`agent_result`、`agent_notify`
- **多引擎会话索引与编排**：自动发现 Claude Code、Codex（JSONL + SQLite）、OpenCode（SQLite/JSON）、Gemini、DSH、ZCode、WorkBuddy、Antigravity、Pi、Accio、Factory、Hermes、OpenClaw 等本地会话与项目。
- **浏览器管理控制台 (`/admin`)**：支持 MCP 接入地址与密钥管理、公网隧道在线切换、文件上传/下载与临时分享链接、授权目录与权限开关、外部 MCP 聚合与技能管理、审计日志查看。
- **隧道与系统服务**：支持 `auto`、`local`、`tunnl_gg`、`localhost_run`、`cloudflare_quick`、`cloudflare_auth`、`frp_custom`、`tailscale_funnel`，支持 `mesh install/uninstall` 与 `service install/uninstall`。

## 快速安装

### macOS & Linux 一键安装（推荐）

自动检测系统与架构（`arm64` / `amd64`）、下载安装包、赋可执行权限、解除 macOS Gatekeeper 隔离属性，并注册应用快捷方式与命令行 `localmcp`：

```bash
curl -fsSL https://raw.githubusercontent.com/x500x/local-mcp-go/main/scripts/install.sh | bash
```

- **macOS**：从 GitHub Releases 下载 `localmcp-darwin-arm64.dmg`（Apple Silicon）或 `localmcp-darwin-amd64.dmg`（Intel），将 `LocalMCP.app` 拖入「应用程序」即可双击运行（自动启动本地服务并打开浏览器 `/admin` 控制台）。通过一键脚本安装时会自动写入 `/Applications/LocalMCP.app` 并链接命令行 `localmcp`。
- **Linux**：从 GitHub Releases 下载 `localmcp-linux-amd64.AppImage`（或 `arm64`）赋可执行权限后跨发行版双击即用；Debian/Ubuntu 也可直接下载 `.deb` 双击安装（或 `sudo dpkg -i localmcp_*.deb`）；一键脚本会安装到 `~/.local/bin/localmcp` 并注册 `.desktop` 应用菜单。
- **Windows**：从 GitHub Releases 下载 `localmcp-windows-amd64.exe`（或 `arm64`）双击直接运行。

## 编译与运行

```powershell
# 编译单二进制（国内网络建议设置 GOPROXY）
$env:GOPROXY = "https://goproxy.cn,direct"
go build -o localmcp.exe ./cmd/localmcp

# 启动（全权限 + 本地模式）
.\localmcp.exe start --local-only --full-control --root E:\work

# 以标准本地 stdio MCP 服务运行（供 Claude Desktop / Cursor / Codex 直接拉起）
.\localmcp.exe stdio --full-control --root E:\work

# 启动轻量系统托盘并自动打开浏览器管理控制台 (/admin)
.\localmcp.exe tray --full-control --root E:\work

# 其他 CLI 命令
.\localmcp.exe status
.\localmcp.exe url
.\localmcp.exe stop
.\localmcp.exe mesh install
.\localmcp.exe service install
```

## 跨平台构建与打包

项目为零 CGo 纯 Go 实现，可直接交叉编译 Windows / Linux / macOS（`amd64` & `arm64`）6 平台单文件二进制。推送 `v*` 标签将由 `.github/workflows/release.yml` 自动发布完整双击即用产物：
- **Windows**：`localmcp-windows-{amd64,arm64}.exe`
- **macOS**：`localmcp-darwin-{arm64,amd64}.dmg` 与 `.zip`（内置签名 `LocalMCP.app`，默认 ad-hoc 签名，配置 `MAC_CERTIFICATE_P12` 等 Secret 后自动切换 Developer ID 签名与 Apple 公证）
- **Linux**：`localmcp-linux-{amd64,arm64}.AppImage`、`localmcp_*.deb` 与 `.tar.gz`

```powershell
# Windows PowerShell
.\scripts\build-all.ps1
```

```bash
# macOS / Linux
./scripts/build-all.sh
```

## 运行测试

```powershell
go test -v ./...
```

## License

本项目基于 [ssesweb/local-mcp](https://github.com/ssesweb/local-mcp)（Copyright 2026 Tong Li / QuietPhoenix `@ssesweb`）以 Go 语言重写与二次开发，继续遵循 **Apache License, Version 2.0** 开源发布，完整保留上游 [LICENSE](./LICENSE) 与 [NOTICE](./NOTICE) 文件。

依据 Apache License 2.0 第 4(b) 条，本派生版本的主要变更包括：
- 使用纯 Go（零 CGo）重构后端服务、CLI、MCP 工具集与多引擎会话索引；
- 以轻量原生系统托盘与极简 Web 管理控制台（`/admin`）替代原 Electron 桌面端；
- 新增 Windows/macOS/Linux 跨平台桌面控制与 6 平台单二进制交叉编译支持；
- 优化公网隧道客户端自动检测/按需下载、引擎并行探测缓存、会话增量磁盘缓存及 HTTP Gzip 压缩。
