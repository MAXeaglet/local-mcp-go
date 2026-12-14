package ui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxAttachmentBytes = 25 * 1024 * 1024 // 25 MiB

// AttachmentRecord tracks an uploaded chat attachment on disk.
type AttachmentRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MimeType  string `json:"mimeType"`
	Size      int64  `json:"size"`
	Path      string `json:"path"`
	SessionID string `json:"sessionId,omitempty"`
	URL       string `json:"url"`
	CreatedAt string `json:"createdAt"`
}

// AttachmentStore manages temporary chat attachments under artifactDir/attachments.
type AttachmentStore struct {
	dir     string
	mu      sync.RWMutex
	records map[string]AttachmentRecord
}

// NewAttachmentStore creates an AttachmentStore under artifactDir.
func NewAttachmentStore(artifactDir string) *AttachmentStore {
	return &AttachmentStore{
		dir:     filepath.Join(artifactDir, "attachments"),
		records: make(map[string]AttachmentRecord),
	}
}

func sanitizeAttachmentName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == ".." {
		return "attachment.bin"
	}
	base = strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return '_'
		}
		return r
	}, base)
	if len(base) > 120 {
		ext := filepath.Ext(base)
		base = base[:120-len(ext)] + ext
	}
	return base
}

func isSafeInlinePreviewMime(mimeType string) bool {
	m := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	if strings.HasPrefix(m, "image/") && m != "image/svg+xml" {
		return true
	}
	if strings.HasPrefix(m, "audio/") || strings.HasPrefix(m, "video/") {
		return true
	}
	return m == "application/pdf" || m == "text/plain"
}

// Save stores raw attachment bytes and returns its metadata record.
func (s *AttachmentStore) Save(sessionID, name, mimeType string, data []byte) (AttachmentRecord, error) {
	if len(data) == 0 {
		return AttachmentRecord{}, fmt.Errorf("missing attachment content")
	}
	if len(data) > maxAttachmentBytes {
		return AttachmentRecord{}, fmt.Errorf("attachment exceeds 25 MB limit")
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return AttachmentRecord{}, err
	}
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	id := "att_" + hex.EncodeToString(buf)

	safeName := sanitizeAttachmentName(name)
	if mimeType == "" || mimeType == "application/octet-stream" {
		if guessed := mime.TypeByExtension(filepath.Ext(safeName)); guessed != "" {
			mimeType = guessed
		} else {
			mimeType = "application/octet-stream"
		}
	}
	dst := filepath.Join(s.dir, id+"_"+safeName)
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return AttachmentRecord{}, err
	}
	rec := AttachmentRecord{
		ID:        id,
		Name:      safeName,
		MimeType:  mimeType,
		Size:      int64(len(data)),
		Path:      dst,
		SessionID: sessionID,
		URL:       "/api/ui/attachments/file?id=" + id,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	s.mu.Lock()
	s.records[id] = rec
	s.mu.Unlock()
	return rec, nil
}

// Get looks up an attachment record by ID.
func (s *AttachmentStore) Get(id string) (AttachmentRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.records[id]
	return rec, ok
}
