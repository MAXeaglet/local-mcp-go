# Upstream Sync Log

- **Upstream Repository**: `ssesweb/local-mcp`
- **Synced Upstream Version**: `0.2.11`
- **Synced Upstream Commit**: `37e4262` (`2026-12-16T04:28:35Z`)
- **Synced At**: `2026-12-16` (`v0.2.21-go`)

## Synced Commits (since `2026-12-14` `f2224e7`)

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

- `b791427`, `92093a0` (plain HTTP `Secure` cookie drop): `internal/core/auth.go` already sets `Secure` strictly from `r.TLS != nil || X-Forwarded-Proto == "https"`.
- Electron desktop shell, embedded remote workbench chat/group UI, WebRTC P2P, mobile workbench UI, and workbench-only session rendering fixes (`37e4262`, `75b223c`, `d206110`, `e14bd25`): intentionally excluded by `local-mcp-go` architecture (`cbd0f5b`).
