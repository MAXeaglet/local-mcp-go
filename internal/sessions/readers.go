package sessions

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type cachedPeekMeta struct {
	Mtime   int64  `json:"m"`
	Size    int64  `json:"s"`
	Title   string `json:"t,omitempty"`
	Cwd     string `json:"c,omitempty"`
	Preview string `json:"p,omitempty"`
	Model   string `json:"mo,omitempty"`
}

var (
	peekCacheMu    sync.RWMutex
	peekCache      = make(map[string]cachedPeekMeta, 512)
	peekCacheDirty bool
)

// LoadPeekCache hydrates the in-memory file peek cache from disk for instant cold starts.
func LoadPeekCache(cachePath string) {
	b, err := os.ReadFile(cachePath)
	if err != nil {
		return
	}
	var m map[string]cachedPeekMeta
	if json.Unmarshal(b, &m) != nil || len(m) == 0 {
		return
	}
	peekCacheMu.Lock()
	for k, v := range m {
		if _, exists := peekCache[k]; !exists {
			peekCache[k] = v
		}
	}
	peekCacheMu.Unlock()
}

// SavePeekCache persists the in-memory file peek cache to disk if modified.
func SavePeekCache(cachePath string) {
	peekCacheMu.Lock()
	if !peekCacheDirty {
		peekCacheMu.Unlock()
		return
	}
	snap := make(map[string]cachedPeekMeta, len(peekCache))
	for k, v := range peekCache {
		snap[k] = v
	}
	peekCacheDirty = false
	peekCacheMu.Unlock()

	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(cachePath), 0o700)
	tmp := cachePath + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, cachePath)
	}
}

func peekJSONLSessionCached(p string, mtime, size int64) (string, string, string, string) {
	peekCacheMu.RLock()
	if c, ok := peekCache[p]; ok && c.Mtime == mtime && c.Size == size {
		peekCacheMu.RUnlock()
		return c.Title, c.Cwd, c.Preview, c.Model
	}
	peekCacheMu.RUnlock()

	title, cwd, preview, model := peekJSONLSession(p)
	peekCacheMu.Lock()
	peekCache[p] = cachedPeekMeta{
		Mtime:   mtime,
		Size:    size,
		Title:   title,
		Cwd:     cwd,
		Preview: preview,
		Model:   model,
	}
	peekCacheDirty = true
	peekCacheMu.Unlock()
	return title, cwd, preview, model
}

type walkFileItem struct {
	path  string
	name  string
	mtime int64
	mod   time.Time
	size  int64
}

func scanJSONLDirParallel(root string, allowJSON bool, maxItems int, build func(it walkFileItem, title, cwd, preview, model string) SessionSummary) []SessionSummary {
	if _, err := os.Stat(root); err != nil {
		return nil
	}
	items := make([]walkFileItem, 0, 128)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		lower := strings.ToLower(d.Name())
		if !strings.HasSuffix(lower, ".jsonl") && (!allowJSON || !strings.HasSuffix(lower, ".json")) {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() == 0 || info.Size() > 50*1024*1024 {
			return nil
		}
		items = append(items, walkFileItem{
			path:  p,
			name:  d.Name(),
			mtime: info.ModTime().UnixNano(),
			mod:   info.ModTime(),
			size:  info.Size(),
		})
		if maxItems > 0 && len(items) >= maxItems {
			return filepath.SkipAll
		}
		return nil
	})
	if len(items) == 0 {
		return nil
	}
	out := make([]SessionSummary, len(items))
	workers := 8
	if len(items) < workers {
		workers = len(items)
	}
	jobs := make(chan int, len(items))
	for i := range items {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				it := items[idx]
				title, cwd, preview, model := peekJSONLSessionCached(it.path, it.mtime, it.size)
				out[idx] = build(it, title, cwd, preview, model)
			}
		}()
	}
	wg.Wait()
	return out
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func truncateText(s string, maxLen int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "..."
}

func extractTextFromContent(raw any) string {
	switch v := raw.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				if t, _ := m["text"].(string); t != "" {
					parts = append(parts, t)
				} else if c, _ := m["content"].(string); c != "" {
					parts = append(parts, c)
				}
			}
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		if t, _ := v["text"].(string); t != "" {
			return t
		}
		if c, ok := v["content"]; ok {
			return extractTextFromContent(c)
		}
	}
	return ""
}

// scanClaudeSessions reads Claude Code JSONL transcripts under ~/.claude/projects.
func scanClaudeSessions(homeDir string) []SessionSummary {
	root := filepath.Join(homeDir, ".claude", "projects")
	return scanJSONLDirParallel(root, false, 0, func(it walkFileItem, title, cwd, preview, model string) SessionSummary {
		sid := strings.TrimSuffix(it.name, ".jsonl")
		if title == "" {
			title = sid
		}
		return SessionSummary{
			ID:              "claude:" + sid,
			AgentID:         "claude:" + shortID(sid),
			SessionID:       sid,
			Engine:          "claude",
			Title:           truncateText(title, 90),
			Cwd:             cwd,
			Project:         filepath.Base(cwd),
			Status:          "idle",
			SupportsPush:    true,
			Transport:       "claude_cli",
			UpdatedAt:       it.mod.UTC().Format(time.RFC3339),
			Preview:         truncateText(preview, 180),
			Model:           model,
			FilePath:        it.path,
			UpdatedAtUnixMs: it.mod.UnixMilli(),
		}
	})
}

