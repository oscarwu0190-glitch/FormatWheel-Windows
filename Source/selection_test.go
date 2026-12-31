package main

import "testing"

func TestSelectionRequiresFreshClick(t *testing.T) {
	var g selectionGate
	g.reset()
	if g.release() {
		t.Fatal("shell release triggered a conversion")
	}
	g.press()
	if !g.release() {
		t.Fatal("fresh click was not accepted")
	}
	if g.release() {
		t.Fatal("duplicate release triggered conversion")
	}
	g.press()
	g.reset()
	if g.release() {
		t.Fatal("cancelled wheel still accepted a release")
	}
}
func TestUIClassificationDoesNotRequireFile(t *testing.T) {
	for _, tc := range []struct {
		paths []string
		want  string
	}{
		{nil, "unknown"}, {[]string{"Z:\\unavailable\\photo.png"}, "image"},
		{[]string{"sample.docx"}, "word"}, {[]string{"test.pdf", "image.png"}, "other"},
	} {
		if got := uiKind(tc.paths); got != tc.want {
			t.Errorf("uiKind(%v)=%v want %v", tc.paths, got, tc.want)
		}
	}
}
