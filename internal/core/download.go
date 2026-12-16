package core

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DownloadProgress describes real-time download progress for UI/CLI reporting.
type DownloadProgress struct {
	Name             string `json:"name,omitempty"`
	Source           string `json:"source,omitempty"`
	Attempt          int    `json:"attempt,omitempty"`
	TotalAttempts    int    `json:"totalAttempts,omitempty"`
	DownloadedBytes  int64  `json:"downloadedBytes,omitempty"`
	TotalBytes       int64  `json:"totalBytes,omitempty"`
	Percent          int    `json:"percent,omitempty"`
	SpeedBytesPerSec int64  `json:"speedBytesPerSec,omitempty"`
	Stage            string `json:"stage,omitempty"` // connecting, downloading, extracting, retrying
	Message          string `json:"message,omitempty"`
}

// DownloadOptions configures resilient multi-source downloading.
type DownloadOptions struct {
	Name                 string
	URL                  string
	DestPath             string
	ManualDest           string // optional final path shown in manual workaround hint when downloading to a temp archive
	MaxBytes             int64
	MinBytes             int64
	ExpectBinary         bool
	ExtractCompanionDLLs bool   // when extracting a zip, also extract sibling *.dll files into DestPath's directory
	ArchiveFormat        string // "", "zip", or "gzip"
	StallTimeout         time.Duration
	OnProgress           func(DownloadProgress)
}

// DownloadResult summarizes a completed download.
type DownloadResult struct {
	Source string
	Bytes  int64
	SHA256 string
}

type downloadCandidate struct {
	Label        string
	URL          string
	MirrorPrefix string
	Direct       bool
}

var (
	defaultGitHubMirrors = []string{
		"https://gh-proxy.com/",
		"https://ghfast.top/",
		"https://ghproxy.net/",
		"https://mirror.ghproxy.com/",
	}

	preferredMirrorMu sync.RWMutex
	preferredMirror   string // "" = none remembered, "direct" = direct worked, or mirror prefix URL
)

func rememberDownloadSource(c downloadCandidate) {
	preferredMirrorMu.Lock()
	if c.Direct {
		preferredMirror = "direct"
	} else if c.MirrorPrefix != "" {
		preferredMirror = c.MirrorPrefix
	}
	preferredMirrorMu.Unlock()
}

func getRememberedDownloadSource() string {
	preferredMirrorMu.RLock()
	v := preferredMirror
	preferredMirrorMu.RUnlock()
	return v
}

func resetRememberedDownloadSource() {
	preferredMirrorMu.Lock()
	preferredMirror = ""
	preferredMirrorMu.Unlock()
}

func isGitHubDownloadURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || host == "raw.githubusercontent.com" || host == "objects.githubusercontent.com" || host == "release-assets.githubusercontent.com"
}

func normalizeMirrorPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return ""
	}
	if !strings.HasSuffix(s, "/") {
		s += "/"
	}
	return s
}

func mirrorLabel(prefix string) string {
	u, err := url.Parse(prefix)
	if err == nil && u.Host != "" {
		return u.Host
	}
	return strings.TrimRight(prefix, "/")
}

func parseCustomGitHubMirrors() (mirrors []string, disabled bool) {
	raw := strings.TrimSpace(os.Getenv("LOCALMCP_GITHUB_MIRROR"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("LOCAL_MCP_GITHUB_MIRROR"))
	}
	if raw == "" {
		return nil, false
	}
	switch strings.ToLower(raw) {
	case "0", "false", "off", "no", "none", "direct":
		return nil, true
	}
	for _, part := range strings.Split(raw, ",") {
		if p := normalizeMirrorPrefix(part); p != "" {
			mirrors = append(mirrors, p)
		}
	}
	return mirrors, false
}

