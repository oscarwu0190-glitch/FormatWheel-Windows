package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sample(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	im := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			im.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 9), B: 180, A: 128})
		}
	}
	if e = png.Encode(f, im); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	return p
}
func take(t *testing.T, r Result) string {
	t.Helper()
	if len(r.Errors) > 0 || len(r.Files) != 1 {
		t.Fatalf("unexpected result: %+v", r)
	}
	return r.Files[0]
}
func TestImageFormatsAndNoOverwrite(t *testing.T) {
	d := t.TempDir()
	p := sample(t, d, "測試.png")
	before, _ := os.ReadFile(p)
	for _, id := range []string{"png", "jpg", "bmp", "gif", "tiff", "half", "gray", "rotate", "compress"} {
		o := take(t, runAction([]string{p}, id))
		if o == p {
			t.Fatal("input overwritten")
		}
		f, e := os.Open(o)
		if e != nil {
			t.Fatal(e)
		}
		im, _, e := image.Decode(f)
		f.Close()
		if e != nil {
			t.Errorf("%s failed decode: %v", id, e)
			continue
		}
		b := im.Bounds()
		switch id {
		case "half":
			if b.Dx() != 16 || b.Dy() != 12 {
				t.Fatal(b)
			}
		case "rotate":
			if b.Dx() != 24 || b.Dy() != 32 {
				t.Fatal(b)
			}
		default:
			if b.Dx() != 32 || b.Dy() != 24 {
				t.Fatal(b)
			}
		}
		if id == "png" || id == "gray" || id == "half" || id == "rotate" {
			_, _, _, alpha := im.At(0, 0).RGBA()
			if alpha >= 65535 {
				t.Fatalf("transparency lost: %s", id)
			}
		}
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Fatal("input changed")
	}
}
func TestPDFZipHashText(t *testing.T) {
	d := t.TempDir()
	p := sample(t, d, "a.png")
	q := sample(t, d, "b.png")
	pdf := take(t, runAction([]string{p, q}, "pdf"))
	b, _ := os.ReadFile(pdf)
	if !bytes.HasPrefix(b, []byte("%PDF-1.4")) || !bytes.Contains(b, []byte("/Count 2")) || !bytes.Contains(b, []byte("%%EOF")) {
		t.Fatal("invalid PDF")
	}
	z := take(t, runAction([]string{p, q}, "zip"))
	zr, e := zip.OpenReader(z)
	if e != nil {
		t.Fatal(e)
	}
	if len(zr.File) != 2 {
		t.Fatal("ZIP count")
	}
	zr.Close()
	hash := take(t, runAction([]string{p}, "sha"))
	b, _ = os.ReadFile(hash)
	data, _ := os.ReadFile(p)
	sum := sha256.Sum256(data)
	if !strings.Contains(string(b), hex.EncodeToString(sum[:])) {
		t.Fatal("invalid hash")
	}
	txt := filepath.Join(d, "中文.txt")
	os.WriteFile(txt, []byte("<測試> & Text"), 0644)
	ht := take(t, runAction([]string{txt}, "html"))
	b, _ = os.ReadFile(ht)
	if !strings.Contains(string(b), "&lt;測試&gt; &amp; Text") {
		t.Fatal("HTML escape")
	}
	doc := filepath.Join(d, "example.docx")
	f, _ := os.Create(doc)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("word/document.xml")
	w.Write([]byte(`<w:document xmlns:w="urn:w"><w:body><w:p><w:r><w:t>Hello world</w:t></w:r></w:p></w:body></w:document>`))
	zw.Close()
	f.Close()
	out := take(t, runAction([]string{doc}, "txt"))
	b, _ = os.ReadFile(out)
	if string(b) != "Hello world\n" {
		t.Fatalf("Word text: %s", b)
	}
}
func TestDirectoryZipAndInvalid(t *testing.T) {
	d := t.TempDir()
	folder := filepath.Join(d, "dir")
	os.Mkdir(folder, 0755)
	os.WriteFile(filepath.Join(folder, "readme.txt"), []byte("test"), 0644)
	out := take(t, runAction([]string{folder}, "zip"))
	if filepath.Dir(out) != d {
		t.Fatal("archive should be sibling")
	}
	z, e := zip.OpenReader(out)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	if len(z.File) != 2 {
		t.Fatal(len(z.File))
	}
	p := filepath.Join(d, "bad.png")
	os.WriteFile(p, []byte("no"), 0644)
	r := runAction([]string{p}, "jpg")
	if len(r.Errors) != 1 || len(r.Files) != 0 {
		t.Fatal(r)
	}
}
func TestMediaIfAvailable(t *testing.T) {
	ff := ffmpegPath()
	if ff == "" {
		t.Skip("FFmpeg unavailable")
	}
	d := t.TempDir()
	p := sample(t, d, "img.png")
	take(t, runAction([]string{p}, "webp"))
	wav := filepath.Join(d, "silence.wav")
	if b, e := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-t", "0.3", wav).CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, b)
	}
	take(t, runAction([]string{wav}, "mp3"))
	take(t, runAction([]string{wav}, "flac"))
	video := filepath.Join(d, "sample.mp4")
	if b, e := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=orange:s=128x96:r=10", "-t", "0.3", "-pix_fmt", "yuv420p", video).CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, b)
	}
	take(t, runAction([]string{video}, "mov"))
	take(t, runAction([]string{video}, "cover"))
	take(t, runAction([]string{video}, "720p"))
}
