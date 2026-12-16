package core

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fakePlatformBinary(size int) []byte {
	if size < 16 {
		size = 16
	}
	b := bytes.Repeat([]byte{0x90}, size)
	switch runtime.GOOS {
	case "windows":
		b[0], b[1] = 'M', 'Z'
	case "linux":
		b[0], b[1], b[2], b[3] = 0x7f, 'E', 'L', 'F'
	case "darwin":
		b[0], b[1], b[2], b[3] = 0xcf, 0xfa, 0xed, 0xfe
	}
	return b
}

func TestBuildGitHubDownloadCandidates(t *testing.T) {
	resetRememberedDownloadSource()
	defer resetRememberedDownloadSource()

	raw := "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-windows-amd64.exe"

	// Non-GitHub URL should only produce direct candidate.
	nonGH := buildGitHubDownloadCandidates("https://example.com/tool.bin")
	if len(nonGH) != 1 || !nonGH[0].Direct {
		t.Fatalf("expected 1 direct candidate for non-GitHub URL, got %+v", nonGH)
	}

	// Default GitHub URL includes direct + built-in mirrors.
	t.Setenv("LOCALMCP_GITHUB_MIRROR", "")
	cands := buildGitHubDownloadCandidates(raw)
	if len(cands) < 3 {
		t.Fatalf("expected direct + built-in mirrors, got %d: %+v", len(cands), cands)
	}

	// Disabled mirrors via env.
	t.Setenv("LOCALMCP_GITHUB_MIRROR", "off")
	disabled := buildGitHubDownloadCandidates(raw)
	if len(disabled) != 1 || !disabled[0].Direct {
		t.Fatalf("expected only direct when mirrors disabled, got %+v", disabled)
	}

	// Custom mirror takes top priority.
	t.Setenv("LOCALMCP_GITHUB_MIRROR", "https://mirror.example.org")
	custom := buildGitHubDownloadCandidates(raw)
	if len(custom) < 2 || custom[0].URL != "https://mirror.example.org/"+raw {
		t.Fatalf("expected custom mirror first, got %+v", custom)
	}
}

func TestDownloadFileWithFallbackSkipsHTMLAndStall(t *testing.T) {
	resetRememberedDownloadSource()
	defer resetRememberedDownloadSource()

	goodPayload := fakePlatformBinary(4096)

	// Mirror 1: returns HTTP 200 with HTML error page (must be rejected).
	htmlMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>502 Bad Gateway</body></html>" + strings.Repeat(" ", 4096)))
	}))
	defer htmlMirror.Close()

	// Mirror 2: accepts request, sends partial bytes, then stalls (must trigger stall timeout).
	stallMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(goodPayload[:64])
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer stallMirror.Close()

	// Mirror 3: returns valid binary.
	goodMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(goodPayload)
	}))
	defer goodMirror.Close()

	t.Setenv("LOCALMCP_GITHUB_MIRROR", htmlMirror.URL+","+stallMirror.URL+","+goodMirror.URL)

	dest := filepath.Join(t.TempDir(), "bin", "tool"+exeExt())
	var stages []string
	res, err := DownloadFileWithFallback(context.Background(), DownloadOptions{
		Name:         "test-tool",
		URL:          "https://github.com/example/repo/releases/latest/download/tool",
		DestPath:     dest,
		MinBytes:     1024,
		ExpectBinary: true,
		StallTimeout: 300 * time.Millisecond,
		OnProgress: func(p DownloadProgress) {
			stages = append(stages, p.Stage)
		},
	})
	if err != nil {
		t.Fatalf("DownloadFileWithFallback failed: %v", err)
	}
	if res.Bytes != int64(len(goodPayload)) {
		t.Fatalf("downloaded bytes = %d, want %d", res.Bytes, len(goodPayload))
	}
	if !strings.Contains(res.Source, "127.0.0.1") {
		t.Fatalf("unexpected source: %q", res.Source)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, goodPayload) {
		t.Fatalf("saved file mismatch: err=%v len=%d", err, len(got))
	}
	if len(stages) == 0 {
		t.Fatalf("expected progress callbacks to be invoked")
	}
}

func TestDownloadAndExtractZipWithFallback(t *testing.T) {
	resetRememberedDownloadSource()
	defer resetRememberedDownloadSource()

	goodPayload := fakePlatformBinary(4096)
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	fw, err := zw.Create("frp_0.61.1/frpc" + exeExt())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(goodPayload); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipBytes := zipBuf.Bytes()

	// First mirror returns corrupted non-zip bytes; second returns valid zip.
	badMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("not-a-zip"), 600))
	}))
	defer badMirror.Close()

	goodMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipBytes)
	}))
	defer goodMirror.Close()

	t.Setenv("LOCALMCP_GITHUB_MIRROR", badMirror.URL+","+goodMirror.URL)

	dest := filepath.Join(t.TempDir(), "bin", "frpc"+exeExt())
	res, err := DownloadAndExtractZipWithFallback(context.Background(), DownloadOptions{
		Name:         "frpc",
		URL:          "https://github.com/fatedier/frp/releases/download/v0.61.1/frp.zip",
		DestPath:     dest,
		MinBytes:     100,
		ExpectBinary: true,
	}, "frpc"+exeExt())
	if err != nil {
		t.Fatalf("DownloadAndExtractZipWithFallback failed: %v", err)
	}
	if res.Bytes != int64(len(goodPayload)) {
		t.Fatalf("extracted bytes = %d, want %d", res.Bytes, len(goodPayload))
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, goodPayload) {
		t.Fatalf("extracted binary mismatch: err=%v len=%d", err, len(got))
	}
}

