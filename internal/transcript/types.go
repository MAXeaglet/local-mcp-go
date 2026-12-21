package transcript

import "time"

// AttachmentMeta stores lightweight metadata about multimodal or canvas attachments
// without bloating the text transcript with raw base64 payloads.
type AttachmentMeta struct {
	Kind      string `json:"kind"` // "image", "canvas", "file", "code"
	Count     int    `json:"count,omitempty"`
	Title     string `json:"title,omitempty"`
	SizeBytes int    `json:"sizeBytes,omitempty"`
}

// TurnInput represents a single captured conversation turn sent by a browser collector.
type TurnInput struct {
	TurnIndex   int              `json:"turn_index"`
	TurnKey     string           `json:"turn_key,omitempty"` // Stable DOM/message identity key when available
	Role        string           `json:"role"`               // "user" | "assistant"
	Text        string           `json:"text"`
	ContentHash string           `json:"content_hash,omitempty"`
	Status      string           `json:"status,omitempty"` // "completed" | "aborted" | "regenerated"
	Attachments []AttachmentMeta `json:"attachments,omitempty"`
}

// SyncRequest is the payload for POST /api/transcript/sync.
type SyncRequest struct {
	Source          string      `json:"source,omitempty"` // e.g. "gemini_web"
	SourceChatID    string      `json:"source_chat_id"`
	LogicalSession  string      `json:"logical_session_id,omitempty"`
	Title           string      `json:"title,omitempty"`
	CapturedAt      string      `json:"captured_at,omitempty"`
	TotalTurnsInDOM int         `json:"total_turns_in_dom,omitempty"`
	PartialDOM      bool        `json:"partial_dom,omitempty"` // True when DOM may be lazy-loaded/windowed (e.g. Sentry sweep or long chat reopen)
	Turns           []TurnInput `json:"turns"`
}

// SyncResponse is returned by POST /api/transcript/sync.
type SyncResponse struct {
	OK               bool   `json:"ok"`
	LogicalSessionID string `json:"logical_session_id"`
	SourceChatID     string `json:"source_chat_id"`
	Rev              int64  `json:"rev"`
	Accepted         int    `json:"accepted"`
	Deduped          int    `json:"deduped"`
	TurnCount        int    `json:"turn_count"`
}

// BindRequest is the payload for POST /api/transcript/bind.
type BindRequest struct {
	SourceChatID     string `json:"source_chat_id"`
	LogicalSessionID string `json:"logical_session_id"`
	Title            string `json:"title,omitempty"`
	CreateIfMissing  bool   `json:"create_if_missing,omitempty"`
}

// BindResponse is returned by POST /api/transcript/bind.
type BindResponse struct {
	OK               bool     `json:"ok"`
	SourceChatID     string   `json:"source_chat_id"`
	LogicalSessionID string   `json:"logical_session_id"`
	Rev              int64    `json:"rev"`
	BoundChats       []string `json:"bound_chats"`
}

// TurnRecord is one append-only JSONL entry in turns.jsonl.
type TurnRecord struct {
	Seq            int64            `json:"seq"`
	Rev            int64            `json:"rev"`
	Timestamp      string           `json:"ts"`
	Source         string           `json:"source,omitempty"`
	SourceChatID   string           `json:"source_chat_id"`
	TurnIndex      int              `json:"turn_index"`
	TurnKey        string           `json:"turn_key,omitempty"`
	Role           string           `json:"role"`
	Text           string           `json:"text"`
	ContentHash    string           `json:"content_hash"`
	SupersedesHash string           `json:"supersedes_hash,omitempty"`
	Status         string           `json:"status,omitempty"`
	Attachments    []AttachmentMeta `json:"attachments,omitempty"`
}

// ToolEventRecord is one append-only JSONL entry in events.jsonl automatically
// captured by the MCP tool registry for bound sessions.
type ToolEventRecord struct {
	Seq        int64  `json:"seq"`
	Rev        int64  `json:"rev"`
	Timestamp  string `json:"ts"`
	Tool       string `json:"tool"`
	OK         bool   `json:"ok"`
	DurationMs int64  `json:"duration_ms"`
	Summary    string `json:"summary,omitempty"`
}

// DecisionEntry is one compact milestone decision committed to hot state.
type DecisionEntry struct {
	Rev       int64  `json:"rev"`
	Timestamp string `json:"ts"`
	Text      string `json:"text"`
}

// SessionState is the compact L1 hot state persisted in state.json (<= ~30 lines equivalent).
type SessionState struct {
	Rev       int64           `json:"rev"`
	UpdatedAt string          `json:"updated_at"`
	Goal      string          `json:"goal,omitempty"`
	Must      []string        `json:"must,omitempty"`
	Never     []string        `json:"never,omitempty"`
	Artifacts []string        `json:"artifacts,omitempty"`
	Decisions []DecisionEntry `json:"decisions,omitempty"`
}

