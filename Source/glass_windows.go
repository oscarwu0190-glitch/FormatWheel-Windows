package main

import (
	"math"
	"unsafe"
)

var pLayerAlpha = user32.NewProc("SetLayeredWindowAttributes")
var gpCreatePath = gdiplus.NewProc("GdipCreatePath")
var gpDeletePath = gdiplus.NewProc("GdipDeletePath")
var gpAddBezier = gdiplus.NewProc("GdipAddPathBezierI")
var gpAddLine = gdiplus.NewProc("GdipAddPathLineI")
var gpClosePath = gdiplus.NewProc("GdipClosePathFigure")
var gpFillPath = gdiplus.NewProc("GdipFillPath")
var gpPresetBlend = gdiplus.NewProc("GdipSetLinePresetBlend")

// Retain the established native overlay composition and window behaviour.
func setGlassOpacity(hwnd uintptr) {
	if hwnd != 0 && pLayerAlpha.Find() == nil {
		pLayerAlpha.Call(hwnd, 0, 249, 2)
	}
}

func glassCanvas(dc uintptr, r rect) {
	// Maximum legibility: neutral matte white, not a tinted or translucent background.
	solid(dc, r, bg)
}
func opacity(c uintptr, a uint8) uintptr { return (argb(c) & 0xffffff) | uintptr(a)<<24 }
func inset(r rect, n int32) rect         { return rect{r.L + n, r.T + n, r.R - n, r.B - n} }

// Native vector path with continuous cubic curves. No coarse polygon approximation
// of corners; these shapes are rasterized against the window at full device resolution.
func smoothPath(r rect, rad int32) uintptr {
	if r.R <= r.L || r.B <= r.T {
		return 0
	}
	rad = max(1, min(rad, min((r.R-r.L)/2, (r.B-r.T)/2)))
	k := int32(math.Round(float64(rad) * .55228475))
	var path uintptr
	if v, _, _ := gpCreatePath.Call(0, ptr(unsafe.Pointer(&path))); v != 0 || path == 0 {
		return 0
	}
	L, T, R, B := r.L, r.T, r.R, r.B
	line := func(x1, y1, x2, y2 int32) { gpAddLine.Call(path, i32(x1), i32(y1), i32(x2), i32(y2)) }
	bez := func(x1, y1, x2, y2, x3, y3, x4, y4 int32) {
		gpAddBezier.Call(path, i32(x1), i32(y1), i32(x2), i32(y2), i32(x3), i32(y3), i32(x4), i32(y4))
	}
	line(L+rad, T, R-rad, T)
	bez(R-rad, T, R-rad+k, T, R, T+rad-k, R, T+rad)
	line(R, T+rad, R, B-rad)
	bez(R, B-rad, R, B-rad+k, R-rad+k, B, R-rad, B)
	line(R-rad, B, L+rad, B)
	bez(L+rad, B, L+rad-k, B, L, B-rad+k, L, B-rad)
	line(L, B-rad, L, T+rad)
	bez(L, T+rad, L, T+rad-k, L+rad-k, T, L+rad, T)
	gpClosePath.Call(path)
	return path
}

