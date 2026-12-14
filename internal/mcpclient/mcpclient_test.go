package mcpclient_test

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ssesweb/local-mcp-go/internal/core"
	"github.com/ssesweb/local-mcp-go/internal/mcpclient"
	_ "modernc.org/sqlite"
)

// TestHelperStdioMCPServer acts as a real stdio MCP server subprocess when GO_WANT_HELPER_STDIO_MCP=1.
func TestHelperStdioMCPServer(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_STDIO_MCP") != "1" {
		return
	}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal([]byte(line), &req) != nil {
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "mock-stdio-mcp", "version": "1.0.0"},
			}
		case "tools/list":
			result = map[string]any{
				"tools": []map[string]any{
					{
						"name":        "echo",
						"description": "Echo back input message",
						"inputSchema": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"msg": map[string]any{"type": "string"},
							},
						},
					},
				},
			}
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			result = map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": fmt.Sprintf("stdio-echo:%v", p.Arguments["msg"])},
				},
			}
		default:
			result = map[string]any{}
		}
		resp, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  result,
		})
		fmt.Println(string(resp))
	}
	os.Exit(0)
}

func TestParseImportJSON(t *testing.T) {
	raw := `{
		"mcpServers": {
			"memory": {
				"command": "npx",
				"args": ["-y", "@modelcontextprotocol/server-memory"],
				"env": {"FOO": "bar"}
			},
			"remote-api": {
				"url": "http://127.0.0.1:9999/mcp",
				"headers": {"Authorization": "Bearer test"}
			}
		}
	}`
	list, err := mcpclient.ParseImportJSON([]byte(raw))
	if err != nil {
		t.Fatalf("ParseImportJSON failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 servers, got %d", len(list))
	}
	if list[0].Name != "memory" || list[0].Transport != "stdio" || !list[0].Enabled {
		t.Fatalf("unexpected first server: %+v", list[0])
	}
	if list[1].Name != "remote-api" || list[1].Transport != "http" || list[1].URL != "http://127.0.0.1:9999/mcp" {
		t.Fatalf("unexpected second server: %+v", list[1])
	}
}

func TestStreamableHTTPAggregation(t *testing.T) {
	// Mock upstream Streamable HTTP MCP server
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Mcp-Session-Id", "sess-http-1")
		var res any
		switch req.Method {
		case "initialize":
			res = map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "mock-http", "version": "0.1"},
			}
		case "tools/list":
			res = map[string]any{
				"tools": []map[string]any{
					{"name": "add", "description": "Add two numbers"},
					{"name": "secret_op", "description": "Restricted op"},
				},
			}
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			res = map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": fmt.Sprintf("http-called:%s:%v", p.Name, p.Arguments["x"])},
				},
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  res,
		})
	}))
	defer upstream.Close()

	tmp := t.TempDir()
	cfg := core.NewRuntimeConfig(tmp)
	var changed atomic.Int32
	mgr := mcpclient.NewManager(cfg, func() { changed.Add(1) })
	defer mgr.Close()

	snap, err := mgr.UpsertServer(mcpclient.ServerConfig{
		Name:      "calc",
		Transport: "http",
		URL:       upstream.URL,
		Enabled:   true,
	}, "")
	if err != nil {
		t.Fatalf("UpsertServer failed: %v", err)
	}
	if snap.Status != "connected" || snap.ToolCount != 2 {
		t.Fatalf("expected connected with 2 tools, got %+v", snap)
	}
	if changed.Load() == 0 {
		t.Fatalf("expected onToolsChanged callback to fire")
	}

	// Verify descriptors include both tools with prefix
	descs := mgr.Descriptors()
	if len(descs) != 2 || descs[0]["name"] != "calc__add" {
		t.Fatalf("unexpected descriptors: %+v", descs)
	}

	// Call tool via Manager
	res, handled := mgr.CallTool("calc__add", map[string]any{"x": 42})
	if !handled || res.IsError || len(res.Content) == 0 || res.Content[0].Text != "http-called:add:42" {
		t.Fatalf("unexpected CallTool result: handled=%v res=%+v", handled, res)
	}

	// Disable secret_op tool and verify it is hidden and blocked
	disabled := []string{"secret_op"}
	if _, err := mgr.SetServerEnabled("calc", nil, &disabled); err != nil {
		t.Fatalf("SetServerEnabled failed: %v", err)
	}
	if len(mgr.Descriptors()) != 1 {
		t.Fatalf("expected 1 descriptor after disabling tool, got %d", len(mgr.Descriptors()))
	}
	res, handled = mgr.CallTool("calc__secret_op", nil)
	if !handled || !res.IsError {
		t.Fatalf("expected disabled tool error, got handled=%v res=%+v", handled, res)
	}

	// Delete server
	if err := mgr.DeleteServer("calc"); err != nil {
		t.Fatalf("DeleteServer failed: %v", err)
	}
	if len(mgr.Descriptors()) != 0 {
		t.Fatalf("expected 0 descriptors after delete")
	}
}

func TestStdioSubprocessAggregation(t *testing.T) {
	tmp := t.TempDir()
	cfg := core.NewRuntimeConfig(tmp)
	mgr := mcpclient.NewManager(cfg, nil)
	defer mgr.Close()

	snap, err := mgr.UpsertServer(mcpclient.ServerConfig{
		Name:      "local-echo",
		Transport: "stdio",
		Command:   os.Args[0],
		Args:      []string{"-test.run=TestHelperStdioMCPServer"},
		Env:       map[string]string{"GO_WANT_HELPER_STDIO_MCP": "1"},
		Enabled:   true,
	}, "")
	if err != nil {
		t.Fatalf("UpsertServer stdio failed: %v", err)
	}
	if snap.Status != "connected" || snap.ToolCount != 1 {
		t.Fatalf("expected stdio connected with 1 tool, got %+v", snap)
	}

	res, handled := mgr.CallTool("local-echo__echo", map[string]any{"msg": "hello-local"})
	if !handled || res.IsError || len(res.Content) == 0 || res.Content[0].Text != "stdio-echo:hello-local" {
		t.Fatalf("unexpected stdio CallTool result: handled=%v res=%+v", handled, res)
	}
}

