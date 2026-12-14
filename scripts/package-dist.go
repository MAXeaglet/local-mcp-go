//go:build ignore

package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ssesweb/local-mcp-go/internal/core"
)

func main() {
	distDir := "dist"
	iconBytes, _ := os.ReadFile(filepath.Join("internal", "ui", "public", "favicon.png"))

	for _, arch := range []string{"arm64", "amd64"} {
		binPath := filepath.Join(distDir, "localmcp-darwin-"+arch)
		if _, err := os.Stat(binPath); err == nil {
			outZip := filepath.Join(distDir, fmt.Sprintf("LocalMCP-darwin-%s.app.zip", arch))
			if err := buildMacAppZip(outZip, binPath, iconBytes); err != nil {
				fatalf("build %s: %v", outZip, err)
			}
			fmt.Println("Packaged", outZip)
		}
	}

	for _, arch := range []string{"amd64", "arm64"} {
		binPath := filepath.Join(distDir, "localmcp-linux-"+arch)
		if _, err := os.Stat(binPath); err == nil {
			outTar := filepath.Join(distDir, fmt.Sprintf("localmcp-linux-%s.tar.gz", arch))
			if err := buildLinuxTarGz(outTar, binPath, iconBytes); err != nil {
				fatalf("build %s: %v", outTar, err)
			}
			fmt.Println("Packaged", outTar)
		}
	}

	if err := writeChecksums(distDir); err != nil {
		fatalf("write checksums: %v", err)
	}
	fmt.Println("Updated", filepath.Join(distDir, "checksums.txt"))
}

func buildMacAppZip(outPath, binPath string, iconBytes []byte) error {
	binBytes, err := os.ReadFile(binPath)
	if err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	now := time.Now().UTC()

	addFile := func(name string, data []byte, mode os.FileMode) error {
		h := &zip.FileHeader{
			Name:     name,
			Method:   zip.Deflate,
			Modified: now,
		}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	infoPlist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>LocalMCP</string>
  <key>CFBundleDisplayName</key>
  <string>LocalMCP</string>
  <key>CFBundleIdentifier</key>
  <string>net.localmcp.go</string>
  <key>CFBundleVersion</key>
  <string>%s</string>
  <key>CFBundleShortVersionString</key>
  <string>%s</string>
  <key>CFBundleExecutable</key>
  <string>localmcp</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
`, core.Version, core.Version)

	installCmd := `#!/usr/bin/env bash
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
APP_SRC="${DIR}/LocalMCP.app"
APP_DST="/Applications/LocalMCP.app"

if [ ! -d "${APP_SRC}" ]; then
  echo "LocalMCP.app not found next to this script."
  exit 1
fi

echo "Installing LocalMCP.app to /Applications..."
rm -rf "${APP_DST}" 2>/dev/null || sudo rm -rf "${APP_DST}"
cp -R "${APP_SRC}" "${APP_DST}" 2>/dev/null || sudo cp -R "${APP_SRC}" "${APP_DST}"
chmod +x "${APP_DST}/Contents/MacOS/localmcp"
xattr -dr com.apple.quarantine "${APP_DST}" 2>/dev/null || true

if [ -w "/usr/local/bin" ]; then
  ln -sf "${APP_DST}/Contents/MacOS/localmcp" /usr/local/bin/localmcp
else
  mkdir -p "${HOME}/.local/bin"
  ln -sf "${APP_DST}/Contents/MacOS/localmcp" "${HOME}/.local/bin/localmcp"
fi

echo "Done! Launching LocalMCP..."
open "${APP_DST}"
`

	if err := addFile("LocalMCP.app/Contents/Info.plist", []byte(infoPlist), 0o644); err != nil {
		return err
	}
	if err := addFile("LocalMCP.app/Contents/MacOS/localmcp", binBytes, 0o755); err != nil {
		return err
	}
	if len(iconBytes) > 0 {
		if err := addFile("LocalMCP.app/Contents/Resources/icon.png", iconBytes, 0o644); err != nil {
			return err
		}
	}
	if err := addFile("Install-macOS.command", []byte(installCmd), 0o755); err != nil {
		return err
	}
	return zw.Close()
}

func buildLinuxTarGz(outPath, binPath string, iconBytes []byte) error {
	binBytes, err := os.ReadFile(binPath)
	if err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	now := time.Now().UTC()

	addFile := func(name string, data []byte, mode int64) error {
		hdr := &tar.Header{
			Name:    name,
			Mode:    mode,
			Size:    int64(len(data)),
			ModTime: now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}

	desktopEntry := `[Desktop Entry]
Type=Application
Name=LocalMCP
Comment=Local MCP Server & Multi-Engine Orchestrator
Exec=%h/.local/bin/localmcp start
Icon=localmcp
Terminal=false
Categories=Development;Utility;
`

	installSh := `#!/usr/bin/env bash
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
BIN_DIR="${HOME}/.local/bin"
APP_DIR="${HOME}/.local/share/applications"
ICON_DIR="${HOME}/.local/share/icons/hicolor/256x256/apps"

mkdir -p "${BIN_DIR}" "${APP_DIR}" "${ICON_DIR}"
install -m 0755 "${DIR}/localmcp" "${BIN_DIR}/localmcp"
if [ -f "${DIR}/icon.png" ]; then
  install -m 0644 "${DIR}/icon.png" "${ICON_DIR}/localmcp.png"
fi
sed "s|%h|${HOME}|g" "${DIR}/localmcp.desktop" > "${APP_DIR}/localmcp.desktop"
chmod 0644 "${APP_DIR}/localmcp.desktop"
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "${APP_DIR}" || true

echo "Installed to ${BIN_DIR}/localmcp and ${APP_DIR}/localmcp.desktop"
echo "Run 'localmcp start' (or add ${BIN_DIR} to PATH)."
`

	if err := addFile("localmcp/localmcp", binBytes, 0o755); err != nil {
		return err
	}
	if err := addFile("localmcp/localmcp.desktop", []byte(desktopEntry), 0o644); err != nil {
		return err
	}
	if err := addFile("localmcp/install-linux.sh", []byte(installSh), 0o755); err != nil {
		return err
	}
	if len(iconBytes) > 0 {
		if err := addFile("localmcp/icon.png", iconBytes, 0o644); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gw.Close()
}

func writeChecksums(distDir string) error {
	entries, err := os.ReadDir(distDir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if n == "checksums.txt" || strings.HasSuffix(n, ".md") {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)

	var b strings.Builder
	for _, n := range names {
		f, err := os.Open(filepath.Join(distDir, n))
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		_ = f.Close()
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(h.Sum(nil)), n)
	}
	return os.WriteFile(filepath.Join(distDir, "checksums.txt"), []byte(b.String()), 0o644)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
