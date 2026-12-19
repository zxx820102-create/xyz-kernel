#!/usr/bin/env bash
# Zero-dependency verified installer for xyz-memory (macOS & Linux).
# Downloads the matching GitHub Release binary + SHA256SUMS.txt, verifies SHA-256,
# and installs into ${XYZ_INSTALL_DIR:-$HOME/.local/bin}/xyz-memory.
set -euo pipefail

REPO="${XYZ_REPO:-zxx820102-create/xyz-kernel}"
VERSION="${XYZ_VERSION:-v1.0.0-alpha.3}"
INSTALL_DIR="${XYZ_INSTALL_DIR:-$HOME/.local/bin}"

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
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "Downloading ${ASSET} (${VERSION})..."
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP}/${ASSET}"
curl -fsSL "${BASE_URL}/SHA256SUMS.txt" -o "${TMP}/SHA256SUMS.txt"

EXPECTED="$(awk -v f="${ASSET}" '$2 == f || $2 == "*"f {print $1}' "${TMP}/SHA256SUMS.txt")"
if [ -z "$EXPECTED" ]; then
  echo "ERROR: ${ASSET} not found in SHA256SUMS.txt" >&2
  exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "${TMP}/${ASSET}" | awk '{print $1}')"
else
  ACTUAL="$(shasum -a 256 "${TMP}/${ASSET}" | awk '{print $1}')"
fi

if [ "$ACTUAL" != "$EXPECTED" ]; then
  echo "ERROR: SHA-256 mismatch! expected=${EXPECTED} actual=${ACTUAL}" >&2
  exit 1
fi

mkdir -p "$INSTALL_DIR"
install -m 0755 "${TMP}/${ASSET}" "${INSTALL_DIR}/xyz-memory"
echo "Verified & installed: ${INSTALL_DIR}/xyz-memory"
echo "Next: run 'xyz-memory start' (and add ${INSTALL_DIR} to PATH if needed)."
