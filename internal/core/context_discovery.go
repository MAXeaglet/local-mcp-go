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
				if len(text) > 8000 {
					text = text[:8000] + "\n...(truncated)"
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

// DiscoverSkills scans primary and standard skill directories for SKILL.md files.
func DiscoverSkills(s ConfigState) (primaryDir string, skills []DiscoveredSkill) {
	home, _ := os.UserHomeDir()
	disabledSet := make(map[string]struct{}, len(s.DisabledSkills))
	for _, d := range s.DisabledSkills {
		disabledSet[strings.ToLower(d)] = struct{}{}
	}
	pinnedSet := make(map[string]struct{}, len(s.PinnedSkills))
	for _, p := range s.PinnedSkills {
		pinnedSet[strings.ToLower(p)] = struct{}{}
	}

	var scanDirs []struct {
		source string
		dir    string
	}
	if s.PrimarySkillDir != "" {
		primaryDir = s.PrimarySkillDir
		scanDirs = append(scanDirs, struct{ source, dir string }{"primary", s.PrimarySkillDir})
	}
	for _, entry := range ToolCatalog {
		dir := ResolveCatalogSkillDir(entry, home)
		if primaryDir == "" && entry.IsPrimaryDefault {
			if st, err := os.Stat(dir); err == nil && st.IsDir() {
				primaryDir = dir
			}
		}
		scanDirs = append(scanDirs, struct{ source, dir string }{entry.ID, dir})
	}

	seen := make(map[string]struct{})
	for _, item := range scanDirs {
		entries, err := os.ReadDir(item.dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			skillFile := filepath.Join(item.dir, e.Name(), "SKILL.md")
			b, err := os.ReadFile(skillFile)
			if err != nil {
				continue
			}
			name, desc := parseSkillFrontmatter(string(b))
			if name == "" {
				name = e.Name()
			}
			key := strings.ToLower(name)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			_, isDisabled := disabledSet[key]
			_, isPinned := pinnedSet[key]
			skills = append(skills, DiscoveredSkill{
				Name:        name,
				Description: desc,
				Path:        skillFile,
				Dir:         filepath.Join(item.dir, e.Name()),
				Source:      item.source,
				Disabled:    isDisabled,
				Pinned:      isPinned,
			})
		}
	}
	sort.Slice(skills, func(i, j int) bool {
		if skills[i].Pinned != skills[j].Pinned {
			return skills[i].Pinned
		}
		return strings.ToLower(skills[i].Name) < strings.ToLower(skills[j].Name)
	})
	return primaryDir, skills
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
