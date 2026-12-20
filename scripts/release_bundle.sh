#!/usr/bin/env bash
# Cross-platform zero-dependency release packager:
# Builds darwin/arm64, darwin/amd64, windows/amd64, and linux/amd64 bundles
# with zero-terminal launchers and a verifiable SHA256SUMS.txt manifest.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/dist/releases"
rm -rf "$OUT"
mkdir -p "$OUT"

TARGETS=(
  "darwin arm64 xyz-memory"
  "darwin amd64 xyz-memory"
  "windows amd64 xyz-memory.exe"
  "linux amd64 xyz-memory"
)

for entry in "${TARGETS[@]}"; do
  read -r GOOS_T GOARCH_T BIN_NAME <<< "$entry"
  STAGE="$OUT/xyz-sovereign-studio-${GOOS_T}-${GOARCH_T}"
  mkdir -p "$STAGE"
  echo "Cross-compiling ${GOOS_T}/${GOARCH_T}..."
  (cd "$ROOT" && CGO_ENABLED=0 GOOS="$GOOS_T" GOARCH="$GOARCH_T" go build -trimpath -ldflags="-s -w" -o "$STAGE/$BIN_NAME" ./cmd/xyz-memory)
  # Short name xyz, same program; xyz-memory stays. Windows gets a copy, so any
  # future updater must replace and verify both files together.
  if [ "$GOOS_T" = "windows" ]; then cp "$STAGE/$BIN_NAME" "$STAGE/xyz.exe"; else ln -s xyz-memory "$STAGE/xyz"; fi

  if [ "$GOOS_T" = "darwin" ]; then
    cat > "$STAGE/XYZ-Sovereign-Studio.command" << 'EOF'
#!/usr/bin/env bash
DIR="$(cd "$(dirname "$0")" && pwd)"
export XYZ_MEMORY_AUTO_OPEN=1
exec "$DIR/xyz-memory" start
EOF
    chmod +x "$STAGE/XYZ-Sovereign-Studio.command"
  elif [ "$GOOS_T" = "windows" ]; then
    cat > "$STAGE/XYZ-Sovereign-Studio.bat" << 'EOF'
@echo off
setlocal
set DIR=%~dp0
set XYZ_MEMORY_AUTO_OPEN=1
"%DIR%xyz-memory.exe" start
EOF
  else
    cat > "$STAGE/XYZ-Sovereign-Studio.sh" << 'EOF'
#!/usr/bin/env bash
DIR="$(cd "$(dirname "$0")" && pwd)"
export XYZ_MEMORY_AUTO_OPEN=1
exec "$DIR/xyz-memory" start
EOF
    chmod +x "$STAGE/XYZ-Sovereign-Studio.sh"
  fi

  cat > "$STAGE/README-START.txt" << 'EOF'
XYZ Sovereign Memory Studio (Local AES-256-GCM)
===============================================
Data is stored on this device; what you let the AI read is sent to that AI service.
1. Double-click XYZ-Sovereign-Studio (.command / .bat / .sh)
2. Your browser opens automatically on 127.0.0.1 (this computer only)
3. Click "Load Starter Cartridge" to trace verified causal chains offline
4. Click "Connect My AI" to copy a ready-to-paste MCP config with local hash-chain audit log
EOF

  (cd "$OUT" && tar -czf "xyz-sovereign-studio-${GOOS_T}-${GOARCH_T}.tar.gz" "xyz-sovereign-studio-${GOOS_T}-${GOARCH_T}")
done

(cd "$OUT" && shasum -a 256 *.tar.gz > SHA256SUMS.txt)
echo "Cross-platform release bundles ready in: $OUT"
cat "$OUT/SHA256SUMS.txt"
