package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Index caches and queries discovered sessions across all supported local engines.
type Index struct {
	artifactDir string
	homeDir     string

	mu          sync.RWMutex
	refreshMu   sync.Mutex
	cached      []SessionSummary
	cachedAt    time.Time
	refreshing  bool
	customTitle map[string]string
}

// NewIndex creates a new multi-engine Session Index and pre-warms it in background.
func NewIndex(artifactDir string) *Index {
	home, _ := os.UserHomeDir()
	idx := &Index{
		artifactDir: artifactDir,
		homeDir:     home,
		customTitle: make(map[string]string),
	}
	idx.loadCustomTitles()
	if artifactDir != "" {
		LoadPeekCache(filepath.Join(artifactDir, "session-peek-cache.json"))
	}
	go idx.Refresh()
	return idx
}

func (idx *Index) titlesPath() string {
	return filepath.Join(idx.artifactDir, "session-titles.json")
}

func (idx *Index) loadCustomTitles() {
	b, err := os.ReadFile(idx.titlesPath())
	if err != nil {
		return
	}
	var m map[string]string
	if json.Unmarshal(b, &m) == nil {
		idx.customTitle = m
	}
}

// Rename saves a custom display title for a session ID.
func (idx *Index) Rename(sessionKey, title string) error {
	idx.mu.Lock()
	title = strings.TrimSpace(title)
	if title == "" {
		delete(idx.customTitle, sessionKey)
	} else {
		idx.customTitle[sessionKey] = title
	}
	data, err := json.MarshalIndent(idx.customTitle, "", "  ")
	idx.mu.Unlock()
	if err != nil {
		return err
	}
	_ = os.MkdirAll(idx.artifactDir, 0o700)
	return os.WriteFile(idx.titlesPath(), data, 0o600)
}

// Refresh rescans all engine session directories concurrently (serialized via refreshMu to avoid duplicate work).
func (idx *Index) Refresh() []SessionSummary {
	idx.refreshMu.Lock()
	defer idx.refreshMu.Unlock()

	idx.mu.RLock()
	if !idx.cachedAt.IsZero() && time.Since(idx.cachedAt) < 5*time.Second {
		snap := idx.cached
		idx.mu.RUnlock()
		return snap
	}
	idx.mu.RUnlock()

	type scanJob struct {
		fn func() []SessionSummary
	}
	h := idx.homeDir
	jobs := []scanJob{
		{func() []SessionSummary { return scanClaudeSessions(h) }},
		{func() []SessionSummary { return scanCodexSessions(h) }},
		{func() []SessionSummary { return scanOpenCodeSessions(h) }},
		{func() []SessionSummary { return scanGenericDirSessions("dsh", "dsh_cli", filepath.Join(h, ".dsh", "sessions"), false) }},
		{func() []SessionSummary { return scanGenericDirSessions("zcode", "zcode_cli", filepath.Join(h, ".zcode", "sessions"), true) }},
		{func() []SessionSummary { return scanGenericDirSessions("workbuddy", "codebuddy_cli", filepath.Join(h, ".workbuddy", "sessions"), true) }},
		{func() []SessionSummary { return scanGenericDirSessions("codebuddy", "codebuddy_cli", filepath.Join(h, ".codebuddy", "sessions"), true) }},
		{func() []SessionSummary { return scanGenericDirSessions("kimi", "kimi_cli", filepath.Join(h, ".kimi", "sessions"), false) }},
		{func() []SessionSummary { return scanGenericDirSessions("qoder", "qoder_cli", filepath.Join(h, ".qoder", "sessions"), false) }},
		{func() []SessionSummary { return scanGenericDirSessions("gemini", "gemini_cli", filepath.Join(h, ".gemini", "tmp"), false) }},
		{func() []SessionSummary { return scanGenericDirSessions("pi", "pi_rpc", filepath.Join(h, ".pi", "sessions"), true) }},
		{func() []SessionSummary { return scanGenericDirSessions("antigravity", "antigravity", filepath.Join(h, ".gemini", "antigravity", "conversations"), false) }},
		{func() []SessionSummary { return scanGenericDirSessions("accio", "acp", filepath.Join(h, ".accio", "sessions"), false) }},
		{func() []SessionSummary { return scanGenericDirSessions("factory", "acp", filepath.Join(h, ".factory", "sessions"), false) }},
		{func() []SessionSummary { return scanGenericDirSessions("hermes", "acp", filepath.Join(h, ".hermes", "sessions"), false) }},
		{func() []SessionSummary { return scanGenericDirSessions("openclaw", "acp", filepath.Join(h, ".openclaw", "sessions"), false) }},
	}

	var wg sync.WaitGroup
	var outMu sync.Mutex
	all := make([]SessionSummary, 0, 256)
	for _, job := range jobs {
		wg.Add(1)
		go func(fn func() []SessionSummary) {
			defer wg.Done()
			res := fn()
			if len(res) > 0 {
				outMu.Lock()
				all = append(all, res...)
				outMu.Unlock()
			}
		}(job.fn)
	}
	wg.Wait()

	sort.Slice(all, func(i, j int) bool {
		return all[i].UpdatedAtUnixMs > all[j].UpdatedAtUnixMs
	})

	idx.mu.Lock()
	for i := range all {
		if custom, ok := idx.customTitle[all[i].ID]; ok && custom != "" {
			all[i].Title = custom
		}
	}
	idx.cached = all
	idx.cachedAt = time.Now()
	idx.mu.Unlock()
	if idx.artifactDir != "" {
		go SavePeekCache(filepath.Join(idx.artifactDir, "session-peek-cache.json"))
	}
	return all
}

