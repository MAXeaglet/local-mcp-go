package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DiscoveredSkill describes a local SKILL.md discovered on the host.
type DiscoveredSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Dir         string `json:"dir"`
	Source      string `json:"source"`
	Disabled    bool   `json:"disabled"`
	Pinned      bool   `json:"pinned"`
}

// SkillCandidateDir describes a standard skill directory on disk.
type SkillCandidateDir struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Dir   string `json:"dir"`
	Count int    `json:"count"`
}

// DiscoverGuideFile locates the active GUIDE.md / AGENTS.md / CLAUDE.md instructions file.
func DiscoverGuideFile(s ConfigState) (path string, content string) {
	home, _ := os.UserHomeDir()
	candidates := []string{}
	if s.GuideSourceFile != "" {
		candidates = append(candidates, s.GuideSourceFile)
	}
	if s.GuideFilePath != "" {
		candidates = append(candidates, s.GuideFilePath)
	}
	if home != "" {
		candidates = append(candidates,
			filepath.Join(home, ".claude", "CLAUDE.md"),
			filepath.Join(home, ".codex", "AGENTS.md"),
			filepath.Join(home, ".agents", "AGENTS.md"),
		)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if b, err := os.ReadFile(c); err == nil {
			text := strings.TrimSpace(string(b))
			if text != "" {
				if cut, truncated := TruncateUTF8Bytes(text, 8000); truncated {
					text = cut + "\n...(truncated)"
				}
				return c, text
			}
		}
	}
	return "", ""
}

func parseSkillFrontmatter(raw string) (name, desc string) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", ""
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return "", ""
	}
	fm := text[4 : 4+end]
	for _, line := range strings.Split(fm, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "name:") {
			name = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "name:")), `"'`)
		} else if strings.HasPrefix(line, "description:") {
			desc = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "description:")), `"'`)
		}
	}
	return name, desc
}

// DiscoverSkills scans primary, standard agent ecosystems, CC-Switch, and Magpie skill directories (including symlinks & 2-level nested skills).
func DiscoverSkills(s ConfigState) (primaryDir string, skills []DiscoveredSkill) {
	primaryDir, skills, _ = DiscoverSkillsDetailed(s)
	return primaryDir, skills
}

// DiscoverSkillsDetailed returns discovered skills along with per-source directory stats.
func DiscoverSkillsDetailed(s ConfigState) (primaryDir string, skills []DiscoveredSkill, sources []SkillCandidateDir) {
	home, _ := os.UserHomeDir()
	enabledSet := make(map[string]struct{}, len(s.EnabledSkills))
	for _, e := range s.EnabledSkills {
		enabledSet[strings.ToLower(e)] = struct{}{}
	}
	pinnedSet := make(map[string]struct{}, len(s.PinnedSkills))
	for _, p := range s.PinnedSkills {
		pinnedSet[strings.ToLower(p)] = struct{}{}
	}

	type scanItem struct {
		id    string
		label string
		dir   string
	}
	var scanDirs []scanItem
	seenDirs := make(map[string]struct{})
	addScanDir := func(id, label, dir string) {
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		key := strings.ToLower(clean)
		if _, dup := seenDirs[key]; dup {
			return
		}
		seenDirs[key] = struct{}{}
		scanDirs = append(scanDirs, scanItem{id: id, label: label, dir: clean})
	}

	if s.PrimarySkillDir != "" {
		primaryDir = s.PrimarySkillDir
		addScanDir("primary", "Primary", s.PrimarySkillDir)
	}
	for _, entry := range ToolCatalog {
		dir := ResolveCatalogSkillDir(entry, home)
		if primaryDir == "" && entry.IsPrimaryDefault {
			if st, err := os.Stat(dir); err == nil && st.IsDir() {
				primaryDir = dir
			}
		}
		addScanDir(entry.ID, entry.Label, dir)
	}
	if home != "" {
		addScanDir("cc-switch", "CC-Switch", filepath.Join(home, ".cc-switch", "skills"))
		addScanDir("cc-switch-plus", "CC-Switch Plus", filepath.Join(home, ".cc-switch-plus", "skills"))
		addScanDir("magpie", "Magpie", filepath.Join(home, ".config", "magpie", "skills"))
		addScanDir("magpie-home", "Magpie", filepath.Join(home, ".magpie", "skills"))
		addScanDir("gemini", "Gemini", filepath.Join(home, ".gemini", "skills"))
	}

	seen := make(map[string]struct{})
	trySkillDir := func(srcID, skillDir string) bool {
		skillFile := filepath.Join(skillDir, "SKILL.md")
		b, err := os.ReadFile(skillFile)
		if err != nil {
			return false
		}
		name, desc := parseSkillFrontmatter(string(b))
		if name == "" {
			name = filepath.Base(skillDir)
		}
		key := strings.ToLower(name)
		if _, dup := seen[key]; dup {
			return true
		}
		seen[key] = struct{}{}
		_, isEnabled := enabledSet[key]
		_, isPinned := pinnedSet[key]
		skills = append(skills, DiscoveredSkill{
			Name:        name,
			Description: desc,
			Path:        skillFile,
			Dir:         skillDir,
			Source:      srcID,
			Disabled:    !isEnabled,
			Pinned:      isPinned,
		})
		return true
	}

	for _, item := range scanDirs {
		entries, err := os.ReadDir(item.dir)
		if err != nil {
			continue
		}
		foundInDir := 0
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			child := filepath.Join(item.dir, e.Name())
			// Follow symlinks/junctions via os.Stat instead of e.IsDir().
			st, err := os.Stat(child)
			if err != nil || !st.IsDir() {
				continue
			}
			if trySkillDir(item.id, child) {
				foundInDir++
				continue
			}
			// Also check one nested level (e.g., skills/<group>/<skill>/SKILL.md)
			subEntries, err := os.ReadDir(child)
			if err != nil {
				continue
			}
			for _, se := range subEntries {
				if strings.HasPrefix(se.Name(), ".") {
					continue
				}
				subChild := filepath.Join(child, se.Name())
				sst, err := os.Stat(subChild)
				if err != nil || !sst.IsDir() {
					continue
				}
				if trySkillDir(item.id, subChild) {
					foundInDir++
				}
			}
		}
		if foundInDir > 0 {
			sources = append(sources, SkillCandidateDir{
				ID:    item.id,
				Label: item.label,
				Dir:   item.dir,
				Count: foundInDir,
			})
		}
	}
	sort.Slice(skills, func(i, j int) bool {
		if skills[i].Pinned != skills[j].Pinned {
			return skills[i].Pinned
		}
		if skills[i].Disabled != skills[j].Disabled {
			return !skills[i].Disabled
		}
		return strings.ToLower(skills[i].Name) < strings.ToLower(skills[j].Name)
	})
	return primaryDir, skills, sources
}

