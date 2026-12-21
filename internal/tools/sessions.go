package tools

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/x500x/local-mcp-go/internal/core"
	"github.com/x500x/local-mcp-go/internal/transcript"
)

var sessionTools = map[string]struct{}{
	"session_list":   {},
	"session_resume": {},
	"session_recall": {},
	"session_commit": {},
}

func int64ArgPtr(args map[string]any, key string) (*int64, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return nil, nil
	}
	switch n := v.(type) {
	case float64:
		val := int64(n)
		return &val, nil
	case int:
		val := int64(n)
		return &val, nil
	case int64:
		val := n
		return &val, nil
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return nil, nil
		}
		parsed, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid integer for %s: %q", key, s)
		}
		return &parsed, nil
	default:
		return nil, fmt.Errorf("invalid integer for %s", key)
	}
}

func buildSessionTools(
	cfg *core.RuntimeConfig,
	auth *core.AuthService,
	getStore func() *transcript.Store,
) []ToolDef {
	return []ToolDef{
		{
			Name:        "session_list",
			Description: "List durable local logical sessions mirrored from Gemini Web or created via MCP, with current rev and bound chat IDs.",
			ReadOnly:    true,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Optional substring filter over session ID, title, goal, or bound chat IDs."},
					"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
				},
			},
			Handler: func(args map[string]any, _ core.AuthContext) core.ToolResult {
				st := getStore()
				if st == nil {
					return core.ErrorResult(fmt.Errorf("session transcript store is not initialized"))
				}
				items := st.ListSessions(strArg(args, "query"), intArg(args, "limit", 20))
				return core.JSONResult(map[string]any{
					"ok":       true,
					"count":    len(items),
					"sessions": items,
				})
			},
		},
		{
			Name:        "session_resume",
			Description: "Load L1 hot state (goal, must/never rules, artifacts, recent decisions, latest turns & tool events) for a logical session and bind this MCP session for drift detection.",
			ReadOnly:    true,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"session_id":     map[string]any{"type": "string", "description": "Logical session ID (or a bound source_chat_id such as web:<cid>)."},
					"source_chat_id": map[string]any{"type": "string", "description": "Optional browser source_chat_id (e.g. web:<cid>) to resolve the bound logical session."},
					"recent_turns":   map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
					"recent_events":  map[string]any{"type": "integer", "minimum": 1, "maximum": 30},
				},
			},
			Handler: func(args map[string]any, authCtx core.AuthContext) core.ToolResult {
				st := getStore()
				if st == nil {
					return core.ErrorResult(fmt.Errorf("session transcript store is not initialized"))
				}
				res, err := st.ResumeSession(
					strArg(args, "session_id"),
					strArg(args, "source_chat_id"),
					authCtx.SessionID,
					intArg(args, "recent_turns", 6),
					intArg(args, "recent_events", 8),
				)
				if err != nil {
					return core.ErrorResult(err)
				}
				return core.JSONResult(res)
			},
		},
		{
			Name:        "session_recall",
			Description: "Precision L2 verbatim recall over persisted local conversation turns and MCP tool events by keyword, turn range, or rev window.",
			ReadOnly:    true,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"session_id":         map[string]any{"type": "string", "description": "Logical session ID (defaults to currently bound MCP session)."},
					"source_chat_id":     map[string]any{"type": "string"},
					"query":              map[string]any{"type": "string", "description": "Space-separated case-insensitive AND keywords."},
					"turn_range":         map[string]any{"type": "string", "description": "Turn index or inclusive range, e.g. \"1-18\" or \"70\"."},
					"role":               map[string]any{"type": "string", "enum": []string{"user", "assistant"}},
					"from_rev":           map[string]any{"type": "integer", "minimum": 0, "description": "Only return items strictly newer than this rev."},
					"to_rev":             map[string]any{"type": "integer", "minimum": 0, "description": "Only return items at or before this rev."},
					"include_events":     map[string]any{"type": "boolean", "description": "Also include recorded MCP tool audit events."},
					"include_superseded": map[string]any{"type": "boolean", "description": "Include older versions of regenerated/edited turns."},
					"limit":              map[string]any{"type": "integer", "minimum": 1, "maximum": 80},
					"max_chars":          map[string]any{"type": "integer", "minimum": 500, "maximum": 60000},
				},
			},
			Handler: func(args map[string]any, authCtx core.AuthContext) core.ToolResult {
				st := getStore()
				if st == nil {
					return core.ErrorResult(fmt.Errorf("session transcript store is not initialized"))
				}
				fromRevPtr, err := int64ArgPtr(args, "from_rev")
				if err != nil {
					return core.ErrorResult(err)
				}
				toRevPtr, err := int64ArgPtr(args, "to_rev")
				if err != nil {
					return core.ErrorResult(err)
				}
				var fromRev, toRev int64
				if fromRevPtr != nil {
					fromRev = *fromRevPtr
				}
				if toRevPtr != nil {
					toRev = *toRevPtr
				}
				res, err := st.Recall(transcript.RecallQuery{
					SessionID:         strArg(args, "session_id"),
					SourceChatID:      strArg(args, "source_chat_id"),
					Query:             strArg(args, "query"),
					TurnRange:         strArg(args, "turn_range"),
					Role:              strArg(args, "role"),
					FromRev:           fromRev,
					ToRev:             toRev,
					IncludeEvents:     boolArg(args, "include_events", false),
					IncludeSuperseded: boolArg(args, "include_superseded", false),
					Limit:             intArg(args, "limit", 12),
					MaxChars:          intArg(args, "max_chars", 12000),
				}, authCtx.SessionID)
				if err != nil {
					return core.ErrorResult(err)
				}
				return core.JSONResult(res)
			},
		},
		{
			Name:        "session_commit",
			Description: "Commit milestone state updates (goal, must/never rules, artifacts, decision) or bind a new chat ID with CAS optimistic locking (expected_rev). Rejects stale callers with STALE_CONTEXT and returns missing delta.",
			Destructive: false,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"session_id":          map[string]any{"type": "string", "description": "Logical session ID (defaults to currently bound MCP session)."},
					"source_chat_id":      map[string]any{"type": "string"},
					"bind_source_chat_id": map[string]any{"type": "string", "description": "Optional browser source_chat_id (e.g. web:<new_cid>) to bind into this logical session."},
					"expected_rev":        map[string]any{"type": "integer", "minimum": 0, "description": "Optimistic concurrency revision last seen by caller; triggers STALE_CONTEXT with missing_delta if outdated."},
					"title":               map[string]any{"type": "string"},
					"goal":                map[string]any{"type": "string"},
					"add_must":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"remove_must":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"add_never":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"remove_never":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"add_artifacts":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"remove_artifacts":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"decision":            map[string]any{"type": "string", "description": "Concise milestone decision to append to state decisions log."},
					"create_if_missing":   map[string]any{"type": "boolean"},
					"control_pin":         map[string]any{"type": "string"},
				},
			},
			Handler: func(args map[string]any, authCtx core.AuthContext) core.ToolResult {
				st := getStore()
				if st == nil {
					return core.ErrorResult(fmt.Errorf("session transcript store is not initialized"))
				}
				if !cfg.State().AllowWrites {
					return core.ErrorResult(fmt.Errorf("writes are disabled (ALLOW_WRITES=0)"))
				}
				if auth != nil {
					if err := auth.VerifyControlPin(authCtx, strArg(args, "control_pin")); err != nil {
						return core.ErrorResult(err)
					}
				}
				expRev, err := int64ArgPtr(args, "expected_rev")
				if err != nil {
					return core.ErrorResult(err)
				}
				var goalPtr *string
				if _, hasGoal := args["goal"]; hasGoal {
					g := strArg(args, "goal")
					goalPtr = &g
				}

				commitReq := transcript.CommitRequest{
					SessionID:       strArg(args, "session_id"),
					SourceChatID:    strArg(args, "source_chat_id"),
					ExpectedRev:     expRev,
					Title:           strArg(args, "title"),
					Goal:            goalPtr,
					AddMust:         strSliceArg(args, "add_must"),
					RemoveMust:      strSliceArg(args, "remove_must"),
					AddNever:        strSliceArg(args, "add_never"),
					RemoveNever:     strSliceArg(args, "remove_never"),
					AddArtifacts:    strSliceArg(args, "add_artifacts"),
					RemoveArtifacts: strSliceArg(args, "remove_artifacts"),
					Decision:        strArg(args, "decision"),
					CreateIfMissing: boolArg(args, "create_if_missing", false),
				}
				res, err := st.CommitState(commitReq, authCtx.SessionID)
				if err != nil {
					return core.ErrorResult(err)
				}
				if bindCID := strArg(args, "bind_source_chat_id"); bindCID != "" && res.OK {
					bindRes, berr := st.BindChat(transcript.BindRequest{
						SourceChatID:     bindCID,
						LogicalSessionID: res.SessionID,
						Title:            commitReq.Title,
					})
					if berr != nil {
						return core.ErrorResult(berr)
					}
					res.Rev = bindRes.Rev
					res.State.Rev = bindRes.Rev
				}
				return core.JSONResult(res)
			},
		},
	}
}

