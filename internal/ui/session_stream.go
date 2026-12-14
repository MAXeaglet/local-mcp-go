package ui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ssesweb/local-mcp-go/internal/agents"
	"github.com/ssesweb/local-mcp-go/internal/core"
)

// StreamEvent represents a real-time event pushed to SSE and WebSocket clients.
type StreamEvent struct {
	Event string         `json:"event,omitempty"`
	Type  string         `json:"type"`
	Data  map[string]any `json:"data,omitempty"`
}

type streamClient struct {
	id         string
	ch         chan StreamEvent
	sessionKey string
	filePath   string
	lastMtime  int64
	lastSize   int64
}

// StreamHub manages live SSE and WebSocket subscribers, watches subscribed session files
// for real-time updates, and forwards live audit/task events.
type StreamHub struct {
	hub   *agents.Hub
	audit *core.AuditLogger

	mu      sync.RWMutex
	clients map[string]*streamClient
	stopCh  chan struct{}
}

// NewStreamHub creates and starts a live StreamHub.
func NewStreamHub(hub *agents.Hub, audit *core.AuditLogger) *StreamHub {
	sh := &StreamHub{
		hub:     hub,
		audit:   audit,
		clients: make(map[string]*streamClient),
		stopCh:  make(chan struct{}),
	}
	go sh.runAuditForwarder()
	go sh.runSessionWatcher()
	return sh
}

func newStreamClientID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "sc_" + hex.EncodeToString(b[:])
}

// Register adds a new SSE or WebSocket client and returns its ID and event channel.
func (sh *StreamHub) Register(clientID string) (string, chan StreamEvent) {
	if strings.TrimSpace(clientID) == "" {
		clientID = newStreamClientID()
	}
	ch := make(chan StreamEvent, 64)
	sh.mu.Lock()
	sh.clients[clientID] = &streamClient{
		id: clientID,
		ch: ch,
	}
	sh.mu.Unlock()
	return clientID, ch
}

// Unregister removes a disconnected client.
func (sh *StreamHub) Unregister(clientID string) {
	sh.mu.Lock()
	delete(sh.clients, clientID)
	sh.mu.Unlock()
}

// SubscribeSession updates which session a client is actively watching.
// If clientID is empty, it applies to all currently connected clients (for legacy single-client SSE).
func (sh *StreamHub) SubscribeSession(clientID, sessionKey string) bool {
	sessionKey = strings.TrimSpace(sessionKey)
	filePath := ""
	var mtime, size int64
	if sessionKey != "" && sh.hub != nil {
		if detail, ok := sh.hub.SessionIndex().Get(sessionKey, 1); ok && detail.Session.FilePath != "" {
			filePath = detail.Session.FilePath
			if st, err := os.Stat(filePath); err == nil {
				mtime = st.ModTime().UnixNano()
				size = st.Size()
			}
		}
	}

	sh.mu.Lock()
	defer sh.mu.Unlock()
	matched := false
	for id, c := range sh.clients {
		if clientID != "" && id != clientID {
			continue
		}
		c.sessionKey = sessionKey
		c.filePath = filePath
		c.lastMtime = mtime
		c.lastSize = size
		matched = true
	}
	return matched
}

// Broadcast sends an event to all connected clients (non-blocking).
func (sh *StreamHub) Broadcast(ev StreamEvent) {
	sh.mu.RLock()
	targets := make([]*streamClient, 0, len(sh.clients))
	for _, c := range sh.clients {
		targets = append(targets, c)
	}
	sh.mu.RUnlock()

	for _, c := range targets {
		select {
		case c.ch <- ev:
		default:
		}
	}
}

// BroadcastSession notifies clients watching sessionKey (and broadcasts a general sessions_changed signal).
func (sh *StreamHub) BroadcastSession(sessionKey, reason string) {
	ts := time.Now().UnixMilli()
	sh.Broadcast(StreamEvent{
		Event: "session_update",
		Type:  "session_update",
		Data: map[string]any{
			"type":       "session_update",
			"sessionId":  sessionKey,
			"sessionKey": sessionKey,
			"reason":     reason,
			"ts":         ts,
		},
	})
}

func (sh *StreamHub) runAuditForwarder() {
	if sh.audit == nil {
		return
	}
	ch := sh.audit.Subscribe()
	defer sh.audit.Unsubscribe(ch)
	for {
		select {
		case <-sh.stopCh:
			return
		case raw := <-ch:
			var ev map[string]any
			if json.Unmarshal(raw, &ev) != nil {
				continue
			}
			sh.Broadcast(StreamEvent{
				Event: "audit",
				Type:  "audit",
				Data: map[string]any{
					"type":  "audit",
					"event": ev,
					"ts":    time.Now().UnixMilli(),
				},
			})
		}
	}
}

func (sh *StreamHub) runSessionWatcher() {
	ticker := time.NewTicker(800 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-sh.stopCh:
			return
		case <-ticker.C:
			sh.pollWatchedSessions()
		}
	}
}

func (sh *StreamHub) pollWatchedSessions() {
	sh.mu.RLock()
	if len(sh.clients) == 0 {
		sh.mu.RUnlock()
		return
	}
	watched := make([]*streamClient, 0, len(sh.clients))
	for _, c := range sh.clients {
		if c.sessionKey != "" {
			watched = append(watched, c)
		}
	}
	sh.mu.RUnlock()

	if len(watched) == 0 {
		return
	}

	for _, c := range watched {
		sh.mu.RLock()
		fp := c.filePath
		sk := c.sessionKey
		prevMtime := c.lastMtime
		prevSize := c.lastSize
		sh.mu.RUnlock()

		if fp == "" && sk != "" && sh.hub != nil {
			if detail, ok := sh.hub.SessionIndex().Get(sk, 1); ok && detail.Session.FilePath != "" {
				fp = detail.Session.FilePath
				sh.mu.Lock()
				c.filePath = fp
				sh.mu.Unlock()
			}
		}
		if fp == "" {
			continue
		}
		st, err := os.Stat(fp)
		if err != nil {
			continue
		}
		mt := st.ModTime().UnixNano()
		sz := st.Size()
		if mt != prevMtime || sz != prevSize {
			sh.mu.Lock()
			c.lastMtime = mt
			c.lastSize = sz
			sh.mu.Unlock()

			ev := StreamEvent{
				Event: "session_update",
				Type:  "session_update",
				Data: map[string]any{
					"type":       "session_update",
					"sessionId":  sk,
					"sessionKey": sk,
					"size":       sz,
					"mtime":      st.ModTime().UTC().Format(time.RFC3339Nano),
					"ts":         time.Now().UnixMilli(),
				},
			}
			select {
			case c.ch <- ev:
			default:
			}
		}
	}
}
