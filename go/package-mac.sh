#!/usr/bin/env bash
# Wraps the locally-built macOS Go binary in an AppleScript droplet .app so
# Finder drag-and-drop works. Must be run ON a Mac - it uses osacompile,
# which only exists on macOS (unlike the Go build itself, this step cannot
# be cross-compiled from Windows).
#
# A plain Unix executable has no Apple Event handler, so Finder drag-and-drop
# (which delivers dropped files as an "open documents" Apple Event, not
# argv) silently does nothing. An AppleScript droplet gets a working Apple
# Event handler for free and forwards the dropped paths to the CLI as argv.
set -euo pipefail
cd "$(dirname "$0")"

SRC_BIN="../build/mac/CaptionExtractor"
APP="../build/mac/CaptionExtractor.app"

if [ ! -f "$SRC_BIN" ]; then
  echo "Build the darwin binary first:" >&2
  echo "  GOOS=darwin GOARCH=amd64 go build -o $SRC_BIN ." >&2
  exit 1
fi

rm -rf "$APP"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cat > "$tmp/droplet.applescript" << 'EOF'
on open theFiles
	set cliPath to (POSIX path of (path to me)) & "Contents/Resources/CaptionExtractor-cli"
	set argStr to ""
	repeat with f in theFiles
		set argStr to argStr & " " & quoted form of (POSIX path of f)
	end repeat
	do shell script quoted form of cliPath & argStr
end open

on run
	set cliPath to (POSIX path of (path to me)) & "Contents/Resources/CaptionExtractor-cli"
	do shell script quoted form of cliPath
end run
EOF

osacompile -o "$APP" "$tmp/droplet.applescript"
cp "$SRC_BIN" "$APP/Contents/Resources/CaptionExtractor-cli"
chmod +x "$APP/Contents/Resources/CaptionExtractor-cli"
echo "Drag a video file onto CaptionExtractor.app to extract its captions." > "../build/mac/How to use.txt"

echo "Wrote $APP"
