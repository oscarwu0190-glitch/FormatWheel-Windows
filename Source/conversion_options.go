package main

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// These are bounded, user-selectable values, not arbitrary command-line
// fragments. Zero values retain pre-0.11 behavior.
type MediaOptions struct {
	Quality int // 0 balanced, 1 high quality, 2 smaller
	Size    int // 0 original, 1 fit 1080p, 2 fit 720p, 3 fit 480p
	FPS     int // 0 original, 1 fixed 30, 2 fixed 60
}

var mediaQualityNames = []string{"平衡", "高品質", "較小檔案"}
var mediaSizeNames = []string{"原尺寸", "1080p", "720p", "480p"}
var mediaFPSNames = []string{"原幀率", "30 FPS", "60 FPS"}
var filenameModeNames = []string{"原名＋動作", "FW_ 前綴", "_converted", "附加日期"}

func boundedChoice(n, choices int) int {
	if n < 0 || n >= choices {
		return 0
	}
	return n
}

func (m MediaOptions) normalized() MediaOptions {
	m.Quality = boundedChoice(m.Quality, len(mediaQualityNames))
	m.Size = boundedChoice(m.Size, len(mediaSizeNames))
	m.FPS = boundedChoice(m.FPS, len(mediaFPSNames))
	return m
}

// Only a single basename is formatted. Modes are fixed prefixes/suffixes,
// never paths, commands, user-controlled extensions or overwrite policies.
func namedBase(base string, mode int, at time.Time) string {
	switch boundedChoice(mode, len(filenameModeNames)) {
	case 1:
		return "FW_" + base
	case 2:
		return base + "_converted"
	case 3:
		return base + "_" + at.Format("20060102")
	default:
		return base
	}
}

func withFFOption(args []string, key, value string) []string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key {
			args[i+1] = value
			return args
		}
	}
	return append(args, key, value)
}

func withVideoFilter(args []string, filter string) []string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-vf" {
			args[i+1] += "," + filter
			return args
		}
	}
	return append(args, "-vf", filter)
}

func ffOption(args []string, key string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key {
			return args[i+1]
		}
	}
	return ""
}

// Apply only to predictable lossy conversion actions. Dedicated compression,
// lossless output, stream-copy, GIF and explicit 720p tools retain their
// documented behavior. No GPU encoder is selected or inferred from hardware.
func mediaArgsForOptions(id string, args []string, m MediaOptions) []string {
	m = m.normalized()
	args = append([]string{}, args...)
	video := false
	switch id {
	case "mp4", "mov", "mkv", "webm", "avi", "wmv", "hevc", "mute", "vtrim", "vfast", "vslow":
		video = true
	case "mp3", "m4a", "opus", "ogg", "fast", "m4r":
	default:
		return args
	}
	if m.Quality != 0 {
		high := m.Quality == 1
		switch ffOption(args, "-c:v") {
		case "libx264", "libx265", "libvpx-vp9":
			// Lower CRF means higher quality. Codec-specific baseline.
			crf := 23
			if ffOption(args, "-c:v") == "libx265" {
				crf = 25
			}
			if ffOption(args, "-c:v") == "libvpx-vp9" {
				crf = 33
			}
			if high {
				crf -= 5
			} else {
				crf += 6
			}
			args = withFFOption(args, "-crf", strconv.Itoa(crf))
		case "mpeg4":
			v := "7"
			if high {
				v = "2"
			}
			args = withFFOption(args, "-q:v", v)
		case "wmv2":
			v := "1400k"
			if high {
				v = "4500k"
			}
			args = withFFOption(args, "-b:v", v)
		}
		switch ffOption(args, "-c:a") {
		case "libmp3lame", "aac":
			v := "128k"
			if high {
				v = "256k"
			}
			args = withFFOption(args, "-b:a", v)
		case "libopus":
			v := "96k"
			if high {
				v = "192k"
			}
			args = withFFOption(args, "-b:a", v)
		case "libvorbis":
			v := "3"
			if high {
				v = "7"
			}
			args = withFFOption(args, "-q:a", v)
		case "wmav2":
			v := "96k"
			if high {
				v = "192k"
			}
			args = withFFOption(args, "-b:a", v)
		}
	}
	if video && m.Size != 0 {
		// Fit within both dimensions, preserve aspect ratio, do not upscale.
		// Even dimensions are required by common yuv420p encoders.
		bounds := [][2]int{{0, 0}, {1920, 1080}, {1280, 720}, {854, 480}}
		b := bounds[m.Size]
		filter := fmt.Sprintf("scale=w=min(iw\\,%d):h=min(ih\\,%d):force_original_aspect_ratio=decrease:force_divisible_by=2", b[0], b[1])
		args = withVideoFilter(args, filter)
	}
	if video && m.FPS != 0 {
		fps := "30"
		if m.FPS == 2 {
			fps = "60"
		}
		args = withFFOption(args, "-r", fps)
	}
	return args
}

func mediaOptionsDescription(m MediaOptions) string {
	m = m.normalized()
	return strings.Join([]string{mediaQualityNames[m.Quality], mediaSizeNames[m.Size], mediaFPSNames[m.FPS]}, " / ")
}

// Verify the actual binary on the worker thread once per job, rather than
// running subprocesses during wheel painting or Explorer drag handling.
func checkMediaExecutable(ctx context.Context, exe string) error {
	if activeMediaCheckPath == exe {
		return nil
	}
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(check, exe, "-version")
	hideCommand(cmd)
	data, err := cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(string(data))), "ffmpeg version") {
		if ctx.Err() != nil {
			return fmt.Errorf("已取消轉檔")
		}
		return fmt.Errorf("本機 FFmpeg 無法啟動或驗證；請檢查官方 FFmpeg 安裝")
	}
	activeMediaCheckPath = exe
	return nil
}
