# Upstream Sync Log

- **Upstream Repository**: `ssesweb/local-mcp`
- **Synced Upstream Version**: `0.3.0-beta.27` (cherry-picked core/CUA/agent/CI improvements)
- **Synced Upstream Commit**: `ea1dedb` (`2026-12-17T06:20:26Z`)
- **Synced At**: `2026-12-17`

## Synced Commits (since `2026-12-16` `37e4262`)

| Upstream Ref | Summary |
| --- | --- |
| `2511783` | Added `core.BuildSilentCLIEnv` defaulting `AGY_CLI_DISABLE_AUTO_UPDATE=true` & `NO_UPDATE_NOTIFIER=1` (preserving explicit values) and wired it + `core.HideWindow` into `antigravity_catalog.go` and `hub.go` CLI spawns to prevent Windows console flashes |
| `ea99f54` | Relaxed `agy models --json` CLI cold-start timeout from 4s to 12s (`agyCLIColdStartTimeout`) |
| `112a5c2` | Desktop CUA enhancements: Gemini desktop detection & `_localmcpCompat` hints in `desktop_inspect` (`windows` & `tree`), Chromium/Electron cold-start empty-shell UIA tree 320ms retry (`chromiumAxAwakened`), `set_value` automatic foreground focus restoration (`restoreFocus` / `LOCAL_MCP_CUA_RESTORE_FOCUS`), and Stable connector reply guidance in `mesh.go` |
| `f4aeb75` | Upgraded GitHub Actions in `.github/workflows/release.yml` to Node 24 major versions (`checkout@v7`, `setup-go@v7`, `upload-artifact@v7`, `download-artifact@v8`, `setup-java@v6`, `setup-gradle@v6`) |

## Synced Commits (`2026-12-14` `f2224e7` .. `2026-12-16` `37e4262`)

| Local Commit | Upstream Ref | Summary |
| --- | --- | --- |
| `012b9bb` | `c6ac1a2` | Echo `Mcp-Session-Id` on non-initialize POST `/mcp` responses (including 202 notifications) and set explicit 120s `IdleTimeout` |
| `c571f84` | `2a7c2fb`, `56f25f0`, `233a6de` | System proxy fallback (env / Windows registry / macOS `scutil`), `cloudflared` `--protocol http2` under proxy, proxy URL credential redaction, and `cloudflared tunnel list` `null` handling |
| `f9542c3` | `c2c31f7`, `d191395` | Tailscale Funnel FakeIP (`198.18.0.0/15`) filtering with DoH public IPv4 + SNI probe, `cert_ready` event wakeup, and low-frequency 3-minute fallback retry + wake recovery |
| `9388648` | `c422585` | Desktop CUA enhancements: `window_state`/`desktop_state` aliases, Qt/custom-rendered & large-window `_localmcpCompat` hints, `focusFirst`, and `delay_ms`/`wait_ms` step pacing |
| `4eba39f` | `65ac685` | Cross-desktop Linux adapter (`LOCALMCP_LINUX_DESKTOP` / `LOCALMCP_HYPRLAND_TOOLS`, `systemctl --user` env fill, Hyprland/KDE/GNOME/X11 screenshot & window control with `--` flag-injection guards) |
| `876ced8` | `c7dbda7` | Cursor / Grok Build session discovery (`state.vscdb` + `agent-transcripts`), `grokbuild`/`grok-build` alias, and `cursor://` background-agent deeplink parser/builder |
| `fdc0b27` | `6974661` | Antigravity online Hub model catalog discovery (`GetCascadeModelConfigData` / `GetUserStatus`, `clientModelSorts`, `disabled` filter) with 30s CLI failure cooldown |

## Intentionally Skipped / Already Covered

- `4ec1966` (embedded Everything `LocalMCPIndex` retirement & `tsk_*.log` cleanup): `local-mcp-go` calls Windows Everything IPC natively via Win32 syscalls (no embedded Everything server/DB or C# helper exe) and keeps dispatched tasks in-memory with a 32-item cap (no disk `tsk_*.log` files).
- `c608f7c` (`.gitattributes` LF for `*.sh`): repository already has `.gitattributes`.
- `b791427`, `92093a0` (plain HTTP `Secure` cookie drop): `internal/core/auth.go` already sets `Secure` strictly from `r.TLS != nil || X-Forwarded-Proto == "https"`.
- Electron desktop shell, embedded remote workbench chat/group UI, WebRTC P2P, mobile workbench UI, Node/MSI b5/b6 hot-updater, and 9-language workbench i18n: intentionally excluded by `local-mcp-go` architecture (`cbd0f5b`).
