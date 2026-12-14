#!/usr/bin/env bash
set -euo pipefail

if [ "$(uname -s)" != "Darwin" ]; then
  echo "scripts/build-dmg.sh must be run on macOS (requires hdiutil)." >&2
  exit 1
fi

for arch in arm64 amd64; do
  ZIP="dist/LocalMCP-darwin-${arch}.zip"
  if [ ! -f "${ZIP}" ]; then
    echo "Skipping ${arch}: ${ZIP} not found (run scripts/build-all.sh first)."
    continue
  fi
  STAGE="$(mktemp -d)"
  unzip -q "${ZIP}" -d "${STAGE}"
  OUT="dist/LocalMCP-darwin-${arch}.dmg"
  rm -f "${OUT}"
  hdiutil create -volname "LocalMCP" -srcfolder "${STAGE}/LocalMCP-darwin-${arch}" -ov -format UDZO "${OUT}"
  rm -rf "${STAGE}"
  echo "Created ${OUT}"
done
