package ui

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	qrcode "github.com/skip2/go-qrcode"
	"github.com/ssesweb/local-mcp-go/internal/agents"
	"github.com/ssesweb/local-mcp-go/internal/core"
	"github.com/ssesweb/local-mcp-go/internal/mcpclient"
	"github.com/ssesweb/local-mcp-go/internal/sessions"
	"github.com/ssesweb/local-mcp-go/internal/tools"
	"github.com/ssesweb/local-mcp-go/internal/webrtc"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 16384,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

// Router handles Remote Workbench UI, /admin console, /assets/*, /api/ui/*, and /api/ui/ws.
type adminSlowSnapshot struct {
	engines      any
	skills       any
	skillSources any
	autostart    any
	quota        any
	updatedAt    time.Time
}

type Router struct {
	config         *core.RuntimeConfig
	auth           *core.AuthService
	audit          *core.AuditLogger
	hub            *agents.Hub
	tunnel         *core.TunnelManager
	shares         *core.FileShareManager
	upstreams      *mcpclient.Manager
	attachments    *AttachmentStore
	shells         *ShellManager
	streams        *StreamHub
	rtc            *webrtc.Manager
	onToolsChanged func()

	slowMu         sync.RWMutex
	slowCache      adminSlowSnapshot
	slowRefreshing bool
}

var envSecretKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

// NewRouter creates a UI Router.
func NewRouter(
	cfg *core.RuntimeConfig,
	auth *core.AuthService,
	audit *core.AuditLogger,
	hub *agents.Hub,
	tunnel *core.TunnelManager,
	shares *core.FileShareManager,
	upstreams *mcpclient.Manager,
	onToolsChanged func(),
) *Router {
	r := &Router{
		config:         cfg,
		auth:           auth,
		audit:          audit,
		hub:            hub,
		tunnel:         tunnel,
		shares:         shares,
		upstreams:      upstreams,
		attachments:    NewAttachmentStore(cfg.State().ArtifactDir),
		shells:         NewShellManager(cfg),
		streams:        NewStreamHub(hub, audit),
		onToolsChanged: onToolsChanged,
	}
	r.rtc = webrtc.NewManager(func(peerID string, payload []byte, send func([]byte) error) {
		r.handleWebRTCMessage(peerID, payload, send)
	})
	go r.refreshAdminSlowCache()
	return r
}

func (u *Router) refreshAdminSlowCache() {
	u.slowMu.Lock()
	if u.slowRefreshing {
		u.slowMu.Unlock()
		return
	}
	u.slowRefreshing = true
	u.slowMu.Unlock()

	defer func() {
		u.slowMu.Lock()
		u.slowRefreshing = false
		u.slowMu.Unlock()
	}()

	s := u.config.State()
	engines := agents.DetectEngines(nil)
	_, skills, skillSources := core.DiscoverSkillsDetailed(s)
	autostart := core.AutostartStatus()
	quota := u.hub.QuotaOverview()

	u.slowMu.Lock()
	u.slowCache = adminSlowSnapshot{
		engines:      engines,
		skills:       skills,
		skillSources: skillSources,
		autostart:    autostart,
		quota:        quota,
		updatedAt:    time.Now(),
	}
	u.slowMu.Unlock()
}

func (u *Router) getAdminSlowSnapshot() adminSlowSnapshot {
	u.slowMu.RLock()
	snap := u.slowCache
	stale := snap.updatedAt.IsZero() || time.Since(snap.updatedAt) > 60*time.Second
	u.slowMu.RUnlock()
	if stale {
		go u.refreshAdminSlowCache()
	}
	return snap
}

func (u *Router) handleWebRTCMessage(peerID string, payload []byte, send func([]byte) error) {
	var msg map[string]any
	if json.Unmarshal(payload, &msg) != nil {
		return
	}
	msgType, _ := msg["type"].(string)
	switch msgType {
	case "ping":
		ts := msg["ts"]
		if ts == nil {
			ts = time.Now().UnixMilli()
		}
		reply, _ := json.Marshal(map[string]any{
			"type":      "pong",
			"ts":        ts,
			"peerId":    peerID,
			"routeKind": "lan",
			"pair": map[string]any{
				"localType":  "host",
				"remoteType": "host",
			},
		})
		_ = send(reply)
	case "rpc":
		reqID := msg["reqId"]
		method, _ := msg["method"].(string)
		params, _ := msg["params"].(map[string]any)
		status, okFlag, data := u.executeRPC(method, params)
		reply, _ := json.Marshal(map[string]any{
			"type":   "rpc_res",
			"reqId":  reqID,
			"status": status,
			"ok":     okFlag,
			"data":   data,
		})
		_ = send(reply)
	}
}

func (u *Router) executeRPC(method string, params map[string]any) (int, bool, any) {
	if params == nil {
		params = map[string]any{}
	}
	var httpMethod, targetURL string
	var bodyBytes []byte

	switch method {
	case "sessions_list":
		httpMethod = http.MethodGet
		q, _ := params["query"].(string)
		if q != "" {
			targetURL = "/api/ui/sessions?" + strings.TrimPrefix(q, "?")
		} else {
			targetURL = "/api/ui/sessions"
		}
	case "session_detail":
		httpMethod = http.MethodGet
		vals := url.Values{}
		for _, k := range []string{"detail", "id", "step", "before", "limit", "version", "includeStepDetails"} {
			if v, exists := params[k]; exists && v != nil {
				vals.Set(k, fmt.Sprint(v))
			}
		}
		if vals.Get("id") == "" && vals.Get("detail") != "" {
			vals.Set("id", vals.Get("detail"))
		}
		targetURL = "/api/ui/session?" + vals.Encode()
	case "shell_input":
		httpMethod = http.MethodPost
		targetURL = "/api/ui/shell/input"
		bodyBytes, _ = json.Marshal(params)
	case "shell_interrupt":
		httpMethod = http.MethodPost
		targetURL = "/api/ui/shell/interrupt"
		bodyBytes, _ = json.Marshal(params)
	case "shell_clear":
		httpMethod = http.MethodPost
		targetURL = "/api/ui/shell/clear"
		bodyBytes, _ = json.Marshal(params)
	case "shell_complete":
		httpMethod = http.MethodPost
		targetURL = "/api/ui/shell/complete"
		bodyBytes, _ = json.Marshal(params)
	case "bootstrap":
		httpMethod = http.MethodGet
		targetURL = "/api/ui/bootstrap"
	default:
		return http.StatusNotFound, false, map[string]any{"ok": false, "error": "Unsupported RPC method: " + method}
	}

	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req := httptest.NewRequest(httpMethod, targetURL, bodyReader)
	if len(bodyBytes) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	u.dispatchAuthedAPI(rec, req)
	status := rec.Code
	if status == 0 {
		status = http.StatusOK
	}
	var parsed any
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		parsed = map[string]any{"raw": rec.Body.String()}
	}
	return status, status >= 200 && status < 300, parsed
}

func (u *Router) isUIAuthenticated(w http.ResponseWriter, r *http.Request, allowTicket bool) bool {
	s := u.config.State()
	if s.ConnectionMode == "local" && u.auth.IsTrustedDirectLoopback(r) {
		return true
	}
	if u.auth.HasValidSecretKey(r) {
		if w != nil {
			if valid, _ := u.auth.VerifyUISessionCookie(r); !valid {
				u.auth.IssueUISessionCookie(w, r)
			}
		}
		return true
	}
	if valid, refresh := u.auth.VerifyUISessionCookie(r); valid {
		if refresh && w != nil {
			u.auth.IssueUISessionCookie(w, r)
		}
		return true
	}
	if allowTicket {
		if t := r.URL.Query().Get("ticket"); t != "" && u.auth.ConsumeWSTicket(t) {
			return true
		}
	}
	return false
}

func readJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024)).Decode(dst)
}

// Handle dispatches UI, asset, and /api/ui/* HTTP requests. Returns true if handled.
func (u *Router) Handle(w http.ResponseWriter, r *http.Request) bool {
	p := r.URL.Path

	// Root browser portal page
	if p == "/" && core.IsBrowserHTMLRequest(r) {
		s := u.config.State()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte(core.RenderPortalPage(s.ServerName, s.DeviceID, s.Version)))
		}
		return true
	}

	// Favicon, apple-touch-icon & manifest directly from embedded public/
	if p == "/apple-touch-icon.png" {
		return ServeEmbeddedAsset(w, r, "favicon.png")
	}
	if p == "/favicon.ico" || p == "/favicon.png" || p == "/icon.svg" || p == "/manifest.json" {
		return ServeEmbeddedAsset(w, r, strings.TrimPrefix(p, "/"))
	}

	// Asset version metadata
	if p == "/assets/version.json" {
		core.SendJSON(w, http.StatusOK, map[string]any{"version": AssetVersion(), "appVersion": core.Version}, nil)
		return true
	}

	// Embedded static assets under /assets/*
	if strings.HasPrefix(p, "/assets/") {
		return ServeEmbeddedAsset(w, r, strings.TrimPrefix(p, "/assets/"))
	}

	// Browser Management Console (/admin)
	if p == "/admin" || p == "/admin/" {
		if !u.isUIAuthenticated(w, r, false) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(core.RenderAuthLoginPage(u.config.State().ServerName, "/admin", "")))
			return true
		}
		// Strip ?secret-key= from browser URL once session cookie is issued
		if r.Method == http.MethodGet && (r.URL.Query().Get("secret-key") != "" || r.URL.Query().Get("key") != "") {
			http.Redirect(w, r, "/admin", http.StatusFound)
			return true
		}
		s := u.config.State()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(RenderAdminConsoleHTML(s.ServerName, s.Version)))
		return true
	}

	// Remote Workbench SPA (/remote/chat and deep links)
	if p == "/remote/chat" || strings.HasPrefix(p, "/remote/chat/") {
		if strings.HasPrefix(p, "/remote/chat/") {
			base := filepath.Base(p)
			if strings.Contains(base, ".") {
				if ServeEmbeddedAsset(w, r, strings.TrimPrefix(p, "/remote/chat/")) {
					return true
				}
			}
		}
		if !u.isUIAuthenticated(w, r, false) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(core.RenderAuthLoginPage(u.config.State().ServerName, r.URL.RequestURI(), "")))
			return true
		}
		htmlBytes, err := RenderRemoteChatHTML()
		if err != nil {
			http.Error(w, "Remote Workbench UI missing", http.StatusInternalServerError)
			return true
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(htmlBytes)
		}
		return true
	}

	if !strings.HasPrefix(p, "/api/ui/") {
		return false
	}

	if r.Method == http.MethodOptions {
		for k, v := range core.CORSHeaders() {
			w.Header().Set(k, v)
		}
		w.WriteHeader(http.StatusNoContent)
		return true
	}

	// Unauthenticated login / logout endpoints
	if r.Method == http.MethodPost && p == "/api/ui/login" {
		ip := u.auth.ClientIP(r)
		if ok, retry := u.auth.CheckLoginRateLimit(ip); !ok {
			core.SendJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": fmt.Sprintf("Too many attempts, retry in %ds", retry)}, nil)
			return true
		}
		var body struct {
			Key       string `json:"key"`
			SecretKey string `json:"secretKey"`
		}
		_ = readJSONBody(r, &body)
		cand := body.Key
		if cand == "" {
			cand = body.SecretKey
		}
		if !u.auth.ValidateSecretKeyString(cand) {
			u.auth.RecordLoginResult(ip, false)
			core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Invalid secret key"}, nil)
			return true
		}
		u.auth.RecordLoginResult(ip, true)
		u.auth.IssueUISessionCookie(w, r)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)
		return true
	}

	if r.Method == http.MethodPost && p == "/api/ui/logout" {
		u.auth.ClearUISessionCookie(w)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)
		return true
	}

	if p == "/api/ui/ws" {
		if !u.isUIAuthenticated(w, r, true) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return true
		}
		u.handleWebSocket(w, r)
		return true
	}

	// All remaining /api/ui/* endpoints require UI auth
	if !u.isUIAuthenticated(w, r, p == "/api/ui/stream") {
		core.SendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Unauthorized"}, nil)
		return true
	}

	u.dispatchAuthedAPI(w, r)
	return true
}

