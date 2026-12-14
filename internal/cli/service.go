package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/ssesweb/local-mcp-go/internal/core"
)

// RuntimeState is persisted to .mcp-artifacts/runtime-state.json for status/url/ui/stop commands.
type RuntimeState struct {
	PID          int    `json:"pid"`
	Port         int    `json:"port"`
	Host         string `json:"host"`
	McpPath      string `json:"mcpPath"`
	DeviceID     string `json:"deviceId"`
	SecretKey    string `json:"secretKey"`
	PublicMcpURL string `json:"publicMcpUrl"`
	WorkbenchURL string `json:"workbenchUrl"`
	AdminURL     string `json:"adminUrl"`
	TunnelMode   string `json:"tunnelMode"`
	StartedAt    string `json:"startedAt"`
}

func stateFile(workDir string) string {
	return filepath.Join(workDir, ".mcp-artifacts", "runtime-state.json")
}

// WriteRuntimeState saves running instance metadata.
func WriteRuntimeState(workDir string, st RuntimeState) error {
	p := stateFile(workDir)
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// ReadRuntimeState loads the last saved instance metadata.
func ReadRuntimeState(workDir string) (RuntimeState, error) {
	b, err := os.ReadFile(stateFile(workDir))
	if err != nil {
		return RuntimeState{}, err
	}
	var st RuntimeState
	return st, json.Unmarshal(b, &st)
}

// ClearRuntimeState removes the runtime-state.json file.
func ClearRuntimeState(workDir string) {
	_ = os.Remove(stateFile(workDir))
}

// StopRunningInstance stops a previously started daemon/background process.
func StopRunningInstance(workDir string) error {
	st, err := ReadRuntimeState(workDir)
	if err != nil {
		return fmt.Errorf("no running LocalMCP instance found in %s", workDir)
	}
	if st.PID > 0 {
		if runtime.GOOS == "windows" {
			_ = core.HideWindow(exec.Command("taskkill", "/PID", strconv.Itoa(st.PID), "/T", "/F")).Run()
		} else {
			if p, err := os.FindProcess(st.PID); err == nil {
				_ = p.Kill()
			}
		}
	}
	ClearRuntimeState(workDir)
	return nil
}

// InstallService registers LocalMCP to start at user login (Windows Task Scheduler / macOS launchd / Linux systemd).
func InstallService(workDir string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		taskName := "LocalMCP-Go"
		cmd := core.HideWindow(exec.Command("schtasks", "/Create", "/TN", taskName, "/TR", fmt.Sprintf(`"%s" start --tray --root "%s"`, exe, workDir), "/SC", "ONLOGON", "/F"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("schtasks failed: %v (%s)", err, string(out))
		}
		return "Installed Windows Scheduled Task: " + taskName, nil

	case "darwin":
		home, _ := os.UserHomeDir()
		plistPath := filepath.Join(home, "Library", "LaunchAgents", "net.localmcp.go.plist")
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>net.localmcp.go</string>
<key>ProgramArguments</key><array><string>%s</string><string>start</string><string>--root</string><string>%s</string></array>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><true/>
</dict></plist>`, exe, workDir)
		_ = os.MkdirAll(filepath.Dir(plistPath), 0o755)
		if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
			return "", err
		}
		_ = exec.Command("launchctl", "load", plistPath).Run()
		return "Installed macOS LaunchAgent: " + plistPath, nil

	default:
		home, _ := os.UserHomeDir()
		unitPath := filepath.Join(home, ".config", "systemd", "user", "localmcp-go.service")
		unit := fmt.Sprintf("[Unit]\nDescription=LocalMCP Go Server\nAfter=network.target\n\n[Service]\nExecStart=%q start --root %q\nRestart=on-failure\n\n[Install]\nWantedBy=default.target\n", exe, workDir)
		_ = os.MkdirAll(filepath.Dir(unitPath), 0o755)
		if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
			return "", err
		}
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		_ = exec.Command("systemctl", "--user", "enable", "--now", "localmcp-go.service").Run()
		return "Installed systemd user service: " + unitPath, nil
	}
}

// UninstallService removes the OS autostart registration.
func UninstallService() (string, error) {
	switch runtime.GOOS {
	case "windows":
		out, err := core.HideWindow(exec.Command("schtasks", "/Delete", "/TN", "LocalMCP-Go", "/F")).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("schtasks delete failed: %v (%s)", err, string(out))
		}
		return "Removed Windows Scheduled Task: LocalMCP-Go", nil
	case "darwin":
		home, _ := os.UserHomeDir()
		plistPath := filepath.Join(home, "Library", "LaunchAgents", "net.localmcp.go.plist")
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		_ = os.Remove(plistPath)
		return "Removed macOS LaunchAgent", nil
	default:
		home, _ := os.UserHomeDir()
		unitPath := filepath.Join(home, ".config", "systemd", "user", "localmcp-go.service")
		_ = exec.Command("systemctl", "--user", "disable", "--now", "localmcp-go.service").Run()
		_ = os.Remove(unitPath)
		return "Removed systemd user service", nil
	}
}

// FormatUptime formats elapsed duration since ISO timestamp.
func FormatUptime(startedAt string) string {
	t, err := time.Parse(time.RFC3339, startedAt)
	if err != nil {
		return "-"
	}
	return time.Since(t).Round(time.Second).String()
}
