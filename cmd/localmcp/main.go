package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/ssesweb/local-mcp-go/internal/cli"
	"github.com/ssesweb/local-mcp-go/internal/core"
	"github.com/ssesweb/local-mcp-go/internal/server"
	"github.com/ssesweb/local-mcp-go/internal/tools"
	"github.com/ssesweb/local-mcp-go/internal/tray"
)

func printHelp() {
	fmt.Printf(`LocalMCP Go (v%s) — Guarded stateless MCP server, Multi-Engine Orchestrator & Remote Workbench

Usage: localmcp [command] [options]

Commands:
  start                       Start LocalMCP server (default)
  tray                        Start LocalMCP with lightweight system tray & open browser console
  status | url | ui | stop    Inspect status, print URL, show QR code, or stop running instance
  update                      Check and apply online self-update from GitHub Releases
  mesh install | uninstall    Install/uninstall localmcp-mesh skill across 28 agent tools
  service install | uninstall Install/uninstall OS login autostart service

Options:
  --port N                    Listening port (default: 8787)
  --root PATH                 Authorized root directory (repeatable via OS path delimiter)
  --secret-key KEY            Custom connection authentication secret key (SECRET_KEY)
  --profile NAME              Isolated instance profile (alias: --instance)
  --lang zh|en|ja             UI language preference
  --daemon | --foreground     Run in background daemon mode or foreground
  --resume                    Resume using saved .env settings
  --read-only                 Disable write/shell/gui tools
  --full-control              Enable write, shell, screenshot, open, gui, and agent tools
  --local-only                Loopback only (alias for --tunnel local)
  --tunnel MODE               auto|local|tunnl_gg|localhost_run|cloudflare_quick|cloudflare_auth|frp_custom|tailscale_funnel
  --tray                      Run lightweight system tray icon
  --open-admin                Open browser management console (/admin) on startup (default: enabled)
  --no-open                   Do not automatically open browser on startup
  --cf-token TOKEN            Cloudflare Tunnel token
  --cf-hostname HOST          Cloudflare custom hostname
  --frp-server HOST           Custom FRP server host
  --frp-port N                Custom FRP server port (default: 7000)
  --frp-token TOKEN           Custom FRP auth token
  --frp-domain DOMAIN         Custom FRP domain
  --ts-authkey KEY            Tailscale auth key
  --ts-hostname NAME          Tailscale node hostname
  -v, --version               Print version
  -h, --help                  Show help
`, core.Version)
}