// scanCodexSessions reads Codex JSONL transcripts under ~/.codex/sessions.
func scanCodexSessions(homeDir string) []SessionSummary {
	root := filepath.Join(homeDir, ".codex", "sessions")
	return scanJSONLDirParallel(root, false, 0, func(it walkFileItem, title, cwd, preview, model string) SessionSummary {
		sid := strings.TrimSuffix(it.name, ".jsonl")
		if title == "" {
			title = sid
		}
		return SessionSummary{
			ID:              "codex:" + sid,
			AgentID:         "codex:" + shortID(sid),
			SessionID:       sid,
			Engine:          "codex",
			Title:           truncateText(title, 90),
			Cwd:             cwd,
			Project:         filepath.Base(cwd),
			Status:          "idle",
			SupportsPush:    true,
			ForegroundPush:  true,
			QueueSupported:  true,
			Transport:       "codex_queue",
			UpdatedAt:       it.mod.UTC().Format(time.RFC3339),
			Preview:         truncateText(preview, 180),
			Model:           model,
			FilePath:        it.path,
			UpdatedAtUnixMs: it.mod.UnixMilli(),
		}
	})
}

// scanOpenCodeSessions reads OpenCode sessions from SQLite or JSON storage.
func scanOpenCodeSessions(homeDir string) []SessionSummary {
	var out []SessionSummary
	dbPath := filepath.Join(homeDir, ".local", "share", "opencode", "opencode.db")
	if _, err := os.Stat(dbPath); err == nil {
		if db, err := sql.Open("sqlite", dbPath+"?mode=ro"); err == nil {
			defer db.Close()
			rows, err := db.Query(`SELECT id, title, directory, time_updated FROM session ORDER BY time_updated DESC LIMIT 200`)
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					var id, title, dir string
					var updated int64
					if rows.Scan(&id, &title, &dir, &updated) == nil {
						if title == "" {
							title = id
						}
						ts := time.UnixMilli(updated).UTC()
						if updated < 1e11 {
							ts = time.Unix(updated, 0).UTC()
						}
						out = append(out, SessionSummary{
							ID:              "opencode:" + id,
							AgentID:         "opencode:" + shortID(id),
							SessionID:       id,
							Engine:          "opencode",
							Title:           truncateText(title, 90),
							Cwd:             dir,
							Project:         filepath.Base(dir),
							Status:          "idle",
							SupportsPush:    true,
							QueueSupported:  true,
							Transport:       "opencode_cli",
							UpdatedAt:       ts.Format(time.RFC3339),
							UpdatedAtUnixMs: ts.UnixMilli(),
						})
					}
				}
			}
		}
	}

	jsonRoot := filepath.Join(homeDir, ".local", "share", "opencode", "storage", "session")
	_ = filepath.WalkDir(jsonRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		var doc struct {
			ID        string `json:"id"`
			Title     string `json:"title"`
			Directory string `json:"directory"`
			Time      struct {
				Updated int64 `json:"updated"`
			} `json:"time"`
		}
		if json.Unmarshal(b, &doc) != nil || doc.ID == "" {
			return nil
		}
		info, _ := d.Info()
		ms := doc.Time.Updated
		if ms == 0 && info != nil {
			ms = info.ModTime().UnixMilli()
		}
		title := doc.Title
		if title == "" {
			title = doc.ID
		}
		out = append(out, SessionSummary{
			ID:              "opencode:" + doc.ID,
			AgentID:         "opencode:" + shortID(doc.ID),
			SessionID:       doc.ID,
			Engine:          "opencode",
			Title:           truncateText(title, 90),
			Cwd:             doc.Directory,
			Project:         filepath.Base(doc.Directory),
			Status:          "idle",
			SupportsPush:    true,
			QueueSupported:  true,
			Transport:       "opencode_cli",
			UpdatedAt:       time.UnixMilli(ms).UTC().Format(time.RFC3339),
			FilePath:        p,
			UpdatedAtUnixMs: ms,
		})
		return nil
	})
	return out
}

// scanGenericDirSessions scans JSON/JSONL sessions for DSH, ZCode, WorkBuddy, Gemini, Pi, Accio, Factory, Hermes, OpenClaw, Antigravity.
func scanGenericDirSessions(engine, transport, rootDir string, supportsPush bool) []SessionSummary {
	return scanJSONLDirParallel(rootDir, true, 200, func(it walkFileItem, title, cwd, preview, model string) SessionSummary {
		sid := strings.TrimSuffix(strings.TrimSuffix(it.name, ".jsonl"), ".json")
		if title == "" {
			title = sid
		}
		return SessionSummary{
			ID:              engine + ":" + sid,
			AgentID:         engine + ":" + shortID(sid),
			SessionID:       sid,
			Engine:          engine,
			Title:           truncateText(title, 90),
			Cwd:             cwd,
			Project:         filepath.Base(cwd),
			Status:          "idle",
			SupportsPush:    supportsPush,
			Transport:       transport,
			UpdatedAt:       it.mod.UTC().Format(time.RFC3339),
			Preview:         truncateText(preview, 180),
			Model:           model,
			FilePath:        it.path,
			UpdatedAtUnixMs: it.mod.UnixMilli(),
		}
	})
}

