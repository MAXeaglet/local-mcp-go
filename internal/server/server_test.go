package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ssesweb/local-mcp-go/internal/core"
	"github.com/ssesweb/local-mcp-go/internal/server"
)

func setupTestServer(t *testing.T) (*server.Server, string, string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("LOCAL_CONTROL_ROOTS", tmp)
	t.Setenv("ALLOW_WRITES", "1")
	t.Setenv("ALLOW_SHELL", "1")
	t.Setenv("ALLOW_AGENTS", "1")
	t.Setenv("SECRET_KEY", "test-secret-key-12345")
	t.Setenv("CONNECTION_MODE", "tunnel")

	cfg := core.NewRuntimeConfig(tmp)
	srv := server.New(cfg)
	return srv, tmp, "test-secret-key-12345"
}

func TestHealthAndAuthGuards(t *testing.T) {
	srv, _, secret := setupTestServer(t)
	h := srv.Handler()

	// 1. /health should succeed without auth
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /health, got %d", rec.Code)
	}
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil || health["ok"] != true {
		t.Fatalf("unexpected /health payload: %s", rec.Body.String())
	}

	// 2. /mcp without auth must return 401
	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /mcp, got %d", rec.Code)
	}

	// 3. /mcp with secret-key initialize + tools/list
	req = httptest.NewRequest(http.MethodPost, "/mcp?secret-key="+secret, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on MCP initialize, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Mcp-Session-Id") == "" {
		t.Fatalf("expected Mcp-Session-Id header on initialize")
	}

	req = httptest.NewRequest(http.MethodPost, "/mcp?secret-key="+secret, strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on tools/list, got %d", rec.Code)
	}
	var listResp struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	if len(listResp.Result.Tools) < 20 {
		t.Fatalf("expected >= 20 tools, got %d", len(listResp.Result.Tools))
	}
}

func TestFilesystemToolsAndPathGuard(t *testing.T) {
	srv, tmp, secret := setupTestServer(t)
	h := srv.Handler()

	callMCP := func(tool string, args map[string]any) map[string]any {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      10,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      tool,
				"arguments": args,
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/mcp?secret-key="+secret, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return resp
	}

	target := filepath.Join(tmp, "hello.txt")
	res := callMCP("write_file", map[string]any{"path": target, "content": "hello world\nline two\n"})
	resultObj := res["result"].(map[string]any)
	if isErr, _ := resultObj["isError"].(bool); isErr {
		t.Fatalf("write_file failed: %v", resultObj)
	}

	res = callMCP("edit_file", map[string]any{"path": target, "old_string": "world", "new_string": "go-mcp"})
	resultObj = res["result"].(map[string]any)
	if isErr, _ := resultObj["isError"].(bool); isErr {
		t.Fatalf("edit_file failed: %v", resultObj)
	}

	got, err := os.ReadFile(target)
	if err != nil || !strings.Contains(string(got), "hello go-mcp") {
		t.Fatalf("unexpected file content: %q (err=%v)", string(got), err)
	}

	// Search files
	res = callMCP("search_files", map[string]any{"path": tmp, "query": "hello"})
	resultObj = res["result"].(map[string]any)
	if isErr, _ := resultObj["isError"].(bool); isErr {
		t.Fatalf("search_files failed: %v", resultObj)
	}

	// Path escape must fail
	res = callMCP("read_file", map[string]any{"path": filepath.Join(tmp, "..", "outside.txt")})
	resultObj = res["result"].(map[string]any)
	if isErr, _ := resultObj["isError"].(bool); !isErr {
		t.Fatalf("expected path escape error, got: %v", resultObj)
	}
}

func TestUIRoutesAndCookieAuth(t *testing.T) {
	srv, _, secret := setupTestServer(t)
	h := srv.Handler()

	// Login via /api/ui/login sets HttpOnly cookie
	req := httptest.NewRequest(http.MethodPost, "/api/ui/login", strings.NewReader(`{"key":"`+secret+`"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/ui/login, got %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie on login")
	}

	// /remote/chat with cookie serves embedded SPA
	req = httptest.NewRequest(http.MethodGet, "/remote/chat", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("expected embedded Remote Workbench HTML, got %d", rec.Code)
	}

	// /admin with cookie serves browser management console
	req = httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "sec-overview") {
		t.Fatalf("expected admin console HTML, got %d", rec.Code)
	}

	// /api/ui/bootstrap with cookie
	req = httptest.NewRequest(http.MethodGet, "/api/ui/bootstrap", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/ui/bootstrap, got %d", rec.Code)
	}

	// /api/ui/qr returns valid PNG
	req = httptest.NewRequest(http.MethodGet, "/api/ui/qr", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected PNG on /api/ui/qr, got %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestWorkbenchWorkspaceAttachmentsAndPersistence(t *testing.T) {
	srv, tmp, secret := setupTestServer(t)
	h := srv.Handler()

	// Login to get session cookie
	req := httptest.NewRequest(http.MethodPost, "/api/ui/login", strings.NewReader(`{"key":"`+secret+`"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	cookie := rec.Result().Cookies()[0]

	doPost := func(path string, body map[string]any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	// 1. workspace/create HTML file
	w := doPost("/api/ui/workspace/create", map[string]any{
		"cwd":     tmp,
		"kind":    "file",
		"name":    "preview.html",
		"content": "<h1>Hello</h1>",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("workspace/create failed: %d %s", w.Code, w.Body.String())
	}

	// 2. workspace/html-preview
	req = httptest.NewRequest(http.MethodGet, "/api/ui/workspace/html-preview?path="+filepath.Join(tmp, "preview.html"), nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<h1>Hello</h1>") {
		t.Fatalf("html-preview failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. workspace/env-secret
	w = doPost("/api/ui/workspace/env-secret", map[string]any{
		"cwd":   tmp,
		"key":   "DEMO_API_TOKEN",
		"value": "secret-123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("env-secret failed: %d %s", w.Code, w.Body.String())
	}

	// 4. workspace/delete
	w = doPost("/api/ui/workspace/delete", map[string]any{
		"cwd":   tmp,
		"paths": []string{"preview.html"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("workspace/delete failed: %d %s", w.Code, w.Body.String())
	}

	// 5. attachments/upload + attachments/file
	w = doPost("/api/ui/attachments/upload", map[string]any{
		"name":       "note.txt",
		"mimeType":   "text/plain",
		"dataBase64": "aGVsbG8gd29ybGQ=",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("attachments/upload failed: %d %s", w.Code, w.Body.String())
	}
	var upResp struct {
		Attachment struct {
			ID string `json:"id"`
		} `json:"attachment"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &upResp)
	req = httptest.NewRequest(http.MethodGet, "/api/ui/attachments/file?id="+upResp.Attachment.ID, nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "hello world" {
		t.Fatalf("attachments/file failed: %d %q", rec.Code, rec.Body.String())
	}

	// 6. admin/config persists to .env
	w = doPost("/api/ui/admin/config", map[string]any{
		"serverName": "Persisted Node",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("admin/config failed: %d %s", w.Code, w.Body.String())
	}
	envBytes, err := os.ReadFile(filepath.Join(tmp, ".env"))
	if err != nil || !strings.Contains(string(envBytes), "Persisted Node") {
		t.Fatalf("expected .env persistence, err=%v content=%q", err, string(envBytes))
	}
}
