package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const assetVersion = "v1"

var (
	numberLineRe  = regexp.MustCompile(`^\d+$`)
	tagRe         = regexp.MustCompile(`<[^>]+>`)
	assOverrideRe = regexp.MustCompile(`\{\\[^}]*\}`)
	blankSplitRe  = regexp.MustCompile(`\r?\n\s*\r?\n`)
	unsafeLangRe  = regexp.MustCompile(`[^A-Za-z0-9_-]`)
)

type ffprobeStream struct {
	Index     int               `json:"index"`
	CodecName string            `json:"codec_name"`
	Tags      map[string]string `json:"tags"`
}

type ffprobeOutput struct {
	Streams []ffprobeStream `json:"streams"`
}

var imageBasedCodecs = map[string]bool{
	"dvd_subtitle":      true,
	"hdmv_pgs_subtitle": true,
	"xsub":              true,
	"dvb_subtitle":      true,
}

func main() {
	var report []string
	report = append(report, "Caption Extractor")

	ffmpegPath, ffprobePath, err := extractTools()
	if err != nil {
		finish(append(report, "Error preparing ffmpeg: "+err.Error()), true)
		return
	}

	args := os.Args[1:]
	var lang string
	var track = -1
	var videos []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--lang":
			if i+1 >= len(args) {
				finish(append(report, "Error: --lang requires a value."), true)
				return
			}
			i++
			lang = args[i]
		case "--track":
			if i+1 >= len(args) {
				finish(append(report, "Error: --track requires a value."), true)
				return
			}
			i++
			t, convErr := strconv.Atoi(args[i])
			if convErr != nil {
				finish(append(report, fmt.Sprintf("Error: --track value %q is not a number.", args[i])), true)
				return
			}
			track = t
		default:
			videos = append(videos, args[i])
		}
	}

	if len(videos) == 0 {
		report = append(report, "", "Drag a video file onto this app to extract its captions.")
		finish(report, false)
		return
	}

	hadError := false
	usedPaths := map[string]bool{}
	for _, v := range videos {
		lines, err := processVideo(ffmpegPath, ffprobePath, v, lang, track, usedPaths)
		report = append(report, lines...)
		if err != nil {
			hadError = true
		}
	}

	finish(report, hadError)
}

func processVideo(ffmpegPath, ffprobePath, videoArg, lang string, track int, usedPaths map[string]bool) ([]string, error) {
	var lines []string
	videoPath, err := filepath.Abs(videoArg)
	if err != nil {
		lines = append(lines, fmt.Sprintf("%s: invalid path (%v)", videoArg, err))
		return lines, err
	}
	if _, statErr := os.Stat(videoPath); statErr != nil {
		lines = append(lines, fmt.Sprintf("%s: file not found, skipping.", videoArg))
		return lines, statErr
	}

	lines = append(lines, "", filepath.Base(videoPath)+":")

	streams, err := listSubtitleStreams(ffprobePath, videoPath)
	if err != nil {
		lines = append(lines, "  ffprobe failed: "+err.Error())
		return lines, err
	}
	if len(streams) == 0 {
		lines = append(lines, "  No embedded subtitle tracks found.")
		return lines, nil
	}

	chosen, idx := pickStream(streams, lang, track)
	if chosen == nil {
		lines = append(lines, fmt.Sprintf("  No matching subtitle track (lang=%q, track=%d).", lang, track))
		return lines, fmt.Errorf("no matching subtitle track")
	}

	codec := chosen.CodecName
	langTag := unsafeLangRe.ReplaceAllString(chosen.Tags["language"], "")
	if langTag == "" {
		langTag = "und"
	}
	lines = append(lines, fmt.Sprintf("  Using track %d (codec=%s, language=%s)", idx, codec, langTag))

	if imageBasedCodecs[codec] {
		lines = append(lines, fmt.Sprintf("  Skipping: %q is an image-based subtitle format (OCR not supported here).", codec))
		return lines, nil
	}

	dir := filepath.Dir(videoPath)
	base := strings.TrimSuffix(filepath.Base(videoPath), filepath.Ext(videoPath))
	srtPath := uniquePath(filepath.Join(dir, fmt.Sprintf("%s.%s.srt", base, langTag)), usedPaths)
	txtBase := strings.TrimSuffix(filepath.Base(srtPath), ".srt")
	txtPath := uniquePath(filepath.Join(dir, txtBase+".txt"), usedPaths)

	cmd := exec.Command(ffmpegPath,
		"-y", "-v", "error",
		"-i", videoPath,
		"-map", fmt.Sprintf("0:s:%d", idx),
		"-c:s", "srt",
		srtPath,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		lines = append(lines, "  ffmpeg failed: "+strings.TrimSpace(string(out)))
		return lines, err
	}

	srtBytes, err := os.ReadFile(srtPath)
	if err != nil {
		lines = append(lines, "  Could not read extracted subtitle file: "+err.Error())
		return lines, err
	}
	if err := os.WriteFile(txtPath, []byte(srtToText(string(srtBytes))), 0644); err != nil {
		lines = append(lines, "  Could not write text file: "+err.Error())
		return lines, err
	}

	lines = append(lines, "  Wrote: "+filepath.Base(srtPath))
	lines = append(lines, "  Wrote: "+filepath.Base(txtPath))
	return lines, nil
}