func TestExtractReleaseTagFromLocation(t *testing.T) {
	cases := map[string]string{
		"https://github.com/x500x/local-mcp-go/releases/tag/v0.2.22-go":                   "v0.2.22-go",
		"https://gh-proxy.com/https://github.com/x500x/local-mcp-go/releases/tag/v1.0.0": "v1.0.0",
		"https://github.com/x500x/local-mcp-go/releases/tag/v0.3.0?ref=latest":           "v0.3.0",
		"https://github.com/x500x/local-mcp-go/releases":                                  "",
	}
	for in, want := range cases {
		if got := extractReleaseTagFromLocation(in); got != want {
			t.Fatalf("extractReleaseTagFromLocation(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDownloadFailureIncludesManualHint(t *testing.T) {
	resetRememberedDownloadSource()
	defer resetRememberedDownloadSource()

	deadMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream down", http.StatusBadGateway)
	}))
	defer deadMirror.Close()

	// Disable built-in mirrors and point directly to dead server (non-GitHub URL).
	dest := filepath.Join(t.TempDir(), "cloudflared"+exeExt())
	_, err := DownloadFileWithFallback(context.Background(), DownloadOptions{
		Name:         "cloudflared",
		URL:          deadMirror.URL + "/cloudflared",
		DestPath:     dest,
		ExpectBinary: true,
	})
	if err == nil {
		t.Fatalf("expected error when all sources fail")
	}
	msg := err.Error()
	if !strings.Contains(msg, "HTTP 502") || !strings.Contains(msg, dest) || !strings.Contains(msg, "LOCALMCP_GITHUB_MIRROR") {
		t.Fatalf("error message missing diagnostic or manual hint: %s", msg)
	}
}

func TestDownloadAndExtractZipCompanionDLLs(t *testing.T) {
	resetRememberedDownloadSource()
	defer resetRememberedDownloadSource()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range map[string][]byte{
		"OpenSSH-Win64/ssh.exe":       fakePlatformBinary(4096),
		"OpenSSH-Win64/libcrypto.dll": bytes.Repeat([]byte("MZ"), 1024),
		"OpenSSH-Win64/README.txt":    []byte("ignore me"),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipBytes := buf.Bytes()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "ssh.exe")
	if _, err := DownloadAndExtractZipWithFallback(context.Background(), DownloadOptions{
		Name:                 "ssh",
		URL:                  srv.URL + "/OpenSSH-Win64.zip",
		DestPath:             dest,
		MinBytes:             100,
		ExpectBinary:         true,
		ExtractCompanionDLLs: true,
	}, "ssh.exe"); err != nil {
		t.Fatalf("DownloadAndExtractZipWithFallback failed: %v", err)
	}

	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("expected ssh.exe to be extracted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "libcrypto.dll")); err != nil {
		t.Fatalf("expected companion libcrypto.dll to be extracted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "README.txt")); !os.IsNotExist(err) {
		t.Fatalf("did not expect README.txt to be extracted")
	}
}

func TestResolveTunnelBinaryPrefersNativeLibDirForFrpc(t *testing.T) {
	nativeDir := t.TempDir()
	artDir := t.TempDir()
	t.Setenv("LOCALMCP_NATIVE_LIB_DIR", nativeDir)

	nativeBin := filepath.Join(nativeDir, "libfrpc.so")
	if err := os.WriteFile(nativeBin, fakePlatformBinary(2048), 0o755); err != nil {
		t.Fatal(err)
	}
	artBin := filepath.Join(artDir, "bin", "frpc"+exeExt())
	if err := os.MkdirAll(filepath.Dir(artBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artBin, fakePlatformBinary(2048), 0o755); err != nil {
		t.Fatal(err)
	}

	got := ResolveTunnelBinary(artDir, "frpc")
	if got != nativeBin {
		t.Fatalf("expected native libfrpc.so %q, got %q", nativeBin, got)
	}
}

func TestDetectTunnelProvidersSSHAlwaysAvailable(t *testing.T) {
	providers := DetectTunnelProviders(t.TempDir())
	found := map[string]TunnelProviderInfo{}
	for _, p := range providers {
		found[p.ID] = p
	}
	for _, id := range []string{"tunnl_gg", "localhost_run"} {
		p, ok := found[id]
		if !ok {
			t.Fatalf("missing provider %s", id)
		}
		if !p.Available {
			t.Fatalf("expected %s to be available (auto-download or built-in SSH)", id)
		}
	}
}

