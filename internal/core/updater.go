package core

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ssesweb/local-mcp-go/internal/i18n"
)

const (
	DefaultUpdateRepo    = "x500x/local-mcp-go"
	UpstreamFallbackRepo = "ssesweb/local-mcp"
)

// SelfUpdateStatus describes both release check info and live self-update download/apply progress.
type SelfUpdateStatus struct {
	OK              bool   `json:"ok"`
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	LatestUpstream  string `json:"latestUpstream,omitempty"`
	HasUpdate       bool   `json:"hasUpdate"`
	UpdateAvailable bool   `json:"updateAvailable"`
	CanSelfUpdate   bool   `json:"canSelfUpdate"`
	Repo            string `json:"repo"`
	AssetName       string `json:"assetName,omitempty"`
	AssetSize       int64  `json:"assetSize,omitempty"`
	DownloadURL     string `json:"downloadUrl,omitempty"`
	ChecksumURL     string `json:"checksumUrl,omitempty"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	ReleaseNotes    string `json:"releaseNotes,omitempty"`
	PublishedAt     string `json:"publishedAt,omitempty"`
	CheckedAt       string `json:"checkedAt"`
	State           string `json:"state"` // idle, checking, downloading, verifying, applying, restarting, updated, error
	DownloadedBytes int64  `json:"downloadedBytes,omitempty"`
	TotalBytes      int64  `json:"totalBytes,omitempty"`
	Percent         int    `json:"percent,omitempty"`
	Error           string `json:"error,omitempty"`
}

type githubReleasePayload struct {
	TagName     string `json:"tag_name"`
	HTMLURL     string `json:"html_url"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

var (
	updaterMu      sync.RWMutex
	updaterState   = SelfUpdateStatus{OK: true, CurrentVersion: Version, LatestVersion: Version, State: "idle", Repo: DefaultUpdateRepo}
	updaterBusy    bool
	restartHookMu  sync.RWMutex
	restartHookFn  func()
)

// SetRestartHook registers the process-level graceful restart callback (wired by cmd/localmcp/main.go).
func SetRestartHook(fn func()) {
	restartHookMu.Lock()
	restartHookFn = fn
	restartHookMu.Unlock()
}

// TriggerRestart invokes the registered restart hook asynchronously if configured.
func TriggerRestart() bool {
	restartHookMu.RLock()
	fn := restartHookFn
	restartHookMu.RUnlock()
	if fn == nil {
		return false
	}
	go fn()
	return true
}

// GetSelfUpdateStatus returns a snapshot of the current update/download status.
func GetSelfUpdateStatus() SelfUpdateStatus {
	updaterMu.RLock()
	defer updaterMu.RUnlock()
	st := updaterState
	if st.CurrentVersion == "" {
		st.CurrentVersion = Version
	}
	if st.State == "" {
		st.State = "idle"
	}
	return st
}

func setUpdaterState(fn func(*SelfUpdateStatus)) SelfUpdateStatus {
	updaterMu.Lock()
	fn(&updaterState)
	snap := updaterState
	updaterMu.Unlock()
	return snap
}

func updateRepo() string {
	if v := strings.TrimSpace(os.Getenv("LOCALMCP_UPDATE_REPO")); v != "" {
		return v
	}
	return DefaultUpdateRepo
}

func updateAPIBase() string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("LOCALMCP_UPDATE_API_BASE")), "/"); v != "" {
		return v
	}
	return "https://api.github.com"
}