// buildGitHubDownloadCandidates builds an ordered list of download candidates for rawURL.
// Priority:
//  1. Explicit user-configured LOCALMCP_GITHUB_MIRROR(s)
//  2. Recently successful source (if remembered and valid)
//  3. Direct GitHub URL (via system proxy if configured)
//  4. Built-in public GitHub acceleration mirrors (unless disabled)
func buildGitHubDownloadCandidates(rawURL string) []downloadCandidate {
	rawURL = strings.TrimSpace(rawURL)
	direct := downloadCandidate{
		Label:  "direct",
		URL:    rawURL,
		Direct: true,
	}
	if !isGitHubDownloadURL(rawURL) {
		return []downloadCandidate{direct}
	}

	customMirrors, disabled := parseCustomGitHubMirrors()
	if disabled {
		return []downloadCandidate{direct}
	}

	seen := make(map[string]bool, 8)
	out := make([]downloadCandidate, 0, 8)
	add := func(c downloadCandidate) {
		if c.URL == "" || seen[c.URL] {
			return
		}
		seen[c.URL] = true
		out = append(out, c)
	}
	makeMirror := func(prefix string) downloadCandidate {
		return downloadCandidate{
			Label:        mirrorLabel(prefix),
			URL:          prefix + rawURL,
			MirrorPrefix: prefix,
		}
	}

	// 1. Explicit custom mirrors first.
	for _, m := range customMirrors {
		add(makeMirror(m))
	}

	// 2. Remembered working source (skip if system proxy is active and direct should lead).
	hasProxy := DetectSystemProxy().HasProxy()
	remembered := getRememberedDownloadSource()
	if remembered == "direct" || hasProxy {
		add(direct)
	} else if remembered != "" {
		add(makeMirror(remembered))
	}

	// 3. Direct URL.
	add(direct)

	// 4. Built-in mirrors.
	for _, m := range defaultGitHubMirrors {
		add(makeMirror(m))
	}
	return out
}

// newDownloadHTTPClient constructs an HTTP client that respects env + OS system proxy
// and uses bounded dial/TLS/header timeouts without prematurely killing long transfers.
func newDownloadHTTPClient(dialTimeout, headerTimeout time.Duration) *http.Client {
	if dialTimeout <= 0 {
		dialTimeout = 8 * time.Second
	}
	if headerTimeout <= 0 {
		headerTimeout = 12 * time.Second
	}
	dialer := &net.Dialer{
		Timeout:   dialTimeout,
		KeepAlive: 30 * time.Second,
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = dialer.DialContext
	tr.TLSHandshakeTimeout = dialTimeout
	tr.ResponseHeaderTimeout = headerTimeout
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		if u, err := http.ProxyFromEnvironment(req); err == nil && u != nil {
			return u, nil
		}
		p := DetectSystemProxy()
		if !p.HasProxy() {
			return nil, nil
		}
		raw := p.HTTPSProxy
		if req.URL != nil && req.URL.Scheme == "http" && p.HTTPProxy != "" {
			raw = p.HTTPProxy
		}
		if raw == "" {
			raw = p.EffectiveURL()
		}
		return url.Parse(raw)
	}
	return &http.Client{Transport: tr}
}

func isHTMLResponse(contentType string, head []byte) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if strings.HasPrefix(ct, "text/html") {
		return true
	}
	trimmed := strings.ToLower(strings.TrimSpace(string(head)))
	return strings.HasPrefix(trimmed, "<!doctype html") || strings.HasPrefix(trimmed, "<html")
}

func shortDownloadErr(err error) string {
	if err == nil {
		return ""
	}
	s := RedactProxyURL(strings.TrimSpace(err.Error()))
	if len(s) > 160 {
		s = s[:160] + "..."
	}
	return s
}

func formatDownloadFailure(name, rawURL, destPath string, attempts []string) error {
	var b strings.Builder
	if len(attempts) > 0 {
		b.WriteString(strings.Join(attempts, "; "))
	} else {
		b.WriteString("all download sources failed")
	}
	b.WriteString("\n")
	if destPath != "" {
		fmt.Fprintf(&b, "Manual workaround: download %s and place it at %s (or enable system proxy / set LOCALMCP_GITHUB_MIRROR).", rawURL, destPath)
	} else {
		fmt.Fprintf(&b, "Manual workaround: enable system proxy or set LOCALMCP_GITHUB_MIRROR (source: %s).", rawURL)
	}
	if name != "" {
		return fmt.Errorf("%s: %s", name, b.String())
	}
	return errors.New(b.String())
}