func TestParseMagpieAndCCSwitch(t *testing.T) {
	magpieJSON := `{"mcp":[{"name":"autocad","transport":"stdio","command":"autocad-mcp","env":{"A":"1"},"hidden":true,"paused":["claude"]}]}`
	mList := mcpclient.ParseMagpieLibraryJSON([]byte(magpieJSON))
	if len(mList) != 1 || mList[0].Name != "autocad" || mList[0].Command != "autocad-mcp" || !mList[0].Enabled {
		t.Fatalf("unexpected magpie parse result: %+v", mList)
	}

	dbPath := filepath.Join(t.TempDir(), "cc-switch.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE mcp_servers (id TEXT PRIMARY KEY, name TEXT, server_config TEXT, enabled_claude INTEGER)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO mcp_servers (id, name, server_config, enabled_claude) VALUES ('s1', 'jadx', '{"command":"uv","args":["run","jadx.py"]}', 0)`); err != nil {
		t.Fatalf("insert row: %v", err)
	}
	_ = db.Close()

	ccList := mcpclient.ParseCCSwitchSQLite(dbPath)
	if len(ccList) != 1 || ccList[0].Name != "jadx" || ccList[0].Command != "uv" || len(ccList[0].Args) != 2 {
		t.Fatalf("unexpected cc-switch parse result: %+v", ccList)
	}
}

func TestParseOpenCodeAndZed(t *testing.T) {
	ocJSON := `{"mcp":{"local_fs":{"type":"local","command":["npx","-y","@modelcontextprotocol/server-filesystem","/tmp"],"environment":{"DEBUG":"1"}},"remote_api":{"type":"remote","url":"https://example.com/mcp"}}}`
	ocList := mcpclient.ParseOpenCodeJSON([]byte(ocJSON))
	if len(ocList) != 2 || ocList[0].Name != "local_fs" || ocList[0].Command != "npx" || ocList[1].Transport != "http" {
		t.Fatalf("unexpected opencode parse result: %+v", ocList)
	}

	zedJSON := `{"context_servers":{"postgres":{"command":{"path":"uvx","args":["mcp-server-postgres"],"env":{"PGHOST":"localhost"}}}}}`
	zedList := mcpclient.ParseZedSettingsJSON([]byte(zedJSON))
	if len(zedList) != 1 || zedList[0].Name != "postgres" || zedList[0].Command != "uvx" || zedList[0].Env["PGHOST"] != "localhost" {
		t.Fatalf("unexpected zed parse result: %+v", zedList)
	}
}

func TestPrefixDisambiguationAndTestConnection(t *testing.T) {
	tmp := t.TempDir()
	cfg := core.NewRuntimeConfig(tmp)
	mgr := mcpclient.NewManager(cfg, nil)
	defer mgr.Close()

	s1, err := mgr.UpsertServer(mcpclient.ServerConfig{Name: "alpha", Transport: "stdio", Command: "echo", Prefix: "shared", Enabled: false}, "")
	if err != nil {
		t.Fatalf("upsert alpha: %v", err)
	}
	s2, err := mgr.UpsertServer(mcpclient.ServerConfig{Name: "beta", Transport: "stdio", Command: "echo", Prefix: "shared", Enabled: false}, "")
	if err != nil {
		t.Fatalf("upsert beta: %v", err)
	}
	if s1.Config.Prefix != "shared" || s2.Config.Prefix != "shared_2" {
		t.Fatalf("expected disambiguated prefixes shared / shared_2, got %q / %q", s1.Config.Prefix, s2.Config.Prefix)
	}

	// TestConnection against helper stdio subprocess
	res := mcpclient.TestConnection(context.Background(), mcpclient.ServerConfig{
		Name:      "probe",
		Transport: "stdio",
		Command:   os.Args[0],
		Args:      []string{"-test.run=TestHelperStdioMCPServer"},
		Env:       map[string]string{"GO_WANT_HELPER_STDIO_MCP": "1"},
		TimeoutMs: 10000,
	})
	if !res.OK || res.ToolCount != 1 {
		t.Fatalf("expected TestConnection OK with 1 tool, got %+v", res)
	}
}

func TestUpsertServerPreservesDisabledTools(t *testing.T) {
	tmp := t.TempDir()
	cfg := core.NewRuntimeConfig(tmp)
	mgr := mcpclient.NewManager(cfg, nil)
	defer mgr.Close()

	_, err := mgr.UpsertServer(mcpclient.ServerConfig{
		Name:          "demo",
		Transport:     "stdio",
		Command:       "echo",
		Enabled:       false,
		DisabledTools: []string{"dangerous_tool"},
	}, "")
	if err != nil {
		t.Fatalf("initial upsert: %v", err)
	}

	// Editing server without DisabledTools (nil) must preserve previously disabled tools
	snap, err := mgr.UpsertServer(mcpclient.ServerConfig{
		Name:      "demo-renamed",
		Transport: "stdio",
		Command:   "echo",
		Args:      []string{"v2"},
		Enabled:   false,
	}, "demo")
	if err != nil {
		t.Fatalf("edit upsert: %v", err)
	}
	if len(snap.Config.DisabledTools) != 1 || snap.Config.DisabledTools[0] != "dangerous_tool" {
		t.Fatalf("expected DisabledTools to be preserved on edit, got %v", snap.Config.DisabledTools)
	}
}
