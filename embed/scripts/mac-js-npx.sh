#!/bin/bash
# User-local Node.js install for DSH Desktop (no sudo).
# Usage: ./mac-js-npx.sh [mainland|standard]

set -euo pipefail

MODE="${1:-mainland}"
NODE_VERSION="22.19.0"
ARCH="$(uname -m)"
if [[ "$ARCH" == "arm64" ]]; then
  DIST="node-v${NODE_VERSION}-darwin-arm64.tar.gz"
  LABEL="arm64"
else
  DIST="node-v${NODE_VERSION}-darwin-x64.tar.gz"
  LABEL="x64"
fi

if [[ -n "${DSH_NODE_HOME:-}" ]]; then
  INSTALL_DIR="$DSH_NODE_HOME"
else
  INSTALL_DIR="${HOME}/Library/Application Support/DSH Desktop/runtime/node"
fi

URLS_MAINLAND=(
  "https://mirrors.huaweicloud.com/nodejs/release/v${NODE_VERSION}/${DIST}"
  "https://npmmirror.com/mirrors/node/v${NODE_VERSION}/${DIST}"
  "https://nodejs.org/dist/v${NODE_VERSION}/${DIST}"
)
URLS_STANDARD=(
  "https://nodejs.org/dist/v${NODE_VERSION}/${DIST}"
  "https://npmmirror.com/mirrors/node/v${NODE_VERSION}/${DIST}"
  "https://mirrors.huaweicloud.com/nodejs/release/v${NODE_VERSION}/${DIST}"
)

if [[ "$MODE" == "standard" ]]; then
  URLS=("${URLS_STANDARD[@]}")
else
  URLS=("${URLS_MAINLAND[@]}")
fi

echo "DSH Desktop: installing Node.js ${NODE_VERSION} (${LABEL}) to ${INSTALL_DIR}"

if command -v node >/dev/null 2>&1; then
  CURRENT="$(node --version 2>/dev/null || true)"
  echo "Existing node on PATH: ${CURRENT}"
fi

mkdir -p "$(dirname "$INSTALL_DIR")"
TEMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TEMP_DIR"' EXIT

ARCHIVE="${TEMP_DIR}/${DIST}"
ok=0
for url in "${URLS[@]}"; do
  echo "Trying ${url}"
  if curl -fL --retry 2 --progress-bar "$url" -o "$ARCHIVE"; then
    echo "Download succeeded"
    ok=1
    break
  fi
  echo "Download failed for this mirror"
done
if [[ "$ok" != "1" ]]; then
  echo "All mirrors failed. Install Node.js 22.19+ from https://nodejs.org/en/download"
  exit 1
fi

echo "Extracting..."
tar -xzf "$ARCHIVE" -C "$TEMP_DIR"
SRC="$(find "$TEMP_DIR" -maxdepth 1 -type d -name "node-v${NODE_VERSION}-darwin-*" | head -n 1)"
if [[ -z "$SRC" ]]; then
  echo "Unexpected archive layout"
  exit 1
fi

rm -rf "$INSTALL_DIR"
mkdir -p "$INSTALL_DIR"
cp -R "$SRC"/. "$INSTALL_DIR/"

BIN="${INSTALL_DIR}/bin"
export PATH="${BIN}:${PATH}"

if [[ "$MODE" != "standard" ]] && command -v npm >/dev/null 2>&1; then
  echo "Configuring npm registry to Huawei Cloud..."
  npm config set registry https://mirrors.huaweicloud.com/repository/npm || true
fi

if ! command -v node >/dev/null 2>&1 || ! command -v npx >/dev/null 2>&1; then
  echo "node/npx not on PATH after install. Bin dir: ${BIN}"
  ls -la "$BIN" || true
  exit 1
fi

echo "Node.js ready: $(node -v)  npm $(npm -v)"
npx -v || true

SHELL_RC="${HOME}/.zshrc"
if [[ -n "${SHELL:-}" && "${SHELL}" == *bash* ]]; then
  SHELL_RC="${HOME}/.bashrc"
fi
LINE="export PATH=\"${BIN}:\$PATH\""
if [[ -f "$SHELL_RC" ]] && ! grep -Fq "$BIN" "$SHELL_RC"; then
  echo "" >> "$SHELL_RC"
  echo "# DSH Desktop Node.js" >> "$SHELL_RC"
  echo "$LINE" >> "$SHELL_RC"
fi
echo "Done."