// CompareVersions compares two semver strings (stripping leading "v" and prerelease/build suffix like "-go").
// Returns 1 if a > b, -1 if a < b, 0 if equal.
func CompareVersions(a, b string) int {
	parse := func(v string) [3]int {
		v = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V"))
		if idx := strings.IndexAny(v, "-+"); idx >= 0 {
			v = v[:idx]
		}
		parts := strings.Split(v, ".")
		var out [3]int
		for i := 0; i < 3 && i < len(parts); i++ {
			n, _ := strconv.Atoi(strings.TrimSpace(parts[i]))
			out[i] = n
		}
		return out
	}
	pa, pb := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func expectedAssetNames() []string {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	candidates := []string{
		fmt.Sprintf("localmcp-%s-%s%s", runtime.GOOS, runtime.GOARCH, ext),
		fmt.Sprintf("localmcp_%s_%s%s", runtime.GOOS, runtime.GOARCH, ext),
		fmt.Sprintf("local-mcp-go-%s-%s%s", runtime.GOOS, runtime.GOARCH, ext),
	}
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		candidates = append(candidates, "localmcp.exe")
	}
	return candidates
}

func fetchGithubLatestRelease(ctx context.Context, apiBase, repo string) (*githubReleasePayload, int, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	url := fmt.Sprintf("%s/repos/%s/releases/latest", apiBase, repo)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "local-mcp-go/"+Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var rel githubReleasePayload
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, resp.StatusCode, err
	}
	return &rel, resp.StatusCode, nil
}

// CheckSelfUpdate queries GitHub Releases for the configured repo (default x500x/local-mcp-go),
// falling back to ssesweb/local-mcp if the Go repo has no published release yet.
func CheckSelfUpdate(ctx context.Context) SelfUpdateStatus {
	repo := updateRepo()
	apiBase := updateAPIBase()
	now := time.Now().UTC().Format(time.RFC3339)

	st := SelfUpdateStatus{
		OK:             true,
		CurrentVersion: Version,
		LatestVersion:  Version,
		Repo:           repo,
		ReleaseURL:     "https://github.com/" + repo + "/releases/latest",
		CheckedAt:      now,
		State:          "idle",
	}

	rel, statusCode, err := fetchGithubLatestRelease(ctx, apiBase, repo)
	if err != nil && statusCode == http.StatusNotFound && repo != UpstreamFallbackRepo && os.Getenv("LOCALMCP_UPDATE_REPO") == "" {
		// No GitHub Release published on x500x/local-mcp-go yet; fall back to upstream for version visibility.
		if upRel, _, upErr := fetchGithubLatestRelease(ctx, apiBase, UpstreamFallbackRepo); upErr == nil {
			rel = upRel
			repo = UpstreamFallbackRepo
			st.Repo = repo
			st.ReleaseURL = upRel.HTMLURL
			err = nil
		}
	}
	if err != nil {
		st.OK = false
		st.State = "error"
		st.Error = i18n.T("updater.err.check_failed", err.Error())
		setUpdaterState(func(cur *SelfUpdateStatus) {
			if !updaterBusy {
				*cur = st
			}
		})
		return st
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if latest != "" {
		st.LatestVersion = latest
		st.LatestUpstream = latest
		st.HasUpdate = CompareVersions(latest, Version) > 0
		st.UpdateAvailable = st.HasUpdate
	}
	if rel.HTMLURL != "" {
		st.ReleaseURL = rel.HTMLURL
	}
	st.PublishedAt = rel.PublishedAt
	if cut, truncated := TruncateUTF8Bytes(rel.Body, 1200); truncated {
		st.ReleaseNotes = strings.TrimSpace(cut) + "..."
	} else {
		st.ReleaseNotes = strings.TrimSpace(rel.Body)
	}

	wantAssets := expectedAssetNames()
	for _, a := range rel.Assets {
		lower := strings.ToLower(a.Name)
		if lower == "checksums.txt" || lower == "sha256sums.txt" {
			st.ChecksumURL = a.BrowserDownloadURL
		}
		if st.DownloadURL == "" {
			for _, want := range wantAssets {
				if strings.EqualFold(a.Name, want) {
					st.AssetName = a.Name
					st.AssetSize = a.Size
					st.DownloadURL = a.BrowserDownloadURL
					st.CanSelfUpdate = true
					break
				}
			}
		}
	}

	setUpdaterState(func(cur *SelfUpdateStatus) {
		if !updaterBusy {
			*cur = st
		}
	})
	return st
}

// CleanupOldBinary removes any leftover <exe>.old file from a previous Windows hot-update.
func CleanupOldBinary() {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return
	}
	oldPath := exe + ".old"
	if _, err := os.Stat(oldPath); err == nil {
		_ = os.Remove(oldPath)
	}
}

