package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const meshSkillContent = `---
name: localmcp-mesh
description: Multi-agent cross-session orchestration skill pack for LocalMCP.
---
# LocalMCP Mesh

Use LocalMCP agent tools (` + "`agent_list`, `agent_project`, `agent_register`, `agent_dispatch`, `agent_result`, `agent_notify`" + `) to coordinate tasks across Codex, Claude Code, OpenCode, Gemini, ZCode, WorkBuddy, DSH, and ACP engines on this machine.
`

const calendarSkillContent = `---
name: localmcp-calendar
description: Local calendar and reminders helper skill pack for Windows and macOS.
---
# LocalMCP Calendar

Inspect or schedule local system reminders/calendar items using platform shell tools on Windows or AppleScript on macOS.
`

// MeshInstallResult summarizes skill installation/uninstallation across agent ecosystems.
type MeshInstallResult struct {
	Action    string   `json:"action"`
	Installed []string `json:"installed,omitempty"`
	Removed   []string `json:"removed,omitempty"`
	Skipped   []string `json:"skipped,omitempty"`
}

// InstallMeshSkills installs localmcp-mesh into detected agent skill directories.
func InstallMeshSkills(homeDir string) MeshInstallResult {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	res := MeshInstallResult{Action: "install"}
	for _, entry := range ToolCatalog {
		if !entry.MeshTarget && !entry.IsPrimaryDefault {
			continue
		}
		parentDir := ResolveCatalogParentDir(entry, homeDir)
		if _, err := os.Stat(parentDir); err != nil && !entry.IsPrimaryDefault {
			res.Skipped = append(res.Skipped, entry.ID)
			continue
		}
		skillDir := filepath.Join(ResolveCatalogSkillDir(entry, homeDir), "localmcp-mesh")
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			res.Skipped = append(res.Skipped, entry.ID)
			continue
		}
		if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(meshSkillContent), 0o644); err != nil {
			res.Skipped = append(res.Skipped, entry.ID)
			continue
		}
		res.Installed = append(res.Installed, entry.ID)
	}
	return res
}

// UninstallMeshSkills removes localmcp-mesh from all catalog skill directories.
func UninstallMeshSkills(homeDir string) MeshInstallResult {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	res := MeshInstallResult{Action: "uninstall"}
	for _, entry := range ToolCatalog {
		skillDir := filepath.Join(ResolveCatalogSkillDir(entry, homeDir), "localmcp-mesh")
		if _, err := os.Stat(skillDir); err == nil {
			if os.RemoveAll(skillDir) == nil {
				res.Removed = append(res.Removed, entry.ID)
			}
		}
	}
	return res
}

// InstallCalendarSkillPack installs the localmcp-calendar skill pack into ~/.agents/skills.
func InstallCalendarSkillPack(homeDir string) (string, error) {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	dir := filepath.Join(homeDir, ".agents", "skills", "localmcp-calendar")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, "SKILL.md")
	return p, os.WriteFile(p, []byte(calendarSkillContent), 0o644)
}

// UpdateStatus describes the latest release check status.
type UpdateStatus struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	CheckedAt       string `json:"checkedAt"`
	Error           string `json:"error,omitempty"`
}

// CheckLatestRelease queries GitHub Releases for ssesweb/local-mcp.
func CheckLatestRelease() UpdateStatus {
	st := UpdateStatus{
		CurrentVersion: Version,
		LatestVersion:  Version,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
		ReleaseURL:     "https://github.com/ssesweb/local-mcp/releases/latest",
	}
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/ssesweb/local-mcp/releases/latest", nil)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	req.Header.Set("User-Agent", "local-mcp-go/"+Version)
	resp, err := client.Do(req)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		st.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return st
	}
	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		st.Error = err.Error()
		return st
	}
	latest := strings.TrimPrefix(strings.TrimSpace(payload.TagName), "v")
	if latest != "" {
		st.LatestVersion = latest
		baseCurr := strings.Split(Version, "-")[0]
		st.UpdateAvailable = latest != baseCurr
	}
	if payload.HTMLURL != "" {
		st.ReleaseURL = payload.HTMLURL
	}
	return st
}
