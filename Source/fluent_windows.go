package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var gdiplus = syscall.NewLazyDLL("gdiplus.dll")
var gdipStartup = gdiplus.NewProc("GdiplusStartup")
var gdipShutdown = gdiplus.NewProc("GdiplusShutdown")
var gdipFromHDC = gdiplus.NewProc("GdipCreateFromHDC")
var gdipDelGraphics = gdiplus.NewProc("GdipDeleteGraphics")
var gdipSmooth = gdiplus.NewProc("GdipSetSmoothingMode")
var gdipBrush = gdiplus.NewProc("GdipCreateSolidFill")
var gdipDeleteBrush = gdiplus.NewProc("GdipDeleteBrush")
var gdipPoly = gdiplus.NewProc("GdipFillPolygonI")
var gdipEllipse = gdiplus.NewProc("GdipFillEllipseI")
var gdipGradientBrush = gdiplus.NewProc("GdipCreateLineBrushI")
var gdipRect = gdiplus.NewProc("GdipFillRectangleI")
var dwmAttr = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
var windowRgn = user32.NewProc("SetWindowRgn")
var ellipseRgn = gdi32.NewProc("CreateEllipticRgn")

type gdipInput struct {
	Version                            uint32
	Callback                           uintptr
	SuppressBackground, SuppressCodecs int32
}

var gdipToken uintptr
var darkTheme bool
var gradStart, gradEnd, subtle, highlight, accentInk uintptr