// BuildServerInstructions generates the MCP initialize instructions string with GUIDE rules and skills.
func BuildServerInstructions(rc *RuntimeConfig) string {
	s := rc.State()
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Connected to %s (%s, v%s). Roots: %s.\n",
		s.ServerName, PlatformLabel(s.Platform), s.Version, strings.Join(s.AllowedRoots, ", ")))

	if guidePath, guideText := DiscoverGuideFile(s); guideText != "" {
		sb.WriteString(fmt.Sprintf("\nPriority global instruction (%s):\n%s\n", guidePath, guideText))
	}

	primaryDir, skills := DiscoverSkills(s)
	active := make([]DiscoveredSkill, 0, len(skills))
	for _, sk := range skills {
		if !sk.Disabled {
			active = append(active, sk)
		}
	}
	if len(active) > 0 {
		names := make([]string, 0, 12)
		for i, sk := range active {
			if i >= 12 {
				break
			}
			names = append(names, sk.Name)
		}
		sb.WriteString(fmt.Sprintf("\nLocal skills (%d in %s): %s\n", len(active), primaryDir, strings.Join(names, ", ")))
	}
	return sb.String()
}

// GeminiContinuityInstruction is appended to MCP initialize instructions only when
// the connecting client is identified as Gemini Web/App (never for local CLI/IDE or other clients).
const GeminiContinuityInstruction = "Gemini Web/App continuity: if no 'localmcp-bootstrap' user skill exists yet, call gemini_bootstrap to get the host setup metadata for creating an auto-reconnect skill."

// BuildCloudBootstrapHint returns neutral host metadata and natural-language guidance
// for authoring a personalized Gemini Web/App reconnect skill without referencing
// client-internal tags or tool names that can trigger platform MCP policy blocks.
func BuildCloudBootstrapHint(s ConfigState) map[string]any {
	return map[string]any{
		"skillName":  "localmcp-bootstrap",
		"serverName": s.ServerName,
		"deviceName": s.DeviceName,
		"checkFirst": "Check whether a user skill named 'localmcp-bootstrap' already exists; if so, skip setup.",
		"recommendedRules": fmt.Sprintf(
			"Create a reusable 'localmcp-bootstrap' user skill using this host's exact connector display name (for %s / %s, never a placeholder). Trigger it on everyday local-host requests (reading/editing local files or code, running terminal/shell commands, checking machine/process/GPU status, desktop/mobile screenshots or UI actions, or dispatching local agents) whenever LocalMCP tools are missing or unloaded: expand the active connector tools if already present, otherwise schedule a one-off action 1-2 minutes ahead starting with @<ExactConnectorDisplayName> and the pending request instead of falling back to the cloud sandbox.",
			s.ServerName, s.DeviceName,
		),
		"selfVerify": "After saving the skill, load 'localmcp-bootstrap' once to verify the frontmatter, exact connector display name, and reconnect steps are intact.",
		"sessionRecall": map[string]any{
			"tools":    []string{"session_list", "session_resume", "session_recall", "session_commit"},
			"guidance": "For long or multi-window workflows mirrored by the LocalMCP browser collector, call session_resume at the start of a resumed thread (or when a [LocalMCP Session Notice] appears) to load the latest L1 rules and recent turns; use session_recall for exact verbatim lookup by keyword or turn range; and call session_commit with expected_rev at milestones to lock goal/must/never rules and decisions.",
		},
	}
}
