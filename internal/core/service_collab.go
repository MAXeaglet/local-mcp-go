package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// CollabNode represents a peer LocalMCP node in a multi-machine mesh.
type CollabNode struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Icon     string `json:"icon,omitempty"`
	Platform string `json:"platform,omitempty"`
	AddedAt  string `json:"addedAt,omitempty"`
}

// ListCollabNodes reads saved peer nodes from artifactDir/collab-nodes.json.
func ListCollabNodes(artifactDir string) []CollabNode {
	p := filepath.Join(artifactDir, "collab-nodes.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return []CollabNode{}
	}
	var nodes []CollabNode
	if json.Unmarshal(b, &nodes) != nil || nodes == nil {
		return []CollabNode{}
	}
	return nodes
}

// SaveCollabNodes persists peer nodes to artifactDir/collab-nodes.json.
func SaveCollabNodes(artifactDir string, nodes []CollabNode) error {
	p := filepath.Join(artifactDir, "collab-nodes.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(nodes, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

func autostartUnitPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		appData := os.Getenv("APPDATA")
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "LocalMCP-Go.vbs"), nil
	case "darwin":
		return filepath.Join(home, "Library", "LaunchAgents", "net.localmcp.go.plist"), nil
	default:
		return filepath.Join(home, ".config", "systemd", "user", "localmcp-go.service"), nil
	}
}

// AutostartStatus reports whether the OS login autostart entry is installed.
func AutostartStatus() map[string]any {
	p, err := autostartUnitPath()
	if err != nil {
		return map[string]any{"installed": false, "platform": runtime.GOOS}
	}
	_, statErr := os.Stat(p)
	return map[string]any{
		"installed": statErr == nil,
		"path":      p,
		"platform":  runtime.GOOS,
	}
}

// InstallAutostart registers LocalMCP Go to launch automatically at OS login.
func InstallAutostart(workDir string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	p, err := autostartUnitPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		vbs := fmt.Sprintf("Set WshShell = CreateObject(\"WScript.Shell\")\r\nWshShell.CurrentDirectory = %q\r\nWshShell.Run %q & \" tray\", 0, False\r\n", workDir, exe)
		if err := os.WriteFile(p, []byte(vbs), 0o644); err != nil {
			return "", err
		}
		return "已安装 Windows 开机自启项：" + p, nil
	case "darwin":
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>net.localmcp.go</string>
<key>ProgramArguments</key><array><string>%s</string><string>start</string></array>
<key>WorkingDirectory</key><string>%s</string>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><true/>
</dict></plist>
`, exe, workDir)
		if err := os.WriteFile(p, []byte(plist), 0o644); err != nil {
			return "", err
		}
		_ = exec.Command("launchctl", "load", p).Run()
		return "已安装 macOS LaunchAgent：" + p, nil
	default:
		unit := fmt.Sprintf("[Unit]\nDescription=LocalMCP Go Server\nAfter=network.target\n\n[Service]\nType=simple\nWorkingDirectory=%s\nExecStart=%s start\nRestart=on-failure\n\n[Install]\nWantedBy=default.target\n", workDir, exe)
		if err := os.WriteFile(p, []byte(unit), 0o644); err != nil {
			return "", err
		}
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		_ = exec.Command("systemctl", "--user", "enable", "--now", "localmcp-go.service").Run()
		return "已安装 Linux systemd 用户服务：" + p, nil
	}
}

// UninstallAutostart removes the OS login autostart entry.
func UninstallAutostart() (string, error) {
	p, err := autostartUnitPath()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("launchctl", "unload", p).Run()
	case "linux":
		_ = exec.Command("systemctl", "--user", "disable", "--now", "localmcp-go.service").Run()
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return "已卸载开机自启项", nil
}

// CheckUpstreamRelease queries GitHub Releases for the latest upstream local-mcp tag.
func CheckUpstreamRelease(ctx context.Context) map[string]any {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://api.github.com/repos/ssesweb/local-mcp/releases/latest", nil)
	if err != nil {
		return map[string]any{"ok": false, "currentVersion": Version, "error": err.Error()}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "local-mcp-go/"+Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return map[string]any{"ok": false, "currentVersion": Version, "error": "无法连接 GitHub Releases API"}
	}
	defer resp.Body.Close()
	var rel struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return map[string]any{"ok": false, "currentVersion": Version, "error": "解析版本信息失败"}
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	curBase := strings.TrimSuffix(Version, "-go")
	return map[string]any{
		"ok":             true,
		"currentVersion": Version,
		"latestUpstream": latest,
		"hasUpdate":      latest != "" && latest != curBase,
		"releaseUrl":     rel.HTMLURL,
		"publishedAt":    rel.PublishedAt,
	}
}