func startFluent() {
	if gdipStartup.Find() != nil {
		return
	}
	i := gdipInput{Version: 1}
	r, _, _ := gdipStartup.Call(ptr(unsafe.Pointer(&gdipToken)), ptr(unsafe.Pointer(&i)), 0)
	if r != 0 {
		gdipToken = 0
	}
}
func stopFluent() {
	if gdipToken != 0 {
		gdipShutdown.Call(gdipToken)
	}
}
func argb(c uintptr) uintptr {
	return 0xff000000 | ((c & 255) << 16) | (c & 0xff00) | ((c >> 16) & 255)
}
func gfx(dc uintptr) uintptr {
	if gdipToken == 0 {
		return 0
	}
	var g uintptr
	r, _, _ := gdipFromHDC.Call(dc, ptr(unsafe.Pointer(&g)))
	if r != 0 {
		return 0
	}
	if v, _, _ := gdipSmooth.Call(g, 5); v != 0 {
		gdipSmooth.Call(g, 4)
	}
	return g
}
func gpBrush(c uintptr) uintptr {
	var b uintptr
	r, _, _ := gdipBrush.Call(argb(c), ptr(unsafe.Pointer(&b)))
	if r != 0 {
		return 0
	}
	return b
}
func fillPolyAA(dc uintptr, pts []point, c uintptr) bool {
	if len(pts) < 3 {
		return false
	}
	g := gfx(dc)
	if g == 0 {
		return false
	}
	defer gdipDelGraphics.Call(g)
	b := gpBrush(c)
	if b == 0 {
		return false
	}
	defer gdipDeleteBrush.Call(b)
	r, _, _ := gdipPoly.Call(g, b, ptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)), 0)
	return r == 0
}
func fillEllipseAA(dc uintptr, r rect, c uintptr) bool {
	g := gfx(dc)
	if g == 0 {
		return false
	}
	defer gdipDelGraphics.Call(g)
	b := gpBrush(c)
	if b == 0 {
		return false
	}
	defer gdipDeleteBrush.Call(b)
	v, _, _ := gdipEllipse.Call(g, b, i32(r.L), i32(r.T), i32(r.R-r.L), i32(r.B-r.T))
	return v == 0
}
func roundedPts(r rect, rad int32) []point {
	if r.R <= r.L || r.B <= r.T {
		return nil
	}
	rr := float64(min(rad, min((r.R-r.L)/2, (r.B-r.T)/2)))
	if rr < 1 {
		rr = 1
	}
	a := []struct{ x, y, angle float64 }{{float64(r.R) - rr, float64(r.T) + rr, -math.Pi / 2}, {float64(r.R) - rr, float64(r.B) - rr, 0}, {float64(r.L) + rr, float64(r.B) - rr, math.Pi / 2}, {float64(r.L) + rr, float64(r.T) + rr, math.Pi}}
	pts := []point{}
	for _, c := range a {
		for j := 0; j <= 12; j++ {
			t := c.angle + float64(j)*math.Pi/24
			pts = append(pts, point{int32(math.Round(c.x + rr*math.Cos(t))), int32(math.Round(c.y + rr*math.Sin(t)))})
		}
	}
	return pts
}
func aaRound(dc uintptr, r rect, c, stroke uintptr, rad int32) bool {
	if !fillPolyAA(dc, roundedPts(r, rad), stroke) {
		return false
	}
	inner := rect{r.L + 1, r.T + 1, r.R - 1, r.B - 1}
	return fillPolyAA(dc, roundedPts(inner, max(rad-1, 1)), c)
}
func gradient(dc uintptr, r rect, c1, c2 uintptr) {
	g := gfx(dc)
	if g == 0 {
		solid(dc, r, c1)
		return
	}
	defer gdipDelGraphics.Call(g)
	p, q := point{r.L, r.T}, point{r.R, r.B}
	if p == q {
		solid(dc, r, c1)
		return
	}
	var b uintptr
	v, _, _ := gdipGradientBrush.Call(ptr(unsafe.Pointer(&p)), ptr(unsafe.Pointer(&q)), argb(c1), argb(c2), 0, ptr(unsafe.Pointer(&b)))
	if v != 0 || b == 0 {
		solid(dc, r, c1)
		return
	}
	defer gdipDeleteBrush.Call(b)
	gdipRect.Call(g, b, i32(r.L), i32(r.T), i32(r.R-r.L), i32(r.B-r.T))
}
func applyTheme() {
	if darkTheme {
		bg = rgb(18, 19, 22)
		panel = rgb(28, 30, 34)
		panel2 = rgb(36, 38, 42)
		line = rgb(48, 51, 57)
		white = rgb(246, 247, 249)
		muted = rgb(166, 171, 179)
		amber = rgb(255, 139, 53)
		darkAmber = rgb(71, 44, 31)
		green = rgb(111, 205, 155)
		red = rgb(245, 123, 123)
		disabled = rgb(122, 126, 134)
		gradStart = bg
		gradEnd = bg
		subtle = rgb(40, 42, 48)
		highlight = rgb(68, 44, 32)
		accentInk = rgb(255, 154, 78)
	} else {
		bg = rgb(249, 249, 250)
		panel = rgb(255, 255, 255)
		panel2 = rgb(246, 247, 249)
		line = rgb(225, 227, 230)
		white = rgb(25, 27, 31)
		muted = rgb(98, 104, 114)
		amber = rgb(255, 139, 53)
		darkAmber = rgb(255, 226, 206)
		green = rgb(54, 139, 96)
		red = rgb(182, 64, 64)
		disabled = rgb(151, 157, 165)
		gradStart = bg
		gradEnd = bg
		subtle = rgb(240, 241, 243)
		highlight = rgb(255, 234, 219)
		accentInk = rgb(164, 74, 21)
	}
	a := colorRef(themeAccent())
	amber = uintptr(a)
	accentInk = uintptr(contrastText(a, colorRef(bg)))
	darkAmber = uintptr(blendColor(colorRef(panel), a, .2))
	highlight = uintptr(blendColor(colorRef(panel2), a, .18))
	for _, hwnd := range []uintptr{mainHwnd, wheelHwnd} {
		if hwnd == 0 {
			continue
		}
		if dwmAttr.Find() == nil {
			v := int32(0)
			if darkTheme {
				v = 1
			}
			dwmAttr.Call(hwnd, 20, ptr(unsafe.Pointer(&v)), 4)
			corner := int32(2)
			dwmAttr.Call(hwnd, 33, ptr(unsafe.Pointer(&corner)), 4)
			if hwnd == mainHwnd {
				// Windows 11 neutral native title bar (older Windows silently falls back).
				material := int32(1) // DWMSBT_NONE: neutral, wallpaper-independent title bar.
				dwmAttr.Call(hwnd, 38, ptr(unsafe.Pointer(&material)), 4)
				caption, ink, border := uint32(bg), uint32(white), uint32(line)
				dwmAttr.Call(hwnd, 35, ptr(unsafe.Pointer(&caption)), 4)
				dwmAttr.Call(hwnd, 36, ptr(unsafe.Pointer(&ink)), 4)
				dwmAttr.Call(hwnd, 34, ptr(unsafe.Pointer(&border)), 4)
			}
		}
		invalid(hwnd)
	}
}
func setWheelRegion(size int32) {
	if wheelHwnd == 0 {
		return
	}
	margin := wheelClipInset(size)
	// SetWindowRgn owns a successfully assigned native region. Unlike color-key
	// or uniform alpha, the clipped corners are not present for painting or hit testing.
	h, _, _ := ellipseRgn.Call(i32(margin), i32(margin), i32(size-margin+1), i32(size-margin+1))
	if h == 0 {
		return
	}
	r, _, _ := windowRgn.Call(wheelHwnd, h, 1)
	if r == 0 {
		pDelete.Call(h)
	}
}
func featureColor(k string) uintptr {
	return uintptr(blendColor(colorRef(panel), colorRef(themeAccent()), .15))
}
func featureInk(k string) uintptr {
	return uintptr(contrastText(colorRef(themeAccent()), colorRef(featureColor(k))))
}
func actionCategory(id string) string {
	if advancedOffice(id) {
		if stringsHasPrefix(id, "excel") {
			return "excel"
		}
		if stringsHasPrefix(id, "ppt") {
			return "ppt"
		}
		if id == "pdfdocx" || stringsHasPrefix(id, "word") {
			return "word"
		}
	}
	if advancedPython(id) {
		if id == "removebg" {
			return "image"
		}
		if id == "pdfxlsx" {
			return "excel"
		}
		if id == "pdfpptx" {
			return "ppt"
		}
		return "pdf"
	}
	switch id {
	case "png", "jpg", "bmp", "tiff", "gif", "webp", "half", "gray", "rotate", "compress", "cover":
		return "image"
	case "pdf":
		return "pdf"
	case "mp3", "wav", "flac", "m4a", "opus", "aiff", "ogg", "mono", "fast", "loud", "acomp":
		return "audio"
	default:
		return "other"
	}
}
func stringsHasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }
func actionGlyph(id string) string {
	switch id {
	case "removebg":
		return "AI"
	case "pdf", "wordpdf", "excelpdf", "pptpdf", "pdfmerge", "pdfsplit":
		return "PDF"
	case "pdfxlsx", "excelxlsx", "excelcsv":
		return "X"
	case "pdfpptx", "pptxmodern":
		return "P"
	case "pdfdocx", "worddocx", "wordtxt", "wordrtf":
		return "W"
	case "zip":
		return "ZIP"
	case "sha":
		return "#"
	case "name", "path":
		return "↗"
	case "half":
		return "−"
	case "rotate":
		return "↻"
	case "compress", "vcompress", "acomp":
		return "↓"
	case "gray":
		return "◐"
	case "pdfpng", "pptpng", "png":
		return "PNG"
	case "pdfjpg", "pptjpg", "jpg":
		return "JPG"
	case "pdftxt", "txt", "md", "html":
		return "T"
	case "cover":
		return "PIC"
	case "gifv", "gif":
		return "GIF"
	case "webp":
		return "WEB"
	case "bmp":
		return "BMP"
	case "tiff":
		return "TIF"
	case "720p":
		return "HD"
	case "mute":
		return "M"
	case "mp4", "mov", "webm":
		return "MP4"
	case "mp3", "m4a", "wav", "flac", "aiff", "opus", "ogg", "mono", "fast", "loud":
		return "♪"
	}
	return "•"
}

func themeFile() string {
	p, e := os.Executable()
	if e != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "FormatWheel-v05.theme")
}
func loadTheme() {
	darkTheme = true
	if p := themeFile(); p != "" {
		if b, e := os.ReadFile(p); e == nil {
			darkTheme = strings.TrimSpace(string(b)) == "dark"
		}
	}
}
func saveTheme() {
	if p := themeFile(); p != "" {
		v := "light"
		if darkTheme {
			v = "dark"
		}
		_ = os.WriteFile(p, []byte(v), 0644)
	}
}
