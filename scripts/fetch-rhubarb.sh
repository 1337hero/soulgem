#!/usr/bin/env bash
# Fetch Rhubarb Lip Sync (MIT) for this platform into server/rhubarb/.
# Optional: without it the stack falls back to jaw-flap lip sync.
# Idempotent — run.sh calls this on boot, so an installed copy is a no-op.
set -euo pipefail
cd "$(dirname "$0")/.."

dest=server/rhubarb
if [[ -x "$dest/rhubarb" && -d "$dest/res" ]]; then
  echo "rhubarb already in $dest"
  exit 0
fi

version=1.14.0
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)              platform=Linux; sha=a9a9074862cff47b2d59b8bf399a678a3b0b74f9452ad6ad94cb292913dd8667 ;;
  Darwin-arm64|Darwin-x86_64) platform=macOS; sha=f991deacac6c973a14a4431a16a58b842f436531e120cfaea142c87c0d3ab4c5 ;;
  *) echo "no pinned Rhubarb build for $(uname -s) $(uname -m); download one from" >&2
     echo "https://github.com/DanielSWolf/rhubarb-lip-sync/releases/tag/v$version" >&2
     echo "and put its rhubarb binary and res/ in server/rhubarb/" >&2
     exit 1 ;;
esac

url="https://github.com/DanielSWolf/rhubarb-lip-sync/releases/download/v$version/Rhubarb-Lip-Sync-$version-$platform.zip"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "fetching $url"
# Bounded: boot runs this in the background, so a dead network must fail, not hang.
curl -fL --silent --show-error --connect-timeout 10 --max-time 600 -o "$tmp/rhubarb.zip" "$url"

if command -v sha256sum >/dev/null; then check=(sha256sum -c -); else check=(shasum -a 256 -c -); fi
echo "$sha  $tmp/rhubarb.zip" | "${check[@]}"

unzip -q "$tmp/rhubarb.zip" -d "$tmp/x"
src=$(find "$tmp/x" -mindepth 1 -maxdepth 1 -type d | head -1)
rm -rf "$dest"
mkdir -p "$dest"
cp "$src/rhubarb" "$src"/LICENSE.md "$src"/README.adoc "$src"/CHANGELOG.md "$dest/"
cp -R "$src/res" "$dest/res"
chmod +x "$dest/rhubarb"
"$dest/rhubarb" --version
