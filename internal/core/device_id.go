package core

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const deviceIDAlphabet = "0123456789abcdefghijklmnopqrstuvwxyz"

var (
	deviceIDPattern    = regexp.MustCompile(`^(?:win|mac|lin|dev)_[a-z0-9]{8,24}$`)
	profileSlugInvalid = regexp.MustCompile(`[^a-z0-9_-]+`)
)

// DeviceIdentity holds the persistent machine/instance identifier.
type DeviceIdentity struct {
	DeviceID  string `json:"deviceId"`
	CreatedAt string `json:"createdAt"`
	Platform  string `json:"platform"`
}

// DevicePrefix returns the canonical platform prefix used by LocalMCP device IDs.
func DevicePrefix(goos string) string {
	switch goos {
	case "windows", "win32":
		return "win"
	case "darwin":
		return "mac"
	case "linux":
		return "lin"
	default:
		return "dev"
	}
}

// SanitizeProfileSlug normalizes an instance profile name into a safe filesystem slug.
func SanitizeProfileSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = profileSlugInvalid.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-_")
	if len(s) > 32 {
		s = s[:32]
	}
	if s == "" || s == "default" {
		return ""
	}
	return s
}

func randomAlphaNum(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = deviceIDAlphabet[int(b)%len(deviceIDAlphabet)]
	}
	return string(out)
}

// ResolveOrCreateDeviceID loads or creates a stable device ID under artifactDir.
func ResolveOrCreateDeviceID(artifactDir, goos, instanceID string) DeviceIdentity {
	if goos == "" {
		goos = runtime.GOOS
	}
	fileName := "device-id.json"
	if slug := SanitizeProfileSlug(instanceID); slug != "" {
		fileName = "device-id-" + slug + ".json"
	}
	idPath := filepath.Join(artifactDir, fileName)
	if raw, err := os.ReadFile(idPath); err == nil {
		var ident DeviceIdentity
		if json.Unmarshal(raw, &ident) == nil && deviceIDPattern.MatchString(ident.DeviceID) {
			return ident
		}
	}
	ident := DeviceIdentity{
		DeviceID:  DevicePrefix(goos) + "_" + randomAlphaNum(12),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Platform:  goos,
	}
	_ = os.MkdirAll(artifactDir, 0o700)
	if data, err := json.MarshalIndent(ident, "", "  "); err == nil {
		_ = os.WriteFile(idPath, data, 0o600)
	}
	return ident
}
