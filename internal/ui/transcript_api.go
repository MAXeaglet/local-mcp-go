package ui

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/x500x/local-mcp-go/internal/core"
	"github.com/x500x/local-mcp-go/internal/transcript"
)

// SetTranscripts attaches a durable session transcript store to the UI router.
func (u *Router) SetTranscripts(ts *transcript.Store) {
	u.transcripts = ts
}

func (u *Router) transcriptLoopbackOrigin(r *http.Request) string {
	s := u.config.State()
	scheme := "http"
	if s.LocalHTTPS || (r != nil && r.TLS != nil) {
		scheme = "https"
	}
	return fmt.Sprintf("%s://127.0.0.1:%d", scheme, s.Port)
}

func (u *Router) transcriptUserscriptURL(r *http.Request) string {
	return u.transcriptLoopbackOrigin(r) + "/api/transcript/userscript.user.js"
}

func (u *Router) transcriptStatePayload(r *http.Request, query string) map[string]any {
	if u.transcripts == nil {
		return map[string]any{
			"ok":            true,
			"enabled":       false,
			"status":        transcript.StoreStatus{Enabled: false},
			"userscriptUrl": u.transcriptUserscriptURL(r),
			"sessions":      []transcript.SessionSummary{},
		}
	}
	items := u.transcripts.ListSessions(query, 60)
	if items == nil {
		items = []transcript.SessionSummary{}
	}
	return map[string]any{
		"ok":            true,
		"enabled":       true,
		"status":        u.transcripts.Status(true),
		"userscriptUrl": u.transcriptUserscriptURL(r),
		"sessions":      items,
	}
}

func (u *Router) handleTranscriptUIAPI(w http.ResponseWriter, r *http.Request) bool {
	p := r.URL.Path
	if !strings.HasPrefix(p, "/api/ui/transcript/") {
		return false
	}
	if u.transcripts == nil {
		core.SendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "transcript store not initialized"}, nil)
		return true
	}

	switch {
	case r.Method == http.MethodGet && p == "/api/ui/transcript/state":
		query := strings.TrimSpace(r.URL.Query().Get("query"))
		core.SendJSON(w, http.StatusOK, u.transcriptStatePayload(r, query), nil)
		return true

	case r.Method == http.MethodGet && p == "/api/ui/transcript/detail":
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing session id"}, nil)
			return true
		}
		turns := 30
		if raw := strings.TrimSpace(r.URL.Query().Get("turns")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				turns = n
			}
		}
		events := 30
		if raw := strings.TrimSpace(r.URL.Query().Get("events")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				events = n
			}
		}
		detail, err := u.transcripts.GetSessionDetail(id, turns, events)
		if err != nil {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		core.SendJSON(w, http.StatusOK, detail, nil)
		return true

	case r.Method == http.MethodGet && p == "/api/ui/transcript/export":
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing session id"}, nil)
			return true
		}
		fname, md, err := u.transcripts.ExportMarkdown(id)
		if err != nil {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"filename": fname,
			"markdown": md,
		}, nil)
		return true

	case r.Method == http.MethodGet && p == "/api/ui/transcript/userscript":
		origin := u.transcriptLoopbackOrigin(r)
		script := transcript.RenderGeminiUserscript(origin, u.transcripts.IngestToken())
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"filename": "localmcp-gemini-collector.user.js",
			"endpoint": origin,
			"script":   script,
		}, nil)
		return true

	case r.Method == http.MethodPost && p == "/api/ui/transcript/bind":
		var req transcript.BindRequest
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		res, err := u.transcripts.BindChat(req)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		resp := u.transcriptStatePayload(r, "")
		resp["bind"] = res
		resp["savedAt"] = time.Now().Format(time.RFC3339)
		core.SendJSON(w, http.StatusOK, resp, nil)
		return true

	case r.Method == http.MethodPost && p == "/api/ui/transcript/commit":
		var req transcript.CommitRequest
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		res, err := u.transcripts.CommitState(req, "")
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		resp := u.transcriptStatePayload(r, "")
		resp["commit"] = res
		resp["savedAt"] = time.Now().Format(time.RFC3339)
		core.SendJSON(w, http.StatusOK, resp, nil)
		return true

	case r.Method == http.MethodPost && p == "/api/ui/transcript/delete":
		var body struct {
			ID string `json:"id"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		if err := u.transcripts.DeleteSession(body.ID); err != nil {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		resp := u.transcriptStatePayload(r, "")
		resp["deleted"] = strings.TrimSpace(body.ID)
		resp["savedAt"] = time.Now().Format(time.RFC3339)
		core.SendJSON(w, http.StatusOK, resp, nil)
		return true

	case r.Method == http.MethodPost && p == "/api/ui/transcript/rotate-token":
		tok, err := u.transcripts.RotateIngestToken()
		if err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return true
		}
		resp := u.transcriptStatePayload(r, "")
		resp["ingestToken"] = tok
		resp["rotated"] = true
		resp["savedAt"] = time.Now().Format(time.RFC3339)
		core.SendJSON(w, http.StatusOK, resp, nil)
		return true
	}

	return false
}