func validateBinaryMagic(data []byte) error {
	if len(data) < 4 {
		return fmt.Errorf("downloaded binary too small (%d bytes)", len(data))
	}
	switch runtime.GOOS {
	case "windows":
		if data[0] != 'M' || data[1] != 'Z' {
			return fmt.Errorf("invalid Windows PE executable header")
		}
	case "linux":
		if data[0] != 0x7f || data[1] != 'E' || data[2] != 'L' || data[3] != 'F' {
			return fmt.Errorf("invalid Linux ELF executable header")
		}
	case "darwin":
		isMachO := (data[0] == 0xcf && data[1] == 0xfa && data[2] == 0xed && data[3] == 0xfe) ||
			(data[0] == 0xfe && data[1] == 0xed && data[2] == 0xfa && data[3] == 0xcf) ||
			(data[0] == 0xca && data[1] == 0xfe && data[2] == 0xba && data[3] == 0xbe)
		if !isMachO {
			return fmt.Errorf("invalid macOS Mach-O executable header")
		}
	}
	return nil
}

func fetchExpectedSHA256(ctx context.Context, checksumURL, assetName string) (string, error) {
	if checksumURL == "" || assetName == "" {
		return "", nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "local-mcp-go/"+Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil
	}
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 {
			hash := strings.ToLower(strings.TrimSpace(fields[0]))
			name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
			if strings.EqualFold(filepath.Base(name), assetName) && len(hash) == 64 {
				return hash, nil
			}
		}
	}
	return "", nil
}

// DownloadAndSwapBinary downloads a new binary from downloadURL, verifies its executable header
// and optional SHA-256 checksum, and atomically replaces targetExe (with rollback on failure).
func DownloadAndSwapBinary(ctx context.Context, downloadURL, checksumURL, assetName, targetExe string) error {
	if strings.TrimSpace(downloadURL) == "" {
		return fmt.Errorf("missing downloadUrl")
	}
	if targetExe == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		targetExe = exe
	}

	setUpdaterState(func(st *SelfUpdateStatus) {
		st.State = "downloading"
		st.DownloadedBytes = 0
		st.TotalBytes = 0
		st.Percent = 0
		st.Error = ""
	})

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "local-mcp-go/"+Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf(i18n.T("updater.err.download_failed"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(i18n.T("updater.err.download_http"), resp.StatusCode)
	}

	dir := filepath.Dir(targetExe)
	var rb [4]byte
	_, _ = rand.Read(rb[:])
	tmpPath := filepath.Join(dir, ".localmcp-update-"+hex.EncodeToString(rb[:])+".tmp")
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf(i18n.T("updater.err.create_temp"), err)
	}
	cleanupTmp := func() {
		_ = f.Close()
		_ = os.Remove(tmpPath)
	}

	hasher := sha256.New()
	total := resp.ContentLength
	var downloaded int64
	headerBuf := make([]byte, 0, 8)
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if len(headerBuf) < 8 {
				need := 8 - len(headerBuf)
				if need > len(chunk) {
					need = len(chunk)
				}
				headerBuf = append(headerBuf, chunk[:need]...)
			}
			if _, werr := f.Write(chunk); werr != nil {
				cleanupTmp()
				return fmt.Errorf(i18n.T("updater.err.write_temp"), werr)
			}
			_, _ = hasher.Write(chunk)
			downloaded += int64(n)
			pct := 0
			if total > 0 {
				pct = int((downloaded * 100) / total)
				if pct > 100 {
					pct = 100
				}
			}
			setUpdaterState(func(st *SelfUpdateStatus) {
				st.DownloadedBytes = downloaded
				st.TotalBytes = total
				st.Percent = pct
			})
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			cleanupTmp()
			return fmt.Errorf(i18n.T("updater.err.download_interrupted"), rerr)
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	setUpdaterState(func(st *SelfUpdateStatus) {
		st.State = "verifying"
		st.Percent = 100
	})
	if err := validateBinaryMagic(headerBuf); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf(i18n.T("updater.err.verify_failed"), err)
	}
	if checksumURL != "" && assetName != "" {
		expectedHash, err := fetchExpectedSHA256(ctx, checksumURL, assetName)
		if err == nil && expectedHash != "" {
			actualHash := hex.EncodeToString(hasher.Sum(nil))
			if !strings.EqualFold(actualHash, expectedHash) {
				_ = os.Remove(tmpPath)
				return fmt.Errorf(i18n.T("updater.err.sha256_mismatch"), expectedHash[:12], actualHash[:12])
			}
		}
	}

	setUpdaterState(func(st *SelfUpdateStatus) {
		st.State = "applying"
	})

	if runtime.GOOS == "windows" {
		oldPath := targetExe + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(targetExe, oldPath); err != nil {
			_ = os.Remove(tmpPath)
			return fmt.Errorf(i18n.T("updater.err.backup_failed"), err)
		}
		if err := os.Rename(tmpPath, targetExe); err != nil {
			_ = os.Rename(oldPath, targetExe)
			_ = os.Remove(tmpPath)
			return fmt.Errorf(i18n.T("updater.err.replace_failed"), err)
		}
	} else {
		_ = os.Chmod(tmpPath, 0o755)
		if err := os.Rename(tmpPath, targetExe); err != nil {
			_ = os.Remove(tmpPath)
			return fmt.Errorf(i18n.T("updater.err.replace_failed"), err)
		}
	}
	return nil
}