// SessionMeta holds durable metadata for one logical session in meta.json.
type SessionMeta struct {
	ID              string            `json:"id"`
	Title           string            `json:"title,omitempty"`
	Source          string            `json:"source,omitempty"`
	Rev             int64             `json:"rev"`
	CreatedAt       string            `json:"created_at"`
	UpdatedAt       string            `json:"updated_at"`
	BoundChats      []string          `json:"bound_chats"`
	TurnCount       int               `json:"turn_count"`
	LastTurnIndex   int               `json:"last_turn_index"`
	EventCount      int               `json:"event_count"`
	LastUserPreview string            `json:"last_user_preview,omitempty"`
	LatestHashes    map[string]string `json:"latest_hashes,omitempty"`    // key: dedupKey -> contentHash
	KnownHashes     map[string]int    `json:"known_hashes,omitempty"`     // key: sourceChatID|role|contentHash -> turnIndex
	TurnKeyIndices  map[string]int    `json:"turn_key_indices,omitempty"` // key: sourceChatID|c:<container> -> turnIndex
}

// SessionSummary is the compact list entry returned by session_list and GET /api/transcript/sessions.
type SessionSummary struct {
	ID              string   `json:"id"`
	Title           string   `json:"title,omitempty"`
	Source          string   `json:"source,omitempty"`
	Rev             int64    `json:"rev"`
	UpdatedAt       string   `json:"updated_at"`
	BoundChats      []string `json:"bound_chats"`
	TurnCount       int      `json:"turn_count"`
	LastTurnIndex   int      `json:"last_turn_index"`
	EventCount      int      `json:"event_count"`
	Goal            string   `json:"goal,omitempty"`
	LastUserPreview string   `json:"last_user_preview,omitempty"`
}

// ResumeResult is returned by session_resume (L1 hot state + recent turns + recent tool events).
type ResumeResult struct {
	OK           bool              `json:"ok"`
	Session      SessionSummary    `json:"session"`
	State        SessionState      `json:"state"`
	RecentTurns  []TurnRecord      `json:"recent_turns,omitempty"`
	RecentEvents []ToolEventRecord `json:"recent_events,omitempty"`
}

// RecallQuery configures an L2 verbatim recall query against turns.jsonl / events.jsonl.
type RecallQuery struct {
	SessionID         string
	SourceChatID      string
	Query             string
	TurnRange         string // e.g. "1-18", "70", "65-79"
	Role              string // "user" | "assistant" | ""
	FromRev           int64
	ToRev             int64
	IncludeEvents     bool
	IncludeSuperseded bool
	Limit             int
	MaxChars          int
}

// RecallResult is returned by session_recall.
type RecallResult struct {
	OK        bool              `json:"ok"`
	SessionID string            `json:"session_id"`
	Rev       int64             `json:"rev"`
	Total     int               `json:"total_matched"`
	Truncated bool              `json:"truncated"`
	Turns     []TurnRecord      `json:"turns"`
	Events    []ToolEventRecord `json:"events,omitempty"`
}

// CommitRequest updates a logical session's hot state with CAS optimistic locking.
type CommitRequest struct {
	SessionID       string   `json:"session_id"`
	SourceChatID    string   `json:"source_chat_id,omitempty"`
	ExpectedRev     *int64   `json:"expected_rev,omitempty"`
	Title           string   `json:"title,omitempty"`
	Goal            *string  `json:"goal,omitempty"`
	AddMust         []string `json:"add_must,omitempty"`
	RemoveMust      []string `json:"remove_must,omitempty"`
	AddNever        []string `json:"add_never,omitempty"`
	RemoveNever     []string `json:"remove_never,omitempty"`
	AddArtifacts    []string `json:"add_artifacts,omitempty"`
	RemoveArtifacts []string `json:"remove_artifacts,omitempty"`
	Decision        string   `json:"decision,omitempty"`
	CreateIfMissing bool     `json:"create_if_missing,omitempty"`
}

// CommitDelta summarizes changes missed by a stale caller.
type CommitDelta struct {
	FromRev   int64           `json:"from_rev"`
	ToRev     int64           `json:"to_rev"`
	Turns     []TurnRecord    `json:"turns,omitempty"`
	Decisions []DecisionEntry `json:"decisions,omitempty"`
}

// CommitResult is returned by session_commit.
type CommitResult struct {
	OK           bool         `json:"ok"`
	Code         string       `json:"code,omitempty"` // "STALE_CONTEXT" on CAS mismatch
	Message      string       `json:"message,omitempty"`
	SessionID    string       `json:"session_id"`
	Rev          int64        `json:"rev"`
	ExpectedRev  int64        `json:"expected_rev,omitempty"`
	State        SessionState `json:"state"`
	MissingDelta *CommitDelta `json:"missing_delta,omitempty"`
}

// DriftNotice is emitted once when an MCP session falls behind its bound logical session's rev.
type DriftNotice struct {
	SessionID   string `json:"session_id"`
	LastSeenRev int64  `json:"last_seen_rev"`
	CurrentRev  int64  `json:"current_rev"`
	BehindBy    int64  `json:"behind_by"`
}

// StoreStatus exposes diagnostic status for /api/transcript/status.
type StoreStatus struct {
	Enabled      bool   `json:"enabled"`
	StorageDir   string `json:"storage_dir"`
	SessionCount int    `json:"session_count"`
	BindingCount int    `json:"binding_count"`
	IngestToken  string `json:"ingest_token,omitempty"`
}

type indexFile struct {
	Version     int               `json:"version"`
	IngestToken string            `json:"ingest_token"`
	Bindings    map[string]string `json:"bindings"` // source_chat_id -> logical_session_id
	UpdatedAt   string            `json:"updated_at"`
}

type mcpBinding struct {
	LogicalSessionID string
	LastSeenRev      int64
	LastNotifiedRev  int64
	UpdatedAt        time.Time
}