func candidateTimeouts(c downloadCandidate, idx, total int) (dialTimeout, headerTimeout time.Duration) {
	hasMore := idx+1 < total
	if c.Direct && hasMore && !DetectSystemProxy().HasProxy() {
		// Fail fast on unreachable direct GitHub so mirror fallback starts quickly.
		return 6 * time.Second, 10 * time.Second
	}
	return 10 * time.Second, 15 * time.Second
}

// copyStreamWithProgress reads from body into w, enforcing stallTimeout between reads
// and computing SHA-256 + first 512 bytes for content validation.
func copyStreamWithProgress(
	attemptCancel context.CancelFunc,
	body io.Reader,
	w io.Writer,
	maxBytes int64,
	totalBytes int64,
	stallTimeout time.Duration,
	onChunk func(downloaded int64, speed int64, percent int),
) (written int64, head []byte, sumHex string, err error) {
	if stallTimeout <= 0 {
		stallTimeout = 15 * time.Second
	}
	if maxBytes <= 0 {
		maxBytes = 128 * 1024 * 1024
	}
	limited := io.LimitReader(body, maxBytes)
	hasher := sha256.New()
	buf := make([]byte, 32*1024)
	head = make([]byte, 0, 512)

	startTime := time.Now()
	lastReport := time.Time{}

	stallTimer := time.AfterFunc(stallTimeout, attemptCancel)
	defer stallTimer.Stop()

	for {
		stallTimer.Reset(stallTimeout)
		n, rerr := limited.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if len(head) < 512 {
				need := 512 - len(head)
				if need > len(chunk) {
					need = len(chunk)
				}
				head = append(head, chunk[:need]...)
			}
			if _, werr := w.Write(chunk); werr != nil {
				return written, head, "", werr
			}
			_, _ = hasher.Write(chunk)
			written += int64(n)

			if onChunk != nil && (lastReport.IsZero() || time.Since(lastReport) >= 150*time.Millisecond) {
				elapsed := time.Since(startTime).Seconds()
				var speed int64
				if elapsed > 0.05 {
					speed = int64(float64(written) / elapsed)
				}
				pct := 0
				if totalBytes > 0 {
					pct = int((written * 100) / totalBytes)
					if pct > 100 {
						pct = 100
					}
				}
				onChunk(written, speed, pct)
				lastReport = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return written, head, "", rerr
		}
	}

	if onChunk != nil {
		elapsed := time.Since(startTime).Seconds()
		var speed int64
		if elapsed > 0.05 {
			speed = int64(float64(written) / elapsed)
		}
		pct := 100
		if totalBytes > 0 && written < totalBytes {
			pct = int((written * 100) / totalBytes)
		}
		onChunk(written, speed, pct)
	}
	return written, head, hex.EncodeToString(hasher.Sum(nil)), nil
}

func randomTempPath(destPath string) string {
	var rb [4]byte
	_, _ = rand.Read(rb[:])
	return destPath + "." + hex.EncodeToString(rb[:]) + ".tmp"
}

func validateArchiveMagic(format string, head []byte) error {
	switch format {
	case "zip":
		if len(head) < 4 || head[0] != 'P' || head[1] != 'K' || (head[2] != 3 && head[2] != 5 && head[2] != 7) {
			return fmt.Errorf("invalid zip archive header")
		}
	case "gzip":
		if len(head) < 2 || head[0] != 0x1f || head[1] != 0x8b {
			return fmt.Errorf("invalid gzip archive header")
		}
	}
	return nil
}

