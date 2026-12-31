package main

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowRealRuntimeIfAvailable(t *testing.T) {
	if !pythonAvailable() || !pypdfAvailable() {
		t.Skip("Runtime integration fixture unavailable")
	}
	d := t.TempDir()
	p := filepath.Join(d, "subject.png")
	im := image.NewNRGBA(image.Rect(0, 0, 320, 320))
	for y := 0; y < 320; y++ {
		for x := 0; x < 320; x++ {
			c := color.NRGBA{250, 250, 250, 255}
			dx, dy := x-160, y-160
			if dx*dx+dy*dy < 95*95 {
				c = color.NRGBA{210, 50, 35, 255}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	png.Encode(f, im)
	f.Close()
	r := runWorkflow(context.Background(), []string{p}, []WorkflowStep{{ID: "jpg"}, {ID: "removebg"}}, JobOptions{})
	out := take(t, r)
	if !strings.HasSuffix(out, ".png") {
		t.Fatal(out)
	}
	f, e = os.Open(out)
	if e != nil {
		t.Fatal(e)
	}
	result, e := png.Decode(f)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	var zero, opaque bool
	for y := 0; y < 320; y += 4 {
		for x := 0; x < 320; x += 4 {
			_, _, _, a := result.At(x, y).RGBA()
			if a < 2000 {
				zero = true
			}
			if a > 55000 {
				opaque = true
			}
		}
	}
	if !zero || !opaque {
		t.Fatal("AI result lacks both transparent and opaque regions")
	}
	entries, _ := os.ReadDir(d)
	if len(entries) != 2 {
		t.Fatal("AI workflow intermediate leaked", entries)
	}
	d2 := t.TempDir()
	p2 := sample(t, d2, "orig.png")
	r = runWorkflow(context.Background(), []string{p2}, []WorkflowStep{{ID: "pdf"}, {ID: "pdfcompress"}}, JobOptions{})
	pdf := take(t, r)
	b, e := os.ReadFile(pdf)
	if e != nil || !strings.HasPrefix(string(b), "%PDF-") {
		t.Fatal("invalid final PDF", e)
	}
	entries, _ = os.ReadDir(d2)
	if len(entries) != 2 {
		t.Fatal("PDF workflow intermediate leaked", entries)
	}
	// Deliberately fail at a later, real PDF transformation after a valid first
	// image->PDF stage. Neither a PDF intermediate nor partial output may leak.
	d3 := t.TempDir()
	p3 := sample(t, d3, "bad-range.png")
	r = runWorkflow(context.Background(), []string{p3}, []WorkflowStep{{ID: "pdf"}, {ID: "pdfpages", Argument: "99"}}, JobOptions{})
	if len(r.Errors) == 0 || len(r.Files) != 0 {
		t.Fatal("out-of-range PDF step did not fail safely", r)
	}
	entries, _ = os.ReadDir(d3)
	if len(entries) != 1 {
		t.Fatal("failed workflow published intermediate", entries)
	}

}
func TestStructuredWorkflowRealRuntimeIfAvailable(t *testing.T) {
	if !v09RuntimeAvailable() {
		t.Skip("v0.9 runtime integration fixture unavailable")
	}
	d := t.TempDir()
	p := filepath.Join(d, "records.yaml")
	os.WriteFile(p, []byte("- name: Alice\n  qty: 2\n- name: Bob\n  qty: 3\n"), 0644)
	r := runWorkflow(context.Background(), []string{p}, []WorkflowStep{{ID: "structjson"}, {ID: "dataxlsx"}}, JobOptions{})
	out := take(t, r)
	if !strings.HasSuffix(out, ".xlsx") {
		t.Fatal(out)
	}
	entries, _ := os.ReadDir(d)
	if len(entries) != 2 {
		t.Fatal("intermediate JSON leaked", entries)
	}
}
