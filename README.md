# Caption Extractor

Pulls embedded subtitle tracks out of a video file and saves them as both a
`.srt` file (with timestamps) and a plain `.txt` file (just the text, no
timestamps). Ships as a standalone app — `ffmpeg`/`ffprobe` are bundled
inside, so there is **nothing to install**.

Does **not** work for:
- Videos with no embedded subtitle track (only spoken audio) — that needs
  speech-to-text, not extraction.
- "Burned-in" captions baked into the video image itself.
- Image-based subtitle formats (DVD/Blu-ray style) — these are pictures, not
  text, and would need OCR.

There are two implementations of the exact same tool, in case one is more
convenient to get a hold of than the other:

## Option 1: Go build (`go/`)

Built and packaged locally on this machine (Go cross-compiles to macOS from
Windows without needing a Mac to build the binary — see the note below about
the one packaging step that does need a Mac). Download links/files:
- `build/CaptionExtractor-Windows.zip`
- `build/CaptionExtractor-Mac.tar.gz`

These aren't checked into git (too large for a repo). See the build steps
below if you need to rebuild them.

## Option 2: Python build, auto-built by GitHub Actions (`python/`)

Same tool, written in Python, packaged with PyInstaller. Instead of building
it locally, `.github/workflows/build-python.yml` builds it on GitHub's own
Windows and Mac machines and attaches the results to a GitHub Release —
so your friend can just download it from a public link, no GitHub account
needed.

To cut a release: push a tag like `v1.0`:
```
git tag v1.0
git push origin v1.0
```
Then watch the Actions tab; when it finishes, the Release page will have
`CaptionExtractor-Python-Windows.zip` and `CaptionExtractor-Python-Mac.tar.gz`.
You can also trigger it manually from the Actions tab ("Run workflow") to
test without tagging.

## Usage (same for both)

- **Windows**: drag a video file onto `CaptionExtractor.exe`.
- **Mac**: drag a video file onto `CaptionExtractor.app`. First run only,
  right-click → Open → Open, to get past the "unidentified developer"
  warning (unsigned, no Apple Developer account used).

If a video has multiple subtitle tracks, the tool uses the first one. To
pick a specific language/track, run it from a terminal with `--lang eng` or
`--track 1`.

## Rebuilding the Go version locally

```
cd go
./fetch-assets.sh          # downloads ffmpeg/ffprobe into go/assets/
GOOS=windows GOARCH=amd64 go build -o ../build/win/CaptionExtractor.exe .
GOOS=darwin  GOARCH=amd64 go build -o ../build/mac/CaptionExtractor .
```
The Windows `.exe` is ready to zip up as-is.

The Mac binary, on its own, is just a plain Unix executable — Finder drag-
and-drop delivers dropped files as an Apple Event, not as argv, so a bare
executable never sees them. It needs to be wrapped in an AppleScript droplet
to work with drag-and-drop, and that wrapping step uses `osacompile`, which
only exists on macOS — **run this part on an actual Mac** (cross-compiling
the binary itself from Windows still works fine, as above):
```
./package-mac.sh
tar --owner=0 --group=0 --mode='u+rwx,go+rx' -czf ../build/CaptionExtractor-Mac.tar.gz -C ../build/mac "CaptionExtractor.app" "How to use.txt"
```
If you don't have access to a Mac, use the Python build instead (below) —
its GitHub Actions workflow builds and wraps it on a real macOS runner for you.