func (u *Router) dispatchAuthedAPI(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	s := u.config.State()

	switch {
	case r.Method == http.MethodGet && p == "/api/ui/ping":
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "ts": time.Now().UnixMilli()}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/session-check":
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "authenticated": true, "deviceId": s.DeviceID}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/ws-ticket":
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "ticket": u.auth.IssueWSTicket()}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/bootstrap":
		ov := u.hub.ListOverview("", "", 30)
		_, skills := core.DiscoverSkills(s)
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"serverName":    s.ServerName,
			"deviceId":      s.DeviceID,
			"version":       s.Version,
			"platform":      s.Platform,
			"uiLanguage":    s.UILanguage,
			"allowedRoots":  s.AllowedRoots,
			"capabilities":  u.config.Capabilities(),
			"assetVersion":  AssetVersion(),
			"workbenchUrl":  u.hub.WorkbenchURL(),
			"engines":       ov["engines"],
			"projects":      ov["projects"],
			"sessions":      ov["discoveredSessions"],
			"totalSessions": ov["totalSessions"],
			"models":        agents.GetModelCatalog(),
			"skills":        skills,
		}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/update-status":
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "status": core.CheckLatestRelease()}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/models":
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "models": agents.GetModelCatalog()}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/quota":
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "quota": u.hub.QuotaOverview()}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/skills":
		primary, skills := core.DiscoverSkills(s)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "primaryDir": primary, "skills": skills}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/sessions":
		q := r.URL.Query()
		if detailID := strings.TrimSpace(q.Get("detail")); detailID != "" {
			limit, _ := strconv.Atoi(q.Get("limit"))
			detail, ok := u.hub.SessionIndex().Get(detailID, limit)
			if !ok {
				core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Session not found"}, nil)
				return
			}
			core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "session": detail.Session, "messages": detail.Messages, "total": detail.Total}, nil)
			return
		}
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 {
			limit = 100
		}
		list, total := u.hub.SessionIndex().List(sessions.ListOptions{
			Engine:  q.Get("engine"),
			Project: q.Get("project"),
			Query:   q.Get("q"),
			Limit:   limit,
		})
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "sessions": list, "total": total}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/session":
		id := r.URL.Query().Get("id")
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		detail, ok := u.hub.SessionIndex().Get(id, limit)
		if !ok {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Session not found"}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "session": detail.Session, "messages": detail.Messages, "total": detail.Total}, nil)

	case r.Method == http.MethodPost && (p == "/api/ui/sessions/create" || p == "/api/ui/sessions/send"):
		var body struct {
			Engine     string `json:"engine"`
			Target     string `json:"target"`
			SessionID  string `json:"sessionId"`
			Cwd        string `json:"cwd"`
			Prompt     string `json:"prompt"`
			Message    string `json:"message"`
			Model      string `json:"model"`
			Title      string `json:"title"`
			NewSession bool   `json:"newSession"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		prompt := body.Prompt
		if prompt == "" {
			prompt = body.Message
		}
		target := body.Target
		if target == "" && body.Engine != "" && body.SessionID != "" {
			target = body.Engine + ":" + body.SessionID
		}
		task, err := u.hub.Dispatch(agents.DispatchOptions{
			Prompt:     prompt,
			Engine:     body.Engine,
			Target:     target,
			Cwd:        body.Cwd,
			Model:      body.Model,
			Title:      body.Title,
			NewSession: body.NewSession || p == "/api/ui/sessions/create",
		})
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		u.streams.BroadcastSession(target, "dispatched")
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "task": task, "sessionUrl": task.SessionURL}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/sessions/stop":
		var body struct {
			TaskID string `json:"taskId"`
		}
		_ = readJSONBody(r, &body)
		res, err := u.hub.GetOrUpdateTask(body.TaskID, "cancel", "", "", 0, 0)
		if err != nil {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		u.streams.BroadcastSession(body.TaskID, "stopped")
		core.SendJSON(w, http.StatusOK, res, nil)

	case r.Method == http.MethodPost && p == "/api/ui/sessions/rename":
		var body struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if err := u.hub.SessionIndex().Rename(body.ID, body.Title); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		u.streams.BroadcastSession(body.ID, "renamed")
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)

	case r.Method == http.MethodPost && (p == "/api/ui/sessions/permission" || p == "/api/ui/sessions/clear-queue"):
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/projects":
		ov := u.hub.ListOverview("", "", 10)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "projects": ov["projects"]}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/projects/create":
		var body struct {
			Path    string `json:"path"`
			Name    string `json:"name"`
			GitInit bool   `json:"gitInit"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		target := body.Path
		if target == "" && body.Name != "" {
			base := s.Cwd
			if len(s.AllowedRoots) > 0 {
				base = s.AllowedRoots[0]
			}
			target = filepath.Join(base, body.Name)
		}
		resolved, err := u.config.ResolveAllowedPath(target, false, "write")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		proj, err := agents.CreateProjectDirectory(resolved, body.GitInit)
		if err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		u.hub.RegisterProject(resolved)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "project": proj}, nil)

	// Workspace file browser, preview, editor, raw/range media download, and git diff
	case r.Method == http.MethodGet && p == "/api/ui/workspace/files":
		dir, err := u.config.ResolveAllowedPath(r.URL.Query().Get("path"), true, "read")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		items := make([]map[string]any, 0, len(entries))
		for _, e := range entries {
			info, _ := e.Info()
			var sz int64
			var mt string
			if info != nil {
				sz = info.Size()
				mt = info.ModTime().UTC().Format(time.RFC3339)
			}
			items = append(items, map[string]any{
				"name":  e.Name(),
				"path":  filepath.Join(dir, e.Name()),
				"isDir": e.IsDir(),
				"size":  sz,
				"mtime": mt,
			})
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "path": dir, "entries": items}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/workspace/file":
		filePath, err := u.config.ResolveAllowedPath(r.URL.Query().Get("path"), true, "read")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		st, err := os.Stat(filePath)
		if err != nil || st.IsDir() {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "File not found"}, nil)
			return
		}
		if st.Size() > 512*1024 {
			core.SendJSON(w, http.StatusOK, map[string]any{
				"ok":          true,
				"path":        filePath,
				"size":        st.Size(),
				"tooLarge":    true,
				"downloadUrl": "/api/ui/workspace/file-raw?path=" + filePath + "&download=1",
			}, nil)
			return
		}
		b, err := os.ReadFile(filePath)
		if err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"path":    filePath,
			"size":    len(b),
			"content": string(b),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/workspace/file":
		if !s.AllowWrites {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Writes disabled"}, nil)
			return
		}
		var body struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		resolved, err := u.config.ResolveAllowedPath(body.Path, false, "write")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if err := os.WriteFile(resolved, []byte(body.Content), 0o644); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "path": resolved}, nil)

	case (r.Method == http.MethodGet || r.Method == http.MethodHead) && (p == "/api/ui/workspace/file-raw" || p == "/api/ui/workspace/download"):
		filePath, err := u.config.ResolveAllowedPath(r.URL.Query().Get("path"), true, "read")
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		f, err := os.Open(filePath)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			http.Error(w, "Not a file", http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("download") == "1" || p == "/api/ui/workspace/download" {
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, filepath.Base(filePath)))
		}
		// http.ServeContent natively supports HTTP 206 Partial Content Range streaming for audio/video!
		http.ServeContent(w, r, filepath.Base(filePath), st.ModTime(), f)

	case r.Method == http.MethodGet && p == "/api/ui/workspace/diff":
		dir, err := u.config.ResolveAllowedPath(r.URL.Query().Get("path"), true, "read")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		statusOut, _ := core.HideWindow(exec.Command("git", "-C", dir, "status", "--porcelain=v1")).Output()
		diffOut, _ := core.HideWindow(exec.Command("git", "-C", dir, "diff")).Output()
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"cwd":    dir,
			"status": string(statusOut),
			"diff":   string(diffOut),
		}, nil)

	// Keep-alive interactive shell endpoints
	case r.Method == http.MethodGet && p == "/api/ui/shell/list":
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "shells": u.shells.List()}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/shell/open":
		var body struct {
			Cwd   string `json:"cwd"`
			Shell string `json:"shell"`
		}
		_ = readJSONBody(r, &body)
		sh, err := u.shells.Open(body.Cwd, body.Shell)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "id": sh.ID, "cwd": sh.Cwd, "shell": sh.Shell}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/shell/output":
		id := r.URL.Query().Get("id")
		cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
		res, err := u.shells.Output(id, cursor)
		if err != nil {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, res, nil)

	case r.Method == http.MethodPost && p == "/api/ui/shell/input":
		var body struct {
			ID   string `json:"id"`
			Data string `json:"data"`
		}
		_ = readJSONBody(r, &body)
		if err := u.shells.Input(body.ID, body.Data); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/shell/complete":
		var body struct {
			ID     string `json:"id"`
			Prefix string `json:"prefix"`
		}
		_ = readJSONBody(r, &body)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "candidates": u.shells.Complete(body.ID, body.Prefix)}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/shell/interrupt":
		var body struct {
			ID string `json:"id"`
		}
		_ = readJSONBody(r, &body)
		_ = u.shells.Interrupt(body.ID)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/shell/clear":
		var body struct {
			ID string `json:"id"`
		}
		_ = readJSONBody(r, &body)
		_ = u.shells.Clear(body.ID)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/shell/close":
		var body struct {
			ID string `json:"id"`
		}
		_ = readJSONBody(r, &body)
		_ = u.shells.Close(body.ID)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)

	// QR code PNG for one-tap mobile workbench login
	case r.Method == http.MethodGet && p == "/api/ui/qr":
		target := u.hub.WorkbenchURL() + "#k=" + s.SecretKey
		png, err := qrcode.Encode(target, qrcode.Medium, 256)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(png)

	// WebRTC P2P signaling
	case r.Method == http.MethodPost && p == "/api/ui/webrtc/signal":
		var req webrtc.SignalRequest
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if req.Action == "close" {
			u.rtc.ClosePeer(req.PeerID)
			core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)
			return
		}
		resp, err := u.rtc.HandleOffer(req.SDP)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, resp, nil)

	// SSE live stream
	case r.Method == http.MethodGet && p == "/api/ui/stream":
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
			return
		}
		clientID, ch := u.streams.Register(r.URL.Query().Get("clientId"))
		defer u.streams.Unregister(clientID)
		if initSession := strings.TrimSpace(r.URL.Query().Get("sessionId")); initSession != "" {
			u.streams.SubscribeSession(clientID, initSession)
		} else if initDetail := strings.TrimSpace(r.URL.Query().Get("detail")); initDetail != "" {
			u.streams.SubscribeSession(clientID, initDetail)
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		_, _ = fmt.Fprintf(w, "event: ready\ndata: {\"ok\":true,\"deviceId\":%q,\"clientId\":%q}\n\n", s.DeviceID, clientID)
		flusher.Flush()
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case ev := <-ch:
				evName := ev.Event
				if evName == "" {
					evName = ev.Type
				}
				payload, err := json.Marshal(ev.Data)
				if err != nil {
					continue
				}
				_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evName, payload)
				flusher.Flush()
			case <-ticker.C:
				_, _ = fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			}
		}

	case r.Method == http.MethodPost && p == "/api/ui/stream/subscribe":
		var body struct {
			ClientID   string `json:"clientId"`
			SessionID  string `json:"sessionId"`
			SessionKey string `json:"sessionKey"`
			Detail     string `json:"detail"`
		}
		_ = readJSONBody(r, &body)
		key := strings.TrimSpace(body.SessionKey)
		if key == "" {
			key = strings.TrimSpace(body.SessionID)
		}
		if key == "" {
			key = strings.TrimSpace(body.Detail)
		}
		matched := u.streams.SubscribeSession(body.ClientID, key)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "sessionKey": key, "matched": matched}, nil)

	// Browser Management Console (/admin) APIs
	case r.Method == http.MethodGet && p == "/api/ui/admin/state":
		mcpURL := fmt.Sprintf("http://127.0.0.1:%d%s?secret-key=%s", s.Port, s.McpPath, s.SecretKey)
		if s.PublicMcpURL != "" {
			mcpURL = s.PublicMcpURL + "?secret-key=" + s.SecretKey
		}
		slow := u.getAdminSlowSnapshot()
		guideContent := ""
		if s.GuideFilePath != "" {
			if b, err := os.ReadFile(s.GuideFilePath); err == nil {
				guideContent = string(b)
			}
		}
		rootStatus := make(map[string]bool, len(s.AllowedRoots))
		for _, root := range s.AllowedRoots {
			st, err := os.Stat(root)
			rootStatus[root] = err == nil && st.IsDir()
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"deviceId":       s.DeviceID,
			"serverName":     s.ServerName,
			"version":        s.Version,
			"platform":       s.Platform,
			"port":           s.Port,
			"host":           s.Host,
			"mcpPath":        s.McpPath,
			"connectionMode":  s.ConnectionMode,
			"tunnelMode":      s.TunnelMode,
			"autoOpenBrowser": s.AutoOpenBrowser,
			"publicMcpUrl":   s.PublicMcpURL,
			"startedAt":      s.StartedAt.Format(time.RFC3339),
			"uptimeSeconds":  int(time.Since(s.StartedAt).Seconds()),
			"hasControlPin":  u.config.HasConfiguredControlPin(),
			"envFilePath":    s.EnvFilePath,
			"mcpUrl":         mcpURL,
			"secretKey":      s.SecretKey,
			"allowedRoots":   s.AllowedRoots,
			"rootStatus":     rootStatus,
			"localDrives":    core.DetectLocalDrives(),
			"engines":        slow.engines,
			"tunnel":         u.tunnel.Snapshot(),
			"quota":          slow.quota,
			"autostart":      slow.autostart,
			"skills":         slow.skills,
			"skillSources":   slow.skillSources,
			"enabledSkills":  s.EnabledSkills,
			"disabledSkills": s.DisabledSkills,
			"pinnedSkills":   s.PinnedSkills,
			"fileShares":     u.shares.List(),
			"guidePath":      s.GuideFilePath,
			"guideContent":   guideContent,
			"iconPreset":     s.CustomIconPath,
			"collabNodes":    core.ListCollabNodes(s.ArtifactDir),
			"upstreamMcp":    u.upstreams.Summary(),
			"permissions": map[string]bool{
				"allowWrites":      s.AllowWrites,
				"allowShell":       s.AllowShell,
				"allowUnsafeShell": s.AllowUnsafeShell,
				"allowScreenshot":  s.AllowScreenshot,
				"allowOpen":        s.AllowOpen,
				"allowGui":         s.AllowGui,
				"allowAgents":      s.AllowAgents,
			},
			"recentEvents": u.audit.Recent(120),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/config":
		var body struct {
			Permissions       map[string]bool `json:"permissions"`
			AllowedRoots      *[]string       `json:"allowedRoots"`
			CreateMissingDirs bool            `json:"createMissingDirs"`
			ServerName        *string         `json:"serverName"`
			ControlPin        *string         `json:"controlPin"`
			SecretKey         *string         `json:"secretKey"`
			IconPreset        *string         `json:"iconPreset"`
			Port              *int            `json:"port"`
			AutoOpenBrowser   *bool           `json:"autoOpenBrowser"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if body.Port != nil && (*body.Port < 1 || *body.Port > 65535) {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "端口号必须在 1 - 65535 之间"}, nil)
			return
		}
		var nextSecret string
		if body.SecretKey != nil {
			nextSecret = strings.TrimSpace(*body.SecretKey)
			if nextSecret == "" || strings.ContainsAny(nextSecret, " \t\r\n") {
				core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "连接鉴权密钥不能为空，且不能包含空白字符"}, nil)
				return
			}
		}
		var normalizedRoots []string
		if body.AllowedRoots != nil {
			normalizedRoots = core.NormalizeRoots(s.Cwd, *body.AllowedRoots)
			if body.CreateMissingDirs {
				for _, dir := range normalizedRoots {
					if _, err := os.Stat(dir); os.IsNotExist(err) {
						if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
							core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": fmt.Sprintf("创建目录失败 %s: %v", dir, mkErr)}, nil)
							return
						}
					}
				}
			}
		}
		u.config.UpdateState(func(st *core.ConfigState) {
			if body.Permissions != nil {
				if v, ok := body.Permissions["allowWrites"]; ok {
					st.AllowWrites = v
				}
				if v, ok := body.Permissions["allowShell"]; ok {
					st.AllowShell = v
				}
				if v, ok := body.Permissions["allowUnsafeShell"]; ok {
					st.AllowUnsafeShell = v
				}
				if v, ok := body.Permissions["allowScreenshot"]; ok {
					st.AllowScreenshot = v
				}
				if v, ok := body.Permissions["allowOpen"]; ok {
					st.AllowOpen = v
				}
				if v, ok := body.Permissions["allowGui"]; ok {
					st.AllowGui = v
				}
				if v, ok := body.Permissions["allowAgents"]; ok {
					st.AllowAgents = v
				}
			}
			if body.AllowedRoots != nil {
				st.AllowedRoots = normalizedRoots
			}
			if body.ServerName != nil {
				name := strings.TrimSpace(*body.ServerName)
				if name != "" {
					if len(name) > 80 {
						name = name[:80]
					}
					st.ServerName = name
				}
			}
			if body.ControlPin != nil {
				st.ControlPin = strings.TrimSpace(*body.ControlPin)
			}
			if body.IconPreset != nil {
				st.CustomIconPath = strings.TrimSpace(*body.IconPreset)
			}
			if body.Port != nil {
				st.Port = *body.Port
			}
			if body.AutoOpenBrowser != nil {
				st.AutoOpenBrowser = *body.AutoOpenBrowser
			}
		})
		if body.SecretKey != nil {
			u.config.SetSecretKey(nextSecret)
			u.auth.IssueUISessionCookie(w, r)
		}
		if err := u.config.PersistToEnv(); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "保存配置到 .env 失败: " + err.Error()}, nil)
			return
		}
		if u.onToolsChanged != nil {
			u.onToolsChanged()
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "persisted": true, "savedAt": time.Now().Format(time.RFC3339)}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/save":
		if err := u.config.PersistToEnv(); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "保存配置到 .env 失败: " + err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"envFilePath": u.config.State().EnvFilePath,
			"savedAt":     time.Now().Format(time.RFC3339),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/reload":
		reloaded := u.config.Reload(true)
		if u.upstreams != nil {
			_ = u.upstreams.ReloadFromDisk()
		}
		if u.onToolsChanged != nil {
			u.onToolsChanged()
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "reloaded": reloaded}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/rotate-key":
		var body struct {
			SecretKey string `json:"secretKey"`
		}
		_ = readJSONBody(r, &body)
		nextKey := strings.TrimSpace(body.SecretKey)
		if nextKey != "" {
			if strings.ContainsAny(nextKey, " \t\r\n") {
				core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "连接鉴权密钥不能包含空白字符"}, nil)
				return
			}
		} else {
			b := make([]byte, 24)
			_, _ = rand.Read(b)
			nextKey = hex.EncodeToString(b)
		}
		u.config.SetSecretKey(nextKey)
		if err := u.config.PersistToEnv(); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "保存配置到 .env 失败: " + err.Error()}, nil)
			return
		}
		u.auth.IssueUISessionCookie(w, r)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "secretKey": nextKey, "savedAt": time.Now().Format(time.RFC3339)}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/tunnel/save":
		var req core.TunnelOptions
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		u.tunnel.SaveOptions(req)
		if err := u.config.PersistToEnv(); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "保存隧道配置失败: " + err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "tunnel": u.tunnel.Snapshot(), "savedAt": time.Now().Format(time.RFC3339)}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/tunnel/start":
		var req core.TunnelOptions
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		u.tunnel.SaveOptions(req)
		snap, err := u.tunnel.Start(context.Background(), req)
		if err != nil {
			_ = u.config.PersistToEnv()
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error(), "tunnel": snap}, nil)
			return
		}
		if err := u.config.PersistToEnv(); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "保存配置到 .env 失败: " + err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "tunnel": snap, "savedAt": time.Now().Format(time.RFC3339)}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/tunnel/stop":
		u.tunnel.Stop()
		_ = u.config.PersistToEnv()
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "tunnel": u.tunnel.Snapshot()}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/service":
		var req struct {
			Action string `json:"action"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		var msg string
		var err error
		if req.Action == "uninstall" {
			msg, err = core.UninstallAutostart()
		} else {
			msg, err = core.InstallAutostart(s.Cwd)
		}
		if err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		autoSt := core.AutostartStatus()
		u.slowMu.Lock()
		u.slowCache.autostart = autoSt
		u.slowMu.Unlock()
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg, "autostart": autoSt}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/mesh":
		var req struct {
			Action string `json:"action"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if req.Action == "uninstall" {
			res := core.UninstallMeshSkills("")
			core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res}, nil)
			return
		}
		res := core.InstallMeshSkills("")
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/guide":
		var req struct {
			Content string `json:"content"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if s.GuideFilePath == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Guide path not configured"}, nil)
			return
		}
		if err := os.MkdirAll(filepath.Dir(s.GuideFilePath), 0o755); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if err := os.WriteFile(s.GuideFilePath, []byte(req.Content), 0o644); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "path": s.GuideFilePath}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/skills":
		var req struct {
			EnabledSkills  []string `json:"enabledSkills"`
			DisabledSkills []string `json:"disabledSkills"`
			PinnedSkills   []string `json:"pinnedSkills"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		u.config.UpdateState(func(st *core.ConfigState) {
			if req.EnabledSkills != nil {
				st.EnabledSkills = req.EnabledSkills
			}
			if req.DisabledSkills != nil {
				st.DisabledSkills = req.DisabledSkills
			}
			if req.PinnedSkills != nil {
				st.PinnedSkills = req.PinnedSkills
			}
		})
		_ = u.config.PersistToEnv()
		_, skills, sources := core.DiscoverSkillsDetailed(u.config.State())
		u.slowMu.Lock()
		u.slowCache.skills = skills
		u.slowCache.skillSources = sources
		u.slowMu.Unlock()
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"enabledSkills": u.config.State().EnabledSkills,
			"pinnedSkills":  u.config.State().PinnedSkills,
			"skills":        skills,
			"sources":       sources,
		}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/admin/skills/list":
		primaryDir, skills, sources := core.DiscoverSkillsDetailed(s)
		u.slowMu.Lock()
		u.slowCache.skills = skills
		u.slowCache.skillSources = sources
		u.slowMu.Unlock()
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":              true,
			"primarySkillDir": primaryDir,
			"skills":          skills,
			"sources":         sources,
		}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/admin/skills/read":
		target := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("name")))
		if target == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "缺少 skill name"}, nil)
			return
		}
		_, skills, _ := core.DiscoverSkillsDetailed(s)
		for _, sk := range skills {
			if strings.ToLower(sk.Name) == target {
				raw, err := os.ReadFile(sk.Path)
				if err != nil {
					core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
					return
				}
				content := string(raw)
				truncated := false
				if len(content) > 131072 {
					content = content[:131072]
					truncated = true
				}
				core.SendJSON(w, http.StatusOK, map[string]any{
					"ok":        true,
					"skill":     sk,
					"content":   content,
					"truncated": truncated,
				}, nil)
				return
			}
		}
		core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "未找到该 Skill"}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/skills/open":
		if !s.AllowOpen {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "已禁止打开本地目录 (ALLOW_OPEN=0)"}, nil)
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		target := strings.ToLower(strings.TrimSpace(req.Name))
		_, skills, _ := core.DiscoverSkillsDetailed(s)
		for _, sk := range skills {
			if strings.ToLower(sk.Name) == target {
				if err := tools.OpenInOS(sk.Dir); err != nil {
					core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
					return
				}
				core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "dir": sk.Dir}, nil)
				return
			}
		}
		core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "未找到该 Skill"}, nil)

	// File Transfer & Share Link APIs
	case r.Method == http.MethodGet && p == "/api/ui/admin/files/list":
		rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
		if rawPath == "" {
			items := make([]map[string]any, 0, len(s.AllowedRoots))
			for _, root := range s.AllowedRoots {
				items = append(items, map[string]any{
					"name":  root,
					"path":  root,
					"isDir": true,
					"size":  int64(0),
				})
			}
			core.SendJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"path":         "",
				"parent":       "",
				"allowedRoots": s.AllowedRoots,
				"entries":      items,
			}, nil)
			return
		}
		resolved, err := u.config.ResolveAllowedPath(rawPath, true, "read")
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		dirEntries, err := os.ReadDir(resolved)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "读取目录失败: " + err.Error()}, nil)
			return
		}
		type fileItem struct {
			Name  string `json:"name"`
			Path  string `json:"path"`
			IsDir bool   `json:"isDir"`
			Size  int64  `json:"size"`
			Mtime string `json:"mtime"`
		}
		items := make([]fileItem, 0, len(dirEntries))
		for _, e := range dirEntries {
			full := filepath.Join(resolved, e.Name())
			info, err := e.Info()
			isDir := e.IsDir()
			var sz int64
			var mt string
			if err == nil {
				if info.Mode()&os.ModeSymlink != 0 {
					if st, stErr := os.Stat(full); stErr == nil {
						info = st
						isDir = st.IsDir()
					}
				}
				sz = info.Size()
				mt = info.ModTime().UTC().Format(time.RFC3339)
			}
			items = append(items, fileItem{
				Name:  e.Name(),
				Path:  full,
				IsDir: isDir,
				Size:  sz,
				Mtime: mt,
			})
		}
		sort.Slice(items, func(i, j int) bool {
			if items[i].IsDir != items[j].IsDir {
				return items[i].IsDir
			}
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
		parent := filepath.Dir(resolved)
		if parent == resolved {
			parent = ""
		} else if _, pErr := u.config.ResolveAllowedPath(parent, true, "read"); pErr != nil {
			parent = ""
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"path":         resolved,
			"parent":       parent,
			"allowedRoots": s.AllowedRoots,
			"entries":      items,
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/files/upload":
		if !s.AllowWrites {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "文件写入已被禁止 (ALLOW_WRITES=0)"}, nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256<<20)
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "解析上传数据失败: " + err.Error()}, nil)
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()
		targetDir := strings.TrimSpace(r.FormValue("dir"))
		if targetDir == "" && len(s.AllowedRoots) > 0 {
			targetDir = s.AllowedRoots[0]
		}
		resolvedDir, err := u.config.ResolveAllowedPath(targetDir, true, "write")
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		files := r.MultipartForm.File["file"]
		if len(files) == 0 {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "未收到上传文件"}, nil)
			return
		}
		uploaded := make([]map[string]any, 0, len(files))
		for _, hdr := range files {
			base := filepath.Base(strings.ReplaceAll(hdr.Filename, "\\", "/"))
			if base == "" || base == "." || base == ".." {
				continue
			}
			dstPath := filepath.Join(resolvedDir, base)
			if _, err := u.config.ResolveAllowedPath(dstPath, false, "write"); err != nil {
				core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			src, err := hdr.Open()
			if err != nil {
				core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			dst, err := os.Create(dstPath)
			if err != nil {
				_ = src.Close()
				core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			written, copyErr := io.Copy(dst, src)
			_ = src.Close()
			closeErr := dst.Close()
			if copyErr != nil || closeErr != nil {
				if copyErr == nil {
					copyErr = closeErr
				}
				core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": copyErr.Error()}, nil)
				return
			}
			uploaded = append(uploaded, map[string]any{
				"name": base,
				"path": dstPath,
				"size": written,
			})
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"dir":      resolvedDir,
			"uploaded": uploaded,
		}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/admin/files/download":
		rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
		resolved, err := u.config.ResolveAllowedPath(rawPath, true, "read")
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		f, err := os.Open(resolved)
		if err != nil {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || info.IsDir() {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "无法直接下载目录"}, nil)
			return
		}
		fileName := filepath.Base(resolved)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`,
			strings.ReplaceAll(fileName, `"`, `_`), url.PathEscape(fileName)))
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, fileName, info.ModTime(), f)

	case r.Method == http.MethodGet && p == "/api/ui/admin/files/shares":
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"shares": u.shares.List(),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/files/share":
		var req struct {
			Path         string `json:"path"`
			TTLMinutes   int    `json:"ttlMinutes"`
			MaxDownloads int    `json:"maxDownloads"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		share, err := u.shares.CreateDownloadLink(strings.TrimSpace(req.Path), req.TTLMinutes, req.MaxDownloads)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"share":  share,
			"shares": u.shares.List(),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/files/revoke":
		var req struct {
			Token string `json:"token"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		revoked := u.shares.Revoke(strings.TrimSpace(req.Token))
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"revoked": revoked,
			"shares":  u.shares.List(),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/collab":
		var req struct {
			Nodes []core.CollabNode `json:"nodes"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if err := core.SaveCollabNodes(s.ArtifactDir, req.Nodes); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "nodes": req.Nodes}, nil)

	// Upstream Local MCP Aggregation APIs
	case r.Method == http.MethodGet && p == "/api/ui/admin/mcp":
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"configPath": u.upstreams.ConfigPath(),
			"summary":    u.upstreams.Summary(),
			"servers":    u.upstreams.Snapshots(),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/mcp/save":
		var req struct {
			PreviousName string                 `json:"previousName"`
			Server       mcpclient.ServerConfig `json:"server"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		snap, err := u.upstreams.UpsertServer(req.Server, req.PreviousName)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"server":  snap,
			"summary": u.upstreams.Summary(),
			"savedAt": time.Now().Format(time.RFC3339),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/mcp/delete":
		var req struct {
			Name string `json:"name"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if err := u.upstreams.DeleteServer(strings.TrimSpace(req.Name)); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"summary": u.upstreams.Summary(),
			"savedAt": time.Now().Format(time.RFC3339),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/mcp/toggle":
		var req struct {
			Name          string    `json:"name"`
			Enabled       *bool     `json:"enabled"`
			DisabledTools *[]string `json:"disabledTools"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		snap, err := u.upstreams.SetServerEnabled(strings.TrimSpace(req.Name), req.Enabled, req.DisabledTools)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"server":  snap,
			"summary": u.upstreams.Summary(),
			"savedAt": time.Now().Format(time.RFC3339),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/mcp/batch-toggle":
		var req struct {
			Names   []string `json:"names"`
			Enabled bool     `json:"enabled"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		snaps, err := u.upstreams.BatchSetEnabled(req.Names, req.Enabled)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"servers": snaps,
			"summary": u.upstreams.Summary(),
			"savedAt": time.Now().Format(time.RFC3339),
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/mcp/reconnect":
		var req struct {
			Name string `json:"name"`
		}
		_ = readJSONBody(r, &req)
		if err := u.upstreams.ReconnectServer(strings.TrimSpace(req.Name)); err != nil {
			core.SendJSON(w, http.StatusOK, map[string]any{
				"ok":      true,
				"warning": err.Error(),
				"servers": u.upstreams.Snapshots(),
				"summary": u.upstreams.Summary(),
			}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"servers": u.upstreams.Snapshots(),
			"summary": u.upstreams.Summary(),
		}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/admin/mcp/discover":
		sources := mcpclient.DiscoverLocalMCPConfigs(s.Port)
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"sources": sources,
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/mcp/import":
		var req struct {
			JSON      string                   `json:"json"`
			Servers   []mcpclient.ServerConfig `json:"servers"`
			Overwrite bool                     `json:"overwrite"`
		}
		if err := readJSONBody(r, &req); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		list := req.Servers
		if strings.TrimSpace(req.JSON) != "" {
			parsed, err := mcpclient.ParseImportJSON([]byte(req.JSON))
			if err != nil {
				core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			list = append(list, parsed...)
		}
		imported, err := u.upstreams.ImportServers(list, req.Overwrite)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"imported": imported,
			"servers":  u.upstreams.Snapshots(),
			"summary":  u.upstreams.Summary(),
			"savedAt":  time.Now().Format(time.RFC3339),
		}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/admin/browse-dirs":
		rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
		drives := core.DetectLocalDrives()
		home, _ := os.UserHomeDir()
		if rawPath == "" {
			items := make([]map[string]any, 0, len(drives)+2)
			for _, d := range drives {
				items = append(items, map[string]any{"name": d, "path": d, "kind": "drive"})
			}
			core.SendJSON(w, http.StatusOK, map[string]any{
				"ok":      true,
				"path":    "",
				"parent":  "",
				"home":    home,
				"cwd":     s.Cwd,
				"drives":  drives,
				"entries": items,
			}, nil)
			return
		}
		expanded := core.ExpandHome(rawPath)
		if runtime.GOOS == "windows" && len(expanded) == 2 && expanded[1] == ':' {
			expanded += `\`
		}
		abs, err := filepath.Abs(expanded)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		dirEntries, err := os.ReadDir(abs)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "无法读取目录: " + err.Error()}, nil)
			return
		}
		items := make([]map[string]any, 0, len(dirEntries))
		for _, e := range dirEntries {
			if !e.IsDir() {
				continue
			}
			items = append(items, map[string]any{
				"name": e.Name(),
				"path": filepath.Join(abs, e.Name()),
				"kind": "dir",
			})
		}
		sort.Slice(items, func(i, j int) bool {
			return strings.ToLower(items[i]["name"].(string)) < strings.ToLower(items[j]["name"].(string))
		})
		parent := filepath.Dir(abs)
		if parent == abs {
			parent = "" // at drive/filesystem root; go back to drives list
		}
		core.SendJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"path":    abs,
			"parent":  parent,
			"home":    home,
			"cwd":     s.Cwd,
			"drives":  drives,
			"entries": items,
		}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/mkdir":
		var body struct {
			Path string `json:"path"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		target := strings.TrimSpace(body.Path)
		if target == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "目录路径不能为空"}, nil)
			return
		}
		abs, err := filepath.Abs(core.ExpandHome(target))
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "path": abs}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/open-path":
		var body struct {
			Path string `json:"path"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		target := strings.TrimSpace(body.Path)
		if target == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "路径不能为空"}, nil)
			return
		}
		if err := tools.OpenInOS(target); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true}, nil)

	case r.Method == http.MethodGet && p == "/api/ui/admin/update-check":
		core.SendJSON(w, http.StatusOK, core.CheckSelfUpdate(r.Context()), nil)

	case r.Method == http.MethodGet && p == "/api/ui/admin/update/status":
		core.SendJSON(w, http.StatusOK, core.GetSelfUpdateStatus(), nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/update/apply":
		var body struct {
			DownloadURL string `json:"downloadUrl"`
			ChecksumURL string `json:"checksumUrl"`
			AssetName   string `json:"assetName"`
			Restart     *bool  `json:"restart"`
		}
		_ = readJSONBody(r, &body)
		restartAfter := true
		if body.Restart != nil {
			restartAfter = *body.Restart
		}
		st, err := core.StartSelfUpdateAsync(body.DownloadURL, body.ChecksumURL, body.AssetName, restartAfter)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error(), "status": st}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "status": st}, nil)

	case r.Method == http.MethodPost && p == "/api/ui/admin/restart":
		if !core.TriggerRestart() {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "当前运行模式不支持自动重启，请手动重启进程"}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "restarting": true}, nil)

	// Remote Workbench: Attachments upload & retrieval
	case r.Method == http.MethodPost && p == "/api/ui/attachments/upload":
		if !u.config.Capabilities().Agents {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Agent dispatch is disabled in LocalMCP permissions."}, nil)
			return
		}
		ct := strings.ToLower(r.Header.Get("Content-Type"))
		sessionID := strings.TrimSpace(r.URL.Query().Get("sessionId"))
		if sessionID == "" {
			sessionID = strings.TrimSpace(r.Header.Get("X-Session-Id"))
		}
		fileName := strings.TrimSpace(r.URL.Query().Get("name"))
		if fileName == "" && r.Header.Get("X-Attachment-Name") != "" {
			if dec, err := url.QueryUnescape(r.Header.Get("X-Attachment-Name")); err == nil {
				fileName = strings.TrimSpace(dec)
			} else {
				fileName = strings.TrimSpace(r.Header.Get("X-Attachment-Name"))
			}
		}
		mimeType := strings.TrimSpace(strings.Split(r.URL.Query().Get("mime"), ";")[0])
		var rawData []byte
		if strings.Contains(ct, "application/json") {
			var body struct {
				SessionID  string `json:"sessionId"`
				Name       string `json:"name"`
				MimeType   string `json:"mimeType"`
				DataBase64 string `json:"dataBase64"`
			}
			defer r.Body.Close()
			if err := json.NewDecoder(io.LimitReader(r.Body, int64(maxAttachmentBytes*2))).Decode(&body); err != nil {
				core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			if body.SessionID != "" {
				sessionID = strings.TrimSpace(body.SessionID)
			}
			if body.Name != "" {
				fileName = strings.TrimSpace(body.Name)
			}
			if body.MimeType != "" {
				mimeType = strings.TrimSpace(body.MimeType)
			}
			b64 := strings.TrimSpace(body.DataBase64)
			if idx := strings.Index(b64, ";base64,"); idx >= 0 {
				b64 = b64[idx+len(";base64,"):]
			}
			dec, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid base64 payload"}, nil)
				return
			}
			rawData = dec
		} else {
			defer r.Body.Close()
			if mimeType == "" {
				mimeType = strings.TrimSpace(strings.Split(ct, ";")[0])
			}
			var err error
			rawData, err = io.ReadAll(io.LimitReader(r.Body, maxAttachmentBytes+1))
			if err != nil {
				core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
		}
		rec, err := u.attachments.Save(sessionID, fileName, mimeType, rawData)
		if err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "attachment": rec}, nil)

	case (r.Method == http.MethodGet || r.Method == http.MethodHead) && p == "/api/ui/attachments/file":
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		rec, ok := u.attachments.Get(id)
		if !ok {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Attachment not found"}, nil)
			return
		}
		f, err := os.Open(rec.Path)
		if err != nil {
			core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Attachment file unavailable"}, nil)
			return
		}
		defer f.Close()
		st, _ := f.Stat()
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if isSafeInlinePreviewMime(rec.MimeType) {
			w.Header().Set("Content-Type", rec.MimeType)
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, url.PathEscape(rec.Name)))
		}
		if st != nil {
			w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
		}
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, f)
		}

	// Remote Workbench: Create file or directory
	case r.Method == http.MethodPost && p == "/api/ui/workspace/create":
		if !u.config.Capabilities().Writes {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "File writes are disabled in LocalMCP permissions."}, nil)
			return
		}
		var body struct {
			Cwd     string `json:"cwd"`
			Sub     string `json:"sub"`
			Kind    string `json:"kind"`
			Name    string `json:"name"`
			Content string `json:"content"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if strings.TrimSpace(body.Cwd) == "" || (body.Kind != "file" && body.Kind != "dir") {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Missing cwd or valid kind (file|dir)"}, nil)
			return
		}
		name := strings.TrimSpace(body.Name)
		if name == "" || strings.Contains(name, "..") || filepath.IsAbs(name) {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "code": "INVALID_NAME", "error": "Invalid entry name"}, nil)
			return
		}
		if body.Kind == "file" && len(body.Content) > 512*1024 {
			core.SendJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "Initial file content exceeds 512 KB limit."}, nil)
			return
		}
		rootDir, err := u.config.ResolveAllowedPath(body.Cwd, true, "write")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		baseDir := rootDir
		if strings.TrimSpace(body.Sub) != "" {
			baseDir, err = u.config.ResolveAllowedPath(filepath.Join(rootDir, body.Sub), true, "write")
			if err != nil || !core.IsPathInside(rootDir, baseDir) {
				core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Subpath escapes project root"}, nil)
				return
			}
		}
		target, err := u.config.ResolveAllowedPath(filepath.Join(baseDir, name), false, "write")
		if err != nil || !core.IsPathInside(rootDir, target) {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Target escapes project root"}, nil)
			return
		}
		if _, err := os.Stat(target); err == nil {
			core.SendJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "Target already exists"}, nil)
			return
		}
		if body.Kind == "dir" {
			if err := os.MkdirAll(target, 0o755); err != nil {
				core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			if err := os.WriteFile(target, []byte(body.Content), 0o644); err != nil {
				core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
		}
		rel, _ := filepath.Rel(rootDir, target)
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "path": target, "rel": filepath.ToSlash(rel), "kind": body.Kind}, nil)

	// Remote Workbench: Delete workspace entries
	case r.Method == http.MethodPost && p == "/api/ui/workspace/delete":
		if !u.config.Capabilities().Writes {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "File writes are disabled in LocalMCP permissions."}, nil)
			return
		}
		var body struct {
			Cwd   string   `json:"cwd"`
			Path  string   `json:"path"`
			Paths []string `json:"paths"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		list := body.Paths
		if len(list) == 0 && strings.TrimSpace(body.Path) != "" {
			list = []string{body.Path}
		}
		if strings.TrimSpace(body.Cwd) == "" || len(list) == 0 {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Missing cwd or paths"}, nil)
			return
		}
		if len(list) > 50 {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Cannot delete more than 50 items in one request."}, nil)
			return
		}
		rootDir, err := u.config.ResolveAllowedPath(body.Cwd, true, "write")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		deleted := make([]string, 0, len(list))
		for _, item := range list {
			raw := strings.TrimSpace(item)
			if raw == "" {
				continue
			}
			cand := raw
			if !filepath.IsAbs(cand) {
				cand = filepath.Join(rootDir, cand)
			}
			resolved, err := u.config.ResolveAllowedPath(cand, true, "write")
			if err != nil || !core.IsPathInside(rootDir, resolved) || core.IsPathInside(resolved, rootDir) {
				core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Refused to delete outside or at project root: " + raw}, nil)
				return
			}
			if err := os.RemoveAll(resolved); err != nil {
				core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
				return
			}
			deleted = append(deleted, resolved)
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted, "count": len(deleted)}, nil)

	// Remote Workbench: Safe root .env secret upsert
	case r.Method == http.MethodPost && p == "/api/ui/workspace/env-secret":
		if !u.config.Capabilities().Writes {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "File writes are disabled in LocalMCP permissions."}, nil)
			return
		}
		var body struct {
			Cwd     string `json:"cwd"`
			EnvFile string `json:"envFile"`
			Key     string `json:"key"`
			Value   string `json:"value"`
		}
		if err := readJSONBody(r, &body); err != nil {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		if strings.TrimSpace(body.Cwd) == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Missing cwd"}, nil)
			return
		}
		if body.EnvFile != "" && strings.TrimSpace(body.EnvFile) != ".env" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Only root .env is allowed"}, nil)
			return
		}
		key := strings.TrimSpace(body.Key)
		if !envSecretKeyRe.MatchString(key) {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid environment variable name"}, nil)
			return
		}
		if body.Value == "" || len(body.Value) > 32*1024 {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Secret value must be 1B..32KB"}, nil)
			return
		}
		resolvedCwd, err := u.config.ResolveAllowedPath(body.Cwd, true, "write")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		envPath := filepath.Join(resolvedCwd, ".env")
		existing, _ := core.ParseDotEnv(envPath)
		if existing == nil {
			existing = make(map[string]string)
		}
		existing[key] = body.Value
		if err := core.WriteDotEnv(envPath, existing); err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		core.SendJSON(w, http.StatusOK, map[string]any{"ok": true, "key": key, "envFile": ".env"}, nil)

	// Remote Workbench: Sandboxed HTML preview
	case r.Method == http.MethodGet && p == "/api/ui/workspace/html-preview":
		rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
		if rawPath == "" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Missing path"}, nil)
			return
		}
		realPath, err := u.config.ResolveAllowedPath(rawPath, true, "read")
		if err != nil {
			core.SendJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		st, err := os.Stat(realPath)
		if err != nil || st.IsDir() {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Target is not a file"}, nil)
			return
		}
		ext := strings.ToLower(filepath.Ext(realPath))
		if ext != ".html" && ext != ".htm" {
			core.SendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Only HTML files are supported"}, nil)
			return
		}
		if st.Size() > 512*1024 {
			core.SendJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "HTML file exceeds 512 KB preview limit"}, nil)
			return
		}
		rawHTML, err := os.ReadFile(realPath)
		if err != nil {
			core.SendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()}, nil)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline' data:; script-src 'unsafe-inline'; img-src data: blob:; font-src data:;")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(rawHTML)

	default:
		core.SendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Unknown UI API endpoint: " + p}, nil)
	}
}

func (u *Router) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	clientID, ch := u.streams.Register(r.URL.Query().Get("clientId"))
	defer u.streams.Unregister(clientID)

	var writeMu sync.Mutex
	writeJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteJSON(v)
	}

	done := make(chan struct{})
	defer close(done)

	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case ev := <-ch:
				if err := writeJSON(ev.Data); err != nil {
					return
				}
			case <-ticker.C:
				if err := writeJSON(map[string]any{"type": "ping", "ts": time.Now().UnixMilli()}); err != nil {
					return
				}
			}
		}
	}()

	_ = writeJSON(map[string]any{"type": "ready", "clientId": clientID, "ts": time.Now().UnixMilli()})
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg map[string]any
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		switch msg["type"] {
		case "ping":
			_ = writeJSON(map[string]any{"type": "pong", "ts": time.Now().UnixMilli()})
		case "subscribe":
			sk, _ := msg["sessionKey"].(string)
			if sk == "" {
				sk, _ = msg["sessionId"].(string)
			}
			if sk == "" {
				sk, _ = msg["detail"].(string)
			}
			u.streams.SubscribeSession(clientID, sk)
			_ = writeJSON(map[string]any{"type": "subscribed", "ok": true, "sessionKey": sk})
		case "rpc":
			method, _ := msg["method"].(string)
			params, _ := msg["params"].(map[string]any)
			status, okFlag, resData := u.executeRPC(method, params)
			_ = writeJSON(map[string]any{
				"type":   "rpc_res",
				"reqId":  msg["reqId"],
				"status": status,
				"ok":     okFlag,
				"data":   resData,
			})
		}
	}
}
