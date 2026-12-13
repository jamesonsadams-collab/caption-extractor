//go:build darwin

package main

import _ "embed"

//go:embed assets/mac/ffmpeg
var ffmpegBinary []byte

//go:embed assets/mac/ffprobe
var ffprobeBinary []byte

const binExt = ""
