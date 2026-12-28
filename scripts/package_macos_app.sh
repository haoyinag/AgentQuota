#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-v0.6.3}"
SHORT_VERSION="${VERSION#v}"
OUT_DIR="dist"
APP_NAME="AgentQuota"
APP_DIR="${OUT_DIR}/${APP_NAME}.app"
CONTENTS_DIR="${APP_DIR}/Contents"
MACOS_DIR="${CONTENTS_DIR}/MacOS"
RESOURCES_DIR="${CONTENTS_DIR}/Resources"
ICONSET_DIR="${OUT_DIR}/AppIcon.iconset"
DMG_STAGE="${OUT_DIR}/dmg-stage"

rm -rf "${APP_DIR}" "${ICONSET_DIR}" "${DMG_STAGE}" \
  "${OUT_DIR}/${APP_NAME}-macos-universal.zip" \
  "${OUT_DIR}/${APP_NAME}-macos-universal.dmg"
mkdir -p "${MACOS_DIR}" "${RESOURCES_DIR}"

export MACOSX_DEPLOYMENT_TARGET="12.0"
LDFLAGS="-s -w -X github.com/haoyinag/agent-quota/internal/config.Version=${VERSION}"

echo "==> Building macOS arm64 (CGO Cocoa)..."
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -ldflags "${LDFLAGS}" -o "${OUT_DIR}/agent-quota-darwin-arm64" ./cmd/agent-quota

echo "==> Building macOS amd64 (CGO Cocoa)..."
CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -ldflags "${LDFLAGS}" -o "${OUT_DIR}/agent-quota-darwin-amd64" ./cmd/agent-quota

echo "==> Creating Universal binary via lipo..."
lipo -create -output "${MACOS_DIR}/agent-quota" \
  "${OUT_DIR}/agent-quota-darwin-arm64" \
  "${OUT_DIR}/agent-quota-darwin-amd64"
chmod +x "${MACOS_DIR}/agent-quota"
rm -f "${OUT_DIR}/agent-quota-darwin-arm64" "${OUT_DIR}/agent-quota-darwin-amd64"

echo "==> Generating AppIcon.icns..."
go run ./cmd/gen-iconset "${ICONSET_DIR}"
iconutil -c icns "${ICONSET_DIR}" -o "${RESOURCES_DIR}/AppIcon.icns"
rm -rf "${ICONSET_DIR}"

echo "==> Writing Info.plist (LSUIElement=true)..."
cat > "${CONTENTS_DIR}/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>zh_CN</string>
  <key>CFBundleExecutable</key>
  <string>agent-quota</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundleIdentifier</key>
  <string>com.haoyinag.agent-quota</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key>
  <string>Agent Quota</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${SHORT_VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${SHORT_VERSION}</string>
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.developer-tools</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>LSUIElement</key>
  <true/>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

echo "==> Ad-hoc code signing ${APP_DIR}..."
codesign --force --deep --sign - "${APP_DIR}"

echo "==> Packaging ${APP_NAME}-macos-universal.zip..."
ditto -c -k --sequesterRsrc --keepParent "${APP_DIR}" "${OUT_DIR}/${APP_NAME}-macos-universal.zip"

echo "==> Packaging ${APP_NAME}-macos-universal.dmg..."
mkdir -p "${DMG_STAGE}"
cp -R "${APP_DIR}" "${DMG_STAGE}/"
ln -s /Applications "${DMG_STAGE}/Applications"
hdiutil create -volname "Agent Quota" -srcfolder "${DMG_STAGE}" -ov -format UDZO "${OUT_DIR}/${APP_NAME}-macos-universal.dmg"
rm -rf "${DMG_STAGE}"

echo "==> macOS packaging complete:"
ls -lh "${OUT_DIR}/${APP_NAME}-macos-universal.dmg" "${OUT_DIR}/${APP_NAME}-macos-universal.zip"
