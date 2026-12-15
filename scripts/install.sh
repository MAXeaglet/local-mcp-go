#!/usr/bin/env bash
set -euo pipefail

REPO="${LOCALMCP_REPO:-x500x/local-mcp-go}"
VERSION="${LOCALMCP_VERSION:-latest}"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
RAW_ARCH="$(uname -m)"
case "${RAW_ARCH}" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: ${RAW_ARCH}" >&2
    exit 1
    ;;
esac

if [ "${VERSION}" = "latest" ]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

if [ "${OS}" = "darwin" ]; then
  if [ -w "/usr/local/bin" ]; then
    CLI_DIR="/usr/local/bin"
  else
    CLI_DIR="${HOME}/.local/bin"
    mkdir -p "${CLI_DIR}"
  fi
  CLI_PATH="${CLI_DIR}/localmcp"

  if [ -w "/Applications" ]; then
    APP_DIR="/Applications"
  else
    APP_DIR="${HOME}/Applications"
    mkdir -p "${APP_DIR}"
  fi
  APP_DST="${APP_DIR}/LocalMCP.app"

  APP_ZIP="localmcp-darwin-${ARCH}.zip"
  echo "Downloading ${APP_ZIP} from ${REPO} (${VERSION})..."
  if curl -fsSL "${BASE_URL}/${APP_ZIP}" -o "${TMP_DIR}/${APP_ZIP}"; then
    ditto -x -k "${TMP_DIR}/${APP_ZIP}" "${TMP_DIR}/pkg"
    rm -rf "${APP_DST}"
    mv "${TMP_DIR}/pkg/LocalMCP.app" "${APP_DST}"
    xattr -dr com.apple.quarantine "${APP_DST}" 2>/dev/null || true
    ln -sf "${APP_DST}/Contents/MacOS/localmcp" "${CLI_PATH}"
    echo "Installed App -> ${APP_DST}"
    echo "Installed CLI -> ${CLI_PATH}"
    echo "Double-click ${APP_DST} or run: localmcp start"
  else
    BIN_NAME="localmcp-darwin-${ARCH}"
    echo "App archive not found; falling back to binary ${BIN_NAME}..."
    curl -fsSL "${BASE_URL}/${BIN_NAME}" -o "${CLI_PATH}"
    chmod +x "${CLI_PATH}"
    xattr -d com.apple.quarantine "${CLI_PATH}" 2>/dev/null || true
    echo "Installed CLI -> ${CLI_PATH}"
  fi
elif [ "${OS}" = "linux" ]; then
  TAR_NAME="localmcp-linux-${ARCH}.tar.gz"
  echo "Downloading ${TAR_NAME} from ${REPO} (${VERSION})..."
  if curl -fsSL "${BASE_URL}/${TAR_NAME}" -o "${TMP_DIR}/${TAR_NAME}"; then
    tar -xzf "${TMP_DIR}/${TAR_NAME}" -C "${TMP_DIR}"
    bash "${TMP_DIR}/localmcp/install-linux.sh"
  else
    BIN_NAME="localmcp-linux-${ARCH}"
    echo "Archive not found; falling back to binary ${BIN_NAME}..."
    mkdir -p "${HOME}/.local/bin"
    curl -fsSL "${BASE_URL}/${BIN_NAME}" -o "${HOME}/.local/bin/localmcp"
    chmod +x "${HOME}/.local/bin/localmcp"
    echo "Installed -> ${HOME}/.local/bin/localmcp"
  fi
else
  echo "Unsupported OS: ${OS} (use Windows .exe or macOS/Linux)" >&2
  exit 1
fi