// DownloadFileWithFallback downloads a file using system proxy and GitHub mirror fallback,
// validates the downloaded content (anti-HTML + optional executable magic check),
// and atomically moves it to opts.DestPath.
func DownloadFileWithFallback(ctx context.Context, opts DownloadOptions) (DownloadResult, error) {
	candidates := buildGitHubDownloadCandidates(opts.URL)
	minBytes := opts.MinBytes
	if minBytes <= 0 {
		if opts.ExpectBinary {
			minBytes = 4
		} else {
			minBytes = 1024
		}
	}
	if err := os.MkdirAll(filepath.Dir(opts.DestPath), 0o755); err != nil {
		return DownloadResult{}, err
	}

	var attemptErrs []string
	for idx, cand := range candidates {
		if ctx.Err() != nil {
			return DownloadResult{}, ctx.Err()
		}
		stage := "connecting"
		if idx > 0 {
			stage = "retrying"
		}
		if opts.OnProgress != nil {
			opts.OnProgress(DownloadProgress{
				Name:          opts.Name,
				Source:        cand.Label,
				Attempt:       idx + 1,
				TotalAttempts: len(candidates),
				Stage:         stage,
			})
		}

		dialTimeout, headerTimeout := candidateTimeouts(cand, idx, len(candidates))
		client := newDownloadHTTPClient(dialTimeout, headerTimeout)

		attemptCtx, attemptCancel := context.WithTimeout(ctx, 5*time.Minute)
		req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, cand.URL, nil)
		if err != nil {
			attemptCancel()
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: %s", cand.Label, shortDownloadErr(err)))
			continue
		}
		req.Header.Set("User-Agent", "local-mcp-go/"+Version)

		resp, err := client.Do(req)
		if err != nil {
			attemptCancel()
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: %s", cand.Label, shortDownloadErr(err)))
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			attemptCancel()
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: HTTP %d", cand.Label, resp.StatusCode))
			continue
		}
		if (opts.ExpectBinary || opts.ArchiveFormat != "") && isHTMLResponse(resp.Header.Get("Content-Type"), nil) {
			_ = resp.Body.Close()
			attemptCancel()
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: unexpected HTML response", cand.Label))
			continue
		}

		tmpPath := randomTempPath(opts.DestPath)
		f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			_ = resp.Body.Close()
			attemptCancel()
			return DownloadResult{}, err
		}

		total := resp.ContentLength
		n, head, sumHex, copyErr := copyStreamWithProgress(
			attemptCancel,
			resp.Body,
			f,
			opts.MaxBytes,
			total,
			opts.StallTimeout,
			func(downloaded, speed int64, pct int) {
				if opts.OnProgress != nil {
					opts.OnProgress(DownloadProgress{
						Name:             opts.Name,
						Source:           cand.Label,
						Attempt:          idx + 1,
						TotalAttempts:    len(candidates),
						DownloadedBytes:  downloaded,
						TotalBytes:       total,
						Percent:          pct,
						SpeedBytesPerSec: speed,
						Stage:            "downloading",
					})
				}
			},
		)
		closeErr := f.Close()
		_ = resp.Body.Close()
		attemptCancel()

		if copyErr != nil {
			_ = os.Remove(tmpPath)
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: %s", cand.Label, shortDownloadErr(copyErr)))
			continue
		}
		if closeErr != nil {
			_ = os.Remove(tmpPath)
			return DownloadResult{}, closeErr
		}
		if n < minBytes {
			_ = os.Remove(tmpPath)
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: file too small (%d bytes)", cand.Label, n))
			continue
		}
		if (opts.ExpectBinary || opts.ArchiveFormat != "") && isHTMLResponse(resp.Header.Get("Content-Type"), head) {
			_ = os.Remove(tmpPath)
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: received HTML error page", cand.Label))
			continue
		}
		if opts.ArchiveFormat != "" {
			if err := validateArchiveMagic(opts.ArchiveFormat, head); err != nil {
				_ = os.Remove(tmpPath)
				attemptErrs = append(attemptErrs, fmt.Sprintf("%s: %s", cand.Label, err.Error()))
				continue
			}
		}
		if opts.ExpectBinary {
			if err := validateBinaryMagic(head); err != nil {
				_ = os.Remove(tmpPath)
				attemptErrs = append(attemptErrs, fmt.Sprintf("%s: %s", cand.Label, err.Error()))
				continue
			}
		}

		if err := os.Rename(tmpPath, opts.DestPath); err != nil {
			_ = os.Remove(tmpPath)
			return DownloadResult{}, err
		}
		rememberDownloadSource(cand)
		return DownloadResult{Source: cand.Label, Bytes: n, SHA256: sumHex}, nil
	}

	hintDest := opts.DestPath
	if opts.ManualDest != "" {
		hintDest = opts.ManualDest
	}
	return DownloadResult{}, formatDownloadFailure(opts.Name, opts.URL, hintDest, attemptErrs)
}

