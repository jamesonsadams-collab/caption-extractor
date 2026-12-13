#!/usr/bin/env python3
"""Extract embedded subtitle tracks from a video into .srt and plain .txt files.

Standalone-friendly: when run from source, uses ffmpeg/ffprobe found on PATH.
When packaged with PyInstaller (--add-binary ffmpeg/ffprobe), uses the copies
bundled alongside the executable instead, so the packaged app needs nothing
installed.

Usage:
    python extract_captions.py video1.mp4 [video2.mkv ...]
    python extract_captions.py video.mp4 --lang eng
    python extract_captions.py video.mp4 --track 1
"""

import argparse
import json
import platform
import re
import shutil
import subprocess
import sys
from pathlib import Path

TEXT_BASED_CODECS = {"subrip", "ass", "ssa", "mov_text", "webvtt", "text"}
IMAGE_BASED_CODECS = {"dvd_subtitle", "hdmv_pgs_subtitle", "xsub", "dvb_subtitle"}

EXE = ".exe" if platform.system() == "Windows" else ""


def bundled_dir():
    """Directory containing bundled binaries when frozen by PyInstaller, else None."""
    if getattr(sys, "frozen", False):
        return Path(getattr(sys, "_MEIPASS", Path(sys.executable).parent))
    return None


def find_tool(name: str) -> str:
    bdir = bundled_dir()
    if bdir is not None:
        candidate = bdir / f"{name}{EXE}"
        if candidate.exists():
            return str(candidate)
    found = shutil.which(name)
    if found:
        return found
    return ""


def check_dependencies():
    ffmpeg = find_tool("ffmpeg")
    ffprobe = find_tool("ffprobe")
    missing = [n for n, p in (("ffmpeg", ffmpeg), ("ffprobe", ffprobe)) if not p]
    if missing:
        print(f"Error: missing required tool(s): {', '.join(missing)}")
        print("Install ffmpeg (it includes ffprobe):")
        print("  macOS:   brew install ffmpeg")
        print("  Windows: winget install ffmpeg   (or: choco install ffmpeg)")
        sys.exit(1)
    return ffmpeg, ffprobe


def list_subtitle_streams(ffprobe: str, video_path: Path):
    result = subprocess.run(
        [
            ffprobe, "-v", "error",
            "-select_streams", "s",
            "-show_entries", "stream=index,codec_name:stream_tags=language,title",
            "-of", "json",
            str(video_path),
        ],
        capture_output=True, text=True, encoding="utf-8", errors="replace",
    )
    if result.returncode != 0:
        raise RuntimeError(f"ffprobe failed: {result.stderr.strip()}")
    data = json.loads(result.stdout or "{}")
    return data.get("streams", [])


def pick_stream(streams, lang, track):
    if not streams:
        return None
    if track is not None:
        for i, s in enumerate(streams):
            if i == track:
                return s
        return None
    if lang:
        for s in streams:
            tags = s.get("tags", {})
            if tags.get("language", "").lower() == lang.lower():
                return s
    return streams[0]


def unique_path(path: Path, used: set) -> Path:
    """Return path if free (not on disk, not already claimed this run),
    otherwise a 'name (1).ext', 'name (2).ext', ... variant, so a
    pre-existing file is never silently overwritten."""
    if path not in used and not path.exists():
        used.add(path)
        return path
    n = 1
    while True:
        candidate = path.with_name(f"{path.stem} ({n}){path.suffix}")
        if candidate not in used and not candidate.exists():
            used.add(candidate)
            return candidate
        n += 1


def srt_to_text(srt_path: Path) -> str:
    """Convert SRT cues to plain text, stripping only the cue index (first
    line, if numeric) and the timing line (the one after it containing
    "-->") - not any line that merely looks like a number or contains
    "-->", which could be real caption text."""
    content = srt_path.read_text(encoding="utf-8", errors="ignore")
    blocks = re.split(r"\n\s*\n", content.strip())
    lines_out = []
    seen = None
    for block in blocks:
        raw_lines = [l.strip() for l in block.splitlines() if l.strip()]
        if not raw_lines:
            continue
        start = 1 if raw_lines[0].isdigit() else 0
        if start < len(raw_lines) and "-->" in raw_lines[start]:
            start += 1
        text_lines = raw_lines[start:]
        if not text_lines:
            continue
        line = " ".join(text_lines)
        line = re.sub(r"<[^>]+>", "", line)
        line = re.sub(r"\{\\[^}]*\}", "", line)
        line = line.strip()
        if not line:
            continue
        if line != seen:
            lines_out.append(line)
            seen = line
    return "\n".join(lines_out) + "\n"


