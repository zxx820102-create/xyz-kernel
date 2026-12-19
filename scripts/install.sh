#!/usr/bin/env bash
# Zero-dependency verified installer for xyz-memory (macOS & Linux).
# Downloads the matching GitHub Release binary + SHA256SUMS.txt, verifies SHA-256,
# and installs into ${XYZ_INSTALL_DIR:-$HOME/.local/bin}/xyz-memory.
set -euo pipefail

REPO="${XYZ_REPO:-zxx820102-create/xyz-kernel}"
VERSION="${XYZ_VERSION:-v1.0.0-alpha.3}"
INSTALL_DIR="${XYZ_INSTALL_DIR:-$HOME/.local/bin}"
TARGET="$INSTALL_DIR/xyz-memory"

if [[ $# -gt 1 || ( $# -eq 1 && $1 != --force ) ]]; then
  echo "Usage: bash scripts/install.sh [--force]" >&2
  exit 2
fi

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum < "$1"
  else
    shasum -a 256 < "$1"
  fi | awk '{print $1}'
}

target_digest() {
  if [[ -L "$TARGET" || ( -e "$TARGET" && ! -f "$TARGET" ) ]]; then
    echo "Refusing to replace a link or special file at $TARGET. Choose another XYZ_INSTALL_DIR." >&2
    return 1
  fi
  if [[ -f "$TARGET" && ${1:-} != --force ]]; then
    sha256 "$TARGET" || {
      echo "Cannot read $TARGET. Choose another XYZ_INSTALL_DIR or pass --force to replace it." >&2
      return 1
    }
  fi
}

# Allow about five seconds without depending on timeout(1). Capture to a
# file so a child inheriting stdout cannot hold the installer's pipe open.
probe_version() {
  "$TARGET" --version </dev/null >"$TMP/version" 2>/dev/null &
  pid=$!
  ticks=50
  while kill -0 "$pid" 2>/dev/null; do
    if [ "$ticks" -eq 0 ]; then
      kill -KILL "$pid" 2>/dev/null || :
      wait "$pid" 2>/dev/null || :
      return 1
    fi
    sleep 0.1
    ticks=$((ticks - 1))
  done
  wait "$pid" 2>/dev/null || return 1
  cat "$TMP/version"
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# Check before downloading. A filename or usage message alone is ambiguous.
before=$(target_digest "$@")
if [[ -n $before ]]; then
  pattern='^xyz-memory [^[:space:]]+ \(github\.com/zxx820102-create/xyz-kernel\)$'
  if ! current=$(probe_version) || ! [[ $current =~ $pattern ]]; then
    echo "Refusing to overwrite $TARGET: --version did not identify an xyz-kernel build." >&2
    echo "Set XYZ_INSTALL_DIR to a different directory or run bash scripts/install.sh --force to replace it." >&2
    exit 1
  fi
fi

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$OS" in
  darwin|linux) ;;
  *) echo "Unsupported OS: $OS (download Windows .exe from GitHub Releases)" >&2; exit 1 ;;
esac
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

ASSET="xyz-memory-${OS}-${ARCH}"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"

echo "Downloading ${ASSET} (${VERSION})..."
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP}/${ASSET}"
curl -fsSL "${BASE_URL}/SHA256SUMS.txt" -o "${TMP}/SHA256SUMS.txt"

EXPECTED="$(awk -v f="${ASSET}" '$2 == f || $2 == "*"f {print $1}' "${TMP}/SHA256SUMS.txt")"
if [ -z "$EXPECTED" ]; then
  echo "ERROR: ${ASSET} not found in SHA256SUMS.txt" >&2
  exit 1
fi

ACTUAL="$(sha256 "${TMP}/${ASSET}")"

if [ "$ACTUAL" != "$EXPECTED" ]; then
  echo "ERROR: SHA-256 mismatch! expected=${EXPECTED} actual=${ACTUAL}" >&2
  exit 1
fi

mkdir -p "$INSTALL_DIR"
# Don't apply an earlier version check to a file that changed during download.
after=$(target_digest "$@")
if [[ "$before" != "$after" ]]; then
  echo "Refusing to overwrite $TARGET: it changed during download. Check it and retry." >&2
  exit 1
fi
install -m 0755 "${TMP}/${ASSET}" "$TARGET"
echo "Verified & installed: $TARGET"
printf 'Next: run %q start\n' "$TARGET"
