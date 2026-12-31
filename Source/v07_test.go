package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomDestinationAtomicCancel(t *testing.T) {
	d := t.TempDir()
	dest := filepath.Join(d, "output")
	os.Mkdir(dest, 0755)
	p := sample(t, d, "test.png")
	a := runActionWithOptions(context.Background(), []string{p}, "jpg", JobOptions{Destination: dest, JPEGQuality: 70})
	o := take(t, a)
	if filepath.Dir(o) != dest {
		t.Fatal(o)
	}
	b := take(t, runActionWithOptions(context.Background(), []string{p}, "jpg", JobOptions{Destination: dest}))
	if b == o {
		t.Fatal("overwrite")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := runActionWithOptions(ctx, []string{p}, "jpg", JobOptions{Destination: dest})
	if len(r.Errors) == 0 || len(r.Files) > 0 {
		t.Fatal(r)
	}
	entries, _ := os.ReadDir(dest)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".formatwheel-") {
			t.Fatal(e.Name())
		}
	}
}
func TestParameterValidation(t *testing.T) {
	for _, v := range []struct{ id, bad string }{{"imgresize", "30000x10000"}, {"pdfpages", "0,5"}, {"pdfpages", "5-1"}, {"vtrim", "1,nan"}, {"subshift", "-999999"}} {
		if _, e := normalizeArgument(v.id, v.bad); e == nil {
			t.Fatal(v)
		}
	}
	for _, v := range []struct{ id, value string }{{"imgresize", "1280x720"}, {"pdfpages", "1-3,5"}, {"vtrim", "0,1"}, {"subshift", "-1.5"}} {
		if _, e := normalizeArgument(v.id, v.value); e != nil {
			t.Fatal(v, e)
		}
	}
}
func TestSubtitles(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "sample.srt")
	os.WriteFile(p, []byte("1\n00:00:01,500 --> 00:00:03,000\nHello\n\n2\n00:00:04,000 --> 00:00:06,000\nWorld\n"), 0644)
	vtt := take(t, runAction([]string{p}, "subvtt"))
	b, _ := os.ReadFile(vtt)
	if !strings.Contains(string(b), "WEBVTT\n\n00:00:01.500") {
		t.Fatal(string(b))
	}
	v := take(t, runActionWithOptions(context.Background(), []string{vtt}, "subshift", JobOptions{Argument: "-1.5"}))
	b, _ = os.ReadFile(v)
	if !strings.Contains(string(b), "00:00:00.000 --> 00:00:01.500") {
		t.Fatal(string(b))
	}
}

func TestRejectChangedSource(t *testing.T) {
	d := t.TempDir()
	p := sample(t, d, "changed.png")
	changed := false
	r := runActionWithOptions(context.Background(), []string{p}, "jpg", JobOptions{Progress: func(i, n int) {
		if !changed {
			changed = true
			f, e := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0600)
			if e != nil {
				t.Fatal(e)
			}
			f.Write([]byte("changed"))
			f.Close()
		}
	}})
	if len(r.Files) != 0 || len(r.Errors) == 0 {
		t.Fatal("changed source should block publish", r)
	}
}
func TestMoreMediaAndTrim(t *testing.T) {
	ff := ffmpegPath()
	if ff == "" {
		t.Skip("FFmpeg unavailable")
	}
	d := t.TempDir()
	v := filepath.Join(d, "sample.mp4")
	if b, e := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=orange:s=128x96:r=10", "-t", "1", "-pix_fmt", "yuv420p", v).CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	for _, id := range []string{"mkv", "avi", "wmv"} {
		take(t, runAction([]string{v}, id))
	}
	take(t, runActionWithOptions(context.Background(), []string{v}, "vtrim", JobOptions{Argument: "0.1,0.7"}))
	wav := filepath.Join(d, "sound.wav")
	if b, e := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-t", "1", wav).CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	take(t, runActionWithOptions(context.Background(), []string{wav}, "atrim", JobOptions{Argument: "0.1,0.7"}))
}
