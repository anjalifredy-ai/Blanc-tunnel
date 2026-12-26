#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

REPO="anjalifredy-ai/Blanc-tunnel"
ASSET="blanc-agent-android-arm64"
DEST="${PREFIX:-/data/data/com.termux/files/usr}/bin"

if [ "$(uname -m)" != "aarch64" ]; then
  echo "Blanc Tunnel Android agent requires an ARM64 (aarch64) Android device."
  exit 1
fi

if ! command -v curl >/dev/null 2>&1; then
  echo "Install curl first: pkg install curl"
  exit 1
fi

API="https://api.github.com/repos/${REPO}/releases/latest"
URL="$(curl -fsSL "$API" | { grep -oE '"browser_download_url":[[:space:]]*"[^"]*'"${ASSET}"'"' || true; } | head -n 1 | cut -d '"' -f 4)"

if [ -z "$URL" ]; then
  echo "No published release asset found."
  echo "A maintainer must push a version tag (for example v0.1.0) first."
  exit 1
fi

TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT
curl -fL "$URL" -o "$TMP"
mkdir -p "$DEST"
install -m 0755 "$TMP" "$DEST/blanc-agent"
echo "Installed: $DEST/blanc-agent"
echo "Run: blanc-agent -h"
