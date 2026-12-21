package transcript

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/x500x/local-mcp-go/internal/core"
)

const (
	MaxSyncBodyBytes     = 4 * 1024 * 1024
	maxTurnTextBytes     = 256 * 1024
	defaultRecallLimit   = 12
	maxRecallLimit       = 80
	defaultRecallMaxChar = 12000
	maxStateRules        = 30
	maxStateArtifacts    = 30
	maxStateDecisions    = 15
	maxPreviewBytes      = 160
)

var (
	validLogicalIDRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}$`)
	nonIDCharsRe     = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
	inlineDataURIRe  = regexp.MustCompile(`data:([a-zA-Z0-9.+-]+/[a-zA-Z0-9.+-]+);base64,[A-Za-z0-9+/=\s]{256,}`)
)

// Store manages durable logical sessions, sidecar transcripts (turns.jsonl),
// automatic MCP tool event logs (events.jsonl), and L1 hot states (state.json).
type Store struct {
	rootDir string

	mu          sync.RWMutex
	idx         indexFile
	mcpBindings map[string]*mcpBinding // Mcp-Session-Id -> binding state
}

// NewStore initializes a transcript store under filepath.Join(artifactDir, "transcripts").
func NewStore(artifactDir string) *Store {
	base := strings.TrimSpace(artifactDir)
	if base == "" {
		base = filepath.Join(os.TempDir(), "localmcp-artifacts")
	}
	root := filepath.Join(base, "transcripts")
	s := &Store{
		rootDir:     root,
		mcpBindings: make(map[string]*mcpBinding),
	}
	_ = s.ensureLoadedLocked()
	return s
}

func (s *Store) indexPath() string {
	return filepath.Join(s.rootDir, "index.json")
}

func (s *Store) sessionDir(id string) string {
	return filepath.Join(s.rootDir, id)
}

func generateTokenHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp.%d.%s", path, os.Getpid(), generateTokenHex(4))
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func appendJSONLine(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (s *Store) ensureLoadedLocked() error {
	if err := os.MkdirAll(s.rootDir, 0o700); err != nil {
		return err
	}
	if s.idx.Bindings == nil {
		s.idx.Bindings = make(map[string]string)
	}
	b, err := os.ReadFile(s.indexPath())
	if err == nil {
		var loaded indexFile
		if uerr := json.Unmarshal(b, &loaded); uerr == nil {
			if loaded.Bindings == nil {
				loaded.Bindings = make(map[string]string)
			}
			s.idx = loaded
		}
	}
	dirty := false
	if s.idx.Version == 0 {
		s.idx.Version = 1
		dirty = true
	}
	if envTok := strings.TrimSpace(os.Getenv("LOCALMCP_INGEST_TOKEN")); envTok != "" {
		if s.idx.IngestToken != envTok {
			s.idx.IngestToken = envTok
			dirty = true
		}
	} else if strings.TrimSpace(s.idx.IngestToken) == "" {
		s.idx.IngestToken = "lmcp_ing_" + generateTokenHex(24)
		dirty = true
	}
	if dirty {
		return s.saveIndexLocked()
	}
	return nil
}

func (s *Store) saveIndexLocked() error {
	s.idx.UpdatedAt = nowISO()
	b, err := json.MarshalIndent(s.idx, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.indexPath(), b, 0o600)
}

// IngestToken returns the active dedicated write-only ingest token.
func (s *Store) IngestToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if envTok := strings.TrimSpace(os.Getenv("LOCALMCP_INGEST_TOKEN")); envTok != "" {
		return envTok
	}
	return s.idx.IngestToken
}

// ValidateIngestToken verifies a candidate token in constant time.
func (s *Store) ValidateIngestToken(candidate string) bool {
	cand := strings.TrimSpace(candidate)
	expected := strings.TrimSpace(s.IngestToken())
	if cand == "" || expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cand), []byte(expected)) == 1
}

// RotateIngestToken replaces the stored ingest token with a fresh random token.
func (s *Store) RotateIngestToken() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLoadedLocked(); err != nil {
		return "", err
	}
	s.idx.IngestToken = "lmcp_ing_" + generateTokenHex(24)
	if err := s.saveIndexLocked(); err != nil {
		return "", err
	}
	return s.idx.IngestToken, nil
}

// Status returns store diagnostics.
func (s *Store) Status(includeToken bool) StoreStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, _ := os.ReadDir(s.rootDir)
	count := 0
	for _, e := range entries {
		if e.IsDir() && validLogicalIDRe.MatchString(e.Name()) {
			count++
		}
	}
	st := StoreStatus{
		Enabled:      true,
		StorageDir:   s.rootDir,
		SessionCount: count,
		BindingCount: len(s.idx.Bindings),
	}
	if includeToken {
		if envTok := strings.TrimSpace(os.Getenv("LOCALMCP_INGEST_TOKEN")); envTok != "" {
			st.IngestToken = envTok
		} else {
			st.IngestToken = s.idx.IngestToken
		}
	}
	return st
}

// ScrubInlineDataURIs replaces oversized inline base64 data URIs with compact placeholders
// so embedded images/canvases never bloat the text transcript.
func ScrubInlineDataURIs(text string) string {
	if !strings.Contains(text, "data:") || !strings.Contains(text, ";base64,") {
		return text
	}
	return inlineDataURIRe.ReplaceAllStringFunc(text, func(match string) string {
		m := inlineDataURIRe.FindStringSubmatch(match)
		mime := "application/octet-stream"
		if len(m) >= 2 && m[1] != "" {
			mime = m[1]
		}
		approxKB := (len(match) * 3) / (4 * 1024)
		if approxKB < 1 {
			approxKB = 1
		}
		return fmt.Sprintf("[inline-blob:%s ~%dKB]", mime, approxKB)
	})
}

func normalizeRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "user", "human":
		return "user"
	case "assistant", "model", "gemini", "ai":
		return "assistant"
	default:
		return ""
	}
}

func normalizeSourceChatID(raw string) string {
	clean := strings.TrimSpace(raw)
	if len(clean) > 200 {
		clean = clean[:200]
	}
	return clean
}

func deriveLogicalID(sourceChatID string) string {
	base := nonIDCharsRe.ReplaceAllString(strings.TrimSpace(sourceChatID), "_")
	base = strings.Trim(base, "._-")
	if base == "" {
		base = "sess"
	}
	if len(base) > 48 {
		base = base[:48]
	}
	sum := sha256.Sum256([]byte(sourceChatID))
	suffix := hex.EncodeToString(sum[:])[:8]
	id := base + "_" + suffix
	if !validLogicalIDRe.MatchString(id) {
		id = "sess_" + suffix
	}
	return id
}

func validateLogicalID(id string) (string, error) {
	clean := strings.TrimSpace(id)
	if !validLogicalIDRe.MatchString(clean) {
		return "", fmt.Errorf("invalid logical_session_id %q (must match ^[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}$)", id)
	}
	return clean, nil
}

func computeContentHash(role, text string) string {
	h := sha256.New()
	h.Write([]byte(role))
	h.Write([]byte("\x00"))
	h.Write([]byte(text))
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func (s *Store) loadMetaLocked(id string) (*SessionMeta, error) {
	b, err := os.ReadFile(filepath.Join(s.sessionDir(id), "meta.json"))
	if err != nil {
		return nil, err
	}
	var m SessionMeta
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m.LatestHashes == nil {
		m.LatestHashes = make(map[string]string)
	}
	if m.KnownHashes == nil {
		m.KnownHashes = make(map[string]int)
	}
	if m.TurnKeyIndices == nil {
		m.TurnKeyIndices = make(map[string]int)
	}
	return &m, nil
}

func (s *Store) saveMetaLocked(m *SessionMeta) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.sessionDir(m.ID), "meta.json"), b, 0o600)
}

func (s *Store) loadStateLocked(id string) (*SessionState, error) {
	b, err := os.ReadFile(filepath.Join(s.sessionDir(id), "state.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return &SessionState{}, nil
		}
		return nil, err
	}
	var st SessionState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (s *Store) saveStateLocked(id string, st *SessionState) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.sessionDir(id), "state.json"), b, 0o600)
}

func (s *Store) createSessionLocked(id, title, source, sourceChatID string) (*SessionMeta, *SessionState, error) {
	now := nowISO()
	bound := []string{}
	if sourceChatID != "" {
		bound = append(bound, sourceChatID)
	}
	meta := &SessionMeta{
		ID:           id,
		Title:        strings.TrimSpace(title),
		Source:       strings.TrimSpace(source),
		Rev:          0,
		CreatedAt:    now,
		UpdatedAt:    now,
		BoundChats:     bound,
		LatestHashes:   make(map[string]string),
		KnownHashes:    make(map[string]int),
		TurnKeyIndices: make(map[string]int),
	}
	st := &SessionState{
		Rev:       0,
		UpdatedAt: now,
	}
	if err := s.saveMetaLocked(meta); err != nil {
		return nil, nil, err
	}
	if err := s.saveStateLocked(id, st); err != nil {
		return nil, nil, err
	}
	if sourceChatID != "" {
		s.idx.Bindings[sourceChatID] = id
		if err := s.saveIndexLocked(); err != nil {
			return nil, nil, err
		}
	}
	return meta, st, nil
}

func containsString(list []string, target string) bool {
	for _, x := range list {
		if x == target {
			return true
		}
	}
	return false
}

// SyncTurns idempotently ingests turns captured from a browser or external client.
func (s *Store) SyncTurns(req SyncRequest) (*SyncResponse, error) {
	sourceChatID := normalizeSourceChatID(req.SourceChatID)
	if sourceChatID == "" {
		return nil, errors.New("source_chat_id is required")
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "gemini_web"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLoadedLocked(); err != nil {
		return nil, err
	}

	logicalID := ""
	if strings.TrimSpace(req.LogicalSession) != "" {
		var err error
		logicalID, err = validateLogicalID(req.LogicalSession)
		if err != nil {
			return nil, err
		}
	} else if existing, ok := s.idx.Bindings[sourceChatID]; ok && existing != "" {
		logicalID = existing
	} else {
		logicalID = deriveLogicalID(sourceChatID)
	}

	meta, err := s.loadMetaLocked(logicalID)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		meta, _, err = s.createSessionLocked(logicalID, req.Title, source, sourceChatID)
		if err != nil {
			return nil, err
		}
	}

	indexDirty := false
	metaDirty := false
	if s.idx.Bindings[sourceChatID] != logicalID {
		s.idx.Bindings[sourceChatID] = logicalID
		indexDirty = true
	}
	if !containsString(meta.BoundChats, sourceChatID) {
		meta.BoundChats = append(meta.BoundChats, sourceChatID)
		metaDirty = true
	}
	if t := strings.TrimSpace(req.Title); t != "" && t != meta.Title {
		meta.Title = t
		metaDirty = true
	}
	if meta.Source == "" {
		meta.Source = source
		metaDirty = true
	}

	ts := strings.TrimSpace(req.CapturedAt)
	if ts == "" {
		ts = nowISO()
	}

	turnsPath := filepath.Join(s.sessionDir(logicalID), "turns.jsonl")
	accepted := 0
	deduped := 0
	batchTurnIdx := make(map[int]int)

	for _, t := range req.Turns {
		role := normalizeRole(t.Role)
		if role == "" {
			continue
		}
		if t.TurnIndex <= 0 {
			continue
		}
		text := ScrubInlineDataURIs(strings.TrimSpace(t.Text))
		if text == "" && len(t.Attachments) == 0 {
			continue
		}
		if cut, truncated := core.TruncateUTF8Bytes(text, maxTurnTextBytes); truncated {
			text = cut + "\n...(truncated)"
		}
		hash := strings.TrimSpace(t.ContentHash)
		if hash == "" {
			hash = computeContentHash(role, text)
		}

		turnKey := strings.TrimSpace(t.TurnKey)
		if len(turnKey) > 120 {
			turnKey = turnKey[:120]
		}
		contentKey := fmt.Sprintf("%s|%s|%s", sourceChatID, role, hash)

		var (
			dedupKey       string
			durableTurnIdx int
		)

		if turnKey != "" {
			dedupKey = fmt.Sprintf("%s|k:%s", sourceChatID, turnKey)
			if meta.LatestHashes[dedupKey] == hash {
				deduped++
				continue
			}
			containerBase := strings.TrimSuffix(turnKey, ":"+role)
			containerKey := fmt.Sprintf("%s|c:%s", sourceChatID, containerBase)
			if existingIdx := meta.TurnKeyIndices[containerKey]; existingIdx > 0 {
				durableTurnIdx = existingIdx
			} else if pairedIdx := batchTurnIdx[t.TurnIndex]; pairedIdx > 0 {
				durableTurnIdx = pairedIdx
			} else if req.PartialDOM || t.TurnIndex <= meta.LastTurnIndex {
				durableTurnIdx = meta.LastTurnIndex + 1
			} else {
				durableTurnIdx = t.TurnIndex
			}
			meta.TurnKeyIndices[containerKey] = durableTurnIdx
			batchTurnIdx[t.TurnIndex] = durableTurnIdx
		} else if req.PartialDOM {
			// Partial/windowed DOM without a stable DOM ID: dedupe by exact content hash
			// first so lazy-loaded bottom turns NEVER clobber earlier Turn 1..N records.
			if meta.KnownHashes[contentKey] > 0 {
				deduped++
				continue
			}
			shortH := strings.TrimPrefix(hash, "sha256:")
			if len(shortH) > 20 {
				shortH = shortH[:20]
			}
			turnKey = "h:" + role + ":" + shortH
			dedupKey = fmt.Sprintf("%s|k:%s", sourceChatID, turnKey)
			if meta.LatestHashes[dedupKey] == hash {
				deduped++
				continue
			}
			if role == "assistant" && batchTurnIdx[t.TurnIndex] > 0 {
				durableTurnIdx = batchTurnIdx[t.TurnIndex]
			} else if t.TurnIndex > meta.LastTurnIndex {
				durableTurnIdx = t.TurnIndex
			} else {
				durableTurnIdx = meta.LastTurnIndex + 1
			}
			batchTurnIdx[t.TurnIndex] = durableTurnIdx
		} else {
			dedupKey = fmt.Sprintf("%s|%d|%s", sourceChatID, t.TurnIndex, role)
			durableTurnIdx = t.TurnIndex
			if meta.LatestHashes[dedupKey] == hash {
				deduped++
				continue
			}
		}

		prevHash := meta.LatestHashes[dedupKey]
		status := strings.TrimSpace(t.Status)
		if status == "" {
			if prevHash != "" {
				status = "regenerated"
			} else {
				status = "completed"
			}
		}

		meta.Rev++
		meta.TurnCount++
		if durableTurnIdx > meta.LastTurnIndex {
			meta.LastTurnIndex = durableTurnIdx
		}
		rec := TurnRecord{
			Seq:            int64(meta.TurnCount),
			Rev:            meta.Rev,
			Timestamp:      ts,
			Source:         source,
			SourceChatID:   sourceChatID,
			TurnIndex:      durableTurnIdx,
			TurnKey:        turnKey,
			Role:           role,
			Text:           text,
			ContentHash:    hash,
			SupersedesHash: prevHash,
			Status:         status,
			Attachments:    t.Attachments,
		}
		if err := appendJSONLine(turnsPath, rec); err != nil {
			return nil, fmt.Errorf("append turn: %w", err)
		}
		meta.LatestHashes[dedupKey] = hash
		meta.KnownHashes[contentKey] = durableTurnIdx
		if role == "user" && text != "" {
			prev, _ := core.TruncateUTF8Bytes(strings.ReplaceAll(text, "\n", " "), maxPreviewBytes)
			meta.LastUserPreview = prev
		}
		meta.UpdatedAt = nowISO()
		metaDirty = true
		accepted++
	}

	if indexDirty {
		if err := s.saveIndexLocked(); err != nil {
			return nil, err
		}
	}
	if metaDirty {
		if err := s.saveMetaLocked(meta); err != nil {
			return nil, err
		}
	}

	return &SyncResponse{
		OK:               true,
		LogicalSessionID: logicalID,
		SourceChatID:     sourceChatID,
		Rev:              meta.Rev,
		Accepted:         accepted,
		Deduped:          deduped,
		TurnCount:        meta.TurnCount,
	}, nil
}

// BindChat binds (or rebinds) a source chat identifier (e.g. a new Gemini Web URL)
// to a durable logical session so subsequent syncs and recalls share one continuous timeline.
func (s *Store) BindChat(req BindRequest) (*BindResponse, error) {
	sourceChatID := normalizeSourceChatID(req.SourceChatID)
	if sourceChatID == "" {
		return nil, errors.New("source_chat_id is required")
	}
	logicalID, err := validateLogicalID(req.LogicalSessionID)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLoadedLocked(); err != nil {
		return nil, err
	}

	meta, err := s.loadMetaLocked(logicalID)
	if err != nil {
		if os.IsNotExist(err) && req.CreateIfMissing {
			meta, _, err = s.createSessionLocked(logicalID, req.Title, "manual", sourceChatID)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, fmt.Errorf("logical session %q not found", logicalID)
		}
	}

	changed := false
	if s.idx.Bindings[sourceChatID] != logicalID {
		s.idx.Bindings[sourceChatID] = logicalID
		changed = true
	}
	if !containsString(meta.BoundChats, sourceChatID) {
		meta.BoundChats = append(meta.BoundChats, sourceChatID)
		changed = true
	}
	if t := strings.TrimSpace(req.Title); t != "" && meta.Title == "" {
		meta.Title = t
		changed = true
	}
	if changed {
		meta.Rev++
		meta.UpdatedAt = nowISO()
		if err := s.saveMetaLocked(meta); err != nil {
			return nil, err
		}
		if err := s.saveIndexLocked(); err != nil {
			return nil, err
		}
	}

	return &BindResponse{
		OK:               true,
		SourceChatID:     sourceChatID,
		LogicalSessionID: logicalID,
		Rev:              meta.Rev,
		BoundChats:       append([]string(nil), meta.BoundChats...),
	}, nil
}

func (s *Store) resolveLogicalIDLocked(sessionID, sourceChatID, mcpSessionID string) (string, error) {
	if clean := strings.TrimSpace(sessionID); clean != "" {
		if validLogicalIDRe.MatchString(clean) {
			if _, err := os.Stat(filepath.Join(s.sessionDir(clean), "meta.json")); err == nil {
				return clean, nil
			}
		}
		// Allow passing source_chat_id in session_id as a convenience
		if mapped, ok := s.idx.Bindings[clean]; ok && mapped != "" {
			return mapped, nil
		}
		return "", fmt.Errorf("session %q not found", clean)
	}
	if sc := normalizeSourceChatID(sourceChatID); sc != "" {
		if mapped, ok := s.idx.Bindings[sc]; ok && mapped != "" {
			return mapped, nil
		}
		return "", fmt.Errorf("no logical session bound to source_chat_id %q", sc)
	}
	if sid := strings.TrimSpace(mcpSessionID); sid != "" {
		if b, ok := s.mcpBindings[sid]; ok && b.LogicalSessionID != "" {
			return b.LogicalSessionID, nil
		}
	}
	return "", errors.New("session_id or source_chat_id is required (call session_list to find active sessions)")
}

func (s *Store) bindMCPSessionLocked(mcpSessionID, logicalID string, seenRev int64) {
	sid := strings.TrimSpace(mcpSessionID)
	if sid == "" || logicalID == "" {
		return
	}
	s.mcpBindings[sid] = &mcpBinding{
		LogicalSessionID: logicalID,
		LastSeenRev:      seenRev,
		LastNotifiedRev:  seenRev,
		UpdatedAt:        time.Now(),
	}
}

// ListSessions returns summaries of durable logical sessions sorted by UpdatedAt desc.
func (s *Store) ListSessions(query string, limit int) []SessionSummary {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	q := strings.ToLower(strings.TrimSpace(query))

	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.rootDir)
	if err != nil {
		return []SessionSummary{}
	}
	out := make([]SessionSummary, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || !validLogicalIDRe.MatchString(e.Name()) {
			continue
		}
		meta, err := s.loadMetaLocked(e.Name())
		if err != nil {
			continue
		}
		st, _ := s.loadStateLocked(e.Name())
		goal := ""
		if st != nil {
			goal = st.Goal
		}
		if q != "" {
			hay := strings.ToLower(meta.ID + " " + meta.Title + " " + goal + " " + meta.LastUserPreview + " " + strings.Join(meta.BoundChats, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, SessionSummary{
			ID:              meta.ID,
			Title:           meta.Title,
			Source:          meta.Source,
			Rev:             meta.Rev,
			UpdatedAt:       meta.UpdatedAt,
			BoundChats:      append([]string(nil), meta.BoundChats...),
			TurnCount:       meta.TurnCount,
			LastTurnIndex:   meta.LastTurnIndex,
			EventCount:      meta.EventCount,
			Goal:            goal,
			LastUserPreview: meta.LastUserPreview,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func readTurnsJSONL(path string) ([]TurnRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	out := make([]TurnRecord, 0, 32)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec TurnRecord
		if err := json.Unmarshal([]byte(line), &rec); err == nil {
			out = append(out, rec)
		}
	}
	return out, sc.Err()
}

func readEventsJSONL(path string) ([]ToolEventRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	out := make([]ToolEventRecord, 0, 32)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 16*1024), 512*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec ToolEventRecord
		if err := json.Unmarshal([]byte(line), &rec); err == nil {
			out = append(out, rec)
		}
	}
	return out, sc.Err()
}

func turnDedupKey(r TurnRecord) string {
	if r.TurnKey != "" {
		return fmt.Sprintf("%s|k:%s", r.SourceChatID, r.TurnKey)
	}
	return fmt.Sprintf("%s|%d|%s", r.SourceChatID, r.TurnIndex, r.Role)
}

// deduplicateTurns keeps only the latest revision for each logical turn slot
// while preserving original chronological order.
func deduplicateTurns(records []TurnRecord) []TurnRecord {
	latestSeq := make(map[string]int64, len(records))
	for _, r := range records {
		key := turnDedupKey(r)
		if r.Seq >= latestSeq[key] {
			latestSeq[key] = r.Seq
		}
	}
	out := make([]TurnRecord, 0, len(latestSeq))
	for _, r := range records {
		key := turnDedupKey(r)
		if r.Seq == latestSeq[key] {
			out = append(out, r)
		}
	}
	return out
}

// ResumeSession loads L1 hot state + recent turns + recent tool events and binds the MCP session.
func (s *Store) ResumeSession(sessionID, sourceChatID, mcpSessionID string, recentTurns, recentEvents int) (*ResumeResult, error) {
	if recentTurns <= 0 {
		recentTurns = 6
	}
	if recentTurns > 20 {
		recentTurns = 20
	}
	if recentEvents <= 0 {
		recentEvents = 8
	}
	if recentEvents > 30 {
		recentEvents = 30
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLoadedLocked(); err != nil {
		return nil, err
	}
	id, err := s.resolveLogicalIDLocked(sessionID, sourceChatID, mcpSessionID)
	if err != nil {
		return nil, err
	}
	meta, err := s.loadMetaLocked(id)
	if err != nil {
		return nil, err
	}
	st, err := s.loadStateLocked(id)
	if err != nil {
		return nil, err
	}
	turns, err := readTurnsJSONL(filepath.Join(s.sessionDir(id), "turns.jsonl"))
	if err != nil {
		return nil, err
	}
	turns = deduplicateTurns(turns)
	if len(turns) > recentTurns {
		turns = turns[len(turns)-recentTurns:]
	}
	// Keep L1 turns compact
	for i := range turns {
		if cut, tr := core.TruncateUTF8Bytes(turns[i].Text, 1200); tr {
			turns[i].Text = cut + "...(truncated; use session_recall for full text)"
		}
	}

	events, err := readEventsJSONL(filepath.Join(s.sessionDir(id), "events.jsonl"))
	if err != nil {
		return nil, err
	}
	if len(events) > recentEvents {
		events = events[len(events)-recentEvents:]
	}

	s.bindMCPSessionLocked(mcpSessionID, id, meta.Rev)

	return &ResumeResult{
		OK: true,
		Session: SessionSummary{
			ID:              meta.ID,
			Title:           meta.Title,
			Source:          meta.Source,
			Rev:             meta.Rev,
			UpdatedAt:       meta.UpdatedAt,
			BoundChats:      append([]string(nil), meta.BoundChats...),
			TurnCount:       meta.TurnCount,
			LastTurnIndex:   meta.LastTurnIndex,
			EventCount:      meta.EventCount,
			Goal:            st.Goal,
			LastUserPreview: meta.LastUserPreview,
		},
		State:        *st,
		RecentTurns:  turns,
		RecentEvents: events,
	}, nil
}

func parseTurnRange(raw string) (minIdx, maxIdx int, active bool, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, false, nil
	}
	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		a, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		b, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil || a <= 0 || b < a {
			return 0, 0, false, fmt.Errorf("invalid turn_range %q (expected e.g. \"1-18\" or \"70\")", raw)
		}
		return a, b, true, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, 0, false, fmt.Errorf("invalid turn_range %q", raw)
	}
	return n, n, true, nil
}

// Recall performs precision L2 verbatim retrieval over turns.jsonl and optionally events.jsonl.
func (s *Store) Recall(q RecallQuery, mcpSessionID string) (*RecallResult, error) {
	if q.Limit <= 0 {
		q.Limit = defaultRecallLimit
	}
	if q.Limit > maxRecallLimit {
		q.Limit = maxRecallLimit
	}
	if q.MaxChars <= 0 {
		q.MaxChars = defaultRecallMaxChar
	}
	if q.MaxChars > 60000 {
		q.MaxChars = 60000
	}
	minTurn, maxTurn, hasTurnRange, err := parseTurnRange(q.TurnRange)
	if err != nil {
		return nil, err
	}
	roleFilter := ""
	if strings.TrimSpace(q.Role) != "" {
		roleFilter = normalizeRole(q.Role)
		if roleFilter == "" {
			return nil, fmt.Errorf("invalid role %q (expected user or assistant)", q.Role)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLoadedLocked(); err != nil {
		return nil, err
	}
	id, err := s.resolveLogicalIDLocked(q.SessionID, q.SourceChatID, mcpSessionID)
	if err != nil {
		return nil, err
	}
	meta, err := s.loadMetaLocked(id)
	if err != nil {
		return nil, err
	}

	rawTurns, err := readTurnsJSONL(filepath.Join(s.sessionDir(id), "turns.jsonl"))
	if err != nil {
		return nil, err
	}
	candidates := rawTurns
	if !q.IncludeSuperseded {
		candidates = deduplicateTurns(rawTurns)
	}

	terms := strings.Fields(strings.ToLower(strings.TrimSpace(q.Query)))
	matched := make([]TurnRecord, 0, len(candidates))
	for _, r := range candidates {
		if hasTurnRange && (r.TurnIndex < minTurn || r.TurnIndex > maxTurn) {
			continue
		}
		if roleFilter != "" && r.Role != roleFilter {
			continue
		}
		if q.FromRev > 0 && r.Rev <= q.FromRev {
			continue
		}
		if q.ToRev > 0 && r.Rev > q.ToRev {
			continue
		}
		if len(terms) > 0 {
			low := strings.ToLower(r.Text)
			ok := true
			for _, term := range terms {
				if !strings.Contains(low, term) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		matched = append(matched, r)
	}

	totalMatched := len(matched)
	truncated := false
	// If no explicit turn_range/from_rev and more than Limit matches, prefer the most recent matches.
	if len(matched) > q.Limit {
		truncated = true
		if hasTurnRange || q.FromRev > 0 {
			matched = matched[:q.Limit]
		} else {
			matched = matched[len(matched)-q.Limit:]
		}
	}

	// Enforce total character budget cleanly
	budget := q.MaxChars
	outTurns := make([]TurnRecord, 0, len(matched))
	for _, r := range matched {
		if budget <= 0 {
			truncated = true
			break
		}
		if len(r.Text) > budget {
			cut, _ := core.TruncateUTF8Bytes(r.Text, budget)
			r.Text = cut + "...(truncated)"
			truncated = true
			budget = 0
		} else {
			budget -= len(r.Text)
		}
		outTurns = append(outTurns, r)
	}

	var outEvents []ToolEventRecord
	if q.IncludeEvents {
		evts, err := readEventsJSONL(filepath.Join(s.sessionDir(id), "events.jsonl"))
		if err != nil {
			return nil, err
		}
		for _, e := range evts {
			if q.FromRev > 0 && e.Rev <= q.FromRev {
				continue
			}
			if q.ToRev > 0 && e.Rev > q.ToRev {
				continue
			}
			if len(terms) > 0 {
				low := strings.ToLower(e.Tool + " " + e.Summary)
				ok := true
				for _, term := range terms {
					if !strings.Contains(low, term) {
						ok = false
						break
					}
				}
				if !ok {
					continue
				}
			}
			outEvents = append(outEvents, e)
		}
		if len(outEvents) > 30 {
			outEvents = outEvents[len(outEvents)-30:]
			truncated = true
		}
	}

	// Updating seenRev when the caller recalled up to current head clears drift notices.
	if q.ToRev == 0 || q.ToRev >= meta.Rev {
		s.bindMCPSessionLocked(mcpSessionID, id, meta.Rev)
	}

	return &RecallResult{
		OK:        true,
		SessionID: id,
		Rev:       meta.Rev,
		Total:     totalMatched,
		Truncated: truncated,
		Turns:     outTurns,
		Events:    outEvents,
	}, nil
}

func patchStringList(orig, add, remove []string, maxLen int) []string {
	rmSet := make(map[string]struct{}, len(remove))
	for _, r := range remove {
		if c := strings.TrimSpace(r); c != "" {
			rmSet[strings.ToLower(c)] = struct{}{}
		}
	}
	seen := make(map[string]struct{}, len(orig)+len(add))
	out := make([]string, 0, len(orig)+len(add))
	for _, item := range orig {
		c := strings.TrimSpace(item)
		if c == "" {
			continue
		}
		low := strings.ToLower(c)
		if _, rm := rmSet[low]; rm {
			continue
		}
		if _, dup := seen[low]; dup {
			continue
		}
		seen[low] = struct{}{}
		out = append(out, c)
	}
	for _, item := range add {
		c := strings.TrimSpace(item)
		if c == "" {
			continue
		}
		low := strings.ToLower(c)
		if _, rm := rmSet[low]; rm {
			continue
		}
		if _, dup := seen[low]; dup {
			continue
		}
		seen[low] = struct{}{}
		out = append(out, c)
	}
	if maxLen > 0 && len(out) > maxLen {
		out = out[len(out)-maxLen:]
	}
	return out
}

// CommitState applies a hot-state update with optimistic concurrency control (expected_rev).
// When expected_rev mismatches the server's current rev, CommitState refuses the mutation
// and returns STALE_CONTEXT along with the exact missing turns & decisions since expected_rev.
func (s *Store) CommitState(req CommitRequest, mcpSessionID string) (*CommitResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLoadedLocked(); err != nil {
		return nil, err
	}

	var (
		id   string
		meta *SessionMeta
		st   *SessionState
		err  error
	)

	id, err = s.resolveLogicalIDLocked(req.SessionID, req.SourceChatID, mcpSessionID)
	if err != nil {
		if req.CreateIfMissing && strings.TrimSpace(req.SessionID) != "" {
			id, err = validateLogicalID(req.SessionID)
			if err != nil {
				return nil, err
			}
			meta, st, err = s.createSessionLocked(id, req.Title, "mcp", normalizeSourceChatID(req.SourceChatID))
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else {
		meta, err = s.loadMetaLocked(id)
		if err != nil {
			return nil, err
		}
		st, err = s.loadStateLocked(id)
		if err != nil {
			return nil, err
		}
	}

	if req.ExpectedRev != nil && *req.ExpectedRev != meta.Rev {
		expected := *req.ExpectedRev
		allTurns, _ := readTurnsJSONL(filepath.Join(s.sessionDir(id), "turns.jsonl"))
		deduped := deduplicateTurns(allTurns)
		deltaTurns := make([]TurnRecord, 0, 8)
		for _, tr := range deduped {
			if tr.Rev > expected {
				if cut, cutFlag := core.TruncateUTF8Bytes(tr.Text, 800); cutFlag {
					tr.Text = cut + "..."
				}
				deltaTurns = append(deltaTurns, tr)
			}
		}
		if len(deltaTurns) > 10 {
			deltaTurns = deltaTurns[len(deltaTurns)-10:]
		}
		deltaDecisions := make([]DecisionEntry, 0, len(st.Decisions))
		for _, d := range st.Decisions {
			if d.Rev > expected {
				deltaDecisions = append(deltaDecisions, d)
			}
		}
		return &CommitResult{
			OK:          false,
			Code:        "STALE_CONTEXT",
			Message:     fmt.Sprintf("Context rev mismatch: caller expected rev=%d, server is at rev=%d. Review missing_delta and state, then retry with expected_rev=%d.", expected, meta.Rev, meta.Rev),
			SessionID:   id,
			Rev:         meta.Rev,
			ExpectedRev: expected,
			State:       *st,
			MissingDelta: &CommitDelta{
				FromRev:   expected,
				ToRev:     meta.Rev,
				Turns:     deltaTurns,
				Decisions: deltaDecisions,
			},
		}, nil
	}

	now := nowISO()
	meta.Rev++
	meta.UpdatedAt = now
	if t := strings.TrimSpace(req.Title); t != "" {
		meta.Title = t
	}
	if req.Goal != nil {
		st.Goal = strings.TrimSpace(*req.Goal)
	}
	if len(req.AddMust) > 0 || len(req.RemoveMust) > 0 {
		st.Must = patchStringList(st.Must, req.AddMust, req.RemoveMust, maxStateRules)
	}
	if len(req.AddNever) > 0 || len(req.RemoveNever) > 0 {
		st.Never = patchStringList(st.Never, req.AddNever, req.RemoveNever, maxStateRules)
	}
	if len(req.AddArtifacts) > 0 || len(req.RemoveArtifacts) > 0 {
		st.Artifacts = patchStringList(st.Artifacts, req.AddArtifacts, req.RemoveArtifacts, maxStateArtifacts)
	}
	if dec := strings.TrimSpace(req.Decision); dec != "" {
		st.Decisions = append(st.Decisions, DecisionEntry{
			Rev:       meta.Rev,
			Timestamp: now,
			Text:      dec,
		})
		if len(st.Decisions) > maxStateDecisions {
			st.Decisions = st.Decisions[len(st.Decisions)-maxStateDecisions:]
		}
	}
	st.Rev = meta.Rev
	st.UpdatedAt = now

	if err := s.saveStateLocked(id, st); err != nil {
		return nil, err
	}
	if err := s.saveMetaLocked(meta); err != nil {
		return nil, err
	}
	s.bindMCPSessionLocked(mcpSessionID, id, meta.Rev)

	return &CommitResult{
		OK:        true,
		SessionID: id,
		Rev:       meta.Rev,
		State:     *st,
	}, nil
}

// RecordToolEvent logs an MCP tool execution into the bound logical session's events.jsonl.
// It intentionally does NOT bump rev so ordinary tool chains never trigger false stale warnings.
func (s *Store) RecordToolEvent(mcpSessionID, toolName string, ok bool, durationMs int64, summary string) {
	sid := strings.TrimSpace(mcpSessionID)
	if sid == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	binding, exists := s.mcpBindings[sid]
	if !exists || binding.LogicalSessionID == "" {
		return
	}
	meta, err := s.loadMetaLocked(binding.LogicalSessionID)
	if err != nil {
		return
	}
	meta.EventCount++
	if cut, tr := core.TruncateUTF8Bytes(strings.TrimSpace(summary), 240); tr {
		summary = cut + "..."
	}
	rec := ToolEventRecord{
		Seq:        int64(meta.EventCount),
		Rev:        meta.Rev,
		Timestamp:  nowISO(),
		Tool:       toolName,
		OK:         ok,
		DurationMs: durationMs,
		Summary:    summary,
	}
	if err := appendJSONLine(filepath.Join(s.sessionDir(meta.ID), "events.jsonl"), rec); err == nil {
		_ = s.saveMetaLocked(meta)
	}
}

// CheckSessionDrift checks whether the logical session bound to mcpSessionID has advanced
// beyond what this MCP session last observed. Returns nil when up-to-date or already notified
// for the current rev (zero noise during normal operation).
func (s *Store) CheckSessionDrift(mcpSessionID string) *DriftNotice {
	sid := strings.TrimSpace(mcpSessionID)
	if sid == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	binding, exists := s.mcpBindings[sid]
	if !exists || binding.LogicalSessionID == "" {
		return nil
	}
	meta, err := s.loadMetaLocked(binding.LogicalSessionID)
	if err != nil {
		return nil
	}
	if meta.Rev <= binding.LastSeenRev || meta.Rev <= binding.LastNotifiedRev {
		return nil
	}
	notice := &DriftNotice{
		SessionID:   meta.ID,
		LastSeenRev: binding.LastSeenRev,
		CurrentRev:  meta.Rev,
		BehindBy:    meta.Rev - binding.LastSeenRev,
	}
	binding.LastNotifiedRev = meta.Rev
	return notice
}

// GetSessionDetail returns a read-only snapshot of a logical session's metadata, L1 state,
// deduplicated recent turns, and recent MCP tool events for inspection in /admin or CLI
// without binding or mutating any active MCP session state.
func (s *Store) GetSessionDetail(id string, recentTurns, recentEvents int) (*ResumeResult, error) {
	if recentTurns <= 0 {
		recentTurns = 20
	}
	if recentTurns > 100 {
		recentTurns = 100
	}
	if recentEvents <= 0 {
		recentEvents = 30
	}
	if recentEvents > 100 {
		recentEvents = 100
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	resolved, err := s.resolveLogicalIDLocked(id, "", "")
	if err != nil {
		return nil, err
	}
	meta, err := s.loadMetaLocked(resolved)
	if err != nil {
		return nil, err
	}
	st, err := s.loadStateLocked(resolved)
	if err != nil {
		return nil, err
	}
	turns, err := readTurnsJSONL(filepath.Join(s.sessionDir(resolved), "turns.jsonl"))
	if err != nil {
		return nil, err
	}
	turns = deduplicateTurns(turns)
	if len(turns) > recentTurns {
		turns = turns[len(turns)-recentTurns:]
	}
	for i := range turns {
		if cut, tr := core.TruncateUTF8Bytes(turns[i].Text, 4000); tr {
			turns[i].Text = cut + "...(truncated; export Markdown for full verbatim text)"
		}
	}
	if turns == nil {
		turns = []TurnRecord{}
	}

	events, err := readEventsJSONL(filepath.Join(s.sessionDir(resolved), "events.jsonl"))
	if err != nil {
		return nil, err
	}
	if len(events) > recentEvents {
		events = events[len(events)-recentEvents:]
	}
	if events == nil {
		events = []ToolEventRecord{}
	}

	return &ResumeResult{
		OK: true,
		Session: SessionSummary{
			ID:              meta.ID,
			Title:           meta.Title,
			Source:          meta.Source,
			Rev:             meta.Rev,
			UpdatedAt:       meta.UpdatedAt,
			BoundChats:      append([]string(nil), meta.BoundChats...),
			TurnCount:       meta.TurnCount,
			LastTurnIndex:   meta.LastTurnIndex,
			EventCount:      meta.EventCount,
			Goal:            st.Goal,
			LastUserPreview: meta.LastUserPreview,
		},
		State:        *st,
		RecentTurns:  turns,
		RecentEvents: events,
	}, nil
}

// ExportMarkdown renders a logical session's metadata, L1 hot state, deduplicated verbatim
// transcript turns, and MCP tool events into a clean Markdown document.
func (s *Store) ExportMarkdown(id string) (filename string, markdown string, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	resolved, err := s.resolveLogicalIDLocked(id, "", "")
	if err != nil {
		return "", "", err
	}
	meta, err := s.loadMetaLocked(resolved)
	if err != nil {
		return "", "", err
	}
	st, err := s.loadStateLocked(resolved)
	if err != nil {
		return "", "", err
	}
	turns, err := readTurnsJSONL(filepath.Join(s.sessionDir(resolved), "turns.jsonl"))
	if err != nil {
		return "", "", err
	}
	turns = deduplicateTurns(turns)
	events, err := readEventsJSONL(filepath.Join(s.sessionDir(resolved), "events.jsonl"))
	if err != nil {
		return "", "", err
	}

	var sb strings.Builder
	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = meta.ID
	}
	sb.WriteString("# " + title + "\n\n")
	sb.WriteString("- **Session ID**: `" + meta.ID + "`\n")
	if meta.Source != "" {
		sb.WriteString("- **Source**: `" + meta.Source + "`\n")
	}
	sb.WriteString(fmt.Sprintf("- **Revision**: `r%d` · **Turns**: %d · **Tool Events**: %d\n", meta.Rev, len(turns), len(events)))
	if meta.CreatedAt != "" {
		sb.WriteString("- **Created**: " + meta.CreatedAt + "\n")
	}
	if meta.UpdatedAt != "" {
		sb.WriteString("- **Updated**: " + meta.UpdatedAt + "\n")
	}
	if len(meta.BoundChats) > 0 {
		sb.WriteString("- **Bound Chats**: `" + strings.Join(meta.BoundChats, "`, `") + "`\n")
	}
	sb.WriteString("\n")

	if st.Goal != "" || len(st.Must) > 0 || len(st.Never) > 0 || len(st.Artifacts) > 0 || len(st.Decisions) > 0 {
		sb.WriteString("## Active State (L1)\n\n")
		if st.Goal != "" {
			sb.WriteString("### Goal\n\n" + st.Goal + "\n\n")
		}
		if len(st.Must) > 0 {
			sb.WriteString("### Must\n\n")
			for _, item := range st.Must {
				sb.WriteString("- " + item + "\n")
			}
			sb.WriteString("\n")
		}
		if len(st.Never) > 0 {
			sb.WriteString("### Never\n\n")
			for _, item := range st.Never {
				sb.WriteString("- " + item + "\n")
			}
			sb.WriteString("\n")
		}
		if len(st.Artifacts) > 0 {
			sb.WriteString("### Artifacts\n\n")
			for _, item := range st.Artifacts {
				sb.WriteString("- `" + item + "`\n")
			}
			sb.WriteString("\n")
		}
		if len(st.Decisions) > 0 {
			sb.WriteString("### Decisions\n\n")
			for _, d := range st.Decisions {
				sb.WriteString(fmt.Sprintf("- `[r%d %s]` %s\n", d.Rev, d.Timestamp, d.Text))
			}
			sb.WriteString("\n")
		}
	}

	sb.WriteString("## Transcript\n\n")
	if len(turns) == 0 {
		sb.WriteString("_No turns recorded yet._\n\n")
	} else {
		for _, tr := range turns {
			roleLabel := "User"
			if tr.Role == "assistant" {
				roleLabel = "Assistant"
			}
			sb.WriteString(fmt.Sprintf("### Turn %d · %s (`r%d` · %s)\n\n", tr.TurnIndex, roleLabel, tr.Rev, tr.Timestamp))
			if len(tr.Attachments) > 0 {
				parts := make([]string, 0, len(tr.Attachments))
				for _, att := range tr.Attachments {
					parts = append(parts, fmt.Sprintf("%s×%d", att.Kind, att.Count))
				}
				sb.WriteString("_Attachments: " + strings.Join(parts, ", ") + "_\n\n")
			}
			if tr.Text != "" {
				sb.WriteString(tr.Text + "\n\n")
			}
		}
	}

	if len(events) > 0 {
		sb.WriteString("## MCP Tool Events\n\n")
		sb.WriteString("| Time | Rev | Tool | Status | Duration | Summary |\n")
		sb.WriteString("| :--- | :--- | :--- | :--- | ---: | :--- |\n")
		for _, ev := range events {
			stLabel := "OK"
			if !ev.OK {
				stLabel = "ERR"
			}
			sum := strings.ReplaceAll(strings.ReplaceAll(ev.Summary, "\n", " "), "|", "\\|")
			sb.WriteString(fmt.Sprintf("| %s | r%d | `%s` | %s | %d ms | %s |\n", ev.Timestamp, ev.Rev, ev.Tool, stLabel, ev.DurationMs, sum))
		}
		sb.WriteString("\n")
	}

	return resolved + ".md", sb.String(), nil
}

// DeleteSession permanently removes a logical session directory, cleans any source_chat_id
// bindings pointing to it in index.json, and clears matching live MCP session bindings.
func (s *Store) DeleteSession(id string) error {
	cleanID, err := validateLogicalID(id)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLoadedLocked(); err != nil {
		return err
	}

	dir := s.sessionDir(cleanID)
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("session %q not found", cleanID)
		}
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove session directory: %w", err)
	}

	indexDirty := false
	for chatID, targetID := range s.idx.Bindings {
		if targetID == cleanID {
			delete(s.idx.Bindings, chatID)
			indexDirty = true
		}
	}
	if indexDirty {
		if err := s.saveIndexLocked(); err != nil {
			return err
		}
	}
	for mcpSID, binding := range s.mcpBindings {
		if binding != nil && binding.LogicalSessionID == cleanID {
			delete(s.mcpBindings, mcpSID)
		}
	}
	return nil
}
