package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExpandedCatalogPages(t *testing.T) {
	for _, k := range []string{"image", "pdf", "video", "audio", "word", "excel", "ppt", "text", "other"} {
		pages := wheelCatalog(k)
		if len(pages) == 0 {
			t.Fatal(k)
		}
		seen := map[string]bool{}
		for _, p := range pages {
			if len(p.Actions) > 8 || len(p.Actions) == 0 {
				t.Fatal(k, p)
			}
			for _, a := range p.Actions {
				if a.ID == "sha" || seen[a.ID] {
					t.Fatalf("bad duplicate %s", a.ID)
				}
				seen[a.ID] = true
			}
		}
		for _, a := range visibleWheelActions(actionsForKind(k, true)) {
			if !seen[a.ID] {
				t.Fatal(k, a.ID)
			}
		}
		for _, a := range visibleWheelActions(actionsForKind(k, false)) {
			if !seen[a.ID] {
				t.Fatal(k, a.ID)
			}
		}
	}
}
func TestMixedPagesMapPaths(t *testing.T) {
	paths := []string{"a.png", "b.pdf", "c.jpg", "d.docx"}
	pages := catalogForSelection(paths)
	if len(pages[0].Paths) != 4 || pages[0].Kind != "mixed" {
		t.Fatal(pages[0])
	}
	found := map[string]bool{}
	for _, p := range pages[1:] {
		found[p.Kind] = true
		for _, f := range p.Paths {
			if extensionKind(f) != p.Kind {
				t.Fatal("mixed path misrouted", f, p.Kind)
			}
		}
	}
	if !found["image"] || !found["pdf"] || !found["word"] {
		t.Fatal(found)
	}
	if selectionReason([]string{"x.jpeg"}, "jpg") == "" || selectionReason([]string{"a.png", "b.jpg"}, "jpg") != "" {
		t.Fatal("same-format handling")
	}
	if selectionReason([]string{"a.pdf"}, "pdfmerge") == "" {
		t.Fatal("single PDF merge")
	}
}
func TestNewMediaIfAvailable(t *testing.T) {
	ff := ffmpegPath()
	if ff == "" {
		t.Skip("FFmpeg not installed")
	}
	d := t.TempDir()
	sound := filepath.Join(d, "test.wav")
	if b, e := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-t", "1", sound).CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	take(t, runAction([]string{sound}, "alac"))
	take(t, runAction([]string{sound}, "m4r"))
	video := filepath.Join(d, "test.mp4")
	if b, e := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=orange:s=128x96:r=10", "-t", "1", "-pix_fmt", "yuv420p", video).CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	for _, id := range []string{"vfast", "vslow", "vstrip", "hevc"} {
		take(t, runAction([]string{video}, id))
	}
}