func gradientBrush(r rect, c1, c2 uintptr, a1, a2 uint8, diagonal bool) uintptr {
	if r.R <= r.L || r.B <= r.T {
		return 0
	}
	a, b := point{r.L, r.T}, point{r.L, r.B}
	if diagonal {
		b.X = r.R
	}
	var brush uintptr
	if v, _, _ := gdipGradientBrush.Call(ptr(unsafe.Pointer(&a)), ptr(unsafe.Pointer(&b)), opacity(c1, a1), opacity(c2, a2), 0, ptr(unsafe.Pointer(&brush))); v != 0 {
		return 0
	}
	return brush
}
func roundedGradient(dc uintptr, r rect, rad int32, c1, c2 uintptr, a1, a2 uint8) bool {
	g := gfx(dc)
	if g == 0 {
		return false
	}
	defer gdipDelGraphics.Call(g)
	path := smoothPath(r, rad)
	if path == 0 {
		return false
	}
	defer gpDeletePath.Call(path)
	b := gradientBrush(r, c1, c2, a1, a2, false)
	if b == 0 {
		return false
	}
	defer gdipDeleteBrush.Call(b)
	v, _, _ := gpFillPath.Call(g, b, path)
	return v == 0
}
func polyGradient(dc uintptr, pts []point, r rect, c1, c2 uintptr, a1, a2 uint8) bool {
	if len(pts) < 3 {
		return false
	}
	g := gfx(dc)
	if g == 0 {
		return false
	}
	defer gdipDelGraphics.Call(g)
	b := gradientBrush(r, c1, c2, a1, a2, false)
	if b == 0 {
		return false
	}
	defer gdipDeleteBrush.Call(b)
	v, _, _ := gdipPoly.Call(g, b, ptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)), 0)
	return v == 0
}
func ellipseGradient(dc uintptr, r rect, c1, c2 uintptr, a1, a2 uint8, chrome bool) bool {
	g := gfx(dc)
	if g == 0 {
		return false
	}
	defer gdipDelGraphics.Call(g)
	b := gradientBrush(r, c1, c2, a1, a2, chrome)
	if b == 0 {
		return false
	}
	defer gdipDeleteBrush.Call(b)
	if chrome {
		// Soft silver reflections, like a bead-blasted aluminum dial. The blend
		// stops are a native GDI+ gradient, not a low-resolution raster texture.
		var stops []uint32
		if darkTheme {
			stops = []uint32{0xff73777e, 0xffc4c8cf, 0xff757a83, 0xff343840, 0xff7f858e, 0xffc3c7cc, 0xff535960}
		} else {
			stops = []uint32{0xffaeb3bb, 0xfffdfefe, 0xffd0d4db, 0xffb6bdc6, 0xffe8ebef, 0xfffafbfd, 0xffaeb5c0}
		}
		positions := []float32{0, .18, .34, .50, .69, .85, 1}
		gpPresetBlend.Call(b, ptr(unsafe.Pointer(&stops[0])), ptr(unsafe.Pointer(&positions[0])), uintptr(len(stops)))
	}
	v, _, _ := gdipEllipse.Call(g, b, i32(r.L), i32(r.T), i32(r.R-r.L), i32(r.B-r.T))
	return v == 0
}
func glassCard(dc uintptr, r rect, rad int32, accent bool) {
	face, edge := panel, line
	if !accent && prefs.WheelStyle == 1 {
		top := uintptr(blendColor(colorRef(panel), colorRef(themeAccent()), .035))
		if roundedGradient(dc, r, rad, line, line, 255, 255) && roundedGradient(dc, inset(r, 1), max(1, rad-1), top, panel, 255, 255) {
			return
		}
	}
	if accent {
		face, edge = themeAccent(), themeAccent()
	}
	mattePill(dc, r, rad, face, edge)
}
func mattePill(dc uintptr, r rect, rad int32, fill, edge uintptr) {
	if !roundedGradient(dc, r, rad, edge, edge, 255, 255) {
		shape(dc, r, fill, edge, rad*2, false)
		return
	}
	roundedGradient(dc, inset(r, 1), max(1, rad-1), fill, fill, 255, 255)
}
func glassDisk(dc uintptr, r rect, accent bool) {
	if r.R <= r.L || r.B <= r.T {
		return
	}
	rim1, rim2 := rgb(206, 211, 218), rgb(162, 170, 182)
	face1, face2 := rgb(255, 255, 255), rgb(232, 235, 240)
	if darkTheme {
		rim1, rim2 = rgb(112, 117, 126), rgb(55, 59, 66)
		face1, face2 = rgb(69, 73, 81), rgb(36, 40, 46)
	}
	if !ellipseGradient(dc, r, rim1, rim2, 255, 255, true) {
		ellipse(dc, r, panel, line)
		return
	}
	q := inset(r, max(2, (r.R-r.L)/28))
	if accent { // recessed metal center, with an unobtrusive bevel
		ellipseGradient(dc, q, rgb(171, 177, 186), rgb(229, 233, 239), 255, 255, true)
		q = inset(q, max(2, (r.R-r.L)/18))
	}
	ellipseGradient(dc, q, face1, face2, 255, 255, false)
}
func glassSector(dc uintptr, pts []point, r rect, selected, unavailable bool) {
	c1, c2 := rgb(255, 255, 255), rgb(244, 246, 248)
	a1, a2 := uint8(255), uint8(255)
	if darkTheme {
		c1, c2 = rgb(59, 63, 70), rgb(41, 44, 50)
	}
	if selected {
		c1, c2 = rgb(232, 236, 241), rgb(204, 211, 220)
		if darkTheme {
			c1, c2 = rgb(109, 116, 128), rgb(76, 81, 90)
		}
	} else if unavailable {
		a1, a2 = 135, 130
	}
	if !polyGradient(dc, pts, r, c1, c2, a1, a2) {
		polygon(dc, pts, panel, line)
	}
}

// Decorative precision-machined dial, only in the main home view.
// It's not a control and does not alter any of the application's behaviour.
func metalDial(dc uintptr, r rect) {
	w := r.R - r.L
	if w < 20 {
		return
	}
	shadow := rgb(220, 224, 230)
	if darkTheme {
		shadow = rgb(23, 25, 28)
	}
	ellipseGradient(dc, rect{r.L - 5, r.T + 5, r.R + 5, r.B + 12}, shadow, shadow, 10, 55, false)
	glassDisk(dc, r, true)
	inner := inset(r, w/6)
	ellipseGradient(dc, inner, rgb(178, 184, 193), rgb(249, 251, 253), 255, 255, true)
	core := inset(inner, w/16)
	top, bottom := rgb(252, 253, 254), rgb(226, 230, 236)
	if darkTheme {
		top, bottom = rgb(75, 80, 88), rgb(41, 44, 50)
	}
	ellipseGradient(dc, core, top, bottom, 255, 255, false)
	// Four small inset registration marks on the machined ring.
	cx, cy := float64(r.L+r.R)/2, float64(r.T+r.B)/2
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi / 2
		p := anglePoint(cx, cy, float64(w)*.432, a)
		dot := int32(max(2, w/42))
		ink := rgb(131, 140, 151)
		if darkTheme {
			ink = rgb(184, 190, 198)
		}
		ellipse(dc, rect{p.X - dot, p.Y - dot, p.X + dot, p.Y + dot}, ink, ink)
	}
	textDraw(dc, "↻", core, max(16, int(w)/4), 450, white, true)
}

// Simple flat icon inspired by the application's black-and-orange app icon.
func brandDial(dc uintptr, r rect) {
	radius := r.R - r.L
	if radius <= 0 {
		return
	}
	ring := themeAccent()
	ringInk := uintptr(contrastText(colorRef(ring), colorRGB(29, 31, 35)))
	ellipse(dc, r, rgb(21, 23, 27), ringInk)
	q := inset(r, max(2, radius/11))
	ellipse(dc, q, rgb(29, 31, 35), uintptr(blendColor(colorRGB(29, 31, 35), colorRef(ring), .20)))
	mid := inset(q, max(1, radius/7))
	textDraw(dc, "↻", mid, max(15, int(radius*45/100)), 700, ringInk, true)
}