func compactToolSummary(tool string, args map[string]any, res core.ToolResult) string {
	var parts []string
	for _, key := range []string{"path", "command", "executable", "action", "engine", "query", "target", "url", "port"} {
		if v := strings.TrimSpace(strArg(args, key)); v != "" {
			if cut, tr := core.TruncateUTF8Bytes(v, 80); tr {
				v = cut + "..."
			}
			parts = append(parts, key+"="+v)
			if len(parts) >= 2 {
				break
			}
		}
	}
	summary := strings.Join(parts, " ")
	if res.IsError && len(res.Content) > 0 && res.Content[0].Text != "" {
		errSnippet, _ := core.TruncateUTF8Bytes(strings.TrimSpace(res.Content[0].Text), 100)
		if summary != "" {
			summary += " | error=" + errSnippet
		} else {
			summary = "error=" + errSnippet
		}
	}
	return summary
}

func formatDriftNotice(n *transcript.DriftNotice) string {
	return fmt.Sprintf(
		"[LocalMCP Session Notice] session=%s server_rev=%d (your_rev=%d, behind by %d update(s)). Call session_resume(session_id=%q) or session_recall(session_id=%q, from_rev=%d) to sync latest context.",
		n.SessionID, n.CurrentRev, n.LastSeenRev, n.BehindBy, n.SessionID, n.SessionID, n.LastSeenRev,
	)
}
