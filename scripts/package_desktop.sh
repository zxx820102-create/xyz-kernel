#!/usr/bin/env bash
# Zero-terminal desktop launcher packager:
# - Native macOS .app bundle (double-click with zero terminal window)
# - macOS .command & Windows .bat fallbacks
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/dist/xyz-desktop"
APP="$OUT/XYZ Sovereign Studio.app"
mkdir -p "$OUT" "$APP/Contents/MacOS" "$APP/Contents/Resources/bin"

echo "Building xyz-memory binary..."
(cd "$ROOT" && go build -trimpath -ldflags="-s -w" -o "$OUT/xyz-memory" ./cmd/xyz-memory)
cp "$OUT/xyz-memory" "$APP/Contents/Resources/bin/xyz-memory"
chmod +x "$APP/Contents/Resources/bin/xyz-memory"

cat > "$APP/Contents/Info.plist" << 'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleExecutable</key>
  <string>XYZ-Sovereign-Studio</string>
  <key>CFBundleIdentifier</key>
  <string>dev.xyz.sovereign-studio</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>XYZ Sovereign Studio</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>2.0.0</string>
  <key>CFBundleVersion</key>
  <string>2</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>LSUIElement</key>
  <true/>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

cat > "$APP/Contents/MacOS/XYZ-Sovereign-Studio" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
CONTENTS="$(cd "$(dirname "$0")/.." && pwd)"
LOG_DIR="$HOME/Library/Logs"
mkdir -p "$LOG_DIR"
export XYZ_MEMORY_AUTO_OPEN=1
exec "$CONTENTS/Resources/bin/xyz-memory" start >>"$LOG_DIR/XYZ-Sovereign-Studio.log" 2>&1
EOF
chmod +x "$APP/Contents/MacOS/XYZ-Sovereign-Studio"

cat > "$OUT/XYZ-Sovereign-Studio.command" << 'EOF'
#!/usr/bin/env bash
DIR="$(cd "$(dirname "$0")" && pwd)"
exec "$DIR/xyz-memory" start
EOF
chmod +x "$OUT/XYZ-Sovereign-Studio.command"

cat > "$OUT/XYZ-Sovereign-Studio.bat" << 'EOF'
@echo off
setlocal
set DIR=%~dp0
"%DIR%xyz-memory.exe" start
EOF

echo "Desktop zero-terminal bundles ready in: $OUT"
echo "  macOS App: $APP"
echo "  macOS CLI: $OUT/XYZ-Sovereign-Studio.command"
echo "  Windows:   $OUT/XYZ-Sovereign-Studio.bat"