def extract_from_video(ffmpeg, ffprobe, video_path: Path, lang, track, used: set):
    lines = [f"{video_path.name}:"]
    streams = list_subtitle_streams(ffprobe, video_path)
    if not streams:
        lines.append("  No embedded subtitle tracks found.")
        return lines, False

    chosen = pick_stream(streams, lang, track)
    if chosen is None:
        lines.append(f"  No matching subtitle track (lang={lang!r}, track={track!r}).")
        return lines, True

    stream_index = streams.index(chosen)
    codec = chosen.get("codec_name", "")
    lang_tag = chosen.get("tags", {}).get("language", "und")
    lines.append(f"  Using track {stream_index} (codec={codec}, language={lang_tag})")

    if codec in IMAGE_BASED_CODECS:
        lines.append(f"  Skipping: '{codec}' is an image-based subtitle format (OCR not supported here).")
        return lines, False

    srt_path = unique_path(video_path.with_name(video_path.stem + f".{lang_tag}.srt"), used)
    result = subprocess.run(
        [
            ffmpeg, "-y", "-v", "error",
            "-i", str(video_path),
            "-map", f"0:s:{stream_index}",
            "-c:s", "srt",
            str(srt_path),
        ],
        capture_output=True, text=True, encoding="utf-8", errors="replace",
    )
    if result.returncode != 0:
        lines.append(f"  ffmpeg failed: {result.stderr.strip()}")
        return lines, True

    txt_path = unique_path(srt_path.with_suffix(".txt"), used)
    txt_path.write_text(srt_to_text(srt_path), encoding="utf-8")
    lines.append(f"  Wrote: {srt_path.name}")
    lines.append(f"  Wrote: {txt_path.name}")
    return lines, False


def show_mac_dialog(text: str, had_error: bool):
    title = "Caption Extractor" + (" - finished with errors" if had_error else "")
    script = text.replace("\\", "\\\\").replace('"', '\\"')
    title_escaped = title.replace("\\", "\\\\").replace('"', '\\"')
    applescript = f'display dialog "{script}" buttons {{"OK"}} default button "OK" with title "{title_escaped}"'
    subprocess.run(["/usr/bin/osascript", "-e", applescript], capture_output=True)


def finish(report_lines, had_error: bool):
    text = "\n".join(report_lines)
    print(text)
    if platform.system() == "Darwin" and bundled_dir() is not None:
        show_mac_dialog(text, had_error)
    elif platform.system() == "Windows" and bundled_dir() is not None:
        print()
        input("Press Enter to close...")


def main():
    parser = argparse.ArgumentParser(description="Extract embedded subtitles from video files.")
    parser.add_argument("videos", nargs="*", help="Path(s) to video file(s)")
    parser.add_argument("--lang", help="Preferred subtitle language code, e.g. eng")
    parser.add_argument("--track", type=int, help="Subtitle track index to use (0-based) if a video has multiple")
    args = parser.parse_args()

    report = ["Caption Extractor"]

    if not args.videos:
        report.append("")
        report.append("Drag a video file onto this app to extract its captions.")
        finish(report, False)
        return

    ffmpeg, ffprobe = check_dependencies()

    had_error = False
    used_paths = set()
    for video_arg in args.videos:
        video_path = Path(video_arg).resolve()
        report.append("")
        if not video_path.exists():
            report.append(f"{video_arg}: file not found, skipping.")
            had_error = True
            continue
        try:
            lines, err = extract_from_video(ffmpeg, ffprobe, video_path, args.lang, args.track, used_paths)
            report.extend(lines)
            had_error = had_error or err
        except Exception as e:
            report.append(f"{video_path.name}: error - {e}")
            had_error = True

    finish(report, had_error)


if __name__ == "__main__":
    main()