// DownloadAndExtractZipWithFallback downloads a zip archive with fallback mirrors,
// extracts targetBase, verifies its executable header, and atomically moves it to opts.DestPath.
func DownloadAndExtractZipWithFallback(ctx context.Context, opts DownloadOptions, targetBase string) (DownloadResult, error) {
	if err := os.MkdirAll(filepath.Dir(opts.DestPath), 0o755); err != nil {
		return DownloadResult{}, err
	}
	archivePath := randomTempPath(opts.DestPath) + ".zip"
	defer os.Remove(archivePath)

	archiveOpts := opts
	archiveOpts.DestPath = archivePath
	archiveOpts.ManualDest = opts.DestPath
	archiveOpts.ExpectBinary = false
	archiveOpts.ArchiveFormat = "zip"
	if archiveOpts.MinBytes <= 0 {
		archiveOpts.MinBytes = 4096
	}
	res, err := DownloadFileWithFallback(ctx, archiveOpts)
	if err != nil {
		return DownloadResult{}, err
	}

	if opts.OnProgress != nil {
		opts.OnProgress(DownloadProgress{
			Name:    opts.Name,
			Source:  res.Source,
			Percent: 100,
			Stage:   "extracting",
		})
	}

	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return DownloadResult{}, fmt.Errorf("invalid zip archive from %s: %w", res.Source, err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		if strings.EqualFold(filepath.Base(f.Name), targetBase) {
			rc, err := f.Open()
			if err != nil {
				return DownloadResult{}, err
			}
			tmpPath := randomTempPath(opts.DestPath)
			out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
			if err != nil {
				_ = rc.Close()
				return DownloadResult{}, err
			}
			n, head, sumHex, copyErr := copyStreamWithProgress(func() {}, rc, out, 128*1024*1024, 0, time.Minute, nil)
			_ = out.Close()
			_ = rc.Close()
			if copyErr != nil {
				_ = os.Remove(tmpPath)
				return DownloadResult{}, copyErr
			}
			if opts.ExpectBinary {
				if err := validateBinaryMagic(head); err != nil {
					_ = os.Remove(tmpPath)
					return DownloadResult{}, err
				}
			}
			if err := os.Rename(tmpPath, opts.DestPath); err != nil {
				_ = os.Remove(tmpPath)
				return DownloadResult{}, err
			}
			if opts.ExtractCompanionDLLs {
				targetDir := filepath.Dir(f.Name)
				destDir := filepath.Dir(opts.DestPath)
				for _, sib := range zr.File {
					if sib.FileInfo().IsDir() || filepath.Dir(sib.Name) != targetDir {
						continue
					}
					sibBase := filepath.Base(sib.Name)
					if !strings.HasSuffix(strings.ToLower(sibBase), ".dll") {
						continue
					}
					src, err := sib.Open()
					if err != nil {
						continue
					}
					sibDest := filepath.Join(destDir, sibBase)
					sibTmp := randomTempPath(sibDest)
					dst, err := os.OpenFile(sibTmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
					if err != nil {
						_ = src.Close()
						continue
					}
					_, _, _, copyErr := copyStreamWithProgress(func() {}, src, dst, 64*1024*1024, 0, time.Minute, nil)
					_ = dst.Close()
					_ = src.Close()
					if copyErr != nil {
						_ = os.Remove(sibTmp)
						continue
					}
					if err := os.Rename(sibTmp, sibDest); err != nil {
						_ = os.Remove(sibTmp)
					}
				}
			}
			return DownloadResult{Source: res.Source, Bytes: n, SHA256: sumHex}, nil
		}
	}
	return DownloadResult{}, fmt.Errorf("archive missing %s", targetBase)
}

// DownloadAndExtractTarGzWithFallback downloads a .tar.gz/.tgz archive with fallback mirrors,
// extracts targetBase, verifies its executable header, and atomically moves it to opts.DestPath.
func DownloadAndExtractTarGzWithFallback(ctx context.Context, opts DownloadOptions, targetBase string) (DownloadResult, error) {
	if err := os.MkdirAll(filepath.Dir(opts.DestPath), 0o755); err != nil {
		return DownloadResult{}, err
	}
	archivePath := randomTempPath(opts.DestPath) + ".tgz"
	defer os.Remove(archivePath)

	archiveOpts := opts
	archiveOpts.DestPath = archivePath
	archiveOpts.ManualDest = opts.DestPath
	archiveOpts.ExpectBinary = false
	archiveOpts.ArchiveFormat = "gzip"
	if archiveOpts.MinBytes <= 0 {
		archiveOpts.MinBytes = 4096
	}
	res, err := DownloadFileWithFallback(ctx, archiveOpts)
	if err != nil {
		return DownloadResult{}, err
	}

	if opts.OnProgress != nil {
		opts.OnProgress(DownloadProgress{
			Name:    opts.Name,
			Source:  res.Source,
			Percent: 100,
			Stage:   "extracting",
		})
	}

	af, err := os.Open(archivePath)
	if err != nil {
		return DownloadResult{}, err
	}
	defer af.Close()

	gz, err := gzip.NewReader(af)
	if err != nil {
		return DownloadResult{}, fmt.Errorf("invalid gzip archive from %s: %w", res.Source, err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return DownloadResult{}, err
		}
		if strings.EqualFold(filepath.Base(hdr.Name), targetBase) {
			tmpPath := randomTempPath(opts.DestPath)
			out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
			if err != nil {
				return DownloadResult{}, err
			}
			n, head, sumHex, copyErr := copyStreamWithProgress(func() {}, tr, out, 128*1024*1024, 0, time.Minute, nil)
			_ = out.Close()
			if copyErr != nil {
				_ = os.Remove(tmpPath)
				return DownloadResult{}, copyErr
			}
			if opts.ExpectBinary {
				if err := validateBinaryMagic(head); err != nil {
					_ = os.Remove(tmpPath)
					return DownloadResult{}, err
				}
			}
			if err := os.Rename(tmpPath, opts.DestPath); err != nil {
				_ = os.Remove(tmpPath)
				return DownloadResult{}, err
			}
			return DownloadResult{Source: res.Source, Bytes: n, SHA256: sumHex}, nil
		}
	}
	return DownloadResult{}, fmt.Errorf("archive missing %s", targetBase)
}

// FetchBytesWithFallback fetches small text/metadata resources (such as checksums.txt)
// using system proxy and GitHub mirror fallback.
func FetchBytesWithFallback(ctx context.Context, rawURL string, maxBytes int64) ([]byte, string, error) {
	if maxBytes <= 0 {
		maxBytes = 2 * 1024 * 1024
	}
	candidates := buildGitHubDownloadCandidates(rawURL)
	var attemptErrs []string
	for idx, cand := range candidates {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		dialTimeout, headerTimeout := candidateTimeouts(cand, idx, len(candidates))
		client := newDownloadHTTPClient(dialTimeout, headerTimeout)
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, cand.URL, nil)
		if err != nil {
			cancel()
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: %s", cand.Label, shortDownloadErr(err)))
			continue
		}
		req.Header.Set("User-Agent", "local-mcp-go/"+Version)
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: %s", cand.Label, shortDownloadErr(err)))
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			cancel()
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: HTTP %d", cand.Label, resp.StatusCode))
			continue
		}
		var buf bytes.Buffer
		_, head, _, copyErr := copyStreamWithProgress(cancel, resp.Body, &buf, maxBytes, resp.ContentLength, 12*time.Second, nil)
		_ = resp.Body.Close()
		cancel()
		if copyErr != nil {
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: %s", cand.Label, shortDownloadErr(copyErr)))
			continue
		}
		if isHTMLResponse(resp.Header.Get("Content-Type"), head) {
			attemptErrs = append(attemptErrs, fmt.Sprintf("%s: unexpected HTML response", cand.Label))
			continue
		}
		rememberDownloadSource(cand)
		return buf.Bytes(), cand.Label, nil
	}
	return nil, "", formatDownloadFailure("", rawURL, "", attemptErrs)
}
