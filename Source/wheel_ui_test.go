package main

import "testing"

func TestWheelRemovesOnlySHA(t *testing.T) {
	for _, kind := range []string{"image", "word", "excel", "ppt", "pdf", "audio", "video", "text", "unknown", "other"} {
		for _, tools := range []bool{false, true} {
			source := actionsForKind(kind, tools)
			got := visibleWheelActions(source)
			j := 0
			for _, a := range source {
				if a.ID == "sha" {
					continue
				}
				if j >= len(got) || a != got[j] {
					t.Fatalf("action mapping changed %s / %v", kind, tools)
				}
				j++
			}
			if j != len(got) {
				t.Fatalf("extra visible actions for %s", kind)
			}
		}
	}
}
func TestWheelClipsCorners(t *testing.T) {
	for _, n := range []int32{300, 390, 560, 640} {
		if !withinWheelDisc(n, n/2, n/2) {
			t.Fatal("center rejected")
		}
		if withinWheelDisc(n, 0, 0) || withinWheelDisc(n, 10, n-10) {
			t.Fatal("transparent corner accepted")
		}
		if withinWheelDisc(n, 0, n/2) {
			t.Fatal("outside rim accepted")
		}
		if !withinWheelDisc(n, n/2, wheelClipInset(n)+2) {
			t.Fatal("inside rim rejected")
		}
	}
}
