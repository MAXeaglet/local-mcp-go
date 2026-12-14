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

  ZIP_NAME="LocalMCP-darwin-${ARCH}.zip"
  echo "Downloading ${ZIP_NAME} from ${REPO} (${VERSION})..."
  if curl -fsSL "${BASE_URL}/${ZIP_NAME}" -o "${TMP_DIR}/${ZIP_NAME}"; then
    unzip -q "${TMP_DIR}/${ZIP_NAME}" -d "${TMP_DIR}/pkg"
    install -m 0755 "${TMP_DIR}/pkg/LocalMCP-darwin-${ARCH}/localmcp" "${CLI_PATH}"
  else
    BIN_NAME="localmcp-darwin-${ARCH}"
    echo "Archive not found; falling back to binary ${BIN_NAME}..."
    curl -fsSL "${BASE_URL}/${BIN_NAME}" -o "${CLI_PATH}"
    chmod +x "${CLI_PATH}"
  fi
  xattr -d com.apple.quarantine "${CLI_PATH}" 2>/dev/null || true

  CMD_DIR="${HOME}/Applications"
  CMD_PATH="${CMD_DIR}/LocalMCP.command"
  mkdir -p "${CMD_DIR}"
  cat > "${CMD_PATH}" <<EOF
#!/usr/bin/env bash
set -euo pipefail
exec "${CLI_PATH}" start "\$@"
EOF
  chmod +x "${CMD_PATH}"
  xattr -d com.apple.quarantine "${CMD_PATH}" 2>/dev/null || true

  echo "Installed CLI binary -> ${CLI_PATH}"
  echo "Installed launcher   -> ${CMD_PATH}"
  echo "Double-click ${CMD_PATH} or run: localmcp start"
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