// StartSelfUpdateAsync checks for an available binary asset (or uses explicit downloadURL),
// downloads and swaps the executable, and triggers a graceful process restart.
func StartSelfUpdateAsync(downloadURL, checksumURL, assetName string, restartAfter bool) (SelfUpdateStatus, error) {
	updaterMu.Lock()
	if updaterBusy {
		snap := updaterState
		updaterMu.Unlock()
		return snap, fmt.Errorf("%s", i18n.T("updater.err.in_progress"))
	}
	updaterBusy = true
	updaterState.State = "checking"
	updaterState.Error = ""
	updaterMu.Unlock()

	ctx := context.Background()
	if strings.TrimSpace(downloadURL) == "" {
		st := CheckSelfUpdate(ctx)
		if !st.OK {
			updaterMu.Lock()
			updaterBusy = false
			updaterState = st
			updaterMu.Unlock()
			return st, fmt.Errorf("%s", st.Error)
		}
		if !st.CanSelfUpdate || st.DownloadURL == "" {
			msg := i18n.T("updater.err.no_asset", Version, st.LatestVersion, runtime.GOOS, runtime.GOARCH)
			snap := setUpdaterState(func(cur *SelfUpdateStatus) {
				updaterBusy = false
				cur.State = "error"
				cur.Error = msg
			})
			return snap, fmt.Errorf("%s", msg)
		}
		downloadURL = st.DownloadURL
		checksumURL = st.ChecksumURL
		assetName = st.AssetName
	}

	go func() {
		err := DownloadAndSwapBinary(ctx, downloadURL, checksumURL, assetName, "")
		if err != nil {
			updaterMu.Lock()
			updaterBusy = false
			updaterState.State = "error"
			updaterState.Error = err.Error()
			updaterMu.Unlock()
			return
		}
		updaterMu.Lock()
		updaterBusy = false
		if restartAfter {
			updaterState.State = "restarting"
		} else {
			updaterState.State = "updated"
		}
		updaterState.Error = ""
		updaterMu.Unlock()
		if restartAfter {
			time.Sleep(500 * time.Millisecond)
			TriggerRestart()
		}
	}()

	return GetSelfUpdateStatus(), nil
}
