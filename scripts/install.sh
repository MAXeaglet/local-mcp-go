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
  ZIP_NAME="LocalMCP-darwin-${ARCH}.app.zip"
  echo "Downloading ${ZIP_NAME} from ${REPO} (${VERSION})..."
  if curl -fsSL "${BASE_URL}/${ZIP_NAME}" -o "${TMP_DIR}/${ZIP_NAME}"; then
    unzip -q "${TMP_DIR}/${ZIP_NAME}" -d "${TMP_DIR}/app"
    APP_DST="/Applications/LocalMCP.app"
    rm -rf "${APP_DST}" 2>/dev/null || sudo rm -rf "${APP_DST}"
    cp -R "${TMP_DIR}/app/LocalMCP.app" "${APP_DST}" 2>/dev/null || sudo cp -R "${TMP_DIR}/app/LocalMCP.app" "${APP_DST}"
    chmod +x "${APP_DST}/Contents/MacOS/localmcp"
    xattr -dr com.apple.quarantine "${APP_DST}" 2>/dev/null || true

    if [ -w "/usr/local/bin" ]; then
      ln -sf "${APP_DST}/Contents/MacOS/localmcp" /usr/local/bin/localmcp
      CLI_PATH="/usr/local/bin/localmcp"
    else
      mkdir -p "${HOME}/.local/bin"
      ln -sf "${APP_DST}/Contents/MacOS/localmcp" "${HOME}/.local/bin/localmcp"
      CLI_PATH="${HOME}/.local/bin/localmcp"
    fi

    echo "Installed LocalMCP.app -> ${APP_DST}"
    echo "CLI symlink            -> ${CLI_PATH}"
    echo "Launch via Spotlight/Applications or run: localmcp start"
  else
    BIN_NAME="localmcp-darwin-${ARCH}"
    echo "App bundle not found; falling back to binary ${BIN_NAME}..."
    mkdir -p "${HOME}/.local/bin"
    curl -fsSL "${BASE_URL}/${BIN_NAME}" -o "${HOME}/.local/bin/localmcp"
    chmod +x "${HOME}/.local/bin/localmcp"
    xattr -d com.apple.quarantine "${HOME}/.local/bin/localmcp" 2>/dev/null || true
    echo "Installed -> ${HOME}/.local/bin/localmcp"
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
