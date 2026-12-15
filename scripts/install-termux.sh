#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

# LocalMCP Go Termux installer (Android arm64 / amd64)
REPO="${LOCALMCP_REPO:-x500x/local-mcp-go}"
PREFIX_DIR="${PREFIX:-/data/data/com.termux/files/usr}"
BIN_DIR="${PREFIX_DIR}/bin"
TARGET="${BIN_DIR}/localmcp"

ARCH_RAW="$(uname -m)"
case "${ARCH_RAW}" in
  aarch64|arm64) ASSET="localmcp-android-arm64" ;;
  x86_64|amd64)  ASSET="localmcp-linux-amd64" ;;
  *)
    echo "Unsupported architecture: ${ARCH_RAW}" >&2
    exit 1
    ;;
esac

URL="https://github.com/${REPO}/releases/latest/download/${ASSET}"

mkdir -p "${BIN_DIR}"
echo "Downloading ${ASSET} from ${URL}..."
curl -fL --retry 3 -o "${TARGET}.tmp" "${URL}"
chmod 755 "${TARGET}.tmp"
mv -f "${TARGET}.tmp" "${TARGET}"

echo ""
echo "Installed LocalMCP Go to ${TARGET}"
"${TARGET}" --version
echo ""
echo "Quick start (Termux):"
echo "  localmcp start --full-control --root \"\${HOME}\""
echo "  # Or grant shared storage first: termux-setup-storage"
echo "  localmcp start --full-control --root /sdcard"
