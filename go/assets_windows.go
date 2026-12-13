//go:build windows

package main

import _ "embed"

//go:embed assets/win/ffmpeg.exe
var ffmpegBinary []byte

//go:embed assets/win/ffprobe.exe
var ffprobeBinary []byte

const binExt = ".exe"
