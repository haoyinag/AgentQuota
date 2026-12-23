#!/usr/bin/env bash
set -euo pipefail

# Sync packaging manifests (Scoop, Homebrew Cask, Winget) from a release tag and SHA256SUMS.txt.
# Usage: bash scripts/update_packaging_manifests.sh v0.6.4 dist/SHA256SUMS.txt

TAG="${1:?Usage: $0 <vX.Y.Z> <SHA256SUMS.txt>}"
SUMS_FILE="${2:?Usage: $0 <vX.Y.Z> <SHA256SUMS.txt>}"
VER="${TAG#v}"

WIN_SHA="$(awk '/agent-quota-windows-amd64\.exe$/ {print $1}' "$SUMS_FILE")"
DMG_SHA="$(awk '/AgentQuota-macos-universal\.dmg$/ {print $1}' "$SUMS_FILE")"
WIN_SHA_UPPER="$(echo "$WIN_SHA" | tr '[:lower:]' '[:upper:]')"

if [ -z "$WIN_SHA" ] || [ -z "$DMG_SHA" ]; then
  echo "Failed to extract Windows/macOS SHA256 from $SUMS_FILE" >&2
  exit 1
fi

# Update Scoop manifest
sed -i -E \
  -e "s/\"version\": \"[^\"]+\"/\"version\": \"${VER}\"/" \
  -e "s#/download/v[^/]+/agent-quota-windows-amd64\.exe#/download/v${VER}/agent-quota-windows-amd64.exe#" \
  -e "s/\"hash\": \"[0-9a-fA-F]{64}\"/\"hash\": \"${WIN_SHA}\"/" \
  packaging/scoop/agent-quota.json

# Update Homebrew Cask
sed -i -E \
  -e "s/version \"[^\"]+\"/version \"${VER}\"/" \
  -e "s/sha256 \"[0-9a-fA-F]{64}\"/sha256 \"${DMG_SHA}\"/" \
  packaging/homebrew/Casks/agent-quota.rb

# Update Winget manifests
sed -i -E \
  -e "s/^PackageVersion: .*/PackageVersion: ${VER}/" \
  packaging/winget/haoyinag.AgentQuota.yaml \
  packaging/winget/haoyinag.AgentQuota.installer.yaml \
  packaging/winget/haoyinag.AgentQuota.locale.en-US.yaml

sed -i -E \
  -e "s#/download/v[^/]+/agent-quota-windows-amd64\.exe#/download/v${VER}/agent-quota-windows-amd64.exe#" \
  -e "s/^    InstallerSha256: .*/    InstallerSha256: ${WIN_SHA_UPPER}/" \
  packaging/winget/haoyinag.AgentQuota.installer.yaml

sed -i -E \
  -e "s#/releases/tag/v.*#/releases/tag/v${VER}#" \
  packaging/winget/haoyinag.AgentQuota.locale.en-US.yaml

echo "Updated Scoop, Homebrew Cask, and Winget manifests to v${VER}."
