#!/usr/bin/env bash
# Downloads the ffmpeg/ffprobe binaries embedded by go:embed into the
# standalone build. Not checked into git (too large) - run this once before
# `go build`. Requires curl and a tar that can extract .zip (GNU/bsdtar both work).
set -euo pipefail
cd "$(dirname "$0")"

mkdir -p assets/win assets/mac
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Fetching Windows ffmpeg/ffprobe..."
curl -sL -o "$tmp/win.zip" "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"
tar -xf "$tmp/win.zip" -C "$tmp"
win_dir=$(find "$tmp" -maxdepth 1 -iname "ffmpeg-*essentials_build" -type d | head -n1)
cp "$win_dir/bin/ffmpeg.exe" assets/win/ffmpeg.exe
cp "$win_dir/bin/ffprobe.exe" assets/win/ffprobe.exe

echo "Fetching macOS ffmpeg/ffprobe (x86_64, runs on Apple Silicon via Rosetta 2)..."
ffmpeg_url=$(curl -s https://evermeet.cx/ffmpeg/info/ffmpeg/release | python3 -c "import sys,json;print(json.load(sys.stdin)['download']['zip']['url'])")
ffprobe_url=$(curl -s https://evermeet.cx/ffmpeg/info/ffprobe/release | python3 -c "import sys,json;print(json.load(sys.stdin)['download']['zip']['url'])")
curl -sL -o "$tmp/mac-ffmpeg.zip" "$ffmpeg_url"
curl -sL -o "$tmp/mac-ffprobe.zip" "$ffprobe_url"
tar -xf "$tmp/mac-ffmpeg.zip" -C "$tmp"
tar -xf "$tmp/mac-ffprobe.zip" -C "$tmp"
cp "$tmp/ffmpeg" assets/mac/ffmpeg
cp "$tmp/ffprobe" assets/mac/ffprobe
chmod 755 assets/mac/ffmpeg assets/mac/ffprobe

echo "Done. assets/win and assets/mac are populated."