// List returns filtered sessions using stale-while-revalidate caching (30s TTL).
func (idx *Index) List(opts ListOptions) ([]SessionSummary, int) {
	idx.mu.RLock()
	snap := idx.cached
	hasData := !idx.cachedAt.IsZero()
	stale := time.Since(idx.cachedAt) > 30*time.Second
	idx.mu.RUnlock()

	if !hasData {
		snap = idx.Refresh()
	} else if stale {
		idx.mu.Lock()
		if !idx.refreshing {
			idx.refreshing = true
			go func() {
				idx.Refresh()
				idx.mu.Lock()
				idx.refreshing = false
				idx.mu.Unlock()
			}()
		}
		idx.mu.Unlock()
	}

	q := strings.ToLower(strings.TrimSpace(opts.Query))
	eng := strings.ToLower(strings.TrimSpace(opts.Engine))
	proj := strings.ToLower(strings.TrimSpace(opts.Project))

	filtered := make([]SessionSummary, 0, len(snap))
	for _, s := range snap {
		if _, disabled := opts.DisabledEngines[strings.ToLower(s.Engine)]; disabled {
			continue
		}
		if eng != "" && eng != "all" && strings.ToLower(s.Engine) != eng {
			continue
		}
		if proj != "" && !strings.Contains(strings.ToLower(s.Cwd), proj) && !strings.Contains(strings.ToLower(s.Project), proj) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(s.Title + " " + s.Cwd + " " + s.Preview + " " + s.Engine + " " + s.SessionID)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		filtered = append(filtered, s)
	}
	total := len(filtered)
	if opts.Limit > 0 && len(filtered) > opts.Limit {
		filtered = filtered[:opts.Limit]
	}
	return filtered, total
}

// Get finds a session by full ID ("engine:sid") or raw sessionId and returns its detail.
func (idx *Index) Get(id string, limit int) (SessionDetail, bool) {
	list, _ := idx.List(ListOptions{})
	for _, s := range list {
		if s.ID == id || s.SessionID == id {
			return ReadSessionDetail(s, limit), true
		}
	}
	return SessionDetail{}, false
}
