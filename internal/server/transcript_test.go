package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/x500x/local-mcp-go/internal/core"
	"github.com/x500x/local-mcp-go/internal/server"
)

func TestTranscriptEndpointsSecurityAndEndToEndMCPFlow(t *testing.T) {
	srv, tmp, secret := setupTestServer(t)
	h := srv.Handler()
	ingestToken := srv.Transcripts.IngestToken()
	if ingestToken == "" {
		t.Fatal("expected non-empty ingest token")
	}

	// 1. Non-loopback / forwarded tunnel requests to /api/transcript/* MUST be rejected (403).
	fwdReq := httptest.NewRequest(http.MethodPost, "/api/transcript/sync", strings.NewReader(`{}`))
	fwdReq.RemoteAddr = "127.0.0.1:54321"
	fwdReq.Host = "127.0.0.1:8787"
	fwdReq.Header.Set("X-Forwarded-For", "203.0.113.5")
	fwdReq.Header.Set("X-LocalMCP-Ingest-Token", ingestToken)
	fwdRec := httptest.NewRecorder()
	h.ServeHTTP(fwdRec, fwdReq)
	if fwdRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for forwarded transcript request, got %d: %s", fwdRec.Code, fwdRec.Body.String())
	}

	// 2. Unauthenticated loopback POST /api/transcript/sync MUST be rejected (401).
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/transcript/sync", strings.NewReader(`{"source_chat_id":"web:x1","turns":[]}`))
	unauthReq.RemoteAddr = "127.0.0.1:54321"
	unauthReq.Host = "127.0.0.1:8787"
	unauthReq.Header.Set("Origin", "https://gemini.google.com")
	unauthRec := httptest.NewRecorder()
	h.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without ingest token, got %d", unauthRec.Code)
	}

	// 3. CORS preflight allows https://gemini.google.com with PNA header, denies evil.com.
	optReq := httptest.NewRequest(http.MethodOptions, "/api/transcript/sync", nil)
	optReq.RemoteAddr = "127.0.0.1:54321"
	optReq.Host = "127.0.0.1:8787"
	optReq.Header.Set("Origin", "https://gemini.google.com")
	optRec := httptest.NewRecorder()
	h.ServeHTTP(optRec, optReq)
	if optRec.Code != http.StatusNoContent ||
		optRec.Header().Get("Access-Control-Allow-Origin") != "https://gemini.google.com" ||
		optRec.Header().Get("Access-Control-Allow-Private-Network") != "true" {
		t.Fatalf("unexpected preflight response: code=%d headers=%v", optRec.Code, optRec.Header())
	}

	evilOpt := httptest.NewRequest(http.MethodOptions, "/api/transcript/sync", nil)
	evilOpt.RemoteAddr = "127.0.0.1:54321"
	evilOpt.Host = "127.0.0.1:8787"
	evilOpt.Header.Set("Origin", "https://evil.example")
	evilOptRec := httptest.NewRecorder()
	h.ServeHTTP(evilOptRec, evilOpt)
	if evilOptRec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected no CORS allow-origin for evil.example, got %q", evilOptRec.Header().Get("Access-Control-Allow-Origin"))
	}

	// 4. Cross-site page MUST NOT read /api/transcript/status or /api/transcript/userscript.user.js.
	for _, path := range []string{"/api/transcript/status", "/api/transcript/userscript.user.js"} {
		csReq := httptest.NewRequest(http.MethodGet, path, nil)
		csReq.RemoteAddr = "127.0.0.1:54321"
		csReq.Host = "127.0.0.1:8787"
		csReq.Header.Set("Sec-Fetch-Site", "cross-site")
		csReq.Header.Set("Origin", "https://evil.example")
		csRec := httptest.NewRecorder()
		h.ServeHTTP(csRec, csReq)
		if csRec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for cross-site %s, got %d", path, csRec.Code)
		}
	}

	// Direct local navigation to /api/transcript/userscript.user.js returns pre-filled userscript.
	usReq := httptest.NewRequest(http.MethodGet, "/api/transcript/userscript.user.js", nil)
	usReq.RemoteAddr = "127.0.0.1:54321"
	usReq.Host = "127.0.0.1:8787"
	usReq.Header.Set("Sec-Fetch-Site", "none")
	usReq.Header.Set("Sec-Fetch-Dest", "document")
	usRec := httptest.NewRecorder()
	h.ServeHTTP(usRec, usReq)
	if usRec.Code != http.StatusOK || !strings.Contains(usRec.Body.String(), ingestToken) || !strings.Contains(usRec.Body.String(), "http://127.0.0.1:8787") {
		t.Fatalf("expected pre-filled userscript, code=%d len=%d", usRec.Code, usRec.Body.Len())
	}

	// 5. Sync turns from Gemini Web collector using write-only ingestToken.
	postSync := func(payload map[string]any) map[string]any {
		t.Helper()
		b, _ := json.Marshal(payload)
		r := httptest.NewRequest(http.MethodPost, "/api/transcript/sync", bytes.NewReader(b))
		r.RemoteAddr = "127.0.0.1:54321"
		r.Host = "127.0.0.1:8787"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://gemini.google.com")
		r.Header.Set("X-LocalMCP-Ingest-Token", ingestToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("POST /api/transcript/sync failed: %d %s", w.Code, w.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}

	sync1 := postSync(map[string]any{
		"source":         "gemini_web",
		"source_chat_id": "web:gem_chat_01",
		"title":          "Pipeline Work",
		"turns": []map[string]any{
			{"turn_index": 1, "role": "user", "text": "Load pipeline and keep output under 30 lines."},
			{"turn_index": 1, "role": "assistant", "text": "Loaded pipeline rules."},
		},
	})
	logicalID := sync1["logical_session_id"].(string)
	if int(sync1["rev"].(float64)) != 2 {
		t.Fatalf("expected rev=2 after first sync, got %v", sync1)
	}

	// 6. Initialize MCP Session A, verify all 4 session_* tools appear in tools/list.
	mcpRPC := func(mcpSID string, body map[string]any) (map[string]any, string) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(http.MethodPost, "/mcp?secret-key="+secret, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		if mcpSID != "" {
			r.Header.Set("Mcp-Session-Id", mcpSID)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("MCP RPC failed: %d %s", w.Code, w.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out, w.Header().Get("Mcp-Session-Id")
	}

	_, sidA := mcpRPC("", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26"}})
	if sidA == "" {
		t.Fatal("expected Mcp-Session-Id from initialize")
	}

	listResp, _ := mcpRPC(sidA, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	toolsArr := listResp["result"].(map[string]any)["tools"].([]any)
	found := map[string]bool{}
	for _, raw := range toolsArr {
		found[raw.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"session_list", "session_resume", "session_recall", "session_commit"} {
		if !found[want] {
			t.Fatalf("expected tools/list to expose %s", want)
		}
	}

	callTool := func(mcpSID, name string, args map[string]any) map[string]any {
		resp, _ := mcpRPC(mcpSID, map[string]any{
			"jsonrpc": "2.0",
			"id":      10,
			"method":  "tools/call",
			"params":  map[string]any{"name": name, "arguments": args},
		})
		return resp["result"].(map[string]any)
	}

	// Resume session on MCP session A (binds sidA -> logicalID at rev=2)
	resA := callTool(sidA, "session_resume", map[string]any{"session_id": logicalID})
	if isErr, _ := resA["isError"].(bool); isErr {
		t.Fatalf("session_resume failed: %v", resA)
	}

	// Commit hot state with expected_rev=2 -> rev=3
	commitOK := callTool(sidA, "session_commit", map[string]any{
		"session_id":   logicalID,
		"expected_rev": 2,
		"goal":         "Ship zero-drift recall",
		"add_never":    []string{"Never run deprecated batch script"},
		"decision":     "Adopted external session ledger",
	})
	if !strings.Contains(commitOK["content"].([]any)[0].(map[string]any)["text"].(string), `"rev":3`) {
		t.Fatalf("expected rev=3 after commit, got %v", commitOK)
	}

	// Call a normal tool (computer_status): should record event with NO drift notice.
	csRes1 := callTool(sidA, "computer_status", map[string]any{})
	csItems1 := csRes1["content"].([]any)
	if len(csItems1) != 1 {
		t.Fatalf("expected no drift notice when up-to-date, got %d content items: %v", len(csItems1), csItems1)
	}

	// 7. Out-of-band browser sync pushes Turn 2 -> rev advances 3 -> 5 behind sidA's back!
	postSync(map[string]any{
		"source":         "gemini_web",
		"source_chat_id": "web:gem_chat_01",
		"turns": []map[string]any{
			{"turn_index": 2, "role": "user", "text": "Switch to production export mode."},
			{"turn_index": 2, "role": "assistant", "text": "Switched to production export mode."},
		},
	})

	// Next normal tool call from stale sidA MUST include a one-time [LocalMCP Session Notice].
	csRes2 := callTool(sidA, "computer_status", map[string]any{})
	csItems2 := csRes2["content"].([]any)
	if len(csItems2) != 2 || !strings.Contains(csItems2[1].(map[string]any)["text"].(string), "[LocalMCP Session Notice]") {
		t.Fatalf("expected drift notice appended to stale session tool call, got %v", csItems2)
	}

	// Stale session_commit with expected_rev=3 MUST be rejected with STALE_CONTEXT + missing_delta.
	staleCommit := callTool(sidA, "session_commit", map[string]any{
		"session_id":   logicalID,
		"expected_rev": 3,
		"decision":     "Old rolled-back action",
	})
	staleText := staleCommit["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(staleText, `"code":"STALE_CONTEXT"`) || !strings.Contains(staleText, "production export mode") {
		t.Fatalf("expected STALE_CONTEXT with missing turn delta, got: %s", staleText)
	}

	// 8. User opens a fresh Gemini Web chat, binds it via /api/transcript/bind, and resumes on a brand-new MCP session B!
	bindBody, _ := json.Marshal(map[string]any{
		"source_chat_id":     "web:gem_chat_02_fresh",
		"logical_session_id": logicalID,
	})
	bindReq := httptest.NewRequest(http.MethodPost, "/api/transcript/bind", bytes.NewReader(bindBody))
	bindReq.RemoteAddr = "127.0.0.1:54321"
	bindReq.Host = "127.0.0.1:8787"
	bindReq.Header.Set("Content-Type", "application/json")
	bindReq.Header.Set("X-LocalMCP-Ingest-Token", ingestToken)
	bindRec := httptest.NewRecorder()
	h.ServeHTTP(bindRec, bindReq)
	if bindRec.Code != http.StatusOK {
		t.Fatalf("POST /api/transcript/bind failed: %d %s", bindRec.Code, bindRec.Body.String())
	}

	_, sidB := mcpRPC("", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26"}})
	recallB := callTool(sidB, "session_recall", map[string]any{
		"source_chat_id": "web:gem_chat_02_fresh",
		"turn_range":     "1-2",
		"include_events": true,
	})
	recallText := recallB["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(recallText, "production export mode") || !strings.Contains(recallText, "computer_status") {
		t.Fatalf("expected fresh session recall to return turns + recorded tool events, got: %s", recallText)
	}

	// 9. Verify read-only mode (ALLOW_WRITES=0) allows read session tools but blocks session_commit.
	t.Setenv("ALLOW_WRITES", "0")
	t.Setenv("LOCAL_CONTROL_ROOTS", tmp)
	t.Setenv("SECRET_KEY", secret)
	srvRO := server.New(core.NewRuntimeConfig(tmp))
	defer srvRO.Close()
	roAuth := core.AuthContext{Kind: "secret-key", CallerID: "ro-test", SessionID: "ro-sid"}
	if r := srvRO.Registry.CallTool("session_list", map[string]any{}, roAuth); r.IsError {
		t.Fatalf("expected session_list to succeed in read-only mode, got: %+v", r)
	}
	if r := srvRO.Registry.CallTool("session_commit", map[string]any{"session_id": logicalID, "decision": "nope"}, roAuth); !r.IsError {
		t.Fatalf("expected session_commit to fail in read-only mode, got: %+v", r)
	}
}

func TestTranscriptAdminUIAndLoopbackCRUDRoutes(t *testing.T) {
	srv, _, secret := setupTestServer(t)
	h := srv.Handler()
	ingestToken := srv.Transcripts.IngestToken()

	// Seed one session via browser sync endpoint.
	syncBody := `{"source":"gemini_web","source_chat_id":"web:ui_chat_01","title":"Admin UI Session","turns":[{"turn_index":1,"role":"user","text":"Keep logs clean"},{"turn_index":1,"role":"assistant","text":"Understood, keeping logs clean."}]}`
	sReq := httptest.NewRequest(http.MethodPost, "/api/transcript/sync", strings.NewReader(syncBody))
	sReq.RemoteAddr = "127.0.0.1:51234"
	sReq.Host = "127.0.0.1:8787"
	sReq.Header.Set("Content-Type", "application/json")
	sReq.Header.Set("X-LocalMCP-Ingest-Token", ingestToken)
	sRec := httptest.NewRecorder()
	h.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusOK {
		t.Fatalf("seed sync failed: %d %s", sRec.Code, sRec.Body.String())
	}
	var syncRes map[string]any
	_ = json.Unmarshal(sRec.Body.Bytes(), &syncRes)
	sid := syncRes["logical_session_id"].(string)

	// 1. /admin page sets session cookie on ?secret-key= redirect, then serves HTML with Sessions panel.
	loginReq := httptest.NewRequest(http.MethodGet, "/admin?secret-key="+secret, nil)
	loginReq.RemoteAddr = "127.0.0.1:51234"
	loginReq.Host = "127.0.0.1:8787"
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	var adminRec *httptest.ResponseRecorder
	if loginRec.Code == http.StatusFound {
		adminReq := httptest.NewRequest(http.MethodGet, "/admin", nil)
		adminReq.RemoteAddr = "127.0.0.1:51234"
		adminReq.Host = "127.0.0.1:8787"
		for _, ck := range loginRec.Result().Cookies() {
			adminReq.AddCookie(ck)
		}
		adminRec = httptest.NewRecorder()
		h.ServeHTTP(adminRec, adminReq)
	} else {
		adminRec = loginRec
	}
	if adminRec.Code != http.StatusOK {
		t.Fatalf("GET /admin failed: %d", adminRec.Code)
	}
	adminHTML := adminRec.Body.String()
	for _, want := range []string{`id="sec-transcripts"`, `data-sec="transcripts"`, `id="trUserscriptLink"`} {
		if !strings.Contains(adminHTML, want) {
			t.Fatalf("expected /admin HTML to contain %s", want)
		}
	}

	uiReq := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		req := httptest.NewRequest(method, path+sep+"secret-key="+secret, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:51234"
		req.Host = "127.0.0.1:8787"
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 2. /api/ui/admin/state includes transcripts payload.
	stRec := uiReq(http.MethodGet, "/api/ui/admin/state", "")
	if stRec.Code != http.StatusOK || !strings.Contains(stRec.Body.String(), `"transcripts"`) || !strings.Contains(stRec.Body.String(), sid) {
		t.Fatalf("expected /api/ui/admin/state to include transcripts and %s, got %d: %s", sid, stRec.Code, stRec.Body.String())
	}

	// 3. /api/ui/transcript/detail returns read-only session detail.
	detRec := uiReq(http.MethodGet, "/api/ui/transcript/detail?id="+sid, "")
	if detRec.Code != http.StatusOK || !strings.Contains(detRec.Body.String(), "Keep logs clean") {
		t.Fatalf("expected detail to contain turn text, got %d: %s", detRec.Code, detRec.Body.String())
	}

	// 4. /api/ui/transcript/commit updates L1 hot state with CAS.
	commitRec := uiReq(http.MethodPost, "/api/ui/transcript/commit", `{"session_id":"`+sid+`","expected_rev":2,"goal":"Maintain clean admin UI","add_must":["Verify live before push"],"decision":"Added admin console panel"}`)
	if commitRec.Code != http.StatusOK || !strings.Contains(commitRec.Body.String(), "Maintain clean admin UI") {
		t.Fatalf("expected commit to succeed, got %d: %s", commitRec.Code, commitRec.Body.String())
	}
	// Stale expected_rev returns STALE_CONTEXT cleanly.
	staleRec := uiReq(http.MethodPost, "/api/ui/transcript/commit", `{"session_id":"`+sid+`","expected_rev":1,"goal":"Stale overwrite"}`)
	if staleRec.Code != http.StatusOK || !strings.Contains(staleRec.Body.String(), `"STALE_CONTEXT"`) {
		t.Fatalf("expected STALE_CONTEXT on stale commit, got %d: %s", staleRec.Code, staleRec.Body.String())
	}

	// 5. /api/ui/transcript/bind binds a new chat window to the same logical session.
	bindRec := uiReq(http.MethodPost, "/api/ui/transcript/bind", `{"source_chat_id":"web:ui_chat_02","logical_session_id":"`+sid+`"}`)
	if bindRec.Code != http.StatusOK || !strings.Contains(bindRec.Body.String(), "web:ui_chat_02") {
		t.Fatalf("expected bind to succeed, got %d: %s", bindRec.Code, bindRec.Body.String())
	}

	// 6. /api/ui/transcript/export and loopback /api/transcript/sessions/<id>/export return Markdown.
	expUIRec := uiReq(http.MethodGet, "/api/ui/transcript/export?id="+sid, "")
	if expUIRec.Code != http.StatusOK || !strings.Contains(expUIRec.Body.String(), "Maintain clean admin UI") || !strings.Contains(expUIRec.Body.String(), "Keep logs clean") {
		t.Fatalf("expected UI markdown export, got %d: %s", expUIRec.Code, expUIRec.Body.String())
	}

	expLoopReq := httptest.NewRequest(http.MethodGet, "/api/transcript/sessions/"+sid+"/export", nil)
	expLoopReq.RemoteAddr = "127.0.0.1:51234"
	expLoopReq.Host = "127.0.0.1:8787"
	expLoopRec := httptest.NewRecorder()
	h.ServeHTTP(expLoopRec, expLoopReq)
	if expLoopRec.Code != http.StatusOK || !strings.HasPrefix(expLoopRec.Header().Get("Content-Type"), "text/markdown") || !strings.Contains(expLoopRec.Body.String(), "# Admin UI Session") {
		t.Fatalf("expected loopback markdown export, got %d (%s): %s", expLoopRec.Code, expLoopRec.Header().Get("Content-Type"), expLoopRec.Body.String())
	}

	// 7. /api/ui/transcript/userscript returns pre-filled userscript JSON; rotate-token changes token.
	usRec := uiReq(http.MethodGet, "/api/ui/transcript/userscript", "")
	if usRec.Code != http.StatusOK || !strings.Contains(usRec.Body.String(), ingestToken) {
		t.Fatalf("expected UI userscript payload with ingest token, got %d", usRec.Code)
	}
	rotRec := uiReq(http.MethodPost, "/api/ui/transcript/rotate-token", `{}`)
	if rotRec.Code != http.StatusOK || !strings.Contains(rotRec.Body.String(), `"rotated":true`) {
		t.Fatalf("expected rotate-token to succeed, got %d: %s", rotRec.Code, rotRec.Body.String())
	}
	if srv.Transcripts.ValidateIngestToken(ingestToken) {
		t.Fatalf("expected previous ingest token to be invalidated after UI rotation")
	}

	// 8. Cross-site loopback DELETE /api/transcript/sessions/<id> MUST be rejected (401).
	csDelReq := httptest.NewRequest(http.MethodDelete, "/api/transcript/sessions/"+sid, nil)
	csDelReq.RemoteAddr = "127.0.0.1:51234"
	csDelReq.Host = "127.0.0.1:8787"
	csDelReq.Header.Set("Sec-Fetch-Site", "cross-site")
	csDelReq.Header.Set("Origin", "https://evil.example")
	csDelRec := httptest.NewRecorder()
	h.ServeHTTP(csDelRec, csDelReq)
	if csDelRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for cross-site DELETE session, got %d", csDelRec.Code)
	}

	// 9. /api/ui/transcript/delete removes the session cleanly.
	delRec := uiReq(http.MethodPost, "/api/ui/transcript/delete", `{"id":"`+sid+`"}`)
	if delRec.Code != http.StatusOK || !strings.Contains(delRec.Body.String(), `"deleted":"`+sid+`"`) {
		t.Fatalf("expected delete to succeed, got %d: %s", delRec.Code, delRec.Body.String())
	}
	detAfter := uiReq(http.MethodGet, "/api/ui/transcript/detail?id="+sid, "")
	if detAfter.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", detAfter.Code)
	}
}
