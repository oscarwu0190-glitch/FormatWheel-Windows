package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestConversionOptionPreferences(t *testing.T) {
	p, e := decodePrefs([]byte(`{"filenameMode":99,"media":{"Quality":-1,"Size":8,"FPS":42}}`))
	if e != nil || p.FilenameMode != 0 || p.Media != (MediaOptions{}) {
		t.Fatal(p, e)
	}
	p = defaultPreferences()
	p.FilenameMode = 3
	p.Media = MediaOptions{Quality: 1, Size: 2, FPS: 1}
	path := filepath.Join(t.TempDir(), "prefs.json")
	if e = writePrefs(path, p); e != nil {
		t.Fatal(e)
	}
	got, e := readPrefs(path)
	if e != nil || !reflect.DeepEqual(p, got) {
		t.Fatal(got, e)
	}
}

func TestFilenameRulesAndWorkflow(t *testing.T) {
	at := time.Date(2026, 12, 30, 0, 0, 0, 0, time.Local)
	for i, expected := range []string{"report", "FW_report", "report_converted", "report_20261230"} {
		if got := namedBase("report", i, at); got != expected {
			t.Fatalf("%d %q != %q", i, got, expected)
		}
	}
	d := t.TempDir()
	p := sample(t, d, "source.png")
	before, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	opts := JobOptions{FilenameMode: 1}
	a := take(t, runActionWithOptions(context.Background(), []string{p}, "jpg", opts))
	b := take(t, runActionWithOptions(context.Background(), []string{p}, "jpg", opts))
	if filepath.Base(a) != "FW_source.jpg" || filepath.Base(b) != "FW_source (2).jpg" {
		t.Fatalf("%s %s", a, b)
	}
	for _, mode := range []int{1, 2, 3} {
		out := take(t, runWorkflow(context.Background(), []string{p}, []WorkflowStep{{ID: "jpg"}, {ID: "png"}}, JobOptions{FilenameMode: mode}))
		expected := namedBase("source-workflow", mode, time.Now()) + ".png"
		if filepath.Base(out) != expected {
			t.Fatalf("rule applied at wrong step: %s != %s", out, expected)
		}
	}
	after, e := os.ReadFile(p)
	if e != nil || string(before) != string(after) {
		t.Fatal("source changed", e)
	}
	noWorkflowTemp(t, d)
}

func TestMediaOptionsPreserveDedicatedActions(t *testing.T) {
	base := []string{"-c:v", "libx264", "-crf", "23", "-c:a", "aac", "-b:a", "192k"}
	opt := MediaOptions{Quality: 1, Size: 2, FPS: 1}
	if got := mediaArgsForOptions("mp4", base, MediaOptions{}); !reflect.DeepEqual(got, base) {
		t.Fatal(got)
	}
	got := mediaArgsForOptions("mp4", base, opt)
	if ffOption(got, "-crf") != "18" || ffOption(got, "-b:a") != "256k" || ffOption(got, "-r") != "30" || !strings.Contains(ffOption(got, "-vf"), "1280") {
		t.Fatal(got)
	}
	if ffOption(base, "-crf") != "23" {
		t.Fatal("mutated baseline")
	}
	for _, id := range []string{"720p", "vcompress", "acomp", "gifv", "vstrip", "wav", "flac", "cover"} {
		if a := mediaArgsForOptions(id, base, opt); !reflect.DeepEqual(a, base) {
			t.Fatalf("%s changed dedicated action: %v", id, a)
		}
	}
	filtered := mediaArgsForOptions("vfast", append([]string{"-vf", "setpts=0.5*PTS"}, base...), opt)
	if !strings.HasPrefix(ffOption(filtered, "-vf"), "setpts=0.5*PTS,scale=") {
		t.Fatal(filtered)
	}
}

func TestMediaPresetActualFFmpeg(t *testing.T) {
	ff := ffmpegPath()
	if ff == "" {
		t.Skip("optional FFmpeg not installed")
	}
	probe, e := exec.LookPath("ffprobe")
	if e != nil {
		t.Skip("optional ffprobe not installed")
	}
	d := t.TempDir()
	run := func(words ...string) {
		t.Helper()
		b, e := exec.Command(ff, append([]string{"-hide_banner", "-loglevel", "error"}, words...)...).CombinedOutput()
		if e != nil {
			t.Fatalf("%v %s", e, b)
		}
	}
	type Stream struct {
		Width  int    `json:"width"`
		Height int    `json:"height"`
		FPS    string `json:"r_frame_rate"`
	}
	info := func(p string) Stream {
		t.Helper()
		b, e := exec.Command(probe, "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height,r_frame_rate", "-of", "json", p).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		var result struct {
			Streams []Stream `json:"streams"`
		}
		if e = json.Unmarshal(b, &result); e != nil || len(result.Streams) != 1 {
			t.Fatal(e, string(b))
		}
		return result.Streams[0]
	}
	video := filepath.Join(d, "synthetic.mp4")
	run("-f", "lavfi", "-i", "color=c=orange:s=960x540:r=24", "-t", "0.4", "-pix_fmt", "yuv420p", video)
	out := take(t, runActionWithOptions(context.Background(), []string{video}, "mp4", JobOptions{Media: MediaOptions{Quality: 2, Size: 3, FPS: 1}}))
	s := info(out)
	if s.Width > 854 || s.Height > 480 || s.Width < 840 || s.Height != 480 || s.FPS != "30/1" {
		t.Fatal(s)
	}
	small := filepath.Join(d, "small.mp4")
	run("-f", "lavfi", "-i", "color=c=black:s=128x96:r=12", "-t", "0.4", "-pix_fmt", "yuv420p", small)
	out = take(t, runActionWithOptions(context.Background(), []string{small}, "mov", JobOptions{Media: MediaOptions{Quality: 1, Size: 1}}))
	s = info(out)
	if s.Width != 128 || s.Height != 96 || s.FPS != "12/1" {
		t.Fatal(s)
	}
	// Use silence, not music or third-party media, to compare real CBR MP3 sizes.
	audio := filepath.Join(d, "silence.wav")
	run("-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-t", "1.2", audio)
	high := take(t, runActionWithOptions(context.Background(), []string{audio}, "mp3", JobOptions{Media: MediaOptions{Quality: 1}}))
	low := take(t, runActionWithOptions(context.Background(), []string{audio}, "mp3", JobOptions{Media: MediaOptions{Quality: 2}}))
	hs, e := os.Stat(high)
	if e != nil {
		t.Fatal(e)
	}
	ls, e := os.Stat(low)
	if e != nil {
		t.Fatal(e)
	}
	if hs.Size() <= ls.Size()*3/2 {
		t.Fatalf("high %d low %d", hs.Size(), ls.Size())
	}
}
