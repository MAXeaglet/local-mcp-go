package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/x500x/local-mcp-go/internal/core"
	"github.com/x500x/local-mcp-go/internal/transcript"
)

func isAllowedTranscriptOrigin(origin string) bool {
	o := strings.TrimSpace(origin)
	if o == "" {
		return false
	}
	low := strings.ToLower(o)
	if low == "https://gemini.google.com" ||
		strings.HasPrefix(low, "chrome-extension://") ||
		strings.HasPrefix(low, "moz-extension://") {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func transcriptCORSHeaders(r *http.Request) map[string]string {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if !isAllowedTranscriptOrigin(origin) {
		return nil
	}
	return map[string]string{
		"Access-Control-Allow-Origin":          origin,
		"Vary":                                 "Origin",
		"Access-Control-Allow-Methods":         "GET, POST, OPTIONS",
		"Access-Control-Allow-Headers":         "Content-Type, Authorization, X-LocalMCP-Ingest-Token, X-Local-MCP-Key, X-Secret-Key",
		"Access-Control-Allow-Private-Network": "true",
	}
}

func (s *Server) extractIngestToken(r *http.Request) string {
	if tok := strings.TrimSpace(r.Header.Get("X-LocalMCP-Ingest-Token")); tok != "" {
		return tok
	}
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); len(authz) > 7 && strings.EqualFold(authz[:7], "Bearer ") {
		return strings.TrimSpace(authz[7:])
	}
	return strings.TrimSpace(r.URL.Query().Get("ingest_token"))
}

func (s *Server) hasTranscriptIngestAuth(r *http.Request) bool {
	if s.Transcripts != nil && s.Transcripts.ValidateIngestToken(s.extractIngestToken(r)) {
		return true
	}
	if s.Auth.HasValidSecretKey(r) {
		return true
	}
	if ok, _ := s.Auth.VerifyUISessionCookie(r); ok {
		return true
	}
	return false
}

func (s *Server) hasTranscriptAdminAuth(r *http.Request) bool {
	if s.Auth.HasValidSecretKey(r) {
		return true
	}
	if ok, _ := s.Auth.VerifyUISessionCookie(r); ok {
		return true
	}
	return s.Auth.IsTrustedDirectLoopback(r)
}

func (s *Server) handleTranscriptAPI(w http.ResponseWriter, r *http.Request) {
	// Strict loopback-only guard: never expose browser transcript ingest over public tunnels.
	if !s.Auth.IsDirectLoopback(r) || !s.Auth.IsLoopbackHostHeader(r) {
		core.SendJSON(w, http.StatusForbidden, map[string]any{
			"ok":    false,
			"error": "Transcript endpoints are restricted to direct loopback access only.",
		}, nil)
		return
	}

	cors := transcriptCORSHeaders(r)
	if r.Method == http.MethodOptions {
		for k, v := range cors {
			w.Header().Set(k, v)
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if s.Transcripts == nil {
		core.SendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "Transcript store unavailable"}, cors)
		return
	}

	p := r.URL.Path
	switch {
	case r.Method == http.MethodPost && p == "/api/transcript/sync":
		if !s.hasTranscriptIngestAuth(r) {
			core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Valid X-LocalMCP-Ingest-Token is required."}, cors)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, transcript.MaxSyncBodyBytes+1))
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Failed to read body"}, cors)
			return
		}
		if len(body) > transcript.MaxSyncBodyBytes {
			core.SendJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "Payload too large"}, cors)
			return
		}
		var req transcript.SyncRequest
		if err := json.Unmarshal(body, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid JSON payload"}, cors)
			return
		}
		res, err := s.Transcripts.SyncTurns(req)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, cors)
			return
		}
		core.SendJSON(w, http.StatusOK, res, cors)

	case r.Method == http.MethodPost && p == "/api/transcript/bind":
		if !s.hasTranscriptIngestAuth(r) {
			core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Valid X-LocalMCP-Ingest-Token is required."}, cors)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 64*1024))
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Failed to read body"}, cors)
			return
		}
		var req transcript.BindRequest
		if err := json.Unmarshal(body, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid JSON payload"}, cors)
			return
		}
		res, err := s.Transcripts.BindChat(req)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, cors)
			return
		}
		core.SendJSON(w, http.StatusOK, res, cors)

	case r.Method == http.MethodGet && p == "/api/transcript/sessions":
		if !s.hasTranscriptIngestAuth(r) {
			core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Valid X-LocalMCP-Ingest-Token is required."}, cors)
			return
		}
		limit := 25
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				limit = n
			}
		}
		query := strings.TrimSpace(r.URL.Query().Get("query"))
		items := s.Transcripts.ListSessions(query, limit)
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"count":    len(items),
			"sessions": items,
		}, cors)

	case r.Method == http.MethodGet && p == "/api/transcript/status":
		if !s.hasTranscriptAdminAuth(r) {
			core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Admin authorization required."}, nil)
			return
		}
		scheme := "http"
		if s.Config.State().LocalHTTPS || r.TLS != nil {
			scheme = "https"
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"status":        s.Transcripts.Status(true),
			"userscriptUrl": fmt.Sprintf("%s://127.0.0.1:%d/api/transcript/userscript.user.js", scheme, s.Config.State().Port),
		}, nil)

	case strings.HasPrefix(p, "/api/transcript/sessions/"):
		if !s.hasTranscriptAdminAuth(r) {
			core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Admin authorization required."}, nil)
			return
		}
		rest := strings.TrimPrefix(p, "/api/transcript/sessions/")
		rest = strings.Trim(rest, "/")
		if rest == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Missing session id"}, nil)
			return
		}
		if r.Method == http.MethodGet && strings.HasSuffix(rest, "/export") {
			sid := strings.TrimSuffix(rest, "/export")
			sid = strings.Trim(sid, "/")
			fname, md, err := s.Transcripts.ExportMarkdown(sid)
			if err != nil {
				core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fname))
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(md))
			return
		}
		if strings.Contains(rest, "/") {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Not Found"}, nil)
			return
		}
		switch r.Method {
		case http.MethodGet:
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
			detail, err := s.Transcripts.GetSessionDetail(rest, turns, events)
			if err != nil {
				core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			core.SendJSON(w, http.StatusOK, detail, nil)
		case http.MethodDelete:
			if err := s.Transcripts.DeleteSession(rest); err != nil {
				core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": rest}, nil)
		default:
			core.SendJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method not allowed"}, nil)
		}

	case r.Method == http.MethodPost && p == "/api/transcript/rotate-token":
		if !s.hasTranscriptAdminAuth(r) {
			core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Admin authorization required."}, nil)
			return
		}
		tok, err := s.Transcripts.RotateIngestToken()
		if err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"ingest_token": tok,
		}, nil)

	case r.Method == http.MethodGet && p == "/api/transcript/userscript.user.js":
		if !s.hasTranscriptAdminAuth(r) {
			core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Admin authorization required."}, nil)
			return
		}
		if dest := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Dest"))); dest != "" && dest != "document" && !s.Auth.HasValidSecretKey(r) {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Direct navigation or explicit auth required."}, nil)
			return
		}
		endpoint := ""
		token := ""
		if r.URL.Query().Get("raw") != "1" {
			scheme := "http"
			if r.TLS != nil {
				scheme = "https"
			}
			host := strings.TrimSpace(r.Host)
			if host == "" {
				host = fmt.Sprintf("127.0.0.1:%d", s.Config.State().Port)
			}
			endpoint = fmt.Sprintf("%s://%s", scheme, host)
			token = s.Transcripts.IngestToken()
		}
		script := transcript.RenderGeminiUserscript(endpoint, token)
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(script))

	default:
		core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Not Found"}, cors)
	}
}
