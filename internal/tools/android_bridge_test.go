package tools

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ssesweb/local-mcp-go/internal/core"
)

func TestCaptureAudioToolAndVisibility(t *testing.T) {
	// Without android bridge on desktop, capture_audio is hidden.
	t.Setenv("LOCALMCP_ANDROID_BRIDGE", "")
	if isToolVisible("capture_audio", "win32", true) {
		t.Fatalf("capture_audio should be hidden on desktop without android bridge")
	}
	if !isToolVisible("capture_audio", "android", true) {
		t.Fatalf("capture_audio should be visible on android")
	}

	fakeWav := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), bytes.Repeat([]byte{0x00}, 32)...)
	var gotSource string
	var gotDur int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Bridge-Token") != "secret-tok" {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/audio/capture" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Source          string `json:"source"`
			DurationSeconds int    `json:"durationSeconds"`
			SampleRate      int    `json:"sampleRate"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotSource = req.Source
		gotDur = req.DurationSeconds
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("X-Audio-Source", "playback")
		w.Header().Set("X-Audio-Sample-Rate", "16000")
		w.Header().Set("X-Audio-Duration-Ms", "3000")
		w.Header().Set("X-Audio-Peak-Db", "-12.4")
		_, _ = w.Write(fakeWav)
	}))
	defer srv.Close()

	t.Setenv("LOCALMCP_ANDROID_BRIDGE", srv.URL)
	t.Setenv("LOCALMCP_ANDROID_BRIDGE_TOKEN", "secret-tok")

	tmp := t.TempDir()
	cfg := core.NewRuntimeConfig(tmp)
	cfg.UpdateState(func(st *core.ConfigState) {
		st.AllowedRoots = []string{tmp}
		st.AllowWrites = true
	})
	reg := NewRegistry(cfg, nil, nil, nil, nil, nil, nil)

	savePath := filepath.Join(tmp, "clip.wav")
	tool, ok := reg.byName["capture_audio"]
	if !ok {
		t.Fatalf("capture_audio not registered")
	}
	res := tool.Handler(map[string]any{
		"source":          "playback",
		"durationSeconds": 3,
		"sampleRate":      16000,
		"savePath":        savePath,
	}, core.AuthContext{Kind: "local"})

	if res.IsError {
		t.Fatalf("capture_audio returned error: %+v", res.Content)
	}
	if gotSource != "playback" || gotDur != 3 {
		t.Fatalf("bridge request = (%q, %d), want (playback, 3)", gotSource, gotDur)
	}
	if len(res.Content) < 2 || res.Content[0].Type != "audio" || res.Content[0].MimeType != "audio/wav" {
		t.Fatalf("unexpected MCP audio result: %+v", res.Content)
	}
	decoded, err := base64.StdEncoding.DecodeString(res.Content[0].Data)
	if err != nil || !bytes.Equal(decoded, fakeWav) {
		t.Fatalf("decoded wav mismatch: err=%v len=%d", err, len(decoded))
	}
	if !strings.Contains(res.Content[1].Text, "source=playback") || !strings.Contains(res.Content[1].Text, "peak=-12.4dBFS") {
		t.Fatalf("unexpected caption: %s", res.Content[1].Text)
	}
	saved, err := os.ReadFile(savePath)
	if err != nil || !bytes.Equal(saved, fakeWav) {
		t.Fatalf("saved wav file mismatch: err=%v len=%d", err, len(saved))
	}
}
