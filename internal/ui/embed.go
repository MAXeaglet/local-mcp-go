package ui

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
)

// publicFS embeds static icons and presets used by the management console (/admin).
//
//go:embed all:public
var publicFS embed.FS

var (
	assetVersionOnce   sync.Once
	cachedAssetVersion string
)

// AssetVersion returns a deterministic cache-busting hash of embedded UI assets, computed lazily.
func AssetVersion() string {
	assetVersionOnce.Do(func() {
		h := sha256.New()
		_ = fs.WalkDir(publicFS, "public", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			f, err := publicFS.Open(p)
			if err != nil {
				return nil
			}
			_, _ = io.WriteString(h, p)
			_, _ = io.Copy(h, f)
			_ = f.Close()
			return nil
		})
		cachedAssetVersion = hex.EncodeToString(h.Sum(nil))[:12]
	})
	return cachedAssetVersion
}

// ServeEmbeddedAsset serves a static file from embedded public/ under /assets/.
func ServeEmbeddedAsset(w http.ResponseWriter, r *http.Request, relPath string) bool {
	clean := strings.TrimPrefix(path.Clean("/"+relPath), "/")
	if clean == "" || strings.Contains(clean, "..") {
		return false
	}
	data, err := publicFS.ReadFile("public/" + clean)
	if err != nil {
		return false
	}
	ext := strings.ToLower(path.Ext(clean))
	ct := mime.TypeByExtension(ext)
	switch ext {
	case ".js":
		ct = "application/javascript; charset=utf-8"
	case ".css":
		ct = "text/css; charset=utf-8"
	case ".svg":
		ct = "image/svg+xml"
	case ".woff2":
		ct = "font/woff2"
	case ".json":
		ct = "application/json; charset=utf-8"
	case ".ico":
		ct = "image/x-icon"
	case ".png":
		ct = "image/png"
	case ".html":
		ct = "text/html; charset=utf-8"
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
	return true
}
