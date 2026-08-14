#!/bin/bash
# User-local @deepseek-ai/dsh install / run for DSH Desktop (no sudo).
# Edit this file to adapt registry, prefix, or launch flags.
#
# Usage:
#   ./mac-dsh.sh [mainland|standard] [install|web]
#   install  — npm install into $DSH_PKG_HOME
#   web      — install if missing, then exec `dsh web`
#
# Env (set by the desktop app; overridable):
#   DSH_PKG_HOME     install prefix
#   DSH_NODE_HOME    portable Node prefix (bin/ added to PATH)
#   NPM_CONFIG_CACHE npm cache directory
#   DSH_REINSTALL=1  force npm install even if already present

set -euo pipefail

MODE="${1:-mainland}"
ACTION="${2:-install}"
PKG="@deepseek-ai/dsh"

if [[ -n "${DSH_NODE_HOME:-}" ]]; then
  if [[ -d "${DSH_NODE_HOME}/bin" ]]; then
    export PATH="${DSH_NODE_HOME}/bin:${PATH}"
  else
    export PATH="${DSH_NODE_HOME}:${PATH}"
  fi
fi

if [[ -n "${DSH_PKG_HOME:-}" ]]; then
  PREFIX="$DSH_PKG_HOME"
elif [[ "$(uname -s)" == "Darwin" ]]; then
  PREFIX="${HOME}/Library/Application Support/DSH Desktop/runtime/dsh"
else
  PREFIX="${XDG_CONFIG_HOME:-$HOME/.config}/dsh-desktop/runtime/dsh"
fi

if [[ -n "${NPM_CONFIG_CACHE:-}" ]]; then
  CACHE="$NPM_CONFIG_CACHE"
else
  CACHE="$(dirname "$PREFIX")/../npm-cache"
fi

if [[ "$MODE" == "standard" ]]; then
  REGISTRY="https://registry.npmjs.org"
else
  REGISTRY="https://mirrors.huaweicloud.com/repository/npm"
fi

export npm_config_registry="$REGISTRY"
export NPM_CONFIG_REGISTRY="$REGISTRY"
export npm_config_cache="$CACHE"
export NPM_CONFIG_CACHE="$CACHE"
export npm_config_fund=true
export npm_config_audit=false
export npm_config_progress=true
export npm_config_loglevel=http
unset CI

if ! command -v npm >/dev/null 2>&1; then
  echo "npm not found on PATH. Install Node.js first."
  exit 1
fi

mkdir -p "$PREFIX" "$CACHE"
BIN="$PREFIX/node_modules/.bin/dsh"

install_dsh() {
  echo "Installing ${PKG} into ${PREFIX}"
  echo "npm $(npm -v 2>/dev/null || true)  registry: ${REGISTRY}"
  echo "正在下载依赖，日志会持续刷新…"
  (
    cd "$PREFIX"
    if [[ ! -f package.json ]]; then
      npm init -y
    fi
    # script(1) gives npm a TTY so progress/\r lines flush instead of sitting in a pipe buffer.
    if [[ ! -t 1 ]] && command -v script >/dev/null 2>&1; then
      script -q /dev/null npm install --omit=dev --no-fund --no-audit --prefer-offline --loglevel http --progress true "$PKG"
    else
      npm install --omit=dev --no-fund --no-audit --prefer-offline --loglevel http --progress true "$PKG"
    fi
  )
  if [[ ! -e "$BIN" ]]; then
    echo "install failed: missing ${BIN}"
    ls -la "$PREFIX/node_modules/@deepseek-ai/dsh" 2>/dev/null || true
    exit 1
  fi
  echo "Installed ${PKG}"
}

if [[ ! -e "$BIN" || "${DSH_REINSTALL:-}" == "1" ]]; then
  install_dsh
else
  echo "Using existing ${BIN}"
fi

if [[ "$ACTION" != "web" ]]; then
  echo "Done."
  exit 0
fi

echo "Starting: ${BIN} web"
exec "$BIN" web