func main() {
	core.CleanupOldBinary()
	args := os.Args[1:]
	cmd := "start"
	var flagArgs []string

	// Parse leading subcommand(s)
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "start", "tray", "status", "url", "ui", "stop", "update":
			cmd = args[0]
			flagArgs = args[1:]
		case "mesh", "service":
			if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
				cmd = args[0] + " " + args[1]
				flagArgs = args[2:]
			} else {
				cmd = args[0]
				flagArgs = args[1:]
			}
		default:
			flagArgs = args
		}
	} else {
		flagArgs = args
	}

	fs := flag.NewFlagSet("localmcp", flag.ContinueOnError)
	fs.Usage = printHelp
	port := fs.Int("port", 0, "")
	root := fs.String("root", "", "")
	secretKeyFlag := fs.String("secret-key", "", "")
	profile := fs.String("profile", "", "")
	instance := fs.String("instance", "", "")
	langFlag := fs.String("lang", "", "")
	daemonFlag := fs.Bool("daemon", false, "")
	foregroundFlag := fs.Bool("foreground", false, "")
	resumeFlag := fs.Bool("resume", false, "")
	readOnly := fs.Bool("read-only", false, "")
	fullControl := fs.Bool("full-control", false, "")
	localOnly := fs.Bool("local-only", false, "")
	tunnelMode := fs.String("tunnel", "", "")
	enableTray := fs.Bool("tray", false, "")
	openAdmin := fs.Bool("open-admin", false, "")
	noOpen := fs.Bool("no-open", false, "")
	cfToken := fs.String("cf-token", "", "")
	cfHost := fs.String("cf-hostname", "", "")
	frpServer := fs.String("frp-server", "", "")
	frpPort := fs.Int("frp-port", 7000, "")
	frpToken := fs.String("frp-token", "", "")
	frpDomain := fs.String("frp-domain", "", "")
	tsAuthKey := fs.String("ts-authkey", "", "")
	tsHost := fs.String("ts-hostname", "", "")
	showVer := fs.Bool("version", false, "")
	showVerShort := fs.Bool("v", false, "")
	showHelp := fs.Bool("help", false, "")
	showHelpShort := fs.Bool("h", false, "")

	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(2)
	}
	if *showHelp || *showHelpShort {
		printHelp()
		return
	}
	if *showVer || *showVerShort {
		fmt.Println("local-mcp-go", core.Version)
		return
	}

	workDir, _ := os.Getwd()
	if *root != "" {
		if abs, err := filepath.Abs(core.ExpandHome(*root)); err == nil {
			workDir = abs
		}
	}

	switch cmd {
	case "mesh install":
		res := core.InstallMeshSkills("")
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
		return

	case "mesh uninstall":
		res := core.UninstallMeshSkills("")
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
		return

	case "service install":
		msg, err := cli.InstallService(workDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		fmt.Println(msg)
		return

	case "service uninstall":
		msg, err := cli.UninstallService()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		fmt.Println(msg)
		return

	case "status":
		st, err := cli.ReadRuntimeState(workDir)
		if err != nil {
			fmt.Println("LocalMCP is not running (no state found).")
			return
		}
		b, _ := json.MarshalIndent(st, "", "  ")
		fmt.Println(string(b))
		return

	case "url":
		st, err := cli.ReadRuntimeState(workDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Not running:", err)
			os.Exit(1)
		}
		if st.PublicMcpURL != "" {
			fmt.Printf("%s?secret-key=%s\n", st.PublicMcpURL, st.SecretKey)
		} else {
			fmt.Printf("http://%s:%d%s?secret-key=%s\n", st.Host, st.Port, st.McpPath, st.SecretKey)
		}
		return

	case "ui":
		st, err := cli.ReadRuntimeState(workDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Not running:", err)
			os.Exit(1)
		}
		target := st.WorkbenchURL + "#k=" + st.SecretKey
		fmt.Println("Remote Workbench:", st.WorkbenchURL)
		fmt.Println("Admin Console:   ", st.AdminURL)
		if q, err := qrcode.New(target, qrcode.Medium); err == nil {
			fmt.Println(q.ToSmallString(false))
		}
		return

	case "stop":
		if err := cli.StopRunningInstance(workDir); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		fmt.Println("LocalMCP stopped.")
		return

	case "update":
		fmt.Printf("Checking for updates (current v%s)...\n", core.Version)
		st := core.CheckSelfUpdate(context.Background())
		if !st.OK {
			fmt.Fprintln(os.Stderr, "Update check failed:", st.Error)
			os.Exit(1)
		}
		if !st.HasUpdate {
			fmt.Printf("Already up to date (v%s, latest v%s).\n", st.CurrentVersion, st.LatestVersion)
			return
		}
		if !st.CanSelfUpdate || st.DownloadURL == "" {
			fmt.Printf("New version v%s available, but no matching binary asset found. Download manually: %s\n", st.LatestVersion, st.ReleaseURL)
			return
		}
		fmt.Printf("Downloading %s (v%s)...\n", st.AssetName, st.LatestVersion)
		if err := core.DownloadAndSwapBinary(context.Background(), st.DownloadURL, st.ChecksumURL, st.AssetName, ""); err != nil {
			fmt.Fprintln(os.Stderr, "Self-update failed:", err)
			os.Exit(1)
		}
		fmt.Printf("Successfully updated to v%s! Please restart localmcp.\n", st.LatestVersion)
		return
	}

	if *daemonFlag && *foregroundFlag {
		fmt.Fprintln(os.Stderr, "Error: conflicting options --daemon and --foreground")
		os.Exit(2)
	}
	if *readOnly && *fullControl {
		fmt.Fprintln(os.Stderr, "Error: conflicting options --read-only and --full-control")
		os.Exit(2)
	}
	if *langFlag != "" {
		switch strings.ToLower(strings.TrimSpace(*langFlag)) {
		case "zh", "en", "ja", "auto":
			_ = os.Setenv("LOCALMCP_UI_LANGUAGE", strings.ToLower(strings.TrimSpace(*langFlag)))
			_ = os.Setenv("UI_LANGUAGE", strings.ToLower(strings.TrimSpace(*langFlag)))
		default:
			fmt.Fprintln(os.Stderr, "Error: --lang must be zh|en|ja|auto")
			os.Exit(2)
		}
	}
	_ = *resumeFlag

	// Daemon mode: re-exec self in background with --foreground --no-open
	if *daemonFlag && (cmd == "start" || cmd == "tray") {
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		childArgs := make([]string, 0, len(os.Args))
		for _, a := range os.Args[1:] {
			if a == "--daemon" || a == "-daemon" {
				continue
			}
			childArgs = append(childArgs, a)
		}
		childArgs = append(childArgs, "--foreground", "--no-open")
		c := core.HideWindow(exec.Command(exe, childArgs...))
		c.Dir = workDir
		c.Env = os.Environ()
		if err := c.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "Error starting daemon:", err)
			os.Exit(1)
		}
		fmt.Printf("LocalMCP started in background (PID %d)\n", c.Process.Pid)
		return
	}

	// Start or Tray mode
	if cmd == "tray" {
		*enableTray = true
		*openAdmin = true
	}

	prof := *profile
	if prof == "" {
		prof = *instance
	}
	if prof != "" {
		_ = os.Setenv("LOCALMCP_INSTANCE_ID", prof)
	}
	if *port > 0 {
		_ = os.Setenv("PORT", fmt.Sprintf("%d", *port))
	}
	if *root != "" {
		_ = os.Setenv("LOCAL_CONTROL_ROOTS", workDir)
	}
	if sk := strings.TrimSpace(*secretKeyFlag); sk != "" {
		_ = os.Setenv("SECRET_KEY", sk)
	}
	if *localOnly || *tunnelMode == "local" {
		_ = os.Setenv("CONNECTION_MODE", "local")
		_ = os.Setenv("TUNNEL_MODE", "local")
	} else if *tunnelMode != "" {
		_ = os.Setenv("CONNECTION_MODE", "tunnel")
		_ = os.Setenv("TUNNEL_MODE", *tunnelMode)
	}
	if *readOnly {
		_ = os.Setenv("ALLOW_WRITES", "0")
		_ = os.Setenv("ALLOW_SHELL", "0")
		_ = os.Setenv("ALLOW_GUI", "0")
	} else if *fullControl {
		_ = os.Setenv("ALLOW_WRITES", "1")
		_ = os.Setenv("ALLOW_SHELL", "1")
		_ = os.Setenv("ALLOW_UNSAFE_SHELL", "1")
		_ = os.Setenv("ALLOW_SCREENSHOT", "1")
		_ = os.Setenv("ALLOW_OPEN", "1")
		_ = os.Setenv("ALLOW_GUI", "1")
		_ = os.Setenv("ALLOW_AGENTS", "1")
	}

	cfg := core.NewRuntimeConfig(workDir)
	// Ensure initial .env exists (or save CLI-provided overrides) so config persists across restarts
	if _, err := os.Stat(cfg.State().EnvFilePath); os.IsNotExist(err) || *secretKeyFlag != "" || *root != "" || *port > 0 {
		_ = cfg.PersistToEnv()
	}
	srv := server.New(cfg)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var restartRequested atomic.Bool
	core.SetRestartHook(func() {
		if restartRequested.CompareAndSwap(false, true) {
			time.Sleep(350 * time.Millisecond)
			cancel()
		}
	})

	// Start tunnel if configured
	defer srv.Close()
	defer srv.Tunnel.Stop()
	st := cfg.State()
	tMode := st.TunnelMode
	if st.ConnectionMode == "local" {
		tMode = "local"
	}
	if tMode != "" && tMode != "local" {
		pick := func(cliVal, envVal string) string {
			if strings.TrimSpace(cliVal) != "" {
				return strings.TrimSpace(cliVal)
			}
			return envVal
		}
		effFrpPort := st.FRPServerPort
		if effFrpPort <= 0 || *frpPort != 7000 {
			effFrpPort = *frpPort
		}
		if _, err := srv.Tunnel.Start(ctx, core.TunnelOptions{
			Mode:       tMode,
			CFToken:    pick(*cfToken, st.CFTunnelToken),
			CFHostname: pick(*cfHost, st.CFTunnelHostname),
			FRPServer:  pick(*frpServer, st.FRPServerAddr),
			FRPPort:    effFrpPort,
			FRPToken:   pick(*frpToken, st.FRPAuthToken),
			FRPDomain:  pick(*frpDomain, st.FRPCustomDomain),
			TSAuthKey:  pick(*tsAuthKey, st.TSAuthKey),
			TSHostname: pick(*tsHost, st.TSHostname),
		}); err != nil {
			fmt.Fprintf(os.Stderr, "[local-mcp-go] Tunnel (%s) warning: %v (continuing locally)\n", tMode, err)
		}
	}

	st = cfg.State()
	localBase := fmt.Sprintf("http://%s:%d", st.Host, st.Port)
	mcpURL := fmt.Sprintf("%s%s?secret-key=%s", localBase, st.McpPath, st.SecretKey)
	if st.PublicMcpURL != "" {
		mcpURL = fmt.Sprintf("%s?secret-key=%s", st.PublicMcpURL, st.SecretKey)
	}
	workbenchURL := srv.Hub.WorkbenchURL()
	adminURL := localBase + "/admin?secret-key=" + st.SecretKey

	_ = cli.WriteRuntimeState(workDir, cli.RuntimeState{
		PID:          os.Getpid(),
		Port:         st.Port,
		Host:         st.Host,
		McpPath:      st.McpPath,
		DeviceID:     st.DeviceID,
		SecretKey:    st.SecretKey,
		PublicMcpURL: st.PublicMcpURL,
		WorkbenchURL: workbenchURL,
		AdminURL:     adminURL,
		TunnelMode:   tMode,
		StartedAt:    time.Now().UTC().Format(time.RFC3339),
	})
	defer cli.ClearRuntimeState(workDir)

	fmt.Printf("LocalMCP Go v%s listening on %s\n", st.Version, localBase)
	fmt.Printf("  Device ID:        %s\n", st.DeviceID)
	fmt.Printf("  MCP Endpoint:     %s\n", mcpURL)
	fmt.Printf("  Remote Workbench: %s\n", workbenchURL)
	fmt.Printf("  Admin Console:    %s\n", adminURL)

	shouldOpen := *openAdmin || (st.AutoOpenBrowser && !*noOpen)
	if shouldOpen {
		go func() {
			time.Sleep(400 * time.Millisecond)
			_ = tools.OpenInOS(adminURL)
		}()
	}

	if *enableTray {
		go func() {
			if err := srv.Start(ctx); err != nil {
				fmt.Fprintln(os.Stderr, "[local-mcp-go] Server error:", err)
				cancel()
			}
		}()
		tray.Run(ctx, tray.Config{
			Tooltip:      fmt.Sprintf("LocalMCP Go (%s)", st.DeviceID),
			AdminURL:     func() string { return localBase + "/admin?secret-key=" + cfg.State().SecretKey },
			WorkbenchURL: func() string { return srv.Hub.WorkbenchURL() },
			ConnectorMcpURL: func() string {
				cs := cfg.State()
				if cs.PublicMcpURL != "" {
					return cs.PublicMcpURL + "?secret-key=" + cs.SecretKey
				}
				return fmt.Sprintf("%s%s?secret-key=%s", localBase, cs.McpPath, cs.SecretKey)
			},
			OnQuit: cancel,
		})
	} else {
		if err := srv.Start(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "[local-mcp-go] Server error:", err)
			os.Exit(1)
		}
	}

	if restartRequested.Load() {
		srv.Tunnel.Stop()
		cli.ClearRuntimeState(workDir)
		exe, err := os.Executable()
		if err == nil && exe != "" {
			childArgs := make([]string, 0, len(os.Args))
			hasNoOpen := false
			for _, a := range os.Args[1:] {
				if a == "--no-open" || a == "-no-open" {
					hasNoOpen = true
				}
				childArgs = append(childArgs, a)
			}
			if !hasNoOpen {
				childArgs = append(childArgs, "--no-open")
			}
			c := core.HideWindow(exec.Command(exe, childArgs...))
			c.Dir = workDir
			c.Env = os.Environ()
			if err := c.Start(); err != nil {
				fmt.Fprintln(os.Stderr, "[local-mcp-go] Restart failed:", err)
				os.Exit(1)
			}
			fmt.Printf("[local-mcp-go] Restarted with new process (PID %d)\n", c.Process.Pid)
		}
	}
}