func peekJSONLSession(path string) (title, cwd, preview, model string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 16*1024), 512*1024)
	linesRead := 0
	for scanner.Scan() && linesRead < 40 {
		linesRead++
		rawLine := scanner.Bytes()
		if len(rawLine) == 0 || len(rawLine) > 64*1024 {
			continue
		}
		line := strings.TrimSpace(string(rawLine))
		if line == "" || line[0] != '{' {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		if cwd == "" {
			for _, k := range []string{"cwd", "workingDirectory", "workdir", "projectPath", "directory"} {
				if v, _ := m[k].(string); v != "" {
					cwd = v
					break
				}
			}
			if payload, ok := m["payload"].(map[string]any); ok && cwd == "" {
				if v, _ := payload["cwd"].(string); v != "" {
					cwd = v
				}
			}
		}
		if model == "" {
			if v, _ := m["model"].(string); v != "" {
				model = v
			}
			if msg, ok := m["message"].(map[string]any); ok {
				if v, _ := msg["model"].(string); v != "" {
					model = v
				}
			}
		}
		role, _ := m["role"].(string)
		typ, _ := m["type"].(string)
		var text string
		if msg, ok := m["message"].(map[string]any); ok {
			if r, _ := msg["role"].(string); r != "" {
				role = r
			}
			text = extractTextFromContent(msg["content"])
		} else if payload, ok := m["payload"].(map[string]any); ok {
			if r, _ := payload["role"].(string); r != "" {
				role = r
			}
			text = extractTextFromContent(payload["content"])
		} else {
			text = extractTextFromContent(m["content"])
			if text == "" {
				text, _ = m["text"].(string)
			}
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if title == "" && (role == "user" || typ == "user") {
			title = text
		}
		if role == "assistant" || typ == "assistant" {
			preview = text
		}
		if title != "" && cwd != "" && preview != "" && model != "" {
			break
		}
	}
	return
}

// ReadSessionDetail loads and normalizes messages from a session file.
func ReadSessionDetail(summary SessionSummary, limit int) SessionDetail {
	if limit <= 0 {
		limit = 200
	}
	detail := SessionDetail{
		Session:  summary,
		Messages: make([]MessageTurn, 0),
	}
	if summary.FilePath == "" {
		return detail
	}
	f, err := os.Open(summary.FilePath)
	if err != nil {
		return detail
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	idx := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line[0] != '{' {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		role, _ := m["role"].(string)
		typ, _ := m["type"].(string)
		ts, _ := m["timestamp"].(string)
		model, _ := m["model"].(string)
		var content any
		if msg, ok := m["message"].(map[string]any); ok {
			if r, _ := msg["role"].(string); r != "" {
				role = r
			}
			if md, _ := msg["model"].(string); md != "" {
				model = md
			}
			content = msg["content"]
		} else if payload, ok := m["payload"].(map[string]any); ok {
			if r, _ := payload["role"].(string); r != "" {
				role = r
			}
			content = payload["content"]
		} else {
			content = m["content"]
		}
		if role == "" && (typ == "user" || typ == "assistant") {
			role = typ
		}
		if role != "user" && role != "assistant" && role != "system" {
			continue
		}
		var steps []ToolCallStep
		if arr, ok := content.([]any); ok {
			for _, item := range arr {
				block, ok := item.(map[string]any)
				if !ok {
					continue
				}
				btype, _ := block["type"].(string)
				switch btype {
				case "thinking":
					t, _ := block["thinking"].(string)
					if t != "" {
						steps = append(steps, ToolCallStep{Kind: "thinking", Summary: truncateText(t, 120), Output: t})
					}
				case "tool_use":
					name, _ := block["name"].(string)
					id, _ := block["id"].(string)
					steps = append(steps, ToolCallStep{ID: id, Kind: "tool", Name: name, Input: block["input"], Status: "ok"})
				}
			}
		}
		text := strings.TrimSpace(extractTextFromContent(content))
		if text == "" && len(steps) == 0 {
			continue
		}
		idx++
		id, _ := m["uuid"].(string)
		if id == "" {
			id = summary.SessionID + "-" + string(rune('0'+(idx%10)))
		}
		detail.Messages = append(detail.Messages, MessageTurn{
			ID:        id,
			Role:      role,
			Text:      text,
			Timestamp: ts,
			Model:     model,
			Steps:     steps,
		})
	}
	detail.Total = len(detail.Messages)
	if len(detail.Messages) > limit {
		detail.Messages = detail.Messages[len(detail.Messages)-limit:]
	}
	return detail
}