func listSubtitleStreams(ffprobePath, videoPath string) ([]ffprobeStream, error) {
	cmd := exec.Command(ffprobePath,
		"-v", "error",
		"-select_streams", "s",
		"-show_entries", "stream=index,codec_name:stream_tags=language,title",
		"-of", "json",
		videoPath,
	)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("%s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	var parsed ffprobeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return nil, err
	}
	return parsed.Streams, nil
}

// pickStream returns the chosen stream and its position within streams (used
// as the relative subtitle-stream index for ffmpeg's 0:s:N map selector).
func pickStream(streams []ffprobeStream, lang string, track int) (*ffprobeStream, int) {
	if len(streams) == 0 {
		return nil, -1
	}
	if track >= 0 {
		if track < len(streams) {
			return &streams[track], track
		}
		return nil, -1
	}
	if lang != "" {
		for i, s := range streams {
			if strings.EqualFold(s.Tags["language"], lang) {
				return &streams[i], i
			}
		}
	}
	return &streams[0], 0
}

// uniquePath returns path if it is free (not on disk and not already
// claimed this run), otherwise a "name (1).ext", "name (2).ext", ... variant
// that is, so a pre-existing file (such as a sidecar subtitle the user
// already had) is never silently overwritten.
func uniquePath(path string, usedPaths map[string]bool) string {
	if !usedPaths[path] {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			usedPaths[path] = true
			return path
		}
	}
	dir := filepath.Dir(path)
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(filepath.Base(path), ext)
	for n := 1; ; n++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, n, ext))
		if usedPaths[candidate] {
			continue
		}
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			usedPaths[candidate] = true
			return candidate
		}
	}
}

// srtToText converts SRT cues to plain text, keeping only the cue index
// (first line, if numeric) and timing line (the one after it containing
// "-->") out of the output - unlike a per-line filter, this does not drop
// caption text that happens to be a bare number (e.g. a countdown "3") or
// to contain "-->".
func srtToText(content string) string {
	blocks := blankSplitRe.Split(strings.TrimSpace(content), -1)
	var out []string
	var last string
	for _, block := range blocks {
		var rawLines []string
		for _, raw := range strings.Split(block, "\n") {
			l := strings.TrimSpace(raw)
			if l != "" {
				rawLines = append(rawLines, l)
			}
		}
		if len(rawLines) == 0 {
			continue
		}
		start := 0
		if numberLineRe.MatchString(rawLines[0]) {
			start = 1
		}
		if start < len(rawLines) && strings.Contains(rawLines[start], "-->") {
			start++
		}
		textLines := rawLines[start:]
		if len(textLines) == 0 {
			continue
		}
		line := tagRe.ReplaceAllString(strings.Join(textLines, " "), "")
		line = assOverrideRe.ReplaceAllString(line, "")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if line != last {
			out = append(out, line)
			last = line
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// extractTools writes the embedded ffmpeg/ffprobe binaries to a per-user
// cache directory (skipping the write if an up-to-date copy is already
// there) and returns their paths.
func extractTools() (ffmpegPath, ffprobePath string, err error) {
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		cacheRoot = os.TempDir()
	}
	dir := filepath.Join(cacheRoot, "CaptionExtractor", assetVersion)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", err
	}

	ffmpegPath = filepath.Join(dir, "ffmpeg"+binExt)
	ffprobePath = filepath.Join(dir, "ffprobe"+binExt)

	if err := writeIfNeeded(ffmpegPath, ffmpegBinary); err != nil {
		return "", "", err
	}
	if err := writeIfNeeded(ffprobePath, ffprobeBinary); err != nil {
		return "", "", err
	}
	return ffmpegPath, ffprobePath, nil
}

func writeIfNeeded(path string, data []byte) error {
	if fi, err := os.Stat(path); err == nil && fi.Size() == int64(len(data)) {
		return nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0755); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func finish(lines []string, hadError bool) {
	text := strings.Join(lines, "\n")
	fmt.Println(text)

	switch runtime.GOOS {
	case "darwin":
		showMacDialog(text, hadError)
	case "windows":
		fmt.Println()
		fmt.Print("Press Enter to close...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
}

func showMacDialog(text string, hadError bool) {
	title := "Caption Extractor"
	if hadError {
		title = "Caption Extractor - finished with errors"
	}
	script := fmt.Sprintf(`display dialog %s buttons {"OK"} default button "OK" with title %s`,
		appleScriptQuote(text), appleScriptQuote(title))
	cmd := exec.Command("/usr/bin/osascript", "-e", script)
	_ = cmd.Run()
}

func appleScriptQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
